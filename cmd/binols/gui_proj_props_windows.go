//go:build windows

// Unified Project / Workshop CRM Properties dialog (3 clean dark tabs):
//   - Tab 0: Vehicle & ECU (Vehicle, Engine, Power HP <-> kW auto-sync, Torque Nm,
//     Displacement, Emission/Status, ECU auto, ECU Prod No, HW/SW)
//   - Tab 1: Customer & Workshop (Customer Name, Customer ID, License Plate, VIN,
//     Author/Workshop, 6 User-defined custom fields)
//   - Tab 2: Integrity & Notes (Notes + 8-bit Sum, CRC32/CVN, Diff & Version summary)
//   - Persisted 100 % backward-compatibly in .bproj v2.
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package main

import (
	"fmt"
	"strconv"
	"strings"
	"syscall"
	"unsafe"

	"binols"
)

const (
	idMenuProjProps = 1147

	idPpTabVeh   = 3720
	idPpTabCRM   = 3721
	idPpTabNotes = 3722

	idPpEdtVeh      = 3701
	idPpEdtEng      = 3702
	idPpEdtEcu      = 3703
	idPpEdtHW       = 3704
	idPpEdtSW       = 3705
	idPpEdtAuth     = 3706
	idPpEdtNotes    = 3707
	idPpBtnSave     = 3708
	idPpBtnClose    = 3709
	idPpBtnVehDB    = 3710
	idPpEdtHP       = 3711
	idPpEdtKW       = 3712
	idPpEdtTorque   = 3713
	idPpEdtDisp     = 3714
	idPpEdtEmis     = 3715
	idPpEdtStatus   = 3716
	idPpEdtEcuProd  = 3717
	idPpEdtCustName = 3725
	idPpEdtCustID   = 3726
	idPpEdtLicense  = 3727
	idPpEdtVIN       = 3728
	idPpEdtUserBase  = 3730 // 3730..3735
	idPpBtnAutoPopup = 3736 // K14: toggle Mostrar al importar binario
)

type projPropsDialogState struct {
	parent    *guiAppState
	hwnd      syscall.Handle
	activeTab int
	syncingPW bool

	btnTabs [3]syscall.Handle

	// Tab 0: Vehicle & ECU
	lblVeh, edtVeh         syscall.Handle
	lblEng, edtEng         syscall.Handle
	lblPW, edtHP, edtKW    syscall.Handle
	lblTq, edtTq, edtDisp  syscall.Handle
	lblEm, edtEm, edtStat  syscall.Handle
	lblEcu, edtEcu         syscall.Handle
	lblEProd, edtEProd     syscall.Handle
	lblHWSW, edtHW, edtSW  syscall.Handle

	// Tab 1: Customer & Workshop CRM
	lblCustName, edtCustName syscall.Handle
	lblCustID, edtCustID     syscall.Handle
	lblLic, edtLic           syscall.Handle
	lblVIN, edtVIN           syscall.Handle
	lblAuth, edtAuth         syscall.Handle
	lblUsersHdr              syscall.Handle
	lblUsers                 [6]syscall.Handle
	edtUsers                 [6]syscall.Handle

	// Tab 2: Integrity & Notes
	lblNotes, edtNotes syscall.Handle
	lblStats, edtStats syscall.Handle

	// Footer
	btnVehDB     syscall.Handle
	btnAutoPopup syscall.Handle
	btnSave      syscall.Handle
	btnClose     syscall.Handle
}

var activeProjPropsDlg *projPropsDialogState

// guardarMetadatosProyecto guarda los metadatos editados en g.proyecto (inicializándolo si existe binario).
func (g *guiAppState) guardarMetadatosProyecto(meta binols.ProyectoMetadata) bool {
	if !g.asegurarProyectoInicializado() {
		return false
	}
	if meta.Brand == "" {
		meta.Brand = g.proyecto.Metadata.Brand
		meta.Model = g.proyecto.Metadata.Model
		meta.Generation = g.proyecto.Metadata.Generation
		meta.FuelType = g.proyecto.Metadata.FuelType
		if meta.PowerHP == 0 {
			meta.PowerHP = g.proyecto.Metadata.PowerHP
		}
		if meta.PowerKW == 0 && meta.PowerHP > 0 {
			meta.PowerKW = binols.HPToKW(meta.PowerHP)
		}
		meta.Gearbox = g.proyecto.Metadata.Gearbox
	}
	g.proyecto.Metadata = meta
	g.dirty = true
	g.programarAutosave()
	return true
}

func (g *guiAppState) abrirDialogoPropiedadesProyecto() {
	if g.img == nil {
		g.actualizarTituloYEstado(tr("st_open_bin_first", "Open a main binary (Ctrl+B) first."))
		return
	}
	if activeProjPropsDlg != nil && activeProjPropsDlg.hwnd != 0 {
		fnShowWindow.Call(uintptr(activeProjPropsDlg.hwnd), 9)
		fnSetFocus.Call(uintptr(activeProjPropsDlg.hwnd))
		return
	}
	g.asegurarProyectoInicializado()

	cls := utf16Ptr("BinolsProjPropsDlgClass")
	hCur, _, _ := fnLoadCursorW.Call(0, gIDCArrow)
	hIconBig, hIconSm := crearIconosPikachu()
	wc := gWndClassExW{
		cbSize:        uint32(unsafe.Sizeof(gWndClassExW{})),
		lpfnWndProc:   syscall.NewCallback(projPropsDlgWndProc),
		hInstance:     g.hInst,
		hIcon:         hIconBig,
		hCursor:       syscall.Handle(hCur),
		hbrBackground: g.brushBg,
		lpszClassName: cls,
		hIconSm:       hIconSm,
	}
	fnRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	dlg := &projPropsDialogState{parent: g, activeTab: 0}
	activeProjPropsDlg = dlg

	style := uint32(gWSOverlappedWindow | gWSVisible | gWSClipChildren)
	baseCW, baseCH := uiClampClientToScreen(uiPx32(760), uiPx32(476))
	dlgW, dlgH := ajustarTamanoVentanaCliente(baseCW, baseCH, style, 0)
	px, py := centrarVentanaSobrePadre(g.hwnd, dlgW, dlgH)

	hwnd, _, _ := fnCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(cls)),
		uintptr(unsafe.Pointer(utf16Ptr("Binols "+binols.AppVersion+" — "+tr("pp_dlg_title", "Propiedades del Proyecto")))),
		uintptr(style),
		uintptr(px), uintptr(py), uintptr(dlgW), uintptr(dlgH),
		uintptr(g.hwnd), 0, uintptr(g.hInst), 0,
	)
	if hwnd == 0 {
		activeProjPropsDlg = nil
		return
	}
	dlg.hwnd = syscall.Handle(hwnd)
	activarBarraTituloOscura(dlg.hwnd)
	aplicarScrollbarOscuraWin32(dlg.hwnd)
	aplicarIconoVentanaPikachu(dlg.hwnd, hIconBig, hIconSm)

	mkLbl := func(txt string) syscall.Handle {
		ch, _, _ := fnCreateWindowExW.Call(0,
			uintptr(unsafe.Pointer(utf16Ptr("STATIC"))),
			uintptr(unsafe.Pointer(utf16Ptr(txt))),
			gWSChild|gWSVisible|0x0080|0x4000, // SS_NOPREFIX | SS_ENDELLIPSIS
			0, 0, 180, 22, uintptr(dlg.hwnd), 0, uintptr(g.hInst), 0)
		fnSendMessageW.Call(ch, gWMSetFont, uintptr(g.fontUI), 1)
		return syscall.Handle(ch)
	}
	mkEdt := func(txt string, id uintptr) syscall.Handle {
		ch, _, _ := fnCreateWindowExW.Call(0,
			uintptr(unsafe.Pointer(utf16Ptr("EDIT"))),
			uintptr(unsafe.Pointer(utf16Ptr(txt))),
			gWSChild|gWSVisible|gWSTabStop|gWSBorder|gESAutoHScroll,
			0, 0, 200, 26, uintptr(dlg.hwnd), id, uintptr(g.hInst), 0)
		fnSendMessageW.Call(ch, gWMSetFont, uintptr(g.fontMono), 1)
		return syscall.Handle(ch)
	}
	mkBtn := func(txt string, id uintptr) syscall.Handle {
		ch, _, _ := fnCreateWindowExW.Call(0,
			uintptr(unsafe.Pointer(utf16Ptr("BUTTON"))),
			uintptr(unsafe.Pointer(utf16Ptr(txt))),
			gWSChild|gWSVisible|gWSTabStop|gBSOwnerDraw,
			0, 0, 120, 30, uintptr(dlg.hwnd), id, uintptr(g.hInst), 0)
		fnSendMessageW.Call(ch, gWMSetFont, uintptr(g.fontUI), 1)
		return syscall.Handle(ch)
	}

	meta := binols.ProyectoMetadata{}
	if g.proyecto != nil {
		meta = g.proyecto.Metadata
	}
	if strings.TrimSpace(meta.EcuType) == "" {
		if strings.TrimSpace(g.perfilECU.ModeloECU) != "" {
			ecuTxt := g.perfilECU.ModeloECU
			if strings.TrimSpace(g.perfilECU.MCU) != "" {
				ecuTxt += " (" + g.perfilECU.MCU + ")"
			}
			meta.EcuType = ecuTxt
		} else if g.perfilECU.Familia != "" {
			res := g.perfilECU.Resumen()
			if res == "ECU Genérica" {
				res = tr("ecu_generic", "Generic ECU")
			}
			meta.EcuType = res
		}
	}
	if strings.TrimSpace(meta.HWNumber) == "" && strings.TrimSpace(g.perfilECU.HWNumber) != "" {
		meta.HWNumber = g.perfilECU.HWNumber
	}
	if strings.TrimSpace(meta.SWNumber) == "" {
		swVal := strings.TrimSpace(g.perfilECU.SWVersion)
		if swVal == "" {
			swVal = strings.TrimSpace(g.perfilECU.SoftwareID)
		}
		if swVal != "" && strings.TrimSpace(g.perfilECU.SWUpgrade) != "" && g.perfilECU.SWUpgrade != swVal {
			swVal += " / " + strings.TrimSpace(g.perfilECU.SWUpgrade)
		}
		meta.SWNumber = swVal
	}
	if strings.TrimSpace(meta.EcuProdNum) == "" && strings.TrimSpace(g.perfilECU.SparePN) != "" {
		meta.EcuProdNum = g.perfilECU.SparePN
	}
	if strings.TrimSpace(meta.VIN) == "" && strings.TrimSpace(g.perfilECU.VIN) != "" {
		meta.VIN = g.perfilECU.VIN
	}
	if meta.PowerHP > 0 && meta.PowerKW == 0 {
		meta.PowerKW = binols.HPToKW(meta.PowerHP)
	}
	intStr := func(v int) string {
		if v <= 0 {
			return ""
		}
		return strconv.Itoa(v)
	}

	dlg.btnTabs[0] = mkBtn(tr("pp_tab_veh", "Vehículo y ECU"), idPpTabVeh)
	dlg.btnTabs[1] = mkBtn(tr("pp_tab_crm", "Cliente y Taller"), idPpTabCRM)
	dlg.btnTabs[2] = mkBtn(tr("pp_tab_notes", "Integridad y Notas"), idPpTabNotes)

	// Tab 0: Vehicle & ECU
	dlg.lblVeh = mkLbl(tr("pp_vehicle", "Vehículo:"))
	dlg.edtVeh = mkEdt(meta.Vehicle, idPpEdtVeh)
	dlg.lblEng = mkLbl(tr("pp_engine", "Motor / Combustible:"))
	dlg.edtEng = mkEdt(meta.Engine, idPpEdtEng)
	dlg.lblPW = mkLbl(tr("pp_power_hp_kw", "Potencia (HP / kW):"))
	dlg.edtHP = mkEdt(intStr(meta.PowerHP), idPpEdtHP)
	dlg.edtKW = mkEdt(intStr(meta.PowerKW), idPpEdtKW)
	dlg.lblTq = mkLbl(tr("pp_torque_disp", "Par (Nm) / Cilindrada:"))
	dlg.edtTq = mkEdt(intStr(meta.TorqueNm), idPpEdtTorque)
	dlg.edtDisp = mkEdt(meta.Displacement, idPpEdtDisp)
	dlg.lblEm = mkLbl(tr("pp_emis_status", "Normativa / Estado:"))
	dlg.edtEm = mkEdt(meta.EmissionStd, idPpEdtEmis)
	dlg.edtStat = mkEdt(meta.ProjectStatus, idPpEdtStatus)
	dlg.lblEcu = mkLbl(tr("pp_ecu_type", "ECU (auto):"))
	dlg.edtEcu = mkEdt(meta.EcuType, idPpEdtEcu)
	dlg.lblEProd = mkLbl(tr("pp_ecu_prod", "N.º Prod. ECU:"))
	dlg.edtEProd = mkEdt(meta.EcuProdNum, idPpEdtEcuProd)
	dlg.lblHWSW = mkLbl(tr("pp_hw_sw", "HW / SW:"))
	dlg.edtHW = mkEdt(meta.HWNumber, idPpEdtHW)
	dlg.edtSW = mkEdt(meta.SWNumber, idPpEdtSW)

	// Tab 1: Customer & Workshop CRM
	dlg.lblCustName = mkLbl(tr("pp_cust_name", "Cliente:"))
	dlg.edtCustName = mkEdt(meta.CustomerName, idPpEdtCustName)
	dlg.lblCustID = mkLbl(tr("pp_cust_id", "N.º cliente:"))
	dlg.edtCustID = mkEdt(meta.CustomerID, idPpEdtCustID)
	dlg.lblLic = mkLbl(tr("pp_license", "Matrícula / Licencia:"))
	dlg.edtLic = mkEdt(meta.LicensePlate, idPpEdtLicense)
	dlg.lblVIN = mkLbl(tr("pp_vin", "Bastidor (VIN):"))
	dlg.edtVIN = mkEdt(meta.VIN, idPpEdtVIN)
	dlg.lblAuth = mkLbl(tr("pp_author", "Autor / Taller:"))
	dlg.edtAuth = mkEdt(meta.Author, idPpEdtAuth)
	dlg.lblUsersHdr = mkLbl(tr("pp_user_fields", "Campos personalizados (1–6):"))
	for i := 0; i < 6; i++ {
		dlg.lblUsers[i] = mkLbl(fmt.Sprintf(tr("pp_user_n", "Usuario %d:"), i+1))
		dlg.edtUsers[i] = mkEdt(meta.UserFields[i], uintptr(idPpEdtUserBase+i))
	}

	// Tab 2: Integrity & Notes
	dlg.lblNotes = mkLbl(tr("pp_notes", "Notas:"))
	edNotes, _, _ := fnCreateWindowExW.Call(0,
		uintptr(unsafe.Pointer(utf16Ptr("EDIT"))),
		uintptr(unsafe.Pointer(utf16Ptr(meta.Notes))),
		gWSChild|gWSVisible|gWSTabStop|gWSBorder|gESMultiline|gESAutoVScroll|gWSVScroll,
		0, 0, 500, 96, uintptr(dlg.hwnd), idPpEdtNotes, uintptr(g.hInst), 0)
	fnSendMessageW.Call(edNotes, gWMSetFont, uintptr(g.fontMono), 1)
	dlg.edtNotes = syscall.Handle(edNotes)
	aplicarScrollbarOscuraWin32(dlg.edtNotes)

	dlg.lblStats = mkLbl(tr("pp_integrity_hdr", "Integridad binaria (Suma 8-bit, CRC32/CVN, Versiones):"))
	edStats, _, _ := fnCreateWindowExW.Call(0,
		uintptr(unsafe.Pointer(utf16Ptr("EDIT"))),
		uintptr(unsafe.Pointer(utf16Ptr(""))),
		gWSChild|gWSVisible|gWSBorder|gESMultiline|gESReadOnly|gESAutoVScroll|gWSVScroll,
		0, 0, 500, 150, uintptr(dlg.hwnd), 0, uintptr(g.hInst), 0)
	fnSendMessageW.Call(edStats, gWMSetFont, uintptr(g.fontMono), 1)
	dlg.edtStats = syscall.Handle(edStats)
	aplicarScrollbarOscuraWin32(dlg.edtStats)

	metrics := binols.CalcularMetricasBinario(g.imgOrig, g.img.ABin())
	verCount := 1
	verName := "Original"
	if g.proyecto != nil && len(g.proyecto.Versions) > 0 {
		verCount = len(g.proyecto.Versions)
		if g.proyecto.ActiveVersion >= 0 && g.proyecto.ActiveVersion < len(g.proyecto.Versions) {
			verName = g.proyecto.Versions[g.proyecto.ActiveVersion].Name
		}
	}
	mapCnt := 0
	if g.ecu != nil {
		mapCnt = len(g.ecu.Caracteristicas)
	}
	statsTxt := fmt.Sprintf(
		"Size:      %d bytes (0x%X)\r\n"+
			"8-bit Sum: Ori=0x%08X  |  Cur=0x%08X  (Δ %+d)\r\n"+
			"CRC32/CVN: Ori=0x%08X  |  Cur=0x%08X\r\n"+
			"Diff:      %d byte(s) in %d block(s)\r\n"+
			"Maps:      %d  |  Bookmarks: %d  |  Versions: %d (Active: %s)",
		metrics.SizeBytes, metrics.SizeBytes,
		metrics.OrigSum8, metrics.CurSum8, int64(metrics.CurSum8)-int64(metrics.OrigSum8),
		metrics.OrigCRC32, metrics.CurCRC32,
		metrics.DiffBytes, metrics.DiffBlocks,
		mapCnt, len(g.bookmarks), verCount, verName,
	)
	setCtrlText(dlg.edtStats, statsTxt)

	dlg.btnVehDB = mkBtn(tr("pp_btn_vehdb", "Catálogo Vehículos..."), idPpBtnVehDB)
	dlg.btnAutoPopup = mkBtn(ppAutoPopupLabel(), idPpBtnAutoPopup)
	dlg.btnSave = mkBtn(tr("pp_btn_save", "Guardar metadatos"), idPpBtnSave)
	dlg.btnClose = mkBtn(tr("btn_close", "Cerrar"), idPpBtnClose)

	dlg.aplicarVisibilidadTab()
	dlg.relayout()
	fnShowWindow.Call(uintptr(dlg.hwnd), gSWShow)
	fnUpdateWindow.Call(uintptr(dlg.hwnd))
	fnSetFocus.Call(uintptr(dlg.edtVeh))
}

func (dlg *projPropsDialogState) aplicarVisibilidadTab() {
	show := func(h syscall.Handle, vis bool) {
		if h == 0 {
			return
		}
		if vis {
			fnShowWindow.Call(uintptr(h), gSWShow)
		} else {
			fnShowWindow.Call(uintptr(h), gSWHide)
		}
	}
	t0 := dlg.activeTab == 0
	for _, h := range []syscall.Handle{
		dlg.lblVeh, dlg.edtVeh, dlg.lblEng, dlg.edtEng,
		dlg.lblPW, dlg.edtHP, dlg.edtKW, dlg.lblTq, dlg.edtTq, dlg.edtDisp,
		dlg.lblEm, dlg.edtEm, dlg.edtStat, dlg.lblEcu, dlg.edtEcu,
		dlg.lblEProd, dlg.edtEProd, dlg.lblHWSW, dlg.edtHW, dlg.edtSW,
	} {
		show(h, t0)
	}
	t1 := dlg.activeTab == 1
	for _, h := range []syscall.Handle{
		dlg.lblCustName, dlg.edtCustName, dlg.lblCustID, dlg.edtCustID,
		dlg.lblLic, dlg.edtLic, dlg.lblVIN, dlg.edtVIN,
		dlg.lblAuth, dlg.edtAuth, dlg.lblUsersHdr,
	} {
		show(h, t1)
	}
	for i := 0; i < 6; i++ {
		show(dlg.lblUsers[i], t1)
		show(dlg.edtUsers[i], t1)
	}
	t2 := dlg.activeTab == 2
	for _, h := range []syscall.Handle{dlg.lblNotes, dlg.edtNotes, dlg.lblStats, dlg.edtStats} {
		show(h, t2)
	}
	for i := 0; i < 3; i++ {
		fnInvalidateRect.Call(uintptr(dlg.btnTabs[i]), 0, 1)
	}
}

func (dlg *projPropsDialogState) relayout() {
	if dlg == nil || dlg.hwnd == 0 {
		return
	}
	var rc gRect
	fnGetClientRect.Call(uintptr(dlg.hwnd), uintptr(unsafe.Pointer(&rc)))
	cw := rc.Right - rc.Left
	ch := rc.Bottom - rc.Top
	if cw < 360 || ch < 280 {
		return
	}
	pad := uiPx32(14)
	gap := uiPx32(6)
	tabH := uiPx32(30)
	lblH := uiPx32(22)
	edtH := uiPx32(26)
	btnH := uiPx32(30)
	topY := uiPx32(12) + tabH + uiPx32(12)
	footY := ch - btnH - uiPx32(12)
	availH := footY - topY - uiPx32(8)

	// Ajustar altura de fila si el usuario redimensionó la ventana muy baja (0 recortes verticales)
	rowStep := uiPx32(36)
	if rowStep*8 > availH && availH > 0 {
		rowStep = availH / 8
	}
	if rowStep < edtH+2 {
		edtH = rowStep - 2
		if edtH < uiPx32(20) {
			edtH = uiPx32(20)
		}
	}
	if lblH > edtH {
		lblH = edtH
	}
	lblOffY := (edtH - lblH) / 2
	if lblOffY < 0 {
		lblOffY = 0
	}

	innerW := cw - 2*pad
	tabW := (innerW - 2*gap) / 3
	for i := 0; i < 3; i++ {
		tx := pad + int32(i)*(tabW+gap)
		tw := tabW
		if i == 2 {
			tw = cw - pad - tx
		}
		fnMoveWindow.Call(uintptr(dlg.btnTabs[i]), uintptr(tx), uintptr(uiPx32(12)), uintptr(tw), uintptr(tabH), 1)
	}

	if dlg.parent != nil {
		// Reaplicar fuentes activas si cambió el Text Zoom en vivo (0 recortes al cambiar escala)
		setF := func(h, f syscall.Handle) {
			if h != 0 && f != 0 {
				fnSendMessageW.Call(uintptr(h), gWMSetFont, uintptr(f), 0)
			}
		}
		for _, h := range []syscall.Handle{
			dlg.btnTabs[0], dlg.btnTabs[1], dlg.btnTabs[2],
			dlg.lblVeh, dlg.lblEng, dlg.lblPW, dlg.lblTq, dlg.lblEm, dlg.lblEcu, dlg.lblEProd, dlg.lblHWSW,
			dlg.lblCustName, dlg.lblCustID, dlg.lblLic, dlg.lblVIN, dlg.lblAuth, dlg.lblUsersHdr,
			dlg.lblNotes, dlg.lblStats, dlg.btnVehDB, dlg.btnAutoPopup, dlg.btnSave, dlg.btnClose,
		} {
			setF(h, dlg.parent.fontUI)
		}
		for i := 0; i < 6; i++ {
			setF(dlg.lblUsers[i], dlg.parent.fontUI)
			setF(dlg.edtUsers[i], dlg.parent.fontMono)
		}
		for _, h := range []syscall.Handle{
			dlg.edtVeh, dlg.edtEng, dlg.edtHP, dlg.edtKW, dlg.edtTq, dlg.edtDisp,
			dlg.edtEm, dlg.edtStat, dlg.edtEcu, dlg.edtEProd, dlg.edtHW, dlg.edtSW,
			dlg.edtCustName, dlg.edtCustID, dlg.edtLic, dlg.edtVIN, dlg.edtAuth,
			dlg.edtNotes, dlg.edtStats,
		} {
			setF(h, dlg.parent.fontMono)
		}
	}

	lblW := uiPx32(194)
	if dlg.parent != nil {
		for _, lh := range []syscall.Handle{dlg.lblVeh, dlg.lblEng, dlg.lblPW, dlg.lblTq, dlg.lblEm, dlg.lblEcu, dlg.lblEProd, dlg.lblHWSW, dlg.lblCustName, dlg.lblCustID, dlg.lblLic, dlg.lblVIN, dlg.lblAuth} {
			if tw := dlg.parent.medirTextoUI(getCtrlText(lh)) + uiPx32(12); tw > lblW {
				lblW = tw
			}
		}
	}
	if lblW > innerW*42/100 {
		lblW = innerW * 42 / 100
	}
	edtX := pad + lblW + uiPx32(8)
	edtW := cw - pad - edtX
	if edtW < uiPx32(120) {
		edtW = uiPx32(120)
	}
	halfW := (edtW - uiPx32(8)) / 2
	halfW2 := edtW - uiPx32(8) - halfW

	// Tab 0: Vehicle & ECU
	placeRow1 := func(lbl, edt syscall.Handle, row int32) {
		y := topY + row*rowStep
		fnMoveWindow.Call(uintptr(lbl), uintptr(pad), uintptr(y+lblOffY), uintptr(lblW), uintptr(lblH), 1)
		fnMoveWindow.Call(uintptr(edt), uintptr(edtX), uintptr(y), uintptr(edtW), uintptr(edtH), 1)
	}
	placeRow2 := func(lbl, e1, e2 syscall.Handle, row int32) {
		y := topY + row*rowStep
		fnMoveWindow.Call(uintptr(lbl), uintptr(pad), uintptr(y+lblOffY), uintptr(lblW), uintptr(lblH), 1)
		fnMoveWindow.Call(uintptr(e1), uintptr(edtX), uintptr(y), uintptr(halfW), uintptr(edtH), 1)
		fnMoveWindow.Call(uintptr(e2), uintptr(edtX+halfW+uiPx32(8)), uintptr(y), uintptr(halfW2), uintptr(edtH), 1)
	}
	placeRow1(dlg.lblVeh, dlg.edtVeh, 0)
	placeRow1(dlg.lblEng, dlg.edtEng, 1)
	placeRow2(dlg.lblPW, dlg.edtHP, dlg.edtKW, 2)
	placeRow2(dlg.lblTq, dlg.edtTq, dlg.edtDisp, 3)
	placeRow2(dlg.lblEm, dlg.edtEm, dlg.edtStat, 4)
	placeRow1(dlg.lblEcu, dlg.edtEcu, 5)
	placeRow1(dlg.lblEProd, dlg.edtEProd, 6)
	placeRow2(dlg.lblHWSW, dlg.edtHW, dlg.edtSW, 7)

	// Tab 1: Customer & Workshop CRM (5 rows + 3x2 grid of User 1..6)
	placeRow1(dlg.lblCustName, dlg.edtCustName, 0)
	placeRow1(dlg.lblCustID, dlg.edtCustID, 1)
	placeRow1(dlg.lblLic, dlg.edtLic, 2)
	placeRow1(dlg.lblVIN, dlg.edtVIN, 3)
	placeRow1(dlg.lblAuth, dlg.edtAuth, 4)
	uhY := topY + 5*rowStep + uiPx32(2)
	fnMoveWindow.Call(uintptr(dlg.lblUsersHdr), uintptr(pad), uintptr(uhY), uintptr(innerW), uintptr(lblH), 1)
	colGap := uiPx32(12)
	colW := (innerW - colGap) / 2
	uLblW := uiPx32(86)
	if uLblW > colW*38/100 {
		uLblW = colW * 38 / 100
	}
	uEdtW := colW - uLblW - uiPx32(4)
	if uEdtW < uiPx32(60) {
		uEdtW = uiPx32(60)
	}
	uStep := (footY - uiPx32(8) - (uhY + lblH + uiPx32(4))) / 3
	if uStep > rowStep {
		uStep = rowStep
	}
	if uStep < edtH+2 {
		uStep = edtH + 2
	}
	for i := 0; i < 6; i++ {
		col := int32(i % 2)
		row := int32(i / 2)
		bx := pad + col*(colW+colGap)
		by := uhY + lblH + uiPx32(4) + row*uStep
		fnMoveWindow.Call(uintptr(dlg.lblUsers[i]), uintptr(bx), uintptr(by+lblOffY), uintptr(uLblW), uintptr(lblH), 1)
		fnMoveWindow.Call(uintptr(dlg.edtUsers[i]), uintptr(bx+uLblW+uiPx32(4)), uintptr(by), uintptr(uEdtW), uintptr(edtH), 1)
	}

	// Tab 2: Integrity & Notes
	fnMoveWindow.Call(uintptr(dlg.lblNotes), uintptr(pad), uintptr(topY), uintptr(innerW), uintptr(lblH), 1)
	notesH := uiPx32(108)
	if notesH > availH/3 {
		notesH = availH / 3
	}
	fnMoveWindow.Call(uintptr(dlg.edtNotes), uintptr(pad), uintptr(topY+lblH+uiPx32(4)), uintptr(innerW), uintptr(notesH), 1)
	stHdrY := topY + lblH + uiPx32(4) + notesH + uiPx32(10)
	fnMoveWindow.Call(uintptr(dlg.lblStats), uintptr(pad), uintptr(stHdrY), uintptr(innerW), uintptr(lblH), 1)
	statsH := (footY - uiPx32(10)) - (stHdrY + lblH + uiPx32(4))
	if statsH < uiPx32(72) {
		statsH = uiPx32(72)
	}
	fnMoveWindow.Call(uintptr(dlg.edtStats), uintptr(pad), uintptr(stHdrY+lblH+uiPx32(4)), uintptr(innerW), uintptr(statsH), 1)

	// Footer: distribución responsiva escalada por uiPx32 (cero recortes a 125%–200% Text Zoom)
	vehW := uiPx32(198)
	autoW := uiPx32(168)
	saveW := uiPx32(174)
	closeW := uiPx32(108)
	totalFoot := vehW + autoW + saveW + closeW + 3*gap
	if totalFoot > innerW && innerW > 0 {
		scale := float64(innerW-3*gap) / float64(vehW+autoW+saveW+closeW)
		vehW = int32(float64(vehW) * scale)
		autoW = int32(float64(autoW) * scale)
		saveW = int32(float64(saveW) * scale)
		closeW = innerW - 3*gap - vehW - autoW - saveW
	}
	if dlg.btnVehDB != 0 {
		fnMoveWindow.Call(uintptr(dlg.btnVehDB), uintptr(pad), uintptr(footY), uintptr(vehW), uintptr(btnH), 1)
	}
	if dlg.btnAutoPopup != 0 {
		fnMoveWindow.Call(uintptr(dlg.btnAutoPopup), uintptr(pad+vehW+gap), uintptr(footY), uintptr(autoW), uintptr(btnH), 1)
	}
	fnMoveWindow.Call(uintptr(dlg.btnClose), uintptr(cw-pad-closeW), uintptr(footY), uintptr(closeW), uintptr(btnH), 1)
	fnMoveWindow.Call(uintptr(dlg.btnSave), uintptr(cw-pad-closeW-gap-saveW), uintptr(footY), uintptr(saveW), uintptr(btnH), 1)
	fnInvalidateRect.Call(uintptr(dlg.hwnd), 0, 1)
}

func ppAutoPopupLabel() string {
	if activeUIConfig.ShowProjPropsOnImport {
		return tr("pp_on_import_on", "Al importar: ON")
	}
	return tr("pp_on_import_off", "Al importar: OFF")
}

func projPropsDlgWndProc(hwnd syscall.Handle, msg uint32, wParam, lParam uintptr) uintptr {
	dlg := activeProjPropsDlg
	if dlg == nil || dlg.hwnd != hwnd {
		r, _, _ := fnDefWindowProcW.Call(uintptr(hwnd), uintptr(msg), wParam, lParam)
		return r
	}
	g := dlg.parent
	switch msg {
	case gWMGetMinMaxInfo:
		if lParam != 0 {
			mmi := (*aiMinMaxInfo)(ptrFromLParam(lParam))
			minW, minH := uiClampClientToScreen(uiPx32(720), uiPx32(440))
			mmi.MinTrackSize.X = minW
			mmi.MinTrackSize.Y = minH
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
			isPrimary := dis.ctlID == idPpBtnSave ||
				(dis.ctlID == idPpTabVeh && dlg.activeTab == 0) ||
				(dis.ctlID == idPpTabCRM && dlg.activeTab == 1) ||
				(dis.ctlID == idPpTabNotes && dlg.activeTab == 2)
			dibujarBotonDialogoOscuro(dis, isPrimary, false, g.fontUI)
			return 1
		}
	case gWMCommand:
		id := wParam & 0xFFFF
		code := uint16((wParam >> 16) & 0xFFFF)
		if code == gENChange && !dlg.syncingPW {
			if id == idPpEdtHP {
				dlg.syncingPW = true
				if hp, err := strconv.Atoi(strings.TrimSpace(getCtrlText(dlg.edtHP))); err == nil && hp > 0 {
					setCtrlText(dlg.edtKW, strconv.Itoa(binols.HPToKW(hp)))
				}
				dlg.syncingPW = false
				return 0
			}
			if id == idPpEdtKW {
				dlg.syncingPW = true
				if kw, err := strconv.Atoi(strings.TrimSpace(getCtrlText(dlg.edtKW))); err == nil && kw > 0 {
					setCtrlText(dlg.edtHP, strconv.Itoa(binols.KWToHP(kw)))
				}
				dlg.syncingPW = false
				return 0
			}
		}
		switch id {
		case idPpTabVeh:
			dlg.activeTab = 0
			dlg.aplicarVisibilidadTab()
			fnInvalidateRect.Call(uintptr(hwnd), 0, 1)
			return 0
		case idPpTabCRM:
			dlg.activeTab = 1
			dlg.aplicarVisibilidadTab()
			fnInvalidateRect.Call(uintptr(hwnd), 0, 1)
			return 0
		case idPpTabNotes:
			dlg.activeTab = 2
			dlg.aplicarVisibilidadTab()
			fnInvalidateRect.Call(uintptr(hwnd), 0, 1)
			return 0
		case idPpBtnVehDB:
			g.abrirDialogoCatalogoVehiculos()
			return 0
		case idPpBtnAutoPopup:
			activeUIConfig.ShowProjPropsOnImport = !activeUIConfig.ShowProjPropsOnImport
			activeUIConfig.ShowProjPropsOnImportSet = true
			saveUIConfig()
			setCtrlText(dlg.btnAutoPopup, ppAutoPopupLabel())
			fnInvalidateRect.Call(uintptr(dlg.btnAutoPopup), 0, 1)
			return 0
		case idPpBtnSave:
			parseI := func(h syscall.Handle) int {
				v, _ := strconv.Atoi(strings.TrimSpace(getCtrlText(h)))
				if v < 0 {
					return 0
				}
				return v
			}
			var uf [6]string
			for i := 0; i < 6; i++ {
				uf[i] = strings.TrimSpace(getCtrlText(dlg.edtUsers[i]))
			}
			hp := parseI(dlg.edtHP)
			kw := parseI(dlg.edtKW)
			if hp > 0 && kw == 0 {
				kw = binols.HPToKW(hp)
			}
			meta := binols.ProyectoMetadata{
				Vehicle:       strings.TrimSpace(getCtrlText(dlg.edtVeh)),
				Engine:        strings.TrimSpace(getCtrlText(dlg.edtEng)),
				PowerHP:       hp,
				PowerKW:       kw,
				TorqueNm:      parseI(dlg.edtTq),
				Displacement:  strings.TrimSpace(getCtrlText(dlg.edtDisp)),
				EmissionStd:   strings.TrimSpace(getCtrlText(dlg.edtEm)),
				ProjectStatus: strings.TrimSpace(getCtrlText(dlg.edtStat)),
				EcuType:       strings.TrimSpace(getCtrlText(dlg.edtEcu)),
				EcuProdNum:    strings.TrimSpace(getCtrlText(dlg.edtEProd)),
				HWNumber:      strings.TrimSpace(getCtrlText(dlg.edtHW)),
				SWNumber:      strings.TrimSpace(getCtrlText(dlg.edtSW)),
				Author:        strings.TrimSpace(getCtrlText(dlg.edtAuth)),
				Notes:         strings.TrimSpace(getCtrlText(dlg.edtNotes)),
				CustomerName:  strings.TrimSpace(getCtrlText(dlg.edtCustName)),
				CustomerID:    strings.TrimSpace(getCtrlText(dlg.edtCustID)),
				LicensePlate:  strings.TrimSpace(getCtrlText(dlg.edtLic)),
				VIN:           strings.TrimSpace(getCtrlText(dlg.edtVIN)),
				UserFields:    uf,
			}
			if g.guardarMetadatosProyecto(meta) {
				if g.projPath == "" {
					g.autoGuardarProyectoEnBiblioteca()
				}
				g.actualizarTituloYEstado(tr("st_pp_saved", "Metadatos del proyecto actualizados (.bproj)."))
			}
			fnDestroyWindow.Call(uintptr(hwnd))
			return 0
		case idPpBtnClose:
			fnDestroyWindow.Call(uintptr(hwnd))
			return 0
		}
	case gWMClose:
		fnDestroyWindow.Call(uintptr(hwnd))
		return 0
	case gWMDestroy:
		activeProjPropsDlg = nil
		return 0
	}
	r, _, _ := fnDefWindowProcW.Call(uintptr(hwnd), uintptr(msg), wParam, lParam)
	return r
}
