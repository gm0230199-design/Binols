package binols

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"sort"
	"sync"
)

// CRC32ReflejadoNoZero implementa la variante CRC-32 IEEE reflejada (0xEDB88320)
// sin xorout interno y con inicializacion suministrada por el llamante.
// Si allowZero es false y el resultado es 0, devuelve 1 (convencion de checksum valido).
func CRC32ReflejadoNoZero(datos []byte, initVal uint32, allowZero bool) uint32 {
	tbl := &tablaCRCLookup[AlgoCRC32]
	crc := initVal
	for _, b := range datos {
		crc = (crc >> 8) ^ tbl[(crc^uint32(b))&0xFF]
	}
	if crc == 0 && !allowZero {
		return 1
	}
	return crc
}

// CRC32ReflejadoConSalPos implementa la variante CRC-32 IEEE reflejada con sal por posicion:
// el byte de entrada se suma a (i & 0xFF) antes de indexar la tabla y el resultado
// se XORea con ((i + 0x11) & 0xFF). Si allowZero es false y el resultado es 0, devuelve 1.
func CRC32ReflejadoConSalPos(datos []byte, initVal uint32, allowZero bool) uint32 {
	tbl := &tablaCRCLookup[AlgoCRC32]
	crc := initVal
	for i, b := range datos {
		salIn := uint32(byte(b) + byte(i&0xFF))
		crc = ((crc >> 8) ^ tbl[(crc^salIn)&0xFF]) ^ uint32((i+0x11)&0xFF)
	}
	if crc == 0 && !allowZero {
		return 1
	}
	return crc
}

// CRC32Hibrido implementa la variante CRC-32 hibrida: avanza con la tabla reflejada
// (0xEDB88320) y la misma sal por posicion que CRC32ReflejadoConSalPos, y cada 8 bytes
// ((i & 7) == 7) mezcla crc ^= tablaSinReflejar[crc & 0xFF] (0x04C11DB7 sin reflejar).
// No aplica la regla de sustitucion 0 -> 1.
func CRC32Hibrido(datos []byte, initVal uint32) uint32 {
	tblRef := &tablaCRCLookup[AlgoCRC32]
	tblStd := &tablaCRCLookup[AlgoCRC32MPEG2]
	crc := initVal
	for i, b := range datos {
		salIn := uint32(byte(b) + byte(i&0xFF))
		crc = ((crc >> 8) ^ tblRef[(crc^salIn)&0xFF]) ^ uint32((i+0x11)&0xFF)
		if (i & 7) == 7 {
			crc ^= tblStd[crc&0xFF]
		}
	}
	return crc
}

// HallazgoTablaCRC describe una tabla de lookup CRC detectada dentro de un binario ECU.
type HallazgoTablaCRC struct {
	Direccion uint64
	Familia   string
	Algoritmo Algoritmo
	AnchoBits int
	Polinomio uint32
	Reflejada bool
	ByteSwap  bool
	Tamano    int
}

// Texto devuelve una representacion legible de un hallazgo de tabla CRC.
func (h HallazgoTablaCRC) Texto() string {
	orden := "LE"
	if h.ByteSwap {
		orden = "BE (byte-swap)"
	}
	refl := "sin reflejar"
	if h.Reflejada {
		refl = "reflejada"
	}
	return fmt.Sprintf("0x%08X | %s (%s, poly=0x%X, %s, %d B)", h.Direccion, h.Familia, refl, h.Polinomio, orden, h.Tamano)
}

type candidataTablaCRC struct {
	familia   string
	algoritmo Algoritmo
	anchoBits int
	polinomio uint32
	reflejada bool
	byteSwap  bool
	patron    []byte
}

var (
	tablasCRCCandidatasOnce sync.Once
	tablasCRCCandidatas     []candidataTablaCRC
)

func initTablasCRCCandidatas() {
	tablasCRCCandidatasOnce.Do(func() {
		specs := []struct {
			familia   string
			algoritmo Algoritmo
			anchoBits int
			polinomio uint32
			reflejada bool
		}{
			{"CRC-32 IEEE 802.3", AlgoCRC32, 32, 0x04C11DB7, true},
			{"CRC-32 BZIP2 / MPEG-2", AlgoCRC32MPEG2, 32, 0x04C11DB7, false},
			{"CRC-16 Kermit / X-25", AlgoCRC16Kermit, 16, 0x1021, true},
			{"CRC-16 XMODEM / CCITT-FALSE", AlgoCRC16XModem, 16, 0x1021, false},
			{"CRC-16 ARC / MODBUS", AlgoCRC16Arc, 16, 0x8005, true},
		}

		res := make([]candidataTablaCRC, 0, len(specs)*2)
		for _, sp := range specs {
			tbl := &tablaCRCLookup[sp.algoritmo]
			var rawLE, rawBE []byte
			if sp.anchoBits == 32 {
				rawLE = make([]byte, 1024)
				rawBE = make([]byte, 1024)
				for i := 0; i < 256; i++ {
					v := tbl[i]
					binary.LittleEndian.PutUint32(rawLE[i*4:], v)
					binary.BigEndian.PutUint32(rawBE[i*4:], v)
				}
			} else {
				rawLE = make([]byte, 512)
				rawBE = make([]byte, 512)
				for i := 0; i < 256; i++ {
					v := uint16(tbl[i] & 0xFFFF)
					binary.LittleEndian.PutUint16(rawLE[i*2:], v)
					binary.BigEndian.PutUint16(rawBE[i*2:], v)
				}
			}
			res = append(res,
				candidataTablaCRC{
					familia:   sp.familia,
					algoritmo: sp.algoritmo,
					anchoBits: sp.anchoBits,
					polinomio: sp.polinomio,
					reflejada: sp.reflejada,
					byteSwap:  false,
					patron:    rawLE,
				},
				candidataTablaCRC{
					familia:   sp.familia,
					algoritmo: sp.algoritmo,
					anchoBits: sp.anchoBits,
					polinomio: sp.polinomio,
					reflejada: sp.reflejada,
					byteSwap:  true,
					patron:    rawBE,
				},
			)
		}
		tablasCRCCandidatas = res
	})
}

// DetectarTablasCRCBytes busca las 5 tablas CRC estandar y sus 5 variantes byte-swap
// (10 candidatas en total) dentro de un slice de bytes, devolviendo los hallazgos
// ordenados por direccion.
func DetectarTablasCRCBytes(datos []byte, baseDir uint64) []HallazgoTablaCRC {
	if len(datos) < 512 {
		return nil
	}
	initTablasCRCCandidatas()
	var hallazgos []HallazgoTablaCRC
	for _, cand := range tablasCRCCandidatas {
		if len(datos) < len(cand.patron) {
			continue
		}
		offset := 0
		for offset <= len(datos)-len(cand.patron) {
			idx := bytes.Index(datos[offset:], cand.patron)
			if idx < 0 {
				break
			}
			pos := offset + idx
			hallazgos = append(hallazgos, HallazgoTablaCRC{
				Direccion: baseDir + uint64(pos),
				Familia:   cand.familia,
				Algoritmo: cand.algoritmo,
				AnchoBits: cand.anchoBits,
				Polinomio: cand.polinomio,
				Reflejada: cand.reflejada,
				ByteSwap:  cand.byteSwap,
				Tamano:    len(cand.patron),
			})
			offset = pos + len(cand.patron)
		}
	}
	sort.Slice(hallazgos, func(i, j int) bool {
		if hallazgos[i].Direccion != hallazgos[j].Direccion {
			return hallazgos[i].Direccion < hallazgos[j].Direccion
		}
		if hallazgos[i].Familia != hallazgos[j].Familia {
			return hallazgos[i].Familia < hallazgos[j].Familia
		}
		return !hallazgos[i].ByteSwap && hallazgos[j].ByteSwap
	})
	return hallazgos
}

// DetectarTablasCRC busca tablas de lookup CRC embebidas (LE y byte-swap BE)
// en todos los segmentos de una MemoryImage.
func DetectarTablasCRC(img *MemoryImage) []HallazgoTablaCRC {
	if img == nil {
		return nil
	}
	var todos []HallazgoTablaCRC
	for i := range img.Segmentos {
		seg := &img.Segmentos[i]
		hallazgos := DetectarTablasCRCBytes(seg.Bytes, seg.Inicio)
		todos = append(todos, hallazgos...)
	}
	sort.Slice(todos, func(i, j int) bool {
		if todos[i].Direccion != todos[j].Direccion {
			return todos[i].Direccion < todos[j].Direccion
		}
		return todos[i].Familia < todos[j].Familia
	})
	return todos
}
