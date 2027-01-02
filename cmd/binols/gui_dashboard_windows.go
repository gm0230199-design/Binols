//go:build windows

// Native Win32 double-buffered visual dashboards for binols analysis tabs:
//   - Project overview (KPI cards, file metadata, memory segment table)
//   - Calibration verification (A2L + Binary compliance verdict & KPIs)
//   - Asynchronous Checksum scanner (profile summary & OK/DIFF block table)
//   - QuickFix rule proposals and offline hardware/help info views
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package main

import (
	"fmt"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"

	"binols"
)

func dashMeasureTextW(hdc, font syscall.Handle, txt string) int32 {
	if txt == "" {
		return 0
	}
	u16, err := syscall.UTF16FromString(txt)
	if err != nil || len(u16) <= 1 {
		return int32(len(txt) * 8)
	}
	var old syscall.Handle
	if font != 0 {
		r, _, _ := fnSelectObject.Call(uintptr(hdc), uintptr(font))
		old = syscall.Handle(r)
	}
	var sz struct{ cx, cy int32 }
	fnGetTextExtentPoint32.Call(uintptr(hdc), uintptr(unsafe.Pointer(&u16[0])), uintptr(len(u16)-1), uintptr(unsafe.Pointer(&sz)))
	if old != 0 {
		fnSelectObject.Call(uintptr(hdc), uintptr(old))
	}
	if sz.cx <= 0 {
		return int32(len(txt) * 8)
	}
	return sz.cx
}

var fnSetCursorDash = u32.NewProc("SetCursor")

const (
	gIDCHandDash = 32649
)

type welcomeHitRect struct {
	x1, y1, x2, y2 int32
	action         string // "open_bin" | "open_a2l" | "open_proj" | "veh_db" | "ai" | "recent"
	path           string
}

func (g *guiAppState) welcomeHubHitIndex(x, y int32) int {
	for i, h := range g.welcomeHits {
		if x >= h.x1 && x <= h.x2 && y >= h.y1 && y <= h.y2 {
			return i
		}
	}
	return -1
}

func (g *guiAppState) welcomeHubMouseMove(hwnd syscall.Handle, x, y int32) bool {
	idx := g.welcomeHubHitIndex(x, y)
	if idx >= 0 {
		hCur, _, _ := fnLoadCursorW.Call(0, gIDCHandDash)
		if hCur != 0 {
			fnSetCursorDash.Call(hCur)
		}
	}
	if idx != g.welcomeHoverIdx {
		g.welcomeHoverIdx = idx
		fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
	}
	return idx >= 0
}

func (g *guiAppState) welcomeHubClick(x, y int32) bool {
	for _, h := range g.welcomeHits {
		if x >= h.x1 && x <= h.x2 && y >= h.y1 && y <= h.y2 {
			switch h.action {
			case "open_bin":
				fnSendMessageW.Call(uintptr(g.hwnd), gWMCommand, idMenuAbrirBin, 0)
			case "open_a2l":
				fnSendMessageW.Call(uintptr(g.hwnd), gWMCommand, idMenuAbrirA2L, 0)
			case "open_proj":
				g.abrirGestorProyectosLocales()
			case "veh_db":
				g.abrirDialogoCatalogoVehiculos()
			case "ai":
				g.abrirDialogoAsistenteIA()
			case "recent":
				if h.path != "" {
					g.abrirArchivoPorExtension(h.path)
				}
			}
			return true
		}
	}
	return false
}

type dashProfileStat struct {
	Nombre string
	OK     int
	Diff   int
}

type dashChecksumRow struct {
	Estado   string
	Perfil   string
	Rango    string
	Detalle  string
	EsDiff   bool
}

type dashData struct {
	// Verificación
	verDone    bool
	verTotal   int
	verConDir  int
	verFuera   int
	verSinTipo int
	verFallos  []string

	// Checksums
	csDone       bool
	csRunning    bool
	csMs         int64
	csOK         int
	csDiff       int
	csExhaustivo bool
	csPerfiles   []dashProfileStat
	csRows       []dashChecksumRow

	// QuickFix
	qfDone  bool
	qfProps []string

	// Vista informativa (Hardware / Guía rápida)
	infoKind   string // "", "guide", "hw"
	infoTitulo string
	infoLineas []string
}

func (g *guiAppState) crearFuentesDashboard() {
	// Segoe UI Semibold 18px (títulos) y Bold 24px (KPI números grandes)
	g.fontTitle = crearFuenteUI(19, 600)
	g.fontKPI = crearFuenteUI(26, 700)
	g.fontBold = crearFuenteUI(14, 600)
}

func (g *guiAppState) liberarFuentesDashboard() {
	for _, h := range []syscall.Handle{g.fontTitle, g.fontKPI, g.fontBold} {
		if h != 0 {
			fnDeleteObject.Call(uintptr(h))
		}
	}
}

func drawCard(hdc syscall.Handle, x1, y1, x2, y2 int32, accent rgbColor, hasAccent bool) {
	th := currentTheme()
	topC := lightenRGB(th.Panel, 0.025)
	botC := darkenRGB(th.Panel, 0.035)
	if th.Style == "glass" {
		topC = lightenRGB(th.Panel, 0.05)
		botC = darkenRGB(th.Panel, 0.06)
	}
	rad := th.Radius
	if rad < 4 {
		rad = 4
	}
	if rad > 8 {
		rad = 8
	}
	rim := lightenRGB(th.Border, 0.10)
	drawGlassSurface(hdc, x1, y1, x2, y2, rad, topC, botC, th.Border, rim, true)
	if hasAccent && y2-y1 > 16 {
		// Filete vertical izquierdo arquitectónico (sobrio y técnico, en lugar de barra superior genérica)
		fillSolidRect(hdc, x1+1, y1+6, x1+4, y2-6, accent.r, accent.g, accent.b)
	}
}

func drawKbdPill(hdc syscall.Handle, font syscall.Handle, txt string, x1, y1, x2, y2 int32, active bool) {
	th := currentTheme()
	bgTop := lightenRGB(th.Surface, 0.02)
	bgBot := darkenRGB(th.Surface, 0.04)
	bd := th.Border
	tx := th.Muted
	if active {
		bgTop = blendRGB(th.Surface, th.Accent, 0.14)
		bgBot = blendRGB(th.Panel, th.Accent, 0.08)
		bd = blendRGB(th.Border, th.Accent, 0.65)
		tx = lightenRGB(th.Accent, 0.18)
	}
	drawGlassSurface(hdc, x1, y1, x2, y2, 4, bgTop, bgBot, bd, lightenRGB(bd, 0.12), false)
	drawTextAt(hdc, font, txt, x1+4, y1, x2-4, y2, tx.r, tx.g, tx.b, gDTCenter|gDTVCenter|gDTSingleLine|0x00008000)
}

func drawWelcomeActionIcon(hdc syscall.Handle, action string, cx, cy int32, col, muted rgbColor) {
	// Iconos vectoriales técnicos GDI 16x16 centrados en (cx, cy)
	ix := cx - 8
	iy := cy - 8
	switch action {
	case "open_bin":
		// Microcontrolador ECU con núcleo y pines simétricos
		frameSolidRect(hdc, ix+4, iy+4, ix+12, iy+12, col.r, col.g, col.b)
		fillSolidRect(hdc, ix+6, iy+6, ix+10, iy+10, col.r, col.g, col.b)
		for k := int32(5); k <= 10; k += 3 {
			drawLine(hdc, ix+1, iy+k, ix+4, iy+k, 1, muted.r, muted.g, muted.b)
			drawLine(hdc, ix+12, iy+k, ix+15, iy+k, 1, muted.r, muted.g, muted.b)
			drawLine(hdc, ix+k, iy+1, ix+k, iy+4, 1, muted.r, muted.g, muted.b)
			drawLine(hdc, ix+k, iy+12, ix+k, iy+15, 1, muted.r, muted.g, muted.b)
		}
	case "open_a2l":
		// Documento técnico con tabla/rejilla de calibración
		frameSolidRect(hdc, ix+2, iy+1, ix+14, iy+15, col.r, col.g, col.b)
		drawLine(hdc, ix+5, iy+5, ix+11, iy+5, 1, col.r, col.g, col.b)
		drawLine(hdc, ix+5, iy+8, ix+11, iy+8, 1, muted.r, muted.g, muted.b)
		drawLine(hdc, ix+5, iy+11, ix+9, iy+11, 1, muted.r, muted.g, muted.b)
		fillSolidRect(hdc, ix+10, iy+1, ix+14, iy+5, col.r, col.g, col.b)
	case "open_proj":
		// Árbol de ramas Delta (.bproj v2)
		drawLine(hdc, ix+4, iy+3, ix+4, iy+13, 1, col.r, col.g, col.b)
		drawLine(hdc, ix+4, iy+9, ix+11, iy+5, 1, muted.r, muted.g, muted.b)
		fillSolidRect(hdc, ix+2, iy+2, ix+6, iy+6, col.r, col.g, col.b)
		fillSolidRect(hdc, ix+10, iy+3, ix+14, iy+7, col.r, col.g, col.b)
		fillSolidRect(hdc, ix+2, iy+11, ix+6, iy+15, muted.r, muted.g, muted.b)
	case "veh_db":
		// Catálogo / silueta de instrumento de diagnóstico (base de datos)
		frameSolidRect(hdc, ix+2, iy+2, ix+14, iy+6, col.r, col.g, col.b)
		frameSolidRect(hdc, ix+2, iy+7, ix+14, iy+11, muted.r, muted.g, muted.b)
		frameSolidRect(hdc, ix+2, iy+12, ix+14, iy+15, muted.r, muted.g, muted.b)
		fillSolidRect(hdc, ix+10, iy+3, ix+12, iy+5, col.r, col.g, col.b)
		fillSolidRect(hdc, ix+10, iy+8, ix+12, iy+10, col.r, col.g, col.b)
	default: // "ai"
		// Terminal / retícula neural sobria (sin chispas infantiles)
		frameSolidRect(hdc, ix+2, iy+2, ix+14, iy+14, col.r, col.g, col.b)
		drawLine(hdc, ix+5, iy+6, ix+8, iy+8, 1, col.r, col.g, col.b)
		drawLine(hdc, ix+8, iy+8, ix+5, iy+10, 1, col.r, col.g, col.b)
		drawLine(hdc, ix+9, iy+10, ix+12, iy+10, 1, muted.r, muted.g, muted.b)
	}
}

func drawWelcomeHeroChipIcon(hdc syscall.Handle, x, y, sz int32, hovered bool) {
	th := currentTheme()
	bgTop := lightenRGB(th.Surface, 0.03)
	bgBot := darkenRGB(th.Surface, 0.04)
	bd := th.Border
	acc := blendRGB(th.Muted, th.Accent, 0.72)
	if hovered {
		bd = blendRGB(th.Border, th.Accent, 0.65)
		acc = th.Accent
	}
	drawGlassSurface(hdc, x, y, x+sz, y+sz, 6, bgTop, bgBot, bd, lightenRGB(bd, 0.14), true)
	cx := x + sz/2
	cy := y + sz/2
	core := sz / 4
	frameSolidRect(hdc, cx-core, cy-core, cx+core, cy+core, acc.r, acc.g, acc.b)
	inner := core - 4
	if inner < 2 {
		inner = 2
	}
	fillSolidRect(hdc, cx-inner, cy-inner, cx+inner, cy+inner, acc.r, acc.g, acc.b)
	pinC := th.Muted
	if hovered {
		pinC = blendRGB(th.Muted, th.Accent, 0.50)
	}
	for _, off := range []int32{-core + 2, 0, core - 2} {
		drawLine(hdc, cx-core-5, cy+off, cx-core, cy+off, 1, pinC.r, pinC.g, pinC.b)
		drawLine(hdc, cx+core, cy+off, cx+core+5, cy+off, 1, pinC.r, pinC.g, pinC.b)
		drawLine(hdc, cx+off, cy-core-5, cx+off, cy-core, 1, pinC.r, pinC.g, pinC.b)
		drawLine(hdc, cx+off, cy+core, cx+off, cy+core+5, 1, pinC.r, pinC.g, pinC.b)
	}
}

func drawWelcomeTelemetryGraph(hdc syscall.Handle, x1, y1, x2, y2 int32, hovered bool) {
	if x2-x1 < 120 || y2-y1 < 56 {
		return
	}
	th := currentTheme()
	gridC := blendRGB(th.Panel, th.Border, 0.42)
	// Rejilla fina 4x3 de calibración
	for i := 1; i <= 3; i++ {
		gx := x1 + (x2-x1)*int32(i)/4
		drawLine(hdc, gx, y1+6, gx, y2-6, 1, gridC.r, gridC.g, gridC.b)
	}
	for j := 1; j <= 2; j++ {
		gy := y1 + (y2-y1)*int32(j)/3
		drawLine(hdc, x1+4, gy, x2-4, gy, 1, gridC.r, gridC.g, gridC.b)
	}
	// Curva de calibración secundaria (referencia original en gris tenue)
	refPts := [7]float64{0.82, 0.74, 0.56, 0.42, 0.36, 0.38, 0.48}
	modPts := [7]float64{0.80, 0.66, 0.40, 0.24, 0.18, 0.23, 0.36}
	refC := blendRGB(th.Panel, th.Muted, 0.40)
	curC := blendRGB(th.Panel, th.Accent, 0.58)
	if hovered {
		curC = blendRGB(th.Panel, th.Accent, 0.85)
	}
	w := x2 - x1 - 12
	h := y2 - y1 - 16
	px := func(i int) int32 { return x1 + 6 + w*int32(i)/6 }
	py := func(v float64) int32 { return y1 + 8 + int32(float64(h)*v) }
	for i := 0; i < 6; i++ {
		drawLine(hdc, px(i), py(refPts[i]), px(i+1), py(refPts[i+1]), 1, refC.r, refC.g, refC.b)
		drawLine(hdc, px(i), py(modPts[i]), px(i+1), py(modPts[i+1]), 2, curC.r, curC.g, curC.b)
	}
	// 3 nodos discretos sobre la curva activa
	for _, idx := range []int{2, 4, 6} {
		nx, ny := px(idx), py(modPts[idx])
		fillSolidRect(hdc, nx-2, ny-2, nx+3, ny+3, curC.r, curC.g, curC.b)
	}
}

func (g *guiAppState) drawKPICard(hdc syscall.Handle, x1, y1, x2, y2 int32, label, value, sub string, accent rgbColor) {
	th := currentTheme()
	drawCard(hdc, x1, y1, x2, y2, accent, true)
	drawTextAt(hdc, g.fontUI, label, x1+14, y1+10, x2-10, y1+26, th.Muted.r, th.Muted.g, th.Muted.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000)
	drawTextAt(hdc, g.fontKPI, value, x1+14, y1+28, x2-10, y1+58, th.Text.r, th.Text.g, th.Text.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000)
	if sub != "" {
		subC := blendRGB(th.Muted, accent, 0.55)
		drawTextAt(hdc, g.fontUI, sub, x1+14, y1+58, x2-10, y2-6, subC.r, subC.g, subC.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000)
	}
}

func (g *guiAppState) drawBadge(hdc syscall.Handle, x1, y1, x2, y2 int32, txt string, bg, bd, tx rgbColor) {
	_ = bg
	th := currentTheme()
	pillTop := blendRGB(th.Surface, bd, 0.12)
	pillBot := blendRGB(th.Panel, bd, 0.08)
	pillBd := blendRGB(th.Border, bd, 0.52)
	rad := (y2 - y1) / 2
	if rad > 10 {
		rad = 10
	}
	drawGlassSurface(hdc, x1, y1, x2, y2, rad, pillTop, pillBot, pillBd, lightenRGB(pillBd, 0.10), false)
	// Punto indicador limpio a la izquierda
	dotX := x1 + 10
	dotY := (y1 + y2) / 2
	if x2-x1 > 74 {
		br, _, _ := fnCreateSolidBrush.Call(gRGB(bd.r, bd.g, bd.b))
		pen, _, _ := fnCreatePen.Call(gPSSolid, 1, gRGB(bd.r, bd.g, bd.b))
		ob, _, _ := fnSelectObject.Call(uintptr(hdc), br)
		op, _, _ := fnSelectObject.Call(uintptr(hdc), pen)
		fnEllipse.Call(uintptr(hdc), uintptr(dotX-3), uintptr(dotY-3), uintptr(dotX+4), uintptr(dotY+4))
		fnSelectObject.Call(uintptr(hdc), ob)
		fnSelectObject.Call(uintptr(hdc), op)
		fnDeleteObject.Call(br)
		fnDeleteObject.Call(pen)
		drawTextAt(hdc, g.fontBold, txt, x1+18, y1, x2-8, y2, tx.r, tx.g, tx.b, gDTCenter|gDTVCenter|gDTSingleLine|0x00008000)
	} else {
		drawTextAt(hdc, g.fontBold, txt, x1+6, y1, x2-6, y2, tx.r, tx.g, tx.b, gDTCenter|gDTVCenter|gDTSingleLine|0x00008000)
	}
}

func (g *guiAppState) pintarDashboardCanvas(hdc syscall.Handle, w, h int32) {
	pad := int32(16)
	viewH := h - 52
	if viewH < 60 {
		viewH = 60
	}

	// Calcular altura real del contenido para acotar dashScroll y pintar scrollbar vertical oscura
	contentH := viewH
	switch g.tabActiva {
	case 4:
		if g.dash.infoTitulo != "" {
			contentH = int32(len(g.dash.infoLineas)*24 + 48)
		} else if g.ecu != nil || g.img != nil {
			ecuCardH := int32(0)
			if g.img != nil {
				ecuCardH = 160
			}
			segH := int32(0)
			if g.ecu != nil && len(g.ecu.Segmentos) > 0 {
				segH = int32(len(g.ecu.Segmentos)*25 + 48)
			}
			contentH = int32(256) + ecuCardH + segH + 40
		} else if g.ecu == nil && g.img == nil {
			nRec := len(cargarArchivosRecientes())
			if nRec > 5 {
				nRec = 5
			}
			recH := int32(0)
			if nRec > 0 {
				recH = 44 + int32(nRec)*58
			}
			actsH := int32(68)
			if w-pad*2 < 760 {
				actsH = 68*2 + 10
			}
			contentH = int32(60 + 154 + 14 + actsH + recH + 28)
		}
	case 5:
		if g.dash.verDone && len(g.dash.verFallos) > 0 {
			contentH = int32(160 + len(g.dash.verFallos)*22 + 56)
		}
	case 6:
		if g.dash.csDone && !g.dash.csRunning {
			nRows := len(g.dash.csRows)
			if len(g.dash.csPerfiles) > nRows {
				nRows = len(g.dash.csPerfiles)
			}
			contentH = int32(150 + nRows*24 + 56)
		}
	case 7:
		if g.dash.qfDone && len(g.dash.qfProps) > 0 {
			contentH = int32(48 + len(g.dash.qfProps)*24 + 40)
		}
	}
	maxScroll := contentH - viewH
	if maxScroll < 0 {
		maxScroll = 0
	}
	if g.dashScroll > maxScroll {
		g.dashScroll = maxScroll
	}
	if g.dashScroll < 0 {
		g.dashScroll = 0
	}
	g.dashContentH = contentH
	scrollY := g.dashScroll

	effW := w
	if contentH > viewH {
		effW = w - 16
	}

	switch g.tabActiva {
	case 4:
		if g.dash.infoTitulo != "" {
			g.pintarDashInfo(hdc, effW, h, pad, scrollY)
		} else {
			g.pintarDashProyecto(hdc, effW, h, pad, scrollY)
		}
	case 5:
		g.pintarDashVerificar(hdc, effW, h, pad, scrollY)
	case 6:
		g.pintarDashChecksums(hdc, effW, h, pad, scrollY)
	case 7:
		g.pintarDashQuickFix(hdc, effW, h, pad, scrollY)
	}

	// Re-pintar cabecera superior fija (46px) encima del contenido desplazado para corte limpio
	th := currentTheme()
	fillSolidRect(hdc, 1, 1, w-1, 46, th.Panel.r, th.Panel.g, th.Panel.b)
	drawLine(hdc, 1, 46, w-1, 46, 1, th.Border.r, th.Border.g, th.Border.b)
	g.pintarCabeceraDashboardFija(hdc, w, pad)

	if contentH > viewH {
		g.dibujarScrollbarVerticalCanvas(hdc, w-15, 48, w-3, h-3, int64(g.dashScroll), int64(viewH), int64(contentH))
	}
}

func (g *guiAppState) pintarCabeceraDashboardFija(hdc syscall.Handle, w, pad int32) {
	th := currentTheme()
	switch g.tabActiva {
	case 4:
		if g.dash.infoTitulo != "" {
			drawTextAt(hdc, g.fontTitle, g.dash.infoTitulo, pad, 6, w-pad, 40, th.Text.r, th.Text.g, th.Text.b, gDTLeft|gDTVCenter|gDTSingleLine)
			return
		}
		titulo := tr("proj_summary", "Resumen del Proyecto ECU")
		if g.ecu != nil && g.ecu.Nombre != "" {
			titulo = fmt.Sprintf("%s — %s", tr("tab_proj", "Proyecto"), g.ecu.Nombre)
		}
		drawTextAt(hdc, g.fontTitle, titulo, pad, 6, w-190, 40, th.Text.r, th.Text.g, th.Text.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000)
		if g.ecu != nil && g.img != nil {
			g.drawBadge(hdc, w-172, 11, w-pad, 35, "A2L + BIN OK", th.Panel, th.Success(), lightenRGB(th.Success(), 0.35))
		} else if g.ecu != nil {
			g.drawBadge(hdc, w-152, 11, w-pad, 35, "A2L / XDF", th.Panel, th.Accent, lightenRGB(th.Accent, 0.28))
		} else {
			g.drawBadge(hdc, w-156, 11, w-pad, 35, tr("no_proj", "SIN PROYECTO"), th.Panel, th.Muted, th.Text)
		}
	case 5:
		drawTextAt(hdc, g.fontTitle, tr("ver_title", "Verificación de Calibración (A2L + Binario)"), pad, 6, w-190, 40, th.Text.r, th.Text.g, th.Text.b, gDTLeft|gDTVCenter|gDTSingleLine)
		if g.dash.verDone {
			okVer := g.dash.verFuera == 0 && g.dash.verConDir > 0 && g.dash.verSinTipo < g.dash.verTotal
			if okVer {
				g.drawBadge(hdc, w-160, 11, w-pad, 35, tr("ver_ok_badge", "CONFORME (0 FALLOS)"), rgbColor{0x11, 0x35, 0x21}, rgbColor{0x22, 0xC5, 0x5E}, rgbColor{0x86, 0xEF, 0xAC})
			} else {
				g.drawBadge(hdc, w-150, 11, w-pad, 35, tr("ver_fail_badge", "CON FALLOS"), rgbColor{0x3B, 0x16, 0x1A}, rgbColor{0xEF, 0x44, 0x44}, rgbColor{0xFC, 0xA5, 0xA5})
			}
		}
	case 6:
		drawTextAt(hdc, g.fontTitle, tr("cs_title", "Escaneo de Checksums"), pad, 6, w-210, 40, th.Text.r, th.Text.g, th.Text.b, gDTLeft|gDTVCenter|gDTSingleLine)
		if g.dash.csRunning {
			g.drawBadge(hdc, w-180, 11, w-pad, 35, tr("cs_scanning", "ESCANEANDO..."), rgbColor{0x16, 0x32, 0x4F}, rgbColor{0x38, 0xBD, 0xF8}, rgbColor{0xBA, 0xE6, 0xFD})
		} else if g.dash.csDone {
			if g.dash.csDiff == 0 {
				g.drawBadge(hdc, w-190, 11, w-pad, 35, fmt.Sprintf("%d OK  |  0 DIFF", g.dash.csOK), rgbColor{0x11, 0x35, 0x21}, rgbColor{0x22, 0xC5, 0x5E}, rgbColor{0x86, 0xEF, 0xAC})
			} else {
				g.drawBadge(hdc, w-190, 11, w-pad, 35, fmt.Sprintf("%d DIFF", g.dash.csDiff), rgbColor{0x42, 0x27, 0x09}, rgbColor{0xF5, 0x9E, 0x0B}, rgbColor{0xFD, 0xE6, 0x8A})
			}
		}
	case 7:
		drawTextAt(hdc, g.fontTitle, tr("qf_title", "QuickFix — Propuestas Automáticas"), pad, 6, w-190, 40, th.Text.r, th.Text.g, th.Text.b, gDTLeft|gDTVCenter|gDTSingleLine)
		if g.dash.qfDone {
			if len(g.dash.qfProps) == 0 {
				g.drawBadge(hdc, w-160, 11, w-pad, 35, tr("qf_zero", "0 PENDIENTES"), rgbColor{0x11, 0x35, 0x21}, rgbColor{0x22, 0xC5, 0x5E}, rgbColor{0x86, 0xEF, 0xAC})
			} else {
				wnHi := lightenRGB(th.Warning(), 0.35)
				g.drawBadge(hdc, w-170, 11, w-pad, 35, fmt.Sprintf("%d %s", len(g.dash.qfProps), tr("qf_props_badge", "PROPUESTAS")), th.Panel, th.Warning(), wnHi)
			}
		}
	}
}

func (g *guiAppState) pintarDashInfo(hdc syscall.Handle, w, h, pad, scrollY int32) {
	th := currentTheme()
	cardTop := int32(62)
	drawCard(hdc, pad, cardTop, w-pad, h-pad, th.Accent, true)
	y := cardTop + 16 - scrollY
	for _, ln := range g.dash.infoLineas {
		if y+22 < cardTop+8 {
			y += 24
			continue
		}
		if y > h-pad-20 {
			break
		}
		if strings.TrimSpace(ln) == "" {
			y += 10
			continue
		}
		fontUse := g.fontUI
		if strings.Contains(ln, "|") {
			fontUse = g.fontMono
		}
		drawTextAt(hdc, fontUse, ln, pad+16, y, w-pad-16, y+22, th.Text.r, th.Text.g, th.Text.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000)
		y += 24
	}
}

func (g *guiAppState) pintarDashProyecto(hdc syscall.Handle, w, h, pad, scrollY int32) {
	y := int32(60) - scrollY
	if g.ecu == nil && g.img == nil {
		th := currentTheme()
		g.welcomeHits = g.welcomeHits[:0]

		// 1) Tarjeta Hero / Dropzone arquitectónica (sobria, sin barra amarilla chillona ni texto genérico centrado)
		dropH := int32(154)
		heroHover := g.welcomeHoverIdx == 0
		heroTop := lightenRGB(th.Panel, 0.03)
		heroBot := darkenRGB(th.Panel, 0.04)
		heroBd := th.Border
		if heroHover {
			heroTop = lightenRGB(th.Panel, 0.055)
			heroBd = blendRGB(th.Border, th.Accent, 0.65)
		}
		rad := th.Radius
		if rad < 6 {
			rad = 6
		}
		drawGlassSurface(hdc, pad, y, w-pad, y+dropH, rad, heroTop, heroBot, heroBd, lightenRGB(heroBd, 0.14), true)

		// Filete lateral izquierdo de ingeniería en color de acento único del tema
		accBar := blendRGB(th.Border, th.Accent, 0.85)
		if heroHover {
			accBar = th.Accent
		}
		fillSolidRect(hdc, pad+1, y+8, pad+4, y+dropH-34, accBar.r, accBar.g, accBar.b)

		// Retículas sutiles en esquinas derechas del área drop (estética instrumento técnico)
		brkC := blendRGB(th.Panel, th.Border, 0.70)
		if heroHover {
			brkC = blendRGB(th.Border, th.Accent, 0.55)
		}
		rx2 := w - pad - 10
		ry1 := y + 10
		ry2 := y + dropH - 36
		drawLine(hdc, rx2-10, ry1, rx2, ry1, 1, brkC.r, brkC.g, brkC.b)
		drawLine(hdc, rx2, ry1, rx2, ry1+10, 1, brkC.r, brkC.g, brkC.b)
		drawLine(hdc, rx2-10, ry2, rx2, ry2, 1, brkC.r, brkC.g, brkC.b)
		drawLine(hdc, rx2, ry2-10, rx2, ry2, 1, brkC.r, brkC.g, brkC.b)

		// Área de texto izquierda + micro-gráfica vectorial ECU a la derecha si cabe
		textRight := w - pad - 20
		if w-pad*2 >= 640 {
			graphW := int32(210)
			if w-pad*2 >= 920 {
				graphW = 260
			}
			gx1 := w - pad - graphW - 18
			gx2 := w - pad - 18
			drawWelcomeTelemetryGraph(hdc, gx1, y+14, gx2, y+dropH-38, heroHover)
			textRight = gx1 - 16
		}

		// Emblema vectorial ECU 46x46
		drawWelcomeHeroChipIcon(hdc, pad+18, y+18, 46, heroHover)

		// Título y llamada a la acción alineados con claridad tipográfica
		txLeft := pad + 78
		welcomeTxt := strings.ReplaceAll(tr("welcome", "Bienvenido a Binols "+binols.AppVersion), "7.2.2", binols.AppVersion)
		drawTextAt(hdc, g.fontTitle, welcomeTxt, txLeft, y+16, textRight, y+44, th.Text.r, th.Text.g, th.Text.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000)
		ctaCol := blendRGB(th.Text, th.Accent, 0.42)
		if heroHover {
			ctaCol = th.Accent
		}
		drawTextAt(hdc, g.fontBold, tr("wh_drop_title", "Suelta un archivo ECU aquí o haz clic para abrir"), txLeft, y+44, textRight, y+66, ctaCol.r, ctaCol.g, ctaCol.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000)

		// Píldoras individuales de formatos soportados (ancho real medido con GetTextExtentPoint32W)
		fmts := []string{".bin", ".hex", ".s19", ".a2l", ".xdf", ".ols", ".olsx", ".kp", ".bproj", ".zip"}
		px := txLeft
		py := y + 74
		for _, ext := range fmts {
			pw := dashMeasureTextW(hdc, g.fontMono, ext) + 14
			if px+pw > textRight {
				break
			}
			drawKbdPill(hdc, g.fontMono, ext, px, py, px+pw, py+22, false)
			px += pw + 6
		}

		// Franja inferior integrada de atajos y estado del catálogo (con recorte redondeado limpio)
		footY := y + dropH - 30
		footBg := darkenRGB(th.Panel, 0.06)
		savedFoot, _, _ := fnSaveDC.Call(uintptr(hdc))
		rgnFoot, _, _ := fnCreateRoundRectRgn.Call(uintptr(pad+1), uintptr(y+1), uintptr(w-pad), uintptr(y+dropH), uintptr(rad), uintptr(rad))
		if rgnFoot != 0 {
			fnExtSelectClipRgn.Call(uintptr(hdc), rgnFoot, gRgnAnd)
		}
		fillSolidRect(hdc, pad+1, footY, w-pad-1, y+dropH-1, footBg.r, footBg.g, footBg.b)
		if rgnFoot != 0 {
			fnRestoreDC.Call(uintptr(hdc), savedFoot)
			fnDeleteObject.Call(rgnFoot)
		} else {
			fnRestoreDC.Call(uintptr(hdc), savedFoot)
		}
		drawLine(hdc, pad+1, footY, w-pad-1, footY, 1, th.Border.r, th.Border.g, th.Border.b)
		hintPalette := fmt.Sprintf(tr("welcome_fase1_hint", "Ctrl+K: Paleta de Comandos  |  Ctrl+Alt+B: Ramas .bproj v2  |  %d Vehículos/ECUs offline"),
			binols.TotalVehiculosDB())
		drawTextAt(hdc, g.fontMono, hintPalette, pad+18, footY+2, w-pad-18, y+dropH-2, th.Muted.r, th.Muted.g, th.Muted.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000)

		g.welcomeHits = append(g.welcomeHits, welcomeHitRect{x1: pad, y1: y, x2: w - pad, y2: y + dropH, action: "open_bin"})

		// 2) 5 accesos rápidos profesionales (paleta monocroma cohesiva del tema + único acento, cero arcoíris de IA)
		//    En ventanas anchas: 1 fila de 5; en ventanas estrechas (<760px útiles): 2 filas (3 arriba + 2 abajo) para 0 truncamientos.
		actY := y + dropH + 14
		actH := int32(68)
		acts := []struct {
			lbl     string
			sub     string
			action  string
			primary bool
		}{
			{tr("wh_act_bin", "Abrir Binario"), "Ctrl+B", "open_bin", true},
			{tr("wh_act_a2l", "Abrir A2L / XDF"), "Ctrl+O", "open_a2l", false},
			{tr("wh_act_proj", "Abrir .bproj"), "v2 Delta", "open_proj", false},
			{tr("wh_act_veh", "Catálogo Vehículos"), fmt.Sprintf("%d ECUs", binols.TotalVehiculosDB()), "veh_db", false},
			{tr("wh_act_ai", "Asistente IA"), "Ctrl+Shift+A", "ai", false},
		}
		gap := int32(10)
		totalInner := w - pad*2
		twoRows := totalInner < 760
		actsBottom := actY + actH
		if twoRows {
			actsBottom = actY + actH*2 + gap
		}

		drawActionTile := func(i int, cx1, cy1, cx2, cy2 int32) {
			a := acts[i]
			tileW := cx2 - cx1
			hitIdx := len(g.welcomeHits)
			hovered := g.welcomeHoverIdx == hitIdx
			cTop := lightenRGB(th.Panel, 0.025)
			cBot := darkenRGB(th.Panel, 0.03)
			cBd := th.Border
			if a.primary {
				cTop = blendRGB(cTop, th.Accent, 0.05)
				cBd = blendRGB(th.Border, th.Accent, 0.42)
			}
			if hovered {
				cTop = lightenRGB(th.Surface, 0.04)
				cBot = th.Panel
				cBd = blendRGB(th.Border, th.Accent, 0.78)
			}
			drawGlassSurface(hdc, cx1, cy1, cx2, cy2, rad, cTop, cBot, cBd, lightenRGB(cBd, 0.12), true)
			if hovered {
				fillSolidRect(hdc, cx1+6, cy2-3, cx2-6, cy2-1, th.Accent.r, th.Accent.g, th.Accent.b)
			} else if a.primary {
				accSoft := blendRGB(th.Border, th.Accent, 0.75)
				fillSolidRect(hdc, cx1+1, cy1+10, cx1+3, cy2-10, accSoft.r, accSoft.g, accSoft.b)
			}

			iconCol := blendRGB(th.Muted, th.Text, 0.50)
			iconMuted := th.Muted
			if a.primary || hovered {
				iconCol = th.Accent
				iconMuted = blendRGB(th.Muted, th.Accent, 0.45)
			}

			ibX := cx1 + 12
			ibY := cy1 + 10
			drawGlassSurface(hdc, ibX, ibY, ibX+26, ibY+26, 5, th.Surface, darkenRGB(th.Surface, 0.05), th.Border, th.Border, false)
			drawWelcomeActionIcon(hdc, a.action, ibX+13, ibY+13, iconCol, iconMuted)

			kbdW := dashMeasureTextW(hdc, g.fontMono, a.sub) + 16
			maxKbdW := tileW - 52
			if kbdW > maxKbdW {
				kbdW = maxKbdW
			}
			if kbdW >= 36 {
				drawKbdPill(hdc, g.fontMono, a.sub, cx2-10-kbdW, cy1+12, cx2-10, cy1+32, hovered || a.primary)
			}
			drawTextAt(hdc, g.fontBold, a.lbl, cx1+12, cy1+40, cx2-10, cy1+62, th.Text.r, th.Text.g, th.Text.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000)
			g.welcomeHits = append(g.welcomeHits, welcomeHitRect{x1: cx1, y1: cy1, x2: cx2, y2: cy2, action: a.action})
		}

		if !twoRows {
			cardW := (totalInner - gap*int32(len(acts)-1)) / int32(len(acts))
			for i := range acts {
				cx1 := pad + int32(i)*(cardW+gap)
				cx2 := cx1 + cardW
				if i == len(acts)-1 {
					cx2 = w - pad
				}
				drawActionTile(i, cx1, actY, cx2, actY+actH)
			}
		} else if totalInner >= 260 {
			// Fila 1: 3 tarjetas (0..2)
			w3 := (totalInner - gap*2) / 3
			for i := 0; i < 3; i++ {
				cx1 := pad + int32(i)*(w3+gap)
				cx2 := cx1 + w3
				if i == 2 {
					cx2 = w - pad
				}
				drawActionTile(i, cx1, actY, cx2, actY+actH)
			}
			// Fila 2: 2 tarjetas (3..4)
			y2 := actY + actH + gap
			w2 := (totalInner - gap) / 2
			drawActionTile(3, pad, y2, pad+w2, y2+actH)
			drawActionTile(4, pad+w2+gap, y2, w-pad, y2+actH)
		}

		// 3) Tarjetas clicables de proyectos/binarios recientes con emblemas vectoriales y cápsula de formato
		if rec := cargarArchivosRecientes(); len(rec) > 0 {
			ry := actsBottom + 20
			drawTextAt(hdc, g.fontBold, tr("wh_recent_click", "Haz clic en cualquier archivo reciente para abrirlo:"), pad, ry, w-pad, ry+22, th.Muted.r, th.Muted.g, th.Muted.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000)
			ry += 28
			maxShow := len(rec)
			if maxShow > 5 {
				maxShow = 5
			}
			for i := 0; i < maxShow; i++ {
				rp := rec[i]
				if ry+52 > h-pad+scrollY {
					break
				}
				hitIdx := len(g.welcomeHits)
				hovered := g.welcomeHoverIdx == hitIdx
				base := filepath.Base(rp)
				ext := strings.ToUpper(strings.TrimPrefix(filepath.Ext(base), "."))
				if ext == "" {
					ext = "BIN"
				}
				em := binols.ObtenerEmblemaMarca(base)

				rTop := lightenRGB(th.Panel, 0.02)
				rBot := darkenRGB(th.Panel, 0.03)
				rBd := th.Border
				if hovered {
					rTop = lightenRGB(th.Surface, 0.035)
					rBot = th.Panel
					rBd = blendRGB(th.Border, th.Accent, 0.72)
				}
				drawGlassSurface(hdc, pad, ry, w-pad, ry+50, rad, rTop, rBot, rBd, lightenRGB(rBd, 0.10), true)
				if hovered {
					fillSolidRect(hdc, pad+1, ry+8, pad+4, ry+42, th.Accent.r, th.Accent.g, th.Accent.b)
				}
				dibujarEmblemaMarcaGDI(hdc, g.fontBold, pad+12, ry+7, 36, em)

				extLabel := "." + ext
				extPillW := dashMeasureTextW(hdc, g.fontMono, extLabel) + 18
				if extPillW < 48 {
					extPillW = 48
				}
				if extPillW > 86 {
					extPillW = 86
				}
				txtEnd := w - pad - extPillW - 22
				drawTextAt(hdc, g.fontBold, base, pad+58, ry+6, txtEnd, ry+26, th.Text.r, th.Text.g, th.Text.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000)
				drawTextAt(hdc, g.fontMono, rp, pad+58, ry+26, txtEnd, ry+44, th.Muted.r, th.Muted.g, th.Muted.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000)
				drawKbdPill(hdc, g.fontMono, extLabel, w-pad-extPillW-12, ry+14, w-pad-12, ry+36, hovered)

				g.welcomeHits = append(g.welcomeHits, welcomeHitRect{x1: pad, y1: ry, x2: w - pad, y2: ry + 50, action: "recent", path: rp})
				ry += 58
			}
		}
		return
	}

	// 4 Tarjetas KPI en fila
	nCar, nMap, nSeg := 0, 0, 0
	if g.ecu != nil {
		nCar = len(g.ecu.Caracteristicas)
		nSeg = len(g.ecu.Segmentos)
		for _, c := range g.ecu.Caracteristicas {
			if len(c.Dims) >= 2 {
				nMap++
			}
		}
	}
	binStr, binSub := "—", tr("no_file", "Sin archivo")
	if g.img != nil {
		tb := g.img.TotalBytes()
		if tb >= 1024*1024 {
			binStr = fmt.Sprintf("%.2f MB", float64(tb)/(1024*1024))
		} else if tb >= 1024 {
			binStr = fmt.Sprintf("%.1f KB", float64(tb)/1024.0)
		} else {
			binStr = fmt.Sprintf("%d B", tb)
		}
		binSub = g.imgFmt.Nombre()
	}

	gap := int32(10)
	cw := (w - 2*pad - 3*gap) / 4
	ch := int32(82)
	th := currentTheme()
	kpiTone1 := th.Accent
	kpiTone2 := blendRGB(th.Border, th.Accent, 0.55)
	kpiTone3 := blendRGB(th.Border, th.Muted, 0.70)
	kpiTone4 := blendRGB(th.Border, th.Accent, 0.35)
	g.drawKPICard(hdc, pad, y, pad+cw, y+ch, tr("kpi_chars", "CARACTERÍSTICAS"), fmt.Sprintf("%d", nCar), tr("kpi_chars_sub", "Definiciones A2L"), kpiTone1)
	g.drawKPICard(hdc, pad+(cw+gap), y, pad+2*cw+gap, y+ch, tr("kpi_maps", "MAPAS 2D / 3D"), fmt.Sprintf("%d", nMap), tr("kpi_maps_sub", "Tablas calibrables"), kpiTone2)
	g.drawKPICard(hdc, pad+2*(cw+gap), y, pad+3*cw+2*gap, y+ch, tr("kpi_segs", "SEGMENTOS"), fmt.Sprintf("%d", nSeg), tr("kpi_segs_sub", "Regiones FLASH/RAM"), kpiTone3)
	g.drawKPICard(hdc, pad+3*(cw+gap), y, w-pad, y+ch, tr("kpi_bin", "IMAGEN BINARIA"), binStr, binSub, kpiTone4)
	y += ch + 14

	// Tarjeta de archivos cargados
	drawCard(hdc, pad, y, w-pad, y+96, th.Accent, false)
	drawTextAt(hdc, g.fontBold, tr("proj_files", "Archivos del proyecto"), pad+14, y+8, w-pad-14, y+28, th.Text.r, th.Text.g, th.Text.b, gDTLeft|gDTVCenter|gDTSingleLine)
	drawLine(hdc, pad+1, y+30, w-pad-1, y+30, 1, th.Border.r, th.Border.g, th.Border.b)
	drawTextAt(hdc, g.fontUI, tr("def_label", "Definición A2L:"), pad+14, y+38, pad+130, y+58, th.Muted.r, th.Muted.g, th.Muted.b, gDTLeft|gDTVCenter|gDTSingleLine)
	a2lTxt := tr("not_loaded", "No cargado")
	if g.a2lPath != "" {
		a2lTxt = g.a2lPath
	}
	drawTextAt(hdc, g.fontMono, a2lTxt, pad+134, y+38, w-pad-14, y+58, th.Text.r, th.Text.g, th.Text.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000)

	drawTextAt(hdc, g.fontUI, tr("bin_label", "Imagen Binaria:"), pad+14, y+64, pad+130, y+84, th.Muted.r, th.Muted.g, th.Muted.b, gDTLeft|gDTVCenter|gDTSingleLine)
	binTxt := tr("not_loaded", "No cargado")
	if g.binPath != "" {
		binTxt = g.binPath
	}
	accHi := lightenRGB(th.Accent, 0.25)
	drawTextAt(hdc, g.fontMono, binTxt, pad+134, y+64, w-pad-14, y+84, accHi.r, accHi.g, accHi.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000)
	y += 110

	// Tarjeta ECU Identification & Calibration ID (Hardware, Software, Upgrade, Spare PN, MCU, VIN)
	if g.img != nil {
		p := g.perfilECU
		ecuModel := strings.TrimSpace(p.ModeloECU)
		if ecuModel == "" {
			ecuModel = strings.TrimSpace(p.Familia)
		}
		if ecuModel == "" || ecuModel == "ECU Genérica" {
			ecuModel = tr("ecu_generic", "Generic ECU")
		}
		swTxt := strings.TrimSpace(p.SWVersion)
		if swTxt == "" {
			swTxt = strings.TrimSpace(p.SoftwareID)
		}
		valOrDash := func(s string) string {
			if strings.TrimSpace(s) == "" {
				return "—"
			}
			return strings.TrimSpace(s)
		}
		ecuCardH := int32(142)
		drawCard(hdc, pad, y, w-pad, y+ecuCardH, th.Accent, true)
		hdrTitle := tr("ecu_id_card_title", "ECU Identification & Calibration ID")
		drawTextAt(hdc, g.fontBold, hdrTitle, pad+14, y+8, w-pad-230, y+28, th.Text.r, th.Text.g, th.Text.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000)
		badgeW := dashMeasureTextW(hdc, g.fontBold, ecuModel) + 34
		if badgeW < 110 {
			badgeW = 110
		}
		if badgeW > 280 {
			badgeW = 280
		}
		g.drawBadge(hdc, w-pad-badgeW-10, y+6, w-pad-10, y+28, ecuModel, th.Panel, th.Accent, lightenRGB(th.Accent, 0.25))
		drawLine(hdc, pad+1, y+32, w-pad-1, y+32, 1, th.Border.r, th.Border.g, th.Border.b)

		colMid := pad + (w-2*pad)/2
		lblW := int32(106)
		if (w - 2*pad) < 580 {
			lblW = 86
		}
		drawKV := func(x1, x2, ry int32, k, v string, highlight bool) {
			drawTextAt(hdc, g.fontUI, k, x1, ry, x1+lblW, ry+22, th.Muted.r, th.Muted.g, th.Muted.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000|0x00000800)
			vc := th.Text
			if highlight && v != "—" {
				vc = accHi
			} else if v == "—" {
				vc = th.Muted
			}
			drawTextAt(hdc, g.fontMono, v, x1+lblW+4, ry, x2-8, ry+22, vc.r, vc.g, vc.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000|0x00000800)
		}
		descStr := strings.TrimSpace(p.Descripcion)
		if descStr == "" {
			descStr = strings.TrimSpace(p.MCU)
		}
		drawKV(pad+14, colMid, y+38, tr("ecu_id_mcu", "MCU / Arch:"), valOrDash(p.MCU), false)
		drawKV(colMid+8, w-pad-10, y+38, tr("ecu_id_desc", "ECU Family:"), valOrDash(descStr), false)

		drawKV(pad+14, colMid, y+62, tr("ecu_id_hw", "HW Number:"), valOrDash(p.HWNumber), true)
		drawKV(colMid+8, w-pad-10, y+62, tr("ecu_id_sw", "SW Version:"), valOrDash(swTxt), true)

		drawKV(pad+14, colMid, y+86, tr("ecu_id_sw_upg", "SW Upgrade:"), valOrDash(p.SWUpgrade), true)
		drawKV(colMid+8, w-pad-10, y+86, tr("ecu_id_spare", "Spare PN:"), valOrDash(p.SparePN), false)

		drawKV(pad+14, colMid, y+110, tr("ecu_id_variant", "Variant:"), valOrDash(p.Variante), false)
		drawKV(colMid+8, w-pad-10, y+110, tr("ecu_id_vin", "VIN:"), valOrDash(p.VIN), false)
		y += ecuCardH + 14
	}

	// Tabla de segmentos de memoria
	if g.ecu != nil && len(g.ecu.Segmentos) > 0 && y < h-40 {
		tblH := h - y - pad
		if tblH < 90 {
			tblH = 90
		}
		drawCard(hdc, pad, y, w-pad, y+tblH, th.Success(), false)
		fillSolidRect(hdc, pad+1, y+1, w-pad-1, y+28, th.Surface.r, th.Surface.g, th.Surface.b)
		drawLine(hdc, pad+1, y+28, w-pad-1, y+28, 1, th.Border.r, th.Border.g, th.Border.b)
		drawTextAt(hdc, g.fontBold, tr("col_seg", "Segmento"), pad+14, y+2, pad+190, y+28, th.Muted.r, th.Muted.g, th.Muted.b, gDTLeft|gDTVCenter|gDTSingleLine)
		drawTextAt(hdc, g.fontBold, tr("col_addr", "Dirección"), pad+196, y+2, pad+320, y+28, th.Muted.r, th.Muted.g, th.Muted.b, gDTLeft|gDTVCenter|gDTSingleLine)
		drawTextAt(hdc, g.fontBold, tr("col_size", "Tamaño"), pad+326, y+2, pad+440, y+28, th.Muted.r, th.Muted.g, th.Muted.b, gDTLeft|gDTVCenter|gDTSingleLine)
		drawTextAt(hdc, g.fontBold, tr("col_memtype", "Tipo / Memoria"), pad+446, y+2, w-pad-14, y+28, th.Muted.r, th.Muted.g, th.Muted.b, gDTLeft|gDTVCenter|gDTSingleLine)

		altRow := blendRGB(th.Bg, th.Panel, 0.55)
		ry := y + 32
		for i, s := range g.ecu.Segmentos {
			if ry+24 > y+tblH-4 {
				break
			}
			if i%2 == 1 {
				fillSolidRect(hdc, pad+2, ry, w-pad-2, ry+24, altRow.r, altRow.g, altRow.b)
			}
			dir, sz := uint64(0), uint64(0)
			if s.Address != nil {
				dir = *s.Address
			}
			if s.Size != nil {
				sz = *s.Size
			}
			drawTextAt(hdc, g.fontUI, s.Nombre, pad+14, ry, pad+190, ry+24, th.Text.r, th.Text.g, th.Text.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000)
			drawTextAt(hdc, g.fontMono, fmt.Sprintf("0x%08X", dir), pad+196, ry, pad+320, ry+24, accHi.r, accHi.g, accHi.b, gDTLeft|gDTVCenter|gDTSingleLine)
			drawTextAt(hdc, g.fontMono, fmt.Sprintf("0x%06X", sz), pad+326, ry, pad+440, ry+24, th.Text.r, th.Text.g, th.Text.b, gDTLeft|gDTVCenter|gDTSingleLine)
			drawTextAt(hdc, g.fontUI, fmt.Sprintf("%s / %s", s.PrgType, s.MemoryType), pad+446, ry, w-pad-14, ry+24, th.Muted.r, th.Muted.g, th.Muted.b, gDTLeft|gDTVCenter|gDTSingleLine)
			ry += 25
		}
	}
}

func (g *guiAppState) pintarDashVerificar(hdc syscall.Handle, w, h, pad, scrollY int32) {
	drawTextAt(hdc, g.fontTitle, tr("ver_title", "Verificación de Calibración (A2L + Binario)"), pad, 6, w-190, 40, 0xF8, 0xFA, 0xFC, gDTLeft|gDTVCenter|gDTSingleLine)
	if !g.dash.verDone {
		drawCard(hdc, pad, 64, w-pad, 130, rgbColor{0x38, 0xBD, 0xF8}, true)
		drawTextAt(hdc, g.fontUI, tr("ver_empty", "Carga un archivo A2L y un Binario para ejecutar la verificación automática."), pad+16, 84, w-pad-16, 110, 0xCB, 0xD5, 0xE1, gDTLeft|gDTVCenter|gDTSingleLine)
		return
	}
	okVer := g.dash.verFuera == 0 && g.dash.verConDir > 0 && g.dash.verSinTipo < g.dash.verTotal
	if okVer {
		g.drawBadge(hdc, w-160, 11, w-pad, 35, tr("ver_ok_badge", "CONFORME (0 FALLOS)"), rgbColor{0x11, 0x35, 0x21}, rgbColor{0x22, 0xC5, 0x5E}, rgbColor{0x86, 0xEF, 0xAC})
	} else {
		g.drawBadge(hdc, w-150, 11, w-pad, 35, tr("ver_fail_badge", "CON FALLOS"), rgbColor{0x3B, 0x16, 0x1A}, rgbColor{0xEF, 0x44, 0x44}, rgbColor{0xFC, 0xA5, 0xA5})
	}

	y := int32(60) - scrollY
	gap := int32(10)
	cw := (w - 2*pad - 3*gap) / 4
	ch := int32(82)
	g.drawKPICard(hdc, pad, y, pad+cw, y+ch, tr("kpi_checked", "COMPROBADAS"), fmt.Sprintf("%d", g.dash.verTotal), tr("kpi_checked_sub", "Total entradas A2L"), rgbColor{0x38, 0xBD, 0xF8})
	g.drawKPICard(hdc, pad+(cw+gap), y, pad+2*cw+gap, y+ch, tr("kpi_valid_addr", "DIRECCIÓN VÁLIDA"), fmt.Sprintf("%d", g.dash.verConDir), tr("kpi_valid_sub", "Dentro del binario"), rgbColor{0x22, 0xC5, 0x5E})
	colFuera := rgbColor{0x22, 0xC5, 0x5E}
	if g.dash.verFuera > 0 {
		colFuera = rgbColor{0xEF, 0x44, 0x44}
	}
	g.drawKPICard(hdc, pad+2*(cw+gap), y, pad+3*cw+2*gap, y+ch, tr("kpi_oob", "FUERA DE IMAGEN"), fmt.Sprintf("%d", g.dash.verFuera), tr("kpi_oob_sub", "Direcciones inválidas"), colFuera)
	colTipo := rgbColor{0x94, 0xA3, 0xB8}
	if g.dash.verSinTipo > 0 {
		colTipo = rgbColor{0xF5, 0x9E, 0x0B}
	}
	g.drawKPICard(hdc, pad+3*(cw+gap), y, w-pad, y+ch, tr("kpi_nonstd", "TIPOS NO ESTÁNDAR"), fmt.Sprintf("%d", g.dash.verSinTipo), tr("kpi_nonstd_sub", "Formatos especiales"), colTipo)
	y += ch + 16

	if len(g.dash.verFallos) == 0 {
		drawCard(hdc, pad, y, w-pad, y+86, rgbColor{0x22, 0xC5, 0x5E}, true)
		drawTextAt(hdc, g.fontTitle, tr("ver_all_ok", "Todas las direcciones y formatos son válidos"), pad+18, y+16, w-pad-18, y+44, 0x86, 0xEF, 0xAC, gDTLeft|gDTVCenter|gDTSingleLine)
		drawTextAt(hdc, g.fontUI, tr("ver_all_ok_sub", "El archivo A2L coincide correctamente con el mapa de memoria del binario cargado."), pad+18, y+46, w-pad-18, y+70, 0xCB, 0xD5, 0xE1, gDTLeft|gDTVCenter|gDTSingleLine)
	} else {
		drawCard(hdc, pad, y, w-pad, h-pad, rgbColor{0xEF, 0x44, 0x44}, true)
		drawTextAt(hdc, g.fontBold, tr("ver_oob_detail", "Detalle de direcciones fuera de la imagen"), pad+16, y+12, w-pad-16, y+32, 0xFC, 0xA5, 0xA5, gDTLeft|gDTVCenter|gDTSingleLine)
		ry := y + 38
		for _, f := range g.dash.verFallos {
			if ry+22 > h-pad-6 {
				break
			}
			drawTextAt(hdc, g.fontMono, "• "+f, pad+16, ry, w-pad-16, ry+20, 0xE2, 0xE8, 0xF0, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000)
			ry += 22
		}
	}
}

func (g *guiAppState) pintarDashChecksums(hdc syscall.Handle, w, h, pad, scrollY int32) {
	drawTextAt(hdc, g.fontTitle, tr("cs_title", "Escaneo de Checksums"), pad, 6, w-210, 40, 0xF8, 0xFA, 0xFC, gDTLeft|gDTVCenter|gDTSingleLine)
	if g.dash.csRunning {
		g.drawBadge(hdc, w-180, 11, w-pad, 35, tr("cs_scanning", "ESCANEANDO..."), rgbColor{0x16, 0x32, 0x4F}, rgbColor{0x38, 0xBD, 0xF8}, rgbColor{0xBA, 0xE6, 0xFD})
		drawCard(hdc, pad, 64, w-pad, 144, rgbColor{0x38, 0xBD, 0xF8}, true)
		drawTextAt(hdc, g.fontTitle, tr("cs_bg_title", "Analizando perfiles de checksum en segundo plano..."), pad+18, 82, w-pad-18, 110, 0xF8, 0xFA, 0xFC, gDTLeft|gDTVCenter|gDTSingleLine)
		drawTextAt(hdc, g.fontUI, tr("cs_bg_sub", "La interfaz permanece activa mientras se verifican todos los bloques del binario."), pad+18, 112, w-pad-18, 134, 0x94, 0xA3, 0xB8, gDTLeft|gDTVCenter|gDTSingleLine)
		return
	}
	if !g.dash.csDone {
		drawCard(hdc, pad, 64, w-pad, 130, rgbColor{0xF5, 0x9E, 0x0B}, true)
		drawTextAt(hdc, g.fontUI, tr("cs_empty", "Carga un archivo binario para escanear bloques de checksum."), pad+16, 84, w-pad-16, 110, 0xCB, 0xD5, 0xE1, gDTLeft|gDTVCenter|gDTSingleLine)
		return
	}

	if g.dash.csDiff == 0 {
		g.drawBadge(hdc, w-190, 11, w-pad, 35, fmt.Sprintf("%d OK  |  0 DIFF", g.dash.csOK), rgbColor{0x11, 0x35, 0x21}, rgbColor{0x22, 0xC5, 0x5E}, rgbColor{0x86, 0xEF, 0xAC})
	} else {
		g.drawBadge(hdc, w-190, 11, w-pad, 35, fmt.Sprintf("%d DIFF PENDIENTES", g.dash.csDiff), rgbColor{0x42, 0x27, 0x09}, rgbColor{0xF5, 0x9E, 0x0B}, rgbColor{0xFD, 0xE6, 0x8A})
	}

	y := int32(60) - scrollY
	gap := int32(10)
	cw := (w - 2*pad - 3*gap) / 4
	ch := int32(78)
	g.drawKPICard(hdc, pad, y, pad+cw, y+ch, tr("kpi_cs_ok", "BLOQUES OK"), fmt.Sprintf("%d", g.dash.csOK), tr("kpi_cs_ok_sub", "Conformes"), rgbColor{0x22, 0xC5, 0x5E})
	colDiff := rgbColor{0x22, 0xC5, 0x5E}
	if g.dash.csDiff > 0 {
		colDiff = rgbColor{0xF5, 0x9E, 0x0B}
	}
	g.drawKPICard(hdc, pad+(cw+gap), y, pad+2*cw+gap, y+ch, tr("kpi_cs_diff", "DIFERENCIAS"), fmt.Sprintf("%d", g.dash.csDiff), tr("kpi_cs_diff_sub", "Requieren recálculo"), colDiff)
	g.drawKPICard(hdc, pad+2*(cw+gap), y, pad+3*cw+2*gap, y+ch, tr("kpi_cs_prof", "PERFILES"), fmt.Sprintf("%d", len(g.dash.csPerfiles)), tr("kpi_cs_prof_sub", "Detectados"), rgbColor{0x38, 0xBD, 0xF8})
	g.drawKPICard(hdc, pad+3*(cw+gap), y, w-pad, y+ch, tr("kpi_cs_time", "TIEMPO"), fmt.Sprintf("%d ms", g.dash.csMs), tr("kpi_cs_time_sub", "Escaneo asíncrono"), rgbColor{0x63, 0x66, 0xF1})
	y += ch + 14

	// Tabla izquierda: Resumen por perfil | Tabla derecha: Bloques
	leftW := (w - 2*pad - 12) / 3
	if leftW > 230 {
		leftW = 230
	}
	if leftW < 180 {
		leftW = 180
	}
	tblH := h - y - pad
	if tblH < 120 {
		tblH = 120
	}
	th := currentTheme()
	altRow := blendRGB(th.Bg, th.Panel, 0.55)
	accHi := lightenRGB(th.Accent, 0.25)
	drawCard(hdc, pad, y, pad+leftW, y+tblH, th.Accent, false)
	fillSolidRect(hdc, pad+1, y+1, pad+leftW-1, y+28, th.Surface.r, th.Surface.g, th.Surface.b)
	drawLine(hdc, pad+1, y+28, pad+leftW-1, y+28, 1, th.Border.r, th.Border.g, th.Border.b)
	drawTextAt(hdc, g.fontBold, tr("col_profile", "Perfil"), pad+10, y+2, pad+100, y+28, th.Muted.r, th.Muted.g, th.Muted.b, gDTLeft|gDTVCenter|gDTSingleLine)
	okHi := lightenRGB(th.Success(), 0.35)
	wnHi := lightenRGB(th.Warning(), 0.35)
	drawTextAt(hdc, g.fontBold, "OK", pad+105, y+2, pad+165, y+28, okHi.r, okHi.g, okHi.b, gDTCenter|gDTVCenter|gDTSingleLine)
	drawTextAt(hdc, g.fontBold, "DIFF", pad+170, y+2, pad+leftW-8, y+28, wnHi.r, wnHi.g, wnHi.b, gDTCenter|gDTVCenter|gDTSingleLine)

	ry := y + 32
	for i, rp := range g.dash.csPerfiles {
		if ry+24 > y+tblH-4 {
			break
		}
		if i%2 == 1 {
			fillSolidRect(hdc, pad+2, ry, pad+leftW-2, ry+24, altRow.r, altRow.g, altRow.b)
		}
		drawTextAt(hdc, g.fontBold, rp.Nombre, pad+10, ry, pad+100, ry+24, th.Text.r, th.Text.g, th.Text.b, gDTLeft|gDTVCenter|gDTSingleLine)
		drawTextAt(hdc, g.fontMono, fmt.Sprintf("%d", rp.OK), pad+105, ry, pad+165, ry+24, okHi.r, okHi.g, okHi.b, gDTCenter|gDTVCenter|gDTSingleLine)
		dc := th.Muted
		if rp.Diff > 0 {
			dc = th.Warning()
		}
		drawTextAt(hdc, g.fontMono, fmt.Sprintf("%d", rp.Diff), pad+170, ry, pad+leftW-8, ry+24, dc.r, dc.g, dc.b, gDTCenter|gDTVCenter|gDTSingleLine)
		ry += 24
	}

	// Tabla derecha: Bloques individuales (DIFF primero, luego OK)
	rx := pad + leftW + 12
	drawCard(hdc, rx, y, w-pad, y+tblH, th.Success(), false)
	fillSolidRect(hdc, rx+1, y+1, w-pad-1, y+28, th.Surface.r, th.Surface.g, th.Surface.b)
	drawLine(hdc, rx+1, y+28, w-pad-1, y+28, 1, th.Border.r, th.Border.g, th.Border.b)
	drawTextAt(hdc, g.fontBold, tr("col_state", "Estado"), rx+10, y+2, rx+66, y+28, th.Muted.r, th.Muted.g, th.Muted.b, gDTCenter|gDTVCenter|gDTSingleLine)
	drawTextAt(hdc, g.fontBold, tr("col_profile", "Perfil"), rx+72, y+2, rx+148, y+28, th.Muted.r, th.Muted.g, th.Muted.b, gDTLeft|gDTVCenter|gDTSingleLine)
	drawTextAt(hdc, g.fontBold, tr("col_range", "Rango de memoria"), rx+152, y+2, rx+328, y+28, th.Muted.r, th.Muted.g, th.Muted.b, gDTLeft|gDTVCenter|gDTSingleLine)
	drawTextAt(hdc, g.fontBold, tr("col_val", "Valor"), rx+334, y+2, w-pad-10, y+28, th.Muted.r, th.Muted.g, th.Muted.b, gDTLeft|gDTVCenter|gDTSingleLine)

	ry = y + 32
	for i, row := range g.dash.csRows {
		if ry+24 > y+tblH-4 {
			break
		}
		if i%2 == 1 {
			fillSolidRect(hdc, rx+2, ry, w-pad-2, ry+24, altRow.r, altRow.g, altRow.b)
		}
		if row.EsDiff {
			g.drawBadge(hdc, rx+10, ry+3, rx+64, ry+21, "DIFF", th.Panel, th.Warning(), wnHi)
		} else {
			g.drawBadge(hdc, rx+10, ry+3, rx+64, ry+21, "OK", th.Panel, th.Success(), okHi)
		}
		drawTextAt(hdc, g.fontUI, row.Perfil, rx+72, ry, rx+148, ry+24, th.Text.r, th.Text.g, th.Text.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000)
		drawTextAt(hdc, g.fontMono, row.Rango, rx+152, ry, rx+328, ry+24, accHi.r, accHi.g, accHi.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000)
		drawTextAt(hdc, g.fontMono, row.Detalle, rx+334, ry, w-pad-10, ry+24, th.Muted.r, th.Muted.g, th.Muted.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000)
		ry += 24
	}
}

func (g *guiAppState) pintarDashQuickFix(hdc syscall.Handle, w, h, pad, scrollY int32) {
	drawTextAt(hdc, g.fontTitle, tr("qf_title", "QuickFix — Propuestas Automáticas"), pad, 6, w-190, 40, 0xF8, 0xFA, 0xFC, gDTLeft|gDTVCenter|gDTSingleLine)
	if !g.dash.qfDone {
		drawCard(hdc, pad, 64, w-pad, 130, rgbColor{0xF5, 0x9E, 0x0B}, true)
		drawTextAt(hdc, g.fontUI, tr("qf_empty", "Carga un A2L y un Binario para analizar reglas QuickFix."), pad+16, 84, w-pad-16, 110, 0xCB, 0xD5, 0xE1, gDTLeft|gDTVCenter|gDTSingleLine)
		return
	}
	y := int32(60) - scrollY
	if len(g.dash.qfProps) == 0 {
		g.drawBadge(hdc, w-160, 11, w-pad, 35, tr("qf_zero", "0 PENDIENTES"), rgbColor{0x11, 0x35, 0x21}, rgbColor{0x22, 0xC5, 0x5E}, rgbColor{0x86, 0xEF, 0xAC})
		drawCard(hdc, pad, y, w-pad, y+92, rgbColor{0x22, 0xC5, 0x5E}, true)
		drawTextAt(hdc, g.fontTitle, tr("qf_ok", "Calibración conforme"), pad+18, y+18, w-pad-18, y+46, 0x86, 0xEF, 0xAC, gDTLeft|gDTVCenter|gDTSingleLine)
		drawTextAt(hdc, g.fontUI, tr("qf_ok_sub", "Ninguna corrección QuickFix pendiente sobre las características analizadas."), pad+18, y+48, w-pad-18, y+74, 0xCB, 0xD5, 0xE1, gDTLeft|gDTVCenter|gDTSingleLine)
		return
	}
	th := currentTheme()
	altRow := blendRGB(th.Bg, th.Panel, 0.55)
	wnHi := lightenRGB(th.Warning(), 0.35)
	g.drawBadge(hdc, w-170, 11, w-pad, 35, fmt.Sprintf("%d %s", len(g.dash.qfProps), tr("qf_props_badge", "PROPUESTAS")), th.Panel, th.Warning(), wnHi)
	drawCard(hdc, pad, y, w-pad, h-pad, th.Warning(), true)
	ry := y + 16
	for i, pr := range g.dash.qfProps {
		if ry+24 > h-pad-6 {
			break
		}
		if i%2 == 1 {
			fillSolidRect(hdc, pad+2, ry, w-pad-2, ry+24, altRow.r, altRow.g, altRow.b)
		}
		drawTextAt(hdc, g.fontUI, pr, pad+16, ry, w-pad-16, ry+24, th.Text.r, th.Text.g, th.Text.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000)
		ry += 24
	}
}
