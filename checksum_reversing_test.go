package binols

import (
	"bytes"
	"testing"
)

func TestCRC32ReflejadoNoZero(t *testing.T) {
	// Con datos vacios e init=0: si allowZero=false devuelve 1; si allowZero=true devuelve 0.
	if got := CRC32ReflejadoNoZero(nil, 0, false); got != 1 {
		t.Fatalf("esperado 1 con allowZero=false, obtenido 0x%08X", got)
	}
	if got := CRC32ReflejadoNoZero(nil, 0, true); got != 0 {
		t.Fatalf("esperado 0 con allowZero=true, obtenido 0x%08X", got)
	}

	// Para "123456789" con init=0xFFFFFFFF, el inverso (~res) debe coincidir con CRC-32 IEEE (0xCBF43926).
	raw := CRC32ReflejadoNoZero([]byte("123456789"), 0xFFFFFFFF, false)
	if ^raw != 0xCBF43926 {
		t.Fatalf("esperado ^raw=0xCBF43926, obtenido 0x%08X", ^raw)
	}
}

func TestCRC32SalPosYHibrido(t *testing.T) {
	// Menos de 8 bytes: CRC32Hibrido y CRC32ReflejadoConSalPos deben coincidir (cuando resultado != 0).
	corto := []byte("1234567")
	sal := CRC32ReflejadoConSalPos(corto, 0xFFFFFFFF, true)
	hib := CRC32Hibrido(corto, 0xFFFFFFFF)
	if sal != hib {
		t.Fatalf("para <8 bytes salpos (0x%08X) debe coincidir con hibrido (0x%08X)", sal, hib)
	}

	// Con 8 bytes exactos (i==7): hibrido aplica mezcla con tabla sin reflejar, por lo que debe diferir.
	ocho := []byte("12345678")
	sal8 := CRC32ReflejadoConSalPos(ocho, 0xFFFFFFFF, true)
	hib8 := CRC32Hibrido(ocho, 0xFFFFFFFF)
	esperadoHib8 := sal8 ^ tablaCRCLookup[AlgoCRC32MPEG2][sal8&0xFF]
	if hib8 != esperadoHib8 {
		t.Fatalf("hibrido en i=7 esperado 0x%08X, obtenido 0x%08X", esperadoHib8, hib8)
	}
	if sal8 == hib8 {
		t.Fatalf("se esperaba que la mezcla en i=7 cambiara el valor (0x%08X)", hib8)
	}

	// Regla 0 -> 1 en CRC32ReflejadoConSalPos con slice vacio e init=0
	if got := CRC32ReflejadoConSalPos(nil, 0, false); got != 1 {
		t.Fatalf("esperado 1 en salpos vacio con allowZero=false, obtenido 0x%08X", got)
	}
	if got := CRC32Hibrido(nil, 0); got != 0 {
		t.Fatalf("esperado 0 en hibrido vacio con init=0, obtenido 0x%08X", got)
	}
}

func TestParseYCalcularAlgoritmosReversing(t *testing.T) {
	casos := []struct {
		nombre string
		alg    Algoritmo
	}{
		{"crc32-nozero", AlgoCRC32NoZero},
		{"crc32-salpos", AlgoCRC32SalPos},
		{"crc32-hibrido", AlgoCRC32Hibrido},
	}
	muestra := []byte("BINOLS-OP037-REVERSING-TEST")
	for _, c := range casos {
		parsed, ok := ParseAlgoritmo(c.nombre)
		if !ok || parsed != c.alg {
			t.Fatalf("ParseAlgoritmo(%q) = (%v, %v), esperado %v", c.nombre, parsed, ok, c.alg)
		}
		if c.alg.Nombre() != c.nombre {
			t.Fatalf("Nombre() = %q, esperado %q", c.alg.Nombre(), c.nombre)
		}
		if c.alg.Ancho() != 4 {
			t.Fatalf("Ancho() de %q = %d, esperado 4", c.nombre, c.alg.Ancho())
		}
		if c.alg.Calcular(muestra) == 0 {
			t.Fatalf("Calcular(%q) devolvio 0 inesperado", c.nombre)
		}
	}
}

func TestDetectarTablasCRC10Candidatas(t *testing.T) {
	initTablasCRCCandidatas()
	if len(tablasCRCCandidatas) != 10 {
		t.Fatalf("esperadas 10 tablas candidatas (5 LE + 5 BE), obtenidas %d", len(tablasCRCCandidatas))
	}

	// Buffer vacio o sin tablas: 0 hallazgos
	if res := DetectarTablasCRCBytes(bytes.Repeat([]byte{0xFF}, 4096), 0x80000); len(res) != 0 {
		t.Fatalf("esperados 0 hallazgos en relleno 0xFF, obtenidos %d", len(res))
	}

	// Inyectar las 10 tablas con padding de 64 bytes entre cada una
	var buf bytes.Buffer
	pad := bytes.Repeat([]byte{0xA5}, 64)
	base := uint64(0x9000000)
	esperadas := make([]uint64, 0, len(tablasCRCCandidatas))
	for _, cand := range tablasCRCCandidatas {
		buf.Write(pad)
		esperadas = append(esperadas, base+uint64(buf.Len()))
		buf.Write(cand.patron)
	}
	buf.Write(pad)

	img := DesdeBin(buf.Bytes(), base)
	hallazgos := DetectarTablasCRC(img)
	if len(hallazgos) != 10 {
		t.Fatalf("esperados 10 hallazgos, obtenidos %d", len(hallazgos))
	}

	leCount, beCount := 0, 0
	for i, h := range hallazgos {
		if h.Direccion != esperadas[i] {
			t.Errorf("hallazgo %d: dir=0x%X, esperada=0x%X (%s)", i, h.Direccion, esperadas[i], h.Texto())
		}
		if h.ByteSwap {
			beCount++
		} else {
			leCount++
		}
		if h.Texto() == "" {
			t.Errorf("hallazgo %d sin texto", i)
		}
	}
	if leCount != 5 || beCount != 5 {
		t.Fatalf("esperados 5 LE y 5 BE, obtenidos LE=%d BE=%d", leCount, beCount)
	}
}
