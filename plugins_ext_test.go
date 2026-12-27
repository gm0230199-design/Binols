package binols

import (
	"encoding/binary"
	"hash/crc32"
	"os"
	"path/filepath"
	"testing"
)

func TestEvaluarPluginChecksumJSON(t *testing.T) {
	raw := make([]byte, 128)
	for i := 0; i < 64; i++ {
		raw[i] = byte(i + 1)
	}
	// Guardar CRC32 LE de [0..64) en offset 64
	crc := crc32.ChecksumIEEE(raw[0:64])
	binary.LittleEndian.PutUint32(raw[64:68], crc)
	// Guardar sum8 de [0..64) en offset 68 (incorrecto a propósito +1)
	var sum uint32
	for _, b := range raw[0:64] {
		sum += uint32(b)
	}
	raw[68] = byte((sum + 1) & 0xFF)

	pjson := `{
  "nombre": "TestPluginECU",
  "reglas": [
    {"nombre": "Bloque_CRC32", "inicio": 0, "fin": 64, "offset_cs": 64, "algoritmo": "crc32_le"},
    {"nombre": "Bloque_SUM8",  "inicio": 0, "fin": 64, "offset_cs": 68, "algoritmo": "sum8"}
  ]
}`
	p := filepath.Join(t.TempDir(), "ecu_test.json")
	if err := os.WriteFile(p, []byte(pjson), 0644); err != nil {
		t.Fatal(err)
	}

	img := &MemoryImage{Segmentos: []Segmento{{Inicio: 0, Bytes: raw}}}
	res, err := EvaluarPluginChecksumJSON(p, img)
	if err != nil {
		t.Fatalf("EvaluarPluginChecksumJSON falló: %v", err)
	}
	if len(res) != 2 {
		t.Fatalf("esperados 2 resultados, got %d", len(res))
	}
	if !res[0].OK {
		t.Errorf("Bloque_CRC32 debería ser OK: %+v", res[0])
	}
	if res[1].OK {
		t.Errorf("Bloque_SUM8 debería fallar (mismatch intencional): %+v", res[1])
	}
}
