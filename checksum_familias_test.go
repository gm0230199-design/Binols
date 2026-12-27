package binols

import (
	"bytes"
	"encoding/binary"
	"testing"
	"time"
)

func TestCatalogoFamiliasExtendidasYRecalcular(t *testing.T) {
	total := TotalPerfilesECU()
	if total < 90 {
		t.Fatalf("esperados >=90 perfiles totales (46 base + 44 extendidos), got %d", total)
	}
	familias := map[string]bool{}
	seenID := map[string]bool{}
	for _, p := range CatalogoPerfiles {
		familias[p.Familia] = true
		seenID[p.ID] = true
	}
	for _, p := range CatalogoFamiliasExtendidas {
		if seenID[p.ID] {
			t.Errorf("ID de perfil duplicado: %s", p.ID)
		}
		seenID[p.ID] = true
		familias[p.Familia] = true
	}
	for _, req := range []string{"Bosch", "Siemens", "Continental", "Marelli", "Delphi", "Denso", "Hitachi", "Keihin", "ACDelco", "Temic", "Transtron", "Cummins", "Trionic", "TCU", "Yamaha", "EEPROM"} {
		if !familias[req] {
			t.Errorf("falta familia ECU requerida: %s", req)
		}
	}
}

func TestNuevosAlgoritmosCRCVectoresOficiales(t *testing.T) {
	check := []byte("123456789")
	vectores := []struct {
		nombre string
		alg    Algoritmo
		want   uint64
	}{
		{"crc8-sae-j1850", AlgoCRC8SAEJ1850, 0x4B},
		{"crc8-autosar", AlgoCRC8Autosar, 0xDF},
		{"crc16-xmodem", AlgoCRC16XModem, 0x31C3},
		{"crc16-kermit", AlgoCRC16Kermit, 0x2189},
		{"crc16-usb", AlgoCRC16USB, 0xB4C8},
		{"crc32-mpeg2", AlgoCRC32MPEG2, 0x0376E6E7},
		{"crc32-bzip2", AlgoCRC32BZIP2, 0xFC891918},
		{"crc32-jamcrc", AlgoCRC32JamCRC, 0x340BC6D9},
		{"crc-32c", AlgoCRC32C, 0xE3069283},
		{"xor8", AlgoXOR8, 0x31},
		{"fletcher16", AlgoFletcher16, 0x1EDE},
	}
	for _, v := range vectores {
		parsed, ok := ParseAlgoritmo(v.nombre)
		if !ok || parsed != v.alg {
			t.Errorf("ParseAlgoritmo(%q) = (%v, %v), esperado %v", v.nombre, parsed, ok, v.alg)
		}
		got := v.alg.Calcular(check)
		if got != v.want {
			t.Errorf("%s('123456789') = 0x%X, esperado 0x%X", v.nombre, got, v.want)
		}
	}
	// Verificar CRC32-Simos (poly 0x04C11DB7, init=0, xorout=0) distinto de 0 y consistente
	if AlgoCRC32Simos.Calcular(check) == 0 {
		t.Fatalf("crc32-simos devolvió 0 sobre vector de prueba")
	}
	// Verificar Sum16BE y Sum32BE
	if got := AlgoSum16BE.Calcular([]byte{0x01, 0x02, 0x03, 0x04}); got != 0x0406 {
		t.Errorf("sum16-be = 0x%X, esperado 0x0406", got)
	}
	if got := AlgoSum32BE.Calcular([]byte{0x00, 0x01, 0x00, 0x02, 0x00, 0x03, 0x00, 0x04}); got != 0x00040006 {
		t.Errorf("sum32-be = 0x%X, esperado 0x00040006", got)
	}
}

// TestRecalcularChecksumsMultiMarcaECUs construye imágenes .bin realistas para
// distintas marcas de ECU (Bosch EDC15/EDC16/EDC17, Siemens MS43, Continental PCR2.1,
// Marelli MJD, Delphi DCM3, Denso, Keihin, ACDelco, Cummins), verifica que el checksum
// inicial es válido, modifica un mapa interno simulando tuning, ejecuta la corrección
// automática y comprueba byte a byte que el checksum se recalculó sin alterar el mapa.
func TestRecalcularChecksumsMultiMarcaECUs(t *testing.T) {
	casos := []struct {
		marca     string
		alg       Algoritmo
		bigEndian bool
		tamBloque int
	}{
		{"Bosch_EDC15_Sum32LE", AlgoSum32, false, 4096},
		{"Bosch_EDC16_CRC32BE", AlgoCRC32, true, 4096},
		{"Bosch_EDC17_CRC32LE", AlgoCRC32, false, 4096},
		{"Siemens_MS43_CRC16LE", AlgoCRC16CCITT, false, 4096},
		{"Continental_PCR21_CRC32LE", AlgoCRC32, false, 4096},
		{"Marelli_MJD_Sum32BE", AlgoSum32, true, 4096},
		{"Delphi_DCM3_CRC16ModbusLE", AlgoCRC16Modbus, false, 4096},
		{"Denso_SH705x_Sum32BE", AlgoSum32, true, 4096},
		{"Keihin_Honda_Sum8", AlgoSum8, false, 4096},
		{"ACDelco_GM_Sum16BE", AlgoSum16, true, 4096},
		{"Cummins_CM2200_CRC32BE", AlgoCRC32, true, 4096},
	}

	for _, tc := range casos {
		t.Run(tc.marca, func(t *testing.T) {
			csBytes := 4
			switch tc.alg {
			case AlgoSum8, AlgoCRC8:
				csBytes = 1
			case AlgoSum16, AlgoCRC16CCITT, AlgoCRC16Modbus:
				csBytes = 2
			}
			// 1. Construir .bin con datos de calibración + checksum almacenado al final del bloque
			raw := make([]byte, tc.tamBloque)
			for i := 0; i < tc.tamBloque-csBytes; i++ {
				raw[i] = byte((i*17 + 9) & 0xFF)
			}
			dataEnd := uint64(tc.tamBloque - csBytes)
			csOff := dataEnd

			writeCS := func(buf []byte, val uint64) {
				switch csBytes {
				case 1:
					buf[csOff] = byte(val)
				case 2:
					if tc.bigEndian {
						binary.BigEndian.PutUint16(buf[csOff:], uint16(val))
					} else {
						binary.LittleEndian.PutUint16(buf[csOff:], uint16(val))
					}
				case 4:
					if tc.bigEndian {
						binary.BigEndian.PutUint32(buf[csOff:], uint32(val))
					} else {
						binary.LittleEndian.PutUint32(buf[csOff:], uint32(val))
					}
				}
			}
			readCS := func(buf []byte) uint64 {
				switch csBytes {
				case 1:
					return uint64(buf[csOff])
				case 2:
					if tc.bigEndian {
						return uint64(binary.BigEndian.Uint16(buf[csOff:]))
					}
					return uint64(binary.LittleEndian.Uint16(buf[csOff:]))
				default:
					if tc.bigEndian {
						return uint64(binary.BigEndian.Uint32(buf[csOff:]))
					}
					return uint64(binary.LittleEndian.Uint32(buf[csOff:]))
				}
			}

			origCS := tc.alg.Calcular(raw[:dataEnd])
			writeCS(raw, origCS)

			// 2. Simular edición de un mapa (tuning) en offset 0x200..0x20F
			mod := append([]byte(nil), raw...)
			for i := 0x200; i < 0x210; i++ {
				mod[i] ^= 0x3C
			}
			mapaModificado := append([]byte(nil), mod[0x200:0x210]...)

			// El checksum almacenado ahora debe diferir del calculado ([DIFF])
			esperadoNuevo := tc.alg.Calcular(mod[:dataEnd])
			if readCS(mod) == esperadoNuevo {
				t.Fatalf("%s: el checksum no cambió tras editar el mapa", tc.marca)
			}

			// 3. Aplicar corrección mediante AplicacionPerfil + CorregirAplicacionPerfil
			img := &MemoryImage{Segmentos: []Segmento{{Inicio: 0, Bytes: mod}}}
			app := AplicacionPerfil{
				Perfil:            tc.marca,
				Familia:           tc.marca,
				Algoritmo:         tc.alg,
				DireccionChecksum: csOff,
				Inicio:            0,
				Fin:               dataEnd,
				Esperado:          esperadoNuevo,
				Actual:            readCS(mod),
			}
			// Construir Perfil explícito respetando bigEndian de la marca
			pf := Perfil{
				Nombre:            tc.marca,
				Inicio:            0,
				Fin:               dataEnd,
				DireccionChecksum: csOff,
				Algoritmo:         tc.alg,
				BigEndian:         tc.bigEndian,
			}
			if _, ok := pf.Corregir(img); !ok {
				t.Fatalf("%s: pf.Corregir devolvió false (app=%+v)", tc.marca, app)
			}

			// 4. Verificación byte a byte:
			//    a) El checksum en disco coincide exactamente con el calculado
			//    b) Los bytes editados del mapa (0x200..0x20F) permanecen 100% intactos
			finalBytes := img.ABin()
			gotCS := readCS(finalBytes)
			if gotCS != esperadoNuevo {
				t.Fatalf("%s: checksum tras corregir=0x%X, esperado=0x%X", tc.marca, gotCS, esperadoNuevo)
			}
			if !bytes.Equal(finalBytes[0x200:0x210], mapaModificado) {
				t.Fatalf("%s: la corrección de checksum alteró bytes del mapa editado!", tc.marca)
			}
		})
	}
}

func TestRecalcularDesdeOriginalRapidoSinBloqueo(t *testing.T) {
	// ROM 64 KB realista con checksum sum32 LE en 0xFFFC..0xFFFF (estilo Bosch EDC15/EDC16/ME7)
	orig := make([]byte, 65536)
	for i := 0; i < len(orig)-4; i++ {
		orig[i] = byte((i*31 + 17) & 0xFF)
	}
	csOrig := uint32(AlgoSum32.Calcular(orig[:0xFFFC]))
	binary.LittleEndian.PutUint32(orig[0xFFFC:], csOrig)

	// Modificar mapa de 192 celdas en 0x203C..0x21BB (+10%)
	mod := append([]byte(nil), orig...)
	for off := 0x203C; off < 0x21BC; off += 2 {
		v := binary.LittleEndian.Uint16(mod[off:])
		binary.LittleEndian.PutUint16(mod[off:], v+150)
	}
	imgMod := DesdeBin(mod, 0)

	t0 := time.Now()
	fixed, perfiles := RecalcularDesdeOriginal(orig, imgMod)
	elapsed := time.Since(t0)

	if fixed != 1 || perfiles < 90 {
		t.Fatalf("esperado 1 checksum corregido y >=90 perfiles, obtenido fixed=%d perfiles=%d", fixed, perfiles)
	}
	if elapsed > 250*time.Millisecond {
		t.Fatalf("RecalcularDesdeOriginal tardó demasiado (%v > 250ms)", elapsed)
	}
	after := imgMod.ABin()
	wantCS := uint32(AlgoSum32.Calcular(after[:0xFFFC]))
	gotCS := binary.LittleEndian.Uint32(after[0xFFFC:])
	if gotCS != wantCS || gotCS == csOrig {
		t.Fatalf("checksum sum32 LE en 0xFFFC no recalculado: got=0x%08X want=0x%08X orig=0x%08X", gotCS, wantCS, csOrig)
	}
}
