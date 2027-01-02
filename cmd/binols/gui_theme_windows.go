//go:build windows

// Dark Modern theme engine for the binols Win32 GUI:
//   - Windows 10/11 DWM Dark Title Bar activation.
//   - Owner-draw semantic buttons, vector GDI icons, dark tabs, and segmented filters.
//   - Native Win32 tooltips and pill-based status bar rendering.
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package main

import (
	"fmt"
	"path/filepath"
	"sync"
	"syscall"
	"unsafe"

	"binols/ui"
)

var (
	dwmapi                  = syscall.NewLazyDLL("dwmapi.dll")
	msimg32                 = syscall.NewLazyDLL("msimg32.dll")
	fnDwmSetWindowAttribute = dwmapi.NewProc("DwmSetWindowAttribute")
	fnGradientFill          = msimg32.NewProc("GradientFill")
	fnGetConsoleWindow      = k32.NewProc("GetConsoleWindow")
	fnGetConsoleProcessList = k32.NewProc("GetConsoleProcessList")
	fnGetKeyState           = u32.NewProc("GetKeyState")
	fnSetFocus              = u32.NewProc("SetFocus")
	fnGetFocus              = u32.NewProc("GetFocus")
	fnGetDC                 = u32.NewProc("GetDC")
	fnReleaseDC             = u32.NewProc("ReleaseDC")
	fnGetTextFaceW          = g32.NewProc("GetTextFaceW")
	fnAddFontMemResourceEx  = g32.NewProc("AddFontMemResourceEx")
	fnCreateRoundRectRgn    = g32.NewProc("CreateRoundRectRgn")
	fnExtSelectClipRgn      = g32.NewProc("ExtSelectClipRgn")
	fnSaveDC                = g32.NewProc("SaveDC")
	fnRestoreDC             = g32.NewProc("RestoreDC")
	fnGetStockObject        = g32.NewProc("GetStockObject")
)

type gTriVertex struct {
	X     int32
	Y     int32
	Red   uint16
	Green uint16
	Blue  uint16
	Alpha uint16
}

type gGradientRect struct {
	UpperLeft  uint32
	LowerRight uint32
}

const (
	gGradFillRectH = 0x00000000
	gGradFillRectV = 0x00000001
	gNullBrush     = 5
	gRgnAnd        = 1
)

var (
	fontsOnce          sync.Once
	embeddedFontsReady bool
	embeddedFontHandles []uintptr
)

// cargarFuentesEmbebidas registra en memoria las fuentes Geist y Geist Mono
// (vercel/geist-font, SIL OFL 1.1) vía Win32 AddFontMemResourceEx sin instalar nada en el sistema.
func cargarFuentesEmbebidas() {
	fontsOnce.Do(func() {
		blobs := [][]byte{
			ui.FontGeistRegular,
			ui.FontGeistMedium,
			ui.FontGeistSemiBold,
			ui.FontGeistBold,
			ui.FontGeistMonoRegular,
		}
		loaded := 0
		for _, b := range blobs {
			if len(b) == 0 {
				continue
			}
			var nFonts uint32
			h, _, _ := fnAddFontMemResourceEx.Call(
				uintptr(unsafe.Pointer(&b[0])),
				uintptr(len(b)),
				0,
				uintptr(unsafe.Pointer(&nFonts)),
			)
			if h != 0 && nFonts > 0 {
				embeddedFontHandles = append(embeddedFontHandles, h)
				loaded++
			}
		}
		embeddedFontsReady = loaded > 0
	})
}

// crearFuenteUI crea una fuente proporcional moderna y estética (Geist, con fallback a Segoe UI Variable / Segoe UI)
// usando ClearType (CLEARTYPE_QUALITY=5) para menús, botones, pestañas, títulos y tablas.
func crearFuenteUI(heightPx uint32, weight int32) syscall.Handle {
	cargarFuentesEmbebidas()
	face := "Segoe UI"
	w := weight
	if embeddedFontsReady {
		switch {
		case weight >= 700:
			face = "Geist"
			w = 700
		case weight >= 600:
			face = "Geist SemiBold"
			w = 600
		case weight >= 500:
			face = "Geist Medium"
			w = 500
		default:
			face = "Geist"
			w = 400
		}
	}
	h, _, _ := fnCreateFontW.Call(
		uintptr(^uiFontPx(heightPx)), 0, 0, 0, uintptr(w),
		0, 0, 0, 1, 0, 0, 5, 0,
		uintptr(unsafe.Pointer(utf16Ptr(face))),
	)
	return syscall.Handle(h)
}

// crearFuenteMono crea una fuente técnica geométrica moderna (Geist Mono, con fallback a Consolas)
// con ClearType (CLEARTYPE_QUALITY=5) para Hexdump y direcciones alineadas.
func crearFuenteMono(heightPx uint32, weight int32) syscall.Handle {
	cargarFuentesEmbebidas()
	face := "Consolas"
	if embeddedFontsReady {
		face = "Geist Mono"
	}
	h, _, _ := fnCreateFontW.Call(
		uintptr(^uiFontPx(heightPx)), 0, 0, 0, uintptr(weight),
		0, 0, 0, 1, 0, 0, 5, 0x31,
		uintptr(unsafe.Pointer(utf16Ptr(face))),
	)
	return syscall.Handle(h)
}

func activarBarraTituloOscura(hwnd syscall.Handle) {
	val := uint32(1)
	// DWMWA_USE_IMMERSIVE_DARK_MODE = 20 (Win11 / Win10 20H1+) y fallback 19
	fnDwmSetWindowAttribute.Call(uintptr(hwnd), 20, uintptr(unsafe.Pointer(&val)), 4)
	fnDwmSetWindowAttribute.Call(uintptr(hwnd), 19, uintptr(unsafe.Pointer(&val)), 4)
	th := currentTheme()
	corner := th.Win11Round
	if corner == 0 {
		corner = 2
	}
	fnDwmSetWindowAttribute.Call(uintptr(hwnd), 33, uintptr(unsafe.Pointer(&corner)), 4)
	bdCol := uint32(th.Border.r) | (uint32(th.Border.g) << 8) | (uint32(th.Border.b) << 16)
	if th.Style == "glass" {
		bdCol = uint32(th.Accent.r) | (uint32(th.Accent.g) << 8) | (uint32(th.Accent.b) << 16)
	}
	fnDwmSetWindowAttribute.Call(uintptr(hwnd), 34, uintptr(unsafe.Pointer(&bdCol)), 4)
	capCol := uint32(th.Panel.r) | (uint32(th.Panel.g) << 8) | (uint32(th.Panel.b) << 16)
	fnDwmSetWindowAttribute.Call(uintptr(hwnd), 35, uintptr(unsafe.Pointer(&capCol)), 4)
}

const (
	gTTSAlwaysTip = 0x01
	gTTSNoPrefix  = 0x02
	gTTFSubClass  = 0x0010
	gTTFIdIsHwnd  = 0x0001
	gTTMAddToolW       = 0x0400 + 50
	gTTMUpdateTipTextW = 0x0400 + 57
	gTTMSetMaxTip      = 0x0400 + 24

	gWMKeyDown   = 0x0100
	gWMMouseWhl  = 0x020A
	gVKReturn    = 0x0D
	gVKControl   = 0x11
	gVKEscape    = 0x1B
	gVKLeft      = 0x25
	gVKUp        = 0x26
	gVKRight     = 0x27
	gVKDown      = 0x28

	idTabBase     = 1400 // 1400..1407 para las 8 pestanas oscuras owner-draw
	idFiltroTodos = 1420
	idFiltroMapas = 1421
	idFiltroVals  = 1422
	gLVMGetItemCount = 0x1004
)

type gToolInfoW struct {
	cbSize     uint32
	uFlags     uint32
	hwnd       syscall.Handle
	uId        uintptr
	rect       gRect
	hinst      syscall.Handle
	lpszText   *uint16
	lParam     uintptr
	lpReserved unsafe.Pointer
}

type rgbColor struct{ r, g, b uint8 }

func blendRGB(a, b rgbColor, t float64) rgbColor {
	if t <= 0 {
		return a
	}
	if t >= 1 {
		return b
	}
	return rgbColor{
		r: uint8(float64(a.r) + (float64(b.r)-float64(a.r))*t + 0.5),
		g: uint8(float64(a.g) + (float64(b.g)-float64(a.g))*t + 0.5),
		b: uint8(float64(a.b) + (float64(b.b)-float64(a.b))*t + 0.5),
	}
}

func lightenRGB(c rgbColor, amt float64) rgbColor {
	return blendRGB(c, rgbColor{0xE8, 0xEE, 0xF8}, amt)
}

func darkenRGB(c rgbColor, amt float64) rgbColor {
	return blendRGB(c, rgbColor{0x0A, 0x0D, 0x13}, amt)
}

// fillGradRectV rellena un rectángulo con un degradado lineal vertical suave (msimg32!GradientFill).
func fillGradRectV(hdc syscall.Handle, x1, y1, x2, y2 int32, top, bot rgbColor) {
	if x2 <= x1 || y2 <= y1 {
		return
	}
	verts := [2]gTriVertex{
		{X: x1, Y: y1, Red: uint16(top.r) << 8, Green: uint16(top.g) << 8, Blue: uint16(top.b) << 8, Alpha: 0xFF00},
		{X: x2, Y: y2, Red: uint16(bot.r) << 8, Green: uint16(bot.g) << 8, Blue: uint16(bot.b) << 8, Alpha: 0xFF00},
	}
	mesh := gGradientRect{UpperLeft: 0, LowerRight: 1}
	fnGradientFill.Call(uintptr(hdc), uintptr(unsafe.Pointer(&verts[0])), 2, uintptr(unsafe.Pointer(&mesh)), 1, gGradFillRectV)
}

// fillGradRectH rellena un rectángulo con un degradado lineal horizontal suave (msimg32!GradientFill).
func fillGradRectH(hdc syscall.Handle, x1, y1, x2, y2 int32, left, right rgbColor) {
	if x2 <= x1 || y2 <= y1 {
		return
	}
	verts := [2]gTriVertex{
		{X: x1, Y: y1, Red: uint16(left.r) << 8, Green: uint16(left.g) << 8, Blue: uint16(left.b) << 8, Alpha: 0xFF00},
		{X: x2, Y: y2, Red: uint16(right.r) << 8, Green: uint16(right.g) << 8, Blue: uint16(right.b) << 8, Alpha: 0xFF00},
	}
	mesh := gGradientRect{UpperLeft: 0, LowerRight: 1}
	fnGradientFill.Call(uintptr(hdc), uintptr(unsafe.Pointer(&verts[0])), 2, uintptr(unsafe.Pointer(&mesh)), 1, gGradFillRectH)
}

// drawGlassSurface pinta una superficie satinada moderna con degradado vertical, esquinas suavizadas,
// brillo especular superior de 1px y borde fino integrado (sin marcos planos genéricos).
func drawGlassSurface(hdc syscall.Handle, x1, y1, x2, y2, radius int32, top, bot, border, topRim rgbColor, drawRim bool) {
	if x2-x1 < 3 || y2-y1 < 3 {
		fillSolidRect(hdc, x1, y1, x2, y2, top.r, top.g, top.b)
		return
	}
	if radius > 0 {
		saved, _, _ := fnSaveDC.Call(uintptr(hdc))
		rgn, _, _ := fnCreateRoundRectRgn.Call(uintptr(x1), uintptr(y1), uintptr(x2+1), uintptr(y2+1), uintptr(radius), uintptr(radius))
		if rgn != 0 {
			fnExtSelectClipRgn.Call(uintptr(hdc), rgn, gRgnAnd)
			fillGradRectV(hdc, x1, y1, x2, y2, top, bot)
			if drawRim && x2-x1 > 6 {
				drawLine(hdc, x1+2, y1+1, x2-2, y1+1, 1, topRim.r, topRim.g, topRim.b)
			}
			fnRestoreDC.Call(uintptr(hdc), saved)
			fnDeleteObject.Call(rgn)
		} else {
			fnRestoreDC.Call(uintptr(hdc), saved)
			fillGradRectV(hdc, x1, y1, x2, y2, top, bot)
		}
		// Borde redondeado nítido de 1px con pincel nulo
		nullBr, _, _ := fnGetStockObject.Call(gNullBrush)
		pen, _, _ := fnCreatePen.Call(gPSSolid, 1, gRGB(border.r, border.g, border.b))
		ob, _, _ := fnSelectObject.Call(uintptr(hdc), nullBr)
		op, _, _ := fnSelectObject.Call(uintptr(hdc), pen)
		fnRoundRect.Call(uintptr(hdc), uintptr(x1), uintptr(y1), uintptr(x2), uintptr(y2), uintptr(radius), uintptr(radius))
		fnSelectObject.Call(uintptr(hdc), ob)
		fnSelectObject.Call(uintptr(hdc), op)
		fnDeleteObject.Call(pen)
		return
	}
	fillGradRectV(hdc, x1, y1, x2, y2, top, bot)
	if drawRim && x2-x1 > 4 {
		drawLine(hdc, x1+1, y1+1, x2-1, y1+1, 1, topRim.r, topRim.g, topRim.b)
	}
	frameSolidRect(hdc, x1, y1, x2, y2, border.r, border.g, border.b)
}

// drawFeatherGlowLine dibuja una línea de acento horizontal con degradado suave en los extremos (glow difuminado).
func drawFeatherGlowLine(hdc syscall.Handle, x1, y1, x2, y2 int32, edge, peak rgbColor) {
	if x2-x1 < 6 || y2 <= y1 {
		return
	}
	mid := x1 + (x2-x1)/2
	fillGradRectH(hdc, x1, y1, mid, y2, edge, peak)
	fillGradRectH(hdc, mid, y1, x2, y2, peak, edge)
}

func ocultarConsolaSiPropia(autoCloseMs int) {
	if autoCloseMs > 0 {
		return
	}
	hwCon, _, _ := fnGetConsoleWindow.Call()
	if hwCon == 0 {
		return
	}
	var pids [4]uint32
	n, _, _ := fnGetConsoleProcessList.Call(uintptr(unsafe.Pointer(&pids[0])), 4)
	// Si n == 1, Windows creo una consola nueva exclusivamente para este binario (doble clic / acceso directo)
	if n == 1 {
		fnShowWindow.Call(hwCon, gSWHide)
	}
}

func (g *guiAppState) colorAcentoBoton(id uint32) (rgbColor, bool) {
	switch id {
	case idMenuAbrirA2L:
		return rgbColor{0x63, 0x66, 0xF1}, true // índigo
	case idMenuAbrirBin, idMenuExportCSV:
		return rgbColor{0x38, 0xBD, 0xF8}, true // cian archivo
	case idMenuGuardarBin, idMenuAplicarVal:
		return rgbColor{0x22, 0xC5, 0x5E}, true // verde esmeralda
	case idMenuVerificar:
		return rgbColor{0x10, 0xB9, 0x81}, true // verde agua
	case idMenuMapa2D, idMenuGrafica2D, idMenuSup3D, idMenuHexdump, idMenuToggle2D3D:
		return rgbColor{0x0E, 0xA5, 0xE9}, true // azul telemetría
	case idMenuChecksums, idMenuQuickFix, idMenuMasPct, idMenuMenosPct:
		return rgbColor{0xF5, 0x9E, 0x0B}, true // ámbar diagnóstico/ajuste
	case idMenuDTCManager:
		return rgbColor{0xF9, 0x73, 0x16}, true // naranja alerta DTC Off
	case idMenuRecipesHub:
		return rgbColor{0x06, 0xB6, 0xD4}, true // cian-esmeralda Módulos ECU OFF
	case idMenuRestaurar:
		return rgbColor{0xEF, 0x44, 0x44}, true // rojo coral restaurar
	case idMenuAIAssistant:
		return rgbColor{0xA8, 0x55, 0xF7}, true // violeta asistente IA
	case idMenuNeuralPacks:
		return rgbColor{0x14, 0xB8, 0xA6}, true // turquesa red neuronal
	case idMenuBit8, idMenuBit16, idMenuBit32, idMenuLoHi, idMenuHiLo, idMenuBaseHex, idMenuBaseDec:
		return rgbColor{0x0E, 0xA5, 0xE9}, false
	}
	return rgbColor{0x64, 0x74, 0x8B}, false
}

// pintarIconoVectorialGDI dibuja un icono vectorial moderno y nítido de 16x16px específico para cada función.
func pintarIconoVectorialGDI(hdc syscall.Handle, id uint32, ix, iy int32, col rgbColor) bool {
	th := currentTheme()
	mono := th.MonoIcons
	r, gr, b := col.r, col.g, col.b
	fillDark := func(dr, dg, db uint8) (uint8, uint8, uint8) {
		if mono {
			c := darkenRGB(th.Surface, 0.25)
			return c.r, c.g, c.b
		}
		return dr, dg, db
	}
	hiTone := func(hr, hg, hb uint8) (uint8, uint8, uint8) {
		if mono {
			return th.Accent.r, th.Accent.g, th.Accent.b
		}
		return hr, hg, hb
	}
	switch id {
	case idMenuAbrirA2L:
		// Documento A2L con esquina doblada y líneas nítidas
		fr, fg, fb := fillDark(0x1E, 0x24, 0x36)
		fillSolidRect(hdc, ix+2, iy+1, ix+14, iy+15, fr, fg, fb)
		frameSolidRect(hdc, ix+2, iy+1, ix+14, iy+15, r, gr, b)
		fillSolidRect(hdc, ix+10, iy+1, ix+14, iy+5, r, gr, b)
		drawLine(hdc, ix+4, iy+6, ix+11, iy+6, 1, th.Text.r, th.Text.g, th.Text.b)
		drawLine(hdc, ix+4, iy+9, ix+11, iy+9, 1, th.Muted.r, th.Muted.g, th.Muted.b)
		drawLine(hdc, ix+4, iy+12, ix+9, iy+12, 1, r, gr, b)
		return true
	case idMenuAbrirBin:
		// Microcontrolador / Chip ECU con núcleo y pines simétricos
		fr, fg, fb := fillDark(0x16, 0x2A, 0x3E)
		fillSolidRect(hdc, ix+4, iy+4, ix+12, iy+12, fr, fg, fb)
		frameSolidRect(hdc, ix+4, iy+4, ix+12, iy+12, r, gr, b)
		fillSolidRect(hdc, ix+6, iy+6, ix+10, iy+10, r, gr, b)
		for k := int32(5); k <= 10; k += 2 {
			drawLine(hdc, ix+1, iy+k, ix+4, iy+k, 1, r, gr, b)
			drawLine(hdc, ix+12, iy+k, ix+15, iy+k, 1, r, gr, b)
			drawLine(hdc, ix+k, iy+1, ix+k, iy+4, 1, th.Muted.r, th.Muted.g, th.Muted.b)
			drawLine(hdc, ix+k, iy+12, ix+k, iy+15, 1, th.Muted.r, th.Muted.g, th.Muted.b)
		}
		return true
	case idMenuGuardarBin:
		// Disquete moderno con obturador metálico y etiqueta
		fr, fg, fb := fillDark(0x14, 0x35, 0x24)
		fillSolidRect(hdc, ix+2, iy+2, ix+14, iy+14, fr, fg, fb)
		frameSolidRect(hdc, ix+2, iy+2, ix+14, iy+14, r, gr, b)
		fillSolidRect(hdc, ix+4, iy+2, ix+11, iy+7, r, gr, b)
		fillSolidRect(hdc, ix+8, iy+3, ix+10, iy+6, fr, fg, fb)
		fillSolidRect(hdc, ix+4, iy+9, ix+12, iy+14, th.Text.r, th.Text.g, th.Text.b)
		drawLine(hdc, ix+5, iy+11, ix+10, iy+11, 1, fr, fg, fb)
		return true
	case idMenuMapa2D:
		// Rejilla térmica 2x2 con contraste calibrado
		if mono {
			c1 := blendRGB(th.Surface, th.Accent, 0.25)
			c2 := blendRGB(th.Surface, th.Accent, 0.50)
			c3 := blendRGB(th.Surface, th.Accent, 0.75)
			c4 := th.Accent
			fillSolidRect(hdc, ix+2, iy+2, ix+7, iy+7, c1.r, c1.g, c1.b)
			fillSolidRect(hdc, ix+9, iy+2, ix+14, iy+7, c2.r, c2.g, c2.b)
			fillSolidRect(hdc, ix+2, iy+9, ix+7, iy+14, c3.r, c3.g, c3.b)
			fillSolidRect(hdc, ix+9, iy+9, ix+14, iy+14, c4.r, c4.g, c4.b)
		} else {
			fillSolidRect(hdc, ix+2, iy+2, ix+7, iy+7, 0x25, 0x63, 0xEB)
			fillSolidRect(hdc, ix+9, iy+2, ix+14, iy+7, 0x10, 0xB9, 0x81)
			fillSolidRect(hdc, ix+2, iy+9, ix+7, iy+14, 0xF5, 0x9E, 0x0B)
			fillSolidRect(hdc, ix+9, iy+9, ix+14, iy+14, 0xEF, 0x44, 0x44)
		}
		return true
	case idMenuGrafica2D:
		// Gráfica de telemetría 2D con ejes y nodos iluminados
		drawLine(hdc, ix+2, iy+14, ix+14, iy+14, 1, th.Muted.r, th.Muted.g, th.Muted.b)
		drawLine(hdc, ix+2, iy+2, ix+2, iy+14, 1, th.Muted.r, th.Muted.g, th.Muted.b)
		drawLine(hdc, ix+3, iy+12, ix+7, iy+7, 2, r, gr, b)
		drawLine(hdc, ix+7, iy+7, ix+10, iy+9, 2, r, gr, b)
		hr, hg, hb := hiTone(0xF5, 0x9E, 0x0B)
		drawLine(hdc, ix+10, iy+9, ix+14, iy+3, 2, hr, hg, hb)
		fillSolidRect(hdc, ix+6, iy+6, ix+9, iy+9, th.Text.r, th.Text.g, th.Text.b)
		fillSolidRect(hdc, ix+12, iy+2, ix+15, iy+5, hr, hg, hb)
		return true
	case idMenuSup3D, idMenuToggle2D3D:
		// Cubo isométrico 3D sombreado (3 caras diferenciadas)
		top := [4]gPoint{{ix + 8, iy + 1}, {ix + 14, iy + 4}, {ix + 8, iy + 8}, {ix + 2, iy + 4}}
		left := [4]gPoint{{ix + 2, iy + 4}, {ix + 8, iy + 8}, {ix + 8, iy + 14}, {ix + 2, iy + 11}}
		right := [4]gPoint{{ix + 14, iy + 4}, {ix + 8, iy + 8}, {ix + 8, iy + 14}, {ix + 14, iy + 11}}
		drawPolyFill := func(pts *[4]gPoint, pr, pg, pb, brdR, brdG, brdB uint8) {
			br, _, _ := fnCreateSolidBrush.Call(gRGB(pr, pg, pb))
			pen, _, _ := fnCreatePen.Call(gPSSolid, 1, gRGB(brdR, brdG, brdB))
			ob, _, _ := fnSelectObject.Call(uintptr(hdc), br)
			op, _, _ := fnSelectObject.Call(uintptr(hdc), pen)
			fnPolygon.Call(uintptr(hdc), uintptr(unsafe.Pointer(&pts[0])), 4)
			fnSelectObject.Call(uintptr(hdc), ob)
			fnSelectObject.Call(uintptr(hdc), op)
			fnDeleteObject.Call(br)
			fnDeleteObject.Call(pen)
		}
		if mono {
			cL := darkenRGB(th.Surface, 0.10)
			cR := blendRGB(th.Surface, th.Accent, 0.30)
			cT := blendRGB(th.Surface, th.Accent, 0.65)
			drawPolyFill(&left, cL.r, cL.g, cL.b, r, gr, b)
			drawPolyFill(&right, cR.r, cR.g, cR.b, r, gr, b)
			drawPolyFill(&top, cT.r, cT.g, cT.b, th.Text.r, th.Text.g, th.Text.b)
		} else {
			drawPolyFill(&left, 0x14, 0x35, 0x54, r, gr, b)
			drawPolyFill(&right, 0x1B, 0x4D, 0x7A, r, gr, b)
			drawPolyFill(&top, 0x38, 0xBD, 0xF8, 0xBA, 0xE6, 0xFD)
		}
		return true
	case idMenuHexdump:
		// Matriz hexadecimal 2x2 con celda activa resaltada
		fillSolidRect(hdc, ix+2, iy+2, ix+7, iy+7, r, gr, b)
		fillSolidRect(hdc, ix+9, iy+2, ix+14, iy+7, th.Border.r, th.Border.g, th.Border.b)
		fillSolidRect(hdc, ix+2, iy+9, ix+7, iy+14, th.Border.r, th.Border.g, th.Border.b)
		hr, hg, hb := hiTone(0xF5, 0x9E, 0x0B)
		fillSolidRect(hdc, ix+9, iy+9, ix+14, iy+14, hr, hg, hb)
		return true
	case idMenuVerificar:
		// Checkmark nítido con trazo equilibrado
		drawLine(hdc, ix+2, iy+8, ix+6, iy+12, 2, r, gr, b)
		drawLine(hdc, ix+6, iy+12, ix+14, iy+4, 2, r, gr, b)
		return true
	case idMenuChecksums:
		// Escudo heráldico simétrico (6 vértices) con bisel interior y checkmark centrado
		shield := [6]gPoint{
			{ix + 8, iy + 1},
			{ix + 14, iy + 3},
			{ix + 13, iy + 10},
			{ix + 8, iy + 15},
			{ix + 3, iy + 10},
			{ix + 2, iy + 3},
		}
		shL := rgbColor{0x2B, 0x1D, 0x09}
		shR := rgbColor{0x3D, 0x29, 0x0C}
		chkC := rgbColor{0xFE, 0xF3, 0xC7}
		if mono {
			shL = darkenRGB(th.Surface, 0.20)
			shR = blendRGB(th.Surface, th.Accent, 0.22)
			chkC = th.Text
		}
		br, _, _ := fnCreateSolidBrush.Call(gRGB(shL.r, shL.g, shL.b))
		pen, _, _ := fnCreatePen.Call(gPSSolid, 1, gRGB(r, gr, b))
		ob, _, _ := fnSelectObject.Call(uintptr(hdc), br)
		op, _, _ := fnSelectObject.Call(uintptr(hdc), pen)
		fnPolygon.Call(uintptr(hdc), uintptr(unsafe.Pointer(&shield[0])), 6)
		halfR := [4]gPoint{{ix + 8, iy + 2}, {ix + 13, iy + 4}, {ix + 12, iy + 10}, {ix + 8, iy + 14}}
		brR, _, _ := fnCreateSolidBrush.Call(gRGB(shR.r, shR.g, shR.b))
		penN, _, _ := fnCreatePen.Call(5, 0, 0) // PS_NULL
		fnSelectObject.Call(uintptr(hdc), brR)
		fnSelectObject.Call(uintptr(hdc), penN)
		fnPolygon.Call(uintptr(hdc), uintptr(unsafe.Pointer(&halfR[0])), 4)
		fnSelectObject.Call(uintptr(hdc), pen)
		fnSelectObject.Call(uintptr(hdc), ob)
		fnDeleteObject.Call(brR)
		fnDeleteObject.Call(penN)
		fnDeleteObject.Call(br)
		for i := 0; i < 6; i++ {
			a, bPt := shield[i], shield[(i+1)%6]
			drawLine(hdc, a.X, a.Y, bPt.X, bPt.Y, 1, r, gr, b)
		}
		fnSelectObject.Call(uintptr(hdc), op)
		fnDeleteObject.Call(pen)
		drawLine(hdc, ix+5, iy+8, ix+7, iy+10, 2, chkC.r, chkC.g, chkC.b)
		drawLine(hdc, ix+7, iy+10, ix+11, iy+6, 2, chkC.r, chkC.g, chkC.b)
		return true
	case idMenuQuickFix:
		// Rayo QuickFix con trazo nítido
		hr, hg, hb := hiTone(0xFE, 0xF3, 0xC7)
		drawLine(hdc, ix+9, iy+2, ix+4, iy+8, 2, r, gr, b)
		drawLine(hdc, ix+4, iy+8, ix+10, iy+8, 2, r, gr, b)
		drawLine(hdc, ix+10, iy+8, ix+6, iy+14, 2, hr, hg, hb)
		return true
	case idMenuDTCManager:
		// Icono vectorial DTC Off: escudo/código de avería con barras y trazo de anulación
		hr, hg, hb := hiTone(0xFF, 0xED, 0xD5)
		dr, dg, db := fillDark(0x30, 0x1A, 0x0C)
		fillSolidRect(hdc, ix+2, iy+3, ix+14, iy+13, dr, dg, db)
		frameSolidRect(hdc, ix+2, iy+3, ix+14, iy+13, r, gr, b)
		drawLine(hdc, ix+4, iy+6, ix+10, iy+6, 1, hr, hg, hb)
		drawLine(hdc, ix+4, iy+9, ix+9, iy+9, 1, hr, hg, hb)
		drawLine(hdc, ix+2, iy+13, ix+14, iy+3, 2, r, gr, b)
		return true
	case idMenuRecipesHub:
		// Icono vectorial Módulos ECU OFF: interruptor modular (marco + palanca de módulo)
		hr, hg, hb := hiTone(0xCF, 0xFA, 0xFE)
		dr, dg, db := fillDark(0x0B, 0x28, 0x33)
		fillSolidRect(hdc, ix+1, iy+4, ix+15, iy+12, dr, dg, db)
		frameSolidRect(hdc, ix+1, iy+4, ix+15, iy+12, r, gr, b)
		fillSolidRect(hdc, ix+3, iy+6, ix+8, iy+10, hr, hg, hb)
		drawLine(hdc, ix+11, iy+6, ix+11, iy+10, 2, r, gr, b)
		return true
	case idMenuExportCSV:
		// Icono de exportación con bandeja inferior y flecha ascendente
		drawLine(hdc, ix+8, iy+11, ix+8, iy+2, 2, r, gr, b)
		drawLine(hdc, ix+4, iy+6, ix+8, iy+2, 2, r, gr, b)
		drawLine(hdc, ix+12, iy+6, ix+8, iy+2, 2, r, gr, b)
		drawLine(hdc, ix+2, iy+13, ix+14, iy+13, 2, th.Muted.r, th.Muted.g, th.Muted.b)
		drawLine(hdc, ix+2, iy+11, ix+2, iy+13, 2, th.Muted.r, th.Muted.g, th.Muted.b)
		drawLine(hdc, ix+14, iy+11, ix+14, iy+13, 2, th.Muted.r, th.Muted.g, th.Muted.b)
		return true
	case idMenuAIAssistant:
		// Icono vectorial de chispa / estrella IA de 4 puntas + destello secundario
		hr, hg, hb := hiTone(0xF3, 0xE8, 0xFF)
		drawLine(hdc, ix+8, iy+1, ix+8, iy+15, 2, r, gr, b)
		drawLine(hdc, ix+1, iy+8, ix+15, iy+8, 2, r, gr, b)
		drawLine(hdc, ix+4, iy+4, ix+12, iy+12, 1, hr, hg, hb)
		drawLine(hdc, ix+12, iy+4, ix+4, iy+12, 1, hr, hg, hb)
		fillSolidRect(hdc, ix+12, iy+1, ix+15, iy+4, hr, hg, hb)
		return true
	case idMenuNeuralPacks:
		// Icono vectorial de grafo neuronal (2 nodos entrada -> 1 nodo salida)
		hr, hg, hb := hiTone(0xCC, 0xFB, 0xF1)
		drawLine(hdc, ix+4, iy+4, ix+12, iy+8, 2, r, gr, b)
		drawLine(hdc, ix+4, iy+12, ix+12, iy+8, 2, r, gr, b)
		drawLine(hdc, ix+4, iy+4, ix+4, iy+12, 1, th.Muted.r, th.Muted.g, th.Muted.b)
		fillSolidRect(hdc, ix+2, iy+2, ix+6, iy+6, hr, hg, hb)
		fillSolidRect(hdc, ix+2, iy+10, ix+6, iy+14, hr, hg, hb)
		fillSolidRect(hdc, ix+11, iy+6, ix+15, iy+10, r, gr, b)
		return true
	}
	return false
}

// pintarBotonSemantico pinta botones de toolbar, edición, filtros segmentados y pestañas oscuras con estilo IDE profesional.
func (g *guiAppState) pintarBotonSemantico(dis *drawItemStruct) {
	hdc := dis.hDC
	rc := dis.rcItem
	id := dis.ctlID

	// 0) Barra de menú superior oscura (idTopMenuBase .. idTopMenuBase+7 + engranaje de temas)
	if (id >= idTopMenuBase && id < idTopMenuBase+8) || id == idTopMenuTheme {
		g.pintarBotonMenuSuperior(dis)
		return
	}

	th := currentTheme()

	// 1) Pestañas oscuras owner-draw (idTabBase .. idTabBase+7)
	if id >= idTabBase && id < idTabBase+8 {
		tabIdx := int(id - idTabBase)
		activa := g.tabActiva == tabIdx
		if activa {
			topT := lightenRGB(th.Surface, 0.08)
			botT := th.Panel
			if th.Style == "matte" {
				topT = th.Surface
				botT = th.Surface
			} else if th.Style == "tonal" {
				topT = blendRGB(th.Surface, th.Accent, 0.14)
				botT = th.Surface
			}
			fillGradRectV(hdc, rc.Left, rc.Top, rc.Right, rc.Bottom, topT, botT)
			drawLine(hdc, rc.Left+1, rc.Top, rc.Right-1, rc.Top, 1, th.Border.r, th.Border.g, th.Border.b)
			if th.Style == "matte" {
				fillSolidRect(hdc, rc.Left+2, rc.Bottom-2, rc.Right-2, rc.Bottom, th.Accent.r, th.Accent.g, th.Accent.b)
			} else {
				drawFeatherGlowLine(hdc, rc.Left+4, rc.Bottom-2, rc.Right-4, rc.Bottom, botT, th.Accent)
			}
			drawLine(hdc, rc.Right-1, rc.Top+5, rc.Right-1, rc.Bottom-5, 1, th.Border.r, th.Border.g, th.Border.b)
		} else {
			botT := th.Bg
			if th.Style == "matte" {
				botT = th.Panel
			}
			fillGradRectV(hdc, rc.Left, rc.Top, rc.Right, rc.Bottom, th.Panel, botT)
			drawLine(hdc, rc.Left, rc.Bottom-1, rc.Right, rc.Bottom-1, 1, th.Border.r, th.Border.g, th.Border.b)
			drawLine(hdc, rc.Right-1, rc.Top+6, rc.Right-1, rc.Bottom-6, 1, th.Border.r, th.Border.g, th.Border.b)
		}
		txt := getCtrlText(dis.hwndItem)
		tabFlags := uint32(gDTCenter | gDTVCenter | gDTSingleLine | 0x00008000)
		if txt != "" {
			oldF, _, _ := fnSelectObject.Call(uintptr(hdc), uintptr(g.fontUI))
			if u16, err := syscall.UTF16FromString(txt); err == nil && len(u16) > 1 {
				var sz gSize
				fnGetTextExtentPoint32.Call(uintptr(hdc), uintptr(unsafe.Pointer(&u16[0])), uintptr(len(u16)-1), uintptr(unsafe.Pointer(&sz)))
				if sz.CX > (rc.Right - rc.Left - 6) {
					tabFlags = gDTLeft | gDTVCenter | gDTSingleLine | 0x00008000
				}
			}
			if oldF != 0 {
				fnSelectObject.Call(uintptr(hdc), oldF)
			}
		}
		if activa {
			drawTextAt(hdc, g.fontUI, txt, rc.Left+4, rc.Top, rc.Right-4, rc.Bottom-2, th.Text.r, th.Text.g, th.Text.b, tabFlags)
		} else {
			drawTextAt(hdc, g.fontUI, txt, rc.Left+4, rc.Top, rc.Right-4, rc.Bottom-1, th.Muted.r, th.Muted.g, th.Muted.b, tabFlags)
		}
		return
	}

	// 1b) Botones de barra de contexto inline y zoom de lista
	if g.dibujarBotonContextoInline(dis) {
		return
	}

	// 2) Botones segmentados de filtro (Todos | Mapas 2D/3D | Curvas 1D | Valores | Modificados | Marcados)
	if id >= idFiltroTodos && id <= idFiltroMarc {
		activo := int(id-idFiltroTodos) == g.vistaFiltro
		fillSolidRect(hdc, rc.Left, rc.Top, rc.Right, rc.Bottom, th.Bg.r, th.Bg.g, th.Bg.b)
		segR := th.Radius
		if segR > 8 {
			segR = 8
		}
		if activo {
			topS := blendRGB(th.Surface, th.Accent, 0.22)
			botS := blendRGB(th.Panel, th.Accent, 0.10)
			if th.Style == "matte" {
				botS = topS
			}
			drawGlassSurface(hdc, rc.Left, rc.Top, rc.Right, rc.Bottom, segR,
				topS, botS,
				blendRGB(th.Border, th.Accent, 0.55), blendRGB(th.Surface, th.Accent, 0.72), th.Style == "glass")
			if th.Style != "matte" {
				drawFeatherGlowLine(hdc, rc.Left+6, rc.Bottom-2, rc.Right-6, rc.Bottom-1, botS, th.Accent)
			}
			drawTextAt(hdc, g.fontUI, getCtrlText(dis.hwndItem), rc.Left+2, rc.Top, rc.Right-2, rc.Bottom, th.Text.r, th.Text.g, th.Text.b, gDTCenter|gDTVCenter|gDTSingleLine|0x00008000)
		} else {
			botS := th.Panel
			if th.Style == "matte" {
				botS = th.Surface
			}
			drawGlassSurface(hdc, rc.Left, rc.Top, rc.Right, rc.Bottom, segR,
				th.Surface, botS,
				th.Border, th.Border, th.Style == "glass")
			drawTextAt(hdc, g.fontUI, getCtrlText(dis.hwndItem), rc.Left+2, rc.Top, rc.Right-2, rc.Bottom, th.Muted.r, th.Muted.g, th.Muted.b, gDTCenter|gDTVCenter|gDTSingleLine|0x00008000)
		}
		return
	}

	// 3) Botones de toolbar, formato y edición (acabado adaptado al estilo del tema)
	acento, _ := g.colorAcentoBoton(id)
	activo := g.botonActivo(id)
	pulsado := (dis.itemState & gODSSelected) != 0

	var topCol, botCol, bdCol, rimCol rgbColor
	var txR, txG, txB uint8 = th.Text.r, th.Text.g, th.Text.b
	drawRim := true
	drawBottomGlow := false
	var glowEdge, glowPeak rgbColor

	if pulsado {
		topCol = darkenRGB(th.Surface, 0.16)
		botCol = th.Surface
		bdCol = blendRGB(th.Border, th.Accent, 0.65)
		rimCol = th.Border
		txR, txG, txB = 0xFF, 0xFF, 0xFF
		drawRim = false
	} else if activo {
		topCol = blendRGB(th.Surface, th.Accent, 0.22)
		botCol = blendRGB(th.Panel, th.Accent, 0.10)
		bdCol = blendRGB(th.Border, th.Accent, 0.56)
		rimCol = blendRGB(th.Surface, th.Accent, 0.72)
		txR, txG, txB = 0xFF, 0xFF, 0xFF
		drawBottomGlow = true
		glowEdge = th.Panel
		glowPeak = th.Accent
	} else if id == idMenuGuardarBin && g.dirty {
		okC := th.Success()
		topCol = blendRGB(th.Surface, okC, 0.26)
		botCol = blendRGB(th.Panel, okC, 0.14)
		bdCol = blendRGB(th.Border, okC, 0.60)
		rimCol = blendRGB(th.Surface, okC, 0.72)
		txR, txG, txB = 0xF0, 0xFD, 0xF4
		drawBottomGlow = true
		glowEdge = botCol
		glowPeak = okC
	} else if id == idMenuAplicarVal {
		okC := th.Success()
		topCol = blendRGB(th.Surface, okC, 0.22)
		botCol = blendRGB(th.Panel, okC, 0.12)
		bdCol = blendRGB(th.Border, okC, 0.52)
		rimCol = blendRGB(th.Surface, okC, 0.65)
		txR, txG, txB = 0xEC, 0xFD, 0xF5
	} else if id == idMenuRestaurar {
		dnC := th.Danger()
		topCol = blendRGB(th.Surface, dnC, 0.20)
		botCol = blendRGB(th.Panel, dnC, 0.10)
		bdCol = blendRGB(th.Border, dnC, 0.48)
		rimCol = blendRGB(th.Surface, dnC, 0.60)
		txR, txG, txB = 0xFE, 0xCA, 0xCA
	} else {
		topCol = th.Surface
		botCol = th.Panel
		bdCol = th.Border
		rimCol = lightenRGB(th.Border, 0.14)
		txR, txG, txB = th.Text.r, th.Text.g, th.Text.b
	}

	// Limpiar esquinas exteriores con el fondo del marco para que el radio se integre sin artefactos
	fillSolidRect(hdc, rc.Left, rc.Top, rc.Right, rc.Bottom, th.Bg.r, th.Bg.g, th.Bg.b)
	btnRadius := th.Radius
	btnRim := drawRim
	if th.Style == "matte" {
		// Acabado mate plano (Omarchy / Oxo Carbon / Vesper): sin brillo plástico superior
		botCol = topCol
		btnRim = false
	} else if th.Style == "tonal" {
		// Acabado Material 3 Tonal (DankMaterial 3 / Catppuccin / Nord): capas suaves
		bdCol = blendRGB(topCol, bdCol, 0.55)
		btnRim = false
	}
	drawGlassSurface(hdc, rc.Left, rc.Top, rc.Right, rc.Bottom, btnRadius, topCol, botCol, bdCol, rimCol, btnRim)
	if drawBottomGlow && rc.Right-rc.Left > 16 {
		drawFeatherGlowLine(hdc, rc.Left+6, rc.Bottom-2, rc.Right-6, rc.Bottom-1, glowEdge, glowPeak)
	}

	txtRect := rc
	iy := rc.Top + (rc.Bottom-rc.Top-16)/2
	ix := rc.Left + 8
	if th.MonoIcons {
		// En temas minimalistas (Omarchy / Vesper / Oxo Carbon), armonizar iconos al tono del tema
		if activo || id == idMenuChecksums || id == idMenuQuickFix {
			acento = th.Accent
		} else {
			acento = blendRGB(th.Text, th.Accent, 0.35)
		}
	}
	hasVec := pintarIconoVectorialGDI(hdc, id, ix, iy, acento)
	if hasVec {
		txtRect.Left += 28
	}

	txt := getCtrlText(dis.hwndItem)
	flags := uint32(gDTVCenter | gDTSingleLine | gDTCenter)
	if id == idCtrlBtnSesion {
		txtRect.Left += 8
		flags = gDTVCenter | gDTSingleLine | gDTLeft | 0x00008000 // DT_END_ELLIPSIS: cero recorte lateral
	} else if hasVec {
		flags = gDTVCenter | gDTSingleLine | gDTLeft
	}
	drawTextAt(hdc, g.fontUI, txt, txtRect.Left, txtRect.Top, txtRect.Right-4, txtRect.Bottom, txR, txG, txB, flags)
}

func (g *guiAppState) crearTooltips() {
	hw, _, _ := fnCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(utf16Ptr("tooltips_class32"))),
		0,
		0x80000000|gTTSAlwaysTip|gTTSNoPrefix, // WS_POPUP
		0, 0, 0, 0,
		uintptr(g.hwnd), 0, uintptr(g.hInst), 0,
	)
	if hw == 0 {
		return
	}
	g.hTooltip = syscall.Handle(hw)
	fnSendMessageW.Call(hw, gTTMSetMaxTip, 0, 320)

	addTip := func(ctrl syscall.Handle, texto string) {
		if ctrl == 0 {
			return
		}
		ti := gToolInfoW{
			cbSize:   uint32(unsafe.Sizeof(gToolInfoW{})),
			uFlags:   gTTFIdIsHwnd | gTTFSubClass,
			hwnd:     g.hwnd,
			uId:      uintptr(ctrl),
			lpszText: utf16Ptr(texto),
		}
		fnSendMessageW.Call(hw, gTTMAddToolW, 0, uintptr(unsafe.Pointer(&ti)))
	}

	addTip(g.btnAbrirA2L, "Abrir definición ASAP2 (.a2l)  [Ctrl+O]")
	addTip(g.btnAbrirBin, "Abrir imagen binaria ECU (.bin / .hex / .s19)  [Ctrl+B]")
	addTip(g.btnGuardar, "Guardar cambios en disco creando copia .bak  [Ctrl+S]")
	addTip(g.btnCSV, "Exportar tabla completa de características a CSV")
	addTip(g.btnAI, tr("ai_menu_agent", "Asistente IA (Analizar / Proponer)..."))
	addTip(g.btnNeural, tr("ai_menu_neural", "Motor Neuronal & Packs (.bpack)..."))
	addTip(g.btnToggle2D3D, tr("tip_toggle_2d3d", "Alternar rápidamente entre vista 2D y superficie 3D"))
	addTip(g.btnViewOrigTop, tr("tip_view_orig", "Vista previa del archivo Original sin alterar modificaciones (O)"))
	addTip(g.btnMapa2D, "Tabla 2D con mapa de calor interactivo (clic y flechas)")
	addTip(g.btnGrafica2D, tr("tab_g2d", "Gráfica 2D"))
	addTip(g.btnSup3D, "Superficie 3D rotatoria con el ratón")
	addTip(g.btnHexdump, "Volcado hexadecimal con bytes modificados en ámbar")
	addTip(g.btnVerificar, "Verificar direcciones, límites y formatos (A2L + Binario)")
	addTip(g.btnChecksums, "Escanear checksums en la imagen sin plugins externos")
	addTip(g.btnQuickFix, "Analizar propuestas automáticas de corrección (QuickFix)")
	addTip(g.btnDTC, tr("m_dtc_manager", "Gestor de DTCs Offline..."))
	addTip(g.btnModules, tr("m_recipes_hub", "Módulos ECU OFF (EGR/DPF/SCR/VMAX)..."))
	addTip(g.btn8Bit, "Vista de 8 bits (1 byte)")
	addTip(g.btn16Bit, "Vista de 16 bits (2 bytes)")
	addTip(g.btn32Bit, "Vista de 32 bits (4 bytes)")
	addTip(g.btnLoHi, "Orden Little Endian (LoHi)")
	addTip(g.btnHiLo, "Orden Big Endian (HiLo)")
	addTip(g.btnHex, "Representación Hexadecimal (FF)")
	addTip(g.btnDec, "Representación Decimal (255)")
	addTip(g.btnFloat, "Modo coma flotante IEEE-754 (Float32)")
	addTip(g.btnSigned, "Alternar valores con signo +/- (ej. SOI / Timing negativo)")
	addTip(g.btnPhys, "Alternar valores crudos (Raw) vs físicos (Factor/Offset)")
	addTip(g.btnBin2D, "2D Bin / "+tr("tab_g2d", "Gráfica 2D"))
	addTip(g.btnPrev3D, "Mostrar/ocultar Preview 3D flotante sobre el Perfil 2D del binario")
	addTip(g.btnAplicar, "Escribir valor en la celda seleccionada  [Enter]")
	addTip(g.btnMasPct, "Incrementar +1% la celda seleccionada")
	addTip(g.btnMenosPct, "Reducir -1% la celda seleccionada")
	addTip(g.btnRestaurar, "Restaurar la celda o rango seleccionado al valor original")
	addTip(g.btnFiltroOff, "Limpiar filtro de búsqueda")
	addTip(g.lvCaracts, "Lista de mapas y características (pasa el ratón para ver el nombre completo)")
}

func (g *guiAppState) textoTooltipMapa(idx int) string {
	if g.ecu == nil || idx < 0 || idx >= len(g.filtradas) {
		return ""
	}
	c := &g.ecu.Caracteristicas[g.filtradas[idx]]
	dir := "--------"
	if c.Address != nil {
		dir = fmt.Sprintf("0x%08X", *c.Address)
	}
	dims := "1×1"
	if len(c.Dims) >= 2 {
		dims = fmt.Sprintf("%dx%d", c.Dims[0], c.Dims[1])
	} else if len(c.Dims) == 1 && c.Dims[0] > 0 {
		dims = fmt.Sprintf("1x%d", c.Dims[0])
	}
	txt := fmt.Sprintf("%s\nDir: %s  |  %s  |  %s", c.Nombre, dir, c.Format.Nombre(), dims)
	if c.Unit != "" {
		txt += "  [" + c.Unit + "]"
	}
	return txt
}

func (g *guiAppState) actualizarTooltipLista(idx int) {
	if g.hTooltip == 0 || g.lvCaracts == 0 {
		return
	}
	txt := g.textoTooltipMapa(idx)
	ti := gToolInfoW{
		cbSize:   uint32(unsafe.Sizeof(gToolInfoW{})),
		uFlags:   gTTFIdIsHwnd | gTTFSubClass,
		hwnd:     g.hwnd,
		uId:      uintptr(g.lvCaracts),
		lpszText: utf16Ptr(txt),
	}
	fnSendMessageW.Call(uintptr(g.hTooltip), gTTMUpdateTipTextW, 0, uintptr(unsafe.Pointer(&ti)))
}

// pintarBarraEstado pinta la barra inferior con píldoras de estado (A2L, BIN, Guardado/Modificado, Vista).
func (g *guiAppState) pintarBarraEstado(hwnd syscall.Handle) {
	var ps gPaintStruct
	hdc, _, _ := fnBeginPaint.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&ps)))
	if hdc == 0 {
		return
	}
	defer fnEndPaint.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&ps)))

	var rc gRect
	fnGetClientRect.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&rc)))
	w := rc.Right - rc.Left
	h := rc.Bottom - rc.Top
	if w <= 4 || h <= 4 {
		return
	}

	memDC, _, _ := fnCreateCompatibleDC.Call(hdc)
	bmp, _, _ := fnCreateCompatibleBitmap.Call(hdc, uintptr(w), uintptr(h))
	oldBmp, _, _ := fnSelectObject.Call(memDC, bmp)
	defer func() {
		fnBitBlt.Call(hdc, 0, 0, uintptr(w), uintptr(h), memDC, 0, 0, gSRCCOPY)
		fnSelectObject.Call(memDC, oldBmp)
		fnDeleteObject.Call(bmp)
		fnDeleteDC.Call(memDC)
	}()

	mdc := syscall.Handle(memDC)
	th := currentTheme()
	fillGradRectV(mdc, 0, 0, w, h, th.Panel, th.Bg)
	drawLine(mdc, 0, 0, w, 0, 1, th.Border.r, th.Border.g, th.Border.b)

	drawPill := func(x int32, label string, bg, bd, tx rgbColor, pw int32) int32 {
		_ = bg
		drawEdgeGlowPill(mdc, x, 3, x+pw, h-3, 5, bd)
		drawTextAt(mdc, g.fontUI, label, x+8, 3, x+pw-8, h-3, tx.r, tx.g, tx.b, gDTCenter|gDTVCenter|gDTSingleLine|0x00008000)
		return x + pw + 6
	}

	x := int32(6)
	if g.ecu != nil {
		x = drawPill(x, fmt.Sprintf("A2L: %s (%d)", filepath.Base(g.a2lPath), len(g.ecu.Caracteristicas)),
			th.Panel, th.Accent, th.Text, 178)
	} else {
		x = drawPill(x, tr("st_no_a2l", "Sin A2L"), th.Panel, th.Border, th.Muted, 76)
	}

	if g.img != nil {
		x = drawPill(x, fmt.Sprintf("BIN: %s", filepath.Base(g.binPath)),
			th.Panel, blendRGB(th.Accent, th.Text, 0.18), th.Text, 158)
		if g.dirty {
			x = drawPill(x, tr("st_unsaved", "Sin guardar"), th.Panel, th.Warning(), lightenRGB(th.Warning(), 0.55), 112)
		} else {
			x = drawPill(x, tr("st_saved", "Guardado"), th.Panel, th.Success(), lightenRGB(th.Success(), 0.55), 96)
		}
	} else {
		x = drawPill(x, tr("st_no_bin", "Sin Binario"), th.Panel, th.Border, th.Muted, 112)
	}

	// Mensaje central + píldora de telemetría viva del cursor (WinOLS 5 G-P2-2) + píldora de vista
	vistaW := int32(198)
	rightLimit := w - vistaW - 8
	if tele := g.textoTelemetriaCursor(); tele != "" && rightLimit-x > 380 {
		teleW := int32(334)
		teleX := w - vistaW - teleW - 10
		drawPill(teleX, tele, th.Panel, blendRGB(th.Border, th.Accent, 0.45), th.Text, teleW)
		rightLimit = teleX - 6
	}
	if x < rightLimit {
		drawTextAt(mdc, g.fontUI, g.statusMsg, x+4, 2, rightLimit, h-2, th.Text.r, th.Text.g, th.Text.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000)
	}

	// Píldora derecha: modo de vista
	drawPill(w-vistaW-4, g.modoVistaTexto(),
		th.Panel, th.Accent, lightenRGB(th.Accent, 0.35), vistaW)
}

// drawEdgeGlowPill pinta una píldora/marcador sobrio: centro oscuro grafito sin saturar,
// con sombreado de color degradado únicamente en los bordes (sin puntos ni relleno chillón).
func drawEdgeGlowPill(hdc syscall.Handle, x1, y1, x2, y2, radius int32, accent rgbColor) {
	th := currentTheme()
	baseTop := th.Panel
	baseBot := th.Bg
	if th.Style == "matte" {
		baseBot = baseTop
	}
	r := th.Radius
	if r > radius+2 {
		r = radius + 2
	}
	outerBd := blendRGB(baseTop, accent, 0.56)
	topRim := blendRGB(baseTop, accent, 0.38)
	glow1 := blendRGB(baseTop, accent, 0.24)
	glow2 := blendRGB(baseTop, accent, 0.10)
	drawGlassSurface(hdc, x1, y1, x2, y2, r, baseTop, baseBot, outerBd, topRim, th.Style == "glass")
	if x2-x1 > 8 && y2-y1 > 8 {
		frameSolidRect(hdc, x1+1, y1+1, x2-1, y2-1, glow1.r, glow1.g, glow1.b)
		if th.Style != "matte" {
			frameSolidRect(hdc, x1+2, y1+2, x2-2, y2-2, glow2.r, glow2.g, glow2.b)
		}
	}
}

func guiStatusWndProc(hwnd syscall.Handle, msg uint32, wParam, lParam uintptr) uintptr {
	switch msg {
	case gWMEraseBkgnd:
		return 1
	case gWMPaint:
		if guiApp != nil {
			guiApp.pintarBarraEstado(hwnd)
			return 0
		}
	}
	r, _, _ := fnDefWindowProcW.Call(uintptr(hwnd), uintptr(msg), wParam, lParam)
	return r
}
