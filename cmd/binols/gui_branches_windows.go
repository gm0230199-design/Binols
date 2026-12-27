//go:build windows

// Quick Delta Branches Manager (Ctrl+Alt+B) & Asynchronous 1.5 s Crash-Recovery
// Autosave integration for .bproj v2 in Binols 7.2.2.
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package main

import (
	"fmt"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"

	"binols"
)

const (
	idMenuBranches = 1601

	idBrEdtName   = 3821
	idBrEdtNotes  = 3822
	idBrBtnCreate = 3823
	idBrBtnSwitch = 3824
	idBrBtnCmp    = 3825
	idBrBtnMerge  = 3826
	idBrBtnRename = 3827
	idBrBtnDelete = 3828
	idBrBtnClose  = 3829
)

type branchesDialogState struct {
	parent    *guiAppState
	hwnd      syscall.Handle
	lblName   syscall.Handle
	lblNotes  syscall.Handle
	edtName   syscall.Handle
	edtNotes  syscall.Handle
	btnCreate syscall.Handle
	btnSwitch syscall.Handle
	btnCmp    syscall.Handle
	btnMerge  syscall.Handle
	btnRename syscall.Handle
	btnDelete syscall.Handle
	btnClose  syscall.Handle

	listRect gRect
	selIdx   int
	scroll   int
	vScroll  darkVScrollBar
}

var activeBranchesDlg *branchesDialogState

// programarAutosave encola un volcado asíncrono (1.5 s debounce) en <proj>.bproj.autosave
// sin bloquear el hilo Win32 ni tocar el archivo principal del usuario.
func (g *guiAppState) programarAutosave() {
	if g == nil || g.img == nil || len(g.imgOrig) == 0 {
		return
	}
	if !g.asegurarProyectoInicializado() {
		return
	}
	if g.autosave == nil {
		g.autosave = binols.NuevoAutosaveDebouncer(binols.DefaultAutosaveDelay)
	}
	g.proyecto.ActualizarVersionActual(g.img.ABin())
	snap := g.proyecto.ClonarRapido()
	if snap == nil {
		return
	}
	dst := binols.RutaAutosaveProyecto(g.projPath, g.binPath)
	g.autosave.Schedule(dst, snap)
}

// limpiarAutosaveActual cancela autosaves pendientes y elimina el sidecar .autosave tras guardado limpio.
func (g *guiAppState) limpiarAutosaveActual() {
	if g == nil {
		return
	}
	if g.autosave != nil {
		g.autosave.Cancel()
	}
	binols.LimpiarAutosaveProyecto(g.projPath, g.binPath)
}

// verificarRecuperacionAutosaveInicio comprueba al arrancar si quedó una sesión interrumpida (.bproj.autosave)
// y ofrece recuperarla en 1 clic con diálogo oscuro nativo.
func (g *guiAppState) verificarRecuperacionAutosaveInicio() {
	if g == nil || g.hwnd == 0 || g.autoCloseMs > 0 {
		return
	}
	info, ok := binols.DetectarAutosaveRecuperable(g.projPath, g.binPath, "")
	if !ok || info == nil {
		return
	}
	body := fmt.Sprintf(
		tr("autosave_rec_body", "Se detectó una copia automática no guardada:\n\nProyecto: %s\nRama activa: %s (%d B modificados)\nFecha: %s\n\n¿Deseas recuperarla ahora?"),
		info.ProjectName, info.ActiveBranch, info.DiffBytes, info.UpdatedAt,
	)
	res := mostrarConfirmacionOscura(
		g.hwnd,
		"Binols 7.2.2 — "+tr("autosave_rec_title", "Recuperación automática"),
		tr("autosave_rec_hdr", "Sesión previa recuperable (.bproj.autosave)"),
		body,
		tr("autosave_btn_recover", "Recuperar sesión"),
		tr("autosave_btn_discard", "Descartar"),
		true,
	)
	if res == dlgResYes {
		g.cargarProyectoBProj(info.AutosavePath)
		if !strings.HasSuffix(strings.ToLower(info.TargetPath), ".autosave") && strings.HasSuffix(strings.ToLower(info.TargetPath), ".bproj") {
			g.projPath = info.TargetPath
		} else {
			g.projPath = ""
		}
		g.dirty = true
		g.actualizarTituloYEstado(fmt.Sprintf(tr("st_autosave_recovered", "Sesión recuperada: %s [%s, %d B diff]"),
			info.ProjectName, info.ActiveBranch, info.DiffBytes))
	} else {
		_ = binols.LimpiarAutosaveRutaDirecta(info.AutosavePath)
	}
}

func (g *guiAppState) abrirDialogoRamasProyecto() {
	if g.img == nil || len(g.imgOrig) == 0 {
		g.actualizarTituloYEstado(tr("st_open_bin_first", "Open a main binary (Ctrl+B) first."))
		return
	}
	if activeBranchesDlg != nil && activeBranchesDlg.hwnd != 0 {
		fnShowWindow.Call(uintptr(activeBranchesDlg.hwnd), 9) // SW_RESTORE
		fnSetFocus.Call(uintptr(activeBranchesDlg.hwnd))
		return
	}
	g.asegurarProyectoInicializado()
	if g.dirty {
		g.proyecto.ActualizarVersionActual(g.img.ABin())
	}

	cls := utf16Ptr("BinolsBranchesDlgClass")
	hCur, _, _ := fnLoadCursorW.Call(0, gIDCArrow)
	hIconBig, hIconSm := crearIconosPikachu()
	wc := gWndClassExW{
		cbSize:        uint32(unsafe.Sizeof(gWndClassExW{})),
		style:         0x0008, // CS_DBLCLKS
		lpfnWndProc:   syscall.NewCallback(branchesDlgWndProc),
		hInstance:     g.hInst,
		hIcon:         hIconBig,
		hCursor:       syscall.Handle(hCur),
		hbrBackground: g.brushBg,
		lpszClassName: cls,
		hIconSm:       hIconSm,
	}
	fnRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	dlg := &branchesDialogState{
		parent: g,
		selIdx: g.proyecto.ActiveVersion,
	}
	activeBranchesDlg = dlg

	style := uint32(gWSOverlappedWindow | gWSVisible | gWSClipChildren)
	dlgW, dlgH := ajustarTamanoVentanaCliente(800, 480, style, 0)
	px, py := centrarVentanaSobrePadre(g.hwnd, dlgW, dlgH)

	hwnd, _, _ := fnCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(cls)),
		uintptr(unsafe.Pointer(utf16Ptr("Binols 7.2.2 — "+tr("br_dlg_title", "Ramas Rápidas por Deltas (.bproj v2)")))),
		uintptr(style),
		uintptr(px), uintptr(py), uintptr(dlgW), uintptr(dlgH),
		uintptr(g.hwnd), 0, uintptr(g.hInst), 0,
	)
	if hwnd == 0 {
		activeBranchesDlg = nil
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

	defBranchName := fmt.Sprintf("Stage_Branch_%d", len(g.proyecto.Versions))
	dlg.lblName = mkLbl(tr("br_name_lbl", "Nombre de rama:"), 16, 18, 172, 22)
	dlg.edtName = mkEdt(defBranchName, 194, 14, 590, 26, idBrEdtName)

	dlg.lblNotes = mkLbl(tr("br_notes_lbl", "Notas / Objetivo:"), 16, 52, 172, 22)
	dlg.edtNotes = mkEdt("", 194, 48, 590, 26, idBrEdtNotes)

	dlg.btnCreate = mkBtn(tr("br_btn_create", "Crear rama delta"), 16, 86, 148, 30, idBrBtnCreate)
	dlg.btnSwitch = mkBtn(tr("br_btn_switch", "Activar"), 170, 86, 98, 30, idBrBtnSwitch)
	dlg.btnCmp = mkBtn(tr("br_btn_cmp", "Comparar Hex"), 274, 86, 126, 30, idBrBtnCmp)
	dlg.btnMerge = mkBtn(tr("br_btn_merge", "Fusionar en activa"), 406, 86, 150, 30, idBrBtnMerge)
	dlg.btnRename = mkBtn(tr("br_btn_rename", "Renombrar"), 562, 86, 102, 30, idBrBtnRename)

	dlg.btnDelete = mkBtn(tr("bm_btn_del", "Eliminar"), 16, 416, 114, 30, idBrBtnDelete)
	dlg.btnClose = mkBtn(tr("btn_close", "Cerrar"), 550, 416, 114, 30, idBrBtnClose)

	dlg.relayout()
	fnShowWindow.Call(uintptr(dlg.hwnd), gSWShow)
	fnUpdateWindow.Call(uintptr(dlg.hwnd))
	fnSetFocus.Call(uintptr(dlg.edtName))
}

func (dlg *branchesDialogState) visibleRows() int {
	vis := int((dlg.listRect.Bottom - (dlg.listRect.Top + 26)) / 24)
	if vis < 1 {
		vis = 1
	}
	return vis
}

func (dlg *branchesDialogState) relayout() {
	if dlg == nil || dlg.hwnd == 0 {
		return
	}
	var rc gRect
	fnGetClientRect.Call(uintptr(dlg.hwnd), uintptr(unsafe.Pointer(&rc)))
	cw := rc.Right - rc.Left
	ch := rc.Bottom - rc.Top
	if cw < 480 || ch < 320 {
		return
	}
	const pad = int32(16)
	edtX := int32(194)
	edtW := cw - pad - edtX
	if edtW < 160 {
		edtW = 160
	}
	fnMoveWindow.Call(uintptr(dlg.lblName), uintptr(pad), 18, 172, 22, 1)
	fnMoveWindow.Call(uintptr(dlg.edtName), uintptr(edtX), 14, uintptr(edtW), 26, 1)
	fnMoveWindow.Call(uintptr(dlg.lblNotes), uintptr(pad), 52, 172, 22, 1)
	fnMoveWindow.Call(uintptr(dlg.edtNotes), uintptr(edtX), 48, uintptr(edtW), 26, 1)

	// Distribuir los 5 botones de acción proporcionalmente para evitar recortes o solapamientos
	availBtnW := cw - 2*pad - 4*6
	wCreate := availBtnW * 23 / 100
	wSwitch := availBtnW * 14 / 100
	wCmp := availBtnW * 20 / 100
	wMerge := availBtnW * 26 / 100
	wRen := availBtnW - wCreate - wSwitch - wCmp - wMerge
	bx := pad
	fnMoveWindow.Call(uintptr(dlg.btnCreate), uintptr(bx), 86, uintptr(wCreate), 30, 1)
	bx += wCreate + 6
	fnMoveWindow.Call(uintptr(dlg.btnSwitch), uintptr(bx), 86, uintptr(wSwitch), 30, 1)
	bx += wSwitch + 6
	fnMoveWindow.Call(uintptr(dlg.btnCmp), uintptr(bx), 86, uintptr(wCmp), 30, 1)
	bx += wCmp + 6
	fnMoveWindow.Call(uintptr(dlg.btnMerge), uintptr(bx), 86, uintptr(wMerge), 30, 1)
	bx += wMerge + 6
	fnMoveWindow.Call(uintptr(dlg.btnRename), uintptr(bx), 86, uintptr(wRen), 30, 1)

	footY := ch - 44
	fnMoveWindow.Call(uintptr(dlg.btnDelete), uintptr(pad), uintptr(footY), 116, 30, 1)
	fnMoveWindow.Call(uintptr(dlg.btnClose), uintptr(cw-pad-116), uintptr(footY), 116, 30, 1)

	listBot := footY - 10
	if listBot < 190 {
		listBot = 190
	}
	dlg.listRect = gRect{Left: pad, Top: 126, Right: cw - pad, Bottom: listBot}
	total := 0
	if dlg.parent != nil && dlg.parent.proyecto != nil {
		total = len(dlg.parent.proyecto.Versions)
	}
	dlg.scroll = clampScrollPos(dlg.scroll, dlg.visibleRows(), total)
	fnInvalidateRect.Call(uintptr(dlg.hwnd), 0, 0)
}

func (dlg *branchesDialogState) ejecutarFusionSeleccionada() {
	g := dlg.parent
	if g == nil || g.proyecto == nil || g.img == nil {
		return
	}
	if dlg.selIdx < 0 || dlg.selIdx >= len(g.proyecto.Versions) || dlg.selIdx == g.proyecto.ActiveVersion {
		g.actualizarTituloYEstado(tr("br_sel_other", "Selecciona otra rama distinta a la activa para fusionar."))
		return
	}
	curBytes := g.img.ABin()
	mergedBytes, appliedBytes, err := g.proyecto.FusionarRamaEnActiva(dlg.selIdx, curBytes)
	if err != nil || appliedBytes == 0 {
		g.actualizarTituloYEstado(tr("st_no_diff", "No binary differences found"))
		return
	}
	cmp := binols.CompararFuentesHex64(curBytes, mergedBytes, g.proyecto.BaseAddr, 0, g.ecu, 64)
	var rows []riskyPreviewRow
	seenMaps := make(map[string]bool)
	for _, sp := range cmp.Spans {
		it := sp.MapName
		if it == "" {
			it = fmt.Sprintf("Hex (%d B)", sp.Length)
		} else {
			seenMaps[it] = true
		}
		if len(rows) < 120 {
			rows = append(rows, riskyPreviewRow{
				Item:   it,
				Addr:   fmt.Sprintf("0x%06X", sp.AddrA),
				Before: binols.FormatearMuestraHex(sp.SampleA, 4),
				After:  binols.FormatearMuestraHex(sp.SampleB, 4),
				Delta:  fmt.Sprintf("%d B", sp.Length),
			})
		}
	}
	srcVer := g.proyecto.Versions[dlg.selIdx]
	dstVer := g.proyecto.Versions[g.proyecto.ActiveVersion]
	opName := fmt.Sprintf("Merge %s -> %s", srcVer.Name, dstVer.Name)
	ok, autoSnap := g.confirmarCambioDeRiesgoGUI(riskyChangeSpec{
		OperationName:   opName,
		ImpactMaps:      len(seenMaps),
		ImpactBytes:     appliedBytes,
		DefaultSnapshot: true,
		Rows:            rows,
	})
	if !ok {
		return
	}
	_ = g.ejecutarTransaccionConRollback(opName, autoSnap, func(report func(pct int, step string) bool) error {
		return g.img.Write(g.proyecto.BaseAddr, mergedBytes)
	})
	g.proyecto.ActualizarVersionActual(g.img.ABin())
	g.sincronizarValorCeldaSeleccionada()
	fnInvalidateRect.Call(uintptr(dlg.hwnd), 0, 0)
	g.actualizarTituloYEstado(fmt.Sprintf(tr("st_br_merged", "Rama '%s' fusionada en '%s' (%d B aplicados, Undo Ctrl+Z)"),
		srcVer.Name, dstVer.Name, appliedBytes))
}

func branchesDlgWndProc(hwnd syscall.Handle, msg uint32, wParam, lParam uintptr) uintptr {
	dlg := activeBranchesDlg
	if dlg == nil || dlg.hwnd != hwnd {
		r, _, _ := fnDefWindowProcW.Call(uintptr(hwnd), uintptr(msg), wParam, lParam)
		return r
	}
	g := dlg.parent
	switch msg {
	case gWMGetMinMaxInfo:
		if lParam != 0 {
			mmi := (*aiMinMaxInfo)(ptrFromLParam(lParam))
			mmi.MinTrackSize.X = 560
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
			dibujarBotonDialogoOscuro(dis, dis.ctlID == idBrBtnCreate || dis.ctlID == idBrBtnSwitch, dis.ctlID == idBrBtnDelete, g.fontUI)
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
				drawTextAt(dc, g.fontMono, tr("br_list_hdr", "Est | ID   | Rama / Versión         | Padre | Diff B   | Notas"),
					rc.Left+8, rc.Top+2, rc.Right-18, rc.Top+24, th.Muted.r, th.Muted.g, th.Muted.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000)

				vers := []binols.ProyectoVersion(nil)
				actIdx := 0
				if g.proyecto != nil {
					vers = g.proyecto.Versions
					actIdx = g.proyecto.ActiveVersion
				}
				rowH := int32(24)
				visRows := dlg.visibleRows()
				dlg.scroll = clampScrollPos(dlg.scroll, visRows, len(vers))
				needSB := len(vers) > visRows
				contentR := rc.Right - 2
				if needSB {
					contentR = rc.Right - 16
				}
				for i := 0; i < visRows; i++ {
					idx := dlg.scroll + i
					if idx < 0 || idx >= len(vers) {
						break
					}
					v := vers[idx]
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
					mark := "   "
					if idx == actIdx {
						mark = " * "
					}
					nm := v.Name
					if len([]rune(nm)) > 22 {
						nm = string([]rune(nm)[:21]) + "…"
					}
					par := v.ParentID
					if par == "" {
						par = "—"
					}
					line := fmt.Sprintf("%-3s | %-4s | %-22s | %-5s | %-8d | %s", mark, v.ID, nm, par, v.DiffCount, v.Notes)
					col := th.Text
					if idx == actIdx {
						col = lightenRGB(th.Accent, 0.30)
					}
					drawTextAt(dc, g.fontMono, line,
						rc.Left+8, ry, contentR-4, ry+rowH, col.r, col.g, col.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000)
				}
				if needSB {
					dlg.vScroll.Draw(dc, rc.Right-15, rc.Top+25, rc.Right-1, rc.Bottom-1, dlg.scroll, visRows, len(vers))
				} else {
					dlg.vScroll.visible = false
				}

				// Resumen compacto en el pie
				projLbl := tr("no_file", "Sin archivo")
				if g.projPath != "" {
					projLbl = filepath.Base(g.projPath)
				}
				footInfo := fmt.Sprintf(".bproj v2: %s  |  %d %s", projLbl, len(vers), tr("br_count_lbl", "ramas/versiones"))
				drawTextAt(dc, g.fontUI, footInfo, 142, h-40, w-142, h-14, th.Muted.r, th.Muted.g, th.Muted.b, gDTCenter|gDTVCenter|gDTSingleLine|0x00008000)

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
		total := 0
		if g.proyecto != nil {
			total = len(g.proyecto.Versions)
		}
		next := dlg.scroll
		if delta > 0 {
			next -= 3
		} else if delta < 0 {
			next += 3
		}
		next = clampScrollPos(next, dlg.visibleRows(), total)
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
		if g.proyecto != nil && x >= rc.Left && x < contentR && y >= rc.Top+26 && y <= rc.Bottom {
			idx := dlg.scroll + int((y-(rc.Top+26))/24)
			if idx >= 0 && idx < len(g.proyecto.Versions) {
				dlg.selIdx = idx
				v := g.proyecto.Versions[idx]
				setCtrlText(dlg.edtName, v.Name)
				setCtrlText(dlg.edtNotes, v.Notes)
				fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			}
		}
		return 0
	case 0x0203: // WM_LBUTTONDBLCLK -> Activar rama
		x := int32(int16(lParam & 0xFFFF))
		y := int32(int16((lParam >> 16) & 0xFFFF))
		rc := dlg.listRect
		if g.proyecto != nil && x >= rc.Left && x < rc.Right-16 && y >= rc.Top+26 && y <= rc.Bottom {
			idx := dlg.scroll + int((y-(rc.Top+26))/24)
			if idx >= 0 && idx < len(g.proyecto.Versions) {
				dlg.selIdx = idx
				g.cambiarVersionProyectoGUI(idx)
				fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			}
		}
		return 0
	case gWMCommand:
		switch int(wParam & 0xFFFF) {
		case idBrBtnCreate:
			if g.proyecto != nil && g.img != nil {
				nm := strings.TrimSpace(getCtrlText(dlg.edtName))
				nt := strings.TrimSpace(getCtrlText(dlg.edtNotes))
				idx := g.proyecto.CrearRama(nm, nt, g.proyecto.ActiveVersion, g.img.ABin())
				if idx >= 0 {
					dlg.selIdx = idx
					g.programarAutosave()
					ver := g.proyecto.Versions[idx]
					g.actualizarTituloYEstado(fmt.Sprintf(tr("st_ver_created", "Nueva versión creada: %d/%d '%s' (%d B diff vs Original)"),
						idx+1, len(g.proyecto.Versions), ver.Name, ver.DiffCount))
					fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
				}
			}
			return 0
		case idBrBtnSwitch:
			if g.proyecto != nil && dlg.selIdx >= 0 && dlg.selIdx < len(g.proyecto.Versions) {
				g.cambiarVersionProyectoGUI(dlg.selIdx)
				fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			}
			return 0
		case idBrBtnCmp:
			if g.proyecto != nil && dlg.selIdx >= 0 && dlg.selIdx < len(g.proyecto.Versions) {
				g.abrirDialogoComparadorHexVersiones(g.proyecto.ActiveVersion, dlg.selIdx)
			}
			return 0
		case idBrBtnMerge:
			dlg.ejecutarFusionSeleccionada()
			return 0
		case idBrBtnRename:
			if g.proyecto != nil && dlg.selIdx >= 0 && dlg.selIdx < len(g.proyecto.Versions) {
				nm := strings.TrimSpace(getCtrlText(dlg.edtName))
				nt := strings.TrimSpace(getCtrlText(dlg.edtNotes))
				if g.proyecto.RenombrarVersion(dlg.selIdx, nm, nt) {
					g.programarAutosave()
					fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
				}
			}
			return 0
		case idBrBtnDelete:
			if g.proyecto != nil && dlg.selIdx > 0 && dlg.selIdx < len(g.proyecto.Versions) {
				_ = g.proyecto.EliminarVersion(dlg.selIdx)
				if dlg.selIdx >= len(g.proyecto.Versions) {
					dlg.selIdx = len(g.proyecto.Versions) - 1
				}
				g.cambiarVersionProyectoGUI(g.proyecto.ActiveVersion)
				g.programarAutosave()
				fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			}
			return 0
		case idBrBtnClose:
			fnDestroyWindow.Call(uintptr(hwnd))
			return 0
		}
	case gWMDestroy:
		activeBranchesDlg = nil
		return 0
	}
	r, _, _ := fnDefWindowProcW.Call(uintptr(hwnd), uintptr(msg), wParam, lParam)
	return r
}
