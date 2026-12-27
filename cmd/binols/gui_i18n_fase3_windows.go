//go:build windows

// Full 36-language i18n keys for Fase 3 (Offline DTC Manager, 1-Click Tuning Recipes Catalog,
// Extended ECU Checksums & TriCore RSA, OBD Read Unlock, Porsche/Continental BCM 16 KB,
// and optional legal BYO 32-bit DLL bridge binols-chk32).
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package main

func init() {
	baseEn := map[string]string{
		// Toolbar shortcuts + Offline DTC Manager
		"tb_dtc":           "DTC Off",
		"tb_modules":       "ECU Modules",
		"m_dtc_manager":    "Offline ECU DTC Manager...",
		"dtc_dlg_title":    "Offline ECU DTC Manager",
		"dtc_search_lbl":   "Filter DTC:",
		"dtc_btn_rescan":   "Rescan ROM",
		"dtc_btn_toggle":   "Toggle ON / OFF",
		"dtc_btn_alloff":   "All OFF (Filtered)",
		"dtc_btn_restore":  "Restore Original",
		"dtc_btn_export":   "Export CSV...",
		"dtc_none_found":   "No SAE J2012 DTC table detected in current ROM.",
		"dtc_found_fmt":    "Detected %d DTC(s) [%s | %s]",
		"dtc_summary_fmt":  "Total: %d  |  Active: %d  |  Disabled: %d  |  Modified: %d  |  %s (%s)",
		"dtc_list_hdr":     "Code   | Hex    | State | Mode      | Addr     | Description",
		"dtc_op_alloff":    "Disable Filtered DTCs",
		"dtc_disabled_fmt": "Disabled %d DTC(s) cleanly.",
		"dtc_restored_fmt": "Restored %d DTC(s) to factory state.",
		"dtc_grp_all":      "All",
		"dtc_grp_egr":      "EGR",
		"dtc_grp_dpf":      "DPF/FAP",
		"dtc_grp_scr":      "SCR/AdBlue",
		"dtc_grp_cat":      "Cat/O2",
		"dtc_grp_swirl":    "Swirl",
		"dtc_grp_tva":      "TVA",
		"dtc_grp_maf":      "MAF",
		"dtc_grp_sapevap":  "SAP/EVAP",
		"dtc_grp_immo":     "IMMO/Trq",

		// 17-Module ECU Identification & Removal Suite
		"m_recipes_hub":       "ECU OFF Modules (EGR/DPF/SCR/VMAX)...",
		"rec_dlg_title":       "ECU Identification & Removal Suite (17 Modules)",
		"rec_egr":             "EGR Off",
		"rec_dpf":             "DPF / FAP Off",
		"rec_scr":             "SCR / AdBlue Off",
		"rec_decat":           "Decat / Cat Off",
		"rec_swirl":           "Swirl Flaps Off",
		"rec_tva":             "TVA / Intake Flap Off",
		"rec_sap":             "SAP Secondary Air Off",
		"rec_evap":            "EVAP / Canister Off",
		"rec_maf":             "MAF Off (Alpha-N)",
		"rec_hotstart":        "Hot-Start Fix (TDI)",
		"rec_vmax":            "VMAX Speed Limiter",
		"rec_nmax":            "NMAX RPM Limiter",
		"rec_hardcut":         "Hardcut / Popcorn",
		"rec_pops":            "Pops & Bangs (Overrun)",
		"rec_trqmon":          "Torque Monitor Off",
		"rec_startstop":       "Start-Stop Off",
		"rec_immo_obd":        "IMMO / OBD Unlock",
		"rec_param_lbl":       "Target:",
		"rec_param_short":     "Target",
		"rec_btn_analyze":     "Analyze",
		"rec_btn_scanall":     "Scan All (17)",
		"rec_btn_inspect":     "Jump to Map/Hex",
		"rec_incl_dtc":        "Also disable linked DTCs",
		"rec_btn_apply":       "Apply + Checksum (Safe)",
		"rec_found_fmt":       "%s: %d candidate(s), %d linked active DTC(s)",
		"rec_scanall_fmt":     "3-layer scan ready: %d candidate(s) across %d/%d modules",
		"rec_nothing_sel":     "No candidate maps or linked DTCs selected.",
		"rec_applied_fmt":     "Applied %s: %d map(s), %d B, %d DTC(s) OFF.",
		"rec_applied_cks_fmt": "Applied %s: %d map(s), %d B, %d DTC(s) OFF, %d checksum(s) OK.",
		"rec_list_hdr":        "Sel | Src    | Addr     | Map / Switch          | Dims  | Current      | Target       | Reason",
		"rec_empty_hint":      "No candidates found in A2L, binary patterns, or Neural Engine for this module.",
		"rec_mod_hdr":         "ECU Modules",
		"rec_no_bin":          "No binary",
		"rec_3layer_badge":    "A2L + Binary Scanner + Neural v3",
		"rec_dtc_none":        "Active linked DTCs in ROM: 0",
		"rec_dtc_linked_fmt":  "Active linked DTCs (%d): %s",
		"rec_dtc_ref_fmt":     "Target module DTCs: %s",

		// Advanced ECU Suite (OBD Unlock, TriCore RSA, BCM 16 KB, BYO-DLL)
		"m_ecu_suite":     "ECU Suite: OBD Unlock, BCM & BYO-DLL...",
		"ecu_suite_title": "ECU Suite: OBD Unlock, TriCore, BCM & BYO-DLL",
		"ecu_tab_obd":     "OBD Unlock & TriCore RSA",
		"ecu_tab_bcm":     "Porsche / Continental BCM (16 KB)",
		"ecu_tab_byo":     "BYO 32-bit Plugins (binols-chk32)",
		"ecu_obd_scan":    "Scan OBD Unlock + TriCore",
		"ecu_obd_apply":   "Apply OBD Unlock (Safe)",
		"ecu_tc_fix":      "Fix TriCore / Ext Checksums",
		"ecu_obd_none":    "No locked OBD Read pattern ready to unlock.",
		"ecu_bcm_rom":     "Analyze Open ROM as BCM",
		"ecu_bcm_open":    "Open BCM 16 KB Dump...",
		"ecu_bcm_exp":     "Export BCM Report (.txt)",
		"ecu_bcm_hint":    "Or click 'Open BCM 16 KB Dump...' to inspect a Porsche/Continental DFlash file directly.",
		"ecu_byo_pick":    "Select Local DLL Folder...",
		"ecu_byo_ping":    "Test binols-chk32 Bridge",
		"ecu_byo_save":    "Save Plugin Folder",
		"ecu_byo_notice":  "ZERO proprietary DLLs are bundled in Binols. Point to your own licensed local WinOLS plugin folder.",
		"ecu_byo_saved":   "BYO plugin folder saved locally.",
	}

	esMap := map[string]string{
		"tb_dtc":           "DTC Off",
		"tb_modules":       "Módulos OFF",
		"m_dtc_manager":    "Gestor de DTCs Offline...",
		"dtc_dlg_title":    "Gestor de DTCs ECU 100 % Offline",
		"dtc_search_lbl":   "Filtrar DTC:",
		"dtc_btn_rescan":   "Re-escanear ROM",
		"dtc_btn_toggle":   "Alternar ON / OFF",
		"dtc_btn_alloff":   "Todo OFF (Filtrados)",
		"dtc_btn_restore":  "Restaurar original",
		"dtc_btn_export":   "Exportar CSV...",
		"dtc_none_found":   "No se detectó tabla de códigos SAE J2012 en la ROM actual.",
		"dtc_found_fmt":    "Detectados %d DTC(s) [%s | %s]",
		"dtc_summary_fmt":  "Total: %d  |  Activos: %d  |  Desactivados: %d  |  Modificados: %d  |  %s (%s)",
		"dtc_list_hdr":     "Código | Hex    | Est.  | Modo      | Dir.     | Descripción",
		"dtc_op_alloff":    "Desactivar DTCs filtrados",
		"dtc_disabled_fmt": "Desactivados %d DTC(s) correctamente.",
		"dtc_restored_fmt": "Restaurados %d DTC(s) al estado original.",
		"dtc_grp_all":      "Todos",
		"dtc_grp_egr":      "EGR",
		"dtc_grp_dpf":      "DPF/FAP",
		"dtc_grp_scr":      "SCR/AdBlue",
		"dtc_grp_cat":      "Cat/O2",
		"dtc_grp_swirl":    "Swirl",
		"dtc_grp_tva":      "TVA",
		"dtc_grp_maf":      "MAF",
		"dtc_grp_sapevap":  "SAP/EVAP",
		"dtc_grp_immo":     "IMMO/Par",

		"m_recipes_hub":       "Módulos ECU OFF (EGR/DPF/SCR/VMAX)...",
		"rec_dlg_title":       "Suite de Identificación y Eliminación de Módulos ECU (17)",
		"rec_egr":             "EGR Off",
		"rec_dpf":             "DPF / FAP Off",
		"rec_scr":             "SCR / AdBlue Off",
		"rec_decat":           "Decat / Cat Off",
		"rec_swirl":           "Swirl Flaps Off",
		"rec_tva":             "TVA / Mariposa Off",
		"rec_sap":             "SAP Aire Sec. Off",
		"rec_evap":            "EVAP / Canister Off",
		"rec_maf":             "MAF Off (Alfa-N)",
		"rec_hotstart":        "Hot-Start Fix (TDI)",
		"rec_vmax":            "Limitador VMAX",
		"rec_nmax":            "Limitador NMAX",
		"rec_hardcut":         "Hardcut / Popcorn",
		"rec_pops":            "Pops & Bangs",
		"rec_trqmon":          "Monitor de Par Off",
		"rec_startstop":       "Start-Stop Off",
		"rec_immo_obd":        "IMMO / OBD Unlock",
		"rec_param_lbl":       "Objetivo:",
		"rec_param_short":     "Objetivo",
		"rec_btn_analyze":     "Analizar",
		"rec_btn_scanall":     "Escanear todo",
		"rec_btn_inspect":     "Ver en Mapa/Hex",
		"rec_incl_dtc":        "Anular DTCs asociados",
		"rec_btn_apply":       "Aplicar + Checksum (Seguro)",
		"rec_found_fmt":       "%s: %d candidato(s), %d DTC(s) activos asociados",
		"rec_scanall_fmt":     "Escaneo 3-capas listo: %d candidato(s) en %d/%d módulos",
		"rec_nothing_sel":     "No hay mapas candidatos ni DTCs asociados seleccionados.",
		"rec_applied_fmt":     "Aplicada %s: %d mapa(s), %d B, %d DTC(s) OFF.",
		"rec_applied_cks_fmt": "Aplicado %s: %d mapa(s), %d B, %d DTC(s) OFF, %d checksum(s) OK.",
		"rec_list_hdr":        "Sel | Orig.  | Dir.     | Mapa / Switch         | Dims  | Actual       | Objetivo     | Motivo",
		"rec_empty_hint":      "No se hallaron candidatos en A2L, binario ni Motor Neuronal para este módulo.",
		"rec_mod_hdr":         "Módulos ECU",
		"rec_no_bin":          "Sin binario",
		"rec_3layer_badge":    "A2L + Binario Estructural + Motor Neuronal v3",
		"rec_dtc_none":        "DTCs vinculados activos en esta ROM: 0",
		"rec_dtc_linked_fmt":  "DTCs vinculados activos (%d): %s",
		"rec_dtc_ref_fmt":     "DTCs objetivo del módulo: %s",

		"m_ecu_suite":     "Suite ECU: OBD Unlock, BCM y BYO-DLL...",
		"ecu_suite_title": "Suite ECU: OBD Unlock, TriCore, BCM y BYO-DLL",
		"ecu_tab_obd":     "OBD Unlock y TriCore RSA",
		"ecu_tab_bcm":     "BCM Porsche / Continental (16 KB)",
		"ecu_tab_byo":     "Plugins BYO 32-bit (binols-chk32)",
		"ecu_obd_scan":    "Escanear OBD Unlock + TriCore",
		"ecu_obd_apply":   "Aplicar OBD Unlock (Seguro)",
		"ecu_tc_fix":      "Corregir Checksums TriCore / Ext",
		"ecu_obd_none":    "No hay patrón OBD Read bloqueado pendiente de desbloquear.",
		"ecu_bcm_rom":     "Analizar ROM abierta como BCM",
		"ecu_bcm_open":    "Abrir volcado BCM 16 KB...",
		"ecu_bcm_exp":     "Exportar informe BCM (.txt)",
		"ecu_bcm_hint":    "O pulsa 'Abrir volcado BCM 16 KB...' para inspeccionar un archivo DFlash Porsche/Continental.",
		"ecu_byo_pick":    "Elegir carpeta DLL local...",
		"ecu_byo_ping":    "Probar puente binols-chk32",
		"ecu_byo_save":    "Guardar carpeta plugins",
		"ecu_byo_notice":  "CERO DLLs propietarias embebidas en Binols. Apunta a tu propia carpeta local licenciada.",
		"ecu_byo_saved":   "Carpeta de plugins BYO guardada localmente.",
	}

	deMap := map[string]string{
		"m_dtc_manager":   "Offline ECU DTC-Manager...",
		"dtc_dlg_title":   "Offline ECU DTC-Manager",
		"dtc_search_lbl":  "DTC filtern:",
		"dtc_btn_rescan":  "ROM neu scannen",
		"dtc_btn_toggle":  "EIN / AUS umschalten",
		"dtc_btn_alloff":  "Alle AUS (Gefiltert)",
		"dtc_btn_restore": "Original wiederherstellen",
		"m_recipes_hub":   "1-Klick Tuning-Rezepte (EGR/DPF/VMAX)...",
		"rec_dlg_title":   "1-Klick Tuning-Rezepte Katalog",
		"rec_btn_analyze": "Rezept analysieren",
		"rec_btn_apply":   "Auswahl anwenden (Sicher)",
		"m_ecu_suite":     "ECU-Suite: OBD Unlock, BCM & BYO-DLL...",
		"ecu_suite_title": "ECU-Suite: OBD Unlock, TriCore, BCM & BYO-DLL",
	}

	frMap := map[string]string{
		"m_dtc_manager":   "Gestionnaire DTC ECU Hors-ligne...",
		"dtc_dlg_title":   "Gestionnaire DTC ECU Hors-ligne",
		"dtc_search_lbl":  "Filtrer DTC :",
		"dtc_btn_rescan":  "Rescanner ROM",
		"dtc_btn_toggle":  "Basculer ON / OFF",
		"dtc_btn_alloff":  "Tout OFF (Filtrés)",
		"dtc_btn_restore": "Restaurer l'original",
		"m_recipes_hub":   "Recettes 1-Clic (EGR/DPF/SCR/VMAX)...",
		"rec_dlg_title":   "Catalogue Recettes 1-Clic",
		"rec_btn_analyze": "Analyser la recette",
		"rec_btn_apply":   "Appliquer la sélection (Sûr)",
		"m_ecu_suite":     "Suite ECU : OBD Unlock, BCM & BYO-DLL...",
		"ecu_suite_title": "Suite ECU : OBD Unlock, TriCore, BCM & BYO-DLL",
	}

	ptMap := map[string]string{
		"m_dtc_manager":   "Gestor de DTCs ECU Offline...",
		"dtc_dlg_title":   "Gestor de DTCs ECU Offline",
		"dtc_search_lbl":  "Filtrar DTC:",
		"dtc_btn_rescan":  "Reescanear ROM",
		"dtc_btn_toggle":  "Alternar ON / OFF",
		"dtc_btn_alloff":  "Tudo OFF (Filtrados)",
		"dtc_btn_restore": "Restaurar original",
		"m_recipes_hub":   "Receitas 1-Clique (EGR/DPF/VMAX)...",
		"rec_dlg_title":   "Catálogo de Receitas 1-Clique",
		"rec_btn_analyze": "Analisar receita",
		"rec_btn_apply":   "Aplicar seleção (Seguro)",
		"m_ecu_suite":     "Suite ECU: OBD Unlock, BCM e BYO-DLL...",
		"ecu_suite_title": "Suite ECU: OBD Unlock, TriCore, BCM e BYO-DLL",
	}

	itMap := map[string]string{
		"m_dtc_manager":   "Gestore DTC ECU Offline...",
		"dtc_dlg_title":   "Gestore DTC ECU Offline",
		"dtc_search_lbl":  "Filtra DTC:",
		"dtc_btn_rescan":  "Scansiona ROM",
		"dtc_btn_toggle":  "Commuta ON / OFF",
		"dtc_btn_alloff":  "Tutti OFF (Filtrati)",
		"dtc_btn_restore": "Ripristina originale",
		"m_recipes_hub":   "Ricette 1-Clic (EGR/DPF/VMAX)...",
		"rec_dlg_title":   "Catalogo Ricette 1-Clic",
		"rec_btn_analyze": "Analizza ricetta",
		"rec_btn_apply":   "Applica selezione (Sicuro)",
		"m_ecu_suite":     "Suite ECU: OBD Unlock, BCM e BYO-DLL...",
		"ecu_suite_title": "Suite ECU: OBD Unlock, TriCore, BCM e BYO-DLL",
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
		switch lang.Code {
		case "es":
			for k, v := range esMap {
				dst[k] = v
			}
		case "de":
			for k, v := range deMap {
				dst[k] = v
			}
		case "fr":
			for k, v := range frMap {
				dst[k] = v
			}
		case "pt":
			for k, v := range ptMap {
				dst[k] = v
			}
		case "it":
			for k, v := range itMap {
				dst[k] = v
			}
		}
	}
}
