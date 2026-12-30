// Clean-Room 3-Layer Hybrid ECU Module Identification Scanner for Binols 7.2.2:
//   - Layer 1: Multi-OEM A2L / DAMOS / KP / OLS semantic rules (Bosch ME7/MED9/MED17/EDC15/
//     EDC16/EDC17/MG1/MD1, Siemens/Continental PCR2.1/SID/Simos, Delphi, Marelli).
//   - Layer 2: Deterministic structural binary scanner (works on raw .bin without A2L:
//     EGR hysteresis curve pairs, DPF/FAP switch blocks, VAG TDI Hot-Start 9x9 maps,
//     OBD Read Unlock TriCore/MG1/MD1 patterns).
//   - Layer 3: Neural Engine v3 potential-map classification harvester ([NN xx%] tags).
//
// Zero external dependencies, zero bundled proprietary keys, strict safety guardrails.
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package binols

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"strconv"
	"strings"
)

// extraerConfianzaNN extrae el porcentaje de confianza de etiquetas "[NN 96%]" en mapas potenciales.
func extraerConfianzaNN(name string) (int, bool) {
	idx := strings.Index(name, "[NN ")
	if idx < 0 {
		return 0, false
	}
	rest := name[idx+4:]
	pct := strings.IndexByte(rest, '%')
	if pct <= 0 || pct > 3 {
		return 0, false
	}
	v, err := strconv.Atoi(strings.TrimSpace(rest[:pct]))
	if err != nil || v < 0 || v > 100 {
		return 0, false
	}
	return v, true
}

// identificarCandidatoMapaECU evalúa Capa 1 (A2L/DAMOS exacto) y Capa 3 (Motor Neuronal v3).
func identificarCandidatoMapaECU(id RecipeID, c *Characteristic) (act RecipeActionKind, reason, src string, conf int, ok bool) {
	if c == nil {
		return "", "", "", 0, false
	}
	up := strings.ToUpper(strings.TrimSpace(c.Nombre))
	du := strings.ToUpper(strings.TrimSpace(c.Descripcion))

	// Guardarraíl absoluto: nunca tocar limitadores de humo o cadena de flujo MAF base
	if strings.HasPrefix(up, "PHYMOD_TRQ2QBAS") || strings.Contains(up, "SMOKELIM") || strings.Contains(up, "SMOKE_LIM") {
		return "", "", "", 0, false
	}

	// Detectar si el mapa viene de autodetección neuronal/potencial
	nnConf, isNN := extraerConfianzaNN(c.Nombre)
	isPotential := isNN || strings.Contains(up, "[RAW]") || strings.Contains(up, "[POT]")

	// ---------- CAPA 3: Motor Neuronal v3 (mapas potenciales clasificados) ----------
	if isPotential {
		cScore := nnConf
		if !isNN {
			cScore = 76
		}
		srcTag := fmt.Sprintf("NN %d%%", cScore)
		if !isNN {
			srcTag = "POT"
		}
		switch id {
		case RecipeEGROff:
			if strings.Contains(up, "EGR / AIR MASS") || strings.Contains(up, "EGR ") {
				return RecipeActZero, "Neural v3 EGR/Air-Mass candidate -> 0", srcTag, cScore, true
			}
		case RecipeDPFOff:
			if strings.Contains(up, "DPF") || strings.Contains(up, "PARTICULATE") || strings.Contains(up, "REGEN") {
				return RecipeActZero, "Neural v3 DPF/Regen candidate -> 0", srcTag, cScore, true
			}
		case RecipeSCROff:
			if strings.Contains(up, "SCR") || strings.Contains(up, "ADBLUE") || strings.Contains(up, "NOX") {
				return RecipeActZero, "Neural v3 SCR/AdBlue candidate -> 0", srcTag, cScore, true
			}
		case RecipeDecatOff:
			if strings.Contains(up, "LAMBDA / AFR") || strings.Contains(up, "CATALYST") || strings.Contains(up, "O2 ") {
				return RecipeActZero, "Neural v3 Lambda/Cat monitor -> review", srcTag, minIntRec(cScore, 78), true
			}
		case RecipeVMAX:
			if strings.Contains(up, "RPM / SPEED LIMITER") || strings.Contains(up, "SPEED LIMIT") {
				return RecipeActSetPhys, "Neural v3 Speed/RPM limiter candidate", srcTag, minIntRec(cScore, 80), true
			}
		case RecipeNMAX:
			if strings.Contains(up, "RPM / SPEED LIMITER") || strings.Contains(up, "REV LIMIT") {
				return RecipeActSetPhys, "Neural v3 RPM limiter candidate", srcTag, minIntRec(cScore, 80), true
			}
		case RecipePopsBangs:
			if strings.Contains(up, "IGNITION / SPARK") || strings.Contains(up, "SPARK ADVANCE") {
				return RecipeActShiftPhys, "Neural v3 Ignition/Spark overrun retard", srcTag, minIntRec(cScore, 75), true
			}
		case RecipeTorqueMonOff:
			if strings.Contains(up, "TORQUE LIMITER") || strings.Contains(up, "TORQUE MON") {
				return RecipeActZero, "Neural v3 Torque monitor candidate", srcTag, minIntRec(cScore, 74), true
			}
		}
		return "", "", "", 0, false
	}

	// ---------- CAPA 1: Reglas Semánticas A2L / DAMOS / KP / OLS ----------
	switch id {
	case RecipeEGROff:
		if r, okE := ClasificarEmision(c.Nombre); okE && (r.Familia == FamEgrConsigna || r.Familia == FamEgrCorriente) {
			return RecipeActZero, r.Nota, "A2L", 98, true
		}
		for _, p := range []string{"EGR_", "AGR_", "K_EGR", "EGRVLV", "EGRCTL", "CWEGR", "B_EGR", "AIRCTL_REGR", "EGRHYS", "EGR_HYST", "KFAV", "AR_EGR"} {
			if strings.Contains(up, p) || strings.Contains(du, "EGR VALVE") || strings.Contains(du, "EGR HYSTERESIS") || strings.Contains(du, "EXHAUST GAS RECIRC") {
				return RecipeActZero, "EGR control / hysteresis / switch -> 0", "A2L", 95, true
			}
		}
	case RecipeDPFOff:
		if r, okE := ClasificarEmision(c.Nombre); okE && (r.Familia == FamDpfInterruptor || r.Familia == FamDpfEstrategia) {
			return RecipeActZero, r.Nota, "A2L", 98, true
		}
		for _, p := range []string{"PFLT_SWT", "PFLTRGN", "PFLT_CFG", "DPF_SWT", "DPF_CFG", "DPF_OFF", "FAP_SWT", "CWDPF", "CWPFLT", "PARTIKELFILTER", "DPF_REGEN"} {
			if strings.Contains(up, p) || strings.Contains(du, "PARTICULATE FILTER") || strings.Contains(du, "DPF SWITCH") {
				return RecipeActZero, "DPF/FAP switch or regen strategy -> 0", "A2L", 96, true
			}
		}
	case RecipeSCROff:
		if r, okE := ClasificarEmision(c.Nombre); okE && (r.Familia == FamScrInterruptor || r.Familia == FamScrDosificacion || r.Familia == FamScrNox) {
			return RecipeActZero, r.Nota, "A2L", 98, true
		}
		for _, p := range []string{"SCR_SWT", "SCR_MDOS", "SCRDOS", "UREA_", "ADBLUE", "NOXCTL", "SCRMON", "CWSCR", "SCR_CFG", "UDC_SWT"} {
			if strings.Contains(up, p) || strings.Contains(du, "ADBLUE") || strings.Contains(du, "UREA DOSING") || strings.Contains(du, "SCR SYSTEM") {
				return RecipeActZero, "SCR/AdBlue switch or dosing -> 0", "A2L", 96, true
			}
		}
	case RecipeDecatOff:
		for _, p := range []string{"CDKAT", "DKAT", "CWKONLS", "CDLSH", "CDLSA", "CDHSH", "CDHSHE", "CDLATV", "CATDIAG", "KAT_SWT", "O2_POSTCAT", "B_KAT", "CWDKAT", "LSU_POST"} {
			if strings.Contains(up, p) || strings.Contains(du, "CATALYST DIAGNOSIS") || strings.Contains(du, "POST-CAT") || strings.Contains(du, "REAR O2") {
				return RecipeActZero, "Catalyst / rear O2 monitor switch -> 0", "A2L", 95, true
			}
		}
	case RecipeSwirlOff:
		for _, p := range []string{"SWIRL", "EKAS", "DRALL", "AIRCTL_RSWRL", "INTKFLP", "IMRC", "FLAP_SWT", "CWSWIRL", "VSA_SWT", "KFLBK"} {
			if strings.Contains(up, p) || strings.Contains(du, "SWIRL FLAP") || strings.Contains(du, "INTAKE MANIFOLD RUNNER") {
				return RecipeActZero, "Intake swirl flap / EKAS actuator -> 0", "A2L", 95, true
			}
		}
	case RecipeTVAOff:
		for _, p := range []string{"TVA_", "THR_VLV", "THRVLV", "DRK_SWT", "CWTVA", "AIRCTL_RTVA", "ASV_SWT", "SHUTOFF_FLAP", "DROSSELKLAPPE"} {
			if strings.Contains(up, p) || strings.Contains(du, "THROTTLE VALVE ACTUATOR") || strings.Contains(du, "ANTI-SHUDDER") || strings.Contains(du, "INTAKE FLAP") {
				return RecipeActZero, "TVA / intake throttle flap switch -> 0", "A2L", 94, true
			}
		}
	case RecipeSAPOff:
		for _, p := range []string{"CDSLS", "CWSLS", "SLS_SWT", "SAI_SWT", "SAP_SWT", "SECAIR", "SEKUNDAERLUFT", "MSLUB", "MSLBAS"} {
			if strings.Contains(up, p) || strings.Contains(du, "SECONDARY AIR") {
				return RecipeActZero, "Secondary Air Injection (SAP/SAI) -> 0", "A2L", 95, true
			}
		}
	case RecipeEVAPOff:
		for _, p := range []string{"CDTES", "CWTES", "CDLDP", "EVAP_SWT", "TEV_SWT", "TANKVENT", "CANISTER", "PURGE_DIAG"} {
			if strings.Contains(up, p) || strings.Contains(du, "EVAP") || strings.Contains(du, "TANK VENT") || strings.Contains(du, "CANISTER PURGE") {
				return RecipeActZero, "EVAP / tank venting monitor -> 0", "A2L", 94, true
			}
		}
	case RecipeMAFOff:
		for _, p := range []string{"CWMAF", "MAF_SWT", "HFM_SWT", "AIRCTL_SWTMAF", "CDHFM", "ALPHAN_SWT", "MAF_DIAG"} {
			if strings.Contains(up, p) || strings.Contains(du, "MAF SWITCH") || strings.Contains(du, "ALPHA-N") {
				return RecipeActZero, "MAF diagnosis / switch to MAP mode -> 0", "A2L", 92, true
			}
		}
	case RecipeHotStartFix:
		for _, p := range []string{"STARTIQ", "INJ_QSTART", "Q_START", "K_STRT", "STRT_Q", "INJCRV_QSTRT", "STARTMENGE"} {
			if strings.Contains(up, p) || strings.Contains(du, "START INJECTION") || strings.Contains(du, "CRANKING FUEL") {
				return RecipeActFloorMin, "Raise warm cranking IQ floor (Hot-Start)", "A2L", 95, true
			}
		}
	case RecipeVMAX:
		for _, p := range []string{"VMAX", "V_MAX", "VEHV_VMAX", "SPEEDLIM", "VMAXNB", "VMAXTM", "NMAXVMAX", "VMAX_C"} {
			if strings.Contains(up, p) || strings.Contains(du, "VEHICLE SPEED LIMIT") || strings.Contains(du, "MAXIMUM VEHICLE SPEED") {
				return RecipeActSetPhys, "Vehicle speed limiter target", "A2L", 96, true
			}
		}
	case RecipeNMAX:
		for _, p := range []string{"NMAX", "N_MAX", "ENG_NMAX", "REVLIM", "RPM_LIM", "NMXDA", "NMAXOG", "NMAXDVG", "NMAXF"} {
			if strings.Contains(up, p) || strings.Contains(du, "ENGINE SPEED LIMIT") || strings.Contains(du, "REV LIMITER") {
				return RecipeActSetPhys, "Engine RPM limiter target", "A2L", 96, true
			}
		}
	case RecipeHardcut:
		for _, p := range []string{"SVRL", "HARDCUT", "TRQLIM_NMAX", "ENGPRT_NMAX", "COENG_NMAX", "NMAX_CUT", "POPCORN"} {
			if strings.Contains(up, p) || strings.Contains(du, "SINGLE VALUE REV LIMIT") || strings.Contains(du, "HARDCUT") {
				return RecipeActSetPhys, "Hardcut / SVRL fuel-cut RPM target", "A2L", 93, true
			}
		}
	case RecipePopsBangs:
		for _, p := range []string{"KFZWMN", "KFZWOP", "KFTVSA", "CWSAWE", "TVSAG0", "TVSAGO", "OVERRUN_IGN", "IG_MIN_OR"} {
			if strings.Contains(up, p) || strings.Contains(du, "MINIMUM IGNITION") || strings.Contains(du, "OVERRUN FUEL CUT") || strings.Contains(du, "SCHUBABSCHALTUNG") {
				return RecipeActShiftPhys, "Overrun ignition retard / Pops & Bangs", "A2L", 90, true
			}
		}
	case RecipeTorqueMonOff:
		for _, p := range []string{"TRQMON", "MONUM", "KFMIZUFIL", "KFMIZUOF", "CWTQMON", "MDMAX_MON", "TORQ_MON", "LEVEL2_MON"} {
			if strings.Contains(up, p) || strings.Contains(du, "TORQUE MONITOR") || strings.Contains(du, "LEVEL 2 MONITORING") {
				return RecipeActZero, "Torque monitoring level-2 threshold -> 0", "A2L", 92, true
			}
		}
	case RecipeStartStopOff:
		for _, p := range []string{"SSA_SWT", "SSA_CFG", "STARTSTOP", "START_STOP", "MSA_SWT", "COENG_STSSA", "ECOSTOP", "CWSSA"} {
			if strings.Contains(up, p) || strings.Contains(du, "START-STOP") || strings.Contains(du, "START STOP") {
				return RecipeActZero, "Start-Stop activation switch -> 0", "A2L", 95, true
			}
		}
	case RecipeIMMOOBD:
		for _, p := range []string{"CWIMMO", "IMMO_SWT", "WFS_SWT", "WEGFAHRSPERRE", "EWS_SWT", "OBD_LOCK", "TPROT_SWT"} {
			if strings.Contains(up, p) || strings.Contains(du, "IMMOBILIZER") || strings.Contains(du, "OBD LOCK") {
				return RecipeActZero, "Immobilizer / OBD lock configuration -> 0", "A2L", 94, true
			}
		}
	}
	return "", "", "", 0, false
}

// ecuBinaryScanCtx evita clonar img.ABin() y re-ejecutar DetectarPerfilECU 17 veces al escanear todos los módulos.
type ecuBinaryScanCtx struct {
	buf       []byte
	base      uint64
	bigEndian bool
	hasEDC15  bool
	hasEDC16  bool
	hasEDC17  bool
}

func nuevoECUBinaryScanCtx(img *MemoryImage) *ecuBinaryScanCtx {
	if img == nil || img.TotalBytes() < 256 {
		return nil
	}
	var base uint64
	if len(img.Segmentos) > 0 {
		base = img.Segmentos[0].Inicio
	}
	buf := img.ABin()
	perfil := DetectarPerfilECU(buf)
	return &ecuBinaryScanCtx{
		buf:       buf,
		base:      base,
		bigEndian: perfil.BigEndian,
		hasEDC15:  bytes.Contains(buf, []byte("EDC15")),
		hasEDC16:  bytes.Contains(buf, []byte("EDC16")),
		hasEDC17:  bytes.Contains(buf, []byte("EDC17")),
	}
}

func moduloTieneEscanerBinario(id RecipeID) bool {
	switch id {
	case RecipeIMMOOBD, RecipeEGROff, RecipeDPFOff, RecipeHotStartFix:
		return true
	}
	return false
}

// escanearModuloBinarioEstructural implementa la Capa 2: identificación determinista en
// archivos .bin crudos (sin A2L/DAMOS) por firmas estructurales multi-familia ECU.
func escanearModuloBinarioEstructural(id RecipeID, img *MemoryImage, param float64, seen map[uint64]bool) []RecipeCandidate {
	if !moduloTieneEscanerBinario(id) {
		return nil
	}
	return escanearModuloBinarioEstructuralConCtx(id, nuevoECUBinaryScanCtx(img), param, seen)
}

func escanearModuloBinarioEstructuralConCtx(id RecipeID, ctx *ecuBinaryScanCtx, param float64, seen map[uint64]bool) []RecipeCandidate {
	if ctx == nil || !moduloTieneEscanerBinario(id) || len(ctx.buf) < 256 {
		return nil
	}
	buf := ctx.buf
	base := ctx.base
	isBigEndian := ctx.bigEndian
	var out []RecipeCandidate

	switch id {
	case RecipeIMMOOBD:
		// Reutiliza el detector limpio de OBD Read Unlock (TriCore Gen1/Gen2/MG1/MD1/MEVD17.2.G)
		findings := detectarOBDUnlockBuf(buf, base)
		for _, f := range findings {
			if seen[f.Offset] {
				continue
			}
			if f.Status != "Locked" {
				continue
			}
			seen[f.Offset] = true
			out = append(out, RecipeCandidate{
				CharIndex:    -1,
				MapName:      fmt.Sprintf("OBD_Unlock_%s", f.Variant),
				Address:      f.Offset,
				Format:       FormatUByte,
				DimsLabel:    fmt.Sprintf("%dB", f.Length),
				CellCount:    f.Length,
				CurrentStats: f.OrigHex,
				ProposedText: f.PatchHex,
				Action:       RecipeActPatchBytes,
				Reason:       f.Description,
				Source:       "BIN",
				Confidence:   f.Confidence,
				OrigBytes:    f.OrigBytes,
				PatchBytes:   f.PatchBytes,
				Selected:     true,
			})
		}

	case RecipeEGROff:
		// Patrón estructural Bosch EDC16/EDC17: pares de curvas de histéresis EGR 20x1 (16-bit)
		if ctx.hasEDC15 || ctx.hasEDC16 || ctx.hasEDC17 {
			out = append(out, detectarHisteresisEGRBinaria(buf, base, isBigEndian, seen)...)
		}

	case RecipeDPFOff:
		// Patrón estructural de switch DPF (Bosch EDC16/EDC17)
		if ctx.hasEDC16 || ctx.hasEDC17 {
			out = append(out, detectarSwitchDPFBinario(buf, base, seen)...)
		}

	case RecipeHotStartFix:
		// Patrón estructural Bosch EDC15/EDC16: tabla StartIQ 9x9
		if ctx.hasEDC15 || ctx.hasEDC16 {
			out = append(out, detectarHotStartBinario(buf, base, isBigEndian, param, seen)...)
		}
	}

	return out
}

func readU16End(buf []byte, off int, big bool) uint16 {
	if big {
		return binary.BigEndian.Uint16(buf[off : off+2])
	}
	return binary.LittleEndian.Uint16(buf[off : off+2])
}

func detectarHisteresisEGRBinaria(buf []byte, base uint64, big bool, seen map[uint64]bool) []RecipeCandidate {
	// Solo en ROMs con huella diésel Bosch EDC15/16/17 o tamaño >= 64KB
	isBosch := bytes.Contains(buf, []byte("EDC16")) || bytes.Contains(buf, []byte("EDC17")) || bytes.Contains(buf, []byte("EDC15"))
	if !isBosch || len(buf) < 0x1000 {
		return nil
	}
	const curveLen = 20
	const pairBytes = curveLen * 2 * 2
	var out []RecipeCandidate
	limit := len(buf) - pairBytes
	for off := 0; off <= limit && len(out) < 4; off += 2 {
		// Comprobar primera curva: meseta alta (3000..14000) cayendo a 0 en el último tercio
		highCnt1, zeroTail1 := 0, 0
		valid1 := true
		var minV1, maxV1 uint16 = 0xFFFF, 0
		for k := 0; k < curveLen; k++ {
			v := readU16End(buf, off+k*2, big)
			if v > 15000 {
				valid1 = false
				break
			}
			if v < minV1 {
				minV1 = v
			}
			if v > maxV1 {
				maxV1 = v
			}
			if k < 12 && v >= 2000 && v <= 14000 {
				highCnt1++
			}
			if k >= 14 && v == 0 {
				zeroTail1++
			}
		}
		if !valid1 || highCnt1 < 10 || zeroTail1 < 4 || maxV1 < 3500 {
			continue
		}
		// Comprobar segunda curva inmediatamente adyacente (histéresis de cierre)
		off2 := off + curveLen*2
		highCnt2, zeroTail2 := 0, 0
		valid2 := true
		for k := 0; k < curveLen; k++ {
			v := readU16End(buf, off2+k*2, big)
			if v > 15000 {
				valid2 = false
				break
			}
			if k < 12 && v >= 1500 && v <= 14000 {
				highCnt2++
			}
			if k >= 14 && v == 0 {
				zeroTail2++
			}
		}
		if !valid2 || highCnt2 < 10 || zeroTail2 < 4 {
			continue
		}
		addr := base + uint64(off)
		if seen[addr] {
			continue
		}
		seen[addr] = true
		out = append(out, RecipeCandidate{
			CharIndex:    -1,
			MapName:      fmt.Sprintf("EGR_Hysteresis_Pair_%d", len(out)+1),
			Address:      addr,
			Format:       FormatUWord,
			DimsLabel:    "2x20",
			CellCount:    curveLen * 2,
			CurrentStats: fmt.Sprintf("%d..%d raw", minV1, maxV1),
			ProposedText: "0 (Hyst OFF)",
			Action:       RecipeActZero,
			Reason:       "Bosch EDC16/17 EGR hysteresis curve pair -> 0",
			Source:       "BIN",
			Confidence:   88,
			Selected:     true,
		})
		off += pairBytes
	}
	return out
}

func detectarSwitchDPFBinario(buf []byte, base uint64, seen map[uint64]bool) []RecipeCandidate {
	// Secuencia estructural conocida de switch DPF Bosch EDC16/EDC17 (bloque de configuración DPF=1)
	// Patrón limpio: [0x01, 0x00, 0x01, 0x00, 0x00, 0x01, 0x01, 0x00] dentro de firmware EDC16/EDC17
	if !bytes.Contains(buf, []byte("EDC16")) && !bytes.Contains(buf, []byte("EDC17")) {
		return nil
	}
	sig := []byte{0x01, 0x00, 0x01, 0x00, 0x00, 0x01, 0x01, 0x00}
	var out []RecipeCandidate
	pos := 0
	for len(out) < 2 {
		idx := bytes.Index(buf[pos:], sig)
		if idx < 0 {
			break
		}
		abs := pos + idx
		pos = abs + len(sig)
		swAddr := base + uint64(abs+5)
		if seen[swAddr] {
			continue
		}
		seen[swAddr] = true
		out = append(out, RecipeCandidate{
			CharIndex:    -1,
			MapName:      fmt.Sprintf("DPF_Switch_Struct_%d", len(out)+1),
			Address:      swAddr,
			Format:       FormatUByte,
			DimsLabel:    "1B",
			CellCount:    1,
			CurrentStats: "0x01 (ON)",
			ProposedText: "0x00 (OFF)",
			Action:       RecipeActPatchBytes,
			Reason:       "Bosch EDC16/17 structural DPF switch byte -> 0",
			Source:       "BIN",
			Confidence:   85,
			OrigBytes:    []byte{0x01},
			PatchBytes:   []byte{0x00},
			Selected:     true,
		})
	}
	return out
}

func detectarHotStartBinario(buf []byte, base uint64, big bool, targetMg float64, seen map[uint64]bool) []RecipeCandidate {
	if !bytes.Contains(buf, []byte("EDC15")) && !bytes.Contains(buf, []byte("EDC16")) {
		return nil
	}
	if targetMg <= 0 {
		targetMg = 15
	}
	// Buscar cabecera típica de mapa 9x9 StartIQ: 0x0009, 0x0009 seguido de ejes + 81 celdas 16-bit
	const mapCells = 81
	var out []RecipeCandidate
	limit := len(buf) - (4 + 36 + mapCells*2)
	for off := 0; off <= limit && len(out) < 2; off += 2 {
		rDim := readU16End(buf, off, big)
		cDim := readU16End(buf, off+2, big)
		if rDim != 9 || cDim != 9 {
			continue
		}
		dataOff := off + 4 + 36 // 9*2 + 9*2 ejes
		zeroWarm := 0
		coldHi := 0
		valid := true
		for k := 0; k < mapCells; k++ {
			v := readU16End(buf, dataOff+k*2, big)
			if v > 6500 {
				valid = false
				break
			}
			if k < 27 && v >= 1200 {
				coldHi++
			}
			if k >= 54 && v == 0 {
				zeroWarm++
			}
		}
		if !valid || coldHi < 10 || zeroWarm < 8 {
			continue
		}
		addr := base + uint64(dataOff)
		if seen[addr] {
			continue
		}
		seen[addr] = true
		rawFloor := uint16(targetMg * 100) // Bosch IQ factor 0.01 mg/st
		origB := append([]byte(nil), buf[dataOff:dataOff+mapCells*2]...)
		patchB := append([]byte(nil), origB...)
		for k := 54; k < mapCells; k++ {
			v := readU16End(patchB, k*2, big)
			if v < rawFloor {
				if big {
					binary.BigEndian.PutUint16(patchB[k*2:k*2+2], rawFloor)
				} else {
					binary.LittleEndian.PutUint16(patchB[k*2:k*2+2], rawFloor)
				}
			}
		}
		out = append(out, RecipeCandidate{
			CharIndex:    -1,
			MapName:      "StartIQ_HotStart_9x9",
			Address:      addr,
			Format:       FormatUWord,
			DimsLabel:    "9x9",
			CellCount:    mapCells,
			CurrentStats: fmt.Sprintf("Warm zeros: %d", zeroWarm),
			ProposedText: fmt.Sprintf(">= %.0f mg/st", targetMg),
			Action:       RecipeActPatchBytes,
			Reason:       "VAG EDC15/16 Hot-Start warm cranking IQ floor fix",
			Source:       "BIN",
			Confidence:   90,
			OrigBytes:    origB,
			PatchBytes:   patchB,
			Selected:     true,
		})
		off = dataOff + mapCells*2
	}
	return out
}

func minIntRec(a, b int) int {
	if a < b {
		return a
	}
	return b
}
