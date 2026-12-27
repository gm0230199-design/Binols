//go:build windows

package main

import (
	"encoding/binary"
	"math"
	"testing"

	"binols"
)

func makeTestGUIApp() *guiAppState {
	raw := make([]byte, 512)
	// NMAX @ 0x20 (UWORD LE): raw=27200 -> 6800 RPM (factor=0.25)
	binary.LittleEndian.PutUint16(raw[0x20:0x22], 27200)
	// LDRXN @ 0x40 (1x16 UWORD LE): all raw=1000
	for i := 0; i < 16; i++ {
		binary.LittleEndian.PutUint16(raw[0x40+i*2:0x42+i*2], 1000)
	}
	// MAP2D @ 0x100 (4x4 UBYTE): values 10..25
	for i := 0; i < 16; i++ {
		raw[0x100+i] = byte(10 + i)
	}

	addrNmax := uint64(0x20)
	addrLdrxn := uint64(0x40)
	addrMap2d := uint64(0x100)
	ecu := &binols.Ecu{
		Nombre: "TestME75",
		CompuMethods: map[string]binols.CompuMethod{
			"CM_RPM": {
				Nombre:         "CM_RPM",
				ConversionType: "LINEAR",
				Format:         "%6.0",
				Unit:           "rpm",
				TieneLinear:    true,
				CoeffsLinear:   [2]float64{0.25, 0},
			},
			"CM_LOAD": {
				Nombre:         "CM_LOAD",
				ConversionType: "LINEAR",
				Format:         "%5.2",
				Unit:           "%",
				TieneLinear:    true,
				CoeffsLinear:   [2]float64{0.0234375, 0},
			},
		},
		Caracteristicas: []binols.Characteristic{
			{Nombre: "NMAX", Address: &addrNmax, Format: binols.FormatUWord, ByteOrder: "MSB_FIRST", Dims: []int{1, 1}, Conversion: "CM_RPM", Unit: "rpm"},
			{Nombre: "LDRXN", Address: &addrLdrxn, Format: binols.FormatUWord, ByteOrder: "MSB_FIRST", Dims: []int{1, 16}, Conversion: "CM_LOAD", Unit: "%"},
			{Nombre: "MAP2D", Address: &addrMap2d, Format: binols.FormatUByte, ByteOrder: "MSB_FIRST", Dims: []int{4, 4}},
		},
	}

	return &guiAppState{
		ecu:       ecu,
		img:       binols.DesdeBin(append([]byte(nil), raw...), 0),
		imgOrig:   append([]byte(nil), raw...),
		viewBits:  8,
		filtradas: []int{0, 1, 2},
	}
}

func TestPhysEditingAndPerMapDecimals(t *testing.T) {
	g := makeTestGUIApp()
	g.selCharIdx = 0 // NMAX
	g.tabActiva = 0
	g.viewPhys = true

	// Editar 7000 RPM directamente en modo Phys -> debe escribir raw 28000 (0x6D60 LE)
	g.aplicarValorEditadoTexto("7000")
	b, _ := g.img.Read(0x20, 2)
	gotRaw := binary.LittleEndian.Uint16(b)
	if gotRaw != 28000 {
		t.Fatalf("Phys edit '7000' -> raw=%d, want 28000", gotRaw)
	}

	// Incremento físico "+200" -> 7200 RPM -> raw 28800
	g.aplicarValorEditadoTexto("+200")
	b, _ = g.img.Read(0x20, 2)
	gotRaw = binary.LittleEndian.Uint16(b)
	if gotRaw != 28800 {
		t.Fatalf("Phys edit '+200' -> raw=%d, want 28800", gotRaw)
	}

	// Deshacer 2 veces vuelve a 27200
	g.deshacer()
	g.deshacer()
	b, _ = g.img.Read(0x20, 2)
	if binary.LittleEndian.Uint16(b) != 27200 {
		t.Fatalf("Undo failed, got %d want 27200", binary.LittleEndian.Uint16(b))
	}
}

func TestProgressiveRamp1DAnd2D(t *testing.T) {
	g := makeTestGUIApp()
	g.selCharIdx = 1 // LDRXN (1x16, all 1000)
	g.tabActiva = 0
	g.selRowStart, g.selColStart = 0, 0
	g.selRow, g.selCol = 0, 15

	g.aplicarValorEditadoTexto("0%..+10%")
	b0, _ := g.img.Read(0x40, 2)
	bMid, _ := g.img.Read(0x40+7*2, 2)
	bEnd, _ := g.img.Read(0x40+15*2, 2)
	v0 := binary.LittleEndian.Uint16(b0)
	vMid := binary.LittleEndian.Uint16(bMid)
	vEnd := binary.LittleEndian.Uint16(bEnd)
	if v0 != 1000 || vEnd != 1100 || vMid <= v0 || vMid >= vEnd {
		t.Fatalf("1D ramp 0%%..+10%% unexpected: v0=%d vMid=%d vEnd=%d", v0, vMid, vEnd)
	}

	// Undo atómico revierte las 16 celdas de una sola vez
	g.deshacer()
	bEndAfter, _ := g.img.Read(0x40+15*2, 2)
	if binary.LittleEndian.Uint16(bEndAfter) != 1000 {
		t.Fatalf("atomic Undo of ramp failed: got %d want 1000", binary.LittleEndian.Uint16(bEndAfter))
	}

	// Rampa 2D "=100..200:2d" en MAP2D (4x4)
	g.selCharIdx = 2
	g.selRowStart, g.selColStart = 0, 0
	g.selRow, g.selCol = 3, 3
	g.aplicarValorEditadoTexto("=100..200:2d")
	tl, _ := g.img.Read(0x100, 1)
	br, _ := g.img.Read(0x10F, 1)
	if tl[0] != 100 || br[0] != 200 {
		t.Fatalf("2D ramp =100..200:2d got tl=%d br=%d", tl[0], br[0])
	}
}

func TestPersistentTransposedAndRevertFullMap(t *testing.T) {
	g := makeTestGUIApp()
	g.selCharIdx = 2 // MAP2D (4x4)
	g.tabActiva = 0
	g.ecu.Caracteristicas[2].Transposed = true
	g.viewTranspose = true

	// En transpuesta, celda visual (row=1, col=2) apunta a modelo (row=2, col=1) => offset 0x100 + 2*4 + 1 = 0x109
	addr, _, ok := g.offsetCeldaEn(1, 2)
	if !ok || addr != 0x109 {
		t.Fatalf("transposed offsetCeldaEn(1,2)=0x%X (ok=%v), want 0x109", addr, ok)
	}

	// Modificar varias celdas de MAP2D + un byte externo en 0x150
	_ = g.img.Write(0x100, []byte{99, 98, 97, 96})
	_ = g.img.Write(0x150, []byte{0xEE})

	g.restaurarMapaCompletoOriginal()
	m0, _ := g.img.Read(0x100, 4)
	ext, _ := g.img.Read(0x150, 1)
	if m0[0] != 10 || m0[3] != 13 {
		t.Fatalf("restaurarMapaCompletoOriginal failed: got %v", m0)
	}
	if ext[0] != 0xEE {
		t.Fatalf("external byte outside map was touched: got 0x%02X", ext[0])
	}
}

func TestHexdumpDynamicColsPhaseAndDiffJumpF3(t *testing.T) {
	g := makeTestGUIApp()
	g.tabActiva = 3
	g.viewBits = 16 // step = 2 bytes

	// Default 16/2 = 8 cols (16 B/row)
	if c := g.hexColsPerRow(2); c != 8 {
		t.Fatalf("default 16-bit cols=%d, want 8", c)
	}
	g.hexAdjustCols(4) // 8 + 4 = 12 cols (24 B/row)
	if c := g.hexColsPerRow(2); c != 12 || g.hexRowBytes(2) != 24 {
		t.Fatalf("after +4 cols=%d rowBytes=%d, want 12/24", c, g.hexRowBytes(2))
	}
	g.hexShiftPhase(2)
	if g.hexPhaseOff != 2 || g.hexTopAddr() != 2 {
		t.Fatalf("phase=%d top=0x%X, want 2/0x2", g.hexPhaseOff, g.hexTopAddr())
	}

	// Crear 2 bloques modificados: NMAX @ 0x20 y MAP2D @ 0x104..0x105
	_ = g.img.Write(0x20, []byte{0x60, 0x6D})
	_ = g.img.Write(0x104, []byte{0xAA, 0xBB})
	g.hexSelStart, g.hexSelEnd, g.hexSelValid = 0, 0, true

	// F3 -> salta al bloque 1 (0x20, NMAX)
	if !g.saltarSiguienteBloqueDiff(1) {
		t.Fatal("F3 jump 1 failed")
	}
	if g.hexSelStart != 0x20 || g.selCharIdx != 0 {
		t.Fatalf("F3 jump 1: hexSelStart=0x%X selCharIdx=%d, want 0x20 / 0", g.hexSelStart, g.selCharIdx)
	}
	// F3 -> salta al bloque 2 (0x104, MAP2D)
	if !g.saltarSiguienteBloqueDiff(1) {
		t.Fatal("F3 jump 2 failed")
	}
	if g.hexSelStart != 0x104 || g.selCharIdx != 2 {
		t.Fatalf("F3 jump 2: hexSelStart=0x%X selCharIdx=%d, want 0x104 / 2", g.hexSelStart, g.selCharIdx)
	}
	// Shift+F3 -> vuelve al bloque 1 (0x20, NMAX)
	if !g.saltarSiguienteBloqueDiff(-1) {
		t.Fatal("Shift+F3 jump back failed")
	}
	if g.hexSelStart != 0x20 || g.selCharIdx != 0 {
		t.Fatalf("Shift+F3 jump back: hexSelStart=0x%X selCharIdx=%d, want 0x20 / 0", g.hexSelStart, g.selCharIdx)
	}
	_ = math.Abs(0)
}

func TestContextMenuHasDetectMapsAndSwitchBin2D(t *testing.T) {
	hasID := func(items []darkMenuItem, id uintptr) bool {
		for _, it := range items {
			if !it.isSep && it.id == id {
				return true
			}
		}
		return false
	}

	g := makeTestGUIApp()
	g.selCharIdx = 0

	// Tabla 2D
	g.tabActiva = 0
	g.viewBin2D = false
	if items := g.construirMenuContextualCanvas(); !hasID(items, idMenuDetectarMapas) {
		t.Fatal("Tabla 2D context menu missing idMenuDetectarMapas")
	}

	// Gráfica 2D (mapa único) -> debe tener Detectar mapas potenciales + Cambiar a 2D Bin
	g.tabActiva = 1
	g.viewBin2D = false
	items2D := g.construirMenuContextualCanvas()
	if !hasID(items2D, idMenuDetectarMapas) {
		t.Fatal("Gráfica 2D (single-map) context menu missing idMenuDetectarMapas")
	}
	if !hasID(items2D, idMenuBin2D) {
		t.Fatal("Gráfica 2D (single-map) context menu missing idMenuBin2D")
	}

	// Gráfica 2D (modo 2D Bin) -> debe tener Snap + Detectar mapas potenciales
	g.viewBin2D = true
	itemsBin2D := g.construirMenuContextualCanvas()
	if !hasID(itemsBin2D, idMenuDetectarMapas) || !hasID(itemsBin2D, idMenuSnapMap) {
		t.Fatal("2D Bin context menu missing idMenuDetectarMapas or idMenuSnapMap")
	}

	// Hexdump -> debe tener Detectar mapas potenciales
	g.tabActiva = 3
	g.viewBin2D = false
	if items := g.construirMenuContextualCanvas(); !hasID(items, idMenuDetectarMapas) {
		t.Fatal("Hexdump context menu missing idMenuDetectarMapas")
	}
}

func TestHexdumpVerticalMinimapNavigation(t *testing.T) {
	raw := make([]byte, 4096)
	g := &guiAppState{
		img:         binols.DesdeBin(raw, 0),
		viewBits:    8,
		tabActiva:   3,
		hexViewRows: 16,
		hexMiniRect: gRect{Left: 765, Top: 33, Right: 779, Bottom: 433},
	}

	// Clic arriba -> offset 0
	if !g.hexSaltarPorMinimapa(33) || g.hexScrollOff != 0 {
		t.Fatalf("top click: hexScrollOff=%d, want 0", g.hexScrollOff)
	}

	// Clic en la mitad -> centrado y alineado a 16 B/fila
	if !g.hexSaltarPorMinimapa(233) {
		t.Fatal("mid click failed")
	}
	if g.hexScrollOff%16 != 0 {
		t.Fatalf("mid click offset 0x%X not aligned to 16", g.hexScrollOff)
	}
	if g.hexScrollOff < 1800 || g.hexScrollOff > 2048 {
		t.Fatalf("mid click offset=%d outside expected middle range [1800..2048]", g.hexScrollOff)
	}

	// Clic abajo (y pasado el borde inferior) -> clamped al máximo offset (4096 - 16*16 = 3840)
	if !g.hexSaltarPorMinimapa(500) || g.hexScrollOff != 3840 {
		t.Fatalf("bottom click: hexScrollOff=%d, want 3840", g.hexScrollOff)
	}

	// Clic encima del borde superior -> clamped a 0
	if !g.hexSaltarPorMinimapa(0) || g.hexScrollOff != 0 {
		t.Fatalf("above-top click: hexScrollOff=%d, want 0", g.hexScrollOff)
	}
}
