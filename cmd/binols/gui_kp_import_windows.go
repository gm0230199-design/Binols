//go:build windows

// Pro WinOLS Map Pack (.kp / .ols) Review & Selective Import Dialog for Binols 7.2.2:
//   - RomOverviewBar top strip: green = 2D Map, blue = 1D Curve, yellow = Scalar,
//     RED = out-of-range overflow against the active ROM!
//   - Live dual offset controls (Offset 1 + Offset 2) + Auto-offset calculator.
//   - Preserved folder grouping + individual checkboxes to merge maps into the active ECU
//     without ever modifying a single byte of the loaded ROM.
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"

	"binols"
)

const (
	idMenuKPImportPro = 1611

	idKpBtnPick   = 3981
	idKpEdtOff1   = 3982
	idKpEdtOff2   = 3983
	idKpBtnAuto   = 3984
	idKpBtnSelAll = 3985
	idKpBtnSelNon = 3986
	idKpBtnImport = 3987
	idKpBtnClose  = 3988
)

type kpImportCandidate struct {
	Char     binols.Characteristic
	Folder   string
	BaseAddr uint64
	Selected bool
	HasAddr  bool
	Kind     int // 0=scalar, 1=1D curve, 2=2D map
	ByteLen  uint64
}

type kpImportDialogState struct {
	parent   *guiAppState
	hwnd     syscall.Handle
	filePath string
	srcEcu   *binols.Ecu
	items    []kpImportCandidate
	romSize  uint64
	romBase  uint64

	lblFile      syscall.Handle
	btnPick      syscall.Handle
	lblOff1      syscall.Handle
	edtOff1      syscall.Handle
	lblOff2      syscall.Handle
	edtOff2      syscall.Handle
	btnAuto      syscall.Handle
	btnSelAll    syscall.Handle
	btnSelNone   syscall.Handle
	btnImport    syscall.Handle
	btnClose     syscall.Handle
	overviewRect gRect
	listRect     gRect
	selIdx       int
	scroll       int
	vScroll      darkVScrollBar
}

var activeKPImportDlg *kpImportDialogState

// estimarAutoOffsetKP busca el desplazamiento óptimo probando bases de flash típicas
// (0x800000, 0x80000, 0x100000, 0x40000, 0x80000000), barrido grueso (±64 KiB paso 256 B)
// y refinamiento fino (±256 B paso 2 B) premiando zonas de datos reales con variación suave.
func estimarAutoOffsetKP(items []kpImportCandidate, rom []byte, romBase uint64) int64 {
	if len(items) == 0 || len(rom) == 0 {
		return 0
	}
	romSize := uint64(len(rom))
	scoreAt := func(off int64) int {
		sc := 0
		for _, it := range items {
			if !it.HasAddr {
				continue
			}
			a := int64(it.BaseAddr) + off
			if a < int64(romBase) || uint64(a-int64(romBase))+it.ByteLen > romSize {
				continue
			}
			sc += 10
			rel := int(uint64(a) - romBase)
			// Premiar regiones con datos reales (no bloque vacío 0x00/0xFF) y continuidad local
			if rel+4 <= len(rom) {
				b0 := rom[rel]
				if b0 != 0x00 && b0 != 0xFF && (rom[rel+1] != b0 || rom[rel+2] != b0) {
					sc += 4
				}
			}
		}
		return sc
	}

	bestOff := int64(0)
	bestSc := scoreAt(0)

	// 1. Probar bases de flash habituales de ECU (ME7/EDC15/EDC16/MED9/TriCore)
	var minA uint64 = ^uint64(0)
	for _, it := range items {
		if it.HasAddr && it.BaseAddr < minA {
			minA = it.BaseAddr
		}
	}
	for _, flashBase := range []int64{0x40000, 0x80000, 0x100000, 0x200000, 0x400000, 0x800000, 0x80000000} {
		for _, cand := range []int64{-flashBase, flashBase} {
			if s := scoreAt(cand); s > bestSc {
				bestSc = s
				bestOff = cand
			}
		}
	}
	if minA != ^uint64(0) && minA > romBase+romSize {
		aligned := -int64(minA - romBase)
		aligned &^= 0xFF
		if s := scoreAt(aligned); s > bestSc {
			bestSc = s
			bestOff = aligned
		}
	}
	// 2. Barrido grueso alrededor del mejor candidato (±64 KiB, paso 256 B)
	center := bestOff
	for d := int64(-65536); d <= 65536; d += 256 {
		if s := scoreAt(center + d); s > bestSc {
			bestSc = s
			bestOff = center + d
		}
	}
	// 3. Refinamiento fino (±256 B, paso 2 B)
	center = bestOff
	for d := int64(-256); d <= 256; d += 2 {
		if s := scoreAt(center + d); s > bestSc {
			bestSc = s
			bestOff = center + d
		}
	}
	return bestOff
}

func (g *guiAppState) abrirDialogoImportarKPPro(initialPath string) {
	if activeKPImportDlg != nil && activeKPImportDlg.hwnd != 0 {
		if initialPath != "" {
			activeKPImportDlg.loadFile(initialPath)
		}
		fnShowWindow.Call(uintptr(activeKPImportDlg.hwnd), 9) // SW_RESTORE
		fnSetFocus.Call(uintptr(activeKPImportDlg.hwnd))
		return
	}

	cls := utf16Ptr("BinolsKPImportDlgClass")
	hCur, _, _ := fnLoadCursorW.Call(0, gIDCArrow)
	hIconBig, hIconSm := crearIconosPikachu()
	wc := gWndClassExW{
		cbSize:        uint32(unsafe.Sizeof(gWndClassExW{})),
		lpfnWndProc:   syscall.NewCallback(kpImportDlgWndProc),
		hInstance:     g.hInst,
		hIcon:         hIconBig,
		hCursor:       syscall.Handle(hCur),
		hbrBackground: g.brushBg,
		lpszClassName: cls,
		hIconSm:       hIconSm,
	}
	fnRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	romSize := uint64(0)
	romBase := uint64(0)
	if g.img != nil {
		romSize = uint64(g.img.TotalBytes())
		romBase = g.hexOriginAddr()
	}
	dlg := &kpImportDialogState{
		parent:  g,
		romSize: romSize,
		romBase: romBase,
		selIdx:  0,
	}
	activeKPImportDlg = dlg

	style := uint32(gWSOverlappedWindow | gWSVisible | gWSClipChildren)
	dlgW, dlgH := ajustarTamanoVentanaCliente(780, 520, style, 0)
	px, py := centrarVentanaSobrePadre(g.hwnd, dlgW, dlgH)

	hwnd, _, _ := fnCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(cls)),
		uintptr(unsafe.Pointer(utf16Ptr("Binols 7.2.2 — "+tr("kp_dlg_title", "Importador Pro de Map Pack (.kp / .ols)")))),
		uintptr(style),
		uintptr(px), uintptr(py), uintptr(dlgW), uintptr(dlgH),
		uintptr(g.hwnd), 0, uintptr(g.hInst), 0,
	)
	if hwnd == 0 {
		activeKPImportDlg = nil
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

	dlg.lblFile = mkLbl(tr("kp_no_file", "Map Pack: (selecciona un .kp / .ols)"), 16, 18, 530, 22)
	dlg.btnPick = mkBtn(tr("kp_btn_pick", "Elegir .kp / .ols..."), 560, 13, 204, 28, idKpBtnPick)

	dlg.lblOff1 = mkLbl("Offset 1:", 16, 54, 88, 22)
	dlg.edtOff1 = mkEdt("+0", 108, 50, 98, 26, idKpEdtOff1)

	dlg.lblOff2 = mkLbl("Offset 2:", 214, 54, 88, 22)
	dlg.edtOff2 = mkEdt("+0", 306, 50, 98, 26, idKpEdtOff2)

	dlg.btnAuto = mkBtn(tr("hc_btn_auto_off", "Auto-offset"), 412, 49, 118, 28, idKpBtnAuto)
	dlg.btnSelAll = mkBtn(tr("kp_btn_all", "Todos"), 538, 49, 108, 28, idKpBtnSelAll)
	dlg.btnSelNone = mkBtn(tr("kp_btn_none", "Ninguno"), 652, 49, 112, 28, idKpBtnSelNon)

	dlg.btnImport = mkBtn(tr("kp_btn_import", "Importar sin tocar ROM"), 430, 476, 214, 30, idKpBtnImport)
	dlg.btnClose = mkBtn(tr("btn_close", "Cerrar"), 652, 476, 112, 30, idKpBtnClose)

	dlg.relayout()
	if initialPath != "" {
		dlg.loadFile(initialPath)
	}
	fnShowWindow.Call(uintptr(dlg.hwnd), gSWShow)
	fnUpdateWindow.Call(uintptr(dlg.hwnd))
}

func (dlg *kpImportDialogState) totalOffset() int64 {
	return parseSignedOffsetExpr(getCtrlText(dlg.edtOff1)) + parseSignedOffsetExpr(getCtrlText(dlg.edtOff2))
}

func (dlg *kpImportDialogState) effectiveAddr(it kpImportCandidate) (uint64, bool) {
	if !it.HasAddr {
		return 0, false
	}
	shifted := int64(it.BaseAddr) + dlg.totalOffset()
	if shifted < 0 {
		return 0, false
	}
	return uint64(shifted), true
}

func (dlg *kpImportDialogState) isInROMRange(it kpImportCandidate) bool {
	if dlg.romSize == 0 {
		return it.HasAddr
	}
	a, ok := dlg.effectiveAddr(it)
	if !ok {
		return false
	}
	if a < dlg.romBase {
		return false
	}
	return (a-dlg.romBase)+it.ByteLen <= dlg.romSize
}

func (dlg *kpImportDialogState) loadFile(ruta string) {
	raw, err := os.ReadFile(ruta)
	if err != nil {
		return
	}
	dlg.filePath = ruta
	setCtrlText(dlg.lblFile, filepath.Base(ruta))

	var ecu *binols.Ecu
	if proy, errO := binols.LeerProyectoOLS(raw, ruta, ""); errO == nil && proy != nil && proy.Ecu != nil {
		ecu = proy.Ecu
	}
	if ecu == nil {
		if kp, errK := binols.LeerKp(raw); errK == nil {
			ecu = binols.EcuDesdeKp(kp, filepath.Base(ruta))
		}
	}
	if ecu == nil {
		dlg.srcEcu = nil
		dlg.items = nil
		fnInvalidateRect.Call(uintptr(dlg.hwnd), 0, 0)
		return
	}
	dlg.srcEcu = ecu
	var cands []kpImportCandidate
	for _, c := range ecu.Caracteristicas {
		hasA := c.Address != nil
		var baseA uint64
		if hasA {
			baseA = *c.Address
		}
		sz := c.Format.Tamano()
		if sz <= 0 {
			sz = 2
		}
		rows, cols := 1, 1
		if len(c.Dims) >= 2 {
			rows, cols = c.Dims[0], c.Dims[1]
		} else if len(c.Dims) == 1 {
			cols = c.Dims[0]
		}
		kind := 0
		if rows > 1 && cols > 1 {
			kind = 2
		} else if rows > 1 || cols > 1 {
			kind = 1
		}
		folder := "My Maps"
		if strings.HasPrefix(c.NotaOrigen, "folder:") {
			folder = strings.TrimSpace(strings.TrimPrefix(c.NotaOrigen, "folder:"))
		}
		cands = append(cands, kpImportCandidate{
			Char:     c,
			Folder:   folder,
			BaseAddr: baseA,
			Selected: true,
			HasAddr:  hasA,
			Kind:     kind,
			ByteLen:  uint64(rows * cols * sz),
		})
	}
	dlg.items = cands
	dlg.selIdx = 0
	dlg.scroll = 0
	fnInvalidateRect.Call(uintptr(dlg.hwnd), 0, 0)
}

func (dlg *kpImportDialogState) visibleRows() int {
	vis := int((dlg.listRect.Bottom - (dlg.listRect.Top + 26)) / 24)
	if vis < 1 {
		vis = 1
	}
	return vis
}

func (dlg *kpImportDialogState) relayout() {
	if dlg == nil || dlg.hwnd == 0 {
		return
	}
	var rc gRect
	fnGetClientRect.Call(uintptr(dlg.hwnd), uintptr(unsafe.Pointer(&rc)))
	cw := rc.Right - rc.Left
	ch := rc.Bottom - rc.Top
	if cw < 620 || ch < 360 {
		return
	}
	const pad = int32(16)
	pickW := int32(204)
	fnMoveWindow.Call(uintptr(dlg.lblFile), uintptr(pad), 18, uintptr(cw-2*pad-pickW-10), 22, 1)
	fnMoveWindow.Call(uintptr(dlg.btnPick), uintptr(cw-pad-pickW), 13, uintptr(pickW), 28, 1)

	fnMoveWindow.Call(uintptr(dlg.lblOff1), uintptr(pad), 54, 88, 22, 1)
	fnMoveWindow.Call(uintptr(dlg.edtOff1), uintptr(pad+92), 50, 96, 26, 1)
	fnMoveWindow.Call(uintptr(dlg.lblOff2), uintptr(pad+196), 54, 88, 22, 1)
	fnMoveWindow.Call(uintptr(dlg.edtOff2), uintptr(pad+288), 50, 96, 26, 1)
	fnMoveWindow.Call(uintptr(dlg.btnAuto), uintptr(pad+392), 49, 118, 28, 1)

	fnMoveWindow.Call(uintptr(dlg.btnSelNone), uintptr(cw-pad-106), 49, 106, 28, 1)
	fnMoveWindow.Call(uintptr(dlg.btnSelAll), uintptr(cw-pad-106-6-102), 49, 102, 28, 1)

	dlg.overviewRect = gRect{Left: pad, Top: 86, Right: cw - pad, Bottom: 136}

	footY := ch - 44
	fnMoveWindow.Call(uintptr(dlg.btnClose), uintptr(cw-pad-112), uintptr(footY), 112, 30, 1)
	fnMoveWindow.Call(uintptr(dlg.btnImport), uintptr(cw-pad-112-8-220), uintptr(footY), 220, 30, 1)

	listBot := footY - 10
	if listBot < 220 {
		listBot = 220
	}
	dlg.listRect = gRect{Left: pad, Top: 146, Right: cw - pad, Bottom: listBot}
	dlg.scroll = clampScrollPos(dlg.scroll, dlg.visibleRows(), len(dlg.items))
	fnInvalidateRect.Call(uintptr(dlg.hwnd), 0, 0)
}

func kpImportDlgWndProc(hwnd syscall.Handle, msg uint32, wParam, lParam uintptr) uintptr {
	dlg := activeKPImportDlg
	if dlg == nil || dlg.hwnd != hwnd {
		r, _, _ := fnDefWindowProcW.Call(uintptr(hwnd), uintptr(msg), wParam, lParam)
		return r
	}
	g := dlg.parent
	switch msg {
	case gWMGetMinMaxInfo:
		if lParam != 0 {
			mmi := (*aiMinMaxInfo)(ptrFromLParam(lParam))
			mmi.MinTrackSize.X = 680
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
			dibujarBotonDialogoOscuro(dis, dis.ctlID == idKpBtnImport, false, g.fontUI)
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

				// 1) RomOverviewBar (verde=2D, azul=1D, amarillo=Escalar, ROJO=fuera de rango ROM)
				ov := dlg.overviewRect
				fillSolidRect(dc, ov.Left, ov.Top, ov.Right, ov.Bottom, darkenRGB(th.Panel, 0.14).r, darkenRGB(th.Panel, 0.14).g, darkenRGB(th.Panel, 0.14).b)
				frameSolidRect(dc, ov.Left, ov.Top, ov.Right, ov.Bottom, th.Border.r, th.Border.g, th.Border.b)

				barL := ov.Left + 4
				barR := ov.Right - 4
				barTop := ov.Top + 18
				barBot := ov.Bottom - 4
				barW := barR - barL
				inRangeCnt, outRangeCnt, selCnt := 0, 0, 0
				for _, it := range dlg.items {
					if it.Selected {
						selCnt++
					}
					if dlg.isInROMRange(it) {
						inRangeCnt++
					} else if it.HasAddr {
						outRangeCnt++
					}
				}
				if barW > 20 && barBot > barTop {
					denom := dlg.romSize
					if denom == 0 {
						denom = 0x100000
					}
					for _, it := range dlg.items {
						if !it.HasAddr {
							continue
						}
						a, ok := dlg.effectiveAddr(it)
						inR := dlg.isInROMRange(it)
						var col rgbColor
						if !ok || !inR {
							col = rgbColor{0xEF, 0x44, 0x44} // ROJO = desborde ROM
						} else if it.Kind == 2 {
							col = rgbColor{0x22, 0xC5, 0x5E} // VERDE = Mapa 2D
						} else if it.Kind == 1 {
							col = rgbColor{0x38, 0xBD, 0xF8} // AZUL = Curva 1D
						} else {
							col = rgbColor{0xEA, 0xB3, 0x08} // AMARILLO = Escalar
						}
						var x1, x2 int32
						if !ok || !inR {
							// Mostrar los desbordes en rojo en el borde derecho/izquierdo del RomOverviewBar
							if !ok || a < dlg.romBase {
								x1, x2 = barL, barL+6
							} else {
								x1, x2 = barR-6, barR
							}
						} else {
							rel := a - dlg.romBase
							x1 = barL + int32(rel*uint64(barW)/denom)
							x2 = barL + int32((rel+it.ByteLen)*uint64(barW)/denom)
							if x2 < x1+2 {
								x2 = x1 + 2
							}
							if x2 > barR {
								x2 = barR
							}
						}
						fillSolidRect(dc, x1, barTop, x2, barBot, col.r, col.g, col.b)
					}
				}
				ovTxt := fmt.Sprintf(tr("kp_overview_fmt", "RomOverviewBar: %d OK  |  %d Fuera de rango (Rojo)  |  Offset total: %+d B (0x%X)"),
					inRangeCnt, outRangeCnt, dlg.totalOffset(), uint64(absInt64KP(dlg.totalOffset())))
				ovCol := th.Muted
				if outRangeCnt > 0 {
					ovCol = rgbColor{0xF8, 0x71, 0x71}
				}
				drawTextAt(dc, g.fontUI, ovTxt, ov.Left+8, ov.Top+1, ov.Right-8, ov.Top+17, ovCol.r, ovCol.g, ovCol.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000|0x00000800)

				// 2) Tabla de candidatos con casillas, carpeta y dirección efectiva
				rc := dlg.listRect
				fillSolidRect(dc, rc.Left, rc.Top, rc.Right, rc.Bottom, th.Panel.r, th.Panel.g, th.Panel.b)
				frameSolidRect(dc, rc.Left, rc.Top, rc.Right, rc.Bottom, th.Border.r, th.Border.g, th.Border.b)
				fillSolidRect(dc, rc.Left+1, rc.Top+1, rc.Right-1, rc.Top+24, th.Surface.r, th.Surface.g, th.Surface.b)
				drawLine(dc, rc.Left+1, rc.Top+24, rc.Right-1, rc.Top+24, 1, th.Border.r, th.Border.g, th.Border.b)
				drawTextAt(dc, g.fontMono, tr("kp_list_hdr", "Sel | Dir. Efec. | Tipo | Carpeta       | Mapa"),
					rc.Left+8, rc.Top+2, rc.Right-18, rc.Top+24, th.Muted.r, th.Muted.g, th.Muted.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000|0x00000800)

				visRows := dlg.visibleRows()
				dlg.scroll = clampScrollPos(dlg.scroll, visRows, len(dlg.items))
				needSB := len(dlg.items) > visRows
				contentR := rc.Right - 2
				if needSB {
					contentR = rc.Right - 16
				}
				for i := 0; i < visRows; i++ {
					idx := dlg.scroll + i
					if idx < 0 || idx >= len(dlg.items) {
						break
					}
					it := dlg.items[idx]
					ry := rc.Top + 26 + int32(i)*24
					if ry+24 > rc.Bottom-1 {
						break
					}
					if idx == dlg.selIdx {
						selBg := blendRGB(th.Panel, th.Accent, 0.25)
						fillSolidRect(dc, rc.Left+2, ry, contentR, ry+23, selBg.r, selBg.g, selBg.b)
					} else if i%2 == 1 {
						alt := blendRGB(th.Panel, th.Surface, 0.40)
						fillSolidRect(dc, rc.Left+2, ry, contentR, ry+23, alt.r, alt.g, alt.b)
					}
					chk := "[ ]"
					if it.Selected {
						chk = "[x]"
					}
					addrTxt := "  —     "
					inR := dlg.isInROMRange(it)
					if a, ok := dlg.effectiveAddr(it); ok {
						addrTxt = fmt.Sprintf("0x%06X", a)
					}
					kindTxt := "1x1 "
					if it.Kind == 2 {
						kindTxt = "2D  "
					} else if it.Kind == 1 {
						kindTxt = "1D  "
					}
					fld := it.Folder
					if len([]rune(fld)) > 13 {
						fld = string([]rune(fld)[:12]) + "…"
					}
					col := th.Text
					if it.HasAddr && !inR {
						col = rgbColor{0xF8, 0x71, 0x71}
					}
					line := fmt.Sprintf("%s | %-10s | %s | %-13s | %s", chk, addrTxt, kindTxt, fld, it.Char.Nombre)
					drawTextAt(dc, g.fontMono, line,
						rc.Left+8, ry, contentR-4, ry+24, col.r, col.g, col.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000|0x00000800)
				}
				if needSB {
					dlg.vScroll.Draw(dc, rc.Right-15, rc.Top+25, rc.Right-1, rc.Bottom-1, dlg.scroll, visRows, len(dlg.items))
				} else {
					dlg.vScroll.visible = false
				}

				footTxt := fmt.Sprintf(tr("kp_sel_fmt", "Seleccionados: %d / %d mapa(s)  (ROM intacta)"), selCnt, len(dlg.items))
				drawTextAt(dc, g.fontUI, footTxt, 16, h-40, w-360, h-14, th.Muted.r, th.Muted.g, th.Muted.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000|0x00000800)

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
	case 0x020A:
		delta := int16((wParam >> 16) & 0xFFFF)
		next := dlg.scroll
		if delta > 0 {
			next -= 3
		} else if delta < 0 {
			next += 3
		}
		next = clampScrollPos(next, dlg.visibleRows(), len(dlg.items))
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
			if idx >= 0 && idx < len(dlg.items) {
				dlg.selIdx = idx
				dlg.items[idx].Selected = !dlg.items[idx].Selected
				fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			}
		}
		return 0
	case gWMCommand:
		id := int(wParam & 0xFFFF)
		notif := int((wParam >> 16) & 0xFFFF)
		switch id {
		case idKpEdtOff1, idKpEdtOff2:
			if notif == gENChange {
				fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			}
			return 0
		case idKpBtnPick:
			flt := makeFilterUTF16("WinOLS Map Pack (*.kp;*.ols;*.olsx)", "*.kp;*.ols;*.olsx", tr("flt_all", "All Files (*.*)"), "*.*")
			if p, ok := dialogAbrirArchivo(hwnd, tr("kp_dlg_title", "Importador Pro de Map Pack (.kp / .ols)"), flt); ok {
				dlg.loadFile(p)
			}
			return 0
		case idKpBtnAuto:
			if g.img != nil && len(dlg.items) > 0 {
				off := estimarAutoOffsetKP(dlg.items, g.img.ABin(), dlg.romBase)
				setCtrlText(dlg.edtOff1, fmt.Sprintf("%+d", off))
				setCtrlText(dlg.edtOff2, "+0")
				fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			}
			return 0
		case idKpBtnSelAll:
			for i := range dlg.items {
				dlg.items[i].Selected = true
			}
			fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			return 0
		case idKpBtnSelNon:
			for i := range dlg.items {
				dlg.items[i].Selected = false
			}
			fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			return 0
		case idKpBtnImport:
			if len(dlg.items) == 0 {
				return 0
			}
			if g.ecu == nil {
				g.ecu = &binols.Ecu{
					Nombre:        filepath.Base(dlg.filePath),
					CompuMethods:  map[string]binols.CompuMethod{},
					RecordLayouts: map[string]binols.RecordLayout{},
				}
			}
			if g.ecu.CompuMethods == nil {
				g.ecu.CompuMethods = map[string]binols.CompuMethod{}
			}
			if dlg.srcEcu != nil {
				for k, v := range dlg.srcEcu.CompuMethods {
					if _, exists := g.ecu.CompuMethods[k]; !exists {
						g.ecu.CompuMethods[k] = v
					}
				}
			}
			totOff := dlg.totalOffset()
			added := 0
			for _, it := range dlg.items {
				if !it.Selected {
					continue
				}
				cp := it.Char
				if it.HasAddr {
					if a, ok := dlg.effectiveAddr(it); ok {
						aCopy := a
						cp.Address = &aCopy
					}
				}
				if cp.AxisXAddr != nil {
					if ax := int64(*cp.AxisXAddr) + totOff; ax >= 0 {
						v := uint64(ax)
						cp.AxisXAddr = &v
					}
				}
				if cp.AxisYAddr != nil {
					if ay := int64(*cp.AxisYAddr) + totOff; ay >= 0 {
						v := uint64(ay)
						cp.AxisYAddr = &v
					}
				}
				g.ecu.Caracteristicas = append(g.ecu.Caracteristicas, cp)
				added++
			}
			g.refrescarLista()
			g.programarAutosave()
			g.actualizarTituloYEstado(fmt.Sprintf(tr("st_kp_imported", "Map Pack importado: +%d mapa(s) con offset %+d B (ROM intacta)"), added, totOff))
			fnDestroyWindow.Call(uintptr(hwnd))
			return 0
		case idKpBtnClose:
			fnDestroyWindow.Call(uintptr(hwnd))
			return 0
		}
	case gWMDestroy:
		activeKPImportDlg = nil
		return 0
	}
	r, _, _ := fnDefWindowProcW.Call(uintptr(hwnd), uintptr(msg), wParam, lParam)
	return r
}

func absInt64KP(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}
