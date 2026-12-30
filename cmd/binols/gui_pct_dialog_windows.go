//go:build windows

// Quick Custom Percentage Dialog ('%' / Shift+5 shortcut — K21),
// Original View Preview Toggle ('O' / View Orig button — K8),
// Axis Swap helper (Ctrl+T — K15), and 2D Wave from Hexdump sync (K19).
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package main

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"unsafe"
)

const (
	idMenuToggleOrigView = 1703
	idMenuCustomPct      = 1704
	idMenuSwapAxes       = 1705

	idPctEdtVal   = 9510
	idPctBtnApply = 9511
	idPctBtnClose = 9512
	idPctPreBase  = 9520 // 9520..9525 (-10%, -5%, -2%, +2%, +5%, +10%)
)

var customPctPresets = [6]float64{-10, -5, -2, 2, 5, 10}

type customPctDlgState struct {
	parent    *guiAppState
	hwnd      syscall.Handle
	lblHint   syscall.Handle
	edtPct    syscall.Handle
	btnPre    [6]syscall.Handle
	btnApply  syscall.Handle
	btnClose  syscall.Handle
	fontUI    syscall.Handle
	fontMono  syscall.Handle
	editBrush syscall.Handle
}

var (
	customPctOnce   sync.Once
	activeCustomPct *customPctDlgState
)

func (g *guiAppState) toggleVistaOriginalPreview() {
	if g == nil || g.img == nil {
		return
	}
	g.viewOrigPreview = !g.viewOrigPreview
	g.sincronizarBarraContextoInline()
	g.sincronizarValorCeldaSeleccionada()
	if g.canvas != 0 {
		fnInvalidateRect.Call(uintptr(g.canvas), 0, 0)
	}
	g.notificarVistasFlotantes()
	if g.viewOrigPreview {
		g.actualizarTituloYEstado(tr("st_orig_view_on", "Vista Original: ON (previsualizando referencia sin modificar bytes — pulsa O para volver)"))
	} else {
		g.actualizarTituloYEstado(tr("st_orig_view_off", "Vista Original: OFF (mostrando binario modificado)"))
	}
}

func (g *guiAppState) alternarTransponerEjesMapa() {
	if g == nil || g.ecu == nil || g.img == nil {
		return
	}
	g.viewTranspose = !g.viewTranspose
	if g.selCharIdx >= 0 && g.selCharIdx < len(g.ecu.Caracteristicas) {
		g.ecu.Caracteristicas[g.selCharIdx].Transposed = g.viewTranspose
	}
	g.selRow, g.selCol = g.selCol, g.selRow
	g.selRowStart, g.selColStart = g.selRow, g.selCol
	g.sincronizarValorCeldaSeleccionada()
	if g.canvas != 0 {
		fnInvalidateRect.Call(uintptr(g.canvas), 0, 0)
	}
	g.notificarVistasFlotantes()
	if g.viewTranspose {
		g.actualizarTituloYEstado(tr("st_transpose_on", "Orientación transpuesta: ON (guardada en mapa)"))
	} else {
		g.actualizarTituloYEstado(tr("st_transpose_off", "Orientación transpuesta: OFF (guardada en mapa)"))
	}
}

func (g *guiAppState) abrirVista2DBinDesdeHex() {
	if g == nil || g.img == nil {
		return
	}
	base := g.hexOriginAddr()
	top := g.hexTopAddr()
	if g.hexSelValid && g.hexSelEnd >= base {
		top = g.hexSelEnd
	}
	if top >= base {
		g.bin2DOff = top - base
	}
	g.viewBin2D = true
	g.seleccionarTab(1)
	if g.btnBin2D != 0 {
		fnInvalidateRect.Call(uintptr(g.btnBin2D), 0, 1)
	}
	if g.canvas != 0 {
		fnInvalidateRect.Call(uintptr(g.canvas), 0, 0)
	}
	g.actualizarTituloYEstado(fmt.Sprintf(tr("st_bin2d_sync", "Vista 2D Bin completa @ 0x%06X (rueda: desplazar, Ctrl+rueda: zoom, arrastrar+K: crear mapa)"), base+g.bin2DOff))
}

func registerCustomPctClass() {
	customPctOnce.Do(func() {
		clsName := utf16Ptr("BinolsCustomPctDlgClass")
		hInst, _, _ := fnGetModuleHandleW.Call(0)
		hCur, _, _ := fnLoadCursorW.Call(0, 32512)
		hIconBig, hIconSm := crearIconosPikachu()
		wc := gWndClassExW{
			cbSize:        uint32(unsafe.Sizeof(gWndClassExW{})),
			style:         0x0003,
			lpfnWndProc:   syscall.NewCallback(customPctWndProc),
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

func (g *guiAppState) abrirDialogoCambioPorcentual() {
	if g == nil || g.img == nil {
		return
	}
	if activeCustomPct != nil && activeCustomPct.hwnd != 0 {
		fnShowWindow.Call(uintptr(activeCustomPct.hwnd), 9)
		fnSetFocus.Call(uintptr(activeCustomPct.edtPct))
		return
	}
	registerCustomPctClass()

	st := &customPctDlgState{parent: g}
	activeCustomPct = st

	hInst, _, _ := fnGetModuleHandleW.Call(0)
	style := uintptr(0x00C80000 | gWSClipChildren) // WS_CAPTION | WS_SYSMENU | WS_CLIPCHILDREN
	exStyle := uintptr(0x00000100)
	cw, ch := uiPx32(526), uiPx32(174)
	dlgW, dlgH := ajustarTamanoVentanaCliente(cw, ch, uint32(style), uint32(exStyle))
	px, py := centrarVentanaSobrePadre(g.hwnd, dlgW, dlgH)

	h, _, _ := fnCreateWindowExW.Call(
		exStyle,
		uintptr(unsafe.Pointer(utf16Ptr("BinolsCustomPctDlgClass"))),
		uintptr(unsafe.Pointer(utf16Ptr(tr("pct_dlg_title", "Cambio porcentual personalizado (%)")))),
		style,
		uintptr(px), uintptr(py), uintptr(dlgW), uintptr(dlgH),
		uintptr(g.hwnd), 0, hInst, 0,
	)
	if h == 0 {
		activeCustomPct = nil
		return
	}
	st.hwnd = syscall.Handle(h)
	activarBarraTituloOscura(st.hwnd)
	hBig, hSm := crearIconosPikachu()
	aplicarIconoVentanaPikachu(st.hwnd, hBig, hSm)

	st.fontUI = crearFuenteUI(13, 400)
	st.fontMono = crearFuenteMono(14, 700)
	th := currentTheme()
	edBg := darkenRGB(th.Bg, 0.12)
	br, _, _ := fnCreateSolidBrush.Call(gRGB(edBg.r, edBg.g, edBg.b))
	st.editBrush = syscall.Handle(br)

	initPct := g.lastCustomPct
	if initPct == 0 {
		initPct = 5.0
	}
	initTxt := fmt.Sprintf("%+g", initPct)

	pad := uiPx32(14)
	lh, _, _ := fnCreateWindowExW.Call(0, uintptr(unsafe.Pointer(utf16Ptr("STATIC"))),
		uintptr(unsafe.Pointer(utf16Ptr(tr("pct_dlg_hint", "Porcentaje a aplicar sobre toda la selección (ej. +5, -3.5):")))),
		uintptr(gWSChild|gWSVisible|gSSLeft|0x0080),
		uintptr(pad), uintptr(uiPx32(12)), uintptr(cw-2*pad), uintptr(uiPx32(22)), uintptr(st.hwnd), 0, hInst, 0)
	st.lblHint = syscall.Handle(lh)
	fnSendMessageW.Call(lh, gWMSetFont, uintptr(st.fontUI), 1)

	eh, _, _ := fnCreateWindowExW.Call(0, uintptr(unsafe.Pointer(utf16Ptr("EDIT"))),
		uintptr(unsafe.Pointer(utf16Ptr(initTxt))),
		uintptr(gWSChild|gWSVisible|gWSTabStop|gWSBorder|gESAutoHScroll),
		uintptr(pad), uintptr(uiPx32(40)), uintptr(cw-2*pad), uintptr(uiPx32(28)), uintptr(st.hwnd), idPctEdtVal, hInst, 0)
	st.edtPct = syscall.Handle(eh)
	fnSendMessageW.Call(eh, gWMSetFont, uintptr(st.fontMono), 1)

	mkBtn := func(txt string, x, y, w, bh int32, id uintptr) syscall.Handle {
		b, _, _ := fnCreateWindowExW.Call(0, uintptr(unsafe.Pointer(utf16Ptr("BUTTON"))),
			uintptr(unsafe.Pointer(utf16Ptr(txt))),
			uintptr(gWSChild|gWSVisible|gWSTabStop|gBSOwnerDraw),
			uintptr(x), uintptr(y), uintptr(w), uintptr(bh), uintptr(st.hwnd), id, hInst, 0)
		fnSendMessageW.Call(b, gWMSetFont, uintptr(st.fontUI), 1)
		return syscall.Handle(b)
	}
	gap := uiPx32(5)
	pw := (cw - 2*pad - 5*gap) / 6
	pyRow := uiPx32(78)
	for i, v := range customPctPresets {
		st.btnPre[i] = mkBtn(fmt.Sprintf("%+.0f%%", v), pad+int32(i)*(pw+gap), pyRow, pw, uiPx32(28), uintptr(idPctPreBase+i))
	}

	footY := uiPx32(124)
	btnW := uiPx32(108)
	st.btnApply = mkBtn(tr("apply", "Aplicar"), cw-pad-2*btnW-uiPx32(8), footY, btnW, uiPx32(30), idPctBtnApply)
	st.btnClose = mkBtn(tr("btn_close", "Cerrar"), cw-pad-btnW, footY, btnW, uiPx32(30), idPctBtnClose)

	fnShowWindow.Call(uintptr(st.hwnd), gSWShow)
	fnUpdateWindow.Call(uintptr(st.hwnd))
	fnSetFocus.Call(uintptr(st.edtPct))
	fnSendMessageW.Call(uintptr(st.edtPct), gEMSetSel, 0, ^uintptr(0))
}

func (st *customPctDlgState) aplicarTextoPct(raw string) bool {
	s := strings.TrimSpace(strings.ReplaceAll(strings.TrimSuffix(strings.TrimSpace(raw), "%"), ",", "."))
	pct, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(pct) || math.IsInf(pct, 0) || pct == 0 {
		return false
	}
	st.parent.lastCustomPct = pct
	st.parent.aplicarAjustePct(pct)
	return true
}

func customPctWndProc(hwnd syscall.Handle, msg uint32, wParam, lParam uintptr) uintptr {
	st := activeCustomPct
	switch msg {
	case gWMEraseBkgnd:
		return 1
	case gWMCtlColorStatic:
		th := currentTheme()
		fnSetTextColor.Call(wParam, gRGB(th.Text.r, th.Text.g, th.Text.b))
		fnSetBkColor.Call(wParam, gRGB(th.Bg.r, th.Bg.g, th.Bg.b))
		if st != nil && st.parent != nil {
			return uintptr(st.parent.brushBg)
		}
	case gWMCtlColorEdit:
		if st != nil && st.editBrush != 0 {
			th := currentTheme()
			edBg := darkenRGB(th.Bg, 0.12)
			fnSetTextColor.Call(wParam, gRGB(th.Text.r, th.Text.g, th.Text.b))
			fnSetBkColor.Call(wParam, gRGB(edBg.r, edBg.g, edBg.b))
			return uintptr(st.editBrush)
		}
	case gWMPaint:
		var ps gPaintStruct
		hdcRaw, _, _ := fnBeginPaint.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&ps)))
		if hdcRaw != 0 {
			var rc gRect
			fnGetClientRect.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&rc)))
			th := currentTheme()
			fillSolidRect(syscall.Handle(hdcRaw), 0, 0, rc.Right, rc.Bottom, th.Bg.r, th.Bg.g, th.Bg.b)
			fnEndPaint.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&ps)))
		}
		return 0
	case gWMDrawItem:
		if st != nil && lParam != 0 {
			dis := (*drawItemStruct)(ptrFromLParam(lParam))
			dibujarBotonDialogoOscuro(dis, dis.ctlID == idPctBtnApply, false, st.fontUI)
			return 1
		}
	case gWMCommand:
		if st != nil {
			id := uint32(wParam & 0xFFFF)
			if id >= idPctPreBase && id < idPctPreBase+6 {
				pct := customPctPresets[int(id-idPctPreBase)]
				st.parent.lastCustomPct = pct
				st.parent.aplicarAjustePct(pct)
				fnDestroyWindow.Call(uintptr(hwnd))
				return 0
			}
			switch id {
			case idPctBtnApply:
				if st.aplicarTextoPct(getCtrlText(st.edtPct)) {
					fnDestroyWindow.Call(uintptr(hwnd))
				}
				return 0
			case idPctBtnClose:
				fnDestroyWindow.Call(uintptr(hwnd))
				return 0
			}
		}
	case gWMKeyDown:
		if wParam == gVKEscape {
			fnDestroyWindow.Call(uintptr(hwnd))
			return 0
		}
		if wParam == gVKReturn && st != nil {
			if st.aplicarTextoPct(getCtrlText(st.edtPct)) {
				fnDestroyWindow.Call(uintptr(hwnd))
			}
			return 0
		}
	case gWMClose:
		fnDestroyWindow.Call(uintptr(hwnd))
		return 0
	case gWMDestroy:
		if st != nil {
			for _, h := range []syscall.Handle{st.fontUI, st.fontMono, st.editBrush} {
				if h != 0 {
					fnDeleteObject.Call(uintptr(h))
				}
			}
			if activeCustomPct == st {
				activeCustomPct = nil
			}
		}
		return 0
	}
	ret, _, _ := fnDefWindowProcW.Call(uintptr(hwnd), uintptr(msg), wParam, lParam)
	return ret
}
