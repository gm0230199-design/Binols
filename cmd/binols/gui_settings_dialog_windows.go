//go:build windows

// Native dark-themed Appearance & Theme Settings dialog (opened via the top-right ⚙ gear icon).
// Allows instant live switching of all 18 themes, surface style (Auto/Matte/Glass/Tonal),
// corner geometry (Auto/Sharp/Std/Pill), icon harmony (Auto/Mono/Color), and 2D/3D heatmap palette
// (Classic/Viridis/Plasma/Mono), persisted to %LOCALAPPDATA%\binols\ui_config.json.
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package main

import (
	"fmt"
	"sync"
	"syscall"
	"unsafe"
)

const (
	idSetThemeBase = 9300 // 9300..9317 (18 themes)
	idSetSurfBase  = 9330 // 9330..9333 (auto, matte, glass, tonal)
	idSetCornBase  = 9340 // 9340..9343 (auto, sharp, standard, pill)
	idSetIconBase  = 9350 // 9350..9352 (auto, mono, color)
	idSetBlurBase  = 9360 // 9360..9363 (off, blur, acrylic, mica)
	idSetOpacBase  = 9370 // 9370..9374 (100, 94, 88, 82, 75)
	idSetBtnReset  = 9390
	idSetBtnOK     = 9391
	idSetBtnEditor = 9392
)

var (
	settingsSurfVals = [4]string{"auto", "matte", "glass", "tonal"}
	settingsSurfLbls = [4]string{"Auto", "Matte", "Glass", "Tonal"}
	settingsCornVals = [4]string{"auto", "sharp", "standard", "pill"}
	settingsCornLbls = [4]string{"Auto", "Sharp", "Std", "Pill"}
	settingsIconVals = [3]string{"auto", "mono", "color"}
	settingsIconLbls = [3]string{"Auto", "Mono", "Color"}
	settingsBlurVals = [4]string{"off", "blur", "acrylic", "mica"}
	settingsBlurLbls = [4]string{"Off", "Blur", "Acrylic", "Mica"}
	settingsOpacVals = [5]int{100, 94, 88, 82, 75}
	settingsOpacLbls = [5]string{"100%", "94%", "88%", "82%", "75%"}
)

type settingsDialogState struct {
	hwnd      syscall.Handle
	app       *guiAppState
	done      bool
	fontTitle syscall.Handle
	fontLbl   syscall.Handle
	fontBtn   syscall.Handle
}

var (
	settingsDlgRegOnce sync.Once
	activeSettingsDlg  *settingsDialogState
)

func registerSettingsDialogClass() {
	settingsDlgRegOnce.Do(func() {
		clsName := utf16Ptr("BinolsSettingsDialogClass")
		hInst, _, _ := fnGetModuleHandleW.Call(0)
		hCur, _, _ := fnLoadCursorW.Call(0, 32512)
		hIconBig, hIconSm := crearIconosPikachu()
		wc := gWndClassExW{
			cbSize:        uint32(unsafe.Sizeof(gWndClassExW{})),
			style:         0x0003,
			lpfnWndProc:   syscall.NewCallback(settingsDialogWndProc),
			hInstance:     syscall.Handle(hInst),
			hIcon:         hIconBig,
			hCursor:       syscall.Handle(hCur),
			hbrBackground: 0,
			lpszClassName: clsName,
			hIconSm:       hIconSm,
		}
		fnRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
	})
}

func (g *guiAppState) mostrarDialogoApariencia() {
	registerSettingsDialogClass()

	st := &settingsDialogState{app: g}
	activeSettingsDlg = st
	defer func() {
		if activeSettingsDlg == st {
			activeSettingsDlg = nil
		}
	}()

	hInst, _, _ := fnGetModuleHandleW.Call(0)
	parent := syscall.Handle(0)
	if g != nil {
		parent = g.hwnd
	}
	style := uintptr(0x90C80000) // WS_POPUP | WS_CAPTION | WS_SYSMENU | WS_VISIBLE
	exStyle := uintptr(0x00000100)
	dlgW, dlgH := ajustarTamanoVentanaCliente(940, 496, uint32(style), uint32(exStyle))
	px, py := centrarVentanaSobrePadre(parent, dlgW, dlgH)
	h, _, _ := fnCreateWindowExW.Call(
		exStyle,
		uintptr(unsafe.Pointer(utf16Ptr("BinolsSettingsDialogClass"))),
		uintptr(unsafe.Pointer(utf16Ptr("Binols — UI / Theme"))),
		style,
		uintptr(px), uintptr(py), uintptr(dlgW), uintptr(dlgH),
		uintptr(parent), 0, hInst, 0,
	)
	if h == 0 {
		return
	}
	st.hwnd = syscall.Handle(h)
	activarBarraTituloOscura(st.hwnd)
	hBigS, hSmS := crearIconosPikachu()
	aplicarIconoVentanaPikachu(st.hwnd, hBigS, hSmS)

	st.fontTitle = crearFuenteUI(16, 700)
	st.fontLbl = crearFuenteUI(13, 600)
	st.fontBtn = crearFuenteUI(13, 400)
	defer func() {
		for _, f := range []syscall.Handle{st.fontTitle, st.fontLbl, st.fontBtn} {
			if f != 0 {
				fnDeleteObject.Call(uintptr(f))
			}
		}
	}()

	var rc gRect
	fnGetClientRect.Call(uintptr(st.hwnd), uintptr(unsafe.Pointer(&rc)))
	cw := rc.Right - rc.Left
	ch := rc.Bottom - rc.Top

	mkBtn := func(txt string, id uintptr, x, y, w, bh int32) {
		bhw, _, _ := fnCreateWindowExW.Call(
			0,
			uintptr(unsafe.Pointer(utf16Ptr("BUTTON"))),
			uintptr(unsafe.Pointer(utf16Ptr(txt))),
			gWSChild|gWSVisible|gWSTabStop|gBSOwnerDraw,
			uintptr(x), uintptr(y), uintptr(w), uintptr(bh),
			uintptr(st.hwnd), id, hInst, 0,
		)
		if bhw != 0 && st.fontBtn != 0 {
			fnSendMessageW.Call(bhw, gWMSetFont, uintptr(st.fontBtn), 1)
		}
	}

	// 18 temas en rejilla 3x6
	pad := int32(16)
	gapX, gapY := int32(8), int32(6)
	cols := int32(3)
	cardW := (cw - 2*pad - (cols-1)*gapX) / cols
	cardH := int32(28)
	startY := int32(44)
	for i, th := range supportedThemes {
		r := int32(i) / cols
		c := int32(i) % cols
		x := pad + c*(cardW+gapX)
		y := startY + r*(cardH+gapY)
		mkBtn(th.Name, uintptr(idSetThemeBase+i), x, y, cardW, cardH)
	}

	// 5 filas ordenadas de apariencia (Surface, Corners, Icons, Blur, Opacity)
	optY := startY + 6*(cardH+gapY) + 18
	rowH := int32(34)
	ctrlX := int32(118)
	segW := int32(84)
	segH := int32(26)
	for i, lbl := range settingsSurfLbls {
		mkBtn(lbl, uintptr(idSetSurfBase+i), ctrlX+int32(i)*(segW+6), optY, segW, segH)
	}
	optY += rowH
	for i, lbl := range settingsCornLbls {
		mkBtn(lbl, uintptr(idSetCornBase+i), ctrlX+int32(i)*(segW+6), optY, segW, segH)
	}
	optY += rowH
	for i, lbl := range settingsIconLbls {
		mkBtn(lbl, uintptr(idSetIconBase+i), ctrlX+int32(i)*(segW+6), optY, segW, segH)
	}
	optY += rowH
	for i, lbl := range settingsBlurLbls {
		mkBtn(lbl, uintptr(idSetBlurBase+i), ctrlX+int32(i)*(segW+6), optY, segW, segH)
	}
	optY += rowH
	for i, lbl := range settingsOpacLbls {
		mkBtn(lbl, uintptr(idSetOpacBase+i), ctrlX+int32(i)*(segW+6), optY, segW, segH)
	}

	// Pie: Reset, Editor .btheme y OK
	footBtnY := ch - 42
	mkBtn("Reset", idSetBtnReset, pad, footBtnY, 88, 30)
	mkBtn(tr("te_btn_open_short", "Editor .btheme..."), idSetBtnEditor, pad+96, footBtnY, 142, 30)
	mkBtn(tr("btn_ok", "Aceptar"), idSetBtnOK, cw-pad-104, footBtnY, 104, 30)

	if parent != 0 {
		fnEnableWindow.Call(uintptr(parent), 0)
	}
	fnShowWindow.Call(uintptr(st.hwnd), gSWShow)
	fnUpdateWindow.Call(uintptr(st.hwnd))
	fnSetFocus.Call(uintptr(st.hwnd))

	var msg gMsg
	for !st.done {
		ret, _, _ := fnGetMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(ret) <= 0 {
			break
		}
		if msg.message == gWMKeyDown && (msg.wParam == 0x1B || msg.wParam == 0x0D) {
			st.done = true
			break
		}
		fnTranslateMessage.Call(uintptr(unsafe.Pointer(&msg)))
		fnDispatchMessageW.Call(uintptr(unsafe.Pointer(&msg)))
	}

	if parent != 0 {
		fnEnableWindow.Call(uintptr(parent), 1)
	}
	fnDestroyWindow.Call(uintptr(st.hwnd))
	if parent != 0 {
		fnSetFocus.Call(uintptr(parent))
	}
}

func (st *settingsDialogState) refrescarEnVivo() {
	if st == nil {
		return
	}
	if st.app != nil {
		st.app.aplicarConfigVisualEnVivo()
	} else {
		saveUIConfig()
	}
	if st.hwnd != 0 {
		activarBarraTituloOscura(st.hwnd)
		fnRedrawWindow.Call(uintptr(st.hwnd), 0, 0, 0x0001|0x0004|0x0080|0x0100)
	}
}

func settingsDialogWndProc(hwnd syscall.Handle, msg uint32, wParam, lParam uintptr) uintptr {
	st := activeSettingsDlg
	switch msg {
	case gWMEraseBkgnd:
		return 1
	case gWMPaint:
		var ps gPaintStruct
		hdcRaw, _, _ := fnBeginPaint.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&ps)))
		hdc := syscall.Handle(hdcRaw)
		var rc gRect
		fnGetClientRect.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&rc)))
		w, h := rc.Right-rc.Left, rc.Bottom-rc.Top
		th := currentTheme()

		fillSolidRect(hdc, 0, 0, w, h, th.Bg.r, th.Bg.g, th.Bg.b)
		fillSolidRect(hdc, 0, h-54, w, h, th.Panel.r, th.Panel.g, th.Panel.b)
		drawLine(hdc, 0, h-54, w, h-54, 1, th.Border.r, th.Border.g, th.Border.b)

		if st != nil {
			pad := int32(16)
			hdr := fmt.Sprintf("Theme (%d) — %s", len(supportedThemes), th.Name)
			drawTextAt(hdc, st.fontTitle, hdr, pad, 10, w-pad, 36, th.Text.r, th.Text.g, th.Text.b, gDTLeft|gDTVCenter|gDTSingleLine)

			divY := int32(44 + 6*34 + 6)
			drawLine(hdc, pad, divY, w-pad, divY, 1, th.Border.r, th.Border.g, th.Border.b)

			optY := divY + 12
			rowH := int32(34)
			drawTextAt(hdc, st.fontLbl, "Surface", pad, optY, 112, optY+26, th.Muted.r, th.Muted.g, th.Muted.b, gDTLeft|gDTVCenter|gDTSingleLine)
			drawTextAt(hdc, st.fontLbl, "Corners", pad, optY+rowH, 112, optY+rowH+26, th.Muted.r, th.Muted.g, th.Muted.b, gDTLeft|gDTVCenter|gDTSingleLine)
			drawTextAt(hdc, st.fontLbl, "Icons", pad, optY+2*rowH, 112, optY+2*rowH+26, th.Muted.r, th.Muted.g, th.Muted.b, gDTLeft|gDTVCenter|gDTSingleLine)
			drawTextAt(hdc, st.fontLbl, "Blur", pad, optY+3*rowH, 112, optY+3*rowH+26, th.Muted.r, th.Muted.g, th.Muted.b, gDTLeft|gDTVCenter|gDTSingleLine)
			drawTextAt(hdc, st.fontLbl, "Opacity", pad, optY+4*rowH, 112, optY+4*rowH+26, th.Muted.r, th.Muted.g, th.Muted.b, gDTLeft|gDTVCenter|gDTSingleLine)

			// Nota discreta a la derecha de Blur indicando que 3D siempre es 100% opaco
			drawTextAt(hdc, st.fontBtn, "(3D: 100% solid)", 118+4*90+8, optY+3*rowH, w-pad, optY+3*rowH+26, th.Muted.r, th.Muted.g, th.Muted.b, gDTLeft|gDTVCenter|gDTSingleLine)

			// Info de configuración activa en el pie
			footTxt := fmt.Sprintf("%s · r=%dpx · %s %d%%", th.Style, th.Radius, activeUIConfig.BackdropMode, activeUIConfig.OpacityPct)
			drawTextAt(hdc, st.fontBtn, footTxt, 260, h-42, w-128, h-12, th.Muted.r, th.Muted.g, th.Muted.b, gDTCenter|gDTVCenter|gDTSingleLine)
		}
		fnEndPaint.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&ps)))
		return 0

	case gWMDrawItem:
		if st == nil || lParam == 0 {
			return 0
		}
		dis := (*drawItemStruct)(ptrFromLParam(lParam))
		r := dis.rcItem
		hdc := dis.hDC
		id := dis.ctlID
		pressed := (dis.itemState & gODSSelected) != 0
		th := currentTheme()

		isActive := false
		var swatch rgbColor
		hasSwatch := false
		if id >= idSetThemeBase && int(id-idSetThemeBase) < len(supportedThemes) {
			cand := supportedThemes[id-idSetThemeBase]
			isActive = cand.ID == activeThemeID
			swatch = cand.Accent
			hasSwatch = true
		} else if id >= idSetSurfBase && int(id-idSetSurfBase) < len(settingsSurfVals) {
			isActive = activeUIConfig.SurfaceStyle == settingsSurfVals[id-idSetSurfBase]
		} else if id >= idSetCornBase && int(id-idSetCornBase) < len(settingsCornVals) {
			isActive = activeUIConfig.CornerMode == settingsCornVals[id-idSetCornBase]
		} else if id >= idSetIconBase && int(id-idSetIconBase) < len(settingsIconVals) {
			isActive = activeUIConfig.IconMode == settingsIconVals[id-idSetIconBase]
		} else if id >= idSetBlurBase && int(id-idSetBlurBase) < len(settingsBlurVals) {
			isActive = activeUIConfig.BackdropMode == settingsBlurVals[id-idSetBlurBase]
		} else if id >= idSetOpacBase && int(id-idSetOpacBase) < len(settingsOpacVals) {
			isActive = activeUIConfig.OpacityPct == settingsOpacVals[id-idSetOpacBase]
		}

		bgClean := th.Bg
		if id == idSetBtnReset || id == idSetBtnOK || id == idSetBtnEditor {
			bgClean = th.Panel
		}
		fillSolidRect(hdc, r.Left, r.Top, r.Right, r.Bottom, bgClean.r, bgClean.g, bgClean.b)

		var topC, botC, bdC, fgC rgbColor
		if id == idSetBtnOK {
			topC = blendRGB(th.Surface, th.Accent, 0.28)
			botC = blendRGB(th.Panel, th.Accent, 0.14)
			bdC = blendRGB(th.Border, th.Accent, 0.65)
			fgC = rgbColor{0xFF, 0xFF, 0xFF}
		} else if isActive {
			topC = blendRGB(th.Surface, th.Accent, 0.24)
			botC = blendRGB(th.Panel, th.Accent, 0.12)
			bdC = th.Accent
			fgC = rgbColor{0xFF, 0xFF, 0xFF}
		} else {
			topC = th.Surface
			botC = th.Panel
			bdC = th.Border
			fgC = th.Text
		}
		if pressed {
			topC = darkenRGB(topC, 0.18)
			botC = topC
		} else if th.Style == "matte" {
			botC = topC
		}
		rad := th.Radius
		if rad > 8 {
			rad = 8
		}
		drawGlassSurface(hdc, r.Left, r.Top, r.Right, r.Bottom, rad, topC, botC, bdC, lightenRGB(bdC, 0.18), th.Style == "glass")

		txt := getCtrlText(dis.hwndItem)
		if hasSwatch {
			// Franja vertical limpia del color de acento del tema (sin puntos cuadrados)
			fillSolidRect(hdc, r.Left+4, r.Top+5, r.Left+8, r.Bottom-5, swatch.r, swatch.g, swatch.b)
			drawTextAt(hdc, st.fontBtn, txt, r.Left+13, r.Top, r.Right-4, r.Bottom, fgC.r, fgC.g, fgC.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000)
		} else {
			drawTextAt(hdc, st.fontBtn, txt, r.Left+4, r.Top, r.Right-4, r.Bottom, fgC.r, fgC.g, fgC.b, gDTCenter|gDTVCenter|gDTSingleLine)
		}
		return 1

	case gWMCommand:
		if st == nil {
			return 0
		}
		id := uint32(wParam & 0xFFFF)
		switch {
		case id >= idSetThemeBase && int(id-idSetThemeBase) < len(supportedThemes):
			cand := supportedThemes[id-idSetThemeBase]
			activeThemeID = cand.ID
			activeUIConfig.ThemeID = cand.ID
			st.refrescarEnVivo()
			return 0
		case id >= idSetSurfBase && int(id-idSetSurfBase) < len(settingsSurfVals):
			activeUIConfig.SurfaceStyle = settingsSurfVals[id-idSetSurfBase]
			st.refrescarEnVivo()
			return 0
		case id >= idSetCornBase && int(id-idSetCornBase) < len(settingsCornVals):
			activeUIConfig.CornerMode = settingsCornVals[id-idSetCornBase]
			st.refrescarEnVivo()
			return 0
		case id >= idSetIconBase && int(id-idSetIconBase) < len(settingsIconVals):
			activeUIConfig.IconMode = settingsIconVals[id-idSetIconBase]
			st.refrescarEnVivo()
			return 0
		case id >= idSetBlurBase && int(id-idSetBlurBase) < len(settingsBlurVals):
			activeUIConfig.BackdropMode = settingsBlurVals[id-idSetBlurBase]
			if activeUIConfig.BackdropMode != "off" && activeUIConfig.OpacityPct >= 100 {
				activeUIConfig.OpacityPct = 88
			}
			st.refrescarEnVivo()
			return 0
		case id >= idSetOpacBase && int(id-idSetOpacBase) < len(settingsOpacVals):
			activeUIConfig.OpacityPct = settingsOpacVals[id-idSetOpacBase]
			st.refrescarEnVivo()
			return 0
		case id == idSetBtnReset:
			activeThemeID = "omarchy"
			activeUIConfig = uiConfig{
				ThemeID:      "omarchy",
				SurfaceStyle: "auto",
				CornerMode:   "auto",
				IconMode:     "auto",
				BackdropMode: "off",
				OpacityPct:   100,
			}
			st.refrescarEnVivo()
			return 0
		case id == idSetBtnEditor:
			openEditor := st.app
			st.done = true
			if openEditor != nil {
				fnPostMessageW.Call(uintptr(openEditor.hwnd), gWMCommand, idMenuThemeEditor, 0)
			}
			return 0
		case id == idSetBtnOK:
			st.done = true
			return 0
		}

	case gWMClose:
		if st != nil {
			st.done = true
		}
		return 0
	}
	ret, _, _ := fnDefWindowProcW.Call(uintptr(hwnd), uintptr(msg), wParam, lParam)
	return ret
}
