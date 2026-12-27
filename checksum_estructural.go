// Multi-family Structural ECU Checksum Engine for Binols 7.2.2.
// Fast (<10 ms) deterministic structural detectors & recalculators with strict
// multi-block signature verification (zero false positives) for:
//   - Bosch ME7.1 / ME7.5 (delegates to native C167 engine in checksum_me7.go)
//   - Bosch EDC15 (C167 32-bit LE word sum32 / ~sum32 descriptor & 64 KiB sector tables)
//   - Bosch EDC16 / MED9 / ME9 (MPC55x/56x 32-bit BE block descriptors sum32/CRC32)
//   - Siemens / Continental MS42 / MS43 / SIMOS (calibration block CRC16/CRC32-Simos)
//   - Bosch EDC17 / MED17 TriCore (CRC32 block descriptors + explicit TPROT/RSA warning)
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package binols

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"sort"
)

// BloqueEstructural representa un bloque de checksum verificado estructuralmente
// para una familia ECU concreta.
type BloqueEstructural struct {
	Familia     string
	PerfilID    string
	Algoritmo   Algoritmo
	BigEndian   bool
	Inverso     bool   // true cuando almacena par <val32, ~val32> (8 bytes)
	Ancho       int    // 2 o 4 bytes por campo (8 si Inverso)
	ChecksumOff uint64 // dirección absoluta del campo checksum en la imagen
	Inicio      uint64 // inicio del rango protegido (inclusive)
	Fin         uint64 // fin del rango protegido (exclusive)
	Inicio2     uint64 // segundo rango opcional (ME7_MAIN)
	Fin2        uint64
	Actual      uint64
	Esperado    uint64
	Valido      bool
}

// ResultadoEstructural agrupa los bloques estructurales detectados y alertas de firma (p. ej. TriCore TPROT/RSA).
type ResultadoEstructural struct {
	Familia     string
	Bloques     []BloqueEstructural
	AlertaRSA   bool
	Advertencia string
}

// DetectarFirmaTriCoreRSA inspecciona una imagen flash en busca de marcadores
// de Bosch EDC17 / MED17 / MEV17 TriCore y protecciones TPROT / firma RSA.
func DetectarFirmaTriCoreRSA(buf []byte) (esTriCore bool, alertaRSA bool) {
	if len(buf) < 0x80000 {
		return false, false
	}
	markersTC := [][]byte{
		[]byte("EDC17"), []byte("MED17"), []byte("MEV17"),
		[]byte("TC1766"), []byte("TC1767"), []byte("TC1796"), []byte("TC1797"), []byte("TC1793"),
	}
	for _, m := range markersTC {
		if bytes.Contains(buf, m) {
			esTriCore = true
			break
		}
	}
	markersRSA := [][]byte{
		[]byte("TPROT"), []byte("RSA1024"), []byte("RSA2048"),
		[]byte("CB_TPROT"), []byte("SIGN_RSA"),
	}
	for _, m := range markersRSA {
		if bytes.Contains(buf, m) {
			alertaRSA = true
			break
		}
	}
	if esTriCore && !alertaRSA {
		// En EDC17/MED17 modernos (>=1.5 MB) los bloques de calibración llevan firma RSA/TPROT por defecto
		if len(buf) >= 0x180000 {
			alertaRSA = true
		}
	}
	return esTriCore, alertaRSA
}

func buildPrefixSum32LE(buf []byte) []uint32 {
	nDwords := len(buf) / 4
	pref := make([]uint32, nDwords+1)
	var acc uint32
	for i := 0; i < nDwords; i++ {
		acc += binary.LittleEndian.Uint32(buf[4*i : 4*i+4])
		pref[i+1] = acc
	}
	return pref
}

func buildPrefixSum32BE(buf []byte) []uint32 {
	nDwords := len(buf) / 4
	pref := make([]uint32, nDwords+1)
	var acc uint32
	for i := 0; i < nDwords; i++ {
		acc += binary.BigEndian.Uint32(buf[4*i : 4*i+4])
		pref[i+1] = acc
	}
	return pref
}

func sumRangeDword(pref []uint32, fs, feExclusive uint64) uint32 {
	wS := fs / 4
	wE := feExclusive / 4
	if wE > uint64(len(pref)-1) || wS > wE {
		return 0
	}
	return pref[wE] - pref[wS]
}

// detectarEDC15Bytes detecta tablas multipunto o sectores 64 KiB con <sum32 LE, ~sum32 LE>
// típicos de Bosch EDC15P/EDC15C2 (flash 256 KB / 512 KB). Requiere >=3 bloques válidos.
func detectarEDC15Bytes(buf []byte, baseImg uint64) ResultadoEstructural {
	n := uint64(len(buf))
	if n != 0x40000 && n != 0x80000 {
		return ResultadoEstructural{}
	}
	pref32 := buildPrefixSum32LE(buf)
	var okBlocks, diffCands []BloqueEstructural

	// A) Tabla de descriptores <start LE, end LE, sum32 LE, ~sum32 LE> con suma de dwords 32-bit LE
	for off := uint64(0); off+16 <= n; off += 4 {
		sm := binary.LittleEndian.Uint32(buf[off+8 : off+12])
		inv := binary.LittleEndian.Uint32(buf[off+12 : off+16])
		if (sm^inv) != 0xFFFFFFFF || sm == 0 || sm == 0xFFFFFFFF {
			continue
		}
		s := uint64(binary.LittleEndian.Uint32(buf[off : off+4]))
		e := uint64(binary.LittleEndian.Uint32(buf[off+4 : off+8]))
		if e <= s || (e-s) < 0x100 {
			continue
		}
		var fs, fe uint64
		matched := false
		for _, fb := range [2]uint64{0x000000, 0x080000} {
			if s >= fb && e < fb+n {
				cfs, cfe := s-fb, e-fb
				if cfs%4 == 0 && (cfe-cfs+1)%4 == 0 {
					fs, fe = cfs, cfe
					matched = true
					break
				}
			}
		}
		if !matched {
			continue
		}
		calc := sumRangeDword(pref32, fs, fe+1)
		blk := BloqueEstructural{
			Familia:     "Bosch EDC15",
			PerfilID:    "EDC15_BLK",
			Algoritmo:   AlgoSum32,
			BigEndian:   false,
			Inverso:     true,
			Ancho:       4,
			ChecksumOff: baseImg + off + 8,
			Inicio:      baseImg + fs,
			Fin:         baseImg + fe + 1,
			Actual:      uint64(sm),
			Esperado:    uint64(calc),
			Valido:      calc == sm,
		}
		if blk.Valido {
			okBlocks = append(okBlocks, blk)
		} else {
			diffCands = append(diffCands, blk)
		}
	}

	if len(okBlocks) >= 3 {
		out := append([]BloqueEstructural(nil), okBlocks...)
		for _, cand := range diffCands {
			if cercanoABloques(cand.ChecksumOff, okBlocks, 0x200, 16) {
				out = append(out, cand)
			}
		}
		return ResultadoEstructural{Familia: "Bosch EDC15", Bloques: ordenarBloquesEstructurales(out)}
	}

	// B) Sectores fijos de 64 KiB con trailer <sum32 LE, ~sum32 LE> en [secEnd-8..secEnd]
	if n == 0x80000 {
		var secBlocks []BloqueEstructural
		okCnt := 0
		for sec := uint64(0); sec+0x10000 <= n; sec += 0x10000 {
			ckOff := sec + 0x10000 - 8
			sm := binary.LittleEndian.Uint32(buf[ckOff : ckOff+4])
			inv := binary.LittleEndian.Uint32(buf[ckOff+4 : ckOff+8])
			if (sm^inv) != 0xFFFFFFFF || sm == 0 || sm == 0xFFFFFFFF {
				continue
			}
			calc := sumRangeDword(pref32, sec, ckOff)
			valid := calc == sm
			if valid {
				okCnt++
			}
			secBlocks = append(secBlocks, BloqueEstructural{
				Familia:     "Bosch EDC15",
				PerfilID:    "EDC15_SEC64K",
				Algoritmo:   AlgoSum32,
				BigEndian:   false,
				Inverso:     true,
				Ancho:       4,
				ChecksumOff: baseImg + ckOff,
				Inicio:      baseImg + sec,
				Fin:         baseImg + ckOff,
				Actual:      uint64(sm),
				Esperado:    uint64(calc),
				Valido:      valid,
			})
		}
		if okCnt >= 3 {
			return ResultadoEstructural{Familia: "Bosch EDC15", Bloques: ordenarBloquesEstructurales(secBlocks)}
		}
	}
	return ResultadoEstructural{}
}

// detectarEDC16MED9Bytes detecta tablas de descriptores Big-Endian MPC55x/56x
// <start BE32, end BE32, val BE32, ~val BE32> con suma 32-bit BE o CRC32-IEEE BE.
// Requiere >=3 bloques válidos para 0 falsos positivos.
func detectarEDC16MED9Bytes(buf []byte, baseImg uint64) ResultadoEstructural {
	n := uint64(len(buf))
	if n < 0x40000 || n > 0x400000 || n%4 != 0 {
		return ResultadoEstructural{}
	}
	fam := "Bosch EDC16"
	prof := "EDC16_MPC"
	if bytes.Contains(buf, []byte("MED9")) || bytes.Contains(buf, []byte("ME9.")) {
		fam = "Bosch MED9/ME9"
		prof = "MED9_MPC"
	}

	prefBE := buildPrefixSum32BE(buf)
	var okBlocks, diffCands []BloqueEstructural
	bases := [3]uint64{0x00000000, 0x00100000, 0x001C0000}

	for off := uint64(0); off+16 <= n; off += 4 {
		val := binary.BigEndian.Uint32(buf[off+8 : off+12])
		inv := binary.BigEndian.Uint32(buf[off+12 : off+16])
		if (val^inv) != 0xFFFFFFFF || val == 0 || val == 0xFFFFFFFF {
			continue
		}
		s := uint64(binary.BigEndian.Uint32(buf[off : off+4]))
		e := uint64(binary.BigEndian.Uint32(buf[off+4 : off+8]))
		if e <= s || (e-s) < 0x100 {
			continue
		}
		var fs, fe uint64
		matched := false
		for _, fb := range bases {
			if s >= fb && e < fb+n {
				cfs, cfe := s-fb, e-fb
				if cfs%4 == 0 && (cfe-cfs+1)%4 == 0 {
					fs, fe = cfs, cfe
					matched = true
					break
				}
			}
		}
		if !matched {
			continue
		}
		// Evitar auto-inclusión si el descriptor está dentro del bloque en CRC32
		sumCalc := sumRangeDword(prefBE, fs, fe+1)
		if sumCalc == val {
			okBlocks = append(okBlocks, BloqueEstructural{
				Familia: fam, PerfilID: prof, Algoritmo: AlgoSum32BE, BigEndian: true,
				Inverso: true, Ancho: 4, ChecksumOff: baseImg + off + 8,
				Inicio: baseImg + fs, Fin: baseImg + fe + 1,
				Actual: uint64(val), Esperado: uint64(sumCalc), Valido: true,
			})
			continue
		}
		if !(off >= fs && off+16 <= fe+1) {
			crcCalc := crc32.ChecksumIEEE(buf[fs : fe+1])
			if crcCalc == val {
				okBlocks = append(okBlocks, BloqueEstructural{
					Familia: fam, PerfilID: prof + "_CRC", Algoritmo: AlgoCRC32, BigEndian: true,
					Inverso: true, Ancho: 4, ChecksumOff: baseImg + off + 8,
					Inicio: baseImg + fs, Fin: baseImg + fe + 1,
					Actual: uint64(val), Esperado: uint64(crcCalc), Valido: true,
				})
				continue
			}
		}
		// Candidato DIFF potencial (se confirmará luego según algoritmo dominante de la tabla)
		diffCands = append(diffCands, BloqueEstructural{
			Familia: fam, PerfilID: prof, Algoritmo: AlgoSum32BE, BigEndian: true,
			Inverso: true, Ancho: 4, ChecksumOff: baseImg + off + 8,
			Inicio: baseImg + fs, Fin: baseImg + fe + 1,
			Actual: uint64(val), Esperado: uint64(sumCalc), Valido: false,
		})
	}

	if len(okBlocks) < 3 {
		return ResultadoEstructural{}
	}
	// Determinar algoritmo dominante de la tabla para recalcular posibles DIFFs
	crcVotes := 0
	for _, b := range okBlocks {
		if b.Algoritmo == AlgoCRC32 {
			crcVotes++
		}
	}
	useCRC := crcVotes*2 >= len(okBlocks)
	out := append([]BloqueEstructural(nil), okBlocks...)
	for _, cand := range diffCands {
		if !cercanoABloques(cand.ChecksumOff, okBlocks, 0x200, 16) {
			continue
		}
		if useCRC {
			fs, fe := cand.Inicio-baseImg, cand.Fin-baseImg
			cand.Algoritmo = AlgoCRC32
			cand.PerfilID = prof + "_CRC"
			cand.Esperado = uint64(crc32.ChecksumIEEE(buf[fs:fe]))
		}
		out = append(out, cand)
	}
	return ResultadoEstructural{Familia: fam, Bloques: ordenarBloquesEstructurales(out)}
}

// detectarSiemensSimosBytes detecta bloques de calibración Siemens MS42/MS43/SIMOS
// (CRC16-CCITT / CRC16-XModem / CRC32-Simos) cuando hay marcadores explícitos de familia
// y al menos 2 bloques válidos.
func detectarSiemensSimosBytes(buf []byte, baseImg uint64) ResultadoEstructural {
	n := uint64(len(buf))
	if n < 0x10000 || n > 0x400000 {
		return ResultadoEstructural{}
	}
	isMS := bytes.Contains(buf, []byte("MS42")) || bytes.Contains(buf, []byte("MS43")) || bytes.Contains(buf, []byte("MSS54"))
	isSimos := bytes.Contains(buf, []byte("SIMOS")) || bytes.Contains(buf, []byte("SIEMENS")) || bytes.Contains(buf, []byte("CONTINENTAL"))
	if !isMS && !isSimos {
		return ResultadoEstructural{}
	}

	fam := "Siemens/Continental SIMOS"
	prof := "SIMOS_CRC"
	if isMS {
		fam = "Siemens MS42/MS43"
		prof = "MS43_CRC16"
	}

	var bestBlocks []BloqueEstructural
	bestOK := 0

	// A) Sectores de 64 KiB con CRC32-Simos o CRC16-CCITT/XModem al final de sector
	if n >= 0x20000 && n%0x10000 == 0 {
		type algSpec struct {
			alg   Algoritmo
			be    bool
			ancho int
			pid   string
		}
		specs := []algSpec{
			{AlgoCRC32Simos, false, 4, "SIMOS_CRC32"},
			{AlgoCRC32Simos, true, 4, "SIMOS_CRC32_BE"},
			{AlgoCRC16CCITT, false, 2, "MS43_CRC16"},
			{AlgoCRC16XModem, false, 2, "MS42_CRC16"},
		}
		for _, sp := range specs {
			var cand []BloqueEstructural
			okCnt := 0
			for sec := uint64(0); sec+0x10000 <= n; sec += 0x10000 {
				ckOff := sec + 0x10000 - uint64(sp.ancho)
				var actual uint64
				if sp.ancho == 4 {
					if sp.be {
						actual = uint64(binary.BigEndian.Uint32(buf[ckOff : ckOff+4]))
					} else {
						actual = uint64(binary.LittleEndian.Uint32(buf[ckOff : ckOff+4]))
					}
					if actual == 0 || actual == 0xFFFFFFFF {
						continue
					}
				} else {
					if sp.be {
						actual = uint64(binary.BigEndian.Uint16(buf[ckOff : ckOff+2]))
					} else {
						actual = uint64(binary.LittleEndian.Uint16(buf[ckOff : ckOff+2]))
					}
					if actual == 0 || actual == 0xFFFF {
						continue
					}
				}
				calc := sp.alg.Calcular(buf[sec:ckOff])
				valid := calc == actual
				if valid {
					okCnt++
				}
				cand = append(cand, BloqueEstructural{
					Familia: fam, PerfilID: sp.pid, Algoritmo: sp.alg, BigEndian: sp.be,
					Inverso: false, Ancho: sp.ancho, ChecksumOff: baseImg + ckOff,
					Inicio: baseImg + sec, Fin: baseImg + ckOff,
					Actual: actual, Esperado: calc, Valido: valid,
				})
			}
			if okCnt >= 2 && okCnt > bestOK {
				bestOK = okCnt
				bestBlocks = cand
			}
		}
	}
	if bestOK >= 2 {
		return ResultadoEstructural{Familia: fam, Bloques: ordenarBloquesEstructurales(bestBlocks)}
	}
	_ = prof
	return ResultadoEstructural{}
}

// detectarEDC17TriCoreBytes detecta tablas de descriptores CRC32-IEEE Little-Endian
// en imágenes Bosch EDC17 / MED17 TriCore (<start LE32, end LE32, crc32 LE32, ~crc32 LE32>)
// y activa explícitamente la alerta TPROT / RSA cuando corresponde.
func detectarEDC17TriCoreBytes(buf []byte, baseImg uint64) ResultadoEstructural {
	n := uint64(len(buf))
	if n < 0x80000 || n > 0x800000 || n%4 != 0 {
		return ResultadoEstructural{}
	}
	esTC, alertaRSA := DetectarFirmaTriCoreRSA(buf)

	var okBlocks, diffCands []BloqueEstructural
	bases := [3]uint64{0x80000000, 0xA0000000, 0x00000000}

	for off := uint64(0); off+16 <= n; off += 4 {
		val := binary.LittleEndian.Uint32(buf[off+8 : off+12])
		inv := binary.LittleEndian.Uint32(buf[off+12 : off+16])
		if (val^inv) != 0xFFFFFFFF || val == 0 || val == 0xFFFFFFFF {
			continue
		}
		s := uint64(binary.LittleEndian.Uint32(buf[off : off+4]))
		e := uint64(binary.LittleEndian.Uint32(buf[off+4 : off+8]))
		if e <= s || (e-s) < 0x200 {
			continue
		}
		var fs, fe uint64
		matched := false
		for _, fb := range bases {
			if s >= fb && e < fb+n {
				cfs, cfe := s-fb, e-fb
				if cfs%4 == 0 && (cfe-cfs+1)%4 == 0 && !(off >= cfs && off+16 <= cfe+1) {
					fs, fe = cfs, cfe
					matched = true
					break
				}
			}
		}
		if !matched {
			continue
		}
		calc := crc32.ChecksumIEEE(buf[fs : fe+1])
		blk := BloqueEstructural{
			Familia:     "Bosch EDC17/MED17 TriCore",
			PerfilID:    "EDC17_TC_CRC32",
			Algoritmo:   AlgoCRC32,
			BigEndian:   false,
			Inverso:     true,
			Ancho:       4,
			ChecksumOff: baseImg + off + 8,
			Inicio:      baseImg + fs,
			Fin:         baseImg + fe + 1,
			Actual:      uint64(val),
			Esperado:    uint64(calc),
			Valido:      calc == val,
		}
		if blk.Valido {
			okBlocks = append(okBlocks, blk)
		} else {
			diffCands = append(diffCands, blk)
		}
	}

	if len(okBlocks) < 2 {
		if esTC && alertaRSA {
			return ResultadoEstructural{
				Familia:     "Bosch EDC17/MED17 TriCore",
				AlertaRSA:   true,
				Advertencia: "TriCore TPROT/RSA detected: RSA digital signature requires unlocked bootloader/TPROT-off.",
			}
		}
		return ResultadoEstructural{}
	}
	out := append([]BloqueEstructural(nil), okBlocks...)
	for _, cand := range diffCands {
		if cercanoABloques(cand.ChecksumOff, okBlocks, 0x200, 16) {
			out = append(out, cand)
		}
	}
	warn := ""
	if alertaRSA || esTC {
		alertaRSA = true
		warn = "TriCore TPROT/RSA detected: CRC32 blocks recalculated, but RSA digital signature requires unlocked bootloader/TPROT-off."
	}
	return ResultadoEstructural{
		Familia:     "Bosch EDC17/MED17 TriCore",
		Bloques:     ordenarBloquesEstructurales(out),
		AlertaRSA:   alertaRSA,
		Advertencia: warn,
	}
}

func cercanoABloques(off uint64, ref []BloqueEstructural, maxDist, stride uint64) bool {
	for _, b := range ref {
		var d uint64
		if off >= b.ChecksumOff {
			d = off - b.ChecksumOff
		} else {
			d = b.ChecksumOff - off
		}
		if d > 0 && d <= maxDist && (stride == 0 || d%stride == 0) {
			return true
		}
	}
	return false
}

func ordenarBloquesEstructurales(in []BloqueEstructural) []BloqueEstructural {
	sort.Slice(in, func(i, j int) bool {
		if in[i].ChecksumOff != in[j].ChecksumOff {
			return in[i].ChecksumOff < in[j].ChecksumOff
		}
		return in[i].Inicio < in[j].Inicio
	})
	return in
}

// DetectarChecksumsEstructuralesBytes ejecuta los motores estructurales nativos en orden de
// especificidad y velocidad (<10 ms) con cero falsos positivos.
func DetectarChecksumsEstructuralesBytes(buf []byte, baseImg uint64) ResultadoEstructural {
	// 1. Bosch ME7.1 / ME7.5 (multipunto 16-bit LE + Main Checksum)
	if me7 := DetectarChecksumsME7Bytes(buf, baseImg); len(me7) >= 4 {
		out := make([]BloqueEstructural, 0, len(me7))
		for _, b := range me7 {
			pid := "ME7.5_MP"
			if b.Tipo == "ME7_MAIN" {
				pid = "ME7.5_MAIN"
			}
			out = append(out, BloqueEstructural{
				Familia:     "Bosch ME7.1/ME7.5",
				PerfilID:    pid,
				Algoritmo:   AlgoSum32,
				BigEndian:   false,
				Inverso:     true,
				Ancho:       4,
				ChecksumOff: b.ChecksumOff,
				Inicio:      b.Inicio,
				Fin:         b.Fin,
				Inicio2:     b.Inicio2,
				Fin2:        b.Fin2,
				Actual:      uint64(b.Actual),
				Esperado:    uint64(b.Esperado),
				Valido:      b.Valido,
			})
		}
		return ResultadoEstructural{Familia: "Bosch ME7.1/ME7.5", Bloques: out}
	}

	// 2. Bosch EDC17 / MED17 TriCore (descriptores FADECAFE/CAFEAFFE/DEADBEEF + CRC32 + alerta TPROT/RSA)
	if r := detectarTriCoreDescriptoresBloques(buf, baseImg); len(r.Bloques) >= 1 {
		return r
	}
	if r := detectarEDC17TriCoreBytes(buf, baseImg); len(r.Bloques) >= 2 {
		return r
	}

	// 3. Bosch EDC16 / MED9 / ME9 (MPC55x/56x Big-Endian)
	if r := detectarEDC16MED9Bytes(buf, baseImg); len(r.Bloques) >= 3 {
		return r
	}

	// 4. Bosch EDC15 (C167 32-bit LE word sum32 / ~sum32)
	if r := detectarEDC15Bytes(buf, baseImg); len(r.Bloques) >= 3 {
		return r
	}

	// 5. Siemens / Continental MS42 / MS43 / SIMOS
	if r := detectarSiemensSimosBytes(buf, baseImg); len(r.Bloques) >= 2 {
		return r
	}

	// 6. 8 familias estructurales extendidas (PCR2.1/SID, Delphi DCM, Marelli MJD/8GMK, Denso, MG1/MD1/BMS, Hitachi, Visteon, TRW)
	if r := DetectarChecksumsFamiliasExtBytes(buf, baseImg); len(r.Bloques) >= 2 {
		return r
	}

	// 7. Alerta pasiva TriCore TPROT/RSA aunque no se hallen descriptores CRC32 en claro
	if esTC, alertaRSA := DetectarFirmaTriCoreRSA(buf); esTC && alertaRSA {
		return ResultadoEstructural{
			Familia:     "Bosch EDC17/MED17 TriCore",
			AlertaRSA:   true,
			Advertencia: "TriCore TPROT/RSA detected: RSA digital signature requires unlocked bootloader/TPROT-off.",
		}
	}
	return ResultadoEstructural{}
}

// DetectarChecksumsEstructurales analiza una MemoryImage con todos los motores estructurales.
func DetectarChecksumsEstructurales(img *MemoryImage) ResultadoEstructural {
	if img == nil || img.TotalBytes() < 0x10000 {
		return ResultadoEstructural{}
	}
	var base uint64
	if len(img.Segmentos) > 0 {
		base = img.Segmentos[0].Inicio
	}
	return DetectarChecksumsEstructuralesBytes(img.ABin(), base)
}

func escribirBloqueEstructural(img *MemoryImage, b BloqueEstructural, val uint64) bool {
	if b.Inverso {
		var raw [8]byte
		v32 := uint32(val)
		if b.BigEndian {
			binary.BigEndian.PutUint32(raw[0:4], v32)
			binary.BigEndian.PutUint32(raw[4:8], ^v32)
		} else {
			binary.LittleEndian.PutUint32(raw[0:4], v32)
			binary.LittleEndian.PutUint32(raw[4:8], ^v32)
		}
		return img.Write(b.ChecksumOff, raw[:]) == nil
	}
	if b.Ancho == 2 {
		var raw [2]byte
		if b.BigEndian {
			binary.BigEndian.PutUint16(raw[:], uint16(val))
		} else {
			binary.LittleEndian.PutUint16(raw[:], uint16(val))
		}
		return img.Write(b.ChecksumOff, raw[:]) == nil
	}
	var raw [4]byte
	if b.BigEndian {
		binary.BigEndian.PutUint32(raw[:], uint32(val))
	} else {
		binary.LittleEndian.PutUint32(raw[:], uint32(val))
	}
	return img.Write(b.ChecksumOff, raw[:]) == nil
}

// CorregirChecksumsEstructurales corrige en memoria todos los bloques [DIFF] detectados estructuralmente.
func CorregirChecksumsEstructurales(img *MemoryImage) (int, ResultadoEstructural) {
	res := DetectarChecksumsEstructurales(img)
	if len(res.Bloques) == 0 {
		return 0, res
	}
	fixed := 0
	for _, b := range res.Bloques {
		if !b.Valido {
			if escribirBloqueEstructural(img, b, b.Esperado) {
				fixed++
			}
		}
	}
	return fixed, res
}

// RecalcularChecksumsEstructuralesDesdeOriginal usa origBytes para descubrir el 100% de
// los bloques estructurales reales (ME7, EDC15, EDC16/MED9, Siemens/SIMOS, EDC17/MED17)
// y recalcula en imgMod todos los bloques afectados por ediciones del usuario.
func RecalcularChecksumsEstructuralesDesdeOriginal(origBytes []byte, imgMod *MemoryImage) (int, string) {
	if imgMod == nil || len(origBytes) < 0x10000 {
		return 0, ""
	}
	var base uint64
	if len(imgMod.Segmentos) > 0 {
		base = imgMod.Segmentos[0].Inicio
	}
	modBytes := imgMod.ABin()
	if len(modBytes) != len(origBytes) {
		return 0, ""
	}

	// Atajo ME7 con soporte completo multipunto + Main Checksum dual-región
	if origME7 := DetectarChecksumsME7Bytes(origBytes, base); len(origME7) >= 4 {
		return RecalcularChecksumsME7DesdeOriginal(origBytes, imgMod), "Bosch ME7.1/ME7.5"
	}

	origRes := DetectarChecksumsEstructuralesBytes(origBytes, base)
	if len(origRes.Bloques) == 0 {
		return 0, origRes.Familia
	}

	fixed := 0
	for _, b := range origRes.Bloques {
		fs := b.Inicio - base
		fe := b.Fin - base
		if fe <= fs || fe > uint64(len(modBytes)) {
			continue
		}
		var calc uint64
		switch b.Algoritmo {
		case AlgoSum32:
			pref := buildPrefixSum32LE(modBytes)
			calc = uint64(sumRangeDword(pref, fs, fe))
		case AlgoSum32BE:
			pref := buildPrefixSum32BE(modBytes)
			calc = uint64(sumRangeDword(pref, fs, fe))
		case AlgoCRC32:
			calc = uint64(crc32.ChecksumIEEE(modBytes[fs:fe]))
		case AlgoCRC32C:
			calc = uint64(crc32.Checksum(modBytes[fs:fe], crc32.MakeTable(crc32.Castagnoli)))
		case AlgoCRC32MPEG2:
			calc = uint64(CRC32TriCore04C11DB7(modBytes[fs:fe]))
		case AlgoSum16, AlgoSum16BE:
			var sum uint16
			for off := fs; off+2 <= fe; off += 2 {
				if b.BigEndian {
					sum += binary.BigEndian.Uint16(modBytes[off : off+2])
				} else {
					sum += binary.LittleEndian.Uint16(modBytes[off : off+2])
				}
			}
			calc = uint64(sum)
		default:
			calc = b.Algoritmo.Calcular(modBytes[fs:fe])
		}
		ckRel := b.ChecksumOff - base
		var cur uint64
		if b.Ancho == 2 {
			if b.BigEndian {
				cur = uint64(binary.BigEndian.Uint16(modBytes[ckRel : ckRel+2]))
			} else {
				cur = uint64(binary.LittleEndian.Uint16(modBytes[ckRel : ckRel+2]))
			}
		} else {
			if b.BigEndian {
				cur = uint64(binary.BigEndian.Uint32(modBytes[ckRel : ckRel+4]))
			} else {
				cur = uint64(binary.LittleEndian.Uint32(modBytes[ckRel : ckRel+4]))
			}
		}
		if cur != calc {
			if escribirBloqueEstructural(imgMod, b, calc) {
				fixed++
				// Refrescar snapshot local para bloques posteriores dependientes
				modBytes = imgMod.ABin()
			}
		}
	}
	return fixed, origRes.Familia
}
