//go:build windows

// Global 2D Binary Waveform viewer (WinOLS 5 style 2D oscilloscope) + live 3D Preview inset:
//   - Renders continuous 8/16/32-bit, Signed (+/-), and Float32 waveforms across the entire binary.
//   - Overlays green/red labeled map bounding boxes for all A2L/XDF/Potential maps in view.
//   - Supports yellow horizontal drag-selection (press 'K' to create a map), wheel scroll,
//     Ctrl+Wheel zoom, full-binary minimap bar, and an optional top-right 3D Preview inset.
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package main

import (
	"encoding/binary"
	"fmt"
	"math"
	"path/filepath"
	"sort"
	"syscall"

	"binols"
)

func (g *guiAppState) bin2DStep() int {
	if g.viewFloat {
		return 4
	}
	step := g.viewBits / 8
	if step != 1 && step != 2 && step != 4 {
		return 1
	}
	return step
}

func (g *guiAppState) bin2DWindowSamples() int {
	if g.bin2DSamples < 32 {
		if g.bin2DSamples <= 0 {
			return 256
		}
		return 32
	}
	if g.bin2DSamples > 1024 {
		return 1024
	}
	return g.bin2DSamples
}

func (g *guiAppState) bin2DReadSample(b []byte, step int) float64 {
	if len(b) < step {
		return 0
	}
	if g.viewFloat && step == 4 {
		var u uint32
		if g.viewBigEnd {
			u = binary.BigEndian.Uint32(b)
		} else {
			u = binary.LittleEndian.Uint32(b)
		}
		f := float64(math.Float32frombits(u))
		if math.IsNaN(f) || math.IsInf(f, 0) {
			return 0
		}
		return f
	}
	switch step {
	case 1:
		if g.viewSigned {
			return float64(int8(b[0]))
		}
		return float64(b[0])
	case 2:
		var u uint16
		if g.viewBigEnd {
			u = binary.BigEndian.Uint16(b)
		} else {
			u = binary.LittleEndian.Uint16(b)
		}
		if g.viewSigned {
			return float64(int16(u))
		}
		return float64(u)
	case 4:
		var u uint32
		if g.viewBigEnd {
			u = binary.BigEndian.Uint32(b)
		} else {
			u = binary.LittleEndian.Uint32(b)
		}
		if g.viewSigned {
			return float64(int32(u))
		}
		return float64(u)
	default:
		return float64(b[0])
	}
}

func (g *guiAppState) bin2DAddrFromX(x, padL, pw int32) uint64 {
	step := g.bin2DStep()
	samples := g.bin2DWindowSamples()
	baseImg := uint64(0)
	if g.img != nil && len(g.img.Segmentos) > 0 {
		baseImg = g.img.Segmentos[0].Inicio
	}
	startAddr := baseImg + g.bin2DOff
	if pw <= 1 {
		return startAddr
	}
	// Inversa exacta de wavePts[i].x = float64(pw-1) * float64(i) / float64(samples-1)
	frac := float64(x-padL) / float64(pw-1)
	if frac < 0 {
		frac = 0
	}
	if frac > 1 {
		frac = 1
	}
	idx := int(math.Round(frac * float64(samples-1)))
	if idx < 0 {
		idx = 0
	}
	if idx >= samples {
		idx = samples - 1
	}
	return startAddr + uint64(idx*step)
}

func (g *guiAppState) centrarBin2DEnMapaActivo() {
	if g.img == nil || g.ecu == nil || g.selCharIdx < 0 || g.selCharIdx >= len(g.ecu.Caracteristicas) {
		return
	}
	c := &g.ecu.Caracteristicas[g.selCharIdx]
	if c.Address == nil {
		return
	}
	off, ok := g.ecu.ResolverDireccion(g.img, *c.Address)
	if !ok {
		return
	}
	baseImg := uint64(0)
	if len(g.img.Segmentos) > 0 {
		baseImg = g.img.Segmentos[0].Inicio
	}
	if off < baseImg {
		return
	}
	rel := off - baseImg
	// Dejar un margen izquierdo de 32 bytes para ver los ejes Bosch previos al mapa
	if rel > 32 {
		g.bin2DOff = (rel - 32) & ^uint64(1)
	} else {
		g.bin2DOff = 0
	}
}

func (g *guiAppState) pintarBinario2DCanvas(hdc syscall.Handle, w, h int32) {
	th := currentTheme()
	if g.img == nil {
		drawTextAt(hdc, g.fontUI, tr("step2", "2. Pulsa 'Abrir Bin' (Ctrl+B) para cargar el archivo binario."),
			24, 24, w-24, h-24, th.Muted.r, th.Muted.g, th.Muted.b, gDTLeft|gDTVCenter|gDTSingleLine)
		return
	}
	baseImg := uint64(0)
	if len(g.img.Segmentos) > 0 {
		baseImg = g.img.Segmentos[0].Inicio
	}
	totalBytes := uint64(g.img.TotalBytes())
	step := g.bin2DStep()
	samples := g.bin2DWindowSamples()
	winBytes := uint64(samples * step)
	if totalBytes > winBytes && g.bin2DOff > totalBytes-winBytes {
		g.bin2DOff = totalBytes - winBytes
	}
	startAddr := baseImg + g.bin2DOff
	endAddr := startAddr + winBytes

	// Cabecera superior (30px) con píldora HD, estado y guía rápida de atajos
	fillGradRectV(hdc, 0, 0, w, 30, th.Surface, th.Panel)
	drawLine(hdc, 0, 30, w, 30, 1, th.Border.r, th.Border.g, th.Border.b)
	drawEdgeGlowPill(hdc, 10, 4, 86, 26, 6, rgbColor{0x38, 0xBD, 0xF8})
	drawTextAt(hdc, g.fontMono, "2D BIN HD", 12, 4, 84, 26, 0xBA, 0xE6, 0xFD, gDTCenter|gDTVCenter|gDTSingleLine)
	selTxt := tr("bin2d_hint", "←/→:Mover +/-:Zoom A:AutoY E:Snap N/P:Mapa Shift+N/P:Diff K:Crear")
	var selMatch binols.WaveformMapMatch
	var selSummary string
	hasSelRange := g.bin2DSelValid && g.bin2DSelStart != g.bin2DSelEnd
	if hasSelRange {
		lo, hi := g.bin2DSelStart, g.bin2DSelEnd
		if hi < lo {
			lo, hi = hi, lo
		}
		selMatch = binols.AnalizarOndaSeleccion(g.img, lo, hi, step, g.viewBigEnd, g.viewSigned, g.viewFloat, g.perfilECU)
		selSummary = formatearResumenOndaI18n(selMatch, int((hi-lo)/uint64(step))+1)
		if selSummary != "" {
			selTxt = fmt.Sprintf("Sel %s..%s | %s | %s", g.formatDispAddr(lo), g.formatDispAddr(hi), selSummary, tr("bin2d_k_create", "K:Crear"))
		} else {
			selTxt = fmt.Sprintf("Sel %s..%s (%d B) | %s | %s", g.formatDispAddr(lo), g.formatDispAddr(hi), hi-lo+uint64(step), tr("bin2d_k_create", "K:Crear"), tr("bin2d_esc_clear", "Esc:Limpiar"))
		}
	}
	autoTag := ""
	if g.viewOrigPreview && len(g.imgOrig) > 0 {
		autoTag += " [ORIG]"
	}
	if g.bin2DAutoScale {
		autoTag += " [AutoY]"
	}
	if zy := g.bin2DZoomYPct(); zy > 100 {
		autoTag += fmt.Sprintf(" [Y:%d%%]", zy)
	}
	hdr := fmt.Sprintf("%s @ %s..%s | %s%s | %s",
		filepath.Base(g.binPath), g.formatDispAddr(startAddr), g.formatDispAddr(endAddr), g.modoVistaTexto(), autoTag, selTxt)
	drawTextAt(hdc, g.fontMono, hdr, 96, 0, w-10, 30, th.Text.r, th.Text.g, th.Text.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000)

	padL, padR, padT, padB := int32(16), int32(78), int32(54), int32(64)
	pw := w - padL - padR
	ph := h - padT - padB
	if pw < 100 || ph < 80 {
		return
	}
	g.bin2DPlotL = padL
	g.bin2DPlotW = pw
	g.bin2DPlotT = padT
	g.bin2DPlotH = ph

	// Leer muestras del rango visible (si View Original está ON, previsualizar referencia sin alterar g.img)
	chunk, err := g.img.Read(startAddr, int(winBytes))
	if err != nil || len(chunk) < step {
		return
	}
	if g.viewOrigPreview && len(g.imgOrig) > 0 && startAddr >= baseImg {
		if origChunk, okS := g.origSliceAt(int(startAddr-baseImg), len(chunk)); okS {
			chunk = origChunk
		}
	}
	nSamp := len(chunk) / step
	vals := make([]float64, nSamp)
	minY, maxY := 0.0, 255.0
	if g.viewFloat && step == 4 {
		minY, maxY = math.Inf(1), math.Inf(-1)
		for i := 0; i < nSamp; i++ {
			v := g.bin2DReadSample(chunk[i*step:(i+1)*step], step)
			vals[i] = v
			if v < minY {
				minY = v
			}
			if v > maxY {
				maxY = v
			}
		}
		if math.IsInf(minY, 1) || maxY-minY < 1e-6 {
			minY, maxY = -10, 10
		}
	} else {
		for i := 0; i < nSamp; i++ {
			vals[i] = g.bin2DReadSample(chunk[i*step:(i+1)*step], step)
		}
		switch step {
		case 1:
			if g.viewSigned {
				minY, maxY = -128, 127
			} else {
				minY, maxY = 0, 255
			}
		case 2:
			if g.viewSigned {
				minY, maxY = -32768, 32767
			} else {
				minY, maxY = 0, 65535
			}
		case 4:
			if g.viewSigned {
				minY, maxY = -2147483648, 2147483647
			} else {
				minY, maxY = 0, 4294967295
			}
		}
	}
	// Auto-escala vertical opcional (tecla A): ajusta Y al min/max visible con 5% de margen
	if g.bin2DAutoScale && nSamp > 0 {
		loV, hiV := vals[0], vals[0]
		for _, v := range vals[1:] {
			if v < loV {
				loV = v
			}
			if v > hiV {
				hiV = v
			}
		}
		if hiV-loV > 1e-6 {
			padV := (hiV - loV) * 0.05
			minY, maxY = loV-padV, hiV+padV
		} else {
			minY, maxY = loV-1, hiV+1
		}
	}
	spanY := maxY - minY
	if spanY <= 1e-9 {
		spanY = 1
	}

	// Conversores unificados 1:1 con wavePts[i].x (cero deriva entre onda, líneas de mapa y cursor)
	spanBytes := float64(maxInt(1, nSamp-1) * step)
	lastAddr := startAddr + uint64(maxInt(1, nSamp-1)*step)
	addrToLocalX := func(a uint64) float64 {
		if a <= startAddr {
			return 0
		}
		if a >= lastAddr {
			return float64(pw - 1)
		}
		return float64(pw-1) * float64(a-startAddr) / spanBytes
	}
	addrToX := func(a uint64) int32 {
		return padL + int32(math.Round(addrToLocalX(a)))
	}
	zoomY := g.bin2DZoomYPct()
	effSpanY := spanY * 100.0 / float64(zoomY)
	if effSpanY <= 1e-9 {
		effSpanY = spanY
	}
	valToLocalY := func(v float64) float64 {
		norm := (v - minY) / effSpanY
		y := float64(ph-10) - norm*float64(ph-20)
		if y < 2 {
			return 2
		}
		if y > float64(ph-3) {
			return float64(ph - 3)
		}
		return y
	}
	clampY := func(v float64) int32 {
		return padT + int32(math.Round(valToLocalY(v)))
	}

	// Recopilar cajas de mapas conocidos / potenciales visibles
	var selMapStart, selMapEnd uint64
	hasSelMap := false
	type mapBoxInfo struct {
		x1, x2 int32
		lx1    int
		lx2    int
		lbl    string
		esSel  bool
	}
	var mapBoxes []mapBoxInfo
	if g.ecu != nil {
		for idx := range g.ecu.Caracteristicas {
			c := &g.ecu.Caracteristicas[idx]
			if c.Address == nil {
				continue
			}
			off, ok := g.ecu.ResolverDireccion(g.img, *c.Address)
			if !ok {
				continue
			}
			cells := 1
			for _, dm := range c.Dims {
				if dm > 0 {
					cells *= dm
				}
			}
			sz := c.Format.Tamano()
			mapEnd := off + uint64(cells*sz)
			if mapEnd <= startAddr || off >= endAddr {
				continue
			}
			lx1 := int(math.Round(addrToLocalX(off)))
			lx2 := int(math.Round(addrToLocalX(mapEnd)))
			if lx2 < lx1+4 {
				lx2 = lx1 + 4
			}
			x1 := padL + int32(lx1)
			x2 := padL + int32(lx2)
			esSel := idx == g.selCharIdx
			if esSel {
				selMapStart, selMapEnd, hasSelMap = off, mapEnd, true
				mapBoxes = append(mapBoxes, mapBoxInfo{
					x1: x1, x2: x2, lx1: lx1, lx2: lx2,
					lbl:   fmt.Sprintf("%s (%s)", c.Nombre, formatDimsShort(c.Dims)),
					esSel: true,
				})
			} else {
				mapBoxes = append(mapBoxes, mapBoxInfo{
					x1: x1, x2: x2, lx1: lx1, lx2: lx2,
					lbl:   formatDimsShort(c.Dims),
					esSel: false,
				})
			}
		}
	}

	// 1) Motor HD 32-bit BGRA con Antialiasing subpíxel + Fondo Taller HD (unificado con Vista 3D y Gráfica 2D HD)
	buf := &g.chart2DBuf
	buf.ensure(int(pw), int(ph))
	plotBg := darkenRGB(th.Bg, 0.16)
	if !g.hideWorkshopBg3D {
		if bgFB := getWorkshopBg3D(int(pw), int(ph), plotBg); len(bgFB) == len(buf.pixels) {
			copy(buf.pixels, bgFB)
		} else {
			buf.clear(plotBg.r, plotBg.g, plotBg.b)
		}
	} else {
		buf.clear(plotBg.r, plotBg.g, plotBg.b)
	}

	// Rejilla horizontal (8 divisiones con alfa menor/mayor) + vertical (8 divisiones)
	gridC := th.GridLine()
	for i := 1; i < 8; i++ {
		y := int(math.Round(10.0 + float64(ph-20)*float64(i)/8.0))
		a := 0.25
		if i%2 == 0 {
			a = 0.60
		}
		for px := 0; px < int(pw); px++ {
			buf.blendPx(px, y, gridC.r, gridC.g, gridC.b, a)
		}
	}
	vTicks := 8
	for i := 1; i < vTicks; i++ {
		vx := int(math.Round(float64(pw-1) * float64(i) / float64(vTicks)))
		for py := 0; py < int(ph); py++ {
			buf.blendPx(vx, py, gridC.r, gridC.g, gridC.b, 0.42)
		}
	}
	// Línea de cero suave si Signed
	if minY < 0 && maxY > 0 {
		y0 := valToLocalY(0)
		buf.drawLineAA(0, y0, float64(pw-1), y0, 1.0, 0x94, 0xA3, 0xB8, 0.48)
	}

	// Selección amarilla translúcida (arrastre del usuario, alineada exactamente al vértice de inicio y fin)
	if g.bin2DSelValid {
		lo, hi := g.bin2DSelStart, g.bin2DSelEnd
		if hi < lo {
			lo, hi = hi, lo
		}
		if hi >= startAddr && lo <= lastAddr {
			sx1 := int(math.Round(addrToLocalX(lo)))
			sx2 := int(math.Round(addrToLocalX(hi)))
			if sx2 < sx1+2 {
				sx2 = sx1 + 2
			}
			buf.fillRectAlpha(sx1, 0, sx2, int(ph), 0xF5, 0x9E, 0x0B, 0.16)
			buf.drawLineAA(float64(sx1), 0, float64(sx1), float64(ph-1), 1.2, 0xF5, 0x9E, 0x0B, 0.85)
			buf.drawLineAA(float64(sx2), 0, float64(sx2), float64(ph-1), 1.2, 0xF5, 0x9E, 0x0B, 0.85)
		}
	}

	// Bandas translúcidas de mapas conocidos (verde) y mapa activo (rojo) dentro del osciloscopio
	for _, mb := range mapBoxes {
		if mb.esSel {
			continue
		}
		buf.fillRectAlpha(mb.lx1, 0, mb.lx2, int(ph), 0x10, 0xB9, 0x81, 0.08)
		buf.drawLineAA(float64(mb.lx1), 0, float64(mb.lx1), float64(ph-1), 1.0, 0x10, 0xB9, 0x81, 0.65)
		buf.drawLineAA(float64(mb.lx2), 0, float64(mb.lx2), float64(ph-1), 1.0, 0x10, 0xB9, 0x81, 0.65)
	}
	for _, mb := range mapBoxes {
		if !mb.esSel {
			continue
		}
		buf.fillRectAlpha(mb.lx1, 0, mb.lx2, int(ph), 0xEF, 0x44, 0x44, 0.13)
		buf.drawLineAA(float64(mb.lx1), 0, float64(mb.lx1), float64(ph-1), 1.6, 0xEF, 0x44, 0x44, 0.92)
		buf.drawLineAA(float64(mb.lx2), 0, float64(mb.lx2), float64(ph-1), 1.6, 0xEF, 0x44, 0x44, 0.92)
	}

	// Construir puntos de la curva principal en coordenadas del buffer
	wavePts := make([]pt2F, nSamp)
	denom := float64(maxInt(1, nSamp-1))
	for i := 0; i < nSamp; i++ {
		wavePts[i] = pt2F{
			x: float64(pw-1) * float64(i) / denom,
			y: valToLocalY(vals[i]),
		}
	}

	// Relleno degradado translúcido suave bajo la onda (telemetría HD; más intenso en modo "area")
	areaTopAlpha := 0.18
	switch activeUIConfig.WaveStyle2D {
	case "area":
		areaTopAlpha = 0.42
	case "points", "bars":
		areaTopAlpha = 0.05
	}
	buf.fillGradientUnderCurve(wavePts, int(ph)-1, 0x38, 0xBD, 0xF8, areaTopAlpha, 0.01)

	// 2a) Área continua alfa de diferencia ORI vs MOD + curva fantasma ORI suavizada
	var origVals []float64
	if len(g.imgOrig) > 0 && startAddr >= baseImg {
		relStart := int(startAddr - baseImg)
		if origChunk, okS := g.origSliceAt(relStart, nSamp*step); okS {
			origVals = make([]float64, nSamp)
			hasAnyDiff := false
			for i := 0; i < nSamp; i++ {
				origVals[i] = g.bin2DReadSample(origChunk[i*step:(i+1)*step], step)
				if math.Abs(origVals[i]-vals[i]) > 1e-6 {
					hasAnyDiff = true
				}
			}
			if hasAnyDiff {
				oriPts := make([]pt2F, nSamp)
				for i := 0; i < nSamp; i++ {
					oriPts[i] = pt2F{
						x: wavePts[i].x,
						y: valToLocalY(origVals[i]),
					}
				}
				buf.fillDiffArea(wavePts, oriPts)
				for i := 0; i < nSamp-1; i++ {
					if math.Abs(origVals[i]-vals[i]) > 1e-6 || math.Abs(origVals[i+1]-vals[i+1]) > 1e-6 {
						buf.drawLineAA(oriPts[i].x, oriPts[i].y, oriPts[i+1].x, oriPts[i+1].y, 1.35, 0x94, 0xA3, 0xB8, 0.78)
					}
				}
			}
		}
	}

	// 2b) Renderizado de la señal según WaveStyle2D ("line", "area", "points", "bars")
	haloW, coreW := 3.8, 1.9
	if nSamp > 512 {
		haloW, coreW = 2.8, 1.45
	}
	waveMode := activeUIConfig.WaveStyle2D
	if waveMode == "bars" {
		baseLineY := float64(ph - 10)
		if minY < 0 && maxY > 0 {
			baseLineY = valToLocalY(0)
		}
		barW := 1.8
		if nSamp > 256 {
			barW = 1.1
		}
		for i := 0; i < nSamp; i++ {
			a1 := startAddr + uint64(i*step)
			isDiff := len(origVals) == nSamp && math.Abs(origVals[i]-vals[i]) > 1e-6
			inSelMap := hasSelMap && a1 >= selMapStart && a1 < selMapEnd
			cr, cg, cb := uint8(0x38), uint8(0xBD), uint8(0xF8)
			if isDiff {
				cr, cg, cb = 0xF9, 0x73, 0x16
			} else if inSelMap {
				cr, cg, cb = 0xFB, 0xBF, 0x24
			}
			buf.drawLineAA(wavePts[i].x, baseLineY, wavePts[i].x, wavePts[i].y, barW, cr, cg, cb, 0.90)
		}
	} else if waveMode == "points" {
		buf.drawPolylineAA(wavePts, 1.0, 0x38, 0xBD, 0xF8, 0.25)
		ptR := 2.4
		if nSamp > 256 {
			ptR = 1.6
		}
		for i := 0; i < nSamp; i++ {
			a1 := startAddr + uint64(i*step)
			isDiff := len(origVals) == nSamp && math.Abs(origVals[i]-vals[i]) > 1e-6
			inSelMap := hasSelMap && a1 >= selMapStart && a1 < selMapEnd
			cr, cg, cb := uint8(0x38), uint8(0xBD), uint8(0xF8)
			if isDiff {
				cr, cg, cb = 0xF9, 0x73, 0x16
			} else if inSelMap {
				cr, cg, cb = 0xFB, 0xBF, 0x24
			}
			buf.drawCircleAA(wavePts[i].x, wavePts[i].y, ptR, cr, cg, cb, 0.96)
		}
	} else {
		buf.drawPolylineAA(wavePts, haloW, 0x38, 0xBD, 0xF8, 0.16)
		for i := 0; i < nSamp-1; i++ {
			p1, p2 := wavePts[i], wavePts[i+1]
			a1 := startAddr + uint64(i*step)
			isDiff := len(origVals) == nSamp && (math.Abs(origVals[i]-vals[i]) > 1e-6 || math.Abs(origVals[i+1]-vals[i+1]) > 1e-6)
			inSelMap := hasSelMap && a1 >= selMapStart && a1 < selMapEnd
			if isDiff {
				buf.drawLineAA(p1.x, p1.y, p2.x, p2.y, coreW+1.6, 0xF9, 0x73, 0x16, 0.22)
				buf.drawLineAA(p1.x, p1.y, p2.x, p2.y, coreW+0.4, 0xF9, 0x73, 0x16, 0.98)
			} else if inSelMap {
				buf.drawLineAA(p1.x, p1.y, p2.x, p2.y, coreW+0.3, 0xFB, 0xBF, 0x24, 0.98)
			} else {
				buf.drawLineAA(p1.x, p1.y, p2.x, p2.y, coreW, 0x38, 0xBD, 0xF8, 0.98)
			}
		}
		// Nodos circulares AA sutiles cuando el zoom permite distinguir muestras individuales
		if nSamp <= 128 {
			for i := 0; i < nSamp; i++ {
				buf.drawCircleAA(wavePts[i].x, wavePts[i].y, 2.5, 0x38, 0xBD, 0xF8, 0.92)
				buf.drawCircleAA(wavePts[i].x, wavePts[i].y, 1.1, 0xE0, 0xF2, 0xFE, 0.92)
			}
		}
	}

	// 2c) Crosshair AA + nodos circulares con halo (punto fijado por clic y/o hover en vivo)
	showAddr := uint64(0)
	showPt := false
	isPinned := false
	if g.bin2DHoverOn && g.bin2DHoverAddr >= startAddr && g.bin2DHoverAddr < endAddr {
		showAddr = g.bin2DHoverAddr
		showPt = true
	} else if g.bin2DInspectValid && g.bin2DInspectAddr >= startAddr && g.bin2DInspectAddr < endAddr {
		showAddr = g.bin2DInspectAddr
		showPt = true
		isPinned = true
	}
	if g.bin2DInspectValid && g.bin2DInspectAddr >= startAddr && g.bin2DInspectAddr < endAddr {
		idxPin := int((g.bin2DInspectAddr - startAddr) / uint64(step))
		if idxPin >= 0 && idxPin < nSamp {
			pxPin := wavePts[idxPin].x
			pyPin := wavePts[idxPin].y
			buf.drawLineAA(pxPin, 0, pxPin, float64(ph-1), 1.0, 0xF5, 0x9E, 0x0B, 0.55)
			buf.drawCircleAA(pxPin, pyPin, 9.0, 0xF5, 0x9E, 0x0B, 0.25)
			buf.drawCircleAA(pxPin, pyPin, 5.0, 0xF5, 0x9E, 0x0B, 1.0)
			buf.drawRingAA(pxPin, pyPin, 5.3, 1.3, 0xFF, 0xFF, 0xFF, 0.95)
		}
	}
	if showPt && !isPinned {
		idxPt := int((showAddr - startAddr) / uint64(step))
		if idxPt >= 0 && idxPt < nSamp {
			hx := wavePts[idxPt].x
			hy := wavePts[idxPt].y
			buf.drawLineAA(hx, 0, hx, float64(ph-1), 1.0, 0x38, 0xBD, 0xF8, 0.38)
			buf.drawLineAA(0, hy, float64(pw-1), hy, 1.0, 0x38, 0xBD, 0xF8, 0.32)
			buf.drawCircleAA(hx, hy, 6.8, 0x38, 0xBD, 0xF8, 0.24)
			buf.drawCircleAA(hx, hy, 3.6, 0x38, 0xBD, 0xF8, 0.98)
			buf.drawCircleAA(hx, hy, 1.6, 0xE0, 0xF2, 0xFE, 0.98)
		}
	}

	// Transferir buffer 32-bit BGRA AA al HDC
	buf.blit(hdc, padL, padT)
	frameSolidRect(hdc, padL, padT, padL+pw, padT+ph, th.Border.r, th.Border.g, th.Border.b)

	// 3) Escala vertical derecha (ámbar técnico) + ticks numéricos
	for i := 0; i <= 8; i++ {
		y := padT + 10 + int32(float64(ph-20)*float64(i)/8.0)
		drawLine(hdc, padL+pw, y, padL+pw+4, y, 1, 0x47, 0x55, 0x69)
		val := maxY - spanY*float64(i)/8.0
		var lbl string
		if g.viewFloat {
			lbl = fmt.Sprintf("%.2f", val)
		} else {
			lbl = fmt.Sprintf("%.0f", val)
		}
		cR, cG, cB := th.Muted.r, th.Muted.g, th.Muted.b
		if i%2 == 0 {
			cR, cG, cB = 0xFB, 0xBF, 0x24
		}
		drawTextAt(hdc, g.fontMono, lbl, padL+pw+7, y-8, w-4, y+8, cR, cG, cB, gDTLeft|gDTVCenter|gDTSingleLine)
	}

	// 4) Ticks horizontales + direcciones hex en eje inferior (azul técnico, alineado 1:1 con wavePts)
	for i := 0; i <= vTicks; i++ {
		x := padL + int32(math.Round(float64(pw-1)*float64(i)/float64(vTicks)))
		drawLine(hdc, x, padT+ph, x, padT+ph+4, 1, 0x47, 0x55, 0x69)
		aTick := g.dispAddr(startAddr + uint64(math.Round(spanBytes*float64(i)/float64(vTicks))))
		tickLbl := fmt.Sprintf("%06X", aTick)
		if aTick >= 0x01000000 {
			tickLbl = fmt.Sprintf("%08X", aTick)
		}
		tx1, tx2 := x-36, x+36
		align := uint32(gDTCenter | gDTVCenter | gDTSingleLine)
		if i == 0 {
			tx1, tx2 = padL, padL+76
			align = uint32(gDTLeft | gDTVCenter | gDTSingleLine)
		} else if i == vTicks {
			tx1, tx2 = padL+pw-76, padL+pw
			align = uint32(gDTRight | gDTVCenter | gDTSingleLine)
		}
		drawTextAt(hdc, g.fontMono, tickLbl, tx1, padT+ph+5, tx2, padT+ph+21, 0x93, 0xC5, 0xFD, align)
	}

	// 5) Píldoras etiquetadas de mapas sobre el borde superior del osciloscopio
	lastGreenRight := int32(-1)
	for _, mb := range mapBoxes {
		if mb.esSel {
			continue
		}
		bw := medirAnchoTextoPx(hdc, g.fontMono, mb.lbl) + 12
		if bw < 40 {
			bw = 40
		}
		lx := mb.x1
		if lx+bw > padL+pw {
			lx = padL + pw - bw
		}
		if lx < padL {
			lx = padL
		}
		if lx > lastGreenRight+2 {
			fillSolidRect(hdc, lx, padT-18, lx+bw, padT-2, 0x06, 0x5F, 0x46)
			frameSolidRect(hdc, lx, padT-18, lx+bw, padT-2, 0x10, 0xB9, 0x81)
			drawTextAt(hdc, g.fontMono, mb.lbl, lx+4, padT-18, lx+bw-4, padT-2, 0xD1, 0xFA, 0xE5, gDTCenter|gDTVCenter|gDTSingleLine|0x00008000)
			lastGreenRight = lx + bw
		}
	}
	for _, mb := range mapBoxes {
		if !mb.esSel {
			continue
		}
		bw := medirAnchoTextoPx(hdc, g.fontMono, mb.lbl) + 16
		maxBW := pw - 8
		if maxBW < 80 {
			maxBW = 80
		}
		if bw > maxBW {
			bw = maxBW
		}
		lx := mb.x1
		if lx+bw > padL+pw {
			lx = padL + pw - bw
		}
		if lx < padL {
			lx = padL
		}
		fillSolidRect(hdc, lx, padT-20, lx+bw, padT-2, 0x99, 0x1B, 0x1B)
		frameSolidRect(hdc, lx, padT-20, lx+bw, padT-2, 0xEF, 0x44, 0x44)
		drawTextAt(hdc, g.fontMono, mb.lbl, lx+6, padT-20, lx+bw-6, padT-2, 0xFF, 0xFF, 0xFF, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000)
	}

	// 5a) Píldora flotante de firma detectada sobre la selección amarilla (localizada al idioma activo)
	if hasSelRange && selSummary != "" {
		lo, hi := g.bin2DSelStart, g.bin2DSelEnd
		if hi < lo {
			lo, hi = hi, lo
		}
		if hi >= startAddr && lo <= lastAddr {
			sx1 := addrToX(lo)
			bw := medirAnchoTextoPx(hdc, g.fontMono, selSummary) + 16
			if maxBW := pw - 8; maxBW > 100 && bw > maxBW {
				bw = maxBW
			}
			lx := sx1
			if lx+bw > padL+pw {
				lx = padL + pw - bw
			}
			if lx < padL {
				lx = padL
			}
			bgR, bgG, bgB := uint8(0x45), uint8(0x1A), uint8(0x03)
			bdR, bdG, bdB := uint8(0xF5), uint8(0x9E), uint8(0x0B)
			txR, txG, txB := uint8(0xFE), uint8(0xF3), uint8(0xC7)
			if selMatch.Valido {
				bgR, bgG, bgB = 0x06, 0x4E, 0x3B
				bdR, bdG, bdB = 0x10, 0xB9, 0x81
				txR, txG, txB = 0xD1, 0xFA, 0xE5
			}
			fillSolidRect(hdc, lx, padT-20, lx+bw, padT-2, bgR, bgG, bgB)
			frameSolidRect(hdc, lx, padT-20, lx+bw, padT-2, bdR, bdG, bdB)
			drawTextAt(hdc, g.fontMono, selSummary, lx+6, padT-20, lx+bw-6, padT-2, txR, txG, txB, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000)
		}
		// Píldora flotante estadística Min / Max / Media / Longitud de la selección 2D Bin (M6)
		loS, hiS := g.bin2DSelStart, g.bin2DSelEnd
		if hiS < loS {
			loS, hiS = hiS, loS
		}
		if hiS > loS && step > 0 {
			nS := int((hiS-loS)/uint64(step)) + 1
			if nS > 0 && nS <= 8192 {
				if rawS, errS := g.img.Read(loS, nS*step); errS == nil && len(rawS) >= step {
					cntS := len(rawS) / step
					sMin, sMax, sSum := math.Inf(1), math.Inf(-1), 0.0
					for k := 0; k < cntS; k++ {
						v := g.bin2DReadSample(rawS[k*step:(k+1)*step], step)
						if v < sMin {
							sMin = v
						}
						if v > sMax {
							sMax = v
						}
						sSum += v
					}
					sAvg := sSum / float64(cntS)
					pillTxt := fmt.Sprintf("Min %.1f | Max %.1f | Avg %.1f | Len %d (%d B)", sMin, sMax, sAvg, cntS, cntS*step)
					pwPill := medirAnchoTextoPx(hdc, g.fontMono, pillTxt) + 20
					if pwPill > pw-16 {
						pwPill = pw - 16
					}
					px1 := padL + pw - pwPill - 8
					py1 := padT + 8
					fillSolidRect(hdc, px1, py1, px1+pwPill, py1+24, 0x0F, 0x17, 0x2A)
					frameSolidRect(hdc, px1, py1, px1+pwPill, py1+24, th.Accent.r, th.Accent.g, th.Accent.b)
					drawTextAt(hdc, g.fontMono, pillTxt, px1+8, py1, px1+pwPill-8, py1+24,
						th.Accent.r, th.Accent.g, th.Accent.b, gDTCenter|gDTVCenter|gDTSingleLine|0x00008000)
				}
			}
		}
	}

	// 5b) Tooltip flotante del punto activo (hover o fijado por clic)
	if showPt {
		idxPt := int((showAddr - startAddr) / uint64(step))
		if idxPt >= 0 && idxPt < nSamp {
			px := addrToX(showAddr)
			py := clampY(vals[idxPt])
			l1, l2 := g.bin2DFormatearTooltip(showAddr, vals[idxPt], chunk[idxPt*step:(idxPt+1)*step], origVals, idxPt)
			tw := medirAnchoTextoPx(hdc, g.fontMono, l1) + 16
			if l2 != "" {
				if tw2 := medirAnchoTextoPx(hdc, g.fontMono, l2) + 16; tw2 > tw {
					tw = tw2
				}
			}
			if tw < 160 {
				tw = 160
			}
			if maxTW := pw - 12; maxTW > 160 && tw > maxTW {
				tw = maxTW
			}
			tipH := int32(22)
			if l2 != "" {
				tipH = 39
			}
			tx := px + 12
			ty := py - tipH - 10
			if tx+tw > padL+pw-4 {
				tx = px - tw - 12
			}
			if tx < padL+4 {
				tx = padL + 4
			}
			if ty < padT+4 {
				ty = py + 12
			}
			if ty+tipH > padT+ph-4 {
				ty = padT + ph - tipH - 4
			}
			fillSolidRect(hdc, tx, ty, tx+tw, ty+tipH, 0x0F, 0x17, 0x2A)
			bdR, bdG, bdB := uint8(0x38), uint8(0xBD), uint8(0xF8)
			if isPinned {
				bdR, bdG, bdB = 0xF5, 0x9E, 0x0B
			}
			frameSolidRect(hdc, tx, ty, tx+tw, ty+tipH, bdR, bdG, bdB)
			if l2 == "" {
				drawTextAt(hdc, g.fontMono, l1, tx+6, ty, tx+tw-6, ty+tipH, 0xF8, 0xFA, 0xFC, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000)
			} else {
				drawTextAt(hdc, g.fontMono, l1, tx+6, ty+2, tx+tw-6, ty+20, 0xF8, 0xFA, 0xFC, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000)
				drawTextAt(hdc, g.fontMono, l2, tx+6, ty+20, tx+tw-6, ty+37, 0xFB, 0xBF, 0x24, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000)
			}
		}
	}

	// 6) Tira panorámica horizontal enriquecida (minimapa ROM 8 categorías) + Slider interactivo de Zoom
	mmY1, mmY2 := h-26, h-8
	g.bin2DMiniY1, g.bin2DMiniY2 = mmY1, mmY2
	zoomBoxW := int32(176)
	if pw < 360 {
		zoomBoxW = 132
	}
	mmW := pw - zoomBoxW - 10
	if mmW < 100 {
		mmW = pw
		zoomBoxW = 0
	}
	fillSolidRect(hdc, padL, mmY1, padL+mmW, mmY2, th.Panel.r, th.Panel.g, th.Panel.b)
	frameSolidRect(hdc, padL, mmY1, padL+mmW, mmY2, th.Border.r, th.Border.g, th.Border.b)
	if totalBytes > 0 {
		if g.ecu != nil {
			for idx := range g.ecu.Caracteristicas {
				c := &g.ecu.Caracteristicas[idx]
				if c.Address == nil {
					continue
				}
				if off, ok := g.ecu.ResolverDireccion(g.img, *c.Address); ok && off >= baseImg {
					mx := padL + int32(float64(mmW)*float64(off-baseImg)/float64(totalBytes))
					if idx == g.selCharIdx {
						fillSolidRect(hdc, mx-1, mmY1+1, mx+3, mmY2-1, 0xEF, 0x44, 0x44)
					} else if c.EsPotencial {
						fillSolidRect(hdc, mx, mmY1+2, mx+2, mmY2-2, 0x06, 0xB6, 0xD4)
					} else {
						fillSolidRect(hdc, mx, mmY1+1, mx+2, mmY2-1, 0x10, 0xB9, 0x81)
					}
				}
			}
		}
		// Marcadores F5 (violeta) sobre la tira panorámica
		for _, bm := range g.bookmarks {
			if bm.Addr >= baseImg {
				bx := padL + int32(float64(mmW)*float64(bm.Addr-baseImg)/float64(totalBytes))
				if bx >= padL && bx < padL+mmW {
					fillSolidRect(hdc, bx, mmY1+1, bx+2, mmY2-1, 0xA8, 0x55, 0xF7)
				}
			}
		}
		// Marcas visuales de diferencias (ORI vs MOD) sobre la tira panorámica (naranja)
		if len(g.imgOrig) > 0 && mmW > 4 {
			rawCur := g.img.ABin()
			nCmp := len(rawCur)
			if nCmp > 0 {
				bucketCount := int(mmW)
				for b := 0; b < bucketCount; b++ {
					i0 := int(int64(b) * int64(nCmp) / int64(bucketCount))
					i1 := int(int64(b+1) * int64(nCmp) / int64(bucketCount))
					if i1 <= i0 {
						i1 = i0 + 1
					}
					if i1 > nCmp {
						i1 = nCmp
					}
					stride := 1
					if i1-i0 > 64 {
						stride = (i1 - i0) / 64
					}
					diffHere := false
					for k := i0; k < i1; k += stride {
						if ob, okO := g.origByteAt(k); okO && rawCur[k] != ob {
							diffHere = true
							break
						}
					}
					if diffHere {
						dx := padL + int32(b)
						fillSolidRect(hdc, dx, mmY1+1, dx+2, mmY2-1, 0xF9, 0x73, 0x16)
					}
				}
			}
		}
		vpX1 := padL + int32(float64(mmW)*float64(g.bin2DOff)/float64(totalBytes))
		vpX2 := padL + int32(float64(mmW)*float64(g.bin2DOff+winBytes)/float64(totalBytes))
		if vpX2 < vpX1+8 {
			vpX2 = vpX1 + 8
		}
		if vpX2 > padL+mmW {
			vpX2 = padL + mmW
		}
		fillSolidRect(hdc, vpX1, mmY1+1, vpX2, mmY2-1, 0x38, 0xBD, 0xF8)
		frameSolidRect(hdc, vpX1, mmY1, vpX2, mmY2, 0xE0, 0xF2, 0xFE)
		pct := 100.0 * float64(g.bin2DOff) / float64(totalBytes)
		posTxt := fmt.Sprintf("%.1f%%", pct)
		drawTextAt(hdc, g.fontMono, posTxt, padL+mmW-52, mmY1, padL+mmW-4, mmY2, 0xE2, 0xE8, 0xF0, gDTRight|gDTVCenter|gDTSingleLine)
	}

	// Slider horizontal interactivo de Zoom (32..1024 muestras) a la derecha de la tira panorámica
	if zoomBoxW > 0 {
		zx1 := padL + mmW + 10
		zx2 := padL + pw
		lblW := int32(42)
		valW := int32(34)
		tx1 := zx1 + lblW
		tx2 := zx2 - valW
		if tx2-tx1 >= 30 {
			g.bin2DZoomTrackX1, g.bin2DZoomTrackX2 = tx1, tx2
			g.bin2DZoomTrackY1, g.bin2DZoomTrackY2 = mmY1, mmY2
			drawTextAt(hdc, g.fontUI, tr("bin2d_zoom_lbl", "Zoom:"), zx1, mmY1, tx1-2, mmY2, th.Muted.r, th.Muted.g, th.Muted.b, gDTLeft|gDTVCenter|gDTSingleLine)
			cy := (mmY1 + mmY2) / 2
			fillSolidRect(hdc, tx1, cy-2, tx2, cy+2, th.Border.r, th.Border.g, th.Border.b)
			// Posición logarítmica suave: izquierda=1024 (alejado), derecha=32 (acercado)
			curS := float64(g.bin2DWindowSamples())
			t := (math.Log2(1024.0) - math.Log2(curS)) / (math.Log2(1024.0) - math.Log2(32.0))
			if t < 0 {
				t = 0
			}
			if t > 1 {
				t = 1
			}
			kx := tx1 + int32(t*float64(tx2-tx1))
			fillSolidRect(hdc, tx1, cy-2, kx, cy+2, th.Accent.r, th.Accent.g, th.Accent.b)
			fillSolidRect(hdc, kx-4, mmY1+3, kx+4, mmY2-3, th.Accent.r, th.Accent.g, th.Accent.b)
			frameSolidRect(hdc, kx-4, mmY1+3, kx+4, mmY2-3, 0xF8, 0xFA, 0xFC)
			drawTextAt(hdc, g.fontMono, fmt.Sprintf("%d", g.bin2DWindowSamples()), tx2+3, mmY1, zx2, mmY2, th.Text.r, th.Text.g, th.Text.b, gDTRight|gDTVCenter|gDTSingleLine)
		}
	} else {
		g.bin2DZoomTrackX1, g.bin2DZoomTrackX2 = 0, 0
	}

	// 7) Preview 3D flotante estilo WinOLS 5 (esquina superior derecha cuando Prev 3D está activo)
	if g.showPreview3D && g.ecu != nil && g.selCharIdx >= 0 {
		d := g.cargarDatosMapaActual()
		if d.valido && d.filas >= 2 && d.cols >= 2 {
			g.pintarPreview3DInset(hdc, padL+pw-292, padT+8, 284, 214, &d)
		}
	}
}

func formatDimsShort(dims []int) string {
	if len(dims) >= 2 {
		return fmt.Sprintf("%dx%d", dims[0], dims[1])
	}
	if len(dims) == 1 && dims[0] > 0 {
		return fmt.Sprintf("1x%d", dims[0])
	}
	return "1x1"
}

// pintarPreview3DInset draws a compact floating HD 32-bit BGRA shaded 3D surface preview card
// in the top-right corner of the 2D Binary Waveform (WinOLS 5 style).
func (g *guiAppState) pintarPreview3DInset(hdc syscall.Handle, x0, y0, pw, ph int32, d *mapGridData) {
	th := currentTheme()
	// Sombra sutil flotante (sin bordes neón genéricos)
	sh := darkenRGB(th.Bg, 0.65)
	fillSolidRect(hdc, x0+3, y0+ph, x0+pw+3, y0+ph+3, sh.r, sh.g, sh.b)
	fillSolidRect(hdc, x0+pw, y0+3, x0+pw+3, y0+ph+3, sh.r, sh.g, sh.b)

	// Cuerpo y cabecera sobria coherente con el tema oscuro de Binols
	fillSolidRect(hdc, x0, y0, x0+pw, y0+ph, th.Panel.r, th.Panel.g, th.Panel.b)
	fillGradRectV(hdc, x0+1, y0+1, x0+pw-1, y0+24, th.Surface, th.Panel)
	frameSolidRect(hdc, x0, y0, x0+pw, y0+ph, th.Border.r, th.Border.g, th.Border.b)
	sheen := lightenRGB(th.Border, 0.16)
	drawLine(hdc, x0+1, y0+1, x0+pw-1, y0+1, 1, sheen.r, sheen.g, sheen.b)
	drawLine(hdc, x0+1, y0+24, x0+pw-1, y0+24, 1, th.Border.r, th.Border.g, th.Border.b)
	// Acento discreto lateral en la cabecera (estilo tarjetas Binols)
	fillSolidRect(hdc, x0+6, y0+6, x0+9, y0+19, th.Accent.r, th.Accent.g, th.Accent.b)
	drawTextAt(hdc, g.fontMono, fmt.Sprintf("3D HD: %s (%dx%d)", d.nombre, d.filas, d.cols),
		x0+14, y0+1, x0+pw-8, y0+24, th.Text.r, th.Text.g, th.Text.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000)

	bw := int(pw - 2)
	bh := int(ph - 26)
	if bw < 32 || bh < 32 {
		return
	}
	var buf chart2DBuffer
	buf.ensure(bw, bh)
	bg := darkenRGB(th.Bg, 0.20)
	buf.clear(bg.r, bg.g, bg.b)

	span := d.maxV - d.minV
	if span <= 1e-9 {
		span = 1
	}
	cx := float64(bw) * 0.50
	cy := float64(bh) * 0.56
	sc := math.Min(float64(bw-20), float64(bh-16)) * 0.64
	cosY, sinY := math.Cos(0.65), math.Sin(0.65)
	cosP, sinP := math.Cos(0.55), math.Sin(0.55)

	type p3d struct {
		x, y, depth, t float64
	}
	proj := func(u, v, z float64) p3d {
		nx := (u - 0.5) * 1.4
		ny := (v - 0.5) * 1.4
		nz := (z - 0.35) * 0.78
		rx := nx*cosY - ny*sinY
		ry := nx*sinY + ny*cosY
		py := ry*cosP - nz*sinP
		pz := ry*sinP + nz*cosP
		persp := 2.6 / (2.6 + py + 1.1)
		return p3d{
			x:     cx + rx*sc*persp,
			y:     cy - pz*sc*persp,
			depth: py,
			t:     z,
		}
	}

	grid := make([][]p3d, d.filas)
	for r := 0; r < d.filas; r++ {
		grid[r] = make([]p3d, d.cols)
		v := float64(r) / float64(maxInt(1, d.filas-1))
		for c := 0; c < d.cols; c++ {
			u := float64(c) / float64(maxInt(1, d.cols-1))
			z := (d.raw[r][c] - d.minV) / span
			grid[r][c] = proj(u, v, z)
		}
	}

	type quad3D struct {
		p0, p1, p2, p3 p3d
		avgDepth       float64
		avgT           float64
	}
	quads := make([]quad3D, 0, (d.filas-1)*(d.cols-1))
	for r := 0; r < d.filas-1; r++ {
		for c := 0; c < d.cols-1; c++ {
			p0, p1, p2, p3 := grid[r][c], grid[r][c+1], grid[r+1][c+1], grid[r+1][c]
			quads = append(quads, quad3D{
				p0: p0, p1: p1, p2: p2, p3: p3,
				avgDepth: (p0.depth + p1.depth + p2.depth + p3.depth) * 0.25,
				avgT:     (p0.t + p1.t + p2.t + p3.t) * 0.25,
			})
		}
	}
	sort.Slice(quads, func(i, j int) bool {
		return quads[i].avgDepth > quads[j].avgDepth
	})

	fillTri := func(a, b, c p3d, cr, cg, cb uint8) {
		minX := int(math.Max(0, math.Floor(math.Min(a.x, math.Min(b.x, c.x)))))
		maxX := int(math.Min(float64(bw-1), math.Ceil(math.Max(a.x, math.Max(b.x, c.x)))))
		minY := int(math.Max(0, math.Floor(math.Min(a.y, math.Min(b.y, c.y)))))
		maxY := int(math.Min(float64(bh-1), math.Ceil(math.Max(a.y, math.Max(b.y, c.y)))))
		area := (b.x-a.x)*(c.y-a.y) - (b.y-a.y)*(c.x-a.x)
		if math.Abs(area) < 1e-4 {
			return
		}
		invA := 1.0 / area
		for py := minY; py <= maxY; py++ {
			fy := float64(py) + 0.5
			for px := minX; px <= maxX; px++ {
				fx := float64(px) + 0.5
				w0 := ((b.x-fx)*(c.y-fy) - (b.y-fy)*(c.x-fx)) * invA
				w1 := ((c.x-fx)*(a.y-fy) - (c.y-fy)*(a.x-fx)) * invA
				w2 := 1.0 - w0 - w1
				if w0 >= -0.001 && w1 >= -0.001 && w2 >= -0.001 {
					buf.blendPx(px, py, cr, cg, cb, 0.92)
				}
			}
		}
	}

	for _, q := range quads {
		cr, cg, cb := colorMapaCalor(q.avgT)
		fillTri(q.p0, q.p1, q.p2, cr, cg, cb)
		fillTri(q.p0, q.p2, q.p3, cr, cg, cb)
		buf.drawLineAA(q.p0.x, q.p0.y, q.p1.x, q.p1.y, 0.9, 0x0B, 0x11, 0x1C, 0.45)
		buf.drawLineAA(q.p0.x, q.p0.y, q.p3.x, q.p3.y, 0.9, 0x0B, 0x11, 0x1C, 0.45)
	}
	buf.blit(hdc, x0+1, y0+25)
}


// bin2DMapaEnDir busca el mapa A2L/XDF/Potencial que contiene la dirección física addr.
func (g *guiAppState) bin2DMapaEnDir(addr uint64) (string, bool) {
	if g.ecu == nil || g.img == nil {
		return "", false
	}
	for idx := range g.ecu.Caracteristicas {
		c := &g.ecu.Caracteristicas[idx]
		if c.Address == nil {
			continue
		}
		off, ok := g.ecu.ResolverDireccion(g.img, *c.Address)
		if !ok {
			continue
		}
		cells := 1
		for _, dm := range c.Dims {
			if dm > 0 {
				cells *= dm
			}
		}
		sz := c.Format.Tamano()
		if addr >= off && addr < off+uint64(cells*sz) {
			return fmt.Sprintf("%s (%s)", c.Nombre, formatDimsShort(c.Dims)), true
		}
	}
	return "", false
}

// bin2DFormatearTooltip construye las líneas de lectura exacta de un punto en 2D Bin.
func (g *guiAppState) bin2DFormatearTooltip(addr uint64, val float64, raw []byte, origVals []float64, idx int) (string, string) {
	hexStr := ""
	switch len(raw) {
	case 1:
		hexStr = fmt.Sprintf("0x%02X", raw[0])
	case 2:
		if g.viewBigEnd {
			hexStr = fmt.Sprintf("0x%04X", binary.BigEndian.Uint16(raw))
		} else {
			hexStr = fmt.Sprintf("0x%04X", binary.LittleEndian.Uint16(raw))
		}
	case 4:
		if g.viewBigEnd {
			hexStr = fmt.Sprintf("0x%08X", binary.BigEndian.Uint32(raw))
		} else {
			hexStr = fmt.Sprintf("0x%08X", binary.LittleEndian.Uint32(raw))
		}
	}
	var valStr string
	if g.viewFloat {
		valStr = fmt.Sprintf("%.4g", val)
	} else {
		valStr = fmt.Sprintf("%.0f", val)
	}
	l1 := fmt.Sprintf("%s  |  %s  (%s)", g.formatDispAddr(addr), valStr, hexStr)

	var parts2 []string
	if len(origVals) > idx && idx >= 0 && math.Abs(origVals[idx]-val) > 1e-6 {
		delta := val - origVals[idx]
		if g.viewFloat {
			parts2 = append(parts2, fmt.Sprintf("ORI:%.4g  Δ:%+.4g", origVals[idx], delta))
		} else {
			parts2 = append(parts2, fmt.Sprintf("ORI:%.0f  Δ:%+.0f", origVals[idx], delta))
		}
	}
	if mp, ok := g.bin2DMapaEnDir(addr); ok {
		parts2 = append(parts2, mp)
	}
	l2 := ""
	if len(parts2) == 1 {
		l2 = parts2[0]
	} else if len(parts2) == 2 {
		l2 = parts2[0] + "  |  " + parts2[1]
	}
	return l1, l2
}

// bin2DActualizarEstadoPunto muestra la lectura exacta del punto clicado en la barra de estado y edtValor.
func (g *guiAppState) bin2DActualizarEstadoPunto(addr uint64) {
	if g.img == nil {
		return
	}
	step := g.bin2DStep()
	raw, err := g.img.Read(addr, step)
	if err != nil || len(raw) < step {
		return
	}
	val := g.bin2DReadSample(raw, step)
	var origVals []float64
	baseImg := uint64(0)
	if len(g.img.Segmentos) > 0 {
		baseImg = g.img.Segmentos[0].Inicio
	}
	if len(g.imgOrig) > 0 && addr >= baseImg {
		rel := int(addr - baseImg)
		if origSlice, okS := g.origSliceAt(rel, step); okS {
			origVals = []float64{g.bin2DReadSample(origSlice, step)}
		}
	}
	l1, l2 := g.bin2DFormatearTooltip(addr, val, raw, origVals, 0)
	if g.edtValor != 0 {
		if g.viewFloat {
			setCtrlText(g.edtValor, fmt.Sprintf("%.4g", val))
		} else {
			setCtrlText(g.edtValor, fmt.Sprintf("%.0f", val))
		}
	}
	if l2 != "" {
		g.actualizarTituloYEstado("2D Bin " + l1 + "  |  " + l2)
	} else {
		g.actualizarTituloYEstado("2D Bin " + l1)
	}
}

// bin2DZoomDesdeX ajusta g.bin2DSamples (32..1024) en escala logarítmica desde el slider inferior.
func (g *guiAppState) bin2DZoomDesdeX(x int32) {
	if g.bin2DZoomTrackX2 <= g.bin2DZoomTrackX1 {
		return
	}
	t := float64(x-g.bin2DZoomTrackX1) / float64(g.bin2DZoomTrackX2-g.bin2DZoomTrackX1)
	if t < 0 {
		t = 0
	}
	if t > 1 {
		t = 1
	}
	exp := math.Log2(1024.0) - t*(math.Log2(1024.0)-math.Log2(32.0))
	s := int(math.Round(math.Pow(2.0, exp)/16.0)) * 16
	if s < 32 {
		s = 32
	}
	if s > 1024 {
		s = 1024
	}
	g.bin2DSamples = s
}

// bin2DSaltarPorMinimapa posiciona la ventana 2D Bin según la coordenada X clicada en el minimapa.
func (g *guiAppState) bin2DSaltarPorMinimapa(x int32) {
	if g.img == nil || g.bin2DPlotW <= 1 {
		return
	}
	mmW := g.bin2DPlotW
	if g.bin2DZoomTrackX2 > g.bin2DZoomTrackX1 {
		mmW = (g.bin2DZoomTrackX1 - 52) - g.bin2DPlotL
		if mmW < 80 {
			mmW = g.bin2DPlotW
		}
	}
	totalBytes := uint64(g.img.TotalBytes())
	step := uint64(g.bin2DStep())
	winBytes := uint64(g.bin2DWindowSamples()) * step
	if totalBytes <= winBytes {
		g.bin2DOff = 0
		return
	}
	frac := float64(x-g.bin2DPlotL) / float64(mmW)
	if frac < 0 {
		frac = 0
	}
	if frac > 1 {
		frac = 1
	}
	target := uint64(frac * float64(totalBytes))
	if target > winBytes/2 {
		target -= winBytes / 2
	} else {
		target = 0
	}
	if target > totalBytes-winBytes {
		target = totalBytes - winBytes
	}
	g.bin2DOff = (target / step) * step
}

// bin2DMoverVentana desplaza la ventana del osciloscopio deltaSamples muestras con clamping seguro.
func (g *guiAppState) bin2DMoverVentana(deltaSamples int64) {
	if g.img == nil {
		return
	}
	totalBytes := uint64(g.img.TotalBytes())
	step := uint64(g.bin2DStep())
	winBytes := uint64(g.bin2DWindowSamples()) * step
	maxOff := uint64(0)
	if totalBytes > winBytes {
		maxOff = totalBytes - winBytes
	}
	deltaBytes := deltaSamples * int64(step)
	if deltaBytes < 0 {
		dec := uint64(-deltaBytes)
		if dec >= g.bin2DOff {
			g.bin2DOff = 0
		} else {
			g.bin2DOff -= dec
		}
	} else {
		next := g.bin2DOff + uint64(deltaBytes)
		if next > maxOff {
			next = maxOff
		}
		g.bin2DOff = next
	}
}

// bin2DSaltarMapa salta al siguiente (+1) o anterior (-1) mapa conocido por dirección en el binario.
func (g *guiAppState) bin2DSaltarMapa(dir int) bool {
	if g.ecu == nil || g.img == nil || len(g.ecu.Caracteristicas) == 0 {
		return false
	}
	baseImg := uint64(0)
	if len(g.img.Segmentos) > 0 {
		baseImg = g.img.Segmentos[0].Inicio
	}
	type mapPos struct {
		idx int
		off uint64
	}
	var lista []mapPos
	for i := range g.ecu.Caracteristicas {
		c := &g.ecu.Caracteristicas[i]
		if c.Address == nil {
			continue
		}
		if off, ok := g.ecu.ResolverDireccion(g.img, *c.Address); ok && off >= baseImg {
			lista = append(lista, mapPos{idx: i, off: off})
		}
	}
	if len(lista) == 0 {
		return false
	}
	sort.Slice(lista, func(i, j int) bool {
		if lista[i].off != lista[j].off {
			return lista[i].off < lista[j].off
		}
		return lista[i].idx < lista[j].idx
	})
	curAddr := baseImg + g.bin2DOff + 32
	if g.bin2DInspectValid {
		curAddr = g.bin2DInspectAddr
	}
	chosen := lista[0]
	if dir >= 0 {
		found := false
		for _, mp := range lista {
			if mp.off > curAddr {
				chosen = mp
				found = true
				break
			}
		}
		if !found {
			chosen = lista[0]
		}
	} else {
		found := false
		for i := len(lista) - 1; i >= 0; i-- {
			if lista[i].off < curAddr {
				chosen = lista[i]
				found = true
				break
			}
		}
		if !found {
			chosen = lista[len(lista)-1]
		}
	}
	g.selCharIdx = chosen.idx
	g.centrarBin2DEnMapaActivo()
	g.bin2DInspectAddr = chosen.off
	g.bin2DInspectValid = true
	g.bin2DActualizarEstadoPunto(chosen.off)
	return true
}

// bin2DSaltarDiff salta a la siguiente (+1) o anterior (-1) diferencia ORI vs MOD en el binario completo.
func (g *guiAppState) bin2DSaltarDiff(dir int) bool {
	if g.img == nil || len(g.imgOrig) == 0 {
		return false
	}
	baseImg := uint64(0)
	if len(g.img.Segmentos) > 0 {
		baseImg = g.img.Segmentos[0].Inicio
	}
	modBytes := g.img.ABin()
	oriBytes := g.imgOrig
	n := len(modBytes)
	if len(oriBytes) < n {
		n = len(oriBytes)
	}
	if n == 0 {
		return false
	}
	step := g.bin2DStep()
	startPos := int(g.bin2DOff)
	if g.bin2DInspectValid && g.bin2DInspectAddr >= baseImg {
		startPos = int(g.bin2DInspectAddr - baseImg)
	}
	found := -1
	if dir >= 0 {
		// Saltar bloque diff actual para ir al siguiente cambio distinto
		p := startPos + step
		for p < n && modBytes[p] != oriBytes[p] {
			p++
		}
		for i := p; i < n; i++ {
			if modBytes[i] != oriBytes[i] {
				found = (i / step) * step
				break
			}
		}
		if found < 0 {
			for i := 0; i < startPos && i < n; i++ {
				if modBytes[i] != oriBytes[i] {
					found = (i / step) * step
					break
				}
			}
		}
	} else {
		p := startPos - step
		for p >= 0 && p < n && modBytes[p] != oriBytes[p] {
			p--
		}
		for i := p; i >= 0; i-- {
			if i < n && modBytes[i] != oriBytes[i] {
				found = (i / step) * step
				break
			}
		}
		if found < 0 {
			for i := n - 1; i > startPos; i-- {
				if modBytes[i] != oriBytes[i] {
					found = (i / step) * step
					break
				}
			}
		}
	}
	if found < 0 {
		return false
	}
	winBytes := g.bin2DWindowSamples() * step
	if found > winBytes/4 {
		g.bin2DOff = uint64(((found - winBytes/4) / step) * step)
	} else {
		g.bin2DOff = 0
	}
	addr := baseImg + uint64(found)
	g.bin2DInspectAddr = addr
	g.bin2DInspectValid = true
	g.bin2DActualizarEstadoPunto(addr)
	return true
}

// manejarTeclaBin2D procesa los atajos de navegación, zoom, auto-escala e inspección en 2D Bin.
func (g *guiAppState) manejarTeclaBin2D(vk uintptr, shift bool) bool {
	if g.img == nil {
		return false
	}
	step := uint64(g.bin2DStep())
	samples := g.bin2DWindowSamples()
	baseImg := uint64(0)
	if len(g.img.Segmentos) > 0 {
		baseImg = g.img.Segmentos[0].Inicio
	}
	totalBytes := uint64(g.img.TotalBytes())
	winBytes := uint64(samples) * step

	moverPunto := func(delta int64) {
		if !g.bin2DInspectValid {
			g.bin2DInspectAddr = baseImg + g.bin2DOff
			g.bin2DInspectValid = true
		}
		rel := int64(g.bin2DInspectAddr-baseImg) + delta*int64(step)
		if rel < 0 {
			rel = 0
		}
		if uint64(rel)+step > totalBytes && totalBytes >= step {
			rel = int64(totalBytes - step)
		}
		g.bin2DInspectAddr = baseImg + uint64(rel)
		// Mantener el punto siempre visible en la ventana
		if uint64(rel) < g.bin2DOff {
			g.bin2DOff = uint64(rel)
		} else if uint64(rel)+step > g.bin2DOff+winBytes {
			if uint64(rel)+step > winBytes {
				g.bin2DOff = uint64(rel) + step - winBytes
			} else {
				g.bin2DOff = 0
			}
		}
		g.bin2DActualizarEstadoPunto(g.bin2DInspectAddr)
	}

	switch vk {
	case 0x25: // VK_LEFT
		if shift {
			g.bin2DMoverVentana(-int64(samples))
		} else if g.bin2DInspectValid {
			moverPunto(-1)
		} else {
			g.bin2DMoverVentana(-int64(maxInt(8, samples/8)))
		}
	case 0x27: // VK_RIGHT
		if shift {
			g.bin2DMoverVentana(int64(samples))
		} else if g.bin2DInspectValid {
			moverPunto(1)
		} else {
			g.bin2DMoverVentana(int64(maxInt(8, samples/8)))
		}
	case 0x21: // VK_PRIOR (PageUp)
		g.bin2DMoverVentana(-int64(samples))
	case 0x22: // VK_NEXT (PageDown)
		g.bin2DMoverVentana(int64(samples))
	case 0x24: // VK_HOME
		g.bin2DOff = 0
	case 0x23: // VK_END
		if totalBytes > winBytes {
			g.bin2DOff = ((totalBytes - winBytes) / step) * step
		} else {
			g.bin2DOff = 0
		}
	case 0xBB, 0x6B: // + / Numpad + (zoom in: menos muestras en pantalla)
		n := samples / 2
		if n < 32 {
			n = 32
		}
		g.bin2DSamples = n
	case 0xBD, 0x6D: // - / Numpad - (zoom out: más muestras en pantalla)
		n := samples * 2
		if n > 1024 {
			n = 1024
		}
		g.bin2DSamples = n
	case 'A':
		g.bin2DAutoScale = !g.bin2DAutoScale
	case 'E':
		g.bin2DSnapAMapa()
	case 'N':
		if shift {
			g.bin2DSaltarDiff(1)
		} else {
			g.bin2DSaltarMapa(1)
		}
	case 'P':
		if shift {
			g.bin2DSaltarDiff(-1)
		} else {
			g.bin2DSaltarMapa(-1)
		}
	case 0x1B: // VK_ESCAPE
		if g.bin2DSelValid || g.bin2DInspectValid {
			g.bin2DSelValid = false
			g.bin2DInspectValid = false
		} else {
			return false
		}
	default:
		return false
	}
	fnInvalidateRect.Call(uintptr(g.canvas), 0, 0)
	return true
}

// bin2DSnapAMapa ejecuta la Etapa 4 (Change-Point / Snap-to-Map) sobre el punto activo o hover en 2D Bin HD.
func (g *guiAppState) bin2DSnapAMapa() bool {
	if g.img == nil {
		return false
	}
	baseImg := uint64(0)
	if len(g.img.Segmentos) > 0 {
		baseImg = g.img.Segmentos[0].Inicio
	}
	seed := baseImg + g.bin2DOff + uint64(g.bin2DWindowSamples()*g.bin2DStep()/2)
	if g.bin2DInspectValid {
		seed = g.bin2DInspectAddr
	} else if g.bin2DHoverOn {
		seed = g.bin2DHoverAddr
	} else if g.bin2DSelValid {
		seed = (g.bin2DSelStart + g.bin2DSelEnd) / 2
	}
	sAddr, eAddr, m, ok := binols.ExpandirOndaAMapaConPunteros(g.img, seed, g.bin2DStep(), g.viewBigEnd, g.viewSigned, g.viewFloat, g.perfilECU, g.pointerTable)
	if !ok {
		g.actualizarTituloYEstado(tr("st_snap_hint", "Snap-to-Map (E): click on a map waveform (non-flat zone) and press E."))
		return false
	}
	g.bin2DSelStart = sAddr
	g.bin2DSelEnd = eAddr
	g.bin2DSelValid = true
	g.bin2DInspectAddr = sAddr
	g.bin2DInspectValid = true
	sum := formatearResumenOndaI18n(m, int((eAddr-sAddr)/uint64(g.bin2DStep()))+1)
	if sum != "" {
		g.actualizarTituloYEstado(fmt.Sprintf("Snap-to-Map %s..%s | %s", g.formatDispAddr(sAddr), g.formatDispAddr(eAddr), sum))
	} else {
		g.actualizarTituloYEstado(fmt.Sprintf("Snap-to-Map: %s..%s (%d B)", g.formatDispAddr(sAddr), g.formatDispAddr(eAddr), eAddr-sAddr+uint64(g.bin2DStep())))
	}
	return true
}

// formatearResumenOndaI18n traduce la firma de WaveformMapMatch al idioma activo (36 idiomas).
func formatearResumenOndaI18n(m binols.WaveformMapMatch, nSamples int) string {
	addHint := func(s string) string {
		if m.FormatoSugerido != "" {
			return fmt.Sprintf("%s [%s: %s]", s, tr("wf_sug", "Sug"), m.FormatoSugerido)
		}
		return s
	}
	if m.EsRuido {
		if m.TipoMapa == "Constante / Vacío" {
			return addHint(fmt.Sprintf("%s (%d, H=%.1f)", tr("wf_flat", "Zona plana"), nSamples, m.Entropia))
		}
		return addHint(fmt.Sprintf("%s (%d, H=%.1f)", tr("wf_none", "Sin firma clara"), nSamples, m.Entropia))
	}
	if !m.Valido {
		return ""
	}
	if m.EsEje1D {
		return addHint(fmt.Sprintf("%s 1x%d (%d%%)", tr("wf_axis1d", "Eje 1D"), m.Cols, m.Confianza))
	}
	if m.EsCurva1D {
		return addHint(fmt.Sprintf("%s: 1x%d (%d%%) — %s", tr("wf_sig", "Firma"), m.Cols, m.Confianza, tr("wf_curve1d", "Curva / Limitador 1D")))
	}
	tipoLbl := tr("wf_map2d", "Mapa 2D/3D")
	if m.TipoMapa == "Mapa 2D/3D (Superficie Monotónica)" {
		tipoLbl = tr("wf_map_mono", "Mapa 2D/3D (Monotónico)")
	} else if m.TipoMapa != "" && m.TipoMapa != "Mapa 2D/3D" {
		tipoLbl = m.TipoMapa
	}
	if m.Unidad != "" && m.Unidad != "raw" {
		return addHint(fmt.Sprintf("%s: %dx%d (%d%%) — %s [%s]", tr("wf_sig", "Firma"), m.Filas, m.Cols, m.Confianza, tipoLbl, m.Unidad))
	}
	return addHint(fmt.Sprintf("%s: %dx%d (%d%%) — %s", tr("wf_sig", "Firma"), m.Filas, m.Cols, m.Confianza, tipoLbl))
}
