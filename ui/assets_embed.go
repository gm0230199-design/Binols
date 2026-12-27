package ui

import (
	"bytes"
	"embed"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"sync"
)

// RecursosFS embebe los recursos originales de WinOLS 5.87 (icons, bitmaps, png, svg)
// directamente en el binario binols.exe mediante go:embed (Go puro, sin cgo).
//
//go:embed recursos/icons/* recursos/bitmaps/* recursos/png/* recursos/svg/*
var RecursosFS embed.FS

var (
	pngCacheMu sync.Mutex
	pngCache   = make(map[string]image.Image)
	bmpCacheMu sync.Mutex
	bmpCache   = make(map[string]*image.RGBA)
)

// ContarRecursosEmbebidos devuelve el conteo real de recursos embebidos por tipo.
func ContarRecursosEmbebidos() (icons, bitmaps, pngs, svgs int) {
	if es, err := RecursosFS.ReadDir("recursos/icons"); err == nil {
		icons = len(es)
	}
	if es, err := RecursosFS.ReadDir("recursos/bitmaps"); err == nil {
		bitmaps = len(es)
	}
	if es, err := RecursosFS.ReadDir("recursos/png"); err == nil {
		pngs = len(es)
	}
	if es, err := RecursosFS.ReadDir("recursos/svg"); err == nil {
		svgs = len(es)
	}
	return
}

// LoadEmbeddedPNG decodifica y cachea un PNG original embebido de recursos/png/.
func LoadEmbeddedPNG(name string) (image.Image, error) {
	pngCacheMu.Lock()
	if im, ok := pngCache[name]; ok {
		pngCacheMu.Unlock()
		return im, nil
	}
	pngCacheMu.Unlock()

	raw, err := RecursosFS.ReadFile("recursos/png/" + name)
	if err != nil {
		return nil, err
	}
	im, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	pngCacheMu.Lock()
	pngCache[name] = im
	pngCacheMu.Unlock()
	return im, nil
}

// LoadEmbeddedBMP decodifica un BMP embebido de recursos/bitmaps/ en Go puro.
//
// Soporta 1, 4, 8, 24 y 32 bits por pixel (los de 1/4/8 leen la PALETA del
// fichero) y la compresion BI_RLE8. Los BMP de 4 bits de este corpus son los
// iconos de boton de toolbar de MFC: 16x15 con la paleta VGA de 16 colores.
func LoadEmbeddedBMP(name string) (*image.RGBA, error) {
	bmpCacheMu.Lock()
	if im, ok := bmpCache[name]; ok {
		bmpCacheMu.Unlock()
		return im, nil
	}
	bmpCacheMu.Unlock()

	im, err := decodificaBMP(name)
	if err != nil {
		return nil, err
	}
	bmpCacheMu.Lock()
	bmpCache[name] = im
	bmpCacheMu.Unlock()
	return im, nil
}

// LoadEmbeddedBMPIcono carga un BMP de 4 bits y devuelve SOLO las 8 filas
// superiores: en los 180 BMP de 4 bits del corpus el icono real ocupa esas
// 8 filas y las 7 inferiores son relleno dither identico en todos los ficheros
// (medido: tools\bits4_v44.py, _lab\bmp4bits-v44.png).
func LoadEmbeddedBMPIcono(name string) (*image.RGBA, error) {
	full, err := LoadEmbeddedBMP(name)
	if err != nil {
		return nil, err
	}
	const filasIcono = 8
	b := full.Bounds()
	if b.Dy() <= filasIcono {
		return full, nil
	}
	out := image.NewRGBA(image.Rect(0, 0, b.Dx(), filasIcono))
	for y := 0; y < filasIcono; y++ {
		for x := 0; x < b.Dx(); x++ {
			out.SetRGBA(x, y, full.RGBAAt(x, y))
		}
	}
	return out, nil
}

// decodificaBMP hace el trabajo real de decodificacion (sin cache).
func decodificaBMP(name string) (*image.RGBA, error) {
	raw, err := RecursosFS.ReadFile("recursos/bitmaps/" + name)
	if err != nil {
		return nil, err
	}
	if len(raw) < 54 || raw[0] != 'B' || raw[1] != 'M' {
		return nil, fmt.Errorf("BMP invalido: %s", name)
	}
	dataOff := int(binary.LittleEndian.Uint32(raw[10:14]))
	hdrSize := int(binary.LittleEndian.Uint32(raw[14:18]))
	w := int(int32(binary.LittleEndian.Uint32(raw[18:22])))
	h := int(int32(binary.LittleEndian.Uint32(raw[22:26])))
	bpp := int(binary.LittleEndian.Uint16(raw[28:30]))
	comp := binary.LittleEndian.Uint32(raw[30:34])
	if w <= 0 || h == 0 {
		return nil, fmt.Errorf("BMP con dimensiones invalidas (%dx%d): %s", w, h, name)
	}
	switch bpp {
	case 1, 4, 8, 24, 32:
	default:
		return nil, fmt.Errorf("BMP formato no soportado (%dx%d %dbpp): %s", w, h, bpp, name)
	}
	topDown := false
	if h < 0 {
		topDown = true
		h = -h
	}

	// Paleta (solo para 1/4/8 bits): entradas BGR0 de 4 bytes.
	var pal [256]color.RGBA
	if bpp <= 8 {
		ncol := int(binary.LittleEndian.Uint32(raw[46:50]))
		if ncol == 0 {
			ncol = 1 << bpp
		}
		if ncol > 256 {
			ncol = 256
		}
		p0 := 14 + hdrSize
		for i := 0; i < ncol; i++ {
			o := p0 + i*4
			if o+3 > len(raw) {
				break
			}
			pal[i] = color.RGBA{R: raw[o+2], G: raw[o+1], B: raw[o], A: 255}
		}
		// El corpus tiene BMP con bfOffBits ROTO: en los de 4 bits apunta a la
		// paleta (54) en vez de al inicio de los pixeles. El offset real es
		// 14 + biSize + ncol*4. Tomamos el mayor de los dos: si el fichero
		// lleva el offset correcto, no cambia nada.
		minOff := p0 + ncol*4
		if dataOff < minOff {
			dataOff = minOff
		}
	}

	stride := ((w*bpp + 31) / 32) * 4
	out := image.NewRGBA(image.Rect(0, 0, w, h))

	switch {
	case comp == 1 && bpp == 8:
		// BI_RLE8: pares (conteo, valor) y escapes 00=fin de linea, 01=fin de bitmap,
		// 02=delta, literales con el byte 00 como prefijo.
		if err := decodificaRLE8(raw, dataOff, out, pal[:]); err != nil {
			return nil, fmt.Errorf("%s: %v", name, err)
		}
	case comp != 0:
		return nil, fmt.Errorf("BMP con compresion %d no soportada: %s", comp, name)
	default:
		if dataOff+stride*h > len(raw) {
			return nil, fmt.Errorf("BMP truncado: %s", name)
		}
		for y := 0; y < h; y++ {
			srcY := h - 1 - y
			if topDown {
				srcY = y
			}
			rowOff := dataOff + srcY*stride
			for x := 0; x < w; x++ {
				var c color.RGBA
				switch {
				case bpp <= 8:
					per := 8 / bpp
					b := raw[rowOff+x/per]
					idx := (b >> (8 - bpp*(x%per+1))) & ((1 << bpp) - 1)
					c = pal[idx]
				case bpp == 24:
					o := rowOff + x*3
					c = color.RGBA{R: raw[o+2], G: raw[o+1], B: raw[o], A: 255}
				default: // 32 bits
					o := rowOff + x*4
					a := raw[o+3]
					if a == 0 {
						a = 255
					}
					c = color.RGBA{R: raw[o+2], G: raw[o+1], B: raw[o], A: 255}
					if a != 0 {
						c.A = a
					}
				}
				out.SetRGBA(x, y, c)
			}
		}
	}
	return out, nil
}

// decodificaRLE8 expande una fila BI_RLE8 sobre la imagen RGBA.
func decodificaRLE8(raw []byte, off int, out *image.RGBA, pal []color.RGBA) error {
	b := out.Bounds()
	x, y := 0, 0
	for off+1 < len(raw) {
		n := int(raw[off])
		val := raw[off+1]
		off += 2
		switch {
		case n > 0:
			for i := 0; i < n && x < b.Dx(); i++ {
				out.SetRGBA(x, y, pal[val])
				x++
			}
		case val == 0: // fin de linea
			x = 0
			y++
			if y >= b.Dy() {
				return nil
			}
		case val == 1: // fin de bitmap
			return nil
		case val == 2: // delta
			if off+1 >= len(raw) {
				return fmt.Errorf("RLE8 truncado")
			}
			dx := int(raw[off])
			dy := int(raw[off+1])
			off += 2
			x += dx
			y += dy
			if y >= b.Dy() {
				return nil
			}
		default:
			for i := 0; i < int(val) && x < b.Dx(); i++ {
				if off >= len(raw) {
					return fmt.Errorf("RLE8 truncado")
				}
				out.SetRGBA(x, y, pal[raw[off]])
				off++
				x++
			}
			if val%2 == 1 { // los literales se alinean a palabra
				off++
			}
		}
	}
	return nil
}

// LoadEmbeddedBMPFrame extrae el frame `frame` (de w x h px) de una tira BMP
// embebida y devuelve una imagen RGBA donde el rosa (255,128,255) —el color de
// transparencia de las tiras de toolbar del WinOLS— queda como canal alfa 0.
//
// Las tiras de toolbar del WinOLS 5.87 son bmp-813__0x0407.bmp (416x16 = 26
// frames de 16x16, barra "Navegacion") y bmp-812__0x0407.bmp (320x16 = 20
// frames, barra "Mapas"). Ver _lab\AGY-HOJA-587.png.
func LoadEmbeddedBMPFrame(name string, frame, w, h int) (*image.RGBA, error) {
	img, err := LoadEmbeddedBMP(name)
	if err != nil {
		return nil, err
	}
	b := img.Bounds()
	x0 := frame * w
	if x0 < 0 || x0+w > b.Dx() {
		return nil, fmt.Errorf("frame %d fuera de rango en %s (%dx%d)", frame, name, b.Dx(), b.Dy())
	}
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h && y < b.Dy(); y++ {
		for x := 0; x < w; x++ {
			c := img.RGBAAt(x0+x, y)
			if c.R == 255 && c.G == 128 && c.B == 255 {
				continue // rosa = transparente
			}
			out.SetRGBA(x, y, c)
		}
	}
	return out, nil
}

// recortaTinta devuelve el recorte de la caja con tinta (alpha > 0) de una
// imagen. Sirve para ajustar un recurso a la caja medida en la referencia:
// el WinOLS dibuja el icono dentro de un frame de 16x16 y el glifo no ocupa
// el frame entero.
func recortaTinta(src image.Image) (image.Image, bool) {
	b := src.Bounds()
	minX, minY := b.Max.X, b.Max.Y
	maxX, maxY := b.Min.X, b.Min.Y
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if _, _, _, a := src.At(x, y).RGBA(); a > 0 {
				if x < minX {
					minX = x
				}
				if y < minY {
					minY = y
				}
				if x > maxX {
					maxX = x
				}
				if y > maxY {
					maxY = y
				}
			}
		}
	}
	if minX > maxX || minY > maxY {
		return nil, false
	}
	out := image.NewRGBA(image.Rect(0, 0, maxX-minX+1, maxY-minY+1))
	for y := 0; y < out.Bounds().Dy(); y++ {
		for x := 0; x < out.Bounds().Dx(); x++ {
			out.Set(x, y, src.At(minX+x, minY+y))
		}
	}
	return out, true
}

// DrawImageScaled compone src en dst en el rectangulo (dx, dy, dw, dh) con alpha-blending.
func DrawImageScaled(dst *image.RGBA, src image.Image, dx, dy, dw, dh int) {
	if src == nil || dw <= 0 || dh <= 0 {
		return
	}
	sb := src.Bounds()
	sw, sh := sb.Dx(), sb.Dy()
	if sw <= 0 || sh <= 0 {
		return
	}
	db := dst.Bounds()
	for y := 0; y < dh; y++ {
		ty := dy + y
		if ty < db.Min.Y || ty >= db.Max.Y {
			continue
		}
		sy := sb.Min.Y + (y*sh)/dh
		for x := 0; x < dw; x++ {
			tx := dx + x
			if tx < db.Min.X || tx >= db.Max.X {
				continue
			}
			sx := sb.Min.X + (x*sw)/dw
			sr, sg, sbv, sa := src.At(sx, sy).RGBA()
			a := uint8(sa >> 8)
			if a == 0 {
				continue
			}
			r8, g8, b8 := uint8(sr>>8), uint8(sg>>8), uint8(sbv>>8)
			if a == 255 {
				dst.SetRGBA(tx, ty, color.RGBA{R: r8, G: g8, B: b8, A: 255})
			} else {
				bg := dst.RGBAAt(tx, ty)
				inv := 255 - uint32(a)
				nr := uint8((uint32(r8)*uint32(a) + uint32(bg.R)*inv) / 255)
				ng := uint8((uint32(g8)*uint32(a) + uint32(bg.G)*inv) / 255)
				nb := uint8((uint32(b8)*uint32(a) + uint32(bg.B)*inv) / 255)
				dst.SetRGBA(tx, ty, color.RGBA{R: nr, G: ng, B: nb, A: 255})
			}
		}
	}
}

// ScaleNearestImage devuelve una copia de src escalada a (w, h) con vecino mas
// cercano. Es la escala que usa el WinOLS real (125 % de DPI): sin interpolar.
func ScaleNearestImage(src image.Image, w, h int) *image.RGBA {
	sb := src.Bounds()
	sw, sh := sb.Dx(), sb.Dy()
	if sw <= 0 || sh <= 0 || w <= 0 || h <= 0 {
		return nil
	}
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		sy := sb.Min.Y + y*sh/h
		for x := 0; x < w; x++ {
			sx := sb.Min.X + x*sw/w
			r, g, b, a := src.At(sx, sy).RGBA()
			out.SetRGBA(x, y, color.RGBA{R: uint8(r >> 8), G: uint8(g >> 8), B: uint8(b >> 8), A: uint8(a >> 8)})
		}
	}
	return out
}

// GrisDesactivado587 aplica la transformacion que el WinOLS 5.87 hace sobre los
// iconos de la toolbar cuando el boton esta DESACTIVADO: desatura el color a
// gris comprimiendo la luminosidad.
//
// Medido sobre la referencia real (tools\gris_v65.py, solo huecos con
// IoU >= 0.74 de la mascara, emparejando color de origen con color de destino):
//
//	(255,255,255) -> 180    (0,0,128) -> 84     (0,0,54) -> 65
//	(0,0,56)      ->  66    (0,0,0)   -> 52     (20,15,255) -> 120
//	(255,255,0)   -> 116    (26,83,20)-> 78
//
// Los ocho puntos encajan en gris = 52 + 0.25*(max+min) con un error maximo de
// 1 (el (0,0,54)), es decir la luminosidad HSL pasa de L a 0.204 + 0.5*L.
func GrisDesactivado587(c color.RGBA) color.RGBA {
	r, g, b := int(c.R), int(c.G), int(c.B)
	mx, mn := r, r
	if g > mx {
		mx = g
	}
	if b > mx {
		mx = b
	}
	if g < mn {
		mn = g
	}
	if b < mn {
		mn = b
	}
	// +2 antes de dividir = redondeo a la media (0.5 hacia arriba)
	v := 52 + (mx+mn+2)/4
	if v > 255 {
		v = 255
	}
	if v < 0 {
		v = 0
	}
	return color.RGBA{R: uint8(v), G: uint8(v), B: uint8(v), A: c.A}
}

// toolbarIconMap asocia cada accion de la barra a un RECURSO ORIGINAL embebido
// de WinOLS 5.87.
//
// OJO (medido el 2026-12-01; hojas _lab\v50-sueltos.png y v50-tiras.png): los
// ficheros con id numerico 0x0409 NO son todos tiras de skin Office2007. Los
// ids 17050, 17051, 17053, 17054, 17055, 17057, 17067, 17137 y 17139 son
// ICONOS SUELTOS (16x16, 13x12, 15x15, 12x12), mientras que 17080, 17110,
// 17114, 17284, 17286, 17304, 17305 y 17308 son tiras. Antes de usar un id hay
// que mirar su dimension real.
var toolbarIconMap = map[string]string{
	// caption de la ventana: el icono de aplicacion del WinOLS 5 (17050, 16x16)
	"app": "17050__0x0409.png",
	// panel izquierdo: documento, carpeta, aspa, ayuda
	"open": "17051__0x0409.png", // pagina/documento
	"save": "17053__0x0409.png", // carpeta
	"hex":  "17054__0x0409.png", // aspa roja
	"2d":   "17055__0x0409.png",
	"3d":   "17057__0x0409.png",
	"ck":   "17067__0x0409.png",
	"qf":   "17137__0x0409.png",
	"em":   "17139__0x0409.png", // interrogante azul
}
