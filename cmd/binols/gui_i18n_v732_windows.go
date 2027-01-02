//go:build windows

// Full 36-language i18n keys for Binols 7.3.2 community fixes & enhancements:
//   - Localized file open error messages (no Spanish leak in Italian/EU UI)
//   - ECU Identification & Calibration ID overview card (HW/SW/Upgrade/Spare/MCU/VIN)
//   - 2D/3D Background toggle & custom image selector
//   - Map Cell Size presets (75%..120%) & 2D <-> 3D quick switcher
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package main

func init() {
	baseEn := map[string]string{
		"err_open_fmt":      "Error opening %s",
		"ui_cell_size_lbl":  "Map Cell Size",
		"ui_bg2d3d_lbl":     "2D/3D Background",
		"bg2d3d_workshop":   "Workshop",
		"bg2d3d_off":        "Off",
		"bg2d3d_custom":     "Custom...",
		"flt_images":        "Images (*.png;*.jpg;*.jpeg)",
		"dlg_select_bg_img": "Select custom 2D/3D background image",
		"m_toggle_2d3d":     "Quick Toggle 2D <-> 3D",
		"m_bg2d3d_toggle":   "Show 2D/3D Background",
		"m_bg2d3d_custom":   "Change 2D/3D Background Image...",
		"tip_toggle_2d3d":   "Quickly switch between 2D view and 3D surface",
		"tip_view_orig":     "Preview Original file without altering edits (O)",
		"ecu_id_card_title": "ECU Identification & Calibration ID",
		"ecu_id_mcu":        "MCU / Arch:",
		"ecu_id_desc":       "ECU Family:",
		"ecu_id_hw":         "HW Number:",
		"ecu_id_sw":         "SW Version:",
		"ecu_id_sw_upg":     "SW Upgrade:",
		"ecu_id_spare":      "Spare PN:",
		"ecu_id_variant":    "Variant:",
		"ecu_id_vin":        "VIN:",
	}

	overrides := map[string]map[string]string{
		"es": {
			"err_open_fmt":      "Error al abrir %s",
			"ui_cell_size_lbl":  "Tamaño de celda",
			"ui_bg2d3d_lbl":     "Fondo 2D/3D",
			"bg2d3d_workshop":   "Taller",
			"bg2d3d_off":        "Desactivado",
			"bg2d3d_custom":     "Personalizado...",
			"flt_images":        "Imágenes (*.png;*.jpg;*.jpeg)",
			"dlg_select_bg_img": "Seleccionar imagen de fondo 2D/3D",
			"m_toggle_2d3d":     "Alternar rápido 2D ⇄ 3D",
			"m_bg2d3d_toggle":   "Fondo 2D/3D visible",
			"m_bg2d3d_custom":   "Cambiar imagen de fondo 2D/3D...",
			"tip_toggle_2d3d":   "Alternar rápidamente entre vista 2D y superficie 3D",
			"tip_view_orig":     "Vista previa del archivo Original sin alterar modificaciones (O)",
			"ecu_id_card_title": "Identificación ECU e ID de Calibración",
			"ecu_id_mcu":        "MCU / Arq.:",
			"ecu_id_desc":       "Familia ECU:",
			"ecu_id_hw":         "Nº Hardware:",
			"ecu_id_sw":         "Versión SW:",
			"ecu_id_sw_upg":     "SW Upgrade:",
			"ecu_id_spare":      "Spare PN:",
			"ecu_id_variant":    "Variante:",
			"ecu_id_vin":        "Bastidor (VIN):",
		},
		"it": {
			"err_open_fmt":      "Errore apertura %s",
			"ui_cell_size_lbl":  "Dimensione celle",
			"ui_bg2d3d_lbl":     "Sfondo 2D/3D",
			"bg2d3d_workshop":   "Officina",
			"bg2d3d_off":        "Disattivato",
			"bg2d3d_custom":     "Personalizza...",
			"flt_images":        "Immagini (*.png;*.jpg;*.jpeg)",
			"dlg_select_bg_img": "Seleziona immagine di sfondo 2D/3D",
			"m_toggle_2d3d":     "Cambio rapido 2D ⇄ 3D",
			"m_bg2d3d_toggle":   "Mostra sfondo 2D/3D",
			"m_bg2d3d_custom":   "Cambia immagine sfondo 2D/3D...",
			"tip_toggle_2d3d":   "Passa rapidamente tra vista 2D e superficie 3D",
			"tip_view_orig":     "Anteprima file Originale senza modificare i dati (O)",
			"ecu_id_card_title": "Identificazione ECU & ID Calibrazione",
			"ecu_id_mcu":        "MCU / Arch.:",
			"ecu_id_desc":       "Famiglia ECU:",
			"ecu_id_hw":         "HW Number:",
			"ecu_id_sw":         "Versione SW:",
			"ecu_id_sw_upg":     "SW Upgrade:",
			"ecu_id_spare":      "Ricambio PN:",
			"ecu_id_variant":    "Variante:",
			"ecu_id_vin":        "Telaio (VIN):",
		},
		"de": {
			"err_open_fmt":      "Fehler beim Öffnen von %s",
			"ui_cell_size_lbl":  "Zellengröße",
			"ui_bg2d3d_lbl":     "2D/3D-Hintergrund",
			"bg2d3d_workshop":   "Werkstatt",
			"bg2d3d_off":        "Aus",
			"bg2d3d_custom":     "Benutzerdef...",
			"flt_images":        "Bilder (*.png;*.jpg;*.jpeg)",
			"dlg_select_bg_img": "Benutzerdefiniertes 2D/3D-Hintergrundbild wählen",
			"m_toggle_2d3d":     "Schnellwechsel 2D ⇄ 3D",
			"m_bg2d3d_toggle":   "2D/3D-Hintergrund anzeigen",
			"m_bg2d3d_custom":   "2D/3D-Hintergrundbild ändern...",
			"tip_toggle_2d3d":   "Schnell zwischen 2D-Ansicht und 3D-Fläche wechseln",
			"tip_view_orig":     "Originaldatei vorschauen ohne Änderungen zu verlieren (O)",
			"ecu_id_card_title": "ECU-Identifikation & Kalibrierungs-ID",
			"ecu_id_mcu":        "MCU / Arch.:",
			"ecu_id_desc":       "ECU-Familie:",
			"ecu_id_hw":         "HW-Nummer:",
			"ecu_id_sw":         "SW-Version:",
			"ecu_id_sw_upg":     "SW-Upgrade:",
			"ecu_id_spare":      "Ersatzteil-Nr.:",
			"ecu_id_variant":    "Variante:",
			"ecu_id_vin":        "FIN (VIN):",
		},
		"fr": {
			"err_open_fmt":      "Erreur lors de l'ouverture de %s",
			"ui_cell_size_lbl":  "Taille des cellules",
			"ui_bg2d3d_lbl":     "Arrière-plan 2D/3D",
			"bg2d3d_workshop":   "Atelier",
			"bg2d3d_off":        "Désactivé",
			"bg2d3d_custom":     "Personnalisé...",
			"flt_images":        "Images (*.png;*.jpg;*.jpeg)",
			"dlg_select_bg_img": "Choisir une image d'arrière-plan 2D/3D",
			"m_toggle_2d3d":     "Basculer rapidement 2D ⇄ 3D",
			"m_bg2d3d_toggle":   "Afficher l'arrière-plan 2D/3D",
			"m_bg2d3d_custom":   "Changer l'image d'arrière-plan 2D/3D...",
			"tip_toggle_2d3d":   "Basculer rapidement entre la vue 2D et la surface 3D",
			"tip_view_orig":     "Aperçu du fichier d'origine sans altérer les modifications (O)",
			"ecu_id_card_title": "Identification ECU & ID Calibration",
			"ecu_id_mcu":        "MCU / Arch. :",
			"ecu_id_desc":       "Famille ECU :",
			"ecu_id_hw":         "N° Hardware :",
			"ecu_id_sw":         "Version SW :",
			"ecu_id_sw_upg":     "SW Upgrade :",
			"ecu_id_spare":      "Réf. pièce :",
			"ecu_id_variant":    "Variante :",
			"ecu_id_vin":        "VIN :",
		},
		"pl": {
			"err_open_fmt":      "Błąd otwierania %s",
			"ui_cell_size_lbl":  "Rozmiar komórek",
			"ui_bg2d3d_lbl":     "Tło 2D/3D",
			"bg2d3d_workshop":   "Warsztat",
			"bg2d3d_off":        "Wyłączone",
			"bg2d3d_custom":     "Własne...",
			"flt_images":        "Obrazy (*.png;*.jpg;*.jpeg)",
			"dlg_select_bg_img": "Wybierz własny obraz tła 2D/3D",
			"m_toggle_2d3d":     "Szybkie przełączanie 2D ⇄ 3D",
			"m_bg2d3d_toggle":   "Pokaż tło 2D/3D",
			"m_bg2d3d_custom":   "Zmień obraz tła 2D/3D...",
			"tip_toggle_2d3d":   "Szybko przełącz między widokiem 2D a powierzchnią 3D",
			"tip_view_orig":     "Podgląd oryginału bez utraty zmian (O)",
			"ecu_id_card_title": "Identyfikacja ECU i ID kalibracji",
			"ecu_id_mcu":        "MCU / Arch.:",
			"ecu_id_desc":       "Rodzina ECU:",
			"ecu_id_hw":         "Numer HW:",
			"ecu_id_sw":         "Wersja SW:",
			"ecu_id_sw_upg":     "SW Upgrade:",
			"ecu_id_spare":      "Nr części:",
			"ecu_id_variant":    "Wariant:",
			"ecu_id_vin":        "VIN:",
		},
		"pt": {
			"err_open_fmt":      "Erro ao abrir %s",
			"ui_cell_size_lbl":  "Tamanho da célula",
			"ui_bg2d3d_lbl":     "Fundo 2D/3D",
			"bg2d3d_workshop":   "Oficina",
			"bg2d3d_off":        "Desativado",
			"bg2d3d_custom":     "Personalizado...",
			"flt_images":        "Imagens (*.png;*.jpg;*.jpeg)",
			"dlg_select_bg_img": "Selecionar imagem de fundo 2D/3D",
			"m_toggle_2d3d":     "Alternar rápido 2D ⇄ 3D",
			"m_bg2d3d_toggle":   "Mostrar fundo 2D/3D",
			"m_bg2d3d_custom":   "Alterar imagem de fundo 2D/3D...",
			"tip_toggle_2d3d":   "Alternar rapidamente entre vista 2D e superfície 3D",
			"tip_view_orig":     "Pré-visualizar original sem perder alterações (O)",
			"ecu_id_card_title": "Identificação ECU e ID de Calibração",
			"ecu_id_mcu":        "MCU / Arq.:",
			"ecu_id_desc":       "Família ECU:",
			"ecu_id_hw":         "Nº Hardware:",
			"ecu_id_sw":         "Versão SW:",
			"ecu_id_sw_upg":     "SW Upgrade:",
			"ecu_id_spare":      "Peça PN:",
			"ecu_id_variant":    "Variante:",
			"ecu_id_vin":        "VIN:",
		},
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
	}
}
