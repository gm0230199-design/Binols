//go:build windows

// Multi-Project Workspace Tabs in a Single Window for Binols 7.2.2:
//   - Encapsulates full per-document session state (ROM, A2L/ECU, .bproj versions,
//     undo/redo, bookmarks, active map/view/filter, diffs, datalog) in docSession.
//   - Compact dark owner-draw tab strip (BinolsWsTabsClass) with dirty indicator (*),
//     close button (x), middle-click close, '+' new tab button, and horizontal scroll.
//   - Instant <1 ms switching and live Cross-Tab Compare inside the inline Cmp dropdown.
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

const (
	wsTabBarH    = 28
	wsMaxTabs    = 12
	idCtrlWsTabs = 2025

	idMenuNewTab   = 1671
	idMenuCloseTab = 1672
	idMenuNextTab  = 1673

	idCmpTabBase = 1920 // 1920..1935: cross-tab compare reference (up to 16 tabs, no collision with idMenuRecentBase 1950)
	idCmpTabMax  = 1935
)

type docSession struct {
	id         int
	customName string

	a2lPath      string
	a2l          *binols.A2l
	ecu          *binols.Ecu
	binPath      string
	img          *binols.MemoryImage
	imgOrig      []byte
	imgFmt       binols.Formato
	perfilECU    binols.PerfilECU
	proyecto     *binols.ProyectoBinols
	projPath     string
	dirty        bool
	cmpRefLabel  string
	filtroText   string
	vistaFiltro  int
	tabActiva    int

	viewBits      int
	viewBigEnd    bool
	viewDec       bool
	viewSigned    bool
	viewFloat     bool
	viewPhys      bool
	viewDiffMode  int
	diffOffset    int64
	viewBin2D     bool
	viewTranspose bool
	showPreview3D bool
	bin2DOff      uint64
	bin2DSamples  int
	bin2DZoomY    int
	displayOffset uint64
	pointerTable  binols.PointerTableInfo

	filtradas     []int
	recentMapIdxs []int
	listSelIdx    int
	listScroll    int
	selCharIdx    int
	selRow        int
	selCol        int
	selRowStart   int
	selColStart   int
	gridRowOff    int
	gridColOff    int

	hexScrollOff       uint64
	hexCols            int
	hexPhaseOff        int
	hexSelValid        bool
	hexSelStart        uint64
	hexSelEnd          uint64
	hexRelOrigin       uint64
	hexRelOriginActive bool
	hexJumpStack       []uint64

	undoStack         []editOp
	redoStack         []editOp
	bookmarks         []binols.ProyectoBookmark
	diffEntries       []diffPanelEntry
	diffPanelFromAddr uint64

	dash           dashData
	csText         string
	csStatus       string
	damosTranslated map[string]string
	datalogPrimary  *binols.Datalog
	datalogCompare  *binols.Datalog
	datalogCursorRow int
	datalogTraceOn  bool
}

type wsTabHit struct {
	idx    int
	rect   gRect
	closeR gRect
}

func (s *docSession) displayTitle() string {
	if s == nil {
		return tr("ws_tab_empty", "Proyecto 1")
	}
	base := ""
	switch {
	case s.projPath != "":
		base = filepath.Base(s.projPath)
	case s.binPath != "":
		base = filepath.Base(s.binPath)
	case s.a2lPath != "":
		base = filepath.Base(s.a2lPath)
	case s.customName != "":
		base = s.customName
	default:
		base = fmt.Sprintf(tr("ws_tab_num", "Proyecto %d"), s.id)
	}
	runes := []rune(base)
	if len(runes) > 22 {
		base = string(runes[:19]) + "…"
	}
	if s.dirty {
		base += " *"
	}
	return base
}

func (g *guiAppState) initWorkspaceTabs() {
	if len(g.wsTabs) > 0 {
		return
	}
	g.wsNextID = 1
	g.wsHoverTab = -1
	g.wsHoverClose = -1
	s := &docSession{
		id:         g.wsNextID,
		viewBits:   8,
		viewPhys:   true,
		tabActiva:  4,
		selCharIdx: -1,
		listSelIdx: -1,
	}
	g.wsNextID++
	g.wsTabs = []*docSession{s}
	g.wsActiveTab = 0
}

func (g *guiAppState) crearBarraPestanasProyecto() {
	g.initWorkspaceTabs()
	g.wsTabBar = g.mkCtrl(0, "BinolsWsTabsClass", "", gWSChild|gWSVisible, idCtrlWsTabs, g.fontUI)
}

// snapshotActiveSession guarda el estado documental vivo de guiAppState en la pestaña activa.
func (g *guiAppState) snapshotActiveSession() {
	g.initWorkspaceTabs()
	if g.wsActiveTab < 0 || g.wsActiveTab >= len(g.wsTabs) {
		g.wsActiveTab = 0
	}
	s := g.wsTabs[g.wsActiveTab]
	s.a2lPath = g.a2lPath
	s.a2l = g.a2l
	s.ecu = g.ecu
	s.binPath = g.binPath
	s.img = g.img
	s.imgOrig = g.imgOrig
	s.imgFmt = g.imgFmt
	s.perfilECU = g.perfilECU
	s.proyecto = g.proyecto
	s.projPath = g.projPath
	s.dirty = g.dirty
	s.cmpRefLabel = g.cmpRefLabel
	if g.edtFiltro != 0 {
		s.filtroText = getCtrlText(g.edtFiltro)
	}
	s.vistaFiltro = g.vistaFiltro
	s.tabActiva = g.tabActiva

	s.viewBits = g.viewBits
	s.viewBigEnd = g.viewBigEnd
	s.viewDec = g.viewDec
	s.viewSigned = g.viewSigned
	s.viewFloat = g.viewFloat
	s.viewPhys = g.viewPhys
	s.viewDiffMode = g.viewDiffMode
	s.diffOffset = g.diffOffset
	s.viewBin2D = g.viewBin2D
	s.viewTranspose = g.viewTranspose
	s.showPreview3D = g.showPreview3D
	s.bin2DOff = g.bin2DOff
	s.bin2DSamples = g.bin2DSamples
	s.bin2DZoomY = g.bin2DZoomY
	s.displayOffset = g.displayOffset
	s.pointerTable = g.pointerTable

	s.filtradas = g.filtradas
	s.recentMapIdxs = g.recentMapIdxs
	s.listSelIdx = g.listSelIdx
	s.listScroll = g.listScroll
	s.selCharIdx = g.selCharIdx
	s.selRow = g.selRow
	s.selCol = g.selCol
	s.selRowStart = g.selRowStart
	s.selColStart = g.selColStart
	s.gridRowOff = g.gridRowOff
	s.gridColOff = g.gridColOff

	s.hexScrollOff = g.hexScrollOff
	s.hexCols = g.hexCols
	s.hexPhaseOff = g.hexPhaseOff
	s.hexSelValid = g.hexSelValid
	s.hexSelStart = g.hexSelStart
	s.hexSelEnd = g.hexSelEnd
	s.hexRelOrigin = g.hexRelOrigin
	s.hexRelOriginActive = g.hexRelOriginActive
	s.hexJumpStack = g.hexJumpStack

	s.undoStack = g.undoStack
	s.redoStack = g.redoStack
	s.bookmarks = g.bookmarks
	s.diffEntries = g.diffEntries
	s.diffPanelFromAddr = g.diffPanelFromAddr

	s.dash = g.dash
	s.csText = g.csText
	s.csStatus = g.csStatus
	s.damosTranslated = g.damosTranslated
	s.datalogPrimary = g.datalogPrimary
	s.datalogCompare = g.datalogCompare
	s.datalogCursorRow = g.datalogCursorRow
	s.datalogTraceOn = g.datalogTraceOn
}

// restoreSessionIntoApp aplica un docSession a guiAppState y sincroniza todos los controles UI.
func (g *guiAppState) restoreSessionIntoApp(s *docSession) {
	if s == nil {
		return
	}
	g.cancelarEdicionCeldaInline()
	g.a2lPath = s.a2lPath
	g.a2l = s.a2l
	g.ecu = s.ecu
	g.binPath = s.binPath
	g.img = s.img
	g.imgOrig = s.imgOrig
	g.imgFmt = s.imgFmt
	g.perfilECU = s.perfilECU
	g.proyecto = s.proyecto
	g.projPath = s.projPath
	g.dirty = s.dirty
	g.cmpRefLabel = s.cmpRefLabel
	g.vistaFiltro = s.vistaFiltro
	g.tabActiva = s.tabActiva

	g.viewBits = s.viewBits
	if g.viewBits == 0 {
		g.viewBits = 8
	}
	g.viewBigEnd = s.viewBigEnd
	g.viewDec = s.viewDec
	g.viewSigned = s.viewSigned
	g.viewFloat = s.viewFloat
	g.viewPhys = s.viewPhys
	g.viewDiffMode = s.viewDiffMode
	g.diffOffset = s.diffOffset
	g.viewBin2D = s.viewBin2D
	g.viewTranspose = s.viewTranspose
	g.showPreview3D = s.showPreview3D
	g.bin2DOff = s.bin2DOff
	g.bin2DSamples = s.bin2DSamples
	g.bin2DZoomY = s.bin2DZoomY
	g.displayOffset = s.displayOffset
	g.pointerTable = s.pointerTable

	g.filtradas = s.filtradas
	g.recentMapIdxs = s.recentMapIdxs
	g.listSelIdx = s.listSelIdx
	g.listScroll = s.listScroll
	g.selCharIdx = s.selCharIdx
	g.selRow = s.selRow
	g.selCol = s.selCol
	g.selRowStart = s.selRowStart
	g.selColStart = s.selColStart
	g.gridRowOff = s.gridRowOff
	g.gridColOff = s.gridColOff

	g.hexScrollOff = s.hexScrollOff
	g.hexCols = s.hexCols
	g.hexPhaseOff = s.hexPhaseOff
	g.hexSelValid = s.hexSelValid
	g.hexSelStart = s.hexSelStart
	g.hexSelEnd = s.hexSelEnd
	g.hexRelOrigin = s.hexRelOrigin
	g.hexRelOriginActive = s.hexRelOriginActive
	g.hexJumpStack = s.hexJumpStack

	g.undoStack = s.undoStack
	g.redoStack = s.redoStack
	g.bookmarks = s.bookmarks
	g.diffEntries = s.diffEntries
	g.diffPanelFromAddr = s.diffPanelFromAddr

	g.dash = s.dash
	g.csText = s.csText
	g.csStatus = s.csStatus
	g.damosTranslated = s.damosTranslated
	g.datalogPrimary = s.datalogPrimary
	g.datalogCompare = s.datalogCompare
	g.datalogCursorRow = s.datalogCursorRow
	g.datalogTraceOn = s.datalogTraceOn

	g.lastAITx = nil
	g.selMask = nil
	g.hexNibbleHas = false

	if g.edtFiltro != 0 {
		setCtrlText(g.edtFiltro, s.filtroText)
	}
	if g.btnSesion != 0 {
		sesName := "Default"
		if g.a2lPath != "" {
			sesName = filepath.Base(g.a2lPath)
		} else if g.binPath != "" {
			sesName = filepath.Base(g.binPath)
		}
		if r := []rune(sesName); len(r) > 22 {
			sesName = string(r[:19]) + "…"
		}
		setCtrlText(g.btnSesion, tr("session", "Sesión")+": "+sesName)
	}
	g.sincronizarBarraContextoInline()
	g.refrescarLista()
	if g.selCharIdx >= 0 && g.ecu != nil && g.selCharIdx < len(g.ecu.Caracteristicas) {
		for li, ci := range g.filtradas {
			if ci == g.selCharIdx {
				g.listSelIdx = li
				break
			}
		}
	}
	if g.tabActiva == 4 {
		g.mostrarResumenProyecto()
	} else if g.tabActiva <= 3 {
		g.sincronizarValorCeldaSeleccionada()
	} else {
		g.actualizarIndicadorSeleccion()
	}
	if g.diffPanelVisible {
		g.recalcularListaDiferencias()
	}
	for i := 0; i < 8; i++ {
		if g.tabBtns[i] != 0 {
			fnInvalidateRect.Call(uintptr(g.tabBtns[i]), 0, 1)
		}
	}
	for _, h := range []syscall.Handle{g.btnFltTodos, g.btnFltMapas, g.btnFltCurvas, g.btnFltVals, g.btnFltModif, g.btnFltMarc, g.lvCaracts, g.canvas, g.wsTabBar, g.statusBar} {
		if h != 0 {
			fnInvalidateRect.Call(uintptr(h), 0, 1)
		}
	}
	g.actualizarTituloYEstado(fmt.Sprintf(tr("ws_tab_switched", "Pestaña activa: %s"), s.displayTitle()))
}

// nuevaPestanaProyecto crea una nueva pestaña limpia y cambia a ella.
func (g *guiAppState) nuevaPestanaProyecto() int {
	g.initWorkspaceTabs()
	if len(g.wsTabs) >= wsMaxTabs {
		g.actualizarTituloYEstado(fmt.Sprintf(tr("ws_tab_limit", "Máximo de %d pestañas abiertas simultáneamente."), wsMaxTabs))
		return g.wsActiveTab
	}
	g.snapshotActiveSession()
	s := &docSession{
		id:         g.wsNextID,
		viewBits:   8,
		viewPhys:   true,
		tabActiva:  4,
		selCharIdx: -1,
		listSelIdx: -1,
	}
	g.wsNextID++
	g.wsTabs = append(g.wsTabs, s)
	g.wsActiveTab = len(g.wsTabs) - 1
	g.restoreSessionIntoApp(s)
	return g.wsActiveTab
}

// cambiarPestanaProyecto conmuta de forma instantánea a la pestaña idx.
func (g *guiAppState) cambiarPestanaProyecto(idx int) {
	g.initWorkspaceTabs()
	if idx < 0 || idx >= len(g.wsTabs) || idx == g.wsActiveTab {
		return
	}
	g.snapshotActiveSession()
	g.wsActiveTab = idx
	g.restoreSessionIntoApp(g.wsTabs[idx])
}

// siguientePestanaProyecto cicla a la siguiente pestaña abierta (Ctrl+Tab).
func (g *guiAppState) siguientePestanaProyecto() {
	g.initWorkspaceTabs()
	if len(g.wsTabs) <= 1 {
		return
	}
	next := (g.wsActiveTab + 1) % len(g.wsTabs)
	g.cambiarPestanaProyecto(next)
}

// cerrarPestanaProyecto cierra la pestaña idx (si es la única, la reinicia vacía).
func (g *guiAppState) cerrarPestanaProyecto(idx int) {
	g.initWorkspaceTabs()
	if idx < 0 || idx >= len(g.wsTabs) {
		return
	}
	g.snapshotActiveSession()
	target := g.wsTabs[idx]
	if target.dirty && g.autoCloseMs == 0 && g.hwnd != 0 {
		res := mostrarDialogoOscuro(
			g.hwnd,
			tr("unsaved_title", "Binols 7.3.2 — Cambios sin guardar"),
			tr("unsaved_heading", "Hay cambios sin guardar"),
			fmt.Sprintf(tr("ws_close_dirty", "La pestaña '%s' tiene cambios sin guardar.\n¿Cerrar igualmente sin guardar?"), strings.TrimSuffix(target.displayTitle(), " *")),
			true,
			false,
		)
		if res != dlgResYes {
			return
		}
	}
	if len(g.wsTabs) == 1 {
		// Reiniciar única pestaña en blanco
		fresh := &docSession{
			id:         g.wsNextID,
			viewBits:   8,
			viewPhys:   true,
			tabActiva:  4,
			selCharIdx: -1,
			listSelIdx: -1,
		}
		g.wsNextID++
		g.wsTabs[0] = fresh
		g.wsActiveTab = 0
		g.restoreSessionIntoApp(fresh)
		return
	}
	g.wsTabs = append(g.wsTabs[:idx], g.wsTabs[idx+1:]...)
	if g.wsActiveTab >= len(g.wsTabs) {
		g.wsActiveTab = len(g.wsTabs) - 1
	} else if idx < g.wsActiveTab {
		g.wsActiveTab--
	}
	g.restoreSessionIntoApp(g.wsTabs[g.wsActiveTab])
}

// hayOtrasPestanasSucias devuelve true y el nombre de la primera pestaña no activa con cambios sin guardar.
func (g *guiAppState) hayOtrasPestanasSucias() (bool, string) {
	g.initWorkspaceTabs()
	for i, s := range g.wsTabs {
		if i == g.wsActiveTab {
			continue
		}
		if s.dirty {
			return true, strings.TrimSuffix(s.displayTitle(), " *")
		}
	}
	return false, ""
}

// sincronizarPestanaActivaBarra actualiza la etiqueta y repinta la barra de pestañas sin cambiar de pestaña.
func (g *guiAppState) sincronizarPestanaActivaBarra() {
	if g == nil {
		return
	}
	g.initWorkspaceTabs()
	if g.wsActiveTab >= 0 && g.wsActiveTab < len(g.wsTabs) {
		s := g.wsTabs[g.wsActiveTab]
		s.a2lPath = g.a2lPath
		s.binPath = g.binPath
		s.projPath = g.projPath
		s.dirty = g.dirty
		s.img = g.img
		s.ecu = g.ecu
	}
	if g.wsTabBar != 0 {
		fnInvalidateRect.Call(uintptr(g.wsTabBar), 0, 0)
	}
}

// obtenerPestanasComparables devuelve (índicePestaña, etiqueta, bytes) de otras pestañas abiertas con binario cargado.
func (g *guiAppState) obtenerPestanasComparables() []struct {
	tabIdx int
	label  string
	bytes  []byte
} {
	g.initWorkspaceTabs()
	g.snapshotActiveSession()
	var out []struct {
		tabIdx int
		label  string
		bytes  []byte
	}
	for i, s := range g.wsTabs {
		if i == g.wsActiveTab || s.img == nil || s.img.TotalBytes() <= 0 {
			continue
		}
		raw := s.img.ABin()
		if len(raw) == 0 {
			continue
		}
		out = append(out, struct {
			tabIdx int
			label  string
			bytes  []byte
		}{
			tabIdx: i,
			label:  fmt.Sprintf("Tab %d: %s", i+1, strings.TrimSuffix(s.displayTitle(), " *")),
			bytes:  raw,
		})
	}
	return out
}

func (g *guiAppState) aplicarReferenciaComparacionPestana(tabIdx int) {
	if g.img == nil {
		return
	}
	g.initWorkspaceTabs()
	if tabIdx < 0 || tabIdx >= len(g.wsTabs) || tabIdx == g.wsActiveTab {
		return
	}
	s := g.wsTabs[tabIdx]
	if s == nil || s.img == nil {
		return
	}
	raw := s.img.ABin()
	if len(raw) == 0 {
		return
	}
	g.imgOrig = append([]byte(nil), raw...)
	g.cmpRefLabel = fmt.Sprintf("Tab %d: %s", tabIdx+1, strings.TrimSuffix(s.displayTitle(), " *"))
	g.sincronizarBarraContextoInline()
	g.refrescarLista()
	if g.canvas != 0 {
		fnInvalidateRect.Call(uintptr(g.canvas), 0, 0)
	}
	g.recalcularListaDiferencias()
	g.actualizarTituloYEstado(fmt.Sprintf(tr("ctx_cmp_switched", "Referencia de comparación: %s"), g.cmpRefLabel))
}

func (g *guiAppState) pintarBarraPestanasProyecto(hdc syscall.Handle, w, h int32) {
	g.initWorkspaceTabs()
	if g.wsActiveTab >= 0 && g.wsActiveTab < len(g.wsTabs) {
		cur := g.wsTabs[g.wsActiveTab]
		cur.a2lPath = g.a2lPath
		cur.binPath = g.binPath
		cur.projPath = g.projPath
		cur.dirty = g.dirty
	}
	th := currentTheme()
	fillSolidRect(hdc, 0, 0, w, h, th.Panel.r, th.Panel.g, th.Panel.b)
	drawLine(hdc, 0, h-1, w, h-1, 1, th.Border.r, th.Border.g, th.Border.b)

	g.wsTabHits = g.wsTabHits[:0]
	addBtnW := int32(28)
	maxTabArea := w - addBtnW - 10
	if maxTabArea < 80 {
		maxTabArea = 80
	}

	x := int32(4) - g.wsScrollX
	for i, s := range g.wsTabs {
		title := s.displayTitle()
		tw := medirAnchoTextoPx(hdc, g.fontUI, title) + 38
		if tw < 96 {
			tw = 96
		}
		if tw > 220 {
			tw = 220
		}
		x1 := x
		x2 := x + tw
		x = x2 + 3
		if x2 < 4 || x1 > maxTabArea {
			continue
		}
		if x2 > maxTabArea {
			x2 = maxTabArea
		}
		active := i == g.wsActiveTab
		hover := i == g.wsHoverTab

		tabR := gRect{Left: x1, Top: 2, Right: x2, Bottom: h - 1}
		closeR := gRect{Left: x2 - 20, Top: 5, Right: x2 - 4, Bottom: h - 5}
		g.wsTabHits = append(g.wsTabHits, wsTabHit{idx: i, rect: tabR, closeR: closeR})

		if active {
			topC := lightenRGB(th.Surface, 0.06)
			botC := th.Bg
			if th.Style == "matte" {
				topC = th.Surface
				botC = th.Surface
			}
			fillGradRectV(hdc, tabR.Left, tabR.Top, tabR.Right, tabR.Bottom, topC, botC)
			frameSolidRect(hdc, tabR.Left, tabR.Top, tabR.Right, tabR.Bottom, th.Border.r, th.Border.g, th.Border.b)
			fillSolidRect(hdc, tabR.Left+1, tabR.Top, tabR.Right-1, tabR.Top+2, th.Accent.r, th.Accent.g, th.Accent.b)
		} else {
			bgC := th.Panel
			if hover {
				bgC = blendRGB(th.Panel, th.Surface, 0.7)
			}
			fillSolidRect(hdc, tabR.Left, tabR.Top+1, tabR.Right, tabR.Bottom, bgC.r, bgC.g, bgC.b)
			drawLine(hdc, tabR.Right-1, tabR.Top+5, tabR.Right-1, tabR.Bottom-5, 1, th.Border.r, th.Border.g, th.Border.b)
		}

		// Punto de color de estado (cargado vs vacío)
		dotC := th.Muted
		if s.img != nil || s.ecu != nil {
			dotC = th.Accent
		}
		if s.dirty {
			dotC = rgbColor{0xF5, 0x9E, 0x0B}
		}
		fillSolidRect(hdc, tabR.Left+7, (h-6)/2, tabR.Left+12, (h-6)/2+5, dotC.r, dotC.g, dotC.b)

		txtC := th.Muted
		if active || hover {
			txtC = th.Text
		}
		drawTextAt(hdc, g.fontUI, title, tabR.Left+16, tabR.Top+1, closeR.Left-2, tabR.Bottom-1, txtC.r, txtC.g, txtC.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000)

		// Botón '×' de cierre de pestaña
		if closeR.Right > closeR.Left+6 {
			if i == g.wsHoverClose {
				fillSolidRect(hdc, closeR.Left, closeR.Top, closeR.Right, closeR.Bottom, 0xB9, 0x1C, 0x1C)
				drawTextAt(hdc, g.fontUI, "×", closeR.Left, closeR.Top-1, closeR.Right, closeR.Bottom, 0xFF, 0xFF, 0xFF, gDTCenter|gDTVCenter|gDTSingleLine)
			} else {
				drawTextAt(hdc, g.fontUI, "×", closeR.Left, closeR.Top-1, closeR.Right, closeR.Bottom, th.Muted.r, th.Muted.g, th.Muted.b, gDTCenter|gDTVCenter|gDTSingleLine)
			}
		}
	}

	// Botón '+' Nueva pestaña justo al final de las pestañas (o pegado al borde derecho)
	addX := x + 2
	if addX > w-addBtnW-4 {
		addX = w - addBtnW - 4
	}
	if addX < 6 {
		addX = 6
	}
	g.wsAddRect = gRect{Left: addX, Top: 3, Right: addX + addBtnW, Bottom: h - 3}
	addBg := th.Surface
	if g.wsHoverAdd {
		addBg = blendRGB(th.Surface, th.Accent, 0.25)
	}
	fillSolidRect(hdc, g.wsAddRect.Left, g.wsAddRect.Top, g.wsAddRect.Right, g.wsAddRect.Bottom, addBg.r, addBg.g, addBg.b)
	frameSolidRect(hdc, g.wsAddRect.Left, g.wsAddRect.Top, g.wsAddRect.Right, g.wsAddRect.Bottom, th.Border.r, th.Border.g, th.Border.b)
	drawTextAt(hdc, g.fontUI, "+", g.wsAddRect.Left, g.wsAddRect.Top-1, g.wsAddRect.Right, g.wsAddRect.Bottom, th.Text.r, th.Text.g, th.Text.b, gDTCenter|gDTVCenter|gDTSingleLine)
}

func guiWsTabsWndProc(hwnd syscall.Handle, msg uint32, wParam, lParam uintptr) uintptr {
	g := guiApp
	if g == nil {
		r, _, _ := fnDefWindowProcW.Call(uintptr(hwnd), uintptr(msg), wParam, lParam)
		return r
	}
	switch msg {
	case gWMEraseBkgnd:
		return 1
	case gWMPaint:
		var ps gPaintStruct
		hdc, _, _ := fnBeginPaint.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&ps)))
		if hdc != 0 {
			var rc gRect
			fnGetClientRect.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&rc)))
			w, h := rc.Right-rc.Left, rc.Bottom-rc.Top
			if w > 0 && h > 0 {
				memDC, _, _ := fnCreateCompatibleDC.Call(hdc)
				memBmp, _, _ := fnCreateCompatibleBitmap.Call(hdc, uintptr(w), uintptr(h))
				oldBmp, _, _ := fnSelectObject.Call(memDC, memBmp)
				g.pintarBarraPestanasProyecto(syscall.Handle(memDC), w, h)
				fnBitBlt.Call(hdc, 0, 0, uintptr(w), uintptr(h), memDC, 0, 0, gSRCCOPY)
				fnSelectObject.Call(memDC, oldBmp)
				fnDeleteObject.Call(memBmp)
				fnDeleteDC.Call(memDC)
			}
			fnEndPaint.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&ps)))
		}
		return 0
	case gWMMouseMove:
		x := int32(int16(lParam & 0xFFFF))
		y := int32(int16((lParam >> 16) & 0xFFFF))
		newHov := -1
		newClose := -1
		newAdd := ptInRect(g.wsAddRect, x, y)
		if !newAdd {
			for _, hit := range g.wsTabHits {
				if ptInRect(hit.rect, x, y) {
					newHov = hit.idx
					if ptInRect(hit.closeR, x, y) {
						newClose = hit.idx
					}
					break
				}
			}
		}
		if newHov != g.wsHoverTab || newClose != g.wsHoverClose || newAdd != g.wsHoverAdd {
			g.wsHoverTab = newHov
			g.wsHoverClose = newClose
			g.wsHoverAdd = newAdd
			fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
		}
		return 0
	case gWMLButtonDown:
		x := int32(int16(lParam & 0xFFFF))
		y := int32(int16((lParam >> 16) & 0xFFFF))
		if ptInRect(g.wsAddRect, x, y) {
			g.nuevaPestanaProyecto()
			return 0
		}
		for _, hit := range g.wsTabHits {
			if ptInRect(hit.rect, x, y) {
				if ptInRect(hit.closeR, x, y) {
					g.cerrarPestanaProyecto(hit.idx)
				} else {
					g.cambiarPestanaProyecto(hit.idx)
				}
				return 0
			}
		}
		return 0
	case 0x0208: // WM_MBUTTONUP: cerrar pestaña con clic central
		x := int32(int16(lParam & 0xFFFF))
		y := int32(int16((lParam >> 16) & 0xFFFF))
		for _, hit := range g.wsTabHits {
			if ptInRect(hit.rect, x, y) {
				g.cerrarPestanaProyecto(hit.idx)
				return 0
			}
		}
		return 0
	case gWMMouseWhl:
		delta := int16((wParam >> 16) & 0xFFFF)
		if delta > 0 {
			g.wsScrollX -= 48
			if g.wsScrollX < 0 {
				g.wsScrollX = 0
			}
		} else if delta < 0 {
			g.wsScrollX += 48
			maxS := int32(len(g.wsTabs)*140 - 300)
			if maxS < 0 {
				maxS = 0
			}
			if g.wsScrollX > maxS {
				g.wsScrollX = maxS
			}
		}
		fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
		return 0
	}
	r, _, _ := fnDefWindowProcW.Call(uintptr(hwnd), uintptr(msg), wParam, lParam)
	return r
}
