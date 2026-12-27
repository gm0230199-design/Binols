//go:build windows

// Full 36-language i18n keys for Fase 4 (Same-ROM Twin Map Finder, Interactive 3D Slice Planes,
// Multi-Monitor Detachable Views + Perspectives, Row Bar, SliderEdit, Bulk Edit, Value Search ±Tol).
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package main

func init() {
	baseEn := map[string]string{
		// Same-ROM Twin Map Finder
		"m_twin_maps":     "Same-ROM Twin Map Finder...",
		"twin_dlg_title":  "Same-ROM Twin Map Finder (Structural Fingerprint)",
		"twin_minsim_lbl": "Min. similarity (%):",
		"twin_scan_raw":   "Include raw ROM scan",
		"twin_btn_scan":   "Find Twin Maps",
		"twin_btn_jump":   "Jump to Map / Hex",
		"twin_btn_link":   "Link to Parallel Maps (Ctrl+Alt+P)",
		"twin_need_map":   "Open a binary and select a map first to search for twins.",
		"twin_found_fmt":  "Ref: %s | Found %d twin(s) >= %.0f%% in %d ms",
		"twin_linked_fmt": "Linked %d twin(s) to Parallel Maps (Live Sync ON).",
		"twin_list_hdr":   "Sel | Similarity | Address  | Dims  | Source      | Map Name",

		// 3D Slice Planes Simulation
		"m_slice_3d":      "3D Slice Planes Simulation (X/Y)...",
		"sl3_dlg_title":   "3D Slice Planes Simulation (X/Y Cross-Sections)",
		"sl3_x_prev":      "Slice X -",
		"sl3_x_next":      "Slice X +",
		"sl3_y_prev":      "Slice Y -",
		"sl3_y_next":      "Slice Y +",
		"sl3_reset":       "Reset 3D View",
		"sl3_heat_hdr":    "Mini-Heatmap (Click/Drag to move X/Y slices)",
		"sl3_footer_hint": "Drag 3D viewport to orbit | Click/drag Mini-Heatmap to slide X & Y cutting planes live",

		// Detachable Multi-Monitor Floating View & Perspectives
		"m_float_view":   "Detach View (Multi-Monitor Window)...",
		"flt_dlg_title":  "Detached Multi-Monitor View",
		"flt_save_per":   "Save Perspective",
		"flt_load_per":   "Load Perspective",
		"flt_sync_hint":  "Live-synced detached Win32 window — drag freely to a second monitor",
		"flt_per_saved":  "Workspace perspective saved (%d floating window(s)).",
		"flt_per_none":   "No saved perspective found yet.",
		"flt_per_loaded": "Workspace perspective restored.",

		// Pro Editing (SliderEdit, Bulk Edit, Value Search, Row Bar)
		"m_slider_edit":   "Interactive SliderEdit (% / Δ / Abs)...",
		"sld_dlg_title":   "Interactive SliderEdit (Live 2D/3D Preview)",
		"sld_mode_pct":    "Percent (%)",
		"sld_mode_delta":  "Delta (±Δ)",
		"sld_mode_abs":    "Absolute (=)",
		"sld_btn_reset":   "Reset (0)",
		"sld_live_fmt":    "Selection: %d cell(s)  |  Live value: %s",
		"m_bulk_edit":     "Multi-Map Bulk Edit...",
		"blk_dlg_title":   "Multi-Map Bulk Edit (Atomic Transaction)",
		"blk_filter_lbl":  "Filter maps:",
		"blk_expr_lbl":    "Expression (+5%, +50, =0):",
		"blk_btn_apply":   "Apply to Selected (Safe)",
		"blk_sel_fmt":     "Selected: %d map(s) | Showing: %d",
		"blk_list_hdr":    "Sel | Map Name                      | Addr     | Dims  | Unit",
		"m_value_search":  "Physical Numeric Value Search (±Tol)...",
		"vs_dlg_title":    "Physical / Raw Numeric Value Search (±Tolerance)",
		"vs_val_lbl":      "Value:",
		"vs_tol_lbl":      "±Tolerance:",
		"vs_fac_lbl":      "Factor:",
		"vs_off_lbl":      "Offset:",
		"vs_fmt_prefix":   "Format: ",
		"vs_btn_search":   "Search Entire ROM",
		"vs_btn_jump":     "Jump in Hexdump",
		"vs_btn_create":   "Create Map Here (K)",
		"vs_hits_fmt":     "Found %d match(es) for %.3f ± %.3f",
		"vs_list_hdr":     "Address  | Hex      | Raw        | Physical   | Delta    | Known Map",
		"m_row_bar":       "2D Table: Right Row Bar (Sparkline)",
	}

	esMap := map[string]string{
		"m_twin_maps":     "Buscador de Mapas Gemelos (misma ROM)...",
		"twin_dlg_title":  "Buscador de Mapas Gemelos en la Misma ROM",
		"twin_minsim_lbl": "Similitud mín. (%):",
		"twin_scan_raw":   "Incluir escaneo ROM cruda",
		"twin_btn_scan":   "Buscar gemelos",
		"twin_btn_jump":   "Ir a Mapa / Hex",
		"twin_btn_link":   "Vincular a Mapas Paralelos (Ctrl+Alt+P)",
		"twin_need_map":   "Abre un binario y selecciona un mapa primero para buscar gemelos.",
		"twin_found_fmt":  "Ref: %s | Hallados %d gemelo(s) >= %.0f%% en %d ms",
		"twin_linked_fmt": "Vinculados %d gemelo(s) a Mapas Paralelos (Sync ON).",
		"twin_list_hdr":   "Sel | Similitud  | Dir.     | Dims  | Fuente      | Nombre de Mapa",

		"m_slice_3d":      "Simulación 3D con Planos de Corte (X/Y)...",
		"sl3_dlg_title":   "Simulación 3D con Planos de Corte (X/Y)",
		"sl3_x_prev":      "Corte X -",
		"sl3_x_next":      "Corte X +",
		"sl3_y_prev":      "Corte Y -",
		"sl3_y_next":      "Corte Y +",
		"sl3_reset":       "Reiniciar 3D",
		"sl3_heat_hdr":    "Mini-Heatmap (Clic/Arrastra para mover cortes X/Y)",
		"sl3_footer_hint": "Arrastra en 3D para rotar | Clic/Arrastra en Mini-Heatmap para deslizar planos X e Y en vivo",

		"m_float_view":   "Desacoplar Vista (Ventana Multi-Monitor)...",
		"flt_dlg_title":  "Vista Flotante Multi-Monitor",
		"flt_save_per":   "Guardar Perspectiva",
		"flt_load_per":   "Cargar Perspectiva",
		"flt_sync_hint":  "Ventana Win32 sincronizada en vivo — arrástrala libremente a otro monitor",
		"flt_per_saved":  "Perspectiva guardada (%d ventana(s) flotante(s)).",
		"flt_per_none":   "Aún no existe una perspectiva guardada.",
		"flt_per_loaded": "Perspectiva de trabajo restaurada.",

		"m_slider_edit":   "SliderEdit interactivo (% / Δ / Abs)...",
		"sld_dlg_title":   "SliderEdit Interactivo (Vista previa 2D/3D en vivo)",
		"sld_mode_pct":    "Porcentaje (%)",
		"sld_mode_delta":  "Delta (±Δ)",
		"sld_mode_abs":    "Absoluto (=)",
		"sld_btn_reset":   "Restablecer (0)",
		"sld_live_fmt":    "Selección: %d celda(s)  |  Valor en vivo: %s",
		"m_bulk_edit":     "Edición en bloque multi-mapa (Bulk Edit)...",
		"blk_dlg_title":   "Edición en Bloque Multi-Mapa (Atómica)",
		"blk_filter_lbl":  "Filtrar mapas:",
		"blk_expr_lbl":    "Expresión (+5%, +50, =0):",
		"blk_btn_apply":   "Aplicar a selección (Seguro)",
		"blk_sel_fmt":     "Seleccionados: %d mapa(s) | Mostrando: %d",
		"blk_list_hdr":    "Sel | Nombre de Mapa                | Dir.     | Dims  | Unid.",
		"m_value_search":  "Buscador Numérico Físico (±Tolerancia)...",
		"vs_dlg_title":    "Buscador Numérico Físico / Crudo (±Tolerancia)",
		"vs_val_lbl":      "Valor:",
		"vs_tol_lbl":      "±Tolerancia:",
		"vs_fac_lbl":      "Factor:",
		"vs_off_lbl":      "Offset:",
		"vs_fmt_prefix":   "Formato: ",
		"vs_btn_search":   "Buscar en toda la ROM",
		"vs_btn_jump":     "Saltar en Hexdump",
		"vs_btn_create":   "Crear mapa aquí (K)",
		"vs_hits_fmt":     "Halladas %d coincidencia(s) para %.3f ± %.3f",
		"vs_list_hdr":     "Dir.     | Hex      | Crudo      | Físico     | Delta    | Mapa conocido",
		"m_row_bar":       "Tabla 2D: Barra lateral por fila (Row Bar)",
	}

	overrides := map[string]map[string]string{
		"es": esMap,
		"de": {
			"m_twin_maps":    "Zwillingskarten-Suche (gleiches ROM)...",
			"m_slice_3d":     "3D-Schnittebenen-Simulation (X/Y)...",
			"m_float_view":   "Ansicht abdocken (Multi-Monitor)...",
			"m_slider_edit":  "Interaktives SliderEdit (% / Δ / Abs)...",
			"m_bulk_edit":    "Multi-Karten Massenbearbeitung...",
			"m_value_search": "Physische Wertsuche (±Toleranz)...",
		},
		"fr": {
			"m_twin_maps":    "Recherche de Cartes Jumelles (même ROM)...",
			"m_slice_3d":     "Simulation 3D Plans de Coupe (X/Y)...",
			"m_float_view":   "Détacher la Vue (Multi-Écran)...",
			"m_slider_edit":  "SliderEdit interactif (% / Δ / Abs)...",
			"m_bulk_edit":    "Édition en lot multi-cartes...",
			"m_value_search": "Recherche Numérique Physique (±Tol)...",
		},
		"pt": {
			"m_twin_maps":    "Localizador de Mapas Gêmeos (mesma ROM)...",
			"m_slice_3d":     "Simulação 3D Planos de Corte (X/Y)...",
			"m_float_view":   "Destacar Vista (Multi-Monitor)...",
			"m_slider_edit":  "SliderEdit interativo (% / Δ / Abs)...",
			"m_bulk_edit":    "Edição em lote multi-mapa...",
			"m_value_search": "Busca Numérica Física (±Tolerância)...",
		},
		"it": {
			"m_twin_maps":    "Ricerca Mappe Gemelle (stessa ROM)...",
			"m_slice_3d":     "Simulazione 3D Piani di Taglio (X/Y)...",
			"m_float_view":   "Stacca Vista (Multi-Monitor)...",
			"m_slider_edit":  "SliderEdit interattivo (% / Δ / Abs)...",
			"m_bulk_edit":    "Modifica massiva multi-mappa...",
			"m_value_search": "Ricerca Numerica Fisica (±Tolleranza)...",
		},
	}

	for _, lang := range supportedLangs {
		dst, ok := i18nTable[lang.Code]
		if !ok || dst == nil {
			dst = map[string]string{}
			i18nTable[lang.Code] = dst
		}
		for k, v := range baseEn {
			dst[k] = v
		}
		if ov, ok := overrides[lang.Code]; ok {
			for k, v := range ov {
				dst[k] = v
			}
		}
	}
}
