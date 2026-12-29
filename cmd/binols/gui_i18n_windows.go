//go:build windows

// Internationalization (i18n) catalog for the Binols 7.2.4 native Win32 GUI.
// Supports 10 global languages persisted in %LOCALAPPDATA%\binols\lang.cfg
// (written automatically by binols-setup.exe during installation).
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package main

import (
	"os"
	"path/filepath"
	"strings"
)

type langInfo struct {
	Code string
	Name string
}

var supportedLangs = []langInfo{
	// 10 idiomas globales originales (incluye 6 oficiales de la UE + zh, ja, ru, ar)
	{"es", "Español"},
	{"en", "English"},
	{"de", "Deutsch"},
	{"fr", "Français"},
	{"pt", "Português"},
	{"it", "Italiano"},
	{"zh", "中文 (简体)"},
	{"ja", "日本語"},
	{"ru", "Русский"},
	{"ar", "العربية"},
	// 18 idiomas oficiales restantes de la Unión Europea (24/24 UE sin duplicados)
	{"nl", "Nederlands"},
	{"pl", "Polski"},
	{"ro", "Română"},
	{"cs", "Čeština"},
	{"el", "Ελληνικά"},
	{"hu", "Magyar"},
	{"sv", "Svenska"},
	{"bg", "Български"},
	{"da", "Dansk"},
	{"fi", "Suomi"},
	{"sk", "Slovenčina"},
	{"hr", "Hrvatski"},
	{"lt", "Lietuvių"},
	{"sl", "Slovenščina"},
	{"lv", "Latviešu"},
	{"et", "Eesti"},
	{"ga", "Gaeilge"},
	{"mt", "Malti"},
	// 8 idiomas asiáticos adicionales (sin duplicar zh, ja, ar)
	{"ko", "한국어"},
	{"zh-tw", "中文 (繁體)"},
	{"vi", "Tiếng Việt"},
	{"th", "ไทย"},
	{"id", "Bahasa Indonesia"},
	{"ms", "Bahasa Melayu"},
	{"hi", "हिन्दी"},
	{"tl", "Filipino"},
}

var activeLang = "es"

func langConfigPath() string {
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		return "lang.cfg"
	}
	return filepath.Join(base, "binols", "lang.cfg")
}

func loadActiveLang() {
	for _, p := range []string{langConfigPath(), "lang.cfg"} {
		if b, err := os.ReadFile(p); err == nil {
			code := strings.ToLower(strings.TrimSpace(string(b)))
			for _, l := range supportedLangs {
				if l.Code == code {
					activeLang = code
					return
				}
			}
		}
	}
}

func saveActiveLang(code string) {
	activeLang = code
	p := langConfigPath()
	_ = os.MkdirAll(filepath.Dir(p), 0755)
	_ = os.WriteFile(p, []byte(code+"\n"), 0644)
}

var i18nTable = map[string]map[string]string{
	"en": {
		"m_proj": "Project", "m_edit": "Edit", "m_hw": "Hardware", "m_view": "View", "m_misc": "Tools", "m_win": "Window", "m_lang": "Language", "m_help": "?",
		"exit": "Exit", "undo": "Undo", "redo": "Redo",
		"open_a2l": "Open A2L", "open_bin": "Open Bin", "save": "Save",
		"tab_2d": "2D Table", "tab_g2d": "2D Chart", "tab_3d": "3D View", "tab_hex": "Hexdump",
		"tab_proj": "Project", "tab_ver": "Verify", "tab_cs": "Checksums", "tab_qf": "QuickFix",
		"map_sel": "Map Selection", "all": "All", "maps": "2D/3D Maps", "values": "Values",
		"clear": "Clear", "cell_val": "Cell value:", "apply": "Apply",
		"imp_ols": "Import WinOLS (.ols / .olsx / .kp / .olc / .zip)...", "save_as": "Save binary as (.bin/.hex/.s19)...", "exp_csv": "Export CSV...", "exp_xlsx": "Export Excel (.xlsx)...", "exp_xdf": "Export Map Pack (.xdf)...", "exp_a2l": "Export A2L (.a2l)...",
		"ver_diff": "View differences (Original vs Modified)", "fix_cs": "Recalculate checksums [DIFF]", "restore_orig": "Restore original (Orig)",
		"session": "Session", "col_type": "Type", "col_addr": "Address", "col_name": "Name", "col_data": "Data",
		"no_items": "No items loaded", "no_match": "No filter matches",
		"proj_summary": "ECU Project Summary", "no_proj": "NO PROJECT", "welcome": "Welcome to Binols 7.2.4",
		"step1": "1. Click 'Open A2L' (Ctrl+O) to load ECU definitions (.a2l / .xdf / .kp / .zip).",
		"step2": "2. Click 'Open Bin' (Ctrl+B) to load binary image (.bin / .hex / .s19 / .zip).",
		"cmp_bin": "Compare with another binary (Diff)...", "detect_maps": "Detect potential maps (no A2L)", "load_cs_plugin": "Evaluate Checksum plugin (.json)...",
		"ready": "Ready — Ctrl+O: Open A2L | Ctrl+B: Open Bin | Ctrl+F: Search",
		"unsaved_title": "Binols 7.2.4 — Unsaved changes", "unsaved_heading": "Unsaved changes",
		"unsaved_body": "The file '%s' has pending modifications.\nDo you want to save before exiting?",
		"btn_save_exit": "Save & Exit", "btn_discard_exit": "Exit without saving", "btn_cancel": "Cancel", "btn_ok": "OK",
		"about_title": "About Binols 7.2.4", "about_body": "Native ECU Map Editor for Windows x64 (Dark Win32 UI, 10 languages, PolyForm-NC 1.0 — pucho).",
		"z_cells": "Z (cells)", "cell_hdr": "Cell", "raw_lbl": "raw", "phys_lbl": "phys",
		"isolated_peaks": "%d isolated peak(s)", "suggest_transpose": "Suggest transpose (T)", "transposed": "Transposed (T)",
		"range_z": "Z Range", "row_lbl": "Row", "scalar_1x1": "Scalar (1×1)", "value_lbl": "Value", "curve_lbl": "Curve",
		"axis_x_cols": "X Axis (Cols)", "axis_y_rows": "Y Axis", "view_updated": "View mode updated",
		"hud_scale_z": "Z Scale", "hud_cell": "Cell", "hud_3d_hint": "Click: select 3D cell  |  Drag: rotate  |  Shift+Drag: edit Z  |  Wheel: zoom  |  Double-click: reset",
	},
	"de": {
		"m_proj": "Projekt", "m_edit": "Bearb.", "m_hw": "Hardware", "m_view": "Ansicht", "m_misc": "Extras", "m_win": "Fenster", "m_lang": "Sprache", "m_help": "?",
		"exit": "Beenden", "undo": "Rückgängig", "redo": "Wiederholen",
		"open_a2l": "A2L öffnen", "open_bin": "Bin öffnen", "save": "Speichern",
		"tab_2d": "2D Tabelle", "tab_g2d": "2D Grafik", "tab_3d": "3D Ansicht", "tab_hex": "Hexdump",
		"tab_proj": "Projekt", "tab_ver": "Prüfen", "tab_cs": "Prüfsummen", "tab_qf": "QuickFix",
		"map_sel": "Kennfeldauswahl", "all": "Alle", "maps": "2D/3D Maps", "values": "Werte",
		"clear": "Leeren", "cell_val": "Zellenwert:", "apply": "Anwenden",
		"imp_ols": "WinOLS importieren (.ols / .olsx / .kp / .olc / .zip)...", "save_as": "Binärdatei speichern unter (.bin/.hex/.s19)...", "exp_csv": "CSV exportieren...", "exp_xlsx": "Excel exportieren (.xlsx)...", "exp_xdf": "Map Pack exportieren (.xdf)...", "exp_a2l": "A2L exportieren (.a2l)...",
		"ver_diff": "Unterschiede anzeigen (Original vs Geändert)", "fix_cs": "Prüfsummen neu berechnen [DIFF]", "restore_orig": "Original wiederherstellen (Orig)",
		"session": "Sitzung", "col_type": "Typ", "col_addr": "Adresse", "col_name": "Name", "col_data": "Daten",
		"no_items": "Keine Einträge geladen", "no_match": "Keine Filtertreffer",
		"proj_summary": "ECU-Projektübersicht", "no_proj": "KEIN PROJEKT", "welcome": "Willkommen bei Binols 7.2.4",
		"step1": "1. Klicke 'A2L öffnen' (Ctrl+O) für ECU-Definitionen (.a2l / .xdf / .kp / .zip).",
		"step2": "2. Klicke 'Bin öffnen' (Ctrl+B) für Binärdateien (.bin / .hex / .s19 / .zip).",
		"cmp_bin": "Mit anderer Binärdatei vergleichen (Diff)...", "detect_maps": "Potenzielle Kennfelder suchen (ohne A2L)", "load_cs_plugin": "Prüfsummen-Plugin prüfen (.json)...",
		"ready": "Bereit — Ctrl+O: A2L öffnen | Ctrl+B: Bin öffnen | Ctrl+F: Suchen",
		"unsaved_title": "Binols 7.2.4 — Ungespeicherte Änderungen", "unsaved_heading": "Ungespeicherte Änderungen",
		"unsaved_body": "Die Datei '%s' enthält ungespeicherte Änderungen.\nMöchten Sie vor dem Beenden speichern?",
		"btn_save_exit": "Speichern & Beenden", "btn_discard_exit": "Nicht speichern", "btn_cancel": "Abbrechen", "btn_ok": "OK",
		"about_title": "Über Binols 7.2.4", "about_body": "Nativer ECU-Kennfeld-Editor für Windows x64 (Win32 Dark UI, 10 Sprachen, PolyForm-NC 1.0 — pucho).",
		"z_cells": "Z (Zellen)", "cell_hdr": "Zelle", "raw_lbl": "roh", "phys_lbl": "phys",
		"isolated_peaks": "%d isolierte Spitze(n)", "suggest_transpose": "Transponieren empfohlen (T)", "transposed": "Transponiert (T)",
		"range_z": "Z-Bereich", "row_lbl": "Zeile", "scalar_1x1": "Skalar (1×1)", "value_lbl": "Wert", "curve_lbl": "Kurve",
		"axis_x_cols": "X-Achse (Spalten)", "axis_y_rows": "Y-Achse", "view_updated": "Ansichtsmodus aktualisiert",
		"hud_scale_z": "Z-Skala", "hud_cell": "Zelle", "hud_3d_hint": "Klick: 3D-Zelle wählen  |  Ziehen: drehen  |  Shift+Ziehen: Z ändern  |  Rad: Zoom  |  Doppelklick: zentrieren",
	},
	"fr": {
		"m_proj": "Projet", "m_edit": "Édition", "m_hw": "Matériel", "m_view": "Vue", "m_misc": "Outils", "m_win": "Fenêtre", "m_lang": "Langue", "m_help": "?",
		"exit": "Quitter", "undo": "Annuler", "redo": "Rétablir",
		"open_a2l": "Ouvrir A2L", "open_bin": "Ouvrir Bin", "save": "Enregistrer",
		"tab_2d": "Table 2D", "tab_g2d": "Graph 2D", "tab_3d": "Vue 3D", "tab_hex": "Hexdump",
		"tab_proj": "Projet", "tab_ver": "Vérifier", "tab_cs": "Checksums", "tab_qf": "QuickFix",
		"map_sel": "Sélection de cartes", "all": "Tous", "maps": "Cartes 2D/3D", "values": "Valeurs",
		"clear": "Effacer", "cell_val": "Valeur:", "apply": "Appliquer",
		"imp_ols": "Importer WinOLS (.ols / .olsx / .kp / .olc / .zip)...", "save_as": "Enregistrer binaire sous (.bin/.hex/.s19)...", "exp_csv": "Exporter CSV...", "exp_xlsx": "Exporter Excel (.xlsx)...", "exp_xdf": "Exporter Map Pack (.xdf)...", "exp_a2l": "Exporter A2L (.a2l)...",
		"ver_diff": "Voir les différences (Original vs Modifié)", "fix_cs": "Recalculer checksums [DIFF]", "restore_orig": "Restaurer l'original (Orig)",
		"session": "Session", "col_type": "Type", "col_addr": "Adresse", "col_name": "Nom", "col_data": "Donnée",
		"no_items": "Aucun élément chargé", "no_match": "Aucun résultat",
		"proj_summary": "Résumé du Projet ECU", "no_proj": "SANS PROJET", "welcome": "Bienvenue dans Binols 7.2.4",
		"step1": "1. Cliquez 'Ouvrir A2L' (Ctrl+O) pour charger (.a2l / .xdf / .kp / .zip).",
		"step2": "2. Cliquez 'Ouvrir Bin' (Ctrl+B) pour charger (.bin / .hex / .s19 / .zip).",
		"cmp_bin": "Comparer avec un autre binaire (Diff)...", "detect_maps": "Détecter cartes potentielles (sans A2L)", "load_cs_plugin": "Évaluer plugin Checksum (.json)...",
		"ready": "Prêt — Ctrl+O: A2L | Ctrl+B: Bin | Ctrl+F: Rechercher",
		"unsaved_title": "Binols 7.2.4 — Modifications non enregistrées", "unsaved_heading": "Modifications non enregistrées",
		"unsaved_body": "Le fichier '%s' contient des modifications non enregistrées.\nVoulez-vous enregistrer avant de quitter ?",
		"btn_save_exit": "Enregistrer & Quitter", "btn_discard_exit": "Quitter sans sauver", "btn_cancel": "Annuler", "btn_ok": "OK",
		"about_title": "À propos de Binols 7.2.4", "about_body": "Éditeur natif de cartes ECU pour Windows x64 (Win32 sombre, 10 langues, PolyForm-NC 1.0 — pucho).",
		"z_cells": "Z (cellules)", "cell_hdr": "Cellule", "raw_lbl": "brut", "phys_lbl": "phys",
		"isolated_peaks": "%d pic(s) isolé(s)", "suggest_transpose": "Transposition suggérée (T)", "transposed": "Transposé (T)",
		"range_z": "Plage Z", "row_lbl": "Ligne", "scalar_1x1": "Scalaire (1×1)", "value_lbl": "Valeur", "curve_lbl": "Courbe",
		"axis_x_cols": "Axe X (Cols)", "axis_y_rows": "Axe Y", "view_updated": "Mode d'affichage mis à jour",
		"hud_scale_z": "Échelle Z", "hud_cell": "Cellule", "hud_3d_hint": "Clic: sélectionner cellule 3D  |  Glisser: pivoter  |  Shift+Glisser: éditer Z  |  Molette: zoom  |  Double-clic: centrer",
	},
	"pt": {
		"m_proj": "Projeto", "m_edit": "Editar", "m_hw": "Hardware", "m_view": "Vista", "m_misc": "Vários", "m_win": "Janela", "m_lang": "Idioma", "m_help": "?",
		"exit": "Sair", "undo": "Desfazer", "redo": "Refazer",
		"open_a2l": "Abrir A2L", "open_bin": "Abrir Bin", "save": "Salvar",
		"tab_2d": "Tabela 2D", "tab_g2d": "Gráfico 2D", "tab_3d": "Vista 3D", "tab_hex": "Hexdump",
		"tab_proj": "Projeto", "tab_ver": "Verificar", "tab_cs": "Checksums", "tab_qf": "QuickFix",
		"map_sel": "Seleção de mapas", "all": "Todos", "maps": "Mapas 2D/3D", "values": "Valores",
		"clear": "Limpar", "cell_val": "Valor célula:", "apply": "Aplicar",
		"imp_ols": "Importar WinOLS (.ols / .olsx / .kp / .olc / .zip)...", "save_as": "Salvar binário como (.bin/.hex/.s19)...", "exp_csv": "Exportar CSV...", "exp_xlsx": "Exportar Excel (.xlsx)...", "exp_xdf": "Exportar Map Pack (.xdf)...", "exp_a2l": "Exportar A2L (.a2l)...",
		"ver_diff": "Ver diferenças (Original vs Modificado)", "fix_cs": "Recalcular checksums [DIFF]", "restore_orig": "Restaurar original (Orig)",
		"session": "Sessão", "col_type": "Tipo", "col_addr": "Endereço", "col_name": "Nome", "col_data": "Dado",
		"no_items": "Nenhum item carregado", "no_match": "Sem correspondências",
		"proj_summary": "Resumo do Projeto ECU", "no_proj": "SEM PROJETO", "welcome": "Bem-vindo ao Binols 7.2.4",
		"step1": "1. Clique 'Abrir A2L' (Ctrl+O) para carregar (.a2l / .xdf / .kp / .zip).",
		"step2": "2. Clique 'Abrir Bin' (Ctrl+B) para carregar (.bin / .hex / .s19 / .zip).",
		"cmp_bin": "Comparar com outro binário (Diff)...", "detect_maps": "Detectar mapas potenciais (sem A2L)", "load_cs_plugin": "Avaliar plugin Checksum (.json)...",
		"ready": "Pronto — Ctrl+O: A2L | Ctrl+B: Bin | Ctrl+F: Buscar",
		"unsaved_title": "Binols 7.2.4 — Alterações não salvas", "unsaved_heading": "Alterações não salvas",
		"unsaved_body": "O arquivo '%s' possui alterações pendentes.\nDeseja salvar antes de sair?",
		"btn_save_exit": "Salvar e sair", "btn_discard_exit": "Sair sem salvar", "btn_cancel": "Cancelar", "btn_ok": "OK",
		"about_title": "Sobre Binols 7.2.4", "about_body": "Editor nativo de mapas ECU para Windows x64 (Win32 escuro, 10 idiomas, PolyForm-NC 1.0 — pucho).",
		"z_cells": "Z (células)", "cell_hdr": "Célula", "raw_lbl": "bruto", "phys_lbl": "físico",
		"isolated_peaks": "%d pico(s) isolado(s)", "suggest_transpose": "Sugerido transpor (T)", "transposed": "Transposto (T)",
		"range_z": "Faixa Z", "row_lbl": "Linha", "scalar_1x1": "Escalar (1×1)", "value_lbl": "Valor", "curve_lbl": "Curva",
		"axis_x_cols": "Eixo X (Cols)", "axis_y_rows": "Eixo Y", "view_updated": "Modo de visualização atualizado",
		"hud_scale_z": "Escala Z", "hud_cell": "Célula", "hud_3d_hint": "Clique: selecionar célula 3D  |  Arrastar: girar  |  Shift+Arrastar: editar Z  |  Roda: zoom  |  Duplo clique: centralizar",
	},
	"it": {
		"m_proj": "Progetto", "m_edit": "Modifica", "m_hw": "Hardware", "m_view": "Vista", "m_misc": "Varie", "m_win": "Finestra", "m_lang": "Lingua", "m_help": "?",
		"exit": "Esci", "undo": "Annulla", "redo": "Ripeti",
		"open_a2l": "Apri A2L", "open_bin": "Apri Bin", "save": "Salva",
		"tab_2d": "Tabella 2D", "tab_g2d": "Grafico 2D", "tab_3d": "Vista 3D", "tab_hex": "Hexdump",
		"tab_proj": "Progetto", "tab_ver": "Verifica", "tab_cs": "Checksum", "tab_qf": "QuickFix",
		"map_sel": "Selezione mappe", "all": "Tutti", "maps": "Mappe 2D/3D", "values": "Valori",
		"clear": "Pulisci", "cell_val": "Valore cella:", "apply": "Applica",
		"imp_ols": "Importa WinOLS (.ols / .olsx / .kp / .olc / .zip)...", "save_as": "Salva binario con nome (.bin/.hex/.s19)...", "exp_csv": "Esporta CSV...", "exp_xlsx": "Esporta Excel (.xlsx)...", "exp_xdf": "Esporta Map Pack (.xdf)...", "exp_a2l": "Esporta A2L (.a2l)...",
		"ver_diff": "Mostra differenze (Originale vs Modificato)", "fix_cs": "Ricalcola checksum [DIFF]", "restore_orig": "Ripristina originale (Orig)",
		"session": "Sessione", "col_type": "Tipo", "col_addr": "Indirizzo", "col_name": "Nome", "col_data": "Dato",
		"no_items": "Nessun elemento caricato", "no_match": "Nessun risultato",
		"proj_summary": "Riepilogo Progetto ECU", "no_proj": "NESSUN PROGETTO", "welcome": "Benvenuto in Binols 7.2.4",
		"step1": "1. Clicca 'Apri A2L' (Ctrl+O) per caricare (.a2l / .xdf / .kp / .zip).",
		"step2": "2. Clicca 'Apri Bin' (Ctrl+B) per caricare (.bin / .hex / .s19 / .zip).",
		"cmp_bin": "Confronta con un altro binario (Diff)...", "detect_maps": "Rileva mappe potenziali (senza A2L)", "load_cs_plugin": "Valuta plugin Checksum (.json)...",
		"ready": "Pronto — Ctrl+O: A2L | Ctrl+B: Bin | Ctrl+F: Cerca",
		"unsaved_title": "Binols 7.2.4 — Modifiche non salvate", "unsaved_heading": "Modifiche non salvate",
		"unsaved_body": "Il file '%s' contiene modifiche non salvate.\nVuoi salvare prima di uscire?",
		"btn_save_exit": "Salva ed esci", "btn_discard_exit": "Esci senza salvare", "btn_cancel": "Annulla", "btn_ok": "OK",
		"about_title": "Informazioni su Binols 7.2.4", "about_body": "Editor nativo di mappe ECU per Windows x64 (Win32 scuro, 10 lingue, PolyForm-NC 1.0 — pucho).",
		"z_cells": "Z (celle)", "cell_hdr": "Cella", "raw_lbl": "grezzo", "phys_lbl": "fisico",
		"isolated_peaks": "%d picco/i isolato/i", "suggest_transpose": "Trasposizione suggerita (T)", "transposed": "Trasposto (T)",
		"range_z": "Intervallo Z", "row_lbl": "Riga", "scalar_1x1": "Scalare (1×1)", "value_lbl": "Valore", "curve_lbl": "Curva",
		"axis_x_cols": "Asse X (Cols)", "axis_y_rows": "Asse Y", "view_updated": "Modalità vista aggiornata",
		"hud_scale_z": "Scala Z", "hud_cell": "Cella", "hud_3d_hint": "Clic: seleziona cella 3D  |  Trascina: ruota  |  Shift+Trascina: modifica Z  |  Rotella: zoom  |  Doppio clic: centra",
	},
	"zh": {
		"m_proj": "项目", "m_edit": "编辑", "m_hw": "硬件", "m_view": "视图", "m_misc": "工具", "m_win": "窗口", "m_lang": "语言", "m_help": "?",
		"exit": "退出", "undo": "撤销", "redo": "重做",
		"open_a2l": "打开 A2L", "open_bin": "打开 Bin", "save": "保存",
		"tab_2d": "2D 表格", "tab_g2d": "2D 图表", "tab_3d": "3D 视图", "tab_hex": "十六进制",
		"tab_proj": "项目", "tab_ver": "验证", "tab_cs": "校验和", "tab_qf": "快速修复",
		"map_sel": "地图选择", "all": "全部", "maps": "2D/3D 地图", "values": "数值",
		"clear": "清除", "cell_val": "单元格值:", "apply": "应用",
		"imp_ols": "导入 WinOLS (.ols / .olsx / .kp / .olc / .zip)...", "save_as": "二进制另存为 (.bin/.hex/.s19)...", "exp_csv": "导出 CSV...", "exp_xlsx": "导出 Excel (.xlsx)...", "exp_xdf": "导出 Map Pack (.xdf)...", "exp_a2l": "导出 A2L (.a2l)...",
		"ver_diff": "查看差异 (原始 vs 修改)", "fix_cs": "重新计算校验和 [DIFF]", "restore_orig": "恢复原始值 (Orig)",
		"session": "会话", "col_type": "类型", "col_addr": "地址", "col_name": "名称", "col_data": "数据",
		"no_items": "未加载项目", "no_match": "无匹配项",
		"proj_summary": "ECU 项目摘要", "no_proj": "无项目", "welcome": "欢迎使用 Binols 7.2.4",
		"step1": "1. 点击 '打开 A2L' (Ctrl+O) 加载定义 (.a2l / .xdf / .kp / .zip)。",
		"step2": "2. 点击 '打开 Bin' (Ctrl+B) 加载镜像 (.bin / .hex / .s19 / .zip)。",
		"cmp_bin": "与另一个二进制文件比较 (Diff)...", "detect_maps": "检测潜在地图 (无 A2L)", "load_cs_plugin": "评估校验和插件 (.json)...",
		"ready": "就绪 — Ctrl+O: 打开 A2L | Ctrl+B: 打开 Bin | Ctrl+F: 搜索",
		"unsaved_title": "Binols 7.2.4 — 未保存的更改", "unsaved_heading": "存在未保存的更改",
		"unsaved_body": "文件 '%s' 有未保存的修改。\n退出前是否保存？",
		"btn_save_exit": "保存并退出", "btn_discard_exit": "不保存退出", "btn_cancel": "取消", "btn_ok": "确定",
		"about_title": "关于 Binols 7.2.4", "about_body": "Windows x64 原生 ECU 地图编辑器（深色 Win32，10 种语言，PolyForm-NC 1.0 — pucho）。",
		"z_cells": "Z (单元格)", "cell_hdr": "单元格", "raw_lbl": "原始", "phys_lbl": "物理",
		"isolated_peaks": "%d 个孤立峰值", "suggest_transpose": "建议转置 (T)", "transposed": "已转置 (T)",
		"range_z": "Z 范围", "row_lbl": "行", "scalar_1x1": "标量 (1×1)", "value_lbl": "数值", "curve_lbl": "曲线",
		"axis_x_cols": "X 轴 (列)", "axis_y_rows": "Y 轴", "view_updated": "视图模式已更新",
		"hud_scale_z": "Z 刻度", "hud_cell": "单元格", "hud_3d_hint": "点击: 选择 3D 单元  |  拖动: 旋转  |  Shift+拖动: 编辑 Z  |  滚轮: 缩放  |  双击: 居中",
	},
	"ja": {
		"m_proj": "ファイル", "m_edit": "編集", "m_hw": "ハード", "m_view": "表示", "m_misc": "ツール", "m_win": "画面", "m_lang": "言語", "m_help": "?",
		"exit": "終了", "undo": "元に戻す", "redo": "やり直し",
		"open_a2l": "A2Lを開く", "open_bin": "Binを開く", "save": "保存",
		"tab_2d": "2D表", "tab_g2d": "2Dグラフ", "tab_3d": "3D表示", "tab_hex": "Hexダンプ",
		"tab_proj": "プロジェクト", "tab_ver": "検証", "tab_cs": "チェックサム", "tab_qf": "QuickFix",
		"map_sel": "マップ選択", "all": "すべて", "maps": "2D/3Dマップ", "values": "値",
		"clear": "クリア", "cell_val": "セル値:", "apply": "適用",
		"imp_ols": "WinOLSをインポート (.ols / .olsx / .kp / .olc / .zip)...", "save_as": "バイナリを名前を付けて保存 (.bin/.hex/.s19)...", "exp_csv": "CSVエクスポート...", "exp_xlsx": "Excelエクスポート (.xlsx)...", "exp_xdf": "Map Packエクスポート (.xdf)...", "exp_a2l": "A2Lエクスポート (.a2l)...",
		"ver_diff": "差分を表示 (元データ vs 変更後)", "fix_cs": "チェックサム再計算 [DIFF]", "restore_orig": "元に戻す (Orig)",
		"session": "セッション", "col_type": "種類", "col_addr": "アドレス", "col_name": "名前", "col_data": "データ",
		"no_items": "項目がありません", "no_match": "一致する項目なし",
		"proj_summary": "ECUプロジェクト概要", "no_proj": "プロジェクトなし", "welcome": "Binols 7.2.4 へようこそ",
		"step1": "1. 'A2Lを開く' (Ctrl+O) で定義 (.a2l / .xdf / .kp / .zip) を読み込みます。",
		"step2": "2. 'Binを開く' (Ctrl+B) でバイナリ (.bin / .hex / .s19 / .zip) を読み込みます。",
		"cmp_bin": "別のバイナリと比較 (Diff)...", "detect_maps": "潜在マップを検出 (A2Lなし)", "load_cs_plugin": "チェックサムプラグイン評価 (.json)...",
		"ready": "準備完了 — Ctrl+O: A2L | Ctrl+B: Bin | Ctrl+F: 検索",
		"unsaved_title": "Binols 7.2.4 — 未保存の変更", "unsaved_heading": "未保存の変更があります",
		"unsaved_body": "ファイル '%s' に未保存の変更があります。\n終了前に保存しますか？",
		"btn_save_exit": "保存して終了", "btn_discard_exit": "保存せず終了", "btn_cancel": "キャンセル", "btn_ok": "OK",
		"about_title": "Binols 7.2.4 について", "about_body": "Windows x64 ネイティブ ECU マップエディタ（ダーク Win32、10 言語、PolyForm-NC 1.0 — pucho）。",
		"z_cells": "Z (セル)", "cell_hdr": "セル", "raw_lbl": "生値", "phys_lbl": "物理値",
		"isolated_peaks": "孤立ピーク %d 件", "suggest_transpose": "転置を推奨 (T)", "transposed": "転置済み (T)",
		"range_z": "Z 範囲", "row_lbl": "行", "scalar_1x1": "スカラー (1×1)", "value_lbl": "値", "curve_lbl": "カーブ",
		"axis_x_cols": "X 軸 (列)", "axis_y_rows": "Y 軸", "view_updated": "表示モードを更新しました",
		"hud_scale_z": "Z スケール", "hud_cell": "セル", "hud_3d_hint": "クリック: 3Dセル選択  |  ドラッグ: 回転  |  Shift+ドラッグ: Z編集  |  ホイール: 拡大縮小  |  ダブルクリック: リセット",
	},
	"ru": {
		"m_proj": "Проект", "m_edit": "Правка", "m_hw": "Оборуд.", "m_view": "Вид", "m_misc": "Разное", "m_win": "Окно", "m_lang": "Язык", "m_help": "?",
		"exit": "Выход", "undo": "Отменить", "redo": "Повторить",
		"open_a2l": "Открыть A2L", "open_bin": "Открыть Bin", "save": "Сохранить",
		"tab_2d": "Таблица 2D", "tab_g2d": "График 2D", "tab_3d": "Вид 3D", "tab_hex": "Hexdump",
		"tab_proj": "Проект", "tab_ver": "Проверка", "tab_cs": "Контр.суммы", "tab_qf": "QuickFix",
		"map_sel": "Выбор карт", "all": "Все", "maps": "Карты 2D/3D", "values": "Значения",
		"clear": "Очистить", "cell_val": "Значение:", "apply": "Применить",
		"imp_ols": "Импорт WinOLS (.ols / .olsx / .kp / .olc / .zip)...", "save_as": "Сохранить бинарник как (.bin/.hex/.s19)...", "exp_csv": "Экспорт CSV...", "exp_xlsx": "Экспорт Excel (.xlsx)...", "exp_xdf": "Экспорт Map Pack (.xdf)...", "exp_a2l": "Экспорт A2L (.a2l)...",
		"ver_diff": "Показать различия (Оригинал vs Изм.)", "fix_cs": "Пересчитать контр.суммы [DIFF]", "restore_orig": "Восстановить оригинал (Orig)",
		"session": "Сессия", "col_type": "Тип", "col_addr": "Адрес", "col_name": "Имя", "col_data": "Данные",
		"no_items": "Нет загруженных элементов", "no_match": "Нет совпадений",
		"proj_summary": "Сводка проекта ECU", "no_proj": "НЕТ ПРОЕКТА", "welcome": "Добро пожаловать в Binols 7.2.4",
		"step1": "1. Нажмите 'Открыть A2L' (Ctrl+O) для загрузки (.a2l / .xdf / .kp / .zip).",
		"step2": "2. Нажмите 'Открыть Bin' (Ctrl+B) для загрузки (.bin / .hex / .s19 / .zip).",
		"cmp_bin": "Сравнить с другим файлом (Diff)...", "detect_maps": "Найти потенциальные карты (без A2L)", "load_cs_plugin": "Проверить плагин Checksum (.json)...",
		"ready": "Готово — Ctrl+O: A2L | Ctrl+B: Bin | Ctrl+F: Поиск",
		"unsaved_title": "Binols 7.2.4 — Несохранённые изменения", "unsaved_heading": "Несохранённые изменения",
		"unsaved_body": "В файле '%s' есть несохранённые изменения.\nСохранить перед выходом?",
		"btn_save_exit": "Сохранить и выйти", "btn_discard_exit": "Выйти без сохр.", "btn_cancel": "Отмена", "btn_ok": "OK",
		"about_title": "О программе Binols 7.2.4", "about_body": "Нативный редактор карт ЭБУ для Windows x64 (тёмный Win32, 10 языков, PolyForm-NC 1.0 — pucho).",
		"z_cells": "Z (ячейки)", "cell_hdr": "Ячейка", "raw_lbl": "сыр.", "phys_lbl": "физ.",
		"isolated_peaks": "%d изол. пик(ов)", "suggest_transpose": "Реком. транспонировать (T)", "transposed": "Транспонировано (T)",
		"range_z": "Диапазон Z", "row_lbl": "Строка", "scalar_1x1": "Скаляр (1×1)", "value_lbl": "Значение", "curve_lbl": "Кривая",
		"axis_x_cols": "Ось X (Столбцы)", "axis_y_rows": "Ось Y", "view_updated": "Режим просмотра обновлён",
		"hud_scale_z": "Шкала Z", "hud_cell": "Ячейка", "hud_3d_hint": "Клик: выбор ячейки 3D  |  Перетаск.: вращение  |  Shift+Перетаск.: ред. Z  |  Колесо: масштаб  |  Двойной клик: сброс",
	},
	"ar": {
		"m_proj": "مشروع", "m_edit": "تحرير", "m_hw": "عتاد", "m_view": "عرض", "m_misc": "أدوات", "m_win": "نافذة", "m_lang": "اللغة", "m_help": "?",
		"exit": "خروج", "undo": "تراجع", "redo": "إعادة",
		"open_a2l": "فتح A2L", "open_bin": "فتح Bin", "save": "حفظ",
		"tab_2d": "جدول 2D", "tab_g2d": "رسم 2D", "tab_3d": "عرض 3D", "tab_hex": "عرض Hex",
		"tab_proj": "المشروع", "tab_ver": "تحقق", "tab_cs": "المجموع", "tab_qf": "إصلاح",
		"map_sel": "اختيار الخرائط", "all": "الكل", "maps": "خرائط 2D/3D", "values": "القيم",
		"clear": "مسح", "cell_val": "القيمة:", "apply": "تطبيق",
		"imp_ols": "استيراد WinOLS (.ols / .olsx / .kp / .olc / .zip)...", "save_as": "حفظ الملف الثنائي باسم (.bin/.hex/.s19)...", "exp_csv": "تصدير CSV...", "exp_xlsx": "تصدير Excel (.xlsx)...", "exp_xdf": "تصدير Map Pack (.xdf)...", "exp_a2l": "تصدير A2L (.a2l)...",
		"ver_diff": "عرض الفروقات (الأصلي مقابل المعدل)", "fix_cs": "إعادة حساب المجموع [DIFF]", "restore_orig": "استعادة الأصلي (Orig)",
		"session": "الجلسة", "col_type": "النوع", "col_addr": "العنوان", "col_name": "الاسم", "col_data": "بيانات",
		"no_items": "لا توجد عناصر محملة", "no_match": "لا توجد نتائج",
		"proj_summary": "ملخص مشروع ECU", "no_proj": "بدون مشروع", "welcome": "مرحباً بك في Binols 7.2.4",
		"step1": "1. اضغط 'فتح A2L' (Ctrl+O) لتحميل التعريفات (.a2l / .xdf / .kp / .zip).",
		"step2": "2. اضغط 'فتح Bin' (Ctrl+B) لتحميل الملف الثنائي (.bin / .hex / .s19 / .zip).",
		"cmp_bin": "مقارنة مع ملف ثنائي آخر (Diff)...", "detect_maps": "اكتشاف الخرائط المحتملة (بدون A2L)", "load_cs_plugin": "تقييم إضافة المجموع (.json)...",
		"ready": "جاهز — Ctrl+O: A2L | Ctrl+B: Bin | Ctrl+F: بحث",
		"unsaved_title": "Binols 7.2.4 — تغييرات غير محفوظة", "unsaved_heading": "تغييرات غير محفوظة",
		"unsaved_body": "يحتوي الملف '%s' على تعديلات غير محفوظة.\nهل تريد الحفظ قبل الخروج؟",
		"btn_save_exit": "حفظ وخروج", "btn_discard_exit": "خروج بدون حفظ", "btn_cancel": "إلغاء", "btn_ok": "موافق",
		"about_title": "حول Binols 7.2.4", "about_body": "محرر خرائط ECU أصلي لنظام Windows x64 (واجهة Win32 داكنة، 10 لغات، PolyForm-NC 1.0 — pucho).",
		"z_cells": "Z (خلايا)", "cell_hdr": "خلية", "raw_lbl": "خام", "phys_lbl": "فيزيائي",
		"isolated_peaks": "%d قمة معزولة", "suggest_transpose": "يُقترح التبديل (T)", "transposed": "تم التبديل (T)",
		"range_z": "نطاق Z", "row_lbl": "صف", "scalar_1x1": "قيمة مفردة (1×1)", "value_lbl": "قيمة", "curve_lbl": "منحنى",
		"axis_x_cols": "المحور X (أعمدة)", "axis_y_rows": "المحور Y", "view_updated": "تم تحديث وضع العرض",
		"hud_scale_z": "مقياس Z", "hud_cell": "خلية", "hud_3d_hint": "نقر: تحديد خلية 3D  |  سحب: تدوير  |  Shift+سحب: تعديل Z  |  عجلة: تكبير  |  نقر مزدوج: إعادة ضبط",
	},
}

func tr(key, fallbackES string) string {
	if activeLang == "es" {
		if es, ok := i18nTable["es"]; ok {
			if v, ok2 := es[key]; ok2 && v != "" {
				return v
			}
		}
		return fallbackES
	}
	if m, ok := i18nTable[activeLang]; ok {
		if v, ok2 := m[key]; ok2 && v != "" {
			return v
		}
	}
	if en, ok := i18nTable["en"]; ok {
		if v, ok2 := en[key]; ok2 && v != "" {
			return v
		}
	}
	return fallbackES
}
