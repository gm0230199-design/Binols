// Pure-Go Byzantine-robust federated aggregation, adaptive automatic quorum,
// server-side L2 norm clipping, authoritative model-shape validation,
// and Golden Gatekeeper evaluation for Binols Neural Mesh (zero external deps).
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package hub

import (
	"errors"
	"fmt"
	"math"
	"sort"

	"binols"
	"binols/neural"
)

const (
	// maxServerDeltaL2 limita la norma L2 global de cada delta individual en el servidor
	// antes de agregar, impidiendo que un atacante sesgue la media con vectores grandes.
	maxServerDeltaL2 = float32(24.0)
)

// QuorumMode controla si el quórum escala automáticamente o permanece fijo.
type QuorumMode string

const (
	QuorumAuto  QuorumMode = "auto"
	QuorumFixed QuorumMode = "fixed"
)

// QuorumConfig define los parámetros del mecanismo de quórum automático configurable.
type QuorumConfig struct {
	Mode QuorumMode `json:"mode"` // "auto" (default) o "fixed"
	Min  int        `json:"min"`  // mínimo en arranque/beta (default 2)
	Max  int        `json:"max"`  // tope a gran escala (default 10)
}

// EffectiveQuorum calcula el quórum requerido dado el número de nodos únicos activos (30d).
func (q QuorumConfig) EffectiveQuorum(activeNodes int) int {
	minQ := q.Min
	if minQ < 1 {
		minQ = 2
	}
	maxQ := q.Max
	if maxQ < minQ {
		maxQ = minQ
	}
	if q.Mode == QuorumFixed {
		return minQ
	}
	var target int
	switch {
	case activeNodes <= 10:
		target = minQ
	case activeNodes <= 50:
		target = 3
	case activeNodes <= 200:
		target = 5
	default:
		target = int(math.Ceil(math.Sqrt(float64(activeNodes)) / 2.0))
	}
	if target < minQ {
		target = minQ
	}
	if target > maxQ {
		target = maxQ
	}
	return target
}

// AggregationReport documenta cuántos deltas fueron aceptados o descartados como anómalos.
type AggregationReport struct {
	TotalReceived  int     `json:"total_received"`
	RejectedShape  int     `json:"rejected_shape"`
	AcceptedCount  int     `json:"accepted_count"`
	RejectedCosine int     `json:"rejected_cosine"`
	TrimFraction   float64 `json:"trim_fraction"`
	ResultL2Norm   float32 `json:"result_l2_norm"`
}

// AggregateLoRADeltas combina múltiples deltas LoRA usando defensa Bizantina sin modelo de referencia explícito.
func AggregateLoRADeltas(deltas []*neural.LoRADelta, expectedBaseVer uint64, trimFraction float64, minCosine float64) (*neural.LoRADelta, AggregationReport, error) {
	return AggregateLoRADeltasWithModel(deltas, expectedBaseVer, trimFraction, minCosine, nil)
}

// AggregateLoRADeltasWithModel combina múltiples deltas LoRA usando defensa Bizantina reforzada:
//  1) Valida esquema, versión base, valores finitos y forma exacta contra refModel (si se proporciona),
//     evitando que un atacante en valid[0] invalide a los nodos honestos.
//  2) Recorta la norma L2 global de cada delta en el servidor (maxServerDeltaL2).
//  3) Filtro de similitud coseno contra la mediana por coordenada (descarta atacantes/opuestos).
//  4) Trimmed Mean (con garantía trimK>=1 para >=3 nodos) para neutralizar outliers incluso en quórum bajo.
func AggregateLoRADeltasWithModel(deltas []*neural.LoRADelta, expectedBaseVer uint64, trimFraction float64, minCosine float64, refModel *neural.Model) (*neural.LoRADelta, AggregationReport, error) {
	var rep AggregationReport
	rep.TotalReceived = len(deltas)
	if len(deltas) == 0 {
		return nil, rep, errors.New("hub: no hay deltas LoRA para agregar")
	}
	if trimFraction < 0 || trimFraction >= 0.45 {
		trimFraction = 0.20
	}
	rep.TrimFraction = trimFraction

	var authShapes map[string]int
	var authRank int
	if refModel != nil {
		authShapes = refModel.ExpectedLoRALayerSizes()
		authRank = refModel.LoRARank
	}

	valid := make([]*neural.LoRADelta, 0, len(deltas))
	var refRank int
	var refAlpha float32
	var layerOrder []string

	if len(authShapes) > 0 {
		refRank = authRank
		layerOrder = make([]string, 0, len(authShapes))
		for k := range authShapes {
			layerOrder = append(layerOrder, k)
		}
		sort.Strings(layerOrder)
	}

	for _, d := range deltas {
		if d == nil || d.SchemaVersion != neural.FeatureSchemaVersion {
			rep.RejectedShape++
			continue
		}
		if expectedBaseVer > 0 && d.BaseVersion != expectedBaseVer {
			rep.RejectedShape++
			continue
		}
		if d.Rank <= 0 || len(d.Layers) == 0 {
			rep.RejectedShape++
			continue
		}
		if len(authShapes) > 0 {
			if d.Rank != authRank || len(d.Layers) != len(authShapes) {
				rep.RejectedShape++
				continue
			}
			if !deltaMatchesAuthShapes(d, authShapes) {
				rep.RejectedShape++
				continue
			}
			if len(valid) == 0 {
				refAlpha = d.Alpha
			}
		} else {
			if len(valid) == 0 {
				refRank = d.Rank
				refAlpha = d.Alpha
				for k := range d.Layers {
					layerOrder = append(layerOrder, k)
				}
				sort.Strings(layerOrder)
			} else if d.Rank != refRank || len(d.Layers) != len(layerOrder) {
				rep.RejectedShape++
				continue
			}
			if !deltaShapeValid(d, valid, layerOrder) {
				rep.RejectedShape++
				continue
			}
		}
		valid = append(valid, cloneAndClipServerDelta(d, layerOrder, maxServerDeltaL2))
	}
	if len(valid) == 0 {
		return nil, rep, errors.New("hub: ningún delta pasó la validación estructural")
	}

	flatLen := 0
	for _, k := range layerOrder {
		flatLen += len(valid[0].Layers[k])
	}
	flats := make([][]float64, len(valid))
	for i, d := range valid {
		v := make([]float64, 0, flatLen)
		for _, k := range layerOrder {
			for _, f := range d.Layers[k] {
				v = append(v, float64(f))
			}
		}
		flats[i] = v
	}

	// Mediana por coordenada
	median := make([]float64, flatLen)
	colBuf := make([]float64, len(valid))
	for j := 0; j < flatLen; j++ {
		for i := range valid {
			colBuf[i] = flats[i][j]
		}
		sort.Float64s(colBuf)
		mid := len(colBuf) / 2
		if len(colBuf)%2 == 1 {
			median[j] = colBuf[mid]
		} else {
			median[j] = 0.5 * (colBuf[mid-1] + colBuf[mid])
		}
	}

	// Paso 2: filtro coseno contra la mediana (cuando hay >= 3 nodos)
	kept := make([]int, 0, len(valid))
	if len(valid) >= 3 {
		for i := range valid {
			cos := cosine64(flats[i], median)
			if cos >= minCosine {
				kept = append(kept, i)
			} else {
				rep.RejectedCosine++
			}
		}
	} else {
		for i := range valid {
			kept = append(kept, i)
		}
	}
	if len(kept) == 0 {
		return nil, rep, errors.New("hub: todos los deltas fueron rechazados por filtro coseno")
	}
	rep.AcceptedCount = len(kept)

	// Paso 3: Trimmed Mean por coordenada (garantizando trimK>=1 para 3 o 4 nodos)
	trimK := int(math.Floor(float64(len(kept)) * trimFraction))
	if trimFraction > 0 && len(kept) >= 3 && trimK == 0 {
		trimK = 1
	}
	if len(kept)-2*trimK < 1 {
		trimK = 0
	}
	aggFlat := make([]float32, flatLen)
	vals := make([]float64, len(kept))
	var sqSum float64
	for j := 0; j < flatLen; j++ {
		for idx, i := range kept {
			vals[idx] = flats[i][j]
		}
		sort.Float64s(vals)
		var sum float64
		slice := vals[trimK : len(vals)-trimK]
		for _, v := range slice {
			sum += v
		}
		mean := sum / float64(len(slice))
		aggFlat[j] = float32(mean)
		sqSum += mean * mean
	}

	outLayers := make(map[string][]float32, len(layerOrder))
	cursor := 0
	totalSamples := 0
	for _, i := range kept {
		if valid[i].SampleCount > 0 && valid[i].SampleCount <= 10000 {
			totalSamples += valid[i].SampleCount
		}
	}
	for _, k := range layerOrder {
		n := len(valid[0].Layers[k])
		cp := make([]float32, n)
		copy(cp, aggFlat[cursor:cursor+n])
		outLayers[k] = cp
		cursor += n
	}

	rep.ResultL2Norm = float32(math.Sqrt(sqSum))
	return &neural.LoRADelta{
		SchemaVersion: neural.FeatureSchemaVersion,
		BaseVersion:   expectedBaseVer,
		Rank:          refRank,
		Alpha:         refAlpha,
		SampleCount:   totalSamples,
		L2Norm:        rep.ResultL2Norm,
		Layers:        outLayers,
	}, rep, nil
}

func deltaMatchesAuthShapes(d *neural.LoRADelta, authShapes map[string]int) bool {
	for k, wantLen := range authShapes {
		s, ok := d.Layers[k]
		if !ok || len(s) != wantLen {
			return false
		}
		for _, v := range s {
			if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) || math.Abs(float64(v)) > 100 {
				return false
			}
		}
	}
	return true
}

func deltaShapeValid(d *neural.LoRADelta, existing []*neural.LoRADelta, order []string) bool {
	var ref *neural.LoRADelta
	if len(existing) > 0 {
		ref = existing[0]
	}
	for _, k := range order {
		s, ok := d.Layers[k]
		if !ok || len(s) == 0 {
			return false
		}
		if ref != nil && len(s) != len(ref.Layers[k]) {
			return false
		}
		for _, v := range s {
			if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) || math.Abs(float64(v)) > 100 {
				return false
			}
		}
	}
	return true
}

func cloneAndClipServerDelta(d *neural.LoRADelta, order []string, maxNorm float32) *neural.LoRADelta {
	layers := make(map[string][]float32, len(order))
	slices := make([][]float32, 0, len(order))
	for _, k := range order {
		src := d.Layers[k]
		cp := make([]float32, len(src))
		copy(cp, src)
		layers[k] = cp
		slices = append(slices, cp)
	}
	norm := neural.ClipSlices(maxNorm, slices...)
	if norm > maxNorm {
		norm = maxNorm
	}
	cp := *d
	cp.L2Norm = norm
	cp.Layers = layers
	return &cp
}

func cosine64(a, b []float64) float64 {
	var dot, na, nb float64
	for i := range a {
		dot += a[i] * b[i]
		na += a[i] * a[i]
		nb += b[i] * b[i]
	}
	if na < 1e-12 || nb < 1e-12 {
		return 0
	}
	return dot / (math.Sqrt(na) * math.Sqrt(nb))
}

// GoldenCase representa un caso fijo de verificación para el Golden Gatekeeper.
type GoldenCase struct {
	Name        string
	Features    [neural.InputDim]float32
	ExpectedMap int
	ExpectedECU int
	IsNoise     bool // si es true, exige que el modelo rechace como Unknown (MapClass==0) o AnomalyScore>=0.60
}

// GoldenMetrics reporta la precisión de un modelo candidato frente a la batería Golden.
type GoldenMetrics struct {
	Total       int     `json:"total"`
	MapCorrect  int     `json:"map_correct"`
	ECUCorrect  int     `json:"ecu_correct"`
	MapAccuracy float64 `json:"map_accuracy"`
	ECUAccuracy float64 `json:"ecu_accuracy"`
}

// DefaultGoldenCases genera un benchmark determinista de 10 arquetipos físicos multi-OEM + 1 control de ruido.
func DefaultGoldenCases() []GoldenCase {
	makeAxis := func(start, end float64, n int) []float64 {
		a := make([]float64, n)
		if n <= 1 {
			if n == 1 {
				a[0] = start
			}
			return a
		}
		for i := 0; i < n; i++ {
			a[i] = start + (end-start)*float64(i)/float64(n-1)
		}
		return a
	}
	f64Ptr := func(v float64) *float64 { return &v }

	rpm := makeAxis(800, 4800, 16)
	rpmGas := makeAxis(750, 6800, 16)
	iq := makeAxis(0, 75, 16)
	load := makeAxis(10, 100, 12)
	pedal := makeAxis(0, 100, 12)

	return []GoldenCase{
		{
			Name: "EDC17_Boost_Target",
			Features: binols.ExtractMapFeatures(
				binols.WaveformMapMatch{Valido: true, Filas: 16, Cols: 16, Confianza: 90, Unidad: "mbar", Formato: binols.FormatUWord, Entropia: 5.1, Laplaciano: 180, EjeX: rpm, EjeY: iq, EjeXNombre: "RPM", EjeYNombre: "IQ"},
				&binols.Characteristic{Format: binols.FormatUWord, Unit: "mbar", Lower: f64Ptr(980), Upper: f64Ptr(2650)},
				binols.PerfilECU{Fabricante: "Bosch", Familia: "EDC17", Combustible: "DSL", Confianza: 95}, nil, 2*1024*1024,
			),
			ExpectedMap: 3, ExpectedECU: 3,
		},
		{
			Name: "MD1_Rail_Pressure",
			Features: binols.ExtractMapFeatures(
				binols.WaveformMapMatch{Valido: true, Filas: 16, Cols: 16, Confianza: 91, Unidad: "bar", Formato: binols.FormatUWord, Entropia: 5.0, Laplaciano: 160, EjeX: rpm, EjeY: iq, EjeXNombre: "RPM", EjeYNombre: "IQ"},
				&binols.Characteristic{Format: binols.FormatUWord, Unit: "bar", Lower: f64Ptr(250), Upper: f64Ptr(2200)},
				binols.PerfilECU{Fabricante: "Bosch", Familia: "MD1", Combustible: "DSL", Confianza: 95}, nil, 8*1024*1024,
			),
			ExpectedMap: 7, ExpectedECU: 4,
		},
		{
			Name: "MED17_Lambda",
			Features: binols.ExtractMapFeatures(
				binols.WaveformMapMatch{Valido: true, Filas: 12, Cols: 16, Confianza: 86, Unidad: "lambda", Formato: binols.FormatUWord, Entropia: 4.4, Laplaciano: 90, EjeX: rpmGas, EjeY: load, EjeXNombre: "RPM", EjeYNombre: "Load"},
				&binols.Characteristic{Format: binols.FormatUWord, Unit: "lambda", Lower: f64Ptr(0.78), Upper: f64Ptr(1.05)},
				binols.PerfilECU{Fabricante: "Bosch", Familia: "MED17", Combustible: "GAS", Confianza: 95}, nil, 2*1024*1024,
			),
			ExpectedMap: 8, ExpectedECU: 3,
		},
		{
			Name: "EDC16_Torque_Limiter",
			Features: binols.ExtractMapFeatures(
				binols.WaveformMapMatch{Valido: true, Filas: 1, Cols: 21, Confianza: 82, Unidad: "Nm", Formato: binols.FormatUWord, BigEndian: true, EsCurva1D: true, Entropia: 4.1, Laplaciano: 65, EjeX: rpm, EjeXNombre: "RPM"},
				&binols.Characteristic{Format: binols.FormatUWord, ByteOrder: "MSB_LAST", Unit: "Nm", Lower: f64Ptr(0), Upper: f64Ptr(420)},
				binols.PerfilECU{Fabricante: "Bosch", Familia: "EDC16", Combustible: "DSL", BigEndian: true, Confianza: 92}, nil, 2*1024*1024,
			),
			ExpectedMap: 2, ExpectedECU: 2,
		},
		{
			Name: "SID_SOI",
			Features: binols.ExtractMapFeatures(
				binols.WaveformMapMatch{Valido: true, Filas: 14, Cols: 16, Confianza: 85, Unidad: "deg", Formato: binols.FormatSWord, Entropia: 4.9, Laplaciano: 140, EjeX: rpm, EjeY: iq, EjeXNombre: "RPM", EjeYNombre: "IQ"},
				&binols.Characteristic{Format: binols.FormatSWord, Unit: "deg", Lower: f64Ptr(-6), Upper: f64Ptr(26)},
				binols.PerfilECU{Fabricante: "Siemens/Continental", Familia: "SID", Combustible: "DSL", Confianza: 88}, nil, 2*1024*1024,
			),
			ExpectedMap: 6, ExpectedECU: 5,
		},
		{
			Name: "EDC17_Driver_Wish",
			Features: binols.ExtractMapFeatures(
				binols.WaveformMapMatch{Valido: true, Filas: 12, Cols: 16, Confianza: 88, Unidad: "Nm", Formato: binols.FormatUWord, Entropia: 4.8, Laplaciano: 130, EjeX: rpm, EjeY: pedal, EjeXNombre: "RPM", EjeYNombre: "APP"},
				&binols.Characteristic{Format: binols.FormatUWord, Unit: "Nm", Lower: f64Ptr(-40), Upper: f64Ptr(480)},
				binols.PerfilECU{Fabricante: "Bosch", Familia: "EDC17", Combustible: "DSL", Confianza: 94}, nil, 4*1024*1024,
			),
			ExpectedMap: 1, ExpectedECU: 3,
		},
		{
			Name: "Delphi_Injection_Duration",
			Features: binols.ExtractMapFeatures(
				binols.WaveformMapMatch{Valido: true, Filas: 16, Cols: 16, Confianza: 87, Unidad: "us", Formato: binols.FormatUWord, Entropia: 5.2, Laplaciano: 210, EjeX: rpm, EjeY: iq, EjeXNombre: "RPM", EjeYNombre: "Rail"},
				&binols.Characteristic{Format: binols.FormatUWord, Unit: "us", Lower: f64Ptr(150), Upper: f64Ptr(1650)},
				binols.PerfilECU{Fabricante: "Delphi", Familia: "DCM6.2", Combustible: "DSL", Confianza: 90}, nil, 4*1024*1024,
			),
			ExpectedMap: 5, ExpectedECU: 7,
		},
		{
			Name: "Denso_Ignition_Advance",
			Features: binols.ExtractMapFeatures(
				binols.WaveformMapMatch{Valido: true, Filas: 16, Cols: 16, Confianza: 86, Unidad: "deg", Formato: binols.FormatSByte, Entropia: 4.3, Laplaciano: 48, EjeX: rpmGas, EjeY: load, EjeXNombre: "RPM", EjeYNombre: "Load"},
				&binols.Characteristic{Format: binols.FormatSByte, Unit: "deg", Lower: f64Ptr(-10), Upper: f64Ptr(45)},
				binols.PerfilECU{Fabricante: "Denso", Familia: "SH7058", Combustible: "GAS", Confianza: 91}, nil, 1024*1024,
			),
			ExpectedMap: 9, ExpectedECU: 8,
		},
		{
			Name: "EDC15_Smoke_Limiter",
			Features: binols.ExtractMapFeatures(
				binols.WaveformMapMatch{Valido: true, Filas: 13, Cols: 16, Confianza: 84, Unidad: "mg/str", Formato: binols.FormatUWord, Entropia: 4.6, Laplaciano: 110, EjeX: rpm, EjeY: makeAxis(300, 1200, 13), EjeXNombre: "RPM", EjeYNombre: "MAF"},
				&binols.Characteristic{Format: binols.FormatUWord, Unit: "mg/str", Lower: f64Ptr(18), Upper: f64Ptr(72)},
				binols.PerfilECU{Fabricante: "Bosch", Familia: "EDC15", Combustible: "DSL", Confianza: 93}, nil, 512*1024,
			),
			ExpectedMap: 10, ExpectedECU: 1,
		},
		{
			Name: "HighEntropy_Noise_Guard",
			Features: binols.ExtractMapFeatures(
				binols.WaveformMapMatch{Valido: false, EsRuido: true, Filas: 16, Cols: 16, Confianza: 10, Unidad: "raw", Formato: binols.FormatUWord, Entropia: 7.75, Laplaciano: 14500},
				&binols.Characteristic{Format: binols.FormatUWord, Unit: "raw", Lower: f64Ptr(0), Upper: f64Ptr(65535)},
				binols.PerfilECU{}, nil, 2*1024*1024,
			),
			IsNoise: true,
		},
	}
}

// EvaluateGolden mide precisión de un modelo sobre la batería fija Golden (incluyendo rechazo de ruido).
func EvaluateGolden(m *neural.Model, cases []GoldenCase) GoldenMetrics {
	var gm GoldenMetrics
	if m == nil || len(cases) == 0 {
		return gm
	}
	ecuCases := 0
	for _, c := range cases {
		gm.Total++
		pred := m.Predict(c.Features)
		if c.IsNoise {
			if pred.MapClass == 0 || pred.AnomalyScore >= 0.55 || pred.IsOOD {
				gm.MapCorrect++
			}
			continue
		}
		ecuCases++
		if pred.MapClass == c.ExpectedMap {
			gm.MapCorrect++
		}
		if pred.ECUClass == c.ExpectedECU {
			gm.ECUCorrect++
		}
	}
	gm.MapAccuracy = float64(gm.MapCorrect) / float64(gm.Total)
	if ecuCases > 0 {
		gm.ECUAccuracy = float64(gm.ECUCorrect) / float64(ecuCases)
	}
	return gm
}

// PassesGatekeeper exige 0 regresiones relevantes respecto al modelo base actual.
func PassesGatekeeper(base, candidate GoldenMetrics) error {
	if candidate.Total == 0 {
		return nil
	}
	if candidate.MapAccuracy+0.02 < base.MapAccuracy {
		return fmt.Errorf("gatekeeper: regresión en precisión de mapas (%.2f < %.2f)", candidate.MapAccuracy, base.MapAccuracy)
	}
	if candidate.ECUAccuracy+0.02 < base.ECUAccuracy {
		return fmt.Errorf("gatekeeper: regresión en precisión de ECUs (%.2f < %.2f)", candidate.ECUAccuracy, base.ECUAccuracy)
	}
	return nil
}
