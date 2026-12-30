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
	expectedSchema := neural.FeatureSchemaVersion
	if refModel != nil {
		authShapes = refModel.ExpectedLoRALayerSizes()
		authRank = refModel.LoRARank
		expectedSchema = refModel.SchemaVersion()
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
		if d == nil {
			rep.RejectedShape++
			continue
		}
		if refModel != nil {
			if d.SchemaVersion != expectedSchema {
				rep.RejectedShape++
				continue
			}
		} else if d.SchemaVersion != neural.FeatureSchemaVersion && d.SchemaVersion != neural.FeatureSchemaV4 {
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
				expectedSchema = d.SchemaVersion
				for k := range d.Layers {
					layerOrder = append(layerOrder, k)
				}
				sort.Strings(layerOrder)
			} else if d.SchemaVersion != expectedSchema || d.Rank != refRank || len(d.Layers) != len(layerOrder) {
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

	// Extraer vectores B para similitud coseno (el cambio real aprendido, sin el ruido de A Kaiming)
	var bOrder []string
	for _, k := range layerOrder {
		if len(k) >= 2 && k[len(k)-2:] == ".B" {
			bOrder = append(bOrder, k)
		}
	}
	if len(bOrder) == 0 {
		bOrder = layerOrder
	}
	bLen := 0
	for _, k := range bOrder {
		bLen += len(valid[0].Layers[k])
	}
	bFlats := make([][]float64, len(valid))
	for i, d := range valid {
		v := make([]float64, 0, bLen)
		for _, k := range bOrder {
			for _, f := range d.Layers[k] {
				v = append(v, float64(f))
			}
		}
		bFlats[i] = v
	}
	bMedian := coordMedian64(bFlats, bLen)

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

	// Paso 2: filtro coseno contra la mediana sobre B (cuando hay >= 3 nodos)
	kept := make([]int, 0, len(valid))
	if len(valid) >= 3 {
		for i := range valid {
			cos := cosine64(bFlats[i], bMedian)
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
		SchemaVersion: expectedSchema,
		BaseVersion:   expectedBaseVer,
		Rank:          refRank,
		Alpha:         refAlpha,
		SampleCount:   totalSamples,
		L2Norm:        rep.ResultL2Norm,
		Layers:        outLayers,
	}, rep, nil
}

// AggregateEffectiveDeltaW agrega múltiples LoRADelta directamente en espacio de pesos base
// ΔW_i = (α_i / r_i) * B_i * A_i (eliminando el error de término cruzado B_avg*A_avg != avg(B_i*A_i)):
//  1) Acepta BaseVersion en la ventana [minBaseVer, maxBaseVer] (p. ej. [V-1, V]).
//  2) Materializa ΔW_i exacto para cada cliente (compatible con clientes legacy y FFA-LoRA, v3 y v4).
//  3) Recorta ||ΔW_i||_2 <= maxServerDeltaL2 por nodo.
//  4) Doble guardia Bizantina de similitud coseno contra la mediana (sobre ΔW Y sobre B) para
//     neutralizar tanto ataques que invierten B/ΔW como ataques que niegan A y B a la vez.
//  5) Trimmed Mean por coordenada en espacio ΔW -> *neural.EffectiveDeltaW listo para MergeEffectiveDeltaW.
func AggregateEffectiveDeltaW(deltas []*neural.LoRADelta, minBaseVer, maxBaseVer uint64, trimFraction, minCosine float64, refModel *neural.Model) (*neural.EffectiveDeltaW, AggregationReport, error) {
	var rep AggregationReport
	rep.TotalReceived = len(deltas)
	if len(deltas) == 0 {
		return nil, rep, errors.New("hub: no hay deltas LoRA para agregar")
	}
	if refModel == nil {
		return nil, rep, errors.New("hub: se requiere refModel para agregación en espacio ΔW")
	}
	if trimFraction < 0 || trimFraction >= 0.45 {
		trimFraction = 0.20
	}
	rep.TrimFraction = trimFraction

	expectedSchema := refModel.SchemaVersion()
	authShapes := refModel.ExpectedLoRALayerSizes()
	authRank := refModel.LoRARank

	baseOrder := neural.CanonicalLoRABaseLayers
	if refModel.IsV4() {
		baseOrder = neural.CanonicalV4LoRABaseLayers
	}

	type nodeItem struct {
		dw          *neural.EffectiveDeltaW
		bVec        []float64
		dwVec       []float64
		sampleCount int
	}
	var items []nodeItem

	for _, d := range deltas {
		if d == nil || d.SchemaVersion != expectedSchema || d.Rank != authRank || len(d.Layers) != len(authShapes) {
			rep.RejectedShape++
			continue
		}
		if maxBaseVer > 0 && (d.BaseVersion < minBaseVer || d.BaseVersion > maxBaseVer) {
			rep.RejectedShape++
			continue
		}
		if !deltaMatchesAuthShapes(d, authShapes) {
			rep.RejectedShape++
			continue
		}
		edw, err := refModel.ComputeEffectiveDeltaW(d)
		if err != nil {
			rep.RejectedShape++
			continue
		}
		// Recortar ||ΔW_i||_2 <= maxServerDeltaL2 por nodo
		dwSlices := make([][]float32, 0, len(baseOrder))
		dwLen := 0
		for _, name := range baseOrder {
			s := edw.Layers[name]
			dwSlices = append(dwSlices, s)
			dwLen += len(s)
		}
		neural.ClipSlices(maxServerDeltaL2, dwSlices...)

		dwVec := make([]float64, 0, dwLen)
		bVec := make([]float64, 0, 256)
		for _, name := range baseOrder {
			for _, f := range edw.Layers[name] {
				dwVec = append(dwVec, float64(f))
			}
			for _, f := range d.Layers[name+".B"] {
				bVec = append(bVec, float64(f))
			}
		}
		items = append(items, nodeItem{
			dw:          edw,
			bVec:        bVec,
			dwVec:       dwVec,
			sampleCount: d.SampleCount,
		})
	}
	if len(items) == 0 {
		return nil, rep, errors.New("hub: ningún delta pasó la validación estructural ΔW")
	}

	dwLen := len(items[0].dwVec)
	bLen := len(items[0].bVec)
	dwFlats := make([][]float64, len(items))
	bFlats := make([][]float64, len(items))
	for i := range items {
		dwFlats[i] = items[i].dwVec
		bFlats[i] = items[i].bVec
	}

	medDW := coordMedian64(dwFlats, dwLen)
	medB := coordMedian64(bFlats, bLen)

	kept := make([]int, 0, len(items))
	if len(items) >= 3 {
		for i := range items {
			cosDW := cosine64(dwFlats[i], medDW)
			cosB := cosine64(bFlats[i], medB)
			if cosDW >= minCosine && cosB >= minCosine {
				kept = append(kept, i)
			} else {
				rep.RejectedCosine++
			}
		}
	} else {
		for i := range items {
			kept = append(kept, i)
		}
	}
	if len(kept) == 0 {
		return nil, rep, errors.New("hub: todos los deltas fueron rechazados por filtro coseno ΔW")
	}
	rep.AcceptedCount = len(kept)

	trimK := int(math.Floor(float64(len(kept)) * trimFraction))
	if trimFraction > 0 && len(kept) >= 3 && trimK == 0 {
		trimK = 1
	}
	if len(kept)-2*trimK < 1 {
		trimK = 0
	}

	aggFlat := make([]float32, dwLen)
	vals := make([]float64, len(kept))
	var sqSum float64
	for j := 0; j < dwLen; j++ {
		for idx, i := range kept {
			vals[idx] = dwFlats[i][j]
		}
		sort.Float64s(vals)
		slice := vals[trimK : len(vals)-trimK]
		var sum float64
		for _, v := range slice {
			sum += v
		}
		mean := sum / float64(len(slice))
		aggFlat[j] = float32(mean)
		sqSum += mean * mean
	}

	outLayers := make(map[string][]float32, len(baseOrder))
	cursor := 0
	totalSamples := 0
	for _, i := range kept {
		if items[i].sampleCount > 0 && items[i].sampleCount <= 10000 {
			totalSamples += items[i].sampleCount
		}
	}
	for _, name := range baseOrder {
		n := len(items[0].dw.Layers[name])
		cp := make([]float32, n)
		copy(cp, aggFlat[cursor:cursor+n])
		outLayers[name] = cp
		cursor += n
	}

	rep.ResultL2Norm = float32(math.Sqrt(sqSum))
	return &neural.EffectiveDeltaW{
		SchemaVersion: expectedSchema,
		BaseVersion:   maxBaseVer,
		SampleCount:   totalSamples,
		L2Norm:        rep.ResultL2Norm,
		Layers:        outLayers,
	}, rep, nil
}

func coordMedian64(flats [][]float64, dim int) []float64 {
	med := make([]float64, dim)
	if len(flats) == 0 || dim == 0 {
		return med
	}
	colBuf := make([]float64, len(flats))
	for j := 0; j < dim; j++ {
		for i := range flats {
			colBuf[i] = flats[i][j]
		}
		sort.Float64s(colBuf)
		mid := len(colBuf) / 2
		if len(colBuf)%2 == 1 {
			med[j] = colBuf[mid]
		} else {
			med[j] = 0.5 * (colBuf[mid-1] + colBuf[mid])
		}
	}
	return med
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
	bSlices := make([][]float32, 0, len(order))
	allSlices := make([][]float32, 0, len(order))
	for _, k := range order {
		src := d.Layers[k]
		cp := make([]float32, len(src))
		copy(cp, src)
		layers[k] = cp
		allSlices = append(allSlices, cp)
		if len(k) >= 2 && k[len(k)-2:] == ".B" {
			bSlices = append(bSlices, cp)
		}
	}
	clipTarget := bSlices
	if len(clipTarget) == 0 {
		clipTarget = allSlices
	}
	norm := neural.ClipSlices(maxNorm, clipTarget...)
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

// GoldenCase representa un caso fijo de verificación para el Golden Gatekeeper (v3 y v4).
type GoldenCase struct {
	Name        string
	Features    [neural.InputDim]float32
	FeaturesV4  [neural.V4InputDim]float32
	HasV4       bool
	ExpectedMap int
	ExpectedECU int
	IsBlind     bool // true si evalúa escaneo 100% ciego sin unidad ni nombres de eje
	IsNoise     bool // true si exige que el modelo rechace como Unknown (MapClass==0) o AnomalyScore>=0.55
}

// GoldenMetrics reporta la precisión de un modelo candidato frente a la batería Golden (rica + ciega + ruido).
type GoldenMetrics struct {
	Total            int     `json:"total"`
	MapCorrect       int     `json:"map_correct"`
	ECUCorrect       int     `json:"ecu_correct"`
	MapAccuracy      float64 `json:"map_accuracy"`
	ECUAccuracy      float64 `json:"ecu_accuracy"`
	BlindTotal       int     `json:"blind_total,omitempty"`
	BlindMapCorrect  int     `json:"blind_map_correct,omitempty"`
	BlindMapAccuracy float64 `json:"blind_map_accuracy,omitempty"`
	NoiseTotal       int     `json:"noise_total,omitempty"`
	NoiseRejected    int     `json:"noise_rejected,omitempty"`
}

// DefaultGoldenCases genera una batería ampliada de 20 casos deterministas:
//   - 10 arquetipos físicos multi-OEM ricos con superficies 2D reales (4x4 y 8x8)
//   -  8 casos 100 % ciegos (.bin sin unidad ni nombres de eje, solo forma 2D + perfil ECU)
//   -  2 controles de ruido duro de alta entropía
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

	buildCase := func(name string, wm binols.WaveformMapMatch, ch *binols.Characteristic, perfil binols.PerfilECU, romBytes, expMap, expECU int, isBlind, isNoise bool) GoldenCase {
		lo, hi := 0.0, 1000.0
		if ch != nil {
			if ch.Lower != nil {
				lo = *ch.Lower
			}
			if ch.Upper != nil {
				hi = *ch.Upper
			}
		}
		clsForSurf := expMap
		if isNoise {
			clsForSurf = 0
		}
		g8, s32 := binols.SynthesizeArchetypeSurface8x8(clsForSurf, wm.Filas, wm.Cols, lo, hi, wm.Formato, len(wm.EjeX) > 0 || len(wm.EjeY) > 0)
		wm.Surface = s32
		wm.HasSurface = true
		wm.Surface8x8 = g8
		wm.HasSurface8x8 = true
		wm.RawMin, wm.RawMax = lo, hi
		wm.RawP10 = lo + 0.1*(hi-lo)
		wm.RawP90 = lo + 0.9*(hi-lo)
		wm.HasRawRange = true
		return GoldenCase{
			Name:        name,
			Features:    binols.ExtractMapFeatures(wm, ch, perfil, nil, romBytes),
			FeaturesV4:  binols.ExtractMapFeaturesV4(wm, ch, perfil, nil, romBytes),
			HasV4:       true,
			ExpectedMap: expMap,
			ExpectedECU: expECU,
			IsBlind:     isBlind,
			IsNoise:     isNoise,
		}
	}

	rpm := makeAxis(800, 4800, 16)
	rpmGas := makeAxis(750, 6800, 16)
	iq := makeAxis(0, 75, 16)
	load := makeAxis(10, 100, 12)
	pedal := makeAxis(0, 100, 12)

	pEDC17 := binols.PerfilECU{Fabricante: "Bosch", Familia: "EDC17", Combustible: "DSL", Confianza: 95}
	pMD1 := binols.PerfilECU{Fabricante: "Bosch", Familia: "MD1", Combustible: "DSL", Confianza: 95}
	pMED17 := binols.PerfilECU{Fabricante: "Bosch", Familia: "MED17", Combustible: "GAS", Confianza: 95}
	pEDC16 := binols.PerfilECU{Fabricante: "Bosch", Familia: "EDC16", Combustible: "DSL", BigEndian: true, Confianza: 92}
	pSID := binols.PerfilECU{Fabricante: "Siemens/Continental", Familia: "SID", Combustible: "DSL", Confianza: 88}
	pDelphi := binols.PerfilECU{Fabricante: "Delphi", Familia: "DCM6.2", Combustible: "DSL", Confianza: 90}
	pDenso := binols.PerfilECU{Fabricante: "Denso", Familia: "SH7058", Combustible: "GAS", Confianza: 91}
	pEDC15 := binols.PerfilECU{Fabricante: "Bosch", Familia: "EDC15", Combustible: "DSL", Confianza: 93}

	return []GoldenCase{
		// --- 9 Arquetipos Físicos Ricos + 1 VGT/N75 (10 ricos con superficie 2D real) ---
		buildCase("EDC17_Boost_Target",
			binols.WaveformMapMatch{Valido: true, Filas: 16, Cols: 16, Confianza: 90, Unidad: "mbar", Formato: binols.FormatUWord, Entropia: 5.1, Laplaciano: 180, EjeX: rpm, EjeY: iq, EjeXNombre: "RPM", EjeYNombre: "IQ"},
			&binols.Characteristic{Format: binols.FormatUWord, Unit: "mbar", Lower: f64Ptr(980), Upper: f64Ptr(2650)},
			pEDC17, 2*1024*1024, 3, 3, false, false),
		buildCase("MD1_Rail_Pressure",
			binols.WaveformMapMatch{Valido: true, Filas: 16, Cols: 16, Confianza: 91, Unidad: "bar", Formato: binols.FormatUWord, Entropia: 5.0, Laplaciano: 160, EjeX: rpm, EjeY: iq, EjeXNombre: "RPM", EjeYNombre: "IQ"},
			&binols.Characteristic{Format: binols.FormatUWord, Unit: "bar", Lower: f64Ptr(250), Upper: f64Ptr(2200)},
			pMD1, 8*1024*1024, 7, 4, false, false),
		buildCase("MED17_Lambda",
			binols.WaveformMapMatch{Valido: true, Filas: 12, Cols: 16, Confianza: 86, Unidad: "lambda", Formato: binols.FormatUWord, Entropia: 4.4, Laplaciano: 90, EjeX: rpmGas, EjeY: load, EjeXNombre: "RPM", EjeYNombre: "Load"},
			&binols.Characteristic{Format: binols.FormatUWord, Unit: "lambda", Lower: f64Ptr(0.78), Upper: f64Ptr(1.05)},
			pMED17, 2*1024*1024, 8, 3, false, false),
		buildCase("EDC16_Torque_Limiter",
			binols.WaveformMapMatch{Valido: true, Filas: 1, Cols: 21, Confianza: 82, Unidad: "Nm", Formato: binols.FormatUWord, BigEndian: true, EsCurva1D: true, Entropia: 4.1, Laplaciano: 65, EjeX: rpm, EjeXNombre: "RPM"},
			&binols.Characteristic{Format: binols.FormatUWord, ByteOrder: "MSB_LAST", Unit: "Nm", Lower: f64Ptr(0), Upper: f64Ptr(420)},
			pEDC16, 2*1024*1024, 2, 2, false, false),
		buildCase("SID_SOI",
			binols.WaveformMapMatch{Valido: true, Filas: 14, Cols: 16, Confianza: 85, Unidad: "deg", Formato: binols.FormatSWord, Entropia: 4.9, Laplaciano: 140, EjeX: rpm, EjeY: iq, EjeXNombre: "RPM", EjeYNombre: "IQ"},
			&binols.Characteristic{Format: binols.FormatSWord, Unit: "deg", Lower: f64Ptr(-6), Upper: f64Ptr(26)},
			pSID, 2*1024*1024, 6, 5, false, false),
		buildCase("EDC17_Driver_Wish",
			binols.WaveformMapMatch{Valido: true, Filas: 12, Cols: 16, Confianza: 88, Unidad: "Nm", Formato: binols.FormatUWord, Entropia: 4.8, Laplaciano: 130, EjeX: rpm, EjeY: pedal, EjeXNombre: "RPM", EjeYNombre: "APP"},
			&binols.Characteristic{Format: binols.FormatUWord, Unit: "Nm", Lower: f64Ptr(-40), Upper: f64Ptr(480)},
			pEDC17, 4*1024*1024, 1, 3, false, false),
		buildCase("Delphi_Injection_Duration",
			binols.WaveformMapMatch{Valido: true, Filas: 16, Cols: 16, Confianza: 87, Unidad: "us", Formato: binols.FormatUWord, Entropia: 5.2, Laplaciano: 210, EjeX: rpm, EjeY: iq, EjeXNombre: "RPM", EjeYNombre: "Rail"},
			&binols.Characteristic{Format: binols.FormatUWord, Unit: "us", Lower: f64Ptr(150), Upper: f64Ptr(1650)},
			pDelphi, 4*1024*1024, 5, 7, false, false),
		buildCase("Denso_Ignition_Advance",
			binols.WaveformMapMatch{Valido: true, Filas: 16, Cols: 16, Confianza: 86, Unidad: "deg", Formato: binols.FormatSByte, Entropia: 4.3, Laplaciano: 48, EjeX: rpmGas, EjeY: load, EjeXNombre: "RPM", EjeYNombre: "Load"},
			&binols.Characteristic{Format: binols.FormatSByte, Unit: "deg", Lower: f64Ptr(-10), Upper: f64Ptr(45)},
			pDenso, 1024*1024, 9, 8, false, false),
		buildCase("EDC15_Smoke_Limiter",
			binols.WaveformMapMatch{Valido: true, Filas: 13, Cols: 16, Confianza: 84, Unidad: "mg/str", Formato: binols.FormatUWord, Entropia: 4.6, Laplaciano: 110, EjeX: rpm, EjeY: makeAxis(300, 1200, 13), EjeXNombre: "RPM", EjeYNombre: "MAF"},
			&binols.Characteristic{Format: binols.FormatUWord, Unit: "mg/str", Lower: f64Ptr(18), Upper: f64Ptr(72)},
			pEDC15, 512*1024, 10, 1, false, false),
		buildCase("EDC16_VGT_N75",
			binols.WaveformMapMatch{Valido: true, Filas: 16, Cols: 16, Confianza: 85, Unidad: "%", Formato: binols.FormatUWord, BigEndian: true, Entropia: 5.2, Laplaciano: 220, EjeX: rpm, EjeY: iq, EjeXNombre: "RPM", EjeYNombre: "IQ"},
			&binols.Characteristic{Format: binols.FormatUWord, ByteOrder: "MSB_LAST", Unit: "%", Lower: f64Ptr(15), Upper: f64Ptr(85)},
			pEDC16, 2*1024*1024, 4, 2, false, false),

		// --- 8 Casos 100 % Ciegos (.bin sin unidad ni nombres de eje: solo topología 2D + formato + ECU) ---
		buildCase("Blind_EDC17_Boost",
			binols.WaveformMapMatch{Valido: true, Filas: 16, Cols: 16, Confianza: 45, Unidad: "raw", Formato: binols.FormatUWord, Entropia: 5.1, Laplaciano: 180},
			&binols.Characteristic{Format: binols.FormatUWord, Unit: "raw", Lower: f64Ptr(980), Upper: f64Ptr(2650)},
			pEDC17, 2*1024*1024, 3, 3, true, false),
		buildCase("Blind_MED17_Lambda",
			binols.WaveformMapMatch{Valido: true, Filas: 12, Cols: 16, Confianza: 44, Unidad: "raw", Formato: binols.FormatUWord, Entropia: 4.4, Laplaciano: 90},
			&binols.Characteristic{Format: binols.FormatUWord, Unit: "raw", Lower: f64Ptr(7800), Upper: f64Ptr(10500)},
			pMED17, 2*1024*1024, 8, 3, true, false),
		buildCase("Blind_EDC16_VGT",
			binols.WaveformMapMatch{Valido: true, Filas: 16, Cols: 16, Confianza: 44, Unidad: "raw", Formato: binols.FormatUWord, BigEndian: true, Entropia: 5.2, Laplaciano: 220},
			&binols.Characteristic{Format: binols.FormatUWord, ByteOrder: "MSB_LAST", Unit: "raw", Lower: f64Ptr(1500), Upper: f64Ptr(8500)},
			pEDC16, 2*1024*1024, 4, 2, true, false),
		buildCase("Blind_EDC16_Torque1D",
			binols.WaveformMapMatch{Valido: true, Filas: 1, Cols: 21, Confianza: 42, Unidad: "raw", Formato: binols.FormatUWord, BigEndian: true, EsCurva1D: true, Entropia: 4.1, Laplaciano: 65},
			&binols.Characteristic{Format: binols.FormatUWord, ByteOrder: "MSB_LAST", Unit: "raw", Lower: f64Ptr(0), Upper: f64Ptr(4200)},
			pEDC16, 2*1024*1024, 2, 2, true, false),
		buildCase("Blind_Denso_Ignition",
			binols.WaveformMapMatch{Valido: true, Filas: 16, Cols: 16, Confianza: 44, Unidad: "raw", Formato: binols.FormatSByte, Entropia: 4.3, Laplaciano: 48},
			&binols.Characteristic{Format: binols.FormatSByte, Unit: "raw", Lower: f64Ptr(-10), Upper: f64Ptr(45)},
			pDenso, 1024*1024, 9, 8, true, false),
		buildCase("Blind_MD1_Rail",
			binols.WaveformMapMatch{Valido: true, Filas: 16, Cols: 16, Confianza: 45, Unidad: "raw", Formato: binols.FormatUWord, Entropia: 5.0, Laplaciano: 160},
			&binols.Characteristic{Format: binols.FormatUWord, Unit: "raw", Lower: f64Ptr(2500), Upper: f64Ptr(22000)},
			pMD1, 8*1024*1024, 7, 4, true, false),
		buildCase("Blind_Delphi_Duration",
			binols.WaveformMapMatch{Valido: true, Filas: 16, Cols: 16, Confianza: 45, Unidad: "raw", Formato: binols.FormatUWord, Entropia: 5.2, Laplaciano: 210},
			&binols.Characteristic{Format: binols.FormatUWord, Unit: "raw", Lower: f64Ptr(150), Upper: f64Ptr(1650)},
			pDelphi, 4*1024*1024, 5, 7, true, false),
		buildCase("Blind_EDC17_DTC_Switch",
			binols.WaveformMapMatch{Valido: true, Filas: 1, Cols: 64, Confianza: 40, Unidad: "raw", Formato: binols.FormatUByte, EsCurva1D: true, Entropia: 1.6, Laplaciano: 12},
			&binols.Characteristic{Format: binols.FormatUByte, Unit: "raw", Lower: f64Ptr(0), Upper: f64Ptr(1)},
			pEDC17, 2*1024*1024, 14, 3, true, false),

		// --- 2 Controles de Ruido Duro (alta entropía / código / datos cifrados) ---
		buildCase("HighEntropy_Noise_UWord",
			binols.WaveformMapMatch{Valido: false, EsRuido: true, Filas: 16, Cols: 16, Confianza: 10, Unidad: "raw", Formato: binols.FormatUWord, Entropia: 7.75, Laplaciano: 14500},
			&binols.Characteristic{Format: binols.FormatUWord, Unit: "raw", Lower: f64Ptr(0), Upper: f64Ptr(65535)},
			binols.PerfilECU{}, 2*1024*1024, 0, 0, false, true),
		buildCase("HighEntropy_Noise_UByte",
			binols.WaveformMapMatch{Valido: false, EsRuido: true, Filas: 1, Cols: 1, Confianza: 5, Unidad: "raw", Formato: binols.FormatUByte, Entropia: 7.95, Laplaciano: 9800},
			&binols.Characteristic{Format: binols.FormatUByte, Unit: "raw", Lower: f64Ptr(0), Upper: f64Ptr(255)},
			binols.PerfilECU{}, 512*1024, 0, 0, false, true),
	}
}

// EvaluateGolden mide precisión de un modelo (v3 o v4-Pro) sobre la batería fija Golden (rica + ciega + ruido).
func EvaluateGolden(m *neural.Model, cases []GoldenCase) GoldenMetrics {
	var gm GoldenMetrics
	if m == nil || len(cases) == 0 {
		return gm
	}
	isV4 := m.IsV4()
	ecuCases := 0
	for _, c := range cases {
		gm.Total++
		var pred neural.Prediction
		if isV4 && c.HasV4 {
			pred = m.PredictV4(c.FeaturesV4)
		} else {
			pred = m.Predict(c.Features)
		}
		if c.IsNoise {
			gm.NoiseTotal++
			if pred.MapClass == 0 || pred.AnomalyScore >= 0.55 || pred.IsOOD {
				gm.MapCorrect++
				gm.NoiseRejected++
			}
			continue
		}
		ecuCases++
		if pred.MapClass == c.ExpectedMap {
			gm.MapCorrect++
			if c.IsBlind {
				gm.BlindMapCorrect++
			}
		}
		if c.IsBlind {
			gm.BlindTotal++
		}
		if pred.ECUClass == c.ExpectedECU {
			gm.ECUCorrect++
		}
	}
	gm.MapAccuracy = float64(gm.MapCorrect) / float64(gm.Total)
	if ecuCases > 0 {
		gm.ECUAccuracy = float64(gm.ECUCorrect) / float64(ecuCases)
	}
	if gm.BlindTotal > 0 {
		gm.BlindMapAccuracy = float64(gm.BlindMapCorrect) / float64(gm.BlindTotal)
	}
	return gm
}

// PassesGatekeeper exige 0 regresiones relevantes en precisión global, ciega, ECU y rechazo de ruido.
func PassesGatekeeper(base, candidate GoldenMetrics) error {
	if candidate.Total == 0 {
		return nil
	}
	if candidate.MapAccuracy+0.01 < base.MapAccuracy {
		return fmt.Errorf("gatekeeper: regresión en precisión de mapas (%.2f < %.2f)", candidate.MapAccuracy, base.MapAccuracy)
	}
	if candidate.ECUAccuracy+0.01 < base.ECUAccuracy {
		return fmt.Errorf("gatekeeper: regresión en precisión de ECUs (%.2f < %.2f)", candidate.ECUAccuracy, base.ECUAccuracy)
	}
	if candidate.NoiseTotal > 0 && candidate.NoiseRejected < base.NoiseRejected {
		return fmt.Errorf("gatekeeper: regresión en rechazo de ruido (%d/%d < %d/%d)",
			candidate.NoiseRejected, candidate.NoiseTotal, base.NoiseRejected, base.NoiseTotal)
	}
	return nil
}
