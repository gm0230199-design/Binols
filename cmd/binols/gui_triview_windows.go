//go:build windows

// Native synchronized Tri-View canvas (WinOLS 5 G-P1-1, shortcut Ctrl+3):
//   - Left pane:      2D Heatmap Table (clickable cell/range selection & live edits)
//   - Top-right pane: Interactive 3D Surface (or 2D Profile Chart via [3D/2D] toggle)
//   - Bottom-right:   Synchronized Hexdump auto-centered on the active cell address
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package main

import (
	"fmt"
	"syscall"
	"unsafe"
)

const (
	idMenuTriView = 1270
)

func ptInRect(rc gRect, x, y int32) bool {
	return x >= rc.Left && x < rc.Right && y >= rc.Top && y < rc.Bottom
}

// toggleTriView activa o desactiva el modo Tri-View sincronizado (Ctrl+3).
func (g *guiAppState) toggleTriView() {
	if g.img == nil {
		g.actualizarTituloYEstado(tr("st_open_bin_first", "Open a main binary (Ctrl+B) first."))
		return
	}
	g.cancelarEdicionCeldaInline()
	if !g.triViewActive {
		if g.tabActiva >= 4 {
			g.seleccionarTab(0)
		}
		g.triViewActive = true
		g.sincronizarTriViewHexConCelda()
		g.actualizarTituloYEstado(tr("st_triview_on", "Tri-View ON: 2D Table + 3D/2D + synchronized Hexdump (Ctrl+3)"))
	} else {
		g.triViewActive = false
		g.triDrag2D = false
		g.triDrag3D = false
		g.actualizarTituloYEstado(tr("st_triview_off", "Tri-View OFF"))
	}
	if g.canvas != 0 {
		fnInvalidateRect.Call(uintptr(g.canvas), 0, 0)
	}
}

// sincronizarTriViewHexConCelda centra el panel Hexdump de Tri-View en la celda seleccionada.
func (g *guiAppState) sincronizarTriViewHexConCelda() {
	if g.img == nil {
		return
	}
	if addr, _, ok := g.offsetCeldaSeleccionada(); ok {
		g.hexCentrarEnDireccion(addr, addr)
	}
}

// sincronizarCeldaDesdeDirHex intenta mapear una dirección de byte del Hexdump
// de vuelta a una celda (r, col) del mapa activo para mantener Tri-View bidireccional.
func (g *guiAppState) sincronizarCeldaDesdeDirHex(addr uint64) bool {
	if g.ecu == nil || g.img == nil || g.selCharIdx < 0 || g.selCharIdx >= len(g.ecu.Caracteristicas) {
		return false
	}
	d := g.cargarDatosMapaActual()
	if !d.valido || d.filas <= 0 || d.cols <= 0 {
		return false
	}
	c := &g.ecu.Caracteristicas[g.selCharIdx]
	sz := uint64(c.Format.Tamano())
	if sz < 1 {
		sz = 1
	}
	for r := 0; r < d.filas; r++ {
		for col := 0; col < d.cols; col++ {
			a, _, ok := g.offsetCeldaEn(r, col)
			if ok && addr >= a && addr < a+sz {
				g.selRow = r
				g.selCol = col
				g.selRowStart = r
				g.selColStart = col
				g.limpiarMascaraSeleccion()
				g.sincronizarValorCeldaSeleccionada()
				return true
			}
		}
	}
	return false
}

// calcularLayoutTriView calcula los 3 sub-paneles de Tri-View dentro de un canvas de tamaño (w, h).
func (g *guiAppState) calcularLayoutTriView(w, h int32) {
	topBarH := int32(28)
	gap := int32(4)
	bodyT := topBarH + 2
	bodyH := h - bodyT - 2
	if bodyH < 80 {
		bodyH = 80
	}
	lw := (w - 4 - gap) * 48 / 100
	if lw < 180 {
		lw = 180
	}
	rx := int32(2) + lw + gap
	rw := w - rx - 2
	if rw < 140 {
		rw = 140
	}
	th := (bodyH - gap) * 54 / 100
	if th < 60 {
		th = 60
	}
	by := bodyT + th + gap
	bh := h - 2 - by
	if bh < 60 {
		bh = 60
	}

	g.triRectLeft = gRect{Left: 2, Top: bodyT, Right: 2 + lw, Bottom: h - 2}
	g.triRectTopR = gRect{Left: rx, Top: bodyT, Right: rx + rw, Bottom: bodyT + th}
	g.triRectBotR = gRect{Left: rx, Top: by, Right: rx + rw, Bottom: by + bh}
	g.triBtnClose = gRect{Left: w - 34, Top: 4, Right: w - 6, Bottom: 24}
	g.triBtnToggleTop = gRect{Left: w - 134, Top: 4, Right: w - 40, Bottom: 24}
}

func renderSubPaneDC(parentDC syscall.Handle, dst gRect, bg rgbColor, bd rgbColor, drawFn func(subDC syscall.Handle, sw, sh int32)) {
	sw := dst.Right - dst.Left
	sh := dst.Bottom - dst.Top
	if sw <= 4 || sh <= 4 {
		return
	}
	subDC, _, _ := fnCreateCompatibleDC.Call(uintptr(parentDC))
	if subDC == 0 {
		return
	}
	bmp, _, _ := fnCreateCompatibleBitmap.Call(uintptr(parentDC), uintptr(sw), uintptr(sh))
	if bmp == 0 {
		fnDeleteDC.Call(subDC)
		return
	}
	oldBmp, _, _ := fnSelectObject.Call(subDC, bmp)
	sdc := syscall.Handle(subDC)
	fillSolidRect(sdc, 0, 0, sw, sh, bg.r, bg.g, bg.b)
	drawFn(sdc, sw, sh)
	frameSolidRect(sdc, 0, 0, sw, sh, bd.r, bd.g, bd.b)
	fnBitBlt.Call(uintptr(parentDC), uintptr(dst.Left), uintptr(dst.Top), uintptr(sw), uintptr(sh), subDC, 0, 0, gSRCCOPY)
	fnSelectObject.Call(subDC, oldBmp)
	fnDeleteObject.Call(bmp)
	fnDeleteDC.Call(subDC)
}

// pintarTriViewCanvas dibuja la vista simultánea Tri-View (Tabla 2D + 3D/2D + Hexdump).
func (g *guiAppState) pintarTriViewCanvas(mdc syscall.Handle, w, h int32) {
	th := currentTheme()
	g.calcularLayoutTriView(w, h)

	// Barra superior unificada Tri-View
	fillGradRectV(mdc, 0, 0, w, 28, th.Surface, th.Panel)
	drawLine(mdc, 0, 28, w, 28, 1, th.Border.r, th.Border.g, th.Border.b)

	d := g.cargarDatosMapaActual()
	if d.valido {
		if g.selRow >= d.filas {
			g.selRow = 0
		}
		if g.selCol >= d.cols {
			g.selCol = 0
		}
	}

	title := tr("triview_hdr", "Tri-View: Tabla 2D | 3D/2D | Hexdump")
	if d.valido {
		title = fmt.Sprintf("Tri-View — %s (%dx%d) @ 0x%06X  [%d,%d]", d.nombre, d.filas, d.cols, d.off+g.displayOffset, g.selRow, g.selCol)
	}
	drawTextAt(mdc, g.fontMono, title, 10, 0, g.triBtnToggleTop.Left-8, 28, th.Text.r, th.Text.g, th.Text.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000)

	// Botón pill [3D / 2D]
	topLbl := tr("triview_btn_3d", "Vista: 3D")
	if g.triView2DTop {
		topLbl = tr("triview_btn_2d", "Vista: 2D")
	}
	pillBg := blendRGB(th.Panel, th.Accent, 0.25)
	fillSolidRect(mdc, g.triBtnToggleTop.Left, g.triBtnToggleTop.Top, g.triBtnToggleTop.Right, g.triBtnToggleTop.Bottom, pillBg.r, pillBg.g, pillBg.b)
	frameSolidRect(mdc, g.triBtnToggleTop.Left, g.triBtnToggleTop.Top, g.triBtnToggleTop.Right, g.triBtnToggleTop.Bottom, th.Accent.r, th.Accent.g, th.Accent.b)
	drawTextAt(mdc, g.fontUI, topLbl, g.triBtnToggleTop.Left+2, g.triBtnToggleTop.Top, g.triBtnToggleTop.Right-2, g.triBtnToggleTop.Bottom, 0xFF, 0xFF, 0xFF, gDTCenter|gDTVCenter|gDTSingleLine)

	// Botón pill [×]
	fillSolidRect(mdc, g.triBtnClose.Left, g.triBtnClose.Top, g.triBtnClose.Right, g.triBtnClose.Bottom, th.Panel.r, th.Panel.g, th.Panel.b)
	frameSolidRect(mdc, g.triBtnClose.Left, g.triBtnClose.Top, g.triBtnClose.Right, g.triBtnClose.Bottom, th.Border.r, th.Border.g, th.Border.b)
	drawTextAt(mdc, g.fontUI, "×", g.triBtnClose.Left, g.triBtnClose.Top, g.triBtnClose.Right, g.triBtnClose.Bottom, th.Text.r, th.Text.g, th.Text.b, gDTCenter|gDTVCenter|gDTSingleLine)

	// 1) Sub-panel izquierdo: Tabla 2D
	renderSubPaneDC(mdc, g.triRectLeft, th.Bg, th.Border, func(subDC syscall.Handle, sw, sh int32) {
		fillSolidRect(subDC, 0, 0, sw, 24, th.Panel.r, th.Panel.g, th.Panel.b)
		drawTextAt(subDC, g.fontUI, tr("tab_2d", "Tabla 2D"), 8, 0, sw-8, 24, th.Accent.r, th.Accent.g, th.Accent.b, gDTLeft|gDTVCenter|gDTSingleLine)
		if !d.valido {
			drawTextAt(subDC, g.fontUI, d.mensaje, 12, 32, sw-12, sh-12, th.Muted.r, th.Muted.g, th.Muted.b, gDTLeft|gDTVCenter|gDTSingleLine)
			return
		}
		g.pintarHeatmap2D(subDC, sw, sh, &d)
	})
	// Ajustar origen de rejilla y scrollbars de Tabla 2D a coordenadas del canvas principal
	g.gridOriginX += g.triRectLeft.Left
	g.gridOriginY += g.triRectLeft.Top
	g.gridRowHdrLeft += g.triRectLeft.Left
	g.gridColHdrTop += g.triRectLeft.Top
	g.gridAxisXBandTop += g.triRectLeft.Top
	g.gridAxisXBandBot += g.triRectLeft.Top
	g.gridAxisYBandR += g.triRectLeft.Left
	if g.hSBVisible {
		g.hSBRect.Left += g.triRectLeft.Left
		g.hSBRect.Right += g.triRectLeft.Left
		g.hSBRect.Top += g.triRectLeft.Top
		g.hSBRect.Bottom += g.triRectLeft.Top
		g.hSBThumbX1 += g.triRectLeft.Left
		g.hSBThumbX2 += g.triRectLeft.Left
	}
	if g.vSBVisible {
		g.triLeftVSBVisible = true
		g.triLeftVSBRect = gRect{
			Left:   g.vSBRect.Left + g.triRectLeft.Left,
			Top:    g.vSBRect.Top + g.triRectLeft.Top,
			Right:  g.vSBRect.Right + g.triRectLeft.Left,
			Bottom: g.vSBRect.Bottom + g.triRectLeft.Top,
		}
		g.triLeftVSBThumbY1 = g.vSBThumbY1 + g.triRectLeft.Top
		g.triLeftVSBThumbY2 = g.vSBThumbY2 + g.triRectLeft.Top
		g.triLeftVSBPos = g.vSBPos
		g.triLeftVSBVis = g.vSBVis
		g.triLeftVSBTotal = g.vSBTotal
		g.vSBVisible = false
	}
	// Pintar el marco del editor inline en coordenadas reales del canvas (1:1 con g.edtCellInline)
	g.pintarMarcoEditorInline(mdc)

	// 2) Sub-panel superior derecho: Vista 3D o Gráfica 2D
	renderSubPaneDC(mdc, g.triRectTopR, th.Bg, th.Border, func(subDC syscall.Handle, sw, sh int32) {
		if !d.valido {
			drawTextAt(subDC, g.fontUI, d.mensaje, 12, 12, sw-12, sh-12, th.Muted.r, th.Muted.g, th.Muted.b, gDTLeft|gDTVCenter|gDTSingleLine)
			return
		}
		if g.triView2DTop {
			fillSolidRect(subDC, 0, 0, sw, 30, th.Panel.r, th.Panel.g, th.Panel.b)
			drawTextAt(subDC, g.fontUI, tr("tab_g2d", "Gráfica 2D"), 8, 0, sw-8, 30, th.Accent.r, th.Accent.g, th.Accent.b, gDTLeft|gDTVCenter|gDTSingleLine)
			g.pintarGrafica2D(subDC, sw, sh, &d)
		} else {
			fillSolidRect(subDC, 0, 0, sw, 30, th.Panel.r, th.Panel.g, th.Panel.b)
			drawTextAt(subDC, g.fontUI, tr("tab_3d", "Vista 3D"), 8, 0, sw-8, 30, th.Accent.r, th.Accent.g, th.Accent.b, gDTLeft|gDTVCenter|gDTSingleLine)
			g.pintarSuperficie3D(subDC, sw, sh, &d)
		}
	})

	// 3) Sub-panel inferior derecho: Hexdump sincronizado
	renderSubPaneDC(mdc, g.triRectBotR, th.Bg, th.Border, func(subDC syscall.Handle, sw, sh int32) {
		g.pintarHexdumpCanvas(subDC, sw, sh)
	})
	// Trasladar hit-rects del sub-panel Hexdump a coordenadas del canvas principal
	shiftRect := func(r *gRect, dx, dy int32) {
		if r.Right > r.Left && r.Bottom > r.Top {
			r.Left += dx
			r.Right += dx
			r.Top += dy
			r.Bottom += dy
		}
	}
	if g.vSBVisible {
		shiftRect(&g.vSBRect, g.triRectBotR.Left, g.triRectBotR.Top)
		g.vSBThumbY1 += g.triRectBotR.Top
		g.vSBThumbY2 += g.triRectBotR.Top
	}
	shiftRect(&g.hexMiniRect, g.triRectBotR.Left, g.triRectBotR.Top)
	shiftRect(&g.hexPillBar, g.triRectBotR.Left, g.triRectBotR.Top)
	shiftRect(&g.hexPillOrig, g.triRectBotR.Left, g.triRectBotR.Top)
	shiftRect(&g.hexPillPtr, g.triRectBotR.Left, g.triRectBotR.Top)
	shiftRect(&g.hexPillLeg, g.triRectBotR.Left, g.triRectBotR.Top)
}

func (g *guiAppState) triViewMouseDown(hwnd syscall.Handle, x, y int32) bool {
	if !g.triViewActive || g.tabActiva > 3 {
		return false
	}
	if ptInRect(g.triBtnClose, x, y) {
		g.toggleTriView()
		return true
	}
	if ptInRect(g.triBtnToggleTop, x, y) {
		g.triView2DTop = !g.triView2DTop
		fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
		return true
	}
	// Permitir clic y arrastre en las scrollbars (Tabla 2D horizontal/vertical + Hexdump vertical)
	if g.canvasScrollbarMouseDown(hwnd, x, y) {
		return true
	}
	if ptInRect(g.triRectLeft, x, y) && g.gridCellW > 0 && g.gridCellH > 0 {
		if x >= g.gridOriginX && y >= g.gridOriginY {
			vc := int((x - g.gridOriginX) / g.gridCellW)
			vr := int((y - g.gridOriginY) / g.gridCellH)
			if vr >= 0 && vr < g.gridRows && vc >= 0 && vc < g.gridCols {
				r := g.gridRowOff + vr
				c := g.gridColOff + vc
				if r >= 0 && r < g.gridTotalR && c >= 0 && c < g.gridTotalC {
					fnSetFocus.Call(uintptr(hwnd))
					g.limpiarMascaraSeleccion()
					shiftDown := int16(func() uintptr { rr, _, _ := fnGetKeyState.Call(gVKShift); return rr }()) < 0
					g.selRow = r
					g.selCol = c
					if !shiftDown {
						g.selRowStart = r
						g.selColStart = c
					}
					g.triDrag2D = true
					fnSetCapture.Call(uintptr(hwnd))
					g.sincronizarValorCeldaSeleccionada()
					g.sincronizarTriViewHexConCelda()
					fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
				}
			}
		}
		return true
	}
	if ptInRect(g.triRectTopR, x, y) {
		fnSetFocus.Call(uintptr(hwnd))
		if !g.triView2DTop {
			g.triDrag3D = true
			g.drag3DStartX = x
			g.drag3DStartY = y
			g.dragLastX = x
			g.dragLastY = y
			fnSetCapture.Call(uintptr(hwnd))
		} else if g.gridCols > 1 {
			lx := x - g.triRectTopR.Left
			pw := g.chart2DPlotW
			padL := g.chart2DPlotL
			if pw > 20 && lx >= padL && lx <= padL+pw {
				col := int(float64(lx-padL) / float64(pw) * float64(g.gridCols-1))
				if col < 0 {
					col = 0
				} else if col >= g.gridCols {
					col = g.gridCols - 1
				}
				g.selCol = col
				g.selColStart = col
				g.selRowStart = g.selRow
				g.sincronizarValorCeldaSeleccionada()
				g.sincronizarTriViewHexConCelda()
				fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			}
		}
		return true
	}
	if ptInRect(g.triRectBotR, x, y) && g.img != nil {
		// 1) Píldoras contextuales en la cabecera del Hexdump
		if ptInGRect(x, y, g.hexPillLeg) {
			g.hexToggleLegend()
			return true
		}
		if ptInGRect(x, y, g.hexPillPtr) {
			g.hexJumpPointerUnderCursor()
			return true
		}
		if ptInGRect(x, y, g.hexPillOrig) {
			g.hexToggleRelOrigin()
			return true
		}
		if ptInGRect(x, y, g.hexPillBar) {
			g.hexToggleCellBars()
			return true
		}
		// 2) Minimapa vertical del Hexdump (coordenadas reales del canvas)
		if g.hexMiniRect.Right > g.hexMiniRect.Left &&
			x >= g.hexMiniRect.Left-1 && x <= g.hexMiniRect.Right+1 &&
			y >= g.hexMiniRect.Top && y <= g.hexMiniRect.Bottom {
			fnSetFocus.Call(uintptr(hwnd))
			g.hexMiniDragging = true
			g.hexSaltarPorMinimapa(y)
			fnSetCapture.Call(uintptr(hwnd))
			fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			return true
		}
		// 3) Celda Hexdump con sincronización bidireccional a Tabla 2D
		lx := x - g.triRectBotR.Left
		ly := y - g.triRectBotR.Top
		if addr, ok := g.hexHitTest(lx, ly, false); ok {
			fnSetFocus.Call(uintptr(hwnd))
			g.hexSelStart = addr
			g.hexSelEnd = addr
			g.hexSelValid = true
			g.hexNibbleHas = false
			g.sincronizarCeldaDesdeDirHex(addr)
			fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
		}
		return true
	}
	return true
}

func (g *guiAppState) triViewMouseMove(hwnd syscall.Handle, x, y int32) bool {
	if !g.triViewActive || g.tabActiva > 3 {
		return false
	}
	if g.triDrag2D && g.gridCellW > 0 && g.gridCellH > 0 {
		vc := int((x - g.gridOriginX) / g.gridCellW)
		vr := int((y - g.gridOriginY) / g.gridCellH)
		if vr < 0 {
			vr = 0
		} else if vr >= g.gridRows {
			vr = g.gridRows - 1
		}
		if vc < 0 {
			vc = 0
		} else if vc >= g.gridCols {
			vc = g.gridCols - 1
		}
		r := g.gridRowOff + vr
		c := g.gridColOff + vc
		if r >= g.gridTotalR {
			r = g.gridTotalR - 1
		}
		if c >= g.gridTotalC {
			c = g.gridTotalC - 1
		}
		if r >= 0 && c >= 0 && (r != g.selRow || c != g.selCol) {
			g.selRow = r
			g.selCol = c
			g.sincronizarValorCeldaSeleccionada()
			g.sincronizarTriViewHexConCelda()
			fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
		}
		return true
	}
	if g.triDrag3D {
		dx := float64(x - g.dragLastX)
		dy := float64(y - g.dragLastY)
		g.dragLastX = x
		g.dragLastY = y
		g.rot3DYaw += dx * 0.012
		g.rot3DPitch += dy * 0.010
		if g.rot3DPitch < 0.15 {
			g.rot3DPitch = 0.15
		}
		if g.rot3DPitch > 1.35 {
			g.rot3DPitch = 1.35
		}
		fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
		return true
	}
	return false
}

func (g *guiAppState) triViewMouseUp(hwnd syscall.Handle, x, y int32) bool {
	if g.triDrag2D || g.triDrag3D {
		was3D := g.triDrag3D
		g.triDrag2D = false
		g.triDrag3D = false
		fnReleaseCapture.Call()
		if was3D && !g.triView2DTop {
			dx := x - g.drag3DStartX
			dy := y - g.drag3DStartY
			if dx*dx+dy*dy <= 25 {
				lx := x - g.triRectTopR.Left
				ly := y - g.triRectTopR.Top
				if r, c, ok := g.eng3D.pickCelda3D(lx, ly); ok {
					g.selRow = r
					g.selCol = c
					g.selRowStart = r
					g.selColStart = c
					g.limpiarMascaraSeleccion()
					g.asegurarCelda2DVisible()
					g.sincronizarValorCeldaSeleccionada()
					g.sincronizarTriViewHexConCelda()
					fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
				}
			}
		}
		return true
	}
	return false
}

func (g *guiAppState) triViewDblClick(hwnd syscall.Handle, x, y int32) bool {
	if !g.triViewActive || g.tabActiva > 3 {
		return false
	}
	if ptInRect(g.triRectLeft, x, y) && g.gridCellW > 0 && g.gridCellH > 0 {
		if x >= g.gridOriginX && y >= g.gridOriginY {
			vc := int((x - g.gridOriginX) / g.gridCellW)
			vr := int((y - g.gridOriginY) / g.gridCellH)
			if vr >= 0 && vr < g.gridRows && vc >= 0 && vc < g.gridCols {
				g.abrirEdicionCeldaInline2D(g.gridRowOff+vr, g.gridColOff+vc)
			}
		} else if x >= g.gridOriginX && y >= g.gridColHdrTop && y < g.gridOriginY {
			vc := int((x - g.gridOriginX) / g.gridCellW)
			if vc >= 0 && vc < g.gridCols {
				g.abrirEdicionEjeInline2D(false, g.gridColOff+vc)
			}
		} else if g.gridTotalR >= 2 && x >= g.gridRowHdrLeft && x < g.gridOriginX-2 && y >= g.gridOriginY {
			vr := int((y - g.gridOriginY) / g.gridCellH)
			if vr >= 0 && vr < g.gridRows {
				g.abrirEdicionEjeInline2D(true, g.gridRowOff+vr)
			}
		} else if x >= g.gridOriginX && y >= g.gridAxisXBandTop && y <= g.gridAxisXBandBot {
			if g.viewTranspose {
				g.abrirDialogoPropiedadesMapaTab(2)
			} else {
				g.abrirDialogoPropiedadesMapaTab(1)
			}
		} else if g.gridTotalR >= 2 && x >= g.triRectLeft.Left+4 && x <= g.gridAxisYBandR && y >= g.gridOriginY {
			if g.viewTranspose {
				g.abrirDialogoPropiedadesMapaTab(1)
			} else {
				g.abrirDialogoPropiedadesMapaTab(2)
			}
		}
		return true
	}
	if ptInRect(g.triRectTopR, x, y) {
		g.rot3DYaw = 0.65
		g.rot3DPitch = 0.58
		g.zoom3D = 1.0
		g.pan3DX = 0
		g.pan3DY = 0
		fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
		return true
	}
	return true
}

func (g *guiAppState) triViewMouseWheel(hwnd syscall.Handle, screenX, screenY int32, delta int16) bool {
	if !g.triViewActive || g.tabActiva > 3 {
		return false
	}
	// Determinar panel bajo el cursor en coordenadas de cliente
	var rcW gRect
	fnGetWindowRect.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&rcW)))
	cx := screenX - rcW.Left
	cy := screenY - rcW.Top

	if ptInRect(g.triRectBotR, cx, cy) && g.img != nil {
		step := g.hexStep()
		rowB := uint64(g.hexRowBytes(step))
		lines := uint64(3) * rowB
		if delta > 0 {
			if g.hexScrollOff > lines {
				g.hexScrollOff -= lines
			} else {
				g.hexScrollOff = 0
			}
		} else {
			maxOff := uint64(g.img.TotalBytes())
			if g.hexScrollOff+lines < maxOff {
				g.hexScrollOff += lines
			}
		}
		fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
		return true
	}
	if ptInRect(g.triRectTopR, cx, cy) && !g.triView2DTop {
		if delta > 0 {
			g.zoom3D *= 1.12
		} else {
			g.zoom3D /= 1.12
		}
		if g.zoom3D < 0.55 {
			g.zoom3D = 0.55
		} else if g.zoom3D > 2.20 {
			g.zoom3D = 2.20
		}
		fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
		return true
	}
	if ptInRect(g.triRectLeft, cx, cy) {
		shiftDown := int16(func() uintptr { r, _, _ := fnGetKeyState.Call(gVKShift); return r }()) < 0
		if shiftDown && g.gridTotalC > g.gridCols {
			g.cancelarEdicionCeldaInline()
			if delta > 0 {
				g.gridColOff -= 2
			} else {
				g.gridColOff += 2
			}
			maxC := g.gridTotalC - g.gridCols
			if g.gridColOff < 0 {
				g.gridColOff = 0
			} else if g.gridColOff > maxC {
				g.gridColOff = maxC
			}
			fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			return true
		}
		if g.gridTotalR > g.gridRows {
			g.cancelarEdicionCeldaInline()
			if delta > 0 {
				g.gridRowOff -= 2
			} else {
				g.gridRowOff += 2
			}
			maxR := g.gridTotalR - g.gridRows
			if maxR < 0 {
				maxR = 0
			}
			if g.gridRowOff < 0 {
				g.gridRowOff = 0
			} else if g.gridRowOff > maxR {
				g.gridRowOff = maxR
			}
			fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			return true
		}
	}
	return false
}
