//go:build windows

// Advanced ECU Electronics Suite Dialog for Binols 7.2.2:
//   - Tab 0: OBD Read Unlock (Gen1 / Gen2 / Gen2Pre2020 / MEVD17.2.G) + TriCore FADECAFE/RSA Checksums
//   - Tab 1: Porsche / Continental BCM DFlash (16 KB) Decoder & CRC16 Block Verifier
//   - Tab 2: Optional Legal BYO 32-bit Checksum Plugins (binols-chk32.exe, ZERO bundled DLLs)
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"binols"
)

const (
	idMenuECUSuite = 1622

	idEcuTabOBD   = 4150
	idEcuTabBCM   = 4151
	idEcuTabBYO   = 4152
	idEcuBtnAct1  = 4153
	idEcuBtnAct2  = 4154
	idEcuBtnAct3  = 4155
	idEcuBtnClose = 4156
)

type ecuSuiteDialogState struct {
	parent      *guiAppState
	hwnd        syscall.Handle
	activeTab   int // 0=OBD/TriCore, 1=BCM, 2=BYO-DLL
	obdFindings []binols.OBDUnlockFinding
	tcBlocks    []binols.TriCoreDescriptorBlock
	bcmRes      *binols.BCMDecodeResult
	byoCfg      binols.BYODLLConfig
	byoPlugins  []binols.BYODLLPluginInfo
	lines       []string
	scroll      int
	statusText  string

	btnTab0  syscall.Handle
	btnTab1  syscall.Handle
	btnTab2  syscall.Handle
	btnAct1  syscall.Handle
	btnAct2  syscall.Handle
	btnAct3  syscall.Handle
	btnClose syscall.Handle

	listRect gRect
	vScroll  darkVScrollBar
}

var activeECUSuiteDlg *ecuSuiteDialogState

func (g *guiAppState) abrirDialogoSuiteECU(initialTab int) {
	if activeECUSuiteDlg != nil && activeECUSuiteDlg.hwnd != 0 {
		if initialTab >= 0 && initialTab <= 2 {
			activeECUSuiteDlg.switchTab(initialTab)
		}
		fnShowWindow.Call(uintptr(activeECUSuiteDlg.hwnd), 9) // SW_RESTORE
		fnSetFocus.Call(uintptr(activeECUSuiteDlg.hwnd))
		return
	}

	cls := utf16Ptr("BinolsECUSuiteDlgClass")
	hCur, _, _ := fnLoadCursorW.Call(0, gIDCArrow)
	hIconBig, hIconSm := crearIconosPikachu()
	wc := gWndClassExW{
		cbSize:        uint32(unsafe.Sizeof(gWndClassExW{})),
		lpfnWndProc:   syscall.NewCallback(ecuSuiteDlgWndProc),
		hInstance:     g.hInst,
		hIcon:         hIconBig,
		hCursor:       syscall.Handle(hCur),
		hbrBackground: g.brushBg,
		lpszClassName: cls,
		hIconSm:       hIconSm,
	}
	fnRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	if initialTab < 0 || initialTab > 2 {
		initialTab = 0
	}
	dlg := &ecuSuiteDialogState{
		parent:    g,
		activeTab: initialTab,
		byoCfg:    binols.CargarConfigBYODLL(""),
	}
	activeECUSuiteDlg = dlg

	style := uint32(gWSOverlappedWindow | gWSVisible | gWSClipChildren)
	dlgW, dlgH := ajustarTamanoVentanaCliente(1020, 540, style, 0)
	px, py := centrarVentanaSobrePadre(g.hwnd, dlgW, dlgH)

	hwnd, _, _ := fnCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(cls)),
		uintptr(unsafe.Pointer(utf16Ptr("Binols 7.3.2 — "+tr("ecu_suite_title", "ECU Suite: OBD Unlock, TriCore, BCM & BYO-DLL")))),
		uintptr(style),
		uintptr(px), uintptr(py), uintptr(dlgW), uintptr(dlgH),
		uintptr(g.hwnd), 0, uintptr(g.hInst), 0,
	)
	if hwnd == 0 {
		activeECUSuiteDlg = nil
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

	dlg.btnTab0 = mkBtn(tr("ecu_tab_obd", "OBD Unlock & TriCore RSA"), 16, 14, 276, 30, idEcuTabOBD)
	dlg.btnTab1 = mkBtn(tr("ecu_tab_bcm", "Porsche / Continental BCM (16 KB)"), 300, 14, 276, 30, idEcuTabBCM)
	dlg.btnTab2 = mkBtn(tr("ecu_tab_byo", "BYO 32-bit Plugins (binols-chk32)"), 584, 14, 280, 30, idEcuTabBYO)

	dlg.btnAct1 = mkBtn("", 16, 52, 276, 28, idEcuBtnAct1)
	dlg.btnAct2 = mkBtn("", 300, 52, 276, 28, idEcuBtnAct2)
	dlg.btnAct3 = mkBtn("", 584, 52, 280, 28, idEcuBtnAct3)
	dlg.btnClose = mkBtn(tr("btn_close", "Close"), 744, 496, 120, 30, idEcuBtnClose)

	dlg.switchTab(initialTab)
	dlg.relayout()
	fnShowWindow.Call(uintptr(dlg.hwnd), gSWShow)
	fnUpdateWindow.Call(uintptr(dlg.hwnd))
}

func (dlg *ecuSuiteDialogState) switchTab(tab int) {
	dlg.activeTab = tab
	dlg.scroll = 0
	switch tab {
	case 0:
		setCtrlText(dlg.btnAct1, tr("ecu_obd_scan", "Scan OBD Unlock + TriCore"))
		setCtrlText(dlg.btnAct2, tr("ecu_obd_apply", "Apply OBD Unlock (Safe)"))
		setCtrlText(dlg.btnAct3, tr("ecu_tc_fix", "Fix TriCore / Ext Checksums"))
		dlg.runScanOBDAndTriCore()
	case 1:
		setCtrlText(dlg.btnAct1, tr("ecu_bcm_rom", "Analyze Open ROM as BCM"))
		setCtrlText(dlg.btnAct2, tr("ecu_bcm_open", "Open BCM 16 KB Dump..."))
		setCtrlText(dlg.btnAct3, tr("ecu_bcm_exp", "Export BCM Report (.txt)"))
		dlg.runAnalyzeOpenBCM()
	case 2:
		setCtrlText(dlg.btnAct1, tr("ecu_byo_pick", "Select Local DLL Folder..."))
		setCtrlText(dlg.btnAct2, tr("ecu_byo_ping", "Test binols-chk32 Bridge"))
		setCtrlText(dlg.btnAct3, tr("ecu_byo_save", "Save Plugin Folder"))
		dlg.refreshBYOView()
	}
	for _, h := range []syscall.Handle{dlg.btnTab0, dlg.btnTab1, dlg.btnTab2, dlg.btnAct1, dlg.btnAct2, dlg.btnAct3} {
		fnInvalidateRect.Call(uintptr(h), 0, 1)
	}
	fnInvalidateRect.Call(uintptr(dlg.hwnd), 0, 0)
}

func (dlg *ecuSuiteDialogState) runScanOBDAndTriCore() {
	dlg.lines = nil
	if dlg.parent.img == nil {
		dlg.statusText = tr("st_open_bin_first", "Open a main binary (Ctrl+B) first.")
		dlg.lines = []string{dlg.statusText}
		return
	}
	dlg.obdFindings = binols.DetectarOBDUnlock(dlg.parent.img)
	var base uint64
	if len(dlg.parent.img.Segmentos) > 0 {
		base = dlg.parent.img.Segmentos[0].Inicio
	}
	buf := dlg.parent.img.ABin()
	dlg.tcBlocks = binols.EscanearTriCoreDescriptores(buf, base)
	esTC, alertaRSA := binols.DetectarFirmaTriCoreRSA(buf)
	extRes := binols.DetectarChecksumsEstructuralesBytes(buf, base)

	dlg.lines = append(dlg.lines, fmt.Sprintf("=== OBD Read Unlock (%d match(es)) ===", len(dlg.obdFindings)))
	if len(dlg.obdFindings) == 0 {
		dlg.lines = append(dlg.lines, "  No locked/unlocked Gen1 / Gen2 / Gen2Pre2020 / MEVD17.2.G OBD guard found.")
	} else {
		for _, f := range dlg.obdFindings {
			dlg.lines = append(dlg.lines, fmt.Sprintf("  [%s] %s @0x%06X (%d%%) %s -> %s",
				f.Status, f.Variant, f.Offset, f.Confidence, f.OrigHex, f.PatchHex))
			dlg.lines = append(dlg.lines, "    "+f.Description)
		}
	}
	dlg.lines = append(dlg.lines, "")
	dlg.lines = append(dlg.lines, fmt.Sprintf("=== TriCore FADECAFE/CAFEAFFE/DEADBEEF & Structural Engine (TriCore=%v, RSA/TPROT=%v) ===", esTC, alertaRSA))
	if extRes.Familia != "" {
		dlg.lines = append(dlg.lines, fmt.Sprintf("  Detected Family: %s (%d structural block(s))", extRes.Familia, len(extRes.Bloques)))
		if extRes.Advertencia != "" {
			dlg.lines = append(dlg.lines, "  [!] "+extRes.Advertencia)
		}
	}
	for _, b := range dlg.tcBlocks {
		st := "DIFF"
		if b.Valid {
			st = "OK"
		}
		dlg.lines = append(dlg.lines, fmt.Sprintf("  %s @0x%06X [0x%06X..0x%06X] %s stored=0x%08X calc=0x%08X [%s]",
			b.MagicName, b.ChecksumOff, b.Start, b.End, b.AlgoName, b.Stored, b.Calculated, st))
	}
	dlg.statusText = fmt.Sprintf("OBD=%d | TriCore desc=%d | Family=%s", len(dlg.obdFindings), len(dlg.tcBlocks), extRes.Familia)
}

func (dlg *ecuSuiteDialogState) applyOBDUnlockSafe() {
	if dlg.parent.img == nil {
		return
	}
	var locked []binols.OBDUnlockFinding
	var rows []riskyPreviewRow
	for _, f := range dlg.obdFindings {
		if f.Status == "Locked" {
			locked = append(locked, f)
			rows = append(rows, riskyPreviewRow{
				Item:   string(f.Variant),
				Addr:   fmt.Sprintf("0x%06X", f.Offset),
				Before: f.OrigHex,
				After:  f.PatchHex,
				Delta:  f.Description,
			})
		}
	}
	if len(locked) == 0 {
		dlg.statusText = tr("ecu_obd_none", "No locked OBD Read pattern ready to unlock.")
		fnInvalidateRect.Call(uintptr(dlg.hwnd), 0, 0)
		return
	}
	spec := riskyChangeSpec{
		OperationName:   "OBD Read Unlock",
		ImpactMaps:      len(locked),
		ImpactBytes:     len(locked),
		DefaultSnapshot: true,
		Rows:            rows,
	}
	confirmed, autoSnap := dlg.parent.confirmarCambioDeRiesgoGUI(spec)
	if !confirmed {
		return
	}
	totalBytes := 0
	err := dlg.parent.ejecutarTransaccionConRollback("OBD Read Unlock", autoSnap, func(_ func(int, string) bool) error {
		for _, f := range locked {
			n, e := binols.AplicarOBDUnlock(dlg.parent.img, f)
			if e != nil {
				return e
			}
			totalBytes += n
		}
		return nil
	})
	if err != nil {
		dlg.statusText = err.Error()
	} else {
		dlg.runScanOBDAndTriCore()
		dlg.statusText = fmt.Sprintf("OBD Read Unlock applied (%d B modified).", totalBytes)
	}
	fnInvalidateRect.Call(uintptr(dlg.hwnd), 0, 0)
}

func (dlg *ecuSuiteDialogState) fixTriCoreAndExtChecksums() {
	if dlg.parent.img == nil {
		return
	}
	fixed := 0
	var fam string
	err := dlg.parent.ejecutarTransaccionConRollback("TriCore/Ext Checksums", true, func(_ func(int, string) bool) error {
		var res binols.ResultadoEstructural
		fixed, res = binols.CorregirChecksumsEstructurales(dlg.parent.img)
		fam = res.Familia
		return nil
	})
	if err != nil {
		dlg.statusText = err.Error()
	} else {
		dlg.runScanOBDAndTriCore()
		dlg.statusText = fmt.Sprintf("Structural checksums fixed: %d block(s) [%s]", fixed, fam)
	}
	fnInvalidateRect.Call(uintptr(dlg.hwnd), 0, 0)
}

func (dlg *ecuSuiteDialogState) runAnalyzeOpenBCM() {
	if dlg.parent.img == nil {
		dlg.bcmRes = nil
		dlg.statusText = tr("st_open_bin_first", "Open a main binary (Ctrl+B) first.")
		dlg.lines = []string{dlg.statusText, tr("ecu_bcm_hint", "Or click 'Open BCM 16 KB Dump...' to inspect a Porsche/Continental DFlash file directly.")}
		return
	}
	dlg.bcmRes = binols.DecodificarBCM(dlg.parent.img.ABin())
	dlg.populateBCMLines()
}

func (dlg *ecuSuiteDialogState) openBCMDumpFile() {
	flt := makeFilterUTF16("BCM DFlash (*.bin;*.eep;*.dflash)", "*.bin;*.eep;*.dflash", "All (*.*)", "*.*")
	src, ok := dialogAbrirArchivo(dlg.hwnd, tr("ecu_bcm_open", "Open BCM 16 KB Dump..."), flt)
	if !ok {
		return
	}
	raw, err := os.ReadFile(src)
	if err != nil {
		dlg.statusText = err.Error()
		fnInvalidateRect.Call(uintptr(dlg.hwnd), 0, 0)
		return
	}
	dlg.bcmRes = binols.DecodificarBCM(raw)
	dlg.populateBCMLines()
	dlg.statusText = fmt.Sprintf("BCM: %s (%d B)", filepath.Base(src), len(raw))
	fnInvalidateRect.Call(uintptr(dlg.hwnd), 0, 0)
}

func (dlg *ecuSuiteDialogState) populateBCMLines() {
	dlg.lines = nil
	if dlg.bcmRes == nil {
		return
	}
	for _, l := range strings.Split(strings.TrimSpace(binols.FormatearResumenBCM(dlg.bcmRes)), "\n") {
		dlg.lines = append(dlg.lines, l)
	}
	dlg.lines = append(dlg.lines, "")
	dlg.lines = append(dlg.lines, "Offset   | Size  | Block Name                 | Status")
	for _, b := range dlg.bcmRes.Blocks {
		dlg.lines = append(dlg.lines, fmt.Sprintf("0x%04X   | %4dB | %-26s | %s",
			b.Offset, b.Size, truncFase3(b.Name, 26), b.Summary))
	}
	dlg.statusText = fmt.Sprintf("%s | PN=%s | VIN=%s", dlg.bcmRes.ProfileID, dlg.bcmRes.PartNumber, dlg.bcmRes.VIN)
}

func (dlg *ecuSuiteDialogState) exportBCMReport() {
	if dlg.bcmRes == nil {
		return
	}
	flt := makeFilterUTF16("Text Report (*.txt)", "*.txt", "All (*.*)", "*.*")
	dst, ok := dialogGuardarArchivo(dlg.hwnd, tr("ecu_bcm_exp", "Export BCM Report (.txt)"), "bcm_report.txt", flt)
	if !ok {
		return
	}
	if filepath.Ext(dst) == "" {
		dst += ".txt"
	}
	_ = os.WriteFile(dst, []byte(strings.Join(dlg.lines, "\n")+"\n"), 0644)
	dlg.statusText = "Saved: " + filepath.Base(dst)
	fnInvalidateRect.Call(uintptr(dlg.hwnd), 0, 0)
}

func (dlg *ecuSuiteDialogState) refreshBYOView() {
	dlg.lines = []string{
		tr("ecu_byo_notice", "ZERO proprietary DLLs are bundled in Binols. Point to your own licensed local WinOLS plugin folder."),
		fmt.Sprintf("Configured folder: %s", fallbackDashGUI(dlg.byoCfg.PluginDir)),
		fmt.Sprintf("Bridge binary:     %s", fallbackDashGUI(binols.LocalizarPuenteChk32(dlg.byoCfg.BridgePath))),
		"",
	}
	if dlg.byoCfg.PluginDir != "" {
		list, err := binols.ListarPluginsBYODLL(dlg.byoCfg.PluginDir)
		if err != nil {
			dlg.lines = append(dlg.lines, "Error scanning folder: "+err.Error())
		} else {
			dlg.byoPlugins = list
			dlg.lines = append(dlg.lines, fmt.Sprintf("Detected %d plugin DLL(s):", len(list)))
			for _, p := range list {
				dlg.lines = append(dlg.lines, fmt.Sprintf("  %-22s | %8d B | %s | PE32=%v",
					p.Name, p.SizeBytes, p.Machine, p.IsPE32))
			}
		}
	}
	dlg.statusText = fmt.Sprintf("BYO-DLL folder: %s (%d DLL)", fallbackDashGUI(dlg.byoCfg.PluginDir), len(dlg.byoPlugins))
}

func (dlg *ecuSuiteDialogState) pickBYOFolderViaDLL() {
	flt := makeFilterUTF16("WinOLS Checksum DLL (OLS*.dll;DEV*.dll)", "OLS*.dll;DEV*.dll", "All DLL (*.dll)", "*.dll")
	src, ok := dialogAbrirArchivo(dlg.hwnd, tr("ecu_byo_pick", "Select Local DLL Folder..."), flt)
	if !ok {
		return
	}
	dlg.byoCfg.PluginDir = filepath.Dir(src)
	dlg.byoCfg.Enabled = true
	dlg.refreshBYOView()
	fnInvalidateRect.Call(uintptr(dlg.hwnd), 0, 0)
}

func (dlg *ecuSuiteDialogState) testChk32Bridge() {
	resp, err := binols.EjecutarPuenteChk32(dlg.byoCfg.BridgePath, binols.Chk32Request{Action: "ping"}, 4*time.Second)
	if err != nil {
		dlg.statusText = err.Error()
		dlg.lines = append(dlg.lines, "[Bridge] "+err.Error())
	} else {
		dlg.statusText = fmt.Sprintf("Bridge OK (%s): %s", resp.BridgeArch, resp.Message)
		dlg.lines = append(dlg.lines, "[Bridge OK] "+dlg.statusText)
	}
	fnInvalidateRect.Call(uintptr(dlg.hwnd), 0, 0)
}

func (dlg *ecuSuiteDialogState) saveBYOConfig() {
	if err := binols.GuardarConfigBYODLL("", dlg.byoCfg); err != nil {
		dlg.statusText = err.Error()
	} else {
		dlg.statusText = tr("ecu_byo_saved", "BYO plugin folder saved locally.")
	}
	fnInvalidateRect.Call(uintptr(dlg.hwnd), 0, 0)
}

func fallbackDashGUI(s string) string {
	if strings.TrimSpace(s) == "" {
		return "(not configured)"
	}
	return s
}

func (dlg *ecuSuiteDialogState) visibleRows() int {
	vis := int((dlg.listRect.Bottom - (dlg.listRect.Top + 12)) / 22)
	if vis < 1 {
		vis = 1
	}
	return vis
}

func (dlg *ecuSuiteDialogState) relayout() {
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
	colW := (cw - 2*pad - 2*8) / 3
	fnMoveWindow.Call(uintptr(dlg.btnTab0), uintptr(pad), 14, uintptr(colW), 30, 1)
	fnMoveWindow.Call(uintptr(dlg.btnTab1), uintptr(pad+colW+8), 14, uintptr(colW), 30, 1)
	fnMoveWindow.Call(uintptr(dlg.btnTab2), uintptr(pad+2*(colW+8)), 14, uintptr(cw-pad-(pad+2*(colW+8))), 30, 1)

	fnMoveWindow.Call(uintptr(dlg.btnAct1), uintptr(pad), 52, uintptr(colW), 28, 1)
	fnMoveWindow.Call(uintptr(dlg.btnAct2), uintptr(pad+colW+8), 52, uintptr(colW), 28, 1)
	fnMoveWindow.Call(uintptr(dlg.btnAct3), uintptr(pad+2*(colW+8)), 52, uintptr(cw-pad-(pad+2*(colW+8))), 28, 1)

	footY := ch - 44
	fnMoveWindow.Call(uintptr(dlg.btnClose), uintptr(cw-pad-120), uintptr(footY), 120, 30, 1)

	listBot := footY - 12
	if listBot < 180 {
		listBot = 180
	}
	dlg.listRect = gRect{Left: pad, Top: 92, Right: cw - pad, Bottom: listBot}
	dlg.scroll = clampScrollPos(dlg.scroll, dlg.visibleRows(), len(dlg.lines))
	fnInvalidateRect.Call(uintptr(dlg.hwnd), 0, 0)
}

func ecuSuiteDlgWndProc(hwnd syscall.Handle, msg uint32, wParam, lParam uintptr) uintptr {
	dlg := activeECUSuiteDlg
	if dlg == nil || dlg.hwnd != hwnd {
		r, _, _ := fnDefWindowProcW.Call(uintptr(hwnd), uintptr(msg), wParam, lParam)
		return r
	}
	g := dlg.parent
	switch msg {
	case gWMGetMinMaxInfo:
		if lParam != 0 {
			mmi := (*aiMinMaxInfo)(ptrFromLParam(lParam))
			mmi.MinTrackSize.X = 960
			mmi.MinTrackSize.Y = 420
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
			isPrimary := (dis.ctlID == idEcuTabOBD && dlg.activeTab == 0) ||
				(dis.ctlID == idEcuTabBCM && dlg.activeTab == 1) ||
				(dis.ctlID == idEcuTabBYO && dlg.activeTab == 2) ||
				dis.ctlID == idEcuBtnAct2
			dibujarBotonDialogoOscuro(dis, isPrimary, false, g.fontUI)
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
		dlg.scroll = clampScrollPos(dlg.scroll, dlg.visibleRows(), len(dlg.lines))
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
		switch cid {
		case idEcuTabOBD:
			dlg.switchTab(0)
			return 0
		case idEcuTabBCM:
			dlg.switchTab(1)
			return 0
		case idEcuTabBYO:
			dlg.switchTab(2)
			return 0
		case idEcuBtnAct1:
			switch dlg.activeTab {
			case 0:
				dlg.runScanOBDAndTriCore()
				fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			case 1:
				dlg.runAnalyzeOpenBCM()
				fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			case 2:
				dlg.pickBYOFolderViaDLL()
			}
			return 0
		case idEcuBtnAct2:
			switch dlg.activeTab {
			case 0:
				dlg.applyOBDUnlockSafe()
			case 1:
				dlg.openBCMDumpFile()
			case 2:
				dlg.testChk32Bridge()
			}
			return 0
		case idEcuBtnAct3:
			switch dlg.activeTab {
			case 0:
				dlg.fixTriCoreAndExtChecksums()
			case 1:
				dlg.exportBCMReport()
			case 2:
				dlg.saveBYOConfig()
			}
			return 0
		case idEcuBtnClose:
			fnDestroyWindow.Call(uintptr(hwnd))
			return 0
		}
	case gWMClose:
		fnDestroyWindow.Call(uintptr(hwnd))
		return 0
	case gWMDestroy:
		activeECUSuiteDlg = nil
		return 0
	}
	r, _, _ := fnDefWindowProcW.Call(uintptr(hwnd), uintptr(msg), wParam, lParam)
	return r
}

func (dlg *ecuSuiteDialogState) pintar(hdc syscall.Handle, cw, ch int32) {
	th := currentTheme()
	fillSolidRect(hdc, 0, 0, cw, ch, th.Bg.r, th.Bg.g, th.Bg.b)

	lr := dlg.listRect
	listBg := darkenRGB(th.Bg, 0.16)
	fillSolidRect(hdc, lr.Left, lr.Top, lr.Right, lr.Bottom, listBg.r, listBg.g, listBg.b)
	frameSolidRect(hdc, lr.Left, lr.Top, lr.Right, lr.Bottom, th.Border.r, th.Border.g, th.Border.b)

	vis := dlg.visibleRows()
	total := len(dlg.lines)
	rightLim := lr.Right - 16
	for i := 0; i < vis && dlg.scroll+i < total; i++ {
		ln := dlg.lines[dlg.scroll+i]
		ry := lr.Top + 6 + int32(i)*22
		col := th.Text
		if strings.HasPrefix(ln, "===") {
			col = th.Accent
		} else if strings.Contains(ln, "[!]") || strings.Contains(ln, "[DIFF]") {
			col = rgbColor{240, 140, 100}
		} else if strings.Contains(ln, "[OK]") || strings.Contains(ln, "[Unlocked]") {
			col = rgbColor{110, 220, 150}
		}
		drawTextAt(hdc, dlg.parent.fontMono, ln, lr.Left+10, ry, rightLim-4, ry+22,
			col.r, col.g, col.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000|0x00000800)
	}
	if total > vis {
		dlg.vScroll.Draw(hdc, lr.Right-15, lr.Top+2, lr.Right-1, lr.Bottom-1, dlg.scroll, vis, total)
	} else {
		dlg.vScroll.visible = false
	}

	drawTextAt(hdc, dlg.parent.fontUI, dlg.statusText, 16, ch-42, cw-148, ch-12,
		th.Muted.r, th.Muted.g, th.Muted.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000|0x00000800)
}
