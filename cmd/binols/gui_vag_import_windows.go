//go:build windows

// Clean-Room VAG Flash Container Importer Dialog (.frf / .sgo / .odx / .odx-f)
// with local Windows DPAPI BYO-key vault (zero bundled vendor keys) for Binols 7.2.2.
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
	idMenuVAGImport = 1610

	idVagBtnPick    = 3961
	idVagEdtXOR     = 3962
	idVagEdtAES     = 3963
	idVagEdtIV      = 3964
	idVagBtnSaveKey = 3965
	idVagBtnExtract = 3966
	idVagBtnLoad    = 3967
	idVagBtnClose   = 3968
)

type vagImportDialogState struct {
	parent     *guiAppState
	hwnd       syscall.Handle
	filePath   string
	result     *binols.VAGExtractResult
	statusText string

	lblFile    syscall.Handle
	btnPick    syscall.Handle
	lblXOR     syscall.Handle
	edtXOR     syscall.Handle
	lblAES     syscall.Handle
	edtAES     syscall.Handle
	lblIV      syscall.Handle
	edtIV      syscall.Handle
	btnSaveKey syscall.Handle
	btnExtract syscall.Handle
	btnLoad    syscall.Handle
	btnClose   syscall.Handle

	listRect gRect
	selIdx   int
	scroll   int
	vScroll  darkVScrollBar
}

var activeVAGImportDlg *vagImportDialogState

func (g *guiAppState) abrirDialogoImportarVAG(initialPath string) {
	if activeVAGImportDlg != nil && activeVAGImportDlg.hwnd != 0 {
		if initialPath != "" {
			activeVAGImportDlg.filePath = initialPath
			activeVAGImportDlg.tryExtract()
		}
		fnShowWindow.Call(uintptr(activeVAGImportDlg.hwnd), 9) // SW_RESTORE
		fnSetFocus.Call(uintptr(activeVAGImportDlg.hwnd))
		return
	}

	cls := utf16Ptr("BinolsVAGImportDlgClass")
	hCur, _, _ := fnLoadCursorW.Call(0, gIDCArrow)
	hIconBig, hIconSm := crearIconosPikachu()
	wc := gWndClassExW{
		cbSize:        uint32(unsafe.Sizeof(gWndClassExW{})),
		lpfnWndProc:   syscall.NewCallback(vagImportDlgWndProc),
		hInstance:     g.hInst,
		hIcon:         hIconBig,
		hCursor:       syscall.Handle(hCur),
		hbrBackground: g.brushBg,
		lpszClassName: cls,
		hIconSm:       hIconSm,
	}
	fnRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	savedKeys, _ := binols.CargarClavesVAGDPAPI("")
	dlg := &vagImportDialogState{
		parent:   g,
		filePath: initialPath,
		selIdx:   0,
	}
	activeVAGImportDlg = dlg

	style := uint32(gWSOverlappedWindow | gWSVisible | gWSClipChildren)
	dlgW, dlgH := ajustarTamanoVentanaCliente(790, 470, style, 0)
	px, py := centrarVentanaSobrePadre(g.hwnd, dlgW, dlgH)

	hwnd, _, _ := fnCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(cls)),
		uintptr(unsafe.Pointer(utf16Ptr("Binols 7.3.2 — "+tr("vag_dlg_title", "Extractor Flash VAG (.frf / .sgo / .odx)")))),
		uintptr(style),
		uintptr(px), uintptr(py), uintptr(dlgW), uintptr(dlgH),
		uintptr(g.hwnd), 0, uintptr(g.hInst), 0,
	)
	if hwnd == 0 {
		activeVAGImportDlg = nil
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

	fileLbl := tr("vag_no_file", "Archivo: (ninguno)")
	if initialPath != "" {
		fileLbl = filepath.Base(initialPath)
	}
	dlg.lblFile = mkLbl(fileLbl, 16, 18, 530, 22)
	dlg.btnPick = mkBtn(tr("vag_btn_pick", "Elegir .frf/.sgo/.odx..."), 558, 13, 216, 28, idVagBtnPick)

	dlg.lblXOR = mkLbl(tr("vag_xor_lbl", "Clave XOR BYO (hex):"), 16, 54, 210, 22)
	dlg.edtXOR = mkEdt(savedKeys.XORKeyHex, 232, 50, 542, 26, idVagEdtXOR)

	dlg.lblAES = mkLbl(tr("vag_aes_lbl", "AES-128 Key (hex):"), 16, 88, 210, 22)
	dlg.edtAES = mkEdt(savedKeys.AESKeyHex, 232, 84, 224, 26, idVagEdtAES)

	dlg.lblIV = mkLbl("IV (hex):", 464, 88, 88, 22)
	dlg.edtIV = mkEdt(savedKeys.AESIVHex, 556, 84, 218, 26, idVagEdtIV)

	dlg.btnSaveKey = mkBtn(tr("vag_btn_save_dpapi", "Guardar claves (DPAPI)"), 16, 120, 224, 28, idVagBtnSaveKey)
	dlg.btnExtract = mkBtn(tr("vag_btn_extract", "Extraer bloques"), 248, 120, 180, 28, idVagBtnExtract)

	dlg.btnLoad = mkBtn(tr("vag_btn_load", "Abrir ROM en Binols"), 450, 426, 206, 30, idVagBtnLoad)
	dlg.btnClose = mkBtn(tr("btn_close", "Cerrar"), 664, 426, 110, 30, idVagBtnClose)

	dlg.relayout()
	if initialPath != "" {
		dlg.tryExtract()
	}
	fnShowWindow.Call(uintptr(dlg.hwnd), gSWShow)
	fnUpdateWindow.Call(uintptr(dlg.hwnd))
}

func (dlg *vagImportDialogState) collectKeys() binols.VAGKeyProfile {
	return binols.VAGKeyProfile{
		XORKeyHex: strings.TrimSpace(getCtrlText(dlg.edtXOR)),
		AESKeyHex: strings.TrimSpace(getCtrlText(dlg.edtAES)),
		AESIVHex:  strings.TrimSpace(getCtrlText(dlg.edtIV)),
	}
}

func (dlg *vagImportDialogState) tryExtract() {
	if dlg == nil || strings.TrimSpace(dlg.filePath) == "" {
		dlg.statusText = tr("vag_pick_first", "Selecciona primero un archivo .frf, .sgo o .odx.")
		fnInvalidateRect.Call(uintptr(dlg.hwnd), 0, 0)
		return
	}
	setCtrlText(dlg.lblFile, filepath.Base(dlg.filePath))
	res, err := binols.ExtraerContenedorVAG(dlg.filePath, dlg.collectKeys())
	if err != nil {
		dlg.result = nil
		dlg.statusText = err.Error()
	} else {
		dlg.result = res
		dlg.selIdx = 0
		dlg.scroll = 0
		dlg.statusText = fmt.Sprintf(tr("vag_ok_fmt", "%s extraído: %d bloque(s) | PN=%s SW=%s"),
			res.Format, len(res.Blocks), res.PartNumber, res.SWVersion)
	}
	fnInvalidateRect.Call(uintptr(dlg.hwnd), 0, 0)
}

func (dlg *vagImportDialogState) visibleRows() int {
	vis := int((dlg.listRect.Bottom - (dlg.listRect.Top + 26)) / 24)
	if vis < 1 {
		vis = 1
	}
	return vis
}

func (dlg *vagImportDialogState) relayout() {
	if dlg == nil || dlg.hwnd == 0 {
		return
	}
	var rc gRect
	fnGetClientRect.Call(uintptr(dlg.hwnd), uintptr(unsafe.Pointer(&rc)))
	cw := rc.Right - rc.Left
	ch := rc.Bottom - rc.Top
	if cw < 560 || ch < 340 {
		return
	}
	const pad = int32(16)
	pickW := int32(216)
	fnMoveWindow.Call(uintptr(dlg.lblFile), uintptr(pad), 18, uintptr(cw-2*pad-pickW-10), 22, 1)
	fnMoveWindow.Call(uintptr(dlg.btnPick), uintptr(cw-pad-pickW), 13, uintptr(pickW), 28, 1)

	lblW := int32(210)
	edtX := pad + lblW + 6
	fnMoveWindow.Call(uintptr(dlg.lblXOR), uintptr(pad), 54, uintptr(lblW), 22, 1)
	fnMoveWindow.Call(uintptr(dlg.edtXOR), uintptr(edtX), 50, uintptr(cw-pad-edtX), 26, 1)

	fnMoveWindow.Call(uintptr(dlg.lblAES), uintptr(pad), 88, uintptr(lblW), 22, 1)
	halfRight := (cw - pad - edtX - 100) / 2
	if halfRight < 120 {
		halfRight = 120
	}
	fnMoveWindow.Call(uintptr(dlg.edtAES), uintptr(edtX), 84, uintptr(halfRight), 26, 1)
	ivLblX := edtX + halfRight + 8
	fnMoveWindow.Call(uintptr(dlg.lblIV), uintptr(ivLblX), 88, 88, 22, 1)
	fnMoveWindow.Call(uintptr(dlg.edtIV), uintptr(ivLblX+92), 84, uintptr(cw-pad-(ivLblX+92)), 26, 1)

	fnMoveWindow.Call(uintptr(dlg.btnSaveKey), uintptr(pad), 120, 224, 28, 1)
	fnMoveWindow.Call(uintptr(dlg.btnExtract), uintptr(pad+232), 120, 180, 28, 1)

	footY := ch - 44
	fnMoveWindow.Call(uintptr(dlg.btnClose), uintptr(cw-pad-110), uintptr(footY), 110, 30, 1)
	fnMoveWindow.Call(uintptr(dlg.btnLoad), uintptr(cw-pad-110-8-206), uintptr(footY), 206, 30, 1)

	listBot := footY - 12
	if listBot < 210 {
		listBot = 210
	}
	dlg.listRect = gRect{Left: pad, Top: 160, Right: cw - pad, Bottom: listBot}
	total := 0
	if dlg.result != nil {
		total = len(dlg.result.Blocks)
	}
	dlg.scroll = clampScrollPos(dlg.scroll, dlg.visibleRows(), total)
	fnInvalidateRect.Call(uintptr(dlg.hwnd), 0, 0)
}

func vagImportDlgWndProc(hwnd syscall.Handle, msg uint32, wParam, lParam uintptr) uintptr {
	dlg := activeVAGImportDlg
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
			dibujarBotonDialogoOscuro(dis, dis.ctlID == idVagBtnLoad || dis.ctlID == idVagBtnExtract, false, g.fontUI)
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

				if dlg.statusText != "" {
					drawTextAt(dc, g.fontUI, dlg.statusText, 412, 122, w-16, 148, th.Accent.r, th.Accent.g, th.Accent.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000|0x00000800)
				}

				rc := dlg.listRect
				fillSolidRect(dc, rc.Left, rc.Top, rc.Right, rc.Bottom, th.Panel.r, th.Panel.g, th.Panel.b)
				frameSolidRect(dc, rc.Left, rc.Top, rc.Right, rc.Bottom, th.Border.r, th.Border.g, th.Border.b)
				fillSolidRect(dc, rc.Left+1, rc.Top+1, rc.Right-1, rc.Top+24, th.Surface.r, th.Surface.g, th.Surface.b)
				drawLine(dc, rc.Left+1, rc.Top+24, rc.Right-1, rc.Top+24, 1, th.Border.r, th.Border.g, th.Border.b)
				drawTextAt(dc, g.fontMono, tr("vag_list_hdr", "Bloque           | Inicio     | Tamaño    | Estado         | SHA-256"),
					rc.Left+8, rc.Top+2, rc.Right-18, rc.Top+24, th.Muted.r, th.Muted.g, th.Muted.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000|0x00000800)

				var blks []binols.VAGFlashBlock
				if dlg.result != nil {
					blks = dlg.result.Blocks
				}
				visRows := dlg.visibleRows()
				dlg.scroll = clampScrollPos(dlg.scroll, visRows, len(blks))
				needSB := len(blks) > visRows
				contentR := rc.Right - 2
				if needSB {
					contentR = rc.Right - 16
				}
				if len(blks) == 0 {
					dlg.vScroll.visible = false
					drawTextAt(dc, g.fontUI, tr("vag_empty_hint", "Cero claves propietarias embebidas: introduce tus claves BYO si el contenedor está cifrado."),
						rc.Left+12, rc.Top+34, rc.Right-12, rc.Top+62, th.Muted.r, th.Muted.g, th.Muted.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000|0x00000800)
				} else {
					for i := 0; i < visRows; i++ {
						idx := dlg.scroll + i
						if idx < 0 || idx >= len(blks) {
							break
						}
						b := blks[idx]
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
						st := "PLAIN"
						if b.Decrypted && b.Decompressed {
							st = "AES+LZSS OK"
						} else if b.Decrypted {
							st = "AES OK"
						} else if b.Decompressed {
							st = "LZSS OK"
						} else if b.Encrypted {
							st = "LOCKED(AES)"
						} else if b.Compressed {
							st = "COMPRESSED"
						}
						shaShort := b.SHA256
						if len(shaShort) > 16 {
							shaShort = shaShort[:16]
						}
						nm := b.Name
						if len([]rune(nm)) > 16 {
							nm = string([]rune(nm)[:15]) + "…"
						}
						line := fmt.Sprintf("%-16s | 0x%08X | %-9d | %-14s | %s", nm, b.StartAddr, len(b.Data), st, shaShort)
						drawTextAt(dc, g.fontMono, line,
							rc.Left+8, ry, contentR-4, ry+24, th.Text.r, th.Text.g, th.Text.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000|0x00000800)
					}
					if needSB {
						dlg.vScroll.Draw(dc, rc.Right-15, rc.Top+25, rc.Right-1, rc.Bottom-1, dlg.scroll, visRows, len(blks))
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
		total := 0
		if dlg.result != nil {
			total = len(dlg.result.Blocks)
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
		if dlg.result != nil && x >= rc.Left && x < rc.Right-16 && y >= rc.Top+26 && y <= rc.Bottom {
			idx := dlg.scroll + int((y-(rc.Top+26))/24)
			if idx >= 0 && idx < len(dlg.result.Blocks) {
				dlg.selIdx = idx
				fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			}
		}
		return 0
	case gWMCommand:
		switch int(wParam & 0xFFFF) {
		case idVagBtnPick:
			flt := makeFilterUTF16("VAG Flash (*.frf;*.sgo;*.odx;*.odx-f)", "*.frf;*.sgo;*.odx;*.odx-f", tr("flt_all", "All Files (*.*)"), "*.*")
			if p, ok := dialogAbrirArchivo(hwnd, tr("vag_dlg_title", "Extractor Flash VAG (.frf / .sgo / .odx)"), flt); ok {
				dlg.filePath = p
				dlg.tryExtract()
			}
			return 0
		case idVagBtnSaveKey:
			if err := binols.GuardarClavesVAGDPAPI("", dlg.collectKeys()); err == nil {
				dlg.statusText = tr("vag_keys_saved", "Claves BYO guardadas cifradas con Windows DPAPI.")
			} else {
				dlg.statusText = err.Error()
			}
			fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			return 0
		case idVagBtnExtract:
			dlg.tryExtract()
			return 0
		case idVagBtnLoad:
			if dlg.result == nil {
				dlg.tryExtract()
			}
			if dlg.result != nil {
				img := dlg.result.EnsamblarImagenMemoria()
				if img != nil && img.TotalBytes() > 0 {
					g.img = img
					g.imgOrig = img.ABin()
					g.imgFmt = binols.FormatoPorExtension("vag.bin")
					g.binPath = dlg.filePath
					g.perfilECU = binols.DetectarPerfilECU(g.imgOrig)
					g.pointerTable = binols.DetectarTablaPunteros(g.imgOrig)
					g.dirty = false
					g.undoStack = nil
					g.redoStack = nil
					g.proyecto = binols.NuevoProyectoBinols(
						strings.TrimSuffix(filepath.Base(dlg.filePath), filepath.Ext(dlg.filePath)),
						filepath.Base(dlg.filePath), "", g.imgOrig, g.hexOriginAddr(), g.ecu,
					)
					g.proyecto.Metadata.HWNumber = dlg.result.PartNumber
					g.proyecto.Metadata.SWNumber = dlg.result.SWVersion
					if dlg.result.EcuName != "" {
						g.proyecto.Metadata.EcuType = dlg.result.EcuName
					}
					registrarArchivoReciente(dlg.filePath)
					g.seleccionarTab(3)
					g.actualizarTituloYEstado(fmt.Sprintf(tr("st_vag_loaded", "Contenedor VAG cargado: %s (%d bloque(s), %d B)"),
						filepath.Base(dlg.filePath), len(dlg.result.Blocks), img.TotalBytes()))
					fnDestroyWindow.Call(uintptr(hwnd))
				}
			}
			return 0
		case idVagBtnClose:
			fnDestroyWindow.Call(uintptr(hwnd))
			return 0
		}
	case gWMDestroy:
		activeVAGImportDlg = nil
		return 0
	}
	r, _, _ := fnDefWindowProcW.Call(uintptr(hwnd), uintptr(msg), wParam, lParam)
	return r
}
