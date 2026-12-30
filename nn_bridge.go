// Bridge between Binols ECU domain models and the pure-Go neural engine v3:
//   - Strictly anonymous 96-float mathematical/spatial 2D feature extractor
//     (64 structural/axis/ECU signals + 32 spatial 2D surface/gradient/quantile signals;
//      ZERO raw binary dumps, ZERO VIN/SoftwareID, ZERO file paths/names)
//   - Deterministic Cold-Start Zero physical bootstrap with realistic 3D surfaces
//   - Pre-filters + AnomalyScore gate + 0-regression Ensemble fusion
//   - Anti-leakage dual (rich + blind) incremental LoRA learning + thread-safe locking
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package binols

import (
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"binols/neural"
)

// NeuralEnsembleResult combina la predicción neuronal con la heurística determinista
// manteniendo 0 regresiones cuando la red detecta baja confianza, anomalía o OOD.
type NeuralEnsembleResult struct {
	Prediction        neural.Prediction
	FinalMapType      string
	FinalECUFamily    string
	FinalFormat       string
	FinalConf         int    // 0..100
	Source            string // "ensemble", "heuristic", "neural", "prefilter"
	IsNewDiscovery    bool   // true si OOD limpio (bajo AnomalyScore): candidato valioso para la red
	IsAnomalyRejected bool   // true si AnomalyScore >= 0.72 o pre-filtro rechazó por ruido
}

// FindingRecord almacena un hallazgo estructural 100 % anónimo listo para
// entrenamiento local o sincronización opt-in con binols-hub.
type FindingRecord struct {
	SchemaVersion uint16                   `json:"schema_version"`
	Features      [neural.InputDim]float32 `json:"features"`
	ECUClass      int                      `json:"ecu_class"`
	MapClass      int                      `json:"map_class"`
	FormatClass   int                      `json:"format_class"`
	AnomalyLabel  float32                  `json:"anomaly_label"`
	ROMSizeBucket int                      `json:"rom_size_bucket"`
	ChecksumOK    bool                     `json:"checksum_ok"`
	// Metadatos estructurales anónimos reales para plantillas del Hub (omitempty para retrocompatibilidad JSON).
	Rows      int     `json:"rows,omitempty"`
	Cols      int     `json:"cols,omitempty"`
	Factor    float64 `json:"factor,omitempty"`
	Offset    float64 `json:"offset,omitempty"`
	AxisXType string  `json:"axis_x_type,omitempty"`
	AxisYType string  `json:"axis_y_type,omitempty"`
}

// NeuralEngine coordina el modelo neuronal en Go puro, el ensemble y la cola local de hallazgos.
type NeuralEngine struct {
	mu               sync.RWMutex
	Model            *neural.Model
	findings         []FindingRecord
	maxQueue         int
	learnedMapHashes map[uint64]struct{}
}

// NewBootstrappedNeuralEngine crea un motor neuronal v3 pre-destilado con arquetipos físicos
// y superficies 2D reales de mapas y familias ECU (Cold-Start Zero, determinista).
func NewBootstrappedNeuralEngine() *NeuralEngine {
	m := neural.NewModel(72201)
	samples := generatePhysicalBootstrapSamples(72201)
	rawXs := make([][neural.InputDim]float32, len(samples))
	for i := range samples {
		rawXs[i] = samples[i].Features
	}
	m.Scaler.Fit(rawXs)

	const (
		epochs    = 20
		batchSize = 24
	)
	rng := rand.New(rand.NewSource(72202))
	order := make([]int, len(samples))
	for i := range order {
		order[i] = i
	}
	for ep := 0; ep < epochs; ep++ {
		rng.Shuffle(len(order), func(i, j int) { order[i], order[j] = order[j], order[i] })
		progress := float64(ep) / float64(epochs)
		lr := float32(0.003 + 0.5*(0.022-0.003)*(1.0+math.Cos(math.Pi*progress)))
		for start := 0; start < len(order); start += batchSize {
			end := start + batchSize
			if end > len(order) {
				end = len(order)
			}
			batch := make([]neural.Sample, 0, end-start)
			for _, idx := range order[start:end] {
				batch = append(batch, samples[idx])
			}
			m.TrainBaseBatch(batch, lr, 1e-4)
		}
	}
	m.ModelVersion = 1
	// No calibrar temperatura sobre el propio conjunto de entrenamiento bootstrap (causaría T=0.50 sobreconfiado);
	// usar temperatura conservadora para mantener sensibilidad OOD en arranque en frío antes de cargar .bpack.
	m.Temperature = 1.20
	m.TempECU = 1.15
	m.TempFormat = 1.15
	m.OODThreshold = 0.64
	m.SnapshotBaseState()

	return &NeuralEngine{
		Model:    m,
		maxQueue: 256,
	}
}

// NewNeuralEngineFromModel envuelve un modelo ya cargado (p. ej. desde un .bnn firmado).
func NewNeuralEngineFromModel(m *neural.Model) *NeuralEngine {
	if m == nil {
		return NewBootstrappedNeuralEngine()
	}
	return &NeuralEngine{
		Model:    m,
		maxQueue: 256,
	}
}

// ComputeMapSurfaceStats extrae 32 descriptores espaciales 2D invariantes a escala y 100% anónimos:
//   - [0..15] : miniatura espacial 4x4 normalizada [0..1] de la superficie 3D del mapa
//   - [16..23]: gradientes direccionales dx, dy, anisotropía, monotonicidad con signo X/Y, diagonales y curvatura
//   - [24..31]: cuantiles p25/p50/p75, skewness, ratio de ceros, ratio de saturación, diversidad discreta y contexto de ejes
func ComputeMapSurfaceStats(mat [][]float64, format ValueFormat, hasPrecedingAxes bool) [32]float32 {
	var s [32]float32
	rows := len(mat)
	if rows == 0 || len(mat[0]) == 0 {
		return s
	}
	cols := len(mat[0])
	total := rows * cols

	flat := make([]float64, 0, total)
	minV, maxV := math.Inf(1), math.Inf(-1)
	zeros := 0
	sats := 0
	satThreshold := 65500.0
	switch format {
	case FormatUByte:
		satThreshold = 254.5
	case FormatSByte:
		satThreshold = 126.5
	case FormatSWord:
		satThreshold = 32750.0
	case FormatULong, FormatSLong:
		satThreshold = 4.29e9
	}

	var sum float64
	for r := 0; r < rows; r++ {
		row := mat[r]
		for c := 0; c < len(row); c++ {
			v := row[c]
			if math.IsNaN(v) || math.IsInf(v, 0) {
				v = 0
			}
			flat = append(flat, v)
			sum += v
			if v < minV {
				minV = v
			}
			if v > maxV {
				maxV = v
			}
			if math.Abs(v) < 1e-9 {
				zeros++
			}
			if format != FormatFloat && format != FormatDouble && math.Abs(v) >= satThreshold {
				sats++
			}
		}
	}
	if len(flat) == 0 || math.IsInf(minV, 0) {
		return s
	}
	span := maxV - minV
	if span < 1e-9 {
		// Mapa plano constante
		s[24+4] = float32(zeros) / float32(len(flat))
		s[24+5] = float32(sats) / float32(len(flat))
		s[24+7] = boolF32(hasPrecedingAxes)
		return s
	}
	invSpan := 1.0 / span

	// 1) Miniatura 4x4 por pooling de bloques (16 celdas en [0..1])
	for gr := 0; gr < 4; gr++ {
		r0 := gr * rows / 4
		r1 := (gr + 1) * rows / 4
		if r1 <= r0 {
			r1 = minInt(rows, r0+1)
		}
		for gc := 0; gc < 4; gc++ {
			c0 := gc * cols / 4
			c1 := (gc + 1) * cols / 4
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
				s[gr*4+gc] = clamp01(float32(bSum / float64(bCnt)))
			}
		}
	}

	// 2) Gradientes direccionales, anisotropía y monotonicidad firmada
	var sumDX, sumDY float64
	cntDX, cntDY := 0, 0
	incX, decX := 0, 0
	incY, decY := 0, 0
	epsStep := span * 0.002

	for r := 0; r < rows; r++ {
		for c := 1; c < len(mat[r]); c++ {
			d := mat[r][c] - mat[r][c-1]
			sumDX += math.Abs(d)
			cntDX++
			if d > epsStep {
				incX++
			} else if d < -epsStep {
				decX++
			}
		}
	}
	for r := 1; r < rows; r++ {
		lim := minInt(len(mat[r]), len(mat[r-1]))
		for c := 0; c < lim; c++ {
			d := mat[r][c] - mat[r-1][c]
			sumDY += math.Abs(d)
			cntDY++
			if d > epsStep {
				incY++
			} else if d < -epsStep {
				decY++
			}
		}
	}
	meanDX := 0.0
	if cntDX > 0 {
		meanDX = (sumDX / float64(cntDX)) * invSpan
		s[16+3] = clampNeg1Pos1(float32(incX-decX) / float32(cntDX))
	}
	meanDY := 0.0
	if cntDY > 0 {
		meanDY = (sumDY / float64(cntDY)) * invSpan
		s[16+4] = clampNeg1Pos1(float32(incY-decY) / float32(cntDY))
	}
	s[16+0] = clamp01(float32(meanDX))
	s[16+1] = clamp01(float32(meanDY))
	if cntDX > 0 && cntDY > 0 {
		s[16+2] = float32(math.Tanh(math.Log((meanDX + 1e-4) / (meanDY + 1e-4))))
	}
	// Gradientes diagonales globales entre esquinas
	tl := mat[0][0]
	tr := mat[0][len(mat[0])-1]
	bl := mat[rows-1][0]
	br := mat[rows-1][len(mat[rows-1])-1]
	s[16+5] = clampNeg1Pos1(float32((br - tl) * invSpan))
	s[16+6] = clampNeg1Pos1(float32((bl - tr) * invSpan))

	// Curvatura 2D normalizada por span (invariante a escala)
	var lapSum float64
	lapCnt := 0
	for r := 1; r < rows-1; r++ {
		for c := 1; c < cols-1; c++ {
			if c < len(mat[r]) && c < len(mat[r-1]) && c < len(mat[r+1]) {
				lapSum += math.Abs(4*mat[r][c] - mat[r-1][c] - mat[r+1][c] - mat[r][c-1] - mat[r][c+1])
				lapCnt++
			}
		}
	}
	if lapCnt > 0 {
		s[16+7] = clamp01(float32((lapSum / float64(lapCnt)) * invSpan * 0.5))
	} else {
		s[16+7] = clamp01(float32(meanDX))
	}

	// 3) Cuantiles, skewness, ceros, saturación, diversidad discreta y contexto de ejes
	sorted := make([]float64, len(flat))
	copy(sorted, flat)
	sort.Float64s(sorted)
	qAt := func(p float64) float32 {
		idx := int(math.Round(p * float64(len(sorted)-1)))
		if idx < 0 {
			idx = 0
		} else if idx >= len(sorted) {
			idx = len(sorted) - 1
		}
		return clamp01(float32((sorted[idx] - minV) * invSpan))
	}
	s[24+0] = qAt(0.25)
	s[24+1] = qAt(0.50)
	s[24+2] = qAt(0.75)

	mean := sum / float64(len(flat))
	var m2, m3 float64
	for _, v := range flat {
		d := v - mean
		d2 := d * d
		m2 += d2
		m3 += d2 * d
	}
	m2 /= float64(len(flat))
	m3 /= float64(len(flat))
	if m2 > 1e-12 {
		skew := m3 / math.Pow(m2, 1.5)
		s[24+3] = float32(math.Tanh(skew / 3.0))
	}

	s[24+4] = clamp01(float32(zeros) / float32(len(flat)))
	s[24+5] = clamp01(float32(sats) / float32(len(flat)))

	unique := 1
	for i := 1; i < len(sorted); i++ {
		if sorted[i]-sorted[i-1] > span*1e-4 {
			unique++
		}
	}
	denomU := minInt(len(sorted), 64)
	if denomU < 2 {
		denomU = 2
	}
	s[24+6] = clamp01(float32(unique) / float32(denomU))
	s[24+7] = boolF32(hasPrecedingAxes)

	return s
}

// SynthesizeArchetypeSurface genera una superficie física 2D realista para arquetipos cuando no hay matriz .bin cruda,
// permitiendo que el bootstrap, Golden cases y definiciones sin .bin tengan descriptores espaciales coherentes.
func SynthesizeArchetypeSurface(mapClass, rows, cols int, lo, hi float64, format ValueFormat, hasAxes bool) [32]float32 {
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
			case 1: // Driver Wish: sube fuerte con pedal (Y) y suavemente con RPM (X)
				t = math.Pow(v, 1.25) * (0.82 + 0.18*math.Sin(u*math.Pi*0.85))
			case 2: // Torque Limiter: arco de par con meseta media y caída a altas RPM
				t = math.Sin(math.Pow(u, 0.75)*math.Pi*0.92)*0.85 + 0.15*v
			case 3: // Boost Target: domo creciente en RPM x IQ
				t = 0.15 + 0.85*math.Pow(u, 0.8)*math.Pow(v, 0.9)
			case 4: // VGT / N75: superficie decreciente (alto duty en bajas, bajo en altas)
				t = 0.90 - 0.75*(0.55*u+0.45*v)
			case 5: // Injection Duration: rampa bilineal cóncava IQ x Rail
				t = math.Pow(u, 0.85) * (0.35 + 0.65*math.Pow(v, 0.75))
			case 6, 9: // SOI / Ignition Advance: rampa diagonal pronunciada con RPM y carga
				t = 0.10 + 0.65*u + 0.25*v
			case 7: // Rail Pressure: escalones suaves crecientes hasta techo
				t = math.Min(1.0, 0.12+0.95*(0.6*u+0.4*v))
			case 8: // Lambda / AFR: plano ~1.0 en baja carga, cae a rico (~0.80) en alta carga/RPM
				t = 1.0 - 0.85*math.Pow(u*v, 1.4)
			case 10, 11: // Smoke / EGR
				t = 0.20 + 0.75*v*(1.0-0.35*u)
			case 12: // Temp Protection
				if u < 0.6 {
					t = 1.0
				} else {
					t = math.Max(0, 1.0-(u-0.6)*2.5)
				}
			case 13: // Speed / RPM Limiter
				t = 0.85 + 0.15*u
			case 14: // DTC / Switch Table (valores discretos 0/1)
				if (r*cols+c)%5 == 0 {
					t = 0
				} else {
					t = 1
				}
			case 15: // Axis 1D monótono
				t = math.Pow(u, 1.1)
			default: // Ruido caótico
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
	return ComputeMapSurfaceStats(mat, format, hasAxes)
}

// ExtractMapFeatures construye el vector canónico v3 de 96 características estrictamente anónimas:
//   - [0..63] : geometría, formato, ejes, perfil ECU, rangos físicos y unidades
//   - [64..95]: miniatura espacial 4x4, gradientes dx/dy, monotonicidad 2D, cuantiles y saturación
func ExtractMapFeatures(match WaveformMapMatch, ch *Characteristic, perfil PerfilECU, auto *ResultadoAutoDeteccion, romBytes int) [neural.InputDim]float32 {
	var f [neural.InputDim]float32

	rows := match.Filas
	cols := match.Cols
	fmtVal := match.Formato
	bigEnd := match.BigEndian
	unit := match.Unidad
	axisX := match.EjeX
	axisY := match.EjeY
	axisXName := match.EjeXNombre
	axisYName := match.EjeYNombre
	transposed := false

	if ch != nil {
		if len(ch.Dims) >= 2 && (rows == 0 || cols == 0) {
			rows, cols = ch.Dims[0], ch.Dims[1]
		} else if len(ch.Dims) == 1 && cols == 0 {
			rows, cols = 1, ch.Dims[0]
		}
		if ch.Format != FormatOtro {
			fmtVal = ch.Format
		}
		if strings.EqualFold(ch.ByteOrder, "MSB_LAST") {
			bigEnd = true
		}
		if unit == "" {
			unit = ch.Unit
		}
		if len(axisX) == 0 && len(ch.AxisX) > 0 {
			axisX = ch.AxisX
		}
		if len(axisY) == 0 && len(ch.AxisY) > 0 {
			axisY = ch.AxisY
		}
		if axisXName == "" {
			axisXName = ch.AxisXName
		}
		if axisYName == "" {
			axisYName = ch.AxisYName
		}
	}
	if auto != nil {
		if axisXName == "" {
			axisXName = auto.EjeXTipo
		}
		if axisYName == "" {
			axisYName = auto.EjeYTipo
		}
		if len(axisX) == 0 {
			axisX = auto.EjeXValores
		}
		if len(axisY) == 0 {
			axisY = auto.EjeYValores
		}
		if unit == "" {
			unit = auto.CeldaZUnidad
		}
		transposed = auto.Transpuesto
	}

	// [0..11] Geometría y forma matemática de onda
	f[0] = clamp01(float32(match.Entropia / 8.0))
	f[1] = float32(math.Log1p(math.Max(0, match.Laplaciano))) / 10.0
	f[2] = float32(math.Log1p(float64(maxInt(0, rows)))) / 4.0
	f[3] = float32(math.Log1p(float64(maxInt(0, cols)))) / 4.0
	if rows > 0 && cols > 0 {
		f[4] = float32(math.Log2(float64(cols)/float64(rows))) / 4.0
		f[5] = float32(math.Log1p(float64(rows*cols))) / 8.0
	}
	f[6] = boolF32(match.EsCurva1D || rows == 1)
	f[7] = boolF32(match.EsEje1D)
	f[8] = boolF32(match.EsRuido)
	f[9] = clamp01(float32(match.Confianza) / 100.0)
	f[10] = boolF32(match.Valido)
	f[11] = boolF32(transposed)

	// [12..19] Formato binario
	sizeB := fmtVal.Tamano()
	f[12] = boolF32(sizeB == 1)
	f[13] = boolF32(sizeB == 2)
	f[14] = boolF32(sizeB == 4)
	f[15] = boolF32(fmtVal == FormatFloat || fmtVal == FormatDouble)
	f[16] = boolF32(fmtVal == FormatSByte || fmtVal == FormatSWord || fmtVal == FormatSLong || fmtVal == FormatS64)
	f[17] = boolF32(bigEnd)
	f[18] = boolF32(strings.TrimSpace(unit) != "" && unit != "-" && !strings.EqualFold(unit, "raw"))
	f[19] = boolF32(ch != nil && (ch.Lower != nil || ch.Upper != nil))

	// [20..31] Ejes X e Y
	f[20] = clamp01(float32(len(axisX)) / 32.0)
	f[21] = clamp01(float32(len(axisY)) / 32.0)
	f[22] = axisMonotonicity(axisX)
	f[23] = axisMonotonicity(axisY)
	f[24] = axisSpanLog(axisX)
	f[25] = axisSpanLog(axisY)
	f[26] = axisCategoryCode(axisXName)
	f[27] = axisCategoryCode(axisYName)
	f[28] = boolF32(len(axisX) >= 3)
	f[29] = boolF32(len(axisY) >= 3)
	f[30] = axisMaxLog(axisX)
	f[31] = axisMaxLog(axisY)

	// [32..47] Perfil ECU estrictamente anónimo
	f[32] = boolF32(strings.EqualFold(perfil.Combustible, "DSL"))
	f[33] = boolF32(strings.EqualFold(perfil.Combustible, "GAS"))
	f[34] = boolF32(perfil.BigEndian)
	if romBytes > 0 {
		f[35] = float32(math.Log2(float64(romBytes))) / 24.0
	}
	f[36] = clamp01(float32(perfil.Confianza) / 100.0)
	fab := strings.ToUpper(perfil.Fabricante + " " + perfil.Familia)
	f[37] = boolF32(strings.Contains(fab, "BOSCH"))
	f[38] = boolF32(strings.Contains(fab, "SIEMENS") || strings.Contains(fab, "CONTINENTAL") || strings.Contains(fab, "SID") || strings.Contains(fab, "SIMOS") || strings.Contains(fab, "PCR"))
	f[39] = boolF32(strings.Contains(fab, "DELPHI") || strings.Contains(fab, "DCM"))
	f[40] = boolF32(strings.Contains(fab, "DENSO"))
	f[41] = boolF32(strings.Contains(fab, "MARELLI") || strings.Contains(fab, "IAW") || strings.Contains(fab, "MJD"))
	f[42] = boolF32(strings.Contains(fab, "DELCO") || strings.Contains(fab, "GM"))
	f[43] = boolF32(strings.Contains(fab, "EDC15"))
	f[44] = boolF32(strings.Contains(fab, "EDC16"))
	f[45] = boolF32(strings.Contains(fab, "EDC17") || strings.Contains(fab, "MED17") || strings.Contains(fab, "ME17") || strings.Contains(fab, "ME7") || strings.Contains(fab, "MED9"))
	f[46] = boolF32(strings.Contains(fab, "MD1") || strings.Contains(fab, "MG1"))
	f[47] = boolF32(strings.Contains(fab, "FORD") || strings.Contains(fab, "HITACHI") || strings.Contains(fab, "KEIHIN") || strings.Contains(fab, "PCR") || strings.Contains(fab, "SIMOS"))

	// [48..63] Señales físicas de unidad/rango/estructura
	lo, hi := 0.0, 1000.0
	if ch != nil {
		if ch.Lower != nil {
			lo = *ch.Lower
			f[48] = float32(math.Asinh(lo) / 10.0)
		}
		if ch.Upper != nil {
			hi = *ch.Upper
			f[49] = float32(math.Asinh(hi) / 10.0)
		}
		f[50] = boolF32(ch.A9Verified)
		f[51] = boolF32(ch.EsPotencial)
	}
	u := strings.ToLower(strings.TrimSpace(unit))
	f[52] = boolF32(strings.Contains(u, "mbar") || strings.Contains(u, "hpa") || strings.Contains(u, "kpa") || strings.Contains(u, "bar"))
	f[53] = boolF32(strings.Contains(u, "nm"))
	f[54] = boolF32(strings.Contains(u, "mg") || strings.Contains(u, "mm3"))
	f[55] = boolF32(strings.Contains(u, "deg") || strings.Contains(u, "°") || strings.Contains(u, "kw") || strings.Contains(u, "ca"))
	f[56] = boolF32(strings.Contains(u, "lambda") || strings.Contains(u, "afr"))
	f[57] = boolF32(strings.Contains(u, "%"))
	f[58] = boolF32(strings.Contains(u, "rpm") || strings.Contains(u, "1/min") || strings.Contains(u, "km/h"))
	f[59] = boolF32(strings.Contains(u, "°c") || strings.Contains(u, "degc") || strings.Contains(u, "kelvin"))
	f[60] = boolF32(strings.Contains(u, "us") || strings.Contains(u, "µs") || strings.Contains(u, "ms"))

	// [61..63] One-hot limpio de ejes principales (sustituye las antiguas pistas de TipoMapa que filtraban etiquetas)
	axAll := strings.ToLower(axisXName + " " + axisYName)
	f[61] = boolF32(strings.Contains(axAll, "rpm") || strings.Contains(axAll, "nmot"))
	f[62] = boolF32(strings.Contains(axAll, "iq") || strings.Contains(axAll, "fuel") || strings.Contains(axAll, "load") || strings.Contains(axAll, "rl"))
	f[63] = boolF32(strings.Contains(axAll, "app") || strings.Contains(axAll, "tps") || strings.Contains(axAll, "pedal") || strings.Contains(axAll, "map") || strings.Contains(axAll, "maf") || strings.Contains(axAll, "rail"))

	// [64..95] 32 rasgos espaciales 2D (miniatura 4x4, gradientes dx/dy, monotonicidad, cuantiles, saturación)
	surf := match.Surface
	if !match.HasSurface && !match.EsRuido && match.Valido && rows > 0 && cols > 0 {
		// Si el llamador no adjuntó matriz real (ej. test sintético), inferir superficie física aproximada sin fugas
		guessCls := 0
		switch {
		case f[52] > 0 && strings.Contains(u, "mbar"):
			guessCls = 3
		case f[52] > 0 && strings.Contains(u, "bar"):
			guessCls = 7
		case f[56] > 0:
			guessCls = 8
		case f[53] > 0 && rows == 1:
			guessCls = 2
		case f[53] > 0:
			guessCls = 1
		case f[55] > 0:
			guessCls = 6
		case f[60] > 0 || f[54] > 0:
			guessCls = 5
		case f[57] > 0:
			guessCls = 4
		case f[59] > 0:
			guessCls = 12
		case rows == 1 && match.EsEje1D:
			guessCls = 15
		}
		if guessCls > 0 {
			surf = SynthesizeArchetypeSurface(guessCls, rows, cols, lo, hi, fmtVal, len(axisX) > 0 || len(axisY) > 0)
		}
	}
	for i := 0; i < 32; i++ {
		f[64+i] = surf[i]
	}

	return f
}

// EvaluateWithEnsemble ejecuta pre-filtros de ruido/geometría, compuerta explícita de AnomalyScore
// y fusión ponderada 0-regresiones con la heurística determinista.
func (ne *NeuralEngine) EvaluateWithEnsemble(match WaveformMapMatch, ch *Characteristic, perfil PerfilECU, auto *ResultadoAutoDeteccion, romBytes int) NeuralEnsembleResult {
	res := NeuralEnsembleResult{
		FinalMapType:   match.TipoMapa,
		FinalECUFamily: perfil.Resumen(),
		FinalFormat:    match.FormatoSugerido,
		FinalConf:      match.Confianza,
		Source:         "heuristic",
	}
	if ne == nil {
		return res
	}

	rows, cols := match.Filas, match.Cols
	if ch != nil && (rows == 0 || cols == 0) {
		if len(ch.Dims) >= 2 {
			rows, cols = ch.Dims[0], ch.Dims[1]
		} else if len(ch.Dims) == 1 {
			rows, cols = 1, ch.Dims[0]
		}
	}

	if rows <= 0 || cols <= 0 {
		res.Source = "prefilter"
		res.IsAnomalyRejected = true
		return res
	}

	ne.mu.RLock()
	model := ne.Model
	ne.mu.RUnlock()
	if model == nil {
		return res
	}

	var pred neural.Prediction
	if model.IsV4() {
		featsV4 := ExtractMapFeaturesV4(match, ch, perfil, auto, romBytes)
		pred = model.PredictV4(featsV4)
	} else {
		feats := ExtractMapFeatures(match, ch, perfil, auto, romBytes)
		pred = model.Predict(feats)
	}
	res.Prediction = pred
	res.IsNewDiscovery = pred.IsOOD

	// Pre-filtro y compuerta independiente de ruido/anomalía: bloquea promoción pero conserva res.Prediction
	if match.EsRuido || !match.Valido || match.Entropia > 7.88 || pred.AnomalyScore >= 0.72 {
		res.IsAnomalyRejected = true
		if match.EsRuido || !match.Valido {
			res.Source = "prefilter"
		}
		return res
	}

	if res.FinalFormat == "" && !pred.IsOOD && pred.FormatConf >= 0.50 {
		res.FinalFormat = pred.FormatName
	}
	if res.FinalECUFamily == "" && !pred.IsOOD && pred.ECUClass > 0 && pred.ECUConf >= 0.55 {
		res.FinalECUFamily = pred.ECUName
	}

	if !pred.IsOOD && pred.MapClass > 0 && pred.MapConf >= 0.58 {
		nnConf := int(math.Round(float64(pred.MapConf) * 100.0))
		// Calibración anti-sesgo Driver Wish / Pedal (clase 1): evitar etiquetar mapas ciegos
		// (sin ejes pedal/RPM) con topología irregular/picos altos como Driver Wish al 90-100%.
		if pred.MapClass == 1 {
			axHint := strings.ToLower(match.EjeXNombre + " " + match.EjeYNombre)
			hasPedalAxis := strings.Contains(axHint, "app") || strings.Contains(axHint, "pedal") || strings.Contains(axHint, "tps") || strings.Contains(axHint, "wped")
			if !hasPedalAxis && (match.Laplaciano > 600 || match.Entropia > 6.2 || match.Confianza < 55) {
				nnConf = int(float64(nnConf) * 0.62)
				if nnConf < 58 {
					res.FinalMapType = "Potential Map"
					res.FinalConf = match.Confianza
					res.Source = "heuristic"
					return res
				}
			}
		}
		lowTipo := strings.ToLower(match.TipoMapa)
		isGeneric := match.TipoMapa == "" || strings.Contains(lowTipo, "unknown") ||
			strings.Contains(lowTipo, "generic") || strings.Contains(lowTipo, "genérico") ||
			strings.Contains(lowTipo, "monotónica") || match.Confianza < 60
		if isGeneric {
			res.FinalMapType = pred.MapName
			res.FinalConf = nnConf
			res.Source = "neural"
		} else if match.Confianza >= 84 && match.Confianza > nnConf+15 {
			// Preservar heurística física determinista si es claramente más fuerte que la red
			res.FinalConf = (match.Confianza*65 + nnConf*35) / 100
			res.Source = "ensemble"
		} else {
			res.FinalMapType = pred.MapName
			res.FinalConf = (match.Confianza*45 + nnConf*55) / 100
			res.Source = "ensemble"
		}
	}
	return res
}

// LearnFromConfirmation entrena el adaptador LoRA local sin fugas de etiquetas (vista rica + vista ciega .bin)
// y registra un FindingRecord anónimo en la cola local.
func (ne *NeuralEngine) LearnFromConfirmation(
	match WaveformMapMatch,
	ch *Characteristic,
	perfil PerfilECU,
	auto *ResultadoAutoDeteccion,
	romBytes int,
	ecuClass int,
	mapClass int,
	formatClass int,
	checksumOK bool,
) neural.TrainStats {
	if ne == nil {
		return neural.TrainStats{}
	}
	ne.mu.RLock()
	model := ne.Model
	ne.mu.RUnlock()
	if model == nil {
		return neural.TrainStats{}
	}

	// Sanear pistas textuales de TipoMapa para evitar que LoRA memorice la etiqueta en vez de la geometría/superficie
	cleanMatch := match
	cleanMatch.TipoMapa = ""
	if cleanMatch.Confianza > 75 {
		cleanMatch.Confianza = 75
	}
	featsRich := ExtractMapFeatures(cleanMatch, ch, perfil, auto, romBytes)

	var stats neural.TrainStats
	if model.IsV4() {
		featsRichV4 := ExtractMapFeaturesV4(cleanMatch, ch, perfil, auto, romBytes)
		if mapClass > 0 && ch != nil {
			blindMatch := cleanMatch
			blindMatch.Unidad = "raw"
			blindMatch.EjeXNombre = ""
			blindMatch.EjeYNombre = ""
			blindMatch.Confianza = 45
			blindCh := *ch
			blindCh.Unit = "raw"
			blindCh.AxisXName = ""
			blindCh.AxisYName = ""
			featsBlindV4 := ExtractMapFeaturesV4(blindMatch, &blindCh, perfil, nil, romBytes)
			model.LearnFeedbackV4(neural.SampleV4{
				Features:     featsBlindV4,
				ECUClass:     ecuClass,
				MapClass:     mapClass,
				FormatClass:  formatClass,
				AnomalyLabel: 0.0,
				Weight:       1.0,
			}, 2, 0.008)
		}
		stats = model.LearnFeedbackV4(neural.SampleV4{
			Features:     featsRichV4,
			ECUClass:     ecuClass,
			MapClass:     mapClass,
			FormatClass:  formatClass,
			AnomalyLabel: 0.0,
			Weight:       1.0,
		}, 3, 0.008)
	} else {
		// Entrenar también la vista ciega (como se verá el próximo mapa potencial virgen en un .bin sin unidades)
		if mapClass > 0 && ch != nil {
			blindMatch := cleanMatch
			blindMatch.Unidad = "raw"
			blindMatch.EjeXNombre = ""
			blindMatch.EjeYNombre = ""
			blindMatch.Confianza = 45
			blindCh := *ch
			blindCh.Unit = "raw"
			blindCh.AxisXName = ""
			blindCh.AxisYName = ""
			featsBlind := ExtractMapFeatures(blindMatch, &blindCh, perfil, nil, romBytes)
			model.LearnFeedback(neural.Sample{
				Features:     featsBlind,
				ECUClass:     ecuClass,
				MapClass:     mapClass,
				FormatClass:  formatClass,
				AnomalyLabel: 0.0,
				Weight:       1.0,
			}, 2, 0.008)
		}
		sample := neural.Sample{
			Features:     featsRich,
			ECUClass:     ecuClass,
			MapClass:     mapClass,
			FormatClass:  formatClass,
			AnomalyLabel: 0.0,
			Weight:       1.0,
		}
		stats = model.LearnFeedback(sample, 3, 0.008)
	}

	// Extraer metadatos anónimos reales para plantillas canónicas del Hub (sin texto propietario)
	rows, cols := match.Filas, match.Cols
	factor, offset := 1.0, 0.0
	if match.Factor != 0 {
		factor = match.Factor
		offset = match.Offset
	}
	axXRaw, axYRaw := match.EjeXNombre, match.EjeYNombre
	if ch != nil {
		if (rows <= 0 || cols <= 0) && len(ch.Dims) >= 2 {
			rows, cols = ch.Dims[0], ch.Dims[1]
		} else if cols <= 0 && len(ch.Dims) == 1 && ch.Dims[0] > 0 {
			rows, cols = 1, ch.Dims[0]
		}
		if axXRaw == "" {
			axXRaw = ch.AxisXName
		}
		if axYRaw == "" {
			axYRaw = ch.AxisYName
		}
	}
	if auto != nil {
		if axXRaw == "" {
			axXRaw = auto.EjeXTipo
		}
		if axYRaw == "" {
			axYRaw = auto.EjeYTipo
		}
	}

	rec := FindingRecord{
		SchemaVersion: model.SchemaVersion(),
		Features:      featsRich,
		ECUClass:      ecuClass,
		MapClass:      mapClass,
		FormatClass:   formatClass,
		AnomalyLabel:  0.0,
		ROMSizeBucket: romBucket(romBytes),
		ChecksumOK:    checksumOK,
		Rows:          rows,
		Cols:          cols,
		Factor:        factor,
		Offset:        offset,
		AxisXType:     canonicalAxisTypeToken(axXRaw),
		AxisYType:     canonicalAxisTypeToken(axYRaw),
	}
	ne.mu.Lock()
	if ne.maxQueue <= 0 {
		ne.maxQueue = 256
	}
	if len(ne.findings) >= ne.maxQueue {
		ne.findings = append(ne.findings[1:], rec)
	} else {
		ne.findings = append(ne.findings, rec)
	}
	ne.mu.Unlock()
	return stats
}

// PendingFindings devuelve una copia segura de los hallazgos anónimos en cola.
func (ne *NeuralEngine) PendingFindings() []FindingRecord {
	if ne == nil {
		return nil
	}
	ne.mu.RLock()
	defer ne.mu.RUnlock()
	cp := make([]FindingRecord, len(ne.findings))
	copy(cp, ne.findings)
	return cp
}

// RestoreFindings restaura hallazgos persistidos desde disco filtrando esquemas obsoletos.
func (ne *NeuralEngine) RestoreFindings(records []FindingRecord) {
	if ne == nil || len(records) == 0 {
		return
	}
	ne.mu.Lock()
	defer ne.mu.Unlock()
	if ne.maxQueue <= 0 {
		ne.maxQueue = 256
	}
	for _, r := range records {
		if r.SchemaVersion != neural.FeatureSchemaVersion && r.SchemaVersion != neural.FeatureSchemaV4 {
			continue
		}
		if len(ne.findings) >= ne.maxQueue {
			ne.findings = append(ne.findings[1:], r)
		} else {
			ne.findings = append(ne.findings, r)
		}
	}
}

// ClearFindings limpia la cola local de hallazgos tras un envío o por decisión del usuario.
func (ne *NeuralEngine) ClearFindings() {
	if ne == nil {
		return
	}
	ne.mu.Lock()
	ne.findings = nil
	ne.mu.Unlock()
}

const localAdapterFileName = "user_adapter.json"

func resolveAdapterPath(dir string) (string, error) {
	if strings.TrimSpace(dir) == "" {
		cfgDir, err := os.UserConfigDir()
		if err != nil {
			return "", err
		}
		dir = filepath.Join(cfgDir, "Binols", "packs")
	}
	return filepath.Join(dir, localAdapterFileName), nil
}

// SaveLocalAdapter persiste de forma atómica y thread-safe el adaptador LoRA entrenado localmente.
func (ne *NeuralEngine) SaveLocalAdapter(dir string) error {
	if ne == nil {
		return nil
	}
	ne.mu.RLock()
	model := ne.Model
	ne.mu.RUnlock()
	if model == nil {
		return nil
	}
	p, err := resolveAdapterPath(dir)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	delta := model.ExportLoRADelta(64.0)
	b, err := neural.ExportDeltaJSON(delta)
	if err != nil {
		return err
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return replaceFileAtomic(tmp, p)
}

// LoadLocalAdapter recarga de forma thread-safe el adaptador LoRA local desde disco.
func (ne *NeuralEngine) LoadLocalAdapter(dir string) (bool, error) {
	if ne == nil {
		return false, nil
	}
	ne.mu.RLock()
	model := ne.Model
	ne.mu.RUnlock()
	if model == nil {
		return false, nil
	}
	p, err := resolveAdapterPath(dir)
	if err != nil {
		return false, err
	}
	b, err := os.ReadFile(p)
	if err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, err
	}
	delta, err := neural.ImportDeltaJSON(b)
	if err != nil {
		return false, err
	}
	if err := model.ApplyLoRADelta(delta); err != nil {
		return false, err
	}
	return true, nil
}

// ModelVersion devuelve de forma thread-safe la versión del modelo neuronal cargado.
func (ne *NeuralEngine) ModelVersion() uint64 {
	if ne == nil {
		return 0
	}
	ne.mu.RLock()
	defer ne.mu.RUnlock()
	if ne.Model == nil {
		return 0
	}
	return ne.Model.ModelVersion
}

// LocalSamplesCount devuelve de forma thread-safe cuántas confirmaciones locales acumula el LoRA.
func (ne *NeuralEngine) LocalSamplesCount() int {
	if ne == nil {
		return 0
	}
	ne.mu.RLock()
	defer ne.mu.RUnlock()
	if ne.Model == nil {
		return 0
	}
	return ne.Model.LocalSamplesCount()
}

// ResetLocalAdapter reinicia de forma thread-safe el adaptador LoRA local del usuario.
func (ne *NeuralEngine) ResetLocalAdapter() {
	if ne == nil {
		return
	}
	ne.mu.RLock()
	model := ne.Model
	ne.mu.RUnlock()
	if model != nil {
		model.ResetAdapter()
	}
}

// --- Bootstrap sintético determinista con superficies 2D reales (Cold-Start Zero) ---

func generatePhysicalBootstrapSamples(seed int64) []neural.Sample {
	rng := rand.New(rand.NewSource(seed))
	type archetype struct {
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

	archetypes := []archetype{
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

	samples := make([]neural.Sample, 0, len(archetypes)*28)
	for _, a := range archetypes {
		lo, hi := a.lo, a.hi
		ch := a.ch
		ch.Lower = &lo
		ch.Upper = &hi
		wm := a.match
		wm.Surface = SynthesizeArchetypeSurface(a.mapClass, wm.Filas, wm.Cols, lo, hi, wm.Formato, len(wm.EjeX) > 0 || len(wm.EjeY) > 0)
		wm.HasSurface = true

		base := ExtractMapFeatures(wm, &ch, a.perfil, nil, a.romBytes)
		for k := 0; k < 28; k++ {
			var jittered [neural.InputDim]float32
			for i := 0; i < neural.InputDim; i++ {
				v := base[i]
				if i <= 5 || i == 9 || (i >= 20 && i <= 31) || i == 35 || i == 36 || (i >= 64 && i <= 91) {
					v += float32(rng.NormFloat64() * 0.03)
				}
				jittered[i] = v
			}
			samples = append(samples, neural.Sample{
				Features:     jittered,
				ECUClass:     a.ecuClass,
				MapClass:     a.mapClass,
				FormatClass:  a.fmtClass,
				AnomalyLabel: a.anomaly,
				Weight:       1.0,
			})
		}
	}
	return samples
}

// --- Utilidades matemáticas anónimas ---

func boolF32(b bool) float32 {
	if b {
		return 1.0
	}
	return 0.0
}

func clamp01(v float32) float32 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func clampNeg1Pos1(v float32) float32 {
	if v < -1 {
		return -1
	}
	if v > 1 {
		return 1
	}
	return v
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func axisMonotonicity(ax []float64) float32 {
	if len(ax) < 2 {
		return 0
	}
	inc, dec := 0, 0
	for i := 1; i < len(ax); i++ {
		if ax[i] >= ax[i-1] {
			inc++
		}
		if ax[i] <= ax[i-1] {
			dec++
		}
	}
	best := inc
	if dec > best {
		best = dec
	}
	return float32(best) / float32(len(ax)-1)
}

func axisSpanLog(ax []float64) float32 {
	if len(ax) < 2 {
		return 0
	}
	minV, maxV := ax[0], ax[0]
	for _, v := range ax[1:] {
		if v < minV {
			minV = v
		}
		if v > maxV {
			maxV = v
		}
	}
	return float32(math.Log1p(math.Max(0, maxV-minV))) / 12.0
}

func axisMaxLog(ax []float64) float32 {
	if len(ax) == 0 {
		return 0
	}
	maxAbs := 0.0
	for _, v := range ax {
		if a := math.Abs(v); a > maxAbs {
			maxAbs = a
		}
	}
	return float32(math.Log1p(maxAbs)) / 12.0
}

func axisCategoryCode(name string) float32 {
	s := strings.ToLower(strings.TrimSpace(name))
	switch {
	case strings.Contains(s, "rpm") || strings.Contains(s, "nmot"):
		return 0.15
	case strings.Contains(s, "iq") || strings.Contains(s, "fuel") || strings.Contains(s, "mg"):
		return 0.30
	case strings.Contains(s, "load") || strings.Contains(s, "rl"):
		return 0.45
	case strings.Contains(s, "app") || strings.Contains(s, "tps") || strings.Contains(s, "pedal"):
		return 0.60
	case strings.Contains(s, "map") || strings.Contains(s, "maf") || strings.Contains(s, "rail") || strings.Contains(s, "bar"):
		return 0.75
	case strings.Contains(s, "temp"):
		return 0.90
	default:
		return 0.0
	}
}

func romBucket(romBytes int) int {
	switch {
	case romBytes <= 0:
		return 0
	case romBytes <= 512*1024:
		return 512
	case romBytes <= 1024*1024:
		return 1024
	case romBytes <= 2*1024*1024:
		return 2048
	case romBytes <= 4*1024*1024:
		return 4096
	default:
		return 8192
	}
}
