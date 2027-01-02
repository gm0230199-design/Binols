//go:build windows

// Native dark-themed Appearance & Theme Settings dialog (opened via the top-right ⚙ gear icon).
// Allows instant live switching of all 18 themes, Text/UI Size (Auto HiDPI or 90%..200%),
// surface style (Auto/Matte/Glass/Tonal), corner geometry (Auto/Sharp/Std/Pill),
// icon harmony (Auto/Mono/Color), backdrop blur, and opacity — persisted to %LOCALAPPDATA%\binols\ui_config.json.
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
	idSetScaleBase = 9320 // 9320..9327 (Auto, 90%, 100%, 115%, 125%, 150%, 175%, 200%)
	idSetSurfBase  = 9330 // 9330..9333 (auto, matte, glass, tonal)
	idSetCornBase  = 9340 // 9340..9343 (auto, sharp, standard, pill)
	idSetIconBase  = 9350 // 9350..9352 (auto, mono, color)
	idSetBlurBase  = 9360 // 9360..9363 (off, blur, acrylic, mica)
	idSetOpacBase  = 9370 // 9370..9374 (100, 94, 88, 82, 75)
	idSetCellBase  = 9380 // 9380..9383 (75%, 88%, 100%, 120%)
	idSetBgBase    = 9385 // 9385..9387 (workshop, off, custom...)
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
	settingsCellVals = [4]int{75, 88, 100, 120}
	settingsCellLbls = [4]string{"75%", "88%", "100%", "120%"}
	settingsBgVals   = [3]string{"workshop", "off", "custom"}
)

type settingsDialogState struct {
	hwnd      syscall.Handle
	app       *guiAppState
	done      bool
	fontTitle syscall.Handle
	fontLbl   syscall.Handle
	fontBtn   syscall.Handle

	btnThemes [18]syscall.Handle
	btnScale  [8]syscall.Handle
	btnSurf   [4]syscall.Handle
	btnCorn   [4]syscall.Handle
	btnIcon   [3]syscall.Handle
	btnBlur   [4]syscall.Handle
	btnOpac   [5]syscall.Handle
	btnCell   [4]syscall.Handle
	btnBg     [3]syscall.Handle
	btnReset  syscall.Handle
	btnEditor syscall.Handle
	btnOK     syscall.Handle

	// Geometría calculada para Painting consistente en cualquier escala DPI
	pad    int32
	lblW   int32
	ctrlX  int32
	divY   int32
	optY   int32
	rowH   int32
	segH   int32
	blurX2 int32
	footH  int32
	footY  int32
	footX1 int32
	footX2 int32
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

func (st *settingsDialogState) reconstruirFuentes() {
	oldT, oldL, oldB := st.fontTitle, st.fontLbl, st.fontBtn
	st.fontTitle = crearFuenteUI(16, 700)
	st.fontLbl = crearFuenteUI(13, 600)
	st.fontBtn = crearFuenteUI(13, 400)
	applyF := func(h syscall.Handle) {
		if h != 0 && st.fontBtn != 0 {
			fnSendMessageW.Call(uintptr(h), gWMSetFont, uintptr(st.fontBtn), 0)
		}
	}
	for _, h := range st.btnThemes {
		applyF(h)
	}
	for _, h := range st.btnScale {
		applyF(h)
	}
	for _, h := range st.btnSurf {
		applyF(h)
	}
	for _, h := range st.btnCorn {
		applyF(h)
	}
	for _, h := range st.btnIcon {
		applyF(h)
	}
	for _, h := range st.btnBlur {
		applyF(h)
	}
	for _, h := range st.btnOpac {
		applyF(h)
	}
	for _, h := range st.btnCell {
		applyF(h)
	}
	for _, h := range st.btnBg {
		applyF(h)
	}
	applyF(st.btnReset)
	applyF(st.btnEditor)
	applyF(st.btnOK)
	for _, f := range []syscall.Handle{oldT, oldL, oldB} {
		if f != 0 {
			fnDeleteObject.Call(uintptr(f))
		}
	}
}

func (st *settingsDialogState) layoutControls() {
	if st == nil || st.hwnd == 0 {
		return
	}
	var rc gRect
	fnGetClientRect.Call(uintptr(st.hwnd), uintptr(unsafe.Pointer(&rc)))
	cw := rc.Right - rc.Left
	ch := rc.Bottom - rc.Top
	if cw < 320 || ch < 260 {
		return
	}

	pad := uiPx32(16)
	gapX := uiPx32(8)
	gapY := uiPx32(6)
	cols := int32(3)
	hdrH := uiPx32(42)
	footH := uiPx32(54)
	rowH := uiPx32(34)
	segH := uiPx32(26)
	cardH := uiPx32(28)

	// Comprimir verticalmente con elegancia si la ventana está ajustada a pantalla pequeña
	availBody := ch - hdrH - footH - uiPx32(20)
	needBody := 6*(cardH+gapY) + uiPx32(14) + 8*rowH
	if needBody > availBody && availBody > 240 {
		ratio := float64(availBody) / float64(needBody)
		cardH = int32(float64(cardH) * ratio)
		if cardH < 22 {
			cardH = 22
		}
		gapY = int32(float64(gapY) * ratio)
		if gapY < 3 {
			gapY = 3
		}
		rowH = int32(float64(rowH) * ratio)
		if rowH < 26 {
			rowH = 26
		}
		segH = rowH - 6
		if segH < 20 {
			segH = 20
		}
	}

	cardW := (cw - 2*pad - (cols-1)*gapX) / cols
	startY := hdrH
	for i := range st.btnThemes {
		r := int32(i) / cols
		c := int32(i) % cols
		x := pad + c*(cardW+gapX)
		y := startY + r*(cardH+gapY)
		fnMoveWindow.Call(uintptr(st.btnThemes[i]), uintptr(x), uintptr(y), uintptr(cardW), uintptr(cardH), 1)
	}

	divY := startY + 6*(cardH+gapY) + uiPx32(4)
	optY := divY + uiPx32(10)
	lblW := uiPx32(160)
	if lblW > cw/3 {
		lblW = cw / 3
	}
	ctrlX := pad + lblW + uiPx32(8)
	availRowW := cw - ctrlX - pad
	segGap := uiPx32(6)

	// Fila 0: Tamaño de texto (8 botones repartidos limpiamente sin desbordar jamás)
	scaleW := (availRowW - int32(len(st.btnScale)-1)*segGap) / int32(len(st.btnScale))
	if scaleW > uiPx32(84) {
		scaleW = uiPx32(84)
	}
	if scaleW < 42 {
		scaleW = 42
	}
	for i, bh := range st.btnScale {
		x := ctrlX + int32(i)*(scaleW+segGap)
		fnMoveWindow.Call(uintptr(bh), uintptr(x), uintptr(optY), uintptr(scaleW), uintptr(segH), 1)
	}

	segW := uiPx32(84)
	if 5*segW+4*segGap > availRowW {
		segW = (availRowW - 4*segGap) / 5
		if segW < 50 {
			segW = 50
		}
	}
	placeRow := func(rowIdx int32, btns []syscall.Handle) int32 {
		y := optY + rowIdx*rowH
		endX := ctrlX
		for i, bh := range btns {
			x := ctrlX + int32(i)*(segW+segGap)
			fnMoveWindow.Call(uintptr(bh), uintptr(x), uintptr(y), uintptr(segW), uintptr(segH), 1)
			endX = x + segW
		}
		return endX
	}
	placeRow(1, st.btnCell[:])
	placeRow(2, st.btnBg[:])
	placeRow(3, st.btnSurf[:])
	placeRow(4, st.btnCorn[:])
	placeRow(5, st.btnIcon[:])
	blurEndX := placeRow(6, st.btnBlur[:])
	placeRow(7, st.btnOpac[:])

	// Pie: Reset, Editor .btheme y Aceptar
	btnH := uiPx32(30)
	if btnH > footH-12 {
		btnH = footH - 12
	}
	footBtnY := ch - footH + (footH-btnH)/2
	resetW := uiPx32(88)
	edW := uiPx32(150)
	okW := uiPx32(108)
	fnMoveWindow.Call(uintptr(st.btnReset), uintptr(pad), uintptr(footBtnY), uintptr(resetW), uintptr(btnH), 1)
	fnMoveWindow.Call(uintptr(st.btnEditor), uintptr(pad+resetW+uiPx32(8)), uintptr(footBtnY), uintptr(edW), uintptr(btnH), 1)
	fnMoveWindow.Call(uintptr(st.btnOK), uintptr(cw-pad-okW), uintptr(footBtnY), uintptr(okW), uintptr(btnH), 1)

	st.pad = pad
	st.lblW = lblW
	st.ctrlX = ctrlX
	st.divY = divY
	st.optY = optY
	st.rowH = rowH
	st.segH = segH
	st.blurX2 = blurEndX + uiPx32(10)
	st.footH = footH
	st.footY = footBtnY
	st.footX1 = pad + resetW + uiPx32(8) + edW + uiPx32(10)
	st.footX2 = cw - pad - okW - uiPx32(10)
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
	style := uintptr(gWSOverlappedWindow | gWSClipChildren)
	exStyle := uintptr(0x00000100)
	baseCW := uiPx32(940)
	baseCH := uiPx32(604)
	scrW, _, _ := fnGetSystemMetrics.Call(gSMCXScreen)
	scrH, _, _ := fnGetSystemMetrics.Call(gSMCYScreen)
	if int32(scrW) > 400 && baseCW > int32(scrW)-60 {
		baseCW = int32(scrW) - 60
	}
	if int32(scrH) > 400 && baseCH > int32(scrH)-90 {
		baseCH = int32(scrH) - 90
	}
	dlgW, dlgH := ajustarTamanoVentanaCliente(baseCW, baseCH, uint32(style), uint32(exStyle))
	px, py := centrarVentanaSobrePadre(parent, dlgW, dlgH)
	h, _, _ := fnCreateWindowExW.Call(
		exStyle,
		uintptr(unsafe.Pointer(utf16Ptr("BinolsSettingsDialogClass"))),
		uintptr(unsafe.Pointer(utf16Ptr(tr("ui_settings_title", "Binols — UI / Theme & Text Size")))),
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

	mkBtn := func(txt string, id uintptr) syscall.Handle {
		bhw, _, _ := fnCreateWindowExW.Call(
			0,
			uintptr(unsafe.Pointer(utf16Ptr("BUTTON"))),
			uintptr(unsafe.Pointer(utf16Ptr(txt))),
			gWSChild|gWSVisible|gWSTabStop|gBSOwnerDraw,
			0, 0, 80, 26,
			uintptr(st.hwnd), id, hInst, 0,
		)
		if bhw != 0 && st.fontBtn != 0 {
			fnSendMessageW.Call(bhw, gWMSetFont, uintptr(st.fontBtn), 1)
		}
		return syscall.Handle(bhw)
	}

	for i, th := range supportedThemes {
		if i < len(st.btnThemes) {
			st.btnThemes[i] = mkBtn(th.Name, uintptr(idSetThemeBase+i))
		}
	}
	for i, lbl := range settingsTextScaleLbls {
		st.btnScale[i] = mkBtn(lbl, uintptr(idSetScaleBase+i))
	}
	for i, lbl := range settingsSurfLbls {
		st.btnSurf[i] = mkBtn(lbl, uintptr(idSetSurfBase+i))
	}
	for i, lbl := range settingsCornLbls {
		st.btnCorn[i] = mkBtn(lbl, uintptr(idSetCornBase+i))
	}
	for i, lbl := range settingsIconLbls {
		st.btnIcon[i] = mkBtn(lbl, uintptr(idSetIconBase+i))
	}
	for i, lbl := range settingsBlurLbls {
		st.btnBlur[i] = mkBtn(lbl, uintptr(idSetBlurBase+i))
	}
	for i, lbl := range settingsOpacLbls {
		st.btnOpac[i] = mkBtn(lbl, uintptr(idSetOpacBase+i))
	}
	for i, lbl := range settingsCellLbls {
		st.btnCell[i] = mkBtn(lbl, uintptr(idSetCellBase+i))
	}
	bgLbls := [3]string{
		tr("bg2d3d_workshop", "Workshop"),
		tr("bg2d3d_off", "Off"),
		tr("bg2d3d_custom", "Custom..."),
	}
	for i, lbl := range bgLbls {
		st.btnBg[i] = mkBtn(lbl, uintptr(idSetBgBase+i))
	}
	st.btnReset = mkBtn("Reset", idSetBtnReset)
	st.btnEditor = mkBtn(tr("te_btn_open_short", "Editor .btheme..."), idSetBtnEditor)
	st.btnOK = mkBtn(tr("btn_ok", "Aceptar"), idSetBtnOK)

	st.layoutControls()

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

func (st *settingsDialogState) refrescarEnVivo(rebuildFonts bool) {
	if st == nil {
		return
	}
	if st.app != nil {
		if rebuildFonts {
			st.app.reconstruirFuentesYLayout()
		}
		st.app.aplicarConfigVisualEnVivo()
	} else {
		saveUIConfig()
	}
	if st.hwnd != 0 {
		if rebuildFonts {
			st.reconstruirFuentes()
			st.layoutControls()
		}
		activarBarraTituloOscura(st.hwnd)
		fnRedrawWindow.Call(uintptr(st.hwnd), 0, 0, 0x0001|0x0004|0x0080|0x0100)
	}
}

func settingsDialogWndProc(hwnd syscall.Handle, msg uint32, wParam, lParam uintptr) uintptr {
	st := activeSettingsDlg
	switch msg {
	case gWMEraseBkgnd:
		return 1
	case gWMGetMinMaxInfo:
		if lParam != 0 {
			mmi := (*aiMinMaxInfo)(ptrFromLParam(lParam))
			mmi.MinTrackSize.X = 680
			mmi.MinTrackSize.Y = 440
		}
		return 0
	case gWMSize:
		if st != nil {
			st.layoutControls()
			fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
		}
		return 0
	case gWMPaint:
		var ps gPaintStruct
		hdcRaw, _, _ := fnBeginPaint.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&ps)))
		hdc := syscall.Handle(hdcRaw)
		var rc gRect
		fnGetClientRect.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&rc)))
		w, h := rc.Right-rc.Left, rc.Bottom-rc.Top
		th := currentTheme()
		footH := int32(54)
		if st != nil && st.footH > 0 {
			footH = st.footH
		}
		fillSolidRect(hdc, 0, 0, w, h, th.Bg.r, th.Bg.g, th.Bg.b)
		fillSolidRect(hdc, 0, h-footH, w, h, th.Panel.r, th.Panel.g, th.Panel.b)
		drawLine(hdc, 0, h-footH, w, h-footH, 1, th.Border.r, th.Border.g, th.Border.b)

		if st != nil {
			pad := st.pad
			hdr := fmt.Sprintf("Theme (%d) — %s", len(supportedThemes), th.Name)
			drawTextAt(hdc, st.fontTitle, hdr, pad, uiPx32(8), w-pad, uiPx32(38), th.Text.r, th.Text.g, th.Text.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000)

			drawLine(hdc, pad, st.divY, w-pad, st.divY, 1, th.Border.r, th.Border.g, th.Border.b)

			optY := st.optY
			rowH := st.rowH
			segH := st.segH
			lblR := st.ctrlX - uiPx32(6)
			drawTextAt(hdc, st.fontLbl, tr("ui_text_size_lbl", "Tamaño de texto"), pad, optY, lblR, optY+segH, th.Accent.r, th.Accent.g, th.Accent.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000|0x00000800)
			drawTextAt(hdc, st.fontLbl, tr("ui_cell_size_lbl", "Tamaño de celda"), pad, optY+rowH, lblR, optY+rowH+segH, th.Accent.r, th.Accent.g, th.Accent.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000|0x00000800)
			drawTextAt(hdc, st.fontLbl, tr("ui_bg2d3d_lbl", "Fondo 2D/3D"), pad, optY+2*rowH, lblR, optY+2*rowH+segH, th.Accent.r, th.Accent.g, th.Accent.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000|0x00000800)
			drawTextAt(hdc, st.fontLbl, "Surface", pad, optY+3*rowH, lblR, optY+3*rowH+segH, th.Muted.r, th.Muted.g, th.Muted.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000|0x00000800)
			drawTextAt(hdc, st.fontLbl, "Corners", pad, optY+4*rowH, lblR, optY+4*rowH+segH, th.Muted.r, th.Muted.g, th.Muted.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000|0x00000800)
			drawTextAt(hdc, st.fontLbl, "Icons", pad, optY+5*rowH, lblR, optY+5*rowH+segH, th.Muted.r, th.Muted.g, th.Muted.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000|0x00000800)
			drawTextAt(hdc, st.fontLbl, "Blur", pad, optY+6*rowH, lblR, optY+6*rowH+segH, th.Muted.r, th.Muted.g, th.Muted.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000|0x00000800)
			drawTextAt(hdc, st.fontLbl, "Opacity", pad, optY+7*rowH, lblR, optY+7*rowH+segH, th.Muted.r, th.Muted.g, th.Muted.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000|0x00000800)

			// Nota discreta a la derecha de Blur indicando que 3D siempre es 100% opaco
			if st.blurX2 < w-pad-40 {
				drawTextAt(hdc, st.fontBtn, "(3D: 100% solid)", st.blurX2, optY+6*rowH, w-pad, optY+6*rowH+segH, th.Muted.r, th.Muted.g, th.Muted.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000)
			}

			// Info de configuración activa en el pie (incluye escala de texto real)
			if st.footX2 > st.footX1+40 {
				footTxt := fmt.Sprintf("%s · %s · %s %d%%", formatTextScaleBadge(), th.Style, activeUIConfig.BackdropMode, activeUIConfig.OpacityPct)
				drawTextAt(hdc, st.fontBtn, footTxt, st.footX1, st.footY, st.footX2, h-uiPx32(10), th.Muted.r, th.Muted.g, th.Muted.b, gDTCenter|gDTVCenter|gDTSingleLine|0x00008000)
			}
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
		} else if id >= idSetScaleBase && int(id-idSetScaleBase) < len(settingsTextScaleVals) {
			isActive = activeUIConfig.TextScalePct == settingsTextScaleVals[id-idSetScaleBase]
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
		} else if id >= idSetCellBase && int(id-idSetCellBase) < len(settingsCellVals) {
			isActive = normalizeMapCellScalePct(activeUIConfig.MapCellScalePct) == settingsCellVals[id-idSetCellBase]
		} else if id >= idSetBgBase && int(id-idSetBgBase) < len(settingsBgVals) {
			curBg := activeUIConfig.Bg2D3DMode
			if curBg == "" {
				curBg = "workshop"
			}
			isActive = curBg == settingsBgVals[id-idSetBgBase]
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
			fillSolidRect(hdc, r.Left+4, r.Top+5, r.Left+8, r.Bottom-5, swatch.r, swatch.g, swatch.b)
			drawTextAt(hdc, st.fontBtn, txt, r.Left+13, r.Top, r.Right-4, r.Bottom, fgC.r, fgC.g, fgC.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000)
		} else {
			drawTextAt(hdc, st.fontBtn, txt, r.Left+4, r.Top, r.Right-4, r.Bottom, fgC.r, fgC.g, fgC.b, gDTCenter|gDTVCenter|gDTSingleLine|0x00008000)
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
			st.refrescarEnVivo(false)
			return 0
		case id >= idSetScaleBase && int(id-idSetScaleBase) < len(settingsTextScaleVals):
			activeUIConfig.TextScalePct = settingsTextScaleVals[id-idSetScaleBase]
			st.refrescarEnVivo(true)
			return 0
		case id >= idSetSurfBase && int(id-idSetSurfBase) < len(settingsSurfVals):
			activeUIConfig.SurfaceStyle = settingsSurfVals[id-idSetSurfBase]
			st.refrescarEnVivo(false)
			return 0
		case id >= idSetCornBase && int(id-idSetCornBase) < len(settingsCornVals):
			activeUIConfig.CornerMode = settingsCornVals[id-idSetCornBase]
			st.refrescarEnVivo(false)
			return 0
		case id >= idSetIconBase && int(id-idSetIconBase) < len(settingsIconVals):
			activeUIConfig.IconMode = settingsIconVals[id-idSetIconBase]
			st.refrescarEnVivo(false)
			return 0
		case id >= idSetBlurBase && int(id-idSetBlurBase) < len(settingsBlurVals):
			activeUIConfig.BackdropMode = settingsBlurVals[id-idSetBlurBase]
			if activeUIConfig.BackdropMode == "off" || activeUIConfig.BackdropMode == "mica" {
				activeUIConfig.OpacityPct = 100
			} else if activeUIConfig.OpacityPct >= 100 {
				activeUIConfig.OpacityPct = 94
			}
			st.refrescarEnVivo(false)
			return 0
		case id >= idSetOpacBase && int(id-idSetOpacBase) < len(settingsOpacVals):
			activeUIConfig.OpacityPct = settingsOpacVals[id-idSetOpacBase]
			if activeUIConfig.OpacityPct < 100 && activeUIConfig.BackdropMode == "mica" {
				activeUIConfig.BackdropMode = "acrylic"
			}
			st.refrescarEnVivo(false)
			return 0
		case id >= idSetCellBase && int(id-idSetCellBase) < len(settingsCellVals):
			activeUIConfig.MapCellScalePct = settingsCellVals[id-idSetCellBase]
			st.refrescarEnVivo(false)
			if st.app != nil && st.app.canvas != 0 {
				fnInvalidateRect.Call(uintptr(st.app.canvas), 0, 0)
			}
			return 0
		case id >= idSetBgBase && int(id-idSetBgBase) < len(settingsBgVals):
			mode := settingsBgVals[id-idSetBgBase]
			if mode == "custom" && st.app != nil {
				st.app.seleccionarImagenFondo2D3D()
				fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
				return 0
			}
			if st.app != nil {
				st.app.aplicarFondo2D3D(mode, "")
			} else {
				activeUIConfig.Bg2D3DMode = mode
				invalidateWorkshopBgCache()
				saveUIConfig()
			}
			st.refrescarEnVivo(false)
			return 0
		case id == idSetBtnReset:
			activeThemeID = "omarchy"
			activeUIConfig = uiConfig{
				ThemeID:         "omarchy",
				SurfaceStyle:    "auto",
				CornerMode:      "auto",
				IconMode:        "auto",
				BackdropMode:    "off",
				OpacityPct:      100,
				TextScalePct:    0,
				Bg2D3DMode:      "workshop",
				MapCellScalePct: 100,
			}
			if st.app != nil {
				st.app.hideWorkshopBg3D = false
			}
			invalidateWorkshopBgCache()
			st.refrescarEnVivo(true)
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
