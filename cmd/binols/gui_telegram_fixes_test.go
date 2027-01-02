//go:build windows

package main

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"binols"
)

// Verifica que guardar un archivo .bak nunca sobreescribe el mismo archivo como copia de seguridad.
func TestTelegram_WithExtensionBakDoesNotClobberBak(t *testing.T) {
	if got := withExtensionBak(`C:\ecus\read.bin`); got != `C:\ecus\read.bak` {
		t.Fatalf("read.bin -> esperado read.bak, obtenido %q", got)
	}
	if got := withExtensionBak(`C:\ecus\read.bak`); got != `C:\ecus\read.bak.bak` {
		t.Fatalf("read.bak -> esperado read.bak.bak, obtenido %q", got)
	}
	if got := withExtensionBak(`C:\ecus\READ.BAK`); got != `C:\ecus\READ.BAK.bak` {
		t.Fatalf("READ.BAK -> esperado READ.BAK.bak, obtenido %q", got)
	}
}

// Verifica que Phys esté activo por defecto en nuevas sesiones y pestañas de proyecto (kapsel).
func TestTelegram_DefaultViewPhysTrue(t *testing.T) {
	g := &guiAppState{}
	g.initWorkspaceTabs()
	if len(g.wsTabs) != 1 || !g.wsTabs[0].viewPhys {
		t.Fatalf("la pestaña inicial debe tener viewPhys=true por defecto")
	}
	g.nuevaPestanaProyecto()
	if !g.viewPhys {
		t.Fatalf("nuevaPestanaProyecto debe activar viewPhys=true por defecto")
	}
	if !g.wsTabs[g.wsActiveTab].viewPhys {
		t.Fatalf("docSession recién creado debe tener viewPhys=true")
	}
}

// Verifica que la selección en Gráfica 2D use las columnas reales del mapa (chart2DCols=20)
// y no las columnas recortadas del viewport de Tabla 2D (gridCols=10) — bug kapsel 30 dic.
func TestTelegram_Chart2DHitTestLargeMapNoOffset(t *testing.T) {
	g := &guiAppState{
		chart2DPlotL: 100,
		chart2DPlotW: 1016, // inner = 1000px (108..1108)
		chart2DCols:  20,
		gridTotalC:   20,
		gridCols:     10, // viewport truncado en Tabla 2D
	}
	if c := g.chart2DColFromX(108); c != 0 {
		t.Fatalf("borde izquierdo esperado col 0, obtenido %d", c)
	}
	if c := g.chart2DColFromX(1108); c != 19 {
		t.Fatalf("borde derecho esperado col 19, obtenido %d", c)
	}
	// Punto medio exacto -> col 9 o 10 (antes habría devuelto 5 por usar gridCols=10)
	mid := g.chart2DColFromX(608)
	if mid < 9 || mid > 10 {
		t.Fatalf("centro esperado col 9..10 en mapa 20 cols, obtenido %d", mid)
	}
}

// Verifica que el buffer 2D HD (CreateDIBSection) se asigne y libere limpiamente en Win10/11.
func TestTelegram_Chart2DDIBSectionLifecycle(t *testing.T) {
	var buf chart2DBuffer
	buf.ensure(320, 200)
	defer buf.freeDIB()
	if buf.w != 320 || buf.h != 200 || len(buf.pixels) != 320*200 || !buf.dibOK {
		t.Fatalf("dimensiones DIB 2D inesperadas: %dx%d len=%d dibOK=%v", buf.w, buf.h, len(buf.pixels), buf.dibOK)
	}
	buf.clear(0x11, 0x22, 0x33)
	wantPx := uint32(0xFF112233)
	if buf.pixels[0] != wantPx {
		t.Fatalf("pixel BGRA tras clear inesperado: got 0x%08X want 0x%08X", buf.pixels[0], wantPx)
	}
}

// Verifica que cambiar de versión en .bproj actualice Map Selection (filtradas + resaltado de mapas modificados).
func TestTelegram_VersionSwitchUpdatesMapSelectionAndModCache(t *testing.T) {
	orig := make([]byte, 256)
	for i := range orig {
		orig[i] = 10
	}
	mod := append([]byte(nil), orig...)
	mod[0x40] = 99 // solo MapB modificado

	a1, a2 := uint64(0x10), uint64(0x40)
	ecu := &binols.Ecu{
		Nombre: "VerTest",
		Caracteristicas: []binols.Characteristic{
			{Nombre: "MapA", Address: &a1, Format: binols.FormatUByte, Dims: []int{2, 2}},
			{Nombre: "MapB", Address: &a2, Format: binols.FormatUByte, Dims: []int{2, 2}},
		},
	}
	proj := binols.NuevoProyectoBinols("VerTest", "test.bin", "bin", orig, 0, ecu)
	proj.AgregarVersion("Stage1", "mod MapB", mod)

	g := &guiAppState{
		ecu:         ecu,
		img:         &binols.MemoryImage{Segmentos: []binols.Segmento{{Inicio: 0, Bytes: append([]byte(nil), orig...)}}},
		imgOrig:     orig,
		proyecto:    proj,
		vistaFiltro: 4, // Filtro "Modificados"
		selCharIdx:  0,
	}
	g.refrescarLista()
	if len(g.filtradas) != 0 {
		t.Fatalf("en versión Original se esperaban 0 mapas modificados, obtenidos %d", len(g.filtradas))
	}
	if g.mapaModificadoEnLista(1) {
		t.Fatalf("MapB no debería figurar modificado en Original")
	}

	// Cambiar a versión Stage1 -> debe refrescar filtradas automáticamente y marcar MapB como modificado
	g.cambiarVersionProyectoGUI(1)
	if len(g.filtradas) != 1 || g.filtradas[0] != 1 {
		t.Fatalf("tras cambiar a Stage1, Map Selection (Modificados) debe mostrar [1], obtenido %v", g.filtradas)
	}
	if !g.mapaModificadoEnLista(1) || g.mapaModificadoEnLista(0) {
		t.Fatalf("estado modificado en lista incorrecto: MapA=%v MapB=%v", g.mapaModificadoEnLista(0), g.mapaModificadoEnLista(1))
	}

	// Volver a Original -> debe limpiar modificados automáticamente
	g.cambiarVersionProyectoGUI(0)
	if len(g.filtradas) != 0 || g.mapaModificadoEnLista(1) {
		t.Fatalf("al volver a Original deben desaparecer los modificados: filtradas=%v mod1=%v", g.filtradas, g.mapaModificadoEnLista(1))
	}
}

// Verifica toggle 2D<->3D, tamaño de texto hasta 75%, tamaño de celda 75%..120% y fondo 2D/3D (workshop/off/custom).
func TestTelegram_Toggle2D3D_Scales_And_CustomBg(t *testing.T) {
	prevCfg := activeUIConfig
	defer func() {
		activeUIConfig = prevCfg
		invalidateWorkshopBgCache()
	}()

	// Escala de texto por debajo de 90% (hasta 70..75%)
	if got := normalizeTextScalePct(75); got != 75 {
		t.Fatalf("TextScalePct 75 esperado, obtenido %d", got)
	}
	if got := normalizeTextScalePct(50); got != 70 {
		t.Fatalf("TextScalePct clamp mínimo 70 esperado, obtenido %d", got)
	}
	activeUIConfig.TextScalePct = 75
	if px := uiFontPx(10); px != 8 {
		t.Fatalf("uiFontPx(10) a 75%% esperado 8, obtenido %d", px)
	}

	// Tamaño de celda 75%..120%
	if got := normalizeMapCellScalePct(75); got != 75 {
		t.Fatalf("MapCellScalePct 75 esperado, obtenido %d", got)
	}
	if got := normalizeMapCellScalePct(0); got != 100 {
		t.Fatalf("MapCellScalePct default 100 esperado, obtenido %d", got)
	}
	activeUIConfig.MapCellScalePct = 75
	if s := effectiveMapCellScale(); s != 0.75 {
		t.Fatalf("effectiveMapCellScale esperado 0.75, obtenido %v", s)
	}

	// Toggle rápido 2D <-> 3D recordando la última vista 2D
	g := &guiAppState{tabActiva: 1, last2DTab: 1}
	g.toggleVista2D3D()
	if g.tabActiva != 2 {
		t.Fatalf("toggleVista2D3D desde Gráfica 2D debe ir a tab 2 (3D), obtenido %d", g.tabActiva)
	}
	g.toggleVista2D3D()
	if g.tabActiva != 1 {
		t.Fatalf("toggleVista2D3D desde 3D debe volver a tab 1 (última 2D), obtenido %d", g.tabActiva)
	}

	// Fondo 2D/3D: off / workshop / custom PNG
	activeUIConfig.Bg2D3DMode = "off"
	g.hideWorkshopBg3D = false
	if bg2D3DEnabled(g) {
		t.Fatalf("con Bg2D3DMode=off el fondo debe estar desactivado")
	}

	tmpPng := filepath.Join(t.TempDir(), "custom_bg.png")
	im := image.NewRGBA(image.Rect(0, 0, 16, 16))
	for y := 0; y < 16; y++ {
		for x := 0; x < 16; x++ {
			im.Set(x, y, color.RGBA{40, 80, 120, 255})
		}
	}
	f, err := os.Create(tmpPng)
	if err != nil {
		t.Fatalf("creando png temporal: %v", err)
	}
	if err := png.Encode(f, im); err != nil {
		t.Fatalf("codificando png: %v", err)
	}
	_ = f.Close()

	activeUIConfig.Bg2D3DMode = "custom"
	activeUIConfig.Bg2D3DImagePath = tmpPng
	invalidateWorkshopBgCache()
	if !bg2D3DEnabled(g) {
		t.Fatalf("con Bg2D3DMode=custom el fondo debe estar habilitado")
	}
	bg := getWorkshopBg3D(64, 48, rgbColor{0x12, 0x16, 0x1F})
	if len(bg) != 64*48 {
		t.Fatalf("imagen personalizada de fondo 2D/3D no cargó correctamente: len=%d", len(bg))
	}
}

// Verifica cobertura i18n completa en los 36 idiomas y presencia de .mpc/.fls/.bak en filtros.
func TestTelegram_AllNewI18nKeysAndFiltersIn36Langs(t *testing.T) {
	keys := []string{
		"err_open_fmt", "ui_cell_size_lbl", "ui_bg2d3d_lbl",
		"bg2d3d_workshop", "bg2d3d_off", "bg2d3d_custom",
		"flt_images", "dlg_select_bg_img", "m_toggle_2d3d",
		"m_bg2d3d_toggle", "m_bg2d3d_custom", "tip_toggle_2d3d", "tip_view_orig",
		"ecu_id_card_title", "ecu_id_mcu", "ecu_id_desc", "ecu_id_hw",
		"ecu_id_sw", "ecu_id_sw_upg", "ecu_id_spare", "ecu_id_variant", "ecu_id_vin",
	}
	for _, lang := range supportedLangs {
		tbl := i18nTable[lang.Code]
		for _, k := range keys {
			if strings.TrimSpace(tbl[k]) == "" {
				t.Errorf("clave i18n faltante %q en idioma %s", k, lang.Code)
			}
		}
		for _, fk := range []string{"flt_ecu_imgs", "flt_ecu_bin"} {
			v := strings.ToLower(tbl[fk])
			for _, ext := range []string{".mpc", ".fls", ".bak"} {
				if !strings.Contains(v, ext) {
					t.Errorf("filtro %q en idioma %s no incluye %s: %q", fk, lang.Code, ext, v)
				}
			}
		}
	}
}
