//go:build windows

package main

import (
	"testing"

	"binols"
)

func TestKPAutoOffsetAndRomOverviewRange(t *testing.T) {
	rom := make([]byte, 0x10000)
	// Rellenar datos reales en [0x2000..0x2200]
	for i := 0x2000; i < 0x2200; i++ {
		rom[i] = byte((i * 17) & 0xFF)
	}
	// Map Pack cuyos mapas apuntan a 0x12000 (desbordando 64 KiB por +0x10000)
	a1 := uint64(0x12000)
	items := []kpImportCandidate{
		{
			Char:     binols.Characteristic{Nombre: "KFZW_1", Address: &a1, Dims: []int{16, 16}, Format: binols.FormatUWord},
			BaseAddr: a1,
			Selected: true,
			HasAddr:  true,
			Kind:     2,
			ByteLen:  512,
		},
	}

	dlg := &kpImportDialogState{
		items:   items,
		romBase: 0,
		romSize: uint64(len(rom)),
	}
	if dlg.isInROMRange(items[0]) {
		t.Fatalf("mapa @ 0x12000 debería marcarse fuera de rango ROM (rojo) antes de Auto-offset")
	}
	autoOff := estimarAutoOffsetKP(items, rom, 0)
	if autoOff >= 0 {
		t.Fatalf("se esperaba autoOff negativo para corregir desborde 0x12000 -> [0..0x10000), obtenido %d", autoOff)
	}
}

func TestRxPatchExternalSchemaParse(t *testing.T) {
	rx := []byte(`{
		"name": "External Stage1 RxPatch",
		"changes": [
			{"address": "0x0100", "before": "1020", "after": "3040"}
		]
	}`)
	list, err := binols.ParsearParchesPortables(rx)
	if err != nil || len(list) != 1 || len(list[0].BinaryChunks) != 1 {
		t.Fatalf("ParsearParchesPortables(.rxpatch) falló: err=%v list=%+v", err, list)
	}
	if list[0].BinaryChunks[0].Addr != 0x100 || list[0].BinaryChunks[0].AfterHex != "3040" {
		t.Fatalf("chunk .rxpatch inesperado: %+v", list[0].BinaryChunks[0])
	}
}
