package binols

import (
	"path/filepath"
	"testing"
)

func TestEtapa4C_BProjBookmarksAndMetadataRoundTrip(t *testing.T) {
	orig := make([]byte, 1024)
	for i := range orig {
		orig[i] = byte(i & 0xFF)
	}
	proy := NuevoProyectoBinols("ME75_Test", "ori.bin", "ori.a2l", orig, 0x800000, nil)
	proy.Metadata = ProyectoMetadata{
		Vehicle:  "VW Bora 1.8T",
		Engine:   "AUQ 180HP GAS",
		EcuType:  "Bosch ME7.5",
		HWNumber: "0261206887",
		SWNumber: "1037360646",
		Author:   "pucho",
		Notes:    "Stage 1 base",
	}
	proy.Bookmarks = []ProyectoBookmark{
		{Addr: 0x800100, Label: "LDRXN", Note: "Boost ceiling"},
		{Addr: 0x800240, Label: "KFZW", Note: "Ignition map"},
	}

	dst := filepath.Join(t.TempDir(), "test_4c.bproj")
	if err := GuardarProyectoBProj(dst, proy); err != nil {
		t.Fatalf("GuardarProyectoBProj failed: %v", err)
	}
	loaded, err := CargarProyectoBProj(dst)
	if err != nil {
		t.Fatalf("CargarProyectoBProj failed: %v", err)
	}
	if loaded.Metadata.Vehicle != "VW Bora 1.8T" || loaded.Metadata.HWNumber != "0261206887" || loaded.Metadata.Notes != "Stage 1 base" {
		t.Fatalf("metadata mismatch: %+v", loaded.Metadata)
	}
	if len(loaded.Bookmarks) != 2 || loaded.Bookmarks[0].Addr != 0x800100 || loaded.Bookmarks[1].Label != "KFZW" {
		t.Fatalf("bookmarks mismatch: %+v", loaded.Bookmarks)
	}
}

func TestEtapa4C_MetricasBinario8BitSumAndCRC32(t *testing.T) {
	orig := []byte{10, 20, 30, 40, 50, 60}
	cur := []byte{10, 25, 30, 40, 55, 60}
	m := CalcularMetricasBinario(orig, cur)
	if m.OrigSum8 != 210 || m.CurSum8 != 220 {
		t.Fatalf("expected sums 210/220, got %d/%d", m.OrigSum8, m.CurSum8)
	}
	if m.OrigCRC32 == m.CurCRC32 {
		t.Fatalf("expected different CRC32 values")
	}
	if m.DiffBytes != 2 || m.DiffBlocks != 2 {
		t.Fatalf("expected 2 diff bytes in 2 blocks, got %d in %d", m.DiffBytes, m.DiffBlocks)
	}
}

func TestEtapa4C_SmartImportSimilarityOffsetAndImmoExclusion(t *testing.T) {
	cur := make([]byte, 4096)
	for i := range cur {
		cur[i] = byte((i*7 + 13) & 0xFF)
	}
	// Insertar firma IMMO en 0x0200 y VIN válido en 0x0400
	copy(cur[0x0200:], []byte("IMMO_DATA_SECRET"))
	copy(cur[0x0400:], []byte("WVWZZZ1JZ3W123456"))

	// Candidato con 128 bytes de prefijo extra + cambios en zona IMMO (0x0210) y en mapa (0x0800..0x080F)
	cand := make([]byte, 128+len(cur))
	copy(cand[128:], cur)
	cand[128+0x0210] ^= 0xFF // cambio dentro de bloque IMMO
	for i := 0; i < 16; i++ {
		cand[128+0x0800+i] = byte(100 + i) // cambio en mapa calibrado
	}

	an := AnalizarSimilitudBinarios(cur, cand, 0)
	if an.BestOffset != 128 {
		t.Fatalf("expected best offset 128, got %d", an.BestOffset)
	}
	if an.SimilarityPct < 99.0 {
		t.Fatalf("expected >99%% similarity, got %.2f%%", an.SimilarityPct)
	}
	if len(an.ImmoZones) < 2 {
		t.Fatalf("expected >=2 protected IMMO/VIN zones, got %+v", an.ImmoZones)
	}

	addrImmo := uint64(0x0210)
	addrMap := uint64(0x0800)
	ecu := &Ecu{
		Caracteristicas: []Characteristic{
			{Nombre: "IMMO_MAP", Address: &addrImmo, Format: FormatUByte, Dims: []int{1, 4}},
			{Nombre: "BOOST_MAP", Address: &addrMap, Format: FormatUByte, Dims: []int{4, 4}},
		},
	}

	deltas, mapsCopied, bytesCopied, skippedImmo := CalcularTransferenciaMapasSimilares(cur, cand, 0, ecu, an.BestOffset, true, an.ImmoZones)
	if mapsCopied != 1 || bytesCopied != 16 || skippedImmo == 0 || len(deltas) != 1 {
		t.Fatalf("unexpected transfer result: maps=%d bytes=%d skippedImmo=%d deltas=%d", mapsCopied, bytesCopied, skippedImmo, len(deltas))
	}
	if deltas[0].Addr != 0x0800 {
		t.Fatalf("expected delta at 0x0800, got 0x%X", deltas[0].Addr)
	}
}
