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
	hwnd       syscall.Handle
	parent     syscall.Handle
	title      string
	heading    string
	body       string
	isWarning  bool
	yesNoCan      bool
	isConfirm     bool
	isPassword    bool
	yesLabel      string
	cancelLabel   string
	result     int
	password   string
	done       bool
	fontTitle  syscall.Handle
	fontBody   syscall.Handle
	btnYes     syscall.Handle
	btnNo      syscall.Handle
	btnCancel  syscall.Handle
	edtPass    syscall.Handle
	editBrush  syscall.Handle
	hoverBtnID uintptr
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

func ejecutarDialogoOscuro(parent syscall.Handle, title, heading, body string, isWarning, yesNoCancel, isPassword bool, yesLabel, cancelLabel string) (int, string) {
	registerDarkDialogClass()

	isConfirm := !yesNoCancel && !isPassword && strings.TrimSpace(yesLabel) != ""
	st := &darkDialogState{
		parent:      parent,
		title:       title,
		heading:     heading,
		body:        body,
		isWarning:   isWarning,
		yesNoCan:    yesNoCancel,
		isConfirm:   isConfirm,
		isPassword:  isPassword,
		yesLabel:    yesLabel,
		cancelLabel: cancelLabel,
		result:      dlgResCancel,
	}
	if !yesNoCancel && !isPassword && !isConfirm {
		st.result = dlgResYes
	}
	activeDarkDlg = st
	defer func() {
		if activeDarkDlg == st {
			activeDarkDlg = nil
		}
	}()

	hInst, _, _ := fnGetModuleHandleW.Call(0)
	style := uintptr(0x90C80000)   // WS_POPUP | WS_CAPTION | WS_SYSMENU | WS_VISIBLE
	exStyle := uintptr(0x00000100) // WS_EX_WINDOWEDGE (muestra icono Binols en barra de título)
	// Calcular altura cliente adaptada a la longitud del mensaje para no cortar cuerpos largos ni dejar huecos
	clientW, clientH := int32(504), int32(178)
	if isPassword {
		clientH = 200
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
			extra := int32(estLines-4) * 20
			if extra > 240 {
				extra = 240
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
	if isPassword {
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

	btnY := ch - 44
	btnH := int32(30)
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

	if yesNoCancel {
		txtYes := tr("btn_save_exit", "Guardar y salir")
		txtNo := tr("btn_discard_exit", "Salir sin guardar")
		txtCan := tr("btn_cancel", "Cancelar")
		// Calcular anchos dinámicos proporcionales a longitud para soportar los 10 idiomas sin recorte
		calcW := func(s string, minW int32) int32 {
			w := int32(len([]rune(s))*8 + 26)
			if w < minW {
				w = minW
			}
			if w > 180 {
				w = 180
			}
			return w
		}
		wYes := calcW(txtYes, 128)
		wNo := calcW(txtNo, 128)
		wCan := calcW(txtCan, 90)
		needCW := wYes + wNo + wCan + 48
		if needCW > cw {
			extra := needCW - cw
			dlgW += extra
			fnMoveWindow.Call(uintptr(st.hwnd), uintptr(px-extra/2), uintptr(py), uintptr(dlgW), uintptr(dlgH), 1)
			fnGetClientRect.Call(uintptr(st.hwnd), uintptr(unsafe.Pointer(&rc)))
			cw = rc.Right - rc.Left
		}
		xCan := cw - 16 - wCan
		xNo := xCan - 8 - wNo
		xYes := xNo - 8 - wYes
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
		fillSolidRect(hdc, 0, 0, w, h, th.Bg.r, th.Bg.g, th.Bg.b)
		fillSolidRect(hdc, 0, h-56, w, h, th.Panel.r, th.Panel.g, th.Panel.b)
		drawLine(hdc, 0, h-56, w, h-56, 1, th.Border.r, th.Border.g, th.Border.b)

		if st != nil {
			// Badge de icono (ámbar para advertencia, acento del tema para info)
			if st.isWarning {
				wC := th.Warning()
				drawEdgeGlowPill(hdc, 18, 20, 52, 54, 6, wC)
				wHi := lightenRGB(wC, 0.35)
				drawTextAt(hdc, st.fontTitle, "!", 18, 20, 52, 54, wHi.r, wHi.g, wHi.b, gDTCenter|gDTVCenter|gDTSingleLine)
			} else {
				drawEdgeGlowPill(hdc, 18, 20, 52, 54, 6, th.Accent)
				aHi := lightenRGB(th.Accent, 0.35)
				drawTextAt(hdc, st.fontTitle, "i", 18, 20, 52, 54, aHi.r, aHi.g, aHi.b, gDTCenter|gDTVCenter|gDTSingleLine)
			}
			// Título y cuerpo multilínea nítido (DT_WORDBREAK | DT_NOPREFIX)
			drawTextAt(hdc, st.fontTitle, st.heading, 66, 18, w-18, 42, th.Text.r, th.Text.g, th.Text.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00000800)
			drawTextAt(hdc, st.fontBody, st.body, 66, 46, w-18, h-64, th.Muted.r, th.Muted.g, th.Muted.b, gDTLeft|0x00000010|0x00000800)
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
			dn := th.Danger()
			topC = blendRGB(th.Surface, dn, 0.22)
			botC = blendRGB(th.Panel, dn, 0.12)
			bdC = blendRGB(th.Border, dn, 0.60)
			fgC = lightenRGB(dn, 0.65)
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
