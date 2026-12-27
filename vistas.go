package binols

import (
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"strings"
)

// MapaTabla representa una tabla 2D de calibracion preparada para las vistas 2D y 3D.
type MapaTabla struct {
	Nombre  string
	Unidad  string
	Nx      int
	Ny      int
	EjeX    []float64
	EjeY    []float64
	NombreX string
	NombreY string
	Valores []float64
	Min     float64
	Max     float64
}

// Valor devuelve el valor de la celda (x, y).
func (m *MapaTabla) Valor(x, y int) float64 {
	idx := x + m.Nx*y
	if idx < 0 || idx >= len(m.Valores) {
		return 0
	}
	return m.Valores[idx]
}

// Celdas devuelve el numero total de celdas.
func (m *MapaTabla) Celdas() int { return m.Nx * m.Ny }

// TablaDe prepara la tabla 2D de un mapa de la ECU (orden ASAP2: x + nx*y).
func TablaDe(ecu *Ecu, img *MemoryImage, nombre string) (*MapaTabla, bool) {
	c := ecu.Characteristic(nombre)
	if c == nil || len(c.Dims) < 2 || c.Address == nil {
		return nil, false
	}
	dir := *c.Address
	nx, ny := c.Dims[0], c.Dims[1]
	if nx <= 0 || ny <= 0 {
		return nil, false
	}
	nbytes := c.Format.Tamano()
	valores := make([]float64, 0, nx*ny)
	for y := 0; y < ny; y++ {
		for x := 0; x < nx; x++ {
			d := dir + uint64(x+nx*y)*uint64(nbytes)
			v, err := LeerValor(img, d, c.Format, c.ByteOrder, nbytes)
			if err != nil {
				return nil, false
			}
			switch v.Kind {
			case ValorEntero:
				valores = append(valores, float64(v.Entero))
			case ValorReal:
				valores = append(valores, v.Real)
			default:
				return nil, false
			}
		}
	}
	nombreX, ejeX := ejeParaMapa(ecu, nombre, 0, nx)
	nombreY, ejeY := ejeParaMapa(ecu, nombre, 1, ny)

	minV, maxV := math.Inf(1), math.Inf(-1)
	for _, v := range valores {
		if v < minV {
			minV = v
		}
		if v > maxV {
			maxV = v
		}
	}
	if math.IsInf(minV, 0) || math.IsNaN(minV) || math.IsInf(maxV, 0) || math.IsNaN(maxV) {
		return nil, false
	}
	if math.Abs(maxV-minV) < 1e-15 {
		maxV = minV + 1.0
	}
	return &MapaTabla{
		Nombre:  c.Nombre,
		Unidad:  c.Unit,
		Nx:      nx,
		Ny:      ny,
		EjeX:    ejeX,
		EjeY:    ejeY,
		NombreX: nombreX,
		NombreY: nombreY,
		Valores: valores,
		Min:     minV,
		Max:     maxV,
	}, true
}

func ejeParaMapa(ecu *Ecu, caracteristica string, pos, n int) (string, []float64) {
	for i := range ecu.Mapas {
		m := &ecu.Mapas[i]
		match := false
		for _, rc := range m.RefCharacteristic {
			if strings.EqualFold(rc, caracteristica) {
				match = true
				break
			}
		}
		if !match || pos >= len(m.RefAxis) || m.RefAxis[pos] == "" {
			continue
		}
		nombreEje := m.RefAxis[pos]
		for j := range ecu.Ejes {
			if strings.EqualFold(ecu.Ejes[j].Nombre, nombreEje) && len(ecu.Ejes[j].Points) == n {
				cp := make([]float64, n)
				copy(cp, ecu.Ejes[j].Points)
				return ecu.Ejes[j].Nombre, cp
			}
		}
	}
	indices := make([]float64, n)
	for i := 0; i < n; i++ {
		indices[i] = float64(i)
	}
	if pos == 0 {
		return "eje X", indices
	}
	return "eje Y", indices
}

// --- Rampa de color WinOLS (azul -> cian -> verde -> amarillo -> rojo) ---

type Rgb struct {
	R, G, B uint8
}

func (c Rgb) Luminancia() float64 {
	return 0.2126*float64(c.R) + 0.7152*float64(c.G) + 0.0722*float64(c.B)
}

func (c Rgb) RGBA() color.RGBA {
	return color.RGBA{R: c.R, G: c.G, B: c.B, A: 255}
}

var paradasColor = [5]Rgb{
	{0, 0, 200},
	{0, 190, 255},
	{0, 200, 0},
	{255, 230, 0},
	{220, 0, 0},
}

// ColorDe devuelve el color de un valor dentro de [min, max].
func ColorDe(valor, minV, maxV float64) Rgb {
	rango := maxV - minV
	t := 0.0
	if math.Abs(rango) >= 1e-15 {
		t = clampF64((valor-minV)/rango, 0, 1)
	}
	escala := t * float64(len(paradasColor)-1)
	i := int(math.Floor(escala))
	j := i + 1
	if j >= len(paradasColor) {
		j = len(paradasColor) - 1
	}
	f := escala - float64(i)
	a, b := paradasColor[i], paradasColor[j]
	return Rgb{
		R: uint8(math.Round(float64(a.R) + (float64(b.R)-float64(a.R))*f)),
		G: uint8(math.Round(float64(a.G) + (float64(b.G)-float64(a.G))*f)),
		B: uint8(math.Round(float64(a.B) + (float64(b.B)-float64(a.B))*f)),
	}
}

// TextoSobre elige negro o blanco segun la luminancia del fondo.
func TextoSobre(fondo Rgb) Rgb {
	if fondo.Luminancia() > 140.0 {
		return Rgb{0, 0, 0}
	}
	return Rgb{255, 255, 255}
}

// PasoLeyenda representa un paso de la leyenda de color.
type PasoLeyenda struct {
	Valor float64
	Color Rgb
}

// Leyenda genera n pasos de min a max con su color.
func Leyenda(minV, maxV float64, n int) []PasoLeyenda {
	if n < 2 {
		n = 2
	}
	out := make([]PasoLeyenda, n)
	for i := 0; i < n; i++ {
		t := float64(i) / float64(n-1)
		v := minV + (maxV-minV)*t
		out[i] = PasoLeyenda{Valor: v, Color: ColorDe(v, minV, maxV)}
	}
	return out
}

// --- Proyeccion 3D ---

const ExageracionZ float32 = 1.6

type Vista3D struct {
	Escala      float32
	Inclinacion float32
	Giro        float32
	CentroX     float32
	CentroY     float32
}

func Vista3DDefecto() Vista3D {
	return Vista3D{
		Escala:      26.0,
		Inclinacion: 0.9,
		Giro:        0.6,
	}
}

// AlturasMalla calcula la altura normalizada (0..1) por esquina (nx+1 x ny+1).
func AlturasMalla(m *MapaTabla) []float64 {
	h := make([]float64, (m.Nx+1)*(m.Ny+1))
	rango := m.Max - m.Min
	if math.Abs(rango) < 1e-15 {
		rango = 1.0
	}
	for y := 0; y < m.Ny; y++ {
		for x := 0; x < m.Nx; x++ {
			v := (m.Valor(x, y) - m.Min) / rango
			corners := [4][2]int{{x, y}, {x + 1, y}, {x, y + 1}, {x + 1, y + 1}}
			for _, c := range corners {
				h[c[0]+(m.Nx+1)*c[1]] += v / 4.0
			}
		}
	}
	return h
}

// Encajar3D calcula la vista 3D que encaja exactamente la malla en ancho x alto.
func Encajar3D(m *MapaTabla, alturas []float64, inclinacion, giro, ancho, alto, margen float32) Vista3D {
	s := float32(math.Sin(float64(giro)))
	c := float32(math.Cos(float64(giro)))
	si := float32(math.Sin(float64(inclinacion)))
	ci := float32(math.Cos(float64(inclinacion)))
	minX, maxX := float32(math.Inf(1)), float32(math.Inf(-1))
	minY, maxY := float32(math.Inf(1)), float32(math.Inf(-1))
	for cy := 0; cy <= m.Ny; cy++ {
		for cx := 0; cx <= m.Nx; cx++ {
			x := float32(cx) - float32(m.Nx)/2.0
			y := float32(cy) - float32(m.Ny)/2.0
			idx := cx + (m.Nx+1)*cy
			var z float32
			if idx < len(alturas) {
				z = float32(alturas[idx])
			}
			xg := x*c - y*s
			yg := x*s + y*c
			px := xg
			py := -(yg*ci + z*si*ExageracionZ)
			if px < minX {
				minX = px
			}
			if px > maxX {
				maxX = px
			}
			if py < minY {
				minY = py
			}
			if py > maxY {
				maxY = py
			}
		}
	}
	w := maxX - minX
	if w < 1e-3 {
		w = 1e-3
	}
	h := maxY - minY
	if h < 1e-3 {
		h = 1e-3
	}
	dispX := ancho - 2*margen
	if dispX < 20 {
		dispX = 20
	}
	dispY := alto - 2*margen
	if dispY < 20 {
		dispY = 20
	}
	escala := dispX / w
	if dispY/h < escala {
		escala = dispY / h
	}
	if escala < 0.5 {
		escala = 0.5
	} else if escala > 64.0 {
		escala = 64.0
	}
	cx := (minX + maxX) / 2.0
	cy := (minY + maxY) / 2.0
	return Vista3D{
		Escala:      escala,
		Inclinacion: inclinacion,
		Giro:        giro,
		CentroX:     -cx * escala,
		CentroY:     -cy * escala,
	}
}

// Proyectar3D proyecta un punto (x, y, z) a coordenadas de pantalla.
func Proyectar3D(vista Vista3D, x, y, z, ancho, alto float32) (float32, float32) {
	s := float32(math.Sin(float64(vista.Giro)))
	c := float32(math.Cos(float64(vista.Giro)))
	si := float32(math.Sin(float64(vista.Inclinacion)))
	ci := float32(math.Cos(float64(vista.Inclinacion)))
	xg := x*c - y*s
	yg := x*s + y*c
	px := ancho/2.0 + vista.CentroX + xg*vista.Escala
	py := alto/2.0 + vista.CentroY - (yg*vista.Escala*ci + z*vista.Escala*si*ExageracionZ)
	return px, py
}

// Sombreado3D calcula el factor de iluminacion de una celda segun su pendiente.
func Sombreado3D(m *MapaTabla, x, y int) float64 {
	sample := func(dx, dy int) float64 {
		nx := x + dx
		if nx < 0 {
			nx = 0
		} else if nx >= m.Nx {
			nx = m.Nx - 1
		}
		ny := y + dy
		if ny < 0 {
			ny = 0
		} else if ny >= m.Ny {
			ny = m.Ny - 1
		}
		return m.Valor(nx, ny)
	}
	gx := (sample(1, 0) - sample(-1, 0)) / 2.0
	gy := (sample(0, 1) - sample(0, -1)) / 2.0
	rango := math.Abs(m.Max - m.Min)
	if rango < 1.0 {
		rango = 1.0
	}
	pendiente := math.Hypot(gx, gy) / rango
	if pendiente > 1.0 {
		pendiente = 1.0
	}
	return clampF64(0.75+0.4*(1.0-pendiente), 0.6, 1.2)
}

// ConLuz aplica un factor de luz a un color RGB.
func ConLuz(c Rgb, factor float64) Rgb {
	return Rgb{
		R: uint8(clampF64(math.Round(float64(c.R)*factor), 0, 255)),
		G: uint8(clampF64(math.Round(float64(c.G)*factor), 0, 255)),
		B: uint8(clampF64(math.Round(float64(c.B)*factor), 0, 255)),
	}
}

// --- Renderizado PNG sin dependencias externas (tabla 2D + superficie 3D) ---

var font3x5 = map[rune][5]byte{
	'0': {0b111, 0b101, 0b101, 0b101, 0b111},
	'1': {0b010, 0b110, 0b010, 0b010, 0b111},
	'2': {0b111, 0b001, 0b111, 0b100, 0b111},
	'3': {0b111, 0b001, 0b111, 0b001, 0b111},
	'4': {0b101, 0b101, 0b111, 0b001, 0b001},
	'5': {0b111, 0b100, 0b111, 0b001, 0b111},
	'6': {0b111, 0b100, 0b111, 0b101, 0b111},
	'7': {0b111, 0b001, 0b010, 0b010, 0b010},
	'8': {0b111, 0b101, 0b111, 0b101, 0b111},
	'9': {0b111, 0b101, 0b111, 0b001, 0b111},
	'-': {0b000, 0b000, 0b111, 0b000, 0b000},
	'.': {0b000, 0b000, 0b000, 0b000, 0b010},
	':': {0b000, 0b010, 0b000, 0b010, 0b000},
	'_': {0b000, 0b000, 0b000, 0b000, 0b111},
	' ': {0b000, 0b000, 0b000, 0b000, 0b000},
	'A': {0b010, 0b101, 0b111, 0b101, 0b101},
	'B': {0b110, 0b101, 0b110, 0b101, 0b110},
	'C': {0b111, 0b100, 0b100, 0b100, 0b111},
	'D': {0b110, 0b101, 0b101, 0b101, 0b110},
	'E': {0b111, 0b100, 0b110, 0b100, 0b111},
	'F': {0b111, 0b100, 0b110, 0b100, 0b100},
	'G': {0b111, 0b100, 0b101, 0b101, 0b111},
	'H': {0b101, 0b101, 0b111, 0b101, 0b101},
	'I': {0b111, 0b010, 0b010, 0b010, 0b111},
	'J': {0b001, 0b001, 0b001, 0b101, 0b111},
	'K': {0b101, 0b101, 0b110, 0b101, 0b101},
	'L': {0b100, 0b100, 0b100, 0b100, 0b111},
	'M': {0b101, 0b111, 0b101, 0b101, 0b101},
	'N': {0b111, 0b101, 0b101, 0b101, 0b101},
	'O': {0b111, 0b101, 0b101, 0b101, 0b111},
	'P': {0b111, 0b101, 0b111, 0b100, 0b100},
	'Q': {0b111, 0b101, 0b101, 0b111, 0b001},
	'R': {0b111, 0b101, 0b110, 0b101, 0b101},
	'S': {0b111, 0b100, 0b111, 0b001, 0b111},
	'T': {0b111, 0b010, 0b010, 0b010, 0b010},
	'U': {0b101, 0b101, 0b101, 0b101, 0b111},
	'V': {0b101, 0b101, 0b101, 0b101, 0b010},
	'W': {0b101, 0b101, 0b101, 0b111, 0b101},
	'X': {0b101, 0b101, 0b010, 0b101, 0b101},
	'Y': {0b101, 0b101, 0b010, 0b010, 0b010},
	'Z': {0b111, 0b001, 0b010, 0b100, 0b111},
}

func drawRect(img *image.RGBA, x0, y0, x1, y1 int, col color.RGBA) {
	b := img.Bounds()
	for y := y0; y < y1; y++ {
		if y < b.Min.Y || y >= b.Max.Y {
			continue
		}
		for x := x0; x < x1; x++ {
			if x < b.Min.X || x >= b.Max.X {
				continue
			}
			img.SetRGBA(x, y, col)
		}
	}
}

func drawBorder(img *image.RGBA, x0, y0, x1, y1 int, col color.RGBA) {
	drawRect(img, x0, y0, x1, y0+1, col)
	drawRect(img, x0, y1-1, x1, y1, col)
	drawRect(img, x0, y0, x0+1, y1, col)
	drawRect(img, x1-1, y0, x1, y1, col)
}

func drawText(img *image.RGBA, x, y int, s string, col color.RGBA, scale int) {
	curX := x
	for _, r := range strings.ToUpper(s) {
		g, ok := font3x5[r]
		if !ok {
			g = font3x5[' ']
		}
		for row := 0; row < 5; row++ {
			for colIdx := 0; colIdx < 3; colIdx++ {
				if (g[row]>>(2-colIdx))&1 != 0 {
					drawRect(img, curX+colIdx*scale, y+row*scale, curX+(colIdx+1)*scale, y+(row+1)*scale, col)
				}
			}
		}
		curX += 4 * scale
	}
}

func drawLine(img *image.RGBA, x0, y0, x1, y1 int, col color.RGBA) {
	dx := x1 - x0
	if dx < 0 {
		dx = -dx
	}
	dy := y1 - y0
	if dy < 0 {
		dy = -dy
	}
	sx := 1
	if x0 > x1 {
		sx = -1
	}
	sy := 1
	if y0 > y1 {
		sy = -1
	}
	err := dx - dy
	b := img.Bounds()
	for {
		if x0 >= b.Min.X && x0 < b.Max.X && y0 >= b.Min.Y && y0 < b.Max.Y {
			img.SetRGBA(x0, y0, col)
		}
		if x0 == x1 && y0 == y1 {
			break
		}
		e2 := 2 * err
		if e2 > -dy {
			err -= dy
			x0 += sx
		}
		if e2 < dx {
			err += dx
			y0 += sy
		}
	}
}

func fillQuad(img *image.RGBA, pts [4][2]float32, col color.RGBA) {
	minX, maxX := pts[0][0], pts[0][0]
	minY, maxY := pts[0][1], pts[0][1]
	for _, p := range pts[1:] {
		if p[0] < minX {
			minX = p[0]
		}
		if p[0] > maxX {
			maxX = p[0]
		}
		if p[1] < minY {
			minY = p[1]
		}
		if p[1] > maxY {
			maxY = p[1]
		}
	}
	b := img.Bounds()
	ix0, ix1 := int(math.Floor(float64(minX))), int(math.Ceil(float64(maxX)))
	iy0, iy1 := int(math.Floor(float64(minY))), int(math.Ceil(float64(maxY)))
	if ix0 < b.Min.X {
		ix0 = b.Min.X
	}
	if ix1 > b.Max.X-1 {
		ix1 = b.Max.X - 1
	}
	if iy0 < b.Min.Y {
		iy0 = b.Min.Y
	}
	if iy1 > b.Max.Y-1 {
		iy1 = b.Max.Y - 1
	}
	pointInTri := func(px, py float32, a, bb, c [2]float32) bool {
		d1 := (px-bb[0])*(a[1]-bb[1]) - (a[0]-bb[0])*(py-bb[1])
		d2 := (px-c[0])*(bb[1]-c[1]) - (bb[0]-c[0])*(py-c[1])
		d3 := (px-a[0])*(c[1]-a[1]) - (c[0]-a[0])*(py-a[1])
		hasNeg := d1 < 0 || d2 < 0 || d3 < 0
		hasPos := d1 > 0 || d2 > 0 || d3 > 0
		return !(hasNeg && hasPos)
	}
	for y := iy0; y <= iy1; y++ {
		for x := ix0; x <= ix1; x++ {
			px, py := float32(x)+0.5, float32(y)+0.5
			if pointInTri(px, py, pts[0], pts[1], pts[2]) || pointInTri(px, py, pts[0], pts[2], pts[3]) {
				img.SetRGBA(x, y, col)
			}
		}
	}
}

// RenderVista2DPNG genera una imagen PNG de la tabla 2D con ejes rotulados, color por valor y leyenda.
func RenderVista2DPNG(m *MapaTabla, ruta string) error {
	const (
		cellW  = 64
		cellH  = 34
		leftM  = 96
		topM   = 72
		rightM = 120
		botM   = 44
	)
	w := leftM + m.Nx*cellW + rightM
	h := topM + m.Ny*cellH + botM
	if h < 260 {
		h = 260
	}
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	bg := color.RGBA{22, 24, 29, 255}
	fg := color.RGBA{235, 238, 245, 255}
	hdr := color.RGBA{38, 42, 52, 255}
	grid := color.RGBA{18, 20, 24, 255}
	drawRect(img, 0, 0, w, h, bg)

	// Titulo y nombres de ejes
	drawText(img, 16, 14, fmt.Sprintf("2D %s %s", m.Nombre, m.Unidad), fg, 2)
	drawText(img, leftM, 36, fmt.Sprintf("X: %s", m.NombreX), fg, 1)
	drawText(img, 16, topM-14, fmt.Sprintf("Y:%s", m.NombreY), fg, 1)

	// Cabecera eje X
	for x := 0; x < m.Nx; x++ {
		x0 := leftM + x*cellW
		drawRect(img, x0, topM-22, x0+cellW, topM, hdr)
		drawBorder(img, x0, topM-22, x0+cellW, topM, grid)
		lbl := fmt.Sprintf("%.0f", m.EjeX[x])
		drawText(img, x0+6, topM-15, lbl, fg, 2)
	}

	// Filas + celdas
	for y := 0; y < m.Ny; y++ {
		y0 := topM + y*cellH
		drawRect(img, 12, y0, leftM, y0+cellH, hdr)
		drawBorder(img, 12, y0, leftM, y0+cellH, grid)
		drawText(img, 18, y0+11, fmt.Sprintf("%.0f", m.EjeY[y]), fg, 2)
		for x := 0; x < m.Nx; x++ {
			val := m.Valor(x, y)
			c := ColorDe(val, m.Min, m.Max)
			txt := TextoSobre(c)
			x0 := leftM + x*cellW
			drawRect(img, x0, y0, x0+cellW, y0+cellH, c.RGBA())
			drawBorder(img, x0, y0, x0+cellW, y0+cellH, grid)
			drawText(img, x0+6, y0+11, fmt.Sprintf("%.0f", val), txt.RGBA(), 2)
		}
	}

	// Leyenda de color a la derecha
	legX := leftM + m.Nx*cellW + 20
	pasos := Leyenda(m.Min, m.Max, 7)
	drawText(img, legX, topM-16, "LEYENDA", fg, 1)
	for i, p := range pasos {
		yy := topM + (len(pasos)-1-i)*24
		drawRect(img, legX, yy, legX+22, yy+20, p.Color.RGBA())
		drawBorder(img, legX, yy, legX+22, yy+20, grid)
		drawText(img, legX+28, yy+6, fmt.Sprintf("%.0f", p.Valor), fg, 1)
	}

	f, err := os.Create(ruta)
	if err != nil {
		return err
	}
	defer f.Close()
	return png.Encode(f, img)
}

// RenderVista3DPNG genera una imagen PNG de la superficie 3D con sombreado por pendiente.
func RenderVista3DPNG(m *MapaTabla, ruta string) error {
	const (
		w      = 720
		h      = 480
		margen = 56.0
	)
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	bg := color.RGBA{20, 22, 27, 255}
	fg := color.RGBA{235, 238, 245, 255}
	wire := color.RGBA{24, 26, 32, 255}
	drawRect(img, 0, 0, w, h, bg)

	alt := AlturasMalla(m)
	vista := Encajar3D(m, alt, 0.9, 0.6, float32(w-90), float32(h-40), margen)

	drawText(img, 16, 14, fmt.Sprintf("3D %s %s", m.Nombre, m.Unidad), fg, 2)
	drawText(img, 16, h-22, fmt.Sprintf("X:%s  Y:%s  MIN:%.0f MAX:%.0f", m.NombreX, m.NombreY, m.Min, m.Max), fg, 1)

	// Pintado back-to-front (painter's algorithm)
	for y := m.Ny - 1; y >= 0; y-- {
		for x := 0; x < m.Nx; x++ {
			corners := [4][2]int{{x, y}, {x + 1, y}, {x + 1, y + 1}, {x, y + 1}}
			var pts [4][2]float32
			for k, c := range corners {
				fx := float32(c[0]) - float32(m.Nx)/2.0
				fy := float32(c[1]) - float32(m.Ny)/2.0
				fz := float32(alt[c[0]+(m.Nx+1)*c[1]])
				px, py := Proyectar3D(vista, fx, fy, fz, float32(w-90), float32(h-40))
				pts[k] = [2]float32{px + 10, py + 28}
			}
			baseCol := ColorDe(m.Valor(x, y), m.Min, m.Max)
			luz := Sombreado3D(m, x, y)
			col := ConLuz(baseCol, luz).RGBA()
			fillQuad(img, pts, col)
			for k := 0; k < 4; k++ {
				n := (k + 1) % 4
				drawLine(img, int(pts[k][0]), int(pts[k][1]), int(pts[n][0]), int(pts[n][1]), wire)
			}
		}
	}

	// Leyenda vertical
	legX := w - 84
	pasos := Leyenda(m.Min, m.Max, 7)
	drawText(img, legX, 46, "Z", fg, 2)
	for i, p := range pasos {
		yy := 70 + (len(pasos)-1-i)*28
		drawRect(img, legX, yy, legX+20, yy+22, p.Color.RGBA())
		drawText(img, legX+26, yy+7, fmt.Sprintf("%.0f", p.Valor), fg, 1)
	}

	f, err := os.Create(ruta)
	if err != nil {
		return err
	}
	defer f.Close()
	return png.Encode(f, img)
}
