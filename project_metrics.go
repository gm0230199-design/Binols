// Project integrity metrics (8-bit sum, CRC32/CVN), smart similar-binary
// analyzer, and IMMO/EEPROM-safe calibration transfer engine for Binols 7.2.2.
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package binols

import (
	"bytes"
	"hash/crc32"
)

// MetricasBinario resume la integridad de la imagen original vs modificada.
type MetricasBinario struct {
	SizeBytes  int
	OrigSum8   uint64
	CurSum8    uint64
	OrigCRC32  uint32
	CurCRC32   uint32
	DiffBytes  int
	DiffBlocks int
}

// CalcularMetricasBinario calcula suma 8-bit, CRC32 (CVN) y diferencias entre orig y cur.
func CalcularMetricasBinario(orig, cur []byte) MetricasBinario {
	m := MetricasBinario{
		SizeBytes: len(cur),
	}
	if len(cur) == 0 && len(orig) > 0 {
		m.SizeBytes = len(orig)
	}
	for _, b := range orig {
		m.OrigSum8 += uint64(b)
	}
	for _, b := range cur {
		m.CurSum8 += uint64(b)
	}
	if len(orig) > 0 {
		m.OrigCRC32 = crc32.ChecksumIEEE(orig)
	}
	if len(cur) > 0 {
		m.CurCRC32 = crc32.ChecksumIEEE(cur)
	}
	n := len(orig)
	if len(cur) < n {
		n = len(cur)
	}
	inBlk := false
	for i := 0; i < n; i++ {
		if orig[i] != cur[i] {
			m.DiffBytes++
			if !inBlk {
				m.DiffBlocks++
				inBlk = true
			}
		} else {
			inBlk = false
		}
	}
	return m
}

// ImmoZone describe una región sensible (IMMO / VIN / EEPROM / Bootloader OTP) protegida contra sobrescritura.
type ImmoZone struct {
	Start  uint64
	End    uint64 // inclusive
	Reason string
}

// AnalisisSimilitudBinario resume la comparación inteligente entre dos volcados binarios.
type AnalisisSimilitudBinario struct {
	SimilarityPct float64
	MatchedBytes  int
	ComparedBytes int
	BestOffset    int64
	CurSize       int
	CandSize      int
	ImmoZones     []ImmoZone
}

func isValidVINByte(b byte) bool {
	if b >= '0' && b <= '9' {
		return true
	}
	if b >= 'A' && b <= 'Z' && b != 'I' && b != 'O' && b != 'Q' {
		return true
	}
	return false
}

// DetectarZonasProtegidasIMMO escanea marcas comunes de IMMO, VIN (17 caracteres alfanuméricos
// con prefijos WMI conocidos) y sectores OTP/Boot/EEPROM típicos de ECUs automotrices.
func DetectarZonasProtegidasIMMO(data []byte, base uint64) []ImmoZone {
	if len(data) == 0 {
		return nil
	}
	var zones []ImmoZone
	addZone := func(startRel, endRel int, reason string) {
		if startRel < 0 {
			startRel = 0
		}
		if endRel >= len(data) {
			endRel = len(data) - 1
		}
		if endRel < startRel {
			return
		}
		s := base + uint64(startRel)
		e := base + uint64(endRel)
		for i := range zones {
			if s <= zones[i].End+1 && e+1 >= zones[i].Start {
				if s < zones[i].Start {
					zones[i].Start = s
				}
				if e > zones[i].End {
					zones[i].End = e
				}
				return
			}
		}
		zones = append(zones, ImmoZone{Start: s, End: e, Reason: reason})
	}

	// 1) Sector de arranque / vectores / OTP inicial típico en dumps completos (>= 512 KiB)
	if len(data) >= 512*1024 {
		addZone(0, 0x3FFF, "Boot / OTP / Vector Table (0x0000..0x3FFF)")
	}

	// 2) Firmas ASCII explícitas de IMMO / EEPROM / SKC / PIN (mayúsculas ASCII 1:1 para preservar offsets exactos)
	upper := make([]byte, len(data))
	for i, b := range data {
		if b >= 'a' && b <= 'z' {
			upper[i] = b - 32
		} else {
			upper[i] = b
		}
	}
	sigs := [][]byte{
		[]byte("IMMO"),
		[]byte("IMMOBIL"),
		[]byte("EEPROM"),
		[]byte("WFS"),
		[]byte("VIN:"),
	}
	for _, sig := range sigs {
		pos := 0
		for pos < len(upper) {
			idx := bytes.Index(upper[pos:], sig)
			if idx < 0 {
				break
			}
			absIdx := pos + idx
			// Proteger bloque alineado de 256 bytes alrededor de la firma
			blkStart := (absIdx / 256) * 256
			blkEnd := blkStart + 255
			addZone(blkStart, blkEnd, "IMMO/EEPROM ("+string(sig)+")")
			pos = absIdx + len(sig)
			if len(zones) >= 32 {
				break
			}
		}
	}

	// 3) Detección conservadora de VIN ISO-3779 (17 chars con prefijo WMI conocido + dígitos finales)
	wmiPrefixes := [][]byte{
		[]byte("WVW"), []byte("WAU"), []byte("WBA"), []byte("WDB"), []byte("WDD"),
		[]byte("WP0"), []byte("VSS"), []byte("TMB"), []byte("VF1"), []byte("VF3"),
		[]byte("ZFA"), []byte("ZAR"), []byte("WF0"), []byte("1G1"), []byte("1FA"),
		[]byte("2HG"), []byte("JT"), []byte("KMH"), []byte("SAL"), []byte("YV1"),
	}
	for _, wmi := range wmiPrefixes {
		pos := 0
		for pos+17 <= len(data) {
			idx := bytes.Index(data[pos:], wmi)
			if idx < 0 {
				break
			}
			absIdx := pos + idx
			if absIdx+17 > len(data) {
				break
			}
			valid := true
			digitsTail := 0
			for k := 0; k < 17; k++ {
				ch := data[absIdx+k]
				if !isValidVINByte(ch) {
					valid = false
					break
				}
				if k >= 11 && ch >= '0' && ch <= '9' {
					digitsTail++
				}
			}
			if valid && digitsTail >= 4 {
				blkStart := (absIdx / 64) * 64
				blkEnd := blkStart + 63
				addZone(blkStart, blkEnd, "VIN ("+string(data[absIdx:absIdx+17])+")")
			}
			pos = absIdx + 17
		}
	}
	return zones
}

// AnalizarSimilitudBinarios calcula similitud porcentual, offset óptimo de alineación
// (cuando difieren los tamaños) y las zonas IMMO/VIN detectadas en cur.
func AnalizarSimilitudBinarios(cur, cand []byte, base uint64) AnalisisSimilitudBinario {
	res := AnalisisSimilitudBinario{
		CurSize:   len(cur),
		CandSize:  len(cand),
		ImmoZones: DetectarZonasProtegidasIMMO(cur, base),
	}
	if len(cur) == 0 || len(cand) == 0 {
		return res
	}

	// Buscar mejor offset cuando hay diferencia de tamaño (ej. Boot vs OBD parcial)
	bestOff := int64(0)
	if len(cur) != len(cand) {
		bestOff = detectarMejorOffsetBinarios(cur, cand)
	}
	res.BestOffset = bestOff

	matched := 0
	compared := 0
	for i := 0; i < len(cur); i++ {
		j := int64(i) + bestOff
		if j < 0 || j >= int64(len(cand)) {
			continue
		}
		compared++
		if cur[i] == cand[j] {
			matched++
		}
	}
	res.MatchedBytes = matched
	res.ComparedBytes = compared
	if compared > 0 {
		res.SimilarityPct = (float64(matched) / float64(compared)) * 100.0
	}
	return res
}

func detectarMejorOffsetBinarios(cur, cand []byte) int64 {
	// Probar primero offset 0 y diferencias de tamaño exactas (alineado al inicio o al final)
	candidates := []int64{0, int64(len(cand)) - int64(len(cur))}
	// Muestrear un bloque de 64 bytes no vacío del medio del archivo más pequeño
	small, big, inverted := cur, cand, false
	if len(cand) < len(cur) {
		small, big, inverted = cand, cur, true
	}
	if len(small) >= 256 {
		for _, frac := range []int{4, 2, 3} {
			pos := (len(small) * frac) / 8
			if pos+64 > len(small) {
				continue
			}
			needle := small[pos : pos+64]
			if isUniformSlice(needle) {
				continue
			}
			if found := bytes.Index(big, needle); found >= 0 {
				off := int64(found - pos)
				if inverted {
					off = -off
				}
				candidates = append(candidates, off)
			}
		}
	}
	bestOff := int64(0)
	bestScore := -1
	stride := 1
	if len(cur) > 65536 {
		stride = len(cur) / 16384
	}
	for _, off := range candidates {
		score := 0
		for i := 0; i < len(cur); i += stride {
			j := int64(i) + off
			if j >= 0 && j < int64(len(cand)) && cur[i] == cand[j] {
				score++
			}
		}
		if score > bestScore {
			bestScore = score
			bestOff = off
		}
	}
	return bestOff
}

func isUniformSlice(b []byte) bool {
	if len(b) == 0 {
		return true
	}
	first := b[0]
	for i := 1; i < len(b); i++ {
		if b[i] != first {
			return false
		}
	}
	return true
}

func addrInImmoZones(addr uint64, zones []ImmoZone) bool {
	for _, z := range zones {
		if addr >= z.Start && addr <= z.End {
			return true
		}
	}
	return false
}

// CalcularTransferenciaMapasSimilares calcula los ByteRunDelta para transferir únicamente
// las regiones de mapas definidos desde cand hacia cur (aplicando offset), excluyendo
// opcionalmente las direcciones que caigan dentro de zonas IMMO/VIN protegidas.
func CalcularTransferenciaMapasSimilares(cur, cand []byte, base uint64, ecu *Ecu, offset int64, excludeImmo bool, immoZones []ImmoZone) (deltas []ByteRunDelta, mapsCopied int, bytesCopied int, skippedImmo int) {
	if len(cur) == 0 || len(cand) == 0 {
		return nil, 0, 0, 0
	}
	work := append([]byte(nil), cur...)
	imgCur := &MemoryImage{Segmentos: []Segmento{{Inicio: base, Bytes: cur}}}

	if ecu != nil && len(ecu.Caracteristicas) > 0 {
		for idx := range ecu.Caracteristicas {
			c := &ecu.Caracteristicas[idx]
			if c.Address == nil {
				continue
			}
			off, ok := ecu.ResolverDireccion(imgCur, *c.Address)
			if !ok || off < base {
				continue
			}
			rows, cols := 1, 1
			if len(c.Dims) >= 2 && c.Dims[0] > 0 && c.Dims[1] > 0 {
				rows, cols = c.Dims[0], c.Dims[1]
			} else if len(c.Dims) == 1 && c.Dims[0] > 0 {
				cols = c.Dims[0]
			}
			elemSize := c.Format.Tamano()
			if elemSize < 1 {
				elemSize = 1
			}
			mapChanged := false
			for r := 0; r < rows; r++ {
				for col := 0; col < cols; col++ {
					cellAddr := CellByteOffset(off, r, col, rows, cols, elemSize, c.SkipBytes, c.RowSkipBytes, c.AxisXMirror, c.AxisYMirror)
					for k := 0; k < elemSize; k++ {
						abs := cellAddr + uint64(k)
						if abs < base {
							continue
						}
						relCur := int(abs - base)
						if relCur < 0 || relCur >= len(work) {
							continue
						}
						if excludeImmo && addrInImmoZones(abs, immoZones) {
							skippedImmo++
							continue
						}
						relCand := int64(relCur) + offset
						if relCand < 0 || relCand >= int64(len(cand)) {
							continue
						}
						if work[relCur] != cand[relCand] {
							work[relCur] = cand[relCand]
							mapChanged = true
						}
					}
				}
			}
			if mapChanged {
				mapsCopied++
			}
		}
	} else {
		// Sin definiciones de mapas: transferir diferencias fuera de zonas IMMO
		for i := 0; i < len(work); i++ {
			abs := base + uint64(i)
			if excludeImmo && addrInImmoZones(abs, immoZones) {
				skippedImmo++
				continue
			}
			j := int64(i) + offset
			if j < 0 || j >= int64(len(cand)) {
				continue
			}
			if work[i] != cand[j] {
				work[i] = cand[j]
			}
		}
	}
	deltas, bytesCopied = CalcularByteRunDeltas(cur, work, base)
	return deltas, mapsCopied, bytesCopied, skippedImmo
}
