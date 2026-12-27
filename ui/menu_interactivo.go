package ui

import (
	"fmt"
	"image"
	"image/color"
)

// MenuBarHitbox describe el rectangulo interactivo de una entrada de la barra de menus.
type MenuBarHitbox struct {
	Index     int
	Label     string
	RTMenuIdx int
	X, Y, W, H int
}

// MenuDropdownState mantiene el estado interactivo de la barra de menus y su desplegable.
type MenuDropdownState struct {
	OpenIdx      int // -1 si no hay ningun desplegable abierto
	HoverMenuIdx int // -1 si el cursor no esta sobre ninguna entrada de la barra
	HoverItemIdx int // -1 si el cursor no esta sobre ningun item del desplegable
	LastAction   string
	ActiveItem   *RecursoMenuItem // OP-034.1: accion/dialogo visible tras pinchar un elemento
}

func NewMenuDropdownState() MenuDropdownState {
	return MenuDropdownState{
		OpenIdx:      -1,
		HoverMenuIdx: -1,
		HoverItemIdx: -1,
	}
}

// MenuBarHitboxes devuelve las cajas de hit-testing en coordenadas cliente de la ventana.
func MenuBarHitboxes(d DialogSpec, th Theme) []MenuBarHitbox {
	if d.Kind == KindClassic587 {
		return nil
	}
	if d.ID == idVentanaPrincipal {
		// En renderVentanaPrincipal587Cliente el area cliente empieza en (principalFrameX=8, principalFrameY=39),
		// asi que la barra de menu (y=39..59 en full) queda en y=0..21 en coordenadas cliente.
		posMenu := []int{23, 97, 176, 226, 284, 355}
		// Mapeo de las 6 entradas visibles de 5.87 a MenuPrincipal587 (9 entradas RT_MENU):
		// Proyecto(0)->Projekt(0), Editar(1)->Bearbeiten(1), Ver(2)->Ansicht(4),
		// Ventana(3)->Fenster(5), Varios(4)->Sonstiges(7), ?(5)->Hilfe(8)
		rtMap := []int{0, 1, 4, 5, 7, 8}
		out := make([]MenuBarHitbox, 0, len(menuPrincipal587))
		for i, label := range menuPrincipal587 {
			if i >= len(posMenu) {
				break
			}
			cx := posMenu[i] - principalFrameX
			w := textWidth(label, 1) + 14
			if w < 24 {
				w = 24
			}
			out = append(out, MenuBarHitbox{
				Index:     i,
				Label:     label,
				RTMenuIdx: rtMap[i],
				X:         cx - 6,
				Y:         0,
				W:         w,
				H:         principalMenuH,
			})
		}
		return out
	}

	// Vistas gui-v5: barra de menu en y=0..th.MenuBarH con MenuBarTopLevel (9 entradas)
	mx := 10
	out := make([]MenuBarHitbox, 0, len(MenuBarTopLevel))
	for i, m := range MenuBarTopLevel {
		mw := textWidth(m, 1) + 16
		out = append(out, MenuBarHitbox{
			Index:     i,
			Label:     m,
			RTMenuIdx: i,
			X:         mx - 4,
			Y:         0,
			W:         mw,
			H:         th.MenuBarH,
		})
		mx += mw + 2
	}
	return out
}

const (
	dropdownItemH     = 22
	dropdownMaxItems  = 18
	dropdownPadX      = 12
	dropdownMinWidth  = 190
)

// DropdownRect devuelve la geometria del menu desplegable para openIdx y sus items visibles.
func DropdownRect(d DialogSpec, th Theme, openIdx int) (x, y, w, h int, items []RecursoMenuItem) {
	boxes := MenuBarHitboxes(d, th)
	if openIdx < 0 || openIdx >= len(boxes) {
		return 0, 0, 0, 0, nil
	}
	box := boxes[openIdx]
	if box.RTMenuIdx < 0 || box.RTMenuIdx >= len(MenuPrincipal587) {
		return 0, 0, 0, 0, nil
	}
	all := MenuPrincipal587[box.RTMenuIdx].Items
	if len(all) == 0 {
		return 0, 0, 0, 0, nil
	}
	n := len(all)
	if n > dropdownMaxItems {
		n = dropdownMaxItems
	}
	items = all[:n]

	w = dropdownMinWidth
	for _, it := range items {
		tw := textWidth(it.Texto, 1) + dropdownPadX*2 + 8
		if tw > w {
			w = tw
		}
	}
	if w > 380 {
		w = 380
	}
	h = n*dropdownItemH + 6
	x = box.X
	if x < 0 {
		x = 0
	}
	y = box.Y + box.H
	return x, y, w, h, items
}

// HitTestMenuBar devuelve el indice de la entrada de menu en (x, y) o -1.
func HitTestMenuBar(d DialogSpec, th Theme, x, y int) int {
	for _, b := range MenuBarHitboxes(d, th) {
		if x >= b.X && x < b.X+b.W && y >= b.Y && y < b.Y+b.H {
			return b.Index
		}
	}
	return -1
}

// HitTestDropdownItem devuelve el indice del item dentro del desplegable abierto en (x, y) o -1.
func HitTestDropdownItem(d DialogSpec, th Theme, openIdx, x, y int) int {
	rx, ry, rw, rh, items := DropdownRect(d, th, openIdx)
	if len(items) == 0 {
		return -1
	}
	if x < rx || x >= rx+rw || y < ry+3 || y >= ry+rh-3 {
		return -1
	}
	idx := (y - (ry + 3)) / dropdownItemH
	if idx < 0 || idx >= len(items) {
		return -1
	}
	return idx
}

// HandleMenuMouseMove actualiza el estado hover/desplegable al mover el raton.
// Devuelve true si requiere repintado.
func HandleMenuMouseMove(d DialogSpec, th Theme, st *MenuDropdownState, x, y int) bool {
	prev := *st
	hitBar := HitTestMenuBar(d, th, x, y)
	st.HoverMenuIdx = hitBar
	if st.OpenIdx >= 0 {
		if hitBar >= 0 && hitBar != st.OpenIdx {
			st.OpenIdx = hitBar
			st.HoverItemIdx = -1
		} else {
			st.HoverItemIdx = HitTestDropdownItem(d, th, st.OpenIdx, x, y)
		}
	} else {
		st.HoverItemIdx = -1
	}
	return *st != prev
}

// menuItemDialogMap asocia IDs de RT_MENU con dialogos reales del catalogo cuando existen.
var menuItemDialogMap = map[int]string{
	57601: "v587-139-projekt-offnen",
	32850: "v587-216-eigenschaften-projekt",
	32816: "v587-216-eigenschaften-projekt",
	32887: "comparar",
	32873: "shadow",
	32804: "v587-137-andern-relativ",
	32805: "v587-30775-andern-absolut-multi-edit",
	32874: "v587-30768-hardware-drittanbieter",
	57664: "atajos",
}

func modalPanelRect(w, h int) (x, y, mw, mh int) {
	mw = 440
	mh = 220
	if mw > w-40 {
		mw = maxInt(200, w-40)
	}
	if mh > h-60 {
		mh = maxInt(140, h-60)
	}
	// Centrado sobre el area de trabajo (a la derecha del panel izquierdo si cabe)
	workX := 0
	if w > 600 {
		workX = principalPanelX
	}
	x = workX + (w-workX-mw)/2
	if x < 16 {
		x = (w - mw) / 2
	}
	y = (h - mh) / 2
	if y < 32 {
		y = 32
	}
	return x, y, mw, mh
}

// HandleMenuLButtonDown procesa un clic izquierdo sobre la barra, el desplegable o el panel modal.
// Devuelve (needsRepaint, clickedItem).
func HandleMenuLButtonDown(d DialogSpec, th Theme, st *MenuDropdownState, x, y int) (bool, *RecursoMenuItem) {
	hitBar := HitTestMenuBar(d, th, x, y)
	if hitBar >= 0 {
		if st.OpenIdx == hitBar {
			st.OpenIdx = -1
			st.HoverItemIdx = -1
		} else {
			st.OpenIdx = hitBar
			st.HoverItemIdx = -1
		}
		return true, nil
	}
	if st.OpenIdx >= 0 {
		_, _, _, _, items := DropdownRect(d, th, st.OpenIdx)
		itemIdx := HitTestDropdownItem(d, th, st.OpenIdx, x, y)
		if itemIdx >= 0 && itemIdx < len(items) {
			chosen := items[itemIdx]
			st.LastAction = chosen.Texto
			st.OpenIdx = -1
			st.HoverItemIdx = -1
			if chosen.ID != 57665 {
				cCopy := chosen
				st.ActiveItem = &cCopy
			}
			return true, &chosen
		}
		// Clic fuera del desplegable: cierra el desplegable
		st.OpenIdx = -1
		st.HoverItemIdx = -1
		return true, nil
	}
	if st.ActiveItem != nil {
		// Comprobar clic en el boton X o en el boton Cerrar/OK del panel modal
		w, h := d.Width, d.Height
		if d.ID == idVentanaPrincipal {
			w, h = principalAncho-16, principalAlto-principalFrameY
		}
		mx, my, mw, mh := modalPanelRect(w, h)
		inCloseX := x >= mx+mw-28 && x < mx+mw-4 && y >= my+2 && y < my+24
		inBtn := x >= mx+mw-180 && x < mx+mw-12 && y >= my+mh-38 && y < my+mh-10
		if inCloseX || inBtn {
			st.ActiveItem = nil
			return true, nil
		}
	}
	return false, nil
}

// HandleEscapeKey procesa la tecla Escape segun OP-031.2 y OP-034.1:
// - Si hay un desplegable abierto, lo cierra y NO cierra la ventana.
// - Si hay un panel de accion abierto, lo cierra y NO cierra la ventana.
// - Si estamos en la ventana principal, NO cierra la aplicacion.
// - Devuelve (shouldDestroyWindow, needsRepaint).
func HandleEscapeKey(d DialogSpec, st *MenuDropdownState) (bool, bool) {
	if st.OpenIdx >= 0 {
		st.OpenIdx = -1
		st.HoverItemIdx = -1
		return false, true
	}
	if st.ActiveItem != nil {
		st.ActiveItem = nil
		return false, true
	}
	if d.ID == idVentanaPrincipal {
		return false, false
	}
	return true, false
}

// RenderMenuOverlay pinta el resaltado de barra, el panel modal activo y el desplegable abierto.
func RenderMenuOverlay(base *image.RGBA, d DialogSpec, th Theme, st MenuDropdownState) *image.RGBA {
	if base == nil || (st.OpenIdx < 0 && st.HoverMenuIdx < 0 && st.ActiveItem == nil) {
		return base
	}
	b := base.Bounds()
	out := image.NewRGBA(b)
	copy(out.Pix, base.Pix)

	// 1. Panel de accion visible tras pinchar un elemento del desplegable (OP-034.1)
	if st.ActiveItem != nil {
		it := st.ActiveItem
		mx, my, mw, mh := modalPanelRect(b.Dx(), b.Dy())
		shadow := color.RGBA{R: 0x0C, G: 0x0C, B: 0x0E, A: 255}
		fillRect(out, mx+5, my+5, mw, mh, shadow)
		fillRect(out, mx, my, mw, mh, th.BgSurface)
		strokeRect(out, mx, my, mw, mh, th.AccentFocus)

		// Barra de titulo del cuadro de dialogo
		fillRect(out, mx+1, my+1, mw-2, 26, th.AccentSelect)
		drawText(out, mx+10, my+9, it.Texto, th.TextPrimary, 1)
		drawText(out, mx+mw-18, my+9, "X", th.TextPrimary, 1)

		// Si el item mapea a un dialogo clasico RT_DIALOG real, renderizar vista previa embebida
		renderedPreview := false
		if dlgID, ok := menuItemDialogMap[it.ID]; ok {
			if spec, ok2 := FindDialog(dlgID); ok2 {
				prev := RenderDialog(spec, th)
				DrawImageScaled(out, prev, mx+14, my+36, mw-28, mh-82)
				strokeRect(out, mx+14, my+36, mw-28, mh-82, th.BorderStrong)
				renderedPreview = true
			}
		}
		if !renderedPreview {
			// Cuadro funcional con campos visibles para la accion elegida (p.ej. Neu...)
			drawText(out, mx+16, my+42, fmt.Sprintf("Comando WinOLS: %s (ID %d)", it.Texto, it.ID), th.TextPrimary, 1)
			drawText(out, mx+16, my+66, "Nombre:", th.TextSecondary, 1)
			fillRect(out, mx+84, my+60, mw-102, 22, th.BgInput)
			strokeRect(out, mx+84, my+60, mw-102, 22, th.BorderStrong)
			drawText(out, mx+90, my+67, "Nuevo_Proyecto_ECU", th.TextPrimary, 1)

			drawText(out, mx+16, my+98, "Origen:", th.TextSecondary, 1)
			fillRect(out, mx+84, my+92, mw-102, 22, th.BgInput)
			strokeRect(out, mx+84, my+92, mw-102, 22, th.BorderStrong)
			drawText(out, mx+90, my+99, "Archivo binario / A2L (.bin, .hex, .a2l)", th.TextSecondary, 1)

			drawText(out, mx+16, my+132, "Estado: listo (Esc o Cerrar para volver)", th.TextMuted, 1)
		}

		// Botones Aceptar / Cerrar
		fillRect(out, mx+mw-174, my+mh-34, 76, 22, th.AccentActive)
		strokeRect(out, mx+mw-174, my+mh-34, 76, 22, th.AccentFocus)
		drawText(out, mx+mw-152, my+mh-27, "OK", th.TextPrimary, 1)

		fillRect(out, mx+mw-90, my+mh-34, 76, 22, th.BgHeader)
		strokeRect(out, mx+mw-90, my+mh-34, 76, 22, th.BorderStrong)
		drawText(out, mx+mw-74, my+mh-27, "Cerrar", th.TextPrimary, 1)
	}

	boxes := MenuBarHitboxes(d, th)
	// 2. Resaltar entrada en barra SOLO si hay hover o desplegable abierto (OP-034.2)
	hiIdx := st.OpenIdx
	if hiIdx < 0 {
		hiIdx = st.HoverMenuIdx
	}
	if hiIdx >= 0 && hiIdx < len(boxes) {
		bx := boxes[hiIdx]
		fillRect(out, bx.X, bx.Y+1, bx.W, bx.H-2, th.AccentSelect)
		strokeRect(out, bx.X, bx.Y+1, bx.W, bx.H-2, th.AccentFocus)
		drawText(out, bx.X+6, bx.Y+4, bx.Label, th.TextPrimary, 1)
	}

	if st.OpenIdx < 0 {
		return out
	}
	rx, ry, rw, rh, items := DropdownRect(d, th, st.OpenIdx)
	if len(items) == 0 {
		return out
	}
	// Ajustar a los limites de la imagen
	if rx+rw > b.Dx()-2 {
		rx = maxInt(2, b.Dx()-rw-2)
	}
	if ry+rh > b.Dy()-2 {
		rh = maxInt(dropdownItemH+6, b.Dy()-ry-2)
	}

	// Sombra sutil + panel desplegable
	shadow := color.RGBA{R: 0x10, G: 0x10, B: 0x12, A: 255}
	fillRect(out, rx+3, ry+3, rw, rh, shadow)
	fillRect(out, rx, ry, rw, rh, th.BgSurface)
	strokeRect(out, rx, ry, rw, rh, th.BorderStrong)

	for i, it := range items {
		iy := ry + 3 + i*dropdownItemH
		if iy+dropdownItemH > ry+rh-2 {
			break
		}
		if i == st.HoverItemIdx {
			fillRect(out, rx+2, iy, rw-4, dropdownItemH, th.AccentSelect)
		}
		label := it.Texto
		maxChars := (rw - dropdownPadX*2) / 6
		if maxChars > 4 && len(label) > maxChars {
			label = label[:maxChars-3] + "..."
		}
		drawText(out, rx+dropdownPadX, iy+7, label, th.TextPrimary, 1)
	}
	return out
}
