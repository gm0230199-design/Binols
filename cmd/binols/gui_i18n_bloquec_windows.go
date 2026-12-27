//go:build windows

// Full 36-language i18n keys for Free Drag-and-Drop IDE Panel Docking (Bloque C).
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package main

func init() {
	baseEn := map[string]string{
		"dock_zone_left":       "Dock: Left",
		"dock_zone_right":      "Dock: Right",
		"dock_zone_bottom":     "Dock: Bottom",
		"dock_zone_float":      "Detach Floating View",
		"dock_m_exp_flip":      "Dock Explorer: Left / Right",
		"dock_m_diff_cycle":    "Dock Differences: Right / Left / Bottom",
		"dock_m_save_layout":   "Save Workspace Dock Layout",
		"dock_m_load_layout":   "Restore Saved Dock Layout",
		"dock_m_reset_layout":  "Reset Default Dock Layout",
		"dock_st_applied":      "Panel '%s' docked -> %s",
		"dock_st_saved":        "Workspace dock layout saved",
		"dock_st_loaded":       "Workspace dock layout restored",
		"dock_st_load_none":    "No saved workspace dock layout found",
		"dock_st_reset":        "Default workspace dock layout restored",
		"dock_panel_explorer":  "Map Explorer",
		"dock_panel_diff":      "Differences",
	}

	overrides := map[string]map[string]string{
		"es": {
			"dock_zone_left":      "Acoplar: Izquierda",
			"dock_zone_right":     "Acoplar: Derecha",
			"dock_zone_bottom":    "Acoplar: Inferior",
			"dock_zone_float":     "Desacoplar Vista Flotante",
			"dock_m_exp_flip":     "Acoplar Explorador: Izquierda / Derecha",
			"dock_m_diff_cycle":   "Acoplar Diferencias: Derecha / Izquierda / Inferior",
			"dock_m_save_layout":  "Guardar layout de acoplamiento",
			"dock_m_load_layout":  "Restaurar layout guardado",
			"dock_m_reset_layout": "Restablecer layout por defecto",
			"dock_st_applied":     "Panel '%s' acoplado -> %s",
			"dock_st_saved":       "Layout de espacio de trabajo guardado",
			"dock_st_loaded":      "Layout de espacio de trabajo restaurado",
			"dock_st_load_none":   "No hay ningún layout guardado todavía",
			"dock_st_reset":       "Layout por defecto restablecido",
			"dock_panel_explorer": "Explorador de Mapas",
			"dock_panel_diff":     "Diferencias",
		},
		"de": {
			"dock_zone_left":      "Andocken: Links",
			"dock_zone_right":     "Andocken: Rechts",
			"dock_zone_bottom":    "Andocken: Unten",
			"dock_zone_float":     "Schwebende Ansicht ablösen",
			"dock_m_exp_flip":     "Explorer andocken: Links / Rechts",
			"dock_m_diff_cycle":   "Differenzen andocken: Rechts / Links / Unten",
			"dock_m_save_layout":  "Arbeitsbereich-Layout speichern",
			"dock_m_load_layout":  "Gespeichertes Layout laden",
			"dock_m_reset_layout": "Standard-Layout wiederherstellen",
		},
		"fr": {
			"dock_zone_left":      "Ancrer : Gauche",
			"dock_zone_right":     "Ancrer : Droite",
			"dock_zone_bottom":    "Ancrer : Bas",
			"dock_zone_float":     "Détacher en vue flottante",
			"dock_m_exp_flip":     "Ancrer Explorateur : Gauche / Droite",
			"dock_m_diff_cycle":   "Ancrer Différences : Droite / Gauche / Bas",
			"dock_m_save_layout":  "Enregistrer la disposition",
			"dock_m_load_layout":  "Restaurer la disposition",
			"dock_m_reset_layout": "Réinitialiser la disposition",
		},
		"pt": {
			"dock_zone_left":      "Acoplar: Esquerda",
			"dock_zone_right":     "Acoplar: Direita",
			"dock_zone_bottom":    "Acoplar: Inferior",
			"dock_zone_float":     "Desacoplar Vista Flutuante",
			"dock_m_exp_flip":     "Acoplar Explorador: Esquerda / Direita",
			"dock_m_diff_cycle":   "Acoplar Diferenças: Direita / Esquerda / Inferior",
			"dock_m_save_layout":  "Salvar layout do espaço de trabalho",
			"dock_m_load_layout":  "Restaurar layout salvo",
			"dock_m_reset_layout": "Redefinir layout padrão",
		},
		"it": {
			"dock_zone_left":      "Aggancia: Sinistra",
			"dock_zone_right":     "Aggancia: Destra",
			"dock_zone_bottom":    "Aggancia: In basso",
			"dock_zone_float":     "Stacca vista flottante",
			"dock_m_exp_flip":     "Aggancia Esplora: Sinistra / Destra",
			"dock_m_diff_cycle":   "Aggancia Differenze: Destra / Sinistra / Basso",
			"dock_m_save_layout":  "Salva layout area di lavoro",
			"dock_m_load_layout":  "Ripristina layout salvato",
			"dock_m_reset_layout": "Ripristina layout predefinito",
		},
		"zh": {
			"dock_zone_left":      "停靠：左侧",
			"dock_zone_right":     "停靠：右侧",
			"dock_zone_bottom":    "停靠：底部",
			"dock_zone_float":     "分离浮动视图",
			"dock_m_exp_flip":     "停靠资源管理器：左 / 右",
			"dock_m_diff_cycle":   "停靠差异面板：右 / 左 / 下",
			"dock_m_save_layout":  "保存工作区停靠布局",
			"dock_m_load_layout":  "恢复已保存布局",
			"dock_m_reset_layout": "重置默认布局",
		},
		"ja": {
			"dock_zone_left":      "ドッキング：左",
			"dock_zone_right":     "ドッキング：右",
			"dock_zone_bottom":    "ドッキング：下",
			"dock_zone_float":     "フローティング表示に分離",
			"dock_m_exp_flip":     "エクスプローラー配置：左 / 右",
			"dock_m_diff_cycle":   "差分パネル配置：右 / 左 / 下",
			"dock_m_save_layout":  "ワークスペース配置を保存",
			"dock_m_load_layout":  "保存済み配置を復元",
			"dock_m_reset_layout": "既定の配置にリセット",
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
