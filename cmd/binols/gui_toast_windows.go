//go:build windows

// Smooth monochrome smoked-glass startup license & author widget (BinolsToastWidgetClass):
//   - Non-blocking owned layered popup anchored to the bottom-right of the main window.
//   - Frosted glass vertical sheen, ~85% translucency (LWA_ALPHA), Windows 11 rounded corners,
//     embedded Binols logo via DrawIconEx, and smooth fade-out dismissal.
//   - Instant close via crisp '×' button (with smooth hover highlight) or Escape.
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package main

import (
	"syscall"
	"unsafe"

	"binols"
)

var (
	toastShell32                 = syscall.NewLazyDLL("shell32.dll")
	fnToastShellExecuteW         = toastShell32.NewProc("ShellExecuteW")
	fnToastTrackMouseEvent       = u32.NewProc("TrackMouseEvent")
	fnToastSetCursor             = u32.NewProc("SetCursor")
	fnSetLayeredWindowAttributes = u32.NewProc("SetLayeredWindowAttributes")
	fnKillTimer                  = u32.NewProc("KillTimer")
	fnDrawIconEx                 = u32.NewProc("DrawIconEx")
	fnDestroyIcon                = u32.NewProc("DestroyIcon")
	fnRoundRect                  = g32.NewProc("RoundRect")
)

type toastTrackMouseEvent struct {
	cbSize      uint32
	dwFlags     uint32
	hwndTrack   syscall.Handle
	dwHoverTime uint32
}

const (
	gWSExToolWindow    = 0x00000080
	gWSExLayered       = 0x00080000
	gWSExNoActivate    = 0x08000000
	gSWShowNoActivate  = 4
	gSWShowNormalToast = 1
	gLWAAlpha          = 0x00000002
	gDINormal          = 0x0003
	gWMMouseLeave      = 0x02A3
	gTmeLeave          = 0x00000002
	gDTWordBreakToast  = 0x00000010
	gDTNoPrefixToast   = 0x00000800
	gIDCHandToast      = 32649
	toastDonateURL     = "https://ko-fi.com/vsg402036"
	toastDonateMessage = "Please support the continued development of the Binols project — every little bit helps keep the effort going."
	toastDonateBtnText = "Support on Ko-fi"
	toastTimerID       = 42
	toastTickMs        = 40
	toastHoldTicks     = 185 // ~7.4 s visible before smooth fade-out (paused while hovered)
	toastFadeTicks     = 15  // ~0.60 s smooth fade-out
	toastBaseAlpha     = 226 // ~89% opacity (smooth smoked-glass translucency)
	toastWidth         = int32(476)
	toastHeight        = int32(204)
	toastCloseSize     = int32(24)
	toastClosePadRight = int32(11)
	toastClosePadTop   = int32(11)
)

type startupToastState struct {
	hwnd        syscall.Handle
	owner       syscall.Handle
	hIconLogo   syscall.Handle
	tick        int
	alpha       byte
	hoverClose  bool
	hoverDonate bool
	hoverCard   bool
	tracking    bool
	closing     bool
	fontTitle   syscall.Handle
	fontSub     syscall.Handle
	fontBadge   syscall.Handle
	fontSmall   syscall.Handle
}

var startupToast *startupToastState

func toastCloseRect(w int32) gRect {
	x2 := w - toastClosePadRight
	x1 := x2 - toastCloseSize
	y1 := toastClosePadTop
	y2 := y1 + toastCloseSize
	return gRect{Left: x1, Top: y1, Right: x2, Bottom: y2}
}

func toastDonateRect(w int32) gRect {
	return gRect{Left: w - 146, Top: 120, Right: w - 16, Bottom: 150}
}

func toastDonateMsgRect(w int32) gRect {
	return gRect{Left: 16, Top: 114, Right: w - 156, Bottom: 162}
}

func toastAccentInk(bg rgbColor) rgbColor {
	lum := 0.2126*float64(bg.r) + 0.7152*float64(bg.g) + 0.0722*float64(bg.b)
	if lum >= 135.0 {
		return rgbColor{0x11, 0x13, 0x18}
	}
	return rgbColor{0xF8, 0xFA, 0xFC}
}

func abrirURLDonacionToast(urlStr string) {
	if urlStr == "" {
		return
	}
	fnToastShellExecuteW.Call(
		0,
		uintptr(unsafe.Pointer(utf16Ptr("open"))),
		uintptr(unsafe.Pointer(utf16Ptr(urlStr))),
		0,
		0,
		gSWShowNormalToast,
	)
}

func pointInRect(x, y int32, r gRect) bool {
	return x >= r.Left && x <= r.Right && y >= r.Top && y <= r.Bottom
}

func drawRoundedBox(hdc syscall.Handle, x1, y1, x2, y2, rad int32, fillR, fillG, fillB, brdR, brdG, brdB uint8) {
	br, _, _ := fnCreateSolidBrush.Call(gRGB(fillR, fillG, fillB))
	pen, _, _ := fnCreatePen.Call(gPSSolid, 1, gRGB(brdR, brdG, brdB))
	oldBr, _, _ := fnSelectObject.Call(uintptr(hdc), br)
	oldPen, _, _ := fnSelectObject.Call(uintptr(hdc), pen)
	fnRoundRect.Call(uintptr(hdc), uintptr(x1), uintptr(y1), uintptr(x2), uintptr(y2), uintptr(rad), uintptr(rad))
	fnSelectObject.Call(uintptr(hdc), oldBr)
	fnSelectObject.Call(uintptr(hdc), oldPen)
	fnDeleteObject.Call(br)
	fnDeleteObject.Call(pen)
}

func fillGlassGradient(hdc syscall.Handle, w, h int32) {
	th := currentTheme()
	if h <= 1 {
		return
	}
	if th.Style == "matte" {
		fillSolidRect(hdc, 0, 0, w, h, th.Panel.r, th.Panel.g, th.Panel.b)
		return
	}
	topC := lightenRGB(th.Surface, 0.06)
	botC := th.Bg
	fillGradRectV(hdc, 0, 0, w, h, topC, botC)
}

func (t *startupToastState) cerrarInmediato() {
	if t == nil || t.closing {
		return
	}
	t.closing = true
	if t.hwnd != 0 {
		fnKillTimer.Call(uintptr(t.hwnd), toastTimerID)
		fnDestroyWindow.Call(uintptr(t.hwnd))
	}
}

func (t *startupToastState) pintar(hwnd syscall.Handle) {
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
	// 1) Smooth themed surface + hairline outer border + subtle top glass specular edge
	fillGlassGradient(mdc, w, h)
	frameSolidRect(mdc, 0, 0, w, h, th.Border.r, th.Border.g, th.Border.b)
	if th.Style == "glass" {
		rim := lightenRGB(th.Border, 0.22)
		drawLine(mdc, 1, 1, w-1, 1, 1, rim.r, rim.g, rim.b)
	}

	// 2) Embedded Binols Logo inside a smooth badge
	drawRoundedBox(mdc, 15, 13, 47, 45, th.Radius+2, th.Surface.r, th.Surface.g, th.Surface.b, th.Border.r, th.Border.g, th.Border.b)
	if t.hIconLogo != 0 {
		fnDrawIconEx.Call(uintptr(mdc), 18, 16, uintptr(t.hIconLogo), 26, 26, 0, 0, gDINormal)
	}

	// 3) Repo header: "pucho / Binols" + "v7.2.2" pill
	drawTextAt(mdc, t.fontSub, "pucho /", 57, 16, 122, 41, th.Muted.r, th.Muted.g, th.Muted.b, gDTLeft|gDTVCenter|gDTSingleLine)
	drawTextAt(mdc, t.fontTitle, "Binols", 124, 16, 198, 41, th.Text.r, th.Text.g, th.Text.b, gDTLeft|gDTVCenter|gDTSingleLine)

	drawRoundedBox(mdc, 200, 19, 266, 39, th.Radius+2, th.Surface.r, th.Surface.g, th.Surface.b, th.Border.r, th.Border.g, th.Border.b)
	drawTextAt(mdc, t.fontBadge, "v"+binols.AppVersion, 200, 19, 266, 39, th.Text.r, th.Text.g, th.Text.b, gDTCenter|gDTVCenter|gDTSingleLine)

	// 4) Close button '×'
	rcX := toastCloseRect(w)
	if t.hoverClose {
		hv := lightenRGB(th.Surface, 0.14)
		drawRoundedBox(mdc, rcX.Left, rcX.Top, rcX.Right, rcX.Bottom, th.Radius, hv.r, hv.g, hv.b, th.Accent.r, th.Accent.g, th.Accent.b)
		drawLine(mdc, rcX.Left+7, rcX.Top+7, rcX.Right-7, rcX.Bottom-7, 2, th.Text.r, th.Text.g, th.Text.b)
		drawLine(mdc, rcX.Right-7, rcX.Top+7, rcX.Left+7, rcX.Bottom-7, 2, th.Text.r, th.Text.g, th.Text.b)
	} else {
		drawRoundedBox(mdc, rcX.Left, rcX.Top, rcX.Right, rcX.Bottom, th.Radius, th.Surface.r, th.Surface.g, th.Surface.b, th.Border.r, th.Border.g, th.Border.b)
		drawLine(mdc, rcX.Left+7, rcX.Top+7, rcX.Right-7, rcX.Bottom-7, 1, th.Muted.r, th.Muted.g, th.Muted.b)
		drawLine(mdc, rcX.Right-7, rcX.Top+7, rcX.Left+7, rcX.Bottom-7, 1, th.Muted.r, th.Muted.g, th.Muted.b)
	}

	// 5) Subtitle
	drawTextAt(mdc, t.fontSub, "Native ECU Map Editor  •  Pure Go Win32  •  Zero Deps",
		16, 49, w-16, 69, th.Muted.r, th.Muted.g, th.Muted.b, gDTLeft|gDTVCenter|gDTSingleLine)

	// Hairline divider
	drawLine(mdc, 16, 74, w-16, 74, 1, th.Border.r, th.Border.g, th.Border.b)

	// 6) License text & author pill
	drawTextAt(mdc, t.fontBadge, "PolyForm-Noncommercial-1.0.0", 16, 81, 304, 103, th.Text.r, th.Text.g, th.Text.b, gDTLeft|gDTVCenter|gDTSingleLine)

	drawRoundedBox(mdc, 314, 81, w-16, 103, th.Radius+2, th.Surface.r, th.Surface.g, th.Surface.b, th.Border.r, th.Border.g, th.Border.b)
	drawTextAt(mdc, t.fontBadge, "© 2026 pucho", 314, 81, w-16, 103, th.Muted.r, th.Muted.g, th.Muted.b, gDTCenter|gDTVCenter|gDTSingleLine)

	// Hairline divider 2 (donation section)
	drawLine(mdc, 16, 109, w-16, 109, 1, th.Border.r, th.Border.g, th.Border.b)

	// 7) English donation message + Ko-fi CTA button
	rcMsg := toastDonateMsgRect(w)
	drawTextAt(mdc, t.fontSmall, toastDonateMessage,
		rcMsg.Left, rcMsg.Top, rcMsg.Right, rcMsg.Bottom,
		th.Text.r, th.Text.g, th.Text.b, gDTLeft|gDTWordBreakToast|gDTNoPrefixToast)

	rcBtn := toastDonateRect(w)
	btnBg := th.Accent
	btnBrd := lightenRGB(th.Accent, 0.16)
	if t.hoverDonate {
		btnBg = lightenRGB(th.Accent, 0.14)
		btnBrd = th.Text
	}
	ink := toastAccentInk(btnBg)
	drawRoundedBox(mdc, rcBtn.Left, rcBtn.Top, rcBtn.Right, rcBtn.Bottom, th.Radius+3, btnBg.r, btnBg.g, btnBg.b, btnBrd.r, btnBrd.g, btnBrd.b)
	drawTextAt(mdc, t.fontBadge, toastDonateBtnText,
		rcBtn.Left+4, rcBtn.Top, rcBtn.Right-4, rcBtn.Bottom,
		ink.r, ink.g, ink.b, gDTCenter|gDTVCenter|gDTSingleLine|gDTNoPrefixToast)

	// 8) Subtle footer hint
	drawTextAt(mdc, t.fontSmall, "Free for non-commercial use  •  Click × to close",
		16, 170, w-16, 188, th.Muted.r, th.Muted.g, th.Muted.b, gDTLeft|gDTVCenter|gDTSingleLine)

	// 9) Countdown bar in theme accent
	rem := float64(toastHoldTicks-t.tick) / float64(toastHoldTicks)
	if rem < 0 {
		rem = 0
	}
	if rem > 1 {
		rem = 1
	}
	barW := int32(float64(w-24) * rem)
	fillSolidRect(mdc, 12, h-5, w-12, h-3, th.Surface.r, th.Surface.g, th.Surface.b)
	if barW > 0 {
		fillSolidRect(mdc, 12, h-5, 12+barW, h-3, th.Accent.r, th.Accent.g, th.Accent.b)
	}
}

func guiToastWndProc(hwnd syscall.Handle, msg uint32, wParam, lParam uintptr) uintptr {
	switch msg {
	case gWMEraseBkgnd:
		return 1
	case gWMPaint:
		if startupToast != nil && startupToast.hwnd == hwnd {
			startupToast.pintar(hwnd)
			return 0
		}
	case gWMMouseMove:
		if startupToast != nil && startupToast.hwnd == hwnd {
			if !startupToast.tracking {
				tme := toastTrackMouseEvent{
					cbSize:    uint32(unsafe.Sizeof(toastTrackMouseEvent{})),
					dwFlags:   gTmeLeave,
					hwndTrack: hwnd,
				}
				fnToastTrackMouseEvent.Call(uintptr(unsafe.Pointer(&tme)))
				startupToast.tracking = true
			}
			x := int32(int16(lParam & 0xFFFF))
			y := int32(int16((lParam >> 16) & 0xFFFF))
			var rc gRect
			fnGetClientRect.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&rc)))
			w := rc.Right - rc.Left
			overX := pointInRect(x, y, toastCloseRect(w))
			overDonate := pointInRect(x, y, toastDonateRect(w))
			startupToast.hoverCard = true
			if overX || overDonate {
				hHand, _, _ := fnLoadCursorW.Call(0, gIDCHandToast)
				if hHand != 0 {
					fnToastSetCursor.Call(hHand)
				}
			} else {
				hArr, _, _ := fnLoadCursorW.Call(0, gIDCArrow)
				if hArr != 0 {
					fnToastSetCursor.Call(hArr)
				}
			}
			if overX != startupToast.hoverClose || overDonate != startupToast.hoverDonate {
				startupToast.hoverClose = overX
				startupToast.hoverDonate = overDonate
				fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			}
			return 0
		}
	case gWMMouseLeave:
		if startupToast != nil && startupToast.hwnd == hwnd {
			startupToast.hoverCard = false
			startupToast.tracking = false
			if startupToast.hoverClose || startupToast.hoverDonate {
				startupToast.hoverClose = false
				startupToast.hoverDonate = false
				fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			}
			return 0
		}
	case gWMLButtonDown:
		if startupToast != nil && startupToast.hwnd == hwnd {
			x := int32(int16(lParam & 0xFFFF))
			y := int32(int16((lParam >> 16) & 0xFFFF))
			var rc gRect
			fnGetClientRect.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&rc)))
			w := rc.Right - rc.Left
			if pointInRect(x, y, toastCloseRect(w)) {
				startupToast.cerrarInmediato()
			} else if pointInRect(x, y, toastDonateRect(w)) {
				abrirURLDonacionToast(toastDonateURL)
				startupToast.cerrarInmediato()
			}
			return 0
		}
	case gWMTimer:
		if startupToast != nil && startupToast.hwnd == hwnd && wParam == toastTimerID {
			if startupToast.hoverCard && startupToast.tick < toastHoldTicks {
				return 0
			}
			startupToast.tick++
			if startupToast.tick <= toastHoldTicks {
				fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			} else {
				fadeStep := startupToast.tick - toastHoldTicks
				if fadeStep >= toastFadeTicks {
					startupToast.cerrarInmediato()
					return 0
				}
				frac := 1.0 - float64(fadeStep)/float64(toastFadeTicks)
				a := byte(float64(toastBaseAlpha) * frac)
				startupToast.alpha = a
				fnSetLayeredWindowAttributes.Call(uintptr(hwnd), 0, uintptr(a), gLWAAlpha)
			}
			return 0
		}
	case gWMDestroy:
		if startupToast != nil && startupToast.hwnd == hwnd {
			if startupToast.hIconLogo != 0 {
				fnDestroyIcon.Call(uintptr(startupToast.hIconLogo))
			}
			for _, f := range []syscall.Handle{startupToast.fontTitle, startupToast.fontSub, startupToast.fontBadge, startupToast.fontSmall} {
				if f != 0 {
					fnDeleteObject.Call(uintptr(f))
				}
			}
			startupToast = nil
		}
		return 0
	}
	r, _, _ := fnDefWindowProcW.Call(uintptr(hwnd), uintptr(msg), wParam, lParam)
	return r
}

// mostrarWidgetLicenciaInicio displays the translucent smoked-glass author/license
// widget anchored to the bottom-right of the main Binols window and auto-fades it out.
func (g *guiAppState) mostrarWidgetLicenciaInicio() {
	if g == nil || g.hwnd == 0 {
		return
	}
	if startupToast != nil && startupToast.hwnd != 0 {
		startupToast.cerrarInmediato()
	}

	hCur, _, _ := fnLoadCursorW.Call(0, gIDCArrow)
	className := utf16Ptr("BinolsToastWidgetClass")
	wc := gWndClassExW{
		cbSize:        uint32(unsafe.Sizeof(gWndClassExW{})),
		lpfnWndProc:   syscall.NewCallback(guiToastWndProc),
		hInstance:     g.hInst,
		hCursor:       syscall.Handle(hCur),
		hbrBackground: g.brushBlack,
		lpszClassName: className,
	}
	fnRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	var rc gRect
	fnGetWindowRect.Call(uintptr(g.hwnd), uintptr(unsafe.Pointer(&rc)))
	x := rc.Right - toastWidth - 22
	y := rc.Bottom - toastHeight - 40
	if x < rc.Left+16 {
		x = rc.Left + 16
	}
	if y < rc.Top+48 {
		y = rc.Top + 48
	}

	fTitle := crearFuenteUI(16, 700)
	fSub := crearFuenteUI(13, 400)
	fBadge := crearFuenteUI(12, 600)
	fSmall := crearFuenteUI(11, 400)

	hBigLogo, hSmallLogo := crearIconosPikachu()
	if hSmallLogo != 0 && hSmallLogo != hBigLogo {
		fnDestroyIcon.Call(uintptr(hSmallLogo))
	}

	startupToast = &startupToastState{
		owner:     g.hwnd,
		hIconLogo: hBigLogo,
		alpha:     toastBaseAlpha,
		fontTitle: fTitle,
		fontSub:   fSub,
		fontBadge: fBadge,
		fontSmall: fSmall,
	}

	hwnd, _, _ := fnCreateWindowExW.Call(
		gWSExLayered|gWSExToolWindow|gWSExNoActivate,
		uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(utf16Ptr("Binols License"))),
		gWSPopup,
		uintptr(x), uintptr(y), uintptr(toastWidth), uintptr(toastHeight),
		uintptr(g.hwnd), 0, uintptr(g.hInst), 0,
	)
	if hwnd == 0 {
		if hBigLogo != 0 {
			fnDestroyIcon.Call(uintptr(hBigLogo))
		}
		startupToast = nil
		return
	}
	startupToast.hwnd = syscall.Handle(hwnd)

	// Windows 11 native corners + theme border tint
	th := currentTheme()
	cornerPref := th.Win11Round
	if cornerPref == 0 {
		cornerPref = 2
	}
	fnDwmSetWindowAttribute.Call(hwnd, 33, uintptr(unsafe.Pointer(&cornerPref)), 4)
	borderCol := uint32(th.Border.r) | (uint32(th.Border.g) << 8) | (uint32(th.Border.b) << 16)
	fnDwmSetWindowAttribute.Call(hwnd, 34, uintptr(unsafe.Pointer(&borderCol)), 4)

	// Set smooth glass translucent opacity (~85%)
	fnSetLayeredWindowAttributes.Call(hwnd, 0, uintptr(toastBaseAlpha), gLWAAlpha)
	fnShowWindow.Call(hwnd, gSWShowNoActivate)
	fnUpdateWindow.Call(hwnd)
	fnSetTimer.Call(hwnd, toastTimerID, toastTickMs, 0)
}

func reposicionarWidgetLicencia(ownerHwnd syscall.Handle) {
	if startupToast == nil || startupToast.hwnd == 0 || ownerHwnd == 0 {
		return
	}
	var rc gRect
	fnGetWindowRect.Call(uintptr(ownerHwnd), uintptr(unsafe.Pointer(&rc)))
	x := rc.Right - toastWidth - 22
	y := rc.Bottom - toastHeight - 40
	if x < rc.Left+16 {
		x = rc.Left + 16
	}
	if y < rc.Top+48 {
		y = rc.Top + 48
	}
	fnMoveWindow.Call(uintptr(startupToast.hwnd), uintptr(x), uintptr(y), uintptr(toastWidth), uintptr(toastHeight), 1)
}
