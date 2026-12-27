package ui

import (
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

func fillRect(img *image.RGBA, x, y, w, h int, c color.RGBA) {
	b := img.Bounds()
	x0, y0 := maxInt(x, b.Min.X), maxInt(y, b.Min.Y)
	x1, y1 := minInt(x+w, b.Max.X), minInt(y+h, b.Max.Y)
	for py := y0; py < y1; py++ {
		for px := x0; px < x1; px++ {
			img.SetRGBA(px, py, c)
		}
	}
}

func strokeRect(img *image.RGBA, x, y, w, h int, c color.RGBA) {
	if w <= 0 || h <= 0 {
		return
	}
	fillRect(img, x, y, w, 1, c)
	fillRect(img, x, y+h-1, w, 1, c)
	fillRect(img, x, y, 1, h, c)
	fillRect(img, x+w-1, y, 1, h, c)
}

func drawLine(img *image.RGBA, x0, y0, x1, y1 int, c color.RGBA) {
	dx := x1 - x0
	if dx < 0 {
		dx = -dx
	}
	dy := y1 - y0
	if dy < 0 {
		dy = -dy
	}
	sx := -1
	if x0 < x1 {
		sx = 1
	}
	sy := -1
	if y0 < y1 {
		sy = 1
	}
	err := dx - dy
	b := img.Bounds()
	for {
		if x0 >= b.Min.X && x0 < b.Max.X && y0 >= b.Min.Y && y0 < b.Max.Y {
			img.SetRGBA(x0, y0, c)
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

func heatColor(t float64, th Theme) color.RGBA {
	if t < 0 {
		t = 0
	}
	if t > 1 {
		t = 1
	}
	lerp := func(a, b uint8, f float64) uint8 {
		return uint8(math.Round(float64(a) + (float64(b)-float64(a))*f))
	}
	if t < 0.5 {
		f := t * 2
		return color.RGBA{
			R: lerp(th.HeatLow.R, th.HeatMid.R, f),
			G: lerp(th.HeatLow.G, th.HeatMid.G, f),
			B: lerp(th.HeatLow.B, th.HeatMid.B, f),
			A: 255,
		}
	}
	f := (t - 0.5) * 2
	return color.RGBA{
		R: lerp(th.HeatMid.R, th.HeatHigh.R, f),
		G: lerp(th.HeatMid.G, th.HeatHigh.G, f),
		B: lerp(th.HeatMid.B, th.HeatHigh.B, f),
		A: 255,
	}
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// RenderDialog genera una imagen RGBA determinista para el dialogo d con el tema th.
func RenderDialog(d DialogSpec, th Theme) *image.RGBA {
	// La ventana principal es la del WinOLS real, no una vista generica.
	if d.ID == idVentanaPrincipal {
		return renderVentanaPrincipal587(d, th)
	}
	if d.Kind == KindClassic587 {
		return renderClassic587Dialog(d, th)
	}
	w, h := d.Width, d.Height
	if w <= 0 {
		w = 1032
	}
	if h <= 0 {
		h = 524
	}
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	fillRect(img, 0, 0, w, h, th.BgCanvas)

	// 1. Barra de menu (26 px) — textos reales de RT_MENU (sin barra de titulo pintada)
	yMenu := 0
	fillRect(img, 0, yMenu, w, th.MenuBarH, th.BgChrome)
	fillRect(img, 0, yMenu+th.MenuBarH-1, w, 1, th.BorderSubtle)
	mx := 10
	for _, m := range MenuBarTopLevel {
		mw := textWidth(m, 1) + 16
		if m == d.ActiveMenu {
			fillRect(img, mx-4, yMenu+3, mw, th.MenuBarH-6, th.AccentSelect)
			strokeRect(img, mx-4, yMenu+3, mw, th.MenuBarH-6, th.AccentFocus)
			drawText(img, mx+4, yMenu+9, m, th.TextPrimary, 1)
		} else {
			drawText(img, mx+4, yMenu+9, m, th.TextSecondary, 1)
		}
		mx += mw + 2
	}

	// 3. Barra de formato (26 px): 14 Pt | el del A2L | 8 16 32 Fl | Comparar con: [input] [Comparar]
	yFmt := yMenu + th.MenuBarH
	fillRect(img, 0, yFmt, w, 26, th.BgChrome)
	fillRect(img, 0, yFmt+25, w, 1, th.BorderSubtle)
	drawText(img, 10, yFmt+9, "14 Pt", th.TextSecondary, 1)
	fillRect(img, 52, yFmt+4, 96, 18, th.BgHeader)
	strokeRect(img, 52, yFmt+4, 96, 18, th.BorderStrong)
	drawText(img, 58, yFmt+9, "el del A2L  v", th.TextPrimary, 1)
	fillRect(img, 156, yFmt+5, 1, 16, th.BorderSubtle)
	drawText(img, 166, yFmt+9, "8  16  32  Fl", th.TextSecondary, 1)
	fillRect(img, 254, yFmt+5, 1, 16, th.BorderSubtle)
	drawText(img, 264, yFmt+9, "Comparar con:", th.TextSecondary, 1)
	cmpX := 348
	cmpW := minInt(220, maxInt(110, w-520))
	fillRect(img, cmpX, yFmt+4, cmpW, 18, th.BgInput)
	strokeRect(img, cmpX, yFmt+4, cmpW, 18, th.BorderStrong)
	drawText(img, cmpX+6, yFmt+9, "original.bin", th.TextMuted, 1)
	cmpBtnX := cmpX + cmpW + 6
	fillRect(img, cmpBtnX, yFmt+4, 68, 18, th.BgHeader)
	strokeRect(img, cmpBtnX, yFmt+4, 68, 18, th.BorderStrong)
	drawText(img, cmpBtnX+10, yFmt+9, "Comparar", th.TextPrimary, 1)

	// 4. Barra de herramientas (30 px) con iconos 12x12 + texto
	yTool := yFmt + 26
	fillRect(img, 0, yTool, w, th.ToolBarH, th.BgSurface)
	fillRect(img, 0, yTool+th.ToolBarH-1, w, 1, th.BorderStrong)
	tools := []struct {
		icon  string
		label string
	}{
		{"open", "Abrir"},
		{"save", "Guardar"},
		{"hex", "Hex"},
		{"2d", "2D"},
		{"3d", "3D"},
		{"ck", "Checksum"},
		{"qf", "QuickFix"},
		{"em", "Emisiones"},
	}
	tx := 10
	for _, t := range tools {
		tw := 18 + textWidth(t.label, 1) + 12
		fillRect(img, tx, yTool+4, tw, 22, th.BgHeader)
		strokeRect(img, tx, yTool+4, tw, 22, th.BorderStrong)
		drawToolIcon(img, tx+5, yTool+9, t.icon, th)
		drawText(img, tx+21, yTool+11, t.label, th.TextPrimary, 1)
		tx += tw + 6
	}

	// Area de trabajo: sidebar izquierdo + contenido principal
	yBody := yTool + th.ToolBarH
	statusH := 0
	if d.ID == "pantalla-completa" {
		statusH = th.StatusBarH
	}
	bodyH := h - yBody - statusH
	sideW := th.SidebarW
	drawSidebar(img, 0, yBody, sideW, bodyH, d, th)
	drawWorkspace(img, sideW, yBody, w-sideW, bodyH, d, th)

	// Barra de estado inferior (20 px, BCGPStatusBar real): solo en la ventana principal
	if statusH > 0 {
		yStatus := h - statusH
		fillRect(img, 0, yStatus, w, statusH, th.BgChrome)
		fillRect(img, 0, yStatus, w, 1, th.BorderStrong)
		if d.StatusText != "" {
			drawText(img, 8, yStatus+6, d.StatusText, th.TextSecondary, 1)
		}
	}

	return img
}

// renderClassic587Dialog dibuja un dialogo exclusivo de WinOLS 5.87 con su geometria
// DLU->px medida sobre las 28 capturas reales y sus controles originales,
// sin barra de titulo pintada ni barra de estado inventada (el titulo lo pinta Win32).
func renderClassic587Dialog(d DialogSpec, _ Theme) *image.RGBA {
	th := ClassicDialogTheme()
	w, h := d.Width, d.Height
	if rec, ok := RecursosOriginales[d.ID]; ok {
		w, h = DialogWindowSizePx(rec)
	}
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	fillRect(img, 0, 0, w, h, th.BgCanvas)

	// Controles en sus coordenadas DLU exactas convertidas con las unidades base medidas
	xOff := win32DialogBorderX
	yOff := win32DialogBorderX
	maxRight := w - win32DialogBorderX
	maxBottom := h - win32DialogBorderB
	if rec, ok := RecursosOriginales[d.ID]; ok {
		for _, c := range rec.Controles {
			if c.X < 0 || c.Y < 0 || c.CX <= 0 || c.CY <= 0 {
				continue
			}
			px, py := DLUToPx(rec, c.X, c.Y)
			pw, ph := DLUToPx(rec, c.CX, c.CY)
			cx, cy := xOff+px, yOff+py
			cw, ch := maxInt(8, pw), maxInt(10, ph)
			if cx >= maxRight || cy >= maxBottom {
				continue
			}
			if cx+cw > maxRight {
				cw = maxRight - cx
			}
			if cy+ch > maxBottom {
				ch = maxBottom - cy
			}
			switch c.Clase {
			case "Button":
				bsType := c.Style & 0x0F
				switch bsType {
				case 0x07: // BS_GROUPBOX: marco transparente con etiqueta arriba
					strokeRect(img, cx, cy+4, cw, maxInt(6, ch-4), th.BorderSubtle)
					if c.Texto != "" {
						tw := minInt(cw-12, textWidth(c.Texto, 1)+6)
						if tw > 4 {
							fillRect(img, cx+6, cy, tw, 10, th.BgCanvas)
						}
						drawText(img, cx+8, cy+1, c.Texto, th.TextPrimary, 1)
					}
				case 0x02, 0x03, 0x04, 0x05, 0x06, 0x09: // CheckBox / RadioButton
					fillRect(img, cx+1, cy+maxInt(1, (ch-11)/2), 11, 11, th.BgInput)
					strokeRect(img, cx+1, cy+maxInt(1, (ch-11)/2), 11, 11, th.BorderStrong)
					drawText(img, cx+16, cy+maxInt(2, (ch-7)/2), c.Texto, th.TextPrimary, 1)
				default:
					bg := th.BgHeader
					if c.ID == 1 { // IDOK
						bg = th.AccentActive
					}
					fillRect(img, cx, cy, cw, ch, bg)
					strokeRect(img, cx, cy, cw, ch, th.BorderStrong)
					drawText(img, cx+6, cy+maxInt(2, (ch-7)/2), c.Texto, th.TextPrimary, 1)
				}
			case "Edit":
				fillRect(img, cx, cy, cw, ch, th.BgInput)
				strokeRect(img, cx, cy, cw, ch, th.BorderStrong)
				drawText(img, cx+4, cy+maxInt(2, (ch-7)/2), c.Texto, th.TextPrimary, 1)
			case "ComboBox", "ListBox", "SysListView32", "SysTreeView32":
				fillRect(img, cx, cy, cw, ch, th.BgInput)
				strokeRect(img, cx, cy, cw, ch, th.BorderStrong)
				drawText(img, cx+4, cy+4, c.Texto, th.TextSecondary, 1)
			default: // Static / ScrollBar / custom
				drawText(img, cx+2, cy+maxInt(2, (ch-7)/2), c.Texto, th.TextSecondary, 1)
			}
		}
	}
	strokeRect(img, 0, 0, w, h, th.BorderStrong)
	return img
}

func drawToolIcon(img *image.RGBA, x, y int, kind string, th Theme) {
	// Pinta el icono PNG ORIGINAL embebido desde recursos/png/ de WinOLS 5.87.
	if name, ok := toolbarIconMap[kind]; ok {
		if src, err := LoadEmbeddedPNG(name); err == nil {
			DrawImageScaled(img, src, x, y-1, 14, 14)
			return
		}
	}
	fillRect(img, x, y, 12, 12, th.AccentActive)
}

func drawSidebar(img *image.RGBA, x, y, w, h int, d DialogSpec, th Theme) {
	fillRect(img, x, y, w, h, th.BgSurface)
	fillRect(img, x+w-1, y, 1, h, th.BorderStrong)

	// Cabecera "Seleccion de mapas" con cierre
	fillRect(img, x, y, w-1, th.TabBarH, th.BgChrome)
	fillRect(img, x, y+th.TabBarH-1, w-1, 1, th.BorderSubtle)
	drawText(img, x+10, y+10, "Seleccion de mapas", th.TextPrimary, 1)
	drawText(img, x+w-18, y+10, "x", th.TextSecondary, 1)

	// Sesion
	sy := y + th.TabBarH + 8
	fillRect(img, x+8, sy, w-17, 22, th.BgInput)
	strokeRect(img, x+8, sy, w-17, 22, th.BorderStrong)
	drawText(img, x+16, sy+7, "Sesion: Default", th.TextSecondary, 1)

	// Cabecera de columnas sin truncado
	hy := sy + 30
	fillRect(img, x+1, hy, w-2, 22, th.BgHeader)
	fillRect(img, x+1, hy+21, w-2, 1, th.BorderStrong)
	drawText(img, x+10, hy+7, "Direccion", th.TextPrimary, 1)
	drawText(img, x+80, hy+7, "Nombre", th.TextPrimary, 1)
	drawText(img, x+w-40, hy+7, "Tipo", th.TextPrimary, 1)

	// Arbol jerarquico real (ECU1 (Original) > Hexdump (1) > 00000 Hexdump / Mis mapas (5))
	items := []struct {
		indent int
		addr   string
		name   string
		kind   string
		branch bool
		active bool
	}{
		{0, "", "v ECU1 (Original)", "", true, false},
		{1, "", "v Hexdump (1)", "", true, false},
		{2, "00000", "Hexdump", "HEX", false, d.ID == "hexdump" || d.ID == "pantalla-completa"},
		{1, "", "v Mis mapas (5)", "", true, false},
		{2, "01000", "PFlt_swtActv_C", "1D", false, d.ID == "emisiones"},
		{2, "08000", "KFZWOP_IgnAngle", "3D", false, d.Kind == KindMap3D},
		{2, "08200", "AirCtl_rEGR_MAP", "2D", false, d.Kind == KindMap2D},
		{2, "08400", "SCR_mDosBas_MAP", "2D", false, false},
		{2, "08600", "NWM_Thr_1", "1D", false, d.ID == "valores" || d.ID == "quickfix"},
	}
	ry := hy + 26
	for _, it := range items {
		if ry+20 > y+h {
			break
		}
		if it.active {
			fillRect(img, x+4, ry, w-9, 20, th.AccentSelect)
			strokeRect(img, x+4, ry, w-9, 20, th.AccentFocus)
		}
		if it.branch {
			ix := x + 10 + it.indent*12
			if it.indent > 0 {
				fillRect(img, ix-6, ry+2, 1, 16, th.BorderSubtle)
			}
			drawText(img, ix, ry+6, it.name, th.TextPrimary, 1)
		} else {
			fillRect(img, x+16, ry+2, 1, 16, th.BorderSubtle)
			drawText(img, x+22, ry+6, it.addr, th.TextMuted, 1)
			drawText(img, x+62, ry+6, it.name, th.TextPrimary, 1)
			drawText(img, x+w-34, ry+6, it.kind, th.TextSecondary, 1)
		}
		ry += 20
	}
}

func drawWorkspace(img *image.RGBA, x, y, w, h int, d DialogSpec, th Theme) {
	fillRect(img, x, y, w, h, th.BgCanvas)

	// Barra de pestanas con boton de cierre 'x' en TODAS las pestanas
	fillRect(img, x, y, w, th.TabBarH, th.BgChrome)
	fillRect(img, x, y+th.TabBarH-1, w, 1, th.BorderStrong)
	tab1W := 94
	if d.TabLabel == "Hexdump" {
		fillRect(img, x+8, y+4, tab1W, th.TabBarH-4, th.AccentActive)
		drawText(img, x+18, y+11, "Hexdump", th.TextPrimary, 1)
		drawText(img, x+8+tab1W-14, y+11, "x", th.TextSecondary, 1)
	} else {
		fillRect(img, x+8, y+4, tab1W, th.TabBarH-4, th.BgHeader)
		strokeRect(img, x+8, y+4, tab1W, th.TabBarH-4, th.BorderSubtle)
		drawText(img, x+18, y+11, "Hexdump", th.TextSecondary, 1)
		drawText(img, x+8+tab1W-14, y+11, "x", th.TextMuted, 1)
		tab2W := textWidth(d.TabLabel, 1) + 36
		fillRect(img, x+8+tab1W+4, y+4, tab2W, th.TabBarH-4, th.AccentActive)
		drawText(img, x+8+tab1W+14, y+11, d.TabLabel, th.TextPrimary, 1)
		drawText(img, x+8+tab1W+tab2W-14, y+11, "x", th.TextSecondary, 1)
	}

	// Cabecera limpia del dialogo (sin fondo morado)
	cy := y + th.TabBarH + 12
	cx := x + 16
	cw := w - 32
	drawText(img, cx, cy, d.Title, th.TextPrimary, 2)
	drawText(img, cx, cy+20, d.Subtitle, th.TextSecondary, 1)
	fillRect(img, cx, cy+34, cw, 1, th.BorderSubtle)

	contentY := cy + 44
	contentH := y + h - contentY - 12
	switch d.Kind {
	case KindHexdump:
		drawHexdumpBody(img, cx, contentY, cw, contentH, d, th)
	case KindStats:
		drawStatsBody(img, cx, contentY, cw, contentH, d, th)
	case KindMap2D:
		drawMap2DBody(img, cx, contentY, cw, contentH, th)
	case KindMap3D:
		drawMap3DBody(img, cx, contentY, cw, contentH, th)
	case KindScript:
		drawScriptBody(img, cx, contentY, cw, contentH, d, th)
	case KindForm:
		drawFormBody(img, cx, contentY, cw, contentH, d, th)
	default:
		drawTableBody(img, cx, contentY, cw, contentH, d, th)
	}
}

func drawButton(img *image.RGBA, x, y int, btn ButtonSpec, th Theme) int {
	bw := textWidth(btn.Label, 1) + 22
	bh := 26
	bg := th.BgHeader
	border := th.BorderStrong
	fg := th.TextPrimary
	if btn.Primary {
		bg = th.AccentActive
		border = th.AccentHover
	}
	switch btn.State {
	case StateHover:
		if btn.Primary {
			bg = th.AccentHover
		} else {
			bg = rgb(0x42, 0x42, 0x48)
		}
	case StatePressed:
		bg = th.AccentSelect
		border = th.AccentFocus
	case StateDisabled:
		bg = th.BgSurface
		border = th.BorderSubtle
		fg = th.TextDisabled
	}
	fillRect(img, x, y, bw, bh, bg)
	strokeRect(img, x, y, bw, bh, border)
	if btn.State == StateFocus {
		strokeRect(img, x-2, y-2, bw+4, bh+4, th.AccentFocus)
	}
	drawText(img, x+11, y+9, btn.Label, fg, 1)
	return bw
}

func drawTable(img *image.RGBA, x, y, w, h int, headers []string, colWidths []int, rows [][]string, th Theme) int {
	if len(headers) == 0 {
		return y
	}
	// Cabecera
	fillRect(img, x, y, w, 24, th.BgHeader)
	strokeRect(img, x, y, w, 24, th.BorderStrong)
	cx := x + 8
	for i, hdr := range headers {
		drawText(img, cx, y+8, hdr, th.TextPrimary, 1)
		cw := 140
		if i < len(colWidths) {
			cw = colWidths[i]
		}
		cx += cw
		if i < len(headers)-1 && cx-4 < x+w {
			fillRect(img, cx-6, y+3, 1, 18, th.BorderSubtle)
		}
	}
	ry := y + 24
	for ri, row := range rows {
		if ry+22 > y+h {
			break
		}
		bg := th.BgCanvas
		if ri%2 == 1 {
			bg = th.BgSurface
		}
		fillRect(img, x, ry, w, 22, bg)
		fillRect(img, x, ry+21, w, 1, th.BorderSubtle)
		cx = x + 8
		for ci, cell := range row {
			col := th.TextPrimary
			if strings.HasPrefix(cell, "OK") {
				col = th.SemOK
			} else if strings.Contains(cell, "Shadow") || cell == "rango" {
				col = th.SemWarn
			}
			drawText(img, cx, ry+7, cell, col, 1)
			cw := 140
			if ci < len(colWidths) {
				cw = colWidths[ci]
			}
			cx += cw
		}
		ry += 22
	}
	strokeRect(img, x, y, w, ry-y, th.BorderStrong)
	return ry
}

func drawTableBody(img *image.RGBA, x, y, w, h int, d DialogSpec, th Theme) {
	btnArea := 0
	if len(d.Buttons) > 0 {
		btnArea = 40
	}
	endY := drawTable(img, x, y, w, h-btnArea, d.Headers, d.ColWidths, d.Rows, th)
	if len(d.Buttons) > 0 {
		bx := x
		by := endY + 12
		if by+28 > y+h {
			by = y + h - 28
		}
		for _, b := range d.Buttons {
			bw := drawButton(img, bx, by, b, th)
			bx += bw + 10
		}
	}
}

func drawFormBody(img *image.RGBA, x, y, w, h int, d DialogSpec, th Theme) {
	fy := y
	for _, f := range d.Fields {
		drawText(img, x, fy+7, f.Label, th.TextSecondary, 1)
		ix := x + 120
		iw := minInt(260, w-130)
		fillRect(img, ix, fy, iw, 24, th.BgInput)
		border := th.BorderStrong
		if f.State == StateFocus {
			border = th.AccentFocus
		}
		strokeRect(img, ix, fy, iw, 24, border)
		if f.Value != "" {
			drawText(img, ix+8, fy+8, f.Value, th.TextPrimary, 1)
		} else {
			drawText(img, ix+8, fy+8, f.Placeholder, th.TextMuted, 1)
		}
		fy += 32
	}
	// Botones debajo de campos
	if len(d.Buttons) > 0 {
		bx := x
		for _, b := range d.Buttons {
			bw := drawButton(img, bx, fy+4, b, th)
			bx += bw + 10
		}
		fy += 42
	}
	if len(d.Headers) > 0 && fy+48 < y+h {
		drawTable(img, x, fy, w, y+h-fy, d.Headers, d.ColWidths, d.Rows, th)
	}
}

func drawHexdumpBody(img *image.RGBA, x, y, w, h int, d DialogSpec, th Theme) {
	// Barra de direccion
	drawText(img, x, y+7, "Direccion:", th.TextSecondary, 1)
	fillRect(img, x+76, y, 110, 24, th.BgInput)
	strokeRect(img, x+76, y, 110, 24, th.AccentFocus)
	drawText(img, x+84, y+8, "0x8000", th.TextPrimary, 1)
	bx := x + 196
	bx += drawButton(img, bx, y-1, ButtonSpec{Label: "<<", State: StateNormal}, th) + 6
	bx += drawButton(img, bx, y-1, ButtonSpec{Label: ">>", State: StateNormal}, th) + 12
	drawText(img, bx, y+7, "16 bytes/fila | ASCII alineado", th.TextSecondary, 1)

	// Rejilla hexdump determinista con ASCII en la MISMA linea (corrige gui-v5\hexdump.png)
	gy := y + 34
	gh := h - 38
	fillRect(img, x, gy, w, gh, th.BgInput)
	strokeRect(img, x, gy, w, gh, th.BorderStrong)
	// Cabecera de columnas
	fillRect(img, x+1, gy+1, w-2, 20, th.BgHeader)
	drawText(img, x+8, gy+6, "Offset    00 01 02 03 04 05 06 07  08 09 0A 0B 0C 0D 0E 0F   ASCII", th.TextPrimary, 1)

	ry := gy + 26
	for row := 0; row < 16; row++ {
		if ry+16 > gy+gh-4 {
			break
		}
		addr := 0x8000 + row*16
		var hexPart strings.Builder
		var ascPart strings.Builder
		for c := 0; c < 16; c++ {
			b := byte((addr + c*7 + row*3) & 0xFF)
			if c == 8 {
				hexPart.WriteByte(' ')
			}
			fmt.Fprintf(&hexPart, "%02X ", b)
			if b >= 0x20 && b <= 0x7E {
				ascPart.WriteByte(b)
			} else {
				ascPart.WriteByte('.')
			}
		}
		line := fmt.Sprintf("%08X  %s |%s|", addr, hexPart.String(), ascPart.String())
		drawText(img, x+8, ry, line, th.TextPrimary, 1)
		ry += 16
	}
}

func drawStatsBody(img *image.RGBA, x, y, w, h int, d DialogSpec, th Theme) {
	// Tarjeta de resumen
	cardH := len(d.Lines)*18 + 16
	fillRect(img, x, y, w, cardH, th.BgSurface)
	strokeRect(img, x, y, w, cardH, th.BorderStrong)
	for i, l := range d.Lines {
		drawText(img, x+12, y+10+i*18, l, th.TextPrimary, 1)
	}
	// Tabla + barras de histograma
	ty := y + cardH + 12
	fillRect(img, x, ty, w, 24, th.BgHeader)
	strokeRect(img, x, ty, w, 24, th.BorderStrong)
	drawText(img, x+8, ty+8, "Byte", th.TextPrimary, 1)
	drawText(img, x+100, ty+8, "Cuenta", th.TextPrimary, 1)
	drawText(img, x+210, ty+8, "Porcentaje", th.TextPrimary, 1)
	drawText(img, x+330, ty+8, "Distribucion", th.TextPrimary, 1)
	ry := ty + 24
	for ri, row := range d.Rows {
		if ry+24 > y+h {
			break
		}
		bg := th.BgCanvas
		if ri%2 == 1 {
			bg = th.BgSurface
		}
		fillRect(img, x, ry, w, 24, bg)
		drawText(img, x+8, ry+8, row[0], th.TextPrimary, 1)
		drawText(img, x+100, ry+8, row[1], th.TextPrimary, 1)
		drawText(img, x+210, ry+8, row[2], th.TextSecondary, 1)
		pct, _ := strconv.ParseFloat(row[3], 64)
		maxBarW := w - 350
		if maxBarW > 20 {
			fillRect(img, x+330, ry+6, maxBarW, 12, th.BgInput)
			bw := int(math.Round(float64(maxBarW) * pct / 100.0))
			if bw < 2 && pct > 0 {
				bw = 2
			}
			fillRect(img, x+330, ry+6, bw, 12, th.AccentActive)
		}
		ry += 24
	}
	strokeRect(img, x, ty, w, ry-ty, th.BorderStrong)
}

func drawMap2DBody(img *image.RGBA, x, y, w, h int, th Theme) {
	// Barra de leyenda de calor (0 % .. 100 %)
	drawText(img, x, y+4, "0 %", th.TextSecondary, 1)
	gradX := x + 32
	gradW := minInt(260, w-120)
	for i := 0; i < gradW; i++ {
		c := heatColor(float64(i)/float64(maxInt(gradW-1, 1)), th)
		fillRect(img, gradX+i, y+2, 1, 12, c)
	}
	strokeRect(img, gradX, y+2, gradW, 12, th.BorderStrong)
	drawText(img, gradX+gradW+8, y+4, "100 %", th.TextSecondary, 1)

	// Rejilla 2D con columna de eje Y fija de 56 px (sin pisar columna 0)
	gy := y + 26
	axisW := 56
	cols := 8
	rows := 8
	cellW := (w - axisW - 8) / cols
	if cellW > 84 {
		cellW = 84
	}
	cellH := (h - 56) / rows
	if cellH > 30 {
		cellH = 30
	}
	if cellH < 20 {
		cellH = 20
	}

	// Cabecera X
	fillRect(img, x, gy, axisW, 22, th.BgHeader)
	drawText(img, x+6, gy+7, "Y \\ X", th.TextSecondary, 1)
	for c := 0; c < cols; c++ {
		cx := x + axisW + c*cellW
		fillRect(img, cx, gy, cellW-2, 22, th.BgHeader)
		drawText(img, cx+8, gy+7, fmt.Sprintf("%d", c*1000), th.TextPrimary, 1)
	}
	// Filas
	for r := 0; r < rows; r++ {
		ry := gy + 24 + r*cellH
		if ry+cellH > y+h {
			break
		}
		fillRect(img, x, ry, axisW-2, cellH-2, th.BgSurface)
		drawText(img, x+8, ry+6, fmt.Sprintf("%d", r*10), th.TextSecondary, 1)
		for c := 0; c < cols; c++ {
			cx := x + axisW + c*cellW
			val := float64(r+c) / float64(rows+cols-2)
			bg := heatColor(val, th)
			fillRect(img, cx, ry, cellW-2, cellH-2, bg)
			drawText(img, cx+8, ry+6, fmt.Sprintf("%3.0f", val*100), th.TextPrimary, 1)
		}
	}
}

func drawMap3DBody(img *image.RGBA, x, y, w, h int, th Theme) {
	fillRect(img, x, y, w, h, th.BgInput)
	strokeRect(img, x, y, w, h, th.BorderStrong)

	// Superficie 3D isometrica determinista (10x10)
	gridN := 10
	cx0 := x + w/2
	cy0 := y + h/2 + 40
	stepX := float64(minInt(w, h*2)) / 26.0
	stepY := stepX * 0.52
	ampZ := float64(h) * 0.36

	proj := func(gx, gy int) (int, int, float64) {
		u := float64(gx) / float64(gridN-1)
		v := float64(gy) / float64(gridN-1)
		z := 0.5 + 0.45*math.Sin(u*math.Pi)*math.Sin(v*math.Pi)
		px := cx0 + int(math.Round((float64(gx-gy))*stepX))
		py := cy0 + int(math.Round((float64(gx+gy)-float64(gridN-1))*stepY-z*ampZ))
		return px, py, z
	}

	for gy := 0; gy < gridN; gy++ {
		for gx := 0; gx < gridN; gx++ {
			px, py, z := proj(gx, gy)
			c := heatColor(z, th)
			if gx+1 < gridN {
				nx, ny, _ := proj(gx+1, gy)
				drawLine(img, px, py, nx, ny, c)
			}
			if gy+1 < gridN {
				nx, ny, _ := proj(gx, gy+1)
				drawLine(img, px, py, nx, ny, c)
			}
		}
	}
	drawText(img, x+12, y+10, "Superficie 3D | Azimut 35 deg | Elevacion 28 deg", th.TextSecondary, 1)
}

func drawScriptBody(img *image.RGBA, x, y, w, h int, d DialogSpec, th Theme) {
	edH := h - 42
	fillRect(img, x, y, w, edH, th.BgInput)
	strokeRect(img, x, y, w, edH, th.BorderStrong)
	// Gutter de numeros de linea
	fillRect(img, x+1, y+1, 36, edH-2, th.BgSurface)
	fillRect(img, x+37, y+1, 1, edH-2, th.BorderSubtle)
	for i, l := range d.Lines {
		ry := y + 10 + i*20
		if ry+16 > y+edH {
			break
		}
		drawText(img, x+10, ry, fmt.Sprintf("%2d", i+1), th.TextMuted, 1)
		drawText(img, x+46, ry, l, th.TextPrimary, 1)
	}
	bx := x
	for _, b := range d.Buttons {
		bw := drawButton(img, bx, y+edH+10, b, th)
		bx += bw + 10
	}
}

// ExportCapture escribe el PNG de un dialogo en dstPath.
func ExportCapture(d DialogSpec, dstPath string) error {
	if err := os.MkdirAll(filepath.Dir(dstPath), 0755); err != nil {
		return err
	}
	img := RenderDialog(d, DefaultTheme())
	f, err := os.Create(dstPath)
	if err != nil {
		return err
	}
	defer f.Close()
	return png.Encode(f, img)
}

// ExportAllCaptures genera un PNG por cada dialogo del catalogo en outDir.
func ExportAllCaptures(outDir string) ([]string, error) {
	if err := os.MkdirAll(outDir, 0755); err != nil {
		return nil, err
	}
	cat := Catalog()
	written := make([]string, 0, len(cat))
	for _, d := range cat {
		dst := filepath.Join(outDir, d.ID+".png")
		if err := ExportCapture(d, dst); err != nil {
			return written, err
		}
		written = append(written, dst)
	}
	return written, nil
}
