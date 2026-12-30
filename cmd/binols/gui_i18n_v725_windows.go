//go:build windows

// Full 36-language i18n keys for Binols 7.2.5 (file dialogs, DAMOS .dam, CSV map packs,
// Hexdump Pro, 3D selection/editing, Project DB auto-detection, and complete Italian/EU pp_* labels).
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package main

func init() {
	baseEn := map[string]string{
		"ctx_hex_open_2d":      "Open map in 2D Table",
		"ctx_hex_open_pin":     "Open map in floating window (Pin)",
		"ctx_hex_sel_block":    "Selection mode: Block (rows×cols)",
		"ctx_hex_sel_linear":   "Selection mode: Linear (stream)",
		"ctx_pill_props":       "Props (F2)",
		"ecu_generic":          "Generic ECU",
		"hex_pill_block":       "Block",
		"hex_pill_linear":      "Linear",
		"st_hex_block_sel":     "Hexdump block %dx%d (%d cells) — type value, +/-, Shift+/-, Alt+Wheel or Enter",
		"st_hex_cell_direct":   "Hexdump cell 0x%06X — type value, +/-, Alt+Wheel, double-click or Enter",
		"st_hex_delta_ok":      "Hexdump %s: %+d applied (%d cells)",
		"st_hex_sel_mode_blk":  "Hexdump selection: Block (rows × columns)",
		"st_hex_sel_mode_lin":  "Hexdump selection: Linear (continuous)",
		"dlg_exp_a2l":          "Export definitions to A2L (.a2l)",
		"dlg_exp_csv":          "Export map table to CSV",
		"dlg_exp_xdf":          "Export Map Pack (.xdf)",
		"dlg_exp_xlsx":         "Export project to Excel (.xlsx)",
		"dlg_imp_ols":          "Import WinOLS (.ols/.olsx/.kp/.olc), DAMOS (.dam), CSV or ZIP",
		"dlg_load_cs_plugin":   "Select Checksum plugin (.json)",
		"dlg_open_bin":         "Open ECU Binary Image, OLS/OLSX or ZIP",
		"dlg_open_def":         "Open ECU Definition (A2L, DAMOS .dam, XDF, OLS, KP, CSV, ZIP)",
		"dlg_save_bin_as":      "Save binary as...",
		"flt_a2l_dam":          "ASAP2 / DAMOS (*.a2l;*.dam)",
		"flt_all":              "All Files (*.*)",
		"flt_bin_raw":          "Raw Binary (*.bin)",
		"flt_bpatch":           "Binols Patch (*.bpatch)",
		"flt_bproj":            "Binols Project (*.bproj)",
		"flt_btheme":           "Binols Theme (*.btheme)",
		"flt_cs_plugin":        "Checksum Plugin JSON (*.json)",
		"flt_csv":              "CSV Files (*.csv)",
		"flt_csv_mappack":      "CSV Map Pack (*.csv)",
		"flt_ecu_bin":          "ECU Binary (*.bin;*.ori;*.mod;*.hex;*.s19)",
		"flt_ecu_defs":         "ECU Definitions (*.a2l;*.dam;*.xdf;*.ols;*.olsx;*.kp;*.olc;*.csv;*.zip)",
		"flt_ecu_imgs":         "ECU Images (*.bin;*.hex;*.s19;*.ori;*.mod;*.ols;*.olsx;*.zip)",
		"flt_html_rep":         "Printable HTML Report (*.html)",
		"flt_json_patch":       "JSON Patch (*.rxpatch;*.json)",
		"flt_maplist_all":      "Map List (*.csv;*.json)",
		"flt_maplist_csv":      "CSV Map List (*.csv)",
		"flt_maplist_json":     "JSON Map List (*.json)",
		"flt_patches":          "Patches (*.bpatch;*.rxpatch;*.rxpack;*.json)",
		"flt_themes":           "Themes (*.btheme;*.rx14theme;*.json)",
		"flt_winols_all":       "WinOLS / DAMOS / CSV (*.ols;*.olsx;*.kp;*.olc;*.dam;*.csv;*.zip)",
		"flt_winols_proj":      "WinOLS Project (*.ols;*.olsx)",
		"flt_xlsx":             "Excel Workbook (*.xlsx)",
		"flt_zip":              "ZIP Archive (*.zip)",
		"hud_3d_hint_pro":      "Click: select | Ctrl+Drag: select area | Shift+Drag / +/- / Enter: edit Z | Drag: orbit | Wheel: zoom",
		"sim_proj_imp_maps":    "Import maps & metadata onto this file",
		"sim_proj_new":         "Create new project (Project Properties)",
		"sim_proj_open":        "Open existing project: %s",
		"st_3d_sel_area":       "3D selection: %d cell(s) — Shift+Drag, +/-, Enter or Shift+5 to edit Z",
		"st_select_map_mark":   "Select a map first to mark or unmark.",
		"st_sim_proj_imported": "Imported maps & metadata from similar project: %s",
	}

	overrides := map[string]map[string]string{
		"es": {
			"ctx_hex_open_2d":      "Abrir mapa en Tabla 2D",
			"ctx_hex_open_pin":     "Abrir mapa en ventana flotante (Pin)",
			"ctx_hex_sel_block":    "Modo selección: Bloque (filas×cols)",
			"ctx_hex_sel_linear":   "Modo selección: Lineal (continuo)",
			"ctx_pill_props":       "Props (F2)",
			"ecu_generic":          "ECU Genérica",
			"hex_pill_block":       "Bloque",
			"hex_pill_linear":      "Lineal",
			"st_hex_block_sel":     "Hexdump bloque %dx%d (%d celdas) — teclea valor, +/-, Shift+/-, Alt+Rueda o Enter",
			"st_hex_cell_direct":   "Hexdump celda 0x%06X — teclea valor, +/-, Alt+Rueda, doble clic o Enter",
			"st_hex_delta_ok":      "Hexdump %s: ajuste %+d aplicado (%d celdas)",
			"st_hex_sel_mode_blk":  "Selección Hexdump: Bloque (filas × columnas)",
			"st_hex_sel_mode_lin":  "Selección Hexdump: Lineal (continuo)",
			"dlg_exp_a2l":          "Exportar definiciones a A2L (.a2l)",
			"dlg_exp_csv":          "Exportar tabla de mapas a CSV",
			"dlg_exp_xdf":          "Exportar Map Pack (.xdf)",
			"dlg_exp_xlsx":         "Exportar proyecto a Excel (.xlsx)",
			"dlg_imp_ols":          "Importar WinOLS (.ols/.olsx/.kp/.olc), DAMOS (.dam), CSV o ZIP",
			"dlg_load_cs_plugin":   "Seleccionar plugin Checksum (.json)",
			"dlg_open_bin":         "Abrir imagen binaria ECU, OLS/OLSX o ZIP",
			"dlg_open_def":         "Abrir definición ECU (A2L, DAMOS .dam, XDF, OLS, KP, CSV, ZIP)",
			"dlg_save_bin_as":      "Guardar binario como...",
			"flt_a2l_dam":          "ASAP2 / DAMOS (*.a2l;*.dam)",
			"flt_all":              "Todos los archivos (*.*)",
			"flt_bin_raw":          "Binario crudo (*.bin)",
			"flt_bpatch":           "Parche Binols (*.bpatch)",
			"flt_bproj":            "Proyecto Binols (*.bproj)",
			"flt_btheme":           "Tema Binols (*.btheme)",
			"flt_cs_plugin":        "Plugin Checksum JSON (*.json)",
			"flt_csv":              "Archivos CSV (*.csv)",
			"flt_csv_mappack":      "Map Pack CSV (*.csv)",
			"flt_ecu_bin":          "Binario ECU (*.bin;*.ori;*.mod;*.hex;*.s19)",
			"flt_ecu_defs":         "Definiciones ECU (*.a2l;*.dam;*.xdf;*.ols;*.olsx;*.kp;*.olc;*.csv;*.zip)",
			"flt_ecu_imgs":         "Imágenes ECU (*.bin;*.hex;*.s19;*.ori;*.mod;*.ols;*.olsx;*.zip)",
			"flt_html_rep":         "Informe HTML imprimible (*.html)",
			"flt_json_patch":       "Parche JSON (*.rxpatch;*.json)",
			"flt_maplist_all":      "Lista de mapas (*.csv;*.json)",
			"flt_maplist_csv":      "Lista de mapas CSV (*.csv)",
			"flt_maplist_json":     "Lista de mapas JSON (*.json)",
			"flt_patches":          "Parches (*.bpatch;*.rxpatch;*.rxpack;*.json)",
			"flt_themes":           "Temas (*.btheme;*.rx14theme;*.json)",
			"flt_winols_all":       "WinOLS / DAMOS / CSV (*.ols;*.olsx;*.kp;*.olc;*.dam;*.csv;*.zip)",
			"flt_winols_proj":      "Proyecto WinOLS (*.ols;*.olsx)",
			"flt_xlsx":             "Libro Excel (*.xlsx)",
			"flt_zip":              "Archivo ZIP (*.zip)",
			"hud_3d_hint_pro":      "Clic: seleccionar | Ctrl+Arrastrar: área | Shift+Arrastrar / +/- / Enter: editar Z | Arrastrar: rotar",
			"sim_proj_imp_maps":    "Importar mapas y metadatos sobre este archivo",
			"sim_proj_new":         "Crear nuevo proyecto (Propiedades del Proyecto)",
			"sim_proj_open":        "Abrir proyecto existente: %s",
			"st_3d_sel_area":       "Selección 3D: %d celda(s) — Shift+Arrastrar, +/-, Enter o Shift+5 para editar Z",
			"st_select_map_mark":   "Selecciona primero un mapa para marcar o desmarcar.",
			"st_sim_proj_imported": "Mapas y metadatos importados desde proyecto similar: %s",
		},
		"it": {
			"ctx_hex_open_2d":      "Apri mappa in Tabella 2D",
			"ctx_hex_open_pin":     "Apri mappa in finestra mobile (Pin)",
			"ctx_pill_props":       "Props (F2)",
			"ecu_generic":          "ECU Generica",
			"hex_pill_block":       "Blocco",
			"hex_pill_linear":      "Lineare",
			"dlg_open_bin":         "Apri immagine binaria ECU, OLS/OLSX o ZIP",
			"dlg_open_def":         "Apri definizione ECU (A2L, DAMOS .dam, XDF, OLS, KP, CSV, ZIP)",
			"dlg_save_bin_as":      "Salva binario con nome...",
			"flt_all":              "Tutti i file (*.*)",
			"flt_bproj":            "Progetto Binols (*.bproj)",
			"flt_ecu_defs":         "Definizioni ECU (*.a2l;*.dam;*.xdf;*.ols;*.olsx;*.kp;*.olc;*.csv;*.zip)",
			"flt_ecu_imgs":         "Immagini ECU (*.bin;*.hex;*.s19;*.ori;*.mod;*.ols;*.olsx;*.zip)",
			"hud_3d_hint_pro":      "Clic: seleziona | Ctrl+Trascina: area | Shift+Trascina / +/- / Invio: modifica Z | Trascina: ruota",
			"sim_proj_imp_maps":    "Importa mappe e metadati su questo file",
			"sim_proj_new":         "Crea nuovo progetto (Proprietà progetto)",
			"sim_proj_open":        "Apri progetto esistente: %s",
			// Completar todas las etiquetas de Project Properties en italiano (T12 / JHONNY)
			"pp_dlg_title":         "Proprietà del Progetto",
			"pp_tab_veh":           "Veicolo & ECU",
			"pp_tab_crm":           "Cliente & Officina",
			"pp_tab_notes":         "Integrità & Note",
			"pp_vehicle":           "Veicolo:",
			"pp_engine":            "Motore / Carburante:",
			"pp_power_hp_kw":       "Potenza (CV / kW):",
			"pp_torque_disp":       "Coppia (Nm) / Cilindrata:",
			"pp_emis_status":       "Normativa / Stato:",
			"pp_ecu_type":          "ECU (auto):",
			"pp_ecu_prod":          "N. Prod. ECU:",
			"pp_hw_sw":             "HW / SW:",
			"pp_cust_name":         "Cliente:",
			"pp_cust_id":           "ID Cliente:",
			"pp_license":           "Targa / Licenza:",
			"pp_vin":               "Telaio (VIN):",
			"pp_author":            "Autore / Officina:",
			"pp_user_fields":       "Campi personalizzati (1–6):",
			"pp_user_n":            "Campo %d:",
			"pp_notes":             "Note:",
			"pp_integrity_hdr":     "Integrità binaria (Somma 8-bit, CRC32/CVN, Versioni):",
			"pp_on_import_on":      "All'import: ON",
			"pp_on_import_off":     "All'import: OFF",
			"pp_btn_save":          "Salva metadati",
		},
		"de": {
			"dlg_open_bin":      "ECU-Binärdatei, OLS/OLSX oder ZIP öffnen",
			"dlg_open_def":      "ECU-Definition öffnen (A2L, DAMOS .dam, XDF, OLS, KP, CSV, ZIP)",
			"dlg_save_bin_as":   "Binärdatei speichern unter...",
			"flt_all":           "Alle Dateien (*.*)",
			"sim_proj_imp_maps": "Kennfelder & Metadaten auf diese Datei übertragen",
			"sim_proj_new":      "Neues Projekt erstellen (Projekteigenschaften)",
			"sim_proj_open":     "Vorhandenes Projekt öffnen: %s",
		},
		"fr": {
			"dlg_open_bin":      "Ouvrir image binaire ECU, OLS/OLSX ou ZIP",
			"dlg_open_def":      "Ouvrir définition ECU (A2L, DAMOS .dam, XDF, OLS, KP, CSV, ZIP)",
			"dlg_save_bin_as":   "Enregistrer le binaire sous...",
			"flt_all":           "Tous les fichiers (*.*)",
			"sim_proj_imp_maps": "Importer les cartes et métadonnées sur ce fichier",
			"sim_proj_new":      "Créer un nouveau projet (Propriétés du projet)",
			"sim_proj_open":     "Ouvrir le projet existant : %s",
		},
		"pl": {
			"dlg_open_bin":      "Otwórz obraz binarny ECU, OLS/OLSX lub ZIP",
			"dlg_open_def":      "Otwórz definicję ECU (A2L, DAMOS .dam, XDF, OLS, KP, CSV, ZIP)",
			"dlg_save_bin_as":   "Zapisz plik binarny jako...",
			"flt_all":           "Wszystkie pliki (*.*)",
			"sim_proj_imp_maps": "Importuj mapy i metadane do tego pliku",
			"sim_proj_new":      "Utwórz nowy projekt (Właściwości projektu)",
			"sim_proj_open":     "Otwórz istniejący projekt: %s",
		},
	}

	// Clarificar el nombre de Propiedades del Mapa en el menú/contextual (T5)
	mapPropsClean := map[string]string{
		"en": "Map Properties (F2 / K)...",
		"es": "Propiedades del mapa (F2 / K)...",
		"de": "Kennfeldeigenschaften (F2 / K)...",
		"fr": "Propriétés de la carte (F2 / K)...",
		"it": "Proprietà mappa (F2 / K)...",
		"pl": "Właściwości mapy (F2 / K)...",
		"pt": "Propriedades do mapa (F2 / K)...",
	}

	for _, lang := range supportedLangs {
		tbl, ok := i18nTable[lang.Code]
		if !ok {
			tbl = map[string]string{}
			i18nTable[lang.Code] = tbl
		}
		for k, v := range baseEn {
			tbl[k] = v
		}
		if ov, has := overrides[lang.Code]; has {
			for k, v := range ov {
				tbl[k] = v
			}
		}
		if mp, has := mapPropsClean[lang.Code]; has {
			tbl["map_props"] = mp
		}
	}
}
