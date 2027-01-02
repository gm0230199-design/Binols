//go:build windows

// Custom dark top menu bar & dark native Win32 popup menus matching the exact
// binols dark palette (zero light-mode Win32 HMENU chrome), plus live
// 10-language switching without restart.
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package main

import (
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"unsafe"
)

var (
	fnGetWindowRect        = u32.NewProc("GetWindowRect")
	fnGetSystemMetrics     = u32.NewProc("GetSystemMetrics")
	fnMenuGetDC            = u32.NewProc("GetDC")
	fnMenuReleaseDC        = u32.NewProc("ReleaseDC")
	fnGetTextExtentPoint32 = g32.NewProc("GetTextExtentPoint32W")
)

const (
	idTopMenuBase  = 1450 // 1450..1457 (Proyecto, Editar, ECU, Vista, Varios, Ventana, Idioma, ?)
	idTopMenuTheme = 1458 // Botón de configuración (engranaje) para cambio de tema en vivo
	idLangBase     = 1470 // 1470..1505 (36 languages: 24 EU + Asia + global)
	idThemeBase    = 1520 // 1520..1599 (18 official live themes + user .btheme themes)
	menuBarH      = 32

	gWSPopup      = 0x80000000
	gWSExTopmost  = 0x00000008
	gWSExToolWin  = 0x00000080
	gCSDropShadow = 0x00020000
	gWMActivate   = 0x0006
	gWMKillFocus  = 0x0008
	gSMCXScreen   = 0
	gSMCYScreen   = 1

	darkPopPadX   = 14
	darkPopPadY   = 6
	darkPopItemH  = 30
	darkPopSepH   = 9
	darkPopCheckW = 20
)

type gSize struct {
	CX int32
	CY int32
}

type darkMenuItem struct {
	id       uintptr
	label    string
	shortcut string
	checked  bool
	isSep    bool
}

type darkPopupState struct {
	parent     *guiAppState
	targetHwnd syscall.Handle
	hwnd       syscall.Handle
	btnID      uint32
	items      []darkMenuItem
	itemLefts  []int32
	itemTops   []int32
	itemHs     []int32
	cols       int
	colW       int32
	hoverIdx   int
	width      int32
	height     int32
	contentH   int32
	scrollY    int
	vScroll    darkVScrollBar
}

var (
	darkPopupOnce  sync.Once
	activeDarkMenu *darkPopupState
)

var menuBarKeys = [8][2]string{
	{"m_proj", "Proyecto"},
	{"m_edit", "Editar"},
	{"m_ecu", "ECU"},
	{"m_view", "Vista"},
	{"m_misc", "Varios"},
	{"m_win", "Ventana"},
	{"m_lang", "Idioma"},
	{"m_help", "?"},
}

func (g *guiAppState) crearBarraMenuOscura() {
	btnStyle := uint32(gWSChild | gWSVisible | gBSOwnerDraw)
	for i := 0; i < 8; i++ {
		lbl := tr(menuBarKeys[i][0], menuBarKeys[i][1])
		if i == 6 {
			lbl = fmt.Sprintf("%s (%s)", lbl, strings.ToUpper(activeLang))
		}
		g.menuBtns[i] = g.mkCtrl(0, "BUTTON", lbl, btnStyle, uintptr(idTopMenuBase+i), g.fontUI)
	}
	g.btnThemeCfg = g.mkCtrl(0, "BUTTON", "", btnStyle, uintptr(idTopMenuTheme), g.fontUI)
}

func (g *guiAppState) posicionarBarraMenuOscura(w int) {
	mh := uiMenuBarH()
	x := uiPx(6)
	hdc, _, _ := fnMenuGetDC.Call(uintptr(g.hwnd))
	var oldF uintptr
	if hdc != 0 && g.fontUI != 0 {
		oldF, _, _ = fnSelectObject.Call(hdc, uintptr(g.fontUI))
	}
	padBtn := uiPx(36)
	minBtn := uiPx(42)
	gapBtn := uiPx(4)
	gearW := uiPx(34)
	for i := 0; i < 8; i++ {
		bw := uiPx(76)
		if hdc != 0 && g.menuBtns[i] != 0 {
			txt := getCtrlText(g.menuBtns[i])
			u16 := syscall.StringToUTF16(txt)
			if len(u16) > 1 {
				var sz gSize
				fnGetTextExtentPoint32.Call(hdc, uintptr(unsafe.Pointer(&u16[0])), uintptr(len(u16)-1), uintptr(unsafe.Pointer(&sz)))
				bw = int(sz.CX) + padBtn
			}
		}
		if bw < minBtn {
			bw = minBtn
		}
		fnMoveWindow.Call(uintptr(g.menuBtns[i]), uintptr(x), 2, uintptr(bw), uintptr(mh-4), 1)
		x += bw + gapBtn
	}
	if g.btnThemeCfg != 0 && w > gearW+uiPx(24) {
		fnMoveWindow.Call(uintptr(g.btnThemeCfg), uintptr(w-gearW-uiPx(6)), 2, uintptr(gearW), uintptr(mh-4), 1)
	}
	if hdc != 0 {
		if oldF != 0 {
			fnSelectObject.Call(hdc, oldF)
		}
		fnMenuReleaseDC.Call(uintptr(g.hwnd), hdc)
	}
}

// pintarBotonMenuSuperior dibuja los 8 botones de la barra superior con el
// mismo tema oscuro uniforme que la GUI (sin excepciones de color).
func (g *guiAppState) pintarBotonMenuSuperior(dis *drawItemStruct) {
	hdc := dis.hDC
	rc := dis.rcItem
	th := currentTheme()
	activo := (dis.itemState&gODSSelected) != 0 || (g.openMenuBtn != 0 && g.openMenuBtn == dis.ctlID)

	if activo {
		actBg := blendRGB(th.Panel, th.Accent, 0.22)
		fillSolidRect(hdc, rc.Left, rc.Top, rc.Right, rc.Bottom, actBg.r, actBg.g, actBg.b)
		frameSolidRect(hdc, rc.Left, rc.Top, rc.Right, rc.Bottom, th.Accent.r, th.Accent.g, th.Accent.b)
	} else {
		fillSolidRect(hdc, rc.Left, rc.Top, rc.Right, rc.Bottom, th.Panel.r, th.Panel.g, th.Panel.b)
	}
	if dis.ctlID == idTopMenuTheme {
		cx := (rc.Left + rc.Right) / 2
		cy := (rc.Top + rc.Bottom) / 2
		col := th.Muted
		if activo {
			col = th.Accent
		} else {
			col = blendRGB(th.Text, th.Accent, 0.35)
		}
		drawGearIcon(hdc, cx, cy, col)
		return
	}
	txt := getCtrlText(dis.hwndItem)
	if activo {
		drawTextAt(hdc, g.fontUI, txt, rc.Left+2, rc.Top, rc.Right-2, rc.Bottom, 0xFF, 0xFF, 0xFF, gDTCenter|gDTVCenter|gDTSingleLine)
	} else {
		drawTextAt(hdc, g.fontUI, txt, rc.Left+2, rc.Top, rc.Right-2, rc.Bottom, th.Text.r, th.Text.g, th.Text.b, gDTCenter|gDTVCenter|gDTSingleLine)
	}
}

func (g *guiAppState) abrirPopupTemas() {
	if activeDarkMenu != nil && activeDarkMenu.btnID == idTopMenuTheme {
		cerrarPopupOscuro()
		return
	}
	cerrarPopupOscuro()
	allTh := allAvailableThemes()
	items := make([]darkMenuItem, 0, len(allTh)+2)
	for i, th := range allTh {
		if i >= 75 {
			break
		}
		items = append(items, darkMenuItem{
			id:      uintptr(idThemeBase + i),
			label:   th.Name,
			checked: th.ID == activeThemeID,
		})
	}
	items = append(items,
		darkMenuItem{isSep: true},
		darkMenuItem{id: idMenuThemeEditor, label: tr("m_theme_editor", "Editor de Temas (.btheme / .rx14theme)...")},
	)
	g.mostrarPopupOscuroAnchor(g.btnThemeCfg, idTopMenuTheme, items)
}

func cerrarPopupOscuro() {
	if activeDarkMenu == nil {
		return
	}
	st := activeDarkMenu
	activeDarkMenu = nil
	if st.parent != nil {
		prev := st.parent.openMenuBtn
		st.parent.openMenuBtn = 0
		if prev >= idTopMenuBase && prev < idTopMenuBase+8 {
			fnInvalidateRect.Call(uintptr(st.parent.menuBtns[prev-idTopMenuBase]), 0, 1)
		} else if prev == idTopMenuTheme && st.parent.btnThemeCfg != 0 {
			fnInvalidateRect.Call(uintptr(st.parent.btnThemeCfg), 0, 1)
		}
	}
	if st.hwnd != 0 {
		h := st.hwnd
		st.hwnd = 0
		fnDestroyWindow.Call(uintptr(h))
	}
}

func (g *guiAppState) abrirMenuPopup(idx int) {
	if idx < 0 || idx > 7 {
		return
	}
	ctlID := uint32(idTopMenuBase + idx)
	if activeDarkMenu != nil && activeDarkMenu.btnID == ctlID {
		cerrarPopupOscuro()
		return
	}
	cerrarPopupOscuro()

	var items []darkMenuItem
	add := func(id uintptr, txt string) {
		lbl, sc := txt, ""
		if p := strings.IndexByte(txt, '\t'); p >= 0 {
			lbl = txt[:p]
			sc = txt[p+1:]
		}
		items = append(items, darkMenuItem{id: id, label: lbl, shortcut: sc})
	}
	addChk := func(id uintptr, txt string, chk bool) {
		lbl, sc := txt, ""
		if p := strings.IndexByte(txt, '\t'); p >= 0 {
			lbl = txt[:p]
			sc = txt[p+1:]
		}
		items = append(items, darkMenuItem{id: id, label: lbl, shortcut: sc, checked: chk})
	}
	sep := func() {
		items = append(items, darkMenuItem{isSep: true})
	}

	switch idx {
	case 0: // Proyecto
		add(idMenuNewTab, tr("ws_new_tab", "Nueva pestaña de proyecto")+"\tCtrl+Shift+T")
		add(idMenuCloseTab, tr("ws_close_tab", "Cerrar pestaña actual")+"\tCtrl+W")
		add(idMenuProjectsMgr, tr("m_projects_mgr", "Gestor de proyectos en PC (.bproj)...")+"\tCtrl+Shift+O")
		sep()
		add(idMenuAbrirA2L, tr("open_a2l", "Abrir definición A2L / DAMOS / XDF / CSV...")+"\tCtrl+O")
		add(idMenuAbrirA2LSelectivo, tr("m_open_a2l_sel", "Importar A2L selectivo (Filtro y Compatibilidad)..."))
		add(idMenuAbrirBin, tr("open_bin", "Abrir Binario (.bin / .hex / .s19)...")+"\tCtrl+B")
		add(idMenuOpenProj, tr("m_open_proj", "Abrir proyecto (.bproj)..."))
		add(idMenuSaveProj, tr("m_save_proj", "Guardar proyecto (.bproj)..."))
		add(idMenuNewVer, tr("m_new_ver", "Nueva versión (snapshot actual)"))
		add(idMenuImportBinAsVersion, tr("m_imp_bin_ver", "Importar archivo como nueva versión para comparar..."))
		add(idMenuSwitchVer, tr("m_switch_ver", "Versiones del proyecto..."))
		add(idMenuBranches, tr("m_branches", "Ramas rápidas por deltas...")+"\tCtrl+Alt+B")
		add(idMenuHexCompare, tr("m_hex_compare", "Comparador Hex Universal & ROM Linking...")+"\tCtrl+Alt+H")
		add(idMenuCompararBin, tr("cmp_bin", "Comparar con otro binario (Diff)..."))
		add(idMenuSmartImport, tr("m_smart_import", "Importar binario similar..."))
		add(idMenuDiffOffset, tr("diff_off_menu", "Sync / Compare Diff Offset..."))
		add(idMenuProjProps, tr("m_proj_props", "Propiedades del Proyecto..."))
		add(idMenuVehicleDB, tr("m_vehicle_db", "Catálogo de Vehículos y ECUs..."))
		add(idMenuAbrirOLCKP, tr("imp_ols", "Importar WinOLS (.ols / .olsx / .kp / .olc / .zip)..."))
		add(idMenuKPImportPro, tr("m_kp_import_pro", "Importar Map Pack Pro (.kp / .ols, Overview + Offset)..."))
		add(idMenuVAGImport, tr("m_vag_import", "Extractor Flash VAG (.frf / .sgo / .odx)..."))
		sep()
		add(idMenuGuardarBin, tr("save", "Guardar binario (.bak)")+"\tCtrl+S")
		add(idMenuGuardarComo, tr("save_as", "Guardar binario como (.bin/.hex/.s19)...")+"\tCtrl+Shift+S")
		add(idMenuExportOLS, tr("m_export_ols", "Exportar proyecto WinOLS (.ols)..."))
		add(idMenuExportKP, tr("m_export_kp", "Exportar Map Pack WinOLS (.kp)..."))
		add(idMenuExportCSV, tr("exp_csv", "Exportar CSV..."))
		add(idMenuExportXLSX, tr("exp_xlsx", "Exportar Excel (.xlsx)..."))
		add(idMenuExpXDF, tr("exp_xdf", "Exportar Map Pack (.xdf)..."))
		add(idMenuExpA2L, tr("exp_a2l", "Exportar A2L (.a2l)..."))
		add(idMenuPatchesHub, tr("m_patches_hub", "Parches Portables (.bpatch/.rxpatch) & Listas..."))
		add(idMenuTuneReport, tr("m_tune_report", "Generar Informe HTML Global (PDF)..."))
		add(idMenuExpPatch, tr("exp_patch", "Exportar parche Diff (.json)..."))
		add(idMenuImpPatch, tr("imp_patch", "Aplicar parche Diff (.json)..."))
		add(idMenuSegmentos, tr("tab_proj", "Proyecto"))
		if rec := cargarArchivosRecientes(); len(rec) > 0 {
			sep()
			for i, rp := range rec {
				lbl := filepath.Base(rp)
				if len(lbl) > 34 {
					lbl = lbl[:31] + "..."
				}
				add(uintptr(idMenuRecentBase+i), fmt.Sprintf("%d. %s", i+1, lbl))
			}
		}
		sep()
		add(idMenuSalir, tr("exit", "Salir"))
	case 1: // Editar
		add(idMenuCmdPalette, tr("m_cmd_palette", "Paleta de Comandos...")+"\tCtrl+K")
		sep()
		add(idMenuDeshacer, tr("undo", "Deshacer")+"\tCtrl+Z")
		add(idMenuRehacer, tr("redo", "Rehacer")+"\tCtrl+Y")
		sep()
		add(idMenuCopiar, tr("m_copy", "Copiar")+"\tCtrl+C")
		add(idMenuPegar, tr("m_paste", "Pegar")+"\tCtrl+V")
		add(idMenuSelTodo, tr("m_sel_all", "Seleccionar todo")+"\tCtrl+A")
		add(idMenuCopiarDir, tr("m_copy_addr", "Copiar dirección"))
		add(idMenuGotoAddr, tr("m_goto_addr", "Ir a dirección...")+"\tCtrl+G")
		add(idMenuBookmarks, tr("m_bookmarks", "Marcadores / Comentarios...")+"\tCtrl+F5")
		sep()
		add(idMenuAplicarVal, tr("apply", "Aplicar")+"\tEnter")
		add(idMenuDeltaMas, tr("m_inc1", "Incrementar (+1)")+"\t+")
		add(idMenuDeltaMenos, tr("m_dec1", "Decrementar (-1)")+"\t-")
		add(idMenuSmooth, tr("m_smooth", "Suavizar (Gaussiano)")+"\tS")
		add(idMenuInterpolate, tr("m_interp", "Interpolar (2D/1D)")+"\tI")
		add(idMenuRoundLimit, tr("m_round_limit", "Redondear / Limitar valores...")+"\tCtrl+Alt+R")
		add(idMenuRamp, tr("m_ramp", "Rampa progresiva (a..b)..."))
		add(idMenuRepeatLast, tr("m_repeat_last", "Repetir última edición (Otra vez)")+"\tF4 / F9")
		add(idMenuSliderEdit, tr("m_slider_edit", "Interactive SliderEdit (% / Δ / Abs)...")+"\tCtrl+Alt+S")
		add(idMenuBulkEdit, tr("m_bulk_edit", "Multi-Map Bulk Edit..."))
		add(idMenuValueSearch, tr("m_value_search", "Physical Numeric Value Search (±Tol)...")+"\tCtrl+Alt+F")
		add(idMenuRestaurar, tr("restore_orig", "Restaurar original (Orig)")+"\tF11 / Del")
		add(idMenuRevertMap, tr("revert_map_orig", "Revertir mapa completo (Orig)")+"\tCtrl+Shift+R")
		sep()
		add(idMenuSelRow, tr("m_sel_row", "Seleccionar fila activa"))
		add(idMenuSelCol, tr("m_sel_col", "Seleccionar columna activa"))
		add(idMenuSelModified, tr("m_sel_modified", "Seleccionar celdas modificadas"))
		add(idMenuDeselUnchanged, tr("m_desel_unchanged", "Deseleccionar sin cambios")+"\tCtrl+Alt+0")
		sep()
		addChk(idMenuDiffPanel, tr("m_diff_panel", "Panel de Diferencias (en vivo)")+"\tU", g.diffPanelVisible)
		add(idMenuVerDiff, tr("ver_diff", "Ver diferencias (Original vs Modificado)")+"\tCtrl+D")
		add(idMenuChecksums, tr("tab_cs", "Checksums"))
		add(idMenuFixChecksums, tr("fix_cs", "Recalcular checksums [DIFF]"))
		if g.autoFixCSOnSave {
			addChk(idMenuAutoFixCS, tr("auto_cs_on", "Auto-checksum al guardar: [ON] (90 perfiles ECU)"), true)
		} else {
			addChk(idMenuAutoFixCS, tr("auto_cs_off", "Auto-checksum al guardar: [OFF]"), false)
		}
		add(idMenuQuickFix, tr("tab_qf", "QuickFix"))
	case 2: // ECU (limpio en 1 sola columna: sin duplicar Proyecto/Editar/Toolbar)
		add(idMenuMapProp, tr("map_props", "Propiedades del mapa...")+"\tF2 / K")
		add(idMenuParallelMaps, tr("m_parallel_maps", "Mapas paralelos (gemelos)...")+"\tCtrl+Alt+P")
		add(idMenuTwinMaps, tr("m_twin_maps", "Same-ROM Twin Map Finder..."))
		add(idMenuCopyProps, tr("m_copy_props", "Copiar propiedades selectivo...")+"\tCtrl+Alt+C")
		add(idMenuMarkMap, tr("mark_map", "Marcar / Desmarcar mapa candidato")+"\tM")
		add(idMenuDetectarMapas, tr("detect_maps", "Detectar mapas potenciales (Bosch/Estadístico)"))
		addChk(idMenuToggleAutoDetect, tr("m_auto_detect_maps", "Auto-detectar mapas al abrir .bin"), activeUIConfig.AutoDetectMapsOnOpen)
		sep()
		add(idMenuPrevDiff, tr("prev_diff", "Previous Diff")+"\tF7")
		add(idMenuNextDiff, tr("next_diff", "Next Diff")+"\tF8")
		add(idMenuNextDiffF3, tr("m_next_diff_blk", "Siguiente bloque Diff")+"\tF3")
		add(idMenuPrevDiffF3, tr("m_prev_diff_blk", "Bloque Diff anterior")+"\tShift+F3")
		add(idMenuDiffOffset, tr("diff_off_menu", "Sync / Compare Diff Offset..."))
		sep()
		add(idMenuProcessor, tr("proc_menu", "Processor / Display Offset (A9)..."))
		add(idMenuExpGhidra, tr("btn_exp_ghidra", "Export Ghidra Script"))
		add(idMenuImpGhidra, tr("btn_imp_ghidra", "Import Ghidra XREFs (.json)"))
		sep()
		add(idMenuInfoPlugins, fmt.Sprintf(tr("m_plugins_cat", "Catálogo Plugins ECU / Checksum (%d)..."), 90))
		add(idMenuCargarPluginCS, tr("load_cs_plugin", "Evaluar plugin Checksum (.json)..."))
		sep()
		add(idMenuDTCManager, tr("m_dtc_manager", "Offline ECU DTC Manager...")+"\tCtrl+Alt+D")
		add(idMenuRecipesHub, tr("m_recipes_hub", "1-Click Tuning Recipes (EGR/DPF/SCR/VMAX)...")+"\tCtrl+Alt+E")
		add(idMenuECUSuite, tr("m_ecu_suite", "ECU Suite: OBD Unlock, BCM & BYO-DLL..."))
		sep()
		add(idMenuDatalogViewer, tr("m_datalog_viewer", "Datalog Viewer & PullDetector (2D/3D Trace)...")+"\tCtrl+Alt+L")
		add(idMenuTranslateDAMOS, tr("m_damos_tr_1c", "1-Click Bosch DAMOS Translator (Offline)")+"\tCtrl+Alt+T")
		add(idMenuDAMOSDisplayMode, tr("m_damos_mode", "Explorer Display: ID / Translated / Both"))
		add(idMenuConsensusHub, tr("m_consensus_hub", "TwinFinder & LEGION Consensus -> Neural v3...")+"\tCtrl+Alt+M")
	case 3: // Vista
		add(idMenuToggle2D3D, tr("m_toggle_2d3d", "Alternar rápido 2D ⇄ 3D"))
		addChk(idMenuMapa2D, tr("tab_2d", "Tabla 2D"), g.tabActiva == 0 && !g.triViewActive)
		addChk(idMenuGrafica2D, tr("tab_g2d", "Gráfica 2D"), g.tabActiva == 1 && !g.triViewActive)
		addChk(idMenuSup3D, tr("tab_3d", "Vista 3D"), g.tabActiva == 2 && !g.triViewActive)
		addChk(idMenuHexdump, tr("tab_hex", "Hexdump"), g.tabActiva == 3 && !g.triViewActive)
		addChk(idMenuTriView, tr("m_triview", "Tri-View (Tabla + 3D/2D + Hex)")+"\tCtrl+3", g.triViewActive)
		add(idMenuSlice3D, tr("m_slice_3d", "3D Slice Planes Simulation (X/Y)..."))
		add(idMenuFloatView, tr("m_float_view", "Detach View (Multi-Monitor Window)..."))
		addChk(idMenuRowBar, tr("m_row_bar", "2D Table: Right Row Bar (Sparkline)"), g.viewRowBar)
		addChk(idMenuCellTraceToggle, tr("m_cell_trace", "Live Cell Tracing 2D/3D (Datalog Overlay)"), g.datalogTraceOn)
		addChk(idMenuHexCellBars, tr("m_hex_bars", "Hexdump: Bargraph por celda")+"\tB", g.hexCellBars)
		addChk(idMenuHexRelOrig, tr("m_hex_rel_orig", "Hexdump: Origen relativo")+"\tCtrl+J", g.hexRelOriginActive)
		add(idMenuHexJumpPtr, tr("m_hex_jump_ptr", "Hexdump: Saltar puntero")+"\tJ")
		addChk(idMenuHexLegend, tr("m_hex_legend", "Hexdump: Leyenda minimapa (8 cat.)")+"\tL", g.hexShowLegend)
		sep()
		addChk(idMenuBin2D, "2D Bin HD", g.viewBin2D)
		addChk(idMenuPrev3D, "Prev 3D", g.showPreview3D)
		add(idMenuZoomYMas, fmt.Sprintf("2D Zoom Y +100%% (Y:%d%%)", g.bin2DZoomYPct()))
		add(idMenuZoomYMenos, "2D Zoom Y -100%")
		if g.useOpenGL3D {
			addChk(idMenuMotor3D, tr("m3d_gl", "Motor 3D: OpenGL [activo] -> Cambiar a SW Z-Buffer"), true)
		} else {
			addChk(idMenuMotor3D, tr("m3d_sw", "Motor 3D: SW Z-Buffer [activo] -> Probar OpenGL"), true)
		}
		sep()
		addChk(idMenuBit8, "8-bit", g.viewBits == 8 && !g.viewFloat)
		addChk(idMenuBit16, "16-bit", g.viewBits == 16 && !g.viewFloat)
		addChk(idMenuBit32, "32-bit", g.viewBits == 32 && !g.viewFloat)
		addChk(idMenuFloat, "Float (FL)", g.viewFloat)
		sep()
		addChk(idMenuLoHi, "LoHi (Little Endian)", !g.viewBigEnd)
		addChk(idMenuHiLo, "HiLo (Big Endian)", g.viewBigEnd)
		sep()
		addChk(idMenuBaseHex, "Hex (FF)", !g.viewDec)
		addChk(idMenuBaseDec, "Dec (255)", g.viewDec)
		addChk(idMenuSigned, "Signed (+/-)", g.viewSigned)
		addChk(idMenuRawPhys, "Physical (Phys)", g.viewPhys)
		addChk(idMenuViewPct, tr("view_pct_diff", "Difference % (Percent)"), g.viewDiffMode == 1)
		addChk(idMenuViewDelta, tr("view_delta_diff", "Difference Δ (Delta)"), g.viewDiffMode == 2)
		addChk(idCtxBtnViewOrig, tr("ctx_view_orig", "Ver Orig")+"\tO", g.viewOrigPreview)
		sep()
		addChk(idMenuBg2D3DToggle, tr("m_bg2d3d_toggle", "Fondo 2D/3D visible")+"\tB", bg2D3DEnabled(g))
		add(idMenuBg2D3DCustom, tr("m_bg2d3d_custom", "Cambiar imagen de fondo 2D/3D..."))
		addChk(idMenuMapCell75, tr("ui_cell_size_lbl", "Tamaño de celda")+": 75%", normalizeMapCellScalePct(activeUIConfig.MapCellScalePct) == 75)
		addChk(idMenuMapCell88, tr("ui_cell_size_lbl", "Tamaño de celda")+": 88%", normalizeMapCellScalePct(activeUIConfig.MapCellScalePct) == 88)
		addChk(idMenuMapCell100, tr("ui_cell_size_lbl", "Tamaño de celda")+": 100%", normalizeMapCellScalePct(activeUIConfig.MapCellScalePct) == 100)
		addChk(idMenuMapCell120, tr("ui_cell_size_lbl", "Tamaño de celda")+": 120%", normalizeMapCellScalePct(activeUIConfig.MapCellScalePct) == 120)
		sep()
		add(idMenuTextScaleUp, fmt.Sprintf("%s (%s)", tr("m_text_scale_up", "Tamaño de texto: Aumentar (+)"), formatTextScaleBadge()))
		add(idMenuTextScaleDown, tr("m_text_scale_down", "Tamaño de texto: Reducir (-)"))
		addChk(idMenuTextScaleAuto, fmt.Sprintf("%s (%d%%)", tr("m_text_scale_auto", "Tamaño de texto: Auto (DPI)"), autoScalePctFromDPI(activeMonitorDPI)), activeUIConfig.TextScalePct == 0)
		sep()
		add(idTopMenuTheme, "⚙ "+tr("m_themes", "Temas / Apariencia..."))
		add(idMenuThemeEditor, tr("m_theme_editor", "Editor de Temas (.btheme / .rx14theme)..."))
	case 4: // Varios
		add(idMenuCmdPalette, tr("m_cmd_palette", "Paleta de Comandos...")+"\tCtrl+K")
		add(idMenuVehicleDB, tr("m_vehicle_db", "Catálogo de Vehículos y ECUs..."))
		sep()
		add(idMenuDetectarMapas, tr("detect_maps", "Detectar mapas potenciales (sin A2L)"))
		add(idMenuInfoPlugins, fmt.Sprintf(tr("m_plugins_cat", "Catálogo Plugins ECU / Checksum (%d)..."), 90))
		add(idMenuCargarPluginCS, tr("load_cs_plugin", "Evaluar plugin Checksum (.json)..."))
		sep()
		add(idMenuAIAssistant, tr("ai_menu_agent", "Asistente IA (Analizar / Proponer)...")+"\tCtrl+Shift+A")
		add(idMenuAIToolsCatalog, tr("m_ai_tools", "AI Agent Toolkit (56 Deterministic Tools)..."))
		add(idMenuLuaSandbox, tr("m_lua_sandbox", "Lua 5.4 WinOLS Scripting Sandbox (108 API)...")+"\tCtrl+Alt+U")
		add(idMenuAIConfig, tr("ai_menu_cfg", "Configuración IA (Local / BYOK)..."))
		add(idMenuNeuralPacks, tr("ai_menu_neural", "Motor Neuronal & Packs (.bpack)..."))
		sep()
		add(idMenuVerificar, tr("tab_ver", "Verificar"))
		add(idMenuLimpiarFlt, tr("clear", "Limpiar"))
		sep()
		add(idTopMenuTheme, "⚙ "+tr("m_themes", "Temas / Apariencia..."))
	case 5: // Ventana
		add(idMenuNewTab, tr("ws_new_tab", "Nueva pestaña de proyecto")+"\tCtrl+T")
		add(idMenuNextTab, tr("ws_next_tab", "Siguiente pestaña de proyecto")+"\tCtrl+Tab")
		add(idMenuCloseTab, tr("ws_close_tab", "Cerrar pestaña actual")+"\tCtrl+W")
		sep()
		add(idMenuDockExplorerFlip, tr("dock_m_exp_flip", "Dock Explorer: Left / Right"))
		add(idMenuDockDiffCycle, tr("dock_m_diff_cycle", "Dock Differences: Right / Left / Bottom"))
		add(idMenuFloatView, tr("m_float_view", "Detach View (Multi-Monitor Window)..."))
		add(idMenuDockSave, tr("dock_m_save_layout", "Save Workspace Dock Layout"))
		add(idMenuDockLoad, tr("dock_m_load_layout", "Restore Saved Dock Layout"))
		add(idMenuDockReset, tr("dock_m_reset_layout", "Reset Default Dock Layout"))
		sep()
		addChk(idMenuMapa2D, tr("tab_2d", "Tabla 2D"), g.tabActiva == 0)
		addChk(idMenuGrafica2D, tr("tab_g2d", "Gráfica 2D"), g.tabActiva == 1)
		addChk(idMenuSup3D, tr("tab_3d", "Vista 3D"), g.tabActiva == 2)
		addChk(idMenuHexdump, tr("tab_hex", "Hexdump"), g.tabActiva == 3)
		sep()
		addChk(idMenuSegmentos, tr("tab_proj", "Proyecto"), g.tabActiva == 4)
		addChk(idMenuVerificar, tr("tab_ver", "Verificar"), g.tabActiva == 5)
		addChk(idMenuChecksums, tr("tab_cs", "Checksums"), g.tabActiva == 6)
		addChk(idMenuQuickFix, tr("tab_qf", "QuickFix"), g.tabActiva == 7)
	case 6: // Idioma (10 idiomas mundiales)
		for i, l := range supportedLangs {
			addChk(uintptr(idLangBase+i), fmt.Sprintf("%s  [%s]", l.Name, strings.ToUpper(l.Code)), l.Code == activeLang)
		}
	case 7: // ?
		add(idMenuFullManual, tr("m_full_manual", "Manual completo de uso (Formatos, Diffs, Offsets, Hexdump)..."))
		add(idMenuAyuda, tr("quick_guide", "Guía rápida"))
		sep()
		add(idMenuCheckUpdates, tr("m_check_updates", "Buscar actualizaciones (Binols + Motor Neuronal)..."))
		sep()
		add(idMenuAcercaDe, tr("about_app", "Acerca de Binols 7.3.2 (PolyForm-NC — pucho)"))
	}

	g.mostrarPopupOscuro(idx, ctlID, items)
}

func (g *guiAppState) medirTextoUI(s string) int32 {
	if s == "" {
		return 0
	}
	hdc, _, _ := fnMenuGetDC.Call(uintptr(g.hwnd))
	if hdc == 0 {
		return int32(len([]rune(s)) * 8)
	}
	defer fnMenuReleaseDC.Call(uintptr(g.hwnd), hdc)
	old, _, _ := fnSelectObject.Call(hdc, uintptr(g.fontUI))
	defer fnSelectObject.Call(hdc, old)
	u16, err := syscall.UTF16FromString(s)
	if err != nil || len(u16) <= 1 {
		return 0
	}
	var sz gSize
	fnGetTextExtentPoint32.Call(hdc, uintptr(unsafe.Pointer(&u16[0])), uintptr(len(u16)-1), uintptr(unsafe.Pointer(&sz)))
	return sz.CX
}

func registrarClasePopupOscuro(hInst syscall.Handle) {
	darkPopupOnce.Do(func() {
		clsName := utf16Ptr("BinolsDarkPopupMenuClass")
		cursor, _, _ := fnLoadCursorW.Call(0, gIDCArrow)
		wc := gWndClassExW{
			cbSize:        uint32(unsafe.Sizeof(gWndClassExW{})),
			style:         0x0003 | gCSDropShadow,
			lpfnWndProc:   syscall.NewCallback(darkPopupWndProc),
			hInstance:     hInst,
			hCursor:       syscall.Handle(cursor),
			lpszClassName: clsName,
		}
		fnRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
	})
}

func (g *guiAppState) mostrarPopupOscuro(idx int, ctlID uint32, items []darkMenuItem) {
	var anchor syscall.Handle
	if idx >= 0 && idx < len(g.menuBtns) {
		anchor = g.menuBtns[idx]
	}
	g.mostrarPopupOscuroAnchor(anchor, ctlID, items)
}

func (g *guiAppState) mostrarPopupOscuroAnchor(anchor syscall.Handle, ctlID uint32, items []darkMenuItem) {
	var rc gRect
	fnGetWindowRect.Call(uintptr(anchor), uintptr(unsafe.Pointer(&rc)))
	g.mostrarPopupOscuroCoreTarget(g.hwnd, anchor, ctlID, rc.Left, rc.Bottom+1, rc.Top, items)
}

func (g *guiAppState) mostrarPopupOscuroDialogo(dlgHwnd, anchor syscall.Handle, ctlID uint32, items []darkMenuItem) {
	if activeDarkMenu != nil && activeDarkMenu.btnID == ctlID {
		cerrarPopupOscuro()
		return
	}
	cerrarPopupOscuro()
	var rc gRect
	fnGetWindowRect.Call(uintptr(anchor), uintptr(unsafe.Pointer(&rc)))
	g.mostrarPopupOscuroCoreTarget(dlgHwnd, anchor, ctlID, rc.Left, rc.Bottom+1, rc.Top, items)
}

func (g *guiAppState) mostrarPopupOscuroEnXY(xPos, yPos int32, items []darkMenuItem) {
	cerrarPopupOscuro()
	g.mostrarPopupOscuroCoreTarget(g.hwnd, 0, 0, xPos, yPos, yPos, items)
}

func (g *guiAppState) mostrarPopupOscuroCoreTarget(targetHwnd, anchor syscall.Handle, ctlID uint32, xPos, yPos, altTop int32, items []darkMenuItem) {
	if len(items) == 0 {
		return
	}
	registrarClasePopupOscuro(g.hInst)

	st := &darkPopupState{
		parent:     g,
		targetHwnd: targetHwnd,
		btnID:      ctlID,
		items:      items,
		itemLefts:  make([]int32, len(items)),
		itemTops:   make([]int32, len(items)),
		itemHs:     make([]int32, len(items)),
		cols:       1,
		hoverIdx:   -1,
	}

	popPadX := uiDarkPopPadX()
	popPadY := uiDarkPopPadY()
	popItemH := uiDarkPopItemH()
	popCheckW := uiDarkPopCheckW()
	maxLbl := uiPx32(140)
	maxSc := int32(0)
	for _, it := range items {
		if it.isSep {
			continue
		}
		if lw := g.medirTextoUI(it.label); lw > maxLbl {
			maxLbl = lw
		}
		if it.shortcut != "" {
			if sw := g.medirTextoUI(it.shortcut); sw > maxSc {
				maxSc = sw
			}
		}
	}
	colW := popPadX + popCheckW + maxLbl + popPadX + uiPx32(24)
	if maxSc > 0 {
		colW += uiPx32(24) + maxSc
	}
	if colW < uiPx32(190) {
		colW = uiPx32(190)
	}
	st.colW = colW

	maxPerCol := len(items)
	if len(items) > 32 {
		st.cols = 3
		maxPerCol = (len(items) + st.cols - 1) / st.cols
	} else if len(items) > 22 {
		st.cols = 2
		maxPerCol = (len(items) + st.cols - 1) / st.cols
	}
	maxY := popPadY
	for c := 0; c < st.cols; c++ {
		start := c * maxPerCol
		end := start + maxPerCol
		if end > len(items) {
			end = len(items)
		}
		y := popPadY
		left := int32(c) * colW
		for i := start; i < end; i++ {
			st.itemLefts[i] = left
			st.itemTops[i] = y
			if items[i].isSep {
				st.itemHs[i] = darkPopSepH
				y += darkPopSepH
			} else {
				st.itemHs[i] = popItemH
				y += popItemH
			}
		}
		if y > maxY {
			maxY = y
		}
	}
	st.contentH = maxY + popPadY
	st.height = st.contentH
	st.width = int32(st.cols) * colW

	scrW, _, _ := fnGetSystemMetrics.Call(gSMCXScreen)
	scrH, _, _ := fnGetSystemMetrics.Call(gSMCYScreen)
	maxVisH := int32(scrH) - 24
	if maxVisH < 200 {
		maxVisH = 680
	}
	if st.contentH > maxVisH {
		st.height = maxVisH
		st.width += 14 // espacio reservado para scrollbar vertical oscura
	}
	if scrW > 0 && xPos+st.width > int32(scrW)-4 {
		xPos = int32(scrW) - st.width - 4
	}
	if xPos < 2 {
		xPos = 2
	}
	if scrH > 0 && yPos+st.height > int32(scrH)-4 {
		candTop := altTop - st.height - 1
		if candTop >= 4 {
			yPos = candTop
		} else {
			yPos = int32(scrH) - st.height - 4
		}
	}
	if yPos < 2 {
		yPos = 2
	}

	activeDarkMenu = st
	g.openMenuBtn = ctlID
	if anchor != 0 {
		fnInvalidateRect.Call(uintptr(anchor), 0, 1)
	}

	ownerHwnd := g.hwnd
	if targetHwnd != 0 {
		ownerHwnd = targetHwnd
	}
	exStyle := uintptr(gWSExTopmost | gWSExToolWin)
	style := uintptr(gWSPopup | gWSVisible)
	hwnd, _, _ := fnCreateWindowExW.Call(
		exStyle,
		uintptr(unsafe.Pointer(utf16Ptr("BinolsDarkPopupMenuClass"))),
		0,
		style,
		uintptr(xPos), uintptr(yPos), uintptr(st.width), uintptr(st.height),
		uintptr(ownerHwnd), 0, uintptr(g.hInst), 0,
	)
	if hwnd == 0 {
		cerrarPopupOscuro()
		return
	}
	st.hwnd = syscall.Handle(hwnd)
	fnShowWindow.Call(hwnd, gSWShow)
	fnSetFocus.Call(hwnd)
}

func (st *darkPopupState) hasVScroll() bool {
	return st != nil && st.contentH > st.height && st.height > 0
}

func (st *darkPopupState) ensureItemVisible(idx int) {
	if !st.hasVScroll() || idx < 0 || idx >= len(st.items) {
		return
	}
	top := int(st.itemTops[idx]) - darkPopPadY
	bot := int(st.itemTops[idx]+st.itemHs[idx]) + darkPopPadY
	if top < st.scrollY {
		st.scrollY = top
	} else if bot > st.scrollY+int(st.height) {
		st.scrollY = bot - int(st.height)
	}
	st.scrollY = clampScrollPos(st.scrollY, int(st.height), int(st.contentH))
}

func (st *darkPopupState) hitTest(px, py int32) int {
	if st.hasVScroll() && px >= st.width-15 {
		return -1
	}
	adjY := py + int32(st.scrollY)
	for i, it := range st.items {
		if it.isSep {
			continue
		}
		left := st.itemLefts[i]
		if px >= left && px < left+st.colW && adjY >= st.itemTops[i] && adjY < st.itemTops[i]+st.itemHs[i] {
			return i
		}
	}
	return -1
}

func (st *darkPopupState) ejecutarItem(idx int) {
	if idx < 0 || idx >= len(st.items) || st.items[idx].isSep {
		return
	}
	cmdID := st.items[idx].id
	destHwnd := st.parent.hwnd
	if st.targetHwnd != 0 {
		destHwnd = st.targetHwnd
	}
	cerrarPopupOscuro()
	if destHwnd != 0 && cmdID != 0 {
		fnPostMessageW.Call(uintptr(destHwnd), gWMCommand, cmdID, 0)
	}
}

func (st *darkPopupState) pintar(hwnd syscall.Handle) {
	var ps gPaintStruct
	hdcRaw, _, _ := fnBeginPaint.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&ps)))
	if hdcRaw == 0 {
		return
	}
	defer fnEndPaint.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&ps)))

	w, h := st.width, st.height
	hdc := syscall.Handle(hdcRaw)
	memDC, _, _ := fnCreateCompatibleDC.Call(uintptr(hdc))
	bmp, _, _ := fnCreateCompatibleBitmap.Call(uintptr(hdc), uintptr(w), uintptr(h))
	oldBmp, _, _ := fnSelectObject.Call(memDC, bmp)
	dc := syscall.Handle(memDC)

	// Fondo y borde exterior en el mismo tema activo de la GUI
	th := currentTheme()
	fillSolidRect(dc, 0, 0, w, h, th.Panel.r, th.Panel.g, th.Panel.b)

	needSB := st.hasVScroll()
	st.scrollY = clampScrollPos(st.scrollY, int(h), int(st.contentH))

	for c := 1; c < st.cols; c++ {
		vx := int32(c) * st.colW
		drawLine(dc, vx, darkPopPadY, vx, h-darkPopPadY, 1, th.Border.r, th.Border.g, th.Border.b)
	}

	for i, it := range st.items {
		left := st.itemLefts[i]
		right := left + st.colW
		top := st.itemTops[i] - int32(st.scrollY)
		ih := st.itemHs[i]
		if top+ih < 1 || top > h-1 {
			continue
		}
		if it.isSep {
			midY := top + ih/2
			drawLine(dc, left+8, midY, right-8, midY, 1, th.Border.r, th.Border.g, th.Border.b)
			continue
		}
		hovered := i == st.hoverIdx
		if hovered {
			hvBg := blendRGB(th.Panel, th.Accent, 0.20)
			fillSolidRect(dc, left+4, top+1, right-4, top+ih-1, hvBg.r, hvBg.g, hvBg.b)
			frameSolidRect(dc, left+4, top+1, right-4, top+ih-1, th.Accent.r, th.Accent.g, th.Accent.b)
		}
		popPadX := uiDarkPopPadX()
		popCheckW := uiDarkPopCheckW()
		if it.checked {
			drawTextAt(dc, st.parent.fontUI, "✓", left+popPadX-2, top, left+popPadX+popCheckW-2, top+ih, th.Accent.r, th.Accent.g, th.Accent.b, gDTCenter|gDTVCenter|gDTSingleLine)
		}
		lblX := left + popPadX + popCheckW
		if hovered {
			drawTextAt(dc, st.parent.fontUI, it.label, lblX, top, right-popPadX, top+ih, 0xFF, 0xFF, 0xFF, gDTLeft|gDTVCenter|gDTSingleLine|0x00000800|0x00008000)
		} else {
			drawTextAt(dc, st.parent.fontUI, it.label, lblX, top, right-popPadX, top+ih, th.Text.r, th.Text.g, th.Text.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00000800|0x00008000)
		}
		if it.shortcut != "" {
			drawTextAt(dc, st.parent.fontUI, it.shortcut, lblX, top, right-popPadX-2, top+ih, th.Muted.r, th.Muted.g, th.Muted.b, gDTRight|gDTVCenter|gDTSingleLine)
		}
	}

	if needSB {
		st.vScroll.Draw(dc, w-14, 2, w-2, h-2, st.scrollY, int(h), int(st.contentH))
	} else {
		st.vScroll.visible = false
	}
	frameSolidRect(dc, 0, 0, w, h, th.Border.r, th.Border.g, th.Border.b)

	fnBitBlt.Call(uintptr(hdc), 0, 0, uintptr(w), uintptr(h), memDC, 0, 0, gSRCCOPY)
	fnSelectObject.Call(memDC, oldBmp)
	fnDeleteObject.Call(bmp)
	fnDeleteDC.Call(memDC)
}

func darkPopupWndProc(hwnd, msg, wParam, lParam uintptr) uintptr {
	st := activeDarkMenu
	switch msg {
	case gWMEraseBkgnd:
		return 1
	case gWMPaint:
		if st != nil {
			st.pintar(syscall.Handle(hwnd))
			return 0
		}
	case 0x020A: // WM_MOUSEWHEEL
		if st != nil && st.hasVScroll() {
			delta := int16((wParam >> 16) & 0xFFFF)
			next := st.scrollY
			if delta > 0 {
				next -= darkPopItemH * 2
			} else if delta < 0 {
				next += darkPopItemH * 2
			}
			next = clampScrollPos(next, int(st.height), int(st.contentH))
			if next != st.scrollY {
				st.scrollY = next
				fnInvalidateRect.Call(hwnd, 0, 0)
			}
			return 0
		}
	case gWMMouseMove:
		if st != nil {
			px := int32(int16(lParam & 0xFFFF))
			py := int32(int16((lParam >> 16) & 0xFFFF))
			if handled, newPos := st.vScroll.OnMouseMove(py); handled {
				if newPos != st.scrollY {
					st.scrollY = newPos
					fnInvalidateRect.Call(hwnd, 0, 0)
				}
				return 0
			}
			nh := st.hitTest(px, py)
			if nh != st.hoverIdx {
				st.hoverIdx = nh
				fnInvalidateRect.Call(hwnd, 0, 0)
			}
			return 0
		}
	case gWMLButtonUp:
		if st != nil && st.vScroll.OnLButtonUp() {
			fnInvalidateRect.Call(hwnd, 0, 0)
			return 0
		}
	case gWMLButtonDown:
		if st != nil {
			px := int32(int16(lParam & 0xFFFF))
			py := int32(int16((lParam >> 16) & 0xFFFF))
			if handled, newPos := st.vScroll.OnLButtonDown(syscall.Handle(hwnd), px, py); handled {
				st.scrollY = newPos
				fnInvalidateRect.Call(hwnd, 0, 0)
				return 0
			}
			idx := st.hitTest(px, py)
			if idx >= 0 {
				st.ejecutarItem(idx)
			} else {
				cerrarPopupOscuro()
			}
			return 0
		}
	case gWMKeyDown:
		if st != nil {
			switch wParam {
			case 0x1B: // VK_ESCAPE
				cerrarPopupOscuro()
				return 0
			case 0x0D: // VK_RETURN
				if st.hoverIdx >= 0 {
					st.ejecutarItem(st.hoverIdx)
				}
				return 0
			case 0x26: // VK_UP
				n := len(st.items)
				cur := st.hoverIdx
				for step := 0; step < n; step++ {
					cur--
					if cur < 0 {
						cur = n - 1
					}
					if !st.items[cur].isSep {
						st.hoverIdx = cur
						st.ensureItemVisible(cur)
						fnInvalidateRect.Call(hwnd, 0, 0)
						break
					}
				}
				return 0
			case 0x28: // VK_DOWN
				n := len(st.items)
				cur := st.hoverIdx
				for step := 0; step < n; step++ {
					cur++
					if cur >= n {
						cur = 0
					}
					if !st.items[cur].isSep {
						st.hoverIdx = cur
						st.ensureItemVisible(cur)
						fnInvalidateRect.Call(hwnd, 0, 0)
						break
					}
				}
				return 0
			}
		}
	case gWMActivate:
		if (wParam & 0xFFFF) == 0 { // WA_INACTIVE
			cerrarPopupOscuro()
			return 0
		}
	case gWMKillFocus:
		cerrarPopupOscuro()
		return 0
	}
	ret, _, _ := fnDefWindowProcW.Call(hwnd, msg, wParam, lParam)
	return ret
}

// aplicarIdiomaEnVivo actualiza todos los textos visibles de menús, botones,
// pestañas y filtros al instante sin reiniciar binols.
func (g *guiAppState) aplicarIdiomaEnVivo(code string) {
	saveActiveLang(code)
	for i := 0; i < 8; i++ {
		lbl := tr(menuBarKeys[i][0], menuBarKeys[i][1])
		if i == 6 {
			lbl = fmt.Sprintf("%s (%s)", lbl, strings.ToUpper(activeLang))
		}
		setCtrlText(g.menuBtns[i], lbl)
	}
	setCtrlText(g.btnAbrirA2L, tr("open_a2l", "Abrir A2L"))
	setCtrlText(g.btnAbrirBin, tr("open_bin", "Abrir Bin"))
	setCtrlText(g.btnGuardar, tr("save", "Guardar"))
	setCtrlText(g.btnMapa2D, tr("tab_2d", "Tabla 2D"))
	setCtrlText(g.btnGrafica2D, tr("tab_g2d", "Gráfica 2D"))
	setCtrlText(g.btnHexdump, tr("tab_hex", "Hexdump"))
	setCtrlText(g.btnVerificar, tr("tab_ver", "Verificar"))
	setCtrlText(g.btnChecksums, tr("tab_cs", "Checksums"))
	setCtrlText(g.btnQuickFix, tr("tab_qf", "QuickFix"))
	setCtrlText(g.btnDTC, tr("tb_dtc", "DTC Off"))
	setCtrlText(g.btnModules, tr("tb_modules", "Módulos OFF"))
	setCtrlText(g.btnAI, tr("tb_ai", "Asistente IA"))
	setCtrlText(g.btnNeural, tr("tb_neural", "Motor Neuronal"))
	setCtrlText(g.lblPanelHdr, tr("map_sel", "Selección de mapas"))
	var rcMain gRect
	fnGetClientRect.Call(uintptr(g.hwnd), uintptr(unsafe.Pointer(&rcMain)))
	if rcMain.Right > rcMain.Left {
		g.posicionarBarraMenuOscura(int(rcMain.Right - rcMain.Left))
	}
	if g.a2lPath != "" {
		setCtrlText(g.btnSesion, tr("session", "Sesión")+": "+filepath.Base(g.a2lPath))
	} else {
		setCtrlText(g.btnSesion, tr("session", "Sesión")+": Default")
	}
	setCtrlText(g.btnFltTodos, tr("all", "Todos"))
	setCtrlText(g.btnFltMapas, tr("maps", "Mapas 2D/3D"))
	setCtrlText(g.btnFltVals, tr("values", "Valores"))
	g.actualizarTextosBarraContexto()
	setCtrlText(g.btnFiltroOff, tr("clear", "Limpiar"))
	setCtrlText(g.lblValor, tr("cell_val", "Valor celda:"))
	setCtrlText(g.btnAplicar, tr("apply", "Aplicar"))

	tabs := [8]string{
		tr("tab_2d", "Tabla 2D"), tr("tab_g2d", "Gráfica 2D"), tr("tab_3d", "Vista 3D"), tr("tab_hex", "Hexdump"),
		tr("tab_proj", "Proyecto"), tr("tab_ver", "Verificar"), tr("tab_cs", "Checksums"), tr("tab_qf", "QuickFix"),
	}
	for i := 0; i < 8; i++ {
		setCtrlText(g.tabBtns[i], tabs[i])
	}
	if g.dash.infoKind == "plugins" {
		g.mostrarInfoPluginsGUI()
	} else if g.dash.infoKind != "" {
		g.cargarInfoPanel(g.dash.infoKind)
	}
	if g.lvCaracts != 0 {
		fnInvalidateRect.Call(uintptr(g.lvCaracts), 0, 1)
	}
	if g.canvas != 0 {
		fnInvalidateRect.Call(uintptr(g.canvas), 0, 1)
	}
	if g.wsTabBar != 0 {
		fnInvalidateRect.Call(uintptr(g.wsTabBar), 0, 1)
	}
	g.layout()
	refrescarIdiomaDialogosIA()
	g.actualizarTituloYEstado(fmt.Sprintf("%s: %s", tr("m_lang", "Idioma"), strings.ToUpper(activeLang)))
	fnInvalidateRect.Call(uintptr(g.hwnd), 0, 1)
}

// cargarInfoPanel rellena la vista informativa (Guía rápida o Hardware) en el
// idioma activo actual y permite refrescarla en vivo al cambiar de idioma.
func (g *guiAppState) cargarInfoPanel(kind string) {
	g.dash.infoKind = kind
	switch kind {
	case "guide":
		g.dash.infoTitulo = tr("guide_title", "Guía Rápida — Binols 7.3.2")
		g.dash.infoLineas = []string{
			tr("guide_1", "1. Abrir definición (Ctrl+O): carga A2L (ASAP2), TunerPro XDF (<MATH> y ejes), WinOLS (.kp / .olc) o .zip."),
			tr("guide_2", "2. Abrir Bin (Ctrl+B): carga .bin / .hex / .s19 / .ori / .mod o .zip con par ori+mod (Auto-Diff)."),
			tr("guide_3", "3. Descubrir y etiquetar (K): detecta mapas potenciales (ECU) o selecciona en Hexdump/2D Bin y pulsa K."),
			tr("guide_4", "4. 4 Visores editables: Tabla 2D, Gráfica 2D (arrastre vertical), Vista 3D (Shift+arrastre Z) y Hexdump."),
			tr("guide_5", "5. Edición segura: Enter / +1% / -1% / Orig, Ctrl+Z/Y, auto-checksum (67 perfiles ECU)."),
			tr("guide_6", "6. Guardar y exportar: Ctrl+S (.bak), Ctrl+Shift+S (Guardar como .bin/.hex/.s19), A2L, XDF, XLSX y CSV."),
			tr("guide_7", "7. Idiomas y manual: 10 idiomas en vivo desde Idioma; guía completa en MANUAL_DE_USO.md."),
		}
	case "hw":
		g.dash.infoTitulo = tr("hw_title", "Hardware (BDM / BSL / EPROM / Simulador)")
		g.dash.infoLineas = []string{
			tr("hw_1", "Modo local offline activo: sin comunicación con interfaces físicas de hardware."),
			"",
			tr("hw_2", "Formatos de imagen soportados localmente:"),
			tr("hw_3", "  • Binario plano (.bin / .ori / .mod) y contenedores .zip"),
			tr("hw_4", "  • Intel HEX (.hex) y Motorola S-Record (.s19)"),
			tr("hw_5", "  • Definiciones ASAP2 (.a2l), TunerPro (.xdf) y WinOLS (.kp / .olc)"),
		}
	}
	setCtrlText(g.edtDetalle, g.dash.infoTitulo+"\n\n"+strings.Join(g.dash.infoLineas, "\n")+"\n")
	if g.canvas != 0 {
		fnInvalidateRect.Call(uintptr(g.canvas), 0, 0)
	}
}
