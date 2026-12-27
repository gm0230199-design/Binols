//go:build windows

// Package main implements binols-setup, a zero-dependency, native Win32 dark
// graphical installer for Windows 10 & Windows 11 (x64) with real-time
// 10-language selection, PolyForm-NC license acceptance, Desktop/Start Menu shortcut
// creation, and standard Windows Uninstall registry registration.
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package main

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"syscall"
	"unsafe"
)

var (
	u32        = syscall.NewLazyDLL("user32.dll")
	g32        = syscall.NewLazyDLL("gdi32.dll")
	k32        = syscall.NewLazyDLL("kernel32.dll")
	dwm        = syscall.NewLazyDLL("dwmapi.dll")
	fnRegCls   = u32.NewProc("RegisterClassExW")
	fnCreateW  = u32.NewProc("CreateWindowExW")
	fnDefProc  = u32.NewProc("DefWindowProcW")
	fnDestroy  = u32.NewProc("DestroyWindow")
	fnGetMsg   = u32.NewProc("GetMessageW")
	fnTransMsg = u32.NewProc("TranslateMessage")
	fnDispMsg  = u32.NewProc("DispatchMessageW")
	fnShowW    = u32.NewProc("ShowWindow")
	fnUpdateW  = u32.NewProc("UpdateWindow")
	fnPostQuit = u32.NewProc("PostQuitMessage")
	fnSendMsg  = u32.NewProc("SendMessageW")
	fnSetText  = u32.NewProc("SetWindowTextW")
	fnLoadCur  = u32.NewProc("LoadCursorW")
	fnMsgBox   = u32.NewProc("MessageBoxW")
	fnSetDpiV2 = u32.NewProc("SetProcessDpiAwarenessContext")
	fnSetDpi   = u32.NewProc("SetProcessDPIAware")
	fnModH     = k32.NewProc("GetModuleHandleW")
	fnSolidBr  = g32.NewProc("CreateSolidBrush")
	fnFontW    = g32.NewProc("CreateFontW")
	fnDelObj   = g32.NewProc("DeleteObject")
	fnSetTxCol = g32.NewProc("SetTextColor")
	fnSetBkCol = g32.NewProc("SetBkColor")
	fnDwmAttr  = dwm.NewProc("DwmSetWindowAttribute")
)

const (
	wsOverlapped = 0x00CF0000 &^ 0x00040000 &^ 0x00010000 // fixed dialog-like overlapped
	wsChild      = 0x40000000
	wsVisible    = 0x10000000
	wsTabStop    = 0x00010000
	wsBorder     = 0x00800000
	wsVScroll    = 0x00200000
	bsPush       = 0x00000000
	bsAutoCheck  = 0x00000003
	cbsDropList  = 0x0003
	esMultiline  = 0x0004
	esReadOnly   = 0x0800
	wmCommand    = 0x0111
	wmDestroy    = 0x0002
	wmSetFont    = 0x0030
	wmCtlStatic  = 0x0138
	wmCtlEdit    = 0x0133
	cbAddStr     = 0x0143
	cbSetCurSel  = 0x014E
	cbGetCurSel  = 0x0147
	cbnSelChange = 1
	bmGetCheck   = 0x00F0
	bmSetCheck   = 0x00F1
	createNoWin  = 0x08000000

	idComboLang = 101
	idChkMit    = 102
	idChkDesk   = 103
	idChkStart  = 104
	idChkLaunch = 105
	idBtnInst   = 106
	idBtnUninst = 107
	idBtnClose  = 108
)

type wndClassExW struct {
	cbSize, style uint32
	lpfnWndProc   uintptr
	cbCls, cbWnd  int32
	hInst, hIcon  syscall.Handle
	hCur, hBr     syscall.Handle
	menu, cls     *uint16
	hIconSm       syscall.Handle
}

type msgStruct struct {
	hwnd   syscall.Handle
	msg    uint32
	w, l   uintptr
	time   uint32
	ptX    int32
	ptY    int32
}

type setupStrings struct {
	code, name                                         string
	title, subtitle, lblLang, lblDest, chkMit          string
	chkDesk, chkStart, chkLaunch, btnInst, btnUninst   string
	btnClose, msgNeedMit, msgDone, msgUninst, msgError string
}

var langs = []setupStrings{
	{"es", "Español", "Instalador de Binols 7.2.2", "Editor nativo de mapas ECU (Win10/Win11 — Cero dependencias — Co-Dev: pucho)",
		"Idioma de instalación y aplicación:", "Carpeta de destino:", "Acepto los términos de la Licencia PolyForm-NC 1.0 (Open Source)",
		"Crear acceso directo en el Escritorio", "Crear acceso directo en el Menú Inicio", "Abrir binols al finalizar",
		"Instalar ahora", "Desinstalar", "Salir", "Debes aceptar la Licencia PolyForm-NC para continuar.",
		"¡Instalación completada sin dependencias!\n\nIdioma guardado y accesos directos creados.", "binols ha sido desinstalado correctamente.", "Error durante la instalación:"},
	{"en", "English", "Binols 7.2.2 Setup", "Native ECU Map Editor (Win10/Win11 — Zero dependencies — Co-Dev: pucho)",
		"Installer & application language:", "Install directory:", "I accept the terms of the PolyForm Noncommercial 1.0.0 (Open Source)",
		"Create Desktop shortcut", "Create Start Menu shortcut", "Launch binols when finished",
		"Install Now", "Uninstall", "Exit", "You must accept the PolyForm Noncommercial 1.0.0 to continue.",
		"Installation completed with zero dependencies!\n\nLanguage saved and shortcuts created.", "binols has been uninstalled cleanly.", "Installation error:"},
	{"de", "Deutsch", "Binols 7.2.2 Einrichtung", "Nativer ECU-Kennfeldeditor (Win10/Win11 — Keine Abhängigkeiten — Co-Dev: pucho)",
		"Sprache für Installer & App:", "Zielordner:", "Ich akzeptiere die PolyForm Noncommercial 1.0.0-Lizenz (Open Source)",
		"Desktop-Verknüpfung erstellen", "Startmenü-Verknüpfung erstellen", "binols nach Abschluss starten",
		"Jetzt installieren", "Deinstallieren", "Beenden", "Bitte akzeptieren Sie die PolyForm Noncommercial 1.0.0-Lizenz.",
		"Installation ohne Abhängigkeiten abgeschlossen!", "binols wurde erfolgreich deinstalliert.", "Installationsfehler:"},
	{"fr", "Français", "Installation de Binols 7.2.2", "Éditeur natif de cartes ECU (Win10/Win11 — Zéro dépendance — Co-Dev: pucho)",
		"Langue de l'application :", "Dossier d'installation :", "J'accepte les termes de la licence PolyForm Noncommercial 1.0.0 (Open Source)",
		"Créer un raccourci sur le Bureau", "Créer un raccourci dans le Menu Démarrer", "Lancer binols à la fin",
		"Installer", "Désinstaller", "Quitter", "Vous devez accepter la licence PolyForm Noncommercial 1.0.0 pour continuer.",
		"Installation terminée sans aucune dépendance !", "binols a été désinstallé.", "Erreur d'installation :"},
	{"pt", "Português", "Instalador do Binols 7.2.2", "Editor nativo de mapas ECU (Win10/Win11 — Zero dependências — Co-Dev: pucho)",
		"Idioma da instalação e do app:", "Pasta de destino:", "Aceito os termos da Licença PolyForm-NC 1.0 (Open Source)",
		"Criar atalho na Área de Trabalho", "Criar atalho no Menu Iniciar", "Abrir binols ao concluir",
		"Instalar agora", "Desinstalar", "Sair", "Você deve aceitar a Licença PolyForm-NC para continuar.",
		"Instalação concluída sem dependências!", "binols foi desinstalado com sucesso.", "Erro na instalação:"},
	{"it", "Italiano", "Installazione di Binols 7.2.2", "Editor nativo mappe ECU (Win10/Win11 — Zero dipendenze — Co-Dev: pucho)",
		"Lingua di installazione e app:", "Cartella di destinazione:", "Accetto i termini della Licenza PolyForm-NC 1.0 (Open Source)",
		"Crea collegamento sul Desktop", "Crea collegamento nel Menu Start", "Avvia binols al termine",
		"Installa ora", "Disinstalla", "Esci", "Devi accettare la Licenza PolyForm-NC per continuare.",
		"Installazione completata senza dipendenze!", "binols è stato disinstallato.", "Errore di installazione:"},
	{"zh", "中文 (简体)", "Binols 7.2.2 安装程序", "原生 ECU 地图编辑器 (Win10/Win11 — 零依赖 — 联合开发: pucho)",
		"安装与界面语言:", "安装目录:", "我接受 PolyForm-NC 开源许可证条款",
		"创建桌面快捷方式", "创建开始菜单快捷方式", "安装完成后启动 binols",
		"立即安装", "卸载", "退出", "请先接受 PolyForm 非商业 1.0 许可证以继续。",
		"安装完成（零外部依赖）！", "binols 已成功卸载。", "安装出错:"},
	{"ja", "日本語", "Binols 7.2.2 セットアップ", "ネイティブECUマップエディタ (Win10/Win11 — 依存関係ゼロ — 共同開発: pucho)",
		"言語の選択:", "インストール先:", "PolyForm-NCライセンス（オープンソース）に同意します",
		"デスクトップにショートカットを作成", "スタートメニューにショートカットを作成", "完了後に binols を起動",
		"インストール", "アンインストール", "終了", "続行するにはPolyForm-NCライセンスに同意してください。",
		"依存関係なしでインストールが完了しました！", "binols をアンインストールしました。", "インストールエラー:"},
	{"ru", "Русский", "Установка Binols 7.2.2", "Нативный редактор карт ЭБУ (Win10/Win11 — Без зависимостей — Соавтор: pucho)",
		"Язык установки и программы:", "Папка установки:", "Я принимаю условия лицензии PolyForm Noncommercial 1.0.0 (Open Source)",
		"Создать ярлык на Рабочем столе", "Создать ярлык в меню Пуск", "Запустить binols после установки",
		"Установить", "Удалить", "Выход", "Для продолжения необходимо принять лицензию PolyForm Noncommercial 1.0.0.",
		"Установка успешно завершена без внешних зависимостей!", "binols успешно удалён.", "Ошибка установки:"},
	{"ar", "العربية", "مثبت Binols 7.2.2", "محرر خرائط ECU أصلي (Win10/Win11 — بدون تبعيات — مطور مشارك: pucho)",
		"لغة التثبيت والتطبيق:", "مجلد التثبيت:", "أوافق على شروط ترخيص PolyForm غير التجاري 1.0.0",
		"إنشاء اختصار على سطح المكتب", "إنشاء اختصار في قائمة ابدأ", "تشغيل binols عند الانتهاء",
		"تثبيت الآن", "إلغاء التثبيت", "خروج", "يجب الموافقة على ترخيص PolyForm غير التجاري 1.0.0 للمتابعة.",
		"اكتمل التثبيت بدون أي تبعيات خارجية!", "تم إلغاء تثبيت binols بنجاح.", "خطأ في التثبيت:"},
}

type setupApp struct {
	hwnd, hInst                                        syscall.Handle
	fontTitle, fontUI, fontMono                        syscall.Handle
	brBg, brEdit                                       syscall.Handle
	lblTitle, lblSub, lblLang, cmbLang, lblDest, edDst syscall.Handle
	edLic, chkMit, chkDesk, chkStart, chkLaunch        syscall.Handle
	btnInst, btnUninst, btnClose, lblStatus            syscall.Handle
	langIdx                                            int
}

var app *setupApp

func u16(s string) *uint16 { p, _ := syscall.UTF16PtrFromString(s); return p }
func rgb(r, g, b uint8) uintptr { return uintptr(uint32(r) | uint32(g)<<8 | uint32(b)<<16) }

func setTxt(h syscall.Handle, s string) {
	fnSetText.Call(uintptr(h), uintptr(unsafe.Pointer(u16(s))))
}

func isChecked(h syscall.Handle) bool {
	r, _, _ := fnSendMsg.Call(uintptr(h), bmGetCheck, 0, 0)
	return r == 1
}

func (a *setupApp) applyLanguage() {
	L := langs[a.langIdx]
	setTxt(a.hwnd, L.title)
	setTxt(a.lblTitle, L.title)
	setTxt(a.lblSub, L.subtitle)
	setTxt(a.lblLang, L.lblLang)
	setTxt(a.lblDest, L.lblDest)
	setTxt(a.chkMit, L.chkMit)
	setTxt(a.chkDesk, L.chkDesk)
	setTxt(a.chkStart, L.chkStart)
	setTxt(a.chkLaunch, L.chkLaunch)
	setTxt(a.btnInst, L.btnInst)
	setTxt(a.btnUninst, L.btnUninst)
	setTxt(a.btnClose, L.btnClose)
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = io.Copy(out, in)
	return err
}

func runPSHidden(script string) error {
	cmd := exec.Command("powershell", "-NoProfile", "-ExecutionPolicy", "Bypass", "-Command", script)
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createNoWin}
	return cmd.Run()
}

func (a *setupApp) doInstall() {
	L := langs[a.langIdx]
	if !isChecked(a.chkMit) {
		fnMsgBox.Call(uintptr(a.hwnd), uintptr(unsafe.Pointer(u16(L.msgNeedMit))), uintptr(unsafe.Pointer(u16(L.title))), 0x30)
		return
	}
	exe, _ := os.Executable()
	srcDir := filepath.Dir(exe)
	dstDir := filepath.Join(os.Getenv("LOCALAPPDATA"), "binols")
	if err := os.MkdirAll(dstDir, 0755); err != nil {
		fnMsgBox.Call(uintptr(a.hwnd), uintptr(unsafe.Pointer(u16(L.msgError+" "+err.Error()))), uintptr(unsafe.Pointer(u16(L.title))), 0x10)
		return
	}
	for _, fn := range []string{"binols.exe", "binols-gui.exe", "binols.ico", "LICENSE", "README.md", "MANUAL_DE_USO.md", "MANUAL_DE_USO.html", "ARCHITECTURE.md"} {
		src := filepath.Join(srcDir, fn)
		if _, err := os.Stat(src); err == nil {
			if err := copyFile(src, filepath.Join(dstDir, fn)); err != nil {
				fnMsgBox.Call(uintptr(a.hwnd), uintptr(unsafe.Pointer(u16(L.msgError+" "+err.Error()))), uintptr(unsafe.Pointer(u16(L.title))), 0x10)
				return
			}
		}
	}
	_ = os.WriteFile(filepath.Join(dstDir, "lang.cfg"), []byte(L.code+"\n"), 0644)
	_ = copyFile(exe, filepath.Join(dstDir, "binols-setup.exe"))

	ps := fmt.Sprintf(`$sh = New-Object -ComObject WScript.Shell; $dst = '%s'; `, dstDir)
	if isChecked(a.chkDesk) {
		ps += `$sc = $sh.CreateShortcut([Environment]::GetFolderPath('Desktop') + '\Binols.lnk'); $sc.TargetPath = "$dst\binols-gui.exe"; $sc.WorkingDirectory = $dst; $sc.IconLocation = "$dst\binols.ico,0"; $sc.WindowStyle = 1; $sc.Save(); `
	}
	if isChecked(a.chkStart) {
		ps += `$sc2 = $sh.CreateShortcut([Environment]::GetFolderPath('Programs') + '\Binols.lnk'); $sc2.TargetPath = "$dst\binols-gui.exe"; $sc2.WorkingDirectory = $dst; $sc2.IconLocation = "$dst\binols.ico,0"; $sc2.WindowStyle = 1; $sc2.Save(); `
	}
	// Register standard Windows Uninstall entry (HKCU, no admin required)
	ps += `$k = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Uninstall\binols'; New-Item -Path $k -Force | Out-Null; Set-ItemProperty $k DisplayName 'Binols 7.2.2 (ECU Map Editor)'; Set-ItemProperty $k DisplayVersion '7.2.2'; Set-ItemProperty $k Publisher 'pucho & binols contributors (PolyForm-NC 1.0)'; Set-ItemProperty $k InstallLocation $dst; Set-ItemProperty $k DisplayIcon "$dst\binols.ico"; Set-ItemProperty $k UninstallString "$dst\binols-setup.exe"`
	_ = runPSHidden(ps)

	fnMsgBox.Call(uintptr(a.hwnd), uintptr(unsafe.Pointer(u16(L.msgDone))), uintptr(unsafe.Pointer(u16(L.title))), 0x40)
	if isChecked(a.chkLaunch) {
		c := exec.Command(filepath.Join(dstDir, "binols-gui.exe"))
		c.Dir = dstDir
		_ = c.Start()
	}
	fnDestroy.Call(uintptr(a.hwnd))
}

func (a *setupApp) doUninstall() {
	L := langs[a.langIdx]
	dstDir := filepath.Join(os.Getenv("LOCALAPPDATA"), "binols")
	ps := fmt.Sprintf(`Remove-Item -Force -ErrorAction SilentlyContinue ([Environment]::GetFolderPath('Desktop') + '\Binols.lnk'), ([Environment]::GetFolderPath('Programs') + '\Binols.lnk'); Remove-Item -Recurse -Force -ErrorAction SilentlyContinue 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Uninstall\binols', '%s'`, dstDir)
	_ = runPSHidden(ps)
	fnMsgBox.Call(uintptr(a.hwnd), uintptr(unsafe.Pointer(u16(L.msgUninst))), uintptr(unsafe.Pointer(u16(L.title))), 0x40)
}

func wndProc(hwnd syscall.Handle, msg uint32, wParam, lParam uintptr) uintptr {
	switch msg {
	case wmCtlStatic:
		if app != nil {
			fnSetTxCol.Call(wParam, rgb(0xE2, 0xE8, 0xF0))
			fnSetBkCol.Call(wParam, rgb(0x11, 0x13, 0x18))
			return uintptr(app.brBg)
		}
	case wmCtlEdit:
		if app != nil {
			fnSetTxCol.Call(wParam, rgb(0xCB, 0xD5, 0xE1))
			fnSetBkCol.Call(wParam, rgb(0x18, 0x1B, 0x22))
			return uintptr(app.brEdit)
		}
	case wmCommand:
		if app == nil {
			break
		}
		id := uint16(wParam & 0xFFFF)
		code := uint16((wParam >> 16) & 0xFFFF)
		if id == idComboLang && code == cbnSelChange {
			sel, _, _ := fnSendMsg.Call(uintptr(app.cmbLang), cbGetCurSel, 0, 0)
			if int(sel) >= 0 && int(sel) < len(langs) {
				app.langIdx = int(sel)
				app.applyLanguage()
			}
			return 0
		}
		switch id {
		case idBtnInst:
			app.doInstall()
			return 0
		case idBtnUninst:
			app.doUninstall()
			return 0
		case idBtnClose:
			fnDestroy.Call(uintptr(hwnd))
			return 0
		}
	case wmDestroy:
		fnPostQuit.Call(0)
		return 0
	}
	r, _, _ := fnDefProc.Call(uintptr(hwnd), uintptr(msg), wParam, lParam)
	return r
}

func (a *setupApp) mk(cls, txt string, style uint32, x, y, w, h int32, id uintptr, font syscall.Handle) syscall.Handle {
	hw, _, _ := fnCreateW.Call(0, uintptr(unsafe.Pointer(u16(cls))), uintptr(unsafe.Pointer(u16(txt))),
		uintptr(style), uintptr(x), uintptr(y), uintptr(w), uintptr(h), uintptr(a.hwnd), id, uintptr(a.hInst), 0)
	if hw != 0 && font != 0 {
		fnSendMsg.Call(hw, wmSetFont, uintptr(font), 1)
	}
	return syscall.Handle(hw)
}

func main() {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if fnSetDpiV2.Find() == nil {
		fnSetDpiV2.Call(^uintptr(3))
	} else if fnSetDpi.Find() == nil {
		fnSetDpi.Call()
	}

	hInst, _, _ := fnModH.Call(0)
	hCur, _, _ := fnLoadCur.Call(0, 32512)
	brBg, _, _ := fnSolidBr.Call(rgb(0x11, 0x13, 0x18))
	brEd, _, _ := fnSolidBr.Call(rgb(0x18, 0x1B, 0x22))
	fT, _, _ := fnFontW.Call(uintptr(^uint32(19)), 0, 0, 0, 700, 0, 0, 0, 1, 0, 0, 0, 0, uintptr(unsafe.Pointer(u16("Segoe UI"))))
	fUI, _, _ := fnFontW.Call(uintptr(^uint32(13)), 0, 0, 0, 400, 0, 0, 0, 1, 0, 0, 0, 0, uintptr(unsafe.Pointer(u16("Segoe UI"))))
	fM, _, _ := fnFontW.Call(uintptr(^uint32(12)), 0, 0, 0, 400, 0, 0, 0, 1, 0, 0, 0, 0, uintptr(unsafe.Pointer(u16("Consolas"))))
	defer func() {
		for _, h := range []uintptr{brBg, brEd, fT, fUI, fM} {
			fnDelObj.Call(h)
		}
	}()

	cls := u16("BinolsSetupClass")
	wc := wndClassExW{
		cbSize: uint32(unsafe.Sizeof(wndClassExW{})), lpfnWndProc: syscall.NewCallback(wndProc),
		hInst: syscall.Handle(hInst), hCur: syscall.Handle(hCur), hBr: syscall.Handle(brBg), cls: cls,
	}
	fnRegCls.Call(uintptr(unsafe.Pointer(&wc)))

	app = &setupApp{
		hInst: syscall.Handle(hInst), fontTitle: syscall.Handle(fT), fontUI: syscall.Handle(fUI),
		fontMono: syscall.Handle(fM), brBg: syscall.Handle(brBg), brEdit: syscall.Handle(brEd),
	}
	hwnd, _, _ := fnCreateW.Call(0, uintptr(unsafe.Pointer(cls)), uintptr(unsafe.Pointer(u16("Binols 7.2.2 Setup"))),
		wsOverlapped|wsVisible, 220, 140, 620, 500, 0, 0, hInst, 0)
	if hwnd == 0 {
		return
	}
	app.hwnd = syscall.Handle(hwnd)
	dark := uint32(1)
	fnDwmAttr.Call(hwnd, 20, uintptr(unsafe.Pointer(&dark)), 4)
	fnDwmAttr.Call(hwnd, 19, uintptr(unsafe.Pointer(&dark)), 4)

	app.lblTitle = app.mk("STATIC", "", wsChild|wsVisible, 20, 16, 560, 28, 0, app.fontTitle)
	app.lblSub = app.mk("STATIC", "", wsChild|wsVisible, 20, 46, 560, 20, 0, app.fontUI)
	app.lblLang = app.mk("STATIC", "", wsChild|wsVisible, 20, 80, 260, 20, 0, app.fontUI)
	app.cmbLang = app.mk("COMBOBOX", "", wsChild|wsVisible|wsTabStop|wsVScroll|cbsDropList, 286, 76, 290, 240, idComboLang, app.fontUI)
	for _, l := range langs {
		fnSendMsg.Call(uintptr(app.cmbLang), cbAddStr, 0, uintptr(unsafe.Pointer(u16(l.name))))
	}
	fnSendMsg.Call(uintptr(app.cmbLang), cbSetCurSel, 0, 0)

	app.lblDest = app.mk("STATIC", "", wsChild|wsVisible, 20, 114, 150, 20, 0, app.fontUI)
	app.edDst = app.mk("EDIT", filepath.Join(os.Getenv("LOCALAPPDATA"), "binols"), wsChild|wsVisible|wsBorder|esReadOnly, 174, 112, 402, 24, 0, app.fontMono)

	mitTxt := "PolyForm Noncommercial License 1.0.0 — Copyright (c) 2026 pucho\r\n\r\n" +
		"Source-available software for noncommercial personal, educational, and research use.\r\n" +
		"Commercial use, resale, paid redistribution, or commercial bundling is strictly prohibited without written permission from pucho.\r\n\r\n" +
		"THE SOFTWARE IS PROVIDED \"AS IS\", WITHOUT WARRANTY OF ANY KIND. See LICENSE for full legal text."
	app.edLic = app.mk("EDIT", mitTxt, wsChild|wsVisible|wsBorder|wsVScroll|esMultiline|esReadOnly, 20, 148, 556, 130, 0, app.fontUI)

	app.chkMit = app.mk("BUTTON", "", wsChild|wsVisible|wsTabStop|bsAutoCheck, 20, 290, 556, 22, idChkMit, app.fontUI)
	app.chkDesk = app.mk("BUTTON", "", wsChild|wsVisible|wsTabStop|bsAutoCheck, 20, 318, 556, 22, idChkDesk, app.fontUI)
	app.chkStart = app.mk("BUTTON", "", wsChild|wsVisible|wsTabStop|bsAutoCheck, 20, 346, 556, 22, idChkStart, app.fontUI)
	app.chkLaunch = app.mk("BUTTON", "", wsChild|wsVisible|wsTabStop|bsAutoCheck, 20, 374, 556, 22, idChkLaunch, app.fontUI)
	for _, h := range []syscall.Handle{app.chkMit, app.chkDesk, app.chkStart, app.chkLaunch} {
		fnSendMsg.Call(uintptr(h), bmSetCheck, 1, 0)
	}

	app.btnInst = app.mk("BUTTON", "", wsChild|wsVisible|wsTabStop|bsPush, 20, 412, 180, 34, idBtnInst, app.fontUI)
	app.btnUninst = app.mk("BUTTON", "", wsChild|wsVisible|wsTabStop|bsPush, 214, 412, 150, 34, idBtnUninst, app.fontUI)
	app.btnClose = app.mk("BUTTON", "", wsChild|wsVisible|wsTabStop|bsPush, 456, 412, 120, 34, idBtnClose, app.fontUI)

	app.applyLanguage()
	fnShowW.Call(hwnd, 5)
	fnUpdateW.Call(hwnd)

	var m msgStruct
	for {
		r, _, _ := fnGetMsg.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		fnTransMsg.Call(uintptr(unsafe.Pointer(&m)))
		fnDispMsg.Call(uintptr(unsafe.Pointer(&m)))
	}
}
