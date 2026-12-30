//go:build windows

// Native dark-themed Win32 modal confirmation / info dialog matching the
// Binols 7.2.2 Precision Telemetry Dark aesthetic (replaces legacy white MessageBoxW).
// Pure Go standard library + Win32 syscall, zero external dependencies.
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package main

import (
	"strings"
	"sync"
	"syscall"
	"unsafe"
)

const (
	dlgResCancel = 0
	dlgResYes    = 1
	dlgResNo     = 2

	idDlgBtnYes    = 9101
	idDlgBtnNo     = 9102
	idDlgBtnCancel = 9103
	idDlgEdtPass   = 9104
)

type darkDialogState struct {
	hwnd         syscall.Handle
	parent       syscall.Handle
	title        string
	heading      string
	body         string
	isWarning    bool
	yesNoCan     bool
	isConfirm    bool
	isPassword   bool
	isTextInput  bool
	noIsNeutral  bool
	defaultInput string
	yesLabel     string
	noLabel      string
	cancelLabel  string
	result       int
	password     string
	done         bool
	fontTitle    syscall.Handle
	fontBody     syscall.Handle
	btnYes       syscall.Handle
	btnNo        syscall.Handle
	btnCancel    syscall.Handle
	edtPass      syscall.Handle
	editBrush    syscall.Handle
	hoverBtnID   uintptr
}

var (
	darkDlgRegOnce sync.Once
	activeDarkDlg  *darkDialogState
	fnEnableWindow = u32.NewProc("EnableWindow")
)

func registerDarkDialogClass() {
	darkDlgRegOnce.Do(func() {
		clsName := utf16Ptr("BinolsDarkDialogClass")
		hInst, _, _ := fnGetModuleHandleW.Call(0)
		hCur, _, _ := fnLoadCursorW.Call(0, 32512)
		hIconBig, hIconSm := crearIconosPikachu()
		wc := gWndClassExW{
			cbSize:        uint32(unsafe.Sizeof(gWndClassExW{})),
			style:         0x0003, // CS_HREDRAW | CS_VREDRAW
			lpfnWndProc:   syscall.NewCallback(darkDialogWndProc),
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

// mostrarDialogoOscuro abre un diálogo modal nativo oscuro (sin MessageBoxW blanco).
// Si yesNoCancel es true devuelve dlgResYes / dlgResNo / dlgResCancel; si false devuelve dlgResYes.
func mostrarDialogoOscuro(parent syscall.Handle, title, heading, body string, isWarning, yesNoCancel bool) int {
	res, _ := ejecutarDialogoOscuro(parent, title, heading, body, isWarning, yesNoCancel, false, "", "")
	return res
}

// mostrarConfirmacionOscura abre un diálogo modal oscuro de 2 botones (Confirmar / Cancelar)
// con etiquetas personalizadas (ej. "Aplicar" / "Cancelar"), devolviendo dlgResYes o dlgResCancel.
func mostrarConfirmacionOscura(parent syscall.Handle, title, heading, body, yesLabel, cancelLabel string, isWarning bool) int {
	res, _ := ejecutarDialogoOscuro(parent, title, heading, body, isWarning, false, false, yesLabel, cancelLabel)
	return res
}

// mostrarDialogoClaveOscuro abre un diálogo modal nativo oscuro con campo de contraseña (ES_PASSWORD).
// Devuelve (clave, true) si el usuario confirma con Aceptar/Enter, o ("", false) si cancela.
func mostrarDialogoClaveOscuro(parent syscall.Handle, title, heading, body string) (string, bool) {
	res, pass := ejecutarDialogoOscuro(parent, title, heading, body, false, false, true, "", "")
	if res != dlgResYes {
		return "", false
	}
	return pass, true
}

// mostrarDialogoExportVersionOscuro abre un diálogo modal oscuro con campo de texto para nombre de versión
// y 3 botones (Save Version & Export / Export Only / Cancel). Devuelve (dlgResYes|dlgResNo|dlgResCancel, texto).
func mostrarDialogoExportVersionOscuro(parent syscall.Handle, title, heading, body, defaultName, btnSaveVer, btnExportOnly, btnCancel string) (int, string) {
	return ejecutarDialogoOscuroExt(parent, title, heading, body, false, true, false, true, true, defaultName, btnSaveVer, btnExportOnly, btnCancel)
}

func ejecutarDialogoOscuro(parent syscall.Handle, title, heading, body string, isWarning, yesNoCancel, isPassword bool, yesLabel, cancelLabel string) (int, string) {
	return ejecutarDialogoOscuroExt(parent, title, heading, body, isWarning, yesNoCancel, isPassword, false, false, "", yesLabel, "", cancelLabel)
}

func ejecutarDialogoOscuroExt(parent syscall.Handle, title, heading, body string, isWarning, yesNoCancel, isPassword, isTextInput, noIsNeutral bool, defaultInput, yesLabel, noLabel, cancelLabel string) (int, string) {
	registerDarkDialogClass()

	isConfirm := !yesNoCancel && !isPassword && !isTextInput && strings.TrimSpace(yesLabel) != ""
	st := &darkDialogState{
		parent:       parent,
		title:        title,
		heading:      heading,
		body:         body,
		isWarning:    isWarning,
		yesNoCan:     yesNoCancel,
		isConfirm:    isConfirm,
		isPassword:   isPassword,
		isTextInput:  isTextInput,
		noIsNeutral:  noIsNeutral,
		defaultInput: defaultInput,
		yesLabel:     yesLabel,
		noLabel:      noLabel,
		cancelLabel:  cancelLabel,
		result:       dlgResCancel,
	}
	if !yesNoCancel && !isPassword && !isTextInput && !isConfirm {
		st.result = dlgResYes
	}
	activeDarkDlg = st
	defer func() {
		if activeDarkDlg == st {
			activeDarkDlg = nil
		}
	}()

	hInst, _, _ := fnGetModuleHandleW.Call(0)
	style := uintptr(0x80C80000)   // WS_POPUP | WS_CAPTION | WS_SYSMENU (mostrar tras crear hijos)
	exStyle := uintptr(0x00000100) // WS_EX_WINDOWEDGE (muestra icono Binols en barra de título)
	// Calcular altura cliente adaptada a la longitud del mensaje para no cortar cuerpos largos ni dejar huecos
	clientW, clientH := uiPx32(520), uiPx32(182)
	if isTextInput {
		clientW, clientH = uiPx32(560), uiPx32(236)
	} else if isPassword {
		clientH = uiPx32(204)
	} else {
		estLines := 0
		for _, ln := range strings.Split(body, "\n") {
			rlen := len([]rune(strings.TrimSpace(ln)))
			if rlen == 0 {
				estLines++
			} else {
				estLines += (rlen + 54) / 55
			}
		}
		if estLines > 4 {
			extra := int32(estLines-4) * uiPx32(20)
			if extra > uiPx32(240) {
				extra = uiPx32(240)
			}
			clientH += extra
		}
	}
	dlgW, dlgH := ajustarTamanoVentanaCliente(clientW, clientH, uint32(style), uint32(exStyle))
	px, py := centrarVentanaSobrePadre(parent, dlgW, dlgH)
	h, _, _ := fnCreateWindowExW.Call(
		exStyle,
		uintptr(unsafe.Pointer(utf16Ptr("BinolsDarkDialogClass"))),
		uintptr(unsafe.Pointer(utf16Ptr(title))),
		style,
		uintptr(px), uintptr(py), uintptr(dlgW), uintptr(dlgH),
		uintptr(parent), 0, hInst, 0,
	)
	if h == 0 {
		return dlgResCancel, ""
	}
	st.hwnd = syscall.Handle(h)
	activarBarraTituloOscura(st.hwnd)
	hBigD, hSmD := crearIconosPikachu()
	aplicarIconoVentanaPikachu(st.hwnd, hBigD, hSmD)

	st.fontTitle = crearFuenteUI(16, 700)
	st.fontBody = crearFuenteUI(14, 400)
	if isPassword || isTextInput {
		th := currentTheme()
		br, _, _ := fnCreateSolidBrush.Call(gRGB(th.Surface.r, th.Surface.g, th.Surface.b))
		st.editBrush = syscall.Handle(br)
	}
	defer func() {
		if st.fontTitle != 0 {
			fnDeleteObject.Call(uintptr(st.fontTitle))
		}
		if st.fontBody != 0 {
			fnDeleteObject.Call(uintptr(st.fontBody))
		}
		if st.editBrush != 0 {
			fnDeleteObject.Call(uintptr(st.editBrush))
		}
	}()

	var rc gRect
	fnGetClientRect.Call(uintptr(st.hwnd), uintptr(unsafe.Pointer(&rc)))
	cw := rc.Right - rc.Left
	ch := rc.Bottom - rc.Top

	btnY := ch - uiPx32(44)
	btnH := uiPx32(30)
	mkBtn := func(txt string, id uintptr, x, w int32) syscall.Handle {
		bh, _, _ := fnCreateWindowExW.Call(
			0,
			uintptr(unsafe.Pointer(utf16Ptr("BUTTON"))),
			uintptr(unsafe.Pointer(utf16Ptr(txt))),
			gWSChild|gWSVisible|gWSTabStop|gBSOwnerDraw,
			uintptr(x), uintptr(btnY), uintptr(w), uintptr(btnH),
			uintptr(st.hwnd), id, hInst, 0,
		)
		if bh != 0 && st.fontBody != 0 {
			fnSendMessageW.Call(bh, gWMSetFont, uintptr(st.fontBody), 1)
		}
		return syscall.Handle(bh)
	}
	measureBtnW := func(s string, minW int32) int32 {
		w := int32(len([]rune(s))*8 + 28)
		if hdcD, _, _ := fnMenuGetDC.Call(uintptr(st.hwnd)); hdcD != 0 {
			tw := medirAnchoTextoPx(syscall.Handle(hdcD), st.fontBody, s) + uiPx32(28)
			fnMenuReleaseDC.Call(uintptr(st.hwnd), hdcD)
			if tw > w {
				w = tw
			}
		}
		if w < minW {
			w = minW
		}
		return w
	}

	if yesNoCancel {
		txtYes := st.yesLabel
		if strings.TrimSpace(txtYes) == "" {
			txtYes = tr("btn_save_exit", "Guardar y salir")
		}
		txtNo := st.noLabel
		if strings.TrimSpace(txtNo) == "" {
			txtNo = tr("btn_discard_exit", "Salir sin guardar")
		}
		txtCan := st.cancelLabel
		if strings.TrimSpace(txtCan) == "" {
			txtCan = tr("btn_cancel", "Cancelar")
		}
		wYes := measureBtnW(txtYes, uiPx32(128))
		wNo := measureBtnW(txtNo, uiPx32(118))
		wCan := measureBtnW(txtCan, uiPx32(92))
		gap := uiPx32(8)
		padR := uiPx32(16)
		needCW := wYes + wNo + wCan + 2*gap + 2*padR + uiPx32(16)
		if hdcH, _, _ := fnMenuGetDC.Call(uintptr(st.hwnd)); hdcH != 0 {
			headNeed := medirAnchoTextoPx(syscall.Handle(hdcH), st.fontTitle, st.heading) + uiPx32(96)
			fnMenuReleaseDC.Call(uintptr(st.hwnd), hdcH)
			if headNeed > needCW {
				needCW = headNeed
			}
		}
		if needCW > cw {
			extra := needCW - cw
			dlgW += extra
			fnMoveWindow.Call(uintptr(st.hwnd), uintptr(px-extra/2), uintptr(py), uintptr(dlgW), uintptr(dlgH), 1)
			fnGetClientRect.Call(uintptr(st.hwnd), uintptr(unsafe.Pointer(&rc)))
			cw = rc.Right - rc.Left
		}
		if isTextInput {
			eh, _, _ := fnCreateWindowExW.Call(
				0x00000200, // WS_EX_CLIENTEDGE
				uintptr(unsafe.Pointer(utf16Ptr("EDIT"))),
				uintptr(unsafe.Pointer(utf16Ptr(st.defaultInput))),
				gWSChild|gWSVisible|gWSTabStop|0x0080, // ES_AUTOHSCROLL
				uintptr(uiPx32(66)), uintptr(ch-uiPx32(100)), uintptr(cw-uiPx32(84)), uintptr(uiPx32(28)),
				uintptr(st.hwnd), idDlgEdtPass, hInst, 0,
			)
			st.edtPass = syscall.Handle(eh)
			if eh != 0 && st.fontBody != 0 {
				fnSendMessageW.Call(eh, gWMSetFont, uintptr(st.fontBody), 1)
				fnSendMessageW.Call(eh, gEMSetSel, 0, ^uintptr(0))
			}
		}
		xCan := cw - padR - wCan
		xNo := xCan - gap - wNo
		xYes := xNo - gap - wYes
		st.btnYes = mkBtn(txtYes, idDlgBtnYes, xYes, wYes)
		st.btnNo = mkBtn(txtNo, idDlgBtnNo, xNo, wNo)
		st.btnCancel = mkBtn(txtCan, idDlgBtnCancel, xCan, wCan)
	} else if isPassword {
		eh, _, _ := fnCreateWindowExW.Call(
			0x00000200, // WS_EX_CLIENTEDGE
			uintptr(unsafe.Pointer(utf16Ptr("EDIT"))),
			uintptr(unsafe.Pointer(utf16Ptr(""))),
			gWSChild|gWSVisible|gWSTabStop|0x0080|0x0020, // ES_AUTOHSCROLL | ES_PASSWORD
			uintptr(66), uintptr(ch-98), uintptr(cw-84), uintptr(28),
			uintptr(st.hwnd), idDlgEdtPass, hInst, 0,
		)
		st.edtPass = syscall.Handle(eh)
		if eh != 0 && st.fontBody != 0 {
			fnSendMessageW.Call(eh, gWMSetFont, uintptr(st.fontBody), 1)
		}
		wOk := int32(106)
		wCan := int32(106)
		xCan := cw - 16 - wCan
		xOk := xCan - 8 - wOk
		st.btnYes = mkBtn(tr("btn_ok", "Aceptar"), idDlgBtnYes, xOk, wOk)
		st.btnCancel = mkBtn(tr("btn_cancel", "Cancelar"), idDlgBtnCancel, xCan, wCan)
	} else if st.isConfirm {
		txtYes := st.yesLabel
		txtCan := st.cancelLabel
		if strings.TrimSpace(txtCan) == "" {
			txtCan = tr("btn_cancel", "Cancelar")
		}
		calcW := func(s string, minW int32) int32 {
			w := int32(len([]rune(s))*8 + 28)
			if w < minW {
				w = minW
			}
			if w > 180 {
				w = 180
			}
			return w
		}
		wYes := calcW(txtYes, 114)
		wCan := calcW(txtCan, 106)
		xCan := cw - 16 - wCan
		xYes := xCan - 8 - wYes
		st.btnYes = mkBtn(txtYes, idDlgBtnYes, xYes, wYes)
		st.btnCancel = mkBtn(txtCan, idDlgBtnCancel, xCan, wCan)
	} else {
		wOk := int32(106)
		st.btnYes = mkBtn(tr("btn_ok", "Aceptar"), idDlgBtnYes, cw-16-wOk, wOk)
	}

	if parent != 0 {
		fnEnableWindow.Call(uintptr(parent), 0)
	}
	fnShowWindow.Call(uintptr(st.hwnd), gSWShow)
	fnUpdateWindow.Call(uintptr(st.hwnd))
	if st.edtPass != 0 {
		fnSetFocus.Call(uintptr(st.edtPass))
	} else {
		fnSetFocus.Call(uintptr(st.hwnd))
	}

	var msg gMsg
	for !st.done {
		ret, _, _ := fnGetMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(ret) <= 0 {
			break
		}
		if msg.message == gWMKeyDown {
			if msg.wParam == 0x1B { // VK_ESCAPE
				st.result = dlgResCancel
				st.done = true
				break
			}
			if msg.wParam == 0x0D { // VK_RETURN
				st.result = dlgResYes
				st.done = true
				break
			}
		}
		fnTranslateMessage.Call(uintptr(unsafe.Pointer(&msg)))
		fnDispatchMessageW.Call(uintptr(unsafe.Pointer(&msg)))
	}

	if st.edtPass != 0 && st.result == dlgResYes {
		st.password = getCtrlText(st.edtPass)
	}
	if parent != 0 {
		fnEnableWindow.Call(uintptr(parent), 1)
	}
	fnDestroyWindow.Call(uintptr(st.hwnd))
	if parent != 0 {
		fnSetFocus.Call(uintptr(parent))
	}
	return st.result, st.password
}

func darkDialogWndProc(hwnd syscall.Handle, msg uint32, wParam, lParam uintptr) uintptr {
	st := activeDarkDlg
	switch msg {
	case gWMPaint:
		var ps gPaintStruct
		hdcRaw, _, _ := fnBeginPaint.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&ps)))
		hdc := syscall.Handle(hdcRaw)
		var rc gRect
		fnGetClientRect.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&rc)))
		w, h := rc.Right-rc.Left, rc.Bottom-rc.Top

		th := currentTheme()
		// Fondo del tema activo + zona de botones inferior diferenciada
		footH := uiPx32(56)
		fillSolidRect(hdc, 0, 0, w, h, th.Bg.r, th.Bg.g, th.Bg.b)
		fillSolidRect(hdc, 0, h-footH, w, h, th.Panel.r, th.Panel.g, th.Panel.b)
		drawLine(hdc, 0, h-footH, w, h-footH, 1, th.Border.r, th.Border.g, th.Border.b)

		if st != nil {
			// Badge de icono (ámbar para advertencia, acento del tema para info)
			icL, icT, icR, icB := uiPx32(18), uiPx32(20), uiPx32(52), uiPx32(54)
			if st.isWarning {
				wC := th.Warning()
				drawEdgeGlowPill(hdc, icL, icT, icR, icB, 6, wC)
				wHi := lightenRGB(wC, 0.35)
				drawTextAt(hdc, st.fontTitle, "!", icL, icT, icR, icB, wHi.r, wHi.g, wHi.b, gDTCenter|gDTVCenter|gDTSingleLine)
			} else {
				drawEdgeGlowPill(hdc, icL, icT, icR, icB, 6, th.Accent)
				aHi := lightenRGB(th.Accent, 0.35)
				drawTextAt(hdc, st.fontTitle, "i", icL, icT, icR, icB, aHi.r, aHi.g, aHi.b, gDTCenter|gDTVCenter|gDTSingleLine)
			}
			// Título y cuerpo multilínea nítido (DT_WORDBREAK | DT_NOPREFIX)
			bodyBot := h - footH - uiPx32(8)
			if st.isPassword || st.isTextInput {
				bodyBot = h - uiPx32(106)
			}
			drawTextAt(hdc, st.fontTitle, st.heading, uiPx32(66), uiPx32(18), w-uiPx32(18), uiPx32(44), th.Text.r, th.Text.g, th.Text.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00000800)
			drawTextAt(hdc, st.fontBody, st.body, uiPx32(66), uiPx32(48), w-uiPx32(18), bodyBot, th.Muted.r, th.Muted.g, th.Muted.b, gDTLeft|0x00000010|0x00000800)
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
		pressed := (dis.itemState & gODSSelected) != 0
		th := currentTheme()

		var topC, botC, bdC, fgC rgbColor
		switch dis.ctlID {
		case idDlgBtnYes:
			acc := th.Accent
			if st.yesNoCan {
				acc = th.Success()
			}
			topC = blendRGB(th.Surface, acc, 0.25)
			botC = blendRGB(th.Panel, acc, 0.14)
			bdC = blendRGB(th.Border, acc, 0.65)
			fgC = lightenRGB(acc, 0.65)
		case idDlgBtnNo:
			if st.noIsNeutral {
				topC = th.Surface
				botC = th.Panel
				bdC = blendRGB(th.Border, th.Accent, 0.28)
				fgC = th.Text
			} else {
				dn := th.Danger()
				topC = blendRGB(th.Surface, dn, 0.22)
				botC = blendRGB(th.Panel, dn, 0.12)
				bdC = blendRGB(th.Border, dn, 0.60)
				fgC = lightenRGB(dn, 0.65)
			}
		default:
			topC = th.Surface
			botC = th.Panel
			bdC = th.Border
			fgC = th.Text
		}
		if pressed {
			topC = darkenRGB(topC, 0.20)
			botC = topC
		} else if th.Style == "matte" {
			botC = topC
		}
		fillSolidRect(hdc, r.Left, r.Top, r.Right, r.Bottom, th.Panel.r, th.Panel.g, th.Panel.b)
		drawGlassSurface(hdc, r.Left, r.Top, r.Right, r.Bottom, th.Radius, topC, botC, bdC, lightenRGB(bdC, 0.18), th.Style == "glass")
		txt := getCtrlText(dis.hwndItem)
		drawTextAt(hdc, st.fontBody, txt, r.Left+4, r.Top, r.Right-4, r.Bottom, fgC.r, fgC.g, fgC.b, gDTCenter|gDTVCenter|gDTSingleLine|0x00000800)
		return 1

	case gWMCtlColorEdit:
		if st != nil && st.editBrush != 0 {
			th := currentTheme()
			fnSetTextColor.Call(wParam, gRGB(th.Text.r, th.Text.g, th.Text.b))
			fnSetBkColor.Call(wParam, gRGB(th.Surface.r, th.Surface.g, th.Surface.b))
			return uintptr(st.editBrush)
		}

	case gWMCommand:
		if st != nil {
			switch wParam & 0xFFFF {
			case idDlgBtnYes:
				st.result = dlgResYes
				st.done = true
				return 0
			case idDlgBtnNo:
				st.result = dlgResNo
				st.done = true
				return 0
			case idDlgBtnCancel:
				st.result = dlgResCancel
				st.done = true
				return 0
			}
		}

	case gWMClose:
		if st != nil {
			st.result = dlgResCancel
			st.done = true
		}
		return 0
	}
	ret, _, _ := fnDefWindowProcW.Call(uintptr(hwnd), uintptr(msg), wParam, lParam)
	return ret
}
