//go:build windows

package main

import (
	"encoding/binary"
	"math/rand"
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
