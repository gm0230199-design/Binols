//go:build windows

package main

import (
	"bytes"
	"errors"
	"testing"

	"binols"
)

func TestRiskyChangeGateAndAtomicRollback(t *testing.T) {
	if requiereCompuertaTextoRisky(10, 2, false) {
		t.Errorf("10 mapas y 2 DTCs no deberían exigir compuerta escrita")
	}
	if !requiereCompuertaTextoRisky(51, 0, false) {
		t.Errorf(">50 mapas debe exigir compuerta escrita")
	}
	if !requiereCompuertaTextoRisky(1, 11, false) {
		t.Errorf(">10 DTCs debe exigir compuerta escrita")
	}
	if !validarPalabraCompuertaRisky(" aplicar ", "APLICAR") {
		t.Errorf("validarPalabraCompuertaRisky debe ignorar espacios y mayúsculas")
	}
	if validarPalabraCompuertaRisky("NO", "APLICAR") {
		t.Errorf("validarPalabraCompuertaRisky aceptó palabra incorrecta")
	}

	// Probar rollback atómico cuando falla una operación a mitad de escritura
	orig := []byte{0x10, 0x20, 0x30, 0x40, 0x50, 0x60, 0x70, 0x80}
	g := &guiAppState{
		imgOrig: append([]byte(nil), orig...),
		img: &binols.MemoryImage{
			Segmentos: []binols.Segmento{{Inicio: 0x1000, Bytes: append([]byte(nil), orig...)}},
		},
	}

	errBoom := errors.New("simulated write failure")
	err := g.ejecutarTransaccionConRollback("BulkTestFail", true, func(report func(pct int, step string) bool) error {
		_ = g.img.Write(0x1000, []byte{0xFF, 0xEE, 0xDD})
		return errBoom
	})
	if !errors.Is(err, errBoom) {
		t.Fatalf("esperado errBoom, obtenido %v", err)
	}
	if !bytes.Equal(g.img.ABin(), orig) {
		t.Fatalf("rollback atómico falló: got=%X want=%X", g.img.ABin(), orig)
	}

	// Probar transacción exitosa con snapshot automático en .bproj y registro Undo
	err = g.ejecutarTransaccionConRollback("BulkTestOK", true, func(report func(pct int, step string) bool) error {
		return g.img.Write(0x1002, []byte{0x99, 0xAA})
	})
	if err != nil {
		t.Fatalf("transacción exitosa devolvió error: %v", err)
	}
	if g.proyecto == nil || len(g.proyecto.Versions) < 2 {
		t.Fatalf("se esperaba auto-snapshot creado en .bproj")
	}
	g.deshacer()
	if !bytes.Equal(g.img.ABin(), orig) {
		t.Fatalf("Ctrl+Z tras transacción no restauró bytes originales: got=%X", g.img.ABin())
	}
	g.limpiarAutosaveActual()
}

func TestCommandPaletteFuzzyAndHexJump(t *testing.T) {
	addr := uint64(0x1A240)
	g := &guiAppState{
		imgOrig: make([]byte, 0x20000),
		img: &binols.MemoryImage{
			Segmentos: []binols.Segmento{{Inicio: 0, Bytes: make([]byte, 0x20000)}},
		},
		ecu: &binols.Ecu{
			Caracteristicas: []binols.Characteristic{
				{Nombre: "KF_MIRL_01_A", Address: &addr, Dims: []int{16, 16}, Unit: "%"},
			},
		},
	}

	all := g.construirCatalogoPaletaComandos()
	if len(all) < 30 {
		t.Fatalf("catálogo de paleta demasiado pequeño: %d", len(all))
	}

	// Búsqueda sin separadores '_' debe encontrar KF_MIRL_01_A en primer lugar
	resMap := g.filtrarCatalogoPaleta(all, "kfmirl01a")
	if len(resMap) == 0 || resMap[0].Category != "MAP" || resMap[0].Title != "KF_MIRL_01_A" {
		t.Fatalf("búsqueda difusa sin separadores 'kfmirl01a' falló: %+v", resMap)
	}

	// Salto Hex directo con prefijo 0x
	resHex := g.filtrarCatalogoPaleta(all, "0x1A240")
	if len(resHex) == 0 || resHex[0].Category != "HEX" || resHex[0].Addr != 0x1A240 {
		t.Fatalf("salto directo '0x1A240' en paleta falló: %+v", resHex)
	}
}

func TestPortableThemeImportBThemeAndRX14ThemeAndHeatmaps(t *testing.T) {
	prevID := activeThemeID
	prevCfg := activeUIConfig
	prevCustom := append([]guiTheme(nil), customUserThemes...)
	defer func() {
		activeThemeID = prevID
		activeUIConfig = prevCfg
		customUserThemes = prevCustom
	}()

	// Simular esquema JSON externo estilo .rx14theme con mapa palette + heatmap + waveStyle
	rxJSON := []byte(`{
		"name": "Cyber Telemetry Pro",
		"palette": {
			"window": "#0B0F17",
			"base": "#121824",
			"alternateBase": "#1A2233",
			"border": "#2D3B55",
			"text": "#E6EDF3",
			"disabledText": "#7D8590",
			"highlight": "#00E5FF"
		},
		"heatmap": {
			"cold": "#002244",
			"mid": "#00AA88",
			"hot": "#FF3366"
		},
		"waveStyle": "area"
	}`)

	tf, gt, err := ParsearArchivoTemaPortable(rxJSON)
	if err != nil {
		t.Fatalf("ParsearArchivoTemaPortable(.rx14theme) falló: %v", err)
	}
	if gt.Name != "Cyber Telemetry Pro" || gt.Accent.r != 0x00 || gt.Accent.g != 0xE5 || gt.Accent.b != 0xFF {
		t.Fatalf("colores importados inesperados: %+v", gt)
	}
	if tf.HeatmapPalette != "custom" || tf.WaveStyle2D != "area" {
		t.Fatalf("metadatos heatmap/wave inesperados: %+v", tf)
	}

	registerOrUpdateCustomTheme(gt)
	activeThemeID = gt.ID
	if currentTheme().Name != "Cyber Telemetry Pro" {
		t.Fatalf("currentTheme() no resolvió tema personalizado registrado: %+v", currentTheme())
	}

	// Verificar las 5 paletas térmicas en colorMapaCalor
	activeUIConfig.HeatmapPalette = "viridis"
	vr, vg, vb := colorMapaCalor(1.0)
	if vr != 0xFD || vg != 0xE7 || vb != 0x25 {
		t.Errorf("viridis(1.0) inesperado: (%02X,%02X,%02X)", vr, vg, vb)
	}
	activeUIConfig.HeatmapPalette = "custom"
	activeUIConfig.CustomHeatCold = [3]uint8{0x01, 0x02, 0x03}
	activeUIConfig.CustomHeatMid = [3]uint8{0x40, 0x50, 0x60}
	activeUIConfig.CustomHeatHot = [3]uint8{0xFE, 0xDC, 0xBA}
	cr0, cg0, cb0 := colorMapaCalor(0.0)
	cr1, cg1, cb1 := colorMapaCalor(1.0)
	if cr0 != 0x01 || cg0 != 0x02 || cb0 != 0x03 || cr1 != 0xFE || cg1 != 0xDC || cb1 != 0xBA {
		t.Errorf("custom heatmap stops no aplicados: 0=(%02X,%02X,%02X) 1=(%02X,%02X,%02X)", cr0, cg0, cb0, cr1, cg1, cb1)
	}
}
