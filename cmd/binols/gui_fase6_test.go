//go:build windows

package main

import (
	"strings"
	"testing"

	"binols"
)

func TestFase6I18nAll36LanguagesComplete(t *testing.T) {
	keys := []string{
		"m_consensus_hub", "m_damos_tr_1c", "m_damos_mode", "m_ai_tools",
		"con_dlg_title", "con_scan_dir", "con_demo", "con_mine", "con_apply",
		"con_train_nn", "con_cluster_all", "con_mined_fmt", "con_min_lbl",
		"con_twins_hdr", "con_maps_hdr", "con_neural_hdr", "con_neural_idle",
		"con_scan_done", "con_none_eligible", "con_applied_fmt",
		"ait_dlg_title", "ait_cat_cycle", "ait_cat_all", "ait_run_tool",
		"ait_pol_ask", "ait_pol_plan", "ait_pol_snap", "ait_damos_1c",
		"ait_list_hdr", "ait_out_hdr",
		"damos_no_ecu", "damos_done_fmt", "damos_mode_id", "damos_mode_tr",
		"damos_mode_both", "damos_mode_fmt",
	}
	for _, lang := range supportedLangs {
		tbl, ok := i18nTable[lang.Code]
		if !ok {
			t.Fatalf("missing i18n table for %s", lang.Code)
		}
		for _, k := range keys {
			if v, ok := tbl[k]; !ok || v == "" {
				t.Fatalf("missing Fase 6 i18n key %q for language %q", k, lang.Code)
			}
		}
	}
}

func TestFase6CommandPaletteDAMOSToggleAndAIToolsEnv(t *testing.T) {
	g := &guiAppState{}
	cmds := g.construirCatalogoPaletaComandos()
	want := map[uintptr]bool{
		idMenuConsensusHub:     false,
		idMenuTranslateDAMOS:   false,
		idMenuDAMOSDisplayMode: false,
		idMenuAIToolsCatalog:   false,
	}
	for _, c := range cmds {
		if _, ok := want[c.MenuID]; ok {
			want[c.MenuID] = true
		}
	}
	for id, found := range want {
		if !found {
			t.Fatalf("Fase 6 command ID %d missing from Command Palette", id)
		}
	}

	// Verificar traductor DAMOS 1-Clic + modo explorador
	addr := uint64(0x1000)
	g.ecu = &binols.Ecu{
		Nombre: "TestMED17",
		Caracteristicas: []binols.Characteristic{
			{Nombre: "KFMIOP", Address: &addr, Format: binols.FormatUWord, Dims: []int{8, 8}},
		},
	}
	g.traducirDAMOS1Clic()
	lbl := g.nombreMapaExplorador(&g.ecu.Caracteristicas[0])
	if !strings.Contains(lbl, "KFMIOP") || !strings.Contains(lbl, "—") {
		t.Fatalf("expected Both display label after 1-Click translate, got %q", lbl)
	}

	// Verificar entorno 56 tools desde GUI
	env := g.buildAIToolEnv()
	res := binols.ExecuteAITool("damos_translate_symbol", map[string]string{"symbol": "LDRXN"}, env)
	if !res.OK {
		t.Fatalf("GUI buildAIToolEnv tool execution failed: %+v", res)
	}
}
