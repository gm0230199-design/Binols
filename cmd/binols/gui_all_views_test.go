//go:build windows

package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"

	"binols"
)

func u64Ptr(v uint64) *uint64 { return &v }

// TestAllMenusAndViewsSaveIntegrity verifies end-to-end editing, cross-view sync,
// non-mutating diagnostic tabs, XLSX export, and byte-for-byte disk integrity across:
//   - Tab 0: Tabla 2D (UBYTE, SBYTE, UWORD, SWORD)
//   - Tab 1: Gráfica 2D
//   - Tab 2: Superficie 3D (incluyendo saturación de límites sin wrap-around)
//   - Tab 3: Hexdump (edición individual + barrido horizontal sincronizado con mapas)
//   - Tab 4: Proyecto / Comparador Diff
//   - Tab 5: Verificación A2L+Binario
//   - Tab 6: Checksums
//   - Tab 7: QuickFix
//   - Exportación XLSX + Guardado atómico (.bak + recarga)
func TestAllMenusAndViewsSaveIntegrity(t *testing.T) {
	tmpDir := t.TempDir()
	binPath := filepath.Join(tmpDir, "ecu_all_views.bin")

	const size = 65536
	orig := make([]byte, size)
	for i := range orig {
		orig[i] = byte((i*29 + (i >> 7) + 11) & 0xFF)
	}
	// Sembrar valores conocidos en 4 mapas de distintos tipos
	// Mapa 0: 4x4 UBYTE @ 0x1000 (16 bytes)
	for i := 0; i < 16; i++ {
		orig[0x1000+i] = byte(100 + i)
	}
	orig[0x1000+15] = 255 // borde superior UBYTE para probar saturación
	// Mapa 1: 4x4 UWORD Little-Endian (MSB_FIRST en contrato binols) @ 0x2000 (32 bytes)
	for i := 0; i < 16; i++ {
		binary.LittleEndian.PutUint16(orig[0x2000+i*2:], uint16(1000+i*50))
	}
	// Mapa 2: 4x4 SWORD Big-Endian (MSB_LAST en contrato binols) @ 0x3000 (32 bytes)
	for i := 0; i < 16; i++ {
		binary.BigEndian.PutUint16(orig[0x3000+i*2:], uint16(int16(-500+i*100)))
	}
	// Mapa 3: 4x4 SBYTE @ 0x4000 (16 bytes)
	for i := 0; i < 16; i++ {
		orig[0x4000+i] = byte(int8(-40 + i*10))
	}
	orig[0x4000+0] = 0x80 // -128 en complemento a 2 (borde inferior SBYTE)

	if err := os.WriteFile(binPath, orig, 0644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	origHash := sha256.Sum256(orig)

	img, fmtImg, err := binols.LeerImagenConFormato(binPath)
	if err != nil {
		t.Fatalf("LeerImagenConFormato: %v", err)
	}

	ecu := &binols.Ecu{
		Nombre: "TEST_ECU_ALL_VIEWS",
		Caracteristicas: []binols.Characteristic{
			{Nombre: "MAP_UBYTE_4x4", Address: u64Ptr(0x1000), Format: binols.FormatUByte, ByteOrder: "MSB_FIRST", Dims: []int{4, 4}, Unit: "deg"},
			{Nombre: "MAP_UWORD_4x4", Address: u64Ptr(0x2000), Format: binols.FormatUWord, ByteOrder: "MSB_FIRST", Dims: []int{4, 4}, Unit: "mg"},
			{Nombre: "MAP_SWORD_4x4", Address: u64Ptr(0x3000), Format: binols.FormatSWord, ByteOrder: "MSB_LAST", Dims: []int{4, 4}, Unit: "Nm"},
			{Nombre: "MAP_SBYTE_4x4", Address: u64Ptr(0x4000), Format: binols.FormatSByte, ByteOrder: "MSB_FIRST", Dims: []int{4, 4}, Unit: "C"},
		},
		CompuMethods: map[string]binols.CompuMethod{},
	}

	g := &guiAppState{
		ecu:             ecu,
		a2lPath:         "test.a2l",
		binPath:         binPath,
		img:             img,
		imgOrig:         append([]byte(nil), orig...),
		imgFmt:          fmtImg,
		tabActiva:       0,
		viewBits:        8,
		selCharIdx:      0,
		selRow:          0,
		selCol:          0,
		autoFixCSOnSave: false,
	}

	expected := append([]byte(nil), orig...)

	// === TAB 0: TABLA 2D (UBYTE) ===
	g.tabActiva = 0
	g.selCharIdx = 0
	d0 := g.cargarDatosMapaActual()
	if !d0.valido || d0.filas != 4 || d0.cols != 4 {
		t.Fatalf("Tabla 2D inválida: valido=%v %dx%d", d0.valido, d0.filas, d0.cols)
	}
	// Editar celda [1,2] (offset 0x1000 + 6 = 0x1006, valor original 106) con +1% -> 107
	g.selRow, g.selCol = 1, 2
	g.selRowStart, g.selColStart = 1, 2
	g.aplicarAjustePct(1.0)
	expected[0x1006] = 107
	d0 = g.cargarDatosMapaActual()
	if d0.raw[1][2] != 107 {
		t.Fatalf("Tabla 2D [1,2] esperado 107, obtenido %.0f", d0.raw[1][2])
	}
	// Probar saturación UBYTE en [3,3] (valor 255) con +1% -> debe quedarse en 255 (cero wrap-around)
	g.selRow, g.selCol = 3, 3
	g.selRowStart, g.selColStart = 3, 3
	g.aplicarAjustePct(1.0)
	expected[0x100F] = 255
	d0 = g.cargarDatosMapaActual()
	if d0.raw[3][3] != 255 {
		t.Fatalf("Saturación UBYTE falló: esperado 255, obtenido %.0f", d0.raw[3][3])
	}

	// === TAB 1: GRÁFICA 2D (UWORD LE) ===
	g.tabActiva = 1
	g.selCharIdx = 1
	g.selRow, g.selCol = 2, 1 // índice 9 -> offset 0x2000 + 18 = 0x2012, valor 1450
	g.aplicarAjustePct(1.0)   // 1450 * 1.01 = 1464.5 -> 1465
	binary.LittleEndian.PutUint16(expected[0x2012:], 1465)
	d1 := g.cargarDatosMapaActual()
	if d1.raw[2][1] != 1465 {
		t.Fatalf("Gráfica 2D UWORD [2,1] esperado 1465, obtenido %.0f", d1.raw[2][1])
	}
	// Probar Undo y Redo desde Gráfica 2D
	g.deshacer()
	d1 = g.cargarDatosMapaActual()
	if d1.raw[2][1] != 1450 {
		t.Fatalf("Undo Gráfica 2D esperado 1450, obtenido %.0f", d1.raw[2][1])
	}
	g.rehacer()
	d1 = g.cargarDatosMapaActual()
	if d1.raw[2][1] != 1465 {
		t.Fatalf("Redo Gráfica 2D esperado 1465, obtenido %.0f", d1.raw[2][1])
	}

	// === TAB 2: SUPERFICIE 3D (SWORD BE + SBYTE saturación) ===
	g.tabActiva = 2
	g.selCharIdx = 2
	g.selRow, g.selCol = 0, 2 // índice 2 -> offset 0x3004, valor -300
	g.aplicarAjustePct(-1.0)  // -300 * 0.99 = -297
	v297 := int16(-297)
	binary.BigEndian.PutUint16(expected[0x3004:], uint16(v297))
	d2 := g.cargarDatosMapaActual()
	if d2.raw[0][2] != -297 {
		t.Fatalf("Vista 3D SWORD BE [0,2] esperado -297, obtenido %.0f", d2.raw[0][2])
	}
	// Probar Orig en Vista 3D y luego re-aplicar para verificar restauración limpia
	g.restaurarValorOriginal()
	d2 = g.cargarDatosMapaActual()
	if d2.raw[0][2] != -300 {
		t.Fatalf("Orig Vista 3D esperado -300, obtenido %.0f", d2.raw[0][2])
	}
	g.aplicarAjustePct(-1.0)

	// Saturación SBYTE en borde inferior (-128)
	g.selCharIdx = 3
	g.selRow, g.selCol = 0, 0
	g.aplicarAjustePct(1.0) // -128 * 1.01 = -129.28 -> saturado a -128
	d3 := g.cargarDatosMapaActual()
	if d3.raw[0][0] != -128 {
		t.Fatalf("Saturación SBYTE falló: esperado -128, obtenido %.0f", d3.raw[0][0])
	}

	// === TAB 3: HEXDUMP (sincronización cruzada con Mapa 0 Tabla 2D) ===
	g.tabActiva = 3
	g.selCharIdx = 0
	g.viewBits = 8
	g.viewDec = false
	g.hexSelValid = true
	// Barrido horizontal sobre la fila 0 completa del Mapa 0 (0x1000..0x1003 -> 0x7F = 127)
	g.hexSelStart, g.hexSelEnd = 0x1000, 0x1003
	g.hexAplicarValorEditado("7F")
	for a := 0x1000; a <= 0x1003; a++ {
		expected[a] = 0x7F
	}
	// Volver a Tabla 2D y verificar que refleja inmediatamente el barrido hecho en Hexdump
	g.tabActiva = 0
	d0Check := g.cargarDatosMapaActual()
	for c := 0; c < 4; c++ {
		if d0Check.raw[0][c] != 127 {
			t.Fatalf("Sincronización Hexdump->Tabla 2D falló en [0,%d]: esperado 127, obtenido %.0f", c, d0Check.raw[0][c])
		}
	}

	// === TAB 4..7: MENÚS DE DIAGNÓSTICO (Proyecto, Diff, Verificar, Checksums, QuickFix) ===
	g.mostrarResumenProyecto()
	g.mostrarDiferenciasBinario()
	g.ejecutarVerificacion()
	if !g.dash.verDone || g.dash.verFuera != 0 || g.dash.verTotal != 4 {
		t.Fatalf("Verificación inesperada: done=%v total=%d fuera=%d", g.dash.verDone, g.dash.verTotal, g.dash.verFuera)
	}
	g.ejecutarQuickFix()
	if !g.dash.qfDone {
		t.Fatalf("QuickFix no completó")
	}

	// === EXPORTACIÓN XLSX ===
	xlsxPath := filepath.Join(tmpDir, "export_check.xlsx")
	if err := binols.ExportarXLSX(xlsxPath, g.ecu, g.img, g.imgOrig, g.selCharIdx, g.a2lPath, g.binPath); err != nil {
		t.Fatalf("ExportarXLSX: %v", err)
	}
	if fi, err := os.Stat(xlsxPath); err != nil || fi.Size() < 1000 {
		t.Fatalf("XLSX inválido o vacío: err=%v", err)
	}

	// === GUARDADO ATÓMICO Y VERIFICACIÓN BYTE A BYTE (65,536 B) ===
	g.guardarBinario()
	if g.dirty {
		t.Fatalf("esperado dirty=false tras guardarBinario")
	}
	if _, err := os.Stat(binPath + ".binols.tmp"); !os.IsNotExist(err) {
		t.Fatalf("archivo temporal .binols.tmp residual")
	}
	bakBytes, err := os.ReadFile(withExtensionBak(binPath))
	if err != nil {
		t.Fatalf("respaldo .bak faltante: %v", err)
	}
	if sha256.Sum256(bakBytes) != origHash {
		t.Fatalf("respaldo .bak alterado")
	}

	saved, err := os.ReadFile(binPath)
	if err != nil {
		t.Fatalf("ReadFile guardado: %v", err)
	}
	if len(saved) != size {
		t.Fatalf("tamaño alterado: esperado %d, obtenido %d", size, len(saved))
	}
	corrupt := 0
	for i := 0; i < size; i++ {
		if saved[i] != expected[i] {
			if corrupt < 10 {
				t.Errorf("corrupción en 0x%04X: esperado 0x%02X, en disco 0x%02X (orig 0x%02X)",
					i, expected[i], saved[i], orig[i])
			}
			corrupt++
		}
	}
	if corrupt > 0 {
		t.Fatalf("total de bytes corruptos tras probar todos los menús/vistas: %d", corrupt)
	}

	// Recarga final desde disco
	reloaded, _, err := binols.LeerImagenConFormato(binPath)
	if err != nil {
		t.Fatalf("recarga final falló: %v", err)
	}
	if !bytes.Equal(reloaded.ABin(), expected) {
		t.Fatalf("imagen recargada difiere del esperado")
	}
}

// TestGuiPolishAllFourFeatures verifies:
//   1) Selection indicator text across 2D Table, Hexdump range, and pending hex nibble.
//   2) Rectangular 2D Table range fill, +1%, Orig, and atomic Undo/Redo + zero disk corruption.
//   3) Direct hex nibble typing (0-9/A-F) in Hexdump with auto-advance and Undo.
//   4) Full-name Map Selection tooltip formatting.
func TestGuiPolishAllFourFeatures(t *testing.T) {
	tmpDir := t.TempDir()
	binPath := filepath.Join(tmpDir, "ecu_polish.bin")
	orig := make([]byte, 4096)
	for i := range orig {
		orig[i] = byte(50 + (i % 100))
	}
	if err := os.WriteFile(binPath, orig, 0644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	img, fmtImg, err := binols.LeerImagenConFormato(binPath)
	if err != nil {
		t.Fatalf("LeerImagenConFormato: %v", err)
	}
	ecu := &binols.Ecu{
		Nombre: "POLISH_ECU",
		Caracteristicas: []binols.Characteristic{
			{
				Nombre:    "KFZW1_Target_ignition_angle_very_long_characteristic_name",
				Address:   u64Ptr(0x0100),
				Format:    binols.FormatUByte,
				ByteOrder: "MSB_FIRST",
				Dims:      []int{4, 4},
				Unit:      "deg",
			},
		},
		CompuMethods: map[string]binols.CompuMethod{},
	}
	g := &guiAppState{
		ecu:             ecu,
		binPath:         binPath,
		img:             img,
		imgOrig:         append([]byte(nil), orig...),
		imgFmt:          fmtImg,
		filtradas:       []int{0},
		tabActiva:       0,
		viewBits:        8,
		selCharIdx:      0,
		autoFixCSOnSave: false,
	}

	// 1) Tooltip de nombre completo en Map Selection
	tip := g.textoTooltipMapa(0)
	if tip == "" || !bytes.Contains([]byte(tip), []byte("KFZW1_Target_ignition_angle_very_long_characteristic_name")) || !bytes.Contains([]byte(tip), []byte("4x4")) {
		t.Fatalf("tooltip inesperado: %q", tip)
	}

	// 2) Rango rectangular 2x3 en Tabla 2D ([1,1..2,3] = 6 celdas) + indicador
	g.selRowStart, g.selColStart = 1, 1
	g.selRow, g.selCol = 2, 3
	if ind := g.textoIndicadorSeleccion(); ind != "Sel: [F01,C01..F02,C03] (6)" {
		t.Fatalf("indicador 2D inesperado: %q", ind)
	}
	g.aplicarValorEditadoTexto("150")
	d := g.cargarDatosMapaActual()
	for r := 1; r <= 2; r++ {
		for c := 1; c <= 3; c++ {
			if d.raw[r][c] != 150 {
				t.Fatalf("Tabla 2D rango [%d,%d] esperado 150, obtenido %.0f", r, c, d.raw[r][c])
			}
		}
	}
	// Undo atómico revierte las 6 celdas en 1 paso
	g.deshacer()
	d = g.cargarDatosMapaActual()
	if d.raw[1][1] == 150 || d.raw[2][3] == 150 {
		t.Fatalf("Undo atómico de rango 2D no revirtió todas las celdas")
	}
	// Redo atómico reaplica las 6 celdas y luego +1% -> 152
	g.rehacer()
	g.aplicarAjustePct(1.0)
	d = g.cargarDatosMapaActual()
	if d.raw[1][1] != 152 || d.raw[2][3] != 152 {
		t.Fatalf("+1%% rango 2D esperado 152, obtenido %.0f / %.0f", d.raw[1][1], d.raw[2][3])
	}

	// 3) Escritura hexadecimal directa en Hexdump (A, 5, F, 0) + indicador de nibble pendiente
	g.tabActiva = 3
	g.hexSelValid = true
	g.hexSelStart, g.hexSelEnd = 0x0200, 0x0200
	nibA, okA := vkToHexNibble('A')
	nib5, ok5 := vkToHexNibble('5')
	nibF, okF := vkToHexNibble('F')
	nib0, ok0 := vkToHexNibble('0')
	if !okA || !ok5 || !okF || !ok0 {
		t.Fatalf("vkToHexNibble falló")
	}
	if !g.hexTeclearNibble(nibA) {
		t.Fatalf("primer nibble A falló")
	}
	if ind := g.textoIndicadorSeleccion(); ind != "Sel: 0x000200  [A_]" {
		t.Fatalf("indicador nibble pendiente inesperado: %q", ind)
	}
	if !g.hexTeclearNibble(nib5) || !g.hexTeclearNibble(nibF) || !g.hexTeclearNibble(nib0) {
		t.Fatalf("escritura directa nibbles falló")
	}
	got, _ := g.img.Read(0x0200, 2)
	if !bytes.Equal(got, []byte{0xA5, 0xF0}) {
		t.Fatalf("escritura directa esperada [A5 F0], obtenida %X", got)
	}
	if g.hexSelEnd != 0x0202 {
		t.Fatalf("auto-avance esperado en 0x0202, obtenido 0x%X", g.hexSelEnd)
	}

	// 4) Guardado en disco y verificación byte-a-byte
	expected := append([]byte(nil), orig...)
	for r := 1; r <= 2; r++ {
		for c := 1; c <= 3; c++ {
			expected[0x0100+r*4+c] = 152
		}
	}
	expected[0x0200] = 0xA5
	expected[0x0201] = 0xF0

	g.guardarBinario()
	saved, err := os.ReadFile(binPath)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if !bytes.Equal(saved, expected) {
		t.Fatalf("archivo guardado difiere del esperado tras las 4 mejoras")
	}
}
