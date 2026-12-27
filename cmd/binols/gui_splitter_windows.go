//go:build windows

// Interactive vertical splitter control (BinolsSplitterClass) for dynamic
// panel resizing and double-click collapse/expand of the left map explorer.
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package main

import (
	"syscall"
	"unsafe"
)

var fnGetCursorPos = u32.NewProc("GetCursorPos")
var fnScreenToClient = u32.NewProc("ScreenToClient")

const (
	gIDCSizeWE     = 32644
	idCtrlSplitter = 2012
	splitterW      = 7
	minLeftPanelW  = 210
	minRightPanelW = 460
	defaultLeftW   = 336
)

func (g *guiAppState) pintarSplitter(hwnd syscall.Handle) {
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
	dc := syscall.Handle(hdc)

	th := currentTheme()
	if g.dragSplit {
		hl := blendRGB(th.Panel, th.Accent, 0.25)
		fillSolidRect(dc, 0, 0, w, h, hl.r, hl.g, hl.b)
		fillSolidRect(dc, w/2-1, 0, w/2+1, h, th.Accent.r, th.Accent.g, th.Accent.b)
	} else {
		fillSolidRect(dc, 0, 0, w, h, th.Bg.r, th.Bg.g, th.Bg.b)
		// Subtle grip handle in the center
		midY := h / 2
		drawLine(dc, w/2, 4, w/2, h-4, 1, th.Border.r, th.Border.g, th.Border.b)
		for dy := int32(-14); dy <= 14; dy += 7 {
			fillSolidRect(dc, w/2-1, midY+dy, w/2+2, midY+dy+3, th.Muted.r, th.Muted.g, th.Muted.b)
		}
	}
}

func guiSplitterWndProc(hwnd syscall.Handle, msg uint32, wParam, lParam uintptr) uintptr {
	switch msg {
	case gWMEraseBkgnd:
		return 1
	case gWMPaint:
		if guiApp != nil {
			guiApp.pintarSplitter(hwnd)
			return 0
		}
	case gWMLButtonDown:
		if guiApp != nil {
			guiApp.dragSplit = true
			guiApp.dragLastX = int32(int16(lParam & 0xFFFF))
			fnSetCapture.Call(uintptr(hwnd))
			fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			return 0
		}
	case gWMMouseMove:
		if guiApp != nil && guiApp.dragSplit {
			// Compute delta in parent coordinates (immune to splitter self-movement oscillation)
			dx := int(int16(lParam&0xFFFF)) - int(guiApp.dragLastX)
			if dx == 0 {
				return 0
			}
			var rc gRect
			fnGetClientRect.Call(uintptr(guiApp.hwnd), uintptr(unsafe.Pointer(&rc)))
			winW := int(rc.Right - rc.Left)
			baseW := guiApp.leftPanelW
			if guiApp.leftCollapsed {
				baseW = 0
			}
			delta := dx
			if guiApp.explorerDock == DockRight {
				delta = -dx
			}
			newW := baseW + delta
			maxW := winW - minRightPanelW - splitterW - 18
			if maxW < minLeftPanelW {
				maxW = minLeftPanelW
			}
			if newW < 60 {
				if !guiApp.leftCollapsed {
					guiApp.leftCollapsed = true
					guiApp.layout()
				}
				return 0
			}
			if newW < minLeftPanelW {
				newW = minLeftPanelW
			}
			if newW > maxW {
				newW = maxW
			}
			if guiApp.leftCollapsed || newW != guiApp.leftPanelW {
				guiApp.leftCollapsed = false
				guiApp.leftPanelW = newW
				guiApp.layout()
			}
			return 0
		}
	case gWMLButtonUp:
		if guiApp != nil && guiApp.dragSplit {
			guiApp.dragSplit = false
			fnReleaseCapture.Call()
			fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			return 0
		}
	case gWMLButtonDbl:
		if guiApp != nil {
			guiApp.leftCollapsed = !guiApp.leftCollapsed
			if !guiApp.leftCollapsed && guiApp.leftPanelW < minLeftPanelW {
				guiApp.leftPanelW = defaultLeftW
			}
			guiApp.layout()
			return 0
		}
	}
	r, _, _ := fnDefWindowProcW.Call(uintptr(hwnd), uintptr(msg), wParam, lParam)
	return r
}
