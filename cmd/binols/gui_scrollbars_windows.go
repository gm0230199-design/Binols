//go:build windows

// Direct double-click cell editing in 2D Table & interactive dark-themed scrollbars
// for Hexdump, 2D Table, Dashboards/Reports, and Map Selection List.
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package main

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"syscall"
	"unsafe"

	"binols"
)

// posicionarEditorInline coloca el control EDIT sin borde (g.edtCellInline) centrado
// vertical y horizontalmente dentro del rectángulo exterior box (pintado por el canvas
// con fondo oscuro uniforme y marco nítido de acento de 2px).
func (g *guiAppState) posicionarEditorInline(box gRect, font syscall.Handle, fontH int32) {
	// Garantizar anchura mínima para que valores largos (ej. 17965, 1796.50) nunca
	// se recorten horizontalmente dentro de celdas estrechas de 16 columnas.
	txt := strings.TrimSpace(getCtrlText(g.edtCellInline))
	minW := int32(len(txt)*8 + 16)
	if minW < 54 {
		minW = 54
	}
	if box.Right-box.Left < minW {
		cx := (box.Left + box.Right) / 2
		box.Left = cx - minW/2
		box.Right = box.Left + minW
		if g.canvas != 0 {
			minX := int32(4)
			var maxX int32
			if g.triViewActive && g.triRectLeft.Right > g.triRectLeft.Left+16 {
				minX = g.triRectLeft.Left + 4
				maxX = g.triRectLeft.Right - 4
			} else {
				var cr gRect
				fnGetClientRect.Call(uintptr(g.canvas), uintptr(unsafe.Pointer(&cr)))
				maxX = cr.Right - 4
			}
			if box.Left < minX {
				box.Right += minX - box.Left
				box.Left = minX
			}
			if maxX > minX+8 && box.Right > maxX {
				shift := box.Right - maxX
				box.Left -= shift
				box.Right -= shift
				if box.Left < minX {
					box.Left = minX
				}
			}
		}
	}
	g.inlineBoxRect = box
	boxW := box.Right - box.Left
	boxH := box.Bottom - box.Top
	ew := boxW - 4
	if ew < 24 {
		ew = boxW - 2
	}
	eh := fontH + 2
	if eh > boxH-4 {
		eh = boxH - 4
	}
	if eh < 14 {
		eh = 14
	}
	ex := box.Left + (boxW-ew)/2
	ey := box.Top + (boxH-eh)/2
	if font != 0 {
		fnSendMessageW.Call(uintptr(g.edtCellInline), gWMSetFont, uintptr(font), 0)
	}
	// Quitar márgenes internos por defecto del control EDIT (EM_SETMARGINS = 0x00D3)
	fnSendMessageW.Call(uintptr(g.edtCellInline), 0x00D3, 3, 0)
	fnMoveWindow.Call(uintptr(g.edtCellInline), uintptr(ex), uintptr(ey), uintptr(ew), uintptr(eh), 1)
	fnShowWindow.Call(uintptr(g.edtCellInline), gSWShow)
	if g.canvas != 0 {
		fnInvalidateRect.Call(uintptr(g.canvas), 0, 0)
		fnUpdateWindow.Call(uintptr(g.canvas))
	}
	fnInvalidateRect.Call(uintptr(g.edtCellInline), 0, 1)
	fnSetFocus.Call(uintptr(g.edtCellInline))
	fnSendMessageW.Call(uintptr(g.edtCellInline), gEMSetSel, 0, ^uintptr(0))
}

// abrirEdicionCeldaInline2D abre un editor EDIT oscuro centrado directamente sobre la celda (r, c)
// de la Tabla 2D al pulsar Enter (preservando selecciones multi-celda activas) o doble clic.
func (g *guiAppState) abrirEdicionCeldaInline2D(r, c int) bool {
	return g.abrirEdicionCeldaInline2DModo(r, c, true)
}

func (g *guiAppState) abrirEdicionCeldaInline2DModo(r, c int, preserveMulti bool) bool {
	return g.abrirEdicionCeldaInline2DConPrefijo(r, c, preserveMulti, "")
}

func (g *guiAppState) abrirEdicionCeldaInline2DConPrefijo(r, c int, preserveMulti bool, prefijo string) bool {
	if g == nil || g.edtCellInline == 0 || g.ecu == nil || g.img == nil {
		return false
	}
	if r < 0 || r >= g.gridTotalR || c < 0 || c >= g.gridTotalC {
		return false
	}
	if g.gridCellW <= 0 || g.gridCellH <= 0 {
		return false
	}
	r0, c0, r1, c1 := g.rango2DSeleccionado()
	hasMulti := g.tieneMascaraSeleccion() || r1 > r0 || c1 > c0
	if !preserveMulti || !hasMulti || !g.celdaEnSeleccion2D(r, c) {
		g.limpiarMascaraSeleccion()
		g.selRow = r
		g.selCol = c
		g.selRowStart = r
		g.selColStart = c
	} else {
		g.selRow = r
		g.selCol = c
	}
	g.asegurarCelda2DVisible()
	g.sincronizarValorCeldaSeleccionada()

	visR := r - g.gridRowOff
	visC := c - g.gridColOff
	if visR < 0 || visR >= g.gridRows || visC < 0 || visC >= g.gridCols {
		return false
	}
	cx := g.gridOriginX + int32(visC)*g.gridCellW
	cy := g.gridOriginY + int32(visR)*g.gridCellH
	box := gRect{
		Left:   cx + 1,
		Top:    cy + 1,
		Right:  cx + g.gridCellW - 2,
		Bottom: cy + g.gridCellH - 2,
	}
	if box.Right-box.Left < uiPx32(34) {
		box.Right = box.Left + uiPx32(34)
	}
	if box.Bottom-box.Top < uiPx32(20) {
		box.Bottom = box.Top + uiPx32(20)
	}

	valTxt := strings.TrimSpace(getCtrlText(g.edtValor))
	if prefijo != "" {
		valTxt = prefijo
	}
	setCtrlText(g.edtCellInline, valTxt)
	g.inlineEditKind = 0
	g.inlineEditIdx = 0
	g.inlineCellRow = r
	g.inlineCellCol = c
	g.inlineCellActive = true

	g.posicionarEditorInline(box, g.fontUI, uiPx32(14))
	if prefijo != "" {
		n := len([]rune(prefijo))
		fnSendMessageW.Call(uintptr(g.edtCellInline), gEMSetSel, uintptr(n), uintptr(n))
	}
	return true
}

// abrirEdicionCeldaInlineHex abre el editor inline directamente sobre la celda activa del Hexdump
// conservando toda la selección de filas y columnas (bloque 2D o rango lineal) sin usar el recuadro superior.
func (g *guiAppState) abrirEdicionCeldaInlineHex(prefijo string) bool {
	if g == nil || g.img == nil || !g.hexEnsureSelection() {
		return false
	}
	return g.abrirEdicionCeldaInlineHexEn(g.hexSelEnd, prefijo)
}

func (g *guiAppState) abrirEdicionCeldaInlineHexEn(targetAddr uint64, prefijo string) bool {
	if g == nil || g.edtCellInline == 0 || g.img == nil || g.tabActiva != 3 || g.triViewActive {
		return false
	}
	if !g.hexEnsureSelection() {
		return false
	}
	step := g.hexStep()
	targetAddr = g.hexAlignAddr(targetAddr, step)
	if !g.hexAddrReadable(targetAddr, step) {
		targetAddr = g.hexSelEnd
	}
	perRow := g.hexColsPerRow(step)
	rowBytes := uint64(perRow * step)
	if rowBytes == 0 {
		return false
	}
	origin := g.hexOriginAddr() + uint64(g.hexPhaseOff)
	visRows := g.hexViewRows
	if visRows < 1 {
		visRows = 16
	}
	top := g.hexTopAddr()
	visEnd := top + uint64(visRows)*rowBytes
	if targetAddr < top && targetAddr >= origin {
		g.hexScrollOff = ((targetAddr - origin) / rowBytes) * rowBytes
		top = g.hexTopAddr()
		g.hexViewAddr = top
	} else if targetAddr >= visEnd && targetAddr >= origin {
		rowIdx := (targetAddr - origin) / rowBytes
		if rowIdx >= uint64(visRows) {
			g.hexScrollOff = (rowIdx - uint64(visRows) + 1) * rowBytes
			top = g.hexTopAddr()
			g.hexViewAddr = top
		}
	}
	if targetAddr < top {
		return false
	}
	rel := targetAddr - top
	visRow := int(rel / rowBytes)
	visCol := int((rel % rowBytes) / uint64(step))
	if visRow < 0 || visRow >= visRows || visCol < 0 || visCol >= perRow {
		return false
	}

	rowH := g.hexEffectiveRowH()
	cellW := g.hexCellWidth(step)
	cx := g.hexCellX(visCol, step)
	cy := uiHexTopY() + int32(visRow)*rowH
	box := gRect{
		Left:   cx - 1,
		Top:    cy + 1,
		Right:  cx + cellW - 1,
		Bottom: cy + rowH - 1,
	}
	if box.Right-box.Left < uiPx32(48) {
		box.Right = box.Left + uiPx32(48)
	}
	if box.Bottom-box.Top < uiPx32(20) {
		box.Bottom = box.Top + uiPx32(20)
	}

	valTxt := prefijo
	if valTxt == "" {
		if v, okV := g.hexReadCell(targetAddr, step); okV {
			valTxt = g.hexFormatValue(v, step)
		}
	}
	g.hexNibbleHas = false
	setCtrlText(g.edtCellInline, valTxt)
	g.inlineEditKind = 3
	g.inlineEditIdx = 0
	g.inlineCellActive = true

	g.posicionarEditorInline(box, g.fontMono, uiPx32(13))
	if prefijo != "" {
		n := len([]rune(prefijo))
		fnSendMessageW.Call(uintptr(g.edtCellInline), gEMSetSel, uintptr(n), uintptr(n))
	}
	return true
}

// abrirEdicionEjeInline2D abre el editor inline directamente sobre una cabecera de eje
// X (C00..C15) o Y (R00..R15) en la Tabla 2D, tanto antes como después de identificar el mapa.
func (g *guiAppState) abrirEdicionEjeInline2D(displayIsY bool, dispIdx int) bool {
	if g == nil || g.edtCellInline == 0 || g.ecu == nil || g.img == nil {
		return false
	}
	if g.selCharIdx < 0 || g.selCharIdx >= len(g.ecu.Caracteristicas) {
		return false
	}
	if g.gridCellW <= 0 || g.gridCellH <= 0 {
		return false
	}
	d := g.cargarDatosMapaActual()
	if d.filas <= 0 || d.cols <= 0 {
		return false
	}

	var box gRect
	var valTxt string
	if !displayIsY {
		if dispIdx < 0 || dispIdx >= d.cols {
			return false
		}
		vc := dispIdx - g.gridColOff
		if vc < 0 || vc >= g.gridCols {
			return false
		}
		x := g.gridOriginX + int32(vc)*g.gridCellW
		box = gRect{
			Left:   x + 1,
			Top:    g.gridColHdrTop - 1,
			Right:  x + g.gridCellW - 2,
			Bottom: g.gridColHdrTop + 19,
		}
		if d.tieneAxisX && dispIdx < len(d.axisX) {
			valTxt = formatAxisVal(d.axisX[dispIdx])
		} else {
			valTxt = strconv.Itoa(dispIdx)
		}
	} else {
		if d.filas < 2 || dispIdx < 0 || dispIdx >= d.filas {
			return false
		}
		vr := dispIdx - g.gridRowOff
		if vr < 0 || vr >= g.gridRows {
			return false
		}
		y := g.gridOriginY + int32(vr)*g.gridCellH
		box = gRect{
			Left:   g.gridRowHdrLeft,
			Top:    y + 1,
			Right:  g.gridOriginX - 3,
			Bottom: y + g.gridCellH - 2,
		}
		if d.tieneAxisY && dispIdx < len(d.axisY) {
			valTxt = formatAxisVal(d.axisY[dispIdx])
		} else {
			valTxt = strconv.Itoa(dispIdx)
		}
	}

	modelIsY := displayIsY
	if g.viewTranspose && g.tabActiva <= 2 {
		modelIsY = !displayIsY
	}

	setCtrlText(g.edtCellInline, valTxt)
	if modelIsY {
		g.inlineEditKind = 2
	} else {
		g.inlineEditKind = 1
	}
	g.inlineEditIdx = dispIdx
	g.inlineCellActive = true

	g.posicionarEditorInline(box, g.fontMono, 13)
	return true
}

// aplicarValorEjeInline actualiza una celda individual del eje X o Y del mapa activo.
// - Si el eje está enlazado en vivo a una dirección .bin (!EsPotencial && AxisAddr != nil && len(AxisPts)==0),
//   convierte inversamente con CompuMethod, escribe en g.img y registra en undoStack (Ctrl+Z).
// - Si el eje es manual o el mapa es potencial (antes de identificar), actualiza c.AxisX/c.AxisY
//   en memoria sin alterar bytes del .bin, reflejándose en 2D/Gráfica/3D/IA/exportación A2L/XDF.
func (g *guiAppState) aplicarValorEjeInline(modelIsY bool, idx int, rawStr string) bool {
	if g == nil || g.ecu == nil || g.img == nil || g.selCharIdx < 0 || g.selCharIdx >= len(g.ecu.Caracteristicas) {
		return false
	}
	c := &g.ecu.Caracteristicas[g.selCharIdx]
	filas, cols := 1, 1
	if len(c.Dims) >= 2 {
		filas, cols = c.Dims[0], c.Dims[1]
	} else if len(c.Dims) == 1 && c.Dims[0] > 0 {
		cols = c.Dims[0]
	}
	count := cols
	axisTag := "X"
	if modelIsY {
		count = filas
		axisTag = "Y"
	}
	if idx < 0 || idx >= count {
		return false
	}

	// Leer valores mostrados actuales (sin transponer) para expresiones relativas (+100, *1.1, +10%)
	prevTrans := g.viewTranspose
	g.viewTranspose = false
	dCur := g.cargarDatosMapaActual()
	g.viewTranspose = prevTrans

	curVal := float64(idx)
	var dispPts []float64
	if dCur.filas > 0 && dCur.cols > 0 {
		if !modelIsY && dCur.tieneAxisX && len(dCur.axisX) == count {
			dispPts = dCur.axisX
			curVal = dCur.axisX[idx]
		} else if modelIsY && dCur.tieneAxisY && len(dCur.axisY) == count {
			dispPts = dCur.axisY
			curVal = dCur.axisY[idx]
		}
	}

	newVal, okExpr := evaluarExpresionCeldaWinOLS(rawStr, curVal, binols.FormatFloat)
	if !okExpr || math.IsNaN(newVal) || math.IsInf(newVal, 0) {
		g.actualizarTituloYEstado(fmt.Sprintf(tr("st_invalid_expr", "Invalid value or expression: '%s'"), rawStr))
		return false
	}

	var addrPtr *uint64
	var ptsPtr *[]float64
	var convPtr *string
	var axFmt binols.ValueFormat
	var axBO string
	if !modelIsY {
		addrPtr = c.AxisXAddr
		ptsPtr = &c.AxisX
		convPtr = &c.AxisXConv
		axFmt = c.AxisXFormat
		axBO = c.AxisXByteOrder
	} else {
		addrPtr = c.AxisYAddr
		ptsPtr = &c.AxisY
		convPtr = &c.AxisYConv
		axFmt = c.AxisYFormat
		axBO = c.AxisYByteOrder
	}

	// Caso 1: Eje enlazado en vivo a dirección .bin -> escribir en memoria binaria con Undo real
	if !c.EsPotencial && addrPtr != nil && len(*ptsPtr) == 0 {
		axOff, okR := g.ecu.ResolverDireccion(g.img, *addrPtr)
		if !okR {
			axOff = *addrPtr
		}
		if axFmt == binols.FormatOtro {
			axFmt = binols.FormatUWord
		}
		if axBO == "" {
			axBO = c.ByteOrder
		}
		axSz := axFmt.Tamano()
		elemAddr := axOff + uint64(idx*axSz)

		rawTarget := newVal
		if *convPtr != "" {
			if cm, okCM := g.ecu.CompuMethods[*convPtr]; okCM {
				rawTarget = cm.AValorCrudo(newVal)
			}
		}
		antes, errR := g.img.Read(elemAddr, axSz)
		if errR != nil {
			g.actualizarTituloYEstado(fmt.Sprintf(tr("st_write_err", "Error writing value: %v"), errR))
			return false
		}
		if _, errW := escribirCeldaConFormato(g.img, elemAddr, axFmt, axBO, rawTarget); errW != nil {
			g.actualizarTituloYEstado(fmt.Sprintf(tr("st_write_err", "Error writing value: %v"), errW))
			return false
		}
		despues, _ := g.img.Read(elemAddr, axSz)
		desc := fmt.Sprintf("%s %s[%d]=%s", c.Nombre, axisTag, idx, formatAxisVal(newVal))
		g.registrarEdicion(elemAddr, antes, despues, desc)
		g.dirty = true
		g.actualizarTituloYEstado(fmt.Sprintf(tr("st_axis_bin_edited", "%s axis %s[%d] = %s written in .bin @ 0x%06X (Ctrl+Z to undo)"), c.Nombre, axisTag, idx, formatAxisVal(newVal), elemAddr))
		return true
	}

	// Caso 2: Eje manual / virtual (antes o después de identificar, sin tocar bytes del .bin)
	pts := make([]float64, count)
	if len(dispPts) == count {
		copy(pts, dispPts)
	} else if len(*ptsPtr) >= count {
		copy(pts, (*ptsPtr)[:count])
	} else {
		for i := 0; i < count; i++ {
			pts[i] = float64(i)
		}
	}
	pts[idx] = newVal
	*ptsPtr = pts
	*convPtr = "" // Los puntos ya están en valores físicos exactos introducidos por el usuario
	g.actualizarTituloYEstado(fmt.Sprintf(tr("st_axis_manual_edited", "%s axis %s[%d] = %s updated (press F2/K for full axis scale & units)"), c.Nombre, axisTag, idx, formatAxisVal(newVal)))
	return true
}

// confirmarEdicionCeldaInline guarda el valor escrito directamente en la celda o eje y cierra el editor inline.
func (g *guiAppState) confirmarEdicionCeldaInline() {
	if g == nil || !g.inlineCellActive {
		return
	}
	kind := g.inlineEditKind
	axIdx := g.inlineEditIdx
	txt := strings.TrimSpace(getCtrlText(g.edtCellInline))
	g.inlineCellActive = false
	g.inlineBoxRect = gRect{}
	if g.edtCellInline != 0 {
		fnShowWindow.Call(uintptr(g.edtCellInline), gSWHide)
	}
	if kind == 1 || kind == 2 {
		if txt != "" {
			g.aplicarValorEjeInline(kind == 2, axIdx, txt)
		}
	} else if kind == 3 {
		if txt != "" {
			g.hexAplicarValorEditado(txt)
		}
	} else {
		// Conservar selección múltiple activa (rango rectangular o máscara) cuando se pulsa Enter
		// sobre una celda perteneciente a la selección; solo colapsar si era una celda individual.
		r0, c0, r1, c1 := g.rango2DSeleccionado()
		hasMulti := g.tieneMascaraSeleccion() || r1 > r0 || c1 > c0
		if !hasMulti || !g.celdaEnSeleccion2D(g.inlineCellRow, g.inlineCellCol) {
			g.selRow = g.inlineCellRow
			g.selCol = g.inlineCellCol
			g.selRowStart = g.inlineCellRow
			g.selColStart = g.inlineCellCol
		}
		if txt != "" {
			setCtrlText(g.edtValor, txt)
			g.aplicarValorEditadoTexto(txt)
		}
	}
	if g.triViewActive {
		g.sincronizarTriViewHexConCelda()
	}
	if g.canvas != 0 {
		fnSetFocus.Call(uintptr(g.canvas))
		fnInvalidateRect.Call(uintptr(g.canvas), 0, 0)
	}
}

// cancelarEdicionCeldaInline oculta el editor inline sin modificar el binario.
func (g *guiAppState) cancelarEdicionCeldaInline() {
	if g == nil || !g.inlineCellActive {
		return
	}
	g.inlineCellActive = false
	g.inlineBoxRect = gRect{}
	if g.edtCellInline != 0 {
		fnShowWindow.Call(uintptr(g.edtCellInline), gSWHide)
	}
	if g.canvas != 0 {
		fnSetFocus.Call(uintptr(g.canvas))
		fnInvalidateRect.Call(uintptr(g.canvas), 0, 0)
	}
}

// asegurarCelda2DVisible ajusta gridRowOff y gridColOff cuando la selección sale del área visible.
func (g *guiAppState) asegurarCelda2DVisible() {
	if g.gridRows > 0 && g.gridTotalR > g.gridRows {
		if g.selRow < g.gridRowOff {
			g.gridRowOff = g.selRow
		} else if g.selRow >= g.gridRowOff+g.gridRows {
			g.gridRowOff = g.selRow - g.gridRows + 1
		}
		maxR := g.gridTotalR - g.gridRows
		if g.gridRowOff > maxR {
			g.gridRowOff = maxR
		}
		if g.gridRowOff < 0 {
			g.gridRowOff = 0
		}
	} else {
		g.gridRowOff = 0
	}
	if g.gridCols > 0 && g.gridTotalC > g.gridCols {
		if g.selCol < g.gridColOff {
			g.gridColOff = g.selCol
		} else if g.selCol >= g.gridColOff+g.gridCols {
			g.gridColOff = g.selCol - g.gridCols + 1
		}
		maxC := g.gridTotalC - g.gridCols
		if g.gridColOff > maxC {
			g.gridColOff = maxC
		}
		if g.gridColOff < 0 {
			g.gridColOff = 0
		}
	} else {
		g.gridColOff = 0
	}
}

// resetCanvasScrollbars reinicia los rectángulos de hit-test antes de cada frame del canvas.
func (g *guiAppState) resetCanvasScrollbars() {
	g.vSBVisible = false
	g.hSBVisible = false
	g.triLeftVSBVisible = false
}

// dibujarScrollbarVerticalCanvas pinta una barra de desplazamiento vertical oscura acorde a currentTheme()
// y registra sus coordenadas para clic directo en pista y arrastre continuo con el ratón.
func (g *guiAppState) dibujarScrollbarVerticalCanvas(hdc syscall.Handle, x1, y1, x2, y2 int32, pos, vis, total int64) {
	if total <= vis || vis <= 0 || y2-y1 < 36 || x2-x1 < 6 {
		g.vSBVisible = false
		return
	}
	maxPos := total - vis
	if pos < 0 {
		pos = 0
	}
	if pos > maxPos {
		pos = maxPos
	}

	th := currentTheme()
	trackBg := darkenRGB(th.Panel, 0.18)
	fillSolidRect(hdc, x1, y1, x2, y2, trackBg.r, trackBg.g, trackBg.b)
	frameSolidRect(hdc, x1, y1, x2, y2, th.Border.r, th.Border.g, th.Border.b)

	trackH := y2 - y1 - 4
	thumbH := int32(float64(vis) / float64(total) * float64(trackH))
	if thumbH < 26 {
		thumbH = 26
	}
	if thumbH > trackH {
		thumbH = trackH
	}
	avail := trackH - thumbH
	thumbY := y1 + 2
	if avail > 0 && maxPos > 0 {
		thumbY += int32(float64(pos)/float64(maxPos)*float64(avail) + 0.5)
	}

	thumbCol := blendRGB(th.Surface, th.Accent, 0.32)
	thumbBd := blendRGB(th.Border, th.Accent, 0.48)
	if g.vSBDragging {
		thumbCol = blendRGB(th.Surface, th.Accent, 0.65)
		thumbBd = th.Accent
	}
	fillSolidRect(hdc, x1+2, thumbY, x2-2, thumbY+thumbH, thumbCol.r, thumbCol.g, thumbCol.b)
	frameSolidRect(hdc, x1+2, thumbY, x2-2, thumbY+thumbH, thumbBd.r, thumbBd.g, thumbBd.b)

	// Tres líneas sutiles de agarre en el centro del thumb
	if thumbH >= 32 {
		midY := thumbY + thumbH/2
		grip := lightenRGB(thumbCol, 0.28)
		drawLine(hdc, x1+4, midY-3, x2-4, midY-3, 1, grip.r, grip.g, grip.b)
		drawLine(hdc, x1+4, midY, x2-4, midY, 1, grip.r, grip.g, grip.b)
		drawLine(hdc, x1+4, midY+3, x2-4, midY+3, 1, grip.r, grip.g, grip.b)
	}

	g.vSBVisible = true
	g.vSBRect = gRect{Left: x1, Top: y1, Right: x2, Bottom: y2}
	g.vSBThumbY1 = thumbY
	g.vSBThumbY2 = thumbY + thumbH
	g.vSBPos = pos
	g.vSBVis = vis
	g.vSBTotal = total
}

// dibujarScrollbarHorizontalCanvas pinta una barra de desplazamiento horizontal oscura acorde a currentTheme().
func (g *guiAppState) dibujarScrollbarHorizontalCanvas(hdc syscall.Handle, x1, y1, x2, y2 int32, pos, vis, total int64) {
	if total <= vis || vis <= 0 || x2-x1 < 36 || y2-y1 < 6 {
		g.hSBVisible = false
		return
	}
	maxPos := total - vis
	if pos < 0 {
		pos = 0
	}
	if pos > maxPos {
		pos = maxPos
	}

	th := currentTheme()
	trackBg := darkenRGB(th.Panel, 0.18)
	fillSolidRect(hdc, x1, y1, x2, y2, trackBg.r, trackBg.g, trackBg.b)
	frameSolidRect(hdc, x1, y1, x2, y2, th.Border.r, th.Border.g, th.Border.b)

	trackW := x2 - x1 - 4
	thumbW := int32(float64(vis) / float64(total) * float64(trackW))
	if thumbW < 26 {
		thumbW = 26
	}
	if thumbW > trackW {
		thumbW = trackW
	}
	avail := trackW - thumbW
	thumbX := x1 + 2
	if avail > 0 && maxPos > 0 {
		thumbX += int32(float64(pos)/float64(maxPos)*float64(avail) + 0.5)
	}

	thumbCol := blendRGB(th.Surface, th.Accent, 0.32)
	thumbBd := blendRGB(th.Border, th.Accent, 0.48)
	if g.hSBDragging {
		thumbCol = blendRGB(th.Surface, th.Accent, 0.65)
		thumbBd = th.Accent
	}
	fillSolidRect(hdc, thumbX, y1+2, thumbX+thumbW, y2-2, thumbCol.r, thumbCol.g, thumbCol.b)
	frameSolidRect(hdc, thumbX, y1+2, thumbX+thumbW, y2-2, thumbBd.r, thumbBd.g, thumbBd.b)

	g.hSBVisible = true
	g.hSBRect = gRect{Left: x1, Top: y1, Right: x2, Bottom: y2}
	g.hSBThumbX1 = thumbX
	g.hSBThumbX2 = thumbX + thumbW
	g.hSBPos = pos
	g.hSBVis = vis
	g.hSBTotal = total
}

func (g *guiAppState) aplicarPosScrollbarVertical(newPos int64) {
	maxPos := g.vSBTotal - g.vSBVis
	if maxPos < 0 {
		maxPos = 0
	}
	if newPos < 0 {
		newPos = 0
	}
	if newPos > maxPos {
		newPos = maxPos
	}
	switch {
	case g.triViewActive && g.triVSBTarget == 1: // Tri-View Tabla 2D (filas)
		g.cancelarEdicionCeldaInline()
		g.gridRowOff = int(newPos)
	case g.triViewActive && g.triVSBTarget == 2: // Tri-View Hexdump
		g.hexScrollOff = uint64(newPos) * uint64(g.hexRowBytes(g.hexStep()))
	case g.tabActiva == 3: // Hexdump (filas dinámicas según hexCols y step)
		g.hexScrollOff = uint64(newPos) * uint64(g.hexRowBytes(g.hexStep()))
	case g.tabActiva == 0: // Tabla 2D (filas)
		g.cancelarEdicionCeldaInline()
		g.gridRowOff = int(newPos)
	case g.tabActiva >= 4: // Dashboards / Informes / Plugins
		g.dashScroll = int32(newPos)
	}
}

func (g *guiAppState) aplicarPosScrollbarHorizontal(newPos int64) {
	maxPos := g.hSBTotal - g.hSBVis
	if maxPos < 0 {
		maxPos = 0
	}
	if newPos < 0 {
		newPos = 0
	}
	if newPos > maxPos {
		newPos = maxPos
	}
	if g.tabActiva == 0 || g.triViewActive {
		g.cancelarEdicionCeldaInline()
		g.gridColOff = int(newPos)
	}
}

func (g *guiAppState) posVerticalDesdeThumbY(thumbTop int32) int64 {
	trackH := (g.vSBRect.Bottom - g.vSBRect.Top) - 4
	thumbH := g.vSBThumbY2 - g.vSBThumbY1
	avail := trackH - thumbH
	maxPos := g.vSBTotal - g.vSBVis
	if avail <= 0 || maxPos <= 0 {
		return 0
	}
	rel := thumbTop - (g.vSBRect.Top + 2)
	if rel <= 0 {
		return 0
	}
	if rel >= avail {
		return maxPos
	}
	return int64(float64(rel)/float64(avail)*float64(maxPos) + 0.5)
}

func (g *guiAppState) posHorizontalDesdeThumbX(thumbLeft int32) int64 {
	trackW := (g.hSBRect.Right - g.hSBRect.Left) - 4
	thumbW := g.hSBThumbX2 - g.hSBThumbX1
	avail := trackW - thumbW
	maxPos := g.hSBTotal - g.hSBVis
	if avail <= 0 || maxPos <= 0 {
		return 0
	}
	rel := thumbLeft - (g.hSBRect.Left + 2)
	if rel <= 0 {
		return 0
	}
	if rel >= avail {
		return maxPos
	}
	return int64(float64(rel)/float64(avail)*float64(maxPos) + 0.5)
}

// canvasScrollbarMouseDown intercepta clics sobre las scrollbars del canvas (pista o thumb).
func (g *guiAppState) canvasScrollbarMouseDown(hwnd syscall.Handle, x, y int32) bool {
	if g.triViewActive && g.triLeftVSBVisible && x >= g.triLeftVSBRect.Left-2 && x <= g.triLeftVSBRect.Right+2 && y >= g.triLeftVSBRect.Top && y <= g.triLeftVSBRect.Bottom {
		g.vSBRect = g.triLeftVSBRect
		g.vSBThumbY1 = g.triLeftVSBThumbY1
		g.vSBThumbY2 = g.triLeftVSBThumbY2
		g.vSBPos = g.triLeftVSBPos
		g.vSBVis = g.triLeftVSBVis
		g.vSBTotal = g.triLeftVSBTotal
		g.triVSBTarget = 1
		fnSetFocus.Call(uintptr(hwnd))
		thumbH := g.vSBThumbY2 - g.vSBThumbY1
		if y >= g.vSBThumbY1 && y <= g.vSBThumbY2 {
			g.vSBDragOff = y - g.vSBThumbY1
		} else {
			g.vSBDragOff = thumbH / 2
			g.aplicarPosScrollbarVertical(g.posVerticalDesdeThumbY(y - g.vSBDragOff))
		}
		g.vSBDragging = true
		fnSetCapture.Call(uintptr(hwnd))
		fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
		return true
	}
	if g.vSBVisible && x >= g.vSBRect.Left-2 && x <= g.vSBRect.Right+2 && y >= g.vSBRect.Top && y <= g.vSBRect.Bottom {
		if g.triViewActive {
			g.triVSBTarget = 2
		} else {
			g.triVSBTarget = 0
		}
		fnSetFocus.Call(uintptr(hwnd))
		thumbH := g.vSBThumbY2 - g.vSBThumbY1
		if y >= g.vSBThumbY1 && y <= g.vSBThumbY2 {
			g.vSBDragOff = y - g.vSBThumbY1
		} else {
			g.vSBDragOff = thumbH / 2
			g.aplicarPosScrollbarVertical(g.posVerticalDesdeThumbY(y - g.vSBDragOff))
		}
		g.vSBDragging = true
		fnSetCapture.Call(uintptr(hwnd))
		fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
		return true
	}
	if g.hSBVisible && x >= g.hSBRect.Left && x <= g.hSBRect.Right && y >= g.hSBRect.Top-2 && y <= g.hSBRect.Bottom+2 {
		fnSetFocus.Call(uintptr(hwnd))
		thumbW := g.hSBThumbX2 - g.hSBThumbX1
		if x >= g.hSBThumbX1 && x <= g.hSBThumbX2 {
			g.hSBDragOff = x - g.hSBThumbX1
		} else {
			g.hSBDragOff = thumbW / 2
			g.aplicarPosScrollbarHorizontal(g.posHorizontalDesdeThumbX(x - g.hSBDragOff))
		}
		g.hSBDragging = true
		fnSetCapture.Call(uintptr(hwnd))
		fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
		return true
	}
	return false
}

func (g *guiAppState) canvasScrollbarMouseMove(hwnd syscall.Handle, x, y int32) bool {
	if g.vSBDragging {
		g.aplicarPosScrollbarVertical(g.posVerticalDesdeThumbY(y - g.vSBDragOff))
		fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
		return true
	}
	if g.hSBDragging {
		g.aplicarPosScrollbarHorizontal(g.posHorizontalDesdeThumbX(x - g.hSBDragOff))
		fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
		return true
	}
	return false
}

func (g *guiAppState) canvasScrollbarMouseUp(hwnd syscall.Handle) bool {
	if g.vSBDragging || g.hSBDragging {
		g.vSBDragging = false
		g.hSBDragging = false
		g.triVSBTarget = 0
		fnReleaseCapture.Call()
		fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
		return true
	}
	return false
}

// ============================================================================
// Reusable interactive dark vertical scrollbar & DPI-exact dialog sizing helpers
// ============================================================================

// darkVScrollBar implements an interactive dark-themed vertical scrollbar
// (track click, thumb drag with SetCapture/ReleaseCapture, and clamped wheel scroll)
// shared across custom-painted dialogs, panels, and popup menus.
type darkVScrollBar struct {
	visible  bool
	rect     gRect
	thumbY1  int32
	thumbY2  int32
	pos      int
	vis      int
	total    int
	dragging bool
	dragOff  int32
}

// clampScrollPos clamps a scroll position to [0, max(0, total-vis)].
func clampScrollPos(pos, vis, total int) int {
	if vis <= 0 || total <= vis {
		return 0
	}
	maxPos := total - vis
	if pos < 0 {
		return 0
	}
	if pos > maxPos {
		return maxPos
	}
	return pos
}

// calcThumb computes the thumb [y1, y2] pixel coordinates inside track [trackY1, trackY2].
func (sb *darkVScrollBar) calcThumb(trackY1, trackY2 int32, pos, vis, total int) (int32, int32, bool) {
	if total <= vis || vis <= 0 || trackY2-trackY1 < 24 {
		return 0, 0, false
	}
	maxPos := total - vis
	pos = clampScrollPos(pos, vis, total)
	innerH := trackY2 - trackY1 - 4
	if innerH < 16 {
		return 0, 0, false
	}
	thumbH := int32(float64(vis) / float64(total) * float64(innerH))
	if thumbH < 24 {
		thumbH = 24
	}
	if thumbH > innerH {
		thumbH = innerH
	}
	avail := innerH - thumbH
	thumbY := trackY1 + 2
	if avail > 0 && maxPos > 0 {
		thumbY += int32(float64(pos)/float64(maxPos)*float64(avail) + 0.5)
	}
	return thumbY, thumbY + thumbH, true
}

// posFromThumbTop maps a thumb top Y coordinate back to a clamped item/pixel scroll offset.
func (sb *darkVScrollBar) posFromThumbTop(thumbTop int32) int {
	if sb.total <= sb.vis || sb.vis <= 0 {
		return 0
	}
	innerH := (sb.rect.Bottom - sb.rect.Top) - 4
	thumbH := sb.thumbY2 - sb.thumbY1
	avail := innerH - thumbH
	maxPos := sb.total - sb.vis
	if avail <= 0 || maxPos <= 0 {
		return 0
	}
	rel := thumbTop - (sb.rect.Top + 2)
	if rel <= 0 {
		return 0
	}
	if rel >= avail {
		return maxPos
	}
	return int(float64(rel)/float64(avail)*float64(maxPos) + 0.5)
}

// Draw renders the dark scrollbar and caches hit-test geometry for mouse interaction.
func (sb *darkVScrollBar) Draw(hdc syscall.Handle, x1, y1, x2, y2 int32, pos, vis, total int) {
	pos = clampScrollPos(pos, vis, total)
	ty1, ty2, ok := sb.calcThumb(y1, y2, pos, vis, total)
	if !ok || x2-x1 < 6 {
		sb.visible = false
		sb.pos = pos
		sb.vis = vis
		sb.total = total
		return
	}
	th := currentTheme()
	trackBg := darkenRGB(th.Panel, 0.18)
	fillSolidRect(hdc, x1, y1, x2, y2, trackBg.r, trackBg.g, trackBg.b)
	frameSolidRect(hdc, x1, y1, x2, y2, th.Border.r, th.Border.g, th.Border.b)

	thumbCol := blendRGB(th.Surface, th.Accent, 0.34)
	thumbBd := blendRGB(th.Border, th.Accent, 0.50)
	if sb.dragging {
		thumbCol = blendRGB(th.Surface, th.Accent, 0.68)
		thumbBd = th.Accent
	}
	fillSolidRect(hdc, x1+2, ty1, x2-2, ty2, thumbCol.r, thumbCol.g, thumbCol.b)
	frameSolidRect(hdc, x1+2, ty1, x2-2, ty2, thumbBd.r, thumbBd.g, thumbBd.b)

	if ty2-ty1 >= 30 && x2-x1 >= 10 {
		midY := (ty1 + ty2) / 2
		grip := lightenRGB(thumbCol, 0.28)
		drawLine(hdc, x1+4, midY-3, x2-4, midY-3, 1, grip.r, grip.g, grip.b)
		drawLine(hdc, x1+4, midY, x2-4, midY, 1, grip.r, grip.g, grip.b)
		drawLine(hdc, x1+4, midY+3, x2-4, midY+3, 1, grip.r, grip.g, grip.b)
	}

	sb.visible = true
	sb.rect = gRect{Left: x1, Top: y1, Right: x2, Bottom: y2}
	sb.thumbY1 = ty1
	sb.thumbY2 = ty2
	sb.pos = pos
	sb.vis = vis
	sb.total = total
}

// OnLButtonDown handles a left-click on the thumb or track. Returns (handled, newPos).
func (sb *darkVScrollBar) OnLButtonDown(hwnd syscall.Handle, x, y int32) (bool, int) {
	if !sb.visible {
		return false, sb.pos
	}
	if x < sb.rect.Left-2 || x > sb.rect.Right+2 || y < sb.rect.Top || y > sb.rect.Bottom {
		return false, sb.pos
	}
	thumbH := sb.thumbY2 - sb.thumbY1
	newPos := sb.pos
	if y >= sb.thumbY1 && y <= sb.thumbY2 {
		sb.dragOff = y - sb.thumbY1
	} else {
		sb.dragOff = thumbH / 2
		newPos = sb.posFromThumbTop(y - sb.dragOff)
		sb.pos = newPos
	}
	sb.dragging = true
	if hwnd != 0 {
		fnSetCapture.Call(uintptr(hwnd))
	}
	return true, newPos
}

// OnMouseMove updates scroll position while dragging the thumb.
func (sb *darkVScrollBar) OnMouseMove(y int32) (bool, int) {
	if !sb.dragging {
		return false, sb.pos
	}
	newPos := sb.posFromThumbTop(y - sb.dragOff)
	sb.pos = newPos
	return true, newPos
}

// OnLButtonUp ends thumb dragging and releases mouse capture.
func (sb *darkVScrollBar) OnLButtonUp() bool {
	if !sb.dragging {
		return false
	}
	sb.dragging = false
	fnReleaseCapture.Call()
	return true
}

// OnWheel computes the next clamped scroll position for a WM_MOUSEWHEEL delta.
func (sb *darkVScrollBar) OnWheel(curPos int, delta int16, step int) (bool, int) {
	if step < 1 {
		step = 1
	}
	next := curPos
	if delta > 0 {
		next -= step
	} else if delta < 0 {
		next += step
	}
	next = clampScrollPos(next, sb.vis, sb.total)
	return next != curPos, next
}

// ajustarTamanoVentanaCliente converts desired client width/height into exact outer
// window width/height via AdjustWindowRectEx so dialogs never exhibit dead space or clipped edges.
func ajustarTamanoVentanaCliente(clientW, clientH int32, style, exStyle uint32) (int32, int32) {
	adj := gRect{Left: 0, Top: 0, Right: clientW, Bottom: clientH}
	fnProcAdjustWindowRectEx.Call(uintptr(unsafe.Pointer(&adj)), uintptr(style), 0, uintptr(exStyle))
	w := adj.Right - adj.Left
	h := adj.Bottom - adj.Top
	if w < clientW {
		w = clientW + 16
	}
	if h < clientH {
		h = clientH + 39
	}
	return w, h
}

// centrarVentanaSobrePadre returns centered (x, y) coordinates clamped to the work area.
func centrarVentanaSobrePadre(parent syscall.Handle, winW, winH int32) (int32, int32) {
	scrW, _, _ := fnGetSystemMetrics.Call(0)
	scrH, _, _ := fnGetSystemMetrics.Call(1)
	sw, sh := int32(scrW), int32(scrH)
	if sw < 640 {
		sw = 1280
	}
	if sh < 480 {
		sh = 720
	}
	x := (sw - winW) / 2
	y := (sh - winH) / 2
	if parent != 0 {
		var pr gRect
		fnGetWindowRect.Call(uintptr(parent), uintptr(unsafe.Pointer(&pr)))
		if pr.Right > pr.Left && pr.Bottom > pr.Top {
			x = pr.Left + (pr.Right-pr.Left-winW)/2
			y = pr.Top + (pr.Bottom-pr.Top-winH)/2
		}
	}
	if x+winW > sw-16 {
		x = sw - winW - 16
	}
	if y+winH > sh-48 {
		y = sh - winH - 48
	}
	if x < 16 {
		x = 16
	}
	if y < 16 {
		y = 16
	}
	return x, y
}
