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
// junto con sus factores físicos característicos.
type PerfilECU struct {
	Fabricante      string
	Familia         string
	Combustible     string // "GAS", "DSL" o ""
	BigEndian       bool   // true = HiLo (Motorola/PPC/SH), false = LoHi (TriCore/C167/x86)
	SoftwareID      string
	Confianza       int // 0..100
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
			return construirPerfil(dr.Fabricante, dr.Familia, dr.Combustible, dr.BigEndian, swID, conf)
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
		// Bosch Diésel
		{func() bool { return has("EDC17") || has("MD1C") }, "Bosch", "EDC17", "DSL", false, 95},
		{func() bool { return has("EDC16") }, "Bosch", "EDC16", "DSL", true, 95},
		{func() bool { return has("EDC15") || has("MSA15") }, "Bosch", "EDC15", "DSL", false, 92},
		// Bosch Gasolina
		{func() bool { return has("MED17") || has("ME17.") || has("MEVD17") || has("MG1C") }, "Bosch", "MED17", "GAS", false, 95},
		{func() bool { return has("MED9") || has("ME9.") }, "Bosch", "MED9", "GAS", true, 92},
		{func() bool { return has("ME7.") || has("ME75") || has("ME71") || has("ME78") }, "Bosch", "ME7", "GAS", false, 90},
		// Siemens / Continental
		{func() bool { return has("PCR2.1") || has("PCR21") }, "Continental", "PCR2.1", "DSL", false, 94},
		{func() bool { return has("SIMOS18") || has("SIMOS12") || has("SIMOS8") || has("SIMOS7") || has("SIMOS") }, "Siemens/Continental", "Simos", "GAS", false, 90},
		{func() bool { return has("SID80") || has("SID20") || has("SID30") || has("SID31") }, "Siemens/Continental", "SID", "DSL", true, 90},
		{func() bool { return has("MS41") || has("MS42") || has("MS43") || has("MS45") || has("MSS54") }, "Siemens", "MS4x", "GAS", false, 88},
		// Delphi
		{func() bool { return has("DCM6.") || has("DCM3.") || has("DCM37") || has("DCM35") }, "Delphi", "DCM", "DSL", false, 92},
		{func() bool { return has("MT80") || has("MT86") || has("DELPHI") }, "Delphi", "MT/Delphi", "GAS", false, 80},
		// Magneti Marelli
		{func() bool { return has("MJD6") || has("MJD8") || has("MJD9") }, "Magneti Marelli", "MJD", "DSL", true, 92},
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
			return p
		}
	}

	p := perfilGenerico()
	p.SoftwareID = swID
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
	case strings.HasPrefix(fam, "EDC"):
		// Bosch EDC15 / EDC16 / EDC17 (Diésel Common Rail / TDI)
		p.FactoresRPM = []EscalaFactor{{1.0, 0, "RPM"}, {0.5, 0, "RPM"}}
		p.FactoresIQ = []EscalaFactor{{0.01, 0, "mg/str"}, {0.1, 0, "mg/str"}, {1.0, 0, "mg/str"}}
		p.FactoresPresion = []EscalaFactor{{1.0, 0, "mbar"}, {0.1, 0, "kPa"}, {0.01, 0, "bar"}}
		p.FactoresRail = []EscalaFactor{{0.1, 0, "bar"}, {1.0, 0, "bar"}}
		p.FactoresTorque = []EscalaFactor{{0.1, 0, "Nm"}, {1.0, 0, "Nm"}}
		p.FactoresAvance = []EscalaFactor{{0.0234375, 0, "°"}, {0.01, 0, "°"}}
		p.FactoresTemp = []EscalaFactor{{0.1, -273.1, "°C"}, {1.0, -40, "°C"}}
	case strings.HasPrefix(fam, "ME") || fam == "Motronic (ME/MED)":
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

// extraerSoftwareID busca códigos OEM comunes (Bosch 0281/0261/1037 de 10 chars, Toyota 89661-xxxxx).
func extraerSoftwareID(raw []byte) string {
	type pat struct {
		pref   string
		maxLen int
	}
	patrones := []pat{
		{"02810", 10}, {"02612", 10}, {"0261S", 10}, {"10373", 10}, {"10375", 10}, {"89661-", 11},
	}
	for _, pt := range patrones {
		idx := bytes.Index(raw, []byte(pt.pref))
		if idx < 0 {
			continue
		}
		end := idx
		for end < len(raw) && end-idx < pt.maxLen {
			b := raw[end]
			if (b >= '0' && b <= '9') || (b >= 'A' && b <= 'Z') || b == '-' {
				end++
			} else {
				break
			}
		}
		if end-idx >= 8 {
			return string(raw[idx:end])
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
