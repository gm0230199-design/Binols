package binols

import "testing"

func TestCRCExtensionVectores(t *testing.T) {
	vector := []byte("123456789")
	casos := []struct {
		nombre   string
		esperado uint64
		ancho    int
	}{
		{"crc-16-en-13757", 0xC2B7, 2},
		{"crc-24-flexray-a", 0x7979BD, 3},
		{"crc-24-flexray-b", 0x1F23B8, 3},
		{"crc-32c", 0xE3069283, 4},
		{"crc-16-arc", 0xBB3D, 2},
		// Existentes que no deben divergir de la referencia Rust:
		{"crc8", 0xF4, 1},
		{"crc-8", 0xF4, 1},
		{"crc16", 0x29B1, 2},
		{"crc16-ccitt", 0x29B1, 2},
		{"crc16-modbus", 0x4B37, 2},
		{"crc16-genibus", 0x906E, 2},
		{"crc32", 0xCBF43926, 4},
	}

	for _, c := range casos {
		alg, ok := ParseAlgoritmo(c.nombre)
		if !ok {
			t.Fatalf("ParseAlgoritmo(%q) fallo", c.nombre)
		}
		if alg.Ancho() != c.ancho {
			t.Errorf("%s: ancho=%d, esperado=%d", c.nombre, alg.Ancho(), c.ancho)
		}
		got := alg.Calcular(vector)
		if got != c.esperado {
			t.Errorf("%s sobre %q = 0x%X, esperado 0x%X", c.nombre, string(vector), got, c.esperado)
		}
	}

	// Verificar que crc16 sigue siendo CCITT (no ARC)
	if alg, ok := ParseAlgoritmo("crc16"); !ok || alg != AlgoCRC16CCITT {
		t.Fatalf("crc16 debe mapear a AlgoCRC16CCITT, obtenido %v (%v)", alg, ok)
	}
	if _, ok := ParseAlgoritmo("crc-16"); ok {
		t.Fatalf("crc-16 no debe colisionar ni existir como alias de ARC")
	}

	// Verificar que checksum-scan NO incluye las 5 variantes nuevas
	lim := LimitesDefecto(0, 64)
	prohibidos := map[Algoritmo]bool{
		AlgoCRC16En13757:  true,
		AlgoCRC24FlexRayA: true,
		AlgoCRC24FlexRayB: true,
		AlgoCRC32C:        true,
		AlgoCRC16Arc:      true,
	}
	for _, a := range lim.Algoritmos {
		if prohibidos[a] {
			t.Fatalf("checksum-scan no debe incluir %s", a.Nombre())
		}
	}
}
