//go:build windows

// Embedded Vehicle / Engine / ECU / Gearbox Catalog Dialog & Clean-Room Geometric
// Vector Brand Emblem Renderer for Project Properties & Welcome Dashboard in Binols 7.2.2.
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package main

import (
	"fmt"
	"strings"
	"syscall"
	"unsafe"

	"binols"
)

const (
	idMenuVehicleDB = 1604

	idVdbBtnBrand = 3881
	idVdbEdtQuery = 3882
	idVdbBtnApply = 3883
	idVdbBtnClose = 3884

	idVdbPopBrandBase = 4400 // 4400..4460
)

type vehicleDBDialogState struct {
	parent      *guiAppState
	hwnd        syscall.Handle
	lblBrand    syscall.Handle
	btnBrand    syscall.Handle
	lblSearch   syscall.Handle
	edtQuery    syscall.Handle
	btnApply    syscall.Handle
	btnClose    syscall.Handle
	selectedBrd string
	entries     []binols.VehicleDBEntry
	emblemRect  gRect
	listRect    gRect
	selIdx      int
	scroll      int
	vScroll     darkVScrollBar
}

var activeVehicleDBDlg *vehicleDBDialogState

// dibujarEmblemaMarcaGDI renderiza un escudo/emblema vectorial limpio (rings, roundel, shield,
// star, diamond, oval o hex) con monograma centrado en GDI puro, 100% libre de bitmaps de terceros.
func dibujarEmblemaMarcaGDI(hdc syscall.Handle, font syscall.Handle, x, y, size int32, spec binols.BrandEmblemSpec) {
	if size < 18 {
		return
	}
	pri := rgbColor{spec.PrimaryR, spec.PrimaryG, spec.PrimaryB}
	acc := rgbColor{spec.AccentR, spec.AccentG, spec.AccentB}
	bg := darkenRGB(pri, 0.35)

	cx := x + size/2
	cy := y + size/2
	r := size/2 - 1

	switch spec.Shape {
	case "rings":
		fillSolidRect(hdc, x, y, x+size, y+size, bg.r, bg.g, bg.b)
		frameSolidRect(hdc, x, y, x+size, y+size, acc.r, acc.g, acc.b)
		pen, _, _ := fnCreatePen.Call(gPSSolid, 2, gRGB(acc.r, acc.g, acc.b))
		brNull, _, _ := fnGetStockObject.Call(gNullBrush)
		op, _, _ := fnSelectObject.Call(uintptr(hdc), pen)
		ob, _, _ := fnSelectObject.Call(uintptr(hdc), brNull)
		ringR := size / 7
		if ringR < 3 {
			ringR = 3
		}
		step := ringR + ringR/2
		startX := cx - int32(float64(step)*1.5)
		for i := 0; i < 4; i++ {
			rx := startX + int32(i)*step
			fnEllipse.Call(uintptr(hdc), uintptr(rx-ringR), uintptr(cy-ringR), uintptr(rx+ringR+1), uintptr(cy+ringR+1))
		}
		fnSelectObject.Call(uintptr(hdc), op)
		fnSelectObject.Call(uintptr(hdc), ob)
		fnDeleteObject.Call(pen)
		return

	case "roundel", "star", "oval":
		br, _, _ := fnCreateSolidBrush.Call(gRGB(pri.r, pri.g, pri.b))
		pen, _, _ := fnCreatePen.Call(gPSSolid, 2, gRGB(acc.r, acc.g, acc.b))
		ob, _, _ := fnSelectObject.Call(uintptr(hdc), br)
		op, _, _ := fnSelectObject.Call(uintptr(hdc), pen)
		if spec.Shape == "oval" {
			padY := size / 7
			fnEllipse.Call(uintptr(hdc), uintptr(x+1), uintptr(y+padY), uintptr(x+size-1), uintptr(y+size-padY))
		} else {
			fnEllipse.Call(uintptr(hdc), uintptr(cx-r), uintptr(cy-r), uintptr(cx+r), uintptr(cy+r))
		}
		fnSelectObject.Call(uintptr(hdc), op)
		fnSelectObject.Call(uintptr(hdc), ob)
		fnDeleteObject.Call(pen)
		fnDeleteObject.Call(br)

	case "shield":
		fillGradRectV(hdc, x+2, y+2, x+size-2, y+size-2, pri, bg)
		frameSolidRect(hdc, x+1, y+1, x+size-1, y+size-1, acc.r, acc.g, acc.b)
		drawLine(hdc, x+3, y+4, x+size-3, y+4, 2, acc.r, acc.g, acc.b)

	case "diamond":
		fillGradRectV(hdc, x+2, y+2, x+size-2, y+size-2, bg, pri)
		frameSolidRect(hdc, x+1, y+1, x+size-1, y+size-1, pri.r, pri.g, pri.b)
		drawLine(hdc, cx, y+2, x+size-3, cy, 2, acc.r, acc.g, acc.b)
		drawLine(hdc, x+size-3, cy, cx, y+size-3, 2, acc.r, acc.g, acc.b)
		drawLine(hdc, cx, y+size-3, x+2, cy, 2, acc.r, acc.g, acc.b)
		drawLine(hdc, x+2, cy, cx, y+2, 2, acc.r, acc.g, acc.b)

	default: // "hex"
		fillGradRectV(hdc, x+1, y+1, x+size-1, y+size-1, pri, bg)
		frameSolidRect(hdc, x+1, y+1, x+size-1, y+size-1, acc.r, acc.g, acc.b)
	}

	mono := spec.Monogram
	if len(mono) > 3 {
		mono = mono[:3]
	}
	drawTextAt(hdc, font, mono, x+1, y+1, x+size-1, y+size-1, 0xFF, 0xFF, 0xFF, gDTCenter|gDTVCenter|gDTSingleLine)
}

func (g *guiAppState) abrirDialogoCatalogoVehiculos() {
	if activeVehicleDBDlg != nil && activeVehicleDBDlg.hwnd != 0 {
		fnShowWindow.Call(uintptr(activeVehicleDBDlg.hwnd), 9) // SW_RESTORE
		fnSetFocus.Call(uintptr(activeVehicleDBDlg.edtQuery))
		return
	}

	cls := utf16Ptr("BinolsVehDBDlgClass")
	hCur, _, _ := fnLoadCursorW.Call(0, gIDCArrow)
	hIconBig, hIconSm := crearIconosPikachu()
	wc := gWndClassExW{
		cbSize:        uint32(unsafe.Sizeof(gWndClassExW{})),
		style:         0x0008, // CS_DBLCLKS
		lpfnWndProc:   syscall.NewCallback(vehicleDBDlgWndProc),
		hInstance:     g.hInst,
		hIcon:         hIconBig,
		hCursor:       syscall.Handle(hCur),
		hbrBackground: g.brushBg,
		lpszClassName: cls,
		hIconSm:       hIconSm,
	}
	fnRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	initQuery := ""
	if g.perfilECU.Familia != "" && g.img != nil {
		// Pre-filtrar suavemente si aún no hay vehículo configurado
		if g.proyecto == nil || g.proyecto.Metadata.Vehicle == "" {
			initQuery = g.perfilECU.Familia
		}
	}
	entries := binols.BuscarVehiculosDB("", initQuery, 200)
	if len(entries) == 0 {
		initQuery = ""
		entries = binols.BuscarVehiculosDB("", "", 200)
	}

	dlg := &vehicleDBDialogState{
		parent:  g,
		entries: entries,
		selIdx:  0,
	}
	activeVehicleDBDlg = dlg

	style := uint32(gWSOverlappedWindow | gWSVisible | gWSClipChildren)
	dlgW, dlgH := ajustarTamanoVentanaCliente(860, 480, style, 0)
	owner := g.hwnd
	if activeProjPropsDlg != nil && activeProjPropsDlg.hwnd != 0 {
		owner = activeProjPropsDlg.hwnd
	}
	px, py := centrarVentanaSobrePadre(owner, dlgW, dlgH)

	hwnd, _, _ := fnCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(cls)),
		uintptr(unsafe.Pointer(utf16Ptr("Binols 7.2.2 — "+tr("vdb_dlg_title", "Catálogo de Vehículos, Motores y ECUs")))),
		uintptr(style),
		uintptr(px), uintptr(py), uintptr(dlgW), uintptr(dlgH),
		uintptr(owner), 0, uintptr(g.hInst), 0,
	)
	if hwnd == 0 {
		activeVehicleDBDlg = nil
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

	dlg.lblBrand = mkLbl(tr("vdb_brand_lbl", "Marca:"), 16, 18, 68, 22)
	dlg.btnBrand = mkBtn(tr("all", "Todas")+" ▾", 88, 13, 210, 28, idVdbBtnBrand)

	dlg.lblSearch = mkLbl(tr("vdb_search_lbl", "Buscar:"), 312, 18, 86, 22)
	ed, _, _ := fnCreateWindowExW.Call(0,
		uintptr(unsafe.Pointer(utf16Ptr("EDIT"))),
		uintptr(unsafe.Pointer(utf16Ptr(initQuery))),
		gWSChild|gWSVisible|gWSTabStop|gWSBorder|gESAutoHScroll,
		402, 14, 258, 26,
		uintptr(dlg.hwnd), idVdbEdtQuery, uintptr(g.hInst), 0)
	fnSendMessageW.Call(ed, gWMSetFont, uintptr(g.fontMono), 1)
	dlg.edtQuery = syscall.Handle(ed)

	dlg.btnApply = mkBtn(tr("vdb_btn_apply", "Usar en proyecto"), 430, 436, 180, 30, idVdbBtnApply)
	dlg.btnClose = mkBtn(tr("btn_close", "Cerrar"), 618, 436, 106, 30, idVdbBtnClose)

	dlg.refreshFilter()
	dlg.relayout()
	fnShowWindow.Call(uintptr(dlg.hwnd), gSWShow)
	fnUpdateWindow.Call(uintptr(dlg.hwnd))
	fnSetFocus.Call(uintptr(dlg.edtQuery))
}

func (dlg *vehicleDBDialogState) refreshFilter() {
	if dlg == nil {
		return
	}
	q := getCtrlText(dlg.edtQuery)
	dlg.entries = binols.BuscarVehiculosDB(dlg.selectedBrd, q, 250)
	dlg.selIdx = 0
	dlg.scroll = 0
	fnInvalidateRect.Call(uintptr(dlg.hwnd), 0, 0)
}

func (dlg *vehicleDBDialogState) applySelectedVehicle() {
	if dlg == nil || dlg.parent == nil || dlg.selIdx < 0 || dlg.selIdx >= len(dlg.entries) {
		return
	}
	g := dlg.parent
	v := dlg.entries[dlg.selIdx]
	vehFull := strings.TrimSpace(v.Brand + " " + v.Model + " " + v.Generation)
	engFull := v.Engine
	if v.PowerHP > 0 {
		engFull += fmt.Sprintf(" (%d HP / %s)", v.PowerHP, v.Fuel)
	}
	if v.Gearbox != "" {
		engFull += " · " + v.Gearbox
	}

	if g.img != nil && g.asegurarProyectoInicializado() {
		g.proyecto.Metadata.Brand = v.Brand
		g.proyecto.Metadata.Model = v.Model
		g.proyecto.Metadata.Generation = v.Generation
		g.proyecto.Metadata.Vehicle = vehFull
		g.proyecto.Metadata.Engine = engFull
		g.proyecto.Metadata.FuelType = v.Fuel
		g.proyecto.Metadata.PowerHP = v.PowerHP
		g.proyecto.Metadata.Gearbox = v.Gearbox
		g.proyecto.Metadata.EcuType = v.EcuFamily
		g.dirty = true
		g.programarAutosave()
	}
	// Si Propiedades del Proyecto está abierto, rellenar sus cajas en vivo
	if activeProjPropsDlg != nil && activeProjPropsDlg.hwnd != 0 {
		setCtrlText(activeProjPropsDlg.edtVeh, vehFull)
		setCtrlText(activeProjPropsDlg.edtEng, engFull)
		setCtrlText(activeProjPropsDlg.edtEcu, v.EcuFamily)
		fnInvalidateRect.Call(uintptr(activeProjPropsDlg.hwnd), 0, 1)
	}
	g.actualizarTituloYEstado(fmt.Sprintf(tr("st_vdb_applied", "Vehículo seleccionado: %s"), v.EtiquetaCompleta()))
	fnDestroyWindow.Call(uintptr(dlg.hwnd))
}

func (dlg *vehicleDBDialogState) visibleRows() int {
	vis := int((dlg.listRect.Bottom - (dlg.listRect.Top + 26)) / 24)
	if vis < 1 {
		vis = 1
	}
	return vis
}

func (dlg *vehicleDBDialogState) relayout() {
	if dlg == nil || dlg.hwnd == 0 {
		return
	}
	var rc gRect
	fnGetClientRect.Call(uintptr(dlg.hwnd), uintptr(unsafe.Pointer(&rc)))
	cw := rc.Right - rc.Left
	ch := rc.Bottom - rc.Top
	if cw < 520 || ch < 320 {
		return
	}
	const pad = int32(16)
	embSize := int32(46)
	dlg.emblemRect = gRect{Left: cw - pad - embSize, Top: 10, Right: cw - pad, Bottom: 10 + embSize}

	fnMoveWindow.Call(uintptr(dlg.lblBrand), uintptr(pad), 18, 68, 22, 1)
	fnMoveWindow.Call(uintptr(dlg.btnBrand), uintptr(pad+72), 13, 196, 28, 1)

	srchX := pad + 280
	fnMoveWindow.Call(uintptr(dlg.lblSearch), uintptr(srchX), 18, 86, 22, 1)
	edtW := dlg.emblemRect.Left - 12 - (srchX + 90)
	if edtW < 100 {
		edtW = 100
	}
	fnMoveWindow.Call(uintptr(dlg.edtQuery), uintptr(srchX+90), 14, uintptr(edtW), 26, 1)

	footY := ch - 44
	fnMoveWindow.Call(uintptr(dlg.btnClose), uintptr(cw-pad-106), uintptr(footY), 106, 30, 1)
	fnMoveWindow.Call(uintptr(dlg.btnApply), uintptr(cw-pad-106-8-184), uintptr(footY), 184, 30, 1)

	listBot := footY - 10
	if listBot < 160 {
		listBot = 160
	}
	dlg.listRect = gRect{Left: pad, Top: 64, Right: cw - pad, Bottom: listBot}
	dlg.scroll = clampScrollPos(dlg.scroll, dlg.visibleRows(), len(dlg.entries))
	fnInvalidateRect.Call(uintptr(dlg.hwnd), 0, 0)
}

func vehicleDBDlgWndProc(hwnd syscall.Handle, msg uint32, wParam, lParam uintptr) uintptr {
	dlg := activeVehicleDBDlg
	if dlg == nil || dlg.hwnd != hwnd {
		r, _, _ := fnDefWindowProcW.Call(uintptr(hwnd), uintptr(msg), wParam, lParam)
		return r
	}
	g := dlg.parent
	switch msg {
	case gWMGetMinMaxInfo:
		if lParam != 0 {
			mmi := (*aiMinMaxInfo)(ptrFromLParam(lParam))
			mmi.MinTrackSize.X = 620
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
			dibujarBotonDialogoOscuro(dis, dis.ctlID == idVdbBtnApply, false, g.fontUI)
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

				// Emblema vectorial de la fila activa o marca filtrada
				emBrand := dlg.selectedBrd
				if dlg.selIdx >= 0 && dlg.selIdx < len(dlg.entries) {
					emBrand = dlg.entries[dlg.selIdx].Brand
				}
				er := dlg.emblemRect
				dibujarEmblemaMarcaGDI(dc, g.fontBold, er.Left, er.Top, er.Right-er.Left, binols.ObtenerEmblemaMarca(emBrand))

				rc := dlg.listRect
				fillSolidRect(dc, rc.Left, rc.Top, rc.Right, rc.Bottom, th.Panel.r, th.Panel.g, th.Panel.b)
				frameSolidRect(dc, rc.Left, rc.Top, rc.Right, rc.Bottom, th.Border.r, th.Border.g, th.Border.b)
				fillSolidRect(dc, rc.Left+1, rc.Top+1, rc.Right-1, rc.Top+24, th.Surface.r, th.Surface.g, th.Surface.b)
				drawLine(dc, rc.Left+1, rc.Top+24, rc.Right-1, rc.Top+24, 1, th.Border.r, th.Border.g, th.Border.b)
				drawTextAt(dc, g.fontMono, tr("vdb_list_hdr", "Marca / Modelo        | Motor              | HP  | ECU                     | Caja"),
					rc.Left+8, rc.Top+2, rc.Right-18, rc.Top+24, th.Muted.r, th.Muted.g, th.Muted.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000|0x00000800)

				rowH := int32(24)
				visRows := dlg.visibleRows()
				dlg.scroll = clampScrollPos(dlg.scroll, visRows, len(dlg.entries))
				needSB := len(dlg.entries) > visRows
				contentR := rc.Right - 2
				if needSB {
					contentR = rc.Right - 16
				}
				for i := 0; i < visRows; i++ {
					idx := dlg.scroll + i
					if idx < 0 || idx >= len(dlg.entries) {
						break
					}
					v := dlg.entries[idx]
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
					veh := v.Brand + " " + v.Model
					if len([]rune(veh)) > 21 {
						veh = string([]rune(veh)[:20]) + "…"
					}
					eng := v.Engine
					if len([]rune(eng)) > 18 {
						eng = string([]rune(eng)[:17]) + "…"
					}
					ecu := v.EcuFamily
					if len([]rune(ecu)) > 23 {
						ecu = string([]rune(ecu)[:22]) + "…"
					}
					line := fmt.Sprintf("%-21s | %-18s | %-3d | %-23s | %s", veh, eng, v.PowerHP, ecu, v.Gearbox)
					drawTextAt(dc, g.fontMono, line,
						rc.Left+8, ry, contentR-4, ry+rowH, th.Text.r, th.Text.g, th.Text.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000|0x00000800)
				}
				if needSB {
					dlg.vScroll.Draw(dc, rc.Right-15, rc.Top+25, rc.Right-1, rc.Bottom-1, dlg.scroll, visRows, len(dlg.entries))
				} else {
					dlg.vScroll.visible = false
				}

				cntInfo := fmt.Sprintf(tr("vdb_count_fmt", "%d / %d configuraciones offline (0 llamadas de red)"),
					len(dlg.entries), binols.TotalVehiculosDB())
				drawTextAt(dc, g.fontUI, cntInfo, 16, h-40, w-320, h-14, th.Muted.r, th.Muted.g, th.Muted.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000)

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
	case 0x020A: // WM_MOUSEWHEEL
		delta := int16((wParam >> 16) & 0xFFFF)
		next := dlg.scroll
		if delta > 0 {
			next -= 3
		} else if delta < 0 {
			next += 3
		}
		next = clampScrollPos(next, dlg.visibleRows(), len(dlg.entries))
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
			if idx >= 0 && idx < len(dlg.entries) {
				dlg.selIdx = idx
				fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			}
		}
		return 0
	case 0x0203: // WM_LBUTTONDBLCLK
		x := int32(int16(lParam & 0xFFFF))
		y := int32(int16((lParam >> 16) & 0xFFFF))
		rc := dlg.listRect
		if x >= rc.Left && x < rc.Right-16 && y >= rc.Top+26 && y <= rc.Bottom {
			idx := dlg.scroll + int((y-(rc.Top+26))/24)
			if idx >= 0 && idx < len(dlg.entries) {
				dlg.selIdx = idx
				dlg.applySelectedVehicle()
			}
		}
		return 0
	case gWMCommand:
		id := int(wParam & 0xFFFF)
		notif := int((wParam >> 16) & 0xFFFF)
		brands := binols.ListarMarcasVehiculoDB()
		if id == idVdbPopBrandBase {
			dlg.selectedBrd = ""
			setCtrlText(dlg.btnBrand, tr("all", "Todas")+" ▾")
			dlg.refreshFilter()
			return 0
		}
		if id > idVdbPopBrandBase && id <= idVdbPopBrandBase+len(brands) {
			bIdx := id - idVdbPopBrandBase - 1
			dlg.selectedBrd = brands[bIdx]
			lbl := dlg.selectedBrd
			if len([]rune(lbl)) > 20 {
				lbl = string([]rune(lbl)[:19]) + "…"
			}
			setCtrlText(dlg.btnBrand, lbl+" ▾")
			dlg.refreshFilter()
			return 0
		}
		switch id {
		case idVdbBtnBrand:
			items := make([]darkMenuItem, 0, len(brands)+1)
			items = append(items, darkMenuItem{
				id:      idVdbPopBrandBase,
				label:   tr("all", "Todas"),
				checked: dlg.selectedBrd == "",
			})
			for i, b := range brands {
				items = append(items, darkMenuItem{
					id:      uintptr(idVdbPopBrandBase + 1 + i),
					label:   b,
					checked: dlg.selectedBrd == b,
				})
			}
			g.mostrarPopupOscuroDialogo(hwnd, dlg.btnBrand, idVdbBtnBrand, items)
			return 0
		case idVdbEdtQuery:
			if notif == gENChange {
				dlg.refreshFilter()
			}
			return 0
		case idVdbBtnApply:
			dlg.applySelectedVehicle()
			return 0
		case idVdbBtnClose:
			fnDestroyWindow.Call(uintptr(hwnd))
			return 0
		}
	case gWMDestroy:
		activeVehicleDBDlg = nil
		return 0
	}
	r, _, _ := fnDefWindowProcW.Call(uintptr(hwnd), uintptr(msg), wParam, lParam)
	return r
}
