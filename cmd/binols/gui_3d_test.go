//go:build windows

package main

import (
	"syscall"
	"testing"
	"time"
	"unsafe"
)

func TestEngine3DZBufferOcclusionYGouraud(t *testing.T) {
	var eng engine3D
	eng.ensure(120, 120)
	bg := packBGRA(0x11, 0x14, 0x1A)
	eng.clear(bg)

	// Triángulo lejano (z=3.0, rojo)
	far0 := triVert{sx: 20, sy: 20, sz: 3.0, r: 255, g: 0, b: 0, zNorm: 0.2}
	far1 := triVert{sx: 100, sy: 20, sz: 3.0, r: 255, g: 0, b: 0, zNorm: 0.2}
	far2 := triVert{sx: 60, sy: 100, sz: 3.0, r: 255, g: 0, b: 0, zNorm: 0.2}
	eng.rasterTri(far0, far1, far2, false)

	// Triángulo cercano (z=1.5, gradiente azul->verde)
	near0 := triVert{sx: 35, sy: 30, sz: 1.5, r: 0, g: 0, b: 255, zNorm: 0.5}
	near1 := triVert{sx: 85, sy: 30, sz: 1.5, r: 0, g: 255, b: 0, zNorm: 0.8}
	near2 := triVert{sx: 60, sy: 80, sz: 1.5, r: 0, g: 255, b: 255, zNorm: 0.9}
	eng.rasterTri(near0, near1, near2, false)

	// El centro (60, 50) debe pertenecer al triángulo cercano (sin rojo, con verde/azul)
	px := eng.fb[50*120+60]
	r := uint8((px >> 16) & 0xFF)
	g := uint8((px >> 8) & 0xFF)
	b := uint8(px & 0xFF)
	if r != 0 || (g == 0 && b == 0) {
		t.Fatalf("Z-Buffer falló en (60,50): esperado azul/verde sin rojo, got RGB(%d,%d,%d)", r, g, b)
	}

	// Un punto fuera del cercano pero dentro del lejano (30, 25) debe ser rojo
	pxFar := eng.fb[25*120+30]
	rFar := uint8((pxFar >> 16) & 0xFF)
	if rFar < 200 {
		t.Fatalf("Triángulo lejano no visible en (30,25): R=%d", rFar)
	}
	// Verificar drawLineZ (delante del Z-Buffer se dibuja, detrás queda oculta)
	eng.drawLineZ(10, 10, 0.5, 110, 10, 0.5, 0x38, 0xBD, 0xF8, 1.0, 0.0)
	pxLine := eng.fb[10*120+60]
	if pxLine != packBGRA(0x38, 0xBD, 0xF8) {
		t.Fatalf("drawLineZ delante del Z-Buffer no pintó pixel esperado en (60,10): 0x%08X", pxLine)
	}
	// Línea detrás del triángulo cercano (z=5.0 > 1.5) en (60,50) NO debe sobrescribir el triángulo cercano
	before := eng.fb[50*120+60]
	eng.drawLineZ(40, 50, 5.0, 80, 50, 5.0, 0xFF, 0xFF, 0x00, 1.0, 0.0)
	if eng.fb[50*120+60] != before {
		t.Fatalf("drawLineZ detrás del Z-Buffer sobrescribió pixel más cercano!")
	}
}

func TestEngine3DPickingYRendimiento32x32(t *testing.T) {
	var eng engine3D
	eng.pickVerts = []pick3DVert{
		{x: 100, y: 100, z: 2.5, row: 1, col: 2},
		{x: 105, y: 102, z: 1.4, row: 3, col: 4}, // más cercano en Z
		{x: 200, y: 200, z: 2.0, row: 7, col: 7},
	}
	r, c, ok := eng.pickCelda3D(104, 101)
	if !ok || r != 3 || c != 4 {
		t.Fatalf("Picking 3D esperaba (3,4), got (%d,%d,ok=%v)", r, c, ok)
	}
	if _, _, okFar := eng.pickCelda3D(400, 400); okFar {
		t.Fatalf("Picking 3D no debería acertar fuera del radio")
	}

	// Rendimiento real de rasterización 32x32 (1,922 triángulos en viewport 800x500)
	eng.ensure(800, 500)
	t0 := time.Now()
	eng.clear(packBGRA(0x11, 0x14, 0x1A))
	for row := 0; row < 31; row++ {
		for col := 0; col < 31; col++ {
			x := float64(100 + col*18)
			y := float64(60 + row*12)
			v00 := triVert{sx: x, sy: y, sz: 2.0, r: 40, g: 140, b: 220, zNorm: 0.3}
			v10 := triVert{sx: x + 18, sy: y, sz: 2.0, r: 80, g: 200, b: 140, zNorm: 0.5}
			v11 := triVert{sx: x + 18, sy: y + 12, sz: 1.9, r: 240, g: 160, b: 40, zNorm: 0.8}
			v01 := triVert{sx: x, sy: y + 12, sz: 1.95, r: 220, g: 80, b: 60, zNorm: 0.6}
			eng.rasterTri(v00, v10, v11, true)
			eng.rasterTri(v00, v11, v01, true)
		}
	}
	dt := time.Since(t0)
	t.Logf("Rasterización 32x32 (1922 tris, 800x500, Z-Buf+Gouraud+Isolines): %v", dt)
	if dt > 250*time.Millisecond {
		t.Fatalf("Rendimiento 3D demasiado lento: %v", dt)
	}
}

func TestDetectarOpenGLSeguro(t *testing.T) {
	avail, hw, rend, ver := detectarOpenGL()
	t.Logf("OpenGL probe: available=%v hardware=%v renderer=%q version=%q", avail, hw, rend, ver)
	if !avail {
		return
	}
	// Prueba real de renderOpenGLSurface sobre un DIBSection 32bpp
	mdc, _, _ := fnCreateCompatibleDC.Call(0)
	if mdc == 0 {
		t.Fatal("CreateCompatibleDC falló")
	}
	defer fnDeleteDC.Call(mdc)
	bih := gBitmapInfoHeader3D{
		biSize:     uint32(unsafe.Sizeof(gBitmapInfoHeader3D{})),
		biWidth:    160,
		biHeight:   -120,
		biPlanes:   1,
		biBitCount: 32,
	}
	var bits uintptr
	hbmp, _, _ := fnCreateDIB.Call(mdc, uintptr(unsafe.Pointer(&bih)), dibRGBColors, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if hbmp == 0 {
		t.Fatal("CreateDIBSection falló")
	}
	defer fnDeleteObject.Call(hbmp)
	oldB, _, _ := fnSelectObject.Call(mdc, hbmp)
	defer fnSelectObject.Call(mdc, oldB)

	tris := [][3]triVert{{
		{sx: 20, sy: 20, sz: 2.0, r: 255, g: 120, b: 40},
		{sx: 140, sy: 20, sz: 2.0, r: 40, g: 220, b: 120},
		{sx: 80, sy: 100, sz: 1.8, r: 60, g: 140, b: 255},
	}}
	ok := renderOpenGLSurface(syscall.Handle(mdc), 0, 0, 160, 120, tris, nil, nil)
	if !ok {
		t.Fatalf("renderOpenGLSurface devolvió false con OpenGL disponible (%s)", rend)
	}
	// Verificación píxel a píxel sobre el DC destino tras el BitBlt de OpenGL
	fnGetPixel := g32.NewProc("GetPixel")
	bgPx, _, _ := fnGetPixel.Call(mdc, 2, 2)
	triPx, _, _ := fnGetPixel.Call(mdc, 80, 50)
	if bgPx == triPx {
		t.Fatalf("OpenGL no pintó píxeles distintos en el triángulo vs fondo (bg=0x%X tri=0x%X)", bgPx, triPx)
	}
	t.Logf("OpenGL pixel check PASS: fondo(2,2)=0x%06X triángulo(80,50)=0x%06X", bgPx, triPx)
}

func TestEngine3DAxisLineAAContinuity(t *testing.T) {
	var eng engine3D
	eng.ensure(320, 240)
	bg := packBGRA(0x10, 0x14, 0x1C)
	eng.clear(bg)

	// Eje X inclinado suave (cyan), eje Y inclinado medio (verde), eje Z casi vertical (ámbar)
	eng.drawLineAA(40.2, 200.4, 290.7, 152.1, 2.1, 0x38, 0xBD, 0xF8, 1.0)
	eng.drawLineAA(40.2, 200.4, 18.6, 132.8, 2.1, 0x34, 0xD3, 0x99, 1.0)
	eng.drawLineAA(18.6, 132.8, 12.3, 24.4, 2.1, 0xF5, 0x9E, 0x0B, 1.0)

	// 1. Verificar continuidad sin huecos a lo largo del eje X (cada columna 42..288 debe tener píxeles iluminados)
	aaBlendCount := 0
	for x := 42; x <= 288; x++ {
		lit := false
		for y := 148; y <= 204; y++ {
			px := eng.fb[y*320+x]
			if px != bg {
				lit = true
				if px != packBGRA(0x38, 0xBD, 0xF8) {
					aaBlendCount++
				}
			}
		}
		if !lit {
			t.Fatalf("Eje X AA presentó hueco discontinuo en columna x=%d", x)
		}
	}
	if aaBlendCount < 100 {
		t.Fatalf("Eje X AA no generó suficientes píxeles intermedios anti-aliased (got %d)", aaBlendCount)
	}

	// 2. Verificar continuidad sin huecos a lo largo del eje Z casi vertical (cada fila 26..130)
	for y := 26; y <= 130; y++ {
		lit := false
		for x := 8; x <= 24; x++ {
			if eng.fb[y*320+x] != bg {
				lit = true
				break
			}
		}
		if !lit {
			t.Fatalf("Eje Z AA presentó hueco discontinuo en fila y=%d", y)
		}
	}
}

func TestCrearIconosPikachu(t *testing.T) {
	hBig, hSmall := crearIconosPikachu()
	if hBig == 0 || hSmall == 0 {
		t.Fatalf("crearIconosPikachu falló: hBig=%v hSmall=%v", hBig, hSmall)
	}
	t.Logf("Pikachu HICON PASS: hBig=0x%X hSmall=0x%X", hBig, hSmall)
}

func TestI18nCobertura10Idiomas(t *testing.T) {
	claves := []string{
		"m_proj", "m_edit", "m_view", "m_lang", "map_sel",
		"session", "col_type", "col_addr", "col_name", "col_data",
		"no_items", "no_match", "proj_summary", "no_proj", "welcome",
		"step1", "step2", "imp_ols", "exp_csv", "exp_xlsx",
		"cmp_bin", "detect_maps", "load_cs_plugin", "ver_diff", "fix_cs", "restore_orig",
		"kpi_chars", "kpi_maps", "kpi_segs", "kpi_bin", "proj_files", "def_label", "bin_label",
		"ver_title", "ver_empty", "ver_ok_badge", "ver_fail_badge", "kpi_checked", "kpi_valid_addr", "kpi_oob", "kpi_nonstd", "ver_all_ok",
		"cs_title", "cs_scanning", "cs_bg_title", "cs_empty", "kpi_cs_ok", "kpi_cs_diff", "kpi_cs_prof", "kpi_cs_time",
		"col_profile", "col_state", "col_range", "col_val",
		"qf_title", "qf_empty", "qf_zero", "qf_ok", "hw_offline", "quick_guide", "about_app",
		"auto_cs_on", "auto_cs_off", "m3d_sw", "m3d_gl", "hud_3d_hint", "hud_scale_z", "hud_cell",
		"col_seg", "col_size", "col_memtype",
	}
	prev := activeLang
	defer func() { activeLang = prev }()
	for _, lang := range supportedLangs {
		if lang.Code == "es" {
			continue
		}
		activeLang = lang.Code
		for _, k := range claves {
			got := tr(k, "__FALLBACK__")
			if got == "__FALLBACK__" || got == "" {
				t.Errorf("Idioma %s sin traducción para clave %q", lang.Code, k)
			}
		}
	}
}
