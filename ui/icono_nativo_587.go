//go:build windows

package ui

// Native main window icon loader.
//
// Applies the embedded multi-resolution application icon (16/32/48/256 px)
// to the Win32 main window via WM_SETICON without modifying win32_windows.go.

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"syscall"
	"time"
	"unsafe"
)

var (
	procCreateIconIndirect587 = syscall.NewLazyDLL("user32.dll").NewProc("CreateIconIndirect")
	procFindWindowW587        = syscall.NewLazyDLL("user32.dll").NewProc("FindWindowW")
	procSendMessageW587       = syscall.NewLazyDLL("user32.dll").NewProc("SendMessageW")
	procCreateDIBSection587   = syscall.NewLazyDLL("gdi32.dll").NewProc("CreateDIBSection")
	procCreateBitmap587       = syscall.NewLazyDLL("gdi32.dll").NewProc("CreateBitmap")
	procSetDIBits587          = syscall.NewLazyDLL("gdi32.dll").NewProc("SetDIBits")
	procDeleteObject587       = syscall.NewLazyDLL("gdi32.dll").NewProc("DeleteObject")
)

// recursoIconoApp587 es el grupo de iconos del WinOLS 5 (el "5" con el arco
// iris) dentro del corpus embebido.
const recursoIconoApp587 = "recursos/icons/grupo-128__0x0407.ico"

const (
	wmSetIcon587 = 0x0080
	iconSmall587 = 0
	iconBig587   = 1
)

// iconoInfo587 es la estructura ICONINFO de Win32.
type iconoInfo587 struct {
	fIcon    uint32
	xHotspot uint32
	yHotspot uint32
	hbmMask  syscall.Handle
	hbmColor syscall.Handle
}

// bitmapInfoHeader587 es la cabecera BITMAPINFOHEADER de Win32.
type bitmapInfoHeader587 struct {
	size          uint32
	width         int32
	height        int32
	planes        uint16
	bitCount      uint16
	compression   uint32
	sizeImage     uint32
	xPelsPerMeter int32
	yPelsPerMeter int32
	clrUsed       uint32
	clrImportant  uint32
}

// AplicaIconoNativo587 deja el icono de aplicacion del WinOLS 5 en la
// ventana principal. Se puede llamar en cualquier momento: si la ventana
// todavia no existe, reintenta durante unos segundos en segundo plano.
//
// Devuelve true si el icono quedo puesto.
func AplicaIconoNativo587(titulo string) bool {
	clase, err := syscall.UTF16PtrFromString("BinolsWindowClass")
	if err != nil {
		return false
	}
	txt, err := syscall.UTF16PtrFromString(titulo)
	if err != nil {
		return false
	}
	hwnd, _, _ := procFindWindowW587.Call(
		uintptr(unsafe.Pointer(clase)),
		uintptr(unsafe.Pointer(txt)),
	)
	if hwnd == 0 {
		return false
	}
	grande, err := creaIconoDesdeICO587(recursoIconoApp587, 32)
	if err != nil {
		return false
	}
	pequeno, err := creaIconoDesdeICO587(recursoIconoApp587, 16)
	if err != nil {
		return false
	}
	procSendMessageW587.Call(hwnd, wmSetIcon587, iconBig587, uintptr(grande))
	procSendMessageW587.Call(hwnd, wmSetIcon587, iconSmall587, uintptr(pequeno))
	return true
}

// AplicaIconoNativoAsync587 busca la ventana principal en segundo plano y le
// pone el icono en cuanto aparece. La ventana se crea DESPUES de generar la
// imagen (ver win32_windows.go: RenderDialog va antes de CreateWindowExW), asi
// que desde el render solo se puede encolar el trabajo.
func AplicaIconoNativoAsync587(titulo string) {
	go func() {
		for i := 0; i < 80; i++ {
			if AplicaIconoNativo587(titulo) {
				return
			}
			time.Sleep(100 * time.Millisecond)
		}
	}()
}

// LoadEmbeddedICOImagen devuelve la imagen de tamano `lado` de un .ico del
// corpus embebido (recursos/icons). Se usa para pintar el icono de la caption
// en la captura, que es el mismo logo del WinOLS 5.
func LoadEmbeddedICOImagen(nombre string, lado int) (image.Image, error) {
	raw, err := RecursosFS.ReadFile("recursos/icons/" + nombre)
	if err != nil {
		return nil, err
	}
	imgs, err := decodificaICO587(raw)
	if err != nil {
		return nil, err
	}
	for _, im := range imgs {
		b := im.Bounds()
		if b.Dx() == lado && b.Dy() == lado {
			return im, nil
		}
	}
	if len(imgs) > 0 {
		return imgs[0], nil
	}
	return nil, fmt.Errorf("sin imagenes en %s", nombre)
}

// creaIconoDesdeICO587 extrae del .ico embebido la imagen del tamano pedido y
// devuelve un HICON (HBITMAP de color 32 bits + mascara monocroma).
func creaIconoDesdeICO587(ruta string, lado int) (syscall.Handle, error) {
	raw, err := RecursosFS.ReadFile(ruta)
	if err != nil {
		return 0, err
	}
	imgs, err := decodificaICO587(raw)
	if err != nil {
		return 0, err
	}
	var mejor image.Image
	for _, im := range imgs {
		b := im.Bounds()
		if b.Dx() == lado && b.Dy() == lado {
			mejor = im
			break
		}
	}
	if mejor == nil {
		// el mas grande que haya
		for _, im := range imgs {
			b := im.Bounds()
			if mejor == nil || b.Dx() > mejor.Bounds().Dx() {
				mejor = im
			}
		}
	}
	if mejor == nil {
		return 0, fmt.Errorf("sin imagenes en %s", ruta)
	}
	return creaHIcon587(mejor)
}

// creaHIcon587 construye un HICON a partir de una imagen RGBA.
func creaHIcon587(src image.Image) (syscall.Handle, error) {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return 0, fmt.Errorf("imagen vacia")
	}

	// --- bitmap de color: DIB de 32 bits con alfa ---
	bi := bitmapInfoHeader587{
		size:        uint32(unsafe.Sizeof(bitmapInfoHeader587{})),
		width:       int32(w),
		height:      -int32(h), // de arriba abajo
		planes:      1,
		bitCount:    32,
		compression: 0,
	}
	var bits unsafe.Pointer
	hbmpColor, _, _ := procCreateDIBSection587.Call(
		0,
		uintptr(unsafe.Pointer(&bi)),
		0, // DIB_RGB_COLORS
		uintptr(unsafe.Pointer(&bits)),
		0, 0,
	)
	if hbmpColor == 0 || bits == nil {
		return 0, fmt.Errorf("CreateDIBSection fallo")
	}
	dst := unsafe.Slice((*byte)(bits), w*h*4)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			r, g, bb, a := src.At(b.Min.X+x, b.Min.Y+y).RGBA()
			o := (y*w + x) * 4
			dst[o+0] = uint8(bb >> 8)
			dst[o+1] = uint8(g >> 8)
			dst[o+2] = uint8(r >> 8)
			dst[o+3] = uint8(a >> 8)
		}
	}

	// --- mascara monocroma: todo a 0 (nada enmascarado; manda el alfa) ---
	hbmpMask, _, _ := procCreateBitmap587.Call(uintptr(w), uintptr(h), 1, 1, 0)
	if hbmpMask == 0 {
		procDeleteObject587.Call(uintptr(hbmpColor))
		return 0, fmt.Errorf("CreateBitmap fallo")
	}
	strideMask := ((w + 31) / 32) * 4
	mascara := make([]byte, strideMask*h)
	biMask := bitmapInfoHeader587{
		size:        uint32(unsafe.Sizeof(bitmapInfoHeader587{})),
		width:       int32(w),
		height:      -int32(h),
		planes:      1,
		bitCount:    1,
		compression: 0,
		clrUsed:     2,
	}
	// SetDIBits con 1 bpp: la paleta (2 entradas) va detras de la cabecera
	pal := make([]byte, 8) // negro y blanco
	infoMask := make([]byte, 40+8)
	copy(infoMask[0:40], (*[40]byte)(unsafe.Pointer(&biMask))[:])
	procSetDIBits587.Call(
		0,
		uintptr(hbmpMask),
		0, uintptr(h),
		uintptr(unsafe.Pointer(&mascara[0])),
		uintptr(unsafe.Pointer(&infoMask[0])),
		0,
	)
	_ = pal

	ii := iconoInfo587{
		fIcon:    1,
		hbmMask:  syscall.Handle(hbmpMask),
		hbmColor: syscall.Handle(hbmpColor),
	}
	hicon, _, _ := procCreateIconIndirect587.Call(uintptr(unsafe.Pointer(&ii)))
	if hicon == 0 {
		procDeleteObject587.Call(uintptr(hbmpColor))
		procDeleteObject587.Call(uintptr(hbmpMask))
		return 0, fmt.Errorf("CreateIconIndirect fallo")
	}
	return syscall.Handle(hicon), nil
}

// decodificaICO587 decodifica un .ico (contenedor ICONDIR) a imagenes RGBA.
// Admite imagenes PNG y DIB (1/4/8/16/24/32 bits con paleta).
func decodificaICO587(raw []byte) ([]image.Image, error) {
	if len(raw) < 6 {
		return nil, fmt.Errorf("ico demasiado corto")
	}
	if binary.LittleEndian.Uint16(raw[0:2]) != 0 || binary.LittleEndian.Uint16(raw[2:4]) != 1 {
		return nil, fmt.Errorf("no es un ico")
	}
	n := int(binary.LittleEndian.Uint16(raw[4:6]))
	var out []image.Image
	for i := 0; i < n; i++ {
		o := 6 + i*16
		if o+16 > len(raw) {
			break
		}
		tam := int(binary.LittleEndian.Uint32(raw[o+8 : o+12]))
		off := int(binary.LittleEndian.Uint32(raw[o+12 : o+16]))
		if off < 0 || off+tam > len(raw) {
			continue
		}
		datos := raw[off : off+tam]
		if len(datos) > 8 && bytes.Equal(datos[1:4], []byte("PNG")) {
			im, err := png.Decode(bytes.NewReader(datos))
			if err == nil {
				out = append(out, im)
			}
			continue
		}
		im, err := decodificaDIB587(datos)
		if err == nil {
			out = append(out, im)
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("ico sin imagenes utilizables")
	}
	return out, nil
}

// decodificaDIB587 decodifica el DIB de un .ico (BITMAPINFOHEADER + paleta +
// pixeles XOR + mascara AND) a una imagen RGBA.
func decodificaDIB587(d []byte) (*image.RGBA, error) {
	if len(d) < 40 {
		return nil, fmt.Errorf("dib demasiado corto")
	}
	bi := bitmapInfoHeader587{
		size:        binary.LittleEndian.Uint32(d[0:4]),
		width:       int32(binary.LittleEndian.Uint32(d[4:8])),
		height:      int32(binary.LittleEndian.Uint32(d[8:12])),
		planes:      binary.LittleEndian.Uint16(d[12:14]),
		bitCount:    binary.LittleEndian.Uint16(d[14:16]),
		compression: binary.LittleEndian.Uint32(d[16:20]),
		clrUsed:     binary.LittleEndian.Uint32(d[32:36]),
	}
	w := int(bi.width)
	h := int(bi.height)
	if w <= 0 || h == 0 {
		return nil, fmt.Errorf("dib con dimensiones invalidas")
	}
	topDown := h < 0
	if topDown {
		h = -h
	}
	// en un .ico el alto del DIB es el doble: XOR + mascara AND
	alto := h
	if alto*2 <= 4096 {
		alto = h // se usa solo la mitad superior (los pixeles)
	}
	bpp := int(bi.bitCount)
	pal := make([]color.RGBA, 256)
	p0 := int(bi.size)
	if bpp <= 8 {
		ncol := int(bi.clrUsed)
		if ncol == 0 {
			ncol = 1 << bpp
		}
		for i := 0; i < ncol && i < 256; i++ {
			o := p0 + i*4
			if o+3 >= len(d) {
				break
			}
			pal[i] = color.RGBA{R: d[o+2], G: d[o+1], B: d[o], A: 255}
		}
	}
	stride := ((w*bpp + 31) / 32) * 4
	out := image.NewRGBA(image.Rect(0, 0, w, alto))
	for y := 0; y < alto; y++ {
		srcY := alto - 1 - y
		if topDown {
			srcY = y
		}
		base := p0
		if bpp <= 8 {
			base = p0 + int(bi.clrUsed)*4
			if bi.clrUsed == 0 {
				base = p0 + (1 << bpp)*4
			}
		}
		rowOff := base + srcY*stride
		for x := 0; x < w; x++ {
			var c color.RGBA
			switch {
			case bpp == 32:
				o := rowOff + x*4
				if o+3 >= len(d) {
					continue
				}
				c = color.RGBA{R: d[o+2], G: d[o+1], B: d[o], A: d[o+3]}
			case bpp == 24:
				o := rowOff + x*3
				if o+2 >= len(d) {
					continue
				}
				c = color.RGBA{R: d[o+2], G: d[o+1], B: d[o], A: 255}
			case bpp == 8:
				o := rowOff + x
				if o >= len(d) {
					continue
				}
				c = pal[d[o]]
			case bpp == 4:
				o := rowOff + x/2
				if o >= len(d) {
					continue
				}
				idx := d[o]
				if x%2 == 0 {
					idx >>= 4
				} else {
					idx &= 0x0F
				}
				c = pal[idx]
			case bpp == 1:
				o := rowOff + x/8
				if o >= len(d) {
					continue
				}
				bit := (d[o] >> (7 - uint(x%8))) & 1
				if bit == 1 {
					c = color.RGBA{R: 0, G: 0, B: 0, A: 255}
				} else {
					c = color.RGBA{R: 255, G: 255, B: 255, A: 255}
				}
			default:
				return nil, fmt.Errorf("bpp no soportado: %d", bpp)
			}
			out.SetRGBA(x, y, c)
		}
	}
	return out, nil
}
