//go:build windows

// Multi-Monitor Detachable / Floating Native Win32 Views & Workspace Perspectives (M4)
// for Binols — zero Qt6 overhead, pure Win32 top-level windows draggable across
// monitors, live-synchronized with main editor edits & cursor, with full interactive
// 2D Table and Hexdump editing (value bar, inline edit, nibble typing, block/linear
// selection, keyboard, scrollbars, minimap, header pills, context menu, Undo/Redo).
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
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

	idFltEdtValor    = 4288
	idFltBtnApply    = 4289
	idFltBtnPlusPct  = 4290
	idFltBtnMinusPct = 4291
	idFltBtnOrig     = 4292
	idFltEdtInline   = 4293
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

	// Barra de edición 2D propia de la ventana desacoplada
	lblValor      syscall.Handle
	edtValor      syscall.Handle
	btnAplicar    syscall.Handle
	btnMasPct     syscall.Handle
	btnMenosPct   syscall.Handle
	btnRestaurar  syscall.Handle
	lblSelInfo    syscall.Handle
	edtCellInline syscall.Handle

	viewRect gRect

	// Estado independiente de selección, scroll y layout 2D para esta ventana flotante
	selRow      int
	selCol      int
	selRowStart int
	selColStart int
	selMask     map[[2]int]bool
	gridRowOff  int
	gridColOff  int
	zoom2D      float64
	drag2D      bool

	gridOriginX      int32
	gridOriginY      int32
	gridCellW        int32
	gridCellH        int32
	gridRows         int
	gridCols         int
	gridTotalR       int
	gridTotalC       int
	gridRowHdrLeft   int32
	gridColHdrTop    int32
	gridAxisXBandTop int32
	gridAxisXBandBot int32
	gridAxisYBandR   int32

	// Editor inline directo sobre celdas 2D, ejes X/Y y celdas/bloques Hexdump
	inlineActive   bool
	inlineKind     int // 0=celda 2D, 1=eje X, 2=eje Y, 3=celda/bloque Hexdump
	inlineRow      int
	inlineCol      int
	inlineIdx      int
	inlineLocalBox gRect

	// Estado independiente de Hexdump para esta ventana flotante (scroll, selección, cols, fase, pills, minimapa)
	hexInited           bool
	hexScrollOff        uint64
	hexCols             int
	hexPhaseOff         int
	hexSelValid         bool
	hexSelStart         uint64
	hexSelEnd           uint64
	hexDragging         bool
	hexNibbleHas        bool
	hexNibbleHi         byte
	hexViewAddr         uint64
	hexViewRows         int
	hexViewStep         int
	hexViewCellW        int32
	hexViewRowH         int32
	hexMiniRect         gRect
	hexMiniDragging     bool
	hexRelOrigin        uint64
	hexRelOriginActive  bool
	hexJumpStack        []uint64
	hexCellBars         bool
	hexShowLegend       bool
	hexSelLinear        bool
	hexHideMapHighlight bool
	hexContextMapIdx    int
	hexMapHitSpans      []hexMapLabelHit
	hexPillBar          gRect
	hexPillOrig         gRect
	hexPillPtr          gRect
	hexPillLeg          gRect
	hexPillPadZeros     gRect
	hexPillRows         gRect
	hexPillColsDec      gRect
	hexPillColsInc      gRect
	hexPillFind         gRect
	hexPillBin2D        gRect
	hexPillMaps         gRect
	hexPillSelMode      gRect

	// Scrollbars de la tabla 2D dentro de viewRect (coordenadas locales del sub-buffer)
	vSBVisible    bool
	vSBDragging   bool
	vSBRect       gRect
	vSBThumbY1    int32
	vSBThumbY2    int32
	vSBPos        int64
	vSBVis        int64
	vSBTotal      int64
	vSBDragOffset int32

	hSBVisible    bool
	hSBDragging   bool
	hSBRect       gRect
	hSBThumbX1    int32
	hSBThumbX2    int32
	hSBPos        int64
	hSBVis        int64
	hSBTotal      int64
	hSBDragOffset int32
}

var activeFloatViews []*floatViewWindowState
var floatMapCtxDepth int

func rutaPerspectivasBinols() string {
	dir, err := os.UserConfigDir()
	if err != nil || dir == "" {
		dir = "."
	}
	return filepath.Join(dir, "Binols", "perspectives.json")
}

// notificarVistasFlotantes repinta en tiempo real todas las vistas desacopladas multi-monitor.
func (g *guiAppState) notificarVistasFlotantes() {
	if floatMapCtxDepth > 0 {
		return
	}
	foc, _, _ := fnGetFocus.Call()
	focH := syscall.Handle(foc)
	for _, fv := range activeFloatViews {
		if fv != nil && fv.hwnd != 0 {
			if fv.pinnedCharIdx < 0 && g != nil && g.ecu != nil && g.selCharIdx >= 0 && g.selCharIdx < len(g.ecu.Caracteristicas) {
				mc := &g.ecu.Caracteristicas[g.selCharIdx]
				setCtrlText(fv.hwnd, fmt.Sprintf("%s (%s) — Binols %s", mc.Nombre, formatDimsShort(mc.Dims), binols.AppVersion))
			}
			if !fv.inlineActive && focH != fv.edtValor {
				fv.sincronizarBarraEdicion()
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
// para permitir ver y editar 2, 3 o más mapas distintos simultáneamente (K18).
func (g *guiAppState) abrirVistaFlotanteMapa(initialMode int, pinCharIdx int, customRect *[4]int32) {
	cls := utf16Ptr("BinolsFloatViewClass")
	hCur, _, _ := fnLoadCursorW.Call(0, gIDCArrow)
	hIconBig, hIconSm := crearIconosPikachu()
	wc := gWndClassExW{
		cbSize:        uint32(unsafe.Sizeof(gWndClassExW{})),
		style:         0x0008, // CS_DBLCLKS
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
		parent:           g,
		viewMode:         initialMode,
		pinnedCharIdx:    pinCharIdx,
		zoom2D:           1.0,
		hexContextMapIdx: -1,
	}
	// Si abre sobre el mismo mapa activo, heredar cursor inicial del mapa principal
	if g != nil && (pinCharIdx < 0 || pinCharIdx == g.selCharIdx) {
		fv.selRow = g.selRow
		fv.selCol = g.selCol
		fv.selRowStart = g.selRowStart
		fv.selColStart = g.selColStart
	}
	if initialMode == 3 {
		fv.initHexStateIfNeeded()
	}

	style := uint32(gWSOverlappedWindow | gWSClipChildren)
	baseW, baseH := uiClampClientToScreen(uiPx32(1040), uiPx32(580))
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

	mkBtn := func(txt string, x, y, bw, bh int32, id uintptr) syscall.Handle {
		ch, _, _ := fnCreateWindowExW.Call(0,
			uintptr(unsafe.Pointer(utf16Ptr("BUTTON"))),
			uintptr(unsafe.Pointer(utf16Ptr(txt))),
			gWSChild|gWSVisible|gWSTabStop|gBSOwnerDraw,
			uintptr(x), uintptr(y), uintptr(bw), uintptr(bh),
			uintptr(fv.hwnd), id, uintptr(g.hInst), 0)
		fnSendMessageW.Call(ch, gWMSetFont, uintptr(g.fontUI), 1)
		return syscall.Handle(ch)
	}
	mkLbl := func(txt string, font syscall.Handle) syscall.Handle {
		ch, _, _ := fnCreateWindowExW.Call(0,
			uintptr(unsafe.Pointer(utf16Ptr("STATIC"))),
			uintptr(unsafe.Pointer(utf16Ptr(txt))),
			gWSChild|gWSVisible|gSSLeft|0x0200, // SS_CENTERIMAGE
			0, 0, 80, 22,
			uintptr(fv.hwnd), 0, uintptr(g.hInst), 0)
		fnSendMessageW.Call(ch, gWMSetFont, uintptr(font), 1)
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

	// Barra de edición 2D propia (Valor celda + Aplicar + +1% + -1% + Orig + Sel info)
	fv.lblValor = mkLbl(tr("cell_val", "Valor celda:"), g.fontUI)
	edtH, _, _ := fnCreateWindowExW.Call(0,
		uintptr(unsafe.Pointer(utf16Ptr("EDIT"))),
		uintptr(unsafe.Pointer(utf16Ptr(""))),
		gWSChild|gWSVisible|gWSTabStop|gWSBorder|gESAutoHScroll,
		0, 0, 110, 24,
		uintptr(fv.hwnd), idFltEdtValor, uintptr(g.hInst), 0)
	fv.edtValor = syscall.Handle(edtH)
	fnSendMessageW.Call(edtH, gWMSetFont, uintptr(g.fontMono), 1)
	fv.btnAplicar = mkBtn(tr("apply", "Aplicar"), 0, 0, 74, 24, idFltBtnApply)
	fv.btnMasPct = mkBtn("+1%", 0, 0, 44, 24, idFltBtnPlusPct)
	fv.btnMenosPct = mkBtn("-1%", 0, 0, 44, 24, idFltBtnMinusPct)
	fv.btnRestaurar = mkBtn("Orig", 0, 0, 54, 24, idFltBtnOrig)
	fv.lblSelInfo = mkLbl("", g.fontMono)

	// Editor inline directo sobre celdas y ejes X/Y (oculto hasta doble clic / Enter / tecleo)
	inlH, _, _ := fnCreateWindowExW.Call(0,
		uintptr(unsafe.Pointer(utf16Ptr("EDIT"))),
		uintptr(unsafe.Pointer(utf16Ptr(""))),
		uintptr(gWSChild|gESCenter|gESAutoHScroll),
		0, 0, 60, 18,
		uintptr(fv.hwnd), idFltEdtInline, uintptr(g.hInst), 0)
	fv.edtCellInline = syscall.Handle(inlH)
	if inlH != 0 {
		fnSendMessageW.Call(inlH, gWMSetFont, uintptr(g.fontUI), 1)
	}

	fv.relayout()
	fv.sincronizarBarraEdicion()
	fnShowWindow.Call(uintptr(fv.hwnd), gSWShow)
	fnUpdateWindow.Call(uintptr(fv.hwnd))
	fnSetFocus.Call(uintptr(fv.hwnd))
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

func (fv *floatViewWindowState) activeMapDims() (int, int) {
	if fv == nil || fv.parent == nil || fv.parent.ecu == nil {
		return 0, 0
	}
	idx := fv.activeMapIndex()
	if idx < 0 || idx >= len(fv.parent.ecu.Caracteristicas) {
		return 0, 0
	}
	c := &fv.parent.ecu.Caracteristicas[idx]
	rows, cols := 1, 1
	if len(c.Dims) >= 2 && c.Dims[0] > 0 && c.Dims[1] > 0 {
		rows, cols = c.Dims[0], c.Dims[1]
	} else if len(c.Dims) == 1 && c.Dims[0] > 0 {
		rows, cols = 1, c.Dims[0]
	}
	if rows > 64 {
		rows = 64
	}
	if cols > 64 {
		cols = 64
	}
	if fv.parent.viewTranspose && fv.viewMode <= 2 {
		rows, cols = cols, rows
	}
	return rows, cols
}

func (fv *floatViewWindowState) clampSelection() {
	rows, cols := fv.activeMapDims()
	if rows <= 0 || cols <= 0 {
		fv.selRow, fv.selCol, fv.selRowStart, fv.selColStart = 0, 0, 0, 0
		return
	}
	clamp := func(v, maxV int) int {
		if v < 0 {
			return 0
		}
		if v >= maxV {
			return maxV - 1
		}
		return v
	}
	fv.selRow = clamp(fv.selRow, rows)
	fv.selCol = clamp(fv.selCol, cols)
	fv.selRowStart = clamp(fv.selRowStart, rows)
	fv.selColStart = clamp(fv.selColStart, cols)
}

func findFloatViewByHwnd(hwnd syscall.Handle) *floatViewWindowState {
	for _, fv := range activeFloatViews {
		if fv != nil && fv.hwnd == hwnd {
			return fv
		}
	}
	return nil
}

// findFloatViewByDescendant identifica si un HWND (ventana o control hijo EDIT/BUTTON/STATIC)
// pertenece a una ventana flotante activa, para enrutar teclado sin tocar la ventana principal.
func findFloatViewByDescendant(hwnd syscall.Handle) *floatViewWindowState {
	if hwnd == 0 || len(activeFloatViews) == 0 {
		return nil
	}
	for _, fv := range activeFloatViews {
		if fv == nil || fv.hwnd == 0 {
			continue
		}
		if hwnd == fv.hwnd || hwnd == fv.edtValor || hwnd == fv.edtCellInline ||
			hwnd == fv.btn2D || hwnd == fv.btnChart || hwnd == fv.btn3D || hwnd == fv.btnHex ||
			hwnd == fv.btnPin || hwnd == fv.btnSavePer || hwnd == fv.btnLoadPer || hwnd == fv.btnClose ||
			hwnd == fv.btnAplicar || hwnd == fv.btnMasPct || hwnd == fv.btnMenosPct || hwnd == fv.btnRestaurar ||
			hwnd == fv.lblValor || hwnd == fv.lblSelInfo {
			return fv
		}
	}
	return nil
}

// initHexStateIfNeeded inicializa el estado Hexdump independiente de esta ventana flotante
// posicionándolo sobre el mapa fijado (Pin: Locked), la selección Hexdump principal o el mapa activo.
func (fv *floatViewWindowState) initHexStateIfNeeded() {
	if fv == nil || fv.hexInited || fv.parent == nil || fv.parent.img == nil {
		return
	}
	g := fv.parent
	fv.hexInited = true
	fv.hexContextMapIdx = -1
	fv.hexCols = g.hexCols
	fv.hexSelLinear = g.hexSelLinear
	fv.hexHideMapHighlight = g.hexHideMapHighlight
	fv.hexCellBars = g.hexCellBars
	fv.hexShowLegend = g.hexShowLegend

	centered := false
	if fv.pinnedCharIdx >= 0 && g.ecu != nil && fv.pinnedCharIdx < len(g.ecu.Caracteristicas) {
		mc := &g.ecu.Caracteristicas[fv.pinnedCharIdx]
		if mc.Address != nil {
			if off, ok := g.ecu.ResolverDireccion(g.img, *mc.Address); ok {
				fv.withActiveMapState(true, func() {
					g.hexCentrarEnDireccion(off, off)
				})
				centered = true
			}
		}
	}
	if !centered && fv.pinnedCharIdx < 0 && g.hexSelValid {
		fv.hexScrollOff = g.hexScrollOff
		fv.hexPhaseOff = g.hexPhaseOff
		fv.hexSelStart = g.hexSelStart
		fv.hexSelEnd = g.hexSelEnd
		fv.hexSelValid = true
		centered = true
	}
	if !centered && g.ecu != nil && g.selCharIdx >= 0 && g.selCharIdx < len(g.ecu.Caracteristicas) {
		mc := &g.ecu.Caracteristicas[g.selCharIdx]
		if mc.Address != nil {
			if off, ok := g.ecu.ResolverDireccion(g.img, *mc.Address); ok {
				fv.withActiveMapState(true, func() {
					g.hexCentrarEnDireccion(off, off)
				})
				centered = true
			}
		}
	}
	fv.withActiveMapState(true, func() {
		g.hexEnsureSelection()
	})
}

func (fv *floatViewWindowState) clampHexScroll() {
	if fv == nil || fv.parent == nil || fv.parent.img == nil {
		return
	}
	g := fv.parent
	step := g.hexStep()
	var rb uint64
	fv.withActiveMapState(false, func() {
		rb = uint64(g.hexRowBytes(step))
	})
	if rb == 0 {
		rb = 16
	}
	totalBytes := uint64(g.img.TotalBytes())
	visRows := fv.hexViewRows
	if visRows < 1 {
		visRows = 16
	}
	totalRows := (totalBytes + rb - 1) / rb
	maxOffRows := uint64(0)
	if totalRows > uint64(visRows) {
		maxOffRows = totalRows - uint64(visRows)
	}
	maxOff := maxOffRows * rb
	if fv.hexScrollOff > maxOff {
		fv.hexScrollOff = maxOff
	}
	fv.hexScrollOff = (fv.hexScrollOff / rb) * rb
}

// withActiveMapState ejecuta fn en el contexto del mapa, selección, scroll, zoom y estado Hexdump
// de esta ventana flotante sin perder ni corromper el estado de la ventana principal.
func (fv *floatViewWindowState) withActiveMapState(writeBack bool, fn func()) {
	if fv == nil || fv.parent == nil || fn == nil {
		return
	}
	g := fv.parent
	fv.clampSelection()
	if fv.zoom2D < 0.70 || fv.zoom2D > 1.80 {
		fv.zoom2D = 1.0
	}

	// Guardar estado completo de la ventana principal (2D + Hexdump + controles de barra)
	oldCharIdx := g.selCharIdx
	oldTab := g.tabActiva
	oldTri := g.triViewActive
	oldEdtVal := g.edtValor
	oldLblSel := g.lblSelInfo
	oldSelR, oldSelC := g.selRow, g.selCol
	oldSelRS, oldSelCS := g.selRowStart, g.selColStart
	oldMask := g.selMask
	oldRowOff, oldColOff := g.gridRowOff, g.gridColOff
	oldZoom := g.zoom2D
	oldOrigX, oldOrigY := g.gridOriginX, g.gridOriginY
	oldCellW, oldCellH := g.gridCellW, g.gridCellH
	oldRows, oldCols := g.gridRows, g.gridCols
	oldTotR, oldTotC := g.gridTotalR, g.gridTotalC
	oldRowHdrL, oldColHdrT := g.gridRowHdrLeft, g.gridColHdrTop
	oldAxXT, oldAxXB, oldAxYR := g.gridAxisXBandTop, g.gridAxisXBandBot, g.gridAxisYBandR
	oldInlAct, oldInlBox, oldInlKind := g.inlineCellActive, g.inlineBoxRect, g.inlineEditKind
	oldVSBVis, oldVSBRect, oldVSBT1, oldVSBT2 := g.vSBVisible, g.vSBRect, g.vSBThumbY1, g.vSBThumbY2
	oldVSBPos, oldVSBVisN, oldVSBTot, oldVSBDrag := g.vSBPos, g.vSBVis, g.vSBTotal, g.vSBDragging
	oldHSBVis, oldHSBRect, oldHSBT1, oldHSBT2 := g.hSBVisible, g.hSBRect, g.hSBThumbX1, g.hSBThumbX2
	oldHSBPos, oldHSBVisN, oldHSBTot, oldHSBDrag := g.hSBPos, g.hSBVis, g.hSBTotal, g.hSBDragging

	oldHexScroll, oldHexCols, oldHexPhase := g.hexScrollOff, g.hexCols, g.hexPhaseOff
	oldHexSelValid, oldHexSelStart, oldHexSelEnd := g.hexSelValid, g.hexSelStart, g.hexSelEnd
	oldHexDrag, oldHexNibHas, oldHexNibHi := g.hexDragging, g.hexNibbleHas, g.hexNibbleHi
	oldHexViewAddr, oldHexViewRows, oldHexViewStep := g.hexViewAddr, g.hexViewRows, g.hexViewStep
	oldHexViewCellW, oldHexViewRowH := g.hexViewCellW, g.hexViewRowH
	oldHexMiniRect, oldHexMiniDrag := g.hexMiniRect, g.hexMiniDragging
	oldHexRelOrig, oldHexRelAct := g.hexRelOrigin, g.hexRelOriginActive
	oldHexJumpStack := g.hexJumpStack
	oldHexCellBars, oldHexShowLeg := g.hexCellBars, g.hexShowLegend
	oldHexSelLin, oldHexHideMaps, oldHexCtxIdx := g.hexSelLinear, g.hexHideMapHighlight, g.hexContextMapIdx
	oldHexMapSpans := g.hexMapHitSpans
	oldHexPillBar, oldHexPillOrig, oldHexPillPtr, oldHexPillLeg := g.hexPillBar, g.hexPillOrig, g.hexPillPtr, g.hexPillLeg
	oldHexPillPad, oldHexPillRows, oldHexPillDec, oldHexPillInc := g.hexPillPadZeros, g.hexPillRows, g.hexPillColsDec, g.hexPillColsInc
	oldHexPillFind, oldHexPillBin2D, oldHexPillMaps, oldHexPillSel := g.hexPillFind, g.hexPillBin2D, g.hexPillMaps, g.hexPillSelMode

	floatMapCtxDepth++
	defer func() {
		floatMapCtxDepth--
		if writeBack {
			fv.selRow, fv.selCol = g.selRow, g.selCol
			fv.selRowStart, fv.selColStart = g.selRowStart, g.selColStart
			fv.selMask = g.selMask
			fv.gridRowOff, fv.gridColOff = g.gridRowOff, g.gridColOff
			fv.zoom2D = g.zoom2D
			fv.gridOriginX, fv.gridOriginY = g.gridOriginX, g.gridOriginY
			fv.gridCellW, fv.gridCellH = g.gridCellW, g.gridCellH
			fv.gridRows, fv.gridCols = g.gridRows, g.gridCols
			fv.gridTotalR, fv.gridTotalC = g.gridTotalR, g.gridTotalC
			fv.gridRowHdrLeft, fv.gridColHdrTop = g.gridRowHdrLeft, g.gridColHdrTop
			fv.gridAxisXBandTop, fv.gridAxisXBandBot, fv.gridAxisYBandR = g.gridAxisXBandTop, g.gridAxisXBandBot, g.gridAxisYBandR
			fv.vSBVisible, fv.vSBRect, fv.vSBThumbY1, fv.vSBThumbY2 = g.vSBVisible, g.vSBRect, g.vSBThumbY1, g.vSBThumbY2
			fv.vSBPos, fv.vSBVis, fv.vSBTotal = g.vSBPos, g.vSBVis, g.vSBTotal
			fv.hSBVisible, fv.hSBRect, fv.hSBThumbX1, fv.hSBThumbX2 = g.hSBVisible, g.hSBRect, g.hSBThumbX1, g.hSBThumbX2
			fv.hSBPos, fv.hSBVis, fv.hSBTotal = g.hSBPos, g.hSBVis, g.hSBTotal

			fv.hexScrollOff, fv.hexCols, fv.hexPhaseOff = g.hexScrollOff, g.hexCols, g.hexPhaseOff
			fv.hexSelValid, fv.hexSelStart, fv.hexSelEnd = g.hexSelValid, g.hexSelStart, g.hexSelEnd
			fv.hexNibbleHas, fv.hexNibbleHi = g.hexNibbleHas, g.hexNibbleHi
			fv.hexViewAddr, fv.hexViewRows, fv.hexViewStep = g.hexViewAddr, g.hexViewRows, g.hexViewStep
			fv.hexViewCellW, fv.hexViewRowH = g.hexViewCellW, g.hexViewRowH
			fv.hexMiniRect = g.hexMiniRect
			fv.hexRelOrigin, fv.hexRelOriginActive = g.hexRelOrigin, g.hexRelOriginActive
			fv.hexJumpStack = g.hexJumpStack
			fv.hexCellBars, fv.hexShowLegend = g.hexCellBars, g.hexShowLegend
			fv.hexSelLinear, fv.hexHideMapHighlight, fv.hexContextMapIdx = g.hexSelLinear, g.hexHideMapHighlight, g.hexContextMapIdx
			fv.hexMapHitSpans = g.hexMapHitSpans
			fv.hexPillBar, fv.hexPillOrig, fv.hexPillPtr, fv.hexPillLeg = g.hexPillBar, g.hexPillOrig, g.hexPillPtr, g.hexPillLeg
			fv.hexPillPadZeros, fv.hexPillRows, fv.hexPillColsDec, fv.hexPillColsInc = g.hexPillPadZeros, g.hexPillRows, g.hexPillColsDec, g.hexPillColsInc
			fv.hexPillFind, fv.hexPillBin2D, fv.hexPillMaps, fv.hexPillSelMode = g.hexPillFind, g.hexPillBin2D, g.hexPillMaps, g.hexPillSelMode
		}
		g.selCharIdx = oldCharIdx
		g.tabActiva = oldTab
		g.triViewActive = oldTri
		g.edtValor = oldEdtVal
		g.lblSelInfo = oldLblSel
		g.selRow, g.selCol = oldSelR, oldSelC
		g.selRowStart, g.selColStart = oldSelRS, oldSelCS
		g.selMask = oldMask
		g.gridRowOff, g.gridColOff = oldRowOff, oldColOff
		g.zoom2D = oldZoom
		g.gridOriginX, g.gridOriginY = oldOrigX, oldOrigY
		g.gridCellW, g.gridCellH = oldCellW, oldCellH
		g.gridRows, g.gridCols = oldRows, oldCols
		g.gridTotalR, g.gridTotalC = oldTotR, oldTotC
		g.gridRowHdrLeft, g.gridColHdrTop = oldRowHdrL, oldColHdrT
		g.gridAxisXBandTop, g.gridAxisXBandBot, g.gridAxisYBandR = oldAxXT, oldAxXB, oldAxYR
		g.inlineCellActive, g.inlineBoxRect, g.inlineEditKind = oldInlAct, oldInlBox, oldInlKind
		g.vSBVisible, g.vSBRect, g.vSBThumbY1, g.vSBThumbY2 = oldVSBVis, oldVSBRect, oldVSBT1, oldVSBT2
		g.vSBPos, g.vSBVis, g.vSBTotal, g.vSBDragging = oldVSBPos, oldVSBVisN, oldVSBTot, oldVSBDrag
		g.hSBVisible, g.hSBRect, g.hSBThumbX1, g.hSBThumbX2 = oldHSBVis, oldHSBRect, oldHSBT1, oldHSBT2
		g.hSBPos, g.hSBVis, g.hSBTotal, g.hSBDragging = oldHSBPos, oldHSBVisN, oldHSBTot, oldHSBDrag

		g.hexScrollOff, g.hexCols, g.hexPhaseOff = oldHexScroll, oldHexCols, oldHexPhase
		g.hexSelValid, g.hexSelStart, g.hexSelEnd = oldHexSelValid, oldHexSelStart, oldHexSelEnd
		g.hexDragging, g.hexNibbleHas, g.hexNibbleHi = oldHexDrag, oldHexNibHas, oldHexNibHi
		g.hexViewAddr, g.hexViewRows, g.hexViewStep = oldHexViewAddr, oldHexViewRows, oldHexViewStep
		g.hexViewCellW, g.hexViewRowH = oldHexViewCellW, oldHexViewRowH
		g.hexMiniRect, g.hexMiniDragging = oldHexMiniRect, oldHexMiniDrag
		g.hexRelOrigin, g.hexRelOriginActive = oldHexRelOrig, oldHexRelAct
		g.hexJumpStack = oldHexJumpStack
		g.hexCellBars, g.hexShowLegend = oldHexCellBars, oldHexShowLeg
		g.hexSelLinear, g.hexHideMapHighlight, g.hexContextMapIdx = oldHexSelLin, oldHexHideMaps, oldHexCtxIdx
		g.hexMapHitSpans = oldHexMapSpans
		g.hexPillBar, g.hexPillOrig, g.hexPillPtr, g.hexPillLeg = oldHexPillBar, oldHexPillOrig, oldHexPillPtr, oldHexPillLeg
		g.hexPillPadZeros, g.hexPillRows, g.hexPillColsDec, g.hexPillColsInc = oldHexPillPad, oldHexPillRows, oldHexPillDec, oldHexPillInc
		g.hexPillFind, g.hexPillBin2D, g.hexPillMaps, g.hexPillSelMode = oldHexPillFind, oldHexPillBin2D, oldHexPillMaps, oldHexPillSel
	}()

	g.selCharIdx = fv.activeMapIndex()
	g.tabActiva = fv.viewMode
	g.triViewActive = false
	g.edtValor = fv.edtValor
	g.lblSelInfo = fv.lblSelInfo
	g.selRow, g.selCol = fv.selRow, fv.selCol
	g.selRowStart, g.selColStart = fv.selRowStart, fv.selColStart
	g.selMask = fv.selMask
	g.gridRowOff, g.gridColOff = fv.gridRowOff, fv.gridColOff
	g.zoom2D = fv.zoom2D
	g.gridOriginX, g.gridOriginY = fv.gridOriginX, fv.gridOriginY
	g.gridCellW, g.gridCellH = fv.gridCellW, fv.gridCellH
	g.gridRows, g.gridCols = fv.gridRows, fv.gridCols
	g.gridTotalR, g.gridTotalC = fv.gridTotalR, fv.gridTotalC
	g.gridRowHdrLeft, g.gridColHdrTop = fv.gridRowHdrLeft, fv.gridColHdrTop
	g.gridAxisXBandTop, g.gridAxisXBandBot, g.gridAxisYBandR = fv.gridAxisXBandTop, fv.gridAxisXBandBot, fv.gridAxisYBandR
	g.inlineCellActive, g.inlineBoxRect, g.inlineEditKind = fv.inlineActive, fv.inlineLocalBox, fv.inlineKind
	g.vSBVisible, g.vSBRect, g.vSBThumbY1, g.vSBThumbY2 = fv.vSBVisible, fv.vSBRect, fv.vSBThumbY1, fv.vSBThumbY2
	g.vSBPos, g.vSBVis, g.vSBTotal, g.vSBDragging = fv.vSBPos, fv.vSBVis, fv.vSBTotal, fv.vSBDragging
	g.hSBVisible, g.hSBRect, g.hSBThumbX1, g.hSBThumbX2 = fv.hSBVisible, fv.hSBRect, fv.hSBThumbX1, fv.hSBThumbX2
	g.hSBPos, g.hSBVis, g.hSBTotal, g.hSBDragging = fv.hSBPos, fv.hSBVis, fv.hSBTotal, fv.hSBDragging

	g.hexScrollOff, g.hexCols, g.hexPhaseOff = fv.hexScrollOff, fv.hexCols, fv.hexPhaseOff
	g.hexSelValid, g.hexSelStart, g.hexSelEnd = fv.hexSelValid, fv.hexSelStart, fv.hexSelEnd
	g.hexDragging, g.hexNibbleHas, g.hexNibbleHi = fv.hexDragging, fv.hexNibbleHas, fv.hexNibbleHi
	g.hexViewAddr, g.hexViewRows, g.hexViewStep = fv.hexViewAddr, fv.hexViewRows, fv.hexViewStep
	g.hexViewCellW, g.hexViewRowH = fv.hexViewCellW, fv.hexViewRowH
	g.hexMiniRect, g.hexMiniDragging = fv.hexMiniRect, fv.hexMiniDragging
	g.hexRelOrigin, g.hexRelOriginActive = fv.hexRelOrigin, fv.hexRelOriginActive
	g.hexJumpStack = fv.hexJumpStack
	g.hexCellBars, g.hexShowLegend = fv.hexCellBars, fv.hexShowLegend
	g.hexSelLinear, g.hexHideMapHighlight, g.hexContextMapIdx = fv.hexSelLinear, fv.hexHideMapHighlight, fv.hexContextMapIdx
	g.hexMapHitSpans = fv.hexMapHitSpans
	g.hexPillBar, g.hexPillOrig, g.hexPillPtr, g.hexPillLeg = fv.hexPillBar, fv.hexPillOrig, fv.hexPillPtr, fv.hexPillLeg
	g.hexPillPadZeros, g.hexPillRows, g.hexPillColsDec, g.hexPillColsInc = fv.hexPillPadZeros, fv.hexPillRows, fv.hexPillColsDec, fv.hexPillColsInc
	g.hexPillFind, g.hexPillBin2D, g.hexPillMaps, g.hexPillSelMode = fv.hexPillFind, fv.hexPillBin2D, fv.hexPillMaps, fv.hexPillSelMode

	fn()
}

func (fv *floatViewWindowState) sincronizarBarraEdicion() {
	if fv == nil || fv.parent == nil || fv.edtValor == 0 {
		return
	}
	if fv.viewMode == 3 {
		fv.initHexStateIfNeeded()
	}
	var valTxt, selTxt string
	fv.withActiveMapState(fv.viewMode == 3, func() {
		g := fv.parent
		if fv.viewMode == 3 {
			if g.hexEnsureSelection() {
				step := g.hexStep()
				if val, ok := g.hexReadDisplayCell(g.hexSelEnd, step); ok {
					valTxt = g.hexFormatValue(val, step)
				}
			}
		} else {
			addr, c, ok := g.offsetCeldaSeleccionada()
			if ok && g.img != nil {
				sz := c.Format.Tamano()
				var v binols.Valor
				var err error
				if g.viewOrigPreview && len(g.imgOrig) > 0 {
					base := g.hexOriginAddr()
					if addr >= base {
						if origSlice, okS := g.origSliceAt(int(addr-base), sz); okS {
							tmpImg := &binols.MemoryImage{Segmentos: []binols.Segmento{{Inicio: 0, Bytes: origSlice}}}
							v, err = binols.LeerValor(tmpImg, 0, c.Format, c.ByteOrder, sz)
						} else {
							v, err = binols.LeerValor(g.img, addr, c.Format, c.ByteOrder, sz)
						}
					} else {
						v, err = binols.LeerValor(g.img, addr, c.Format, c.ByteOrder, sz)
					}
				} else {
					v, err = binols.LeerValor(g.img, addr, c.Format, c.ByteOrder, sz)
				}
				if err == nil {
					if cm, usePhys := g.compuMethodActivo(c); usePhys {
						var rawF float64
						if v.Kind == binols.ValorReal {
							rawF = v.Real
						} else {
							rawF = float64(v.Entero)
						}
						valTxt = cm.FormatearFisico(cm.AValorFisico(rawF))
					} else {
						valTxt = v.String()
					}
				}
			}
		}
		selTxt = g.textoIndicadorSeleccion()
	})
	setCtrlText(fv.edtValor, valTxt)
	if fv.lblSelInfo != 0 {
		setCtrlText(fv.lblSelInfo, selTxt)
		fnInvalidateRect.Call(uintptr(fv.lblSelInfo), 0, 1)
	}
}

// finalizarCambioMapa propaga cualquier edición realizada desde esta ventana separada
// a la ventana principal, al panel de diferencias y a todas las ventanas flotantes abiertas.
func (fv *floatViewWindowState) finalizarCambioMapa() {
	if fv == nil || fv.parent == nil {
		return
	}
	g := fv.parent
	fv.sincronizarBarraEdicion()
	g.sincronizarValorCeldaSeleccionada()
	if g.canvas != 0 {
		fnInvalidateRect.Call(uintptr(g.canvas), 0, 0)
	}
	if g.diffPanelVisible {
		g.recalcularListaDiferencias()
	}
	g.notificarVistasFlotantes()
}

func (fv *floatViewWindowState) aplicarValorTexto(rawStr string) {
	if fv == nil || fv.parent == nil || fv.parent.img == nil {
		return
	}
	if fv.viewMode == 3 {
		fv.initHexStateIfNeeded()
	}
	fv.withActiveMapState(true, func() {
		if fv.viewMode == 3 {
			fv.parent.hexAplicarValorEditado(rawStr)
		} else {
			fv.parent.aplicarValorEditadoTexto(rawStr)
		}
	})
	fv.statusText = fv.parent.statusMsg
	fv.finalizarCambioMapa()
}

func (fv *floatViewWindowState) aplicarAjustePct(pct float64) {
	if fv == nil || fv.parent == nil || fv.parent.img == nil {
		return
	}
	if fv.viewMode == 3 {
		fv.initHexStateIfNeeded()
	}
	fv.withActiveMapState(true, func() {
		fv.parent.aplicarAjustePct(pct)
	})
	fv.statusText = fv.parent.statusMsg
	fv.finalizarCambioMapa()
}

func (fv *floatViewWindowState) aplicarDeltaEntero(delta int64) {
	if fv == nil || fv.parent == nil || fv.parent.img == nil || delta == 0 {
		return
	}
	if fv.viewMode == 3 {
		fv.initHexStateIfNeeded()
	}
	fv.withActiveMapState(true, func() {
		fv.parent.aplicarDeltaEntero(delta)
	})
	fv.statusText = fv.parent.statusMsg
	fv.finalizarCambioMapa()
}

func (fv *floatViewWindowState) restaurarOriginal() {
	if fv == nil || fv.parent == nil || fv.parent.img == nil {
		return
	}
	if fv.viewMode == 3 {
		fv.initHexStateIfNeeded()
	}
	fv.withActiveMapState(true, func() {
		fv.parent.restaurarValorOriginal()
	})
	fv.statusText = fv.parent.statusMsg
	fv.finalizarCambioMapa()
}

func (fv *floatViewWindowState) revertirMapaCompleto() {
	if fv == nil || fv.parent == nil || fv.parent.img == nil {
		return
	}
	fv.withActiveMapState(true, func() {
		fv.parent.restaurarMapaCompletoOriginal()
	})
	fv.statusText = fv.parent.statusMsg
	fv.finalizarCambioMapa()
}

func (fv *floatViewWindowState) seleccionarTodo() {
	if fv == nil || fv.parent == nil {
		return
	}
	fv.withActiveMapState(true, func() {
		fv.parent.limpiarMascaraSeleccion()
		fv.parent.seleccionarTodoMapaGUI()
	})
	fv.statusText = fv.parent.statusMsg
	fv.sincronizarBarraEdicion()
	if fv.hwnd != 0 {
		fnInvalidateRect.Call(uintptr(fv.hwnd), 0, 0)
	}
}

func (fv *floatViewWindowState) copiarDireccion() {
	if fv == nil || fv.parent == nil || fv.parent.img == nil {
		return
	}
	fv.withActiveMapState(false, func() {
		fv.parent.copiarDireccionActualGUI()
	})
	fv.statusText = fv.parent.statusMsg
	if fv.hwnd != 0 {
		fnInvalidateRect.Call(uintptr(fv.hwnd), 0, 0)
	}
}

func (fv *floatViewWindowState) copiarSeleccion() {
	if fv == nil || fv.parent == nil {
		return
	}
	fv.withActiveMapState(false, func() {
		fv.parent.copiarSeleccionGUI()
	})
	fv.statusText = fv.parent.statusMsg
	if fv.hwnd != 0 {
		fnInvalidateRect.Call(uintptr(fv.hwnd), 0, 0)
	}
}

func (fv *floatViewWindowState) pegarPortapapeles() {
	if fv == nil || fv.parent == nil || fv.parent.img == nil {
		return
	}
	fv.withActiveMapState(true, func() {
		fv.parent.pegarDesdePortapapelesGUI()
	})
	fv.statusText = fv.parent.statusMsg
	fv.finalizarCambioMapa()
}

func (fv *floatViewWindowState) suavizarSeleccion() {
	if fv == nil || fv.parent == nil || fv.parent.img == nil {
		return
	}
	fv.withActiveMapState(true, func() {
		fv.parent.aplicarSuavizadoConOpciones(smoothOptions{StrengthPct: 50, UseAxisWeights: true})
	})
	fv.statusText = fv.parent.statusMsg
	fv.finalizarCambioMapa()
}

func (fv *floatViewWindowState) interpolarSeleccion() {
	if fv == nil || fv.parent == nil || fv.parent.img == nil {
		return
	}
	fv.withActiveMapState(true, func() {
		fv.parent.aplicarInterpolacionConOpciones(interpOptions{
			BlendPct:       100,
			Method:         0,
			Direction:      2,
			UseAxisWeights: true,
		})
	})
	fv.statusText = fv.parent.statusMsg
	fv.finalizarCambioMapa()
}

func (fv *floatViewWindowState) asegurarCeldaVisible() {
	if fv.gridRows > 0 {
		if fv.selRow < fv.gridRowOff {
			fv.gridRowOff = fv.selRow
		} else if fv.selRow >= fv.gridRowOff+fv.gridRows {
			fv.gridRowOff = fv.selRow - fv.gridRows + 1
		}
		maxR := fv.gridTotalR - fv.gridRows
		if maxR < 0 {
			maxR = 0
		}
		if fv.gridRowOff > maxR {
			fv.gridRowOff = maxR
		}
		if fv.gridRowOff < 0 {
			fv.gridRowOff = 0
		}
	}
	if fv.gridCols > 0 {
		if fv.selCol < fv.gridColOff {
			fv.gridColOff = fv.selCol
		} else if fv.selCol >= fv.gridColOff+fv.gridCols {
			fv.gridColOff = fv.selCol - fv.gridCols + 1
		}
		maxC := fv.gridTotalC - fv.gridCols
		if maxC < 0 {
			maxC = 0
		}
		if fv.gridColOff > maxC {
			fv.gridColOff = maxC
		}
		if fv.gridColOff < 0 {
			fv.gridColOff = 0
		}
	}
}

func (fv *floatViewWindowState) posicionarEditorInline(boxLocal gRect, font syscall.Handle, fontH int32) {
	if fv == nil || fv.edtCellInline == 0 {
		return
	}
	txt := strings.TrimSpace(getCtrlText(fv.edtCellInline))
	minW := int32(len(txt)*8 + 16)
	if minW < 54 {
		minW = 54
	}
	vw := fv.viewRect.Right - fv.viewRect.Left
	if boxLocal.Right-boxLocal.Left < minW {
		cx := (boxLocal.Left + boxLocal.Right) / 2
		boxLocal.Left = cx - minW/2
		boxLocal.Right = boxLocal.Left + minW
		if boxLocal.Left < 4 {
			boxLocal.Right += 4 - boxLocal.Left
			boxLocal.Left = 4
		}
		if vw > 16 && boxLocal.Right > vw-4 {
			shift := boxLocal.Right - (vw - 4)
			boxLocal.Left -= shift
			boxLocal.Right -= shift
			if boxLocal.Left < 4 {
				boxLocal.Left = 4
			}
		}
	}
	fv.inlineLocalBox = boxLocal
	boxHwnd := gRect{
		Left:   fv.viewRect.Left + boxLocal.Left,
		Top:    fv.viewRect.Top + boxLocal.Top,
		Right:  fv.viewRect.Left + boxLocal.Right,
		Bottom: fv.viewRect.Top + boxLocal.Bottom,
	}
	boxW := boxHwnd.Right - boxHwnd.Left
	boxH := boxHwnd.Bottom - boxHwnd.Top
	ew := boxW - 4
	if ew < 24 {
		ew = boxW - 2
	}
	eh := fontH + 2
	if eh > boxH-4 {
		eh = boxH - 4
	}
	if eh < 14 {
		eh = 14
	}
	ex := boxHwnd.Left + (boxW-ew)/2
	ey := boxHwnd.Top + (boxH-eh)/2
	if font != 0 {
		fnSendMessageW.Call(uintptr(fv.edtCellInline), gWMSetFont, uintptr(font), 0)
	}
	fnSendMessageW.Call(uintptr(fv.edtCellInline), 0x00D3, 3, 0) // EM_SETMARGINS = 0
	fnMoveWindow.Call(uintptr(fv.edtCellInline), uintptr(ex), uintptr(ey), uintptr(ew), uintptr(eh), 1)
	fnShowWindow.Call(uintptr(fv.edtCellInline), gSWShow)
	if fv.hwnd != 0 {
		fnInvalidateRect.Call(uintptr(fv.hwnd), 0, 0)
		fnUpdateWindow.Call(uintptr(fv.hwnd))
	}
	fnInvalidateRect.Call(uintptr(fv.edtCellInline), 0, 1)
	fnSetFocus.Call(uintptr(fv.edtCellInline))
	fnSendMessageW.Call(uintptr(fv.edtCellInline), gEMSetSel, 0, ^uintptr(0))
}

func (fv *floatViewWindowState) abrirEdicionInlineCelda(r, c int, preserveMulti bool, prefijo string) bool {
	if fv == nil || fv.edtCellInline == 0 || fv.parent == nil || fv.parent.ecu == nil || fv.parent.img == nil {
		return false
	}
	if fv.viewMode != 0 || fv.gridCellW <= 0 || fv.gridCellH <= 0 {
		return false
	}
	if r < 0 || r >= fv.gridTotalR || c < 0 || c >= fv.gridTotalC {
		return false
	}
	inMulti := false
	fv.withActiveMapState(false, func() {
		g := fv.parent
		r0, c0, r1, c1 := g.rango2DSeleccionado()
		hasMulti := g.tieneMascaraSeleccion() || r1 > r0 || c1 > c0
		inMulti = preserveMulti && hasMulti && g.celdaEnSeleccion2D(r, c)
	})
	if !inMulti {
		fv.selMask = nil
		fv.selRow = r
		fv.selCol = c
		fv.selRowStart = r
		fv.selColStart = c
	} else {
		fv.selRow = r
		fv.selCol = c
	}
	fv.asegurarCeldaVisible()
	fv.sincronizarBarraEdicion()

	visR := r - fv.gridRowOff
	visC := c - fv.gridColOff
	if visR < 0 || visR >= fv.gridRows || visC < 0 || visC >= fv.gridCols {
		return false
	}
	cx := fv.gridOriginX + int32(visC)*fv.gridCellW
	cy := fv.gridOriginY + int32(visR)*fv.gridCellH
	box := gRect{
		Left:   cx + 1,
		Top:    cy + 1,
		Right:  cx + fv.gridCellW - 2,
		Bottom: cy + fv.gridCellH - 2,
	}
	if box.Right-box.Left < uiPx32(34) {
		box.Right = box.Left + uiPx32(34)
	}
	if box.Bottom-box.Top < uiPx32(20) {
		box.Bottom = box.Top + uiPx32(20)
	}

	valTxt := strings.TrimSpace(getCtrlText(fv.edtValor))
	if prefijo != "" {
		valTxt = prefijo
	}
	setCtrlText(fv.edtCellInline, valTxt)
	fv.inlineKind = 0
	fv.inlineIdx = 0
	fv.inlineRow = r
	fv.inlineCol = c
	fv.inlineActive = true

	fv.posicionarEditorInline(box, fv.parent.fontUI, uiPx32(14))
	if prefijo != "" {
		n := len([]rune(prefijo))
		fnSendMessageW.Call(uintptr(fv.edtCellInline), gEMSetSel, uintptr(n), uintptr(n))
	}
	return true
}

func (fv *floatViewWindowState) abrirEdicionInlineEje(displayIsY bool, dispIdx int) bool {
	if fv == nil || fv.edtCellInline == 0 || fv.parent == nil || fv.parent.ecu == nil || fv.parent.img == nil {
		return false
	}
	if fv.viewMode != 0 || fv.gridCellW <= 0 || fv.gridCellH <= 0 {
		return false
	}
	mapIdx := fv.activeMapIndex()
	if mapIdx < 0 || mapIdx >= len(fv.parent.ecu.Caracteristicas) {
		return false
	}
	var d mapGridData
	fv.withActiveMapState(false, func() {
		d = fv.parent.cargarDatosMapaPorIndice(mapIdx)
	})
	if d.filas <= 0 || d.cols <= 0 {
		return false
	}

	var box gRect
	var valTxt string
	if !displayIsY {
		if dispIdx < 0 || dispIdx >= d.cols {
			return false
		}
		vc := dispIdx - fv.gridColOff
		if vc < 0 || vc >= fv.gridCols {
			return false
		}
		x := fv.gridOriginX + int32(vc)*fv.gridCellW
		box = gRect{
			Left:   x + 1,
			Top:    fv.gridColHdrTop - 1,
			Right:  x + fv.gridCellW - 2,
			Bottom: fv.gridColHdrTop + 19,
		}
		if d.tieneAxisX && dispIdx < len(d.axisX) {
			valTxt = formatAxisVal(d.axisX[dispIdx])
		} else {
			valTxt = strconv.Itoa(dispIdx)
		}
	} else {
		if d.filas < 2 || dispIdx < 0 || dispIdx >= d.filas {
			return false
		}
		vr := dispIdx - fv.gridRowOff
		if vr < 0 || vr >= fv.gridRows {
			return false
		}
		y := fv.gridOriginY + int32(vr)*fv.gridCellH
		box = gRect{
			Left:   fv.gridRowHdrLeft,
			Top:    y + 1,
			Right:  fv.gridOriginX - 3,
			Bottom: y + fv.gridCellH - 2,
		}
		if d.tieneAxisY && dispIdx < len(d.axisY) {
			valTxt = formatAxisVal(d.axisY[dispIdx])
		} else {
			valTxt = strconv.Itoa(dispIdx)
		}
	}

	modelIsY := displayIsY
	if fv.parent.viewTranspose {
		modelIsY = !displayIsY
	}
	setCtrlText(fv.edtCellInline, valTxt)
	if modelIsY {
		fv.inlineKind = 2
	} else {
		fv.inlineKind = 1
	}
	fv.inlineIdx = dispIdx
	fv.inlineActive = true
	fv.posicionarEditorInline(box, fv.parent.fontMono, uiPx32(13))
	return true
}

func (fv *floatViewWindowState) abrirEdicionInlineHex(prefijo string) bool {
	if fv == nil || fv.parent == nil || fv.parent.img == nil || fv.viewMode != 3 {
		return false
	}
	fv.initHexStateIfNeeded()
	okSel := false
	var curAddr uint64
	fv.withActiveMapState(true, func() {
		if fv.parent.hexEnsureSelection() {
			okSel = true
			curAddr = fv.parent.hexSelEnd
		}
	})
	if !okSel {
		return false
	}
	return fv.abrirEdicionInlineHexEn(curAddr, prefijo)
}

func (fv *floatViewWindowState) abrirEdicionInlineHexEn(targetAddr uint64, prefijo string) bool {
	if fv == nil || fv.edtCellInline == 0 || fv.parent == nil || fv.parent.img == nil || fv.viewMode != 3 {
		return false
	}
	fv.initHexStateIfNeeded()
	var box gRect
	var valTxt string
	okOpen := false
	fv.withActiveMapState(true, func() {
		g := fv.parent
		if !g.hexEnsureSelection() {
			return
		}
		step := g.hexStep()
		targetAddr = g.hexAlignAddr(targetAddr, step)
		if !g.hexAddrReadable(targetAddr, step) {
			targetAddr = g.hexSelEnd
		}
		perRow := g.hexColsPerRow(step)
		rowBytes := uint64(perRow * step)
		if rowBytes == 0 {
			return
		}
		origin := g.hexOriginAddr() + uint64(g.hexPhaseOff)
		visRows := g.hexViewRows
		if visRows < 1 {
			visRows = 16
		}
		top := g.hexTopAddr()
		visEnd := top + uint64(visRows)*rowBytes
		if targetAddr < top && targetAddr >= origin {
			g.hexScrollOff = ((targetAddr - origin) / rowBytes) * rowBytes
			top = g.hexTopAddr()
			g.hexViewAddr = top
		} else if targetAddr >= visEnd && targetAddr >= origin {
			rowIdx := (targetAddr - origin) / rowBytes
			if rowIdx >= uint64(visRows) {
				g.hexScrollOff = (rowIdx - uint64(visRows) + 1) * rowBytes
				top = g.hexTopAddr()
				g.hexViewAddr = top
			}
		}
		if targetAddr < top {
			return
		}
		rel := targetAddr - top
		visRow := int(rel / rowBytes)
		visCol := int((rel % rowBytes) / uint64(step))
		if visRow < 0 || visRow >= visRows || visCol < 0 || visCol >= perRow {
			return
		}
		rowH := g.hexEffectiveRowH()
		cellW := g.hexCellWidth(step)
		cx := g.hexCellX(visCol, step)
		cy := uiHexTopY() + int32(visRow)*rowH
		box = gRect{
			Left:   cx - 1,
			Top:    cy + 1,
			Right:  cx + cellW - 1,
			Bottom: cy + rowH - 1,
		}
		if box.Right-box.Left < uiPx32(48) {
			box.Right = box.Left + uiPx32(48)
		}
		if box.Bottom-box.Top < uiPx32(20) {
			box.Bottom = box.Top + uiPx32(20)
		}
		valTxt = prefijo
		if valTxt == "" {
			if v, okV := g.hexReadCell(targetAddr, step); okV {
				valTxt = g.hexFormatValue(v, step)
			}
		}
		g.hexNibbleHas = false
		okOpen = true
	})
	if !okOpen {
		return false
	}
	setCtrlText(fv.edtCellInline, valTxt)
	fv.inlineKind = 3
	fv.inlineIdx = 0
	fv.inlineActive = true
	fv.posicionarEditorInline(box, fv.parent.fontMono, uiPx32(13))
	if prefijo != "" {
		n := len([]rune(prefijo))
		fnSendMessageW.Call(uintptr(fv.edtCellInline), gEMSetSel, uintptr(n), uintptr(n))
	}
	return true
}

func (fv *floatViewWindowState) confirmarEdicionInline() {
	if fv == nil || !fv.inlineActive {
		return
	}
	kind := fv.inlineKind
	axIdx := fv.inlineIdx
	row, col := fv.inlineRow, fv.inlineCol
	txt := strings.TrimSpace(getCtrlText(fv.edtCellInline))
	fv.inlineActive = false
	fv.inlineLocalBox = gRect{}
	if fv.edtCellInline != 0 {
		fnShowWindow.Call(uintptr(fv.edtCellInline), gSWHide)
	}
	if txt != "" {
		if kind == 1 || kind == 2 {
			fv.withActiveMapState(true, func() {
				fv.parent.aplicarValorEjeInline(kind == 2, axIdx, txt)
			})
			fv.statusText = fv.parent.statusMsg
			fv.finalizarCambioMapa()
		} else if kind == 3 {
			fv.aplicarValorTexto(txt)
		} else {
			keepMulti := false
			fv.withActiveMapState(false, func() {
				g := fv.parent
				r0, c0, r1, c1 := g.rango2DSeleccionado()
				hasMulti := g.tieneMascaraSeleccion() || r1 > r0 || c1 > c0
				keepMulti = hasMulti && g.celdaEnSeleccion2D(row, col)
			})
			if !keepMulti {
				fv.selMask = nil
				fv.selRow = row
				fv.selCol = col
				fv.selRowStart = row
				fv.selColStart = col
			}
			fv.aplicarValorTexto(txt)
		}
	}
	if fv.hwnd != 0 {
		fnSetFocus.Call(uintptr(fv.hwnd))
		fnInvalidateRect.Call(uintptr(fv.hwnd), 0, 0)
	}
}

func (fv *floatViewWindowState) cancelarEdicionInline() {
	if fv == nil || !fv.inlineActive {
		return
	}
	fv.inlineActive = false
	fv.inlineLocalBox = gRect{}
	if fv.edtCellInline != 0 {
		fnShowWindow.Call(uintptr(fv.edtCellInline), gSWHide)
	}
	if fv.hwnd != 0 {
		fnSetFocus.Call(uintptr(fv.hwnd))
		fnInvalidateRect.Call(uintptr(fv.hwnd), 0, 0)
	}
}

func (fv *floatViewWindowState) mostrarMenuContextual(clientX, clientY int32) {
	if fv == nil || fv.parent == nil || fv.parent.img == nil || fv.viewMode != 0 {
		return
	}
	var items []darkMenuItem
	add := func(id uintptr, lbl, sc string) {
		items = append(items, darkMenuItem{id: id, label: lbl, shortcut: sc})
	}
	sep := func() {
		items = append(items, darkMenuItem{isSep: true})
	}
	add(idMenuCopiar, tr("m_copy", "Copiar"), "Ctrl+C")
	add(idMenuPegar, tr("m_paste", "Pegar"), "Ctrl+V")
	add(idMenuSelTodo, tr("m_sel_all", "Seleccionar todo"), "Ctrl+A")
	sep()
	add(idMenuDeltaMas, tr("m_inc1", "Incrementar (+1)"), "+")
	add(idMenuDeltaMenos, tr("m_dec1", "Decrementar (-1)"), "-")
	add(idMenuMasPct, "+1%", "Shift++")
	add(idMenuMenosPct, "-1%", "Shift+-")
	add(idMenuSmooth, tr("m_smooth", "Suavizar (Gaussiano)"), "")
	add(idMenuInterpolate, tr("m_interp", "Interpolar (2D/1D)"), "")
	sep()
	add(idMenuRestaurar, tr("restore_orig", "Restaurar original (Orig)"), "Del")
	add(idMenuRevertMap, tr("revert_map_orig", "Revertir mapa completo (Orig)"), "")

	pt := gPoint{X: clientX, Y: clientY}
	fnClientToScreen.Call(uintptr(fv.hwnd), uintptr(unsafe.Pointer(&pt)))
	cerrarPopupOscuro()
	fv.parent.mostrarPopupOscuroCoreTarget(fv.hwnd, 0, 0, pt.X, pt.Y, pt.Y, items)
}

func (fv *floatViewWindowState) mostrarMenuContextualHex(clientX, clientY int32) {
	if fv == nil || fv.parent == nil || fv.parent.img == nil || fv.viewMode != 3 {
		return
	}
	var items []darkMenuItem
	add := func(id uintptr, lbl, sc string) {
		items = append(items, darkMenuItem{id: id, label: lbl, shortcut: sc})
	}
	sep := func() {
		items = append(items, darkMenuItem{isSep: true})
	}
	if fv.hexContextMapIdx >= 0 && fv.parent.ecu != nil && fv.hexContextMapIdx < len(fv.parent.ecu.Caracteristicas) {
		add(idMenuHexOpenMap2D, tr("ctx_hex_open_2d", "Open map in 2D Table"), "")
		add(idMenuHexOpenMapPin, tr("ctx_hex_open_pin", "Open map in floating window (Pin)"), "")
		sep()
	}
	add(idMenuCopiar, tr("m_copy", "Copiar"), "Ctrl+C")
	add(idMenuPegar, tr("m_paste", "Pegar"), "Ctrl+V")
	add(idMenuCopiarDir, tr("m_copy_addr", "Copiar dirección"), "")
	sep()
	if fv.hexSelLinear {
		add(idMenuHexToggleSelMode, tr("ctx_hex_sel_block", "Selection mode: Block (rows×cols)"), "")
	} else {
		add(idMenuHexToggleSelMode, tr("ctx_hex_sel_linear", "Selection mode: Linear (stream)"), "")
	}
	add(idMenuHexRelOrig, tr("m_hex_rel_orig", "Hexdump: Origen relativo"), "Ctrl+J")
	add(idMenuHexJumpPtr, tr("m_hex_jump_ptr", "Hexdump: Saltar puntero"), "J")
	add(idMenuHexCellBars, tr("m_hex_bars", "Hexdump: Bargraph por celda"), "B")
	add(idMenuHexLegend, tr("m_hex_legend", "Hexdump: Leyenda minimapa (8 cat.)"), "L")
	sep()
	add(idMenuDeltaMas, tr("m_inc1", "Incrementar (+1)"), "+")
	add(idMenuDeltaMenos, tr("m_dec1", "Decrementar (-1)"), "-")
	add(idMenuMasPct, "+1%", "Shift++")
	add(idMenuMenosPct, "-1%", "Shift+-")
	add(idMenuRestaurar, tr("restore_orig", "Restaurar original (Orig)"), "Del")

	pt := gPoint{X: clientX, Y: clientY}
	fnClientToScreen.Call(uintptr(fv.hwnd), uintptr(unsafe.Pointer(&pt)))
	cerrarPopupOscuro()
	fv.parent.mostrarPopupOscuroCoreTarget(fv.hwnd, 0, 0, pt.X, pt.Y, pt.Y, items)
}

func (fv *floatViewWindowState) posVerticalDesdeThumbY(thumbTop int32) int64 {
	trackH := (fv.vSBRect.Bottom - fv.vSBRect.Top) - 4
	thumbH := fv.vSBThumbY2 - fv.vSBThumbY1
	avail := trackH - thumbH
	maxPos := fv.vSBTotal - fv.vSBVis
	if avail <= 0 || maxPos <= 0 {
		return 0
	}
	rel := thumbTop - (fv.vSBRect.Top + 2)
	if rel <= 0 {
		return 0
	}
	if rel >= avail {
		return maxPos
	}
	return int64(float64(rel)/float64(avail)*float64(maxPos) + 0.5)
}

func (fv *floatViewWindowState) posHorizontalDesdeThumbX(thumbLeft int32) int64 {
	trackW := (fv.hSBRect.Right - fv.hSBRect.Left) - 4
	thumbW := fv.hSBThumbX2 - fv.hSBThumbX1
	avail := trackW - thumbW
	maxPos := fv.hSBTotal - fv.hSBVis
	if avail <= 0 || maxPos <= 0 {
		return 0
	}
	rel := thumbLeft - (fv.hSBRect.Left + 2)
	if rel <= 0 {
		return 0
	}
	if rel >= avail {
		return maxPos
	}
	return int64(float64(rel)/float64(avail)*float64(maxPos) + 0.5)
}

func (fv *floatViewWindowState) clampGridScroll() {
	if fv.gridRows > 0 {
		maxR := fv.gridTotalR - fv.gridRows
		if maxR < 0 {
			maxR = 0
		}
		if fv.gridRowOff > maxR {
			fv.gridRowOff = maxR
		}
		if fv.gridRowOff < 0 {
			fv.gridRowOff = 0
		}
	}
	if fv.gridCols > 0 {
		maxC := fv.gridTotalC - fv.gridCols
		if maxC < 0 {
			maxC = 0
		}
		if fv.gridColOff > maxC {
			fv.gridColOff = maxC
		}
		if fv.gridColOff < 0 {
			fv.gridColOff = 0
		}
	}
}

// manejarTecla procesa los atajos y edición por teclado cuando esta ventana flotante tiene foco.
func (fv *floatViewWindowState) manejarTecla(vk uintptr, ctrlDown, shiftDown, altDown bool, msgHwnd syscall.Handle) bool {
	if fv == nil || fv.parent == nil {
		return false
	}
	// 1. Editor inline activo en esta ventana flotante
	if fv.inlineActive {
		if vk == gVKEscape {
			fv.cancelarEdicionInline()
			return true
		}
		if vk == gVKReturn {
			fv.confirmarEdicionInline()
			return true
		}
		if vk == 0x09 && fv.inlineKind == 3 { // Tab / Shift+Tab avanza celda en Hexdump
			fv.confirmarEdicionInline()
			st := int64(fv.parent.hexStep())
			if shiftDown {
				st = -st
			}
			moved := false
			fv.withActiveMapState(true, func() {
				moved = fv.parent.hexMoverSeleccion(st, false)
			})
			if moved {
				fv.sincronizarBarraEdicion()
				fv.abrirEdicionInlineHex("")
			}
			return true
		}
		if vk == 0x09 && fv.inlineKind == 0 { // Tab / Shift+Tab
			nr, nc := fv.inlineRow, fv.inlineCol
			fv.confirmarEdicionInline()
			if fv.gridTotalR > 0 && fv.gridTotalC > 0 {
				if shiftDown {
					nc--
					if nc < 0 {
						nc = fv.gridTotalC - 1
						nr--
					}
				} else {
					nc++
					if nc >= fv.gridTotalC {
						nc = 0
						nr++
					}
				}
				if nr >= 0 && nr < fv.gridTotalR {
					fv.abrirEdicionInlineCelda(nr, nc, false, "")
				}
			}
			return true
		}
		return false
	}

	// 2. Caja de edición superior de la ventana flotante (fv.edtValor)
	if fv.edtValor != 0 && msgHwnd == fv.edtValor {
		if vk == gVKReturn {
			fv.aplicarValorTexto(getCtrlText(fv.edtValor))
			fnSetFocus.Call(uintptr(fv.hwnd))
			return true
		}
		if vk == gVKEscape {
			fv.sincronizarBarraEdicion()
			fnSetFocus.Call(uintptr(fv.hwnd))
			return true
		}
		if ctrlDown && (vk == 'A' || vk == 'a') {
			fnSendMessageW.Call(uintptr(fv.edtValor), gEMSetSel, 0, ^uintptr(0))
			return true
		}
		return false
	}

	if vk == gVKEscape && activeDarkMenu != nil && activeDarkMenu.hwnd != 0 {
		cerrarPopupOscuro()
		return true
	}

	// 3. Atajos Ctrl+* en la ventana flotante
	if ctrlDown {
		switch vk {
		case 'Z':
			fv.parent.deshacer()
			return true
		case 'Y':
			fv.parent.rehacer()
			return true
		case 'S':
			fv.parent.guardarBinario()
			return true
		case 'C':
			if fv.viewMode == 0 || fv.viewMode == 3 {
				fv.copiarSeleccion()
				return true
			}
		case 'V':
			if fv.viewMode == 0 || fv.viewMode == 3 {
				fv.pegarPortapapeles()
				return true
			}
		case 'A':
			if fv.viewMode == 0 {
				fv.seleccionarTodo()
				return true
			}
		case 'J':
			if fv.viewMode == 3 && fv.parent.img != nil {
				fv.initHexStateIfNeeded()
				fv.withActiveMapState(true, func() {
					fv.parent.hexToggleRelOrigin()
				})
				fv.statusText = fv.parent.statusMsg
				if fv.hwnd != 0 {
					fnInvalidateRect.Call(uintptr(fv.hwnd), 0, 0)
				}
				return true
			}
		case gVKLeft:
			if fv.viewMode == 3 && fv.parent.img != nil {
				fv.initHexStateIfNeeded()
				fv.withActiveMapState(true, func() {
					fv.parent.hexShiftPhase(-1)
				})
				fv.statusText = fv.parent.statusMsg
				if fv.hwnd != 0 {
					fnInvalidateRect.Call(uintptr(fv.hwnd), 0, 0)
				}
				return true
			}
		case gVKRight:
			if fv.viewMode == 3 && fv.parent.img != nil {
				fv.initHexStateIfNeeded()
				fv.withActiveMapState(true, func() {
					fv.parent.hexShiftPhase(1)
				})
				fv.statusText = fv.parent.statusMsg
				if fv.hwnd != 0 {
					fnInvalidateRect.Call(uintptr(fv.hwnd), 0, 0)
				}
				return true
			}
		case 0xBB, 0x6B: // Ctrl++ -> +10
			if fv.viewMode <= 3 {
				fv.aplicarDeltaEntero(10)
				return true
			}
		case 0xBD, 0x6D: // Ctrl+- -> -10
			if fv.viewMode <= 3 {
				fv.aplicarDeltaEntero(-10)
				return true
			}
		}
		return false
	}

	// 3b. Navegación y edición completa en modo Hexdump (viewMode == 3)
	if fv.viewMode == 3 {
		if fv.parent.img == nil {
			return false
		}
		fv.initHexStateIfNeeded()
		if altDown && vk == gVKLeft {
			fv.withActiveMapState(true, func() {
				fv.parent.hexJumpBack()
			})
			fv.statusText = fv.parent.statusMsg
			fv.sincronizarBarraEdicion()
			if fv.hwnd != 0 {
				fnInvalidateRect.Call(uintptr(fv.hwnd), 0, 0)
			}
			return true
		}
		if vk == gVKEscape && fv.hexNibbleHas {
			fv.hexNibbleHas = false
			fv.sincronizarBarraEdicion()
			if fv.hwnd != 0 {
				fnInvalidateRect.Call(uintptr(fv.hwnd), 0, 0)
			}
			return true
		}
		switch vk {
		case gVKLeft, gVKRight, gVKUp, gVKDown, 0x21, 0x22: // Flechas + PageUp/PageDown
			step := int64(fv.parent.hexStep())
			var rowB int64
			fv.withActiveMapState(false, func() {
				rowB = int64(fv.parent.hexRowBytes(int(step)))
			})
			visR := int64(fv.hexViewRows)
			if visR < 1 {
				visR = 16
			}
			var delta int64
			switch vk {
			case gVKLeft:
				delta = -step
			case gVKRight:
				delta = step
			case gVKUp:
				delta = -rowB
			case gVKDown:
				delta = rowB
			case 0x21: // VK_PRIOR (PageUp)
				delta = -visR * rowB
			case 0x22: // VK_NEXT (PageDown)
				delta = visR * rowB
			}
			moved := false
			fv.withActiveMapState(true, func() {
				moved = fv.parent.hexMoverSeleccion(delta, shiftDown)
			})
			if moved {
				fv.sincronizarBarraEdicion()
				if fv.hwnd != 0 {
					fnInvalidateRect.Call(uintptr(fv.hwnd), 0, 0)
				}
			}
			return true
		case gVKReturn:
			if !fv.abrirEdicionInlineHex("") && fv.edtValor != 0 {
				fv.sincronizarBarraEdicion()
				fnSetFocus.Call(uintptr(fv.edtValor))
				fnSendMessageW.Call(uintptr(fv.edtValor), gEMSetSel, 0, ^uintptr(0))
			}
			return true
		case 0x2E, 0x7A: // Del o F11 -> Restaurar original
			fv.restaurarOriginal()
			return true
		case 0xBB, 0x6B: // + / Shift++
			if shiftDown {
				fv.aplicarAjustePct(1.0)
			} else {
				fv.aplicarDeltaEntero(1)
			}
			return true
		case 0xBD, 0x6D: // - / Shift+-
			if shiftDown {
				fv.aplicarAjustePct(-1.0)
			} else {
				fv.aplicarDeltaEntero(-1)
			}
			return true
		case 'M':
			if !altDown {
				fv.withActiveMapState(true, func() {
					fv.parent.hexAdjustCols(1)
				})
				fv.statusText = fv.parent.statusMsg
				if fv.hwnd != 0 {
					fnInvalidateRect.Call(uintptr(fv.hwnd), 0, 0)
				}
				return true
			}
		case 'W':
			if !altDown {
				fv.withActiveMapState(true, func() {
					fv.parent.hexAdjustCols(-1)
				})
				fv.statusText = fv.parent.statusMsg
				if fv.hwnd != 0 {
					fnInvalidateRect.Call(uintptr(fv.hwnd), 0, 0)
				}
				return true
			}
		case 'J':
			if !altDown {
				fv.withActiveMapState(true, func() {
					fv.parent.hexJumpPointerUnderCursor()
				})
				fv.statusText = fv.parent.statusMsg
				fv.sincronizarBarraEdicion()
				if fv.hwnd != 0 {
					fnInvalidateRect.Call(uintptr(fv.hwnd), 0, 0)
				}
				return true
			}
		case 'O':
			if !altDown {
				fv.parent.toggleVistaOriginalPreview()
				fv.statusText = fv.parent.statusMsg
				fv.sincronizarBarraEdicion()
				if fv.hwnd != 0 {
					fnInvalidateRect.Call(uintptr(fv.hwnd), 0, 0)
				}
				return true
			}
		case 'L':
			if !altDown {
				fv.withActiveMapState(true, func() {
					fv.parent.hexToggleLegend()
				})
				fv.statusText = fv.parent.statusMsg
				if fv.hwnd != 0 {
					fnInvalidateRect.Call(uintptr(fv.hwnd), 0, 0)
				}
				return true
			}
		case 'B':
			if !altDown {
				fv.withActiveMapState(true, func() {
					fv.parent.hexToggleCellBars()
				})
				fv.statusText = fv.parent.statusMsg
				if fv.hwnd != 0 {
					fnInvalidateRect.Call(uintptr(fv.hwnd), 0, 0)
				}
				return true
			}
		default:
			if !altDown {
				if nib, okNib := vkToHexNibble(vk); okNib && !shiftDown {
					multi := false
					fv.withActiveMapState(false, func() {
						multi = fv.parent.hexHasMultiSel()
					})
					if !fv.parent.viewDec && fv.parent.hexStep() == 1 && !multi {
						handled := false
						fv.withActiveMapState(true, func() {
							handled = fv.parent.hexTeclearNibble(nib)
						})
						if handled {
							fv.statusText = fv.parent.statusMsg
							if !fv.hexNibbleHas {
								fv.finalizarCambioMapa()
							} else {
								fv.sincronizarBarraEdicion()
								if fv.hwnd != 0 {
									fnInvalidateRect.Call(uintptr(fv.hwnd), 0, 0)
								}
							}
							return true
						}
					} else if fv.parent.viewDec {
						if nib <= 9 {
							return fv.abrirEdicionInlineHex(fmt.Sprintf("%d", nib))
						}
					} else {
						return fv.abrirEdicionInlineHex(fmt.Sprintf("%X", nib))
					}
				} else if vk == 0x6A || (shiftDown && vk == '8') { // '*'
					return fv.abrirEdicionInlineHex("*")
				} else if (vk == 0x6F || vk == 0xBF) && !shiftDown { // '/'
					return fv.abrirEdicionInlineHex("/")
				}
			}
		}
		return false
	}

	if fv.viewMode != 0 || fv.parent.img == nil || fv.parent.ecu == nil {
		if vk == 'O' && !altDown && fv.viewMode <= 2 && fv.parent.img != nil {
			fv.parent.toggleVistaOriginalPreview()
			fv.statusText = fv.parent.statusMsg
			fv.sincronizarBarraEdicion()
			if fv.hwnd != 0 {
				fnInvalidateRect.Call(uintptr(fv.hwnd), 0, 0)
			}
			return true
		}
		return false
	}

	// 4. Navegación y edición rápida directa en Tabla 2D de la ventana flotante
	switch vk {
	case 'O':
		if !altDown {
			fv.parent.toggleVistaOriginalPreview()
			fv.statusText = fv.parent.statusMsg
			fv.sincronizarBarraEdicion()
			if fv.hwnd != 0 {
				fnInvalidateRect.Call(uintptr(fv.hwnd), 0, 0)
			}
			return true
		}
	case gVKUp, gVKDown, gVKLeft, gVKRight:
		rows, cols := fv.activeMapDims()
		if rows <= 0 || cols <= 0 {
			return false
		}
		moved := false
		switch vk {
		case gVKUp:
			if fv.selRow > 0 {
				fv.selRow--
				moved = true
			}
		case gVKDown:
			if fv.selRow+1 < rows {
				fv.selRow++
				moved = true
			}
		case gVKLeft:
			if fv.selCol > 0 {
				fv.selCol--
				moved = true
			}
		case gVKRight:
			if fv.selCol+1 < cols {
				fv.selCol++
				moved = true
			}
		}
		if moved {
			fv.selMask = nil
			if !shiftDown {
				fv.selRowStart = fv.selRow
				fv.selColStart = fv.selCol
			}
			fv.asegurarCeldaVisible()
			fv.sincronizarBarraEdicion()
			fnInvalidateRect.Call(uintptr(fv.hwnd), 0, 0)
			return true
		}
		return true
	case gVKReturn:
		return fv.abrirEdicionInlineCelda(fv.selRow, fv.selCol, true, "")
	case 0x2E, 0x7A: // Del o F11 -> Restaurar original
		fv.restaurarOriginal()
		return true
	case 0xBB, 0x6B: // + / Shift++
		if shiftDown {
			fv.aplicarAjustePct(1.0)
		} else {
			fv.aplicarDeltaEntero(1)
		}
		return true
	case 0xBD, 0x6D: // - / Shift+-
		if shiftDown {
			fv.aplicarAjustePct(-1.0)
		} else {
			fv.aplicarDeltaEntero(-1)
		}
		return true
	default:
		if !shiftDown && !altDown {
			if vk >= '0' && vk <= '9' {
				return fv.abrirEdicionInlineCelda(fv.selRow, fv.selCol, true, string(rune(vk)))
			}
			if vk >= 0x60 && vk <= 0x69 {
				return fv.abrirEdicionInlineCelda(fv.selRow, fv.selCol, true, string(rune('0'+(vk-0x60))))
			}
			if vk == 0x6A {
				return fv.abrirEdicionInlineCelda(fv.selRow, fv.selCol, true, "*")
			}
			if vk == 0x6F || vk == 0xBF {
				return fv.abrirEdicionInlineCelda(fv.selRow, fv.selCol, true, "/")
			}
		}
	}
	return false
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
	if fv.parent != nil {
		for _, bh := range []syscall.Handle{fv.btn2D, fv.btnChart, fv.btn3D, fv.btnHex, fv.btnPin, fv.btnSavePer, fv.btnLoadPer, fv.btnClose, fv.lblValor, fv.btnAplicar, fv.btnMasPct, fv.btnMenosPct, fv.btnRestaurar} {
			if bh != 0 {
				fnSendMessageW.Call(uintptr(bh), gWMSetFont, uintptr(fv.parent.fontUI), 0)
			}
		}
		for _, mh := range []syscall.Handle{fv.edtValor, fv.lblSelInfo} {
			if mh != 0 {
				fnSendMessageW.Call(uintptr(mh), gWMSetFont, uintptr(fv.parent.fontMono), 0)
			}
		}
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
	widths := [8]int32{btnW, btnW, btnW, btnW, pinW, perW, perW, closeW}
	topCtrls := [8]syscall.Handle{fv.btn2D, fv.btnChart, fv.btn3D, fv.btnHex, fv.btnPin, fv.btnSavePer, fv.btnLoadPer, fv.btnClose}
	if totalW > innerW && innerW > 0 {
		// En anchos estrechos, medir cada botón por su texto real para evitar recortes
		if gap > 3 {
			gap = 3
		}
		if pad > 6 {
			pad = 6
			innerW = cw - 2*pad
		}
		var sumIndiv int32
		if fv.parent != nil {
			for i, bh := range topCtrls {
				tw := fv.parent.medirTextoUI(getCtrlText(bh)) + 10
				if tw < 44 {
					tw = 44
				}
				widths[i] = tw
				sumIndiv += tw
			}
		} else {
			sumIndiv = 4*btnW + pinW + 2*perW + closeW
		}
		avail := innerW - 7*gap
		if sumIndiv > avail && sumIndiv > 0 {
			sc := float64(avail) / float64(sumIndiv)
			var used int32
			for i := 0; i < 7; i++ {
				widths[i] = int32(float64(widths[i]) * sc)
				used += widths[i]
			}
			widths[7] = avail - used
		} else if avail > sumIndiv {
			extra := (avail - sumIndiv) / 8
			for i := 0; i < 8; i++ {
				widths[i] += extra
			}
		}
		xCur := pad
		for i, bh := range topCtrls {
			fnMoveWindow.Call(uintptr(bh), uintptr(xCur), uintptr(topY), uintptr(widths[i]), uintptr(btnH), 1)
			xCur += widths[i] + gap
		}
	} else {
		fnMoveWindow.Call(uintptr(fv.btn2D), uintptr(pad), uintptr(topY), uintptr(btnW), uintptr(btnH), 1)
		fnMoveWindow.Call(uintptr(fv.btnChart), uintptr(pad+btnW+gap), uintptr(topY), uintptr(btnW), uintptr(btnH), 1)
		fnMoveWindow.Call(uintptr(fv.btn3D), uintptr(pad+2*(btnW+gap)), uintptr(topY), uintptr(btnW), uintptr(btnH), 1)
		fnMoveWindow.Call(uintptr(fv.btnHex), uintptr(pad+3*(btnW+gap)), uintptr(topY), uintptr(btnW), uintptr(btnH), 1)
		fnMoveWindow.Call(uintptr(fv.btnPin), uintptr(pad+4*(btnW+gap)), uintptr(topY), uintptr(pinW), uintptr(btnH), 1)

		fnMoveWindow.Call(uintptr(fv.btnClose), uintptr(cw-pad-closeW), uintptr(topY), uintptr(closeW), uintptr(btnH), 1)
		fnMoveWindow.Call(uintptr(fv.btnLoadPer), uintptr(cw-pad-closeW-gap-perW), uintptr(topY), uintptr(perW), uintptr(btnH), 1)
		fnMoveWindow.Call(uintptr(fv.btnSavePer), uintptr(cw-pad-closeW-2*(gap+perW)), uintptr(topY), uintptr(perW), uintptr(btnH), 1)
	}

	// Fila 2: Barra de edición propia (visible en Tabla 2D, Gráfica 2D, Vista 3D y Hexdump)
	showEditBar := fv.viewMode <= 3
	editBarVis := uintptr(gSWHide)
	if showEditBar {
		editBarVis = uintptr(gSWShow)
	}
	for _, eh := range []syscall.Handle{fv.lblValor, fv.edtValor, fv.btnAplicar, fv.btnMasPct, fv.btnMenosPct, fv.btnRestaurar, fv.lblSelInfo} {
		if eh != 0 {
			fnShowWindow.Call(uintptr(eh), editBarVis)
		}
	}

	viewTop := topY + btnH + uiPx32(10)
	if showEditBar {
		ebY := topY + btnH + uiPx32(6)
		ebH := uiPx32(26)
		lblW := uiPx32(96)
		appW := uiPx32(74)
		pctW := uiPx32(48)
		origW := uiPx32(58)
		edtW := uiPx32(124)
		if fv.parent != nil {
			if tw := fv.parent.medirTextoUI(getCtrlText(fv.lblValor)) + uiPx32(22); tw > lblW {
				lblW = tw
			}
			if tw := fv.parent.medirTextoUI(getCtrlText(fv.btnAplicar)) + uiPx32(24); tw > appW {
				appW = tw
			}
			if tw := fv.parent.medirTextoUI(getCtrlText(fv.btnRestaurar)) + uiPx32(24); tw > origW {
				origW = tw
			}
		}
		ex := pad
		fnMoveWindow.Call(uintptr(fv.lblValor), uintptr(ex), uintptr(ebY), uintptr(lblW), uintptr(ebH), 1)
		ex += lblW + gap
		fnMoveWindow.Call(uintptr(fv.edtValor), uintptr(ex), uintptr(ebY), uintptr(edtW), uintptr(ebH), 1)
		ex += edtW + gap
		fnMoveWindow.Call(uintptr(fv.btnAplicar), uintptr(ex), uintptr(ebY), uintptr(appW), uintptr(ebH), 1)
		ex += appW + gap
		fnMoveWindow.Call(uintptr(fv.btnMasPct), uintptr(ex), uintptr(ebY), uintptr(pctW), uintptr(ebH), 1)
		ex += pctW + gap
		fnMoveWindow.Call(uintptr(fv.btnMenosPct), uintptr(ex), uintptr(ebY), uintptr(pctW), uintptr(ebH), 1)
		ex += pctW + gap
		fnMoveWindow.Call(uintptr(fv.btnRestaurar), uintptr(ex), uintptr(ebY), uintptr(origW), uintptr(ebH), 1)
		ex += origW + uiPx32(10)
		selW := cw - pad - ex
		if selW < 80 {
			selW = 80
		}
		fnMoveWindow.Call(uintptr(fv.lblSelInfo), uintptr(ex), uintptr(ebY), uintptr(selW), uintptr(ebH), 1)
		viewTop = ebY + ebH + uiPx32(8)
	}

	fv.viewRect = gRect{Left: pad, Top: viewTop, Right: cw - pad, Bottom: ch - uiPx32(28)}
	if fv.inlineActive {
		fv.cancelarEdicionInline()
	}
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
			minW, minH := uiClampClientToScreen(uiPx32(900), uiPx32(420))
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
	case gWMCtlColorStatic:
		th := currentTheme()
		if syscall.Handle(lParam) == fv.lblSelInfo {
			fnSetTextColor.Call(wParam, gRGB(th.Accent.r, th.Accent.g, th.Accent.b))
		} else {
			fnSetTextColor.Call(wParam, gRGB(th.Text.r, th.Text.g, th.Text.b))
		}
		fnSetBkColor.Call(wParam, gRGB(th.Bg.r, th.Bg.g, th.Bg.b))
		return uintptr(g.brushBg)
	case gWMCtlColorEdit:
		th := currentTheme()
		edBg := darkenRGB(th.Bg, 0.12)
		trC, tgC, tbC := th.Text.r, th.Text.g, th.Text.b
		if syscall.Handle(lParam) == fv.edtCellInline && fv.inlineActive {
			if fv.inlineKind == 1 || fv.inlineKind == 3 {
				trC, tgC, tbC = 0xE0, 0xF2, 0xFE
			} else if fv.inlineKind == 2 {
				trC, tgC, tbC = 0xD1, 0xFA, 0xE5
			} else {
				trC, tgC, tbC = 0xFF, 0xFF, 0xFF
			}
		}
		fnSetTextColor.Call(wParam, gRGB(trC, tgC, tbC))
		fnSetBkColor.Call(wParam, gRGB(edBg.r, edBg.g, edBg.b))
		return uintptr(g.brushEditor)
	case gWMDrawItem:
		if lParam != 0 {
			dis := (*drawItemStruct)(ptrFromLParam(lParam))
			isP := (dis.ctlID == idFltBtn2D && fv.viewMode == 0) ||
				(dis.ctlID == idFltBtnChart && fv.viewMode == 1) ||
				(dis.ctlID == idFltBtn3D && fv.viewMode == 2) ||
				(dis.ctlID == idFltBtnHex && fv.viewMode == 3) ||
				(dis.ctlID == idFltBtnPin && fv.pinnedCharIdx >= 0) ||
				dis.ctlID == idFltBtnApply
			isDanger := dis.ctlID == idFltBtnOrig
			dibujarBotonDialogoOscuro(dis, isP, isDanger, g.fontUI)
			return 1
		}
	case gWMLButtonDown:
		x := int32(int16(lParam & 0xFFFF))
		y := int32(int16((lParam >> 16) & 0xFFFF))
		if fv.inlineActive {
			fv.confirmarEdicionInline()
		}
		if fv.viewMode == 0 && ptInGRect(x, y, fv.viewRect) {
			vx := x - fv.viewRect.Left
			vy := y - fv.viewRect.Top
			// 1) Scrollbar vertical interactiva de la tabla 2D
			if fv.vSBVisible && ptInGRect(vx, vy, fv.vSBRect) {
				fnSetFocus.Call(uintptr(hwnd))
				if vy >= fv.vSBThumbY1 && vy <= fv.vSBThumbY2 {
					fv.vSBDragging = true
					fv.vSBDragOffset = vy - fv.vSBThumbY1
					fnSetCapture.Call(uintptr(hwnd))
				} else {
					thumbH := fv.vSBThumbY2 - fv.vSBThumbY1
					fv.gridRowOff = int(fv.posVerticalDesdeThumbY(vy - thumbH/2))
					fv.clampGridScroll()
				}
				fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
				return 0
			}
			// 2) Scrollbar horizontal interactiva de la tabla 2D
			if fv.hSBVisible && ptInGRect(vx, vy, fv.hSBRect) {
				fnSetFocus.Call(uintptr(hwnd))
				if vx >= fv.hSBThumbX1 && vx <= fv.hSBThumbX2 {
					fv.hSBDragging = true
					fv.hSBDragOffset = vx - fv.hSBThumbX1
					fnSetCapture.Call(uintptr(hwnd))
				} else {
					thumbW := fv.hSBThumbX2 - fv.hSBThumbX1
					fv.gridColOff = int(fv.posHorizontalDesdeThumbX(vx - thumbW/2))
					fv.clampGridScroll()
				}
				fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
				return 0
			}
			// 3) Selección de celda o rango (con Shift o arrastre)
			if fv.gridCellW > 0 && fv.gridCellH > 0 {
				vc := int((vx - fv.gridOriginX) / fv.gridCellW)
				vr := int((vy - fv.gridOriginY) / fv.gridCellH)
				if vx >= fv.gridOriginX && vy >= fv.gridOriginY && vr >= 0 && vr < fv.gridRows && vc >= 0 && vc < fv.gridCols {
					r := fv.gridRowOff + vr
					c := fv.gridColOff + vc
					if r >= 0 && r < fv.gridTotalR && c >= 0 && c < fv.gridTotalC {
						fnSetFocus.Call(uintptr(hwnd))
						fv.selMask = nil
						shiftDown := int16(func() uintptr { rv, _, _ := fnGetKeyState.Call(gVKShift); return rv }()) < 0
						fv.selRow = r
						fv.selCol = c
						if !shiftDown {
							fv.selRowStart = r
							fv.selColStart = c
						}
						fv.drag2D = true
						fnSetCapture.Call(uintptr(hwnd))
						fv.sincronizarBarraEdicion()
						fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
						return 0
					}
				}
			}
			fnSetFocus.Call(uintptr(hwnd))
			return 0
		}
		if fv.viewMode == 3 && g != nil && g.img != nil && ptInGRect(x, y, fv.viewRect) {
			fv.initHexStateIfNeeded()
			vx := x - fv.viewRect.Left
			vy := y - fv.viewRect.Top
			// 1) Scrollbar vertical interactiva de Hexdump
			if fv.vSBVisible && ptInGRect(vx, vy, fv.vSBRect) {
				fnSetFocus.Call(uintptr(hwnd))
				if vy >= fv.vSBThumbY1 && vy <= fv.vSBThumbY2 {
					fv.vSBDragging = true
					fv.vSBDragOffset = vy - fv.vSBThumbY1
					fnSetCapture.Call(uintptr(hwnd))
				} else {
					thumbH := fv.vSBThumbY2 - fv.vSBThumbY1
					rowPos := fv.posVerticalDesdeThumbY(vy - thumbH/2)
					var rb uint64
					fv.withActiveMapState(false, func() {
						rb = uint64(g.hexRowBytes(g.hexStep()))
					})
					if rb < 1 {
						rb = 16
					}
					fv.hexScrollOff = uint64(rowPos) * rb
					fv.clampHexScroll()
				}
				fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
				return 0
			}
			// 2) Pills interactivas de la cabecera de Hexdump
			if vy <= 30 {
				if ptInGRect(vx, vy, fv.hexPillFind) {
					g.abrirDialogoBusquedaValores()
					return 0
				}
				if ptInGRect(vx, vy, fv.hexPillBin2D) {
					var targetAddr, baseAddr uint64
					fv.withActiveMapState(false, func() {
						baseAddr = g.hexOriginAddr()
						targetAddr = g.hexTopAddr()
						if g.hexSelValid && g.hexSelEnd >= baseAddr {
							targetAddr = g.hexSelEnd
						}
					})
					if targetAddr >= baseAddr {
						g.bin2DOff = targetAddr - baseAddr
					}
					g.viewBin2D = true
					g.seleccionarTab(1)
					if g.btnBin2D != 0 {
						fnInvalidateRect.Call(uintptr(g.btnBin2D), 0, 1)
					}
					if g.canvas != 0 {
						fnInvalidateRect.Call(uintptr(g.canvas), 0, 0)
					}
					fv.statusText = fmt.Sprintf(tr("st_bin2d_sync", "Vista 2D Bin completa @ 0x%06X (rueda: desplazar, Ctrl+rueda: zoom, arrastrar+K: crear mapa)"), baseAddr+g.bin2DOff)
					g.notificarVistasFlotantes()
					return 0
				}
				handledPill := false
				broadcastGlobal := false
				fv.withActiveMapState(true, func() {
					switch {
					case ptInGRect(vx, vy, fv.hexPillLeg):
						g.hexToggleLegend()
						handledPill = true
					case ptInGRect(vx, vy, fv.hexPillPtr):
						g.hexJumpPointerUnderCursor()
						handledPill = true
					case ptInGRect(vx, vy, fv.hexPillOrig):
						g.hexToggleRelOrigin()
						handledPill = true
					case ptInGRect(vx, vy, fv.hexPillBar):
						g.hexToggleCellBars()
						handledPill = true
					case ptInGRect(vx, vy, fv.hexPillPadZeros):
						g.hexTogglePadZeros()
						handledPill = true
						broadcastGlobal = true
					case ptInGRect(vx, vy, fv.hexPillRows):
						g.hexCycleRowDensity()
						handledPill = true
						broadcastGlobal = true
					case ptInGRect(vx, vy, fv.hexPillColsDec):
						g.hexAdjustCols(-1)
						handledPill = true
					case ptInGRect(vx, vy, fv.hexPillColsInc):
						g.hexAdjustCols(1)
						handledPill = true
					case ptInGRect(vx, vy, fv.hexPillMaps):
						g.hexHideMapHighlight = !g.hexHideMapHighlight
						handledPill = true
					case ptInGRect(vx, vy, fv.hexPillSelMode):
						g.hexToggleSelMode()
						handledPill = true
					}
				})
				if handledPill {
					fnSetFocus.Call(uintptr(hwnd))
					fv.statusText = g.statusMsg
					fv.sincronizarBarraEdicion()
					if broadcastGlobal {
						if g.canvas != 0 {
							fnInvalidateRect.Call(uintptr(g.canvas), 0, 0)
						}
						g.notificarVistasFlotantes()
					} else {
						fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
					}
					return 0
				}
			}
			// 3) Etiquetas clicables de mapas dentro del Hexdump
			for _, mh := range fv.hexMapHitSpans {
				if ptInGRect(vx, vy, mh.rect) {
					fnSetFocus.Call(uintptr(hwnd))
					fv.withActiveMapState(true, func() {
						st := uint64(g.hexStep())
						endA := mh.start
						if mh.end >= mh.start+st {
							endA = mh.end - st
						}
						g.hexSelStart = g.hexAlignAddr(mh.start, int(st))
						g.hexSelEnd = g.hexAlignAddr(endA, int(st))
						g.hexSelValid = true
						g.hexNibbleHas = false
					})
					fv.statusText = fmt.Sprintf("Hexdump: %s (0x%06X..0x%06X)", mh.name, mh.start, fv.hexSelEnd)
					fv.sincronizarBarraEdicion()
					fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
					return 0
				}
			}
			// 4) Minimapa vertical lateral derecho
			if fv.hexMiniRect.Right > fv.hexMiniRect.Left &&
				vx >= fv.hexMiniRect.Left-1 && vx <= fv.hexMiniRect.Right+1 &&
				vy >= fv.hexMiniRect.Top && vy <= fv.hexMiniRect.Bottom {
				fnSetFocus.Call(uintptr(hwnd))
				fv.hexMiniDragging = true
				fv.withActiveMapState(true, func() {
					g.hexSaltarPorMinimapa(vy)
				})
				fnSetCapture.Call(uintptr(hwnd))
				fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
				return 0
			}
			// 5) Columna izquierda de dirección: selecciona la fila completa ("hilera")
			if vx < uiHexStartX() && vy >= uiHexTopY() && fv.hexViewRows > 0 {
				shiftDown := int16(func() uintptr { rv, _, _ := fnGetKeyState.Call(gVKShift); return rv }()) < 0
				selRowOK := false
				fv.withActiveMapState(true, func() {
					rowH := g.hexViewRowH
					if rowH <= 0 {
						rowH = g.hexEffectiveRowH()
					}
					row := int((vy - uiHexTopY()) / rowH)
					if row < 0 || row >= g.hexViewRows {
						return
					}
					step := g.hexStep()
					perRow := g.hexColsPerRow(step)
					rowBytes := uint64(perRow * step)
					rowStart := g.hexViewAddr + uint64(row)*rowBytes
					rowEnd := rowStart + uint64((perRow-1)*step)
					for rowEnd > rowStart && !g.hexAddrReadable(rowEnd, step) {
						rowEnd -= uint64(step)
					}
					if g.hexAddrReadable(rowStart, step) {
						if shiftDown && g.hexSelValid {
							g.hexSelEnd = rowEnd
						} else {
							g.hexSelStart = rowStart
							g.hexSelEnd = rowEnd
							g.hexSelValid = true
						}
						g.hexNibbleHas = false
						selRowOK = true
					}
				})
				if selRowOK {
					fnSetFocus.Call(uintptr(hwnd))
					fv.hexDragging = true
					fnSetCapture.Call(uintptr(hwnd))
					fv.sincronizarBarraEdicion()
					fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
					return 0
				}
			}
			// 6) Clic en celda individual (o Shift+clic / arrastre de bloque rectangular/lineal)
			shiftDown := int16(func() uintptr { rv, _, _ := fnGetKeyState.Call(gVKShift); return rv }()) < 0
			hitOK := false
			fv.withActiveMapState(true, func() {
				if addr, ok := g.hexHitTest(vx, vy, false); ok {
					if shiftDown && g.hexSelValid {
						g.hexSelEnd = addr
					} else {
						g.hexSelStart = addr
						g.hexSelEnd = addr
						g.hexSelValid = true
					}
					g.hexNibbleHas = false
					hitOK = true
				}
			})
			if hitOK {
				fnSetFocus.Call(uintptr(hwnd))
				fv.hexDragging = true
				fnSetCapture.Call(uintptr(hwnd))
				fv.sincronizarBarraEdicion()
				fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
				return 0
			}
			fnSetFocus.Call(uintptr(hwnd))
			return 0
		}
	case gWMMouseMove:
		x := int32(int16(lParam & 0xFFFF))
		y := int32(int16((lParam >> 16) & 0xFFFF))
		vx := x - fv.viewRect.Left
		vy := y - fv.viewRect.Top
		if fv.vSBDragging {
			if fv.viewMode == 3 && g != nil && g.img != nil {
				newRow := fv.posVerticalDesdeThumbY(vy - fv.vSBDragOffset)
				var rb uint64
				fv.withActiveMapState(false, func() {
					rb = uint64(g.hexRowBytes(g.hexStep()))
				})
				if rb < 1 {
					rb = 16
				}
				newOff := uint64(newRow) * rb
				if newOff != fv.hexScrollOff {
					fv.hexScrollOff = newOff
					fv.clampHexScroll()
					fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
				}
				return 0
			}
			newPos := int(fv.posVerticalDesdeThumbY(vy - fv.vSBDragOffset))
			if newPos != fv.gridRowOff {
				fv.gridRowOff = newPos
				fv.clampGridScroll()
				fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			}
			return 0
		}
		if fv.hSBDragging {
			newPos := int(fv.posHorizontalDesdeThumbX(vx - fv.hSBDragOffset))
			if newPos != fv.gridColOff {
				fv.gridColOff = newPos
				fv.clampGridScroll()
				fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			}
			return 0
		}
		if fv.hexMiniDragging && fv.viewMode == 3 && g != nil && g.img != nil {
			fv.withActiveMapState(true, func() {
				g.hexSaltarPorMinimapa(vy)
			})
			fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			return 0
		}
		if fv.hexDragging && fv.viewMode == 3 && g != nil && g.img != nil {
			changed := false
			fv.withActiveMapState(true, func() {
				if vx < uiHexStartX() && g.hexViewRows > 0 {
					rowH := g.hexViewRowH
					if rowH <= 0 {
						rowH = g.hexEffectiveRowH()
					}
					row := int((vy - uiHexTopY()) / rowH)
					if row < 0 {
						row = 0
					} else if row >= g.hexViewRows {
						row = g.hexViewRows - 1
					}
					step := g.hexStep()
					perRow := g.hexColsPerRow(step)
					rowBytes := uint64(perRow * step)
					rowEnd := g.hexViewAddr + uint64(row)*rowBytes + uint64((perRow-1)*step)
					for rowEnd > g.hexViewAddr+uint64(row)*rowBytes && !g.hexAddrReadable(rowEnd, step) {
						rowEnd -= uint64(step)
					}
					if g.hexAddrReadable(rowEnd, step) && rowEnd != g.hexSelEnd {
						g.hexSelEnd = rowEnd
						changed = true
					}
					return
				}
				if addr, ok := g.hexHitTest(vx, vy, true); ok && addr != g.hexSelEnd {
					g.hexSelEnd = addr
					changed = true
				}
			})
			if changed {
				fv.sincronizarBarraEdicion()
				fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			}
			return 0
		}
		if fv.drag2D && fv.viewMode == 0 && fv.gridCellW > 0 && fv.gridCellH > 0 {
			vc := int((vx - fv.gridOriginX) / fv.gridCellW)
			vr := int((vy - fv.gridOriginY) / fv.gridCellH)
			if vr < 0 {
				vr = 0
			} else if vr >= fv.gridRows {
				vr = fv.gridRows - 1
			}
			if vc < 0 {
				vc = 0
			} else if vc >= fv.gridCols {
				vc = fv.gridCols - 1
			}
			r := fv.gridRowOff + vr
			c := fv.gridColOff + vc
			if r >= fv.gridTotalR {
				r = fv.gridTotalR - 1
			}
			if c >= fv.gridTotalC {
				c = fv.gridTotalC - 1
			}
			if r >= 0 && c >= 0 && (r != fv.selRow || c != fv.selCol) {
				fv.selRow = r
				fv.selCol = c
				fv.sincronizarBarraEdicion()
				fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			}
			return 0
		}
	case gWMLButtonUp:
		if fv.vSBDragging || fv.hSBDragging {
			fv.vSBDragging = false
			fv.hSBDragging = false
			fnReleaseCapture.Call()
			fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			return 0
		}
		if fv.hexMiniDragging {
			fv.hexMiniDragging = false
			fnReleaseCapture.Call()
			return 0
		}
		if fv.hexDragging {
			fv.hexDragging = false
			fnReleaseCapture.Call()
			fv.withActiveMapState(false, func() {
				if lo, _, cnt, _, ok := g.hexSelRange(); ok {
					if cnt > 1 {
						rCnt, cCnt := g.hexSelBlockDims()
						fv.statusText = fmt.Sprintf(tr("st_hex_block_sel", "Hexdump block %dx%d (%d cells) — type value, +/-, Shift+/-, Alt+Wheel or Enter"), rCnt, cCnt, cnt)
					} else {
						fv.statusText = fmt.Sprintf(tr("st_hex_cell_direct", "Hexdump cell 0x%06X — type value, +/-, Alt+Wheel, double-click or Enter"), lo)
					}
				}
			})
			fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			return 0
		}
		if fv.drag2D {
			fv.drag2D = false
			fnReleaseCapture.Call()
			r0, r1 := fv.selRowStart, fv.selRow
			if r1 < r0 {
				r0, r1 = r1, r0
			}
			c0, c1 := fv.selColStart, fv.selCol
			if c1 < c0 {
				c0, c1 = c1, c0
			}
			cnt := (r1 - r0 + 1) * (c1 - c0 + 1)
			if cnt > 1 {
				fv.statusText = fmt.Sprintf(tr("st_2d_sel_range", "Tabla 2D selección: [%d,%d..%d,%d] (%d celdas) — usa Aplicar/+1%%/-1%%/Orig"), r0, c0, r1, c1, cnt)
				fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			}
			return 0
		}
	case gWMLButtonDbl:
		x := int32(int16(lParam & 0xFFFF))
		y := int32(int16((lParam >> 16) & 0xFFFF))
		if fv.viewMode == 0 && fv.gridCellW > 0 && fv.gridCellH > 0 && ptInGRect(x, y, fv.viewRect) {
			vx := x - fv.viewRect.Left
			vy := y - fv.viewRect.Top
			if vx >= fv.gridOriginX && vy >= fv.gridOriginY {
				vc := int((vx - fv.gridOriginX) / fv.gridCellW)
				vr := int((vy - fv.gridOriginY) / fv.gridCellH)
				if vr >= 0 && vr < fv.gridRows && vc >= 0 && vc < fv.gridCols {
					fv.abrirEdicionInlineCelda(fv.gridRowOff+vr, fv.gridColOff+vc, false, "")
					return 0
				}
			} else if vx >= fv.gridOriginX && vy >= fv.gridColHdrTop && vy < fv.gridOriginY {
				vc := int((vx - fv.gridOriginX) / fv.gridCellW)
				if vc >= 0 && vc < fv.gridCols {
					fv.abrirEdicionInlineEje(false, fv.gridColOff+vc)
					return 0
				}
			} else if fv.gridTotalR >= 2 && vx >= fv.gridRowHdrLeft && vx < fv.gridOriginX-2 && vy >= fv.gridOriginY {
				vr := int((vy - fv.gridOriginY) / fv.gridCellH)
				if vr >= 0 && vr < fv.gridRows {
					fv.abrirEdicionInlineEje(true, fv.gridRowOff+vr)
					return 0
				}
			}
		}
		if fv.viewMode == 3 && g != nil && g.img != nil && ptInGRect(x, y, fv.viewRect) {
			fv.initHexStateIfNeeded()
			vx := x - fv.viewRect.Left
			vy := y - fv.viewRect.Top
			// Doble clic en píldora lateral de mapa abre ese mapa en Tabla 2D dentro de esta ventana flotante
			for _, mh := range fv.hexMapHitSpans {
				if ptInGRect(vx, vy, mh.rect) {
					fv.abrirMapaEnTabla2DFlotante(mh.charIdx)
					return 0
				}
			}
			var hitAddr uint64
			hitOK := false
			hitMapIdx := -1
			fv.withActiveMapState(true, func() {
				if addr, ok := g.hexHitTest(vx, vy, false); ok {
					hitMapIdx = g.buscarMapaEnDireccionHex(addr)
					if hitMapIdx < 0 {
						if !(g.hexSelValid && g.hexAddrInSelection(addr) && g.hexHasMultiSel()) {
							g.hexSelStart = addr
							g.hexSelEnd = addr
							g.hexSelValid = true
						}
						g.hexNibbleHas = false
						hitAddr = addr
						hitOK = true
					}
				}
			})
			if hitMapIdx >= 0 {
				fv.abrirMapaEnTabla2DFlotante(hitMapIdx)
				return 0
			}
			if hitOK {
				fv.sincronizarBarraEdicion()
				fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
				if !fv.abrirEdicionInlineHexEn(hitAddr, "") && fv.edtValor != 0 {
					fnSetFocus.Call(uintptr(fv.edtValor))
					fnSendMessageW.Call(uintptr(fv.edtValor), gEMSetSel, 0, ^uintptr(0))
				}
				return 0
			}
		}
	case gWMRButtonUp:
		x := int32(int16(lParam & 0xFFFF))
		y := int32(int16((lParam >> 16) & 0xFFFF))
		if fv.viewMode == 0 && ptInGRect(x, y, fv.viewRect) {
			fv.mostrarMenuContextual(x, y)
			return 0
		}
		if fv.viewMode == 3 && g != nil && g.img != nil && ptInGRect(x, y, fv.viewRect) {
			fv.initHexStateIfNeeded()
			vx := x - fv.viewRect.Left
			vy := y - fv.viewRect.Top
			fv.hexContextMapIdx = -1
			for _, mh := range fv.hexMapHitSpans {
				if ptInGRect(vx, vy, mh.rect) {
					fv.hexContextMapIdx = mh.charIdx
					break
				}
			}
			if fv.hexContextMapIdx < 0 {
				fv.withActiveMapState(false, func() {
					if addr, ok := g.hexHitTest(vx, vy, false); ok {
						fv.hexContextMapIdx = g.buscarMapaEnDireccionHex(addr)
					}
				})
			}
			fv.mostrarMenuContextualHex(x, y)
			return 0
		}
	case gWMMouseWhl:
		if fv.viewMode == 3 && g != nil && g.img != nil {
			fv.initHexStateIfNeeded()
			ctrlDown := int16(func() uintptr { rv, _, _ := fnGetKeyState.Call(gVKControl); return rv }()) < 0
			altDown := int16(func() uintptr { rv, _, _ := fnGetKeyState.Call(0x12); return rv }()) < 0
			shiftDown := int16(func() uintptr { rv, _, _ := fnGetKeyState.Call(gVKShift); return rv }()) < 0
			delta := int16((wParam >> 16) & 0xFFFF)
			if altDown && !ctrlDown {
				fv.cancelarEdicionInline()
				if shiftDown {
					if delta > 0 {
						fv.aplicarAjustePct(1.0)
					} else {
						fv.aplicarAjustePct(-1.0)
					}
				} else {
					if delta > 0 {
						fv.aplicarDeltaEntero(1)
					} else {
						fv.aplicarDeltaEntero(-1)
					}
				}
				return 0
			}
			fv.cancelarEdicionInline()
			var stepScroll uint64
			fv.withActiveMapState(false, func() {
				stepScroll = uint64(4 * g.hexRowBytes(g.hexStep()))
			})
			if stepScroll == 0 {
				stepScroll = 64
			}
			if delta < 0 {
				fv.hexScrollOff += stepScroll
			} else if fv.hexScrollOff >= stepScroll {
				fv.hexScrollOff -= stepScroll
			} else {
				fv.hexScrollOff = 0
			}
			fv.clampHexScroll()
			fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			return 0
		}
		if fv.viewMode == 0 && g != nil {
			ctrlDown := int16(func() uintptr { rv, _, _ := fnGetKeyState.Call(gVKControl); return rv }()) < 0
			altDown := int16(func() uintptr { rv, _, _ := fnGetKeyState.Call(0x12); return rv }()) < 0
			shiftDown := int16(func() uintptr { rv, _, _ := fnGetKeyState.Call(gVKShift); return rv }()) < 0
			delta := int16((wParam >> 16) & 0xFFFF)
			if altDown && !ctrlDown && g.img != nil {
				fv.cancelarEdicionInline()
				if shiftDown {
					if delta > 0 {
						fv.aplicarAjustePct(1.0)
					} else {
						fv.aplicarAjustePct(-1.0)
					}
				} else {
					if delta > 0 {
						fv.aplicarDeltaEntero(1)
					} else {
						fv.aplicarDeltaEntero(-1)
					}
				}
				return 0
			}
			if ctrlDown {
				fv.cancelarEdicionInline()
				if delta > 0 {
					fv.zoom2D += 0.10
				} else {
					fv.zoom2D -= 0.10
				}
				if fv.zoom2D < 0.70 {
					fv.zoom2D = 0.70
				}
				if fv.zoom2D > 1.80 {
					fv.zoom2D = 1.80
				}
				fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
				return 0
			}
			if fv.gridTotalR > fv.gridRows && fv.gridRows > 0 {
				fv.cancelarEdicionInline()
				if delta < 0 {
					fv.gridRowOff += 2
				} else {
					fv.gridRowOff -= 2
				}
				fv.clampGridScroll()
				fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
				return 0
			}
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
					if fv.viewMode == 3 {
						fv.initHexStateIfNeeded()
					}
					fv.withActiveMapState(true, func() {
						g.resetCanvasScrollbars()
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
					})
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
		cid := uint32(wParam & 0xFFFF)
		code := uint32((wParam >> 16) & 0xFFFF)
		if cid == idFltEdtInline && code == gENKillFoc {
			if fv.inlineActive {
				fv.confirmarEdicionInline()
			}
			return 0
		}
		switch cid {
		case idFltBtn2D:
			fv.cancelarEdicionInline()
			fv.viewMode = 0
			fv.relayout()
			fv.sincronizarBarraEdicion()
			fv.redrawHeaderAndCanvas()
			_ = guardarPerspectivaActual(g, "")
			return 0
		case idFltBtnChart:
			fv.cancelarEdicionInline()
			fv.viewMode = 1
			fv.relayout()
			fv.sincronizarBarraEdicion()
			fv.redrawHeaderAndCanvas()
			_ = guardarPerspectivaActual(g, "")
			return 0
		case idFltBtn3D:
			fv.cancelarEdicionInline()
			fv.viewMode = 2
			fv.relayout()
			fv.sincronizarBarraEdicion()
			fv.redrawHeaderAndCanvas()
			_ = guardarPerspectivaActual(g, "")
			return 0
		case idFltBtnHex:
			fv.cancelarEdicionInline()
			fv.viewMode = 3
			fv.initHexStateIfNeeded()
			fv.relayout()
			fv.sincronizarBarraEdicion()
			fv.redrawHeaderAndCanvas()
			_ = guardarPerspectivaActual(g, "")
			return 0
		case idFltBtnApply:
			fv.aplicarValorTexto(getCtrlText(fv.edtValor))
			fnSetFocus.Call(uintptr(hwnd))
			return 0
		case idFltBtnPlusPct, idMenuMasPct:
			fv.aplicarAjustePct(1.0)
			return 0
		case idFltBtnMinusPct, idMenuMenosPct:
			fv.aplicarAjustePct(-1.0)
			return 0
		case idFltBtnOrig, idMenuRestaurar:
			fv.restaurarOriginal()
			return 0
		case idMenuDeltaMas:
			fv.aplicarDeltaEntero(1)
			return 0
		case idMenuDeltaMenos:
			fv.aplicarDeltaEntero(-1)
			return 0
		case idMenuCopiar:
			fv.copiarSeleccion()
			return 0
		case idMenuCopiarDir:
			fv.copiarDireccion()
			return 0
		case idMenuPegar:
			fv.pegarPortapapeles()
			return 0
		case idMenuSelTodo:
			fv.seleccionarTodo()
			return 0
		case idMenuSmooth:
			fv.suavizarSeleccion()
			return 0
		case idMenuInterpolate:
			fv.interpolarSeleccion()
			return 0
		case idMenuRevertMap:
			fv.revertirMapaCompleto()
			return 0
		case idMenuHexToggleSelMode:
			fv.withActiveMapState(true, func() {
				g.hexToggleSelMode()
			})
			fv.statusText = g.statusMsg
			fv.sincronizarBarraEdicion()
			fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			return 0
		case idMenuHexRelOrig:
			fv.withActiveMapState(true, func() {
				g.hexToggleRelOrigin()
			})
			fv.statusText = g.statusMsg
			fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			return 0
		case idMenuHexJumpPtr:
			fv.withActiveMapState(true, func() {
				g.hexJumpPointerUnderCursor()
			})
			fv.statusText = g.statusMsg
			fv.sincronizarBarraEdicion()
			fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			return 0
		case idMenuHexJumpBack:
			fv.withActiveMapState(true, func() {
				g.hexJumpBack()
			})
			fv.statusText = g.statusMsg
			fv.sincronizarBarraEdicion()
			fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			return 0
		case idMenuHexCellBars:
			fv.withActiveMapState(true, func() {
				g.hexToggleCellBars()
			})
			fv.statusText = g.statusMsg
			fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			return 0
		case idMenuHexLegend:
			fv.withActiveMapState(true, func() {
				g.hexToggleLegend()
			})
			fv.statusText = g.statusMsg
			fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			return 0
		case idMenuHexOpenMap2D:
			if fv.hexContextMapIdx >= 0 {
				idx := fv.hexContextMapIdx
				fv.hexContextMapIdx = -1
				fv.abrirMapaEnTabla2DFlotante(idx)
			}
			return 0
		case idMenuHexOpenMapPin:
			if fv.hexContextMapIdx >= 0 {
				idx := fv.hexContextMapIdx
				fv.hexContextMapIdx = -1
				g.abrirVistaFlotanteMapa(0, idx, nil)
			}
			return 0
		case idFltBtnPin:
			fv.cancelarEdicionInline()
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
			fv.sincronizarBarraEdicion()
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
				if fv.viewMode == 3 {
					fv.initHexStateIfNeeded()
				}
				if r[2]-r[0] >= 480 && r[3]-r[1] >= 320 {
					fnMoveWindow.Call(uintptr(hwnd), uintptr(r[0]), uintptr(r[1]), uintptr(r[2]-r[0]), uintptr(r[3]-r[1]), 1)
				}
				fv.relayout()
				fv.sincronizarBarraEdicion()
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

func (fv *floatViewWindowState) abrirMapaEnTabla2DFlotante(charIdx int) {
	if fv == nil || fv.parent == nil || fv.parent.ecu == nil || charIdx < 0 || charIdx >= len(fv.parent.ecu.Caracteristicas) {
		return
	}
	fv.cancelarEdicionInline()
	fv.pinnedCharIdx = charIdx
	fv.viewMode = 0
	fv.selMask = nil
	fv.selRow, fv.selCol = 0, 0
	fv.selRowStart, fv.selColStart = 0, 0
	fv.gridRowOff, fv.gridColOff = 0, 0
	mc := &fv.parent.ecu.Caracteristicas[charIdx]
	setCtrlText(fv.hwnd, fmt.Sprintf("%s (%s) — Binols %s", mc.Nombre, formatDimsShort(mc.Dims), binols.AppVersion))
	setCtrlText(fv.btnPin, fv.pinButtonLabel())
	fnInvalidateRect.Call(uintptr(fv.btnPin), 0, 1)
	fv.relayout()
	fv.sincronizarBarraEdicion()
	fv.redrawHeaderAndCanvas()
}

func (fv *floatViewWindowState) redrawHeaderAndCanvas() {
	for _, h := range []syscall.Handle{fv.btn2D, fv.btnChart, fv.btn3D, fv.btnHex, fv.btnAplicar, fv.btnMasPct, fv.btnMenosPct, fv.btnRestaurar} {
		if h != 0 {
			fnInvalidateRect.Call(uintptr(h), 0, 1)
		}
	}
	fnInvalidateRect.Call(uintptr(fv.hwnd), 0, 0)
}
