// Automatic WOT PullDetector for Binols 7.2.2:
// Segments sustained wide-open-throttle accelerations, estimates gear ratio,
// computes per-pull performance/safety metrics (Boost, Torque, HP, IAT, AFR@PeakBoost,
// Knock Sum °KW, WOT Time), and attaches verified runs to .bproj v2 DynoLogs.
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package binols

import (
	"fmt"
	"math"
	"strings"
	"time"
)

// PullDetectConfig define los umbrales de segmentación de lanzadas WOT.
type PullDetectConfig struct {
	MinPedalPct      float64 // default 85.0%
	MinDurationSec   float64 // default 1.2 s
	MinRPMGain       float64 // default 800 rpm
	MaxDropSamples   int     // tolerancia a micro-caídas de 1-2 muestras
	KnockThresholdDg float64 // default 1.5° KW
}

// DefaultPullDetectConfig devuelve la configuración estándar de detección WOT.
func DefaultPullDetectConfig() PullDetectConfig {
	return PullDetectConfig{
		MinPedalPct:      85.0,
		MinDurationSec:   1.2,
		MinRPMGain:       800.0,
		MaxDropSamples:   2,
		KnockThresholdDg: 1.5,
	}
}

// DatalogPull resume una lanzada WOT detectada automáticamente en un datalog.
type DatalogPull struct {
	Index             int      `json:"index"`
	StartRow          int      `json:"start_row"`
	EndRow            int      `json:"end_row"`
	StartTimeSec      float64  `json:"start_time_sec"`
	EndTimeSec        float64  `json:"end_time_sec"`
	WOTDurationSec    float64  `json:"wot_duration_sec"`
	GearEst           int      `json:"gear_est"` // 0 si no determinable
	RPMStart          float64  `json:"rpm_start"`
	RPMPeak           float64  `json:"rpm_peak"`
	PeakBoostBar      float64  `json:"peak_boost_bar"`
	PeakBoostRPM      float64  `json:"peak_boost_rpm"`
	PeakTorqueNm      float64  `json:"peak_torque_nm"`
	PeakHP            float64  `json:"peak_hp"`
	MaxIATC           float64  `json:"max_iat_c"`
	IATDeltaC         float64  `json:"iat_delta_c"`
	AFRAtPeakBoost    float64  `json:"afr_at_peak_boost"`
	LambdaAtPeakBoost float64  `json:"lambda_at_peak_boost"`
	KnockSumDeg       float64  `json:"knock_sum_deg"`
	MaxSingleCylKnock float64  `json:"max_single_cyl_knock"`
	KnockEvents       int      `json:"knock_events"`
	HealthScore       int      `json:"health_score"` // 0..100
	Flags             []string `json:"flags,omitempty"`
}

// DetectPulls segmenta automáticamente todas las lanzadas WOT válidas en un datalog.
func DetectPulls(dl *Datalog, cfg PullDetectConfig) []DatalogPull {
	if dl == nil || dl.SampleCount < 6 {
		return nil
	}
	if cfg.MinPedalPct <= 0 {
		cfg.MinPedalPct = 85.0
	}
	if cfg.MinDurationSec <= 0 {
		cfg.MinDurationSec = 1.2
	}
	if cfg.MinRPMGain <= 0 {
		cfg.MinRPMGain = 800.0
	}
	if cfg.MaxDropSamples <= 0 {
		cfg.MaxDropSamples = 2
	}
	if cfg.KnockThresholdDg <= 0 {
		cfg.KnockThresholdDg = 1.5
	}

	rpmCh := dl.ChannelByCanonical(ChanRPM)
	if rpmCh == nil {
		return nil
	}
	pedalCh := dl.ChannelByCanonical(ChanPedal)
	loadCh := dl.ChannelByCanonical(ChanLoad)
	boostCh := dl.ChannelByCanonical(ChanBoost)

	// Determinar si cada muestra está en condición WOT
	isWOT := make([]bool, dl.SampleCount)
	for i := 0; i < dl.SampleCount; i++ {
		if pedalCh != nil {
			// Soportar pedal normalizado 0..100 o 0..1
			pv := pedalCh.Values[i]
			if pedalCh.Max <= 1.05 {
				pv *= 100.0
			}
			isWOT[i] = pv >= cfg.MinPedalPct
		} else if loadCh != nil && loadCh.Max > 0 {
			isWOT[i] = loadCh.Values[i] >= loadCh.Max*0.78
		} else if boostCh != nil && boostCh.Max > 1.2 {
			isWOT[i] = boostCh.Values[i] >= 1.15
		} else {
			// Fallback solo por aceleración sostenida de RPM
			if i > 0 && rpmCh.Values[i] > rpmCh.Values[i-1]+15 {
				isWOT[i] = true
			}
		}
	}

	// Segmentar regiones WOT con tolerancia a micro-caídas y pendiente positiva de RPM
	var pulls []DatalogPull
	inSeg := false
	segStart := 0
	dropStreak := 0
	rpmDropStreak := 0
	segPeakRPM := 0.0
	segPeakRow := 0

	finalizeSeg := func(start, end int) {
		if end <= start+2 {
			return
		}
		// Recortar cola después del pico real de RPM
		if segPeakRow > start && segPeakRow < end {
			end = segPeakRow
		}
		dur := dl.TimeSec[end] - dl.TimeSec[start]
		rpmGain := rpmCh.Values[end] - rpmCh.Values[start]
		if dur < cfg.MinDurationSec || rpmGain < cfg.MinRPMGain {
			return
		}
		p := summarizePull(dl, len(pulls)+1, start, end, cfg)
		pulls = append(pulls, p)
	}

	for i := 0; i < dl.SampleCount; i++ {
		rpm := rpmCh.Values[i]
		if !inSeg {
			if isWOT[i] && rpm >= 1200 {
				inSeg = true
				segStart = i
				dropStreak = 0
				rpmDropStreak = 0
				segPeakRPM = rpm
				segPeakRow = i
			}
			continue
		}

		// Ya dentro de un candidato WOT
		if !isWOT[i] {
			dropStreak++
		} else {
			dropStreak = 0
		}

		if rpm >= segPeakRPM-60 {
			if rpm > segPeakRPM {
				segPeakRPM = rpm
				segPeakRow = i
			}
			rpmDropStreak = 0
		} else {
			rpmDropStreak++
		}

		// Cierre por soltar acelerador, cambio de marcha (caída fuerte de RPM > 450) o fin de log
		gearShiftDrop := (segPeakRPM - rpm) > 450
		if dropStreak > cfg.MaxDropSamples || gearShiftDrop || rpmDropStreak > cfg.MaxDropSamples+2 {
			endIdx := i - dropStreak
			if endIdx < segStart {
				endIdx = segStart
			}
			finalizeSeg(segStart, endIdx)
			inSeg = false
			// Si el usuario siguió a WOT justo tras cambiar de marcha, iniciar inmediatamente la siguiente lanzada
			if gearShiftDrop && isWOT[i] && rpm >= 1500 {
				inSeg = true
				segStart = i
				dropStreak = 0
				rpmDropStreak = 0
				segPeakRPM = rpm
				segPeakRow = i
			}
		}
	}
	if inSeg {
		finalizeSeg(segStart, dl.SampleCount-1)
	}
	return pulls
}

func summarizePull(dl *Datalog, index, start, end int, cfg PullDetectConfig) DatalogPull {
	p := DatalogPull{
		Index:          index,
		StartRow:       start,
		EndRow:         end,
		StartTimeSec:   dl.TimeSec[start],
		EndTimeSec:     dl.TimeSec[end],
		WOTDurationSec: dl.TimeSec[end] - dl.TimeSec[start],
		HealthScore:    100,
	}

	rpmCh := dl.ChannelByCanonical(ChanRPM)
	boostCh := dl.ChannelByCanonical(ChanBoost)
	trqCh := dl.ChannelByCanonical(ChanTorque)
	iatCh := dl.ChannelByCanonical(ChanIAT)
	gearCh := dl.ChannelByCanonical(ChanGear)
	spdCh := dl.ChannelByCanonical(ChanSpeed)

	if rpmCh != nil {
		p.RPMStart = rpmCh.Values[start]
		p.RPMPeak = rpmCh.Values[start]
	}
	peakBoostRow := start
	if boostCh != nil {
		p.PeakBoostBar = boostCh.Values[start]
	}
	if iatCh != nil {
		p.MaxIATC = iatCh.Values[start]
	}

	var ratioSum float64
	ratioCnt := 0
	var gearSum float64
	gearCnt := 0

	for r := start; r <= end; r++ {
		rpm := 0.0
		if rpmCh != nil {
			rpm = rpmCh.Values[r]
			if rpm > p.RPMPeak {
				p.RPMPeak = rpm
			}
		}
		if boostCh != nil && boostCh.Values[r] > p.PeakBoostBar {
			p.PeakBoostBar = boostCh.Values[r]
			p.PeakBoostRPM = rpm
			peakBoostRow = r
		}
		if trqCh != nil {
			trq := trqCh.Values[r]
			if trq > p.PeakTorqueNm {
				p.PeakTorqueNm = trq
			}
			// Potencia en HP: Nm * RPM / 7127
			if rpm > 0 {
				hp := trq * rpm / 7127.0
				if hp > p.PeakHP {
					p.PeakHP = hp
				}
			}
		}
		if iatCh != nil && iatCh.Values[r] > p.MaxIATC {
			p.MaxIATC = iatCh.Values[r]
		}
		kSum, kMax := dl.KnockMagnitudeAt(r)
		if kSum > p.KnockSumDeg {
			p.KnockSumDeg = kSum
		}
		if kMax > p.MaxSingleCylKnock {
			p.MaxSingleCylKnock = kMax
		}
		if kMax >= cfg.KnockThresholdDg || kSum >= cfg.KnockThresholdDg*1.5 {
			p.KnockEvents++
		}
		if gearCh != nil && gearCh.Values[r] >= 1 && gearCh.Values[r] <= 9 {
			gearSum += gearCh.Values[r]
			gearCnt++
		} else if spdCh != nil && spdCh.Values[r] > 15 && rpm > 1000 {
			ratioSum += rpm / spdCh.Values[r]
			ratioCnt++
		}
	}

	if iatCh != nil {
		p.IATDeltaC = p.MaxIATC - iatCh.Values[start]
	}
	if afr, ok := dl.AFRAt(peakBoostRow); ok {
		p.AFRAtPeakBoost = afr
		p.LambdaAtPeakBoost = afr / 14.7
	}

	// Estimar marcha
	if gearCnt > 0 {
		p.GearEst = int(math.Round(gearSum / float64(gearCnt)))
	} else if ratioCnt > 0 {
		p.GearEst = estimateGearFromRatio(ratioSum / float64(ratioCnt))
	}

	// Evaluación de salud y alertas
	if p.MaxSingleCylKnock >= 3.0 || p.KnockSumDeg >= 6.0 {
		p.Flags = append(p.Flags, "KNOCK_ALERT")
		p.HealthScore -= 30
	} else if p.KnockEvents > 0 {
		p.Flags = append(p.Flags, "KNOCK_MINOR")
		p.HealthScore -= 10
	}
	if p.AFRAtPeakBoost > 13.8 && p.AFRAtPeakBoost < 18.0 && p.PeakBoostBar > 1.3 {
		// Mezcla pobre peligrosa en gasolina sobrealimentada
		p.Flags = append(p.Flags, "LEAN_WOT")
		p.HealthScore -= 25
	}
	if p.MaxIATC >= 65.0 {
		p.Flags = append(p.Flags, "HIGH_IAT")
		p.HealthScore -= 15
	}
	if len(p.Flags) == 0 {
		p.Flags = []string{"CLEAN_PULL"}
	}
	if p.HealthScore < 0 {
		p.HealthScore = 0
	}
	return p
}

// estimateGearFromRatio estima la marcha (1..6) a partir de RPM / (km/h) en turismos estándar.
func estimateGearFromRatio(rpmPerKmh float64) int {
	switch {
	case rpmPerKmh >= 95:
		return 1
	case rpmPerKmh >= 58:
		return 2
	case rpmPerKmh >= 39:
		return 3
	case rpmPerKmh >= 29:
		return 4
	case rpmPerKmh >= 22:
		return 5
	case rpmPerKmh >= 14:
		return 6
	default:
		return 0
	}
}

// AttachPullToProjectDynoLogs guarda una lanzada detectada en ProyectoBinols.DynoLogs (.bproj v2).
func AttachPullToProjectDynoLogs(proj *ProyectoBinols, dl *Datalog, pull DatalogPull) DynoLogEntry {
	verID := ""
	if proj != nil && proj.ActiveVersion >= 0 && proj.ActiveVersion < len(proj.Versions) {
		verID = proj.Versions[proj.ActiveVersion].ID
	}
	srcName := "datalog"
	if dl != nil && dl.Name != "" {
		srcName = dl.Name
	}
	entry := DynoLogEntry{
		ID:        fmt.Sprintf("pull-%d-%d", time.Now().Unix(), pull.Index),
		VersionID: verID,
		Date:      time.Now().UTC().Format("2006-01-02 15:04"),
		PeakHP:    math.Round(pull.PeakHP*10) / 10,
		PeakNm:    math.Round(pull.PeakTorqueNm*10) / 10,
		PeakBoost: math.Round(pull.PeakBoostBar*100) / 100,
		AFRAtPeak: math.Round(pull.AFRAtPeakBoost*100) / 100,
		Notes: fmt.Sprintf("%s | Pull #%d (G%d) %.0f->%.0f rpm | WOT %.2fs | IAT %.1f°C | Knock %.1f° [%s]",
			srcName, pull.Index, pull.GearEst, pull.RPMStart, pull.RPMPeak,
			pull.WOTDurationSec, pull.MaxIATC, pull.KnockSumDeg, strings.Join(pull.Flags, ",")),
	}
	if proj != nil {
		proj.DynoLogs = append(proj.DynoLogs, entry)
		proj.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	}
	return entry
}
