//go:build windows

package main

import (
	"bytes"
	"encoding/binary"
	"strings"
	"testing"

	"binols"
)

func TestBin2DNavegacionYTooltip(t *testing.T) {
	ori := bytes.Repeat([]byte{0x10, 0x00}, 512) // 1024 bytes (512 u16 = 16)
	mod := append([]byte(nil), ori...)
	// Cambio en offset 0x200 (u16 = 0x1234 = 4660)
	binary.LittleEndian.PutUint16(mod[0x200:], 0x1234)

	addrMap := uint64(0x80100)
	g := &guiAppState{
		img:          binols.DesdeBin(mod, 0x80000),
		imgOrig:      ori,
		viewBits:     16,
		bin2DSamples: 128,
		ecu: &binols.Ecu{
			Caracteristicas: []binols.Characteristic{
				{Nombre: "NMAX_LimitadorRPM_Normal", Address: &addrMap, Dims: []int{8, 8}, Format: binols.FormatUWord},
			},
		},
	}

	// 1. Tooltip con diff ORI y formato hex+dec
	l1, l2 := g.bin2DFormatearTooltip(0x80200, 4660, mod[0x200:0x202], []float64{16}, 0)
	if !strings.Contains(l1, "0x080200") || !strings.Contains(l1, "4660") || !strings.Contains(l1, "0x1234") {
		t.Fatalf("l1 inesperado: %q", l1)
	}
	if !strings.Contains(l2, "ORI:16") || !strings.Contains(l2, "+4644") {
		t.Fatalf("l2 diff inesperado: %q", l2)
	}

	// 2. Salto a mapa (N) y detección de mapa en dirección
	if !g.bin2DSaltarMapa(1) {
		t.Fatal("bin2DSaltarMapa(1) devolvió false")
	}
	if !g.bin2DInspectValid || g.bin2DInspectAddr != 0x80100 {
		t.Fatalf("inspector tras saltar a mapa = (%v, 0x%X), esperado (true, 0x80100)", g.bin2DInspectValid, g.bin2DInspectAddr)
	}
	if mp, ok := g.bin2DMapaEnDir(0x80100); !ok || !strings.Contains(mp, "NMAX_LimitadorRPM_Normal") {
		t.Fatalf("bin2DMapaEnDir inesperado: (%q, %v)", mp, ok)
	}

	// 3. Salto a diferencia ORI vs MOD (Shift+N)
	if !g.bin2DSaltarDiff(1) {
		t.Fatal("bin2DSaltarDiff(1) devolvió false")
	}
	if g.bin2DInspectAddr != 0x80200 {
		t.Fatalf("bin2DSaltarDiff(1) aterrizó en 0x%X, esperado 0x80200", g.bin2DInspectAddr)
	}

	// 4. Atajos: AutoY (A), Zoom (+/-), Home/End
	g.manejarTeclaBin2D('A', false)
	if !g.bin2DAutoScale {
		t.Fatal("tecla A no activó bin2DAutoScale")
	}
	g.manejarTeclaBin2D(0xBB, false) // +
	if g.bin2DSamples != 64 {
		t.Fatalf("zoom + esperado 64, got %d", g.bin2DSamples)
	}
	g.manejarTeclaBin2D(0xBD, false) // -
	if g.bin2DSamples != 128 {
		t.Fatalf("zoom - esperado 128, got %d", g.bin2DSamples)
	}
	g.manejarTeclaBin2D(0x23, false) // End
	if g.bin2DOff == 0 {
		t.Fatal("tecla End no desplazó al final")
	}
	g.manejarTeclaBin2D(0x24, false) // Home
	if g.bin2DOff != 0 {
		t.Fatalf("tecla Home esperado off=0, got %d", g.bin2DOff)
	}
}


func TestWorkshopBg3D(t *testing.T) {
	bg := rgbColor{0x12, 0x16, 0x20}
	fb := getWorkshopBg3D(320, 200, bg)
	if len(fb) != 320*200 {
		t.Fatalf("esperados %d pixeles, obtenidos %d", 320*200, len(fb))
	}
	// Verificar que no es un color plano y que las luces altas están atenuadas (<200)
	first := fb[0]
	var varied bool
	var maxChan uint8
	for _, px := range fb {
		if px != first {
			varied = true
		}
		b := uint8(px & 0xFF)
		g := uint8((px >> 8) & 0xFF)
		r := uint8((px >> 16) & 0xFF)
		if r > maxChan {
			maxChan = r
		}
		if g > maxChan {
			maxChan = g
		}
		if b > maxChan {
			maxChan = b
		}
	}
	if !varied {
		t.Fatal("el fondo del taller 3D resultó plano")
	}
	if maxChan > 180 {
		t.Fatalf("el fondo del taller 3D es demasiado brillante (maxChan=%d), podría competir con la gráfica 3D", maxChan)
	}
	// Segunda llamada con mismos parámetros debe devolver la caché
	fb2 := getWorkshopBg3D(320, 200, bg)
	if len(fb2) != len(fb) || &fb2[0] != &fb[0] {
		t.Fatal("getWorkshopBg3D no reutilizó el buffer cacheado")
	}
}

func TestBin2DCoordinateExactAlignment(t *testing.T) {
	raw := make([]byte, 0x20000)
	g := &guiAppState{
		img:          binols.DesdeBin(raw, 0),
		viewBits:     8,
		bin2DSamples: 256,
		bin2DOff:     0x013540,
	}
	padL := int32(16)
	pw := int32(900)
	// Verificar que todo índice i=0..255 proyecta a x y revierte EXACTAMENTE al mismo offset (0 px deriva)
	for _, i := range []int{0, 1, 64, 159, 160, 161, 254, 255} {
		expectedAddr := uint64(0x013540 + i)
		x := padL + int32(float64(pw-1)*float64(i)/255.0+0.5)
		got := g.bin2DAddrFromX(x, padL, pw)
		if got != expectedAddr {
			t.Fatalf("índice %d (x=%d): esperado 0x%06X, obtenido 0x%06X", i, x, expectedAddr, got)
		}
	}
}
