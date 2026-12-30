//go:build windows

// Portable Patches (.bpatch / .rxpatch / .rxpack), Map List (.csv/.json),
// WinOLS (.ols) Export, and Global Executive HTML Tune Report Hub Dialog for Binols 7.2.2.
// All patch applications route through RiskyChangeDialog + atomic rollback + .bproj v2 snapshot.
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"

	"binols"
)

const (
	idMenuPatchesHub = 1612
	idMenuExportOLS  = 1613
	idMenuTuneReport = 1614
	idMenuMapListIO  = 1615

	idPtEdtName    = 4001
	idPtBtnMode    = 4002
	idPtBtnCreate  = 4003
	idPtBtnLoad    = 4004
	idPtBtnApply   = 4005
	idPtBtnExpOLS  = 4006
	idPtBtnExpList = 4007
	idPtBtnImpList = 4008
	idPtBtnReport  = 4009
	idPtBtnClose   = 4010
)

type patchesDialogState struct {
	parent       *guiAppState
	hwnd         syscall.Handle
	modePortable bool
	loadedList   []*binols.BinolsPatch
	selPatch     int
	preview      binols.PatchPreview

	lblName    syscall.Handle
	edtName    syscall.Handle
	btnMode    syscall.Handle
	btnCreate  syscall.Handle
	btnLoad    syscall.Handle
	btnApply   syscall.Handle
	btnExpOLS  syscall.Handle
	btnExpList syscall.Handle
	btnImpList syscall.Handle
	btnReport  syscall.Handle
	btnClose   syscall.Handle

	listRect gRect
	scroll   int
	vScroll  darkVScrollBar
}

var activePatchesDlg *patchesDialogState

// exportarProyectoOLSGUI exporta el proyecto actual a un archivo .ols clean-room con aviso honesto.
func (g *guiAppState) exportarProyectoOLSGUI() {
	if g.img == nil {
		g.actualizarTituloYEstado(tr("st_open_bin_first", "Open a main binary (Ctrl+B) first."))
		return
	}
	defName := "binols_export.ols"
	if g.proyecto != nil && g.proyecto.Name != "" {
		defName = g.proyecto.Name + ".ols"
	} else if g.binPath != "" {
		defName = strings.TrimSuffix(filepath.Base(g.binPath), filepath.Ext(g.binPath)) + ".ols"
	}
	flt := makeFilterUTF16("WinOLS Project (*.ols)", "*.ols", tr("flt_all", "All Files (*.*)"), "*.*")
	dst, ok := dialogGuardarArchivo(g.hwnd, tr("m_export_ols", "Exportar proyecto WinOLS (.ols)..."), defName, flt)
	if !ok {
		return
	}
	if filepath.Ext(dst) == "" {
		dst += ".ols"
	}
	if !g.preguntarGuardarNuevaVersionAlExportar(dst) {
		return
	}
	rep, err := binols.GuardarProyectoOLSArchivo(dst, g.proyecto, g.imgOrig, g.img, g.ecu)
	if err != nil {
		g.actualizarTituloYEstado(fmt.Sprintf("Error .ols: %v", err))
		return
	}
	warnTag := ""
	if len(rep.Warnings) > 0 {
		warnTag = fmt.Sprintf(" [%d aviso(s)]", len(rep.Warnings))
	}
	g.actualizarTituloYEstado(fmt.Sprintf(tr("st_ols_exported", "Exportado .ols: %s (%d ver., %d mapas)%s"),
		filepath.Base(dst), rep.VersionsExported, rep.MapsExported, warnTag))
}

// generarInformeHTMLGlobalGUI genera el informe ejecutivo imprimible a PDF (Stock vs Modificado).
func (g *guiAppState) generarInformeHTMLGlobalGUI() {
	if g.img == nil || len(g.imgOrig) == 0 {
		g.actualizarTituloYEstado(tr("st_open_bin_first", "Open a main binary (Ctrl+B) first."))
		return
	}
	g.asegurarProyectoInicializado()
	defName := "Binols_Tune_Report.html"
	if g.proyecto != nil && g.proyecto.Name != "" {
		defName = g.proyecto.Name + "_Report.html"
	}
	flt := makeFilterUTF16(tr("flt_html_rep", "Printable HTML Report (*.html)"), "*.html", tr("flt_all", "All Files (*.*)"), "*.*")
	dst, ok := dialogGuardarArchivo(g.hwnd, tr("m_tune_report", "Generar Informe HTML Global (PDF)..."), defName, flt)
	if !ok {
		return
	}
	if filepath.Ext(dst) == "" {
		dst += ".html"
	}
	data := binols.ConstruirTuneReportData(g.proyecto, g.imgOrig, g.img.ABin(), g.hexOriginAddr(), g.ecu)
	htmlStr := binols.GenerarInformeEjecutivoHTML(data)
	if err := os.WriteFile(dst, []byte(htmlStr), 0644); err != nil {
		g.actualizarTituloYEstado(fmt.Sprintf("Error HTML: %v", err))
		return
	}
	g.actualizarTituloYEstado(fmt.Sprintf(tr("st_report_saved", "Informe HTML guardado: %s (%d mapas modificados, %d B diff)"),
		filepath.Base(dst), len(data.ModifiedMaps), data.Metrics.DiffBytes))
}

// exportarListaMapasGUI exporta la lista de definiciones de mapas del ECU en .csv o .json.
func (g *guiAppState) exportarListaMapasGUI() {
	if g.ecu == nil || len(g.ecu.Caracteristicas) == 0 {
		g.actualizarTituloYEstado(tr("no_items", "No items loaded"))
		return
	}
	flt := makeFilterUTF16(tr("flt_maplist_csv", "CSV Map List (*.csv)"), "*.csv", tr("flt_maplist_json", "JSON Map List (*.json)"), "*.json")
	dst, ok := dialogGuardarArchivo(g.hwnd, tr("pt_btn_explist", "Exportar lista de mapas (.csv/.json)..."), "maps_list.csv", flt)
	if !ok {
		return
	}
	ext := strings.ToLower(filepath.Ext(dst))
	if ext == ".json" {
		raw, err := binols.ExportarListaMapasJSON(g.ecu, g.img)
		if err != nil {
			return
		}
		_ = os.WriteFile(dst, raw, 0644)
	} else {
		if ext == "" {
			dst += ".csv"
		}
		csvTxt := binols.ExportarListaMapasCSV(g.ecu, g.img)
		_ = os.WriteFile(dst, []byte(csvTxt), 0644)
	}
	g.actualizarTituloYEstado(fmt.Sprintf(tr("st_maplist_exp", "Lista de mapas exportada: %s (%d mapas)"),
		filepath.Base(dst), len(g.ecu.Caracteristicas)))
}

// importarListaMapasGUI importa definiciones de mapas desde .csv o .json y las fusiona en el ECU activo.
func (g *guiAppState) importarListaMapasGUI() {
	flt := makeFilterUTF16(tr("flt_maplist_all", "Map List (*.csv;*.json)"), "*.csv;*.json", tr("flt_all", "All Files (*.*)"), "*.*")
	src, ok := dialogAbrirArchivo(g.hwnd, tr("pt_btn_implist", "Importar lista de mapas (.csv/.json)..."), flt)
	if !ok {
		return
	}
	raw, err := os.ReadFile(src)
	if err != nil {
		return
	}
	var imp *binols.Ecu
	if strings.EqualFold(filepath.Ext(src), ".json") {
		imp, err = binols.ImportarListaMapasJSON(raw)
	} else {
		imp, err = binols.ImportarListaMapasCSV(string(raw), filepath.Base(src))
	}
	if err != nil || imp == nil {
		g.actualizarTituloYEstado(fmt.Sprintf("Error lista mapas: %v", err))
		return
	}
	if g.ecu == nil {
		g.ecu = imp
	} else {
		if g.ecu.CompuMethods == nil {
			g.ecu.CompuMethods = map[string]binols.CompuMethod{}
		}
		for k, v := range imp.CompuMethods {
			g.ecu.CompuMethods[k] = v
		}
		g.ecu.Caracteristicas = append(g.ecu.Caracteristicas, imp.Caracteristicas...)
	}
	g.refrescarLista()
	g.programarAutosave()
	g.actualizarTituloYEstado(fmt.Sprintf(tr("st_maplist_imp", "Lista importada: +%d mapa(s) desde %s"),
		len(imp.Caracteristicas), filepath.Base(src)))
}

func (g *guiAppState) abrirDialogoParchesYFormatos() {
	if activePatchesDlg != nil && activePatchesDlg.hwnd != 0 {
		fnShowWindow.Call(uintptr(activePatchesDlg.hwnd), 9) // SW_RESTORE
		fnSetFocus.Call(uintptr(activePatchesDlg.hwnd))
		return
	}

	cls := utf16Ptr("BinolsPatchesDlgClass")
	hCur, _, _ := fnLoadCursorW.Call(0, gIDCArrow)
	hIconBig, hIconSm := crearIconosPikachu()
	wc := gWndClassExW{
		cbSize:        uint32(unsafe.Sizeof(gWndClassExW{})),
		lpfnWndProc:   syscall.NewCallback(patchesDlgWndProc),
		hInstance:     g.hInst,
		hIcon:         hIconBig,
		hCursor:       syscall.Handle(hCur),
		hbrBackground: g.brushBg,
		lpszClassName: cls,
		hIconSm:       hIconSm,
	}
	fnRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	dlg := &patchesDialogState{
		parent:       g,
		modePortable: true,
	}
	activePatchesDlg = dlg

	style := uint32(gWSOverlappedWindow | gWSVisible | gWSClipChildren)
	dlgW, dlgH := ajustarTamanoVentanaCliente(820, 480, style, 0)
	px, py := centrarVentanaSobrePadre(g.hwnd, dlgW, dlgH)

	hwnd, _, _ := fnCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(cls)),
		uintptr(unsafe.Pointer(utf16Ptr("Binols 7.2.2 — "+tr("pt_dlg_title", "Parches Portables (.bpatch/.rxpatch), .ols e Informe HTML")))),
		uintptr(style),
		uintptr(px), uintptr(py), uintptr(dlgW), uintptr(dlgH),
		uintptr(g.hwnd), 0, uintptr(g.hInst), 0,
	)
	if hwnd == 0 {
		activePatchesDlg = nil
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

	defPatchName := "Stage1_Patch"
	if g.proyecto != nil && g.proyecto.Name != "" {
		defPatchName = g.proyecto.Name + "_Patch"
	}
	dlg.lblName = mkLbl(tr("pt_name_lbl", "Nombre parche:"), 16, 18, 156, 22)
	dlg.edtName = mkEdt(defPatchName, 178, 14, 318, 26, idPtEdtName)
	dlg.btnMode = mkBtn(dlg.modeLabel(), 504, 13, 300, 28, idPtBtnMode)

	dlg.btnCreate = mkBtn(tr("pt_btn_create", "Exportar .bpatch..."), 16, 50, 174, 28, idPtBtnCreate)
	dlg.btnLoad = mkBtn(tr("pt_btn_load", "Cargar parche..."), 198, 50, 170, 28, idPtBtnLoad)
	dlg.btnApply = mkBtn(tr("pt_btn_apply", "Aplicar parche (Seguro)"), 376, 50, 198, 28, idPtBtnApply)

	dlg.btnExpOLS = mkBtn(tr("pt_btn_expols", "Exportar .ols"), 16, 86, 142, 28, idPtBtnExpOLS)
	dlg.btnExpList = mkBtn(tr("pt_btn_explist_short", "Exportar CSV/JSON"), 166, 86, 168, 28, idPtBtnExpList)
	dlg.btnImpList = mkBtn(tr("pt_btn_implist_short", "Importar CSV/JSON"), 342, 86, 168, 28, idPtBtnImpList)
	dlg.btnReport = mkBtn(tr("pt_btn_report", "Informe HTML (PDF)"), 518, 86, 176, 28, idPtBtnReport)

	dlg.btnClose = mkBtn(tr("btn_close", "Cerrar"), 634, 436, 110, 30, idPtBtnClose)

	dlg.relayout()
	fnShowWindow.Call(uintptr(dlg.hwnd), gSWShow)
	fnUpdateWindow.Call(uintptr(dlg.hwnd))
}

func (dlg *patchesDialogState) modeLabel() string {
	if dlg.modePortable {
		return tr("pt_mode_portable", "Modo: Portable por Mapa (Phys)")
	}
	return tr("pt_mode_binary", "Modo: Binario Exacto (Hex)")
}

func (dlg *patchesDialogState) visibleRows() int {
	vis := int((dlg.listRect.Bottom - (dlg.listRect.Top + 26)) / 24)
	if vis < 1 {
		vis = 1
	}
	return vis
}

func (dlg *patchesDialogState) relayout() {
	if dlg == nil || dlg.hwnd == 0 {
		return
	}
	var rc gRect
	fnGetClientRect.Call(uintptr(dlg.hwnd), uintptr(unsafe.Pointer(&rc)))
	cw := rc.Right - rc.Left
	ch := rc.Bottom - rc.Top
	if cw < 620 || ch < 340 {
		return
	}
	const pad = int32(16)
	lblW := int32(156)
	modeW := int32(300)
	fnMoveWindow.Call(uintptr(dlg.lblName), uintptr(pad), 18, uintptr(lblW), 22, 1)
	edtX := pad + lblW + 6
	edtW := cw - pad - edtX - modeW - 8
	if edtW < 140 {
		edtW = 140
	}
	fnMoveWindow.Call(uintptr(dlg.edtName), uintptr(edtX), 14, uintptr(edtW), 26, 1)
	fnMoveWindow.Call(uintptr(dlg.btnMode), uintptr(cw-pad-modeW), 13, uintptr(modeW), 28, 1)

	row1W := (cw - 2*pad - 2*8) / 3
	fnMoveWindow.Call(uintptr(dlg.btnCreate), uintptr(pad), 50, uintptr(row1W), 28, 1)
	fnMoveWindow.Call(uintptr(dlg.btnLoad), uintptr(pad+row1W+8), 50, uintptr(row1W), 28, 1)
	fnMoveWindow.Call(uintptr(dlg.btnApply), uintptr(pad+2*(row1W+8)), 50, uintptr(cw-pad-(pad+2*(row1W+8))), 28, 1)

	row2W := (cw - 2*pad - 3*8) / 4
	fnMoveWindow.Call(uintptr(dlg.btnExpOLS), uintptr(pad), 86, uintptr(row2W), 28, 1)
	fnMoveWindow.Call(uintptr(dlg.btnExpList), uintptr(pad+row2W+8), 86, uintptr(row2W), 28, 1)
	fnMoveWindow.Call(uintptr(dlg.btnImpList), uintptr(pad+2*(row2W+8)), 86, uintptr(row2W), 28, 1)
	fnMoveWindow.Call(uintptr(dlg.btnReport), uintptr(pad+3*(row2W+8)), 86, uintptr(cw-pad-(pad+3*(row2W+8))), 28, 1)

	footY := ch - 44
	fnMoveWindow.Call(uintptr(dlg.btnClose), uintptr(cw-pad-112), uintptr(footY), 112, 30, 1)

	listBot := footY - 10
	if listBot < 200 {
		listBot = 200
	}
	dlg.listRect = gRect{Left: pad, Top: 126, Right: cw - pad, Bottom: listBot}
	dlg.scroll = clampScrollPos(dlg.scroll, dlg.visibleRows(), len(dlg.preview.Rows))
	fnInvalidateRect.Call(uintptr(dlg.hwnd), 0, 0)
}

func (dlg *patchesDialogState) refreshPreview() {
	if dlg == nil || dlg.parent == nil || len(dlg.loadedList) == 0 || dlg.selPatch < 0 || dlg.selPatch >= len(dlg.loadedList) {
		return
	}
	if dlg.parent.img != nil {
		dlg.preview = binols.PrevisualizarParche(dlg.loadedList[dlg.selPatch], dlg.parent.img, dlg.parent.ecu)
	}
	dlg.scroll = 0
	fnInvalidateRect.Call(uintptr(dlg.hwnd), 0, 0)
}

func patchesDlgWndProc(hwnd syscall.Handle, msg uint32, wParam, lParam uintptr) uintptr {
	dlg := activePatchesDlg
	if dlg == nil || dlg.hwnd != hwnd {
		r, _, _ := fnDefWindowProcW.Call(uintptr(hwnd), uintptr(msg), wParam, lParam)
		return r
	}
	g := dlg.parent
	switch msg {
	case gWMGetMinMaxInfo:
		if lParam != 0 {
			mmi := (*aiMinMaxInfo)(ptrFromLParam(lParam))
			mmi.MinTrackSize.X = 720
			mmi.MinTrackSize.Y = 380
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
			dibujarBotonDialogoOscuro(dis, dis.ctlID == idPtBtnApply || dis.ctlID == idPtBtnCreate, false, g.fontUI)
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
					rc.Left+8, rc.Top+2, rc.Right-18, rc.Top+24, th.Muted.r, th.Muted.g, th.Muted.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000|0x00000800)

				rows := dlg.preview.Rows
				visRows := dlg.visibleRows()
				dlg.scroll = clampScrollPos(dlg.scroll, visRows, len(rows))
				needSB := len(rows) > visRows
				contentR := rc.Right - 2
				if needSB {
					contentR = rc.Right - 16
				}
				if len(rows) == 0 {
					dlg.vScroll.visible = false
					drawTextAt(dc, g.fontUI, tr("pt_empty_hint", "Carga un archivo .bpatch / .rxpatch / .rxpack para previsualizar o exporta tus cambios actuales."),
						rc.Left+12, rc.Top+34, rc.Right-12, rc.Top+62, th.Muted.r, th.Muted.g, th.Muted.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000|0x00000800)
				} else {
					for i := 0; i < visRows; i++ {
						idx := dlg.scroll + i
						if idx < 0 || idx >= len(rows) {
							break
						}
						r := rows[idx]
						ry := rc.Top + 26 + int32(i)*24
						if ry+24 > rc.Bottom-1 {
							break
						}
						if i%2 == 1 {
							alt := blendRGB(th.Panel, th.Surface, 0.40)
							fillSolidRect(dc, rc.Left+2, ry, contentR, ry+23, alt.r, alt.g, alt.b)
						}
						itNm := r.Item
						if len([]rune(itNm)) > 20 {
							itNm = string([]rune(itNm)[:19]) + "…"
						}
						col := th.Text
						if r.Conflict {
							col = rgbColor{0xF5, 0x9E, 0x0B}
						}
						line := fmt.Sprintf("%-20s | 0x%06X | %-12s -> %-12s | %s", itNm, r.Addr, r.Before, r.After, r.Delta)
						drawTextAt(dc, g.fontMono, line,
							rc.Left+8, ry, contentR-4, ry+24, col.r, col.g, col.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000|0x00000800)
					}
					if needSB {
						dlg.vScroll.Draw(dc, rc.Right-15, rc.Top+25, rc.Right-1, rc.Bottom-1, dlg.scroll, visRows, len(rows))
					} else {
						dlg.vScroll.visible = false
					}
				}

				sumTxt := fmt.Sprintf(tr("pt_summary_fmt", "Parche: %s  |  Mapas: %d  |  Bytes: %d  |  Conflictos: %d"),
					dlg.preview.PatchName, dlg.preview.MapsMatched, dlg.preview.BytesChange, dlg.preview.Conflicts)
				drawTextAt(dc, g.fontUI, sumTxt, 16, h-40, w-140, h-14, th.Muted.r, th.Muted.g, th.Muted.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000|0x00000800)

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
		next = clampScrollPos(next, dlg.visibleRows(), len(dlg.preview.Rows))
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
	case gWMCommand:
		switch int(wParam & 0xFFFF) {
		case idPtBtnMode:
			dlg.modePortable = !dlg.modePortable
			setCtrlText(dlg.btnMode, dlg.modeLabel())
			return 0
		case idPtBtnCreate:
			if g.img == nil || len(g.imgOrig) == 0 {
				return 0
			}
			mode := "binary"
			if dlg.modePortable {
				mode = "portable"
			}
			nm := strings.TrimSpace(getCtrlText(dlg.edtName))
			veh, ecuT, auth := "", "", ""
			if g.proyecto != nil {
				veh = g.proyecto.Metadata.Vehicle
				ecuT = g.proyecto.Metadata.EcuType
				auth = g.proyecto.Metadata.Author
			}
			pObj := binols.GenerarParcheDesdeDiff(g.imgOrig, g.img.ABin(), g.hexOriginAddr(), g.ecu, mode, nm, "", auth, veh, ecuT)
			flt := makeFilterUTF16(tr("flt_bpatch", "Binols Patch (*.bpatch)"), "*.bpatch", tr("flt_json_patch", "JSON Patch (*.rxpatch;*.json)"), "*.rxpatch;*.json")
			if dst, ok := dialogGuardarArchivo(hwnd, tr("pt_btn_create", "Exportar .bpatch..."), nm+".bpatch", flt); ok {
				if filepath.Ext(dst) == "" {
					dst += ".bpatch"
				}
				if raw, err := json.MarshalIndent(pObj, "", "  "); err == nil {
					_ = os.WriteFile(dst, raw, 0644)
					dlg.loadedList = []*binols.BinolsPatch{pObj}
					dlg.selPatch = 0
					dlg.refreshPreview()
					g.actualizarTituloYEstado(fmt.Sprintf(tr("st_bpatch_saved", "Parche guardado: %s (%d mapas, %d bloques)"),
						filepath.Base(dst), len(pObj.MapDeltas), len(pObj.BinaryChunks)))
				}
			}
			return 0
		case idPtBtnLoad:
			flt := makeFilterUTF16(tr("flt_patches", "Patches (*.bpatch;*.rxpatch;*.rxpack;*.json)"), "*.bpatch;*.rxpatch;*.rxpack;*.json", tr("flt_all", "All Files (*.*)"), "*.*")
			if src, ok := dialogAbrirArchivo(hwnd, tr("pt_btn_load", "Cargar parche..."), flt); ok {
				if raw, err := os.ReadFile(src); err == nil {
					if list, errP := binols.ParsearParchesPortables(raw); errP == nil && len(list) > 0 {
						dlg.loadedList = list
						dlg.selPatch = 0
						dlg.refreshPreview()
					}
				}
			}
			return 0
		case idPtBtnApply:
			if g.img == nil || len(dlg.loadedList) == 0 || dlg.selPatch >= len(dlg.loadedList) {
				return 0
			}
			patch := dlg.loadedList[dlg.selPatch]
			dlg.refreshPreview()
			var rRows []riskyPreviewRow
			for _, pr := range dlg.preview.Rows {
				rRows = append(rRows, riskyPreviewRow{
					Item:   pr.Item,
					Addr:   fmt.Sprintf("0x%06X", pr.Addr),
					Before: pr.Before,
					After:  pr.After,
					Delta:  pr.Delta,
				})
			}
			ok, autoSnap := g.confirmarCambioDeRiesgoGUI(riskyChangeSpec{
				OperationName:   "Patch: " + patch.Name,
				ImpactMaps:      dlg.preview.MapsMatched,
				ImpactBytes:     dlg.preview.BytesChange,
				DefaultSnapshot: true,
				Rows:            rRows,
			})
			if !ok {
				return 0
			}
			var appliedMaps, appliedBytes int
			err := g.ejecutarTransaccionConRollback("Patch: "+patch.Name, autoSnap, func(report func(pct int, step string) bool) error {
				var errA error
				appliedMaps, appliedBytes, errA = binols.AplicarParcheEnImagen(patch, g.img, g.ecu)
				return errA
			})
			if err != nil {
				g.actualizarTituloYEstado(fmt.Sprintf("Error parche: %v", err))
			} else {
				g.sincronizarValorCeldaSeleccionada()
				g.actualizarTituloYEstado(fmt.Sprintf(tr("st_bpatch_applied", "Parche '%s' aplicado (%d mapas, %d B, Undo Ctrl+Z)"),
					patch.Name, appliedMaps, appliedBytes))
			}
			return 0
		case idPtBtnExpOLS:
			g.exportarProyectoOLSGUI()
			return 0
		case idPtBtnExpList:
			g.exportarListaMapasGUI()
			return 0
		case idPtBtnImpList:
			g.importarListaMapasGUI()
			return 0
		case idPtBtnReport:
			g.generarInformeHTMLGlobalGUI()
			return 0
		case idPtBtnClose:
			fnDestroyWindow.Call(uintptr(hwnd))
			return 0
		}
	case gWMDestroy:
		activePatchesDlg = nil
		return 0
	}
	r, _, _ := fnDefWindowProcW.Call(uintptr(hwnd), uintptr(msg), wParam, lParam)
	return r
}
