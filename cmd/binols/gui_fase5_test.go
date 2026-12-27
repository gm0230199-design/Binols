//go:build windows

package main

import (
	"testing"

	"binols"
)

func TestFase5I18nAll36LanguagesComplete(t *testing.T) {
	keys := []string{
		"m_datalog_viewer", "m_cell_trace", "dl_dlg_title", "dl_open_1", "dl_open_2",
		"dl_demo", "dl_play", "dl_pause", "dl_zoom_in", "dl_zoom_out", "dl_reset",
		"dl_trace_on", "dl_trace_off", "dl_save_dyno", "dl_absorb_nn", "dl_sidecars",
		"dl_no_log", "dl_channels_hdr", "dl_chart_hint", "dl_pulls_hdr", "dl_no_pulls",
		"dl_neural_hdr", "dl_risk_clean", "dl_err_parse", "dl_dyno_saved",
		"dl_no_sidecars", "dl_sidecar_loaded",
	}
	for _, lang := range supportedLangs {
		tbl, ok := i18nTable[lang.Code]
		if !ok {
			t.Fatalf("missing i18n table for %s", lang.Code)
		}
		for _, k := range keys {
			if v, ok := tbl[k]; !ok || v == "" {
				t.Fatalf("missing Fase 5 i18n key %q for language %q", k, lang.Code)
			}
		}
	}
}

func TestFase5CommandPaletteAndLiveTraceOverlayHook(t *testing.T) {
	g := &guiAppState{}
	cmds := g.construirCatalogoPaletaComandos()
	want := map[uintptr]bool{
		idMenuDatalogViewer:   false,
		idMenuCellTraceToggle: false,
	}
	for _, c := range cmds {
		if _, ok := want[c.MenuID]; ok {
			want[c.MenuID] = true
		}
	}
	for id, found := range want {
		if !found {
			t.Fatalf("Fase 5 command ID %d missing from Command Palette", id)
		}
	}

	// Verificar hook de Live Cell Tracing sobre mapGridData + absorción neuronal
	g.cargarDemoDatalogs()
	if g.datalogPrimary == nil || g.datalogCompare == nil || !g.datalogTraceOn {
		t.Fatal("cargarDemoDatalogs did not initialize primary, compare, and trace state")
	}
	if g.datalogLastNeural.SamplesAbsorbed == 0 {
		t.Fatalf("expected automatic neural absorption on demo datalog load, got %+v", g.datalogLastNeural)
	}

	d := &mapGridData{
		filas:      8,
		cols:       8,
		axisX:      []float64{1500, 2200, 3000, 3800, 4600, 5400, 6000, 6800},
		axisY:      []float64{30, 55, 80, 105, 130, 155, 175, 195},
		axisXLabel: "RPM",
		axisYLabel: "Load",
	}
	ov := g.obtenerOverlayCellTracing(d)
	if ov == nil || !ov.HasActive || ov.VisitedCells == 0 {
		t.Fatalf("obtenerOverlayCellTracing failed: %+v", ov)
	}
	if ov.XChannel != binols.ChanRPM {
		t.Fatalf("expected XChannel RPM, got %s", ov.XChannel)
	}
}
