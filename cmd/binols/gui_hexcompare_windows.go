//go:build windows

// Universal Dual-Source Hex Compare & Multi-ROM Project Linking dialog (Ctrl+Alt+H):
//   - Compare any two sources (Original, Active Live Memory, .bproj Branch/Version,
//     Linked ROM, or external .bin/.hex/.s19 file) using 64-bit word-stride scanning.
//   - Interactive top Diff-Density Overview Strip (red heat density + green defined maps
//     + cyan viewport cursor with click/drag navigation).
//   - 1-click ROM Linking into .bproj v2 with automatic per-map offset realignment.
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"unsafe"

	"binols"
)

const (
	idMenuHexCompare = 1602

	idHcBtnSrcA    = 3841
	idHcBtnSrcB    = 3842
	idHcEdtOffset  = 3843
	idHcBtnAutoOff = 3844
	idHcBtnLinkROM = 3845
	idHcBtnPrev    = 3846
	idHcBtnNext    = 3847
	idHcBtnJump    = 3848
	idHcBtnClose   = 3849

	idHcPopSrcABase = 4200 // 4200..4279
	idHcPopSrcBBase = 4300 // 4300..4379
)

type hexCompareSource struct {
	Kind       string // "live" | "orig" | "ver" | "linked" | "file"
	Label      string
	VerIdx     int
	LinkedIdx  int
	FilePath   string
	Bytes      []byte
	AutoOffset int64
}

type hexCompareDialogState struct {
	parent   *guiAppState
	hwnd     syscall.Handle
	lblSrcA  syscall.Handle
	btnSrcA  syscall.Handle
	lblSrcB  syscall.Handle
	btnSrcB  syscall.Handle
	lblOff   syscall.Handle
	edtOff   syscall.Handle
	btnAuto  syscall.Handle
	btnLink  syscall.Handle
	btnPrev  syscall.Handle
	btnNext  syscall.Handle
	btnJump  syscall.Handle
	btnClose syscall.Handle

	sources     []hexCompareSource
	idxA        int
	idxB        int
	result      binols.HexCompareResult
	densityRect gRect
	listRect    gRect
	selSpan     int
	scroll      int
	dragDensity bool
	vScroll     darkVScrollBar
}

var activeHexCompareDlg *hexCompareDialogState

// cargarBytesROMExterna lee un archivo binario (.bin/.hex/.s19) para comparación o enlace ROM.
func cargarBytesROMExterna(ruta string) ([]byte, error) {
	img, _, err := binols.LeerImagenConFormato(ruta)
	if err == nil && img != nil && img.TotalBytes() > 0 {
		return img.ABin(), nil
	}
	return os.ReadFile(ruta)
}

func (g *guiAppState) abrirDialogoComparadorHex() {
	g.abrirDialogoComparadorHexInterno(-1, -1)
}

func (g *guiAppState) abrirDialogoComparadorHexVersiones(verA, verB int) {
	g.abrirDialogoComparadorHexInterno(verA, verB)
}

func (g *guiAppState) abrirDialogoComparadorHexInterno(verA, verB int) {
	if g.img == nil || len(g.imgOrig) == 0 {
		g.actualizarTituloYEstado(tr("st_open_bin_first", "Open a main binary (Ctrl+B) first."))
		return
	}
	if activeHexCompareDlg != nil && activeHexCompareDlg.hwnd != 0 {
		activeHexCompareDlg.rebuildSources()
		if verA >= 0 && verB >= 0 {
			activeHexCompareDlg.selectVersionPair(verA, verB)
		}
		activeHexCompareDlg.recompute()
		fnShowWindow.Call(uintptr(activeHexCompareDlg.hwnd), 9) // SW_RESTORE
		fnSetFocus.Call(uintptr(activeHexCompareDlg.hwnd))
		return
	}
	g.asegurarProyectoInicializado()

	cls := utf16Ptr("BinolsHexCompareDlgClass")
	hCur, _, _ := fnLoadCursorW.Call(0, gIDCArrow)
	hIconBig, hIconSm := crearIconosPikachu()
	wc := gWndClassExW{
		cbSize:        uint32(unsafe.Sizeof(gWndClassExW{})),
		style:         0x0008, // CS_DBLCLKS
		lpfnWndProc:   syscall.NewCallback(hexCompareDlgWndProc),
		hInstance:     g.hInst,
		hIcon:         hIconBig,
		hCursor:       syscall.Handle(hCur),
		hbrBackground: g.brushBg,
		lpszClassName: cls,
		hIconSm:       hIconSm,
	}
	fnRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	dlg := &hexCompareDialogState{
		parent:  g,
		idxA:    0,
		idxB:    1,
		selSpan: 0,
	}
	dlg.rebuildSources()
	if verA >= 0 && verB >= 0 {
		dlg.selectVersionPair(verA, verB)
	}
	activeHexCompareDlg = dlg

	style := uint32(gWSOverlappedWindow | gWSVisible | gWSClipChildren)
	dlgW, dlgH := ajustarTamanoVentanaCliente(760, 510, style, 0)
	px, py := centrarVentanaSobrePadre(g.hwnd, dlgW, dlgH)

	hwnd, _, _ := fnCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(cls)),
		uintptr(unsafe.Pointer(utf16Ptr("Binols 7.3.2 — "+tr("hc_dlg_title", "Comparador Hex Universal & ROM Linking")))),
		uintptr(style),
		uintptr(px), uintptr(py), uintptr(dlgW), uintptr(dlgH),
		uintptr(g.hwnd), 0, uintptr(g.hInst), 0,
	)
	if hwnd == 0 {
		activeHexCompareDlg = nil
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

	dlg.lblSrcA = mkLbl(tr("hc_src_a", "Fuente A:"), 16, 18, 98, 22)
	dlg.btnSrcA = mkBtn("", 118, 13, 250, 28, idHcBtnSrcA)

	dlg.lblSrcB = mkLbl(tr("hc_src_b", "Fuente B:"), 384, 18, 98, 22)
	dlg.btnSrcB = mkBtn("", 486, 13, 258, 28, idHcBtnSrcB)

	dlg.lblOff = mkLbl(tr("hc_offset_lbl", "Offset B:"), 16, 54, 98, 22)
	dlg.edtOff = mkEdt("+0", 110, 50, 102, 26, idHcEdtOffset)
	dlg.btnAuto = mkBtn(tr("hc_btn_auto_off", "Auto-offset"), 214, 49, 118, 28, idHcBtnAutoOff)
	dlg.btnLink = mkBtn(tr("hc_btn_link_rom", "Enlazar ROM..."), 340, 49, 152, 28, idHcBtnLinkROM)
	dlg.btnPrev = mkBtn("◀ Prev", 500, 49, 76, 28, idHcBtnPrev)
	dlg.btnNext = mkBtn("Next ▶", 582, 49, 76, 28, idHcBtnNext)

	dlg.btnJump = mkBtn(tr("hc_btn_jump", "Ir en Hexdump"), 466, 466, 156, 30, idHcBtnJump)
	dlg.btnClose = mkBtn(tr("btn_close", "Cerrar"), 630, 466, 114, 30, idHcBtnClose)

	dlg.syncSourceLabels()
	dlg.recompute()
	dlg.relayout()
	fnShowWindow.Call(uintptr(dlg.hwnd), gSWShow)
	fnUpdateWindow.Call(uintptr(dlg.hwnd))
}

func (dlg *hexCompareDialogState) rebuildSources() {
	g := dlg.parent
	if g == nil || g.img == nil {
		return
	}
	var srcs []hexCompareSource
	srcs = append(srcs, hexCompareSource{
		Kind:  "orig",
		Label: "Original (Stock)",
		Bytes: append([]byte(nil), g.imgOrig...),
	})
	srcs = append(srcs, hexCompareSource{
		Kind:  "live",
		Label: tr("hc_src_live", "Activa (Memoria en vivo)"),
		Bytes: g.img.ABin(),
	})
	if g.proyecto != nil {
		for i, v := range g.proyecto.Versions {
			if b, err := g.proyecto.ReconstruirVersion(i); err == nil {
				srcs = append(srcs, hexCompareSource{
					Kind:   "ver",
					Label:  fmt.Sprintf("[%s] %s (%d B)", v.ID, v.Name, v.DiffCount),
					VerIdx: i,
					Bytes:  b,
				})
			}
		}
		for i, lr := range g.proyecto.LinkedROMs {
			if lr.FilePath != "" {
				if b, err := cargarBytesROMExterna(lr.FilePath); err == nil && len(b) > 0 {
					srcs = append(srcs, hexCompareSource{
						Kind:       "linked",
						Label:      fmt.Sprintf("[ROM] %s (%.1f%%)", lr.Name, lr.SimilarityPct),
						LinkedIdx:  i,
						FilePath:   lr.FilePath,
						Bytes:      b,
						AutoOffset: lr.GlobalOffset,
					})
				}
			}
		}
	}
	// Conservar fuentes de archivo externo cargadas ad-hoc en el diálogo actual
	for _, old := range dlg.sources {
		if old.Kind == "file" && len(old.Bytes) > 0 {
			srcs = append(srcs, old)
		}
	}
	dlg.sources = srcs
	if dlg.idxA < 0 || dlg.idxA >= len(srcs) {
		dlg.idxA = 0
	}
	if dlg.idxB < 0 || dlg.idxB >= len(srcs) {
		if len(srcs) > 1 {
			dlg.idxB = 1
		} else {
			dlg.idxB = 0
		}
	}
}

func (dlg *hexCompareDialogState) selectVersionPair(verA, verB int) {
	for i, s := range dlg.sources {
		if s.Kind == "ver" && s.VerIdx == verA {
			dlg.idxA = i
		}
		if s.Kind == "ver" && s.VerIdx == verB {
			dlg.idxB = i
		}
	}
}

func (dlg *hexCompareDialogState) syncSourceLabels() {
	if dlg.idxA >= 0 && dlg.idxA < len(dlg.sources) && dlg.btnSrcA != 0 {
		setCtrlText(dlg.btnSrcA, dlg.sources[dlg.idxA].Label+" ▾")
	}
	if dlg.idxB >= 0 && dlg.idxB < len(dlg.sources) && dlg.btnSrcB != 0 {
		setCtrlText(dlg.btnSrcB, dlg.sources[dlg.idxB].Label+" ▾")
	}
}

func parseSignedOffsetExpr(s string) int64 {
	s = strings.TrimSpace(s)
	if s == "" || s == "0" || s == "+0" || s == "-0" {
		return 0
	}
	neg := false
	if strings.HasPrefix(s, "-") {
		neg = true
		s = strings.TrimSpace(s[1:])
	} else if strings.HasPrefix(s, "+") {
		s = strings.TrimSpace(s[1:])
	}
	var val uint64
	var err error
	if strings.HasPrefix(s, "0x") || strings.HasPrefix(s, "0X") {
		val, err = strconv.ParseUint(s[2:], 16, 63)
	} else {
		val, err = strconv.ParseUint(s, 10, 63)
		if err != nil {
			val, err = strconv.ParseUint(s, 16, 63)
		}
	}
	if err != nil {
		return 0
	}
	if neg {
		return -int64(val)
	}
	return int64(val)
}

func (dlg *hexCompareDialogState) recompute() {
	if dlg == nil || dlg.parent == nil || len(dlg.sources) == 0 {
		return
	}
	// Refrescar bytes en vivo si alguna fuente es "live"
	for i := range dlg.sources {
		if dlg.sources[i].Kind == "live" && dlg.parent.img != nil {
			dlg.sources[i].Bytes = dlg.parent.img.ABin()
		}
	}
	a := dlg.sources[dlg.idxA].Bytes
	b := dlg.sources[dlg.idxB].Bytes
	off := parseSignedOffsetExpr(getCtrlText(dlg.edtOff))
	dlg.result = binols.CompararFuentesHex64(a, b, dlg.parent.hexOriginAddr(), off, dlg.parent.ecu, 256)
	if dlg.selSpan >= len(dlg.result.Spans) {
		dlg.selSpan = len(dlg.result.Spans) - 1
	}
	if dlg.selSpan < 0 && len(dlg.result.Spans) > 0 {
		dlg.selSpan = 0
	}
	dlg.scroll = clampScrollPos(dlg.scroll, dlg.visibleRows(), len(dlg.result.Spans))
	if dlg.hwnd != 0 {
		fnInvalidateRect.Call(uintptr(dlg.hwnd), 0, 0)
	}
}

func (dlg *hexCompareDialogState) enlazarROMExterna(assignToB bool) {
	g := dlg.parent
	if g == nil || g.img == nil {
		return
	}
	flt := makeFilterUTF16(tr("flt_ecu_bin", "ECU Binary (*.bin;*.mpc;*.fls;*.bak;*.ori;*.mod;*.epr;*.dec;*.read;*.hex;*.s19)"), "*.bin;*.mpc;*.fls;*.bak;*.ori;*.mod;*.epr;*.dec;*.read;*.hex;*.s19", tr("flt_all", "All Files (*.*)"), "*.*")
	ruta, ok := dialogAbrirArchivo(dlg.hwnd, tr("hc_pick_rom_title", "Seleccionar ROM externa para enlazar / comparar"), flt)
	if !ok || ruta == "" {
		return
	}
	raw, err := cargarBytesROMExterna(ruta)
	if err != nil || len(raw) == 0 {
		g.actualizarTituloYEstado(tr("st_no_bin", "No binary loaded."))
		return
	}
	g.asegurarProyectoInicializado()
	entry := binols.VincularROMAlProyecto(g.imgOrig, g.hexOriginAddr(), g.ecu, filepath.Base(ruta), ruta, raw)
	// Evitar duplicar por SHA256
	replaced := false
	for i := range g.proyecto.LinkedROMs {
		if g.proyecto.LinkedROMs[i].SHA256 == entry.SHA256 {
			g.proyecto.LinkedROMs[i] = entry
			replaced = true
			break
		}
	}
	if !replaced {
		g.proyecto.LinkedROMs = append(g.proyecto.LinkedROMs, entry)
	}
	g.programarAutosave()

	dlg.rebuildSources()
	if assignToB {
		for i, s := range dlg.sources {
			if s.Kind == "linked" && s.FilePath == ruta {
				dlg.idxB = i
				setCtrlText(dlg.edtOff, fmt.Sprintf("%+d", entry.GlobalOffset))
				break
			}
		}
	}
	dlg.syncSourceLabels()
	dlg.recompute()
	g.actualizarTituloYEstado(fmt.Sprintf(tr("st_rom_linked", "ROM enlazada: %s (similitud %.2f%%, offset %+d B, %d mapas realineados)"),
		entry.Name, entry.SimilarityPct, entry.GlobalOffset, len(entry.MapOffsets)))
}

func (dlg *hexCompareDialogState) abrirPopupFuente(isB bool) {
	if dlg == nil || dlg.parent == nil {
		return
	}
	base := uintptr(idHcPopSrcABase)
	anchor := dlg.btnSrcA
	cur := dlg.idxA
	if isB {
		base = idHcPopSrcBBase
		anchor = dlg.btnSrcB
		cur = dlg.idxB
	}
	items := make([]darkMenuItem, 0, len(dlg.sources)+2)
	for i, s := range dlg.sources {
		if i >= 75 {
			break
		}
		items = append(items, darkMenuItem{
			id:      base + uintptr(i),
			label:   s.Label,
			checked: i == cur,
		})
	}
	items = append(items,
		darkMenuItem{isSep: true},
		darkMenuItem{id: base + 78, label: "+ " + tr("hc_btn_link_rom", "Enlazar ROM...")},
	)
	dlg.parent.mostrarPopupOscuroDialogo(dlg.hwnd, anchor, uint32(base), items)
}

func (dlg *hexCompareDialogState) jumpDensityAtX(x int32) {
	dr := dlg.densityRect
	if dr.Right <= dr.Left+8 || len(dlg.result.Spans) == 0 || dlg.result.OverlapBytes <= 0 {
		return
	}
	ratio := float64(x-dr.Left) / float64(dr.Right-dr.Left)
	if ratio < 0 {
		ratio = 0
	}
	if ratio > 1 {
		ratio = 1
	}
	targetAddr := dlg.parent.hexOriginAddr() + uint64(ratio*float64(dlg.result.OverlapBytes))
	bestIdx := 0
	bestDist := ^uint64(0)
	for i, sp := range dlg.result.Spans {
		var d uint64
		if sp.AddrA > targetAddr {
			d = sp.AddrA - targetAddr
		} else {
			d = targetAddr - sp.AddrA
		}
		if d < bestDist {
			bestDist = d
			bestIdx = i
		}
	}
	dlg.selSpan = bestIdx
	vis := dlg.visibleRows()
	dlg.scroll = clampScrollPos(bestIdx-vis/2, vis, len(dlg.result.Spans))
	fnInvalidateRect.Call(uintptr(dlg.hwnd), 0, 0)
}

func (dlg *hexCompareDialogState) visibleRows() int {
	vis := int((dlg.listRect.Bottom - (dlg.listRect.Top + 26)) / 24)
	if vis < 1 {
		vis = 1
	}
	return vis
}

func (dlg *hexCompareDialogState) relayout() {
	if dlg == nil || dlg.hwnd == 0 {
		return
	}
	var rc gRect
	fnGetClientRect.Call(uintptr(dlg.hwnd), uintptr(unsafe.Pointer(&rc)))
	cw := rc.Right - rc.Left
	ch := rc.Bottom - rc.Top
	if cw < 560 || ch < 360 {
		return
	}
	const pad = int32(16)
	halfW := (cw - 2*pad - 16) / 2
	lblW := int32(98)
	btnW := halfW - lblW - 4
	if btnW < 120 {
		btnW = 120
	}
	fnMoveWindow.Call(uintptr(dlg.lblSrcA), uintptr(pad), 18, uintptr(lblW), 22, 1)
	fnMoveWindow.Call(uintptr(dlg.btnSrcA), uintptr(pad+lblW+4), 13, uintptr(btnW), 28, 1)

	rightX := pad + halfW + 16
	fnMoveWindow.Call(uintptr(dlg.lblSrcB), uintptr(rightX), 18, uintptr(lblW), 22, 1)
	fnMoveWindow.Call(uintptr(dlg.btnSrcB), uintptr(rightX+lblW+4), 13, uintptr(cw-pad-(rightX+lblW+4)), 28, 1)

	fnMoveWindow.Call(uintptr(dlg.lblOff), uintptr(pad), 53, uintptr(lblW), 22, 1)
	fnMoveWindow.Call(uintptr(dlg.edtOff), uintptr(pad+lblW+4), 49, 102, 26, 1)
	fnMoveWindow.Call(uintptr(dlg.btnAuto), uintptr(pad+lblW+112), 48, 118, 28, 1)
	fnMoveWindow.Call(uintptr(dlg.btnLink), uintptr(pad+lblW+236), 48, 152, 28, 1)
	fnMoveWindow.Call(uintptr(dlg.btnNext), uintptr(cw-pad-76), 48, 76, 28, 1)
	fnMoveWindow.Call(uintptr(dlg.btnPrev), uintptr(cw-pad-76-6-76), 48, 76, 28, 1)

	dlg.densityRect = gRect{Left: pad, Top: 86, Right: cw - pad, Bottom: 132}

	footY := ch - 44
	fnMoveWindow.Call(uintptr(dlg.btnClose), uintptr(cw-pad-114), uintptr(footY), 114, 30, 1)
	fnMoveWindow.Call(uintptr(dlg.btnJump), uintptr(cw-pad-114-8-160), uintptr(footY), 160, 30, 1)

	listBot := footY - 10
	if listBot < 220 {
		listBot = 220
	}
	dlg.listRect = gRect{Left: pad, Top: 140, Right: cw - pad, Bottom: listBot}
	dlg.scroll = clampScrollPos(dlg.scroll, dlg.visibleRows(), len(dlg.result.Spans))
	fnInvalidateRect.Call(uintptr(dlg.hwnd), 0, 0)
}

func hexCompareDlgWndProc(hwnd syscall.Handle, msg uint32, wParam, lParam uintptr) uintptr {
	dlg := activeHexCompareDlg
	if dlg == nil || dlg.hwnd != hwnd {
		r, _, _ := fnDefWindowProcW.Call(uintptr(hwnd), uintptr(msg), wParam, lParam)
		return r
	}
	g := dlg.parent
	switch msg {
	case gWMGetMinMaxInfo:
		if lParam != 0 {
			mmi := (*aiMinMaxInfo)(ptrFromLParam(lParam))
			mmi.MinTrackSize.X = 640
			mmi.MinTrackSize.Y = 400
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
			dibujarBotonDialogoOscuro(dis, dis.ctlID == idHcBtnJump || dis.ctlID == idHcBtnLinkROM, false, g.fontUI)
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

				// 1) Tira superior interactiva de densidad de diferencias (rojo calor + verde mapas + cursor cian)
				dr := dlg.densityRect
				fillSolidRect(dc, dr.Left, dr.Top, dr.Right, dr.Bottom, darkenRGB(th.Panel, 0.15).r, darkenRGB(th.Panel, 0.15).g, darkenRGB(th.Panel, 0.15).b)
				frameSolidRect(dc, dr.Left, dr.Top, dr.Right, dr.Bottom, th.Border.r, th.Border.g, th.Border.b)
				barW := dr.Right - dr.Left - 4
				barTop := dr.Top + 16
				barBot := dr.Bottom - 3
				if barW > 16 && barBot > barTop {
					// Bandas verdes sutiles de mapas definidos
					if g.ecu != nil && dlg.result.OverlapBytes > 0 {
						baseA := g.hexOriginAddr()
						for i := range g.ecu.Caracteristicas {
							c := &g.ecu.Caracteristicas[i]
							if c.Address == nil {
								continue
							}
							off, ok := g.ecu.ResolverDireccion(g.img, *c.Address)
							if !ok || off < baseA {
								continue
							}
							rel := int(off - baseA)
							if rel >= dlg.result.OverlapBytes {
								continue
							}
							cells := 1
							for _, dm := range c.Dims {
								if dm > 0 {
									cells *= dm
								}
							}
							sz := c.Format.Tamano()
							if sz <= 0 {
								sz = 1
							}
							x1 := dr.Left + 2 + int32(int64(rel)*int64(barW)/int64(dlg.result.OverlapBytes))
							x2 := dr.Left + 2 + int32(int64(rel+cells*sz)*int64(barW)/int64(dlg.result.OverlapBytes))
							if x2 <= x1 {
								x2 = x1 + 1
							}
							if x2 > dr.Right-2 {
								x2 = dr.Right - 2
							}
							fillSolidRect(dc, x1, barTop, x2, barBot, 0x11, 0x38, 0x26)
						}
					}
					// Barras rojas/naranjas de densidad de diferencias
					nb := len(dlg.result.Density)
					for bi, dv := range dlg.result.Density {
						if dv <= 0 {
							continue
						}
						x1 := dr.Left + 2 + int32(bi)*barW/int32(nb)
						x2 := dr.Left + 2 + int32(bi+1)*barW/int32(nb)
						if x2 <= x1 {
							x2 = x1 + 1
						}
						bh := int32(float64(barBot-barTop) * dv)
						if bh < 3 {
							bh = 3
						}
						col := blendRGB(rgbColor{0xF9, 0x73, 0x16}, rgbColor{0xEF, 0x44, 0x44}, dv)
						fillSolidRect(dc, x1, barBot-bh, x2, barBot, col.r, col.g, col.b)
					}
					// Cursor cian sobre el bloque seleccionado
					if dlg.selSpan >= 0 && dlg.selSpan < len(dlg.result.Spans) && dlg.result.OverlapBytes > 0 {
						sp := dlg.result.Spans[dlg.selSpan]
						baseA := g.hexOriginAddr()
						if sp.AddrA >= baseA {
							cx := dr.Left + 2 + int32(int64(sp.AddrA-baseA)*int64(barW)/int64(dlg.result.OverlapBytes))
							if cx >= dr.Left+2 && cx < dr.Right-2 {
								fillSolidRect(dc, cx-1, barTop-2, cx+2, barBot+1, 0x38, 0xBD, 0xF8)
							}
						}
					}
				}
				densHdr := fmt.Sprintf(tr("hc_density_hdr", "Mapa de densidad Diff: %.2f%% idéntico  |  %d B distintos en %d bloque(s)  |  Offset %+d"),
					dlg.result.SimilarityPct, dlg.result.DiffBytes, len(dlg.result.Spans), dlg.result.OffsetB)
				drawTextAt(dc, g.fontUI, densHdr, dr.Left+8, dr.Top+1, dr.Right-8, dr.Top+16, th.Muted.r, th.Muted.g, th.Muted.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000)

				// 2) Tabla sincronizada de bloques Diff
				rc := dlg.listRect
				fillSolidRect(dc, rc.Left, rc.Top, rc.Right, rc.Bottom, th.Panel.r, th.Panel.g, th.Panel.b)
				frameSolidRect(dc, rc.Left, rc.Top, rc.Right, rc.Bottom, th.Border.r, th.Border.g, th.Border.b)
				fillSolidRect(dc, rc.Left+1, rc.Top+1, rc.Right-1, rc.Top+24, th.Surface.r, th.Surface.g, th.Surface.b)
				drawLine(dc, rc.Left+1, rc.Top+24, rc.Right-1, rc.Top+24, 1, th.Border.r, th.Border.g, th.Border.b)
				drawTextAt(dc, g.fontMono, tr("hc_list_hdr", "#    | Dir. A   | Dir. B   | Tam.  | Mapa               | Fuente A          -> Fuente B"),
					rc.Left+8, rc.Top+2, rc.Right-18, rc.Top+24, th.Muted.r, th.Muted.g, th.Muted.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000)

				spans := dlg.result.Spans
				rowH := int32(24)
				visRows := dlg.visibleRows()
				dlg.scroll = clampScrollPos(dlg.scroll, visRows, len(spans))
				needSB := len(spans) > visRows
				contentR := rc.Right - 2
				if needSB {
					contentR = rc.Right - 16
				}
				if len(spans) == 0 {
					dlg.vScroll.visible = false
					drawTextAt(dc, g.fontUI, tr("st_no_diff", "No binary differences found"),
						rc.Left+12, rc.Top+34, rc.Right-12, rc.Top+62, th.Muted.r, th.Muted.g, th.Muted.b, gDTLeft|gDTVCenter|gDTSingleLine)
				} else {
					for i := 0; i < visRows; i++ {
						idx := dlg.scroll + i
						if idx < 0 || idx >= len(spans) {
							break
						}
						sp := spans[idx]
						ry := rc.Top + 26 + int32(i)*rowH
						if ry+rowH > rc.Bottom-1 {
							break
						}
						if idx == dlg.selSpan {
							selBg := blendRGB(th.Panel, th.Accent, 0.25)
							fillSolidRect(dc, rc.Left+2, ry, contentR, ry+rowH-1, selBg.r, selBg.g, selBg.b)
						} else if i%2 == 1 {
							alt := blendRGB(th.Panel, th.Surface, 0.40)
							fillSolidRect(dc, rc.Left+2, ry, contentR, ry+rowH-1, alt.r, alt.g, alt.b)
						}
						mp := sp.MapName
						if mp == "" {
							mp = "—"
						} else if len([]rune(mp)) > 18 {
							mp = string([]rune(mp)[:17]) + "…"
						}
						sA := binols.FormatearMuestraHex(sp.SampleA, 5)
						sB := binols.FormatearMuestraHex(sp.SampleB, 5)
						line := fmt.Sprintf("%-4d | 0x%06X | 0x%06X | %-5d | %-18s | %-17s -> %s",
							idx+1, sp.AddrA, sp.AddrB, sp.Length, mp, sA, sB)
						drawTextAt(dc, g.fontMono, line,
							rc.Left+8, ry, contentR-4, ry+rowH, th.Text.r, th.Text.g, th.Text.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000)
					}
					if needSB {
						dlg.vScroll.Draw(dc, rc.Right-15, rc.Top+25, rc.Right-1, rc.Bottom-1, dlg.scroll, visRows, len(spans))
					} else {
						dlg.vScroll.visible = false
					}
				}

				linkedCnt := 0
				if g.proyecto != nil {
					linkedCnt = len(g.proyecto.LinkedROMs)
				}
				footTxt := fmt.Sprintf(tr("hc_linked_cnt", "ROMs enlazadas al proyecto: %d"), linkedCnt)
				drawTextAt(dc, g.fontUI, footTxt, 16, h-40, w-310, h-14, th.Muted.r, th.Muted.g, th.Muted.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000)

				fnBitBlt.Call(hdc, 0, 0, uintptr(w), uintptr(h), memDC, 0, 0, gSRCCOPY)
				fnSelectObject.Call(memDC, oldBmp)
				fnDeleteObject.Call(memBmp)
				fnDeleteDC.Call(memDC)
			}
			fnEndPaint.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&ps)))
		}
		return 0
	case gWMMouseMove:
		x := int32(int16(lParam & 0xFFFF))
		y := int32(int16((lParam >> 16) & 0xFFFF))
		if dlg.dragDensity {
			dlg.jumpDensityAtX(x)
			return 0
		}
		if handled, newPos := dlg.vScroll.OnMouseMove(y); handled && newPos != dlg.scroll {
			dlg.scroll = newPos
			fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			return 0
		}
	case gWMLButtonUp:
		if dlg.dragDensity {
			dlg.dragDensity = false
			fnReleaseCapture.Call()
			return 0
		}
		if dlg.vScroll.OnLButtonUp() {
			fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			return 0
		}
	case 0x020A: // WM_MOUSEWHEEL
		delta := int16((wParam >> 16) & 0xFFFF)
		next := dlg.scroll
		if delta > 0 {
			next -= 3
		} else if delta < 0 {
			next += 3
		}
		next = clampScrollPos(next, dlg.visibleRows(), len(dlg.result.Spans))
		if next != dlg.scroll {
			dlg.scroll = next
			fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
		}
		return 0
	case gWMLButtonDown:
		x := int32(int16(lParam & 0xFFFF))
		y := int32(int16((lParam >> 16) & 0xFFFF))
		dr := dlg.densityRect
		if x >= dr.Left && x <= dr.Right && y >= dr.Top && y <= dr.Bottom {
			dlg.dragDensity = true
			fnSetCapture.Call(uintptr(hwnd))
			dlg.jumpDensityAtX(x)
			return 0
		}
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
			if idx >= 0 && idx < len(dlg.result.Spans) {
				dlg.selSpan = idx
				fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			}
		}
		return 0
	case 0x0203: // WM_LBUTTONDBLCLK -> saltar en Hexdump / Mapa principal
		x := int32(int16(lParam & 0xFFFF))
		y := int32(int16((lParam >> 16) & 0xFFFF))
		rc := dlg.listRect
		if x >= rc.Left && x < rc.Right-16 && y >= rc.Top+26 && y <= rc.Bottom {
			idx := dlg.scroll + int((y-(rc.Top+26))/24)
			if idx >= 0 && idx < len(dlg.result.Spans) {
				dlg.selSpan = idx
				g.irADireccionGUI(dlg.result.Spans[idx].AddrA)
			}
		}
		return 0
	case gWMCommand:
		id := int(wParam & 0xFFFF)
		notif := int((wParam >> 16) & 0xFFFF)
		if id >= idHcPopSrcABase && id < idHcPopSrcABase+75 {
			idx := id - idHcPopSrcABase
			if idx >= 0 && idx < len(dlg.sources) {
				dlg.idxA = idx
				dlg.syncSourceLabels()
				dlg.recompute()
			}
			return 0
		}
		if id == idHcPopSrcABase+78 {
			dlg.enlazarROMExterna(false)
			return 0
		}
		if id >= idHcPopSrcBBase && id < idHcPopSrcBBase+75 {
			idx := id - idHcPopSrcBBase
			if idx >= 0 && idx < len(dlg.sources) {
				dlg.idxB = idx
				setCtrlText(dlg.edtOff, fmt.Sprintf("%+d", dlg.sources[idx].AutoOffset))
				dlg.syncSourceLabels()
				dlg.recompute()
			}
			return 0
		}
		if id == idHcPopSrcBBase+78 {
			dlg.enlazarROMExterna(true)
			return 0
		}
		switch id {
		case idHcEdtOffset:
			if notif == gENChange {
				dlg.recompute()
			}
			return 0
		case idHcBtnSrcA:
			dlg.abrirPopupFuente(false)
			return 0
		case idHcBtnSrcB:
			dlg.abrirPopupFuente(true)
			return 0
		case idHcBtnAutoOff:
			if dlg.idxA < len(dlg.sources) && dlg.idxB < len(dlg.sources) {
				off, _ := binols.EstimarOffsetGlobalROM(dlg.sources[dlg.idxA].Bytes, dlg.sources[dlg.idxB].Bytes)
				setCtrlText(dlg.edtOff, fmt.Sprintf("%+d", off))
				dlg.recompute()
			}
			return 0
		case idHcBtnLinkROM:
			dlg.enlazarROMExterna(true)
			return 0
		case idHcBtnPrev:
			if len(dlg.result.Spans) > 0 {
				dlg.selSpan--
				if dlg.selSpan < 0 {
					dlg.selSpan = len(dlg.result.Spans) - 1
				}
				vis := dlg.visibleRows()
				dlg.scroll = clampScrollPos(dlg.selSpan-vis/2, vis, len(dlg.result.Spans))
				fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			}
			return 0
		case idHcBtnNext:
			if len(dlg.result.Spans) > 0 {
				dlg.selSpan = (dlg.selSpan + 1) % len(dlg.result.Spans)
				vis := dlg.visibleRows()
				dlg.scroll = clampScrollPos(dlg.selSpan-vis/2, vis, len(dlg.result.Spans))
				fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			}
			return 0
		case idHcBtnJump:
			if dlg.selSpan >= 0 && dlg.selSpan < len(dlg.result.Spans) {
				g.irADireccionGUI(dlg.result.Spans[dlg.selSpan].AddrA)
			}
			return 0
		case idHcBtnClose:
			fnDestroyWindow.Call(uintptr(hwnd))
			return 0
		}
	case gWMDestroy:
		activeHexCompareDlg = nil
		return 0
	}
	r, _, _ := fnDefWindowProcW.Call(uintptr(hwnd), uintptr(msg), wParam, lParam)
	return r
}
