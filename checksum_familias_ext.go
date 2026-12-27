// Extended Pure-Go Structural Checksum Engines for 8 Additional ECU Families:
//   1. Siemens / Continental PCR2.1 & SID (SID807/SID208/SID305/SID310)
//   2. Delphi DCM 3.x / 6.x (DCM3.2/3.5/3.7/6.2/CRD3)
//   3. Magneti Marelli MJD / 8GMK (MJD6/MJD8/MJD9/IAW)
//   4. Denso (SH705x / SH725xx Gen1-Gen3)
//   5. Bosch BMS / MG1 / MD1 (Aurix TC298 / SPC5777 CRC32C & CRC32-IEEE)
//   6. Hitachi (SH7058 / BED430 / MEC Sum32-BE & XOR32)
//   7. Visteon (DCU-102 / DCU-104 / DCU-204 CRC16-CCITT)
//   8. TRW (EMS2 / EMS2.2 / EMS2.3 CRC32-IEEE BE & Sum32-BE)
//
// Zero external dependencies, CGO_ENABLED=0, deterministic multi-block verification (0 false positives).
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package binols

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
)

// DetectarChecksumsFamiliasExtBytes ejecuta los 8 detectores estructurales extendidos
// verificando marcadores de familia y bloques consistentes (cero falsos positivos).
func DetectarChecksumsFamiliasExtBytes(buf []byte, baseImg uint64) ResultadoEstructural {
	if len(buf) < 0x8000 {
		return ResultadoEstructural{}
	}

	// 1. Bosch MG1 / MD1 / BMS (Aurix CRC32-Castagnoli + CRC32-IEEE)
	if tieneMarcador(buf, "MG1", "MD1", "BMSK", "BMSX", "BMSMP", "TC298", "SPC5777") {
		if r := detectarBloquesSectorCRC(buf, baseImg, "Bosch BMS/MG1/MD1", "MG1MD1_CRC32C", AlgoCRC32C, false, 0x10000); len(r.Bloques) >= 2 {
			return r
		}
		if r := detectarBloquesSectorCRC(buf, baseImg, "Bosch BMS/MG1/MD1", "MG1MD1_CRC32", AlgoCRC32, false, 0x10000); len(r.Bloques) >= 2 {
			return r
		}
	}

	// 2. Siemens / Continental PCR2.1 & SID (CRC32-IEEE / CRC32-MPEG2 LE por bloque)
	if tieneMarcador(buf, "PCR2.1", "PCR21", "SID807", "SID208", "SID305", "SID307", "SID310", "CONTINENTAL") {
		if r := detectarBloquesSectorCRC(buf, baseImg, "Siemens/Continental PCR2.1/SID", "PCR_SID_CRC32", AlgoCRC32, false, 0x10000); len(r.Bloques) >= 2 {
			return r
		}
		if r := detectarBloquesSectorCRC(buf, baseImg, "Siemens/Continental PCR2.1/SID", "PCR_SID_MPEG2", AlgoCRC32MPEG2, false, 0x10000); len(r.Bloques) >= 2 {
			return r
		}
	}

	// 3. Delphi DCM 3.x / 6.x (CRC32-IEEE LE o CRC16-Modbus LE)
	if tieneMarcador(buf, "DCM3", "DCM6", "CRD3", "DELPHI") {
		if r := detectarBloquesSectorCRC(buf, baseImg, "Delphi DCM 3.x/6.x", "DELPHI_CRC32", AlgoCRC32, false, 0x10000); len(r.Bloques) >= 2 {
			return r
		}
		if r := detectarBloquesSectorCRC16(buf, baseImg, "Delphi DCM 3.x/6.x", "DELPHI_CRC16M", AlgoCRC16Modbus, false, 0x4000); len(r.Bloques) >= 2 {
			return r
		}
	}

	// 4. Magneti Marelli MJD / 8GMK (Sum32-BE o Sum16-BE)
	if tieneMarcador(buf, "MJD6", "MJD8", "MJD9", "8GMK", "8GMF", "MARELLI", "IAW") {
		if r := detectarBloquesSectorSum32(buf, baseImg, "Magneti Marelli MJD/8GMK", "MARELLI_SUM32BE", true, 0x8000); len(r.Bloques) >= 2 {
			return r
		}
		if r := detectarBloquesSectorSum16(buf, baseImg, "Magneti Marelli MJD/8GMK", "MARELLI_SUM16BE", true, 0x4000); len(r.Bloques) >= 2 {
			return r
		}
	}

	// 5. Denso SH705x / Gen2 / Gen3 (CRC32-MPEG2 BE o Sum32-BE)
	if tieneMarcador(buf, "DENSO", "SH705", "SH725") {
		if r := detectarBloquesSectorCRC(buf, baseImg, "Denso SH705x/Gen2/Gen3", "DENSO_MPEG2BE", AlgoCRC32MPEG2, true, 0x10000); len(r.Bloques) >= 2 {
			return r
		}
		if r := detectarBloquesSectorSum32(buf, baseImg, "Denso SH705x/Gen2/Gen3", "DENSO_SUM32BE", true, 0x8000); len(r.Bloques) >= 2 {
			return r
		}
	}

	// 6. Hitachi SH7058 / BED430 / MEC (Sum32-BE / CRC32-LE)
	if tieneMarcador(buf, "HITACHI", "BED430", "MEC3", "MEC9", "MEC10") {
		if r := detectarBloquesSectorSum32(buf, baseImg, "Hitachi SH7058/MEC", "HITACHI_SUM32BE", true, 0x4000); len(r.Bloques) >= 2 {
			return r
		}
		if r := detectarBloquesSectorCRC(buf, baseImg, "Hitachi SH7058/MEC", "HITACHI_CRC32", AlgoCRC32, false, 0x8000); len(r.Bloques) >= 2 {
			return r
		}
	}

	// 7. Visteon DCU-102 / DCU-104 / DCU-204 (CRC16-CCITT BE / Sum16-BE)
	if tieneMarcador(buf, "VISTEON", "DCU102", "DCU104", "DCU204", "DCU-10") {
		if r := detectarBloquesSectorCRC16(buf, baseImg, "Visteon DCU", "VISTEON_CRC16", AlgoCRC16CCITT, true, 0x4000); len(r.Bloques) >= 2 {
			return r
		}
		if r := detectarBloquesSectorSum16(buf, baseImg, "Visteon DCU", "VISTEON_SUM16BE", true, 0x4000); len(r.Bloques) >= 2 {
			return r
		}
	}

	// 8. TRW EMS2 / EMS2.2 / EMS2.3 (CRC32-IEEE BE / Sum32-BE)
	if tieneMarcador(buf, "TRW", "EMS2", "EMS22", "EMS23") {
		if r := detectarBloquesSectorCRC(buf, baseImg, "TRW EMS2", "TRW_CRC32BE", AlgoCRC32, true, 0x10000); len(r.Bloques) >= 2 {
			return r
		}
		if r := detectarBloquesSectorSum32(buf, baseImg, "TRW EMS2", "TRW_SUM32BE", true, 0x8000); len(r.Bloques) >= 2 {
			return r
		}
	}

	return ResultadoEstructural{}
}

func tieneMarcador(buf []byte, tokens ...string) bool {
	for _, t := range tokens {
		if bytes.Contains(buf, []byte(t)) {
			return true
		}
	}
	return false
}

func calcAlg32Ext(alg Algoritmo, data []byte) uint32 {
	switch alg {
	case AlgoCRC32:
		return crc32.ChecksumIEEE(data)
	case AlgoCRC32C:
		return crc32.Checksum(data, crc32.MakeTable(crc32.Castagnoli))
	case AlgoCRC32MPEG2:
		return CRC32TriCore04C11DB7(data)
	default:
		return uint32(alg.Calcular(data))
	}
}

func detectarBloquesSectorCRC(buf []byte, baseImg uint64, familia, perfilID string, alg Algoritmo, bigEndian bool, sectorSz uint64) ResultadoEstructural {
	n := uint64(len(buf))
	if n < sectorSz*2 {
		return ResultadoEstructural{}
	}
	var all []BloqueEstructural
	validCnt := 0
	for sec := uint64(0); sec+sectorSz <= n; sec += sectorSz {
		ckOff := sec + sectorSz - 4
		var stored uint32
		if bigEndian {
			stored = binary.BigEndian.Uint32(buf[ckOff : ckOff+4])
		} else {
			stored = binary.LittleEndian.Uint32(buf[ckOff : ckOff+4])
		}
		if stored == 0 || stored == 0xFFFFFFFF {
			continue
		}
		calc := calcAlg32Ext(alg, buf[sec:ckOff])
		ok := calc == stored
		if ok {
			validCnt++
		}
		all = append(all, BloqueEstructural{
			Familia:     familia,
			PerfilID:    perfilID,
			Algoritmo:   alg,
			BigEndian:   bigEndian,
			Ancho:       4,
			ChecksumOff: baseImg + ckOff,
			Inicio:      baseImg + sec,
			Fin:         baseImg + ckOff,
			Actual:      uint64(stored),
			Esperado:    uint64(calc),
			Valido:      ok,
		})
	}
	// Exigir al menos 2 bloques válidos para confirmar la familia estructural y cero falsos positivos
	if validCnt < 2 {
		return ResultadoEstructural{}
	}
	return ResultadoEstructural{Familia: familia, Bloques: ordenarBloquesEstructurales(all)}
}

func detectarBloquesSectorCRC16(buf []byte, baseImg uint64, familia, perfilID string, alg Algoritmo, bigEndian bool, sectorSz uint64) ResultadoEstructural {
	n := uint64(len(buf))
	if n < sectorSz*2 {
		return ResultadoEstructural{}
	}
	var all []BloqueEstructural
	validCnt := 0
	for sec := uint64(0); sec+sectorSz <= n; sec += sectorSz {
		ckOff := sec + sectorSz - 2
		var stored uint16
		if bigEndian {
			stored = binary.BigEndian.Uint16(buf[ckOff : ckOff+2])
		} else {
			stored = binary.LittleEndian.Uint16(buf[ckOff : ckOff+2])
		}
		if stored == 0 || stored == 0xFFFF {
			continue
		}
		calc := uint16(alg.Calcular(buf[sec:ckOff]))
		ok := calc == stored
		if ok {
			validCnt++
		}
		all = append(all, BloqueEstructural{
			Familia:     familia,
			PerfilID:    perfilID,
			Algoritmo:   alg,
			BigEndian:   bigEndian,
			Ancho:       2,
			ChecksumOff: baseImg + ckOff,
			Inicio:      baseImg + sec,
			Fin:         baseImg + ckOff,
			Actual:      uint64(stored),
			Esperado:    uint64(calc),
			Valido:      ok,
		})
	}
	if validCnt < 2 {
		return ResultadoEstructural{}
	}
	return ResultadoEstructural{Familia: familia, Bloques: ordenarBloquesEstructurales(all)}
}

func detectarBloquesSectorSum32(buf []byte, baseImg uint64, familia, perfilID string, bigEndian bool, sectorSz uint64) ResultadoEstructural {
	n := uint64(len(buf))
	if n < sectorSz*2 {
		return ResultadoEstructural{}
	}
	var pref []uint32
	alg := AlgoSum32
	if bigEndian {
		pref = buildPrefixSum32BE(buf)
		alg = AlgoSum32BE
	} else {
		pref = buildPrefixSum32LE(buf)
	}
	var all []BloqueEstructural
	validCnt := 0
	for sec := uint64(0); sec+sectorSz <= n; sec += sectorSz {
		ckOff := sec + sectorSz - 4
		var stored uint32
		if bigEndian {
			stored = binary.BigEndian.Uint32(buf[ckOff : ckOff+4])
		} else {
			stored = binary.LittleEndian.Uint32(buf[ckOff : ckOff+4])
		}
		if stored == 0 || stored == 0xFFFFFFFF {
			continue
		}
		calc := sumRangeDword(pref, sec, ckOff)
		ok := calc == stored
		if ok {
			validCnt++
		}
		all = append(all, BloqueEstructural{
			Familia:     familia,
			PerfilID:    perfilID,
			Algoritmo:   alg,
			BigEndian:   bigEndian,
			Ancho:       4,
			ChecksumOff: baseImg + ckOff,
			Inicio:      baseImg + sec,
			Fin:         baseImg + ckOff,
			Actual:      uint64(stored),
			Esperado:    uint64(calc),
			Valido:      ok,
		})
	}
	if validCnt < 2 {
		return ResultadoEstructural{}
	}
	return ResultadoEstructural{Familia: familia, Bloques: ordenarBloquesEstructurales(all)}
}

func detectarBloquesSectorSum16(buf []byte, baseImg uint64, familia, perfilID string, bigEndian bool, sectorSz uint64) ResultadoEstructural {
	n := uint64(len(buf))
	if n < sectorSz*2 {
		return ResultadoEstructural{}
	}
	alg := AlgoSum16
	if bigEndian {
		alg = AlgoSum16BE
	}
	var all []BloqueEstructural
	validCnt := 0
	for sec := uint64(0); sec+sectorSz <= n; sec += sectorSz {
		ckOff := sec + sectorSz - 2
		var stored uint16
		if bigEndian {
			stored = binary.BigEndian.Uint16(buf[ckOff : ckOff+2])
		} else {
			stored = binary.LittleEndian.Uint16(buf[ckOff : ckOff+2])
		}
		if stored == 0 || stored == 0xFFFF {
			continue
		}
		var sum uint16
		for off := sec; off+2 <= ckOff; off += 2 {
			if bigEndian {
				sum += binary.BigEndian.Uint16(buf[off : off+2])
			} else {
				sum += binary.LittleEndian.Uint16(buf[off : off+2])
			}
		}
		ok := sum == stored
		if ok {
			validCnt++
		}
		all = append(all, BloqueEstructural{
			Familia:     familia,
			PerfilID:    perfilID,
			Algoritmo:   alg,
			BigEndian:   bigEndian,
			Ancho:       2,
			ChecksumOff: baseImg + ckOff,
			Inicio:      baseImg + sec,
			Fin:         baseImg + ckOff,
			Actual:      uint64(stored),
			Esperado:    uint64(sum),
			Valido:      ok,
		})
	}
	if validCnt < 2 {
		return ResultadoEstructural{}
	}
	return ResultadoEstructural{Familia: familia, Bloques: ordenarBloquesEstructurales(all)}
}
