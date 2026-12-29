//go:build windows

// Pro calibration editing engines & dark Win32 dialogs for Binols 7.2.2 (Etapa 4A):
//   - Smooth dialog (G-P0-2): Strength 1..100%, X/Y axis-weighted smoothing, live max-delta preview
//   - Interpolate dialog (G-P0-3): Blend 0..100%, Linear/Cubic/4-Corners, H/V/4-Sides,
//     X/Y axis weighting, Extrapolation toggle with live warning, rectangular selection guard
//   - Round / Limit + Conditional Selection dialog (G-P0-4 & G-P2-3, Ctrl+Alt+R)
//   - Repeat Last Edit (F9) & non-contiguous conditional cell selection mask
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package main

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"unsafe"

	"binols"
)

const (
	gSSNoPrefix = 0x0080

	idMenuRoundLimit      = 1131
	idMenuRepeatLast      = 1132
	idMenuSelRow          = 1133
	idMenuSelCol          = 1134
	idMenuSelModified     = 1135
	idMenuDeselUnchanged  = 1136
	idMenuDeselPos        = 1137
	idMenuDeselNeg        = 1138

	// Smooth dialog IDs
	idSmOk      = 3201
	idSmCancel  = 3202
	idSmEdtStr  = 3203
	idSmChkAxes = 3204
	idSmP10     = 3205
	idSmP25     = 3206
	idSmP50     = 3207
	idSmP100    = 3208

	// Interpolate dialog IDs
	idInOk        = 3221
	idInCancel    = 3222
	idInEdtBlend  = 3223
	idInB25       = 3224
	idInB50       = 3225
	idInB75       = 3226
	idInB100      = 3227
	idInMLinear   = 3228
	idInMCubic    = 3229
	idInMCorners  = 3230
	idInDHoriz    = 3231
	idInDVert     = 3232
	idInD4Sides   = 3233
	idInChkAxes   = 3234
	idInChkExtrap = 3235

	// Round/Limit dialog IDs
	idRlApply    = 3251
	idRlCancel   = 3252
	idRlBtnOp    = 3253
	idRlEdtDec   = 3254
	idRlEdtMin   = 3255
	idRlEdtMax   = 3256
	idRlBtnCond  = 3257
	idRlEdtCond  = 3258
	idRlBtnSel   = 3259
	idRlBtnDesel = 3260
	idRlOpBase   = 3270 // 3270..3276
	idRlCondBase = 3280 // 3280..3283
)

// smoothOptions configura el filtro de suavizado (G-P0-2).
type smoothOptions struct {
	StrengthPct    float64 // 1..100
	UseAxisWeights bool
}

// interpOptions configura la interpolación 2D/1D (G-P0-3).
type interpOptions struct {
	BlendPct           float64 // 0..100
	Method             int     // 0=Linear, 1=Cubic, 2=FourCorners
	Direction          int     // 0=Horiz, 1=Vert, 2=FourSides
	UseAxisWeights     bool
	AllowExtrapolation bool
}

const (
	interpMethodLinear  = 0
	interpMethodCubic   = 1
	interpMethodCorners = 2

	interpDirHoriz  = 0
	interpDirVert   = 1
	interpDir4Sides = 2
)

// roundLimitOptions configura el redondeo, límites y selección condicional (G-P0-4).
type roundLimitOptions struct {
	Mode     int // 0=Nearest, 1=Floor, 2=Ceil, 3=Step, 4=ClampMin, 5=ClampMax, 6=ClampBoth
	Decimals int
	Step     float64
	MinVal   float64
	MaxVal   float64
	CondOp   int // 0=>, 1=<, 2==, 3=Modified
	CondVal  float64
}

const (
	rlModeNearest   = 0
	rlModeFloor     = 1
	rlModeCeil      = 2
	rlModeStep      = 3
	rlModeClampMin  = 4
	rlModeClampMax  = 5
	rlModeClampBoth = 6

	rlCondGT  = 0
	rlCondLT  = 1
	rlCondEQ  = 2
	rlCondMod = 3
)

// lastEditAction recuerda la última operación de edición para repetirla con F9 (G-P0-6).
type lastEditAction struct {
	Kind       string // "expr" | "ramp" | "delta" | "pct" | "smooth" | "interp" | "round"
	Expr       string
	RampStart  string
	RampEnd    string
	RampMode   string
	Delta      int64
	Pct        float64
	Smooth     smoothOptions
	Interp     interpOptions
	RoundLimit roundLimitOptions
}

// --- Motores matemáticos puros (100% testeables sin Win32) ---

func axisCoordAt(axis []float64, idx int) float64 {
	if idx >= 0 && idx < len(axis) && !math.IsNaN(axis[idx]) && !math.IsInf(axis[idx], 0) {
		return axis[idx]
	}
	return float64(idx)
}

func axisFrac(axis []float64, i0, i1, i int, useAxis bool) float64 {
	if i1 == i0 {
		return 0
	}
	if !useAxis {
		return float64(i-i0) / float64(i1-i0)
	}
	a0 := axisCoordAt(axis, i0)
	a1 := axisCoordAt(axis, i1)
	ai := axisCoordAt(axis, i)
	if math.Abs(a1-a0) < 1e-9 {
		return float64(i-i0) / float64(i1-i0)
	}
	return (ai - a0) / (a1 - a0)
}

// computarSuavizado2D calcula los valores suavizados para el conjunto de celdas sel
// sobre la matriz grid, soportando fuerza 1..100% y ponderación por distancia de ejes X/Y.
func computarSuavizado2D(grid [][]float64, axisX, axisY []float64, sel [][2]int, opts smoothOptions) ([]float64, float64) {
	rows := len(grid)
	if rows == 0 || len(sel) == 0 {
		return nil, 0
	}
	cols := len(grid[0])
	strength := opts.StrengthPct / 100.0
	if strength < 0 {
		strength = 0
	}
	if strength > 1 {
		strength = 1
	}

	// Escala característica de espaciado para pesos por eje
	avgDX := 1.0
	if opts.UseAxisWeights && len(axisX) >= 2 {
		sum := 0.0
		cnt := 0
		for i := 1; i < len(axisX); i++ {
			d := math.Abs(axisX[i] - axisX[i-1])
			if d > 1e-9 {
				sum += d
				cnt++
			}
		}
		if cnt > 0 {
			avgDX = sum / float64(cnt)
		}
	}
	avgDY := 1.0
	if opts.UseAxisWeights && len(axisY) >= 2 {
		sum := 0.0
		cnt := 0
		for i := 1; i < len(axisY); i++ {
			d := math.Abs(axisY[i] - axisY[i-1])
			if d > 1e-9 {
				sum += d
				cnt++
			}
		}
		if cnt > 0 {
			avgDY = sum / float64(cnt)
		}
	}

	out := make([]float64, len(sel))
	maxDelta := 0.0
	neighbors := [][3]int{
		{-1, 0, 2}, {1, 0, 2}, {0, -1, 2}, {0, 1, 2},
		{-1, -1, 1}, {-1, 1, 1}, {1, -1, 1}, {1, 1, 1},
	}

	for idx, rc := range sel {
		r, c := rc[0], rc[1]
		if r < 0 || r >= rows || c < 0 || c >= cols {
			continue
		}
		center := grid[r][c]
		sum := center * 4.0
		wSum := 4.0
		for _, nb := range neighbors {
			nr, nc := r+nb[0], c+nb[1]
			if nr < 0 || nr >= rows || nc < 0 || nc >= cols {
				continue
			}
			w := float64(nb[2])
			if opts.UseAxisWeights {
				dx := math.Abs(axisCoordAt(axisX, nc)-axisCoordAt(axisX, c)) / avgDX
				dy := math.Abs(axisCoordAt(axisY, nr)-axisCoordAt(axisY, r)) / avgDY
				dist := math.Hypot(dx, dy)
				if dist < 0.25 {
					dist = 0.25
				}
				// Peso inverso a la distancia real en ejes X/Y (normalizado a 1 en vecino ortogonal unitario)
				w = w / dist
			}
			sum += grid[nr][nc] * w
			wSum += w
		}
		smoothed := sum / wSum
		blended := center + (smoothed-center)*strength
		out[idx] = blended
		if d := math.Abs(blended - center); d > maxDelta {
			maxDelta = d
		}
	}
	return out, maxDelta
}

// cubicInterp4 evalúa un polinomio cúbico de Lagrange a través de 4 puntos (x0,y0)..(x3,y3) en x.
func cubicInterp4(xs [4]float64, ys [4]float64, x float64) float64 {
	res := 0.0
	for i := 0; i < 4; i++ {
		term := ys[i]
		for j := 0; j < 4; j++ {
			if i == j {
				continue
			}
			denom := xs[i] - xs[j]
			if math.Abs(denom) < 1e-12 {
				continue
			}
			term *= (x - xs[j]) / denom
		}
		res += term
	}
	return res
}

// computarInterpolacion2D calcula la interpolación sobre el bloque rectangular [r0..r1, c0..c1].
// Devuelve la matriz [r1-r0+1][c1-c0+1], maxDelta y si se utilizó extrapolación.
func computarInterpolacion2D(grid [][]float64, axisX, axisY []float64, r0, c0, r1, c1 int, opts interpOptions) ([][]float64, float64, bool, error) {
	rows := len(grid)
	if rows == 0 {
		return nil, 0, false, fmt.Errorf("empty grid")
	}
	cols := len(grid[0])
	if r0 < 0 || c0 < 0 || r1 >= rows || c1 >= cols || r1 < r0 || c1 < c0 {
		return nil, 0, false, fmt.Errorf("invalid range")
	}
	if r0 == r1 && c0 == c1 && opts.Method == interpMethodCorners {
		return nil, 0, false, fmt.Errorf("need at least 2 cells")
	}
	blend := opts.BlendPct / 100.0
	if blend < 0 {
		blend = 0
	}
	if blend > 1 {
		blend = 1
	}

	h := r1 - r0 + 1
	w := c1 - c0 + 1
	out := make([][]float64, h)
	for i := 0; i < h; i++ {
		out[i] = make([]float64, w)
	}
	usedExtrap := false

	// 1D helper lineal a lo largo de una fila (izquierda..derecha)
	interpHoriz := func(r, c int) (float64, bool) {
		hasL := c0 > 0
		hasR := c1+1 < cols
		if hasL && hasR {
			t := axisFrac(axisX, c0-1, c1+1, c, opts.UseAxisWeights)
			return grid[r][c0-1]*(1-t) + grid[r][c1+1]*t, true
		}
		if opts.AllowExtrapolation {
			if hasL && c0-2 >= 0 {
				x0 := axisCoordAt(axisX, c0-2)
				x1 := axisCoordAt(axisX, c0-1)
				xc := axisCoordAt(axisX, c)
				if !opts.UseAxisWeights {
					x0, x1, xc = float64(c0-2), float64(c0-1), float64(c)
				}
				if math.Abs(x1-x0) > 1e-9 {
					usedExtrap = true
					slope := (grid[r][c0-1] - grid[r][c0-2]) / (x1 - x0)
					return grid[r][c0-1] + slope*(xc-x1), true
				}
			}
			if hasR && c1+2 < cols {
				x0 := axisCoordAt(axisX, c1+1)
				x1 := axisCoordAt(axisX, c1+2)
				xc := axisCoordAt(axisX, c)
				if !opts.UseAxisWeights {
					x0, x1, xc = float64(c1+1), float64(c1+2), float64(c)
				}
				if math.Abs(x1-x0) > 1e-9 {
					usedExtrap = true
					slope := (grid[r][c1+2] - grid[r][c1+1]) / (x1 - x0)
					return grid[r][c1+1] + slope*(xc-x0), true
				}
			}
		}
		// Fallback seguro usando extremos propios del bloque si c1 > c0
		if c1 > c0 {
			t := axisFrac(axisX, c0, c1, c, opts.UseAxisWeights)
			return grid[r][c0]*(1-t) + grid[r][c1]*t, true
		}
		return grid[r][c], false
	}

	// 1D helper lineal a lo largo de una columna (arriba..abajo)
	interpVert := func(r, c int) (float64, bool) {
		hasT := r0 > 0
		hasB := r1+1 < rows
		if hasT && hasB {
			t := axisFrac(axisY, r0-1, r1+1, r, opts.UseAxisWeights)
			return grid[r0-1][c]*(1-t) + grid[r1+1][c]*t, true
		}
		if opts.AllowExtrapolation {
			if hasT && r0-2 >= 0 {
				y0 := axisCoordAt(axisY, r0-2)
				y1 := axisCoordAt(axisY, r0-1)
				yr := axisCoordAt(axisY, r)
				if !opts.UseAxisWeights {
					y0, y1, yr = float64(r0-2), float64(r0-1), float64(r)
				}
				if math.Abs(y1-y0) > 1e-9 {
					usedExtrap = true
					slope := (grid[r0-1][c] - grid[r0-2][c]) / (y1 - y0)
					return grid[r0-1][c] + slope*(yr-y1), true
				}
			}
			if hasB && r1+2 < rows {
				y0 := axisCoordAt(axisY, r1+1)
				y1 := axisCoordAt(axisY, r1+2)
				yr := axisCoordAt(axisY, r)
				if !opts.UseAxisWeights {
					y0, y1, yr = float64(r1+1), float64(r1+2), float64(r)
				}
				if math.Abs(y1-y0) > 1e-9 {
					usedExtrap = true
					slope := (grid[r1+2][c] - grid[r1+1][c]) / (y1 - y0)
					return grid[r1+1][c] + slope*(yr-y0), true
				}
			}
		}
		if r1 > r0 {
			t := axisFrac(axisY, r0, r1, r, opts.UseAxisWeights)
			return grid[r0][c]*(1-t) + grid[r1][c]*t, true
		}
		return grid[r][c], false
	}

	// 1D helper cúbico (2 celdas adyacentes por lado, ignorando pesos de eje igual que WinOLS 5)
	cubicHoriz := func(r, c int) (float64, bool) {
		if c0 >= 2 && c1+2 < cols {
			xs := [4]float64{float64(c0 - 2), float64(c0 - 1), float64(c1 + 1), float64(c1 + 2)}
			ys := [4]float64{grid[r][c0-2], grid[r][c0-1], grid[r][c1+1], grid[r][c1+2]}
			return cubicInterp4(xs, ys, float64(c)), true
		}
		return interpHoriz(r, c)
	}
	cubicVert := func(r, c int) (float64, bool) {
		if r0 >= 2 && r1+2 < rows {
			xs := [4]float64{float64(r0 - 2), float64(r0 - 1), float64(r1 + 1), float64(r1 + 2)}
			ys := [4]float64{grid[r0-2][c], grid[r0-1][c], grid[r1+1][c], grid[r1+2][c]}
			return cubicInterp4(xs, ys, float64(r)), true
		}
		return interpVert(r, c)
	}

	maxDelta := 0.0
	v00, v01 := grid[r0][c0], grid[r0][c1]
	v10, v11 := grid[r1][c0], grid[r1][c1]

	for r := r0; r <= r1; r++ {
		ty := axisFrac(axisY, r0, r1, r, opts.UseAxisWeights)
		for c := c0; c <= c1; c++ {
			tx := axisFrac(axisX, c0, c1, c, opts.UseAxisWeights)
			var target float64

			switch opts.Method {
			case interpMethodCorners:
				top := v00*(1-tx) + v01*tx
				bot := v10*(1-tx) + v11*tx
				target = top*(1-ty) + bot*ty
			case interpMethodCubic:
				switch opts.Direction {
				case interpDirHoriz:
					v, ok := cubicHoriz(r, c)
					if !ok {
						v, _ = cubicVert(r, c)
					}
					target = v
				case interpDirVert:
					v, ok := cubicVert(r, c)
					if !ok {
						v, _ = cubicHoriz(r, c)
					}
					target = v
				default:
					vh, okH := cubicHoriz(r, c)
					vv, okV := cubicVert(r, c)
					if okH && okV {
						target = 0.5 * (vh + vv)
					} else if okH {
						target = vh
					} else {
						target = vv
					}
				}
			default: // interpMethodLinear
				switch opts.Direction {
				case interpDirHoriz:
					v, ok := interpHoriz(r, c)
					if !ok {
						v, _ = interpVert(r, c)
					}
					target = v
				case interpDirVert:
					v, ok := interpVert(r, c)
					if !ok {
						v, _ = interpHoriz(r, c)
					}
					target = v
				default:
					vh, okH := interpHoriz(r, c)
					vv, okV := interpVert(r, c)
					if okH && okV {
						target = 0.5 * (vh + vv)
					} else if okH {
						target = vh
					} else {
						target = vv
					}
				}
			}

			orig := grid[r][c]
			blended := orig + (target-orig)*blend
			out[r-r0][c-c0] = blended
			if d := math.Abs(blended - orig); d > maxDelta {
				maxDelta = d
			}
		}
	}
	return out, maxDelta, usedExtrap, nil
}

// computarRedondeoLimite aplica redondeo o recorte de límites (Clamp) a una lista de valores.
func computarRedondeoLimite(vals []float64, opts roundLimitOptions) []float64 {
	out := make([]float64, len(vals))
	pow10 := math.Pow(10, float64(opts.Decimals))
	if pow10 < 1e-12 || math.IsNaN(pow10) || math.IsInf(pow10, 0) {
		pow10 = 1
	}
	step := math.Abs(opts.Step)
	if step < 1e-12 {
		step = 1
	}
	for i, v := range vals {
		nv := v
		switch opts.Mode {
		case rlModeNearest:
			nv = math.Round(v*pow10) / pow10
		case rlModeFloor:
			nv = math.Floor(v*pow10+1e-12) / pow10
		case rlModeCeil:
			nv = math.Ceil(v*pow10-1e-12) / pow10
		case rlModeStep:
			nv = math.Round(v/step) * step
		case rlModeClampMin:
			if nv < opts.MinVal {
				nv = opts.MinVal
			}
		case rlModeClampMax:
			if nv > opts.MaxVal {
				nv = opts.MaxVal
			}
		case rlModeClampBoth:
			lo, hi := opts.MinVal, opts.MaxVal
			if lo > hi {
				lo, hi = hi, lo
			}
			if nv < lo {
				nv = lo
			} else if nv > hi {
				nv = hi
			}
		}
		out[i] = nv
	}
	return out
}

// evaluarCondicionCelda evalúa si una celda cumple el criterio de selección condicional.
func evaluarCondicionCelda(curVal, origVal float64, condOp int, condVal float64) bool {
	switch condOp {
	case rlCondGT:
		return curVal > condVal+1e-9
	case rlCondLT:
		return curVal < condVal-1e-9
	case rlCondEQ:
		return math.Abs(curVal-condVal) <= 1e-6
	case rlCondMod:
		return math.Abs(curVal-origVal) > 1e-9
	default:
		return false
	}
}

// --- Helpers de selección 2D (rectangular y máscara condicional) ---

func (g *guiAppState) limpiarMascaraSeleccion() {
	g.selMask = nil
}

func (g *guiAppState) tieneMascaraSeleccion() bool {
	return g != nil && len(g.selMask) > 0
}

func (g *guiAppState) celdasSeleccionadasCount(maxRows, maxCols int) int {
	if g == nil {
		return 0
	}
	if len(g.selMask) > 0 {
		cnt := 0
		for rc := range g.selMask {
			if (maxRows <= 0 || (rc[0] >= 0 && rc[0] < maxRows)) && (maxCols <= 0 || (rc[1] >= 0 && rc[1] < maxCols)) {
				cnt++
			}
		}
		return cnt
	}
	r0, c0, r1, c1 := g.rango2DSeleccionado()
	if maxRows > 0 && r1 >= maxRows {
		r1 = maxRows - 1
	}
	if maxCols > 0 && c1 >= maxCols {
		c1 = maxCols - 1
	}
	if r1 < r0 || c1 < c0 {
		return 0
	}
	return (r1 - r0 + 1) * (c1 - c0 + 1)
}

func (g *guiAppState) celdaEnSeleccion2D(r, c int) bool {
	if len(g.selMask) > 0 {
		return g.selMask[[2]int{r, c}]
	}
	r0, c0, r1, c1 := g.rango2DSeleccionado()
	return r >= r0 && r <= r1 && c >= c0 && c <= c1
}

// celdasSeleccionadas2D devuelve la lista ordenada de celdas (fila, col) actualmente seleccionadas.
func (g *guiAppState) celdasSeleccionadas2D() [][2]int {
	if len(g.selMask) > 0 {
		res := make([][2]int, 0, len(g.selMask))
		for rc := range g.selMask {
			res = append(res, rc)
		}
		sort.Slice(res, func(i, j int) bool {
			if res[i][0] != res[j][0] {
				return res[i][0] < res[j][0]
			}
			return res[i][1] < res[j][1]
		})
		return res
	}
	r0, c0, r1, c1 := g.rango2DSeleccionado()
	res := make([][2]int, 0, (r1-r0+1)*(c1-c0+1))
	for r := r0; r <= r1; r++ {
		for col := c0; col <= c1; col++ {
			res = append(res, [2]int{r, col})
		}
	}
	return res
}

// seleccionEsRectangular verifica si la selección actual es un rectángulo completo contiguo.
func (g *guiAppState) seleccionEsRectangular() (r0, c0, r1, c1 int, ok bool) {
	if len(g.selMask) == 0 {
		r0, c0, r1, c1 = g.rango2DSeleccionado()
		return r0, c0, r1, c1, true
	}
	first := true
	for rc := range g.selMask {
		if first {
			r0, r1 = rc[0], rc[0]
			c0, c1 = rc[1], rc[1]
			first = false
		} else {
			if rc[0] < r0 {
				r0 = rc[0]
			}
			if rc[0] > r1 {
				r1 = rc[0]
			}
			if rc[1] < c0 {
				c0 = rc[1]
			}
			if rc[1] > c1 {
				c1 = rc[1]
			}
		}
	}
	if first {
		return 0, 0, 0, 0, false
	}
	expected := (r1 - r0 + 1) * (c1 - c0 + 1)
	return r0, c0, r1, c1, len(g.selMask) == expected
}

// leerMatrizMapaActivo extrae la matriz completa del mapa activo en escala actual (Phys o Raw),
// junto con la matriz original (si existe g.imgOrig) y los ejes X/Y visibles (respetando Transposed).
func (g *guiAppState) leerMatrizMapaActivo() (grid [][]float64, origGrid [][]float64, axisX, axisY []float64, c *binols.Characteristic, cm *binols.CompuMethod, usePhys bool, ok bool) {
	if g.ecu == nil || g.img == nil || g.selCharIdx < 0 || g.selCharIdx >= len(g.ecu.Caracteristicas) {
		return nil, nil, nil, nil, nil, nil, false, false
	}
	_, c, okC := g.offsetCeldaSeleccionada()
	if !okC || c == nil {
		return nil, nil, nil, nil, nil, nil, false, false
	}
	rows, cols := 1, 1
	if len(c.Dims) >= 2 && c.Dims[0] > 0 && c.Dims[1] > 0 {
		rows, cols = c.Dims[0], c.Dims[1]
	} else if len(c.Dims) == 1 && c.Dims[0] > 0 {
		cols = c.Dims[0]
	}
	if g.viewTranspose && g.tabActiva <= 2 {
		rows, cols = cols, rows
	}
	if rows <= 0 || cols <= 0 {
		return nil, nil, nil, nil, nil, nil, false, false
	}
	cm, usePhys = g.compuMethodActivo(c)
	sz := c.Format.Tamano()
	base := g.hexOriginAddr()

	grid = make([][]float64, rows)
	origGrid = make([][]float64, rows)
	for r := 0; r < rows; r++ {
		grid[r] = make([]float64, cols)
		origGrid[r] = make([]float64, cols)
		for col := 0; col < cols; col++ {
			a, _, okA := g.offsetCeldaEn(r, col)
			if !okA {
				continue
			}
			var rawV float64
			if v, err := binols.LeerValor(g.img, a, c.Format, c.ByteOrder, sz); err == nil {
				if v.Kind == binols.ValorReal {
					rawV = v.Real
				} else {
					rawV = float64(v.Entero)
				}
			}
			if usePhys {
				grid[r][col] = cm.AValorFisico(rawV)
			} else {
				grid[r][col] = rawV
			}
			origVal := grid[r][col]
			if len(g.imgOrig) > 0 && a >= base {
				rel := int(a - base)
				oSlice := make([]byte, sz)
				okO := true
				for k := 0; k < sz; k++ {
					b, okB := g.origByteAt(rel + k)
					if !okB {
						okO = false
						break
					}
					oSlice[k] = b
				}
				if okO {
					if ov, okR := leerValorEnBytes(oSlice, 0, c.Format, c.ByteOrder); okR {
						if usePhys {
							origVal = cm.AValorFisico(ov)
						} else {
							origVal = ov
						}
					}
				}
			}
			origGrid[r][col] = origVal
		}
	}

	// Ejes X/Y respetando transposición
	ax := c.AxisX
	ay := c.AxisY
	if g.viewTranspose && g.tabActiva <= 2 {
		ax, ay = ay, ax
	}
	return grid, origGrid, ax, ay, c, cm, usePhys, true
}

// --- Aplicadores integrados con Undo/Redo y F9 ---

func (g *guiAppState) aplicarSuavizadoConOpciones(opts smoothOptions) int {
	grid, _, ax, ay, c, cm, usePhys, ok := g.leerMatrizMapaActivo()
	if !ok {
		g.actualizarTituloYEstado(tr("st_select_char", "Select a characteristic with definition and binary loaded."))
		return 0
	}
	sel := g.celdasSeleccionadas2D()
	vals, _ := computarSuavizado2D(grid, ax, ay, sel, opts)
	if len(vals) == 0 {
		return 0
	}
	sz := c.Format.Tamano()
	patches := make([]editPatch, 0, len(sel))
	for i, rc := range sel {
		addr, _, okA := g.offsetCeldaEn(rc[0], rc[1])
		if !okA {
			continue
		}
		targetRaw := vals[i]
		if usePhys {
			targetRaw = cm.AValorCrudo(targetRaw)
		}
		antes, err := g.img.Read(addr, sz)
		if err != nil {
			continue
		}
		if _, err := escribirCeldaConFormato(g.img, addr, c.Format, c.ByteOrder, targetRaw); err != nil {
			continue
		}
		despues, err := g.img.Read(addr, sz)
		if err != nil {
			continue
		}
		patches = append(patches, editPatch{addr: addr, antes: antes, despues: despues})
	}
	if len(patches) == 0 {
		return 0
	}
	g.lastSmoothOpts = opts
	g.lastEditOp = lastEditAction{Kind: "smooth", Smooth: opts}
	g.registrarEdicionPatches(patches, fmt.Sprintf("Smooth %d%% %s (%d)", int(math.Round(opts.StrengthPct)), c.Nombre, len(patches)))
	g.dirty = true
	g.sincronizarValorCeldaSeleccionada()
	if g.canvas != 0 {
		fnInvalidateRect.Call(uintptr(g.canvas), 0, 0)
	}
	g.actualizarTituloYEstado(fmt.Sprintf(tr("st_smooth_applied", "Suavizado (%d%%) aplicado a %s (%d celdas)"), int(math.Round(opts.StrengthPct)), c.Nombre, len(patches)))
	return len(patches)
}

func (g *guiAppState) aplicarInterpolacionConOpciones(opts interpOptions) int {
	r0, c0, r1, c1, isRect := g.seleccionEsRectangular()
	if !isRect || (r0 == r1 && c0 == c1 && opts.Method == interpMethodCorners) {
		g.actualizarTituloYEstado(tr("interp_rect_err", "Interpolar exige una selección rectangular (mínimo 2 celdas)."))
		return 0
	}
	grid, _, ax, ay, c, cm, usePhys, ok := g.leerMatrizMapaActivo()
	if !ok {
		g.actualizarTituloYEstado(tr("st_select_char", "Select a characteristic with definition and binary loaded."))
		return 0
	}
	mat, _, _, err := computarInterpolacion2D(grid, ax, ay, r0, c0, r1, c1, opts)
	if err != nil {
		g.actualizarTituloYEstado(tr("interp_rect_err", "Interpolar exige una selección rectangular (mínimo 2 celdas)."))
		return 0
	}
	sz := c.Format.Tamano()
	patches := make([]editPatch, 0, (r1-r0+1)*(c1-c0+1))
	for r := r0; r <= r1; r++ {
		for col := c0; col <= c1; col++ {
			addr, _, okA := g.offsetCeldaEn(r, col)
			if !okA {
				continue
			}
			targetRaw := mat[r-r0][col-c0]
			if usePhys {
				targetRaw = cm.AValorCrudo(targetRaw)
			}
			antes, err := g.img.Read(addr, sz)
			if err != nil {
				continue
			}
			if _, err := escribirCeldaConFormato(g.img, addr, c.Format, c.ByteOrder, targetRaw); err != nil {
				continue
			}
			despues, err := g.img.Read(addr, sz)
			if err != nil {
				continue
			}
			patches = append(patches, editPatch{addr: addr, antes: antes, despues: despues})
		}
	}
	if len(patches) == 0 {
		return 0
	}
	g.lastInterpOpts = opts
	g.lastEditOp = lastEditAction{Kind: "interp", Interp: opts}
	g.registrarEdicionPatches(patches, fmt.Sprintf("Interpolate %d%% %s (%d)", int(math.Round(opts.BlendPct)), c.Nombre, len(patches)))
	g.dirty = true
	g.sincronizarValorCeldaSeleccionada()
	if g.canvas != 0 {
		fnInvalidateRect.Call(uintptr(g.canvas), 0, 0)
	}
	g.actualizarTituloYEstado(fmt.Sprintf(tr("st_interp_applied", "Interpolación (%d%%) aplicada a %s (%d celdas)"), int(math.Round(opts.BlendPct)), c.Nombre, len(patches)))
	return len(patches)
}

func (g *guiAppState) aplicarRedondeoLimiteConOpciones(opts roundLimitOptions) int {
	grid, _, _, _, c, cm, usePhys, ok := g.leerMatrizMapaActivo()
	if !ok {
		g.actualizarTituloYEstado(tr("st_select_char", "Select a characteristic with definition and binary loaded."))
		return 0
	}
	sel := g.celdasSeleccionadas2D()
	if len(sel) == 0 {
		return 0
	}
	curVals := make([]float64, len(sel))
	for i, rc := range sel {
		if rc[0] >= 0 && rc[0] < len(grid) && rc[1] >= 0 && rc[1] < len(grid[rc[0]]) {
			curVals[i] = grid[rc[0]][rc[1]]
		}
	}
	newVals := computarRedondeoLimite(curVals, opts)
	sz := c.Format.Tamano()
	patches := make([]editPatch, 0, len(sel))
	for i, rc := range sel {
		addr, _, okA := g.offsetCeldaEn(rc[0], rc[1])
		if !okA {
			continue
		}
		targetRaw := newVals[i]
		if usePhys {
			targetRaw = cm.AValorCrudo(targetRaw)
		}
		antes, err := g.img.Read(addr, sz)
		if err != nil {
			continue
		}
		if _, err := escribirCeldaConFormato(g.img, addr, c.Format, c.ByteOrder, targetRaw); err != nil {
			continue
		}
		despues, err := g.img.Read(addr, sz)
		if err != nil {
			continue
		}
		patches = append(patches, editPatch{addr: addr, antes: antes, despues: despues})
	}
	if len(patches) == 0 {
		return 0
	}
	g.lastRoundOpts = opts
	g.lastEditOp = lastEditAction{Kind: "round", RoundLimit: opts}
	g.registrarEdicionPatches(patches, fmt.Sprintf("Round/Limit %s (%d)", c.Nombre, len(patches)))
	g.dirty = true
	g.sincronizarValorCeldaSeleccionada()
	if g.canvas != 0 {
		fnInvalidateRect.Call(uintptr(g.canvas), 0, 0)
	}
	g.actualizarTituloYEstado(fmt.Sprintf(tr("st_rl_applied", "Redondeo/Límite aplicado a %s (%d celdas)"), c.Nombre, len(patches)))
	return len(patches)
}

// aplicarSeleccionCondicional selecciona o deselecciona celdas según la condición dada.
func (g *guiAppState) aplicarSeleccionCondicional(condOp int, condVal float64, deselect bool) int {
	grid, origGrid, _, _, _, _, _, ok := g.leerMatrizMapaActivo()
	if !ok {
		return 0
	}
	mask := make(map[[2]int]bool)
	if deselect {
		// Partir de la selección actual y quitar coincidencias
		for _, rc := range g.celdasSeleccionadas2D() {
			r, col := rc[0], rc[1]
			if r >= 0 && r < len(grid) && col >= 0 && col < len(grid[r]) {
				if !evaluarCondicionCelda(grid[r][col], origGrid[r][col], condOp, condVal) {
					mask[rc] = true
				}
			}
		}
	} else {
		// Buscar coincidencias en todo el mapa
		for r := range grid {
			for col := range grid[r] {
				if evaluarCondicionCelda(grid[r][col], origGrid[r][col], condOp, condVal) {
					mask[[2]int{r, col}] = true
				}
			}
		}
	}
	g.selMask = mask
	for rc := range mask {
		g.selRow, g.selCol = rc[0], rc[1]
		g.selRowStart, g.selColStart = rc[0], rc[1]
		break
	}
	g.sincronizarValorCeldaSeleccionada()
	if g.canvas != 0 {
		fnInvalidateRect.Call(uintptr(g.canvas), 0, 0)
	}
	g.actualizarTituloYEstado(fmt.Sprintf(tr("st_cond_sel", "Selección actualizada: %d celda(s) seleccionadas"), len(mask)))
	return len(mask)
}

// seleccionarRapido2D implementa atajos de selección estilo WinOLS 5 (fila, columna, modificados, deselección).
func (g *guiAppState) seleccionarRapido2D(mode string) int {
	grid, origGrid, _, _, _, _, _, ok := g.leerMatrizMapaActivo()
	if !ok {
		return 0
	}
	rows := len(grid)
	cols := len(grid[0])
	switch mode {
	case "row":
		g.limpiarMascaraSeleccion()
		g.selRowStart = g.selRow
		g.selColStart = 0
		g.selCol = cols - 1
		g.sincronizarValorCeldaSeleccionada()
		if g.canvas != 0 {
			fnInvalidateRect.Call(uintptr(g.canvas), 0, 0)
		}
		g.actualizarTituloYEstado(fmt.Sprintf(tr("st_cond_sel", "Selección actualizada: %d celda(s) seleccionadas"), cols))
		return cols
	case "col":
		g.limpiarMascaraSeleccion()
		g.selColStart = g.selCol
		g.selRowStart = 0
		g.selRow = rows - 1
		g.sincronizarValorCeldaSeleccionada()
		if g.canvas != 0 {
			fnInvalidateRect.Call(uintptr(g.canvas), 0, 0)
		}
		g.actualizarTituloYEstado(fmt.Sprintf(tr("st_cond_sel", "Selección actualizada: %d celda(s) seleccionadas"), rows))
		return rows
	case "modified":
		return g.aplicarSeleccionCondicional(rlCondMod, 0, false)
	case "desel_unchanged":
		mask := make(map[[2]int]bool)
		for _, rc := range g.celdasSeleccionadas2D() {
			r, c := rc[0], rc[1]
			if r < rows && c < cols && math.Abs(grid[r][c]-origGrid[r][c]) > 1e-9 {
				mask[rc] = true
			}
		}
		g.selMask = mask
	case "desel_pos":
		mask := make(map[[2]int]bool)
		for _, rc := range g.celdasSeleccionadas2D() {
			r, c := rc[0], rc[1]
			if r < rows && c < cols && grid[r][c]-origGrid[r][c] <= 1e-9 {
				mask[rc] = true
			}
		}
		g.selMask = mask
	case "desel_neg":
		mask := make(map[[2]int]bool)
		for _, rc := range g.celdasSeleccionadas2D() {
			r, c := rc[0], rc[1]
			if r < rows && c < cols && grid[r][c]-origGrid[r][c] >= -1e-9 {
				mask[rc] = true
			}
		}
		g.selMask = mask
	}
	g.sincronizarValorCeldaSeleccionada()
	if g.canvas != 0 {
		fnInvalidateRect.Call(uintptr(g.canvas), 0, 0)
	}
	g.actualizarTituloYEstado(fmt.Sprintf(tr("st_cond_sel", "Selección actualizada: %d celda(s) seleccionadas"), len(g.selMask)))
	return len(g.selMask)
}

// repetirUltimaOperacion ejecuta de nuevo la última operación de edición sobre la selección actual (F9).
func (g *guiAppState) repetirUltimaOperacion() bool {
	op := g.lastEditOp
	if op.Kind == "" {
		g.actualizarTituloYEstado(tr("st_no_last_op", "No hay edición previa para repetir (F9)"))
		return false
	}
	switch op.Kind {
	case "expr":
		g.aplicarValorEditadoTexto(op.Expr)
		return true
	case "ramp":
		return g.aplicarRampaProgresiva(op.RampStart, op.RampEnd, op.RampMode)
	case "delta":
		g.aplicarDeltaEntero(op.Delta)
		return true
	case "pct":
		g.aplicarAjustePct(op.Pct)
		return true
	case "smooth":
		return g.aplicarSuavizadoConOpciones(op.Smooth) > 0
	case "interp":
		return g.aplicarInterpolacionConOpciones(op.Interp) > 0
	case "round":
		return g.aplicarRedondeoLimiteConOpciones(op.RoundLimit) > 0
	}
	return false
}

// --- Utilidades comunes para diálogos oscuros Win32 (Etapa 4A) ---

func drawDialogButton(dis *drawItemStruct, font syscall.Handle, active, primary bool) {
	th := currentTheme()
	rc := dis.rcItem
	bg := th.Surface
	bd := th.Border
	tx := th.Text
	if primary {
		bg = blendRGB(th.Surface, th.Accent, 0.35)
		bd = th.Accent
		tx = rgbColor{0xFF, 0xFF, 0xFF}
	} else if active {
		bg = blendRGB(th.Surface, th.Accent, 0.25)
		bd = th.Accent
	}
	if (dis.itemState & gODSSelected) != 0 {
		bg = blendRGB(bg, th.Accent, 0.30)
	}
	fillSolidRect(dis.hDC, rc.Left, rc.Top, rc.Right, rc.Bottom, bg.r, bg.g, bg.b)
	frameSolidRect(dis.hDC, rc.Left, rc.Top, rc.Right, rc.Bottom, bd.r, bd.g, bd.b)
	drawTextAt(dis.hDC, font, getCtrlText(dis.hwndItem), rc.Left+4, rc.Top, rc.Right-4, rc.Bottom, tx.r, tx.g, tx.b, gDTCenter|gDTVCenter|gDTSingleLine)
}

func drawDialogCheckbox(dis *drawItemStruct, font syscall.Handle, checked bool) {
	th := currentTheme()
	rc := dis.rcItem
	fillSolidRect(dis.hDC, rc.Left, rc.Top, rc.Right, rc.Bottom, th.Bg.r, th.Bg.g, th.Bg.b)
	cy := (rc.Top + rc.Bottom) / 2
	bx1, by1 := rc.Left+2, cy-7
	bx2, by2 := bx1+14, cy+7
	if checked {
		fillSolidRect(dis.hDC, bx1, by1, bx2, by2, th.Accent.r, th.Accent.g, th.Accent.b)
		drawTextAt(dis.hDC, font, "✓", bx1, by1-1, bx2, by2+1, 0x10, 0x12, 0x18, gDTCenter|gDTVCenter|gDTSingleLine)
	} else {
		fillSolidRect(dis.hDC, bx1, by1, bx2, by2, th.Surface.r, th.Surface.g, th.Surface.b)
		frameSolidRect(dis.hDC, bx1, by1, bx2, by2, th.Border.r, th.Border.g, th.Border.b)
	}
	drawTextAt(dis.hDC, font, getCtrlText(dis.hwndItem), bx2+8, rc.Top, rc.Right-2, rc.Bottom, th.Text.r, th.Text.g, th.Text.b, gDTLeft|gDTVCenter|gDTSingleLine)
}

func centerDialogPos(parent syscall.Handle, w, h int32) (int32, int32) {
	var pr gRect
	if parent != 0 {
		fnGetWindowRect.Call(uintptr(parent), uintptr(unsafe.Pointer(&pr)))
		return pr.Left + (pr.Right-pr.Left-w)/2, pr.Top + (pr.Bottom-pr.Top-h)/2
	}
	sw, _, _ := fnGetSystemMetrics.Call(gSMCXScreen)
	sh, _, _ := fnGetSystemMetrics.Call(gSMCYScreen)
	return (int32(sw) - w) / 2, (int32(sh) - h) / 2
}

func mkDlgCtrl(parent, hInst syscall.Handle, cls, txt string, style uint32, x, y, w, h int32, id uintptr, font syscall.Handle) syscall.Handle {
	hw, _, _ := fnCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(utf16Ptr(cls))),
		uintptr(unsafe.Pointer(utf16Ptr(txt))),
		uintptr(style),
		uintptr(x), uintptr(y), uintptr(w), uintptr(h),
		uintptr(parent), id, uintptr(hInst), 0,
	)
	if hw != 0 && font != 0 {
		fnSendMessageW.Call(hw, gWMSetFont, uintptr(font), 1)
	}
	return syscall.Handle(hw)
}

// --- 1. Diálogo Oscuro Suavizar (G-P0-2) ---

type smoothDlgState struct {
	parent      *guiAppState
	hwnd        syscall.Handle
	edtStr      syscall.Handle
	chkAxes     syscall.Handle
	lblPreview  syscall.Handle
	useAxes     bool
	accepted    bool
	done        bool
	opts        smoothOptions
	grid        [][]float64
	ax, ay      []float64
	sel         [][2]int
	decimals    int
}

var (
	smoothDlgOnce sync.Once
	activeSmDlg   *smoothDlgState
)

func (g *guiAppState) abrirDialogoSuavizar() {
	grid, _, ax, ay, _, cm, usePhys, ok := g.leerMatrizMapaActivo()
	if !ok {
		g.actualizarTituloYEstado(tr("st_select_char", "Select a characteristic with definition and binary loaded."))
		return
	}
	sel := g.celdasSeleccionadas2D()
	if len(sel) == 0 {
		return
	}
	smoothDlgOnce.Do(func() {
		hCur, _, _ := fnLoadCursorW.Call(0, gIDCArrow)
		wc := gWndClassExW{
			cbSize:        uint32(unsafe.Sizeof(gWndClassExW{})),
			style:         0x0003,
			lpfnWndProc:   syscall.NewCallback(smoothDlgWndProc),
			hInstance:     g.hInst,
			hCursor:       syscall.Handle(hCur),
			lpszClassName: utf16Ptr("BinolsSmoothDlgClass"),
		}
		fnRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
	})

	opts := g.lastSmoothOpts
	if opts.StrengthPct <= 0 {
		opts.StrengthPct = 25
		opts.UseAxisWeights = true
	}
	dec := 0
	if usePhys && cm != nil {
		dec = cm.Decimales()
	}
	st := &smoothDlgState{
		parent:   g,
		useAxes:  opts.UseAxisWeights,
		opts:     opts,
		grid:     grid,
		ax:       ax,
		ay:       ay,
		sel:      sel,
		decimals: dec,
	}
	activeSmDlg = st
	defer func() { activeSmDlg = nil }()

	const dlgStyle = uint32(0x00C80000 | 0x00080000 | 0x10000000) // WS_CAPTION | WS_SYSMENU | WS_VISIBLE
	dw, dh := ajustarTamanoVentanaCliente(416, 194, dlgStyle, 0)
	dx, dy := centrarVentanaSobrePadre(g.hwnd, dw, dh)
	hw, _, _ := fnCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(utf16Ptr("BinolsSmoothDlgClass"))),
		uintptr(unsafe.Pointer(utf16Ptr(tr("smooth_dlg_title", "Suavizar selección")))),
		uintptr(dlgStyle),
		uintptr(dx), uintptr(dy), uintptr(dw), uintptr(dh),
		uintptr(g.hwnd), 0, uintptr(g.hInst), 0,
	)
	if hw == 0 {
		return
	}
	st.hwnd = syscall.Handle(hw)
	activarBarraTituloOscura(st.hwnd)
	hBigS, hSmS := crearIconosPikachu()
	aplicarIconoVentanaPikachu(st.hwnd, hBigS, hSmS)
	fnEnableWindow.Call(uintptr(g.hwnd), 0)
	defer func() {
		fnEnableWindow.Call(uintptr(g.hwnd), 1)
		fnSetFocus.Call(uintptr(g.hwnd))
	}()

	btnSt := uint32(gWSChild | gWSVisible | gWSTabStop | gBSOwnerDraw)
	lblSt := uint32(gWSChild | gWSVisible | gSSLeft | gSSNoPrefix)
	edtSt := uint32(gWSChild | gWSVisible | gWSTabStop | gWSBorder | gESAutoHScroll)

	mkDlgCtrl(st.hwnd, g.hInst, "STATIC", tr("smooth_strength_lbl", "Fuerza (%):"), lblSt, 16, 20, 120, 22, 0, g.fontUI)
	st.edtStr = mkDlgCtrl(st.hwnd, g.hInst, "EDIT", fmt.Sprintf("%.0f", opts.StrengthPct), edtSt, 140, 16, 76, 26, idSmEdtStr, g.fontMono)
	mkDlgCtrl(st.hwnd, g.hInst, "BUTTON", "10%", btnSt, 224, 16, 40, 26, idSmP10, g.fontUI)
	mkDlgCtrl(st.hwnd, g.hInst, "BUTTON", "25%", btnSt, 268, 16, 40, 26, idSmP25, g.fontUI)
	mkDlgCtrl(st.hwnd, g.hInst, "BUTTON", "50%", btnSt, 312, 16, 40, 26, idSmP50, g.fontUI)
	mkDlgCtrl(st.hwnd, g.hInst, "BUTTON", "100%", btnSt, 356, 16, 44, 26, idSmP100, g.fontUI)

	st.chkAxes = mkDlgCtrl(st.hwnd, g.hInst, "BUTTON", tr("smooth_use_axes", "Ponderar por valores de ejes X/Y"), btnSt, 16, 56, 380, 26, idSmChkAxes, g.fontUI)
	st.lblPreview = mkDlgCtrl(st.hwnd, g.hInst, "STATIC", "", lblSt, 16, 94, 380, 24, 0, g.fontMono)

	mkDlgCtrl(st.hwnd, g.hInst, "BUTTON", tr("apply", "Aplicar"), btnSt, 208, 148, 92, 30, idSmOk, g.fontUI)
	mkDlgCtrl(st.hwnd, g.hInst, "BUTTON", tr("cancel", "Cancelar"), btnSt, 308, 148, 92, 30, idSmCancel, g.fontUI)

	st.actualizarPreview()
	fnSetFocus.Call(uintptr(st.edtStr))

	var m gMsg
	for !st.done {
		r, _, _ := fnGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if r == 0 || int32(r) == -1 {
			break
		}
		if m.message == gWMKeyDown {
			if m.wParam == gVKEscape {
				st.done = true
				fnDestroyWindow.Call(uintptr(st.hwnd))
				continue
			} else if m.wParam == gVKReturn {
				st.leerCampos()
				st.accepted = true
				st.done = true
				fnDestroyWindow.Call(uintptr(st.hwnd))
				continue
			}
		}
		fnTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		fnDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
	if st.accepted {
		g.aplicarSuavizadoConOpciones(st.opts)
	}
}

func (st *smoothDlgState) leerCampos() {
	s := strings.TrimSpace(strings.ReplaceAll(getCtrlText(st.edtStr), ",", "."))
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || v <= 0 {
		v = 25
	}
	if v > 100 {
		v = 100
	}
	st.opts.StrengthPct = v
	st.opts.UseAxisWeights = st.useAxes
}

func (st *smoothDlgState) actualizarPreview() {
	st.leerCampos()
	_, maxD := computarSuavizado2D(st.grid, st.ax, st.ay, st.sel, st.opts)
	dTxt := fmt.Sprintf("%.*f", st.decimals, maxD)
	setCtrlText(st.lblPreview, fmt.Sprintf(tr("smooth_preview_fmt", "Vista previa: %d celda(s) | Δ máx = %s"), len(st.sel), dTxt))
}

func smoothDlgWndProc(hwnd syscall.Handle, msg uint32, wParam, lParam uintptr) uintptr {
	st := activeSmDlg
	switch msg {
	case gWMPaint:
		var ps gPaintStruct
		hdc, _, _ := fnBeginPaint.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&ps)))
		if hdc != 0 {
			var rc gRect
			fnGetClientRect.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&rc)))
			th := currentTheme()
			fillSolidRect(syscall.Handle(hdc), 0, 0, rc.Right, rc.Bottom, th.Bg.r, th.Bg.g, th.Bg.b)
			fnEndPaint.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&ps)))
			return 0
		}
	case gWMCtlColorStatic:
		if st != nil && st.parent != nil {
			th := currentTheme()
			fnSetTextColor.Call(wParam, gRGB(th.Text.r, th.Text.g, th.Text.b))
			fnSetBkColor.Call(wParam, gRGB(th.Bg.r, th.Bg.g, th.Bg.b))
			return uintptr(st.parent.brushBg)
		}
	case gWMCtlColorEdit:
		if st != nil && st.parent != nil {
			th := currentTheme()
			edBg := darkenRGB(th.Bg, 0.12)
			fnSetTextColor.Call(wParam, gRGB(th.Text.r, th.Text.g, th.Text.b))
			fnSetBkColor.Call(wParam, gRGB(edBg.r, edBg.g, edBg.b))
			return uintptr(st.parent.brushEditor)
		}
	case gWMDrawItem:
		if st != nil && st.parent != nil && lParam != 0 {
			dis := (*drawItemStruct)(ptrFromLParam(lParam))
			if dis.ctlID == idSmChkAxes {
				drawDialogCheckbox(dis, st.parent.fontUI, st.useAxes)
			} else {
				drawDialogButton(dis, st.parent.fontUI, false, dis.ctlID == idSmOk)
			}
			return 1
		}
	case gWMCommand:
		if st != nil {
			id := uint32(wParam & 0xFFFF)
			code := uint32((wParam >> 16) & 0xFFFF)
			switch id {
			case idSmEdtStr:
				if code == 0x0300 { // EN_CHANGE
					st.actualizarPreview()
				}
				return 0
			case idSmP10:
				setCtrlText(st.edtStr, "10")
				st.actualizarPreview()
				return 0
			case idSmP25:
				setCtrlText(st.edtStr, "25")
				st.actualizarPreview()
				return 0
			case idSmP50:
				setCtrlText(st.edtStr, "50")
				st.actualizarPreview()
				return 0
			case idSmP100:
				setCtrlText(st.edtStr, "100")
				st.actualizarPreview()
				return 0
			case idSmChkAxes:
				st.useAxes = !st.useAxes
				fnInvalidateRect.Call(uintptr(st.chkAxes), 0, 1)
				st.actualizarPreview()
				return 0
			case idSmOk:
				st.leerCampos()
				st.accepted = true
				st.done = true
				fnDestroyWindow.Call(uintptr(hwnd))
				return 0
			case idSmCancel:
				st.done = true
				fnDestroyWindow.Call(uintptr(hwnd))
				return 0
			}
		}
	case gWMClose:
		if st != nil {
			st.done = true
		}
		fnDestroyWindow.Call(uintptr(hwnd))
		return 0
	}
	r, _, _ := fnDefWindowProcW.Call(uintptr(hwnd), uintptr(msg), wParam, lParam)
	return r
}

// --- 2. Diálogo Oscuro Interpolar (G-P0-3) ---

type interpDlgState struct {
	parent     *guiAppState
	hwnd       syscall.Handle
	edtBlend   syscall.Handle
	btnMLin    syscall.Handle
	btnMCub    syscall.Handle
	btnMCor    syscall.Handle
	btnDHor    syscall.Handle
	btnDVer    syscall.Handle
	btnD4S     syscall.Handle
	chkAxes    syscall.Handle
	chkExtrap  syscall.Handle
	lblWarn    syscall.Handle
	lblPreview syscall.Handle
	opts       interpOptions
	usedExtrap bool
	accepted   bool
	done       bool
	grid       [][]float64
	ax, ay     []float64
	r0, c0     int
	r1, c1     int
	decimals   int
}

var (
	interpDlgOnce sync.Once
	activeInDlg   *interpDlgState
)

func (g *guiAppState) abrirDialogoInterpolar() {
	r0, c0, r1, c1, isRect := g.seleccionEsRectangular()
	if !isRect {
		mostrarDialogoOscuro(g.hwnd, tr("interp_dlg_title", "Interpolar selección"), tr("interp_dlg_title", "Interpolar selección"),
			tr("interp_rect_err", "Interpolar exige una selección rectangular (mínimo 2 celdas)."), true, false)
		return
	}
	grid, _, ax, ay, _, cm, usePhys, ok := g.leerMatrizMapaActivo()
	if !ok {
		g.actualizarTituloYEstado(tr("st_select_char", "Select a characteristic with definition and binary loaded."))
		return
	}

	interpDlgOnce.Do(func() {
		hCur, _, _ := fnLoadCursorW.Call(0, gIDCArrow)
		wc := gWndClassExW{
			cbSize:        uint32(unsafe.Sizeof(gWndClassExW{})),
			style:         0x0003,
			lpfnWndProc:   syscall.NewCallback(interpDlgWndProc),
			hInstance:     g.hInst,
			hCursor:       syscall.Handle(hCur),
			lpszClassName: utf16Ptr("BinolsInterpDlgClass"),
		}
		fnRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
	})

	opts := g.lastInterpOpts
	if opts.BlendPct <= 0 {
		opts.BlendPct = 100
		opts.Method = interpMethodLinear
		opts.Direction = interpDir4Sides
		opts.UseAxisWeights = true
	}
	dec := 0
	if usePhys && cm != nil {
		dec = cm.Decimales()
	}
	st := &interpDlgState{
		parent:   g,
		opts:     opts,
		grid:     grid,
		ax:       ax,
		ay:       ay,
		r0:       r0,
		c0:       c0,
		r1:       r1,
		c1:       c1,
		decimals: dec,
	}
	activeInDlg = st
	defer func() { activeInDlg = nil }()

	const dlgStyle = uint32(0x00C80000 | 0x00080000 | 0x10000000)
	dw, dh := ajustarTamanoVentanaCliente(664, 352, dlgStyle, 0)
	dx, dy := centrarVentanaSobrePadre(g.hwnd, dw, dh)
	hw, _, _ := fnCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(utf16Ptr("BinolsInterpDlgClass"))),
		uintptr(unsafe.Pointer(utf16Ptr(tr("interp_dlg_title", "Interpolar selección")))),
		uintptr(dlgStyle),
		uintptr(dx), uintptr(dy), uintptr(dw), uintptr(dh),
		uintptr(g.hwnd), 0, uintptr(g.hInst), 0,
	)
	if hw == 0 {
		return
	}
	st.hwnd = syscall.Handle(hw)
	activarBarraTituloOscura(st.hwnd)
	hBigI, hSmI := crearIconosPikachu()
	aplicarIconoVentanaPikachu(st.hwnd, hBigI, hSmI)
	fnEnableWindow.Call(uintptr(g.hwnd), 0)
	defer func() {
		fnEnableWindow.Call(uintptr(g.hwnd), 1)
		fnSetFocus.Call(uintptr(g.hwnd))
	}()

	btnSt := uint32(gWSChild | gWSVisible | gWSTabStop | gBSOwnerDraw)
	lblSt := uint32(gWSChild | gWSVisible | gSSLeft | gSSNoPrefix)
	edtSt := uint32(gWSChild | gWSVisible | gWSTabStop | gWSBorder | gESAutoHScroll)

	mkDlgCtrl(st.hwnd, g.hInst, "STATIC", tr("interp_blend_lbl", "Mezcla (0-100%):"), lblSt, 16, 20, 158, 22, 0, g.fontUI)
	st.edtBlend = mkDlgCtrl(st.hwnd, g.hInst, "EDIT", fmt.Sprintf("%.0f", opts.BlendPct), edtSt, 180, 16, 76, 26, idInEdtBlend, g.fontMono)
	mkDlgCtrl(st.hwnd, g.hInst, "BUTTON", "25%", btnSt, 264, 16, 62, 26, idInB25, g.fontUI)
	mkDlgCtrl(st.hwnd, g.hInst, "BUTTON", "50%", btnSt, 332, 16, 62, 26, idInB50, g.fontUI)
	mkDlgCtrl(st.hwnd, g.hInst, "BUTTON", "75%", btnSt, 400, 16, 62, 26, idInB75, g.fontUI)
	mkDlgCtrl(st.hwnd, g.hInst, "BUTTON", "100%", btnSt, 468, 16, 72, 26, idInB100, g.fontUI)

	mkDlgCtrl(st.hwnd, g.hInst, "STATIC", tr("interp_method_lbl", "Método:"), lblSt, 16, 58, 140, 22, 0, g.fontUI)
	st.btnMLin = mkDlgCtrl(st.hwnd, g.hInst, "BUTTON", tr("interp_m_linear", "Lineal (adyacente)"), btnSt, 16, 82, 204, 28, idInMLinear, g.fontUI)
	st.btnMCub = mkDlgCtrl(st.hwnd, g.hInst, "BUTTON", tr("interp_m_cubic", "Cúbica (2 adyacentes)"), btnSt, 226, 82, 206, 28, idInMCubic, g.fontUI)
	st.btnMCor = mkDlgCtrl(st.hwnd, g.hInst, "BUTTON", tr("interp_m_corners", "4 esquinas de selección"), btnSt, 438, 82, 210, 28, idInMCorners, g.fontUI)

	mkDlgCtrl(st.hwnd, g.hInst, "STATIC", tr("interp_dir_lbl", "Dirección:"), lblSt, 16, 120, 140, 22, 0, g.fontUI)
	st.btnDHor = mkDlgCtrl(st.hwnd, g.hInst, "BUTTON", tr("interp_d_horiz", "Izquierda + Derecha"), btnSt, 16, 144, 204, 28, idInDHoriz, g.fontUI)
	st.btnDVer = mkDlgCtrl(st.hwnd, g.hInst, "BUTTON", tr("interp_d_vert", "Arriba + Abajo"), btnSt, 226, 144, 206, 28, idInDVert, g.fontUI)
	st.btnD4S = mkDlgCtrl(st.hwnd, g.hInst, "BUTTON", tr("interp_d_4sides", "Los 4 lados"), btnSt, 438, 144, 210, 28, idInD4Sides, g.fontUI)

	st.chkAxes = mkDlgCtrl(st.hwnd, g.hInst, "BUTTON", tr("interp_use_axes", "Usar valores de ejes X/Y (lineal/esquinas)"), btnSt, 16, 184, 620, 26, idInChkAxes, g.fontUI)
	st.chkExtrap = mkDlgCtrl(st.hwnd, g.hInst, "BUTTON", tr("interp_allow_extrap", "Permitir extrapolación"), btnSt, 16, 214, 620, 26, idInChkExtrap, g.fontUI)

	st.lblWarn = mkDlgCtrl(st.hwnd, g.hInst, "STATIC", "", lblSt, 16, 246, 620, 20, 0, g.fontUI)
	st.lblPreview = mkDlgCtrl(st.hwnd, g.hInst, "STATIC", "", lblSt, 16, 270, 620, 22, 0, g.fontMono)

	mkDlgCtrl(st.hwnd, g.hInst, "BUTTON", tr("apply", "Aplicar"), btnSt, 436, 306, 102, 30, idInOk, g.fontUI)
	mkDlgCtrl(st.hwnd, g.hInst, "BUTTON", tr("cancel", "Cancelar"), btnSt, 546, 306, 102, 30, idInCancel, g.fontUI)

	st.actualizarPreview()
	fnSetFocus.Call(uintptr(st.edtBlend))

	var m gMsg
	for !st.done {
		r, _, _ := fnGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if r == 0 || int32(r) == -1 {
			break
		}
		if m.message == gWMKeyDown {
			if m.wParam == gVKEscape {
				st.done = true
				fnDestroyWindow.Call(uintptr(st.hwnd))
				continue
			} else if m.wParam == gVKReturn {
				st.leerCampos()
				st.accepted = true
				st.done = true
				fnDestroyWindow.Call(uintptr(st.hwnd))
				continue
			}
		}
		fnTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		fnDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
	if st.accepted {
		g.aplicarInterpolacionConOpciones(st.opts)
	}
}

func (st *interpDlgState) leerCampos() {
	s := strings.TrimSpace(strings.ReplaceAll(getCtrlText(st.edtBlend), ",", "."))
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || v < 0 {
		v = 100
	}
	if v > 100 {
		v = 100
	}
	st.opts.BlendPct = v
}

func (st *interpDlgState) actualizarPreview() {
	st.leerCampos()
	_, maxD, usedExtrap, err := computarInterpolacion2D(st.grid, st.ax, st.ay, st.r0, st.c0, st.r1, st.c1, st.opts)
	st.usedExtrap = usedExtrap
	if err != nil {
		setCtrlText(st.lblPreview, tr("interp_rect_err", "Interpolar exige una selección rectangular (mínimo 2 celdas)."))
		setCtrlText(st.lblWarn, "")
		return
	}
	cnt := (st.r1 - st.r0 + 1) * (st.c1 - st.c0 + 1)
	dTxt := fmt.Sprintf("%.*f", st.decimals, maxD)
	setCtrlText(st.lblPreview, fmt.Sprintf(tr("interp_preview_fmt", "Vista previa: %d celda(s) | Δ máx = %s"), cnt, dTxt))
	if usedExtrap {
		setCtrlText(st.lblWarn, tr("interp_extrap_warn", "Aviso: se utilizó extrapolación en este cálculo"))
	} else {
		setCtrlText(st.lblWarn, "")
	}
	fnInvalidateRect.Call(uintptr(st.hwnd), 0, 1)
}

func interpDlgWndProc(hwnd syscall.Handle, msg uint32, wParam, lParam uintptr) uintptr {
	st := activeInDlg
	switch msg {
	case gWMPaint:
		var ps gPaintStruct
		hdc, _, _ := fnBeginPaint.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&ps)))
		if hdc != 0 {
			var rc gRect
			fnGetClientRect.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&rc)))
			th := currentTheme()
			fillSolidRect(syscall.Handle(hdc), 0, 0, rc.Right, rc.Bottom, th.Bg.r, th.Bg.g, th.Bg.b)
			fnEndPaint.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&ps)))
			return 0
		}
	case gWMCtlColorStatic:
		if st != nil && st.parent != nil {
			th := currentTheme()
			if syscall.Handle(lParam) == st.lblWarn && st.usedExtrap {
				wCol := th.Warning()
				fnSetTextColor.Call(wParam, gRGB(wCol.r, wCol.g, wCol.b))
			} else {
				fnSetTextColor.Call(wParam, gRGB(th.Text.r, th.Text.g, th.Text.b))
			}
			fnSetBkColor.Call(wParam, gRGB(th.Bg.r, th.Bg.g, th.Bg.b))
			return uintptr(st.parent.brushBg)
		}
	case gWMCtlColorEdit:
		if st != nil && st.parent != nil {
			th := currentTheme()
			edBg := darkenRGB(th.Bg, 0.12)
			fnSetTextColor.Call(wParam, gRGB(th.Text.r, th.Text.g, th.Text.b))
			fnSetBkColor.Call(wParam, gRGB(edBg.r, edBg.g, edBg.b))
			return uintptr(st.parent.brushEditor)
		}
	case gWMDrawItem:
		if st != nil && st.parent != nil && lParam != 0 {
			dis := (*drawItemStruct)(ptrFromLParam(lParam))
			switch dis.ctlID {
			case idInChkAxes:
				drawDialogCheckbox(dis, st.parent.fontUI, st.opts.UseAxisWeights)
			case idInChkExtrap:
				drawDialogCheckbox(dis, st.parent.fontUI, st.opts.AllowExtrapolation)
			case idInMLinear:
				drawDialogButton(dis, st.parent.fontUI, st.opts.Method == interpMethodLinear, false)
			case idInMCubic:
				drawDialogButton(dis, st.parent.fontUI, st.opts.Method == interpMethodCubic, false)
			case idInMCorners:
				drawDialogButton(dis, st.parent.fontUI, st.opts.Method == interpMethodCorners, false)
			case idInDHoriz:
				drawDialogButton(dis, st.parent.fontUI, st.opts.Direction == interpDirHoriz, false)
			case idInDVert:
				drawDialogButton(dis, st.parent.fontUI, st.opts.Direction == interpDirVert, false)
			case idInD4Sides:
				drawDialogButton(dis, st.parent.fontUI, st.opts.Direction == interpDir4Sides, false)
			default:
				drawDialogButton(dis, st.parent.fontUI, false, dis.ctlID == idInOk)
			}
			return 1
		}
	case gWMCommand:
		if st != nil {
			id := uint32(wParam & 0xFFFF)
			code := uint32((wParam >> 16) & 0xFFFF)
			switch id {
			case idInEdtBlend:
				if code == 0x0300 {
					st.actualizarPreview()
				}
				return 0
			case idInB25:
				setCtrlText(st.edtBlend, "25")
				st.actualizarPreview()
				return 0
			case idInB50:
				setCtrlText(st.edtBlend, "50")
				st.actualizarPreview()
				return 0
			case idInB75:
				setCtrlText(st.edtBlend, "75")
				st.actualizarPreview()
				return 0
			case idInB100:
				setCtrlText(st.edtBlend, "100")
				st.actualizarPreview()
				return 0
			case idInMLinear:
				st.opts.Method = interpMethodLinear
				st.actualizarPreview()
				return 0
			case idInMCubic:
				st.opts.Method = interpMethodCubic
				st.actualizarPreview()
				return 0
			case idInMCorners:
				st.opts.Method = interpMethodCorners
				st.actualizarPreview()
				return 0
			case idInDHoriz:
				st.opts.Direction = interpDirHoriz
				st.actualizarPreview()
				return 0
			case idInDVert:
				st.opts.Direction = interpDirVert
				st.actualizarPreview()
				return 0
			case idInD4Sides:
				st.opts.Direction = interpDir4Sides
				st.actualizarPreview()
				return 0
			case idInChkAxes:
				st.opts.UseAxisWeights = !st.opts.UseAxisWeights
				st.actualizarPreview()
				return 0
			case idInChkExtrap:
				st.opts.AllowExtrapolation = !st.opts.AllowExtrapolation
				st.actualizarPreview()
				return 0
			case idInOk:
				st.leerCampos()
				st.accepted = true
				st.done = true
				fnDestroyWindow.Call(uintptr(hwnd))
				return 0
			case idInCancel:
				st.done = true
				fnDestroyWindow.Call(uintptr(hwnd))
				return 0
			}
		}
	case gWMClose:
		if st != nil {
			st.done = true
		}
		fnDestroyWindow.Call(uintptr(hwnd))
		return 0
	}
	r, _, _ := fnDefWindowProcW.Call(uintptr(hwnd), uintptr(msg), wParam, lParam)
	return r
}

// --- 3. Diálogo Oscuro Redondear / Limitar + Selección Condicional (Ctrl+Alt+R, G-P0-4) ---

type rlDlgState struct {
	parent    *guiAppState
	hwnd      syscall.Handle
	btnOp     syscall.Handle
	edtDec    syscall.Handle
	edtMin    syscall.Handle
	edtMax    syscall.Handle
	btnCond   syscall.Handle
	edtCond   syscall.Handle
	opts      roundLimitOptions
	accepted  bool
	done      bool
}

var (
	rlDlgOnce   sync.Once
	activeRlDlg *rlDlgState
)

func rlOpLabel(mode int) string {
	switch mode {
	case rlModeFloor:
		return tr("rl_op_floor", "Redondear hacia abajo")
	case rlModeCeil:
		return tr("rl_op_ceil", "Redondear hacia arriba")
	case rlModeStep:
		return tr("rl_op_step", "Redondear a paso / múltiplo")
	case rlModeClampMin:
		return tr("rl_op_clamp_min", "Límite mínimo (Clamp Mín)")
	case rlModeClampMax:
		return tr("rl_op_clamp_max", "Límite máximo (Clamp Máx)")
	case rlModeClampBoth:
		return tr("rl_op_clamp_both", "Limitar rango (Mín .. Máx)")
	default:
		return tr("rl_op_nearest", "Redondear al más cercano")
	}
}

func rlCondLabel(op int) string {
	switch op {
	case rlCondLT:
		return tr("rl_cond_lt", "Valor <")
	case rlCondEQ:
		return tr("rl_cond_eq", "Valor =")
	case rlCondMod:
		return tr("rl_cond_mod", "Modificados vs Original")
	default:
		return tr("rl_cond_gt", "Valor >")
	}
}

func (g *guiAppState) abrirDialogoRedondearLimitar() {
	if g.ecu == nil || g.img == nil || g.selCharIdx < 0 {
		g.actualizarTituloYEstado(tr("st_select_char", "Select a characteristic with definition and binary loaded."))
		return
	}
	rlDlgOnce.Do(func() {
		hCur, _, _ := fnLoadCursorW.Call(0, gIDCArrow)
		wc := gWndClassExW{
			cbSize:        uint32(unsafe.Sizeof(gWndClassExW{})),
			style:         0x0003,
			lpfnWndProc:   syscall.NewCallback(rlDlgWndProc),
			hInstance:     g.hInst,
			hCursor:       syscall.Handle(hCur),
			lpszClassName: utf16Ptr("BinolsRoundLimitDlgClass"),
		}
		fnRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
	})

	opts := g.lastRoundOpts
	if opts.Step == 0 {
		opts.Step = 10
		opts.MaxVal = 1000
	}
	st := &rlDlgState{
		parent: g,
		opts:   opts,
	}
	activeRlDlg = st
	defer func() { activeRlDlg = nil }()

	const dlgStyle = uint32(0x00C80000 | 0x00080000 | 0x10000000)
	dw, dh := ajustarTamanoVentanaCliente(560, 322, dlgStyle, 0)
	dx, dy := centrarVentanaSobrePadre(g.hwnd, dw, dh)
	hw, _, _ := fnCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(utf16Ptr("BinolsRoundLimitDlgClass"))),
		uintptr(unsafe.Pointer(utf16Ptr(tr("rl_dlg_title", "Redondear / Limitar y Selección condicional")))),
		uintptr(dlgStyle),
		uintptr(dx), uintptr(dy), uintptr(dw), uintptr(dh),
		uintptr(g.hwnd), 0, uintptr(g.hInst), 0,
	)
	if hw == 0 {
		return
	}
	st.hwnd = syscall.Handle(hw)
	activarBarraTituloOscura(st.hwnd)
	hBigR, hSmR := crearIconosPikachu()
	aplicarIconoVentanaPikachu(st.hwnd, hBigR, hSmR)
	fnEnableWindow.Call(uintptr(g.hwnd), 0)
	defer func() {
		fnEnableWindow.Call(uintptr(g.hwnd), 1)
		fnSetFocus.Call(uintptr(g.hwnd))
	}()

	btnSt := uint32(gWSChild | gWSVisible | gWSTabStop | gBSOwnerDraw)
	lblSt := uint32(gWSChild | gWSVisible | gSSLeft | gSSNoPrefix)
	edtSt := uint32(gWSChild | gWSVisible | gWSTabStop | gWSBorder | gESAutoHScroll)

	mkDlgCtrl(st.hwnd, g.hInst, "STATIC", tr("rl_op_lbl", "Operación:"), lblSt, 16, 20, 164, 22, 0, g.fontUI)
	st.btnOp = mkDlgCtrl(st.hwnd, g.hInst, "BUTTON", rlOpLabel(opts.Mode)+" ▾", btnSt, 186, 16, 358, 28, idRlBtnOp, g.fontUI)

	mkDlgCtrl(st.hwnd, g.hInst, "STATIC", tr("rl_dec_step_lbl", "Decimales / Paso:"), lblSt, 16, 58, 164, 22, 0, g.fontUI)
	decStr := strconv.Itoa(opts.Decimals)
	if opts.Mode == rlModeStep {
		decStr = strconv.FormatFloat(opts.Step, 'g', 6, 64)
	}
	st.edtDec = mkDlgCtrl(st.hwnd, g.hInst, "EDIT", decStr, edtSt, 186, 54, 130, 26, idRlEdtDec, g.fontMono)

	mkDlgCtrl(st.hwnd, g.hInst, "STATIC", tr("rl_min_lbl", "Mín:"), lblSt, 16, 94, 48, 22, 0, g.fontUI)
	st.edtMin = mkDlgCtrl(st.hwnd, g.hInst, "EDIT", strconv.FormatFloat(opts.MinVal, 'g', 6, 64), edtSt, 70, 90, 190, 26, idRlEdtMin, g.fontMono)
	mkDlgCtrl(st.hwnd, g.hInst, "STATIC", tr("rl_max_lbl", "Máx:"), lblSt, 282, 94, 48, 22, 0, g.fontUI)
	st.edtMax = mkDlgCtrl(st.hwnd, g.hInst, "EDIT", strconv.FormatFloat(opts.MaxVal, 'g', 6, 64), edtSt, 336, 90, 208, 26, idRlEdtMax, g.fontMono)

	mkDlgCtrl(st.hwnd, g.hInst, "STATIC", tr("rl_cond_hdr", "Selección condicional de celdas"), lblSt, 16, 138, 520, 22, 0, g.fontBold)
	mkDlgCtrl(st.hwnd, g.hInst, "STATIC", tr("rl_cond_lbl", "Condición:"), lblSt, 16, 168, 102, 22, 0, g.fontUI)
	st.btnCond = mkDlgCtrl(st.hwnd, g.hInst, "BUTTON", rlCondLabel(opts.CondOp)+" ▾", btnSt, 124, 164, 260, 28, idRlBtnCond, g.fontUI)
	st.edtCond = mkDlgCtrl(st.hwnd, g.hInst, "EDIT", strconv.FormatFloat(opts.CondVal, 'g', 6, 64), edtSt, 392, 164, 152, 26, idRlEdtCond, g.fontMono)

	mkDlgCtrl(st.hwnd, g.hInst, "BUTTON", tr("rl_btn_sel", "Seleccionar coincidencias"), btnSt, 16, 206, 258, 28, idRlBtnSel, g.fontUI)
	mkDlgCtrl(st.hwnd, g.hInst, "BUTTON", tr("rl_btn_desel", "Deseleccionar coincidencias"), btnSt, 284, 206, 260, 28, idRlBtnDesel, g.fontUI)

	mkDlgCtrl(st.hwnd, g.hInst, "BUTTON", tr("rl_btn_apply", "Aplicar valores"), btnSt, 280, 276, 152, 30, idRlApply, g.fontUI)
	mkDlgCtrl(st.hwnd, g.hInst, "BUTTON", tr("cancel", "Cancelar"), btnSt, 440, 276, 104, 30, idRlCancel, g.fontUI)

	var m gMsg
	for !st.done {
		r, _, _ := fnGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if r == 0 || int32(r) == -1 {
			break
		}
		if m.message == gWMKeyDown {
			if m.wParam == gVKEscape {
				st.done = true
				fnDestroyWindow.Call(uintptr(st.hwnd))
				continue
			} else if m.wParam == gVKReturn {
				st.leerCampos()
				st.accepted = true
				st.done = true
				fnDestroyWindow.Call(uintptr(st.hwnd))
				continue
			}
		}
		fnTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		fnDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
	if st.accepted {
		g.aplicarRedondeoLimiteConOpciones(st.opts)
	}
}

func (st *rlDlgState) leerCampos() {
	parseF := func(h syscall.Handle, def float64) float64 {
		s := strings.TrimSpace(strings.ReplaceAll(getCtrlText(h), ",", "."))
		if v, err := strconv.ParseFloat(s, 64); err == nil && !math.IsNaN(v) && !math.IsInf(v, 0) {
			return v
		}
		return def
	}
	vDec := parseF(st.edtDec, 0)
	if st.opts.Mode == rlModeStep {
		if vDec <= 0 {
			vDec = 1
		}
		st.opts.Step = vDec
	} else {
		d := int(math.Round(vDec))
		if d < 0 {
			d = 0
		}
		if d > 6 {
			d = 6
		}
		st.opts.Decimals = d
	}
	st.opts.MinVal = parseF(st.edtMin, 0)
	st.opts.MaxVal = parseF(st.edtMax, 1000)
	st.opts.CondVal = parseF(st.edtCond, 0)
}

func rlDlgWndProc(hwnd syscall.Handle, msg uint32, wParam, lParam uintptr) uintptr {
	st := activeRlDlg
	switch msg {
	case gWMPaint:
		var ps gPaintStruct
		hdc, _, _ := fnBeginPaint.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&ps)))
		if hdc != 0 {
			var rc gRect
			fnGetClientRect.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&rc)))
			th := currentTheme()
			fillSolidRect(syscall.Handle(hdc), 0, 0, rc.Right, rc.Bottom, th.Bg.r, th.Bg.g, th.Bg.b)
			drawLine(syscall.Handle(hdc), 16, 126, rc.Right-16, 126, 1, th.Border.r, th.Border.g, th.Border.b)
			drawLine(syscall.Handle(hdc), 16, 246, rc.Right-16, 246, 1, th.Border.r, th.Border.g, th.Border.b)
			fnEndPaint.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&ps)))
			return 0
		}
	case gWMCtlColorStatic:
		if st != nil && st.parent != nil {
			th := currentTheme()
			fnSetTextColor.Call(wParam, gRGB(th.Text.r, th.Text.g, th.Text.b))
			fnSetBkColor.Call(wParam, gRGB(th.Bg.r, th.Bg.g, th.Bg.b))
			return uintptr(st.parent.brushBg)
		}
	case gWMCtlColorEdit:
		if st != nil && st.parent != nil {
			th := currentTheme()
			edBg := darkenRGB(th.Bg, 0.12)
			fnSetTextColor.Call(wParam, gRGB(th.Text.r, th.Text.g, th.Text.b))
			fnSetBkColor.Call(wParam, gRGB(edBg.r, edBg.g, edBg.b))
			return uintptr(st.parent.brushEditor)
		}
	case gWMDrawItem:
		if st != nil && st.parent != nil && lParam != 0 {
			dis := (*drawItemStruct)(ptrFromLParam(lParam))
			drawDialogButton(dis, st.parent.fontUI, false, dis.ctlID == idRlApply)
			return 1
		}
	case gWMCommand:
		if st != nil {
			id := uint32(wParam & 0xFFFF)
			switch {
			case id == idRlBtnOp:
				items := make([]darkMenuItem, 7)
				for i := 0; i < 7; i++ {
					items[i] = darkMenuItem{id: uintptr(idRlOpBase + i), label: rlOpLabel(i), checked: st.opts.Mode == i}
				}
				st.parent.mostrarPopupOscuroDialogo(hwnd, st.btnOp, idRlBtnOp, items)
				return 0
			case id >= idRlOpBase && id < idRlOpBase+7:
				st.opts.Mode = int(id - idRlOpBase)
				setCtrlText(st.btnOp, rlOpLabel(st.opts.Mode)+" ▾")
				if st.opts.Mode == rlModeStep {
					if st.opts.Step <= 0 {
						st.opts.Step = 10
					}
					setCtrlText(st.edtDec, strconv.FormatFloat(st.opts.Step, 'g', 6, 64))
				} else {
					setCtrlText(st.edtDec, strconv.Itoa(st.opts.Decimals))
				}
				fnInvalidateRect.Call(uintptr(st.btnOp), 0, 1)
				return 0
			case id == idRlBtnCond:
				items := make([]darkMenuItem, 4)
				for i := 0; i < 4; i++ {
					items[i] = darkMenuItem{id: uintptr(idRlCondBase + i), label: rlCondLabel(i), checked: st.opts.CondOp == i}
				}
				st.parent.mostrarPopupOscuroDialogo(hwnd, st.btnCond, idRlBtnCond, items)
				return 0
			case id >= idRlCondBase && id < idRlCondBase+4:
				st.opts.CondOp = int(id - idRlCondBase)
				setCtrlText(st.btnCond, rlCondLabel(st.opts.CondOp)+" ▾")
				fnInvalidateRect.Call(uintptr(st.btnCond), 0, 1)
				return 0
			case id == idRlBtnSel:
				st.leerCampos()
				st.parent.aplicarSeleccionCondicional(st.opts.CondOp, st.opts.CondVal, false)
				return 0
			case id == idRlBtnDesel:
				st.leerCampos()
				st.parent.aplicarSeleccionCondicional(st.opts.CondOp, st.opts.CondVal, true)
				return 0
			case id == idRlApply:
				st.leerCampos()
				st.accepted = true
				st.done = true
				fnDestroyWindow.Call(uintptr(hwnd))
				return 0
			case id == idRlCancel:
				st.done = true
				fnDestroyWindow.Call(uintptr(hwnd))
				return 0
			}
		}
	case gWMClose:
		if st != nil {
			st.done = true
		}
		fnDestroyWindow.Call(uintptr(hwnd))
		return 0
	}
	r, _, _ := fnDefWindowProcW.Call(uintptr(hwnd), uintptr(msg), wParam, lParam)
	return r
}
