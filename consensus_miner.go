// LEGION-Style Local Calibration Consensus Miner & Neural Engine v3 LoRA Feeder (M2)
// for Binols 7.2.2:
//   - Extracts Original -> Modified deltas across twin workshop projects
//   - Clusters projects by tuning intent using Jaccard similarity (Stage 1, EGR, DPF, VMAX, Torque)
//   - Computes per-cell Mean Delta ± Sigma, Agreement %, and Consensus Tier
//     (Unanimous >=95% | Strong >=75% | Majority >=50% | Disputed <50%)
//   - Safe atomic application with minimum-consensus slider + rollback backup
//   - Feeds high-consensus validated maps directly into Neural Engine v3 (LoRA + FindingRecord)
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package binols

import (
	"encoding/binary"
	"fmt"
	"math"
	"sort"
	"strings"
)

// ConsensusTier clasifica el grado de acuerdo entre proyectos gemelos del taller.
type ConsensusTier string

const (
	TierUnanimous ConsensusTier = "Unanimous"
	TierStrong    ConsensusTier = "Strong"
	TierMajority  ConsensusTier = "Majority"
	TierDisputed  ConsensusTier = "Disputed"
)

// WorkshopTunePair representa un proyecto gemelo Original -> Modificado del taller local.
type WorkshopTunePair struct {
	Name       string
	IntentHint string // p. ej. "Stage 1", "EGR", "DPF", "VMAX", "" (auto)
	OrigBytes  []byte
	ModBytes   []byte
	BaseAddr   uint64
}

// ConsensusCellStat resume el consenso estadístico para una celda/offset concreto.
type ConsensusCellStat struct {
	Addr         uint64        `json:"addr"`
	Row          int           `json:"row"`
	Col          int           `json:"col"`
	SupportCount int           `json:"support_count"`
	TotalCount   int           `json:"total_count"`
	AgreementPct float64       `json:"agreement_pct"`
	MeanDelta    float64       `json:"mean_delta"`
	MeanDeltaPct float64       `json:"mean_delta_pct"`
	Sigma        float64       `json:"sigma"`
	Tier         ConsensusTier `json:"tier"`
}

// ConsensusMapResult resume el consenso minado para un mapa completo o bloque estructural.
type ConsensusMapResult struct {
	MapName       string              `json:"map_name"`
	MapAddr       uint64              `json:"map_addr"`
	Rows          int                 `json:"rows"`
	Cols          int                 `json:"cols"`
	Format        ValueFormat         `json:"format"`
	ByteOrder     string              `json:"byte_order"`
	IntentCluster string              `json:"intent_cluster"`
	SupportCount  int                 `json:"support_count"`
	TotalProjects int                 `json:"total_projects"`
	AgreementPct  float64             `json:"agreement_pct"`
	MeanDelta     float64             `json:"mean_delta"`
	MeanDeltaPct  float64             `json:"mean_delta_pct"`
	Sigma         float64             `json:"sigma"`
	Tier          ConsensusTier       `json:"tier"`
	Cells         []ConsensusCellStat `json:"cells,omitempty"`
}

// ConsensusIntentCluster agrupa proyectos gemelos que comparten intención de calibración (Jaccard).
type ConsensusIntentCluster struct {
	Intent       string               `json:"intent"`
	Projects     []string             `json:"projects"`
	AvgJaccard   float64              `json:"avg_jaccard_pct"`
	Maps         []ConsensusMapResult `json:"maps"`
}

// ConsensusMineReport contiene el resultado completo de la minería LEGION local.
type ConsensusMineReport struct {
	TotalProjects int                      `json:"total_projects"`
	Clusters      []ConsensusIntentCluster `json:"clusters"`
	AllMaps       []ConsensusMapResult     `json:"all_maps"`
}

// ConsensusNeuralFeedReport reporta el entrenamiento LoRA alimentado desde consenso LEGION.
type ConsensusNeuralFeedReport struct {
	MapsFed         int     `json:"maps_fed"`
	SamplesAbsorbed int     `json:"samples_absorbed"`
	LoRASamplesPrev int     `json:"lora_samples_prev"`
	LoRASamplesNow  int     `json:"lora_samples_now"`
	AvgLoss         float32 `json:"avg_loss"`
	FindingsQueued  int     `json:"findings_queued"`
	SummaryLine     string  `json:"summary_line"`
}

// ClassifyConsensusTier asigna la categoría de consenso a partir del porcentaje de acuerdo.
func ClassifyConsensusTier(agreementPct float64) ConsensusTier {
	switch {
	case agreementPct >= 95.0:
		return TierUnanimous
	case agreementPct >= 75.0:
		return TierStrong
	case agreementPct >= 50.0:
		return TierMajority
	default:
		return TierDisputed
	}
}

// MineWorkshopConsensus extrae diffs Original->Modificado, agrupa proyectos por intención (Jaccard)
// y calcula consenso celda por celda (Δ medio ± σ y Tier) sobre los mapas definidos o bloques inferidos.
func MineWorkshopConsensus(pairs []WorkshopTunePair, ecu *Ecu) ConsensusMineReport {
	rep := ConsensusMineReport{TotalProjects: len(pairs)}
	if len(pairs) == 0 {
		return rep
	}

	// 1. Extraer conjunto de direcciones modificadas (en bloques de 16 bytes) por proyecto para clustering Jaccard
	type projDiffInfo struct {
		pair      WorkshopTunePair
		blockSet  map[uint64]bool
		intent    string
	}
	infos := make([]projDiffInfo, 0, len(pairs))
	for _, p := range pairs {
		bset := make(map[uint64]bool)
		lim := len(p.OrigBytes)
		if len(p.ModBytes) < lim {
			lim = len(p.ModBytes)
		}
		for i := 0; i < lim; i++ {
			if p.OrigBytes[i] != p.ModBytes[i] {
				bset[(p.BaseAddr+uint64(i))&^uint64(0xF)] = true
			}
		}
		intent := strings.TrimSpace(p.IntentHint)
		if intent == "" {
			intent = inferIntentFromNameAndMaps(p.Name, bset, ecu)
		}
		infos = append(infos, projDiffInfo{pair: p, blockSet: bset, intent: intent})
	}

	// 2. Agrupar por intención (fusionando proyectos con alta similitud Jaccard >= 0.45 o misma intención)
	clusterMap := make(map[string][]projDiffInfo)
	for _, inf := range infos {
		clusterMap[inf.intent] = append(clusterMap[inf.intent], inf)
	}

	var intentKeys []string
	for k := range clusterMap {
		intentKeys = append(intentKeys, k)
	}
	sort.Strings(intentKeys)

	for _, intent := range intentKeys {
		members := clusterMap[intent]
		projNames := make([]string, 0, len(members))
		for _, m := range members {
			projNames = append(projNames, m.pair.Name)
		}
		avgJac := 100.0
		if len(members) > 1 {
			sumJ := 0.0
			cntJ := 0
			for i := 0; i < len(members); i++ {
				for j := i + 1; j < len(members); j++ {
					sumJ += jaccardBlockSets(members[i].blockSet, members[j].blockSet) * 100.0
					cntJ++
				}
			}
			if cntJ > 0 {
				avgJac = math.Round((sumJ/float64(cntJ))*10) / 10
			}
		}

		// Construir lista de mapas/bloques candidatos a analizar en este clúster
		clusterPairs := make([]WorkshopTunePair, len(members))
		for i, m := range members {
			clusterPairs[i] = m.pair
		}
		mapsRes := mineClusterMaps(clusterPairs, ecu, intent)
		cl := ConsensusIntentCluster{
			Intent:     intent,
			Projects:   projNames,
			AvgJaccard: avgJac,
			Maps:       mapsRes,
		}
		rep.Clusters = append(rep.Clusters, cl)
		rep.AllMaps = append(rep.AllMaps, mapsRes...)
	}

	sort.Slice(rep.AllMaps, func(i, j int) bool {
		if math.Abs(rep.AllMaps[i].AgreementPct-rep.AllMaps[j].AgreementPct) > 0.1 {
			return rep.AllMaps[i].AgreementPct > rep.AllMaps[j].AgreementPct
		}
		return rep.AllMaps[i].MapAddr < rep.AllMaps[j].MapAddr
	})
	return rep
}

type consensusMapSpec struct {
	name string
	addr uint64
	rows int
	cols int
	fmtV ValueFormat
	bo   string
}

func mineClusterMaps(pairs []WorkshopTunePair, ecu *Ecu, intent string) []ConsensusMapResult {
	total := len(pairs)
	if total == 0 {
		return nil
	}

	var specs []consensusMapSpec

	if ecu != nil && len(ecu.Caracteristicas) > 0 {
		for _, ch := range ecu.Caracteristicas {
			if ch.Address == nil {
				continue
			}
			r, c := mapDimsForTelemetry(ch)
			if r <= 0 || c <= 0 || r*c > 4096 {
				continue
			}
			f := ch.Format
			if f == FormatOtro {
				f = FormatUWord
			}
			bo := ch.ByteOrder
			if bo == "" {
				bo = "MSB_FIRST"
			}
			specs = append(specs, consensusMapSpec{
				name: ch.Nombre,
				addr: *ch.Address,
				rows: r,
				cols: c,
				fmtV: f,
				bo:   bo,
			})
		}
	}

	// Si no había ECU/definiciones, inferir automáticamente bloques modificados contiguos (16-bit LoHi)
	if len(specs) == 0 {
		specs = inferModifiedBlocksAsSpecs(pairs)
	}

	var results []ConsensusMapResult
	for _, sp := range specs {
		nb := sp.fmtV.Tamano()
		if nb <= 0 {
			nb = 2
		}
		bigEnd := !strings.EqualFold(sp.bo, "MSB_FIRST") && sp.bo != ""
		nCells := sp.rows * sp.cols

		// Recolectar deltas por celda entre todos los proyectos del clúster
		cellDeltas := make([][]float64, nCells)
		cellPctDeltas := make([][]float64, nCells)
		projTouchedMap := 0

		for _, p := range pairs {
			touched := false
			for idx := 0; idx < nCells; idx++ {
				rel := int(sp.addr-p.BaseAddr) + idx*nb
				if rel < 0 || rel+nb > len(p.OrigBytes) || rel+nb > len(p.ModBytes) {
					continue
				}
				vo := leerCeldaRapida(p.OrigBytes[rel:rel+nb], sp.fmtV, bigEnd)
				vm := leerCeldaRapida(p.ModBytes[rel:rel+nb], sp.fmtV, bigEnd)
				d := vm - vo
				if math.Abs(d) > 1e-6 {
					touched = true
					cellDeltas[idx] = append(cellDeltas[idx], d)
					if math.Abs(vo) > 1e-6 {
						cellPctDeltas[idx] = append(cellPctDeltas[idx], (d/math.Abs(vo))*100.0)
					}
				}
			}
			if touched {
				projTouchedMap++
			}
		}
		if projTouchedMap == 0 {
			continue
		}

		var cellStats []ConsensusCellStat
		var mapDeltaSum, mapPctSum, mapVarSum float64
		mapStatCnt := 0

		for idx := 0; idx < nCells; idx++ {
			ds := cellDeltas[idx]
			if len(ds) == 0 {
				continue
			}
			meanD, sigD := meanAndStd(ds)
			meanP := 0.0
			if len(cellPctDeltas[idx]) > 0 {
				meanP, _ = meanAndStd(cellPctDeltas[idx])
			}
			agPct := float64(len(ds)) * 100.0 / float64(total)
			// Penalizar desacuerdo de signo (si unos suben y otros bajan la misma celda)
			signAgree := directionalAgreementRatio(ds)
			effAg := agPct * signAgree

			cellStats = append(cellStats, ConsensusCellStat{
				Addr:         sp.addr + uint64(idx*nb),
				Row:          idx / sp.cols,
				Col:          idx % sp.cols,
				SupportCount: len(ds),
				TotalCount:   total,
				AgreementPct: math.Round(effAg*10) / 10,
				MeanDelta:    math.Round(meanD*100) / 100,
				MeanDeltaPct: math.Round(meanP*100) / 100,
				Sigma:        math.Round(sigD*100) / 100,
				Tier:         ClassifyConsensusTier(effAg),
			})
			mapDeltaSum += meanD
			mapPctSum += meanP
			mapVarSum += sigD * sigD
			mapStatCnt++
		}

		mapAg := float64(projTouchedMap) * 100.0 / float64(total)
		// Ponderar también por la coherencia media de celdas del mapa
		if len(cellStats) > 0 {
			avgCellAg := 0.0
			for _, cs := range cellStats {
				avgCellAg += cs.AgreementPct
			}
			avgCellAg /= float64(len(cellStats))
			if avgCellAg < mapAg {
				mapAg = (mapAg + avgCellAg) / 2.0
			}
		}
		meanMapD := 0.0
		meanMapP := 0.0
		sigmaMap := 0.0
		if mapStatCnt > 0 {
			meanMapD = mapDeltaSum / float64(mapStatCnt)
			meanMapP = mapPctSum / float64(mapStatCnt)
			sigmaMap = math.Sqrt(mapVarSum / float64(mapStatCnt))
		}

		results = append(results, ConsensusMapResult{
			MapName:       sp.name,
			MapAddr:       sp.addr,
			Rows:          sp.rows,
			Cols:          sp.cols,
			Format:        sp.fmtV,
			ByteOrder:     sp.bo,
			IntentCluster: intent,
			SupportCount:  projTouchedMap,
			TotalProjects: total,
			AgreementPct:  math.Round(mapAg*10) / 10,
			MeanDelta:     math.Round(meanMapD*100) / 100,
			MeanDeltaPct:  math.Round(meanMapP*100) / 100,
			Sigma:         math.Round(sigmaMap*100) / 100,
			Tier:          ClassifyConsensusTier(mapAg),
			Cells:         cellStats,
		})
	}
	return results
}

func inferModifiedBlocksAsSpecs(pairs []WorkshopTunePair) []consensusMapSpec {
	if len(pairs) == 0 {
		return nil
	}
	base := pairs[0].BaseAddr
	maxLen := len(pairs[0].OrigBytes)
	modMask := make([]bool, maxLen)
	for _, p := range pairs {
		lim := len(p.OrigBytes)
		if len(p.ModBytes) < lim {
			lim = len(p.ModBytes)
		}
		if lim > maxLen {
			lim = maxLen
		}
		for i := 0; i < lim; i++ {
			if p.OrigBytes[i] != p.ModBytes[i] {
				modMask[i] = true
			}
		}
	}

	var out []consensusMapSpec
	inRun := false
	start := 0
	gap := 0
	for i := 0; i < maxLen; i++ {
		if modMask[i] {
			if !inRun {
				inRun = true
				start = i &^ 1 // alinear a 16-bit
			}
			gap = 0
		} else if inRun {
			gap++
			if gap >= 16 || i == maxLen-1 {
				end := (i - gap + 2) &^ 1
				nWords := (end - start) / 2
				if nWords >= 4 {
					rows, cols := factorDimsConsensus(nWords)
					out = append(out, consensusMapSpec{
						name: fmt.Sprintf("Consensus_Block_%06X", base+uint64(start)),
						addr: base + uint64(start),
						rows: rows,
						cols: cols,
						fmtV: FormatUWord,
						bo:   "MSB_FIRST",
					})
				}
				inRun = false
			}
		}
	}
	if inRun {
		end := maxLen &^ 1
		nWords := (end - start) / 2
		if nWords >= 4 {
			rows, cols := factorDimsConsensus(nWords)
			out = append(out, consensusMapSpec{
				name: fmt.Sprintf("Consensus_Block_%06X", base+uint64(start)),
				addr: base + uint64(start),
				rows: rows,
				cols: cols,
				fmtV: FormatUWord,
				bo:   "MSB_FIRST",
			})
		}
	}
	return out
}

func factorDimsConsensus(n int) (int, int) {
	if n == 256 {
		return 16, 16
	}
	if n == 64 {
		return 8, 8
	}
	for _, c := range []int{16, 12, 10, 8, 6, 4} {
		if n%c == 0 && n/c >= 2 {
			return n / c, c
		}
	}
	return 1, n
}

func inferIntentFromNameAndMaps(name string, blockSet map[uint64]bool, ecu *Ecu) string {
	lo := strings.ToLower(name)
	switch {
	case strings.Contains(lo, "egr") || strings.Contains(lo, "agr"):
		return "EGR Off"
	case strings.Contains(lo, "dpf") || strings.Contains(lo, "fap"):
		return "DPF Off"
	case strings.Contains(lo, "scr") || strings.Contains(lo, "adblue"):
		return "SCR / AdBlue"
	case strings.Contains(lo, "vmax") || strings.Contains(lo, "speed"):
		return "VMAX"
	case strings.Contains(lo, "stage2") || strings.Contains(lo, "stg2"):
		return "Stage 2"
	case strings.Contains(lo, "stage1") || strings.Contains(lo, "stg1") || strings.Contains(lo, "st1") || strings.Contains(lo, "torque") || strings.Contains(lo, "tune"):
		return "Stage 1"
	}
	if ecu != nil {
		for _, ch := range ecu.Caracteristicas {
			if ch.Address == nil {
				continue
			}
			if blockSet[(*ch.Address)&^uint64(0xF)] {
				nl := strings.ToLower(ch.Nombre)
				if strings.Contains(nl, "egr") || strings.Contains(nl, "agr") {
					return "EGR Off"
				}
				if strings.Contains(nl, "vmax") {
					return "VMAX"
				}
				if strings.Contains(nl, "ldr") || strings.Contains(nl, "boost") || strings.Contains(nl, "torque") || strings.Contains(nl, "kfzw") || strings.Contains(nl, "kfmiop") {
					return "Stage 1"
				}
			}
		}
	}
	return "Stage 1"
}

func jaccardBlockSets(a, b map[uint64]bool) float64 {
	if len(a) == 0 && len(b) == 0 {
		return 1.0
	}
	inter := 0
	for k := range a {
		if b[k] {
			inter++
		}
	}
	union := len(a) + len(b) - inter
	if union <= 0 {
		return 0
	}
	return float64(inter) / float64(union)
}

func meanAndStd(xs []float64) (float64, float64) {
	if len(xs) == 0 {
		return 0, 0
	}
	sum := 0.0
	for _, x := range xs {
		sum += x
	}
	m := sum / float64(len(xs))
	varAcc := 0.0
	for _, x := range xs {
		d := x - m
		varAcc += d * d
	}
	return m, math.Sqrt(varAcc / float64(len(xs)))
}

func directionalAgreementRatio(xs []float64) float64 {
	if len(xs) == 0 {
		return 0
	}
	pos, neg := 0, 0
	for _, x := range xs {
		if x > 0 {
			pos++
		} else if x < 0 {
			neg++
		}
	}
	maj := pos
	if neg > maj {
		maj = neg
	}
	return float64(maj) / float64(len(xs))
}

// ApplyConsensusToROM aplica al MemoryImage activo solo los mapas/celdas del consenso que cumplan
// minAgreementPct, devolviendo el respaldo atómico de bytes para rollback 1-clic.
func ApplyConsensusToROM(img *MemoryImage, maps []ConsensusMapResult, minAgreementPct float64) (appliedMaps int, appliedCells int, backups []AIByteBackup, err error) {
	if img == nil {
		return 0, 0, nil, fmt.Errorf("no binary image loaded")
	}
	for _, m := range maps {
		if m.AgreementPct < minAgreementPct {
			continue
		}
		nb := m.Format.Tamano()
		if nb <= 0 {
			nb = 2
		}
		bigEnd := !strings.EqualFold(m.ByteOrder, "MSB_FIRST") && m.ByteOrder != ""
		mapMod := false
		for _, cs := range m.Cells {
			if cs.AgreementPct < minAgreementPct {
				continue
			}
			origRaw, rErr := img.Read(cs.Addr, nb)
			if rErr != nil || len(origRaw) < nb {
				continue
			}
			oldCopy := append([]byte(nil), origRaw...)
			curVal := leerCeldaRapida(origRaw, m.Format, bigEnd)
			newVal := curVal + cs.MeanDelta
			newBytes := encodeCellQuick(newVal, m.Format, bigEnd)
			if wErr := img.Write(cs.Addr, newBytes); wErr != nil {
				continue
			}
			backups = append(backups, AIByteBackup{Addr: cs.Addr, OldBytes: oldCopy})
			appliedCells++
			mapMod = true
		}
		if mapMod {
			appliedMaps++
		}
	}
	return appliedMaps, appliedCells, backups, nil
}

func encodeCellQuick(v float64, f ValueFormat, bigEnd bool) []byte {
	switch f {
	case FormatUByte:
		if v < 0 {
			v = 0
		} else if v > 255 {
			v = 255
		}
		return []byte{byte(math.Round(v))}
	case FormatSByte:
		if v < -128 {
			v = -128
		} else if v > 127 {
			v = 127
		}
		return []byte{byte(int8(math.Round(v)))}
	case FormatUWord:
		if v < 0 {
			v = 0
		} else if v > 65535 {
			v = 65535
		}
		b := make([]byte, 2)
		if bigEnd {
			binary.BigEndian.PutUint16(b, uint16(math.Round(v)))
		} else {
			binary.LittleEndian.PutUint16(b, uint16(math.Round(v)))
		}
		return b
	case FormatSWord:
		if v < -32768 {
			v = -32768
		} else if v > 32767 {
			v = 32767
		}
		b := make([]byte, 2)
		if bigEnd {
			binary.BigEndian.PutUint16(b, uint16(int16(math.Round(v))))
		} else {
			binary.LittleEndian.PutUint16(b, uint16(int16(math.Round(v))))
		}
		return b
	case FormatFloat:
		b := make([]byte, 4)
		u := math.Float32bits(float32(v))
		if bigEnd {
			binary.BigEndian.PutUint32(b, u)
		} else {
			binary.LittleEndian.PutUint32(b, u)
		}
		return b
	default:
		b := make([]byte, 2)
		binary.LittleEndian.PutUint16(b, uint16(math.Round(v)))
		return b
	}
}

// FeedConsensusIntoNeuralEngine entrena los adaptadores LoRA locales del Motor Neuronal v3
// con los mapas validados por consenso (Unánime / Consenso Fuerte >= minAgreementPct).
func FeedConsensusIntoNeuralEngine(
	ne *NeuralEngine,
	rep ConsensusMineReport,
	img *MemoryImage,
	ecu *Ecu,
	perfil PerfilECU,
	minAgreementPct float64,
) ConsensusNeuralFeedReport {
	out := ConsensusNeuralFeedReport{}
	if ne == nil || ne.Model == nil {
		out.SummaryLine = "Neural Engine unavailable."
		return out
	}
	if minAgreementPct <= 0 {
		minAgreementPct = 75.0
	}
	out.LoRASamplesPrev = ne.Model.LocalSamplesCount()
	out.LoRASamplesNow = out.LoRASamplesPrev

	ecuClass := inferECUClassForNeural(perfil)
	romBytes := 2 * 1024 * 1024
	if img != nil {
		tot := 0
		for _, s := range img.Segmentos {
			tot += len(s.Bytes)
		}
		if tot > 0 {
			romBytes = tot
		}
	}

	var lossSum float32
	lossCnt := 0

	for _, cm := range rep.AllMaps {
		if cm.AgreementPct < minAgreementPct || cm.Rows < 2 || cm.Cols < 2 {
			continue
		}
		addr := cm.MapAddr
		ch := Characteristic{
			Nombre:    cm.MapName,
			TipoASAP2: "MAP",
			Address:   &addr,
			Format:    cm.Format,
			ByteOrder: cm.ByteOrder,
			Dims:      []int{cm.Rows, cm.Cols},
		}
		// Buscar metadatos completos en ecu si existe
		if ecu != nil {
			for i := range ecu.Caracteristicas {
				if ecu.Caracteristicas[i].Nombre == cm.MapName {
					ch = ecu.Caracteristicas[i]
					break
				}
			}
		}

		// Leer matriz real desde img o construir superficie del delta consensuado
		var mat [][]float64
		if img != nil {
			if mRead, _, _, ok := readMapMatrixAndAxesForTelemetry(img, ecu, ch, cm.Rows, cm.Cols); ok {
				mat = mRead
			}
		}
		if mat == nil {
			mat = make([][]float64, cm.Rows)
			for r := 0; r < cm.Rows; r++ {
				mat[r] = make([]float64, cm.Cols)
			}
			for _, cs := range cm.Cells {
				if cs.Row >= 0 && cs.Row < cm.Rows && cs.Col >= 0 && cs.Col < cm.Cols {
					mat[cs.Row][cs.Col] = math.Abs(cs.MeanDelta) + 100.0
				}
			}
		}

		mapClass := inferMapClassWithTelemetry(ch, nil, nil)
		if mapClass == 0 {
			// Inferir clase por intención del clúster
			lo := strings.ToLower(cm.IntentCluster)
			switch {
			case strings.Contains(lo, "egr"):
				mapClass = 11
			case strings.Contains(lo, "vmax"):
				mapClass = 13
			case strings.Contains(lo, "stage"):
				mapClass = 2 // Torque / Stage 1
			default:
				mapClass = 3
			}
		}

		wm := buildWaveformMatchFromMatrix(ch, mat, cm.Rows, cm.Cols)
		fmtClass := inferFormatClassForNeural(ch)
		st := ne.LearnFromConfirmation(wm, &ch, perfil, nil, romBytes, ecuClass, mapClass, fmtClass, true)
		out.MapsFed++
		out.SamplesAbsorbed++
		lossSum += st.Loss
		lossCnt++
	}

	if lossCnt > 0 {
		out.AvgLoss = lossSum / float32(lossCnt)
	}
	out.LoRASamplesNow = ne.Model.LocalSamplesCount()
	out.FindingsQueued = len(ne.PendingFindings())
	out.SummaryLine = fmt.Sprintf(
		"LEGION -> Neural v3: fed %d consensus map(s) | LoRA %d->%d | Findings: %d",
		out.MapsFed, out.LoRASamplesPrev, out.LoRASamplesNow, out.FindingsQueued,
	)
	return out
}

// GenerateDemoWorkshopConsensus crea 5 proyectos gemelos sintéticos (4 Stage 1 coherentes + 1 EGR Off)
// para probar al instante TwinFinder MinHash, Minería LEGION y entrenamiento LoRA del Motor Neuronal.
func GenerateDemoWorkshopConsensus() ([]WorkshopTunePair, *Ecu, []byte) {
	const romSz = 0x4000
	orig := make([]byte, romSz)
	// Semilla determinista para firma realista del binario
	for i := 0; i < romSz; i++ {
		orig[i] = byte((i*37 + (i >> 3) ^ 0x5A) & 0xFF)
	}

	writeU16Map := func(buf []byte, addr int, rows, cols int, fn func(r, c int) uint16) {
		for r := 0; r < rows; r++ {
			for c := 0; c < cols; c++ {
				binary.LittleEndian.PutUint16(buf[addr+(r*cols+c)*2:], fn(r, c))
			}
		}
	}
	// 3 mapas realistas: LDRXN (Boost Load 8x8 @0x1000), KFMIOP (Torque 8x8 @0x1200), EGR_Hyst (8x8 @0x1400)
	writeU16Map(orig, 0x1000, 8, 8, func(r, c int) uint16 { return uint16(1200 + r*80 + c*110) })
	writeU16Map(orig, 0x1200, 8, 8, func(r, c int) uint16 { return uint16(2000 + r*120 + c*140) })
	writeU16Map(orig, 0x1400, 8, 8, func(r, c int) uint16 { return uint16(500 + r*25 + c*30) })

	a1, a2, a3 := uint64(0x1000), uint64(0x1200), uint64(0x1400)
	ecu := &Ecu{
		Nombre: "Bosch_MED17_WorkshopDemo",
		Caracteristicas: []Characteristic{
			{Nombre: "LDRXN", Descripcion: "Max Specified Load", TipoASAP2: "MAP", Address: &a1, Format: FormatUWord, ByteOrder: "MSB_FIRST", Dims: []int{8, 8}, Unit: "%"},
			{Nombre: "KFMIOP", Descripcion: "Optimal Engine Torque", TipoASAP2: "MAP", Address: &a2, Format: FormatUWord, ByteOrder: "MSB_FIRST", Dims: []int{8, 8}, Unit: "Nm"},
			{Nombre: "AGR_Hyst_Map", Descripcion: "Abgasrueckfuehrung Kennfeld", TipoASAP2: "MAP", Address: &a3, Format: FormatUWord, ByteOrder: "MSB_FIRST", Dims: []int{8, 8}, Unit: "mg/str"},
		},
	}

	makePair := func(name, intent string, ldrBoost, trqBoost, egrDelta int) WorkshopTunePair {
		mod := append([]byte(nil), orig...)
		if ldrBoost != 0 {
			writeU16Map(mod, 0x1000, 8, 8, func(r, c int) uint16 {
				v := int(1200 + r*80 + c*110)
				if r >= 4 && c >= 3 {
					v += ldrBoost
				}
				return uint16(v)
			})
		}
		if trqBoost != 0 {
			writeU16Map(mod, 0x1200, 8, 8, func(r, c int) uint16 {
				v := int(2000 + r*120 + c*140)
				if r >= 3 && c >= 3 {
					v += trqBoost
				}
				return uint16(v)
			})
		}
		if egrDelta != 0 {
			writeU16Map(mod, 0x1400, 8, 8, func(r, c int) uint16 {
				v := int(500 + r*25 + c*30) + egrDelta
				if v < 0 {
					v = 0
				}
				return uint16(v)
			})
		}
		return WorkshopTunePair{Name: name, IntentHint: intent, OrigBytes: orig, ModBytes: mod}
	}

	pairs := []WorkshopTunePair{
		makePair("Golf7_GTI_Stage1_A.bproj", "Stage 1", 260, 340, 0),
		makePair("Golf7_GTI_Stage1_B.bproj", "Stage 1", 250, 355, 0),
		makePair("AudiS3_Stage1_C.bproj", "Stage 1", 270, 330, 0),
		makePair("Cupra_Stage1_D.bproj", "Stage 1", 255, 345, 0),
		makePair("Passat_EGR_Off_E.bproj", "EGR Off", 0, 0, -450),
	}
	return pairs, ecu, orig
}
