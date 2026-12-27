// Minimalist ECU Calibration Map Category Classifier for binols.
// Classifies characteristics by name, unit, and deposit into 10 standard
// automotive calibration categories (IGN, AFR, INJ, BOOST, TORQUE, LIMIT,
// AIR, EMIS, THERM, TRANS) with distinct dark-UI badge colors and readable labels.
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package binols

import "strings"

// CategoriaMapa identifica la familia funcional de un mapa de calibración ECU.
type CategoriaMapa uint8

const (
	CatGeneral CategoriaMapa = iota
	CatIgnicion
	CatAFR
	CatInyeccion
	CatBoost
	CatTorque
	CatLimitador
	CatAire
	CatEmisiones
	CatTermico
	CatTransmision
)

// InfoCategoria describe el badge corto, nombre legible y paleta minimalista oscura.
type InfoCategoria struct {
	Cat     CategoriaMapa
	Tag     string // 3-5 chars para el badge en lista (ej. "IGN", "BST", "LIM")
	Nombre  string // Nombre legible para el usuario (ej. "Boost / Turbo")
	BgR, BgG, BgB uint8
	BdR, BdG, BdB uint8
	FgR, FgG, FgB uint8
}

var catalogoCategorias = map[CategoriaMapa]InfoCategoria{
	CatIgnicion:    {Cat: CatIgnicion, Tag: "IGN", Nombre: "Ignition / Spark", BgR: 0x26, BgG: 0x22, BgB: 0x14, BdR: 0xA1, BdG: 0x84, BdB: 0x32, FgR: 0xE6, FgG: 0xD2, FgB: 0x85},
	CatAFR:         {Cat: CatAFR, Tag: "AFR", Nombre: "AFR / Lambda", BgR: 0x28, BgG: 0x17, BgB: 0x22, BdR: 0xA8, BdG: 0x4B, BdB: 0x78, FgR: 0xE3, FgG: 0xA3, FgB: 0xC2},
	CatInyeccion:   {Cat: CatInyeccion, Tag: "INJ", Nombre: "Injection / Rail", BgR: 0x2A, BgG: 0x1C, BgB: 0x14, BdR: 0xB3, BdG: 0x67, BdB: 0x35, FgR: 0xE5, FgG: 0xAE, FgB: 0x84},
	CatBoost:       {Cat: CatBoost, Tag: "BST", Nombre: "Boost / Turbo", BgR: 0x12, BgG: 0x25, BgB: 0x2E, BdR: 0x2D, BdG: 0x82, BdB: 0x96, FgR: 0x8A, FgG: 0xD1, FgB: 0xE0},
	CatTorque:      {Cat: CatTorque, Tag: "TRQ", Nombre: "Torque / Pedal", BgR: 0x18, BgG: 0x20, BgB: 0x34, BdR: 0x4A, BdG: 0x6E, BdB: 0xA8, FgR: 0x9E, FgG: 0xBC, FgB: 0xE8},
	CatLimitador:   {Cat: CatLimitador, Tag: "LIM", Nombre: "Limiter / Rev / Vmax", BgR: 0x2B, BgG: 0x17, BgB: 0x1A, BdR: 0xB0, BdG: 0x4A, BdB: 0x4E, FgR: 0xE6, FgG: 0x9E, FgB: 0x9E},
	CatAire:        {Cat: CatAire, Tag: "AIR", Nombre: "Air / MAF / VVT", BgR: 0x13, BgG: 0x26, BgB: 0x28, BdR: 0x32, BdG: 0x85, BdB: 0x7C, FgR: 0x8C, FgG: 0xD1, FgB: 0xC9},
	CatEmisiones:   {Cat: CatEmisiones, Tag: "EMI", Nombre: "EGR / DPF / SCR", BgR: 0x14, BgG: 0x26, BgB: 0x1E, BdR: 0x3B, BdG: 0x8A, BdB: 0x5B, FgR: 0x93, FgG: 0xD4, FgB: 0xAD},
	CatTermico:     {Cat: CatTermico, Tag: "THM", Nombre: "Thermal / EGT / Fan", BgR: 0x28, BgG: 0x20, BgB: 0x14, BdR: 0xAD, BdG: 0x7B, BdB: 0x33, FgR: 0xE6, FgG: 0xC9, FgB: 0x8A},
	CatTransmision: {Cat: CatTransmision, Tag: "TCU", Nombre: "Gearbox / TCU / Launch", BgR: 0x22, BgG: 0x18, BgB: 0x30, BdR: 0x7D, BdG: 0x52, BdB: 0xA8, FgR: 0xC5, FgG: 0xA6, FgB: 0xE8},
	CatGeneral:     {Cat: CatGeneral, Tag: "MAP", Nombre: "General Map", BgR: 0x16, BgG: 0x25, BgB: 0x34, BdR: 0x3A, BdG: 0x7E, BdB: 0xA6, FgR: 0x8D, FgG: 0xC4, FgB: 0xE2},
}

// InfoDeCategoria devuelve los metadatos visuales de una categoría.
func InfoDeCategoria(cat CategoriaMapa) InfoCategoria {
	if info, ok := catalogoCategorias[cat]; ok {
		return info
	}
	return catalogoCategorias[CatGeneral]
}

// ClasificarMapa determina la categoría funcional de una característica ECU
// analizando su nombre, unidad física y reglas de emisiones existentes.
func ClasificarMapa(c Characteristic) InfoCategoria {
	// 1. Reglas exactas de emisiones (EGR/DPF/SCR/Humo)
	if _, ok := ClasificarEmision(c.Nombre); ok {
		return catalogoCategorias[CatEmisiones]
	}

	n := strings.ToUpper(c.Nombre)
	u := strings.ToLower(strings.TrimSpace(c.Unit))

	hasAny := func(s string, pats ...string) bool {
		for _, p := range pats {
			if strings.Contains(s, p) {
				return true
			}
		}
		return false
	}

	// Orden priorizado para evitar falsos positivos (ej. Torque Limiter -> Limitador o Torque)
	switch {
	case hasAny(n, "EGR", "DPF", "PFLT", "SCR", "ADBLUE", "NOX", "CAT_", "CATAL", "SMOKE", "HUMO", "DTC", "OPF", "GPF", "UREA"):
		return catalogoCategorias[CatEmisiones]
	case hasAny(n, "NMAX", "VMAX", "REV_LIM", "REVLIM", "SPEED_LIM", "SPEEDLIM", "LIMIT", "_LIM", "LIM_", "CUTOFF", "CUT_OFF", "SVBL", "SVRL"):
		return catalogoCategorias[CatLimitador]
	case hasAny(n, "KFZW", "ZW_", "_ZW", "IGN", "SPARK", "KNK", "KNOCK", "DWELL", "ADVANCE") || (strings.Contains(n, "TIMING") && !hasAny(n, "SOI", "EOI", "INJ")):
		return catalogoCategorias[CatIgnicion]
	case hasAny(n, "LAMFA", "KFLBTS", "LAMBDA", "AFR", "STOICH", "O2_", "FUEL_TARGET", "EQ_RAT", "EQUIV"):
		return catalogoCategorias[CatAFR]
	case hasAny(n, "TCU", "GEAR", "SHIFT", "CLUTCH", "LAUNCH", "DSG", "DQ250", "DQ381", "DQ500", "ZF8", "TRANS"):
		return catalogoCategorias[CatTransmision]
	case hasAny(n, "BOOST", "LDRXN", "KFLDHBN", "KFLDIMX", "TURBO", "WASTEGATE", "WGDC", "VGT", "N75", "PCR_", "MAP_TARG", "PRESS_CHG") || u == "mbar" || u == "bar":
		return catalogoCategorias[CatBoost]
	case hasAny(n, "DRIVER", "WISH", "PEDAL", "ACCEL", "KFMIRL", "KFMIOP", "KFMIZU"):
		return catalogoCategorias[CatTorque]
	case hasAny(n, "RAIL", "INJ", "SOI", "EOI", "FUP", "FUEL", "DURAT", "TI_", "_TI", "Q_INJ", "IQ_", "MG_STR", "INJECT") || strings.Contains(u, "mg/"):
		return catalogoCategorias[CatInyeccion]
	case hasAny(n, "TORQ", "TRQ", "LOAD", "NM_") || u == "nm":
		return catalogoCategorias[CatTorque]
	case hasAny(n, "MAF", "AIR", "THROT", "ETC_", "VVT", "CAM_", "VANOS", "VALVE", "INTAKE", "FLAP", "SWIRL"):
		return catalogoCategorias[CatAire]
	case hasAny(n, "TEMP", "EGT", "COOL", "FAN", "THERM", "OIL_T", "OVERHEAT") || u == "°c" || u == "degc":
		return catalogoCategorias[CatTermico]
	}

	info := catalogoCategorias[CatGeneral]
	if len(c.Dims) < 2 {
		info.Tag = "VAL"
		info.Nombre = "Scalar / Value"
		info.BgR, info.BgG, info.BgB = 0x22, 0x26, 0x31
		info.BdR, info.BdG, info.BdB = 0x47, 0x55, 0x69
		info.FgR, info.FgG, info.FgB = 0x94, 0xA3, 0xB8
	}
	return info
}
