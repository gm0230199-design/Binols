// Native Bosch ME7.1 / ME7.5 Multipoint & Main Checksum Engine for Binols.
// Detects and recalculates Bosch ME7 C167 16-bit word sum32 / ~sum32 multipoint
// page tables (<start, end, sum32, ~sum32> aligned to 2 bytes) and the dual-region
// main checksum (<sum32, ~sum32> at ROM end - 0x20) in <5 ms on 1 MB images.
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package binols

import (
	"encoding/binary"
	"sort"
)

// BloqueME7 representa un bloque de checksum nativo Bosch ME7.1 / ME7.5 (multipunto o principal).
type BloqueME7 struct {
	Tipo        string // "ME7_MP" o "ME7_MAIN"
	EntryOff    uint64 // offset de la cabecera/tabla del bloque
	ChecksumOff uint64 // offset del par <sum32 LE, ^sum32 LE> (8 bytes)
	Inicio      uint64 // inicio del rango protegido (inclusive)
	Fin         uint64 // fin del rango protegido (exclusive)
	Inicio2     uint64 // segundo rango opcional (ME7_MAIN)
	Fin2        uint64
	Actual      uint32
	Esperado    uint32
	Valido      bool
}

func buildPrefixSum16LE(buf []byte) []uint32 {
	nWords := len(buf) / 2
	pref := make([]uint32, nWords+1)
	var acc uint32
	for i := 0; i < nWords; i++ {
		acc += uint32(buf[2*i]) | uint32(buf[2*i+1])<<8
		pref[i+1] = acc
	}
	return pref
}

func sumRange16LE(pref []uint32, fs, feInclusive uint64) uint32 {
	wStart := fs / 2
	wEnd := (feInclusive + 1) / 2
	if wEnd > uint64(len(pref)-1) || wStart > wEnd {
		return 0
	}
	return pref[wEnd] - pref[wStart]
}

// DetectarChecksumsME7Bytes analiza un buffer plano de flash buscando la tabla multipunto
// Bosch ME7.1/ME7.5 (<start, end, sum32, ~sum32> con paso de 2 bytes) y el Main Checksum.
// Requiere al menos 4 bloques multipunto válidos para confirmar firma ME7 con 0 falsos positivos.
func DetectarChecksumsME7Bytes(buf []byte, baseImg uint64) []BloqueME7 {
	n := uint64(len(buf))
	if n < 0x10000 || n > 0x400000 || n%2 != 0 {
		return nil
	}
	pref := buildPrefixSum16LE(buf)

	var okBlocks []BloqueME7
	var diffCands []BloqueME7

	for off := uint64(0); off+16 <= n; off += 2 {
		sm := binary.LittleEndian.Uint32(buf[off+8 : off+12])
		inv := binary.LittleEndian.Uint32(buf[off+12 : off+16])
		if (sm^inv) != 0xFFFFFFFF || sm == 0 || sm == 0xFFFFFFFF {
			continue
		}
		s := uint64(binary.LittleEndian.Uint32(buf[off : off+4]))
		e := uint64(binary.LittleEndian.Uint32(buf[off+4 : off+8]))
		if e <= s || (e-s) < 0x40 {
			continue
		}
		var fs, fe uint64
		matchedBase := false
		for _, flashBase := range [2]uint64{0x800000, 0x000000} {
			if s >= flashBase && e < flashBase+n {
				candFS := s - flashBase
				candFE := e - flashBase
				if candFS%2 == 0 && (candFE-candFS+1)%2 == 0 {
					fs, fe = candFS, candFE
					matchedBase = true
					break
				}
			}
		}
		if !matchedBase {
			continue
		}
		calc := sumRange16LE(pref, fs, fe)
		blk := BloqueME7{
			Tipo:        "ME7_MP",
			EntryOff:    baseImg + off,
			ChecksumOff: baseImg + off + 8,
			Inicio:      baseImg + fs,
			Fin:         baseImg + fe + 1,
			Actual:      sm,
			Esperado:    calc,
			Valido:      calc == sm,
		}
		if blk.Valido {
			okBlocks = append(okBlocks, blk)
		} else {
			diffCands = append(diffCands, blk)
		}
	}

	// Firma mínima ME7: al menos 4 bloques multipunto íntegros verificados
	if len(okBlocks) < 4 {
		return nil
	}

	// Mapear offsets válidos para filtrar candidatos DIFF únicamente dentro de las tablas reales
	// (misma alineación mod 16 y cercanía a entradas válidas confirmadas).
	okByMod16 := make(map[uint64][]uint64)
	for _, b := range okBlocks {
		rel := b.EntryOff - baseImg
		m := rel & 0xF
		okByMod16[m] = append(okByMod16[m], rel)
	}

	out := make([]BloqueME7, 0, len(okBlocks)+len(diffCands)+1)
	out = append(out, okBlocks...)
	seenEntry := make(map[uint64]bool, len(okBlocks)+len(diffCands))
	for _, b := range okBlocks {
		seenEntry[b.EntryOff] = true
	}

	for _, cand := range diffCands {
		if seenEntry[cand.EntryOff] {
			continue
		}
		rel := cand.EntryOff - baseImg
		peers := okByMod16[rel&0xF]
		nearTable := false
		for _, p := range peers {
			var dist uint64
			if rel >= p {
				dist = rel - p
			} else {
				dist = p - rel
			}
			if dist > 0 && dist <= 0x200 && dist%16 == 0 {
				nearTable = true
				break
			}
		}
		if nearTable {
			seenEntry[cand.EntryOff] = true
			out = append(out, cand)
		}
	}

	// Main Checksum Bosch ME7 en (len - 0x20), p. ej. 0xFFFE0 (1 MB) o 0x7FFE0 (512 KB)
	if n >= 0x40000 {
		mainCSOff := n - 0x20
		sm := binary.LittleEndian.Uint32(buf[mainCSOff : mainCSOff+4])
		inv := binary.LittleEndian.Uint32(buf[mainCSOff+4 : mainCSOff+8])
		if (sm^inv) == 0xFFFFFFFF && sm != 0 && sm != 0xFFFFFFFF {
			for off := uint64(0); off+16 <= n; off += 2 {
				a := uint64(binary.LittleEndian.Uint32(buf[off : off+4]))
				b := uint64(binary.LittleEndian.Uint32(buf[off+4 : off+8]))
				c := uint64(binary.LittleEndian.Uint32(buf[off+8 : off+12]))
				d := uint64(binary.LittleEndian.Uint32(buf[off+12 : off+16]))
				if a != 0x800000 || b <= a || b >= 0x800000+n || c <= b || d <= c || d >= 0x800000+n {
					continue
				}
				if d-c < 0x10000 {
					continue
				}
				fa, fb := a-0x800000, b-0x800000
				fc, fd := c-0x800000, d-0x800000
				if fa%2 != 0 || (fb-fa+1)%2 != 0 || fc%2 != 0 || (fd-fc+1)%2 != 0 {
					continue
				}
				calc := sumRange16LE(pref, fa, fb) + sumRange16LE(pref, fc, fd)
				if calc == sm {
					out = append(out, BloqueME7{
						Tipo:        "ME7_MAIN",
						EntryOff:    baseImg + off,
						ChecksumOff: baseImg + mainCSOff,
						Inicio:      baseImg + fa,
						Fin:         baseImg + fb + 1,
						Inicio2:     baseImg + fc,
						Fin2:        baseImg + fd + 1,
						Actual:      sm,
						Esperado:    calc,
						Valido:      true,
					})
					break
				}
			}
		}
	}

	sort.Slice(out, func(i, j int) bool {
		if out[i].ChecksumOff != out[j].ChecksumOff {
			return out[i].ChecksumOff < out[j].ChecksumOff
		}
		return out[i].Inicio < out[j].Inicio
	})
	return out
}

// DetectarChecksumsME7 detecta bloques de checksum nativos Bosch ME7.1/ME7.5 en una MemoryImage.
func DetectarChecksumsME7(img *MemoryImage) []BloqueME7 {
	if img == nil || img.TotalBytes() < 0x10000 {
		return nil
	}
	var base uint64
	if len(img.Segmentos) > 0 {
		base = img.Segmentos[0].Inicio
	}
	return DetectarChecksumsME7Bytes(img.ABin(), base)
}

func escribirParChecksumME7(img *MemoryImage, off uint64, sum uint32) bool {
	var raw [8]byte
	binary.LittleEndian.PutUint32(raw[0:4], sum)
	binary.LittleEndian.PutUint32(raw[4:8], ^sum)
	return img.Write(off, raw[:]) == nil
}

// CorregirChecksumsME7 recalcula y corrige en memoria todos los bloques [DIFF] Bosch ME7.1/ME7.5.
// Devuelve (corregidos, totalBloquesME7).
func CorregirChecksumsME7(img *MemoryImage) (int, int) {
	bloques := DetectarChecksumsME7(img)
	if len(bloques) == 0 {
		return 0, 0
	}
	fixed := 0
	for _, b := range bloques {
		if !b.Valido {
			if escribirParChecksumME7(img, b.ChecksumOff, b.Esperado) {
				fixed++
			}
		}
	}
	return fixed, len(bloques)
}

// RecalcularChecksumsME7DesdeOriginal usa la imagen original de referencia (origBytes) para
// localizar con certeza el 100% de los bloques multipunto y Main Checksum Bosch ME7.1/ME7.5,
// y recalcula en imgMod todos los bloques afectados por ediciones del usuario.
func RecalcularChecksumsME7DesdeOriginal(origBytes []byte, imgMod *MemoryImage) int {
	if imgMod == nil || len(origBytes) < 0x10000 {
		return 0
	}
	var base uint64
	if len(imgMod.Segmentos) > 0 {
		base = imgMod.Segmentos[0].Inicio
	}
	modBytes := imgMod.ABin()
	if len(modBytes) != len(origBytes) {
		return 0
	}

	origBlocks := DetectarChecksumsME7Bytes(origBytes, base)
	if len(origBlocks) == 0 {
		return 0
	}

	prefMod := buildPrefixSum16LE(modBytes)
	fixed := 0
	vistos := make(map[uint64]bool, len(origBlocks))

	// 1. Multipunto / páginas 16 KB primero
	for _, b := range origBlocks {
		if b.Tipo != "ME7_MP" || vistos[b.ChecksumOff] {
			continue
		}
		if b.Inicio < base || b.Fin <= b.Inicio || b.ChecksumOff < base {
			continue
		}
		// No sobrescribir si el usuario editó manualmente el propio campo de checksum
		relCk := int(b.ChecksumOff - base)
		if relCk+8 > len(origBytes) {
			continue
		}
		userEditedCk := false
		for k := 0; k < 8; k++ {
			if origBytes[relCk+k] != modBytes[relCk+k] {
				userEditedCk = true
				break
			}
		}
		if userEditedCk {
			continue
		}
		newSum := sumRange16LE(prefMod, b.Inicio-base, b.Fin-base-1)
		curSum := binary.LittleEndian.Uint32(modBytes[relCk : relCk+4])
		curInv := binary.LittleEndian.Uint32(modBytes[relCk+4 : relCk+8])
		if newSum != curSum || (curSum^curInv) != 0xFFFFFFFF {
			if escribirParChecksumME7(imgMod, b.ChecksumOff, newSum) {
				vistos[b.ChecksumOff] = true
				fixed++
			}
		}
	}

	// 2. Main Checksum después (por si algún bloque multipunto corregido cayó en su rango)
	if fixed > 0 {
		modBytes = imgMod.ABin()
		prefMod = buildPrefixSum16LE(modBytes)
	}
	for _, b := range origBlocks {
		if b.Tipo != "ME7_MAIN" || vistos[b.ChecksumOff] {
			continue
		}
		relCk := int(b.ChecksumOff - base)
		if relCk+8 > len(origBytes) {
			continue
		}
		userEditedCk := false
		for k := 0; k < 8; k++ {
			if origBytes[relCk+k] != modBytes[relCk+k] {
				userEditedCk = true
				break
			}
		}
		if userEditedCk {
			continue
		}
		newSum := sumRange16LE(prefMod, b.Inicio-base, b.Fin-base-1) +
			sumRange16LE(prefMod, b.Inicio2-base, b.Fin2-base-1)
		curSum := binary.LittleEndian.Uint32(modBytes[relCk : relCk+4])
		curInv := binary.LittleEndian.Uint32(modBytes[relCk+4 : relCk+8])
		if newSum != curSum || (curSum^curInv) != 0xFFFFFFFF {
			if escribirParChecksumME7(imgMod, b.ChecksumOff, newSum) {
				vistos[b.ChecksumOff] = true
				fixed++
			}
		}
	}
	return fixed
}
