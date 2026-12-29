//go:build windows

// Local Projects Manager (.bproj browser on PC — K14):
//   - Scans the user's Binols Projects folder (%USERPROFILE%\Documents\Binols Projects),
//     autosave directory (%APPDATA%\Binols), and recent .bproj files so users can see
//     and open all their projects on the PC in 1 click.
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package main

import (
	"fmt"
	"hash/crc32"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"binols"
)

const (
	idPmEdtFilter  = 9540
	idPmBtnOpen    = 9541
	idPmBtnSave    = 9542
	idPmBtnRefresh = 9543
	idPmBtnClose   = 9544

	// T8: Acciones del popup de autodetección de proyecto existente/similar al importar .bin
	idSimProjOpen       = 1726
	idSimProjImportMaps = 1727
	idSimProjNew        = 1728
)

type matchLocalProjectResult struct {
	Path       string
	Name       string
	Vehicle    string
	ECU        string
	SWNumber   string
	MapCount   int
	Versions   int
	Score      int // 0..100
	ExactMatch bool
}

var pendingSimProjectMatch *matchLocalProjectResult

type localProjectEntry struct {
	Path      string
	Name      string
	Vehicle   string
	ECU       string
	Versions  int
	SizeBytes int64
	ModTime   time.Time
}

type projectsMgrDlgState struct {
	parent    *guiAppState
	hwnd      syscall.Handle
	edtFilter syscall.Handle
	btnOpen   syscall.Handle
	btnSave   syscall.Handle
	btnRefr   syscall.Handle
	btnClose  syscall.Handle
	fontUI    syscall.Handle
	fontMono  syscall.Handle
	editBrush syscall.Handle

	allEntries []localProjectEntry
	filtered   []localProjectEntry
	selRow     int
	scroll     int
	listRect   gRect
	vScroll    darkVScrollBar
	statusText string
}

var (
	pmDlgOnce   sync.Once
	activePMDlg *projectsMgrDlgState
)

func rutaCarpetaProyectosBinols() string {
	if activeUIConfig.ProjectsDir != "" {
		return activeUIConfig.ProjectsDir
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		return filepath.Join(home, "Documents", "Binols Projects")
	}
	if cfg, err := os.UserConfigDir(); err == nil && cfg != "" {
		return filepath.Join(cfg, "Binols", "Projects")
	}
	return "Binols_Projects"
}

// escanearProyectosLocalesPC descubre todos los archivos .bproj locales disponibles para acceso rápido.
func escanearProyectosLocalesPC(extraDirs ...string) []localProjectEntry {
	seen := map[string]bool{}
	var dirs []string
	dirs = append(dirs, rutaCarpetaProyectosBinols())
	if cfg, err := os.UserConfigDir(); err == nil && cfg != "" {
		dirs = append(dirs, filepath.Join(cfg, "Binols"), filepath.Join(cfg, "binols"))
	}
	dirs = append(dirs, extraDirs...)

	var paths []string
	addPath := func(p string) {
		p = filepath.Clean(p)
		lo := strings.ToLower(p)
		if seen[lo] {
			return
		}
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			seen[lo] = true
			paths = append(paths, p)
		}
	}
	for _, rp := range cargarArchivosRecientes() {
		if strings.EqualFold(filepath.Ext(rp), ".bproj") {
			addPath(rp)
		}
	}
	for _, d := range dirs {
		entries, err := os.ReadDir(d)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			nl := strings.ToLower(e.Name())
			if strings.HasSuffix(nl, ".bproj") || strings.HasSuffix(nl, ".bproj.autosave") {
				addPath(filepath.Join(d, e.Name()))
			}
		}
	}

	out := make([]localProjectEntry, 0, len(paths))
	for _, p := range paths {
		fi, err := os.Stat(p)
		if err != nil {
			continue
		}
		ent := localProjectEntry{
			Path:      p,
			Name:      filepath.Base(p),
			SizeBytes: fi.Size(),
			ModTime:   fi.ModTime(),
		}
		if prj, errL := binols.CargarProyectoBProj(p); errL == nil && prj != nil {
			if strings.TrimSpace(prj.Name) != "" {
				ent.Name = prj.Name
			}
			ent.Vehicle = strings.TrimSpace(prj.Metadata.Vehicle)
			ent.ECU = strings.TrimSpace(prj.Metadata.EcuType)
			ent.Versions = len(prj.Versions)
		}
		out = append(out, ent)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].ModTime.After(out[j].ModTime)
	})
	return out
}

func registerProjectsMgrClass() {
	pmDlgOnce.Do(func() {
		cls := utf16Ptr("BinolsProjectsMgrDlgClass")
		hInst, _, _ := fnGetModuleHandleW.Call(0)
		hCur, _, _ := fnLoadCursorW.Call(0, 32512)
		hBig, hSm := crearIconosPikachu()
		wc := gWndClassExW{
			cbSize:        uint32(unsafe.Sizeof(gWndClassExW{})),
			style:         0x0008, // CS_DBLCLKS
			lpfnWndProc:   syscall.NewCallback(projectsMgrWndProc),
			hInstance:     syscall.Handle(hInst),
			hIcon:         hBig,
			hCursor:       syscall.Handle(hCur),
			hbrBackground: 0,
			lpszClassName: cls,
			hIconSm:       hSm,
		}
		fnRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
	})
}

func (g *guiAppState) abrirGestorProyectosLocales() {
	if activePMDlg != nil && activePMDlg.hwnd != 0 {
		fnShowWindow.Call(uintptr(activePMDlg.hwnd), 9)
		fnSetFocus.Call(uintptr(activePMDlg.edtFilter))
		return
	}
	registerProjectsMgrClass()

	st := &projectsMgrDlgState{
		parent: g,
	}
	activePMDlg = st

	hInst, _, _ := fnGetModuleHandleW.Call(0)
	style := uintptr(gWSOverlappedWindow | gWSClipChildren)
	exStyle := uintptr(0x00000100)
	cw, ch := uiClampClientToScreen(uiPx32(820), uiPx32(500))
	dlgW, dlgH := ajustarTamanoVentanaCliente(cw, ch, uint32(style), uint32(exStyle))
	px, py := centrarVentanaSobrePadre(g.hwnd, dlgW, dlgH)

	h, _, _ := fnCreateWindowExW.Call(
		exStyle,
		uintptr(unsafe.Pointer(utf16Ptr("BinolsProjectsMgrDlgClass"))),
		uintptr(unsafe.Pointer(utf16Ptr("Binols "+binols.AppVersion+" — "+tr("pm_dlg_title", "Gestor de Proyectos Locales (.bproj)")))),
		style,
		uintptr(px), uintptr(py), uintptr(dlgW), uintptr(dlgH),
		uintptr(g.hwnd), 0, hInst, 0,
	)
	if h == 0 {
		activePMDlg = nil
		return
	}
	st.hwnd = syscall.Handle(h)
	activarBarraTituloOscura(st.hwnd)
	hBig, hSm := crearIconosPikachu()
	aplicarIconoVentanaPikachu(st.hwnd, hBig, hSm)

	st.fontUI = crearFuenteUI(13, 400)
	st.fontMono = crearFuenteMono(12, 400)
	th := currentTheme()
	edBg := darkenRGB(th.Bg, 0.12)
	br, _, _ := fnCreateSolidBrush.Call(gRGB(edBg.r, edBg.g, edBg.b))
	st.editBrush = syscall.Handle(br)

	ef, _, _ := fnCreateWindowExW.Call(0, uintptr(unsafe.Pointer(utf16Ptr("EDIT"))), uintptr(unsafe.Pointer(utf16Ptr(""))),
		uintptr(gWSChild|gWSVisible|gWSTabStop|gWSBorder|gESAutoHScroll),
		0, 0, 300, 26, uintptr(st.hwnd), idPmEdtFilter, hInst, 0)
	st.edtFilter = syscall.Handle(ef)
	fnSendMessageW.Call(ef, gWMSetFont, uintptr(st.fontUI), 1)

	mkBtn := func(txt string, id uintptr) syscall.Handle {
		b, _, _ := fnCreateWindowExW.Call(0, uintptr(unsafe.Pointer(utf16Ptr("BUTTON"))), uintptr(unsafe.Pointer(utf16Ptr(txt))),
			uintptr(gWSChild|gWSVisible|gWSTabStop|gBSOwnerDraw),
			0, 0, 120, 28, uintptr(st.hwnd), id, hInst, 0)
		fnSendMessageW.Call(b, gWMSetFont, uintptr(st.fontUI), 1)
		return syscall.Handle(b)
	}
	st.btnRefr = mkBtn(tr("pm_btn_refresh", "Actualizar"), idPmBtnRefresh)
	st.btnSave = mkBtn(tr("pm_btn_save_here", "Guardar actual aquí"), idPmBtnSave)
	st.btnOpen = mkBtn(tr("pm_btn_open", "Abrir proyecto"), idPmBtnOpen)
	st.btnClose = mkBtn(tr("btn_close", "Cerrar"), idPmBtnClose)

	st.recargar()
	st.relayout()
	fnShowWindow.Call(uintptr(st.hwnd), gSWShow)
	fnUpdateWindow.Call(uintptr(st.hwnd))
	fnSetFocus.Call(uintptr(st.edtFilter))
}

func (st *projectsMgrDlgState) recargar() {
	st.allEntries = escanearProyectosLocalesPC()
	st.aplicarFiltro()
}

func (st *projectsMgrDlgState) aplicarFiltro() {
	q := strings.ToLower(strings.TrimSpace(getCtrlText(st.edtFilter)))
	st.filtered = st.filtered[:0]
	for _, e := range st.allEntries {
		if q == "" ||
			strings.Contains(strings.ToLower(e.Name), q) ||
			strings.Contains(strings.ToLower(e.Vehicle), q) ||
			strings.Contains(strings.ToLower(e.ECU), q) ||
			strings.Contains(strings.ToLower(e.Path), q) {
			st.filtered = append(st.filtered, e)
		}
	}
	if st.selRow >= len(st.filtered) {
		st.selRow = len(st.filtered) - 1
	}
	if st.selRow < 0 && len(st.filtered) > 0 {
		st.selRow = 0
	}
	st.statusText = fmt.Sprintf(tr("pm_status_fmt", "%d proyecto(s) en %s"), len(st.filtered), rutaCarpetaProyectosBinols())
	if st.hwnd != 0 {
		fnInvalidateRect.Call(uintptr(st.hwnd), 0, 0)
	}
}

func (st *projectsMgrDlgState) abrirSeleccionado() {
	if st.parent == nil || st.selRow < 0 || st.selRow >= len(st.filtered) {
		return
	}
	p := st.filtered[st.selRow].Path
	fnDestroyWindow.Call(uintptr(st.hwnd))
	st.parent.cargarProyectoBProj(p)
}

func (st *projectsMgrDlgState) guardarActualEnBiblioteca() {
	g := st.parent
	if g == nil || g.img == nil {
		st.statusText = tr("st_open_bin_first", "Open a main binary (Ctrl+B) first.")
		fnInvalidateRect.Call(uintptr(st.hwnd), 0, 0)
		return
	}
	g.asegurarProyectoInicializado()
	dir := rutaCarpetaProyectosBinols()
	_ = os.MkdirAll(dir, 0o755)
	base := "project"
	if g.proyecto != nil && strings.TrimSpace(g.proyecto.Metadata.Vehicle) != "" {
		base = strings.TrimSpace(g.proyecto.Metadata.Vehicle)
	} else if g.binPath != "" {
		base = strings.TrimSuffix(filepath.Base(g.binPath), filepath.Ext(g.binPath))
	}
	repl := strings.NewReplacer("/", "_", "\\", "_", ":", "_", "*", "_", "?", "_", "\"", "_", "<", "_", ">", "_", "|", "_")
	base = repl.Replace(base)
	if base == "" {
		base = "binols_project"
	}
	dst := filepath.Join(dir, base+".bproj")
	g.proyecto.Name = base
	if err := binols.GuardarProyectoBProj(dst, g.proyecto); err != nil {
		st.statusText = "Error: " + err.Error()
		fnInvalidateRect.Call(uintptr(st.hwnd), 0, 0)
		return
	}
	g.projPath = dst
	registrarArchivoReciente(dst)
	st.recargar()
	st.statusText = fmt.Sprintf(tr("pm_saved_fmt", "Proyecto guardado en biblioteca: %s"), filepath.Base(dst))
	fnInvalidateRect.Call(uintptr(st.hwnd), 0, 0)
}

func (st *projectsMgrDlgState) visibleRows() int {
	rowH := uiPx32(26)
	hdrH := uiPx32(26)
	v := int((st.listRect.Bottom - (st.listRect.Top + hdrH)) / rowH)
	if v < 1 {
		v = 1
	}
	return v
}

// buscarProyectoSimilarEnBiblioteca escanea los proyectos .bproj locales (estilo WinOLS)
// para detectar si el binario importado ya existe (CRC32 exacto = 100%) o coincide por SW/similitud (>=75%).
func buscarProyectoSimilarEnBiblioteca(binBytes []byte, swID, ecuSummary string, extraDirs ...string) *matchLocalProjectResult {
	if len(binBytes) < 256 {
		return nil
	}
	binCRC := crc32.ChecksumIEEE(binBytes)
	swNorm := strings.ToUpper(strings.TrimSpace(swID))
	entries := escanearProyectosLocalesPC(extraDirs...)
	var best *matchLocalProjectResult

	for _, ent := range entries {
		prj, err := binols.CargarProyectoBProj(ent.Path)
		if err != nil || prj == nil || len(prj.OrigBytes) == 0 {
			continue
		}
		score := 0
		exact := false
		if len(prj.OrigBytes) == len(binBytes) {
			if crc32.ChecksumIEEE(prj.OrigBytes) == binCRC {
				score = 100
				exact = true
			} else {
				// Comprobar versiones guardadas por si se importa un archivo modificado ya registrado
				for vi := range prj.Versions {
					if vBytes, errV := prj.ReconstruirVersion(vi); errV == nil && len(vBytes) == len(binBytes) && crc32.ChecksumIEEE(vBytes) == binCRC {
						score = 100
						exact = true
						break
					}
				}
				if !exact {
					// Comparación rápida por muestreo uniforme (256 puntos × 64 B)
					nSamp := 256
					step := len(binBytes) / nSamp
					if step < 64 {
						step = 64
					}
					matchedB, totalB := 0, 0
					for off := 0; off+64 <= len(binBytes); off += step {
						for k := 0; k < 64; k++ {
							if binBytes[off+k] == prj.OrigBytes[off+k] {
								matchedB++
							}
							totalB++
						}
					}
					if totalB > 0 {
						simPct := (matchedB * 100) / totalB
						if simPct > score {
							score = simPct
						}
					}
					// Bonificación si coincide exactamente el Software ID de la ECU
					pSW := strings.ToUpper(strings.TrimSpace(prj.Metadata.SWNumber))
					if swNorm != "" && len(swNorm) >= 6 && pSW != "" && (strings.Contains(pSW, swNorm) || strings.Contains(swNorm, pSW)) {
						if score < 92 {
							score = 92
						}
					}
				}
			}
		}
		if score < 75 {
			continue
		}
		mapCnt := 0
		if prj.Ecu != nil {
			mapCnt = len(prj.Ecu.Caracteristicas)
		}
		cand := &matchLocalProjectResult{
			Path:       ent.Path,
			Name:       ent.Name,
			Vehicle:    strings.TrimSpace(prj.Metadata.Vehicle),
			ECU:        strings.TrimSpace(prj.Metadata.EcuType),
			SWNumber:   strings.TrimSpace(prj.Metadata.SWNumber),
			MapCount:   mapCnt,
			Versions:   len(prj.Versions),
			Score:      score,
			ExactMatch: exact,
		}
		if best == nil || cand.Score > best.Score || (cand.Score == best.Score && cand.MapCount > best.MapCount) {
			best = cand
		}
	}
	return best
}

// autoGuardarProyectoEnBiblioteca guarda el proyecto actual en la carpeta local de biblioteca (.bproj)
// si aún no tiene ruta .bproj asignada, para que aparezca en el Gestor y en la autodetección (T8).
func (g *guiAppState) autoGuardarProyectoEnBiblioteca() string {
	if g == nil || g.img == nil {
		return ""
	}
	g.asegurarProyectoInicializado()
	if g.proyecto == nil {
		return ""
	}
	dst := g.projPath
	if dst == "" {
		dir := rutaCarpetaProyectosBinols()
		_ = os.MkdirAll(dir, 0o755)
		base := strings.TrimSpace(g.proyecto.Metadata.Vehicle)
		if base == "" && g.binPath != "" {
			base = strings.TrimSuffix(filepath.Base(g.binPath), filepath.Ext(g.binPath))
		}
		if g.proyecto.Metadata.SWNumber != "" && !strings.Contains(strings.ToLower(base), strings.ToLower(g.proyecto.Metadata.SWNumber)) {
			base += "_" + g.proyecto.Metadata.SWNumber
		}
		repl := strings.NewReplacer("/", "_", "\\", "_", ":", "_", "*", "_", "?", "_", "\"", "_", "<", "_", ">", "_", "|", "_", " ", "_")
		base = strings.Trim(repl.Replace(base), "_")
		if base == "" {
			base = "binols_project"
		}
		dst = filepath.Join(dir, base+".bproj")
		g.proyecto.Name = base
	}
	if err := binols.GuardarProyectoBProj(dst, g.proyecto); err != nil {
		return ""
	}
	g.projPath = dst
	registrarArchivoReciente(dst)
	return dst
}

// importarMapasDeProyectoSimilar transfiere los mapas y metadatos de un proyecto similar
// de la biblioteca sobre el binario actualmente cargado (sin sobrescribir los bytes del binario).
func (g *guiAppState) importarMapasDeProyectoSimilar(projPath string) bool {
	if g == nil || g.img == nil || projPath == "" {
		return false
	}
	prj, err := binols.CargarProyectoBProj(projPath)
	if err != nil || prj == nil {
		return false
	}
	if prj.Ecu != nil && len(prj.Ecu.Caracteristicas) > 0 {
		g.ecu = prj.Ecu
		g.a2lPath = filepath.Base(projPath)
		g.a2l = nil
		g.selCharIdx = -1
		g.sincronizarEndianDesdeEcu()
		g.postCargarDefinicionECU(projPath, "ProjectDB")
	}
	g.asegurarProyectoInicializado()
	if g.proyecto != nil {
		g.proyecto.Metadata = prj.Metadata
		if prj.Ecu != nil {
			g.proyecto.Ecu = prj.Ecu
		}
	}
	g.actualizarTituloYEstado(fmt.Sprintf(tr("st_sim_proj_imported", "Imported maps & metadata from similar project: %s"), filepath.Base(projPath)))
	return true
}

// ofrecerProyectoSimilarAlImportar comprueba al importar un .bin si ya existe un proyecto idéntico
// o similar en la biblioteca local y despliega un menú oscuro en 1 clic (T8).
func (g *guiAppState) ofrecerProyectoSimilarAlImportar(rutaBin string) bool {
	if g == nil || g.hwnd == 0 || len(g.imgOrig) == 0 {
		return false
	}
	if os.Getenv("BINOLS_NO_IMPORT_POPUP") == "1" || strings.HasPrefix(strings.ToLower(rutaBin), strings.ToLower(os.TempDir())) {
		return false
	}
	m := buscarProyectoSimilarEnBiblioteca(g.imgOrig, g.perfilECU.SoftwareID, g.perfilECU.Resumen())
	if m == nil {
		return false
	}
	pendingSimProjectMatch = m
	tag := fmt.Sprintf("%s (%d%%", m.Name, m.Score)
	if m.MapCount > 0 {
		tag += fmt.Sprintf(", %d maps", m.MapCount)
	}
	tag += ")"
	items := []darkMenuItem{
		{id: idSimProjOpen, label: fmt.Sprintf(tr("sim_proj_open", "Open existing project: %s"), tag)},
		{id: idSimProjImportMaps, label: tr("sim_proj_imp_maps", "Import maps & metadata onto this file")},
		{isSep: true},
		{id: idSimProjNew, label: tr("sim_proj_new", "Create new project (Project Properties)")},
	}
	var rc gRect
	fnGetWindowRect.Call(uintptr(g.hwnd), uintptr(unsafe.Pointer(&rc)))
	cx := rc.Left + (rc.Right-rc.Left)/2 - uiPx32(140)
	cy := rc.Top + (rc.Bottom-rc.Top)/3
	g.mostrarPopupOscuroEnXY(cx, cy, items)
	return true
}

func (g *guiAppState) ejecutarAccionProyectoSimilar(cmdID uint16) bool {
	m := pendingSimProjectMatch
	pendingSimProjectMatch = nil
	if m == nil {
		return false
	}
	switch cmdID {
	case idSimProjOpen:
		g.cargarProyectoBProj(m.Path)
		return true
	case idSimProjImportMaps:
		return g.importarMapasDeProyectoSimilar(m.Path)
	case idSimProjNew:
		if activeUIConfig.ShowProjPropsOnImport {
			g.abrirDialogoPropiedadesProyecto()
		}
		return true
	}
	return false
}

func (st *projectsMgrDlgState) relayout() {
	if st == nil || st.hwnd == 0 {
		return
	}
	var rc gRect
	fnGetClientRect.Call(uintptr(st.hwnd), uintptr(unsafe.Pointer(&rc)))
	cw, ch := rc.Right-rc.Left, rc.Bottom-rc.Top
	if cw < 480 || ch < 320 {
		return
	}
	pad := uiPx32(14)
	ctrlH := uiPx32(28)
	refW := uiPx32(110)
	fnMoveWindow.Call(uintptr(st.edtFilter), uintptr(pad), uintptr(uiPx32(12)), uintptr(cw-2*pad-refW-uiPx32(8)), uintptr(ctrlH), 1)
	fnMoveWindow.Call(uintptr(st.btnRefr), uintptr(cw-pad-refW), uintptr(uiPx32(12)), uintptr(refW), uintptr(ctrlH), 1)

	footY := ch - uiPx32(42)
	saveW := uiPx32(196)
	openW := uiPx32(148)
	closeW := uiPx32(104)
	fnMoveWindow.Call(uintptr(st.btnSave), uintptr(pad), uintptr(footY), uintptr(saveW), uintptr(ctrlH), 1)
	fnMoveWindow.Call(uintptr(st.btnClose), uintptr(cw-pad-closeW), uintptr(footY), uintptr(closeW), uintptr(ctrlH), 1)
	fnMoveWindow.Call(uintptr(st.btnOpen), uintptr(cw-pad-closeW-uiPx32(8)-openW), uintptr(footY), uintptr(openW), uintptr(ctrlH), 1)

	st.listRect = gRect{Left: pad, Top: uiPx32(50), Right: cw - pad, Bottom: footY - uiPx32(26)}
	st.scroll = clampScrollPos(st.scroll, st.visibleRows(), len(st.filtered))
	fnInvalidateRect.Call(uintptr(st.hwnd), 0, 0)
}

func projectsMgrWndProc(hwnd syscall.Handle, msg uint32, wParam, lParam uintptr) uintptr {
	st := activePMDlg
	if st == nil || st.hwnd != hwnd {
		r, _, _ := fnDefWindowProcW.Call(uintptr(hwnd), uintptr(msg), wParam, lParam)
		return r
	}
	switch msg {
	case gWMGetMinMaxInfo:
		if lParam != 0 {
			mmi := (*aiMinMaxInfo)(ptrFromLParam(lParam))
			minW, minH := uiClampClientToScreen(uiPx32(580), uiPx32(360))
			mmi.MinTrackSize.X = minW
			mmi.MinTrackSize.Y = minH
			return 0
		}
	case gWMSize:
		st.relayout()
		return 0
	case gWMEraseBkgnd:
		return 1
	case gWMCtlColorEdit:
		if st.editBrush != 0 {
			th := currentTheme()
			edBg := darkenRGB(th.Bg, 0.12)
			fnSetTextColor.Call(wParam, gRGB(th.Text.r, th.Text.g, th.Text.b))
			fnSetBkColor.Call(wParam, gRGB(edBg.r, edBg.g, edBg.b))
			return uintptr(st.editBrush)
		}
	case gWMDrawItem:
		if lParam != 0 {
			dis := (*drawItemStruct)(ptrFromLParam(lParam))
			dibujarBotonDialogoOscuro(dis, dis.ctlID == idPmBtnOpen, false, st.fontUI)
			return 1
		}
	case gWMPaint:
		var ps gPaintStruct
		hdc, _, _ := fnBeginPaint.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&ps)))
		if hdc != 0 {
			var cr gRect
			fnGetClientRect.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&cr)))
			cw, ch := cr.Right-cr.Left, cr.Bottom-cr.Top
			if cw > 0 && ch > 0 {
				mdc, _, _ := fnCreateCompatibleDC.Call(hdc)
				mbm, _, _ := fnCreateCompatibleBitmap.Call(hdc, uintptr(cw), uintptr(ch))
				oldB, _, _ := fnSelectObject.Call(mdc, mbm)
				dc := syscall.Handle(mdc)
				th := currentTheme()
				fillSolidRect(dc, 0, 0, cw, ch, th.Bg.r, th.Bg.g, th.Bg.b)

				lr := st.listRect
				hdrH := uiPx32(26)
				rowH := uiPx32(26)
				listBg := darkenRGB(th.Bg, 0.14)
				fillSolidRect(dc, lr.Left, lr.Top, lr.Right, lr.Bottom, listBg.r, listBg.g, listBg.b)
				frameSolidRect(dc, lr.Left, lr.Top, lr.Right, lr.Bottom, th.Border.r, th.Border.g, th.Border.b)
				fillSolidRect(dc, lr.Left+1, lr.Top+1, lr.Right-1, lr.Top+hdrH, th.Panel.r, th.Panel.g, th.Panel.b)
				drawTextAt(dc, st.fontMono, tr("pm_list_hdr", "Project                  | Vehicle / ECU                  | Ver | Modified"),
					lr.Left+10, lr.Top+1, lr.Right-18, lr.Top+hdrH, th.Muted.r, th.Muted.g, th.Muted.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000)

				vis := st.visibleRows()
				total := len(st.filtered)
				rightLim := lr.Right - 16
				if total == 0 {
					drawTextAt(dc, st.fontUI, tr("pm_empty", "No hay proyectos .bproj aún. Pulsa 'Guardar actual aquí' para empezar tu biblioteca."),
						lr.Left+12, lr.Top+hdrH+12, rightLim-12, lr.Top+hdrH+42, th.Muted.r, th.Muted.g, th.Muted.b, gDTCenter|gDTVCenter|gDTSingleLine|0x00008000)
				}
				for i := 0; i < vis && st.scroll+i < total; i++ {
					idx := st.scroll + i
					e := st.filtered[idx]
					ry := lr.Top + hdrH + int32(i)*rowH
					if idx == st.selRow {
						selBg := blendRGB(th.Panel, th.Accent, 0.28)
						fillSolidRect(dc, lr.Left+1, ry, rightLim, ry+rowH, selBg.r, selBg.g, selBg.b)
					} else if i%2 == 1 {
						altBg := blendRGB(listBg, th.Panel, 0.25)
						fillSolidRect(dc, lr.Left+1, ry, rightLim, ry+rowH, altBg.r, altBg.g, altBg.b)
					}
					vehEcu := strings.TrimSpace(e.Vehicle + " " + e.ECU)
					if vehEcu == "" {
						vehEcu = filepath.Dir(e.Path)
					}
					nm := e.Name
					if len([]rune(nm)) > 24 {
						nm = string([]rune(nm)[:23]) + "…"
					}
					if len([]rune(vehEcu)) > 30 {
						vehEcu = string([]rune(vehEcu)[:29]) + "…"
					}
					line := fmt.Sprintf("%-24s | %-30s | %3d | %s", nm, vehEcu, e.Versions, e.ModTime.Format("2006-01-02 15:04"))
					drawTextAt(dc, st.fontMono, line, lr.Left+10, ry, rightLim-4, ry+rowH, th.Text.r, th.Text.g, th.Text.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000)
				}
				if total > vis {
					st.vScroll.Draw(dc, lr.Right-15, lr.Top+hdrH, lr.Right-1, lr.Bottom-1, st.scroll, vis, total)
				} else {
					st.vScroll.visible = false
				}
				drawTextAt(dc, st.fontUI, st.statusText, lr.Left, lr.Bottom+uiPx32(4), lr.Right, lr.Bottom+uiPx32(22), th.Accent.r, th.Accent.g, th.Accent.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000)

				fnBitBlt.Call(hdc, 0, 0, uintptr(cw), uintptr(ch), mdc, 0, 0, gSRCCOPY)
				fnSelectObject.Call(mdc, oldB)
				fnDeleteObject.Call(mbm)
				fnDeleteDC.Call(mdc)
			}
			fnEndPaint.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&ps)))
		}
		return 0
	case gWMMouseWhl:
		delta := int16((wParam >> 16) & 0xFFFF)
		if delta > 0 {
			st.scroll -= 3
		} else {
			st.scroll += 3
		}
		st.scroll = clampScrollPos(st.scroll, st.visibleRows(), len(st.filtered))
		fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
		return 0
	case gWMLButtonDown:
		x := int32(int16(lParam & 0xFFFF))
		y := int32(int16((lParam >> 16) & 0xFFFF))
		if ok, np := st.vScroll.OnLButtonDown(hwnd, x, y); ok {
			st.scroll = np
			fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			return 0
		}
		hdrH := uiPx32(26)
		rowH := uiPx32(26)
		if x >= st.listRect.Left && x < st.listRect.Right-16 && y >= st.listRect.Top+hdrH && y < st.listRect.Bottom {
			row := st.scroll + int((y-(st.listRect.Top+hdrH))/rowH)
			if row >= 0 && row < len(st.filtered) {
				st.selRow = row
				fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			}
		}
		return 0
	case gWMLButtonDbl:
		x := int32(int16(lParam & 0xFFFF))
		y := int32(int16((lParam >> 16) & 0xFFFF))
		hdrH := uiPx32(26)
		rowH := uiPx32(26)
		if x >= st.listRect.Left && x < st.listRect.Right-16 && y >= st.listRect.Top+hdrH && y < st.listRect.Bottom {
			row := st.scroll + int((y-(st.listRect.Top+hdrH))/rowH)
			if row >= 0 && row < len(st.filtered) {
				st.selRow = row
				st.abrirSeleccionado()
			}
		}
		return 0
	case gWMCommand:
		id := uint32(wParam & 0xFFFF)
		code := uint16((wParam >> 16) & 0xFFFF)
		if id == idPmEdtFilter && code == gENChange {
			st.aplicarFiltro()
			return 0
		}
		switch id {
		case idPmBtnRefresh:
			st.recargar()
			return 0
		case idPmBtnSave:
			st.guardarActualEnBiblioteca()
			return 0
		case idPmBtnOpen:
			st.abrirSeleccionado()
			return 0
		case idPmBtnClose:
			fnDestroyWindow.Call(uintptr(hwnd))
			return 0
		}
	case gWMKeyDown:
		if wParam == gVKEscape {
			fnDestroyWindow.Call(uintptr(hwnd))
			return 0
		}
		if wParam == gVKReturn {
			st.abrirSeleccionado()
			return 0
		}
	case gWMClose:
		fnDestroyWindow.Call(uintptr(hwnd))
		return 0
	case gWMDestroy:
		for _, h := range []syscall.Handle{st.fontUI, st.fontMono, st.editBrush} {
			if h != 0 {
				fnDeleteObject.Call(uintptr(h))
			}
		}
		if activePMDlg == st {
			activePMDlg = nil
		}
		return 0
	}
	r, _, _ := fnDefWindowProcW.Call(uintptr(hwnd), uintptr(msg), wParam, lParam)
	return r
}
