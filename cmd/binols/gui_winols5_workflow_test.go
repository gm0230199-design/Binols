//go:build windows

package main

import (
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"testing"

	"binols"
)

func TestBoschIIPotentialDetectorAndRealAxes(t *testing.T) {
	raw := make([]byte, 8192)
	// Construir firma real Bosch II 16-bit LE en 0x0400: dimX=16, dimY=15
	off := 0x0400
	dimX, dimY := 16, 15
	binary.LittleEndian.PutUint16(raw[off:], uint16(dimX))
	binary.LittleEndian.PutUint16(raw[off+2:], uint16(dimY))
	axXOff := off + 4
	for i := 0; i < dimX; i++ {
		binary.LittleEndian.PutUint16(raw[axXOff+i*2:], uint16(500+i*350))
	}
	axYOff := axXOff + dimX*2
	for j := 0; j < dimY; j++ {
		binary.LittleEndian.PutUint16(raw[axYOff+j*2:], uint16(1000+j*500))
	}
	dataOff := axYOff + dimY*2
	for r := 0; r < dimY; r++ {
		for c := 0; c < dimX; c++ {
			v := uint16(1200 + r*120 + c*95)
			binary.LittleEndian.PutUint16(raw[dataOff+(r*dimX+c)*2:], v)
		}
	}

	img := &binols.MemoryImage{Segmentos: []binols.Segmento{{Inicio: 0, Bytes: raw}}}
	ecu := binols.DetectarMapasPotenciales(img, "edc17c46.bin", 512)
	if len(ecu.Caracteristicas) == 0 {
		t.Fatalf("esperado al menos 1 mapa Bosch II detectado")
	}
	top := ecu.Caracteristicas[0]
	if len(top.Dims) != 2 || top.Dims[0] != 15 || top.Dims[1] != 16 {
		t.Fatalf("esperado mapa principal 15x16 ordenado primero, obtenido %v (%s)", top.Dims, top.Nombre)
	}
	if len(top.AxisX) != 16 || top.AxisX[0] != 500 || len(top.AxisY) != 15 || top.AxisY[0] != 1000 {
		t.Fatalf("ejes Bosch II no extraídos correctamente: lenX=%d lenY=%d", len(top.AxisX), len(top.AxisY))
	}

	g := &guiAppState{ecu: ecu, img: img, selCharIdx: 0, tabActiva: 0}
	d := g.cargarDatosMapaActual()
	if !d.valido || !d.tieneAxisX || !d.tieneAxisY || d.axisX[0] != 500 || d.axisY[0] != 1000 {
		t.Fatalf("Tabla 2D no cargó los ejes reales X/Y: valido=%v axX=%v axY=%v", d.valido, d.tieneAxisX, d.tieneAxisY)
	}
}

func TestSignedAndFloatModesInHexdumpAnd2D(t *testing.T) {
	raw := make([]byte, 256)
	vNeg := int16(-135)
	binary.LittleEndian.PutUint16(raw[0x20:], uint16(vNeg))
	binary.LittleEndian.PutUint32(raw[0x40:], math.Float32bits(14.75))

	img := &binols.MemoryImage{Segmentos: []binols.Segmento{{Inicio: 0, Bytes: raw}}}
	addr := uint64(0x20)
	ecu := &binols.Ecu{
		Nombre: "SOI_TEST",
		Caracteristicas: []binols.Characteristic{
			{Nombre: "SOI_Map", Address: &addr, Format: binols.FormatUWord, ByteOrder: "MSB_FIRST", Dims: []int{2, 2}},
		},
	}

	g := &guiAppState{
		ecu:        ecu,
		img:        img,
		imgOrig:    append([]byte(nil), raw...),
		tabActiva:  3,
		viewBits:   16,
		viewDec:    true,
		viewSigned: true,
		selCharIdx: 0,
	}

	// 1) Lectura y edición Signed 16-bit en Hexdump
	g.hexSelValid = true
	g.hexSelStart, g.hexSelEnd = 0x20, 0x20
	val, ok := g.hexReadCell(0x20, 2)
	if !ok || g.hexFormatValue(val, 2) != "-135" {
		t.Fatalf("esperado '-135' en modo +/-, obtenido %q", g.hexFormatValue(val, 2))
	}
	g.hexAplicarValorEditado("-250")
	// Verificar que Tabla 2D con viewSigned=true también lo lee como -250 (no 65286)
	d := g.cargarDatosMapaActual()
	if d.raw[0][0] != -250 {
		t.Fatalf("Tabla 2D en modo +/- esperado -250, obtenido %.0f", d.raw[0][0])
	}

	// 2) Lectura y escritura Float32 en Hexdump
	g.viewFloat = true
	g.viewBits = 32
	g.hexSelStart, g.hexSelEnd = 0x40, 0x40
	vf, okF := g.hexReadCell(0x40, 4)
	if !okF || g.hexFormatValue(vf, 4) != "14.750" {
		t.Fatalf("esperado '14.750' en modo Float, obtenido %q", g.hexFormatValue(vf, 4))
	}
	g.hexAplicarValorEditado("12.5")
	vf2, _ := g.hexReadCell(0x40, 4)
	if math.Abs(float64(math.Float32frombits(uint32(vf2)))-12.5) > 1e-5 {
		t.Fatalf("escritura Float32 esperada 12.5, obtenida %v", math.Float32frombits(uint32(vf2)))
	}
}

func TestCreateMapPropsRawPhysAndExportXDFRoundTrip(t *testing.T) {
	raw := make([]byte, 1024)
	for i := 0; i < 16; i++ {
		binary.LittleEndian.PutUint16(raw[0x100+i*2:], uint16(3500+i*100))
	}
	img := &binols.MemoryImage{Segmentos: []binols.Segmento{{Inicio: 0, Bytes: raw}}}
	g := &guiAppState{
		binPath: "edc17.bin",
		img:     img,
		imgOrig: append([]byte(nil), raw...),
		viewPhys: true,
	}

	if err := g.guardarPropiedadesMapa(-1, "TQ_Req", 0x100, 4, 4, binols.FormatUWord, false, 0.1, 0, "Nm"); err != nil {
		t.Fatalf("guardarPropiedadesMapa: %v", err)
	}
	if g.ecu == nil || len(g.ecu.Caracteristicas) != 1 || g.ecu.Caracteristicas[0].EsPotencial {
		t.Fatalf("mapa no promovido a My Maps correctamente")
	}
	d := g.cargarDatosMapaActual()
	if !d.valido || !d.tieneCM || math.Abs(d.phys[0][0]-350.0) > 1e-6 {
		t.Fatalf("valor físico esperado 350.0 Nm, obtenido %.2f (tieneCM=%v)", d.phys[0][0], d.tieneCM)
	}

	// Exportar Map Pack a .xdf y recargar con LeerXDF
	xdfPath := filepath.Join(t.TempDir(), "my_mappack.xdf")
	if err := binols.ExportarXDF(xdfPath, g.ecu); err != nil {
		t.Fatalf("ExportarXDF: %v", err)
	}
	ecuReload, err := binols.LeerXDF(xdfPath)
	if err != nil {
		t.Fatalf("LeerXDF tras ExportarXDF: %v", err)
	}
	if len(ecuReload.Caracteristicas) != 1 {
		t.Fatalf("esperado 1 mapa recargado, obtenido %d", len(ecuReload.Caracteristicas))
	}
	c := ecuReload.Caracteristicas[0]
	if c.Nombre != "TQ_Req" || c.Address == nil || *c.Address != 0x100 || len(c.Dims) != 2 || c.Dims[0] != 4 || c.Dims[1] != 4 || c.Unit != "Nm" {
		t.Fatalf("mapa recargado de XDF difiere: %+v", c)
	}
}

func TestA2LRealAxesAndUnitsExtraction(t *testing.T) {
	a2lSrc := `ASAP2_VERSION 1 61
/begin PROJECT ME7_TEST ""
  /begin MODULE ECU ""
    /begin COMPU_METHOD CM_RPM "" LINEAR "%.0f" "1/min"
      COEFFS_LINEAR 40.0 0.0
    /end COMPU_METHOD
    /begin COMPU_METHOD CM_LOAD "" LINEAR "%.1f" "%"
      COEFFS_LINEAR 0.75 0.0
    /end COMPU_METHOD
    /begin COMPU_METHOD CM_IGN "" LINEAR "%.2f" "deg BTDC"
      COEFFS_LINEAR 0.75 0.0
    /end COMPU_METHOD
    /begin RECORD_LAYOUT RL_UBYTE
      FNC_VALUES 1 UBYTE COLUMN_DIR DIRECT
    /end RECORD_LAYOUT
    /begin RECORD_LAYOUT RL_AXIS_UBYTE
      AXIS_PTS_X 1 UBYTE INDEX_INCR DIRECT
    /end RECORD_LAYOUT
    /begin AXIS_PTS AX_RPM "Engine speed" 0x00000080 nmot RL_AXIS_UBYTE 0 CM_RPM 8 0 10000
    /end AXIS_PTS
    /begin AXIS_PTS AX_LOAD "Engine load" 0x00000090 rl RL_AXIS_UBYTE 0 CM_LOAD 8 0 191
    /end AXIS_PTS
    /begin CHARACTERISTIC KFZW1 "Target ignition angle"
      MAP 0x00000100 RL_UBYTE 0 CM_IGN -30 60
      /begin AXIS_DESCR COM_AXIS nmot CM_RPM 8 0 10000
        AXIS_PTS_REF AX_RPM
      /end AXIS_DESCR
      /begin AXIS_DESCR COM_AXIS rl CM_LOAD 8 0 191
        AXIS_PTS_REF AX_LOAD
      /end AXIS_DESCR
    /end CHARACTERISTIC
  /end MODULE
/end PROJECT
`
	a2lPath := filepath.Join(t.TempDir(), "me7_axes.a2l")
	if err := os.WriteFile(a2lPath, []byte(a2lSrc), 0644); err != nil {
		t.Fatalf("WriteFile a2l: %v", err)
	}
	a2l, err := leerA2l(a2lPath)
	if err != nil {
		t.Fatalf("leerA2l: %v", err)
	}
	ecu := binols.EcuDesdeA2l(a2l)
	if len(ecu.Caracteristicas) != 1 {
		t.Fatalf("esperada 1 característica, obtenidas %d", len(ecu.Caracteristicas))
	}
	raw := make([]byte, 512)
	// Eje RPM en 0x80: 20, 40, 60, 80, 100, 120, 140, 160 -> *40 = 800..6400 RPM
	for i := 0; i < 8; i++ {
		raw[0x80+i] = byte(20 + i*20)
		// Eje Load en 0x90: 20, 40, 60, 80, 100, 120, 140, 160 -> *0.75 = 15..120 %
		raw[0x90+i] = byte(20 + i*20)
	}
	for r := 0; r < 8; r++ {
		for c := 0; c < 8; c++ {
			raw[0x100+r*8+c] = byte(10 + r*3 + c*2)
		}
	}
	img := &binols.MemoryImage{Segmentos: []binols.Segmento{{Inicio: 0, Bytes: raw}}}
	g := &guiAppState{ecu: ecu, img: img, selCharIdx: 0, tabActiva: 0}
	d := g.cargarDatosMapaActual()
	if !d.valido || !d.tieneAxisX || !d.tieneAxisY {
		t.Fatalf("ejes A2L reales no cargados: valido=%v axX=%v axY=%v", d.valido, d.tieneAxisX, d.tieneAxisY)
	}
	if d.axisY[0] != 800 || d.axisY[7] != 6400 {
		t.Fatalf("eje Y RPM esperado 800..6400, obtenido %.0f..%.0f", d.axisY[0], d.axisY[7])
	}
	if d.axisX[0] != 15 || d.axisX[7] != 120 {
		t.Fatalf("eje X Load esperado 15..120, obtenido %.1f..%.1f", d.axisX[0], d.axisX[7])
	}
	if d.axisYLabel != "RPM (1/min)" || d.axisXLabel != "Load (%)" {
		t.Fatalf("etiquetas de eje inesperadas: Y=%q X=%q", d.axisYLabel, d.axisXLabel)
	}
	if d.combustible != "GAS" {
		t.Fatalf("esperado combustible GAS para KFZW1, obtenido %q", d.combustible)
	}
}

func TestFuelClassificationAnomalyAndDivergingHeatmap(t *testing.T) {
	if got := clasificarCombustibleMapa("SOI_Main_EDC17", "deg", "IQ (mg/str)", "RPM"); got != "DSL" {
		t.Fatalf("esperado DSL para SOI/IQ, obtenido %q", got)
	}
	if got := clasificarCombustibleMapa("KFZW1_Spark", "deg BTDC", "Load (%)", "RPM"); got != "GAS" {
		t.Fatalf("esperado GAS para KFZW1, obtenido %q", got)
	}

	// Mapa 5x5 con signo (+/-) y una "isla" (pico aislado en [2,2] = +200 rodeado de valores cercanos a 0)
	raw := make([]byte, 256)
	for r := 0; r < 5; r++ {
		for c := 0; c < 5; c++ {
			v := int16((r - 2) * 10)
			if r == 2 && c == 2 {
				v = 200 // isla anómala
			}
			binary.LittleEndian.PutUint16(raw[0x20+(r*5+c)*2:], uint16(v))
		}
	}
	img := &binols.MemoryImage{Segmentos: []binols.Segmento{{Inicio: 0, Bytes: raw}}}
	addr := uint64(0x20)
	ecu := &binols.Ecu{
		Nombre: "ANOMALY_TEST",
		Caracteristicas: []binols.Characteristic{
			{Nombre: "SOI_Trim_EDC17", Address: &addr, Format: binols.FormatSWord, ByteOrder: "MSB_FIRST", Dims: []int{5, 5}, Unit: "deg"},
		},
	}
	g := &guiAppState{ecu: ecu, img: img, selCharIdx: 0, tabActiva: 0}
	d := g.cargarDatosMapaActual()
	if !d.esDivergente {
		t.Fatalf("esperado esDivergente=true para mapa con signo (+/-)")
	}
	if d.combustible != "DSL" {
		t.Fatalf("esperado combustible=DSL, obtenido %q", d.combustible)
	}
	if d.numAnomalias < 1 || !d.anomalia[2][2] {
		t.Fatalf("esperada detección de isla anómala en [2,2], numAnomalias=%d", d.numAnomalias)
	}
}

func TestSincronizarEndianDesdeEcu(t *testing.T) {
	// 1. ECU directa sin A2L (XDF/KP/OLC): mayoría MSB_LAST -> HiLo, mayoría MSB_FIRST -> LoHi
	g := &guiAppState{
		ecu: &binols.Ecu{
			Caracteristicas: []binols.Characteristic{
				{Nombre: "M1", ByteOrder: "MSB_LAST"},
				{Nombre: "M2", ByteOrder: "MSB_LAST"},
				{Nombre: "M3", ByteOrder: "MSB_FIRST"},
			},
		},
	}
	g.sincronizarEndianDesdeEcu()
	if !g.viewBigEnd {
		t.Fatalf("esperado viewBigEnd=true (HiLo) para mayoría MSB_LAST sin A2L")
	}

	g.ecu.Caracteristicas = []binols.Characteristic{
		{Nombre: "M1", ByteOrder: "MSB_FIRST"},
		{Nombre: "M2", ByteOrder: "MSB_FIRST"},
	}
	g.sincronizarEndianDesdeEcu()
	if g.viewBigEnd {
		t.Fatalf("esperado viewBigEnd=false (LoHi) para mayoría MSB_FIRST sin A2L")
	}

	// 2. A2L sin BYTE_ORDER declarado: debe permanecer en LoHi (false) sin falso positivo
	dir := t.TempDir()
	pNoBO := filepath.Join(dir, "no_bo.a2l")
	_ = os.WriteFile(pNoBO, []byte(`/begin PROJECT P ""
  /begin MODULE M ""
    /begin CHARACTERISTIC C1 "Map" MAP 0x100 __UWORD_S 0 NO_COMPU_METHOD 0 100
    /end CHARACTERISTIC
  /end MODULE
/end PROJECT
`), 0644)
	a2lNoBO, err := leerA2l(pNoBO)
	if err != nil {
		t.Fatalf("leerA2l no_bo: %v", err)
	}
	g2 := &guiAppState{a2l: a2lNoBO, ecu: binols.EcuDesdeA2l(a2lNoBO), viewBigEnd: true}
	g2.sincronizarEndianDesdeEcu()
	if g2.viewBigEnd {
		t.Fatalf("esperado viewBigEnd=false (LoHi) cuando el A2L omite BYTE_ORDER")
	}

	// 3. A2L con MOD_COMMON BYTE_ORDER MSB_LAST explícito -> HiLo (true)
	pModBE := filepath.Join(dir, "mod_be.a2l")
	_ = os.WriteFile(pModBE, []byte(`/begin PROJECT P ""
  /begin MODULE M ""
    /begin MOD_COMMON ""
      BYTE_ORDER MSB_LAST
    /end MOD_COMMON
    /begin CHARACTERISTIC C1 "Map" MAP 0x100 __UWORD_S 0 NO_COMPU_METHOD 0 100
    /end CHARACTERISTIC
  /end MODULE
/end PROJECT
`), 0644)
	a2lModBE, err := leerA2l(pModBE)
	if err != nil {
		t.Fatalf("leerA2l mod_be: %v", err)
	}
	g3 := &guiAppState{a2l: a2lModBE, ecu: binols.EcuDesdeA2l(a2lModBE)}
	g3.sincronizarEndianDesdeEcu()
	if !g3.viewBigEnd {
		t.Fatalf("esperado viewBigEnd=true (HiLo) con MOD_COMMON BYTE_ORDER MSB_LAST")
	}

	// 4. A2L con CHARACTERISTIC BYTE_ORDER MSB_FIRST explícito -> LoHi (false)
	pCharLE := filepath.Join(dir, "char_le.a2l")
	_ = os.WriteFile(pCharLE, []byte(`/begin PROJECT P ""
  /begin MODULE M ""
    /begin CHARACTERISTIC C1 "Map" MAP 0x100 __UWORD_S 0 NO_COMPU_METHOD 0 100
      BYTE_ORDER MSB_FIRST
    /end CHARACTERISTIC
  /end MODULE
/end PROJECT
`), 0644)
	a2lCharLE, err := leerA2l(pCharLE)
	if err != nil {
		t.Fatalf("leerA2l char_le: %v", err)
	}
	g4 := &guiAppState{a2l: a2lCharLE, ecu: binols.EcuDesdeA2l(a2lCharLE), viewBigEnd: true}
	g4.sincronizarEndianDesdeEcu()
	if g4.viewBigEnd {
		t.Fatalf("esperado viewBigEnd=false (LoHi) con CHARACTERISTIC BYTE_ORDER MSB_FIRST")
	}
}

func TestI18nAll10LanguagesComplete(t *testing.T) {
	claves := []string{
		"unsaved_title", "unsaved_heading", "unsaved_body",
		"btn_save_exit", "btn_discard_exit", "btn_cancel", "btn_ok",
		"about_title", "about_body",
		"z_cells", "cell_hdr", "raw_lbl", "phys_lbl",
		"isolated_peaks", "suggest_transpose", "transposed",
		"range_z", "row_lbl", "scalar_1x1", "value_lbl", "curve_lbl",
		"axis_x_cols", "axis_y_rows", "view_updated",
		"hud_scale_z", "hud_cell", "hud_3d_hint",
	}
	prev := activeLang
	defer func() { activeLang = prev }()
	for _, lang := range supportedLangs {
		if lang.Code == "es" {
			continue
		}
		m, ok := i18nTable[lang.Code]
		if !ok {
			t.Fatalf("falta tabla i18n para idioma %q", lang.Code)
		}
		activeLang = lang.Code
		for _, k := range claves {
			if m[k] == "" {
				t.Errorf("idioma %q sin traducción para clave %q", lang.Code, k)
			}
			if got := tr(k, "FALLBACK_ES"); got == "FALLBACK_ES" {
				t.Errorf("idioma %q devolvió fallback ES para clave %q", lang.Code, k)
			}
		}
	}
}

func TestWinOLS5MathExpressionsFloatAndDiffOffset(t *testing.T) {
	// 1) Expresiones matemáticas WinOLS 5 en celda UWORD y FLOAT32
	raw := make([]byte, 256)
	binary.LittleEndian.PutUint16(raw[0x10:], 2000)
	binary.LittleEndian.PutUint32(raw[0x40:], math.Float32bits(1.00))
	aU16 := uint64(0x10)
	aF32 := uint64(0x40)
	ecu := &binols.Ecu{
		Nombre: "EXPR_TEST",
		Caracteristicas: []binols.Characteristic{
			{Nombre: "Boost", Address: &aU16, Format: binols.FormatUWord, ByteOrder: "MSB_FIRST", Dims: []int{1, 1}},
			{Nombre: "Lambda", Address: &aF32, Format: binols.FormatFloat, ByteOrder: "MSB_FIRST", Dims: []int{1, 1}},
		},
	}
	g := &guiAppState{
		ecu:        ecu,
		img:        binols.DesdeBin(raw, 0),
		imgOrig:    append([]byte(nil), raw...),
		selCharIdx: 0,
		tabActiva:  0,
	}

	g.aplicarValorEditadoTexto("+10%")
	if v, _ := binols.LeerValor(g.img, 0x10, binols.FormatUWord, "MSB_FIRST", 2); v.Entero != 2200 {
		t.Fatalf("+10%% sobre 2000 esperaba 2200, obtuvo %d", v.Entero)
	}
	g.aplicarValorEditadoTexto("-50")
	if v, _ := binols.LeerValor(g.img, 0x10, binols.FormatUWord, "MSB_FIRST", 2); v.Entero != 2150 {
		t.Fatalf("-50 sobre UWORD 2200 esperaba 2150, obtuvo %d", v.Entero)
	}
	g.aplicarValorEditadoTexto("*1.1")
	if v, _ := binols.LeerValor(g.img, 0x10, binols.FormatUWord, "MSB_FIRST", 2); v.Entero != 2365 {
		t.Fatalf("*1.1 sobre 2150 esperaba 2365, obtuvo %d", v.Entero)
	}
	g.aplicarValorEditadoTexto("=2500")
	if v, _ := binols.LeerValor(g.img, 0x10, binols.FormatUWord, "MSB_FIRST", 2); v.Entero != 2500 {
		t.Fatalf("=2500 esperaba 2500, obtuvo %d", v.Entero)
	}

	// Float32 con +5% y -=0.15
	g.selCharIdx = 1
	g.aplicarAjustePct(5.0)
	if v, _ := binols.LeerValor(g.img, 0x40, binols.FormatFloat, "MSB_FIRST", 4); math.Abs(v.Real-1.05) > 1e-4 {
		t.Fatalf("+5%% sobre Float32 1.00 esperaba 1.05, obtuvo %v", v.Real)
	}
	g.aplicarValorEditadoTexto("-=0.15")
	if v, _ := binols.LeerValor(g.img, 0x40, binols.FormatFloat, "MSB_FIRST", 4); math.Abs(v.Real-0.90) > 1e-4 {
		t.Fatalf("-=0.15 sobre Float32 1.05 esperaba 0.90, obtuvo %v", v.Real)
	}

	// 2) Auto-alineación de Diff Offset entre volcado parcial (4 KB) y volcado completo desplazado +0x4000 (20 KB)
	fullBoot := make([]byte, 0x5000)
	for i := range fullBoot {
		fullBoot[i] = byte((i*73 + i>>4 + 19) & 0xFF)
	}
	partialOBD := append([]byte(nil), fullBoot[0x4000:0x5000]...)
	partialOBD[0x200] ^= 0x55 // 1 byte modificado en el volcado parcial
	detectedOff := autoDetectarDiffOffset(partialOBD, fullBoot)
	if detectedOff != 0x4000 {
		t.Fatalf("autoDetectarDiffOffset esperaba +0x4000, obtuvo %+d (0x%X)", detectedOff, detectedOff)
	}
}
