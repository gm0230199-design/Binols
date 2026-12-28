//go:build windows

// Native dark Win32 "Update Available" dialog & daily self-update coordinator for Binols:
//   - Runs daily (24h) alongside the automatic Neural Engine OTA pack updater.
//   - Displays current -> new version, integrated Neural Engine pack status, and a scrollable
//     dark release notes viewer (with dark Win32 scrollbar for long changelogs).
//   - Lets the user choose: "Update Now" (SHA-256 verified download + progress bar),
//     "Skip This Version", "View on GitHub", or "Later".
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"binols"
)

const (
	idMenuCheckUpdates = 1698

	gWMAppUpdateAvail = 0x8018
	gWMAppUpdateProg  = 0x8019
	gWMAppUpdateDone  = 0x801A

	idUpdEdtNotes  = 9451
	idUpdBtnSkip   = 9452
	idUpdBtnGitHub = 9453
	idUpdBtnLater  = 9454
	idUpdBtnNow    = 9455
)

type appUpdatePendingResult struct {
	info   binols.AppUpdateInfo
	manual bool
	err    error
}

type appUpdateDialogState struct {
	parent *guiAppState
	hwnd   syscall.Handle
	info   binols.AppUpdateInfo

	edtNotes  syscall.Handle
	btnSkip   syscall.Handle
	btnGitHub syscall.Handle
	btnLater  syscall.Handle
	btnNow    syscall.Handle

	fontTitle syscall.Handle
	fontSub   syscall.Handle
	fontBody  syscall.Handle
	fontMono  syscall.Handle
	editBrush syscall.Handle

	// Descarga en segundo plano
	dlMu        sync.Mutex
	downloading bool
	dlCancel    context.CancelFunc
	dlDone      int64
	dlTotal     int64
	dlStatus    string
	dlPath      string
	dlErr       error

	// Geometría calculada en layout()
	pad       int32
	hdrH      int32
	neuralY1  int32
	neuralY2  int32
	notesLblY int32
	progRect  gRect
	footH     int32
}

var (
	appUpdateDlgOnce   sync.Once
	activeAppUpdateDlg *appUpdateDialogState
	appUpdatePendMu    sync.Mutex
	appUpdatePending   *appUpdatePendingResult
)

func registerAppUpdateDialogClass() {
	appUpdateDlgOnce.Do(func() {
		clsName := utf16Ptr("BinolsAppUpdateDlgClass")
		hInst, _, _ := fnGetModuleHandleW.Call(0)
		hCur, _, _ := fnLoadCursorW.Call(0, 32512)
		hIconBig, hIconSm := crearIconosPikachu()
		wc := gWndClassExW{
			cbSize:        uint32(unsafe.Sizeof(gWndClassExW{})),
			style:         0x0003,
			lpfnWndProc:   syscall.NewCallback(appUpdateDialogWndProc),
			hInstance:     syscall.Handle(hInst),
			hIcon:         hIconBig,
			hCursor:       syscall.Handle(hCur),
			hbrBackground: 0,
			lpszClassName: clsName,
			hIconSm:       hIconSm,
		}
		fnRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
	})
}

// iniciarComprobacionDiariaActualizaciones coordina en segundo plano la revisión diaria (24 h)
// tanto del Motor Neuronal (OTA pack firmado) como de nuevas versiones de Binols en GitHub.
func (g *guiAppState) iniciarComprobacionDiariaActualizaciones(compatStore *binols.CompatStore, eng *binols.NeuralEngine) {
	if g == nil || g.autoCloseMs > 0 {
		return
	}
	go func() {
		neuralUpdated := false
		var neuralVer uint64
		g.neuralMu.Lock()
		neuralVer = g.activePackVer
		g.neuralMu.Unlock()

		// 1) Actualización automática diaria del Motor Neuronal (.bpack firmado Ed25519)
		if compatStore != nil && eng != nil {
			res, attempted, errU := compatStore.TryAutoUpdate(context.Background(), binols.CompatUpdateConfig{
				Enabled: true,
				PackURL: binols.DefaultCompatPackURL,
				Timeout: 15 * time.Second,
			}, binols.DailyAutoUpdateInterval)
			if errU == nil && attempted && res.Updated && res.Pack != nil {
				binols.ApplyCompatPackHot(res.Pack, eng)
				neuralUpdated = true
				neuralVer = res.Pack.Manifest.PackVersion
				g.neuralMu.Lock()
				g.activePackVer = neuralVer
				g.neuralMu.Unlock()
				if dlg := activeNeuralPacksDlg; dlg != nil && dlg.hwnd != 0 {
					fnPostMessageW.Call(uintptr(dlg.hwnd), gWMAppNeuralStatus, 0, 0)
				}
			}
		}

		// 2) Comprobación diaria (24 h) de nueva versión de Binols en GitHub Releases
		info, attempted, err := binols.CheckAppUpdate(context.Background(), binols.AppUpdateConfig{
			CurrentVersion: binols.AppVersion,
			APIURL:         binols.DefaultAppUpdateAPIURL,
			Interval:       binols.DailyAppUpdateInterval,
			Timeout:        12 * time.Second,
		})
		info.NeuralUpdated = neuralUpdated
		info.NeuralPackVersion = neuralVer

		if err == nil && attempted && info.UpdateAvailable && !info.Skipped && g.hwnd != 0 {
			appUpdatePendMu.Lock()
			appUpdatePending = &appUpdatePendingResult{info: info, manual: false}
			appUpdatePendMu.Unlock()
			fnPostMessageW.Call(uintptr(g.hwnd), gWMAppUpdateAvail, 0, 0)
		}
	}()
}

// iniciarBusquedaActualizacionesManual fuerza una revisión inmediata de Binols + Motor Neuronal
// solicitada explícitamente por el usuario (? -> Buscar actualizaciones... o Ctrl+K).
func (g *guiAppState) iniciarBusquedaActualizacionesManual() {
	if g == nil {
		return
	}
	g.actualizarTituloYEstado(tr("upd_checking", "Buscando actualizaciones de Binols y Motor Neuronal..."))
	go func() {
		neuralUpdated := false
		var neuralVer uint64
		g.neuralMu.Lock()
		eng := g.neuralEng
		neuralVer = g.activePackVer
		g.neuralMu.Unlock()

		if eng != nil {
			if keys, errK := binols.DefaultTrustedPublicKeys(); errK == nil {
				if st, errS := binols.NewCompatStore("", keys); errS == nil {
					res, _, errU := st.TryAutoUpdate(context.Background(), binols.CompatUpdateConfig{
						Enabled: true,
						PackURL: binols.DefaultCompatPackURL,
						Timeout: 15 * time.Second,
					}, 0)
					if errU == nil && res.Updated && res.Pack != nil {
						binols.ApplyCompatPackHot(res.Pack, eng)
						neuralUpdated = true
						neuralVer = res.Pack.Manifest.PackVersion
						g.neuralMu.Lock()
						g.activePackVer = neuralVer
						g.neuralMu.Unlock()
					}
				}
			}
		}

		info, _, err := binols.CheckAppUpdate(context.Background(), binols.AppUpdateConfig{
			CurrentVersion: binols.AppVersion,
			APIURL:         binols.DefaultAppUpdateAPIURL,
			Force:          true,
			Timeout:        12 * time.Second,
		})
		info.NeuralUpdated = neuralUpdated
		info.NeuralPackVersion = neuralVer

		appUpdatePendMu.Lock()
		appUpdatePending = &appUpdatePendingResult{info: info, manual: true, err: err}
		appUpdatePendMu.Unlock()
		if g.hwnd != 0 {
			fnPostMessageW.Call(uintptr(g.hwnd), gWMAppUpdateAvail, 0, 0)
		}
	}()
}

func (g *guiAppState) mostrarResultadoActualizacionPendiente() {
	appUpdatePendMu.Lock()
	res := appUpdatePending
	appUpdatePending = nil
	appUpdatePendMu.Unlock()
	if res == nil {
		return
	}
	if res.err != nil {
		if res.manual {
			mostrarDialogoOscuro(
				g.hwnd,
				tr("upd_title", "Actualización disponible"),
				tr("upd_err_heading", "No se pudo comprobar actualizaciones"),
				fmt.Sprintf("%s\n\n%v", tr("upd_err_hint", "Comprueba tu conexión a Internet o inténtalo más tarde."), res.err),
				true, false,
			)
		}
		return
	}
	if res.info.UpdateAvailable {
		g.abrirDialogoActualizacionDisponible(res.info)
		return
	}
	if res.manual {
		neuralLine := formatNeuralUpdateLine(res.info)
		body := fmt.Sprintf(
			"%s\n\n%s",
			fmt.Sprintf(tr("upd_uptodate_body", "Ya tienes la última versión oficial instalada (Binols %s)."), res.info.CurrentVersion),
			neuralLine,
		)
		mostrarDialogoOscuro(
			g.hwnd,
			tr("upd_uptodate_title", "Binols está actualizado"),
			tr("upd_uptodate_heading", "Sin actualizaciones pendientes"),
			body,
			false, false,
		)
		g.actualizarTituloYEstado(fmt.Sprintf(tr("upd_st_uptodate", "Binols %s está actualizado"), res.info.CurrentVersion))
	}
}

func formatNeuralUpdateLine(info binols.AppUpdateInfo) string {
	ver := info.NeuralPackVersion
	if ver == 0 {
		ver = 3
	}
	if info.NeuralUpdated {
		return fmt.Sprintf(tr("upd_neural_updated", "Motor Neuronal v3: Pack v%d actualizado automáticamente en segundo plano."), ver)
	}
	return fmt.Sprintf(tr("upd_neural_ok", "Motor Neuronal v3: Pack v%d al día (actualización automática diaria activa)."), ver)
}

// abrirDialogoActualizacionDisponible muestra la ventana oscura nativa Win32 redimensionable
// con descripción de mejoras (con scroll oscuro si el texto es largo) para que el usuario elija actualizar o no.
func (g *guiAppState) abrirDialogoActualizacionDisponible(info binols.AppUpdateInfo) {
	if activeAppUpdateDlg != nil && activeAppUpdateDlg.hwnd != 0 {
		fnSetFocus.Call(uintptr(activeAppUpdateDlg.hwnd))
		return
	}
	registerAppUpdateDialogClass()

	st := &appUpdateDialogState{
		parent: g,
		info:   info,
	}
	activeAppUpdateDlg = st

	hInst, _, _ := fnGetModuleHandleW.Call(0)
	parent := syscall.Handle(0)
	if g != nil {
		parent = g.hwnd
	}
	style := uintptr(gWSOverlappedWindow | gWSClipChildren)
	exStyle := uintptr(0x00000100)
	baseCW := uiPx32(640)
	baseCH := uiPx32(470)
	scrW, _, _ := fnGetSystemMetrics.Call(gSMCXScreen)
	scrH, _, _ := fnGetSystemMetrics.Call(gSMCYScreen)
	if int32(scrW) > 400 && baseCW > int32(scrW)-60 {
		baseCW = int32(scrW) - 60
	}
	if int32(scrH) > 400 && baseCH > int32(scrH)-90 {
		baseCH = int32(scrH) - 90
	}
	dlgW, dlgH := ajustarTamanoVentanaCliente(baseCW, baseCH, uint32(style), uint32(exStyle))
	px, py := centrarVentanaSobrePadre(parent, dlgW, dlgH)

	h, _, _ := fnCreateWindowExW.Call(
		exStyle,
		uintptr(unsafe.Pointer(utf16Ptr("BinolsAppUpdateDlgClass"))),
		uintptr(unsafe.Pointer(utf16Ptr(tr("upd_win_title", "Binols — Actualización disponible")))),
		style,
		uintptr(px), uintptr(py), uintptr(dlgW), uintptr(dlgH),
		uintptr(parent), 0, hInst, 0,
	)
	if h == 0 {
		activeAppUpdateDlg = nil
		return
	}
	st.hwnd = syscall.Handle(h)
	activarBarraTituloOscura(st.hwnd)
	hBigU, hSmU := crearIconosPikachu()
	aplicarIconoVentanaPikachu(st.hwnd, hBigU, hSmU)

	st.fontTitle = crearFuenteUI(17, 700)
	st.fontSub = crearFuenteUI(13, 600)
	st.fontBody = crearFuenteUI(13, 400)
	st.fontMono = crearFuenteMono(13, 400)
	th := currentTheme()
	edBg := darkenRGB(th.Bg, 0.12)
	br, _, _ := fnCreateSolidBrush.Call(gRGB(edBg.r, edBg.g, edBg.b))
	st.editBrush = syscall.Handle(br)

	notesText := strings.ReplaceAll(info.ReleaseNotes, "\r\n", "\n")
	notesText = strings.ReplaceAll(notesText, "\n", "\r\n")
	eh, _, _ := fnCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(utf16Ptr("EDIT"))),
		uintptr(unsafe.Pointer(utf16Ptr(notesText))),
		uintptr(gWSChild|gWSVisible|gWSTabStop|gWSBorder|gWSVScroll|gESMultiline|gESAutoVScroll|gESReadOnly),
		0, 0, 400, 200,
		uintptr(st.hwnd), idUpdEdtNotes, hInst, 0,
	)
	st.edtNotes = syscall.Handle(eh)
	if st.edtNotes != 0 {
		fnSendMessageW.Call(uintptr(st.edtNotes), gWMSetFont, uintptr(st.fontBody), 1)
		aplicarScrollbarOscuraWin32(st.edtNotes)
	}

	mkBtn := func(txt string, id uintptr) syscall.Handle {
		bh, _, _ := fnCreateWindowExW.Call(
			0,
			uintptr(unsafe.Pointer(utf16Ptr("BUTTON"))),
			uintptr(unsafe.Pointer(utf16Ptr(txt))),
			gWSChild|gWSVisible|gWSTabStop|gBSOwnerDraw,
			0, 0, 100, 30,
			uintptr(st.hwnd), id, hInst, 0,
		)
		if bh != 0 && st.fontBody != 0 {
			fnSendMessageW.Call(bh, gWMSetFont, uintptr(st.fontBody), 1)
		}
		return syscall.Handle(bh)
	}
	st.btnSkip = mkBtn(tr("upd_btn_skip", "Omitir versión"), idUpdBtnSkip)
	st.btnGitHub = mkBtn(tr("upd_btn_github", "GitHub"), idUpdBtnGitHub)
	st.btnLater = mkBtn(tr("upd_btn_later", "Más tarde"), idUpdBtnLater)
	st.btnNow = mkBtn(tr("upd_btn_now", "Actualizar ahora"), idUpdBtnNow)

	st.layoutControls()
	fnShowWindow.Call(uintptr(st.hwnd), gSWShow)
	fnUpdateWindow.Call(uintptr(st.hwnd))
	fnSetFocus.Call(uintptr(st.hwnd))
}

func (st *appUpdateDialogState) layoutControls() {
	if st == nil || st.hwnd == 0 {
		return
	}
	var rc gRect
	fnGetClientRect.Call(uintptr(st.hwnd), uintptr(unsafe.Pointer(&rc)))
	cw := rc.Right - rc.Left
	ch := rc.Bottom - rc.Top
	if cw < 320 || ch < 260 {
		return
	}

	pad := uiPx32(18)
	hdrH := uiPx32(68)
	neuralY1 := hdrH + uiPx32(8)
	neuralH := uiPx32(34)
	neuralY2 := neuralY1 + neuralH
	notesLblY := neuralY2 + uiPx32(10)
	notesTop := notesLblY + uiPx32(22)

	footH := uiPx32(56)
	progH := uiPx32(24)
	progTop := ch - footH - progH - uiPx32(10)
	notesBot := progTop - uiPx32(8)
	if notesBot < notesTop+60 {
		notesBot = notesTop + 60
	}

	if st.edtNotes != 0 {
		fnMoveWindow.Call(uintptr(st.edtNotes), uintptr(pad), uintptr(notesTop), uintptr(cw-2*pad), uintptr(notesBot-notesTop), 1)
	}

	// Medir anchos dinámicos de botones para 0 recortes en los 36 idiomas
	hdc, _, _ := fnMenuGetDC.Call(uintptr(st.hwnd))
	var oldF uintptr
	if hdc != 0 && st.fontBody != 0 {
		oldF, _, _ = fnSelectObject.Call(hdc, uintptr(st.fontBody))
	}
	calcW := func(h syscall.Handle, minW int32) int32 {
		txt := getCtrlText(h)
		w := int32(len([]rune(txt)))*uiPx32(8) + uiPx32(26)
		if hdc != 0 && txt != "" {
			if u16, err := syscall.UTF16FromString(txt); err == nil && len(u16) > 1 {
				var sz gSize
				fnGetTextExtentPoint32.Call(hdc, uintptr(unsafe.Pointer(&u16[0])), uintptr(len(u16)-1), uintptr(unsafe.Pointer(&sz)))
				if sz.CX > 0 {
					w = sz.CX + uiPx32(28)
				}
			}
		}
		if w < minW {
			w = minW
		}
		return w
	}
	wSkip := calcW(st.btnSkip, uiPx32(104))
	wGH := calcW(st.btnGitHub, uiPx32(74))
	wLater := calcW(st.btnLater, uiPx32(94))
	wNow := calcW(st.btnNow, uiPx32(130))
	if hdc != 0 {
		if oldF != 0 {
			fnSelectObject.Call(hdc, oldF)
		}
		fnMenuReleaseDC.Call(uintptr(st.hwnd), hdc)
	}

	gap := uiPx32(8)
	availBtnW := cw - 2*pad - 3*gap
	totalBtnW := wSkip + wGH + wLater + wNow
	if totalBtnW > availBtnW && availBtnW > 200 {
		wSkip = (wSkip * availBtnW) / totalBtnW
		wGH = (wGH * availBtnW) / totalBtnW
		wLater = (wLater * availBtnW) / totalBtnW
		wNow = availBtnW - wSkip - wGH - wLater
	}

	btnH := uiPx32(32)
	btnY := ch - footH + (footH-btnH)/2
	fnMoveWindow.Call(uintptr(st.btnSkip), uintptr(pad), uintptr(btnY), uintptr(wSkip), uintptr(btnH), 1)
	fnMoveWindow.Call(uintptr(st.btnGitHub), uintptr(pad+wSkip+gap), uintptr(btnY), uintptr(wGH), uintptr(btnH), 1)

	xNow := cw - pad - wNow
	xLater := xNow - gap - wLater
	fnMoveWindow.Call(uintptr(st.btnLater), uintptr(xLater), uintptr(btnY), uintptr(wLater), uintptr(btnH), 1)
	fnMoveWindow.Call(uintptr(st.btnNow), uintptr(xNow), uintptr(btnY), uintptr(wNow), uintptr(btnH), 1)

	st.pad = pad
	st.hdrH = hdrH
	st.neuralY1 = neuralY1
	st.neuralY2 = neuralY2
	st.notesLblY = notesLblY
	st.progRect = gRect{Left: pad, Top: progTop, Right: cw - pad, Bottom: progTop + progH}
	st.footH = footH
}

func (st *appUpdateDialogState) iniciarDescargaEInstalacion() {
	if st == nil {
		return
	}
	st.dlMu.Lock()
	if st.downloading {
		if st.dlCancel != nil {
			st.dlCancel()
		}
		st.dlMu.Unlock()
		return
	}
	// Si la release no trae instalador directo, abrir la página oficial de GitHub
	if strings.TrimSpace(st.info.InstallerURL) == "" {
		st.dlMu.Unlock()
		abrirURLDonacionToast(st.info.HTMLURL)
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	st.downloading = true
	st.dlCancel = cancel
	st.dlDone = 0
	st.dlTotal = st.info.InstallerSize
	st.dlErr = nil
	st.dlPath = ""
	st.dlStatus = tr("upd_dl_starting", "Descargando instalador oficial y verificando SHA-256...")
	st.dlMu.Unlock()

	setCtrlText(st.btnNow, tr("btn_cancel", "Cancelar"))
	fnInvalidateRect.Call(uintptr(st.hwnd), 0, 0)

	go func() {
		destDir := filepath.Join(os.TempDir(), "BinolsUpdate")
		var lastTick time.Time
		path, err := binols.DownloadAndVerifyAppUpdate(ctx, st.info, destDir, nil, func(dl, tot int64) {
			st.dlMu.Lock()
			st.dlDone = dl
			if tot > 0 {
				st.dlTotal = tot
			}
			now := time.Now()
			shouldPost := now.Sub(lastTick) >= 100*time.Millisecond || (tot > 0 && dl >= tot)
			if shouldPost {
				lastTick = now
			}
			st.dlMu.Unlock()
			if shouldPost && st.hwnd != 0 {
				fnPostMessageW.Call(uintptr(st.hwnd), gWMAppUpdateProg, 0, 0)
			}
		})
		st.dlMu.Lock()
		st.downloading = false
		st.dlCancel = nil
		st.dlPath = path
		st.dlErr = err
		if err != nil {
			if ctx.Err() != nil {
				st.dlStatus = tr("upd_dl_cancelled", "Descarga cancelada por el usuario.")
			} else {
				st.dlStatus = fmt.Sprintf(tr("upd_dl_error", "Error al descargar/verificar: %v"), err)
			}
		} else {
			st.dlStatus = tr("upd_dl_verified", "SHA-256 verificado. Iniciando instalador...")
		}
		st.dlMu.Unlock()
		if st.hwnd != 0 {
			fnPostMessageW.Call(uintptr(st.hwnd), gWMAppUpdateDone, 0, 0)
		}
	}()
}

func (st *appUpdateDialogState) cleanup() {
	if st == nil {
		return
	}
	st.dlMu.Lock()
	if st.dlCancel != nil {
		st.dlCancel()
		st.dlCancel = nil
	}
	st.dlMu.Unlock()
	for _, f := range []syscall.Handle{st.fontTitle, st.fontSub, st.fontBody, st.fontMono, st.editBrush} {
		if f != 0 {
			fnDeleteObject.Call(uintptr(f))
		}
	}
	st.fontTitle, st.fontSub, st.fontBody, st.fontMono, st.editBrush = 0, 0, 0, 0, 0
	if activeAppUpdateDlg == st {
		activeAppUpdateDlg = nil
	}
}

func appUpdateDialogWndProc(hwnd syscall.Handle, msg uint32, wParam, lParam uintptr) uintptr {
	st := activeAppUpdateDlg
	switch msg {
	case gWMEraseBkgnd:
		return 1
	case gWMGetMinMaxInfo:
		if lParam != 0 {
			mmi := (*aiMinMaxInfo)(ptrFromLParam(lParam))
			mmi.MinTrackSize.X = 500
			mmi.MinTrackSize.Y = 380
		}
		return 0
	case gWMSize:
		if st != nil {
			st.layoutControls()
			fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
		}
		return 0
	case gWMCtlColorEdit, gWMCtlColorStatic:
		if st != nil && st.editBrush != 0 {
			th := currentTheme()
			edBg := darkenRGB(th.Bg, 0.12)
			fnSetTextColor.Call(wParam, gRGB(th.Text.r, th.Text.g, th.Text.b))
			fnSetBkColor.Call(wParam, gRGB(edBg.r, edBg.g, edBg.b))
			return uintptr(st.editBrush)
		}
	case gWMAppUpdateProg:
		fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
		return 0
	case gWMAppUpdateDone:
		if st != nil {
			st.dlMu.Lock()
			path := st.dlPath
			err := st.dlErr
			st.dlMu.Unlock()
			setCtrlText(st.btnNow, tr("upd_btn_now", "Actualizar ahora"))
			fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			if err == nil && path != "" {
				abrirURLDonacionToast(path)
				fnDestroyWindow.Call(uintptr(hwnd))
			}
		}
		return 0
	case gWMPaint:
		var ps gPaintStruct
		hdcRaw, _, _ := fnBeginPaint.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&ps)))
		if hdcRaw == 0 {
			return 0
		}
		var rc gRect
		fnGetClientRect.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&rc)))
		w, h := rc.Right-rc.Left, rc.Bottom-rc.Top
		hdc := syscall.Handle(hdcRaw)
		memDC, _, _ := fnCreateCompatibleDC.Call(uintptr(hdc))
		bmp, _, _ := fnCreateCompatibleBitmap.Call(uintptr(hdc), uintptr(w), uintptr(h))
		oldBmp, _, _ := fnSelectObject.Call(memDC, bmp)
		dc := syscall.Handle(memDC)

		th := currentTheme()
		fillSolidRect(dc, 0, 0, w, h, th.Bg.r, th.Bg.g, th.Bg.b)

		if st != nil {
			pad := st.pad
			// Cabecera superior
			fillSolidRect(dc, 0, 0, w, st.hdrH, th.Panel.r, th.Panel.g, th.Panel.b)
			drawLine(dc, 0, st.hdrH-1, w, st.hdrH-1, 1, th.Border.r, th.Border.g, th.Border.b)

			badgeS := uiPx32(38)
			bx1 := pad
			by1 := (st.hdrH - badgeS) / 2
			drawEdgeGlowPill(dc, bx1, by1, bx1+badgeS, by1+badgeS, 8, th.Accent)
			aHi := lightenRGB(th.Accent, 0.30)
			drawTextAt(dc, st.fontTitle, "↑", bx1, by1, bx1+badgeS, by1+badgeS, aHi.r, aHi.g, aHi.b, gDTCenter|gDTVCenter|gDTSingleLine)

			tx1 := bx1 + badgeS + uiPx32(12)
			drawTextAt(dc, st.fontTitle, tr("upd_title", "Actualización disponible"), tx1, uiPx32(10), w-pad, uiPx32(36), th.Text.r, th.Text.g, th.Text.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000)

			verLine := fmt.Sprintf("Binols v%s  →  v%s", st.info.CurrentVersion, st.info.LatestVersion)
			if st.info.PublishedAt != "" {
				verLine += "  ·  " + st.info.PublishedAt
			}
			if st.info.InstallerSize > 0 {
				verLine += fmt.Sprintf("  ·  %.1f MB", float64(st.info.InstallerSize)/(1024.0*1024.0))
			}
			drawTextAt(dc, st.fontMono, verLine, tx1, uiPx32(38), w-pad, st.hdrH-uiPx32(6), th.Accent.r, th.Accent.g, th.Accent.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000)

			// Banner integrado de estado del Motor Neuronal
			nBg := blendRGB(th.Panel, th.Success(), 0.10)
			nBd := blendRGB(th.Border, th.Success(), 0.45)
			drawGlassSurface(dc, pad, st.neuralY1, w-pad, st.neuralY2, 5, nBg, nBg, nBd, nBd, false)
			neuralTxt := formatNeuralUpdateLine(st.info)
			drawTextAt(dc, st.fontBody, neuralTxt, pad+uiPx32(10), st.neuralY1, w-pad-uiPx32(10), st.neuralY2, th.Text.r, th.Text.g, th.Text.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000)

			// Etiqueta de notas de versión
			drawTextAt(dc, st.fontSub, tr("upd_notes_lbl", "Mejoras y novedades de esta versión:"), pad, st.notesLblY, w-pad, st.notesLblY+uiPx32(20), th.Muted.r, th.Muted.g, th.Muted.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000)

			// Barra de progreso / estado de descarga
			pr := st.progRect
			st.dlMu.Lock()
			isDL := st.downloading
			doneB := st.dlDone
			totB := st.dlTotal
			dlStatus := st.dlStatus
			dlErr := st.dlErr
			st.dlMu.Unlock()

			fillSolidRect(dc, pr.Left, pr.Top, pr.Right, pr.Bottom, th.Panel.r, th.Panel.g, th.Panel.b)
			frameSolidRect(dc, pr.Left, pr.Top, pr.Right, pr.Bottom, th.Border.r, th.Border.g, th.Border.b)
			if isDL && totB > 0 {
				frac := float64(doneB) / float64(totB)
				if frac > 1 {
					frac = 1
				}
				fillW := int32(float64(pr.Right-pr.Left-2) * frac)
				if fillW > 0 {
					barC := blendRGB(th.Panel, th.Accent, 0.45)
					fillSolidRect(dc, pr.Left+1, pr.Top+1, pr.Left+1+fillW, pr.Bottom-1, barC.r, barC.g, barC.b)
				}
				dlStatus = fmt.Sprintf("%.1f / %.1f MB (%.0f%%)", float64(doneB)/(1024*1024), float64(totB)/(1024*1024), frac*100)
			} else if dlStatus == "" {
				dlStatus = tr("upd_ready_hint", "Verificación SHA-256 automática · Puedes elegir actualizar ahora o continuar trabajando.")
			}
			stCol := th.Muted
			if dlErr != nil {
				stCol = th.Danger()
			} else if isDL {
				stCol = rgbColor{0xFF, 0xFF, 0xFF}
			}
			drawTextAt(dc, st.fontBody, dlStatus, pr.Left+uiPx32(8), pr.Top, pr.Right-uiPx32(8), pr.Bottom, stCol.r, stCol.g, stCol.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000)

			// Pie
			fillSolidRect(dc, 0, h-st.footH, w, h, th.Panel.r, th.Panel.g, th.Panel.b)
			drawLine(dc, 0, h-st.footH, w, h-st.footH, 1, th.Border.r, th.Border.g, th.Border.b)
		}

		fnBitBlt.Call(uintptr(hdc), 0, 0, uintptr(w), uintptr(h), memDC, 0, 0, gSRCCOPY)
		fnSelectObject.Call(memDC, oldBmp)
		fnDeleteObject.Call(bmp)
		fnDeleteDC.Call(memDC)
		fnEndPaint.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&ps)))
		return 0

	case gWMDrawItem:
		if st == nil || lParam == 0 {
			return 0
		}
		dis := (*drawItemStruct)(ptrFromLParam(lParam))
		r := dis.rcItem
		hdc := dis.hDC
		id := dis.ctlID
		pressed := (dis.itemState & gODSSelected) != 0
		th := currentTheme()

		fillSolidRect(hdc, r.Left, r.Top, r.Right, r.Bottom, th.Panel.r, th.Panel.g, th.Panel.b)
		topC, botC, bdC, fgC := th.Surface, th.Panel, th.Border, th.Text
		if id == idUpdBtnNow {
			topC = blendRGB(th.Surface, th.Accent, 0.34)
			botC = blendRGB(th.Panel, th.Accent, 0.18)
			bdC = th.Accent
			fgC = rgbColor{0xFF, 0xFF, 0xFF}
		}
		if pressed {
			topC = darkenRGB(topC, 0.18)
			botC = topC
		} else if th.Style == "matte" {
			botC = topC
		}
		rad := th.Radius
		if rad > 8 {
			rad = 8
		}
		drawGlassSurface(hdc, r.Left, r.Top, r.Right, r.Bottom, rad, topC, botC, bdC, lightenRGB(bdC, 0.18), th.Style == "glass")
		txt := getCtrlText(dis.hwndItem)
		drawTextAt(hdc, st.fontBody, txt, r.Left+4, r.Top, r.Right-4, r.Bottom, fgC.r, fgC.g, fgC.b, gDTCenter|gDTVCenter|gDTSingleLine|0x00008000)
		return 1

	case gWMCommand:
		if st == nil {
			return 0
		}
		switch uint32(wParam & 0xFFFF) {
		case idUpdBtnNow:
			st.iniciarDescargaEInstalacion()
			return 0
		case idUpdBtnLater:
			fnDestroyWindow.Call(uintptr(hwnd))
			return 0
		case idUpdBtnSkip:
			_ = binols.SkipAppUpdateVersion("", st.info.LatestVersion)
			if st.parent != nil {
				st.parent.actualizarTituloYEstado(fmt.Sprintf(tr("upd_st_skipped", "Versión v%s omitida en avisos diarios"), st.info.LatestVersion))
			}
			fnDestroyWindow.Call(uintptr(hwnd))
			return 0
		case idUpdBtnGitHub:
			abrirURLDonacionToast(st.info.HTMLURL)
			return 0
		}

	case gWMClose:
		fnDestroyWindow.Call(uintptr(hwnd))
		return 0
	case gWMDestroy:
		if st != nil {
			st.cleanup()
		}
		return 0
	}
	ret, _, _ := fnDefWindowProcW.Call(uintptr(hwnd), uintptr(msg), wParam, lParam)
	return ret
}
