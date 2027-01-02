//go:build windows

// Universal Risky Change Confirmation Dialog & Atomic Rollback Transaction Helper
// for high-impact ECU operations (Branch merges, >50 maps, >10 DTCs, Patches, Recipes, AI plans).
// Pure Go + Win32 dark native UI, zero external dependencies.
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package main

import (
	"errors"
	"fmt"
	"strings"
	"syscall"
	"unsafe"
)

var errRiskyCancelled = errors.New("operation cancelled by user")

const (
	idRiskyBtnSnap   = 3801
	idRiskyEdtGate   = 3802
	idRiskyBtnApply  = 3803
	idRiskyBtnCancel = 3804
)

type riskyPreviewRow struct {
	Item   string
	Addr   string
	Before string
	After  string
	Delta  string
}

type riskyChangeSpec struct {
	OperationName   string
	ImpactMaps      int
	ImpactDTCs      int
	ImpactBytes     int
	ForceTypedGate  bool
	DefaultSnapshot bool
	Rows            []riskyPreviewRow
}

type riskyDialogState struct {
	parent       *guiAppState
	hwnd         syscall.Handle
	spec         riskyChangeSpec
	needGate     bool
	gateWord     string
	autoSnapshot bool
	confirmed    bool
	done         bool

	lblSummary syscall.Handle
	btnSnap    syscall.Handle
	lblGate    syscall.Handle
	edtGate    syscall.Handle
	btnApply   syscall.Handle
	btnCancel  syscall.Handle

	listRect gRect
	scroll   int
	vScroll  darkVScrollBar
}

var activeRiskyDlg *riskyDialogState

// requiereCompuertaTextoRisky determina si el cambio exige teclear la palabra de seguridad
// (>50 mapas afectados, >10 códigos DTC o forzado explícitamente por la operación).
func requiereCompuertaTextoRisky(mapsCnt, dtcsCnt int, force bool) bool {
	return force || mapsCnt > 50 || dtcsCnt > 10
}

// validarPalabraCompuertaRisky comprueba sin distinción de mayúsculas si el usuario escribió la clave requerida.
func validarPalabraCompuertaRisky(typed, expected string) bool {
	t := strings.TrimSpace(typed)
	e := strings.TrimSpace(expected)
	if e == "" {
		return true
	}
	return strings.EqualFold(t, e)
}

// ejecutarTransaccionConRollback ejecuta applyFn tomando snapshot previo opcional en .bproj
// y restaurando atómicamente todos los bytes de g.img si applyFn devuelve error o se cancela.
func (g *guiAppState) ejecutarTransaccionConRollback(opName string, autoSnapshot bool, applyFn func(report func(pct int, step string) bool) error) error {
	if g == nil || g.img == nil {
		return fmt.Errorf("no binary loaded")
	}
	base := g.hexOriginAddr()
	beforeBytes := append([]byte(nil), g.img.ABin()...)

	if autoSnapshot && g.asegurarProyectoInicializado() {
		snapName := fmt.Sprintf(tr("risky_snap_prefix", "Before: %s"), opName)
		g.proyecto.AgregarVersion(snapName, "Auto-snapshot", beforeBytes)
	}

	cancelled := false
	report := func(pct int, step string) bool {
		if cancelled {
			return false
		}
		return true
	}

	err := applyFn(report)
	if err != nil || cancelled {
		// Rollback atómico completo a beforeBytes
		_ = g.img.Write(base, beforeBytes)
		if g.canvas != 0 {
			fnInvalidateRect.Call(uintptr(g.canvas), 0, 0)
		}
		if err != nil {
			return err
		}
		return errRiskyCancelled
	}

	afterBytes := g.img.ABin()
	var patches []editPatch
	n := len(beforeBytes)
	if len(afterBytes) < n {
		n = len(afterBytes)
	}
	i := 0
	for i < n {
		if beforeBytes[i] == afterBytes[i] {
			i++
			continue
		}
		st := i
		for i < n && beforeBytes[i] != afterBytes[i] {
			i++
		}
		patches = append(patches, editPatch{
			addr:    base + uint64(st),
			antes:   append([]byte(nil), beforeBytes[st:i]...),
			despues: append([]byte(nil), afterBytes[st:i]...),
		})
	}
	if len(patches) > 0 {
		g.dirty = true
		g.registrarEdicionPatches(patches, opName)
		g.programarAutosave()
	}
	if g.canvas != 0 {
		fnInvalidateRect.Call(uintptr(g.canvas), 0, 0)
	}
	return nil
}

// confirmarCambioDeRiesgoGUI muestra el diálogo modal oscuro de confirmación con tabla antes->después,
// opción de snapshot previo y compuerta escrita localizada cuando supera el umbral de riesgo.
// Devuelve (confirmed, autoSnapshot).
func (g *guiAppState) confirmarCambioDeRiesgoGUI(spec riskyChangeSpec) (bool, bool) {
	if g == nil || g.hwnd == 0 {
		return true, spec.DefaultSnapshot
	}
	cls := utf16Ptr("BinolsRiskyConfirmDlgClass")
	hCur, _, _ := fnLoadCursorW.Call(0, gIDCArrow)
	hIconBig, hIconSm := crearIconosPikachu()
	wc := gWndClassExW{
		cbSize:        uint32(unsafe.Sizeof(gWndClassExW{})),
		lpfnWndProc:   syscall.NewCallback(riskyDlgWndProc),
		hInstance:     g.hInst,
		hIcon:         hIconBig,
		hCursor:       syscall.Handle(hCur),
		hbrBackground: g.brushBg,
		lpszClassName: cls,
		hIconSm:       hIconSm,
	}
	fnRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	needGate := requiereCompuertaTextoRisky(spec.ImpactMaps, spec.ImpactDTCs, spec.ForceTypedGate)
	gateWord := tr("risky_gate_word", "APLICAR")

	dlg := &riskyDialogState{
		parent:       g,
		spec:         spec,
		needGate:     needGate,
		gateWord:     gateWord,
		autoSnapshot: spec.DefaultSnapshot,
	}
	activeRiskyDlg = dlg
	defer func() {
		if activeRiskyDlg == dlg {
			activeRiskyDlg = nil
		}
	}()

	style := uint32(gWSOverlappedWindow | gWSVisible | gWSClipChildren)
	clientH := int32(430)
	if needGate {
		clientH = 472
	}
	dlgW, dlgH := ajustarTamanoVentanaCliente(650, clientH, style, 0)
	px, py := centrarVentanaSobrePadre(g.hwnd, dlgW, dlgH)

	title := "Binols 7.3.2 — " + tr("risky_dlg_title", "Confirmar cambio de alto impacto")
	hwnd, _, _ := fnCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(cls)),
		uintptr(unsafe.Pointer(utf16Ptr(title))),
		uintptr(style),
		uintptr(px), uintptr(py), uintptr(dlgW), uintptr(dlgH),
		uintptr(g.hwnd), 0, uintptr(g.hInst), 0,
	)
	if hwnd == 0 {
		return false, false
	}
	dlg.hwnd = syscall.Handle(hwnd)
	activarBarraTituloOscura(dlg.hwnd)
	aplicarIconoVentanaPikachu(dlg.hwnd, hIconBig, hIconSm)

	mkLbl := func(txt string, x, y, w, h int32) syscall.Handle {
		ch, _, _ := fnCreateWindowExW.Call(0,
			uintptr(unsafe.Pointer(utf16Ptr("STATIC"))),
			uintptr(unsafe.Pointer(utf16Ptr(txt))),
			gWSChild|gWSVisible|0x0080,
			uintptr(x), uintptr(y), uintptr(w), uintptr(h),
			uintptr(dlg.hwnd), 0, uintptr(g.hInst), 0)
		fnSendMessageW.Call(ch, gWMSetFont, uintptr(g.fontUI), 1)
		return syscall.Handle(ch)
	}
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

	sumTxt := fmt.Sprintf(tr("risky_summary_fmt", "Operación: %s  |  Mapas: %d  |  DTCs: %d  |  Bytes: %d"),
		spec.OperationName, spec.ImpactMaps, spec.ImpactDTCs, spec.ImpactBytes)
	dlg.lblSummary = mkLbl(sumTxt, 16, 14, 618, 22)
	dlg.btnSnap = mkBtn(dlg.snapBtnLabel(), 16, 42, 340, 28, idRiskyBtnSnap)

	if needGate {
		gatePrompt := fmt.Sprintf(tr("risky_gate_prompt", "Escribe '%s' para autorizar:"), gateWord)
		dlg.lblGate = mkLbl(gatePrompt, 16, 386, 260, 24)
		ed, _, _ := fnCreateWindowExW.Call(0,
			uintptr(unsafe.Pointer(utf16Ptr("EDIT"))),
			uintptr(unsafe.Pointer(utf16Ptr(""))),
			gWSChild|gWSVisible|gWSTabStop|gWSBorder|gESAutoHScroll,
			282, 382, 160, 26,
			uintptr(dlg.hwnd), idRiskyEdtGate, uintptr(g.hInst), 0)
		fnSendMessageW.Call(ed, gWMSetFont, uintptr(g.fontMono), 1)
		dlg.edtGate = syscall.Handle(ed)
	}

	dlg.btnApply = mkBtn(tr("risky_btn_confirm", "Confirmar y aplicar"), 334, clientH-42, 184, 30, idRiskyBtnApply)
	dlg.btnCancel = mkBtn(tr("btn_cancel", "Cancelar"), 526, clientH-42, 108, 30, idRiskyBtnCancel)

	dlg.relayout()
	dlg.updateGateState()

	fnEnableWindow.Call(uintptr(g.hwnd), 0)
	fnShowWindow.Call(uintptr(dlg.hwnd), gSWShow)
	fnUpdateWindow.Call(uintptr(dlg.hwnd))
	if dlg.edtGate != 0 {
		fnSetFocus.Call(uintptr(dlg.edtGate))
	} else {
		fnSetFocus.Call(uintptr(dlg.btnApply))
	}

	var m gMsg
	for !dlg.done {
		ret, _, _ := fnGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(ret) <= 0 {
			break
		}
		if m.message == gWMKeyDown {
			if m.wParam == gVKEscape {
				dlg.confirmed = false
				dlg.done = true
				break
			}
			if m.wParam == gVKReturn && dlg.canConfirm() {
				dlg.confirmed = true
				dlg.done = true
				break
			}
		}
		fnTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		fnDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}

	fnEnableWindow.Call(uintptr(g.hwnd), 1)
	if dlg.hwnd != 0 {
		h := dlg.hwnd
		dlg.hwnd = 0
		fnDestroyWindow.Call(uintptr(h))
	}
	fnSetFocus.Call(uintptr(g.hwnd))
	return dlg.confirmed, dlg.autoSnapshot
}

func (dlg *riskyDialogState) snapBtnLabel() string {
	if dlg.autoSnapshot {
		return tr("risky_snap_on", "Snapshot previo automático (.bproj): ON")
	}
	return tr("risky_snap_off", "Snapshot previo automático (.bproj): OFF")
}

func (dlg *riskyDialogState) canConfirm() bool {
	if !dlg.needGate || dlg.edtGate == 0 {
		return true
	}
	return validarPalabraCompuertaRisky(getCtrlText(dlg.edtGate), dlg.gateWord)
}

func (dlg *riskyDialogState) updateGateState() {
	if dlg == nil || dlg.btnApply == 0 {
		return
	}
	if dlg.canConfirm() {
		fnEnableWindow.Call(uintptr(dlg.btnApply), 1)
	} else {
		fnEnableWindow.Call(uintptr(dlg.btnApply), 0)
	}
	fnInvalidateRect.Call(uintptr(dlg.btnApply), 0, 1)
}

func (dlg *riskyDialogState) visibleRows() int {
	vis := int((dlg.listRect.Bottom - (dlg.listRect.Top + 26)) / 24)
	if vis < 1 {
		vis = 1
	}
	return vis
}

func (dlg *riskyDialogState) relayout() {
	if dlg == nil || dlg.hwnd == 0 {
		return
	}
	var rc gRect
	fnGetClientRect.Call(uintptr(dlg.hwnd), uintptr(unsafe.Pointer(&rc)))
	cw := rc.Right - rc.Left
	ch := rc.Bottom - rc.Top
	if cw < 420 || ch < 300 {
		return
	}
	const (
		pad     = int32(16)
		applyW  = int32(184)
		cancelW = int32(108)
	)
	fnMoveWindow.Call(uintptr(dlg.lblSummary), uintptr(pad), 14, uintptr(cw-2*pad), 22, 1)
	snapW := int32(360)
	if snapW > cw-2*pad {
		snapW = cw - 2*pad
	}
	fnMoveWindow.Call(uintptr(dlg.btnSnap), uintptr(pad), 40, uintptr(snapW), 28, 1)

	footY := ch - 42
	listBot := footY - 12
	if dlg.needGate {
		gateY := footY - 38
		fnMoveWindow.Call(uintptr(dlg.lblGate), uintptr(pad), uintptr(gateY+3), 264, 22, 1)
		edtW := cw - pad - (pad + 270)
		if edtW > 220 {
			edtW = 220
		}
		if edtW < 110 {
			edtW = 110
		}
		fnMoveWindow.Call(uintptr(dlg.edtGate), uintptr(pad+270), uintptr(gateY), uintptr(edtW), 26, 1)
		listBot = gateY - 10
	}
	if listBot < 120 {
		listBot = 120
	}
	dlg.listRect = gRect{Left: pad, Top: 78, Right: cw - pad, Bottom: listBot}

	fnMoveWindow.Call(uintptr(dlg.btnCancel), uintptr(cw-pad-cancelW), uintptr(footY), uintptr(cancelW), 30, 1)
	fnMoveWindow.Call(uintptr(dlg.btnApply), uintptr(cw-pad-cancelW-8-applyW), uintptr(footY), uintptr(applyW), 30, 1)
	dlg.scroll = clampScrollPos(dlg.scroll, dlg.visibleRows(), len(dlg.spec.Rows))
	fnInvalidateRect.Call(uintptr(dlg.hwnd), 0, 0)
}

func riskyDlgWndProc(hwnd syscall.Handle, msg uint32, wParam, lParam uintptr) uintptr {
	dlg := activeRiskyDlg
	if dlg == nil || dlg.hwnd != hwnd {
		r, _, _ := fnDefWindowProcW.Call(uintptr(hwnd), uintptr(msg), wParam, lParam)
		return r
	}
	g := dlg.parent
	switch msg {
	case gWMGetMinMaxInfo:
		if lParam != 0 {
			mmi := (*aiMinMaxInfo)(ptrFromLParam(lParam))
			mmi.MinTrackSize.X = 540
			mmi.MinTrackSize.Y = 360
			return 0
		}
	case gWMSize:
		dlg.relayout()
		return 0
	case gWMEraseBkgnd:
		return 1
	case gWMCtlColorStatic:
		th := currentTheme()
		fnSetTextColor.Call(wParam, gRGB(th.Text.r, th.Text.g, th.Text.b))
		fnSetBkColor.Call(wParam, gRGB(th.Bg.r, th.Bg.g, th.Bg.b))
		return uintptr(g.brushBg)
	case gWMCtlColorEdit:
		th := currentTheme()
		edBg := darkenRGB(th.Bg, 0.12)
		fnSetTextColor.Call(wParam, gRGB(th.Text.r, th.Text.g, th.Text.b))
		fnSetBkColor.Call(wParam, gRGB(edBg.r, edBg.g, edBg.b))
		return uintptr(g.brushEditor)
	case gWMDrawItem:
		if lParam != 0 {
			dis := (*drawItemStruct)(ptrFromLParam(lParam))
			isPrimary := dis.ctlID == idRiskyBtnApply && dlg.canConfirm()
			isDanger := dis.ctlID == idRiskyBtnApply && dlg.needGate && dlg.canConfirm()
			dibujarBotonDialogoOscuro(dis, isPrimary, isDanger, g.fontUI)
			return 1
		}
	case gWMPaint:
		var ps gPaintStruct
		hdc, _, _ := fnBeginPaint.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&ps)))
		if hdc != 0 {
			var cr gRect
			fnGetClientRect.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&cr)))
			w, h := cr.Right-cr.Left, cr.Bottom-cr.Top
			if w > 0 && h > 0 {
				memDC, _, _ := fnCreateCompatibleDC.Call(hdc)
				memBmp, _, _ := fnCreateCompatibleBitmap.Call(hdc, uintptr(w), uintptr(h))
				oldBmp, _, _ := fnSelectObject.Call(memDC, memBmp)
				dc := syscall.Handle(memDC)
				th := currentTheme()
				fillSolidRect(dc, 0, 0, w, h, th.Bg.r, th.Bg.g, th.Bg.b)

				rc := dlg.listRect
				fillSolidRect(dc, rc.Left, rc.Top, rc.Right, rc.Bottom, th.Panel.r, th.Panel.g, th.Panel.b)
				frameSolidRect(dc, rc.Left, rc.Top, rc.Right, rc.Bottom, th.Border.r, th.Border.g, th.Border.b)
				fillSolidRect(dc, rc.Left+1, rc.Top+1, rc.Right-1, rc.Top+24, th.Surface.r, th.Surface.g, th.Surface.b)
				drawLine(dc, rc.Left+1, rc.Top+24, rc.Right-1, rc.Top+24, 1, th.Border.r, th.Border.g, th.Border.b)
				drawTextAt(dc, g.fontMono, tr("risky_tbl_hdr", "Elemento             | Dir.     | Antes        -> Después      | Δ"),
					rc.Left+8, rc.Top+2, rc.Right-18, rc.Top+24, th.Muted.r, th.Muted.g, th.Muted.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000)

				rowH := int32(24)
				visRows := dlg.visibleRows()
				dlg.scroll = clampScrollPos(dlg.scroll, visRows, len(dlg.spec.Rows))
				needSB := len(dlg.spec.Rows) > visRows
				contentR := rc.Right - 2
				if needSB {
					contentR = rc.Right - 16
				}
				for i := 0; i < visRows; i++ {
					idx := dlg.scroll + i
					if idx < 0 || idx >= len(dlg.spec.Rows) {
						break
					}
					row := dlg.spec.Rows[idx]
					ry := rc.Top + 26 + int32(i)*rowH
					if ry+rowH > rc.Bottom-1 {
						break
					}
					if i%2 == 1 {
						alt := blendRGB(th.Panel, th.Surface, 0.40)
						fillSolidRect(dc, rc.Left+2, ry, contentR, ry+rowH-1, alt.r, alt.g, alt.b)
					}
					itName := row.Item
					if len([]rune(itName)) > 20 {
						itName = string([]rune(itName)[:19]) + "…"
					}
					line := fmt.Sprintf("%-20s | %-8s | %-12s -> %-12s | %s", itName, row.Addr, row.Before, row.After, row.Delta)
					drawTextAt(dc, g.fontMono, line,
						rc.Left+8, ry, contentR-4, ry+rowH, th.Text.r, th.Text.g, th.Text.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000)
				}
				if needSB {
					dlg.vScroll.Draw(dc, rc.Right-15, rc.Top+25, rc.Right-1, rc.Bottom-1, dlg.scroll, visRows, len(dlg.spec.Rows))
				} else {
					dlg.vScroll.visible = false
				}

				fnBitBlt.Call(hdc, 0, 0, uintptr(w), uintptr(h), memDC, 0, 0, gSRCCOPY)
				fnSelectObject.Call(memDC, oldBmp)
				fnDeleteObject.Call(memBmp)
				fnDeleteDC.Call(memDC)
			}
			fnEndPaint.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&ps)))
		}
		return 0
	case gWMMouseMove:
		y := int32(int16((lParam >> 16) & 0xFFFF))
		if handled, newPos := dlg.vScroll.OnMouseMove(y); handled && newPos != dlg.scroll {
			dlg.scroll = newPos
			fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			return 0
		}
	case gWMLButtonUp:
		if dlg.vScroll.OnLButtonUp() {
			fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			return 0
		}
	case gWMLButtonDown:
		x := int32(int16(lParam & 0xFFFF))
		y := int32(int16((lParam >> 16) & 0xFFFF))
		if handled, newPos := dlg.vScroll.OnLButtonDown(hwnd, x, y); handled {
			dlg.scroll = newPos
			fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			return 0
		}
	case 0x020A: // WM_MOUSEWHEEL
		delta := int16((wParam >> 16) & 0xFFFF)
		vis := dlg.visibleRows()
		next := dlg.scroll
		if delta > 0 {
			next -= 3
		} else if delta < 0 {
			next += 3
		}
		next = clampScrollPos(next, vis, len(dlg.spec.Rows))
		if next != dlg.scroll {
			dlg.scroll = next
			fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
		}
		return 0
	case gWMCommand:
		ctlID := int(wParam & 0xFFFF)
		notif := int((wParam >> 16) & 0xFFFF)
		switch ctlID {
		case idRiskyEdtGate:
			if notif == gENChange {
				dlg.updateGateState()
			}
			return 0
		case idRiskyBtnSnap:
			dlg.autoSnapshot = !dlg.autoSnapshot
			setCtrlText(dlg.btnSnap, dlg.snapBtnLabel())
			return 0
		case idRiskyBtnApply:
			if dlg.canConfirm() {
				dlg.confirmed = true
				dlg.done = true
			}
			return 0
		case idRiskyBtnCancel:
			dlg.confirmed = false
			dlg.done = true
			return 0
		}
	case gWMClose:
		dlg.confirmed = false
		dlg.done = true
		return 0
	}
	r, _, _ := fnDefWindowProcW.Call(uintptr(hwnd), uintptr(msg), wParam, lParam)
	return r
}
