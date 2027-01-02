//go:build windows

// High-Definition 32-bit BGRA Anti-Aliased 2D Telemetry Chart Engine for Binols 7.2.2:
//   - Subpixel SDF anti-aliased polylines & Catmull-Rom splines (zero jagged edges).
//   - True alpha-blended gradient fill under the active curve and continuous ORI vs MOD diff shading.
//   - Smooth circular nodes with glow halos, modified/anomaly rings, and optional value labels (V).
//   - Interactive calibration features: Focus single curve (F), Spline toggle (C), Values toggle (V),
//     vertical zoom (Ctrl+Wheel, double-click reset), horizontal range selection (Shift+drag / RMB),
//     soft-bell neighborhood drag (Alt+drag), and live floating drag HUD.
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package main

import (
	"fmt"
	"math"
	"syscall"
	"unsafe"
)

type pt2F struct {
	x, y float64
}

type chart2DBuffer struct {
	w, h      int
	pixels    []uint32 // 0xFFRRGGBB (backed by Win32 DIBSection when dibOK for rock-solid Win10/11 blits)
	dibDC     uintptr
	dibBmp    uintptr
	dibOldBmp uintptr
	dibBits   unsafe.Pointer
	dibW      int
	dibH      int
	dibOK     bool
}

func (cb *chart2DBuffer) freeDIB() {
	if cb == nil {
		return
	}
	if cb.dibDC != 0 {
		if cb.dibOldBmp != 0 {
			fnSelectObject.Call(cb.dibDC, cb.dibOldBmp)
			cb.dibOldBmp = 0
		}
		if cb.dibBmp != 0 {
			fnDeleteObject.Call(cb.dibBmp)
			cb.dibBmp = 0
		}
		fnDeleteDC.Call(cb.dibDC)
		cb.dibDC = 0
	} else if cb.dibBmp != 0 {
		fnDeleteObject.Call(cb.dibBmp)
		cb.dibBmp = 0
	}
	cb.dibBits = nil
	cb.dibW = 0
	cb.dibH = 0
	if cb.dibOK {
		cb.pixels = nil
		cb.dibOK = false
	}
}

func (cb *chart2DBuffer) ensure(w, h int) {
	if w < 1 || h < 1 {
		return
	}
	n := w * h
	if cb.w == w && cb.h == h && len(cb.pixels) >= n {
		return
	}
	cb.freeDIB()
	cb.w = w
	cb.h = h
	// Respaldar pixels en un CreateDIBSection persistente de GDI (idéntico a engine3D)
	// para garantizar 100% compatibilidad en Windows 10/11 x64 con cualquier driver WDDM/RDP.
	mdc, _, _ := fnCreateCompatibleDC.Call(0)
	if mdc != 0 {
		bmi := gBitmapInfo3D{
			bmiHeader: gBitmapInfoHeader3D{
				biSize:      uint32(unsafe.Sizeof(gBitmapInfoHeader3D{})),
				biWidth:     int32(w),
				biHeight:    -int32(h), // top-down
				biPlanes:    1,
				biBitCount:  32,
				biSizeImage: uint32(n * 4),
			},
		}
		var bits unsafe.Pointer
		hbmp, _, _ := fnCreateDIB.Call(mdc, uintptr(unsafe.Pointer(&bmi)), dibRGBColors, uintptr(unsafe.Pointer(&bits)), 0, 0)
		if hbmp != 0 && bits != nil {
			oldBmp, _, _ := fnSelectObject.Call(mdc, hbmp)
			cb.dibDC = mdc
			cb.dibBmp = hbmp
			cb.dibOldBmp = oldBmp
			cb.dibBits = bits
			cb.dibW = w
			cb.dibH = h
			cb.dibOK = true
			cb.pixels = unsafe.Slice((*uint32)(bits), n)
			return
		}
		if hbmp != 0 {
			fnDeleteObject.Call(hbmp)
		}
		fnDeleteDC.Call(mdc)
	}
	cb.pixels = make([]uint32, n)
}

func (cb *chart2DBuffer) clear(r, g, b uint8) {
	c := uint32(b) | (uint32(g) << 8) | (uint32(r) << 16) | 0xFF000000
	for i := range cb.pixels {
		cb.pixels[i] = c
	}
}

func (cb *chart2DBuffer) blendPx(x, y int, r, g, b uint8, a float64) {
	if x < 0 || y < 0 || x >= cb.w || y >= cb.h || a <= 0.002 {
		return
	}
	if a >= 0.998 {
		cb.pixels[y*cb.w+x] = (uint32(r) << 16) | (uint32(g) << 8) | uint32(b)
		return
	}
	idx := y*cb.w + x
	dst := cb.pixels[idx]
	dr := float64((dst >> 16) & 0xFF)
	dg := float64((dst >> 8) & 0xFF)
	db := float64(dst & 0xFF)
	inv := 1.0 - a
	nr := uint32(dr*inv + float64(r)*a + 0.5)
	ng := uint32(dg*inv + float64(g)*a + 0.5)
	nb := uint32(db*inv + float64(b)*a + 0.5)
	cb.pixels[idx] = (nr << 16) | (ng << 8) | nb
}

func (cb *chart2DBuffer) fillRectAlpha(x0, y0, x1, y1 int, r, g, b uint8, a float64) {
	if x0 < 0 {
		x0 = 0
	}
	if y0 < 0 {
		y0 = 0
	}
	if x1 > cb.w {
		x1 = cb.w
	}
	if y1 > cb.h {
		y1 = cb.h
	}
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			cb.blendPx(x, y, r, g, b, a)
		}
	}
}

// drawLineAA draws a smooth subpixel anti-aliased line segment with real thickness via SDF coverage.
func (cb *chart2DBuffer) drawLineAA(x0, y0, x1, y1, thickness float64, r, g, b uint8, alpha float64) {
	if alpha <= 0.002 || thickness <= 0 {
		return
	}
	half := thickness * 0.5
	pad := int(math.Ceil(half + 1.5))
	minX := int(math.Floor(math.Min(x0, x1))) - pad
	maxX := int(math.Ceil(math.Max(x0, x1))) + pad
	minY := int(math.Floor(math.Min(y0, y1))) - pad
	maxY := int(math.Ceil(math.Max(y0, y1))) + pad
	if minX < 0 {
		minX = 0
	}
	if minY < 0 {
		minY = 0
	}
	if maxX >= cb.w {
		maxX = cb.w - 1
	}
	if maxY >= cb.h {
		maxY = cb.h - 1
	}
	dx := x1 - x0
	dy := y1 - y0
	lenSq := dx*dx + dy*dy
	for py := minY; py <= maxY; py++ {
		fy := float64(py) + 0.5
		for px := minX; px <= maxX; px++ {
			fx := float64(px) + 0.5
			var dist float64
			if lenSq < 1e-9 {
				dist = math.Hypot(fx-x0, fy-y0)
			} else {
				t := ((fx-x0)*dx + (fy-y0)*dy) / lenSq
				if t < 0 {
					t = 0
				} else if t > 1 {
					t = 1
				}
				dist = math.Hypot(fx-(x0+t*dx), fy-(y0+t*dy))
			}
			cov := half + 0.65 - dist
			if cov > 0 {
				if cov > 1 {
					cov = 1
				}
				cb.blendPx(px, py, r, g, b, cov*alpha)
			}
		}
	}
}

func (cb *chart2DBuffer) drawPolylineAA(pts []pt2F, thickness float64, r, g, b uint8, alpha float64) {
	for i := 0; i+1 < len(pts); i++ {
		cb.drawLineAA(pts[i].x, pts[i].y, pts[i+1].x, pts[i+1].y, thickness, r, g, b, alpha)
	}
}

func (cb *chart2DBuffer) drawCircleAA(cx, cy, radius float64, r, g, b uint8, alpha float64) {
	pad := int(math.Ceil(radius + 1.5))
	minX := int(math.Floor(cx)) - pad
	maxX := int(math.Ceil(cx)) + pad
	minY := int(math.Floor(cy)) - pad
	maxY := int(math.Ceil(cy)) + pad
	if minX < 0 {
		minX = 0
	}
	if minY < 0 {
		minY = 0
	}
	if maxX >= cb.w {
		maxX = cb.w - 1
	}
	if maxY >= cb.h {
		maxY = cb.h - 1
	}
	for py := minY; py <= maxY; py++ {
		dy := float64(py) + 0.5 - cy
		for px := minX; px <= maxX; px++ {
			dx := float64(px) + 0.5 - cx
			d := math.Hypot(dx, dy)
			cov := radius + 0.6 - d
			if cov > 0 {
				if cov > 1 {
					cov = 1
				}
				cb.blendPx(px, py, r, g, b, cov*alpha)
			}
		}
	}
}

func (cb *chart2DBuffer) drawRingAA(cx, cy, radius, thickness float64, r, g, b uint8, alpha float64) {
	half := thickness * 0.5
	pad := int(math.Ceil(radius + half + 1.5))
	minX := int(math.Floor(cx)) - pad
	maxX := int(math.Ceil(cx)) + pad
	minY := int(math.Floor(cy)) - pad
	maxY := int(math.Ceil(cy)) + pad
	if minX < 0 {
		minX = 0
	}
	if minY < 0 {
		minY = 0
	}
	if maxX >= cb.w {
		maxX = cb.w - 1
	}
	if maxY >= cb.h {
		maxY = cb.h - 1
	}
	for py := minY; py <= maxY; py++ {
		dy := float64(py) + 0.5 - cy
		for px := minX; px <= maxX; px++ {
			dx := float64(px) + 0.5 - cx
			d := math.Abs(math.Hypot(dx, dy) - radius)
			cov := half + 0.6 - d
			if cov > 0 {
				if cov > 1 {
					cov = 1
				}
				cb.blendPx(px, py, r, g, b, cov*alpha)
			}
		}
	}
}

// sampleYAtX evaluates a monotonically increasing polyline at pixel column x.
func sampleYAtX(pts []pt2F, x float64) (float64, bool) {
	n := len(pts)
	if n == 0 {
		return 0, false
	}
	if n == 1 || x <= pts[0].x {
		return pts[0].y, true
	}
	if x >= pts[n-1].x {
		return pts[n-1].y, true
	}
	lo, hi := 0, n-1
	for lo+1 < hi {
		mid := (lo + hi) / 2
		if pts[mid].x <= x {
			lo = mid
		} else {
			hi = mid
		}
	}
	dx := pts[hi].x - pts[lo].x
	if dx <= 1e-9 {
		return pts[lo].y, true
	}
	t := (x - pts[lo].x) / dx
	return pts[lo].y + (pts[hi].y-pts[lo].y)*t, true
}

// fillGradientUnderCurve fills the vertical area from the curve down to baseY with smooth alpha decay.
func (cb *chart2DBuffer) fillGradientUnderCurve(pts []pt2F, baseY int, r, g, b uint8, topAlpha, botAlpha float64) {
	if len(pts) < 2 || baseY <= 0 {
		return
	}
	xStart := int(math.Max(0, math.Floor(pts[0].x)))
	xEnd := int(math.Min(float64(cb.w-1), math.Ceil(pts[len(pts)-1].x)))
	for x := xStart; x <= xEnd; x++ {
		cy, ok := sampleYAtX(pts, float64(x)+0.5)
		if !ok {
			continue
		}
		y0 := int(math.Ceil(cy))
		if y0 < 0 {
			y0 = 0
		}
		y1 := baseY
		if y1 >= cb.h {
			y1 = cb.h - 1
		}
		span := float64(y1 - y0)
		if span < 1 {
			continue
		}
		for y := y0; y <= y1; y++ {
			t := float64(y-y0) / span
			a := topAlpha*(1.0-t) + botAlpha*t
			cb.blendPx(x, y, r, g, b, a)
		}
	}
}

// fillDiffArea fills the continuous alpha-blended band between MOD and ORI curves
// (green where MOD > ORI, red where MOD < ORI; note lower Y = higher value).
func (cb *chart2DBuffer) fillDiffArea(modPts, oriPts []pt2F) {
	if len(modPts) < 2 || len(oriPts) < 2 {
		return
	}
	xStart := int(math.Max(0, math.Floor(modPts[0].x)))
	xEnd := int(math.Min(float64(cb.w-1), math.Ceil(modPts[len(modPts)-1].x)))
	for x := xStart; x <= xEnd; x++ {
		fx := float64(x) + 0.5
		ym, ok1 := sampleYAtX(modPts, fx)
		yo, ok2 := sampleYAtX(oriPts, fx)
		if !ok1 || !ok2 || math.Abs(ym-yo) < 0.6 {
			continue
		}
		posC := effectiveDiffPosColor()
		negC := effectiveDiffNegColor()
		if ym < yo {
			// MOD > ORI (incremento)
			y0 := int(math.Max(0, math.Floor(ym)))
			y1 := int(math.Min(float64(cb.h-1), math.Ceil(yo)))
			for y := y0; y <= y1; y++ {
				cb.blendPx(x, y, posC.r, posC.g, posC.b, 0.28)
			}
		} else {
			// MOD < ORI (reducción)
			y0 := int(math.Max(0, math.Floor(yo)))
			y1 := int(math.Min(float64(cb.h-1), math.Ceil(ym)))
			for y := y0; y <= y1; y++ {
				cb.blendPx(x, y, negC.r, negC.g, negC.b, 0.28)
			}
		}
	}
}

// catmullRomSample produces a smooth visual spline passing through all control points
// with monotone X preservation (clamped to avoid overshoot loops).
func catmullRomSample(pts []pt2F, subdiv int) []pt2F {
	n := len(pts)
	if n < 3 || subdiv < 2 {
		return pts
	}
	out := make([]pt2F, 0, (n-1)*subdiv+1)
	for i := 0; i < n-1; i++ {
		p0 := pts[i]
		if i > 0 {
			p0 = pts[i-1]
		}
		p1 := pts[i]
		p2 := pts[i+1]
		p3 := pts[i+1]
		if i+2 < n {
			p3 = pts[i+2]
		}
		for s := 0; s < subdiv; s++ {
			t := float64(s) / float64(subdiv)
			t2 := t * t
			t3 := t2 * t
			// X interpolated linearly to guarantee monotonicity for area fills
			x := p1.x + (p2.x-p1.x)*t
			y := 0.5 * ((2 * p1.y) +
				(-p0.y+p2.y)*t +
				(2*p0.y-5*p1.y+4*p2.y-p3.y)*t2 +
				(-p0.y+3*p1.y-3*p2.y+p3.y)*t3)
			out = append(out, pt2F{x: x, y: y})
		}
	}
	out = append(out, pts[n-1])
	return out
}

func (cb *chart2DBuffer) blit(hdc syscall.Handle, dstX, dstY int32) {
	if cb.w <= 0 || cb.h <= 0 || len(cb.pixels) < cb.w*cb.h {
		return
	}
	if cb.dibOK && cb.dibDC != 0 && cb.dibW == cb.w && cb.dibH == cb.h {
		if ret, _, _ := fnBitBlt.Call(uintptr(hdc), uintptr(dstX), uintptr(dstY), uintptr(cb.w), uintptr(cb.h), cb.dibDC, 0, 0, gSRCCOPY); ret != 0 {
			return
		}
	}
	bmi := gBitmapInfo3D{
		bmiHeader: gBitmapInfoHeader3D{
			biSize:      uint32(unsafe.Sizeof(gBitmapInfoHeader3D{})),
			biWidth:     int32(cb.w),
			biHeight:    -int32(cb.h), // top-down DIB
			biPlanes:    1,
			biBitCount:  32,
			biSizeImage: uint32(cb.w * cb.h * 4),
		},
	}
	if ret, _, _ := fnSetDIBitsToDev.Call(
		uintptr(hdc),
		uintptr(dstX), uintptr(dstY), uintptr(cb.w), uintptr(cb.h),
		0, 0, 0, uintptr(cb.h),
		uintptr(unsafe.Pointer(&cb.pixels[0])),
		uintptr(unsafe.Pointer(&bmi)),
		dibRGBColors,
	); ret != 0 {
		return
	}
	fnStretchDIBits.Call(
		uintptr(hdc),
		uintptr(dstX), uintptr(dstY), uintptr(cb.w), uintptr(cb.h),
		0, 0, uintptr(cb.w), uintptr(cb.h),
		uintptr(unsafe.Pointer(&cb.pixels[0])),
		uintptr(unsafe.Pointer(&bmi)),
		dibRGBColors, gSRCCOPY,
	)
}

// chart2DColFromX invierte con precisión 1:1 la proyección colToX(c) = 8 + (pw-16)*c/(cols-1)
// usando el número real de columnas del mapa (chart2DCols), nunca el recorte visible de la tabla.
func (g *guiAppState) chart2DColFromX(x int32) int {
	cols := g.chart2DCols
	if cols <= 0 {
		cols = g.gridTotalC
	}
	if cols <= 1 {
		return 0
	}
	padL := g.chart2DPlotL
	pw := g.chart2DPlotW
	if pw <= 20 {
		return 0
	}
	c := int(math.Round(float64(x-padL-8) / float64(maxInt(1, int(pw)-16)) * float64(cols-1)))
	if c < 0 {
		c = 0
	} else if c >= cols {
		c = cols - 1
	}
	return c
}

// chart2DPickRowAt selecciona la fila cuya curva pasa más cerca de (col, y) en Gráfica 2D
// (solo si el clic cae cerca de otra curva no enfocada, evitando saltos involuntarios).
func (g *guiAppState) chart2DPickRowAt(col int, y int32) int {
	if g == nil || g.chart2DFocus || g.chart2DPlotH < 20 {
		return g.selRow
	}
	d := g.cargarDatosMapaActual()
	if !d.valido || d.filas <= 1 || col < 0 || col >= d.cols {
		return g.selRow
	}
	rawMin, rawMax := g.chart2DVisibleRange(&d)
	rawSpan := rawMax - rawMin
	if math.Abs(rawSpan) < 1e-9 {
		rawSpan = 1
	}
	ph := g.chart2DPlotH
	localY := float64(y - g.chart2DPlotT)
	valToY := func(v float64) float64 {
		norm := (v - rawMin) / rawSpan
		return float64(ph-10) - norm*float64(ph-20)
	}
	bestRow := g.selRow
	curDist := math.Inf(1)
	if bestRow >= 0 && bestRow < d.filas {
		curDist = math.Abs(valToY(d.raw[bestRow][col]) - localY)
	}
	// Si el clic está ya a <=10 px de la curva activa, conservar la curva activa
	if curDist <= 10.0 {
		return bestRow
	}
	bestDist := 14.0
	for row := 0; row < d.filas; row++ {
		dist := math.Abs(valToY(d.raw[row][col]) - localY)
		if dist < bestDist {
			bestDist = dist
			bestRow = row
		}
	}
	return bestRow
}

// chart2DVisibleRange computes the effective Y min/max range accounting for vertical zoom.
func (g *guiAppState) chart2DVisibleRange(d *mapGridData) (minRaw, maxRaw float64) {
	minRaw, maxRaw = d.minV, d.maxV
	span := maxRaw - minRaw
	if span <= 1e-9 {
		span = 1
		maxRaw = minRaw + 1
	}
	z := g.chart2DZoomY
	if z <= 1.01 {
		return minRaw, maxRaw
	}
	// Centrar el zoom vertical alrededor del valor de la celda seleccionada
	center := (minRaw + maxRaw) * 0.5
	if g.selRow >= 0 && g.selRow < len(d.raw) && g.selCol >= 0 && g.selCol < len(d.raw[g.selRow]) {
		center = d.raw[g.selRow][g.selCol]
	}
	half := (span * 0.5) / z
	return center - half, center + half
}

// pintarGrafica2DHD renders the 2D profile chart with 32-bit BGRA subpixel antialiasing,
// translucent diff/gradient fills, circular halo nodes, and pro calibration HUD.
func (g *guiAppState) pintarGrafica2DHD(hdc syscall.Handle, w, h int32, d *mapGridData) {
	th := currentTheme()
	// Subcabecera dedicada FUERA del área de curvas (y=31..56)
	fillSolidRect(hdc, 1, 31, w-1, 56, th.Panel.r, th.Panel.g, th.Panel.b)
	drawLine(hdc, 1, 56, w-1, 56, 1, th.Border.r, th.Border.g, th.Border.b)

	usarPhys := d.tieneCM && (g.viewPhys || (d.unidad != "" && d.unidad != "raw"))
	fmtVal2D := func(v float64) string {
		if usarPhys && d.decimales > 0 {
			return fmt.Sprintf("%.*f", d.decimales, v)
		}
		av := math.Abs(v)
		if av >= 100 || (av >= 5 && math.Abs(v-math.Round(v)) < 0.05) {
			return fmt.Sprintf("%.0f", v)
		}
		if av >= 10 {
			return fmt.Sprintf("%.1f", v)
		}
		return fmt.Sprintf("%.2f", v)
	}

	r := g.selRow
	selV := d.raw[r][g.selCol]
	selDisp := selV
	rawMin, rawMax := g.chart2DVisibleRange(d)
	rawSpan := rawMax - rawMin
	if math.Abs(rawSpan) < 1e-9 {
		rawSpan = 1
	}
	// Mapear rawMin/rawMax a unidades físicas si aplica
	rawToDisp := func(rv float64) float64 {
		if !usarPhys || d.maxV-d.minV <= 1e-9 || d.maxPhys <= d.minPhys {
			return rv
		}
		return d.minPhys + (rv-d.minV)/(d.maxV-d.minV)*(d.maxPhys-d.minPhys)
	}
	if usarPhys && len(d.phys) > r && len(d.phys[r]) > g.selCol {
		selDisp = d.phys[r][g.selCol]
	}
	zMinDisp := rawToDisp(rawMin)
	zMaxDisp := rawToDisp(rawMax)
	zSpanDisp := zMaxDisp - zMinDisp
	if math.Abs(zSpanDisp) < 1e-9 {
		zSpanDisp = 1
	}
	unitSuf := ""
	if d.unidad != "" && d.unidad != "raw" {
		unitSuf = " " + d.unidad
	}

	// Badges GAS/DSL + info de fila/selección + indicadores de modos HD en subcabecera
	bx := int32(10)
	if d.combustible != "" {
		if d.combustible == "DSL" {
			drawEdgeGlowPill(hdc, bx, 35, bx+36, 51, 4, rgbColor{0xF5, 0x9E, 0x0B})
			drawTextAt(hdc, g.fontMono, "DSL", bx, 35, bx+36, 51, 0xFE, 0xF3, 0xC7, gDTCenter|gDTVCenter|gDTSingleLine)
		} else {
			drawEdgeGlowPill(hdc, bx, 35, bx+36, 51, 4, rgbColor{0x38, 0xBD, 0xF8})
			drawTextAt(hdc, g.fontMono, "GAS", bx, 35, bx+36, 51, 0xBA, 0xE6, 0xFD, gDTCenter|gDTVCenter|gDTSingleLine)
		}
		bx += 44
	}
	rowTxt := fmt.Sprintf("%s: R%02d", tr("row_lbl", "Fila"), r)
	if d.tieneAxisY && r < len(d.axisY) {
		yName := d.axisYLabel
		if yName == "" {
			yName = "Y"
		}
		rowTxt = fmt.Sprintf("%s: %s", yName, formatAxisVal(d.axisY[r]))
	}
	xTxt := fmt.Sprintf("C%d", g.selCol)
	if d.tieneAxisX && g.selCol < len(d.axisX) {
		xTxt = formatAxisVal(d.axisX[g.selCol])
	}
	modeTags := ""
	if g.chart2DFocus {
		modeTags += " [F:Focus]"
	}
	if g.chart2DSpline {
		modeTags += " [C:Spline]"
	}
	if g.chart2DShowVals {
		modeTags += " [V:Vals]"
	}
	if g.chart2DZoomY > 1.01 {
		modeTags += fmt.Sprintf(" [Y:%.1fx]", g.chart2DZoomY)
	}
	subTxt := fmt.Sprintf("%s  |  Sel(%s)=%s%s  |  Z:%s..%s%s (%dx%d)%s",
		rowTxt, xTxt, fmtVal2D(selDisp), unitSuf, fmtVal2D(zMinDisp), fmtVal2D(zMaxDisp), unitSuf, d.filas, d.cols, modeTags)
	drawTextAt(hdc, g.fontMono, subTxt, bx, 31, w-12, 56, th.Text.r, th.Text.g, th.Text.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000)

	// Layout del área del gráfico HD (dejar 18px a la derecha para indicador de corte de fila)
	padL, padR, padT, padB := int32(94), int32(34), int32(66), int32(52)
	pw := w - padL - padR
	ph := h - padT - padB
	if pw < 80 || ph < 60 {
		return
	}
	g.chart2DPlotL = padL
	g.chart2DPlotT = padT
	g.chart2DPlotW = pw
	g.chart2DPlotH = ph
	g.chart2DCols = d.cols
	g.chart2DRows = d.filas
	g.chart2DMinV = rawMin
	g.chart2DMaxV = rawMax

	// 1) Renderizar área interior del gráfico en buffer 32-bit BGRA con Antialiasing subpíxel
	buf := &g.chart2DBuf
	buf.ensure(int(pw), int(ph))
	plotBg := darkenRGB(th.Bg, 0.16)
	if bg2D3DEnabled(g) {
		if bgFB := getWorkshopBg3D(int(pw), int(ph), plotBg); len(bgFB) == len(buf.pixels) {
			copy(buf.pixels, bgFB)
		} else {
			buf.clear(plotBg.r, plotBg.g, plotBg.b)
		}
	} else {
		buf.clear(plotBg.r, plotBg.g, plotBg.b)
	}

	valToY := func(v float64) float64 {
		norm := (v - rawMin) / rawSpan
		y := float64(ph-10) - norm*float64(ph-20)
		return y
	}
	colToX := func(c int) float64 {
		if d.cols <= 1 {
			return float64(pw) * 0.5
		}
		return 8.0 + float64(pw-16)*float64(c)/float64(d.cols-1)
	}

	// Rejilla menor (8 divisiones muy sutiles) + mayor (4 divisiones)
	gridC := th.GridLine()
	for i := 1; i < 8; i++ {
		y := int(math.Round(10.0 + float64(ph-20)*float64(i)/8.0))
		a := 0.25
		if i%2 == 0 {
			a = 0.65
		}
		for px := 0; px < int(pw); px++ {
			buf.blendPx(px, y, gridC.r, gridC.g, gridC.b, a)
		}
	}
	colStep := 1
	if d.cols > 16 {
		colStep = 2
	} else if d.cols > 8 && pw < 480 {
		colStep = 2
	}
	for c := 0; c < d.cols; c += colStep {
		if c > 0 && c < d.cols-1 {
			vx := int(math.Round(colToX(c)))
			for py := 0; py < int(ph); py++ {
				buf.blendPx(vx, py, gridC.r, gridC.g, gridC.b, 0.45)
			}
		}
	}

	// Banda translúcida de selección de rango horizontal (si >1 columna seleccionada en la fila)
	_, c0Sel, _, c1Sel := g.rango2DSeleccionado()
	if c1Sel > c0Sel && d.cols > 1 {
		sx0 := int(math.Round(colToX(c0Sel)))
		sx1 := int(math.Round(colToX(c1Sel)))
		buf.fillRectAlpha(sx0, 0, sx1+1, int(ph), 0x38, 0xBD, 0xF8, 0.14)
		buf.drawLineAA(float64(sx0), 0, float64(sx0), float64(ph-1), 1.0, 0x38, 0xBD, 0xF8, 0.55)
		buf.drawLineAA(float64(sx1), 0, float64(sx1), float64(ph-1), 1.0, 0x38, 0xBD, 0xF8, 0.55)
	}

	// Curvas de fondo (todas las demás filas) si NO está activo el modo Focus (F)
	if !g.chart2DFocus && d.filas > 1 {
		bgPts := make([]pt2F, d.cols)
		for row := 0; row < d.filas; row++ {
			if row == r {
				continue
			}
			var cr, cg, cb uint8
			if activeUIConfig.ViewColors.Enabled {
				cc := effectiveCurveColor((row % 7) + 1)
				cr, cg, cb = cc.r, cc.g, cc.b
			} else {
				tRow := float64(row) / float64(maxInt(1, d.filas-1))
				cr, cg, cb = colorMapaCalor(tRow)
			}
			for c := 0; c < d.cols; c++ {
				bgPts[c] = pt2F{x: colToX(c), y: valToY(d.raw[row][c])}
			}
			drawPts := bgPts
			if g.chart2DSpline && d.cols >= 3 {
				drawPts = catmullRomSample(bgPts, 6)
			}
			buf.drawPolylineAA(drawPts, 1.15, cr, cg, cb, 0.42)
		}
	}

	// Construir puntos de la curva activa (MOD) y original (ORI)
	modCtrl := make([]pt2F, d.cols)
	for c := 0; c < d.cols; c++ {
		modCtrl[c] = pt2F{x: colToX(c), y: valToY(d.raw[r][c])}
	}
	modDraw := modCtrl
	if g.chart2DSpline && d.cols >= 3 {
		modDraw = catmullRomSample(modCtrl, 8)
	}

	activeCurveC := effectiveCurveColor(0)
	// Área degradada translúcida suave bajo la curva activa (telemetría HD)
	buf.fillGradientUnderCurve(modDraw, int(ph)-1, activeCurveC.r, activeCurveC.g, activeCurveC.b, 0.19, 0.01)

	// Área continua alfa de diferencia ORI vs MOD + curva fantasma ORI suavizada
	if len(d.orig) > r && len(d.orig[r]) == d.cols && d.cols > 1 {
		hasAnyDiff := false
		for c := 0; c < d.cols; c++ {
			if math.Abs(d.raw[r][c]-d.orig[r][c]) > 1e-6 {
				hasAnyDiff = true
				break
			}
		}
		if hasAnyDiff {
			oriCtrl := make([]pt2F, d.cols)
			for c := 0; c < d.cols; c++ {
				oriCtrl[c] = pt2F{x: colToX(c), y: valToY(d.orig[r][c])}
			}
			oriDraw := oriCtrl
			if g.chart2DSpline && d.cols >= 3 {
				oriDraw = catmullRomSample(oriCtrl, 8)
			}
			buf.fillDiffArea(modDraw, oriDraw)
			buf.drawPolylineAA(oriDraw, 1.35, 0x94, 0xA3, 0xB8, 0.78)
		}
	}

	// Curva activa AA de alta definición (token granular CurveColors[0] con halo suave)
	buf.drawPolylineAA(modDraw, 4.2, activeCurveC.r, activeCurveC.g, activeCurveC.b, 0.18)
	buf.drawPolylineAA(modDraw, 2.2, activeCurveC.r, activeCurveC.g, activeCurveC.b, 0.98)

	// Guía vertical del punto seleccionado y crosshair en hover
	sx := colToX(g.selCol)
	buf.drawLineAA(sx, 0, sx, float64(ph-1), 1.0, 0x94, 0xA3, 0xB8, 0.40)

	if g.chart2DHoverOn && g.chart2DHoverCol >= 0 && g.chart2DHoverCol < d.cols && d.cols > 1 && !g.dragChart2D {
		hx := colToX(g.chart2DHoverCol)
		hy := valToY(d.raw[r][g.chart2DHoverCol])
		buf.drawLineAA(hx, 0, hx, float64(ph-1), 1.0, 0x38, 0xBD, 0xF8, 0.35)
		buf.drawLineAA(0, hy, float64(pw-1), hy, 1.0, 0x38, 0xBD, 0xF8, 0.35)
	}

	// Nodos circulares AA: modificados (anillo ámbar), anomalías (anillo rojo), seleccionados (halo ámbar)
	for c := 0; c < d.cols; c++ {
		nx, ny := modCtrl[c].x, modCtrl[c].y
		isMod := len(d.orig) > r && c < len(d.orig[r]) && math.Abs(d.raw[r][c]-d.orig[r][c]) > 1e-6
		isAnom := len(d.anomalia) > r && c < len(d.anomalia[r]) && d.anomalia[r][c]
		if c == g.selCol {
			buf.drawCircleAA(nx, ny, 9.5, 0xF5, 0x9E, 0x0B, 0.25)
			buf.drawCircleAA(nx, ny, 5.2, 0xF5, 0x9E, 0x0B, 1.0)
			buf.drawRingAA(nx, ny, 5.5, 1.4, 0xFF, 0xFF, 0xFF, 0.95)
		} else {
			if isAnom {
				buf.drawRingAA(nx, ny, 6.2, 1.4, 0xEF, 0x44, 0x44, 0.92)
			} else if isMod {
				buf.drawRingAA(nx, ny, 5.6, 1.3, 0xFB, 0xBF, 0x24, 0.90)
			}
			buf.drawCircleAA(nx, ny, 3.3, 0x38, 0xBD, 0xF8, 0.96)
			buf.drawCircleAA(nx, ny, 1.5, 0xE0, 0xF2, 0xFE, 0.95)
		}
	}

	// Fase 5: Live Cell Tracing sobre Gráfica 2D HD (cursor vertical cian + alerta knock)
	if traceOv := g.obtenerOverlayCellTracing(d); traceOv != nil && traceOv.HasActive {
		tc := traceOv.ActivePoint.MapCol
		if tc >= 0 && tc < d.cols && len(modCtrl) > tc {
			tx := modCtrl[tc].x
			ty := modCtrl[tc].y
			buf.drawLineAA(tx, 2, tx, float64(ph-2), 1.6, 0x22, 0xD3, 0xEE, 0.85)
			if traceOv.ActivePoint.HasKnock {
				buf.drawCircleAA(tx, ty, 8.5, 0xEF, 0x44, 0x44, 0.35)
				buf.drawRingAA(tx, ty, 6.5, 1.8, 0xFF, 0x3B, 0x30, 0.98)
			} else {
				buf.drawCircleAA(tx, ty, 7.5, 0x22, 0xD3, 0xEE, 0.30)
				buf.drawRingAA(tx, ty, 5.8, 1.5, 0x67, 0xE8, 0xF9, 0.98)
			}
		}
	}

	// Transferir buffer 32-bit BGRA al HDC
	buf.blit(hdc, padL, padT)
	frameSolidRect(hdc, padL, padT, padL+pw, padT+ph, th.Border.r, th.Border.g, th.Border.b)

	// 2) Etiquetas opcionales de valores sobre los nodos (tecla V)
	if g.chart2DShowVals && d.cols > 0 {
		lastLabelX := int32(-1000)
		for c := 0; c < d.cols; c++ {
			px := padL + int32(math.Round(modCtrl[c].x))
			py := padT + int32(math.Round(modCtrl[c].y))
			if px-lastLabelX < 38 && c != g.selCol {
				continue
			}
			vDisp := rawToDisp(d.raw[r][c])
			lbl := fmtVal2D(vDisp)
			ly := py - 18
			if ly < padT+4 {
				ly = py + 8
			}
			txR, txG, txB := uint8(0xCB), uint8(0xD5), uint8(0xE1)
			if c == g.selCol {
				txR, txG, txB = 0xFB, 0xBF, 0x24
			}
			drawTextAt(hdc, g.fontMono, lbl, px-22, ly, px+22, ly+14, txR, txG, txB, gDTCenter|gDTVCenter|gDTSingleLine)
			lastLabelX = px
		}
	}

	// 3) Franja vertical izquierda del Eje Z (ámbar técnico) + ticks numéricos
	zTitle := "Z: " + d.tipo
	if d.unidad != "" {
		zTitle = "Z: " + d.unidad
	}
	fillSolidRect(hdc, 4, padT, 24, padT+ph, 0x24, 0x1B, 0x0E)
	frameSolidRect(hdc, 4, padT, 24, padT+ph, 0x6B, 0x4C, 0x15)
	drawVerticalText90(hdc, zTitle, 4, padT, 24, padT+ph, 0xFB, 0xBF, 0x24)

	for i := 0; i <= 4; i++ {
		y := padT + 10 + int32(float64(ph-20)*float64(i)/4.0)
		drawLine(hdc, padL-4, y, padL, y, 1, 0x47, 0x55, 0x69)
		val := zMaxDisp - zSpanDisp*float64(i)/4.0
		drawTextAt(hdc, g.fontMono, fmtVal2D(val), 28, y-8, padL-7, y+8, 0xFB, 0xBF, 0x24, gDTRight|gDTVCenter|gDTSingleLine)
	}

	// 4) Ticks del Eje X + franja inferior con el título real del Eje X (azul técnico)
	for c := 0; c < d.cols; c += colStep {
		x := padL + int32(math.Round(colToX(c)))
		drawLine(hdc, x, padT+ph, x, padT+ph+4, 1, 0x47, 0x55, 0x69)
		colLbl := fmt.Sprintf("C%d", c)
		if d.tieneAxisX && c < len(d.axisX) {
			colLbl = formatAxisVal(d.axisX[c])
		}
		drawTextAt(hdc, g.fontMono, colLbl, x-24, padT+ph+6, x+24, padT+ph+22, 0x93, 0xC5, 0xFD, gDTCenter|gDTVCenter|gDTSingleLine)
	}
	xAxisTitle := tr("axis_x_cols", "Eje X (Cols)")
	if d.axisXLabel != "" {
		xAxisTitle = d.axisXLabel
	}
	xBarY1 := padT + ph + 26
	xBarY2 := xBarY1 + 18
	if xBarY2 > h-4 {
		xBarY2 = h - 4
		xBarY1 = xBarY2 - 18
	}
	fillSolidRect(hdc, padL, xBarY1, padL+pw, xBarY2, 0x12, 0x22, 0x33)
	frameSolidRect(hdc, padL, xBarY1, padL+pw, xBarY2, 0x1E, 0x4E, 0x6E)
	drawTextAt(hdc, g.fontMono, "←  "+xAxisTitle+"  →  |  "+tr("hud_2d_hint", "F:Foco  C:Curva  V:Vals  Ctrl+Rueda:ZoomY  Alt+Arr:Campana"),
		padL+4, xBarY1, padL+pw-4, xBarY2, 0x7D, 0xD3, 0xFC, gDTCenter|gDTVCenter|gDTSingleLine|0x00008000)

	// 5) Indicador vertical derecho de posición de corte (fila activa dentro del mapa 2D)
	if d.filas > 1 {
		sbX1 := padL + pw + 8
		sbX2 := sbX1 + 10
		fillSolidRect(hdc, sbX1, padT, sbX2, padT+ph, th.Panel.r, th.Panel.g, th.Panel.b)
		frameSolidRect(hdc, sbX1, padT, sbX2, padT+ph, th.Border.r, th.Border.g, th.Border.b)
		segH := float64(ph-4) / float64(d.filas)
		if segH < 6 {
			segH = 6
		}
		frac := float64(r) / float64(d.filas-1)
		ky := padT + 2 + int32(frac*float64(ph-4-int32(segH)))
		fillSolidRect(hdc, sbX1+2, ky, sbX2-2, ky+int32(segH), 0x38, 0xBD, 0xF8)
	}

	// 6) Etiqueta flotante en vivo (durante arrastre o hover)
	showCol := -1
	isLiveDrag := g.dragChart2D && g.selCol >= 0 && g.selCol < d.cols
	if isLiveDrag {
		showCol = g.selCol
	} else if g.chart2DHoverOn && g.chart2DHoverCol >= 0 && g.chart2DHoverCol < d.cols && d.cols > 1 {
		showCol = g.chart2DHoverCol
	}
	if showCol >= 0 {
		hx := padL + int32(math.Round(colToX(showCol)))
		hy := padT + int32(math.Round(valToY(d.raw[r][showCol])))
		hxLbl := fmt.Sprintf("C%d", showCol)
		if d.tieneAxisX && showCol < len(d.axisX) {
			hxLbl = formatAxisVal(d.axisX[showCol])
		}
		hMod := d.raw[r][showCol]
		if usarPhys && len(d.phys) > r && showCol < len(d.phys[r]) {
			hMod = d.phys[r][showCol]
		}
		tagMode := ""
		if isLiveDrag {
			if g.dragChart2DBell {
				tagMode = " [BELL]"
			} else if len(g.dragEditCells) > 1 {
				tagMode = fmt.Sprintf(" [RNG %d]", len(g.dragEditCells))
			}
		}
		tipLine1 := fmt.Sprintf("X:%s  MOD:%s%s%s", hxLbl, fmtVal2D(hMod), unitSuf, tagMode)
		tipLine2 := ""
		if len(d.orig) > r && showCol < len(d.orig[r]) {
			deltaRaw := d.raw[r][showCol] - d.orig[r][showCol]
			if math.Abs(deltaRaw) > 1e-6 {
				pct := 0.0
				if math.Abs(d.orig[r][showCol]) > 1e-6 {
					pct = deltaRaw / math.Abs(d.orig[r][showCol]) * 100.0
				}
				tipLine2 = fmt.Sprintf("ORI:%s  Δ:%+.1f (%+.1f%%)", fmtVal2D(d.orig[r][showCol]), deltaRaw, pct)
			}
		}
		tw := medirAnchoTextoPx(hdc, g.fontMono, tipLine1) + 16
		if tipLine2 != "" {
			if tw2 := medirAnchoTextoPx(hdc, g.fontMono, tipLine2) + 16; tw2 > tw {
				tw = tw2
			}
		}
		if tw < 136 {
			tw = 136
		}
		if maxTW := pw - 8; maxTW > 136 && tw > maxTW {
			tw = maxTW
		}
		tipH := int32(22)
		if tipLine2 != "" {
			tipH = 38
		}
		tx := hx + 14
		ty := hy - tipH - 10
		if tx+tw > padL+pw-4 {
			tx = hx - tw - 14
		}
		if tx < padL+4 {
			tx = padL + 4
		}
		if ty < padT+4 {
			ty = hy + 12
		}
		if ty+tipH > padT+ph-4 {
			ty = padT + ph - tipH - 4
		}
		fillSolidRect(hdc, tx, ty, tx+tw, ty+tipH, 0x0F, 0x17, 0x2A)
		bdR, bdG, bdB := uint8(0x38), uint8(0xBD), uint8(0xF8)
		if isLiveDrag {
			bdR, bdG, bdB = 0xF5, 0x9E, 0x0B
		}
		frameSolidRect(hdc, tx, ty, tx+tw, ty+tipH, bdR, bdG, bdB)
		if tipLine2 == "" {
			drawTextAt(hdc, g.fontMono, tipLine1, tx+6, ty, tx+tw-6, ty+tipH, 0xF8, 0xFA, 0xFC, gDTLeft|gDTVCenter|gDTSingleLine)
		} else {
			drawTextAt(hdc, g.fontMono, tipLine1, tx+6, ty+2, tx+tw-6, ty+19, 0xF8, 0xFA, 0xFC, gDTLeft|gDTVCenter|gDTSingleLine)
			drawTextAt(hdc, g.fontMono, tipLine2, tx+6, ty+19, tx+tw-6, ty+36, 0xFB, 0xBF, 0x24, gDTLeft|gDTVCenter|gDTSingleLine)
		}
	}
}
