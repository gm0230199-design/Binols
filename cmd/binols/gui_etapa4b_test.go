//go:build windows

package main

import (
	"encoding/binary"
	"math"
	"testing"

	"binols"
)

func buildTestApp4B() *guiAppState {
	buf := make([]byte, 1024)
	// Mapa 0 (maestro): 4x4 UWORD LE @ 0x0040 con valores crecientes 100..250
	for r := 0; r < 4; r++ {
		for c := 0; c < 4; c++ {
			v := uint16(100 + r*40 + c*10)
			binary.LittleEndian.PutUint16(buf[0x0040+(r*4+c)*2:], v)
		}
	}
	// Copia gemela exacta @ 0x0140
	copy(buf[0x0140:0x0160], buf[0x0040:0x0060])
	// Copia similar (~2% diff) @ 0x0240
	for r := 0; r < 4; r++ {
		for c := 0; c < 4; c++ {
			v := uint16(102 + r*40 + c*10)
			binary.LittleEndian.PutUint16(buf[0x0240+(r*4+c)*2:], v)
		}
	}
	// Mapa 1 destino para Copia Selectiva @ 0x0300 con valores 500..650
	for r := 0; r < 4; r++ {
		for c := 0; c < 4; c++ {
			v := uint16(500 + r*40 + c*10)
			binary.LittleEndian.PutUint16(buf[0x0300+(r*4+c)*2:], v)
		}
	}

	orig := append([]byte(nil), buf...)
	img := &binols.MemoryImage{Segmentos: []binols.Segmento{{Inicio: 0, Bytes: buf}}}
	a0, a1 := uint64(0x0040), uint64(0x0300)
	ecu := &binols.Ecu{
		Nombre: "Test4B",
		CompuMethods: map[string]binols.CompuMethod{
			"CM_BOOST": {
				Nombre:         "CM_BOOST",
				ConversionType: "LINEAR",
				Unit:           "bar",
				TieneLinear:    true,
				CoeffsLinear:   [2]float64{0.001, 0},
			},
		},
		Caracteristicas: []binols.Characteristic{
			{
				Nombre:      "MasterMap",
				Descripcion: "Boost target",
				Address:     &a0,
				Format:      binols.FormatUWord,
				ByteOrder:   "MSB_FIRST",
				Unit:        "bar",
				Dims:        []int{4, 4},
				Conversion:  "CM_BOOST",
				AxisX:       []float64{1000, 2000, 3000, 4000},
				AxisY:       []float64{20, 40, 60, 80},
				AxisXName:   "RPM",
				AxisYName:   "Load",
			},
			{
				Nombre:    "TargetMap",
				Address:   &a1,
				Format:    binols.FormatUWord,
				ByteOrder: "MSB_FIRST",
				Dims:      []int{4, 4},
			},
		},
	}
	return &guiAppState{
		img:        img,
		imgOrig:    orig,
		ecu:        ecu,
		selCharIdx: 0,
		tabActiva:  0,
		viewBits:   16,
		viewPhys:   true,
	}
}

func TestEtapa4B_MapPropsProStrideMirrorAndReciprocal(t *testing.T) {
	g := buildTestApp4B()
	// Preparar mapa intercalado en 0x0380: 2x2 UWORD con SkipBytes=2 (step=4) y RowSkipBytes=4 (row=12)
	// Celda (0,0)=1000 @ 0x380, (0,1)=2000 @ 0x384, (1,0)=3000 @ 0x38C, (1,1)=4000 @ 0x390
	wU16 := func(off uint64, val uint16) {
		var b [2]byte
		binary.LittleEndian.PutUint16(b[:], val)
		_ = g.img.Write(off, b[:])
	}
	wU16(0x380, 1000)
	wU16(0x384, 2000)
	wU16(0x38C, 3000)
	wU16(0x390, 4000)

	err := g.guardarPropiedadesMapaPro(-1, "InterleavedRecip", 0x380, 2, 2, binols.FormatUWord, false, 10000.0, 5.0, "ms",
		&mapAxisConfig{Mode: axisSrcManual, Values: []float64{10, 20}, Mirror: true},
		&mapAxisConfig{Mode: axisSrcManual, Values: []float64{100, 200}, Mirror: false},
		&mapProOptions{Reciprocal: true, SkipBytes: 2, RowSkipBytes: 4},
	)
	if err != nil {
		t.Fatalf("guardarPropiedadesMapaPro failed: %v", err)
	}
	d := g.cargarDatosMapaActual()
	if !d.valido {
		t.Fatalf("cargarDatosMapaActual invalid: %s", d.mensaje)
	}
	// AxisXMirror=true: col 0 lee (0,1)=2000 y col 1 lee (0,0)=1000
	if d.raw[0][0] != 2000 || d.raw[0][1] != 1000 || d.raw[1][0] != 4000 || d.raw[1][1] != 3000 {
		t.Fatalf("stride+mirror mismatch: got %v", d.raw)
	}
	// Eje X espejado: [20, 10]
	if len(d.axisX) != 2 || d.axisX[0] != 20 || d.axisX[1] != 10 {
		t.Fatalf("mirrored axisX mismatch: %v", d.axisX)
	}
	// Recíproco PHYS = 10000 / 2000 + 5 = 10.0
	if math.Abs(d.phys[0][0]-10.0) > 1e-6 {
		t.Fatalf("reciprocal phys[0][0]=%v want 10.0", d.phys[0][0])
	}
	// Verificar offsetCeldaEn(0, 0) apunta a 0x384 (por Mirror X)
	addr00, _, ok := g.offsetCeldaEn(0, 0)
	if !ok || addr00 != 0x384 {
		t.Fatalf("offsetCeldaEn(0,0)=0x%X ok=%v want 0x384", addr00, ok)
	}
}

func TestEtapa4B_TriViewLayoutAndBidirectionalSync(t *testing.T) {
	g := buildTestApp4B()
	g.toggleTriView()
	if !g.triViewActive {
		t.Fatalf("expected triViewActive=true")
	}
	g.calcularLayoutTriView(1000, 640)
	if g.triRectLeft.Right <= g.triRectLeft.Left || g.triRectTopR.Right <= g.triRectTopR.Left || g.triRectBotR.Bottom <= g.triRectBotR.Top {
		t.Fatalf("invalid Tri-View rects: L=%+v TR=%+v BR=%+v", g.triRectLeft, g.triRectTopR, g.triRectBotR)
	}
	// Cero solapamiento entre los 3 paneles
	if g.triRectLeft.Right >= g.triRectTopR.Left || g.triRectTopR.Bottom >= g.triRectBotR.Top {
		t.Fatalf("Tri-View panes overlap: L=%+v TR=%+v BR=%+v", g.triRectLeft, g.triRectTopR, g.triRectBotR)
	}
	// Sincronización bidireccional Hex -> Celda (fila 2, col 3 = 0x0040 + (2*4+3)*2 = 0x0056)
	if !g.sincronizarCeldaDesdeDirHex(0x0056) {
		t.Fatalf("sincronizarCeldaDesdeDirHex(0x0056) returned false")
	}
	if g.selRow != 2 || g.selCol != 3 {
		t.Fatalf("expected sel [2,3], got [%d,%d]", g.selRow, g.selCol)
	}
	// Sincronización Celda -> Hex
	g.sincronizarTriViewHexConCelda()
	if !g.hexSelValid || g.hexSelStart != 0x0056 {
		t.Fatalf("expected hexSelStart=0x0056, got 0x%X (valid=%v)", g.hexSelStart, g.hexSelValid)
	}
}

func TestEtapa4B_ParallelMapsDetectionLiveSyncAndAtomicUndo(t *testing.T) {
	g := buildTestApp4B()
	c := &g.ecu.Caracteristicas[0]

	matches := buscarMapasParalelos(g.img, g.ecu, c, 5.0)
	if len(matches) < 2 {
		t.Fatalf("expected at least 2 parallel maps (0x0140 and 0x0240), got %d: %+v", len(matches), matches)
	}
	if matches[0].Addr != 0x0140 || matches[0].SimilarityPct < 99.9 {
		t.Fatalf("expected exact twin at 0x0140 first, got %+v", matches[0])
	}

	// Activar sync en vivo (modo Δ absoluto) y editar celda (0,0) del maestro (+25)
	g.parallelSyncEnabled = true
	g.parallelSyncMode = 0
	g.sincronizarEnlacesParalelos(matches)

	g.selRow, g.selCol = 0, 0
	g.selRowStart, g.selColStart = 0, 0
	g.aplicarDeltaEntero(25) // Maestro 100 -> 125

	readU16 := func(addr uint64) uint16 {
		b, _ := g.img.Read(addr, 2)
		return binary.LittleEndian.Uint16(b)
	}
	if got := readU16(0x0040); got != 125 {
		t.Fatalf("master cell(0,0)=%d want 125", got)
	}
	if got := readU16(0x0140); got != 125 {
		t.Fatalf("twin1 cell(0,0)=%d want 125", got)
	}
	if got := readU16(0x0240); got != 127 { // 102 + 25 = 127
		t.Fatalf("twin2 cell(0,0)=%d want 127", got)
	}

	// Un solo Ctrl+Z debe revertir maestro + todos los paralelos atómicamente
	g.deshacer()
	if readU16(0x0040) != 100 || readU16(0x0140) != 100 || readU16(0x0240) != 102 {
		t.Fatalf("atomic undo failed: master=%d twin1=%d twin2=%d", readU16(0x0040), readU16(0x0140), readU16(0x0240))
	}
}

func TestEtapa4B_SelectiveCopyPropertiesAndDeltaValues(t *testing.T) {
	g := buildTestApp4B()
	// Modificar maestro celda (0,0) de 100 -> 130 (Δ = +30 vs original)
	var b [2]byte
	binary.LittleEndian.PutUint16(b[:], 130)
	_ = g.img.Write(0x0040, b[:])

	flags := selectiveCopyFlags{
		CopyMeta:       false, // conservar descripción/unidad propias salvo factor
		CopyFactor:     true,
		CopyLayout:     true,
		CopyAxisX:      true,
		CopyAxisY:      false,
		SwapEndian:     false,
		CopyValuesMode: copyValDelta,
	}
	patches, err := aplicarCopiaSelectivaMapa(g.ecu, g.img, g.imgOrig, 0, 0, 1, flags)
	if err != nil {
		t.Fatalf("aplicarCopiaSelectivaMapa failed: %v", err)
	}
	if len(patches) != 16 {
		t.Fatalf("expected 16 cell patches, got %d", len(patches))
	}
	dst := g.ecu.Caracteristicas[1]
	if dst.Conversion != "CM_BOOST" {
		t.Fatalf("expected CM_BOOST copied, got %q", dst.Conversion)
	}
	if len(dst.AxisX) != 4 || dst.AxisX[0] != 1000 {
		t.Fatalf("expected AxisX copied, got %v", dst.AxisX)
	}
	if len(dst.AxisY) != 0 {
		t.Fatalf("AxisY should NOT be copied when CopyAxisY=false, got %v", dst.AxisY)
	}
	// Celda (0,0) destino era 500 -> con Δ=+30 debe ser 530
	gotB, _ := g.img.Read(0x0300, 2)
	if got := binary.LittleEndian.Uint16(gotB); got != 530 {
		t.Fatalf("target cell(0,0)=%d want 530", got)
	}
}
