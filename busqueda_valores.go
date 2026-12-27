// Physical & Raw Numeric Value Search with ±Tolerance across Entire ECU ROM.
// Pure Go (CGO_ENABLED=0, zero external dependencies).
// Supports 8/16/32-bit signed/unsigned + IEEE-754 Float32, LoHi/HiLo endianness,
// linear scaling (phys = raw*Factor + Offset), ±tolerance, and known-map annotation.
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package binols

import (
	"encoding/binary"
	"encoding/hex"
	"math"
	"strings"
)

// ValueSearchSpec define los parámetros de búsqueda numérica física/cruda en la ROM.
type ValueSearchSpec struct {
	Format     ValueFormat
	BigEndian  bool
	Factor     float64 // si 0, se toma 1.0
	Offset     float64
	TargetPhys float64
	Tolerance  float64 // >= 0
	StepAlign  int     // 0 = tamaño del elemento; 1 = búsqueda byte-a-byte
	MaxResults int     // 0 = 500 por defecto
	StartAddr  uint64  // 0 = inicio de ROM
	EndAddr    uint64  // 0 = fin de ROM
}

// ValueSearchHit representa una dirección de ROM cuyo valor físico cae en TargetPhys ± Tolerance.
type ValueSearchHit struct {
	Addr      uint64  `json:"addr"`
	RawValue  float64 `json:"raw_value"`
	PhysValue float64 `json:"phys_value"`
	Delta     float64 `json:"delta"`
	HexBytes  string  `json:"hex_bytes"`
	MapName   string  `json:"map_name,omitempty"`
}

type mapSpanQuick struct {
	start uint64
	end   uint64
	name  string
}

func construirIndiceSpansMapas(img *MemoryImage, ecu *Ecu) []mapSpanQuick {
	if img == nil || ecu == nil || len(ecu.Caracteristicas) == 0 {
		return nil
	}
	out := make([]mapSpanQuick, 0, len(ecu.Caracteristicas))
	for i := range ecu.Caracteristicas {
		c := &ecu.Caracteristicas[i]
		if c.Address == nil {
			continue
		}
		off := *c.Address
		if r, ok := ecu.ResolverDireccion(img, *c.Address); ok {
			off = r
		}
		rows, cols := dimsDeMapa(c)
		sz := c.Format.Tamano()
		if sz < 1 {
			sz = 1
		}
		span := uint64(rows * cols * sz)
		if span == 0 {
			span = uint64(sz)
		}
		out = append(out, mapSpanQuick{start: off, end: off + span, name: c.Nombre})
	}
	return out
}

func buscarMapaEnSpans(spans []mapSpanQuick, addr uint64) string {
	for _, s := range spans {
		if addr >= s.start && addr < s.end {
			return s.name
		}
	}
	return ""
}

// BuscarValoresNumericos escanea img buscando ocurrencias de spec.TargetPhys ± spec.Tolerance.
func BuscarValoresNumericos(img *MemoryImage, ecu *Ecu, spec ValueSearchSpec) []ValueSearchHit {
	if img == nil || img.TotalBytes() == 0 {
		return nil
	}
	elemSz := spec.Format.Tamano()
	if elemSz < 1 || elemSz > 4 {
		elemSz = 2
		spec.Format = FormatUWord
	}
	factor := spec.Factor
	if factor == 0 {
		factor = 1.0
	}
	tol := math.Abs(spec.Tolerance)
	step := spec.StepAlign
	if step <= 0 {
		step = elemSz
	}
	maxRes := spec.MaxResults
	if maxRes <= 0 {
		maxRes = 500
	}

	raw := img.ABin()
	var baseImg uint64
	if len(img.Segmentos) > 0 {
		baseImg = img.Segmentos[0].Inicio
	}
	startRel := 0
	endRel := len(raw)
	if spec.StartAddr > baseImg {
		startRel = int(spec.StartAddr - baseImg)
	}
	if spec.EndAddr > baseImg && int(spec.EndAddr-baseImg) < endRel {
		endRel = int(spec.EndAddr - baseImg)
	}
	if startRel < 0 {
		startRel = 0
	}
	if endRel > len(raw) {
		endRel = len(raw)
	}
	if startRel+elemSz > endRel {
		return nil
	}

	spans := construirIndiceSpansMapas(img, ecu)
	hits := make([]ValueSearchHit, 0, 64)

	for off := startRel; off+elemSz <= endRel && len(hits) < maxRes; off += step {
		win := raw[off : off+elemSz]
		var rv float64
		switch spec.Format {
		case FormatUByte:
			rv = float64(win[0])
		case FormatSByte:
			rv = float64(int8(win[0]))
		case FormatUWord:
			if spec.BigEndian {
				rv = float64(binary.BigEndian.Uint16(win))
			} else {
				rv = float64(binary.LittleEndian.Uint16(win))
			}
		case FormatSWord:
			if spec.BigEndian {
				rv = float64(int16(binary.BigEndian.Uint16(win)))
			} else {
				rv = float64(int16(binary.LittleEndian.Uint16(win)))
			}
		case FormatULong:
			if spec.BigEndian {
				rv = float64(binary.BigEndian.Uint32(win))
			} else {
				rv = float64(binary.LittleEndian.Uint32(win))
			}
		case FormatSLong:
			if spec.BigEndian {
				rv = float64(int32(binary.BigEndian.Uint32(win)))
			} else {
				rv = float64(int32(binary.LittleEndian.Uint32(win)))
			}
		case FormatFloat:
			var u uint32
			if spec.BigEndian {
				u = binary.BigEndian.Uint32(win)
			} else {
				u = binary.LittleEndian.Uint32(win)
			}
			rv = float64(math.Float32frombits(u))
			if math.IsNaN(rv) || math.IsInf(rv, 0) {
				continue
			}
		}

		phys := rv*factor + spec.Offset
		delta := phys - spec.TargetPhys
		if math.Abs(delta) <= tol+1e-9 {
			absAddr := baseImg + uint64(off)
			hits = append(hits, ValueSearchHit{
				Addr:      absAddr,
				RawValue:  rv,
				PhysValue: phys,
				Delta:     delta,
				HexBytes:  strings.ToUpper(hex.EncodeToString(win)),
				MapName:   buscarMapaEnSpans(spans, absAddr),
			})
		}
	}
	return hits
}
