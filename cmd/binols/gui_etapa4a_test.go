//go:build windows

package main

import (
	"encoding/binary"
	"math"
	"strings"
	"testing"

	"binols"
)

func makeTestStateEtapa4A(rows, cols int) *guiAppState {
	nBytes := rows * cols * 2
	raw := make([]byte, nBytes)
	for r := 0; r < rows; r++ {
		for c := 0; c < cols; c++ {
			v := uint16(100 + r*20 + c*10)
			off := (r*cols + c) * 2
			binary.LittleEndian.PutUint16(raw[off:off+2], v)
		}
	}
	orig := append([]byte(nil), raw...)
	img := &binols.MemoryImage{
		Segmentos: []binols.Segmento{{Inicio: 0x1000, Bytes: raw}},
	}
	addr := uint64(0x1000)
	axX := make([]float64, cols)
	for i := 0; i < cols; i++ {
		// Eje X no uniforme para probar ponderación real de ejes
		axX[i] = float64(i*i*100 + 800)
	}
	axY := make([]float64, rows)
	for i := 0; i < rows; i++ {
		axY[i] = float64(i*25 + 10)
	}
	ecu := &binols.Ecu{
		Caracteristicas: []binols.Characteristic{
			{
				Nombre:    "KFMIRL_TEST",
				Address:   &addr,
				Format:    binols.FormatUWord,
				ByteOrder: "MSB_FIRST",
				Dims:      []int{rows, cols},
				AxisX:     axX,
				AxisY:     axY,
			},
		},
	}
	return &guiAppState{
		ecu:              ecu,
		img:              img,
		imgOrig:          orig,
		selCharIdx:       0,
		tabActiva:        0,
		gridRows:         rows,
		gridCols:         cols,
		gridTotalR:       rows,
		gridTotalC:       cols,
		viewBits:         16,
		diffPanelVisible: true,
		diffPanelMaxRows: 20000,
		diffPanelSel:     -1,
	}
}

func readU16Cell(t *testing.T, g *guiAppState, r, c int) uint16 {
	t.Helper()
	addr, ch, ok := g.offsetCeldaEn(r, c)
	if !ok {
		t.Fatalf("offsetCeldaEn(%d,%d) falló", r, c)
	}
	v, err := binols.LeerValor(g.img, addr, ch.Format, ch.ByteOrder, ch.Format.Tamano())
	if err != nil {
		t.Fatalf("LeerValor(%d,%d): %v", r, c, err)
	}
	return uint16(v.Entero)
}

func TestEtapa4A_LiveDiffPanel(t *testing.T) {
	g := makeTestStateEtapa4A(4, 4)
	g.recalcularListaDiferencias()
	if len(g.diffEntries) != 0 {
		t.Fatalf("sin ediciones esperaba 0 diffs, got %d", len(g.diffEntries))
	}

	// Editar 3 celdas con +10
	g.selRowStart, g.selColStart = 0, 0
	g.selRow, g.selCol = 0, 2
	g.aplicarDeltaEntero(10)

	if len(g.diffEntries) != 3 {
		t.Fatalf("esperaba 3 diffs en vivo tras edición, got %d", len(g.diffEntries))
	}
	e0 := g.diffEntries[0]
	if e0.Addr != 0x1000 || e0.OrigVal != 100 || e0.CurVal != 110 || e0.Delta != 10 || math.Abs(e0.DeltaPct-10.0) > 1e-6 {
		t.Fatalf("entrada diff #0 inesperada: %+v", e0)
	}

	// Filtro FromAddr debe omitir 0x1000
	g.diffPanelFromAddr = 0x1002
	g.recalcularListaDiferencias()
	if len(g.diffEntries) != 2 || g.diffEntries[0].Addr != 0x1002 {
		t.Fatalf("filtro FromAddr=0x1002 falló: %+v", g.diffEntries)
	}

	// Acción rápida +100 y Orig sobre la diferencia seleccionada
	g.diffPanelFromAddr = 0
	g.recalcularListaDiferencias()
	g.diffPanelSel = 0
	if !g.aplicarAccionRapidaPanelDiff(100, false) {
		t.Fatalf("aplicarAccionRapidaPanelDiff(+100) falló")
	}
	if got := readU16Cell(t, g, 0, 0); got != 210 {
		t.Fatalf("tras +100 esperaba 210, got %d", got)
	}
	if !g.aplicarAccionRapidaPanelDiff(0, true) {
		t.Fatalf("aplicarAccionRapidaPanelDiff(Orig) falló")
	}
	if got := readU16Cell(t, g, 0, 0); got != 100 {
		t.Fatalf("tras Orig esperaba 100, got %d", got)
	}
	if len(g.diffEntries) != 2 {
		t.Fatalf("tras restaurar celda 0 esperaba 2 diffs restantes, got %d", len(g.diffEntries))
	}

	// Undo devuelve la celda 0 a 210
	g.deshacer()
	if got := readU16Cell(t, g, 0, 0); got != 210 || len(g.diffEntries) != 3 {
		t.Fatalf("tras Undo esperaba 210 y 3 diffs, got val=%d diffs=%d", got, len(g.diffEntries))
	}
}

func TestEtapa4A_SmoothEngineAndAxes(t *testing.T) {
	grid := [][]float64{
		{100, 100, 100},
		{100, 200, 100},
		{100, 100, 100},
	}
	sel := [][2]int{{1, 1}}
	axX := []float64{800, 900, 3000} // derecha muy alejada
	axY := []float64{10, 20, 30}

	v25, d25 := computarSuavizado2D(grid, axX, axY, sel, smoothOptions{StrengthPct: 25, UseAxisWeights: false})
	v100, d100 := computarSuavizado2D(grid, axX, axY, sel, smoothOptions{StrengthPct: 100, UseAxisWeights: false})
	if !(v100[0] < v25[0] && v25[0] < 200) {
		t.Fatalf("suavizado 25%% debe quedar entre 100%% y original: v100=%.2f v25=%.2f", v100[0], v25[0])
	}
	if math.Abs(d100-4*d25) > 1e-6 {
		t.Fatalf("delta 100%% debe ser 4x delta 25%%: d100=%.4f d25=%.4f", d100, d25)
	}

	// Probar que UseAxisWeights cambia el peso respecto a distancia uniforme
	gridAsym := [][]float64{
		{100, 100, 400},
		{100, 200, 400},
		{100, 100, 400},
	}
	vNoAx, _ := computarSuavizado2D(gridAsym, axX, axY, sel, smoothOptions{StrengthPct: 100, UseAxisWeights: false})
	vWithAx, _ := computarSuavizado2D(gridAsym, axX, axY, sel, smoothOptions{StrengthPct: 100, UseAxisWeights: true})
	if !(vWithAx[0] < vNoAx[0]) {
		t.Fatalf("con columna derecha lejos en eje X, ponderar ejes debe acercar más hacia izquierda (100): withAx=%.2f noAx=%.2f", vWithAx[0], vNoAx[0])
	}
}

func TestEtapa4A_InterpolateAllModes(t *testing.T) {
	// Grid 5x5 con valor lineal en columnas (c*100) y hueco corrupto en [2,1..3]
	grid := make([][]float64, 5)
	for r := 0; r < 5; r++ {
		grid[r] = make([]float64, 5)
		for c := 0; c < 5; c++ {
			grid[r][c] = float64(c * 100)
		}
	}
	grid[2][2] = 999 // pico artificial

	// 1) Lineal horizontal 100% debe restaurar exactamente 200
	outLin, _, ext, err := computarInterpolacion2D(grid, nil, nil, 2, 2, 2, 2, interpOptions{
		BlendPct: 100, Method: interpMethodLinear, Direction: interpDirHoriz,
	})
	if err != nil || ext || math.Abs(outLin[0][0]-200) > 1e-6 {
		t.Fatalf("lineal H falló: val=%.2f ext=%v err=%v", outLin[0][0], ext, err)
	}

	// 2) Blend 50% debe quedar exactamente a mitad entre 999 y 200 (= 599.5)
	outHalf, _, _, err := computarInterpolacion2D(grid, nil, nil, 2, 2, 2, 2, interpOptions{
		BlendPct: 50, Method: interpMethodLinear, Direction: interpDirHoriz,
	})
	if err != nil || math.Abs(outHalf[0][0]-599.5) > 1e-6 {
		t.Fatalf("blend 50%% esperaba 599.5, got %.2f", outHalf[0][0])
	}

	// 3) Cúbica sobre polinomio exacto y = x^2
	gridSq := make([][]float64, 5)
	for r := 0; r < 5; r++ {
		gridSq[r] = make([]float64, 5)
		for c := 0; c < 5; c++ {
			gridSq[r][c] = float64(c * c * 10)
		}
	}
	gridSq[2][2] = 0
	outCub, _, _, err := computarInterpolacion2D(gridSq, nil, nil, 2, 2, 2, 2, interpOptions{
		BlendPct: 100, Method: interpMethodCubic, Direction: interpDirHoriz,
	})
	if err != nil || math.Abs(outCub[0][0]-40) > 1e-6 {
		t.Fatalf("cúbica sobre x^2*10 esperaba 40, got %.4f err=%v", outCub[0][0], err)
	}

	// 4) Extrapolación en borde izquierdo (c=0) desde c=1,2
	gridEdge := [][]float64{{0, 100, 200, 300}}
	outExt, _, usedExt, err := computarInterpolacion2D(gridEdge, nil, nil, 0, 0, 0, 0, interpOptions{
		BlendPct: 100, Method: interpMethodLinear, Direction: interpDirHoriz, AllowExtrapolation: true,
	})
	if err != nil || !usedExt || math.Abs(outExt[0][0]-0) > 1e-6 {
		t.Fatalf("extrapolación borde esperaba usedExt=true y val=0, got val=%.2f ext=%v err=%v", outExt[0][0], usedExt, err)
	}

	// 5) Guard de selección no rectangular (estilo MSG2272)
	g := makeTestStateEtapa4A(4, 4)
	g.selMask = map[[2]int]bool{{0, 0}: true, {0, 1}: true, {1, 0}: true} // forma de L (no rectangular)
	if _, _, _, _, ok := g.seleccionEsRectangular(); ok {
		t.Fatalf("selección en L no debería considerarse rectangular")
	}
	if n := g.aplicarInterpolacionConOpciones(interpOptions{BlendPct: 100}); n != 0 {
		t.Fatalf("interpolar sobre selección no rectangular debe rechazarla (0 cambios), got %d", n)
	}
}

func TestEtapa4A_RoundLimitAndConditionalSelection(t *testing.T) {
	vals := []float64{12.4, 12.6, -5.0, 250.0}
	if got := computarRedondeoLimite(vals, roundLimitOptions{Mode: rlModeFloor, Decimals: 0}); got[1] != 12 {
		t.Fatalf("floor esperaba 12, got %v", got)
	}
	if got := computarRedondeoLimite(vals, roundLimitOptions{Mode: rlModeCeil, Decimals: 0}); got[0] != 13 {
		t.Fatalf("ceil esperaba 13, got %v", got)
	}
	if got := computarRedondeoLimite(vals, roundLimitOptions{Mode: rlModeStep, Step: 5}); got[0] != 10 || got[1] != 15 {
		t.Fatalf("step 5 esperaba [10,15,...], got %v", got)
	}
	if got := computarRedondeoLimite(vals, roundLimitOptions{Mode: rlModeClampBoth, MinVal: 0, MaxVal: 100}); got[2] != 0 || got[3] != 100 {
		t.Fatalf("clamp [0..100] falló: %v", got)
	}

	// Selección condicional en GUI state
	g := makeTestStateEtapa4A(4, 4)
	cnt := g.aplicarSeleccionCondicional(rlCondGT, 150, false)
	if cnt == 0 {
		t.Fatalf("esperaba celdas > 150")
	}
	// Aplicar Clamp Max=150 solo a esas celdas
	changed := g.aplicarRedondeoLimiteConOpciones(roundLimitOptions{Mode: rlModeClampMax, MaxVal: 150})
	if changed != cnt {
		t.Fatalf("clamp max debía editar %d celdas, editó %d", cnt, changed)
	}
	for r := 0; r < 4; r++ {
		for c := 0; c < 4; c++ {
			if v := readU16Cell(t, g, r, c); v > 150 {
				t.Fatalf("celda [%d,%d]=%d excede clamp max 150", r, c, v)
			}
		}
	}
	// Selección de solo modificados y deselección de sin cambios
	modCnt := g.seleccionarRapido2D("modified")
	if modCnt != cnt {
		t.Fatalf("seleccionar modificados esperaba %d, got %d", cnt, modCnt)
	}
}

func TestEtapa4A_F11RevertSelectionOnlyAndF9RepeatAndTelemetry(t *testing.T) {
	g := makeTestStateEtapa4A(4, 4)

	// Editar fila 0 completa (+20)
	g.seleccionarRapido2D("row")
	g.aplicarDeltaEntero(20)
	if readU16Cell(t, g, 0, 0) != 120 || readU16Cell(t, g, 0, 3) != 150 {
		t.Fatalf("fila 0 tras +20 inesperada: [0,0]=%d [0,3]=%d", readU16Cell(t, g, 0, 0), readU16Cell(t, g, 0, 3))
	}

	// Telemetría viva de cursor debe incluir dirección, valor, original, delta, % y Sel
	g.selRow, g.selCol = 0, 0
	g.selRowStart, g.selColStart = 0, 0
	g.limpiarMascaraSeleccion()
	tel := g.textoTelemetriaCursor()
	if !strings.Contains(tel, "0x001000") || !strings.Contains(tel, "120") || !strings.Contains(tel, "100") || !strings.Contains(tel, "+20") || !strings.Contains(tel, "Sel: 1") {
		t.Fatalf("telemetría cursor inesperada: %q", tel)
	}

	// F11 sobre [0,0..0,1] SOLO debe restaurar esas 2 celdas; [0,2..0,3] siguen modificadas
	g.selRowStart, g.selColStart = 0, 0
	g.selRow, g.selCol = 0, 1
	g.restaurarValorOriginal()
	if readU16Cell(t, g, 0, 0) != 100 || readU16Cell(t, g, 0, 1) != 110 {
		t.Fatalf("F11 debía restaurar [0,0..0,1]")
	}
	if readU16Cell(t, g, 0, 2) != 140 || readU16Cell(t, g, 0, 3) != 150 {
		t.Fatalf("F11 NO debía tocar [0,2..0,3]: got %d, %d", readU16Cell(t, g, 0, 2), readU16Cell(t, g, 0, 3))
	}

	// F9 debe repetir el último +20 sobre una nueva celda [2,2] (original 160 -> 180)
	g.selRowStart, g.selColStart = 2, 2
	g.selRow, g.selCol = 2, 2
	if !g.repetirUltimaOperacion() {
		t.Fatalf("F9 repetirUltimaOperacion falló")
	}
	if got := readU16Cell(t, g, 2, 2); got != 180 {
		t.Fatalf("F9 esperaba 180 en [2,2], got %d", got)
	}
}
