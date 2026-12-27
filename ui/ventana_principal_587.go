package ui

import (
	"image"
	"image/color"
)

// Ventana principal del WinOLS 5.87 — reconstruida desde la captura REAL.
//
// Todo lo de aqui sale de `ui\REFERENCIAS\5.87\principal.png` (1152x664),
// medido con `_lab\BANDA1-587.json` (barra "Vista"), `_lab\ICONOS-REALES-587.json`
// (cajas de la fila de iconos) y `_lab\AGY-MAP-587.json` (que recurso embebido
// corresponde a cada hueco).
//
// NO es la vista generica heredada de winos (esa era un KindHexdump con barra
// de formato "Comparar con:"): es la ventana que el WinOLS real enseña.

const idVentanaPrincipal = "pantalla-completa"

// Geometria medida (no inventada) de la ventana principal real.
// La captura real es una PrintWindow: incluye el marco (8 px) y la caption
// de Windows (31 px). El area cliente empieza en (8, 39) y el cliente real
// mide 1136 x 625, que es lo que la ventana nativa reproduce (1136+16 por
// 625+39 = 1152 x 664, el tamano exacto del WinOLS real).
//
// Las dos barras de la toolbar NO son de 30 y 40 px: la barra "Vista" va de
// y=60 a y=95 (los combos y los spinners invaden 6 px de la fila de iconos)
// y la fila de iconos de y=96 a y=129. Medido con _lab\perfil_v53.py.
const (
	principalTituloH = 32 // banda de titulo 0..31
	principalFrameH   = 7  // separador 32..38
	principalMenuY    = 39 // el menu es la primera fila del cliente
	principalMenuH    = 21 // menu 39..59
	principalVistaY   = 60 // barra "Vista"
	principalVistaH   = 36 // 60..95
	principalIconosY  = 96 // fila de iconos
	principalIconosH  = 34 // 96..129
	principalPanelX   = 310
	principalHeaderY  = 132
	principalIconY    = 160
	principalSesionY  = 225
	principalComboY   = 258
	principalFiltroY  = 300
	principalTablaY   = 330
	principalListaY   = 360
	principalTituloTX = 28 // texto del titulo tras el icono
	principalFrameX   = 8  // margen del marco a la izquierda
	principalFrameY   = 39 // margen del marco arriba
	principalAncho    = 1152
	principalAlto     = 664
)

// menuPrincipal587 son las SEIS entradas que el WinOLS 5.87 real muestra.
// El recurso RT_MENU (0x0407, aleman) tiene nueve: Projekt, Bearbeiten,
// Suchen, Selektion, Ansicht, Fenster, Hardware, Sonstiges, Hilfe. Las seis
// que se ven en pantalla son Projekt->Proyecto, Hardware, Ansicht->Vista,
// Sonstiges->Varios, Fenster->Ventana y "?" (medido en la captura real, con
// las posiciones x 23, 97, 176, 226, 284 y 355).
var menuPrincipal587 = []string{"Proyecto", "Hardware", "Vista", "Varios", "Ventana", "?"}

// trianguloDown dibuja la flecha desplegable que el WinOLS real pinta (el
// fuente embebido no tiene ese glifo, asi que sale como "?": se dibuja).
func trianguloDown(img *image.RGBA, x, y, w, h int, c color.RGBA) {
	for i := 0; i < h; i++ {
		medio := (h - i) / 2
		fillRect(img, x+medio, y+i, w-2*medio, 1, c)
	}
}

// aspa dibuja la X de cerrar del panel (mismo motivo: no hay glifo).
func aspa(img *image.RGBA, x, y, size int, c color.RGBA) {
	for i := 0; i < size; i++ {
		fillRect(img, x+i, y+i, 1, 1, c)
		fillRect(img, x+size-1-i, y+i, 1, 1, c)
	}
}

// marcaFiltro dibuja la marca pequena de los botones de filtro del panel
// izquierdo, medidos en la captura real (y, rejilla, triangulo, esquina...).
func marcaFiltro(img *image.RGBA, x, y, kind int, th Theme) {
	switch kind {
	case 0: // interrogante
		drawText(img, x+7, y+5, "?", th.TextPrimary, 1)
	case 1: // rejilla 3x3
		for r := 0; r < 3; r++ {
			for c := 0; c < 3; c++ {
				fillRect(img, x+3+c*5, y+4+r*5, 3, 3, th.TextSecondary)
			}
		}
	case 2: // triangulo
		trianguloDown(img, x+5, y+4, 11, 8, th.TextSecondary)
	case 3: // esquina
		fillRect(img, x+4, y+4, 12, 2, th.TextSecondary)
		fillRect(img, x+4, y+4, 2, 12, th.TextSecondary)
	case 4: // dos hojas
		fillRect(img, x+5, y+5, 6, 8, th.TextSecondary)
		fillRect(img, x+8, y+7, 6, 8, th.TextMuted)
	case 5: // barras
		for i := 0; i < 3; i++ {
			fillRect(img, x+4+i*4, y+4, 2, 12, th.TextSecondary)
		}
	default: // rejilla de lineas
		for i := 0; i < 4; i++ {
			fillRect(img, x+4, y+5+i*3, 12, 1, th.TextSecondary)
		}
	}
}

// ---------------------------------------------------------------------------
// BARRA "VISTA" (y = 60..95)
// ---------------------------------------------------------------------------
// No es una fila de iconos: es la barra de vista del WinOLS 5.87, con dos
// combos vacios, dos spinners, separadores y un puñado de botones de TEXTO
// (8/16/32/Fl, LOH/HILO, +/-, 255/FF/444, %, delta, *1, Org). Todo lo que hay
// aqui sale de _lab\BANDA1-587.json y del perfil de color _lab\perfil_v53.py.

const (
	vistaCombo1X   = 15
	vistaCombo1W   = 88
	vistaSpinner1X = 103
	vistaCombo2X   = 127
	vistaCombo2W   = 84
	vistaSpinner2X = 211
	vistaSpinW     = 21
	vistaCtrlY     = 66
	vistaCtrlH     = 30
)

// spinner587 dibuja el boton de spinner (flecha arriba / flecha abajo) que
// WinOLS usa en los combos: marco gris claro, cara oscura y dos galones.
func spinner587(img *image.RGBA, x, y int, th Theme) {
	fillRect(img, x, y, vistaSpinW, vistaCtrlH, th.TextMuted)         // marco
	fillRect(img, x+2, y+2, vistaSpinW-4, vistaCtrlH-4, th.BgSurface) // cara
	fillRect(img, x+2, y+14, vistaSpinW-4, 2, th.TextDisabled)        // separador
	// galon arriba
	for i := 0; i < 3; i++ {
		fillRect(img, x+6+i, y+9+i, 9-2*i, 1, th.TextPrimary)
	}
	// galon abajo
	for i := 0; i < 3; i++ {
		fillRect(img, x+6+i, y+21-i, 9-2*i, 1, th.TextPrimary)
	}
}

// barrasDatos587 dibuja la tira de barras que precede a los rotulos
// 8/16/32/Fl: cuatro barras de 4x6 px con el patron medido.
func barrasDatos587(img *image.RGBA, x, y int, patron [4]bool, th Theme) {
	claro := color.RGBA{R: 0x84, G: 0x84, B: 0x84, A: 255}
	for i, p := range patron {
		c := th.BorderStrong
		if p {
			c = claro
		}
		fillRect(img, x+i*5, y, 4, 6, c)
	}
}

// renderBarraVista587 pinta la barra "Vista" completa.
func renderBarraVista587(img *image.RGBA, th Theme) {
	y0 := principalVistaY
	fillRect(img, 0, y0, principalAncho, principalVistaH, th.BgChrome)

	// Asa de arrastre de la barra (puntitos verticales medidos en x=6..10).
	for gy := vistaCtrlY + 1; gy <= vistaCtrlY+23; gy += 3 {
		fillRect(img, 6, gy, 5, 1, th.BorderStrong)
	}

	// Los dos combos: campo hundido #36363A de 66 a 95.
	fillRect(img, vistaCombo1X, vistaCtrlY, vistaCombo1W, vistaCtrlH, th.BgHeader)
	fillRect(img, vistaCombo2X, vistaCtrlY, vistaCombo2W, vistaCtrlH, th.BgHeader)

	// Los dos spinners.
	spinner587(img, vistaSpinner1X, vistaCtrlY, th)
	spinner587(img, vistaSpinner2X, vistaCtrlY, th)

	// Separadores verticales de los grupos de widgets (medidos).
	for _, sx := range []int{303, 343, 473, 543, 643, 803} {
		fillRect(img, sx, vistaCtrlY, 1, 24, th.BorderSubtle)
	}

	// --- Glifo 1 (243..262): forma de onda sobre marco oscuro -------------
	grisClaro := color.RGBA{R: 0xB4, G: 0xB4, B: 0xB4, A: 255}
	grisOscuro := color.RGBA{R: 0x34, G: 0x34, B: 0x34, A: 255}
	fillRect(img, 243, 71, 20, 20, th.BorderStrong)
	onda := []int{6, 3, 0, 4, 7, 5, 2, 0, 3, 6}
	for i, alto := range onda {
		fillRect(img, 245+i*2, 77-alto/2, 2, 8+alto, grisClaro)
	}
	fillRect(img, 243, 82, 20, 9, grisOscuro)

	// --- Glifo 2 (274..291): histograma de barras --------------------------
	fillRect(img, 274, 71, 18, 20, grisOscuro)
	for i, alto := range []int{8, 13, 18, 11, 16} {
		fillRect(img, 276+i*3, 89-alto, 2, alto, grisClaro)
	}

	// --- Glifo 3 (314..331): "101 / 01 / 01" en tres filas ----------------
	for fila, txt := range []string{"101", "01", "01"} {
		drawText(img, 314, 71+fila*6, txt, grisClaro, 1)
	}

	// --- 8 / 16 / 32 / Fl: barras + rotulo --------------------------------
	grupos := []struct {
		x      int
		patron [4]bool
		texto  string
	}{
		{354, [4]bool{false, true, true, true}, "8"},
		{384, [4]bool{false, false, true, true}, "16"},
		{414, [4]bool{false, false, false, false}, "32"},
		{444, [4]bool{false, false, false, false}, "Fl"},
	}
	for _, g := range grupos {
		barrasDatos587(img, g.x, 72, g.patron, th)
		drawText(img, g.x, 80, g.texto, th.BorderStrong, 1)
	}

	// --- LOH / HILO (483..502) y + / - (515..532) -------------------------
	drawText(img, 483, 73, "LOH", th.BorderStrong, 1)
	drawText(img, 483, 80, "HILO", th.BorderStrong, 1)
	drawText(img, 515, 79, "+/-", th.BorderStrong, 1)

	// --- 255/FF/444, FF/FF/444 y 111/111/444 -----------------------------
	triples := []struct {
		x      int
		lineas []string
	}{
		{554, []string{"255", "FF", "444"}},
		{586, []string{"FF", "FF", "444"}},
		{614, []string{"111", "111", "444"}},
	}
	for _, t := range triples {
		for i, l := range t.lineas {
			c := th.BorderStrong
			if i == 0 {
				c = color.RGBA{R: 0x84, G: 0x84, B: 0x84, A: 255}
			}
			drawText(img, t.x, 71+i*6, l, c, 1)
		}
	}

	// --- %, delta, *1, Org, Org/Org y el boton gris ----------------------
	drawText(img, 655, 72, "%", th.BorderStrong, 2)
	// delta: triangulo hueco de 16x17
	for i := 0; i < 16; i++ {
		fillRect(img, 684+i/2, 72+i, 16-i, 1, th.BorderStrong)
	}
	fillRect(img, 686, 86, 12, 2, th.BgChrome)
	drawText(img, 713, 72, "*1", th.BorderStrong, 2)
	drawText(img, 743, 74, "Org", th.BorderStrong, 1)
	drawText(img, 773, 71, "Org", th.BorderStrong, 1)
	drawText(img, 773, 79, "Org", th.BorderStrong, 1)
	// boton rectangular gris de 18x16 (814..831)
	fillRect(img, 814, 73, 18, 8, color.RGBA{R: 0x84, G: 0x84, B: 0x84, A: 255})
	fillRect(img, 814, 81, 18, 8, th.BorderStrong)
}

// ---------------------------------------------------------------------------
// FILA DE ICONOS (y = 96..129)
// ---------------------------------------------------------------------------
// Los iconos son FRAMES de 16x16 de dos tiras BMP de 24 bits del propio WinOLS:
//   bmp-813__0x0407.bmp -> 416x16 = 26 frames (barra "Navegacion")
//   bmp-812__0x0407.bmp -> 320x16 = 20 frames (barra "Mapas")
// El rosa (255,128,255) de esas tiras es el color de TRANSPARENCIA.
// Verificado visualmente en _lab\AGY-HOJA-587.png (IoU 1.0 en la tabla azul).
//
// Los dos huecos x=103 y x=211 NO son iconos: son el borde inferior de la
// flecha del combo de la banda 1 (y=90..95).

// slotBanda2587 es un hueco de la fila de iconos, con su caja de tinta medida
// en la referencia y el recurso que lo dibuja.
type slotBanda2587 struct {
	x0, y0, w, h int    // caja de tinta medida en la captura real
	tira         string // fichero BMP de la tira
	frame        int    // indice de frame dentro de la tira
	suelto       string // BMP suelto equivalente (4 bits), si lo hay
	marco        bool   // el hueco incluye el marco azul de seleccion
	desactivado  bool   // el WinOLS lo dibuja en gris (boton deshabilitado)
}

// banda2Slots587 es la tabla hueco -> recurso, en el orden de la barra.
//
// `desactivado` se midio en la referencia real: los 17 huecos marcados son los
// que el WinOLS 5.87 pinta en gris (17 de 28), y coinciden exactamente con los
// huecos de mayor MAE de la comparacion pixel a pixel. Los demas conservan el
// color del recurso (tabla azul, cilindro, documentos, prismáticos, engranaje...).
var banda2Slots587 = []slotBanda2587{
	{x0: 19, y0: 104, w: 18, h: 19, tira: "bmp-813__0x0407.bmp", frame: 0, suelto: "bmp-1038__0x0407.bmp"},
	{x0: 58, y0: 108, w: 17, h: 14, tira: "bmp-813__0x0407.bmp", frame: 1, desactivado: true},
	{x0: 88, y0: 104, w: 20, h: 20, tira: "bmp-813__0x0407.bmp", frame: 2, desactivado: true},
	{x0: 128, y0: 104, w: 20, h: 20, tira: "bmp-813__0x0407.bmp", frame: 3, suelto: "bmp-473__0x0407.bmp", desactivado: true},
	{x0: 163, y0: 104, w: 10, h: 20, tira: "bmp-813__0x0407.bmp", frame: 4, suelto: "bmp-469__0x0407.bmp", desactivado: true},
	{x0: 188, y0: 104, w: 20, h: 20, tira: "bmp-813__0x0407.bmp", frame: 5, suelto: "bmp-1014__0x0407.bmp"},
	{x0: 223, y0: 104, w: 10, h: 20, tira: "bmp-813__0x0407.bmp", frame: 6, suelto: "bmp-470__0x0407.bmp", desactivado: true},
	{x0: 248, y0: 104, w: 20, h: 20, tira: "bmp-813__0x0407.bmp", frame: 7, suelto: "bmp-474__0x0407.bmp", desactivado: true},
	{x0: 278, y0: 99, w: 35, h: 30, tira: "bmp-813__0x0407.bmp", frame: 8, marco: true},
	{x0: 319, y0: 105, w: 19, h: 19, tira: "bmp-813__0x0407.bmp", frame: 9},
	{x0: 349, y0: 105, w: 18, h: 19, tira: "bmp-813__0x0407.bmp", frame: 10},
	{x0: 388, y0: 104, w: 20, h: 20, tira: "bmp-813__0x0407.bmp", frame: 11, desactivado: true},
	{x0: 433, y0: 104, w: 10, h: 20, tira: "bmp-813__0x0407.bmp", frame: 12, suelto: "bmp-469__0x0407.bmp", desactivado: true},
	{x0: 458, y0: 104, w: 20, h: 20, tira: "bmp-813__0x0407.bmp", frame: 13},
	{x0: 488, y0: 105, w: 20, h: 19, tira: "bmp-813__0x0407.bmp", frame: 14, desactivado: true},
	{x0: 523, y0: 104, w: 10, h: 20, tira: "bmp-813__0x0407.bmp", frame: 15, suelto: "bmp-470__0x0407.bmp", desactivado: true},
	{x0: 558, y0: 106, w: 19, h: 15, tira: "bmp-813__0x0407.bmp", frame: 16, suelto: "bmp-194__0x0407.bmp", desactivado: true},
	{x0: 588, y0: 106, w: 20, h: 16, tira: "bmp-813__0x0407.bmp", frame: 17, suelto: "bmp-195__0x0407.bmp", desactivado: true},
	{x0: 618, y0: 106, w: 20, h: 16, tira: "bmp-813__0x0407.bmp", frame: 18, suelto: "bmp-1036__0x0407.bmp", desactivado: true},
	{x0: 778, y0: 104, w: 19, h: 19, tira: "bmp-813__0x0407.bmp", frame: 23},
	{x0: 812, y0: 105, w: 13, h: 19, tira: "bmp-813__0x0407.bmp", frame: 24},
	{x0: 839, y0: 105, w: 19, h: 19, tira: "bmp-813__0x0407.bmp", frame: 25},
	{x0: 879, y0: 104, w: 20, h: 20, tira: "bmp-812__0x0407.bmp", frame: 0, suelto: "bmp-538__0x0407.bmp", desactivado: true},
	{x0: 911, y0: 104, w: 18, h: 19, tira: "bmp-812__0x0407.bmp", frame: 1, suelto: "bmp-537__0x0407.bmp", desactivado: true},
	{x0: 940, y0: 104, w: 19, h: 19, tira: "bmp-812__0x0407.bmp", frame: 2, suelto: "bmp-1035__0x0407.bmp", desactivado: true},
	{x0: 979, y0: 104, w: 20, h: 20, tira: "bmp-812__0x0407.bmp", frame: 3, desactivado: true},
	{x0: 1019, y0: 104, w: 20, h: 19, tira: "bmp-812__0x0407.bmp", frame: 4, suelto: "bmp-539__0x0407.bmp"},
	{x0: 1044, y0: 99, w: 30, h: 30, tira: "bmp-812__0x0407.bmp", frame: 5, suelto: "bmp-540__0x0407.bmp", marco: true},
}

// renderFilaIconos587 pinta la fila de iconos de la toolbar.
func renderFilaIconos587(img *image.RGBA, th Theme) {
	y0 := principalIconosY
	fillRect(img, 0, y0, principalAncho, principalIconosH, th.BgChrome)
	for _, s := range banda2Slots587 {
		dibujaSlotBanda2587(img, s, th)
	}
}

// dibujaSlotBanda2587 pinta un hueco: extrae el frame de la tira, lo escala de
// forma UNIFORME al 125 % (16x16 -> 20x20, que es la escala real del WinOLS en
// esta maquina) y lo alinea con la caja de tinta medida en la referencia.
//
// Estirar la caja de tinta al tamano medido deformaba los glifos (la F, la V,
// las flechas): la referencia dibuja el frame de 16x16 escalado, no estirado.
func dibujaSlotBanda2587(img *image.RGBA, s slotBanda2587, th Theme) {
	frame, err := LoadEmbeddedBMPFrame(s.tira, s.frame, 16, 16)
	if err != nil {
		return
	}
	var fuente image.Image = frame
	if s.desactivado {
		fuente = grisDesactivado587(frame)
	}
	esc := ScaleNearestImage(fuente, 20, 20)
	if esc == nil {
		return
	}
	if s.marco {
		// El hueco incluye el marco de seleccion. MEDIDO en la referencia real
		// (WinOLS 5.87, ui\REFERENCIAS\5.87\principal.png): el marco NO es el
		// th.AccentFocus de 22x22 que se dibujaba antes, sino un marco de
		// 30x30 en (0,91,153) = #005B99.
		//
		//   - color: 116 px de #005B99 = perimetro exacto de un cuadrado de 30x30
		//     (4*30-4 = 116). El codigo anterior pintaba 84 px de #58A6FF =
		//     perimetro de 22x22. Medido en los dos huecos con marco (x=278 y
		//     x=1044): la referencia tiene 0 px de #58A6FF.
		//   - posicion: esquina superior izquierda en (x0+w-30, y0+h-30), es
		//     decir, el marco se ancla en la esquina inferior derecha de la caja
		//     medida (x=278 -> 283..312 ; x=1044 -> 1044..1073, ambos measured).
		//
		// Con el marco medido, el MAE pixel a pixel baja de 29,21 a 10,72 en
		// x=278 y de 37,73 a 17,77 en x=1044, con el MISMO recurso.
		const marcoTam587 = 30
		marcoColor587 := color.RGBA{R: 0x00, G: 0x5B, B: 0x99, A: 0xFF}
		mx := s.x0 + s.w - marcoTam587
		my := s.y0 + s.h - marcoTam587
		// El icono va centrado dentro del marco (medido: el del recurso
		//escalado 20x20 encaja con 5 px de margen a cada lado).
		destX := mx + (marcoTam587-20)/2
		destY := my + (marcoTam587-20)/2
		esc = ScaleNearestImage(fuente, 20, 20)
		if esc == nil {
			return
		}
		DrawImageScaled(img, esc, destX, destY, 20, 20)
		// Marco de seleccion: 1 px de grosor, color medido en la referencia.
		fillRect(img, mx, my, 30, 1, marcoColor587)
		fillRect(img, mx, my+29, 30, 1, marcoColor587)
		fillRect(img, mx, my, 1, 30, marcoColor587)
		fillRect(img, mx+29, my, 1, 30, marcoColor587)
		return
	}
	bx0, by0, ok := cajaTinta(esc)
	if !ok {
		return
	}
	// La caja de tinta escalada debe caer sobre la caja medida.
	DrawImageScaled(img, esc, s.x0-bx0, s.y0-by0, 20, 20)
}

// cajaTinta devuelve la esquina superior izquierda y si hay tinta de la imagen.
func cajaTinta(src image.Image) (int, int, bool) {
	b := src.Bounds()
	minX, minY := b.Max.X, b.Max.Y
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if _, _, _, a := src.At(x, y).RGBA(); a > 0 {
				if x < minX {
					minX = x
				}
				if y < minY {
					minY = y
				}
			}
		}
	}
	if minX > b.Max.X || minY > b.Max.Y {
		return 0, 0, false
	}
	return minX, minY, true
}

// grisDesactivado587 devuelve una copia de img con todos los pixeles con tinta
// pasados por la transformacion de estado desactivado (ver GrisDesactivado587).
func grisDesactivado587(src image.Image) image.Image {
	b := src.Bounds()
	out := image.NewRGBA(b)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			c := src.At(x, y)
			r, g, bl, a := c.RGBA()
			if a == 0 {
				continue
			}
			out.SetRGBA(x, y, GrisDesactivado587(color.RGBA{R: uint8(r >> 8), G: uint8(g >> 8), B: uint8(bl >> 8), A: uint8(a >> 8)}))
		}
	}
	return out
}

// renderVentanaPrincipal587 pinta la ventana principal real del WinOLS 5.87
// COMPLETA (caption + marco + cliente), tal y como la captura real: es la que
// se usa para comparar por pixel.
func renderVentanaPrincipal587(d DialogSpec, th Theme) *image.RGBA {
	w, h := d.Width, d.Height
	if w <= 0 {
		w = principalAncho
	}
	if h <= 0 {
		h = principalAlto
	}
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	fillRect(img, 0, 0, w, h, th.BgCanvas)

	// ------------------------------------------------------------------
	// 1. Caption de Windows (0..31): icono real del WinOLS5 + titulo.
	// ------------------------------------------------------------------
	fillRect(img, 0, 0, w, principalTituloH, th.BgChrome)
	// Icono de aplicacion del WinOLS 5: el "5" con el arco iris (grupo 128 del
	// corpus). Medido en la referencia: 20x20 en (5,6), que es el 16x16 del
	// grupo dibujado por Windows al 125 % de DPI. Ver _lab\ICONO-APP-v75.png.
	if appIcon, err := LoadEmbeddedICOImagen("grupo-128__0x0407.ico", 16); err == nil {
		DrawImageScaled(img, appIcon, 5, 6, 20, 20)
	}
	titulo := d.Title
	if titulo == "" {
		titulo = "WinOLS5 Demo 5.87.00"
	}
	drawText(img, principalTituloTX, 11, titulo, th.TextPrimary, 1)
	// Botones de ventana a la derecha, como los pinta el sistema.
	drawText(img, w-66, 11, "-", th.TextSecondary, 1)
	drawText(img, w-46, 11, "[]", th.TextSecondary, 1)
	drawText(img, w-22, 11, "X", th.TextSecondary, 1)
	// Marco bajo la caption (32..38), separador claro.
	fillRect(img, 0, principalTituloH, w, principalFrameH, th.BgChrome)
	fillRect(img, 0, principalTituloH, w, 1, th.BorderSubtle)

	// ------------------------------------------------------------------
	// 2. Barra de menu (39..59) con las seis entradas reales.
	// ------------------------------------------------------------------
	yMenu := principalMenuY
	fillRect(img, 0, yMenu, w, principalMenuH, th.BgChrome)
	fillRect(img, 0, yMenu+principalMenuH-1, w, 1, th.BorderSubtle)
	// Posiciones medidas en la captura real.
	// OP-034.2: con el menu cerrado no debe pintarse ningun elemento resaltado en azul;
	// el resaltado dinamico de hover/desplegable lo pinta RenderMenuOverlay.
	posMenu := []int{23, 97, 176, 226, 284, 355}
	for i, m := range menuPrincipal587 {
		if i >= len(posMenu) {
			break
		}
		x := posMenu[i]
		drawText(img, x, yMenu+4, m, th.TextPrimary, 1)
	}

	// ------------------------------------------------------------------
	// 3. Barra "Vista" (60..95) y fila de iconos (96..129).
	// ------------------------------------------------------------------
	renderBarraVista587(img, th)
	renderFilaIconos587(img, th)

	// ------------------------------------------------------------------
	// 4. Panel izquierdo "Seleccion de mapas" (x 0..310).
	// ------------------------------------------------------------------
	px := principalPanelX
	fillRect(img, 0, principalHeaderY, px, h-principalHeaderY, th.BgSurface)
	// Marco del panel, medido en x=309/310 con color #36363A.
	fillRect(img, px-2, principalHeaderY, 2, h-principalHeaderY, th.BorderStrong)

	// Cabecera del panel: "Seleccion de mapas" con desplegable y cerrar.
	drawText(img, 8, principalHeaderY+8, "Selección de mapas", th.TextPrimary, 1)
	trianguloDown(img, px-36, principalHeaderY+9, 9, 6, th.TextSecondary)
	aspa(img, px-17, principalHeaderY+9, 8, th.TextSecondary)
	fillRect(img, 0, principalHeaderY+24, px, 1, th.BorderSubtle)

	// Rejilla de iconos (dos filas), medidas en la captura real.
	iconosPanel := []string{"open", "save", "hex", "2d", "3d", "ck"}
	for i, k := range iconosPanel {
		col := i % 3
		fila := i / 3
		x := 14 + col*54
		y := principalIconY + fila*28
		fillRect(img, x, y, 26, 24, th.BgHeader)
		strokeRect(img, x, y, 26, 24, th.BorderStrong)
		if nombre, ok := toolbarIconMap[k]; ok {
			if icon, err := LoadEmbeddedPNG(nombre); err == nil {
				DrawImageScaled(img, icon, x+3, y+2, 20, 20)
			}
		}
	}

	// "Sesion: Default"
	ySes := principalSesionY
	fillRect(img, 8, ySes, px-18, 26, th.BgHeader)
	strokeRect(img, 8, ySes, px-18, 26, th.BorderStrong)
	ses := "Sesión: Default"
	drawText(img, 8+(px-18-textWidth(ses, 1))/2, ySes+8, ses, th.TextPrimary, 1)

	// Combo vacio con su desplegable.
	yCombo := principalComboY
	fillRect(img, 8, yCombo, px-18, 30, th.BgInput)
	strokeRect(img, 8, yCombo, px-18, 30, th.BorderStrong)
	fillRect(img, px-26, yCombo+2, 18, 26, th.BgHeader)
	strokeRect(img, px-26, yCombo+2, 18, 26, th.BorderStrong)
	drawText(img, px-24, yCombo+10, "", th.TextSecondary, 1)
	trianguloDown(img, px-22, yCombo+10, 9, 6, th.TextSecondary)

	// Fila de filtros: botones de icono y el desplegable "Off".
	yFilt := principalFiltroY
	for i := 0; i < 7; i++ {
		x := 14 + i*28
		fillRect(img, x, yFilt, 24, 24, th.BgHeader)
		strokeRect(img, x, yFilt, 24, 24, th.BorderStrong)
		marcaFiltro(img, x, yFilt, i, th)
	}
	drawText(img, 238, yFilt+7, "Off", th.TextPrimary, 1)
	trianguloDown(img, 276, yFilt+9, 9, 6, th.TextSecondary)

	// Cabecera de la tabla de mapas: "M | Direcc... | Nombre | T..."
	yTab := principalTablaY
	fillRect(img, 8, yTab, px-18, 26, th.BgHeader)
	strokeRect(img, 8, yTab, px-18, 26, th.BorderStrong)
	cols := []struct {
		x    int
		w    int
		texto string
	}{
		{14, 20, "M"},
		{40, 56, "Direcc..."},
		{104, 90, "Nombre"},
		{200, 40, "T..."},
	}
	for _, c := range cols {
		drawText(img, c.x, yTab+8, c.texto, th.TextPrimary, 1)
	}
	// Lista negra bajo la cabecera.
	fillRect(img, 8, principalListaY, px-18, h-principalListaY, th.BgInput)

	return img
}

// renderVentanaPrincipal587Cliente devuelve SOLO el area cliente (1136 x 625),
// que es lo que se pinta dentro de la ventana nativa: la caption y el marco
// los dibuja el sistema, como en el WinOLS real. Asi no se duplica la barra
// de titulo y la ventana total queda en 1152 x 664, el tamano medido.
func renderVentanaPrincipal587Cliente(d DialogSpec, th Theme) *image.RGBA {
	// Icono NATIVO de la ventana: el del WinOLS 5 (grupo 128). La ventana se
	// crea despues de esta llamada (win32_windows.go), asi que se encola.
	titulo := d.Title
	if titulo == "" {
		titulo = "WinOLS5 Demo 5.87.00"
	}
	AplicaIconoNativoAsync587(titulo)
	full := renderVentanaPrincipal587(d, th)
	// El marco de esta maquina suma 16 px a lo ancho (8 por lado, medido) y
	// 39 a lo alto. Para que la ventana total sea 1152 x 664, el mismo
	// tamano que el WinOLS real capturado, el cliente se recorta a 1136 x 625.
	cw := full.Bounds().Dx() - 16
	ch := full.Bounds().Dy() - principalFrameY
	if cw <= 0 || ch <= 0 {
		return full
	}
	cli := image.NewRGBA(image.Rect(0, 0, cw, ch))
	for y := 0; y < ch; y++ {
		for x := 0; x < cw; x++ {
			cli.Set(x, y, full.At(x+principalFrameX, y+principalFrameY))
		}
	}
	return cli
}

// color de la barra de estado de la ventana principal: el WinOLS real no la
// pinta en la captura, asi que no se inventa.
var _ = color.RGBA{}
