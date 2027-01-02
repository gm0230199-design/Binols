//go:build windows

// Live Theme Editor & Portable Theme Importer/Exporter (.btheme + clean-room .rx14theme)
// for Binols 7.2.2:
//   - Customizes UI palette (Bg, Panel, Surface, Border, Text, Muted, Accent),
//   - 2D/3D Heatmap palettes ("classic", "viridis", "plasma", "mono", "custom" Cold/Mid/Hot stops),
//   - 2D Bin Waveform styles ("line", "area", "points", "bars"),
//   - User library persisted in %APPDATA%\Binols\themes\*.btheme.
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"unsafe"
)

const (
	idMenuThemeEditor = 1605

	idTeEdtName   = 3901
	idTeEdtBg     = 3902
	idTeEdtPanel  = 3903
	idTeEdtSurf   = 3904
	idTeEdtBorder = 3905
	idTeEdtText   = 3906
	idTeEdtMuted  = 3907
	idTeEdtAccent = 3908
	idTeEdtCold   = 3909
	idTeEdtMid    = 3910
	idTeEdtHot    = 3911

	idTeHeatBase  = 3920 // 3920..3924 (classic, viridis, plasma, mono, custom)
	idTeWaveBase  = 3930 // 3930..3933 (line, area, points, bars)
	idTeBtnLive   = 3940
	idTeBtnSaveLb = 3941
	idTeBtnImport = 3942
	idTeBtnExport = 3943
	idTeBtnClose  = 3944

	// Bloque B: pestañas del editor + controles granulares de Colores por Vista
	idTeTabGen       = 3948
	idTeTabView      = 3949
	idTeBtnResetView = 3950
	idTeBandBase     = 3951 // 3951..3955 (5 bandas mapa)
	idTeCurveBase    = 3956 // 3956..3963 (8 colores curvas 2D)
	idTeTokBase      = 3964 // 3964..3969 (Diff+, Diff-, Ejes, HexDir, HexMod, HexSel)
)

var (
	themeHeatIDs  = [5]string{"classic", "viridis", "plasma", "mono", "custom"}
	themeHeatLbls = [5]string{"Classic", "Viridis", "Plasma", "Mono", "Custom"}
	themeWaveIDs  = [4]string{"line", "area", "points", "bars"}
	themeWaveLbls = [4]string{"Line", "Area", "Points", "Bars"}
)

// BinolsThemeFile es el formato JSON portable de temas (.btheme) de Binols.
type BinolsThemeFile struct {
	FormatVersion  int    `json:"format_version"`
	ID             string `json:"id"`
	Name           string `json:"name"`
	Style          string `json:"style"`
	Radius         int32  `json:"radius"`
	Bg             string `json:"bg"`
	Panel          string `json:"panel"`
	Surface        string `json:"surface"`
	Border         string `json:"border"`
	Text           string `json:"text"`
	Muted          string `json:"muted"`
	Accent         string `json:"accent"`
	HeatmapPalette string `json:"heatmap_palette,omitempty"`
	HeatCold       string           `json:"heat_cold,omitempty"`
	HeatMid        string           `json:"heat_mid,omitempty"`
	HeatHot        string           `json:"heat_hot,omitempty"`
	WaveStyle2D    string           `json:"wave_style_2d,omitempty"`
	ViewColors     *ViewColorConfig `json:"view_colors,omitempty"`
}

func formatRGBHex(c rgbColor) string {
	return fmt.Sprintf("#%02X%02X%02X", c.r, c.g, c.b)
}

func parseRGBHex(s string, fallback rgbColor) (rgbColor, bool) {
	t := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(s), "#"))
	if strings.HasPrefix(t, "0x") || strings.HasPrefix(t, "0X") {
		t = t[2:]
	}
	if len(t) == 3 {
		t = string([]byte{t[0], t[0], t[1], t[1], t[2], t[2]})
	}
	if len(t) >= 6 {
		// Si viene #AARRGGBB (8 dígitos hex), tomar los últimos 6 RRGGBB
		if len(t) == 8 {
			t = t[2:]
		}
		v, err := strconv.ParseUint(t[:6], 16, 32)
		if err == nil {
			return rgbColor{
				r: uint8((v >> 16) & 0xFF),
				g: uint8((v >> 8) & 0xFF),
				b: uint8(v & 0xFF),
			}, true
		}
	}
	return fallback, false
}

func sanitizeThemeID(name string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(name)) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		} else if b.Len() > 0 && !strings.HasSuffix(b.String(), "_") {
			b.WriteByte('_')
		}
	}
	id := strings.Trim(b.String(), "_")
	if id == "" {
		id = "custom_theme"
	}
	return "usr_" + id
}

// userThemesDir devuelve %APPDATA%\Binols\themes para la librería persistente de temas de usuario.
func userThemesDir() string {
	base := os.Getenv("APPDATA")
	if base == "" {
		base = os.Getenv("LOCALAPPDATA")
	}
	if base == "" {
		return filepath.Join(".", "themes")
	}
	return filepath.Join(base, "Binols", "themes")
}

// ParsearArchivoTemaPortable importa de forma clean-room tanto archivos nativos .btheme
// como esquemas JSON externos (.rx14theme) con mapas "colors"/"palette" y "heatmap".
func ParsearArchivoTemaPortable(raw []byte) (BinolsThemeFile, guiTheme, error) {
	def := currentTheme()
	var generic map[string]any
	if err := json.Unmarshal(raw, &generic); err != nil {
		return BinolsThemeFile{}, guiTheme{}, err
	}

	pickStr := func(m map[string]any, keys ...string) string {
		for _, k := range keys {
			for mk, mv := range m {
				if strings.EqualFold(mk, k) {
					if sv, ok := mv.(string); ok && strings.TrimSpace(sv) != "" {
						return strings.TrimSpace(sv)
					}
				}
			}
		}
		return ""
	}
	subMap := func(m map[string]any, keys ...string) map[string]any {
		for _, k := range keys {
			for mk, mv := range m {
				if strings.EqualFold(mk, k) {
					if sm, ok := mv.(map[string]any); ok {
						return sm
					}
				}
			}
		}
		return nil
	}

	cols := generic
	if sub := subMap(generic, "colors", "palette", "ui"); sub != nil {
		cols = sub
	}
	heat := subMap(generic, "heatmap", "thermal")

	name := pickStr(generic, "name", "title", "theme_name")
	if name == "" {
		name = "Imported Theme"
	}
	id := pickStr(generic, "id", "theme_id")
	if id == "" {
		id = sanitizeThemeID(name)
	}
	// No colisionar con los 18 IDs oficiales integrados
	for _, st := range supportedThemes {
		if st.ID == id {
			id = "usr_" + id
			break
		}
	}
	style := strings.ToLower(pickStr(generic, "style", "surface_style"))
	if style != "matte" && style != "glass" && style != "tonal" {
		style = "matte"
	}

	bg, _ := parseRGBHex(firstNonEmpty(pickStr(cols, "bg", "background", "window", "windowBg"), pickStr(generic, "bg")), def.Bg)
	panel, _ := parseRGBHex(firstNonEmpty(pickStr(cols, "panel", "base", "sidebar", "header"), pickStr(generic, "panel")), def.Panel)
	surf, _ := parseRGBHex(firstNonEmpty(pickStr(cols, "surface", "alternateBase", "card", "button"), pickStr(generic, "surface")), def.Surface)
	border, _ := parseRGBHex(firstNonEmpty(pickStr(cols, "border", "outline", "divider", "grid"), pickStr(generic, "border")), def.Border)
	textC, _ := parseRGBHex(firstNonEmpty(pickStr(cols, "text", "foreground", "windowText"), pickStr(generic, "text")), def.Text)
	muted, _ := parseRGBHex(firstNonEmpty(pickStr(cols, "muted", "disabledText", "subtext", "placeholder"), pickStr(generic, "muted")), def.Muted)
	accent, _ := parseRGBHex(firstNonEmpty(pickStr(cols, "accent", "highlight", "primary"), pickStr(generic, "accent")), def.Accent)

	heatPal := strings.ToLower(pickStr(generic, "heatmap_palette", "heatmapPalette"))
	coldHex := pickStr(generic, "heat_cold", "heatCold")
	midHex := pickStr(generic, "heat_mid", "heatMid")
	hotHex := pickStr(generic, "heat_hot", "heatHot")
	if heat != nil {
		if coldHex == "" {
			coldHex = pickStr(heat, "cold", "low", "min", "stop0")
		}
		if midHex == "" {
			midHex = pickStr(heat, "mid", "medium", "center", "stop1")
		}
		if hotHex == "" {
			hotHex = pickStr(heat, "hot", "high", "max", "stop2")
		}
		if heatPal == "" && (coldHex != "" || hotHex != "") {
			heatPal = "custom"
		}
	}
	if heatPal != "classic" && heatPal != "viridis" && heatPal != "plasma" && heatPal != "mono" && heatPal != "custom" {
		heatPal = activeUIConfig.HeatmapPalette
		if heatPal == "" {
			heatPal = "classic"
		}
	}

	waveStyle := strings.ToLower(pickStr(generic, "wave_style_2d", "waveStyle", "wave_style", "bin2d_style"))
	if waveStyle != "line" && waveStyle != "area" && waveStyle != "points" && waveStyle != "bars" {
		waveStyle = "line"
	}

	var parsedVC *ViewColorConfig
	if vcMap := subMap(generic, "view_colors", "viewColors"); vcMap != nil {
		vc := defaultViewColorConfig()
		vc.Enabled = true
		if rawB, ok := vcMap["map_bands"]; ok {
			if arr, okA := rawB.([]any); okA {
				for i := 0; i < 5 && i < len(arr); i++ {
					if sv, okS := arr[i].(string); okS && strings.TrimSpace(sv) != "" {
						vc.MapBands[i] = strings.TrimSpace(sv)
					}
				}
			}
		}
		if rawC, ok := vcMap["curve_colors"]; ok {
			if arr, okA := rawC.([]any); okA {
				for i := 0; i < 8 && i < len(arr); i++ {
					if sv, okS := arr[i].(string); okS && strings.TrimSpace(sv) != "" {
						vc.CurveColors[i] = strings.TrimSpace(sv)
					}
				}
			}
		}
		if s := pickStr(vcMap, "diff_pos", "diffPos"); s != "" {
			vc.DiffPos = s
		}
		if s := pickStr(vcMap, "diff_neg", "diffNeg"); s != "" {
			vc.DiffNeg = s
		}
		if s := pickStr(vcMap, "axis_text", "axisText"); s != "" {
			vc.AxisText = s
		}
		if s := pickStr(vcMap, "hex_addr", "hexAddr"); s != "" {
			vc.HexAddr = s
		}
		if s := pickStr(vcMap, "hex_mod", "hexMod"); s != "" {
			vc.HexMod = s
		}
		if s := pickStr(vcMap, "hex_sel", "hexSel"); s != "" {
			vc.HexSel = s
		}
		parsedVC = &vc
	}

	tf := BinolsThemeFile{
		FormatVersion:  2,
		ID:             id,
		Name:           name,
		Style:          style,
		Radius:         6,
		Bg:             formatRGBHex(bg),
		Panel:          formatRGBHex(panel),
		Surface:        formatRGBHex(surf),
		Border:         formatRGBHex(border),
		Text:           formatRGBHex(textC),
		Muted:          formatRGBHex(muted),
		Accent:         formatRGBHex(accent),
		HeatmapPalette: heatPal,
		HeatCold:       coldHex,
		HeatMid:        midHex,
		HeatHot:        hotHex,
		WaveStyle2D:    waveStyle,
		ViewColors:     parsedVC,
	}
	gt := guiTheme{
		ID:         id,
		Name:       name,
		Style:      style,
		Radius:     6,
		Win11Round: 2,
		Bg:         bg,
		Panel:      panel,
		Surface:    surf,
		Border:     border,
		Text:       textC,
		Muted:      muted,
		Accent:     accent,
	}
	return tf, gt, nil
}

func firstNonEmpty(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return a
	}
	return b
}

type themeEditorDialogState struct {
	parent    *guiAppState
	hwnd      syscall.Handle
	activeTab int // 0 = General y Paleta, 1 = Colores por Vista
	btnTabGen syscall.Handle
	btnTabVw  syscall.Handle

	// Tab 0: General y Paleta
	lblName  syscall.Handle
	edtName  syscall.Handle
	lblCols  [7]syscall.Handle
	edtCols  [7]syscall.Handle // Bg, Panel, Surface, Border, Text, Muted, Accent
	lblHeat  syscall.Handle
	btnHeat  [5]syscall.Handle
	lblStops syscall.Handle
	edtCold  syscall.Handle
	edtMid   syscall.Handle
	edtHot   syscall.Handle
	lblWave  syscall.Handle
	btnWave  [4]syscall.Handle

	// Tab 1: Colores por Vista (Bloque B)
	lblSecBands  syscall.Handle
	btnResetView syscall.Handle
	lblBands     [5]syscall.Handle
	edtBands     [5]syscall.Handle
	lblSecCurves syscall.Handle
	lblCurves    [8]syscall.Handle
	edtCurves    [8]syscall.Handle
	lblSecToks   syscall.Handle
	lblToks      [6]syscall.Handle
	edtToks      [6]syscall.Handle // Diff+, Diff-, Ejes, HexDir, HexMod, HexSel
	viewDirty    bool

	// Botonera común inferior
	btnLive   syscall.Handle
	btnSaveLb syscall.Handle
	btnImport syscall.Handle
	btnExport syscall.Handle
	btnClose  syscall.Handle
	gradRect  gRect
}

var activeThemeEditorDlg *themeEditorDialogState

func (g *guiAppState) abrirEditorTemas() {
	if activeThemeEditorDlg != nil && activeThemeEditorDlg.hwnd != 0 {
		fnShowWindow.Call(uintptr(activeThemeEditorDlg.hwnd), 9) // SW_RESTORE
		fnSetFocus.Call(uintptr(activeThemeEditorDlg.hwnd))
		return
	}

	cls := utf16Ptr("BinolsThemeEditorDlgClass")
	hCur, _, _ := fnLoadCursorW.Call(0, gIDCArrow)
	hIconBig, hIconSm := crearIconosPikachu()
	wc := gWndClassExW{
		cbSize:        uint32(unsafe.Sizeof(gWndClassExW{})),
		lpfnWndProc:   syscall.NewCallback(themeEditorWndProc),
		hInstance:     g.hInst,
		hIcon:         hIconBig,
		hCursor:       syscall.Handle(hCur),
		hbrBackground: g.brushBg,
		lpszClassName: cls,
		hIconSm:       hIconSm,
	}
	fnRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	dlg := &themeEditorDialogState{parent: g}
	activeThemeEditorDlg = dlg

	style := uint32(gWSOverlappedWindow | gWSVisible | gWSClipChildren)
	dlgW, dlgH := ajustarTamanoVentanaCliente(860, 472, style, 0)
	px, py := centrarVentanaSobrePadre(g.hwnd, dlgW, dlgH)

	hwnd, _, _ := fnCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(cls)),
		uintptr(unsafe.Pointer(utf16Ptr("Binols 7.3.2 — "+tr("te_dlg_title", "Editor de Temas (.btheme / .rx14theme)")))),
		uintptr(style),
		uintptr(px), uintptr(py), uintptr(dlgW), uintptr(dlgH),
		uintptr(g.hwnd), 0, uintptr(g.hInst), 0,
	)
	if hwnd == 0 {
		activeThemeEditorDlg = nil
		return
	}
	dlg.hwnd = syscall.Handle(hwnd)
	activarBarraTituloOscura(dlg.hwnd)
	aplicarIconoVentanaPikachu(dlg.hwnd, hIconBig, hIconSm)

	mkLbl := func(txt string, x, y, w, h int32) syscall.Handle {
		ch, _, _ := fnCreateWindowExW.Call(0,
			uintptr(unsafe.Pointer(utf16Ptr("STATIC"))),
			uintptr(unsafe.Pointer(utf16Ptr(txt))),
			gWSChild|gWSVisible|0x0080,
			uintptr(x), uintptr(y), uintptr(w), uintptr(h),
			uintptr(dlg.hwnd), 0, uintptr(g.hInst), 0)
		fnSendMessageW.Call(ch, gWMSetFont, uintptr(g.fontUI), 1)
		return syscall.Handle(ch)
	}
	mkEdt := func(txt string, x, y, w, h int32, id uintptr) syscall.Handle {
		ch, _, _ := fnCreateWindowExW.Call(0,
			uintptr(unsafe.Pointer(utf16Ptr("EDIT"))),
			uintptr(unsafe.Pointer(utf16Ptr(txt))),
			gWSChild|gWSVisible|gWSTabStop|gWSBorder|gESAutoHScroll,
			uintptr(x), uintptr(y), uintptr(w), uintptr(h),
			uintptr(dlg.hwnd), id, uintptr(g.hInst), 0)
		fnSendMessageW.Call(ch, gWMSetFont, uintptr(g.fontMono), 1)
		return syscall.Handle(ch)
	}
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

	th := currentTheme()
	dlg.btnTabGen = mkBtn(tr("te_tab_general", "General y Paleta"), 16, 10, 180, 28, idTeTabGen)
	dlg.btnTabVw = mkBtn(tr("te_tab_view_colors", "Colores por Vista"), 202, 10, 190, 28, idTeTabView)

	dlg.lblName = mkLbl(tr("te_name_lbl", "Nombre del tema:"), 16, 56, 168, 22)
	dlg.edtName = mkEdt(th.Name+" Custom", 190, 52, 554, 26, idTeEdtName)

	colNames := [7]string{"Bg", "Panel", "Surface", "Border", "Text", "Muted", "Accent"}
	colVals := [7]rgbColor{th.Bg, th.Panel, th.Surface, th.Border, th.Text, th.Muted, th.Accent}
	for i := 0; i < 7; i++ {
		dlg.lblCols[i] = mkLbl(colNames[i]+":", 16, 92, 84, 22)
		dlg.edtCols[i] = mkEdt(formatRGBHex(colVals[i]), 104, 88, 84, 26, uintptr(idTeEdtBg+i))
	}

	dlg.lblHeat = mkLbl(tr("te_heat_lbl", "Paleta térmica 2D/3D:"), 16, 180, 196, 22)
	for i, lbl := range themeHeatLbls {
		dlg.btnHeat[i] = mkBtn(lbl, 218+int32(i)*96, 176, 90, 28, uintptr(idTeHeatBase+i))
	}

	coldC, midC, hotC := effectiveCustomHeatStops()
	dlg.lblStops = mkLbl(tr("te_stops_lbl", "Stops (Frío / Medio / Caliente):"), 16, 220, 274, 22)
	dlg.edtCold = mkEdt(formatRGBHex(coldC), 296, 216, 92, 26, idTeEdtCold)
	dlg.edtMid = mkEdt(formatRGBHex(midC), 396, 216, 92, 26, idTeEdtMid)
	dlg.edtHot = mkEdt(formatRGBHex(hotC), 496, 216, 92, 26, idTeEdtHot)

	dlg.lblWave = mkLbl(tr("te_wave_lbl", "Trazo 2D Bin HD:"), 16, 306, 196, 22)
	for i, lbl := range themeWaveLbls {
		dlg.btnWave[i] = mkBtn(lbl, 218+int32(i)*96, 302, 90, 28, uintptr(idTeWaveBase+i))
	}

	// Controles Tab 1: Colores granulares por vista
	vc := defaultViewColorConfig()
	if activeUIConfig.ViewColors.Enabled {
		vc = activeUIConfig.ViewColors
		defVC := defaultViewColorConfig()
		for i := 0; i < 5; i++ {
			if strings.TrimSpace(vc.MapBands[i]) == "" {
				vc.MapBands[i] = defVC.MapBands[i]
			}
		}
		for i := 0; i < 8; i++ {
			if strings.TrimSpace(vc.CurveColors[i]) == "" {
				vc.CurveColors[i] = defVC.CurveColors[i]
			}
		}
		vc.DiffPos = firstNonEmpty(vc.DiffPos, defVC.DiffPos)
		vc.DiffNeg = firstNonEmpty(vc.DiffNeg, defVC.DiffNeg)
		vc.AxisText = firstNonEmpty(vc.AxisText, defVC.AxisText)
		vc.HexAddr = firstNonEmpty(vc.HexAddr, defVC.HexAddr)
		vc.HexMod = firstNonEmpty(vc.HexMod, defVC.HexMod)
		vc.HexSel = firstNonEmpty(vc.HexSel, defVC.HexSel)
	}
	dlg.lblSecBands = mkLbl(tr("te_vc_bands", "Bandas de resaltado Mapa 2D/3D (5):"), 16, 52, 420, 22)
	dlg.btnResetView = mkBtn(tr("te_vc_reset", "Restablecer vista"), 680, 48, 160, 26, idTeBtnResetView)
	for i := 0; i < 5; i++ {
		dlg.lblBands[i] = mkLbl(fmt.Sprintf("B%d:", i+1), 16, 80, 32, 22)
		dlg.edtBands[i] = mkEdt(vc.MapBands[i], 50, 76, 86, 26, uintptr(idTeBandBase+i))
	}
	dlg.lblSecCurves = mkLbl(tr("te_vc_curves", "Colores de curvas Gráfica 2D HD (8):"), 16, 118, 420, 22)
	for i := 0; i < 8; i++ {
		dlg.lblCurves[i] = mkLbl(fmt.Sprintf("C%d:", i+1), 16, 146, 36, 22)
		dlg.edtCurves[i] = mkEdt(vc.CurveColors[i], 54, 142, 92, 26, uintptr(idTeCurveBase+i))
	}
	dlg.lblSecToks = mkLbl(tr("te_vc_tokens", "Diff, Ejes X/Y y Hexdump:"), 16, 222, 420, 22)
	tokNames := [6]string{
		tr("te_tok_diff_pos", "Diff +:"),
		tr("te_tok_diff_neg", "Diff -:"),
		tr("te_tok_axis", "Ejes X/Y:"),
		tr("te_tok_hex_addr", "Hex Dir:"),
		tr("te_tok_hex_mod", "Hex Mod:"),
		tr("te_tok_hex_sel", "Hex Sel:"),
	}
	tokVals := [6]string{vc.DiffPos, vc.DiffNeg, vc.AxisText, vc.HexAddr, vc.HexMod, vc.HexSel}
	for i := 0; i < 6; i++ {
		dlg.lblToks[i] = mkLbl(tokNames[i], 16, 250, 82, 22)
		dlg.edtToks[i] = mkEdt(tokVals[i], 102, 246, 108, 26, uintptr(idTeTokBase+i))
	}

	dlg.btnLive = mkBtn(tr("te_btn_live", "Aplicar en vivo"), 16, 424, 132, 30, idTeBtnLive)
	dlg.btnSaveLb = mkBtn(tr("te_btn_savelib", "Guardar librería"), 154, 424, 140, 30, idTeBtnSaveLb)
	dlg.btnImport = mkBtn(tr("te_btn_import", "Importar..."), 300, 424, 118, 30, idTeBtnImport)
	dlg.btnExport = mkBtn(tr("te_btn_export", "Exportar..."), 424, 424, 118, 30, idTeBtnExport)
	dlg.btnClose = mkBtn(tr("btn_close", "Cerrar"), 556, 424, 108, 30, idTeBtnClose)

	dlg.switchTab(0)
	dlg.relayout()
	fnShowWindow.Call(uintptr(dlg.hwnd), gSWShow)
	fnUpdateWindow.Call(uintptr(dlg.hwnd))
}

func (dlg *themeEditorDialogState) switchTab(tab int) {
	if tab < 0 || tab > 1 {
		tab = 0
	}
	dlg.activeTab = tab
	show0 := uintptr(gSWShow)
	show1 := uintptr(gSWHide)
	if tab == 1 {
		show0 = gSWHide
		show1 = gSWShow
	}
	for _, h := range []syscall.Handle{dlg.lblName, dlg.edtName, dlg.lblHeat, dlg.lblStops, dlg.edtCold, dlg.edtMid, dlg.edtHot, dlg.lblWave} {
		if h != 0 {
			fnShowWindow.Call(uintptr(h), show0)
		}
	}
	for i := 0; i < 7; i++ {
		fnShowWindow.Call(uintptr(dlg.lblCols[i]), show0)
		fnShowWindow.Call(uintptr(dlg.edtCols[i]), show0)
	}
	for i := 0; i < 5; i++ {
		fnShowWindow.Call(uintptr(dlg.btnHeat[i]), show0)
	}
	for i := 0; i < 4; i++ {
		fnShowWindow.Call(uintptr(dlg.btnWave[i]), show0)
	}

	for _, h := range []syscall.Handle{dlg.lblSecBands, dlg.btnResetView, dlg.lblSecCurves, dlg.lblSecToks} {
		if h != 0 {
			fnShowWindow.Call(uintptr(h), show1)
		}
	}
	for i := 0; i < 5; i++ {
		fnShowWindow.Call(uintptr(dlg.lblBands[i]), show1)
		fnShowWindow.Call(uintptr(dlg.edtBands[i]), show1)
	}
	for i := 0; i < 8; i++ {
		fnShowWindow.Call(uintptr(dlg.lblCurves[i]), show1)
		fnShowWindow.Call(uintptr(dlg.edtCurves[i]), show1)
	}
	for i := 0; i < 6; i++ {
		fnShowWindow.Call(uintptr(dlg.lblToks[i]), show1)
		fnShowWindow.Call(uintptr(dlg.edtToks[i]), show1)
	}
	if dlg.hwnd != 0 {
		fnRedrawWindow.Call(uintptr(dlg.hwnd), 0, 0, 0x0001|0x0004|0x0080|0x0100)
	}
}

func (dlg *themeEditorDialogState) collectViewColors() ViewColorConfig {
	def := defaultViewColorConfig()
	vc := def
	vc.Enabled = dlg.viewDirty || activeUIConfig.ViewColors.Enabled || dlg.activeTab == 1
	for i := 0; i < 5; i++ {
		fb, _ := parseRGBHex(def.MapBands[i], rgbColor{0x38, 0xBD, 0xF8})
		c, _ := parseRGBHex(getCtrlText(dlg.edtBands[i]), fb)
		vc.MapBands[i] = formatRGBHex(c)
	}
	for i := 0; i < 8; i++ {
		fb, _ := parseRGBHex(def.CurveColors[i], rgbColor{0x38, 0xBD, 0xF8})
		c, _ := parseRGBHex(getCtrlText(dlg.edtCurves[i]), fb)
		vc.CurveColors[i] = formatRGBHex(c)
	}
	tokDefs := [6]string{def.DiffPos, def.DiffNeg, def.AxisText, def.HexAddr, def.HexMod, def.HexSel}
	var tokOut [6]string
	for i := 0; i < 6; i++ {
		fb, _ := parseRGBHex(tokDefs[i], rgbColor{0x38, 0xBD, 0xF8})
		c, _ := parseRGBHex(getCtrlText(dlg.edtToks[i]), fb)
		tokOut[i] = formatRGBHex(c)
	}
	vc.DiffPos = tokOut[0]
	vc.DiffNeg = tokOut[1]
	vc.AxisText = tokOut[2]
	vc.HexAddr = tokOut[3]
	vc.HexMod = tokOut[4]
	vc.HexSel = tokOut[5]
	return vc
}

func (dlg *themeEditorDialogState) populateViewColors(vc ViewColorConfig) {
	def := defaultViewColorConfig()
	for i := 0; i < 5; i++ {
		setCtrlText(dlg.edtBands[i], firstNonEmpty(vc.MapBands[i], def.MapBands[i]))
	}
	for i := 0; i < 8; i++ {
		setCtrlText(dlg.edtCurves[i], firstNonEmpty(vc.CurveColors[i], def.CurveColors[i]))
	}
	vals := [6]string{
		firstNonEmpty(vc.DiffPos, def.DiffPos),
		firstNonEmpty(vc.DiffNeg, def.DiffNeg),
		firstNonEmpty(vc.AxisText, def.AxisText),
		firstNonEmpty(vc.HexAddr, def.HexAddr),
		firstNonEmpty(vc.HexMod, def.HexMod),
		firstNonEmpty(vc.HexSel, def.HexSel),
	}
	for i := 0; i < 6; i++ {
		setCtrlText(dlg.edtToks[i], vals[i])
	}
}

func (dlg *themeEditorDialogState) collectCurrentThemeFile() (BinolsThemeFile, guiTheme) {
	cur := currentTheme()
	nm := strings.TrimSpace(getCtrlText(dlg.edtName))
	if nm == "" {
		nm = "Custom Theme"
	}
	id := sanitizeThemeID(nm)
	bg, _ := parseRGBHex(getCtrlText(dlg.edtCols[0]), cur.Bg)
	panel, _ := parseRGBHex(getCtrlText(dlg.edtCols[1]), cur.Panel)
	surf, _ := parseRGBHex(getCtrlText(dlg.edtCols[2]), cur.Surface)
	border, _ := parseRGBHex(getCtrlText(dlg.edtCols[3]), cur.Border)
	textC, _ := parseRGBHex(getCtrlText(dlg.edtCols[4]), cur.Text)
	muted, _ := parseRGBHex(getCtrlText(dlg.edtCols[5]), cur.Muted)
	accent, _ := parseRGBHex(getCtrlText(dlg.edtCols[6]), cur.Accent)

	defCold, defMid, defHot := effectiveCustomHeatStops()
	cold, _ := parseRGBHex(getCtrlText(dlg.edtCold), defCold)
	mid, _ := parseRGBHex(getCtrlText(dlg.edtMid), defMid)
	hot, _ := parseRGBHex(getCtrlText(dlg.edtHot), defHot)

	pal := activeUIConfig.HeatmapPalette
	if pal == "" {
		pal = "classic"
	}
	wv := activeUIConfig.WaveStyle2D
	if wv == "" {
		wv = "line"
	}

	vc := dlg.collectViewColors()
	tf := BinolsThemeFile{
		FormatVersion:  2,
		ID:             id,
		Name:           nm,
		Style:          "matte",
		Radius:         6,
		Bg:             formatRGBHex(bg),
		Panel:          formatRGBHex(panel),
		Surface:        formatRGBHex(surf),
		Border:         formatRGBHex(border),
		Text:           formatRGBHex(textC),
		Muted:          formatRGBHex(muted),
		Accent:         formatRGBHex(accent),
		HeatmapPalette: pal,
		HeatCold:       formatRGBHex(cold),
		HeatMid:        formatRGBHex(mid),
		HeatHot:        formatRGBHex(hot),
		WaveStyle2D:    wv,
		ViewColors:     &vc,
	}
	gt := guiTheme{
		ID:         id,
		Name:       nm,
		Style:      "matte",
		Radius:     6,
		Win11Round: 2,
		Bg:         bg,
		Panel:      panel,
		Surface:    surf,
		Border:     border,
		Text:       textC,
		Muted:      muted,
		Accent:     accent,
	}
	return tf, gt
}

func (dlg *themeEditorDialogState) populateControlsFromTheme(tf BinolsThemeFile, gt guiTheme) {
	setCtrlText(dlg.edtName, gt.Name)
	vals := [7]rgbColor{gt.Bg, gt.Panel, gt.Surface, gt.Border, gt.Text, gt.Muted, gt.Accent}
	for i := 0; i < 7; i++ {
		setCtrlText(dlg.edtCols[i], formatRGBHex(vals[i]))
	}
	if tf.HeatCold != "" {
		setCtrlText(dlg.edtCold, tf.HeatCold)
	}
	if tf.HeatMid != "" {
		setCtrlText(dlg.edtMid, tf.HeatMid)
	}
	if tf.HeatHot != "" {
		setCtrlText(dlg.edtHot, tf.HeatHot)
	}
	if tf.ViewColors != nil {
		dlg.viewDirty = tf.ViewColors.Enabled
		dlg.populateViewColors(*tf.ViewColors)
	}
}

func (dlg *themeEditorDialogState) applyLive() {
	tf, gt := dlg.collectCurrentThemeFile()
	registerOrUpdateCustomTheme(gt)
	cold, _ := parseRGBHex(tf.HeatCold, rgbColor{0x17, 0x2F, 0x57})
	mid, _ := parseRGBHex(tf.HeatMid, rgbColor{0x15, 0x73, 0x47})
	hot, _ := parseRGBHex(tf.HeatHot, rgbColor{0xC4, 0x2B, 0x2B})
	activeUIConfig.CustomHeatCold = [3]uint8{cold.r, cold.g, cold.b}
	activeUIConfig.CustomHeatMid = [3]uint8{mid.r, mid.g, mid.b}
	activeUIConfig.CustomHeatHot = [3]uint8{hot.r, hot.g, hot.b}
	if tf.ViewColors != nil {
		activeUIConfig.ViewColors = *tf.ViewColors
	}
	activeThemeID = gt.ID
	activeUIConfig.ThemeID = gt.ID
	if dlg.parent != nil {
		dlg.parent.aplicarConfigVisualEnVivo()
	} else {
		saveUIConfig()
	}
	activarBarraTituloOscura(dlg.hwnd)
	fnRedrawWindow.Call(uintptr(dlg.hwnd), 0, 0, 0x0001|0x0004|0x0080|0x0100)
}

func (dlg *themeEditorDialogState) relayout() {
	if dlg == nil || dlg.hwnd == 0 {
		return
	}
	var rc gRect
	fnGetClientRect.Call(uintptr(dlg.hwnd), uintptr(unsafe.Pointer(&rc)))
	cw := rc.Right - rc.Left
	ch := rc.Bottom - rc.Top
	if cw < 520 || ch < 360 {
		return
	}
	const pad = int32(16)
	fnMoveWindow.Call(uintptr(dlg.btnTabGen), uintptr(pad), 10, 184, 28, 1)
	fnMoveWindow.Call(uintptr(dlg.btnTabVw), uintptr(pad+190), 10, 196, 28, 1)

	const yOff = int32(38)
	fnMoveWindow.Call(uintptr(dlg.lblName), uintptr(pad), uintptr(18+yOff), 168, 22, 1)
	fnMoveWindow.Call(uintptr(dlg.edtName), uintptr(pad+174), uintptr(14+yOff), uintptr(cw-pad-(pad+174)), 26, 1)

	// Tab 0: 7 colores en rejilla de 4 columnas x 2 filas
	cols := int32(4)
	cellW := (cw - 2*pad - (cols-1)*10) / cols
	for i := 0; i < 7; i++ {
		r := int32(i) / cols
		c := int32(i) % cols
		x := pad + c*(cellW+10)
		y := int32(54) + yOff + r*36
		lblW := int32(84)
		edtW := cellW - lblW - 24
		if edtW < 70 {
			edtW = 70
		}
		fnMoveWindow.Call(uintptr(dlg.lblCols[i]), uintptr(x), uintptr(y+4), uintptr(lblW), 22, 1)
		fnMoveWindow.Call(uintptr(dlg.edtCols[i]), uintptr(x+lblW+2), uintptr(y), uintptr(edtW), 26, 1)
	}

	fnMoveWindow.Call(uintptr(dlg.lblHeat), uintptr(pad), uintptr(142+yOff), 196, 22, 1)
	hStart := pad + 202
	hBtnW := (cw - pad - hStart - 4*6) / 5
	if hBtnW < 64 {
		hBtnW = 64
	}
	for i := 0; i < 5; i++ {
		fnMoveWindow.Call(uintptr(dlg.btnHeat[i]), uintptr(hStart+int32(i)*(hBtnW+6)), uintptr(138+yOff), uintptr(hBtnW), 28, 1)
	}

	fnMoveWindow.Call(uintptr(dlg.lblStops), uintptr(pad), uintptr(182+yOff), 274, 22, 1)
	stX := pad + 280
	stW := (cw - pad - stX - 2*8) / 3
	if stW > 110 {
		stW = 110
	}
	if stW < 74 {
		stW = 74
	}
	fnMoveWindow.Call(uintptr(dlg.edtCold), uintptr(stX), uintptr(178+yOff), uintptr(stW), 26, 1)
	fnMoveWindow.Call(uintptr(dlg.edtMid), uintptr(stX+stW+8), uintptr(178+yOff), uintptr(stW), 26, 1)
	fnMoveWindow.Call(uintptr(dlg.edtHot), uintptr(stX+2*(stW+8)), uintptr(178+yOff), uintptr(stW), 26, 1)

	dlg.gradRect = gRect{Left: pad, Top: 216 + yOff, Right: cw - pad, Bottom: 248 + yOff}

	fnMoveWindow.Call(uintptr(dlg.lblWave), uintptr(pad), uintptr(268+yOff), 196, 22, 1)
	wBtnW := (cw - pad - hStart - 3*6) / 4
	if wBtnW < 64 {
		wBtnW = 64
	}
	for i := 0; i < 4; i++ {
		fnMoveWindow.Call(uintptr(dlg.btnWave[i]), uintptr(hStart+int32(i)*(wBtnW+6)), uintptr(264+yOff), uintptr(wBtnW), 28, 1)
	}

	// Tab 1: Colores granulares por vista (5 bandas + 8 curvas + 6 tokens Diff/Ejes/Hex)
	fnMoveWindow.Call(uintptr(dlg.lblSecBands), uintptr(pad), 52, uintptr(cw-2*pad-176), 22, 1)
	fnMoveWindow.Call(uintptr(dlg.btnResetView), uintptr(cw-pad-166), 48, 166, 26, 1)
	bColW := (cw - 2*pad - 4*8) / 5
	for i := 0; i < 5; i++ {
		bx := pad + int32(i)*(bColW+8)
		lblW := int32(30)
		edtW := bColW - lblW - 24
		if edtW < 64 {
			edtW = 64
		}
		fnMoveWindow.Call(uintptr(dlg.lblBands[i]), uintptr(bx), 82, uintptr(lblW), 22, 1)
		fnMoveWindow.Call(uintptr(dlg.edtBands[i]), uintptr(bx+lblW+2), 78, uintptr(edtW), 26, 1)
	}

	fnMoveWindow.Call(uintptr(dlg.lblSecCurves), uintptr(pad), 118, uintptr(cw-2*pad), 22, 1)
	cColW := (cw - 2*pad - 3*10) / 4
	for i := 0; i < 8; i++ {
		r := int32(i) / 4
		c := int32(i) % 4
		cx := pad + c*(cColW+10)
		cy := int32(144) + r*34
		lblW := int32(34)
		edtW := cColW - lblW - 24
		if edtW < 68 {
			edtW = 68
		}
		fnMoveWindow.Call(uintptr(dlg.lblCurves[i]), uintptr(cx), uintptr(cy+4), uintptr(lblW), 22, 1)
		fnMoveWindow.Call(uintptr(dlg.edtCurves[i]), uintptr(cx+lblW+2), uintptr(cy), uintptr(edtW), 26, 1)
	}

	fnMoveWindow.Call(uintptr(dlg.lblSecToks), uintptr(pad), 220, uintptr(cw-2*pad), 22, 1)
	tColW := (cw - 2*pad - 2*12) / 3
	for i := 0; i < 6; i++ {
		r := int32(i) / 3
		c := int32(i) % 3
		tx := pad + c*(tColW+12)
		ty := int32(246) + r*34
		lblW := int32(84)
		edtW := tColW - lblW - 24
		if edtW < 76 {
			edtW = 76
		}
		fnMoveWindow.Call(uintptr(dlg.lblToks[i]), uintptr(tx), uintptr(ty+4), uintptr(lblW), 22, 1)
		fnMoveWindow.Call(uintptr(dlg.edtToks[i]), uintptr(tx+lblW+2), uintptr(ty), uintptr(edtW), 26, 1)
	}

	footY := ch - 44
	availFoot := cw - 2*pad - 4*6
	bW := availFoot / 5
	bx := pad
	for _, b := range []syscall.Handle{dlg.btnLive, dlg.btnSaveLb, dlg.btnImport, dlg.btnExport} {
		fnMoveWindow.Call(uintptr(b), uintptr(bx), uintptr(footY), uintptr(bW), 30, 1)
		bx += bW + 6
	}
	fnMoveWindow.Call(uintptr(dlg.btnClose), uintptr(bx), uintptr(footY), uintptr(cw-pad-bx), 30, 1)
	fnInvalidateRect.Call(uintptr(dlg.hwnd), 0, 0)
}

func themeEditorWndProc(hwnd syscall.Handle, msg uint32, wParam, lParam uintptr) uintptr {
	dlg := activeThemeEditorDlg
	if dlg == nil || dlg.hwnd != hwnd {
		r, _, _ := fnDefWindowProcW.Call(uintptr(hwnd), uintptr(msg), wParam, lParam)
		return r
	}
	g := dlg.parent
	switch msg {
	case gWMGetMinMaxInfo:
		if lParam != 0 {
			mmi := (*aiMinMaxInfo)(ptrFromLParam(lParam))
			mmi.MinTrackSize.X = 820
			mmi.MinTrackSize.Y = 440
			return 0
		}
	case gWMSize:
		dlg.relayout()
		return 0
	case gWMEraseBkgnd:
		return 1
	case gWMCtlColorStatic:
		th := currentTheme()
		fnSetTextColor.Call(wParam, gRGB(th.Text.r, th.Text.g, th.Text.b))
		fnSetBkColor.Call(wParam, gRGB(th.Bg.r, th.Bg.g, th.Bg.b))
		return uintptr(g.brushBg)
	case gWMCtlColorEdit:
		th := currentTheme()
		edBg := darkenRGB(th.Bg, 0.12)
		fnSetTextColor.Call(wParam, gRGB(th.Text.r, th.Text.g, th.Text.b))
		fnSetBkColor.Call(wParam, gRGB(edBg.r, edBg.g, edBg.b))
		return uintptr(g.brushEditor)
	case gWMDrawItem:
		if lParam != 0 {
			dis := (*drawItemStruct)(ptrFromLParam(lParam))
			id := int(dis.ctlID)
			isPrimary := id == idTeBtnLive || id == idTeBtnSaveLb ||
				(id == idTeTabGen && dlg.activeTab == 0) ||
				(id == idTeTabView && dlg.activeTab == 1)
			if id >= idTeHeatBase && id < idTeHeatBase+5 {
				pal := activeUIConfig.HeatmapPalette
				if pal == "" {
					pal = "classic"
				}
				isPrimary = pal == themeHeatIDs[id-idTeHeatBase]
			} else if id >= idTeWaveBase && id < idTeWaveBase+4 {
				wv := activeUIConfig.WaveStyle2D
				if wv == "" {
					wv = "line"
				}
				isPrimary = wv == themeWaveIDs[id-idTeWaveBase]
			}
			dibujarBotonDialogoOscuro(dis, isPrimary, false, g.fontUI)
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
				drawLine(dc, 16, 42, w-16, 42, 1, th.Border.r, th.Border.g, th.Border.b)

				if dlg.activeTab == 0 {
					const yOff = int32(38)
					// Muestras de color al lado de cada EDIT
					for i := 0; i < 7; i++ {
						cols := int32(4)
						cellW := (w - 32 - (cols-1)*10) / cols
						r := int32(i) / cols
						c := int32(i) % cols
						sx := 16 + c*(cellW+10) + cellW - 18
						sy := int32(54) + yOff + r*36 + 4
						swCol, _ := parseRGBHex(getCtrlText(dlg.edtCols[i]), th.Accent)
						fillSolidRect(dc, sx, sy, sx+16, sy+18, swCol.r, swCol.g, swCol.b)
						frameSolidRect(dc, sx, sy, sx+16, sy+18, th.Border.r, th.Border.g, th.Border.b)
					}

					// Barra de vista previa en vivo del gradiente térmico 2D/3D (64 bandas)
					gr := dlg.gradRect
					if gr.Right > gr.Left+16 {
						steps := int32(64)
						gw := gr.Right - gr.Left
						for s := int32(0); s < steps; s++ {
							t := float64(s) / float64(steps-1)
							cr2, cg2, cb2 := colorMapaCalor(t)
							x1 := gr.Left + s*gw/steps
							x2 := gr.Left + (s+1)*gw/steps
							fillSolidRect(dc, x1, gr.Top, x2, gr.Bottom, cr2, cg2, cb2)
						}
						frameSolidRect(dc, gr.Left, gr.Top, gr.Right, gr.Bottom, th.Border.r, th.Border.g, th.Border.b)
					}

					libInfo := fmt.Sprintf(tr("te_lib_hint", "Librería de temas: %s  (%d temas cargados)"),
						userThemesDir(), len(allAvailableThemes()))
					drawTextAt(dc, g.fontUI, libInfo, 16, 306+yOff, w-16, 330+yOff, th.Muted.r, th.Muted.g, th.Muted.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000)
				} else {
					// Muestras de color Tab 1: 5 bandas + 8 curvas + 6 tokens
					pad := int32(16)
					bColW := (w - 2*pad - 4*8) / 5
					var bandCols [5]rgbColor
					for i := 0; i < 5; i++ {
						sx := pad + int32(i)*(bColW+8) + bColW - 18
						sy := int32(82)
						swCol, _ := parseRGBHex(getCtrlText(dlg.edtBands[i]), th.Accent)
						bandCols[i] = swCol
						fillSolidRect(dc, sx, sy, sx+16, sy+18, swCol.r, swCol.g, swCol.b)
						frameSolidRect(dc, sx, sy, sx+16, sy+18, th.Border.r, th.Border.g, th.Border.b)
					}
					cColW := (w - 2*pad - 3*10) / 4
					var curveCols [8]rgbColor
					for i := 0; i < 8; i++ {
						r := int32(i) / 4
						c := int32(i) % 4
						sx := pad + c*(cColW+10) + cColW - 18
						sy := int32(148) + r*34
						swCol, _ := parseRGBHex(getCtrlText(dlg.edtCurves[i]), th.Accent)
						curveCols[i] = swCol
						fillSolidRect(dc, sx, sy, sx+16, sy+18, swCol.r, swCol.g, swCol.b)
						frameSolidRect(dc, sx, sy, sx+16, sy+18, th.Border.r, th.Border.g, th.Border.b)
					}
					tColW := (w - 2*pad - 2*12) / 3
					for i := 0; i < 6; i++ {
						r := int32(i) / 3
						c := int32(i) % 3
						sx := pad + c*(tColW+12) + tColW - 18
						sy := int32(250) + r*34
						swCol, _ := parseRGBHex(getCtrlText(dlg.edtToks[i]), th.Accent)
						fillSolidRect(dc, sx, sy, sx+16, sy+18, swCol.r, swCol.g, swCol.b)
						frameSolidRect(dc, sx, sy, sx+16, sy+18, th.Border.r, th.Border.g, th.Border.b)
					}
					// Vista previa en vivo: gradiente continuo de las 5 bandas (y=328..354)
					prevL, prevR := pad, w-pad
					if prevR > prevL+40 {
						pw := prevR - prevL
						steps := int32(64)
						for s := int32(0); s < steps; s++ {
							t := float64(s) / float64(steps-1)
							seg := t * 4.0
							idx := int(seg)
							if idx >= 4 {
								idx = 3
							}
							u := seg - float64(idx)
							cMix := blendRGB(bandCols[idx], bandCols[idx+1], u)
							x1 := prevL + s*pw/steps
							x2 := prevL + (s+1)*pw/steps
							fillSolidRect(dc, x1, 328, x2, 354, cMix.r, cMix.g, cMix.b)
						}
						frameSolidRect(dc, prevL, 328, prevR, 354, th.Border.r, th.Border.g, th.Border.b)
						// Vista previa de las 8 curvas 2D en píldoras ordenadas (y=364..390)
						swW := (pw - 7*6) / 8
						for i := 0; i < 8; i++ {
							px1 := prevL + int32(i)*(swW+6)
							px2 := px1 + swW
							fillSolidRect(dc, px1, 364, px2, 390, curveCols[i].r, curveCols[i].g, curveCols[i].b)
							frameSolidRect(dc, px1, 364, px2, 390, th.Border.r, th.Border.g, th.Border.b)
							drawTextAt(dc, g.fontMono, fmt.Sprintf("C%d", i+1), px1, 364, px2, 390, 0x0B, 0x0F, 0x17, gDTCenter|gDTVCenter|gDTSingleLine)
						}
					}
				}

				fnBitBlt.Call(hdc, 0, 0, uintptr(w), uintptr(h), memDC, 0, 0, gSRCCOPY)
				fnSelectObject.Call(memDC, oldBmp)
				fnDeleteObject.Call(memBmp)
				fnDeleteDC.Call(memDC)
			}
			fnEndPaint.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&ps)))
		}
		return 0
	case gWMCommand:
		id := int(wParam & 0xFFFF)
		code := uint16((wParam >> 16) & 0xFFFF)
		if code == gENChange && ((id >= idTeBandBase && id <= idTeTokBase+5) || (id >= idTeEdtBg && id <= idTeEdtHot)) {
			if id >= idTeBandBase && id <= idTeTokBase+5 {
				dlg.viewDirty = true
			}
			fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			return 0
		}
		if id == idTeTabGen {
			dlg.switchTab(0)
			return 0
		}
		if id == idTeTabView {
			dlg.switchTab(1)
			return 0
		}
		if id == idTeBtnResetView {
			defVC := defaultViewColorConfig()
			dlg.viewDirty = false
			dlg.populateViewColors(defVC)
			activeUIConfig.ViewColors = defVC
			if dlg.parent != nil {
				dlg.parent.aplicarConfigVisualEnVivo()
			} else {
				saveUIConfig()
			}
			fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			return 0
		}
		if id >= idTeHeatBase && id < idTeHeatBase+5 {
			activeUIConfig.HeatmapPalette = themeHeatIDs[id-idTeHeatBase]
			if activeUIConfig.HeatmapPalette == "custom" {
				defCold, defMid, defHot := effectiveCustomHeatStops()
				cold, _ := parseRGBHex(getCtrlText(dlg.edtCold), defCold)
				mid, _ := parseRGBHex(getCtrlText(dlg.edtMid), defMid)
				hot, _ := parseRGBHex(getCtrlText(dlg.edtHot), defHot)
				activeUIConfig.CustomHeatCold = [3]uint8{cold.r, cold.g, cold.b}
				activeUIConfig.CustomHeatMid = [3]uint8{mid.r, mid.g, mid.b}
				activeUIConfig.CustomHeatHot = [3]uint8{hot.r, hot.g, hot.b}
			}
			saveUIConfig()
			if g != nil && g.canvas != 0 {
				fnInvalidateRect.Call(uintptr(g.canvas), 0, 0)
			}
			fnRedrawWindow.Call(uintptr(hwnd), 0, 0, 0x0001|0x0004|0x0080|0x0100)
			return 0
		}
		if id >= idTeWaveBase && id < idTeWaveBase+4 {
			activeUIConfig.WaveStyle2D = themeWaveIDs[id-idTeWaveBase]
			saveUIConfig()
			if g != nil && g.canvas != 0 {
				fnInvalidateRect.Call(uintptr(g.canvas), 0, 0)
			}
			fnRedrawWindow.Call(uintptr(hwnd), 0, 0, 0x0001|0x0004|0x0080|0x0100)
			return 0
		}
		switch id {
		case idTeBtnLive:
			dlg.applyLive()
			return 0
		case idTeBtnSaveLb:
			tf, _ := dlg.collectCurrentThemeFile()
			dir := userThemesDir()
			_ = os.MkdirAll(dir, 0755)
			dst := filepath.Join(dir, tf.ID+".btheme")
			if raw, err := json.MarshalIndent(tf, "", "  "); err == nil {
				if os.WriteFile(dst, raw, 0644) == nil {
					dlg.applyLive()
					if g != nil {
						g.actualizarTituloYEstado(fmt.Sprintf(tr("st_theme_saved", "Tema guardado: %s"), dst))
					}
				}
			}
			return 0
		case idTeBtnImport:
			flt := makeFilterUTF16(tr("flt_themes", "Themes (*.btheme;*.rx14theme;*.json)"), "*.btheme;*.rx14theme;*.json", tr("flt_all", "All Files (*.*)"), "*.*")
			if p, ok := dialogAbrirArchivo(hwnd, tr("te_imp_title", "Importar tema (.btheme / .rx14theme)"), flt); ok {
				if raw, err := os.ReadFile(p); err == nil {
					if tf, gt, errP := ParsearArchivoTemaPortable(raw); errP == nil {
						activeUIConfig.HeatmapPalette = tf.HeatmapPalette
						activeUIConfig.WaveStyle2D = tf.WaveStyle2D
						dlg.populateControlsFromTheme(tf, gt)
						dlg.applyLive()
						if g != nil {
							g.actualizarTituloYEstado(fmt.Sprintf(tr("st_theme_imported", "Tema importado: %s"), gt.Name))
						}
					}
				}
			}
			return 0
		case idTeBtnExport:
			tf, _ := dlg.collectCurrentThemeFile()
			flt := makeFilterUTF16(tr("flt_btheme", "Binols Theme (*.btheme)"), "*.btheme", "JSON (*.json)", "*.json")
			if p, ok := dialogGuardarArchivo(hwnd, tr("te_exp_title", "Exportar tema (.btheme)"), tf.ID+".btheme", flt); ok {
				if filepath.Ext(p) == "" {
					p += ".btheme"
				}
				if raw, err := json.MarshalIndent(tf, "", "  "); err == nil {
					_ = os.WriteFile(p, raw, 0644)
					if g != nil {
						g.actualizarTituloYEstado(fmt.Sprintf(tr("st_theme_saved", "Tema guardado: %s"), filepath.Base(p)))
					}
				}
			}
			return 0
		case idTeBtnClose:
			fnDestroyWindow.Call(uintptr(hwnd))
			return 0
		}
	case gWMDestroy:
		activeThemeEditorDlg = nil
		return 0
	}
	r, _, _ := fnDefWindowProcW.Call(uintptr(hwnd), uintptr(msg), wParam, lParam)
	return r
}
