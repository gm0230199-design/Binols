//go:build windows

// Multi-version project (.bproj) GUI integration & unified cross-view diff jump (F3/Shift+F3)
// for Binols 7.2.2.
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package main

import (
	"fmt"
	"path/filepath"
	"strings"

	"binols"
)

const (
	idVerItemBase    = 1900 // 1900..1939: seleccionar versión dentro del proyecto .bproj
	maxVerMenuItems  = 40
	idMenuNextDiffF3 = 1290
	idMenuPrevDiffF3 = 1291
)

type diffBlockSpan struct {
	start uint64
	end   uint64 // inclusive
}

// listarBloquesDiff devuelve todos los bloques contiguos donde g.img difiere de g.imgOrig.
func (g *guiAppState) listarBloquesDiff() []diffBlockSpan {
	if g.img == nil || len(g.imgOrig) == 0 {
		return nil
	}
	base := g.hexOriginAddr()
	var spans []diffBlockSpan
	for _, s := range g.img.Segmentos {
		inDiff := false
		var curStart, curEnd uint64
		for i, b := range s.Bytes {
			abs := s.Inicio + uint64(i)
			if abs < base {
				continue
			}
			orig, okO := g.origByteAt(int(abs - base))
			diff := okO && b != orig
			if diff {
				if !inDiff {
					curStart = abs
					inDiff = true
				}
				curEnd = abs
			} else if inDiff {
				spans = append(spans, diffBlockSpan{start: curStart, end: curEnd})
				inDiff = false
			}
		}
		if inDiff {
			spans = append(spans, diffBlockSpan{start: curStart, end: curEnd})
		}
	}
	return spans
}

// direccionCursorActual devuelve la dirección activa en la vista actual (Tabla 2D, 2D Bin o Hexdump).
func (g *guiAppState) direccionCursorActual() (uint64, bool) {
	if g.img == nil {
		return 0, false
	}
	switch g.tabActiva {
	case 3:
		if g.hexSelValid {
			return g.hexSelEnd, true
		}
		return g.hexTopAddr(), true
	case 1:
		if g.viewBin2D || g.ecu == nil || g.selCharIdx < 0 {
			if g.bin2DInspectValid {
				return g.bin2DInspectAddr, true
			}
			return g.hexOriginAddr() + g.bin2DOff, true
		}
		a, _, ok := g.offsetCeldaSeleccionada()
		return a, ok
	default:
		a, _, ok := g.offsetCeldaSeleccionada()
		if ok {
			return a, true
		}
		if g.hexSelValid {
			return g.hexSelEnd, true
		}
		return g.hexOriginAddr(), true
	}
}

// seleccionarMapaYCeldasParaDireccion busca si alguna característica del ECU cubre addr
// y actualiza selCharIdx/selRow/selCol sincronizados.
func (g *guiAppState) seleccionarMapaYCeldasParaDireccion(addr uint64) (string, bool) {
	if g.ecu == nil || g.img == nil {
		return "", false
	}
	for i := range g.ecu.Caracteristicas {
		c := &g.ecu.Caracteristicas[i]
		if c.Address == nil {
			continue
		}
		off, ok := g.ecu.ResolverDireccion(g.img, *c.Address)
		if !ok {
			continue
		}
		sz := c.Format.Tamano()
		if sz <= 0 {
			sz = 1
		}
		rows, cols := 1, 1
		if len(c.Dims) >= 2 && c.Dims[0] > 0 && c.Dims[1] > 0 {
			rows, cols = c.Dims[0], c.Dims[1]
		} else if len(c.Dims) == 1 && c.Dims[0] > 0 {
			cols = c.Dims[0]
		}
		totalBytes := uint64(rows * cols * sz)
		if addr >= off && addr < off+totalBytes {
			cellIdx := int((addr - off) / uint64(sz))
			r := cellIdx / cols
			col := cellIdx % cols
			if c.Transposed {
				r, col = col, r
			}
			g.selCharIdx = i
			g.viewTranspose = c.Transposed
			g.selRow, g.selCol = r, col
			g.selRowStart, g.selColStart = r, col
			for fi, ci := range g.filtradas {
				if ci == i {
					g.listSelIdx = fi
					break
				}
			}
			if g.lvCaracts != 0 {
				fnInvalidateRect.Call(uintptr(g.lvCaracts), 0, 0)
			}
			return c.Nombre, true
		}
	}
	return "", false
}

// saltarSiguienteBloqueDiff salta al siguiente (dir>0) o anterior (dir<0) bloque modificado
// respecto a g.imgOrig, sincronizando Hexdump, 2D Bin y Tabla 2D (F3 / Shift+F3).
func (g *guiAppState) saltarSiguienteBloqueDiff(dir int) bool {
	if g.img == nil || len(g.imgOrig) == 0 {
		g.actualizarTituloYEstado(tr("st_no_diff", "No binary differences found"))
		return false
	}
	spans := g.listarBloquesDiff()
	if len(spans) == 0 {
		g.actualizarTituloYEstado(tr("st_no_diff", "No binary differences found"))
		return false
	}
	cur, _ := g.direccionCursorActual()
	targetIdx := 0
	if dir >= 0 {
		found := false
		for i, sp := range spans {
			if sp.start > cur {
				targetIdx = i
				found = true
				break
			}
		}
		if !found {
			targetIdx = 0 // wrap al primer bloque
		}
	} else {
		found := false
		for i := len(spans) - 1; i >= 0; i-- {
			if spans[i].end < cur {
				targetIdx = i
				found = true
				break
			}
		}
		if !found {
			targetIdx = len(spans) - 1 // wrap al último bloque
		}
	}

	sp := spans[targetIdx]
	szBytes := int(sp.end-sp.start) + 1
	// Sincronizar Hexdump
	g.hexCentrarEnDireccion(sp.start, sp.end)
	// Sincronizar 2D Bin
	baseImg := g.hexOriginAddr()
	if sp.start >= baseImg {
		rel := sp.start - baseImg
		winBytes := uint64(g.bin2DWindowSamples() * g.bin2DStep())
		if rel > winBytes/4 {
			g.bin2DOff = rel - winBytes/4
		} else {
			g.bin2DOff = 0
		}
		g.bin2DInspectAddr = sp.start
		g.bin2DInspectValid = true
	}
	// Sincronizar mapa 2D si la dirección pertenece a un mapa conocido
	mapTag := ""
	if mapName, okM := g.seleccionarMapaYCeldasParaDireccion(sp.start); okM {
		mapTag = " [" + mapName + "]"
		if g.tabActiva == 0 {
			g.asegurarCelda2DVisible()
		}
	}
	g.sincronizarValorCeldaSeleccionada()
	if g.canvas != 0 {
		fnInvalidateRect.Call(uintptr(g.canvas), 0, 0)
	}
	g.actualizarTituloYEstado(fmt.Sprintf(tr("st_diff_blk_jump", "Diff %d/%d: %s..%s (%d B)%s"),
		targetIdx+1, len(spans), g.formatDispAddr(sp.start), g.formatDispAddr(sp.end), szBytes, mapTag))
	return true
}

// asegurarProyectoInicializado garantiza que g.proyecto existe para la sesión actual.
func (g *guiAppState) asegurarProyectoInicializado() bool {
	if g.img == nil || len(g.imgOrig) == 0 {
		return false
	}
	if g.proyecto == nil {
		name := "Binols_Project"
		if g.binPath != "" {
			name = strings.TrimSuffix(filepath.Base(g.binPath), filepath.Ext(g.binPath))
		}
		g.proyecto = binols.NuevoProyectoBinols(
			name,
			filepath.Base(g.binPath),
			filepath.Base(g.a2lPath),
			g.imgOrig,
			g.hexOriginAddr(),
			g.ecu,
		)
	}
	g.proyecto.Ecu = g.ecu
	if len(g.bookmarks) > 0 {
		cp := make([]binols.ProyectoBookmark, len(g.bookmarks))
		copy(cp, g.bookmarks)
		g.proyecto.Bookmarks = cp
	}
	return true
}

// guardarProyectoBProjGUI guarda el proyecto multi-versión (.bproj) a disco.
func (g *guiAppState) guardarProyectoBProjGUI() {
	if !g.asegurarProyectoInicializado() {
		g.actualizarTituloYEstado(tr("st_open_bin_first", "Open a main binary (Ctrl+B) first."))
		return
	}
	g.proyecto.ActualizarVersionActual(g.img.ABin())
	dst := g.projPath
	if dst == "" {
		defName := g.proyecto.Name + ".bproj"
		flt := makeFilterUTF16(tr("flt_bproj", "Binols Project (*.bproj)"), "*.bproj", tr("flt_all", "All Files (*.*)"), "*.*")
		p, ok := dialogGuardarArchivo(g.hwnd, tr("m_save_proj", "Guardar proyecto (.bproj)..."), defName, flt)
		if !ok {
			return
		}
		if filepath.Ext(p) == "" {
			p += ".bproj"
		}
		dst = p
	}
	if err := binols.GuardarProyectoBProj(dst, g.proyecto); err != nil {
		g.actualizarTituloYEstado(fmt.Sprintf(tr("st_proj_err", "Error en proyecto .bproj: %v"), err))
		return
	}
	g.projPath = dst
	g.dirty = false
	g.limpiarAutosaveActual()
	registrarArchivoReciente(dst)
	g.aprenderYCompartirProyectoGuardado()
	ver := g.proyecto.Versions[g.proyecto.ActiveVersion]
	g.actualizarTituloYEstado(fmt.Sprintf(tr("st_proj_saved", "Proyecto guardado: %s | Versión %d/%d '%s' (%d B diff)"),
		filepath.Base(dst), g.proyecto.ActiveVersion+1, len(g.proyecto.Versions), ver.Name, ver.DiffCount))
}

// abrirProyectoBProjGUI abre un diálogo para seleccionar y cargar un archivo .bproj.
func (g *guiAppState) abrirProyectoBProjGUI() {
	flt := makeFilterUTF16(tr("flt_bproj", "Binols Project (*.bproj)"), "*.bproj", tr("flt_all", "All Files (*.*)"), "*.*")
	if p, ok := dialogAbrirArchivo(g.hwnd, tr("m_open_proj", "Abrir proyecto (.bproj)..."), flt); ok {
		g.cargarProyectoBProj(p)
	}
}

// cargarProyectoBProj carga un proyecto .bproj completo en memoria (ECU + Original + versión activa).
func (g *guiAppState) cargarProyectoBProj(ruta string) {
	proy, err := binols.CargarProyectoBProj(ruta)
	if err != nil {
		g.actualizarTituloYEstado(fmt.Sprintf(tr("st_proj_err", "Error en proyecto .bproj: %v"), err))
		return
	}
	modBytes, err := proy.ReconstruirVersion(proy.ActiveVersion)
	if err != nil {
		g.actualizarTituloYEstado(fmt.Sprintf(tr("st_proj_err", "Error en proyecto .bproj: %v"), err))
		return
	}
	registrarArchivoReciente(ruta)
	g.proyecto = proy
	g.projPath = ruta
	g.bookmarks = append([]binols.ProyectoBookmark(nil), proy.Bookmarks...)
	g.imgOrig = append([]byte(nil), proy.OrigBytes...)
	g.img = &binols.MemoryImage{
		Segmentos: []binols.Segmento{{Inicio: proy.BaseAddr, Bytes: modBytes}},
	}
	g.imgFmt = binols.FormatoPorExtension("proj.bin")
	g.binPath = filepath.Base(ruta) + "::" + proy.Versions[proy.ActiveVersion].Name
	g.ecu = proy.Ecu
	if proy.SourceDefName != "" {
		g.a2lPath = filepath.Base(ruta) + "::" + proy.SourceDefName
	} else {
		g.a2lPath = ruta
	}
	g.a2l = nil
	g.perfilECU = binols.DetectarPerfilECU(g.imgOrig)
	g.pointerTable = binols.DetectarTablaPunteros(g.imgOrig)
	g.dirty = false
	g.undoStack = nil
	g.redoStack = nil
	g.selCharIdx = -1
	g.listSelIdx = -1
	g.diffOffset = 0
	g.hexScrollOff = 0
	g.hexSelValid = false
	if g.ecu != nil {
		g.sincronizarEndianDesdeEcu()
		setCtrlText(g.btnSesion, tr("session", "Sesión")+": "+filepath.Base(ruta))
		g.refrescarLista()
		if len(g.filtradas) > 0 {
			g.selCharIdx = g.filtradas[0]
			g.listSelIdx = 0
			g.viewTranspose = g.ecu.Caracteristicas[g.selCharIdx].Transposed
		}
		g.seleccionarTab(0)
	} else {
		g.seleccionarTab(3)
	}
	ver := proy.Versions[proy.ActiveVersion]
	g.actualizarTituloYEstado(fmt.Sprintf(tr("st_proj_loaded", "Proyecto %s | Versión %d/%d '%s' (%d B diff)"),
		filepath.Base(ruta), proy.ActiveVersion+1, len(proy.Versions), ver.Name, ver.DiffCount))
}

// crearNuevaVersionProyectoGUI crea una nueva versión snapshot en g.proyecto a partir de g.img.
func (g *guiAppState) crearNuevaVersionProyectoGUI() {
	if !g.asegurarProyectoInicializado() {
		g.actualizarTituloYEstado(tr("st_open_bin_first", "Open a main binary (Ctrl+B) first."))
		return
	}
	verName := fmt.Sprintf("Stage v%d", len(g.proyecto.Versions))
	idx := g.proyecto.AgregarVersion(verName, "", g.img.ABin())
	ver := g.proyecto.Versions[idx]
	g.sincronizarBarraContextoInline()
	g.actualizarTituloYEstado(fmt.Sprintf(tr("st_ver_created", "Nueva versión creada: %d/%d '%s' (%d B diff vs Original)"),
		idx+1, len(g.proyecto.Versions), ver.Name, ver.DiffCount))
}

// tieneCambiosPendientesDeVersion comprueba si la imagen en memoria tiene modificaciones que aún no están
// registradas como snapshot exacto en la versión activa del proyecto (o respecto al original).
func (g *guiAppState) tieneCambiosPendientesDeVersion() bool {
	if g == nil || g.img == nil {
		return false
	}
	if g.dirty {
		return true
	}
	cur := g.img.ABin()
	if len(cur) == 0 {
		return false
	}
	if g.proyecto != nil && g.proyecto.ActiveVersion >= 0 && g.proyecto.ActiveVersion < len(g.proyecto.Versions) {
		if activeBytes, err := g.proyecto.ReconstruirVersion(g.proyecto.ActiveVersion); err == nil && len(activeBytes) == len(cur) {
			for i := range cur {
				if cur[i] != activeBytes[i] {
					return true
				}
			}
			return false
		}
	}
	if len(g.imgOrig) == len(cur) {
		for i := range cur {
			if cur[i] != g.imgOrig[i] {
				return true
			}
		}
	}
	return false
}

// nombreSugeridoVersionExport genera un nombre sugerido limpio para guardar una nueva versión al exportar.
func (g *guiAppState) nombreSugeridoVersionExport(exportFile string) string {
	nextNum := 1
	if g != nil && g.proyecto != nil && len(g.proyecto.Versions) > 0 {
		nextNum = len(g.proyecto.Versions)
	}
	base := strings.TrimSpace(strings.TrimSuffix(filepath.Base(exportFile), filepath.Ext(exportFile)))
	if base != "" {
		if len([]rune(base)) > 28 {
			base = string([]rune(base)[:28])
		}
		return fmt.Sprintf("Stage v%d — %s", nextNum, base)
	}
	return fmt.Sprintf("Stage v%d", nextNum)
}

// guardarVersionSnapshotExportacion registra una nueva versión snapshot en g.proyecto (y persiste .bproj si está abierto).
func (g *guiAppState) guardarVersionSnapshotExportacion(verName, comment string) (int, bool) {
	if !g.asegurarProyectoInicializado() {
		return -1, false
	}
	name := strings.TrimSpace(verName)
	if name == "" {
		name = g.nombreSugeridoVersionExport("")
	}
	idx := g.proyecto.AgregarVersion(name, strings.TrimSpace(comment), g.img.ABin())
	if g.projPath != "" {
		_ = binols.GuardarProyectoBProj(g.projPath, g.proyecto)
	}
	g.sincronizarBarraContextoInline()
	return idx, true
}

// preguntarGuardarNuevaVersionAlExportar pregunta al usuario (estilo WinOLS) si desea guardar
// los cambios como una nueva versión del proyecto antes de exportar el archivo binario/.ols.
// Devuelve false solo si el usuario elige Cancelar para abortar la exportación.
func (g *guiAppState) preguntarGuardarNuevaVersionAlExportar(exportFile string) bool {
	if g == nil || g.img == nil || g.hwnd == 0 || !g.tieneCambiosPendientesDeVersion() {
		return true
	}
	suggested := g.nombreSugeridoVersionExport(exportFile)
	res, chosenName := mostrarDialogoExportVersionOscuro(
		g.hwnd,
		tr("dlg_exp_ver_title", "Export — Save New Project Version?"),
		tr("dlg_exp_ver_head", "Save changes as a new project version before exporting?"),
		tr("dlg_exp_ver_body", "Enter a version name to record a snapshot in the project history before exporting, or choose Export Only to write the file without creating a new version."),
		suggested,
		tr("btn_save_ver_exp", "Save Version & Export"),
		tr("btn_export_only", "Export Only"),
		tr("btn_cancel", "Cancelar"),
	)
	if res == dlgResCancel {
		return false
	}
	if res == dlgResYes {
		if idx, ok := g.guardarVersionSnapshotExportacion(chosenName, "Export: "+filepath.Base(exportFile)); ok {
			ver := g.proyecto.Versions[idx]
			g.actualizarTituloYEstado(fmt.Sprintf(tr("st_exp_ver_saved", "Saved new version '%s' (%d B diff) before export."), ver.Name, ver.DiffCount))
		}
	}
	return true
}

// cambiarVersionProyectoGUI carga en memoria la versión idx de g.proyecto (manteniendo Original para Diff en vivo).
func (g *guiAppState) cambiarVersionProyectoGUI(idx int) {
	if g.proyecto == nil || idx < 0 || idx >= len(g.proyecto.Versions) {
		return
	}
	// Guardar cambios pendientes de la versión activa antes de cambiar
	if g.img != nil && g.dirty {
		g.proyecto.ActualizarVersionActual(g.img.ABin())
	}
	modBytes, err := g.proyecto.ReconstruirVersion(idx)
	if err != nil {
		g.actualizarTituloYEstado(fmt.Sprintf(tr("st_proj_err", "Error en proyecto .bproj: %v"), err))
		return
	}
	g.proyecto.ActiveVersion = idx
	g.img = &binols.MemoryImage{
		Segmentos: []binols.Segmento{{Inicio: g.proyecto.BaseAddr, Bytes: modBytes}},
	}
	g.dirty = false
	g.undoStack = nil
	g.redoStack = nil
	g.invalidarCacheModificadosLista()
	g.sincronizarBarraContextoInline()
	g.refrescarLista()
	if g.diffPanelVisible {
		g.recalcularListaDiferencias()
	}
	if g.selCharIdx >= 0 && g.ecu != nil && g.selCharIdx < len(g.ecu.Caracteristicas) {
		g.mostrarSeleccion()
	} else {
		g.sincronizarValorCeldaSeleccionada()
	}
	if g.lvCaracts != 0 {
		fnInvalidateRect.Call(uintptr(g.lvCaracts), 0, 0)
	}
	if g.canvas != 0 {
		fnInvalidateRect.Call(uintptr(g.canvas), 0, 0)
	}
	g.notificarVistasFlotantes()
	ver := g.proyecto.Versions[idx]
	g.actualizarTituloYEstado(fmt.Sprintf(tr("st_ver_switched", "Versión activa: %d/%d '%s' (%d B diff vs Original)"),
		idx+1, len(g.proyecto.Versions), ver.Name, ver.DiffCount))
}

// mostrarMenuVersionesProyectoGUI despliega el selector oscuro de versiones del proyecto.
func (g *guiAppState) mostrarMenuVersionesProyectoGUI() {
	if !g.asegurarProyectoInicializado() {
		g.actualizarTituloYEstado(tr("st_open_bin_first", "Open a main binary (Ctrl+B) first."))
		return
	}
	items := make([]darkMenuItem, 0, len(g.proyecto.Versions)+2)
	for i, v := range g.proyecto.Versions {
		if i >= maxVerMenuItems {
			break
		}
		lbl := fmt.Sprintf("%d. %s (%d B diff)", i+1, v.Name, v.DiffCount)
		items = append(items, darkMenuItem{
			id:      uintptr(idVerItemBase + i),
			label:   lbl,
			checked: i == g.proyecto.ActiveVersion,
		})
	}
	items = append(items,
		darkMenuItem{isSep: true},
		darkMenuItem{id: idMenuBranches, label: tr("m_branches", "Ramas rápidas por deltas...") + "\tCtrl+Alt+B"},
		darkMenuItem{id: idMenuNewVer, label: tr("m_new_ver", "Nueva versión (snapshot actual)")},
		darkMenuItem{id: idMenuSaveProj, label: tr("m_save_proj", "Guardar proyecto (.bproj)...")},
	)
	anchor := g.menuBtns[0]
	if anchor == 0 {
		anchor = g.btnSesion
	}
	g.mostrarPopupOscuroAnchor(anchor, idMenuSwitchVer, items)
}
