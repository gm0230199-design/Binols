//go:build windows

// 56-Tool Deterministic AI Toolkit Inspector & 1-Click Bosch German DAMOS Translator Controls
// (Fase 6 / N7 + M1) for Binols 7.2.2.
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package main

import (
	"context"
	"fmt"
	"strings"
	"syscall"
	"unsafe"

	"binols"
)

const (
	idMenuTranslateDAMOS   = 1651
	idMenuDAMOSDisplayMode = 1652
	idMenuAIToolsCatalog   = 1653

	idAITBtnAll    = 4370
	idAITBtnRun    = 4371
	idAITBtnPolicy = 4372
	idAITBtnDAMOS  = 4373
	idAITBtnClose  = 4374
)

type aiToolsDialogState struct {
	parent    *guiAppState
	hwnd      syscall.Handle
	btnAll    syscall.Handle
	btnRun    syscall.Handle
	btnPolicy syscall.Handle
	btnDAMOS  syscall.Handle
	btnClose  syscall.Handle

	rectChip gRect
	rectList gRect
	rectOut  gRect

	allTools   []binols.AIToolSpec
	filtered   []binols.AIToolSpec
	catFilter  string
	selIdx     int
	listScroll int
	listVSB    darkVScrollBar
	lastResult binols.AIToolResult
}

var activeAIToolsDlg *aiToolsDialogState

// traducirDAMOS1Clic traduce al vuelo (<5 ms offline) todos los símbolos Bosch/alemanes del ECU actual.
func (g *guiAppState) traducirDAMOS1Clic() {
	if g == nil {
		return
	}
	if g.damosCache == nil {
		g.damosCache = binols.NewDAMOSTranslationCache("")
	}
	if g.ecu == nil || len(g.ecu.Caracteristicas) == 0 {
		g.actualizarTituloYEstado(tr("damos_no_ecu", "Open an A2L/OLS/XDF or detect maps first to translate DAMOS."))
		return
	}
	g.damosTranslated = binols.TranslateEcuDAMOSBatch(context.Background(), g.ecu, activeLang, g.damosCache)
	if g.damosDisplayMode == binols.DAMOSDisplayIDOnly {
		g.damosDisplayMode = binols.DAMOSDisplayBoth
	}
	if g.lvCaracts != 0 {
		fnInvalidateRect.Call(uintptr(g.lvCaracts), 0, 0)
	}
	g.actualizarTituloYEstado(fmt.Sprintf(tr("damos_done_fmt", "DAMOS 1-Click translated %d map(s) offline [%s]"), len(g.damosTranslated), strings.ToUpper(activeLang)))
}

// alternarModoVisualizacionDAMOS cicla en el explorador entre ID técnico, Descripción WinOLS,
// ID + Descripción, Traducido y ID + Traducido.
func (g *guiAppState) alternarModoVisualizacionDAMOS() {
	if g == nil {
		return
	}
	g.damosDisplayMode = (g.damosDisplayMode + 1) % 5
	if (g.damosDisplayMode == binols.DAMOSDisplayTranslated || g.damosDisplayMode == binols.DAMOSDisplayBoth) &&
		len(g.damosTranslated) == 0 && g.ecu != nil {
		if g.damosCache == nil {
			g.damosCache = binols.NewDAMOSTranslationCache("")
		}
		g.damosTranslated = binols.TranslateEcuDAMOSBatch(context.Background(), g.ecu, activeLang, g.damosCache)
	}
	if g.lvCaracts != 0 {
		fnInvalidateRect.Call(uintptr(g.lvCaracts), 0, 0)
	}
	var modeLbl string
	switch g.damosDisplayMode {
	case binols.DAMOSDisplayTranslated:
		modeLbl = tr("damos_mode_tr", "Translated")
	case binols.DAMOSDisplayBoth:
		modeLbl = tr("damos_mode_both", "ID + Translated")
	case binols.DAMOSDisplayDescWinOLS:
		modeLbl = tr("damos_mode_desc", "Description (WinOLS)")
	case binols.DAMOSDisplayIDAndDesc:
		modeLbl = tr("damos_mode_id_desc", "ID + Description")
	default:
		modeLbl = tr("damos_mode_id", "Technical ID")
	}
	g.actualizarTituloYEstado(fmt.Sprintf(tr("damos_mode_fmt", "Map Explorer display: %s"), modeLbl))
}

// nombreMapaExplorador devuelve la etiqueta visible de un mapa en el explorador según el modo DAMOS/WinOLS.
func (g *guiAppState) nombreMapaExplorador(c *binols.Characteristic) string {
	if c == nil {
		return ""
	}
	if g == nil || g.damosDisplayMode == binols.DAMOSDisplayIDOnly {
		return c.Nombre
	}
	if g.damosDisplayMode == binols.DAMOSDisplayDescWinOLS || g.damosDisplayMode == binols.DAMOSDisplayIDAndDesc {
		desc := strings.TrimSpace(c.Descripcion)
		// Quitar sufijo de carpeta "[Folder]" al mostrar descripción limpia estilo WinOLS
		if idx := strings.LastIndex(desc, "["); idx > 0 && strings.HasSuffix(desc, "]") {
			desc = strings.TrimSpace(desc[:idx])
		}
		if desc == "" {
			return c.Nombre
		}
		return binols.FormatMapExplorerLabel(c.Nombre, desc, g.damosDisplayMode)
	}
	trName := g.damosTranslated[c.Nombre]
	if trName == "" {
		res := binols.TranslateDAMOSSymbolOffline(c.Nombre, c.Descripcion, activeLang, g.damosCache)
		trName = res.Translated
	}
	return binols.FormatMapExplorerLabel(c.Nombre, trName, g.damosDisplayMode)
}

// buildAIToolEnv construye el entorno vivo conectado a Fases 1-6 para ejecutar cualquiera de las 56 tools.
func (g *guiAppState) buildAIToolEnv() *binols.AIToolEnv {
	return &binols.AIToolEnv{
		Project:        g.proyecto,
		Ecu:            g.ecu,
		Img:            g.img,
		OrigImg:        g.origMemoryImage(),
		Perfil:         g.perfilECU,
		ActiveMapIdx:   g.selCharIdx,
		Datalog:        g.datalogPrimary,
		CompareDatalog: g.datalogCompare,
		Neural:         g.obtenerNeuralEngine(),
		Catalog:        g.catalogIndex,
		Consensus:      g.lastConsensus,
		LangCode:       activeLang,
		DAMOSCache:     g.damosCache,
		SessionPromptT: g.aiSessionPromptTok,
		SessionCompT:   g.aiSessionCompTok,
		Provider:       g.aiCfg.Provider,
		Model:          g.aiCfg.Model,
	}
}

func (g *guiAppState) abrirDialogoCatalogoToolsIA() {
	if activeAIToolsDlg != nil && activeAIToolsDlg.hwnd != 0 {
		fnShowWindow.Call(uintptr(activeAIToolsDlg.hwnd), 9) // SW_RESTORE
		fnSetFocus.Call(uintptr(activeAIToolsDlg.hwnd))
		fnInvalidateRect.Call(uintptr(activeAIToolsDlg.hwnd), 0, 0)
		return
	}
	if g.aiPolicy == "" {
		g.aiPolicy = binols.AIPolicyAsk
	}

	cls := utf16Ptr("BinolsAIToolsDlgClass")
	hCur, _, _ := fnLoadCursorW.Call(0, gIDCArrow)
	hIconBig, hIconSm := crearIconosPikachu()
	wc := gWndClassExW{
		cbSize:        uint32(unsafe.Sizeof(gWndClassExW{})),
		lpfnWndProc:   syscall.NewCallback(aiToolsDlgWndProc),
		hInstance:     g.hInst,
		hIcon:         hIconBig,
		hCursor:       syscall.Handle(hCur),
		hbrBackground: g.brushBg,
		lpszClassName: cls,
		hIconSm:       hIconSm,
	}
	fnRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	all := binols.ListAITools()
	dlg := &aiToolsDialogState{
		parent:   g,
		allTools: all,
		filtered: all,
		selIdx:   0,
	}
	activeAIToolsDlg = dlg

	style := uint32(gWSOverlappedWindow | gWSVisible | gWSClipChildren)
	dlgW, dlgH := ajustarTamanoVentanaCliente(1140, 620, style, 0)
	px, py := centrarVentanaSobrePadre(g.hwnd, dlgW, dlgH)

	hwnd, _, _ := fnCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(cls)),
		uintptr(unsafe.Pointer(utf16Ptr("Binols 7.2.2 — "+tr("ait_dlg_title", "Deterministic AI Agent Toolkit (56 Tools) & Live Cost")))),
		uintptr(style),
		uintptr(px), uintptr(py), uintptr(dlgW), uintptr(dlgH),
		uintptr(g.hwnd), 0, uintptr(g.hInst), 0,
	)
	if hwnd == 0 {
		activeAIToolsDlg = nil
		return
	}
	dlg.hwnd = syscall.Handle(hwnd)
	activarBarraTituloOscura(dlg.hwnd)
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

	dlg.btnAll = mkBtn(tr("ait_cat_cycle", "Category: All (56)"), idAITBtnAll)
	dlg.btnRun = mkBtn(tr("ait_run_tool", "Run Selected Tool"), idAITBtnRun)
	dlg.btnPolicy = mkBtn(dlg.policyLabel(), idAITBtnPolicy)
	dlg.btnDAMOS = mkBtn(tr("ait_damos_1c", "1-Click DAMOS Translate"), idAITBtnDAMOS)
	dlg.btnClose = mkBtn(tr("btn_close", "Close"), idAITBtnClose)

	// Ejecutar primera tool al abrir para mostrar salida viva inmediata
	dlg.runSelectedTool()
	dlg.relayout()
	fnShowWindow.Call(uintptr(dlg.hwnd), gSWShow)
	fnUpdateWindow.Call(uintptr(dlg.hwnd))
}

func (dlg *aiToolsDialogState) policyLabel() string {
	pol := binols.AIPolicyAsk
	if dlg.parent != nil && dlg.parent.aiPolicy != "" {
		pol = dlg.parent.aiPolicy
	}
	switch pol {
	case binols.AIPolicyPlan:
		return tr("ait_pol_plan", "Mode: Plan Only")
	case binols.AIPolicyAutoSnapshot:
		return tr("ait_pol_snap", "Mode: Auto-Snapshot")
	default:
		return tr("ait_pol_ask", "Mode: Ask Always")
	}
}

func (dlg *aiToolsDialogState) runSelectedTool() {
	if dlg == nil || dlg.parent == nil || dlg.selIdx < 0 || dlg.selIdx >= len(dlg.filtered) {
		return
	}
	spec := dlg.filtered[dlg.selIdx]
	dlg.lastResult = binols.ExecuteAITool(spec.Name, nil, dlg.parent.buildAIToolEnv())
}

func (dlg *aiToolsDialogState) relayout() {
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
	const gap = int32(8)
	const btnH = int32(28)

	x := pad
	y1 := int32(10)
	mv := func(bh syscall.Handle, bw int32) {
		fnMoveWindow.Call(uintptr(bh), uintptr(x), uintptr(y1), uintptr(bw), uintptr(btnH), 1)
		x += bw + gap
	}
	mv(dlg.btnAll, 198)
	mv(dlg.btnRun, 196)
	mv(dlg.btnPolicy, 210)
	mv(dlg.btnDAMOS, 224)

	closeW := int32(90)
	closeX := w - pad - closeW
	if closeX < x+4 {
		closeX = x + 4
	}
	fnMoveWindow.Call(uintptr(dlg.btnClose), uintptr(closeX), uintptr(y1), uintptr(closeW), uintptr(btnH), 1)

	dlg.rectChip = gRect{Left: pad, Top: 44, Right: w - pad, Bottom: 70}
	topY := int32(78)
	leftW := int32(430)
	if leftW > w/2 {
		leftW = w / 2
	}
	dlg.rectList = gRect{Left: pad, Top: topY, Right: pad + leftW, Bottom: h - pad}
	dlg.rectOut = gRect{Left: dlg.rectList.Right + 8, Top: topY, Right: w - pad, Bottom: h - pad}
}

func (dlg *aiToolsDialogState) paint(hdc syscall.Handle) {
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

	// Chip en vivo de Tokens / Coste / Herramientas
	g := dlg.parent
	rcChip := dlg.rectChip
	fillSolidRect(mdc, rcChip.Left, rcChip.Top, rcChip.Right, rcChip.Bottom, 0x10, 0x20, 0x32)
	frameSolidRect(mdc, rcChip.Left, rcChip.Top, rcChip.Right, rcChip.Bottom, 0x22, 0x57, 0x7A)
	chipTxt := binols.FormatTokenCostChip(g.aiCfg.Provider, g.aiCfg.Model, g.aiSessionPromptTok, g.aiSessionCompTok)
	if g.proyecto != nil {
		chipTxt += fmt.Sprintf("  |  .bproj AIChatHistory: %d turn(s)", len(g.proyecto.AIChatHistory))
	}
	drawTextAt(mdc, g.fontMono, chipTxt, rcChip.Left+10, rcChip.Top, rcChip.Right-10, rcChip.Bottom, 0x7D, 0xD3, 0xFC, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000)

	// Panel izquierdo: lista de herramientas
	rl := dlg.rectList
	fillSolidRect(mdc, rl.Left, rl.Top, rl.Right, rl.Bottom, th.Panel.r, th.Panel.g, th.Panel.b)
	frameSolidRect(mdc, rl.Left, rl.Top, rl.Right, rl.Bottom, th.Border.r, th.Border.g, th.Border.b)
	hdrBot := rl.Top + 24
	fillSolidRect(mdc, rl.Left+1, rl.Top+1, rl.Right-1, hdrBot, 0x14, 0x22, 0x33)
	drawTextAt(mdc, g.fontMono, tr("ait_list_hdr", "Cat       | Tool Name"), rl.Left+8, rl.Top, rl.Right-8, hdrBot, 0x93, 0xC5, 0xFD, gDTLeft|gDTVCenter|gDTSingleLine)

	rowH := int32(23)
	listTop := hdrBot + 2
	vis := int((rl.Bottom - listTop - 2) / rowH)
	if vis < 1 {
		vis = 1
	}
	maxScr := len(dlg.filtered) - vis
	if maxScr < 0 {
		maxScr = 0
	}
	if dlg.listScroll > maxScr {
		dlg.listScroll = maxScr
	}
	if dlg.listScroll < 0 {
		dlg.listScroll = 0
	}
	sbW := int32(0)
	if len(dlg.filtered) > vis {
		sbW = 13
	}
	for i := 0; i < vis && dlg.listScroll+i < len(dlg.filtered); i++ {
		idx := dlg.listScroll + i
		sp := dlg.filtered[idx]
		ry := listTop + int32(i)*rowH
		if idx == dlg.selIdx {
			fillSolidRect(mdc, rl.Left+2, ry, rl.Right-2-sbW, ry+rowH, 0x1E, 0x3A, 0x5F)
		} else if i%2 == 1 {
			fillSolidRect(mdc, rl.Left+2, ry, rl.Right-2-sbW, ry+rowH, th.Bg.r, th.Bg.g, th.Bg.b)
		}
		line := fmt.Sprintf("%-9s | %s", truncStrCon(sp.Category, 9), sp.Name)
		drawTextAt(mdc, g.fontMono, line, rl.Left+8, ry, rl.Right-6-sbW, ry+rowH, th.Text.r, th.Text.g, th.Text.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000)
	}
	if sbW > 0 {
		dlg.listVSB.Draw(mdc, rl.Right-sbW-1, listTop, rl.Right-2, rl.Bottom-2, dlg.listScroll, vis, len(dlg.filtered))
	} else {
		dlg.listVSB.visible = false
	}

	// Panel derecho: salida determinista
	ro := dlg.rectOut
	fillSolidRect(mdc, ro.Left, ro.Top, ro.Right, ro.Bottom, th.Panel.r, th.Panel.g, th.Panel.b)
	frameSolidRect(mdc, ro.Left, ro.Top, ro.Right, ro.Bottom, th.Border.r, th.Border.g, th.Border.b)
	fillSolidRect(mdc, ro.Left+1, ro.Top+1, ro.Right-1, hdrBot, 0x14, 0x22, 0x33)
	outHdr := fmt.Sprintf("%s: %s (%d ms)", tr("ait_out_hdr", "Deterministic Tool Output"), dlg.lastResult.ToolName, dlg.lastResult.DurationMs)
	drawTextAt(mdc, g.fontUI, outHdr, ro.Left+8, ro.Top, ro.Right-8, hdrBot, 0x6E, 0xE7, 0xB7, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000)

	desc := ""
	if dlg.selIdx >= 0 && dlg.selIdx < len(dlg.filtered) {
		desc = dlg.filtered[dlg.selIdx].Description
	}
	drawTextAt(mdc, g.fontUI, desc, ro.Left+10, hdrBot+8, ro.Right-10, hdrBot+30, th.Muted.r, th.Muted.g, th.Muted.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000)
	drawTextAt(mdc, g.fontMono, "Summary: "+dlg.lastResult.Summary, ro.Left+10, hdrBot+34, ro.Right-10, hdrBot+58, 0x6E, 0xE7, 0xB7, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000)
	jsonPreview := dlg.lastResult.JSONData
	if len(jsonPreview) > 2200 {
		jsonPreview = jsonPreview[:2200] + "\n... (truncated)"
	}
	if jsonPreview == "" {
		jsonPreview = "{}"
	}
	drawTextAt(mdc, g.fontMono, jsonPreview, ro.Left+10, hdrBot+64, ro.Right-10, ro.Bottom-10, th.Text.r, th.Text.g, th.Text.b, gDTLeft|0x00000010)

	fnBitBlt.Call(uintptr(hdc), 0, 0, uintptr(w), uintptr(h), memDC, 0, 0, gSRCCOPY)
	fnSelectObject.Call(memDC, oldBmp)
	fnDeleteObject.Call(memBmp)
	fnDeleteDC.Call(memDC)
}

func (dlg *aiToolsDialogState) handleCommand(id int) {
	g := dlg.parent
	if g == nil {
		return
	}
	switch id {
	case idAITBtnAll:
		cats := []string{"", "Project", "Maps", "DAMOS", "ECU", "Telemetry", "Neural", "Consensus", "Safety"}
		nextIdx := 0
		for i, c := range cats {
			if c == dlg.catFilter {
				nextIdx = (i + 1) % len(cats)
				break
			}
		}
		dlg.catFilter = cats[nextIdx]
		if dlg.catFilter == "" {
			dlg.filtered = dlg.allTools
			setCtrlText(dlg.btnAll, fmt.Sprintf("%s (%d)", tr("ait_cat_all", "Category: All"), len(dlg.allTools)))
		} else {
			var sub []binols.AIToolSpec
			for _, t := range dlg.allTools {
				if t.Category == dlg.catFilter {
					sub = append(sub, t)
				}
			}
			dlg.filtered = sub
			setCtrlText(dlg.btnAll, fmt.Sprintf("%s (%d)", dlg.catFilter, len(sub)))
		}
		dlg.selIdx = 0
		dlg.listScroll = 0
		dlg.runSelectedTool()
		fnInvalidateRect.Call(uintptr(dlg.hwnd), 0, 0)
	case idAITBtnRun:
		dlg.runSelectedTool()
		fnInvalidateRect.Call(uintptr(dlg.hwnd), 0, 0)
	case idAITBtnPolicy:
		switch g.aiPolicy {
		case binols.AIPolicyAsk:
			g.aiPolicy = binols.AIPolicyPlan
		case binols.AIPolicyPlan:
			g.aiPolicy = binols.AIPolicyAutoSnapshot
		default:
			g.aiPolicy = binols.AIPolicyAsk
		}
		setCtrlText(dlg.btnPolicy, dlg.policyLabel())
		fnInvalidateRect.Call(uintptr(dlg.hwnd), 0, 0)
	case idAITBtnDAMOS:
		g.traducirDAMOS1Clic()
		dlg.runSelectedTool()
		fnInvalidateRect.Call(uintptr(dlg.hwnd), 0, 0)
	case idAITBtnClose:
		fnDestroyWindow.Call(uintptr(dlg.hwnd))
	}
}

func aiToolsDlgWndProc(hwnd, msg, wp, lp uintptr) uintptr {
	dlg := activeAIToolsDlg
	if dlg == nil {
		r, _, _ := fnDefWindowProcW.Call(hwnd, msg, wp, lp)
		return r
	}
	switch msg {
	case gWMGetMinMaxInfo:
		if lp != 0 {
			mmi := (*aiMinMaxInfo)(ptrFromLParam(lp))
			mmi.MinTrackSize.X = 980
			mmi.MinTrackSize.Y = 500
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
				accent := dis.ctlID == idAITBtnRun || dis.ctlID == idAITBtnDAMOS
				dibujarBotonDialogoOscuro(dis, accent, false, dlg.parent.fontUI)
				return 1
			}
		}
	case gWMCommand:
		dlg.handleCommand(int(wp & 0xFFFF))
		return 0
	case gWMLButtonDown:
		mx := int32(int16(lp & 0xFFFF))
		my := int32(int16((lp >> 16) & 0xFFFF))
		if dlg.listVSB.visible {
			if handled, pos := dlg.listVSB.OnLButtonDown(syscall.Handle(hwnd), mx, my); handled {
				dlg.listScroll = pos
				fnInvalidateRect.Call(hwnd, 0, 0)
				return 0
			}
		}
		if mx >= dlg.rectList.Left && mx <= dlg.rectList.Right && my >= dlg.rectList.Top+26 && my <= dlg.rectList.Bottom {
			row := int((my - (dlg.rectList.Top + 26)) / 23)
			idx := dlg.listScroll + row
			if idx >= 0 && idx < len(dlg.filtered) {
				dlg.selIdx = idx
				dlg.runSelectedTool()
				fnInvalidateRect.Call(hwnd, 0, 0)
			}
		}
	case gWMMouseMove:
		my := int32(int16((lp >> 16) & 0xFFFF))
		if dlg.listVSB.dragging {
			if ok, pos := dlg.listVSB.OnMouseMove(my); ok {
				dlg.listScroll = pos
				fnInvalidateRect.Call(hwnd, 0, 0)
			}
			return 0
		}
	case gWMLButtonUp:
		if dlg.listVSB.dragging {
			dlg.listVSB.OnLButtonUp()
		}
	case 0x020A: // WM_MOUSEWHEEL
		delta := int16((wp >> 16) & 0xFFFF)
		vis := int((dlg.rectList.Bottom - (dlg.rectList.Top + 26) - 2) / 23)
		if vis < 1 {
			vis = 1
		}
		maxScr := len(dlg.filtered) - vis
		if maxScr < 0 {
			maxScr = 0
		}
		if delta > 0 {
			dlg.listScroll -= 3
		} else if delta < 0 {
			dlg.listScroll += 3
		}
		if dlg.listScroll < 0 {
			dlg.listScroll = 0
		}
		if dlg.listScroll > maxScr {
			dlg.listScroll = maxScr
		}
		fnInvalidateRect.Call(hwnd, 0, 0)
		return 0
	case gWMKeyDown:
		if wp == 0x1B {
			fnDestroyWindow.Call(hwnd)
			return 0
		}
	case gWMClose:
		fnDestroyWindow.Call(hwnd)
		return 0
	case gWMDestroy:
		if activeAIToolsDlg == dlg {
			activeAIToolsDlg = nil
		}
		return 0
	}
	r, _, _ := fnDefWindowProcW.Call(hwnd, msg, wp, lp)
	return r
}
