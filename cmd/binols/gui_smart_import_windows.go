//go:build windows

// Smart Similar .bin Import dialog & engine (G-P1-4):
//   - Analyzes similarity %, optimal alignment diffOffset, and IMMO/VIN/EEPROM zones.
//   - Offers 3 safe import modes:
//     1. Import as new .bproj version
//     2. Open as Diff comparison reference (with auto diffOffset)
//     3. Transfer calibrated map regions with IMMO/EEPROM zone exclusion & single-step Undo
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package main

import (
	"fmt"
	"path/filepath"
	"syscall"
	"unsafe"

	"binols"
)

const (
	idMenuSmartImport = 1146

	idSiBtnPick  = 3651
	idSiBtnImmo  = 3652
	idSiBtnVer   = 3653
	idSiBtnDiff  = 3654
	idSiBtnXfer  = 3655
	idSiBtnClose = 3656
)

type smartImportDialogState struct {
	parent      *guiAppState
	hwnd        syscall.Handle
	lblFile     syscall.Handle
	lblSummary  syscall.Handle
	lblZones    syscall.Handle
	edtZones    syscall.Handle
	btnPick     syscall.Handle
	btnImmo     syscall.Handle
	btnVer      syscall.Handle
	btnDiff     syscall.Handle
	btnXfer     syscall.Handle
	btnClose    syscall.Handle
	candPath    string
	candBytes   []byte
	analysis    binols.AnalisisSimilitudBinario
	excludeImmo bool
}

var activeSmartImportDlg *smartImportDialogState

// ejecutarTransferenciaSmartImport transfiere regiones calibradas desde candBytes hacia g.img
// con exclusión opcional de zonas IMMO/EEPROM y registro atómico en Undo/Redo.
func (g *guiAppState) ejecutarTransferenciaSmartImport(candName string, candBytes []byte, analysis binols.AnalisisSimilitudBinario, excludeImmo bool) (mapsCopied, bytesCopied, skippedImmo int) {
	if g.img == nil || len(candBytes) == 0 {
		return 0, 0, 0
	}
	curBytes := g.img.ABin()
	base := g.hexOriginAddr()
	deltas, mapsCopied, bytesCopied, skippedImmo := binols.CalcularTransferenciaMapasSimilares(
		curBytes, candBytes, base, g.ecu, analysis.BestOffset, excludeImmo, analysis.ImmoZones,
	)
	if len(deltas) == 0 {
		return mapsCopied, 0, skippedImmo
	}
	patches := make([]editPatch, 0, len(deltas))
	for _, d := range deltas {
		antes, err := g.img.Read(d.Addr, len(d.Data))
		if err != nil || len(antes) != len(d.Data) {
			continue
		}
		if err := g.img.Write(d.Addr, d.Data); err != nil {
			continue
		}
		patches = append(patches, editPatch{
			addr:    d.Addr,
			antes:   append([]byte(nil), antes...),
			despues: append([]byte(nil), d.Data...),
		})
	}
	if len(patches) > 0 {
		desc := fmt.Sprintf("SmartImport %s (%d maps, %d B)", filepath.Base(candName), mapsCopied, bytesCopied)
		g.registrarEdicionPatches(patches, desc)
		g.dirty = true
		g.sincronizarValorCeldaSeleccionada()
		if g.canvas != 0 {
			fnInvalidateRect.Call(uintptr(g.canvas), 0, 0)
		}
	}
	return mapsCopied, bytesCopied, skippedImmo
}

// abrirDialogoSmartImport abre el asistente oscuro para importar un .bin similar.
func (g *guiAppState) abrirDialogoSmartImport() {
	if g.img == nil {
		g.actualizarTituloYEstado(tr("st_open_bin_first", "Open a main binary (Ctrl+B) first."))
		return
	}
	if activeSmartImportDlg != nil && activeSmartImportDlg.hwnd != 0 {
		fnShowWindow.Call(uintptr(activeSmartImportDlg.hwnd), 9) // SW_RESTORE
		fnSetFocus.Call(uintptr(activeSmartImportDlg.hwnd))
		return
	}

	cls := utf16Ptr("BinolsSmartImportDlgClass")
	hCur, _, _ := fnLoadCursorW.Call(0, gIDCArrow)
	hIconBig, hIconSm := crearIconosPikachu()
	wc := gWndClassExW{
		cbSize:        uint32(unsafe.Sizeof(gWndClassExW{})),
		lpfnWndProc:   syscall.NewCallback(smartImportDlgWndProc),
		hInstance:     g.hInst,
		hIcon:         hIconBig,
		hCursor:       syscall.Handle(hCur),
		hbrBackground: g.brushBg,
		lpszClassName: cls,
		hIconSm:       hIconSm,
	}
	fnRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	dlg := &smartImportDialogState{
		parent:      g,
		excludeImmo: true,
	}
	// Pre-analizar zonas IMMO del binario activo aunque aún no se elija candidato
	dlg.analysis.ImmoZones = binols.DetectarZonasProtegidasIMMO(g.img.ABin(), g.hexOriginAddr())
	dlg.analysis.CurSize = g.img.TotalBytes()
	activeSmartImportDlg = dlg

	style := uint32(gWSOverlappedWindow | gWSVisible | gWSClipChildren)
	dlgW, dlgH := ajustarTamanoVentanaCliente(610, 392, style, 0)
	px, py := centrarVentanaSobrePadre(g.hwnd, dlgW, dlgH)

	hwnd, _, _ := fnCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(cls)),
		uintptr(unsafe.Pointer(utf16Ptr("Binols 7.3.2 — "+tr("si_dlg_title", "Importar binario similar")))),
		uintptr(style),
		uintptr(px), uintptr(py), uintptr(dlgW), uintptr(dlgH),
		uintptr(g.hwnd), 0, uintptr(g.hInst), 0,
	)
	if hwnd == 0 {
		activeSmartImportDlg = nil
		return
	}
	dlg.hwnd = syscall.Handle(hwnd)
	activarBarraTituloOscura(dlg.hwnd)
	aplicarScrollbarOscuraWin32(dlg.hwnd)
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

	dlg.lblFile = mkLbl(tr("si_no_file", "Archivo candidato: (ninguno seleccionado)"), 16, 16, 400, 24)
	dlg.btnPick = mkBtn(tr("si_btn_pick", "Elegir .bin..."), 430, 12, 164, 30, idSiBtnPick)

	dlg.lblSummary = mkLbl(tr("si_pick_hint", "Selecciona un binario similar para calcular % de similitud, offset óptimo y zonas IMMO/VIN."), 16, 52, 578, 38)

	dlg.btnImmo = mkBtn(tr("si_immo_on", "Excluir zonas IMMO / EEPROM / VIN: ON"), 16, 98, 384, 28, idSiBtnImmo)

	dlg.lblZones = mkLbl(tr("si_zones_lbl", "Zonas protegidas detectadas (IMMO / Boot / VIN):"), 16, 136, 578, 22)
	ed, _, _ := fnCreateWindowExW.Call(0,
		uintptr(unsafe.Pointer(utf16Ptr("EDIT"))),
		uintptr(unsafe.Pointer(utf16Ptr(""))),
		gWSChild|gWSVisible|gWSBorder|gESMultiline|gESReadOnly|gESAutoVScroll|gWSVScroll,
		16, 162, 578, 124,
		uintptr(dlg.hwnd), 0, uintptr(g.hInst), 0)
	fnSendMessageW.Call(ed, gWMSetFont, uintptr(g.fontMono), 1)
	dlg.edtZones = syscall.Handle(ed)
	aplicarScrollbarOscuraWin32(dlg.edtZones)

	dlg.btnVer = mkBtn(tr("si_btn_ver", "Guardar como versión .bproj"), 16, 300, 282, 32, idSiBtnVer)
	dlg.btnDiff = mkBtn(tr("si_btn_diff", "Abrir como referencia Diff"), 312, 300, 282, 32, idSiBtnDiff)
	dlg.btnXfer = mkBtn(tr("si_btn_xfer", "Transferir mapas calibrados (Undo)"), 16, 342, 434, 32, idSiBtnXfer)
	dlg.btnClose = mkBtn(tr("btn_close", "Cerrar"), 464, 342, 130, 32, idSiBtnClose)

	dlg.relayout()
	dlg.refrescarResumenZonas()

	fnShowWindow.Call(uintptr(dlg.hwnd), gSWShow)
	fnUpdateWindow.Call(uintptr(dlg.hwnd))
}

func (dlg *smartImportDialogState) relayout() {
	if dlg == nil || dlg.hwnd == 0 {
		return
	}
	var rc gRect
	fnGetClientRect.Call(uintptr(dlg.hwnd), uintptr(unsafe.Pointer(&rc)))
	cw := rc.Right - rc.Left
	ch := rc.Bottom - rc.Top
	if cw < 360 || ch < 300 {
		return
	}
	const (
		pad    = int32(16)
		gap    = int32(12)
		pickW  = int32(164)
		closeW = int32(130)
	)
	innerW := cw - 2*pad

	fnMoveWindow.Call(uintptr(dlg.lblFile), uintptr(pad), 16, uintptr(innerW-pickW-gap), 24, 1)
	fnMoveWindow.Call(uintptr(dlg.btnPick), uintptr(cw-pad-pickW), 12, uintptr(pickW), 30, 1)
	fnMoveWindow.Call(uintptr(dlg.lblSummary), uintptr(pad), 52, uintptr(innerW), 38, 1)

	immoW := int32(384)
	if immoW > innerW {
		immoW = innerW
	}
	fnMoveWindow.Call(uintptr(dlg.btnImmo), uintptr(pad), 98, uintptr(immoW), 28, 1)
	fnMoveWindow.Call(uintptr(dlg.lblZones), uintptr(pad), 136, uintptr(innerW), 22, 1)

	row2Y := ch - 46
	row1Y := row2Y - 42
	zonesH := (row1Y - 14) - 162
	if zonesH < 72 {
		zonesH = 72
	}
	fnMoveWindow.Call(uintptr(dlg.edtZones), uintptr(pad), 162, uintptr(innerW), uintptr(zonesH), 1)

	halfW := (innerW - gap) / 2
	fnMoveWindow.Call(uintptr(dlg.btnVer), uintptr(pad), uintptr(row1Y), uintptr(halfW), 32, 1)
	fnMoveWindow.Call(uintptr(dlg.btnDiff), uintptr(pad+halfW+gap), uintptr(row1Y), uintptr(innerW-halfW-gap), 32, 1)
	fnMoveWindow.Call(uintptr(dlg.btnXfer), uintptr(pad), uintptr(row2Y), uintptr(innerW-closeW-gap), 32, 1)
	fnMoveWindow.Call(uintptr(dlg.btnClose), uintptr(cw-pad-closeW), uintptr(row2Y), uintptr(closeW), 32, 1)
	fnInvalidateRect.Call(uintptr(dlg.hwnd), 0, 1)
}

func (dlg *smartImportDialogState) refrescarResumenZonas() {
	if dlg == nil {
		return
	}
	if len(dlg.analysis.ImmoZones) == 0 {
		setCtrlText(dlg.edtZones, tr("si_zones_none", "No se detectaron firmas IMMO/VIN explícitas en el binario actual."))
	} else {
		var txt string
		for i, z := range dlg.analysis.ImmoZones {
			if i > 0 {
				txt += "\r\n"
			}
			txt += fmt.Sprintf("0x%06X..0x%06X  (%d B)  %s", z.Start, z.End, z.End-z.Start+1, z.Reason)
		}
		setCtrlText(dlg.edtZones, txt)
	}
	if dlg.excludeImmo {
		setCtrlText(dlg.btnImmo, tr("si_immo_on", "Excluir zonas IMMO / EEPROM / VIN: ON"))
	} else {
		setCtrlText(dlg.btnImmo, tr("si_immo_off", "Excluir zonas IMMO / EEPROM / VIN: OFF"))
	}
	if dlg.btnImmo != 0 {
		fnInvalidateRect.Call(uintptr(dlg.btnImmo), 0, 1)
	}
}

func (dlg *smartImportDialogState) cargarCandidato(path string) {
	img, _, err := binols.LeerImagenConFormato(path)
	if err != nil {
		dlg.parent.actualizarTituloYEstado(fmt.Sprintf("Error: %v", err))
		return
	}
	dlg.candPath = path
	dlg.candBytes = append([]byte(nil), img.ABin()...)
	dlg.analysis = binols.AnalizarSimilitudBinarios(dlg.parent.img.ABin(), dlg.candBytes, dlg.parent.hexOriginAddr())
	setCtrlText(dlg.lblFile, fmt.Sprintf("%s: %s (%d B)", tr("si_cand_lbl", "Candidato"), filepath.Base(path), len(dlg.candBytes)))
	setCtrlText(dlg.lblSummary, fmt.Sprintf(
		tr("si_summary_fmt", "Similitud: %.2f%% (%d/%d B) | Offset óptimo: %+d B | Zonas IMMO: %d"),
		dlg.analysis.SimilarityPct, dlg.analysis.MatchedBytes, dlg.analysis.ComparedBytes, dlg.analysis.BestOffset, len(dlg.analysis.ImmoZones),
	))
	dlg.refrescarResumenZonas()
}

func smartImportDlgWndProc(hwnd syscall.Handle, msg uint32, wParam, lParam uintptr) uintptr {
	dlg := activeSmartImportDlg
	if dlg == nil || dlg.hwnd != hwnd {
		r, _, _ := fnDefWindowProcW.Call(uintptr(hwnd), uintptr(msg), wParam, lParam)
		return r
	}
	g := dlg.parent
	switch msg {
	case gWMGetMinMaxInfo:
		if lParam != 0 {
			mmi := (*aiMinMaxInfo)(ptrFromLParam(lParam))
			mmi.MinTrackSize.X = 520
			mmi.MinTrackSize.Y = 360
			return 0
		}
	case gWMSize:
		dlg.relayout()
		return 0
	case gWMPaint:
		pintarFondoDialogoTema(hwnd)
		return 0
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
			accent := (dis.ctlID == idSiBtnImmo && dlg.excludeImmo) || dis.ctlID == idSiBtnXfer
			dibujarBotonDialogoOscuro(dis, accent, false, g.fontUI)
			return 1
		}
	case gWMCommand:
		id := wParam & 0xFFFF
		switch id {
		case idSiBtnPick:
			flt := makeFilterUTF16("ECU Images (*.bin;*.mpc;*.fls;*.bak;*.ori;*.mod;*.epr;*.dec;*.read;*.hex;*.s19)", "*.bin;*.mpc;*.fls;*.bak;*.ori;*.mod;*.epr;*.dec;*.read;*.hex;*.s19", "All (*.*)", "*.*")
			if p, ok := dialogAbrirArchivo(hwnd, tr("si_dlg_title", "Importar binario similar"), flt); ok {
				dlg.cargarCandidato(p)
			}
			return 0
		case idSiBtnImmo:
			dlg.excludeImmo = !dlg.excludeImmo
			dlg.refrescarResumenZonas()
			return 0
		case idSiBtnVer:
			if len(dlg.candBytes) == 0 {
				g.actualizarTituloYEstado(tr("si_pick_first", "Elige primero un archivo binario candidato."))
				return 0
			}
			if g.asegurarProyectoInicializado() {
				name := filepath.Base(dlg.candPath)
				idx := g.proyecto.AgregarVersion(name, fmt.Sprintf("SmartImport %.1f%%", dlg.analysis.SimilarityPct), dlg.candBytes)
				g.actualizarTituloYEstado(fmt.Sprintf(tr("st_si_ver", "Importado como versión %d '%s' (%.1f%% similitud)"), idx+1, name, dlg.analysis.SimilarityPct))
				fnDestroyWindow.Call(uintptr(hwnd))
			}
			return 0
		case idSiBtnDiff:
			if len(dlg.candBytes) == 0 {
				g.actualizarTituloYEstado(tr("si_pick_first", "Elige primero un archivo binario candidato."))
				return 0
			}
			g.imgOrig = append([]byte(nil), dlg.candBytes...)
			g.diffOffset = dlg.analysis.BestOffset
			g.mostrarDiferenciasBinario()
			g.actualizarTituloYEstado(fmt.Sprintf(tr("st_si_diff", "Referencia Diff cargada: %s (similitud %.1f%%, offset %+d)"),
				filepath.Base(dlg.candPath), dlg.analysis.SimilarityPct, dlg.analysis.BestOffset))
			fnDestroyWindow.Call(uintptr(hwnd))
			return 0
		case idSiBtnXfer:
			if len(dlg.candBytes) == 0 {
				g.actualizarTituloYEstado(tr("si_pick_first", "Elige primero un archivo binario candidato."))
				return 0
			}
			mapsC, bytesC, skipI := g.ejecutarTransferenciaSmartImport(dlg.candPath, dlg.candBytes, dlg.analysis, dlg.excludeImmo)
			g.actualizarTituloYEstado(fmt.Sprintf(tr("st_si_xfer", "Transferidos %d mapa(s), %d B (%d B IMMO omitidos, Undo Ctrl+Z)"), mapsC, bytesC, skipI))
			fnDestroyWindow.Call(uintptr(hwnd))
			return 0
		case idSiBtnClose:
			fnDestroyWindow.Call(uintptr(hwnd))
			return 0
		}
	case gWMClose:
		fnDestroyWindow.Call(uintptr(hwnd))
		return 0
	case gWMDestroy:
		activeSmartImportDlg = nil
		return 0
	}
	r, _, _ := fnDefWindowProcW.Call(uintptr(hwnd), uintptr(msg), wParam, lParam)
	return r
}
