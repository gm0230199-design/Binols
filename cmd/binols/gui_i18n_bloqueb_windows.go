//go:build windows

// Full 36-language i18n keys for Bloque B (Multi-Project Workspace Tabs in a Single Window
// & Granular Per-View Theme Color Editor).
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package main

func init() {
	baseEn := map[string]string{
		// Multi-Project Workspace Tabs
		"ws_tab_empty":       "Project 1",
		"ws_tab_num":         "Project %d",
		"ws_tab_switched":    "Active tab: %s",
		"ws_tab_limit":       "Maximum of %d simultaneously open tabs reached.",
		"ws_close_dirty":     "Tab '%s' has unsaved changes.\nClose anyway without saving?",
		"ws_exit_dirty_tabs": "Tab '%s' has unsaved changes.\nExit anyway discarding changes?",
		"ws_new_tab":         "New project tab",
		"ws_close_tab":       "Close current tab",
		"ws_next_tab":        "Next project tab",

		// Granular Per-View Color Editor
		"te_tab_general":     "General & Palette",
		"te_tab_view_colors": "Per-View Colors",
		"te_vc_bands":        "2D/3D Map Highlight Bands (5):",
		"te_vc_reset":        "Reset View Colors",
		"te_vc_curves":       "2D HD Chart Curve Colors (8):",
		"te_vc_tokens":       "Diff, X/Y Axes & Hexdump:",
		"te_tok_diff_pos":    "Diff +:",
		"te_tok_diff_neg":    "Diff -:",
		"te_tok_axis":        "Axes X/Y:",
		"te_tok_hex_addr":    "Hex Addr:",
		"te_tok_hex_mod":     "Hex Mod:",
		"te_tok_hex_sel":     "Hex Sel:",
	}

	esMap := map[string]string{
		"ws_tab_empty":       "Proyecto 1",
		"ws_tab_num":         "Proyecto %d",
		"ws_tab_switched":    "Pestaña activa: %s",
		"ws_tab_limit":       "Máximo de %d pestañas abiertas simultáneamente.",
		"ws_close_dirty":     "La pestaña '%s' tiene cambios sin guardar.\n¿Cerrar igualmente sin guardar?",
		"ws_exit_dirty_tabs": "La pestaña '%s' tiene cambios sin guardar.\n¿Salir igualmente descartando cambios?",
		"ws_new_tab":         "Nueva pestaña de proyecto",
		"ws_close_tab":       "Cerrar pestaña actual",
		"ws_next_tab":        "Siguiente pestaña de proyecto",

		"te_tab_general":     "General y Paleta",
		"te_tab_view_colors": "Colores por Vista",
		"te_vc_bands":        "Bandas de resaltado Mapa 2D/3D (5):",
		"te_vc_reset":        "Restablecer vista",
		"te_vc_curves":       "Colores de curvas Gráfica 2D HD (8):",
		"te_vc_tokens":       "Diff, Ejes X/Y y Hexdump:",
		"te_tok_diff_pos":    "Diff +:",
		"te_tok_diff_neg":    "Diff -:",
		"te_tok_axis":        "Ejes X/Y:",
		"te_tok_hex_addr":    "Hex Dir:",
		"te_tok_hex_mod":     "Hex Mod:",
		"te_tok_hex_sel":     "Hex Sel:",
	}

	overrides := map[string]map[string]string{
		"es": esMap,
		"de": {
			"ws_tab_empty":       "Projekt 1",
			"ws_tab_num":         "Projekt %d",
			"ws_new_tab":         "Neuer Projekt-Tab",
			"ws_close_tab":       "Aktuellen Tab schließen",
			"ws_next_tab":        "Nächster Projekt-Tab",
			"te_tab_general":     "Allgemein & Palette",
			"te_tab_view_colors": "Ansichtsfarben",
			"te_vc_reset":        "Ansicht zurücksetzen",
		},
		"fr": {
			"ws_tab_empty":       "Projet 1",
			"ws_tab_num":         "Projet %d",
			"ws_new_tab":         "Nouvel onglet de projet",
			"ws_close_tab":       "Fermer l'onglet actif",
			"ws_next_tab":        "Onglet suivant",
			"te_tab_general":     "Général & Palette",
			"te_tab_view_colors": "Couleurs par vue",
			"te_vc_reset":        "Réinitialiser vue",
		},
		"it": {
			"ws_tab_empty":       "Progetto 1",
			"ws_tab_num":         "Progetto %d",
			"ws_new_tab":         "Nuova scheda progetto",
			"ws_close_tab":       "Chiudi scheda corrente",
			"ws_next_tab":        "Scheda progetto successiva",
			"te_tab_general":     "Generale e Tavolozza",
			"te_tab_view_colors": "Colori per vista",
		},
		"pt": {
			"ws_tab_empty":       "Projeto 1",
			"ws_tab_num":         "Projeto %d",
			"ws_new_tab":         "Nova aba de projeto",
			"ws_close_tab":       "Fechar aba atual",
			"ws_next_tab":        "Próxima aba de projeto",
			"te_tab_general":     "Geral e Paleta",
			"te_tab_view_colors": "Cores por vista",
		},
		"ru": {
			"ws_tab_empty":       "Проект 1",
			"ws_tab_num":         "Проект %d",
			"ws_new_tab":         "Новая вкладка проекта",
			"ws_close_tab":       "Закрыть текущую вкладку",
			"ws_next_tab":        "Следующая вкладка",
			"te_tab_general":     "Общие и палитра",
			"te_tab_view_colors": "Цвета по видам",
		},
		"zh": {
			"ws_tab_empty":       "项目 1",
			"ws_tab_num":         "项目 %d",
			"ws_new_tab":         "新建项目标签页",
			"ws_close_tab":       "关闭当前标签页",
			"ws_next_tab":        "下一个项目标签页",
			"te_tab_general":     "常规与调色板",
			"te_tab_view_colors": "按视图配色",
		},
		"ja": {
			"ws_tab_empty":       "プロジェクト 1",
			"ws_tab_num":         "プロジェクト %d",
			"ws_new_tab":         "新規プロジェクトタブ",
			"ws_close_tab":       "現在のタブを閉じる",
			"ws_next_tab":        "次のプロジェクトタブ",
			"te_tab_general":     "一般とパレット",
			"te_tab_view_colors": "ビュー別カラー",
		},
	}

	for _, lang := range supportedLangs {
		tbl, ok := i18nTable[lang.Code]
		if !ok {
			tbl = map[string]string{}
			i18nTable[lang.Code] = tbl
		}
		for k, v := range baseEn {
			if _, exists := tbl[k]; !exists {
				tbl[k] = v
			}
		}
		if ov, hasOv := overrides[lang.Code]; hasOv {
			for k, v := range ov {
				tbl[k] = v
			}
		}
	}
}
