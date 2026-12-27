//go:build windows

package main

import (
	"path/filepath"
	"testing"
)

func rectsOverlapDock(ax, ay, aw, ah, bx, by, bw, bh int) bool {
	if aw <= 0 || ah <= 0 || bw <= 0 || bh <= 0 {
		return false
	}
	return ax < bx+bw && ax+aw > bx && ay < by+bh && ay+ah > by
}

func TestComputeWorkspaceDockRectsZeroOverlaps(t *testing.T) {
	expZones := []DockZone{DockLeft, DockRight}
	diffZones := []DockZone{DockRight, DockLeft, DockBottom}
	for _, ez := range expZones {
		for _, dz := range diffZones {
			r := computeWorkspaceDockRects(1440, 128, 720, 8, 6, ez, 290, false, dz, true, 216)
			if r.expW <= 0 || r.mainW < 220 || r.diffW <= 0 || r.diffH <= 0 {
				t.Fatalf("geometria invalida ez=%d dz=%d: %+v", ez, dz, r)
			}
			if rectsOverlapDock(r.expX, r.expY, r.expW, r.expH, r.mainX, r.mainY, r.mainW, r.mainH) {
				t.Fatalf("solapamiento explorer vs main ez=%d dz=%d: %+v", ez, dz, r)
			}
			if rectsOverlapDock(r.expX, r.expY, r.expW, r.expH, r.diffX, r.diffY, r.diffW, r.diffH) {
				t.Fatalf("solapamiento explorer vs diff ez=%d dz=%d: %+v", ez, dz, r)
			}
			if rectsOverlapDock(r.mainX, r.mainY, r.mainW, r.mainH, r.diffX, r.diffY, r.diffW, r.diffH) {
				t.Fatalf("solapamiento main vs diff ez=%d dz=%d: %+v", ez, dz, r)
			}
			if r.expX < 8 || r.expX+r.expW > 1440-8 || r.mainX < 8 || r.mainX+r.mainW > 1440-8 || r.diffX < 8 || r.diffX+r.diffW > 1440-8 {
				t.Fatalf("desborde horizontal ez=%d dz=%d: %+v", ez, dz, r)
			}
			if r.mainY+r.mainH > 128+720 || r.diffY+r.diffH > 128+720 {
				t.Fatalf("desborde vertical ez=%d dz=%d: %+v", ez, dz, r)
			}
		}
	}
}

func TestDockHitTestAndPerspectiveRoundTrip(t *testing.T) {
	if z := dockHitTestZone(1400, 800, 120, 200, 300, DockPanelExplorer); z != DockLeft {
		t.Fatalf("esperaba DockLeft, recibido %v", z)
	}
	if z := dockHitTestZone(1400, 800, 120, 1100, 300, DockPanelExplorer); z != DockRight {
		t.Fatalf("esperaba DockRight, recibido %v", z)
	}
	if z := dockHitTestZone(1400, 800, 120, 700, 720, DockPanelDiff); z != DockBottom {
		t.Fatalf("esperaba DockBottom, recibido %v", z)
	}
	if z := dockHitTestZone(1400, 800, 120, 180, 300, DockPanelDiff); z != DockLeft {
		t.Fatalf("esperaba DockLeft para Diff, recibido %v", z)
	}
	if z := dockHitTestZone(1400, 800, 120, 1500, 300, DockPanelDiff); z != DockFloat {
		t.Fatalf("esperaba DockFloat al salir de ventana, recibido %v", z)
	}

	tmp := filepath.Join(t.TempDir(), "perspectives.json")
	g := &guiAppState{
		explorerDock:     DockRight,
		diffDock:         DockBottom,
		leftPanelW:       312,
		diffBottomH:      230,
		diffPanelVisible: true,
	}
	if err := guardarPerspectivaActual(g, tmp); err != nil {
		t.Fatalf("guardarPerspectivaActual: %v", err)
	}
	p, err := cargarPerspectivaGuardada(tmp)
	if err != nil {
		t.Fatalf("cargarPerspectivaGuardada: %v", err)
	}
	if DockZone(p.ExplorerDock) != DockRight || DockZone(p.DiffDock) != DockBottom || p.LeftPanelW != 312 || p.DiffBottomH != 230 || !p.DiffVisible {
		t.Fatalf("perspectiva restaurada no coincide: %+v", p)
	}
}
