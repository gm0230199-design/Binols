//go:build windows

// Full 36-language i18n keys for Fase 6 (56-Tool AI Agent Toolkit + Live Token/Cost Chip,
// 1-Click Bosch German DAMOS Translator + Explorer Display Modes, Local Catalog MinHash
// TwinFinder & LEGION Consensus Miner -> Neural Engine v3 LoRA).
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package main

func init() {
	baseEn := map[string]string{
		"m_consensus_hub":  "TwinFinder & LEGION Consensus -> Neural v3...",
		"m_damos_tr_1c":    "1-Click Bosch DAMOS Translator (Offline)",
		"m_damos_mode":     "Explorer Display: ID / Translated / Both",
		"m_ai_tools":       "AI Agent Toolkit (56 Deterministic Tools)...",
		"con_dlg_title":    "Local Library TwinFinder & LEGION Consensus Miner -> Neural v3",
		"con_scan_dir":     "Scan Folder...",
		"con_demo":         "Workshop Demo (5)",
		"con_mine":         "Mine Consensus",
		"con_apply":        "Apply Consensus (Safe)",
		"con_train_nn":     "Train Neural Engine (LoRA)",
		"con_cluster_all":  "Cluster: All",
		"con_mined_fmt":    "Mined %d project(s) -> %d cluster(s), %d consensus map(s)",
		"con_min_lbl":      "Min. Consensus:",
		"con_twins_hdr":    "TwinFinder MinHash Projects",
		"con_maps_hdr":     "Tier       | Agree | Sup | Intent  | Addr   | Mean Δ ± σ         | Map",
		"con_neural_hdr":   "Neural Engine v3 LoRA Consensus Training (Anonymous Schema v2)",
		"con_neural_idle":  "Click 'Train Neural Engine (LoRA)' to absorb validated consensus maps (>= Min. Consensus) into your local LoRA adapter.",
		"con_scan_done":    "Indexed %s (+%d new, %d upd, total %d)",
		"con_none_eligible": "No consensus maps meet the minimum threshold.",
		"con_applied_fmt":  "Applied consensus: %d map(s), %d cell(s) updated",
		"ait_dlg_title":    "Deterministic AI Agent Toolkit (56 Tools) & Live Cost",
		"ait_cat_cycle":    "Category: All (56)",
		"ait_cat_all":      "Category: All",
		"ait_run_tool":     "Run Selected Tool",
		"ait_pol_ask":      "Mode: Ask Always",
		"ait_pol_plan":     "Mode: Plan Only",
		"ait_pol_snap":     "Mode: Auto-Snapshot",
		"ait_damos_1c":     "1-Click DAMOS Translate",
		"ait_list_hdr":     "Cat       | Tool Name",
		"ait_out_hdr":      "Deterministic Tool Output",
		"damos_no_ecu":     "Open an A2L/OLS/XDF or detect maps first to translate DAMOS.",
		"damos_done_fmt":   "DAMOS 1-Click translated %d map(s) offline [%s]",
		"damos_mode_id":    "Technical ID",
		"damos_mode_tr":    "Translated",
		"damos_mode_both":  "ID + Translated",
		"damos_mode_fmt":   "Map Explorer display: %s",
	}

	esMap := map[string]string{
		"m_consensus_hub":  "Biblioteca TwinFinder y Consenso LEGION -> Motor Neuronal...",
		"m_damos_tr_1c":    "Traductor DAMOS Bosch 1-Clic (Offline)",
		"m_damos_mode":     "Explorador: Alternar ID / Traducido / Ambos",
		"m_ai_tools":       "Agente IA: 56 Herramientas Deterministas y Coste...",
		"con_dlg_title":    "Biblioteca Local TwinFinder y Minero de Consenso LEGION -> Motor Neuronal v3",
		"con_scan_dir":     "Escanear carpeta...",
		"con_demo":         "Demo Taller (5 Proy.)",
		"con_mine":         "Minar Consenso",
		"con_apply":        "Aplicar Consenso (Seguro)",
		"con_train_nn":     "Entrenar Motor Neuronal (LoRA)",
		"con_cluster_all":  "Clúster: Todos",
		"con_mined_fmt":    "Minados %d proyecto(s) -> %d clúster(es), %d mapa(s) consenso",
		"con_min_lbl":      "Consenso mín.:",
		"con_twins_hdr":    "Proyectos Gemelos (MinHash TwinFinder)",
		"con_maps_hdr":     "Nivel      | Acuer.| Sup | Intenc. | Dir.   | Δ Medio ± σ        | Mapa",
		"con_neural_hdr":   "Motor Neuronal v3: Entrenamiento LoRA desde Consenso (Esquema Anónimo v2)",
		"con_neural_idle":  "Pulsa 'Entrenar Motor Neuronal (LoRA)' para absorber los mapas validados por consenso en tu adaptador LoRA local.",
		"con_scan_done":    "Indexado %s (+%d nuevos, %d act., total %d)",
		"con_none_eligible": "Ningún mapa cumple el umbral mínimo de consenso.",
		"con_applied_fmt":  "Consenso aplicado: %d mapa(s), %d celda(s) actualizadas",
		"ait_dlg_title":    "Agente IA Determinista (56 Herramientas) y Coste en Vivo",
		"ait_cat_cycle":    "Categoría: Todas (56)",
		"ait_cat_all":      "Categoría: Todas",
		"ait_run_tool":     "Ejecutar Herramienta",
		"ait_pol_ask":      "Modo: Preguntar",
		"ait_pol_plan":     "Modo: Solo Planificar",
		"ait_pol_snap":     "Modo: Auto-Snapshot",
		"ait_damos_1c":     "Traducir DAMOS 1-Clic",
		"ait_list_hdr":     "Cat.      | Herramienta",
		"ait_out_hdr":      "Salida Determinista de Herramienta",
		"damos_no_ecu":     "Abre un A2L/OLS/XDF o detecta mapas primero para traducir DAMOS.",
		"damos_done_fmt":   "DAMOS 1-Clic tradujo %d mapa(s) offline [%s]",
		"damos_mode_id":    "ID técnico corto",
		"damos_mode_tr":    "Nombre traducido",
		"damos_mode_both":  "ID + Traducido",
		"damos_mode_fmt":   "Vista del explorador: %s",
	}

	overrides := map[string]map[string]string{
		"es": esMap,
		"de": {
			"m_consensus_hub": "TwinFinder & LEGION Konsens -> Neural v3...",
			"m_damos_tr_1c":   "1-Klick Bosch DAMOS Übersetzer (Offline)",
			"m_ai_tools":      "KI-Agent Toolkit (56 deterministische Tools)...",
			"con_train_nn":    "Neural Engine trainieren (LoRA)",
		},
		"fr": {
			"m_consensus_hub": "TwinFinder & Consensus LEGION -> Neural v3...",
			"m_damos_tr_1c":   "Traducteur DAMOS Bosch 1-Clic (Hors-ligne)",
			"m_ai_tools":      "Boîte à Outils IA (56 outils déterministes)...",
			"con_train_nn":    "Entraîner Moteur Neuronal (LoRA)",
		},
		"it": {
			"m_consensus_hub": "TwinFinder & Consenso LEGION -> Neural v3...",
			"m_damos_tr_1c":   "Traduttore DAMOS Bosch 1-Clic (Offline)",
			"m_ai_tools":      "Toolkit Agente IA (56 strumenti)...",
		},
		"pt": {
			"m_consensus_hub": "TwinFinder & Consenso LEGION -> Neural v3...",
			"m_damos_tr_1c":   "Tradutor DAMOS Bosch 1-Clique (Offline)",
			"m_ai_tools":      "Toolkit Agente IA (56 ferramentas)...",
		},
		"ru": {
			"m_consensus_hub": "TwinFinder и Консенсус LEGION -> Neural v3...",
			"m_damos_tr_1c":   "Переводчик DAMOS Bosch в 1 клик (Офлайн)",
			"m_ai_tools":      "Инструменты ИИ-агента (56 инструментов)...",
		},
		"zh": {
			"m_consensus_hub": "TwinFinder 与 LEGION 共识 -> 神经网络 v3...",
			"m_damos_tr_1c":   "一键博世 DAMOS 翻译器 (离线)",
			"m_ai_tools":      "AI 智能体工具箱 (56 个确定性工具)...",
		},
		"ja": {
			"m_consensus_hub": "TwinFinder & LEGION コンセンサス -> Neural v3...",
			"m_damos_tr_1c":   "ワンクリック Bosch DAMOS 翻訳 (オフライン)",
			"m_ai_tools":      "AI エージェントツール (56 ツール)...",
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
