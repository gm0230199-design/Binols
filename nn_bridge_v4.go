// Bridge v4-Pro for Binols High-Capacity Neural Engine (144-float dual-branch):
//   - Strictly anonymous 80-float clean tabular/axis/ROM features (strict raw vs physical separation)
//     + 64-float 8x8 normalized 2D spatial grid for the pure-Go 2D mini-CNN
//   - Zero privacy leakage: ZERO raw binary dumps, ZERO VIN/SoftwareID, ZERO map/file names
//   - Cross-save anonymous map deduplication & canonical Zero-Trust axis token sanitizer
//   - Deterministic v4-Pro bootstrap with 50% Modality Dropout (rich + blind surfaces)
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package binols

import (
	"hash/fnv"
	"math"
	"math/rand"
	"sort"
	"strings"

	"binols/neural"
)

// ComputeMapSurface8x8AndRawStats extrae la rejilla espacial 2D 8x8 normalizada [0..1]
// para la mini-CNN del Motor v4-Pro junto con los cuantiles del dominio crudo (min, max, p10, p90).
func ComputeMapSurface8x8AndRawStats(mat [][]float64) (grid [64]float32, rawMin, rawMax, rawP10, rawP90 float64) {
	rows := len(mat)
	if rows == 0 || len(mat[0]) == 0 {
		return grid, 0, 0, 0, 0
	}
	cols := len(mat[0])
	flat := make([]float64, 0, rows*cols)
	minV, maxV := math.Inf(1), math.Inf(-1)
	for r := 0; r < rows; r++ {
		for c := 0; c < len(mat[r]); c++ {
			v := mat[r][c]
			if math.IsNaN(v) || math.IsInf(v, 0) {
				v = 0
			}
			flat = append(flat, v)
			if v < minV {
				minV = v
			}
			if v > maxV {
				maxV = v
			}
		}
	}
	if len(flat) == 0 || math.IsInf(minV, 0) {
		return grid, 0, 0, 0, 0
	}
	sorted := make([]float64, len(flat))
	copy(sorted, flat)
	sort.Float64s(sorted)
	qVal := func(p float64) float64 {
		idx := int(math.Round(p * float64(len(sorted)-1)))
		if idx < 0 {
			idx = 0
		} else if idx >= len(sorted) {
			idx = len(sorted) - 1
		}
		return sorted[idx]
	}
	rawMin, rawMax = minV, maxV
	rawP10, rawP90 = qVal(0.10), qVal(0.90)

	span := maxV - minV
	if span < 1e-9 {
		return grid, rawMin, rawMax, rawP10, rawP90
	}
	invSpan := 1.0 / span

	// Pooling/interpolación a rejilla 8x8: si rows/cols >= 8 promedia bloques; si < 8 interpola bilinealmente.
	for gr := 0; gr < neural.V4SurfaceGrid; gr++ {
		for gc := 0; gc < neural.V4SurfaceGrid; gc++ {
			if rows >= neural.V4SurfaceGrid && cols >= neural.V4SurfaceGrid {
				r0 := gr * rows / neural.V4SurfaceGrid
				r1 := (gr + 1) * rows / neural.V4SurfaceGrid
				if r1 <= r0 {
					r1 = minInt(rows, r0+1)
				}
				c0 := gc * cols / neural.V4SurfaceGrid
				c1 := (gc + 1) * cols / neural.V4SurfaceGrid
				if c1 <= c0 {
					c1 = minInt(cols, c0+1)
				}
				var bSum float64
				bCnt := 0
				for rr := r0; rr < r1 && rr < rows; rr++ {
					for cc := c0; cc < c1 && cc < len(mat[rr]); cc++ {
						bSum += (mat[rr][cc] - minV) * invSpan
						bCnt++
					}
				}
				if bCnt > 0 {
					grid[gr*neural.V4SurfaceGrid+gc] = clamp01(float32(bSum / float64(bCnt)))
				}
			} else {
				sy := 0.0
				if rows > 1 {
					sy = float64(gr) * float64(rows-1) / float64(neural.V4SurfaceGrid-1)
				}
				sx := 0.0
				if cols > 1 {
					sx = float64(gc) * float64(cols-1) / float64(neural.V4SurfaceGrid-1)
				}
				y0 := int(math.Floor(sy))
				y1 := minInt(rows-1, y0+1)
				x0 := int(math.Floor(sx))
				x1 := minInt(cols-1, x0+1)
				wy := sy - float64(y0)
				wx := sx - float64(x0)
				v00 := mat[y0][minInt(x0, len(mat[y0])-1)]
				v01 := mat[y0][minInt(x1, len(mat[y0])-1)]
				v10 := mat[y1][minInt(x0, len(mat[y1])-1)]
				v11 := mat[y1][minInt(x1, len(mat[y1])-1)]
				top := v00*(1-wx) + v01*wx
				bot := v10*(1-wx) + v11*wx
				val := top*(1-wy) + bot*wy
				grid[gr*neural.V4SurfaceGrid+gc] = clamp01(float32((val - minV) * invSpan))
			}
		}
	}
	return grid, rawMin, rawMax, rawP10, rawP90
}

// SynthesizeArchetypeSurface8x8 genera tanto la rejilla espacial 8x8 como el resumen 32-dim v3
// para arquetipos físicos y definiciones sin volcado .bin.
func SynthesizeArchetypeSurface8x8(mapClass, rows, cols int, lo, hi float64, format ValueFormat, hasAxes bool) ([64]float32, [32]float32) {
	if rows <= 0 {
		rows = 1
	}
	if cols <= 0 {
		cols = 16
	}
	if rows > 32 {
		rows = 32
	}
	if cols > 32 {
		cols = 32
	}
	if hi <= lo {
		lo, hi = 0, 1000
	}
	mat := make([][]float64, rows)
	for r := 0; r < rows; r++ {
		mat[r] = make([]float64, cols)
		v := float64(r) / float64(maxInt(1, rows-1))
		for c := 0; c < cols; c++ {
			u := float64(c) / float64(maxInt(1, cols-1))
			var t float64
			switch mapClass {
			case 1:
				t = math.Pow(v, 1.25) * (0.82 + 0.18*math.Sin(u*math.Pi*0.85))
			case 2:
				t = math.Sin(math.Pow(u, 0.75)*math.Pi*0.92)*0.85 + 0.15*v
			case 3:
				t = 0.15 + 0.85*math.Pow(u, 0.8)*math.Pow(v, 0.9)
			case 4:
				t = 0.90 - 0.75*(0.55*u+0.45*v)
			case 5:
				t = math.Pow(u, 0.85) * (0.35 + 0.65*math.Pow(v, 0.75))
			case 6, 9:
				t = 0.10 + 0.65*u + 0.25*v
			case 7:
				t = math.Min(1.0, 0.12+0.95*(0.6*u+0.4*v))
			case 8:
				t = 1.0 - 0.85*math.Pow(u*v, 1.4)
			case 10, 11:
				t = 0.20 + 0.75*v*(1.0-0.35*u)
			case 12:
				if u < 0.6 {
					t = 1.0
				} else {
					t = math.Max(0, 1.0-(u-0.6)*2.5)
				}
			case 13:
				t = 0.85 + 0.15*u
			case 14:
				if (r*cols+c)%5 == 0 {
					t = 0
				} else {
					t = 1
				}
			case 15:
				t = math.Pow(u, 1.1)
			default:
				t = math.Mod(math.Sin(float64(r*37+c*17+7))*43758.5453, 1.0)
				if t < 0 {
					t += 1.0
				}
			}
			if t < 0 {
				t = 0
			} else if t > 1 {
				t = 1
			}
			mat[r][c] = lo + t*(hi-lo)
		}
	}
	g8, _, _, _, _ := ComputeMapSurface8x8AndRawStats(mat)
	s32 := ComputeMapSurfaceStats(mat, format, hasAxes)
	return g8, s32
}

// ExtractMapFeaturesV4 construye el vector canónico v4-Pro de 144 características estrictamente anónimas:
//   - [0..47]  : geometría, formato, ejes X/Y y perfil ECU (coherente ME7/MED9/Simos/PCR)
//   - [48..55] : DOMINIO CRUDO limpio (rawMin/Max/P10/P90, spanRatio, ROMOffset, ejes crudos previos)
//   - [56..63] : DOMINIO FÍSICO estrictamente separado (hasPhys, physMin/Max, log10(factor), A9/Potencial, ejes one-hot)
//   - [64..71] : unidades físicas one-hot
//   - [72..79] : 8 descriptores espaciales escalares invariantes (dx, dy, anisotropía, monoX/Y, curvatura, skew, diversidad)
//   - [80..143]: rejilla espacial 2D 8x8 normalizada [0..1] para la mini-CNN 2D
func ExtractMapFeaturesV4(match WaveformMapMatch, ch *Characteristic, perfil PerfilECU, auto *ResultadoAutoDeteccion, romBytes int) [neural.V4InputDim]float32 {
	var f [neural.V4InputDim]float32

	// Aprovechar los bloques [0..47] y la superficie 32-dim de v3 para cero duplicación de lógica de dominio
	v3 := ExtractMapFeatures(match, ch, perfil, auto, romBytes)
	copy(f[:48], v3[:48])

	rows, cols := match.Filas, match.Cols
	fmtVal := match.Formato
	unit := match.Unidad
	factor := 1.0
	if match.Factor != 0 {
		factor = match.Factor
	}
	if ch != nil {
		if len(ch.Dims) >= 2 && (rows == 0 || cols == 0) {
			rows, cols = ch.Dims[0], ch.Dims[1]
		} else if len(ch.Dims) == 1 && cols == 0 {
			rows, cols = 1, ch.Dims[0]
		}
		if ch.Format != FormatOtro {
			fmtVal = ch.Format
		}
		if unit == "" {
			unit = ch.Unit
		}
	}
	if auto != nil && unit == "" {
		unit = auto.CeldaZUnidad
	}
	hasPhys := strings.TrimSpace(unit) != "" && unit != "-" && !strings.EqualFold(unit, "raw")

	// [48..55] Dominio CRUDO limpio (separado de las unidades físicas)
	rawMin, rawMax, rawP10, rawP90 := match.RawMin, match.RawMax, match.RawP10, match.RawP90
	if !match.HasRawRange {
		// Si no hay stats crudos directos y no es físico, usar Lower/Upper como rango crudo aproximado
		if ch != nil && !hasPhys {
			if ch.Lower != nil {
				rawMin = *ch.Lower
				rawP10 = rawMin
			}
			if ch.Upper != nil {
				rawMax = *ch.Upper
				rawP90 = rawMax
			}
		}
	}
	f[48] = float32(math.Asinh(rawMin) / 10.0)
	f[49] = float32(math.Asinh(rawMax) / 10.0)
	f[50] = float32(math.Asinh(rawP10) / 10.0)
	f[51] = float32(math.Asinh(rawP90) / 10.0)

	typeFullSpan := 65535.0
	switch fmtVal {
	case FormatUByte, FormatSByte:
		typeFullSpan = 255.0
	case FormatULong, FormatSLong:
		typeFullSpan = 4294967295.0
	case FormatFloat, FormatDouble:
		typeFullSpan = 10000.0
	}
	if rawMax > rawMin {
		f[52] = clamp01(float32((rawMax - rawMin) / typeFullSpan))
	}
	f[53] = clamp01(match.ROMOffset)
	f[54] = v3[28] // len(axisX) >= 3
	f[55] = v3[29] // len(axisY) >= 3

	// [56..63] Dominio FÍSICO estrictamente separado (0 exacto en escaneo ciego .bin)
	if hasPhys {
		f[56] = 1.0
		hasLo, hasHi := false, false
		if ch != nil {
			if ch.Lower != nil {
				f[57] = float32(math.Asinh(*ch.Lower) / 10.0)
				hasLo = true
			}
			if ch.Upper != nil {
				f[58] = float32(math.Asinh(*ch.Upper) / 10.0)
				hasHi = true
			}
		}
		if match.HasRawRange {
			if !hasLo {
				f[57] = float32(math.Asinh(rawMin*factor+match.Offset) / 10.0)
			}
			if !hasHi {
				f[58] = float32(math.Asinh(rawMax*factor+match.Offset) / 10.0)
			}
		}
		f[59] = float32(math.Log10(math.Abs(factor)+1e-6) / 4.0)
	}
	f[60] = v3[50] // A9Verified
	f[61] = v3[51] // EsPotencial
	f[62] = v3[61] // Eje RPM
	f[63] = v3[62] // Eje IQ/Load

	// [64..71] Unidades físicas one-hot (0 exacto en escaneo ciego .bin)
	if hasPhys {
		f[64] = v3[52] // mbar/hpa/kpa/bar
		f[65] = v3[53] // Nm
		f[66] = v3[54] // mg/mm3
		f[67] = v3[55] // deg/kw/ca
		f[68] = v3[56] // lambda/afr
		f[69] = v3[57] // %
		f[70] = v3[58] // rpm/kmh
		if v3[59] > 0.5 || v3[60] > 0.5 {
			f[71] = 1.0 // temp / us / ms
		}
	}

	// [72..79] 8 descriptores espaciales escalares invariantes
	f[72] = v3[80] // meanDX
	f[73] = v3[81] // meanDY
	f[74] = v3[82] // anisotropy
	f[75] = v3[83] // monoX
	f[76] = v3[84] // monoY
	f[77] = v3[87] // curvatura 2D
	f[78] = v3[91] // skewness
	f[79] = v3[94] // diversidad discreta

	// [80..143] Superficie espacial 2D 8x8 para la mini-CNN
	if match.HasSurface8x8 {
		copy(f[neural.V4TabularDim:], match.Surface8x8[:])
	} else {
		// Upsample bilineal limpio desde la miniatura 4x4 (v3[64..79]) si el caller solo rellenó Surface[32]
		proj := neural.ProjectV3FeaturesToV4(v3)
		copy(f[neural.V4TabularDim:], proj[neural.V4TabularDim:])
	}

	return f
}

// NewBootstrappedNeuralEngineV4 crea un motor neuronal v4-Pro (~440k params, CNN 2D 8x8 + 3xSwiGLU(256))
// pre-destilado con arquetipos físicos ricos + 50% Modality Dropout ciegos (Cold-Start Zero).
func NewBootstrappedNeuralEngineV4() *NeuralEngine {
	m := neural.NewModelV4(72401)
	samples := generatePhysicalBootstrapSamplesV4(72401)
	rawXs := make([][neural.V4InputDim]float32, len(samples))
	for i := range samples {
		rawXs[i] = samples[i].Features
	}
	m.FitScalerV4(rawXs)

	const (
		epochs    = 12
		batchSize = 24
	)
	rng := rand.New(rand.NewSource(72402))
	order := make([]int, len(samples))
	for i := range order {
		order[i] = i
	}
	for ep := 0; ep < epochs; ep++ {
		rng.Shuffle(len(order), func(i, j int) { order[i], order[j] = order[j], order[i] })
		progress := float64(ep) / float64(epochs)
		lr := float32(0.0015 + 0.5*(0.0075-0.0015)*(1.0+math.Cos(math.Pi*progress)))
		for start := 0; start < len(order); start += batchSize {
			end := start + batchSize
			if end > len(order) {
				end = len(order)
			}
			batch := make([]neural.SampleV4, 0, end-start)
			for _, idx := range order[start:end] {
				batch = append(batch, samples[idx])
			}
			m.TrainBaseBatchV4(batch, neural.TrainV4Options{
				LR:          lr,
				WeightDecay: 1e-4,
				Dropout:     0.08,
				LabelSmooth: 0.04,
			})
		}
	}
	m.ModelVersion = 1
	m.Temperature = 1.15
	m.TempECU = 1.10
	m.TempFormat = 1.10
	m.OODThreshold = 0.64
	m.SnapshotBaseState()

	return &NeuralEngine{
		Model:    m,
		maxQueue: 256,
	}
}

func generatePhysicalBootstrapSamplesV4(seed int64) []neural.SampleV4 {
	rng := rand.New(rand.NewSource(seed))
	type archV4 struct {
		ecuClass int
		mapClass int
		fmtClass int
		anomaly  float32
		lo, hi   float64
		perfil   PerfilECU
		match    WaveformMapMatch
		ch       Characteristic
		romBytes int
	}

	makeAxis := func(start, end float64, n int) []float64 {
		a := make([]float64, n)
		for i := 0; i < n; i++ {
			a[i] = start + (end-start)*float64(i)/float64(maxInt(1, n-1))
		}
		return a
	}

	pEDC15 := PerfilECU{Fabricante: "Bosch", Familia: "EDC15", Combustible: "DSL", BigEndian: false, Confianza: 90}
	pEDC16 := PerfilECU{Fabricante: "Bosch", Familia: "EDC16", Combustible: "DSL", BigEndian: true, Confianza: 92}
	pEDC17 := PerfilECU{Fabricante: "Bosch", Familia: "EDC17", Combustible: "DSL", BigEndian: false, Confianza: 95}
	pMED17 := PerfilECU{Fabricante: "Bosch", Familia: "MED17", Combustible: "GAS", BigEndian: false, Confianza: 95}
	pMD1 := PerfilECU{Fabricante: "Bosch", Familia: "MD1", Combustible: "DSL", BigEndian: false, Confianza: 95}
	pSID := PerfilECU{Fabricante: "Siemens/Continental", Familia: "SID", Combustible: "DSL", BigEndian: false, Confianza: 88}
	pDelphi := PerfilECU{Fabricante: "Delphi", Familia: "DCM", Combustible: "DSL", BigEndian: false, Confianza: 86}
	pDenso := PerfilECU{Fabricante: "Denso", Familia: "SH7058", Combustible: "GAS", BigEndian: true, Confianza: 88}
	pMarelli := PerfilECU{Fabricante: "Magneti Marelli", Familia: "MJD", Combustible: "DSL", BigEndian: true, Confianza: 85}
	pGM := PerfilECU{Fabricante: "ACDelco", Familia: "E38", Combustible: "GAS", BigEndian: false, Confianza: 85}

	rpm16 := makeAxis(800, 4800, 16)
	iq16 := makeAxis(0, 75, 16)
	pedal12 := makeAxis(0, 100, 12)
	load12 := makeAxis(10, 100, 12)

	archetypes := []archV4{
		{1, 1, 1, 0, 0, 70, pEDC15, WaveformMapMatch{Valido: true, Filas: 12, Cols: 16, Confianza: 88, Unidad: "Nm", Formato: FormatUWord, Entropia: 4.8, Laplaciano: 125, EjeX: rpm16, EjeY: pedal12, EjeXNombre: "RPM", EjeYNombre: "APP"}, Characteristic{Format: FormatUWord, Unit: "Nm"}, 512 * 1024},
		{2, 2, 2, 0, 0, 420, pEDC16, WaveformMapMatch{Valido: true, Filas: 1, Cols: 21, Confianza: 82, Unidad: "Nm", Formato: FormatUWord, BigEndian: true, Entropia: 4.1, Laplaciano: 65, EsCurva1D: true, EjeX: rpm16, EjeXNombre: "RPM"}, Characteristic{Format: FormatUWord, ByteOrder: "MSB_LAST", Unit: "Nm"}, 2 * 1024 * 1024},
		{3, 3, 1, 0, 980, 2650, pEDC17, WaveformMapMatch{Valido: true, Filas: 16, Cols: 16, Confianza: 90, Unidad: "mbar", Formato: FormatUWord, Entropia: 5.1, Laplaciano: 180, EjeX: rpm16, EjeY: iq16, EjeXNombre: "RPM", EjeYNombre: "IQ"}, Characteristic{Format: FormatUWord, Unit: "mbar"}, 2 * 1024 * 1024},
		{2, 4, 2, 0, 15, 85, pEDC16, WaveformMapMatch{Valido: true, Filas: 16, Cols: 16, Confianza: 84, Unidad: "%", Formato: FormatUWord, BigEndian: true, Entropia: 5.3, Laplaciano: 240, EjeX: rpm16, EjeY: iq16, EjeXNombre: "RPM", EjeYNombre: "IQ"}, Characteristic{Format: FormatUWord, ByteOrder: "MSB_LAST", Unit: "%"}, 2 * 1024 * 1024},
		{7, 5, 1, 0, 150, 1650, pDelphi, WaveformMapMatch{Valido: true, Filas: 16, Cols: 16, Confianza: 87, Unidad: "us", Formato: FormatUWord, Entropia: 5.2, Laplaciano: 210, EjeX: rpm16, EjeY: iq16, EjeXNombre: "RPM", EjeYNombre: "Rail"}, Characteristic{Format: FormatUWord, Unit: "us"}, 4 * 1024 * 1024},
		{5, 6, 3, 0, -6, 26, pSID, WaveformMapMatch{Valido: true, Filas: 14, Cols: 16, Confianza: 85, Unidad: "deg", Formato: FormatSWord, Entropia: 4.9, Laplaciano: 140, EjeX: rpm16, EjeY: iq16, EjeXNombre: "RPM", EjeYNombre: "IQ"}, Characteristic{Format: FormatSWord, Unit: "deg"}, 2 * 1024 * 1024},
		{4, 7, 1, 0, 250, 2200, pMD1, WaveformMapMatch{Valido: true, Filas: 16, Cols: 16, Confianza: 91, Unidad: "bar", Formato: FormatUWord, Entropia: 5.0, Laplaciano: 160, EjeX: rpm16, EjeY: iq16, EjeXNombre: "RPM", EjeYNombre: "IQ"}, Characteristic{Format: FormatUWord, Unit: "bar"}, 8 * 1024 * 1024},
		{3, 8, 1, 0, 0.78, 1.05, pMED17, WaveformMapMatch{Valido: true, Filas: 12, Cols: 16, Confianza: 86, Unidad: "lambda", Formato: FormatUWord, Entropia: 4.4, Laplaciano: 90, EjeX: rpm16, EjeY: load12, EjeXNombre: "RPM", EjeYNombre: "Load"}, Characteristic{Format: FormatUWord, Unit: "lambda"}, 2 * 1024 * 1024},
		{8, 9, 8, 0, -10, 45, pDenso, WaveformMapMatch{Valido: true, Filas: 16, Cols: 16, Confianza: 86, Unidad: "deg", Formato: FormatSByte, Entropia: 4.3, Laplaciano: 48, EjeX: rpm16, EjeY: load12, EjeXNombre: "RPM", EjeYNombre: "Load"}, Characteristic{Format: FormatSByte, Unit: "deg"}, 1024 * 1024},
		{1, 10, 1, 0, 18, 72, pEDC15, WaveformMapMatch{Valido: true, Filas: 13, Cols: 16, Confianza: 84, Unidad: "mg/str", Formato: FormatUWord, Entropia: 4.6, Laplaciano: 110, EjeX: rpm16, EjeY: makeAxis(300, 1200, 13), EjeXNombre: "RPM", EjeYNombre: "MAF"}, Characteristic{Format: FormatUWord, Unit: "mg/str"}, 512 * 1024},
		{10, 11, 1, 0, 200, 1100, pGM, WaveformMapMatch{Valido: true, Filas: 16, Cols: 16, Confianza: 82, Unidad: "mg/str", Formato: FormatUWord, Entropia: 4.5, Laplaciano: 150, EjeX: rpm16, EjeY: load12, EjeXNombre: "RPM", EjeYNombre: "Load"}, Characteristic{Format: FormatUWord, Unit: "mg/str"}, 2 * 1024 * 1024},
		{9, 12, 2, 0, -20, 130, pMarelli, WaveformMapMatch{Valido: true, Filas: 8, Cols: 8, Confianza: 80, Unidad: "°C", Formato: FormatUWord, BigEndian: true, Entropia: 3.9, Laplaciano: 80, EjeX: makeAxis(-20, 120, 8), EjeXNombre: "Temp"}, Characteristic{Format: FormatUWord, ByteOrder: "MSB_LAST", Unit: "°C"}, 512 * 1024},
		{3, 13, 6, 0, 180, 250, pMED17, WaveformMapMatch{Valido: true, Filas: 1, Cols: 8, Confianza: 80, Unidad: "km/h", Formato: FormatFloat, EsCurva1D: true, Entropia: 3.5, Laplaciano: 40}, Characteristic{Format: FormatFloat, Unit: "km/h"}, 4 * 1024 * 1024},
		{3, 14, 0, 0, 0, 1, pEDC17, WaveformMapMatch{Valido: true, Filas: 1, Cols: 64, Confianza: 78, Unidad: "", Formato: FormatUByte, EsCurva1D: true, Entropia: 1.6, Laplaciano: 12}, Characteristic{Format: FormatUByte}, 2 * 1024 * 1024},
		{2, 15, 2, 0, 750, 5000, pEDC16, WaveformMapMatch{Valido: true, Filas: 1, Cols: 16, Confianza: 85, Unidad: "1/min", Formato: FormatUWord, BigEndian: true, EsEje1D: true, EsCurva1D: true, Entropia: 3.2, Laplaciano: 15, EjeX: rpm16, EjeXNombre: "RPM"}, Characteristic{Format: FormatUWord, ByteOrder: "MSB_LAST", Unit: "1/min"}, 2 * 1024 * 1024},
		{0, 0, 0, 1, 0, 65535, PerfilECU{}, WaveformMapMatch{Valido: false, Filas: 16, Cols: 16, Confianza: 10, EsRuido: true, Formato: FormatUWord, Entropia: 7.80, Laplaciano: 12500}, Characteristic{Format: FormatUWord}, 2 * 1024 * 1024},
		{0, 0, 0, 1, 0, 255, PerfilECU{}, WaveformMapMatch{Valido: false, Filas: 1, Cols: 1, Confianza: 5, EsRuido: true, Formato: FormatUByte, Entropia: 7.95, Laplaciano: 9800}, Characteristic{Format: FormatUByte}, 512 * 1024},
	}

	const repsPerArch = 14
	out := make([]neural.SampleV4, 0, len(archetypes)*repsPerArch)
	for _, a := range archetypes {
		lo, hi := a.lo, a.hi
		ch := a.ch
		ch.Lower = &lo
		ch.Upper = &hi
		g8, s32 := SynthesizeArchetypeSurface8x8(a.mapClass, a.match.Filas, a.match.Cols, lo, hi, a.match.Formato, len(a.match.EjeX) > 0 || len(a.match.EjeY) > 0)

		wmRich := a.match
		wmRich.Surface = s32
		wmRich.HasSurface = true
		wmRich.Surface8x8 = g8
		wmRich.HasSurface8x8 = true
		wmRich.RawMin, wmRich.RawMax = lo, hi
		wmRich.RawP10 = lo + 0.1*(hi-lo)
		wmRich.RawP90 = lo + 0.9*(hi-lo)
		wmRich.HasRawRange = true
		richFeat := ExtractMapFeaturesV4(wmRich, &ch, a.perfil, nil, a.romBytes)

		// Vista 100% ciega con superficie 8x8 real y dominio crudo limpio
		wmBlind := wmRich
		wmBlind.Unidad = "raw"
		wmBlind.Confianza = 44
		wmBlind.EjeX = nil
		wmBlind.EjeY = nil
		wmBlind.EjeXNombre = ""
		wmBlind.EjeYNombre = ""
		chBlind := ch
		chBlind.Unit = "raw"
		chBlind.AxisXName = ""
		chBlind.AxisYName = ""
		blindFeat := ExtractMapFeaturesV4(wmBlind, &chBlind, a.perfil, nil, a.romBytes)

		for k := 0; k < repsPerArch; k++ {
			base := richFeat
			if k%2 == 1 && a.anomaly <= 0.5 {
				base = blindFeat
			}
			var j [neural.V4InputDim]float32
			for i := 0; i < neural.V4TabularDim; i++ {
				v := base[i]
				if i <= 5 || i == 9 || (i >= 20 && i <= 31) || i == 35 || i == 36 || (i >= 48 && i <= 53) || (i >= 72 && i <= 79) {
					v += float32(rng.NormFloat64() * 0.025)
				}
				j[i] = v
			}
			for g := 0; g < neural.V4SurfaceDim; g++ {
				j[neural.V4TabularDim+g] = clamp01(base[neural.V4TabularDim+g] + float32(rng.NormFloat64()*0.02))
			}
			out = append(out, neural.SampleV4{
				Features:     j,
				ECUClass:     a.ecuClass,
				MapClass:     a.mapClass,
				FormatClass:  a.fmtClass,
				AnomalyLabel: a.anomaly,
				Weight:       1.0,
			})
		}
	}
	return out
}

// MarkLearnedMapFingerprint registra una huella anónima de mapa ya aprendido en sesión
// (devuelve true si es nueva y debe entrenarse, false si ya fue aprendida previamente).
func (ne *NeuralEngine) MarkLearnedMapFingerprint(fp uint64) bool {
	if ne == nil || fp == 0 {
		return true
	}
	ne.mu.Lock()
	defer ne.mu.Unlock()
	if ne.learnedMapHashes == nil {
		ne.learnedMapHashes = make(map[uint64]struct{}, 128)
	}
	if _, exists := ne.learnedMapHashes[fp]; exists {
		return false
	}
	if len(ne.learnedMapHashes) >= 2048 {
		// Poda sencilla segura para acotar memoria en sesiones maratonianas
		ne.learnedMapHashes = make(map[uint64]struct{}, 128)
	}
	ne.learnedMapHashes[fp] = struct{}{}
	return true
}

func projectMapLearnFingerprint(addr uint64, rows, cols int, format ValueFormat, order string, ecuCls, mapCls, romBytes int) uint64 {
	h := fnv.New64a()
	var buf [8]byte
	putU64 := func(v uint64) {
		buf[0] = byte(v)
		buf[1] = byte(v >> 8)
		buf[2] = byte(v >> 16)
		buf[3] = byte(v >> 24)
		buf[4] = byte(v >> 32)
		buf[5] = byte(v >> 40)
		buf[6] = byte(v >> 48)
		buf[7] = byte(v >> 56)
		_, _ = h.Write(buf[:])
	}
	putU64(addr)
	putU64(uint64(rows))
	putU64(uint64(cols))
	putU64(uint64(format))
	putU64(uint64(ecuCls + 16))
	putU64(uint64(mapCls + 16))
	putU64(uint64(romBytes))
	_, _ = h.Write([]byte(order))
	return h.Sum64()
}

// canonicalAxisTypeToken mapea un nombre libre de eje a un token canónico Zero-Trust
// (nunca exporta texto propietario ni nombres con copyright en FindingRecord / MapTemplateRule).
func canonicalAxisTypeToken(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" {
		return ""
	}
	switch {
	case strings.Contains(s, "rpm") || strings.Contains(s, "nmot") || strings.Contains(s, "1/min") || strings.Contains(s, "drehzahl"):
		return "RPM"
	case strings.Contains(s, "app") || strings.Contains(s, "tps") || strings.Contains(s, "pedal") || strings.Contains(s, "wped"):
		return "APP"
	case strings.Contains(s, "rail") || strings.Contains(s, "fup"):
		return "Rail"
	case strings.Contains(s, "maf") || strings.Contains(s, "luft"):
		return "MAF"
	case strings.Contains(s, "map") || strings.Contains(s, "boost") || strings.Contains(s, "mbar") || strings.Contains(s, "bar"):
		return "MAP"
	case strings.Contains(s, "iq") || strings.Contains(s, "fuel") || strings.Contains(s, "mg/"):
		return "IQ"
	case strings.Contains(s, "load") || strings.Contains(s, "rl") || strings.Contains(s, "last"):
		return "Load"
	case strings.Contains(s, "temp") || strings.Contains(s, "°c") || strings.Contains(s, "egt"):
		return "Temp"
	case strings.Contains(s, "speed") || strings.Contains(s, "km/h") || strings.Contains(s, "vss"):
		return "Speed"
	default:
		return ""
	}
}
