// Effective LoRA weight-space algebra (DeltaW = (alpha/rank) * B * A),
// damped server-side merging (eliminating FedAvg-LoRA cross-term drift),
// and local sharing lifecycle tracking for both v3 and v4 models.
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package neural

import (
	"fmt"
	"math"
)

// CanonicalLoRABaseLayers lista el orden canónico de las 9 capas base adaptables en Motor v3.
var CanonicalLoRABaseLayers = []string{
	"in", "res1", "res2", "res3", "res4", "ecu", "map", "fmt", "anom",
}

// EffectiveDeltaW representa los deltas ya materializados en espacio de pesos base (ΔW = (α/r) * B * A)
// por capa, eliminando por completo el error de término cruzado B_avg*A_avg != avg(B_i*A_i).
type EffectiveDeltaW struct {
	SchemaVersion uint16               `json:"schema_version"`
	BaseVersion   uint64               `json:"base_version"`
	SampleCount   int                  `json:"sample_count"`
	L2Norm        float32              `json:"l2_norm"`
	Layers        map[string][]float32 `json:"layers"`
}

// SchemaVersion devuelve la versión de esquema de entrada del modelo cargado (2=v3, 3=v4-Pro).
func (m *Model) SchemaVersion() uint16 {
	if m == nil {
		return FeatureSchemaVersion
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.v4 != nil {
		return FeatureSchemaV4
	}
	return FeatureSchemaVersion
}

// IsV4 devuelve true si el modelo usa la arquitectura de alta capacidad v4-Pro.
func (m *Model) IsV4() bool {
	if m == nil {
		return false
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.v4 != nil
}

// ParamCount devuelve el número total de parámetros entrenables base del modelo activo.
func (m *Model) ParamCount() int {
	if m == nil {
		return 0
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.v4 != nil {
		return m.v4.ParamCount()
	}
	total := 0
	for _, lin := range []*Linear{
		m.InProj, m.Res1, m.Res2, m.Res3, m.Res4,
		m.HeadECU, m.HeadMap, m.HeadFormat, m.HeadAnomaly,
	} {
		if lin != nil {
			total += len(lin.W.Data) + len(lin.B)
		}
	}
	for _, rn := range []*RMSNorm{m.RMSNorm1, m.RMSNorm2, m.RMSNorm3} {
		if rn != nil {
			total += len(rn.Gamma)
		}
	}
	return total
}

// HasUnsharedLoRA devuelve true cuando existen actualizaciones LoRA locales posteriores al último envío al Hub.
func (m *Model) HasUnsharedLoRA() bool {
	if m == nil {
		return false
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.v4 != nil {
		return m.v4.localSamples > 0 && (m.v4.loraStep > m.v4.lastSharedStep || m.v4.localSamples > m.v4.lastSharedSamples)
	}
	return m.localSamples > 0 && (m.loraStep > m.lastSharedStep || m.localSamples > m.lastSharedSamples)
}

// MarkLoRAShared registra el punto actual de aprendizaje local como ya compartido con el Hub
// para evitar re-subidas duplicadas y doble conteo cuando llegue el próximo pack OTA consolidado.
func (m *Model) MarkLoRAShared() {
	if m == nil {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.v4 != nil {
		m.v4.lastSharedStep = m.v4.loraStep
		m.v4.lastSharedSamples = m.v4.localSamples
		return
	}
	m.lastSharedStep = m.loraStep
	m.lastSharedSamples = m.localSamples
}

// LoRABNorm calcula la norma L2 actual únicamente de las matrices entrenables B del adaptador LoRA.
func (m *Model) LoRABNorm() float32 {
	if m == nil {
		return 0
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.v4 != nil {
		return m.v4.loraBNormLocked()
	}
	return sliceL2Norm(m.loraBSlicesLocked()...)
}

func (m *Model) loraBSlicesLocked() [][]float32 {
	return [][]float32{
		m.LoRAIn.B.Data,
		m.LoRARes1.B.Data,
		m.LoRARes2.B.Data,
		m.LoRARes3.B.Data,
		m.LoRARes4.B.Data,
		m.LoRAECU.B.Data,
		m.LoRAMap.B.Data,
		m.LoRAFormat.B.Data,
		m.LoRAAnomaly.B.Data,
	}
}

func (m *Model) baseLayerLinearMapLocked() map[string]*Linear {
	return map[string]*Linear{
		"in":   m.InProj,
		"res1": m.Res1,
		"res2": m.Res2,
		"res3": m.Res3,
		"res4": m.Res4,
		"ecu":  m.HeadECU,
		"map":  m.HeadMap,
		"fmt":  m.HeadFormat,
		"anom": m.HeadAnomaly,
	}
}

// ComputeEffectiveDeltaW materializa ΔW = (alpha/rank) * B * A para cada capa base del modelo.
// Permite al agregador federado promediar y filtrar en espacio de pesos reales sin término cruzado,
// siendo 100 % compatible tanto con clientes legacy (A+B entrenadas) como con FFA-LoRA (A congelada).
func (m *Model) ComputeEffectiveDeltaW(d *LoRADelta) (*EffectiveDeltaW, error) {
	if m == nil || d == nil {
		return nil, fmt.Errorf("neural: modelo o delta nulo")
	}
	m.mu.RLock()
	defer m.mu.RUnlock()

	if m.v4 != nil {
		return m.v4.computeEffectiveDeltaWLocked(d)
	}
	if d.SchemaVersion != FeatureSchemaVersion {
		return nil, fmt.Errorf("neural: schema incompatible para ΔW (%d != %d)", d.SchemaVersion, FeatureSchemaVersion)
	}
	if d.Rank <= 0 || d.Rank > 64 {
		return nil, fmt.Errorf("neural: rango LoRA inválido (%d)", d.Rank)
	}
	scale := d.Alpha / float32(d.Rank)
	if math.IsNaN(float64(scale)) || math.IsInf(float64(scale), 0) || scale == 0 {
		scale = 1.0
	}

	baseMap := m.baseLayerLinearMapLocked()
	outLayers := make(map[string][]float32, len(CanonicalLoRABaseLayers))
	var sqSum float64

	for _, name := range CanonicalLoRABaseLayers {
		lin := baseMap[name]
		aData, okA := d.Layers[name+".A"]
		bData, okB := d.Layers[name+".B"]
		if !okA || !okB {
			return nil, fmt.Errorf("neural: faltan matrices LoRA para capa %q", name)
		}
		inDim, outDim := lin.W.Cols, lin.W.Rows
		if len(aData) != d.Rank*inDim || len(bData) != outDim*d.Rank {
			return nil, fmt.Errorf("neural: dimensiones inválidas en capa %q", name)
		}
		dw := make([]float32, outDim*inDim)
		for o := 0; o < outDim; o++ {
			bOff := o * d.Rank
			wOff := o * inDim
			for r := 0; r < d.Rank; r++ {
				bv := bData[bOff+r] * scale
				if bv == 0 {
					continue
				}
				if math.IsNaN(float64(bv)) || math.IsInf(float64(bv), 0) {
					return nil, fmt.Errorf("neural: valor no finito en %s.B", name)
				}
				aOff := r * inDim
				for c := 0; c < inDim; c++ {
					av := aData[aOff+c]
					if math.IsNaN(float64(av)) || math.IsInf(float64(av), 0) {
						return nil, fmt.Errorf("neural: valor no finito en %s.A", name)
					}
					dw[wOff+c] += bv * av
				}
			}
		}
		for _, v := range dw {
			sqSum += float64(v) * float64(v)
		}
		outLayers[name] = dw
	}

	return &EffectiveDeltaW{
		SchemaVersion: FeatureSchemaVersion,
		BaseVersion:   d.BaseVersion,
		SampleCount:   d.SampleCount,
		L2Norm:        float32(math.Sqrt(sqSum)),
		Layers:        outLayers,
	}, nil
}

// MergeEffectiveDeltaW aplica W_base += stepScale * ΔW en cada capa base (sin término cruzado),
// limpia los adaptadores LoRA locales y avanza ModelVersion en 1.
func (m *Model) MergeEffectiveDeltaW(edw *EffectiveDeltaW, stepScale float32) error {
	if m == nil || edw == nil {
		return fmt.Errorf("neural: modelo o EffectiveDeltaW nulo")
	}
	if stepScale <= 0 {
		stepScale = 1.0
	}
	if stepScale > 1.0 {
		stepScale = 1.0
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	if m.v4 != nil {
		return m.v4.mergeEffectiveDeltaWLocked(edw, stepScale, &m.ModelVersion)
	}
	if edw.SchemaVersion != FeatureSchemaVersion {
		return fmt.Errorf("neural: schema ΔW incompatible (%d != %d)", edw.SchemaVersion, FeatureSchemaVersion)
	}
	baseMap := m.baseLayerLinearMapLocked()
	// Validar primero todo antes de mutar (operación atómica)
	for _, name := range CanonicalLoRABaseLayers {
		lin := baseMap[name]
		dw, ok := edw.Layers[name]
		if !ok || len(dw) != len(lin.W.Data) {
			return fmt.Errorf("neural: capa ΔW %q faltante o tamaño inválido", name)
		}
		for _, v := range dw {
			if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
				return fmt.Errorf("neural: valor no finito en ΔW.%s", name)
			}
		}
	}
	for _, name := range CanonicalLoRABaseLayers {
		lin := baseMap[name]
		dw := edw.Layers[name]
		for i := range lin.W.Data {
			lin.W.Data[i] += stepScale * dw[i]
		}
	}
	m.LoRAIn.Reset()
	m.LoRARes1.Reset()
	m.LoRARes2.Reset()
	m.LoRARes3.Reset()
	m.LoRARes4.Reset()
	m.LoRAECU.Reset()
	m.LoRAMap.Reset()
	m.LoRAFormat.Reset()
	m.LoRAAnomaly.Reset()
	m.loraStep = 0
	m.localSamples = 0
	m.lastSharedStep = 0
	m.lastSharedSamples = 0
	m.ModelVersion++
	return nil
}

func sliceL2Norm(slices ...[]float32) float32 {
	var sq float64
	for _, s := range slices {
		for _, v := range s {
			if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
				continue
			}
			sq += float64(v) * float64(v)
		}
	}
	return float32(math.Sqrt(sq))
}
