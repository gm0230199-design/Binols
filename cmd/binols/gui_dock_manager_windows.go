//go:build windows

// Free Drag-and-Drop IDE Panel Docking Manager for Binols 7.2.2 (Bloque C):
//   - Draggable panel headers (Map Explorer & Differences panel) with translucent
//     theme-accented drop-zone overlay (WS_EX_LAYERED | WS_EX_TRANSPARENT | WS_EX_TOPMOST).
//   - Supports DockLeft, DockRight, DockBottom (for Differences) and Floating detach.
//   - Persists full dock geometry inside perspectives.json (backward compatible).
//   - Pure Win32 GDI, zero external dependencies, 100% DPI-aware WM_SIZE layout.
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package main

import (
	"fmt"
	"sync"
	"syscall"
	"unsafe"
)

// DockZone indica el borde donde se acopla un panel dentro de la ventana principal.
type DockZone int

const (
	DockLeft   DockZone = 0
	DockRight  DockZone = 1
	DockBottom DockZone = 2
	DockFloat  DockZone = 3
)

// DockPanelID identifica los paneles acoplables del espacio de trabajo.
type DockPanelID int

const (
	DockPanelNone DockPanelID = iota
	DockPanelExplorer
	DockPanelDiff
)

const (
	idMenuDockExplorerFlip = 1680
	idMenuDockDiffCycle    = 1681
	idMenuDockSave         = 1682
	idMenuDockLoad         = 1683
	idMenuDockReset        = 1684

	defaultDiffBottomH = 216
	minDiffBottomH     = 164
)

var (
	dockHdrRegOnce     sync.Once
	dockOverlayRegOnce sync.Once
	fnDockClientToScr  = u32.NewProc("ClientToScreen")
	fnDockScreenToCli  = u32.NewProc("ScreenToClient")
)

type dockDragState struct {
	active      bool
	moved       bool
	panel       DockPanelID
	sourceHwnd  syscall.Handle
	startScreen gPoint
	targetZone  DockZone
	overlayHwnd syscall.Handle
	overlayLbl  string
	hdrHover    bool
}

var dockDrag dockDragState

// workspaceDockRects contiene los rectángulos calculados para cada bloque del cuerpo.
type workspaceDockRects struct {
	expX, expY, expW, expH       int
	splitX, splitY, splitW, splitH int
	mainX, mainY, mainW, mainH   int
	diffX, diffY, diffW, diffH   int
	effectiveDiffZone            DockZone
}

// computeWorkspaceDockRects calcula geometría sin solapamientos para cualquier combinación
// de explorerDock (DockLeft|DockRight) y diffDock (DockRight|DockLeft|DockBottom).
func computeWorkspaceDockRects(
	w, bodyY, bodyH, pad, splitterW int,
	expDock DockZone, expW int, expCollapsed bool,
	diffDock DockZone, diffVisible bool, diffBottomH int,
) workspaceDockRects {
	var r workspaceDockRects
	if expDock != DockRight {
		expDock = DockLeft
	}
	if diffDock != DockLeft && diffDock != DockBottom {
		diffDock = DockRight
	}
	if diffBottomH < minDiffBottomH {
		diffBottomH = defaultDiffBottomH
	}
	r.effectiveDiffZone = diffDock

	effExpW := expW
	if expCollapsed {
		effExpW = 0
	}

	// Reservar explorador + splitter en el borde correspondiente
	workLeft := pad
	workRight := w - pad
	r.expY = bodyY
	r.expH = bodyH
	r.splitY = bodyY
	r.splitW = splitterW
	r.splitH = bodyH

	if expDock == DockLeft {
		if expCollapsed {
			r.expX = pad
			r.expW = 0
			r.splitX = pad
			workLeft = pad + splitterW + 3
		} else {
			r.expX = pad
			r.expW = effExpW
			r.splitX = pad + effExpW + 1
			workLeft = pad + effExpW + splitterW + 2
		}
	} else { // DockRight
		if expCollapsed {
			r.expW = 0
			r.splitX = w - pad - splitterW
			r.expX = w - pad
			workRight = r.splitX - 3
		} else {
			r.expW = effExpW
			r.expX = w - pad - effExpW
			r.splitX = r.expX - splitterW - 1
			workRight = r.splitX - 2
		}
	}

	workW := workRight - workLeft
	if workW < 220 {
		workW = 220
	}

	r.mainX = workLeft
	r.mainY = bodyY
	r.mainW = workW
	r.mainH = bodyH

	if diffVisible {
		switch diffDock {
		case DockBottom:
			dh := diffBottomH
			if dh > bodyH-220 {
				dh = bodyH - 220
			}
			if dh >= 145 {
				r.mainH = bodyH - dh - 6
				r.diffX = workLeft
				r.diffY = bodyY + r.mainH + 6
				r.diffW = workW
				r.diffH = dh
			}
		case DockLeft:
			if workW > diffPanelWidth+260 {
				r.diffX = workLeft
				r.diffY = bodyY
				r.diffW = diffPanelWidth
				r.diffH = bodyH
				r.mainX = workLeft + diffPanelWidth + 6
				r.mainW = workW - diffPanelWidth - 6
			}
		default: // DockRight
			if workW > diffPanelWidth+260 {
				r.diffW = diffPanelWidth
				r.diffH = bodyH
				r.mainW = workW - diffPanelWidth - 6
				r.diffX = r.mainX + r.mainW + 6
				r.diffY = bodyY
			}
		}
	}
	if r.mainW < 220 {
		r.mainW = 220
	}
	return r
}

// dockHitTestZone determina la zona de acople destino a partir de coordenadas relativas al cliente principal.
func dockHitTestZone(clientW, clientH, bodyY, x, y int, panel DockPanelID) DockZone {
	if clientW <= 0 || clientH <= 0 {
		return DockLeft
	}
	if panel == DockPanelDiff {
		if x < -40 || x > clientW+40 || y < -40 || y > clientH+40 {
			return DockFloat
		}
		if y > bodyY+((clientH-bodyY)*64)/100 {
			return DockBottom
		}
		if x < (clientW*32)/100 {
			return DockLeft
		}
		return DockRight
	}
	// Explorer panel
	if x > clientW/2 {
		return DockRight
	}
	return DockLeft
}

func dockZoneLabel(z DockZone) string {
	switch z {
	case DockRight:
		return tr("dock_zone_right", "Dock: Right")
	case DockBottom:
		return tr("dock_zone_bottom", "Dock: Bottom")
	case DockFloat:
		return tr("dock_zone_float", "Detach Floating View")
	default:
		return tr("dock_zone_left", "Dock: Left")
	}
}

func registerDockClasses(hInst syscall.Handle) {
	dockHdrRegOnce.Do(func() {
		hCur, _, _ := fnLoadCursorW.Call(0, 32649) // IDC_HAND
		wc := gWndClassExW{
			cbSize:        uint32(unsafe.Sizeof(gWndClassExW{})),
			style:         0x0008, // CS_DBLCLKS
			lpfnWndProc:   syscall.NewCallback(guiDockHeaderWndProc),
			hInstance:     hInst,
			hCursor:       syscall.Handle(hCur),
			hbrBackground: 0,
			lpszClassName: utf16Ptr("BinolsDockHeaderClass"),
		}
		fnRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
	})
	dockOverlayRegOnce.Do(func() {
		wc := gWndClassExW{
			cbSize:        uint32(unsafe.Sizeof(gWndClassExW{})),
			lpfnWndProc:   syscall.NewCallback(guiDockOverlayWndProc),
			hInstance:     hInst,
			hbrBackground: 0,
			lpszClassName: utf16Ptr("BinolsDockOverlayClass"),
		}
		fnRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
	})
}

func guiDockHeaderWndProc(hwnd syscall.Handle, msg uint32, wParam, lParam uintptr) uintptr {
	switch msg {
	case gWMEraseBkgnd:
		return 1
	case gWMPaint:
		if guiApp != nil {
			var ps gPaintStruct
			hdcRaw, _, _ := fnBeginPaint.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&ps)))
			hdc := syscall.Handle(hdcRaw)
			var rc gRect
			fnGetClientRect.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&rc)))
			th := currentTheme()
			bg := th.Bg
			if dockDrag.hdrHover || (dockDrag.active && dockDrag.panel == DockPanelExplorer) {
				bg = blendRGB(th.Bg, th.Surface, 0.75)
			}
			fillSolidRect(hdc, rc.Left, rc.Top, rc.Right, rc.Bottom, bg.r, bg.g, bg.b)
			// Grip visual 2x3 puntos para indicar que el panel es arrastrable
			gripCol := th.Muted
			if dockDrag.hdrHover || (dockDrag.active && dockDrag.panel == DockPanelExplorer) {
				gripCol = th.Accent
			}
			for r := int32(0); r < 3; r++ {
				for c := int32(0); c < 2; c++ {
					px := rc.Left + 2 + c*4
					py := rc.Top + 4 + r*4
					fillSolidRect(hdc, px, py, px+2, py+2, gripCol.r, gripCol.g, gripCol.b)
				}
			}
			txt := getCtrlText(hwnd)
			drawTextAt(hdc, guiApp.fontBold, txt, rc.Left+14, rc.Top, rc.Right-2, rc.Bottom, th.Text.r, th.Text.g, th.Text.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000|0x00000800)
			fnEndPaint.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&ps)))
			return 0
		}
	case gWMLButtonDown:
		if guiApp != nil {
			guiApp.dockBeginDrag(DockPanelExplorer, hwnd)
			return 0
		}
	case gWMMouseMove:
		if guiApp != nil {
			if dockDrag.active && dockDrag.panel == DockPanelExplorer {
				guiApp.dockUpdateDrag()
				return 0
			}
			if !dockDrag.hdrHover {
				dockDrag.hdrHover = true
				fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			}
			return 0
		}
	case gWMLButtonUp:
		if guiApp != nil && dockDrag.active && dockDrag.panel == DockPanelExplorer {
			guiApp.dockEndDrag()
			return 0
		}
	case 0x000C: // WM_SETTEXT
		r, _, _ := fnDefWindowProcW.Call(uintptr(hwnd), uintptr(msg), wParam, lParam)
		fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
		return r
	case 0x0203: // WM_LBUTTONDBLCLK: alternar rápido Izquierda <-> Derecha
		if guiApp != nil {
			guiApp.flipExplorerDock()
			return 0
		}
	}
	r, _, _ := fnDefWindowProcW.Call(uintptr(hwnd), uintptr(msg), wParam, lParam)
	return r
}

func guiDockOverlayWndProc(hwnd syscall.Handle, msg uint32, wParam, lParam uintptr) uintptr {
	switch msg {
	case gWMEraseBkgnd:
		return 1
	case gWMPaint:
		var ps gPaintStruct
		hdcRaw, _, _ := fnBeginPaint.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&ps)))
		hdc := syscall.Handle(hdcRaw)
		var rc gRect
		fnGetClientRect.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&rc)))
		th := currentTheme()
		fillSolidRect(hdc, rc.Left, rc.Top, rc.Right, rc.Bottom, th.Accent.r, th.Accent.g, th.Accent.b)
		frameSolidRect(hdc, rc.Left+1, rc.Top+1, rc.Right-1, rc.Bottom-1, 0xFF, 0xFF, 0xFF)
		if guiApp != nil && dockDrag.overlayLbl != "" {
			drawTextAt(hdc, guiApp.fontBold, dockDrag.overlayLbl, rc.Left+8, rc.Top, rc.Right-8, rc.Bottom, 0x11, 0x13, 0x18, gDTCenter|gDTVCenter|gDTSingleLine|0x00000800)
		}
		fnEndPaint.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&ps)))
		return 0
	}
	r, _, _ := fnDefWindowProcW.Call(uintptr(hwnd), uintptr(msg), wParam, lParam)
	return r
}

func (g *guiAppState) dockBeginDrag(panel DockPanelID, srcHwnd syscall.Handle) {
	registerDockClasses(g.hInst)
	var pt gPoint
	fnGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	dockDrag.active = true
	dockDrag.moved = false
	dockDrag.panel = panel
	dockDrag.sourceHwnd = srcHwnd
	dockDrag.startScreen = pt
	if panel == DockPanelDiff {
		dockDrag.targetZone = g.diffDock
	} else {
		dockDrag.targetZone = g.explorerDock
	}
	fnSetCapture.Call(uintptr(srcHwnd))
}

func (g *guiAppState) dockUpdateDrag() {
	if !dockDrag.active || g.hwnd == 0 {
		return
	}
	var pt gPoint
	fnGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	dx := pt.X - dockDrag.startScreen.X
	dy := pt.Y - dockDrag.startScreen.Y
	if dx < 0 {
		dx = -dx
	}
	if dy < 0 {
		dy = -dy
	}
	if !dockDrag.moved {
		if dx < 8 && dy < 8 {
			return
		}
		dockDrag.moved = true
	}

	var rc gRect
	fnGetClientRect.Call(uintptr(g.hwnd), uintptr(unsafe.Pointer(&rc)))
	clPt := pt
	fnDockScreenToCli.Call(uintptr(g.hwnd), uintptr(unsafe.Pointer(&clPt)))
	bodyY := menuBarH + 74 + wsTabBarH + 2
	zone := dockHitTestZone(int(rc.Right), int(rc.Bottom), bodyY, int(clPt.X), int(clPt.Y), dockDrag.panel)
	dockDrag.targetZone = zone
	dockDrag.overlayLbl = dockZoneLabel(zone)

	// Calcular rectángulo de previsualización en coordenadas de cliente y convertir a pantalla
	var pv gRect
	w := rc.Right
	h := rc.Bottom - 28
	switch zone {
	case DockRight:
		pw := int32(g.leftPanelW)
		if dockDrag.panel == DockPanelDiff {
			pw = diffPanelWidth
		}
		if pw < 220 {
			pw = 260
		}
		pv = gRect{Left: w - pw - 6, Top: int32(bodyY), Right: w - 6, Bottom: h}
	case DockBottom:
		pv = gRect{Left: 8, Top: h - int32(defaultDiffBottomH), Right: w - 8, Bottom: h}
	case DockFloat:
		pv = gRect{Left: clPt.X - 150, Top: clPt.Y - 24, Right: clPt.X + 150, Bottom: clPt.Y + 120}
	default: // DockLeft
		pw := int32(g.leftPanelW)
		if dockDrag.panel == DockPanelDiff {
			pw = diffPanelWidth
		}
		if pw < 220 {
			pw = 260
		}
		pv = gRect{Left: 6, Top: int32(bodyY), Right: 6 + pw, Bottom: h}
	}
	tl := gPoint{X: pv.Left, Y: pv.Top}
	br := gPoint{X: pv.Right, Y: pv.Bottom}
	fnDockClientToScr.Call(uintptr(g.hwnd), uintptr(unsafe.Pointer(&tl)))
	fnDockClientToScr.Call(uintptr(g.hwnd), uintptr(unsafe.Pointer(&br)))
	ow, oh := br.X-tl.X, br.Y-tl.Y
	if ow < 80 {
		ow = 80
	}
	if oh < 60 {
		oh = 60
	}

	if dockDrag.overlayHwnd == 0 {
		// WS_EX_LAYERED(0x80000) | WS_EX_TRANSPARENT(0x20) | WS_EX_TOPMOST(0x8) | WS_EX_TOOLWINDOW(0x80)
		exStyle := uintptr(0x000800A8)
		hw, _, _ := fnCreateWindowExW.Call(
			exStyle,
			uintptr(unsafe.Pointer(utf16Ptr("BinolsDockOverlayClass"))),
			0,
			uintptr(0x80000000), // WS_POPUP
			uintptr(tl.X), uintptr(tl.Y), uintptr(ow), uintptr(oh),
			uintptr(g.hwnd), 0, uintptr(g.hInst), 0,
		)
		dockDrag.overlayHwnd = syscall.Handle(hw)
		if dockDrag.overlayHwnd != 0 {
			fnSetLayeredWindowAttributes.Call(uintptr(dockDrag.overlayHwnd), 0, 118, gLWAAlpha)
			fnShowWindow.Call(uintptr(dockDrag.overlayHwnd), 4) // SW_SHOWNOACTIVATE
		}
	} else {
		fnMoveWindow.Call(uintptr(dockDrag.overlayHwnd), uintptr(tl.X), uintptr(tl.Y), uintptr(ow), uintptr(oh), 1)
		fnInvalidateRect.Call(uintptr(dockDrag.overlayHwnd), 0, 0)
	}
}

func (g *guiAppState) dockEndDrag() {
	if !dockDrag.active {
		return
	}
	panel := dockDrag.panel
	moved := dockDrag.moved
	zone := dockDrag.targetZone
	dockDrag.active = false
	dockDrag.moved = false
	dockDrag.panel = DockPanelNone
	fnReleaseCapture.Call()
	if dockDrag.overlayHwnd != 0 {
		fnDestroyWindow.Call(uintptr(dockDrag.overlayHwnd))
		dockDrag.overlayHwnd = 0
	}
	if !moved {
		return
	}
	if panel == DockPanelExplorer {
		if zone == DockRight {
			g.explorerDock = DockRight
		} else {
			g.explorerDock = DockLeft
		}
		g.layout()
		g.actualizarTituloYEstado(fmt.Sprintf(tr("dock_st_applied", "Panel '%s' docked -> %s"),
			tr("dock_panel_explorer", "Map Explorer"), dockZoneLabel(g.explorerDock)))
	} else if panel == DockPanelDiff {
		if zone == DockFloat {
			g.abrirVistaFlotante(g.tabActiva, nil)
			return
		}
		g.diffDock = zone
		g.diffPanelVisible = true
		g.layout()
		g.actualizarTituloYEstado(fmt.Sprintf(tr("dock_st_applied", "Panel '%s' docked -> %s"),
			tr("dock_panel_diff", "Differences"), dockZoneLabel(g.diffDock)))
	}
}

func (g *guiAppState) flipExplorerDock() {
	if g.explorerDock == DockRight {
		g.explorerDock = DockLeft
	} else {
		g.explorerDock = DockRight
	}
	g.leftCollapsed = false
	g.layout()
	g.actualizarTituloYEstado(fmt.Sprintf(tr("dock_st_applied", "Panel '%s' docked -> %s"),
		tr("dock_panel_explorer", "Map Explorer"), dockZoneLabel(g.explorerDock)))
}

func (g *guiAppState) cycleDiffDock() {
	if !g.diffPanelVisible {
		g.diffPanelVisible = true
		g.recalcularListaDiferencias()
	} else {
		switch g.diffDock {
		case DockRight:
			g.diffDock = DockBottom
		case DockBottom:
			g.diffDock = DockLeft
		default:
			g.diffDock = DockRight
		}
	}
	g.layout()
	g.actualizarTituloYEstado(fmt.Sprintf(tr("dock_st_applied", "Panel '%s' docked -> %s"),
		tr("dock_panel_diff", "Differences"), dockZoneLabel(g.diffDock)))
}

func (g *guiAppState) aplicarPerspectivaGuardada(path string) error {
	p, err := cargarPerspectivaGuardada(path)
	if err != nil {
		return err
	}
	g.explorerDock = DockZone(p.ExplorerDock)
	if g.explorerDock != DockRight {
		g.explorerDock = DockLeft
	}
	g.diffDock = DockZone(p.DiffDock)
	if g.diffDock != DockLeft && g.diffDock != DockBottom {
		g.diffDock = DockRight
	}
	if p.LeftPanelW >= minLeftPanelW {
		g.leftPanelW = p.LeftPanelW
	}
	if p.DiffBottomH >= minDiffBottomH {
		g.diffBottomH = p.DiffBottomH
	}
	g.leftCollapsed = p.LeftCollapsed
	g.diffPanelVisible = p.DiffVisible
	if g.diffPanelVisible {
		g.recalcularListaDiferencias()
	}
	g.layout()
	return nil
}

func (g *guiAppState) restablecerLayoutDockPorDefecto() {
	g.explorerDock = DockLeft
	g.diffDock = DockRight
	g.leftPanelW = defaultLeftW
	g.diffBottomH = defaultDiffBottomH
	g.leftCollapsed = false
	g.layout()
	g.actualizarTituloYEstado(tr("dock_st_reset", "Default workspace dock layout restored"))
}
