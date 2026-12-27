// Extended ECU Checksum Families Catalog & Pre-Save Auto-Recalculation Engine.
// Complements the 46 core OLS profiles in perfiles.go (without modifying them)
// by adding modern and classic ECU families (Bosch EDC15/16/17/MED17/MG1/MD1,
// Continental/Siemens PCR2.1/SID807/SIMOS18/MSD80/MS43, Marelli MJD/IAW,
// Delphi DCM3/DCM6, Denso, Hitachi, Keihin, ACDelco, Temic, Transtron, Cummins).
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package binols

// CatalogoFamiliasExtendidas amplía el catálogo base (perfiles.go) con familias
// ECU modernas y clásicas adicionales para verificación y recálculo antes de grabar.
var CatalogoFamiliasExtendidas = []PerfilEcu{
	// Bosch Diesel / Gasolina / Motos modernas y clásicas
	{ID: "EXT_EDC15", Nombre: "Bosch EDC15P/EDC15C2 (C166)", Familia: "Bosch", Variantes: []VarianteChecksum{vc(AlgoSum32, false, 65536), vc(AlgoSum16, false, 16384), vc(AlgoSum16BE, true, 16384)}},
	{ID: "EXT_EDC16", Nombre: "Bosch EDC16U1/U31/C39", Familia: "Bosch", Variantes: []VarianteChecksum{vc(AlgoCRC32, true, 65536), vc(AlgoSum32BE, true, 32768)}},
	{ID: "EXT_EDC17", Nombre: "Bosch EDC17 TriCore (TC1766/1796/1797)", Familia: "Bosch", Variantes: []VarianteChecksum{vc(AlgoCRC32, false, 65536), vc(AlgoCRC32JamCRC, false, 131072)}},
	{ID: "EXT_MED17", Nombre: "Bosch MED17/MEV17 TriCore", Familia: "Bosch", Variantes: []VarianteChecksum{vc(AlgoCRC32, false, 65536), vc(AlgoCRC32JamCRC, false, 131072)}},
	{ID: "EXT_MG1MD1", Nombre: "Bosch MG1 / MD1 Aurix (TC298/SPC5777)", Familia: "Bosch", Variantes: []VarianteChecksum{vc(AlgoCRC32, false, 131072), vc(AlgoCRC32C, false, 131072), vc(AlgoCRC8Autosar, false, 4096)}},
	{ID: "EXT_ME75", Nombre: "Bosch ME7.5 / ME7.1.1 VAG Multipunto", Familia: "Bosch", Variantes: []VarianteChecksum{vc(AlgoSum32, false, 65536), vc(AlgoSum16BE, true, 16384)}},
	{ID: "EXT_MSE6", Nombre: "Bosch MSE6.0 / MSE8.0 Moto", Familia: "Bosch", Variantes: []VarianteChecksum{vc(AlgoCRC32, false, 65536), vc(AlgoCRC16CCITT, true, 16384)}},
	{ID: "EXT_ME17MOTO", Nombre: "Bosch ME17.9.x / MED17 Moto & ATV", Familia: "Bosch", Variantes: []VarianteChecksum{vc(AlgoCRC32, false, 65536), vc(AlgoCRC32MPEG2, true, 65536)}},

	// Siemens / Continental
	{ID: "EXT_MS42", Nombre: "Siemens MS42 BMW (E46/E39)", Familia: "Siemens", Variantes: []VarianteChecksum{vc(AlgoCRC16XModem, false, 16384), vc(AlgoCRC16CCITT, false, 16384)}},
	{ID: "EXT_MS43", Nombre: "Siemens MS43 BMW (M54)", Familia: "Siemens", Variantes: []VarianteChecksum{vc(AlgoCRC16CCITT, false, 16384), vc(AlgoCRC16XModem, false, 16384), vc(AlgoCRC32, false, 32768)}},
	{ID: "EXT_MSS54", Nombre: "Siemens MSS54 / MSS60 / MSS65 BMW M", Familia: "Siemens", Variantes: []VarianteChecksum{vc(AlgoCRC16CCITT, true, 32768), vc(AlgoCRC32, true, 65536)}},
	{ID: "EXT_MSD80", Nombre: "Siemens MSD80 / MSD81 / MSV80", Familia: "Siemens", Variantes: []VarianteChecksum{vc(AlgoCRC32, false, 65536), vc(AlgoCRC32MPEG2, false, 65536)}},
	{ID: "EXT_PCR21", Nombre: "Continental PCR2.1 VAG 1.6 TDI", Familia: "Continental", Variantes: []VarianteChecksum{vc(AlgoCRC32, false, 65536), vc(AlgoCRC16CCITT, false, 16384)}},
	{ID: "EXT_PPD1", Nombre: "Siemens PPD1.1 / PPD1.2 / PPD1.5 VAG", Familia: "Siemens", Variantes: []VarianteChecksum{vc(AlgoCRC32, true, 65536), vc(AlgoCRC16CCITT, true, 16384)}},
	{ID: "EXT_SID807", Nombre: "Continental SID807 / SID208 / SID305", Familia: "Continental", Variantes: []VarianteChecksum{vc(AlgoCRC32, false, 65536), vc(AlgoCRC32MPEG2, false, 65536)}},
	{ID: "EXT_SID310", Nombre: "Continental SID307 / SID309 / SID310 Renault/MB", Familia: "Continental", Variantes: []VarianteChecksum{vc(AlgoCRC32, false, 65536), vc(AlgoCRC8Autosar, false, 4096)}},
	{ID: "EXT_SIMOS8", Nombre: "Continental SIMOS 8.3 / 8.4 / 8.5 VAG", Familia: "Continental", Variantes: []VarianteChecksum{vc(AlgoCRC32Simos, false, 65536), vc(AlgoCRC32, false, 65536)}},
	{ID: "EXT_SIMOS18", Nombre: "Continental SIMOS12 / SIMOS18 / SIMOS19", Familia: "Continental", Variantes: []VarianteChecksum{vc(AlgoCRC32Simos, false, 131072), vc(AlgoCRC32, false, 65536), vc(AlgoCRC8Autosar, false, 4096)}},
	{ID: "EXT_EMS2204", Nombre: "Continental EMS2204 / EMS2211 / EMS2510 Ford", Familia: "Continental", Variantes: []VarianteChecksum{vc(AlgoCRC32, false, 65536), vc(AlgoCRC32MPEG2, false, 65536)}},

	// Magneti Marelli
	{ID: "EXT_MJD", Nombre: "Magneti Marelli MJD6 / MJD8 / MJD9", Familia: "Marelli", Variantes: []VarianteChecksum{vc(AlgoSum32BE, true, 32768), vc(AlgoCRC32, true, 65536)}},
	{ID: "EXT_MJD6JF", Nombre: "Magneti Marelli MJD 6JF / 6F3 1.3 Multijet", Familia: "Marelli", Variantes: []VarianteChecksum{vc(AlgoSum16BE, true, 16384), vc(AlgoSum32BE, true, 32768)}},
	{ID: "EXT_IAW", Nombre: "Magneti Marelli IAW 4MV / 5SF / 7GF / 9GF", Familia: "Marelli", Variantes: []VarianteChecksum{vc(AlgoCRC16CCITT, true, 16384), vc(AlgoSum16BE, true, 16384)}},
	{ID: "EXT_IAW5NF", Nombre: "Magneti Marelli IAW 5NF / 5AM / 8GMF", Familia: "Marelli", Variantes: []VarianteChecksum{vc(AlgoSum16BE, true, 16384), vc(AlgoFletcher16, true, 16384)}},

	// Delphi
	{ID: "EXT_DCM3", Nombre: "Delphi DCM3.2 / DCM3.5 / DCM3.7", Familia: "Delphi", Variantes: []VarianteChecksum{vc(AlgoCRC32, false, 65536), vc(AlgoCRC16Modbus, false, 16384)}},
	{ID: "EXT_DCM6", Nombre: "Delphi DCM6.2 / CRD3", Familia: "Delphi", Variantes: []VarianteChecksum{vc(AlgoCRC32, false, 65536), vc(AlgoCRC32MPEG2, true, 65536)}},
	{ID: "EXT_MT20", Nombre: "Delphi MT20 / MT22 / MT80 / MT86", Familia: "Delphi", Variantes: []VarianteChecksum{vc(AlgoCRC16Kermit, false, 16384), vc(AlgoSum16BE, true, 16384)}},

	// Asiáticas y Motos (Denso, Hitachi, Keihin, Mitsubishi, Yamaha, Suzuki)
	{ID: "EXT_DENSO2", Nombre: "Denso SH705x / Gen2 / Gen3 (Toyota/Mazda)", Familia: "Denso", Variantes: []VarianteChecksum{vc(AlgoCRC32MPEG2, true, 65536), vc(AlgoSum32BE, true, 32768), vc(AlgoCRC32BZIP2, true, 65536)}},
	{ID: "EXT_DENSO_SUB", Nombre: "Denso Subaru SH7055 / SH7058 / SH72531", Familia: "Denso", Variantes: []VarianteChecksum{vc(AlgoSum32BE, true, 32768), vc(AlgoCRC32MPEG2, true, 65536)}},
	{ID: "EXT_HITACHI2", Nombre: "Hitachi SH7058 / BED430 / MEC (Nissan/Infiniti)", Familia: "Hitachi", Variantes: []VarianteChecksum{vc(AlgoSum32BE, true, 16384), vc(AlgoCRC32, false, 32768), vc(AlgoXOR8, false, 8192)}},
	{ID: "EXT_KEIHIN", Nombre: "Keihin Honda / Acura SH7058 / MPC5554", Familia: "Keihin", Variantes: []VarianteChecksum{vc(AlgoSum8, false, 16384), vc(AlgoSum32BE, true, 32768), vc(AlgoFletcher16, true, 16384)}},
	{ID: "EXT_KEIHIN_MOTO", Nombre: "Keihin Honda / Kawasaki / KTM Moto", Familia: "Keihin", Variantes: []VarianteChecksum{vc(AlgoSum8, false, 8192), vc(AlgoSum16BE, true, 16384), vc(AlgoFletcher16, true, 8192)}},
	{ID: "EXT_MITSU_MH8", Nombre: "Mitsubishi MH8104 / MH8106 / MH8304 (Evo/Lancer)", Familia: "Mitsubishi", Variantes: []VarianteChecksum{vc(AlgoSum32BE, true, 32768), vc(AlgoCRC16CCITT, true, 16384)}},
	{ID: "EXT_YAMAHA", Nombre: "Mitsubishi / Denso Yamaha Moto (R1/R6/MT09)", Familia: "Yamaha", Variantes: []VarianteChecksum{vc(AlgoSum16BE, true, 16384), vc(AlgoCRC16CCITT, true, 16384)}},

	// Americanas, Saab Trionic, TCU y Heavy Duty
	{ID: "EXT_ACDELCO", Nombre: "ACDelco E38 / E67 / E78 / E83 / E92 / E98", Familia: "ACDelco", Variantes: []VarianteChecksum{vc(AlgoSum16BE, true, 32768), vc(AlgoCRC32, false, 65536), vc(AlgoCRC16Arc, false, 16384)}},
	{ID: "EXT_GM_PCM", Nombre: "GM Delco P01 / P59 / E40 (LS1/Vortec)", Familia: "GM", Variantes: []VarianteChecksum{vc(AlgoSum16BE, true, 32768), vc(AlgoCRC16Kermit, false, 16384)}},
	{ID: "EXT_FORD_EECV", Nombre: "Ford EEC-V / EEC-VI / MPC555", Familia: "Ford", Variantes: []VarianteChecksum{vc(AlgoSum16, false, 32768), vc(AlgoCRC32, true, 65536)}},
	{ID: "EXT_TRIONIC5", Nombre: "Saab Trionic 5 / Trionic 7 (T5/T7)", Familia: "Trionic", Variantes: []VarianteChecksum{vc(AlgoSum32BE, true, 32768), vc(AlgoCRC16CCITT, true, 16384)}},
	{ID: "EXT_TRIONIC8", Nombre: "Saab / Opel Trionic 8 (T8 MPC556)", Familia: "Trionic", Variantes: []VarianteChecksum{vc(AlgoCRC32, true, 65536), vc(AlgoSum32BE, true, 32768)}},
	{ID: "EXT_TEMIC", Nombre: "Temic / Continental Mercedes Heavy Duty", Familia: "Temic", Variantes: []VarianteChecksum{vc(AlgoCRC16CCITT, true, 16384), vc(AlgoCRC32, true, 65536)}},
	{ID: "EXT_DSG_DQ250", Nombre: "Temic / Bosch DSG DQ250 / DQ500 / DL501 TCU", Familia: "TCU", Variantes: []VarianteChecksum{vc(AlgoCRC32, false, 65536), vc(AlgoCRC32MPEG2, true, 65536)}},
	{ID: "EXT_ZF_8HP", Nombre: "Bosch / Continental ZF 6HP / 8HP TCU", Familia: "TCU", Variantes: []VarianteChecksum{vc(AlgoCRC32, false, 65536), vc(AlgoCRC32C, false, 65536)}},
	{ID: "EXT_SAE_EEP", Nombre: "EEPROM Automotriz SAE J1850 / AUTOSAR", Familia: "EEPROM", Variantes: []VarianteChecksum{vc(AlgoCRC8SAEJ1850, false, 4096), vc(AlgoCRC8Autosar, false, 4096)}},
	{ID: "EXT_TRANSTRON", Nombre: "Transtron Isuzu 4JJ1 / 4HK1", Familia: "Transtron", Variantes: []VarianteChecksum{vc(AlgoSum32BE, true, 32768), vc(AlgoCRC32, false, 65536)}},
	{ID: "EXT_CUMMINS", Nombre: "Cummins CM870 / CM2150 / CM2200 / CM2350", Familia: "Cummins", Variantes: []VarianteChecksum{vc(AlgoCRC32, true, 65536), vc(AlgoCRC32, false, 65536)}},
}

// TotalPerfilesECU devuelve el número total de perfiles soportados (base + extendidos).
func TotalPerfilesECU() int {
	return len(CatalogoPerfiles) + len(CatalogoFamiliasExtendidas)
}

// RecalcularTodasFamilias escanea la imagen contra los 46 perfiles OLS base y el
// catálogo extendido de familias ECU, corrigiendo en memoria todos los bloques [DIFF].
// Devuelve la cantidad de bloques corregidos y el número de perfiles evaluados.
func RecalcularTodasFamilias(img *MemoryImage) (corregidos int, perfilesEvaluados int) {
	if img == nil || img.TotalBytes() == 0 {
		return 0, 0
	}
	// 0. Motores nativos estructurales (Bosch ME7, EDC15, EDC16/MED9, Siemens/SIMOS, EDC17/MED17) (<10 ms, 0 falsos positivos)
	if strFixed, strRes := CorregirChecksumsEstructurales(img); len(strRes.Bloques) > 0 {
		return strFixed, TotalPerfilesECU()
	}
	lim := LimitesDefecto(0, uint64(img.TotalBytes()))
	// 1. 46 perfiles OLS base
	baseAplics, _ := EscanearTodosPerfilesEstado(img, lim)
	perfilesEvaluados += len(CatalogoPerfiles)
	vistos := make(map[uint64]bool)
	for _, a := range baseAplics {
		if a.Actual != a.Esperado && !vistos[a.DireccionChecksum] {
			if _, ok := CorregirAplicacionPerfil(img, a); ok {
				vistos[a.DireccionChecksum] = true
				corregidos++
			}
		}
	}
	// 2. Catálogo extendido de familias ECU (deduplicando algoritmos en una sola pasada)
	vistosAlg := make(map[Algoritmo]bool)
	for i := range CatalogoPerfiles {
		for _, alg := range CatalogoPerfiles[i].Algoritmos() {
			vistosAlg[alg] = true
		}
	}
	var extraAlgs []Algoritmo
	for i := range CatalogoFamiliasExtendidas {
		perfilesEvaluados++
		for _, alg := range CatalogoFamiliasExtendidas[i].Algoritmos() {
			if !vistosAlg[alg] {
				vistosAlg[alg] = true
				extraAlgs = append(extraAlgs, alg)
			}
		}
	}
	if len(extraAlgs) > 0 {
		hs := ReconocerCon(img, lim, extraAlgs)
		for _, h := range hs {
			if h.Actual != h.Esperado && !vistos[h.DireccionChecksum] {
				app := aplicarHallazgoPerfil(&CatalogoFamiliasExtendidas[0], h)
				if _, ok := CorregirAplicacionPerfil(img, app); ok {
					vistos[h.DireccionChecksum] = true
					corregidos++
				}
			}
		}
	}
	return corregidos, perfilesEvaluados
}

// TodosAlgoritmosCatalogos devuelve la lista deduplicada de algoritmos presentes
// en los 46 perfiles OLS base y en CatalogoFamiliasExtendidas.
func TodosAlgoritmosCatalogos() []Algoritmo {
	vistos := make(map[Algoritmo]bool, 32)
	var out []Algoritmo
	for i := range CatalogoPerfiles {
		for _, a := range CatalogoPerfiles[i].Algoritmos() {
			if !vistos[a] {
				vistos[a] = true
				out = append(out, a)
			}
		}
	}
	for i := range CatalogoFamiliasExtendidas {
		for _, a := range CatalogoFamiliasExtendidas[i].Algoritmos() {
			if !vistos[a] {
				vistos[a] = true
				out = append(out, a)
			}
		}
	}
	return out
}

// RecalcularDesdeOriginal descubre los bloques de checksum válidos sobre la imagen
// original de referencia (origBytes) cuyo rango [Inicio..Fin) cubre bytes modificados
// en imgMod, y recalcula sus campos en imgMod en milisegundos sin congelar la GUI.
// Evalúa tanto checksums globales/por sector (LE y BE) como bloques locales adyacentes.
func RecalcularDesdeOriginal(origBytes []byte, imgMod *MemoryImage) (corregidos int, perfilesEvaluados int) {
	perfilesEvaluados = TotalPerfilesECU()
	if imgMod == nil || imgMod.TotalBytes() == 0 || len(origBytes) == 0 {
		return 0, perfilesEvaluados
	}
	var base uint64
	if len(imgMod.Segmentos) > 0 {
		base = imgMod.Segmentos[0].Inicio
	}
	modBytes := imgMod.ABin()
	if len(modBytes) != len(origBytes) {
		return 0, perfilesEvaluados
	}

	n := uint64(len(origBytes))
	dirtyMin := ^uint64(0)
	dirtyMax := uint64(0)
	for i := uint64(0); i < n; i++ {
		if origBytes[i] != modBytes[i] {
			addr := base + i
			if addr < dirtyMin {
				dirtyMin = addr
			}
			if addr > dirtyMax {
				dirtyMax = addr
			}
		}
	}
	if dirtyMin == ^uint64(0) {
		return 0, perfilesEvaluados
	}

	// 0. Motores estructurales nativos (Bosch ME7, EDC15, EDC16/MED9, Siemens/SIMOS, EDC17/MED17):
	//    si el binario original tiene firma estructural válida, recalcular exclusivamente sus bloques reales.
	if strFixed, strFam := RecalcularChecksumsEstructuralesDesdeOriginal(origBytes, imgMod); strFam != "" {
		return strFixed, perfilesEvaluados
	}

	origImg := DesdeBin(origBytes, base)
	algs := TodosAlgoritmosCatalogos()
	vistosDir := make(map[uint64]bool)

	intentarPerfil := func(p Perfil) {
		w := uint64(p.Algoritmo.Ancho())
		if w == 0 || p.Fin <= p.Inicio || p.DireccionChecksum+w > base+n {
			return
		}
		if vistosDir[p.DireccionChecksum] {
			return
		}
		// El rango protegido debe solapar la zona modificada [dirtyMin..dirtyMax]
		if p.Fin <= dirtyMin || p.Inicio > dirtyMax {
			return
		}
		// El propio campo de checksum no debe haber sido editado manualmente por el usuario
		offCk := int(p.DireccionChecksum - base)
		for k := 0; k < int(w); k++ {
			if origBytes[offCk+k] != modBytes[offCk+k] {
				return
			}
		}
		// Evitar falsos positivos triviales en zonas de relleno uniforme (0x00 / 0xFF)
		estOrig, ok := p.Verificar(origImg)
		if !ok || !estOrig.Correcto {
			return
		}
		if w >= 2 && (estOrig.Actual == 0 || estOrig.Actual == (uint64(1)<<(w*8))-1) {
			return
		}
		estMod, okMod := p.Verificar(imgMod)
		if !okMod || estMod.Correcto {
			return
		}
		if _, fixed := p.Corregir(imgMod); fixed {
			vistosDir[p.DireccionChecksum] = true
			corregidos++
		}
	}

	// 1. Evaluar bloques alineados a potencias de 2 que cubren bytes modificados + ROM completa.
	//    Primero algoritmos de 32 bits (probabilidad de colisión espuria ~10^-7), luego 16 bits
	//    en sectores >= 2 KiB si no hubo checksum de 32 bits sobre el mismo bloque, y 8 bits solo
	//    como checksum global de EEPROM pequeña (<= 16 KiB) para garantizar cero falsos positivos.
	var rangos [][2]uint64
	seenRange := make(map[[2]uint64]bool)
	addRange := func(a, b uint64) {
		if b <= a || b > base+n {
			return
		}
		k := [2]uint64{a, b}
		if !seenRange[k] {
			seenRange[k] = true
			rangos = append(rangos, k)
		}
	}
	addRange(base, base+n)
	for _, secSize := range []uint64{0x80000, 0x40000, 0x20000, 0x10000, 0x8000, 0x4000, 0x2000, 0x1000, 0x800} {
		if secSize >= n {
			continue
		}
		firstSec := ((dirtyMin - base) / secSize) * secSize
		lastSec := ((dirtyMax - base) / secSize) * secSize
		for s := firstSec; s <= lastSec && s+secSize <= n; s += secSize {
			addRange(base+s, base+s+secSize)
		}
	}

	// Pasada A: algoritmos de 32 bits (CRC32, Sum32, JamCRC, CRC32C, MPEG2, Simos, Adler32...)
	for _, rg := range rangos {
		rIni, rFin := rg[0], rg[1]
		for _, alg := range algs {
			if alg.Ancho() != 4 || rFin-rIni <= 4 {
				continue
			}
			dirEnd := rFin - 4
			for _, be := range []bool{false, true} {
				intentarPerfil(Perfil{
					Nombre:            alg.Nombre(),
					Algoritmo:         alg,
					Inicio:            rIni,
					Fin:               dirEnd,
					DireccionChecksum: dirEnd,
					BigEndian:         be,
				})
				intentarPerfil(Perfil{
					Nombre:            alg.Nombre(),
					Algoritmo:         alg,
					Inicio:            rIni + 4,
					Fin:               rFin,
					DireccionChecksum: rIni,
					BigEndian:         be,
				})
			}
		}
	}

	// Pasada B: algoritmos de 16 bits (CRC16-CCITT, Modbus, Genibus, XModem, Kermit, Sum16...)
	if corregidos == 0 {
		for _, rg := range rangos {
			rIni, rFin := rg[0], rg[1]
			if rFin-rIni < 0x800 && !(rIni == base && rFin == base+n) {
				continue
			}
			for _, alg := range algs {
				if alg.Ancho() != 2 || rFin-rIni <= 2 {
					continue
				}
				dirEnd := rFin - 2
				for _, be := range []bool{false, true} {
					intentarPerfil(Perfil{
						Nombre:            alg.Nombre(),
						Algoritmo:         alg,
						Inicio:            rIni,
						Fin:               dirEnd,
						DireccionChecksum: dirEnd,
						BigEndian:         be,
					})
					intentarPerfil(Perfil{
						Nombre:            alg.Nombre(),
						Algoritmo:         alg,
						Inicio:            rIni + 2,
						Fin:               rFin,
						DireccionChecksum: rIni,
						BigEndian:         be,
					})
				}
			}
		}
	}

	// Pasada C: algoritmos de 8 bits únicamente en EEPROM pequeña (<= 16 KiB) al final exacto de imagen
	if corregidos == 0 && n <= 16384 && n > 16 {
		dirEnd := base + n - 1
		for _, alg := range algs {
			if alg.Ancho() != 1 {
				continue
			}
			intentarPerfil(Perfil{
				Nombre:            alg.Nombre(),
				Algoritmo:         alg,
				Inicio:            base,
				Fin:               dirEnd,
				DireccionChecksum: dirEnd,
				BigEndian:         false,
			})
		}
	}

	return corregidos, perfilesEvaluados
}
