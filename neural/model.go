// Multi-head pure-Go neural network v3 for ECU & calibration map intelligence:
//   - Deep 2-block shared residual encoder (96 -> 128 -> 2xResBlock(128) -> 128) with RMSNorm + GELU
//   - 4 specialized heads: ECU family (12), Map class (16), Data Format/Orientation (11), Anomaly risk (1)
//   - Per-head NLL-calibrated temperatures + Prototype cosine & anomaly OOD detection
//   - Frozen-base LoRA incremental learning (including Anomaly head) + Embedded Replay Seed + L2 B-anchor
//   - Clipped federated LoRA delta export/import ready for Binols Neural Mesh
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package neural

import (
	"fmt"
	"math"
	"math/rand"
	"sync"
)

const (
	// FeatureSchemaVersion identifica el contrato v3 del vector de 96 características (64 base + 32 espaciales 2D).
	FeatureSchemaVersion uint16 = 2
	// FeatureSchemaV4 identifica el contrato v4-Pro (80 tabulares limpios + rejilla espacial 2D 8x8 = 144 floats).
	FeatureSchemaV4 uint16 = 3
	// MinSupportedFeatureSchema versión mínima de esquema BNN1 aceptada en carga/migración retrocompatible.
	MinSupportedFeatureSchema uint16 = 1
	// MaxSupportedFeatureSchema versión máxima de esquema BNN1 soportada por LoadBNN.
	MaxSupportedFeatureSchema uint16 = FeatureSchemaV4

	// maxLocalLoRABNorm limita la norma L2 conjunta de las matrices B locales para prevenir explosión de norma.
	maxLocalLoRABNorm = float32(12.0)

	// NumECUClasses número de clases de familia ECU.
	NumECUClasses = 12
	// NumMapClasses número de clases semánticas de mapa.
	NumMapClasses = 16
	// NumFormatClasses número de clases de formato/orientación binaria (ampliado en v3 con SByte, 32-HiLo, Float32-HiLo).
	NumFormatClasses = 11
	// LegacyV1NumFormatClasses número de clases de formato en modelos legados v1/v2.
	LegacyV1NumFormatClasses = 8

	defaultReplayCap      = 512
	maxSerializedReplayPerClass = 2
)

// ECUClassNames catálogo estable de clases de ECU (índice = ID de clase).
var ECUClassNames = [NumECUClasses]string{
	"Unknown",
	"Bosch EDC15",
	"Bosch EDC16",
	"Bosch EDC17/MED17",
	"Bosch MD1/MG1",
	"Siemens/Continental SID",
	"Siemens PCR/Simos",
	"Delphi DCM",
	"Denso",
	"Magneti Marelli",
	"ACDelco/GM",
	"Other OEM",
}

// MapClassNames catálogo estable de clases semánticas de mapa.
var MapClassNames = [NumMapClasses]string{
	"Unknown",
	"Driver Wish / Pedal",
	"Torque Limiter",
	"Boost Target",
	"Boost N75 / VGT",
	"Injection IQ / Duration",
	"Injection SOI / Timing",
	"Rail Pressure",
	"Lambda / AFR",
	"Ignition Advance",
	"Smoke / MAF-MAP Limiter",
	"EGR / Air Mass",
	"Temperature Protection",
	"RPM / Speed Limiter",
	"DTC / Switch Table",
	"Axis / 1D Curve",
}

// FormatClassNames catálogo estable de formato/orientación binaria.
var FormatClassNames = [NumFormatClasses]string{
	"8-bit Unsigned",
	"16-bit LoHi Unsigned",
	"16-bit HiLo Unsigned",
	"16-bit LoHi Signed",
	"16-bit HiLo Signed",
	"32-bit LoHi",
	"Float32 IEEE",
	"16-bit Transposed",
	"8-bit Signed",
	"32-bit HiLo",
	"Float32 HiLo",
}

// Sample representa una muestra anónima para entrenamiento base o aprendizaje local.
// Un objetivo negativo (< 0) indica que esa cabeza no tiene etiqueta y se omite en la pérdida.
type Sample struct {
	Features     [InputDim]float32
	ECUClass     int     // 0..NumECUClasses-1, o -1 si desconocido
	MapClass     int     // 0..NumMapClasses-1, o -1 si desconocido
	FormatClass  int     // 0..NumFormatClasses-1, o -1 si desconocido
	AnomalyLabel float32 // 0.0 (normal), 1.0 (anómalo/ruido), o < 0 si no etiquetado
	Weight       float32 // peso relativo de la muestra (default 1.0)
}

// Prediction encapsula la inferencia multi-cabeza + calibración + detección OOD.
type Prediction struct {
	ECUClass    int
	ECUName     string
	ECUConf     float32
	MapClass    int
	MapName     string
	MapConf     float32
	FormatClass int
	FormatName  string
	FormatConf  float32

	AnomalyScore      float32 // 0..1 (probabilidad estimada de ruido/anomalía)
	PredictiveEntropy float32 // 0..1 (entropía normalizada de la cabeza Map)
	OODScore          float32 // 0..1 (combinación entropía + distancia a prototipos + anomalía)
	IsOOD             bool    // true si probablemente es un mapa/ECU no visto

	Embedding [HiddenDim]float32
}

// TrainStats reporta métricas de una actualización local o de entrenamiento base.
type TrainStats struct {
	Loss        float32
	GradNorm    float32
	SamplesUsed int
	LoRAStep    int
}

// LoRADelta almacena únicamente los pesos adaptados (deltas compactos) para
// sincronización federada sin exponer datos del usuario.
type LoRADelta struct {
	SchemaVersion  uint16               `json:"schema_version"`
	BaseVersion    uint64               `json:"base_version"`
	Rank           int                  `json:"rank"`
	Alpha          float32              `json:"alpha"`
	SampleCount    int                  `json:"sample_count"`
	LoRAStep       int                  `json:"lora_step,omitempty"`
	LastSharedStep int                  `json:"last_shared_step,omitempty"`
	L2Norm         float32              `json:"l2_norm"`
	Layers         map[string][]float32 `json:"layers"`
	// Prototipos OOD locales opcionales (solo se rellenan al persistir/cargar adaptador local, omitempty en wire).
	MapPrototypes  map[int][]float32 `json:"map_prototypes,omitempty"`
	MapProtoCounts map[int]uint32    `json:"map_proto_counts,omitempty"`
}

// Model es el motor neuronal v3 multi-cabeza en Go puro con base congelable + LoRA local.
type Model struct {
	mu sync.RWMutex

	ModelVersion uint64
	Temperature  float32 // Temperatura calibrada para HeadMap (y fallback)
	TempECU      float32 // Temperatura calibrada para HeadECU
	TempFormat   float32 // Temperatura calibrada para HeadFormat
	OODThreshold float32
	Scaler       FeatureScaler

	// Backbone residual profundo de 2 bloques (base)
	InProj   *Linear
	RMSNorm1 *RMSNorm
	Res1     *Linear
	Res2     *Linear
	RMSNorm2 *RMSNorm
	Res3     *Linear
	Res4     *Linear
	RMSNorm3 *RMSNorm

	// 4 cabezas especializadas (base)
	HeadECU     *Linear
	HeadMap     *Linear
	HeadFormat  *Linear
	HeadAnomaly *Linear

	// Prototipos por clase de mapa (EMA sobre embeddings normalizados) para OOD real.
	MapPrototypes  [NumMapClasses][HiddenDim]float32
	MapProtoCounts [NumMapClasses]uint32

	// Instantánea base inmutable para restaurar prototipos y replay semilla en ResetAdapter.
	basePrototypes  [NumMapClasses][HiddenDim]float32
	baseProtoCounts [NumMapClasses]uint32
	baseReplay      []Sample

	// Adaptadores LoRA para aprendizaje local sin tocar los pesos base.
	LoRARank    int
	LoRAIn      *LoRAAdapter
	LoRARes1    *LoRAAdapter
	LoRARes2    *LoRAAdapter
	LoRARes3    *LoRAAdapter
	LoRARes4    *LoRAAdapter
	LoRAECU     *LoRAAdapter
	LoRAMap     *LoRAAdapter
	LoRAFormat  *LoRAAdapter
	LoRAAnomaly *LoRAAdapter

	// Núcleo opcional de alta capacidad Motor v4-Pro (nil en modelos v1/v2/v3).
	v4 *V4Core

	// Estado de entrenamiento incremental y replay buffer acotado.
	legacySingleBlock bool // true cuando el modelo proviene de un .bnn legado FeatureSchemaVersion=1 (1 bloque)
	freezeLoRAA       bool // FFA-LoRA: congela proyecciones A durante aprendizaje local (cero término cruzado en FedAvg)
	baseStep          int
	loraStep          int
	lastSharedStep    int
	lastSharedSamples int
	replay            []Sample
	replayCap         int
	replayCursor      int
	localSamples      int
	rng               *rand.Rand
}

// NewModel crea un motor neuronal v3 reproducible con la semilla dada.
func NewModel(seed int64) *Model {
	if seed == 0 {
		seed = 72201
	}
	rng := rand.New(rand.NewSource(seed))
	rank := DefaultLoRARank
	alpha := float32(DefaultLoRAAlpha)

	m := &Model{
		ModelVersion: 1,
		Temperature:  1.0,
		TempECU:      1.0,
		TempFormat:   1.0,
		OODThreshold: 0.62,
		Scaler:       DefaultFeatureScaler(),

		InProj:   NewLinear(InputDim, HiddenDim, rng, false),
		RMSNorm1: NewRMSNorm(HiddenDim),
		Res1:     NewLinear(HiddenDim, HiddenDim, rng, false),
		Res2:     NewLinear(HiddenDim, HiddenDim, rng, false),
		RMSNorm2: NewRMSNorm(HiddenDim),
		Res3:     NewLinear(HiddenDim, HiddenDim, rng, false),
		Res4:     NewLinear(HiddenDim, HiddenDim, rng, false),
		RMSNorm3: NewRMSNorm(HiddenDim),

		HeadECU:     NewLinear(HiddenDim, NumECUClasses, rng, true),
		HeadMap:     NewLinear(HiddenDim, NumMapClasses, rng, true),
		HeadFormat:  NewLinear(HiddenDim, NumFormatClasses, rng, true),
		HeadAnomaly: NewLinear(HiddenDim, 1, rng, true),

		LoRARank:    rank,
		LoRAIn:      NewLoRAAdapter(InputDim, HiddenDim, rank, alpha, rng),
		LoRARes1:    NewLoRAAdapter(HiddenDim, HiddenDim, rank, alpha, rng),
		LoRARes2:    NewLoRAAdapter(HiddenDim, HiddenDim, rank, alpha, rng),
		LoRARes3:    NewLoRAAdapter(HiddenDim, HiddenDim, rank, alpha, rng),
		LoRARes4:    NewLoRAAdapter(HiddenDim, HiddenDim, rank, alpha, rng),
		LoRAECU:     NewLoRAAdapter(HiddenDim, NumECUClasses, rank, alpha, rng),
		LoRAMap:      NewLoRAAdapter(HiddenDim, NumMapClasses, rank, alpha, rng),
		LoRAFormat:  NewLoRAAdapter(HiddenDim, NumFormatClasses, rank, alpha, rng),
		LoRAAnomaly: NewLoRAAdapter(HiddenDim, 1, rank, alpha, rng),

		freezeLoRAA: true,
		replayCap:   defaultReplayCap,
		rng:         rng,
	}
	return m
}

func (m *Model) effTempMap() float32 {
	if m.Temperature > 0.05 {
		return m.Temperature
	}
	return 1.0
}

func (m *Model) effTempECU() float32 {
	if m.TempECU > 0.05 {
		return m.TempECU
	}
	return m.effTempMap()
}

func (m *Model) effTempFmt() float32 {
	if m.TempFormat > 0.05 {
		return m.TempFormat
	}
	return m.effTempMap()
}

// SnapshotBaseState congela la foto actual de prototipos y ejemplares de replay base
// para que ResetAdapter() restaure el comportamiento base al 100% y el .bnn embarque semilla anti-olvido.
func (m *Model) SnapshotBaseState() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.snapshotBaseLocked()
}

func (m *Model) snapshotBaseLocked() {
	if m.v4 != nil {
		m.v4.snapshotBaseLocked()
		return
	}
	m.basePrototypes = m.MapPrototypes
	m.baseProtoCounts = m.MapProtoCounts
	m.baseReplay = selectCompactReplaySeed(m.replay, maxSerializedReplayPerClass)
}

func selectCompactReplaySeed(pool []Sample, maxPerCls int) []Sample {
	if len(pool) == 0 || maxPerCls <= 0 {
		return nil
	}
	counts := make(map[int]int, NumMapClasses)
	out := make([]Sample, 0, NumMapClasses*maxPerCls)
	for _, s := range pool {
		if s.MapClass < 0 || s.MapClass >= NumMapClasses {
			continue
		}
		if counts[s.MapClass] >= maxPerCls {
			continue
		}
		counts[s.MapClass]++
		cp := s
		cp.Weight = 1.0
		out = append(out, cp)
	}
	return out
}

// SeedReplay inyecta ejemplares anónimos semilla en el buffer de replay base y activo.
func (m *Model) SeedReplay(seedSamples []Sample) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, s := range seedSamples {
		if s.MapClass >= 0 && s.MapClass < NumMapClasses {
			m.pushReplayBalancedLocked(s)
		}
	}
	m.baseReplay = selectCompactReplaySeed(m.replay, maxSerializedReplayPerClass)
}

// ReplayCount devuelve cuántos ejemplares activos tiene el buffer de replay.
func (m *Model) ReplayCount() int {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.v4 != nil {
		return len(m.v4.replay)
	}
	return len(m.replay)
}

// LocalSamplesCount devuelve cuántas confirmaciones locales acumula el adaptador LoRA.
func (m *Model) LocalSamplesCount() int {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.v4 != nil {
		return m.v4.localSamples
	}
	return m.localSamples
}

// CalibrateTemperatures optimiza por búsqueda 1D NLL las temperaturas independientes de Map, ECU y Format
// sobre un conjunto de validación real (sin tocar pesos).
func (m *Model) CalibrateTemperatures(val []Sample) {
	if len(val) == 0 {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()

	type cachedLogits struct {
		lECU [NumECUClasses]float32
		lMap [NumMapClasses]float32
		lFmt [NumFormatClasses]float32
		yECU int
		yMap int
		yFmt int
	}
	cache := make([]cachedLogits, 0, len(val))
	for _, s := range val {
		if s.AnomalyLabel > 0.5 {
			continue
		}
		c := m.forwardLocked(s.Features, false)
		cache = append(cache, cachedLogits{
			lECU: c.lECU,
			lMap: c.lMap,
			lFmt: c.lFmt,
			yECU: s.ECUClass,
			yMap: s.MapClass,
			yFmt: s.FormatClass,
		})
	}
	if len(cache) == 0 {
		return
	}

	fitTemp := func(kind int) float32 {
		bestT := float32(1.0)
		bestNLL := float64(math.MaxFloat64)
		for step := 0; step <= 27; step++ {
			t := float32(0.50 + float64(step)*0.05) // 0.50 .. 1.85 (evita aplanar softmax/entropía OOD)
			var nll float64
			cnt := 0
			for i := range cache {
				var probs []float32
				var y int
				switch kind {
				case 0:
					y = cache[i].yMap
					if y <= 0 || y >= NumMapClasses {
						continue
					}
					probs = SoftmaxTemp(cache[i].lMap[:], t)
				case 1:
					y = cache[i].yECU
					if y <= 0 || y >= NumECUClasses {
						continue
					}
					probs = SoftmaxTemp(cache[i].lECU[:], t)
				case 2:
					y = cache[i].yFmt
					if y < 0 || y >= NumFormatClasses {
						continue
					}
					probs = SoftmaxTemp(cache[i].lFmt[:], t)
				}
				p := float64(probs[y])
				if p < 1e-7 {
					p = 1e-7
				}
				nll -= math.Log(p)
				cnt++
			}
			if cnt == 0 {
				return 1.0
			}
			avg := nll / float64(cnt)
			if avg < bestNLL {
				bestNLL = avg
				bestT = t
			}
		}
		return bestT
	}

	m.Temperature = fitTemp(0)
	m.TempECU = fitTemp(1)
	m.TempFormat = fitTemp(2)
}

// forwardCache guarda activaciones intermedias de una pasada forward.
type forwardCache struct {
	xNorm [InputDim]float32
	z0    [HiddenDim]float32
	invR1 float32
	n0    [HiddenDim]float32
	h0    [HiddenDim]float32

	// Bloque residual 1
	z1    [HiddenDim]float32
	a1    [HiddenDim]float32
	z2    [HiddenDim]float32
	res1  [HiddenDim]float32
	invR2 float32
	h1    [HiddenDim]float32

	// Bloque residual 2
	z3    [HiddenDim]float32
	a3    [HiddenDim]float32
	z4    [HiddenDim]float32
	res2  [HiddenDim]float32
	invR3 float32
	emb   [HiddenDim]float32

	lECU  [NumECUClasses]float32
	lMap  [NumMapClasses]float32
	lFmt  [NumFormatClasses]float32
	lAnom [1]float32

	// Activaciones ocultas h = A*x de cada adaptador LoRA
	hLoRAIn   []float32
	hLoRARes1 []float32
	hLoRARes2 []float32
	hLoRARes3 []float32
	hLoRARes4 []float32
	hLoRAECU  []float32
	hLoRAMap  []float32
	hLoRAFmt  []float32
	hLoRAAnom []float32
}

func (m *Model) forwardLocked(raw [InputDim]float32, useLoRA bool) forwardCache {
	var c forwardCache
	c.xNorm = m.Scaler.Transform(raw)
	if useLoRA && m.LoRARank > 0 {
		c.hLoRAIn = make([]float32, m.LoRARank)
		c.hLoRARes1 = make([]float32, m.LoRARank)
		c.hLoRARes2 = make([]float32, m.LoRARank)
		c.hLoRARes3 = make([]float32, m.LoRARank)
		c.hLoRARes4 = make([]float32, m.LoRARank)
		c.hLoRAECU = make([]float32, m.LoRARank)
		c.hLoRAMap = make([]float32, m.LoRARank)
		c.hLoRAFmt = make([]float32, m.LoRARank)
		c.hLoRAAnom = make([]float32, m.LoRARank)
	}

	m.InProj.Forward(c.xNorm[:], c.z0[:])
	if useLoRA {
		m.LoRAIn.ForwardAdd(c.xNorm[:], c.hLoRAIn, c.z0[:])
	}
	c.invR1 = m.RMSNorm1.Forward(c.z0[:], c.n0[:])
	for i := 0; i < HiddenDim; i++ {
		c.h0[i] = geluForward(c.n0[i])
	}

	// Bloque residual 1
	m.Res1.Forward(c.h0[:], c.z1[:])
	if useLoRA {
		m.LoRARes1.ForwardAdd(c.h0[:], c.hLoRARes1, c.z1[:])
	}
	for i := 0; i < HiddenDim; i++ {
		c.a1[i] = geluForward(c.z1[i])
	}
	m.Res2.Forward(c.a1[:], c.z2[:])
	if useLoRA {
		m.LoRARes2.ForwardAdd(c.a1[:], c.hLoRARes2, c.z2[:])
	}
	for i := 0; i < HiddenDim; i++ {
		c.res1[i] = c.h0[i] + c.z2[i]
	}
	c.invR2 = m.RMSNorm2.Forward(c.res1[:], c.h1[:])

	// Bloque residual 2 (omitido de forma exacta si es un modelo legado v1/v2 de 1 bloque)
	if m.legacySingleBlock {
		c.emb = c.h1
	} else {
		m.Res3.Forward(c.h1[:], c.z3[:])
		if useLoRA {
			m.LoRARes3.ForwardAdd(c.h1[:], c.hLoRARes3, c.z3[:])
		}
		for i := 0; i < HiddenDim; i++ {
			c.a3[i] = geluForward(c.z3[i])
		}
		m.Res4.Forward(c.a3[:], c.z4[:])
		if useLoRA {
			m.LoRARes4.ForwardAdd(c.a3[:], c.hLoRARes4, c.z4[:])
		}
		for i := 0; i < HiddenDim; i++ {
			c.res2[i] = c.h1[i] + c.z4[i]
		}
		c.invR3 = m.RMSNorm3.Forward(c.res2[:], c.emb[:])
	}

	m.HeadECU.Forward(c.emb[:], c.lECU[:])
	m.HeadMap.Forward(c.emb[:], c.lMap[:])
	m.HeadFormat.Forward(c.emb[:], c.lFmt[:])
	m.HeadAnomaly.Forward(c.emb[:], c.lAnom[:])
	if useLoRA {
		m.LoRAECU.ForwardAdd(c.emb[:], c.hLoRAECU, c.lECU[:])
		m.LoRAMap.ForwardAdd(c.emb[:], c.hLoRAMap, c.lMap[:])
		m.LoRAFormat.ForwardAdd(c.emb[:], c.hLoRAFmt, c.lFmt[:])
		m.LoRAAnomaly.ForwardAdd(c.emb[:], c.hLoRAAnom, c.lAnom[:])
	}
	return c
}

// Predict ejecuta inferencia segura en CPU (thread-safe, <1 ms típico).
func (m *Model) Predict(raw [InputDim]float32) Prediction {
	m.mu.RLock()
	defer m.mu.RUnlock()

	if m.v4 != nil {
		return m.predictV4Locked(ProjectV3FeaturesToV4(raw))
	}

	c := m.forwardLocked(raw, true)
	pECU := SoftmaxTemp(c.lECU[:], m.effTempECU())
	pMap := SoftmaxTemp(c.lMap[:], m.effTempMap())
	pFmt := SoftmaxTemp(c.lFmt[:], m.effTempFmt())

	ecuIdx, ecuConf := argmax(pECU)
	mapIdx, mapConf := argmax(pMap)
	fmtIdx, fmtConf := argmax(pFmt)

	ent := PredictiveEntropyNormalized(pMap)
	anom := sigmoid32(c.lAnom[0])
	protoDist := m.prototypeDistanceLocked(c.emb[:], mapIdx)

	// OOD combina entropía predictiva, distancia al centroide de clase y riesgo anómalo (con peso reforzado en v3).
	ood := 0.40*ent + 0.35*protoDist + 0.25*anom
	if ood > 1 {
		ood = 1
	} else if ood < 0 {
		ood = 0
	}

	return Prediction{
		ECUClass:          ecuIdx,
		ECUName:           ECUClassNames[ecuIdx],
		ECUConf:           ecuConf,
		MapClass:          mapIdx,
		MapName:           MapClassNames[mapIdx],
		MapConf:           mapConf,
		FormatClass:       fmtIdx,
		FormatName:        FormatClassNames[fmtIdx],
		FormatConf:        fmtConf,
		AnomalyScore:      anom,
		PredictiveEntropy: ent,
		OODScore:          ood,
		IsOOD:             ood >= m.OODThreshold,
		Embedding:         c.emb,
	}
}

func (m *Model) prototypeDistanceLocked(emb []float32, mapClass int) float32 {
	if mapClass >= 0 && mapClass < NumMapClasses && m.MapProtoCounts[mapClass] > 0 {
		sim := cosineSimilarity(emb, m.MapPrototypes[mapClass][:])
		dist := (1.0 - sim) * 0.5
		if dist < 0 {
			dist = 0
		}
		if dist > 1 {
			dist = 1
		}
		return dist
	}
	bestSim := float32(-1.0)
	hasAny := false
	for k := 0; k < NumMapClasses; k++ {
		if m.MapProtoCounts[k] == 0 {
			continue
		}
		hasAny = true
		sim := cosineSimilarity(emb, m.MapPrototypes[k][:])
		if sim > bestSim {
			bestSim = sim
		}
	}
	if !hasAny {
		return 0.5
	}
	dist := (1.0 - bestSim) * 0.5
	if dist < 0 {
		dist = 0
	}
	if dist > 1 {
		return 1
	}
	return dist
}

func (m *Model) updatePrototypeLocked(emb []float32, mapClass int) {
	if mapClass < 0 || mapClass >= NumMapClasses {
		return
	}
	cnt := m.MapProtoCounts[mapClass]
	if cnt == 0 {
		copy(m.MapPrototypes[mapClass][:], emb)
		m.MapProtoCounts[mapClass] = 1
		return
	}
	alpha := float32(0.08)
	if cnt < 12 {
		alpha = 1.0 / float32(cnt+1)
	}
	for i := 0; i < HiddenDim; i++ {
		m.MapPrototypes[mapClass][i] = (1-alpha)*m.MapPrototypes[mapClass][i] + alpha*emb[i]
	}
	m.MapProtoCounts[mapClass] = cnt + 1
}

// TrainBaseBatch entrena los pesos base (usado en bootstrap inicial, binols-train y servidor).
func (m *Model) TrainBaseBatch(samples []Sample, lr, weightDecay float32) TrainStats {
	m.mu.Lock()
	defer m.mu.Unlock()

	if len(samples) == 0 {
		return TrainStats{}
	}
	if lr <= 0 {
		lr = 0.008
	}

	dInW := make([]float32, len(m.InProj.W.Data))
	dInB := make([]float32, len(m.InProj.B))
	dRN1 := make([]float32, m.RMSNorm1.Dim)
	dR1W := make([]float32, len(m.Res1.W.Data))
	dR1B := make([]float32, len(m.Res1.B))
	dR2W := make([]float32, len(m.Res2.W.Data))
	dR2B := make([]float32, len(m.Res2.B))
	dRN2 := make([]float32, m.RMSNorm2.Dim)
	dR3W := make([]float32, len(m.Res3.W.Data))
	dR3B := make([]float32, len(m.Res3.B))
	dR4W := make([]float32, len(m.Res4.W.Data))
	dR4B := make([]float32, len(m.Res4.B))
	dRN3 := make([]float32, m.RMSNorm3.Dim)
	dECUW := make([]float32, len(m.HeadECU.W.Data))
	dECUB := make([]float32, len(m.HeadECU.B))
	dMapW := make([]float32, len(m.HeadMap.W.Data))
	dMapB := make([]float32, len(m.HeadMap.B))
	dFmtW := make([]float32, len(m.HeadFormat.W.Data))
	dFmtB := make([]float32, len(m.HeadFormat.B))
	dAnW := make([]float32, len(m.HeadAnomaly.W.Data))
	dAnB := make([]float32, len(m.HeadAnomaly.B))

	var totalLoss float32
	invN := float32(1.0 / float64(len(samples)))

	for _, s := range samples {
		w := s.Weight
		if w <= 0 {
			w = 1.0
		}
		w *= invN
		c := m.forwardLocked(s.Features, false)
		if s.MapClass > 0 && s.MapClass < NumMapClasses && s.AnomalyLabel <= 0.5 {
			m.updatePrototypeLocked(c.emb[:], s.MapClass)
		}
		if s.MapClass >= 0 && s.MapClass < NumMapClasses && len(m.replay) < m.replayCap {
			m.pushReplayBalancedLocked(s)
		}

		var dEmb [HiddenDim]float32
		lossECU, gECU := CrossEntropyLossAndGrad(c.lECU[:], s.ECUClass, 1.0, w*0.8)
		lossMap, gMap := CrossEntropyLossAndGrad(c.lMap[:], s.MapClass, 1.0, w*1.2)
		lossFmt, gFmt := CrossEntropyLossAndGrad(c.lFmt[:], s.FormatClass, 1.0, w*0.7)
		totalLoss += lossECU + lossMap + lossFmt

		m.HeadECU.Backward(c.emb[:], gECU, dEmb[:], dECUW, dECUB, true)
		m.HeadMap.Backward(c.emb[:], gMap, dEmb[:], dMapW, dMapB, true)
		m.HeadFormat.Backward(c.emb[:], gFmt, dEmb[:], dFmtW, dFmtB, true)

		if s.AnomalyLabel >= 0 {
			p := sigmoid32(c.lAnom[0])
			y := s.AnomalyLabel
			if y > 1 {
				y = 1
			}
			pc := p
			if pc < 1e-6 {
				pc = 1e-6
			} else if pc > 1-1e-6 {
				pc = 1 - 1e-6
			}
			bce := -(y*float32(math.Log(float64(pc))) + (1-y)*float32(math.Log(float64(1-pc)))) * w * 0.6
			totalLoss += bce
			gAn := []float32{(p - y) * w * 0.6}
			m.HeadAnomaly.Backward(c.emb[:], gAn, dEmb[:], dAnW, dAnB, true)
		}

		// Backward Bloque Residual 2
		var dRes2, dA3, dZ3, dH1 [HiddenDim]float32
		m.RMSNorm3.Backward(c.res2[:], dEmb[:], dRes2[:], dRN3, c.invR3)
		m.Res4.Backward(c.a3[:], dRes2[:], dA3[:], dR4W, dR4B, false)
		for i := 0; i < HiddenDim; i++ {
			dZ3[i] = dA3[i] * geluGrad(c.z3[i])
		}
		m.Res3.Backward(c.h1[:], dZ3[:], dH1[:], dR3W, dR3B, false)
		for i := 0; i < HiddenDim; i++ {
			dH1[i] += dRes2[i]
		}

		// Backward Bloque Residual 1
		var dRes1, dA1, dZ1, dH0, dN0, dZ0 [HiddenDim]float32
		m.RMSNorm2.Backward(c.res1[:], dH1[:], dRes1[:], dRN2, c.invR2)
		m.Res2.Backward(c.a1[:], dRes1[:], dA1[:], dR2W, dR2B, false)
		for i := 0; i < HiddenDim; i++ {
			dZ1[i] = dA1[i] * geluGrad(c.z1[i])
		}
		m.Res1.Backward(c.h0[:], dZ1[:], dH0[:], dR1W, dR1B, false)
		for i := 0; i < HiddenDim; i++ {
			dH0[i] += dRes1[i]
			dN0[i] = dH0[i] * geluGrad(c.n0[i])
		}
		m.RMSNorm1.Backward(c.z0[:], dN0[:], dZ0[:], dRN1, c.invR1)
		m.InProj.Backward(c.xNorm[:], dZ0[:], nil, dInW, dInB, false)
	}

	norm := ClipSlices(2.5, dInW, dInB, dRN1, dR1W, dR1B, dR2W, dR2B, dRN2,
		dR3W, dR3B, dR4W, dR4B, dRN3,
		dECUW, dECUB, dMapW, dMapB, dFmtW, dFmtB, dAnW, dAnB)

	m.baseStep++
	st := m.baseStep
	AdamWStep(m.InProj.W.Data, dInW, m.InProj.mW, m.InProj.vW, lr, weightDecay, st)
	AdamWStep(m.InProj.B, dInB, m.InProj.mB, m.InProj.vB, lr, 0, st)
	AdamWStep(m.RMSNorm1.Gamma, dRN1, m.RMSNorm1.mG, m.RMSNorm1.vG, lr, 0, st)
	AdamWStep(m.Res1.W.Data, dR1W, m.Res1.mW, m.Res1.vW, lr, weightDecay, st)
	AdamWStep(m.Res1.B, dR1B, m.Res1.mB, m.Res1.vB, lr, 0, st)
	AdamWStep(m.Res2.W.Data, dR2W, m.Res2.mW, m.Res2.vW, lr, weightDecay, st)
	AdamWStep(m.Res2.B, dR2B, m.Res2.mB, m.Res2.vB, lr, 0, st)
	AdamWStep(m.RMSNorm2.Gamma, dRN2, m.RMSNorm2.mG, m.RMSNorm2.vG, lr, 0, st)
	AdamWStep(m.Res3.W.Data, dR3W, m.Res3.mW, m.Res3.vW, lr, weightDecay, st)
	AdamWStep(m.Res3.B, dR3B, m.Res3.mB, m.Res3.vB, lr, 0, st)
	AdamWStep(m.Res4.W.Data, dR4W, m.Res4.mW, m.Res4.vW, lr, weightDecay, st)
	AdamWStep(m.Res4.B, dR4B, m.Res4.mB, m.Res4.vB, lr, 0, st)
	AdamWStep(m.RMSNorm3.Gamma, dRN3, m.RMSNorm3.mG, m.RMSNorm3.vG, lr, 0, st)
	AdamWStep(m.HeadECU.W.Data, dECUW, m.HeadECU.mW, m.HeadECU.vW, lr, weightDecay, st)
	AdamWStep(m.HeadECU.B, dECUB, m.HeadECU.mB, m.HeadECU.vB, lr, 0, st)
	AdamWStep(m.HeadMap.W.Data, dMapW, m.HeadMap.mW, m.HeadMap.vW, lr, weightDecay, st)
	AdamWStep(m.HeadMap.B, dMapB, m.HeadMap.mB, m.HeadMap.vB, lr, 0, st)
	AdamWStep(m.HeadFormat.W.Data, dFmtW, m.HeadFormat.mW, m.HeadFormat.vW, lr, weightDecay, st)
	AdamWStep(m.HeadFormat.B, dFmtB, m.HeadFormat.mB, m.HeadFormat.vB, lr, 0, st)
	AdamWStep(m.HeadAnomaly.W.Data, dAnW, m.HeadAnomaly.mW, m.HeadAnomaly.vW, lr, weightDecay, st)
	AdamWStep(m.HeadAnomaly.B, dAnB, m.HeadAnomaly.mB, m.HeadAnomaly.vB, lr, 0, st)

	// Mantener sincronizada la foto base para que ResetAdapter tras TrainBaseBatch sea exacto.
	m.snapshotBaseLocked()

	return TrainStats{
		Loss:        totalLoss,
		GradNorm:    norm,
		SamplesUsed: len(samples),
	}
}

// LearnFeedback entrena ÚNICAMENTE los adaptadores LoRA locales con Replay Buffer estratificado
// aleatorio, actualización de prototipos OOD y ancla L2 sobre B para evitar olvido catastrófico.
func (m *Model) LearnFeedback(sample Sample, steps int, lr float32) TrainStats {
	m.mu.RLock()
	isV4 := m.v4 != nil
	m.mu.RUnlock()
	if isV4 {
		return m.LearnFeedbackV4(SampleV4{
			Features:     ProjectV3FeaturesToV4(sample.Features),
			ECUClass:     sample.ECUClass,
			MapClass:     sample.MapClass,
			FormatClass:  sample.FormatClass,
			AnomalyLabel: sample.AnomalyLabel,
			Weight:       sample.Weight,
		}, steps, lr)
	}
	m.mu.Lock()
	defer m.mu.Unlock()

	if sample.ECUClass < 0 && sample.MapClass < 0 && sample.FormatClass < 0 && sample.AnomalyLabel < 0 {
		return TrainStats{LoRAStep: m.loraStep}
	}
	if steps <= 0 {
		steps = 3
	}
	if lr <= 0 {
		lr = 0.008
	}
	if sample.Weight <= 0 {
		sample.Weight = 1.0
	}

	// Guardar muestra en Replay Buffer balanceado solo si tiene clase de mapa válida (>= 0)
	if sample.MapClass >= 0 && sample.MapClass < NumMapClasses {
		m.pushReplayBalancedLocked(sample)
	}
	m.localSamples++

	// Construir mini-lote estratificado: muestra nueva + ejemplares de OTRAS clases elegidas en orden aleatorio
	// (corrige la inanición sistemática de las clases 9..15 cuando el bucle era 0..15 fijo).
	batch := make([]Sample, 0, 11)
	primary := sample
	primary.Weight *= 1.35
	batch = append(batch, primary)

	byClass := make(map[int][]int, NumMapClasses)
	for idx, rs := range m.replay {
		if rs.MapClass >= 0 && rs.MapClass < NumMapClasses {
			byClass[rs.MapClass] = append(byClass[rs.MapClass], idx)
		}
	}
	perm := m.rng.Perm(NumMapClasses)
	for _, cls := range perm {
		if len(batch) >= 11 {
			break
		}
		if cls == sample.MapClass {
			continue
		}
		idxs := byClass[cls]
		if len(idxs) == 0 {
			continue
		}
		pick := idxs[m.rng.Intn(len(idxs))]
		s := m.replay[pick]
		s.Weight = 1.0
		batch = append(batch, s)
	}

	var lastStats TrainStats
	const l2Anchor = float32(0.035)

	for stepIdx := 0; stepIdx < steps; stepIdx++ {
		lastStats = m.trainLoRABatchLocked(batch, lr, l2Anchor)
	}

	// Actualizar prototipo OOD con el nuevo embedding adaptado para que clases nuevas aprendidas
	// por el usuario no sigan marcándose falsamente como IsOOD=true.
	if sample.MapClass > 0 && sample.MapClass < NumMapClasses && sample.AnomalyLabel <= 0.5 {
		cAfter := m.forwardLocked(sample.Features, true)
		m.updatePrototypeLocked(cAfter.emb[:], sample.MapClass)
	}
	return lastStats
}

func (m *Model) pushReplayBalancedLocked(s Sample) {
	if s.MapClass < 0 || s.MapClass >= NumMapClasses {
		return
	}
	if m.replayCap <= 0 {
		m.replayCap = defaultReplayCap
	}
	maxPerClass := m.replayCap / NumMapClasses
	if maxPerClass < 8 {
		maxPerClass = 8
	}
	sameIdxs := make([]int, 0, maxPerClass+1)
	for i, rs := range m.replay {
		if rs.MapClass == s.MapClass {
			sameIdxs = append(sameIdxs, i)
		}
	}
	if len(sameIdxs) >= maxPerClass {
		victim := sameIdxs[m.replayCursor%len(sameIdxs)]
		m.replay[victim] = s
		m.replayCursor++
		return
	}
	if len(m.replay) < m.replayCap {
		m.replay = append(m.replay, s)
		return
	}
	m.replay[m.replayCursor%m.replayCap] = s
	m.replayCursor = (m.replayCursor + 1) % m.replayCap
}

func (m *Model) trainLoRABatchLocked(batch []Sample, lr, l2Anchor float32) TrainStats {
	if len(batch) == 0 || m.LoRARank <= 0 {
		return TrainStats{}
	}
	dInA := make([]float32, len(m.LoRAIn.A.Data))
	dInB := make([]float32, len(m.LoRAIn.B.Data))
	dR1A := make([]float32, len(m.LoRARes1.A.Data))
	dR1B := make([]float32, len(m.LoRARes1.B.Data))
	dR2A := make([]float32, len(m.LoRARes2.A.Data))
	dR2B := make([]float32, len(m.LoRARes2.B.Data))
	dR3A := make([]float32, len(m.LoRARes3.A.Data))
	dR3B := make([]float32, len(m.LoRARes3.B.Data))
	dR4A := make([]float32, len(m.LoRARes4.A.Data))
	dR4B := make([]float32, len(m.LoRARes4.B.Data))
	dEA := make([]float32, len(m.LoRAECU.A.Data))
	dEB := make([]float32, len(m.LoRAECU.B.Data))
	dMA := make([]float32, len(m.LoRAMap.A.Data))
	dMB := make([]float32, len(m.LoRAMap.B.Data))
	dFA := make([]float32, len(m.LoRAFormat.A.Data))
	dFB := make([]float32, len(m.LoRAFormat.B.Data))
	dAnA := make([]float32, len(m.LoRAAnomaly.A.Data))
	dAnB := make([]float32, len(m.LoRAAnomaly.B.Data))

	var totalLoss float32
	invN := float32(1.0 / float64(len(batch)))

	for _, s := range batch {
		w := s.Weight
		if w <= 0 {
			w = 1.0
		}
		w *= invN
		c := m.forwardLocked(s.Features, true)

		var dEmb [HiddenDim]float32
		lossECU, gECU := CrossEntropyLossAndGrad(c.lECU[:], s.ECUClass, m.effTempECU(), w*0.8)
		lossMap, gMap := CrossEntropyLossAndGrad(c.lMap[:], s.MapClass, m.effTempMap(), w*1.2)
		lossFmt, gFmt := CrossEntropyLossAndGrad(c.lFmt[:], s.FormatClass, m.effTempFmt(), w*0.7)
		totalLoss += lossECU + lossMap + lossFmt

		m.HeadECU.Backward(c.emb[:], gECU, dEmb[:], nil, nil, true)
		m.LoRAECU.Backward(c.emb[:], c.hLoRAECU, gECU, dEA, dEB, dEmb[:])

		m.HeadMap.Backward(c.emb[:], gMap, dEmb[:], nil, nil, true)
		m.LoRAMap.Backward(c.emb[:], c.hLoRAMap, gMap, dMA, dMB, dEmb[:])

		m.HeadFormat.Backward(c.emb[:], gFmt, dEmb[:], nil, nil, true)
		m.LoRAFormat.Backward(c.emb[:], c.hLoRAFmt, gFmt, dFA, dFB, dEmb[:])

		if s.AnomalyLabel >= 0 {
			p := sigmoid32(c.lAnom[0])
			y := s.AnomalyLabel
			if y > 1 {
				y = 1
			}
			pc := p
			if pc < 1e-6 {
				pc = 1e-6
			} else if pc > 1-1e-6 {
				pc = 1 - 1e-6
			}
			bce := -(y*float32(math.Log(float64(pc))) + (1-y)*float32(math.Log(float64(1-pc)))) * w * 0.5
			totalLoss += bce
			gAn := []float32{(p - y) * w * 0.5}
			m.HeadAnomaly.Backward(c.emb[:], gAn, dEmb[:], nil, nil, true)
			m.LoRAAnomaly.Backward(c.emb[:], c.hLoRAAnom, gAn, dAnA, dAnB, dEmb[:])
		}

		// Backward Bloque Residual 2 (base congelada + LoRA)
		var dRes2, dA3, dZ3, dH1 [HiddenDim]float32
		m.RMSNorm3.Backward(c.res2[:], dEmb[:], dRes2[:], nil, c.invR3)
		m.Res4.Backward(c.a3[:], dRes2[:], dA3[:], nil, nil, false)
		m.LoRARes4.Backward(c.a3[:], c.hLoRARes4, dRes2[:], dR4A, dR4B, dA3[:])
		for i := 0; i < HiddenDim; i++ {
			dZ3[i] = dA3[i] * geluGrad(c.z3[i])
		}
		m.Res3.Backward(c.h1[:], dZ3[:], dH1[:], nil, nil, false)
		m.LoRARes3.Backward(c.h1[:], c.hLoRARes3, dZ3[:], dR3A, dR3B, dH1[:])
		for i := 0; i < HiddenDim; i++ {
			dH1[i] += dRes2[i]
		}

		// Backward Bloque Residual 1 (base congelada + LoRA)
		var dRes1, dA1, dZ1, dH0, dN0, dZ0 [HiddenDim]float32
		m.RMSNorm2.Backward(c.res1[:], dH1[:], dRes1[:], nil, c.invR2)
		m.Res2.Backward(c.a1[:], dRes1[:], dA1[:], nil, nil, false)
		m.LoRARes2.Backward(c.a1[:], c.hLoRARes2, dRes1[:], dR2A, dR2B, dA1[:])
		for i := 0; i < HiddenDim; i++ {
			dZ1[i] = dA1[i] * geluGrad(c.z1[i])
		}
		m.Res1.Backward(c.h0[:], dZ1[:], dH0[:], nil, nil, false)
		m.LoRARes1.Backward(c.h0[:], c.hLoRARes1, dZ1[:], dR1A, dR1B, dH0[:])
		for i := 0; i < HiddenDim; i++ {
			dH0[i] += dRes1[i]
			dN0[i] = dH0[i] * geluGrad(c.n0[i])
		}

		m.RMSNorm1.Backward(c.z0[:], dN0[:], dZ0[:], nil, c.invR1)
		m.LoRAIn.Backward(c.xNorm[:], c.hLoRAIn, dZ0[:], dInA, dInB, nil)
	}

	norm := ClipSlices(1.5, dInA, dInB, dR1A, dR1B, dR2A, dR2B, dR3A, dR3B, dR4A, dR4B,
		dEA, dEB, dMA, dMB, dFA, dFB, dAnA, dAnB)

	m.loraStep++
	st := m.loraStep
	// FFA-LoRA: con A congelada todos los nodos comparten exactamente la misma proyección A,
	// eliminando términos cruzados B_avg*A_avg != avg(B_i*A_i) e impidiendo explosión de norma.
	if !m.freezeLoRAA {
		const aDecay = float32(1e-4)
		AdamWStep(m.LoRAIn.A.Data, dInA, m.LoRAIn.mA, m.LoRAIn.vA, lr, aDecay, st)
		AdamWStep(m.LoRARes1.A.Data, dR1A, m.LoRARes1.mA, m.LoRARes1.vA, lr, aDecay, st)
		AdamWStep(m.LoRARes2.A.Data, dR2A, m.LoRARes2.mA, m.LoRARes2.vA, lr, aDecay, st)
		AdamWStep(m.LoRARes3.A.Data, dR3A, m.LoRARes3.mA, m.LoRARes3.vA, lr, aDecay, st)
		AdamWStep(m.LoRARes4.A.Data, dR4A, m.LoRARes4.mA, m.LoRARes4.vA, lr, aDecay, st)
		AdamWStep(m.LoRAECU.A.Data, dEA, m.LoRAECU.mA, m.LoRAECU.vA, lr, aDecay, st)
		AdamWStep(m.LoRAMap.A.Data, dMA, m.LoRAMap.mA, m.LoRAMap.vA, lr, aDecay, st)
		AdamWStep(m.LoRAFormat.A.Data, dFA, m.LoRAFormat.mA, m.LoRAFormat.vA, lr, aDecay, st)
		AdamWStep(m.LoRAAnomaly.A.Data, dAnA, m.LoRAAnomaly.mA, m.LoRAAnomaly.vA, lr, aDecay, st)
	}
	AdamWStep(m.LoRAIn.B.Data, dInB, m.LoRAIn.mB, m.LoRAIn.vB, lr, l2Anchor, st)
	AdamWStep(m.LoRARes1.B.Data, dR1B, m.LoRARes1.mB, m.LoRARes1.vB, lr, l2Anchor, st)
	AdamWStep(m.LoRARes2.B.Data, dR2B, m.LoRARes2.mB, m.LoRARes2.vB, lr, l2Anchor, st)
	AdamWStep(m.LoRARes3.B.Data, dR3B, m.LoRARes3.mB, m.LoRARes3.vB, lr, l2Anchor, st)
	AdamWStep(m.LoRARes4.B.Data, dR4B, m.LoRARes4.mB, m.LoRARes4.vB, lr, l2Anchor, st)
	AdamWStep(m.LoRAECU.B.Data, dEB, m.LoRAECU.mB, m.LoRAECU.vB, lr, l2Anchor, st)
	AdamWStep(m.LoRAMap.B.Data, dMB, m.LoRAMap.mB, m.LoRAMap.vB, lr, l2Anchor, st)
	AdamWStep(m.LoRAFormat.B.Data, dFB, m.LoRAFormat.mB, m.LoRAFormat.vB, lr, l2Anchor, st)
	AdamWStep(m.LoRAAnomaly.B.Data, dAnB, m.LoRAAnomaly.mB, m.LoRAAnomaly.vB, lr, l2Anchor, st)

	// Cota dura post-paso sobre ||B||_2 para evitar saturación en sesiones muy largas.
	ClipSlices(maxLocalLoRABNorm, m.loraBSlicesLocked()...)

	return TrainStats{
		Loss:        totalLoss,
		GradNorm:    norm,
		SamplesUsed: len(batch),
		LoRAStep:    st,
	}
}

// ResetAdapter borra la adaptación local del usuario restaurando prototipos y semilla replay base.
func (m *Model) ResetAdapter() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.v4 != nil {
		m.v4.resetAdapterLocked()
		return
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
	m.MapPrototypes = m.basePrototypes
	m.MapProtoCounts = m.baseProtoCounts
	m.replay = append([]Sample(nil), m.baseReplay...)
	m.replayCursor = 0
}

// CanonicalLoRALayerNames orden canónico de las 18 matrices de adaptación LoRA v3.
var CanonicalLoRALayerNames = []string{
	"in.A", "in.B",
	"res1.A", "res1.B",
	"res2.A", "res2.B",
	"res3.A", "res3.B",
	"res4.A", "res4.B",
	"ecu.A", "ecu.B",
	"map.A", "map.B",
	"fmt.A", "fmt.B",
	"anom.A", "anom.B",
}

func (m *Model) loraTargetMapLocked() map[string][]float32 {
	return map[string][]float32{
		"in.A":   m.LoRAIn.A.Data,
		"in.B":   m.LoRAIn.B.Data,
		"res1.A": m.LoRARes1.A.Data,
		"res1.B": m.LoRARes1.B.Data,
		"res2.A": m.LoRARes2.A.Data,
		"res2.B": m.LoRARes2.B.Data,
		"res3.A": m.LoRARes3.A.Data,
		"res3.B": m.LoRARes3.B.Data,
		"res4.A": m.LoRARes4.A.Data,
		"res4.B": m.LoRARes4.B.Data,
		"ecu.A":  m.LoRAECU.A.Data,
		"ecu.B":  m.LoRAECU.B.Data,
		"map.A":  m.LoRAMap.A.Data,
		"map.B":  m.LoRAMap.B.Data,
		"fmt.A":  m.LoRAFormat.A.Data,
		"fmt.B":  m.LoRAFormat.B.Data,
		"anom.A": m.LoRAAnomaly.A.Data,
		"anom.B": m.LoRAAnomaly.B.Data,
	}
}

// ExpectedLoRALayerSizes devuelve el tamaño exacto esperado por nombre de capa LoRA (para validación en Hub).
func (m *Model) ExpectedLoRALayerSizes() map[string]int {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.v4 != nil {
		return m.v4.expectedLoRALayerSizes()
	}
	t := m.loraTargetMapLocked()
	out := make(map[string]int, len(t))
	for k, v := range t {
		out[k] = len(v)
	}
	return out
}

// ExportLoRADelta empaqueta los pesos adaptados recortando únicamente las matrices B a maxL2Norm
// (sin encoger ni deformar la proyección Kaiming A) para intercambio federado o persistencia local.
func (m *Model) ExportLoRADelta(maxL2Norm float32) *LoRADelta {
	m.mu.RLock()
	defer m.mu.RUnlock()

	if m.v4 != nil {
		return m.v4.exportLoRADeltaLocked(m.ModelVersion, maxL2Norm)
	}
	if maxL2Norm <= 0 {
		maxL2Norm = 8.0
	}
	src := m.loraTargetMapLocked()
	layers := make(map[string][]float32, len(src))
	bSlices := make([][]float32, 0, len(CanonicalLoRABaseLayers))
	for _, k := range CanonicalLoRALayerNames {
		cp := cloneFloats(src[k])
		layers[k] = cp
		if len(k) >= 2 && k[len(k)-2:] == ".B" {
			bSlices = append(bSlices, cp)
		}
	}
	norm := ClipSlices(maxL2Norm, bSlices...)
	if norm > maxL2Norm {
		norm = maxL2Norm
	}
	var protos map[int][]float32
	var counts map[int]uint32
	for cls := 0; cls < NumMapClasses; cls++ {
		if m.MapProtoCounts[cls] > m.baseProtoCounts[cls] {
			if protos == nil {
				protos = make(map[int][]float32)
				counts = make(map[int]uint32)
			}
			protos[cls] = cloneFloats(m.MapPrototypes[cls][:])
			counts[cls] = m.MapProtoCounts[cls]
		}
	}
	return &LoRADelta{
		SchemaVersion:  FeatureSchemaVersion,
		BaseVersion:    m.ModelVersion,
		Rank:           m.LoRARank,
		Alpha:          m.LoRAIn.Alpha,
		SampleCount:    m.localSamples,
		LoRAStep:       m.loraStep,
		LastSharedStep: m.lastSharedStep,
		L2Norm:         norm,
		Layers:         layers,
		MapPrototypes:  protos,
		MapProtoCounts: counts,
	}
}

// ApplyLoRADelta carga un delta validado (p. ej. agregado desde el servidor o restaurado desde disco).
func (m *Model) ApplyLoRADelta(d *LoRADelta) error {
	if d == nil {
		return fmt.Errorf("neural: delta nulo")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.v4 != nil {
		return m.v4.applyLoRADeltaLocked(d)
	}
	if d.SchemaVersion != FeatureSchemaVersion {
		return fmt.Errorf("neural: schema incompatible (%d != %d)", d.SchemaVersion, FeatureSchemaVersion)
	}
	if d.Rank != m.LoRARank {
		return fmt.Errorf("neural: rango LoRA incompatible (%d != %d)", d.Rank, m.LoRARank)
	}
	targets := m.loraTargetMapLocked()
	for k, dst := range targets {
		src, ok := d.Layers[k]
		if !ok || len(src) != len(dst) {
			return fmt.Errorf("neural: capa %q faltante o tamaño inválido", k)
		}
		for _, v := range src {
			if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
				return fmt.Errorf("neural: valor no finito en capa %q", k)
			}
		}
	}
	for k, dst := range targets {
		copy(dst, d.Layers[k])
	}
	m.localSamples = d.SampleCount
	if d.LoRAStep > 0 {
		m.loraStep = d.LoRAStep
	}
	if d.LastSharedStep > 0 {
		m.lastSharedStep = d.LastSharedStep
		if d.LastSharedStep >= m.loraStep {
			m.lastSharedSamples = m.localSamples
		}
	}
	for cls, vec := range d.MapPrototypes {
		if cls >= 0 && cls < NumMapClasses && len(vec) == HiddenDim {
			valid := true
			for _, v := range vec {
				if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
					valid = false
					break
				}
			}
			if valid {
				copy(m.MapPrototypes[cls][:], vec)
				if cnt := d.MapProtoCounts[cls]; cnt > m.MapProtoCounts[cls] {
					m.MapProtoCounts[cls] = cnt
				} else if m.MapProtoCounts[cls] == 0 {
					m.MapProtoCounts[cls] = 1
				}
			}
		}
	}
	return nil
}

// MergeLoRAIntoBase consolida permanentemente el adaptador LoRA en los pesos base
// (usado en el servidor tras validar un ciclo federado) y resetea LoRA a cero.
func (m *Model) MergeLoRAIntoBase() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.v4 != nil {
		m.v4.mergeLoRAIntoBaseLocked(&m.ModelVersion)
		return
	}
	mergeLayer(m.InProj, m.LoRAIn)
	mergeLayer(m.Res1, m.LoRARes1)
	mergeLayer(m.Res2, m.LoRARes2)
	mergeLayer(m.Res3, m.LoRARes3)
	mergeLayer(m.Res4, m.LoRARes4)
	mergeLayer(m.HeadECU, m.LoRAECU)
	mergeLayer(m.HeadMap, m.LoRAMap)
	mergeLayer(m.HeadFormat, m.LoRAFormat)
	mergeLayer(m.HeadAnomaly, m.LoRAAnomaly)
	m.LoRAIn.Reset()
	m.LoRARes1.Reset()
	m.LoRARes2.Reset()
	m.LoRARes3.Reset()
	m.LoRARes4.Reset()
	m.LoRAECU.Reset()
	m.LoRAMap.Reset()
	m.LoRAFormat.Reset()
	m.LoRAAnomaly.Reset()
	m.ModelVersion++
}

func mergeLayer(lin *Linear, la *LoRAAdapter) {
	if lin == nil || la == nil || la.Rank <= 0 {
		return
	}
	scale := la.Scale()
	for o := 0; o < la.Out; o++ {
		wOff := o * la.In
		bOff := o * la.Rank
		for c := 0; c < la.In; c++ {
			var sum float32
			for r := 0; r < la.Rank; r++ {
				sum += la.B.Data[bOff+r] * la.A.Data[r*la.In+c]
			}
			lin.W.Data[wOff+c] += scale * sum
		}
	}
}

func cloneFloats(src []float32) []float32 {
	out := make([]float32, len(src))
	copy(out, src)
	return out
}

func argmax(v []float32) (int, float32) {
	if len(v) == 0 {
		return 0, 0
	}
	bestI := 0
	bestV := v[0]
	for i := 1; i < len(v); i++ {
		if v[i] > bestV {
			bestV = v[i]
			bestI = i
		}
	}
	return bestI, bestV
}
