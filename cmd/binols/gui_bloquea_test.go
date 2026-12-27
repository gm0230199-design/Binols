//go:build windows

package main

import (
	"testing"

	"binols"
)

func TestBloqueARecentMapsZoomYBin2DZoom(t *testing.T) {
	g := &guiAppState{
		ecu: &binols.Ecu{
			Caracteristicas: make([]binols.Characteristic, 10),
		},
	}
	for _, idx := range []int{0, 1, 2, 3, 4, 5, 6, 2} {
		g.registrarMapaReciente(idx)
	}
	if len(g.recentMapIdxs) != 6 {
		t.Fatalf("esperados 6 mapas recientes, obt=%d", len(g.recentMapIdxs))
	}
	if g.recentMapIdxs[0] != 2 || g.recentMapIdxs[1] != 6 {
		t.Fatalf("orden MRU incorrecto: %v", g.recentMapIdxs)
	}

	g.bin2DZoomTrackX1 = 100
	g.bin2DZoomTrackX2 = 300
	g.bin2DZoomDesdeX(100)
	if g.bin2DSamples != 1024 {
		t.Fatalf("extremo izq zoom=%d, esperado 1024", g.bin2DSamples)
	}
	g.bin2DZoomDesdeX(300)
	if g.bin2DSamples != 32 {
		t.Fatalf("extremo der zoom=%d, esperado 32", g.bin2DSamples)
	}

	g.listZoomDelta = -2
	if h := g.listRowHeightPx(); h != 22 {
		t.Fatalf("altura minima fila=%d, esperado 22", h)
	}
	g.listZoomDelta = 4
	if h := g.listRowHeightPx(); h != 34 {
		t.Fatalf("altura maxima fila=%d, esperado 34", h)
	}
}
