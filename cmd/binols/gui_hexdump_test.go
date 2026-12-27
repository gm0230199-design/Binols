//go:build windows

package main

import (
	"bytes"
	"crypto/sha256"
	"os"
	"path/filepath"
	"testing"

	"binols"
)

func newTestHexState() *guiAppState {
	buf := make([]byte, 256)
	for i := range buf {
		buf[i] = byte(i)
	}
	img := &binols.MemoryImage{
		Segmentos: []binols.Segmento{{Inicio: 0x1000, Bytes: append([]byte(nil), buf...)}},
	}
	return &guiAppState{
		img:         img,
		imgOrig:     append([]byte(nil), buf...),
		tabActiva:   3,
		viewBits:    8,
		viewBigEnd:  false,
		viewDec:     false,
		selCharIdx:  -1,
		hexViewAddr: 0x1000,
		hexViewRows: 16,
		hexViewStep: 1,
		hexViewRowH: hexLayoutRowH,
	}
}

func TestHexdumpHitTestAndDragClamp(t *testing.T) {
	g := newTestHexState()

	// Celda [fila 0, col 0] -> 0x1000
	x0 := g.hexCellX(0, 1) + 5
	y0 := hexLayoutTopY + 5
	addr, ok := g.hexHitTest(x0, y0, false)
	if !ok || addr != 0x1000 {
		t.Fatalf("esperado 0x1000, obtenido 0x%X (ok=%v)", addr, ok)
	}

	// Celda [fila 1, col 10] (después del separador de byte 8) -> 0x1000 + 16 + 10 = 0x101A
	x10 := g.hexCellX(10, 1) + 5
	y1 := hexLayoutTopY + hexLayoutRowH + 5
	addr, ok = g.hexHitTest(x10, y1, false)
	if !ok || addr != 0x101A {
		t.Fatalf("esperado 0x101A, obtenido 0x%X (ok=%v)", addr, ok)
	}

	// Arrastre horizontal más allá del borde derecho de la fila 0 -> debe clamplear a col 15 (0x100F)
	addr, ok = g.hexHitTest(999, y0, true)
	if !ok || addr != 0x100F {
		t.Fatalf("esperado clamp 0x100F, obtenido 0x%X (ok=%v)", addr, ok)
	}

	// Modo 16-bit: col 3 en fila 0 -> 0x1006
	g.viewBits = 16
	g.hexViewStep = 2
	x3w := g.hexCellX(3, 2) + 10
	addr, ok = g.hexHitTest(x3w, y0, false)
	if !ok || addr != 0x1006 {
		t.Fatalf("16-bit esperado 0x1006, obtenido 0x%X (ok=%v)", addr, ok)
	}
}

func TestHexdumpEditIndividualAndEndian(t *testing.T) {
	g := newTestHexState()
	g.hexSelValid = true
	g.hexSelStart = 0x1005
	g.hexSelEnd = 0x1005

	// 8-bit Hex (FF)
	g.hexAplicarValorEditado("A5")
	b, _ := g.img.Read(0x1005, 1)
	if b[0] != 0xA5 {
		t.Fatalf("8-bit hex esperado 0xA5, obtenido 0x%02X", b[0])
	}

	// 8-bit Dec (255)
	g.viewDec = true
	g.hexAplicarValorEditado("200")
	b, _ = g.img.Read(0x1005, 1)
	if b[0] != 200 {
		t.Fatalf("8-bit dec esperado 200, obtenido %d", b[0])
	}

	// 16-bit LoHi vs HiLo
	g.viewBits = 16
	g.viewDec = false
	g.viewBigEnd = false
	g.hexSelStart = 0x1010
	g.hexSelEnd = 0x1010
	g.hexAplicarValorEditado("1234")
	b, _ = g.img.Read(0x1010, 2)
	if !bytes.Equal(b, []byte{0x34, 0x12}) {
		t.Fatalf("16-bit LoHi esperado [34 12], obtenido %X", b)
	}

	g.viewBigEnd = true
	g.hexAplicarValorEditado("1234")
	b, _ = g.img.Read(0x1010, 2)
	if !bytes.Equal(b, []byte{0x12, 0x34}) {
		t.Fatalf("16-bit HiLo esperado [12 34], obtenido %X", b)
	}
}

func TestHexdumpHorizontalSweepFillSequencePctOrigUndo(t *testing.T) {
	g := newTestHexState()

	// 1) Barrido horizontal de derecha a izquierda (0x1006 -> 0x1002 = 5 bytes) con relleno constante "EE"
	g.hexSelValid = true
	g.hexSelStart = 0x1006
	g.hexSelEnd = 0x1002
	g.hexAplicarValorEditado("EE")
	got, _ := g.img.Read(0x1002, 5)
	want := []byte{0xEE, 0xEE, 0xEE, 0xEE, 0xEE}
	if !bytes.Equal(got, want) {
		t.Fatalf("barrido relleno esperado %X, obtenido %X", want, got)
	}

	// 2) Undo atómico revierte los 5 bytes a [02 03 04 05 06]
	g.deshacer()
	got, _ = g.img.Read(0x1002, 5)
	orig := []byte{0x02, 0x03, 0x04, 0x05, 0x06}
	if !bytes.Equal(got, orig) {
		t.Fatalf("deshacer barrido esperado %X, obtenido %X", orig, got)
	}

	// 3) Redo vuelve a aplicar [EE EE EE EE EE]
	g.rehacer()
	got, _ = g.img.Read(0x1002, 5)
	if !bytes.Equal(got, want) {
		t.Fatalf("rehacer barrido esperado %X, obtenido %X", want, got)
	}

	// 4) Ajuste +1% en todo el barrido (0xEE=238 -> +1% = 240 = 0xF0)
	g.hexAplicarAjustePct(1.0)
	got, _ = g.img.Read(0x1002, 5)
	wantPct := []byte{0xF0, 0xF0, 0xF0, 0xF0, 0xF0}
	if !bytes.Equal(got, wantPct) {
		t.Fatalf("+1%% barrido esperado %X, obtenido %X", wantPct, got)
	}

	// 5) Restaurar Orig en todo el barrido
	g.hexRestaurarOriginal()
	got, _ = g.img.Read(0x1002, 5)
	if !bytes.Equal(got, orig) {
		t.Fatalf("Orig barrido esperado %X, obtenido %X", orig, got)
	}

	// 6) Escritura en secuencia horizontal desde una sola celda ("11 22 33 44")
	g.hexSelStart = 0x1020
	g.hexSelEnd = 0x1020
	g.hexAplicarValorEditado("11 22 33 44")
	got, _ = g.img.Read(0x1020, 4)
	wantSeq := []byte{0x11, 0x22, 0x33, 0x44}
	if !bytes.Equal(got, wantSeq) {
		t.Fatalf("secuencia horizontal esperada %X, obtenida %X", wantSeq, got)
	}
	if g.hexSelEnd != 0x1023 {
		t.Fatalf("hexSelEnd esperado 0x1023 tras secuencia, obtenido 0x%X", g.hexSelEnd)
	}
}

func TestHexdumpKeyboardMoveAndShiftSweep(t *testing.T) {
	g := newTestHexState()
	g.hexSelValid = true
	g.hexSelStart = 0x1000
	g.hexSelEnd = 0x1000

	// Mover sin Shift -> 0x1001 (individual)
	if !g.hexMoverSeleccion(1, false) {
		t.Fatalf("hexMoverSeleccion(1, false) falló")
	}
	if g.hexSelStart != 0x1001 || g.hexSelEnd != 0x1001 {
		t.Fatalf("esperado [0x1001..0x1001], obtenido [0x%X..0x%X]", g.hexSelStart, g.hexSelEnd)
	}

	// Barrido horizontal con Shift+Right 3 veces -> [0x1001..0x1004]
	for i := 0; i < 3; i++ {
		if !g.hexMoverSeleccion(1, true) {
			t.Fatalf("hexMoverSeleccion(1, true) paso %d falló", i)
		}
	}
	lo, hi, cnt, _, ok := g.hexSelRange()
	if !ok || lo != 0x1001 || hi != 0x1004 || cnt != 4 {
		t.Fatalf("esperado [0x1001..0x1004] (4), obtenido [0x%X..0x%X] (%d, ok=%v)", lo, hi, cnt, ok)
	}
}

// TestHexdumpSaveIntegrityNoCorruption verifies end-to-end disk persistence after
// individual and horizontal-sweep edits (8-bit, 16-bit LoHi/HiLo, sequence, +1%, Orig),
// ensuring exact file length, intact .bak backup, zero leftover .tmp, and zero corruption
// on every untouched byte across a 64 KiB binary image.
func TestHexdumpSaveIntegrityNoCorruption(t *testing.T) {
	tmpDir := t.TempDir()
	binPath := filepath.Join(tmpDir, "ecu_test_64k.bin")

	const size = 65536
	orig := make([]byte, size)
	for i := range orig {
		orig[i] = byte((i*37 + (i >> 8) + 13) & 0xFF)
	}
	if err := os.WriteFile(binPath, orig, 0644); err != nil {
		t.Fatalf("error creando binario de prueba: %v", err)
	}
	origHash := sha256.Sum256(orig)

	img, fmtImg, err := binols.LeerImagenConFormato(binPath)
	if err != nil {
		t.Fatalf("LeerImagenConFormato: %v", err)
	}
	g := &guiAppState{
		binPath:         binPath,
		img:             img,
		imgOrig:         append([]byte(nil), orig...),
		imgFmt:          fmtImg,
		tabActiva:       3,
		viewBits:        8,
		viewBigEnd:      false,
		viewDec:         false,
		selCharIdx:      -1,
		autoFixCSOnSave: false, // verificar estrictamente solo los bytes editados en Hexdump
	}

	expected := append([]byte(nil), orig...)

	// 1) Edición individual 8-bit en 0x0042 -> 0xA5
	g.hexSelValid = true
	g.hexSelStart, g.hexSelEnd = 0x0042, 0x0042
	g.hexAplicarValorEditado("A5")
	expected[0x0042] = 0xA5

	// 2) Barrido horizontal 8-bit (10 bytes: 0x0103..0x010C) -> 0xEE
	g.hexSelStart, g.hexSelEnd = 0x0103, 0x010C
	g.hexAplicarValorEditado("EE")
	for a := 0x0103; a <= 0x010C; a++ {
		expected[a] = 0xEE
	}

	// 3) Restaurar Orig parcial dentro del barrido (0x0105..0x0106)
	g.hexSelStart, g.hexSelEnd = 0x0105, 0x0106
	g.hexRestaurarOriginal()
	expected[0x0105] = orig[0x0105]
	expected[0x0106] = orig[0x0106]

	// 4) Secuencia horizontal 8-bit en 0x0210 -> "11 22 33 44 55 66"
	g.hexSelStart, g.hexSelEnd = 0x0210, 0x0210
	g.hexAplicarValorEditado("11 22 33 44 55 66")
	copy(expected[0x0210:0x0216], []byte{0x11, 0x22, 0x33, 0x44, 0x55, 0x66})

	// 5) Barrido horizontal 16-bit LoHi (4 words: 0x0320..0x0326) -> 0x1234 ([34 12])
	g.viewBits = 16
	g.viewBigEnd = false
	g.hexSelStart, g.hexSelEnd = 0x0320, 0x0326
	g.hexAplicarValorEditado("1234")
	for a := 0x0320; a <= 0x0326; a += 2 {
		expected[a] = 0x34
		expected[a+1] = 0x12
	}

	// 6) Barrido horizontal 16-bit HiLo (3 words: 0x0420..0x0424) -> 0xABCD ([AB CD])
	g.viewBigEnd = true
	g.hexSelStart, g.hexSelEnd = 0x0420, 0x0424
	g.hexAplicarValorEditado("ABCD")
	for a := 0x0420; a <= 0x0424; a += 2 {
		expected[a] = 0xAB
		expected[a+1] = 0xCD
	}

	// 7) Ajuste +1% en barrido 8-bit (0x0500..0x0503) sobre valores conocidos (100 -> 101)
	g.viewBits = 8
	g.viewBigEnd = false
	g.viewDec = true
	g.hexSelStart, g.hexSelEnd = 0x0500, 0x0503
	g.hexAplicarValorEditado("100")
	g.hexAplicarAjustePct(1.0)
	for a := 0x0500; a <= 0x0503; a++ {
		expected[a] = 101
	}

	if !g.dirty {
		t.Fatalf("esperado dirty=true antes de guardar")
	}

	// Guardar a disco usando el flujo atómico real de la GUI
	g.guardarBinario()
	if g.dirty {
		t.Fatalf("esperado dirty=false tras guardarBinario()")
	}

	// Verificar que no quedó archivo temporal .binols.tmp
	if _, err := os.Stat(binPath + ".binols.tmp"); !os.IsNotExist(err) {
		t.Fatalf("archivo temporal .binols.tmp no fue limpiado")
	}

	// Verificar respaldo .bak 100% idéntico al archivo original
	bakBytes, err := os.ReadFile(withExtensionBak(binPath))
	if err != nil {
		t.Fatalf("respaldo .bak faltante: %v", err)
	}
	if sha256.Sum256(bakBytes) != origHash {
		t.Fatalf("respaldo .bak difiere del archivo original")
	}

	// Releer el archivo guardado desde disco y verificar byte por byte los 65,536 bytes
	saved, err := os.ReadFile(binPath)
	if err != nil {
		t.Fatalf("error releyendo binario guardado: %v", err)
	}
	if len(saved) != size {
		t.Fatalf("tamaño alterado: esperado %d B, obtenido %d B", size, len(saved))
	}
	diffs := 0
	for i := 0; i < size; i++ {
		if saved[i] != expected[i] {
			if diffs < 10 {
				t.Errorf("corrupción en offset 0x%04X: esperado 0x%02X, en disco 0x%02X (orig 0x%02X)",
					i, expected[i], saved[i], orig[i])
			}
			diffs++
		}
	}
	if diffs > 0 {
		t.Fatalf("total de bytes corruptos/inesperados: %d", diffs)
	}

	// Verificar recarga limpia desde disco con LeerImagenConFormato
	imgReload, _, err := binols.LeerImagenConFormato(binPath)
	if err != nil {
		t.Fatalf("error recargando binario guardado: %v", err)
	}
	if !bytes.Equal(imgReload.ABin(), expected) {
		t.Fatalf("imagen recargada difiere de los bytes esperados")
	}
}

// TestHexdumpSaveIntelHexIntegrity verifies that horizontal-sweep Hexdump edits
// saved to an Intel .hex file preserve valid record checksums, exact address space,
// and zero corruption on untouched bytes.
func TestHexdumpSaveIntelHexIntegrity(t *testing.T) {
	tmpDir := t.TempDir()
	hexPath := filepath.Join(tmpDir, "ecu_test.hex")

	const size = 512
	orig := make([]byte, size)
	for i := range orig {
		orig[i] = byte((i*19 + 7) & 0xFF)
	}
	initImg := &binols.MemoryImage{
		Segmentos: []binols.Segmento{{Inicio: 0x0000, Bytes: append([]byte(nil), orig...)}},
	}
	if err := binols.EscribirImagen(hexPath, initImg, binols.FormatoIntelHex); err != nil {
		t.Fatalf("EscribirImagen .hex inicial: %v", err)
	}

	img, fmtImg, err := binols.LeerImagenConFormato(hexPath)
	if err != nil {
		t.Fatalf("LeerImagenConFormato .hex: %v", err)
	}
	if fmtImg != binols.FormatoIntelHex {
		t.Fatalf("esperado FormatoIntelHex, obtenido %v", fmtImg)
	}

	g := &guiAppState{
		binPath:         hexPath,
		img:             img,
		imgOrig:         append([]byte(nil), orig...),
		imgFmt:          fmtImg,
		tabActiva:       3,
		viewBits:        8,
		selCharIdx:      -1,
		autoFixCSOnSave: false,
	}

	expected := append([]byte(nil), orig...)
	// Barrido horizontal de 8 bytes en 0x0020..0x0027 -> 0x5A
	g.hexSelValid = true
	g.hexSelStart, g.hexSelEnd = 0x0020, 0x0027
	g.hexAplicarValorEditado("5A")
	for a := 0x0020; a <= 0x0027; a++ {
		expected[a] = 0x5A
	}

	g.guardarBinario()

	// Recargar el .hex guardado (valida los checksums de cada línea Intel HEX)
	imgReload, fmtReload, err := binols.LeerImagenConFormato(hexPath)
	if err != nil {
		t.Fatalf("error recargando .hex guardado (posible corrupción de registros/checksum): %v", err)
	}
	if fmtReload != binols.FormatoIntelHex {
		t.Fatalf("formato alterado tras guardar .hex: %v", fmtReload)
	}
	got, err := imgReload.Read(0x0000, size)
	if err != nil {
		t.Fatalf("Read .hex recargado: %v", err)
	}
	if !bytes.Equal(got, expected) {
		t.Fatalf("bytes recargados del .hex difieren de lo esperado")
	}
}
