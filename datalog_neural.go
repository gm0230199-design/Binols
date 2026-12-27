// Neural Telemetry Absorption Bridge for Binols 7.2.2:
// Connects real-world Datalogs, PullDetector metrics, and Live Cell Tracing overlays
// directly into the pure-Go Neural Engine v3 (LoRA incremental adaptation + anonymous
// FindingRecord queue + calibration risk cell localization).
//
// Zero privacy leakage: only anonymous 96-float structural/spatial features and
// canonical class labels are ever sent to LoRA / FindingRecord.
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package binols

import (
	"fmt"
	"math"
	"strings"

	"binols/neural"
)

// TelemetryRiskCell identifica una celda exacta de un mapa ECU donde la telemetría
// real detectó picado (knock) o condición crítica durante una lanzada WOT.
type TelemetryRiskCell struct {
	MapName  string  `json:"map_name"`
	MapAddr  uint64  `json:"map_addr"`
	Row      int     `json:"row"`
	Col      int     `json:"col"`
	RPM      float64 `json:"rpm"`
	BoostBar float64 `json:"boost_bar"`
	KnockDeg float64 `json:"knock_deg"`
	AFR      float64 `json:"afr"`
	Severity string  `json:"severity"` // "CRITICAL" | "WARNING"
	Reason   string  `json:"reason"`
}

// NeuralTelemetryReport resume cuánto absorbió el Motor Neuronal v3 de un datalog y sus lanzadas.
type NeuralTelemetryReport struct {
	LogName         string              `json:"log_name"`
	PullsAnalyzed   int                 `json:"pulls_analyzed"`
	MapsEvaluated   int                 `json:"maps_evaluated"`
	MapsCorrelated  int                 `json:"maps_correlated"`
	SamplesAbsorbed int                 `json:"samples_absorbed"`
	LoRASamplesPrev int                 `json:"lora_samples_prev"`
	LoRASamplesNow  int                 `json:"lora_samples_now"`
	LastLoRAStep    int                 `json:"last_lora_step"`
	AvgLoss         float32             `json:"avg_loss"`
	FindingsQueued  int                 `json:"findings_queued"`
	RiskCells       []TelemetryRiskCell `json:"risk_cells,omitempty"`
	SummaryLine     string              `json:"summary_line"`
}

// IngestDatalogIntoNeuralEngine absorbe la evidencia de un datalog y sus lanzadas WOT en el Motor Neuronal v3:
//  1. Proyecta el datalog (Live Cell Tracing) sobre los mapas 2D del proyecto ECU.
//  2. Para cada mapa activamente recorrido en WOT, correlaciona la telemetría con su clase semántica real
//     (Boost, Ignition, Lambda/AFR, Torque, Load/IQ, Rail, etc.) y extrae sus 96 features anónimos.
//  3. Entrena incrementalmente el adaptador LoRA del Motor Neuronal (vista rica + vista ciega .bin)
//     y encola FindingRecord anónimos válidos (SchemaVersion=2) listos para persistencia / Binols Neural Mesh.
//  4. Localiza celdas exactas con picado (Knock) o mezcla pobre (LEAN_WOT) como mapa de riesgo para el calibrador.
func IngestDatalogIntoNeuralEngine(
	ne *NeuralEngine,
	dl *Datalog,
	img *MemoryImage,
	ecu *Ecu,
	perfil PerfilECU,
	maxMaps int,
) NeuralTelemetryReport {
	rep := NeuralTelemetryReport{}
	if dl == nil || dl.SampleCount == 0 {
		rep.SummaryLine = "No datalog loaded."
		return rep
	}
	rep.LogName = dl.Name
	rep.PullsAnalyzed = len(dl.Pulls)

	if maxMaps <= 0 {
		maxMaps = 24
	}

	if ne != nil && ne.Model != nil {
		rep.LoRASamplesPrev = ne.Model.LocalSamplesCount()
		rep.LoRASamplesNow = rep.LoRASamplesPrev
	}

	winStart, winEnd := 0, dl.SampleCount-1
	hasKnockPull := false
	hasLeanPull := false
	for _, p := range dl.Pulls {
		if p.KnockEvents > 0 || p.MaxSingleCylKnock >= 1.5 {
			hasKnockPull = true
		}
		for _, fl := range p.Flags {
			if fl == "LEAN_WOT" {
				hasLeanPull = true
			}
		}
	}

	ecuClass := inferECUClassForNeural(perfil)
	romBytes := 0
	if img != nil {
		for _, s := range img.Segmentos {
			romBytes += len(s.Bytes)
		}
	}

	var lossSum float32
	lossCnt := 0

	if img != nil && ecu != nil && len(ecu.Caracteristicas) > 0 {
		for i := range ecu.Caracteristicas {
			if rep.MapsCorrelated >= maxMaps {
				break
			}
			ch := ecu.Caracteristicas[i]
			if ch.Address == nil {
				continue
			}
			rows, cols := mapDimsForTelemetry(ch)
			if rows < 2 || cols < 2 || rows*cols > 4096 {
				continue
			}
			rep.MapsEvaluated++

			mat, axX, axY, ok := readMapMatrixAndAxesForTelemetry(img, ecu, ch, rows, cols)
			if !ok {
				continue
			}

			axXLabel := strings.TrimSpace(ch.AxisXName + " " + ch.AxisXUnit)
			axYLabel := strings.TrimSpace(ch.AxisYName + " " + ch.AxisYUnit)
			ov := BuildMapTraceOverlay(dl, rows, cols, axX, axY, axXLabel, axYLabel, winStart, winEnd, winEnd)
			if ov == nil || ov.VisitedCells == 0 {
				continue
			}
			rep.MapsCorrelated++

			mapClass := inferMapClassWithTelemetry(ch, ov, dl)
			if ov.KnockCells > 0 && isSafetyCriticalMapClass(mapClass) {
				for r := 0; r < rows; r++ {
					for c := 0; c < cols; c++ {
						kd := ov.MaxKnock[r][c]
						if kd < 1.5 {
							continue
						}
						sev := "WARNING"
						if kd >= 3.0 {
							sev = "CRITICAL"
						}
						rpmVal := 0.0
						if c < len(axX) && ov.XChannel == ChanRPM {
							rpmVal = axX[c]
						} else if r < len(axY) && ov.YChannel == ChanRPM {
							rpmVal = axY[r]
						}
						rep.RiskCells = append(rep.RiskCells, TelemetryRiskCell{
							MapName:  ch.Nombre,
							MapAddr:  *ch.Address,
							Row:      r,
							Col:      c,
							RPM:      rpmVal,
							KnockDeg: math.Round(kd*100) / 100,
							Severity: sev,
							Reason:   fmt.Sprintf("Knock -%.1f°KW @ cell [%d,%d]", kd, r, c),
						})
						if len(rep.RiskCells) >= 32 {
							break
						}
					}
					if len(rep.RiskCells) >= 32 {
						break
					}
				}
			}

			if ne != nil && ne.Model != nil && mapClass > 0 {
				wm := buildWaveformMatchFromMatrix(ch, mat, rows, cols)
				fmtClass := inferFormatClassForNeural(ch)
				stats := ne.LearnFromConfirmation(wm, &ch, perfil, nil, romBytes, ecuClass, mapClass, fmtClass, true)
				rep.SamplesAbsorbed++
				rep.LastLoRAStep = stats.LoRAStep
				lossSum += stats.Loss
				lossCnt++
			}
		}
	}

	// Si no había proyecto abierto (o mapas compatibles), absorber superficies físicas
	// reales reconstruidas directamente desde las canales del datalog (Boost, Torque, Ign, Lambda)
	if rep.SamplesAbsorbed == 0 && ne != nil && ne.Model != nil {
		absorbed, lastStep, lSum, lCnt := absorbStandaloneTelemetrySurfaces(ne, dl, perfil, ecuClass, hasKnockPull, hasLeanPull)
		rep.SamplesAbsorbed += absorbed
		if lastStep > rep.LastLoRAStep {
			rep.LastLoRAStep = lastStep
		}
		lossSum += lSum
		lossCnt += lCnt
	}

	if lossCnt > 0 {
		rep.AvgLoss = lossSum / float32(lossCnt)
	}
	if ne != nil && ne.Model != nil {
		rep.LoRASamplesNow = ne.Model.LocalSamplesCount()
		rep.FindingsQueued = len(ne.PendingFindings())
	}

	rep.SummaryLine = fmt.Sprintf(
		"Neural v3 absorbed %d sample(s) from %d pull(s) | Maps: %d | LoRA %d->%d | Risk cells: %d",
		rep.SamplesAbsorbed, rep.PullsAnalyzed, rep.MapsCorrelated,
		rep.LoRASamplesPrev, rep.LoRASamplesNow, len(rep.RiskCells),
	)
	return rep
}

// absorbStandaloneTelemetrySurfaces construye superficies 8x8 observadas desde los canales reales
// del datalog (Boost(RPM,Load), Torque(RPM,Pedal), Ign(RPM,Load), Lambda(RPM,Load)) y las absorbe en LoRA.
func absorbStandaloneTelemetrySurfaces(ne *NeuralEngine, dl *Datalog, perfil PerfilECU, ecuClass int, hasKnock, hasLean bool) (int, int, float32, int) {
	rpmCh := dl.ChannelByCanonical(ChanRPM)
	if rpmCh == nil || dl.SampleCount < 10 {
		return 0, 0, 0, 0
	}
	yCh := dl.ChannelByCanonical(ChanLoad)
	if yCh == nil {
		yCh = dl.ChannelByCanonical(ChanPedal)
	}
	if yCh == nil {
		yCh = dl.ChannelByCanonical(ChanBoost)
	}
	if yCh == nil {
		return 0, 0, 0, 0
	}

	type targetSpec struct {
		ch       CanonicalChannel
		mapClass int
		unit     string
		name     string
	}
	targets := []targetSpec{
		{ChanBoost, 3, "bar", "Telemetry_Boost_Surface"},
		{ChanTorque, 2, "Nm", "Telemetry_Torque_Surface"},
		{ChanIgnAngle, 9, "°KW", "Telemetry_Ignition_Surface"},
		{ChanLambda, 8, "λ", "Telemetry_Lambda_Surface"},
	}

	absorbed := 0
	lastStep := 0
	var lossSum float32
	lossCnt := 0
	const gSize = 8

	for _, tg := range targets {
		zCh := dl.ChannelByCanonical(tg.ch)
		if zCh == nil || zCh.Max <= zCh.Min {
			continue
		}
		mat := make([][]float64, gSize)
		cnt := make([][]int, gSize)
		for r := 0; r < gSize; r++ {
			mat[r] = make([]float64, gSize)
			cnt[r] = make([]int, gSize)
		}
		spanX := rpmCh.Max - rpmCh.Min
		spanY := yCh.Max - yCh.Min
		if spanX < 1e-6 || spanY < 1e-6 {
			continue
		}
		for s := 0; s < dl.SampleCount; s++ {
			c := clampIntDL(int(((rpmCh.Values[s]-rpmCh.Min)/spanX)*float64(gSize-1)), 0, gSize-1)
			r := clampIntDL(int(((yCh.Values[s]-yCh.Min)/spanY)*float64(gSize-1)), 0, gSize-1)
			mat[r][c] += zCh.Values[s]
			cnt[r][c]++
		}
		for r := 0; r < gSize; r++ {
			for c := 0; c < gSize; c++ {
				if cnt[r][c] > 0 {
					mat[r][c] /= float64(cnt[r][c])
				} else {
					mat[r][c] = zCh.Mean
				}
			}
		}

		synAddr := uint64(0x10000)
		chSyn := Characteristic{
			Nombre:    tg.name,
			TipoASAP2: "MAP",
			Address:   &synAddr,
			Format:    FormatUWord,
			ByteOrder: "MSB_FIRST",
			Dims:      []int{gSize, gSize},
			Unit:      tg.unit,
			AxisXName: "RPM",
			AxisYName: yCh.DisplayName,
		}
		wm := buildWaveformMatchFromMatrix(chSyn, mat, gSize, gSize)
		if (tg.ch == ChanIgnAngle && hasKnock) || (tg.ch == ChanLambda && hasLean) {
			wm.Confianza = 70
		}
		st := ne.LearnFromConfirmation(wm, &chSyn, perfil, nil, 2*1024*1024, ecuClass, tg.mapClass, 1, true)
		absorbed++
		if st.LoRAStep > lastStep {
			lastStep = st.LoRAStep
		}
		lossSum += st.Loss
		lossCnt++
	}
	return absorbed, lastStep, lossSum, lossCnt
}

func mapDimsForTelemetry(ch Characteristic) (int, int) {
	if len(ch.Dims) >= 2 {
		return ch.Dims[0], ch.Dims[1]
	}
	if len(ch.Dims) == 1 {
		return 1, ch.Dims[0]
	}
	return 0, 0
}

func readMapMatrixAndAxesForTelemetry(img *MemoryImage, ecu *Ecu, ch Characteristic, rows, cols int) ([][]float64, []float64, []float64, bool) {
	if ch.Address == nil {
		return nil, nil, nil, false
	}
	baseAddr := *ch.Address
	nbytes := ch.Format.Tamano()
	if nbytes <= 0 {
		nbytes = 2
	}
	bigEnd := !strings.EqualFold(ch.ByteOrder, "MSB_FIRST") && ch.ByteOrder != ""
	mat := make([][]float64, rows)
	validCount := 0
	for r := 0; r < rows; r++ {
		mat[r] = make([]float64, cols)
		for c := 0; c < cols; c++ {
			addr := baseAddr + uint64((r*cols+c)*nbytes)
			raw, err := img.Read(addr, nbytes)
			if err != nil || len(raw) < nbytes {
				return nil, nil, nil, false
			}
			v := leerCeldaRapida(raw, ch.Format, bigEnd)
			if ecu != nil && ch.Conversion != "" {
				if cm, ok := ecu.CompuMethods[ch.Conversion]; ok && cm.TieneLinear {
					v = v*cm.CoeffsLinear[0] + cm.CoeffsLinear[1]
				}
			}
			mat[r][c] = v
			validCount++
		}
	}
	if validCount == 0 {
		return nil, nil, nil, false
	}

	axX := ch.AxisX
	if len(axX) != cols && ch.AxisXAddr != nil {
		axX = readAxisTelemetry(img, ecu, *ch.AxisXAddr, cols, ch.AxisXFormat, ch.AxisXByteOrder, ch.AxisXConv)
	}
	axY := ch.AxisY
	if len(axY) != rows && ch.AxisYAddr != nil {
		axY = readAxisTelemetry(img, ecu, *ch.AxisYAddr, rows, ch.AxisYFormat, ch.AxisYByteOrder, ch.AxisYConv)
	}
	return mat, axX, axY, true
}

func readAxisTelemetry(img *MemoryImage, ecu *Ecu, addr uint64, count int, fmtVal ValueFormat, bo, conv string) []float64 {
	if count <= 0 || addr == 0 {
		return nil
	}
	if fmtVal == FormatOtro {
		fmtVal = FormatUWord
	}
	nb := fmtVal.Tamano()
	if nb <= 0 {
		nb = 2
	}
	bigEnd := !strings.EqualFold(bo, "MSB_FIRST") && bo != ""
	out := make([]float64, count)
	for i := 0; i < count; i++ {
		raw, err := img.Read(addr+uint64(i*nb), nb)
		if err != nil || len(raw) < nb {
			return nil
		}
		v := leerCeldaRapida(raw, fmtVal, bigEnd)
		if ecu != nil && conv != "" {
			if cm, ok := ecu.CompuMethods[conv]; ok && cm.TieneLinear {
				v = v*cm.CoeffsLinear[0] + cm.CoeffsLinear[1]
			}
		}
		out[i] = v
	}
	return out
}

func buildWaveformMatchFromMatrix(ch Characteristic, mat [][]float64, rows, cols int) WaveformMapMatch {
	hasAxes := ch.AxisXAddr != nil || ch.AxisYAddr != nil || len(ch.AxisX) > 0 || len(ch.AxisY) > 0
	surf := ComputeMapSurfaceStats(mat, ch.Format, hasAxes)
	bigEnd := !strings.EqualFold(ch.ByteOrder, "MSB_FIRST") && ch.ByteOrder != ""
	return WaveformMapMatch{
		Valido:          true,
		Filas:           rows,
		Cols:            cols,
		Confianza:       75,
		Unidad:          ch.Unit,
		Formato:         ch.Format,
		BigEndian:       bigEnd,
		FormatoSugerido: ch.Format.Nombre(),
		EjeXNombre:      ch.AxisXName,
		EjeYNombre:      ch.AxisYName,
		HasSurface:      true,
		Surface:         surf,
	}
}

func inferMapClassWithTelemetry(ch Characteristic, ov *MapTraceOverlay, dl *Datalog) int {
	all := strings.ToLower(ch.Nombre + " " + ch.Descripcion + " " + ch.Unit + " " + ch.AxisXName + " " + ch.AxisYName)
	switch {
	case strings.Contains(all, "pedal") || strings.Contains(all, "wish") || strings.Contains(all, "wped") || strings.Contains(all, "kfped"):
		return 1 // Driver Wish / Pedal
	case strings.Contains(all, "torque") || strings.Contains(all, "nm") || strings.Contains(all, "mifa") || strings.Contains(all, "kfmiop") || strings.Contains(all, "kfmirl") || strings.Contains(all, "ldrxn"):
		return 2 // Torque Limiter
	case strings.Contains(all, "boost") || strings.Contains(all, "ladedruck") || strings.Contains(all, "plsol") || strings.Contains(all, "kflpd"):
		if strings.Contains(all, "n75") || strings.Contains(all, "vgt") || strings.Contains(all, "duty") || strings.Contains(all, "wgdc") || strings.Contains(all, "kfldimx") {
			return 4 // Boost N75 / VGT
		}
		return 3 // Boost Target
	case strings.Contains(all, "n75") || strings.Contains(all, "vgt") || strings.Contains(all, "wgdc"):
		return 4
	case strings.Contains(all, "duration") || strings.Contains(all, "iq") || strings.Contains(all, "mg/str") || strings.Contains(all, "mm3"):
		return 5 // Injection IQ / Duration
	case strings.Contains(all, "soi") || strings.Contains(all, "eoi"):
		return 6 // Injection SOI / Timing
	case strings.Contains(all, "rail") || strings.Contains(all, "frp"):
		return 7 // Rail Pressure
	case strings.Contains(all, "lambda") || strings.Contains(all, "afr") || strings.Contains(all, "lamfa") || strings.Contains(all, "kflbts"):
		return 8 // Lambda / AFR
	case strings.Contains(all, "ign") || strings.Contains(all, "kfzw") || strings.Contains(all, "spark") || strings.Contains(all, "zwgru") || strings.Contains(all, "advance") || strings.Contains(all, "°kw"):
		return 9 // Ignition Advance
	case strings.Contains(all, "smoke") || strings.Contains(all, "maf"):
		return 10 // Smoke / MAF-MAP Limiter
	case strings.Contains(all, "egr") || strings.Contains(all, "agr"):
		return 11 // EGR / Air Mass
	case strings.Contains(all, "temp") || strings.Contains(all, "egt") || strings.Contains(all, "iat"):
		return 12 // Temperature Protection
	case strings.Contains(all, "vmax") || strings.Contains(all, "nmax") || strings.Contains(all, "rev"):
		return 13 // RPM / Speed Limiter
	case strings.Contains(all, "dtc") || strings.Contains(all, "dfes"):
		return 14 // DTC / Switch Table
	}
	if ov != nil && dl != nil {
		if ov.KnockCells > 0 {
			return 9 // Ignition Advance
		}
		if ov.YChannel == ChanBoost || ov.XChannel == ChanBoost {
			return 3 // Boost Target
		}
		if ov.YChannel == ChanPedal {
			return 1 // Driver Wish
		}
		if ov.YChannel == ChanLoad && ov.XChannel == ChanRPM {
			return 2 // Torque / Load
		}
	}
	return 0
}

func isSafetyCriticalMapClass(mapClass int) bool {
	switch mapClass {
	case 2, 3, 4, 5, 6, 7, 8, 9, 10:
		return true
	default:
		return false
	}
}

func inferECUClassForNeural(perfil PerfilECU) int {
	s := strings.ToLower(perfil.Resumen())
	switch {
	case strings.Contains(s, "edc15"):
		return 1
	case strings.Contains(s, "edc16"):
		return 2
	case strings.Contains(s, "edc17") || strings.Contains(s, "med17") || strings.Contains(s, "mev17"):
		return 3
	case strings.Contains(s, "md1") || strings.Contains(s, "mg1"):
		return 4
	case strings.Contains(s, "sid"):
		return 5
	case strings.Contains(s, "pcr") || strings.Contains(s, "simos"):
		return 6
	case strings.Contains(s, "delphi") || strings.Contains(s, "dcm"):
		return 7
	case strings.Contains(s, "denso"):
		return 8
	case strings.Contains(s, "marelli") || strings.Contains(s, "mjd") || strings.Contains(s, "iaw"):
		return 9
	case strings.Contains(s, "acdelco") || strings.Contains(s, "delco"):
		return 10
	default:
		if strings.TrimSpace(s) != "" {
			return 11
		}
		return 0
	}
}

func inferFormatClassForNeural(ch Characteristic) int {
	bigEnd := !strings.EqualFold(ch.ByteOrder, "MSB_FIRST") && ch.ByteOrder != ""
	switch ch.Format {
	case FormatUByte:
		return 0
	case FormatSByte:
		return 8
	case FormatUWord:
		if bigEnd {
			return 2
		}
		return 1
	case FormatSWord:
		if bigEnd {
			return 4
		}
		return 3
	case FormatULong, FormatSLong:
		if bigEnd {
			return 9
		}
		return 5
	case FormatFloat, FormatDouble:
		if bigEnd {
			return 10
		}
		return 6
	default:
		return 1
	}
}

var _ = neural.FeatureSchemaVersion
