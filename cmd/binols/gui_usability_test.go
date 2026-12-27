//go:build windows

package main

import (
	"testing"

	"binols"
)

func TestUsabilityDeltaSelectAllAndPlugins(t *testing.T) {
	raw := make([]byte, 256)
	for i := range raw {
		raw[i] = byte(10 + (i % 40))
	}
	img := &binols.MemoryImage{
		Segmentos: []binols.Segmento{{Inicio: 0, Bytes: append([]byte(nil), raw...)}},
	}
	addr := uint64(0x20)
	ecu := &binols.Ecu{
		Nombre: "TEST_ECU",
		Caracteristicas: []binols.Characteristic{
			{
				Nombre:    "TestMap_4x4",
				Address:   &addr,
				Dims:    []int{4, 4},
				Format:  binols.FormatUByte,
			},
		},
	}

	g := &guiAppState{
		ecu:        ecu,
		img:        img,
		imgOrig:    append([]byte(nil), raw...),
		selCharIdx: 0,
		tabActiva:  0,
	}

	// 1. Select All (Ctrl+A)
	g.seleccionarTodoMapaGUI()
	if g.selRowStart != 0 || g.selColStart != 0 || g.selRow != 3 || g.selCol != 3 {
		t.Fatalf("Ctrl+A falló: esperado [0,0..3,3], obtenido [%d,%d..%d,%d]", g.selRowStart, g.selColStart, g.selRow, g.selCol)
	}

	// 2. Delta +5 en todo el bloque 4x4 (16 celdas)
	before, _ := g.img.Read(0x20, 16)
	g.aplicarDeltaEntero(5)
	after, _ := g.img.Read(0x20, 16)
	for i := 0; i < 16; i++ {
		if after[i] != before[i]+5 {
			t.Fatalf("celda %d: esperado %d, obtenido %d", i, before[i]+5, after[i])
		}
	}
	if len(g.undoStack) != 1 {
		t.Fatalf("esperado 1 entrada en undoStack, obtenido %d", len(g.undoStack))
	}

	// 3. Delta -2 en Hexdump
	g.tabActiva = 3
	g.hexSelValid = true
	g.hexSelStart = 0x10
	g.hexSelEnd = 0x13
	hBefore, _ := g.img.Read(0x10, 4)
	g.aplicarDeltaEntero(-2)
	hAfter, _ := g.img.Read(0x10, 4)
	for i := 0; i < 4; i++ {
		if hAfter[i] != hBefore[i]-2 {
			t.Fatalf("hex byte %d: esperado %d, obtenido %d", i, hBefore[i]-2, hAfter[i])
		}
	}

	// 4. Catálogo de plugins ECU / Checksum
	g.mostrarInfoPluginsGUI()
	if g.dash.infoTitulo == "" || len(g.dash.infoLineas) < 10 {
		t.Fatalf("mostrarInfoPluginsGUI no pobló el catálogo: titulo=%q lineas=%d", g.dash.infoTitulo, len(g.dash.infoLineas))
	}
}
