//go:build windows

// WinOLS 5 Selective Copy Map Properties & Values dialog (G-P1-3, Ctrl+Alt+C):
//   - Copies individual property groups from a source map to a target map:
//     Name/Unit, Factor/Offset/Reciprocal, Size/Format/Stride, X Axis, Y Axis,
//     optional Swap X/Y, optional Endian swap (HiLo/LoHi), and optional cell values
//     (Absolute, Δ vs Original, or % vs Original) with atomic Undo/Redo.
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package main

import (
	"fmt"
	"math"
	"strings"
	"syscall"
	"unsafe"

	"binols"
)

const (
	idMenuCopyProps = 1141

	idCpBtnSrc    = 3350
	idCpBtnDst    = 3351
	idCpTglMeta   = 3352
	idCpTglFac    = 3353
	idCpTglLayout = 3354
	idCpTglAxX    = 3355
	idCpTglAxY    = 3356
	idCpTglSwapXY = 3357
	idCpTglEndian = 3358
	idCpBtnValMod = 3359
	idCpApply     = 3360
	idCpCancel    = 3361

	idCpSrcItemBase = 3400 // 3400..3463
	idCpDstItemBase = 3500 // 3500..3563
	idCpValItemBase = 3370 // 3370..3373
)

const (
	copyValNone  = 0
	copyValAbs   = 1
	copyValDelta = 2
	copyValPct   = 3
)

type selectiveCopyFlags struct {
	CopyMeta       bool
	CopyFactor     bool
	CopyLayout     bool
	CopyAxisX      bool
	CopyAxisY      bool
	SwapXY         bool
	SwapEndian     bool
	CopyValuesMode int // copyValNone | copyValAbs | copyValDelta | copyValPct
}

type copyPropsDialogState struct {
	parent   *guiAppState
	hwnd     syscall.Handle
	srcIdx   int
	dstIdx   int
	mapIdxs  []int
	flags    selectiveCopyFlags

	lblSrc     syscall.Handle
	lblDst     syscall.Handle
	lblProps   syscall.Handle
	lblVal     syscall.Handle
	btnSrc     syscall.Handle
	btnDst     syscall.Handle
	btnMeta    syscall.Handle
	btnFac     syscall.Handle
	btnLayout  syscall.Handle
	btnAxX     syscall.Handle
	btnAxY     syscall.Handle
	btnSwapXY  syscall.Handle
	btnEndian  syscall.Handle
	btnValMode syscall.Handle
	lblHint    syscall.Handle
	btnApply   syscall.Handle
	btnCancel  syscall.Handle
}

var activeCopyPropsDlg *copyPropsDialogState

func copyValModeLabel(m int) string {
	switch m {
	case copyValAbs:
		return tr("cp_val_abs", "Valores absolutos (copia directa)")
	case copyValDelta:
		return tr("cp_val_delta", "Diferencia Δ respecto al Original")
	case copyValPct:
		return tr("cp_val_pct", "Diferencia % respecto al Original")
	default:
		return tr("cp_val_none", "No copiar contenido (solo propiedades)")
	}
}

// aplicarCopiaSelectivaMapa copia selectivamente propiedades y/o valores de srcIdx a dstIdx.
func aplicarCopiaSelectivaMapa(
	ecu *binols.Ecu,
	img *binols.MemoryImage,
	imgOrig []byte,
	baseImg uint64,
	srcIdx, dstIdx int,
	flags selectiveCopyFlags,
) ([]editPatch, error) {
	if ecu == nil {
		return nil, fmt.Errorf("no ECU definition loaded")
	}
	if srcIdx < 0 || srcIdx >= len(ecu.Caracteristicas) || dstIdx < 0 || dstIdx >= len(ecu.Caracteristicas) {
		return nil, fmt.Errorf("invalid source or target map index")
	}
	if srcIdx == dstIdx {
		return nil, fmt.Errorf("source and target maps must be different")
	}

	src := ecu.Caracteristicas[srcIdx]
	dst := ecu.Caracteristicas[dstIdx]

	if flags.CopyMeta {
		dst.Descripcion = src.Descripcion
		dst.Unit = src.Unit
	}
	if flags.CopyFactor {
		dst.Conversion = src.Conversion
		dst.Reciprocal = src.Reciprocal
		if dst.Unit == "" && src.Unit != "" {
			dst.Unit = src.Unit
		}
	}
	if flags.CopyLayout {
		dst.Format = src.Format
		dst.ByteOrder = src.ByteOrder
		dst.Dims = append([]int(nil), src.Dims...)
		dst.SkipBytes = src.SkipBytes
		dst.RowSkipBytes = src.RowSkipBytes
		dst.FncIndexMode = src.FncIndexMode
		dst.Transposed = src.Transposed
	}
	if flags.CopyAxisX {
		if src.AxisXAddr != nil {
			a := *src.AxisXAddr
			dst.AxisXAddr = &a
		} else {
			dst.AxisXAddr = nil
		}
		dst.AxisX = append([]float64(nil), src.AxisX...)
		dst.AxisXName = src.AxisXName
		dst.AxisXUnit = src.AxisXUnit
		dst.AxisXConv = src.AxisXConv
		dst.AxisXFormat = src.AxisXFormat
		dst.AxisXByteOrder = src.AxisXByteOrder
		dst.AxisXMirror = src.AxisXMirror
	}
	if flags.CopyAxisY {
		if src.AxisYAddr != nil {
			a := *src.AxisYAddr
			dst.AxisYAddr = &a
		} else {
			dst.AxisYAddr = nil
		}
		dst.AxisY = append([]float64(nil), src.AxisY...)
		dst.AxisYName = src.AxisYName
		dst.AxisYUnit = src.AxisYUnit
		dst.AxisYConv = src.AxisYConv
		dst.AxisYFormat = src.AxisYFormat
		dst.AxisYByteOrder = src.AxisYByteOrder
		dst.AxisYMirror = src.AxisYMirror
	}
	if flags.SwapXY {
		if len(dst.Dims) >= 2 {
			dst.Dims[0], dst.Dims[1] = dst.Dims[1], dst.Dims[0]
		}
		dst.AxisXAddr, dst.AxisYAddr = dst.AxisYAddr, dst.AxisXAddr
		dst.AxisX, dst.AxisY = dst.AxisY, dst.AxisX
		dst.AxisXName, dst.AxisYName = dst.AxisYName, dst.AxisXName
		dst.AxisXUnit, dst.AxisYUnit = dst.AxisYUnit, dst.AxisXUnit
		dst.AxisXConv, dst.AxisYConv = dst.AxisYConv, dst.AxisXConv
		dst.AxisXFormat, dst.AxisYFormat = dst.AxisYFormat, dst.AxisXFormat
		dst.AxisXByteOrder, dst.AxisYByteOrder = dst.AxisYByteOrder, dst.AxisXByteOrder
		dst.AxisXMirror, dst.AxisYMirror = dst.AxisYMirror, dst.AxisXMirror
	}
	if flags.SwapEndian {
		if strings.EqualFold(dst.ByteOrder, "MSB_LAST") {
			dst.ByteOrder = "MSB_FIRST"
		} else {
			dst.ByteOrder = "MSB_LAST"
		}
	}

	ecu.Caracteristicas[dstIdx] = dst

	// Copia opcional de contenido (valores de celdas)
	var patches []editPatch
	if flags.CopyValuesMode != copyValNone && img != nil && src.Address != nil && dst.Address != nil {
		srcOff, okS := ecu.ResolverDireccion(img, *src.Address)
		dstOff, okD := ecu.ResolverDireccion(img, *dst.Address)
		if okS && okD {
			sRows, sCols, sSz, _ := mapCellDimsAndSpan(&src)
			dRows, dCols, dSz, _ := mapCellDimsAndSpan(&dst)
			rows := sRows
			if dRows < rows {
				rows = dRows
			}
			cols := sCols
			if dCols < cols {
				cols = dCols
			}
			for r := 0; r < rows; r++ {
				for col := 0; col < cols; col++ {
					sr, sc := r, col
					if flags.SwapXY && col < sRows && r < sCols {
						sr, sc = col, r
					}
					sa := binols.CellByteOffset(srcOff, sr, sc, sRows, sCols, sSz, src.SkipBytes, src.RowSkipBytes, src.AxisXMirror, src.AxisYMirror)
					da := binols.CellByteOffset(dstOff, r, col, dRows, dCols, dSz, dst.SkipBytes, dst.RowSkipBytes, dst.AxisXMirror, dst.AxisYMirror)

					vS, errS := binols.LeerValor(img, sa, src.Format, src.ByteOrder, sSz)
					if errS != nil {
						continue
					}
					var srcCur float64
					if vS.Kind == binols.ValorReal {
						srcCur = vS.Real
					} else {
						srcCur = float64(vS.Entero)
					}

					dstAntes, errDR := img.Read(da, dSz)
					if errDR != nil || len(dstAntes) != dSz {
						continue
					}
					dstCur, okDC := leerValorEnBytes(dstAntes, 0, dst.Format, dst.ByteOrder)
					if !okDC {
						continue
					}

					targetVal := srcCur
					if flags.CopyValuesMode == copyValDelta || flags.CopyValuesMode == copyValPct {
						srcOri := srcCur
						if len(imgOrig) > 0 && sa >= baseImg {
							rel := int(sa - baseImg)
							if rel >= 0 && rel+sSz <= len(imgOrig) {
								if ov, okO := leerValorEnBytes(imgOrig, rel, src.Format, src.ByteOrder); okO {
									srcOri = ov
								}
							}
						}
						if flags.CopyValuesMode == copyValDelta {
							targetVal = dstCur + (srcCur - srcOri)
						} else if math.Abs(srcOri) > 1e-9 {
							targetVal = dstCur * (srcCur / srcOri)
						} else {
							targetVal = dstCur + (srcCur - srcOri)
						}
					}

					if _, errW := escribirCeldaConFormato(img, da, dst.Format, dst.ByteOrder, targetVal); errW != nil {
						continue
					}
					dstDespues, errDR2 := img.Read(da, dSz)
					if errDR2 != nil {
						continue
					}
					patches = append(patches, editPatch{
						addr:    da,
						antes:   append([]byte(nil), dstAntes...),
						despues: append([]byte(nil), dstDespues...),
					})
				}
			}
		}
	}
	return patches, nil
}

func (g *guiAppState) abrirDialogoCopiarPropiedades() {
	if g.ecu == nil || len(g.ecu.Caracteristicas) < 2 {
		g.actualizarTituloYEstado(tr("cp_need_two", "Se necesitan al menos 2 mapas definidos para copiar propiedades."))
		return
	}
	if activeCopyPropsDlg != nil && activeCopyPropsDlg.hwnd != 0 {
		fnDestroyWindow.Call(uintptr(activeCopyPropsDlg.hwnd))
	}

	srcIdx := g.selCharIdx
	if srcIdx < 0 || srcIdx >= len(g.ecu.Caracteristicas) {
		srcIdx = 0
	}
	dstIdx := 0
	if dstIdx == srcIdx {
		dstIdx = 1
	}

	// Lista limitada a 64 mapas (priorizando el activo y los filtrados actuales)
	var idxs []int
	seen := map[int]bool{}
	addIdx := func(i int) {
		if i < 0 || i >= len(g.ecu.Caracteristicas) || seen[i] || len(idxs) >= 64 {
			return
		}
		seen[i] = true
		idxs = append(idxs, i)
	}
	addIdx(srcIdx)
	for _, fi := range g.filtradas {
		addIdx(fi)
	}
	for i := range g.ecu.Caracteristicas {
		addIdx(i)
	}
	if len(idxs) >= 2 {
		dstIdx = idxs[1]
	}

	hCur, _, _ := fnLoadCursorW.Call(0, gIDCArrow)
	hIconBig, hIconSm := crearIconosPikachu()
	className := utf16Ptr("BinolsCopyPropsDlgClass")
	wc := gWndClassExW{
		cbSize:        uint32(unsafe.Sizeof(gWndClassExW{})),
		lpfnWndProc:   syscall.NewCallback(guiCopyPropsDlgWndProc),
		hInstance:     g.hInst,
		hIcon:         hIconBig,
		hCursor:       syscall.Handle(hCur),
		hbrBackground: g.brushBg,
		lpszClassName: className,
		hIconSm:       hIconSm,
	}
	fnRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	style := uint32(gWSOverlappedWindow | gWSVisible | gWSClipChildren)
	dw, dh := ajustarTamanoVentanaCliente(596, 424, style, 0)
	dx, dy := centrarVentanaSobrePadre(g.hwnd, dw, dh)

	hwnd, _, _ := fnCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(utf16Ptr(tr("cp_dlg_title", "Copiar propiedades de mapa (selectivo)")))),
		uintptr(style),
		uintptr(dx), uintptr(dy), uintptr(dw), uintptr(dh),
		uintptr(g.hwnd), 0, uintptr(g.hInst), 0,
	)
	if hwnd == 0 {
		return
	}
	activarBarraTituloOscura(syscall.Handle(hwnd))
	aplicarIconoVentanaPikachu(syscall.Handle(hwnd), hIconBig, hIconSm)

	st := &copyPropsDialogState{
		parent:  g,
		hwnd:    syscall.Handle(hwnd),
		srcIdx:  srcIdx,
		dstIdx:  dstIdx,
		mapIdxs: idxs,
		flags: selectiveCopyFlags{
			CopyMeta:   false,
			CopyFactor: true,
			CopyLayout: true,
			CopyAxisX:  true,
			CopyAxisY:  true,
		},
	}
	activeCopyPropsDlg = st

	mk := func(cls, txt string, style uint32, id uintptr, x, y, w, h int32, font syscall.Handle) syscall.Handle {
		ch, _, _ := fnCreateWindowExW.Call(
			0, uintptr(unsafe.Pointer(utf16Ptr(cls))), uintptr(unsafe.Pointer(utf16Ptr(txt))),
			uintptr(style), uintptr(x), uintptr(y), uintptr(w), uintptr(h),
			hwnd, id, uintptr(g.hInst), 0,
		)
		if ch != 0 && font != 0 {
			fnSendMessageW.Call(ch, gWMSetFont, uintptr(font), 1)
		}
		return syscall.Handle(ch)
	}
	lblS := uint32(gWSChild | gWSVisible | gSSLeft | 0x0080)
	btnS := uint32(gWSChild | gWSVisible | gWSTabStop | gBSOwnerDraw)

	mapLabel := func(i int) string {
		c := g.ecu.Caracteristicas[i]
		if c.Address != nil {
			return fmt.Sprintf("%s @ 0x%06X", c.Nombre, *c.Address)
		}
		return c.Nombre
	}

	st.lblSrc = mk("STATIC", tr("cp_src_lbl", "Mapa origen:"), lblS, 0, 16, 20, 134, 20, g.fontUI)
	st.btnSrc = mk("BUTTON", mapLabel(srcIdx), btnS, idCpBtnSrc, 156, 16, 424, 26, g.fontUI)

	st.lblDst = mk("STATIC", tr("cp_dst_lbl", "Mapa destino:"), lblS, 0, 16, 56, 134, 20, g.fontUI)
	st.btnDst = mk("BUTTON", mapLabel(dstIdx), btnS, idCpBtnDst, 156, 52, 424, 26, g.fontUI)

	st.lblProps = mk("STATIC", tr("cp_props_hdr", "Propiedades a transferir:"), lblS, 0, 16, 94, 564, 20, g.fontUI)

	st.btnMeta = mk("BUTTON", tr("cp_opt_meta", "Descripción / Unidad"), btnS, idCpTglMeta, 16, 120, 276, 28, g.fontUI)
	st.btnFac = mk("BUTTON", tr("cp_opt_fac", "Factor / Offset / Recíproco"), btnS, idCpTglFac, 304, 120, 276, 28, g.fontUI)
	st.btnLayout = mk("BUTTON", tr("cp_opt_layout", "Tamaño / Formato / Stride"), btnS, idCpTglLayout, 16, 156, 276, 28, g.fontUI)
	st.btnAxX = mk("BUTTON", tr("cp_opt_axx", "Eje X (y mapa espejo)"), btnS, idCpTglAxX, 304, 156, 276, 28, g.fontUI)
	st.btnAxY = mk("BUTTON", tr("cp_opt_axy", "Eje Y (y mapa espejo)"), btnS, idCpTglAxY, 16, 192, 276, 28, g.fontUI)
	st.btnSwapXY = mk("BUTTON", tr("cp_opt_swapxy", "Intercambiar ejes X / Y"), btnS, idCpTglSwapXY, 304, 192, 276, 28, g.fontUI)
	st.btnEndian = mk("BUTTON", tr("cp_opt_endian", "Invertir orden HiLo / LoHi"), btnS, idCpTglEndian, 16, 228, 276, 28, g.fontUI)

	st.lblVal = mk("STATIC", tr("cp_val_lbl", "Contenido (celdas):"), lblS, 0, 16, 274, 174, 20, g.fontUI)
	st.btnValMode = mk("BUTTON", copyValModeLabel(st.flags.CopyValuesMode), btnS, idCpBtnValMod, 196, 270, 384, 26, g.fontUI)

	st.lblHint = mk("STATIC", tr("cp_hint", "Las opciones resaltadas se aplicarán al mapa destino. Si copias valores de celdas, podrás deshacer con Ctrl+Z."), lblS, 0, 16, 310, 564, 46, g.fontUI)

	st.btnApply = mk("BUTTON", tr("rl_btn_apply", "Aplicar valores"), btnS, idCpApply, 290, 378, 152, 32, g.fontUI)
	st.btnCancel = mk("BUTTON", tr("mp_cancel", "Cancelar"), btnS, idCpCancel, 452, 378, 128, 32, g.fontUI)

	st.relayout()
}

func (st *copyPropsDialogState) relayout() {
	if st == nil || st.hwnd == 0 {
		return
	}
	var rc gRect
	fnGetClientRect.Call(uintptr(st.hwnd), uintptr(unsafe.Pointer(&rc)))
	cw := rc.Right - rc.Left
	ch := rc.Bottom - rc.Top
	if cw < 360 || ch < 320 {
		return
	}
	const (
		pad  = int32(16)
		gap  = int32(12)
		lblW = int32(134)
	)
	innerW := cw - 2*pad
	cbX := pad + lblW + 6
	cbW := cw - pad - cbX
	if cbW < 160 {
		cbW = 160
	}

	fnMoveWindow.Call(uintptr(st.lblSrc), uintptr(pad), 20, uintptr(lblW), 20, 1)
	fnMoveWindow.Call(uintptr(st.btnSrc), uintptr(cbX), 16, uintptr(cbW), 26, 1)
	fnMoveWindow.Call(uintptr(st.lblDst), uintptr(pad), 56, uintptr(lblW), 20, 1)
	fnMoveWindow.Call(uintptr(st.btnDst), uintptr(cbX), 52, uintptr(cbW), 26, 1)

	fnMoveWindow.Call(uintptr(st.lblProps), uintptr(pad), 96, uintptr(innerW), 20, 1)

	colW := (innerW - gap) / 2
	col2X := pad + colW + gap
	col2W := (cw - pad) - col2X
	fnMoveWindow.Call(uintptr(st.btnMeta), uintptr(pad), 120, uintptr(colW), 28, 1)
	fnMoveWindow.Call(uintptr(st.btnFac), uintptr(col2X), 120, uintptr(col2W), 28, 1)
	fnMoveWindow.Call(uintptr(st.btnLayout), uintptr(pad), 156, uintptr(colW), 28, 1)
	fnMoveWindow.Call(uintptr(st.btnAxX), uintptr(col2X), 156, uintptr(col2W), 28, 1)
	fnMoveWindow.Call(uintptr(st.btnAxY), uintptr(pad), 192, uintptr(colW), 28, 1)
	fnMoveWindow.Call(uintptr(st.btnSwapXY), uintptr(col2X), 192, uintptr(col2W), 28, 1)
	fnMoveWindow.Call(uintptr(st.btnEndian), uintptr(pad), 228, uintptr(colW), 28, 1)

	valLblW := int32(174)
	valCbX := pad + valLblW + 6
	valCbW := cw - pad - valCbX
	if valCbW < 160 {
		valCbW = 160
	}
	fnMoveWindow.Call(uintptr(st.lblVal), uintptr(pad), 274, uintptr(valLblW), 20, 1)
	fnMoveWindow.Call(uintptr(st.btnValMode), uintptr(valCbX), 270, uintptr(valCbW), 26, 1)

	btnY := ch - 46
	hintH := (btnY - 16) - 308
	if hintH < 36 {
		hintH = 36
	}
	fnMoveWindow.Call(uintptr(st.lblHint), uintptr(pad), 308, uintptr(innerW), uintptr(hintH), 1)

	const cancelW = int32(128)
	const applyW = int32(152)
	fnMoveWindow.Call(uintptr(st.btnCancel), uintptr(cw-pad-cancelW), uintptr(btnY), uintptr(cancelW), 32, 1)
	fnMoveWindow.Call(uintptr(st.btnApply), uintptr(cw-pad-cancelW-10-applyW), uintptr(btnY), uintptr(applyW), 32, 1)
	fnInvalidateRect.Call(uintptr(st.hwnd), 0, 1)
}

func guiCopyPropsDlgWndProc(hwnd syscall.Handle, msg uint32, wParam, lParam uintptr) uintptr {
	switch msg {
	case gWMGetMinMaxInfo:
		if lParam != 0 {
			mmi := (*aiMinMaxInfo)(ptrFromLParam(lParam))
			mmi.MinTrackSize.X = 520
			mmi.MinTrackSize.Y = 410
			return 0
		}
	case gWMSize:
		if activeCopyPropsDlg != nil && activeCopyPropsDlg.hwnd == hwnd {
			activeCopyPropsDlg.relayout()
			return 0
		}
	case gWMPaint:
		var ps gPaintStruct
		hdc, _, _ := fnBeginPaint.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&ps)))
		if hdc != 0 {
			var rc gRect
			fnGetClientRect.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&rc)))
			th := currentTheme()
			dc := syscall.Handle(hdc)
			fillSolidRect(dc, 0, 0, rc.Right, rc.Bottom, th.Bg.r, th.Bg.g, th.Bg.b)
			fillSolidRect(dc, 16, 86, rc.Right-16, 87, th.Border.r, th.Border.g, th.Border.b)
			sepY := rc.Bottom - 58
			if sepY < 320 {
				sepY = 320
			}
			fillSolidRect(dc, 16, sepY, rc.Right-16, sepY+1, th.Border.r, th.Border.g, th.Border.b)
			fnEndPaint.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&ps)))
			return 0
		}
	case gWMDrawItem:
		if activeCopyPropsDlg != nil && activeCopyPropsDlg.parent != nil && lParam != 0 {
			st := activeCopyPropsDlg
			dis := (*drawItemStruct)(ptrFromLParam(lParam))
			switch dis.ctlID {
			case idCpBtnSrc, idCpBtnDst, idCpBtnValMod:
				dibujarComboDialogoOscuro(dis, st.parent.fontUI)
			case idCpTglMeta:
				dibujarBotonDialogoOscuro(dis, st.flags.CopyMeta, false, st.parent.fontUI)
			case idCpTglFac:
				dibujarBotonDialogoOscuro(dis, st.flags.CopyFactor, false, st.parent.fontUI)
			case idCpTglLayout:
				dibujarBotonDialogoOscuro(dis, st.flags.CopyLayout, false, st.parent.fontUI)
			case idCpTglAxX:
				dibujarBotonDialogoOscuro(dis, st.flags.CopyAxisX, false, st.parent.fontUI)
			case idCpTglAxY:
				dibujarBotonDialogoOscuro(dis, st.flags.CopyAxisY, false, st.parent.fontUI)
			case idCpTglSwapXY:
				dibujarBotonDialogoOscuro(dis, st.flags.SwapXY, false, st.parent.fontUI)
			case idCpTglEndian:
				dibujarBotonDialogoOscuro(dis, st.flags.SwapEndian, false, st.parent.fontUI)
			default:
				dibujarBotonDialogoOscuro(dis, dis.ctlID == idCpApply, false, st.parent.fontUI)
			}
			return 1
		}
	case gWMCtlColorStatic:
		if activeCopyPropsDlg != nil && activeCopyPropsDlg.parent != nil {
			th := currentTheme()
			fg := th.Text
			if syscall.Handle(lParam) == activeCopyPropsDlg.lblHint {
				fg = th.Muted
			}
			fnSetTextColor.Call(wParam, gRGB(fg.r, fg.g, fg.b))
			fnSetBkColor.Call(wParam, gRGB(th.Bg.r, th.Bg.g, th.Bg.b))
			return uintptr(activeCopyPropsDlg.parent.brushBg)
		}
	case gWMCommand:
		if activeCopyPropsDlg != nil && activeCopyPropsDlg.hwnd == hwnd {
			st := activeCopyPropsDlg
			g := st.parent
			id := uint32(wParam & 0xFFFF)

			mapLabel := func(i int) string {
				c := g.ecu.Caracteristicas[i]
				if c.Address != nil {
					return fmt.Sprintf("%s @ 0x%06X", c.Nombre, *c.Address)
				}
				return c.Nombre
			}

			if id >= idCpSrcItemBase && int(id-idCpSrcItemBase) < len(st.mapIdxs) {
				st.srcIdx = st.mapIdxs[int(id-idCpSrcItemBase)]
				setCtrlText(st.btnSrc, mapLabel(st.srcIdx))
				fnInvalidateRect.Call(uintptr(st.btnSrc), 0, 1)
				return 0
			}
			if id >= idCpDstItemBase && int(id-idCpDstItemBase) < len(st.mapIdxs) {
				st.dstIdx = st.mapIdxs[int(id-idCpDstItemBase)]
				setCtrlText(st.btnDst, mapLabel(st.dstIdx))
				fnInvalidateRect.Call(uintptr(st.btnDst), 0, 1)
				return 0
			}
			if id >= idCpValItemBase && id <= idCpValItemBase+3 {
				st.flags.CopyValuesMode = int(id - idCpValItemBase)
				setCtrlText(st.btnValMode, copyValModeLabel(st.flags.CopyValuesMode))
				fnInvalidateRect.Call(uintptr(st.btnValMode), 0, 1)
				return 0
			}

			switch id {
			case idCpBtnSrc:
				items := make([]darkMenuItem, len(st.mapIdxs))
				for k, mi := range st.mapIdxs {
					items[k] = darkMenuItem{id: uintptr(idCpSrcItemBase + k), label: mapLabel(mi), checked: mi == st.srcIdx}
				}
				g.mostrarPopupOscuroDialogo(hwnd, st.btnSrc, idCpBtnSrc, items)
				return 0
			case idCpBtnDst:
				items := make([]darkMenuItem, len(st.mapIdxs))
				for k, mi := range st.mapIdxs {
					items[k] = darkMenuItem{id: uintptr(idCpDstItemBase + k), label: mapLabel(mi), checked: mi == st.dstIdx}
				}
				g.mostrarPopupOscuroDialogo(hwnd, st.btnDst, idCpBtnDst, items)
				return 0
			case idCpBtnValMod:
				items := []darkMenuItem{
					{id: idCpValItemBase + 0, label: copyValModeLabel(0), checked: st.flags.CopyValuesMode == 0},
					{id: idCpValItemBase + 1, label: copyValModeLabel(1), checked: st.flags.CopyValuesMode == 1},
					{id: idCpValItemBase + 2, label: copyValModeLabel(2), checked: st.flags.CopyValuesMode == 2},
					{id: idCpValItemBase + 3, label: copyValModeLabel(3), checked: st.flags.CopyValuesMode == 3},
				}
				g.mostrarPopupOscuroDialogo(hwnd, st.btnValMode, idCpBtnValMod, items)
				return 0
			case idCpTglMeta:
				st.flags.CopyMeta = !st.flags.CopyMeta
				fnInvalidateRect.Call(uintptr(st.btnMeta), 0, 1)
				return 0
			case idCpTglFac:
				st.flags.CopyFactor = !st.flags.CopyFactor
				fnInvalidateRect.Call(uintptr(st.btnFac), 0, 1)
				return 0
			case idCpTglLayout:
				st.flags.CopyLayout = !st.flags.CopyLayout
				fnInvalidateRect.Call(uintptr(st.btnLayout), 0, 1)
				return 0
			case idCpTglAxX:
				st.flags.CopyAxisX = !st.flags.CopyAxisX
				fnInvalidateRect.Call(uintptr(st.btnAxX), 0, 1)
				return 0
			case idCpTglAxY:
				st.flags.CopyAxisY = !st.flags.CopyAxisY
				fnInvalidateRect.Call(uintptr(st.btnAxY), 0, 1)
				return 0
			case idCpTglSwapXY:
				st.flags.SwapXY = !st.flags.SwapXY
				fnInvalidateRect.Call(uintptr(st.btnSwapXY), 0, 1)
				return 0
			case idCpTglEndian:
				st.flags.SwapEndian = !st.flags.SwapEndian
				fnInvalidateRect.Call(uintptr(st.btnEndian), 0, 1)
				return 0
			case idCpApply:
				patches, err := aplicarCopiaSelectivaMapa(g.ecu, g.img, g.imgOrig, g.hexOriginAddr(), st.srcIdx, st.dstIdx, st.flags)
				if err != nil {
					g.actualizarTituloYEstado(err.Error())
					return 0
				}
				if len(patches) > 0 {
					g.registrarEdicionPatches(patches, fmt.Sprintf("CopyProps %s -> %s (%d)", g.ecu.Caracteristicas[st.srcIdx].Nombre, g.ecu.Caracteristicas[st.dstIdx].Nombre, len(patches)))
					g.dirty = true
				}
				g.selCharIdx = st.dstIdx
				g.refrescarLista()
				g.sincronizarValorCeldaSeleccionada()
				if g.canvas != 0 {
					fnInvalidateRect.Call(uintptr(g.canvas), 0, 0)
				}
				g.actualizarTituloYEstado(fmt.Sprintf(tr("st_cp_applied", "Propiedades copiadas: %s -> %s (%d celdas)"),
					g.ecu.Caracteristicas[st.srcIdx].Nombre, g.ecu.Caracteristicas[st.dstIdx].Nombre, len(patches)))
				fnDestroyWindow.Call(uintptr(hwnd))
				return 0
			case idCpCancel:
				fnDestroyWindow.Call(uintptr(hwnd))
				return 0
			}
		}
	case gWMClose:
		fnDestroyWindow.Call(uintptr(hwnd))
		return 0
	case gWMDestroy:
		if activeCopyPropsDlg != nil && activeCopyPropsDlg.hwnd == hwnd {
			activeCopyPropsDlg = nil
		}
		return 0
	}
	r, _, _ := fnDefWindowProcW.Call(uintptr(hwnd), uintptr(msg), wParam, lParam)
	return r
}
