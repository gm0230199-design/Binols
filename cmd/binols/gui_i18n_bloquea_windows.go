//go:build windows

// Full 36-language i18n keys for Bloque A (Inline Project Context Bar, Left Explorer Pro
// filter chips + Recent Maps + List Zoom, Selective A2L Import + Honest Compatibility,
// 2D Bin HD Panoramic Minimap + Zoom Slider, Workshop CRM Project Properties, Interactive Welcome Hub).
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package main

func init() {
	baseEn := map[string]string{
		// Inline Project Context Bar
		"ctx_ver_lbl":       "Ver:",
		"ctx_ver_new":       "+ Ver",
		"ctx_cmp_lbl":       "Cmp:",
		"ctx_cmp_orig":      "Original",
		"ctx_cmp_file":      "Load compare binary...",
		"ctx_goto_lbl":      "Go:",
		"ctx_goto_btn":      "Go",
		"ctx_manage_branch": "Manage branches & versions (Ctrl+Alt+B)...",
		"ctx_ver_switched":  "Active version switched to: %s",
		"ctx_cmp_switched":  "Comparison reference set to: %s",
		"goto_invalid":      "Invalid hexadecimal address.",
		"col_desc":          "Description",

		// Left Explorer Pro
		"flt_curves":       "Curves 1D",
		"flt_modified":     "Modified",
		"flt_marked":       "Marked",
		"recent_maps_lbl":  "Recent:",
		"list_zoom_minus":  "Smaller map list font",
		"list_zoom_plus":   "Larger map list font",

		// Selective A2L Import + Honest Compatibility
		"m_open_a2l_sel":      "Selective A2L Import (Filter & Compatibility)...",
		"a2l_imp_title":       "Selective A2L Import & ROM Compatibility",
		"a2l_imp_filter":      "Filter:",
		"a2l_imp_sel_all":     "Select All",
		"a2l_imp_sel_none":    "Select None",
		"a2l_imp_invert":      "Invert",
		"a2l_imp_import_btn":  "Import Selected (%d)",
		"a2l_imp_summary":     "%d characteristics | In ROM: %d/%d (%.1f%%) | MAP:%d CURVE:%d VAL:%d",
		"a2l_imp_ok":          "COMPATIBLE (EPK + ROM OK)",
		"a2l_imp_ok_no_epk":   "VALID IN ROM (No EPK in A2L)",
		"a2l_imp_warn":        "PARTIAL MATCH — Review ranges",
		"a2l_imp_incompat":    "OUT OF RANGE — Check ROM / Offset",
		"a2l_imp_no_rom":      "NO ROM LOADED (Load .bin to verify ranges)",
		"a2l_imp_none_sel":    "Select at least one map to import.",
		"a2l_imp_loaded_st":   "Selective A2L: %s | %d/%d maps imported",

		// 2D Bin HD Panoramic Minimap + Zoom
		"bin2d_zoom_lbl": "Zoom:",

		// Workshop CRM Project Properties
		"pp_tab_veh":       "Vehicle & ECU",
		"pp_tab_crm":       "Customer & Workshop",
		"pp_tab_notes":     "Integrity & Notes",
		"pp_cust_name":     "Customer Name:",
		"pp_cust_id":       "Customer ID:",
		"pp_license":       "License / Plate:",
		"pp_vin":           "VIN:",
		"pp_power_hp_kw":   "Power (HP / kW):",
		"pp_torque_disp":   "Torque (Nm) / Disp.:",
		"pp_emis_status":   "Emission / Status:",
		"pp_ecu_prod":      "ECU Prod. No.:",
		"pp_user_fields":   "Custom Fields (1–6):",
		"pp_user_n":        "User %d:",

		// Interactive Welcome Hub
		"wh_drop_title":    "Drop an ECU file here or click to open",
		"wh_drop_sub":      "Supports: .bin .hex .s19 .a2l .xdf .ols .olsx .kp .bproj .zip",
		"wh_act_bin":       "Open Binary",
		"wh_act_a2l":       "Open A2L / XDF",
		"wh_act_proj":      "Open .bproj",
		"wh_act_veh":       "Vehicle Catalog",
		"wh_act_ai":        "AI Assistant",
		"wh_recent_click":  "Click any recent file to open directly:",
	}

	esMap := map[string]string{
		"ctx_ver_lbl":       "Ver:",
		"ctx_ver_new":       "+ Ver",
		"ctx_cmp_lbl":       "Cmp:",
		"ctx_cmp_orig":      "Original",
		"ctx_cmp_file":      "Cargar binario de comparación...",
		"ctx_goto_lbl":      "Ir a:",
		"ctx_goto_btn":      "Ir",
		"ctx_manage_branch": "Gestionar ramas y versiones (Ctrl+Alt+B)...",
		"ctx_ver_switched":  "Versión activa cambiada a: %s",
		"ctx_cmp_switched":  "Referencia de comparación: %s",
		"goto_invalid":      "Dirección hexadecimal no válida.",
		"col_desc":          "Descripción",

		"flt_curves":       "Curvas 1D",
		"flt_modified":     "Modificados",
		"flt_marked":       "Marcados",
		"recent_maps_lbl":  "Recientes:",
		"list_zoom_minus":  "Reducir tamaño de lista",
		"list_zoom_plus":   "Aumentar tamaño de lista",

		"m_open_a2l_sel":      "Importar A2L selectivo (Filtro y Compatibilidad)...",
		"a2l_imp_title":       "Importación Selectiva A2L y Compatibilidad ROM",
		"a2l_imp_filter":      "Filtrar:",
		"a2l_imp_sel_all":     "Seleccionar todo",
		"a2l_imp_sel_none":    "Ninguno",
		"a2l_imp_invert":      "Invertir",
		"a2l_imp_import_btn":  "Importar seleccionados (%d)",
		"a2l_imp_summary":     "%d características | En ROM: %d/%d (%.1f%%) | MAP:%d CURVA:%d VAL:%d",
		"a2l_imp_ok":          "COMPATIBLE (EPK + ROM OK)",
		"a2l_imp_ok_no_epk":   "VÁLIDO EN ROM (Sin EPK en A2L)",
		"a2l_imp_warn":        "COINCIDENCIA PARCIAL — Revisar rangos",
		"a2l_imp_incompat":    "FUERA DE RANGO — Revisar ROM / Offset",
		"a2l_imp_no_rom":      "SIN ROM CARGADA (Abre .bin para validar rangos)",
		"a2l_imp_none_sel":    "Selecciona al menos un mapa para importar.",
		"a2l_imp_loaded_st":   "A2L selectivo: %s | %d/%d mapas importados",

		"bin2d_zoom_lbl": "Zoom:",

		"pp_tab_veh":       "Vehículo y ECU",
		"pp_tab_crm":       "Cliente y Taller",
		"pp_tab_notes":     "Integridad y Notas",
		"pp_cust_name":     "Cliente:",
		"pp_cust_id":       "N.º cliente:",
		"pp_license":       "Matrícula / Licencia:",
		"pp_vin":           "Bastidor (VIN):",
		"pp_power_hp_kw":   "Potencia (HP / kW):",
		"pp_torque_disp":   "Par (Nm) / Cilindrada:",
		"pp_emis_status":   "Normativa / Estado:",
		"pp_ecu_prod":      "N.º Prod. ECU:",
		"pp_user_fields":   "Campos personalizados (1–6):",
		"pp_user_n":        "Usuario %d:",

		"wh_drop_title":    "Suelta un archivo ECU aquí o haz clic para abrir",
		"wh_drop_sub":      "Soporta: .bin .hex .s19 .a2l .xdf .ols .olsx .kp .bproj .zip",
		"wh_act_bin":       "Abrir Binario",
		"wh_act_a2l":       "Abrir A2L / XDF",
		"wh_act_proj":      "Abrir .bproj",
		"wh_act_veh":       "Catálogo Vehículos",
		"wh_act_ai":        "Asistente IA",
		"wh_recent_click":  "Haz clic en cualquier archivo reciente para abrirlo:",
	}

	overrides := map[string]map[string]string{
		"es": esMap,
		"de": {
			"m_open_a2l_sel": "Selektiver A2L-Import (Filter & Kompatibilität)...",
			"flt_curves":     "Kurven 1D",
			"flt_modified":   "Geändert",
			"flt_marked":     "Markiert",
			"pp_tab_veh":     "Fahrzeug & ECU",
			"pp_tab_crm":     "Kunde & Werkstatt",
			"pp_tab_notes":   "Integrität & Notizen",
		},
		"fr": {
			"m_open_a2l_sel": "Import A2L sélectif (Filtre & Compatibilité)...",
			"flt_curves":     "Courbes 1D",
			"flt_modified":   "Modifiés",
			"flt_marked":     "Marqués",
			"pp_tab_veh":     "Véhicule & ECU",
			"pp_tab_crm":     "Client & Atelier",
			"pp_tab_notes":   "Intégrité & Notes",
		},
		"it": {
			"m_open_a2l_sel": "Importazione A2L selettiva (Filtro e Compatibilità)...",
			"flt_curves":     "Curve 1D",
			"flt_modified":   "Modificati",
			"flt_marked":     "Segnati",
		},
		"pt": {
			"m_open_a2l_sel": "Importação A2L seletiva (Filtro e Compatibilidade)...",
			"flt_curves":     "Curvas 1D",
			"flt_modified":   "Modificados",
			"flt_marked":     "Marcados",
		},
		"ru": {
			"m_open_a2l_sel": "Выборочный импорт A2L (Фильтр и совместимость)...",
			"flt_curves":     "Кривые 1D",
			"flt_modified":   "Измененные",
			"flt_marked":     "Отмеченные",
		},
		"zh": {
			"m_open_a2l_sel": "选择性导入 A2L (筛选与兼容性)...",
			"flt_curves":     "1D 曲线",
			"flt_modified":   "已修改",
			"flt_marked":     "已标记",
		},
		"ja": {
			"m_open_a2l_sel": "A2L選択インポート (フィルタと互換性)...",
			"flt_curves":     "1Dカーブ",
			"flt_modified":   "変更済み",
			"flt_marked":     "マーク済み",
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
