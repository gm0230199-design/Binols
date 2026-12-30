// Clean-Room 100% Offline ECU DTC Manager Engine for Binols 7.2.2.
// Supports Path A (A2L/DAMOS DFES_DTCX <-> DFC_CtlMsk / DFC_DisblMsk / ErrCls linkage)
// and Path B (raw binary deterministic SAE J2012 P/C/B/U code table + parallel switch vector
// scanner for Bosch ME7.1/7.5, EDC15, EDC16, MED9, EDC17/MED17).
// Zero external dependencies, zero cloud/server calls.
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package binols

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math/bits"
	"sort"
	"strings"
)

// DTCSwitchMode describe cómo se activa/desactiva una entrada DTC en la ROM.
type DTCSwitchMode string

const (
	DTCSwitchClassByte DTCSwitchMode = "ClassByte" // Byte de clase/interruptor paralelo (0 = OFF)
	DTCSwitchMaskBit   DTCSwitchMode = "MaskBit"   // Máscara de bit (p.ej. DFC_DisblMsk)
	DTCSwitchCodeZero  DTCSwitchMode = "CodeZero"  // Puesta a 0x0000 del código DTC directo
)

// DTCEntry representa un código de avería (DTC) localizado en la ROM.
type DTCEntry struct {
	Index             int           `json:"index"`
	Code              string        `json:"code"`              // Código SAE J2012 (ej. P0401)
	ManufacturerCode  uint16        `json:"manufacturer_code"` // Código crudo 16-bit
	Description       string        `json:"description"`       // Descripción offline SAE J2012
	Family            string        `json:"family"`            // Familia ECU detectada
	Source            string        `json:"source"`            // "A2L" o "Structural"
	SwitchMode        DTCSwitchMode `json:"switch_mode"`
	CodeAddr          uint64        `json:"code_addr"`
	SwitchAddr        uint64        `json:"switch_addr"`
	BigEndian         bool          `json:"big_endian"`
	OrigCode          uint16        `json:"orig_code"`
	OrigSwitchByte    byte          `json:"orig_switch_byte"`
	CurrentSwitchByte byte          `json:"current_switch_byte"`
	Active            bool          `json:"active"`
	Modified          bool          `json:"modified"`
}

// DTCTable contiene el resultado completo del análisis DTC sobre una ROM.
type DTCTable struct {
	Family        string     `json:"family"`
	Source        string     `json:"source"`
	CodeTableAddr uint64     `json:"code_table_addr"`
	SwitchTblAddr uint64     `json:"switch_table_addr"`
	BigEndian     bool       `json:"big_endian"`
	Entries       []DTCEntry `json:"entries"`
	Notes         []string   `json:"notes,omitempty"`
}

// DTCSummary resume los contadores del gestor DTC.
type DTCSummary struct {
	Total       int
	Active      int
	Disabled    int
	Modified    int
}

// FormatearCodigoSAEJ2012 convierte un valor crudo de 16 bits al formato estándar SAE J2012
// (P0000..P3FFF, C0000..C3FFF, B0000..B3FFF, U0000..U3FFF).
func FormatearCodigoSAEJ2012(raw uint16) string {
	if raw == 0 || raw == 0xFFFF {
		return ""
	}
	prefixes := [4]byte{'P', 'C', 'B', 'U'}
	p := prefixes[(raw>>14)&0x03]
	d1 := (raw >> 12) & 0x03
	d2 := (raw >> 8) & 0x0F
	d3 := (raw >> 4) & 0x0F
	d4 := raw & 0x0F
	return fmt.Sprintf("%c%X%X%X%X", p, d1, d2, d3, d4)
}

// EsCodigoSAEJ2012Valido comprueba si un uint16 corresponde a un código DTC OBD/fabricante
// realista (dígitos BCD para códigos genéricos P0/P2/U0/C0/B0 y rango válido para P1/P3).
func EsCodigoSAEJ2012Valido(raw uint16) bool {
	if raw == 0 || raw == 0xFFFF {
		return false
	}
	prefix := (raw >> 14) & 0x03
	d1 := (raw >> 12) & 0x03
	d2 := (raw >> 8) & 0x0F
	d3 := (raw >> 4) & 0x0F
	d4 := raw & 0x0F
	// Evitar patrones triviales como 0x0001 o 0x1111 repetitivos en tablas vacías
	if d2 > 9 && (d1 == 0 || prefix != 0) {
		// Los códigos P0xxx/C0xxx/B0xxx/U0xxx son estrictamente decimales (0-9) en los primeros 3 dígitos
		if d1 == 0 {
			return false
		}
	}
	if d1 == 0 {
		if d2 > 9 || d3 > 9 || d4 > 9 {
			return false
		}
		if d2 == 0 && d3 == 0 && d4 == 0 {
			return false
		}
		return true
	}
	// P2xxx / P3xxx / P1xxx permiten hex en el último dígito en fabricantes VAG/BMW (ej. P20EE, P246E)
	if prefix == 0 && (d1 == 1 || d1 == 2 || d1 == 3) {
		if d2 > 9 {
			return false
		}
		if d3 > 0x0E && d4 > 0x0E {
			return false
		}
		return true
	}
	// U0xxx / U1xxx / C0xxx / B0xxx
	if d1 <= 1 && d2 <= 4 && d3 <= 9 && d4 <= 9 {
		return true
	}
	return false
}

// catalogoDTCDescriptions contiene descripciones estándar offline SAE J2012 de alta frecuencia.
var catalogoDTCDescriptions = map[string]string{
	"P0010": "Camshaft Position Actuator A Circuit (Bank 1)",
	"P0011": "Camshaft Position A Timing Over-Advanced (Bank 1)",
	"P0016": "Crankshaft / Camshaft Position Correlation (Bank 1 Sensor A)",
	"P0030": "HO2S Heater Control Circuit (Bank 1 Sensor 1)",
	"P0036": "HO2S Heater Control Circuit (Bank 1 Sensor 2)",
	"P0068": "MAP/MAF - Throttle Position Correlation",
	"P0087": "Fuel Rail / System Pressure Too Low",
	"P0088": "Fuel Rail / System Pressure Too High",
	"P0089": "Fuel Pressure Regulator 1 Performance",
	"P0090": "Fuel Pressure Regulator 1 Control Circuit",
	"P0100": "Mass or Volume Air Flow A Circuit",
	"P0101": "Mass or Volume Air Flow A Circuit Range/Performance",
	"P0102": "Mass or Volume Air Flow A Circuit Low",
	"P0103": "Mass or Volume Air Flow A Circuit High",
	"P0105": "Manifold Absolute Pressure / Barometric Pressure Circuit",
	"P0106": "MAP / BARO Circuit Range/Performance",
	"P0107": "MAP / BARO Circuit Low Input",
	"P0108": "MAP / BARO Circuit High Input",
	"P0110": "Intake Air Temperature Sensor 1 Circuit",
	"P0112": "Intake Air Temperature Sensor 1 Circuit Low",
	"P0113": "Intake Air Temperature Sensor 1 Circuit High",
	"P0115": "Engine Coolant Temperature Sensor 1 Circuit",
	"P0117": "Engine Coolant Temperature Sensor 1 Circuit Low",
	"P0118": "Engine Coolant Temperature Sensor 1 Circuit High",
	"P0120": "Throttle / Pedal Position Sensor A Circuit",
	"P0121": "Throttle / Pedal Position Sensor A Range/Performance",
	"P0122": "Throttle / Pedal Position Sensor A Low",
	"P0123": "Throttle / Pedal Position Sensor A High",
	"P0130": "O2 Sensor Circuit (Bank 1 Sensor 1)",
	"P0131": "O2 Sensor Circuit Low Voltage (Bank 1 Sensor 1)",
	"P0132": "O2 Sensor Circuit High Voltage (Bank 1 Sensor 1)",
	"P0133": "O2 Sensor Circuit Slow Response (Bank 1 Sensor 1)",
	"P0135": "O2 Sensor Heater Circuit (Bank 1 Sensor 1)",
	"P0136": "O2 Sensor Circuit (Bank 1 Sensor 2)",
	"P0137": "O2 Sensor Circuit Low Voltage (Bank 1 Sensor 2)",
	"P0138": "O2 Sensor Circuit High Voltage (Bank 1 Sensor 2)",
	"P0140": "O2 Sensor Circuit No Activity Detected (Bank 1 Sensor 2)",
	"P0141": "O2 Sensor Heater Circuit (Bank 1 Sensor 2)",
	"P0171": "System Too Lean (Bank 1)",
	"P0172": "System Too Rich (Bank 1)",
	"P0174": "System Too Lean (Bank 2)",
	"P0175": "System Too Rich (Bank 2)",
	"P0190": "Fuel Rail Pressure Sensor A Circuit",
	"P0191": "Fuel Rail Pressure Sensor A Circuit Range/Performance",
	"P0192": "Fuel Rail Pressure Sensor A Circuit Low",
	"P0193": "Fuel Rail Pressure Sensor A Circuit High",
	"P0201": "Injector Circuit / Open - Cylinder 1",
	"P0202": "Injector Circuit / Open - Cylinder 2",
	"P0203": "Injector Circuit / Open - Cylinder 3",
	"P0204": "Injector Circuit / Open - Cylinder 4",
	"P0205": "Injector Circuit / Open - Cylinder 5",
	"P0206": "Injector Circuit / Open - Cylinder 6",
	"P0234": "Turbocharger / Supercharger Overboost Condition",
	"P0235": "Turbocharger Boost Sensor A Circuit",
	"P0236": "Turbocharger Boost Sensor A Range/Performance",
	"P0237": "Turbocharger Boost Sensor A Circuit Low",
	"P0238": "Turbocharger Boost Sensor A Circuit High",
	"P0243": "Turbocharger Wastegate Solenoid A",
	"P0244": "Turbocharger Wastegate Solenoid A Range/Performance",
	"P0299": "Turbocharger / Supercharger Underboost",
	"P0300": "Random / Multiple Cylinder Misfire Detected",
	"P0301": "Cylinder 1 Misfire Detected",
	"P0302": "Cylinder 2 Misfire Detected",
	"P0303": "Cylinder 3 Misfire Detected",
	"P0304": "Cylinder 4 Misfire Detected",
	"P0321": "Ignition / Distributor Engine Speed Input Circuit Range",
	"P0322": "Ignition / Distributor Engine Speed Input No Signal",
	"P0325": "Knock Sensor 1 Circuit (Bank 1)",
	"P0327": "Knock Sensor 1 Circuit Low (Bank 1)",
	"P0328": "Knock Sensor 1 Circuit High (Bank 1)",
	"P0335": "Crankshaft Position Sensor A Circuit",
	"P0340": "Camshaft Position Sensor A Circuit (Bank 1)",
	"P0380": "Glow Plug / Heater Circuit A",
	"P0400": "Exhaust Gas Recirculation Flow",
	"P0401": "Exhaust Gas Recirculation Flow Insufficient Detected",
	"P0402": "Exhaust Gas Recirculation Flow Excessive Detected",
	"P0403": "Exhaust Gas Recirculation Control Circuit",
	"P0404": "Exhaust Gas Recirculation Control Circuit Range/Performance",
	"P0405": "EGR Sensor A Circuit Low",
	"P0406": "EGR Sensor A Circuit High",
	"P0409": "EGR Sensor A Circuit",
	"P0410": "Secondary Air Injection System",
	"P0411": "Secondary Air Injection System Incorrect Flow",
	"P0412": "Secondary Air Injection System Switching Valve A Circuit",
	"P0418": "Secondary Air Injection System Relay A Circuit",
	"P0420": "Catalyst System Efficiency Below Threshold (Bank 1)",
	"P0421": "Warm Up Catalyst Efficiency Below Threshold (Bank 1)",
	"P0430": "Catalyst System Efficiency Below Threshold (Bank 2)",
	"P0440": "EVAP Emission Control System Malfunction",
	"P0441": "EVAP Emission System Incorrect Purge Flow",
	"P0442": "EVAP Emission System Leak Detected (Small)",
	"P0443": "EVAP Purge Control Valve Circuit",
	"P0444": "EVAP Purge Control Valve Circuit Open",
	"P0445": "EVAP Purge Control Valve Circuit Shorted",
	"P0455": "EVAP Emission System Leak Detected (Gross Leak)",
	"P0456": "EVAP Emission System Leak Detected (Very Small Leak)",
	"P0470": "Exhaust Pressure Sensor A",
	"P0471": "Exhaust Pressure Sensor A Range/Performance",
	"P0472": "Exhaust Pressure Sensor A Low",
	"P0473": "Exhaust Pressure Sensor A High",
	"P0480": "Fan 1 Control Circuit",
	"P0489": "EGR Control Circuit Low",
	"P0490": "EGR Control Circuit High",
	"P0491": "Secondary Air Injection System Insufficient Flow (Bank 1)",
	"P0492": "Secondary Air Injection System Insufficient Flow (Bank 2)",
	"P0500": "Vehicle Speed Sensor A",
	"P0501": "Vehicle Speed Sensor A Range/Performance",
	"P0506": "Idle Air Control System RPM Lower Than Expected",
	"P0507": "Idle Air Control System RPM Higher Than Expected",
	"P0513": "Incorrect Immobilizer Key",
	"P0562": "System Voltage Low",
	"P0563": "System Voltage High",
	"P0601": "Internal Control Module Memory Check Sum Error",
	"P0604": "Internal Control Module RAM Error",
	"P0605": "Internal Control Module ROM Error",
	"P0606": "ECM / PCM Processor Fault",
	"P061A": "Internal Control Module Torque Performance",
	"P0638": "Throttle Actuator Control Range/Performance (Bank 1)",
	"P0670": "Glow Plug Module Control Circuit",
	"P0671": "Cylinder 1 Glow Plug Circuit",
	"P0672": "Cylinder 2 Glow Plug Circuit",
	"P0673": "Cylinder 3 Glow Plug Circuit",
	"P0674": "Cylinder 4 Glow Plug Circuit",
	"P1570": "Engine Control Module Disabled (Immobilizer Active)",
	"P1612": "Immobilizer / Engine Control Module Coding Error",
	"P2002": "Diesel Particulate Filter Efficiency Below Threshold (Bank 1)",
	"P2004": "Intake Manifold Runner Control Stuck Open (Bank 1)",
	"P2005": "Intake Manifold Runner Control Stuck Open (Bank 2)",
	"P2006": "Intake Manifold Runner Control Stuck Closed (Bank 1)",
	"P2008": "Intake Manifold Runner Control Circuit / Open (Bank 1)",
	"P2015": "Intake Manifold Runner Position Sensor Range/Performance (Bank 1)",
	"P203B": "Reductant Level Sensor A Circuit Range/Performance",
	"P2047": "Reductant Injector Circuit / Open (Bank 1 Unit 1)",
	"P204F": "Reductant System Performance (Bank 1)",
	"P207F": "Reductant Quality Performance",
	"P20E8": "Reductant Pressure Too Low",
	"P20EE": "SCR NOx Catalyst Efficiency Below Threshold (Bank 1)",
	"P2100": "Throttle Actuator Control Motor Circuit / Open",
	"P2101": "Throttle Actuator Control Motor Circuit Range/Performance",
	"P2102": "Throttle Actuator Control Motor Circuit Low",
	"P2103": "Throttle Actuator Control Motor Circuit High",
	"P2111": "Throttle Actuator Control System Stuck Open",
	"P2112": "Throttle Actuator Control System Stuck Closed",
	"P2187": "System Too Lean at Idle (Bank 1)",
	"P2188": "System Too Rich at Idle (Bank 1)",
	"P2196": "O2 Sensor Signal Biased/Stuck Rich (Bank 1 Sensor 1)",
	"P2200": "NOx Sensor Circuit (Bank 1 Sensor 1)",
	"P2201": "NOx Sensor Circuit Range/Performance (Bank 1 Sensor 1)",
	"P2263": "Turbocharger / Supercharger Boost System Performance",
	"P2270": "O2 Sensor Signal Biased/Stuck Lean (Bank 1 Sensor 2)",
	"P2271": "O2 Sensor Signal Biased/Stuck Rich (Bank 1 Sensor 2)",
	"P2293": "Fuel Pressure Regulator 2 Performance",
	"P229E": "NOx Sensor Circuit (Bank 1 Sensor 2)",
	"P229F": "NOx Sensor Circuit Range/Performance (Bank 1 Sensor 2)",
	"P242F": "Diesel Particulate Filter Restriction - Ash Accumulation",
	"P244A": "Diesel Particulate Filter Differential Pressure Too Low",
	"P244B": "Diesel Particulate Filter Differential Pressure Too High",
	"P2452": "Diesel Particulate Filter Pressure Sensor A Circuit",
	"P2453": "Diesel Particulate Filter Pressure Sensor A Range/Performance",
	"P2454": "Diesel Particulate Filter Pressure Sensor A Circuit Low",
	"P2455": "Diesel Particulate Filter Pressure Sensor A Circuit High",
	"P2458": "Diesel Particulate Filter Regeneration Duration",
	"P2459": "Diesel Particulate Filter Regeneration Frequency",
	"P2463": "Diesel Particulate Filter Restriction - Soot Accumulation",
	"P246C": "Diesel Particulate Filter Restriction - Forced Limited Power",
	"P2563": "Turbocharger Boost Control Position Sensor A Range/Performance",
	"U0001": "High Speed CAN Communication Bus",
	"U0100": "Lost Communication With ECM/PCM A",
	"U0101": "Lost Communication With TCM",
	"U0121": "Lost Communication With ABS Control Module",
	"U0155": "Lost Communication With Instrument Panel Cluster",
}

// DescripcionDTC devuelve la descripción offline de un código SAE J2012.
func DescripcionDTC(code string) string {
	c := strings.ToUpper(strings.TrimSpace(code))
	if d, ok := catalogoDTCDescriptions[c]; ok {
		return d
	}
	if len(c) == 5 {
		switch c[0] {
		case 'P':
			if c[1] == '0' || c[1] == '2' {
				return "SAE Powertrain Diagnostic Trouble Code"
			}
			return "Manufacturer Specific Powertrain DTC"
		case 'C':
			return "Chassis Diagnostic Trouble Code"
		case 'B':
			return "Body Diagnostic Trouble Code"
		case 'U':
			return "Network / CAN Communication DTC"
		}
	}
	return "ECU Diagnostic Trouble Code"
}

// inferirFamiliaYTamanoDTC deduce la familia ECU y el endianness preferido a partir del volcado.
func inferirFamiliaYTamanoDTC(buf []byte) (family string, bigEndian bool) {
	if bytes.Contains(buf, []byte("EDC17")) || bytes.Contains(buf, []byte("MED17")) || bytes.Contains(buf, []byte("MEV17")) || bytes.Contains(buf, []byte("TC17")) {
		return "Bosch EDC17/MED17", false
	}
	if bytes.Contains(buf, []byte("EDC16")) || bytes.Contains(buf, []byte("MED9")) || bytes.Contains(buf, []byte("ME9")) {
		return "Bosch EDC16/MED9", true
	}
	if bytes.Contains(buf, []byte("ME7.")) || bytes.Contains(buf, []byte("ME75")) || bytes.Contains(buf, []byte("ME71")) {
		return "Bosch ME7.1/ME7.5", false
	}
	if bytes.Contains(buf, []byte("EDC15")) {
		return "Bosch EDC15", false
	}
	if bytes.Contains(buf, []byte("PCR2.1")) || bytes.Contains(buf, []byte("SIMOS")) || bytes.Contains(buf, []byte("SID")) {
		return "Continental/Siemens", false
	}
	return "Generic ECU", false
}

// DetectarDTCsDesdeA2L (Vía A) vincula tablas DFES_DTC* / DTC* del A2L con tablas paralelas
// DFC_CtlMsk* / DFC_DisblMsk* / ErrCls* y construye una DTCTable editable.
func DetectarDTCsDesdeA2L(img *MemoryImage, origBytes []byte, ecu *Ecu) *DTCTable {
	if img == nil || ecu == nil || len(ecu.Caracteristicas) == 0 {
		return nil
	}
	var base uint64
	if len(img.Segmentos) > 0 {
		base = img.Segmentos[0].Inicio
	}
	var codeChar, switchChar *Characteristic
	for i := range ecu.Caracteristicas {
		c := &ecu.Caracteristicas[i]
		if c.Address == nil {
			continue
		}
		up := strings.ToUpper(c.Nombre)
		if codeChar == nil && (strings.Contains(up, "DFES_DTC") || strings.Contains(up, "DTC_OBD") || strings.Contains(up, "DTC_CODE") || strings.HasPrefix(up, "CLADT") || up == "DTC_TABLE") {
			if c.Format == FormatUWord || c.Format == FormatSWord || c.Format == FormatULong {
				codeChar = c
			}
		}
		if switchChar == nil && (strings.Contains(up, "DFC_CTLMSK") || strings.Contains(up, "DFC_DISBLMSK") || strings.Contains(up, "DFES_CLS") || strings.Contains(up, "ERRCLS") || strings.Contains(up, "DTC_SWITCH") || strings.Contains(up, "DTC_CLASS")) {
			switchChar = c
		}
	}
	if codeChar == nil {
		return nil
	}
	codeAddr, ok := ecu.ResolverDireccion(img, *codeChar.Address)
	if !ok {
		codeAddr = *codeChar.Address
	}
	count := 1
	for _, d := range codeChar.Dims {
		if d > 0 {
			count *= d
		}
	}
	if count < 4 || count > 2048 {
		return nil
	}
	codeStride := uint64(2)
	if codeChar.Format == FormatULong || codeChar.Format == FormatSLong {
		codeStride = 4
	}
	be := !strings.EqualFold(codeChar.ByteOrder, "MSB_FIRST")
	hasSwitch := false
	var swAddr uint64
	swStride := uint64(1)
	swMode := DTCSwitchCodeZero
	if switchChar != nil && switchChar.Address != nil {
		if a, ok2 := ecu.ResolverDireccion(img, *switchChar.Address); ok2 {
			swAddr = a
		} else {
			swAddr = *switchChar.Address
		}
		hasSwitch = true
		swMode = DTCSwitchClassByte
		if strings.Contains(strings.ToUpper(switchChar.Nombre), "DISBL") || strings.Contains(strings.ToUpper(switchChar.Nombre), "MSK") {
			swMode = DTCSwitchMaskBit
		}
		if switchChar.Format == FormatUWord || switchChar.Format == FormatSWord {
			swStride = 2
		}
	}

	fam, _ := inferirFamiliaYTamanoDTC(img.ABin())
	tbl := &DTCTable{
		Family:        fam,
		Source:        "A2L",
		CodeTableAddr: codeAddr,
		SwitchTblAddr: swAddr,
		BigEndian:     be,
	}

	for i := 0; i < count; i++ {
		ca := codeAddr + uint64(i)*codeStride
		raw, err := img.Read(ca, int(codeStride))
		if err != nil || len(raw) < 2 {
			break
		}
		var codeVal uint16
		if be {
			codeVal = binary.BigEndian.Uint16(raw[len(raw)-2:])
		} else {
			codeVal = binary.LittleEndian.Uint16(raw[:2])
		}
		origCode := codeVal
		if len(origBytes) > 0 && ca >= base && int(ca-base+codeStride) <= len(origBytes) {
			ob := origBytes[ca-base : ca-base+codeStride]
			if be {
				origCode = binary.BigEndian.Uint16(ob[len(ob)-2:])
			} else {
				origCode = binary.LittleEndian.Uint16(ob[:2])
			}
		}
		displayVal := codeVal
		if displayVal == 0 && origCode != 0 {
			displayVal = origCode
		}
		if !EsCodigoSAEJ2012Valido(displayVal) {
			continue
		}
		var sa uint64
		var curSw, origSw byte
		active := codeVal != 0
		modified := codeVal != origCode
		if hasSwitch {
			sa = swAddr + uint64(i)*swStride
			if sb, err2 := img.Read(sa, 1); err2 == nil && len(sb) == 1 {
				curSw = sb[0]
				origSw = curSw
				if len(origBytes) > 0 && sa >= base && int(sa-base) < len(origBytes) {
					origSw = origBytes[sa-base]
				}
				if swMode == DTCSwitchMaskBit {
					// En máscaras de desactivación (DisblMsk), bit0=1 indica desactivado; en CtlMsk, 0=desactivado
					if strings.Contains(strings.ToUpper(switchChar.Nombre), "DISBL") {
						active = (curSw & 0x01) == 0
					} else {
						active = curSw != 0
					}
				} else {
					active = curSw != 0
				}
				modified = curSw != origSw
			}
		}
		codeStr := FormatearCodigoSAEJ2012(displayVal)
		tbl.Entries = append(tbl.Entries, DTCEntry{
			Index:             len(tbl.Entries),
			Code:              codeStr,
			ManufacturerCode:  displayVal,
			Description:       DescripcionDTC(codeStr),
			Family:            fam,
			Source:            "A2L",
			SwitchMode:        swMode,
			CodeAddr:          ca,
			SwitchAddr:        sa,
			BigEndian:         be,
			OrigCode:          origCode,
			OrigSwitchByte:    origSw,
			CurrentSwitchByte: curSw,
			Active:            active,
			Modified:          modified,
		})
	}
	if len(tbl.Entries) == 0 {
		return nil
	}
	return tbl
}

// DetectarDTCsEstructurales (Vía B) escanea la imagen binaria cruda sin A2L en busca de
// tablas contiguas de códigos SAE J2012 (16-bit LE/BE) y empareja su tabla paralela
// de clases de error / interruptores (0 = OFF).
func DetectarDTCsEstructurales(img *MemoryImage, origBytes []byte) *DTCTable {
	if img == nil || img.TotalBytes() < 64 {
		return nil
	}
	var base uint64
	if len(img.Segmentos) > 0 {
		base = img.Segmentos[0].Inicio
	}
	buf := img.ABin()
	ref := buf
	if len(origBytes) == len(buf) {
		ref = origBytes
	}
	fam, prefBE := inferirFamiliaYTamanoDTC(ref)

	type candidateTbl struct {
		off       int
		count     int
		valid     int
		unique    int
		be        bool
		score     int
	}

	seenGen := make([]uint32, 65536)
	var gen uint32
	scanEndian := func(be bool) candidateTbl {
		var best candidateTbl
		n := len(ref)
		for off := 0; off+16 <= n; off += 2 {
			w0 := readU16At(ref, off, be)
			if !EsCodigoSAEJ2012Valido(w0) {
				continue
			}
			// Expandir mientras el bloque mantenga alta densidad de códigos SAE J2012 válidos
			gen++
			if gen == 0 {
				clear(seenGen)
				gen = 1
			}
			cnt, valCnt, zeroCnt, badRun, uniqCnt := 0, 0, 0, 0, 0
			p0Cnt := 0
			for p := off; p+2 <= n && cnt < 1024; p += 2 {
				w := readU16At(ref, p, be)
				if EsCodigoSAEJ2012Valido(w) {
					valCnt++
					badRun = 0
					if seenGen[w] != gen {
						seenGen[w] = gen
						uniqCnt++
					}
					if (w >> 12) == 0 { // P0xxx
						p0Cnt++
					}
				} else if w == 0 {
					zeroCnt++
					badRun++
					if badRun > 4 {
						break
					}
				} else {
					badRun++
					if badRun > 2 {
						break
					}
				}
				cnt++
			}
			// Recortar cola inválida
			for cnt > 0 {
				w := readU16At(ref, off+(cnt-1)*2, be)
				if EsCodigoSAEJ2012Valido(w) {
					break
				}
				cnt--
			}
			if valCnt < 8 || uniqCnt < 6 {
				if cnt > 2 {
					off += (cnt - 1) * 2
				}
				continue
			}
			ratio := float64(valCnt) / float64(cnt)
			if ratio < 0.72 {
				if cnt > 2 {
					off += (cnt - 1) * 2
				}
				continue
			}
			score := valCnt*10 + uniqCnt*12 + p0Cnt*8
			if be == prefBE {
				score += 25
			}
			if score > best.score {
				best = candidateTbl{
					off:    off,
					count:  cnt,
					valid:  valCnt,
					unique: uniqCnt,
					be:     be,
					score:  score,
				}
			}
			if cnt > 2 {
				off += (cnt - 1) * 2
			}
		}
		return best
	}

	cLE := scanEndian(false)
	cBE := scanEndian(true)
	best := cLE
	if cBE.score > cLE.score {
		best = cBE
	}
	if best.valid < 8 {
		return nil
	}

	// Buscar vector paralelo de clases de fallo / switches (longitud == best.count, bytes en 0x00..0x1F)
	// en una ventana de ±32 KiB alrededor de la tabla de códigos (típico en Bosch ME7/EDC15/EDC16/EDC17).
	swOff := localizarTablaSwitchesDTC(ref, best.off, best.count)
	swMode := DTCSwitchCodeZero
	var swAddr uint64
	if swOff >= 0 {
		swMode = DTCSwitchClassByte
		swAddr = base + uint64(swOff)
	}

	tbl := &DTCTable{
		Family:        fam,
		Source:        "Structural",
		CodeTableAddr: base + uint64(best.off),
		SwitchTblAddr: swAddr,
		BigEndian:     best.be,
	}

	for i := 0; i < best.count; i++ {
		co := best.off + i*2
		origCode := readU16At(ref, co, best.be)
		curCode := readU16At(buf, co, best.be)
		dispCode := curCode
		if dispCode == 0 {
			dispCode = origCode
		}
		if !EsCodigoSAEJ2012Valido(dispCode) {
			continue
		}
		var sa uint64
		var origSw, curSw byte
		active := curCode != 0
		modified := curCode != origCode
		if swOff >= 0 && swOff+i < len(buf) {
			sa = base + uint64(swOff+i)
			origSw = ref[swOff+i]
			curSw = buf[swOff+i]
			active = curSw != 0
			modified = curSw != origSw
		}
		codeStr := FormatearCodigoSAEJ2012(dispCode)
		tbl.Entries = append(tbl.Entries, DTCEntry{
			Index:             len(tbl.Entries),
			Code:              codeStr,
			ManufacturerCode:  dispCode,
			Description:       DescripcionDTC(codeStr),
			Family:            fam,
			Source:            "Structural",
			SwitchMode:        swMode,
			CodeAddr:          base + uint64(co),
			SwitchAddr:        sa,
			BigEndian:         best.be,
			OrigCode:          origCode,
			OrigSwitchByte:    origSw,
			CurrentSwitchByte: curSw,
			Active:            active,
			Modified:          modified,
		})
	}
	if len(tbl.Entries) == 0 {
		return nil
	}
	return tbl
}

func readU16At(b []byte, off int, be bool) uint16 {
	if off < 0 || off+2 > len(b) {
		return 0
	}
	if be {
		return binary.BigEndian.Uint16(b[off : off+2])
	}
	return binary.LittleEndian.Uint16(b[off : off+2])
}

func localizarTablaSwitchesDTC(buf []byte, codeOff, count int) int {
	if count < 8 {
		return -1
	}
	codeEnd := codeOff + count*2
	minOff := codeOff - 0x8000
	if minOff < 0 {
		minOff = 0
	}
	maxOff := codeEnd + 0x8000
	if maxOff+count > len(buf) {
		maxOff = len(buf) - count
	}

	bestOff := -1
	bestScore := -1
	// Primero probar inmediatamente después de la tabla de códigos (alineado a 4 o 16 bytes)
	candidates := make([]int, 0, 128)
	for _, align := range []int{0, 2, 4, 8, 16, 32, 64} {
		if codeEnd+align+count <= len(buf) {
			candidates = append(candidates, codeEnd+align)
		}
	}
	for off := minOff; off <= maxOff; off += 4 {
		if off+count > codeOff && off < codeEnd {
			continue // No solapar con la propia tabla de códigos
		}
		candidates = append(candidates, off)
	}

	for _, off := range candidates {
		if off < 0 || off+count > len(buf) {
			continue
		}
		if off+count > codeOff && off < codeEnd {
			continue
		}
		nonZero := 0
		var uniqMask uint32
		okRange := true
		for i := 0; i < count; i++ {
			v := buf[off+i]
			if v > 0x1F {
				okRange = false
				break
			}
			if v != 0 {
				nonZero++
			}
			uniqMask |= 1 << v
		}
		if !okRange || nonZero < count/2 {
			continue
		}
		// Un vector de clases de fallo real tiene entre 1 y 16 clases distintas, casi todos pequeños (1..15)
		uniqCnt := bits.OnesCount32(uniqMask)
		if uniqCnt == 0 || uniqCnt > 20 {
			continue
		}
		dist := off - codeEnd
		if dist < 0 {
			dist = codeOff - (off + count)
		}
		score := 10000 - dist/4 + nonZero*4
		if uniqCnt >= 2 && uniqCnt <= 12 {
			score += 500
		}
		if score > bestScore {
			bestScore = score
			bestOff = off
		}
	}
	return bestOff
}

// DetectarDTCs ejecuta primero Vía A (A2L/DAMOS) y si no hay tablas A2L usa Vía B (binario crudo).
func DetectarDTCs(img *MemoryImage, origBytes []byte, ecu *Ecu) *DTCTable {
	if ecu != nil {
		if tbl := DetectarDTCsDesdeA2L(img, origBytes, ecu); tbl != nil && len(tbl.Entries) > 0 {
			return tbl
		}
	}
	return DetectarDTCsEstructurales(img, origBytes)
}

// ContarResumenDTC calcula Total | Activos | Desactivados | Modificados.
func ContarResumenDTC(tbl *DTCTable) DTCSummary {
	var s DTCSummary
	if tbl == nil {
		return s
	}
	s.Total = len(tbl.Entries)
	for _, e := range tbl.Entries {
		if e.Active {
			s.Active++
		} else {
			s.Disabled++
		}
		if e.Modified {
			s.Modified++
		}
	}
	return s
}

// AplicarEstadoDTC activa o desactiva una entrada concreta en la imagen en memoria.
func AplicarEstadoDTC(img *MemoryImage, tbl *DTCTable, idx int, enable bool) (bool, error) {
	if img == nil || tbl == nil || idx < 0 || idx >= len(tbl.Entries) {
		return false, fmt.Errorf("invalid DTC index")
	}
	e := &tbl.Entries[idx]
	if e.Active == enable {
		return false, nil
	}
	switch e.SwitchMode {
	case DTCSwitchClassByte:
		val := byte(0x00)
		if enable {
			val = e.OrigSwitchByte
			if val == 0 {
				val = 0x01
			}
		}
		if err := img.Write(e.SwitchAddr, []byte{val}); err != nil {
			return false, err
		}
		e.CurrentSwitchByte = val
		e.Active = enable
		e.Modified = e.CurrentSwitchByte != e.OrigSwitchByte
		return true, nil
	case DTCSwitchMaskBit:
		val := byte(0x00)
		if enable {
			val = e.OrigSwitchByte
			if val == 0 {
				val = 0x01
			}
		}
		if err := img.Write(e.SwitchAddr, []byte{val}); err != nil {
			return false, err
		}
		e.CurrentSwitchByte = val
		e.Active = enable
		e.Modified = e.CurrentSwitchByte != e.OrigSwitchByte
		return true, nil
	default: // DTCSwitchCodeZero
		var raw [2]byte
		target := uint16(0)
		if enable {
			target = e.OrigCode
			if target == 0 {
				target = e.ManufacturerCode
			}
		}
		if e.BigEndian {
			binary.BigEndian.PutUint16(raw[:], target)
		} else {
			binary.LittleEndian.PutUint16(raw[:], target)
		}
		if err := img.Write(e.CodeAddr, raw[:]); err != nil {
			return false, err
		}
		e.Active = enable
		e.Modified = target != e.OrigCode
		return true, nil
	}
}

// AlternarDTC invierte el estado ON/OFF de un DTC.
func AlternarDTC(img *MemoryImage, tbl *DTCTable, idx int) (bool, error) {
	if tbl == nil || idx < 0 || idx >= len(tbl.Entries) {
		return false, fmt.Errorf("invalid DTC index")
	}
	return AplicarEstadoDTC(img, tbl, idx, !tbl.Entries[idx].Active)
}

// DesactivarDTCs desactiva en lote los índices indicados.
func DesactivarDTCs(img *MemoryImage, tbl *DTCTable, indices []int) (int, error) {
	changed := 0
	for _, idx := range indices {
		ok, err := AplicarEstadoDTC(img, tbl, idx, false)
		if err != nil {
			return changed, err
		}
		if ok {
			changed++
		}
	}
	return changed, nil
}

// RestaurarDTCs restaura al estado original de fábrica los índices indicados (o todos si indices es nil).
func RestaurarDTCs(img *MemoryImage, tbl *DTCTable, indices []int) (int, error) {
	if img == nil || tbl == nil {
		return 0, fmt.Errorf("nil image or table")
	}
	if len(indices) == 0 {
		indices = make([]int, len(tbl.Entries))
		for i := range tbl.Entries {
			indices[i] = i
		}
	}
	restored := 0
	for _, idx := range indices {
		if idx < 0 || idx >= len(tbl.Entries) {
			continue
		}
		e := &tbl.Entries[idx]
		if !e.Modified {
			continue
		}
		switch e.SwitchMode {
		case DTCSwitchClassByte, DTCSwitchMaskBit:
			if err := img.Write(e.SwitchAddr, []byte{e.OrigSwitchByte}); err != nil {
				return restored, err
			}
			e.CurrentSwitchByte = e.OrigSwitchByte
			e.Active = e.OrigSwitchByte != 0
			e.Modified = false
			restored++
		default:
			var raw [2]byte
			if e.BigEndian {
				binary.BigEndian.PutUint16(raw[:], e.OrigCode)
			} else {
				binary.LittleEndian.PutUint16(raw[:], e.OrigCode)
			}
			if err := img.Write(e.CodeAddr, raw[:]); err != nil {
				return restored, err
			}
			e.Active = e.OrigCode != 0
			e.Modified = false
			restored++
		}
	}
	return restored, nil
}

// FiltrarDTCs devuelve los índices de DTC que coinciden con el texto buscado (código P, hex, descripción o estado).
func FiltrarDTCs(tbl *DTCTable, query string) []int {
	if tbl == nil {
		return nil
	}
	q := strings.ToUpper(strings.TrimSpace(query))
	out := make([]int, 0, len(tbl.Entries))
	for i, e := range tbl.Entries {
		if q == "" {
			out = append(out, i)
			continue
		}
		if q == "OFF" || q == "DISABLED" {
			if !e.Active {
				out = append(out, i)
			}
			continue
		}
		if q == "ON" || q == "ACTIVE" {
			if e.Active {
				out = append(out, i)
			}
			continue
		}
		if q == "MOD" || q == "MODIFIED" {
			if e.Modified {
				out = append(out, i)
			}
			continue
		}
		hexCode := fmt.Sprintf("%04X", e.ManufacturerCode)
		if strings.Contains(strings.ToUpper(e.Code), q) ||
			strings.Contains(hexCode, q) ||
			strings.Contains(strings.ToUpper(e.Description), q) {
			out = append(out, i)
		}
	}
	sort.Ints(out)
	return out
}

// DTCSubsystemGroup define un grupo de filtro rápido por subsistema ECU para el Gestor DTC.
type DTCSubsystemGroup struct {
	ID       string
	LabelKey string
	LabelDef string
	Codes    []string
}

// CatalogoGruposDTC devuelve los grupos de subsistema para filtrado 1-clic en el Gestor DTC.
func CatalogoGruposDTC() []DTCSubsystemGroup {
	return []DTCSubsystemGroup{
		{ID: "all", LabelKey: "dtc_grp_all", LabelDef: "All"},
		{ID: "egr", LabelKey: "dtc_grp_egr", LabelDef: "EGR", Codes: []string{"P0400", "P0401", "P0402", "P0403", "P0404", "P0405", "P0406", "P0407", "P0408", "P0409", "P0489", "P0490", "P1400", "P1401", "P1402", "P1403", "P1404"}},
		{ID: "dpf", LabelKey: "dtc_grp_dpf", LabelDef: "DPF/FAP", Codes: []string{"P2002", "P242F", "P244A", "P244B", "P2452", "P2453", "P2454", "P2455", "P2458", "P2459", "P2463", "P246C"}},
		{ID: "scr", LabelKey: "dtc_grp_scr", LabelDef: "SCR/AdBlue", Codes: []string{"P203B", "P2047", "P204F", "P207F", "P20E8", "P20EE", "P2200", "P2201", "P2202", "P229E", "P229F"}},
		{ID: "cat", LabelKey: "dtc_grp_cat", LabelDef: "Cat/O2", Codes: []string{"P0420", "P0421", "P0430", "P0136", "P0137", "P0138", "P0140", "P0141", "P0156", "P0157", "P0158", "P0160", "P0161", "P2270", "P2271"}},
		{ID: "swirl", LabelKey: "dtc_grp_swirl", LabelDef: "Swirl", Codes: []string{"P2004", "P2005", "P2006", "P2007", "P2008", "P2009", "P2010", "P2015", "P2016", "P2017", "P2020"}},
		{ID: "tva", LabelKey: "dtc_grp_tva", LabelDef: "TVA", Codes: []string{"P2100", "P2101", "P2102", "P2103", "P2111", "P2112", "P0638"}},
		{ID: "maf", LabelKey: "dtc_grp_maf", LabelDef: "MAF", Codes: []string{"P0100", "P0101", "P0102", "P0103", "P0104"}},
		{ID: "sap_evap", LabelKey: "dtc_grp_sapevap", LabelDef: "SAP/EVAP", Codes: []string{"P0410", "P0411", "P0412", "P0418", "P0491", "P0492", "P0440", "P0441", "P0442", "P0443", "P0444", "P0445", "P0455", "P0456"}},
		{ID: "immo", LabelKey: "dtc_grp_immo", LabelDef: "IMMO/Trq", Codes: []string{"P1570", "P0513", "P1612", "P0606", "P061A", "P1335", "P1516"}},
	}
}

// FiltrarDTCsPorGrupo filtra primero por subsistema ECU (ej. "egr", "dpf", "cat") y luego por texto.
func FiltrarDTCsPorGrupo(tbl *DTCTable, groupID, query string) []int {
	baseIdx := FiltrarDTCs(tbl, query)
	if tbl == nil || groupID == "" || groupID == "all" {
		return baseIdx
	}
	var allowed map[string]bool
	for _, g := range CatalogoGruposDTC() {
		if g.ID == groupID {
			allowed = make(map[string]bool, len(g.Codes))
			for _, c := range g.Codes {
				allowed[strings.ToUpper(c)] = true
			}
			break
		}
	}
	if len(allowed) == 0 {
		return baseIdx
	}
	out := make([]int, 0, len(baseIdx))
	for _, idx := range baseIdx {
		if allowed[strings.ToUpper(tbl.Entries[idx].Code)] {
			out = append(out, idx)
		}
	}
	return out
}
