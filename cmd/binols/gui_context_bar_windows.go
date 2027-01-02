//go:build windows

// Inline Project Context Bar (Version ▼ | + Ver | Compare ▼ | Go: [0x...] [Go])
// and Left Explorer Pro helpers (6 filter chips, Recent Maps MRU strip, list font zoom)
// for Binols 7.2.2 — 100 % DPI-aware, zero overlaps at any window width.
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package main

import (
	"fmt"
	"strconv"
	"strings"
	"syscall"

	"binols"
)

const (
	// Left Explorer Pro filter IDs (continuing idFiltroTodos=1420..idFiltroVals=1422)
	idFiltroCurvas = 1423
	idFiltroModif  = 1424
	idFiltroMarc   = 1425
	idListZoomOut  = 1426
	idListZoomIn   = 1427

	// Inline Project Context Bar control IDs
	idCtxBtnVer      = 1430
	idCtxBtnNewVer   = 1431
	idCtxBtnCmp      = 1432
	idCtxLblGoto     = 1433
	idCtxEdtGoto     = 1434
	idCtxBtnGoto     = 1435
	idCtxBtnViewOrig = 1436

	// Dynamic popup IDs for Compare dropdown (original / versions / load binary)
	idCmpOrigBase = 1970 // 1970 = Original, 1971..1994 = version index (id-1971), 1995 = Load file
	idCmpLoadFile = 1995
)

type recentChipHit struct {
	x1, y1, x2, y2 int32
	charIdx        int
}

func (g *guiAppState) crearBarraContextoInline() {
	btnStyle := uint32(gWSChild | gWSVisible | gWSTabStop | gBSOwnerDraw)
	g.btnListZoomOut = g.mkCtrl(0, "BUTTON", "-", btnStyle, idListZoomOut, g.fontUI)
	g.btnListZoomIn = g.mkCtrl(0, "BUTTON", "+", btnStyle, idListZoomIn, g.fontUI)

	g.btnFltCurvas = g.mkCtrl(0, "BUTTON", tr("flt_curves", "Curvas 1D"), btnStyle, idFiltroCurvas, g.fontUI)
	g.btnFltModif = g.mkCtrl(0, "BUTTON", tr("flt_modified", "Modificados"), btnStyle, idFiltroModif, g.fontUI)
	g.btnFltMarc = g.mkCtrl(0, "BUTTON", tr("flt_marked", "Marcados"), btnStyle, idFiltroMarc, g.fontUI)

	g.btnCtxVer = g.mkCtrl(0, "BUTTON", g.textoBotonVersionInline(), btnStyle, idCtxBtnVer, g.fontUI)
	g.btnCtxNewVer = g.mkCtrl(0, "BUTTON", tr("ctx_ver_new", "+ Ver"), btnStyle, idCtxBtnNewVer, g.fontUI)
	g.btnCtxCmp = g.mkCtrl(0, "BUTTON", g.textoBotonCompararInline(), btnStyle, idCtxBtnCmp, g.fontUI)
	g.btnCtxViewOrig = g.mkCtrl(0, "BUTTON", tr("ctx_view_orig", "Ver Orig"), btnStyle, idCtxBtnViewOrig, g.fontUI)
	g.lblCtxGoto = g.mkCtrl(0, "STATIC", tr("ctx_goto_lbl", "Ir a:"), gWSChild|gWSVisible|gSSLeft|0x0080, idCtxLblGoto, g.fontUI)
	g.edtCtxGoto = g.mkCtrl(0, "EDIT", "", gWSChild|gWSVisible|gWSTabStop|gWSBorder|gESAutoHScroll, idCtxEdtGoto, g.fontMono)
	g.btnCtxGoto = g.mkCtrl(0, "BUTTON", tr("ctx_goto_btn", "Ir"), btnStyle, idCtxBtnGoto, g.fontUI)
}

func (g *guiAppState) textoBotonVersionInline() string {
	verName := tr("ctx_cmp_orig", "Original")
	if g.proyecto != nil && g.proyecto.ActiveVersion >= 0 && g.proyecto.ActiveVersion < len(g.proyecto.Versions) {
		verName = g.proyecto.Versions[g.proyecto.ActiveVersion].Name
	}
	if len([]rune(verName)) > 16 {
		r := []rune(verName)
		verName = string(r[:14]) + "…"
	}
	return fmt.Sprintf("%s %s ▾", tr("ctx_ver_lbl", "Ver:"), verName)
}

func (g *guiAppState) textoBotonCompararInline() string {
	cmp := g.cmpRefLabel
	if strings.TrimSpace(cmp) == "" {
		cmp = tr("ctx_cmp_orig", "Original")
	}
	if len([]rune(cmp)) > 14 {
		r := []rune(cmp)
		cmp = string(r[:12]) + "…"
	}
	return fmt.Sprintf("%s %s ▾", tr("ctx_cmp_lbl", "Cmp:"), cmp)
}

func (g *guiAppState) sincronizarBarraContextoInline() {
	if g.btnCtxVer != 0 {
		setCtrlText(g.btnCtxVer, g.textoBotonVersionInline())
		fnInvalidateRect.Call(uintptr(g.btnCtxVer), 0, 1)
	}
	if g.btnCtxCmp != 0 {
		setCtrlText(g.btnCtxCmp, g.textoBotonCompararInline())
		fnInvalidateRect.Call(uintptr(g.btnCtxCmp), 0, 1)
	}
	if g.btnCtxViewOrig != 0 {
		lblOrig := tr("ctx_view_orig", "Ver Orig")
		if g.viewOrigPreview {
			lblOrig = "● " + lblOrig
		}
		setCtrlText(g.btnCtxViewOrig, lblOrig)
		fnInvalidateRect.Call(uintptr(g.btnCtxViewOrig), 0, 1)
	}
	if g.btnViewOrigTop != 0 {
		fnInvalidateRect.Call(uintptr(g.btnViewOrigTop), 0, 1)
	}
}

func (g *guiAppState) actualizarTextosBarraContexto() {
	if g.btnFltCurvas != 0 {
		setCtrlText(g.btnFltCurvas, tr("flt_curves", "Curvas 1D"))
	}
	if g.btnFltModif != 0 {
		setCtrlText(g.btnFltModif, tr("flt_modified", "Modificados"))
	}
	if g.btnFltMarc != 0 {
		setCtrlText(g.btnFltMarc, tr("flt_marked", "Marcados"))
	}
	if g.btnCtxNewVer != 0 {
		setCtrlText(g.btnCtxNewVer, tr("ctx_ver_new", "+ Ver"))
	}
	if g.lblCtxGoto != 0 {
		setCtrlText(g.lblCtxGoto, tr("ctx_goto_lbl", "Ir a:"))
	}
	if g.btnCtxGoto != 0 {
		setCtrlText(g.btnCtxGoto, tr("ctx_goto_btn", "Ir"))
	}
	g.sincronizarBarraContextoInline()
}

// posicionarBarraContextoInline coloca los controles de la barra inline en y=ctxY (alto escalado por DPI)
// garantizando cero solapamientos incluso con el panel derecho de Diferencias abierto.
func (g *guiAppState) posicionarBarraContextoInline(rightX, ctxY, rightW int) {
	if g.btnCtxVer == 0 {
		return
	}
	ctrlH := uiPx(26)
	lblH := uiPx(20)
	compact := rightW < uiPx(620)
	verW := uiPx(168)
	newW := uiPx(56)
	cmpW := uiPx(148)
	origW := uiPx(98)
	lblW := uiPx(44)
	edtW := uiPx(100)
	goW := uiPx(38)
	gap := 4

	if compact {
		verW = uiPx(118)
		newW = uiPx(46)
		cmpW = uiPx(110)
		origW = uiPx(82)
		lblW = uiPx(40)
		edtW = uiPx(72)
		goW = uiPx(34)
	}
	// Ajuste proporcional si el ancho sigue apretado
	need := verW + newW + cmpW + origW + lblW + edtW + goW + gap*6
	if need > rightW {
		excess := need - rightW
		minVer := uiPx(84)
		takeVer := excess / 2
		if verW-takeVer < minVer {
			takeVer = verW - minVer
		}
		if takeVer < 0 {
			takeVer = 0
		}
		verW -= takeVer
		excess -= takeVer
		if excess > 0 {
			minCmp := uiPx(80)
			takeCmp := excess
			if cmpW-takeCmp < minCmp {
				takeCmp = cmpW - minCmp
			}
			if takeCmp < 0 {
				takeCmp = 0
			}
			cmpW -= takeCmp
			excess -= takeCmp
		}
		if excess > 0 && origW-excess >= uiPx(56) {
			origW -= excess
			excess = 0
		}
		if excess > 0 && edtW-excess >= uiPx(48) {
			edtW -= excess
		}
	}

	x := rightX
	fnMoveWindow.Call(uintptr(g.btnCtxVer), uintptr(x), uintptr(ctxY), uintptr(verW), uintptr(ctrlH), 1)
	x += verW + gap
	fnMoveWindow.Call(uintptr(g.btnCtxNewVer), uintptr(x), uintptr(ctxY), uintptr(newW), uintptr(ctrlH), 1)
	x += newW + gap*2
	fnMoveWindow.Call(uintptr(g.btnCtxCmp), uintptr(x), uintptr(ctxY), uintptr(cmpW), uintptr(ctrlH), 1)
	x += cmpW + gap
	fnMoveWindow.Call(uintptr(g.btnCtxViewOrig), uintptr(x), uintptr(ctxY), uintptr(origW), uintptr(ctrlH), 1)
	x += origW + gap*2

	// Colocar "Ir a:" a la derecha o inmediatamente después si hay espacio (nunca desbordar sobre Diff Panel)
	maxRight := rightX + rightW
	gotoGroupW := lblW + gap + edtW + gap + goW
	gx := maxRight - gotoGroupW
	if gx < x {
		gx = x
	}
	if gx+gotoGroupW > maxRight {
		avail := maxRight - gx - lblW - goW - gap*2
		if avail >= uiPx(42) {
			edtW = avail
		} else {
			// Sin espacio suficiente en ancho ultra-compacto: ocultar grupo "Ir a:" limpiamente (sigue en Ctrl+G)
			fnShowWindow.Call(uintptr(g.lblCtxGoto), gSWHide)
			fnShowWindow.Call(uintptr(g.edtCtxGoto), gSWHide)
			fnShowWindow.Call(uintptr(g.btnCtxGoto), gSWHide)
			return
		}
	}
	fnShowWindow.Call(uintptr(g.lblCtxGoto), gSWShow)
	fnShowWindow.Call(uintptr(g.edtCtxGoto), gSWShow)
	fnShowWindow.Call(uintptr(g.btnCtxGoto), gSWShow)
	fnMoveWindow.Call(uintptr(g.lblCtxGoto), uintptr(gx), uintptr(ctxY+(ctrlH-lblH)/2), uintptr(lblW), uintptr(lblH), 1)
	fnMoveWindow.Call(uintptr(g.edtCtxGoto), uintptr(gx+lblW+gap), uintptr(ctxY), uintptr(edtW), uintptr(ctrlH), 1)
	fnMoveWindow.Call(uintptr(g.btnCtxGoto), uintptr(gx+lblW+gap+edtW+gap), uintptr(ctxY), uintptr(goW), uintptr(ctrlH), 1)
}

func (g *guiAppState) abrirPopupVersionInline() {
	if g.img == nil {
		g.actualizarTituloYEstado(tr("st_open_bin_first", "Open a main binary (Ctrl+B) first."))
		return
	}
	g.asegurarProyectoInicializado()
	var items []darkMenuItem
	if g.proyecto != nil {
		for i, v := range g.proyecto.Versions {
			if i >= maxVerMenuItems {
				break
			}
			lbl := fmt.Sprintf("%d. %s (%d diff)", i+1, v.Name, v.DiffCount)
			items = append(items, darkMenuItem{
				id:      uintptr(idVerItemBase + i),
				label:   lbl,
				checked: i == g.proyecto.ActiveVersion,
			})
		}
	}
	items = append(items,
		darkMenuItem{isSep: true},
		darkMenuItem{id: idMenuImportBinAsVersion, label: tr("m_imp_bin_ver", "Importar archivo como nueva versión para comparar...")},
		darkMenuItem{id: idMenuNewVer, label: tr("m_new_ver", "Nueva versión (snapshot actual)")},
		darkMenuItem{id: idMenuBranches, label: tr("ctx_manage_branch", "Gestionar ramas y versiones (Ctrl+Alt+B)...")},
	)
	g.mostrarPopupOscuroAnchor(g.btnCtxVer, idCtxBtnVer, items)
}

func (g *guiAppState) abrirPopupCompararInline() {
	if g.img == nil {
		g.actualizarTituloYEstado(tr("st_open_bin_first", "Open a main binary (Ctrl+B) first."))
		return
	}
	var items []darkMenuItem
	items = append(items, darkMenuItem{
		id:      idCmpOrigBase,
		label:   tr("ctx_cmp_orig", "Original") + " (base)",
		checked: g.cmpRefLabel == "" || g.cmpRefLabel == tr("ctx_cmp_orig", "Original"),
	})
	if g.proyecto != nil {
		for i, v := range g.proyecto.Versions {
			if i >= 24 {
				break
			}
			items = append(items, darkMenuItem{
				id:      uintptr(idCmpOrigBase + 1 + i),
				label:   fmt.Sprintf("Ver %d: %s", i+1, v.Name),
				checked: g.cmpRefLabel == v.Name,
			})
		}
	}
	if otherTabs := g.obtenerPestanasComparables(); len(otherTabs) > 0 {
		items = append(items, darkMenuItem{isSep: true})
		for _, ot := range otherTabs {
			if ot.tabIdx > idCmpTabMax-idCmpTabBase {
				continue
			}
			items = append(items, darkMenuItem{
				id:      uintptr(idCmpTabBase + ot.tabIdx),
				label:   ot.label,
				checked: g.cmpRefLabel == ot.label,
			})
		}
	}
	items = append(items,
		darkMenuItem{isSep: true},
		darkMenuItem{id: idMenuImportBinAsVersion, label: tr("m_imp_bin_ver", "Importar archivo como nueva versión para comparar...")},
		darkMenuItem{id: idCmpLoadFile, label: tr("ctx_cmp_file", "Cargar binario de comparación...")},
	)
	g.mostrarPopupOscuroAnchor(g.btnCtxCmp, idCtxBtnCmp, items)
}

func (g *guiAppState) aplicarReferenciaComparacion(cmdID uintptr) {
	if g.img == nil {
		return
	}
	if cmdID == idCmpLoadFile {
		fnSendMessageW.Call(uintptr(g.hwnd), gWMCommand, idMenuCompararBin, 0)
		return
	}
	if cmdID == idCmpOrigBase {
		if g.proyecto != nil && len(g.proyecto.OrigBytes) > 0 {
			g.imgOrig = append([]byte(nil), g.proyecto.OrigBytes...)
		}
		g.cmpRefLabel = tr("ctx_cmp_orig", "Original")
	} else if g.proyecto != nil {
		idx := int(cmdID - idCmpOrigBase - 1)
		if idx >= 0 && idx < len(g.proyecto.Versions) {
			raw, err := g.proyecto.ReconstruirVersion(idx)
			if err == nil && len(raw) > 0 {
				g.imgOrig = raw
				g.cmpRefLabel = g.proyecto.Versions[idx].Name
			}
		}
	}
	g.sincronizarBarraContextoInline()
	g.refrescarLista()
	if g.canvas != 0 {
		fnInvalidateRect.Call(uintptr(g.canvas), 0, 0)
	}
	g.notificarVistasFlotantes()
	g.recalcularListaDiferencias()
	g.actualizarTituloYEstado(fmt.Sprintf(tr("ctx_cmp_switched", "Referencia de comparación: %s"), g.cmpRefLabel))
}

func (g *guiAppState) ejecutarSaltoInlineHex() {
	if g.img == nil {
		g.actualizarTituloYEstado(tr("st_open_bin_first", "Open a main binary (Ctrl+B) first."))
		return
	}
	q := strings.TrimSpace(getCtrlText(g.edtCtxGoto))
	if q == "" {
		g.abrirDialogoIrADireccion()
		return
	}
	rel := false
	neg := false
	s := q
	if strings.HasPrefix(s, "+") {
		rel = true
		s = strings.TrimSpace(s[1:])
	} else if strings.HasPrefix(s, "-") {
		rel = true
		neg = true
		s = strings.TrimSpace(s[1:])
	}
	s = strings.TrimPrefix(strings.TrimPrefix(s, "0x"), "0X")
	val, err := strconv.ParseUint(s, 16, 64)
	if err != nil {
		g.actualizarTituloYEstado(tr("goto_invalid", "Invalid hexadecimal address."))
		return
	}
	var target uint64
	if rel {
		cur, ok := g.direccionCursorActual()
		if !ok {
			cur = g.hexOriginAddr()
		}
		if neg {
			if cur > val {
				target = cur - val
			}
		} else {
			target = cur + val
		}
	} else {
		target = val
	}
	g.irADireccionGUI(target)
	fnSetFocus.Call(uintptr(g.canvas))
}

// registrarMapaReciente añade ci al inicio de la lista MRU (hasta 6 mapas recientes).
func (g *guiAppState) registrarMapaReciente(ci int) {
	if g.ecu == nil || ci < 0 || ci >= len(g.ecu.Caracteristicas) {
		return
	}
	out := make([]int, 0, 6)
	out = append(out, ci)
	for _, prev := range g.recentMapIdxs {
		if prev == ci || prev < 0 || prev >= len(g.ecu.Caracteristicas) {
			continue
		}
		out = append(out, prev)
		if len(out) >= 6 {
			break
		}
	}
	g.recentMapIdxs = out
}

// mapaTieneModificaciones devuelve true si algún byte del mapa difiere de g.imgOrig.
func (g *guiAppState) mapaTieneModificaciones(c *binols.Characteristic) bool {
	if g.img == nil || len(g.imgOrig) == 0 || c == nil || c.Address == nil || g.ecu == nil {
		return false
	}
	off, ok := g.ecu.ResolverDireccion(g.img, *c.Address)
	if !ok {
		return false
	}
	base := uint64(0)
	if len(g.img.Segmentos) > 0 {
		base = g.img.Segmentos[0].Inicio
	}
	if off < base {
		return false
	}
	rel := int(off - base)
	nCells := 1
	for _, d := range c.Dims {
		if d > 0 {
			nCells *= d
		}
	}
	bpc := 2
	if c.Format == binols.FormatUByte || c.Format == binols.FormatSByte {
		bpc = 1
	} else if c.Format == binols.FormatULong || c.Format == binols.FormatSLong || c.Format == binols.FormatFloat {
		bpc = 4
	}
	nBytes := nCells * bpc
	if nBytes > 65536 {
		nBytes = 65536
	}
	raw := g.img.ABin()
	for i := 0; i < nBytes && rel+i < len(raw); i++ {
		if ob, okO := g.origByteAt(rel + i); okO && raw[rel+i] != ob {
			return true
		}
	}
	return false
}

// ajustarZoomLista escala dinámicamente la fuente y altura de fila del explorador izquierdo (-2..+4).
func (g *guiAppState) ajustarZoomLista(delta int) {
	nz := g.listZoomDelta + delta
	if nz < -2 {
		nz = -2
	}
	if nz > 4 {
		nz = 4
	}
	if nz == g.listZoomDelta {
		return
	}
	g.listZoomDelta = nz
	if g.fontListUI != 0 {
		fnDeleteObject.Call(uintptr(g.fontListUI))
		g.fontListUI = 0
	}
	if g.fontListMono != 0 {
		fnDeleteObject.Call(uintptr(g.fontListMono))
		g.fontListMono = 0
	}
	uiH := 14 + g.listZoomDelta
	monoH := 13 + g.listZoomDelta
	if uiH < 11 {
		uiH = 11
	}
	if monoH < 10 {
		monoH = 10
	}
	g.fontListUI = crearFuenteUI(uint32(uiH), 400)
	g.fontListMono = crearFuenteMono(uint32(monoH), 400)
	if g.lvCaracts != 0 {
		g.ensureListVisible(g.listSelIdx)
		fnInvalidateRect.Call(uintptr(g.lvCaracts), 0, 1)
	}
}

func (g *guiAppState) listRowHeightPx() int32 {
	base := int32(listRowH + g.listZoomDelta*2)
	if base < 22 {
		base = 22
	}
	if base > 34 {
		base = 34
	}
	return uiPx32(base)
}

func (g *guiAppState) listRecentStripHeightPx() int32 {
	if g.ecu == nil || len(g.recentMapIdxs) == 0 {
		return 0
	}
	return uiPx32(26)
}

func (g *guiAppState) listUIFont() syscall.Handle {
	if g.fontListUI != 0 {
		return g.fontListUI
	}
	return g.fontUI
}

func (g *guiAppState) listMonoFont() syscall.Handle {
	if g.fontListMono != 0 {
		return g.fontListMono
	}
	return g.fontMono
}

func (g *guiAppState) dibujarBotonContextoInline(dis *drawItemStruct) bool {
	id := dis.ctlID
	if id != idCtxBtnVer && id != idCtxBtnNewVer && id != idCtxBtnCmp && id != idCtxBtnViewOrig && id != idCtxBtnGoto &&
		id != idListZoomOut && id != idListZoomIn {
		return false
	}
	hdc := dis.hDC
	rc := dis.rcItem
	th := currentTheme()
	pres := (dis.itemState & gODSSelected) != 0
	isAccent := id == idCtxBtnNewVer || id == idCtxBtnGoto
	isOrigActive := id == idCtxBtnViewOrig && g.viewOrigPreview

	fillSolidRect(hdc, rc.Left, rc.Top, rc.Right, rc.Bottom, th.Bg.r, th.Bg.g, th.Bg.b)
	topC := th.Surface
	botC := th.Panel
	bdC := th.Border
	txtC := th.Text
	if isOrigActive {
		origCol := rgbColor{0xF5, 0x9E, 0x0B}
		topC = blendRGB(th.Surface, origCol, 0.36)
		botC = blendRGB(th.Panel, origCol, 0.22)
		bdC = origCol
		txtC = rgbColor{0xFE, 0xF3, 0xC7}
	} else if isAccent {
		topC = blendRGB(th.Surface, th.Accent, 0.24)
		botC = blendRGB(th.Panel, th.Accent, 0.14)
		bdC = blendRGB(th.Border, th.Accent, 0.55)
	}
	if pres {
		topC = blendRGB(th.Surface, th.Accent, 0.40)
		botC = blendRGB(th.Panel, th.Accent, 0.28)
		bdC = th.Accent
	}
	rad := th.Radius
	if rad > 6 {
		rad = 6
	}
	drawGlassSurface(hdc, rc.Left, rc.Top, rc.Right, rc.Bottom, rad, topC, botC, bdC, bdC, th.Style == "glass")
	flags := uint32(gDTCenter | gDTVCenter | gDTSingleLine | 0x00008000 | 0x00000800) // DT_END_ELLIPSIS | DT_NOPREFIX
	drawTextAt(hdc, g.fontUI, getCtrlText(dis.hwndItem), rc.Left+4, rc.Top, rc.Right-4, rc.Bottom, txtC.r, txtC.g, txtC.b, flags)
	return true
}
