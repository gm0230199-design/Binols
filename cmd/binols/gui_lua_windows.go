//go:build windows

// Pure-Go Lua 5.4 WinOLS-Compatible Scripting Sandbox UI (Fase 7 / N6) for Binols 7.2.2:
//   - Zero-Trust SHA-256 script fingerprint consent bar (Run Once / Trust Always)
//   - Goroutine execution with context.Context cancellation (never freezes UI)
//   - Automatic .bproj v2 snapshot before write + 1-click atomic Rollback
//   - Built-in scrollable catalog of all 108 registered WinOLS + Binols API functions
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package main

import (
	"context"
	"fmt"
	"os"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"binols"
)

var fnCallWindowProcLua = u32.NewProc("CallWindowProcW")

const (
	idMenuLuaSandbox = 1660

	idLuaBtnOpen    = 4390
	idLuaBtnSample  = 4391
	idLuaBtnRunOnce = 4392
	idLuaBtnTrust   = 4393
	idLuaBtnStop    = 4394
	idLuaBtnUndo    = 4395
	idLuaBtnClose   = 4396
	idLuaEdtCode    = 4397

	gWMAppLuaDone = 0x8000 + 77
)

const defaultDemoWinOLSLua = `-- Binols 7.2.2 Pure-Go Lua 5.4 WinOLS Sandbox (108+ API functions)
-- Zero-Trust: OS/FS blocked, HTTP deny-all, auto .bproj v2 snapshot before writes.

local sz = projectGetSize()
local maps = windowGetMapCount()
LogInfo("ROM Size: " .. sz .. " bytes | Maps: " .. maps)
LogInfo("Neural v3 Model ver=" .. neuralModelVersion() .. " | LoRA samples=" .. neuralLoRASamples())

if maps > 0 then
    local name = windowGetMapName(0)
    local addr = windowGetMapAddr(0)
    local rows = windowGetMapRows(0)
    local cols = windowGetMapCols(0)
    local trName = damosTranslate(name, "es")
    LogInfo(string.format("Map[0]: %s (%s) @ %s [%dx%d]", name, trName, FormatHex(addr), rows, cols))
    local predClass, predConf = neuralPredictMap(0)
    LogInfo(string.format("Neural v3 Predict: %s (%d%%)", predClass, predConf))
end

local cksCnt, fam = checksumDetect()
LogInfo("Structural Checksums: " .. cksCnt .. " (" .. fam .. ")")
return "OK"
`

type luaSandboxDialogState struct {
	parent *guiAppState
	hwnd   syscall.Handle

	btnOpen    syscall.Handle
	btnSample  syscall.Handle
	btnRunOnce syscall.Handle
	btnTrust   syscall.Handle
	btnStop    syscall.Handle
	btnUndo    syscall.Handle
	btnClose   syscall.Handle
	edtCode    syscall.Handle

	rectBanner  gRect
	rectConsole gRect
	rectAPI     gRect

	apiFuncs       []string
	apiScroll      int
	apiSelected    int
	lastAPIClickAt time.Time
	lastAPIClickID int
	apiVSB         darkVScrollBar
	conScroll      int
	conVSB         darkVScrollBar
	edtOldProc     uintptr
	trustStore     *binols.LuaTrustStore

	mu         sync.Mutex
	running    bool
	cancelFn   context.CancelFunc
	lastReport binols.LuaExecReport
	consoleTxt string
	curSHA     string
}

var activeLuaSandboxDlg *luaSandboxDialogState

func (g *guiAppState) abrirDialogoLuaSandbox() {
	if activeLuaSandboxDlg != nil && activeLuaSandboxDlg.hwnd != 0 {
		fnShowWindow.Call(uintptr(activeLuaSandboxDlg.hwnd), 9) // SW_RESTORE (also un-minimizes)
		fnSetFocus.Call(uintptr(activeLuaSandboxDlg.hwnd))
		fnInvalidateRect.Call(uintptr(activeLuaSandboxDlg.hwnd), 0, 0)
		return
	}

	cls := utf16Ptr("BinolsLuaSandboxDlgClass")
	hCur, _, _ := fnLoadCursorW.Call(0, gIDCArrow)
	hIconBig, hIconSm := crearIconosPikachu()
	wc := gWndClassExW{
		cbSize:        uint32(unsafe.Sizeof(gWndClassExW{})),
		style:         0x0008, // CS_DBLCLKS
		lpfnWndProc:   syscall.NewCallback(luaSandboxDlgWndProc),
		hInstance:     g.hInst,
		hIcon:         hIconBig,
		hCursor:       syscall.Handle(hCur),
		hbrBackground: g.brushBg,
		lpszClassName: cls,
		hIconSm:       hIconSm,
	}
	fnRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	dlg := &luaSandboxDialogState{
		parent:         g,
		apiFuncs:       binols.ListWinOLSLuaFunctions(),
		apiSelected:    -1,
		lastAPIClickID: -1,
		trustStore:     binols.LoadLuaTrustStore(""),
		consoleTxt:     tr("lua_ready_msg", "Ready. Review SHA-256 fingerprint and click 'Run Once' or 'Trust (SHA-256)'."),
	}
	activeLuaSandboxDlg = dlg

	style := uint32(gWSOverlappedWindow | gWSVisible | gWSClipChildren)
	dlgW, dlgH := ajustarTamanoVentanaCliente(1260, 680, style, 0)
	px, py := centrarVentanaSobrePadre(g.hwnd, dlgW, dlgH)

	hwnd, _, _ := fnCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(cls)),
		uintptr(unsafe.Pointer(utf16Ptr("Binols 7.2.2 — "+tr("lua_dlg_title", "Lua 5.4 WinOLS Scripting Engine (Zero-Trust Sandbox, 108 API)")))),
		uintptr(style),
		uintptr(px), uintptr(py), uintptr(dlgW), uintptr(dlgH),
		uintptr(g.hwnd), 0, uintptr(g.hInst), 0,
	)
	if hwnd == 0 {
		activeLuaSandboxDlg = nil
		return
	}
	dlg.hwnd = syscall.Handle(hwnd)
	activarBarraTituloOscura(dlg.hwnd)
	aplicarScrollbarOscuraWin32(dlg.hwnd)
	aplicarIconoVentanaPikachu(dlg.hwnd, hIconBig, hIconSm)

	mkBtn := func(txt string, id uintptr) syscall.Handle {
		ch, _, _ := fnCreateWindowExW.Call(0,
			uintptr(unsafe.Pointer(utf16Ptr("BUTTON"))),
			uintptr(unsafe.Pointer(utf16Ptr(txt))),
			gWSChild|gWSVisible|gWSTabStop|gBSOwnerDraw,
			0, 0, 100, 28,
			uintptr(dlg.hwnd), id, uintptr(g.hInst), 0)
		fnSendMessageW.Call(ch, gWMSetFont, uintptr(g.fontUI), 1)
		return syscall.Handle(ch)
	}

	dlg.btnOpen = mkBtn(tr("lua_open", "Open .lua..."), idLuaBtnOpen)
	dlg.btnSample = mkBtn(tr("lua_sample", "WinOLS Demo Script"), idLuaBtnSample)
	dlg.btnRunOnce = mkBtn(tr("lua_run_once", "Run Once (Safe)"), idLuaBtnRunOnce)
	dlg.btnTrust = mkBtn(tr("lua_trust", "Trust (SHA-256)"), idLuaBtnTrust)
	dlg.btnStop = mkBtn(tr("lua_stop", "Stop"), idLuaBtnStop)
	dlg.btnUndo = mkBtn(tr("lua_undo", "Rollback Script"), idLuaBtnUndo)
	dlg.btnClose = mkBtn(tr("btn_close", "Close"), idLuaBtnClose)

	// Editor multiline oscuro para el script Lua 5.4
	edStyle := uintptr(gWSChild | gWSVisible | gWSTabStop | gWSBorder | gWSVScroll | 0x0004 | 0x0040 | 0x1000) // ES_MULTILINE|ES_AUTOVSCROLL|ES_WANTRETURN
	ed, _, _ := fnCreateWindowExW.Call(0,
		uintptr(unsafe.Pointer(utf16Ptr("EDIT"))),
		uintptr(unsafe.Pointer(utf16Ptr(""))),
		edStyle,
		12, 82, 640, 560,
		uintptr(dlg.hwnd), idLuaEdtCode, uintptr(g.hInst), 0)
	dlg.edtCode = syscall.Handle(ed)
	fnSendMessageW.Call(ed, gWMSetFont, uintptr(g.fontMono), 1)
	aplicarScrollbarOscuraWin32(dlg.edtCode)
	if fnSetWindowLongPtrW.Find() == nil {
		gwlpWndProc := ^uintptr(3) // -4 = GWLP_WNDPROC
		oldP, _, _ := fnSetWindowLongPtrW.Call(ed, gwlpWndProc, syscall.NewCallback(luaCodeEditWndProc))
		dlg.edtOldProc = oldP
	}
	setCtrlText(dlg.edtCode, normalizeWin32CRLF(defaultDemoWinOLSLua))
	dlg.refreshSHA()

	dlg.relayout()
	fnShowWindow.Call(uintptr(dlg.hwnd), gSWShow)
	fnUpdateWindow.Call(uintptr(dlg.hwnd))
}

func normalizeWin32CRLF(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	return strings.ReplaceAll(s, "\n", "\r\n")
}

func (dlg *luaSandboxDialogState) refreshSHA() {
	src := getCtrlText(dlg.edtCode)
	dlg.curSHA = binols.ComputeScriptSHA256(src)
	dlg.syncTrustButtonLabel()
}

func (dlg *luaSandboxDialogState) syncTrustButtonLabel() {
	if dlg == nil || dlg.btnTrust == 0 {
		return
	}
	trusted := dlg.trustStore != nil && dlg.trustStore.IsTrusted(dlg.curSHA)
	lbl := tr("lua_trust", "Trust (SHA-256)")
	if trusted {
		lbl = tr("lua_revoke", "Revoke SHA-256")
	}
	if getCtrlText(dlg.btnTrust) != lbl {
		setCtrlText(dlg.btnTrust, lbl)
	}
	fnInvalidateRect.Call(uintptr(dlg.btnTrust), 0, 0)
}

func (dlg *luaSandboxDialogState) startScript(trustFirst bool) {
	dlg.mu.Lock()
	if dlg.running {
		dlg.mu.Unlock()
		return
	}
	src := getCtrlText(dlg.edtCode)
	sha := binols.ComputeScriptSHA256(src)
	dlg.curSHA = sha
	if trustFirst && dlg.trustStore != nil {
		_ = dlg.trustStore.Trust(sha, "UserApproved")
	}
	ctx, cancel := context.WithCancel(context.Background())
	dlg.running = true
	dlg.cancelFn = cancel
	dlg.conScroll = 0
	dlg.consoleTxt = fmt.Sprintf("Running Lua 5.4 sandbox (SHA-256: %s...) ...", sha[:16])
	dlg.mu.Unlock()

	dlg.syncTrustButtonLabel()
	fnInvalidateRect.Call(uintptr(dlg.btnStop), 0, 0)
	fnInvalidateRect.Call(uintptr(dlg.hwnd), 0, 0)

	g := dlg.parent
	env := &binols.LuaScriptEnv{
		Project:      g.proyecto,
		Ecu:          g.ecu,
		Img:          g.img,
		OrigImg:      g.origMemoryImage(),
		Perfil:       g.perfilECU,
		ActiveMapIdx: g.selCharIdx,
		Datalog:      g.datalogPrimary,
		Neural:       g.obtenerNeuralEngine(),
		Consensus:    g.lastConsensus,
		LangCode:     activeLang,
		DAMOSCache:   g.damosCache,
		TrustStore:   dlg.trustStore,
	}
	cfg := binols.DefaultLuaSandboxConfig()

	go func() {
		rep := binols.RunWinOLSLuaScript(ctx, src, env, cfg)
		dlg.mu.Lock()
		dlg.running = false
		dlg.cancelFn = nil
		dlg.lastReport = rep
		var sb strings.Builder
		status := "OK"
		if !rep.Success {
			status = "ERROR: " + rep.ErrorMsg
		}
		fmt.Fprintf(&sb, "Status: %s | Steps: %d | Time: %d ms | Written: %d B\n", status, rep.StepsExecuted, rep.DurationMs, rep.BytesWritten)
		if rep.SnapshotCreated {
			fmt.Fprintf(&sb, "Auto-Snapshot (.bproj v2): %s\n", rep.SnapshotName)
		}
		if len(rep.ReturnValues) > 0 {
			fmt.Fprintf(&sb, "Return: %s\n", strings.Join(rep.ReturnValues, ", "))
		}
		for _, ln := range rep.Logs {
			sb.WriteString(ln + "\n")
		}
		for _, m := range rep.Messages {
			sb.WriteString("MSG: " + m + "\n")
		}
		dlg.consoleTxt = sb.String()
		dlg.mu.Unlock()

		if dlg.hwnd != 0 {
			fnPostMessageW.Call(uintptr(dlg.hwnd), gWMAppLuaDone, 0, 0)
		}
	}()
}

func (dlg *luaSandboxDialogState) relayout() {
	if dlg == nil || dlg.hwnd == 0 {
		return
	}
	var rc gRect
	fnGetClientRect.Call(uintptr(dlg.hwnd), uintptr(unsafe.Pointer(&rc)))
	w := rc.Right - rc.Left
	h := rc.Bottom - rc.Top
	if w < 640 || h < 420 {
		return
	}
	const pad = int32(12)
	const gap = int32(6)
	const btnH = int32(28)

	x := pad
	y1 := int32(10)
	mv := func(bh syscall.Handle, bw int32) {
		fnMoveWindow.Call(uintptr(bh), uintptr(x), uintptr(y1), uintptr(bw), uintptr(btnH), 1)
		x += bw + gap
	}
	mv(dlg.btnOpen, 136)
	mv(dlg.btnSample, 198)
	mv(dlg.btnRunOnce, 206)
	mv(dlg.btnTrust, 188)
	mv(dlg.btnStop, 108)
	mv(dlg.btnUndo, 178)

	closeW := int32(90)
	closeX := w - pad - closeW
	if closeX < x+4 {
		closeX = x + 4
	}
	fnMoveWindow.Call(uintptr(dlg.btnClose), uintptr(closeX), uintptr(y1), uintptr(closeW), uintptr(btnH), 1)

	dlg.rectBanner = gRect{Left: pad, Top: 44, Right: w - pad, Bottom: 72}

	bodyTop := int32(80)
	bodyH := h - bodyTop - pad
	if bodyH < 180 {
		bodyH = 180
	}
	leftW := int32(float64(w-pad*2-8) * 0.54)
	if leftW < 360 {
		leftW = 360
	}
	fnMoveWindow.Call(uintptr(dlg.edtCode), uintptr(pad), uintptr(bodyTop), uintptr(leftW), uintptr(bodyH), 1)

	rightL := pad + leftW + 8
	rightR := w - pad
	conH := int32(float64(bodyH-8) * 0.54)
	dlg.rectConsole = gRect{Left: rightL, Top: bodyTop, Right: rightR, Bottom: bodyTop + conH}
	dlg.rectAPI = gRect{Left: rightL, Top: dlg.rectConsole.Bottom + 8, Right: rightR, Bottom: h - pad}
}

func (dlg *luaSandboxDialogState) paint(hdc syscall.Handle) {
	th := currentTheme()
	var rc gRect
	fnGetClientRect.Call(uintptr(dlg.hwnd), uintptr(unsafe.Pointer(&rc)))
	w := rc.Right - rc.Left
	h := rc.Bottom - rc.Top
	if w <= 0 || h <= 0 {
		return
	}

	memDC, _, _ := fnCreateCompatibleDC.Call(uintptr(hdc))
	memBmp, _, _ := fnCreateCompatibleBitmap.Call(uintptr(hdc), uintptr(w), uintptr(h))
	oldBmp, _, _ := fnSelectObject.Call(memDC, memBmp)
	mdc := syscall.Handle(memDC)

	fillSolidRect(mdc, 0, 0, w, h, th.Bg.r, th.Bg.g, th.Bg.b)

	// 1. Banner Zero-Trust SHA-256
	rb := dlg.rectBanner
	trusted := dlg.trustStore != nil && dlg.trustStore.IsTrusted(dlg.curSHA)
	if trusted {
		fillSolidRect(mdc, rb.Left, rb.Top, rb.Right, rb.Bottom, 0x0E, 0x2B, 0x22)
		frameSolidRect(mdc, rb.Left, rb.Top, rb.Right, rb.Bottom, 0x22, 0x7A, 0x5B)
	} else {
		fillSolidRect(mdc, rb.Left, rb.Top, rb.Right, rb.Bottom, 0x2B, 0x1E, 0x0E)
		frameSolidRect(mdc, rb.Left, rb.Top, rb.Right, rb.Bottom, 0x8A, 0x5A, 0x18)
	}
	trustBadge := tr("lua_untrusted", "UNTRUSTED (Consent required)")
	tR, tG, tB := uint8(0xFB), uint8(0xBF), uint8(0x24)
	if trusted {
		trustBadge = tr("lua_trusted", "TRUSTED SHA-256")
		tR, tG, tB = 0x6E, 0xE7, 0xB7
	}
	shaShort := dlg.curSHA
	if len(shaShort) > 24 {
		shaShort = shaShort[:24] + "..."
	}
	bTxt := fmt.Sprintf("SHA-256: %s  |  %s  |  OS/FS: BLOCKED  |  HTTP: DENY-ALL  |  API: %d funcs", shaShort, trustBadge, len(dlg.apiFuncs))
	drawTextAt(mdc, dlg.parent.fontMono, bTxt, rb.Left+10, rb.Top, rb.Right-10, rb.Bottom, tR, tG, tB, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000)

	// 2. Consola de salida
	rcCon := dlg.rectConsole
	fillSolidRect(mdc, rcCon.Left, rcCon.Top, rcCon.Right, rcCon.Bottom, th.Panel.r, th.Panel.g, th.Panel.b)
	frameSolidRect(mdc, rcCon.Left, rcCon.Top, rcCon.Right, rcCon.Bottom, th.Border.r, th.Border.g, th.Border.b)
	cHdr := rcCon.Top + 22
	fillSolidRect(mdc, rcCon.Left+1, rcCon.Top+1, rcCon.Right-1, cHdr, 0x14, 0x22, 0x33)
	drawTextAt(mdc, dlg.parent.fontUI, tr("lua_console_hdr", "Sandbox Execution Console (Context-Cancellable)"), rcCon.Left+8, rcCon.Top, rcCon.Right-8, cHdr, 0x93, 0xC5, 0xFD, gDTLeft|gDTVCenter|gDTSingleLine)

	dlg.mu.Lock()
	conCopy := dlg.consoleTxt
	dlg.mu.Unlock()
	conTop := cHdr + 4
	conRowH := int32(18)
	conSbW := int32(13)
	conVis := int((rcCon.Bottom - conTop - 4) / conRowH)
	if conVis < 1 {
		conVis = 1
	}
	conChars := int((rcCon.Right - rcCon.Left - 20 - conSbW) / 8)
	if conChars < 24 {
		conChars = 24
	}
	conLines := wrapConsoleLines(conCopy, conChars)
	maxConScr := len(conLines) - conVis
	if maxConScr < 0 {
		maxConScr = 0
	}
	if dlg.conScroll > maxConScr {
		dlg.conScroll = maxConScr
	}
	if dlg.conScroll < 0 {
		dlg.conScroll = 0
	}
	for i := 0; i < conVis && dlg.conScroll+i < len(conLines); i++ {
		ln := conLines[dlg.conScroll+i]
		ly := conTop + int32(i)*conRowH
		lr, lg, lb := uint8(0xE2), uint8(0xE8), uint8(0xF0)
		if strings.HasPrefix(ln, "[ERROR]") || strings.Contains(ln, "Status: ERROR") {
			lr, lg, lb = 0xFC, 0xA5, 0xA5
		} else if strings.HasPrefix(ln, "[WARN]") {
			lr, lg, lb = 0xFD, 0xE6, 0x8A
		} else if strings.HasPrefix(ln, "[INFO]") || strings.HasPrefix(ln, "Auto-Snapshot") {
			lr, lg, lb = 0xBA, 0xE6, 0xFD
		}
		drawTextAt(mdc, dlg.parent.fontMono, ln, rcCon.Left+8, ly, rcCon.Right-6-conSbW, ly+conRowH, lr, lg, lb, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000)
	}
	if len(conLines) > conVis {
		dlg.conVSB.Draw(mdc, rcCon.Right-conSbW-1, conTop, rcCon.Right-2, rcCon.Bottom-2, dlg.conScroll, conVis, len(conLines))
	} else {
		dlg.conVSB.visible = false
	}

	// 3. Catálogo scrollable interactivo de 108 funciones WinOLS API
	ra := dlg.rectAPI
	fillSolidRect(mdc, ra.Left, ra.Top, ra.Right, ra.Bottom, th.Panel.r, th.Panel.g, th.Panel.b)
	frameSolidRect(mdc, ra.Left, ra.Top, ra.Right, ra.Bottom, th.Border.r, th.Border.g, th.Border.b)
	aHdr := ra.Top + 22
	fillSolidRect(mdc, ra.Left+1, ra.Top+1, ra.Right-1, aHdr, 0x1E, 0x1B, 0x3A)
	drawTextAt(mdc, dlg.parent.fontUI, fmt.Sprintf("%s (%d — %s)", tr("lua_api_hdr", "Registered WinOLS + Binols Lua 5.4 API Functions"), len(dlg.apiFuncs), tr("lua_api_hint", "dbl-click inserts")), ra.Left+8, ra.Top, ra.Right-8, aHdr, 0xC4, 0xB5, 0xFD, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000)

	rowH := int32(20)
	listTop := aHdr + 2
	vis := int((ra.Bottom - listTop - 2) / rowH)
	if vis < 1 {
		vis = 1
	}
	sbW := int32(13)
	maxScr := len(dlg.apiFuncs) - vis
	if maxScr < 0 {
		maxScr = 0
	}
	if dlg.apiScroll > maxScr {
		dlg.apiScroll = maxScr
	}
	if dlg.apiScroll < 0 {
		dlg.apiScroll = 0
	}
	for i := 0; i < vis && dlg.apiScroll+i < len(dlg.apiFuncs); i++ {
		idx := dlg.apiScroll + i
		ry := listTop + int32(i)*rowH
		if idx == dlg.apiSelected {
			selBg := blendRGB(th.Panel, th.Accent, 0.28)
			fillSolidRect(mdc, ra.Left+2, ry, ra.Right-2-sbW, ry+rowH, selBg.r, selBg.g, selBg.b)
		} else if i%2 == 1 {
			fillSolidRect(mdc, ra.Left+2, ry, ra.Right-2-sbW, ry+rowH, th.Bg.r, th.Bg.g, th.Bg.b)
		}
		txt := fmt.Sprintf("%03d. %s(...)", idx+1, dlg.apiFuncs[idx])
		drawTextAt(mdc, dlg.parent.fontMono, txt, ra.Left+8, ry, ra.Right-6-sbW, ry+rowH, th.Text.r, th.Text.g, th.Text.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000)
	}
	if len(dlg.apiFuncs) > vis {
		dlg.apiVSB.Draw(mdc, ra.Right-sbW-1, listTop, ra.Right-2, ra.Bottom-2, dlg.apiScroll, vis, len(dlg.apiFuncs))
	} else {
		dlg.apiVSB.visible = false
	}

	fnBitBlt.Call(uintptr(hdc), 0, 0, uintptr(w), uintptr(h), memDC, 0, 0, gSRCCOPY)
	fnSelectObject.Call(memDC, oldBmp)
	fnDeleteObject.Call(memBmp)
	fnDeleteDC.Call(memDC)
}

func (dlg *luaSandboxDialogState) handleCommand(id int, notifyCode uint16) {
	g := dlg.parent
	if g == nil {
		return
	}
	if id == idLuaEdtCode && notifyCode == 0x0300 { // EN_CHANGE
		dlg.refreshSHA()
		fnInvalidateRect.Call(uintptr(dlg.hwnd), 0, 0)
		return
	}
	switch id {
	case idLuaBtnOpen:
		flt := utf16Ptr("Lua Scripts (*.lua)\x00*.lua\x00All Files (*.*)\x00*.*\x00\x00")
		if p, ok := dialogAbrirArchivo(dlg.hwnd, tr("lua_open", "Open .lua..."), flt); ok && p != "" {
			if b, err := os.ReadFile(p); err == nil {
				setCtrlText(dlg.edtCode, normalizeWin32CRLF(string(b)))
				dlg.refreshSHA()
				fnInvalidateRect.Call(uintptr(dlg.hwnd), 0, 0)
			}
		}
	case idLuaBtnSample:
		setCtrlText(dlg.edtCode, normalizeWin32CRLF(defaultDemoWinOLSLua))
		dlg.refreshSHA()
		fnInvalidateRect.Call(uintptr(dlg.hwnd), 0, 0)
	case idLuaBtnRunOnce:
		dlg.startScript(false)
	case idLuaBtnTrust:
		if dlg.trustStore != nil && dlg.trustStore.IsTrusted(dlg.curSHA) {
			_ = dlg.trustStore.Untrust(dlg.curSHA)
			dlg.mu.Lock()
			dlg.conScroll = 0
			dlg.consoleTxt = tr("lua_revoked_msg", "SHA-256 trust revoked for the current script.")
			dlg.mu.Unlock()
			dlg.syncTrustButtonLabel()
			fnInvalidateRect.Call(uintptr(dlg.hwnd), 0, 0)
		} else {
			dlg.startScript(true)
		}
	case idLuaBtnStop:
		dlg.mu.Lock()
		if dlg.cancelFn != nil {
			dlg.cancelFn()
		}
		dlg.mu.Unlock()
	case idLuaBtnUndo:
		dlg.mu.Lock()
		rep := dlg.lastReport
		dlg.mu.Unlock()
		if len(rep.ByteBackups) == 0 {
			dlg.mu.Lock()
			dlg.consoleTxt = tr("lua_no_rollback", "No binary writes to roll back from the last script run.")
			dlg.mu.Unlock()
		} else {
			n := binols.RollbackLuaExecReport(g.img, rep)
			dlg.mu.Lock()
			dlg.lastReport.ByteBackups = nil
			dlg.consoleTxt = fmt.Sprintf(tr("lua_rollback_ok", "Rolled back %d byte(s) written by Lua script."), n)
			dlg.mu.Unlock()
			g.mostrarSeleccion()
			g.notificarVistasFlotantes()
		}
		fnInvalidateRect.Call(uintptr(dlg.hwnd), 0, 0)
	case idLuaBtnClose:
		fnDestroyWindow.Call(uintptr(dlg.hwnd))
	}
}

func luaSandboxDlgWndProc(hwnd, msg, wp, lp uintptr) uintptr {
	dlg := activeLuaSandboxDlg
	if dlg == nil {
		r, _, _ := fnDefWindowProcW.Call(hwnd, msg, wp, lp)
		return r
	}
	switch msg {
	case gWMGetMinMaxInfo:
		if lp != 0 {
			mmi := (*aiMinMaxInfo)(ptrFromLParam(lp))
			mmi.MinTrackSize.X = 1190
			mmi.MinTrackSize.Y = 540
		}
		return 0
	case gWMSize:
		dlg.relayout()
		fnInvalidateRect.Call(hwnd, 0, 0)
		return 0
	case gWMEraseBkgnd:
		return 1
	case gWMPaint:
		var ps gPaintStruct
		hdc, _, _ := fnBeginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		dlg.paint(syscall.Handle(hdc))
		fnEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		return 0
	case gWMDrawItem:
		if lp != 0 {
			dis := (*drawItemStruct)(ptrFromLParam(lp))
			if dis != nil {
				trusted := dlg.trustStore != nil && dlg.trustStore.IsTrusted(dlg.curSHA)
				dlg.mu.Lock()
				isRun := dlg.running
				dlg.mu.Unlock()
				primary := dis.ctlID == idLuaBtnRunOnce || (dis.ctlID == idLuaBtnTrust && !trusted)
				danger := dis.ctlID == idLuaBtnStop && isRun
				dibujarBotonDialogoOscuro(dis, primary, danger, dlg.parent.fontUI)
				return 1
			}
		}
	case gWMCtlColorEdit:
		th := currentTheme()
		fnSetTextColor.Call(wp, gRGB(th.Text.r, th.Text.g, th.Text.b))
		fnSetBkColor.Call(wp, gRGB(th.Panel.r, th.Panel.g, th.Panel.b))
		return uintptr(dlg.parent.brushPanel)
	case gWMAppLuaDone:
		if dlg.parent != nil {
			dlg.mu.Lock()
			written := dlg.lastReport.BytesWritten
			mutated := dlg.lastReport.MapsMutated
			dlg.mu.Unlock()
			if written > 0 || mutated {
				dlg.parent.dirty = true
				if mutated {
					dlg.parent.refrescarLista()
				}
				dlg.parent.mostrarSeleccion()
				dlg.parent.notificarVistasFlotantes()
			}
		}
		dlg.syncTrustButtonLabel()
		fnInvalidateRect.Call(uintptr(dlg.btnStop), 0, 0)
		fnInvalidateRect.Call(hwnd, 0, 0)
		return 0
	case gWMCommand:
		dlg.handleCommand(int(wp&0xFFFF), uint16((wp>>16)&0xFFFF))
		return 0
	case gWMLButtonDown:
		mx := int32(int16(lp & 0xFFFF))
		my := int32(int16((lp >> 16) & 0xFFFF))
		if dlg.conVSB.visible {
			if handled, pos := dlg.conVSB.OnLButtonDown(syscall.Handle(hwnd), mx, my); handled {
				dlg.conScroll = pos
				fnInvalidateRect.Call(hwnd, 0, 0)
				return 0
			}
		}
		if dlg.apiVSB.visible {
			if handled, pos := dlg.apiVSB.OnLButtonDown(syscall.Handle(hwnd), mx, my); handled {
				dlg.apiScroll = pos
				fnInvalidateRect.Call(hwnd, 0, 0)
				return 0
			}
		}
		if idx := dlg.hitTestAPIRow(mx, my); idx >= 0 {
			now := time.Now()
			isRapidSecond := idx == dlg.lastAPIClickID && now.Sub(dlg.lastAPIClickAt) <= 650*time.Millisecond
			dlg.apiSelected = idx
			dlg.lastAPIClickID = idx
			dlg.lastAPIClickAt = now
			if isRapidSecond {
				dlg.insertAPIFuncIntoEditor(idx)
				dlg.lastAPIClickID = -1
			}
			fnInvalidateRect.Call(hwnd, 0, 0)
			return 0
		}
	case 0x0203: // WM_LBUTTONDBLCLK
		mx := int32(int16(lp & 0xFFFF))
		my := int32(int16((lp >> 16) & 0xFFFF))
		if idx := dlg.hitTestAPIRow(mx, my); idx >= 0 {
			dlg.apiSelected = idx
			dlg.lastAPIClickID = -1
			dlg.insertAPIFuncIntoEditor(idx)
			fnInvalidateRect.Call(hwnd, 0, 0)
			return 0
		}
	case gWMMouseMove:
		my := int32(int16((lp >> 16) & 0xFFFF))
		if dlg.conVSB.dragging {
			if ok, pos := dlg.conVSB.OnMouseMove(my); ok {
				dlg.conScroll = pos
				fnInvalidateRect.Call(hwnd, 0, 0)
			}
			return 0
		}
		if dlg.apiVSB.dragging {
			if ok, pos := dlg.apiVSB.OnMouseMove(my); ok {
				dlg.apiScroll = pos
				fnInvalidateRect.Call(hwnd, 0, 0)
			}
			return 0
		}
	case gWMLButtonUp:
		if dlg.conVSB.dragging {
			dlg.conVSB.OnLButtonUp()
		}
		if dlg.apiVSB.dragging {
			dlg.apiVSB.OnLButtonUp()
		}
	case 0x020A: // WM_MOUSEWHEEL
		delta := int16((wp >> 16) & 0xFFFF)
		pt := gPoint{X: int32(int16(lp & 0xFFFF)), Y: int32(int16((lp >> 16) & 0xFFFF))}
		fnScreenToClient.Call(hwnd, uintptr(unsafe.Pointer(&pt)))
		inCon := pt.X >= dlg.rectConsole.Left && pt.X <= dlg.rectConsole.Right && pt.Y >= dlg.rectConsole.Top && pt.Y <= dlg.rectConsole.Bottom
		if inCon {
			if delta > 0 && dlg.conScroll > 0 {
				dlg.conScroll -= 3
				if dlg.conScroll < 0 {
					dlg.conScroll = 0
				}
			} else if delta < 0 {
				dlg.conScroll += 3
			}
		} else {
			if delta > 0 && dlg.apiScroll > 0 {
				dlg.apiScroll -= 3
				if dlg.apiScroll < 0 {
					dlg.apiScroll = 0
				}
			} else if delta < 0 {
				dlg.apiScroll += 3
			}
		}
		fnInvalidateRect.Call(hwnd, 0, 0)
		return 0
	case gWMKeyDown:
		if wp == 0x1B {
			fnDestroyWindow.Call(hwnd)
			return 0
		}
	case gWMClose:
		dlg.mu.Lock()
		if dlg.cancelFn != nil {
			dlg.cancelFn()
		}
		dlg.mu.Unlock()
		fnDestroyWindow.Call(hwnd)
		return 0
	case gWMDestroy:
		if activeLuaSandboxDlg == dlg {
			activeLuaSandboxDlg = nil
		}
		return 0
	}
	r, _, _ := fnDefWindowProcW.Call(hwnd, msg, wp, lp)
	return r
}

func (dlg *luaSandboxDialogState) insertAPIFuncIntoEditor(idx int) {
	if dlg == nil || idx < 0 || idx >= len(dlg.apiFuncs) || dlg.edtCode == 0 {
		return
	}
	snippet := dlg.apiFuncs[idx] + "()"
	fnSendMessageW.Call(uintptr(dlg.edtCode), 0x00C2, 1, uintptr(unsafe.Pointer(utf16Ptr(snippet)))) // EM_REPLACESEL
	dlg.refreshSHA()
	fnSetFocus.Call(uintptr(dlg.edtCode))
}

func luaCodeEditWndProc(hwnd, msg, wp, lp uintptr) uintptr {
	dlg := activeLuaSandboxDlg
	if dlg != nil && msg == gWMKeyDown {
		ks, _, _ := fnGetKeyState.Call(gVKControl)
		ctrlDown := (int16(ks) < 0)
		if ctrlDown && (wp == 'A' || wp == 'a') {
			fnSendMessageW.Call(hwnd, 0x00B1, 0, ^uintptr(0)) // EM_SETSEL(0, -1)
			return 0
		}
		if ctrlDown && wp == 0x0D { // Ctrl+Enter -> ejecutar script
			dlg.startScript(false)
			return 0
		}
	}
	if dlg != nil && dlg.edtOldProc != 0 && fnCallWindowProcLua.Find() == nil {
		r, _, _ := fnCallWindowProcLua.Call(dlg.edtOldProc, hwnd, msg, wp, lp)
		return r
	}
	r, _, _ := fnDefWindowProcW.Call(hwnd, msg, wp, lp)
	return r
}

func (dlg *luaSandboxDialogState) hitTestAPIRow(mx, my int32) int {
	ra := dlg.rectAPI
	listTop := ra.Top + 24
	const rowH = int32(20)
	const sbW = int32(13)
	if mx < ra.Left+2 || mx > ra.Right-2-sbW || my < listTop || my > ra.Bottom-2 {
		return -1
	}
	idx := dlg.apiScroll + int((my-listTop)/rowH)
	if idx < 0 || idx >= len(dlg.apiFuncs) {
		return -1
	}
	return idx
}

func wrapConsoleLines(txt string, maxChars int) []string {
	if maxChars < 16 {
		maxChars = 16
	}
	norm := strings.ReplaceAll(strings.ReplaceAll(txt, "\r\n", "\n"), "\r", "\n")
	rawLines := strings.Split(strings.TrimRight(norm, "\n"), "\n")
	var out []string
	for _, ln := range rawLines {
		runes := []rune(ln)
		if len(runes) <= maxChars {
			out = append(out, ln)
			continue
		}
		for len(runes) > maxChars {
			cut := maxChars
			for i := maxChars; i > maxChars/2; i-- {
				if runes[i] == ' ' {
					cut = i
					break
				}
			}
			out = append(out, strings.TrimRight(string(runes[:cut]), " "))
			runes = []rune(strings.TrimLeft(string(runes[cut:]), " "))
		}
		if len(runes) > 0 {
			out = append(out, string(runes))
		}
	}
	return out
}
