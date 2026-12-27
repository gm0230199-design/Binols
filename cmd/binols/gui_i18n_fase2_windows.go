//go:build windows

// Full 36-language i18n keys for Fase 2 (VAG .frf/.sgo/.odx BYO-Key Extractor,
// .kp/.ols Pro Importer with RomOverviewBar + dual offsets + CJK, Clean-Room .ols Export,
// Portable .bpatch/.rxpatch/.rxpack + CSV/JSON map lists, and Global Executive HTML Report).
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package main

func init() {
	baseEn := map[string]string{
		// VAG Flash Extractor (.frf/.sgo/.odx)
		"m_vag_import":       "VAG Flash Extractor (.frf / .sgo / .odx)...",
		"vag_dlg_title":      "VAG Flash Extractor (.frf / .sgo / .odx)",
		"vag_no_file":        "File: (none)",
		"vag_btn_pick":       "Choose .frf/.sgo/.odx...",
		"vag_xor_lbl":        "BYO XOR Key (hex):",
		"vag_aes_lbl":        "AES-128 Key (hex):",
		"vag_btn_save_dpapi": "Save keys (DPAPI)",
		"vag_btn_extract":    "Extract blocks",
		"vag_btn_load":       "Open ROM in Binols",
		"vag_pick_first":     "Select a .frf, .sgo or .odx file first.",
		"vag_ok_fmt":         "%s extracted: %d block(s) | PN=%s SW=%s",
		"vag_list_hdr":       "Block            | Start      | Size      | Status         | SHA-256",
		"vag_empty_hint":     "Zero bundled vendor keys: supply your own BYO keys if the container is encrypted.",
		"vag_keys_saved":     "BYO keys saved encrypted with Windows DPAPI.",
		"st_vag_loaded":      "VAG container loaded: %s (%d block(s), %d B)",

		// Pro .kp / .ols Map Pack Importer
		"m_kp_import_pro": "Pro Map Pack Importer (.kp / .ols, Overview + Offset)...",
		"kp_dlg_title":    "Pro Map Pack Importer (.kp / .ols)",
		"kp_no_file":      "Map Pack: (select a .kp / .ols)",
		"kp_btn_pick":     "Choose .kp / .ols...",
		"kp_btn_all":      "All",
		"kp_btn_none":     "None",
		"kp_btn_import":   "Import without touching ROM",
		"kp_overview_fmt": "RomOverviewBar: %d OK  |  %d Out of range (Red)  |  Total offset: %+d B (0x%X)",
		"kp_list_hdr":     "Sel | Eff. Addr  | Type | Folder        | Map",
		"kp_sel_fmt":      "Selected: %d / %d map(s)  (ROM untouched)",
		"st_kp_imported":  "Map Pack imported: +%d map(s) with offset %+d B (ROM untouched)",

		// Portable Patches, .ols Export, CSV/JSON Map Lists & Global HTML Tune Report
		"m_export_ols":        "Export WinOLS Project (.ols)...",
		"st_ols_exported":     "Exported .ols: %s (%d ver., %d maps)%s",
		"m_tune_report":       "Generate Global HTML Report (PDF)...",
		"st_report_saved":     "HTML report saved: %s (%d modified maps, %d B diff)",
		"m_patches_hub":       "Portable Patches (.bpatch/.rxpatch) & Lists...",
		"pt_dlg_title":        "Portable Patches (.bpatch/.rxpatch), .ols & HTML Report",
		"pt_name_lbl":         "Patch name:",
		"pt_mode_portable":    "Mode: Portable by Map (Phys)",
		"pt_mode_binary":      "Mode: Exact Binary (Hex)",
		"pt_btn_create":       "Export .bpatch...",
		"pt_btn_load":         "Load patch...",
		"pt_btn_apply":        "Apply patch (Safe)",
		"pt_btn_expols":       "Export .ols",
		"pt_btn_explist":      "Export map list (.csv/.json)...",
		"pt_btn_implist":      "Import map list (.csv/.json)...",
		"pt_btn_explist_short":"Export CSV/JSON",
		"pt_btn_implist_short":"Import CSV/JSON",
		"pt_btn_report":       "HTML Report (PDF)",
		"pt_empty_hint":       "Load a .bpatch / .rxpatch / .rxpack file to preview or export your current changes.",
		"pt_summary_fmt":      "Patch: %s  |  Maps: %d  |  Bytes: %d  |  Conflicts: %d",
		"st_bpatch_saved":     "Patch saved: %s (%d maps, %d blocks)",
		"st_bpatch_applied":   "Patch '%s' applied (%d maps, %d B, Undo Ctrl+Z)",
		"st_maplist_exp":      "Map list exported: %s (%d maps)",
		"st_maplist_imp":      "Map list imported: +%d map(s) from %s",
	}

	overrides := map[string]map[string]string{
		"es": {
			"m_vag_import":        "Extractor Flash VAG (.frf / .sgo / .odx)...",
			"vag_dlg_title":       "Extractor Flash VAG (.frf / .sgo / .odx)",
			"vag_no_file":         "Archivo: (ninguno)",
			"vag_btn_pick":        "Elegir .frf/.sgo/.odx...",
			"vag_xor_lbl":         "Clave XOR BYO (hex):",
			"vag_aes_lbl":         "AES-128 Key (hex):",
			"vag_btn_save_dpapi":  "Guardar claves (DPAPI)",
			"vag_btn_extract":     "Extraer bloques",
			"vag_btn_load":        "Abrir ROM en Binols",
			"vag_pick_first":      "Selecciona primero un archivo .frf, .sgo o .odx.",
			"vag_ok_fmt":          "%s extraído: %d bloque(s) | PN=%s SW=%s",
			"vag_list_hdr":        "Bloque           | Inicio     | Tamaño    | Estado         | SHA-256",
			"vag_empty_hint":      "Cero claves propietarias embebidas: introduce tus claves BYO si el contenedor está cifrado.",
			"vag_keys_saved":      "Claves BYO guardadas cifradas con Windows DPAPI.",
			"st_vag_loaded":       "Contenedor VAG cargado: %s (%d bloque(s), %d B)",
			"m_kp_import_pro":     "Importar Map Pack Pro (.kp / .ols, Overview + Offset)...",
			"kp_dlg_title":        "Importador Pro de Map Pack (.kp / .ols)",
			"kp_no_file":          "Map Pack: (selecciona un .kp / .ols)",
			"kp_btn_pick":         "Elegir .kp / .ols...",
			"kp_btn_all":          "Todos",
			"kp_btn_none":         "Ninguno",
			"kp_btn_import":       "Importar sin tocar ROM",
			"kp_overview_fmt":     "RomOverviewBar: %d OK  |  %d Fuera de rango (Rojo)  |  Offset total: %+d B (0x%X)",
			"kp_list_hdr":         "Sel | Dir. Efec. | Tipo | Carpeta       | Mapa",
			"kp_sel_fmt":          "Seleccionados: %d / %d mapa(s)  (ROM intacta)",
			"st_kp_imported":      "Map Pack importado: +%d mapa(s) con offset %+d B (ROM intacta)",
			"m_export_ols":        "Exportar proyecto WinOLS (.ols)...",
			"st_ols_exported":     "Exportado .ols: %s (%d ver., %d mapas)%s",
			"m_tune_report":       "Generar Informe HTML Global (PDF)...",
			"st_report_saved":     "Informe HTML guardado: %s (%d mapas modificados, %d B diff)",
			"m_patches_hub":       "Parches Portables (.bpatch/.rxpatch) & Listas...",
			"pt_dlg_title":        "Parches Portables (.bpatch/.rxpatch), .ols e Informe HTML",
			"pt_name_lbl":         "Nombre parche:",
			"pt_mode_portable":    "Modo: Portable por Mapa (Phys)",
			"pt_mode_binary":      "Modo: Binario Exacto (Hex)",
			"pt_btn_create":       "Exportar .bpatch...",
			"pt_btn_load":         "Cargar parche...",
			"pt_btn_apply":        "Aplicar parche (Seguro)",
			"pt_btn_expols":       "Exportar .ols",
			"pt_btn_explist":      "Exportar lista de mapas (.csv/.json)...",
			"pt_btn_implist":      "Importar lista de mapas (.csv/.json)...",
			"pt_btn_explist_short":"Exportar CSV/JSON",
			"pt_btn_implist_short":"Importar CSV/JSON",
			"pt_btn_report":       "Informe HTML (PDF)",
			"pt_empty_hint":       "Carga un archivo .bpatch / .rxpatch / .rxpack para previsualizar o exporta tus cambios actuales.",
			"pt_summary_fmt":      "Parche: %s  |  Mapas: %d  |  Bytes: %d  |  Conflictos: %d",
			"st_bpatch_saved":     "Parche guardado: %s (%d mapas, %d bloques)",
			"st_bpatch_applied":   "Parche '%s' aplicado (%d mapas, %d B, Undo Ctrl+Z)",
			"st_maplist_exp":      "Lista de mapas exportada: %s (%d mapas)",
			"st_maplist_imp":      "Lista importada: +%d mapa(s) desde %s",
		},
		"de": {
			"m_vag_import":    "VAG-Flash-Extraktor (.frf / .sgo / .odx)...",
			"m_kp_import_pro": "Pro Map-Pack-Import (.kp / .ols, Overview + Offset)...",
			"m_export_ols":    "WinOLS-Projekt exportieren (.ols)...",
			"m_tune_report":   "Globalen HTML-Bericht erstellen (PDF)...",
			"m_patches_hub":   "Portable Patches (.bpatch/.rxpatch) & Listen...",
		},
		"fr": {
			"m_vag_import":    "Extracteur Flash VAG (.frf / .sgo / .odx)...",
			"m_kp_import_pro": "Importateur Map Pack Pro (.kp / .ols, Overview + Offset)...",
			"m_export_ols":    "Exporter projet WinOLS (.ols)...",
			"m_tune_report":   "Générer rapport HTML global (PDF)...",
			"m_patches_hub":   "Patchs portables (.bpatch/.rxpatch) & Listes...",
		},
		"pt": {
			"m_vag_import":    "Extrator Flash VAG (.frf / .sgo / .odx)...",
			"m_kp_import_pro": "Importador Map Pack Pro (.kp / .ols, Overview + Offset)...",
			"m_export_ols":    "Exportar projeto WinOLS (.ols)...",
			"m_tune_report":   "Gerar Relatório HTML Global (PDF)...",
			"m_patches_hub":   "Patches Portáteis (.bpatch/.rxpatch) & Listas...",
		},
		"it": {
			"m_vag_import":    "Estrattore Flash VAG (.frf / .sgo / .odx)...",
			"m_kp_import_pro": "Importatore Map Pack Pro (.kp / .ols, Overview + Offset)...",
			"m_export_ols":    "Esporta progetto WinOLS (.ols)...",
			"m_tune_report":   "Genera Report HTML Globale (PDF)...",
			"m_patches_hub":   "Patch Portabili (.bpatch/.rxpatch) & Liste...",
		},
	}

	for _, lang := range supportedLangs {
		if i18nTable[lang.Code] == nil {
			i18nTable[lang.Code] = map[string]string{}
		}
		if lang.Code != "es" {
			for k, v := range baseEn {
				i18nTable[lang.Code][k] = v
			}
		}
		if ov, ok := overrides[lang.Code]; ok {
			for k, v := range ov {
				i18nTable[lang.Code][k] = v
			}
		}
	}
}
