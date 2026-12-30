//go:build windows

// Professional 17-Module ECU Identification & Removal Suite Dialog
// (EGR Off, DPF/FAP Off, SCR/AdBlue Off, Decat/Lambda 2 Off, Swirl/EKAS Off,
//  TVA/Intake Flap Off, SAP Off, EVAP Off, MAF Off, Hot-Start Fix, VMAX, NMAX,
//  Hardcut/Popcorn, Pops & Bangs, Torque Monitor Off, Start-Stop Off, IMMO/OBD Unlock).
//
// Features:
//   - 3-Layer Hybrid Identification (A2L/DAMOS + Structural Binary + Neural Engine v3)
//   - Scrollable categorized left module panel with live candidate counts (N) & batch selection
//   - Right candidate inspector with Source badges (A2L / BIN / NN %), Jump to Map/Hex,
//     linked active DTC summary, atomic rollback + .bproj v2 snapshot + auto-checksum fix.
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package main

import (
	"fmt"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"unsafe"

	"binols"
)

const (
	idMenuRecipesHub = 1621

	idRecEdtParam   = 4130
	idRecBtnAnalyze = 4131
	idRecBtnInclDTC = 4132
	idRecBtnSelAll  = 4133
	idRecBtnSelNone = 4134
	idRecBtnApply   = 4135
	idRecBtnClose   = 4136
	idRecBtnScanAll = 4137
	idRecBtnOpenDTC = 4138
	idRecBtnInspect = 4139

	gWMAppRecScanDone = 0x8025
)

type recipesDialogState struct {
	parent       *guiAppState
	hwnd         syscall.Handle
	cards        []binols.RecipeCard
	plans        map[binols.RecipeID]*binols.RecipePlan
	batchChecked map[binols.RecipeID]bool
	activeIdx    int
	selCandRow   int
	includeDTCs  bool
	dtcTable     *binols.DTCTable
	modScroll    int
	candScroll   int
	statusText   string

	scanMu         sync.Mutex
	scanGen        uint64
	scanning       bool
	keepStatusOnce bool
	pendingDTC     *binols.DTCTable
	pendingPlans   map[binols.RecipeID]*binols.RecipePlan

	btnScanAll syscall.Handle
	btnOpenDTC syscall.Handle
	lblParam   syscall.Handle
	edtParam   syscall.Handle
	btnAnalyze syscall.Handle
	btnInclDTC syscall.Handle
	btnSelAll  syscall.Handle
	btnSelNone syscall.Handle
	btnInspect syscall.Handle
	btnApply   syscall.Handle
	btnClose   syscall.Handle

	bannerRect   gRect
	modRect      gRect
	listRect     gRect
	dtcStripRect gRect
	modVScroll   darkVScrollBar
	vScroll      darkVScrollBar
}

var activeRecipesDlg *recipesDialogState

func (g *guiAppState) abrirDialogoRecetasTuning() {
	if activeRecipesDlg != nil && activeRecipesDlg.hwnd != 0 {
		fnShowWindow.Call(uintptr(activeRecipesDlg.hwnd), 9) // SW_RESTORE
		fnSetFocus.Call(uintptr(activeRecipesDlg.hwnd))
		return
	}

	cls := utf16Ptr("BinolsRecipesDlgClass")
	hCur, _, _ := fnLoadCursorW.Call(0, gIDCArrow)
	hIconBig, hIconSm := crearIconosPikachu()
	wc := gWndClassExW{
		cbSize:        uint32(unsafe.Sizeof(gWndClassExW{})),
		style:         0x0008, // CS_DBLCLKS
		lpfnWndProc:   syscall.NewCallback(recipesDlgWndProc),
		hInstance:     g.hInst,
		hIcon:         hIconBig,
		hCursor:       syscall.Handle(hCur),
		hbrBackground: g.brushBg,
		lpszClassName: cls,
		hIconSm:       hIconSm,
	}
	fnRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	cards := binols.CatalogoRecetasTuning()
	dlg := &recipesDialogState{
		parent:       g,
		cards:        cards,
		plans:        make(map[binols.RecipeID]*binols.RecipePlan, len(cards)),
		batchChecked: make(map[binols.RecipeID]bool, len(cards)),
		activeIdx:    0,
		selCandRow:   0,
		includeDTCs:  true,
	}
	activeRecipesDlg = dlg

	style := uint32(gWSOverlappedWindow | gWSClipChildren)
	dlgW, dlgH := ajustarTamanoVentanaCliente(1140, 620, style, 0)
	px, py := centrarVentanaSobrePadre(g.hwnd, dlgW, dlgH)

	hwnd, _, _ := fnCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(cls)),
		uintptr(unsafe.Pointer(utf16Ptr("Binols "+binols.AppVersion+" — "+tr("rec_dlg_title", "Suite de Módulos ECU OFF")))),
		uintptr(style),
		uintptr(px), uintptr(py), uintptr(dlgW), uintptr(dlgH),
		uintptr(g.hwnd), 0, uintptr(g.hInst), 0,
	)
	if hwnd == 0 {
		activeRecipesDlg = nil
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

	dlg.btnScanAll = mkBtn(tr("rec_btn_scanall", "Escanear todo"), 720, 12, 146, 28, idRecBtnScanAll)
	dlg.btnOpenDTC = mkBtn(tr("tb_dtc", "DTC Off")+" ->", 874, 12, 150, 28, idRecBtnOpenDTC)

	dlg.lblParam = mkLbl(tr("rec_param_lbl", "Objetivo:"), 292, 56, 156, 22)
	dlg.edtParam = mkEdt("0", 454, 52, 84, 26, idRecEdtParam)
	dlg.btnAnalyze = mkBtn(tr("rec_btn_analyze", "Analizar"), 546, 51, 134, 28, idRecBtnAnalyze)
	dlg.btnInclDTC = mkBtn(dlg.dtcToggleLabel(), 688, 51, 336, 28, idRecBtnInclDTC)

	dlg.btnSelAll = mkBtn(tr("kp_btn_all", "Todo"), 16, 576, 98, 30, idRecBtnSelAll)
	dlg.btnSelNone = mkBtn(tr("kp_btn_none", "Ninguno"), 122, 576, 108, 30, idRecBtnSelNone)
	dlg.btnInspect = mkBtn(tr("rec_btn_inspect", "Ver en Mapa/Hex"), 238, 576, 168, 30, idRecBtnInspect)
	dlg.btnApply = mkBtn(tr("rec_btn_apply", "Aplicar selección (Seguro)"), 630, 576, 272, 30, idRecBtnApply)
	dlg.btnClose = mkBtn(tr("btn_close", "Cerrar"), 910, 576, 114, 30, idRecBtnClose)

	dlg.syncParamControlsForActive()
	dlg.relayout()
	if g.img != nil {
		dlg.statusText = tr("cs_scanning", "SCANNING...")
	} else {
		dlg.statusText = tr("st_open_bin_first", "Open a main binary (Ctrl+B) first.")
	}
	fnShowWindow.Call(uintptr(dlg.hwnd), gSWShow)
	fnUpdateWindow.Call(uintptr(dlg.hwnd))
	dlg.scanAllModulesAsync(false)
}

func (dlg *recipesDialogState) syncParamControlsForActive() {
	if dlg == nil || dlg.activeIdx < 0 || dlg.activeIdx >= len(dlg.cards) {
		return
	}
	c := dlg.cards[dlg.activeIdx]
	if c.HasParam {
		setCtrlText(dlg.edtParam, fmt.Sprintf("%.0f", c.DefaultParam))
		setCtrlText(dlg.lblParam, fmt.Sprintf("%s (%s):", tr("rec_param_short", "Objetivo"), c.ParamUnit))
	} else {
		setCtrlText(dlg.edtParam, "0")
		setCtrlText(dlg.lblParam, tr("rec_param_lbl", "Objetivo:"))
	}
	setCtrlText(dlg.btnInclDTC, dlg.dtcToggleLabel())
}

func (dlg *recipesDialogState) activeCard() binols.RecipeCard {
	if dlg == nil || dlg.activeIdx < 0 || dlg.activeIdx >= len(dlg.cards) {
		return binols.RecipeCard{}
	}
	return dlg.cards[dlg.activeIdx]
}

func (dlg *recipesDialogState) activePlan() *binols.RecipePlan {
	if dlg == nil {
		return nil
	}
	return dlg.plans[dlg.activeCard().ID]
}

func (dlg *recipesDialogState) dtcToggleLabel() string {
	cnt := 0
	if p := dlg.activePlan(); p != nil {
		cnt = len(p.RelatedDTCIdx)
	}
	prefix := "[ ] "
	if dlg.includeDTCs {
		prefix = "[x] "
	}
	return fmt.Sprintf("%s%s (%d)", prefix, tr("rec_incl_dtc", "Anular DTCs asociados"), cnt)
}

func (dlg *recipesDialogState) scanAllModulesAsync(keepStatus bool) {
	if dlg == nil || dlg.parent == nil {
		return
	}
	if dlg.parent.img == nil {
		dlg.scanMu.Lock()
		dlg.scanGen++
		dlg.scanning = false
		dlg.pendingDTC = nil
		dlg.pendingPlans = nil
		dlg.scanMu.Unlock()
		dlg.dtcTable = nil
		dlg.plans = binols.AnalizarTodosLosModulosECU(dlg.parent.ecu, nil, nil)
		if !keepStatus {
			dlg.statusText = tr("st_open_bin_first", "Open a main binary (Ctrl+B) first.")
		}
		if dlg.hwnd != 0 {
			setCtrlText(dlg.btnInclDTC, dlg.dtcToggleLabel())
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
	dlg.keepStatusOnce = keepStatus
	dlg.scanMu.Unlock()

	if !keepStatus {
		dlg.statusText = tr("cs_scanning", "SCANNING...")
	}
	if hwnd != 0 {
		fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
	}

	go func() {
		dtcTbl := binols.DetectarDTCs(imgSnap, origSnap, ecuSnap)
		plans := binols.AnalizarTodosLosModulosECU(ecuSnap, imgSnap, dtcTbl)
		dlg.scanMu.Lock()
		stillCurrent := dlg.scanGen == gen
		if stillCurrent {
			dlg.pendingDTC = dtcTbl
			dlg.pendingPlans = plans
		}
		dlg.scanMu.Unlock()
		if stillCurrent && hwnd != 0 {
			fnPostMessageW.Call(uintptr(hwnd), gWMAppRecScanDone, uintptr(gen), 0)
		}
	}()
}

func (dlg *recipesDialogState) onAsyncScanDone(gen uint64) {
	if dlg == nil {
		return
	}
	dlg.scanMu.Lock()
	if gen != dlg.scanGen {
		dlg.scanMu.Unlock()
		return
	}
	dtcTbl := dlg.pendingDTC
	plans := dlg.pendingPlans
	keepStatus := dlg.keepStatusOnce
	dlg.pendingDTC = nil
	dlg.pendingPlans = nil
	dlg.scanning = false
	dlg.keepStatusOnce = false
	dlg.scanMu.Unlock()

	dlg.dtcTable = dtcTbl
	dlg.plans = plans
	if !keepStatus {
		totalCands, activeMods := 0, 0
		for _, c := range dlg.cards {
			if p := dlg.plans[c.ID]; p != nil && (len(p.Candidates) > 0 || len(p.RelatedDTCIdx) > 0) {
				activeMods++
				totalCands += len(p.Candidates)
			}
		}
		dlg.statusText = fmt.Sprintf(tr("rec_scanall_fmt", "Escaneo 3-capas listo: %d candidato(s) en %d/%d módulos"),
			totalCands, activeMods, len(dlg.cards))
	}
	if dlg.hwnd != 0 {
		setCtrlText(dlg.btnInclDTC, dlg.dtcToggleLabel())
		totalC := 0
		if p := dlg.activePlan(); p != nil {
			totalC = len(p.Candidates)
		}
		dlg.candScroll = clampScrollPos(dlg.candScroll, dlg.visibleCandRows(), totalC)
		fnInvalidateRect.Call(uintptr(dlg.hwnd), 0, 0)
	}
}

func (dlg *recipesDialogState) scanAllModules() {
	if dlg == nil || dlg.parent == nil {
		return
	}
	if dlg.parent.img != nil {
		dlg.dtcTable = binols.DetectarDTCs(dlg.parent.img, dlg.parent.imgOrig, dlg.parent.ecu)
	} else {
		dlg.dtcTable = nil
	}
	dlg.plans = binols.AnalizarTodosLosModulosECU(dlg.parent.ecu, dlg.parent.img, dlg.dtcTable)
	totalCands, activeMods := 0, 0
	for _, c := range dlg.cards {
		if p := dlg.plans[c.ID]; p != nil && (len(p.Candidates) > 0 || len(p.RelatedDTCIdx) > 0) {
			activeMods++
			totalCands += len(p.Candidates)
		}
	}
	dlg.statusText = fmt.Sprintf(tr("rec_scanall_fmt", "Escaneo 3-capas listo: %d candidato(s) en %d/%d módulos"),
		totalCands, activeMods, len(dlg.cards))
	if dlg.hwnd != 0 {
		setCtrlText(dlg.btnInclDTC, dlg.dtcToggleLabel())
		fnInvalidateRect.Call(uintptr(dlg.hwnd), 0, 0)
	}
}

func (dlg *recipesDialogState) selectRecipe(idx int) {
	if idx < 0 || idx >= len(dlg.cards) {
		return
	}
	dlg.activeIdx = idx
	dlg.selCandRow = 0
	dlg.candScroll = 0
	c := dlg.cards[idx]
	dlg.syncParamControlsForActive()
	if dlg.plans[c.ID] == nil {
		if dlg.scanning {
			dlg.statusText = tr("cs_scanning", "SCANNING...")
		} else {
			dlg.analyzeCurrent()
		}
	} else {
		p := dlg.plans[c.ID]
		dlg.statusText = fmt.Sprintf(tr("rec_found_fmt", "%s: %d candidato(s), %d DTC(s) activos asociados"),
			tr(c.TitleKey, c.TitleDefault), len(p.Candidates), len(p.RelatedDTCIdx))
	}
	setCtrlText(dlg.btnInclDTC, dlg.dtcToggleLabel())
	if dlg.hwnd != 0 {
		fnInvalidateRect.Call(uintptr(dlg.hwnd), 0, 0)
	}
}

func (dlg *recipesDialogState) analyzeCurrent() {
	if dlg == nil || dlg.activeIdx < 0 || dlg.activeIdx >= len(dlg.cards) {
		return
	}
	c := dlg.cards[dlg.activeIdx]
	param, _ := strconv.ParseFloat(strings.TrimSpace(getCtrlText(dlg.edtParam)), 64)
	p := binols.AnalizarRecetaTuning(c.ID, dlg.parent.ecu, dlg.parent.img, dlg.dtcTable, param)
	dlg.plans[c.ID] = p
	dlg.candScroll = 0
	dlg.selCandRow = 0
	if p != nil {
		dlg.statusText = fmt.Sprintf(tr("rec_found_fmt", "%s: %d candidato(s), %d DTC(s) activos asociados"),
			tr(c.TitleKey, c.TitleDefault), len(p.Candidates), len(p.RelatedDTCIdx))
	}
	setCtrlText(dlg.btnInclDTC, dlg.dtcToggleLabel())
	if dlg.hwnd != 0 {
		fnInvalidateRect.Call(uintptr(dlg.hwnd), 0, 0)
	}
}

func (dlg *recipesDialogState) visibleModRows() int {
	vis := int((dlg.modRect.Bottom - (dlg.modRect.Top + 26)) / 28)
	if vis < 1 {
		vis = 1
	}
	return vis
}

func (dlg *recipesDialogState) visibleCandRows() int {
	vis := int((dlg.listRect.Bottom - (dlg.listRect.Top + 26)) / 24)
	if vis < 1 {
		vis = 1
	}
	return vis
}

func (dlg *recipesDialogState) relayout() {
	if dlg == nil || dlg.hwnd == 0 {
		return
	}
	var rc gRect
	fnGetClientRect.Call(uintptr(dlg.hwnd), uintptr(unsafe.Pointer(&rc)))
	cw := rc.Right - rc.Left
	ch := rc.Bottom - rc.Top
	if cw < 760 || ch < 420 {
		return
	}
	const pad = int32(16)

	// Top banner row (y=10..42)
	openDtcW := int32(146)
	scanW := int32(150)
	fnMoveWindow.Call(uintptr(dlg.btnOpenDTC), uintptr(cw-pad-openDtcW), 12, uintptr(openDtcW), 28, 1)
	fnMoveWindow.Call(uintptr(dlg.btnScanAll), uintptr(cw-pad-openDtcW-8-scanW), 12, uintptr(scanW), 28, 1)
	dlg.bannerRect = gRect{Left: pad, Top: 12, Right: cw - pad - openDtcW - 8 - scanW - 10, Bottom: 40}

	// Left module panel width (268px, clamped proportionally on narrow screens)
	modW := int32(272)
	if cw < 960 {
		modW = 240
	}
	footY := ch - 44
	bodyBot := footY - 30
	if bodyBot < 260 {
		bodyBot = 260
	}
	dlg.modRect = gRect{Left: pad, Top: 50, Right: pad + modW, Bottom: bodyBot}

	// Right top toolbar (y=50..80)
	rx := dlg.modRect.Right + 12
	lblW := int32(138)
	edtW := int32(80)
	anW := int32(124)
	fnMoveWindow.Call(uintptr(dlg.lblParam), uintptr(rx), 55, uintptr(lblW), 22, 1)
	fnMoveWindow.Call(uintptr(dlg.edtParam), uintptr(rx+lblW+4), 51, uintptr(edtW), 26, 1)
	anX := rx + lblW + 4 + edtW + 8
	fnMoveWindow.Call(uintptr(dlg.btnAnalyze), uintptr(anX), 50, uintptr(anW), 28, 1)
	dtcX := anX + anW + 8
	dtcW := cw - pad - dtcX
	if dtcW < 150 {
		dtcW = 150
	}
	fnMoveWindow.Call(uintptr(dlg.btnInclDTC), uintptr(dtcX), 50, uintptr(dtcW), 28, 1)

	// Right candidate list + linked DTC strip
	dlg.dtcStripRect = gRect{Left: rx, Top: bodyBot - 30, Right: cw - pad, Bottom: bodyBot}
	dlg.listRect = gRect{Left: rx, Top: 86, Right: cw - pad, Bottom: dlg.dtcStripRect.Top - 6}

	// Footer buttons
	fnMoveWindow.Call(uintptr(dlg.btnSelAll), uintptr(pad), uintptr(footY), 96, 30, 1)
	fnMoveWindow.Call(uintptr(dlg.btnSelNone), uintptr(pad+104), uintptr(footY), 104, 30, 1)
	fnMoveWindow.Call(uintptr(dlg.btnInspect), uintptr(pad+216), uintptr(footY), 168, 30, 1)
	fnMoveWindow.Call(uintptr(dlg.btnClose), uintptr(cw-pad-114), uintptr(footY), 114, 30, 1)
	fnMoveWindow.Call(uintptr(dlg.btnApply), uintptr(cw-pad-114-8-276), uintptr(footY), 276, 30, 1)

	dlg.modScroll = clampScrollPos(dlg.modScroll, dlg.visibleModRows(), len(dlg.cards))
	totalC := 0
	if p := dlg.activePlan(); p != nil {
		totalC = len(p.Candidates)
	}
	dlg.candScroll = clampScrollPos(dlg.candScroll, dlg.visibleCandRows(), totalC)
	fnInvalidateRect.Call(uintptr(dlg.hwnd), 0, 0)
}

func (dlg *recipesDialogState) inspectSelectedCandidate() {
	p := dlg.activePlan()
	if dlg == nil || dlg.parent == nil || p == nil || len(p.Candidates) == 0 {
		return
	}
	row := dlg.selCandRow
	if row < 0 || row >= len(p.Candidates) {
		row = 0
	}
	c := p.Candidates[row]
	if c.CharIndex >= 0 && dlg.parent.ecu != nil && c.CharIndex < len(dlg.parent.ecu.Caracteristicas) {
		dlg.parent.seleccionarMapaYCeldasParaDireccion(c.Address)
		dlg.parent.seleccionarTab(0)
	} else {
		dlg.parent.irADireccionGUI(c.Address)
	}
	dlg.statusText = fmt.Sprintf("%s -> 0x%06X", c.MapName, c.Address)
	fnInvalidateRect.Call(uintptr(dlg.hwnd), 0, 0)
}

func (dlg *recipesDialogState) applySelected() {
	if dlg == nil || dlg.scanning || dlg.parent == nil || dlg.parent.img == nil {
		return
	}
	// Determinar si el usuario marcó módulos en lote o aplica el módulo activo
	var targetIDs []binols.RecipeID
	for _, c := range dlg.cards {
		if dlg.batchChecked[c.ID] {
			targetIDs = append(targetIDs, c.ID)
		}
	}
	if len(targetIDs) == 0 {
		targetIDs = []binols.RecipeID{dlg.activeCard().ID}
	}

	selMaps := 0
	dtcSet := make(map[int]bool)
	var dtcList []int
	var rows []riskyPreviewRow
	var activePlans []*binols.RecipePlan
	var opNames []string

	for _, id := range targetIDs {
		p := dlg.plans[id]
		if p == nil {
			continue
		}
		planHasSel := false
		for _, c := range p.Candidates {
			if !c.Selected {
				continue
			}
			selMaps++
			planHasSel = true
			rows = append(rows, riskyPreviewRow{
				Item:   c.MapName,
				Addr:   fmt.Sprintf("0x%06X", c.Address),
				Before: c.CurrentStats,
				After:  c.ProposedText,
				Delta:  fmt.Sprintf("[%s] %s", c.Source, c.Reason),
			})
		}
		if dlg.includeDTCs && dlg.dtcTable != nil {
			for _, idx := range p.RelatedDTCIdx {
				if !dtcSet[idx] && idx >= 0 && idx < len(dlg.dtcTable.Entries) && dlg.dtcTable.Entries[idx].Active {
					dtcSet[idx] = true
					dtcList = append(dtcList, idx)
					planHasSel = true
					e := dlg.dtcTable.Entries[idx]
					rows = append(rows, riskyPreviewRow{
						Item:   "DTC " + e.Code,
						Addr:   fmt.Sprintf("0x%06X", e.SwitchAddr),
						Before: "ON",
						After:  "OFF",
						Delta:  e.Description,
					})
				}
			}
		}
		if planHasSel {
			activePlans = append(activePlans, p)
			opNames = append(opNames, tr(p.Card.TitleKey, p.Card.TitleDefault))
		}
	}

	if selMaps == 0 && len(dtcList) == 0 {
		dlg.statusText = tr("rec_nothing_sel", "No hay candidatos ni DTCs seleccionados.")
		fnInvalidateRect.Call(uintptr(dlg.hwnd), 0, 0)
		return
	}

	opName := strings.Join(opNames, " + ")
	if len(opName) > 64 {
		opName = fmt.Sprintf("%s (+%d)", opNames[0], len(opNames)-1)
	}
	spec := riskyChangeSpec{
		OperationName:   opName,
		ImpactMaps:      selMaps,
		ImpactDTCs:      len(dtcList),
		DefaultSnapshot: true,
		Rows:            rows,
	}
	confirmed, autoSnap := dlg.parent.confirmarCambioDeRiesgoGUI(spec)
	if !confirmed {
		return
	}
	mapsMod, bytesChg, dtcsChg, cksFixed := 0, 0, 0, 0
	err := dlg.parent.ejecutarTransaccionConRollback(opName, autoSnap, func(_ func(int, string) bool) error {
		for _, p := range activePlans {
			mm, bc, e1 := binols.AplicarRecetaTuning(p, dlg.parent.img, dlg.parent.ecu)
			if e1 != nil {
				return e1
			}
			mapsMod += mm
			bytesChg += bc
		}
		if len(dtcList) > 0 {
			var e2 error
			dtcsChg, e2 = binols.DesactivarDTCs(dlg.parent.img, dlg.dtcTable, dtcList)
			if e2 != nil {
				return e2
			}
		}
		return nil
	})
	if err != nil {
		dlg.statusText = err.Error()
	} else {
		cksFixed = dlg.parent.recalcularChecksumsAntesDeGuardar()
		dlg.statusText = fmt.Sprintf(tr("rec_applied_cks_fmt", "Aplicado %s: %d mapa(s), %d B, %d DTC(s) OFF, %d checksum(s) OK."),
			opName, mapsMod, bytesChg, dtcsChg, cksFixed)
		dlg.scanAllModulesAsync(true)
	}
	fnInvalidateRect.Call(uintptr(dlg.hwnd), 0, 0)
}

func recipesDlgWndProc(hwnd syscall.Handle, msg uint32, wParam, lParam uintptr) uintptr {
	dlg := activeRecipesDlg
	if dlg == nil || dlg.hwnd != hwnd {
		r, _, _ := fnDefWindowProcW.Call(uintptr(hwnd), uintptr(msg), wParam, lParam)
		return r
	}
	g := dlg.parent
	switch msg {
	case gWMGetMinMaxInfo:
		if lParam != 0 {
			mmi := (*aiMinMaxInfo)(ptrFromLParam(lParam))
			mmi.MinTrackSize.X = 880
			mmi.MinTrackSize.Y = 480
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
			isPrimary := dis.ctlID == idRecBtnApply || dis.ctlID == idRecBtnScanAll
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
	case 0x020A: // WM_MOUSEWHEEL (context-aware: scrolls left module list or right candidate list)
		delta := int16((wParam >> 16) & 0xFFFF)
		var pt struct{ x, y int32 }
		fnGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
		fnScreenToClient.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&pt)))
		if pt.x >= dlg.modRect.Left && pt.x <= dlg.modRect.Right && pt.y >= dlg.modRect.Top && pt.y <= dlg.modRect.Bottom {
			if delta > 0 {
				dlg.modScroll -= 2
			} else {
				dlg.modScroll += 2
			}
			dlg.modScroll = clampScrollPos(dlg.modScroll, dlg.visibleModRows(), len(dlg.cards))
		} else {
			total := 0
			if p := dlg.activePlan(); p != nil {
				total = len(p.Candidates)
			}
			if delta > 0 {
				dlg.candScroll -= 3
			} else {
				dlg.candScroll += 3
			}
			dlg.candScroll = clampScrollPos(dlg.candScroll, dlg.visibleCandRows(), total)
		}
		fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
		return 0
	case gWMLButtonDown:
		x := int32(int16(lParam & 0xFFFF))
		y := int32(int16((lParam >> 16) & 0xFFFF))
		if handled, newPos := dlg.modVScroll.OnLButtonDown(hwnd, x, y); handled {
			dlg.modScroll = newPos
			fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			return 0
		}
		if handled, newPos := dlg.vScroll.OnLButtonDown(hwnd, x, y); handled {
			dlg.candScroll = newPos
			fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			return 0
		}
		// Click inside left 17-module list
		if x >= dlg.modRect.Left && x < dlg.modRect.Right-14 && y >= dlg.modRect.Top+26 && y < dlg.modRect.Bottom {
			row := dlg.modScroll + int((y-(dlg.modRect.Top+26))/28)
			if row >= 0 && row < len(dlg.cards) {
				if x <= dlg.modRect.Left+28 {
					id := dlg.cards[row].ID
					dlg.batchChecked[id] = !dlg.batchChecked[id]
				}
				dlg.selectRecipe(row)
			}
			return 0
		}
		// Click inside right candidate list
		p := dlg.activePlan()
		if p != nil && x >= dlg.listRect.Left && x < dlg.listRect.Right-14 && y >= dlg.listRect.Top+26 && y < dlg.listRect.Bottom {
			row := dlg.candScroll + int((y-(dlg.listRect.Top+26))/24)
			if row >= 0 && row < len(p.Candidates) {
				dlg.selCandRow = row
				p.Candidates[row].Selected = !p.Candidates[row].Selected
				fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			}
		}
		return 0
	case 0x0203: // WM_LBUTTONDBLCLK
		x := int32(int16(lParam & 0xFFFF))
		y := int32(int16((lParam >> 16) & 0xFFFF))
		p := dlg.activePlan()
		if p != nil && x >= dlg.listRect.Left && x < dlg.listRect.Right-14 && y >= dlg.listRect.Top+26 && y < dlg.listRect.Bottom {
			row := dlg.candScroll + int((y-(dlg.listRect.Top+26))/24)
			if row >= 0 && row < len(p.Candidates) {
				dlg.selCandRow = row
				dlg.inspectSelectedCandidate()
			}
		}
		return 0
	case gWMMouseMove:
		y := int32(int16((lParam >> 16) & 0xFFFF))
		if handled, newPos := dlg.modVScroll.OnMouseMove(y); handled && newPos != dlg.modScroll {
			dlg.modScroll = newPos
			fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			return 0
		}
		if handled, newPos := dlg.vScroll.OnMouseMove(y); handled && newPos != dlg.candScroll {
			dlg.candScroll = newPos
			fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			return 0
		}
	case gWMLButtonUp:
		if dlg.modVScroll.OnLButtonUp() || dlg.vScroll.OnLButtonUp() {
			fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			return 0
		}
	case gWMAppRecScanDone:
		dlg.onAsyncScanDone(uint64(wParam))
		return 0
	case gWMCommand:
		cid := uint32(wParam & 0xFFFF)
		switch cid {
		case idRecBtnScanAll:
			dlg.scanAllModulesAsync(false)
			return 0
		case idRecBtnOpenDTC:
			g.abrirDialogoGestorDTC()
			return 0
		case idRecBtnAnalyze:
			if !dlg.scanning {
				dlg.analyzeCurrent()
			}
			return 0
		case idRecBtnInclDTC:
			dlg.includeDTCs = !dlg.includeDTCs
			setCtrlText(dlg.btnInclDTC, dlg.dtcToggleLabel())
			fnInvalidateRect.Call(uintptr(dlg.btnInclDTC), 0, 1)
			return 0
		case idRecBtnSelAll:
			if p := dlg.activePlan(); p != nil {
				for i := range p.Candidates {
					p.Candidates[i].Selected = true
				}
				fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			}
			return 0
		case idRecBtnSelNone:
			if p := dlg.activePlan(); p != nil {
				for i := range p.Candidates {
					p.Candidates[i].Selected = false
				}
				fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			}
			return 0
		case idRecBtnInspect:
			dlg.inspectSelectedCandidate()
			return 0
		case idRecBtnApply:
			dlg.applySelected()
			return 0
		case idRecBtnClose:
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
		dlg.pendingDTC = nil
		dlg.pendingPlans = nil
		dlg.scanMu.Unlock()
		activeRecipesDlg = nil
		return 0
	}
	r, _, _ := fnDefWindowProcW.Call(uintptr(hwnd), uintptr(msg), wParam, lParam)
	return r
}

func truncFase3(s string, max int) string {
	r := []rune(s)
	if len(r) <= max || max <= 1 {
		return s
	}
	return string(r[:max-1]) + "…"
}

func (dlg *recipesDialogState) pintar(hdc syscall.Handle, cw, ch int32) {
	th := currentTheme()
	fillSolidRect(hdc, 0, 0, cw, ch, th.Bg.r, th.Bg.g, th.Bg.b)

	// 1. Top ECU Banner
	br := dlg.bannerRect
	barBg := blendRGB(th.Panel, th.Bg, 0.20)
	fillSolidRect(hdc, br.Left, br.Top, br.Right, br.Bottom, barBg.r, barBg.g, barBg.b)
	frameSolidRect(hdc, br.Left, br.Top, br.Right, br.Bottom, th.Border.r, th.Border.g, th.Border.b)
	ecuLbl := tr("rec_no_bin", "Sin binario")
	if dlg.parent.img != nil {
		if dlg.parent.perfilECU.Confianza > 0 {
			ecuLbl = dlg.parent.perfilECU.Resumen()
		} else {
			ecuLbl = fmt.Sprintf("ROM %d KB", dlg.parent.img.TotalBytes()/1024)
		}
	}
	bannerTxt := fmt.Sprintf("ECU: %s  |  %s", ecuLbl, tr("rec_3layer_badge", "A2L + Binario Estructural + Motor Neuronal v3"))
	drawTextAt(hdc, dlg.parent.fontMono, bannerTxt, br.Left+10, br.Top, br.Right-10, br.Bottom,
		th.Accent.r, th.Accent.g, th.Accent.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000|0x00000800)

	// 2. Left 17-Module Scrollable Panel
	mr := dlg.modRect
	listBg := darkenRGB(th.Bg, 0.16)
	fillSolidRect(hdc, mr.Left, mr.Top, mr.Right, mr.Bottom, listBg.r, listBg.g, listBg.b)
	frameSolidRect(hdc, mr.Left, mr.Top, mr.Right, mr.Bottom, th.Border.r, th.Border.g, th.Border.b)
	fillSolidRect(hdc, mr.Left+1, mr.Top+1, mr.Right-1, mr.Top+26, th.Panel.r, th.Panel.g, th.Panel.b)
	modHdr := fmt.Sprintf("%s (%d)", tr("rec_mod_hdr", "Módulos ECU"), len(dlg.cards))
	drawTextAt(hdc, dlg.parent.fontBold, modHdr, mr.Left+10, mr.Top+1, mr.Right-10, mr.Top+26,
		th.Text.r, th.Text.g, th.Text.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000|0x00000800)

	visMod := dlg.visibleModRows()
	modRightLim := mr.Right - 16
	for i := 0; i < visMod && dlg.modScroll+i < len(dlg.cards); i++ {
		idx := dlg.modScroll + i
		c := dlg.cards[idx]
		ry := mr.Top + 26 + int32(i)*28
		isActive := idx == dlg.activeIdx
		if isActive {
			selBg := blendRGB(th.Panel, th.Accent, 0.30)
			fillSolidRect(hdc, mr.Left+1, ry, modRightLim, ry+28, selBg.r, selBg.g, selBg.b)
			fillSolidRect(hdc, mr.Left+1, ry, mr.Left+4, ry+28, th.Accent.r, th.Accent.g, th.Accent.b)
		} else if i%2 == 1 {
			altBg := blendRGB(listBg, th.Panel, 0.22)
			fillSolidRect(hdc, mr.Left+1, ry, modRightLim, ry+28, altBg.r, altBg.g, altBg.b)
		}
		// Batch checkbox
		bChk := "[ ]"
		if dlg.batchChecked[c.ID] {
			bChk = "[x]"
		}
		drawTextAt(hdc, dlg.parent.fontMono, bChk, mr.Left+6, ry, mr.Left+32, ry+28,
			th.Muted.r, th.Muted.g, th.Muted.b, gDTLeft|gDTVCenter|gDTSingleLine)

		// Live candidate count badge (N)
		nCand := 0
		if p := dlg.plans[c.ID]; p != nil {
			nCand = len(p.Candidates)
		}
		badgeCol := th.Muted
		if nCand > 0 {
			badgeCol = rgbColor{0x34, 0xD3, 0x99}
		}
		badgeTxt := fmt.Sprintf("(%d)", nCand)
		drawTextAt(hdc, dlg.parent.fontMono, badgeTxt, modRightLim-42, ry, modRightLim-4, ry+28,
			badgeCol.r, badgeCol.g, badgeCol.b, gDTRight|gDTVCenter|gDTSingleLine)

		// Module name
		nameCol := th.Text
		if !isActive && nCand == 0 {
			nameCol = th.Muted
		}
		drawTextAt(hdc, dlg.parent.fontUI, tr(c.TitleKey, c.TitleDefault), mr.Left+36, ry, modRightLim-44, ry+28,
			nameCol.r, nameCol.g, nameCol.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000|0x00000800)
	}
	if len(dlg.cards) > visMod {
		dlg.modVScroll.Draw(hdc, mr.Right-15, mr.Top+26, mr.Right-1, mr.Bottom-1, dlg.modScroll, visMod, len(dlg.cards))
	} else {
		dlg.modVScroll.visible = false
	}

	// 3. Right Candidate List
	lr := dlg.listRect
	fillSolidRect(hdc, lr.Left, lr.Top, lr.Right, lr.Bottom, listBg.r, listBg.g, listBg.b)
	frameSolidRect(hdc, lr.Left, lr.Top, lr.Right, lr.Bottom, th.Border.r, th.Border.g, th.Border.b)

	fillSolidRect(hdc, lr.Left+1, lr.Top+1, lr.Right-1, lr.Top+26, th.Panel.r, th.Panel.g, th.Panel.b)
	drawTextAt(hdc, dlg.parent.fontMono,
		tr("rec_list_hdr", "Sel | Src    | Addr     | Map / Switch             | Dims  | Current        | Target         | Reason"),
		lr.Left+10, lr.Top+1, lr.Right-20, lr.Top+26,
		th.Muted.r, th.Muted.g, th.Muted.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000|0x00000800)

	p := dlg.activePlan()
	total := 0
	if p != nil {
		total = len(p.Candidates)
	}
	if total == 0 {
		hint := tr("rec_empty_hint", "No se hallaron candidatos en A2L, binario ni Motor Neuronal para este módulo.")
		if dlg.scanning {
			hint = tr("cs_scanning", "SCANNING...")
		}
		drawTextAt(hdc, dlg.parent.fontUI, hint, lr.Left+14, lr.Top+38, lr.Right-14, lr.Top+66,
			th.Muted.r, th.Muted.g, th.Muted.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000|0x00000800)
		dlg.vScroll.visible = false
	} else {
		vis := dlg.visibleCandRows()
		rightLim := lr.Right - 16
		for i := 0; i < vis && dlg.candScroll+i < total; i++ {
			rowIdx := dlg.candScroll + i
			c := p.Candidates[rowIdx]
			ry := lr.Top + 26 + int32(i)*24
			if rowIdx == dlg.selCandRow {
				selBg := blendRGB(th.Panel, th.Accent, 0.24)
				fillSolidRect(hdc, lr.Left+1, ry, rightLim, ry+24, selBg.r, selBg.g, selBg.b)
			} else if i%2 == 1 {
				altBg := blendRGB(listBg, th.Panel, 0.25)
				fillSolidRect(hdc, lr.Left+1, ry, rightLim, ry+24, altBg.r, altBg.g, altBg.b)
			}
			chk := "[ ]"
			col := th.Muted
			if c.Selected {
				chk = "[x]"
				col = th.Text
			}
			src := c.Source
			if src == "" {
				src = "A2L"
			}
			line := fmt.Sprintf("%s | %-6s | 0x%06X | %-21s | %-5s | %-12s | %-12s | %s",
				chk, truncFase3(src, 6), c.Address, truncFase3(c.MapName, 21), c.DimsLabel,
				truncFase3(c.CurrentStats, 12), truncFase3(c.ProposedText, 12), c.Reason)
			drawTextAt(hdc, dlg.parent.fontMono, line, lr.Left+10, ry, rightLim-4, ry+24,
				col.r, col.g, col.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000|0x00000800)
		}
		if total > vis {
			dlg.vScroll.Draw(hdc, lr.Right-15, lr.Top+26, lr.Right-1, lr.Bottom-1, dlg.candScroll, vis, total)
		} else {
			dlg.vScroll.visible = false
		}
	}

	// 4. Linked DTCs Summary Strip
	ds := dlg.dtcStripRect
	fillSolidRect(hdc, ds.Left, ds.Top, ds.Right, ds.Bottom, barBg.r, barBg.g, barBg.b)
	frameSolidRect(hdc, ds.Left, ds.Top, ds.Right, ds.Bottom, th.Border.r, th.Border.g, th.Border.b)
	dtcInfo := tr("rec_dtc_none", "DTCs vinculados activos en esta ROM: 0")
	if p != nil && len(p.RelatedDTCIdx) > 0 && dlg.dtcTable != nil {
		var codes []string
		for k, idx := range p.RelatedDTCIdx {
			if k >= 10 {
				codes = append(codes, fmt.Sprintf("+%d...", len(p.RelatedDTCIdx)-10))
				break
			}
			if idx >= 0 && idx < len(dlg.dtcTable.Entries) {
				codes = append(codes, dlg.dtcTable.Entries[idx].Code)
			}
		}
		dtcInfo = fmt.Sprintf(tr("rec_dtc_linked_fmt", "DTCs vinculados activos (%d): %s"), len(p.RelatedDTCIdx), strings.Join(codes, ", "))
	} else if c := dlg.activeCard(); len(c.RelatedDTCs) > 0 {
		lim := len(c.RelatedDTCs)
		if lim > 8 {
			lim = 8
		}
		dtcInfo = fmt.Sprintf(tr("rec_dtc_ref_fmt", "DTCs objetivo del módulo: %s"), strings.Join(c.RelatedDTCs[:lim], ", "))
	}
	drawTextAt(hdc, dlg.parent.fontMono, dtcInfo, ds.Left+10, ds.Top, ds.Right-10, ds.Bottom,
		0xFB, 0xBF, 0x24, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000|0x00000800)

	// 5. Status Line
	drawTextAt(hdc, dlg.parent.fontUI, dlg.statusText, 16, dlg.modRect.Bottom+4, cw-16, dlg.modRect.Bottom+24,
		th.Accent.r, th.Accent.g, th.Accent.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000|0x00000800)
}
