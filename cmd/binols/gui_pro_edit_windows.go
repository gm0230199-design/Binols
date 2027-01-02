//go:build windows

// Pro Editing & Physical Value Search Dialogs (M6) for Binols 7.2.2:
//   1. BinolsSliderEditDlgClass — Interactive SliderEdit (% / Δ / Abs) with live 2D/3D preview & Undo
//   2. BinolsBulkEditDlgClass   — Multi-Map Bulk Edit in single atomic transaction via RiskyChangeDialog
//   3. BinolsValueSearchDlgClass — Physical/Raw Numeric Value Search with ±Tolerance + Jump Hex + Create Map Here
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
	"strconv"
	"strings"
	"syscall"
	"unsafe"

	"binols"
)

const (
	idMenuSliderEdit  = 1633
	idMenuBulkEdit    = 1634
	idMenuValueSearch = 1635
	idMenuRowBar      = 1636

	// SliderEdit controls
	idSldModePct   = 4220
	idSldModeDelta = 4221
	idSldModeAbs   = 4222
	idSldBtnReset  = 4223
	idSldBtnCommit = 4224
	idSldBtnCancel = 4225

	// BulkEdit controls
	idBlkEdtFilter = 4230
	idBlkEdtExpr   = 4231
	idBlkBtnAll    = 4232
	idBlkBtnNone   = 4233
	idBlkBtnApply  = 4234
	idBlkBtnClose  = 4235

	// ValueSearch controls
	idVsEdtVal    = 4240
	idVsEdtTol    = 4241
	idVsEdtFac    = 4242
	idVsEdtOff    = 4243
	idVsBtnFmt    = 4244
	idVsBtnEnd    = 4245
	idVsBtnSearch = 4246
	idVsBtnJump   = 4247
	idVsBtnCreate = 4248
	idVsBtnClose  = 4249
	idVsBtnMode   = 4250
)

// ==================== 1. INTERACTIVE SLIDEREDIT ====================

type sliderEditCellSnap struct {
	addr     uint64
	origRaw  []byte
	origPhys float64
}

type sliderEditDialogState struct {
	parent      *guiAppState
	hwnd        syscall.Handle
	mode        int // 0=%, 1=Δ, 2=Abs
	sliderVal   float64
	minVal      float64
	maxVal      float64
	dragging    bool
	committed   bool
	charRef     *binols.Characteristic
	snaps       []sliderEditCellSnap
	trackRect   gRect

	btnPct    syscall.Handle
	btnDelta  syscall.Handle
	btnAbs    syscall.Handle
	btnReset  syscall.Handle
	btnCommit syscall.Handle
	btnCancel syscall.Handle
}

var activeSliderEditDlg *sliderEditDialogState

func (g *guiAppState) abrirDialogoSliderEdit() {
	if activeSliderEditDlg != nil && activeSliderEditDlg.hwnd != 0 {
		fnShowWindow.Call(uintptr(activeSliderEditDlg.hwnd), 9) // SW_RESTORE
		fnSetFocus.Call(uintptr(activeSliderEditDlg.hwnd))
		return
	}

	cls := utf16Ptr("BinolsSliderEditDlgClass")
	hCur, _, _ := fnLoadCursorW.Call(0, gIDCArrow)
	hIconBig, hIconSm := crearIconosPikachu()
	wc := gWndClassExW{
		cbSize:        uint32(unsafe.Sizeof(gWndClassExW{})),
		lpfnWndProc:   syscall.NewCallback(sliderEditDlgWndProc),
		hInstance:     g.hInst,
		hIcon:         hIconBig,
		hCursor:       syscall.Handle(hCur),
		hbrBackground: g.brushBg,
		lpszClassName: cls,
		hIconSm:       hIconSm,
	}
	fnRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	dlg := &sliderEditDialogState{
		parent: g,
		mode:   0,
		minVal: -50,
		maxVal: 50,
	}
	dlg.captureSelectionSnapshot()
	activeSliderEditDlg = dlg

	style := uint32(gWSOverlappedWindow | gWSVisible | gWSClipChildren)
	dlgW, dlgH := ajustarTamanoVentanaCliente(680, 260, style, 0)
	px, py := centrarVentanaSobrePadre(g.hwnd, dlgW, dlgH)

	hwnd, _, _ := fnCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(cls)),
		uintptr(unsafe.Pointer(utf16Ptr("Binols 7.3.2 — "+tr("sld_dlg_title", "Interactive SliderEdit (Live 2D/3D Preview)")))),
		uintptr(style),
		uintptr(px), uintptr(py), uintptr(dlgW), uintptr(dlgH),
		uintptr(g.hwnd), 0, uintptr(g.hInst), 0,
	)
	if hwnd == 0 {
		activeSliderEditDlg = nil
		return
	}
	dlg.hwnd = syscall.Handle(hwnd)
	activarBarraTituloOscura(dlg.hwnd)
	aplicarIconoVentanaPikachu(dlg.hwnd, hIconBig, hIconSm)

	mkBtn := func(txt string, x, y, w, h int32, id uintptr) syscall.Handle {
		ch, _, _ := fnCreateWindowExW.Call(0,
			uintptr(unsafe.Pointer(utf16Ptr("BUTTON"))),
			uintptr(unsafe.Pointer(utf16Ptr(txt))),
			gWSChild|gWSVisible|gWSTabStop|gBSOwnerDraw,
			uintptr(x), uintptr(y), uintptr(w), uintptr(h),
			uintptr(dlg.hwnd), id, uintptr(g.hInst), 0)
		fnSendMessageW.Call(ch, gWMSetFont, uintptr(g.fontUI), 1)
		return syscall.Handle(ch)
	}

	dlg.btnPct = mkBtn(tr("sld_mode_pct", "Percent (%)"), 16, 14, 208, 28, idSldModePct)
	dlg.btnDelta = mkBtn(tr("sld_mode_delta", "Delta (±Δ)"), 232, 14, 208, 28, idSldModeDelta)
	dlg.btnAbs = mkBtn(tr("sld_mode_abs", "Absolute (=)"), 448, 14, 216, 28, idSldModeAbs)

	dlg.btnReset = mkBtn(tr("sld_btn_reset", "Reset (0)"), 16, 214, 150, 30, idSldBtnReset)
	dlg.btnCommit = mkBtn(tr("apply", "Aplicar"), 396, 214, 132, 30, idSldBtnCommit)
	dlg.btnCancel = mkBtn(tr("btn_cancel", "Cancelar"), 536, 214, 128, 30, idSldBtnCancel)

	dlg.relayout()
	fnShowWindow.Call(uintptr(dlg.hwnd), gSWShow)
	fnUpdateWindow.Call(uintptr(dlg.hwnd))
}

func (dlg *sliderEditDialogState) captureSelectionSnapshot() {
	g := dlg.parent
	if g == nil || g.img == nil || g.ecu == nil || g.selCharIdx < 0 || g.selCharIdx >= len(g.ecu.Caracteristicas) {
		return
	}
	c := &g.ecu.Caracteristicas[g.selCharIdx]
	if c.Address == nil {
		return
	}
	dlg.charRef = c
	off := *c.Address
	if r, ok := g.ecu.ResolverDireccion(g.img, *c.Address); ok {
		off = r
	}
	rows, cols, elemSz, _ := mapCellDimsAndSpan(c)
	r1, r2 := g.selRowStart, g.selRow
	if r2 < r1 {
		r1, r2 = r2, r1
	}
	c1, c2 := g.selColStart, g.selCol
	if c2 < c1 {
		c1, c2 = c2, c1
	}
	if r1 < 0 {
		r1 = 0
	}
	if c1 < 0 {
		c1 = 0
	}
	if r2 >= rows {
		r2 = rows - 1
	}
	if c2 >= cols {
		c2 = cols - 1
	}
	for r := r1; r <= r2; r++ {
		for col := c1; col <= c2; col++ {
			addr := off + uint64(r*cols+col)*uint64(elemSz)
			raw, err := g.img.Read(addr, elemSz)
			if err != nil {
				continue
			}
			v, err2 := binols.LeerValor(g.img, addr, c.Format, c.ByteOrder, c.Format.Tamano())
			if err2 != nil {
				continue
			}
			rawVal := 0.0
			if v.Kind == binols.ValorReal {
				rawVal = v.Real
			} else {
				rawVal = float64(v.Entero)
			}
			phys := rawVal
			if cm, ok := g.ecu.CompuMethods[c.Conversion]; ok && cm.TieneLinear {
				phys = rawVal*cm.CoeffsLinear[0] + cm.CoeffsLinear[1]
			}
			dlg.snaps = append(dlg.snaps, sliderEditCellSnap{
				addr:     addr,
				origRaw:  append([]byte(nil), raw...),
				origPhys: phys,
			})
		}
	}
}

func (dlg *sliderEditDialogState) restoreSnapshot() {
	if dlg == nil || dlg.parent == nil || dlg.parent.img == nil {
		return
	}
	for _, s := range dlg.snaps {
		_ = dlg.parent.img.Write(s.addr, s.origRaw)
	}
	if dlg.parent.canvas != 0 {
		fnInvalidateRect.Call(uintptr(dlg.parent.canvas), 0, 0)
	}
}

func (dlg *sliderEditDialogState) applyLivePreview() {
	g := dlg.parent
	if g == nil || g.img == nil || dlg.charRef == nil || len(dlg.snaps) == 0 {
		return
	}
	c := dlg.charRef
	var cm *binols.CompuMethod
	if g.ecu != nil {
		if m, ok := g.ecu.CompuMethods[c.Conversion]; ok && m.TieneLinear {
			cm = &m
		}
	}
	for _, s := range dlg.snaps {
		var targetPhys float64
		switch dlg.mode {
		case 0: // %
			targetPhys = s.origPhys * (1.0 + dlg.sliderVal/100.0)
		case 1: // Δ
			targetPhys = s.origPhys + dlg.sliderVal
		default: // Abs
			targetPhys = dlg.sliderVal
		}
		targetRaw := targetPhys
		if cm != nil && math.Abs(cm.CoeffsLinear[0]) > 1e-12 {
			targetRaw = (targetPhys - cm.CoeffsLinear[1]) / cm.CoeffsLinear[0]
		}
		_ = binols.EscribirValorReal(g.img, s.addr, c.Format, c.ByteOrder, targetRaw)
	}
	if g.canvas != 0 {
		fnInvalidateRect.Call(uintptr(g.canvas), 0, 0)
	}
	g.notificarVistasFlotantes()
}

func (dlg *sliderEditDialogState) commitUndo() {
	g := dlg.parent
	if g == nil || g.img == nil || len(dlg.snaps) == 0 {
		dlg.committed = true
		return
	}
	var patches []editPatch
	for _, s := range dlg.snaps {
		cur, err := g.img.Read(s.addr, len(s.origRaw))
		if err != nil {
			continue
		}
		same := true
		for i := range cur {
			if cur[i] != s.origRaw[i] {
				same = false
				break
			}
		}
		if !same {
			patches = append(patches, editPatch{
				addr:    s.addr,
				antes:   append([]byte(nil), s.origRaw...),
				despues: append([]byte(nil), cur...),
			})
		}
	}
	if len(patches) > 0 {
		g.dirty = true
		g.registrarEdicionPatches(patches, "SliderEdit")
		g.programarAutosave()
	}
	dlg.committed = true
}

func (dlg *sliderEditDialogState) setMode(m int) {
	dlg.mode = m
	switch m {
	case 0:
		dlg.minVal, dlg.maxVal, dlg.sliderVal = -50, 50, 0
	case 1:
		dlg.minVal, dlg.maxVal, dlg.sliderVal = -500, 500, 0
	default:
		base := 100.0
		if len(dlg.snaps) > 0 {
			base = dlg.snaps[0].origPhys
		}
		span := math.Max(100, math.Abs(base)*0.5)
		dlg.minVal, dlg.maxVal, dlg.sliderVal = base-span, base+span, base
	}
	dlg.restoreSnapshot()
	for _, h := range []syscall.Handle{dlg.btnPct, dlg.btnDelta, dlg.btnAbs} {
		fnInvalidateRect.Call(uintptr(h), 0, 1)
	}
	fnInvalidateRect.Call(uintptr(dlg.hwnd), 0, 0)
}

func (dlg *sliderEditDialogState) relayout() {
	if dlg == nil || dlg.hwnd == 0 {
		return
	}
	var rc gRect
	fnGetClientRect.Call(uintptr(dlg.hwnd), uintptr(unsafe.Pointer(&rc)))
	cw, ch := rc.Right-rc.Left, rc.Bottom-rc.Top
	if cw < 480 || ch < 210 {
		return
	}
	const pad = int32(16)
	colW := (cw - 2*pad - 16) / 3
	fnMoveWindow.Call(uintptr(dlg.btnPct), uintptr(pad), 14, uintptr(colW), 28, 1)
	fnMoveWindow.Call(uintptr(dlg.btnDelta), uintptr(pad+colW+8), 14, uintptr(colW), 28, 1)
	fnMoveWindow.Call(uintptr(dlg.btnAbs), uintptr(pad+2*(colW+8)), 14, uintptr(cw-pad-(pad+2*(colW+8))), 28, 1)

	footY := ch - 44
	fnMoveWindow.Call(uintptr(dlg.btnReset), uintptr(pad), uintptr(footY), 150, 30, 1)
	fnMoveWindow.Call(uintptr(dlg.btnCancel), uintptr(cw-pad-128), uintptr(footY), 128, 30, 1)
	fnMoveWindow.Call(uintptr(dlg.btnCommit), uintptr(cw-pad-128-8-132), uintptr(footY), 132, 30, 1)

	dlg.trackRect = gRect{Left: pad + 20, Top: 108, Right: cw - pad - 20, Bottom: 136}
	fnInvalidateRect.Call(uintptr(dlg.hwnd), 0, 0)
}

func (dlg *sliderEditDialogState) updateSliderFromX(x int32) {
	trR := dlg.trackRect
	if trR.Right <= trR.Left {
		return
	}
	t := float64(x-trR.Left) / float64(trR.Right-trR.Left)
	if t < 0 {
		t = 0
	} else if t > 1 {
		t = 1
	}
	dlg.sliderVal = dlg.minVal + t*(dlg.maxVal-dlg.minVal)
	dlg.applyLivePreview()
	fnInvalidateRect.Call(uintptr(dlg.hwnd), 0, 0)
}

func sliderEditDlgWndProc(hwnd syscall.Handle, msg uint32, wParam, lParam uintptr) uintptr {
	dlg := activeSliderEditDlg
	if dlg == nil || dlg.hwnd != hwnd {
		r, _, _ := fnDefWindowProcW.Call(uintptr(hwnd), uintptr(msg), wParam, lParam)
		return r
	}
	g := dlg.parent
	switch msg {
	case gWMGetMinMaxInfo:
		if lParam != 0 {
			mmi := (*aiMinMaxInfo)(ptrFromLParam(lParam))
			mmi.MinTrackSize.X = 560
			mmi.MinTrackSize.Y = 250
			return 0
		}
	case gWMSize:
		dlg.relayout()
		return 0
	case gWMEraseBkgnd:
		return 1
	case gWMDrawItem:
		if lParam != 0 {
			dis := (*drawItemStruct)(ptrFromLParam(lParam))
			isP := (dis.ctlID == idSldModePct && dlg.mode == 0) ||
				(dis.ctlID == idSldModeDelta && dlg.mode == 1) ||
				(dis.ctlID == idSldModeAbs && dlg.mode == 2) ||
				dis.ctlID == idSldBtnCommit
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

				valStr := fmt.Sprintf("%+.1f%%", dlg.sliderVal)
				if dlg.mode == 1 {
					valStr = fmt.Sprintf("%+.2f", dlg.sliderVal)
				} else if dlg.mode == 2 {
					valStr = fmt.Sprintf("= %.2f", dlg.sliderVal)
				}
				info := fmt.Sprintf(tr("sld_live_fmt", "Selection: %d cell(s)  |  Live value: %s"), len(dlg.snaps), valStr)
				drawTextAt(dc, g.fontMono, info, 16, 56, cw-16, 86, th.Accent.r, th.Accent.g, th.Accent.b, gDTCenter|gDTVCenter|gDTSingleLine|0x00000800)

				// Track & thumb
				trR := dlg.trackRect
				cy := (trR.Top + trR.Bottom) / 2
				fillSolidRect(dc, trR.Left, cy-4, trR.Right, cy+4, th.Panel.r, th.Panel.g, th.Panel.b)
				frameSolidRect(dc, trR.Left, cy-4, trR.Right, cy+4, th.Border.r, th.Border.g, th.Border.b)
				ratio := 0.5
				if dlg.maxVal > dlg.minVal {
					ratio = (dlg.sliderVal - dlg.minVal) / (dlg.maxVal - dlg.minVal)
				}
				thumbX := trR.Left + int32(ratio*float64(trR.Right-trR.Left))
				fillSolidRect(dc, trR.Left, cy-3, thumbX, cy+3, th.Accent.r, th.Accent.g, th.Accent.b)
				fillSolidRect(dc, thumbX-8, trR.Top+2, thumbX+8, trR.Bottom-2, th.Accent.r, th.Accent.g, th.Accent.b)
				frameSolidRect(dc, thumbX-8, trR.Top+2, thumbX+8, trR.Bottom-2, 0xFF, 0xFF, 0xFF)

				drawTextAt(dc, g.fontMono, fmt.Sprintf("%.0f", dlg.minVal), trR.Left, trR.Bottom+6, trR.Left+90, trR.Bottom+26, th.Muted.r, th.Muted.g, th.Muted.b, gDTLeft|gDTVCenter|gDTSingleLine)
				drawTextAt(dc, g.fontMono, fmt.Sprintf("%.0f", dlg.maxVal), trR.Right-90, trR.Bottom+6, trR.Right, trR.Bottom+26, th.Muted.r, th.Muted.g, th.Muted.b, gDTRight|gDTVCenter|gDTSingleLine)

				fnBitBlt.Call(hdc, 0, 0, uintptr(cw), uintptr(ch), mdc, 0, 0, gSRCCOPY)
				fnSelectObject.Call(mdc, oldB)
				fnDeleteObject.Call(mbm)
				fnDeleteDC.Call(mdc)
			}
			fnEndPaint.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&ps)))
		}
		return 0
	case gWMLButtonDown:
		x := int32(int16(lParam & 0xFFFF))
		y := int32(int16((lParam >> 16) & 0xFFFF))
		if y >= dlg.trackRect.Top-10 && y <= dlg.trackRect.Bottom+10 {
			dlg.dragging = true
			fnSetCapture.Call(uintptr(hwnd))
			dlg.updateSliderFromX(x)
			return 0
		}
	case gWMMouseMove:
		if dlg.dragging {
			x := int32(int16(lParam & 0xFFFF))
			dlg.updateSliderFromX(x)
			return 0
		}
	case gWMLButtonUp:
		if dlg.dragging {
			dlg.dragging = false
			fnReleaseCapture.Call()
			return 0
		}
	case gWMCommand:
		switch uint32(wParam & 0xFFFF) {
		case idSldModePct:
			dlg.setMode(0)
			return 0
		case idSldModeDelta:
			dlg.setMode(1)
			return 0
		case idSldModeAbs:
			dlg.setMode(2)
			return 0
		case idSldBtnReset:
			dlg.sliderVal = 0
			dlg.restoreSnapshot()
			fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			return 0
		case idSldBtnCommit:
			dlg.commitUndo()
			fnDestroyWindow.Call(uintptr(hwnd))
			return 0
		case idSldBtnCancel:
			dlg.restoreSnapshot()
			fnDestroyWindow.Call(uintptr(hwnd))
			return 0
		}
	case gWMClose:
		if !dlg.committed {
			dlg.restoreSnapshot()
		}
		fnDestroyWindow.Call(uintptr(hwnd))
		return 0
	case gWMDestroy:
		if !dlg.committed {
			dlg.restoreSnapshot()
		}
		activeSliderEditDlg = nil
		return 0
	}
	r, _, _ := fnDefWindowProcW.Call(uintptr(hwnd), uintptr(msg), wParam, lParam)
	return r
}

// ==================== 2. MULTI-MAP BULK EDIT ====================

type bulkEditDialogState struct {
	parent     *guiAppState
	hwnd       syscall.Handle
	selected   map[int]bool
	filtered   []int
	scroll     int
	statusText string

	lblFilter syscall.Handle
	edtFilter syscall.Handle
	lblExpr   syscall.Handle
	edtExpr   syscall.Handle
	btnAll    syscall.Handle
	btnNone   syscall.Handle
	btnApply  syscall.Handle
	btnClose  syscall.Handle

	listRect gRect
	vScroll  darkVScrollBar
}

var activeBulkEditDlg *bulkEditDialogState

func (g *guiAppState) abrirDialogoBulkEdit() {
	if activeBulkEditDlg != nil && activeBulkEditDlg.hwnd != 0 {
		fnShowWindow.Call(uintptr(activeBulkEditDlg.hwnd), 9) // SW_RESTORE
		fnSetFocus.Call(uintptr(activeBulkEditDlg.hwnd))
		return
	}

	cls := utf16Ptr("BinolsBulkEditDlgClass")
	hCur, _, _ := fnLoadCursorW.Call(0, gIDCArrow)
	hIconBig, hIconSm := crearIconosPikachu()
	wc := gWndClassExW{
		cbSize:        uint32(unsafe.Sizeof(gWndClassExW{})),
		lpfnWndProc:   syscall.NewCallback(bulkEditDlgWndProc),
		hInstance:     g.hInst,
		hIcon:         hIconBig,
		hCursor:       syscall.Handle(hCur),
		hbrBackground: g.brushBg,
		lpszClassName: cls,
		hIconSm:       hIconSm,
	}
	fnRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	dlg := &bulkEditDialogState{
		parent:   g,
		selected: map[int]bool{},
	}
	if g.selCharIdx >= 0 {
		dlg.selected[g.selCharIdx] = true
	}
	activeBulkEditDlg = dlg

	style := uint32(gWSOverlappedWindow | gWSVisible | gWSClipChildren)
	dlgW, dlgH := ajustarTamanoVentanaCliente(860, 520, style, 0)
	px, py := centrarVentanaSobrePadre(g.hwnd, dlgW, dlgH)

	hwnd, _, _ := fnCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(cls)),
		uintptr(unsafe.Pointer(utf16Ptr("Binols 7.3.2 — "+tr("blk_dlg_title", "Multi-Map Bulk Edit (Atomic Transaction)")))),
		uintptr(style),
		uintptr(px), uintptr(py), uintptr(dlgW), uintptr(dlgH),
		uintptr(g.hwnd), 0, uintptr(g.hInst), 0,
	)
	if hwnd == 0 {
		activeBulkEditDlg = nil
		return
	}
	dlg.hwnd = syscall.Handle(hwnd)
	activarBarraTituloOscura(dlg.hwnd)
	aplicarIconoVentanaPikachu(dlg.hwnd, hIconBig, hIconSm)

	mkLbl := func(txt string, x, y, w, h int32) syscall.Handle {
		ch, _, _ := fnCreateWindowExW.Call(0,
			uintptr(unsafe.Pointer(utf16Ptr("STATIC"))),
			uintptr(unsafe.Pointer(utf16Ptr(txt))),
			gWSChild|gWSVisible|0x0080,
			uintptr(x), uintptr(y), uintptr(w), uintptr(h),
			uintptr(dlg.hwnd), 0, uintptr(g.hInst), 0)
		fnSendMessageW.Call(ch, gWMSetFont, uintptr(g.fontUI), 1)
		return syscall.Handle(ch)
	}
	mkEdt := func(txt string, x, y, w, h int32, id uintptr) syscall.Handle {
		ch, _, _ := fnCreateWindowExW.Call(0,
			uintptr(unsafe.Pointer(utf16Ptr("EDIT"))),
			uintptr(unsafe.Pointer(utf16Ptr(txt))),
			gWSChild|gWSVisible|gWSTabStop|gWSBorder|gESAutoHScroll,
			uintptr(x), uintptr(y), uintptr(w), uintptr(h),
			uintptr(dlg.hwnd), id, uintptr(g.hInst), 0)
		fnSendMessageW.Call(ch, gWMSetFont, uintptr(g.fontMono), 1)
		return syscall.Handle(ch)
	}
	mkBtn := func(txt string, x, y, w, h int32, id uintptr) syscall.Handle {
		ch, _, _ := fnCreateWindowExW.Call(0,
			uintptr(unsafe.Pointer(utf16Ptr("BUTTON"))),
			uintptr(unsafe.Pointer(utf16Ptr(txt))),
			gWSChild|gWSVisible|gWSTabStop|gBSOwnerDraw,
			uintptr(x), uintptr(y), uintptr(w), uintptr(h),
			uintptr(dlg.hwnd), id, uintptr(g.hInst), 0)
		fnSendMessageW.Call(ch, gWMSetFont, uintptr(g.fontUI), 1)
		return syscall.Handle(ch)
	}

	dlg.lblFilter = mkLbl(tr("blk_filter_lbl", "Filter maps:"), 16, 18, 140, 22)
	dlg.edtFilter = mkEdt("", 162, 14, 240, 26, idBlkEdtFilter)
	dlg.lblExpr = mkLbl(tr("blk_expr_lbl", "Expression (+5%, +50, =0):"), 412, 18, 250, 22)
	dlg.edtExpr = mkEdt("+5%", 668, 14, 176, 26, idBlkEdtExpr)

	dlg.btnAll = mkBtn(tr("kp_btn_all", "All"), 16, 476, 120, 30, idBlkBtnAll)
	dlg.btnNone = mkBtn(tr("kp_btn_none", "None"), 144, 476, 120, 30, idBlkBtnNone)
	dlg.btnApply = mkBtn(tr("blk_btn_apply", "Apply to Selected (Safe)"), 474, 476, 242, 30, idBlkBtnApply)
	dlg.btnClose = mkBtn(tr("btn_close", "Close"), 724, 476, 120, 30, idBlkBtnClose)

	dlg.refreshFilter()
	dlg.relayout()
	fnShowWindow.Call(uintptr(dlg.hwnd), gSWShow)
	fnUpdateWindow.Call(uintptr(dlg.hwnd))
}

func (dlg *bulkEditDialogState) refreshFilter() {
	dlg.filtered = nil
	if dlg.parent == nil || dlg.parent.ecu == nil {
		dlg.statusText = tr("no_items", "No items loaded")
		return
	}
	q := strings.ToUpper(strings.TrimSpace(getCtrlText(dlg.edtFilter)))
	for i, c := range dlg.parent.ecu.Caracteristicas {
		if q == "" || strings.Contains(strings.ToUpper(c.Nombre), q) || strings.Contains(strings.ToUpper(c.Descripcion), q) {
			dlg.filtered = append(dlg.filtered, i)
		}
	}
	dlg.scroll = clampScrollPos(dlg.scroll, dlg.visibleRows(), len(dlg.filtered))
	dlg.updateStatus()
	if dlg.hwnd != 0 {
		fnInvalidateRect.Call(uintptr(dlg.hwnd), 0, 0)
	}
}

func (dlg *bulkEditDialogState) updateStatus() {
	cnt := 0
	for _, v := range dlg.selected {
		if v {
			cnt++
		}
	}
	dlg.statusText = fmt.Sprintf(tr("blk_sel_fmt", "Selected: %d map(s) | Showing: %d"), cnt, len(dlg.filtered))
}

func (dlg *bulkEditDialogState) applyBulkExpression() {
	g := dlg.parent
	if g == nil || g.img == nil || g.ecu == nil {
		return
	}
	expr := strings.TrimSpace(getCtrlText(dlg.edtExpr))
	if expr == "" {
		return
	}
	var targets []int
	var rows []riskyPreviewRow
	for idx, sel := range dlg.selected {
		if sel && idx >= 0 && idx < len(g.ecu.Caracteristicas) {
			targets = append(targets, idx)
			c := g.ecu.Caracteristicas[idx]
			addrTxt := "-"
			if c.Address != nil {
				addrTxt = fmt.Sprintf("0x%06X", *c.Address)
			}
			if len(rows) < 120 {
				rows = append(rows, riskyPreviewRow{
					Item:   c.Nombre,
					Addr:   addrTxt,
					Before: "Map",
					After:  expr,
					Delta:  "Bulk Edit",
				})
			}
		}
	}
	if len(targets) == 0 {
		return
	}
	spec := riskyChangeSpec{
		OperationName:   fmt.Sprintf("Bulk Edit (%s)", expr),
		ImpactMaps:      len(targets),
		DefaultSnapshot: true,
		Rows:            rows,
	}
	confirmed, autoSnap := g.confirmarCambioDeRiesgoGUI(spec)
	if !confirmed {
		return
	}
	modCells := 0
	err := g.ejecutarTransaccionConRollback(spec.OperationName, autoSnap, func(_ func(int, string) bool) error {
		for _, idx := range targets {
			c := &g.ecu.Caracteristicas[idx]
			if c.Address == nil {
				continue
			}
			off := *c.Address
			if r, ok := g.ecu.ResolverDireccion(g.img, *c.Address); ok {
				off = r
			}
			rowsN, colsN, elemSz, _ := mapCellDimsAndSpan(c)
			var cm *binols.CompuMethod
			if m, ok := g.ecu.CompuMethods[c.Conversion]; ok && m.TieneLinear {
				cm = &m
			}
			for k := 0; k < rowsN*colsN; k++ {
				addr := off + uint64(k*elemSz)
				v, err2 := binols.LeerValor(g.img, addr, c.Format, c.ByteOrder, c.Format.Tamano())
				if err2 != nil {
					continue
				}
				rv := float64(v.Entero)
				if v.Kind == binols.ValorReal {
					rv = v.Real
				}
				phys := rv
				if cm != nil {
					phys = rv*cm.CoeffsLinear[0] + cm.CoeffsLinear[1]
				}
				nv, okE := evaluarExpresionBulk(phys, expr)
				if !okE {
					return fmt.Errorf("invalid expression: %s", expr)
				}
				traw := nv
				if cm != nil && math.Abs(cm.CoeffsLinear[0]) > 1e-12 {
					traw = (nv - cm.CoeffsLinear[1]) / cm.CoeffsLinear[0]
				}
				if werr := binols.EscribirValorReal(g.img, addr, c.Format, c.ByteOrder, traw); werr == nil {
					modCells++
				}
			}
		}
		return nil
	})
	if err != nil {
		dlg.statusText = err.Error()
	} else {
		dlg.statusText = fmt.Sprintf("Bulk Edit OK: %d map(s), %d cell(s)", len(targets), modCells)
		g.notificarVistasFlotantes()
	}
	fnInvalidateRect.Call(uintptr(dlg.hwnd), 0, 0)
}

func evaluarExpresionBulk(cur float64, expr string) (float64, bool) {
	s := strings.TrimSpace(expr)
	if strings.HasSuffix(s, "%") {
		num, err := strconv.ParseFloat(strings.TrimSpace(strings.TrimSuffix(s, "%")), 64)
		if err != nil {
			return 0, false
		}
		return cur * (1.0 + num/100.0), true
	}
	if strings.HasPrefix(s, "=") {
		num, err := strconv.ParseFloat(strings.TrimSpace(s[1:]), 64)
		return num, err == nil
	}
	if strings.HasPrefix(s, "*") {
		num, err := strconv.ParseFloat(strings.TrimSpace(s[1:]), 64)
		return cur * num, err == nil
	}
	if strings.HasPrefix(s, "/") {
		num, err := strconv.ParseFloat(strings.TrimSpace(s[1:]), 64)
		if err != nil || math.Abs(num) < 1e-12 {
			return 0, false
		}
		return cur / num, true
	}
	if strings.HasPrefix(s, "+") || strings.HasPrefix(s, "-") {
		num, err := strconv.ParseFloat(s, 64)
		return cur + num, err == nil
	}
	num, err := strconv.ParseFloat(s, 64)
	return num, err == nil
}

func (dlg *bulkEditDialogState) visibleRows() int {
	vis := int((dlg.listRect.Bottom - (dlg.listRect.Top + 26)) / 24)
	if vis < 1 {
		vis = 1
	}
	return vis
}

func (dlg *bulkEditDialogState) relayout() {
	if dlg == nil || dlg.hwnd == 0 {
		return
	}
	var rc gRect
	fnGetClientRect.Call(uintptr(dlg.hwnd), uintptr(unsafe.Pointer(&rc)))
	cw, ch := rc.Right-rc.Left, rc.Bottom-rc.Top
	if cw < 700 || ch < 360 {
		return
	}
	const pad = int32(16)
	fnMoveWindow.Call(uintptr(dlg.lblFilter), uintptr(pad), 18, 140, 22, 1)
	fltW := (cw - 2*pad - 140 - 250 - 160 - 24)
	if fltW < 140 {
		fltW = 140
	}
	fnMoveWindow.Call(uintptr(dlg.edtFilter), uintptr(pad+146), 14, uintptr(fltW), 26, 1)
	exprLblX := pad + 146 + fltW + 10
	fnMoveWindow.Call(uintptr(dlg.lblExpr), uintptr(exprLblX), 18, 250, 22, 1)
	exprX := exprLblX + 256
	fnMoveWindow.Call(uintptr(dlg.edtExpr), uintptr(exprX), 14, uintptr(cw-pad-exprX), 26, 1)

	footY := ch - 44
	fnMoveWindow.Call(uintptr(dlg.btnAll), uintptr(pad), uintptr(footY), 120, 30, 1)
	fnMoveWindow.Call(uintptr(dlg.btnNone), uintptr(pad+128), uintptr(footY), 120, 30, 1)
	fnMoveWindow.Call(uintptr(dlg.btnClose), uintptr(cw-pad-120), uintptr(footY), 120, 30, 1)
	fnMoveWindow.Call(uintptr(dlg.btnApply), uintptr(cw-pad-120-8-252), uintptr(footY), 252, 30, 1)

	listBot := footY - 28
	if listBot < 180 {
		listBot = 180
	}
	dlg.listRect = gRect{Left: pad, Top: 52, Right: cw - pad, Bottom: listBot}
	dlg.scroll = clampScrollPos(dlg.scroll, dlg.visibleRows(), len(dlg.filtered))
	fnInvalidateRect.Call(uintptr(dlg.hwnd), 0, 0)
}

func bulkEditDlgWndProc(hwnd syscall.Handle, msg uint32, wParam, lParam uintptr) uintptr {
	dlg := activeBulkEditDlg
	if dlg == nil || dlg.hwnd != hwnd {
		r, _, _ := fnDefWindowProcW.Call(uintptr(hwnd), uintptr(msg), wParam, lParam)
		return r
	}
	g := dlg.parent
	switch msg {
	case gWMGetMinMaxInfo:
		if lParam != 0 {
			mmi := (*aiMinMaxInfo)(ptrFromLParam(lParam))
			mmi.MinTrackSize.X = 800
			mmi.MinTrackSize.Y = 420
			return 0
		}
	case gWMSize:
		dlg.relayout()
		return 0
	case gWMEraseBkgnd:
		return 1
	case gWMCtlColorStatic:
		th := currentTheme()
		fnSetTextColor.Call(wParam, gRGB(th.Text.r, th.Text.g, th.Text.b))
		fnSetBkColor.Call(wParam, gRGB(th.Bg.r, th.Bg.g, th.Bg.b))
		return uintptr(g.brushBg)
	case gWMCtlColorEdit:
		th := currentTheme()
		edBg := darkenRGB(th.Bg, 0.12)
		fnSetTextColor.Call(wParam, gRGB(th.Text.r, th.Text.g, th.Text.b))
		fnSetBkColor.Call(wParam, gRGB(edBg.r, edBg.g, edBg.b))
		return uintptr(g.brushEditor)
	case gWMDrawItem:
		if lParam != 0 {
			dis := (*drawItemStruct)(ptrFromLParam(lParam))
			dibujarBotonDialogoOscuro(dis, dis.ctlID == idBlkBtnApply, false, g.fontUI)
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

				lr := dlg.listRect
				listBg := darkenRGB(th.Bg, 0.16)
				fillSolidRect(dc, lr.Left, lr.Top, lr.Right, lr.Bottom, listBg.r, listBg.g, listBg.b)
				frameSolidRect(dc, lr.Left, lr.Top, lr.Right, lr.Bottom, th.Border.r, th.Border.g, th.Border.b)
				fillSolidRect(dc, lr.Left+1, lr.Top+1, lr.Right-1, lr.Top+26, th.Panel.r, th.Panel.g, th.Panel.b)
				drawTextAt(dc, g.fontMono, tr("blk_list_hdr", "Sel | Map Name                      | Addr     | Dims  | Unit"),
					lr.Left+10, lr.Top+1, lr.Right-20, lr.Top+26, th.Muted.r, th.Muted.g, th.Muted.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000|0x00000800)

				total := len(dlg.filtered)
				vis := dlg.visibleRows()
				rightLim := lr.Right - 16
				for i := 0; i < vis && dlg.scroll+i < total; i++ {
					cIdx := dlg.filtered[dlg.scroll+i]
					c := g.ecu.Caracteristicas[cIdx]
					ry := lr.Top + 26 + int32(i)*24
					if i%2 == 1 {
						altBg := blendRGB(listBg, th.Panel, 0.25)
						fillSolidRect(dc, lr.Left+1, ry, rightLim, ry+24, altBg.r, altBg.g, altBg.b)
					}
					chk := "[ ]"
					col := th.Muted
					if dlg.selected[cIdx] {
						chk = "[x]"
						col = th.Text
					}
					addr := uint64(0)
					if c.Address != nil {
						addr = *c.Address
					}
					line := fmt.Sprintf("%s | %-29s | 0x%06X | %-5s | %s",
						chk, truncFase3(c.Nombre, 29), addr, formatDimsShort(c.Dims), c.Unit)
					drawTextAt(dc, g.fontMono, line, lr.Left+10, ry, rightLim-4, ry+24,
						col.r, col.g, col.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000|0x00000800)
				}
				if total > vis {
					dlg.vScroll.Draw(dc, lr.Right-15, lr.Top+26, lr.Right-1, lr.Bottom-1, dlg.scroll, vis, total)
				} else {
					dlg.vScroll.visible = false
				}
				drawTextAt(dc, g.fontUI, dlg.statusText, 16, lr.Bottom+4, cw-16, lr.Bottom+24,
					th.Accent.r, th.Accent.g, th.Accent.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000|0x00000800)

				fnBitBlt.Call(hdc, 0, 0, uintptr(cw), uintptr(ch), mdc, 0, 0, gSRCCOPY)
				fnSelectObject.Call(mdc, oldB)
				fnDeleteObject.Call(mbm)
				fnDeleteDC.Call(mdc)
			}
			fnEndPaint.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&ps)))
		}
		return 0
	case 0x020A:
		delta := int16((wParam >> 16) & 0xFFFF)
		if delta > 0 {
			dlg.scroll -= 3
		} else {
			dlg.scroll += 3
		}
		dlg.scroll = clampScrollPos(dlg.scroll, dlg.visibleRows(), len(dlg.filtered))
		fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
		return 0
	case gWMLButtonDown:
		x := int32(int16(lParam & 0xFFFF))
		y := int32(int16((lParam >> 16) & 0xFFFF))
		if handled, newPos := dlg.vScroll.OnLButtonDown(hwnd, x, y); handled {
			dlg.scroll = newPos
			fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			return 0
		}
		if x >= dlg.listRect.Left && x < dlg.listRect.Right-16 && y >= dlg.listRect.Top+26 && y < dlg.listRect.Bottom {
			row := dlg.scroll + int((y-(dlg.listRect.Top+26))/24)
			if row >= 0 && row < len(dlg.filtered) {
				cIdx := dlg.filtered[row]
				dlg.selected[cIdx] = !dlg.selected[cIdx]
				dlg.updateStatus()
				fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			}
		}
		return 0
	case gWMMouseMove:
		y := int32(int16((lParam >> 16) & 0xFFFF))
		if handled, newPos := dlg.vScroll.OnMouseMove(y); handled && newPos != dlg.scroll {
			dlg.scroll = newPos
			fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			return 0
		}
	case gWMLButtonUp:
		if dlg.vScroll.OnLButtonUp() {
			fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			return 0
		}
	case gWMCommand:
		cid := uint32(wParam & 0xFFFF)
		code := uint32((wParam >> 16) & 0xFFFF)
		if cid == idBlkEdtFilter && code == 0x0300 {
			dlg.refreshFilter()
			return 0
		}
		switch cid {
		case idBlkBtnAll:
			for _, idx := range dlg.filtered {
				dlg.selected[idx] = true
			}
			dlg.updateStatus()
			fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			return 0
		case idBlkBtnNone:
			for _, idx := range dlg.filtered {
				dlg.selected[idx] = false
			}
			dlg.updateStatus()
			fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			return 0
		case idBlkBtnApply:
			dlg.applyBulkExpression()
			return 0
		case idBlkBtnClose:
			fnDestroyWindow.Call(uintptr(hwnd))
			return 0
		}
	case gWMClose:
		fnDestroyWindow.Call(uintptr(hwnd))
		return 0
	case gWMDestroy:
		activeBulkEditDlg = nil
		return 0
	}
	r, _, _ := fnDefWindowProcW.Call(uintptr(hwnd), uintptr(msg), wParam, lParam)
	return r
}

// ==================== 3. PHYSICAL NUMERIC VALUE SEARCH ====================

type valueSearchDialogState struct {
	parent     *guiAppState
	hwnd       syscall.Handle
	searchMode int // 0=Decimal (8/16/32-bit single or sequence), 1=Hex Bytes, 2=ASCII
	fmtIdx     int // 0=UWORD, 1=SWORD, 2=UBYTE, 3=SBYTE, 4=ULONG, 5=SLONG, 6=FLOAT32
	bigEndian  bool
	hits       []binols.ValueSearchHit
	selRow     int
	scroll     int
	statusText string

	lblVal    syscall.Handle
	edtVal    syscall.Handle
	lblTol    syscall.Handle
	edtTol    syscall.Handle
	lblFac    syscall.Handle
	edtFac    syscall.Handle
	lblOff    syscall.Handle
	edtOff    syscall.Handle
	btnMode   syscall.Handle
	btnFmt    syscall.Handle
	btnEnd    syscall.Handle
	btnSearch syscall.Handle
	btnJump   syscall.Handle
	btnCreate syscall.Handle
	btnClose  syscall.Handle

	listRect gRect
	vScroll  darkVScrollBar
}

var activeValueSearchDlg *valueSearchDialogState

var valueSearchFormats = []struct {
	Name string
	Fmt  binols.ValueFormat
}{
	{"16-bit UWORD", binols.FormatUWord},
	{"16-bit SWORD", binols.FormatSWord},
	{"8-bit UBYTE", binols.FormatUByte},
	{"8-bit SBYTE", binols.FormatSByte},
	{"32-bit ULONG", binols.FormatULong},
	{"32-bit SLONG", binols.FormatSLong},
	{"32-bit FLOAT", binols.FormatFloat},
}

func (g *guiAppState) abrirDialogoBusquedaValores() {
	if activeValueSearchDlg != nil && activeValueSearchDlg.hwnd != 0 {
		fnShowWindow.Call(uintptr(activeValueSearchDlg.hwnd), 9) // SW_RESTORE
		fnSetFocus.Call(uintptr(activeValueSearchDlg.hwnd))
		return
	}

	cls := utf16Ptr("BinolsValueSearchDlgClass")
	hCur, _, _ := fnLoadCursorW.Call(0, gIDCArrow)
	hIconBig, hIconSm := crearIconosPikachu()
	wc := gWndClassExW{
		cbSize:        uint32(unsafe.Sizeof(gWndClassExW{})),
		lpfnWndProc:   syscall.NewCallback(valueSearchDlgWndProc),
		hInstance:     g.hInst,
		hIcon:         hIconBig,
		hCursor:       syscall.Handle(hCur),
		hbrBackground: g.brushBg,
		lpszClassName: cls,
		hIconSm:       hIconSm,
	}
	fnRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	// Sincronizar formato y modo inicial con el estado actual del Hexdump
	// valueSearchFormats: 0=UWORD, 1=SWORD, 2=UBYTE, 3=SBYTE, 4=ULONG, 5=SLONG, 6=FLOAT
	initFmt := 2 // 8-bit UBYTE por defecto
	if g.viewFloat {
		initFmt = 6
	} else if g.viewBits == 16 {
		if g.viewSigned {
			initFmt = 1
		} else {
			initFmt = 0
		}
	} else if g.viewBits == 32 {
		if g.viewSigned {
			initFmt = 5
		} else {
			initFmt = 4
		}
	} else if g.viewSigned {
		initFmt = 3
	}
	initMode := 0 // Decimal por defecto cuando Hexdump está en 255/Dec; Hex si está en FF
	if !g.viewDec && g.tabActiva == 3 {
		initMode = 1
	}
	dlg := &valueSearchDialogState{
		parent:     g,
		searchMode: initMode,
		fmtIdx:     initFmt,
		bigEndian:  g.viewBigEnd,
	}
	activeValueSearchDlg = dlg

	style := uint32(gWSOverlappedWindow | gWSVisible | gWSClipChildren)
	baseCW, baseCH := uiClampClientToScreen(uiPx32(990), uiPx32(540))
	dlgW, dlgH := ajustarTamanoVentanaCliente(baseCW, baseCH, style, 0)
	px, py := centrarVentanaSobrePadre(g.hwnd, dlgW, dlgH)

	hwnd, _, _ := fnCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(cls)),
		uintptr(unsafe.Pointer(utf16Ptr("Binols "+binols.AppVersion+" — "+tr("vs_dlg_title", "Physical / Raw Numeric Value Search (±Tolerance)")))),
		uintptr(style),
		uintptr(px), uintptr(py), uintptr(dlgW), uintptr(dlgH),
		uintptr(g.hwnd), 0, uintptr(g.hInst), 0,
	)
	if hwnd == 0 {
		activeValueSearchDlg = nil
		return
	}
	dlg.hwnd = syscall.Handle(hwnd)
	activarBarraTituloOscura(dlg.hwnd)
	aplicarIconoVentanaPikachu(dlg.hwnd, hIconBig, hIconSm)

	mkLbl := func(txt string, x, y, w, h int32) syscall.Handle {
		ch, _, _ := fnCreateWindowExW.Call(0,
			uintptr(unsafe.Pointer(utf16Ptr("STATIC"))),
			uintptr(unsafe.Pointer(utf16Ptr(txt))),
			gWSChild|gWSVisible|0x0080,
			uintptr(x), uintptr(y), uintptr(w), uintptr(h),
			uintptr(dlg.hwnd), 0, uintptr(g.hInst), 0)
		fnSendMessageW.Call(ch, gWMSetFont, uintptr(g.fontUI), 1)
		return syscall.Handle(ch)
	}
	mkEdt := func(txt string, x, y, w, h int32, id uintptr) syscall.Handle {
		ch, _, _ := fnCreateWindowExW.Call(0,
			uintptr(unsafe.Pointer(utf16Ptr("EDIT"))),
			uintptr(unsafe.Pointer(utf16Ptr(txt))),
			gWSChild|gWSVisible|gWSTabStop|gWSBorder|gESAutoHScroll,
			uintptr(x), uintptr(y), uintptr(w), uintptr(h),
			uintptr(dlg.hwnd), id, uintptr(g.hInst), 0)
		fnSendMessageW.Call(ch, gWMSetFont, uintptr(g.fontMono), 1)
		return syscall.Handle(ch)
	}
	mkBtn := func(txt string, x, y, w, h int32, id uintptr) syscall.Handle {
		ch, _, _ := fnCreateWindowExW.Call(0,
			uintptr(unsafe.Pointer(utf16Ptr("BUTTON"))),
			uintptr(unsafe.Pointer(utf16Ptr(txt))),
			gWSChild|gWSVisible|gWSTabStop|gBSOwnerDraw,
			uintptr(x), uintptr(y), uintptr(w), uintptr(h),
			uintptr(dlg.hwnd), id, uintptr(g.hInst), 0)
		fnSendMessageW.Call(ch, gWMSetFont, uintptr(g.fontUI), 1)
		return syscall.Handle(ch)
	}

	dlg.lblVal = mkLbl(tr("vs_val_lbl", "Value:"), 16, 18, 92, 22)
	dlg.edtVal = mkEdt("1000", 112, 14, 110, 26, idVsEdtVal)
	dlg.lblTol = mkLbl(tr("vs_tol_lbl", "±Tolerance:"), 232, 18, 132, 22)
	dlg.edtTol = mkEdt("5", 368, 14, 88, 26, idVsEdtTol)
	dlg.lblFac = mkLbl(tr("vs_fac_lbl", "Factor:"), 466, 18, 86, 22)
	dlg.edtFac = mkEdt("1.0", 556, 14, 90, 26, idVsEdtFac)
	dlg.lblOff = mkLbl(tr("vs_off_lbl", "Offset:"), 656, 18, 86, 22)
	dlg.edtOff = mkEdt("0", 746, 14, 158, 26, idVsEdtOff)

	dlg.btnMode = mkBtn(dlg.modeLabel(), 16, 50, 210, 28, idVsBtnMode)
	dlg.btnFmt = mkBtn(dlg.fmtLabel(), 234, 50, 220, 28, idVsBtnFmt)
	dlg.btnEnd = mkBtn(dlg.endLabel(), 462, 50, 230, 28, idVsBtnEnd)
	dlg.btnSearch = mkBtn(tr("vs_btn_search", "Search Entire ROM"), 700, 50, 244, 28, idVsBtnSearch)

	dlg.btnJump = mkBtn(tr("vs_btn_jump", "Jump in Hexdump"), 16, 496, 224, 30, idVsBtnJump)
	dlg.btnCreate = mkBtn(tr("vs_btn_create", "Create Map Here (K)"), 248, 496, 250, 30, idVsBtnCreate)
	dlg.btnClose = mkBtn(tr("btn_close", "Close"), 824, 496, 120, 30, idVsBtnClose)

	dlg.relayout()
	fnShowWindow.Call(uintptr(dlg.hwnd), gSWShow)
	fnUpdateWindow.Call(uintptr(dlg.hwnd))
	fnSetFocus.Call(uintptr(dlg.edtVal))
}

func (dlg *valueSearchDialogState) modeLabel() string {
	switch dlg.searchMode {
	case 1:
		return tr("vs_mode_hex", "Mode: Hex Bytes")
	case 2:
		return tr("vs_mode_ascii", "Mode: ASCII")
	default:
		return tr("vs_mode_dec", "Mode: Decimal (8/16/32)")
	}
}

func (dlg *valueSearchDialogState) fmtLabel() string {
	return tr("vs_fmt_prefix", "Format: ") + valueSearchFormats[dlg.fmtIdx].Name
}

func (dlg *valueSearchDialogState) endLabel() string {
	if dlg.bigEndian {
		return "Endian: HiLo (Big Endian)"
	}
	return "Endian: LoHi (Little Endian)"
}

func parseHexBytePatternSearch(raw string) ([]byte, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return nil, false
	}
	low := strings.ToLower(s)
	explicitHex := false
	if strings.HasPrefix(low, "hex:") {
		s = strings.TrimSpace(s[4:])
		explicitHex = true
	} else if strings.HasPrefix(low, "0x") && !strings.ContainsAny(s, " .") {
		s = s[2:]
		explicitHex = true
	} else if strings.Contains(s, " ") {
		// Secuencia tipo "FA 00 70 6E"
		parts := strings.Fields(s)
		if len(parts) >= 2 {
			allHex := true
			out := make([]byte, 0, len(parts))
			for _, p := range parts {
				p = strings.TrimPrefix(strings.TrimPrefix(p, "0x"), "0X")
				if len(p) != 2 {
					allHex = false
					break
				}
				v, err := strconv.ParseUint(p, 16, 8)
				if err != nil {
					allHex = false
					break
				}
				out = append(out, byte(v))
			}
			if allHex && len(out) > 0 {
				return out, true
			}
		}
	}
	if !explicitHex {
		return nil, false
	}
	clean := strings.NewReplacer(" ", "", "-", "", ":", "").Replace(s)
	if len(clean) == 0 || len(clean)%2 != 0 {
		return nil, false
	}
	out := make([]byte, len(clean)/2)
	for i := 0; i < len(out); i++ {
		v, err := strconv.ParseUint(clean[i*2:i*2+2], 16, 8)
		if err != nil {
			return nil, false
		}
		out[i] = byte(v)
	}
	return out, true
}

// buscarSecuenciaDecimalROM busca una secuencia de N valores decimales consecutivos en 8/16/32-bit
// (ej. "515 1284 3340" en 16-bit LoHi/HiLo o "10 20 30" en 8-bit) con tolerancia ±tol y factor/offset.
func buscarSecuenciaDecimalROM(img *binols.MemoryImage, ecu *binols.Ecu, targets []float64, fmtVal binols.ValueFormat, bigEnd bool, fac, off, tol float64) []binols.ValueSearchHit {
	if img == nil || len(targets) == 0 {
		return nil
	}
	sz := fmtVal.Tamano()
	if sz < 1 || sz > 4 {
		sz = 2
	}
	if fac == 0 {
		fac = 1.0
	}
	tol = math.Abs(tol)
	seqBytes := len(targets) * sz
	hits := make([]binols.ValueSearchHit, 0, 64)
	readVal := func(win []byte) float64 {
		switch fmtVal {
		case binols.FormatUByte:
			return float64(win[0])
		case binols.FormatSByte:
			return float64(int8(win[0]))
		case binols.FormatUWord:
			if bigEnd {
				return float64(binary.BigEndian.Uint16(win))
			}
			return float64(binary.LittleEndian.Uint16(win))
		case binols.FormatSWord:
			if bigEnd {
				return float64(int16(binary.BigEndian.Uint16(win)))
			}
			return float64(int16(binary.LittleEndian.Uint16(win)))
		case binols.FormatULong:
			if bigEnd {
				return float64(binary.BigEndian.Uint32(win))
			}
			return float64(binary.LittleEndian.Uint32(win))
		case binols.FormatSLong:
			if bigEnd {
				return float64(int32(binary.BigEndian.Uint32(win)))
			}
			return float64(int32(binary.LittleEndian.Uint32(win)))
		case binols.FormatFloat:
			var u uint32
			if bigEnd {
				u = binary.BigEndian.Uint32(win)
			} else {
				u = binary.LittleEndian.Uint32(win)
			}
			return float64(math.Float32frombits(u))
		default:
			return float64(win[0])
		}
	}
	for _, seg := range img.Segmentos {
		b := seg.Bytes
		for pos := 0; pos+seqBytes <= len(b) && len(hits) < 500; pos++ {
			ok := true
			firstRaw := 0.0
			firstPhys := 0.0
			for k, want := range targets {
				rv := readVal(b[pos+k*sz : pos+(k+1)*sz])
				pv := rv*fac + off
				if math.IsNaN(pv) || math.Abs(pv-want) > tol+1e-9 {
					ok = false
					break
				}
				if k == 0 {
					firstRaw = rv
					firstPhys = pv
				}
			}
			if ok {
				hexLim := seqBytes
				if hexLim > 8 {
					hexLim = 8
				}
				hexParts := make([]string, hexLim)
				for k := 0; k < hexLim; k++ {
					hexParts[k] = fmt.Sprintf("%02X", b[pos+k])
				}
				hits = append(hits, binols.ValueSearchHit{
					Addr:      seg.Inicio + uint64(pos),
					RawValue:  firstRaw,
					PhysValue: firstPhys,
					Delta:     firstPhys - targets[0],
					HexBytes:  strings.Join(hexParts, " "),
					MapName:   fmt.Sprintf("DEC %s (%d)", fmtVal.Nombre(), len(targets)),
				})
			}
		}
	}
	return hits
}

func (dlg *valueSearchDialogState) runSearch() {
	g := dlg.parent
	if g == nil || g.img == nil {
		dlg.statusText = tr("st_open_bin_first", "Open a main binary (Ctrl+B) first.")
		fnInvalidateRect.Call(uintptr(dlg.hwnd), 0, 0)
		return
	}
	qRaw := strings.TrimSpace(getCtrlText(dlg.edtVal))
	// 1) Prefijos explícitos (ascii: / "..." / hex: / 0x...) o modo Hex/ASCII seleccionado
	var seq []byte
	seqLabel := ""
	lowQ := strings.ToLower(qRaw)
	if strings.HasPrefix(lowQ, "ascii:") {
		seq = []byte(qRaw[6:])
		seqLabel = qRaw
	} else if len(qRaw) >= 2 && qRaw[0] == '"' && qRaw[len(qRaw)-1] == '"' {
		seq = []byte(qRaw[1 : len(qRaw)-1])
		seqLabel = qRaw
	} else if dlg.searchMode == 2 && qRaw != "" {
		seq = []byte(qRaw)
		seqLabel = "ASCII:" + qRaw
	} else if dlg.searchMode == 1 || strings.HasPrefix(lowQ, "hex:") || strings.HasPrefix(lowQ, "0x") {
		if pat, okH := parseHexBytePatternSearch(qRaw); okH {
			seq = pat
			seqLabel = strings.ToUpper(qRaw)
		} else if dlg.searchMode == 1 {
			if pat2, okH2 := parseHexBytePatternSearch("hex:" + qRaw); okH2 {
				seq = pat2
				seqLabel = strings.ToUpper(qRaw)
			}
		}
	}
	if len(seq) > 0 {
		var hits []binols.ValueSearchHit
		for _, seg := range g.img.Segmentos {
			b := seg.Bytes
			for off := 0; off+len(seq) <= len(b) && len(hits) < 500; off++ {
				if bytes.Equal(b[off:off+len(seq)], seq) {
					hexParts := make([]string, len(seq))
					for k, sb := range seq {
						hexParts[k] = fmt.Sprintf("%02X", sb)
					}
					hits = append(hits, binols.ValueSearchHit{
						Addr:      seg.Inicio + uint64(off),
						RawValue:  float64(b[off]),
						PhysValue: float64(b[off]),
						HexBytes:  strings.Join(hexParts, " "),
						MapName:   fmt.Sprintf("HEX (%d B)", len(seq)),
					})
				}
			}
		}
		dlg.hits = hits
		dlg.selRow = 0
		dlg.scroll = 0
		dlg.statusText = fmt.Sprintf(tr("vs_hits_seq", "Encontradas %d coincidencias para '%s'"), len(hits), seqLabel)
		fnInvalidateRect.Call(uintptr(dlg.hwnd), 0, 0)
		return
	}

	tol, _ := strconv.ParseFloat(strings.TrimSpace(getCtrlText(dlg.edtTol)), 64)
	fac, errF := strconv.ParseFloat(strings.TrimSpace(getCtrlText(dlg.edtFac)), 64)
	if errF != nil || fac == 0 {
		fac = 1.0
	}
	off, _ := strconv.ParseFloat(strings.TrimSpace(getCtrlText(dlg.edtOff)), 64)

	// 2) Secuencia decimal de múltiples valores separados por espacio/coma (ej. "515 1284 3340" o "10 20 30")
	fields := strings.FieldsFunc(qRaw, func(r rune) bool { return r == ' ' || r == ',' || r == ';' || r == '\t' })
	if len(fields) >= 2 {
		targets := make([]float64, 0, len(fields))
		allDec := true
		for _, fld := range fields {
			v, errP := strconv.ParseFloat(fld, 64)
			if errP != nil {
				allDec = false
				break
			}
			targets = append(targets, v)
		}
		if allDec && len(targets) >= 2 {
			dlg.hits = buscarSecuenciaDecimalROM(g.img, g.ecu, targets, valueSearchFormats[dlg.fmtIdx].Fmt, dlg.bigEndian, fac, off, tol)
			dlg.selRow = 0
			dlg.scroll = 0
			dlg.statusText = fmt.Sprintf(tr("vs_hits_seq", "Encontradas %d coincidencias para '%s'"), len(dlg.hits), qRaw)
			fnInvalidateRect.Call(uintptr(dlg.hwnd), 0, 0)
			return
		}
	}

	// 3) Fallback automático si en modo Decimal escribieron una secuencia Hex con letras A-F ("FA 00 70")
	if pat, okH := parseHexBytePatternSearch(qRaw); okH && len(pat) > 0 {
		var hits []binols.ValueSearchHit
		for _, seg := range g.img.Segmentos {
			b := seg.Bytes
			for pos := 0; pos+len(pat) <= len(b) && len(hits) < 500; pos++ {
				if bytes.Equal(b[pos:pos+len(pat)], pat) {
					hexParts := make([]string, len(pat))
					for k, sb := range pat {
						hexParts[k] = fmt.Sprintf("%02X", sb)
					}
					hits = append(hits, binols.ValueSearchHit{
						Addr:      seg.Inicio + uint64(pos),
						RawValue:  float64(b[pos]),
						PhysValue: float64(b[pos]),
						HexBytes:  strings.Join(hexParts, " "),
						MapName:   fmt.Sprintf("HEX (%d B)", len(pat)),
					})
				}
			}
		}
		dlg.hits = hits
		dlg.selRow = 0
		dlg.scroll = 0
		dlg.statusText = fmt.Sprintf(tr("vs_hits_seq", "Encontradas %d coincidencias para '%s'"), len(hits), strings.ToUpper(qRaw))
		fnInvalidateRect.Call(uintptr(dlg.hwnd), 0, 0)
		return
	}

	val, err := strconv.ParseFloat(qRaw, 64)
	if err != nil {
		dlg.statusText = tr("vs_invalid_hint", "Número inválido (ej. '515 1284 3340', 'hex:FA 00 70', 'ascii:BOSCH')")
		fnInvalidateRect.Call(uintptr(dlg.hwnd), 0, 0)
		return
	}

	spec := binols.ValueSearchSpec{
		Format:     valueSearchFormats[dlg.fmtIdx].Fmt,
		BigEndian:  dlg.bigEndian,
		Factor:     fac,
		Offset:     off,
		TargetPhys: val,
		Tolerance:  math.Abs(tol),
		MaxResults: 500,
	}
	dlg.hits = binols.BuscarValoresNumericos(g.img, g.ecu, spec)
	dlg.selRow = 0
	dlg.scroll = 0
	dlg.statusText = fmt.Sprintf(tr("vs_hits_fmt", "Found %d match(es) for %.3f ± %.3f"), len(dlg.hits), val, math.Abs(tol))
	fnInvalidateRect.Call(uintptr(dlg.hwnd), 0, 0)
}

func (dlg *valueSearchDialogState) hitByteLen(h binols.ValueSearchHit) uint64 {
	// Calcular longitud real en bytes del hallazgo a partir de HexBytes (ej. "FA 00 70" = 3 B, "BOSCH" = 5 B)
	toks := strings.Fields(strings.TrimSpace(h.HexBytes))
	if len(toks) > 0 {
		return uint64(len(toks))
	}
	sz := valueSearchFormats[dlg.fmtIdx].Fmt.Tamano()
	if sz < 1 {
		sz = 1
	}
	return uint64(sz)
}

func (dlg *valueSearchDialogState) jumpSelected() {
	if dlg.parent == nil || dlg.selRow < 0 || dlg.selRow >= len(dlg.hits) {
		return
	}
	h := dlg.hits[dlg.selRow]
	blen := dlg.hitByteLen(h)
	endAddr := h.Addr
	if blen > 1 {
		endAddr = h.Addr + blen - 1
	}
	dlg.parent.irADireccionConRangoGUI(h.Addr, endAddr, true)
}

func (dlg *valueSearchDialogState) createMapHere() {
	g := dlg.parent
	if g == nil || dlg.selRow < 0 || dlg.selRow >= len(dlg.hits) {
		return
	}
	hit := dlg.hits[dlg.selRow]
	blen := dlg.hitByteLen(hit)
	endAddr := hit.Addr
	if blen > 1 {
		endAddr = hit.Addr + blen - 1
	}
	g.irADireccionConRangoGUI(hit.Addr, endAddr, true)
	g.abrirDialogoPropiedadesMapa()
}

func (dlg *valueSearchDialogState) visibleRows() int {
	rowH := uiPx32(24)
	hdrH := uiPx32(26)
	vis := int((dlg.listRect.Bottom - (dlg.listRect.Top + hdrH)) / rowH)
	if vis < 1 {
		vis = 1
	}
	return vis
}

func (dlg *valueSearchDialogState) relayout() {
	if dlg == nil || dlg.hwnd == 0 {
		return
	}
	var rc gRect
	fnGetClientRect.Call(uintptr(dlg.hwnd), uintptr(unsafe.Pointer(&rc)))
	cw, ch := rc.Right-rc.Left, rc.Bottom-rc.Top
	if cw < 520 || ch < 300 {
		return
	}
	pad := uiPx32(14)
	gap := uiPx32(6)
	lblH := uiPx32(22)
	edtH := uiPx32(26)
	btnH := uiPx32(28)
	footBtnH := uiPx32(30)
	innerW := cw - 2*pad

	// Fila 1 proporcional con ancho real medido vía GetTextExtentPoint32W por etiqueta (0 CLIP en 36 idiomas y 125%–200% Zoom)
	pairW := (innerW - 3*gap) / 4
	y1 := uiPx32(14)
	y1L := y1 + (edtH-lblH)/2
	hdcMeas, _, _ := fnMenuGetDC.Call(uintptr(dlg.hwnd))
	measureLblW := func(h syscall.Handle, fallback int32) int32 {
		if dlg.parent == nil || h == 0 {
			return fallback
		}
		txt := getCtrlText(h)
		tw := dlg.parent.medirTextoUI(txt)
		if hdcMeas != 0 && dlg.parent.fontUI != 0 {
			if exact := medirAnchoTextoPx(syscall.Handle(hdcMeas), dlg.parent.fontUI, txt); exact > tw {
				tw = exact
			}
		}
		return tw + uiPx32(26)
	}
	placePair := func(lbl, edt syscall.Handle, idx int32) {
		x := pad + idx*(pairW+gap)
		w := pairW
		if idx == 3 {
			w = cw - pad - x
		}
		lw := pairW * 48 / 100
		if need := measureLblW(lbl, lw); need > lw {
			lw = need
		}
		ew := w - lw - uiPx32(4)
		if ew < uiPx32(56) {
			ew = uiPx32(56)
			lw = w - ew - uiPx32(4)
		}
		fnMoveWindow.Call(uintptr(lbl), uintptr(x), uintptr(y1L), uintptr(lw), uintptr(lblH), 1)
		fnMoveWindow.Call(uintptr(edt), uintptr(x+lw+uiPx32(4)), uintptr(y1), uintptr(ew), uintptr(edtH), 1)
	}
	placePair(dlg.lblVal, dlg.edtVal, 0)
	placePair(dlg.lblTol, dlg.edtTol, 1)
	placePair(dlg.lblFac, dlg.edtFac, 2)
	placePair(dlg.lblOff, dlg.edtOff, 3)

	// Fila 2 de 4 botones repartidos según el ancho real del texto (0 CLIP en Endian: LoHi (Little Endian))
	y2 := y1 + edtH + uiPx32(10)
	row2Btns := [4]syscall.Handle{dlg.btnMode, dlg.btnFmt, dlg.btnEnd, dlg.btnSearch}
	var bNeed [4]int32
	sumNeed := int32(0)
	for i, bh := range row2Btns {
		need := uiPx32(140)
		if tw := measureLblW(bh, 0) + uiPx32(14); tw > need {
			need = tw
		}
		bNeed[i] = need
		sumNeed += need
	}
	if hdcMeas != 0 {
		fnMenuReleaseDC.Call(uintptr(dlg.hwnd), hdcMeas)
	}
	availRow2 := innerW - 3*gap
	bx := pad
	for i, bh := range row2Btns {
		bw := bNeed[i]
		if sumNeed > 0 {
			bw = availRow2 * bNeed[i] / sumNeed
			if bw < bNeed[i] && sumNeed <= availRow2 {
				bw = bNeed[i]
			}
		}
		if i == 3 {
			bw = cw - pad - bx
		}
		fnMoveWindow.Call(uintptr(bh), uintptr(bx), uintptr(y2), uintptr(bw), uintptr(btnH), 1)
		bx += bw + gap
	}

	footY := ch - footBtnH - uiPx32(12)
	jmpW := uiPx32(224)
	creW := uiPx32(250)
	clsW := uiPx32(120)
	if jmpW+creW+clsW+2*gap > innerW {
		sc := float64(innerW-2*gap) / float64(jmpW+creW+clsW)
		jmpW = int32(float64(jmpW) * sc)
		creW = int32(float64(creW) * sc)
		clsW = innerW - 2*gap - jmpW - creW
	}
	fnMoveWindow.Call(uintptr(dlg.btnJump), uintptr(pad), uintptr(footY), uintptr(jmpW), uintptr(footBtnH), 1)
	fnMoveWindow.Call(uintptr(dlg.btnCreate), uintptr(pad+jmpW+gap), uintptr(footY), uintptr(creW), uintptr(footBtnH), 1)
	fnMoveWindow.Call(uintptr(dlg.btnClose), uintptr(cw-pad-clsW), uintptr(footY), uintptr(clsW), uintptr(footBtnH), 1)

	listTop := y2 + btnH + uiPx32(10)
	listBot := footY - uiPx32(26)
	if listBot < listTop+uiPx32(90) {
		listBot = listTop + uiPx32(90)
	}
	dlg.listRect = gRect{Left: pad, Top: listTop, Right: cw - pad, Bottom: listBot}
	dlg.scroll = clampScrollPos(dlg.scroll, dlg.visibleRows(), len(dlg.hits))
	fnInvalidateRect.Call(uintptr(dlg.hwnd), 0, 0)
}

func valueSearchDlgWndProc(hwnd syscall.Handle, msg uint32, wParam, lParam uintptr) uintptr {
	dlg := activeValueSearchDlg
	if dlg == nil || dlg.hwnd != hwnd {
		r, _, _ := fnDefWindowProcW.Call(uintptr(hwnd), uintptr(msg), wParam, lParam)
		return r
	}
	g := dlg.parent
	switch msg {
	case gWMGetMinMaxInfo:
		if lParam != 0 {
			mmi := (*aiMinMaxInfo)(ptrFromLParam(lParam))
			minW, minH := uiClampClientToScreen(uiPx32(820), uiPx32(420))
			mmi.MinTrackSize.X = minW
			mmi.MinTrackSize.Y = minH
			return 0
		}
	case gWMSize:
		dlg.relayout()
		return 0
	case gWMEraseBkgnd:
		return 1
	case gWMCtlColorStatic:
		th := currentTheme()
		fnSetTextColor.Call(wParam, gRGB(th.Text.r, th.Text.g, th.Text.b))
		fnSetBkColor.Call(wParam, gRGB(th.Bg.r, th.Bg.g, th.Bg.b))
		return uintptr(g.brushBg)
	case gWMCtlColorEdit:
		th := currentTheme()
		edBg := darkenRGB(th.Bg, 0.12)
		fnSetTextColor.Call(wParam, gRGB(th.Text.r, th.Text.g, th.Text.b))
		fnSetBkColor.Call(wParam, gRGB(edBg.r, edBg.g, edBg.b))
		return uintptr(g.brushEditor)
	case gWMDrawItem:
		if lParam != 0 {
			dis := (*drawItemStruct)(ptrFromLParam(lParam))
			dibujarBotonDialogoOscuro(dis, dis.ctlID == idVsBtnSearch || dis.ctlID == idVsBtnCreate, false, g.fontUI)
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

				lr := dlg.listRect
				hdrH := uiPx32(26)
				rowH := uiPx32(24)
				listBg := darkenRGB(th.Bg, 0.16)
				fillSolidRect(dc, lr.Left, lr.Top, lr.Right, lr.Bottom, listBg.r, listBg.g, listBg.b)
				frameSolidRect(dc, lr.Left, lr.Top, lr.Right, lr.Bottom, th.Border.r, th.Border.g, th.Border.b)
				fillSolidRect(dc, lr.Left+1, lr.Top+1, lr.Right-1, lr.Top+hdrH, th.Panel.r, th.Panel.g, th.Panel.b)
				drawTextAt(dc, g.fontMono, tr("vs_list_hdr", "Address  | Hex      | Raw        | Physical   | Delta    | Known Map"),
					lr.Left+10, lr.Top+1, lr.Right-20, lr.Top+hdrH, th.Muted.r, th.Muted.g, th.Muted.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000|0x00000800)

				total := len(dlg.hits)
				vis := dlg.visibleRows()
				rightLim := lr.Right - 16
				for i := 0; i < vis && dlg.scroll+i < total; i++ {
					idx := dlg.scroll + i
					h := dlg.hits[idx]
					ry := lr.Top + hdrH + int32(i)*rowH
					if idx == dlg.selRow {
						selBg := blendRGB(th.Panel, th.Accent, 0.28)
						fillSolidRect(dc, lr.Left+1, ry, rightLim, ry+rowH, selBg.r, selBg.g, selBg.b)
					} else if i%2 == 1 {
						altBg := blendRGB(listBg, th.Panel, 0.25)
						fillSolidRect(dc, lr.Left+1, ry, rightLim, ry+rowH, altBg.r, altBg.g, altBg.b)
					}
					mn := h.MapName
					if mn == "" {
						mn = "-"
					}
					line := fmt.Sprintf("0x%06X | %-8s | %10.2f | %10.3f | %+8.3f | %s",
						h.Addr, h.HexBytes, h.RawValue, h.PhysValue, h.Delta, mn)
					drawTextAt(dc, g.fontMono, line, lr.Left+10, ry, rightLim-4, ry+rowH,
						th.Text.r, th.Text.g, th.Text.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000|0x00000800)
				}
				if total > vis {
					dlg.vScroll.Draw(dc, lr.Right-15, lr.Top+hdrH, lr.Right-1, lr.Bottom-1, dlg.scroll, vis, total)
				} else {
					dlg.vScroll.visible = false
				}
				drawTextAt(dc, g.fontUI, dlg.statusText, uiPx32(14), lr.Bottom+uiPx32(3), cw-uiPx32(14), lr.Bottom+uiPx32(23),
					th.Accent.r, th.Accent.g, th.Accent.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000|0x00000800)

				fnBitBlt.Call(hdc, 0, 0, uintptr(cw), uintptr(ch), mdc, 0, 0, gSRCCOPY)
				fnSelectObject.Call(mdc, oldB)
				fnDeleteObject.Call(mbm)
				fnDeleteDC.Call(mdc)
			}
			fnEndPaint.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&ps)))
		}
		return 0
	case 0x020A:
		delta := int16((wParam >> 16) & 0xFFFF)
		if delta > 0 {
			dlg.scroll -= 3
		} else {
			dlg.scroll += 3
		}
		dlg.scroll = clampScrollPos(dlg.scroll, dlg.visibleRows(), len(dlg.hits))
		fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
		return 0
	case gWMLButtonDown:
		x := int32(int16(lParam & 0xFFFF))
		y := int32(int16((lParam >> 16) & 0xFFFF))
		if handled, newPos := dlg.vScroll.OnLButtonDown(hwnd, x, y); handled {
			dlg.scroll = newPos
			fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			return 0
		}
		hdrH := uiPx32(26)
		rowH := uiPx32(24)
		if x >= dlg.listRect.Left && x < dlg.listRect.Right-16 && y >= dlg.listRect.Top+hdrH && y < dlg.listRect.Bottom {
			row := dlg.scroll + int((y-(dlg.listRect.Top+hdrH))/rowH)
			if row >= 0 && row < len(dlg.hits) {
				dlg.selRow = row
				dlg.jumpSelected()
				fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			}
		}
		return 0
	case 0x0203:
		x := int32(int16(lParam & 0xFFFF))
		y := int32(int16((lParam >> 16) & 0xFFFF))
		hdrH := uiPx32(26)
		rowH := uiPx32(24)
		if x >= dlg.listRect.Left && x < dlg.listRect.Right-16 && y >= dlg.listRect.Top+hdrH && y < dlg.listRect.Bottom {
			row := dlg.scroll + int((y-(dlg.listRect.Top+hdrH))/rowH)
			if row >= 0 && row < len(dlg.hits) {
				dlg.selRow = row
				dlg.jumpSelected()
			}
		}
		return 0
	case gWMMouseMove:
		y := int32(int16((lParam >> 16) & 0xFFFF))
		if handled, newPos := dlg.vScroll.OnMouseMove(y); handled && newPos != dlg.scroll {
			dlg.scroll = newPos
			fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			return 0
		}
	case gWMLButtonUp:
		if dlg.vScroll.OnLButtonUp() {
			fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			return 0
		}
	case gWMCommand:
		switch uint32(wParam & 0xFFFF) {
		case idVsBtnMode:
			dlg.searchMode = (dlg.searchMode + 1) % 3
			setCtrlText(dlg.btnMode, dlg.modeLabel())
			fnInvalidateRect.Call(uintptr(dlg.btnMode), 0, 1)
			return 0
		case idVsBtnFmt:
			dlg.fmtIdx = (dlg.fmtIdx + 1) % len(valueSearchFormats)
			setCtrlText(dlg.btnFmt, dlg.fmtLabel())
			fnInvalidateRect.Call(uintptr(dlg.btnFmt), 0, 1)
			return 0
		case idVsBtnEnd:
			dlg.bigEndian = !dlg.bigEndian
			setCtrlText(dlg.btnEnd, dlg.endLabel())
			fnInvalidateRect.Call(uintptr(dlg.btnEnd), 0, 1)
			return 0
		case idVsBtnSearch:
			dlg.runSearch()
			return 0
		case idVsBtnJump:
			dlg.jumpSelected()
			return 0
		case idVsBtnCreate:
			dlg.createMapHere()
			return 0
		case idVsBtnClose:
			fnDestroyWindow.Call(uintptr(hwnd))
			return 0
		}
	case gWMClose:
		fnDestroyWindow.Call(uintptr(hwnd))
		return 0
	case gWMDestroy:
		activeValueSearchDlg = nil
		return 0
	}
	r, _, _ := fnDefWindowProcW.Call(uintptr(hwnd), uintptr(msg), wParam, lParam)
	return r
}
