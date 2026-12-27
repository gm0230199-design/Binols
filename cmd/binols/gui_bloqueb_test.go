//go:build windows

package main

import (
	"encoding/json"
	"testing"

	"binols"
)

func TestWorkspaceTabsSwitchAndCrossTabCompare(t *testing.T) {
	g := &guiAppState{
		viewBits:    8,
		tabActiva:   4,
		selCharIdx:  -1,
		autoCloseMs: 1, // evita diálogos modales durante tests
	}
	g.initWorkspaceTabs()
	if len(g.wsTabs) != 1 || g.wsActiveTab != 0 {
		t.Fatalf("expected 1 initial workspace tab, got %d (active=%d)", len(g.wsTabs), g.wsActiveTab)
	}

	// Poblar pestaña 0 con ROM A
	romA := make([]byte, 256)
	for i := range romA {
		romA[i] = byte(i)
	}
	g.binPath = "golf_stage0.bin"
	g.img = binols.DesdeBin(romA, 0)
	g.imgOrig = append([]byte(nil), romA...)
	g.dirty = true
	g.bookmarks = []binols.ProyectoBookmark{{Addr: 0x40, Label: "Boost"}}

	// Abrir pestaña 1 con ROM B
	idx1 := g.nuevaPestanaProyecto()
	if idx1 != 1 || len(g.wsTabs) != 2 {
		t.Fatalf("expected active tab 1 and 2 total tabs, got active=%d total=%d", idx1, len(g.wsTabs))
	}
	if g.img != nil || g.binPath != "" || g.dirty || len(g.bookmarks) != 0 {
		t.Fatalf("new tab must start clean; got binPath=%q dirty=%v bms=%d", g.binPath, g.dirty, len(g.bookmarks))
	}

	romB := make([]byte, 256)
	for i := range romB {
		romB[i] = byte(255 - i)
	}
	g.binPath = "golf_stage1.bin"
	g.img = binols.DesdeBin(romB, 0)
	g.imgOrig = append([]byte(nil), romB...)

	// Cross-Tab Compare: comparar pestaña 1 (ROM B) usando pestaña 0 (ROM A) como referencia
	comps := g.obtenerPestanasComparables()
	if len(comps) != 1 || comps[0].tabIdx != 0 {
		t.Fatalf("expected 1 comparable tab (idx 0), got %+v", comps)
	}
	g.aplicarReferenciaComparacionPestana(0)
	if len(g.imgOrig) != 256 || g.imgOrig[10] != 10 {
		t.Fatalf("cross-tab compare did not copy reference bytes from tab 0")
	}

	// Verificar aviso de pestañas sucias no activas
	if hasDirty, nm := g.hayOtrasPestanasSucias(); !hasDirty || nm != "golf_stage0.bin" {
		t.Fatalf("expected tab 0 dirty detection, got hasDirty=%v name=%q", hasDirty, nm)
	}

	// Conmutar de vuelta a pestaña 0 y verificar aislamiento total de estado
	g.cambiarPestanaProyecto(0)
	if g.binPath != "golf_stage0.bin" || !g.dirty || len(g.bookmarks) != 1 || g.bookmarks[0].Label != "Boost" {
		t.Fatalf("tab 0 state was not preserved cleanly: bin=%q dirty=%v bms=%v", g.binPath, g.dirty, g.bookmarks)
	}

	// Ciclar con siguientePestanaProyecto
	g.siguientePestanaProyecto()
	if g.wsActiveTab != 1 || g.binPath != "golf_stage1.bin" {
		t.Fatalf("next tab switch failed: active=%d bin=%q", g.wsActiveTab, g.binPath)
	}

	// Cerrar pestaña 1 -> regresa a pestaña 0
	g.cerrarPestanaProyecto(1)
	if len(g.wsTabs) != 1 || g.wsActiveTab != 0 || g.binPath != "golf_stage0.bin" {
		t.Fatalf("closing tab 1 failed: len=%d active=%d bin=%q", len(g.wsTabs), g.wsActiveTab, g.binPath)
	}

	// Cerrar la única pestaña -> se reinicia vacía
	g.cerrarPestanaProyecto(0)
	if len(g.wsTabs) != 1 || g.binPath != "" || g.img != nil {
		t.Fatalf("closing last tab should reset to a clean empty tab")
	}
}

func TestPerViewColorsPersistenceAndRendering(t *testing.T) {
	prevCfg := activeUIConfig
	defer func() { activeUIConfig = prevCfg }()

	vc := defaultViewColorConfig()
	vc.Enabled = true
	vc.MapBands = [5]string{"#112233", "#224466", "#336699", "#CC8800", "#FF1122"}
	vc.CurveColors[0] = "#00FFAA"
	vc.CurveColors[1] = "#FF55CC"
	vc.DiffPos = "#10B981"
	vc.DiffNeg = "#F43F5E"
	vc.AxisText = "#E0E7FF"
	vc.HexAddr = "#94A3B8"
	vc.HexMod = "#FACC15"
	vc.HexSel = "#38BDF8"

	tf := BinolsThemeFile{
		FormatVersion:  2,
		ID:             "usr_view_test",
		Name:           "View Test",
		Style:          "matte",
		Bg:             "#121212",
		Panel:          "#181818",
		Surface:        "#212121",
		Border:         "#323232",
		Text:           "#EAEAEA",
		Muted:          "#969696",
		Accent:         "#E6B450",
		HeatmapPalette: "custom",
		ViewColors:     &vc,
	}
	raw, err := json.Marshal(tf)
	if err != nil {
		t.Fatalf("marshal theme failed: %v", err)
	}
	parsed, _, err := ParsearArchivoTemaPortable(raw)
	if err != nil {
		t.Fatalf("ParsearArchivoTemaPortable failed: %v", err)
	}
	if parsed.ViewColors == nil || !parsed.ViewColors.Enabled {
		t.Fatalf("expected ViewColors parsed & enabled")
	}
	if parsed.ViewColors.MapBands[4] != "#FF1122" || parsed.ViewColors.CurveColors[0] != "#00FFAA" || parsed.ViewColors.HexMod != "#FACC15" {
		t.Fatalf("unexpected parsed ViewColors: %+v", parsed.ViewColors)
	}

	activeUIConfig.HeatmapPalette = "custom"
	activeUIConfig.ViewColors = *parsed.ViewColors

	r0, g0, b0 := colorMapaCalor(0.0)
	r1, g1, b1 := colorMapaCalor(1.0)
	if r0 != 0x11 || g0 != 0x22 || b0 != 0x33 {
		t.Fatalf("expected low band #112233, got #%02X%02X%02X", r0, g0, b0)
	}
	if r1 != 0xFF || g1 != 0x11 || b1 != 0x22 {
		t.Fatalf("expected high band #FF1122, got #%02X%02X%02X", r1, g1, b1)
	}
	c0 := effectiveCurveColor(0)
	if c0.r != 0x00 || c0.g != 0xFF || c0.b != 0xAA {
		t.Fatalf("expected curve 0 #00FFAA, got %+v", c0)
	}
	if hm := effectiveHexModColor(); hm.r != 0xFA || hm.g != 0xCC || hm.b != 0x15 {
		t.Fatalf("expected hex mod #FACC15, got %+v", hm)
	}
}
