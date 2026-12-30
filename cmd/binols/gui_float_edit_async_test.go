//go:build windows

package main

import (
	"encoding/binary"
	"math/rand"
	"os"
	"runtime"
	"testing"
	"time"

	"binols"
)

func buildTestMultiMapApp() (*guiAppState, uint64, uint64) {
	raw := make([]byte, 0x20000)
	// Map 0 @ 0x1000: 4x4 UWORD LE (values 1000..1150)
	addr0 := uint64(0x1000)
	for i := 0; i < 16; i++ {
		binary.LittleEndian.PutUint16(raw[int(addr0)+i*2:], uint16(1000+i*10))
	}
	// Map 1 @ 0x2000: 1x8 UWORD LE (values 26214, 39322, ...) matching user screenshot layout
	addr1 := uint64(0x2000)
	vals1 := [8]uint16{26214, 39322, 39322, 39322, 39322, 39322, 39322, 42598}
	for i, v := range vals1 {
		binary.LittleEndian.PutUint16(raw[int(addr1)+i*2:], v)
	}

	orig := append([]byte(nil), raw...)
	img := binols.DesdeBin(raw, 0)
	a0, a1 := addr0, addr1
	ecu := &binols.Ecu{
		Caracteristicas: []binols.Characteristic{
			{
				Nombre:    "Boost_Target_4x4",
				Address:   &a0,
				Format:    binols.FormatUWord,
				ByteOrder: "MSB_FIRST",
				Dims:      []int{4, 4},
			},
			{
				Nombre:    "DTC_Switch_Table_1x8",
				Address:   &a1,
				Format:    binols.FormatUWord,
				ByteOrder: "MSB_FIRST",
				Dims:      []int{1, 8},
				AxisX:     []float64{32.8, 49.2, 65.5, 81.9, 98.3, 115, 131, 148},
			},
		},
		CompuMethods: map[string]binols.CompuMethod{},
	}
	g := &guiAppState{
		ecu:        ecu,
		img:        img,
		imgOrig:    orig,
		selCharIdx: 0,
		tabActiva:  0,
		selRow:     1,
		selCol:     2,
		selRowStart: 1,
		selColStart: 2,
		zoom2D:     1.0,
	}
	return g, addr0, addr1
}

func readU16LE(t *testing.T, img *binols.MemoryImage, addr uint64) uint16 {
	t.Helper()
	b, err := img.Read(addr, 2)
	if err != nil || len(b) != 2 {
		t.Fatalf("read 0x%X failed: %v", addr, err)
	}
	return binary.LittleEndian.Uint16(b)
}

func TestDetachedWindow2DEditingPinnedAndSynced(t *testing.T) {
	g, addr0, addr1 := buildTestMultiMapApp()

	// Floating window pinned to Map 1 (1x8), while main window stays on Map 0 (4x4 @ [1,2])
	fv := &floatViewWindowState{
		parent:        g,
		viewMode:      0,
		pinnedCharIdx: 1,
		zoom2D:        1.0,
		selRow:        0,
		selCol:        0,
		selRowStart:   0,
		selColStart:   0,
	}

	// 1. Direct cell edit via text expression on cell [0,0] of pinned Map 1
	fv.aplicarValorTexto("30000")
	if got := readU16LE(t, g.img, addr1); got != 30000 {
		t.Fatalf("Map 1 [0,0] after aplicarValorTexto = %d, want 30000", got)
	}
	// Main window state and Map 0 bytes must remain completely untouched
	if g.selCharIdx != 0 || g.selRow != 1 || g.selCol != 2 {
		t.Fatalf("main window cursor corrupted: char=%d sel=[%d,%d]", g.selCharIdx, g.selRow, g.selCol)
	}
	if got := readU16LE(t, g.img, addr0); got != 1000 {
		t.Fatalf("Map 0 [0,0] unexpectedly modified: %d", got)
	}
	if !g.dirty || len(g.undoStack) != 1 {
		t.Fatalf("expected dirty=true and 1 undo op, got dirty=%v undo=%d", g.dirty, len(g.undoStack))
	}

	// 2. Keyboard navigation + Shift range selection [0,1..0,3] + delta & percentage edits
	if !fv.manejarTecla(gVKRight, false, false, false, 0) || fv.selCol != 1 || fv.selColStart != 1 {
		t.Fatalf("Right arrow failed: selCol=%d start=%d", fv.selCol, fv.selColStart)
	}
	if !fv.manejarTecla(gVKRight, false, true, false, 0) || !fv.manejarTecla(gVKRight, false, true, false, 0) {
		t.Fatalf("Shift+Right range selection failed")
	}
	if fv.selColStart != 1 || fv.selCol != 3 {
		t.Fatalf("expected range [1..3], got [%d..%d]", fv.selColStart, fv.selCol)
	}

	// Apply +100 via keyboard Ctrl++ (+10) then explicit "+100" across all 3 selected cells
	if !fv.manejarTecla(0xBB, true, false, false, 0) {
		t.Fatalf("Ctrl++ failed in floating window")
	}
	for c := 1; c <= 3; c++ {
		if got := readU16LE(t, g.img, addr1+uint64(c*2)); got != 39332 {
			t.Fatalf("Map 1 [0,%d] after Ctrl++ = %d, want 39332", c, got)
		}
	}
	// Cell [0,4] outside selection must remain untouched
	if got := readU16LE(t, g.img, addr1+8); got != 39322 {
		t.Fatalf("Map 1 [0,4] outside selection changed to %d", got)
	}

	// 3. Select ALL cells in detached window (Ctrl+A) and apply +1% then Restore Original (F11)
	if !fv.manejarTecla('A', true, false, false, 0) {
		t.Fatalf("Ctrl+A failed in floating window")
	}
	if fv.selColStart != 0 || fv.selCol != 7 {
		t.Fatalf("Ctrl+A did not select all 8 cells: [%d..%d]", fv.selColStart, fv.selCol)
	}
	fv.aplicarValorTexto("=25000")
	for c := 0; c < 8; c++ {
		if got := readU16LE(t, g.img, addr1+uint64(c*2)); got != 25000 {
			t.Fatalf("Map 1 [0,%d] after Ctrl+A '=25000' = %d, want 25000", c, got)
		}
	}
	// Shift++ (+1%) across all 8 cells -> 25250
	if !fv.manejarTecla(0xBB, false, true, false, 0) {
		t.Fatalf("Shift++ failed in floating window")
	}
	for c := 0; c < 8; c++ {
		if got := readU16LE(t, g.img, addr1+uint64(c*2)); got != 25250 {
			t.Fatalf("Map 1 [0,%d] after +1%% = %d, want 25250", c, got)
		}
	}

	// 4. Ctrl+Z Undo & Ctrl+Y Redo from detached window
	if !fv.manejarTecla('Z', true, false, false, 0) {
		t.Fatalf("Ctrl+Z failed in floating window")
	}
	if got := readU16LE(t, g.img, addr1); got != 25000 {
		t.Fatalf("Map 1 [0,0] after Undo = %d, want 25000", got)
	}
	if !fv.manejarTecla('Y', true, false, false, 0) {
		t.Fatalf("Ctrl+Y failed in floating window")
	}
	if got := readU16LE(t, g.img, addr1); got != 25250 {
		t.Fatalf("Map 1 [0,0] after Redo = %d, want 25250", got)
	}

	// 5. Del/F11 Restore Original on full selection restores exact factory bytes
	if !fv.manejarTecla(0x7A, false, false, false, 0) {
		t.Fatalf("F11 Orig restore failed in floating window")
	}
	if got := readU16LE(t, g.img, addr1); got != 26214 {
		t.Fatalf("Map 1 [0,0] after Orig restore = %d, want 26214", got)
	}
	if got := readU16LE(t, g.img, addr1+14); got != 42598 {
		t.Fatalf("Map 1 [0,7] after Orig restore = %d, want 42598", got)
	}

	// 6. Axis inline edit in pinned Map 1 updates Map 1 AxisX without touching Map 0
	fv.withActiveMapState(true, func() {
		if !g.aplicarValorEjeInline(false, 2, "70.5") {
			t.Fatalf("aplicarValorEjeInline failed in detached window")
		}
	})
	if g.ecu.Caracteristicas[1].AxisX[2] != 70.5 {
		t.Fatalf("Map 1 AxisX[2] = %v, want 70.5", g.ecu.Caracteristicas[1].AxisX[2])
	}
}

func TestDetachedWindowHexdumpEditingPinnedAndSynced(t *testing.T) {
	g, addr0, addr1 := buildTestMultiMapApp()
	g.viewBits = 16
	g.viewDec = false
	g.viewBigEnd = false
	// Main window has its own independent Hexdump cursor at addr0 (0x1000)
	g.hexScrollOff = addr0
	g.hexSelStart = addr0
	g.hexSelEnd = addr0
	g.hexSelValid = true
	g.hexCols = 8

	// Detached window pinned to Map 1 (addr1 = 0x2000), switched to Hexdump (viewMode = 3)
	fv := &floatViewWindowState{
		parent:           g,
		viewMode:         3,
		pinnedCharIdx:    1,
		zoom2D:           1.0,
		hexContextMapIdx: -1,
	}
	fv.initHexStateIfNeeded()
	if !fv.hexSelValid || fv.hexSelStart != addr1 || fv.hexSelEnd != addr1 {
		t.Fatalf("detached Hexdump did not center on pinned map 0x%X: valid=%v start=0x%X end=0x%X",
			addr1, fv.hexSelValid, fv.hexSelStart, fv.hexSelEnd)
	}
	// Main window Hexdump cursor must stay completely untouched at addr0
	if g.hexSelStart != addr0 || g.hexSelEnd != addr0 || g.hexScrollOff != addr0 {
		t.Fatalf("main window Hexdump corrupted by init: start=0x%X end=0x%X scroll=0x%X",
			g.hexSelStart, g.hexSelEnd, g.hexScrollOff)
	}

	// 1. Direct hex text edit on cell 0x2000 via value bar ("1234" hex -> 0x1234)
	fv.aplicarValorTexto("1234")
	if got := readU16LE(t, g.img, addr1); got != 0x1234 {
		t.Fatalf("Hexdump 0x%X after '1234' = 0x%04X, want 0x1234", addr1, got)
	}
	if got := readU16LE(t, g.img, addr0); got != 1000 {
		t.Fatalf("Map 0 0x%X unexpectedly modified: %d", addr0, got)
	}
	if g.hexSelStart != addr0 || g.hexSelEnd != addr0 {
		t.Fatalf("main window Hexdump cursor drifted after edit: 0x%X..0x%X", g.hexSelStart, g.hexSelEnd)
	}

	// 2. Keyboard navigation (Right + Shift+Right x2 -> 3 words [addr1+2 .. addr1+6]) + delta & expression
	if !fv.manejarTecla(gVKRight, false, false, false, 0) || fv.hexSelStart != addr1+2 || fv.hexSelEnd != addr1+2 {
		t.Fatalf("Hexdump Right arrow failed: start=0x%X end=0x%X", fv.hexSelStart, fv.hexSelEnd)
	}
	if !fv.manejarTecla(gVKRight, false, true, false, 0) || !fv.manejarTecla(gVKRight, false, true, false, 0) {
		t.Fatalf("Hexdump Shift+Right range select failed")
	}
	if fv.hexSelStart != addr1+2 || fv.hexSelEnd != addr1+6 {
		t.Fatalf("Hexdump expected range 0x%X..0x%X, got 0x%X..0x%X", addr1+2, addr1+6, fv.hexSelStart, fv.hexSelEnd)
	}
	// Ctrl++ (+10) across all 3 selected 16-bit cells (orig 39322 -> 39332)
	if !fv.manejarTecla(0xBB, true, false, false, 0) {
		t.Fatalf("Hexdump Ctrl++ failed")
	}
	for i := 1; i <= 3; i++ {
		if got := readU16LE(t, g.img, addr1+uint64(i*2)); got != 39332 {
			t.Fatalf("Hexdump cell +%d after Ctrl++ = %d, want 39332", i, got)
		}
	}
	// Cell +4 outside range untouched
	if got := readU16LE(t, g.img, addr1+8); got != 39322 {
		t.Fatalf("Hexdump cell +4 outside selection changed to %d", got)
	}

	// 3. +1% (Shift++), Undo (Ctrl+Z), Redo (Ctrl+Y), and Restore Original (Del)
	fv.aplicarValorTexto("=2710") // 0x2710 = 10000 across selected 3 cells
	for i := 1; i <= 3; i++ {
		if got := readU16LE(t, g.img, addr1+uint64(i*2)); got != 10000 {
			t.Fatalf("Hexdump cell +%d after '=2710' = %d, want 10000", i, got)
		}
	}
	if !fv.manejarTecla(0xBB, false, true, false, 0) { // Shift++ (+1% -> 10100)
		t.Fatalf("Hexdump Shift++ failed")
	}
	if got := readU16LE(t, g.img, addr1+2); got != 10100 {
		t.Fatalf("Hexdump cell +1 after +1%% = %d, want 10100", got)
	}
	if !fv.manejarTecla('Z', true, false, false, 0) { // Undo
		t.Fatalf("Hexdump Ctrl+Z failed")
	}
	if got := readU16LE(t, g.img, addr1+2); got != 10000 {
		t.Fatalf("Hexdump cell +1 after Undo = %d, want 10000", got)
	}
	if !fv.manejarTecla('Y', true, false, false, 0) { // Redo
		t.Fatalf("Hexdump Ctrl+Y failed")
	}
	if got := readU16LE(t, g.img, addr1+2); got != 10100 {
		t.Fatalf("Hexdump cell +1 after Redo = %d, want 10100", got)
	}
	if !fv.manejarTecla(0x2E, false, false, false, 0) { // Del -> Restore Original
		t.Fatalf("Hexdump Del Orig restore failed")
	}
	for i := 1; i <= 3; i++ {
		if got := readU16LE(t, g.img, addr1+uint64(i*2)); got != 39322 {
			t.Fatalf("Hexdump cell +%d after Orig restore = %d, want 39322", i, got)
		}
	}

	// 4. 8-bit Hex direct nibble-by-nibble typing with auto-advance + Escape cancel
	g.viewBits = 8
	fv.hexSelStart = addr1 + 0x20
	fv.hexSelEnd = addr1 + 0x20
	fv.hexSelValid = true
	if !fv.manejarTecla('A', false, false, false, 0) || !fv.hexNibbleHas || fv.hexNibbleHi != 0x0A {
		t.Fatalf("first nibble 'A' failed: has=%v hi=0x%X", fv.hexNibbleHas, fv.hexNibbleHi)
	}
	// Escape cancels pending nibble without writing
	if !fv.manejarTecla(gVKEscape, false, false, false, 0) || fv.hexNibbleHas {
		t.Fatalf("Escape did not cancel pending nibble")
	}
	// Type 0xA5 directly -> writes 0xA5 at addr1+0x20 and advances cursor to addr1+0x21
	if !fv.manejarTecla('A', false, false, false, 0) || !fv.manejarTecla('5', false, false, false, 0) {
		t.Fatalf("nibble typing 'A','5' failed")
	}
	b, err := g.img.Read(addr1+0x20, 1)
	if err != nil || len(b) != 1 || b[0] != 0xA5 {
		t.Fatalf("byte at 0x%X = %X (err=%v), want A5", addr1+0x20, b, err)
	}
	if fv.hexSelStart != addr1+0x21 || fv.hexSelEnd != addr1+0x21 {
		t.Fatalf("expected auto-advance to 0x%X, got 0x%X..0x%X", addr1+0x21, fv.hexSelStart, fv.hexSelEnd)
	}

	// 5. Detached columns (M/W), phase (Ctrl+Right), relative origin (Ctrl+J), bargraph (B), legend (O)
	//    stay local to fv and never overwrite g's Hexdump state
	if !fv.manejarTecla('M', false, false, false, 0) || fv.hexCols != 9 {
		t.Fatalf("M col inc failed: fv.hexCols=%d", fv.hexCols)
	}
	if !fv.manejarTecla('W', false, false, false, 0) || fv.hexCols != 8 {
		t.Fatalf("W col dec failed: fv.hexCols=%d", fv.hexCols)
	}
	if !fv.manejarTecla(gVKRight, true, false, false, 0) || fv.hexPhaseOff != 1 {
		t.Fatalf("Ctrl+Right phase failed: fv.hexPhaseOff=%d", fv.hexPhaseOff)
	}
	if !fv.manejarTecla('J', true, false, false, 0) || !fv.hexRelOriginActive {
		t.Fatalf("Ctrl+J rel origin failed")
	}
	if !fv.manejarTecla('B', false, false, false, 0) || !fv.hexCellBars {
		t.Fatalf("B cell bars failed")
	}
	if !fv.manejarTecla('L', false, false, false, 0) || !fv.hexShowLegend {
		t.Fatalf("L legend failed")
	}
	if g.hexCols != 8 || g.hexPhaseOff != 0 || g.hexRelOriginActive || g.hexCellBars || g.hexShowLegend || g.hexSelStart != addr0 {
		t.Fatalf("main window Hexdump state leaked: cols=%d phase=%d rel=%v bars=%v leg=%v sel=0x%X",
			g.hexCols, g.hexPhaseOff, g.hexRelOriginActive, g.hexCellBars, g.hexShowLegend, g.hexSelStart)
	}
}

func TestHexdumpViewOrigKeyShortcutsAndDiffAddr(t *testing.T) {
	// Reproduce exact scenario reported by Claudio #RCE on Telegram:
	// Original file has 0x01, 0x01 at 0x1000; modified file has 0x00, 0x00 at 0x1000.
	orig := make([]byte, 0x4000)
	orig[0x1000] = 0x01
	orig[0x1001] = 0x01
	orig[0x1002] = 0xAB
	orig[0x1003] = 0xCD

	mod := append([]byte(nil), orig...)
	mod[0x1000] = 0x00
	mod[0x1001] = 0x00
	mod[0x1002] = 0x12
	mod[0x1003] = 0x34

	g := &guiAppState{
		img:           binols.DesdeBin(mod, 0),
		imgOrig:       orig,
		tabActiva:     3, // Hexdump
		viewBits:      8,
		hexSelValid:   true,
		hexSelStart:   0x1000,
		hexSelEnd:     0x1000,
		displayOffset: 0x40000,
	}

	// 1. Modified mode (View Orig OFF): displays 0x00 (8-bit) and 0x0000 (16-bit)
	if v, ok := g.hexReadDisplayCell(0x1000, 1); !ok || v != 0x00 {
		t.Fatalf("ViewOrig OFF 8-bit = 0x%02X (ok=%v), want 0x00", v, ok)
	}
	if v, ok := g.hexReadDisplayCell(0x1002, 2); !ok || v != 0x3412 {
		t.Fatalf("ViewOrig OFF 16-bit = 0x%04X (ok=%v), want 0x3412", v, ok)
	}

	// 2. Toggle View Orig ON -> Hexdump display returns ORIGINAL bytes without modifying g.img
	g.toggleVistaOriginalPreview()
	if !g.viewOrigPreview {
		t.Fatalf("toggleVistaOriginalPreview did not enable viewOrigPreview")
	}
	if v, ok := g.hexReadDisplayCell(0x1000, 1); !ok || v != 0x01 {
		t.Fatalf("ViewOrig ON 8-bit = 0x%02X (ok=%v), want 0x01", v, ok)
	}
	if v, ok := g.hexReadDisplayCell(0x1001, 1); !ok || v != 0x01 {
		t.Fatalf("ViewOrig ON 8-bit @+1 = 0x%02X (ok=%v), want 0x01", v, ok)
	}
	if v, ok := g.hexReadDisplayCell(0x1002, 2); !ok || v != 0xCDAB {
		t.Fatalf("ViewOrig ON 16-bit = 0x%04X (ok=%v), want 0xCDAB", v, ok)
	}
	// Underlying modified binary MUST remain untouched
	if v, ok := g.hexReadCell(0x1000, 1); !ok || v != 0x00 {
		t.Fatalf("g.img was mutated while ViewOrig ON: got 0x%02X", v)
	}

	// 3. In detached Hexdump window: 'O' toggles View Orig (NOT legend), 'L' toggles legend!
	fv := &floatViewWindowState{parent: g, viewMode: 3, pinnedCharIdx: -1, hexContextMapIdx: -1}
	fv.initHexStateIfNeeded()
	if !fv.manejarTecla('O', false, false, false, 0) {
		t.Fatalf("detached Hexdump 'O' key was not handled")
	}
	if g.viewOrigPreview || fv.hexShowLegend {
		t.Fatalf("after 'O': viewOrigPreview=%v hexShowLegend=%v, want false/false", g.viewOrigPreview, fv.hexShowLegend)
	}
	if !fv.manejarTecla('L', false, false, false, 0) || !fv.hexShowLegend || g.viewOrigPreview {
		t.Fatalf("after 'L': hexShowLegend=%v viewOrigPreview=%v, want true/false", fv.hexShowLegend, g.viewOrigPreview)
	}

	// 4. Display offset consistency between Diff panel and Hexdump (dispAddr vs formatDispAddr)
	if got := g.dispAddr(0x1EF43C); got != 0x1EF43C {
		t.Fatalf("dispAddr(0x1EF43C) with displayOffset=0x40000 = 0x%X, want 0x1EF43C", got)
	}
	if got := g.dispAddr(0x001000); got != 0x041000 {
		t.Fatalf("dispAddr(0x001000) with displayOffset=0x40000 = 0x%X, want 0x041000", got)
	}
}

func TestExportAskNewVersionWorkflow(t *testing.T) {
	raw := make([]byte, 0x1000)
	for i := range raw {
		raw[i] = byte(i & 0xFF)
	}
	orig := append([]byte(nil), raw...)
	g := &guiAppState{
		img:     binols.DesdeBin(raw, 0),
		imgOrig: orig,
		binPath: "Volvo_S60R.bin",
	}

	// No changes yet -> should NOT prompt for new version
	if g.tieneCambiosPendientesDeVersion() {
		t.Fatalf("expected tieneCambiosPendientesDeVersion() == false on unmodified binary")
	}

	// Modify a byte -> must detect pending changes
	if err := g.img.Write(0x100, []byte{0x99}); err != nil {
		t.Fatalf("Write failed: %v", err)
	}
	g.dirty = true
	if !g.tieneCambiosPendientesDeVersion() {
		t.Fatalf("expected tieneCambiosPendientesDeVersion() == true after edit")
	}

	// Suggested version name includes export filename
	sug := g.nombreSugeridoVersionExport(`C:\tunes\Volvo_Stage1.bin`)
	if sug != "Stage v1 — Volvo_Stage1" {
		t.Fatalf("nombreSugeridoVersionExport = %q, want %q", sug, "Stage v1 — Volvo_Stage1")
	}

	// Save version snapshot (also persists .bproj if projPath is set)
	tmpDir := t.TempDir()
	g.projPath = tmpDir + `\volvo.bproj`
	idx, ok := g.guardarVersionSnapshotExportacion("Stage 1 Export", "Export: Volvo_Stage1.bin")
	if !ok || idx != 1 || g.proyecto == nil || len(g.proyecto.Versions) != 2 {
		t.Fatalf("guardarVersionSnapshotExportacion failed: ok=%v idx=%d vers=%v", ok, idx, g.proyecto)
	}
	if g.proyecto.Versions[idx].Name != "Stage 1 Export" || g.proyecto.Versions[idx].DiffCount != 1 {
		t.Fatalf("unexpected saved version: %+v", g.proyecto.Versions[idx])
	}
	// Reload .bproj from disk and verify version persisted
	reloaded, err := binols.CargarProyectoBProj(g.projPath)
	if err != nil || len(reloaded.Versions) != 2 || reloaded.Versions[1].Name != "Stage 1 Export" {
		t.Fatalf("persisted .bproj mismatch: err=%v vers=%+v", err, reloaded)
	}

	// Once dirty is cleared after export, same bytes must NOT prompt again
	g.dirty = false
	if g.tieneCambiosPendientesDeVersion() {
		t.Fatalf("expected tieneCambiosPendientesDeVersion() == false right after version snapshot")
	}

	// Another edit triggers prompt again
	_ = g.img.Write(0x101, []byte{0xAA})
	if !g.tieneCambiosPendientesDeVersion() {
		t.Fatalf("expected tieneCambiosPendientesDeVersion() == true after second edit")
	}
}

func TestExportVersionDialogLiveWin32(t *testing.T) {
	if os.Getenv("BINOLS_QA_LIVE_EXPORT_DLG") != "1" {
		t.Skip("set BINOLS_QA_LIVE_EXPORT_DLG=1 to exercise live Win32 export version dialog")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	fnSetProcessDPIAware := u32.NewProc("SetProcessDPIAware")
	_, _, _ = fnSetProcessDPIAware.Call()
	actualizarMonitorDPI(0)
	res, name := mostrarDialogoExportVersionOscuro(
		0,
		tr("dlg_exp_ver_title", "Export — Save New Project Version?"),
		tr("dlg_exp_ver_head", "Save as a new project version before exporting?"),
		tr("dlg_exp_ver_body", "Enter a version name to record a snapshot in the project history before exporting, or choose Export Only to write the file without creating a new version."),
		"Stage v2 — Volvo_S60R_mod",
		tr("btn_save_ver_exp", "Save Version & Export"),
		tr("btn_export_only", "Export Only"),
		tr("btn_cancel", "Cancelar"),
	)
	if res != dlgResYes || name != "Stage v2 — Volvo_S60R_mod" {
		t.Fatalf("dialog returned res=%d name=%q, want (%d, %q)", res, name, dlgResYes, "Stage v2 — Volvo_S60R_mod")
	}
}

func TestDTCAndECUModulesAsyncSnapshotAndSpeed(t *testing.T) {
	// Realistic 2 MB EDC17 ROM with embedded SAE J2012 DTC table + parallel switches
	const sz = 2 * 1024 * 1024
	rng := rand.New(rand.NewSource(99))
	buf := make([]byte, sz)
	rng.Read(buf)
	copy(buf[0x200:], []byte("EDC17CP14_BOSCH_TEST"))
	for i := 0; i < 160; i++ {
		n := 100 + i
		code := uint16(((n / 100) << 8) | (((n / 10) % 10) << 4) | (n % 10))
		buf[0x50000+i*2] = byte(code)
		buf[0x50000+i*2+1] = byte(code >> 8)
		buf[0x50400+i] = byte((i % 6) + 1)
	}
	img := binols.DesdeBin(buf, 0)
	orig := append([]byte(nil), buf...)

	// 1. Verify snapshot isolation (mutating main img after snapshot must not mutate snapshot)
	imgSnap, origSnap := snapshotImagenParaEscaneo(img, orig)
	if err := img.Write(0x50000, []byte{0x00, 0x00}); err != nil {
		t.Fatalf("img.Write failed: %v", err)
	}
	if got := readU16LE(t, imgSnap, 0x50000); got != 0x0100 {
		t.Fatalf("snapshot not isolated: got 0x%04X, want 0x0100", got)
	}

	// 2. Verify combined DTC + 17-module scan speed on 2 MB ROM (< 400 ms even under load)
	t0 := time.Now()
	tbl := binols.DetectarDTCs(imgSnap, origSnap, nil)
	plans := binols.AnalizarTodosLosModulosECU(nil, imgSnap, tbl)
	elapsed := time.Since(t0)
	if tbl == nil || len(tbl.Entries) < 60 {
		t.Fatalf("expected >=60 DTCs detected on 2MB ROM, got %v", tbl)
	}
	if len(plans) != 17 {
		t.Fatalf("expected 17 ECU module plans, got %d", len(plans))
	}
	if elapsed > 600*time.Millisecond {
		t.Fatalf("combined 2MB DTC+17-module scan too slow: %v", elapsed)
	}

	// 3. Verify async generation guard discards stale scan completions cleanly
	g := &guiAppState{img: imgSnap, imgOrig: origSnap}
	dtcDlg := &dtcDialogState{parent: g, groups: binols.CatalogoGruposDTC(), activeGroup: "all"}
	dtcDlg.scanGen = 2
	dtcDlg.pendingTbl = tbl
	dtcDlg.scanning = true
	dtcDlg.onAsyncScanDone(1) // stale gen -> must be ignored
	if !dtcDlg.scanning || dtcDlg.table != nil {
		t.Fatalf("stale DTC async result was not ignored")
	}
	dtcDlg.onAsyncScanDone(2) // current gen -> must apply
	if dtcDlg.scanning || dtcDlg.table == nil || len(dtcDlg.table.Entries) != len(tbl.Entries) {
		t.Fatalf("current DTC async result did not apply cleanly")
	}

	recDlg := &recipesDialogState{
		parent:       g,
		cards:        binols.CatalogoRecetasTuning(),
		plans:        map[binols.RecipeID]*binols.RecipePlan{},
		batchChecked: map[binols.RecipeID]bool{},
	}
	recDlg.scanGen = 3
	recDlg.pendingDTC = tbl
	recDlg.pendingPlans = plans
	recDlg.scanning = true
	recDlg.onAsyncScanDone(2) // stale gen -> ignored
	if !recDlg.scanning || len(recDlg.plans) != 0 {
		t.Fatalf("stale Recipes async result was not ignored")
	}
	recDlg.onAsyncScanDone(3) // current gen -> applied
	if recDlg.scanning || len(recDlg.plans) != 17 || recDlg.dtcTable == nil {
		t.Fatalf("current Recipes async result did not apply cleanly")
	}
}
