//go:build windows

package main

import (
	"testing"
)

func TestFase3I18nAndCommandPaletteEntries(t *testing.T) {
	fase3Keys := []string{
		"tb_dtc", "tb_modules",
		"m_dtc_manager", "dtc_dlg_title", "dtc_search_lbl", "dtc_btn_rescan",
		"dtc_btn_toggle", "dtc_btn_alloff", "dtc_btn_restore", "dtc_btn_export",
		"dtc_grp_all", "dtc_grp_egr", "dtc_grp_dpf", "dtc_grp_scr", "dtc_grp_cat",
		"dtc_grp_swirl", "dtc_grp_tva", "dtc_grp_maf", "dtc_grp_sapevap", "dtc_grp_immo",
		"m_recipes_hub", "rec_dlg_title", "rec_egr", "rec_dpf", "rec_scr",
		"rec_decat", "rec_swirl", "rec_tva", "rec_sap", "rec_evap", "rec_maf",
		"rec_hotstart", "rec_vmax", "rec_nmax", "rec_hardcut", "rec_pops",
		"rec_trqmon", "rec_startstop", "rec_immo_obd",
		"rec_btn_scanall", "rec_btn_inspect", "rec_mod_hdr", "rec_3layer_badge",
		"m_ecu_suite", "ecu_suite_title", "ecu_tab_obd", "ecu_tab_bcm", "ecu_tab_byo",
	}
	for _, lang := range supportedLangs {
		m, ok := i18nTable[lang.Code]
		if !ok {
			t.Fatalf("missing translation table for %s", lang.Code)
		}
		for _, k := range fase3Keys {
			if m[k] == "" {
				t.Fatalf("missing Fase 3 key %q in lang %s", k, lang.Code)
			}
		}
	}

	g := &guiAppState{}
	cat := g.construirCatalogoPaletaComandos()
	wantIDs := map[uintptr]bool{
		idMenuDTCManager: false,
		idMenuRecipesHub: false,
		idMenuECUSuite:   false,
	}
	for _, it := range cat {
		if _, ok := wantIDs[it.MenuID]; ok {
			wantIDs[it.MenuID] = true
		}
	}
	for id, found := range wantIDs {
		if !found {
			t.Fatalf("Command Palette missing Fase 3 menu ID %d", id)
		}
	}
}
