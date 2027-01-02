//go:build windows

// Custom double-buffered Win32 map explorer control (BinolsListClass).
// Replaces the legacy SysListView32 with a fully dark, flicker-free table
// featuring MAP/VAL badges, monospace ECU addresses, keyboard/wheel navigation,
// and crisp ellipsis truncation.
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package main

import (
	"fmt"
	"sort"
	"strings"
	"syscall"
	"unsafe"

	"binols"
)

const (
	listHdrH = 28
	listRowH = 26

	// Acciones de menú contextual en Map Selection (K12 + K16 + K18)
	idMenuOpenMapPinned      = 1714
	idMenuListJumpHex        = 1715
	idMenuListDupMap         = 1716
	idMenuListDelMap         = 1717
	idMenuToggleFolders      = 1718
	idMenuProjectsMgr        = 1719
	idMenuExpandAllFolders   = 1720
	idMenuCollapseAllFolders = 1721
	idMenuListMapProp        = 1722
)

func uiListHdrH() int32 {
	return uiPx32(listHdrH)
}

// formatRecentChipLabel construye una etiqueta compacta y distinguible para los chips MRU
// (evita que varios mapas potenciales como "Statistical 16 (16x16) @ 0xD63C0" se vean idénticos).
func formatRecentChipLabel(c *binols.Characteristic, dispAddr uint64, hasAddr bool) string {
	if c == nil {
		return ""
	}
	nm := strings.TrimSpace(c.Nombre)
	rnm := []rune(nm)
	if len(rnm) <= 11 {
		return nm
	}
	if hasAddr && (c.EsPotencial || strings.Contains(nm, "@ 0x") || strings.Contains(nm, "@0x")) {
		pref := strings.TrimSpace(string(rnm[:4]))
		return fmt.Sprintf("%s@%X", pref, dispAddr)
	}
	return string(rnm[:10]) + "…"
}

type listDisplayRow struct {
	isFolder   bool
	folderName string
	count      int
	charIdx    int
	filtIdx    int
}

func carpetaEfectivaMapa(c *binols.Characteristic) string {
	if c == nil {
		return ""
	}
	if f := strings.TrimSpace(c.Folder); f != "" {
		return f
	}
	// Extraer sufijo "[Folder]" en Descripción si viene de .kp/.a2l antiguos
	desc := strings.TrimSpace(c.Descripcion)
	if i := strings.LastIndex(desc, "["); i >= 0 && strings.HasSuffix(desc, "]") {
		if inner := strings.TrimSpace(desc[i+1 : len(desc)-1]); inner != "" {
			return inner
		}
	}
	// Fallback limpio por categoría técnica
	return binols.ClasificarMapa(*c).Nombre
}

// reconstruirFilasExplorador construye la lista visual (plana o agrupada por carpetas estilo WinOLS).
func (g *guiAppState) reconstruirFilasExplorador() {
	if g == nil {
		return
	}
	g.listDisplayRows = g.listDisplayRows[:0]
	if g.ecu == nil || len(g.filtradas) == 0 {
		return
	}
	if !g.listFoldersMode {
		for fi, ci := range g.filtradas {
			g.listDisplayRows = append(g.listDisplayRows, listDisplayRow{
				isFolder: false,
				charIdx:  ci,
				filtIdx:  fi,
			})
		}
		return
	}
	if g.listCollapsedFolders == nil {
		g.listCollapsedFolders = map[string]bool{}
	}
	type grp struct {
		name  string
		items []listDisplayRow
	}
	byName := map[string]int{}
	var groups []grp
	for fi, ci := range g.filtradas {
		c := &g.ecu.Caracteristicas[ci]
		fn := carpetaEfectivaMapa(c)
		if fn == "" {
			fn = "General"
		}
		gi, ok := byName[fn]
		if !ok {
			gi = len(groups)
			byName[fn] = gi
			groups = append(groups, grp{name: fn})
		}
		groups[gi].items = append(groups[gi].items, listDisplayRow{
			isFolder:   false,
			folderName: fn,
			charIdx:    ci,
			filtIdx:    fi,
		})
	}
	sort.SliceStable(groups, func(i, j int) bool {
		return strings.ToLower(groups[i].name) < strings.ToLower(groups[j].name)
	})
	for _, gr := range groups {
		g.listDisplayRows = append(g.listDisplayRows, listDisplayRow{
			isFolder:   true,
			folderName: gr.name,
			count:      len(gr.items),
			charIdx:    -1,
			filtIdx:    -1,
		})
		if !g.listCollapsedFolders[gr.name] {
			g.listDisplayRows = append(g.listDisplayRows, gr.items...)
		}
	}
}

func (g *guiAppState) detectarCarpetasRealesEnEcu() bool {
	if g == nil || g.ecu == nil {
		return false
	}
	seen := map[string]bool{}
	for i := range g.ecu.Caracteristicas {
		f := strings.TrimSpace(g.ecu.Caracteristicas[i].Folder)
		if f != "" {
			seen[f] = true
			if len(seen) >= 2 {
				return true
			}
		}
	}
	return false
}

func (g *guiAppState) toggleModoCarpetasExplorador() {
	if g == nil {
		return
	}
	g.listFoldersMode = !g.listFoldersMode
	g.listScroll = 0
	g.reconstruirFilasExplorador()
	if g.lvCaracts != 0 {
		fnInvalidateRect.Call(uintptr(g.lvCaracts), 0, 0)
	}
	if g.listFoldersMode {
		g.actualizarTituloYEstado(tr("st_folders_on", "Carpetas en Selección de mapas: ON"))
	} else {
		g.actualizarTituloYEstado(tr("st_folders_off", "Carpetas en Selección de mapas: OFF (lista plana)"))
	}
}

func (g *guiAppState) resolverObjetivoContextoLista() int {
	if g == nil || g.ecu == nil {
		return -1
	}
	idx := g.listContextCharIdx
	g.listContextCharIdx = -1
	if idx >= 0 && idx < len(g.ecu.Caracteristicas) {
		return idx
	}
	if g.selCharIdx >= 0 && g.selCharIdx < len(g.ecu.Caracteristicas) {
		return g.selCharIdx
	}
	return -1
}

func (g *guiAppState) eliminarMapaSeleccionadoGUI() bool {
	if g == nil || g.ecu == nil {
		return false
	}
	idx := g.resolverObjetivoContextoLista()
	if idx < 0 || idx >= len(g.ecu.Caracteristicas) {
		return false
	}
	removed := g.ecu.Caracteristicas[idx]
	g.ecu.Caracteristicas = append(g.ecu.Caracteristicas[:idx], g.ecu.Caracteristicas[idx+1:]...)
	// Limpiar MRU recientes que apunten a índices desplazados
	g.recentMapIdxs = nil
	if len(g.ecu.Caracteristicas) == 0 {
		g.selCharIdx = -1
		g.listSelIdx = -1
	} else if g.selCharIdx == idx {
		if idx >= len(g.ecu.Caracteristicas) {
			idx = len(g.ecu.Caracteristicas) - 1
		}
		g.selCharIdx = idx
	} else if g.selCharIdx > idx {
		g.selCharIdx--
	}
	g.dirty = true
	g.refrescarLista()
	if g.canvas != 0 {
		fnInvalidateRect.Call(uintptr(g.canvas), 0, 0)
	}
	g.notificarVistasFlotantes()
	g.actualizarTituloYEstado(fmt.Sprintf(tr("st_map_deleted", "Mapa eliminado: %s (%d restantes)"), removed.Nombre, len(g.ecu.Caracteristicas)))
	return true
}

func (g *guiAppState) duplicarMapaSeleccionadoGUI() bool {
	if g == nil || g.ecu == nil {
		return false
	}
	srcIdx := g.resolverObjetivoContextoLista()
	if srcIdx < 0 || srcIdx >= len(g.ecu.Caracteristicas) {
		return false
	}
	src := g.ecu.Caracteristicas[srcIdx]
	dup := src
	dup.Nombre = src.Nombre + "_copy"
	if src.Address != nil {
		a := *src.Address
		dup.Address = &a
	}
	if len(src.Dims) > 0 {
		dup.Dims = append([]int(nil), src.Dims...)
	}
	if len(src.AxisX) > 0 {
		dup.AxisX = append([]float64(nil), src.AxisX...)
	}
	if len(src.AxisY) > 0 {
		dup.AxisY = append([]float64(nil), src.AxisY...)
	}
	dup.EsPotencial = false
	g.ecu.Caracteristicas = append(g.ecu.Caracteristicas, dup)
	newCharIdx := len(g.ecu.Caracteristicas) - 1
	g.dirty = true
	g.refrescarLista()
	for fi, ci := range g.filtradas {
		if ci == newCharIdx {
			g.listSelectFilteredIndex(fi)
			break
		}
	}
	g.actualizarTituloYEstado(fmt.Sprintf(tr("st_map_duplicated", "Mapa duplicado: %s"), dup.Nombre))
	return true
}

func (g *guiAppState) saltarMapaEnHexdumpGUI() {
	if g == nil || g.ecu == nil || g.img == nil {
		return
	}
	idx := g.resolverObjetivoContextoLista()
	if idx < 0 || idx >= len(g.ecu.Caracteristicas) {
		return
	}
	c := &g.ecu.Caracteristicas[idx]
	if c.Address == nil {
		return
	}
	off, ok := g.ecu.ResolverDireccion(g.img, *c.Address)
	if !ok {
		off = *c.Address
	}
	g.irADireccionConRangoGUI(off, off, true)
}

func (g *guiAppState) listSelectFilteredIndex(idx int) {
	if len(g.filtradas) == 0 {
		g.listSelIdx = -1
		g.selCharIdx = -1
		return
	}
	if idx < 0 {
		idx = 0
	}
	if idx >= len(g.filtradas) {
		idx = len(g.filtradas) - 1
	}
	g.listSelIdx = idx
	g.ensureListVisible(idx)
	g.mostrarSeleccion()
	if g.lvCaracts != 0 {
		fnInvalidateRect.Call(uintptr(g.lvCaracts), 0, 0)
	}
}

func (g *guiAppState) ensureListVisible(idx int) {
	if g.lvCaracts == 0 {
		return
	}
	var rc gRect
	fnGetClientRect.Call(uintptr(g.lvCaracts), uintptr(unsafe.Pointer(&rc)))
	topOff := uiListHdrH() + g.listRecentStripHeightPx()
	rowH := g.listRowHeightPx()
	visRows := int((rc.Bottom - rc.Top - topOff) / rowH)
	if visRows < 1 {
		visRows = 1
	}
	// Mapear índice filtrado a fila visual en listDisplayRows (soporta carpetas K16)
	rowPos := idx
	if len(g.listDisplayRows) > 0 {
		for ri, row := range g.listDisplayRows {
			if !row.isFolder && row.filtIdx == idx {
				rowPos = ri
				break
			}
		}
	}
	totalVis := len(g.listDisplayRows)
	if totalVis == 0 {
		totalVis = len(g.filtradas)
	}
	if rowPos < g.listScroll {
		g.listScroll = rowPos
	} else if rowPos >= g.listScroll+visRows {
		g.listScroll = rowPos - visRows + 1
	}
	maxScroll := totalVis - visRows
	if maxScroll < 0 {
		maxScroll = 0
	}
	if g.listScroll > maxScroll {
		g.listScroll = maxScroll
	}
	if g.listScroll < 0 {
		g.listScroll = 0
	}
}

func (g *guiAppState) pintarListaOscura(hwnd syscall.Handle) {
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
	if w <= 4 || h <= 4 {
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
	// Fondo carbón profundo
	th := currentTheme()
	fillSolidRect(mdc, 0, 0, w, h, th.Bg.r, th.Bg.g, th.Bg.b)

	// Tira compacta de Mapas Recientes (MRU) clicable encima de la cabecera
	recH := g.listRecentStripHeightPx()
	g.recentChipHits = g.recentChipHits[:0]
	if recH > 0 {
		recBg := darkenRGB(th.Panel, 0.08)
		fillSolidRect(mdc, 0, 0, w, recH, recBg.r, recBg.g, recBg.b)
		drawLine(mdc, 0, recH-1, w, recH-1, 1, th.Border.r, th.Border.g, th.Border.b)
		lblRec := tr("recent_maps_lbl", "Recientes:")
		lblW := g.medirTextoUI(lblRec) + 10
		if lblW < 54 {
			lblW = 54
		}
		drawTextAt(mdc, g.fontUI, lblRec, 6, 0, lblW, recH-1, th.Muted.r, th.Muted.g, th.Muted.b, gDTLeft|gDTVCenter|gDTSingleLine)
		cx := lblW + 2
		for _, ci := range g.recentMapIdxs {
			if ci < 0 || ci >= len(g.ecu.Caracteristicas) {
				continue
			}
			ch := &g.ecu.Caracteristicas[ci]
			var da uint64
			hasA := ch.Address != nil
			if hasA {
				da = g.dispAddr(*ch.Address)
			}
			nm := formatRecentChipLabel(ch, da, hasA)
			cw := g.medirTextoUI(nm) + 14
			if cw < 42 {
				cw = 42
			}
			if cx+cw > w-6 {
				break
			}
			activeChip := ci == g.selCharIdx
			bd := th.Border
			tx := th.Muted
			if activeChip {
				bd = th.Accent
				tx = th.Text
			}
			drawEdgeGlowPill(mdc, cx, 3, cx+cw, recH-4, 4, bd)
			drawTextAt(mdc, g.fontUI, nm, cx+4, 3, cx+cw-4, recH-4, tx.r, tx.g, tx.b, gDTCenter|gDTVCenter|gDTSingleLine|0x00008000)
			g.recentChipHits = append(g.recentChipHits, recentChipHit{x1: cx, y1: 2, x2: cx + cw, y2: recH - 2, charIdx: ci})
			cx += cw + 4
		}
	}

	hdrY := recH
	topOff := hdrY + uiListHdrH()
	rowH := g.listRowHeightPx()
	uiF := g.listUIFont()
	monoF := g.listMonoFont()

	// Cabecera oscura moderna adaptada al tema activo
	fillSolidRect(mdc, 0, hdrY, w, topOff, th.Panel.r, th.Panel.g, th.Panel.b)
	drawLine(mdc, 0, topOff-1, w, topOff-1, 1, th.Border.r, th.Border.g, th.Border.b)

	// Columnas proporcionadas al ancho real (Tipo | Dirección | Nombre | Size — estilo WinOLS 5, escaladas a DPI)
	cTipoW := uiPx32(48)
	cDirW := uiPx32(86)
	cSizeW := uiPx32(66)
	sbW := uiPx32(11)
	cNomW := w - cTipoW - cDirW - cSizeW - sbW - 4
	if cNomW < uiPx32(76) {
		cNomW = uiPx32(76)
	}
	x0 := int32(2)
	x1 := x0 + cTipoW
	x2 := x1 + cDirW
	x3 := x2 + cNomW

	dirHdr := tr("col_addr", "Dirección")
	nomHdr := tr("col_name", "Nombre")
	szHdr := tr("col_size", "Tamaño")
	arrow := " ▲"
	if g.listSortDesc {
		arrow = " ▼"
	}
	switch g.listSortCol {
	case 1:
		dirHdr += arrow
	case 2:
		nomHdr += arrow
	case 3:
		szHdr += arrow
	}
	drawTextAt(mdc, g.fontUI, tr("col_type", "Tipo"), x0+4, hdrY, x1-2, topOff, 0x8B, 0x95, 0xA8, gDTCenter|gDTVCenter|gDTSingleLine|0x00008000)
	drawTextAt(mdc, g.fontUI, dirHdr, x1+4, hdrY, x2-2, topOff, 0x8B, 0x95, 0xA8, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000)
	drawTextAt(mdc, g.fontUI, nomHdr, x2+4, hdrY, x3-2, topOff, 0x8B, 0x95, 0xA8, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000)
	drawTextAt(mdc, g.fontUI, szHdr, x3+2, hdrY, w-sbW-2, topOff, 0x8B, 0x95, 0xA8, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000)

	if g.ecu == nil || len(g.filtradas) == 0 {
		msg := tr("no_items", "Sin elementos cargados")
		if g.ecu != nil {
			msg = tr("no_match", "Sin coincidencias con el filtro")
		}
		drawTextAt(mdc, g.fontUI, msg, 12, topOff+16, w-12, topOff+44, th.Muted.r, th.Muted.g, th.Muted.b, gDTCenter|gDTVCenter|gDTSingleLine)
		frameSolidRect(mdc, 0, 0, w, h, th.Border.r, th.Border.g, th.Border.b)
		return
	}

	if len(g.listDisplayRows) == 0 && len(g.filtradas) > 0 {
		g.reconstruirFilasExplorador()
	}
	totalRows := len(g.listDisplayRows)
	visRows := int((h - topOff) / rowH)
	if visRows < 1 {
		visRows = 1
	}
	maxScroll := totalRows - visRows
	if maxScroll < 0 {
		maxScroll = 0
	}
	if g.listScroll > maxScroll {
		g.listScroll = maxScroll
	}
	if g.listScroll < 0 {
		g.listScroll = 0
	}

	for r := 0; r < visRows+1; r++ {
		idx := g.listScroll + r
		if idx >= totalRows {
			break
		}
		y := topOff + int32(r)*rowH
		if y >= h-1 {
			break
		}
		row := g.listDisplayRows[idx]
		if row.isFolder {
			// Cabecera de carpeta colapsable estilo WinOLS (K16)
			collapsed := g.listCollapsedFolders[row.folderName]
			fldBg := blendRGB(th.Panel, rgbColor{0xF5, 0x9E, 0x0B}, 0.14)
			if idx == g.listHoverIdx {
				fldBg = blendRGB(th.Surface, rgbColor{0xF5, 0x9E, 0x0B}, 0.24)
			}
			fillSolidRect(mdc, 1, y, w-sbW-1, y+rowH, fldBg.r, fldBg.g, fldBg.b)
			glyph := "▾"
			if collapsed {
				glyph = "▸"
			}
			fldTxt := fmt.Sprintf("%s %s (%d)", glyph, row.folderName, row.count)
			drawTextAt(mdc, uiF, fldTxt, x0+6, y, w-sbW-6, y+rowH, 0xFB, 0xBF, 0x24, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000)
			sepC := blendRGB(th.Bg, th.Border, 0.60)
			drawLine(mdc, 1, y+rowH-1, w-sbW-1, y+rowH-1, 1, sepC.r, sepC.g, sepC.b)
			continue
		}
		ci := row.charIdx
		c := &g.ecu.Caracteristicas[ci]
		catInfo := binols.ClasificarMapa(*c)
		sel := row.filtIdx == g.listSelIdx
		isMod := g.mapaModificadoEnLista(ci)
		modAccent := rgbColor{0xF5, 0x9E, 0x0B}

		if sel {
			selL := blendRGB(th.Surface, th.Accent, 0.22)
			selR := blendRGB(th.Panel, th.Accent, 0.08)
			if isMod {
				selL = blendRGB(selL, modAccent, 0.16)
			}
			selBd := blendRGB(th.Border, th.Accent, 0.45)
			fillGradRectH(mdc, 1, y, w-sbW-1, y+rowH, selL, selR)
			drawLine(mdc, 4, y, w-sbW-2, y, 1, selBd.r, selBd.g, selBd.b)
			fillGradRectV(mdc, 1, y+2, 4, y+rowH-2,
				lightenRGB(rgbColor{catInfo.BdR, catInfo.BdG, catInfo.BdB}, 0.25),
				rgbColor{catInfo.BdR, catInfo.BdG, catInfo.BdB})
		} else if idx == g.listHoverIdx {
			hovL := th.Surface
			if isMod {
				hovL = blendRGB(th.Surface, modAccent, 0.22)
			}
			fillGradRectH(mdc, 1, y, w-sbW-1, y+rowH, hovL, th.Panel)
		} else if isMod {
			modRowL := blendRGB(th.Panel, modAccent, 0.20)
			modRowR := blendRGB(th.Bg, modAccent, 0.08)
			fillGradRectH(mdc, 1, y, w-sbW-1, y+rowH, modRowL, modRowR)
		} else if r%2 == 1 {
			altRow := blendRGB(th.Bg, th.Panel, 0.55)
			fillSolidRect(mdc, 1, y, w-sbW-1, y+rowH, altRow.r, altRow.g, altRow.b)
		} else {
			fillSolidRect(mdc, 1, y, w-sbW-1, y+rowH, th.Bg.r, th.Bg.g, th.Bg.b)
		}
		if isMod {
			fillSolidRect(mdc, w-sbW-4, y+3, w-sbW-1, y+rowH-3, 0xFB, 0xBF, 0x24)
		}

		tagTxt := catInfo.Tag
		if c.EsPotencial && catInfo.Cat == binols.CatGeneral {
			tagTxt = "POT"
		}
		catBd := rgbColor{catInfo.BdR, catInfo.BdG, catInfo.BdB}
		drawEdgeGlowPill(mdc, x0+5, y+4, x1-5, y+rowH-4, 4, catBd)
		drawTextAt(mdc, monoF, tagTxt, x0+5, y+4, x1-5, y+rowH-4, catInfo.FgR, catInfo.FgG, catInfo.FgB, gDTCenter|gDTVCenter|gDTSingleLine)
		if c.Marcado {
			fillGradRectV(mdc, x0+1, y+5, x0+4, y+rowH-5, rgbColor{0xFF, 0x6B, 0x6B}, rgbColor{0xDC, 0x26, 0x26})
		}

		dir := "--------"
		if c.Address != nil {
			da := g.dispAddr(*c.Address)
			if da >= 0x01000000 {
				dir = fmt.Sprintf("%08X", da)
			} else {
				dir = fmt.Sprintf("%06X", da)
			}
		}
		sizeTxt := formatDimsShort(c.Dims)
		dispName := g.nombreMapaExplorador(c)
		if sel {
			drawTextAt(mdc, monoF, dir, x1+4, y, x2-2, y+rowH, th.Accent.r, th.Accent.g, th.Accent.b, gDTLeft|gDTVCenter|gDTSingleLine)
			if isMod {
				drawTextAt(mdc, uiF, dispName, x2+4, y, x3-6, y+rowH, 0xFD, 0xE6, 0x8A, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000)
			} else {
				drawTextAt(mdc, uiF, dispName, x2+4, y, x3-6, y+rowH, 0xFF, 0xFF, 0xFF, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000)
			}
			drawTextAt(mdc, monoF, sizeTxt, x3+2, y, w-sbW-6, y+rowH, th.Text.r, th.Text.g, th.Text.b, gDTLeft|gDTVCenter|gDTSingleLine)
		} else if isMod {
			drawTextAt(mdc, monoF, dir, x1+4, y, x2-2, y+rowH, 0xFB, 0xBF, 0x24, gDTLeft|gDTVCenter|gDTSingleLine)
			drawTextAt(mdc, uiF, dispName, x2+4, y, x3-6, y+rowH, 0xFE, 0xF3, 0xC7, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000)
			drawTextAt(mdc, monoF, sizeTxt, x3+2, y, w-sbW-6, y+rowH, 0xFB, 0xBF, 0x24, gDTLeft|gDTVCenter|gDTSingleLine)
		} else {
			dirC := blendRGB(th.Text, th.Accent, 0.55)
			drawTextAt(mdc, monoF, dir, x1+4, y, x2-2, y+rowH, dirC.r, dirC.g, dirC.b, gDTLeft|gDTVCenter|gDTSingleLine)
			drawTextAt(mdc, uiF, dispName, x2+4, y, x3-6, y+rowH, th.Text.r, th.Text.g, th.Text.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000)
			drawTextAt(mdc, monoF, sizeTxt, x3+2, y, w-sbW-6, y+rowH, th.Muted.r, th.Muted.g, th.Muted.b, gDTLeft|gDTVCenter|gDTSingleLine)
		}
		sepC := blendRGB(th.Bg, th.Border, 0.45)
		drawLine(mdc, 1, y+rowH-1, w-sbW-1, y+rowH-1, 1, sepC.r, sepC.g, sepC.b)
	}

	// Scrollbar oscura interactiva (acorde a currentTheme)
	trackH := h - topOff - 2
	if totalRows > visRows && trackH > 20 {
		trackBg := darkenRGB(th.Panel, 0.16)
		fillSolidRect(mdc, w-sbW, topOff, w-1, h-1, trackBg.r, trackBg.g, trackBg.b)
		thumbH := int32(float64(visRows) / float64(totalRows) * float64(trackH))
		if thumbH < 24 {
			thumbH = 24
		}
		thumbY := topOff + 1 + int32(float64(g.listScroll)/float64(maxScroll)*float64(trackH-thumbH))
		tCol := blendRGB(th.Surface, th.Accent, 0.34)
		if g.listSBDragging {
			tCol = blendRGB(th.Surface, th.Accent, 0.68)
		}
		fillSolidRect(mdc, w-sbW+2, thumbY, w-2, thumbY+thumbH, tCol.r, tCol.g, tCol.b)
	}

	// Borde exterior oscuro limpio (cero WS_EX_CLIENTEDGE blanco)
	frameSolidRect(mdc, 0, 0, w, h, th.Border.r, th.Border.g, th.Border.b)
}

func guiListWndProc(hwnd syscall.Handle, msg uint32, wParam, lParam uintptr) uintptr {
	switch msg {
	case gWMEraseBkgnd:
		return 1
	case gWMPaint:
		if guiApp != nil {
			guiApp.pintarListaOscura(hwnd)
			return 0
		}
	case gLVMGetItemCount:
		if guiApp != nil {
			return uintptr(len(guiApp.filtradas))
		}
		return 0
	case gWMMouseMove:
		if guiApp != nil && len(guiApp.filtradas) > 0 {
			y := int32(int16((lParam >> 16) & 0xFFFF))
			topOff := uiListHdrH() + guiApp.listRecentStripHeightPx()
			rowH := guiApp.listRowHeightPx()
			totalRows := len(guiApp.listDisplayRows)
			if totalRows == 0 {
				totalRows = len(guiApp.filtradas)
			}
			if guiApp.listSBDragging {
				var rc gRect
				fnGetClientRect.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&rc)))
				h := rc.Bottom - rc.Top
				visRows := int((h - topOff) / rowH)
				if visRows < 1 {
					visRows = 1
				}
				maxScroll := totalRows - visRows
				trackH := h - topOff - 2
				if maxScroll > 0 && trackH > 20 {
					thumbH := int32(float64(visRows) / float64(totalRows) * float64(trackH))
					if thumbH < 24 {
						thumbH = 24
					}
					avail := trackH - thumbH
					if avail > 0 {
						rel := (y - guiApp.listSBDragOff) - (topOff + 1)
						if rel < 0 {
							rel = 0
						} else if rel > avail {
							rel = avail
						}
						guiApp.listScroll = int(float64(rel)/float64(avail)*float64(maxScroll) + 0.5)
						fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
					}
				}
				return 0
			}
			newHover := -1
			if y >= topOff {
				idx := guiApp.listScroll + int((y-topOff)/rowH)
				if idx >= 0 && idx < totalRows {
					newHover = idx
				}
			}
			if newHover != guiApp.listHoverIdx {
				guiApp.listHoverIdx = newHover
				if newHover >= 0 && newHover < len(guiApp.listDisplayRows) && !guiApp.listDisplayRows[newHover].isFolder {
					guiApp.actualizarTooltipLista(guiApp.listDisplayRows[newHover].filtIdx)
				} else if newHover < len(guiApp.filtradas) && len(guiApp.listDisplayRows) == 0 {
					guiApp.actualizarTooltipLista(newHover)
				}
				fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			}
			return 0
		}
	case gWMMouseLeave:
		if guiApp != nil && guiApp.listHoverIdx != -1 {
			guiApp.listHoverIdx = -1
			fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			return 0
		}
	case gWMLButtonUp:
		if guiApp != nil && guiApp.listSBDragging {
			guiApp.listSBDragging = false
			fnReleaseCapture.Call()
			fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			return 0
		}
	case gWMLButtonDown:
		if guiApp != nil {
			fnSetFocus.Call(uintptr(hwnd))
			x := int32(int16(lParam & 0xFFFF))
			y := int32(int16((lParam >> 16) & 0xFFFF))
			// Clic en chips de Mapas Recientes (MRU)
			recH := guiApp.listRecentStripHeightPx()
			if recH > 0 && y < recH {
				for _, hit := range guiApp.recentChipHits {
					if x >= hit.x1 && x <= hit.x2 && y >= hit.y1 && y <= hit.y2 {
						// Buscar en filtradas o limpiar filtro y seleccionar
						found := -1
						for i, ci := range guiApp.filtradas {
							if ci == hit.charIdx {
								found = i
								break
							}
						}
						if found < 0 {
							guiApp.vistaFiltro = 0
							setCtrlText(guiApp.edtFiltro, "")
							guiApp.refrescarLista()
							for i, ci := range guiApp.filtradas {
								if ci == hit.charIdx {
									found = i
									break
								}
							}
						}
						if found >= 0 {
							guiApp.listSelectFilteredIndex(found)
						}
						return 0
					}
				}
				return 0
			}
			var rc gRect
			fnGetClientRect.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&rc)))
			w := rc.Right - rc.Left
			h := rc.Bottom - rc.Top
			sbW := uiPx32(11)
			topOff := recH + uiListHdrH()
			rowH := guiApp.listRowHeightPx()
			visRows := int((h - topOff) / rowH)
			if visRows < 1 {
				visRows = 1
			}
			totalRows := len(guiApp.listDisplayRows)
			if totalRows == 0 {
				totalRows = len(guiApp.filtradas)
			}
			if y >= topOff && x >= w-sbW-2 && totalRows > visRows {
				maxScroll := totalRows - visRows
				trackH := h - topOff - 2
				thumbH := int32(float64(visRows) / float64(totalRows) * float64(trackH))
				if thumbH < 24 {
					thumbH = 24
				}
				thumbY := topOff + 1 + int32(float64(guiApp.listScroll)/float64(maxScroll)*float64(trackH-thumbH))
				if y >= thumbY && y <= thumbY+thumbH {
					guiApp.listSBDragOff = y - thumbY
				} else {
					guiApp.listSBDragOff = thumbH / 2
					avail := trackH - thumbH
					if avail > 0 {
						rel := (y - guiApp.listSBDragOff) - (topOff + 1)
						if rel < 0 {
							rel = 0
						} else if rel > avail {
							rel = avail
						}
						guiApp.listScroll = int(float64(rel)/float64(avail)*float64(maxScroll) + 0.5)
					}
				}
				guiApp.listSBDragging = true
				fnSetCapture.Call(uintptr(hwnd))
				fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
				return 0
			}
			if y >= recH && y < topOff {
				// Clic en cabecera de columna -> ordenar por Dirección (1), Nombre (2) o Size (3)
				cTipoW, cDirW, cSizeW := uiPx32(48), uiPx32(86), uiPx32(66)
				cNomW := w - cTipoW - cDirW - cSizeW - sbW - 4
				if cNomW < uiPx32(76) {
					cNomW = uiPx32(76)
				}
				x1 := int32(2) + cTipoW
				x2 := x1 + cDirW
				x3 := x2 + cNomW
				col := 0
				if x >= x1 && x < x2 {
					col = 1
				} else if x >= x2 && x < x3 {
					col = 2
				} else if x >= x3 {
					col = 3
				}
				if col > 0 {
					if guiApp.listSortCol == col {
						guiApp.listSortDesc = !guiApp.listSortDesc
					} else {
						guiApp.listSortCol = col
						guiApp.listSortDesc = col == 3
					}
					guiApp.refrescarLista()
				}
				return 0
			}
			if y >= topOff {
				idx := guiApp.listScroll + int((y-topOff)/rowH)
				if idx >= 0 && idx < len(guiApp.listDisplayRows) {
					row := guiApp.listDisplayRows[idx]
					if row.isFolder {
						if guiApp.listCollapsedFolders == nil {
							guiApp.listCollapsedFolders = map[string]bool{}
						}
						guiApp.listCollapsedFolders[row.folderName] = !guiApp.listCollapsedFolders[row.folderName]
						guiApp.reconstruirFilasExplorador()
						fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
					} else {
						guiApp.listSelectFilteredIndex(row.filtIdx)
					}
				} else if idx >= 0 && idx < len(guiApp.filtradas) {
					guiApp.listSelectFilteredIndex(idx)
				}
			}
			return 0
		}
	case gWMRButtonUp:
		// T9 + K12 + K16 + K18: Menú contextual clic derecho en Selección de mapas SIN abrir ni cambiar el mapa activo
		if guiApp != nil {
			x := int32(int16(lParam & 0xFFFF))
			y := int32(int16((lParam >> 16) & 0xFFFF))
			topOff := guiApp.listRecentStripHeightPx() + uiListHdrH()
			rowH := guiApp.listRowHeightPx()
			hitCharIdx := -1
			if y >= topOff {
				idx := guiApp.listScroll + int((y-topOff)/rowH)
				if idx >= 0 && idx < len(guiApp.listDisplayRows) {
					row := guiApp.listDisplayRows[idx]
					if !row.isFolder && row.charIdx >= 0 {
						hitCharIdx = row.charIdx
					}
				} else if idx >= 0 && idx < len(guiApp.filtradas) {
					hitCharIdx = guiApp.filtradas[idx]
				}
			}
			guiApp.listContextCharIdx = hitCharIdx
			var items []darkMenuItem
			if hitCharIdx >= 0 && guiApp.ecu != nil && hitCharIdx < len(guiApp.ecu.Caracteristicas) {
				propLbl := strings.ReplaceAll(tr("map_props", "Propiedades del mapa..."), " (F2 / K)", "")
				items = append(items,
					darkMenuItem{id: idMenuListMapProp, label: propLbl, shortcut: "F2"},
					darkMenuItem{id: idMenuOpenMapPinned, label: tr("ctx_open_map_win", "Abrir en ventana separada (Pin multi-mapa)")},
					darkMenuItem{id: idMenuListJumpHex, label: tr("ctx_jump_hex", "Saltar a dirección en Hexdump")},
					darkMenuItem{id: idMenuListDupMap, label: tr("ctx_dup_map", "Duplicar mapa")},
					darkMenuItem{id: idMenuMarkMap, label: tr("mark_map", "Marcar / Desmarcar mapa candidato"), shortcut: "M"},
					darkMenuItem{isSep: true},
				)
			}
			items = append(items,
				darkMenuItem{id: idMenuDAMOSDisplayMode, label: tr("ctx_cycle_desc", "Modo nombre: ID / Descripción WinOLS / Traducido")},
				darkMenuItem{id: idMenuToggleFolders, label: tr("ctx_toggle_folders", "Agrupar en carpetas (estilo WinOLS)"), checked: guiApp.listFoldersMode},
			)
			if guiApp.listFoldersMode {
				items = append(items,
					darkMenuItem{id: idMenuExpandAllFolders, label: tr("ctx_expand_all", "Expandir todas las carpetas")},
					darkMenuItem{id: idMenuCollapseAllFolders, label: tr("ctx_collapse_all", "Colapsar todas las carpetas")},
				)
			}
			if hitCharIdx >= 0 {
				items = append(items,
					darkMenuItem{isSep: true},
					darkMenuItem{id: idMenuListDelMap, label: tr("ctx_del_map", "Eliminar mapa de la lista")},
				)
			}
			pt := gPoint{X: x, Y: y}
			fnClientToScreen.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&pt)))
			guiApp.mostrarPopupOscuroEnXY(pt.X, pt.Y, items)
			return 0
		}
	case gWMMouseWhl:
		if guiApp != nil && len(guiApp.filtradas) > 0 {
			delta := int16((wParam >> 16) & 0xFFFF)
			if delta < 0 {
				guiApp.listScroll += 3
			} else {
				guiApp.listScroll -= 3
			}
			if guiApp.listScroll < 0 {
				guiApp.listScroll = 0
			}
			fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			return 0
		}
	case gWMKeyDown:
		if guiApp != nil && len(guiApp.filtradas) > 0 {
			switch wParam {
			case 0x24: // VK_HOME
				guiApp.listSelectFilteredIndex(0)
				return 0
			case 0x23: // VK_END
				guiApp.listSelectFilteredIndex(len(guiApp.filtradas) - 1)
				return 0
			case gVKUp:
				guiApp.listSelectFilteredIndex(guiApp.listSelIdx - 1)
				return 0
			case gVKDown:
				guiApp.listSelectFilteredIndex(guiApp.listSelIdx + 1)
				return 0
			}
		}
	}
	r, _, _ := fnDefWindowProcW.Call(uintptr(hwnd), uintptr(msg), wParam, lParam)
	return r
}
