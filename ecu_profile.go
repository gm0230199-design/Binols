// Automatic ECU family / hardware profile detector from raw binary dumps.
// Identifies major OEM ECU families (Bosch, Siemens/Continental, Delphi, Denso,
// Magneti Marelli, ACDelco/GM, Ford EEC, Hitachi/Keihin), fuel type (GAS/DSL),
// native endianness, software ID, and family-specific scaling factors.
// Pure Go standard library, zero external dependencies.
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package binols

import (
	"bytes"
	"fmt"
	"strings"
	"sync"
)

var (
	dynamicECUMu    sync.RWMutex
	dynamicECURules []ECUProfileRule
)

// SetDynamicECUProfileRules actualiza en caliente las reglas de detección de familias ECU
// cargadas desde un paquete .bpack firmado (aditivas, sin modificar las integradas).
func SetDynamicECUProfileRules(rules []ECUProfileRule) {
	dynamicECUMu.Lock()
	cp := make([]ECUProfileRule, len(rules))
	copy(cp, rules)
	dynamicECURules = cp
	dynamicECUMu.Unlock()
}

// DynamicECUProfileRules devuelve una copia de las reglas ECU activas en memoria.
func DynamicECUProfileRules() []ECUProfileRule {
	dynamicECUMu.RLock()
	defer dynamicECUMu.RUnlock()
	cp := make([]ECUProfileRule, len(dynamicECURules))
	copy(cp, dynamicECURules)
	return cp
}

// EscalaFactor define un factor y offset físico típico de una familia de ECU:
// Phys = Raw*Factor + Offset.
type EscalaFactor struct {
	Factor float64
	Offset float64
	Unidad string
}

// PerfilECU describe la computadora automotriz detectada en el binario
// junto con sus identificadores de hardware/software/calibración y factores físicos.
type PerfilECU struct {
	Fabricante      string
	Familia         string
	ModeloECU       string // Modelo específico (ej. "MARELLI MJD8F2", "BOSCH MD1CS003", "MARELLI MM10JA")
	Descripcion     string // Plataforma/arquitectura legible (ej. "Diesel CR MultiJet · PowerPC")
	MCU             string // Microcontrolador (ej. "MPC5777 (PowerPC)", "TC298 (Aurix TriCore)")
	Combustible     string // "GAS", "DSL" o ""
	BigEndian       bool   // true = HiLo (Motorola/PPC/SH), false = LoHi (TriCore/C167/x86)
	SoftwareID      string // ID principal de software (retrocompatible)
	HWNumber        string // Número de hardware OEM (ej. "MJ8DFHW00P", "MM10JAHW232", "0281035365")
	SWVersion       string // Versión de software / calibración (ej. "9445G176", "10SW045123", "1037512345")
	SWUpgrade       string // Número de upgrade/calibración OEM (ej. "03L906018...", "9693...")
	SparePN         string // Spare Part Number OEM (ej. "51879338", "552xxxxx")
	Variante        string // Variante/CalID/EPK si está presente en el volcado
	VIN             string // Bastidor ISO 3779 si está presente en claro
	Confianza       int    // 0..100
	FactoresRPM     []EscalaFactor
	FactoresCarga   []EscalaFactor
	FactoresPresion []EscalaFactor
	FactoresIQ      []EscalaFactor
	FactoresTemp    []EscalaFactor
	FactoresAvance  []EscalaFactor
	FactoresRail    []EscalaFactor
	FactoresTorque  []EscalaFactor
}

// Resumen devuelve una etiqueta corta legible para la barra de estado y HUD.
func (p PerfilECU) Resumen() string {
	if p.Familia == "" || p.Familia == "Desconocida" {
		return "ECU Genérica"
	}
	end := "LoHi"
	if p.BigEndian {
		end = "HiLo"
	}
	parts := []string{}
	if p.Combustible != "" {
		parts = append(parts, p.Combustible)
	}
	parts = append(parts, end)
	if p.SoftwareID != "" {
		parts = append(parts, p.SoftwareID)
	}
	return fmt.Sprintf("%s %s (%s)", p.Fabricante, p.Familia, strings.Join(parts, " · "))
}

// DetectarPerfilECU escanea el volcado binario en busca de firmas de fabricante,
// familia de ECU y números de software OEM para inferir sus escalas estándar.
func DetectarPerfilECU(raw []byte) PerfilECU {
	if len(raw) == 0 {
		return perfilGenerico()
	}

	// Normalizar a mayúsculas ASCII en 1 pase rápido (sin decode UTF-8 runa a runa sobre megabytes binarios)
	limit := len(raw)
	if limit > 8*1024*1024 {
		limit = 8 * 1024 * 1024
	}
	upper := asciiToUpperBytes(raw[:limit])

	has := func(s string) bool {
		return bytes.Contains(upper, []byte(s))
	}

	swID := extraerSoftwareID(raw[:limit])

	// 0. Evaluar primero reglas dinámicas cargadas desde .bpack firmado (si hay alguna activa)
	dynamicECUMu.RLock()
	dynRules := make([]ECUProfileRule, len(dynamicECURules))
	copy(dynRules, dynamicECURules)
	dynamicECUMu.RUnlock()
	for _, dr := range dynRules {
		if matchDynamicECURule(upper, dr) {
			conf := dr.Confianza
			if conf <= 0 || conf > 100 {
				conf = 90
			}
			p := construirPerfil(dr.Fabricante, dr.Familia, dr.Combustible, dr.BigEndian, swID, conf)
			enriquecerIdentidadECU(&p, raw[:limit], upper)
			return p
		}
	}

	type regla struct {
		match      func() bool
		fabricante string
		familia    string
		comb       string
		bigEnd     bool
		conf       int
	}

	reglas := []regla{
		// Bosch Diésel (MD1 primero para distinguir Aurix MD1CS/MD1CP de EDC17)
		{func() bool { return has("MD1CS") || has("MD1CP") || has("MD1C") }, "Bosch", "MD1", "DSL", false, 96},
		{func() bool { return has("EDC17") }, "Bosch", "EDC17", "DSL", false, 95},
		{func() bool { return has("EDC16") }, "Bosch", "EDC16", "DSL", true, 95},
		{func() bool { return has("EDC15") || has("MSA15") }, "Bosch", "EDC15", "DSL", false, 92},
		// Bosch Gasolina
		{func() bool { return has("MG1CS") || has("MG1CP") || has("MG1C") }, "Bosch", "MG1", "GAS", false, 96},
		{func() bool { return has("MED17") || has("ME17.") || has("MEVD17") }, "Bosch", "MED17", "GAS", false, 95},
		{func() bool { return has("MED9") || has("ME9.") }, "Bosch", "MED9", "GAS", true, 92},
		{func() bool { return has("ME7.") || has("ME75") || has("ME71") || has("ME78") }, "Bosch", "ME7", "GAS", false, 90},
		// Siemens / Continental
		{func() bool { return has("PCR2.1") || has("PCR21") }, "Continental", "PCR2.1", "DSL", false, 94},
		{func() bool { return has("SIMOS18") || has("SIMOS12") || has("SIMOS8") || has("SIMOS7") || has("SIMOS") }, "Siemens/Continental", "Simos", "GAS", false, 90},
		{func() bool { return has("SID80") || has("SID20") || has("SID30") || has("SID31") || has("SID32") }, "Siemens/Continental", "SID", "DSL", true, 90},
		{func() bool { return has("MS41") || has("MS42") || has("MS43") || has("MS45") || has("MSS54") }, "Siemens", "MS4x", "GAS", false, 88},
		// Delphi
		{func() bool { return has("DCM7.") || has("DCM6.") || has("DCM3.") || has("DCM37") || has("DCM35") }, "Delphi", "DCM", "DSL", false, 92},
		{func() bool { return has("MT80") || has("MT86") || has("DELPHI") }, "Delphi", "MT/Delphi", "GAS", false, 80},
		// Magneti Marelli (MM10JA / MJD6/8/9 / IAW)
		{func() bool { return has("MM10JA") || has("MM10") }, "Magneti Marelli", "MM10JA", "GAS", true, 95},
		{func() bool { return has("MJD6") || has("MJD8") || has("MJD9") || has("MJ8D") || has("MJ8F") || has("MJ9D") }, "Magneti Marelli", "MJD", "DSL", true, 92},
		{func() bool { return has("IAW4") || has("IAW5") || has("IAW7") || has("IAW8") || has("IAW9") || has("IAW") }, "Magneti Marelli", "IAW", "GAS", true, 86},
		// Denso
		{func() bool { return has("DENSO") || has("89661-") || has("275800-") || has("275036-") }, "Denso", "Denso SH", "", true, 88},
		// ACDelco / GM
		{func() bool { return has("ACDELCO") || has("DELCO") || has("E38") && has("GM") || has("E67") && has("GM") }, "ACDelco/GM", "ACDelco", "GAS", false, 82},
		// Ford EEC
		{func() bool { return has("EEC-V") || has("EEC-VI") || has("VISTEON") }, "Ford/Visteon", "EEC", "GAS", false, 82},
		// Hitachi / Keihin
		{func() bool { return has("HITACHI") || has("MEC3") || has("MEC9") }, "Hitachi", "MEC", "GAS", true, 84},
		{func() bool { return has("KEIHIN") }, "Keihin", "Keihin", "GAS", true, 84},
		// Fallbacks por prefijo Bosch Hardware/Software ID
		{func() bool { return has("02810") || has("10373") && has("BOSCH") }, "Bosch", "EDC (Genérico)", "DSL", false, 78},
		{func() bool { return has("02612") || has("0261S") }, "Bosch", "Motronic (ME/MED)", "GAS", false, 78},
		{func() bool { return has("BOSCH") }, "Bosch", "Bosch Genérica", "", false, 65},
		{func() bool { return has("SIEMENS") || has("CONTINENTAL") }, "Siemens/Continental", "Continental Genérica", "", false, 65},
		{func() bool { return has("MARELLI") }, "Magneti Marelli", "Marelli Genérica", "", true, 65},
	}

	for _, r := range reglas {
		if r.match() {
			p := construirPerfil(r.fabricante, r.familia, r.comb, r.bigEnd, swID, r.conf)
			enriquecerIdentidadECU(&p, raw[:limit], upper)
			return p
		}
	}

	p := perfilGenerico()
	p.SoftwareID = swID
	enriquecerIdentidadECU(&p, raw[:limit], upper)
	return p
}

func matchDynamicECURule(upper []byte, dr ECUProfileRule) bool {
	if len(dr.AllPatterns) == 0 && len(dr.AnyPatterns) == 0 {
		return false
	}
	for _, pat := range dr.AllPatterns {
		p := strings.ToUpper(strings.TrimSpace(pat))
		if p == "" || !bytes.Contains(upper, []byte(p)) {
			return false
		}
	}
	if len(dr.AnyPatterns) == 0 {
		return true
	}
	for _, pat := range dr.AnyPatterns {
		p := strings.ToUpper(strings.TrimSpace(pat))
		if p != "" && bytes.Contains(upper, []byte(p)) {
			return true
		}
	}
	return false
}

func construirPerfil(fab, fam, comb string, bigEnd bool, swID string, conf int) PerfilECU {
	p := perfilGenerico()
	p.Fabricante = fab
	p.Familia = fam
	p.Combustible = comb
	p.BigEndian = bigEnd
	p.SoftwareID = swID
	p.Confianza = conf

	switch {
	case strings.HasPrefix(fam, "EDC") || fam == "MD1":
		// Bosch EDC15 / EDC16 / EDC17 / MD1 (Diésel Common Rail / TDI)
		p.FactoresRPM = []EscalaFactor{{1.0, 0, "RPM"}, {0.5, 0, "RPM"}}
		p.FactoresIQ = []EscalaFactor{{0.01, 0, "mg/str"}, {0.1, 0, "mg/str"}, {1.0, 0, "mg/str"}}
		p.FactoresPresion = []EscalaFactor{{1.0, 0, "mbar"}, {0.1, 0, "kPa"}, {0.01, 0, "bar"}}
		p.FactoresRail = []EscalaFactor{{0.1, 0, "bar"}, {1.0, 0, "bar"}}
		p.FactoresTorque = []EscalaFactor{{0.1, 0, "Nm"}, {1.0, 0, "Nm"}}
		p.FactoresAvance = []EscalaFactor{{0.0234375, 0, "°"}, {0.01, 0, "°"}}
		p.FactoresTemp = []EscalaFactor{{0.1, -273.1, "°C"}, {1.0, -40, "°C"}}
	case strings.HasPrefix(fam, "ME") || fam == "MG1" || fam == "Motronic (ME/MED)":
		// Bosch ME7 / MED9 / MED17 (Gasolina Motronic)
		p.FactoresRPM = []EscalaFactor{{0.25, 0, "RPM"}, {40.0, 0, "RPM"}, {1.0, 0, "RPM"}}
		p.FactoresCarga = []EscalaFactor{{0.0234375, 0, "%"}, {0.75, 0, "%"}, {0.01, 0, "%"}, {1.0, 0, "%"}}
		p.FactoresPresion = []EscalaFactor{{0.0390625, 0, "mbar"}, {0.1, 0, "kPa"}, {1.0, 0, "kPa"}}
		p.FactoresAvance = []EscalaFactor{{0.75, 0, "°"}, {0.75, -23.4, "°"}}
		p.FactoresTemp = []EscalaFactor{{0.75, -48.0, "°C"}, {1.0, -40.0, "°C"}}
		p.FactoresTorque = []EscalaFactor{{0.1, 0, "Nm"}, {0.00152588, 0, "%"}}
	case strings.Contains(fab, "Siemens") || strings.Contains(fab, "Continental"):
		p.FactoresRPM = []EscalaFactor{{1.0, 0, "RPM"}, {0.5, 0, "RPM"}, {32.0, 0, "RPM"}}
		p.FactoresCarga = []EscalaFactor{{0.01, 0, "%"}, {0.1, 0, "%"}, {1.0, 0, "%"}}
		p.FactoresPresion = []EscalaFactor{{0.1, 0, "kPa"}, {1.0, 0, "mbar"}, {1.0, 0, "kPa"}}
		p.FactoresIQ = []EscalaFactor{{0.01, 0, "mg/str"}, {0.001, 0, "mg/str"}}
		p.FactoresTemp = []EscalaFactor{{0.1, -40.0, "°C"}, {1.0, -40.0, "°C"}}
	case fab == "Denso":
		p.FactoresRPM = []EscalaFactor{{1.0, 0, "RPM"}, {0.25, 0, "RPM"}, {50.0, 0, "RPM"}}
		p.FactoresCarga = []EscalaFactor{{0.01, 0, "%"}, {0.1, 0, "%"}, {1.0, 0, "%"}}
		p.FactoresPresion = []EscalaFactor{{0.1, 0, "kPa"}, {1.0, 0, "kPa"}}
		p.FactoresTemp = []EscalaFactor{{1.0, -40.0, "°C"}, {0.1, -40.0, "°C"}}
	case fab == "Magneti Marelli" || fab == "Delphi":
		p.FactoresRPM = []EscalaFactor{{1.0, 0, "RPM"}, {0.5, 0, "RPM"}, {0.25, 0, "RPM"}}
		p.FactoresIQ = []EscalaFactor{{0.01, 0, "mg/str"}, {0.1, 0, "mg/str"}}
		p.FactoresPresion = []EscalaFactor{{1.0, 0, "mbar"}, {0.1, 0, "kPa"}}
		p.FactoresRail = []EscalaFactor{{0.1, 0, "bar"}, {1.0, 0, "bar"}}
		p.FactoresTemp = []EscalaFactor{{0.1, -40.0, "°C"}, {1.0, -40.0, "°C"}}
	}
	return p
}

func perfilGenerico() PerfilECU {
	return PerfilECU{
		Fabricante:      "Genérica",
		Familia:         "Desconocida",
		Combustible:     "",
		BigEndian:       false,
		Confianza:       0,
		FactoresRPM:     []EscalaFactor{{1.0, 0, "RPM"}, {40.0, 0, "RPM"}, {0.25, 0, "RPM"}, {0.5, 0, "RPM"}, {10.0, 0, "RPM"}},
		FactoresCarga:   []EscalaFactor{{1.0, 0, "%"}, {0.75, 0, "%"}, {0.1, 0, "%"}, {0.01, 0, "%"}, {0.0234375, 0, "%"}},
		FactoresPresion: []EscalaFactor{{1.0, 0, "kPa"}, {0.1, 0, "kPa"}, {0.01, 0, "bar"}, {1.0, 0, "mbar"}},
		FactoresIQ:      []EscalaFactor{{0.01, 0, "mg/str"}, {0.1, 0, "mg/str"}, {1.0, 0, "mg/str"}},
		FactoresTemp:    []EscalaFactor{{1.0, -40.0, "°C"}, {0.1, -273.1, "°C"}, {0.75, -48.0, "°C"}},
		FactoresAvance:  []EscalaFactor{{0.75, 0, "°"}, {0.0234375, 0, "°"}, {0.1, 0, "°"}},
		FactoresRail:    []EscalaFactor{{0.1, 0, "bar"}, {1.0, 0, "bar"}},
		FactoresTorque:  []EscalaFactor{{0.1, 0, "Nm"}, {1.0, 0, "Nm"}},
	}
}

// extraerSoftwareID busca códigos OEM comunes (Bosch 0281/0261/1037/10SW de 10 chars, Toyota 89661-xxxxx).
func extraerSoftwareID(raw []byte) string {
	type pat struct {
		pref   string
		maxLen int
	}
	patrones := []pat{
		{"10SW", 10}, {"10375", 10}, {"10373", 10}, {"02810", 10}, {"0261S", 10}, {"02612", 10}, {"89661-", 11},
	}
	for _, pt := range patrones {
		if tok := extraerTokenPrefijo(raw, pt.pref, 8, pt.maxLen, true); tok != "" {
			return tok
		}
	}
	return ""
}

func extraerTokenPrefijo(raw []byte, pref string, minLen, maxLen int, allowDash bool) string {
	pb := []byte(pref)
	start := 0
	for start < len(raw) {
		rel := bytes.Index(raw[start:], pb)
		if rel < 0 {
			return ""
		}
		idx := start + rel
		// Evitar cortar en mitad de otro token alfanumérico
		if idx > 0 {
			prev := raw[idx-1]
			if (prev >= '0' && prev <= '9') || (prev >= 'A' && prev <= 'Z') || (prev >= 'a' && prev <= 'z') {
				start = idx + 1
				continue
			}
		}
		end := idx
		for end < len(raw) && end-idx < maxLen {
			b := raw[end]
			ok := (b >= '0' && b <= '9') || (b >= 'A' && b <= 'Z') || (b >= 'a' && b <= 'z') || b == '_' || b == '.'
			if allowDash && b == '-' {
				ok = true
			}
			if ok {
				end++
			} else {
				break
			}
		}
		if end-idx >= minLen {
			return strings.TrimRight(string(raw[idx:end]), "._-")
		}
		start = idx + 1
	}
	return ""
}

// enriquecerIdentidadECU extrae Modelo exacto, MCU, HW Number, SW Version, SW Upgrade,
// Spare PN, Variante/CalID y VIN directamente desde el binario (100% offline, cero deps).
func enriquecerIdentidadECU(p *PerfilECU, raw, upper []byte) {
	if p == nil || len(raw) == 0 {
		return
	}
	findTok := func(pref string, minL, maxL int) string {
		if s := extraerTokenPrefijo(upper, pref, minL, maxL, true); s != "" {
			return s
		}
		return ""
	}
	findExactModel := func(prefs []string, minL, maxL int) string {
		for _, pr := range prefs {
			if tok := findTok(pr, minL, maxL); tok != "" {
				return tok
			}
		}
		return ""
	}

	// 1. Modelo ECU específico (ej. MD1CS003, EDC17C64, MED9.1, MJD8F2, MM10JA, DCM3.7, SIMOS18.1)
	specificModels := []string{
		"MD1CS", "MD1CP", "MG1CS", "MG1CP",
		"EDC17C", "EDC17CP", "EDC17U", "MED17.", "MEVD17", "ME17.",
		"EDC16C", "EDC16U", "EDC16CP", "MED9.", "ME9.", "ME7.", "EDC15",
		"MM10JA", "MJD8F", "MJD9DF", "MJD6F", "MJD6O", "IAW8", "IAW9", "IAW7", "IAW5", "IAW4",
		"DCM7.", "DCM6.", "DCM3.", "PCR2.1", "SIMOS18", "SIMOS12", "SIMOS8", "SID321", "SID310", "SID307", "SID208", "SID807",
	}
	if mod := findExactModel(specificModels, 5, 14); mod != "" {
		// Recortar sufijos largos como "MM10JAHW232" -> modelo "MM10JA" + HW "MM10JAHW232"
		if strings.HasPrefix(mod, "MM10JA") {
			if p.HWNumber == "" && strings.Contains(mod, "HW") {
				p.HWNumber = mod
			}
			mod = "MM10JA"
		} else if iHW := strings.Index(mod, "HW"); iHW >= 4 {
			if p.HWNumber == "" {
				p.HWNumber = mod
			}
			mod = mod[:iHW]
		}
		p.ModeloECU = strings.ToUpper(strings.TrimSpace(p.Fabricante))
		if p.ModeloECU == "" || p.ModeloECU == "GENÉRICA" {
			p.ModeloECU = mod
		} else if !strings.Contains(p.ModeloECU, mod) {
			fabShort := strings.Split(p.Fabricante, "/")[0]
			if strings.EqualFold(fabShort, "Magneti Marelli") {
				fabShort = "MARELLI"
			} else {
				fabShort = strings.ToUpper(fabShort)
			}
			p.ModeloECU = fabShort + " " + mod
		}
	} else if p.Familia != "" && p.Familia != "Desconocida" {
		p.ModeloECU = strings.ToUpper(p.Fabricante + " " + p.Familia)
	}

	// 2. Microcontrolador (MCU)
	mcuRules := []struct {
		pat, label string
	}{
		{"TC299", "TC299 (Aurix TriCore)"},
		{"TC298", "TC298 (Aurix TriCore)"},
		{"TC297", "TC297 (Aurix TriCore)"},
		{"TC277", "TC277 (Aurix TriCore)"},
		{"TC275", "TC275 (Aurix TriCore)"},
		{"TC1797", "TC1797 (TriCore)"},
		{"TC1796", "TC1796 (TriCore)"},
		{"TC1793", "TC1793 (TriCore)"},
		{"TC1792", "TC1792 (TriCore)"},
		{"TC1782", "TC1782 (TriCore)"},
		{"TC1767", "TC1767 (TriCore)"},
		{"TC1766", "TC1766 (TriCore)"},
		{"TC1762", "TC1762 (TriCore)"},
		{"TC1724", "TC1724 (TriCore)"},
		{"MPC5777", "MPC5777 (PowerPC)"},
		{"SPC5777", "SPC5777 (PowerPC)"},
		{"MPC5674", "MPC5674 (PowerPC)"},
		{"MPC564", "MPC56x (PowerPC)"},
		{"MPC5565", "MPC5565 (PowerPC)"},
		{"MPC5554", "MPC5554 (PowerPC)"},
		{"MPC555", "MPC555 (PowerPC)"},
		{"SH7059", "SH7059 (Renesas SuperH)"},
		{"SH7058", "SH7058 (Renesas SuperH)"},
		{"SH7055", "SH7055 (Renesas SuperH)"},
		{"ST10F", "ST10F (16-bit C16x)"},
		{"C167", "Infineon C167"},
	}
	for _, mr := range mcuRules {
		if bytes.Contains(upper, []byte(mr.pat)) {
			p.MCU = mr.label
			break
		}
	}
	if p.MCU == "" {
		switch p.Familia {
		case "MD1", "MG1":
			p.MCU = "Aurix TC29x / SPC5777"
		case "EDC17", "MED17":
			p.MCU = "Infineon TriCore TC17xx"
		case "EDC16", "MED9":
			p.MCU = "MPC55x/56x (PowerPC)"
		case "ME7", "EDC15":
			p.MCU = "Infineon C167 / ST10"
		case "MJD":
			p.MCU = "MPC55xx (PowerPC)"
		case "MM10JA":
			p.MCU = "MPC5777 (PowerPC)"
		case "Denso SH":
			p.MCU = "Renesas SH705x"
		}
	}

	// 3. HW Number (Bosch 0281/0261, Marelli MJ8DFHW/MM10JAHW, Continental A2C/5WS, Delphi 28xxxxxx)
	if p.HWNumber == "" {
		hwPrefs := []string{
			"MM10JAHW", "MJ8DFHW", "MJ8F3HW", "MJ9DFHW", "MJD8F", "MJD6F",
			"02810", "0261S", "02612", "A2C", "5WS4", "5WY", "282", "283", "284",
		}
		for _, pr := range hwPrefs {
			minL, maxL := 9, 14
			if strings.HasPrefix(pr, "0281") || strings.HasPrefix(pr, "0261") {
				minL, maxL = 10, 10
			} else if strings.HasPrefix(pr, "28") && p.Fabricante != "Delphi" {
				continue
			}
			if tok := findTok(pr, minL, maxL); tok != "" {
				p.HWNumber = tok
				break
			}
		}
	}

	// 4. SW Version / Calibration ID (Bosch 10SW/1037, Marelli SW/MM10JA, Denso 89661/89663)
	if p.Familia == "MM10JA" && p.HWNumber != "" {
		// En Magneti Marelli MM10JA (Alfa Romeo / FCA), el bloque de identificación junto a MM10JAHWxxx
		// almacena [SW_CalID] [SparePN] [MM10JAHWxxx] [Variante] en ASCII con padding de espacios.
		if idx := bytes.Index(upper, []byte(p.HWNumber)); idx >= 0 {
			lo := idx - 96
			if lo < 0 {
				lo = 0
			}
			hi := idx + len(p.HWNumber) + 96
			if hi > len(upper) {
				hi = len(upper)
			}
			// Extraer tokens ASCII antes y después de MM10JAHWxxx
			extractTokens := func(b []byte) []string {
				var out []string
				cur := make([]byte, 0, 24)
				for _, ch := range b {
					if (ch >= '0' && ch <= '9') || (ch >= 'A' && ch <= 'Z') || ch == '_' || ch == '-' {
						cur = append(cur, ch)
					} else {
						if len(cur) >= 5 {
							out = append(out, string(cur))
						}
						cur = cur[:0]
					}
				}
				if len(cur) >= 5 {
					out = append(out, string(cur))
				}
				return out
			}
			for _, tk := range extractTokens(upper[lo:idx]) {
				allDigits := true
				for i := 0; i < len(tk); i++ {
					if tk[i] < '0' || tk[i] > '9' {
						allDigits = false
						break
					}
				}
				if allDigits && len(tk) >= 8 && len(tk) <= 10 && p.SparePN == "" {
					p.SparePN = tk
				} else if !allDigits && len(tk) >= 7 && len(tk) <= 12 && p.SWVersion == "" {
					p.SWVersion = tk
				}
			}
			for _, tk := range extractTokens(upper[idx+len(p.HWNumber) : hi]) {
				if p.Variante == "" && len(tk) >= 4 && len(tk) <= 12 {
					p.Variante = tk
					break
				}
			}
		}
	}
	swPrefs := []string{"10SW", "10375", "10373", "89663-", "89661-", "3044", "9445", "9743", "9754", "2841", "2844"}
	for _, pr := range swPrefs {
		if p.SWVersion != "" {
			break
		}
		if (pr == "3044" || pr == "9445" || pr == "9743" || pr == "9754" || pr == "2841" || pr == "2844") && p.Fabricante != "Magneti Marelli" {
			continue
		}
		if tok := findTok(pr, 8, 12); tok != "" {
			p.SWVersion = tok
			break
		}
	}
	if p.SWVersion == "" && p.SoftwareID != "" && p.SoftwareID != p.HWNumber {
		p.SWVersion = p.SoftwareID
	}
	if p.SoftwareID == "" && p.SWVersion != "" {
		p.SoftwareID = p.SWVersion
	}

	// 5. SW Upgrade / OEM Calibration Part Number (VAG, PSA, FCA/Alfa/Fiat, BMW)
	upgPrefs := []string{
		"04L906", "03L906", "03G906", "06K906", "06J906", "06F906", "06A906", "8K0907", "8V0906", "1K0907", "4G0907",
		"981", "982", "983", "969", "967", "966",
		"552", "518", "519", "520", "505",
	}
	for _, pr := range upgPrefs {
		if (strings.HasPrefix(pr, "98") || strings.HasPrefix(pr, "96")) && p.Fabricante != "Bosch" && p.Fabricante != "Delphi" && p.Fabricante != "Siemens/Continental" {
			continue
		}
		if (strings.HasPrefix(pr, "552") || strings.HasPrefix(pr, "518") || strings.HasPrefix(pr, "519") || strings.HasPrefix(pr, "520") || strings.HasPrefix(pr, "505")) && p.Fabricante != "Magneti Marelli" && p.Fabricante != "Bosch" {
			continue
		}
		minL, maxL := 8, 11
		if len(pr) == 6 {
			minL, maxL = 9, 11
		}
		tok := findTok(pr, minL, maxL)
		if tok != "" && tok != p.HWNumber && tok != p.SWVersion {
			if strings.HasPrefix(pr, "552") || strings.HasPrefix(pr, "518") || strings.HasPrefix(pr, "519") || strings.HasPrefix(pr, "520") || strings.HasPrefix(pr, "505") {
				if p.SparePN == "" {
					p.SparePN = tok
				}
			} else if p.SWUpgrade == "" {
				p.SWUpgrade = tok
			}
		}
	}

	// 6. Descripción de plataforma legible
	if p.Descripcion == "" && p.Familia != "" && p.Familia != "Desconocida" {
		fuelTxt := "ECU"
		if p.Combustible == "DSL" {
			fuelTxt = "Diesel CR"
		} else if p.Combustible == "GAS" {
			fuelTxt = "Gasoline Injection"
		}
		endTxt := "LoHi"
		if p.BigEndian {
			endTxt = "HiLo"
		}
		if p.MCU != "" {
			p.Descripcion = fmt.Sprintf("%s · %s · %s", fuelTxt, p.MCU, endTxt)
		} else {
			p.Descripcion = fmt.Sprintf("%s · %s", fuelTxt, endTxt)
		}
	}

	// 7. VIN (17 caracteres alfanuméricos ISO 3779 sin I/O/Q con WMI común)
	p.VIN = extraerVINBinario(upper)
}

func extraerVINBinario(upper []byte) string {
	wmis := []string{"WVW", "WAU", "WBA", "WBS", "WDB", "WDD", "W1K", "WP0", "ZAR", "ZFA", "ZFF", "VF1", "VF3", "VF7", "VR3", "VSS", "TMB", "WF0", "W0L", "YS3", "YV1", "SAL", "SAJ", "JT", "1FA", "1G1", "2G1", "3VW", "KMH", "KNA"}
	for _, wmi := range wmis {
		pb := []byte(wmi)
		start := 0
		for start+17 <= len(upper) {
			rel := bytes.Index(upper[start:], pb)
			if rel < 0 {
				break
			}
			idx := start + rel
			if idx+17 > len(upper) {
				break
			}
			if idx > 0 {
				prev := upper[idx-1]
				if (prev >= '0' && prev <= '9') || (prev >= 'A' && prev <= 'Z') {
					start = idx + 1
					continue
				}
			}
			cand := upper[idx : idx+17]
			valid := true
			digits := 0
			for pos, b := range cand {
				if b == 'I' || b == 'O' || b == 'Q' {
					valid = false
					break
				}
				if b >= '0' && b <= '9' {
					digits++
				} else if b < 'A' || b > 'Z' {
					valid = false
					break
				}
				// Los últimos 4 caracteres de un VIN real casi siempre son dígitos (secuencia de chasis)
				if pos >= 13 && (b < '0' || b > '9') {
					valid = false
					break
				}
			}
			if valid && digits >= 6 {
				if idx+17 < len(upper) {
					nxt := upper[idx+17]
					if (nxt >= '0' && nxt <= '9') || (nxt >= 'A' && nxt <= 'Z') {
						start = idx + 1
						continue
					}
				}
				return string(cand)
			}
			start = idx + 1
		}
	}
	return ""
}

// asciiToUpperBytes convierte solo ASCII 'a'..'z' -> 'A'..'Z' en un solo pase sin decode UTF-8.
func asciiToUpperBytes(src []byte) []byte {
	out := make([]byte, len(src))
	for i, b := range src {
		if b >= 'a' && b <= 'z' {
			out[i] = b - 32
		} else {
			out[i] = b
		}
	}
	return out
}
