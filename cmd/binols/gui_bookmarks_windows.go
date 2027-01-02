//go:build windows

// Persistent Bookmarks / Comments (Ctrl+F5, F5, Shift+F5) and Relative Go-to-Address
// dialog (Ctrl+G: absolute hex, +Offset/-Offset relative to cursor, EOF) for Binols 7.2.2.
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package main

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"binols"
)

const (
	idMenuBookmarks    = 1142
	idMenuNextBookmark = 1143
	idMenuPrevBookmark = 1144
	idMenuGotoAddr     = 1145

	idBmEdtAddr = 3601
	idBmEdtLbl  = 3602
	idBmEdtNote = 3603
	idBmBtnAdd  = 3604
	idBmBtnJump = 3605
	idBmBtnDel  = 3606
	idBmBtnCls  = 3607

	idGoEdtExpr = 3621
	idGoBtnGo   = 3622
	idGoBtnEOF  = 3623
	idGoBtnCur  = 3624
	idGoBtnCls  = 3625
)

type bookmarksDialogState struct {
	parent   *guiAppState
	hwnd     syscall.Handle
	lblAddr  syscall.Handle
	lblLbl   syscall.Handle
	lblNote  syscall.Handle
	edtAddr  syscall.Handle
	edtLbl   syscall.Handle
	edtNote  syscall.Handle
	btnAdd   syscall.Handle
	btnJump  syscall.Handle
	btnDel   syscall.Handle
	btnClose syscall.Handle
	listRect gRect
	selIdx   int
	scroll   int
	vScroll  darkVScrollBar
}

type gotoDialogState struct {
	parent   *guiAppState
	hwnd     syscall.Handle
	edtExpr  syscall.Handle
	btnGo    syscall.Handle
	btnEOF   syscall.Handle
	btnCur   syscall.Handle
	btnClose syscall.Handle
	lblInfo  syscall.Handle
}

var (
	activeBookmarksDlg *bookmarksDialogState
	activeGotoDlg      *gotoDialogState
)

// parsearDireccionGoto interpreta expresiones estilo WinOLS:
//   - Absoluta: "0x1A200", "1A200" (hex), "$1A200"
//   - Relativa al cursor: "+0x100", "-0x20", "+256", "-16"
//   - Especial: "EOF" / "END" -> última dirección válida del binario
func parsearDireccionGoto(expr string, curAddr, baseAddr, totalBytes uint64) (uint64, error) {
	s := strings.TrimSpace(expr)
	if s == "" {
		return 0, fmt.Errorf("empty")
	}
	up := strings.ToUpper(s)
	if up == "EOF" || up == "END" {
		if totalBytes == 0 {
			return baseAddr, nil
		}
		return baseAddr + totalBytes - 1, nil
	}
	parseOffset := func(t string) (uint64, error) {
		t = strings.TrimSpace(t)
		if strings.HasPrefix(t, "0x") || strings.HasPrefix(t, "0X") {
			return strconv.ParseUint(t[2:], 16, 64)
		}
		if strings.HasPrefix(t, "$") {
			return strconv.ParseUint(t[1:], 16, 64)
		}
		// Si contiene letras hex o prefijo 0, parsear como hex; si solo dígitos puros en modo relativo, aceptar hex si no hay prefijo #
		if strings.HasPrefix(t, "#") {
			return strconv.ParseUint(t[1:], 10, 64)
		}
		return strconv.ParseUint(t, 16, 64)
	}
	if strings.HasPrefix(s, "+") {
		d, err := parseOffset(s[1:])
		if err != nil {
			return 0, err
		}
		target := curAddr + d
		if totalBytes > 0 && target >= baseAddr+totalBytes {
			target = baseAddr + totalBytes - 1
		}
		return target, nil
	}
	if strings.HasPrefix(s, "-") {
		d, err := parseOffset(s[1:])
		if err != nil {
			return 0, err
		}
		if d >= curAddr || curAddr-d < baseAddr {
			return baseAddr, nil
		}
		return curAddr - d, nil
	}
	target, err := parseOffset(s)
	if err != nil {
		return 0, err
	}
	if totalBytes > 0 {
		if target < baseAddr {
			target = baseAddr
		}
		if target >= baseAddr+totalBytes {
			target = baseAddr + totalBytes - 1
		}
	}
	return target, nil
}

// irADireccionGUI navega a addr sincronizando Hexdump, 2D Bin y Tabla 2D (si cae en un mapa),
// guardando la dirección previa en hexJumpStack para volver con Alt+←.
func (g *guiAppState) irADireccionGUI(target uint64) bool {
	return g.irADireccionConRangoGUI(target, target, false)
}

// irADireccionConRangoGUI navega a [target..endAddr] en Hexdump/Bin2D, resalta el rango completo
// (útil para Ctrl+F Value/Hex/ASCII Search) y notifica a las vistas desacopladas.
func (g *guiAppState) irADireccionConRangoGUI(target, endAddr uint64, switchToHex bool) bool {
	if g.img == nil {
		return false
	}
	if prev, okP := g.direccionCursorActual(); okP && prev != target {
		g.hexPushJump(prev)
	}
	baseImg := g.hexOriginAddr()
	totalBytes := uint64(g.img.TotalBytes())
	if totalBytes == 0 {
		return false
	}
	if target < baseImg {
		target = baseImg
	}
	if target >= baseImg+totalBytes {
		target = baseImg + totalBytes - 1
	}
	if endAddr < target {
		endAddr = target
	}
	if endAddr >= baseImg+totalBytes {
		endAddr = baseImg + totalBytes - 1
	}

	g.hexCentrarEnDireccion(target, endAddr)
	if endAddr > target || switchToHex {
		g.hexSearchHlValid = true
		g.hexSearchHlStart = target
		g.hexSearchHlEnd = endAddr
	}
	rel := target - baseImg
	winBytes := uint64(g.bin2DWindowSamples() * g.bin2DStep())
	if rel > winBytes/4 {
		g.bin2DOff = rel - winBytes/4
	} else {
		g.bin2DOff = 0
	}
	g.bin2DInspectAddr = target
	g.bin2DInspectValid = true

	mapTag := ""
	if switchToHex {
		if g.tabActiva != 3 {
			g.seleccionarTab(3)
		}
		// Restaurar selección exacta del hallazgo tras cambiar de pestaña
		g.hexCentrarEnDireccion(target, endAddr)
	} else {
		if mapName, okM := g.seleccionarMapaYCeldasParaDireccion(target); okM {
			mapTag = " [" + mapName + "]"
			if g.tabActiva == 0 {
				g.asegurarCelda2DVisible()
			}
		}
		if g.tabActiva >= 4 {
			g.seleccionarTab(3)
		}
	}
	if g.tabActiva == 3 {
		g.hexSincronizarValorSeleccionado()
	} else {
		g.sincronizarValorCeldaSeleccionada()
	}
	if g.canvas != 0 {
		fnInvalidateRect.Call(uintptr(g.canvas), 0, 0)
	}
	g.notificarVistasFlotantes()
	g.actualizarTituloYEstado(fmt.Sprintf(tr("st_goto_ok", "Ir a %s%s (Alt+← volver)"), g.formatDispAddr(target), mapTag))
	return true
}

// agregarOActualizarBookmark inserta o actualiza un marcador persistente en addr ordenado por dirección.
func (g *guiAppState) agregarOActualizarBookmark(addr uint64, label, note string) int {
	label = strings.TrimSpace(label)
	note = strings.TrimSpace(note)
	if label == "" {
		label = fmt.Sprintf("BM_0x%06X", addr)
	}
	now := time.Now().UTC().Format(time.RFC3339)
	for i := range g.bookmarks {
		if g.bookmarks[i].Addr == addr {
			g.bookmarks[i].Label = label
			g.bookmarks[i].Note = note
			g.sincronizarBookmarksConProyecto()
			if g.canvas != 0 {
				fnInvalidateRect.Call(uintptr(g.canvas), 0, 0)
			}
			return i
		}
	}
	g.bookmarks = append(g.bookmarks, binols.ProyectoBookmark{
		Addr:      addr,
		Label:     label,
		Note:      note,
		CreatedAt: now,
	})
	sort.Slice(g.bookmarks, func(i, j int) bool {
		return g.bookmarks[i].Addr < g.bookmarks[j].Addr
	})
	g.sincronizarBookmarksConProyecto()
	if g.canvas != 0 {
		fnInvalidateRect.Call(uintptr(g.canvas), 0, 0)
	}
	for i := range g.bookmarks {
		if g.bookmarks[i].Addr == addr {
			return i
		}
	}
	return 0
}

func (g *guiAppState) eliminarBookmarkEn(idx int) bool {
	if idx < 0 || idx >= len(g.bookmarks) {
		return false
	}
	g.bookmarks = append(g.bookmarks[:idx], g.bookmarks[idx+1:]...)
	g.sincronizarBookmarksConProyecto()
	if g.canvas != 0 {
		fnInvalidateRect.Call(uintptr(g.canvas), 0, 0)
	}
	return true
}

func (g *guiAppState) sincronizarBookmarksConProyecto() {
	if g.proyecto != nil {
		cp := make([]binols.ProyectoBookmark, len(g.bookmarks))
		copy(cp, g.bookmarks)
		g.proyecto.Bookmarks = cp
	}
}

// saltarBookmarkGUI salta al siguiente (dir>0, F5) o anterior (dir<0, Shift+F5) marcador.
func (g *guiAppState) saltarBookmarkGUI(dir int) bool {
	if g.img == nil || len(g.bookmarks) == 0 {
		g.actualizarTituloYEstado(tr("st_bm_empty", "No hay marcadores guardados (Ctrl+F5 para crear)."))
		return false
	}
	cur, _ := g.direccionCursorActual()
	idx := 0
	if dir >= 0 {
		found := false
		for i, bm := range g.bookmarks {
			if bm.Addr > cur {
				idx = i
				found = true
				break
			}
		}
		if !found {
			idx = 0
		}
	} else {
		found := false
		for i := len(g.bookmarks) - 1; i >= 0; i-- {
			if g.bookmarks[i].Addr < cur {
				idx = i
				found = true
				break
			}
		}
		if !found {
			idx = len(g.bookmarks) - 1
		}
	}
	bm := g.bookmarks[idx]
	g.irADireccionGUI(bm.Addr)
	g.actualizarTituloYEstado(fmt.Sprintf(tr("st_bm_jump", "Marcador %d/%d: %s @ %s"),
		idx+1, len(g.bookmarks), bm.Label, g.formatDispAddr(bm.Addr)))
	return true
}

func (g *guiAppState) abrirDialogoBookmarks() {
	if g.img == nil {
		g.actualizarTituloYEstado(tr("st_open_bin_first", "Open a main binary (Ctrl+B) first."))
		return
	}
	if activeBookmarksDlg != nil && activeBookmarksDlg.hwnd != 0 {
		fnShowWindow.Call(uintptr(activeBookmarksDlg.hwnd), 9) // SW_RESTORE
		fnSetFocus.Call(uintptr(activeBookmarksDlg.hwnd))
		return
	}
	cls := utf16Ptr("BinolsBookmarksDlgClass")
	hCur, _, _ := fnLoadCursorW.Call(0, gIDCArrow)
	hIconBig, hIconSm := crearIconosPikachu()
	wc := gWndClassExW{
		cbSize:        uint32(unsafe.Sizeof(gWndClassExW{})),
		style:         0x0008, // CS_DBLCLKS
		lpfnWndProc:   syscall.NewCallback(bookmarksDlgWndProc),
		hInstance:     g.hInst,
		hIcon:         hIconBig,
		hCursor:       syscall.Handle(hCur),
		hbrBackground: g.brushBg,
		lpszClassName: cls,
		hIconSm:       hIconSm,
	}
	fnRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	curAddr, _ := g.direccionCursorActual()
	defLabel := fmt.Sprintf("BM_0x%06X", curAddr)
	defNote := ""
	if g.ecu != nil && g.selCharIdx >= 0 && g.selCharIdx < len(g.ecu.Caracteristicas) && g.tabActiva <= 2 {
		defLabel = g.ecu.Caracteristicas[g.selCharIdx].Nombre
	}
	for _, bm := range g.bookmarks {
		if bm.Addr == curAddr {
			defLabel = bm.Label
			defNote = bm.Note
			break
		}
	}

	dlg := &bookmarksDialogState{
		parent:   g,
		listRect: gRect{Left: 16, Top: 160, Right: 604, Bottom: 386},
		selIdx:   -1,
	}
	if len(g.bookmarks) > 0 {
		dlg.selIdx = 0
	}
	activeBookmarksDlg = dlg

	style := uint32(gWSOverlappedWindow | gWSVisible | gWSClipChildren)
	baseCW, baseCH := uiClampClientToScreen(uiPx32(640), uiPx32(456))
	dlgW, dlgH := ajustarTamanoVentanaCliente(baseCW, baseCH, style, 0)
	px, py := centrarVentanaSobrePadre(g.hwnd, dlgW, dlgH)

	hwnd, _, _ := fnCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(cls)),
		uintptr(unsafe.Pointer(utf16Ptr("Binols "+binols.AppVersion+" — "+tr("bm_dlg_title", "Marcadores / Comentarios")))),
		uintptr(style),
		uintptr(px), uintptr(py), uintptr(dlgW), uintptr(dlgH),
		uintptr(g.hwnd), 0, uintptr(g.hInst), 0,
	)
	if hwnd == 0 {
		activeBookmarksDlg = nil
		return
	}
	dlg.hwnd = syscall.Handle(hwnd)
	activarBarraTituloOscura(dlg.hwnd)
	aplicarIconoVentanaPikachu(dlg.hwnd, hIconBig, hIconSm)

	mkLbl := func(txt string, x, y, w, h int32) syscall.Handle {
		ch, _, _ := fnCreateWindowExW.Call(0,
			uintptr(unsafe.Pointer(utf16Ptr("STATIC"))),
			uintptr(unsafe.Pointer(utf16Ptr(txt))),
			gWSChild|gWSVisible|0x0080, // SS_NOPREFIX
			uintptr(x), uintptr(y), uintptr(w), uintptr(h),
			uintptr(dlg.hwnd), 0, uintptr(g.hInst), 0)
		fnSendMessageW.Call(ch, gWMSetFont, uintptr(g.fontUI), 1)
		return syscall.Handle(ch)
	}
	mkEdt := func(txt string, x, y, w, h int32, id uintptr) syscall.Handle {
		ch, _, _ := fnCreateWindowExW.Call(0,
			uintptr(unsafe.Pointer(utf16Ptr("EDIT"))),
			uintptr(unsafe.Pointer(utf16Ptr(txt))),
			gWSChild|gWSVisible|gWSTabStop|gWSBorder|gESAutoHScroll,
			uintptr(x), uintptr(y), uintptr(w), uintptr(h),
			uintptr(dlg.hwnd), id, uintptr(g.hInst), 0)
		fnSendMessageW.Call(ch, gWMSetFont, uintptr(g.fontMono), 1)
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

	dlg.lblAddr = mkLbl(tr("bm_addr_lbl", "Dirección (hex):"), 16, 18, 154, 24)
	dlg.edtAddr = mkEdt(fmt.Sprintf("0x%06X", curAddr), 176, 14, 150, 26, idBmEdtAddr)

	dlg.lblLbl = mkLbl(tr("bm_label_lbl", "Etiqueta:"), 16, 52, 154, 24)
	dlg.edtLbl = mkEdt(defLabel, 176, 48, 428, 26, idBmEdtLbl)

	dlg.lblNote = mkLbl(tr("bm_note_lbl", "Comentario:"), 16, 86, 154, 24)
	dlg.edtNote = mkEdt(defNote, 176, 82, 428, 26, idBmEdtNote)

	dlg.btnAdd = mkBtn(tr("bm_btn_add", "Guardar marcador"), 16, 118, 174, 30, idBmBtnAdd)
	dlg.btnJump = mkBtn(tr("bm_btn_jump", "Ir al seleccionado"), 198, 118, 176, 30, idBmBtnJump)
	dlg.btnDel = mkBtn(tr("bm_btn_del", "Eliminar"), 382, 118, 110, 30, idBmBtnDel)

	dlg.btnClose = mkBtn(tr("btn_close", "Cerrar"), 488, 400, 116, 30, idBmBtnCls)

	dlg.relayout()
	fnShowWindow.Call(uintptr(dlg.hwnd), gSWShow)
	fnUpdateWindow.Call(uintptr(dlg.hwnd))
	fnSetFocus.Call(uintptr(dlg.edtLbl))
}

func (dlg *bookmarksDialogState) visibleRows() int {
	if dlg == nil {
		return 1
	}
	vis := int((dlg.listRect.Bottom - (dlg.listRect.Top + 26)) / 24)
	if vis < 1 {
		vis = 1
	}
	return vis
}

func (dlg *bookmarksDialogState) relayout() {
	if dlg == nil || dlg.hwnd == 0 {
		return
	}
	var rc gRect
	fnGetClientRect.Call(uintptr(dlg.hwnd), uintptr(unsafe.Pointer(&rc)))
	cw := rc.Right - rc.Left
	ch := rc.Bottom - rc.Top
	if cw < 320 || ch < 260 {
		return
	}
	pad := uiPx32(16)
	gap := uiPx32(8)
	lblH := uiPx32(22)
	edtH := uiPx32(26)
	btnH := uiPx32(30)
	rowStep := uiPx32(34)
	lblW := uiPx32(150)
	if lblW > (cw-2*pad)*34/100 {
		lblW = (cw - 2*pad) * 34 / 100
	}
	closeW := uiPx32(116)
	edtX := pad + lblW + gap
	edtW := cw - pad - edtX
	if edtW < uiPx32(120) {
		edtW = uiPx32(120)
	}
	addrW := uiPx32(168)
	if addrW > edtW {
		addrW = edtW
	}
	y := uiPx32(14)
	lblOff := (edtH - lblH) / 2
	fnMoveWindow.Call(uintptr(dlg.lblAddr), uintptr(pad), uintptr(y+lblOff), uintptr(lblW), uintptr(lblH), 1)
	fnMoveWindow.Call(uintptr(dlg.edtAddr), uintptr(edtX), uintptr(y), uintptr(addrW), uintptr(edtH), 1)
	y += rowStep
	fnMoveWindow.Call(uintptr(dlg.lblLbl), uintptr(pad), uintptr(y+lblOff), uintptr(lblW), uintptr(lblH), 1)
	fnMoveWindow.Call(uintptr(dlg.edtLbl), uintptr(edtX), uintptr(y), uintptr(edtW), uintptr(edtH), 1)
	y += rowStep
	fnMoveWindow.Call(uintptr(dlg.lblNote), uintptr(pad), uintptr(y+lblOff), uintptr(lblW), uintptr(lblH), 1)
	fnMoveWindow.Call(uintptr(dlg.edtNote), uintptr(edtX), uintptr(y), uintptr(edtW), uintptr(edtH), 1)
	y += rowStep + uiPx32(4)

	innerW := cw - 2*pad
	addW := uiPx32(174)
	jmpW := uiPx32(176)
	delW := uiPx32(110)
	if addW+jmpW+delW+2*gap > innerW {
		sc := float64(innerW-2*gap) / float64(addW+jmpW+delW)
		addW = int32(float64(addW) * sc)
		jmpW = int32(float64(jmpW) * sc)
		delW = innerW - 2*gap - addW - jmpW
	}
	fnMoveWindow.Call(uintptr(dlg.btnAdd), uintptr(pad), uintptr(y), uintptr(addW), uintptr(btnH), 1)
	fnMoveWindow.Call(uintptr(dlg.btnJump), uintptr(pad+addW+gap), uintptr(y), uintptr(jmpW), uintptr(btnH), 1)
	fnMoveWindow.Call(uintptr(dlg.btnDel), uintptr(pad+addW+jmpW+2*gap), uintptr(y), uintptr(delW), uintptr(btnH), 1)

	footY := ch - btnH - uiPx32(12)
	fnMoveWindow.Call(uintptr(dlg.btnClose), uintptr(cw-pad-closeW), uintptr(footY), uintptr(closeW), uintptr(btnH), 1)

	listTop := y + btnH + uiPx32(10)
	listBot := footY - uiPx32(10)
	if listBot < listTop+uiPx32(60) {
		listBot = listTop + uiPx32(60)
	}
	dlg.listRect = gRect{Left: pad, Top: listTop, Right: cw - pad, Bottom: listBot}
	if dlg.parent != nil {
		dlg.scroll = clampScrollPos(dlg.scroll, dlg.visibleRows(), len(dlg.parent.bookmarks))
	}
	fnInvalidateRect.Call(uintptr(dlg.hwnd), 0, 0)
}

func bookmarksDlgWndProc(hwnd syscall.Handle, msg uint32, wParam, lParam uintptr) uintptr {
	dlg := activeBookmarksDlg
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
			dibujarBotonDialogoOscuro(dis, dis.ctlID == idBmBtnAdd, dis.ctlID == idBmBtnDel, g.fontUI)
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
				drawTextAt(dc, g.fontMono, tr("bm_list_hdr", "Dirección  | Etiqueta             | Comentario"),
					rc.Left+8, rc.Top+2, rc.Right-18, rc.Top+24, th.Muted.r, th.Muted.g, th.Muted.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000)

				rowH := int32(24)
				visRows := dlg.visibleRows()
				dlg.scroll = clampScrollPos(dlg.scroll, visRows, len(g.bookmarks))
				needSB := len(g.bookmarks) > visRows
				contentR := rc.Right - 2
				if needSB {
					contentR = rc.Right - 16
				}
				if len(g.bookmarks) == 0 {
					dlg.vScroll.visible = false
					drawTextAt(dc, g.fontUI, tr("bm_none", "Sin marcadores todavía. Pulsa 'Guardar marcador'."),
						rc.Left+12, rc.Top+34, rc.Right-12, rc.Top+62, th.Muted.r, th.Muted.g, th.Muted.b, gDTLeft|gDTVCenter|gDTSingleLine)
				} else {
					for i := 0; i < visRows; i++ {
						idx := dlg.scroll + i
						if idx < 0 || idx >= len(g.bookmarks) {
							break
						}
						bm := g.bookmarks[idx]
						ry := rc.Top + 26 + int32(i)*rowH
						if ry+rowH > rc.Bottom-1 {
							break
						}
						if idx == dlg.selIdx {
							selBg := blendRGB(th.Panel, th.Accent, 0.25)
							fillSolidRect(dc, rc.Left+2, ry, contentR, ry+rowH-1, selBg.r, selBg.g, selBg.b)
						} else if i%2 == 1 {
							alt := blendRGB(th.Panel, th.Surface, 0.40)
							fillSolidRect(dc, rc.Left+2, ry, contentR, ry+rowH-1, alt.r, alt.g, alt.b)
						}
						lbl := bm.Label
						if len([]rune(lbl)) > 20 {
							lbl = string([]rune(lbl)[:19]) + "…"
						}
						line := fmt.Sprintf("0x%06X   | %-20s | %s", bm.Addr, lbl, bm.Note)
						drawTextAt(dc, g.fontMono, line,
							rc.Left+8, ry, contentR-4, ry+rowH, th.Text.r, th.Text.g, th.Text.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000)
					}
					if needSB {
						dlg.vScroll.Draw(dc, rc.Right-15, rc.Top+25, rc.Right-1, rc.Bottom-1, dlg.scroll, visRows, len(g.bookmarks))
					} else {
						dlg.vScroll.visible = false
					}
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
		if handled, newPos := dlg.vScroll.OnMouseMove(y); handled {
			if newPos != dlg.scroll {
				dlg.scroll = newPos
				fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			}
			return 0
		}
	case gWMLButtonUp:
		if dlg.vScroll.OnLButtonUp() {
			fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			return 0
		}
	case 0x020A: // WM_MOUSEWHEEL
		delta := int16((wParam >> 16) & 0xFFFF)
		visRows := dlg.visibleRows()
		next := dlg.scroll
		if delta > 0 {
			next -= 3
		} else if delta < 0 {
			next += 3
		}
		next = clampScrollPos(next, visRows, len(g.bookmarks))
		if next != dlg.scroll {
			dlg.scroll = next
			fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
		}
		return 0
	case gWMLButtonDown:
		x := int32(int16(lParam & 0xFFFF))
		y := int32(int16((lParam >> 16) & 0xFFFF))
		if handled, newPos := dlg.vScroll.OnLButtonDown(hwnd, x, y); handled {
			dlg.scroll = newPos
			fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			return 0
		}
		rc := dlg.listRect
		contentR := rc.Right
		if dlg.vScroll.visible {
			contentR = dlg.vScroll.rect.Left
		}
		if x >= rc.Left && x < contentR && y >= rc.Top+26 && y <= rc.Bottom {
			idx := dlg.scroll + int((y-(rc.Top+26))/24)
			if idx >= 0 && idx < len(g.bookmarks) {
				dlg.selIdx = idx
				bm := g.bookmarks[idx]
				setCtrlText(dlg.edtAddr, fmt.Sprintf("0x%06X", bm.Addr))
				setCtrlText(dlg.edtLbl, bm.Label)
				setCtrlText(dlg.edtNote, bm.Note)
				fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			}
		}
		return 0
	case gWMLButtonDbl:
		if dlg.selIdx >= 0 && dlg.selIdx < len(g.bookmarks) {
			g.irADireccionGUI(g.bookmarks[dlg.selIdx].Addr)
			fnDestroyWindow.Call(uintptr(hwnd))
		}
		return 0
	case gWMCommand:
		id := wParam & 0xFFFF
		switch id {
		case idBmBtnAdd:
			base := g.hexOriginAddr()
			total := uint64(g.img.TotalBytes())
			cur, _ := g.direccionCursorActual()
			addr, err := parsearDireccionGoto(getCtrlText(dlg.edtAddr), cur, base, total)
			if err != nil {
				g.actualizarTituloYEstado(tr("bm_addr_err", "Dirección inválida para marcador."))
				return 0
			}
			dlg.selIdx = g.agregarOActualizarBookmark(addr, getCtrlText(dlg.edtLbl), getCtrlText(dlg.edtNote))
			g.actualizarTituloYEstado(fmt.Sprintf(tr("st_bm_saved", "Marcador guardado en %s"), g.formatDispAddr(addr)))
			fnInvalidateRect.Call(uintptr(hwnd), 0, 1)
			return 0
		case idBmBtnJump:
			if dlg.selIdx >= 0 && dlg.selIdx < len(g.bookmarks) {
				g.irADireccionGUI(g.bookmarks[dlg.selIdx].Addr)
				fnDestroyWindow.Call(uintptr(hwnd))
			}
			return 0
		case idBmBtnDel:
			if g.eliminarBookmarkEn(dlg.selIdx) {
				if dlg.selIdx >= len(g.bookmarks) {
					dlg.selIdx = len(g.bookmarks) - 1
				}
				fnInvalidateRect.Call(uintptr(hwnd), 0, 1)
			}
			return 0
		case idBmBtnCls:
			fnDestroyWindow.Call(uintptr(hwnd))
			return 0
		}
	case gWMClose:
		fnDestroyWindow.Call(uintptr(hwnd))
		return 0
	case gWMDestroy:
		activeBookmarksDlg = nil
		return 0
	}
	r, _, _ := fnDefWindowProcW.Call(uintptr(hwnd), uintptr(msg), wParam, lParam)
	return r
}

// abrirDialogoIrADireccion abre el diálogo oscuro Go-to-Address (Ctrl+G) con soporte absoluto,
// relativo (+Offset / -Offset desde el cursor) y salto directo a EOF.
func (g *guiAppState) abrirDialogoIrADireccion() {
	if g.img == nil {
		g.actualizarTituloYEstado(tr("st_open_bin_first", "Open a main binary (Ctrl+B) first."))
		return
	}
	if activeGotoDlg != nil && activeGotoDlg.hwnd != 0 {
		fnShowWindow.Call(uintptr(activeGotoDlg.hwnd), 9) // SW_RESTORE
		fnSetFocus.Call(uintptr(activeGotoDlg.edtExpr))
		return
	}
	cls := utf16Ptr("BinolsGotoDlgClass")
	hCur, _, _ := fnLoadCursorW.Call(0, gIDCArrow)
	hIconBig, hIconSm := crearIconosPikachu()
	wc := gWndClassExW{
		cbSize:        uint32(unsafe.Sizeof(gWndClassExW{})),
		lpfnWndProc:   syscall.NewCallback(gotoDlgWndProc),
		hInstance:     g.hInst,
		hIcon:         hIconBig,
		hCursor:       syscall.Handle(hCur),
		hbrBackground: g.brushBg,
		lpszClassName: cls,
		hIconSm:       hIconSm,
	}
	fnRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	curAddr, _ := g.direccionCursorActual()
	base := g.hexOriginAddr()
	eofAddr := base
	if tb := uint64(g.img.TotalBytes()); tb > 0 {
		eofAddr = base + tb - 1
	}

	dlg := &gotoDialogState{parent: g}
	activeGotoDlg = dlg

	const gotoStyle = uint32(0x10C80000)
	dlgW, dlgH := ajustarTamanoVentanaCliente(456, 180, gotoStyle, 0)
	px, py := centrarVentanaSobrePadre(g.hwnd, dlgW, dlgH)

	hwnd, _, _ := fnCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(cls)),
		uintptr(unsafe.Pointer(utf16Ptr("Binols 7.3.2 — "+tr("goto_dlg_title", "Ir a dirección")))),
		uintptr(gotoStyle),
		uintptr(px), uintptr(py), uintptr(dlgW), uintptr(dlgH),
		uintptr(g.hwnd), 0, uintptr(g.hInst), 0,
	)
	if hwnd == 0 {
		activeGotoDlg = nil
		return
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

	mkLbl(tr("goto_expr_lbl", "Dirección / +Offset:"), 16, 20, 174, 24)
	ed, _, _ := fnCreateWindowExW.Call(0,
		uintptr(unsafe.Pointer(utf16Ptr("EDIT"))),
		uintptr(unsafe.Pointer(utf16Ptr(fmt.Sprintf("0x%06X", curAddr)))),
		gWSChild|gWSVisible|gWSTabStop|gWSBorder|gESAutoHScroll,
		196, 16, 244, 26,
		uintptr(dlg.hwnd), idGoEdtExpr, uintptr(g.hInst), 0)
	fnSendMessageW.Call(ed, gWMSetFont, uintptr(g.fontMono), 1)
	dlg.edtExpr = syscall.Handle(ed)

	infoTxt := fmt.Sprintf(tr("goto_info_fmt", "Cursor: 0x%06X  |  Rango: 0x%06X..0x%06X"), curAddr, base, eofAddr)
	dlg.lblInfo = mkLbl(infoTxt, 16, 54, 424, 22)
	mkLbl(tr("goto_hint", "Ejemplos: 0x1A200 (absoluta), +0x100 o -0x20 (relativa), EOF."), 16, 80, 424, 42)

	dlg.btnEOF = mkBtn(tr("goto_btn_eof", "Ir a EOF"), 16, 134, 120, 30, idGoBtnEOF)
	dlg.btnCur = mkBtn(tr("goto_btn_rel", "+0x100"), 144, 134, 100, 30, idGoBtnCur)
	dlg.btnGo = mkBtn(tr("goto_btn_go", "Saltar"), 254, 134, 90, 30, idGoBtnGo)
	dlg.btnClose = mkBtn(tr("btn_close", "Cerrar"), 350, 134, 90, 30, idGoBtnCls)

	fnShowWindow.Call(uintptr(dlg.hwnd), gSWShow)
	fnUpdateWindow.Call(uintptr(dlg.hwnd))
	fnSetFocus.Call(uintptr(dlg.edtExpr))
	fnSendMessageW.Call(uintptr(dlg.edtExpr), gEMSetSel, 0, ^uintptr(0))
}

func gotoDlgWndProc(hwnd syscall.Handle, msg uint32, wParam, lParam uintptr) uintptr {
	dlg := activeGotoDlg
	if dlg == nil || dlg.hwnd != hwnd {
		r, _, _ := fnDefWindowProcW.Call(uintptr(hwnd), uintptr(msg), wParam, lParam)
		return r
	}
	g := dlg.parent
	switch msg {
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
			dibujarBotonDialogoOscuro(dis, dis.ctlID == idGoBtnGo, false, g.fontUI)
			return 1
		}
	case gWMCommand:
		id := wParam & 0xFFFF
		switch id {
		case idGoBtnEOF:
			setCtrlText(dlg.edtExpr, "EOF")
			base := g.hexOriginAddr()
			total := uint64(g.img.TotalBytes())
			if total > 0 {
				g.irADireccionGUI(base + total - 1)
			}
			fnDestroyWindow.Call(uintptr(hwnd))
			return 0
		case idGoBtnCur:
			setCtrlText(dlg.edtExpr, "+0x100")
			fnSetFocus.Call(uintptr(dlg.edtExpr))
			return 0
		case idGoBtnGo:
			base := g.hexOriginAddr()
			total := uint64(g.img.TotalBytes())
			cur, _ := g.direccionCursorActual()
			target, err := parsearDireccionGoto(getCtrlText(dlg.edtExpr), cur, base, total)
			if err != nil {
				g.actualizarTituloYEstado(tr("goto_err", "Dirección inválida. Usa hex (0x1A00), +0x100, -0x20 o EOF."))
				return 0
			}
			g.irADireccionGUI(target)
			fnDestroyWindow.Call(uintptr(hwnd))
			return 0
		case idGoBtnCls:
			fnDestroyWindow.Call(uintptr(hwnd))
			return 0
		}
	case gWMClose:
		fnDestroyWindow.Call(uintptr(hwnd))
		return 0
	case gWMDestroy:
		activeGotoDlg = nil
		return 0
	}
	r, _, _ := fnDefWindowProcW.Call(uintptr(hwnd), uintptr(msg), wParam, lParam)
	return r
}
