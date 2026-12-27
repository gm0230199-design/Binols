//go:build windows

package main

import (
	"math"
	"testing"
)

func TestChart2DHDRasterizerAAAndDiff(t *testing.T) {
	var buf chart2DBuffer
	buf.ensure(320, 200)
	buf.clear(0x10, 0x12, 0x18)

	mod := []pt2F{{10, 150}, {100, 80}, {200, 120}, {300, 50}}
	ori := []pt2F{{10, 150}, {100, 110}, {200, 90}, {300, 50}}

	spline := catmullRomSample(mod, 8)
	if len(spline) != (len(mod)-1)*8+1 {
		t.Fatalf("spline longitud inesperada: %d", len(spline))
	}
	for i := 1; i < len(spline); i++ {
		if spline[i].x < spline[i-1].x {
			t.Fatalf("spline X no monotónico en %d: %f < %f", i, spline[i].x, spline[i-1].x)
		}
	}

	buf.fillGradientUnderCurve(spline, 199, 0x38, 0xBD, 0xF8, 0.20, 0.01)
	buf.fillDiffArea(mod, ori)
	buf.drawPolylineAA(spline, 2.2, 0x38, 0xBD, 0xF8, 1.0)
	buf.drawCircleAA(100, 80, 5.0, 0xF5, 0x9E, 0x0B, 1.0)
	buf.drawRingAA(100, 80, 6.0, 1.4, 0xFF, 0xFF, 0xFF, 1.0)

	// Verificar que el centro del nodo seleccionado tiene color ámbar brillante
	px := buf.pixels[80*buf.w+100]
	r := (px >> 16) & 0xFF
	if r < 0xD0 {
		t.Fatalf("nodo seleccionado esperado ámbar, obtenido 0x%06X", px)
	}
	// Verificar que en x=100, y=95 (entre MOD y=80 y ORI y=110) hay tinta verde (>R)
	pxDiffUp := buf.pixels[95*buf.w+100]
	gUp := (pxDiffUp >> 8) & 0xFF
	rUp := (pxDiffUp >> 16) & 0xFF
	if gUp <= rUp {
		t.Fatalf("área MOD>ORI esperada verdosa, obtenido 0x%06X", pxDiffUp)
	}
	// Verificar que en x=200, y=105 (MOD y=120 < ORI y=90) hay tinta rojiza (R>G)
	pxDiffDn := buf.pixels[105*buf.w+200]
	rDn := (pxDiffDn >> 16) & 0xFF
	gDn := (pxDiffDn >> 8) & 0xFF
	if rDn <= gDn {
		t.Fatalf("área MOD<ORI esperada rojiza, obtenido 0x%06X", pxDiffDn)
	}
}

func TestChart2DVisibleRangeZoomY(t *testing.T) {
	g := &guiAppState{selRow: 0, selCol: 1, chart2DZoomY: 2.0}
	d := &mapGridData{
		minV: 0, maxV: 100,
		raw: [][]float64{{10, 60, 90}},
	}
	mn, mx := g.chart2DVisibleRange(d)
	if math.Abs(mn-35) > 1e-6 || math.Abs(mx-85) > 1e-6 {
		t.Fatalf("zoom 2x centrado en 60 esperado [35..85], obtenido [%.2f..%.2f]", mn, mx)
	}
}
