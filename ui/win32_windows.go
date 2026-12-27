//go:build windows

package ui

import (
	"fmt"
	"image"
	"runtime"
	"syscall"
	"unsafe"
)

var (
	user32               = syscall.NewLazyDLL("user32.dll")
	gdi32                = syscall.NewLazyDLL("gdi32.dll")
	kernel32             = syscall.NewLazyDLL("kernel32.dll")
	procRegisterClassExW = user32.NewProc("RegisterClassExW")
	procCreateWindowExW  = user32.NewProc("CreateWindowExW")
	procDefWindowProcW   = user32.NewProc("DefWindowProcW")
	procDestroyWindow    = user32.NewProc("DestroyWindow")
	procDispatchMessageW = user32.NewProc("DispatchMessageW")
	procGetMessageW      = user32.NewProc("GetMessageW")
	procTranslateMessage = user32.NewProc("TranslateMessage")
	procIsDialogMessageW = user32.NewProc("IsDialogMessageW")
	procShowWindow       = user32.NewProc("ShowWindow")
	procUpdateWindow     = user32.NewProc("UpdateWindow")
	procPostQuitMessage  = user32.NewProc("PostQuitMessage")
	procBeginPaint       = user32.NewProc("BeginPaint")
	procEndPaint         = user32.NewProc("EndPaint")
	procSetTimer         = user32.NewProc("SetTimer")
	procSetFocus         = user32.NewProc("SetFocus")
	procSendMessageW     = user32.NewProc("SendMessageW")
	procInvalidateRect   = user32.NewProc("InvalidateRect")
	procLoadCursorW      = user32.NewProc("LoadCursorW")
	procStretchDIBits    = gdi32.NewProc("StretchDIBits")
	procCreateFontW      = gdi32.NewProc("CreateFontW")
	procCreateSolidBrush = gdi32.NewProc("CreateSolidBrush")
	procSetTextColor     = gdi32.NewProc("SetTextColor")
	procSetBkColor       = gdi32.NewProc("SetBkColor")
	procDeleteObject     = gdi32.NewProc("DeleteObject")
	procGetModuleHandleW = kernel32.NewProc("GetModuleHandleW")
)

const (
	wsOverlappedWindow = 0x00CF0000
	wsChild            = 0x40000000
	wsVisible          = 0x10000000
	wsTabStop          = 0x00010000
	wsBorder           = 0x00800000
	wsClipChildren     = 0x02000000
	esAutoHScroll      = 0x0080
	esReadOnly         = 0x0800
	bsPushButton       = 0x0000
	bsDefPushButton    = 0x0001
	swShowDefault      = 10
	wmDestroy          = 0x0002
	wmPaint            = 0x000F
	wmSetFont          = 0x0030
	wmKeyDown          = 0x0100
	wmCommand          = 0x0111
	wmTimer            = 0x0113
	wmCtlColorEdit     = 0x0133
	wmCtlColorBtn      = 0x0135
	wmCtlColorStatic   = 0x0138
	wmMouseMove        = 0x0200
	wmLButtonDown      = 0x0201
	wmLButtonUp        = 0x0202
	vkEscape           = 0x1B
	idcArrow           = 32512
	dibRGBColors       = 0
	srccopy            = 0x00CC0020
)

type wndClassExW struct {
	cbSize        uint32
	style         uint32
	lpfnWndProc   uintptr
	cbClsExtra    int32
	cbWndExtra    int32
	hInstance     syscall.Handle
	hIcon         syscall.Handle
	hCursor       syscall.Handle
	hbrBackground syscall.Handle
	lpszMenuName  *uint16
	lpszClassName *uint16
	hIconSm       syscall.Handle
}

type rectWin struct {
	Left, Top, Right, Bottom int32
}

type paintStruct struct {
	hdc         syscall.Handle
	fErase      int32
	rcPaint     rectWin
	fRestore    int32
	fIncUpdate  int32
	rgbReserved [32]byte
}

type msgWin struct {
	hwnd    syscall.Handle
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	pt      struct{ x, y int32 }
}

type bitmapInfoHeader struct {
	biSize          uint32
	biWidth         int32
	biHeight        int32
	biPlanes        uint16
	biBitCount      uint16
	biCompression   uint32
	biSizeImage     uint32
	biXPelsPerMeter int32
	biYPelsPerMeter int32
	biClrUsed       uint32
	biClrImportant  uint32
}

var (
	activeBGRA    []byte
	activeW       int
	activeH       int
	activeBaseImg *image.RGBA
	activeDialog  DialogSpec
	activeTheme   Theme
	menuState     MenuDropdownState
	brushInput    syscall.Handle
	brushChrome   syscall.Handle
	fontTahoma    syscall.Handle
)

func lparamXY(lParam uintptr) (int, int) {
	x := int(int16(uint16(lParam & 0xFFFF)))
	y := int(int16(uint16((lParam >> 16) & 0xFFFF)))
	return x, y
}

func colorref(r, g, b uint8) uintptr {
	return uintptr(uint32(r) | (uint32(g) << 8) | (uint32(b) << 16))
}

func rgbaToBGRA(img *image.RGBA) []byte {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	n := w * h * 4
	out := make([]byte, n)
	rgbaToBGRAInto(img, out)
	return out
}

func rgbaToBGRAInto(img *image.RGBA, out []byte) {
	pix := img.Pix
	for i := 0; i+3 < len(pix) && i+3 < len(out); i += 4 {
		out[i+0] = pix[i+2]
		out[i+1] = pix[i+1]
		out[i+2] = pix[i+0]
		out[i+3] = pix[i+3]
	}
}

func redrawMenuOverlay(hwnd syscall.Handle) {
	if activeBaseImg == nil {
		return
	}
	comp := RenderMenuOverlay(activeBaseImg, activeDialog, activeTheme, menuState)
	if len(activeBGRA) == len(comp.Pix) {
		rgbaToBGRAInto(comp, activeBGRA)
	} else {
		activeBGRA = rgbaToBGRA(comp)
	}
	procInvalidateRect.Call(uintptr(hwnd), 0, 0)
}

func wndProc(hwnd syscall.Handle, msg uint32, wParam, lParam uintptr) uintptr {
	switch msg {
	case wmPaint:
		var ps paintStruct
		hdc, _, _ := procBeginPaint.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&ps)))
		if len(activeBGRA) > 0 && activeW > 0 && activeH > 0 {
			bih := bitmapInfoHeader{
				biSize:     uint32(unsafe.Sizeof(bitmapInfoHeader{})),
				biWidth:    int32(activeW),
				biHeight:   -int32(activeH), // top-down DIB
				biPlanes:   1,
				biBitCount: 32,
			}
			procStretchDIBits.Call(
				hdc,
				0, 0, uintptr(activeW), uintptr(activeH),
				0, 0, uintptr(activeW), uintptr(activeH),
				uintptr(unsafe.Pointer(&activeBGRA[0])),
				uintptr(unsafe.Pointer(&bih)),
				dibRGBColors,
				srccopy,
			)
		}
		procEndPaint.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&ps)))
		return 0
	case wmCtlColorEdit:
		procSetTextColor.Call(wParam, colorref(0xEC, 0xEE, 0xF1))
		procSetBkColor.Call(wParam, colorref(0x10, 0x11, 0x14))
		return uintptr(brushInput)
	case wmCtlColorStatic, wmCtlColorBtn:
		procSetTextColor.Call(wParam, colorref(0xEC, 0xEE, 0xF1))
		procSetBkColor.Call(wParam, colorref(0x2D, 0x2D, 0x30))
		return uintptr(brushChrome)
	case wmMouseMove:
		x, y := lparamXY(lParam)
		if HandleMenuMouseMove(activeDialog, activeTheme, &menuState, x, y) {
			redrawMenuOverlay(hwnd)
		}
		return 0
	case wmLButtonDown:
		x, y := lparamXY(lParam)
		repaint, item := HandleMenuLButtonDown(activeDialog, activeTheme, &menuState, x, y)
		if repaint {
			redrawMenuOverlay(hwnd)
		}
		if item != nil && item.ID == 57665 { // Beenden / Salir
			procDestroyWindow.Call(uintptr(hwnd))
		}
		return 0
	case wmLButtonUp:
		return 0
	case wmCommand:
		// Boton Cerrar (Esc) o ID 2 (IDCANCEL): en ventana principal Esc no cierra la aplicacion (OP-031.2)
		if (wParam & 0xFFFF) == 2 {
			shouldClose, repaint := HandleEscapeKey(activeDialog, &menuState)
			if repaint {
				redrawMenuOverlay(hwnd)
			}
			if shouldClose {
				procDestroyWindow.Call(uintptr(hwnd))
			}
			return 0
		}
	case wmKeyDown:
		if wParam == vkEscape {
			shouldClose, repaint := HandleEscapeKey(activeDialog, &menuState)
			if repaint {
				redrawMenuOverlay(hwnd)
			}
			if shouldClose {
				procDestroyWindow.Call(uintptr(hwnd))
			}
			return 0
		}
	case wmTimer:
		procDestroyWindow.Call(uintptr(hwnd))
		return 0
	case wmDestroy:
		procPostQuitMessage.Call(0)
		return 0
	}
	r, _, _ := procDefWindowProcW.Call(uintptr(hwnd), uintptr(msg), wParam, lParam)
	return r
}

func createChild(parent, hInst syscall.Handle, cls, text string, style uint32, x, y, w, h int, id uintptr) syscall.Handle {
	clsPtr, _ := syscall.UTF16PtrFromString(cls)
	txtPtr, _ := syscall.UTF16PtrFromString(text)
	hw, _, _ := procCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(clsPtr)),
		uintptr(unsafe.Pointer(txtPtr)),
		uintptr(style),
		uintptr(x), uintptr(y), uintptr(w), uintptr(h),
		uintptr(parent), id, uintptr(hInst), 0,
	)
	if hw != 0 && fontTahoma != 0 {
		procSendMessageW.Call(hw, wmSetFont, uintptr(fontTahoma), 1)
	}
	return syscall.Handle(hw)
}

func populateNativeControls(parent, hInst syscall.Handle, d DialogSpec, th Theme) syscall.Handle {
	// La ventana principal real no lleva encima los controles de la vista
	// generica (campo "Comparar con:", etc.): es la ventana del WinOLS,
	// pintada enteramente desde la captura real.
	if d.ID == idVentanaPrincipal {
		return 0
	}
	var firstFocus syscall.Handle
	w := d.Width
	if w <= 0 {
		w = 1032
	}
	sideW := th.SidebarW
	if w >= 1500 {
		sideW = 290
	}

	// 1. Campo nativo "Comparar con:" + boton "Comparar" en barra de formato (y = TitleBarH + MenuBarH = 54)
	yFmt := th.TitleBarH + th.MenuBarH
	cmpX := 348
	cmpW := minInt(220, maxInt(110, w-520))
	hCmp := createChild(parent, hInst, "EDIT", "original.bin",
		wsChild|wsVisible|wsTabStop|wsBorder|esAutoHScroll, cmpX, yFmt+4, cmpW, 18, 1001)
	createChild(parent, hInst, "BUTTON", "Comparar",
		wsChild|wsVisible|wsTabStop|bsPushButton, cmpX+cmpW+6, yFmt+4, 68, 18, 1002)

	// 2. Controles nativos del cuerpo del dialogo (EDIT copiables + BUTTON con foco Tab)
	yBody := yFmt + 26 + th.ToolBarH
	cx := sideW + 16
	contentY := yBody + th.TabBarH + 56
	ctrlID := uintptr(1100)

	if d.Kind == KindForm && len(d.Fields) > 0 {
		fy := contentY
		for _, f := range d.Fields {
			val := f.Value
			if val == "" {
				val = f.Placeholder
			}
			he := createChild(parent, hInst, "EDIT", val,
				wsChild|wsVisible|wsTabStop|wsBorder|esAutoHScroll, cx+120, fy, minInt(260, w-sideW-160), 24, ctrlID)
			if firstFocus == 0 && he != 0 {
				firstFocus = he
			}
			ctrlID++
			fy += 32
		}
		bx := cx
		for idx, b := range d.Buttons {
			bw := textWidth(b.Label, 1) + 22
			st := uint32(wsChild | wsVisible | wsTabStop | bsPushButton)
			if b.Primary {
				st |= bsDefPushButton
			}
			hb := createChild(parent, hInst, "BUTTON", b.Label, st, bx, fy+4, bw, 26, ctrlID+uintptr(idx))
			if firstFocus == 0 && hb != 0 {
				firstFocus = hb
			}
			bx += bw + 10
		}
	} else {
		// Direccion / resumen copiable con Ctrl+C + botones nativos del dialogo
		initText := d.StatusText
		if d.Kind == KindHexdump {
			initText = "0x8000"
			he := createChild(parent, hInst, "EDIT", initText,
				wsChild|wsVisible|wsTabStop|wsBorder|esAutoHScroll, cx+76, contentY, 110, 24, ctrlID)
			firstFocus = he
			ctrlID++
			createChild(parent, hInst, "BUTTON", "<<", wsChild|wsVisible|wsTabStop|bsPushButton, cx+196, contentY-1, 34, 26, ctrlID)
			ctrlID++
			createChild(parent, hInst, "BUTTON", ">>", wsChild|wsVisible|wsTabStop|bsPushButton, cx+236, contentY-1, 34, 26, ctrlID)
			ctrlID++
		} else {
			he := createChild(parent, hInst, "EDIT", initText,
				wsChild|wsVisible|wsTabStop|wsBorder|esReadOnly|esAutoHScroll, cx, d.Height-th.StatusBarH-28, minInt(460, w-sideW-40), 22, ctrlID)
			if firstFocus == 0 {
				firstFocus = he
			}
			ctrlID++
			bx := cx
			by := d.Height - th.StatusBarH - 60
			for idx, b := range d.Buttons {
				bw := textWidth(b.Label, 1) + 22
				st := uint32(wsChild | wsVisible | wsTabStop | bsPushButton)
				if b.Primary {
					st |= bsDefPushButton
				}
				hb := createChild(parent, hInst, "BUTTON", b.Label, st, bx, by, bw, 26, ctrlID+uintptr(idx))
				if idx == 0 && hb != 0 {
					firstFocus = hb
				}
				bx += bw + 10
			}
		}
	}
	if firstFocus == 0 {
		firstFocus = hCmp
	}
	return firstFocus
}

// OpenClassicResourceDialog abre un dialogo Win32 fiel al RT_DIALOG embebido
// (DLU exactos convertidos para Tahoma 8, estilo 0x80C800C0, controles originales).
func OpenClassicResourceDialog(dialogID string, autoCloseMs int) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	rec, ok := RecursosOriginales[dialogID]
	if !ok {
		return OpenWindow(dialogID, autoCloseMs)
	}
	// Conversion DLU -> px medida sobre los 28 RT_DIALOG reales (0 px de error en 28/28)
	winW, winH := DialogWindowSizePx(rec)

	bCh, _, _ := procCreateSolidBrush.Call(colorref(0xF0, 0xF0, 0xF0))
	brushChrome = syscall.Handle(bCh)
	bIn, _, _ := procCreateSolidBrush.Call(colorref(0xFF, 0xFF, 0xFF))
	brushInput = syscall.Handle(bIn)
	activeBGRA = nil
	activeW, activeH = 0, 0
	defer func() {
		if brushInput != 0 {
			procDeleteObject.Call(uintptr(brushInput))
		}
		if brushChrome != 0 {
			procDeleteObject.Call(uintptr(brushChrome))
		}
		if fontTahoma != 0 {
			procDeleteObject.Call(uintptr(fontTahoma))
			fontTahoma = 0
		}
	}()

	face, _ := syscall.UTF16PtrFromString("Tahoma")
	hf, _, _ := procCreateFontW.Call(
		uintptr(^uint32(10)), 0, 0, 0, 400, 0, 0, 0, 1, 0, 0, 0, 0,
		uintptr(unsafe.Pointer(face)),
	)
	fontTahoma = syscall.Handle(hf)

	hInst, _, _ := procGetModuleHandleW.Call(0)
	className, _ := syscall.UTF16PtrFromString("BinolsClassicDlgClass")
	title := rec.TituloEN
	if title == "" {
		title = rec.TituloDE
	}
	titlePtr, _ := syscall.UTF16PtrFromString(title)

	hCursor, _, _ := procLoadCursorW.Call(0, idcArrow)
	wc := wndClassExW{
		cbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
		lpfnWndProc:   syscall.NewCallback(wndProc),
		hInstance:     syscall.Handle(hInst),
		hCursor:       syscall.Handle(hCursor),
		hbrBackground: brushChrome,
		lpszClassName: className,
	}
	procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	hwnd, _, errCreate := procCreateWindowExW.Call(
		uintptr(rec.ExEstilo),
		uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(titlePtr)),
		wsOverlappedWindow|wsClipChildren,
		100, 80, uintptr(winW), uintptr(winH),
		0, 0, hInst, 0,
	)
	if hwnd == 0 {
		return fmt.Errorf("CreateWindowExW clasico fallo: %v", errCreate)
	}

	var firstFocus syscall.Handle
	for _, c := range rec.Controles {
		if c.X < 0 || c.Y < 0 || c.CX <= 0 || c.CY <= 0 {
			continue
		}
		st := wsChild | wsVisible | (c.Style & 0x0001FFFF)
		if c.Clase == "Edit" || c.Clase == "Button" || c.Clase == "ComboBox" || c.Clase == "ListBox" {
			st |= wsTabStop
		}
		if c.Clase == "Edit" {
			st |= wsBorder | esAutoHScroll
		}
		px, py := DLUToPx(rec, c.X, c.Y)
		pw, ph := DLUToPx(rec, c.CX, c.CY)
		hc := createChild(syscall.Handle(hwnd), syscall.Handle(hInst),
			c.Clase, c.Texto, st, px, py, pw, ph, uintptr(c.ID))
		if firstFocus == 0 && hc != 0 && (c.Clase == "Edit" || c.Clase == "Button") {
			firstFocus = hc
		}
	}
	if autoCloseMs > 0 {
		procSetTimer.Call(hwnd, 1, uintptr(autoCloseMs), 0)
	}
	procShowWindow.Call(hwnd, swShowDefault)
	procUpdateWindow.Call(hwnd)
	if firstFocus != 0 {
		procSetFocus.Call(uintptr(firstFocus))
	}

	var m msgWin
	for {
		ret, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(ret) <= 0 {
			break
		}
		if dlg, _, _ := procIsDialogMessageW.Call(hwnd, uintptr(unsafe.Pointer(&m))); dlg != 0 {
			continue
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
	return nil
}

// OpenWindow abre una ventana nativa Win32 (Go puro, sin cgo) con controles hijos reales.
func OpenWindow(dialogID string, autoCloseMs int) error {
	return OpenWindowWithProject(dialogID, autoCloseMs, "", "")
}

// OpenWindowWithProject abre la ventana Win32 aplicando opcionalmente titulo/estado de un proyecto cargado.
func OpenWindowWithProject(dialogID string, autoCloseMs int, projectTitle, projectStatus string) error {
	// Critico en Go+Win32: fijar la goroutine al hilo del SO para que CreateWindowExW
	// y el bucle GetMessageW/DispatchMessageW corran siempre en el mismo OS thread (evita cuelgue "No responde").
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	d, ok := FindDialog(dialogID)
	if !ok {
		return fmt.Errorf("dialogo desconocido '%s'", dialogID)
	}
	if projectTitle != "" {
		d.Title = projectTitle
	}
	if projectStatus != "" {
		d.StatusText = projectStatus
	}
	if d.Kind == KindClassic587 {
		return OpenClassicResourceDialog(dialogID, autoCloseMs)
	}
	th := DefaultTheme()
	img := RenderDialog(d, th)
	if d.ID == idVentanaPrincipal {
		// La ventana principal pinta SOLO el area cliente: la caption y el
		// marco los dibuja el sistema, como en el WinOLS real. Si se pintara
		// la imagen completa, la barra de titulo saldria duplicada.
		img = renderVentanaPrincipal587Cliente(d, th)
	}
	activeBaseImg = img
	activeDialog = d
	activeTheme = th
	menuState = NewMenuDropdownState()
	activeW, activeH = img.Bounds().Dx(), img.Bounds().Dy()
	activeBGRA = rgbaToBGRA(img)

	bIn, _, _ := procCreateSolidBrush.Call(colorref(0x00, 0x00, 0x00))
	bCh, _, _ := procCreateSolidBrush.Call(colorref(0x2D, 0x2D, 0x30))
	brushInput = syscall.Handle(bIn)
	brushChrome = syscall.Handle(bCh)
	defer func() {
		if brushInput != 0 {
			procDeleteObject.Call(uintptr(brushInput))
		}
		if brushChrome != 0 {
			procDeleteObject.Call(uintptr(brushChrome))
		}
		if fontTahoma != 0 {
			procDeleteObject.Call(uintptr(fontTahoma))
			fontTahoma = 0
		}
	}()

	face, _ := syscall.UTF16PtrFromString("Tahoma")
	// Tahoma 8pt (-11 px a 96 DPI), tipografia medida en WinOLS 5.87 (MSG-0262)
	hf, _, _ := procCreateFontW.Call(
		uintptr(^uint32(10)), 0, 0, 0, 400, 0, 0, 0, 1, 0, 0, 0, 0,
		uintptr(unsafe.Pointer(face)),
	)
	fontTahoma = syscall.Handle(hf)

	hInst, _, _ := procGetModuleHandleW.Call(0)
	className, err := syscall.UTF16PtrFromString("BinolsWindowClass")
	if err != nil {
		return err
	}
	titlePtr, err := syscall.UTF16PtrFromString(d.Title)
	if err != nil {
		return err
	}
	hCursor, _, _ := procLoadCursorW.Call(0, idcArrow)
	wc := wndClassExW{
		cbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
		lpfnWndProc:   syscall.NewCallback(wndProc),
		hInstance:     syscall.Handle(hInst),
		hCursor:       syscall.Handle(hCursor),
		lpszClassName: className,
	}
	procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	hwnd, _, errCreate := procCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(titlePtr)),
		wsOverlappedWindow|wsClipChildren,
		80, 60, uintptr(activeW+16), uintptr(activeH+39),
		0, 0, hInst, 0,
	)
	if hwnd == 0 {
		return fmt.Errorf("CreateWindowExW fallo: %v", errCreate)
	}

	firstFocus := populateNativeControls(syscall.Handle(hwnd), syscall.Handle(hInst), d, th)
	if autoCloseMs > 0 {
		procSetTimer.Call(hwnd, 1, uintptr(autoCloseMs), 0)
	}
	procShowWindow.Call(hwnd, swShowDefault)
	procUpdateWindow.Call(hwnd)
	if firstFocus != 0 {
		procSetFocus.Call(uintptr(firstFocus))
	}

	var m msgWin
	for {
		ret, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(ret) <= 0 {
			break
		}
		// En la ventana principal, Escape se entrega directo a wndProc (no a IsDialogMessageW)
		// para que solo cierre el desplegable abierto y nunca cierre la aplicacion (OP-031.2).
		if m.message == wmKeyDown && m.wParam == vkEscape && (menuState.OpenIdx >= 0 || menuState.ActiveItem != nil || d.ID == idVentanaPrincipal) {
			procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
			procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
			continue
		}
		// IsDialogMessageW habilita Tab / Shift+Tab / Enter / Esc sobre los controles hijos nativos
		if dlg, _, _ := procIsDialogMessageW.Call(hwnd, uintptr(unsafe.Pointer(&m))); dlg != 0 {
			continue
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
	return nil
}
