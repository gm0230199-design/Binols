//go:build windows

// Local Library Indexer, One-Permutation MinHash TwinFinder, LEGION Consensus Miner,
// and Neural Engine v3 LoRA Feeder Dialog (Fase 6 / M2) for Binols 7.2.2.
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package main

import (
	"context"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"syscall"
	"unsafe"

	"binols"
)

const (
	idMenuConsensusHub = 1650

	idConBtnScan    = 4350
	idConBtnDemo    = 4351
	idConBtnMine    = 4352
	idConBtnApply   = 4353
	idConBtnNeural  = 4354
	idConBtnClose   = 4355
	idConBtnMinDec  = 4356
	idConBtnMin50   = 4357
	idConBtnMin75   = 4358
	idConBtnMin95   = 4359
	idConBtnMinInc  = 4360
	idConBtnCluster = 4361
)

type consensusDialogState struct {
	parent *guiAppState
	hwnd   syscall.Handle

	btnScan    syscall.Handle
	btnDemo    syscall.Handle
	btnMine    syscall.Handle
	btnApply   syscall.Handle
	btnNeural  syscall.Handle
	btnClose   syscall.Handle
	btnMinDec  syscall.Handle
	btnMin50   syscall.Handle
	btnMin75   syscall.Handle
	btnMin95   syscall.Handle
	btnMinInc  syscall.Handle
	btnCluster syscall.Handle

	rectSlider   gRect
	rectTwins    gRect
	rectMaps     gRect
	rectNeural   gRect
	twinScroll   int
	twinVSB      darkVScrollBar
	mapScroll    int
	mapVSB       darkVScrollBar
	minConsensus float64
	clusterIdx   int // 0 = All, 1..N = specific cluster
	pairs        []binols.WorkshopTunePair
	twins        []binols.TwinProjectMatch
	report       binols.ConsensusMineReport
	neuralRep    binols.ConsensusNeuralFeedReport
	statusMsg    string
	demoEcu      *binols.Ecu
}

var activeConsensusDlg *consensusDialogState

func (g *guiAppState) abrirDialogoConsensoLEGION() {
	if activeConsensusDlg != nil && activeConsensusDlg.hwnd != 0 {
		fnShowWindow.Call(uintptr(activeConsensusDlg.hwnd), 9) // SW_RESTORE
		fnSetFocus.Call(uintptr(activeConsensusDlg.hwnd))
		fnInvalidateRect.Call(uintptr(activeConsensusDlg.hwnd), 0, 0)
		return
	}

	if g.catalogIndex == nil {
		g.catalogIndex = binols.LoadCatalogIndex("")
	}

	cls := utf16Ptr("BinolsConsensusDlgClass")
	hCur, _, _ := fnLoadCursorW.Call(0, gIDCArrow)
	hIconBig, hIconSm := crearIconosPikachu()
	wc := gWndClassExW{
		cbSize:        uint32(unsafe.Sizeof(gWndClassExW{})),
		lpfnWndProc:   syscall.NewCallback(consensusDlgWndProc),
		hInstance:     g.hInst,
		hIcon:         hIconBig,
		hCursor:       syscall.Handle(hCur),
		hbrBackground: g.brushBg,
		lpszClassName: cls,
		hIconSm:       hIconSm,
	}
	fnRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	dlg := &consensusDialogState{
		parent:       g,
		minConsensus: 75.0,
		clusterIdx:   0,
	}
	activeConsensusDlg = dlg

	style := uint32(gWSOverlappedWindow | gWSVisible | gWSClipChildren)
	dlgW, dlgH := ajustarTamanoVentanaCliente(1280, 680, style, 0)
	px, py := centrarVentanaSobrePadre(g.hwnd, dlgW, dlgH)

	hwnd, _, _ := fnCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(cls)),
		uintptr(unsafe.Pointer(utf16Ptr("Binols 7.3.2 — "+tr("con_dlg_title", "Local Library TwinFinder & LEGION Consensus Miner -> Neural v3")))),
		uintptr(style),
		uintptr(px), uintptr(py), uintptr(dlgW), uintptr(dlgH),
		uintptr(g.hwnd), 0, uintptr(g.hInst), 0,
	)
	if hwnd == 0 {
		activeConsensusDlg = nil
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

	dlg.btnScan = mkBtn(tr("con_scan_dir", "Scan Folder..."), idConBtnScan)
	dlg.btnDemo = mkBtn(tr("con_demo", "Workshop Demo (5)"), idConBtnDemo)
	dlg.btnMine = mkBtn(tr("con_mine", "Mine Consensus"), idConBtnMine)
	dlg.btnApply = mkBtn(tr("con_apply", "Apply Consensus (Safe)"), idConBtnApply)
	dlg.btnNeural = mkBtn(tr("con_train_nn", "Train Neural Engine (LoRA)"), idConBtnNeural)
	dlg.btnClose = mkBtn(tr("btn_close", "Close"), idConBtnClose)

	dlg.btnMinDec = mkBtn("-5%", idConBtnMinDec)
	dlg.btnMin50 = mkBtn("50%", idConBtnMin50)
	dlg.btnMin75 = mkBtn("75%", idConBtnMin75)
	dlg.btnMin95 = mkBtn("95%", idConBtnMin95)
	dlg.btnMinInc = mkBtn("+5%", idConBtnMinInc)
	dlg.btnCluster = mkBtn(tr("con_cluster_all", "Cluster: All"), idConBtnCluster)

	// Precargar demostración instantánea si no hay resultados previos para que el panel esté vivo al abrir
	dlg.loadDemoWorkshop()
	dlg.relayout()
	fnShowWindow.Call(uintptr(dlg.hwnd), gSWShow)
	fnUpdateWindow.Call(uintptr(dlg.hwnd))
}

func (dlg *consensusDialogState) loadDemoWorkshop() {
	pairs, ecuDemo, origBytes := binols.GenerateDemoWorkshopConsensus()
	dlg.pairs = pairs
	dlg.demoEcu = ecuDemo
	dlg.clusterIdx = 0

	// Construir índice MinHash temporal de los 5 proyectos gemelos para demostrar TwinFinder en vivo
	tmpIdx := &binols.LocalCatalogIndex{SchemaVersion: 1}
	for _, p := range pairs {
		tmpIdx.Entries = append(tmpIdx.Entries, binols.CatalogProjectEntry{
			Name:         p.Name,
			Kind:         "bproj",
			SizeBytes:    int64(len(p.ModBytes)),
			ECUFamily:    "Bosch MED17",
			VersionCount: 2,
			HasModDeltas: true,
			MinHash:      binols.ComputeROMMinHash(p.ModBytes),
		})
	}
	dlg.twins = tmpIdx.FindTwinProjects(origBytes, "Bosch MED17", 15.0, 20)
	dlg.mineNow()
}

func (dlg *consensusDialogState) mineNow() {
	ecu := dlg.demoEcu
	if dlg.parent != nil && dlg.parent.ecu != nil && len(dlg.parent.ecu.Caracteristicas) > 0 && dlg.demoEcu == nil {
		ecu = dlg.parent.ecu
	}
	dlg.report = binols.MineWorkshopConsensus(dlg.pairs, ecu)
	if dlg.parent != nil {
		cp := dlg.report
		dlg.parent.lastConsensus = &cp
	}
	dlg.statusMsg = fmt.Sprintf(tr("con_mined_fmt", "Mined %d project(s) -> %d cluster(s), %d consensus map(s)"),
		dlg.report.TotalProjects, len(dlg.report.Clusters), len(dlg.report.AllMaps))
	dlg.syncClusterButton()
}

func (dlg *consensusDialogState) syncClusterButton() {
	if dlg == nil || dlg.btnCluster == 0 {
		return
	}
	if dlg.clusterIdx <= 0 || dlg.clusterIdx > len(dlg.report.Clusters) {
		dlg.clusterIdx = 0
		setCtrlText(dlg.btnCluster, tr("con_cluster_all", "Cluster: All"))
		return
	}
	cl := dlg.report.Clusters[dlg.clusterIdx-1]
	setCtrlText(dlg.btnCluster, fmt.Sprintf("%s (%d)", cl.Intent, len(cl.Projects)))
}

func (dlg *consensusDialogState) filteredMaps() []binols.ConsensusMapResult {
	if dlg.clusterIdx <= 0 || dlg.clusterIdx > len(dlg.report.Clusters) {
		return dlg.report.AllMaps
	}
	return dlg.report.Clusters[dlg.clusterIdx-1].Maps
}

func (dlg *consensusDialogState) relayout() {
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

	// Fila 1 de acciones (y=10)
	x := pad
	y1 := int32(10)
	mv1 := func(bh syscall.Handle, bw int32) {
		fnMoveWindow.Call(uintptr(bh), uintptr(x), uintptr(y1), uintptr(bw), uintptr(btnH), 1)
		x += bw + gap
	}
	mv1(dlg.btnScan, 176)
	mv1(dlg.btnDemo, 200)
	mv1(dlg.btnMine, 154)
	mv1(dlg.btnApply, 256)
	mv1(dlg.btnNeural, 300)

	closeW := int32(90)
	closeX := w - pad - closeW
	if closeX < x+4 {
		closeX = x + 4
	}
	fnMoveWindow.Call(uintptr(dlg.btnClose), uintptr(closeX), uintptr(y1), uintptr(closeW), uintptr(btnH), 1)

	// Fila 2: Deslizador de consenso mínimo + selector de clúster + barra/estado (y=44)
	x2 := pad
	y2 := int32(44)
	mv2 := func(bh syscall.Handle, bw int32) {
		fnMoveWindow.Call(uintptr(bh), uintptr(x2), uintptr(y2), uintptr(bw), uintptr(btnH), 1)
		x2 += bw + gap
	}
	mv2(dlg.btnMinDec, 54)
	mv2(dlg.btnMin50, 58)
	mv2(dlg.btnMin75, 58)
	mv2(dlg.btnMin95, 58)
	mv2(dlg.btnMinInc, 54)
	mv2(dlg.btnCluster, 194)

	dlg.rectSlider = gRect{Left: x2 + 4, Top: y2, Right: w - pad, Bottom: y2 + btnH}

	// Panel inferior Neural v3 (altura 108px)
	botH := int32(108)
	midTop := int32(82)
	midBot := h - botH - pad - 6
	if midBot < midTop+140 {
		midBot = midTop + 140
	}

	leftW := int32(float64(w-pad*2-8) * 0.34)
	if leftW < 320 {
		leftW = 320
	}
	dlg.rectTwins = gRect{Left: pad, Top: midTop, Right: pad + leftW, Bottom: midBot}
	dlg.rectMaps = gRect{Left: dlg.rectTwins.Right + 8, Top: midTop, Right: w - pad, Bottom: midBot}
	dlg.rectNeural = gRect{Left: pad, Top: midBot + 8, Right: w - pad, Bottom: h - pad}
}

func (dlg *consensusDialogState) paint(hdc syscall.Handle) {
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

	// 1. Barra de consenso mínimo + estado
	rs := dlg.rectSlider
	fillSolidRect(mdc, rs.Left, rs.Top, rs.Right, rs.Bottom, th.Panel.r, th.Panel.g, th.Panel.b)
	frameSolidRect(mdc, rs.Left, rs.Top, rs.Right, rs.Bottom, th.Border.r, th.Border.g, th.Border.b)
	fillW := int32(float64(rs.Right-rs.Left-4) * (dlg.minConsensus / 100.0))
	if fillW > 2 {
		fillSolidRect(mdc, rs.Left+2, rs.Top+2, rs.Left+2+fillW, rs.Bottom-2, 0x16, 0x4E, 0x63)
	}
	slTxt := fmt.Sprintf("%s %.0f%%  |  %s", tr("con_min_lbl", "Min. Consensus:"), dlg.minConsensus, dlg.statusMsg)
	drawTextAt(mdc, dlg.parent.fontMono, slTxt, rs.Left+8, rs.Top, rs.Right-8, rs.Bottom, 0xE0, 0xF2, 0xFE, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000)

	// 2. Panel izquierdo: TwinFinder MinHash
	rt := dlg.rectTwins
	fillSolidRect(mdc, rt.Left, rt.Top, rt.Right, rt.Bottom, th.Panel.r, th.Panel.g, th.Panel.b)
	frameSolidRect(mdc, rt.Left, rt.Top, rt.Right, rt.Bottom, th.Border.r, th.Border.g, th.Border.b)
	hdrBot := rt.Top + 24
	fillSolidRect(mdc, rt.Left+1, rt.Top+1, rt.Right-1, hdrBot, 0x14, 0x22, 0x33)
	drawTextAt(mdc, dlg.parent.fontUI, fmt.Sprintf("%s (%d)", tr("con_twins_hdr", "TwinFinder MinHash Projects"), len(dlg.twins)), rt.Left+8, rt.Top, rt.Right-8, hdrBot, 0x93, 0xC5, 0xFD, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000)

	rowH := int32(25)
	listTop := hdrBot + 2
	visT := int((rt.Bottom - listTop - 2) / rowH)
	if visT < 1 {
		visT = 1
	}
	sbTW := int32(0)
	if len(dlg.twins) > visT {
		sbTW = 13
	}
	for i := 0; i < visT && dlg.twinScroll+i < len(dlg.twins); i++ {
		tw := dlg.twins[dlg.twinScroll+i]
		ry := listTop + int32(i)*rowH
		if i%2 == 1 {
			fillSolidRect(mdc, rt.Left+2, ry, rt.Right-2-sbTW, ry+rowH, th.Bg.r, th.Bg.g, th.Bg.b)
		}
		simStr := fmt.Sprintf("%5.1f%%", tw.JaccardPct)
		cr, cg, cb := uint8(0x6E), uint8(0xE7), uint8(0xB7)
		if tw.JaccardPct < 60 {
			cr, cg, cb = 0xFB, 0xBF, 0x24
		}
		drawTextAt(mdc, dlg.parent.fontMono, simStr, rt.Left+6, ry, rt.Left+66, ry+rowH, cr, cg, cb, gDTLeft|gDTVCenter|gDTSingleLine)
		drawTextAt(mdc, dlg.parent.fontUI, tw.Entry.Name, rt.Left+70, ry, rt.Right-sbTW-6, ry+rowH, th.Text.r, th.Text.g, th.Text.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000)
	}
	if sbTW > 0 {
		dlg.twinVSB.Draw(mdc, rt.Right-sbTW-1, listTop, rt.Right-2, rt.Bottom-2, dlg.twinScroll, visT, len(dlg.twins))
	} else {
		dlg.twinVSB.visible = false
	}

	// 3. Panel derecho: Tabla de Consenso LEGION
	rm := dlg.rectMaps
	fillSolidRect(mdc, rm.Left, rm.Top, rm.Right, rm.Bottom, th.Panel.r, th.Panel.g, th.Panel.b)
	frameSolidRect(mdc, rm.Left, rm.Top, rm.Right, rm.Bottom, th.Border.r, th.Border.g, th.Border.b)
	fillSolidRect(mdc, rm.Left+1, rm.Top+1, rm.Right-1, hdrBot, 0x14, 0x22, 0x33)
	drawTextAt(mdc, dlg.parent.fontMono, tr("con_maps_hdr", "Tier       | Agree | Sup | Intent  | Addr   | Mean Δ ± σ         | Map"), rm.Left+8, rm.Top, rm.Right-8, hdrBot, 0x93, 0xC5, 0xFD, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000)

	maps := dlg.filteredMaps()
	visM := int((rm.Bottom - listTop - 2) / rowH)
	if visM < 1 {
		visM = 1
	}
	sbMW := int32(0)
	if len(maps) > visM {
		sbMW = 13
	}
	for i := 0; i < visM && dlg.mapScroll+i < len(maps); i++ {
		m := maps[dlg.mapScroll+i]
		ry := listTop + int32(i)*rowH
		if i%2 == 1 {
			fillSolidRect(mdc, rm.Left+2, ry, rm.Right-2-sbMW, ry+rowH, th.Bg.r, th.Bg.g, th.Bg.b)
		}
		passes := m.AgreementPct >= dlg.minConsensus
		trR, trG, trB := th.Muted.r, th.Muted.g, th.Muted.b
		if passes {
			switch m.Tier {
			case binols.TierUnanimous:
				trR, trG, trB = 0x6E, 0xE7, 0xB7
			case binols.TierStrong:
				trR, trG, trB = 0x38, 0xBD, 0xF8
			case binols.TierMajority:
				trR, trG, trB = 0xFB, 0xBF, 0x24
			default:
				trR, trG, trB = 0xFB, 0x71, 0x85
			}
		}
		line := fmt.Sprintf("%-10s | %4.0f%% | %d/%d | %-7s | %06X | %+6.1f ± %4.1f (%+.0f%%) | %s",
			string(m.Tier), m.AgreementPct, m.SupportCount, m.TotalProjects,
			truncStrCon(m.IntentCluster, 7), m.MapAddr, m.MeanDelta, m.Sigma, m.MeanDeltaPct, m.MapName)
		drawTextAt(mdc, dlg.parent.fontMono, line, rm.Left+8, ry, rm.Right-6-sbMW, ry+rowH, trR, trG, trB, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000)
	}
	if sbMW > 0 {
		dlg.mapVSB.Draw(mdc, rm.Right-sbMW-1, listTop, rm.Right-2, rm.Bottom-2, dlg.mapScroll, visM, len(maps))
	} else {
		dlg.mapVSB.visible = false
	}

	// 4. Panel inferior: Motor Neuronal v3 LoRA Feeder
	rn := dlg.rectNeural
	fillSolidRect(mdc, rn.Left, rn.Top, rn.Right, rn.Bottom, th.Panel.r, th.Panel.g, th.Panel.b)
	frameSolidRect(mdc, rn.Left, rn.Top, rn.Right, rn.Bottom, th.Border.r, th.Border.g, th.Border.b)
	nhBot := rn.Top + 22
	fillSolidRect(mdc, rn.Left+1, rn.Top+1, rn.Right-1, nhBot, 0x1E, 0x1B, 0x3A)
	drawTextAt(mdc, dlg.parent.fontUI, tr("con_neural_hdr", "Neural Engine v3 LoRA Consensus Training (Anonymous Schema v2)"), rn.Left+8, rn.Top, rn.Right-8, nhBot, 0xC4, 0xB5, 0xFD, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000)

	nr := dlg.neuralRep
	l1 := tr("con_neural_idle", "Click 'Train Neural Engine (LoRA)' to absorb validated consensus maps (>= Min. Consensus) into your local LoRA adapter.")
	if nr.MapsFed > 0 {
		l1 = fmt.Sprintf("LoRA: %d -> %d (+%d maps fed)  |  Avg Loss: %.3f  |  Anonymous Findings queued: %d",
			nr.LoRASamplesPrev, nr.LoRASamplesNow, nr.MapsFed, nr.AvgLoss, nr.FindingsQueued)
	}
	l2 := fmt.Sprintf("Clusters: %d  |  Active threshold: >= %.0f%%  |  Catalog entries indexed: %d",
		len(dlg.report.Clusters), dlg.minConsensus, func() int {
			if dlg.parent != nil && dlg.parent.catalogIndex != nil {
				return len(dlg.parent.catalogIndex.Entries)
			}
			return 0
		}())
	drawTextAt(mdc, dlg.parent.fontMono, l1, rn.Left+10, nhBot+6, rn.Right-10, nhBot+30, 0x6E, 0xE7, 0xB7, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000)
	drawTextAt(mdc, dlg.parent.fontMono, l2, rn.Left+10, nhBot+32, rn.Right-10, nhBot+56, 0x93, 0xC5, 0xFD, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000)

	fnBitBlt.Call(uintptr(hdc), 0, 0, uintptr(w), uintptr(h), memDC, 0, 0, gSRCCOPY)
	fnSelectObject.Call(memDC, oldBmp)
	fnDeleteObject.Call(memBmp)
	fnDeleteDC.Call(memDC)
}

func (dlg *consensusDialogState) handleCommand(id int) {
	g := dlg.parent
	if g == nil {
		return
	}
	switch id {
	case idConBtnScan:
		flt := utf16Ptr("Projects (*.bproj;*.ols;*.bin)\x00*.bproj;*.ols;*.olsx;*.bin\x00All Files (*.*)\x00*.*\x00\x00")
		if p, ok := dialogAbrirArchivo(dlg.hwnd, tr("con_scan_dir", "Scan Folder..."), flt); ok && p != "" {
			dir := filepath.Dir(p)
			if g.catalogIndex == nil {
				g.catalogIndex = binols.LoadCatalogIndex("")
			}
			added, upd, err := g.catalogIndex.ScanLocalDirectory(context.Background(), dir, 300)
			if err == nil {
				_ = g.catalogIndex.Save("")
				dlg.statusMsg = fmt.Sprintf(tr("con_scan_done", "Indexed %s (+%d new, %d upd, total %d)"), filepath.Base(dir), added, upd, len(g.catalogIndex.Entries))
				if g.img != nil && len(g.img.Segmentos) > 0 {
					dlg.twins = g.catalogIndex.FindTwinProjects(g.img.Segmentos[0].Bytes, g.perfilECU.Resumen(), 15.0, 40)
				}
				// Cargar pares .bproj del directorio escaneado para minería real
				var pairs []binols.WorkshopTunePair
				for _, e := range g.catalogIndex.Entries {
					if e.Kind == "bproj" && e.HasModDeltas {
						if prj, errP := binols.CargarProyectoBProj(e.Path); errP == nil && prj != nil && len(prj.Versions) > 1 {
							lastV := prj.Versions[len(prj.Versions)-1]
							modB := append([]byte(nil), prj.OrigBytes...)
							for _, d := range lastV.Deltas {
								off := int(d.Addr - prj.BaseAddr)
								if off >= 0 && off+len(d.Data) <= len(modB) {
									copy(modB[off:], d.Data)
								}
							}
							pairs = append(pairs, binols.WorkshopTunePair{
								Name:      e.Name,
								IntentHint: lastV.Name,
								OrigBytes: prj.OrigBytes,
								ModBytes:  modB,
								BaseAddr:  prj.BaseAddr,
							})
						}
					}
				}
				if len(pairs) > 0 {
					dlg.pairs = pairs
					dlg.demoEcu = nil
					dlg.mineNow()
				}
			} else {
				dlg.statusMsg = err.Error()
			}
			fnInvalidateRect.Call(uintptr(dlg.hwnd), 0, 0)
		}
	case idConBtnDemo:
		dlg.loadDemoWorkshop()
		fnInvalidateRect.Call(uintptr(dlg.hwnd), 0, 0)
	case idConBtnMine:
		dlg.mineNow()
		fnInvalidateRect.Call(uintptr(dlg.hwnd), 0, 0)
	case idConBtnApply:
		if g.img == nil {
			dlg.statusMsg = tr("st_open_bin_first", "Open a main binary (Ctrl+B) first.")
			fnInvalidateRect.Call(uintptr(dlg.hwnd), 0, 0)
			return
		}
		maps := dlg.filteredMaps()
		eligible := 0
		for _, m := range maps {
			if m.AgreementPct >= dlg.minConsensus {
				eligible++
			}
		}
		if eligible == 0 {
			dlg.statusMsg = tr("con_none_eligible", "No consensus maps meet the minimum threshold.")
			fnInvalidateRect.Call(uintptr(dlg.hwnd), 0, 0)
			return
		}
		// Seguridad: RiskyChangeDialog + snapshot automático si afecta muchos mapas
		if eligible > 50 {
			spec := riskyChangeSpec{
				OperationName:   fmt.Sprintf("LEGION Consensus (>= %.0f%%)", dlg.minConsensus),
				ImpactMaps:      eligible,
				DefaultSnapshot: true,
			}
			confirmed, _ := g.confirmarCambioDeRiesgoGUI(spec)
			if !confirmed {
				return
			}
		}
		am, ac, _, err := binols.ApplyConsensusToROM(g.img, maps, dlg.minConsensus)
		if err != nil {
			dlg.statusMsg = err.Error()
		} else {
			g.dirty = true
			dlg.statusMsg = fmt.Sprintf(tr("con_applied_fmt", "Applied consensus: %d map(s), %d cell(s) updated"), am, ac)
			g.actualizarTituloYEstado(dlg.statusMsg)
			g.mostrarSeleccion()
			g.notificarVistasFlotantes()
		}
		fnInvalidateRect.Call(uintptr(dlg.hwnd), 0, 0)
	case idConBtnNeural:
		eng := g.obtenerNeuralEngine()
		ecuUse := g.ecu
		if ecuUse == nil {
			ecuUse = dlg.demoEcu
		}
		nr := binols.FeedConsensusIntoNeuralEngine(eng, dlg.report, g.img, ecuUse, g.perfilECU, dlg.minConsensus)
		dlg.neuralRep = nr
		dlg.statusMsg = nr.SummaryLine
		if nr.SamplesAbsorbed > 0 && eng != nil {
			go func(e *binols.NeuralEngine) {
				_ = e.SaveLocalAdapter("")
				_ = binols.SavePendingFindings("", e.PendingFindings())
			}(eng)
		}
		g.actualizarTituloYEstado(nr.SummaryLine)
		fnInvalidateRect.Call(uintptr(dlg.hwnd), 0, 0)
	case idConBtnMinDec:
		dlg.minConsensus = math.Max(10, dlg.minConsensus-5)
		fnInvalidateRect.Call(uintptr(dlg.hwnd), 0, 0)
	case idConBtnMin50:
		dlg.minConsensus = 50
		fnInvalidateRect.Call(uintptr(dlg.hwnd), 0, 0)
	case idConBtnMin75:
		dlg.minConsensus = 75
		fnInvalidateRect.Call(uintptr(dlg.hwnd), 0, 0)
	case idConBtnMin95:
		dlg.minConsensus = 95
		fnInvalidateRect.Call(uintptr(dlg.hwnd), 0, 0)
	case idConBtnMinInc:
		dlg.minConsensus = math.Min(100, dlg.minConsensus+5)
		fnInvalidateRect.Call(uintptr(dlg.hwnd), 0, 0)
	case idConBtnCluster:
		if len(dlg.report.Clusters) > 0 {
			dlg.clusterIdx = (dlg.clusterIdx + 1) % (len(dlg.report.Clusters) + 1)
			dlg.syncClusterButton()
			dlg.mapScroll = 0
			fnInvalidateRect.Call(uintptr(dlg.hwnd), 0, 0)
		}
	case idConBtnClose:
		fnDestroyWindow.Call(uintptr(dlg.hwnd))
	}
}

func consensusDlgWndProc(hwnd, msg, wp, lp uintptr) uintptr {
	dlg := activeConsensusDlg
	if dlg == nil {
		r, _, _ := fnDefWindowProcW.Call(hwnd, msg, wp, lp)
		return r
	}
	switch msg {
	case gWMGetMinMaxInfo:
		if lp != 0 {
			mmi := (*aiMinMaxInfo)(ptrFromLParam(lp))
			mmi.MinTrackSize.X = 1248
			mmi.MinTrackSize.Y = 560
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
				accent := dis.ctlID == idConBtnNeural || dis.ctlID == idConBtnApply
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
		// Clic directo en la barra deslizadora para fijar umbral de consenso (10%..100%)
		if mx >= dlg.rectSlider.Left && mx <= dlg.rectSlider.Right && my >= dlg.rectSlider.Top && my <= dlg.rectSlider.Bottom {
			frac := float64(mx-dlg.rectSlider.Left) / float64(maxIntDL(1, int(dlg.rectSlider.Right-dlg.rectSlider.Left)))
			pct := math.Round((frac*100.0)/5.0) * 5.0
			if pct < 10 {
				pct = 10
			} else if pct > 100 {
				pct = 100
			}
			dlg.minConsensus = pct
			fnInvalidateRect.Call(hwnd, 0, 0)
			return 0
		}
		if dlg.twinVSB.visible {
			if handled, pos := dlg.twinVSB.OnLButtonDown(syscall.Handle(hwnd), mx, my); handled {
				dlg.twinScroll = pos
				fnInvalidateRect.Call(hwnd, 0, 0)
				return 0
			}
		}
		if dlg.mapVSB.visible {
			if handled, pos := dlg.mapVSB.OnLButtonDown(syscall.Handle(hwnd), mx, my); handled {
				dlg.mapScroll = pos
				fnInvalidateRect.Call(hwnd, 0, 0)
				return 0
			}
		}
	case gWMMouseMove:
		my := int32(int16((lp >> 16) & 0xFFFF))
		if dlg.twinVSB.dragging {
			if ok, pos := dlg.twinVSB.OnMouseMove(my); ok {
				dlg.twinScroll = pos
				fnInvalidateRect.Call(hwnd, 0, 0)
			}
			return 0
		}
		if dlg.mapVSB.dragging {
			if ok, pos := dlg.mapVSB.OnMouseMove(my); ok {
				dlg.mapScroll = pos
				fnInvalidateRect.Call(hwnd, 0, 0)
			}
			return 0
		}
	case gWMLButtonUp:
		if dlg.twinVSB.dragging {
			dlg.twinVSB.OnLButtonUp()
		}
		if dlg.mapVSB.dragging {
			dlg.mapVSB.OnLButtonUp()
		}
	case gWMKeyDown:
		if wp == 0x1B {
			fnDestroyWindow.Call(hwnd)
			return 0
		}
	case gWMClose:
		fnDestroyWindow.Call(hwnd)
		return 0
	case gWMDestroy:
		if activeConsensusDlg == dlg {
			activeConsensusDlg = nil
		}
		return 0
	}
	r, _, _ := fnDefWindowProcW.Call(hwnd, msg, wp, lp)
	return r
}

func truncStrCon(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max])
}

var _ = os.Stat
