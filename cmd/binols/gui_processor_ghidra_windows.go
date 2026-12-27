//go:build windows

// Processor / Display Offset (A9) dialog, Prev/Next Diff navigator, independent 2D Y-Zoom,
// and optional Binols <-> Ghidra bridge actions for Binols 7.2.2 native Win32 GUI.
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package main

import (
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
	idMenuProcessor  = 1280
	idMenuPrevDiff   = 1281
	idMenuNextDiff   = 1282
	idMenuZoomYMas   = 1283
	idMenuZoomYMenos = 1284
	idMenuExpGhidra  = 1285
	idMenuImpGhidra  = 1286
)

// dispAddr returns the real MCU flash address by adding displayOffset when the address is file-relative.
func (g *guiAppState) dispAddr(addr uint64) uint64 {
	if g == nil || g.displayOffset == 0 {
		return addr
	}
	if addr < g.displayOffset {
		return addr + g.displayOffset
	}
	return addr
}

// formatDispAddr formats an address using 8 hex digits when Display Offset >= 0x1000000, or 6 digits otherwise.
func (g *guiAppState) formatDispAddr(addr uint64) string {
	da := g.dispAddr(addr)
	if da >= 0x01000000 {
		return fmt.Sprintf("0x%08X", da)
	}
	return fmt.Sprintf("0x%06X", da)
}

// bin2DZoomYPct returns the active vertical zoom percentage for 2D Bin HD (100..1000).
func (g *guiAppState) bin2DZoomYPct() int {
	if g == nil || g.bin2DZoomY < 100 {
		return 100
	}
	if g.bin2DZoomY > 1000 {
		return 1000
	}
	return g.bin2DZoomY
}

// ajustarBin2DZoomY increments or decrements the independent 2D vertical zoom (WinOLS 5 style Y:100%..1000%).
func (g *guiAppState) ajustarBin2DZoomY(delta int) {
	cur := g.bin2DZoomYPct() + delta
	if cur < 100 {
		cur = 100
	}
	if cur > 1000 {
		cur = 1000
	}
	g.bin2DZoomY = cur
	g.actualizarTituloYEstado(fmt.Sprintf(tr("st_zoom_y", "2D Zoom Y: %d%%"), cur))
	if g.canvas != 0 {
		fnInvalidateRect.Call(uintptr(g.canvas), 0, 0)
	}
}

// saltarDiferenciaBinGUI jumps to the next (dir > 0) or previous (dir < 0) modified byte region
// between g.imgOrig and g.img in 2D Bin HD or Hexdump (WinOLS 5 Prev/Next Diff style).
func (g *guiAppState) saltarDiferenciaBinGUI(dir int) {
	if g.img == nil || len(g.imgOrig) == 0 {
		g.actualizarTituloYEstado(tr("st_no_diff", "No binary differences found"))
		return
	}
	raw := g.img.ABin()
	n := len(raw)
	if n == 0 {
		return
	}
	isDiffAt := func(idx int) bool {
		if idx < 0 || idx >= n {
			return false
		}
		ob, okO := g.origByteAt(idx)
		return okO && raw[idx] != ob
	}
	baseImg := uint64(0)
	if len(g.img.Segmentos) > 0 {
		baseImg = g.img.Segmentos[0].Inicio
	}

	curOff := int(g.bin2DOff)
	if g.tabActiva == 3 {
		if g.hexSelValid && g.hexSelStart >= baseImg {
			curOff = int(g.hexSelStart - baseImg)
		} else {
			curOff = int(g.hexScrollOff)
		}
	} else if g.bin2DInspectValid && g.bin2DInspectAddr >= baseImg {
		curOff = int(g.bin2DInspectAddr - baseImg)
	}
	if curOff < 0 {
		curOff = 0
	}
	if curOff >= n {
		curOff = n - 1
	}

	found := -1
	if dir >= 0 {
		// Skip current contiguous modified block first
		i := curOff
		for i < n && isDiffAt(i) {
			i++
		}
		for ; i < n; i++ {
			if isDiffAt(i) {
				found = i
				break
			}
		}
		if found < 0 {
			// Wrap around from start
			for i = 0; i <= curOff && i < n; i++ {
				if isDiffAt(i) {
					found = i
					break
				}
			}
		}
	} else {
		// Skip current contiguous modified block backwards first
		i := curOff
		for i >= 0 && isDiffAt(i) {
			i--
		}
		for ; i >= 0; i-- {
			if isDiffAt(i) {
				// Rewind to start of this diff block
				for i > 0 && isDiffAt(i-1) {
					i--
				}
				found = i
				break
			}
		}
		if found < 0 {
			// Wrap around from end
			for i = n - 1; i >= curOff && i >= 0; i-- {
				if isDiffAt(i) {
					for i > 0 && isDiffAt(i-1) {
						i--
					}
					found = i
					break
				}
			}
		}
	}

	if found < 0 {
		g.actualizarTituloYEstado(tr("st_no_diff", "No binary differences found"))
		return
	}

	targetAddr := baseImg + uint64(found)
	if g.tabActiva == 3 {
		rowAlign := (uint64(found) / 16) * 16
		g.hexScrollOff = rowAlign
		g.hexSelValid = true
		g.hexSelStart = targetAddr
		g.hexSelEnd = targetAddr
	} else {
		g.viewBin2D = true
		if g.tabActiva != 1 {
			g.seleccionarTab(1)
		}
		step := g.bin2DStep()
		winBytes := uint64(g.bin2DWindowSamples() * step)
		if uint64(found) > winBytes/4 {
			g.bin2DOff = ((uint64(found) - winBytes/4) / uint64(step)) * uint64(step)
		} else {
			g.bin2DOff = 0
		}
		g.bin2DInspectValid = true
		g.bin2DInspectAddr = targetAddr
	}
	origVal, _ := g.origByteAt(found)
	g.actualizarTituloYEstado(fmt.Sprintf(tr("st_diff_jump", "Diff @ %s (orig 0x%02X -> mod 0x%02X)"),
		g.formatDispAddr(targetAddr), origVal, raw[found]))
	if g.canvas != 0 {
		fnInvalidateRect.Call(uintptr(g.canvas), 0, 0)
	}
}

// exportarScriptGhidraGUI generates binols_ghidra_sync.py + binols_ghidra_meta.json next to the binary.
func (g *guiAppState) exportarScriptGhidraGUI() {
	if g.img == nil {
		g.actualizarTituloYEstado(tr("st_no_bin", "No binary loaded"))
		return
	}
	outDir := filepath.Dir(g.binPath)
	if outDir == "" || outDir == "." {
		outDir, _ = os.Getwd()
	}
	scriptPath, metaPath, err := binols.ExportarScriptGhidra(g.binPath, g.ecu, g.pointerTable, g.displayOffset, outDir)
	if err != nil {
		mostrarDialogoOscuro(g.hwnd, tr("ghidra_title", "Ghidra Bridge"), tr("ghidra_title", "Ghidra Bridge"), fmt.Sprintf("Error: %v", err), true, false)
		return
	}
	headlessInfo := tr("ghidra_manual_hint", "Run this script from Ghidra Script Manager to apply A9, label maps, and export XREFs.")
	if hl, ok := binols.FindGhidraHeadless(); ok {
		headlessInfo = fmt.Sprintf("Ghidra Headless: %s", hl)
	}
	body := fmt.Sprintf("Script: %s\nMeta: %s\nBase: 0x%08X | A9: 0x%08X\n\n%s",
		scriptPath, metaPath, g.displayOffset, g.pointerTable.TableRealAddr, headlessInfo)
	g.actualizarTituloYEstado(fmt.Sprintf(tr("st_ghidra_exp", "Ghidra script exported: %s"), filepath.Base(scriptPath)))
	mostrarDialogoOscuro(g.hwnd, tr("ghidra_title", "Ghidra Bridge"), tr("btn_exp_ghidra", "Export Ghidra Script"), body, false, false)
}

// importarGhidraXRefsGUI loads binols_ghidra_xrefs.json and enriches Binols maps with Ghidra XREFs.
func (g *guiAppState) importarGhidraXRefsGUI() {
	if g.ecu == nil {
		g.actualizarTituloYEstado(tr("st_no_a2l", "No maps loaded"))
		return
	}
	ruta, ok := dialogAbrirArchivo(g.hwnd, tr("ghidra_imp_title", "Import Ghidra XREFs (.json)"), makeFilterUTF16("Ghidra XREFs JSON (*.json)", "*.json", "All (*.*)", "*.*"))
	if !ok || ruta == "" {
		return
	}
	b, err := os.ReadFile(ruta)
	if err != nil {
		mostrarDialogoOscuro(g.hwnd, tr("ghidra_title", "Ghidra Bridge"), tr("ghidra_title", "Ghidra Bridge"), fmt.Sprintf("Error: %v", err), true, false)
		return
	}
	matched, rep, err := binols.ImportarGhidraXRefsJSON(b, g.ecu, g.displayOffset)
	if err != nil {
		mostrarDialogoOscuro(g.hwnd, tr("ghidra_title", "Ghidra Bridge"), tr("ghidra_title", "Ghidra Bridge"), fmt.Sprintf("Error: %v", err), true, false)
		return
	}
	g.actualizarTituloYEstado(fmt.Sprintf(tr("st_ghidra_imp", "Ghidra XREFs imported: %d/%d maps enriched"), matched, len(rep.Entries)))
	g.refrescarLista()
	if g.canvas != 0 {
		fnInvalidateRect.Call(uintptr(g.canvas), 0, 0)
	}
}

// --- Modal dark dialog: Processor / Display Offset (WinOLS 5 style) ---

var (
	procDlgRunning bool
	procDlgEdtOff  syscall.Handle
	procDlgApplied bool
)

const (
	idProcEdtOff   = 4701
	idProcBtnZero  = 4702
	idProcBtnME7   = 4709
	idProcBtnTri   = 4703
	idProcBtnAuto  = 4704
	idProcBtnExpGh = 4705
	idProcBtnImpGh = 4706
	idProcBtnOK    = 4707
	idProcBtnCanc  = 4708
)

var (
	fnProcAdjustWindowRectEx = syscall.NewLazyDLL("user32.dll").NewProc("AdjustWindowRectEx")
	procDlgAction            uint32 // 0=none, idProcBtnExpGh, idProcBtnImpGh
)

func procAplicarEditOffset() bool {
	if guiApp == nil || procDlgEdtOff == 0 {
		return false
	}
	txt := strings.TrimSpace(getCtrlText(procDlgEdtOff))
	txt = strings.TrimPrefix(strings.TrimPrefix(txt, "0x"), "0X")
	if txt == "" {
		txt = "0"
	}
	v, err := strconv.ParseUint(txt, 16, 64)
	if err != nil {
		return false
	}
	guiApp.displayOffset = v
	procDlgApplied = true
	return true
}

func (g *guiAppState) abrirDialogoProcessorGUI() {
	if procDlgRunning {
		return
	}
	cls := utf16Ptr("BinolsProcessorDlgClass")
	wc := gWndClassExW{
		cbSize:        uint32(unsafe.Sizeof(gWndClassExW{})),
		lpfnWndProc:   syscall.NewCallback(procDlgWndProc),
		hInstance:     g.hInst,
		hbrBackground: g.brushBg,
		lpszClassName: cls,
	}
	fnRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	// Calcular tamaño total exacto a partir del área cliente deseada (sin recortar botones en ningún DPI/tema)
	const (
		clientW   = int32(560)
		clientH   = int32(316)
		dlgStyle  = uint32(0x00C80000 | gWSVisible) // WS_CAPTION | WS_SYSMENU | WS_VISIBLE
		dlgExStyl = uint32(0x00000100)              // WS_EX_WINDOWEDGE (muestra icono Binols en título)
	)
	adj := gRect{Left: 0, Top: 0, Right: clientW, Bottom: clientH}
	fnProcAdjustWindowRectEx.Call(uintptr(unsafe.Pointer(&adj)), uintptr(dlgStyle), 0, uintptr(dlgExStyl))
	dlgW := adj.Right - adj.Left
	dlgH := adj.Bottom - adj.Top

	var pr gRect
	fnGetWindowRect.Call(uintptr(g.hwnd), uintptr(unsafe.Pointer(&pr)))
	x := pr.Left + (pr.Right-pr.Left-dlgW)/2
	y := pr.Top + (pr.Bottom-pr.Top-dlgH)/2

	procDlgRunning = true
	procDlgApplied = false
	procDlgAction = 0
	hwnd, _, _ := fnCreateWindowExW.Call(
		uintptr(dlgExStyl),
		uintptr(unsafe.Pointer(cls)),
		uintptr(unsafe.Pointer(utf16Ptr(tr("proc_title", "Processor / Display Offset (A9)")))),
		uintptr(dlgStyle),
		uintptr(x), uintptr(y), uintptr(dlgW), uintptr(dlgH),
		uintptr(g.hwnd), 0, uintptr(g.hInst), 0,
	)
	if hwnd == 0 {
		procDlgRunning = false
		return
	}
	hDlg := syscall.Handle(hwnd)
	activarBarraTituloOscura(hDlg)
	hBigD, hSmD := crearIconosPikachu()
	aplicarIconoVentanaPikachu(hDlg, hBigD, hSmD)

	ecuSummary := g.perfilECU.Resumen()
	if ecuSummary == "" {
		ecuSummary = "Generic / Raw Binary"
	}
	a9Summary := tr("proc_a9_none", "No calibration pointer table detected")
	if g.pointerTable.Found {
		a9Summary = fmt.Sprintf(tr("proc_a9_found", "%s | Base 0x%08X | A9 0x%08X | %d pointers"),
			g.pointerTable.Arch, g.pointerTable.BaseAddr, g.pointerTable.TableRealAddr, g.pointerTable.EntryCount)
	}

	procCreateCtrl := func(clsName, text string, style uint32, cx, cy, cw, ch int32, id uintptr) syscall.Handle {
		h, _, _ := fnCreateWindowExW.Call(
			0,
			uintptr(unsafe.Pointer(utf16Ptr(clsName))),
			uintptr(unsafe.Pointer(utf16Ptr(text))),
			uintptr(style),
			uintptr(cx), uintptr(cy), uintptr(cw), uintptr(ch),
			uintptr(hDlg), id, uintptr(g.hInst), 0,
		)
		return syscall.Handle(h)
	}
	mkLbl := func(txt string, lx, ly, lw, lh int32) {
		h := procCreateCtrl("STATIC", txt, gWSChild|gWSVisible, lx, ly, lw, lh, 0)
		fnSendMessageW.Call(uintptr(h), gWMSetFont, uintptr(g.fontUI), 1)
	}
	mkBtn := func(txt string, bx, by, bw, bh int32, id uintptr) {
		h := procCreateCtrl("BUTTON", txt, gWSChild|gWSVisible|gBSOwnerDraw, bx, by, bw, bh, id)
		fnSendMessageW.Call(uintptr(h), gWMSetFont, uintptr(g.fontUI), 1)
	}

	mkLbl(fmt.Sprintf("ECU: %s", ecuSummary), 20, 16, 520, 22)
	mkLbl(fmt.Sprintf("A9:  %s", a9Summary), 20, 42, 520, 34)
	mkLbl(tr("proc_offset_lbl", "Display Offset (Hex Flash Base):"), 20, 88, 248, 24)

	offStr := fmt.Sprintf("0x%08X", g.displayOffset)
	procDlgEdtOff = procCreateCtrl("EDIT", offStr, gWSChild|gWSVisible|gWSTabStop|gWSBorder|0x0080, 274, 86, 156, 26, idProcEdtOff)
	fnSendMessageW.Call(uintptr(procDlgEdtOff), gWMSetFont, uintptr(g.fontMono), 1)

	mkBtn("0x0", 20, 124, 72, 30, idProcBtnZero)
	mkBtn("0x800000 (ME7)", 100, 124, 142, 30, idProcBtnME7)
	mkBtn("0x80000000 (TriCore)", 250, 124, 186, 30, idProcBtnTri)
	mkBtn("Auto (A9)", 444, 124, 96, 30, idProcBtnAuto)

	mkLbl(tr("ghidra_title", "Ghidra Bridge"), 20, 172, 520, 22)
	mkBtn(tr("btn_exp_ghidra", "Export Ghidra Script"), 20, 198, 254, 32, idProcBtnExpGh)
	mkBtn(tr("btn_imp_ghidra", "Import Ghidra XREFs (.json)"), 286, 198, 254, 32, idProcBtnImpGh)

	mkBtn(tr("apply", "Apply"), 326, 264, 102, 32, idProcBtnOK)
	mkBtn(tr("cancel", "Cancel"), 438, 264, 102, 32, idProcBtnCanc)

	fnEnableWindow.Call(uintptr(g.hwnd), 0)
	var msg gMsg
	for procDlgRunning {
		ret, _, _ := fnGetMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(ret) <= 0 {
			break
		}
		if msg.message == gWMKeyDown {
			if msg.wParam == 0x1B { // Escape cierra desde cualquier control hijo
				procDlgRunning = false
				fnDestroyWindow.Call(uintptr(hDlg))
				continue
			}
			if msg.wParam == 0x0D { // Enter aplica y cierra desde cualquier control hijo
				if procAplicarEditOffset() {
					procDlgRunning = false
					fnDestroyWindow.Call(uintptr(hDlg))
				}
				continue
			}
		}
		fnTranslateMessage.Call(uintptr(unsafe.Pointer(&msg)))
		fnDispatchMessageW.Call(uintptr(unsafe.Pointer(&msg)))
	}
	fnEnableWindow.Call(uintptr(g.hwnd), 1)
	fnSetFocus.Call(uintptr(g.hwnd))

	if procDlgApplied {
		g.actualizarTituloYEstado(fmt.Sprintf(tr("st_disp_off", "Display Offset: 0x%08X"), g.displayOffset))
		g.refrescarLista()
		if g.canvas != 0 {
			fnInvalidateRect.Call(uintptr(g.canvas), 0, 0)
		}
	}
	// Ejecutar acción Ghidra diferida una vez cerrada la ventana modal y reactivado el padre
	switch procDlgAction {
	case idProcBtnExpGh:
		g.exportarScriptGhidraGUI()
	case idProcBtnImpGh:
		g.importarGhidraXRefsGUI()
	}
}

func procDlgWndProc(hwnd syscall.Handle, msg uint32, wParam, lParam uintptr) uintptr {
	switch msg {
	case gWMClose:
		procDlgRunning = false
		fnDestroyWindow.Call(uintptr(hwnd))
		return 0
	case gWMKeyDown:
		if wParam == 0x1B { // Escape
			procDlgRunning = false
			fnDestroyWindow.Call(uintptr(hwnd))
			return 0
		}
	case gWMCtlColorStatic:
		th := currentTheme()
		fnSetTextColor.Call(wParam, uintptr(th.Text.r)|uintptr(th.Text.g)<<8|uintptr(th.Text.b)<<16)
		fnSetBkColor.Call(wParam, uintptr(th.Bg.r)|uintptr(th.Bg.g)<<8|uintptr(th.Bg.b)<<16)
		return uintptr(guiApp.brushBg)
	case gWMCtlColorEdit:
		th := currentTheme()
		fnSetTextColor.Call(wParam, uintptr(th.Text.r)|uintptr(th.Text.g)<<8|uintptr(th.Text.b)<<16)
		fnSetBkColor.Call(wParam, uintptr(th.Panel.r)|uintptr(th.Panel.g)<<8|uintptr(th.Panel.b)<<16)
		return uintptr(guiApp.brushEditor)
	case gWMDrawItem:
		dis := (*drawItemStruct)(*(*unsafe.Pointer)(unsafe.Pointer(&lParam)))
		if guiApp != nil {
			guiApp.pintarBotonOwnerDraw(dis)
			return 1
		}
	case gWMCommand:
		id := uint32(wParam & 0xFFFF)
		switch id {
		case idProcBtnZero:
			setCtrlText(procDlgEdtOff, "0x00000000")
		case idProcBtnME7:
			setCtrlText(procDlgEdtOff, "0x00800000")
		case idProcBtnTri:
			setCtrlText(procDlgEdtOff, "0x80000000")
		case idProcBtnAuto:
			if guiApp != nil && guiApp.img != nil {
				off, _ := binols.SugerirDisplayOffset(guiApp.img.ABin())
				setCtrlText(procDlgEdtOff, fmt.Sprintf("0x%08X", off))
			}
		case idProcBtnExpGh:
			procAplicarEditOffset()
			procDlgAction = idProcBtnExpGh
			procDlgRunning = false
			fnDestroyWindow.Call(uintptr(hwnd))
		case idProcBtnImpGh:
			procAplicarEditOffset()
			procDlgAction = idProcBtnImpGh
			procDlgRunning = false
			fnDestroyWindow.Call(uintptr(hwnd))
		case idProcBtnOK:
			if procAplicarEditOffset() {
				procDlgRunning = false
				fnDestroyWindow.Call(uintptr(hwnd))
			}
		case idProcBtnCanc:
			procDlgRunning = false
			fnDestroyWindow.Call(uintptr(hwnd))
		}
		return 0
	}
	ret, _, _ := fnDefWindowProcW.Call(uintptr(hwnd), uintptr(msg), wParam, lParam)
	return ret
}

// --- Sync / Compare Diff Offset (WinOLS 5 Connect Windows / Reference Offset parity) ---

// parsearDiffOffsetTexto interpreta un desplazamiento con signo en decimal o hexadecimal
// (p.ej. "0", "+0x4000", "-0x200", "0x8000", "-512", "16384").
func parsearDiffOffsetTexto(txt string) (int64, bool) {
	s := strings.TrimSpace(txt)
	if s == "" {
		return 0, true
	}
	v, err := strconv.ParseInt(s, 0, 64)
	if err == nil {
		return v, true
	}
	return 0, false
}

// autoDetectarDiffOffset encuentra automáticamente el desplazamiento óptimo (en bytes)
// entre el binario activo (cur) y la imagen de referencia (orig) buscando anclas no triviales
// de 32 bytes y votando por el delta más frecuente (soporta lecturas OBD parciales vs Boot completas
// y volcados desplazados por cabecera/bootloader).
func autoDetectarDiffOffset(cur, orig []byte) int64 {
	if len(cur) < 64 || len(orig) < 64 {
		return 0
	}
	const anchorLen = 32
	esAnclaInformativa := func(b []byte) bool {
		var seen [256]bool
		uniq := 0
		for _, x := range b {
			if !seen[x] {
				seen[x] = true
				uniq++
			}
		}
		return uniq >= 6
	}

	votes := make(map[int64]int)
	// Candidato natural: diferencia de tamaño exacta (p.ej. lectura Boot con bootloader inicial + lectura OBD al final)
	sizeDiff := int64(len(orig) - len(cur))
	for _, cand := range []int64{0, sizeDiff, -sizeDiff, 0x200, -0x200, 0x4000, -0x4000, 0x8000, -0x8000, 0x10000, -0x10000, 0x20000, -0x20000} {
		// Evaluar coincidencia rápida sobre 32 muestras distribuidas
		matches := 0
		tested := 0
		step := len(cur) / 36
		if step < anchorLen {
			step = anchorLen
		}
		for pos := step; pos+anchorLen <= len(cur) && tested < 32; pos += step {
			refPos := int64(pos) + cand
			if refPos < 0 || refPos+anchorLen > int64(len(orig)) {
				continue
			}
			a := cur[pos : pos+anchorLen]
			if !esAnclaInformativa(a) {
				continue
			}
			tested++
			match := true
			for k := 0; k < anchorLen; k++ {
				if a[k] != orig[int(refPos)+k] {
					match = false
					break
				}
			}
			if match {
				matches++
			}
		}
		if tested >= 4 && matches*2 >= tested {
			votes[cand] += matches * 4
		}
	}

	// Búsqueda por ventana deslizante (±64 KiB) con hasta 16 anclas informativas
	const searchRadius = 65536
	step := len(cur) / 20
	if step < 64 {
		step = 64
	}
	anchorsChecked := 0
	for pos := step; pos+anchorLen <= len(cur) && anchorsChecked < 16; pos += step {
		a := cur[pos : pos+anchorLen]
		if !esAnclaInformativa(a) {
			continue
		}
		anchorsChecked++
		lo := pos - searchRadius
		if lo < 0 {
			lo = 0
		}
		hi := pos + searchRadius
		if hi+anchorLen > len(orig) {
			hi = len(orig) - anchorLen
		}
		b0, b1, b2, b3 := a[0], a[1], a[2], a[3]
		for q := lo; q <= hi; q++ {
			if orig[q] == b0 && orig[q+1] == b1 && orig[q+2] == b2 && orig[q+3] == b3 {
				ok := true
				for k := 4; k < anchorLen; k++ {
					if orig[q+k] != a[k] {
						ok = false
						break
					}
				}
				if ok {
					votes[int64(q-pos)] += 3
					break
				}
			}
		}
	}

	bestOff := int64(0)
	bestScore := votes[0]
	for off, sc := range votes {
		if sc > bestScore || (sc == bestScore && sc > 0 && absInt64(off) < absInt64(bestOff)) {
			bestScore = sc
			bestOff = off
		}
	}
	return bestOff
}

func absInt64(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}

var (
	diffOffDlgRunning bool
	diffOffDlgEdt     syscall.Handle
	diffOffDlgApplied bool
)

const (
	idDiffOffEdt     = 4721
	idDiffOffBtnZero = 4722
	idDiffOffBtnAuto = 4723
	idDiffOffBtnOK   = 4724
	idDiffOffBtnCanc = 4725
)

func diffOffAplicarEdit() bool {
	if guiApp == nil || diffOffDlgEdt == 0 {
		return false
	}
	v, ok := parsearDiffOffsetTexto(getCtrlText(diffOffDlgEdt))
	if !ok {
		return false
	}
	guiApp.diffOffset = v
	diffOffDlgApplied = true
	return true
}

func formatSignedHexOffset(v int64) string {
	if v == 0 {
		return "0x0"
	}
	if v < 0 {
		return fmt.Sprintf("-0x%X", -v)
	}
	return fmt.Sprintf("+0x%X", v)
}

func (g *guiAppState) abrirDialogoDiffOffsetGUI() {
	if diffOffDlgRunning {
		return
	}
	if g.img == nil {
		g.actualizarTituloYEstado(tr("st_open_bin_first", "Open a main binary (Ctrl+B) first."))
		return
	}
	cls := utf16Ptr("BinolsDiffOffsetDlgClass")
	wc := gWndClassExW{
		cbSize:        uint32(unsafe.Sizeof(gWndClassExW{})),
		lpfnWndProc:   syscall.NewCallback(diffOffDlgWndProc),
		hInstance:     g.hInst,
		hbrBackground: g.brushBg,
		lpszClassName: cls,
	}
	fnRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	const (
		clientW   = int32(480)
		clientH   = int32(190)
		dlgStyle  = uint32(0x00C80000 | gWSVisible)
		dlgExStyl = uint32(0x00000100)
	)
	adj := gRect{Left: 0, Top: 0, Right: clientW, Bottom: clientH}
	fnProcAdjustWindowRectEx.Call(uintptr(unsafe.Pointer(&adj)), uintptr(dlgStyle), 0, uintptr(dlgExStyl))
	dlgW := adj.Right - adj.Left
	dlgH := adj.Bottom - adj.Top

	var pr gRect
	fnGetWindowRect.Call(uintptr(g.hwnd), uintptr(unsafe.Pointer(&pr)))
	x := pr.Left + (pr.Right-pr.Left-dlgW)/2
	y := pr.Top + (pr.Bottom-pr.Top-dlgH)/2

	diffOffDlgRunning = true
	diffOffDlgApplied = false
	hwnd, _, _ := fnCreateWindowExW.Call(
		uintptr(dlgExStyl),
		uintptr(unsafe.Pointer(cls)),
		uintptr(unsafe.Pointer(utf16Ptr(tr("diff_off_title", "Sync / Compare Diff Offset")))),
		uintptr(dlgStyle),
		uintptr(x), uintptr(y), uintptr(dlgW), uintptr(dlgH),
		uintptr(g.hwnd), 0, uintptr(g.hInst), 0,
	)
	if hwnd == 0 {
		diffOffDlgRunning = false
		return
	}
	hDlg := syscall.Handle(hwnd)
	activarBarraTituloOscura(hDlg)
	hBigD, hSmD := crearIconosPikachu()
	aplicarIconoVentanaPikachu(hDlg, hBigD, hSmD)

	mkCtrl := func(clsName, text string, style uint32, cx, cy, cw, ch int32, id uintptr, font syscall.Handle) syscall.Handle {
		h, _, _ := fnCreateWindowExW.Call(
			0,
			uintptr(unsafe.Pointer(utf16Ptr(clsName))),
			uintptr(unsafe.Pointer(utf16Ptr(text))),
			uintptr(style),
			uintptr(cx), uintptr(cy), uintptr(cw), uintptr(ch),
			uintptr(hDlg), id, uintptr(g.hInst), 0,
		)
		if h != 0 && font != 0 {
			fnSendMessageW.Call(h, gWMSetFont, uintptr(font), 1)
		}
		return syscall.Handle(h)
	}

	infoStr := fmt.Sprintf("Main: %d B   |   Orig/Ref: %d B", g.img.TotalBytes(), len(g.imgOrig))
	mkCtrl("STATIC", infoStr, gWSChild|gWSVisible, 20, 16, 440, 22, 0, g.fontUI)
	mkCtrl("STATIC", tr("diff_off_lbl", "Reference Offset (bytes, hex or +/-dec):"), gWSChild|gWSVisible, 20, 50, 286, 24, 0, g.fontUI)

	diffOffDlgEdt = mkCtrl("EDIT", formatSignedHexOffset(g.diffOffset), gWSChild|gWSVisible|gWSTabStop|gWSBorder|0x0080, 312, 48, 148, 26, idDiffOffEdt, g.fontMono)

	mkCtrl("BUTTON", "0x0", gWSChild|gWSVisible|gBSOwnerDraw, 20, 90, 86, 30, idDiffOffBtnZero, g.fontUI)
	mkCtrl("BUTTON", tr("diff_off_auto", "Auto-Align"), gWSChild|gWSVisible|gBSOwnerDraw, 116, 90, 140, 30, idDiffOffBtnAuto, g.fontUI)

	mkCtrl("BUTTON", tr("apply", "Apply"), gWSChild|gWSVisible|gBSOwnerDraw, 248, 142, 102, 32, idDiffOffBtnOK, g.fontUI)
	mkCtrl("BUTTON", tr("cancel", "Cancel"), gWSChild|gWSVisible|gBSOwnerDraw, 358, 142, 102, 32, idDiffOffBtnCanc, g.fontUI)

	fnEnableWindow.Call(uintptr(g.hwnd), 0)
	var msg gMsg
	for diffOffDlgRunning {
		ret, _, _ := fnGetMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(ret) <= 0 {
			break
		}
		if msg.message == gWMKeyDown {
			if msg.wParam == 0x1B {
				diffOffDlgRunning = false
				fnDestroyWindow.Call(uintptr(hDlg))
				continue
			}
			if msg.wParam == 0x0D {
				if diffOffAplicarEdit() {
					diffOffDlgRunning = false
					fnDestroyWindow.Call(uintptr(hDlg))
				}
				continue
			}
		}
		fnTranslateMessage.Call(uintptr(unsafe.Pointer(&msg)))
		fnDispatchMessageW.Call(uintptr(unsafe.Pointer(&msg)))
	}
	fnEnableWindow.Call(uintptr(g.hwnd), 1)
	fnSetFocus.Call(uintptr(g.hwnd))

	if diffOffDlgApplied {
		g.actualizarTituloYEstado(fmt.Sprintf(tr("st_diff_off_set", "Compare Diff Offset: %+d bytes (0x%X)"), g.diffOffset, uint64(absInt64(g.diffOffset))))
		if g.canvas != 0 {
			fnInvalidateRect.Call(uintptr(g.canvas), 0, 0)
		}
	}
}

func diffOffDlgWndProc(hwnd syscall.Handle, msg uint32, wParam, lParam uintptr) uintptr {
	switch msg {
	case gWMClose:
		diffOffDlgRunning = false
		fnDestroyWindow.Call(uintptr(hwnd))
		return 0
	case gWMCtlColorStatic:
		th := currentTheme()
		fnSetTextColor.Call(wParam, uintptr(th.Text.r)|uintptr(th.Text.g)<<8|uintptr(th.Text.b)<<16)
		fnSetBkColor.Call(wParam, uintptr(th.Bg.r)|uintptr(th.Bg.g)<<8|uintptr(th.Bg.b)<<16)
		return uintptr(guiApp.brushBg)
	case gWMCtlColorEdit:
		th := currentTheme()
		fnSetTextColor.Call(wParam, uintptr(th.Text.r)|uintptr(th.Text.g)<<8|uintptr(th.Text.b)<<16)
		fnSetBkColor.Call(wParam, uintptr(th.Panel.r)|uintptr(th.Panel.g)<<8|uintptr(th.Panel.b)<<16)
		return uintptr(guiApp.brushEditor)
	case gWMDrawItem:
		dis := (*drawItemStruct)(*(*unsafe.Pointer)(unsafe.Pointer(&lParam)))
		if guiApp != nil {
			guiApp.pintarBotonOwnerDraw(dis)
			return 1
		}
	case gWMCommand:
		id := uint32(wParam & 0xFFFF)
		switch id {
		case idDiffOffBtnZero:
			setCtrlText(diffOffDlgEdt, "0x0")
		case idDiffOffBtnAuto:
			if guiApp != nil && guiApp.img != nil && len(guiApp.imgOrig) > 0 {
				off := autoDetectarDiffOffset(guiApp.img.ABin(), guiApp.imgOrig)
				setCtrlText(diffOffDlgEdt, formatSignedHexOffset(off))
			}
		case idDiffOffBtnOK:
			if diffOffAplicarEdit() {
				diffOffDlgRunning = false
				fnDestroyWindow.Call(uintptr(hwnd))
			}
		case idDiffOffBtnCanc:
			diffOffDlgRunning = false
			fnDestroyWindow.Call(uintptr(hwnd))
		}
		return 0
	}
	ret, _, _ := fnDefWindowProcW.Call(uintptr(hwnd), uintptr(msg), wParam, lParam)
	return ret
}
