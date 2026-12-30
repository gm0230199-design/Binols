//go:build windows

// WinOLS-grade tuning usability, clipboard, keyboard/mouse shortcuts, right-click
// dark context menu, and built-in ECU/Checksum plugin catalog viewer for Binols 7.2.2.
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package main

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"syscall"
	"unsafe"

	"binols"
)

var (
	fnOpenClipboard    = u32.NewProc("OpenClipboard")
	fnCloseClipboard   = u32.NewProc("CloseClipboard")
	fnEmptyClipboard   = u32.NewProc("EmptyClipboard")
	fnSetClipboardData = u32.NewProc("SetClipboardData")
	fnGetClipboardData = u32.NewProc("GetClipboardData")
	fnClientToScreen   = u32.NewProc("ClientToScreen")
	fnGlobalAlloc      = k32.NewProc("GlobalAlloc")
	fnGlobalLock       = k32.NewProc("GlobalLock")
	fnGlobalUnlock     = k32.NewProc("GlobalUnlock")
	fnRtlMoveMemory    = k32.NewProc("RtlMoveMemory")
	fnLstrlenW         = k32.NewProc("lstrlenW")
)

const (
	gCFUnicodeText = 13
	gGMEMMoveable  = 0x0002

	idMenuCopiar      = 1120
	idMenuPegar       = 1121
	idMenuCopiarDir   = 1122
	idMenuSelTodo     = 1123
	idMenuDeltaMas    = 1124
	idMenuDeltaMenos  = 1125
	idMenuSnapMap     = 1126
	idMenuInfoPlugins = 1211
)

func clipboardSetText(hwnd syscall.Handle, text string) bool {
	u16, err := syscall.UTF16FromString(text)
	if err != nil || len(u16) == 0 {
		return false
	}
	r, _, _ := fnOpenClipboard.Call(uintptr(hwnd))
	if r == 0 {
		return false
	}
	defer fnCloseClipboard.Call()
	fnEmptyClipboard.Call()

	bytesNeeded := uintptr(len(u16) * 2)
	hMem, _, _ := fnGlobalAlloc.Call(gGMEMMoveable, bytesNeeded)
	if hMem == 0 {
		return false
	}
	ptr, _, _ := fnGlobalLock.Call(hMem)
	if ptr == 0 {
		return false
	}
	fnRtlMoveMemory.Call(ptr, uintptr(unsafe.Pointer(&u16[0])), bytesNeeded)
	fnGlobalUnlock.Call(hMem)
	res, _, _ := fnSetClipboardData.Call(gCFUnicodeText, hMem)
	return res != 0
}

func clipboardGetText(hwnd syscall.Handle) (string, bool) {
	r, _, _ := fnOpenClipboard.Call(uintptr(hwnd))
	if r == 0 {
		return "", false
	}
	defer fnCloseClipboard.Call()
	hMem, _, _ := fnGetClipboardData.Call(gCFUnicodeText)
	if hMem == 0 {
		return "", false
	}
	ptr, _, _ := fnGlobalLock.Call(hMem)
	if ptr == 0 {
		return "", false
	}
	defer fnGlobalUnlock.Call(hMem)
	n, _, _ := fnLstrlenW.Call(ptr)
	if n == 0 {
		return "", true
	}
	if n > 1<<20 {
		n = 1 << 20
	}
	buf := make([]uint16, n)
	fnRtlMoveMemory.Call(uintptr(unsafe.Pointer(&buf[0])), ptr, n*2)
	return syscall.UTF16ToString(buf), true
}

// copiarSeleccionGUI copia la selección actual (matriz 2D/3D o bytes hex en Hexdump/2D Bin) al portapapeles.
func (g *guiAppState) copiarSeleccionGUI() {
	if g.img == nil {
		g.actualizarTituloYEstado(tr("st_open_bin_first", "Abre un binario primero (Ctrl+B)."))
		return
	}
	// Hexdump: copiar bloque 2D (filas×columnas) o rango lineal de bytes hex
	if g.tabActiva == 3 {
		addrs, step, ok := g.hexSelectedAddrs()
		if !ok || len(addrs) == 0 {
			return
		}
		rCnt, cCnt := g.hexSelBlockDims()
		if !g.hexSelLinear && rCnt > 1 && cCnt >= 1 && len(addrs) == rCnt*cCnt {
			var lines []string
			for r := 0; r < rCnt; r++ {
				rowToks := make([]string, 0, cCnt)
				for c := 0; c < cCnt; c++ {
					if v, okV := g.hexReadCell(addrs[r*cCnt+c], step); okV {
						rowToks = append(rowToks, g.hexFormatValue(v, step))
					}
				}
				lines = append(lines, strings.Join(rowToks, "\t"))
			}
			if clipboardSetText(g.hwnd, strings.Join(lines, "\r\n")) {
				g.actualizarTituloYEstado(fmt.Sprintf("Hexdump %dx%d (%d): Ctrl+C", rCnt, cCnt, len(addrs)))
			}
			return
		}
		lo, hi := g.hexSelStart, g.hexSelEnd
		if hi < lo {
			lo, hi = hi, lo
		}
		cnt := int(hi-lo) + step
		if cnt > 4096 {
			cnt = 4096
		}
		raw, err := g.img.Read(lo, cnt)
		if err != nil || len(raw) == 0 {
			return
		}
		parts := make([]string, len(raw))
		for i, b := range raw {
			parts[i] = fmt.Sprintf("%02X", b)
		}
		if clipboardSetText(g.hwnd, strings.Join(parts, " ")) {
			g.actualizarTituloYEstado(fmt.Sprintf("Hexdump 0x%06X..0x%06X (%d B): Ctrl+C", lo, lo+uint64(len(raw)-1), len(raw)))
		}
		return
	}
	// 2D Bin: copiar bytes de la selección amarilla o muestra inspeccionada
	if g.tabActiva == 1 && (g.viewBin2D || g.ecu == nil || g.selCharIdx < 0) {
		step := uint64(g.bin2DStep())
		var lo, hi uint64
		if g.bin2DSelValid {
			lo, hi = g.bin2DSelStart, g.bin2DSelEnd
			if hi < lo {
				lo, hi = hi, lo
			}
		} else if g.bin2DInspectValid {
			lo, hi = g.bin2DInspectAddr, g.bin2DInspectAddr
		} else {
			baseImg := uint64(0)
			if len(g.img.Segmentos) > 0 {
				baseImg = g.img.Segmentos[0].Inicio
			}
			lo = baseImg + g.bin2DOff
			hi = lo
		}
		cnt := int(hi-lo+step)
		if cnt > 4096 {
			cnt = 4096
		}
		raw, err := g.img.Read(lo, cnt)
		if err != nil || len(raw) == 0 {
			return
		}
		parts := make([]string, len(raw))
		for i, b := range raw {
			parts[i] = fmt.Sprintf("%02X", b)
		}
		if clipboardSetText(g.hwnd, strings.Join(parts, " ")) {
			g.actualizarTituloYEstado(fmt.Sprintf("Copiados %d byte(s) desde 2D Bin (0x%06X)", len(raw), lo))
		}
		return
	}
	// Tabla 2D / Gráfica 2D / Vista 3D: copiar matriz tabulada (compatible Excel / WinOLS)
	_, c, ok := g.offsetCeldaSeleccionada()
	if !ok {
		g.actualizarTituloYEstado(tr("st_sel_cell_copy", "Selecciona una celda o bloque de mapa para copiar."))
		return
	}
	r0, c0, r1, c1 := g.rango2DSeleccionado()
	sz := c.Format.Tamano()
	var lines []string
	total := 0
	for r := r0; r <= r1; r++ {
		var rowVals []string
		for col := c0; col <= c1; col++ {
			addr, _, okA := g.offsetCeldaEn(r, col)
			if !okA {
				continue
			}
			if v, err := binols.LeerValor(g.img, addr, c.Format, c.ByteOrder, sz); err == nil {
				rowVals = append(rowVals, v.String())
				total++
			}
		}
		if len(rowVals) > 0 {
			lines = append(lines, strings.Join(rowVals, "\t"))
		}
	}
	if total == 0 {
		return
	}
	if clipboardSetText(g.hwnd, strings.Join(lines, "\r\n")) {
		g.actualizarTituloYEstado(fmt.Sprintf("Copiadas %d celda(s) de %s [%d,%d..%d,%d]", total, c.Nombre, r0, c0, r1, c1))
	}
}

// pegarDesdePortapapelesGUI pega una matriz numérica (2D/3D) o bytes hex (Hexdump) con soporte Undo.
func (g *guiAppState) pegarDesdePortapapelesGUI() {
	if g.img == nil {
		g.actualizarTituloYEstado(tr("st_open_bin_first", "Abre un binario primero (Ctrl+B)."))
		return
	}
	txt, ok := clipboardGetText(g.hwnd)
	if !ok || strings.TrimSpace(txt) == "" {
		g.actualizarTituloYEstado(tr("st_clip_empty", "Portapapeles vacío o sin texto numérico/hex."))
		return
	}
	// Hexdump: pegar bloque 2D (filas×columnas) o secuencia de bytes hex en la selección activa
	if g.tabActiva == 3 {
		if !g.hexEnsureSelection() {
			return
		}
		normTxt := strings.ReplaceAll(strings.TrimSpace(txt), "\r\n", "\n")
		if strings.Contains(normTxt, "\n") {
			rawLines := strings.Split(normTxt, "\n")
			r0, c0, _, _, rowBytes, st, okB := g.hexSelBlockCoords()
			if okB {
				origin := g.hexOriginAddr() + uint64(g.hexPhaseOff)
				var patches []editPatch
				for dr, ln := range rawLines {
					ln = strings.TrimSpace(ln)
					if ln == "" {
						continue
					}
					toks := strings.Fields(strings.ReplaceAll(strings.ReplaceAll(ln, ",", " "), ";", " "))
					for dc, tk := range toks {
						v, err := g.hexParseSingleToken(tk, st)
						if err != nil {
							continue
						}
						addr := origin + (r0+uint64(dr))*rowBytes + (c0+uint64(dc))*uint64(st)
						if !g.hexAddrReadable(addr, st) {
							continue
						}
						antes, errR := g.img.Read(addr, st)
						if errR != nil || len(antes) < st {
							continue
						}
						desp := g.hexEncodeCell(v, st)
						if errW := g.img.Write(addr, desp); errW == nil {
							patches = append(patches, editPatch{addr: addr, antes: append([]byte(nil), antes...), despues: desp})
						}
					}
				}
				if len(patches) > 0 {
					g.registrarEdicionPatches(patches, fmt.Sprintf("Paste Hex 2D (%d)", len(patches)))
					g.dirty = true
					g.sincronizarValorCeldaSeleccionada()
					fnInvalidateRect.Call(uintptr(g.canvas), 0, 0)
					g.actualizarTituloYEstado(fmt.Sprintf("Hexdump Ctrl+V: %d cell(s)", len(patches)))
					return
				}
			}
		}
		start := g.hexSelStart
		if g.hexSelEnd < start {
			start = g.hexSelEnd
		}
		toks := strings.Fields(strings.ReplaceAll(strings.ReplaceAll(txt, ",", " "), ";", " "))
		var bs []byte
		for _, tk := range toks {
			tk = strings.TrimPrefix(strings.TrimPrefix(tk, "0x"), "0X")
			if len(tk) > 2 && len(tk)%2 == 0 {
				for i := 0; i < len(tk); i += 2 {
					v, err := strconv.ParseUint(tk[i:i+2], 16, 8)
					if err != nil {
						g.actualizarTituloYEstado(fmt.Sprintf("Hexdump Ctrl+V invalid hex: '%s'", tk))
						return
					}
					bs = append(bs, byte(v))
				}
			} else {
				v, err := strconv.ParseUint(tk, 16, 8)
				if err != nil {
					g.actualizarTituloYEstado(fmt.Sprintf("Hexdump Ctrl+V invalid hex: '%s'", tk))
					return
				}
				bs = append(bs, byte(v))
			}
		}
		if len(bs) == 0 {
			return
		}
		antes, err := g.img.Read(start, len(bs))
		if err != nil || len(antes) == 0 {
			g.actualizarTituloYEstado(tr("st_paste_oob", "Dirección fuera de rango para pegar en Hexdump."))
			return
		}
		if len(bs) > len(antes) {
			bs = bs[:len(antes)]
		}
		if err := g.img.Write(start, bs); err != nil {
			g.actualizarTituloYEstado(fmt.Sprintf("Hexdump Ctrl+V error: %v", err))
			return
		}
		g.registrarEdicionPatches([]editPatch{{addr: start, antes: antes, despues: append([]byte(nil), bs...)}},
			fmt.Sprintf("Paste Hex 0x%06X (%d B)", start, len(bs)))
		g.dirty = true
		g.hexSelStart = start
		g.hexSelEnd = start + uint64(len(bs)-1)
		g.sincronizarValorCeldaSeleccionada()
		fnInvalidateRect.Call(uintptr(g.canvas), 0, 0)
		g.actualizarTituloYEstado(fmt.Sprintf("Hexdump Ctrl+V: %d B @ 0x%06X", len(bs), start))
		return
	}

	// Tabla 2D / Gráfica 2D / Vista 3D: pegar matriz tabulada o valor único
	_, c, okCell := g.offsetCeldaSeleccionada()
	if !okCell {
		g.actualizarTituloYEstado(tr("st_sel_cell_paste", "Selecciona una celda de mapa para pegar."))
		return
	}
	rawLines := strings.Split(strings.ReplaceAll(strings.TrimSpace(txt), "\r\n", "\n"), "\n")
	var mat [][]int64
	for _, ln := range rawLines {
		ln = strings.TrimSpace(ln)
		if ln == "" {
			continue
		}
		fields := strings.Fields(strings.ReplaceAll(ln, ";", " "))
		var row []int64
		for _, f := range fields {
			if iv, err := strconv.ParseInt(f, 0, 64); err == nil {
				row = append(row, iv)
			} else if fv, errF := strconv.ParseFloat(strings.ReplaceAll(f, ",", "."), 64); errF == nil {
				row = append(row, int64(math.Round(fv)))
			} else {
				g.actualizarTituloYEstado(fmt.Sprintf("Valor no numérico en portapapeles: '%s'", f))
				return
			}
		}
		if len(row) > 0 {
			mat = append(mat, row)
		}
	}
	if len(mat) == 0 {
		return
	}
	r0, c0, r1, c1 := g.rango2DSeleccionado()
	sz := c.Format.Tamano()
	var patches []editPatch
	if len(mat) == 1 && len(mat[0]) == 1 {
		// Un solo valor -> rellenar todo el bloque seleccionado
		val := mat[0][0]
		for r := r0; r <= r1; r++ {
			for col := c0; col <= c1; col++ {
				addr, _, okA := g.offsetCeldaEn(r, col)
				if !okA {
					continue
				}
				antes, _ := g.img.Read(addr, sz)
				if err := binols.EscribirValor(g.img, addr, c.Format, c.ByteOrder, val); err == nil {
					despues, _ := g.img.Read(addr, sz)
					patches = append(patches, editPatch{addr: addr, antes: antes, despues: despues})
				}
			}
		}
	} else {
		// Matriz MxN -> pegar desde (r0, c0)
		for dr, row := range mat {
			for dc, val := range row {
				addr, _, okA := g.offsetCeldaEn(r0+dr, c0+dc)
				if !okA {
					continue
				}
				antes, _ := g.img.Read(addr, sz)
				if err := binols.EscribirValor(g.img, addr, c.Format, c.ByteOrder, val); err == nil {
					despues, _ := g.img.Read(addr, sz)
					patches = append(patches, editPatch{addr: addr, antes: antes, despues: despues})
				}
			}
		}
	}
	if len(patches) == 0 {
		return
	}
	g.registrarEdicionPatches(patches, fmt.Sprintf("Pegar %s (%d celdas)", c.Nombre, len(patches)))
	g.dirty = true
	g.sincronizarValorCeldaSeleccionada()
	fnInvalidateRect.Call(uintptr(g.canvas), 0, 0)
	g.actualizarTituloYEstado(fmt.Sprintf("Pegadas %d celda(s) en %s desde [%d,%d]", len(patches), c.Nombre, r0, c0))
}

// copiarDireccionActualGUI copia la dirección hexadecimal exacta del punto o celda activa al portapapeles.
func (g *guiAppState) copiarDireccionActualGUI() {
	if g.img == nil {
		return
	}
	var addr uint64
	var ok bool
	if g.tabActiva == 3 && g.hexSelValid {
		addr, ok = g.hexSelStart, true
	} else if g.tabActiva == 1 && (g.viewBin2D || g.ecu == nil || g.selCharIdx < 0) {
		if g.bin2DInspectValid {
			addr, ok = g.bin2DInspectAddr, true
		} else if g.bin2DSelValid {
			addr, ok = g.bin2DSelStart, true
		} else {
			baseImg := uint64(0)
			if len(g.img.Segmentos) > 0 {
				baseImg = g.img.Segmentos[0].Inicio
			}
			addr, ok = baseImg+g.bin2DOff, true
		}
	} else {
		a, _, okC := g.offsetCeldaSeleccionada()
		addr, ok = a, okC
	}
	if !ok {
		return
	}
	txt := g.formatDispAddr(addr)
	if clipboardSetText(g.hwnd, txt) {
		g.lastClipboard = txt
		g.actualizarTituloYEstado(fmt.Sprintf(tr("st_addr_copied", "Address copied: %s"), txt))
	}
}

// seleccionarTodoMapaGUI selecciona todas las celdas del mapa activo (Ctrl+A).
func (g *guiAppState) seleccionarTodoMapaGUI() {
	if g.ecu == nil || g.img == nil || g.selCharIdx < 0 || g.selCharIdx >= len(g.ecu.Caracteristicas) {
		return
	}
	d := g.cargarDatosMapaActual()
	if !d.valido || d.filas <= 0 || d.cols <= 0 {
		return
	}
	g.selRowStart, g.selColStart = 0, 0
	g.selRow, g.selCol = d.filas-1, d.cols-1
	g.sincronizarValorCeldaSeleccionada()
	fnInvalidateRect.Call(uintptr(g.canvas), 0, 0)
	g.actualizarTituloYEstado(fmt.Sprintf("Mapa completo seleccionado: %s (%dx%d = %d celdas)", d.nombre, d.filas, d.cols, d.filas*d.cols))
}

// aplicarDeltaEntero suma/resta un incremento entero exacto a las celdas seleccionadas (atajos +/- y Ctrl+ +/-).
func (g *guiAppState) aplicarDeltaEntero(delta int64) {
	if g.img == nil || delta == 0 {
		return
	}
	if g.tabActiva == 3 {
		g.hexAplicarDelta(delta)
		return
	}

	_, c, ok := g.offsetCeldaSeleccionada()
	if !ok {
		return
	}
	selCells := g.celdasSeleccionadas2D()
	sz := c.Format.Tamano()
	var patches []editPatch
	for _, rc := range selCells {
		r, col := rc[0], rc[1]
		addr, _, okA := g.offsetCeldaEn(r, col)
		if !okA {
			continue
		}
		v, err := binols.LeerValor(g.img, addr, c.Format, c.ByteOrder, sz)
		if err != nil {
			continue
		}
		var nuevo int64
		if v.Kind == binols.ValorReal {
			nuevo = int64(math.Round(v.Real)) + delta
		} else {
			nuevo = v.Entero + delta
		}
		antes, _ := g.img.Read(addr, sz)
		if err := binols.EscribirValor(g.img, addr, c.Format, c.ByteOrder, nuevo); err == nil {
			despues, _ := g.img.Read(addr, sz)
			patches = append(patches, editPatch{addr: addr, antes: antes, despues: despues})
		}
	}
	if len(patches) == 0 {
		return
	}
	g.lastEditOp = lastEditAction{Kind: "delta", Delta: delta}
	g.registrarEdicionPatches(patches, fmt.Sprintf("%s %+d (%d celdas)", c.Nombre, delta, len(patches)))
	g.dirty = true
	g.sincronizarValorCeldaSeleccionada()
	fnInvalidateRect.Call(uintptr(g.canvas), 0, 0)
	g.actualizarTituloYEstado(fmt.Sprintf("%s: ajuste %+d aplicado a %d celda(s)", c.Nombre, delta, len(patches)))
}

// mostrarInfoPluginsGUI muestra el catálogo completo de plugins/perfiles de checksum ECU embebidos en el dashboard visual.
func (g *guiAppState) mostrarInfoPluginsGUI() {
	g.seleccionarTab(4)
	g.dash.infoKind = "plugins"
	perfiles := binols.CatalogoPerfiles
	lines := []string{
		fmt.Sprintf(tr("plug_sub1_fmt", "Perfiles/Plugins de Checksum embebidos: %d catálogo base (%d perfiles ECU totales)"), len(perfiles), binols.TotalPerfilesECU()),
		tr("plug_sub2", "Soporta además plugins JSON externos desde ECU -> Evaluar plugin Checksum (.json)..."),
		"",
		tr("plug_hdr_cols", "  ID                         | Familia            | Descripción"),
	}
	for _, p := range perfiles {
		lines = append(lines, fmt.Sprintf("  %-26s | %-18s | %s", p.ID, p.Familia, p.Nombre))
	}
	g.dash.infoTitulo = fmt.Sprintf(tr("plug_title_fmt", "Plugins ECU / Checksum — %d perfiles integrados"), binols.TotalPerfilesECU())
	g.dash.infoLineas = lines
	fnInvalidateRect.Call(uintptr(g.canvas), 0, 0)
	g.actualizarTituloYEstado(fmt.Sprintf(tr("plug_status_fmt", "Catálogo de plugins ECU/Checksum: %d perfiles integrados"), binols.TotalPerfilesECU()))
}

// construirMenuContextualCanvas arma los ítems del menú contextual oscuro según la pestaña activa.
func (g *guiAppState) construirMenuContextualCanvas() []darkMenuItem {
	if g.img == nil {
		return nil
	}
	var items []darkMenuItem
	add := func(id uintptr, lbl, sc string) {
		items = append(items, darkMenuItem{id: id, label: lbl, shortcut: sc})
	}
	sep := func() {
		items = append(items, darkMenuItem{isSep: true})
	}

	isBin2D := g.tabActiva == 1 && (g.viewBin2D || g.ecu == nil || g.selCharIdx < 0)
	if isBin2D {
		add(idMenuSnapMap, tr("ctx_snap_map", "Ajustar a bordes de mapa"), "E")
		add(idMenuMapProp, tr("map_props", "Propiedades del mapa..."), "K")
		add(idMenuDetectarMapas, tr("detect_maps", "Detectar mapas potenciales (Bosch/Estadístico)"), "")
		sep()
		add(idMenuCopiar, tr("m_copy", "Copiar"), "Ctrl+C")
		add(idMenuCopiarDir, tr("m_copy_addr", "Copiar dirección"), "")
		sep()
		add(idMenuPrev3D, "Prev 3D", "")
		add(idMenuZoomYMas, "Zoom Y +100%", "")
		add(idMenuZoomYMenos, "Zoom Y -100%", "")
		add(idMenuPrevDiff, tr("prev_diff", "Previous Diff"), "F7")
		add(idMenuNextDiff, tr("next_diff", "Next Diff"), "F8")
		add(idMenuProcessor, tr("proc_menu", "Processor / Display Offset (A9)..."), "")
		add(idMenuVerDiff, tr("ver_diff", "Ver diferencias (Original vs Modificado)"), "Ctrl+D")
	} else if g.tabActiva == 3 {
		if g.hexContextMapIdx >= 0 && g.ecu != nil && g.hexContextMapIdx < len(g.ecu.Caracteristicas) {
			add(idMenuHexOpenMap2D, tr("ctx_hex_open_2d", "Open map in 2D Table"), "")
			add(idMenuHexOpenMapPin, tr("ctx_hex_open_pin", "Open map in floating window (Pin)"), "")
			sep()
		}
		add(idMenuCopiar, tr("m_copy", "Copiar"), "Ctrl+C")
		add(idMenuPegar, tr("m_paste", "Pegar"), "Ctrl+V")
		add(idMenuCopiarDir, tr("m_copy_addr", "Copiar dirección"), "")
		add(idMenuGotoAddr, tr("m_goto_addr", "Ir a dirección..."), "Ctrl+G")
		add(idMenuBookmarks, tr("m_bookmarks", "Marcadores / Comentarios..."), "Ctrl+F5")
		sep()
		if g.hexSelLinear {
			add(idMenuHexToggleSelMode, tr("ctx_hex_sel_block", "Selection mode: Block (rows×cols)"), "")
		} else {
			add(idMenuHexToggleSelMode, tr("ctx_hex_sel_linear", "Selection mode: Linear (stream)"), "")
		}
		add(idMenuHexRelOrig, tr("m_hex_rel_orig", "Hexdump: Origen relativo"), "Ctrl+J")
		add(idMenuHexJumpPtr, tr("m_hex_jump_ptr", "Hexdump: Saltar puntero"), "J")
		add(idMenuHexCellBars, tr("m_hex_bars", "Hexdump: Bargraph por celda"), "B")
		add(idMenuHexLegend, tr("m_hex_legend", "Hexdump: Leyenda minimapa (8 cat.)"), "L")
		sep()
		add(idMenuDeltaMas, tr("m_inc1", "Incrementar (+1)"), "+")
		add(idMenuDeltaMenos, tr("m_dec1", "Decrementar (-1)"), "-")
		add(idMenuMasPct, "+1%", "Shift++")
		add(idMenuMenosPct, "-1%", "Shift+-")
		add(idMenuCustomPct, tr("m_custom_pct", "Cambio porcentual personalizado..."), "%")
		add(idMenuRestaurar, tr("restore_orig", "Restaurar original (Orig)"), "Del")
		sep()
		add(idMenuMapProp, tr("map_props", "Propiedades del mapa..."), "K")
		add(idMenuDetectarMapas, tr("detect_maps", "Detectar mapas potenciales (Bosch/Estadístico)"), "")
	} else if g.tabActiva == 0 || g.tabActiva == 1 || g.tabActiva == 2 {
		add(idMenuCopiar, tr("m_copy", "Copiar"), "Ctrl+C")
		add(idMenuPegar, tr("m_paste", "Pegar"), "Ctrl+V")
		add(idMenuSelTodo, tr("m_sel_all", "Seleccionar todo"), "Ctrl+A")
		add(idMenuCopiarDir, tr("m_copy_addr", "Copiar dirección"), "")
		add(idMenuGotoAddr, tr("m_goto_addr", "Ir a dirección..."), "Ctrl+G")
		add(idMenuBookmarks, tr("m_bookmarks", "Marcadores / Comentarios..."), "Ctrl+F5")
		sep()
		add(idMenuDeltaMas, tr("m_inc1", "Incrementar (+1)"), "+")
		add(idMenuDeltaMenos, tr("m_dec1", "Decrementar (-1)"), "-")
		add(idMenuMasPct, "+1%", "Shift++")
		add(idMenuMenosPct, "-1%", "Shift+-")
		add(idMenuCustomPct, tr("m_custom_pct", "Cambio porcentual personalizado..."), "%")
		add(idMenuSmooth, tr("m_smooth", "Suavizar (Gaussiano)"), "S")
		add(idMenuInterpolate, tr("m_interp", "Interpolar (2D/1D)"), "I")
		add(idMenuRoundLimit, tr("m_round_limit", "Redondear / Limitar valores..."), "Ctrl+Alt+R")
		add(idMenuRamp, tr("m_ramp", "Rampa progresiva (a..b)..."), "")
		add(idMenuRepeatLast, tr("m_repeat_last", "Repetir última edición (Otra vez)"), "F9")
		add(idMenuToggleOrigView, tr("m_toggle_orig_view", "Vista Original (sin sobrescribir)"), "O")
		add(idMenuSwapAxes, tr("m_swap_axes", "Intercambiar ejes X↔Y (Axis Swap)"), "Ctrl+T")
		add(idMenuRestaurar, tr("restore_orig", "Restaurar original (Orig)"), "F11")
		add(idMenuRevertMap, tr("revert_map_orig", "Revertir mapa completo (Orig)"), "Ctrl+Shift+R")
		sep()
		add(idMenuDiffPanel, tr("m_diff_panel", "Panel de Diferencias (en vivo)"), "U")
		add(idMenuTriView, tr("m_triview", "Tri-View (Tabla + 3D/2D + Hex)"), "Ctrl+3")
		add(idMenuMapProp, tr("map_props", "Propiedades del mapa..."), "F2 / K")
		add(idMenuParallelMaps, tr("m_parallel_maps", "Mapas paralelos (gemelos)..."), "Ctrl+Alt+P")
		add(idMenuCopyProps, tr("m_copy_props", "Copiar propiedades selectivo..."), "Ctrl+Alt+C")
		add(idMenuMarkMap, tr("mark_map", "Marcar / Desmarcar mapa candidato"), "M")
		add(idMenuDetectarMapas, tr("detect_maps", "Detectar mapas potenciales (Bosch/Estadístico)"), "")
		if g.tabActiva == 1 {
			add(idMenuBin2D, tr("ctx_switch_bin2d", "Cambiar a 2D Bin (onda completa)"), "")
		}
	}
	return items
}

// mostrarMenuContextualCanvas abre un menú contextual oscuro nativo al hacer clic derecho sobre el lienzo.
func (g *guiAppState) mostrarMenuContextualCanvas(canvasHwnd syscall.Handle, clientX, clientY int32) {
	items := g.construirMenuContextualCanvas()
	if len(items) == 0 {
		return
	}
	pt := gPoint{X: clientX, Y: clientY}
	fnClientToScreen.Call(uintptr(canvasHwnd), uintptr(unsafe.Pointer(&pt)))
	g.mostrarPopupOscuroEnXY(pt.X, pt.Y, items)
}
