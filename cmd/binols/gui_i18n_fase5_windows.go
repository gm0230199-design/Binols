//go:build windows

// Full 36-language i18n keys for Fase 5 (Datalog Viewer, PullDetector, 2-Log Comparator,
// Live Cell Tracing 2D/3D, Sidecar Auto-Discovery, and Neural Engine v3 Telemetry Absorption).
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package main

func init() {
	baseEn := map[string]string{
		"m_datalog_viewer":  "Datalog Viewer & PullDetector (2D/3D Trace)...",
		"m_cell_trace":      "Live Cell Tracing 2D/3D (Datalog Overlay)",
		"dl_dlg_title":      "Datalog Viewer, PullDetector & Live Cell Tracing 2D/3D",
		"dl_open_1":         "Open Log 1...",
		"dl_open_2":         "Compare Log 2...",
		"dl_demo":           "Demo (2 Logs)",
		"dl_play":           "Play",
		"dl_pause":          "Pause",
		"dl_zoom_in":        "Zoom +",
		"dl_zoom_out":       "Zoom -",
		"dl_reset":          "All",
		"dl_trace_on":       "Cell Tracing 2D/3D: ON",
		"dl_trace_off":      "Cell Tracing 2D/3D: OFF",
		"dl_save_dyno":      "Save Pull -> DynoLog",
		"dl_absorb_nn":      "Absorb -> Neural Engine",
		"dl_sidecars":       "Auto-Sidecars",
		"dl_no_log":         "No datalog loaded — open a CSV/Log or click Demo",
		"dl_channels_hdr":   "Channels (Click to toggle)",
		"dl_chart_hint":     "Click/Drag: Scrub Cursor (Live Cell Tracing 2D/3D) | Wheel: Zoom | RMB Drag: Pan",
		"dl_pulls_hdr":      "# |Gr| RPM Range | Boost| Torque/HP  | IAT | AFR |Knock| WOT | Status",
		"dl_no_pulls":       "No WOT pulls detected (Pedal >= 85% + sustained RPM rise).",
		"dl_neural_hdr":     "Neural Engine v3 Telemetry Absorption",
		"dl_risk_clean":     "No knock/lean risk cells detected in current maps.",
		"dl_err_parse":      "Error loading log: %v",
		"dl_dyno_saved":     "Saved to DynoLog: %.1f HP / %.0f Nm / %.2f bar",
		"dl_no_sidecars":    "No sidecar logs found next to the current binary/project.",
		"dl_sidecar_loaded": "Loaded %d sidecar log(s): %s",
	}

	esMap := map[string]string{
		"m_datalog_viewer":  "Visor de Datalogs y PullDetector (Rastro 2D/3D)...",
		"m_cell_trace":      "Live Cell Tracing 2D/3D (Superposición Datalog)",
		"dl_dlg_title":      "Visor de Datalogs, PullDetector y Live Cell Tracing 2D/3D",
		"dl_open_1":         "Abrir Log 1...",
		"dl_open_2":         "Comparar Log 2...",
		"dl_demo":           "Demo (2 Logs)",
		"dl_play":           "Reproducir",
		"dl_pause":          "Pausa",
		"dl_zoom_in":        "Zoom +",
		"dl_zoom_out":       "Zoom -",
		"dl_reset":          "Todo",
		"dl_trace_on":       "Cell Tracing 2D/3D: ON",
		"dl_trace_off":      "Cell Tracing 2D/3D: OFF",
		"dl_save_dyno":      "Guardar -> DynoLog",
		"dl_absorb_nn":      "Absorber -> Motor Neuronal",
		"dl_sidecars":       "Auto-Sidecars",
		"dl_no_log":         "Sin datalog cargado — abre un CSV/Log o pulsa Demo",
		"dl_channels_hdr":   "Canales (Clic para mostrar)",
		"dl_chart_hint":     "Clic/Arrastra: Cursor (Cell Tracing 2D/3D) | Rueda: Zoom | Botón Der.: Mover",
		"dl_pulls_hdr":      "# |M.| RPM Rango | Boost| Par / HP   | IAT | AFR |Picad| WOT | Estado",
		"dl_no_pulls":       "No se detectaron lanzadas WOT (Pedal >= 85% + subida sostenida de RPM).",
		"dl_neural_hdr":     "Motor Neuronal v3: Absorción de Telemetría",
		"dl_risk_clean":     "Sin celdas críticas de picado/mezcla pobre en los mapas actuales.",
		"dl_err_parse":      "Error al cargar datalog: %v",
		"dl_dyno_saved":     "Guardado en DynoLog: %.1f HP / %.0f Nm / %.2f bar",
		"dl_no_sidecars":    "No se encontraron logs sidecar junto al binario/proyecto actual.",
		"dl_sidecar_loaded": "Cargado(s) %d log(s) sidecar: %s",
	}

	overrides := map[string]map[string]string{
		"es": esMap,
		"de": {
			"m_datalog_viewer": "Datalog-Viewer & PullDetector (2D/3D Trace)...",
			"m_cell_trace":     "Live Cell Tracing 2D/3D (Datalog-Overlay)",
			"dl_open_1":        "Log 1 öffnen...",
			"dl_open_2":        "Log 2 vergleichen...",
			"dl_absorb_nn":     "In Neural Engine einspeisen",
			"dl_neural_hdr":    "Neural Engine v3 Telemetrie-Aufnahme",
		},
		"fr": {
			"m_datalog_viewer": "Visionneuse Datalog & PullDetector (2D/3D)...",
			"m_cell_trace":     "Suivi Cellules 2D/3D en Direct (Datalog)",
			"dl_open_1":        "Ouvrir Log 1...",
			"dl_open_2":        "Comparer Log 2...",
			"dl_absorb_nn":     "Absorber -> Moteur Neuronal",
			"dl_neural_hdr":    "Moteur Neuronal v3 Absorption Télémétrie",
		},
		"it": {
			"m_datalog_viewer": "Visualizzatore Datalog & PullDetector (2D/3D)...",
			"m_cell_trace":     "Tracciamento Celle Live 2D/3D (Datalog)",
			"dl_open_1":        "Apri Log 1...",
			"dl_open_2":        "Confronta Log 2...",
			"dl_absorb_nn":     "Assorbi -> Motore Neurale",
		},
		"pt": {
			"m_datalog_viewer": "Visualizador de Datalogs & PullDetector (2D/3D)...",
			"m_cell_trace":     "Rastreamento de Células 2D/3D (Datalog)",
			"dl_open_1":        "Abrir Log 1...",
			"dl_open_2":        "Comparar Log 2...",
			"dl_absorb_nn":     "Absorver -> Motor Neural",
		},
		"ru": {
			"m_datalog_viewer": "Просмотр логов и PullDetector (2D/3D)...",
			"m_cell_trace":     "Живая трассировка ячеек 2D/3D (Лог)",
		},
		"pl": {
			"m_datalog_viewer": "Przeglądarka Datalogów i PullDetector (2D/3D)...",
			"m_cell_trace":     "Śledzenie komórek 2D/3D na żywo (Datalog)",
		},
		"tr": {
			"m_datalog_viewer": "Datalog Görüntüleyici & PullDetector (2D/3D)...",
			"m_cell_trace":     "Canlı Hücre İzleme 2D/3D (Datalog)",
		},
		"zh": {
			"m_datalog_viewer": "数据日志查看器与拉缸检测 (2D/3D 追踪)...",
			"m_cell_trace":     "实时 2D/3D 单元格追踪 (日志叠加)",
		},
		"ja": {
			"m_datalog_viewer": "データログビューア＆プル検出 (2D/3D トレース)...",
			"m_cell_trace":     "ライブ 2D/3D セルトレーシング (ログ重畳)",
		},
		"ko": {
			"m_datalog_viewer": "데이터로그 뷰어 & 풀 감지기 (2D/3D 추적)...",
			"m_cell_trace":     "실시간 2D/3D 셀 트레이싱 (로그 오버레이)",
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
