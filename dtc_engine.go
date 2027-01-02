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
	InvertMask        bool          `json:"invert_mask,omitempty"` // true en DFC_DisblMsk (bit0=1 desactiva)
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
	if bytes.Contains(buf, []byte("MD1CS")) || bytes.Contains(buf, []byte("MD1CP")) || bytes.Contains(buf, []byte("MG1CS")) || bytes.Contains(buf, []byte("MG1CP")) || bytes.Contains(buf, []byte("TC29")) || bytes.Contains(buf, []byte("TC27")) {
		return "Bosch MD1/MG1", false
	}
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
	if bytes.Contains(buf, []byte("MM10JA")) || bytes.Contains(buf, []byte("MM10")) {
		return "Magneti Marelli MM10JA", true
	}
	if bytes.Contains(buf, []byte("MJD8")) || bytes.Contains(buf, []byte("MJD9")) || bytes.Contains(buf, []byte("MJD6")) || bytes.Contains(buf, []byte("MJ8D")) || bytes.Contains(buf, []byte("MJ9D")) || bytes.Contains(buf, []byte("IAW")) {
		return "Magneti Marelli MJD/IAW", true
	}
	if bytes.Contains(buf, []byte("DCM6")) || bytes.Contains(buf, []byte("DCM7")) || bytes.Contains(buf, []byte("DCM3")) {
		return "Delphi DCM", false
	}
	if bytes.Contains(buf, []byte("PCR2.1")) || bytes.Contains(buf, []byte("SIMOS")) || bytes.Contains(buf, []byte("SID")) {
		return "Continental/Siemens", false
	}
	return "Generic ECU", false
}

// DetectarDTCsDesdeA2L (Vía A) vincula tablas DFES_DTC* / DTC* del A2L/KP con tablas paralelas
// DFC_CtlMsk* / DFC_DisblMsk* / ErrCls* (o mapas de interruptores DTC cuyo eje X/Y EPROM
// apunta directamente a la tabla de códigos SAE J2012, como MM10JA_DTC.kp).
func DetectarDTCsDesdeA2L(img *MemoryImage, origBytes []byte, ecu *Ecu) *DTCTable {
	if img == nil || ecu == nil || len(ecu.Caracteristicas) == 0 {
		return nil
	}
	var base uint64
	if len(img.Segmentos) > 0 {
		base = img.Segmentos[0].Inicio
	}
	var codeChar, switchChar, axisSwitchChar *Characteristic
	for i := range ecu.Caracteristicas {
		c := &ecu.Caracteristicas[i]
		if c.Address == nil {
			continue
		}
		up := strings.ToUpper(c.Nombre + " " + c.Descripcion)
		if codeChar == nil && (strings.Contains(up, "DFES_DTC") || strings.Contains(up, "DTC_OBD") || strings.Contains(up, "DTC_CODE") || strings.HasPrefix(strings.ToUpper(c.Nombre), "CLADT") || strings.ToUpper(c.Nombre) == "DTC_TABLE") {
			if c.Format == FormatUWord || c.Format == FormatSWord || c.Format == FormatULong {
				codeChar = c
			}
		}
		if switchChar == nil && (strings.Contains(up, "DFC_CTLMSK") || strings.Contains(up, "DFC_DISBLMSK") || strings.Contains(up, "DFES_CLS") || strings.Contains(up, "ERRCLS") || strings.Contains(up, "DTC_SWITCH") || strings.Contains(up, "DTC SWITCH") || strings.Contains(up, "DTC_CLASS")) {
			switchChar = c
		}
		// Mapa de interruptores DTC (ej. WinOLS .kp "DTC Switch OFF") con eje EPROM 16-bit de códigos DTC
		if axisSwitchChar == nil && (strings.Contains(up, "DTC") || strings.Contains(up, "FAULT")) {
			hasCodeAxis := (c.AxisYAddr != nil && (c.AxisYFormat == FormatUWord || c.AxisYFormat == FormatSWord || c.AxisYFormat == FormatULong)) ||
				(c.AxisXAddr != nil && (c.AxisXFormat == FormatUWord || c.AxisXFormat == FormatSWord || c.AxisXFormat == FormatULong))
			if hasCodeAxis && (c.Format == FormatUByte || c.Format == FormatSByte || c.Format == FormatUWord) {
				axisSwitchChar = c
			}
		}
	}

	fam, _ := inferirFamiliaYTamanoDTC(img.ABin())

	// Vía A-Axis: mapa Switch DTC cuyo eje X o Y EPROM apunta directamente a la tabla de códigos (ej. MM10JA_DTC.kp)
	if codeChar == nil && axisSwitchChar != nil {
		swAddr, okSw := ecu.ResolverDireccion(img, *axisSwitchChar.Address)
		if !okSw {
			swAddr = *axisSwitchChar.Address
		}
		var rawCodeAddr uint64
		var axFmt ValueFormat
		var axBO string
		count := 0
		if axisSwitchChar.AxisYAddr != nil && (axisSwitchChar.AxisYFormat == FormatUWord || axisSwitchChar.AxisYFormat == FormatSWord || axisSwitchChar.AxisYFormat == FormatULong) {
			rawCodeAddr = *axisSwitchChar.AxisYAddr
			axFmt = axisSwitchChar.AxisYFormat
			axBO = axisSwitchChar.AxisYByteOrder
			if len(axisSwitchChar.Dims) >= 1 && axisSwitchChar.Dims[0] > 0 {
				count = axisSwitchChar.Dims[0]
			}
		} else if axisSwitchChar.AxisXAddr != nil {
			rawCodeAddr = *axisSwitchChar.AxisXAddr
			axFmt = axisSwitchChar.AxisXFormat
			axBO = axisSwitchChar.AxisXByteOrder
			if len(axisSwitchChar.Dims) >= 2 && axisSwitchChar.Dims[1] > 0 {
				count = axisSwitchChar.Dims[1]
			} else if len(axisSwitchChar.Dims) == 1 && axisSwitchChar.Dims[0] > 0 {
				count = axisSwitchChar.Dims[0]
			}
		}
		codeAddr, okC := ecu.ResolverDireccion(img, rawCodeAddr)
		if !okC {
			codeAddr = rawCodeAddr
		}
		if count >= 4 && count <= 4096 {
			codeStride := uint64(axFmt.Tamano())
			if codeStride < 2 {
				codeStride = 2
			}
			swStride := uint64(axisSwitchChar.Format.Tamano())
			if swStride < 1 {
				swStride = 1
			}
			// Si el mapa switch tiene M columnas (ej. 8 cols x 2104 filas), avanzar M*swStride por fila
			if len(axisSwitchChar.Dims) >= 2 && axisSwitchChar.Dims[0] == count && axisSwitchChar.Dims[1] > 1 {
				swStride *= uint64(axisSwitchChar.Dims[1])
			}
			be := strings.EqualFold(axBO, "MSB_LAST")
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
				dispVal := codeVal
				if dispVal == 0 && origCode != 0 {
					dispVal = origCode
				}
				if !EsCodigoSAEJ2012Valido(dispVal) {
					continue
				}
				sa := swAddr + uint64(i)*swStride
				sb, err2 := img.Read(sa, 1)
				if err2 != nil || len(sb) != 1 {
					continue
				}
				curSw := sb[0]
				origSw := curSw
				if len(origBytes) > 0 && sa >= base && int(sa-base) < len(origBytes) {
					origSw = origBytes[sa-base]
				}
				codeStr := FormatearCodigoSAEJ2012(dispVal)
				tbl.Entries = append(tbl.Entries, DTCEntry{
					Index:             len(tbl.Entries),
					Code:              codeStr,
					ManufacturerCode:  dispVal,
					Description:       DescripcionDTC(codeStr),
					Family:            fam,
					Source:            "A2L",
					SwitchMode:        DTCSwitchClassByte,
					CodeAddr:          ca,
					SwitchAddr:        sa,
					BigEndian:         be,
					OrigCode:          origCode,
					OrigSwitchByte:    origSw,
					CurrentSwitchByte: curSw,
					Active:            curSw != 0,
					Modified:          curSw != origSw,
				})
			}
			if len(tbl.Entries) > 0 {
				return tbl
			}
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
	if count < 4 || count > 4096 {
		return nil
	}
	codeStride := uint64(2)
	if codeChar.Format == FormatULong || codeChar.Format == FormatSLong {
		codeStride = 4
	}
	be := strings.EqualFold(codeChar.ByteOrder, "MSB_LAST")
	hasSwitch := false
	var swAddr uint64
	swStride := uint64(1)
	swMode := DTCSwitchCodeZero
	invertMask := false
	if switchChar != nil && switchChar.Address != nil {
		if a, ok2 := ecu.ResolverDireccion(img, *switchChar.Address); ok2 {
			swAddr = a
		} else {
			swAddr = *switchChar.Address
		}
		hasSwitch = true
		swMode = DTCSwitchClassByte
		upSw := strings.ToUpper(switchChar.Nombre)
		if strings.Contains(upSw, "DISBL") || strings.Contains(upSw, "MSK") {
			swMode = DTCSwitchMaskBit
			invertMask = strings.Contains(upSw, "DISBL")
		}
		if switchChar.Format == FormatUWord || switchChar.Format == FormatSWord {
			swStride = 2
		}
	}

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
				if swMode == DTCSwitchMaskBit && invertMask {
					active = (curSw & 0x01) == 0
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
			InvertMask:        invertMask,
			Active:            active,
			Modified:          modified,
		})
	}
	if len(tbl.Entries) == 0 {
		return nil
	}
	return tbl
}

// esCodigoCatalogoDTC indica si el código crudo uint16 corresponde a un DTC OBD-II conocido del catálogo.
var rawCatalogoDTC map[uint16]bool

func init() {
	rawCatalogoDTC = make(map[uint16]bool, len(catalogoDTCDescriptions))
	for code := range catalogoDTCDescriptions {
		if u, ok := parsearCodigoSAEJ2012ARaw(code); ok {
			rawCatalogoDTC[u] = true
		}
	}
}

func parsearCodigoSAEJ2012ARaw(code string) (uint16, bool) {
	c := strings.ToUpper(strings.TrimSpace(code))
	if len(c) != 5 {
		return 0, false
	}
	var pref uint16
	switch c[0] {
	case 'P':
		pref = 0
	case 'C':
		pref = 1
	case 'B':
		pref = 2
	case 'U':
		pref = 3
	default:
		return 0, false
	}
	nib := func(b byte) (uint16, bool) {
		switch {
		case b >= '0' && b <= '9':
			return uint16(b - '0'), true
		case b >= 'A' && b <= 'F':
			return uint16(b-'A') + 10, true
		default:
			return 0, false
		}
	}
	d1, ok1 := nib(c[1])
	d2, ok2 := nib(c[2])
	d3, ok3 := nib(c[3])
	d4, ok4 := nib(c[4])
	if !ok1 || !ok2 || !ok3 || !ok4 || d1 > 3 {
		return 0, false
	}
	return (pref << 14) | (d1 << 12) | (d2 << 8) | (d3 << 4) | d4, true
}

// DetectarDTCsEstructurales (Vía B) escanea la imagen binaria cruda sin A2L en busca de
// tablas reales de códigos SAE J2012 (stride 2B o 4B, LE/BE, tolerando huecos 0x0000/0xFFFF
// y rechazando bloques repetitivos de calibración como 1000×P0002) y empareja su tabla paralela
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
	largeROM := len(ref) >= 256*1024

	type candidateTbl struct {
		off        int
		count      int
		stride     int
		valid      int
		unique     int
		catalogHit int
		be         bool
		score      int
	}

	seenGen := make([]uint32, 65536)
	freqCnt := make([]uint16, 65536)
	var gen uint32

	scanModeTop := func(be bool, stride int) []candidateTbl {
		var top []candidateTbl
		n := len(ref)
		maxEntries := 2400
		for off := 0; off+stride*8 <= n; off += 2 {
			w0 := readU16At(ref, off, be)
			if !EsCodigoSAEJ2012Valido(w0) {
				continue
			}
			// Para stride 4 (Bosch EDC17/MD1 [code16, sub16/pad]), evitar que el par adyacente sea código contiguo
			if stride == 4 {
				wAdj := readU16At(ref, off+2, be)
				if wAdj != 0 && wAdj != 0xFFFF && EsCodigoSAEJ2012Valido(wAdj) && rawCatalogoDTC[wAdj] {
					continue
				}
			}
			gen++
			if gen == 0 {
				clear(seenGen)
				gen = 1
			}
			cnt, valCnt, badRun, padRun, ffRun, uniqCnt, catHits := 0, 0, 0, 0, 0, 0, 0
			smallCnt, maxFreq := 0, 0
			for p := off; p+2 <= n && cnt < maxEntries; p += stride {
				w := readU16At(ref, p, be)
				if EsCodigoSAEJ2012Valido(w) {
					valCnt++
					badRun = 0
					padRun = 0
					ffRun = 0
					if w < 0x0010 {
						smallCnt++
					}
					if seenGen[w] != gen {
						seenGen[w] = gen
						freqCnt[w] = 1
						uniqCnt++
						if rawCatalogoDTC[w] {
							catHits++
						}
					} else {
						freqCnt[w]++
					}
					if int(freqCnt[w]) > maxFreq {
						maxFreq = int(freqCnt[w])
					}
				} else if w == 0 {
					padRun++
					if padRun > 4 {
						break
					}
				} else if w == 0xFFFF {
					ffRun++
					if ffRun > 64 {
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
			// Recortar cola inválida/vacía
			for cnt > 0 {
				w := readU16At(ref, off+(cnt-1)*stride, be)
				if EsCodigoSAEJ2012Valido(w) {
					break
				}
				cnt--
			}
			advance := (cnt - 1) * stride
			if advance < 0 {
				advance = 0
			}
			// Filtros anti-falsos-positivos estrictos (eliminan tablas repetitivas tipo 1021×P0002 en MD1CS003)
			if valCnt < 8 || uniqCnt < 6 {
				off += advance
				continue
			}
			if valCnt >= 16 {
				// Ningún código individual debe dominar >35% de la tabla DTC
				if float64(maxFreq)/float64(valCnt) > 0.35 {
					off += advance
					continue
				}
				// Exigir diversidad real de códigos únicos (>=25% de las entradas válidas)
				if float64(uniqCnt)/float64(valCnt) < 0.25 {
					off += advance
					continue
				}
			}
			// Rechazar bloques dominados por enteros triviales 0x0001..0x000F (P0001..P0009 falsos)
			if float64(smallCnt)/float64(valCnt) > 0.45 {
				off += advance
				continue
			}
			ratio := float64(valCnt) / float64(cnt)
			// Permitir tablas dispersas con relleno 0xFFFF (ej. Marelli MM10JA ~15-45% densidad) SOLO con fuerte evidencia del catálogo OBD-II
			if ratio < 0.70 {
				if ratio < 0.12 || catHits < 12 || uniqCnt < 20 {
					off += advance
					continue
				}
			}
			// En ROMs reales grandes (>=256 KB), exigir al menos 3 códigos distintos del catálogo OBD-II estándar
			if largeROM && catHits < 3 {
				off += advance
				continue
			}
			// Puntuación honesta basada en códigos ÚNICOS y aciertos reales del catálogo SAE J2012 (nunca repeticiones crudas)
			cappedVal := valCnt
			if cappedVal > uniqCnt*3 {
				cappedVal = uniqCnt * 3
			}
			score := uniqCnt*24 + catHits*140 + cappedVal*4
			if be == prefBE {
				score += 120
			}
			if stride == 2 {
				score += 15
			}
			cand := candidateTbl{
				off:        off,
				count:      cnt,
				stride:     stride,
				valid:      valCnt,
				unique:     uniqCnt,
				catalogHit: catHits,
				be:         be,
				score:      score,
			}
			if len(top) < 4 {
				top = append(top, cand)
			} else {
				minI := 0
				for k := 1; k < len(top); k++ {
					if top[k].score < top[minI].score {
						minI = k
					}
				}
				if cand.score > top[minI].score {
					top[minI] = cand
				}
			}
			off += advance
		}
		return top
	}

	allCands := make([]candidateTbl, 0, 12)
	allCands = append(allCands, scanModeTop(false, 2)...)
	allCands = append(allCands, scanModeTop(true, 2)...)
	maxCat := 0
	for _, c := range allCands {
		if c.catalogHit > maxCat {
			maxCat = c.catalogHit
		}
	}
	if maxCat < 10 {
		allCands = append(allCands, scanModeTop(false, 4)...)
		allCands = append(allCands, scanModeTop(true, 4)...)
	}
	if len(allCands) == 0 {
		return nil
	}

	// Evaluar tabla paralela de interruptores en los mejores candidatos: una tabla DTC real
	// con vector de switches correlacionado vence a falsos candidatos sin switches (código ejecutable).
	var best candidateTbl
	bestSwOff := -1
	bestTotal := -1
	for _, cand := range allCands {
		if cand.valid < 8 {
			continue
		}
		st := cand.stride
		if st < 2 {
			st = 2
		}
		vSlots := make([]bool, cand.count)
		for i := 0; i < cand.count; i++ {
			vSlots[i] = EsCodigoSAEJ2012Valido(readU16At(ref, cand.off+i*st, cand.be))
		}
		sw := localizarTablaSwitchesDTC(ref, cand.off, cand.count, st, vSlots)
		tot := cand.score
		if sw >= 0 {
			tot += 6000
		}
		if tot > bestTotal {
			bestTotal = tot
			best = cand
			bestSwOff = sw
		}
	}
	if best.valid < 8 {
		return nil
	}
	if best.stride < 2 {
		best.stride = 2
	}

	swOff := bestSwOff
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
		co := best.off + i*best.stride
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

func localizarTablaSwitchesDTC(buf []byte, codeOff, count, codeStride int, validSlots []bool) int {
	if count < 8 {
		return -1
	}
	if codeStride < 2 {
		codeStride = 2
	}
	codeEnd := codeOff + count*codeStride
	minOff := codeOff - 0x10000
	if minOff < 0 {
		minOff = 0
	}
	maxOff := codeEnd + 0x10000
	if maxOff+count > len(buf) {
		maxOff = len(buf) - count
	}

	validTotal, emptyTotal := 0, 0
	for _, v := range validSlots {
		if v {
			validTotal++
		} else {
			emptyTotal++
		}
	}

	bestOff := -1
	bestScore := -1
	candidates := make([]int, 0, 128)
	for _, align := range []int{0, 2, 4, 8, 16, 32, 64} {
		if codeEnd+align+count <= len(buf) {
			candidates = append(candidates, codeEnd+align)
		}
	}
	for off := minOff; off <= maxOff; off += 4 {
		if off+count > codeOff && off < codeEnd {
			continue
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
		validNonZero := 0
		emptyZero := 0
		allSmall := true
		var uniqSmall uint32
		var seenByte [256]bool
		uniqAll := 0
		for i := 0; i < count; i++ {
			v := buf[off+i]
			if v > 0x1F {
				allSmall = false
			} else {
				uniqSmall |= 1 << v
			}
			if !seenByte[v] {
				seenByte[v] = true
				uniqAll++
				if !allSmall && uniqAll > 24 {
					break
				}
			}
			if v != 0 {
				nonZero++
				if i < len(validSlots) && validSlots[i] {
					validNonZero++
				}
			} else if i < len(validSlots) && !validSlots[i] {
				emptyZero++
			}
		}

		dist := off - codeEnd
		if dist < 0 {
			dist = codeOff - (off + count)
		}

		// Modo 1: Vector clásico Bosch de clases de fallo (todos los bytes 0x00..0x1F)
		if allSmall && nonZero >= count/2 {
			uniqCnt := bits.OnesCount32(uniqSmall)
			if uniqCnt > 0 && uniqCnt <= 20 {
				score := 12000 - dist/4 + nonZero*4
				if uniqCnt >= 2 && uniqCnt <= 12 {
					score += 500
				}
				if score > bestScore {
					bestScore = score
					bestOff = off
				}
				continue
			}
		}

		// Modo 2: Vector de switches bitmask correlacionado con ranuras válidas/vacías (ej. Marelli MM10JA 0x93/0x97/0x11 vs 0x00)
		if emptyTotal >= 8 && validTotal >= 8 && uniqAll >= 2 && uniqAll <= 24 {
			if validNonZero*100 >= validTotal*60 && emptyZero*100 >= emptyTotal*75 {
				score := 10000 - dist/8 + validNonZero*6 + emptyZero*3
				if score > bestScore {
					bestScore = score
					bestOff = off
				}
			}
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
		var val byte
		if e.InvertMask {
			// En DFC_DisblMsk, bit0=1 desactiva el DTC y bit0=0 lo mantiene activo
			if enable {
				val = e.OrigSwitchByte &^ 0x01
			} else {
				val = e.OrigSwitchByte | 0x01
			}
		} else {
			val = byte(0x00)
			if enable {
				val = e.OrigSwitchByte
				if val == 0 {
					val = 0x01
				}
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
			if e.SwitchMode == DTCSwitchMaskBit && e.InvertMask {
				e.Active = (e.OrigSwitchByte & 0x01) == 0
			} else {
				e.Active = e.OrigSwitchByte != 0
			}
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
