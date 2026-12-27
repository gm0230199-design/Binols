//go:build windows

// Same-ROM Twin Map Finder Dialog (N8) for Binols 7.2.2:
//   - Structural <20 ms fingerprinting (32-bucket value hist + 64-bucket signed derivative hist)
//   - Searches both A2L/MapPack maps and raw ROM windows
//   - 1-click linking of selected twins straight into Binols Parallel Maps (Ctrl+Alt+P)
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package main

import (
	"fmt"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"binols"
)

const (
	idMenuTwinMaps = 1630

	idTwinEdtMinSim = 4201
	idTwinBtnRaw    = 4202
	idTwinBtnScan   = 4203
	idTwinBtnJump   = 4204
	idTwinBtnLink   = 4205
	idTwinBtnClose  = 4206
)

type twinMapsDialogState struct {
	parent     *guiAppState
	hwnd       syscall.Handle
	scanRawROM bool
	matches    []binols.TwinMapMatch
	selRow     int
	scroll     int
	statusText string

	lblMinSim syscall.Handle
	edtMinSim syscall.Handle
	btnRaw    syscall.Handle
	btnScan   syscall.Handle
	btnJump   syscall.Handle
	btnLink   syscall.Handle
	btnClose  syscall.Handle

	listRect gRect
	vScroll  darkVScrollBar
}

var activeTwinMapsDlg *twinMapsDialogState

func (g *guiAppState) abrirDialogoMapasGemelosROM() {
	if activeTwinMapsDlg != nil && activeTwinMapsDlg.hwnd != 0 {
		fnShowWindow.Call(uintptr(activeTwinMapsDlg.hwnd), 9) // SW_RESTORE
		fnSetFocus.Call(uintptr(activeTwinMapsDlg.hwnd))
		return
	}

	cls := utf16Ptr("BinolsTwinMapsDlgClass")
	hCur, _, _ := fnLoadCursorW.Call(0, gIDCArrow)
	hIconBig, hIconSm := crearIconosPikachu()
	wc := gWndClassExW{
		cbSize:        uint32(unsafe.Sizeof(gWndClassExW{})),
		lpfnWndProc:   syscall.NewCallback(twinMapsDlgWndProc),
		hInstance:     g.hInst,
		hIcon:         hIconBig,
		hCursor:       syscall.Handle(hCur),
		hbrBackground: g.brushBg,
		lpszClassName: cls,
		hIconSm:       hIconSm,
	}
	fnRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	dlg := &twinMapsDialogState{
		parent:     g,
		scanRawROM: true,
	}
	activeTwinMapsDlg = dlg

	style := uint32(gWSOverlappedWindow | gWSVisible | gWSClipChildren)
	dlgW, dlgH := ajustarTamanoVentanaCliente(940, 540, style, 0)
	px, py := centrarVentanaSobrePadre(g.hwnd, dlgW, dlgH)

	hwnd, _, _ := fnCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(cls)),
		uintptr(unsafe.Pointer(utf16Ptr("Binols 7.2.2 — "+tr("twin_dlg_title", "Same-ROM Twin Map Finder (Structural Fingerprint)")))),
		uintptr(style),
		uintptr(px), uintptr(py), uintptr(dlgW), uintptr(dlgH),
		uintptr(g.hwnd), 0, uintptr(g.hInst), 0,
	)
	if hwnd == 0 {
		activeTwinMapsDlg = nil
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

	dlg.lblMinSim = mkLbl(tr("twin_minsim_lbl", "Min. similarity (%):"), 16, 18, 196, 22)
	dlg.edtMinSim = mkEdt("80", 218, 14, 72, 26, idTwinEdtMinSim)
	dlg.btnRaw = mkBtn(dlg.rawLabel(), 298, 13, 300, 28, idTwinBtnRaw)
	dlg.btnScan = mkBtn(tr("twin_btn_scan", "Find Twin Maps"), 606, 13, 318, 28, idTwinBtnScan)

	dlg.btnJump = mkBtn(tr("twin_btn_jump", "Jump to Map / Hex"), 16, 496, 220, 30, idTwinBtnJump)
	dlg.btnLink = mkBtn(tr("twin_btn_link", "Link to Parallel Maps (Ctrl+Alt+P)"), 244, 496, 360, 30, idTwinBtnLink)
	dlg.btnClose = mkBtn(tr("btn_close", "Close"), 804, 496, 120, 30, idTwinBtnClose)

	dlg.runScan()
	dlg.relayout()
	fnShowWindow.Call(uintptr(dlg.hwnd), gSWShow)
	fnUpdateWindow.Call(uintptr(dlg.hwnd))
}

func (dlg *twinMapsDialogState) rawLabel() string {
	if dlg.scanRawROM {
		return "[x] " + tr("twin_scan_raw", "Include raw ROM scan")
	}
	return "[ ] " + tr("twin_scan_raw", "Include raw ROM scan")
}

func (dlg *twinMapsDialogState) runScan() {
	if dlg == nil || dlg.parent == nil {
		return
	}
	g := dlg.parent
	if g.img == nil || g.ecu == nil || g.selCharIdx < 0 || g.selCharIdx >= len(g.ecu.Caracteristicas) {
		dlg.matches = nil
		dlg.statusText = tr("twin_need_map", "Open a binary and select a map first to search for twins.")
		return
	}
	minSim, err := strconv.ParseFloat(strings.TrimSpace(getCtrlText(dlg.edtMinSim)), 64)
	if err != nil || minSim <= 0 || minSim > 100 {
		minSim = 80
	}
	t0 := time.Now()
	dlg.matches = binols.BuscarMapasGemelosEnROM(g.img, g.ecu, g.selCharIdx, minSim, dlg.scanRawROM)
	ms := time.Since(t0).Milliseconds()
	dlg.selRow = 0
	dlg.scroll = 0
	refName := g.ecu.Caracteristicas[g.selCharIdx].Nombre
	dlg.statusText = fmt.Sprintf(tr("twin_found_fmt", "Ref: %s | Found %d twin(s) >= %.0f%% in %d ms"),
		refName, len(dlg.matches), minSim, ms)
	if dlg.hwnd != 0 {
		fnInvalidateRect.Call(uintptr(dlg.hwnd), 0, 0)
	}
}

func (dlg *twinMapsDialogState) linkSelectedToParallel() {
	g := dlg.parent
	if g == nil || g.img == nil || g.ecu == nil || g.selCharIdx < 0 || g.selCharIdx >= len(g.ecu.Caracteristicas) {
		return
	}
	ref := &g.ecu.Caracteristicas[g.selCharIdx]
	if ref.Address == nil {
		return
	}
	masterAddr := *ref.Address
	if r, ok := g.ecu.ResolverDireccion(g.img, *ref.Address); ok {
		masterAddr = r
	}
	_, _, _, span := mapCellDimsAndSpan(ref)
	var addrs []uint64
	for _, m := range dlg.matches {
		if m.Selected {
			addrs = append(addrs, m.Addr)
		}
	}
	if len(addrs) == 0 && dlg.selRow >= 0 && dlg.selRow < len(dlg.matches) {
		addrs = append(addrs, dlg.matches[dlg.selRow].Addr)
	}
	if len(addrs) == 0 {
		return
	}
	g.parallelMasterAddr = masterAddr
	g.parallelMasterSpan = uint64(span)
	g.parallelMasterFmt = ref.Format
	g.parallelMasterBO = ref.ByteOrder
	g.parallelLinkedAddrs = addrs
	g.parallelSyncEnabled = true
	dlg.statusText = fmt.Sprintf(tr("twin_linked_fmt", "Linked %d twin(s) to Parallel Maps (Live Sync ON)."), len(addrs))
	g.actualizarTituloYEstado(dlg.statusText)
	fnInvalidateRect.Call(uintptr(dlg.hwnd), 0, 0)
}

func (dlg *twinMapsDialogState) jumpSelected() {
	g := dlg.parent
	if g == nil || dlg.selRow < 0 || dlg.selRow >= len(dlg.matches) {
		return
	}
	m := dlg.matches[dlg.selRow]
	if m.MapIdx >= 0 && g.ecu != nil && m.MapIdx < len(g.ecu.Caracteristicas) {
		g.selCharIdx = m.MapIdx
		g.seleccionarTab(0)
		g.sincronizarValorCeldaSeleccionada()
	} else {
		g.irADireccionGUI(m.Addr)
	}
	if g.canvas != 0 {
		fnInvalidateRect.Call(uintptr(g.canvas), 0, 0)
	}
}

func (dlg *twinMapsDialogState) visibleRows() int {
	vis := int((dlg.listRect.Bottom - (dlg.listRect.Top + 26)) / 24)
	if vis < 1 {
		vis = 1
	}
	return vis
}

func (dlg *twinMapsDialogState) relayout() {
	if dlg == nil || dlg.hwnd == 0 {
		return
	}
	var rc gRect
	fnGetClientRect.Call(uintptr(dlg.hwnd), uintptr(unsafe.Pointer(&rc)))
	cw := rc.Right - rc.Left
	ch := rc.Bottom - rc.Top
	if cw < 720 || ch < 360 {
		return
	}
	const pad = int32(16)
	lblW := int32(196)
	edtW := int32(72)
	rawW := int32(280)
	fnMoveWindow.Call(uintptr(dlg.lblMinSim), uintptr(pad), 18, uintptr(lblW), 22, 1)
	fnMoveWindow.Call(uintptr(dlg.edtMinSim), uintptr(pad+lblW+6), 14, uintptr(edtW), 26, 1)
	rawX := pad + lblW + 6 + edtW + 8
	fnMoveWindow.Call(uintptr(dlg.btnRaw), uintptr(rawX), 13, uintptr(rawW), 28, 1)
	scanX := rawX + rawW + 8
	fnMoveWindow.Call(uintptr(dlg.btnScan), uintptr(scanX), 13, uintptr(cw-pad-scanX), 28, 1)

	footY := ch - 44
	fnMoveWindow.Call(uintptr(dlg.btnJump), uintptr(pad), uintptr(footY), 220, 30, 1)
	fnMoveWindow.Call(uintptr(dlg.btnLink), uintptr(pad+228), uintptr(footY), 350, 30, 1)
	fnMoveWindow.Call(uintptr(dlg.btnClose), uintptr(cw-pad-120), uintptr(footY), 120, 30, 1)

	listBot := footY - 28
	if listBot < 180 {
		listBot = 180
	}
	dlg.listRect = gRect{Left: pad, Top: 52, Right: cw - pad, Bottom: listBot}
	dlg.scroll = clampScrollPos(dlg.scroll, dlg.visibleRows(), len(dlg.matches))
	fnInvalidateRect.Call(uintptr(dlg.hwnd), 0, 0)
}

func twinMapsDlgWndProc(hwnd syscall.Handle, msg uint32, wParam, lParam uintptr) uintptr {
	dlg := activeTwinMapsDlg
	if dlg == nil || dlg.hwnd != hwnd {
		r, _, _ := fnDefWindowProcW.Call(uintptr(hwnd), uintptr(msg), wParam, lParam)
		return r
	}
	g := dlg.parent
	switch msg {
	case gWMGetMinMaxInfo:
		if lParam != 0 {
			mmi := (*aiMinMaxInfo)(ptrFromLParam(lParam))
			mmi.MinTrackSize.X = 820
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
			dibujarBotonDialogoOscuro(dis, dis.ctlID == idTwinBtnLink || dis.ctlID == idTwinBtnScan, false, g.fontUI)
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
				dlg.pintar(syscall.Handle(mdc), cw, ch)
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
		dlg.scroll = clampScrollPos(dlg.scroll, dlg.visibleRows(), len(dlg.matches))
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
			if row >= 0 && row < len(dlg.matches) {
				dlg.selRow = row
				if x < dlg.listRect.Left+56 {
					dlg.matches[row].Selected = !dlg.matches[row].Selected
				}
				fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			}
		}
		return 0
	case 0x0203:
		x := int32(int16(lParam & 0xFFFF))
		y := int32(int16((lParam >> 16) & 0xFFFF))
		if x >= dlg.listRect.Left && x < dlg.listRect.Right-16 && y >= dlg.listRect.Top+26 && y < dlg.listRect.Bottom {
			row := dlg.scroll + int((y-(dlg.listRect.Top+26))/24)
			if row >= 0 && row < len(dlg.matches) {
				dlg.selRow = row
				dlg.matches[row].Selected = !dlg.matches[row].Selected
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
		switch uint32(wParam & 0xFFFF) {
		case idTwinBtnRaw:
			dlg.scanRawROM = !dlg.scanRawROM
			setCtrlText(dlg.btnRaw, dlg.rawLabel())
			fnInvalidateRect.Call(uintptr(dlg.btnRaw), 0, 1)
			return 0
		case idTwinBtnScan:
			dlg.runScan()
			return 0
		case idTwinBtnJump:
			dlg.jumpSelected()
			return 0
		case idTwinBtnLink:
			dlg.linkSelectedToParallel()
			return 0
		case idTwinBtnClose:
			fnDestroyWindow.Call(uintptr(hwnd))
			return 0
		}
	case gWMClose:
		fnDestroyWindow.Call(uintptr(hwnd))
		return 0
	case gWMDestroy:
		activeTwinMapsDlg = nil
		return 0
	}
	r, _, _ := fnDefWindowProcW.Call(uintptr(hwnd), uintptr(msg), wParam, lParam)
	return r
}

func (dlg *twinMapsDialogState) pintar(hdc syscall.Handle, cw, ch int32) {
	th := currentTheme()
	fillSolidRect(hdc, 0, 0, cw, ch, th.Bg.r, th.Bg.g, th.Bg.b)

	lr := dlg.listRect
	listBg := darkenRGB(th.Bg, 0.16)
	fillSolidRect(hdc, lr.Left, lr.Top, lr.Right, lr.Bottom, listBg.r, listBg.g, listBg.b)
	frameSolidRect(hdc, lr.Left, lr.Top, lr.Right, lr.Bottom, th.Border.r, th.Border.g, th.Border.b)

	fillSolidRect(hdc, lr.Left+1, lr.Top+1, lr.Right-1, lr.Top+26, th.Panel.r, th.Panel.g, th.Panel.b)
	drawTextAt(hdc, dlg.parent.fontMono,
		tr("twin_list_hdr", "Sel | Similarity | Address  | Dims  | Source      | Map Name"),
		lr.Left+10, lr.Top+1, lr.Right-20, lr.Top+26,
		th.Muted.r, th.Muted.g, th.Muted.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000|0x00000800)

	total := len(dlg.matches)
	if total == 0 {
		msg := dlg.statusText
		if msg == "" {
			msg = tr("twin_need_map", "Open a binary and select a map first to search for twins.")
		}
		drawTextAt(hdc, dlg.parent.fontUI, msg, lr.Left+14, lr.Top+38, lr.Right-14, lr.Top+68,
			th.Muted.r, th.Muted.g, th.Muted.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000|0x00000800)
		dlg.vScroll.visible = false
	} else {
		vis := dlg.visibleRows()
		rightLim := lr.Right - 16
		for i := 0; i < vis && dlg.scroll+i < total; i++ {
			idx := dlg.scroll + i
			m := dlg.matches[idx]
			ry := lr.Top + 26 + int32(i)*24
			if idx == dlg.selRow {
				selBg := blendRGB(th.Panel, th.Accent, 0.28)
				fillSolidRect(hdc, lr.Left+1, ry, rightLim, ry+24, selBg.r, selBg.g, selBg.b)
			} else if i%2 == 1 {
				altBg := blendRGB(listBg, th.Panel, 0.25)
				fillSolidRect(hdc, lr.Left+1, ry, rightLim, ry+24, altBg.r, altBg.g, altBg.b)
			}
			chk := "[ ]"
			if m.Selected {
				chk = "[x]"
			}
			col := th.Text
			if m.SimilarityPct >= 95.0 {
				col = rgbColor{110, 230, 155}
			}
			line := fmt.Sprintf("%s | %9.2f%% | 0x%06X | %2dx%-2d | %-11s | %s",
				chk, m.SimilarityPct, m.Addr, m.Rows, m.Cols, m.Source, m.Name)
			drawTextAt(hdc, dlg.parent.fontMono, line, lr.Left+10, ry, rightLim-4, ry+24,
				col.r, col.g, col.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000|0x00000800)
		}
		if total > vis {
			dlg.vScroll.Draw(hdc, lr.Right-15, lr.Top+26, lr.Right-1, lr.Bottom-1, dlg.scroll, vis, total)
		} else {
			dlg.vScroll.visible = false
		}
	}

	drawTextAt(hdc, dlg.parent.fontUI, dlg.statusText, 16, lr.Bottom+4, cw-16, lr.Bottom+24,
		th.Accent.r, th.Accent.g, th.Accent.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000|0x00000800)
}
