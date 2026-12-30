//go:build windows

// Production hardening helpers for the binols native Win32 GUI:
//   - Per-Monitor V2 DPI awareness for crisp rendering on high-DPI displays.
//   - Bounded Undo/Redo edit stack (Ctrl+Z / Ctrl+Y) for reversible ECU edits.
//   - Vet-clean lParam pointer conversion helper for Win32 WndProc callbacks.
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package main

import (
	"bytes"
	"fmt"
	"syscall"
	"unsafe"

	"binols"
)

var (
	uxthemeDLL                      = syscall.NewLazyDLL("uxtheme.dll")
	fnSetWindowTheme                = uxthemeDLL.NewProc("SetWindowTheme")
	fnLoadLibraryW                  = k32.NewProc("LoadLibraryW")
	fnGetProcAddress                = k32.NewProc("GetProcAddress")
	fnSetProcessDpiAwarenessContext = u32.NewProc("SetProcessDpiAwarenessContext")
	fnSetProcessDPIAware            = u32.NewProc("SetProcessDPIAware")
	fnSetWindowLongPtrW             = u32.NewProc("SetWindowLongPtrW")
	fnGetWindowLongPtrW             = u32.NewProc("GetWindowLongPtrW")

	uxDarkInitOnce           bool
	addrSetPreferredAppMode  uintptr
	addrAllowDarkModeForWnd  uintptr
)

const (
	gWMClose             = 0x0010
	gWMThemeChanged      = 0x031A
	gWMAppCSFixDone      = 0x8012
	gWMAppDetectMapsDone = 0x8013
	gMBYesNoCancel       = 0x00000003
	gMBIconWarning       = 0x00000030
	gIDYes               = 6
	gIDNo                = 7
	gIDCancel            = 2
	idMenuDeshacer       = 1107
	idMenuRehacer        = 1108
	idMenuVerDiff        = 1109
	idMenuFixChecksums   = 1110
	maxUndoHistory       = 500
	gGWLPUserData        = ^uintptr(20) // -21 (GWLP_USERDATA)
)

// activarModoOscuroWin32Proceso habilita ForceDark (uxtheme ordinal 135) a nivel de proceso
// en Windows 10 1903+ / Windows 11 para que scrollbars de EDIT y diálogos nativos salgan oscuros.
func activarModoOscuroWin32Proceso() {
	if uxDarkInitOnce {
		return
	}
	uxDarkInitOnce = true
	hMod, _, _ := fnLoadLibraryW.Call(uintptr(unsafe.Pointer(utf16Ptr("uxtheme.dll"))))
	if hMod == 0 {
		return
	}
	addrSetPreferredAppMode, _, _ = fnGetProcAddress.Call(hMod, 135)
	addrAllowDarkModeForWnd, _, _ = fnGetProcAddress.Call(hMod, 133)
	if addrSetPreferredAppMode != 0 {
		// 2 = ForceDark en Windows 10 1903+ / Windows 11
		syscall.SyscallN(addrSetPreferredAppMode, 2)
	}
}

// aplicarScrollbarOscuraWin32 fuerza el tema oscuro ("DarkMode_Explorer") sobre un control o ventana Win32
// para eliminar por completo las barras de desplazamiento blancas modo claro.
func aplicarScrollbarOscuraWin32(hwnd syscall.Handle) {
	if hwnd == 0 {
		return
	}
	activarModoOscuroWin32Proceso()
	if addrAllowDarkModeForWnd != 0 {
		syscall.SyscallN(addrAllowDarkModeForWnd, uintptr(hwnd), 1)
	}
	_ = fnSetWindowTheme.Find()
	if fnSetWindowTheme.Addr() != 0 {
		fnSetWindowTheme.Call(uintptr(hwnd), uintptr(unsafe.Pointer(utf16Ptr("DarkMode_Explorer"))), 0)
	}
	fnSendMessageW.Call(uintptr(hwnd), gWMThemeChanged, 0, 0)
}

type editPatch struct {
	addr    uint64
	antes   []byte
	despues []byte
}

type editOp struct {
	addr    uint64
	antes   []byte
	despues []byte
	patches []editPatch
	desc    string
}

func activarDPIAwareness() {
	// DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2 = (DPI_AWARENESS_CONTEXT)-4
	if fnSetProcessDpiAwarenessContext.Find() == nil {
		r, _, _ := fnSetProcessDpiAwarenessContext.Call(^uintptr(3))
		if r != 0 {
			return
		}
	}
	if fnSetProcessDPIAware.Find() == nil {
		fnSetProcessDPIAware.Call()
	}
}

// attachWindowState binds a guiAppState pointer to an HWND via GWLP_USERDATA
// (foundation for future multi-window project editing).
func attachWindowState(hwnd syscall.Handle, st *guiAppState) {
	if fnSetWindowLongPtrW.Find() == nil && hwnd != 0 {
		fnSetWindowLongPtrW.Call(uintptr(hwnd), gGWLPUserData, uintptr(unsafe.Pointer(st)))
	}
}

// mostrarDiferenciasBinario compares the live MemoryImage against the original
// snapshot (applying g.diffOffset when comparing shifted dumps) and displays a structured Diff summary.
func (g *guiAppState) mostrarDiferenciasBinario() {
	g.seleccionarTab(4)
	if g.img == nil || len(g.imgOrig) == 0 {
		g.dash.infoTitulo = "Binary Diff — Original vs Modified"
		g.dash.infoLineas = []string{tr("st_open_bin_first", "Open a main binary (Ctrl+B) first.")}
		fnInvalidateRect.Call(uintptr(g.canvas), 0, 0)
		return
	}
	base := uint64(0)
	if len(g.img.Segmentos) > 0 {
		base = g.img.Segmentos[0].Inicio
	}
	diffs := 0
	var lines []string
	for _, s := range g.img.Segmentos {
		for i, cur := range s.Bytes {
			abs := s.Inicio + uint64(i)
			if abs < base {
				continue
			}
			rel := int(abs - base)
			orig, okO := g.origByteAt(rel)
			if !okO {
				continue
			}
			if cur != orig {
				diffs++
				if len(lines) < 22 {
					lines = append(lines, fmt.Sprintf("  0x%06X   |   Orig: 0x%02X (%3d)   ->   Mod: 0x%02X (%3d)   (Δ %+d)",
						abs, orig, orig, cur, cur, int(cur)-int(orig)))
				}
			}
		}
	}
	offNote := ""
	if g.diffOffset != 0 {
		offNote = fmt.Sprintf(" [Offset %+d]", g.diffOffset)
	}
	g.dash.infoTitulo = fmt.Sprintf("Binary Diff%s — %d byte(s)", offNote, diffs)
	if diffs == 0 {
		g.dash.infoLineas = []string{tr("st_no_diff", "No binary differences found")}
	} else {
		hdr := []string{
			fmt.Sprintf("Diffs: %d%s", diffs, offNote),
			"",
			"  Address    |   Original            ->   Modified",
		}
		g.dash.infoLineas = append(hdr, lines...)
		if diffs > 22 {
			g.dash.infoLineas = append(g.dash.infoLineas, fmt.Sprintf("  ... (+%d)", diffs-22))
		}
	}
	setCtrlText(g.edtDetalle, g.dash.infoTitulo+"\n"+fmt.Sprintf("diffs=%d", diffs))
	fnInvalidateRect.Call(uintptr(g.canvas), 0, 0)
	g.actualizarTituloYEstado(fmt.Sprintf(tr("st_diff_bytes", "Diff: %d byte(s) modificados respecto al original"), diffs))
}

// recalcularChecksumsEnMemoria recalculates any DIFF checksum blocks in memory
// using the stock-reference fast engine first (<5 ms), and offloading the full
// multi-family fallback scan to a background goroutine so the Win32 UI thread never freezes.
func (g *guiAppState) recalcularChecksumsEnMemoria() {
	if g.img == nil {
		g.actualizarTituloYEstado(tr("st_no_bin", "No hay binario cargado para guardar."))
		return
	}

	// Modo test sin ventana Win32: ejecución directa síncrona
	if g.hwnd == 0 {
		var fixed, perfiles int
		if len(g.imgOrig) > 0 && g.diffOffset == 0 {
			fixed, perfiles = binols.RecalcularDesdeOriginal(g.imgOrig, g.img)
		}
		if fixed == 0 {
			f2, p2 := binols.RecalcularTodasFamilias(g.img)
			fixed += f2
			if p2 > perfiles {
				perfiles = p2
			}
		}
		if fixed > 0 {
			g.dirty = true
		}
		g.actualizarTituloYEstado(fmt.Sprintf(tr("st_cs_fixed", "Checksums (%d perfiles ECU): %d bloque(s) corregidos en memoria"), perfiles, fixed))
		return
	}

	// 1. Atajo instantáneo (<5 ms) cuando tenemos imagen original de referencia alineada:
	if len(g.imgOrig) > 0 && g.diffOffset == 0 {
		curBytes := g.img.ABin()
		if bytes.Equal(curBytes, g.imgOrig) && g.dash.csDone && g.dash.csDiff == 0 {
			// 0 bytes cambiados respecto al stock y checksums ya verificados OK -> 0 ms, sin re-escanear 6 s
			g.actualizarTituloYEstado(fmt.Sprintf(tr("st_cs_fixed", "Checksums (%d perfiles ECU): %d bloque(s) corregidos en memoria"), binols.TotalPerfilesECU(), 0))
			if g.tabActiva != 6 {
				g.tabActiva = 6
				for i := 0; i < 8; i++ {
					fnInvalidateRect.Call(uintptr(g.tabBtns[i]), 0, 1)
				}
				fnInvalidateRect.Call(uintptr(g.canvas), 0, 0)
			}
			return
		}
		fixed, perfiles := binols.RecalcularDesdeOriginal(g.imgOrig, g.img)
		if fixed > 0 {
			g.dirty = true
			g.actualizarTituloYEstado(fmt.Sprintf(tr("st_cs_fixed", "Checksums (%d perfiles ECU): %d bloque(s) corregidos en memoria"), perfiles, fixed))
			g.seleccionarTab(6)
			return
		}
	}

	// 2. Fallback completo multi-familia en segundo plano (goroutine) -> cero bloqueo del hilo UI
	g.csMu.Lock()
	if g.csFixRunning || g.csRunning {
		g.csMu.Unlock()
		g.actualizarTituloYEstado(tr("st_cs_scanning_bg", "Scanning checksums in background..."))
		return
	}
	g.csFixRunning = true
	g.csMu.Unlock()

	segs := make([]binols.Segmento, len(g.img.Segmentos))
	origSegs := make([][]byte, len(g.img.Segmentos))
	for i, s := range g.img.Segmentos {
		cp := append([]byte(nil), s.Bytes...)
		origSegs[i] = append([]byte(nil), s.Bytes...)
		segs[i] = binols.Segmento{Inicio: s.Inicio, Bytes: cp}
	}
	imgSnap := &binols.MemoryImage{Segmentos: segs}
	hwnd := g.hwnd

	g.dash.csRunning = true
	g.tabActiva = 6
	for i := 0; i < 8; i++ {
		fnInvalidateRect.Call(uintptr(g.tabBtns[i]), 0, 1)
	}
	fnInvalidateRect.Call(uintptr(g.canvas), 0, 0)
	g.actualizarTituloYEstado(tr("st_cs_scanning_bg", "Scanning checksums in background..."))

	go func() {
		fixed, perfiles := binols.RecalcularTodasFamilias(imgSnap)
		var patches []editPatch
		if fixed > 0 {
			for si, s := range imgSnap.Segmentos {
				oldB := origSegs[si]
				newB := s.Bytes
				i := 0
				for i < len(newB) && i < len(oldB) {
					if newB[i] != oldB[i] {
						start := i
						for i < len(newB) && i < len(oldB) && newB[i] != oldB[i] {
							i++
						}
						patches = append(patches, editPatch{
							addr:    s.Inicio + uint64(start),
							antes:   append([]byte(nil), oldB[start:i]...),
							despues: append([]byte(nil), newB[start:i]...),
						})
					} else {
						i++
					}
				}
			}
		}
		g.csMu.Lock()
		g.csFixPatches = patches
		g.csFixFixed = fixed
		g.csFixProfiles = perfiles
		g.csFixRunning = false
		g.csMu.Unlock()
		fnPostMessageW.Call(uintptr(hwnd), gWMAppCSFixDone, 0, 0)
	}()
}

// recalcularChecksumsAntesDeGuardar recalcula en milisegundos (sin congelar el hilo Win32)
// los bloques de checksum afectados por ediciones comparando contra la imagen original.
func (g *guiAppState) recalcularChecksumsAntesDeGuardar() int {
	if g.img == nil {
		return 0
	}
	if len(g.imgOrig) > 0 && g.diffOffset == 0 {
		fixed, _ := binols.RecalcularDesdeOriginal(g.imgOrig, g.img)
		return fixed
	}
	fixed, _ := binols.RecalcularTodasFamilias(g.img)
	return fixed
}
func ptrFromLParam(lp uintptr) unsafe.Pointer {
	return *(*unsafe.Pointer)(unsafe.Pointer(&lp))
}

func (g *guiAppState) registrarEdicion(addr uint64, antes, despues []byte, desc string) {
	if g.viewOrigPreview {
		g.viewOrigPreview = false
		g.sincronizarBarraContextoInline()
	}
	if len(antes) == 0 || len(despues) == 0 {
		return
	}
	base := []editPatch{{
		addr:    addr,
		antes:   append([]byte(nil), antes...),
		despues: append([]byte(nil), despues...),
	}}
	if g.parallelSyncEnabled && !g.parallelPropagating && len(g.parallelLinkedAddrs) > 0 {
		expanded := g.propagarPatchesAMapasParalelos(base)
		if len(expanded) > 1 {
			g.undoStack = append(g.undoStack, editOp{
				patches: expanded,
				desc:    desc + " [Sync]",
			})
			if len(g.undoStack) > maxUndoHistory {
				g.undoStack = g.undoStack[len(g.undoStack)-maxUndoHistory:]
			}
			g.redoStack = nil
			if g.diffPanelVisible {
				g.recalcularListaDiferencias()
			}
			g.notificarVistasFlotantes()
			return
		}
	}
	g.undoStack = append(g.undoStack, editOp{
		addr:    addr,
		antes:   append([]byte(nil), antes...),
		despues: append([]byte(nil), despues...),
		desc:    desc,
	})
	if len(g.undoStack) > maxUndoHistory {
		g.undoStack = g.undoStack[len(g.undoStack)-maxUndoHistory:]
	}
	g.redoStack = nil
	if g.diffPanelVisible {
		g.recalcularListaDiferencias()
	}
	g.notificarVistasFlotantes()
	g.programarAutosave()
}

func (g *guiAppState) registrarEdicionPatches(patches []editPatch, desc string) {
	if len(patches) == 0 {
		return
	}
	if g.viewOrigPreview {
		g.viewOrigPreview = false
		g.sincronizarBarraContextoInline()
	}
	if len(patches) == 1 {
		g.registrarEdicion(patches[0].addr, patches[0].antes, patches[0].despues, desc)
		return
	}
	cp := make([]editPatch, len(patches))
	for i, p := range patches {
		cp[i] = editPatch{
			addr:    p.addr,
			antes:   append([]byte(nil), p.antes...),
			despues: append([]byte(nil), p.despues...),
		}
	}
	if g.parallelSyncEnabled && !g.parallelPropagating && len(g.parallelLinkedAddrs) > 0 {
		expanded := g.propagarPatchesAMapasParalelos(cp)
		if len(expanded) > len(cp) {
			cp = expanded
			desc += " [Sync]"
		}
	}
	g.undoStack = append(g.undoStack, editOp{
		patches: cp,
		desc:    desc,
	})
	if len(g.undoStack) > maxUndoHistory {
		g.undoStack = g.undoStack[len(g.undoStack)-maxUndoHistory:]
	}
	g.redoStack = nil
	if g.diffPanelVisible {
		g.recalcularListaDiferencias()
	}
	g.notificarVistasFlotantes()
	g.programarAutosave()
}

func (g *guiAppState) deshacer() {
	if g.img == nil || len(g.undoStack) == 0 {
		g.actualizarTituloYEstado(tr("st_nothing_undo", "Nada que deshacer"))
		return
	}
	op := g.undoStack[len(g.undoStack)-1]
	g.undoStack = g.undoStack[:len(g.undoStack)-1]
	if len(op.patches) > 0 {
		for i := len(op.patches) - 1; i >= 0; i-- {
			if err := g.img.Write(op.patches[i].addr, op.patches[i].antes); err != nil {
				g.actualizarTituloYEstado(fmt.Sprintf("Error al deshacer: %v", err))
				return
			}
		}
	} else if err := g.img.Write(op.addr, op.antes); err != nil {
		g.actualizarTituloYEstado(fmt.Sprintf("Error al deshacer: %v", err))
		return
	}
	g.redoStack = append(g.redoStack, op)
	g.dirty = len(g.undoStack) > 0
	if g.diffPanelVisible {
		g.recalcularListaDiferencias()
	}
	g.sincronizarValorCeldaSeleccionada()
	if g.tabActiva <= 3 {
		fnInvalidateRect.Call(uintptr(g.canvas), 0, 0)
	} else {
		g.mostrarSeleccion()
	}
	g.notificarVistasFlotantes()
	g.actualizarTituloYEstado(fmt.Sprintf(tr("st_undo", "Deshacer: %s (%d en historial)"), op.desc, len(g.undoStack)))
	g.programarAutosave()
}

func (g *guiAppState) rehacer() {
	if g.img == nil || len(g.redoStack) == 0 {
		g.actualizarTituloYEstado(tr("st_nothing_redo", "Nada que rehacer"))
		return
	}
	op := g.redoStack[len(g.redoStack)-1]
	g.redoStack = g.redoStack[:len(g.redoStack)-1]
	if len(op.patches) > 0 {
		for _, p := range op.patches {
			if err := g.img.Write(p.addr, p.despues); err != nil {
				g.actualizarTituloYEstado(fmt.Sprintf("Error al rehacer: %v", err))
				return
			}
		}
	} else if err := g.img.Write(op.addr, op.despues); err != nil {
		g.actualizarTituloYEstado(fmt.Sprintf("Error al rehacer: %v", err))
		return
	}
	g.undoStack = append(g.undoStack, op)
	g.dirty = true
	if g.diffPanelVisible {
		g.recalcularListaDiferencias()
	}
	g.sincronizarValorCeldaSeleccionada()
	if g.tabActiva <= 3 {
		fnInvalidateRect.Call(uintptr(g.canvas), 0, 0)
	} else {
		g.mostrarSeleccion()
	}
	g.notificarVistasFlotantes()
	g.actualizarTituloYEstado(fmt.Sprintf(tr("st_redo", "Rehacer: %s (%d en historial)"), op.desc, len(g.undoStack)))
	g.programarAutosave()
}
