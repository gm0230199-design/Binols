//go:build windows

package main

import (
	"strings"
	"testing"

	"binols"
)

func TestUIScaleAutoDPIAndManualPresets(t *testing.T) {
	prevDPI := activeMonitorDPI
	prevCfg := activeUIConfig
	defer func() {
		activeMonitorDPI = prevDPI
		activeUIConfig = prevCfg
	}()

	// Modo Auto (0): debe respetar DPI real (96 -> 100%, 120 -> 125%, 192 -> 200%, 240 -> 225%)
	activeUIConfig.TextScalePct = 0
	activeMonitorDPI = 96
	if got := effectiveUIScalePct(); got != 100 {
		t.Fatalf("96 DPI Auto want 100, got %d", got)
	}
	activeMonitorDPI = 120
	if got := effectiveUIScalePct(); got != 125 {
		t.Fatalf("120 DPI Auto want 125, got %d", got)
	}
	activeMonitorDPI = 192 // Dell XPS 13.3" 4K @ 200%
	if got := effectiveUIScalePct(); got != 200 {
		t.Fatalf("192 DPI Auto want 200, got %d", got)
	}
	if got := uiFontPx(14); got != 28 {
		t.Fatalf("192 DPI font 14px want 28px, got %d", got)
	}
	if got := uiMenuBarH(); got != 64 {
		t.Fatalf("192 DPI menuBarH want 64px, got %d", got)
	}
	if badge := formatTextScaleBadge(); badge != "Auto (200%)" {
		t.Fatalf("unexpected badge: %q", badge)
	}

	// Override manual (ej. 150%) independiente del DPI del monitor
	activeMonitorDPI = 96
	activeUIConfig.TextScalePct = 150
	if got := effectiveUIScalePct(); got != 150 {
		t.Fatalf("manual 150%% want 150, got %d", got)
	}
	if got := uiPx(32); got != 48 {
		t.Fatalf("uiPx(32) at 150%% want 48, got %d", got)
	}
	if badge := formatTextScaleBadge(); badge != "150%" {
		t.Fatalf("unexpected manual badge: %q", badge)
	}

	// Clamping seguro (mínimo 70% para soportar preset 75%)
	if got := normalizeTextScalePct(50); got != 70 {
		t.Fatalf("min clamp want 70, got %d", got)
	}
	if got := normalizeTextScalePct(400); got != 225 {
		t.Fatalf("max clamp want 225, got %d", got)
	}
	if got := normalizeTextScalePct(0); got != 0 {
		t.Fatalf("auto 0 want 0, got %d", got)
	}
}

func TestUIConfigApplyLoadedTextScale(t *testing.T) {
	prevCfg := activeUIConfig
	defer func() { activeUIConfig = prevCfg }()

	applyLoadedUIConfig(uiConfig{
		ThemeID:      "omarchy",
		OpacityPct:   100,
		TextScalePct: 175,
	})
	if activeUIConfig.TextScalePct != 175 {
		t.Fatalf("expected TextScalePct=175, got %d", activeUIConfig.TextScalePct)
	}
}

func TestFormatNeuralUpdateLine(t *testing.T) {
	prevLang := activeLang
	defer func() { activeLang = prevLang }()
	activeLang = "es"

	s1 := formatNeuralUpdateLine(binols.AppUpdateInfo{NeuralUpdated: true, NeuralPackVersion: 4})
	if !strings.Contains(s1, "v4") || !strings.Contains(s1, "automáticamente") {
		t.Fatalf("unexpected updated neural line: %q", s1)
	}
	s2 := formatNeuralUpdateLine(binols.AppUpdateInfo{NeuralUpdated: false, NeuralPackVersion: 3})
	if !strings.Contains(s2, "v3") || !strings.Contains(s2, "diaria") {
		t.Fatalf("unexpected up-to-date neural line: %q", s2)
	}
}

func TestHexdumpLeadingZerosAndHexByteSearch(t *testing.T) {
	prevCfg := activeUIConfig
	defer func() { activeUIConfig = prevCfg }()

	activeUIConfig.HexNoPadZeros = false
	g := &guiAppState{viewDec: true, viewBits: 16}
	if got := g.hexFormatValue(515, 2); got != "00515" {
		t.Fatalf("16-bit padded dec want '00515', got %q", got)
	}
	if got := g.hexFormatValue(14, 2); got != "00014" {
		t.Fatalf("16-bit padded dec want '00014', got %q", got)
	}
	if got := g.hexFormatValue(7, 1); got != "007" {
		t.Fatalf("8-bit padded dec want '007', got %q", got)
	}
	activeUIConfig.HexNoPadZeros = true
	if got := g.hexFormatValue(515, 2); got != "515" {
		t.Fatalf("16-bit unpadded dec want '515', got %q", got)
	}

	// Hex byte pattern parser (Ctrl+F in Hexdump)
	if pat, ok := parseHexBytePatternSearch("FA 00 70 6E"); !ok || len(pat) != 4 || pat[0] != 0xFA || pat[3] != 0x6E {
		t.Fatalf("parseHexBytePatternSearch space-sep failed: ok=%v pat=%X", ok, pat)
	}
	if pat, ok := parseHexBytePatternSearch("hex:1D8EE0"); !ok || len(pat) != 3 || pat[0] != 0x1D {
		t.Fatalf("parseHexBytePatternSearch hex: prefix failed: ok=%v pat=%X", ok, pat)
	}
	if _, ok := parseHexBytePatternSearch("1000"); ok {
		t.Fatalf("plain decimal 1000 must not be treated as hex byte sequence")
	}

	// Auto-offset flash base detection (0x800000 -> -0x800000)
	rom := make([]byte, 0x20000)
	for i := range rom {
		rom[i] = byte((i*17 + 5) & 0xFF)
	}
	cands := []kpImportCandidate{
		{BaseAddr: 0x810000, ByteLen: 64, HasAddr: true},
		{BaseAddr: 0x812000, ByteLen: 128, HasAddr: true},
	}
	off := estimarAutoOffsetKP(cands, rom, 0)
	if off != -0x800000 {
		t.Fatalf("estimarAutoOffsetKP flash base want -0x800000, got 0x%X", off)
	}

	// Embedded manual summary must never be empty
	if txt := strings.ToLower(embeddedManualSummary()); !strings.Contains(txt, ".kp") || !strings.Contains(txt, "hidpi") {
		t.Fatalf("embedded manual summary missing core sections")
	}
}
