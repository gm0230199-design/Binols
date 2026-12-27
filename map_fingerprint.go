// Fast (<20 ms) Structural Same-ROM Twin Map Fingerprinting Engine for Binols 7.2.2.
// Computes scale-invariant structural fingerprints per map/candidate:
//   - Dimensions + 32-bucket normalized value histogram
//   - 64-bucket signed horizontal + vertical derivative histogram
//   - Weighted cosine similarity (0..100%)
// Directly feeds Binols Parallel Maps (Ctrl+Alt+P) for 1-click synchronized editing.
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package binols

import (
	"encoding/binary"
	"math"
	"sort"
	"strings"
)

// MapFingerprint almacena la huella estructural invariante a offset/escala de un mapa ECU.
type MapFingerprint struct {
	Rows      int
	Cols      int
	ValHist   [32]float64
	DerivHist [64]float64
	MinVal    float64
	MaxVal    float64
	MeanVal   float64
	StdVal    float64
	Valid     bool
}

// TwinMapMatch describe un mapa gemelo/similar hallado dentro de la misma ROM.
type TwinMapMatch struct {
	MapIdx        int     `json:"map_idx"` // >=0 si pertenece a ecu.Caracteristicas, -1 si es ventana cruda en ROM
	Name          string  `json:"name"`
	Addr          uint64  `json:"addr"`
	Rows          int     `json:"rows"`
	Cols          int     `json:"cols"`
	SimilarityPct float64 `json:"similarity_pct"`
	Source        string  `json:"source"` // "A2L/MapPack" o "RawROM"
	Selected      bool    `json:"selected"`
}

// CalcularHuellaDatos calcula la huella estructural (32 buckets valor + 64 buckets derivadas con signo)
// sobre una matriz plana de valores reales de tamaño rows*cols.
func CalcularHuellaDatos(vals []float64, rows, cols int) MapFingerprint {
	var fp MapFingerprint
	n := len(vals)
	if n < 4 || rows <= 0 || cols <= 0 {
		return fp
	}
	fp.Rows = rows
	fp.Cols = cols
	minV, maxV := math.Inf(1), math.Inf(-1)
	sum := 0.0
	for _, v := range vals {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return fp
		}
		if v < minV {
			minV = v
		}
		if v > maxV {
			maxV = v
		}
		sum += v
	}
	mean := sum / float64(n)
	varAcc := 0.0
	for _, v := range vals {
		d := v - mean
		varAcc += d * d
	}
	fp.MinVal = minV
	fp.MaxVal = maxV
	fp.MeanVal = mean
	fp.StdVal = math.Sqrt(varAcc / float64(n))

	span := maxV - minV
	if span < 1e-9 {
		// Mapa plano: bucket central
		fp.ValHist[16] = 1.0
		fp.DerivHist[32] = 1.0
		fp.Valid = true
		return fp
	}

	// 1. Histograma de valores normalizados en 32 buckets
	for _, v := range vals {
		b := int(((v - minV) / span) * 31.9999)
		if b < 0 {
			b = 0
		} else if b > 31 {
			b = 31
		}
		fp.ValHist[b]++
	}
	normalizarL2Slice(fp.ValHist[:])

	// 2. Histograma de derivadas con signo (horizontal + vertical) en 64 buckets [-span..+span]
	dCount := 0
	for r := 0; r < rows; r++ {
		for c := 0; c < cols; c++ {
			idx := r*cols + c
			if idx >= n {
				break
			}
			if c+1 < cols && idx+1 < n {
				dv := (vals[idx+1] - vals[idx]) / span // en [-1..+1]
				b := int((dv*0.5 + 0.5) * 63.9999)
				if b < 0 {
					b = 0
				} else if b > 63 {
					b = 63
				}
				fp.DerivHist[b]++
				dCount++
			}
			if r+1 < rows && idx+cols < n {
				dv := (vals[idx+cols] - vals[idx]) / span
				b := int((dv*0.5 + 0.5) * 63.9999)
				if b < 0 {
					b = 0
				} else if b > 63 {
					b = 63
				}
				fp.DerivHist[b]++
				dCount++
			}
		}
	}
	if dCount > 0 {
		normalizarL2Slice(fp.DerivHist[:])
	}
	fp.Valid = true
	return fp
}

func normalizarL2Slice(v []float64) {
	sq := 0.0
	for _, x := range v {
		sq += x * x
	}
	if sq < 1e-18 {
		return
	}
	inv := 1.0 / math.Sqrt(sq)
	for i := range v {
		v[i] *= inv
	}
}

func dotSlice(a, b []float64) float64 {
	s := 0.0
	for i := range a {
		s += a[i] * b[i]
	}
	return s
}

// SimilitudHuellasMapa devuelve la similitud estructural ponderada en 0..100%.
func SimilitudHuellasMapa(a, b MapFingerprint) float64 {
	if !a.Valid || !b.Valid {
		return 0
	}
	cosVal := dotSlice(a.ValHist[:], b.ValHist[:])
	cosDer := dotSlice(a.DerivHist[:], b.DerivHist[:])
	dimScore := 0.0
	if a.Rows == b.Rows && a.Cols == b.Cols {
		dimScore = 1.0
	} else if a.Rows == b.Cols && a.Cols == b.Rows {
		dimScore = 0.85
	} else {
		ar := float64(a.Rows*a.Cols)
		br := float64(b.Rows*b.Cols)
		if ar > 0 && br > 0 {
			dimScore = math.Min(ar, br) / math.Max(ar, br)
		}
	}
	score := (0.45*cosVal + 0.45*cosDer + 0.10*dimScore) * 100.0
	if score < 0 {
		return 0
	}
	if score > 100 {
		return 100
	}
	return score
}

func leerValoresCrudosMapa(img *MemoryImage, ecu *Ecu, c *Characteristic) ([]float64, int, int, uint64, bool) {
	if img == nil || c == nil || c.Address == nil {
		return nil, 0, 0, 0, false
	}
	off := *c.Address
	if ecu != nil {
		if r, ok := ecu.ResolverDireccion(img, *c.Address); ok {
			off = r
		}
	}
	rows, cols := dimsDeMapa(c)
	n := rows * cols
	if n < 4 || n > 16384 {
		return nil, 0, 0, 0, false
	}
	vals := make([]float64, n)
	for r := 0; r < rows; r++ {
		for col := 0; col < cols; col++ {
			addr := addrCeldaEnMapa(off, c, r, col, cols)
			v, err := LeerValor(img, addr, c.Format, c.ByteOrder, c.Format.Tamano())
			if err != nil {
				return nil, 0, 0, 0, false
			}
			vals[r*cols+col] = valorAFloat(v)
		}
	}
	return vals, rows, cols, off, true
}

func valorAFloat(v Valor) float64 {
	switch v.Kind {
	case ValorReal:
		return v.Real
	case ValorEntero:
		return float64(v.Entero)
	default:
		return 0
	}
}

// CalcularHuellaMapa calcula el fingerprint estructural del mapa c sobre img.
func CalcularHuellaMapa(img *MemoryImage, ecu *Ecu, c *Characteristic) (MapFingerprint, uint64, bool) {
	vals, rows, cols, off, ok := leerValoresCrudosMapa(img, ecu, c)
	if !ok {
		return MapFingerprint{}, 0, false
	}
	fp := CalcularHuellaDatos(vals, rows, cols)
	return fp, off, fp.Valid
}

// BuscarMapasGemelosEnROM busca mapas gemelos/similares a ecu.Caracteristicas[refIdx]
// tanto entre los demás mapas del proyecto como (opcionalmente) en toda la ROM cruda.
func BuscarMapasGemelosEnROM(img *MemoryImage, ecu *Ecu, refIdx int, minSimPct float64, scanRawROM bool) []TwinMapMatch {
	if img == nil || ecu == nil || refIdx < 0 || refIdx >= len(ecu.Caracteristicas) {
		return nil
	}
	if minSimPct <= 0 {
		minSimPct = 75.0
	}
	refChar := &ecu.Caracteristicas[refIdx]
	refFP, refAddr, ok := CalcularHuellaMapa(img, ecu, refChar)
	if !ok {
		return nil
	}

	var matches []TwinMapMatch
	seenAddr := map[uint64]bool{refAddr: true}

	// 1. Comparación estructural contra todos los mapas conocidos del ECU (A2L/MapPack/Potenciales)
	for i := range ecu.Caracteristicas {
		if i == refIdx {
			continue
		}
		c := &ecu.Caracteristicas[i]
		fp, addr, ok2 := CalcularHuellaMapa(img, ecu, c)
		if !ok2 || seenAddr[addr] {
			continue
		}
		sim := SimilitudHuellasMapa(refFP, fp)
		if sim >= minSimPct {
			seenAddr[addr] = true
			matches = append(matches, TwinMapMatch{
				MapIdx:        i,
				Name:          c.Nombre,
				Addr:          addr,
				Rows:          fp.Rows,
				Cols:          fp.Cols,
				SimilarityPct: sim,
				Source:        "A2L/MapPack",
				Selected:      sim >= 88.0,
			})
		}
	}

	// 2. Escaneo rápido de ROM cruda buscando copias no etiquetadas del mismo formato/tamaño
	if scanRawROM && refFP.StdVal > 1e-6 {
		elemSz := refChar.Format.Tamano()
		if elemSz >= 1 && elemSz <= 4 && refChar.SkipBytes == 0 && refChar.RowSkipBytes == 0 {
			nCells := refFP.Rows * refFP.Cols
			byteSpan := nCells * elemSz
			raw := img.ABin()
			var baseImg uint64
			if len(img.Segmentos) > 0 {
				baseImg = img.Segmentos[0].Inicio
			}
			be := !strings.EqualFold(refChar.ByteOrder, "MSB_FIRST")
			// Paso adaptativo para mantener escaneo <20 ms incluso en ROMs de 2–4 MB
			stride := elemSz
			if len(raw) > 262144 && byteSpan >= 32 {
				stride = 16
			} else if len(raw) > 65536 && stride < 4 {
				stride = 4
			}
			tmpVals := make([]float64, nCells)
			refSpan := refFP.MaxVal - refFP.MinVal

			for off := 0; off+byteSpan <= len(raw) && len(matches) < 200; off += stride {
				absAddr := baseImg + uint64(off)
				// Excluir solapamiento con el propio mapa de referencia
				if absAddr+uint64(byteSpan) > refAddr && absAddr < refAddr+uint64(byteSpan) {
					continue
				}
				if seenAddr[absAddr] {
					continue
				}
				// Rechazo rápido O(1): comprobar dispersión en 6 muestras clave antes de leer todo el mapa
				if !pasaPreFiltroRapido(raw[off:off+byteSpan], refChar.Format, be, nCells, refSpan) {
					continue
				}
				for k := 0; k < nCells; k++ {
					tmpVals[k] = leerCeldaRapida(raw[off+k*elemSz:off+(k+1)*elemSz], refChar.Format, be)
				}
				candFP := CalcularHuellaDatos(tmpVals, refFP.Rows, refFP.Cols)
				if !candFP.Valid {
					continue
				}
				sim := SimilitudHuellasMapa(refFP, candFP)
				if sim >= minSimPct {
					// Refinamiento de pico local: alinear al inicio exacto del mapa gemelo dentro de [off..off+byteSpan/2]
					bestOff, bestSim := off, sim
					maxRefine := off + byteSpan/2
					if maxRefine+byteSpan > len(raw) {
						maxRefine = len(raw) - byteSpan
					}
					for ro := off + elemSz; ro <= maxRefine; ro += elemSz {
						ra := baseImg + uint64(ro)
						if ra+uint64(byteSpan) > refAddr && ra < refAddr+uint64(byteSpan) {
							continue
						}
						for k := 0; k < nCells; k++ {
							tmpVals[k] = leerCeldaRapida(raw[ro+k*elemSz:ro+(k+1)*elemSz], refChar.Format, be)
						}
						rfp := CalcularHuellaDatos(tmpVals, refFP.Rows, refFP.Cols)
						if rfp.Valid {
							rs := SimilitudHuellasMapa(refFP, rfp)
							if rs > bestSim {
								bestSim = rs
								bestOff = ro
							}
						}
					}
					bestAddr := baseImg + uint64(bestOff)
					if !seenAddr[bestAddr] {
						seenAddr[bestAddr] = true
						matches = append(matches, TwinMapMatch{
							MapIdx:        -1,
							Name:          "Twin_" + formatHexAddr6(bestAddr),
							Addr:          bestAddr,
							Rows:          refFP.Rows,
							Cols:          refFP.Cols,
							SimilarityPct: bestSim,
							Source:        "RawROM",
							Selected:      bestSim >= 92.0,
						})
					}
					// Saltar el span desde el pico exacto para evitar duplicados desplazados
					off = bestOff + byteSpan - stride
				}
			}
		}
	}

	sort.Slice(matches, func(i, j int) bool {
		if math.Abs(matches[i].SimilarityPct-matches[j].SimilarityPct) > 0.01 {
			return matches[i].SimilarityPct > matches[j].SimilarityPct
		}
		return matches[i].Addr < matches[j].Addr
	})
	return matches
}

func formatHexAddr6(a uint64) string {
	const hexChars = "0123456789ABCDEF"
	var buf [8]byte
	for i := 7; i >= 0; i-- {
		buf[i] = hexChars[a&0xF]
		a >>= 4
	}
	s := string(buf[:])
	for len(s) > 6 && s[0] == '0' {
		s = s[1:]
	}
	return "0x" + s
}

func leerCeldaRapida(b []byte, f ValueFormat, be bool) float64 {
	switch f {
	case FormatUByte:
		return float64(b[0])
	case FormatSByte:
		return float64(int8(b[0]))
	case FormatUWord:
		if be {
			return float64(binary.BigEndian.Uint16(b))
		}
		return float64(binary.LittleEndian.Uint16(b))
	case FormatSWord:
		if be {
			return float64(int16(binary.BigEndian.Uint16(b)))
		}
		return float64(int16(binary.LittleEndian.Uint16(b)))
	case FormatULong:
		if be {
			return float64(binary.BigEndian.Uint32(b))
		}
		return float64(binary.LittleEndian.Uint32(b))
	case FormatSLong:
		if be {
			return float64(int32(binary.BigEndian.Uint32(b)))
		}
		return float64(int32(binary.LittleEndian.Uint32(b)))
	case FormatFloat:
		var u uint32
		if be {
			u = binary.BigEndian.Uint32(b)
		} else {
			u = binary.LittleEndian.Uint32(b)
		}
		return float64(math.Float32frombits(u))
	default:
		return float64(b[0])
	}
}

func pasaPreFiltroRapido(win []byte, f ValueFormat, be bool, nCells int, refSpan float64) bool {
	elemSz := f.Tamano()
	if elemSz <= 0 || len(win) < nCells*elemSz {
		return false
	}
	idxs := [6]int{0, nCells / 5, (2 * nCells) / 5, (3 * nCells) / 5, (4 * nCells) / 5, nCells - 1}
	minV, maxV := math.Inf(1), math.Inf(-1)
	for _, idx := range idxs {
		v := leerCeldaRapida(win[idx*elemSz:(idx+1)*elemSz], f, be)
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return false
		}
		if v < minV {
			minV = v
		}
		if v > maxV {
			maxV = v
		}
	}
	// Descartar ventanas constantes (0x00 / 0xFF) si el mapa de referencia tiene relieve
	if maxV-minV < 1e-6 && refSpan > 1e-6 {
		return false
	}
	return true
}
