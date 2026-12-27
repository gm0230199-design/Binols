package ui

import (
	"bytes"
	"testing"
)

func TestMenuDesplegableHitTestYRender(t *testing.T) {
	th := DefaultTheme()
	d, ok := FindDialog(idVentanaPrincipal)
	if !ok {
		t.Fatalf("ventana principal no encontrada")
	}
	boxes := MenuBarHitboxes(d, th)
	if len(boxes) != 6 {
		t.Fatalf("esperadas 6 entradas en barra principal, got %d", len(boxes))
	}

	st := NewMenuDropdownState()
	// Hover sobre primera entrada (Proyecto)
	bx0 := boxes[0]
	if !HandleMenuMouseMove(d, th, &st, bx0.X+5, bx0.Y+5) {
		t.Fatalf("mouse move sobre barra deberia solicitar repintado")
	}
	if st.HoverMenuIdx != 0 || st.OpenIdx != -1 {
		t.Fatalf("estado hover inesperado: %+v", st)
	}

	// Clic en primera entrada -> abre desplegable
	repaint, item := HandleMenuLButtonDown(d, th, &st, bx0.X+5, bx0.Y+5)
	if !repaint || item != nil || st.OpenIdx != 0 {
		t.Fatalf("clic en barra deberia abrir desplegable 0: repaint=%v item=%v st=%+v", repaint, item, st)
	}

	// Verificar que el desplegable tiene items reales y cambia los pixeles al renderizar
	rx, ry, _, _, items := DropdownRect(d, th, 0)
	if len(items) == 0 {
		t.Fatalf("desplegable de Proyecto sin items")
	}
	base := renderVentanaPrincipal587Cliente(d, th)
	over := RenderMenuOverlay(base, d, th, st)
	if bytes.Equal(base.Pix, over.Pix) {
		t.Fatalf("el desplegable abierto no altero la imagen pintada")
	}

	// Hover sobre el segundo menu cambia OpenIdx suavemente
	bx1 := boxes[1]
	if !HandleMenuMouseMove(d, th, &st, bx1.X+5, bx1.Y+5) || st.OpenIdx != 1 {
		t.Fatalf("hover sobre segundo menu con desplegable abierto fallo: %+v", st)
	}

	// Volver al primero y hacer clic en el primer item del desplegable ("Neu...")
	HandleMenuMouseMove(d, th, &st, bx0.X+5, bx0.Y+5)
	repaint, item = HandleMenuLButtonDown(d, th, &st, rx+10, ry+10)
	if !repaint || item == nil || st.OpenIdx != -1 || st.ActiveItem == nil {
		t.Fatalf("clic en item del desplegable fallo: repaint=%v item=%v st=%+v", repaint, item, st)
	}
	// OP-034.1: tras pinchar "Neu...", la pantalla debe mostrar un cambio visible (panel de accion)
	afterClick := RenderMenuOverlay(base, d, th, st)
	diffPx := 0
	for i := 0; i < len(base.Pix); i += 4 {
		if base.Pix[i] != afterClick.Pix[i] || base.Pix[i+1] != afterClick.Pix[i+1] || base.Pix[i+2] != afterClick.Pix[i+2] {
			diffPx++
		}
	}
	if diffPx < 50000 {
		t.Fatalf("OP-034.1: clic en '%s' produjo muy pocos pixeles de cambio (%d)", item.Texto, diffPx)
	}

	// Escape cierra el panel modal sin cerrar la ventana principal
	closeWin, rep := HandleEscapeKey(d, &st)
	if closeWin || !rep || st.ActiveItem != nil {
		t.Fatalf("Escape con panel modal fallo: close=%v rep=%v active=%v", closeWin, rep, st.ActiveItem)
	}
}

func TestMenuCerradoSinResaltadoAzul(t *testing.T) {
	th := DefaultTheme()
	d, _ := FindDialog(idVentanaPrincipal)
	base := renderVentanaPrincipal587Cliente(d, th)
	// OP-034.2: en la barra de menu (y=0..principalMenuH) con el menu cerrado no debe haber pixeles AccentSelect
	sel := th.AccentSelect
	found := 0
	for y := 0; y < principalMenuH; y++ {
		for x := 0; x < base.Bounds().Dx(); x++ {
			off := base.PixOffset(x, y)
			if base.Pix[off] == sel.R && base.Pix[off+1] == sel.G && base.Pix[off+2] == sel.B {
				found++
			}
		}
	}
	if found != 0 {
		t.Fatalf("OP-034.2: encontrados %d pixeles AccentSelect en la barra de menu con el menu cerrado", found)
	}
}

func TestEscapeSoloCierraDesplegableNoAplicacion(t *testing.T) {
	mainDlg, _ := FindDialog(idVentanaPrincipal)
	st := NewMenuDropdownState()
	st.OpenIdx = 0

	// 1) Con desplegable abierto: Escape cierra SOLO el desplegable
	closeWin, repaint := HandleEscapeKey(mainDlg, &st)
	if closeWin || !repaint || st.OpenIdx != -1 {
		t.Fatalf("Escape con desplegable abierto fallo: close=%v repaint=%v st=%+v", closeWin, repaint, st)
	}

	// 2) En ventana principal sin desplegable: Escape NO cierra la aplicacion
	closeWin, repaint = HandleEscapeKey(mainDlg, &st)
	if closeWin || repaint {
		t.Fatalf("Escape en ventana principal no debe cerrar ni repintar: close=%v repaint=%v", closeWin, repaint)
	}

	// 3) En dialogo secundario sin desplegable: Escape si cierra el dialogo
	secDlg, _ := FindDialog("atajos")
	closeWin, _ = HandleEscapeKey(secDlg, &st)
	if !closeWin {
		t.Fatalf("Escape en dialogo secundario deberia cerrar el dialogo")
	}
}
