//go:build windows

package main

import (
	"math"
	"path/filepath"
	"testing"
)

func TestFase4I18nPaletteBulkExprAndPerspective(t *testing.T) {
	keys := []string{
		"m_twin_maps", "twin_dlg_title", "m_slice_3d", "sl3_dlg_title",
		"m_float_view", "flt_dlg_title", "m_slider_edit", "sld_dlg_title",
		"m_bulk_edit", "blk_dlg_title", "m_value_search", "vs_dlg_title", "m_row_bar",
	}
	for _, lang := range supportedLangs {
		m, ok := i18nTable[lang.Code]
		if !ok {
			t.Fatalf("missing lang %s", lang.Code)
		}
		for _, k := range keys {
			if m[k] == "" {
				t.Fatalf("missing Fase 4 key %q in lang %s", k, lang.Code)
			}
		}
	}

	// Bulk expression evaluator
	if v, ok := evaluarExpresionBulk(100, "+10%"); !ok || math.Abs(v-110) > 1e-6 {
		t.Fatalf("+10%% failed: v=%v ok=%v", v, ok)
	}
	if v, ok := evaluarExpresionBulk(100, "-25"); !ok || math.Abs(v-75) > 1e-6 {
		t.Fatalf("-25 failed: v=%v ok=%v", v, ok)
	}
	if v, ok := evaluarExpresionBulk(100, "=300"); !ok || math.Abs(v-300) > 1e-6 {
		t.Fatalf("=300 failed: v=%v ok=%v", v, ok)
	}

	// Command Palette wiring
	g := &guiAppState{}
	cat := g.construirCatalogoPaletaComandos()
	want := map[uintptr]bool{
		idMenuTwinMaps:    false,
		idMenuSlice3D:     false,
		idMenuFloatView:   false,
		idMenuSliderEdit:  false,
		idMenuBulkEdit:    false,
		idMenuValueSearch: false,
		idMenuRowBar:      false,
	}
	for _, it := range cat {
		if _, ok := want[it.MenuID]; ok {
			want[it.MenuID] = true
		}
	}
	for id, ok := range want {
		if !ok {
			t.Fatalf("Command Palette missing Fase 4 ID %d", id)
		}
	}

	// Perspective JSON round-trip
	pPath := filepath.Join(t.TempDir(), "perspectives.json")
	if err := guardarPerspectivaActual(g, pPath); err != nil {
		t.Fatalf("guardarPerspectivaActual failed: %v", err)
	}
	loaded, err := cargarPerspectivaGuardada(pPath)
	if err != nil || loaded.Name != "Default" {
		t.Fatalf("cargarPerspectivaGuardada failed: loaded=%+v err=%v", loaded, err)
	}
}
