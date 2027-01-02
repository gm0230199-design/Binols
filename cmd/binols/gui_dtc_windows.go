//go:build windows

// 100% Offline ECU DTC Manager Dialog (Path A A2L + Path B Structural Binary Scanner)
// with live search, counters (Total | Active | Disabled | Modified), Toggle / All OFF /
// Restore Original, CSV export, RiskyChangeDialog (>10 DTCs typed gate) and atomic rollback.
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"unsafe"

	"binols"
)

const (
	idMenuDTCManager = 1620

	idDtcEdtSearch  = 4101
	idDtcBtnRescan  = 4102
	idDtcBtnToggle  = 4103
	idDtcBtnAllOff  = 4104
	idDtcBtnRestore = 4105
	idDtcBtnExport  = 4106
	idDtcBtnClose   = 4107
	idDtcBtnModules = 4108

	gWMAppDTCScanDone = 0x8024
)

type dtcDialogState struct {
	parent      *guiAppState
	hwnd        syscall.Handle
	table       *binols.DTCTable
	groups      []binols.DTCSubsystemGroup
	activeGroup string
	chipRects   []gRect
	filteredIdx []int
	selRow      int
	scroll      int
	statusText  string

	scanMu     sync.Mutex
	scanGen    uint64
	scanning   bool
	pendingTbl *binols.DTCTable

	lblSearch  syscall.Handle
	edtSearch  syscall.Handle
	btnRescan  syscall.Handle
	btnToggle  syscall.Handle
	btnAllOff  syscall.Handle
	btnRestore syscall.Handle
	btnExport  syscall.Handle
	btnModules syscall.Handle
	btnClose   syscall.Handle

	chipStripRect gRect
	summaryRect   gRect
	listRect      gRect
	vScroll       darkVScrollBar
}

var activeDTCDlg *dtcDialogState

func (g *guiAppState) abrirDialogoGestorDTC() {
	if activeDTCDlg != nil && activeDTCDlg.hwnd != 0 {
		fnShowWindow.Call(uintptr(activeDTCDlg.hwnd), 9) // SW_RESTORE
		fnSetFocus.Call(uintptr(activeDTCDlg.hwnd))
		return
	}

	cls := utf16Ptr("BinolsDTCManagerDlgClass")
	hCur, _, _ := fnLoadCursorW.Call(0, gIDCArrow)
	hIconBig, hIconSm := crearIconosPikachu()
	wc := gWndClassExW{
		cbSize:        uint32(unsafe.Sizeof(gWndClassExW{})),
		style:         0x0008, // CS_DBLCLKS
		lpfnWndProc:   syscall.NewCallback(dtcDlgWndProc),
		hInstance:     g.hInst,
		hIcon:         hIconBig,
		hCursor:       syscall.Handle(hCur),
		hbrBackground: g.brushBg,
		lpszClassName: cls,
		hIconSm:       hIconSm,
	}
	fnRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	dlg := &dtcDialogState{
		parent:      g,
		groups:      binols.CatalogoGruposDTC(),
		activeGroup: "all",
		selRow:      0,
	}
	activeDTCDlg = dlg

	style := uint32(gWSOverlappedWindow | gWSClipChildren)
	dlgW, dlgH := ajustarTamanoVentanaCliente(920, 580, style, 0)
	px, py := centrarVentanaSobrePadre(g.hwnd, dlgW, dlgH)

	hwnd, _, _ := fnCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(cls)),
		uintptr(unsafe.Pointer(utf16Ptr("Binols "+binols.AppVersion+" — "+tr("dtc_dlg_title", "Offline ECU DTC Manager")))),
		uintptr(style),
		uintptr(px), uintptr(py), uintptr(dlgW), uintptr(dlgH),
		uintptr(g.hwnd), 0, uintptr(g.hInst), 0,
	)
	if hwnd == 0 {
		activeDTCDlg = nil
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

	dlg.lblSearch = mkLbl(tr("dtc_search_lbl", "Filter DTC:"), 16, 18, 120, 22)
	dlg.edtSearch = mkEdt("", 142, 14, 530, 26, idDtcEdtSearch)
	dlg.btnRescan = mkBtn(tr("dtc_btn_rescan", "Rescan ROM"), 680, 13, 184, 28, idDtcBtnRescan)

	dlg.btnToggle = mkBtn(tr("dtc_btn_toggle", "Toggle ON / OFF"), 16, 48, 206, 28, idDtcBtnToggle)
	dlg.btnAllOff = mkBtn(tr("dtc_btn_alloff", "All OFF (Filtered)"), 230, 48, 206, 28, idDtcBtnAllOff)
	dlg.btnRestore = mkBtn(tr("dtc_btn_restore", "Restore Original"), 444, 48, 206, 28, idDtcBtnRestore)
	dlg.btnExport = mkBtn(tr("dtc_btn_export", "Export CSV..."), 658, 48, 206, 28, idDtcBtnExport)

	dlg.btnModules = mkBtn(tr("tb_modules", "Módulos OFF")+" ->", 580, 534, 156, 30, idDtcBtnModules)
	dlg.btnClose = mkBtn(tr("btn_close", "Close"), 744, 534, 120, 30, idDtcBtnClose)

	dlg.relayout()
	if g.img != nil {
		dlg.statusText = tr("cs_scanning", "SCANNING...")
	} else {
		dlg.statusText = tr("st_open_bin_first", "Open a main binary (Ctrl+B) first.")
	}
	fnShowWindow.Call(uintptr(dlg.hwnd), gSWShow)
	fnUpdateWindow.Call(uintptr(dlg.hwnd))
	fnSetFocus.Call(uintptr(dlg.edtSearch))
	dlg.rescanAsync()
}

// snapshotImagenParaEscaneo crea una copia inmutable de MemoryImage y origBytes para escanear sin bloquear la UI.
func snapshotImagenParaEscaneo(img *binols.MemoryImage, orig []byte) (*binols.MemoryImage, []byte) {
	if img == nil {
		return nil, nil
	}
	cp := &binols.MemoryImage{Segmentos: make([]binols.Segmento, len(img.Segmentos))}
	for i, s := range img.Segmentos {
		b := make([]byte, len(s.Bytes))
		copy(b, s.Bytes)
		cp.Segmentos[i] = binols.Segmento{Inicio: s.Inicio, Bytes: b}
	}
	var origCp []byte
	if len(orig) > 0 {
		origCp = make([]byte, len(orig))
		copy(origCp, orig)
	}
	return cp, origCp
}

// snapshotEcuParaEscaneo hace una copia segura de metadatos ECU para escaneo asíncrono de solo lectura.
func snapshotEcuParaEscaneo(ecu *binols.Ecu) *binols.Ecu {
	if ecu == nil {
		return nil
	}
	cp := *ecu
	if len(ecu.Caracteristicas) > 0 {
		cp.Caracteristicas = make([]binols.Characteristic, len(ecu.Caracteristicas))
		copy(cp.Caracteristicas, ecu.Caracteristicas)
	}
	if len(ecu.Segmentos) > 0 {
		cp.Segmentos = make([]binols.MemorySegment, len(ecu.Segmentos))
		copy(cp.Segmentos, ecu.Segmentos)
	}
	if len(ecu.CompuMethods) > 0 {
		cp.CompuMethods = make(map[string]binols.CompuMethod, len(ecu.CompuMethods))
		for k, v := range ecu.CompuMethods {
			cp.CompuMethods[k] = v
		}
	}
	return &cp
}

func (dlg *dtcDialogState) rescanAsync() {
	if dlg == nil || dlg.parent == nil {
		return
	}
	if dlg.parent.img == nil {
		dlg.scanMu.Lock()
		dlg.scanGen++
		dlg.scanning = false
		dlg.pendingTbl = nil
		dlg.scanMu.Unlock()
		dlg.table = nil
		dlg.filteredIdx = nil
		dlg.statusText = tr("st_open_bin_first", "Open a main binary (Ctrl+B) first.")
		if dlg.hwnd != 0 {
			fnInvalidateRect.Call(uintptr(dlg.hwnd), 0, 0)
		}
		return
	}
	imgSnap, origSnap := snapshotImagenParaEscaneo(dlg.parent.img, dlg.parent.imgOrig)
	ecuSnap := snapshotEcuParaEscaneo(dlg.parent.ecu)
	hwnd := dlg.hwnd

	dlg.scanMu.Lock()
	dlg.scanGen++
	gen := dlg.scanGen
	dlg.scanning = true
	dlg.scanMu.Unlock()

	dlg.statusText = tr("cs_scanning", "SCANNING...")
	if hwnd != 0 {
		fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
	}

	go func() {
		tbl := binols.DetectarDTCs(imgSnap, origSnap, ecuSnap)
		dlg.scanMu.Lock()
		stillCurrent := dlg.scanGen == gen
		if stillCurrent {
			dlg.pendingTbl = tbl
		}
		dlg.scanMu.Unlock()
		if stillCurrent && hwnd != 0 {
			fnPostMessageW.Call(uintptr(hwnd), gWMAppDTCScanDone, uintptr(gen), 0)
		}
	}()
}

func (dlg *dtcDialogState) onAsyncScanDone(gen uint64) {
	if dlg == nil {
		return
	}
	dlg.scanMu.Lock()
	if gen != dlg.scanGen {
		dlg.scanMu.Unlock()
		return
	}
	tbl := dlg.pendingTbl
	dlg.pendingTbl = nil
	dlg.scanning = false
	dlg.scanMu.Unlock()

	dlg.table = tbl
	dlg.applyFilter()
	if dlg.table == nil || len(dlg.table.Entries) == 0 {
		dlg.statusText = tr("dtc_none_found", "No SAE J2012 DTC table detected in current ROM.")
	} else {
		dlg.statusText = fmt.Sprintf(tr("dtc_found_fmt", "Detected %d DTC(s) [%s | %s]"),
			len(dlg.table.Entries), dlg.table.Source, dlg.table.Family)
	}
	if dlg.hwnd != 0 {
		fnInvalidateRect.Call(uintptr(dlg.hwnd), 0, 0)
	}
}

func (dlg *dtcDialogState) rescan() {
	if dlg == nil || dlg.parent == nil {
		return
	}
	if dlg.parent.img == nil {
		dlg.table = nil
		dlg.filteredIdx = nil
		dlg.statusText = tr("st_open_bin_first", "Open a main binary (Ctrl+B) first.")
		return
	}
	dlg.table = binols.DetectarDTCs(dlg.parent.img, dlg.parent.imgOrig, dlg.parent.ecu)
	dlg.applyFilter()
	if dlg.table == nil || len(dlg.table.Entries) == 0 {
		dlg.statusText = tr("dtc_none_found", "No SAE J2012 DTC table detected in current ROM.")
	} else {
		dlg.statusText = fmt.Sprintf(tr("dtc_found_fmt", "Detected %d DTC(s) [%s | %s]"),
			len(dlg.table.Entries), dlg.table.Source, dlg.table.Family)
	}
}

func (dlg *dtcDialogState) applyFilter() {
	q := getCtrlText(dlg.edtSearch)
	dlg.filteredIdx = binols.FiltrarDTCsPorGrupo(dlg.table, dlg.activeGroup, q)
	if dlg.selRow >= len(dlg.filteredIdx) {
		dlg.selRow = len(dlg.filteredIdx) - 1
	}
	if dlg.selRow < 0 {
		dlg.selRow = 0
	}
	dlg.scroll = clampScrollPos(dlg.scroll, dlg.visibleRows(), len(dlg.filteredIdx))
	if dlg.hwnd != 0 {
		fnInvalidateRect.Call(uintptr(dlg.hwnd), 0, 0)
	}
}

func (dlg *dtcDialogState) visibleRows() int {
	vis := int((dlg.listRect.Bottom - (dlg.listRect.Top + 26)) / 24)
	if vis < 1 {
		vis = 1
	}
	return vis
}

func (dlg *dtcDialogState) relayout() {
	if dlg == nil || dlg.hwnd == 0 {
		return
	}
	var rc gRect
	fnGetClientRect.Call(uintptr(dlg.hwnd), uintptr(unsafe.Pointer(&rc)))
	cw := rc.Right - rc.Left
	ch := rc.Bottom - rc.Top
	if cw < 640 || ch < 360 {
		return
	}
	const pad = int32(16)
	lblW := int32(120)
	rescanW := int32(184)
	edtX := pad + lblW + 6
	edtW := cw - pad - edtX - rescanW - 8
	if edtW < 140 {
		edtW = 140
	}
	fnMoveWindow.Call(uintptr(dlg.lblSearch), uintptr(pad), 18, uintptr(lblW), 22, 1)
	fnMoveWindow.Call(uintptr(dlg.edtSearch), uintptr(edtX), 14, uintptr(edtW), 26, 1)
	fnMoveWindow.Call(uintptr(dlg.btnRescan), uintptr(cw-pad-rescanW), 13, uintptr(rescanW), 28, 1)

	btnW := (cw - 2*pad - 3*8) / 4
	fnMoveWindow.Call(uintptr(dlg.btnToggle), uintptr(pad), 48, uintptr(btnW), 28, 1)
	fnMoveWindow.Call(uintptr(dlg.btnAllOff), uintptr(pad+btnW+8), 48, uintptr(btnW), 28, 1)
	fnMoveWindow.Call(uintptr(dlg.btnRestore), uintptr(pad+2*(btnW+8)), 48, uintptr(btnW), 28, 1)
	fnMoveWindow.Call(uintptr(dlg.btnExport), uintptr(pad+3*(btnW+8)), 48, uintptr(cw-pad-(pad+3*(btnW+8))), 28, 1)

	dlg.chipStripRect = gRect{Left: pad, Top: 84, Right: cw - pad, Bottom: 112}
	dlg.chipRects = make([]gRect, len(dlg.groups))
	if len(dlg.groups) > 0 {
		gap := int32(5)
		avail := cw - 2*pad - int32(len(dlg.groups)-1)*gap
		weights := make([]int32, len(dlg.groups))
		var sumW int32
		for i, grp := range dlg.groups {
			lbl := tr(grp.LabelKey, grp.LabelDef)
			w := int32(len([]rune(lbl))*8 + 16)
			if w < 46 {
				w = 46
			}
			weights[i] = w
			sumW += w
		}
		cx := pad
		for i := range dlg.groups {
			cwChip := (weights[i] * avail) / sumW
			if cwChip < 42 {
				cwChip = 42
			}
			rRight := cx + cwChip
			if i == len(dlg.groups)-1 {
				rRight = cw - pad
			}
			dlg.chipRects[i] = gRect{Left: cx, Top: 85, Right: rRight, Bottom: 111}
			cx = rRight + gap
		}
	}

	dlg.summaryRect = gRect{Left: pad, Top: 118, Right: cw - pad, Bottom: 142}
	footY := ch - 44
	fnMoveWindow.Call(uintptr(dlg.btnClose), uintptr(cw-pad-120), uintptr(footY), 120, 30, 1)
	fnMoveWindow.Call(uintptr(dlg.btnModules), uintptr(cw-pad-120-8-168), uintptr(footY), 168, 30, 1)

	listBot := footY - 12
	if listBot < 200 {
		listBot = 200
	}
	dlg.listRect = gRect{Left: pad, Top: 148, Right: cw - pad, Bottom: listBot}
	dlg.scroll = clampScrollPos(dlg.scroll, dlg.visibleRows(), len(dlg.filteredIdx))
	fnInvalidateRect.Call(uintptr(dlg.hwnd), 0, 0)
}

func (dlg *dtcDialogState) toggleSelected() {
	if dlg == nil || dlg.scanning || dlg.parent == nil || dlg.parent.img == nil || dlg.table == nil || len(dlg.filteredIdx) == 0 {
		return
	}
	if dlg.selRow < 0 || dlg.selRow >= len(dlg.filteredIdx) {
		return
	}
	idx := dlg.filteredIdx[dlg.selRow]
	e := dlg.table.Entries[idx]
	err := dlg.parent.ejecutarTransaccionConRollback("DTC Toggle "+e.Code, false, func(_ func(int, string) bool) error {
		_, e2 := binols.AlternarDTC(dlg.parent.img, dlg.table, idx)
		return e2
	})
	if err != nil {
		dlg.statusText = err.Error()
	} else {
		st := "ON"
		if !dlg.table.Entries[idx].Active {
			st = "OFF"
		}
		dlg.statusText = fmt.Sprintf("DTC %s -> %s", e.Code, st)
	}
	fnInvalidateRect.Call(uintptr(dlg.hwnd), 0, 0)
}

func (dlg *dtcDialogState) disableFilteredBatch() {
	if dlg == nil || dlg.scanning || dlg.parent == nil || dlg.parent.img == nil || dlg.table == nil || len(dlg.filteredIdx) == 0 {
		return
	}
	var targets []int
	var rows []riskyPreviewRow
	for _, idx := range dlg.filteredIdx {
		e := dlg.table.Entries[idx]
		if !e.Active {
			continue
		}
		targets = append(targets, idx)
		if len(rows) < 120 {
			rows = append(rows, riskyPreviewRow{
				Item:   e.Code,
				Addr:   fmt.Sprintf("0x%06X", e.SwitchAddr),
				Before: "ON",
				After:  "OFF",
				Delta:  e.Description,
			})
		}
	}
	if len(targets) == 0 {
		return
	}
	spec := riskyChangeSpec{
		OperationName:   tr("dtc_op_alloff", "Disable Filtered DTCs"),
		ImpactDTCs:      len(targets),
		ImpactBytes:     len(targets),
		DefaultSnapshot: true,
		Rows:            rows,
	}
	confirmed, autoSnap := dlg.parent.confirmarCambioDeRiesgoGUI(spec)
	if !confirmed {
		return
	}
	changed := 0
	err := dlg.parent.ejecutarTransaccionConRollback(spec.OperationName, autoSnap, func(_ func(int, string) bool) error {
		var e2 error
		changed, e2 = binols.DesactivarDTCs(dlg.parent.img, dlg.table, targets)
		return e2
	})
	if err != nil {
		dlg.statusText = err.Error()
	} else {
		dlg.statusText = fmt.Sprintf(tr("dtc_disabled_fmt", "Disabled %d DTC(s) cleanly."), changed)
	}
	fnInvalidateRect.Call(uintptr(dlg.hwnd), 0, 0)
}

func (dlg *dtcDialogState) restoreAll() {
	if dlg == nil || dlg.scanning || dlg.parent == nil || dlg.parent.img == nil || dlg.table == nil {
		return
	}
	restored := 0
	err := dlg.parent.ejecutarTransaccionConRollback(tr("dtc_btn_restore", "Restore Original"), false, func(_ func(int, string) bool) error {
		var e2 error
		restored, e2 = binols.RestaurarDTCs(dlg.parent.img, dlg.table, nil)
		return e2
	})
	if err != nil {
		dlg.statusText = err.Error()
	} else {
		dlg.statusText = fmt.Sprintf(tr("dtc_restored_fmt", "Restored %d DTC(s) to factory state."), restored)
	}
	fnInvalidateRect.Call(uintptr(dlg.hwnd), 0, 0)
}

func (dlg *dtcDialogState) exportCSV() {
	if dlg == nil || dlg.table == nil || len(dlg.table.Entries) == 0 {
		return
	}
	flt := makeFilterUTF16("CSV (*.csv)", "*.csv", "All (*.*)", "*.*")
	dst, ok := dialogGuardarArchivo(dlg.hwnd, tr("dtc_btn_export", "Export CSV..."), "dtc_list.csv", flt)
	if !ok {
		return
	}
	if filepath.Ext(dst) == "" {
		dst += ".csv"
	}
	var sb strings.Builder
	sb.WriteString("Code,Hex,Status,Modified,SwitchMode,CodeAddr,SwitchAddr,Description\n")
	for _, e := range dlg.table.Entries {
		st := "ON"
		if !e.Active {
			st = "OFF"
		}
		fmt.Fprintf(&sb, "%s,0x%04X,%s,%v,%s,0x%06X,0x%06X,\"%s\"\n",
			e.Code, e.ManufacturerCode, st, e.Modified, e.SwitchMode, e.CodeAddr, e.SwitchAddr,
			strings.ReplaceAll(e.Description, "\"", "'"))
	}
	if err := os.WriteFile(dst, []byte(sb.String()), 0644); err != nil {
		dlg.statusText = err.Error()
	} else {
		dlg.statusText = fmt.Sprintf("CSV: %s (%d DTCs)", filepath.Base(dst), len(dlg.table.Entries))
	}
	fnInvalidateRect.Call(uintptr(dlg.hwnd), 0, 0)
}

func dtcDlgWndProc(hwnd syscall.Handle, msg uint32, wParam, lParam uintptr) uintptr {
	dlg := activeDTCDlg
	if dlg == nil || dlg.hwnd != hwnd {
		r, _, _ := fnDefWindowProcW.Call(uintptr(hwnd), uintptr(msg), wParam, lParam)
		return r
	}
	g := dlg.parent
	switch msg {
	case gWMGetMinMaxInfo:
		if lParam != 0 {
			mmi := (*aiMinMaxInfo)(ptrFromLParam(lParam))
			mmi.MinTrackSize.X = 760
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
			isPrimary := dis.ctlID == idDtcBtnToggle
			isDanger := dis.ctlID == idDtcBtnAllOff
			dibujarBotonDialogoOscuro(dis, isPrimary, isDanger, g.fontUI)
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
	case 0x020A: // WM_MOUSEWHEEL
		delta := int16((wParam >> 16) & 0xFFFF)
		if delta > 0 {
			dlg.scroll -= 3
		} else {
			dlg.scroll += 3
		}
		dlg.scroll = clampScrollPos(dlg.scroll, dlg.visibleRows(), len(dlg.filteredIdx))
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
		for i, cr := range dlg.chipRects {
			if x >= cr.Left && x <= cr.Right && y >= cr.Top && y <= cr.Bottom {
				dlg.activeGroup = dlg.groups[i].ID
				dlg.scroll = 0
				dlg.selRow = 0
				dlg.applyFilter()
				return 0
			}
		}
		if x >= dlg.listRect.Left && x < dlg.listRect.Right-14 && y >= dlg.listRect.Top+26 && y < dlg.listRect.Bottom {
			row := dlg.scroll + int((y-(dlg.listRect.Top+26))/24)
			if row >= 0 && row < len(dlg.filteredIdx) {
				dlg.selRow = row
				fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			}
		}
		return 0
	case 0x0203: // WM_LBUTTONDBLCLK
		x := int32(int16(lParam & 0xFFFF))
		y := int32(int16((lParam >> 16) & 0xFFFF))
		if x >= dlg.listRect.Left && x < dlg.listRect.Right-14 && y >= dlg.listRect.Top+26 && y < dlg.listRect.Bottom {
			row := dlg.scroll + int((y-(dlg.listRect.Top+26))/24)
			if row >= 0 && row < len(dlg.filteredIdx) {
				dlg.selRow = row
				dlg.toggleSelected()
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
	case gWMAppDTCScanDone:
		dlg.onAsyncScanDone(uint64(wParam))
		return 0
	case gWMCommand:
		cid := uint32(wParam & 0xFFFF)
		code := uint32((wParam >> 16) & 0xFFFF)
		if cid == idDtcEdtSearch && code == 0x0300 { // EN_CHANGE
			dlg.applyFilter()
			return 0
		}
		switch cid {
		case idDtcBtnRescan:
			dlg.rescanAsync()
			return 0
		case idDtcBtnToggle:
			dlg.toggleSelected()
			return 0
		case idDtcBtnAllOff:
			dlg.disableFilteredBatch()
			return 0
		case idDtcBtnRestore:
			dlg.restoreAll()
			return 0
		case idDtcBtnExport:
			dlg.exportCSV()
			return 0
		case idDtcBtnModules:
			g.abrirDialogoRecetasTuning()
			return 0
		case idDtcBtnClose:
			fnDestroyWindow.Call(uintptr(hwnd))
			return 0
		}
	case gWMClose:
		fnDestroyWindow.Call(uintptr(hwnd))
		return 0
	case gWMDestroy:
		dlg.scanMu.Lock()
		dlg.scanGen++
		dlg.scanning = false
		dlg.pendingTbl = nil
		dlg.scanMu.Unlock()
		activeDTCDlg = nil
		return 0
	}
	r, _, _ := fnDefWindowProcW.Call(uintptr(hwnd), uintptr(msg), wParam, lParam)
	return r
}

func (dlg *dtcDialogState) pintar(hdc syscall.Handle, cw, ch int32) {
	th := currentTheme()
	fillSolidRect(hdc, 0, 0, cw, ch, th.Bg.r, th.Bg.g, th.Bg.b)

	// Tira de filtros rápidos por subsistema ECU (All | EGR | DPF/FAP | SCR | Cat/O2 | Swirl | TVA | MAF | SAP/EVAP | IMMO)
	for i, grp := range dlg.groups {
		if i >= len(dlg.chipRects) {
			break
		}
		cr := dlg.chipRects[i]
		active := dlg.activeGroup == grp.ID
		bg := th.Panel
		bd := th.Border
		fg := th.Muted
		if active {
			bg = blendRGB(th.Panel, th.Accent, 0.35)
			bd = th.Accent
			fg = th.Text
		}
		fillSolidRect(hdc, cr.Left, cr.Top, cr.Right, cr.Bottom, bg.r, bg.g, bg.b)
		frameSolidRect(hdc, cr.Left, cr.Top, cr.Right, cr.Bottom, bd.r, bd.g, bd.b)
		lbl := tr(grp.LabelKey, grp.LabelDef)
		drawTextAt(hdc, dlg.parent.fontUI, lbl, cr.Left+3, cr.Top, cr.Right-3, cr.Bottom,
			fg.r, fg.g, fg.b, gDTCenter|gDTVCenter|gDTSingleLine|0x00008000|0x00000800)
	}

	// Barra de contadores (Total | Activos | Desactivados | Modificados)
	sum := binols.ContarResumenDTC(dlg.table)
	sr := dlg.summaryRect
	barBg := blendRGB(th.Panel, th.Bg, 0.25)
	fillSolidRect(hdc, sr.Left, sr.Top, sr.Right, sr.Bottom, barBg.r, barBg.g, barBg.b)
	frameSolidRect(hdc, sr.Left, sr.Top, sr.Right, sr.Bottom, th.Border.r, th.Border.g, th.Border.b)
	fam := "-"
	src := "-"
	if dlg.table != nil {
		fam = dlg.table.Family
		src = dlg.table.Source
	}
	sumTxt := fmt.Sprintf(tr("dtc_summary_fmt", "Total: %d  |  Active: %d  |  Disabled: %d  |  Modified: %d  |  %s (%s)"),
		sum.Total, sum.Active, sum.Disabled, sum.Modified, fam, src)
	sumFont := dlg.parent.fontUI
	if dlg.parent.medirTextoUI(sumTxt) > (sr.Right-sr.Left-20) {
		sumTxt = fmt.Sprintf("Total:%d | ON:%d | OFF:%d | Mod:%d | %s [%s]",
			sum.Total, sum.Active, sum.Disabled, sum.Modified, fam, src)
	}
	drawTextAt(hdc, sumFont, sumTxt, sr.Left+10, sr.Top, sr.Right-10, sr.Bottom,
		th.Accent.r, th.Accent.g, th.Accent.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000|0x00000800)

	// Lista de DTCs
	lr := dlg.listRect
	listBg := darkenRGB(th.Bg, 0.16)
	fillSolidRect(hdc, lr.Left, lr.Top, lr.Right, lr.Bottom, listBg.r, listBg.g, listBg.b)
	frameSolidRect(hdc, lr.Left, lr.Top, lr.Right, lr.Bottom, th.Border.r, th.Border.g, th.Border.b)

	hdrBg := th.Panel
	fillSolidRect(hdc, lr.Left+1, lr.Top+1, lr.Right-1, lr.Top+26, hdrBg.r, hdrBg.g, hdrBg.b)
	drawTextAt(hdc, dlg.parent.fontMono,
		tr("dtc_list_hdr", "Code   | Hex    | State | Mode      | Addr     | Description"),
		lr.Left+10, lr.Top+1, lr.Right-20, lr.Top+26,
		th.Muted.r, th.Muted.g, th.Muted.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000|0x00000800)

	vis := dlg.visibleRows()
	total := len(dlg.filteredIdx)
	if total == 0 {
		msg := dlg.statusText
		if msg == "" {
			msg = tr("dtc_none_found", "No SAE J2012 DTC table detected in current ROM.")
		}
		drawTextAt(hdc, dlg.parent.fontUI, msg, lr.Left+14, lr.Top+38, lr.Right-14, lr.Top+68,
			th.Muted.r, th.Muted.g, th.Muted.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000|0x00000800)
	} else {
		rightLim := lr.Right - 16
		for i := 0; i < vis && dlg.scroll+i < total; i++ {
			rowIdx := dlg.scroll + i
			e := dlg.table.Entries[dlg.filteredIdx[rowIdx]]
			ry := lr.Top + 26 + int32(i)*24
			if rowIdx == dlg.selRow {
				selBg := blendRGB(th.Panel, th.Accent, 0.28)
				fillSolidRect(hdc, lr.Left+1, ry, rightLim, ry+24, selBg.r, selBg.g, selBg.b)
			} else if i%2 == 1 {
				altBg := blendRGB(listBg, th.Panel, 0.25)
				fillSolidRect(hdc, lr.Left+1, ry, rightLim, ry+24, altBg.r, altBg.g, altBg.b)
			}
			st := "ON "
			col := th.Text
			if !e.Active {
				st = "OFF"
				col = rgbColor{240, 120, 120}
			} else if e.Modified {
				col = th.Accent
			}
			addr := e.SwitchAddr
			if addr == 0 {
				addr = e.CodeAddr
			}
			line := fmt.Sprintf("%-6s | 0x%04X | %-5s | %-9s | 0x%06X | %s",
				e.Code, e.ManufacturerCode, st, string(e.SwitchMode), addr, e.Description)
			drawTextAt(hdc, dlg.parent.fontMono, line, lr.Left+10, ry, rightLim-4, ry+24,
				col.r, col.g, col.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000|0x00000800)
		}
		if total > vis {
			dlg.vScroll.Draw(hdc, lr.Right-15, lr.Top+26, lr.Right-1, lr.Bottom-1, dlg.scroll, vis, total)
		} else {
			dlg.vScroll.visible = false
		}
	}

	// Pie de estado
	drawTextAt(hdc, dlg.parent.fontUI, dlg.statusText, 16, ch-42, cw-324, ch-12,
		th.Muted.r, th.Muted.g, th.Muted.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000|0x00000800)
}
