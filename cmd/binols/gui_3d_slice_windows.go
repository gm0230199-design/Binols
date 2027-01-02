//go:build windows

// Interactive 3D Slice Planes Simulation Dialog (M5) for Binols 7.2.2:
//   - Live 3D map mesh with translucent X & Y cutting planes and luminous intersection curves
//   - Real-time 2D X cross-section & Y cross-section curves
//   - Synchronized interactive mini-heatmap (click/drag moves slice planes + main table cursor)
//   - Interactive yaw/pitch 3D orbit by dragging on the 3D viewport
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package main

import (
	"fmt"
	"math"
	"syscall"
	"unsafe"

	"binols"
)

const (
	idMenuSlice3D = 1631

	idSl3BtnXPrev = 4260
	idSl3BtnXNext = 4261
	idSl3BtnYPrev = 4262
	idSl3BtnYNext = 4263
	idSl3BtnReset = 4264
	idSl3BtnClose = 4265
)

type slice3DDialogState struct {
	parent    *guiAppState
	hwnd      syscall.Handle
	rows      int
	cols      int
	vals      []float64
	minV      float64
	maxV      float64
	mapName   string
	unit      string
	sliceX    int // col index 0..cols-1
	sliceY    int // row index 0..rows-1
	yaw       float64
	pitch     float64
	drag3D    bool
	dragHeat  bool
	lastMX    int32
	lastMY    int32

	rect3D    gRect
	rectCurX  gRect
	rectCurY  gRect
	rectHeat  gRect

	btnXPrev syscall.Handle
	btnXNext syscall.Handle
	btnYPrev syscall.Handle
	btnYNext syscall.Handle
	btnReset syscall.Handle
	btnClose syscall.Handle
}

var activeSlice3DDlg *slice3DDialogState

func (g *guiAppState) abrirDialogoSimulacion3DSlice() {
	if activeSlice3DDlg != nil && activeSlice3DDlg.hwnd != 0 {
		activeSlice3DDlg.loadActiveMap()
		fnShowWindow.Call(uintptr(activeSlice3DDlg.hwnd), 9) // SW_RESTORE
		fnSetFocus.Call(uintptr(activeSlice3DDlg.hwnd))
		return
	}

	cls := utf16Ptr("BinolsSlice3DDlgClass")
	hCur, _, _ := fnLoadCursorW.Call(0, gIDCArrow)
	hIconBig, hIconSm := crearIconosPikachu()
	wc := gWndClassExW{
		cbSize:        uint32(unsafe.Sizeof(gWndClassExW{})),
		lpfnWndProc:   syscall.NewCallback(slice3DDlgWndProc),
		hInstance:     g.hInst,
		hIcon:         hIconBig,
		hCursor:       syscall.Handle(hCur),
		hbrBackground: g.brushBg,
		lpszClassName: cls,
		hIconSm:       hIconSm,
	}
	fnRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	dlg := &slice3DDialogState{
		parent: g,
		yaw:    0.65,
		pitch:  0.52,
	}
	dlg.loadActiveMap()
	activeSlice3DDlg = dlg

	style := uint32(gWSOverlappedWindow | gWSVisible | gWSClipChildren)
	dlgW, dlgH := ajustarTamanoVentanaCliente(1020, 640, style, 0)
	px, py := centrarVentanaSobrePadre(g.hwnd, dlgW, dlgH)

	hwnd, _, _ := fnCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(cls)),
		uintptr(unsafe.Pointer(utf16Ptr("Binols 7.3.2 — "+tr("sl3_dlg_title", "3D Slice Planes Simulation (X/Y Cross-Sections)")))),
		uintptr(style),
		uintptr(px), uintptr(py), uintptr(dlgW), uintptr(dlgH),
		uintptr(g.hwnd), 0, uintptr(g.hInst), 0,
	)
	if hwnd == 0 {
		activeSlice3DDlg = nil
		return
	}
	dlg.hwnd = syscall.Handle(hwnd)
	activarBarraTituloOscura(dlg.hwnd)
	aplicarIconoVentanaPikachu(dlg.hwnd, hIconBig, hIconSm)

	mkBtn := func(txt string, x, y, w, h int32, id uintptr) syscall.Handle {
		ch, _, _ := fnCreateWindowExW.Call(0,
			uintptr(unsafe.Pointer(utf16Ptr("BUTTON"))),
			uintptr(unsafe.Pointer(utf16Ptr(txt))),
			gWSChild|gWSVisible|gWSTabStop|gBSOwnerDraw,
			uintptr(x), uintptr(y), uintptr(w), uintptr(h),
			uintptr(dlg.hwnd), id, uintptr(g.hInst), 0)
		fnSendMessageW.Call(ch, gWMSetFont, uintptr(g.fontUI), 1)
		return syscall.Handle(ch)
	}

	dlg.btnXPrev = mkBtn(tr("sl3_x_prev", "Slice X -"), 16, 14, 150, 28, idSl3BtnXPrev)
	dlg.btnXNext = mkBtn(tr("sl3_x_next", "Slice X +"), 174, 14, 150, 28, idSl3BtnXNext)
	dlg.btnYPrev = mkBtn(tr("sl3_y_prev", "Slice Y -"), 332, 14, 150, 28, idSl3BtnYPrev)
	dlg.btnYNext = mkBtn(tr("sl3_y_next", "Slice Y +"), 490, 14, 150, 28, idSl3BtnYNext)
	dlg.btnReset = mkBtn(tr("sl3_reset", "Reset 3D View"), 648, 14, 200, 28, idSl3BtnReset)
	dlg.btnClose = mkBtn(tr("btn_close", "Close"), 884, 14, 120, 28, idSl3BtnClose)

	dlg.relayout()
	fnShowWindow.Call(uintptr(dlg.hwnd), gSWShow)
	fnUpdateWindow.Call(uintptr(dlg.hwnd))
}

func (dlg *slice3DDialogState) loadActiveMap() {
	g := dlg.parent
	dlg.rows, dlg.cols = 0, 0
	dlg.vals = nil
	dlg.mapName = ""
	dlg.unit = ""

	if g != nil && g.img != nil && g.ecu != nil && g.selCharIdx >= 0 && g.selCharIdx < len(g.ecu.Caracteristicas) {
		c := &g.ecu.Caracteristicas[g.selCharIdx]
		if c.Address != nil {
			off := *c.Address
			if r, ok := g.ecu.ResolverDireccion(g.img, *c.Address); ok {
				off = r
			}
			rows, cols, elemSz, _ := mapCellDimsAndSpan(c)
			if rows >= 2 && cols >= 2 && rows*cols <= 16384 {
				vals := make([]float64, rows*cols)
				minV, maxV := math.Inf(1), math.Inf(-1)
				var cm *binols.CompuMethod
				if m, ok := g.ecu.CompuMethods[c.Conversion]; ok && m.TieneLinear {
					cm = &m
				}
				for r := 0; r < rows; r++ {
					for col := 0; col < cols; col++ {
						addr := off + uint64(r*cols+col)*uint64(elemSz)
						v, err := binols.LeerValor(g.img, addr, c.Format, c.ByteOrder, c.Format.Tamano())
						val := 0.0
						if err == nil {
							if v.Kind == binols.ValorReal {
								val = v.Real
							} else {
								val = float64(v.Entero)
							}
							if cm != nil {
								val = val*cm.CoeffsLinear[0] + cm.CoeffsLinear[1]
							}
						}
						vals[r*cols+col] = val
						if val < minV {
							minV = val
						}
						if val > maxV {
							maxV = val
						}
					}
				}
				dlg.rows, dlg.cols = rows, cols
				dlg.vals = vals
				dlg.minV, dlg.maxV = minV, maxV
				dlg.mapName = c.Nombre
				dlg.unit = c.Unit
				dlg.sliceX = clampIntSlice(g.selCol, 0, cols-1)
				dlg.sliceY = clampIntSlice(g.selRow, 0, rows-1)
				return
			}
		}
	}

	// Demo preview surface when no 2D map is open yet so the 3D Slice simulation is always inspectable
	dlg.rows, dlg.cols = 12, 12
	dlg.vals = make([]float64, 144)
	dlg.minV, dlg.maxV = 0, 100
	for r := 0; r < 12; r++ {
		for c := 0; c < 12; c++ {
			x := float64(c) / 11.0
			y := float64(r) / 11.0
			v := 20.0 + 65.0*math.Sin(x*math.Pi*0.85)*math.Sin(y*math.Pi*0.85) + 15.0*x*y
			dlg.vals[r*12+c] = v
		}
	}
	dlg.mapName = "Demo Surface (Select a 2D map)"
	dlg.unit = "%"
	dlg.sliceX, dlg.sliceY = 6, 6
}

func clampIntSlice(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func (dlg *slice3DDialogState) syncCursorToMain() {
	g := dlg.parent
	if g == nil || g.ecu == nil || g.selCharIdx < 0 {
		return
	}
	g.selRow, g.selCol = dlg.sliceY, dlg.sliceX
	g.selRowStart, g.selColStart = dlg.sliceY, dlg.sliceX
	if g.canvas != 0 {
		fnInvalidateRect.Call(uintptr(g.canvas), 0, 0)
	}
}

func (dlg *slice3DDialogState) relayout() {
	if dlg == nil || dlg.hwnd == 0 {
		return
	}
	var rc gRect
	fnGetClientRect.Call(uintptr(dlg.hwnd), uintptr(unsafe.Pointer(&rc)))
	cw, ch := rc.Right-rc.Left, rc.Bottom-rc.Top
	if cw < 760 || ch < 420 {
		return
	}
	const pad = int32(16)
	btnW := int32(142)
	fnMoveWindow.Call(uintptr(dlg.btnXPrev), uintptr(pad), 14, uintptr(btnW), 28, 1)
	fnMoveWindow.Call(uintptr(dlg.btnXNext), uintptr(pad+btnW+8), 14, uintptr(btnW), 28, 1)
	fnMoveWindow.Call(uintptr(dlg.btnYPrev), uintptr(pad+2*(btnW+8)), 14, uintptr(btnW), 28, 1)
	fnMoveWindow.Call(uintptr(dlg.btnYNext), uintptr(pad+3*(btnW+8)), 14, uintptr(btnW), 28, 1)
	fnMoveWindow.Call(uintptr(dlg.btnClose), uintptr(cw-pad-120), 14, 120, 28, 1)
	rstX := pad + 4*(btnW+8)
	rstW := cw - pad - 120 - 8 - rstX
	if rstW < 150 {
		rstW = 150
	}
	fnMoveWindow.Call(uintptr(dlg.btnReset), uintptr(rstX), 14, uintptr(rstW), 28, 1)

	topY := int32(52)
	botY := ch - 34
	leftW := int32(float64(cw-3*pad) * 0.60)
	dlg.rect3D = gRect{Left: pad, Top: topY, Right: pad + leftW, Bottom: botY}

	rx1 := pad + leftW + pad
	rx2 := cw - pad
	panelH := (botY - topY - 16) / 3
	dlg.rectCurX = gRect{Left: rx1, Top: topY, Right: rx2, Bottom: topY + panelH}
	dlg.rectCurY = gRect{Left: rx1, Top: topY + panelH + 8, Right: rx2, Bottom: topY + 2*panelH + 8}
	dlg.rectHeat = gRect{Left: rx1, Top: topY + 2*panelH + 16, Right: rx2, Bottom: botY}
	fnInvalidateRect.Call(uintptr(dlg.hwnd), 0, 0)
}

func (dlg *slice3DDialogState) project3D(r, c, zNorm float64, box gRect) (int32, int32) {
	nx := (c/math.Max(1, float64(dlg.cols-1)) - 0.5) * 2.0
	ny := (r/math.Max(1, float64(dlg.rows-1)) - 0.5) * 2.0
	nz := (zNorm - 0.45) * 1.15
	cy, sy := math.Cos(dlg.yaw), math.Sin(dlg.yaw)
	cp, sp := math.Cos(dlg.pitch), math.Sin(dlg.pitch)

	rx := nx*cy - ny*sy
	ry := nx*sy + ny*cy
	rz := nz*cp + ry*sp
	depth := 3.6 - (ry*cp - nz*sp)
	if depth < 0.8 {
		depth = 0.8
	}
	bw := float64(box.Right - box.Left)
	bh := float64(box.Bottom - box.Top)
	scale := math.Min(bw, bh) * 0.52
	sx := float64(box.Left+box.Right)*0.5 + (rx/depth)*scale*2.2
	sy2 := float64(box.Top+box.Bottom)*0.54 - (rz/depth)*scale*2.2
	return int32(sx), int32(sy2)
}

func (dlg *slice3DDialogState) pintar(hdc syscall.Handle, cw, ch int32) {
	th := currentTheme()
	fillSolidRect(hdc, 0, 0, cw, ch, th.Bg.r, th.Bg.g, th.Bg.b)
	span := dlg.maxV - dlg.minV
	if span < 1e-9 {
		span = 1
	}

	// 1. 3D Surface + Luminous X & Y Slice Curves
	r3 := dlg.rect3D
	bg3 := darkenRGB(th.Bg, 0.20)
	fillSolidRect(hdc, r3.Left, r3.Top, r3.Right, r3.Bottom, bg3.r, bg3.g, bg3.b)
	frameSolidRect(hdc, r3.Left, r3.Top, r3.Right, r3.Bottom, th.Border.r, th.Border.g, th.Border.b)

	// Wireframe mesh
	for r := 0; r < dlg.rows; r++ {
		for c := 0; c < dlg.cols; c++ {
			zn := (dlg.vals[r*dlg.cols+c] - dlg.minV) / span
			x0, y0 := dlg.project3D(float64(r), float64(c), zn, r3)
			cr, cg, cb := colorMapaCalor(zn)
			if c+1 < dlg.cols {
				znR := (dlg.vals[r*dlg.cols+c+1] - dlg.minV) / span
				x1, y1 := dlg.project3D(float64(r), float64(c+1), znR, r3)
				drawLine(hdc, x0, y0, x1, y1, 1, cr, cg, cb)
			}
			if r+1 < dlg.rows {
				znD := (dlg.vals[(r+1)*dlg.cols+c] - dlg.minV) / span
				x2, y2 := dlg.project3D(float64(r+1), float64(c), znD, r3)
				drawLine(hdc, x0, y0, x2, y2, 1, cr, cg, cb)
			}
		}
	}

	// Translucent slice plane wireframe frame + glowing X-slice curve (row = sliceY, cyan)
	for c := 0; c < dlg.cols; c++ {
		zn := (dlg.vals[dlg.sliceY*dlg.cols+c] - dlg.minV) / span
		xb, yb := dlg.project3D(float64(dlg.sliceY), float64(c), 0, r3)
		xt, yt := dlg.project3D(float64(dlg.sliceY), float64(c), zn, r3)
		drawLine(hdc, xb, yb, xt, yt, 1, 0x20, 0x90, 0xB8)
		if c+1 < dlg.cols {
			zn2 := (dlg.vals[dlg.sliceY*dlg.cols+c+1] - dlg.minV) / span
			xt2, yt2 := dlg.project3D(float64(dlg.sliceY), float64(c+1), zn2, r3)
			drawLine(hdc, xt, yt, xt2, yt2, 3, 0x38, 0xE8, 0xFF)
		}
	}
	// Glowing Y-slice curve (col = sliceX, amber)
	for r := 0; r < dlg.rows; r++ {
		zn := (dlg.vals[r*dlg.cols+dlg.sliceX] - dlg.minV) / span
		xb, yb := dlg.project3D(float64(r), float64(dlg.sliceX), 0, r3)
		xt, yt := dlg.project3D(float64(r), float64(dlg.sliceX), zn, r3)
		drawLine(hdc, xb, yb, xt, yt, 1, 0xB8, 0x7A, 0x20)
		if r+1 < dlg.rows {
			zn2 := (dlg.vals[(r+1)*dlg.cols+dlg.sliceX] - dlg.minV) / span
			xt2, yt2 := dlg.project3D(float64(r+1), float64(dlg.sliceX), zn2, r3)
			drawLine(hdc, xt, yt, xt2, yt2, 3, 0xFF, 0xC4, 0x38)
		}
	}
	// Intersection marker dot
	zInter := dlg.vals[dlg.sliceY*dlg.cols+dlg.sliceX]
	ix, iy := dlg.project3D(float64(dlg.sliceY), float64(dlg.sliceX), (zInter-dlg.minV)/span, r3)
	fillSolidRect(hdc, ix-5, iy-5, ix+5, iy+5, 0xFF, 0xFF, 0xFF)
	frameSolidRect(hdc, ix-5, iy-5, ix+5, iy+5, 0xFF, 0x50, 0x50)
	drawTextAt(hdc, dlg.parent.fontMono,
		fmt.Sprintf("%s | X=%d Y=%d | Z=%.2f %s", dlg.mapName, dlg.sliceX, dlg.sliceY, zInter, dlg.unit),
		r3.Left+10, r3.Top+6, r3.Right-10, r3.Top+26, th.Accent.r, th.Accent.g, th.Accent.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000|0x00000800)

	// 2. X Cross-Section 2D Curve (row sliceY)
	dlg.pintarCurvaSlice(hdc, dlg.rectCurX, fmt.Sprintf("X Slice (Row %d)", dlg.sliceY), dlg.cols, dlg.sliceX, rgbColor{0x38, 0xE8, 0xFF}, func(i int) float64 {
		return dlg.vals[dlg.sliceY*dlg.cols+i]
	}, span)

	// 3. Y Cross-Section 2D Curve (col sliceX)
	dlg.pintarCurvaSlice(hdc, dlg.rectCurY, fmt.Sprintf("Y Slice (Col %d)", dlg.sliceX), dlg.rows, dlg.sliceY, rgbColor{0xFF, 0xC4, 0x38}, func(i int) float64 {
		return dlg.vals[i*dlg.cols+dlg.sliceX]
	}, span)

	// 4. Synchronized Interactive Mini-Heatmap
	hr := dlg.rectHeat
	fillSolidRect(hdc, hr.Left, hr.Top, hr.Right, hr.Bottom, bg3.r, bg3.g, bg3.b)
	frameSolidRect(hdc, hr.Left, hr.Top, hr.Right, hr.Bottom, th.Border.r, th.Border.g, th.Border.b)
	drawTextAt(hdc, dlg.parent.fontMono, tr("sl3_heat_hdr", "Mini-Heatmap (Click/Drag to move X/Y slices)"),
		hr.Left+8, hr.Top+2, hr.Right-8, hr.Top+22, th.Muted.r, th.Muted.g, th.Muted.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000)

	hx1, hy1 := hr.Left+8, hr.Top+24
	hw, hh := hr.Right-hr.Left-16, hr.Bottom-hr.Top-30
	if hw > 10 && hh > 10 && dlg.rows > 0 && dlg.cols > 0 {
		for r := 0; r < dlg.rows; r++ {
			cy1 := hy1 + int32(r*int(hh)/dlg.rows)
			cy2 := hy1 + int32((r+1)*int(hh)/dlg.rows)
			for c := 0; c < dlg.cols; c++ {
				cx1 := hx1 + int32(c*int(hw)/dlg.cols)
				cx2 := hx1 + int32((c+1)*int(hw)/dlg.cols)
				zn := (dlg.vals[r*dlg.cols+c] - dlg.minV) / span
				cr, cg, cb := colorMapaCalor(zn)
				fillSolidRect(hdc, cx1, cy1, cx2, cy2, cr, cg, cb)
				if r == dlg.sliceY && c == dlg.sliceX {
					frameSolidRect(hdc, cx1, cy1, cx2, cy2, 0xFF, 0xFF, 0xFF)
				}
			}
		}
		// Crosshair lines on mini-heatmap
		ly := hy1 + int32((dlg.sliceY*2+1)*int(hh)/(dlg.rows*2))
		lx := hx1 + int32((dlg.sliceX*2+1)*int(hw)/(dlg.cols*2))
		drawLine(hdc, hx1, ly, hx1+hw, ly, 2, 0x38, 0xE8, 0xFF)
		drawLine(hdc, lx, hy1, lx, hy1+hh, 2, 0xFF, 0xC4, 0x38)
	}

	// Footer hint
	drawTextAt(hdc, dlg.parent.fontUI,
		tr("sl3_footer_hint", "Drag 3D viewport to orbit | Click/drag Mini-Heatmap to slide X & Y cutting planes live"),
		16, ch-28, cw-16, ch-6, th.Muted.r, th.Muted.g, th.Muted.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000)
}

func (dlg *slice3DDialogState) pintarCurvaSlice(hdc syscall.Handle, r gRect, title string, count, activeIdx int, col rgbColor, getV func(int) float64, span float64) {
	th := currentTheme()
	bg := darkenRGB(th.Bg, 0.20)
	fillSolidRect(hdc, r.Left, r.Top, r.Right, r.Bottom, bg.r, bg.g, bg.b)
	frameSolidRect(hdc, r.Left, r.Top, r.Right, r.Bottom, th.Border.r, th.Border.g, th.Border.b)
	drawTextAt(hdc, dlg.parent.fontMono, title, r.Left+8, r.Top+2, r.Right-8, r.Top+22, col.r, col.g, col.b, gDTLeft|gDTVCenter|gDTSingleLine)

	px1, py1 := r.Left+12, r.Top+26
	pw, ph := r.Right-r.Left-24, r.Bottom-r.Top-34
	if pw < 20 || ph < 20 || count < 2 {
		return
	}
	var prevX, prevY int32
	for i := 0; i < count; i++ {
		zn := (getV(i) - dlg.minV) / span
		if zn < 0 {
			zn = 0
		} else if zn > 1 {
			zn = 1
		}
		x := px1 + int32(float64(i)/float64(count-1)*float64(pw))
		y := py1 + ph - int32(zn*float64(ph))
		if i > 0 {
			drawLine(hdc, prevX, prevY, x, y, 2, col.r, col.g, col.b)
		}
		if i == activeIdx {
			drawLine(hdc, x, py1, x, py1+ph, 1, 0xFF, 0xFF, 0xFF)
			fillSolidRect(hdc, x-4, y-4, x+4, y+4, 0xFF, 0xFF, 0xFF)
		}
		prevX, prevY = x, y
	}
}

func (dlg *slice3DDialogState) updateHeatmapFromPoint(x, y int32) {
	hr := dlg.rectHeat
	hx1, hy1 := hr.Left+8, hr.Top+24
	hw, hh := hr.Right-hr.Left-16, hr.Bottom-hr.Top-30
	if hw <= 0 || hh <= 0 || dlg.cols <= 0 || dlg.rows <= 0 {
		return
	}
	c := int(float64(x-hx1) / float64(hw) * float64(dlg.cols))
	r := int(float64(y-hy1) / float64(hh) * float64(dlg.rows))
	dlg.sliceX = clampIntSlice(c, 0, dlg.cols-1)
	dlg.sliceY = clampIntSlice(r, 0, dlg.rows-1)
	dlg.syncCursorToMain()
	fnInvalidateRect.Call(uintptr(dlg.hwnd), 0, 0)
}

func slice3DDlgWndProc(hwnd syscall.Handle, msg uint32, wParam, lParam uintptr) uintptr {
	dlg := activeSlice3DDlg
	if dlg == nil || dlg.hwnd != hwnd {
		r, _, _ := fnDefWindowProcW.Call(uintptr(hwnd), uintptr(msg), wParam, lParam)
		return r
	}
	g := dlg.parent
	switch msg {
	case gWMGetMinMaxInfo:
		if lParam != 0 {
			mmi := (*aiMinMaxInfo)(ptrFromLParam(lParam))
			mmi.MinTrackSize.X = 860
			mmi.MinTrackSize.Y = 500
			return 0
		}
	case gWMSize:
		dlg.relayout()
		return 0
	case gWMEraseBkgnd:
		return 1
	case gWMDrawItem:
		if lParam != 0 {
			dis := (*drawItemStruct)(ptrFromLParam(lParam))
			dibujarBotonDialogoOscuro(dis, dis.ctlID == idSl3BtnReset, false, g.fontUI)
			return 1
		}
	case gWMPaint:
		var ps gPaintStruct
		hdc, _, _ := fnBeginPaint.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&ps)))
		if hdc != 0 {
			var cr gRect
			fnGetClientRect.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&cr)))
			cw, ch := cr.Right-cr.Left, cr.Bottom-cr.Top
			if cw > 0 && ch > 0 {
				mdc, _, _ := fnCreateCompatibleDC.Call(hdc)
				mbm, _, _ := fnCreateCompatibleBitmap.Call(hdc, uintptr(cw), uintptr(ch))
				oldB, _, _ := fnSelectObject.Call(mdc, mbm)
				dlg.pintar(syscall.Handle(mdc), cw, ch)
				fnBitBlt.Call(hdc, 0, 0, uintptr(cw), uintptr(ch), mdc, 0, 0, gSRCCOPY)
				fnSelectObject.Call(mdc, oldB)
				fnDeleteObject.Call(mbm)
				fnDeleteDC.Call(mdc)
			}
			fnEndPaint.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&ps)))
		}
		return 0
	case gWMLButtonDown:
		x := int32(int16(lParam & 0xFFFF))
		y := int32(int16((lParam >> 16) & 0xFFFF))
		if x >= dlg.rectHeat.Left && x <= dlg.rectHeat.Right && y >= dlg.rectHeat.Top+22 && y <= dlg.rectHeat.Bottom {
			dlg.dragHeat = true
			fnSetCapture.Call(uintptr(hwnd))
			dlg.updateHeatmapFromPoint(x, y)
			return 0
		}
		if x >= dlg.rect3D.Left && x <= dlg.rect3D.Right && y >= dlg.rect3D.Top && y <= dlg.rect3D.Bottom {
			dlg.drag3D = true
			dlg.lastMX, dlg.lastMY = x, y
			fnSetCapture.Call(uintptr(hwnd))
			return 0
		}
	case gWMMouseMove:
		x := int32(int16(lParam & 0xFFFF))
		y := int32(int16((lParam >> 16) & 0xFFFF))
		if dlg.dragHeat {
			dlg.updateHeatmapFromPoint(x, y)
			return 0
		}
		if dlg.drag3D {
			dlg.yaw += float64(x-dlg.lastMX) * 0.012
			dlg.pitch += float64(y-dlg.lastMY) * 0.010
			if dlg.pitch < 0.12 {
				dlg.pitch = 0.12
			} else if dlg.pitch > 1.35 {
				dlg.pitch = 1.35
			}
			dlg.lastMX, dlg.lastMY = x, y
			fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			return 0
		}
	case gWMLButtonUp:
		if dlg.drag3D || dlg.dragHeat {
			dlg.drag3D, dlg.dragHeat = false, false
			fnReleaseCapture.Call()
			return 0
		}
	case gWMCommand:
		switch uint32(wParam & 0xFFFF) {
		case idSl3BtnXPrev:
			dlg.sliceX = clampIntSlice(dlg.sliceX-1, 0, dlg.cols-1)
			dlg.syncCursorToMain()
			fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			return 0
		case idSl3BtnXNext:
			dlg.sliceX = clampIntSlice(dlg.sliceX+1, 0, dlg.cols-1)
			dlg.syncCursorToMain()
			fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			return 0
		case idSl3BtnYPrev:
			dlg.sliceY = clampIntSlice(dlg.sliceY-1, 0, dlg.rows-1)
			dlg.syncCursorToMain()
			fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			return 0
		case idSl3BtnYNext:
			dlg.sliceY = clampIntSlice(dlg.sliceY+1, 0, dlg.rows-1)
			dlg.syncCursorToMain()
			fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			return 0
		case idSl3BtnReset:
			dlg.yaw, dlg.pitch = 0.65, 0.52
			dlg.loadActiveMap()
			fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			return 0
		case idSl3BtnClose:
			fnDestroyWindow.Call(uintptr(hwnd))
			return 0
		}
	case gWMClose:
		fnDestroyWindow.Call(uintptr(hwnd))
		return 0
	case gWMDestroy:
		activeSlice3DDlg = nil
		return 0
	}
	r, _, _ := fnDefWindowProcW.Call(uintptr(hwnd), uintptr(msg), wParam, lParam)
	return r
}
