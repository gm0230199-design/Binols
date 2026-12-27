//go:build windows

package main

import (
	"encoding/binary"
	"testing"

	"binols"
)

func makeTestApp4C(size int) *guiAppState {
	buf := make([]byte, size)
	for i := range buf {
		buf[i] = byte(i & 0xFF)
	}
	// Puntero 16-bit LoHi en 0x0010 -> 0x0240
	binary.LittleEndian.PutUint16(buf[0x0010:0x0012], 0x0240)
	// Puntero 32-bit HiLo en 0x0020 -> 0x00000300
	binary.BigEndian.PutUint32(buf[0x0020:0x0024], 0x00000300)

	addrMap := uint64(0x0200)
	ecu := &binols.Ecu{
		Caracteristicas: []binols.Characteristic{
			{
				Nombre:    "MAP_TEST_4C",
				Address:   &addrMap,
				Format:    binols.FormatUByte,
				ByteOrder: "MSB_FIRST",
				Dims:      []int{4, 4},
			},
		},
	}
	return &guiAppState{
		img:        &binols.MemoryImage{Segmentos: []binols.Segmento{{Inicio: 0, Bytes: append([]byte(nil), buf...)}}},
		imgOrig:    append([]byte(nil), buf...),
		ecu:        ecu,
		selCharIdx: 0,
		tabActiva:  3,
		viewBits:   16,
	}
}

func TestEtapa4C_HexdumpProOriginPointerJumpBarsAndLegend(t *testing.T) {
	g := makeTestApp4C(2048)

	// 1) Origen relativo Ctrl+J
	g.hexSelStart, g.hexSelEnd, g.hexSelValid = 0x0100, 0x0100, true
	g.hexToggleRelOrigin()
	if !g.hexRelOriginActive || g.hexRelOrigin != 0x0100 {
		t.Fatalf("relative origin not activated")
	}
	if got := g.hexFormatRowAddr(0x0120); got != "+0x000020" {
		t.Fatalf("expected +0x000020, got %s", got)
	}
	if got := g.hexFormatRowAddr(0x00E0); got != "-0x000020" {
		t.Fatalf("expected -0x000020, got %s", got)
	}
	g.hexToggleRelOrigin()
	if g.hexRelOriginActive {
		t.Fatalf("expected relative origin OFF on second toggle at same address")
	}

	// 2) Salto a puntero 16-bit LoHi (J) y vuelta (Alt+Left)
	g.viewBits = 16
	g.viewBigEnd = false
	g.hexSelStart, g.hexSelEnd, g.hexSelValid = 0x0010, 0x0010, true
	if !g.hexJumpPointerUnderCursor() {
		t.Fatalf("expected 16-bit pointer jump to succeed")
	}
	if g.hexSelEnd != 0x0240 {
		t.Fatalf("expected jump to 0x0240, got 0x%X", g.hexSelEnd)
	}
	if !g.hexJumpBack() || g.hexSelEnd != 0x0010 {
		t.Fatalf("expected jump back to 0x0010, got 0x%X", g.hexSelEnd)
	}

	// 3) Salto a puntero 32-bit HiLo
	g.viewBits = 32
	g.viewBigEnd = true
	g.hexSelStart, g.hexSelEnd, g.hexSelValid = 0x0020, 0x0020, true
	if !g.hexJumpPointerUnderCursor() || g.hexSelEnd != 0x0300 {
		t.Fatalf("expected 32-bit BE jump to 0x0300, got 0x%X", g.hexSelEnd)
	}

	// 4) Bargraph por celda (B) y Leyenda 8 categorías (O)
	g.hexToggleCellBars()
	g.hexToggleLegend()
	if !g.hexCellBars || !g.hexShowLegend {
		t.Fatalf("expected cell bars and legend ON")
	}
}

func TestEtapa4C_BookmarksAndRelativeGoto(t *testing.T) {
	g := makeTestApp4C(2048)

	// Parseo absoluto, relativo y EOF
	aAbs, err := parsearDireccionGoto("0x0204", 0x0100, 0, 2048)
	if err != nil || aAbs != 0x0204 {
		t.Fatalf("absolute goto failed: 0x%X, %v", aAbs, err)
	}
	aPlus, err := parsearDireccionGoto("+0x50", 0x0100, 0, 2048)
	if err != nil || aPlus != 0x0150 {
		t.Fatalf("+offset goto failed: 0x%X, %v", aPlus, err)
	}
	aMinus, err := parsearDireccionGoto("-0x20", 0x0100, 0, 2048)
	if err != nil || aMinus != 0x00E0 {
		t.Fatalf("-offset goto failed: 0x%X, %v", aMinus, err)
	}
	aEOF, err := parsearDireccionGoto("EOF", 0x0100, 0, 2048)
	if err != nil || aEOF != 2047 {
		t.Fatalf("EOF goto failed: %d, %v", aEOF, err)
	}

	// Bookmarks ordenados + navegación F5 / Shift+F5 + sincronización proyecto
	g.asegurarProyectoInicializado()
	g.agregarOActualizarBookmark(0x0300, "Second", "Note 2")
	g.agregarOActualizarBookmark(0x0120, "First", "Note 1")
	if len(g.bookmarks) != 2 || g.bookmarks[0].Addr != 0x0120 || len(g.proyecto.Bookmarks) != 2 {
		t.Fatalf("bookmarks ordering/sync failed: %+v", g.bookmarks)
	}

	g.irADireccionGUI(0x0000)
	if !g.saltarBookmarkGUI(1) {
		t.Fatalf("next bookmark failed")
	}
	if cur, _ := g.direccionCursorActual(); cur != 0x0120 {
		t.Fatalf("expected cursor at 0x0120, got 0x%X", cur)
	}
	if !g.saltarBookmarkGUI(1) {
		t.Fatalf("second next bookmark failed")
	}
	if cur, _ := g.direccionCursorActual(); cur != 0x0300 {
		t.Fatalf("expected cursor at 0x0300, got 0x%X", cur)
	}
	if !g.saltarBookmarkGUI(-1) {
		t.Fatalf("prev bookmark failed")
	}
	if cur, _ := g.direccionCursorActual(); cur != 0x0120 {
		t.Fatalf("expected cursor back at 0x0120, got 0x%X", cur)
	}
}

func TestEtapa4C_SmartImportTransferAndAtomicUndo(t *testing.T) {
	g := makeTestApp4C(2048)
	cand := append([]byte(nil), g.img.ABin()...)
	for i := 0; i < 16; i++ {
		cand[0x0200+i] = 0xAA
	}
	an := binols.AnalizarSimilitudBinarios(g.img.ABin(), cand, 0)
	mapsC, bytesC, _ := g.ejecutarTransferenciaSmartImport("stage1.bin", cand, an, true)
	if mapsC != 1 || bytesC != 16 {
		t.Fatalf("expected 1 map / 16 bytes copied, got %d / %d", mapsC, bytesC)
	}
	b, _ := g.img.Read(0x0200, 1)
	if b[0] != 0xAA {
		t.Fatalf("expected 0xAA after transfer, got 0x%02X", b[0])
	}
	// Undo atómico en un solo paso
	g.deshacer()
	b2, _ := g.img.Read(0x0200, 1)
	if b2[0] != g.imgOrig[0x0200] {
		t.Fatalf("expected Undo to restore 0x%02X, got 0x%02X", g.imgOrig[0x0200], b2[0])
	}

	// Project properties metadata
	if !g.guardarMetadatosProyecto(binols.ProyectoMetadata{Vehicle: "Audi S3", HWNumber: "0261207956"}) {
		t.Fatalf("guardarMetadatosProyecto failed")
	}
	if g.proyecto == nil || g.proyecto.Metadata.Vehicle != "Audi S3" {
		t.Fatalf("metadata not persisted in g.proyecto")
	}
}

func TestEtapa4C_TriViewScrollbarsAndTabExit(t *testing.T) {
	g := makeTestApp4C(4096)
	g.tabActiva = 2
	g.triViewActive = true
	g.gridTotalR, g.gridRows = 16, 10
	g.gridTotalC, g.gridCols = 16, 8
	g.hSBTotal, g.hSBVis = 16, 8
	g.vSBTotal, g.vSBVis = 16, 10

	// Scroll horizontal en Tri-View debe mover gridColOff incluso cuando tabActiva != 0
	g.aplicarPosScrollbarHorizontal(5)
	if g.gridColOff != 5 {
		t.Fatalf("expected gridColOff=5 in Tri-View, got %d", g.gridColOff)
	}

	// Scroll vertical Tabla 2D en Tri-View (triVSBTarget=1)
	g.triVSBTarget = 1
	g.aplicarPosScrollbarVertical(4)
	if g.gridRowOff != 4 {
		t.Fatalf("expected gridRowOff=4 in Tri-View, got %d", g.gridRowOff)
	}

	// Scroll vertical Hexdump en Tri-View (triVSBTarget=2)
	g.triVSBTarget = 2
	g.vSBTotal, g.vSBVis = 256, 16
	g.aplicarPosScrollbarVertical(10)
	if g.hexScrollOff == 0 {
		t.Fatalf("expected hexScrollOff > 0 for Hexdump scrollbar in Tri-View")
	}

	// Cambiar explícitamente de pestaña sale de Tri-View y limpia inlineCellActive
	g.inlineCellActive = true
	g.seleccionarTab(1)
	if g.triViewActive || g.inlineCellActive {
		t.Fatalf("expected seleccionarTab to exit Tri-View and cancel inline edit")
	}
}

