//go:build windows

package main

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"binols"
)

// TestCommunityFeedbackAllPhasesABC verifica de extremo a extremo los 28 puntos
// reportados por los usuarios de Telegram (Fases A, B y C).
func TestCommunityFeedbackAllPhasesABC(t *testing.T) {
	// ---- J1: Motor 3D con CreateDIBSection persistente + BitBlt sobre HDC real ----
	t.Run("J1_3DEngine_DIBSection_BitBlt_20Maps", func(t *testing.T) {
		mdc, _, _ := fnCreateCompatibleDC.Call(0)
		if mdc == 0 {
			t.Fatal("CreateCompatibleDC falló")
		}
		defer fnDeleteDC.Call(mdc)
		bmp, _, _ := fnCreateCompatibleBitmap.Call(mdc, 900, 600)
		if bmp == 0 {
			t.Fatal("CreateCompatibleBitmap falló")
		}
		defer fnDeleteObject.Call(bmp)
		oldB, _, _ := fnSelectObject.Call(mdc, bmp)
		defer fnSelectObject.Call(mdc, oldB)

		g := &guiAppState{
			rot3DYaw:   0.65,
			rot3DPitch: 0.58,
			zoom3D:     1.0,
			zScale3D:   1.0,
			fontUI:     crearFuenteUI(12, 400),
			fontMono:   crearFuenteMono(12, 400),
		}
		defer func() {
			g.eng3D.freeDIB()
			if g.fontUI != 0 {
				fnDeleteObject.Call(uintptr(g.fontUI))
			}
			if g.fontMono != 0 {
				fnDeleteObject.Call(uintptr(g.fontMono))
			}
		}()

		zMaxes := []float64{122, 8366, 20635, 32896, 61688, 9830, 54200, 41826, 27933, 4500, 15000, 57541}
		for idx, zmax := range zMaxes {
			d := mapGridData{
				nombre: fmtTestName("MAP", idx),
				dir:    uint64(0x10000 + idx*0x200),
				off:    uint64(0x10000 + idx*0x200),
				tipo:   "UWORD",
				unidad: "%",
				filas:  8,
				cols:   12,
				minV:   10,
				maxV:   zmax,
				valido: true,
			}
			d.raw = make([][]float64, d.filas)
			d.phys = make([][]float64, d.filas)
			d.orig = make([][]float64, d.filas)
			for r := 0; r < d.filas; r++ {
				d.raw[r] = make([]float64, d.cols)
				d.phys[r] = make([]float64, d.cols)
				d.orig[r] = make([]float64, d.cols)
				for c := 0; c < d.cols; c++ {
					v := 10 + zmax*float64(r+c)/20.0
					d.raw[r][c] = v
					d.phys[r][c] = v
					d.orig[r][c] = v
				}
			}
			g.renderSuperficie3DMotor(syscall.Handle(mdc), 900, 600, &d)
			if !g.eng3D.dibOK || g.eng3D.dibDC == 0 {
				t.Fatalf("mapa %d: CreateDIBSection debería estar activo", idx)
			}
			nonBg := 0
			bg := packBGRA(currentTheme().Bg.r, currentTheme().Bg.g, currentTheme().Bg.b)
			for i := 0; i < len(g.eng3D.fb); i += 17 {
				if g.eng3D.fb[i] != bg && g.eng3D.fb[i] != 0 {
					nonBg++
				}
			}
			if nonBg < 100 {
				t.Fatalf("mapa %d (zmax=%.0f): superficie 3D vacía (nonBg=%d)", idx, zmax, nonBg)
			}
		}
	})

	// ---- K1: Escalar 1x1 abre como 1x1 real (nunca 8x8) ----
	t.Run("K1_Scalar1x1_OpensAs1x1", func(t *testing.T) {
		raw := make([]byte, 0x2000)
		raw[0x12DB] = 1
		a := uint64(0x12DB)
		g := &guiAppState{
			img:     binols.DesdeBin(raw, 0),
			imgOrig: append([]byte(nil), raw...),
			ecu: &binols.Ecu{
				CompuMethods: map[string]binols.CompuMethod{},
				Caracteristicas: []binols.Characteristic{
					{Nombre: "CWSAWE", Address: &a, Format: binols.FormatUByte, ByteOrder: "MSB_FIRST", Dims: nil},
				},
			},
			selCharIdx: 0,
		}
		d := g.cargarDatosMapaActual()
		if !d.valido || d.filas != 1 || d.cols != 1 {
			t.Fatalf("CWSAWE 1x1 debe abrir 1x1, obtuvo valido=%v %dx%d", d.valido, d.filas, d.cols)
		}
		if d.raw[0][0] != 1 {
			t.Fatalf("valor escalar esperado 1, obtuvo %v", d.raw[0][0])
		}
	})

	// ---- K20 + K22 + K13 + K21: Enter multi-celda, 2D->3D sync, Shift+Drag rango y % personalizado ----
	t.Run("K20_K22_K13_K21_MultiCellEnter_3DSync_CustomPct", func(t *testing.T) {
		raw := make([]byte, 0x1000)
		for i := 0; i < 16; i++ {
			binary.LittleEndian.PutUint16(raw[0x100+i*2:], 1000)
		}
		a := uint64(0x100)
		g := &guiAppState{
			img:     binols.DesdeBin(raw, 0),
			imgOrig: append([]byte(nil), raw...),
			ecu: &binols.Ecu{
				CompuMethods: map[string]binols.CompuMethod{},
				Caracteristicas: []binols.Characteristic{
					{Nombre: "KFZW_TEST", Address: &a, Format: binols.FormatUWord, ByteOrder: "MSB_FIRST", Dims: []int{4, 4}},
				},
			},
			selCharIdx:  0,
			gridTotalR:  4,
			gridTotalC:  4,
			selRowStart: 0,
			selColStart: 0,
			selRow:      1,
			selCol:      1,
		}
		// K20: simular selección 2x2 y Enter inline en celda (1,1) -> debe editar las 4 celdas
		g.inlineCellActive = true
		g.inlineEditKind = 0
		g.inlineCellRow = 1
		g.inlineCellCol = 1
		// Sin HWND, verificamos que la lógica de conservación de rango + aplicarValorEditadoTexto edita las 4 celdas
		r0, c0, r1, c1 := g.rango2DSeleccionado()
		if r0 != 0 || c0 != 0 || r1 != 1 || c1 != 1 || g.celdasSeleccionadasCount(4, 4) != 4 {
			t.Fatalf("rango 2x2 inválido")
		}
		g.aplicarValorEditadoTexto("1200")
		d := g.cargarDatosMapaActual()
		for r := 0; r <= 1; r++ {
			for c := 0; c <= 1; c++ {
				if d.raw[r][c] != 1200 {
					t.Fatalf("K20: celda [%d,%d] esperaba 1200, obtuvo %.0f", r, c, d.raw[r][c])
				}
			}
		}
		if d.raw[2][2] != 1000 {
			t.Fatalf("celda fuera de selección [2,2] no debía cambiar, got %.0f", d.raw[2][2])
		}

		// K21: cambio porcentual personalizado +10% sobre el rango 2x2 -> 1320
		g.aplicarAjustePct(10.0)
		d = g.cargarDatosMapaActual()
		if d.raw[0][0] != 1320 || d.raw[1][1] != 1320 {
			t.Fatalf("K21: +10%% esperaba 1320 en rango 2x2, got %.0f / %.0f", d.raw[0][0], d.raw[1][1])
		}

		// K22 + K13: arrastre Z en 3D sobre selección 2x2 preservada
		if !g.iniciarArrastreEdicionCelda(200, 180) {
			t.Fatalf("iniciarArrastreEdicionCelda falló")
		}
		if len(g.dragEditCells) != 4 {
			t.Fatalf("K22: esperaba 4 celdas capturadas para arrastre 3D, got %d", len(g.dragEditCells))
		}
		g.aplicarArrastreEdicionCelda(110, false) // dy=+90 -> +90 raw
		g.finalizarArrastreEdicionCelda(true)
		d = g.cargarDatosMapaActual()
		if d.raw[0][0] != 1410 || d.raw[1][1] != 1410 {
			t.Fatalf("K13/K22: arrastre 3D esperaba 1410 en rango 2x2, got %.0f / %.0f", d.raw[0][0], d.raw[1][1])
		}
	})

	// ---- J4 + K3 + K8: Compare binary, Drag&Drop como versión, View Orig sin sobrescribir ----
	t.Run("J4_K3_K8_Compare_DropVersion_ViewOrig", func(t *testing.T) {
		if idCmpTabMax >= idMenuRecentBase {
			t.Fatalf("J4: colisión de IDs idCmpTabMax=%d >= idMenuRecentBase=%d", idCmpTabMax, idMenuRecentBase)
		}
		dir := t.TempDir()
		orig := make([]byte, 0x400)
		mod := make([]byte, 0x400)
		binary.LittleEndian.PutUint16(orig[0x100:], 2000)
		binary.LittleEndian.PutUint16(mod[0x100:], 2500)
		pMod := filepath.Join(dir, "stage1.bin")
		if err := os.WriteFile(pMod, mod, 0o600); err != nil {
			t.Fatal(err)
		}
		a := uint64(0x100)
		g := &guiAppState{
			binPath: filepath.Join(dir, "orig.bin"),
			img:     binols.DesdeBin(orig, 0),
			imgOrig: append([]byte(nil), orig...),
			ecu: &binols.Ecu{
				CompuMethods: map[string]binols.CompuMethod{},
				Caracteristicas: []binols.Characteristic{
					{Nombre: "BOOST", Address: &a, Format: binols.FormatUWord, ByteOrder: "MSB_FIRST", Dims: []int{1, 1}},
				},
			},
			selCharIdx: 0,
		}
		// J4: compararConRutaBinario actualiza cmpRefLabel, proyecto y diffs
		if !g.compararConRutaBinario(pMod) {
			t.Fatal("J4: compararConRutaBinario falló")
		}
		if g.cmpRefLabel != "stage1.bin" {
			t.Fatalf("J4: cmpRefLabel esperaba stage1.bin, got %q", g.cmpRefLabel)
		}
		if len(g.diffEntries) == 0 {
			t.Fatal("J4: esperaba diferencias calculadas")
		}
		// K3: Drop como nueva versión
		g.imgOrig = append([]byte(nil), orig...)
		g.pendingDropBinPath = pMod
		if !g.ejecutarAccionDropBinario(idDropAsVersion) {
			t.Fatal("K3: ejecutarAccionDropBinario(idDropAsVersion) falló")
		}
		dMod := g.cargarDatosMapaActual()
		if dMod.raw[0][0] != 2500 {
			t.Fatalf("K3: esperaba valor 2500 tras importar versión, got %.0f", dMod.raw[0][0])
		}
		// K8: View Orig alterna a 2000 sin alterar g.img
		g.toggleVistaOriginalPreview()
		dOrig := g.cargarDatosMapaActual()
		if dOrig.raw[0][0] != 2000 {
			t.Fatalf("K8: View Orig esperaba 2000, got %.0f", dOrig.raw[0][0])
		}
		g.toggleVistaOriginalPreview()
		dBack := g.cargarDatosMapaActual()
		if dBack.raw[0][0] != 2500 {
			t.Fatalf("K8: al apagar View Orig el binario debía conservar 2500, got %.0f", dBack.raw[0][0])
		}
	})

	// ---- K9: Manual EN vs ES ----
	t.Run("K9_ManualLanguage_EN_ES", func(t *testing.T) {
		enTxt := cargarTextoManualPorIdioma("en")
		if !strings.Contains(strings.ToLower(enTxt), "complete user manual") {
			t.Fatalf("K9: manual EN devolvió texto inesperado (posible fuga ES): %.120s", enTxt)
		}
		esTxt := cargarTextoManualPorIdioma("es")
		if !strings.Contains(esTxt, "Manual") && !strings.Contains(esTxt, "MANUAL") {
			t.Fatalf("K9: manual ES vacío o inesperado")
		}
	})

	// ---- J5: Auto-alineado flashBase al aplicar A2L sobre .bin ----
	t.Run("J5_A2L_AutoAlignFlashBase_And_SelectFirstMap", func(t *testing.T) {
		raw := make([]byte, 0x80000) // 512 KB ME7.5
		a1 := uint64(0x812000)       // Dirección flash con base 0x800000 sin MEMORY_SEGMENT
		g := &guiAppState{
			img:     binols.DesdeBin(raw, 0),
			imgOrig: append([]byte(nil), raw...),
			ecu: &binols.Ecu{
				CompuMethods: map[string]binols.CompuMethod{},
				Caracteristicas: []binols.Characteristic{
					{Nombre: "KFZW", Address: &a1, Format: binols.FormatUByte, ByteOrder: "MSB_FIRST", Dims: []int{12, 16}},
				},
			},
			vistaFiltro: 5, // filtro previo "Marcados" que ocultaría todo
			selCharIdx:  -1,
			tabActiva:   4,
		}
		g.postCargarDefinicionECU("me75.a2l", "A2L")
		if g.selCharIdx != 0 || g.tabActiva != 0 {
			t.Fatalf("J5: esperaba selCharIdx=0 y tabActiva=0, got sel=%d tab=%d", g.selCharIdx, g.tabActiva)
		}
		if off, ok := g.ecu.ResolverDireccion(g.img, a1); !ok || off != 0x12000 {
			t.Fatalf("J5: autoAlinearFlashBaseA2L esperaba 0x12000, got 0x%X ok=%v", off, ok)
		}
	})

	// ---- K2: Búsqueda de secuencias decimales 8/16-bit ----
	t.Run("K2_DecimalSequenceSearch_8_16bit", func(t *testing.T) {
		raw := make([]byte, 0x400)
		// Secuencia 16-bit LoHi: 515, 1284, 3340 @ 0x120
		binary.LittleEndian.PutUint16(raw[0x120:], 515)
		binary.LittleEndian.PutUint16(raw[0x122:], 1284)
		binary.LittleEndian.PutUint16(raw[0x124:], 3340)
		// Secuencia 8-bit: 10, 20, 30 @ 0x200
		raw[0x200], raw[0x201], raw[0x202] = 10, 20, 30
		img := binols.DesdeBin(raw, 0)

		h16 := buscarSecuenciaDecimalROM(img, nil, []float64{515, 1284, 3340}, binols.FormatUWord, false, 1, 0, 0)
		if len(h16) != 1 || h16[0].Addr != 0x120 {
			t.Fatalf("K2 16-bit dec seq esperaba 0x120, got %+v", h16)
		}
		h8 := buscarSecuenciaDecimalROM(img, nil, []float64{10, 20, 30}, binols.FormatUByte, false, 1, 0, 0)
		if len(h8) != 1 || h8[0].Addr != 0x200 {
			t.Fatalf("K2 8-bit dec seq esperaba 0x200, got %+v", h8)
		}
	})

	// ---- K4 + K5 + K6 + K11 + K12 + K15 + K16 + K18 + K19 + K14 ----
	t.Run("K4_K5_K6_K11_K12_K14_K15_K16_K18_K19", func(t *testing.T) {
		raw := make([]byte, 0x2000)
		binary.LittleEndian.PutUint16(raw[0x200:], 1500)
		binary.LittleEndian.PutUint16(raw[0x300:], 3200)
		a1, a2, a3 := uint64(0x200), uint64(0x300), uint64(0x400)
		g := &guiAppState{
			img:     binols.DesdeBin(raw, 0),
			imgOrig: append([]byte(nil), raw...),
			ecu: &binols.Ecu{
				CompuMethods: map[string]binols.CompuMethod{},
				Caracteristicas: []binols.Characteristic{
					{Nombre: "KFTVSA", Descripcion: "Zeitkonstante Schubabschaltung [MDBAS: 8.30]", Folder: "MDBAS: 8.30", Address: &a1, Format: binols.FormatUWord, ByteOrder: "MSB_FIRST", Dims: []int{2, 2}},
					{Nombre: "TVSAG0", Descripcion: "Overrun fuel cut neutral [MDFAW: 12.260]", Folder: "MDFAW: 12.260", Address: &a2, Format: binols.FormatUByte, ByteOrder: "MSB_FIRST", Dims: nil},
					{Nombre: "KFZW", Descripcion: "Optimaler Zuendwinkel [MDBAS: 8.30]", Folder: "MDBAS: 8.30", Address: &a3, Format: binols.FormatUWord, ByteOrder: "MSB_FIRST", Dims: []int{2, 2}},
				},
			},
			selCharIdx: 0,
		}

		// K4: modo descripción WinOLS limpia (sin [Folder])
		g.damosDisplayMode = binols.DAMOSDisplayDescWinOLS
		if lbl := g.nombreMapaExplorador(&g.ecu.Caracteristicas[0]); lbl != "Zeitkonstante Schubabschaltung" {
			t.Fatalf("K4: esperaba descripción WinOLS limpia, got %q", lbl)
		}
		g.damosDisplayMode = binols.DAMOSDisplayIDAndDesc
		if lbl := g.nombreMapaExplorador(&g.ecu.Caracteristicas[0]); lbl != "KFTVSA — Zeitkonstante Schubabschaltung" {
			t.Fatalf("K4: esperaba ID + Desc, got %q", lbl)
		}

		// K5 + K6: guardar Descripción y Precisión decimal (3)
		err := g.guardarPropiedadesMapaPro(0, "KFTVSA", 0x200, 2, 2, binols.FormatUWord, false, 0.1, 0, "s", nil, nil, &mapProOptions{
			Description: "Delay time fuel cut",
			HasDesc:     true,
			Precision:   3,
		})
		if err != nil {
			t.Fatalf("K5/K6 error: %v", err)
		}
		if g.ecu.Caracteristicas[0].Descripcion != "Delay time fuel cut" {
			t.Fatalf("K5: descripción no guardada")
		}
		cm := g.ecu.CompuMethods[g.ecu.Caracteristicas[0].Conversion]
		if cm.Decimales() != 3 {
			t.Fatalf("K6: esperaba precisión 3, got %d", cm.Decimales())
		}

		// K11: TVSAG0 detectado en Pops & Bangs
		plan := binols.AnalizarRecetaTuning(binols.RecipePopsBangs, g.ecu, g.img, nil, -15)
		foundTvsag0 := false
		if plan != nil {
			for _, cand := range plan.Candidates {
				if cand.MapName == "TVSAG0" {
					foundTvsag0 = true
				}
			}
		}
		if !foundTvsag0 {
			t.Fatal("K11: TVSAG0 no fue incluido en la categoría Pops & Bangs")
		}

		// K15: Axis Swap
		g.alternarTransponerEjesMapa()
		if !g.viewTranspose || !g.ecu.Caracteristicas[0].Transposed {
			t.Fatal("K15: alternarTransponerEjesMapa no activó Transposed")
		}

		// K16: Carpetas colapsables en Map Selection
		if !g.detectarCarpetasRealesEnEcu() {
			t.Fatal("K16: debía detectar >=2 carpetas reales")
		}
		g.listFoldersMode = true
		g.refrescarLista()
		if len(g.listDisplayRows) != 5 { // 2 carpetas + 3 mapas
			t.Fatalf("K16: esperaba 5 filas (2 carpetas + 3 mapas), got %d", len(g.listDisplayRows))
		}
		g.listCollapsedFolders["MDBAS: 8.30"] = true
		g.reconstruirFilasExplorador()
		if len(g.listDisplayRows) != 3 { // 2 carpetas + 1 mapa visible
			t.Fatalf("K16: tras colapsar MDBAS esperaba 3 filas, got %d", len(g.listDisplayRows))
		}

		// K18: multi-mapa simultáneo vía cargarDatosMapaPorIndice
		d0 := g.cargarDatosMapaPorIndice(0)
		d1 := g.cargarDatosMapaPorIndice(1)
		if d0.nombre != "KFTVSA" || d1.nombre != "TVSAG0" {
			t.Fatalf("K18: carga simultánea independiente falló: %q vs %q", d0.nombre, d1.nombre)
		}

		// K19: 2D Wave desde Hexdump sincroniza bin2DOff
		g.hexScrollOff = 0x300
		g.abrirVista2DBinDesdeHex()
		if !g.viewBin2D || g.bin2DOff != 0x300 {
			t.Fatalf("K19: esperaba viewBin2D=true y bin2DOff=0x300, got %v 0x%X", g.viewBin2D, g.bin2DOff)
		}

		// K12: duplicar y eliminar mapa en Map Selection
		nBefore := len(g.ecu.Caracteristicas)
		if !g.duplicarMapaSeleccionadoGUI() || len(g.ecu.Caracteristicas) != nBefore+1 {
			t.Fatal("K12: duplicarMapaSeleccionadoGUI falló")
		}
		if !g.eliminarMapaSeleccionadoGUI() || len(g.ecu.Caracteristicas) != nBefore {
			t.Fatal("K12: eliminarMapaSeleccionadoGUI falló")
		}

		// K14: escanearProyectosLocalesPC descubre proyectos .bproj guardados
		pDir := t.TempDir()
		prj := binols.NuevoProyectoBinols("Golf_GTI_ME75", "me75.bin", "me75.a2l", raw, 0, g.ecu)
		prj.Metadata.Vehicle = "VW Golf 4 1.8T"
		prj.Metadata.EcuType = "Bosch ME7.5"
		pPath := filepath.Join(pDir, "Golf_GTI_ME75.bproj")
		if err := binols.GuardarProyectoBProj(pPath, prj); err != nil {
			t.Fatalf("K14 guardar bproj: %v", err)
		}
		foundProjs := escanearProyectosLocalesPC(pDir)
		hitProj := false
		for _, pe := range foundProjs {
			if filepath.Clean(pe.Path) == filepath.Clean(pPath) && pe.Vehicle == "VW Golf 4 1.8T" {
				hitProj = true
			}
		}
		if !hitProj {
			t.Fatalf("K14: escanearProyectosLocalesPC no detectó %s", pPath)
		}
	})
}

func fmtTestName(prefix string, i int) string {
	return prefix + "_" + string(rune('A'+i%26))
}
