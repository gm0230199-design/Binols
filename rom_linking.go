// Multi-ROM project linking with automatic map offset realignment and
// 64-bit word-stride universal Hex Compare with diff-density profile for Binols 7.2.2.
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package binols

import (
	"encoding/binary"
	"fmt"
	"math"
	"path/filepath"
	"time"
)

// LinkedROMEntry representa un binario externo enlazado a un proyecto .bproj v2 con offsets realineados.
type LinkedROMEntry struct {
	ID            string           `json:"id"`
	Name          string           `json:"name"`
	FilePath      string           `json:"file_path,omitempty"`
	SizeBytes     int              `json:"size_bytes"`
	SHA256        string           `json:"sha256"`
	GlobalOffset  int64            `json:"global_offset"`
	SimilarityPct float64          `json:"similarity_pct"`
	MapOffsets    map[string]int64 `json:"map_offsets,omitempty"`
	AddedAt       string           `json:"added_at"`
}

// HexDiffSpan representa un rango contiguo de diferencias detectado entre dos fuentes binarias.
type HexDiffSpan struct {
	AddrA   uint64 `json:"addr_a"`
	AddrB   uint64 `json:"addr_b"`
	Length  int    `json:"length"`
	MapName string `json:"map_name,omitempty"`
	SampleA []byte `json:"sample_a,omitempty"`
	SampleB []byte `json:"sample_b,omitempty"`
}

// HexCompareResult resume la comparación byte a byte acelerada por palabras de 64 bits
// e incluye el perfil normalizado de densidad [0..1] para la barra superior interactiva.
type HexCompareResult struct {
	OverlapBytes  int
	DiffBytes     int
	SameBytes     int
	SimilarityPct float64
	OffsetB       int64
	Spans         []HexDiffSpan
	Density       []float64
}

// EstimarOffsetGlobalROM encuentra el desplazamiento óptimo (en pasos de 16 B hasta ±16 KiB)
// que maximiza la coincidencia de bytes no triviales (distintos de 0x00 y 0xFF) entre orig y cand.
func EstimarOffsetGlobalROM(orig, cand []byte) (int64, float64) {
	if len(orig) == 0 || len(cand) == 0 {
		return 0, 0
	}
	evalAt := func(off int64, stride int) (int, int) {
		same, total := 0, 0
		for i := 0; i < len(orig); i += stride {
			j := int64(i) + off
			if j < 0 || j >= int64(len(cand)) {
				continue
			}
			a := orig[i]
			b := cand[j]
			if (a == 0x00 || a == 0xFF) && a == b {
				continue
			}
			total++
			if a == b {
				same++
			}
		}
		return same, total
	}

	stride := len(orig) / 8192
	if stride < 1 {
		stride = 1
	}
	bestOff := int64(0)
	s0, t0 := evalAt(0, stride)
	bestScore := float64(0)
	if t0 > 0 {
		bestScore = float64(s0) / float64(t0)
	}
	// Si en offset 0 ya supera 85% de similitud útil, evitamos desplazar falsamente zonas comunes.
	if bestScore < 0.85 {
		const maxShift = 16384
		for off := int64(-maxShift); off <= maxShift; off += 16 {
			if off == 0 {
				continue
			}
			s, tot := evalAt(off, stride*2)
			if tot < 32 {
				continue
			}
			sc := float64(s) / float64(tot)
			if sc > bestScore+0.04 {
				bestScore = sc
				bestOff = off
			}
		}
		// Refinar byte a byte alrededor de bestOff (±16 B)
		if bestOff != 0 {
			center := bestOff
			for off := center - 16; off <= center+16; off++ {
				s, tot := evalAt(off, stride)
				if tot < 32 {
					continue
				}
				sc := float64(s) / float64(tot)
				if sc > bestScore {
					bestScore = sc
					bestOff = off
				}
			}
		}
	}

	// Calcular similitud real exacta en el solapamiento con bestOff
	res := CompararFuentesHex64(orig, cand, 0, bestOff, nil, 32)
	return bestOff, res.SimilarityPct
}

// realinearMapaPorHuella busca la copia más parecida de un bloque de mapa (origSlice) dentro de cand
// alrededor de expectedIdx (±8 KiB), devolviendo el delta adicional respecto a expectedIdx.
func realinearMapaPorHuella(origSlice, cand []byte, expectedIdx int64, elemStep int) (int64, bool) {
	n := len(origSlice)
	if n < 8 || len(cand) < n {
		return 0, false
	}
	if elemStep < 1 {
		elemStep = 2
	}
	// Comprobar que el mapa original no sea plano (todo 0x00 o todo igual)
	allSame := true
	for i := 1; i < n; i++ {
		if origSlice[i] != origSlice[0] {
			allSame = false
			break
		}
	}
	if allSame {
		return 0, false
	}

	// Si en expectedIdx ya coincide >=92% de bytes, mantener delta 0
	if expectedIdx >= 0 && int(expectedIdx)+n <= len(cand) {
		same := 0
		for i := 0; i < n; i++ {
			if origSlice[i] == cand[int(expectedIdx)+i] {
				same++
			}
		}
		if float64(same)/float64(n) >= 0.92 {
			return 0, true
		}
	}

	// Firma normalizada de diferencias entre bytes consecutivos (invariante frente a +offset constante de tuning)
	const searchRadius = int64(8192)
	lo := expectedIdx - searchRadius
	if lo < 0 {
		lo = 0
	}
	hi := expectedIdx + searchRadius
	if hi > int64(len(cand)-n) {
		hi = int64(len(cand) - n)
	}
	if lo > hi {
		return 0, false
	}

	bestPos := expectedIdx
	bestCost := math.MaxFloat64
	sampleStride := 1
	if n > 128 {
		sampleStride = n / 64
	}
	for pos := lo; pos <= hi; pos += int64(elemStep) {
		p := int(pos)
		var gradCost, absCost float64
		cnt := 0
		for i := elemStep; i < n; i += sampleStride {
			dOrig := int(origSlice[i]) - int(origSlice[i-elemStep])
			dCand := int(cand[p+i]) - int(cand[p+i-elemStep])
			diffG := dOrig - dCand
			if diffG < 0 {
				diffG = -diffG
			}
			diffA := int(origSlice[i]) - int(cand[p+i])
			if diffA < 0 {
				diffA = -diffA
			}
			gradCost += float64(diffG)
			absCost += float64(diffA) * 0.25
			cnt++
		}
		if cnt == 0 {
			continue
		}
		cost := (gradCost + absCost) / float64(cnt)
		if cost < bestCost {
			bestCost = cost
			bestPos = pos
			if cost < 0.5 {
				break
			}
		}
	}
	if bestCost > 18.0 {
		return 0, false
	}
	return bestPos - expectedIdx, true
}

// VincularROMAlProyecto analiza un binario candidato frente a la ROM original del proyecto,
// estima su offset global y realinea individualmente los mapas desplazados entre revisiones SW.
func VincularROMAlProyecto(orig []byte, base uint64, ecu *Ecu, name, filePath string, cand []byte) LinkedROMEntry {
	if name == "" && filePath != "" {
		name = filepath.Base(filePath)
	}
	if name == "" {
		name = "Linked_ROM"
	}
	globOff, simPct := EstimarOffsetGlobalROM(orig, cand)
	mapOffsets := make(map[string]int64)

	if ecu != nil && len(orig) > 0 && len(cand) > 0 {
		origImg := &MemoryImage{Segmentos: []Segmento{{Inicio: base, Bytes: orig}}}
		for i := range ecu.Caracteristicas {
			c := &ecu.Caracteristicas[i]
			if c.Address == nil || c.Nombre == "" {
				continue
			}
			absAddr, ok := ecu.ResolverDireccion(origImg, *c.Address)
			if !ok || absAddr < base {
				continue
			}
			rel := int(absAddr - base)
			sz := c.Format.Tamano()
			if sz <= 0 {
				sz = 1
			}
			cells := 1
			for _, dm := range c.Dims {
				if dm > 0 {
					cells *= dm
				}
			}
			byteLen := cells * sz
			if byteLen < 8 || rel < 0 || rel+byteLen > len(orig) {
				continue
			}
			expected := int64(rel) + globOff
			if localDelta, okR := realinearMapaPorHuella(orig[rel:rel+byteLen], cand, expected, sz); okR {
				totalOff := globOff + localDelta
				if totalOff != 0 {
					mapOffsets[c.Nombre] = totalOff
				}
			}
		}
	}
	if len(mapOffsets) == 0 {
		mapOffsets = nil
	}
	h := sha256HexBytes(cand)
	return LinkedROMEntry{
		ID:            "rom_" + h[:8],
		Name:          name,
		FilePath:      filePath,
		SizeBytes:     len(cand),
		SHA256:        h,
		GlobalOffset:  globOff,
		SimilarityPct: simPct,
		MapOffsets:    mapOffsets,
		AddedAt:       time.Now().UTC().Format(time.RFC3339),
	}
}

type mapAddrRange struct {
	start uint64
	end   uint64
	name  string
}

func construirIndiceRangosMapa(ecu *Ecu, base uint64, size int) []mapAddrRange {
	if ecu == nil || size <= 0 {
		return nil
	}
	dummy := &MemoryImage{Segmentos: []Segmento{{Inicio: base, Bytes: make([]byte, 1)}}}
	var out []mapAddrRange
	for i := range ecu.Caracteristicas {
		c := &ecu.Caracteristicas[i]
		if c.Address == nil {
			continue
		}
		// Usar dirección directa o resuelta dentro del rango [base, base+size)
		addr := *c.Address
		if res, ok := ecu.ResolverDireccion(dummy, addr); ok {
			addr = res
		}
		if addr < base || addr >= base+uint64(size) {
			continue
		}
		sz := c.Format.Tamano()
		if sz <= 0 {
			sz = 1
		}
		cells := 1
		for _, dm := range c.Dims {
			if dm > 0 {
				cells *= dm
			}
		}
		out = append(out, mapAddrRange{
			start: addr,
			end:   addr + uint64(cells*sz),
			name:  c.Nombre,
		})
	}
	return out
}

func buscarNombreMapaEnRangos(ranges []mapAddrRange, addr uint64) string {
	for _, r := range ranges {
		if addr >= r.start && addr < r.end {
			return r.name
		}
	}
	return ""
}

// CompararFuentesHex64 compara cualesquiera dos fuentes binarias (srcA vs srcB desplazada por offsetB)
// escaneando palabras de 64 bits en paralelo a memoria para máxima velocidad (<4 ms en 4..16 MiB),
// agrupando bloques modificados y generando el vector Density[0..densityBuckets-1] para la barra visual.
func CompararFuentesHex64(srcA, srcB []byte, baseAddr uint64, offsetB int64, ecu *Ecu, densityBuckets int) HexCompareResult {
	if densityBuckets <= 0 {
		densityBuckets = 256
	}
	res := HexCompareResult{
		OffsetB: offsetB,
		Density: make([]float64, densityBuckets),
	}
	if len(srcA) == 0 || len(srcB) == 0 {
		return res
	}

	startA := 0
	if offsetB < 0 {
		startA = int(-offsetB)
	}
	if startA >= len(srcA) {
		return res
	}
	maxLen := len(srcA) - startA
	remB := len(srcB) - int(int64(startA)+offsetB)
	if remB <= 0 {
		return res
	}
	if remB < maxLen {
		maxLen = remB
	}
	res.OverlapBytes = maxLen

	subA := srcA[startA : startA+maxLen]
	startB := int(int64(startA) + offsetB)
	subB := srcB[startB : startB+maxLen]

	bucketDiffs := make([]int, densityBuckets)
	bucketTotals := make([]int, densityBuckets)
	for b := 0; b < densityBuckets; b++ {
		lo := b * maxLen / densityBuckets
		hi := (b + 1) * maxLen / densityBuckets
		if hi > lo {
			bucketTotals[b] = hi - lo
		}
	}

	mapRanges := construirIndiceRangosMapa(ecu, baseAddr, len(srcA))

	inSpan := false
	spanStart := 0
	closeSpan := func(endExcl int) {
		if !inSpan || endExcl <= spanStart {
			inSpan = false
			return
		}
		ln := endExcl - spanStart
		sampLen := ln
		if sampLen > 8 {
			sampLen = 8
		}
		absA := baseAddr + uint64(startA+spanStart)
		absB := baseAddr + uint64(startB+spanStart)
		res.Spans = append(res.Spans, HexDiffSpan{
			AddrA:   absA,
			AddrB:   absB,
			Length:  ln,
			MapName: buscarNombreMapaEnRangos(mapRanges, absA),
			SampleA: append([]byte(nil), subA[spanStart:spanStart+sampLen]...),
			SampleB: append([]byte(nil), subB[spanStart:spanStart+sampLen]...),
		})
		inSpan = false
	}

	// Scan acelerado por bloques de 64 bits (8 bytes por iteración)
	i := 0
	n64 := maxLen &^ 7
	for i < n64 {
		wA := binary.LittleEndian.Uint64(subA[i : i+8])
		wB := binary.LittleEndian.Uint64(subB[i : i+8])
		if wA == wB {
			if inSpan {
				closeSpan(i)
			}
			i += 8
			continue
		}
		for k := 0; k < 8; k++ {
			pos := i + k
			if subA[pos] != subB[pos] {
				res.DiffBytes++
				bIdx := pos * densityBuckets / maxLen
				if bIdx >= densityBuckets {
					bIdx = densityBuckets - 1
				}
				bucketDiffs[bIdx]++
				if !inSpan {
					inSpan = true
					spanStart = pos
				}
			} else if inSpan {
				closeSpan(pos)
			}
		}
		i += 8
	}
	for ; i < maxLen; i++ {
		if subA[i] != subB[i] {
			res.DiffBytes++
			bIdx := i * densityBuckets / maxLen
			if bIdx >= densityBuckets {
				bIdx = densityBuckets - 1
			}
			bucketDiffs[bIdx]++
			if !inSpan {
				inSpan = true
				spanStart = i
			}
		} else if inSpan {
			closeSpan(i)
		}
	}
	if inSpan {
		closeSpan(maxLen)
	}

	res.SameBytes = res.OverlapBytes - res.DiffBytes
	if res.OverlapBytes > 0 {
		res.SimilarityPct = 100.0 * float64(res.SameBytes) / float64(res.OverlapBytes)
	}
	for b := 0; b < densityBuckets; b++ {
		if bucketTotals[b] > 0 && bucketDiffs[b] > 0 {
			ratio := float64(bucketDiffs[b]) / float64(bucketTotals[b])
			// Escala logarítmica/raíz suave para que incluso 1 mapa tocado en un bucket grande destaque en la tira
			vis := math.Sqrt(ratio)
			if vis < 0.14 {
				vis = 0.14
			}
			if vis > 1.0 {
				vis = 1.0
			}
			res.Density[b] = vis
		}
	}
	return res
}

// FormatearMuestraHex formatea un slice corto de bytes en hex separado por espacios ("12 AF 04...").
func FormatearMuestraHex(b []byte, maxBytes int) string {
	if len(b) == 0 {
		return "—"
	}
	n := len(b)
	trunc := false
	if maxBytes > 0 && n > maxBytes {
		n = maxBytes
		trunc = true
	}
	out := make([]byte, 0, n*3+4)
	for i := 0; i < n; i++ {
		if i > 0 {
			out = append(out, ' ')
		}
		out = append(out, fmt.Sprintf("%02X", b[i])...)
	}
	if trunc {
		out = append(out, '.', '.')
	}
	return string(out)
}
