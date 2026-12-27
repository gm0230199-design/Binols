//go:build windows

// WinOLS 5 Parallel Maps detector & live synchronization (G-P1-2, Ctrl+Alt+P):
//   - Scans the loaded binary for twin/similar maps within a configurable % tolerance.
//   - Supports live Δ (absolute) or % (relative) synchronized editing across all linked
//     parallel copies with single-step atomic Undo/Redo.
//   - Supports one-click cloning of the active map to selected parallel addresses.
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package main

import (
	"fmt"
	"math"
	"sort"
	"syscall"
	"unsafe"

	"binols"
)

const (
	idMenuParallelMaps = 1140

	idParScan      = 3301
	idParSyncTgl   = 3302
	idParModeBtn   = 3303
	idParCloneBtn  = 3304
	idParClose     = 3305
	idParModeItem0 = 3310
	idParModeItem1 = 3311
)

type parallelMapMatch struct {
	Addr          uint64
	MapIdx        int // -1 si no está listado en ecu.Caracteristicas
	Name          string
	SimilarityPct float64
	Selected      bool
}

type parallelDialogState struct {
	parent    *guiAppState
	hwnd      syscall.Handle
	edtTol    syscall.Handle
	btnScan   syscall.Handle
	btnSync   syscall.Handle
	btnMode   syscall.Handle
	btnClone  syscall.Handle
	btnClose  syscall.Handle
	lblMaster syscall.Handle
	lblTol    syscall.Handle
	lblMode   syscall.Handle
	lblStatus syscall.Handle
	listRect  gRect
	scroll    int
	vScroll   darkVScrollBar
	matches   []parallelMapMatch
}

var activeParallelDlg *parallelDialogState

// mapCellDimsAndSpan devuelve (filas, cols, elemSize, totalByteSpan) para una característica.
func mapCellDimsAndSpan(c *binols.Characteristic) (rows, cols, elemSize, byteSpan int) {
	rows, cols = 1, 1
	if len(c.Dims) >= 2 && c.Dims[0] > 0 && c.Dims[1] > 0 {
		rows, cols = c.Dims[0], c.Dims[1]
	} else if len(c.Dims) == 1 && c.Dims[0] > 0 {
		rows, cols = 1, c.Dims[0]
	} else {
		rows, cols = 8, 8
	}
	elemSize = c.Format.Tamano()
	if elemSize < 1 {
		elemSize = 1
	}
	skip := c.SkipBytes
	if skip < 0 {
		skip = 0
	}
	rowSkip := c.RowSkipBytes
	if rowSkip < 0 {
		rowSkip = 0
	}
	cellStep := elemSize + skip
	rowBytes := cols*cellStep + rowSkip
	byteSpan = rows * rowBytes
	return rows, cols, elemSize, byteSpan
}

// buscarMapasParalelos escanea el binario en busca de copias exactas o similares del mapa c
// dentro de tolPct (% de diferencia media máxima permitida, 0..50%).
func buscarMapasParalelos(img *binols.MemoryImage, ecu *binols.Ecu, c *binols.Characteristic, tolPct float64) []parallelMapMatch {
	if img == nil || c == nil || c.Address == nil {
		return nil
	}
	if tolPct < 0 {
		tolPct = 0
	}
	if tolPct > 50 {
		tolPct = 50
	}
	srcOff := *c.Address
	if ecu != nil {
		if resolved, ok := ecu.ResolverDireccion(img, *c.Address); ok {
			srcOff = resolved
		}
	}
	rows, cols, elemSize, byteSpan := mapCellDimsAndSpan(c)
	nCells := rows * cols
	if nCells < 4 || byteSpan < 4 {
		return nil
	}

	raw := img.ABin()
	baseImg := uint64(0)
	if len(img.Segmentos) > 0 {
		baseImg = img.Segmentos[0].Inicio
	}
	if srcOff < baseImg || int(srcOff-baseImg)+byteSpan > len(raw) {
		return nil
	}
	srcRel := int(srcOff - baseImg)

	// Precalcular desplazamientos relativos de cada celda dentro del mapa
	relOffs := make([]int, nCells)
	srcVals := make([]float64, nCells)
	minV, maxV := math.Inf(1), math.Inf(-1)
	idx := 0
	for r := 0; r < rows; r++ {
		for col := 0; col < cols; col++ {
			off := int(binols.CellByteOffset(0, r, col, rows, cols, elemSize, c.SkipBytes, c.RowSkipBytes, c.AxisXMirror, c.AxisYMirror))
			relOffs[idx] = off
			v, ok := leerValorEnBytes(raw, srcRel+off, c.Format, c.ByteOrder)
			if !ok {
				return nil
			}
			srcVals[idx] = v
			if v < minV {
				minV = v
			}
			if v > maxV {
				maxV = v
			}
			idx++
		}
	}
	span := maxV - minV
	if span < 1.0 {
		span = math.Max(math.Abs(maxV), 1.0)
	}
	// Evitar mapas completamente planos (todo ceros o FF) que generarían miles de falsos positivos
	if maxV-minV < 1e-6 && (maxV == 0 || maxV == 255 || maxV == 65535) {
		return nil
	}

	// Mapa rápido dirección -> índice de característica conocida en ECU
	knownByOff := map[uint64]int{}
	if ecu != nil {
		for i := range ecu.Caracteristicas {
			ch := &ecu.Caracteristicas[i]
			if ch.Address == nil {
				continue
			}
			o := *ch.Address
			if r, ok := ecu.ResolverDireccion(img, *ch.Address); ok {
				o = r
			}
			knownByOff[o] = i
		}
	}

	// 4 índices de pre-filtro rápido (esquina, 1/3, 2/3, final)
	probes := [4]int{0, nCells / 3, (2 * nCells) / 3, nCells - 1}
	probeTol := math.Max(tolPct*2.2, 4.0)

	maxStart := len(raw) - byteSpan
	var cands []parallelMapMatch
	for cand := 0; cand <= maxStart; cand += elemSize {
		// Excluir solapamiento con el propio mapa origen
		if cand+byteSpan > srcRel && cand < srcRel+byteSpan {
			continue
		}
		// Pre-filtro rápido en 4 muestras
		pass := true
		for _, pi := range probes {
			cv, ok := leerValorEnBytes(raw, cand+relOffs[pi], c.Format, c.ByteOrder)
			if !ok {
				pass = false
				break
			}
			dPct := (math.Abs(cv-srcVals[pi]) / span) * 100.0
			if dPct > probeTol {
				pass = false
				break
			}
		}
		if !pass {
			continue
		}
		// Evaluación completa del bloque
		var sumDiffPct float64
		valid := true
		for k := 0; k < nCells; k++ {
			cv, ok := leerValorEnBytes(raw, cand+relOffs[k], c.Format, c.ByteOrder)
			if !ok {
				valid = false
				break
			}
			sumDiffPct += (math.Abs(cv-srcVals[k]) / span) * 100.0
		}
		if !valid {
			continue
		}
		avgDiff := sumDiffPct / float64(nCells)
		if avgDiff <= tolPct {
			absAddr := baseImg + uint64(cand)
			mIdx := -1
			name := fmt.Sprintf("Twin @ 0x%06X", absAddr)
			if ki, ok := knownByOff[absAddr]; ok {
				mIdx = ki
				name = ecu.Caracteristicas[ki].Nombre
			}
			sim := 100.0 - avgDiff
			if sim < 0 {
				sim = 0
			}
			cands = append(cands, parallelMapMatch{
				Addr:          absAddr,
				MapIdx:        mIdx,
				Name:          name,
				SimilarityPct: math.Round(sim*10) / 10,
				Selected:      true,
			})
			// Saltar bloque para evitar coincidencias desplazadas 1 celda sobre el mismo mapa
			cand += byteSpan - elemSize
		}
	}

	sort.Slice(cands, func(i, j int) bool {
		if cands[i].SimilarityPct != cands[j].SimilarityPct {
			return cands[i].SimilarityPct > cands[j].SimilarityPct
		}
		return cands[i].Addr < cands[j].Addr
	})
	if len(cands) > 64 {
		cands = cands[:64]
	}
	return cands
}

// propagarPatchesAMapasParalelos replica automáticamente cualquier edición del mapa maestro
// a todas las copias paralelas enlazadas (Δ absoluto o % relativo), devolviendo la lista
// combinada para que el Undo/Redo sea 100% atómico.
func (g *guiAppState) propagarPatchesAMapasParalelos(patches []editPatch) []editPatch {
	if !g.parallelSyncEnabled || g.parallelPropagating || g.img == nil || len(g.parallelLinkedAddrs) == 0 || len(patches) == 0 {
		return patches
	}
	if g.parallelMasterSpan == 0 || g.parallelMasterFmt == binols.FormatOtro {
		return patches
	}
	g.parallelPropagating = true
	defer func() { g.parallelPropagating = false }()

	sz := g.parallelMasterFmt.Tamano()
	if sz < 1 {
		return patches
	}
	out := make([]editPatch, 0, len(patches)*(1+len(g.parallelLinkedAddrs)))
	out = append(out, patches...)

	for _, p := range patches {
		if len(p.antes) != sz || len(p.despues) != sz {
			continue
		}
		if p.addr < g.parallelMasterAddr || p.addr >= g.parallelMasterAddr+g.parallelMasterSpan {
			continue
		}
		rel := p.addr - g.parallelMasterAddr
		oldV, okO := leerValorEnBytes(p.antes, 0, g.parallelMasterFmt, g.parallelMasterBO)
		newV, okN := leerValorEnBytes(p.despues, 0, g.parallelMasterFmt, g.parallelMasterBO)
		if !okO || !okN {
			continue
		}
		delta := newV - oldV
		for _, dstBase := range g.parallelLinkedAddrs {
			if dstBase == g.parallelMasterAddr {
				continue
			}
			dstAddr := dstBase + rel
			dstAntes, errR := g.img.Read(dstAddr, sz)
			if errR != nil || len(dstAntes) != sz {
				continue
			}
			dstOld, okD := leerValorEnBytes(dstAntes, 0, g.parallelMasterFmt, g.parallelMasterBO)
			if !okD {
				continue
			}
			dstNew := dstOld + delta
			if g.parallelSyncMode == 1 && math.Abs(oldV) > 1e-9 {
				dstNew = dstOld * (newV / oldV)
			}
			if _, errW := escribirCeldaConFormato(g.img, dstAddr, g.parallelMasterFmt, g.parallelMasterBO, dstNew); errW != nil {
				continue
			}
			dstDespues, errR2 := g.img.Read(dstAddr, sz)
			if errR2 != nil {
				continue
			}
			out = append(out, editPatch{
				addr:    dstAddr,
				antes:   append([]byte(nil), dstAntes...),
				despues: append([]byte(nil), dstDespues...),
			})
		}
	}
	return out
}

// clonarMapaMaestroAParalelos copia todos los bytes de celdas del mapa activo a las direcciones
// paralelas seleccionadas en una sola transacción atómica de Undo/Redo.
func (g *guiAppState) clonarMapaMaestroAParalelos(addrs []uint64) (int, error) {
	if g.img == nil || g.ecu == nil || g.selCharIdx < 0 || g.selCharIdx >= len(g.ecu.Caracteristicas) {
		return 0, fmt.Errorf("select map first")
	}
	c := &g.ecu.Caracteristicas[g.selCharIdx]
	if c.Address == nil {
		return 0, fmt.Errorf("map without address")
	}
	srcOff, ok := g.ecu.ResolverDireccion(g.img, *c.Address)
	if !ok {
		return 0, fmt.Errorf("map address out of bounds")
	}
	rows, cols, elemSize, _ := mapCellDimsAndSpan(c)
	var patches []editPatch
	for _, dstBase := range addrs {
		if dstBase == srcOff {
			continue
		}
		for r := 0; r < rows; r++ {
			for col := 0; col < cols; col++ {
				rel := binols.CellByteOffset(0, r, col, rows, cols, elemSize, c.SkipBytes, c.RowSkipBytes, c.AxisXMirror, c.AxisYMirror)
				srcB, errS := g.img.Read(srcOff+rel, elemSize)
				if errS != nil || len(srcB) != elemSize {
					continue
				}
				dstAddr := dstBase + rel
				dstAntes, errD := g.img.Read(dstAddr, elemSize)
				if errD != nil || len(dstAntes) != elemSize {
					continue
				}
				if errW := g.img.Write(dstAddr, srcB); errW != nil {
					continue
				}
				patches = append(patches, editPatch{
					addr:    dstAddr,
					antes:   append([]byte(nil), dstAntes...),
					despues: append([]byte(nil), srcB...),
				})
			}
		}
	}
	if len(patches) == 0 {
		return 0, nil
	}
	prevProp := g.parallelPropagating
	g.parallelPropagating = true
	g.registrarEdicionPatches(patches, fmt.Sprintf("Parallel Clone %s -> %d map(s)", c.Nombre, len(addrs)))
	g.parallelPropagating = prevProp
	g.dirty = true
	if g.canvas != 0 {
		fnInvalidateRect.Call(uintptr(g.canvas), 0, 0)
	}
	return len(patches), nil
}

func (g *guiAppState) sincronizarEnlacesParalelos(matches []parallelMapMatch) {
	if g.ecu == nil || g.img == nil || g.selCharIdx < 0 || g.selCharIdx >= len(g.ecu.Caracteristicas) {
		g.parallelLinkedAddrs = nil
		return
	}
	c := &g.ecu.Caracteristicas[g.selCharIdx]
	if c.Address == nil {
		g.parallelLinkedAddrs = nil
		return
	}
	srcOff, ok := g.ecu.ResolverDireccion(g.img, *c.Address)
	if !ok {
		g.parallelLinkedAddrs = nil
		return
	}
	_, _, _, span := mapCellDimsAndSpan(c)
	g.parallelMasterAddr = srcOff
	g.parallelMasterSpan = uint64(span)
	g.parallelMasterFmt = c.Format
	g.parallelMasterBO = c.ByteOrder
	var linked []uint64
	for _, m := range matches {
		if m.Selected && m.Addr != srcOff {
			linked = append(linked, m.Addr)
		}
	}
	g.parallelLinkedAddrs = linked
}

func (g *guiAppState) abrirDialogoMapasParalelos() {
	if g.img == nil || g.ecu == nil || g.selCharIdx < 0 || g.selCharIdx >= len(g.ecu.Caracteristicas) {
		g.actualizarTituloYEstado(tr("st_select_char", "Select a characteristic with definition and binary loaded."))
		return
	}
	if activeParallelDlg != nil && activeParallelDlg.hwnd != 0 {
		fnDestroyWindow.Call(uintptr(activeParallelDlg.hwnd))
	}

	c := &g.ecu.Caracteristicas[g.selCharIdx]
	hCur, _, _ := fnLoadCursorW.Call(0, gIDCArrow)
	hIconBig, hIconSm := crearIconosPikachu()
	className := utf16Ptr("BinolsParallelDlgClass")
	wc := gWndClassExW{
		cbSize:        uint32(unsafe.Sizeof(gWndClassExW{})),
		style:         0x0008, // CS_DBLCLKS
		lpfnWndProc:   syscall.NewCallback(guiParallelDlgWndProc),
		hInstance:     g.hInst,
		hIcon:         hIconBig,
		hCursor:       syscall.Handle(hCur),
		hbrBackground: g.brushBg,
		lpszClassName: className,
		hIconSm:       hIconSm,
	}
	fnRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	style := uint32(gWSOverlappedWindow | gWSVisible | gWSClipChildren)
	dw, dh := ajustarTamanoVentanaCliente(620, 444, style, 0)
	dx, dy := centrarVentanaSobrePadre(g.hwnd, dw, dh)

	hwnd, _, _ := fnCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(utf16Ptr(tr("par_dlg_title", "Mapas paralelos (copias gemelas)")))),
		uintptr(style),
		uintptr(dx), uintptr(dy), uintptr(dw), uintptr(dh),
		uintptr(g.hwnd), 0, uintptr(g.hInst), 0,
	)
	if hwnd == 0 {
		return
	}
	activarBarraTituloOscura(syscall.Handle(hwnd))
	aplicarIconoVentanaPikachu(syscall.Handle(hwnd), hIconBig, hIconSm)

	st := &parallelDialogState{
		parent:   g,
		hwnd:     syscall.Handle(hwnd),
		listRect: gRect{Left: 16, Top: 116, Right: 604, Bottom: 390},
	}
	activeParallelDlg = st

	mk := func(cls, txt string, style uint32, id uintptr, x, y, w, h int32, font syscall.Handle) syscall.Handle {
		ch, _, _ := fnCreateWindowExW.Call(
			0, uintptr(unsafe.Pointer(utf16Ptr(cls))), uintptr(unsafe.Pointer(utf16Ptr(txt))),
			uintptr(style), uintptr(x), uintptr(y), uintptr(w), uintptr(h),
			hwnd, id, uintptr(g.hInst), 0,
		)
		if ch != 0 && font != 0 {
			fnSendMessageW.Call(ch, gWMSetFont, uintptr(font), 1)
		}
		return syscall.Handle(ch)
	}
	lblS := uint32(gWSChild | gWSVisible | gSSLeft | 0x0080)
	edtS := uint32(gWSChild | gWSVisible | gWSTabStop | gWSBorder | gESAutoHScroll)
	btnS := uint32(gWSChild | gWSVisible | gWSTabStop | gBSOwnerDraw)

	addrDisp := uint64(0)
	if c.Address != nil {
		addrDisp = *c.Address
	}
	rows, cols, _, _ := mapCellDimsAndSpan(c)
	masterTxt := fmt.Sprintf(tr("par_master_fmt", "Maestro: %s (%dx%d) @ 0x%06X"), c.Nombre, rows, cols, addrDisp)
	st.lblMaster = mk("STATIC", masterTxt, lblS, 0, 16, 12, 588, 22, g.fontMono)

	st.lblTol = mk("STATIC", tr("par_tol_lbl", "Tolerancia (%):"), lblS, 0, 16, 46, 128, 20, g.fontUI)
	st.edtTol = mk("EDIT", "5", edtS, 0, 148, 42, 68, 26, g.fontMono)
	st.btnScan = mk("BUTTON", tr("par_btn_scan", "Buscar paralelos"), btnS, idParScan, 224, 42, 180, 26, g.fontUI)

	syncLbl := tr("par_sync_off", "Sync en vivo: OFF")
	if g.parallelSyncEnabled {
		syncLbl = tr("par_sync_on", "Sync en vivo: ON")
	}
	st.btnSync = mk("BUTTON", syncLbl, btnS, idParSyncTgl, 412, 42, 192, 26, g.fontUI)

	st.lblMode = mk("STATIC", tr("par_mode_lbl", "Modo sync:"), lblS, 0, 16, 82, 128, 20, g.fontUI)
	modeLbl := tr("par_mode_delta", "Δ absoluto (valor + Δ)")
	if g.parallelSyncMode == 1 {
		modeLbl = tr("par_mode_pct", "% relativo (valor × %)")
	}
	st.btnMode = mk("BUTTON", modeLbl, btnS, idParModeBtn, 148, 78, 256, 26, g.fontUI)
	st.btnClone = mk("BUTTON", tr("par_btn_clone", "Clonar mapa ahora"), btnS, idParCloneBtn, 412, 78, 192, 26, g.fontUI)

	st.lblStatus = mk("STATIC", "", lblS, 0, 16, 404, 444, 22, g.fontUI)
	st.btnClose = mk("BUTTON", tr("btn_close", "Cerrar"), btnS, idParClose, 480, 400, 124, 30, g.fontUI)

	st.relayout()
	// Búsqueda automática inicial con tolerancia 5%
	st.ejecutarBusqueda()
}

func (st *parallelDialogState) visibleRows() int {
	if st == nil {
		return 1
	}
	vis := int((st.listRect.Bottom - (st.listRect.Top + 26)) / 24)
	if vis < 1 {
		vis = 1
	}
	return vis
}

func (st *parallelDialogState) relayout() {
	if st == nil || st.hwnd == 0 {
		return
	}
	var rc gRect
	fnGetClientRect.Call(uintptr(st.hwnd), uintptr(unsafe.Pointer(&rc)))
	cw := rc.Right - rc.Left
	ch := rc.Bottom - rc.Top
	if cw < 320 || ch < 240 {
		return
	}
	const (
		pad    = int32(16)
		gap    = int32(8)
		lblW   = int32(128)
		tolW   = int32(68)
		closeW = int32(124)
	)
	innerW := cw - 2*pad

	fnMoveWindow.Call(uintptr(st.lblMaster), uintptr(pad), 12, uintptr(innerW), 22, 1)

	fnMoveWindow.Call(uintptr(st.lblTol), uintptr(pad), 46, uintptr(lblW), 20, 1)
	tolX := pad + lblW + 4
	fnMoveWindow.Call(uintptr(st.edtTol), uintptr(tolX), 42, uintptr(tolW), 26, 1)
	scanX := tolX + tolW + gap
	rem2 := (cw - pad) - scanX - gap
	if rem2 < 180 {
		rem2 = 180
	}
	scanW := (rem2 * 48) / 100
	syncW := rem2 - scanW
	fnMoveWindow.Call(uintptr(st.btnScan), uintptr(scanX), 42, uintptr(scanW), 26, 1)
	fnMoveWindow.Call(uintptr(st.btnSync), uintptr(scanX+scanW+gap), 42, uintptr(syncW), 26, 1)

	fnMoveWindow.Call(uintptr(st.lblMode), uintptr(pad), 82, uintptr(lblW), 20, 1)
	modeX := pad + lblW + 4
	rem3 := (cw - pad) - modeX - gap
	if rem3 < 200 {
		rem3 = 200
	}
	cloneW := syncW
	if cloneW < 156 {
		cloneW = 156
	}
	if cloneW > rem3-140 {
		cloneW = rem3 / 2
	}
	modeW := rem3 - cloneW
	fnMoveWindow.Call(uintptr(st.btnMode), uintptr(modeX), 78, uintptr(modeW), 26, 1)
	fnMoveWindow.Call(uintptr(st.btnClone), uintptr(modeX+modeW+gap), 78, uintptr(cloneW), 26, 1)

	footBtnY := ch - 44
	statusW := innerW - closeW - 12
	if statusW < 120 {
		statusW = 120
	}
	fnMoveWindow.Call(uintptr(st.lblStatus), uintptr(pad), uintptr(footBtnY+5), uintptr(statusW), 22, 1)
	fnMoveWindow.Call(uintptr(st.btnClose), uintptr(cw-pad-closeW), uintptr(footBtnY), uintptr(closeW), 30, 1)

	listBot := footBtnY - 10
	if listBot < 180 {
		listBot = 180
	}
	st.listRect = gRect{Left: pad, Top: 116, Right: cw - pad, Bottom: listBot}
	st.scroll = clampScrollPos(st.scroll, st.visibleRows(), len(st.matches))
	fnInvalidateRect.Call(uintptr(st.hwnd), 0, 0)
}

func (st *parallelDialogState) ejecutarBusqueda() {
	if st == nil || st.parent == nil {
		return
	}
	g := st.parent
	if g.ecu == nil || g.img == nil || g.selCharIdx < 0 {
		return
	}
	tol, err := parsearFloatFlexible(getCtrlText(st.edtTol))
	if err != nil || tol < 0 {
		tol = 5.0
	}
	c := &g.ecu.Caracteristicas[g.selCharIdx]
	st.matches = buscarMapasParalelos(g.img, g.ecu, c, tol)
	st.scroll = 0
	g.sincronizarEnlacesParalelos(st.matches)
	setCtrlText(st.lblStatus, fmt.Sprintf(tr("par_found_fmt", "%d mapa(s) paralelo(s) encontrados (tol %.1f%%)"), len(st.matches), tol))
	fnInvalidateRect.Call(uintptr(st.hwnd), 0, 0)
}

func guiParallelDlgWndProc(hwnd syscall.Handle, msg uint32, wParam, lParam uintptr) uintptr {
	switch msg {
	case gWMGetMinMaxInfo:
		if lParam != 0 {
			mmi := (*aiMinMaxInfo)(ptrFromLParam(lParam))
			mmi.MinTrackSize.X = 560
			mmi.MinTrackSize.Y = 380
			return 0
		}
	case gWMSize:
		if activeParallelDlg != nil && activeParallelDlg.hwnd == hwnd {
			activeParallelDlg.relayout()
			return 0
		}
	case gWMEraseBkgnd:
		return 1
	case gWMPaint:
		var ps gPaintStruct
		hdc, _, _ := fnBeginPaint.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&ps)))
		if hdc != 0 {
			var rc gRect
			fnGetClientRect.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&rc)))
			w, h := rc.Right-rc.Left, rc.Bottom-rc.Top
			if w > 0 && h > 0 {
				memDC, _, _ := fnCreateCompatibleDC.Call(hdc)
				memBmp, _, _ := fnCreateCompatibleBitmap.Call(hdc, uintptr(w), uintptr(h))
				oldBmp, _, _ := fnSelectObject.Call(memDC, memBmp)
				dc := syscall.Handle(memDC)
				th := currentTheme()
				fillSolidRect(dc, 0, 0, w, h, th.Bg.r, th.Bg.g, th.Bg.b)

				if activeParallelDlg != nil && activeParallelDlg.hwnd == hwnd {
					st := activeParallelDlg
					lr := st.listRect
					listBg := darkenRGB(th.Bg, 0.14)
					fillSolidRect(dc, lr.Left, lr.Top, lr.Right, lr.Bottom, listBg.r, listBg.g, listBg.b)
					frameSolidRect(dc, lr.Left, lr.Top, lr.Right, lr.Bottom, th.Border.r, th.Border.g, th.Border.b)

					// Cabecera de lista
					fillSolidRect(dc, lr.Left+1, lr.Top+1, lr.Right-1, lr.Top+24, th.Panel.r, th.Panel.g, th.Panel.b)
					drawLine(dc, lr.Left+1, lr.Top+24, lr.Right-1, lr.Top+24, 1, th.Border.r, th.Border.g, th.Border.b)
					drawTextAt(dc, st.parent.fontMono, tr("par_list_hdr", "Sel  | Dirección  | Simil. | Mapa / Etiqueta"), lr.Left+8, lr.Top+1, lr.Right-18, lr.Top+24, th.Muted.r, th.Muted.g, th.Muted.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000)

					visRows := st.visibleRows()
					st.scroll = clampScrollPos(st.scroll, visRows, len(st.matches))
					needSB := len(st.matches) > visRows
					contentR := lr.Right - 2
					if needSB {
						contentR = lr.Right - 16
					}

					if len(st.matches) == 0 {
						st.vScroll.visible = false
						drawTextAt(dc, st.parent.fontUI, tr("par_none", "No se encontraron mapas paralelos con esta tolerancia."), lr.Left+12, lr.Top+34, lr.Right-12, lr.Bottom-8, th.Muted.r, th.Muted.g, th.Muted.b, gDTLeft|gDTVCenter|gDTSingleLine)
					} else {
						rowH := int32(24)
						for vi := 0; vi < visRows; vi++ {
							idx := st.scroll + vi
							if idx >= len(st.matches) {
								break
							}
							m := st.matches[idx]
							y1 := lr.Top + 26 + int32(vi)*rowH
							y2 := y1 + rowH
							if y2 > lr.Bottom-1 {
								break
							}
							if m.Selected {
								selBg := blendRGB(th.Panel, th.Accent, 0.16)
								fillSolidRect(dc, lr.Left+2, y1, contentR, y2-1, selBg.r, selBg.g, selBg.b)
							} else if vi%2 == 1 {
								alt := blendRGB(listBg, th.Panel, 0.45)
								fillSolidRect(dc, lr.Left+2, y1, contentR, y2-1, alt.r, alt.g, alt.b)
							}
							chk := "[ ]"
							if m.Selected {
								chk = "[x]"
							}
							line := fmt.Sprintf(" %s | 0x%06X   | %5.1f%% | %s", chk, m.Addr+st.parent.displayOffset, m.SimilarityPct, m.Name)
							fg := th.Text
							if !m.Selected {
								fg = th.Muted
							}
							drawTextAt(dc, st.parent.fontMono, line, lr.Left+6, y1, contentR-4, y2, fg.r, fg.g, fg.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000)
						}
						if needSB {
							st.vScroll.Draw(dc, lr.Right-15, lr.Top+25, lr.Right-1, lr.Bottom-1, st.scroll, visRows, len(st.matches))
						} else {
							st.vScroll.visible = false
						}
					}
				}
				fnBitBlt.Call(hdc, 0, 0, uintptr(w), uintptr(h), memDC, 0, 0, gSRCCOPY)
				fnSelectObject.Call(memDC, oldBmp)
				fnDeleteObject.Call(memBmp)
				fnDeleteDC.Call(memDC)
			}
			fnEndPaint.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&ps)))
			return 0
		}
	case gWMMouseMove:
		if activeParallelDlg != nil && activeParallelDlg.hwnd == hwnd {
			st := activeParallelDlg
			y := int32(int16((lParam >> 16) & 0xFFFF))
			if handled, newPos := st.vScroll.OnMouseMove(y); handled {
				if newPos != st.scroll {
					st.scroll = newPos
					fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
				}
				return 0
			}
		}
	case gWMLButtonUp:
		if activeParallelDlg != nil && activeParallelDlg.hwnd == hwnd {
			if activeParallelDlg.vScroll.OnLButtonUp() {
				fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
				return 0
			}
		}
	case gWMLButtonDown:
		if activeParallelDlg != nil && activeParallelDlg.hwnd == hwnd {
			st := activeParallelDlg
			x := int32(int16(lParam & 0xFFFF))
			y := int32(int16((lParam >> 16) & 0xFFFF))
			if handled, newPos := st.vScroll.OnLButtonDown(hwnd, x, y); handled {
				st.scroll = newPos
				fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
				return 0
			}
			lr := st.listRect
			contentR := lr.Right
			if st.vScroll.visible {
				contentR = st.vScroll.rect.Left
			}
			if x >= lr.Left && x < contentR && y >= lr.Top+26 && y < lr.Bottom {
				idx := st.scroll + int((y-(lr.Top+26))/24)
				if idx >= 0 && idx < len(st.matches) {
					st.matches[idx].Selected = !st.matches[idx].Selected
					st.parent.sincronizarEnlacesParalelos(st.matches)
					fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
				}
			}
			return 0
		}
	case gWMLButtonDbl:
		if activeParallelDlg != nil && activeParallelDlg.hwnd == hwnd {
			st := activeParallelDlg
			x := int32(int16(lParam & 0xFFFF))
			y := int32(int16((lParam >> 16) & 0xFFFF))
			lr := st.listRect
			contentR := lr.Right
			if st.vScroll.visible {
				contentR = st.vScroll.rect.Left
			}
			if x >= lr.Left && x < contentR && y >= lr.Top+26 && y < lr.Bottom {
				idx := st.scroll + int((y-(lr.Top+26))/24)
				if idx >= 0 && idx < len(st.matches) {
					m := st.matches[idx]
					st.parent.hexCentrarEnDireccion(m.Addr, m.Addr)
					st.parent.seleccionarTab(3)
					st.parent.actualizarTituloYEstado(fmt.Sprintf("Parallel -> 0x%06X (%s, %.1f%%)", m.Addr+st.parent.displayOffset, m.Name, m.SimilarityPct))
				}
			}
			return 0
		}
	case 0x020A: // WM_MOUSEWHEEL
		if activeParallelDlg != nil && activeParallelDlg.hwnd == hwnd {
			st := activeParallelDlg
			delta := int16((wParam >> 16) & 0xFFFF)
			visRows := st.visibleRows()
			next := st.scroll
			if delta > 0 {
				next -= 3
			} else if delta < 0 {
				next += 3
			}
			next = clampScrollPos(next, visRows, len(st.matches))
			if next != st.scroll {
				st.scroll = next
				fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			}
			return 0
		}
	case gWMDrawItem:
		if activeParallelDlg != nil && activeParallelDlg.parent != nil && lParam != 0 {
			st := activeParallelDlg
			dis := (*drawItemStruct)(ptrFromLParam(lParam))
			switch dis.ctlID {
			case idParModeBtn:
				dibujarComboDialogoOscuro(dis, st.parent.fontUI)
			case idParSyncTgl:
				dibujarBotonDialogoOscuro(dis, st.parent.parallelSyncEnabled, false, st.parent.fontUI)
			case idParScan, idParCloneBtn:
				dibujarBotonDialogoOscuro(dis, dis.ctlID == idParCloneBtn, false, st.parent.fontUI)
			default:
				dibujarBotonDialogoOscuro(dis, false, false, st.parent.fontUI)
			}
			return 1
		}
	case gWMCtlColorStatic:
		if activeParallelDlg != nil && activeParallelDlg.parent != nil {
			th := currentTheme()
			fg := th.Text
			if syscall.Handle(lParam) == activeParallelDlg.lblStatus {
				fg = th.Muted
			}
			fnSetTextColor.Call(wParam, gRGB(fg.r, fg.g, fg.b))
			fnSetBkColor.Call(wParam, gRGB(th.Bg.r, th.Bg.g, th.Bg.b))
			return uintptr(activeParallelDlg.parent.brushBg)
		}
	case gWMCtlColorEdit:
		if activeParallelDlg != nil && activeParallelDlg.parent != nil {
			th := currentTheme()
			edBg := darkenRGB(th.Bg, 0.12)
			fnSetTextColor.Call(wParam, gRGB(th.Text.r, th.Text.g, th.Text.b))
			fnSetBkColor.Call(wParam, gRGB(edBg.r, edBg.g, edBg.b))
			return uintptr(activeParallelDlg.parent.brushEditor)
		}
	case gWMCommand:
		if activeParallelDlg != nil && activeParallelDlg.hwnd == hwnd {
			st := activeParallelDlg
			g := st.parent
			id := uint32(wParam & 0xFFFF)
			switch id {
			case idParScan:
				st.ejecutarBusqueda()
				return 0
			case idParSyncTgl:
				g.parallelSyncEnabled = !g.parallelSyncEnabled
				g.sincronizarEnlacesParalelos(st.matches)
				if g.parallelSyncEnabled {
					setCtrlText(st.btnSync, tr("par_sync_on", "Sync en vivo: ON"))
					g.actualizarTituloYEstado(fmt.Sprintf(tr("st_par_sync_on", "Sync mapas paralelos ON (%d mapa(s) enlazados)"), len(g.parallelLinkedAddrs)))
				} else {
					setCtrlText(st.btnSync, tr("par_sync_off", "Sync en vivo: OFF"))
					g.actualizarTituloYEstado(tr("st_par_sync_off", "Sync mapas paralelos OFF"))
				}
				fnInvalidateRect.Call(uintptr(st.btnSync), 0, 1)
				return 0
			case idParModeBtn:
				items := []darkMenuItem{
					{id: idParModeItem0, label: tr("par_mode_delta", "Δ absoluto (valor + Δ)"), checked: g.parallelSyncMode == 0},
					{id: idParModeItem1, label: tr("par_mode_pct", "% relativo (valor × %)"), checked: g.parallelSyncMode == 1},
				}
				g.mostrarPopupOscuroDialogo(hwnd, st.btnMode, idParModeBtn, items)
				return 0
			case idParModeItem0:
				g.parallelSyncMode = 0
				setCtrlText(st.btnMode, tr("par_mode_delta", "Δ absoluto (valor + Δ)"))
				fnInvalidateRect.Call(uintptr(st.btnMode), 0, 1)
				return 0
			case idParModeItem1:
				g.parallelSyncMode = 1
				setCtrlText(st.btnMode, tr("par_mode_pct", "% relativo (valor × %)"))
				fnInvalidateRect.Call(uintptr(st.btnMode), 0, 1)
				return 0
			case idParCloneBtn:
				var addrs []uint64
				for _, m := range st.matches {
					if m.Selected {
						addrs = append(addrs, m.Addr)
					}
				}
				if len(addrs) == 0 {
					setCtrlText(st.lblStatus, tr("par_select_one", "Selecciona al menos un mapa paralelo en la lista."))
					return 0
				}
				nCells, err := g.clonarMapaMaestroAParalelos(addrs)
				if err != nil {
					setCtrlText(st.lblStatus, err.Error())
				} else {
					msg := fmt.Sprintf(tr("st_par_cloned", "Mapa clonado a %d mapa(s) paralelo(s) (%d celdas, Undo Ctrl+Z)"), len(addrs), nCells)
					setCtrlText(st.lblStatus, msg)
					g.actualizarTituloYEstado(msg)
				}
				return 0
			case idParClose:
				fnDestroyWindow.Call(uintptr(hwnd))
				return 0
			}
		}
	case gWMClose:
		fnDestroyWindow.Call(uintptr(hwnd))
		return 0
	case gWMDestroy:
		if activeParallelDlg != nil && activeParallelDlg.hwnd == hwnd {
			activeParallelDlg = nil
		}
		return 0
	}
	r, _, _ := fnDefWindowProcW.Call(uintptr(hwnd), uintptr(msg), wParam, lParam)
	return r
}
