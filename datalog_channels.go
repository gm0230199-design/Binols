// Canonical ECU datalog channel taxonomy, unit normalization, and map-axis matching
// for Binols 7.2.2 (VehiCAL, Autotuner, Ross-Tech VCDS, ME7Logger, generic OBD/CAN).
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package binols

import (
	"math"
	"strings"
)

// CanonicalChannel identifica la magnitud física estandarizada de un canal de datalog.
type CanonicalChannel string

const (
	ChanUnknown     CanonicalChannel = "unknown"
	ChanTime        CanonicalChannel = "time"
	ChanRPM         CanonicalChannel = "rpm"
	ChanBoost       CanonicalChannel = "boost"
	ChanBoostTarget CanonicalChannel = "boost_target"
	ChanLoad        CanonicalChannel = "load"
	ChanPedal       CanonicalChannel = "pedal"
	ChanIAT         CanonicalChannel = "iat"
	ChanIgnAngle    CanonicalChannel = "ign_angle"
	ChanKnock1      CanonicalChannel = "knock1"
	ChanKnock2      CanonicalChannel = "knock2"
	ChanKnock3      CanonicalChannel = "knock3"
	ChanKnock4      CanonicalChannel = "knock4"
	ChanKnock5      CanonicalChannel = "knock5"
	ChanKnock6      CanonicalChannel = "knock6"
	ChanKnock7      CanonicalChannel = "knock7"
	ChanKnock8      CanonicalChannel = "knock8"
	ChanKnockSum    CanonicalChannel = "knock_sum"
	ChanLambda      CanonicalChannel = "lambda"
	ChanAFR         CanonicalChannel = "afr"
	ChanTorque      CanonicalChannel = "torque"
	ChanSpeed       CanonicalChannel = "speed"
	ChanGear        CanonicalChannel = "gear"
	ChanRail        CanonicalChannel = "rail"
	ChanEGT         CanonicalChannel = "egt"
	ChanMAF         CanonicalChannel = "maf"
	ChanIQ          CanonicalChannel = "iq"
)

// IsKnockChannel devuelve true si el canal corresponde a retraso por picado (cilindro o suma).
func (c CanonicalChannel) IsKnockChannel() bool {
	switch c {
	case ChanKnock1, ChanKnock2, ChanKnock3, ChanKnock4,
		ChanKnock5, ChanKnock6, ChanKnock7, ChanKnock8, ChanKnockSum:
		return true
	default:
		return false
	}
}

// DefaultUnit devuelve la unidad normalizada estándar en Binols para cada canal canónico.
func (c CanonicalChannel) DefaultUnit() string {
	switch c {
	case ChanTime:
		return "s"
	case ChanRPM:
		return "rpm"
	case ChanBoost, ChanBoostTarget, ChanRail:
		return "bar"
	case ChanLoad, ChanPedal:
		return "%"
	case ChanIAT, ChanEGT:
		return "°C"
	case ChanIgnAngle, ChanKnock1, ChanKnock2, ChanKnock3, ChanKnock4,
		ChanKnock5, ChanKnock6, ChanKnock7, ChanKnock8, ChanKnockSum:
		return "°KW"
	case ChanLambda:
		return "λ"
	case ChanAFR:
		return "AFR"
	case ChanTorque:
		return "Nm"
	case ChanSpeed:
		return "km/h"
	case ChanGear:
		return "gear"
	case ChanMAF:
		return "g/s"
	case ChanIQ:
		return "mg/str"
	default:
		return ""
	}
}

// ChannelColorRGB devuelve un color RGB distintivo de alta legibilidad sobre fondo oscuro.
func (c CanonicalChannel) ChannelColorRGB(fallbackIdx int) (uint8, uint8, uint8) {
	switch c {
	case ChanRPM:
		return 0x38, 0xBD, 0xF8 // Cyan
	case ChanBoost:
		return 0xF5, 0x9E, 0x0B // Amber
	case ChanBoostTarget:
		return 0xFB, 0xBF, 0x24 // Gold
	case ChanLoad, ChanIQ:
		return 0xA8, 0x55, 0xF7 // Violet
	case ChanPedal:
		return 0x34, 0xD3, 0x99 // Emerald
	case ChanIAT:
		return 0xFB, 0x71, 0x85 // Rose
	case ChanIgnAngle:
		return 0x60, 0xA5, 0xFA // Sky blue
	case ChanLambda, ChanAFR:
		return 0x2D, 0xD4, 0xBF // Teal
	case ChanTorque:
		return 0x4A, 0xDE, 0x80 // Green
	case ChanSpeed:
		return 0x94, 0xA3, 0xB8 // Slate
	case ChanRail:
		return 0xE8, 0x79, 0xF9 // Fuchsia
	case ChanEGT:
		return 0xF9, 0x73, 0x16 // Orange
	}
	if c.IsKnockChannel() {
		return 0xEF, 0x44, 0x44 // Red
	}
	palette := [][3]uint8{
		{0x38, 0xBD, 0xF8},
		{0xF5, 0x9E, 0x0B},
		{0x34, 0xD3, 0x99},
		{0xC0, 0x84, 0xFC},
		{0xFB, 0x71, 0x85},
		{0x2D, 0xD4, 0xBF},
		{0xF9, 0x73, 0x16},
		{0x81, 0x8C, 0xF8},
	}
	p := palette[fallbackIdx%len(palette)]
	return p[0], p[1], p[2]
}

// ParseHeaderNameAndUnit separa encabezados como "Boost Pressure [mbar]" o "RPM (1/min)" en nombre y unidad.
func ParseHeaderNameAndUnit(raw string) (name string, unit string) {
	s := strings.TrimSpace(raw)
	s = strings.Trim(s, "\"'")
	// Buscar sufijo [unit] o (unit) al final
	for _, pair := range [][2]string{{"[", "]"}, {"(", ")"}} {
		i := strings.LastIndex(s, pair[0])
		j := strings.LastIndex(s, pair[1])
		if i > 0 && j == len(s)-1 && j > i+1 {
			candUnit := strings.TrimSpace(s[i+1 : j])
			if len(candUnit) <= 16 && !strings.ContainsAny(candUnit, ";,") {
				return strings.TrimSpace(s[:i]), candUnit
			}
		}
	}
	return s, ""
}

// ClassifyChannelCanonical identifica el canal canónico a partir del nombre del encabezado y su unidad.
func ClassifyChannelCanonical(name, unit string) CanonicalChannel {
	lo := strings.ToLower(strings.TrimSpace(name))
	u := strings.ToLower(strings.TrimSpace(unit))

	// Tiempo
	if lo == "t" || lo == "time" || lo == "timestamp" || lo == "stamp" || lo == "zeit" ||
		strings.HasPrefix(lo, "time_") || strings.HasPrefix(lo, "time ") || strings.Contains(lo, "elapsed") ||
		lo == "logging time" || lo == "sample_time" {
		return ChanTime
	}

	// Knock / Retraso por picado por cilindro o suma (comprobar ANTES de Ignition Angle!)
	if isKnockName(lo) {
		if strings.Contains(lo, "sum") || strings.Contains(lo, "total") || strings.Contains(lo, "max") || strings.Contains(lo, "avg") {
			return ChanKnockSum
		}
		if cyl := detectCylinderNumber(lo); cyl >= 1 && cyl <= 8 {
			return CanonicalChannel("knock" + string(rune('0'+cyl)))
		}
		return ChanKnock1
	}

	// RPM
	if lo == "rpm" || lo == "nmot" || lo == "nmot_w" || lo == "n_mot" || lo == "e_rpm" ||
		strings.Contains(lo, "engine speed") || strings.Contains(lo, "engine_speed") ||
		strings.Contains(lo, "motordrehzahl") || strings.Contains(lo, "drehzahl") ||
		strings.Contains(lo, "rpm") || u == "rpm" || u == "1/min" || u == "/min" {
		return ChanRPM
	}

	// Boost Target / Specified (antes de Boost actual)
	if (strings.Contains(lo, "boost") || strings.Contains(lo, "ladedruck") || strings.Contains(lo, "charge") || strings.Contains(lo, "plsol")) &&
		(strings.Contains(lo, "target") || strings.Contains(lo, "spec") || strings.Contains(lo, "soll") || strings.Contains(lo, "req") || strings.Contains(lo, "des") || strings.Contains(lo, "plsol")) {
		return ChanBoostTarget
	}

	// Rail Pressure (antes de Boost genérico con "pressure")
	if strings.Contains(lo, "rail") || strings.Contains(lo, "frp") || strings.Contains(lo, "fuel press") || strings.Contains(lo, "fuel_press") || strings.Contains(lo, "kraftstoffdruck") {
		return ChanRail
	}

	// Boost actual
	if strings.Contains(lo, "boost") || strings.Contains(lo, "pvdks") || strings.Contains(lo, "pvdkds") ||
		strings.Contains(lo, "ladedruck") || strings.Contains(lo, "manifold press") || strings.Contains(lo, "map_abs") ||
		strings.Contains(lo, "charge air press") || strings.Contains(lo, "charge_press") ||
		lo == "map" || lo == "p_boost" || lo == "pboost" || lo == "p_man" {
		return ChanBoost
	}

	// Pedal / Accelerator / Throttle
	if strings.Contains(lo, "pedal") || strings.Contains(lo, "wped") || strings.Contains(lo, "accel") ||
		strings.Contains(lo, "throttle") || strings.Contains(lo, "tps") || lo == "app" || lo == "dk_w" ||
		strings.Contains(lo, "gaspedal") || strings.Contains(lo, "dk_angle") {
		return ChanPedal
	}

	// IAT (Intake Air Temp)
	if lo == "iat" || lo == "tans" || lo == "act" ||
		strings.Contains(lo, "intake air temp") || strings.Contains(lo, "intake_temp") ||
		strings.Contains(lo, "charge air temp") || strings.Contains(lo, "ansaugluft") ||
		strings.Contains(lo, "iat_") || strings.Contains(lo, "_iat") {
		return ChanIAT
	}

	// EGT (Exhaust Gas Temp)
	if lo == "egt" || strings.Contains(lo, "tabgm") || strings.Contains(lo, "exhaust") || strings.Contains(lo, "abgas") {
		return ChanEGT
	}

	// Ignition Angle / Spark Advance
	if strings.Contains(lo, "zwout") || strings.Contains(lo, "zwist") || strings.Contains(lo, "zw_") ||
		strings.Contains(lo, "ign") || strings.Contains(lo, "spark") || strings.Contains(lo, "timing") ||
		strings.Contains(lo, "advance") || strings.Contains(lo, "zuend") || strings.Contains(lo, "zünd") {
		return ChanIgnAngle
	}

	// AFR / Lambda
	if strings.Contains(lo, "afr") || strings.Contains(lo, "air/fuel") || strings.Contains(lo, "air_fuel") || u == "afr" {
		return ChanAFR
	}
	if strings.Contains(lo, "lambda") || strings.Contains(lo, "lamsbg") || strings.Contains(lo, "lamsoni") ||
		strings.Contains(lo, "eq_rat") || lo == "lam" || u == "lambda" || u == "λ" {
		return ChanLambda
	}

	// Torque
	if strings.Contains(lo, "torque") || strings.Contains(lo, "mifa") || strings.Contains(lo, "miist") ||
		strings.Contains(lo, "mdfa") || strings.Contains(lo, "drehmoment") || strings.Contains(lo, "trq") ||
		u == "nm" || u == "lb-ft" || u == "ft-lb" {
		return ChanTorque
	}

	// Injection Quantity (IQ Diesel)
	if lo == "iq" || strings.Contains(lo, "inj_q") || strings.Contains(lo, "injected") ||
		strings.Contains(lo, "fuel quantity") || strings.Contains(lo, "einspritzmenge") ||
		u == "mg/str" || u == "mg/hub" || u == "mm3/str" || u == "mm3" {
		return ChanIQ
	}

	// MAF
	if lo == "maf" || strings.Contains(lo, "air mass") || strings.Contains(lo, "airmass") || strings.Contains(lo, "luftmasse") || lo == "mshfm_w" {
		return ChanMAF
	}

	// Load (Engine Load / rl_w)
	if lo == "rl" || lo == "rl_w" || lo == "rlmx_w" || lo == "load" ||
		strings.Contains(lo, "engine load") || strings.Contains(lo, "rel_load") || strings.Contains(lo, "rel load") ||
		strings.Contains(lo, "last") || strings.Contains(lo, "filling") {
		return ChanLoad
	}

	// Gear
	if lo == "gear" || lo == "gang" || lo == "gng" || strings.Contains(lo, "current gear") || strings.Contains(lo, "selected gear") {
		return ChanGear
	}

	// Vehicle Speed
	if lo == "speed" || lo == "vss" || lo == "vfzg" || lo == "vfzg_w" ||
		strings.Contains(lo, "vehicle speed") || strings.Contains(lo, "geschwindigkeit") ||
		u == "km/h" || u == "kph" || u == "mph" {
		return ChanSpeed
	}

	return ChanUnknown
}

func isKnockName(lo string) bool {
	return strings.Contains(lo, "knock") || strings.Contains(lo, "wkrma") || strings.Contains(lo, "wkr_") ||
		strings.HasPrefix(lo, "wkr") || strings.HasPrefix(lo, "kr_") || strings.Contains(lo, "_kr") ||
		strings.Contains(lo, "cf_cyl") || strings.Contains(lo, "timing pull") || strings.Contains(lo, "ign_corr") ||
		strings.Contains(lo, "klopf") || strings.Contains(lo, "retard")
}

func detectCylinderNumber(lo string) int {
	// Detectar patrones como wkrma_0..7 (0-indexed en ME7Logger) o cyl1..8 / knock1..8
	if strings.Contains(lo, "wkrma_") || strings.Contains(lo, "wkr_") {
		for i := len(lo) - 1; i >= 0; i-- {
			if lo[i] >= '0' && lo[i] <= '7' {
				return int(lo[i]-'0') + 1
			}
		}
	}
	for i := len(lo) - 1; i >= 0; i-- {
		if lo[i] >= '1' && lo[i] <= '8' {
			return int(lo[i] - '0')
		}
	}
	return 0
}

// NormalizeChannelValues convierte una serie de valores crudos a la unidad estándar del canal canónico.
// Retorna los valores normalizados y la unidad destino.
func NormalizeChannelValues(ch CanonicalChannel, rawUnit string, rawVals []float64) ([]float64, string) {
	n := len(rawVals)
	out := make([]float64, n)
	copy(out, rawVals)
	u := strings.ToLower(strings.TrimSpace(rawUnit))

	// Estadística rápida de rango para inferir unidad si no venía declarada
	minV, maxV := math.Inf(1), math.Inf(-1)
	for _, v := range rawVals {
		if !math.IsNaN(v) && !math.IsInf(v, 0) {
			if v < minV {
				minV = v
			}
			if v > maxV {
				maxV = v
			}
		}
	}
	hasRange := !math.IsInf(minV, 0) && !math.IsInf(maxV, 0)

	switch ch {
	case ChanBoost, ChanBoostTarget, ChanRail:
		switch {
		case u == "mbar" || u == "hpa" || (u == "" && hasRange && maxV > 300 && ch != ChanRail):
			for i, v := range out {
				out[i] = v / 1000.0
			}
			return out, "bar"
		case u == "kpa" || (u == "" && hasRange && maxV > 45 && maxV <= 300 && ch != ChanRail):
			for i, v := range out {
				out[i] = v / 100.0
			}
			return out, "bar"
		case u == "psi" || u == "psig" || u == "psia":
			for i, v := range out {
				out[i] = v * 0.06894757
			}
			return out, "bar"
		case u == "mpa":
			for i, v := range out {
				out[i] = v * 10.0
			}
			return out, "bar"
		case u == "mmhg":
			for i, v := range out {
				out[i] = v * 0.00133322
			}
			return out, "bar"
		default:
			if ch == ChanRail && hasRange && maxV > 5000 {
				// Rail en kPa o mbar -> bar
				div := 100.0
				if maxV > 50000 {
					div = 1000.0
				}
				for i, v := range out {
					out[i] = v / div
				}
			}
			return out, "bar"
		}

	case ChanIAT, ChanEGT:
		switch {
		case u == "f" || u == "°f" || u == "degf" || strings.Contains(u, "fahr"):
			for i, v := range out {
				out[i] = (v - 32.0) * 5.0 / 9.0
			}
			return out, "°C"
		case u == "k" || u == "kelvin":
			for i, v := range out {
				out[i] = v - 273.15
			}
			return out, "°C"
		default:
			return out, "°C"
		}

	case ChanLambda:
		// Si en realidad vino en escala AFR (8..25), convertir a Lambda (stoich 14.7)
		if u == "afr" || (hasRange && minV > 5.0 && maxV > 8.0) {
			for i, v := range out {
				out[i] = v / 14.7
			}
		}
		return out, "λ"

	case ChanAFR:
		// Si vino en escala Lambda (0.4..2.5), convertir a AFR (stoich 14.7)
		if u == "lambda" || u == "λ" || (hasRange && maxV <= 3.0 && minV >= 0.2) {
			for i, v := range out {
				out[i] = v * 14.7
			}
		}
		return out, "AFR"

	case ChanTorque:
		if u == "lb-ft" || u == "ft-lb" || u == "lbft" || u == "ftlb" {
			for i, v := range out {
				out[i] = v * 1.355818
			}
		}
		return out, "Nm"

	case ChanSpeed:
		if u == "mph" {
			for i, v := range out {
				out[i] = v * 1.609344
			}
		}
		return out, "km/h"

	case ChanTime:
		if u == "ms" || u == "msec" {
			for i, v := range out {
				out[i] = v / 1000.0
			}
		}
		return out, "s"

	default:
		if rawUnit == "" {
			return out, ch.DefaultUnit()
		}
		return out, rawUnit
	}
}

// MatchAxisToCanonicalChannel determina qué canal de datalog corresponde a un eje de mapa ECU
// inspeccionando etiqueta, unidad y rango numérico del eje.
func MatchAxisToCanonicalChannel(axisLabel string, axisVals []float64) CanonicalChannel {
	lo := strings.ToLower(strings.TrimSpace(axisLabel))
	switch {
	case strings.Contains(lo, "rpm") || strings.Contains(lo, "nmot") || strings.Contains(lo, "speed") && strings.Contains(lo, "eng") || strings.Contains(lo, "drehzahl") || strings.Contains(lo, "1/min"):
		return ChanRPM
	case strings.Contains(lo, "boost") || strings.Contains(lo, "map") || strings.Contains(lo, "ladedruck") || strings.Contains(lo, "bar") || strings.Contains(lo, "mbar") || strings.Contains(lo, "kpa") || strings.Contains(lo, "pvdks"):
		return ChanBoost
	case strings.Contains(lo, "pedal") || strings.Contains(lo, "wped") || strings.Contains(lo, "tps") || strings.Contains(lo, "throttle") || strings.Contains(lo, "accel"):
		return ChanPedal
	case strings.Contains(lo, "iq") || strings.Contains(lo, "mg/str") || strings.Contains(lo, "mm3") || strings.Contains(lo, "fuel"):
		return ChanIQ
	case strings.Contains(lo, "load") || strings.Contains(lo, "rl") || strings.Contains(lo, "last") || strings.Contains(lo, "%"):
		return ChanLoad
	case strings.Contains(lo, "torque") || strings.Contains(lo, "nm"):
		return ChanTorque
	case strings.Contains(lo, "iat") || strings.Contains(lo, "temp") || strings.Contains(lo, "°c"):
		return ChanIAT
	case strings.Contains(lo, "maf") || strings.Contains(lo, "air"):
		return ChanMAF
	case strings.Contains(lo, "rail"):
		return ChanRail
	case strings.Contains(lo, "km/h") || strings.Contains(lo, "vfzg") || strings.Contains(lo, "vss"):
		return ChanSpeed
	}
	// Heurística numérica si no hay etiqueta
	if len(axisVals) >= 3 {
		minV, maxV := axisVals[0], axisVals[len(axisVals)-1]
		if minV > maxV {
			minV, maxV = maxV, minV
		}
		if maxV >= 3000 && maxV <= 11000 && minV >= 200 && minV <= 2500 {
			return ChanRPM
		}
		if maxV >= 80 && maxV <= 260 && minV >= 0 && minV <= 40 {
			return ChanLoad
		}
		if maxV >= 1.5 && maxV <= 4.5 && minV >= 0.1 && minV <= 1.5 {
			return ChanBoost
		}
	}
	return ChanUnknown
}
