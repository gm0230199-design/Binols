//go:build windows

// Selective A2L/ASAP2 Import Dialog with Prefix Grouping, Live Search Filter,
// Group/Item Checkboxes, and Honest A2L<->ROM Compatibility Validator for Binols 7.2.2.
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package main

import (
	"fmt"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"

	"binols"
)

const (
	idMenuAbrirA2LSelectivo = 1670

	idA2lImpEdtFilter = 4301
	idA2lImpBtnAll    = 4302
	idA2lImpBtnNone   = 4303
	idA2lImpBtnInvert = 4304
	idA2lImpBtnImport = 4305
	idA2lImpBtnCancel = 4306
)

type a2lImpRow struct {
	isGroup  bool
	groupIdx int
	charIdx  int
	prefix   string
	name     string
	kind     string
	addr     string
	size     string
	desc     string
}

type a2lImportDialogState struct {
	parent    *guiAppState
	hwnd      syscall.Handle
	ruta      string
	a2l       *binols.A2l
	ecu       *binols.Ecu
	compat    binols.A2LCompatReport
	groups    []binols.A2LPrefixGroup
	collapsed map[string]bool
	selected  map[int]bool
	rows      []a2lImpRow
	scroll    int
	hoverRow  int
	listTop   int32
	listBot   int32
	listLeft  int32
	listRight int32
	vScroll   darkVScrollBar

	lblFilter syscall.Handle
	edtFilter syscall.Handle
	btnAll    syscall.Handle
	btnNone   syscall.Handle
	btnInvert syscall.Handle
	btnImport syscall.Handle
	btnCancel syscall.Handle
}

var activeA2LImpDlg *a2lImportDialogState

func (g *guiAppState) abrirSelectorA2LArchivo() {
	flt := makeFilterUTF16("Archivos A2L (*.a2l)", "*.a2l", "Todos (*.*)", "*.*")
	if p, ok := dialogAbrirArchivo(g.hwnd, tr("a2l_imp_title", "Importación Selectiva A2L y Compatibilidad ROM"), flt); ok {
		g.abrirDialogoImportarA2LSelectivo(p, nil, nil)
	}
}

func (g *guiAppState) abrirDialogoImportarA2LSelectivo(ruta string, a2l *binols.A2l, ecu *binols.Ecu) {
	if a2l == nil || ecu == nil {
		var err error
		a2l, err = leerA2l(ruta)
		if err != nil {
			g.actualizarTituloYEstado("Error A2L: " + err.Error())
			return
		}
		ecu = binols.EcuDesdeA2l(a2l)
	}
	if activeA2LImpDlg != nil && activeA2LImpDlg.hwnd != 0 {
		fnDestroyWindow.Call(uintptr(activeA2LImpDlg.hwnd))
	}

	cls := utf16Ptr("BinolsA2LImportDlgClass")
	hCur, _, _ := fnLoadCursorW.Call(0, gIDCArrow)
	hIconBig, hIconSm := crearIconosPikachu()
	wc := gWndClassExW{
		cbSize:        uint32(unsafe.Sizeof(gWndClassExW{})),
		lpfnWndProc:   syscall.NewCallback(a2lImportDlgWndProc),
		hInstance:     g.hInst,
		hIcon:         hIconBig,
		hCursor:       syscall.Handle(hCur),
		hbrBackground: g.brushBg,
		lpszClassName: cls,
		hIconSm:       hIconSm,
	}
	fnRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	sel := make(map[int]bool, len(ecu.Caracteristicas))
	for i := range ecu.Caracteristicas {
		sel[i] = true
	}
	dlg := &a2lImportDialogState{
		parent:    g,
		ruta:      ruta,
		a2l:       a2l,
		ecu:       ecu,
		compat:    binols.EvaluarCompatibilidadA2L(a2l, ecu, g.img),
		groups:    binols.AgruparCaracteristicasA2L(ecu),
		collapsed: make(map[string]bool),
		selected:  sel,
		hoverRow:  -1,
	}
	activeA2LImpDlg = dlg
	dlg.reconstruirFilas("")

	style := uint32(gWSOverlappedWindow | gWSVisible | gWSClipChildren)
	dlgW, dlgH := ajustarTamanoVentanaCliente(820, 600, style, 0)
	px, py := centrarVentanaSobrePadre(g.hwnd, dlgW, dlgH)

	hwnd, _, _ := fnCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(cls)),
		uintptr(unsafe.Pointer(utf16Ptr("Binols 7.2.2 — "+tr("a2l_imp_title", "Importación Selectiva A2L y Compatibilidad ROM")))),
		uintptr(style),
		uintptr(px), uintptr(py), uintptr(dlgW), uintptr(dlgH),
		uintptr(g.hwnd), 0, uintptr(g.hInst), 0,
	)
	if hwnd == 0 {
		activeA2LImpDlg = nil
		return
	}
	dlg.hwnd = syscall.Handle(hwnd)
	activarBarraTituloOscura(dlg.hwnd)
	aplicarScrollbarOscuraWin32(dlg.hwnd)
	aplicarIconoVentanaPikachu(dlg.hwnd, hIconBig, hIconSm)

	mkLbl := func(txt string) syscall.Handle {
		ch, _, _ := fnCreateWindowExW.Call(0,
			uintptr(unsafe.Pointer(utf16Ptr("STATIC"))),
			uintptr(unsafe.Pointer(utf16Ptr(txt))),
			gWSChild|gWSVisible|0x0080,
			0, 0, 80, 22, uintptr(dlg.hwnd), 0, uintptr(g.hInst), 0)
		fnSendMessageW.Call(ch, gWMSetFont, uintptr(g.fontUI), 1)
		return syscall.Handle(ch)
	}
	mkBtn := func(txt string, id uintptr) syscall.Handle {
		ch, _, _ := fnCreateWindowExW.Call(0,
			uintptr(unsafe.Pointer(utf16Ptr("BUTTON"))),
			uintptr(unsafe.Pointer(utf16Ptr(txt))),
			gWSChild|gWSVisible|gWSTabStop|gBSOwnerDraw,
			0, 0, 110, 30, uintptr(dlg.hwnd), id, uintptr(g.hInst), 0)
		fnSendMessageW.Call(ch, gWMSetFont, uintptr(g.fontUI), 1)
		return syscall.Handle(ch)
	}

	dlg.lblFilter = mkLbl(tr("a2l_imp_filter", "Filtrar:"))
	ed, _, _ := fnCreateWindowExW.Call(0,
		uintptr(unsafe.Pointer(utf16Ptr("EDIT"))),
		uintptr(unsafe.Pointer(utf16Ptr(""))),
		gWSChild|gWSVisible|gWSTabStop|gWSBorder|gESAutoHScroll,
		0, 0, 300, 26, uintptr(dlg.hwnd), idA2lImpEdtFilter, uintptr(g.hInst), 0)
	fnSendMessageW.Call(ed, gWMSetFont, uintptr(g.fontUI), 1)
	dlg.edtFilter = syscall.Handle(ed)

	dlg.btnAll = mkBtn(tr("a2l_imp_sel_all", "Seleccionar todo"), idA2lImpBtnAll)
	dlg.btnNone = mkBtn(tr("a2l_imp_sel_none", "Ninguno"), idA2lImpBtnNone)
	dlg.btnInvert = mkBtn(tr("a2l_imp_invert", "Invertir"), idA2lImpBtnInvert)
	dlg.btnImport = mkBtn(fmt.Sprintf(tr("a2l_imp_import_btn", "Importar seleccionados (%d)"), dlg.contarSeleccionados()), idA2lImpBtnImport)
	dlg.btnCancel = mkBtn(tr("btn_cancel", "Cancelar"), idA2lImpBtnCancel)

	dlg.relayout()
	fnShowWindow.Call(uintptr(dlg.hwnd), gSWShow)
	fnUpdateWindow.Call(uintptr(dlg.hwnd))
	fnSetFocus.Call(uintptr(dlg.edtFilter))
}

func (dlg *a2lImportDialogState) contarSeleccionados() int {
	n := 0
	for _, ok := range dlg.selected {
		if ok {
			n++
		}
	}
	return n
}

func (dlg *a2lImportDialogState) actualizarBotonImportar() {
	if dlg.btnImport != 0 {
		setCtrlText(dlg.btnImport, fmt.Sprintf(tr("a2l_imp_import_btn", "Importar seleccionados (%d)"), dlg.contarSeleccionados()))
		fnInvalidateRect.Call(uintptr(dlg.btnImport), 0, 1)
	}
}

func (dlg *a2lImportDialogState) reconstruirFilas(query string) {
	q := strings.ToLower(strings.TrimSpace(query))
	dlg.rows = dlg.rows[:0]
	for gi, grp := range dlg.groups {
		var matched []int
		for _, ci := range grp.Indices {
			c := &dlg.ecu.Caracteristicas[ci]
			if q == "" || strings.Contains(strings.ToLower(c.Nombre), q) ||
				strings.Contains(strings.ToLower(c.Descripcion), q) ||
				strings.Contains(strings.ToLower(grp.Prefix), q) {
				matched = append(matched, ci)
			}
		}
		if len(matched) == 0 {
			continue
		}
		dlg.rows = append(dlg.rows, a2lImpRow{
			isGroup:  true,
			groupIdx: gi,
			prefix:   grp.Prefix,
			name:     fmt.Sprintf("%s  (%d)", grp.Prefix, len(matched)),
		})
		if dlg.collapsed[grp.Prefix] && q == "" {
			continue
		}
		for _, ci := range matched {
			c := &dlg.ecu.Caracteristicas[ci]
			kind := "VAL"
			if len(c.Dims) >= 2 {
				kind = "MAP"
			} else if len(c.Dims) == 1 && c.Dims[0] > 1 {
				kind = "CURVE"
			}
			addr := "--------"
			if c.Address != nil {
				addr = fmt.Sprintf("0x%06X", *c.Address)
			}
			dlg.rows = append(dlg.rows, a2lImpRow{
				isGroup:  false,
				groupIdx: gi,
				charIdx:  ci,
				prefix:   grp.Prefix,
				name:     c.Nombre,
				kind:     kind,
				addr:     addr,
				size:     formatDimsShort(c.Dims),
				desc:     c.Descripcion,
			})
		}
	}
	dlg.scroll = 0
}

func (dlg *a2lImportDialogState) relayout() {
	if dlg == nil || dlg.hwnd == 0 {
		return
	}
	var rc gRect
	fnGetClientRect.Call(uintptr(dlg.hwnd), uintptr(unsafe.Pointer(&rc)))
	cw := rc.Right - rc.Left
	ch := rc.Bottom - rc.Top
	if cw < 500 || ch < 360 {
		return
	}
	pad := int32(16)
	filterY := int32(84)
	fnMoveWindow.Call(uintptr(dlg.lblFilter), uintptr(pad), uintptr(filterY+4), 68, 22, 1)
	fnMoveWindow.Call(uintptr(dlg.edtFilter), uintptr(pad+72), uintptr(filterY), uintptr(cw-pad*2-72), 26, 1)

	footY := ch - 46
	dlg.listLeft = pad
	dlg.listTop = filterY + 34
	dlg.listRight = cw - pad
	dlg.listBot = footY - 12

	// Medir anchos reales de botones inferiores para garantizar 0 clips en los 36 idiomas
	measureBtn := func(h syscall.Handle, minW int32) int32 {
		w := dlg.parent.medirTextoUI(getCtrlText(h)) + 28
		if w < minW {
			w = minW
		}
		return w
	}
	wAll := measureBtn(dlg.btnAll, 128)
	wNone := measureBtn(dlg.btnNone, 92)
	wInv := measureBtn(dlg.btnInvert, 86)
	wCancel := measureBtn(dlg.btnCancel, 96)
	wImp := measureBtn(dlg.btnImport, 198)

	// Si el ancho es compacto, reducir suavemente para 0 overlaps
	totalLeft := wAll + wNone + wInv + 12
	totalRight := wImp + wCancel + 8
	if totalLeft+totalRight+pad*2+10 > cw {
		avail := cw - pad*2 - 10 - totalRight
		if avail > 180 {
			wAll = avail * 42 / 100
			wNone = avail * 30 / 100
			wInv = avail - wAll - wNone - 12
		}
	}

	lx := pad
	fnMoveWindow.Call(uintptr(dlg.btnAll), uintptr(lx), uintptr(footY), uintptr(wAll), 30, 1)
	lx += wAll + 6
	fnMoveWindow.Call(uintptr(dlg.btnNone), uintptr(lx), uintptr(footY), uintptr(wNone), 30, 1)
	lx += wNone + 6
	fnMoveWindow.Call(uintptr(dlg.btnInvert), uintptr(lx), uintptr(footY), uintptr(wInv), 30, 1)

	fnMoveWindow.Call(uintptr(dlg.btnCancel), uintptr(cw-pad-wCancel), uintptr(footY), uintptr(wCancel), 30, 1)
	fnMoveWindow.Call(uintptr(dlg.btnImport), uintptr(cw-pad-wCancel-8-wImp), uintptr(footY), uintptr(wImp), 30, 1)
	fnInvalidateRect.Call(uintptr(dlg.hwnd), 0, 1)
}

func (dlg *a2lImportDialogState) pintar(hwnd syscall.Handle) {
	var ps gPaintStruct
	hdc, _, _ := fnBeginPaint.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&ps)))
	if hdc == 0 {
		return
	}
	defer fnEndPaint.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&ps)))

	var rc gRect
	fnGetClientRect.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&rc)))
	w := rc.Right - rc.Left
	h := rc.Bottom - rc.Top
	if w <= 8 || h <= 8 {
		return
	}

	memDC, _, _ := fnCreateCompatibleDC.Call(hdc)
	bmp, _, _ := fnCreateCompatibleBitmap.Call(hdc, uintptr(w), uintptr(h))
	oldBmp, _, _ := fnSelectObject.Call(memDC, bmp)
	defer func() {
		fnBitBlt.Call(hdc, 0, 0, uintptr(w), uintptr(h), memDC, 0, 0, gSRCCOPY)
		fnSelectObject.Call(memDC, oldBmp)
		fnDeleteObject.Call(bmp)
		fnDeleteDC.Call(memDC)
	}()

	mdc := syscall.Handle(memDC)
	th := currentTheme()
	g := dlg.parent
	fillSolidRect(mdc, 0, 0, w, h, th.Bg.r, th.Bg.g, th.Bg.b)

	// Tarjeta superior de Compatibilidad Honesta A2L <-> ROM (y=12..74)
	pad := int32(16)
	badgeCol := rgbColor{0x22, 0xC5, 0x5E}
	verdictTxt := tr("a2l_imp_ok", "COMPATIBLE (EPK + ROM OK)")
	switch dlg.compat.Verdict {
	case binols.A2LCompatOKNoEPK:
		badgeCol = rgbColor{0x38, 0xBD, 0xF8}
		verdictTxt = tr("a2l_imp_ok_no_epk", "VÁLIDO EN ROM (Sin EPK en A2L)")
	case binols.A2LCompatWarnPartial:
		badgeCol = rgbColor{0xF5, 0x9E, 0x0B}
		verdictTxt = tr("a2l_imp_warn", "COINCIDENCIA PARCIAL — Revisar rangos")
	case binols.A2LCompatIncompatible:
		badgeCol = rgbColor{0xEF, 0x44, 0x44}
		verdictTxt = tr("a2l_imp_incompat", "FUERA DE RANGO — Revisar ROM / Offset")
	case binols.A2LCompatNoROM:
		badgeCol = rgbColor{0x94, 0xA3, 0xB8}
		verdictTxt = tr("a2l_imp_no_rom", "SIN ROM CARGADA (Abre .bin para validar rangos)")
	}
	drawCard(mdc, pad, 12, w-pad, 74, badgeCol, true)
	titleLine := filepath.Base(dlg.ruta)
	if dlg.compat.EPKInA2L != "" {
		titleLine += "  ·  EPK: " + dlg.compat.EPKInA2L
	}
	drawTextAt(mdc, g.fontBold, titleLine, pad+12, 18, w-pad-260, 42, th.Text.r, th.Text.g, th.Text.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000)
	drawEdgeGlowPill(mdc, w-pad-252, 20, w-pad-10, 42, 6, badgeCol)
	drawTextAt(mdc, g.fontUI, verdictTxt, w-pad-248, 20, w-pad-14, 42, badgeCol.r, badgeCol.g, badgeCol.b, gDTCenter|gDTVCenter|gDTSingleLine|0x00008000)

	sumTxt := fmt.Sprintf(tr("a2l_imp_summary", "%d características | En ROM: %d/%d (%.1f%%) | MAP:%d CURVA:%d VAL:%d"),
		dlg.compat.Total, dlg.compat.ValidInROM, dlg.compat.WithAddress, dlg.compat.PctInROM,
		dlg.compat.CountMaps, dlg.compat.CountCurves, dlg.compat.CountValues)
	drawTextAt(mdc, g.fontMono, sumTxt, pad+12, 46, w-pad-12, 68, th.Muted.r, th.Muted.g, th.Muted.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000)

	// Lista agrupada owner-draw doble buffer
	lx1, ly1, lx2, ly2 := dlg.listLeft, dlg.listTop, dlg.listRight, dlg.listBot
	if ly2-ly1 < 40 {
		return
	}
	fillSolidRect(mdc, lx1, ly1, lx2, ly2, th.Panel.r, th.Panel.g, th.Panel.b)
	const hdrH = int32(26)
	const rowH = int32(26)
	sbW := int32(12)
	contentW := lx2 - lx1 - sbW
	fillSolidRect(mdc, lx1, ly1, lx2, ly1+hdrH, th.Surface.r, th.Surface.g, th.Surface.b)
	drawLine(mdc, lx1, ly1+hdrH-1, lx2, ly1+hdrH-1, 1, th.Border.r, th.Border.g, th.Border.b)

	cNameW := contentW * 38 / 100
	cTypeW := int32(62)
	cAddrW := int32(84)
	cSizeW := int32(64)
	xName := lx1 + 30
	xType := lx1 + cNameW
	xAddr := xType + cTypeW
	xSize := xAddr + cAddrW
	xDesc := xSize + cSizeW

	drawTextAt(mdc, g.fontUI, tr("col_name", "Nombre"), xName, ly1, xType-4, ly1+hdrH, th.Muted.r, th.Muted.g, th.Muted.b, gDTLeft|gDTVCenter|gDTSingleLine)
	drawTextAt(mdc, g.fontUI, tr("col_type", "Tipo"), xType, ly1, xAddr-4, ly1+hdrH, th.Muted.r, th.Muted.g, th.Muted.b, gDTCenter|gDTVCenter|gDTSingleLine)
	drawTextAt(mdc, g.fontUI, tr("col_addr", "Dirección"), xAddr, ly1, xSize-4, ly1+hdrH, th.Muted.r, th.Muted.g, th.Muted.b, gDTLeft|gDTVCenter|gDTSingleLine)
	drawTextAt(mdc, g.fontUI, tr("col_size", "Tamaño"), xSize, ly1, xDesc-4, ly1+hdrH, th.Muted.r, th.Muted.g, th.Muted.b, gDTLeft|gDTVCenter|gDTSingleLine)
	drawTextAt(mdc, g.fontUI, tr("col_desc", "Descripción"), xDesc, ly1, lx2-sbW-4, ly1+hdrH, th.Muted.r, th.Muted.g, th.Muted.b, gDTLeft|gDTVCenter|gDTSingleLine)

	visRows := int((ly2 - ly1 - hdrH) / rowH)
	if visRows < 1 {
		visRows = 1
	}
	maxScr := len(dlg.rows) - visRows
	if maxScr < 0 {
		maxScr = 0
	}
	if dlg.scroll > maxScr {
		dlg.scroll = maxScr
	}
	if dlg.scroll < 0 {
		dlg.scroll = 0
	}

	for r := 0; r < visRows; r++ {
		idx := dlg.scroll + r
		if idx >= len(dlg.rows) {
			break
		}
		row := dlg.rows[idx]
		ry := ly1 + hdrH + int32(r)*rowH
		if idx == dlg.hoverRow {
			hov := blendRGB(th.Surface, th.Accent, 0.14)
			fillSolidRect(mdc, lx1+1, ry, lx2-sbW-1, ry+rowH, hov.r, hov.g, hov.b)
		} else if row.isGroup {
			grpBg := blendRGB(th.Panel, th.Surface, 0.55)
			fillSolidRect(mdc, lx1+1, ry, lx2-sbW-1, ry+rowH, grpBg.r, grpBg.g, grpBg.b)
		} else if r%2 == 1 {
			alt := blendRGB(th.Bg, th.Panel, 0.65)
			fillSolidRect(mdc, lx1+1, ry, lx2-sbW-1, ry+rowH, alt.r, alt.g, alt.b)
		}

		// Checkbox visual limpio (con ✓ real)
		checked := false
		if row.isGroup {
			checked = dlg.grupoTodoSeleccionado(row.groupIdx)
		} else {
			checked = dlg.selected[row.charIdx]
		}
		cbX := lx1 + 8
		if !row.isGroup {
			cbX = lx1 + 22
		}
		cbY := ry + 5
		if checked {
			fillSolidRect(mdc, cbX, cbY, cbX+15, cbY+15, th.Accent.r, th.Accent.g, th.Accent.b)
			drawTextAt(mdc, g.fontBold, "✓", cbX, cbY-1, cbX+15, cbY+15, 0x0F, 0x17, 0x2A, gDTCenter|gDTVCenter|gDTSingleLine)
		} else {
			fillSolidRect(mdc, cbX, cbY, cbX+15, cbY+15, th.Bg.r, th.Bg.g, th.Bg.b)
			frameSolidRect(mdc, cbX, cbY, cbX+15, cbY+15, th.Border.r, th.Border.g, th.Border.b)
		}

		if row.isGroup {
			arrow := "▾"
			if dlg.collapsed[row.prefix] {
				arrow = "▸"
			}
			drawTextAt(mdc, g.fontBold, arrow+" "+row.name, cbX+20, ry, lx2-sbW-6, ry+rowH, th.Text.r, th.Text.g, th.Text.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000)
		} else {
			drawTextAt(mdc, g.fontUI, row.name, cbX+20, ry, xType-4, ry+rowH, th.Text.r, th.Text.g, th.Text.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000)
			drawTextAt(mdc, g.fontMono, row.kind, xType, ry, xAddr-4, ry+rowH, th.Accent.r, th.Accent.g, th.Accent.b, gDTCenter|gDTVCenter|gDTSingleLine)
			drawTextAt(mdc, g.fontMono, row.addr, xAddr, ry, xSize-4, ry+rowH, th.Text.r, th.Text.g, th.Text.b, gDTLeft|gDTVCenter|gDTSingleLine)
			drawTextAt(mdc, g.fontMono, row.size, xSize, ry, xDesc-4, ry+rowH, th.Muted.r, th.Muted.g, th.Muted.b, gDTLeft|gDTVCenter|gDTSingleLine)
			drawTextAt(mdc, g.fontUI, row.desc, xDesc, ry, lx2-sbW-6, ry+rowH, th.Muted.r, th.Muted.g, th.Muted.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000)
		}
		sepC := blendRGB(th.Bg, th.Border, 0.35)
		drawLine(mdc, lx1+1, ry+rowH-1, lx2-sbW-1, ry+rowH-1, 1, sepC.r, sepC.g, sepC.b)
	}

	dlg.vScroll.Draw(mdc, lx2-sbW, ly1+hdrH, lx2-1, ly2-1, dlg.scroll, visRows, len(dlg.rows))
	frameSolidRect(mdc, lx1, ly1, lx2, ly2, th.Border.r, th.Border.g, th.Border.b)
}

func (dlg *a2lImportDialogState) grupoTodoSeleccionado(gi int) bool {
	if gi < 0 || gi >= len(dlg.groups) || len(dlg.groups[gi].Indices) == 0 {
		return false
	}
	for _, ci := range dlg.groups[gi].Indices {
		if !dlg.selected[ci] {
			return false
		}
	}
	return true
}

func (dlg *a2lImportDialogState) confirmarImportacion() {
	g := dlg.parent
	if dlg.contarSeleccionados() == 0 {
		g.actualizarTituloYEstado(tr("a2l_imp_none_sel", "Selecciona al menos un mapa para importar."))
		return
	}
	ecuFiltrada := binols.FiltrarEcuPorSeleccion(dlg.ecu, dlg.selected)
	registrarArchivoReciente(dlg.ruta)
	g.a2lPath = dlg.ruta
	g.a2l = dlg.a2l
	g.ecu = ecuFiltrada
	if g.img != nil && binols.AutoAjustarByteOrderConBinario(g.ecu, g.img) > 0 {
		g.a2l = nil
	}
	g.selCharIdx = -1
	g.recentMapIdxs = nil
	g.sincronizarEndianDesdeEcu()
	sesName := filepath.Base(dlg.ruta)
	if len(sesName) > 22 {
		sesName = sesName[:19] + "..."
	}
	setCtrlText(g.btnSesion, tr("session", "Sesión")+": "+sesName)
	g.refrescarLista()
	g.seleccionarTab(4)
	g.actualizarTituloYEstado(fmt.Sprintf(tr("a2l_imp_loaded_st", "A2L selectivo: %s | %d/%d mapas importados"),
		filepath.Base(dlg.ruta), len(ecuFiltrada.Caracteristicas), len(dlg.ecu.Caracteristicas)))
	fnDestroyWindow.Call(uintptr(dlg.hwnd))
}

func a2lImportDlgWndProc(hwnd syscall.Handle, msg uint32, wParam, lParam uintptr) uintptr {
	dlg := activeA2LImpDlg
	if dlg == nil || dlg.hwnd != hwnd {
		r, _, _ := fnDefWindowProcW.Call(uintptr(hwnd), uintptr(msg), wParam, lParam)
		return r
	}
	g := dlg.parent
	switch msg {
	case gWMGetMinMaxInfo:
		if lParam != 0 {
			mmi := (*aiMinMaxInfo)(ptrFromLParam(lParam))
			mmi.MinTrackSize.X = 640
			mmi.MinTrackSize.Y = 440
			return 0
		}
	case gWMSize:
		dlg.relayout()
		return 0
	case gWMEraseBkgnd:
		return 1
	case gWMPaint:
		dlg.pintar(hwnd)
		return 0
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
			dibujarBotonDialogoOscuro(dis, dis.ctlID == idA2lImpBtnImport, false, g.fontUI)
			return 1
		}
	case gWMMouseWhl:
		delta := int16((wParam >> 16) & 0xFFFF)
		if delta > 0 {
			dlg.scroll -= 3
		} else {
			dlg.scroll += 3
		}
		if dlg.scroll < 0 {
			dlg.scroll = 0
		}
		fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
		return 0
	case gWMLButtonDown:
		x := int32(int16(lParam & 0xFFFF))
		y := int32(int16((lParam >> 16) & 0xFFFF))
		if ok, ns := dlg.vScroll.OnLButtonDown(hwnd, x, y); ok {
			dlg.scroll = ns
			fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			return 0
		}
		if x >= dlg.listLeft && x <= dlg.listRight-12 && y >= dlg.listTop+26 && y <= dlg.listBot {
			r := int((y - (dlg.listTop + 26)) / 26)
			idx := dlg.scroll + r
			if idx >= 0 && idx < len(dlg.rows) {
				row := dlg.rows[idx]
				if row.isGroup {
					if x <= dlg.listLeft+28 {
						target := !dlg.grupoTodoSeleccionado(row.groupIdx)
						for _, ci := range dlg.groups[row.groupIdx].Indices {
							dlg.selected[ci] = target
						}
						dlg.actualizarBotonImportar()
					} else {
						dlg.collapsed[row.prefix] = !dlg.collapsed[row.prefix]
						dlg.reconstruirFilas(getCtrlText(dlg.edtFilter))
					}
				} else {
					dlg.selected[row.charIdx] = !dlg.selected[row.charIdx]
					dlg.actualizarBotonImportar()
				}
				fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			}
			return 0
		}
	case gWMMouseMove:
		x := int32(int16(lParam & 0xFFFF))
		y := int32(int16((lParam >> 16) & 0xFFFF))
		if ok, ns := dlg.vScroll.OnMouseMove(y); ok {
			dlg.scroll = ns
			fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			return 0
		}
		nh := -1
		if x >= dlg.listLeft && x <= dlg.listRight-12 && y >= dlg.listTop+26 && y <= dlg.listBot {
			idx := dlg.scroll + int((y-(dlg.listTop+26))/26)
			if idx >= 0 && idx < len(dlg.rows) {
				nh = idx
			}
		}
		if nh != dlg.hoverRow {
			dlg.hoverRow = nh
			fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
		}
		return 0
	case gWMLButtonUp:
		if dlg.vScroll.OnLButtonUp() {
			fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			return 0
		}
	case gWMCommand:
		id := wParam & 0xFFFF
		code := uint16((wParam >> 16) & 0xFFFF)
		if id == idA2lImpEdtFilter && code == gENChange {
			dlg.reconstruirFilas(getCtrlText(dlg.edtFilter))
			fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			return 0
		}
		switch id {
		case idA2lImpBtnAll:
			for i := range dlg.ecu.Caracteristicas {
				dlg.selected[i] = true
			}
			dlg.actualizarBotonImportar()
			fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			return 0
		case idA2lImpBtnNone:
			for i := range dlg.ecu.Caracteristicas {
				dlg.selected[i] = false
			}
			dlg.actualizarBotonImportar()
			fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			return 0
		case idA2lImpBtnInvert:
			for i := range dlg.ecu.Caracteristicas {
				dlg.selected[i] = !dlg.selected[i]
			}
			dlg.actualizarBotonImportar()
			fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			return 0
		case idA2lImpBtnImport:
			dlg.confirmarImportacion()
			return 0
		case idA2lImpBtnCancel:
			fnDestroyWindow.Call(uintptr(hwnd))
			return 0
		}
	case gWMKeyDown:
		if wParam == gVKEscape {
			fnDestroyWindow.Call(uintptr(hwnd))
			return 0
		}
	case gWMClose:
		fnDestroyWindow.Call(uintptr(hwnd))
		return 0
	case gWMDestroy:
		activeA2LImpDlg = nil
		return 0
	}
	r, _, _ := fnDefWindowProcW.Call(uintptr(hwnd), uintptr(msg), wParam, lParam)
	return r
}
