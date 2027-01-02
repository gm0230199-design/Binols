//go:build windows

// Live HiDPI & User-Configurable Text/UI Scale engine for Binols:
//   - Auto mode detects real Per-Monitor V2 DPI via GetDpiForWindow / WM_DPICHANGED
//     so 13.3" 2.5K/4K laptops (e.g. Dell XPS) render razor-sharp and readable out of the box.
//   - Manual override (90%..200%) persisted in ui_config.json and applied live without restart.
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package main

import (
	"fmt"
	"math"
	"syscall"
)

var (
	fnGetDpiForWindow = u32.NewProc("GetDpiForWindow")
	fnGetDpiForSystem = u32.NewProc("GetDpiForSystem")
	fnGetDeviceCaps   = g32.NewProc("GetDeviceCaps")
)

const (
	gWMDpiChanged = 0x02E0
	gLogPixelsX   = 88

	idMenuTextScaleUp   = 1690
	idMenuTextScaleDown = 1691
	idMenuTextScaleAuto = 1692
	idMenuTextScale100  = 1693
	idMenuTextScale125  = 1694
	idMenuTextScale150  = 1695
	idMenuTextScale175  = 1696
	idMenuTextScale200  = 1697
	idMenuTextScale75   = 1748
	idMenuTextScale85   = 1749
)

var (
	activeMonitorDPI = 96

	settingsTextScaleVals = [8]int{0, 75, 85, 100, 115, 125, 150, 200}
	settingsTextScaleLbls = [8]string{"Auto", "75%", "85%", "100%", "115%", "125%", "150%", "200%"}
)

// normalizeTextScalePct normaliza el porcentaje de escala de texto/UI:
// 0 = Auto (DPI del monitor), o valor manual en [70..225].
func normalizeTextScalePct(pct int) int {
	if pct <= 0 {
		return 0
	}
	if pct < 70 {
		return 70
	}
	if pct > 225 {
		return 225
	}
	return pct
}

// normalizeMapCellScalePct normaliza el tamaño de celda en Tabla 2D (70..140%, 100 por defecto).
func normalizeMapCellScalePct(pct int) int {
	if pct <= 0 {
		return 100
	}
	if pct < 70 {
		return 70
	}
	if pct > 140 {
		return 140
	}
	return pct
}

func effectiveMapCellScale() float64 {
	return float64(normalizeMapCellScalePct(activeUIConfig.MapCellScalePct)) / 100.0
}

// detectWindowDPI consulta el DPI real del monitor de hwnd (o del sistema si hwnd == 0).
func detectWindowDPI(hwnd syscall.Handle) int {
	dpi := 0
	if hwnd != 0 && fnGetDpiForWindow.Find() == nil {
		r, _, _ := fnGetDpiForWindow.Call(uintptr(hwnd))
		dpi = int(r)
	}
	if dpi <= 0 && fnGetDpiForSystem.Find() == nil {
		r, _, _ := fnGetDpiForSystem.Call()
		dpi = int(r)
	}
	if dpi <= 0 {
		hdc, _, _ := fnGetDC.Call(0)
		if hdc != 0 {
			r, _, _ := fnGetDeviceCaps.Call(hdc, gLogPixelsX)
			dpi = int(r)
			fnReleaseDC.Call(0, hdc)
		}
	}
	if dpi < 96 {
		dpi = 96
	}
	if dpi > 288 {
		dpi = 288
	}
	return dpi
}

func actualizarMonitorDPI(hwnd syscall.Handle) int {
	activeMonitorDPI = detectWindowDPI(hwnd)
	return activeMonitorDPI
}

// autoScalePctFromDPI convierte DPI físico Windows (96=100%, 120=125%, 144=150%, 192=200%)
// a porcentaje de escala UI limpio y seguro.
func autoScalePctFromDPI(dpi int) int {
	if dpi <= 96 {
		return 100
	}
	pct := int(math.Round(float64(dpi) * 100.0 / 96.0))
	if pct < 100 {
		pct = 100
	}
	if pct > 225 {
		pct = 225
	}
	return pct
}

// effectiveUIScalePct devuelve el porcentaje efectivo activo (Auto DPI o manual).
func effectiveUIScalePct() int {
	if activeUIConfig.TextScalePct > 0 {
		return normalizeTextScalePct(activeUIConfig.TextScalePct)
	}
	return autoScalePctFromDPI(activeMonitorDPI)
}

func uiScaleFactor() float64 {
	return float64(effectiveUIScalePct()) / 100.0
}

func uiPx(px int) int {
	if px == 0 {
		return 0
	}
	v := int(math.Round(float64(px) * uiScaleFactor()))
	if px > 0 && v < 1 {
		return 1
	}
	if px < 0 && v > -1 {
		return -1
	}
	return v
}

func uiPx32(px int32) int32 {
	return int32(uiPx(int(px)))
}

// uiClampClientToScreen asegura que un diámetro de diálogo escalado por Text Zoom/HiDPI
// quepa siempre dentro del monitor principal (con margen cómodo), evitando ventanas más grandes que la pantalla.
func uiClampClientToScreen(cw, ch int32) (int32, int32) {
	scrW, _, _ := fnGetSystemMetrics.Call(0)
	scrH, _, _ := fnGetSystemMetrics.Call(1)
	sw, sh := int32(scrW), int32(scrH)
	if sw < 640 {
		sw = 1280
	}
	if sh < 480 {
		sh = 720
	}
	maxW := sw - 64
	maxH := sh - 110
	if cw > maxW {
		cw = maxW
	}
	if ch > maxH {
		ch = maxH
	}
	return cw, ch
}

func uiFontPx(px uint32) uint32 {
	v := int(math.Round(float64(px) * uiScaleFactor()))
	if v < 7 {
		v = 7
	}
	if v > 44 {
		v = 44
	}
	return uint32(v)
}

func uiMenuBarH() int        { return uiPx(menuBarH) }
func uiWsTabBarH() int       { return uiPx(wsTabBarH) }
func uiDarkPopItemH() int32  { return uiPx32(darkPopItemH) }
func uiDarkPopPadX() int32   { return uiPx32(darkPopPadX) }
func uiDarkPopPadY() int32   { return uiPx32(darkPopPadY) }
func uiDarkPopCheckW() int32 { return uiPx32(darkPopCheckW) }
func uiHexTopY() int32       { return uiPx32(hexLayoutTopY) }
func uiHexRowH() int32       { return uiPx32(hexLayoutRowH) }
func uiHexStartX() int32     { return uiPx32(hexLayoutStartX) }
func uiWorkspaceBodyY() int  { return uiMenuBarH() + uiPx(74) + uiWsTabBarH() + 2 }

func formatTextScaleBadge() string {
	eff := effectiveUIScalePct()
	if activeUIConfig.TextScalePct <= 0 {
		return fmt.Sprintf("Auto (%d%%)", eff)
	}
	return fmt.Sprintf("%d%%", eff)
}

// reconstruirFuentesYLayout regenera todas las fuentes GDI activas de la ventana principal,
// las aplica a cada control hijo y ejecuta un reflow inmediato sin reiniciar la aplicación.
func (g *guiAppState) reconstruirFuentesYLayout() {
	if g == nil {
		return
	}
	oldUI := g.fontUI
	oldMono := g.fontMono
	oldCellCmp := g.fontCellCompact
	oldListUI := g.fontListUI
	oldListMono := g.fontListMono

	g.fontUI = crearFuenteUI(14, 500)
	g.fontMono = crearFuenteMono(13, 400)
	g.fontCellCompact = crearFuenteUI(11, 500)
	g.liberarFuentesDashboard()
	g.crearFuentesDashboard()

	if g.listZoomDelta != 0 {
		uiH := 14 + g.listZoomDelta
		monoH := 13 + g.listZoomDelta
		if uiH < 11 {
			uiH = 11
		}
		if monoH < 10 {
			monoH = 10
		}
		g.fontListUI = crearFuenteUI(uint32(uiH), 400)
		g.fontListMono = crearFuenteMono(uint32(monoH), 400)
	} else {
		g.fontListUI = 0
		g.fontListMono = 0
	}

	setFont := func(h, f syscall.Handle) {
		if h != 0 && f != 0 {
			fnSendMessageW.Call(uintptr(h), gWMSetFont, uintptr(f), 0)
		}
	}

	uiCtrls := []syscall.Handle{
		g.btnThemeCfg,
		g.btn8Bit, g.btn16Bit, g.btn32Bit, g.btnFloat, g.btnLoHi, g.btnHiLo,
		g.btnHex, g.btnDec, g.btnSigned, g.btnPhys, g.btnDiffPct, g.btnDiffDelta, g.btnViewOrigTop, g.btnBin2D, g.btnPrev3D,
		g.btnAbrirA2L, g.btnAbrirBin, g.btnGuardar, g.btnToggle2D3D, g.btnMapa2D, g.btnGrafica2D, g.btnSup3D, g.btnHexdump,
		g.btnVerificar, g.btnChecksums, g.btnQuickFix, g.btnDTC, g.btnModules, g.btnCSV, g.btnAI, g.btnNeural,
		g.btnListZoomOut, g.btnListZoomIn, g.btnSesion,
		g.btnFltTodos, g.btnFltMapas, g.btnFltCurvas, g.btnFltVals, g.btnFltModif, g.btnFltMarc,
		g.edtFiltro, g.btnFiltroOff,
		g.btnCtxVer, g.btnCtxNewVer, g.btnCtxCmp, g.btnCtxViewOrig, g.lblCtxGoto, g.btnCtxGoto,
		g.lblValor, g.btnAplicar, g.btnMasPct, g.btnMenosPct, g.btnRestaurar,
		g.edtCellInline, g.statusBar,
		g.diffBtnApply, g.diffBtnClose,
		g.diffBtnP1, g.diffBtnM1, g.diffBtnOrig, g.diffBtnP100, g.diffBtnM100,
	}
	for _, b := range g.menuBtns {
		uiCtrls = append(uiCtrls, b)
	}
	for _, tb := range g.tabBtns {
		uiCtrls = append(uiCtrls, tb)
	}
	for _, h := range uiCtrls {
		setFont(h, g.fontUI)
	}

	setFont(g.lblPanelHdr, g.fontBold)

	for _, h := range []syscall.Handle{
		g.lvCaracts, g.edtValor, g.lblSelInfo, g.edtDetalle, g.edtCtxGoto,
		g.diffEdtFrom, g.diffEdtMax,
	} {
		setFont(h, g.fontMono)
	}

	for _, old := range []syscall.Handle{oldUI, oldMono, oldCellCmp, oldListUI, oldListMono} {
		if old != 0 {
			fnDeleteObject.Call(uintptr(old))
		}
	}

	if g.hwnd != 0 {
		g.layout()
		fnRedrawWindow.Call(uintptr(g.hwnd), 0, 0, 0x0185)
	}
	// Propagar fuentes y relayout a diálogos secundarios abiertos si el usuario cambia el Text Zoom en vivo (T12)
	if activeProjPropsDlg != nil && activeProjPropsDlg.hwnd != 0 {
		activeProjPropsDlg.relayout()
	}
	if activeMapPropsDlg != nil && activeMapPropsDlg.hwnd != 0 {
		activeMapPropsDlg.relayout()
	}
	if activeValueSearchDlg != nil && activeValueSearchDlg.hwnd != 0 {
		activeValueSearchDlg.relayout()
	}
	if activeBookmarksDlg != nil && activeBookmarksDlg.hwnd != 0 {
		activeBookmarksDlg.relayout()
	}
	for _, fv := range activeFloatViews {
		if fv != nil && fv.hwnd != 0 {
			fv.relayout()
		}
	}
}

// aplicarEscalaTextoEnVivo actualiza TextScalePct, persiste ui_config.json y re-escala la GUI al instante.
func (g *guiAppState) aplicarEscalaTextoEnVivo(pct int) {
	activeUIConfig.TextScalePct = normalizeTextScalePct(pct)
	saveUIConfig()
	if g != nil {
		g.reconstruirFuentesYLayout()
		g.actualizarTituloYEstado(fmt.Sprintf(tr("st_text_scale", "Tamaño de texto / Escala UI: %s"), formatTextScaleBadge()))
	}
}

// ajustarEscalaTextoPaso avanza o retrocede un escalón en la tabla de presets de escala UI.
func (g *guiAppState) ajustarEscalaTextoPaso(delta int) {
	cur := effectiveUIScalePct()
	steps := []int{75, 85, 100, 115, 125, 140, 150, 175, 200}
	best := 0
	bestDist := 9999
	for i, s := range steps {
		d := s - cur
		if d < 0 {
			d = -d
		}
		if d < bestDist {
			bestDist = d
			best = i
		}
	}
	nxt := best + delta
	if nxt < 0 {
		nxt = 0
	}
	if nxt >= len(steps) {
		nxt = len(steps) - 1
	}
	g.aplicarEscalaTextoEnVivo(steps[nxt])
}

// handleDpiChanged responde a WM_DPICHANGED cuando el usuario mueve Binols entre monitores
// con distinto DPI (por ejemplo monitor externo 100% <-> portátil 13.3" 200%).
func (g *guiAppState) handleDpiChanged(wParam, lParam uintptr) {
	newDPI := int(wParam & 0xFFFF)
	if newDPI < 96 {
		newDPI = detectWindowDPI(g.hwnd)
	}
	activeMonitorDPI = newDPI
	if activeUIConfig.TextScalePct <= 0 {
		g.reconstruirFuentesYLayout()
	}
	if lParam != 0 && g.hwnd != 0 {
		sug := (*gRect)(ptrFromLParam(lParam))
		if sug.Right > sug.Left && sug.Bottom > sug.Top {
			fnMoveWindow.Call(
				uintptr(g.hwnd),
				uintptr(sug.Left), uintptr(sug.Top),
				uintptr(sug.Right-sug.Left), uintptr(sug.Bottom-sug.Top),
				1,
			)
		}
	}
}
