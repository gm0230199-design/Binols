package ui

import (
	"crypto/sha256"
	"testing"
)

func TestRenderDeterministaTodosDialogos(t *testing.T) {
	th := DefaultTheme()
	cat := Catalog()
	if len(cat) < 17 {
		t.Fatalf("catalogo incompleto: %d dialogos", len(cat))
	}
	for _, d := range cat {
		img1 := RenderDialog(d, th)
		img2 := RenderDialog(d, th)
		h1 := sha256.Sum256(img1.Pix)
		h2 := sha256.Sum256(img2.Pix)
		if h1 != h2 {
			t.Fatalf("render no determinista en dialogo %s", d.ID)
		}
		if img1.Bounds().Dx() != d.Width || img1.Bounds().Dy() != d.Height {
			t.Fatalf("dimensiones inesperadas en %s: %dx%d", d.ID, img1.Bounds().Dx(), img1.Bounds().Dy())
		}
	}
}

func TestRecursosOriginalesEmbebidos(t *testing.T) {
	icons, bitmaps, pngs, svgs := ContarRecursosEmbebidos()
	if icons != 99 || bitmaps != 406 || pngs != 616 || svgs != 75 {
		t.Fatalf("conteo inesperado de recursos embebidos: icons=%d bitmaps=%d pngs=%d svgs=%d",
			icons, bitmaps, pngs, svgs)
	}
	for k, name := range toolbarIconMap {
		im, err := LoadEmbeddedPNG(name)
		if err != nil || im.Bounds().Dx() <= 0 {
			t.Fatalf("icono original %s (%s) fallo al decodificar: %v", k, name, err)
		}
	}
}

func TestDialogos587EmbedCompleto(t *testing.T) {
	if len(Dialogos587Exclusivos) != 28 {
		t.Fatalf("esperados 28 dialogos 5.87, got %d", len(Dialogos587Exclusivos))
	}
	totCtrl, totOrig := 0, 0
	found139 := false
	for _, d := range Dialogos587Exclusivos {
		totCtrl += len(d.Controles)
		totOrig += d.TotalOrig
		if d.ResID == 139 {
			found139 = true
			if d.TotalOrig != 32 {
				t.Fatalf("ResID 139 TotalOrig esperado 32, got %d", d.TotalOrig)
			}
		}
	}
	if !found139 {
		t.Fatalf("ResID 139 no encontrado")
	}
	if totCtrl != 626 || totOrig != 626 {
		t.Fatalf("conteo 5.87 inesperado: controles=%d (esp 626) TotalOrig=%d (esp 626)", totCtrl, totOrig)
	}
	for _, d := range Dialogos587Exclusivos {
		if len(d.Controles) != d.TotalOrig {
			t.Fatalf("ResID %d (%s): controles=%d != TotalOrig=%d", d.ResID, d.DialogID, len(d.Controles), d.TotalOrig)
		}
		for i, c := range d.Controles {
			if c.X < -2000 || c.X > 2000 || c.Y < -2000 || c.Y > 2000 || c.CX < 0 || c.CX > 2000 || c.CY < 0 || c.CY > 2000 {
				t.Fatalf("ResID %d ctrl[%d] geometria corrupta: x=%d y=%d cx=%d cy=%d", d.ResID, i, c.X, c.Y, c.CX, c.CY)
			}
		}
	}
}

func TestConversionDLUAMedidasReales(t *testing.T) {
	// Medidas reales en px de INVENTARIO_28_EXCLUSIVOS.csv (Win32 real)
	esperado := map[int][2]int{
		137: {366, 341}, 139: {675, 375}, 216: {1146, 566}, 452: {304, 189},
		553: {492, 410}, 914: {414, 388}, 919: {633, 488}, 930: {705, 314},
		932: {585, 364}, 961: {792, 616}, 964: {615, 601}, 967: {876, 325},
		975: {480, 325}, 977: {618, 431}, 979: {678, 453}, 984: {480, 236},
		987: {480, 452}, 989: {876, 528}, 994: {726, 325}, 997: {879, 566},
		17433: {650, 489}, 30768: {615, 541}, 30769: {798, 621}, 30773: {363, 496},
		30774: {615, 541}, 30775: {831, 137}, 30776: {1005, 414}, 30777: {483, 223},
	}
	for _, d := range Dialogos587Exclusivos {
		want, ok := esperado[d.ResID]
		if !ok {
			t.Fatalf("ResID %d no esta en tabla de medidas reales", d.ResID)
		}
		gotW, gotH := DialogWindowSizePx(d)
		if gotW != want[0] || gotH != want[1] {
			t.Fatalf("ResID %d (%s): got %dx%d, want %dx%d", d.ResID, d.Fuente, gotW, gotH, want[0], want[1])
		}
	}
}

func TestMenusRealesRTMenu(t *testing.T) {
	esperados := []string{"Projekt", "Bearbeiten", "Suchen", "Selektion", "Ansicht", "Fenster", "Hardware", "Sonstiges", "Hilfe"}
	if len(MenuBarTopLevel) != len(esperados) {
		t.Fatalf("esperados %d menus top-level, got %d", len(esperados), len(MenuBarTopLevel))
	}
	for i, want := range esperados {
		if MenuBarTopLevel[i] != want {
			t.Fatalf("menu[%d]: got %q, want %q", i, MenuBarTopLevel[i], want)
		}
	}
	if len(MenuPrincipal587) != len(esperados) {
		t.Fatalf("MenuPrincipal587 incompleto: %d", len(MenuPrincipal587))
	}
	tot := 0
	for _, m := range MenuPrincipal587 {
		tot += len(m.Items)
	}
	if tot < 300 {
		t.Fatalf("pocos items en MenuPrincipal587: %d", tot)
	}
}

func TestTemaDesdeCapturasReales(t *testing.T) {
	th := DefaultTheme()
	if th.BgCanvas != rgb(0x2D, 0x2D, 0x30) || th.BgSurface != rgb(0x29, 0x29, 0x2B) || th.BgInput != rgb(0x00, 0x00, 0x00) {
		t.Fatalf("paleta oscura 5.87 inesperada: canvas=%v surface=%v input=%v", th.BgCanvas, th.BgSurface, th.BgInput)
	}
	cl := ClassicDialogTheme()
	if cl.BgCanvas != rgb(0xF0, 0xF0, 0xF0) || cl.BgInput != rgb(0xFF, 0xFF, 0xFF) || cl.TextPrimary != rgb(0x00, 0x00, 0x00) {
		t.Fatalf("paleta clasica RT_DIALOG inesperada: canvas=%v input=%v text=%v", cl.BgCanvas, cl.BgInput, cl.TextPrimary)
	}
}

func TestVentanaPrincipalComparable(t *testing.T) {
	d, ok := FindDialog("pantalla-completa")
	if !ok {
		t.Fatalf("pantalla-completa no encontrado")
	}
	if d.Width != 1152 || d.Height != 664 {
		t.Fatalf("ventana principal esperada 1152x664 (WinOLS 5.87 real), got %dx%d", d.Width, d.Height)
	}
	img := RenderDialog(d, DefaultTheme())
	if img.Bounds().Dx() != 1152 || img.Bounds().Dy() != 664 {
		t.Fatalf("render ventana principal esperado 1152x664, got %dx%d", img.Bounds().Dx(), img.Bounds().Dy())
	}
}
