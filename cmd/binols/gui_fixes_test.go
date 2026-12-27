//go:build windows

package main

import (
	"encoding/binary"
	"testing"

	"binols"
)

func TestClasificarArgsInicioGUIOrdenFlexible(t *testing.T) {
	casos := []struct {
		arg1, arg2     string
		wantDef, wantB string
	}{
		{"proyecto.a2l", "ori.bin", "proyecto.a2l", "ori.bin"},
		{"ori.bin", "proyecto.a2l", "proyecto.a2l", "ori.bin"},
		{"ori.bin", "mapa.xdf", "mapa.xdf", "ori.bin"},
		{"ori.hex", "pack.kp", "pack.kp", "ori.hex"},
		{"ori.bin", "", "", "ori.bin"},
		{"proyecto.a2l", "", "proyecto.a2l", ""},
		{"archivo.ols", "", "archivo.ols", ""},
		{"paquete.zip", "", "paquete.zip", ""},
	}
	for _, tc := range casos {
		gotDef, gotBin := clasificarArgsInicioGUI(tc.arg1, tc.arg2)
		if gotDef != tc.wantDef || gotBin != tc.wantB {
			t.Errorf("clasificarArgsInicioGUI(%q, %q) = (%q, %q), esperado (%q, %q)",
				tc.arg1, tc.arg2, gotDef, gotBin, tc.wantDef, tc.wantB)
		}
	}
}

func TestViewTransposeCoherenteEnTodasLasVistas(t *testing.T) {
	raw := make([]byte, 0x100)
	// Mapa 2x3 UWORD LE en 0x20:
	// fila 0: [10, 20, 30]
	// fila 1: [40, 50, 60]
	vals := []uint16{10, 20, 30, 40, 50, 60}
	for i, v := range vals {
		binary.LittleEndian.PutUint16(raw[0x20+i*2:], v)
	}
	addr := uint64(0x20)
	ecu := &binols.Ecu{
		Caracteristicas: []binols.Characteristic{
			{
				Nombre:    "MAP_2x3",
				Address:   &addr,
				Format:    binols.FormatUWord,
				ByteOrder: "MSB_FIRST",
				Dims:      []int{2, 3},
				AxisX:     []float64{1000, 2000, 3000},
				AxisY:     []float64{20, 80},
			},
		},
	}
	img := binols.DesdeBin(raw, 0)
	for _, tab := range []int{0, 1, 2} {
		g := &guiAppState{ecu: ecu, img: img, selCharIdx: 0, tabActiva: tab, viewTranspose: true}
		d := g.cargarDatosMapaActual()
		if !d.valido || d.filas != 3 || d.cols != 2 {
			t.Fatalf("tab=%d transpuesto esperaba 3x2, got %dx%d (valido=%v)", tab, d.filas, d.cols, d.valido)
		}
		// Celda transpuesta [r=2, c=1] corresponde a original [r=1, c=2] = 60 @ 0x20 + 5*2 = 0x2A
		if d.raw[2][1] != 60 {
			t.Fatalf("tab=%d d.raw[2][1] esperado 60, got %.0f", tab, d.raw[2][1])
		}
		offCell, _, ok := g.offsetCeldaEn(2, 1)
		if !ok || offCell != 0x2A {
			t.Fatalf("tab=%d offsetCeldaEn(2,1) esperado 0x2A, got 0x%X (ok=%v)", tab, offCell, ok)
		}
	}
}
