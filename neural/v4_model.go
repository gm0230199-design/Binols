// Motor Neuronal v4-Pro (High-Capacity Pure-Go Architecture, ~440k params, 5.2x v3):
//   - Dual-branch encoder:
//       * Spatial 2D mini-CNN over 8x8 surface (Conv3x3 1->16 -> SiLU -> Conv3x3 16->32 -> SiLU -> Avg+Max Pool = 64)
//       * Clean 80-dim tabular/axis/ROM branch (strict raw vs physical separation)
//   - Stem(144->256) + RMSNorm + 3x Pre-RMSNorm SwiGLU(256, inner=144) + Final RMSNorm(256)
//   - Deep 2-layer specialized heads: HeadMap (256->128->16), HeadECU (256->96->12), HeadFormat (256->11), HeadAnomaly (256->1)
//   - FFA-LoRA (Frozen-A, rank=8, alpha=8) across 16 linear layers -> ZERO FedAvg cross-term drift
//   - Dropout + Label Smoothing + Stratified Replay Seed + 256-dim OOD Prototypes
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package neural

import (
	"fmt"
	"math"
	"math/rand"
	"runtime"
	"sync"
)

// SampleV4 representa una muestra anónima v4-Pro (80 tabulares + 64 espaciales 8x8 = 144 floats).
type SampleV4 struct {
	Features     [V4InputDim]float32
	ECUClass     int     // 0..NumECUClasses-1, o -1 si desconocido
	MapClass     int     // 0..NumMapClasses-1, o -1 si desconocido
	FormatClass  int     // 0..NumFormatClasses-1, o -1 si desconocido
	AnomalyLabel float32 // 0.0 (normal), 1.0 (anómalo/ruido), o < 0 si no etiquetado
	Weight       float32 // peso relativo de la muestra (default 1.0)
}

// TrainV4Options controla hiperparámetros de regularización para entrenamiento base v4-Pro.
type TrainV4Options struct {
	LR          float32
	WeightDecay float32
	Dropout     float32 // p. ej. 0.12 en train, 0 en inferencia
	LabelSmooth float32 // p. ej. 0.05 en train
}

// CanonicalV4LoRABaseLayers orden estable de las 16 capas base adaptables mediante FFA-LoRA en v4-Pro.
var CanonicalV4LoRABaseLayers = []string{
	"stem",
	"b0.gate", "b0.val", "b0.out",
	"b1.gate", "b1.val", "b1.out",
	"b2.gate", "b2.val", "b2.out",
	"map1", "map2",
	"ecu1", "ecu2",
	"fmt", "anom",
}

// CanonicalV4LoRALayerNames orden canónico de las 32 matrices (A, B) FFA-LoRA en v4-Pro.
var CanonicalV4LoRALayerNames = func() []string {
	out := make([]string, 0, len(CanonicalV4LoRABaseLayers)*2)
	for _, base := range CanonicalV4LoRABaseLayers {
		out = append(out, base+".A", base+".B")
	}
	return out
}()

// V4Core contiene los pesos, adaptadores FFA-LoRA, prototipos 256-dim y estado del Motor v4-Pro.
type V4Core struct {
	Scaler FeatureScalerV4

	// Rama espacial 2D mini-CNN sobre rejilla 8x8
	Conv1 *Conv2D3x3 // 1 -> 16
	Conv2 *Conv2D3x3 // 16 -> 32

	// Fusión tabular(80)+visual(64)=144 -> 256 + 3x SwiGLU(256, 144)
	Stem      *Linear
	StemNorm  *RMSNorm
	Blocks    [V4NumBlocks]*SwiGLUBlock
	FinalNorm *RMSNorm

	// Cabezas especializadas (Map y ECU de 2 capas)
	HeadMap1    *Linear // 256 -> 128
	HeadMap2    *Linear // 128 -> 16
	HeadECU1    *Linear // 256 -> 96
	HeadECU2    *Linear // 96 -> 12
	HeadFormat  *Linear // 256 -> 11
	HeadAnomaly *Linear // 256 -> 1

	// Prototipos OOD en espacio completo 256-dim
	MapPrototypes   [NumMapClasses][V4HiddenDim]float32
	MapProtoCounts  [NumMapClasses]uint32
	basePrototypes  [NumMapClasses][V4HiddenDim]float32
	baseProtoCounts [NumMapClasses]uint32

	// Adaptadores FFA-LoRA (A congelada, B entrenable) sobre las 16 capas lineales
	LoRARank int
	LoRA     map[string]*LoRAAdapter

	baseStep          int
	loraStep          int
	lastSharedStep    int
	lastSharedSamples int
	localSamples      int
	replay            []SampleV4
	baseReplay        []SampleV4
	replayCap         int
	replayCursor      int
	rng               *rand.Rand
}

// NewModelV4 crea un motor neuronal v4-Pro de alta capacidad (~440k params, CNN 2D 8x8 + 3xSwiGLU(256))
// envuelto dentro de *Model con soporte transparente en codec BNN1 (FeatureSchemaVersion=3).
func NewModelV4(seed int64) *Model {
	if seed == 0 {
		seed = 72401
	}
	rng := rand.New(rand.NewSource(seed))
	core := newV4Core(rng)
	m := &Model{
		ModelVersion: 1,
		Temperature:  1.0,
		TempECU:      1.0,
		TempFormat:   1.0,
		OODThreshold: 0.62,
		LoRARank:     core.LoRARank,
		freezeLoRAA:  true,
		v4:           core,
		rng:          rng,
	}
	return m
}

func newV4Core(rng *rand.Rand) *V4Core {
	rank := V4LoRARank
	alpha := float32(V4LoRAAlpha)

	c := &V4Core{
		Scaler:      DefaultFeatureScalerV4(),
		Conv1:       NewConv2D3x3(1, V4Conv1Ch, rng),
		Conv2:       NewConv2D3x3(V4Conv1Ch, V4Conv2Ch, rng),
		Stem:        NewLinear(V4StemInDim, V4HiddenDim, rng, false),
		StemNorm:    NewRMSNorm(V4HiddenDim),
		FinalNorm:   NewRMSNorm(V4HiddenDim),
		HeadMap1:    NewLinear(V4HiddenDim, V4MapHeadMid, rng, false),
		HeadMap2:    NewLinear(V4MapHeadMid, NumMapClasses, rng, true),
		HeadECU1:    NewLinear(V4HiddenDim, V4ECUHeadMid, rng, false),
		HeadECU2:    NewLinear(V4ECUHeadMid, NumECUClasses, rng, true),
		HeadFormat:  NewLinear(V4HiddenDim, NumFormatClasses, rng, true),
		HeadAnomaly: NewLinear(V4HiddenDim, 1, rng, true),
		LoRARank:    rank,
		replayCap:   defaultReplayCap,
		rng:         rng,
	}
	for i := 0; i < V4NumBlocks; i++ {
		c.Blocks[i] = NewSwiGLUBlock(V4HiddenDim, V4SwiGLUInner, rng)
	}
	c.LoRA = map[string]*LoRAAdapter{
		"stem":    NewLoRAAdapter(V4StemInDim, V4HiddenDim, rank, alpha, rng),
		"b0.gate": NewLoRAAdapter(V4HiddenDim, V4SwiGLUInner, rank, alpha, rng),
		"b0.val":  NewLoRAAdapter(V4HiddenDim, V4SwiGLUInner, rank, alpha, rng),
		"b0.out":  NewLoRAAdapter(V4SwiGLUInner, V4HiddenDim, rank, alpha, rng),
		"b1.gate": NewLoRAAdapter(V4HiddenDim, V4SwiGLUInner, rank, alpha, rng),
		"b1.val":  NewLoRAAdapter(V4HiddenDim, V4SwiGLUInner, rank, alpha, rng),
		"b1.out":  NewLoRAAdapter(V4SwiGLUInner, V4HiddenDim, rank, alpha, rng),
		"b2.gate": NewLoRAAdapter(V4HiddenDim, V4SwiGLUInner, rank, alpha, rng),
		"b2.val":  NewLoRAAdapter(V4HiddenDim, V4SwiGLUInner, rank, alpha, rng),
		"b2.out":  NewLoRAAdapter(V4SwiGLUInner, V4HiddenDim, rank, alpha, rng),
		"map1":    NewLoRAAdapter(V4HiddenDim, V4MapHeadMid, rank, alpha, rng),
		"map2":    NewLoRAAdapter(V4MapHeadMid, NumMapClasses, rank, alpha, rng),
		"ecu1":    NewLoRAAdapter(V4HiddenDim, V4ECUHeadMid, rank, alpha, rng),
		"ecu2":    NewLoRAAdapter(V4ECUHeadMid, NumECUClasses, rank, alpha, rng),
		"fmt":     NewLoRAAdapter(V4HiddenDim, NumFormatClasses, rank, alpha, rng),
		"anom":    NewLoRAAdapter(V4HiddenDim, 1, rank, alpha, rng),
	}
	return c
}

// ParamCount cuenta el total exacto de parámetros entrenables base en v4-Pro.
func (c *V4Core) ParamCount() int {
	total := len(c.Conv1.W.Data) + len(c.Conv1.B) + len(c.Conv2.W.Data) + len(c.Conv2.B)
	total += len(c.Stem.W.Data) + len(c.Stem.B) + len(c.StemNorm.Gamma) + len(c.FinalNorm.Gamma)
	for _, b := range c.Blocks {
		total += len(b.Norm.Gamma) +
			len(b.WGate.W.Data) + len(b.WGate.B) +
			len(b.WVal.W.Data) + len(b.WVal.B) +
			len(b.WOut.W.Data) + len(b.WOut.B)
	}
	for _, lin := range []*Linear{c.HeadMap1, c.HeadMap2, c.HeadECU1, c.HeadECU2, c.HeadFormat, c.HeadAnomaly} {
		total += len(lin.W.Data) + len(lin.B)
	}
	return total
}

func (c *V4Core) linearMap() map[string]*Linear {
	return map[string]*Linear{
		"stem":    c.Stem,
		"b0.gate": c.Blocks[0].WGate,
		"b0.val":  c.Blocks[0].WVal,
		"b0.out":  c.Blocks[0].WOut,
		"b1.gate": c.Blocks[1].WGate,
		"b1.val":  c.Blocks[1].WVal,
		"b1.out":  c.Blocks[1].WOut,
		"b2.gate": c.Blocks[2].WGate,
		"b2.val":  c.Blocks[2].WVal,
		"b2.out":  c.Blocks[2].WOut,
		"map1":    c.HeadMap1,
		"map2":    c.HeadMap2,
		"ecu1":    c.HeadECU1,
		"ecu2":    c.HeadECU2,
		"fmt":     c.HeadFormat,
		"anom":    c.HeadAnomaly,
	}
}

func (c *V4Core) expectedLoRALayerSizes() map[string]int {
	out := make(map[string]int, len(CanonicalV4LoRALayerNames))
	for _, base := range CanonicalV4LoRABaseLayers {
		la := c.LoRA[base]
		out[base+".A"] = len(la.A.Data)
		out[base+".B"] = len(la.B.Data)
	}
	return out
}

func (c *V4Core) loraBSlicesLocked() [][]float32 {
	out := make([][]float32, 0, len(CanonicalV4LoRABaseLayers))
	for _, base := range CanonicalV4LoRABaseLayers {
		out = append(out, c.LoRA[base].B.Data)
	}
	return out
}

func (c *V4Core) loraBNormLocked() float32 {
	return sliceL2Norm(c.loraBSlicesLocked()...)
}

type v4BlockCache struct {
	xIn   [V4HiddenDim]float32
	invR  float32
	norm  [V4HiddenDim]float32
	gPre  [V4SwiGLUInner]float32
	gAct  [V4SwiGLUInner]float32
	vPre  [V4SwiGLUInner]float32
	prod  [V4SwiGLUInner]float32
	dropM [V4SwiGLUInner]float32
	out   [V4HiddenDim]float32
}

type v4ForwardCache struct {
	tab   [V4TabularDim]float32
	grid  [V4SurfaceDim]float32
	c1Pre [V4Conv1Ch * V4SurfaceDim]float32
	c1Act [V4Conv1Ch * V4SurfaceDim]float32
	c2Pre [V4Conv2Ch * V4SurfaceDim]float32
	c2Act [V4Conv2Ch * V4SurfaceDim]float32
	maxIx [V4Conv2Ch]int
	vis   [V4VisualDim]float32

	stemIn [V4StemInDim]float32
	stemZ  [V4HiddenDim]float32
	invRS  float32
	h0     [V4HiddenDim]float32

	blk [V4NumBlocks]v4BlockCache

	preFinal [V4HiddenDim]float32
	invRF    float32
	emb      [V4HiddenDim]float32

	mapMidPre [V4MapHeadMid]float32
	mapMidAct [V4MapHeadMid]float32
	mapDropM  [V4MapHeadMid]float32
	ecuMidPre [V4ECUHeadMid]float32
	ecuMidAct [V4ECUHeadMid]float32
	ecuDropM  [V4ECUHeadMid]float32

	lECU  [NumECUClasses]float32
	lMap  [NumMapClasses]float32
	lFmt  [NumFormatClasses]float32
	lAnom [1]float32

	hLoRA map[string][]float32
}

func (c *V4Core) forward(raw [V4InputDim]float32, useLoRA bool, dropout float32) v4ForwardCache {
	return c.forwardWithRNG(raw, useLoRA, dropout, c.rng)
}

func (c *V4Core) forwardWithRNG(raw [V4InputDim]float32, useLoRA bool, dropout float32, rng *rand.Rand) v4ForwardCache {
	var fc v4ForwardCache
	fc.tab, fc.grid = c.Scaler.Transform(raw)
	activeLoRA := useLoRA && c.LoRARank > 0 && (c.loraStep > 0 || c.localSamples > 0 || c.loraBNormLocked() > 0)
	if activeLoRA {
		fc.hLoRA = make(map[string][]float32, len(CanonicalV4LoRABaseLayers))
		for _, k := range CanonicalV4LoRABaseLayers {
			fc.hLoRA[k] = make([]float32, c.LoRARank)
		}
	}

	// 1. Mini-CNN 2D sobre la superficie 8x8
	c.Conv1.Forward(fc.grid[:], V4SurfaceGrid, V4SurfaceGrid, fc.c1Pre[:])
	for i := range fc.c1Pre {
		fc.c1Act[i] = siluForward(fc.c1Pre[i])
	}
	c.Conv2.Forward(fc.c1Act[:], V4SurfaceGrid, V4SurfaceGrid, fc.c2Pre[:])
	for i := range fc.c2Pre {
		fc.c2Act[i] = siluForward(fc.c2Pre[i])
	}
	GlobalAvgMaxPool2D(fc.c2Act[:], V4Conv2Ch, V4SurfaceGrid, V4SurfaceGrid, fc.vis[:], fc.maxIx[:])

	// 2. Concatenación [tabular(80) || visual(64)] -> Stem(144->256) -> RMSNorm
	copy(fc.stemIn[:V4TabularDim], fc.tab[:])
	copy(fc.stemIn[V4TabularDim:], fc.vis[:])
	c.Stem.Forward(fc.stemIn[:], fc.stemZ[:])
	if activeLoRA {
		c.LoRA["stem"].ForwardAdd(fc.stemIn[:], fc.hLoRA["stem"], fc.stemZ[:])
	}
	fc.invRS = c.StemNorm.Forward(fc.stemZ[:], fc.h0[:])

	// 3. 3 bloques residuales Pre-RMSNorm SwiGLU
	cur := fc.h0
	keepProb := float32(1.0)
	invKeep := float32(1.0)
	applyDrop := dropout > 0 && dropout < 0.8 && rng != nil
	if applyDrop {
		keepProb = 1.0 - dropout
		invKeep = 1.0 / keepProb
	}
	blkPrefixes := [V4NumBlocks]string{"b0", "b1", "b2"}
	for bi := 0; bi < V4NumBlocks; bi++ {
		blk := c.Blocks[bi]
		bc := &fc.blk[bi]
		bc.xIn = cur
		bc.invR = blk.Norm.Forward(bc.xIn[:], bc.norm[:])

		blk.WGate.Forward(bc.norm[:], bc.gPre[:])
		blk.WVal.Forward(bc.norm[:], bc.vPre[:])
		if activeLoRA {
			p := blkPrefixes[bi]
			c.LoRA[p+".gate"].ForwardAdd(bc.norm[:], fc.hLoRA[p+".gate"], bc.gPre[:])
			c.LoRA[p+".val"].ForwardAdd(bc.norm[:], fc.hLoRA[p+".val"], bc.vPre[:])
		}
		for i := 0; i < V4SwiGLUInner; i++ {
			ga := siluForward(bc.gPre[i])
			bc.gAct[i] = ga
			v := ga * bc.vPre[i]
			if applyDrop {
				if rng.Float32() < keepProb {
					bc.dropM[i] = invKeep
					v *= invKeep
				} else {
					bc.dropM[i] = 0
					v = 0
				}
			} else {
				bc.dropM[i] = 1.0
			}
			bc.prod[i] = v
		}
		blk.WOut.Forward(bc.prod[:], bc.out[:])
		if activeLoRA {
			p := blkPrefixes[bi]
			c.LoRA[p+".out"].ForwardAdd(bc.prod[:], fc.hLoRA[p+".out"], bc.out[:])
		}
		for i := 0; i < V4HiddenDim; i++ {
			cur[i] = bc.xIn[i] + bc.out[i]
		}
	}

	fc.preFinal = cur
	fc.invRF = c.FinalNorm.Forward(fc.preFinal[:], fc.emb[:])

	// 4. Cabezas 2-capas Map y ECU + cabezas Format y Anomaly
	c.HeadMap1.Forward(fc.emb[:], fc.mapMidPre[:])
	if activeLoRA {
		c.LoRA["map1"].ForwardAdd(fc.emb[:], fc.hLoRA["map1"], fc.mapMidPre[:])
	}
	for i := 0; i < V4MapHeadMid; i++ {
		v := siluForward(fc.mapMidPre[i])
		if applyDrop {
			if rng.Float32() < keepProb {
				fc.mapDropM[i] = invKeep
				v *= invKeep
			} else {
				fc.mapDropM[i] = 0
				v = 0
			}
		} else {
			fc.mapDropM[i] = 1.0
		}
		fc.mapMidAct[i] = v
	}
	c.HeadMap2.Forward(fc.mapMidAct[:], fc.lMap[:])
	if activeLoRA {
		c.LoRA["map2"].ForwardAdd(fc.mapMidAct[:], fc.hLoRA["map2"], fc.lMap[:])
	}

	c.HeadECU1.Forward(fc.emb[:], fc.ecuMidPre[:])
	if activeLoRA {
		c.LoRA["ecu1"].ForwardAdd(fc.emb[:], fc.hLoRA["ecu1"], fc.ecuMidPre[:])
	}
	for i := 0; i < V4ECUHeadMid; i++ {
		v := siluForward(fc.ecuMidPre[i])
		if applyDrop {
			if rng.Float32() < keepProb {
				fc.ecuDropM[i] = invKeep
				v *= invKeep
			} else {
				fc.ecuDropM[i] = 0
				v = 0
			}
		} else {
			fc.ecuDropM[i] = 1.0
		}
		fc.ecuMidAct[i] = v
	}
	c.HeadECU2.Forward(fc.ecuMidAct[:], fc.lECU[:])
	if activeLoRA {
		c.LoRA["ecu2"].ForwardAdd(fc.ecuMidAct[:], fc.hLoRA["ecu2"], fc.lECU[:])
	}

	c.HeadFormat.Forward(fc.emb[:], fc.lFmt[:])
	c.HeadAnomaly.Forward(fc.emb[:], fc.lAnom[:])
	if activeLoRA {
		c.LoRA["fmt"].ForwardAdd(fc.emb[:], fc.hLoRA["fmt"], fc.lFmt[:])
		c.LoRA["anom"].ForwardAdd(fc.emb[:], fc.hLoRA["anom"], fc.lAnom[:])
	}
	return fc
}

func (c *V4Core) prototypeDistanceLocked(emb []float32, mapClass int) float32 {
	if mapClass >= 0 && mapClass < NumMapClasses && c.MapProtoCounts[mapClass] > 0 {
		sim := cosineSimilarity(emb, c.MapPrototypes[mapClass][:])
		dist := (1.0 - sim) * 0.5
		if dist < 0 {
			return 0
		}
		if dist > 1 {
			return 1
		}
		return dist
	}
	bestSim := float32(-1.0)
	hasAny := false
	for k := 0; k < NumMapClasses; k++ {
		if c.MapProtoCounts[k] == 0 {
			continue
		}
		hasAny = true
		sim := cosineSimilarity(emb, c.MapPrototypes[k][:])
		if sim > bestSim {
			bestSim = sim
		}
	}
	if !hasAny {
		return 0.5
	}
	dist := (1.0 - bestSim) * 0.5
	if dist < 0 {
		return 0
	}
	if dist > 1 {
		return 1
	}
	return dist
}

func (c *V4Core) updatePrototypeLocked(emb []float32, mapClass int) {
	if mapClass < 0 || mapClass >= NumMapClasses {
		return
	}
	cnt := c.MapProtoCounts[mapClass]
	if cnt == 0 {
		copy(c.MapPrototypes[mapClass][:], emb)
		c.MapProtoCounts[mapClass] = 1
		return
	}
	alpha := float32(0.08)
	if cnt < 12 {
		alpha = 1.0 / float32(cnt+1)
	}
	for i := 0; i < V4HiddenDim; i++ {
		c.MapPrototypes[mapClass][i] = (1-alpha)*c.MapPrototypes[mapClass][i] + alpha*emb[i]
	}
	c.MapProtoCounts[mapClass] = cnt + 1
}

func (c *V4Core) snapshotBaseLocked() {
	c.basePrototypes = c.MapPrototypes
	c.baseProtoCounts = c.MapProtoCounts
	c.baseReplay = selectCompactReplaySeedV4(c.replay, maxSerializedReplayPerClass)
}

func selectCompactReplaySeedV4(pool []SampleV4, maxPerCls int) []SampleV4 {
	if len(pool) == 0 || maxPerCls <= 0 {
		return nil
	}
	counts := make(map[int]int, NumMapClasses)
	out := make([]SampleV4, 0, NumMapClasses*maxPerCls)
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

func (c *V4Core) pushReplayBalancedLocked(s SampleV4) {
	if s.MapClass < 0 || s.MapClass >= NumMapClasses {
		return
	}
	if c.replayCap <= 0 {
		c.replayCap = defaultReplayCap
	}
	maxPerClass := c.replayCap / NumMapClasses
	if maxPerClass < 8 {
		maxPerClass = 8
	}
	sameIdxs := make([]int, 0, maxPerClass+1)
	for i, rs := range c.replay {
		if rs.MapClass == s.MapClass {
			sameIdxs = append(sameIdxs, i)
		}
	}
	if len(sameIdxs) >= maxPerClass {
		victim := sameIdxs[c.replayCursor%len(sameIdxs)]
		c.replay[victim] = s
		c.replayCursor++
		return
	}
	if len(c.replay) < c.replayCap {
		c.replay = append(c.replay, s)
		return
	}
	c.replay[c.replayCursor%c.replayCap] = s
	c.replayCursor = (c.replayCursor + 1) % c.replayCap
}

// PredictV4 ejecuta inferencia v4-Pro (o proyecta automáticamente a v3 si el modelo cargado es v3).
func (m *Model) PredictV4(raw [V4InputDim]float32) Prediction {
	m.mu.RLock()
	if m.v4 == nil {
		m.mu.RUnlock()
		return m.Predict(ProjectV4FeaturesToV3(raw))
	}
	defer m.mu.RUnlock()
	return m.predictV4Locked(raw)
}

func (m *Model) predictV4Locked(raw [V4InputDim]float32) Prediction {
	fc := m.v4.forward(raw, true, 0)
	pECU := SoftmaxTemp(fc.lECU[:], m.effTempECU())
	pMap := SoftmaxTemp(fc.lMap[:], m.effTempMap())
	pFmt := SoftmaxTemp(fc.lFmt[:], m.effTempFmt())

	ecuIdx, ecuConf := argmax(pECU)
	mapIdx, mapConf := argmax(pMap)
	fmtIdx, fmtConf := argmax(pFmt)

	ent := PredictiveEntropyNormalized(pMap)
	anom := sigmoid32(fc.lAnom[0])
	protoDist := m.v4.prototypeDistanceLocked(fc.emb[:], mapIdx)

	ood := 0.40*ent + 0.35*protoDist + 0.25*anom
	if ood > 1 {
		ood = 1
	} else if ood < 0 {
		ood = 0
	}

	// Proyección compacta 256->128 (promedio por pares) para compatibilidad con Prediction.Embedding
	var emb128 [HiddenDim]float32
	for i := 0; i < HiddenDim; i++ {
		emb128[i] = 0.5 * (fc.emb[i*2] + fc.emb[i*2+1])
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
		Embedding:         emb128,
	}
}

// FitScalerV4 ajusta el escalador robusto v4 sobre los 80 rasgos tabulares.
func (m *Model) FitScalerV4(xs [][V4InputDim]float32) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.v4 != nil {
		m.v4.Scaler.Fit(xs)
	}
}

// SeedReplayV4 inyecta ejemplares semilla v4 en el buffer de replay base y activo.
func (m *Model) SeedReplayV4(seedSamples []SampleV4) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.v4 == nil {
		return
	}
	for _, s := range seedSamples {
		if s.MapClass >= 0 && s.MapClass < NumMapClasses {
			m.v4.pushReplayBalancedLocked(s)
		}
	}
	m.v4.baseReplay = selectCompactReplaySeedV4(m.v4.replay, maxSerializedReplayPerClass)
}

// TrainBaseBatchV4 entrena los pesos base del Motor v4-Pro (mini-CNN 2D + 3xSwiGLU + cabezas 2-capas)
// con Dropout, Label Smoothing, acumulación de gradientes multi-hilo determinista y AdamW desacoplado.
func (m *Model) TrainBaseBatchV4(samples []SampleV4, opts TrainV4Options) TrainStats {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.v4 == nil || len(samples) == 0 {
		return TrainStats{}
	}
	c := m.v4
	lr := opts.LR
	if lr <= 0 {
		lr = 0.003
	}

	type blkGrad struct {
		dNorm, dGW, dGB, dVW, dVB, dOW, dOB []float32
	}
	type v4GradAccum struct {
		dC1W, dC1B, dC2W, dC2B             []float32
		dStemW, dStemB, dStemRN, dFinalRN  []float32
		dBlks                              [V4NumBlocks]blkGrad
		dMap1W, dMap1B, dMap2W, dMap2B     []float32
		dECU1W, dECU1B, dECU2W, dECU2B     []float32
		dFmtW, dFmtB, dAnW, dAnB           []float32
		loss                               float32
	}
	newAccum := func() *v4GradAccum {
		g := &v4GradAccum{
			dC1W:     make([]float32, len(c.Conv1.W.Data)),
			dC1B:     make([]float32, len(c.Conv1.B)),
			dC2W:     make([]float32, len(c.Conv2.W.Data)),
			dC2B:     make([]float32, len(c.Conv2.B)),
			dStemW:   make([]float32, len(c.Stem.W.Data)),
			dStemB:   make([]float32, len(c.Stem.B)),
			dStemRN:  make([]float32, c.StemNorm.Dim),
			dFinalRN: make([]float32, c.FinalNorm.Dim),
			dMap1W:   make([]float32, len(c.HeadMap1.W.Data)),
			dMap1B:   make([]float32, len(c.HeadMap1.B)),
			dMap2W:   make([]float32, len(c.HeadMap2.W.Data)),
			dMap2B:   make([]float32, len(c.HeadMap2.B)),
			dECU1W:   make([]float32, len(c.HeadECU1.W.Data)),
			dECU1B:   make([]float32, len(c.HeadECU1.B)),
			dECU2W:   make([]float32, len(c.HeadECU2.W.Data)),
			dECU2B:   make([]float32, len(c.HeadECU2.B)),
			dFmtW:    make([]float32, len(c.HeadFormat.W.Data)),
			dFmtB:    make([]float32, len(c.HeadFormat.B)),
			dAnW:     make([]float32, len(c.HeadAnomaly.W.Data)),
			dAnB:     make([]float32, len(c.HeadAnomaly.B)),
		}
		for bi := 0; bi < V4NumBlocks; bi++ {
			b := c.Blocks[bi]
			g.dBlks[bi] = blkGrad{
				dNorm: make([]float32, b.Norm.Dim),
				dGW:   make([]float32, len(b.WGate.W.Data)),
				dGB:   make([]float32, len(b.WGate.B)),
				dVW:   make([]float32, len(b.WVal.W.Data)),
				dVB:   make([]float32, len(b.WVal.B)),
				dOW:   make([]float32, len(b.WOut.W.Data)),
				dOB:   make([]float32, len(b.WOut.B)),
			}
		}
		return g
	}
	slicesOf := func(g *v4GradAccum) [][]float32 {
		out := [][]float32{
			g.dC1W, g.dC1B, g.dC2W, g.dC2B,
			g.dStemW, g.dStemB, g.dStemRN, g.dFinalRN,
			g.dMap1W, g.dMap1B, g.dMap2W, g.dMap2B,
			g.dECU1W, g.dECU1B, g.dECU2W, g.dECU2B,
			g.dFmtW, g.dFmtB, g.dAnW, g.dAnB,
		}
		for bi := 0; bi < V4NumBlocks; bi++ {
			dg := &g.dBlks[bi]
			out = append(out, dg.dNorm, dg.dGW, dg.dGB, dg.dVW, dg.dVB, dg.dOW, dg.dOB)
		}
		return out
	}

	invN := float32(1.0 / float64(len(samples)))
	embs := make([][V4HiddenDim]float32, len(samples))

	processRange := func(start, end int, g *v4GradAccum, wrng *rand.Rand) {
		for idx := start; idx < end; idx++ {
			s := samples[idx]
			w := s.Weight
			if w <= 0 {
				w = 1.0
			}
			w *= invN
			fc := c.forwardWithRNG(s.Features, false, opts.Dropout, wrng)
			embs[idx] = fc.emb

			var dEmb [V4HiddenDim]float32
			lossECU, gECU := CrossEntropySmoothLossAndGrad(fc.lECU[:], s.ECUClass, 1.0, w*0.85, opts.LabelSmooth)
			lossMap, gMap := CrossEntropySmoothLossAndGrad(fc.lMap[:], s.MapClass, 1.0, w*1.35, opts.LabelSmooth)
			lossFmt, gFmt := CrossEntropySmoothLossAndGrad(fc.lFmt[:], s.FormatClass, 1.0, w*0.70, opts.LabelSmooth*0.5)
			g.loss += lossECU + lossMap + lossFmt

			// Backward HeadMap (2 capas)
			var dMapMidAct, dMapMidPre [V4MapHeadMid]float32
			c.HeadMap2.Backward(fc.mapMidAct[:], gMap, dMapMidAct[:], g.dMap2W, g.dMap2B, false)
			for i := 0; i < V4MapHeadMid; i++ {
				dMapMidPre[i] = dMapMidAct[i] * fc.mapDropM[i] * siluGrad(fc.mapMidPre[i])
			}
			c.HeadMap1.Backward(fc.emb[:], dMapMidPre[:], dEmb[:], g.dMap1W, g.dMap1B, true)

			// Backward HeadECU (2 capas)
			var dECUMidAct, dECUMidPre [V4ECUHeadMid]float32
			c.HeadECU2.Backward(fc.ecuMidAct[:], gECU, dECUMidAct[:], g.dECU2W, g.dECU2B, false)
			for i := 0; i < V4ECUHeadMid; i++ {
				dECUMidPre[i] = dECUMidAct[i] * fc.ecuDropM[i] * siluGrad(fc.ecuMidPre[i])
			}
			c.HeadECU1.Backward(fc.emb[:], dECUMidPre[:], dEmb[:], g.dECU1W, g.dECU1B, true)

			// Backward HeadFormat
			c.HeadFormat.Backward(fc.emb[:], gFmt, dEmb[:], g.dFmtW, g.dFmtB, true)

			// Backward HeadAnomaly
			if s.AnomalyLabel >= 0 {
				p := sigmoid32(fc.lAnom[0])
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
				bce := -(y*float32(math.Log(float64(pc))) + (1-y)*float32(math.Log(float64(1-pc)))) * w * 0.65
				g.loss += bce
				gAn := []float32{(p - y) * w * 0.65}
				c.HeadAnomaly.Backward(fc.emb[:], gAn, dEmb[:], g.dAnW, g.dAnB, true)
			}

			// Backward FinalRMSNorm
			var dCur [V4HiddenDim]float32
			c.FinalNorm.Backward(fc.preFinal[:], dEmb[:], dCur[:], g.dFinalRN, fc.invRF)

			// Backward 3 bloques SwiGLU en orden inverso
			for bi := V4NumBlocks - 1; bi >= 0; bi-- {
				blk := c.Blocks[bi]
				bc := &fc.blk[bi]
				dg := &g.dBlks[bi]

				var dProd, dGPre, dVPre [V4SwiGLUInner]float32
				blk.WOut.Backward(bc.prod[:], dCur[:], dProd[:], dg.dOW, dg.dOB, false)
				for i := 0; i < V4SwiGLUInner; i++ {
					dp := dProd[i] * bc.dropM[i]
					dVPre[i] = dp * bc.gAct[i]
					dGPre[i] = dp * bc.vPre[i] * siluGrad(bc.gPre[i])
				}
				var dNorm [V4HiddenDim]float32
				blk.WGate.Backward(bc.norm[:], dGPre[:], dNorm[:], dg.dGW, dg.dGB, false)
				blk.WVal.Backward(bc.norm[:], dVPre[:], dNorm[:], dg.dVW, dg.dVB, true)

				var dXBranch [V4HiddenDim]float32
				blk.Norm.Backward(bc.xIn[:], dNorm[:], dXBranch[:], dg.dNorm, bc.invR)
				for i := 0; i < V4HiddenDim; i++ {
					dCur[i] = dCur[i] + dXBranch[i]
				}
			}

			// Backward StemNorm + Stem
			var dStemZ [V4HiddenDim]float32
			var dStemIn [V4StemInDim]float32
			c.StemNorm.Backward(fc.stemZ[:], dCur[:], dStemZ[:], g.dStemRN, fc.invRS)
			c.Stem.Backward(fc.stemIn[:], dStemZ[:], dStemIn[:], g.dStemW, g.dStemB, false)

			// Backward Mini-CNN 2D sobre la rama visual [80..143]
			dVis := dStemIn[V4TabularDim:]
			var dC2Act, dC2Pre [V4Conv2Ch * V4SurfaceDim]float32
			GlobalAvgMaxPool2DBackward(dVis, V4Conv2Ch, V4SurfaceGrid, V4SurfaceGrid, fc.maxIx[:], dC2Act[:])
			for i := range dC2Act {
				dC2Pre[i] = dC2Act[i] * siluGrad(fc.c2Pre[i])
			}
			var dC1Act, dC1Pre [V4Conv1Ch * V4SurfaceDim]float32
			c.Conv2.Backward(fc.c1Act[:], dC2Pre[:], dC1Act[:], g.dC2W, g.dC2B, V4SurfaceGrid, V4SurfaceGrid)
			for i := range dC1Act {
				dC1Pre[i] = dC1Act[i] * siluGrad(fc.c1Pre[i])
			}
			c.Conv1.Backward(fc.grid[:], dC1Pre[:], nil, g.dC1W, g.dC1B, V4SurfaceGrid, V4SurfaceGrid)
		}
	}

	workers := runtime.GOMAXPROCS(0)
	if workers > len(samples)/2 {
		workers = len(samples) / 2
	}
	if workers < 1 || len(samples) < 8 {
		workers = 1
	}

	var acc *v4GradAccum
	if workers == 1 {
		acc = newAccum()
		processRange(0, len(samples), acc, c.rng)
	} else {
		partAccs := make([]*v4GradAccum, workers)
		baseSeed := c.rng.Int63()
		var wg sync.WaitGroup
		wg.Add(workers)
		for wi := 0; wi < workers; wi++ {
			start := (wi * len(samples)) / workers
			end := ((wi + 1) * len(samples)) / workers
			partAccs[wi] = newAccum()
			wrng := rand.New(rand.NewSource(baseSeed + int64(wi+1)*104729))
			go func(s, e int, ga *v4GradAccum, r *rand.Rand) {
				defer wg.Done()
				processRange(s, e, ga, r)
			}(start, end, partAccs[wi], wrng)
		}
		wg.Wait()
		acc = partAccs[0]
		dstSlices := slicesOf(acc)
		for wi := 1; wi < workers; wi++ {
			acc.loss += partAccs[wi].loss
			srcSlices := slicesOf(partAccs[wi])
			for si := range dstSlices {
				dst, src := dstSlices[si], srcSlices[si]
				for k := range dst {
					dst[k] += src[k]
				}
			}
		}
	}

	for idx, s := range samples {
		if s.MapClass > 0 && s.MapClass < NumMapClasses && s.AnomalyLabel <= 0.5 {
			c.updatePrototypeLocked(embs[idx][:], s.MapClass)
		}
		if s.MapClass >= 0 && s.MapClass < NumMapClasses && len(c.replay) < c.replayCap {
			c.pushReplayBalancedLocked(s)
		}
	}

	allGrads := slicesOf(acc)
	norm := ClipSlices(2.5, allGrads...)

	c.baseStep++
	st := c.baseStep
	wd := opts.WeightDecay

	AdamWStep(c.Conv1.W.Data, acc.dC1W, c.Conv1.mW, c.Conv1.vW, lr, wd, st)
	AdamWStep(c.Conv1.B, acc.dC1B, c.Conv1.mB, c.Conv1.vB, lr, 0, st)
	AdamWStep(c.Conv2.W.Data, acc.dC2W, c.Conv2.mW, c.Conv2.vW, lr, wd, st)
	AdamWStep(c.Conv2.B, acc.dC2B, c.Conv2.mB, c.Conv2.vB, lr, 0, st)
	AdamWStep(c.Stem.W.Data, acc.dStemW, c.Stem.mW, c.Stem.vW, lr, wd, st)
	AdamWStep(c.Stem.B, acc.dStemB, c.Stem.mB, c.Stem.vB, lr, 0, st)
	AdamWStep(c.StemNorm.Gamma, acc.dStemRN, c.StemNorm.mG, c.StemNorm.vG, lr, 0, st)
	AdamWStep(c.FinalNorm.Gamma, acc.dFinalRN, c.FinalNorm.mG, c.FinalNorm.vG, lr, 0, st)
	for bi := 0; bi < V4NumBlocks; bi++ {
		b := c.Blocks[bi]
		dg := &acc.dBlks[bi]
		AdamWStep(b.Norm.Gamma, dg.dNorm, b.Norm.mG, b.Norm.vG, lr, 0, st)
		AdamWStep(b.WGate.W.Data, dg.dGW, b.WGate.mW, b.WGate.vW, lr, wd, st)
		AdamWStep(b.WGate.B, dg.dGB, b.WGate.mB, b.WGate.vB, lr, 0, st)
		AdamWStep(b.WVal.W.Data, dg.dVW, b.WVal.mW, b.WVal.vW, lr, wd, st)
		AdamWStep(b.WVal.B, dg.dVB, b.WVal.mB, b.WVal.vB, lr, 0, st)
		AdamWStep(b.WOut.W.Data, dg.dOW, b.WOut.mW, b.WOut.vW, lr, wd, st)
		AdamWStep(b.WOut.B, dg.dOB, b.WOut.mB, b.WOut.vB, lr, 0, st)
	}
	AdamWStep(c.HeadMap1.W.Data, acc.dMap1W, c.HeadMap1.mW, c.HeadMap1.vW, lr, wd, st)
	AdamWStep(c.HeadMap1.B, acc.dMap1B, c.HeadMap1.mB, c.HeadMap1.vB, lr, 0, st)
	AdamWStep(c.HeadMap2.W.Data, acc.dMap2W, c.HeadMap2.mW, c.HeadMap2.vW, lr, wd, st)
	AdamWStep(c.HeadMap2.B, acc.dMap2B, c.HeadMap2.mB, c.HeadMap2.vB, lr, 0, st)
	AdamWStep(c.HeadECU1.W.Data, acc.dECU1W, c.HeadECU1.mW, c.HeadECU1.vW, lr, wd, st)
	AdamWStep(c.HeadECU1.B, acc.dECU1B, c.HeadECU1.mB, c.HeadECU1.vB, lr, 0, st)
	AdamWStep(c.HeadECU2.W.Data, acc.dECU2W, c.HeadECU2.mW, c.HeadECU2.vW, lr, wd, st)
	AdamWStep(c.HeadECU2.B, acc.dECU2B, c.HeadECU2.mB, c.HeadECU2.vB, lr, 0, st)
	AdamWStep(c.HeadFormat.W.Data, acc.dFmtW, c.HeadFormat.mW, c.HeadFormat.vW, lr, wd, st)
	AdamWStep(c.HeadFormat.B, acc.dFmtB, c.HeadFormat.mB, c.HeadFormat.vB, lr, 0, st)
	AdamWStep(c.HeadAnomaly.W.Data, acc.dAnW, c.HeadAnomaly.mW, c.HeadAnomaly.vW, lr, wd, st)
	AdamWStep(c.HeadAnomaly.B, acc.dAnB, c.HeadAnomaly.mB, c.HeadAnomaly.vB, lr, 0, st)

	c.snapshotBaseLocked()
	return TrainStats{
		Loss:        acc.loss,
		GradNorm:    norm,
		SamplesUsed: len(samples),
	}
}

// LearnFeedbackV4 entrena únicamente las matrices B (FFA-LoRA, A congelada) del Motor v4-Pro
// con replay buffer balanceado aleatorio, ancla L2 y cota de norma L2.
func (m *Model) LearnFeedbackV4(sample SampleV4, steps int, lr float32) TrainStats {
	m.mu.Lock()
	if m.v4 == nil {
		m.mu.Unlock()
		return m.LearnFeedback(Sample{
			Features:     ProjectV4FeaturesToV3(sample.Features),
			ECUClass:     sample.ECUClass,
			MapClass:     sample.MapClass,
			FormatClass:  sample.FormatClass,
			AnomalyLabel: sample.AnomalyLabel,
			Weight:       sample.Weight,
		}, steps, lr)
	}
	defer m.mu.Unlock()

	c := m.v4
	if sample.ECUClass < 0 && sample.MapClass < 0 && sample.FormatClass < 0 && sample.AnomalyLabel < 0 {
		return TrainStats{LoRAStep: c.loraStep}
	}
	if steps <= 0 {
		steps = 3
	}
	if lr <= 0 {
		lr = 0.006
	}
	if sample.Weight <= 0 {
		sample.Weight = 1.0
	}

	if sample.MapClass >= 0 && sample.MapClass < NumMapClasses {
		c.pushReplayBalancedLocked(sample)
	}
	c.localSamples++

	batch := make([]SampleV4, 0, 11)
	primary := sample
	primary.Weight *= 1.15
	batch = append(batch, primary)

	byClass := make(map[int][]int, NumMapClasses)
	for idx, rs := range c.replay {
		if rs.MapClass >= 0 && rs.MapClass < NumMapClasses {
			byClass[rs.MapClass] = append(byClass[rs.MapClass], idx)
		}
	}
	for _, cls := range c.rng.Perm(NumMapClasses) {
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
		s := c.replay[idxs[c.rng.Intn(len(idxs))]]
		s.Weight = 1.0
		batch = append(batch, s)
	}

	const l2Anchor = float32(0.045)
	var lastStats TrainStats
	for i := 0; i < steps; i++ {
		lastStats = m.trainV4LoRABatchLocked(batch, lr, l2Anchor)
	}

	if sample.MapClass > 0 && sample.MapClass < NumMapClasses && sample.AnomalyLabel <= 0.5 {
		fcAfter := c.forward(sample.Features, true, 0)
		c.updatePrototypeLocked(fcAfter.emb[:], sample.MapClass)
	}
	return lastStats
}

func (m *Model) trainV4LoRABatchLocked(batch []SampleV4, lr, l2Anchor float32) TrainStats {
	c := m.v4
	if len(batch) == 0 || c.LoRARank <= 0 {
		return TrainStats{}
	}
	dB := make(map[string][]float32, len(CanonicalV4LoRABaseLayers))
	for _, name := range CanonicalV4LoRABaseLayers {
		dB[name] = make([]float32, len(c.LoRA[name].B.Data))
	}

	var totalLoss float32
	invN := float32(1.0 / float64(len(batch)))
	blkPrefixes := [V4NumBlocks]string{"b0", "b1", "b2"}

	for _, s := range batch {
		w := s.Weight
		if w <= 0 {
			w = 1.0
		}
		w *= invN
		fc := c.forward(s.Features, true, 0)

		var dEmb [V4HiddenDim]float32
		lossECU, gECU := CrossEntropyLossAndGrad(fc.lECU[:], s.ECUClass, m.effTempECU(), w*0.85)
		lossMap, gMap := CrossEntropyLossAndGrad(fc.lMap[:], s.MapClass, m.effTempMap(), w*1.30)
		lossFmt, gFmt := CrossEntropyLossAndGrad(fc.lFmt[:], s.FormatClass, m.effTempFmt(), w*0.70)
		totalLoss += lossECU + lossMap + lossFmt

		// HeadMap (base congelada + FFA-LoRA solo dB)
		var dMapMidAct, dMapMidPre [V4MapHeadMid]float32
		c.HeadMap2.Backward(fc.mapMidAct[:], gMap, dMapMidAct[:], nil, nil, false)
		c.LoRA["map2"].Backward(fc.mapMidAct[:], fc.hLoRA["map2"], gMap, nil, dB["map2"], dMapMidAct[:])
		for i := 0; i < V4MapHeadMid; i++ {
			dMapMidPre[i] = dMapMidAct[i] * siluGrad(fc.mapMidPre[i])
		}
		c.HeadMap1.Backward(fc.emb[:], dMapMidPre[:], dEmb[:], nil, nil, true)
		c.LoRA["map1"].Backward(fc.emb[:], fc.hLoRA["map1"], dMapMidPre[:], nil, dB["map1"], dEmb[:])

		// HeadECU
		var dECUMidAct, dECUMidPre [V4ECUHeadMid]float32
		c.HeadECU2.Backward(fc.ecuMidAct[:], gECU, dECUMidAct[:], nil, nil, false)
		c.LoRA["ecu2"].Backward(fc.ecuMidAct[:], fc.hLoRA["ecu2"], gECU, nil, dB["ecu2"], dECUMidAct[:])
		for i := 0; i < V4ECUHeadMid; i++ {
			dECUMidPre[i] = dECUMidAct[i] * siluGrad(fc.ecuMidPre[i])
		}
		c.HeadECU1.Backward(fc.emb[:], dECUMidPre[:], dEmb[:], nil, nil, true)
		c.LoRA["ecu1"].Backward(fc.emb[:], fc.hLoRA["ecu1"], dECUMidPre[:], nil, dB["ecu1"], dEmb[:])

		// HeadFormat
		c.HeadFormat.Backward(fc.emb[:], gFmt, dEmb[:], nil, nil, true)
		c.LoRA["fmt"].Backward(fc.emb[:], fc.hLoRA["fmt"], gFmt, nil, dB["fmt"], dEmb[:])

		// HeadAnomaly
		if s.AnomalyLabel >= 0 {
			p := sigmoid32(fc.lAnom[0])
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
			bce := -(y*float32(math.Log(float64(pc))) + (1-y)*float32(math.Log(float64(1-pc)))) * w * 0.55
			totalLoss += bce
			gAn := []float32{(p - y) * w * 0.55}
			c.HeadAnomaly.Backward(fc.emb[:], gAn, dEmb[:], nil, nil, true)
			c.LoRA["anom"].Backward(fc.emb[:], fc.hLoRA["anom"], gAn, nil, dB["anom"], dEmb[:])
		}

		// FinalRMSNorm + 3 bloques SwiGLU
		var dCur [V4HiddenDim]float32
		c.FinalNorm.Backward(fc.preFinal[:], dEmb[:], dCur[:], nil, fc.invRF)

		for bi := V4NumBlocks - 1; bi >= 0; bi-- {
			blk := c.Blocks[bi]
			bc := &fc.blk[bi]
			p := blkPrefixes[bi]

			var dProd, dGPre, dVPre [V4SwiGLUInner]float32
			blk.WOut.Backward(bc.prod[:], dCur[:], dProd[:], nil, nil, false)
			c.LoRA[p+".out"].Backward(bc.prod[:], fc.hLoRA[p+".out"], dCur[:], nil, dB[p+".out"], dProd[:])
			for i := 0; i < V4SwiGLUInner; i++ {
				dVPre[i] = dProd[i] * bc.gAct[i]
				dGPre[i] = dProd[i] * bc.vPre[i] * siluGrad(bc.gPre[i])
			}
			var dNorm [V4HiddenDim]float32
			blk.WGate.Backward(bc.norm[:], dGPre[:], dNorm[:], nil, nil, false)
			c.LoRA[p+".gate"].Backward(bc.norm[:], fc.hLoRA[p+".gate"], dGPre[:], nil, dB[p+".gate"], dNorm[:])
			blk.WVal.Backward(bc.norm[:], dVPre[:], dNorm[:], nil, nil, true)
			c.LoRA[p+".val"].Backward(bc.norm[:], fc.hLoRA[p+".val"], dVPre[:], nil, dB[p+".val"], dNorm[:])

			var dXBranch [V4HiddenDim]float32
			blk.Norm.Backward(bc.xIn[:], dNorm[:], dXBranch[:], nil, bc.invR)
			for i := 0; i < V4HiddenDim; i++ {
				dCur[i] = dCur[i] + dXBranch[i]
			}
		}

		// StemNorm + Stem LoRA
		var dStemZ [V4HiddenDim]float32
		c.StemNorm.Backward(fc.stemZ[:], dCur[:], dStemZ[:], nil, fc.invRS)
		c.LoRA["stem"].Backward(fc.stemIn[:], fc.hLoRA["stem"], dStemZ[:], nil, dB["stem"], nil)
	}

	bGradSlices := make([][]float32, 0, len(CanonicalV4LoRABaseLayers))
	for _, name := range CanonicalV4LoRABaseLayers {
		bGradSlices = append(bGradSlices, dB[name])
	}
	norm := ClipSlices(1.5, bGradSlices...)

	c.loraStep++
	st := c.loraStep
	for _, name := range CanonicalV4LoRABaseLayers {
		la := c.LoRA[name]
		AdamWStep(la.B.Data, dB[name], la.mB, la.vB, lr, l2Anchor, st)
	}
	ClipSlices(maxLocalLoRABNorm, c.loraBSlicesLocked()...)

	return TrainStats{
		Loss:        totalLoss,
		GradNorm:    norm,
		SamplesUsed: len(batch),
		LoRAStep:    st,
	}
}

// CalibrateTemperaturesV4 ajusta temperaturas NLL independientes por cabeza sobre validación v4.
func (m *Model) CalibrateTemperaturesV4(val []SampleV4) {
	if len(val) == 0 {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.v4 == nil {
		return
	}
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
		fc := m.v4.forward(s.Features, false, 0)
		cache = append(cache, cachedLogits{
			lECU: fc.lECU, lMap: fc.lMap, lFmt: fc.lFmt,
			yECU: s.ECUClass, yMap: s.MapClass, yFmt: s.FormatClass,
		})
	}
	if len(cache) == 0 {
		return
	}
	fitTemp := func(kind int) float32 {
		bestT := float32(1.0)
		bestNLL := math.MaxFloat64
		for step := 0; step <= 27; step++ {
			t := float32(0.50 + float64(step)*0.05)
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
			if avg := nll / float64(cnt); avg < bestNLL {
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

func (c *V4Core) resetAdapterLocked() {
	for _, base := range CanonicalV4LoRABaseLayers {
		c.LoRA[base].Reset()
	}
	c.loraStep = 0
	c.localSamples = 0
	c.lastSharedStep = 0
	c.lastSharedSamples = 0
	c.MapPrototypes = c.basePrototypes
	c.MapProtoCounts = c.baseProtoCounts
	c.replay = append([]SampleV4(nil), c.baseReplay...)
	c.replayCursor = 0
}

func (c *V4Core) exportLoRADeltaLocked(modelVer uint64, maxL2Norm float32) *LoRADelta {
	if maxL2Norm <= 0 {
		maxL2Norm = 8.0
	}
	layers := make(map[string][]float32, len(CanonicalV4LoRALayerNames))
	bSlices := make([][]float32, 0, len(CanonicalV4LoRABaseLayers))
	for _, base := range CanonicalV4LoRABaseLayers {
		la := c.LoRA[base]
		layers[base+".A"] = cloneFloats(la.A.Data)
		cpB := cloneFloats(la.B.Data)
		layers[base+".B"] = cpB
		bSlices = append(bSlices, cpB)
	}
	norm := ClipSlices(maxL2Norm, bSlices...)
	if norm > maxL2Norm {
		norm = maxL2Norm
	}
	var protos map[int][]float32
	var counts map[int]uint32
	for cls := 0; cls < NumMapClasses; cls++ {
		if c.MapProtoCounts[cls] > c.baseProtoCounts[cls] {
			if protos == nil {
				protos = make(map[int][]float32)
				counts = make(map[int]uint32)
			}
			protos[cls] = cloneFloats(c.MapPrototypes[cls][:])
			counts[cls] = c.MapProtoCounts[cls]
		}
	}
	return &LoRADelta{
		SchemaVersion:  FeatureSchemaV4,
		BaseVersion:    modelVer,
		Rank:           c.LoRARank,
		Alpha:          c.LoRA["stem"].Alpha,
		SampleCount:    c.localSamples,
		LoRAStep:       c.loraStep,
		LastSharedStep: c.lastSharedStep,
		L2Norm:         norm,
		Layers:         layers,
		MapPrototypes:  protos,
		MapProtoCounts: counts,
	}
}

func (c *V4Core) applyLoRADeltaLocked(d *LoRADelta) error {
	if d.SchemaVersion != FeatureSchemaV4 {
		return fmt.Errorf("neural: schema v4 incompatible (%d != %d)", d.SchemaVersion, FeatureSchemaV4)
	}
	if d.Rank != c.LoRARank {
		return fmt.Errorf("neural: rango LoRA v4 incompatible (%d != %d)", d.Rank, c.LoRARank)
	}
	for _, base := range CanonicalV4LoRABaseLayers {
		la := c.LoRA[base]
		for _, pair := range []struct {
			key string
			dst []float32
		}{
			{base + ".A", la.A.Data},
			{base + ".B", la.B.Data},
		} {
			src, ok := d.Layers[pair.key]
			if !ok || len(src) != len(pair.dst) {
				return fmt.Errorf("neural: capa v4 %q faltante o tamaño inválido", pair.key)
			}
			for _, v := range src {
				if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
					return fmt.Errorf("neural: valor no finito en capa v4 %q", pair.key)
				}
			}
		}
	}
	for _, base := range CanonicalV4LoRABaseLayers {
		la := c.LoRA[base]
		copy(la.A.Data, d.Layers[base+".A"])
		copy(la.B.Data, d.Layers[base+".B"])
	}
	c.localSamples = d.SampleCount
	if d.LoRAStep > 0 {
		c.loraStep = d.LoRAStep
	}
	if d.LastSharedStep > 0 {
		c.lastSharedStep = d.LastSharedStep
		if d.LastSharedStep >= c.loraStep {
			c.lastSharedSamples = c.localSamples
		}
	}
	for cls, vec := range d.MapPrototypes {
		if cls >= 0 && cls < NumMapClasses && len(vec) == V4HiddenDim {
			valid := true
			for _, v := range vec {
				if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
					valid = false
					break
				}
			}
			if valid {
				copy(c.MapPrototypes[cls][:], vec)
				if cnt := d.MapProtoCounts[cls]; cnt > c.MapProtoCounts[cls] {
					c.MapProtoCounts[cls] = cnt
				} else if c.MapProtoCounts[cls] == 0 {
					c.MapProtoCounts[cls] = 1
				}
			}
		}
	}
	return nil
}

func (c *V4Core) mergeLoRAIntoBaseLocked(ver *uint64) {
	linMap := c.linearMap()
	for _, base := range CanonicalV4LoRABaseLayers {
		mergeLayer(linMap[base], c.LoRA[base])
		c.LoRA[base].Reset()
	}
	c.loraStep = 0
	c.localSamples = 0
	c.lastSharedStep = 0
	c.lastSharedSamples = 0
	*ver++
}

func (c *V4Core) computeEffectiveDeltaWLocked(d *LoRADelta) (*EffectiveDeltaW, error) {
	if d.SchemaVersion != FeatureSchemaV4 {
		return nil, fmt.Errorf("neural: schema v4 incompatible para ΔW (%d != %d)", d.SchemaVersion, FeatureSchemaV4)
	}
	if d.Rank <= 0 || d.Rank > 64 {
		return nil, fmt.Errorf("neural: rango LoRA v4 inválido (%d)", d.Rank)
	}
	scale := d.Alpha / float32(d.Rank)
	if math.IsNaN(float64(scale)) || math.IsInf(float64(scale), 0) || scale == 0 {
		scale = 1.0
	}
	linMap := c.linearMap()
	outLayers := make(map[string][]float32, len(CanonicalV4LoRABaseLayers))
	var sqSum float64
	for _, name := range CanonicalV4LoRABaseLayers {
		lin := linMap[name]
		aData, okA := d.Layers[name+".A"]
		bData, okB := d.Layers[name+".B"]
		if !okA || !okB {
			return nil, fmt.Errorf("neural: faltan matrices LoRA v4 para capa %q", name)
		}
		inDim, outDim := lin.W.Cols, lin.W.Rows
		if len(aData) != d.Rank*inDim || len(bData) != outDim*d.Rank {
			return nil, fmt.Errorf("neural: dimensiones inválidas en capa v4 %q", name)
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
					return nil, fmt.Errorf("neural: valor no finito en v4 %s.B", name)
				}
				aOff := r * inDim
				for col := 0; col < inDim; col++ {
					av := aData[aOff+col]
					if math.IsNaN(float64(av)) || math.IsInf(float64(av), 0) {
						return nil, fmt.Errorf("neural: valor no finito en v4 %s.A", name)
					}
					dw[wOff+col] += bv * av
				}
			}
		}
		for _, v := range dw {
			sqSum += float64(v) * float64(v)
		}
		outLayers[name] = dw
	}
	return &EffectiveDeltaW{
		SchemaVersion: FeatureSchemaV4,
		BaseVersion:   d.BaseVersion,
		SampleCount:   d.SampleCount,
		L2Norm:        float32(math.Sqrt(sqSum)),
		Layers:        outLayers,
	}, nil
}

func (c *V4Core) mergeEffectiveDeltaWLocked(edw *EffectiveDeltaW, stepScale float32, ver *uint64) error {
	if edw.SchemaVersion != FeatureSchemaV4 {
		return fmt.Errorf("neural: schema ΔW v4 incompatible (%d != %d)", edw.SchemaVersion, FeatureSchemaV4)
	}
	linMap := c.linearMap()
	for _, name := range CanonicalV4LoRABaseLayers {
		lin := linMap[name]
		dw, ok := edw.Layers[name]
		if !ok || len(dw) != len(lin.W.Data) {
			return fmt.Errorf("neural: capa ΔW v4 %q faltante o tamaño inválido", name)
		}
		for _, v := range dw {
			if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
				return fmt.Errorf("neural: valor no finito en ΔW v4 %s", name)
			}
		}
	}
	for _, name := range CanonicalV4LoRABaseLayers {
		lin := linMap[name]
		dw := edw.Layers[name]
		for i := range lin.W.Data {
			lin.W.Data[i] += stepScale * dw[i]
		}
		c.LoRA[name].Reset()
	}
	c.loraStep = 0
	c.localSamples = 0
	c.lastSharedStep = 0
	c.lastSharedSamples = 0
	*ver++
	return nil
}
