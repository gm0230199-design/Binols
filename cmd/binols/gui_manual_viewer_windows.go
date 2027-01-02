//go:build windows

// Full interactive dark Win32 Manual Viewer (accessible via the '?' Help button),
// plus pro workflow actions:
//   - Import another binary (.bin/.ori/.mod/.bak/.hex/.s19) directly as a new version to compare
//   - Toggle optional Auto-Detect Potential Maps on binary open
//   - Export active ECU map pack directly to WinOLS .kp (v292 ZIP "intern" format)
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
	idMenuImportBinAsVersion = 1699
	idMenuToggleAutoDetect   = 1700
	idMenuFullManual         = 1701
	idMenuExportKP           = 1702

	idManEdtFind   = 9471
	idManBtnFind   = 9472
	idManEdtBody   = 9473
	idManBtnClose  = 9474
	idManBtnTopic0 = 9475 // HiDPI / Text Size
	idManBtnTopic1 = 9476 // Formats (.kp/.ols/.xdf/.a2l/.frf)
	idManBtnTopic2 = 9477 // Diff & Offsets
	idManBtnTopic3 = 9478 // Hexdump & Ctrl+F
	idManBtnTopic4 = 9479 // Auto-Updater & Neural Engine
	idManBtnLang   = 9480 // Toggle English / Español manual language
)

type manualViewerState struct {
	parent    *guiAppState
	hwnd      syscall.Handle
	edtFind   syscall.Handle
	btnFind   syscall.Handle
	btnLang   syscall.Handle
	btnTopics [5]syscall.Handle
	edtBody   syscall.Handle
	btnClose  syscall.Handle

	fontTitle syscall.Handle
	fontBody  syscall.Handle
	fontMono  syscall.Handle
	editBrush syscall.Handle

	manualLang string // "en" or "es"
	fullText   string
	lastMatch  int
}

var (
	manualDlgOnce   sync.Once
	activeManualDlg *manualViewerState
)

func registerManualViewerClass() {
	manualDlgOnce.Do(func() {
		clsName := utf16Ptr("BinolsManualViewerDlgClass")
		hInst, _, _ := fnGetModuleHandleW.Call(0)
		hCur, _, _ := fnLoadCursorW.Call(0, 32512)
		hIconBig, hIconSm := crearIconosPikachu()
		wc := gWndClassExW{
			cbSize:        uint32(unsafe.Sizeof(gWndClassExW{})),
			style:         0x0003,
			lpfnWndProc:   syscall.NewCallback(manualViewerWndProc),
			hInstance:     syscall.Handle(hInst),
			hIcon:         hIconBig,
			hCursor:       syscall.Handle(hCur),
			hbrBackground: 0,
			lpszClassName: clsName,
			hIconSm:       hIconSm,
		}
		fnRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
	})
}

func cargarTextoManualCompleto() string {
	return cargarTextoManualPorIdioma(activeLang)
}

// cargarTextoManualPorIdioma devuelve el manual en español cuando lang=="es" y en inglés
// (buscando MANUAL_EN.md o el manual completo embebido en inglés) para "en" y demás idiomas.
func cargarTextoManualPorIdioma(lang string) string {
	wantES := strings.EqualFold(strings.TrimSpace(lang), "es")
	fileNames := []string{"MANUAL_EN.md"}
	if wantES {
		fileNames = []string{"MANUAL_DE_USO.md"}
	}
	var candidates []string
	for _, fn := range fileNames {
		candidates = append(candidates, fn)
		if exe, err := os.Executable(); err == nil {
			dir := filepath.Dir(exe)
			candidates = append(candidates,
				filepath.Join(dir, fn),
				filepath.Join(dir, "..", fn),
			)
		}
	}
	for _, p := range candidates {
		if b, err := os.ReadFile(p); err == nil && len(b) > 200 {
			return binols.FormatReleaseNotesForUI(string(b))
		}
	}
	if wantES {
		return embeddedManualSummaryES()
	}
	return embeddedManualSummary()
}

func embeddedManualSummaryES() string {
	return binols.FormatReleaseNotesForUI(`# Binols ` + binols.AppVersion + ` — Manual de Usuario (ES)

## 1. Pantalla HiDPI y Tamaño de Texto (Portátiles 13.3" / Monitores 4K)
- Abre Configuración de Apariencia (icono engranaje arriba a la derecha) o menú Vista -> Tamaño de texto.
- Auto (DPI) detecta el escalado Per-Monitor V2 de Windows (100%..225%) y responde en vivo al mover entre monitores.
- Presets manuales: 90%, 100%, 115%, 125%, 150%, 175%, 200% — aplicados en vivo sin reiniciar.

## 2. Formatos Soportados (Importación y Exportación)
- WinOLS Map Packs (.kp): Parser binario completo (v1xx inline, v2xx/v3xx/v5xx/v8xx ZIP "intern"), direcciones ROM reales, DataOrg, Reciprocal (F/X+O), carpetas y ejes X/Y + exportación .kp.
- WinOLS Proyectos (.ols / .olsx): Original + Modificado, metadatos y mapas + exportación .ols v800.
- ASAM ASAP2 / DAMOS (.a2l): Parser 1.61/1.71 + exportación A2L + traductor DAMOS offline (Ctrl+Alt+T).
- TunerPro (.xdf): XML moderno v1.50-1.70 y texto legacy v1.11 + exportación XDF.
- VAG Flash (.frf / .sgo / .odx): Extractor ISO 22901 ODX-F + BYO-key DPAPI local.
- Binarios y Hex (.bin/.ori/.mod/.bak/.hex/.s19-.s37) + Proyectos/Parches (.bproj/.bpatch/.csv/.json/.xlsx/.olc/.pep).

## 3. Diff, Offsets, Versiones y Vista Original
- Comparar otro binario: Proyecto -> Comparar con otro binario (Diff), Cmp: -> Cargar binario, o arrastrar y soltar otro .bin sobre la ventana.
- Botón "Ver Orig" (o tecla O en 2D/3D): alterna instantáneamente entre el binario actual y el Original/Referencia sin perder tus cambios.
- Panel de Diferencias en vivo (U) y offsets duales (KP Import Pro / Sync Diff Offset).

## 4. Edición 2D/3D, Hexdump y Búsqueda Ctrl+F
- Selección múltiple + Enter: aplica el valor o fórmula (=, +, -, *, %) a todo el rango seleccionado.
- Atajo % (cambio porcentual personalizado): aplica cualquier porcentaje (+5%, -3.5%, etc.) a la selección.
- Ctrl+T (o T): intercambia ejes X<->Y (Axis Swap).
- 2D Bin / Onda 2D: vista gráfica continua de todo el binario (botón "2D Bin" o píldora "Onda 2D" en Hexdump).
- Selección 2D <-> 3D sincronizada + Shift+Arrastrar vertical en 3D edita toda la selección.
- Ctrl+F en Hexdump: busca secuencias decimales 8/16/32-bit (ej. "515 1284 3340"), bytes Hex ("FA 00 70") o texto ASCII.

## 5. Auto-Actualización Diaria, Motor Neuronal y Privacidad
- Comprueba cada 24 h actualizaciones de Binols (SHA-256) y del Motor Neuronal v3 (.bpack Ed25519).
- Privacidad BinECU Hub: NUNCA se envían binarios .bin ni archivos tuneados; solo metadatos anónimos/ubicaciones si Auto-Share está activo (desactivable en 1 clic en Motor Neuronal).
- Nota Windows SmartScreen: si Windows 11 avisa sobre el instalador no firmado, puedes usar el paquete portable .zip y verificar su SHA-256 en SHA256SUMS.txt.`)
}

func embeddedManualSummary() string {
	return binols.FormatReleaseNotesForUI(`# Binols ` + binols.AppVersion + ` — Complete User Manual (English)

## 1. Display, HiDPI & Text Size (13.3" Laptops / 4K Monitors)
- Open Appearance Settings (gear icon top-right) or View menu -> Text Size.
- Auto (DPI) automatically detects Windows Per-Monitor V2 DPI scaling (100%..225%) and responds live when moving between monitors.
- Manual presets: 90%, 100%, 115%, 125%, 150%, 175%, 200% — applied immediately without restart and persisted in ui_config.json.

## 2. Supported Formats (Import & Export)
- WinOLS Map Packs (.kp): Full binary Kennfeld parser supporting v1xx (inline), v2xx/v3xx (WinOLS 2.24), v5xx (WinOLS 4), and v8xx (WinOLS 5) embedded ZIP "intern" databases, real ROM addresses, WinOLS DataOrg endianness (LoHi/HiLo/Float32/Signed), Reciprocal (F/X+O), folder hierarchy, and X/Y EPROM axes. Round-trip Export to .kp included.
- WinOLS Projects (.ols / .olsx): Extracts Original + Modified ROM versions, vehicle metadata, and Kennfeld maps; exports clean-room .ols v800 projects.
- ASAM ASAP2 / DAMOS (.a2l): Full ASAP2 1.61/1.71 parser (including single-line /begin.../end blocks, "" escaped quotes, FIX_AXIS_PAR_LIST, RAT_FUNC reciprocal, ROW_DIR/COLUMN_DIR) + A2L export + 1-click offline Bosch DAMOS translator (Ctrl+Alt+T).
- TunerPro (.xdf): Supports BOTH modern XML <XDFFORMAT> v1.50-1.70 (with <DEFAULTS>, <BASEOFFSET>, non-UTF8 Latin-1 sanitization) AND legacy text XDF v1.11 (%%HEADER%%/%%TABLE%%/%%CONSTANT%%), plus XDF export.
- VAG Flash Containers (.frf / .sgo / .odx): Clean-room ISO 22901 ODX-F XML, ZIP, XOR, AES-128-CBC, and LZSS extractor with local Windows DPAPI BYO-key storage (zero bundled proprietary keys).
- Binaries & Hex (.bin / .ori / .mod / .bak / .hex Intel HEX / .s19-.s37 Motorola S-Record): Atomic saving with automatic .bak backups, full round-trip export, and checksum verification (90 ECU profiles + ME7.1/7.5 + TriCore RSA).
- Projects, Patches & Lists (.bproj v2 / .bpatch / .rxpatch / .csv / .json / .xlsx / .olc / .pep).

## 3. Diff, Offsets, Versions & Original View
- Compare another binary: use Project -> Compare with another binary (Diff), Cmp: dropdown -> Load compare binary, Ver:/Cmp: -> Import file as version, OR drag & drop a second .bin onto the open project window.
- Original View toggle ("View Orig" button next to Cmp: or press O in 2D/3D): instantly toggles between Modified and Original/Reference values without overwriting your edits (unlike F11/Del which restores bytes).
- For shifted ROMs / different software revisions: use Sync / Compare Diff Offset (ECU menu) or KP Import Pro (Project -> Import Map Pack Pro) with dual Offset 1 + Offset 2 and Auto-Offset.
- Live Differences Panel (U): lists all modified addresses with filters, double-click jump, and +1/-1/Orig/+100/-100 edits.

## 4. Map Editing (2D/3D), Folders, Multi-Map & Shortcuts
- 1x1 Scalars open as true 1x1 tables; right-click any map in Map Selection to Edit Properties (F2), Rename, Open in Separate Window (Pin multiple maps visible simultaneously), Jump to Hexdump, or Delete.
- Folders & Descriptions: toggle WinOLS-style Folder tree and Description display (ID / Description / ID + Description / Translated) right in Map Selection.
- Multi-cell Enter & % Shortcut: select any range in 2D Table and press Enter to edit all selected cells at once (supports absolute, +val, -val, *factor, +5%, 0%..+10%). Press % for quick custom percentage change.
- Axis Swap: press Ctrl+T (or T) in 2D/3D to transpose X<->Y axes.
- Synchronized 2D <-> 3D Selection: selections made in 2D Table stay highlighted in 3D View; Shift+Drag vertically in 3D edits Z across the entire selection (Ctrl+Click extends selection in 3D).
- Multi-Window / Detach Views: detach a view and pin any map so multiple maps stay visible side-by-side; detached window layouts auto-save their perspective automatically.

## 5. Hexdump Pro Controls, 2D Whole-ROM Wave & Ctrl+F Search
- 2D Whole-ROM Waveform View: click "2D Bin" in the top toolbar or the "2D Wave" pill in the Hexdump header to browse the entire binary as a continuous 8/16/32-bit curve and press K on any selection to define a map.
- Highlighted Maps in Hexdump: defined maps (A2L/KP/XDF/My Maps) are color-highlighted directly inside the Hexdump (toggleable via the Maps pill).
- Leading Zeros (000 pill, ON by default): pads 8-bit (%03d), 16-bit (%05d -> 00515), and 32-bit (%010d) decimal columns.
- Row Density (Rows pill) & Columns (C-/C+ or M/W), plus Ctrl+Left/Right byte phase alignment.
- Search in Hexdump (Ctrl+F or Find pill): explicit mode selector for Decimal 8/16/32-bit (single value OR space-separated sequence like "515 1284 3340"), Hex Bytes ("FA 00 70 6E"), and ASCII text.
- Optional Auto Map Detection: disabled by default on .bin open; enable anytime in ECU -> Auto-detect potential maps on open [ON/OFF] or run on demand via ECU -> Detect potential maps.

## 6. Daily Auto-Updater, Neural Engine v3, Privacy & SmartScreen
- Every 24 hours (and manually via ? -> Check for Updates), Binols checks GitHub Releases alongside the Neural Engine v3 signed OTA pack (.bpack Ed25519). Updates are SHA-256 verified against SHA256SUMS.txt.
- BinECU Hub Privacy: raw ECU binaries (.bin) and tuned files are NEVER uploaded. Only anonymized map coordinates/templates can be shared when Auto-Share is enabled (toggleable in 1 click inside Neural Engine).
- Windows Defender / SmartScreen note: because Binols is open/free without a commercial EV Authenticode certificate, Windows 11 may warn on the Setup .exe. You can always use the portable binols-*-win64.zip package and verify hashes against SHA256SUMS.txt.`)
}

func (g *guiAppState) abrirVisorManualCompleto() {
	if activeManualDlg != nil && activeManualDlg.hwnd != 0 {
		fnShowWindow.Call(uintptr(activeManualDlg.hwnd), 9)
		fnSetFocus.Call(uintptr(activeManualDlg.hwnd))
		return
	}
	registerManualViewerClass()

	initLang := "en"
	if strings.EqualFold(activeLang, "es") {
		initLang = "es"
	}
	st := &manualViewerState{
		parent:     g,
		manualLang: initLang,
		fullText:   cargarTextoManualPorIdioma(initLang),
	}
	activeManualDlg = st

	hInst, _, _ := fnGetModuleHandleW.Call(0)
	parent := syscall.Handle(0)
	if g != nil {
		parent = g.hwnd
	}
	style := uintptr(gWSOverlappedWindow | gWSClipChildren)
	exStyle := uintptr(0x00000100)
	baseCW := uiPx32(920)
	baseCH := uiPx32(600)
	scrW, _, _ := fnGetSystemMetrics.Call(gSMCXScreen)
	scrH, _, _ := fnGetSystemMetrics.Call(gSMCYScreen)
	if int32(scrW) > 400 && baseCW > int32(scrW)-60 {
		baseCW = int32(scrW) - 60
	}
	if int32(scrH) > 400 && baseCH > int32(scrH)-90 {
		baseCH = int32(scrH) - 90
	}
	dlgW, dlgH := ajustarTamanoVentanaCliente(baseCW, baseCH, uint32(style), uint32(exStyle))
	px, py := centrarVentanaSobrePadre(parent, dlgW, dlgH)

	h, _, _ := fnCreateWindowExW.Call(
		exStyle,
		uintptr(unsafe.Pointer(utf16Ptr("BinolsManualViewerDlgClass"))),
		uintptr(unsafe.Pointer(utf16Ptr(tr("man_win_title", "Binols 7.3.2 — Manual completo de uso")))),
		style,
		uintptr(px), uintptr(py), uintptr(dlgW), uintptr(dlgH),
		uintptr(parent), 0, hInst, 0,
	)
	if h == 0 {
		activeManualDlg = nil
		return
	}
	st.hwnd = syscall.Handle(h)
	activarBarraTituloOscura(st.hwnd)
	hBigM, hSmM := crearIconosPikachu()
	aplicarIconoVentanaPikachu(st.hwnd, hBigM, hSmM)

	st.fontTitle = crearFuenteUI(16, 700)
	st.fontBody = crearFuenteUI(13, 400)
	st.fontMono = crearFuenteMono(13, 400)
	th := currentTheme()
	edBg := darkenRGB(th.Bg, 0.12)
	br, _, _ := fnCreateSolidBrush.Call(gRGB(edBg.r, edBg.g, edBg.b))
	st.editBrush = syscall.Handle(br)

	ef, _, _ := fnCreateWindowExW.Call(
		0, uintptr(unsafe.Pointer(utf16Ptr("EDIT"))), uintptr(unsafe.Pointer(utf16Ptr(""))),
		uintptr(gWSChild|gWSVisible|gWSTabStop|gWSBorder|gESAutoHScroll),
		0, 0, 220, 26, uintptr(st.hwnd), idManEdtFind, hInst, 0,
	)
	st.edtFind = syscall.Handle(ef)
	fnSendMessageW.Call(ef, gWMSetFont, uintptr(st.fontBody), 1)

	mkBtn := func(txt string, id uintptr) syscall.Handle {
		bh, _, _ := fnCreateWindowExW.Call(
			0, uintptr(unsafe.Pointer(utf16Ptr("BUTTON"))), uintptr(unsafe.Pointer(utf16Ptr(txt))),
			gWSChild|gWSVisible|gWSTabStop|gBSOwnerDraw,
			0, 0, 100, 28, uintptr(st.hwnd), id, hInst, 0,
		)
		if bh != 0 {
			fnSendMessageW.Call(bh, gWMSetFont, uintptr(st.fontBody), 1)
		}
		return syscall.Handle(bh)
	}
	st.btnFind = mkBtn(tr("man_btn_find", "Buscar"), idManBtnFind)
	langLbl := "EN / ES [EN]"
	if st.manualLang == "es" {
		langLbl = "EN / ES [ES]"
	}
	st.btnLang = mkBtn(langLbl, idManBtnLang)
	topicLbls := [5]string{
		tr("man_t_hidpi", "HiDPI / Texto"),
		tr("man_t_formats", "Formatos (.kp/.ols)"),
		tr("man_t_diff", "Diff & Offsets"),
		tr("man_t_hex", "Hexdump & Ctrl+F"),
		tr("man_t_upd", "Auto-Update & IA"),
	}
	for i, lbl := range topicLbls {
		st.btnTopics[i] = mkBtn(lbl, uintptr(idManBtnTopic0+i))
	}

	normBody := strings.ReplaceAll(strings.ReplaceAll(st.fullText, "\r\n", "\n"), "\n", "\r\n")
	eb, _, _ := fnCreateWindowExW.Call(
		0, uintptr(unsafe.Pointer(utf16Ptr("EDIT"))), uintptr(unsafe.Pointer(utf16Ptr(normBody))),
		uintptr(gWSChild|gWSVisible|gWSTabStop|gWSBorder|gWSVScroll|gESMultiline|gESAutoVScroll|gESReadOnly),
		0, 0, 600, 400, uintptr(st.hwnd), idManEdtBody, hInst, 0,
	)
	st.edtBody = syscall.Handle(eb)
	if st.edtBody != 0 {
		fnSendMessageW.Call(eb, gWMSetFont, uintptr(st.fontMono), 1)
		aplicarScrollbarOscuraWin32(st.edtBody)
	}
	st.btnClose = mkBtn(tr("btn_close", "Cerrar"), idManBtnClose)

	st.layoutControls()
	fnShowWindow.Call(uintptr(st.hwnd), gSWShow)
	fnUpdateWindow.Call(uintptr(st.hwnd))
	fnSetFocus.Call(uintptr(st.edtBody))
}

func (st *manualViewerState) layoutControls() {
	if st == nil || st.hwnd == 0 {
		return
	}
	var rc gRect
	fnGetClientRect.Call(uintptr(st.hwnd), uintptr(unsafe.Pointer(&rc)))
	cw, ch := rc.Right-rc.Left, rc.Bottom-rc.Top
	if cw < 360 || ch < 260 {
		return
	}
	pad := uiPx32(14)
	row1Y := uiPx32(12)
	ctrlH := uiPx32(28)
	findBtnW := uiPx32(90)
	langBtnW := uiPx32(110)
	findEdtW := cw - 2*pad - findBtnW - langBtnW - uiPx32(16)
	if findEdtW < 120 {
		findEdtW = 120
	}
	fnMoveWindow.Call(uintptr(st.edtFind), uintptr(pad), uintptr(row1Y), uintptr(findEdtW), uintptr(ctrlH), 1)
	fnMoveWindow.Call(uintptr(st.btnFind), uintptr(pad+findEdtW+uiPx32(8)), uintptr(row1Y), uintptr(findBtnW), uintptr(ctrlH), 1)
	fnMoveWindow.Call(uintptr(st.btnLang), uintptr(pad+findEdtW+findBtnW+uiPx32(16)), uintptr(row1Y), uintptr(langBtnW), uintptr(ctrlH), 1)

	row2Y := row1Y + ctrlH + uiPx32(8)
	gap := uiPx32(6)
	tw := (cw - 2*pad - 4*gap) / 5
	for i := 0; i < 5; i++ {
		fnMoveWindow.Call(uintptr(st.btnTopics[i]), uintptr(pad+int32(i)*(tw+gap)), uintptr(row2Y), uintptr(tw), uintptr(ctrlH), 1)
	}

	footH := uiPx32(48)
	bodyY := row2Y + ctrlH + uiPx32(10)
	bodyH := ch - bodyY - footH - uiPx32(6)
	if bodyH < 80 {
		bodyH = 80
	}
	fnMoveWindow.Call(uintptr(st.edtBody), uintptr(pad), uintptr(bodyY), uintptr(cw-2*pad), uintptr(bodyH), 1)
	closeW := uiPx32(110)
	fnMoveWindow.Call(uintptr(st.btnClose), uintptr(cw-pad-closeW), uintptr(ch-footH+(footH-ctrlH)/2), uintptr(closeW), uintptr(ctrlH), 1)
}

func (st *manualViewerState) buscarYSaltar(query string) {
	if st == nil || st.edtBody == 0 {
		return
	}
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return
	}
	body := getCtrlText(st.edtBody)
	low := strings.ToLower(body)
	start := st.lastMatch
	if start < 0 || start >= len(low) {
		start = 0
	}
	pos := strings.Index(low[start:], q)
	if pos >= 0 {
		pos += start
	} else {
		pos = strings.Index(low, q)
	}
	if pos < 0 {
		return
	}
	st.lastMatch = pos + len(q)
	// Convertir índice UTF-8 a UTF-16 aproximado (runes) para EM_SETSEL + EM_SCROLLCARET (0x00B7)
	uStart := len([]rune(body[:pos]))
	uEnd := uStart + len([]rune(body[pos:pos+len(q)]))
	fnSendMessageW.Call(uintptr(st.edtBody), gEMSetSel, uintptr(uStart), uintptr(uEnd))
	fnSendMessageW.Call(uintptr(st.edtBody), 0x00B7, 0, 0) // EM_SCROLLCARET
	fnSetFocus.Call(uintptr(st.edtBody))
}

func (st *manualViewerState) buscarAlguno(queries ...string) {
	if st == nil || st.edtBody == 0 {
		return
	}
	low := strings.ToLower(getCtrlText(st.edtBody))
	for _, q := range queries {
		if strings.Contains(low, strings.ToLower(q)) {
			st.lastMatch = 0
			st.buscarYSaltar(q)
			return
		}
	}
}

func manualViewerWndProc(hwnd syscall.Handle, msg uint32, wParam, lParam uintptr) uintptr {
	st := activeManualDlg
	switch msg {
	case gWMEraseBkgnd:
		return 1
	case gWMGetMinMaxInfo:
		if lParam != 0 {
			mmi := (*aiMinMaxInfo)(ptrFromLParam(lParam))
			mmi.MinTrackSize.X = 680
			mmi.MinTrackSize.Y = 380
		}
		return 0
	case gWMSize:
		if st != nil {
			st.layoutControls()
			fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
		}
		return 0
	case gWMCtlColorEdit, gWMCtlColorStatic:
		if st != nil && st.editBrush != 0 {
			th := currentTheme()
			edBg := darkenRGB(th.Bg, 0.12)
			fnSetTextColor.Call(wParam, gRGB(th.Text.r, th.Text.g, th.Text.b))
			fnSetBkColor.Call(wParam, gRGB(edBg.r, edBg.g, edBg.b))
			return uintptr(st.editBrush)
		}
	case gWMPaint:
		var ps gPaintStruct
		hdcRaw, _, _ := fnBeginPaint.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&ps)))
		if hdcRaw != 0 {
			var rc gRect
			fnGetClientRect.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&rc)))
			th := currentTheme()
			fillSolidRect(syscall.Handle(hdcRaw), 0, 0, rc.Right, rc.Bottom, th.Bg.r, th.Bg.g, th.Bg.b)
			fnEndPaint.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&ps)))
		}
		return 0
	case gWMDrawItem:
		if st == nil || lParam == 0 {
			return 0
		}
		dis := (*drawItemStruct)(ptrFromLParam(lParam))
		r := dis.rcItem
		th := currentTheme()
		topC, botC, bdC := th.Surface, th.Panel, th.Border
		if dis.ctlID == idManBtnFind {
			topC = blendRGB(th.Surface, th.Accent, 0.28)
			botC = blendRGB(th.Panel, th.Accent, 0.14)
			bdC = th.Accent
		}
		if (dis.itemState & gODSSelected) != 0 {
			topC = darkenRGB(topC, 0.18)
			botC = topC
		}
		drawGlassSurface(dis.hDC, r.Left, r.Top, r.Right, r.Bottom, 5, topC, botC, bdC, bdC, false)
		drawTextAt(dis.hDC, st.fontBody, getCtrlText(dis.hwndItem), r.Left+4, r.Top, r.Right-4, r.Bottom, th.Text.r, th.Text.g, th.Text.b, gDTCenter|gDTVCenter|gDTSingleLine|0x00000800|0x00008000)
		return 1
	case gWMCommand:
		if st == nil {
			return 0
		}
		switch uint32(wParam & 0xFFFF) {
		case idManBtnFind:
			st.buscarYSaltar(getCtrlText(st.edtFind))
			return 0
		case idManBtnLang:
			if st.manualLang == "es" {
				st.manualLang = "en"
				setCtrlText(st.btnLang, "EN / ES [EN]")
			} else {
				st.manualLang = "es"
				setCtrlText(st.btnLang, "EN / ES [ES]")
			}
			st.fullText = cargarTextoManualPorIdioma(st.manualLang)
			st.lastMatch = 0
			norm := strings.ReplaceAll(strings.ReplaceAll(st.fullText, "\r\n", "\n"), "\n", "\r\n")
			setCtrlText(st.edtBody, norm)
			fnInvalidateRect.Call(uintptr(st.btnLang), 0, 1)
			return 0
		case idManBtnTopic0:
			st.buscarAlguno("Pantalla HiDPI", "Display, HiDPI", "HiDPI")
			return 0
		case idManBtnTopic1:
			st.buscarAlguno("Matriz completa de compatibilidad", "Supported Formats", ".kp")
			return 0
		case idManBtnTopic2:
			st.buscarAlguno("Flujo de Diff y Offsets", "Diff, Offsets", "Diff")
			return 0
		case idManBtnTopic3:
			st.buscarAlguno("Ceros a la izquierda", "Hexdump Pro Controls", "Hexdump")
			return 0
		case idManBtnTopic4:
			st.buscarAlguno("Actualización diaria automática", "Daily Auto-Updater", "Motor Neuronal")
			return 0
		case idManBtnClose:
			fnDestroyWindow.Call(uintptr(hwnd))
			return 0
		}
	case gWMClose:
		fnDestroyWindow.Call(uintptr(hwnd))
		return 0
	case gWMDestroy:
		if st != nil {
			for _, f := range []syscall.Handle{st.fontTitle, st.fontBody, st.fontMono, st.editBrush} {
				if f != 0 {
					fnDeleteObject.Call(uintptr(f))
				}
			}
			if activeManualDlg == st {
				activeManualDlg = nil
			}
		}
		return 0
	}
	ret, _, _ := fnDefWindowProcW.Call(uintptr(hwnd), uintptr(msg), wParam, lParam)
	return ret
}

// importarArchivoComoVersionComparar permite cargar cualquier binario (.bin/.ori/.mod/.bak/.hex/.s19)
// como una nueva versión dentro del proyecto actual para comparar diferencias en vivo contra Original.
func (g *guiAppState) importarArchivoComoVersionComparar() {
	if g.img == nil {
		g.actualizarTituloYEstado(tr("st_open_bin_first", "Open a main binary (Ctrl+B) first."))
		return
	}
	ruta, ok := dialogAbrirArchivo(
		g.hwnd,
		tr("dlg_imp_ver_title", "Importar archivo como nueva versión para comparar"),
		makeFilterUTF16(
			"ECU Binaries (*.bin;*.mpc;*.fls;*.ori;*.mod;*.bak;*.epr;*.dec;*.read;*.hex;*.s19;*.s28;*.s37)", "*.bin;*.mpc;*.fls;*.ori;*.mod;*.bak;*.epr;*.dec;*.read;*.hex;*.s19;*.s28;*.s37",
			"All (*.*)", "*.*",
		),
	)
	if !ok || ruta == "" {
		return
	}
	g.importarRutaComoVersionComparar(ruta)
}

func (g *guiAppState) importarRutaComoVersionComparar(ruta string) bool {
	if g == nil || g.img == nil || ruta == "" {
		return false
	}
	imgNew, _, err := binols.LeerImagenConFormato(ruta)
	if err != nil {
		if g.hwnd != 0 {
			mostrarDialogoOscuro(g.hwnd, "Binols", tr("err_load_bin", "Error al cargar binario"), err.Error(), true, false)
		}
		return false
	}
	g.asegurarProyectoInicializado()
	newBytes := imgNew.ABin()
	origBytes := g.img.ABin()
	if len(g.imgOrig) == 0 {
		g.imgOrig = append([]byte(nil), origBytes...)
	}
	verName := filepath.Base(ruta)
	idx := g.proyecto.AgregarVersion(verName, "Imported file for comparison", newBytes)
	g.proyecto.ActiveVersion = idx
	base := g.hexOriginAddr()
	g.img = binols.DesdeBin(newBytes, base)
	if len(newBytes) != len(g.imgOrig) {
		g.diffOffset = autoDetectarDiffOffset(newBytes, g.imgOrig)
	} else {
		g.diffOffset = 0
	}
	g.cmpRefLabel = tr("ctx_cmp_orig", "Original")
	g.dirty = true
	g.sincronizarBarraContextoInline()
	g.recalcularListaDiferencias()
	if !g.diffPanelVisible && g.hwnd != 0 {
		g.togglePanelDiferencias()
	}
	g.refrescarLista()
	if g.canvas != 0 {
		fnInvalidateRect.Call(uintptr(g.canvas), 0, 0)
	}
	g.actualizarTituloYEstado(fmt.Sprintf(tr("st_ver_imported_cmp", "Versión importada '%s' — comparando contra Original (%d diffs)"), verName, len(g.diffEntries)))
	return true
}

// toggleAutoDetectMapasAlAbrir activa/desactiva el escaneo automático de mapas potenciales al abrir .bin.
func (g *guiAppState) toggleAutoDetectMapasAlAbrir() {
	activeUIConfig.AutoDetectMapsOnOpen = !activeUIConfig.AutoDetectMapsOnOpen
	saveUIConfig()
	if activeUIConfig.AutoDetectMapsOnOpen {
		g.actualizarTituloYEstado(tr("st_autodetect_on", "Auto-detección de mapas al abrir .bin: ACTIVADA"))
	} else {
		g.actualizarTituloYEstado(tr("st_autodetect_off", "Auto-detección de mapas al abrir .bin: DESACTIVADA (opcional)"))
	}
}

// exportarMapaPackKP exporta el ECU activo a un archivo WinOLS .kp binario v292.
func (g *guiAppState) exportarMapaPackKP() {
	if g.ecu == nil || len(g.ecu.Caracteristicas) == 0 {
		g.actualizarTituloYEstado(tr("st_no_maps_exp", "No hay mapas definidos para exportar."))
		return
	}
	defName := "mappack_binols.kp"
	if g.binPath != "" {
		defName = strings.TrimSuffix(filepath.Base(g.binPath), filepath.Ext(g.binPath)) + ".kp"
	}
	ruta, ok := dialogGuardarArchivo(g.hwnd, tr("m_export_kp", "Exportar Map Pack WinOLS (.kp)..."), defName, makeFilterUTF16("WinOLS Map Pack (*.kp)", "*.kp"))
	if !ok || ruta == "" {
		return
	}
	romSz := uint64(0x100000)
	if g.img != nil && g.img.TotalBytes() > 0 {
		romSz = uint64(g.img.TotalBytes())
	}
	raw, err := binols.ExportarEcuAKp(g.ecu, romSz)
	if err != nil {
		mostrarDialogoOscuro(g.hwnd, "Binols", tr("m_export_kp", "Exportar Map Pack WinOLS (.kp)..."), err.Error(), true, false)
		return
	}
	if err := os.WriteFile(ruta, raw, 0644); err != nil {
		mostrarDialogoOscuro(g.hwnd, "Binols", tr("m_export_kp", "Exportar Map Pack WinOLS (.kp)..."), err.Error(), true, false)
		return
	}
	g.actualizarTituloYEstado(fmt.Sprintf(tr("st_kp_exported", "Map Pack WinOLS (.kp) exportado: %s (%d mapas)"), filepath.Base(ruta), len(g.ecu.Caracteristicas)))
}
