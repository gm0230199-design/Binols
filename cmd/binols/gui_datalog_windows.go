//go:build windows

// Interactive Dark Native Datalog Viewer, PullDetector Table, 2-Log Overlay Comparator,
// Live Cell Tracing 2D/3D Controller, and Neural Engine v3 Telemetry Absorption UI (Fase 5 / N2)
// for Binols 7.2.2.
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package main

import (
	"fmt"
	"math"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"

	"binols"
)

const (
	idMenuDatalogViewer   = 1640
	idMenuCellTraceToggle = 1641

	idDLBtnOpen1   = 4310
	idDLBtnOpen2   = 4311
	idDLBtnDemo    = 4312
	idDLBtnPlay    = 4313
	idDLBtnPrev    = 4314
	idDLBtnNext    = 4315
	idDLBtnZoomIn  = 4316
	idDLBtnZoomOut = 4317
	idDLBtnReset   = 4318
	idDLBtnClose   = 4319
	idDLBtnTrace   = 4320
	idDLBtnDyno    = 4321
	idDLBtnNeural  = 4322
	idDLBtnSidecar = 4323

	dlPlayTimerID = 5501
	dlPlayTickMs  = 45
)

type datalogDialogState struct {
	parent *guiAppState
	hwnd   syscall.Handle

	// Botones fila 1
	btnOpen1   syscall.Handle
	btnOpen2   syscall.Handle
	btnDemo    syscall.Handle
	btnPlay    syscall.Handle
	btnPrev    syscall.Handle
	btnNext    syscall.Handle
	btnZoomIn  syscall.Handle
	btnZoomOut syscall.Handle
	btnReset   syscall.Handle
	btnClose   syscall.Handle

	// Botones fila 2
	btnTrace   syscall.Handle
	btnDyno    syscall.Handle
	btnNeural  syscall.Handle
	btnSidecar syscall.Handle

	// Regiones pintadas a medida
	rectStatus   gRect
	rectChannels gRect
	rectChart    gRect
	rectPulls    gRect
	rectNeural   gRect

	// Scrollbars oscuras
	chanScroll int
	chanVSB    darkVScrollBar
	pullScroll int
	pullVSB    darkVScrollBar
	riskScroll int

	// Estado interactivo de la gráfica
	chartBuf    chart2DBuffer
	playing     bool
	dragScrub   bool
	dragPan     bool
	panStartX   int32
	panStartRow int
	panEndRow   int
	selPullIdx  int // -1 = todo el log
	statusMsg   string
}

var activeDatalogDlg *datalogDialogState

// refrescarLiveCellTracing sincroniza el cursor del datalog con Tabla 2D, Gráfica 2D, Vista 3D y vistas flotantes.
func (g *guiAppState) refrescarLiveCellTracing() {
	if g == nil {
		return
	}
	if g.canvas != 0 {
		fnInvalidateRect.Call(uintptr(g.canvas), 0, 0)
	}
	g.notificarVistasFlotantes()
}

// obtenerOverlayCellTracing calcula el overlay de Live Cell Tracing para el mapa activo d cuando está activado.
func (g *guiAppState) obtenerOverlayCellTracing(d *mapGridData) *binols.MapTraceOverlay {
	if g == nil || !g.datalogTraceOn || g.datalogPrimary == nil || d == nil || d.filas <= 0 || d.cols <= 0 {
		return nil
	}
	startRow := g.datalogViewStart
	endRow := g.datalogViewEnd
	if endRow <= startRow || endRow >= g.datalogPrimary.SampleCount {
		startRow = 0
		endRow = g.datalogPrimary.SampleCount - 1
	}
	return binols.BuildMapTraceOverlay(
		g.datalogPrimary,
		d.filas,
		d.cols,
		d.axisX,
		d.axisY,
		d.axisXLabel,
		d.axisYLabel,
		startRow,
		endRow,
		g.datalogCursorRow,
	)
}

// abrirDialogoDatalogViewer abre (o trae al frente) el visor nativo oscuro de Datalogs & Live Cell Tracing.
func (g *guiAppState) abrirDialogoDatalogViewer(initialLogPath string) {
	if initialLogPath != "" {
		g.cargarDatalogEnVisor(initialLogPath, false)
	} else if g.datalogPrimary == nil {
		// Buscar sidecars junto al binario/proyecto actual antes de caer al log demo
		basePath := g.binPath
		if basePath == "" {
			basePath = g.projPath
		}
		if sidecars := binols.DiscoverDatalogSidecars(basePath); len(sidecars) > 0 {
			g.cargarDatalogEnVisor(sidecars[0], false)
		} else {
			g.cargarDemoDatalogs()
		}
	}

	if activeDatalogDlg != nil && activeDatalogDlg.hwnd != 0 {
		activeDatalogDlg.syncButtons()
		fnShowWindow.Call(uintptr(activeDatalogDlg.hwnd), 9) // SW_RESTORE
		fnSetFocus.Call(uintptr(activeDatalogDlg.hwnd))
		fnInvalidateRect.Call(uintptr(activeDatalogDlg.hwnd), 0, 0)
		return
	}

	cls := utf16Ptr("BinolsDatalogDlgClass")
	hCur, _, _ := fnLoadCursorW.Call(0, gIDCArrow)
	hIconBig, hIconSm := crearIconosPikachu()
	wc := gWndClassExW{
		cbSize:        uint32(unsafe.Sizeof(gWndClassExW{})),
		lpfnWndProc:   syscall.NewCallback(datalogDlgWndProc),
		hInstance:     g.hInst,
		hIcon:         hIconBig,
		hCursor:       syscall.Handle(hCur),
		hbrBackground: g.brushBg,
		lpszClassName: cls,
		hIconSm:       hIconSm,
	}
	fnRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	dlg := &datalogDialogState{
		parent:     g,
		selPullIdx: -1,
	}
	activeDatalogDlg = dlg

	style := uint32(gWSOverlappedWindow | gWSVisible | gWSClipChildren)
	dlgW, dlgH := ajustarTamanoVentanaCliente(1220, 700, style, 0)
	px, py := centrarVentanaSobrePadre(g.hwnd, dlgW, dlgH)

	hwnd, _, _ := fnCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(cls)),
		uintptr(unsafe.Pointer(utf16Ptr("Binols 7.3.2 — "+tr("dl_dlg_title", "Datalog Viewer, PullDetector & Live Cell Tracing 2D/3D")))),
		uintptr(style),
		uintptr(px), uintptr(py), uintptr(dlgW), uintptr(dlgH),
		uintptr(g.hwnd), 0, uintptr(g.hInst), 0,
	)
	if hwnd == 0 {
		activeDatalogDlg = nil
		return
	}
	dlg.hwnd = syscall.Handle(hwnd)
	activarBarraTituloOscura(dlg.hwnd)
	aplicarIconoVentanaPikachu(dlg.hwnd, hIconBig, hIconSm)
	activarDragAndDrop(hwnd)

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

	dlg.btnOpen1 = mkBtn(tr("dl_open_1", "Open Log 1..."), idDLBtnOpen1)
	dlg.btnOpen2 = mkBtn(tr("dl_open_2", "Compare Log 2..."), idDLBtnOpen2)
	dlg.btnDemo = mkBtn(tr("dl_demo", "Demo (2 Logs)"), idDLBtnDemo)
	dlg.btnPlay = mkBtn(tr("dl_play", "Play"), idDLBtnPlay)
	dlg.btnPrev = mkBtn("<<", idDLBtnPrev)
	dlg.btnNext = mkBtn(">>", idDLBtnNext)
	dlg.btnZoomIn = mkBtn(tr("dl_zoom_in", "Zoom +"), idDLBtnZoomIn)
	dlg.btnZoomOut = mkBtn(tr("dl_zoom_out", "Zoom -"), idDLBtnZoomOut)
	dlg.btnReset = mkBtn(tr("dl_reset", "All"), idDLBtnReset)
	dlg.btnClose = mkBtn(tr("btn_close", "Close"), idDLBtnClose)

	dlg.btnTrace = mkBtn(tr("dl_trace_on", "Cell Tracing 2D/3D: ON"), idDLBtnTrace)
	dlg.btnDyno = mkBtn(tr("dl_save_dyno", "Save Pull -> DynoLog"), idDLBtnDyno)
	dlg.btnNeural = mkBtn(tr("dl_absorb_nn", "Absorb -> Neural Engine"), idDLBtnNeural)
	dlg.btnSidecar = mkBtn(tr("dl_sidecars", "Auto-Sidecars"), idDLBtnSidecar)

	// Absorción automática inicial para que el Motor Neuronal ya disponga de evidencia real
	if g.datalogPrimary != nil && g.datalogLastNeural.SamplesAbsorbed == 0 {
		g.absorberDatalogEnMotorNeuronal(true)
	}

	dlg.syncButtons()
	dlg.relayout()
	fnShowWindow.Call(uintptr(dlg.hwnd), gSWShow)
	fnUpdateWindow.Call(uintptr(dlg.hwnd))
	g.refrescarLiveCellTracing()
}

func (g *guiAppState) cargarDatalogEnVisor(path string, isCompare bool) {
	dl, err := binols.ParseDatalogFile(path)
	if err != nil {
		if activeDatalogDlg != nil {
			activeDatalogDlg.statusMsg = fmt.Sprintf(tr("dl_err_parse", "Error loading log: %v"), err)
		}
		g.actualizarTituloYEstado(fmt.Sprintf(tr("dl_err_parse", "Error loading log: %v"), err))
		return
	}
	if isCompare {
		g.datalogCompare = dl
	} else {
		g.datalogPrimary = dl
		g.datalogViewStart = 0
		g.datalogViewEnd = dl.SampleCount - 1
		g.datalogCursorRow = 0
		if len(dl.Pulls) > 0 {
			g.datalogCursorRow = dl.Pulls[0].StartRow
		}
		g.datalogTraceOn = true
		g.absorberDatalogEnMotorNeuronal(true)
	}
	if activeDatalogDlg != nil {
		activeDatalogDlg.selPullIdx = -1
		activeDatalogDlg.syncButtons()
		fnInvalidateRect.Call(uintptr(activeDatalogDlg.hwnd), 0, 0)
	}
	g.refrescarLiveCellTracing()
}

func (g *guiAppState) cargarDemoDatalogs() {
	g.datalogPrimary = binols.GenerateDemoDatalog(true)
	g.datalogCompare = binols.GenerateDemoDatalog(false)
	g.datalogViewStart = 0
	g.datalogViewEnd = g.datalogPrimary.SampleCount - 1
	g.datalogCursorRow = 50
	if len(g.datalogPrimary.Pulls) > 0 {
		// Posicionar cursor cerca del pico de boost/knock de Pull #1 para ver Cell Tracing inmediato
		p := g.datalogPrimary.Pulls[0]
		g.datalogCursorRow = p.StartRow + (p.EndRow-p.StartRow)*2/3
	}
	g.datalogTraceOn = true
	g.absorberDatalogEnMotorNeuronal(true)
}

func (g *guiAppState) absorberDatalogEnMotorNeuronal(silent bool) binols.NeuralTelemetryReport {
	if g == nil || g.datalogPrimary == nil {
		return binols.NeuralTelemetryReport{}
	}
	eng := g.obtenerNeuralEngine()
	rep := binols.IngestDatalogIntoNeuralEngine(eng, g.datalogPrimary, g.img, g.ecu, g.perfilECU, 24)
	g.datalogLastNeural = rep
	if rep.SamplesAbsorbed > 0 && eng != nil {
		go func(e *binols.NeuralEngine) {
			_ = e.SaveLocalAdapter("")
			_ = binols.SavePendingFindings("", e.PendingFindings())
		}(eng)
	}
	if !silent {
		g.actualizarTituloYEstado(rep.SummaryLine)
	}
	return rep
}

func (dlg *datalogDialogState) syncButtons() {
	if dlg == nil || dlg.hwnd == 0 {
		return
	}
	if dlg.playing {
		setCtrlText(dlg.btnPlay, tr("dl_pause", "Pause"))
	} else {
		setCtrlText(dlg.btnPlay, tr("dl_play", "Play"))
	}
	if dlg.parent != nil && dlg.parent.datalogTraceOn {
		setCtrlText(dlg.btnTrace, tr("dl_trace_on", "Cell Tracing 2D/3D: ON"))
	} else {
		setCtrlText(dlg.btnTrace, tr("dl_trace_off", "Cell Tracing 2D/3D: OFF"))
	}
}

func (dlg *datalogDialogState) relayout() {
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

	// Fila 1 de botones (y=10)
	x := pad
	y1 := int32(10)
	moveBtn := func(bh syscall.Handle, bw int32) {
		fnMoveWindow.Call(uintptr(bh), uintptr(x), uintptr(y1), uintptr(bw), uintptr(btnH), 1)
		x += bw + gap
	}
	moveBtn(dlg.btnOpen1, 132)
	moveBtn(dlg.btnOpen2, 174)
	moveBtn(dlg.btnDemo, 136)
	moveBtn(dlg.btnPlay, 116)
	moveBtn(dlg.btnPrev, 40)
	moveBtn(dlg.btnNext, 40)
	moveBtn(dlg.btnZoomIn, 80)
	moveBtn(dlg.btnZoomOut, 80)
	moveBtn(dlg.btnReset, 68)

	closeW := int32(90)
	closeX := w - pad - closeW
	if closeX < x+4 {
		closeX = x + 4
	}
	fnMoveWindow.Call(uintptr(dlg.btnClose), uintptr(closeX), uintptr(y1), uintptr(closeW), uintptr(btnH), 1)

	// Fila 2 de botones (y=44)
	x2 := pad
	y2 := int32(44)
	moveBtn2 := func(bh syscall.Handle, bw int32) {
		fnMoveWindow.Call(uintptr(bh), uintptr(x2), uintptr(y2), uintptr(bw), uintptr(btnH), 1)
		x2 += bw + 8
	}
	moveBtn2(dlg.btnTrace, 218)
	moveBtn2(dlg.btnDyno, 206)
	moveBtn2(dlg.btnNeural, 262)
	moveBtn2(dlg.btnSidecar, 136)

	dlg.rectStatus = gRect{Left: x2 + 4, Top: y2, Right: w - pad, Bottom: y2 + btnH}

	// Área central (y=82 .. h-176) y área inferior (164px)
	botH := int32(166)
	if h < 540 {
		botH = 136
	}
	midTop := int32(82)
	midBot := h - botH - pad
	if midBot < midTop+140 {
		midBot = midTop + 140
	}

	leftW := int32(272)
	if w < 1040 {
		leftW = 240
	}
	dlg.rectChannels = gRect{Left: pad, Top: midTop, Right: pad + leftW, Bottom: midBot}
	dlg.rectChart = gRect{Left: dlg.rectChannels.Right + 8, Top: midTop, Right: w - pad, Bottom: midBot}

	botTop := midBot + 8
	botBot := h - pad
	pullW := int32(float64(w-pad*2-8) * 0.66)
	if pullW < 520 {
		pullW = 520
	}
	if pullW > w-pad*2-240 {
		pullW = w - pad*2 - 240
	}
	dlg.rectPulls = gRect{Left: pad, Top: botTop, Right: pad + pullW, Bottom: botBot}
	dlg.rectNeural = gRect{Left: dlg.rectPulls.Right + 8, Top: botTop, Right: w - pad, Bottom: botBot}
}

func (dlg *datalogDialogState) setCursor(row int) {
	g := dlg.parent
	if g == nil || g.datalogPrimary == nil || g.datalogPrimary.SampleCount == 0 {
		return
	}
	if row < 0 {
		row = 0
	}
	if row >= g.datalogPrimary.SampleCount {
		row = g.datalogPrimary.SampleCount - 1
	}
	g.datalogCursorRow = row
	// Mantener cursor dentro de la ventana visible si estamos reproduciendo
	if row < g.datalogViewStart || row > g.datalogViewEnd {
		span := g.datalogViewEnd - g.datalogViewStart
		if span < 10 {
			span = g.datalogPrimary.SampleCount - 1
		}
		g.datalogViewStart = row - span/4
		if g.datalogViewStart < 0 {
			g.datalogViewStart = 0
		}
		g.datalogViewEnd = g.datalogViewStart + span
		if g.datalogViewEnd >= g.datalogPrimary.SampleCount {
			g.datalogViewEnd = g.datalogPrimary.SampleCount - 1
		}
	}
	fnInvalidateRect.Call(uintptr(dlg.hwnd), 0, 0)
	g.refrescarLiveCellTracing()
}

func (dlg *datalogDialogState) zoomChart(factor float64) {
	g := dlg.parent
	if g == nil || g.datalogPrimary == nil || g.datalogPrimary.SampleCount < 4 {
		return
	}
	n := g.datalogPrimary.SampleCount
	curSpan := g.datalogViewEnd - g.datalogViewStart + 1
	if curSpan <= 0 {
		curSpan = n
	}
	newSpan := int(math.Round(float64(curSpan) * factor))
	if newSpan < 16 {
		newSpan = 16
	}
	if newSpan > n {
		newSpan = n
	}
	center := g.datalogCursorRow
	if center < g.datalogViewStart || center > g.datalogViewEnd {
		center = (g.datalogViewStart + g.datalogViewEnd) / 2
	}
	s := center - newSpan/2
	if s < 0 {
		s = 0
	}
	e := s + newSpan - 1
	if e >= n {
		e = n - 1
		s = e - newSpan + 1
		if s < 0 {
			s = 0
		}
	}
	g.datalogViewStart = s
	g.datalogViewEnd = e
	fnInvalidateRect.Call(uintptr(dlg.hwnd), 0, 0)
	g.refrescarLiveCellTracing()
}

func (dlg *datalogDialogState) togglePlay() {
	if dlg == nil || dlg.hwnd == 0 {
		return
	}
	dlg.playing = !dlg.playing
	if dlg.playing {
		fnSetTimer.Call(uintptr(dlg.hwnd), dlPlayTimerID, dlPlayTickMs, 0)
	} else {
		fnKillTimer.Call(uintptr(dlg.hwnd), dlPlayTimerID)
	}
	dlg.syncButtons()
	fnInvalidateRect.Call(uintptr(dlg.hwnd), 0, 0)
}

func (dlg *datalogDialogState) paint(hdc syscall.Handle) {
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

	// Chip de estado en fila 2
	dlg.paintStatusChip(mdc, th)
	// Panel izquierdo: árbol de canales
	dlg.paintChannelTree(mdc, th)
	// Panel central: gráfica multi-serie AA
	dlg.paintMultiSeriesChart(mdc, th)
	// Panel inferior izquierdo: tabla PullDetector
	dlg.paintPullsTable(mdc, th)
	// Panel inferior derecho: Motor Neuronal v3 + celdas de riesgo
	dlg.paintNeuralPanel(mdc, th)

	fnBitBlt.Call(uintptr(hdc), 0, 0, uintptr(w), uintptr(h), memDC, 0, 0, gSRCCOPY)
	fnSelectObject.Call(memDC, oldBmp)
	fnDeleteObject.Call(memBmp)
	fnDeleteDC.Call(memDC)
}

func (dlg *datalogDialogState) paintStatusChip(hdc syscall.Handle, th guiTheme) {
	r := dlg.rectStatus
	if r.Right-r.Left < 80 {
		return
	}
	fillSolidRect(hdc, r.Left, r.Top, r.Right, r.Bottom, th.Panel.r, th.Panel.g, th.Panel.b)
	frameSolidRect(hdc, r.Left, r.Top, r.Right, r.Bottom, th.Border.r, th.Border.g, th.Border.b)

	g := dlg.parent
	txt := tr("dl_no_log", "No datalog loaded — open a CSV/Log or click Demo")
	if g != nil && g.datalogPrimary != nil {
		dl := g.datalogPrimary
		tCur := 0.0
		if g.datalogCursorRow >= 0 && g.datalogCursorRow < len(dl.TimeSec) {
			tCur = dl.TimeSec[g.datalogCursorRow]
		}
		txt = fmt.Sprintf("%s [%s] | %d pts (%.0f Hz) | t=%.2fs | Pulls:%d",
			dl.Name, string(dl.Format), dl.SampleCount, dl.SampleRateHz, tCur, len(dl.Pulls))
		if g.datalogCompare != nil {
			txt += " | vs " + g.datalogCompare.Name
		}
	}
	if dlg.statusMsg != "" {
		txt = dlg.statusMsg
	}
	drawTextAt(hdc, g.fontMono, txt, r.Left+8, r.Top, r.Right-8, r.Bottom, th.Text.r, th.Text.g, th.Text.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000)
}

func (dlg *datalogDialogState) paintChannelTree(hdc syscall.Handle, th guiTheme) {
	r := dlg.rectChannels
	fillSolidRect(hdc, r.Left, r.Top, r.Right, r.Bottom, th.Panel.r, th.Panel.g, th.Panel.b)
	frameSolidRect(hdc, r.Left, r.Top, r.Right, r.Bottom, th.Border.r, th.Border.g, th.Border.b)

	hdrBot := r.Top + 24
	fillSolidRect(hdc, r.Left+1, r.Top+1, r.Right-1, hdrBot, th.Accent.r/4+12, th.Accent.g/4+14, th.Accent.b/4+20)
	drawTextAt(hdc, dlg.parent.fontUI, tr("dl_channels_hdr", "Channels (Click to toggle)"), r.Left+8, r.Top, r.Right-8, hdrBot, th.Text.r, th.Text.g, th.Text.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000)

	g := dlg.parent
	if g == nil || g.datalogPrimary == nil {
		return
	}
	dl := g.datalogPrimary
	rowH := int32(23)
	listTop := hdrBot + 2
	listH := r.Bottom - listTop - 2
	visRows := int(listH / rowH)
	if visRows < 1 {
		visRows = 1
	}
	maxScroll := len(dl.Channels) - visRows
	if maxScroll < 0 {
		maxScroll = 0
	}
	if dlg.chanScroll > maxScroll {
		dlg.chanScroll = maxScroll
	}
	if dlg.chanScroll < 0 {
		dlg.chanScroll = 0
	}

	sbW := int32(0)
	if len(dl.Channels) > visRows {
		sbW = 13
	}
	curRow := g.datalogCursorRow
	if curRow < 0 || curRow >= dl.SampleCount {
		curRow = 0
	}

	for i := 0; i < visRows && dlg.chanScroll+i < len(dl.Channels); i++ {
		idx := dlg.chanScroll + i
		ch := dl.Channels[idx]
		ry := listTop + int32(i)*rowH
		if i%2 == 1 {
			fillSolidRect(hdc, r.Left+2, ry, r.Right-2-sbW, ry+rowH, th.Bg.r, th.Bg.g, th.Bg.b)
		}

		cr, cg, cb := ch.Canonical.ChannelColorRGB(idx)
		// Checkbox
		bx := r.Left + 7
		by := ry + 5
		frameSolidRect(hdc, bx, by, bx+12, by+12, cr, cg, cb)
		if ch.Visible {
			fillSolidRect(hdc, bx+2, by+2, bx+10, by+10, cr, cg, cb)
		}

		valStr := ""
		if curRow < len(ch.Values) {
			v := ch.Values[curRow]
			if math.Abs(v) >= 100 {
				valStr = fmt.Sprintf("%.0f %s", v, ch.Unit)
			} else if math.Abs(v) >= 10 {
				valStr = fmt.Sprintf("%.1f %s", v, ch.Unit)
			} else {
				valStr = fmt.Sprintf("%.2f %s", v, ch.Unit)
			}
		}
		nameX := bx + 18
		valW := int32(84)
		nameR := r.Right - sbW - valW - 6
		if nameR < nameX+40 {
			nameR = nameX + 40
		}
		trR, trG, trB := th.Text.r, th.Text.g, th.Text.b
		if !ch.Visible {
			trR, trG, trB = th.Muted.r, th.Muted.g, th.Muted.b
		}
		drawTextAt(hdc, g.fontUI, ch.DisplayName, nameX, ry, nameR, ry+rowH, trR, trG, trB, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000)
		drawTextAt(hdc, g.fontMono, valStr, nameR+2, ry, r.Right-sbW-6, ry+rowH, cr, cg, cb, gDTRight|gDTVCenter|gDTSingleLine|0x00008000)
	}

	if sbW > 0 {
		dlg.chanVSB.Draw(hdc, r.Right-sbW-1, listTop, r.Right-2, r.Bottom-2, dlg.chanScroll, visRows, len(dl.Channels))
	} else {
		dlg.chanVSB.visible = false
	}
}

func (dlg *datalogDialogState) paintMultiSeriesChart(hdc syscall.Handle, th guiTheme) {
	r := dlg.rectChart
	fillSolidRect(hdc, r.Left, r.Top, r.Right, r.Bottom, 0x0B, 0x10, 0x1A)
	frameSolidRect(hdc, r.Left, r.Top, r.Right, r.Bottom, th.Border.r, th.Border.g, th.Border.b)

	g := dlg.parent
	if g == nil || g.datalogPrimary == nil || g.datalogPrimary.SampleCount < 2 {
		drawTextAt(hdc, g.fontUI, tr("dl_no_log", "No datalog loaded — open a CSV/Log or click Demo"), r.Left+16, r.Top, r.Right-16, r.Bottom, th.Muted.r, th.Muted.g, th.Muted.b, gDTCenter|gDTVCenter|gDTSingleLine)
		return
	}
	dl := g.datalogPrimary
	startRow := g.datalogViewStart
	endRow := g.datalogViewEnd
	if startRow < 0 {
		startRow = 0
	}
	if endRow <= startRow || endRow >= dl.SampleCount {
		endRow = dl.SampleCount - 1
	}

	hdrH := int32(24)
	footH := int32(22)
	padL := int32(10)
	padR := int32(10)
	plotX := r.Left + padL
	plotY := r.Top + hdrH
	plotW := int(r.Right - r.Left - padL - padR)
	plotH := int(r.Bottom - r.Top - hdrH - footH)
	if plotW < 40 || plotH < 40 {
		return
	}

	// Cabecera de comparación 2-Logs o info del cursor
	hdrTxt := tr("dl_chart_hint", "Click/Drag: Scrub Cursor (Live Cell Tracing 2D/3D) | Wheel: Zoom | RMB Drag: Pan")
	if g.datalogCompare != nil {
		cmp := binols.CompareDatalogs(g.datalogCompare, g.datalogPrimary)
		hdrTxt = fmt.Sprintf("Log1 vs Log2:  ΔBoost %+.2f bar  |  ΔTorque %+.0f Nm  |  ΔHP %+.1f  |  ΔIAT %+.1f°C  |  ΔKnock %+.1f°",
			cmp.DeltaPeakBoost, cmp.DeltaPeakTorque, cmp.DeltaPeakHP, cmp.DeltaMaxIAT, cmp.DeltaKnockSum)
	}
	drawTextAt(hdc, g.fontMono, hdrTxt, r.Left+10, r.Top+2, r.Right-10, r.Top+hdrH, 0x93, 0xC5, 0xFD, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000)

	// Render AA 32-bit BGRA con chart2DBuffer
	dlg.chartBuf.ensure(plotW, plotH)
	dlg.chartBuf.clear(0x0D, 0x13, 0x20)

	// Rejilla sutil
	for gy := 1; gy < 5; gy++ {
		yy := gy * plotH / 5
		dlg.chartBuf.fillRectAlpha(0, yy, plotW, yy+1, 0x28, 0x35, 0x4D, 0.55)
	}
	for gx := 1; gx < 8; gx++ {
		xx := gx * plotW / 8
		dlg.chartBuf.fillRectAlpha(xx, 0, xx+1, plotH, 0x28, 0x35, 0x4D, 0.45)
	}

	spanRows := float64(endRow - startRow)
	if spanRows < 1 {
		spanRows = 1
	}
	rowToPx := func(row int) float64 {
		return float64(row-startRow) / spanRows * float64(plotW-1)
	}

	// Sombrear regiones WOT (Pulls)
	for _, p := range dl.Pulls {
		if p.EndRow < startRow || p.StartRow > endRow {
			continue
		}
		x0 := int(math.Round(rowToPx(maxIntDL(p.StartRow, startRow))))
		x1 := int(math.Round(rowToPx(minIntDL(p.EndRow, endRow))))
		if x1 > x0 {
			dlg.chartBuf.fillRectAlpha(x0, 0, x1, plotH, 0x10, 0xB9, 0x81, 0.09)
		}
	}

	// Marcar eventos de picado (Knock >= 1.5°) en banda vertical rubí
	for row := startRow; row <= endRow; row++ {
		kSum, kMax := dl.KnockMagnitudeAt(row)
		if kMax >= 1.5 || kSum >= 2.0 {
			px := int(math.Round(rowToPx(row)))
			dlg.chartBuf.fillRectAlpha(px-1, 0, px+2, plotH, 0xEF, 0x44, 0x44, 0.18)
		}
	}

	// Dibujar series visibles normalizadas a [6% .. 94%] de la altura del plot (con decimación Min/Max por píxel)
	drawSeries := func(src *binols.Datalog, chIdx int, isSecondary bool) {
		ch := src.Channels[chIdx]
		sR, eR := startRow, endRow
		if isSecondary {
			// Alinear proporcionalmente si el log secundario tiene distinto número de filas
			frac0 := float64(startRow) / float64(maxIntDL(1, dl.SampleCount-1))
			frac1 := float64(endRow) / float64(maxIntDL(1, dl.SampleCount-1))
			sR = int(math.Round(frac0 * float64(src.SampleCount-1)))
			eR = int(math.Round(frac1 * float64(src.SampleCount-1)))
		}
		buckets := binols.DecimateChannelMinMax(ch.Values, sR, eR, plotW)
		if len(buckets) < 2 {
			return
		}
		minV, maxV := ch.Min, ch.Max
		if math.Abs(maxV-minV) < 1e-9 {
			maxV = minV + 1
		}
		valToY := func(v float64) float64 {
			t := (v - minV) / (maxV - minV)
			if t < 0 {
				t = 0
			} else if t > 1 {
				t = 1
			}
			return float64(plotH-10) - t*float64(plotH-20)
		}
		cr, cg, cb := ch.Canonical.ChannelColorRGB(chIdx)
		thick := 1.85
		alpha := 0.95
		if isSecondary {
			thick = 1.25
			alpha = 0.42
		}
		for i := 0; i < len(buckets); i++ {
			b := buckets[i]
			yMin := valToY(b.MaxVal)
			yMax := valToY(b.MinVal)
			if math.Abs(yMax-yMin) > 1.0 {
				dlg.chartBuf.drawLineAA(float64(b.PixelX), yMin, float64(b.PixelX), yMax, thick*0.8, cr, cg, cb, alpha*0.85)
			}
			if i > 0 {
				prev := buckets[i-1]
				if isSecondary && i%2 == 1 {
					continue // estilo discontinuo para comparación de Log 2
				}
				dlg.chartBuf.drawLineAA(float64(prev.PixelX), valToY(prev.AvgVal), float64(b.PixelX), valToY(b.AvgVal), thick, cr, cg, cb, alpha)
			}
		}
	}

	// Primero Log 2 (comparación de fondo), luego Log 1 (frente nítido)
	for i, ch := range dl.Channels {
		if !ch.Visible {
			continue
		}
		if g.datalogCompare != nil && ch.Canonical != binols.ChanUnknown {
			if cmpIdx, ok := g.datalogCompare.CanonicalIdx[ch.Canonical]; ok {
				drawSeries(g.datalogCompare, cmpIdx, true)
			}
		}
		drawSeries(dl, i, false)
	}

	// Cursor vertical cian interactivo
	if g.datalogCursorRow >= startRow && g.datalogCursorRow <= endRow {
		cx := int(math.Round(rowToPx(g.datalogCursorRow)))
		dlg.chartBuf.fillRectAlpha(cx-1, 0, cx+2, plotH, 0x22, 0xD3, 0xEE, 0.30)
		dlg.chartBuf.fillRectAlpha(cx, 0, cx+1, plotH, 0x67, 0xE8, 0xF9, 0.98)
	}

	// Blit del framebuffer 32-bit BGRA al HDC
	bih := gBitmapInfoHeader3D{
		biSize:     uint32(unsafe.Sizeof(gBitmapInfoHeader3D{})),
		biWidth:    int32(plotW),
		biHeight:   -int32(plotH),
		biPlanes:   1,
		biBitCount: 32,
	}
	fnStretchDIBits.Call(
		uintptr(hdc),
		uintptr(plotX), uintptr(plotY), uintptr(plotW), uintptr(plotH),
		0, 0, uintptr(plotW), uintptr(plotH),
		uintptr(unsafe.Pointer(&dlg.chartBuf.pixels[0])),
		uintptr(unsafe.Pointer(&bih)),
		dibRGBColors, gSRCCOPY,
	)

	// Etiquetas de Pulls arriba del plot
	for _, p := range dl.Pulls {
		if p.EndRow < startRow || p.StartRow > endRow {
			continue
		}
		px := plotX + int32(math.Round(rowToPx(maxIntDL(p.StartRow, startRow)))) + 4
		lbl := fmt.Sprintf("P%d (G%d)", p.Index, p.GearEst)
		drawTextAt(hdc, g.fontMono, lbl, px, plotY+2, px+76, plotY+18, 0x34, 0xD3, 0x99, gDTLeft|gDTVCenter|gDTSingleLine)
	}

	// Eje de tiempo inferior (alineado en extremos para cero recorte en 0.00s y Tmax)
	tStart := dl.TimeSec[startRow]
	tEnd := dl.TimeSec[endRow]
	for k := 0; k <= 5; k++ {
		frac := float64(k) / 5.0
		tx := plotX + int32(math.Round(frac*float64(plotW-1)))
		tv := tStart + (tEnd-tStart)*frac
		lbl := fmt.Sprintf("%.2fs", tv)
		switch k {
		case 0:
			drawTextAt(hdc, g.fontMono, lbl, plotX, r.Bottom-footH, plotX+64, r.Bottom-2, th.Muted.r, th.Muted.g, th.Muted.b, gDTLeft|gDTVCenter|gDTSingleLine)
		case 5:
			drawTextAt(hdc, g.fontMono, lbl, plotX+int32(plotW)-64, r.Bottom-footH, plotX+int32(plotW), r.Bottom-2, th.Muted.r, th.Muted.g, th.Muted.b, gDTRight|gDTVCenter|gDTSingleLine)
		default:
			drawTextAt(hdc, g.fontMono, lbl, tx-28, r.Bottom-footH, tx+28, r.Bottom-2, th.Muted.r, th.Muted.g, th.Muted.b, gDTCenter|gDTVCenter|gDTSingleLine)
		}
	}
}

func (dlg *datalogDialogState) paintPullsTable(hdc syscall.Handle, th guiTheme) {
	r := dlg.rectPulls
	fillSolidRect(hdc, r.Left, r.Top, r.Right, r.Bottom, th.Panel.r, th.Panel.g, th.Panel.b)
	frameSolidRect(hdc, r.Left, r.Top, r.Right, r.Bottom, th.Border.r, th.Border.g, th.Border.b)

	hdrBot := r.Top + 22
	fillSolidRect(hdc, r.Left+1, r.Top+1, r.Right-1, hdrBot, 0x14, 0x22, 0x33)
	hdr := tr("dl_pulls_hdr", "# |Gr| RPM Range | Boost| Torque/HP  | IAT | AFR |Knock| WOT | Status")
	drawTextAt(hdc, dlg.parent.fontMono, hdr, r.Left+8, r.Top, r.Right-8, hdrBot, 0x93, 0xC5, 0xFD, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000)

	g := dlg.parent
	if g == nil || g.datalogPrimary == nil || len(g.datalogPrimary.Pulls) == 0 {
		drawTextAt(hdc, g.fontUI, tr("dl_no_pulls", "No WOT pulls detected (Pedal >= 85% + sustained RPM rise)."), r.Left+12, hdrBot+4, r.Right-12, r.Bottom-4, th.Muted.r, th.Muted.g, th.Muted.b, gDTLeft|gDTVCenter|gDTSingleLine)
		dlg.pullVSB.visible = false
		return
	}

	pulls := g.datalogPrimary.Pulls
	rowH := int32(22)
	topY := hdrBot + 2
	visRows := int((r.Bottom - topY - 2) / rowH)
	if visRows < 1 {
		visRows = 1
	}
	sbW := int32(0)
	if len(pulls) > visRows {
		sbW = 13
	}
	for i := 0; i < visRows && dlg.pullScroll+i < len(pulls); i++ {
		idx := dlg.pullScroll + i
		p := pulls[idx]
		ry := topY + int32(i)*rowH
		if idx == dlg.selPullIdx {
			fillSolidRect(hdc, r.Left+2, ry, r.Right-2-sbW, ry+rowH, 0x1E, 0x3A, 0x5F)
		} else if i%2 == 1 {
			fillSolidRect(hdc, r.Left+2, ry, r.Right-2-sbW, ry+rowH, th.Bg.r, th.Bg.g, th.Bg.b)
		}
		gearStr := "-"
		if p.GearEst > 0 {
			gearStr = fmt.Sprintf("G%d", p.GearEst)
		}
		status := strings.Join(p.Flags, ",")
		line := fmt.Sprintf("P%-1d|%-2s|%4.0f->%4.0f|%4.2fb|%3.0fNm/%3.0fHP|%3.0f°C|%5.2f|-%4.1f°|%4.2fs|%s",
			p.Index, gearStr, p.RPMStart, p.RPMPeak, p.PeakBoostBar, p.PeakTorqueNm, p.PeakHP,
			p.MaxIATC, p.AFRAtPeakBoost, p.KnockSumDeg, p.WOTDurationSec, status)

		trR, trG, trB := th.Text.r, th.Text.g, th.Text.b
		if strings.Contains(status, "KNOCK_ALERT") || strings.Contains(status, "LEAN_WOT") {
			trR, trG, trB = 0xFB, 0x71, 0x85
		} else if status == "CLEAN_PULL" {
			trR, trG, trB = 0x6E, 0xE7, 0xB7
		}
		drawTextAt(hdc, g.fontMono, line, r.Left+8, ry, r.Right-6-sbW, ry+rowH, trR, trG, trB, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000)
	}
	if sbW > 0 {
		dlg.pullVSB.Draw(hdc, r.Right-sbW-1, topY, r.Right-2, r.Bottom-2, dlg.pullScroll, visRows, len(pulls))
	} else {
		dlg.pullVSB.visible = false
	}
}

func (dlg *datalogDialogState) paintNeuralPanel(hdc syscall.Handle, th guiTheme) {
	r := dlg.rectNeural
	fillSolidRect(hdc, r.Left, r.Top, r.Right, r.Bottom, th.Panel.r, th.Panel.g, th.Panel.b)
	frameSolidRect(hdc, r.Left, r.Top, r.Right, r.Bottom, th.Border.r, th.Border.g, th.Border.b)

	hdrBot := r.Top + 22
	fillSolidRect(hdc, r.Left+1, r.Top+1, r.Right-1, hdrBot, 0x1E, 0x1B, 0x3A)
	drawTextAt(hdc, dlg.parent.fontUI, tr("dl_neural_hdr", "Neural Engine v3 Telemetry Absorption"), r.Left+8, r.Top, r.Right-8, hdrBot, 0xC4, 0xB5, 0xFD, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000)

	g := dlg.parent
	if g == nil {
		return
	}
	rep := g.datalogLastNeural
	y := hdrBot + 4
	l1 := fmt.Sprintf("LoRA: %d -> %d (+%d) | Findings: %d", rep.LoRASamplesPrev, rep.LoRASamplesNow, rep.SamplesAbsorbed, rep.FindingsQueued)
	l2 := fmt.Sprintf("Maps correlated: %d | Risk cells: %d | Loss: %.3f", rep.MapsCorrelated, len(rep.RiskCells), rep.AvgLoss)
	drawTextAt(hdc, g.fontMono, l1, r.Left+8, y, r.Right-8, y+18, 0x6E, 0xE7, 0xB7, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000)
	y += 18
	drawTextAt(hdc, g.fontMono, l2, r.Left+8, y, r.Right-8, y+18, 0x93, 0xC5, 0xFD, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000)
	y += 22

	if len(rep.RiskCells) == 0 {
		drawTextAt(hdc, g.fontUI, tr("dl_risk_clean", "No knock/lean risk cells detected in current maps."), r.Left+8, y, r.Right-8, r.Bottom-6, th.Muted.r, th.Muted.g, th.Muted.b, gDTLeft|0x00000010)
		return
	}
	rowH := int32(19)
	for i := 0; i < len(rep.RiskCells) && y+rowH <= r.Bottom-4; i++ {
		rcell := rep.RiskCells[i]
		txt := fmt.Sprintf("[%s] %s [%d,%d] -%.1f°KW", rcell.Severity[:4], rcell.MapName, rcell.Row, rcell.Col, rcell.KnockDeg)
		cr, cg, cb := uint8(0xFB), uint8(0xBF), uint8(0x24)
		if rcell.Severity == "CRITICAL" {
			cr, cg, cb = 0xFB, 0x71, 0x85
		}
		drawTextAt(hdc, g.fontMono, txt, r.Left+8, y, r.Right-8, y+rowH, cr, cg, cb, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000)
		y += rowH
	}
}

func (dlg *datalogDialogState) scrubAtX(mx int32) {
	g := dlg.parent
	if g == nil || g.datalogPrimary == nil || g.datalogPrimary.SampleCount < 2 {
		return
	}
	plotL := dlg.rectChart.Left + 10
	plotW := dlg.rectChart.Right - dlg.rectChart.Left - 20
	if plotW <= 1 {
		return
	}
	frac := float64(mx-plotL) / float64(plotW)
	if frac < 0 {
		frac = 0
	} else if frac > 1 {
		frac = 1
	}
	startR := g.datalogViewStart
	endR := g.datalogViewEnd
	if endR <= startR || endR >= g.datalogPrimary.SampleCount {
		startR = 0
		endR = g.datalogPrimary.SampleCount - 1
	}
	row := startR + int(math.Round(frac*float64(endR-startR)))
	dlg.setCursor(row)
}

func (dlg *datalogDialogState) handleLButtonDown(mx, my int32) {
	g := dlg.parent
	if g == nil || g.datalogPrimary == nil {
		return
	}
	// Scrollbar canales
	if dlg.chanVSB.visible {
		if handled, pos := dlg.chanVSB.OnLButtonDown(dlg.hwnd, mx, my); handled {
			dlg.chanScroll = pos
			fnInvalidateRect.Call(uintptr(dlg.hwnd), 0, 0)
			return
		}
	}
	// Scrollbar pulls
	if dlg.pullVSB.visible {
		if handled, pos := dlg.pullVSB.OnLButtonDown(dlg.hwnd, mx, my); handled {
			dlg.pullScroll = pos
			fnInvalidateRect.Call(uintptr(dlg.hwnd), 0, 0)
			return
		}
	}
	// Clic en árbol de canales (alternar visibilidad)
	if mx >= dlg.rectChannels.Left && mx <= dlg.rectChannels.Right && my >= dlg.rectChannels.Top+26 && my <= dlg.rectChannels.Bottom {
		row := int((my - (dlg.rectChannels.Top + 26)) / 23)
		idx := dlg.chanScroll + row
		if idx >= 0 && idx < len(g.datalogPrimary.Channels) {
			g.datalogPrimary.Channels[idx].Visible = !g.datalogPrimary.Channels[idx].Visible
			fnInvalidateRect.Call(uintptr(dlg.hwnd), 0, 0)
		}
		return
	}
	// Clic en gráfica (scrubbing en vivo)
	if mx >= dlg.rectChart.Left && mx <= dlg.rectChart.Right && my >= dlg.rectChart.Top+24 && my <= dlg.rectChart.Bottom-22 {
		dlg.dragScrub = true
		fnSetCapture.Call(uintptr(dlg.hwnd))
		dlg.scrubAtX(mx)
		return
	}
	// Clic en tabla de lanzadas (hacer zoom directo a la lanzada seleccionada)
	if mx >= dlg.rectPulls.Left && mx <= dlg.rectPulls.Right && my >= dlg.rectPulls.Top+24 && my <= dlg.rectPulls.Bottom {
		row := int((my - (dlg.rectPulls.Top + 24)) / 22)
		idx := dlg.pullScroll + row
		if idx >= 0 && idx < len(g.datalogPrimary.Pulls) {
			dlg.selPullIdx = idx
			p := g.datalogPrimary.Pulls[idx]
			pad := maxIntDL(4, (p.EndRow-p.StartRow)/10)
			g.datalogViewStart = maxIntDL(0, p.StartRow-pad)
			g.datalogViewEnd = minIntDL(g.datalogPrimary.SampleCount-1, p.EndRow+pad)
			dlg.setCursor(p.StartRow)
		}
		return
	}
}

func (dlg *datalogDialogState) handleCommand(id int) {
	g := dlg.parent
	if g == nil {
		return
	}
	switch id {
	case idDLBtnOpen1:
		flt := utf16Ptr("Datalogs (*.csv;*.log;*.dl)\x00*.csv;*.log;*.dl\x00All Files (*.*)\x00*.*\x00\x00")
		if p, ok := dialogAbrirArchivo(dlg.hwnd, tr("dl_open_1", "Open Log 1..."), flt); ok && p != "" {
			dlg.statusMsg = ""
			g.cargarDatalogEnVisor(p, false)
		}
	case idDLBtnOpen2:
		flt := utf16Ptr("Compare Datalog (*.csv;*.log;*.dl)\x00*.csv;*.log;*.dl\x00All Files (*.*)\x00*.*\x00\x00")
		if p, ok := dialogAbrirArchivo(dlg.hwnd, tr("dl_open_2", "Compare Log 2..."), flt); ok && p != "" {
			dlg.statusMsg = ""
			g.cargarDatalogEnVisor(p, true)
		}
	case idDLBtnDemo:
		dlg.statusMsg = ""
		g.cargarDemoDatalogs()
		dlg.selPullIdx = -1
		dlg.syncButtons()
		fnInvalidateRect.Call(uintptr(dlg.hwnd), 0, 0)
		g.refrescarLiveCellTracing()
	case idDLBtnPlay:
		dlg.togglePlay()
	case idDLBtnPrev:
		dlg.setCursor(g.datalogCursorRow - 5)
	case idDLBtnNext:
		dlg.setCursor(g.datalogCursorRow + 5)
	case idDLBtnZoomIn:
		dlg.zoomChart(0.55)
	case idDLBtnZoomOut:
		dlg.zoomChart(1.75)
	case idDLBtnReset:
		if g.datalogPrimary != nil {
			g.datalogViewStart = 0
			g.datalogViewEnd = g.datalogPrimary.SampleCount - 1
			dlg.selPullIdx = -1
			fnInvalidateRect.Call(uintptr(dlg.hwnd), 0, 0)
			g.refrescarLiveCellTracing()
		}
	case idDLBtnTrace:
		g.datalogTraceOn = !g.datalogTraceOn
		dlg.syncButtons()
		fnInvalidateRect.Call(uintptr(dlg.hwnd), 0, 0)
		g.refrescarLiveCellTracing()
	case idDLBtnDyno:
		if g.datalogPrimary == nil || len(g.datalogPrimary.Pulls) == 0 {
			g.actualizarTituloYEstado(tr("dl_no_pulls", "No WOT pulls detected (Pedal >= 85% + sustained RPM rise)."))
			return
		}
		pIdx := dlg.selPullIdx
		if pIdx < 0 || pIdx >= len(g.datalogPrimary.Pulls) {
			pIdx = 0
		}
		entry := binols.AttachPullToProjectDynoLogs(g.proyecto, g.datalogPrimary, g.datalogPrimary.Pulls[pIdx])
		g.dirty = true
		dlg.statusMsg = fmt.Sprintf(tr("dl_dyno_saved", "Saved to DynoLog: %.1f HP / %.0f Nm / %.2f bar"), entry.PeakHP, entry.PeakNm, entry.PeakBoost)
		g.actualizarTituloYEstado(dlg.statusMsg)
		fnInvalidateRect.Call(uintptr(dlg.hwnd), 0, 0)
	case idDLBtnNeural:
		rep := g.absorberDatalogEnMotorNeuronal(false)
		dlg.statusMsg = rep.SummaryLine
		fnInvalidateRect.Call(uintptr(dlg.hwnd), 0, 0)
	case idDLBtnSidecar:
		basePath := g.binPath
		if basePath == "" {
			basePath = g.projPath
		}
		sidecars := binols.DiscoverDatalogSidecars(basePath)
		if len(sidecars) == 0 {
			dlg.statusMsg = tr("dl_no_sidecars", "No sidecar logs found next to the current binary/project.")
			g.actualizarTituloYEstado(dlg.statusMsg)
			fnInvalidateRect.Call(uintptr(dlg.hwnd), 0, 0)
			return
		}
		g.cargarDatalogEnVisor(sidecars[0], false)
		if len(sidecars) >= 2 {
			g.cargarDatalogEnVisor(sidecars[1], true)
		}
		dlg.statusMsg = fmt.Sprintf(tr("dl_sidecar_loaded", "Loaded %d sidecar log(s): %s"), len(sidecars), filepath.Base(sidecars[0]))
		fnInvalidateRect.Call(uintptr(dlg.hwnd), 0, 0)
	case idDLBtnClose:
		fnDestroyWindow.Call(uintptr(dlg.hwnd))
	}
}

func datalogDlgWndProc(hwnd, msg, wp, lp uintptr) uintptr {
	dlg := activeDatalogDlg
	if dlg == nil {
		r, _, _ := fnDefWindowProcW.Call(hwnd, msg, wp, lp)
		return r
	}
	switch msg {
	case gWMGetMinMaxInfo:
		if lp != 0 {
			mmi := (*aiMinMaxInfo)(ptrFromLParam(lp))
			mmi.MinTrackSize.X = 1060
			mmi.MinTrackSize.Y = 580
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
				traceOn := dlg.parent != nil && dlg.parent.datalogTraceOn
				accent := dis.ctlID == idDLBtnNeural || (dis.ctlID == idDLBtnTrace && traceOn)
				dibujarBotonDialogoOscuro(dis, accent, false, dlg.parent.fontUI)
				return 1
			}
		}
	case gWMCommand:
		dlg.handleCommand(int(wp & 0xFFFF))
		return 0
	case gWMTimer:
		if wp == dlPlayTimerID && dlg.playing && dlg.parent != nil && dlg.parent.datalogPrimary != nil {
			dl := dlg.parent.datalogPrimary
			step := maxIntDL(1, (dlg.parent.datalogViewEnd-dlg.parent.datalogViewStart)/120)
			next := dlg.parent.datalogCursorRow + step
			if next > dlg.parent.datalogViewEnd || next >= dl.SampleCount {
				next = dlg.parent.datalogViewStart
			}
			dlg.setCursor(next)
		}
		return 0
	case gWMDropFiles:
		cnt, _, _ := fnDragQueryFileW.Call(wp, 0xFFFFFFFF, 0, 0)
		var buf [1024]uint16
		for i := uintptr(0); i < cnt && i < 2; i++ {
			n, _, _ := fnDragQueryFileW.Call(wp, i, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
			if n > 0 {
				p := syscall.UTF16ToString(buf[:n])
				dlg.parent.cargarDatalogEnVisor(p, i == 1)
			}
		}
		fnDragFinish.Call(wp)
		return 0
	case gWMLButtonDown:
		mx := int32(int16(lp & 0xFFFF))
		my := int32(int16((lp >> 16) & 0xFFFF))
		dlg.handleLButtonDown(mx, my)
		return 0
	case gWMRButtonDown:
		mx := int32(int16(lp & 0xFFFF))
		my := int32(int16((lp >> 16) & 0xFFFF))
		if mx >= dlg.rectChart.Left && mx <= dlg.rectChart.Right && my >= dlg.rectChart.Top && my <= dlg.rectChart.Bottom && dlg.parent != nil {
			dlg.dragPan = true
			dlg.panStartX = mx
			dlg.panStartRow = dlg.parent.datalogViewStart
			dlg.panEndRow = dlg.parent.datalogViewEnd
			fnSetCapture.Call(hwnd)
		}
		return 0
	case gWMMouseMove:
		mx := int32(int16(lp & 0xFFFF))
		my := int32(int16((lp >> 16) & 0xFFFF))
		if dlg.chanVSB.dragging {
			if ok, pos := dlg.chanVSB.OnMouseMove(my); ok {
				dlg.chanScroll = pos
				fnInvalidateRect.Call(hwnd, 0, 0)
			}
			return 0
		}
		if dlg.pullVSB.dragging {
			if ok, pos := dlg.pullVSB.OnMouseMove(my); ok {
				dlg.pullScroll = pos
				fnInvalidateRect.Call(hwnd, 0, 0)
			}
			return 0
		}
		if dlg.dragScrub {
			dlg.scrubAtX(mx)
			return 0
		}
		if dlg.dragPan && dlg.parent != nil && dlg.parent.datalogPrimary != nil {
			plotW := float64(maxIntDL(1, int(dlg.rectChart.Right-dlg.rectChart.Left-20)))
			span := dlg.panEndRow - dlg.panStartRow
			dxRows := int(math.Round(float64(dlg.panStartX-mx) / plotW * float64(span)))
			ns := dlg.panStartRow + dxRows
			ne := dlg.panEndRow + dxRows
			n := dlg.parent.datalogPrimary.SampleCount
			if ns < 0 {
				ns = 0
				ne = span
			}
			if ne >= n {
				ne = n - 1
				ns = maxIntDL(0, ne-span)
			}
			dlg.parent.datalogViewStart = ns
			dlg.parent.datalogViewEnd = ne
			fnInvalidateRect.Call(hwnd, 0, 0)
			dlg.parent.refrescarLiveCellTracing()
		}
		return 0
	case gWMLButtonUp, gWMRButtonUp:
		if dlg.chanVSB.dragging {
			dlg.chanVSB.OnLButtonUp()
		}
		if dlg.pullVSB.dragging {
			dlg.pullVSB.OnLButtonUp()
		}
		if dlg.dragScrub || dlg.dragPan {
			dlg.dragScrub = false
			dlg.dragPan = false
			fnReleaseCapture.Call()
		}
		return 0
	case 0x020A: // WM_MOUSEWHEEL
		delta := int16((wp >> 16) & 0xFFFF)
		if dlg.parent != nil && dlg.parent.datalogPrimary != nil {
			if delta > 0 {
				dlg.zoomChart(0.75)
			} else {
				dlg.zoomChart(1.35)
			}
		}
		return 0
	case gWMKeyDown:
		switch wp {
		case 0x1B: // Escape
			fnDestroyWindow.Call(hwnd)
			return 0
		case 0x20: // Space -> Play/Pause
			dlg.togglePlay()
			return 0
		case 0x25: // Left
			if dlg.parent != nil {
				dlg.setCursor(dlg.parent.datalogCursorRow - 2)
			}
			return 0
		case 0x27: // Right
			if dlg.parent != nil {
				dlg.setCursor(dlg.parent.datalogCursorRow + 2)
			}
			return 0
		}
	case gWMClose:
		fnDestroyWindow.Call(hwnd)
		return 0
	case gWMDestroy:
		if dlg.playing {
			fnKillTimer.Call(hwnd, dlPlayTimerID)
			dlg.playing = false
		}
		if activeDatalogDlg == dlg {
			activeDatalogDlg = nil
		}
		return 0
	}
	r, _, _ := fnDefWindowProcW.Call(hwnd, msg, wp, lp)
	return r
}

func maxIntDL(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func minIntDL(a, b int) int {
	if a < b {
		return a
	}
	return b
}
