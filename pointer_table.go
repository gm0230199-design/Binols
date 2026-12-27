// Automatic ECU Calibration Pointer-Table (A9 / Vector Table) Detector without A2L.
// Detects dense monotonic 32-bit pointer tables pointing into the calibration flash region:
//   - Infineon TriCore (EDC17 / MED17 / MEVD17 / Simos): 32-bit Little-Endian (0x80xxxxxx / 0xA0xxxxxx)
//   - Motorola/Freescale MPC5xx / PowerPC (EDC16 / MED9 / Marelli): 32-bit Big-Endian
// Pure Go standard library, zero external dependencies.
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package binols

import (
	"encoding/binary"
	"fmt"
	"sort"
	"strings"
)

// PointerTableEntry describe una entrada individual en la tabla maestra de punteros de calibración.
type PointerTableEntry struct {
	TableOffset  uint64 // Offset en archivo donde vive el puntero dentro de la tabla
	RawPtr       uint32 // Valor crudo de 32 bits leído del binario (ej. 0x801EC666)
	TargetOffset uint64 // Offset en archivo del mapa/estructura apuntada (RawPtr - BaseAddr)
	NextOffset   uint64 // Offset en archivo del siguiente objeto en calibración (0 si es el último)
	SpanBytes    int    // Tamaño máximo exacto del bloque [TargetOffset..NextOffset) en bytes
}

// PointerTableInfo resume la tabla maestra de punteros (p. ej. registro A9 en TriCore) detectada sin A2L.
type PointerTableInfo struct {
	Found            bool
	Arch             string // "TriCore (A9)", "MPC5xx/PPC", etc.
	BigEndian        bool
	BaseAddr         uint64 // Dirección base de Flash (ej. 0x80000000)
	TableFileOffset  uint64 // Offset en archivo del inicio de la tabla
	TableRealAddr    uint64 // BaseAddr + TableFileOffset (valor real del registro A9)
	EntryCount       int
	CalibrationStart uint64 // Offset en archivo mínimo apuntado
	CalibrationEnd   uint64 // Offset en archivo máximo apuntado
	Entries          []PointerTableEntry
	TargetSet        map[uint64]PointerTableEntry
}

// Resumen devuelve una descripción técnica breve de la tabla detectada.
func (p PointerTableInfo) Resumen() string {
	if !p.Found {
		return "No calibration pointer table detected"
	}
	return fmt.Sprintf("%s | Base 0x%08X | A9/Table 0x%08X (file 0x%X) | %d pointers -> cal [0x%X..0x%X]",
		p.Arch, p.BaseAddr, p.TableRealAddr, p.TableFileOffset, p.EntryCount, p.CalibrationStart, p.CalibrationEnd)
}

// BuscarEntradaPorOffset devuelve la entrada de tabla de punteros cuyo bloque [TargetOffset..NextOffset)
// contiene fileOff, o cuya cabecera empieza dentro de ±tolBytes de fileOff.
func (p PointerTableInfo) BuscarEntradaPorOffset(fileOff uint64, tolBytes uint64) (PointerTableEntry, bool) {
	if !p.Found || len(p.Entries) == 0 {
		return PointerTableEntry{}, false
	}
	if e, ok := p.TargetSet[fileOff]; ok {
		return e, true
	}
	// Búsqueda binaria sobre Entries (ordenadas por TargetOffset).
	idx := sort.Search(len(p.Entries), func(i int) bool {
		return p.Entries[i].TargetOffset > fileOff
	})
	if idx > 0 {
		cand := p.Entries[idx-1]
		if cand.NextOffset > cand.TargetOffset && fileOff >= cand.TargetOffset && fileOff < cand.NextOffset {
			return cand, true
		}
		if fileOff >= cand.TargetOffset && fileOff-cand.TargetOffset <= tolBytes {
			return cand, true
		}
	}
	if idx < len(p.Entries) {
		cand := p.Entries[idx]
		if cand.TargetOffset >= fileOff && cand.TargetOffset-fileOff <= tolBytes {
			return cand, true
		}
	}
	return PointerTableEntry{}, false
}

// DetectarTablaPunterosImg ejecuta DetectarTablaPunteros sobre la imagen en memoria.
func DetectarTablaPunterosImg(img *MemoryImage) PointerTableInfo {
	if img == nil || img.TotalBytes() < 1024 {
		return PointerTableInfo{}
	}
	return DetectarTablaPunteros(img.ABin())
}

// DetectarTablaPunteros escanea un binario ECU crudo buscando la tabla maestra de punteros de calibración
// (estilo registro A9 de Infineon TriCore o tablas 32-bit Big-Endian MPC5xx/PowerPC).
func DetectarTablaPunteros(raw []byte) PointerTableInfo {
	n := len(raw)
	if n < 1024 {
		return PointerTableInfo{}
	}

	type candSpec struct {
		arch      string
		bigEnd    bool
		baseAddr  uint64
		minRun    int
		minMono   float64
	}
	specs := []candSpec{
		{arch: "TriCore (A9)", bigEnd: false, baseAddr: 0x80000000, minRun: 16, minMono: 0.65},
		{arch: "TriCore Uncached (A9)", bigEnd: false, baseAddr: 0xA0000000, minRun: 16, minMono: 0.65},
		{arch: "MPC5xx/PPC", bigEnd: true, baseAddr: 0x00000000, minRun: 24, minMono: 0.75},
		{arch: "MPC5xx/PPC (0x00040000)", bigEnd: true, baseAddr: 0x00040000, minRun: 20, minMono: 0.72},
		{arch: "MPC5xx/PPC (0x00100000)", bigEnd: true, baseAddr: 0x00100000, minRun: 20, minMono: 0.72},
	}

	var best PointerTableInfo
	bestScore := 0.0

	for _, sp := range specs {
		cand, score := buscarMejorTablaPunteros(raw, sp.arch, sp.bigEnd, sp.baseAddr, sp.minRun, sp.minMono)
		if cand.Found && score > bestScore {
			best = cand
			bestScore = score
		}
	}
	return best
}

func buscarMejorTablaPunteros(raw []byte, arch string, bigEnd bool, baseAddr uint64, minRun int, minMono float64) (PointerTableInfo, float64) {
	n := uint64(len(raw))
	readU32 := func(off uint64) uint32 {
		if bigEnd {
			return binary.BigEndian.Uint32(raw[off : off+4])
		}
		return binary.LittleEndian.Uint32(raw[off : off+4])
	}
	validPtr := func(v uint32) (uint64, bool) {
		u := uint64(v)
		if u < baseAddr || u >= baseAddr+n {
			return 0, false
		}
		rel := u - baseAddr
		// Evitar falsos positivos de ceros o direcciones de cabecera de arranque (< 0x100)
		if rel < 0x100 || rel >= n-2 {
			return 0, false
		}
		return rel, true
	}

	bestStart := uint64(0)
	bestEnd := uint64(0)
	bestScore := 0.0

	for off := uint64(0); off+4 <= n; {
		if _, ok := validPtr(readU32(off)); !ok {
			off += 4
			continue
		}
		// Extender secuencia permitiendo hasta 1 entrada de relleno/hueco aislado
		runStart := off
		runEnd := off
		validCnt := 0
		badStreak := 0
		monoInc := 0
		totalSteps := 0
		prevRel := uint64(0)
		hasPrev := false
		distinct := make(map[uint64]struct{}, 64)
		minRel := ^uint64(0)
		maxRel := uint64(0)

		for p := off; p+4 <= n; p += 4 {
			rel, ok := validPtr(readU32(p))
			if ok {
				badStreak = 0
				validCnt++
				runEnd = p + 4
				distinct[rel] = struct{}{}
				if rel < minRel {
					minRel = rel
				}
				if rel > maxRel {
					maxRel = rel
				}
				if hasPrev {
					totalSteps++
					// Creciente o salto corto hacia adelante (muy típico en tablas de calibración)
					if rel >= prevRel && rel-prevRel <= 0x20000 {
						monoInc++
					}
				}
				prevRel = rel
				hasPrev = true
			} else {
				badStreak++
				if badStreak >= 2 {
					break
				}
			}
		}

		off = runEnd
		if off <= runStart {
			off = runStart + 4
		}

		if validCnt < minRun || len(distinct) < minRun*3/4 {
			continue
		}
		if totalSteps == 0 {
			continue
		}
		monoRatio := float64(monoInc) / float64(totalSteps)
		if monoRatio < minMono {
			continue
		}
		// La tabla no debe apuntarse a sí misma como único destino; debe cubrir un rango real de calibración
		spanCal := maxRel - minRel
		if spanCal < 0x100 {
			continue
		}
		// Puntuación: prioriza tablas largas, densas, con alta monotonicidad y base explícita (!= 0)
		baseBonus := 1.0
		if baseAddr != 0 {
			baseBonus = 1.35
		}
		score := float64(len(distinct)) * monoRatio * baseBonus
		if score > bestScore {
			bestScore = score
			bestStart = runStart
			bestEnd = runEnd
		}
	}

	if bestScore == 0 {
		return PointerTableInfo{}, 0
	}

	// Construir entradas únicas ordenadas por TargetOffset
	seen := make(map[uint64]PointerTableEntry, int((bestEnd-bestStart)/4))
	for p := bestStart; p+4 <= bestEnd; p += 4 {
		v := readU32(p)
		rel, ok := validPtr(v)
		if !ok {
			continue
		}
		if _, exists := seen[rel]; !exists {
			seen[rel] = PointerTableEntry{
				TableOffset:  p,
				RawPtr:       v,
				TargetOffset: rel,
			}
		}
	}

	entries := make([]PointerTableEntry, 0, len(seen))
	for _, e := range seen {
		entries = append(entries, e)
	}
	sort.Slice(entries, func(i, j int) bool {
		return entries[i].TargetOffset < entries[j].TargetOffset
	})

	targetSet := make(map[uint64]PointerTableEntry, len(entries))
	for i := range entries {
		if i+1 < len(entries) {
			entries[i].NextOffset = entries[i+1].TargetOffset
			diff := entries[i+1].TargetOffset - entries[i].TargetOffset
			if diff <= 65536 {
				entries[i].SpanBytes = int(diff)
			}
		}
		targetSet[entries[i].TargetOffset] = entries[i]
	}

	info := PointerTableInfo{
		Found:            true,
		Arch:             arch,
		BigEndian:        bigEnd,
		BaseAddr:         baseAddr,
		TableFileOffset:  bestStart,
		TableRealAddr:    baseAddr + bestStart,
		EntryCount:       len(entries),
		CalibrationStart: entries[0].TargetOffset,
		CalibrationEnd:   entries[len(entries)-1].TargetOffset,
		Entries:          entries,
		TargetSet:        targetSet,
	}
	return info, bestScore
}

// SugerirDisplayOffset infiere el Display Offset real de Flash para un binario crudo
// combinando el detector de tabla de punteros A9 con el detector de perfil ECU.
func SugerirDisplayOffset(raw []byte) (uint64, string) {
	if len(raw) == 0 {
		return 0, ""
	}
	pt := DetectarTablaPunteros(raw)
	if pt.Found && pt.BaseAddr != 0 {
		return pt.BaseAddr, pt.Arch
	}
	perfil := DetectarPerfilECU(raw)
	fam := strings.ToUpper(perfil.Familia + " " + perfil.Fabricante)
	if strings.Contains(fam, "TRICORE") || strings.Contains(fam, "EDC17") || strings.Contains(fam, "MED17") || strings.Contains(fam, "MEVD17") || strings.Contains(fam, "SIMOS18") || strings.Contains(fam, "SID208") || strings.Contains(fam, "SID209") {
		return 0x80000000, "TriCore (0x80000000)"
	}
	return 0, perfil.Resumen()
}
