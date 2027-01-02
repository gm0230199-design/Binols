//go:build windows

// Global Separator-Agnostic Fuzzy Command Palette (Ctrl+K / Ctrl+Shift+P) for Binols 7.2.2:
// Searches all menu actions, ECU maps/characteristics, hex addresses, bookmarks,
// .bproj delta branches, and UI themes in <1 ms with dark native Win32 rendering.
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package main

import (
	"fmt"
	"sort"
	"strings"
	"syscall"
	"unsafe"

	"binols"
)

const (
	idMenuCmdPalette = 1603

	idCpEdtQuery = 3861
	idCpBtnRun   = 3862
	idCpBtnClose = 3863
)

type cmdPaletteItem struct {
	Category string // "CMD" | "MAP" | "BM" | "VER" | "THM" | "HEX"
	Title    string
	Subtitle string
	Shortcut string
	Score    int
	MenuID   uintptr
	MapIdx   int
	Addr     uint64
	VerIdx   int
	ThemeID  string
}

type cmdPaletteDialogState struct {
	parent   *guiAppState
	hwnd     syscall.Handle
	edtQuery syscall.Handle
	btnRun   syscall.Handle
	btnClose syscall.Handle

	allItems []cmdPaletteItem
	filtered []cmdPaletteItem
	listRect gRect
	selIdx   int
	scroll   int
	vScroll  darkVScrollBar
}

var activeCmdPaletteDlg *cmdPaletteDialogState

// construirCatalogoPaletaComandos indexa comandos, mapas del ECU, marcadores, ramas .bproj y temas.
func (g *guiAppState) construirCatalogoPaletaComandos() []cmdPaletteItem {
	var items []cmdPaletteItem
	addCmd := func(id uintptr, title, sub, sc string) {
		items = append(items, cmdPaletteItem{
			Category: "CMD",
			Title:    title,
			Subtitle: sub,
			Shortcut: sc,
			MenuID:   id,
			MapIdx:   -1,
			VerIdx:   -1,
		})
	}

	// 1. Comandos principales
	addCmd(idMenuNewTab, tr("ws_new_tab", "Nueva pestaña de proyecto"), "Multi-Project Tabs", "Ctrl+T")
	addCmd(idMenuNextTab, tr("ws_next_tab", "Siguiente pestaña de proyecto"), "Multi-Project Tabs", "Ctrl+Tab")
	addCmd(idMenuCloseTab, tr("ws_close_tab", "Cerrar pestaña actual"), "Multi-Project Tabs", "Ctrl+W")
	addCmd(idMenuAbrirA2L, tr("open_a2l", "Abrir archivo A2L / XDF..."), "ASAP2 / TunerPro", "Ctrl+O")
	addCmd(idMenuAbrirBin, tr("open_bin", "Abrir Binario (.bin / .hex / .s19)..."), "ROM / Flash", "Ctrl+B")
	addCmd(idMenuOpenProj, tr("m_open_proj", "Abrir proyecto (.bproj)..."), ".bproj v1/v2", "")
	addCmd(idMenuSaveProj, tr("m_save_proj", "Guardar proyecto (.bproj)..."), ".bproj v2", "")
	addCmd(idMenuBranches, tr("m_branches", "Ramas rápidas por deltas..."), ".bproj v2", "Ctrl+Alt+B")
	addCmd(idMenuHexCompare, tr("m_hex_compare", "Comparador Hex Universal & ROM Linking..."), "64-bit Diff", "Ctrl+Alt+H")
	addCmd(idMenuVehicleDB, tr("m_vehicle_db", "Catálogo de Vehículos y ECUs..."), fmt.Sprintf("%d entries", binols.TotalVehiculosDB()), "")
	addCmd(idMenuThemeEditor, tr("m_theme_editor", "Editor de Temas (.btheme / .rx14theme)..."), "UI + Heatmap", "")
	addCmd(idMenuGuardarBin, tr("save", "Guardar binario (.bak)"), "Flash output", "Ctrl+S")
	addCmd(idMenuGuardarComo, tr("save_as", "Guardar binario como (.bin/.hex/.s19)..."), "Export ROM", "Ctrl+Shift+S")
	addCmd(idMenuProjProps, tr("m_proj_props", "Propiedades del Proyecto..."), "Metadata & CVN", "")
	addCmd(idMenuSmartImport, tr("m_smart_import", "Importar binario similar..."), "Transfer maps", "")
	addCmd(idMenuAbrirOLCKP, tr("imp_ols", "Importar WinOLS (.ols / .olsx / .kp / .olc / .zip)..."), "WinOLS 4/5", "")
	addCmd(idMenuKPImportPro, tr("m_kp_import_pro", "Importar Map Pack Pro (.kp / .ols, Overview + Offset)..."), "RomOverviewBar + CJK", "")
	addCmd(idMenuVAGImport, tr("m_vag_import", "Extractor Flash VAG (.frf / .sgo / .odx)..."), "ISO 22901 BYO-Key", "")
	addCmd(idMenuExportOLS, tr("m_export_ols", "Exportar proyecto WinOLS (.ols)..."), "Clean-Room v800", "")
	addCmd(idMenuPatchesHub, tr("m_patches_hub", "Parches Portables (.bpatch/.rxpatch) & Listas..."), "Portable / CSV / JSON", "")
	addCmd(idMenuTuneReport, tr("m_tune_report", "Generar Informe HTML Global (PDF)..."), "Stock vs Mod Report", "")
	addCmd(idMenuExpA2L, tr("exp_a2l", "Exportar A2L (.a2l)..."), "ASAP2 1.61", "")
	addCmd(idMenuExpXDF, tr("exp_xdf", "Exportar Map Pack (.xdf)..."), "TunerPro", "")
	addCmd(idMenuExportCSV, tr("exp_csv", "Exportar CSV..."), "Table CSV", "")
	addCmd(idMenuExportXLSX, tr("exp_xlsx", "Exportar Excel (.xlsx)..."), "Spreadsheet", "")
	addCmd(idMenuGotoAddr, tr("m_goto_addr", "Ir a dirección..."), "Hex / +Offset / EOF", "Ctrl+G")
	addCmd(idMenuBookmarks, tr("m_bookmarks", "Marcadores / Comentarios..."), "Bookmarks", "Ctrl+F5")
	addCmd(idMenuDiffPanel, tr("m_diff_panel", "Panel de Diferencias (en vivo)"), "Live Ori vs Mod", "U")
	addCmd(idMenuTriView, tr("m_triview", "Tri-View (Tabla + 3D/2D + Hex)"), "Split workspace", "Ctrl+3")
	addCmd(idMenuParallelMaps, tr("m_parallel_maps", "Mapas paralelos (gemelos)..."), "Twin sync", "Ctrl+Alt+P")
	addCmd(idMenuCopyProps, tr("m_copy_props", "Copiar propiedades selectivo..."), "Map layout/axes", "Ctrl+Alt+C")
	addCmd(idMenuMapProp, tr("map_props", "Crear / Editar Mapa (My Maps)..."), "Map Properties", "F2 / K")
	addCmd(idMenuSmooth, tr("m_smooth", "Suavizar (Gaussiano)"), "2D Selection", "S")
	addCmd(idMenuInterpolate, tr("m_interp", "Interpolar (2D/1D)"), "Linear / Cubic", "I")
	addCmd(idMenuRoundLimit, tr("m_round_limit", "Redondear / Limitar valores..."), "Clamp & Select", "Ctrl+Alt+R")
	addCmd(idMenuDetectarMapas, tr("detect_maps", "Detectar mapas potenciales (sin A2L)"), "Bosch + Neural v3", "")
	addCmd(idMenuFixChecksums, tr("fix_cs", "Recalcular checksums [DIFF]"), "90 ECU profiles", "")
	addCmd(idMenuDTCManager, tr("m_dtc_manager", "Offline ECU DTC Manager..."), "SAE J2012 A2L/Bin", "Ctrl+Alt+D")
	addCmd(idMenuAbrirA2LSelectivo, tr("m_open_a2l_sel", "Importar A2L selectivo (Filtro y Compatibilidad)..."), "Prefix Groups + ROM Check", "")
	addCmd(idMenuRecipesHub, tr("m_recipes_hub", "1-Click Tuning Recipes (EGR/DPF/SCR/VMAX)..."), "8 Recipes + Rollback", "Ctrl+Alt+E")
	addCmd(idMenuECUSuite, tr("m_ecu_suite", "ECU Suite: OBD Unlock, BCM & BYO-DLL..."), "TriCore RSA / Porsche BCM", "")
	addCmd(idMenuTwinMaps, tr("m_twin_maps", "Same-ROM Twin Map Finder..."), "Fingerprint -> Parallel Maps", "")
	addCmd(idMenuSlice3D, tr("m_slice_3d", "3D Slice Planes Simulation (X/Y)..."), "Interactive 3D Cross-Sections", "")
	addCmd(idMenuFloatView, tr("m_float_view", "Detach View (Multi-Monitor Window)..."), "Floating Win32 + Perspectives", "")
	addCmd(idMenuDockExplorerFlip, tr("dock_m_exp_flip", "Dock Explorer: Left / Right"), "IDE Panel Docking", "")
	addCmd(idMenuDockDiffCycle, tr("dock_m_diff_cycle", "Dock Differences: Right / Left / Bottom"), "IDE Panel Docking", "")
	addCmd(idMenuDockSave, tr("dock_m_save_layout", "Save Workspace Dock Layout"), "Save perspectives.json", "")
	addCmd(idMenuDockLoad, tr("dock_m_load_layout", "Restore Saved Dock Layout"), "Load perspectives.json", "")
	addCmd(idMenuDockReset, tr("dock_m_reset_layout", "Reset Default Dock Layout"), "Default IDE Layout", "")
	addCmd(idMenuSliderEdit, tr("m_slider_edit", "Interactive SliderEdit (% / Δ / Abs)..."), "Live 2D/3D Slider", "Ctrl+Alt+S")
	addCmd(idMenuBulkEdit, tr("m_bulk_edit", "Multi-Map Bulk Edit..."), "Batch Atomic Expression", "")
	addCmd(idMenuValueSearch, tr("m_value_search", "Physical Numeric Value Search (±Tol)..."), "ROM Search + Create Map", "Ctrl+Alt+F")
	addCmd(idMenuRowBar, tr("m_row_bar", "2D Table: Right Row Bar (Sparkline)"), "Toggle Row Bar", "")
	addCmd(idMenuDatalogViewer, tr("m_datalog_viewer", "Datalog Viewer & PullDetector (2D/3D Trace)..."), "VehiCAL / VCDS / ME7Logger / Neural", "Ctrl+Alt+L")
	addCmd(idMenuCellTraceToggle, tr("m_cell_trace", "Live Cell Tracing 2D/3D (Datalog Overlay)"), "Toggle Live RPM x Load Trace", "")
	addCmd(idMenuConsensusHub, tr("m_consensus_hub", "TwinFinder & LEGION Consensus -> Neural v3..."), "MinHash + Consensus -> LoRA", "Ctrl+Alt+M")
	addCmd(idMenuTranslateDAMOS, tr("m_damos_tr_1c", "1-Click Bosch DAMOS Translator (Offline)"), "German Bosch -> 36 Languages", "Ctrl+Alt+T")
	addCmd(idMenuDAMOSDisplayMode, tr("m_damos_mode", "Explorer Display: ID / Translated / Both"), "Cycle DAMOS Map Labels", "")
	addCmd(idMenuAIToolsCatalog, tr("m_ai_tools", "AI Agent Toolkit (56 Deterministic Tools)..."), "Inspect & Run AI Tools + Cost", "")
	addCmd(idMenuLuaSandbox, tr("m_lua_sandbox", "Lua 5.4 WinOLS Scripting Sandbox (108 API)..."), "Pure-Go Lua 5.4 + SHA-256 Zero-Trust", "Ctrl+Alt+U")
	addCmd(idMenuAIAssistant, tr("ai_menu_agent", "Asistente IA (Analizar / Proponer)..."), "Multi-turn AI", "Ctrl+Shift+A")
	addCmd(idMenuAIConfig, tr("ai_menu_cfg", "Configuración IA (Local / BYOK)..."), "DPAPI keys", "")
	addCmd(idMenuNeuralPacks, tr("ai_menu_neural", "Motor Neuronal & Packs (.bpack)..."), "INT8 + LoRA", "")
	addCmd(idMenuFullManual, tr("m_full_manual", "Manual completo de uso (Formatos, Diffs, Offsets, Hexdump)..."), "Offline Manual (?)", "")
	addCmd(idMenuImportBinAsVersion, tr("m_imp_bin_ver", "Importar archivo como nueva versión para comparar..."), "Version Diff", "")
	addCmd(idMenuExportKP, tr("m_export_kp", "Exportar Map Pack WinOLS (.kp)..."), "WinOLS v292 .kp", "")
	addCmd(idMenuToggleAutoDetect, tr("m_auto_detect_maps", "Auto-detectar mapas al abrir .bin"), "Optional Auto-Detect", "")
	addCmd(idMenuCheckUpdates, tr("m_check_updates", "Buscar actualizaciones (Binols + Motor Neuronal)..."), "Daily OTA + GitHub Releases", "")
	addCmd(idMenuTextScaleUp, tr("m_text_scale_up", "Tamaño de texto: Aumentar (+)"), "HiDPI / 13.3\" UI Scale", "")
	addCmd(idMenuTextScaleDown, tr("m_text_scale_down", "Tamaño de texto: Reducir (-)"), "HiDPI / 13.3\" UI Scale", "")
	addCmd(idMenuTextScaleAuto, tr("m_text_scale_auto", "Tamaño de texto: Auto (DPI)"), "Per-Monitor V2 Auto DPI", "")
	addCmd(idMenuTextScale75, tr("ui_text_size_lbl", "Tamaño de texto")+" 75%", "Compact UI Scale 75%", "")
	addCmd(idMenuTextScale85, tr("ui_text_size_lbl", "Tamaño de texto")+" 85%", "Compact UI Scale 85%", "")
	addCmd(idMenuTextScale125, tr("ui_text_size_lbl", "Tamaño de texto")+" 125%", "UI Scale 125%", "")
	addCmd(idMenuTextScale150, tr("ui_text_size_lbl", "Tamaño de texto")+" 150%", "UI Scale 150%", "")
	addCmd(idMenuTextScale175, tr("ui_text_size_lbl", "Tamaño de texto")+" 175%", "UI Scale 175%", "")
	addCmd(idMenuTextScale200, tr("ui_text_size_lbl", "Tamaño de texto")+" 200%", "UI Scale 200%", "")
	addCmd(idMenuToggle2D3D, tr("m_toggle_2d3d", "Alternar rápido 2D ⇄ 3D"), "Quick 2D/3D Switch", "")
	addCmd(idMenuBg2D3DToggle, tr("m_bg2d3d_toggle", "Fondo 2D/3D visible"), "Toggle 2D/3D Background", "B")
	addCmd(idMenuBg2D3DCustom, tr("m_bg2d3d_custom", "Cambiar imagen de fondo 2D/3D..."), "Custom PNG/JPG Background", "")
	addCmd(idMenuMapCell75, tr("ui_cell_size_lbl", "Tamaño de celda")+" 75%", "Fit Full Map On Screen", "")
	addCmd(idMenuMapCell100, tr("ui_cell_size_lbl", "Tamaño de celda")+" 100%", "Standard Map Cell Size", "")
	addCmd(idMenuMapCell120, tr("ui_cell_size_lbl", "Tamaño de celda")+" 120%", "Large Map Cell Size", "")
	addCmd(idTopMenuTheme, tr("m_themes", "Temas / Apariencia..."), "18+ Dark themes + Text Size", "")

	// 2. Mapas definidos en el ECU actual
	if g != nil && g.ecu != nil {
		for i := range g.ecu.Caracteristicas {
			c := &g.ecu.Caracteristicas[i]
			addrTxt := ""
			var resolved uint64
			if c.Address != nil {
				resolved = *c.Address
				if g.img != nil {
					if off, ok := g.ecu.ResolverDireccion(g.img, *c.Address); ok {
						resolved = off
					}
				}
				addrTxt = fmt.Sprintf("0x%06X", resolved)
			}
			sub := formatDimsShort(c.Dims)
			if c.Unit != "" {
				sub += " · " + c.Unit
			}
			if addrTxt != "" {
				sub += " @ " + addrTxt
			}
			if c.Descripcion != "" && c.Descripcion != c.Nombre {
				sub += " — " + c.Descripcion
			}
			items = append(items, cmdPaletteItem{
				Category: "MAP",
				Title:    c.Nombre,
				Subtitle: sub,
				Shortcut: addrTxt,
				MapIdx:   i,
				Addr:     resolved,
				VerIdx:   -1,
			})
		}
	}

	// 3. Marcadores del proyecto
	if g != nil {
		for _, bm := range g.bookmarks {
			items = append(items, cmdPaletteItem{
				Category: "BM",
				Title:    bm.Label,
				Subtitle: bm.Note,
				Shortcut: fmt.Sprintf("0x%06X", bm.Addr),
				Addr:     bm.Addr,
				MapIdx:   -1,
				VerIdx:   -1,
			})
		}
	}

	// 4. Ramas / Versiones .bproj
	if g != nil && g.proyecto != nil {
		for i, v := range g.proyecto.Versions {
			items = append(items, cmdPaletteItem{
				Category: "VER",
				Title:    fmt.Sprintf("%s (%s)", v.Name, v.ID),
				Subtitle: fmt.Sprintf("%d B diff", v.DiffCount),
				Shortcut: v.ID,
				VerIdx:   i,
				MapIdx:   -1,
			})
		}
	}

	// 5. Temas instalados (18 oficiales + temas .btheme de usuario)
	for _, th := range allAvailableThemes() {
		items = append(items, cmdPaletteItem{
			Category: "THM",
			Title:    th.Name,
			Subtitle: fmt.Sprintf("Theme [%s]", th.Style),
			Shortcut: th.ID,
			ThemeID:  th.ID,
			MapIdx:   -1,
			VerIdx:   -1,
		})
	}
	return items
}

// filtrarCatalogoPaleta aplica coincidencia difusa sin separadores e inyecta salto Hex directo si aplica.
func (g *guiAppState) filtrarCatalogoPaleta(all []cmdPaletteItem, query string) []cmdPaletteItem {
	q := strings.TrimSpace(query)
	if q == "" {
		out := make([]cmdPaletteItem, len(all))
		copy(out, all)
		if len(out) > 250 {
			out = out[:250]
		}
		return out
	}

	var matched []cmdPaletteItem
	// Si empieza por 0x, $, +0x o -0x y hay binario cargado, ofrecer salto directo a dirección
	if g != nil && g.img != nil && (strings.HasPrefix(q, "0x") || strings.HasPrefix(q, "0X") || strings.HasPrefix(q, "$") || strings.HasPrefix(q, "+") || strings.HasPrefix(q, "-") || strings.EqualFold(q, "EOF")) {
		cur, _ := g.direccionCursorActual()
		if addr, err := parsearDireccionGoto(q, cur, g.hexOriginAddr(), uint64(g.img.TotalBytes())); err == nil {
			matched = append(matched, cmdPaletteItem{
				Category: "HEX",
				Title:    fmt.Sprintf("%s 0x%06X", tr("goto_dlg_title", "Go to Address"), addr),
				Subtitle: q,
				Shortcut: "Enter",
				Score:    2000,
				Addr:     addr,
				MapIdx:   -1,
				VerIdx:   -1,
			})
		}
	}

	tokens := strings.Fields(q)
	for _, it := range all {
		hay := it.Category + " " + it.Title + " " + it.Subtitle + " " + it.Shortcut
		total := 0
		okAll := true
		for _, tk := range tokens {
			sc := binols.PuntajeCoincidenciaDifusa(tk, it.Title)
			if sc == 0 {
				sc = binols.PuntajeCoincidenciaDifusa(tk, hay) * 7 / 10
			}
			if sc <= 0 {
				okAll = false
				break
			}
			total += sc
		}
		if okAll {
			// Ligera prioridad a comandos y mapas frente a temas a igualdad de score
			if it.Category == "CMD" {
				total += 15
			} else if it.Category == "MAP" {
				total += 10
			}
			cp := it
			cp.Score = total
			matched = append(matched, cp)
		}
	}

	sort.SliceStable(matched, func(i, j int) bool {
		return matched[i].Score > matched[j].Score
	})
	if len(matched) > 250 {
		matched = matched[:250]
	}
	return matched
}

func (g *guiAppState) abrirPaletaComandos() {
	if activeCmdPaletteDlg != nil && activeCmdPaletteDlg.hwnd != 0 {
		fnShowWindow.Call(uintptr(activeCmdPaletteDlg.hwnd), 9) // SW_RESTORE
		fnSetFocus.Call(uintptr(activeCmdPaletteDlg.edtQuery))
		fnSendMessageW.Call(uintptr(activeCmdPaletteDlg.edtQuery), gEMSetSel, 0, ^uintptr(0))
		return
	}

	cls := utf16Ptr("BinolsCmdPaletteClass")
	hCur, _, _ := fnLoadCursorW.Call(0, gIDCArrow)
	hIconBig, hIconSm := crearIconosPikachu()
	wc := gWndClassExW{
		cbSize:        uint32(unsafe.Sizeof(gWndClassExW{})),
		style:         0x0008, // CS_DBLCLKS
		lpfnWndProc:   syscall.NewCallback(cmdPaletteWndProc),
		hInstance:     g.hInst,
		hIcon:         hIconBig,
		hCursor:       syscall.Handle(hCur),
		hbrBackground: g.brushBg,
		lpszClassName: cls,
		hIconSm:       hIconSm,
	}
	fnRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	all := g.construirCatalogoPaletaComandos()
	dlg := &cmdPaletteDialogState{
		parent:   g,
		allItems: all,
		filtered: g.filtrarCatalogoPaleta(all, ""),
		selIdx:   0,
	}
	activeCmdPaletteDlg = dlg

	style := uint32(gWSOverlappedWindow | gWSVisible | gWSClipChildren)
	dlgW, dlgH := ajustarTamanoVentanaCliente(660, 420, style, 0)
	px, py := centrarVentanaSobrePadre(g.hwnd, dlgW, dlgH)

	hwnd, _, _ := fnCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(cls)),
		uintptr(unsafe.Pointer(utf16Ptr("Binols 7.3.2 — "+tr("cpal_dlg_title", "Paleta de Comandos (Ctrl+K)")))),
		uintptr(style),
		uintptr(px), uintptr(py), uintptr(dlgW), uintptr(dlgH),
		uintptr(g.hwnd), 0, uintptr(g.hInst), 0,
	)
	if hwnd == 0 {
		activeCmdPaletteDlg = nil
		return
	}
	dlg.hwnd = syscall.Handle(hwnd)
	activarBarraTituloOscura(dlg.hwnd)
	aplicarIconoVentanaPikachu(dlg.hwnd, hIconBig, hIconSm)

	ed, _, _ := fnCreateWindowExW.Call(0,
		uintptr(unsafe.Pointer(utf16Ptr("EDIT"))),
		uintptr(unsafe.Pointer(utf16Ptr(""))),
		gWSChild|gWSVisible|gWSTabStop|gWSBorder|gESAutoHScroll,
		16, 14, 628, 28,
		uintptr(dlg.hwnd), idCpEdtQuery, uintptr(g.hInst), 0)
	fnSendMessageW.Call(ed, gWMSetFont, uintptr(g.fontMono), 1)
	dlg.edtQuery = syscall.Handle(ed)

	mkBtn := func(txt string, x, y, w, h int32, id uintptr) syscall.Handle {
		ch, _, _ := fnCreateWindowExW.Call(0,
			uintptr(unsafe.Pointer(utf16Ptr("BUTTON"))),
			uintptr(unsafe.Pointer(utf16Ptr(txt))),
			gWSChild|gWSVisible|gWSTabStop|gBSOwnerDraw,
			uintptr(x), uintptr(y), uintptr(w), uintptr(h),
			uintptr(dlg.hwnd), id, uintptr(g.hInst), 0)
		fnSendMessageW.Call(ch, gWMSetFont, uintptr(g.fontUI), 1)
		return syscall.Handle(ch)
	}
	dlg.btnRun = mkBtn(tr("cpal_btn_run", "Ejecutar"), 412, 376, 114, 30, idCpBtnRun)
	dlg.btnClose = mkBtn(tr("btn_close", "Cerrar"), 534, 376, 110, 30, idCpBtnClose)

	dlg.relayout()
	fnShowWindow.Call(uintptr(dlg.hwnd), gSWShow)
	fnUpdateWindow.Call(uintptr(dlg.hwnd))
	fnSetFocus.Call(uintptr(dlg.edtQuery))
}

func (dlg *cmdPaletteDialogState) visibleRows() int {
	vis := int((dlg.listRect.Bottom - (dlg.listRect.Top + 4)) / 28)
	if vis < 1 {
		vis = 1
	}
	return vis
}

func (dlg *cmdPaletteDialogState) moveSelection(delta int) {
	if dlg == nil || len(dlg.filtered) == 0 {
		return
	}
	dlg.selIdx += delta
	if dlg.selIdx < 0 {
		dlg.selIdx = 0
	}
	if dlg.selIdx >= len(dlg.filtered) {
		dlg.selIdx = len(dlg.filtered) - 1
	}
	vis := dlg.visibleRows()
	if dlg.selIdx < dlg.scroll {
		dlg.scroll = dlg.selIdx
	} else if dlg.selIdx >= dlg.scroll+vis {
		dlg.scroll = dlg.selIdx - vis + 1
	}
	dlg.scroll = clampScrollPos(dlg.scroll, vis, len(dlg.filtered))
	fnInvalidateRect.Call(uintptr(dlg.hwnd), 0, 0)
}

func (dlg *cmdPaletteDialogState) executeSelected() {
	if dlg == nil || dlg.parent == nil || dlg.selIdx < 0 || dlg.selIdx >= len(dlg.filtered) {
		return
	}
	it := dlg.filtered[dlg.selIdx]
	g := dlg.parent
	hDlg := dlg.hwnd
	fnDestroyWindow.Call(uintptr(hDlg))

	switch it.Category {
	case "CMD":
		if it.MenuID == idTopMenuTheme {
			g.mostrarDialogoApariencia()
		} else if it.MenuID != 0 {
			fnSendMessageW.Call(uintptr(g.hwnd), gWMCommand, it.MenuID, 0)
		}
	case "MAP":
		if g.ecu != nil && it.MapIdx >= 0 && it.MapIdx < len(g.ecu.Caracteristicas) {
			g.selCharIdx = it.MapIdx
			g.viewTranspose = g.ecu.Caracteristicas[it.MapIdx].Transposed
			g.selRow, g.selCol = 0, 0
			g.selRowStart, g.selColStart = 0, 0
			for fi, ci := range g.filtradas {
				if ci == it.MapIdx {
					g.listSelIdx = fi
					break
				}
			}
			if g.tabActiva >= 3 && !g.triViewActive {
				g.seleccionarTab(0)
			}
			g.sincronizarValorCeldaSeleccionada()
			if g.lvCaracts != 0 {
				fnInvalidateRect.Call(uintptr(g.lvCaracts), 0, 0)
			}
			if g.canvas != 0 {
				fnInvalidateRect.Call(uintptr(g.canvas), 0, 0)
			}
			g.actualizarTituloYEstado(fmt.Sprintf("%s — %s", it.Title, it.Subtitle))
		}
	case "BM", "HEX":
		g.irADireccionGUI(it.Addr)
	case "VER":
		if it.VerIdx >= 0 {
			g.cambiarVersionProyectoGUI(it.VerIdx)
		}
	case "THM":
		if it.ThemeID != "" {
			g.aplicarTemaEnVivo(it.ThemeID)
		}
	}
}

func (dlg *cmdPaletteDialogState) relayout() {
	if dlg == nil || dlg.hwnd == 0 {
		return
	}
	var rc gRect
	fnGetClientRect.Call(uintptr(dlg.hwnd), uintptr(unsafe.Pointer(&rc)))
	cw := rc.Right - rc.Left
	ch := rc.Bottom - rc.Top
	if cw < 380 || ch < 240 {
		return
	}
	const pad = int32(16)
	fnMoveWindow.Call(uintptr(dlg.edtQuery), uintptr(pad), 14, uintptr(cw-2*pad), 28, 1)

	footY := ch - 42
	fnMoveWindow.Call(uintptr(dlg.btnClose), uintptr(cw-pad-110), uintptr(footY), 110, 30, 1)
	fnMoveWindow.Call(uintptr(dlg.btnRun), uintptr(cw-pad-110-8-118), uintptr(footY), 118, 30, 1)

	listBot := footY - 10
	if listBot < 120 {
		listBot = 120
	}
	dlg.listRect = gRect{Left: pad, Top: 50, Right: cw - pad, Bottom: listBot}
	dlg.scroll = clampScrollPos(dlg.scroll, dlg.visibleRows(), len(dlg.filtered))
	fnInvalidateRect.Call(uintptr(dlg.hwnd), 0, 0)
}

func badgeColorForCategory(cat string, th guiTheme) rgbColor {
	switch cat {
	case "MAP":
		return rgbColor{0x10, 0xB9, 0x81}
	case "HEX", "BM":
		return rgbColor{0xF5, 0x9E, 0x0B}
	case "VER":
		return rgbColor{0xA8, 0x55, 0xF7}
	case "THM":
		return rgbColor{0xEC, 0x48, 0x99}
	default:
		return th.Accent
	}
}

func cmdPaletteWndProc(hwnd syscall.Handle, msg uint32, wParam, lParam uintptr) uintptr {
	dlg := activeCmdPaletteDlg
	if dlg == nil || dlg.hwnd != hwnd {
		r, _, _ := fnDefWindowProcW.Call(uintptr(hwnd), uintptr(msg), wParam, lParam)
		return r
	}
	g := dlg.parent
	switch msg {
	case gWMGetMinMaxInfo:
		if lParam != 0 {
			mmi := (*aiMinMaxInfo)(ptrFromLParam(lParam))
			mmi.MinTrackSize.X = 480
			mmi.MinTrackSize.Y = 300
			return 0
		}
	case gWMSize:
		dlg.relayout()
		return 0
	case gWMEraseBkgnd:
		return 1
	case gWMCtlColorEdit:
		th := currentTheme()
		edBg := darkenRGB(th.Bg, 0.12)
		fnSetTextColor.Call(wParam, gRGB(th.Text.r, th.Text.g, th.Text.b))
		fnSetBkColor.Call(wParam, gRGB(edBg.r, edBg.g, edBg.b))
		return uintptr(g.brushEditor)
	case gWMDrawItem:
		if lParam != 0 {
			dis := (*drawItemStruct)(ptrFromLParam(lParam))
			dibujarBotonDialogoOscuro(dis, dis.ctlID == idCpBtnRun, false, g.fontUI)
			return 1
		}
	case gWMPaint:
		var ps gPaintStruct
		hdc, _, _ := fnBeginPaint.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&ps)))
		if hdc != 0 {
			var cr gRect
			fnGetClientRect.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&cr)))
			w, h := cr.Right-cr.Left, cr.Bottom-cr.Top
			if w > 0 && h > 0 {
				memDC, _, _ := fnCreateCompatibleDC.Call(hdc)
				memBmp, _, _ := fnCreateCompatibleBitmap.Call(hdc, uintptr(w), uintptr(h))
				oldBmp, _, _ := fnSelectObject.Call(memDC, memBmp)
				dc := syscall.Handle(memDC)
				th := currentTheme()
				fillSolidRect(dc, 0, 0, w, h, th.Bg.r, th.Bg.g, th.Bg.b)

				rc := dlg.listRect
				fillSolidRect(dc, rc.Left, rc.Top, rc.Right, rc.Bottom, th.Panel.r, th.Panel.g, th.Panel.b)
				frameSolidRect(dc, rc.Left, rc.Top, rc.Right, rc.Bottom, th.Border.r, th.Border.g, th.Border.b)

				rowH := int32(28)
				visRows := dlg.visibleRows()
				dlg.scroll = clampScrollPos(dlg.scroll, visRows, len(dlg.filtered))
				needSB := len(dlg.filtered) > visRows
				contentR := rc.Right - 2
				if needSB {
					contentR = rc.Right - 16
				}

				if len(dlg.filtered) == 0 {
					dlg.vScroll.visible = false
					drawTextAt(dc, g.fontUI, tr("no_match", "No filter matches"),
						rc.Left+14, rc.Top+14, rc.Right-14, rc.Top+42, th.Muted.r, th.Muted.g, th.Muted.b, gDTLeft|gDTVCenter|gDTSingleLine)
				} else {
					for i := 0; i < visRows; i++ {
						idx := dlg.scroll + i
						if idx < 0 || idx >= len(dlg.filtered) {
							break
						}
						it := dlg.filtered[idx]
						ry := rc.Top + 2 + int32(i)*rowH
						if ry+rowH > rc.Bottom-1 {
							break
						}
						if idx == dlg.selIdx {
							selBg := blendRGB(th.Panel, th.Accent, 0.25)
							fillSolidRect(dc, rc.Left+2, ry, contentR, ry+rowH-1, selBg.r, selBg.g, selBg.b)
						} else if i%2 == 1 {
							alt := blendRGB(th.Panel, th.Surface, 0.35)
							fillSolidRect(dc, rc.Left+2, ry, contentR, ry+rowH-1, alt.r, alt.g, alt.b)
						}

						bCol := badgeColorForCategory(it.Category, th)
						bBg := blendRGB(th.Surface, bCol, 0.22)
						fillSolidRect(dc, rc.Left+8, ry+5, rc.Left+50, ry+rowH-5, bBg.r, bBg.g, bBg.b)
						frameSolidRect(dc, rc.Left+8, ry+5, rc.Left+50, ry+rowH-5, bCol.r, bCol.g, bCol.b)
						drawTextAt(dc, g.fontMono, it.Category, rc.Left+8, ry+5, rc.Left+50, ry+rowH-5, th.Text.r, th.Text.g, th.Text.b, gDTCenter|gDTVCenter|gDTSingleLine)

						rightLimit := contentR - 8
						if it.Shortcut != "" {
							scW := int32(len(it.Shortcut)*8 + 14)
							if scW < 64 {
								scW = 64
							}
							drawTextAt(dc, g.fontMono, it.Shortcut, rightLimit-scW, ry, rightLimit, ry+rowH, th.Muted.r, th.Muted.g, th.Muted.b, 0x0002|gDTVCenter|gDTSingleLine)
							rightLimit -= scW + 8
						}

						lbl := it.Title
						if it.Subtitle != "" {
							lbl += "   — " + it.Subtitle
						}
						drawTextAt(dc, g.fontUI, lbl, rc.Left+58, ry, rightLimit, ry+rowH, th.Text.r, th.Text.g, th.Text.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000|0x00000800)
					}
					if needSB {
						dlg.vScroll.Draw(dc, rc.Right-15, rc.Top+2, rc.Right-1, rc.Bottom-1, dlg.scroll, visRows, len(dlg.filtered))
					} else {
						dlg.vScroll.visible = false
					}
				}

				hint := fmt.Sprintf(tr("cpal_hint_fmt", "%d resultado(s)  |  ↑/↓ · Enter · Esc"), len(dlg.filtered))
				drawTextAt(dc, g.fontUI, hint, 16, h-40, w-248, h-14, th.Muted.r, th.Muted.g, th.Muted.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000|0x00000800)

				fnBitBlt.Call(hdc, 0, 0, uintptr(w), uintptr(h), memDC, 0, 0, gSRCCOPY)
				fnSelectObject.Call(memDC, oldBmp)
				fnDeleteObject.Call(memBmp)
				fnDeleteDC.Call(memDC)
			}
			fnEndPaint.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&ps)))
		}
		return 0
	case gWMMouseMove:
		y := int32(int16((lParam >> 16) & 0xFFFF))
		if handled, newPos := dlg.vScroll.OnMouseMove(y); handled && newPos != dlg.scroll {
			dlg.scroll = newPos
			fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			return 0
		}
	case gWMLButtonUp:
		if dlg.vScroll.OnLButtonUp() {
			fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			return 0
		}
	case 0x020A: // WM_MOUSEWHEEL
		delta := int16((wParam >> 16) & 0xFFFF)
		next := dlg.scroll
		if delta > 0 {
			next -= 3
		} else if delta < 0 {
			next += 3
		}
		next = clampScrollPos(next, dlg.visibleRows(), len(dlg.filtered))
		if next != dlg.scroll {
			dlg.scroll = next
			fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
		}
		return 0
	case gWMLButtonDown:
		x := int32(int16(lParam & 0xFFFF))
		y := int32(int16((lParam >> 16) & 0xFFFF))
		if handled, newPos := dlg.vScroll.OnLButtonDown(hwnd, x, y); handled {
			dlg.scroll = newPos
			fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			return 0
		}
		rc := dlg.listRect
		contentR := rc.Right
		if dlg.vScroll.visible {
			contentR = dlg.vScroll.rect.Left
		}
		if x >= rc.Left && x < contentR && y >= rc.Top+2 && y <= rc.Bottom {
			idx := dlg.scroll + int((y-(rc.Top+2))/28)
			if idx >= 0 && idx < len(dlg.filtered) {
				dlg.selIdx = idx
				fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			}
		}
		return 0
	case 0x0203: // WM_LBUTTONDBLCLK -> ejecutar inmediatamente
		x := int32(int16(lParam & 0xFFFF))
		y := int32(int16((lParam >> 16) & 0xFFFF))
		rc := dlg.listRect
		if x >= rc.Left && x < rc.Right-16 && y >= rc.Top+2 && y <= rc.Bottom {
			idx := dlg.scroll + int((y-(rc.Top+2))/28)
			if idx >= 0 && idx < len(dlg.filtered) {
				dlg.selIdx = idx
				dlg.executeSelected()
			}
		}
		return 0
	case gWMCommand:
		id := int(wParam & 0xFFFF)
		notif := int((wParam >> 16) & 0xFFFF)
		switch id {
		case idCpEdtQuery:
			if notif == gENChange {
				q := getCtrlText(dlg.edtQuery)
				dlg.filtered = g.filtrarCatalogoPaleta(dlg.allItems, q)
				dlg.selIdx = 0
				dlg.scroll = 0
				fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			}
			return 0
		case idCpBtnRun:
			dlg.executeSelected()
			return 0
		case idCpBtnClose:
			fnDestroyWindow.Call(uintptr(hwnd))
			return 0
		}
	case gWMDestroy:
		activeCmdPaletteDlg = nil
		return 0
	}
	r, _, _ := fnDefWindowProcW.Call(uintptr(hwnd), uintptr(msg), wParam, lParam)
	return r
}
