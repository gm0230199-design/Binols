//go:build windows

package main

import (
	"bytes"
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"testing"

	"binols"
)

func TestCompuMethodInverseAndLinearExtraction(t *testing.T) {
	cmLin := binols.CompuMethod{
		Nombre:         "CM_LIN",
		ConversionType: "LINEAR",
		TieneLinear:    true,
		CoeffsLinear:   [2]float64{0.25, -40.0},
	}
	phys := cmLin.AValorFisico(320) // 0.25*320 - 40 = 40
	if math.Abs(phys-40.0) > 1e-9 {
		t.Fatalf("LINEAR AValorFisico = %v, esperado 40", phys)
	}
	raw := cmLin.AValorCrudo(phys)
	if math.Abs(raw-320.0) > 1e-9 {
		t.Fatalf("LINEAR AValorCrudo = %v, esperado 320", raw)
	}
	fac, off, ok := cmLin.FactorOffsetLineal()
	if !ok || math.Abs(fac-0.25) > 1e-9 || math.Abs(off-(-40.0)) > 1e-9 {
		t.Fatalf("LINEAR FactorOffsetLineal = (%v, %v, %v)", fac, off, ok)
	}

	// RAT_FUNC: INT = (2*PHYS + 80) / 0.5 => PHYS = 0.25*INT - 40
	cmRat := binols.CompuMethod{
		Nombre:         "CM_RAT",
		ConversionType: "RAT_FUNC",
		TieneCoeffs:    true,
		Coeffs:         [6]float64{0, 2, 80, 0, 0, 0.5},
	}
	pRat := cmRat.AValorFisico(320)
	if math.Abs(pRat-40.0) > 1e-9 {
		t.Fatalf("RAT_FUNC AValorFisico = %v, esperado 40", pRat)
	}
	rRat := cmRat.AValorCrudo(40.0)
	if math.Abs(rRat-320.0) > 1e-9 {
		t.Fatalf("RAT_FUNC AValorCrudo = %v, esperado 320", rRat)
	}
	fR, oR, okR := cmRat.FactorOffsetLineal()
	if !okR || math.Abs(fR-0.25) > 1e-9 || math.Abs(oR-(-40.0)) > 1e-9 {
		t.Fatalf("RAT_FUNC FactorOffsetLineal = (%v, %v, %v)", fR, oR, okR)
	}
}

func TestAxisScaleHelpers(t *testing.T) {
	ramp := generarEscalaLineal(800, 6000, 5)
	want := []float64{800, 2100, 3400, 4700, 6000}
	if len(ramp) != len(want) {
		t.Fatalf("generarEscalaLineal len=%d, want %d", len(ramp), len(want))
	}
	for i := range want {
		if math.Abs(ramp[i]-want[i]) > 1e-6 {
			t.Fatalf("ramp[%d]=%v, want %v", i, ramp[i], want[i])
		}
	}

	parsed, err := parsearListaValoresEje("800, 1200; 2500\t4000\n6000")
	if err != nil || len(parsed) != 5 || parsed[2] != 2500 {
		t.Fatalf("parsearListaValoresEje = (%v, %v)", parsed, err)
	}

	// 2 puntos -> interpola automáticamente a 4 celdas
	interp := normalizarValoresEje([]float64{0, 90}, 4)
	if len(interp) != 4 || math.Abs(interp[1]-30) > 1e-6 || math.Abs(interp[2]-60) > 1e-6 {
		t.Fatalf("normalizarValoresEje 2->4 = %v", interp)
	}

	// Extensión lineal cuando hay menos celdas
	ext := normalizarValoresEje([]float64{1000, 1500, 2000}, 5)
	if len(ext) != 5 || math.Abs(ext[3]-2500) > 1e-6 || math.Abs(ext[4]-3000) > 1e-6 {
		t.Fatalf("normalizarValoresEje extend = %v", ext)
	}
}

func makeTestBinForAxes() []byte {
	buf := make([]byte, 0x400)
	// Eje X en 0x080: 4 x UWORD LE (raw 1000, 2000, 3000, 4000 -> con factor 0.5 + 100 => 600, 1100, 1600, 2100)
	for i := 0; i < 4; i++ {
		binary.LittleEndian.PutUint16(buf[0x080+i*2:], uint16((i+1)*1000))
	}
	// Eje Y en 0x0A0: 4 x UBYTE (raw 10, 20, 30, 40 -> con factor 2.5 => 25, 50, 75, 100)
	for i := 0; i < 4; i++ {
		buf[0x0A0+i] = byte((i + 1) * 10)
	}
	// Datos mapa 4x4 en 0x100: UWORD LE
	for i := 0; i < 16; i++ {
		binary.LittleEndian.PutUint16(buf[0x100+i*2:], uint16(500+i*25))
	}
	return buf
}

func TestCreateMapWithManualAndBinAxesAndInlineEditing(t *testing.T) {
	rawBin := makeTestBinForAxes()
	origCopy := append([]byte(nil), rawBin...)
	img := &binols.MemoryImage{
		Segmentos: []binols.Segmento{{Inicio: 0, Bytes: rawBin}},
	}
	g := &guiAppState{
		binPath: "test_ecu.bin",
		img:     img,
		imgOrig: origCopy,
	}

	// 1) Crear mapa nuevo con Eje X Manual y Eje Y Desde .bin (con su propio formato UBYTE + Factor 2.5)
	axXManual := &mapAxisConfig{
		Mode:   axisSrcManual,
		Name:   "Engine Speed",
		Unit:   "RPM",
		Values: []float64{850, 1750, 3200, 5800},
	}
	axYBin := &mapAxisConfig{
		Mode:      axisSrcBin,
		Name:      "Load",
		Unit:      "%",
		Addr:      0x0A0,
		Format:    binols.FormatUByte,
		BigEndian: false,
		Factor:    2.5,
		Offset:    0,
	}
	if err := g.guardarPropiedadesMapaConEjes(-1, "Boost_Target", 0x100, 4, 4, binols.FormatUWord, false, 0.01, 0, "bar", axXManual, axYBin); err != nil {
		t.Fatalf("guardarPropiedadesMapaConEjes fallo: %v", err)
	}
	d := g.cargarDatosMapaActual()
	if d.filas <= 0 || d.cols <= 0 {
		t.Fatal("cargarDatosMapaActual fallo tras crear mapa")
	}
	if !d.tieneAxisX || len(d.axisX) != 4 || math.Abs(d.axisX[0]-850) > 1e-6 || math.Abs(d.axisX[3]-5800) > 1e-6 {
		t.Fatalf("Eje X manual inesperado: tiene=%v vals=%v", d.tieneAxisX, d.axisX)
	}
	if !d.tieneAxisY || len(d.axisY) != 4 || math.Abs(d.axisY[0]-25) > 1e-6 || math.Abs(d.axisY[3]-100) > 1e-6 {
		t.Fatalf("Eje Y desde .bin inesperado: tiene=%v vals=%v", d.tieneAxisY, d.axisY)
	}

	// 2) Edición directa inline en celda del Eje X manual (sin alterar el .bin)
	beforeBin := append([]byte(nil), g.img.ABin()...)
	if !g.aplicarValorEjeInline(false, 1, "1900") {
		t.Fatal("aplicarValorEjeInline X manual fallo")
	}
	if !bytes.Equal(beforeBin, g.img.ABin()) {
		t.Fatal("editar eje manual NO debe modificar bytes del binario")
	}
	d2 := g.cargarDatosMapaActual()
	if math.Abs(d2.axisX[1]-1900) > 1e-6 {
		t.Fatalf("Eje X[1] esperado 1900, obtenido %v", d2.axisX[1])
	}

	// 3) Edición directa inline en celda del Eje Y enlazado a .bin (0x0A0, UBYTE, factor=2.5) + Undo exacto
	// Y[2] vale 75 (raw=30). Escribir "87.5" => raw = 87.5 / 2.5 = 35 (0x23) en 0x0A2
	if !g.aplicarValorEjeInline(true, 2, "87.5") {
		t.Fatal("aplicarValorEjeInline Y .bin fallo")
	}
	bY, err := g.img.Read(0x0A2, 1)
	if err != nil || bY[0] != 35 {
		t.Fatalf("byte escrito en 0x0A2 = %v (err=%v), esperado 35", bY, err)
	}
	if !g.dirty || len(g.undoStack) != 1 {
		t.Fatalf("esperado dirty=true y undoStack=1, obtenido dirty=%v len=%d", g.dirty, len(g.undoStack))
	}
	d3 := g.cargarDatosMapaActual()
	if math.Abs(d3.axisY[2]-87.5) > 1e-6 {
		t.Fatalf("Eje Y[2] tras editar = %v, esperado 87.5", d3.axisY[2])
	}
	// Ctrl+Z Undo debe restaurar raw=30 (75.0) en binario y vista en vivo
	g.deshacer()
	bYUndo, _ := g.img.Read(0x0A2, 1)
	if bYUndo[0] != 30 {
		t.Fatalf("byte tras Undo en 0x0A2 = %d, esperado 30", bYUndo[0])
	}
	d4 := g.cargarDatosMapaActual()
	if math.Abs(d4.axisY[2]-75.0) > 1e-6 {
		t.Fatalf("Eje Y[2] tras Undo = %v, esperado 75.0", d4.axisY[2])
	}

	// 4) Exportación A2L y XDF debe preservar ambos ejes (Manual + Desde .bin con CompuMethod)
	tmpDir := t.TempDir()
	a2lOut := filepath.Join(tmpDir, "axes_test.a2l")
	if err := binols.ExportarA2L(a2lOut, g.ecu); err != nil {
		t.Fatalf("ExportarA2L fallo: %v", err)
	}
	a2lBytes, err := os.ReadFile(a2lOut)
	if err != nil {
		t.Fatalf("ReadFile A2L fallo: %v", err)
	}
	reA2L, err := binols.ParseA2l(string(a2lBytes))
	if err != nil {
		t.Fatalf("ParseA2l fallo: %v", err)
	}
	ecuRe := binols.EcuDesdeA2l(reA2L)
	if len(ecuRe.Caracteristicas) != 1 {
		t.Fatalf("reloaded A2L chars = %d", len(ecuRe.Caracteristicas))
	}
	cRe := ecuRe.Caracteristicas[0]
	if len(cRe.AxisX) != 4 || math.Abs(cRe.AxisX[1]-1900) > 1e-6 {
		t.Fatalf("A2L round-trip AxisX manual perdido: %v", cRe.AxisX)
	}
	if cRe.AxisYAddr == nil || *cRe.AxisYAddr != 0x0A0 {
		t.Fatalf("A2L round-trip AxisYAddr perdido: %v", cRe.AxisYAddr)
	}

	xdfOut := filepath.Join(tmpDir, "axes_test.xdf")
	if err := binols.ExportarXDF(xdfOut, g.ecu); err != nil {
		t.Fatalf("ExportarXDF fallo: %v", err)
	}
	ecuXDF, err := binols.LeerXDF(xdfOut)
	if err != nil {
		t.Fatalf("LeerXDF fallo: %v", err)
	}
	if len(ecuXDF.Caracteristicas) != 1 {
		t.Fatalf("reloaded XDF chars = %d", len(ecuXDF.Caracteristicas))
	}
	cx := ecuXDF.Caracteristicas[0]
	if len(cx.AxisX) != 4 || math.Abs(cx.AxisX[1]-1900) > 1e-6 {
		t.Fatalf("XDF round-trip AxisX manual perdido: %v", cx.AxisX)
	}
	if cx.AxisYAddr == nil || *cx.AxisYAddr != 0x0A0 {
		t.Fatalf("XDF round-trip AxisYAddr perdido: %v", cx.AxisYAddr)
	}
}

func TestInlineAxisEditBeforeIdentifyingPotentialMap(t *testing.T) {
	rawBin := makeTestBinForAxes()
	origCopy := append([]byte(nil), rawBin...)
	img := &binols.MemoryImage{
		Segmentos: []binols.Segmento{{Inicio: 0, Bytes: rawBin}},
	}
	addr := uint64(0x100)
	g := &guiAppState{
		binPath: "unidentified.bin",
		img:     img,
		imgOrig: origCopy,
		ecu: &binols.Ecu{
			Nombre: "Potential Maps",
			Caracteristicas: []binols.Characteristic{{
				Nombre:      "Statistical 16 (4x4)",
				Address:     &addr,
				Format:      binols.FormatUWord,
				ByteOrder:   "MSB_FIRST",
				Dims:        []int{4, 4},
				EsPotencial: true, // ANTES de identificar, sin ejes declarados (muestra C00.. / R00..)
			}},
			CompuMethods: map[string]binols.CompuMethod{},
		},
		selCharIdx: 0,
	}

	// Editar celda de cabecera X[0] y Y[2] ANTES de identificar el mapa
	if !g.aplicarValorEjeInline(false, 0, "800") {
		t.Fatal("editar X[0] en mapa potencial sin ejes fallo")
	}
	if !g.aplicarValorEjeInline(false, 1, "1500") {
		t.Fatal("editar X[1] en mapa potencial fallo")
	}
	if !g.aplicarValorEjeInline(true, 2, "65.5") {
		t.Fatal("editar Y[2] en mapa potencial fallo")
	}
	// El binario NO debe alterarse al definir ejes virtuales en un mapa potencial
	if !bytes.Equal(origCopy, g.img.ABin()) {
		t.Fatal("editar ejes antes de identificar no debe modificar bytes del binario")
	}

	d := g.cargarDatosMapaActual()
	if d.filas <= 0 || d.cols <= 0 {
		t.Fatal("cargarDatosMapaActual fallo")
	}
	if !d.tieneAxisX || math.Abs(d.axisX[0]-800) > 1e-6 || math.Abs(d.axisX[1]-1500) > 1e-6 {
		t.Fatalf("ejes X antes de identificar inesperados: %v", d.axisX)
	}
	if !d.tieneAxisY || math.Abs(d.axisY[2]-65.5) > 1e-6 {
		t.Fatalf("ejes Y antes de identificar inesperados: %v", d.axisY)
	}

	// Luego al confirmar/promover a My Maps (sin reconfigurar ejes), los ejes editados se conservan intactos
	if err := g.guardarPropiedadesMapa(0, "Fuel_Base", 0x100, 4, 4, binols.FormatUWord, false, 1.0, 0.0, "mg/str"); err != nil {
		t.Fatalf("guardarPropiedadesMapa fallo: %v", err)
	}
	if g.ecu.Caracteristicas[0].EsPotencial {
		t.Fatal("mapa confirmado debe salir de EsPotencial")
	}
	dAfter := g.cargarDatosMapaActual()
	if !dAfter.tieneAxisX || math.Abs(dAfter.axisX[0]-800) > 1e-6 || math.Abs(dAfter.axisY[2]-65.5) > 1e-6 {
		t.Fatalf("ejes editados antes de identificar se perdieron al confirmar: X=%v Y=%v", dAfter.axisX, dAfter.axisY)
	}
}
