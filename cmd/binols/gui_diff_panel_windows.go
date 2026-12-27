//go:build windows

// Live docked "Differences (N)" panel for Binols 7.2.2 (WinOLS 5 parity G-P0-1):
//   - Toggleable right docked panel (shortcut 'U' or Edit -> Differences panel)
//   - 6-column live table (#, Addr, Ori, Cur, Delta, Delta%) with From-addr & Max filters
//   - Double-click jumps directly to the cell/map (Table 2D) or Hexdump address
//   - Quick edit bar (+1, -1, Orig, +100, -100) on the selected difference with atomic Undo
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package main

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"unsafe"

	"binols"
)

const (
	idMenuDiffPanel = 1130
	idCtrlDiffPanel = 2020
	idDiffEdtFrom   = 2021
	idDiffEdtMax    = 2022
	idDiffBtnApply  = 2023
	idDiffBtnClose  = 2024
	idDiffBtnPlus1  = 2025
	idDiffBtnMinus1 = 2026
	idDiffBtnOrig   = 2027
	idDiffBtnP100   = 2028
	idDiffBtnM100   = 2029

	diffPanelWidth = 336
	diffRowH       = 22
	diffHdrTopY    = 62
	diffHdrH       = 24
	diffFootH      = 36
)

// diffPanelEntry representa una celda/unidad modificada entre g.imgOrig y g.img.
type diffPanelEntry struct {
	Index     int
	Addr      uint64
	Size      int
	Format    binols.ValueFormat
	ByteOrder string
	MapIdx    int // -1 si no pertenece a ningún mapa conocido
	MapName   string
	OrigVal   float64
	CurVal    float64
	Delta     float64
	DeltaPct  float64
	OrigText  string
	CurText   string
	DeltaText string
	PctText   string
}

var (
	diffPanelRegOnce sync.Once
	diffPanelSB      darkVScrollBar
)

func registerDiffPanelClass(hInst syscall.Handle) {
	diffPanelRegOnce.Do(func() {
		hCur, _, _ := fnLoadCursorW.Call(0, gIDCArrow)
		wc := gWndClassExW{
			cbSize:        uint32(unsafe.Sizeof(gWndClassExW{})),
			style:         0x0008, // CS_DBLCLKS
			lpfnWndProc:   syscall.NewCallback(guiDiffPanelWndProc),
			hInstance:     hInst,
			hCursor:       syscall.Handle(hCur),
			hbrBackground: 0,
			lpszClassName: utf16Ptr("BinolsDiffPanelClass"),
		}
		fnRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
	})
}

func (g *guiAppState) crearControlesPanelDiferencias() {
	registerDiffPanelClass(g.hInst)
	g.diffPanelMaxRows = 20000
	g.diffPanelSel = -1
	g.diffPanelHover = -1

	g.diffPanel = g.mkCtrl(0, "BinolsDiffPanelClass", "", gWSChild|gWSClipChildren, idCtrlDiffPanel, g.fontUI)
	if g.diffPanel == 0 {
		return
	}
	mkChild := func(cls, txt string, style uint32, id uintptr, font syscall.Handle) syscall.Handle {
		hw, _, _ := fnCreateWindowExW.Call(
			0,
			uintptr(unsafe.Pointer(utf16Ptr(cls))),
			uintptr(unsafe.Pointer(utf16Ptr(txt))),
			uintptr(style),
			0, 0, 60, 24,
			uintptr(g.diffPanel), id, uintptr(g.hInst), 0,
		)
		if hw != 0 && font != 0 {
			fnSendMessageW.Call(hw, gWMSetFont, uintptr(font), 1)
		}
		return syscall.Handle(hw)
	}
	btnStyle := uint32(gWSChild | gWSVisible | gWSTabStop | gBSOwnerDraw)
	edtStyle := uint32(gWSChild | gWSVisible | gWSTabStop | gWSBorder | gESAutoHScroll)

	g.diffBtnClose = mkChild("BUTTON", "×", btnStyle, idDiffBtnClose, g.fontBold)
	g.diffEdtFrom = mkChild("EDIT", "0", edtStyle, idDiffEdtFrom, g.fontMono)
	g.diffEdtMax = mkChild("EDIT", "20000", edtStyle, idDiffEdtMax, g.fontMono)
	g.diffBtnApply = mkChild("BUTTON", tr("diff_filter_btn", "Filtrar"), btnStyle, idDiffBtnApply, g.fontUI)

	g.diffBtnP1 = mkChild("BUTTON", "+1", btnStyle, idDiffBtnPlus1, g.fontMono)
	g.diffBtnM1 = mkChild("BUTTON", "-1", btnStyle, idDiffBtnMinus1, g.fontMono)
	g.diffBtnOrig = mkChild("BUTTON", tr("diff_btn_orig", "Orig"), btnStyle, idDiffBtnOrig, g.fontUI)
	g.diffBtnP100 = mkChild("BUTTON", "+100", btnStyle, idDiffBtnP100, g.fontMono)
	g.diffBtnM100 = mkChild("BUTTON", "-100", btnStyle, idDiffBtnM100, g.fontMono)
}

func (g *guiAppState) layoutPanelDiferencias(x, y, w, h int) {
	if g.diffPanel == 0 {
		return
	}
	if !g.diffPanelVisible || w < 180 || h < 140 {
		fnShowWindow.Call(uintptr(g.diffPanel), gSWHide)
		return
	}
	fnShowWindow.Call(uintptr(g.diffPanel), gSWShow)
	fnMoveWindow.Call(uintptr(g.diffPanel), uintptr(x), uintptr(y), uintptr(w), uintptr(h), 1)

	// Botón cerrar en cabecera
	fnMoveWindow.Call(uintptr(g.diffBtnClose), uintptr(w-30), 4, 24, 22, 1)

	// Fila de filtros (y=30..56): Desde [edit] Máx [edit] [Filtrar]
	fnMoveWindow.Call(uintptr(g.diffEdtFrom), 64, 30, 76, 26, 1)
	fnMoveWindow.Call(uintptr(g.diffEdtMax), 184, 30, 66, 26, 1)
	btnW := w - 256 - 6
	if btnW < 54 {
		btnW = 54
	}
	fnMoveWindow.Call(uintptr(g.diffBtnApply), 256, 30, uintptr(btnW), 26, 1)

	// Barra inferior de 5 botones rápidos (+1, -1, Orig, +100, -100)
	fy := h - diffFootH + 4
	btns := []syscall.Handle{g.diffBtnP1, g.diffBtnM1, g.diffBtnOrig, g.diffBtnP100, g.diffBtnM100}
	gap := 4
	avail := w - 12 - gap*(len(btns)-1)
	bx := 6
	for i, bh := range btns {
		bw := avail / len(btns)
		if i == len(btns)-1 {
			bw = (w - 6) - bx
		}
		fnMoveWindow.Call(uintptr(bh), uintptr(bx), uintptr(fy), uintptr(bw), 28, 1)
		bx += bw + gap
	}
	fnInvalidateRect.Call(uintptr(g.diffPanel), 0, 1)
}

func (g *guiAppState) togglePanelDiferencias() {
	g.diffPanelVisible = !g.diffPanelVisible
	if g.diffPanelVisible {
		g.recalcularListaDiferencias()
	}
	g.layout()
	if g.diffPanelVisible {
		g.actualizarTituloYEstado(fmt.Sprintf(tr("st_diff_panel_open", "Panel Diferencias: %d cambio(s)"), len(g.diffEntries)))
	}
}

func (g *guiAppState) leerFiltrosPanelDiferencias() {
	if g.diffEdtFrom != 0 {
		s := strings.TrimSpace(getCtrlText(g.diffEdtFrom))
		s = strings.TrimPrefix(strings.TrimPrefix(s, "0x"), "0X")
		if s == "" {
			g.diffPanelFromAddr = 0
		} else if v, err := strconv.ParseUint(s, 16, 64); err == nil {
			g.diffPanelFromAddr = v
		}
	}
	if g.diffEdtMax != 0 {
		s := strings.TrimSpace(getCtrlText(g.diffEdtMax))
		if v, err := strconv.Atoi(s); err == nil && v > 0 {
			if v > 100000 {
				v = 100000
			}
			g.diffPanelMaxRows = v
		} else {
			g.diffPanelMaxRows = 20000
		}
	}
}

// mapSpanIndex permite resolver en O(log N) o barrido rápido si una dirección cae dentro de un mapa conocido.
type mapSpanInfo struct {
	start     uint64
	end       uint64 // exclusive
	mapIdx    int
	name      string
	format    binols.ValueFormat
	byteOrder string
	size      int
	cm        *binols.CompuMethod
}

func (g *guiAppState) construirSpansMapas() []mapSpanInfo {
	if g.ecu == nil || g.img == nil {
		return nil
	}
	spans := make([]mapSpanInfo, 0, len(g.ecu.Caracteristicas))
	for i := range g.ecu.Caracteristicas {
		c := &g.ecu.Caracteristicas[i]
		if c.Address == nil {
			continue
		}
		off, ok := g.ecu.ResolverDireccion(g.img, *c.Address)
		if !ok {
			continue
		}
		sz := c.Format.Tamano()
		if sz <= 0 {
			sz = 1
		}
		total := 1
		for _, d := range c.Dims {
			if d > 0 {
				total *= d
			}
		}
		var cmPtr *binols.CompuMethod
		if g.viewPhys && c.Conversion != "" && g.ecu.CompuMethods != nil {
			if cm, okCM := g.ecu.CompuMethods[c.Conversion]; okCM {
				mc := cm
				cmPtr = &mc
			}
		}
		spans = append(spans, mapSpanInfo{
			start:     off,
			end:       off + uint64(total*sz),
			mapIdx:    i,
			name:      c.Nombre,
			format:    c.Format,
			byteOrder: c.ByteOrder,
			size:      sz,
			cm:        cmPtr,
		})
	}
	return spans
}

func leerValorEnBytes(buf []byte, off int, fmtVal binols.ValueFormat, byteOrder string) (float64, bool) {
	sz := fmtVal.Tamano()
	if off < 0 || off+sz > len(buf) {
		return 0, false
	}
	tmp := binols.MemoryImage{
		Segmentos: []binols.Segmento{{Inicio: 0, Bytes: buf[off : off+sz]}},
	}
	v, err := binols.LeerValor(&tmp, 0, fmtVal, byteOrder, sz)
	if err != nil {
		return 0, false
	}
	if v.Kind == binols.ValorReal {
		return v.Real, true
	}
	return float64(v.Entero), true
}

func (g *guiAppState) formatoDefectoDiff() (binols.ValueFormat, string) {
	order := "MSB_FIRST" // LoHi en convención interna Binols
	if g.viewBigEnd {
		order = "MSB_LAST"
	}
	if g.viewFloat {
		return binols.FormatFloat, order
	}
	switch g.viewBits {
	case 16:
		if g.viewSigned {
			return binols.FormatSWord, order
		}
		return binols.FormatUWord, order
	case 32:
		if g.viewSigned {
			return binols.FormatSLong, order
		}
		return binols.FormatULong, order
	default:
		if g.viewSigned {
			return binols.FormatSByte, order
		}
		return binols.FormatUByte, order
	}
}

func formatearNumDiff(v float64, fmtVal binols.ValueFormat, cm *binols.CompuMethod, forceSign bool) string {
	if cm != nil {
		dec := cm.Decimales()
		if forceSign {
			return fmt.Sprintf("%+.*f", dec, v)
		}
		return fmt.Sprintf("%.*f", dec, v)
	}
	if fmtVal == binols.FormatFloat || fmtVal == binols.FormatDouble {
		if forceSign {
			return fmt.Sprintf("%+.3g", v)
		}
		return fmt.Sprintf("%.3g", v)
	}
	iv := int64(math.Round(v))
	if forceSign {
		return fmt.Sprintf("%+d", iv)
	}
	return fmt.Sprintf("%d", iv)
}

// recalcularListaDiferencias reconstruye g.diffEntries comparando g.img contra g.imgOrig.
func (g *guiAppState) recalcularListaDiferencias() {
	g.diffEntries = nil
	if g.img == nil || len(g.imgOrig) == 0 {
		g.diffPanelSel = -1
		g.diffPanelScroll = 0
		if g.diffPanel != 0 && g.diffPanelVisible {
			fnInvalidateRect.Call(uintptr(g.diffPanel), 0, 0)
		}
		return
	}
	maxRows := g.diffPanelMaxRows
	if maxRows <= 0 {
		maxRows = 20000
	}
	base := g.hexOriginAddr()
	curBytes := g.img.ABin()
	n := len(curBytes)
	if len(g.imgOrig) < n {
		n = len(g.imgOrig)
	}
	spans := g.construirSpansMapas()
	defFmt, defOrd := g.formatoDefectoDiff()

	buscarSpan := func(addr uint64) *mapSpanInfo {
		for i := range spans {
			if addr >= spans[i].start && addr < spans[i].end {
				return &spans[i]
			}
		}
		return nil
	}

	entries := make([]diffPanelEntry, 0, 128)
	i := 0
	if g.diffPanelFromAddr > base {
		startRel := int(g.diffPanelFromAddr - base)
		if startRel > n {
			startRel = n
		}
		i = startRel
	}

	for i < n && len(entries) < maxRows {
		origB, okO := g.origByteAt(i)
		if !okO || curBytes[i] == origB {
			i++
			continue
		}
		abs := base + uint64(i)
		sp := buscarSpan(abs)

		var fmtVal binols.ValueFormat
		var ord string
		var sz int
		var alignedRel int
		var mapIdx int = -1
		var mapName string
		var cm *binols.CompuMethod

		if sp != nil {
			fmtVal = sp.format
			ord = sp.byteOrder
			sz = sp.size
			cellOffset := ((abs - sp.start) / uint64(sz)) * uint64(sz)
			alignedAddr := sp.start + cellOffset
			if alignedAddr < base {
				alignedRel = i
			} else {
				alignedRel = int(alignedAddr - base)
			}
			mapIdx = sp.mapIdx
			mapName = sp.name
			cm = sp.cm
		} else {
			fmtVal = defFmt
			ord = defOrd
			sz = fmtVal.Tamano()
			if sz < 1 {
				sz = 1
			}
			alignedRel = (i / sz) * sz
		}
		if alignedRel+sz > n {
			sz = 1
			fmtVal = binols.FormatUByte
			alignedRel = i
		}
		cellAddr := base + uint64(alignedRel)
		// Evitar duplicar si el byte anterior del mismo multi-byte ya se registró
		if len(entries) > 0 && entries[len(entries)-1].Addr == cellAddr {
			i = alignedRel + sz
			continue
		}

		// Leer original (aplicando diffOffset si está activo)
		origSlice := make([]byte, sz)
		okOrig := true
		for k := 0; k < sz; k++ {
			b, okB := g.origByteAt(alignedRel + k)
			if !okB {
				okOrig = false
				break
			}
			origSlice[k] = b
		}
		if !okOrig {
			i = alignedRel + sz
			continue
		}
		origRaw, ok1 := leerValorEnBytes(origSlice, 0, fmtVal, ord)
		curRaw, ok2 := leerValorEnBytes(curBytes, alignedRel, fmtVal, ord)
		if !ok1 || !ok2 {
			i = alignedRel + sz
			continue
		}
		origVal := origRaw
		curVal := curRaw
		if cm != nil {
			origVal = cm.AValorFisico(origRaw)
			curVal = cm.AValorFisico(curRaw)
		}
		delta := curVal - origVal
		var pct float64
		if math.Abs(origVal) > 1e-9 {
			pct = (delta / math.Abs(origVal)) * 100.0
		} else if math.Abs(delta) > 1e-9 {
			if delta > 0 {
				pct = 100.0
			} else {
				pct = -100.0
			}
		}

		entries = append(entries, diffPanelEntry{
			Index:     len(entries) + 1,
			Addr:      cellAddr,
			Size:      sz,
			Format:    fmtVal,
			ByteOrder: ord,
			MapIdx:    mapIdx,
			MapName:   mapName,
			OrigVal:   origVal,
			CurVal:    curVal,
			Delta:     delta,
			DeltaPct:  pct,
			OrigText:  formatearNumDiff(origVal, fmtVal, cm, false),
			CurText:   formatearNumDiff(curVal, fmtVal, cm, false),
			DeltaText: formatearNumDiff(delta, fmtVal, cm, true),
			PctText:   fmt.Sprintf("%+.1f%%", pct),
		})
		i = alignedRel + sz
	}

	g.diffEntries = entries
	if g.diffPanelSel >= len(g.diffEntries) {
		g.diffPanelSel = len(g.diffEntries) - 1
	}
	if g.diffPanelScroll >= len(g.diffEntries) {
		g.diffPanelScroll = 0
	}
	if g.diffPanel != 0 && g.diffPanelVisible {
		fnInvalidateRect.Call(uintptr(g.diffPanel), 0, 0)
	}
}

// saltarADiferenciaPanel navega a la celda o dirección seleccionada en el panel de Diferencias.
func (g *guiAppState) saltarADiferenciaPanel(idx int) {
	if idx < 0 || idx >= len(g.diffEntries) || g.img == nil {
		return
	}
	e := g.diffEntries[idx]
	g.diffPanelSel = idx
	g.hexCentrarEnDireccion(e.Addr, e.Addr+uint64(e.Size-1))
	if mapName, okM := g.seleccionarMapaYCeldasParaDireccion(e.Addr); okM {
		if g.tabActiva > 2 {
			g.seleccionarTab(0)
		} else {
			g.asegurarCelda2DVisible()
			g.sincronizarValorCeldaSeleccionada()
			fnInvalidateRect.Call(uintptr(g.canvas), 0, 0)
		}
		g.actualizarTituloYEstado(fmt.Sprintf(tr("st_diff_panel_jump", "Diff #%d @ %s [%s]: %s -> %s (%s)"),
			e.Index, g.formatDispAddr(e.Addr), mapName, e.OrigText, e.CurText, e.DeltaText))
	} else {
		g.seleccionarTab(3)
		g.actualizarTituloYEstado(fmt.Sprintf(tr("st_diff_panel_jump_hex", "Diff #%d @ %s: %s -> %s (%s)"),
			e.Index, g.formatDispAddr(e.Addr), e.OrigText, e.CurText, e.DeltaText))
	}
	if g.diffPanel != 0 {
		fnInvalidateRect.Call(uintptr(g.diffPanel), 0, 0)
	}
}

// aplicarAccionRapidaPanelDiff aplica +1, -1, +100, -100 o Orig sobre la diferencia seleccionada en el panel.
func (g *guiAppState) aplicarAccionRapidaPanelDiff(delta int64, restoreOrig bool) bool {
	if g.img == nil || g.diffPanelSel < 0 || g.diffPanelSel >= len(g.diffEntries) {
		return false
	}
	e := g.diffEntries[g.diffPanelSel]
	antes, err := g.img.Read(e.Addr, e.Size)
	if err != nil || len(antes) != e.Size {
		return false
	}
	if restoreOrig {
		base := g.hexOriginAddr()
		if e.Addr < base {
			return false
		}
		rel := int(e.Addr - base)
		origSlice := make([]byte, e.Size)
		for k := 0; k < e.Size; k++ {
			b, okB := g.origByteAt(rel + k)
			if !okB {
				return false
			}
			origSlice[k] = b
		}
		if err := g.img.Write(e.Addr, origSlice); err != nil {
			return false
		}
		g.registrarEdicionPatches([]editPatch{{addr: e.Addr, antes: antes, despues: origSlice}},
			fmt.Sprintf("Diff Orig @ 0x%X", e.Addr))
	} else {
		v, err := binols.LeerValor(g.img, e.Addr, e.Format, e.ByteOrder, e.Size)
		if err != nil {
			return false
		}
		var curRaw float64
		if v.Kind == binols.ValorReal {
			curRaw = v.Real
		} else {
			curRaw = float64(v.Entero)
		}
		if _, err := escribirCeldaConFormato(g.img, e.Addr, e.Format, e.ByteOrder, curRaw+float64(delta)); err != nil {
			return false
		}
		despues, err := g.img.Read(e.Addr, e.Size)
		if err != nil {
			return false
		}
		g.registrarEdicionPatches([]editPatch{{addr: e.Addr, antes: antes, despues: despues}},
			fmt.Sprintf("Diff %+d @ 0x%X", delta, e.Addr))
	}
	g.dirty = true
	g.sincronizarValorCeldaSeleccionada()
	if g.canvas != 0 {
		fnInvalidateRect.Call(uintptr(g.canvas), 0, 0)
	}
	return true
}

func (g *guiAppState) pintarPanelDiferencias(hwnd syscall.Handle) {
	var ps gPaintStruct
	hdcRaw, _, _ := fnBeginPaint.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&ps)))
	if hdcRaw == 0 {
		return
	}
	defer fnEndPaint.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&ps)))

	var rc gRect
	fnGetClientRect.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&rc)))
	w := rc.Right - rc.Left
	h := rc.Bottom - rc.Top
	if w <= 0 || h <= 0 {
		return
	}
	memDC, _, _ := fnCreateCompatibleDC.Call(hdcRaw)
	memBmp, _, _ := fnCreateCompatibleBitmap.Call(hdcRaw, uintptr(w), uintptr(h))
	oldBmp, _, _ := fnSelectObject.Call(memDC, memBmp)
	defer func() {
		fnBitBlt.Call(hdcRaw, 0, 0, uintptr(w), uintptr(h), memDC, 0, 0, gSRCCOPY)
		fnSelectObject.Call(memDC, oldBmp)
		fnDeleteObject.Call(memBmp)
		fnDeleteDC.Call(memDC)
	}()
	mdc := syscall.Handle(memDC)

	th := currentTheme()
	fillSolidRect(mdc, 0, 0, w, h, th.Panel.r, th.Panel.g, th.Panel.b)
	frameSolidRect(mdc, 0, 0, w, h, th.Border.r, th.Border.g, th.Border.b)

	// Cabecera título con conteo vivo
	fillSolidRect(mdc, 1, 1, w-1, 28, th.Surface.r, th.Surface.g, th.Surface.b)
	title := fmt.Sprintf(tr("diff_panel_title", "Diferencias (%d)"), len(g.diffEntries))
	drawTextAt(mdc, g.fontBold, title, 8, 2, w-36, 27, th.Text.r, th.Text.g, th.Text.b, gDTLeft|gDTVCenter|gDTSingleLine)

	// Etiquetas de los filtros (y=30..56)
	drawTextAt(mdc, g.fontUI, tr("diff_from_lbl", "Desde:"), 6, 30, 62, 56, th.Muted.r, th.Muted.g, th.Muted.b, gDTLeft|gDTVCenter|gDTSingleLine)
	drawTextAt(mdc, g.fontUI, tr("diff_max_lbl", "Máx:"), 144, 30, 182, 56, th.Muted.r, th.Muted.g, th.Muted.b, gDTLeft|gDTVCenter|gDTSingleLine)

	// Cabecera de columnas (6 cols)
	listTop := int32(diffHdrTopY)
	listBot := h - int32(diffFootH) - 2
	bodyTop := listTop + diffHdrH + 1
	bodyH := listBot - bodyTop
	visRows := int(bodyH / diffRowH)
	if visRows < 1 {
		visRows = 1
	}
	needSB := len(g.diffEntries) > visRows
	sbReserve := int32(4)
	if needSB {
		sbReserve = 16
	}
	rowRight := w - sbReserve
	var colW [6]int32
	if rowRight > 480 {
		availW := rowRight - 4
		colW = [6]int32{
			availW * 8 / 100,
			availW * 20 / 100,
			availW * 18 / 100,
			availW * 18 / 100,
			availW * 18 / 100,
			0,
		}
		colW[5] = availW - (colW[0] + colW[1] + colW[2] + colW[3] + colW[4])
	} else {
		colW = [6]int32{28, 64, 54, 54, 54, (rowRight - 4) - 254}
		if colW[5] < 44 {
			colW[5] = 44
		}
	}
	colHdrs := [6]string{
		"#",
		tr("diff_col_addr", "Dir."),
		tr("diff_col_ori", "Ori"),
		tr("diff_col_cur", "Actual"),
		"Δ",
		"Δ%",
	}
	fillSolidRect(mdc, 2, listTop, w-2, listTop+diffHdrH, th.Bg.r, th.Bg.g, th.Bg.b)
	drawLine(mdc, 2, listTop+diffHdrH, w-2, listTop+diffHdrH, 1, th.Border.r, th.Border.g, th.Border.b)
	cx := int32(4)
	for c := 0; c < 6; c++ {
		align := uint32(gDTRight | gDTVCenter | gDTSingleLine)
		if c <= 1 {
			align = gDTLeft | gDTVCenter | gDTSingleLine
		}
		drawTextAt(mdc, g.fontUI, colHdrs[c], cx+2, listTop, cx+colW[c]-2, listTop+diffHdrH, th.Accent.r, th.Accent.g, th.Accent.b, align)
		cx += colW[c]
	}

	// Cuerpo de filas
	fillSolidRect(mdc, 2, bodyTop, w-2, listBot, th.Bg.r, th.Bg.g, th.Bg.b)
	if len(g.diffEntries) == 0 {
		diffPanelSB.visible = false
		drawTextAt(mdc, g.fontUI, tr("st_no_diff", "No binary differences found"), 10, bodyTop+16, w-10, bodyTop+44, th.Muted.r, th.Muted.g, th.Muted.b, gDTCenter|gDTVCenter|gDTSingleLine)
	} else if bodyH > 0 {
		g.diffPanelScroll = clampScrollPos(g.diffPanelScroll, visRows, len(g.diffEntries))
		for vr := 0; vr < visRows; vr++ {
			idx := g.diffPanelScroll + vr
			if idx >= len(g.diffEntries) {
				break
			}
			e := g.diffEntries[idx]
			ry := bodyTop + int32(vr*diffRowH)
			if idx == g.diffPanelSel {
				bg := blendRGB(th.Bg, th.Accent, 0.30)
				fillSolidRect(mdc, 2, ry, rowRight, ry+diffRowH, bg.r, bg.g, bg.b)
			} else if idx == g.diffPanelHover {
				bg := blendRGB(th.Bg, th.Surface, 0.55)
				fillSolidRect(mdc, 2, ry, rowRight, ry+diffRowH, bg.r, bg.g, bg.b)
			} else if vr%2 == 1 {
				alt := lightenRGB(th.Bg, 0.03)
				fillSolidRect(mdc, 2, ry, rowRight, ry+diffRowH, alt.r, alt.g, alt.b)
			}

			// Color por signo delta estilo WinOLS 5 (rojo sube, azul/cian baja)
			dCol := th.Text
			if e.Delta > 0 {
				dCol = rgbColor{0xFF, 0x6B, 0x6B}
			} else if e.Delta < 0 {
				dCol = rgbColor{0x64, 0xB5, 0xF6}
			}

			vals := [6]string{
				strconv.Itoa(e.Index),
				fmt.Sprintf("%06X", e.Addr+g.displayOffset),
				e.OrigText,
				e.CurText,
				e.DeltaText,
				e.PctText,
			}
			cx = int32(4)
			for c := 0; c < 6; c++ {
				align := uint32(gDTRight | gDTVCenter | gDTSingleLine | 0x00008000)
				if c <= 1 {
					align = gDTLeft | gDTVCenter | gDTSingleLine | 0x00008000
				}
				tc := th.Text
				if c == 0 {
					tc = th.Muted
				} else if c >= 3 {
					tc = dCol
				}
				drawTextAt(mdc, g.fontMono, vals[c], cx+2, ry, cx+colW[c]-2, ry+diffRowH, tc.r, tc.g, tc.b, align)
				cx += colW[c]
			}
		}

		// Barra de scroll oscura interactiva (clic en pista + arrastre del thumb)
		if needSB {
			diffPanelSB.Draw(mdc, w-14, bodyTop, w-2, listBot, g.diffPanelScroll, visRows, len(g.diffEntries))
		} else {
			diffPanelSB.visible = false
		}
	}

	// Separador barra inferior
	drawLine(mdc, 2, listBot+1, w-2, listBot+1, 1, th.Border.r, th.Border.g, th.Border.b)
}

func guiDiffPanelWndProc(hwnd syscall.Handle, msg uint32, wParam, lParam uintptr) uintptr {
	switch msg {
	case gWMEraseBkgnd:
		return 1
	case gWMPaint:
		if guiApp != nil {
			guiApp.pintarPanelDiferencias(hwnd)
			return 0
		}
	case gWMDrawItem:
		if guiApp != nil && lParam != 0 {
			dis := (*drawItemStruct)(ptrFromLParam(lParam))
			th := currentTheme()
			rc := dis.rcItem
			disabled := (dis.ctlID >= idDiffBtnPlus1 && dis.ctlID <= idDiffBtnM100) && (guiApp.diffPanelSel < 0 || guiApp.diffPanelSel >= len(guiApp.diffEntries))
			bg := th.Surface
			bd := th.Border
			tx := th.Text
			if disabled {
				bg = th.Panel
				tx = th.Muted
			} else if (dis.itemState & gODSSelected) != 0 {
				bg = blendRGB(th.Surface, th.Accent, 0.35)
				bd = th.Accent
			}
			fillSolidRect(dis.hDC, rc.Left, rc.Top, rc.Right, rc.Bottom, bg.r, bg.g, bg.b)
			frameSolidRect(dis.hDC, rc.Left, rc.Top, rc.Right, rc.Bottom, bd.r, bd.g, bd.b)
			drawTextAt(dis.hDC, guiApp.fontUI, getCtrlText(dis.hwndItem), rc.Left+2, rc.Top, rc.Right-2, rc.Bottom, tx.r, tx.g, tx.b, gDTCenter|gDTVCenter|gDTSingleLine)
			return 1
		}
	case gWMCtlColorEdit:
		if guiApp != nil {
			th := currentTheme()
			edBg := darkenRGB(th.Bg, 0.12)
			fnSetTextColor.Call(wParam, gRGB(th.Text.r, th.Text.g, th.Text.b))
			fnSetBkColor.Call(wParam, gRGB(edBg.r, edBg.g, edBg.b))
			return uintptr(guiApp.brushEditor)
		}
	case gWMCommand:
		if guiApp != nil {
			id := uint32(wParam & 0xFFFF)
			switch id {
			case idDiffBtnClose:
				guiApp.togglePanelDiferencias()
				return 0
			case idDiffBtnApply:
				guiApp.leerFiltrosPanelDiferencias()
				guiApp.recalcularListaDiferencias()
				return 0
			case idDiffBtnPlus1:
				guiApp.aplicarAccionRapidaPanelDiff(1, false)
				return 0
			case idDiffBtnMinus1:
				guiApp.aplicarAccionRapidaPanelDiff(-1, false)
				return 0
			case idDiffBtnOrig:
				guiApp.aplicarAccionRapidaPanelDiff(0, true)
				return 0
			case idDiffBtnP100:
				guiApp.aplicarAccionRapidaPanelDiff(100, false)
				return 0
			case idDiffBtnM100:
				guiApp.aplicarAccionRapidaPanelDiff(-100, false)
				return 0
			}
		}
	case 0x020A: // WM_MOUSEWHEEL
		if guiApp != nil && len(guiApp.diffEntries) > 0 {
			delta := int16(wParam >> 16)
			step := 3
			next := guiApp.diffPanelScroll
			if delta > 0 {
				next -= step
			} else {
				next += step
			}
			var rc gRect
			fnGetClientRect.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&rc)))
			bodyH := (rc.Bottom - int32(diffFootH) - 2) - int32(diffHdrTopY+diffHdrH+1)
			visRows := int(bodyH / diffRowH)
			if visRows < 1 {
				visRows = 1
			}
			next = clampScrollPos(next, visRows, len(guiApp.diffEntries))
			if next != guiApp.diffPanelScroll {
				guiApp.diffPanelScroll = next
				fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			}
			return 0
		}
	case gWMMouseMove:
		if guiApp != nil {
			if dockDrag.active && dockDrag.panel == DockPanelDiff {
				guiApp.dockUpdateDrag()
				return 0
			}
			y := int32(int16((lParam >> 16) & 0xFFFF))
			if handled, newPos := diffPanelSB.OnMouseMove(y); handled {
				if newPos != guiApp.diffPanelScroll {
					guiApp.diffPanelScroll = newPos
					fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
				}
				return 0
			}
			bodyTop := int32(diffHdrTopY + diffHdrH + 1)
			idx := -1
			if y >= bodyTop {
				cand := guiApp.diffPanelScroll + int((y-bodyTop)/diffRowH)
				if cand >= 0 && cand < len(guiApp.diffEntries) {
					idx = cand
				}
			}
			if idx != guiApp.diffPanelHover {
				guiApp.diffPanelHover = idx
				fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			}
			return 0
		}
	case gWMLButtonUp:
		if guiApp != nil && dockDrag.active && dockDrag.panel == DockPanelDiff {
			guiApp.dockEndDrag()
			return 0
		}
		if diffPanelSB.OnLButtonUp() {
			fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			return 0
		}
	case gWMLButtonDown:
		if guiApp != nil {
			x := int32(int16(lParam & 0xFFFF))
			y := int32(int16((lParam >> 16) & 0xFFFF))
			var rc gRect
			fnGetClientRect.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&rc)))
			if y < 28 && x < rc.Right-34 {
				guiApp.dockBeginDrag(DockPanelDiff, hwnd)
				return 0
			}
			if handled, newPos := diffPanelSB.OnLButtonDown(hwnd, x, y); handled {
				guiApp.diffPanelScroll = newPos
				fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
				return 0
			}
			bodyTop := int32(diffHdrTopY + diffHdrH + 1)
			if y >= bodyTop && (!diffPanelSB.visible || x < diffPanelSB.rect.Left) {
				cand := guiApp.diffPanelScroll + int((y-bodyTop)/diffRowH)
				if cand >= 0 && cand < len(guiApp.diffEntries) {
					guiApp.diffPanelSel = cand
					fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
					for _, bh := range []syscall.Handle{guiApp.diffBtnP1, guiApp.diffBtnM1, guiApp.diffBtnOrig, guiApp.diffBtnP100, guiApp.diffBtnM100} {
						if bh != 0 {
							fnInvalidateRect.Call(uintptr(bh), 0, 1)
						}
					}
				}
			}
			return 0
		}
	case 0x0203: // WM_LBUTTONDBLCLK
		if guiApp != nil {
			x := int32(int16(lParam & 0xFFFF))
			y := int32(int16((lParam >> 16) & 0xFFFF))
			bodyTop := int32(diffHdrTopY + diffHdrH + 1)
			if y >= bodyTop && (!diffPanelSB.visible || x < diffPanelSB.rect.Left) {
				cand := guiApp.diffPanelScroll + int((y-bodyTop)/diffRowH)
				if cand >= 0 && cand < len(guiApp.diffEntries) {
					guiApp.saltarADiferenciaPanel(cand)
				}
			}
			return 0
		}
	}
	r, _, _ := fnDefWindowProcW.Call(uintptr(hwnd), uintptr(msg), wParam, lParam)
	return r
}
