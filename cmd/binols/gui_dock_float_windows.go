//go:build windows

// Multi-Monitor Detachable / Floating Native Win32 Views & Workspace Perspectives (M4)
// for Binols 7.2.2 — zero Qt6 overhead, pure Win32 top-level windows draggable across
// monitors, live-synchronized with main editor edits & cursor.
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"

	"binols"
)

const (
	idMenuFloatView = 1632

	idFltBtn2D      = 4280
	idFltBtnChart   = 4281
	idFltBtn3D      = 4282
	idFltBtnHex     = 4283
	idFltBtnSavePer = 4284
	idFltBtnLoadPer = 4285
	idFltBtnClose   = 4286
	idFltBtnPin     = 4287
)

// WorkspacePerspective persiste las geometrías de ventana principal, docks y vistas flotantes multi-monitor.
type WorkspacePerspective struct {
	Name          string            `json:"name"`
	MainRect      [4]int32          `json:"main_rect"`
	FloatViews    []FloatViewLayout `json:"float_views"`
	ExplorerDock  int               `json:"explorer_dock,omitempty"`
	DiffDock      int               `json:"diff_dock,omitempty"`
	LeftPanelW    int               `json:"left_panel_w,omitempty"`
	DiffBottomH   int               `json:"diff_bottom_h,omitempty"`
	LeftCollapsed bool              `json:"left_collapsed,omitempty"`
	DiffVisible   bool              `json:"diff_visible,omitempty"`
}

// FloatViewLayout guarda la posición, tamaño y vista activa de una ventana desacoplada.
type FloatViewLayout struct {
	ViewMode int      `json:"view_mode"` // 0=Tabla 2D, 1=Gráfica 2D, 2=Vista 3D, 3=Hexdump
	Rect     [4]int32 `json:"rect"`
}

type floatViewWindowState struct {
	parent        *guiAppState
	hwnd          syscall.Handle
	viewMode      int // 0=2D, 1=Chart2D, 2=3D, 3=Hex
	pinnedCharIdx int // -1 = sigue al mapa activo; >=0 = mapa fijado independiente (K18 multi-mapa)
	statusText    string

	btn2D      syscall.Handle
	btnChart   syscall.Handle
	btn3D      syscall.Handle
	btnHex     syscall.Handle
	btnPin     syscall.Handle
	btnSavePer syscall.Handle
	btnLoadPer syscall.Handle
	btnClose   syscall.Handle
	viewRect   gRect
}

var activeFloatViews []*floatViewWindowState

func rutaPerspectivasBinols() string {
	dir, err := os.UserConfigDir()
	if err != nil || dir == "" {
		dir = "."
	}
	return filepath.Join(dir, "Binols", "perspectives.json")
}

// notificarVistasFlotantes repinta en tiempo real todas las vistas desacopladas multi-monitor.
func (g *guiAppState) notificarVistasFlotantes() {
	for _, fv := range activeFloatViews {
		if fv != nil && fv.hwnd != 0 {
			if fv.pinnedCharIdx < 0 && g != nil && g.ecu != nil && g.selCharIdx >= 0 && g.selCharIdx < len(g.ecu.Caracteristicas) {
				mc := &g.ecu.Caracteristicas[g.selCharIdx]
				setCtrlText(fv.hwnd, fmt.Sprintf("%s (%s) — Binols %s", mc.Nombre, formatDimsShort(mc.Dims), binols.AppVersion))
			}
			fnInvalidateRect.Call(uintptr(fv.hwnd), 0, 0)
			fnUpdateWindow.Call(uintptr(fv.hwnd))
		}
	}
	if activeSlice3DDlg != nil && activeSlice3DDlg.hwnd != 0 {
		activeSlice3DDlg.loadActiveMap()
		fnInvalidateRect.Call(uintptr(activeSlice3DDlg.hwnd), 0, 0)
	}
}

func (g *guiAppState) abrirVistaFlotante(initialMode int, customRect *[4]int32) {
	g.abrirVistaFlotanteMapa(initialMode, -1, customRect)
}

// abrirVistaFlotanteMapa abre una ventana flotante independiente; si pinCharIdx >= 0, fija ese mapa
// para permitir ver 2, 3 o más mapas distintos simultáneamente (K18).
func (g *guiAppState) abrirVistaFlotanteMapa(initialMode int, pinCharIdx int, customRect *[4]int32) {
	cls := utf16Ptr("BinolsFloatViewClass")
	hCur, _, _ := fnLoadCursorW.Call(0, gIDCArrow)
	hIconBig, hIconSm := crearIconosPikachu()
	wc := gWndClassExW{
		cbSize:        uint32(unsafe.Sizeof(gWndClassExW{})),
		lpfnWndProc:   syscall.NewCallback(floatViewWndProc),
		hInstance:     g.hInst,
		hIcon:         hIconBig,
		hCursor:       syscall.Handle(hCur),
		hbrBackground: g.brushBg,
		lpszClassName: cls,
		hIconSm:       hIconSm,
	}
	fnRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	if initialMode < 0 || initialMode > 3 {
		initialMode = 2 // Vista 3D por defecto al desacoplar
	}
	fv := &floatViewWindowState{
		parent:        g,
		viewMode:      initialMode,
		pinnedCharIdx: pinCharIdx,
	}

	style := uint32(gWSOverlappedWindow | gWSVisible | gWSClipChildren)
	baseW, baseH := uiClampClientToScreen(uiPx32(1040), uiPx32(560))
	w, h := ajustarTamanoVentanaCliente(baseW, baseH, style, 0)
	px, py := centrarVentanaSobrePadre(g.hwnd, w, h)
	if customRect == nil {
		// Auto-restaurar última perspectiva guardada para ventanas desacopladas (K17)
		if p, err := cargarPerspectivaGuardada(""); err == nil && len(p.FloatViews) > 0 {
			idxP := len(activeFloatViews)
			if idxP >= len(p.FloatViews) {
				idxP = len(p.FloatViews) - 1
			}
			r := p.FloatViews[idxP].Rect
			if r[2]-r[0] >= 480 && r[3]-r[1] >= 320 {
				px, py = r[0], r[1]
				w, h = r[2]-r[0], r[3]-r[1]
				if len(activeFloatViews) > 0 {
					px += 28
					py += 28
				}
			}
		}
	}
	if customRect != nil && customRect[2]-customRect[0] >= 480 && customRect[3]-customRect[1] >= 320 {
		px, py = customRect[0], customRect[1]
		w, h = customRect[2]-customRect[0], customRect[3]-customRect[1]
	}

	winTitle := "Binols " + binols.AppVersion + " — " + tr("flt_dlg_title", "Detached Multi-Monitor View")
	if pinCharIdx >= 0 && g.ecu != nil && pinCharIdx < len(g.ecu.Caracteristicas) {
		mc := &g.ecu.Caracteristicas[pinCharIdx]
		winTitle = fmt.Sprintf("%s (%s) — Binols %s", mc.Nombre, formatDimsShort(mc.Dims), binols.AppVersion)
	}
	// Owner = 0 (top-level independent Win32 window draggable freely onto a second monitor!)
	hwnd, _, _ := fnCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(cls)),
		uintptr(unsafe.Pointer(utf16Ptr(winTitle))),
		uintptr(style),
		uintptr(px), uintptr(py), uintptr(w), uintptr(h),
		0, 0, uintptr(g.hInst), 0,
	)
	if hwnd == 0 {
		return
	}
	fv.hwnd = syscall.Handle(hwnd)
	activeFloatViews = append(activeFloatViews, fv)
	activarBarraTituloOscura(fv.hwnd)
	aplicarIconoVentanaPikachu(fv.hwnd, hIconBig, hIconSm)

	mkBtn := func(txt string, x, y, w, h int32, id uintptr) syscall.Handle {
		ch, _, _ := fnCreateWindowExW.Call(0,
			uintptr(unsafe.Pointer(utf16Ptr("BUTTON"))),
			uintptr(unsafe.Pointer(utf16Ptr(txt))),
			gWSChild|gWSVisible|gWSTabStop|gBSOwnerDraw,
			uintptr(x), uintptr(y), uintptr(w), uintptr(h),
			uintptr(fv.hwnd), id, uintptr(g.hInst), 0)
		fnSendMessageW.Call(ch, gWMSetFont, uintptr(g.fontUI), 1)
		return syscall.Handle(ch)
	}

	fv.btn2D = mkBtn(tr("tab_2d", "Tabla 2D"), 12, 10, 100, 28, idFltBtn2D)
	fv.btnChart = mkBtn(tr("tab_g2d", "Gráfica 2D"), 118, 10, 100, 28, idFltBtnChart)
	fv.btn3D = mkBtn(tr("tab_3d", "Vista 3D"), 224, 10, 100, 28, idFltBtn3D)
	fv.btnHex = mkBtn(tr("tab_hex", "Hexdump"), 330, 10, 100, 28, idFltBtnHex)
	fv.btnPin = mkBtn(fv.pinButtonLabel(), 436, 10, 126, 28, idFltBtnPin)
	fv.btnSavePer = mkBtn(tr("flt_save_per", "Save Perspective"), 568, 10, 146, 28, idFltBtnSavePer)
	fv.btnLoadPer = mkBtn(tr("flt_load_per", "Load Perspective"), 720, 10, 146, 28, idFltBtnLoadPer)
	fv.btnClose = mkBtn(tr("btn_close", "Close"), 872, 10, 96, 28, idFltBtnClose)

	fv.relayout()
	fnShowWindow.Call(uintptr(fv.hwnd), gSWShow)
	fnUpdateWindow.Call(uintptr(fv.hwnd))
}

func (fv *floatViewWindowState) pinButtonLabel() string {
	if fv != nil && fv.pinnedCharIdx >= 0 {
		return tr("flt_pinned_on", "Pin: Fijado")
	}
	return tr("flt_pinned_off", "Pin: Seguir")
}

func (fv *floatViewWindowState) activeMapIndex() int {
	if fv != nil && fv.pinnedCharIdx >= 0 && fv.parent != nil && fv.parent.ecu != nil && fv.pinnedCharIdx < len(fv.parent.ecu.Caracteristicas) {
		return fv.pinnedCharIdx
	}
	if fv != nil && fv.parent != nil {
		return fv.parent.selCharIdx
	}
	return -1
}

func findFloatViewByHwnd(hwnd syscall.Handle) *floatViewWindowState {
	for _, fv := range activeFloatViews {
		if fv != nil && fv.hwnd == hwnd {
			return fv
		}
	}
	return nil
}

func (fv *floatViewWindowState) relayout() {
	if fv == nil || fv.hwnd == 0 {
		return
	}
	var rc gRect
	fnGetClientRect.Call(uintptr(fv.hwnd), uintptr(unsafe.Pointer(&rc)))
	cw, ch := rc.Right-rc.Left, rc.Bottom-rc.Top
	if cw < 540 || ch < 280 {
		return
	}
	pad := uiPx32(12)
	gap := uiPx32(6)
	btnH := uiPx32(28)
	topY := uiPx32(10)
	innerW := cw - 2*pad

	btnW := uiPx32(96)
	pinW := uiPx32(118)
	perW := uiPx32(170)
	closeW := uiPx32(90)
	if fv.parent != nil {
		for _, bh := range []syscall.Handle{fv.btn2D, fv.btnChart, fv.btn3D, fv.btnHex} {
			if tw := fv.parent.medirTextoUI(getCtrlText(bh)) + uiPx32(20); tw > btnW {
				btnW = tw
			}
		}
		if tw := fv.parent.medirTextoUI(getCtrlText(fv.btnPin)) + uiPx32(20); tw > pinW {
			pinW = tw
		}
		for _, bh := range []syscall.Handle{fv.btnSavePer, fv.btnLoadPer} {
			if tw := fv.parent.medirTextoUI(getCtrlText(bh)) + uiPx32(22); tw > perW {
				perW = tw
			}
		}
		if tw := fv.parent.medirTextoUI(getCtrlText(fv.btnClose)) + uiPx32(20); tw > closeW {
			closeW = tw
		}
	}
	totalW := 4*btnW + pinW + 2*perW + closeW + 7*gap
	if totalW > innerW && innerW > 0 {
		sc := float64(innerW-7*gap) / float64(4*btnW+pinW+2*perW+closeW)
		btnW = int32(float64(btnW) * sc)
		pinW = int32(float64(pinW) * sc)
		perW = int32(float64(perW) * sc)
		closeW = innerW - 7*gap - 4*btnW - pinW - 2*perW
	}
	fnMoveWindow.Call(uintptr(fv.btn2D), uintptr(pad), uintptr(topY), uintptr(btnW), uintptr(btnH), 1)
	fnMoveWindow.Call(uintptr(fv.btnChart), uintptr(pad+btnW+gap), uintptr(topY), uintptr(btnW), uintptr(btnH), 1)
	fnMoveWindow.Call(uintptr(fv.btn3D), uintptr(pad+2*(btnW+gap)), uintptr(topY), uintptr(btnW), uintptr(btnH), 1)
	fnMoveWindow.Call(uintptr(fv.btnHex), uintptr(pad+3*(btnW+gap)), uintptr(topY), uintptr(btnW), uintptr(btnH), 1)
	fnMoveWindow.Call(uintptr(fv.btnPin), uintptr(pad+4*(btnW+gap)), uintptr(topY), uintptr(pinW), uintptr(btnH), 1)

	fnMoveWindow.Call(uintptr(fv.btnClose), uintptr(cw-pad-closeW), uintptr(topY), uintptr(closeW), uintptr(btnH), 1)
	fnMoveWindow.Call(uintptr(fv.btnLoadPer), uintptr(cw-pad-closeW-gap-perW), uintptr(topY), uintptr(perW), uintptr(btnH), 1)
	fnMoveWindow.Call(uintptr(fv.btnSavePer), uintptr(cw-pad-closeW-2*(gap+perW)), uintptr(topY), uintptr(perW), uintptr(btnH), 1)

	fv.viewRect = gRect{Left: pad, Top: topY + btnH + uiPx32(10), Right: cw - pad, Bottom: ch - uiPx32(28)}
	fnInvalidateRect.Call(uintptr(fv.hwnd), 0, 0)
}

func guardarPerspectivaActual(g *guiAppState, path string) error {
	if path == "" {
		path = rutaPerspectivasBinols()
	}
	var mr gRect
	if g != nil && g.hwnd != 0 {
		fnGetWindowRect.Call(uintptr(g.hwnd), uintptr(unsafe.Pointer(&mr)))
	}
	p := WorkspacePerspective{
		Name:     "Default",
		MainRect: [4]int32{mr.Left, mr.Top, mr.Right, mr.Bottom},
	}
	if g != nil {
		p.ExplorerDock = int(g.explorerDock)
		p.DiffDock = int(g.diffDock)
		p.LeftPanelW = g.leftPanelW
		p.DiffBottomH = g.diffBottomH
		p.LeftCollapsed = g.leftCollapsed
		p.DiffVisible = g.diffPanelVisible
	}
	for _, fv := range activeFloatViews {
		if fv == nil || fv.hwnd == 0 {
			continue
		}
		var fr gRect
		fnGetWindowRect.Call(uintptr(fv.hwnd), uintptr(unsafe.Pointer(&fr)))
		p.FloatViews = append(p.FloatViews, FloatViewLayout{
			ViewMode: fv.viewMode,
			Rect:     [4]int32{fr.Left, fr.Top, fr.Right, fr.Bottom},
		})
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, raw, 0600)
}

func cargarPerspectivaGuardada(path string) (*WorkspacePerspective, error) {
	if path == "" {
		path = rutaPerspectivasBinols()
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var p WorkspacePerspective
	if err := json.Unmarshal(raw, &p); err != nil {
		return nil, err
	}
	return &p, nil
}

func floatViewWndProc(hwnd syscall.Handle, msg uint32, wParam, lParam uintptr) uintptr {
	fv := findFloatViewByHwnd(hwnd)
	if fv == nil {
		r, _, _ := fnDefWindowProcW.Call(uintptr(hwnd), uintptr(msg), wParam, lParam)
		return r
	}
	g := fv.parent
	switch msg {
	case gWMGetMinMaxInfo:
		if lParam != 0 {
			mmi := (*aiMinMaxInfo)(ptrFromLParam(lParam))
			minW, minH := uiClampClientToScreen(uiPx32(900), uiPx32(400))
			mmi.MinTrackSize.X = minW
			mmi.MinTrackSize.Y = minH
			return 0
		}
	case gWMSize:
		fv.relayout()
		return 0
	case 0x0232: // WM_EXITSIZEMOVE: auto-actualizar perspectiva al mover o redimensionar ventana desacoplada
		_ = guardarPerspectivaActual(g, "")
		return 0
	case gWMEraseBkgnd:
		return 1
	case gWMDrawItem:
		if lParam != 0 {
			dis := (*drawItemStruct)(ptrFromLParam(lParam))
			isP := (dis.ctlID == idFltBtn2D && fv.viewMode == 0) ||
				(dis.ctlID == idFltBtnChart && fv.viewMode == 1) ||
				(dis.ctlID == idFltBtn3D && fv.viewMode == 2) ||
				(dis.ctlID == idFltBtnHex && fv.viewMode == 3) ||
				(dis.ctlID == idFltBtnPin && fv.pinnedCharIdx >= 0)
			dibujarBotonDialogoOscuro(dis, isP, false, g.fontUI)
			return 1
		}
	case gWMPaint:
		var ps gPaintStruct
		hdc, _, _ := fnBeginPaint.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&ps)))
		if hdc != 0 {
			var cr gRect
			fnGetClientRect.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&cr)))
			cw, ch := cr.Right-cr.Left, cr.Bottom-cr.Top
			if cw > 0 && ch > 0 {
				mdc, _, _ := fnCreateCompatibleDC.Call(hdc)
				mbm, _, _ := fnCreateCompatibleBitmap.Call(hdc, uintptr(cw), uintptr(ch))
				oldB, _, _ := fnSelectObject.Call(mdc, mbm)
				dc := syscall.Handle(mdc)
				th := currentTheme()
				fillSolidRect(dc, 0, 0, cw, ch, th.Bg.r, th.Bg.g, th.Bg.b)

				vr := fv.viewRect
				vw, vh := vr.Right-vr.Left, vr.Bottom-vr.Top
				if vw > 40 && vh > 40 {
					// Sub-buffer limpio para renderizar cualquiera de las 4 vistas nativas de Binols
					vdc, _, _ := fnCreateCompatibleDC.Call(hdc)
					vbm, _, _ := fnCreateCompatibleBitmap.Call(hdc, uintptr(vw), uintptr(vh))
					oldV, _, _ := fnSelectObject.Call(vdc, vbm)
					vHandle := syscall.Handle(vdc)
					fillSolidRect(vHandle, 0, 0, vw, vh, th.Bg.r, th.Bg.g, th.Bg.b)
					mapIdx := fv.activeMapIndex()
					paintFloatMapHdr := func(d *mapGridData) {
						fillSolidRect(vHandle, 0, 0, vw, 30, th.Panel.r, th.Panel.g, th.Panel.b)
						drawLine(vHandle, 0, 30, vw, 30, 1, th.Border.r, th.Border.g, th.Border.b)
						hx := int32(10)
						hdr := fmt.Sprintf("%s | %s | %s (%dx%d)", d.nombre, g.formatDispAddr(d.dir), d.tipo, d.filas, d.cols)
						if g.ecu != nil && mapIdx >= 0 && mapIdx < len(g.ecu.Caracteristicas) {
							mc := g.ecu.Caracteristicas[mapIdx]
							ci := binols.ClasificarMapa(mc)
							pillTxt := fmt.Sprintf("%s  %s", ci.Tag, ci.Nombre)
							pillW := medirAnchoTextoPx(vHandle, g.fontMono, pillTxt) + uiPx32(18)
							if pillW > uiPx32(260) {
								pillW = uiPx32(260)
							}
							drawEdgeGlowPill(vHandle, hx, 4, hx+pillW, 26, 6, rgbColor{ci.BdR, ci.BdG, ci.BdB})
							drawTextAt(vHandle, g.fontMono, pillTxt, hx+5, 4, hx+pillW-5, 26, ci.FgR, ci.FgG, ci.FgB, gDTCenter|gDTVCenter|gDTSingleLine|0x00008000)
							hx += pillW + 10
							if desc := strings.TrimSpace(mc.Descripcion); desc != "" && !strings.EqualFold(desc, mc.Nombre) {
								hdr = fmt.Sprintf("%s — %s | %s | %s (%dx%d)", mc.Nombre, desc, g.formatDispAddr(d.dir), d.tipo, d.filas, d.cols)
							}
						}
						drawTextAt(vHandle, g.fontMono, hdr, hx, 0, vw-10, 30, th.Text.r, th.Text.g, th.Text.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000)
					}
					switch fv.viewMode {
					case 0:
						d := g.cargarDatosMapaPorIndice(mapIdx)
						if d.filas > 0 && d.cols > 0 {
							paintFloatMapHdr(&d)
							g.pintarHeatmap2D(vHandle, vw, vh, &d)
						} else {
							drawTextAt(vHandle, g.fontUI, tr("no_items", "No items loaded"), 16, 16, vw-16, vh-16, th.Muted.r, th.Muted.g, th.Muted.b, gDTCenter|gDTVCenter|gDTSingleLine)
						}
					case 1:
						d := g.cargarDatosMapaPorIndice(mapIdx)
						if d.filas > 0 && d.cols > 0 {
							paintFloatMapHdr(&d)
							g.pintarGrafica2D(vHandle, vw, vh, &d)
						} else {
							drawTextAt(vHandle, g.fontUI, tr("no_items", "No items loaded"), 16, 16, vw-16, vh-16, th.Muted.r, th.Muted.g, th.Muted.b, gDTCenter|gDTVCenter|gDTSingleLine)
						}
					case 2:
						d := g.cargarDatosMapaPorIndice(mapIdx)
						if d.filas > 0 && d.cols > 0 {
							paintFloatMapHdr(&d)
							g.pintarSuperficie3D(vHandle, vw, vh, &d)
						} else {
							drawTextAt(vHandle, g.fontUI, tr("no_items", "No items loaded"), 16, 16, vw-16, vh-16, th.Muted.r, th.Muted.g, th.Muted.b, gDTCenter|gDTVCenter|gDTSingleLine)
						}
					case 3:
						g.pintarHexdumpCanvas(vHandle, vw, vh)
					}
					fnBitBlt.Call(mdc, uintptr(vr.Left), uintptr(vr.Top), uintptr(vw), uintptr(vh), vdc, 0, 0, gSRCCOPY)
					fnSelectObject.Call(vdc, oldV)
					fnDeleteObject.Call(vbm)
					fnDeleteDC.Call(vdc)
					frameSolidRect(dc, vr.Left, vr.Top, vr.Right, vr.Bottom, th.Border.r, th.Border.g, th.Border.b)
				}

				st := fv.statusText
				if st == "" {
					st = tr("flt_sync_hint", "Live-synced detached Win32 window — drag freely to a second monitor")
				}
				drawTextAt(dc, g.fontUI, st, 12, ch-24, cw-12, ch-4, th.Muted.r, th.Muted.g, th.Muted.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000)

				fnBitBlt.Call(hdc, 0, 0, uintptr(cw), uintptr(ch), mdc, 0, 0, gSRCCOPY)
				fnSelectObject.Call(mdc, oldB)
				fnDeleteObject.Call(mbm)
				fnDeleteDC.Call(mdc)
			}
			fnEndPaint.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&ps)))
		}
		return 0
	case gWMCommand:
		switch uint32(wParam & 0xFFFF) {
		case idFltBtn2D:
			fv.viewMode = 0
			fv.redrawHeaderAndCanvas()
			_ = guardarPerspectivaActual(g, "")
			return 0
		case idFltBtnChart:
			fv.viewMode = 1
			fv.redrawHeaderAndCanvas()
			_ = guardarPerspectivaActual(g, "")
			return 0
		case idFltBtn3D:
			fv.viewMode = 2
			fv.redrawHeaderAndCanvas()
			_ = guardarPerspectivaActual(g, "")
			return 0
		case idFltBtnHex:
			fv.viewMode = 3
			fv.redrawHeaderAndCanvas()
			_ = guardarPerspectivaActual(g, "")
			return 0
		case idFltBtnPin:
			if fv.pinnedCharIdx >= 0 {
				fv.pinnedCharIdx = -1
				setCtrlText(fv.hwnd, "Binols "+binols.AppVersion+" — "+tr("flt_dlg_title", "Detached Multi-Monitor View"))
				fv.statusText = tr("flt_pin_follow_st", "Siguiendo al mapa activo (modo espejo).")
			} else if g.selCharIdx >= 0 && g.ecu != nil && g.selCharIdx < len(g.ecu.Caracteristicas) {
				fv.pinnedCharIdx = g.selCharIdx
				mc := &g.ecu.Caracteristicas[fv.pinnedCharIdx]
				setCtrlText(fv.hwnd, fmt.Sprintf("%s (%s) — Binols %s", mc.Nombre, formatDimsShort(mc.Dims), binols.AppVersion))
				fv.statusText = fmt.Sprintf(tr("flt_pin_locked_st", "Mapa fijado: %s — selecciona otros mapas en la ventana principal para ver varios a la vez."), mc.Nombre)
			}
			setCtrlText(fv.btnPin, fv.pinButtonLabel())
			fnInvalidateRect.Call(uintptr(fv.btnPin), 0, 1)
			fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			return 0
		case idFltBtnSavePer:
			if err := guardarPerspectivaActual(g, ""); err != nil {
				fv.statusText = err.Error()
			} else {
				fv.statusText = fmt.Sprintf(tr("flt_per_saved", "Workspace perspective saved (%d floating window(s))."), len(activeFloatViews))
			}
			fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			return 0
		case idFltBtnLoadPer:
			p, err := cargarPerspectivaGuardada("")
			if err != nil {
				fv.statusText = tr("flt_per_none", "No saved perspective found yet.")
			} else if len(p.FloatViews) > 0 {
				r := p.FloatViews[0].Rect
				fv.viewMode = p.FloatViews[0].ViewMode
				if r[2]-r[0] >= 480 && r[3]-r[1] >= 320 {
					fnMoveWindow.Call(uintptr(hwnd), uintptr(r[0]), uintptr(r[1]), uintptr(r[2]-r[0]), uintptr(r[3]-r[1]), 1)
				}
				fv.statusText = tr("flt_per_loaded", "Workspace perspective restored.")
				fv.redrawHeaderAndCanvas()
			}
			fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			return 0
		case idFltBtnClose:
			fnDestroyWindow.Call(uintptr(hwnd))
			return 0
		}
	case gWMClose:
		fnDestroyWindow.Call(uintptr(hwnd))
		return 0
	case gWMDestroy:
		for i, item := range activeFloatViews {
			if item == fv {
				activeFloatViews = append(activeFloatViews[:i], activeFloatViews[i+1:]...)
				break
			}
		}
		if g != nil {
			_ = guardarPerspectivaActual(g, "")
		}
		return 0
	}
	r, _, _ := fnDefWindowProcW.Call(uintptr(hwnd), uintptr(msg), wParam, lParam)
	return r
}

func (fv *floatViewWindowState) redrawHeaderAndCanvas() {
	for _, h := range []syscall.Handle{fv.btn2D, fv.btnChart, fv.btn3D, fv.btnHex} {
		fnInvalidateRect.Call(uintptr(h), 0, 1)
	}
	fnInvalidateRect.Call(uintptr(fv.hwnd), 0, 0)
}
