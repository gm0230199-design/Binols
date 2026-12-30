// Clean-Room 1-Click Local ECU Modules & Tuning Recipes Engine for Binols 7.2.2.
// Full 17-module catalog covering:
//   - Emissions: EGR Off, DPF/FAP Off, SCR/AdBlue Off, Decat/Lambda 2 Off,
//     Swirl Flaps/EKAS Off, TVA/Intake Flap Off, SAP Secondary Air Off, EVAP Off
//   - Sensors & Start: MAF Off (Alpha-N), Hot-Start Fix (VAG TDI)
//   - Limiters & Stage: VMAX Speed Limiter, NMAX RPM Limiter, Hardcut/Popcorn,
//     Pops & Bangs (Overrun), Torque Monitor Off
//   - Comfort & Security: Start-Stop (SSA/MSA) Off, IMMO / OBD Read Unlock
//
// Uses 3-layer hybrid identification (Layer 1: A2L/DAMOS/KP exact semantic rules;
// Layer 2: Structural binary pattern & switch scanner; Layer 3: Neural Engine v3
// potential-map classification) with strict smoke/MAF guardrails and atomic rollback.
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package binols

import (
	"fmt"
	"math"
	"strings"
)

// RecipeID identifica cada módulo/receta de identificación y eliminación ECU.
type RecipeID string

const (
	RecipeEGROff       RecipeID = "egr_off"
	RecipeDPFOff       RecipeID = "dpf_off"
	RecipeSCROff       RecipeID = "scr_off"
	RecipeDecatOff     RecipeID = "decat_off"
	RecipeSwirlOff     RecipeID = "swirl_off"
	RecipeTVAOff       RecipeID = "tva_off"
	RecipeSAPOff       RecipeID = "sap_off"
	RecipeEVAPOff      RecipeID = "evap_off"
	RecipeMAFOff       RecipeID = "maf_off"
	RecipeHotStartFix  RecipeID = "hotstart_fix"
	RecipeVMAX         RecipeID = "vmax_lim"
	RecipeNMAX         RecipeID = "nmax_lim"
	RecipeHardcut      RecipeID = "hardcut_lim"
	RecipePopsBangs    RecipeID = "pops_bangs"
	RecipeTorqueMonOff RecipeID = "trqmon_off"
	RecipeStartStopOff RecipeID = "startstop_off"
	RecipeIMMOOBD      RecipeID = "immo_obd"
)

// RecipeActionKind describe el tipo de transformación sobre un candidato.
type RecipeActionKind string

const (
	RecipeActZero       RecipeActionKind = "zero"        // Poner celdas a 0 (switches/histéresis/consignas)
	RecipeActSetPhys    RecipeActionKind = "set_phys"    // Fijar valor físico destino (VMAX, NMAX, Hardcut)
	RecipeActShiftPhys  RecipeActionKind = "shift_phys"  // Desplazar valor físico (Pops & Bangs retardo)
	RecipeActFloorMin   RecipeActionKind = "floor_min"   // Elevar celdas bajas/cero hasta mínimo seguro (Hot-Start)
	RecipeActPatchBytes RecipeActionKind = "patch_bytes" // Escribir secuencia exacta de bytes (switches binarios / OBD Unlock)
)

// RecipeCard define una tarjeta/módulo del catálogo profesional de soluciones ECU.
type RecipeCard struct {
	ID           RecipeID
	TitleKey     string
	TitleDefault string
	Category     string // "Emissions", "Sensors", "Limiters", "Security"
	DefaultParam float64
	ParamUnit    string
	HasParam     bool
	RelatedDTCs  []string
}

// RecipeCandidate representa un mapa, curva, escalar o switch binario candidato.
type RecipeCandidate struct {
	CharIndex    int // >=0 si pertenece a ecu.Caracteristicas; -1 si es parche binario estructural directo
	MapName      string
	Address      uint64
	Format       ValueFormat
	DimsLabel    string
	CellCount    int
	CurrentStats string
	ProposedText string
	Action       RecipeActionKind
	TargetValue  float64
	Reason       string
	Source       string // "A2L", "BIN", "NN 96%"
	Confidence   int    // 0..100
	OrigBytes    []byte
	PatchBytes   []byte
	Selected     bool
}

// RecipePlan agrupa todos los candidatos y DTCs asociados para revisión antes de aplicar.
type RecipePlan struct {
	Card          RecipeCard
	ParamValue    float64
	Candidates    []RecipeCandidate
	RelatedDTCIdx []int
	Warnings      []string
}

// CatalogoRecetasTuning devuelve los 17 módulos locales de identificación y eliminación ECU.
func CatalogoRecetasTuning() []RecipeCard {
	return []RecipeCard{
		// Emisiones (8)
		{
			ID: RecipeEGROff, TitleKey: "rec_egr", TitleDefault: "EGR Off",
			Category:    "Emissions",
			RelatedDTCs: []string{"P0400", "P0401", "P0402", "P0403", "P0404", "P0405", "P0406", "P0407", "P0408", "P0409", "P0489", "P0490", "P1400", "P1401", "P1402", "P1403", "P1404"},
		},
		{
			ID: RecipeDPFOff, TitleKey: "rec_dpf", TitleDefault: "DPF / FAP Off",
			Category:    "Emissions",
			RelatedDTCs: []string{"P2002", "P242F", "P244A", "P244B", "P2452", "P2453", "P2454", "P2455", "P2458", "P2459", "P2463", "P246C"},
		},
		{
			ID: RecipeSCROff, TitleKey: "rec_scr", TitleDefault: "SCR / AdBlue Off",
			Category:    "Emissions",
			RelatedDTCs: []string{"P203B", "P2047", "P204F", "P207F", "P20E8", "P20EE", "P2200", "P2201", "P2202", "P229E", "P229F"},
		},
		{
			ID: RecipeDecatOff, TitleKey: "rec_decat", TitleDefault: "Decat / Cat Off (Lambda 2)",
			Category:    "Emissions",
			RelatedDTCs: []string{"P0420", "P0421", "P0430", "P0136", "P0137", "P0138", "P0140", "P0141", "P0156", "P0157", "P0158", "P0160", "P0161", "P2270", "P2271"},
		},
		{
			ID: RecipeSwirlOff, TitleKey: "rec_swirl", TitleDefault: "Swirl Flaps / EKAS Off",
			Category:    "Emissions",
			RelatedDTCs: []string{"P2004", "P2005", "P2006", "P2007", "P2008", "P2009", "P2010", "P2015", "P2016", "P2017", "P2020"},
		},
		{
			ID: RecipeTVAOff, TitleKey: "rec_tva", TitleDefault: "TVA / Intake Flap Off",
			Category:    "Emissions",
			RelatedDTCs: []string{"P2100", "P2101", "P2102", "P2103", "P2111", "P2112", "P0638"},
		},
		{
			ID: RecipeSAPOff, TitleKey: "rec_sap", TitleDefault: "SAP Secondary Air Off",
			Category:    "Emissions",
			RelatedDTCs: []string{"P0410", "P0411", "P0412", "P0418", "P0491", "P0492"},
		},
		{
			ID: RecipeEVAPOff, TitleKey: "rec_evap", TitleDefault: "EVAP / Canister Off",
			Category:    "Emissions",
			RelatedDTCs: []string{"P0440", "P0441", "P0442", "P0443", "P0444", "P0445", "P0446", "P0455", "P0456"},
		},
		// Sensores y Arranque (2)
		{
			ID: RecipeMAFOff, TitleKey: "rec_maf", TitleDefault: "MAF Off (Alpha-N / MAP)",
			Category:    "Sensors",
			RelatedDTCs: []string{"P0100", "P0101", "P0102", "P0103", "P0104"},
		},
		{
			ID: RecipeHotStartFix, TitleKey: "rec_hotstart", TitleDefault: "Hot-Start Fix (TDI)",
			Category: "Sensors", DefaultParam: 15, ParamUnit: "mg/st", HasParam: true,
		},
		// Limitadores y Stage (5)
		{
			ID: RecipeVMAX, TitleKey: "rec_vmax", TitleDefault: "VMAX Speed Limiter",
			Category: "Limiters", DefaultParam: 300, ParamUnit: "km/h", HasParam: true,
		},
		{
			ID: RecipeNMAX, TitleKey: "rec_nmax", TitleDefault: "NMAX RPM Limiter",
			Category: "Limiters", DefaultParam: 7200, ParamUnit: "RPM", HasParam: true,
		},
		{
			ID: RecipeHardcut, TitleKey: "rec_hardcut", TitleDefault: "Hardcut / Popcorn Limiter",
			Category: "Limiters", DefaultParam: 4500, ParamUnit: "RPM", HasParam: true,
		},
		{
			ID: RecipePopsBangs, TitleKey: "rec_pops", TitleDefault: "Pops & Bangs (Overrun)",
			Category: "Limiters", DefaultParam: -15, ParamUnit: "deg", HasParam: true,
		},
		{
			ID: RecipeTorqueMonOff, TitleKey: "rec_trqmon", TitleDefault: "Torque Monitor Off",
			Category:    "Limiters",
			RelatedDTCs: []string{"P0606", "P061A", "P1335", "P1516"},
		},
		// Confort y Seguridad (2)
		{
			ID: RecipeStartStopOff, TitleKey: "rec_startstop", TitleDefault: "Start-Stop (SSA/MSA) Off",
			Category: "Security",
		},
		{
			ID: RecipeIMMOOBD, TitleKey: "rec_immo_obd", TitleDefault: "IMMO / OBD Read Unlock",
			Category:    "Security",
			RelatedDTCs: []string{"P1570", "P0513", "P1612"},
		},
	}
}

func buscarCardReceta(id RecipeID) RecipeCard {
	for _, c := range CatalogoRecetasTuning() {
		if c.ID == id {
			return c
		}
	}
	return RecipeCard{ID: id, TitleDefault: string(id)}
}

// AnalizarRecetaTuning inspecciona ECU/A2L (Capa 1), binario crudo estructural (Capa 2)
// y clasificaciones del Motor Neuronal v3 (Capa 3) junto a la tabla DTC para construir
// una vista previa editable y verificable antes de escribir un solo byte.
func AnalizarRecetaTuning(id RecipeID, ecu *Ecu, img *MemoryImage, dtcTbl *DTCTable, param float64) *RecipePlan {
	var binCtx *ecuBinaryScanCtx
	if img != nil && moduloTieneEscanerBinario(id) {
		binCtx = nuevoECUBinaryScanCtx(img)
	}
	return analizarRecetaTuningConCtx(id, ecu, img, dtcTbl, param, binCtx)
}

func analizarRecetaTuningConCtx(id RecipeID, ecu *Ecu, img *MemoryImage, dtcTbl *DTCTable, param float64, binCtx *ecuBinaryScanCtx) *RecipePlan {
	card := buscarCardReceta(id)
	if param == 0 && card.HasParam {
		param = card.DefaultParam
	}
	plan := &RecipePlan{
		Card:       card,
		ParamValue: param,
	}
	if img == nil {
		plan.Warnings = append(plan.Warnings, "Load a binary (Ctrl+B) to scan ECU modules.")
		return plan
	}

	seenAddr := make(map[uint64]bool)

	// Capa 1 (A2L/DAMOS/KP) + Capa 3 (Motor Neuronal v3 en mapas potenciales)
	if ecu != nil {
		for i := range ecu.Caracteristicas {
			c := &ecu.Caracteristicas[i]
			if c.Address == nil {
				continue
			}
			addr, resolved := ecu.ResolverDireccion(img, *c.Address)
			if !resolved {
				addr = *c.Address
			}
			if seenAddr[addr] {
				continue
			}
			act, reason, src, conf, ok := identificarCandidatoMapaECU(id, c)
			if !ok {
				continue
			}
			nCells := 1
			dimsLbl := "1x1"
			if len(c.Dims) == 1 && c.Dims[0] > 0 {
				nCells = c.Dims[0]
				dimsLbl = fmt.Sprintf("1x%d", c.Dims[0])
			} else if len(c.Dims) >= 2 && c.Dims[0] > 0 && c.Dims[1] > 0 {
				nCells = c.Dims[0] * c.Dims[1]
				dimsLbl = fmt.Sprintf("%dx%d", c.Dims[0], c.Dims[1])
			}
			curStats := leerResumenFisicoMapa(ecu, c, img, addr, nCells)
			proposed := formatearPropuestaReceta(act, param, card.ParamUnit)
			seenAddr[addr] = true
			plan.Candidates = append(plan.Candidates, RecipeCandidate{
				CharIndex:    i,
				MapName:      c.Nombre,
				Address:      addr,
				Format:       c.Format,
				DimsLabel:    dimsLbl,
				CellCount:    nCells,
				CurrentStats: curStats,
				ProposedText: proposed,
				Action:       act,
				TargetValue:  param,
				Reason:       reason,
				Source:       src,
				Confidence:   conf,
				Selected:     conf >= 82, // Solo auto-selecciona alta confianza o A2L exacto
			})
		}
	}

	// Capa 2: Escáner Estructural Binario determinista (sin necesidad de A2L/DAMOS)
	if binCtx != nil {
		binCands := escanearModuloBinarioEstructuralConCtx(id, binCtx, param, seenAddr)
		plan.Candidates = append(plan.Candidates, binCands...)
	}

	// Emparejar DTCs relacionados automáticamente si existe tabla DTC
	if dtcTbl != nil && len(card.RelatedDTCs) > 0 {
		relSet := make(map[string]bool, len(card.RelatedDTCs))
		for _, dc := range card.RelatedDTCs {
			relSet[strings.ToUpper(dc)] = true
		}
		for i, e := range dtcTbl.Entries {
			if relSet[strings.ToUpper(e.Code)] && e.Active {
				plan.RelatedDTCIdx = append(plan.RelatedDTCIdx, i)
			}
		}
	}
	return plan
}

// AnalizarTodosLosModulosECU escanea los 17 módulos para poblar contadores en vivo (N).
func AnalizarTodosLosModulosECU(ecu *Ecu, img *MemoryImage, dtcTbl *DTCTable) map[RecipeID]*RecipePlan {
	cards := CatalogoRecetasTuning()
	out := make(map[RecipeID]*RecipePlan, len(cards))
	binCtx := nuevoECUBinaryScanCtx(img)
	for _, c := range cards {
		out[c.ID] = analizarRecetaTuningConCtx(c.ID, ecu, img, dtcTbl, c.DefaultParam, binCtx)
	}
	return out
}

func formatearPropuestaReceta(act RecipeActionKind, param float64, unit string) string {
	switch act {
	case RecipeActZero:
		return "0"
	case RecipeActSetPhys:
		return fmt.Sprintf("%.1f %s", param, unit)
	case RecipeActShiftPhys:
		return fmt.Sprintf("%+.1f %s", param, unit)
	case RecipeActFloorMin:
		return fmt.Sprintf(">= %.1f %s", param, unit)
	case RecipeActPatchBytes:
		return "PATCH"
	default:
		return "0"
	}
}

func leerResumenFisicoMapa(ecu *Ecu, c *Characteristic, img *MemoryImage, addr uint64, nCells int) string {
	elemSz := uint64(c.Format.Tamano())
	if elemSz == 0 || nCells <= 0 {
		return "-"
	}
	limit := nCells
	if limit > 512 {
		limit = 512
	}
	minV, maxV := math.Inf(1), math.Inf(-1)
	valid := 0
	for i := 0; i < limit; i++ {
		f, ok := leerValorFisicoCelda(img, ecu, c, addr+uint64(i)*elemSz)
		if !ok {
			continue
		}
		if f < minV {
			minV = f
		}
		if f > maxV {
			maxV = f
		}
		valid++
	}
	if valid == 0 {
		return "OOB"
	}
	if valid == 1 || math.Abs(maxV-minV) < 1e-6 {
		return fmt.Sprintf("%.2f %s", minV, strings.TrimSpace(c.Unit))
	}
	return fmt.Sprintf("%.1f..%.1f %s", minV, maxV, strings.TrimSpace(c.Unit))
}

// AplicarRecetaTuning aplica únicamente los candidatos marcados en plan sobre img.
// Soporta tanto mapas A2L/Potenciales como parches estructurales binarios directos.
func AplicarRecetaTuning(plan *RecipePlan, img *MemoryImage, ecu *Ecu) (mapsModified int, bytesChanged int, err error) {
	if plan == nil || img == nil {
		return 0, 0, fmt.Errorf("invalid recipe plan or binary")
	}
	for _, cand := range plan.Candidates {
		if !cand.Selected {
			continue
		}
		// Caso 1: Parche binario estructural directo (OBD Unlock, switches DPF/EGR/IMMO sin A2L)
		if cand.Action == RecipeActPatchBytes && len(cand.PatchBytes) > 0 {
			oldBytes, rerr := img.Read(cand.Address, len(cand.PatchBytes))
			if rerr != nil {
				return mapsModified, bytesChanged, rerr
			}
			diff := 0
			for k := range cand.PatchBytes {
				if k < len(oldBytes) && cand.PatchBytes[k] != oldBytes[k] {
					diff++
				}
			}
			if diff > 0 {
				if werr := img.Write(cand.Address, cand.PatchBytes); werr != nil {
					return mapsModified, bytesChanged, werr
				}
				bytesChanged += diff
				mapsModified++
			}
			continue
		}

		// Caso 2: Candidato estructural por celdas directas sin Characteristic (CharIndex == -1)
		if cand.CharIndex < 0 {
			elemSz := uint64(cand.Format.Tamano())
			if elemSz == 0 {
				elemSz = 2
			}
			if cand.Action == RecipeActZero && cand.CellCount > 0 {
				totalB := cand.CellCount * int(elemSz)
				oldBytes, rerr := img.Read(cand.Address, totalB)
				if rerr != nil {
					continue
				}
				zeros := make([]byte, totalB)
				diff := 0
				for k := range zeros {
					if oldBytes[k] != 0 {
						diff++
					}
				}
				if diff > 0 {
					if werr := img.Write(cand.Address, zeros); werr != nil {
						return mapsModified, bytesChanged, werr
					}
					bytesChanged += diff
					mapsModified++
				}
			}
			continue
		}

		if ecu == nil || cand.CharIndex >= len(ecu.Caracteristicas) {
			continue
		}
		c := &ecu.Caracteristicas[cand.CharIndex]
		elemSz := uint64(c.Format.Tamano())
		if elemSz == 0 {
			continue
		}
		mapChanged := false
		for i := 0; i < cand.CellCount; i++ {
			cellAddr := cand.Address + uint64(i)*elemSz
			oldBytes, rerr := img.Read(cellAddr, int(elemSz))
			if rerr != nil {
				break
			}
			switch cand.Action {
			case RecipeActZero:
				zeros := make([]byte, int(elemSz))
				diff := 0
				for k := range zeros {
					if zeros[k] != oldBytes[k] {
						diff++
					}
				}
				if diff > 0 {
					if werr := img.Write(cellAddr, zeros); werr != nil {
						return mapsModified, bytesChanged, werr
					}
					bytesChanged += diff
					mapChanged = true
				}
			case RecipeActSetPhys:
				if werr := escribirValorFisicoCelda(img, ecu, c, cellAddr, cand.TargetValue); werr != nil {
					return mapsModified, bytesChanged, werr
				}
				newBytes, _ := img.Read(cellAddr, int(elemSz))
				for k := range newBytes {
					if k < len(oldBytes) && newBytes[k] != oldBytes[k] {
						bytesChanged++
						mapChanged = true
					}
				}
			case RecipeActShiftPhys:
				curPhys, ok := leerValorFisicoCelda(img, ecu, c, cellAddr)
				if !ok {
					continue
				}
				if werr := escribirValorFisicoCelda(img, ecu, c, cellAddr, curPhys+cand.TargetValue); werr != nil {
					return mapsModified, bytesChanged, werr
				}
				newBytes, _ := img.Read(cellAddr, int(elemSz))
				for k := range newBytes {
					if k < len(oldBytes) && newBytes[k] != oldBytes[k] {
						bytesChanged++
						mapChanged = true
					}
				}
			case RecipeActFloorMin:
				curPhys, ok := leerValorFisicoCelda(img, ecu, c, cellAddr)
				if !ok || curPhys >= cand.TargetValue {
					continue
				}
				if werr := escribirValorFisicoCelda(img, ecu, c, cellAddr, cand.TargetValue); werr != nil {
					return mapsModified, bytesChanged, werr
				}
				newBytes, _ := img.Read(cellAddr, int(elemSz))
				for k := range newBytes {
					if k < len(oldBytes) && newBytes[k] != oldBytes[k] {
						bytesChanged++
						mapChanged = true
					}
				}
			}
		}
		if mapChanged {
			mapsModified++
		}
	}
	return mapsModified, bytesChanged, nil
}
