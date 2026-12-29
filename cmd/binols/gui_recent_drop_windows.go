//go:build windows

package main

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"

	"binols"
)

const (
	gWMDropFiles     = 0x0233
	idMenuRecentBase = 1950
	maxRecentFiles   = 6

	// Acciones al arrastrar/soltar un segundo binario sobre un proyecto abierto (K3)
	idDropAsVersion = 1710
	idDropAsCompare = 1711
	idDropNewTab    = 1712
	idDropReplace   = 1713
)

var (
	shell32Drop      = syscall.NewLazyDLL("shell32.dll")
	fnDragAcceptFile = shell32Drop.NewProc("DragAcceptFiles")
	fnDragQueryFileW = shell32Drop.NewProc("DragQueryFileW")
	fnDragFinish     = shell32Drop.NewProc("DragFinish")
)

func activarDragAndDrop(hwnd uintptr) {
	if hwnd != 0 {
		fnDragAcceptFile.Call(hwnd, 1)
	}
}

// procesarDropFiles extrae las rutas de archivos soltados en la ventana principal
// (WM_DROPFILES) y los abre según su extensión (.ols/.olsx/.a2l/.xdf/.kp/.olc/.zip/.bin/.hex/.s19).
func (g *guiAppState) procesarDropFiles(hDrop uintptr) {
	if hDrop == 0 {
		return
	}
	defer fnDragFinish.Call(hDrop)
	cnt, _, _ := fnDragQueryFileW.Call(hDrop, 0xFFFFFFFF, 0, 0)
	if cnt == 0 || cnt > 16 {
		return
	}
	var buf [1024]uint16
	for i := uintptr(0); i < cnt; i++ {
		n, _, _ := fnDragQueryFileW.Call(hDrop, i, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
		if n == 0 {
			continue
		}
		ruta := syscall.UTF16ToString(buf[:n])
		if ruta == "" {
			continue
		}
		g.abrirArchivoPorExtension(ruta)
	}
}

func (g *guiAppState) abrirArchivoPorExtension(ruta string) {
	ext := strings.ToLower(filepath.Ext(ruta))
	switch ext {
	case ".bproj":
		g.cargarProyectoBProj(ruta)
	case ".frf", ".sgo", ".odx", ".odx-f":
		g.abrirDialogoImportarVAG(ruta)
	case ".bpatch", ".rxpatch", ".rxpack":
		g.abrirDialogoParchesYFormatos()
	case ".csv":
		// T10: Detectar automáticamente si el .csv arrastrado es un Map Pack (WinOLS/Binols/DAMOS) o un Datalog
		if raw, err := os.ReadFile(ruta); err == nil && binols.EsCSVMapPack(raw) {
			g.cargarA2L(ruta)
			return
		}
		g.abrirDialogoDatalogViewer(ruta)
	case ".log", ".dl":
		g.abrirDialogoDatalogViewer(ruta)
	case ".a2l", ".dam", ".xdf", ".kp", ".olc", ".ols", ".olsx", ".zip":
		g.cargarA2L(ruta)
	default:
		// K3: Si ya hay un binario cargado y el usuario suelta otro archivo binario,
		// ofrecer en 1 clic importarlo como nueva versión para comparar, referencia Cmp, nueva pestaña o reemplazar.
		if g.img != nil && g.hwnd != 0 {
			g.pendingDropBinPath = ruta
			var pt gPoint
			fnGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
			items := []darkMenuItem{
				{id: idDropAsVersion, label: tr("drop_as_ver", "Importar como nueva versión (Comparar)") + " — " + filepath.Base(ruta)},
				{id: idDropAsCompare, label: tr("drop_as_cmp", "Cargar como referencia de comparación (Cmp: Diff)")},
				{id: idDropNewTab, label: tr("drop_new_tab", "Abrir en nueva pestaña de proyecto")},
				{isSep: true},
				{id: idDropReplace, label: tr("drop_replace", "Reemplazar binario principal actual")},
			}
			g.mostrarPopupOscuroEnXY(pt.X, pt.Y, items)
			return
		}
		g.cargarBinario(ruta)
	}
}

func (g *guiAppState) ejecutarAccionDropBinario(cmdID uint16) bool {
	if g == nil || g.pendingDropBinPath == "" {
		return false
	}
	ruta := g.pendingDropBinPath
	g.pendingDropBinPath = ""
	switch cmdID {
	case idDropAsVersion:
		return g.importarRutaComoVersionComparar(ruta)
	case idDropAsCompare:
		return g.compararConRutaBinario(ruta)
	case idDropNewTab:
		g.nuevaPestanaProyecto()
		g.cargarBinario(ruta)
		return true
	case idDropReplace:
		g.cargarBinario(ruta)
		return true
	}
	return false
}

func rutaRecientesBinols() string {
	dir, err := os.UserConfigDir()
	if err != nil || dir == "" {
		return ""
	}
	return filepath.Join(dir, "binols", "recent.txt")
}

func cargarArchivosRecientes() []string {
	p := rutaRecientesBinols()
	if p == "" {
		return nil
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return nil
	}
	var out []string
	seen := map[string]bool{}
	for _, ln := range strings.Split(string(b), "\n") {
		t := strings.TrimSpace(ln)
		if t == "" {
			continue
		}
		lo := strings.ToLower(t)
		if seen[lo] {
			continue
		}
		if _, err := os.Stat(t); err != nil {
			continue
		}
		seen[lo] = true
		out = append(out, t)
		if len(out) >= maxRecentFiles {
			break
		}
	}
	return out
}

func registrarArchivoReciente(ruta string) {
	ruta = strings.TrimSpace(ruta)
	if ruta == "" || strings.Contains(ruta, "::") {
		return
	}
	tmpDir := strings.ToLower(os.TempDir())
	if tmpDir != "" && strings.HasPrefix(strings.ToLower(ruta), tmpDir) {
		return
	}
	abs, err := filepath.Abs(ruta)
	if err == nil {
		ruta = abs
	}
	p := rutaRecientesBinols()
	if p == "" {
		return
	}
	cur := cargarArchivosRecientes()
	out := []string{ruta}
	loNew := strings.ToLower(ruta)
	for _, r := range cur {
		if strings.ToLower(r) == loNew {
			continue
		}
		out = append(out, r)
		if len(out) >= maxRecentFiles {
			break
		}
	}
	_ = os.MkdirAll(filepath.Dir(p), 0700)
	_ = os.WriteFile(p, []byte(strings.Join(out, "\n")+"\n"), 0600)
}
