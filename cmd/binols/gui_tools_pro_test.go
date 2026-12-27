//go:build windows

package main

import (
	"testing"

	"binols"
)

func TestSmoothInterpolateYPreflight(t *testing.T) {
	// Crear mapa 4x4 UBYTE con pico aislado en [1,1] = 200 rodeado de 100
	data := make([]byte, 16)
	for i := range data {
		data[i] = 100
	}
	data[1*4+1] = 200
	addr := uint64(0)
	lo, hi := 0.0, 150.0
	ecu := &binols.Ecu{
		Nombre:       "TestPro",
		CompuMethods: map[string]binols.CompuMethod{},
		Caracteristicas: []binols.Characteristic{{
			Nombre:    "Map4x4",
			Address:   &addr,
			Format:    binols.FormatUByte,
			ByteOrder: "MSB_FIRST",
			Dims:      []int{4, 4},
			Lower:     &lo,
			Upper:     &hi,
		}},
	}
	img := &binols.MemoryImage{Segmentos: []binols.Segmento{{Inicio: 0, Bytes: append([]byte(nil), data...)}}}
	g := &guiAppState{
		ecu:         ecu,
		img:         img,
		imgOrig:     append([]byte(nil), data...),
		selCharIdx:  0,
		gridRows:    4,
		gridCols:    4,
		selRowStart: 1,
		selColStart: 1,
		selRow:      1,
		selCol:      1,
	}

	// 1. Preflight debe detectar 1 celda fuera de rango (> 150)
	if oob := g.verificarPreflightGuardado(); oob != 1 {
		t.Fatalf("preflight esperaba 1 celda OOB, got %d", oob)
	}

	// 2. Smooth sobre [1,1] debe bajar el pico 200 -> 125 ((200*4 + 100*12)/16 = 125)
	g.suavizarSeleccion()
	b, _ := g.img.Read(5, 1)
	if b[0] != 125 {
		t.Fatalf("Smooth [1,1] esperado 125, got %d", b[0])
	}
	if oob := g.verificarPreflightGuardado(); oob != 0 {
		t.Fatalf("tras Smooth, preflight esperaba 0 OOB, got %d", oob)
	}

	// 3. Undo debe restaurar exactamente 200
	g.deshacer()
	b, _ = g.img.Read(5, 1)
	if b[0] != 200 {
		t.Fatalf("Undo tras Smooth esperado 200, got %d", b[0])
	}

	// 4. Interpolate sobre fila 0: extremos 0 y 90 -> intermedios 30 y 60
	_ = g.img.Write(0, []byte{0, 250, 250, 90})
	g.selRowStart, g.selColStart = 0, 0
	g.selRow, g.selCol = 0, 3
	g.interpolarSeleccion()
	row0, _ := g.img.Read(0, 4)
	if row0[0] != 0 || row0[1] != 30 || row0[2] != 60 || row0[3] != 90 {
		t.Fatalf("Interpolate fila 0 esperado [0 30 60 90], got %v", row0)
	}
}
