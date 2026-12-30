//go:build windows

// Interactive Hexdump selection, horizontal range sweep, and direct editing
// (individual cell and multi-cell range) for Binols 7.2.2 native Win32 GUI.
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package main

import (
	"encoding/binary"
	"fmt"
	"math"
	"strconv"
	"strings"
)

const (
	gVKShift  = 0x10
	gEMSetSel = 0x00B1

	idMenuHexRelOrig       = 1148
	idMenuHexJumpPtr       = 1149
	idMenuHexJumpBack      = 1150
	idMenuHexCellBars      = 1151
	idMenuHexLegend        = 1152
	idMenuHexToggleSelMode = 1153
	idMenuHexOpenMap2D     = 1154
	idMenuHexOpenMapPin    = 1155

	hexLayoutTopY   int32 = 38
	hexLayoutRowH   int32 = 22
	hexLayoutStartX int32 = 96
)

func (g *guiAppState) hexStep() int {
	if g.viewFloat {
		return 4
	}
	step := g.viewBits / 8
	if step != 1 && step != 2 && step != 4 {
		return 1
	}
	return step
}

// hexColsPerRow devuelve el número de celdas/columnas por fila en Hexdump.
// Si hexCols == 0 usa el estándar clásico de 16 bytes por fila (16/step).
func (g *guiAppState) hexColsPerRow(step int) int {
	if step <= 0 {
		step = 1
	}
	if g.hexCols > 0 {
		c := g.hexCols
		if c < 1 {
			c = 1
		}
		if c > 32 {
			c = 32
		}
		return c
	}
	c := 16 / step
	if c < 1 {
		c = 1
	}
	return c
}

// hexRowBytes devuelve el ancho real de una fila en bytes (cols * step).
func (g *guiAppState) hexRowBytes(step int) int {
	rb := g.hexColsPerRow(step) * step
	if rb < 1 {
		return 1
	}
	return rb
}

// hexAdjustCols incrementa/decrementa el ancho de columnas en Hexdump (teclas M / W estilo WinOLS 5).
func (g *guiAppState) hexAdjustCols(delta int) {
	step := g.hexStep()
	cur := g.hexColsPerRow(step)
	nxt := cur + delta
	if nxt < 1 {
		nxt = 1
	}
	if nxt > 32 {
		nxt = 32
	}
	g.hexCols = nxt
	rb := g.hexRowBytes(step)
	if g.hexPhaseOff >= rb {
		g.hexPhaseOff = g.hexPhaseOff % rb
	}
	if g.canvas != 0 {
		fnInvalidateRect.Call(uintptr(g.canvas), 0, 0)
	}
	g.actualizarTituloYEstado(fmt.Sprintf(tr("st_hex_cols", "Hexdump: %d cols (%d B/fila) | fase +%d"), nxt, rb, g.hexPhaseOff))
}

// hexShiftPhase desplaza la alineación inicial de fila (fase) en bytes (Ctrl+←/→ en Hexdump).
func (g *guiAppState) hexShiftPhase(delta int) {
	step := g.hexStep()
	rb := g.hexRowBytes(step)
	p := (g.hexPhaseOff + delta) % rb
	if p < 0 {
		p += rb
	}
	g.hexPhaseOff = p
	if g.canvas != 0 {
		fnInvalidateRect.Call(uintptr(g.canvas), 0, 0)
	}
	g.actualizarTituloYEstado(fmt.Sprintf(tr("st_hex_cols", "Hexdump: %d cols (%d B/fila) | fase +%d"), g.hexColsPerRow(step), rb, g.hexPhaseOff))
}

// hexCentrarEnDireccion posiciona el scroll y selección del Hexdump sobre [start..end].
func (g *guiAppState) hexCentrarEnDireccion(start, end uint64) {
	if g.img == nil {
		return
	}
	step := g.hexStep()
	rb := uint64(g.hexRowBytes(step))
	orig := g.hexOriginAddr()
	if start >= orig {
		rel := start - orig
		if rel >= uint64(g.hexPhaseOff) {
			row := (rel - uint64(g.hexPhaseOff)) / rb
			if row > 2 {
				row -= 2
			} else {
				row = 0
			}
			g.hexScrollOff = row * rb
		} else {
			g.hexScrollOff = 0
		}
	}
	g.hexSelStart = g.hexAlignAddr(start, step)
	if end < start {
		end = start
	}
	g.hexSelEnd = g.hexAlignAddr(end, step)
	g.hexSelValid = true
	g.hexNibbleHas = false
}

// hexSaltarPorMinimapa posiciona el scroll del Hexdump según la coordenada Y clicada/arrastrada
// sobre la barra minimapa vertical lateral derecha (estilo WinOLS 5).
func (g *guiAppState) hexSaltarPorMinimapa(y int32) bool {
	if g == nil || g.img == nil {
		return false
	}
	trackH := g.hexMiniRect.Bottom - g.hexMiniRect.Top
	if trackH <= 1 {
		return false
	}
	step := g.hexStep()
	rowBytes := uint64(g.hexRowBytes(step))
	if rowBytes < 1 {
		rowBytes = 1
	}
	totalBytes := uint64(g.img.TotalBytes())
	if totalBytes == 0 {
		g.hexScrollOff = 0
		return true
	}
	visRows := g.hexViewRows
	if visRows < 1 {
		visRows = 16
	}
	totalRows := (totalBytes + rowBytes - 1) / rowBytes
	maxOffRows := uint64(0)
	if totalRows > uint64(visRows) {
		maxOffRows = totalRows - uint64(visRows)
	}
	if maxOffRows == 0 {
		g.hexScrollOff = 0
		return true
	}
	frac := float64(y-g.hexMiniRect.Top) / float64(trackH)
	if frac < 0 {
		frac = 0
	} else if frac > 1 {
		frac = 1
	}
	visBytes := uint64(visRows) * rowBytes
	target := uint64(frac * float64(totalBytes))
	if target > visBytes/2 {
		target -= visBytes / 2
	} else {
		target = 0
	}
	maxOff := maxOffRows * rowBytes
	if target > maxOff {
		target = maxOff
	}
	g.hexScrollOff = (target / rowBytes) * rowBytes
	return true
}

func (g *guiAppState) hexCellWidth(step int) int32 {
	switch step {
	case 2:
		return uiPx32(62)
	case 4:
		return uiPx32(108)
	default:
		return uiPx32(34)
	}
}

// hexEffectiveRowH calcula la altura de fila de Hexdump combinando la escala DPI/Texto
// y la densidad elegida por el usuario (Compacto / Normal / Amplio / Grande).
func (g *guiAppState) hexEffectiveRowH() int32 {
	base := hexLayoutRowH
	switch activeUIConfig.HexRowDensity {
	case -1:
		base = 18
	case 1:
		base = 30
	case 2:
		base = 38
	default:
		base = 22
	}
	return uiPx32(base)
}

func (g *guiAppState) hexCycleRowDensity() {
	nxt := activeUIConfig.HexRowDensity + 1
	if nxt > 2 {
		nxt = -1
	}
	activeUIConfig.HexRowDensity = nxt
	saveUIConfig()
	if g.canvas != 0 {
		fnInvalidateRect.Call(uintptr(g.canvas), 0, 0)
	}
	lbl := tr("hex_dens_norm", "Normal")
	switch nxt {
	case -1:
		lbl = tr("hex_dens_comp", "Compacto")
	case 1:
		lbl = tr("hex_dens_spacious", "Amplio")
	case 2:
		lbl = tr("hex_dens_large", "Grande")
	}
	g.actualizarTituloYEstado(fmt.Sprintf(tr("st_hex_density", "Hexdump: densidad de filas -> %s"), lbl))
}

func (g *guiAppState) hexTogglePadZeros() {
	activeUIConfig.HexNoPadZeros = !activeUIConfig.HexNoPadZeros
	saveUIConfig()
	if g.canvas != 0 {
		fnInvalidateRect.Call(uintptr(g.canvas), 0, 0)
	}
	if !activeUIConfig.HexNoPadZeros {
		g.actualizarTituloYEstado(tr("st_hex_pad_on", "Hexdump: ceros a la izquierda (00515) activados"))
	} else {
		g.actualizarTituloYEstado(tr("st_hex_pad_off", "Hexdump: ceros a la izquierda desactivados"))
	}
}

func (g *guiAppState) hexMaxVal(step int) uint64 {
	switch step {
	case 2:
		return 0xFFFF
	case 4:
		return 0xFFFFFFFF
	default:
		return 0xFF
	}
}

// hexOriginAddr returns the base address (before hexScrollOff) for the Hexdump view
// so the user can freely scroll across the entire binary from 0x000000 to EOF.
func (g *guiAppState) hexOriginAddr() uint64 {
	if g.img != nil && len(g.img.Segmentos) > 0 {
		return g.img.Segmentos[0].Inicio
	}
	return 0
}

// hexTopAddr returns the first visible address in the Hexdump view.
func (g *guiAppState) hexTopAddr() uint64 {
	return g.hexOriginAddr() + g.hexScrollOff + uint64(g.hexPhaseOff)
}

// hexAlignAddr aligns addr down to a step boundary relative to the current Hexdump origin.
func (g *guiAppState) hexAlignAddr(addr uint64, step int) uint64 {
	if step <= 1 {
		return addr
	}
	orig := g.hexOriginAddr()
	if addr >= orig {
		rel := addr - orig
		return orig + (rel/uint64(step))*uint64(step)
	}
	return (addr / uint64(step)) * uint64(step)
}

func (g *guiAppState) hexAddrReadable(addr uint64, step int) bool {
	if g.img == nil || step <= 0 {
		return false
	}
	b, err := g.img.Read(addr, step)
	return err == nil && len(b) == step
}

// hexEnsureSelection ensures hexSelStart/hexSelEnd point to a valid readable cell.
func (g *guiAppState) hexEnsureSelection() bool {
	if g.img == nil {
		g.hexSelValid = false
		return false
	}
	step := g.hexStep()
	if g.hexSelValid {
		s := g.hexAlignAddr(g.hexSelStart, step)
		e := g.hexAlignAddr(g.hexSelEnd, step)
		if g.hexAddrReadable(s, step) && g.hexAddrReadable(e, step) {
			g.hexSelStart = s
			g.hexSelEnd = e
			return true
		}
	}
	top := g.hexTopAddr()
	if g.hexAddrReadable(top, step) {
		g.hexSelStart = top
		g.hexSelEnd = top
		g.hexSelValid = true
		return true
	}
	if len(g.img.Segmentos) > 0 && g.hexAddrReadable(g.img.Segmentos[0].Inicio, step) {
		base := g.img.Segmentos[0].Inicio
		g.hexSelStart = base
		g.hexSelEnd = base
		g.hexSelValid = true
		return true
	}
	g.hexSelValid = false
	return false
}

// hexToggleSelMode alterna entre selección rectangular 2D (filas × columnas) y selección lineal continua.
func (g *guiAppState) hexToggleSelMode() {
	g.hexSelLinear = !g.hexSelLinear
	g.actualizarIndicadorSeleccion()
	if g.canvas != 0 {
		fnInvalidateRect.Call(uintptr(g.canvas), 0, 0)
	}
	if g.hexSelLinear {
		g.actualizarTituloYEstado(tr("st_hex_sel_mode_lin", "Hexdump selection: Linear (continuous)"))
	} else {
		g.actualizarTituloYEstado(tr("st_hex_sel_mode_blk", "Hexdump selection: Block (rows × columns)"))
	}
}

// hexSelBlockCoords devuelve las coordenadas normalizadas [r0..r1, c0..c1] de la selección 2D en Hexdump.
func (g *guiAppState) hexSelBlockCoords() (r0, c0, r1, c1 uint64, rowBytes uint64, step int, ok bool) {
	if !g.hexEnsureSelection() {
		return 0, 0, 0, 0, 0, 1, false
	}
	step = g.hexStep()
	perRow := g.hexColsPerRow(step)
	rowBytes = uint64(perRow * step)
	if rowBytes == 0 {
		return 0, 0, 0, 0, 0, step, false
	}
	origin := g.hexOriginAddr() + uint64(g.hexPhaseOff)
	if g.hexSelStart < origin || g.hexSelEnd < origin {
		return 0, 0, 0, 0, rowBytes, step, false
	}
	relS := g.hexSelStart - origin
	relE := g.hexSelEnd - origin
	r0 = relS / rowBytes
	c0 = (relS % rowBytes) / uint64(step)
	r1 = relE / rowBytes
	c1 = (relE % rowBytes) / uint64(step)
	if r1 < r0 {
		r0, r1 = r1, r0
	}
	if c1 < c0 {
		c0, c1 = c1, c0
	}
	return r0, c0, r1, c1, rowBytes, step, true
}

// hexSelBlockDims devuelve (filas, columnas) de la selección activa en Hexdump.
func (g *guiAppState) hexSelBlockDims() (rows, cols int) {
	if !g.hexEnsureSelection() {
		return 0, 0
	}
	if !g.hexSelLinear {
		if r0, c0, r1, c1, _, _, ok := g.hexSelBlockCoords(); ok {
			return int(r1-r0) + 1, int(c1-c0) + 1
		}
	}
	lo, hi := g.hexSelStart, g.hexSelEnd
	if hi < lo {
		lo, hi = hi, lo
	}
	step := g.hexStep()
	return 1, int((hi-lo)/uint64(step)) + 1
}

// hexAddrInSelection comprueba en O(1) si la celda en addr pertenece a la selección activa (Bloque 2D o Lineal).
func (g *guiAppState) hexAddrInSelection(addr uint64) bool {
	if !g.hexSelValid || g.img == nil {
		return false
	}
	if !g.hexSelLinear {
		if r0, c0, r1, c1, rowBytes, step, ok := g.hexSelBlockCoords(); ok {
			origin := g.hexOriginAddr() + uint64(g.hexPhaseOff)
			if addr < origin {
				return false
			}
			rel := addr - origin
			if rel%uint64(step) != 0 {
				return false
			}
			r := rel / rowBytes
			c := (rel % rowBytes) / uint64(step)
			return r >= r0 && r <= r1 && c >= c0 && c <= c1
		}
	}
	lo, hi := g.hexSelStart, g.hexSelEnd
	if hi < lo {
		lo, hi = hi, lo
	}
	return addr >= lo && addr <= hi
}

// hexSelectedAddrs devuelve la lista ordenada de direcciones de celda seleccionadas en Hexdump
// (bloque rectangular 2D filas×columnas por defecto, o rango lineal si hexSelLinear=true).
func (g *guiAppState) hexSelectedAddrs() ([]uint64, int, bool) {
	if !g.hexEnsureSelection() {
		return nil, 1, false
	}
	const maxCells = 16384
	step := g.hexStep()
	if !g.hexSelLinear {
		if r0, c0, r1, c1, rowBytes, st, ok := g.hexSelBlockCoords(); ok {
			origin := g.hexOriginAddr() + uint64(g.hexPhaseOff)
			est := int((r1 - r0 + 1) * (c1 - c0 + 1))
			if est > maxCells {
				est = maxCells
			}
			addrs := make([]uint64, 0, est)
			for r := r0; r <= r1 && len(addrs) < maxCells; r++ {
				rowBase := origin + r*rowBytes
				for c := c0; c <= c1 && len(addrs) < maxCells; c++ {
					a := rowBase + c*uint64(st)
					if g.hexAddrReadable(a, st) {
						addrs = append(addrs, a)
					}
				}
			}
			if len(addrs) > 0 {
				return addrs, st, true
			}
		}
	}
	lo, hi := g.hexSelStart, g.hexSelEnd
	if hi < lo {
		lo, hi = hi, lo
	}
	cnt := int((hi-lo)/uint64(step)) + 1
	if cnt > maxCells {
		cnt = maxCells
	}
	addrs := make([]uint64, 0, cnt)
	for i := 0; i < cnt; i++ {
		a := lo + uint64(i*step)
		if g.hexAddrReadable(a, step) {
			addrs = append(addrs, a)
		}
	}
	return addrs, step, len(addrs) > 0
}

func (g *guiAppState) hexHasMultiSel() bool {
	_, _, cnt, _, ok := g.hexSelRange()
	return ok && cnt > 1
}

// hexSelRange returns the normalized [lo..hi] cell range (inclusive of hi's cell start),
// cell count (respecting 2D rectangular block selection or linear mode), and step size in bytes.
func (g *guiAppState) hexSelRange() (lo, hi uint64, count int, step int, ok bool) {
	if !g.hexEnsureSelection() {
		return 0, 0, 0, 1, false
	}
	step = g.hexStep()
	lo, hi = g.hexSelStart, g.hexSelEnd
	if hi < lo {
		lo, hi = hi, lo
	}
	if !g.hexSelLinear {
		if r0, c0, r1, c1, rowBytes, st, okB := g.hexSelBlockCoords(); okB {
			origin := g.hexOriginAddr() + uint64(g.hexPhaseOff)
			lo = origin + r0*rowBytes + c0*uint64(st)
			hi = origin + r1*rowBytes + c1*uint64(st)
			count = int((r1 - r0 + 1) * (c1 - c0 + 1))
			return lo, hi, count, st, true
		}
	}
	count = int((hi-lo)/uint64(step)) + 1
	return lo, hi, count, step, true
}

func (g *guiAppState) hexCellX(col, step int) int32 {
	cellW := g.hexCellWidth(step)
	x := uiHexStartX() + int32(col)*(cellW+2)
	if step == 1 && g.hexColsPerRow(step) == 16 && col >= 8 {
		x += 8
	}
	return x
}

// hexHitTest maps canvas pixel coordinates (x, y) to a Hexdump cell address.
// If clampDrag is true, coordinates slightly outside the row edges are clamped
// to the nearest cell to make horizontal drag sweeps smooth.
func (g *guiAppState) hexHitTest(x, y int32, clampDrag bool) (uint64, bool) {
	if g.img == nil || g.hexViewRows <= 0 {
		return 0, false
	}
	step := g.hexViewStep
	if step != 1 && step != 2 && step != 4 {
		step = g.hexStep()
	}
	rowH := g.hexViewRowH
	if rowH <= 0 {
		rowH = uiHexRowH()
	}
	perRow := g.hexColsPerRow(step)
	rowBytes := perRow * step
	cellW := g.hexCellWidth(step)
	topY := uiHexTopY()

	if y < topY {
		if !clampDrag {
			return 0, false
		}
		y = topY
	}
	row := int((y - topY) / rowH)
	if row < 0 {
		if !clampDrag {
			return 0, false
		}
		row = 0
	}
	if row >= g.hexViewRows {
		if !clampDrag {
			return 0, false
		}
		row = g.hexViewRows - 1
	}

	col := -1
	for i := 0; i < perRow; i++ {
		cx := g.hexCellX(i, step)
		if x >= cx-2 && x < cx+cellW+1 {
			col = i
			break
		}
	}
	if col < 0 && clampDrag {
		firstX := g.hexCellX(0, step)
		lastX := g.hexCellX(perRow-1, step) + cellW
		if x < firstX {
			col = 0
		} else if x >= lastX {
			col = perRow - 1
		} else {
			// En el separador central (entre col 7 y col 8 en modo 8-bit)
			bestCol := 0
			bestDist := int32(1 << 30)
			for i := 0; i < perRow; i++ {
				mid := g.hexCellX(i, step) + cellW/2
				d := x - mid
				if d < 0 {
					d = -d
				}
				if d < bestDist {
					bestDist = d
					bestCol = i
				}
			}
			col = bestCol
		}
	}
	if col < 0 || col >= perRow {
		return 0, false
	}
	addr := g.hexViewAddr + uint64(row*rowBytes+col*step)
	if !g.hexAddrReadable(addr, step) {
		return 0, false
	}
	return addr, true
}

func (g *guiAppState) hexReadCell(addr uint64, step int) (uint64, bool) {
	if g.img == nil {
		return 0, false
	}
	b, err := g.img.Read(addr, step)
	if err != nil || len(b) < step {
		return 0, false
	}
	switch step {
	case 1:
		return uint64(b[0]), true
	case 2:
		if g.viewBigEnd {
			return uint64(binary.BigEndian.Uint16(b)), true
		}
		return uint64(binary.LittleEndian.Uint16(b)), true
	case 4:
		if g.viewBigEnd {
			return uint64(binary.BigEndian.Uint32(b)), true
		}
		return uint64(binary.LittleEndian.Uint32(b)), true
	default:
		return 0, false
	}
}

func (g *guiAppState) hexEncodeCell(val uint64, step int) []byte {
	switch step {
	case 1:
		return []byte{byte(val & 0xFF)}
	case 2:
		buf := make([]byte, 2)
		if g.viewBigEnd {
			binary.BigEndian.PutUint16(buf, uint16(val&0xFFFF))
		} else {
			binary.LittleEndian.PutUint16(buf, uint16(val&0xFFFF))
		}
		return buf
	case 4:
		buf := make([]byte, 4)
		if g.viewBigEnd {
			binary.BigEndian.PutUint32(buf, uint32(val&0xFFFFFFFF))
		} else {
			binary.LittleEndian.PutUint32(buf, uint32(val&0xFFFFFFFF))
		}
		return buf
	default:
		return []byte{byte(val & 0xFF)}
	}
}

func (g *guiAppState) hexFormatValue(val uint64, step int) string {
	if g.viewFloat && step == 4 {
		f := math.Float32frombits(uint32(val))
		if math.IsNaN(float64(f)) || math.IsInf(float64(f), 0) {
			return "NaN"
		}
		return fmt.Sprintf("%.3f", f)
	}
	if g.viewDec {
		if g.viewSigned {
			switch step {
			case 1:
				return strconv.FormatInt(int64(int8(val)), 10)
			case 2:
				return strconv.FormatInt(int64(int16(val)), 10)
			case 4:
				return strconv.FormatInt(int64(int32(val)), 10)
			}
		}
		if !activeUIConfig.HexNoPadZeros {
			switch step {
			case 1:
				return fmt.Sprintf("%03d", val)
			case 2:
				return fmt.Sprintf("%05d", val)
			case 4:
				return fmt.Sprintf("%010d", val)
			}
		}
		return strconv.FormatUint(val, 10)
	}
	switch step {
	case 2:
		return fmt.Sprintf("%04X", uint16(val))
	case 4:
		return fmt.Sprintf("%08X", uint32(val))
	default:
		return fmt.Sprintf("%02X", byte(val))
	}
}

func (g *guiAppState) hexParseSingleToken(tok string, step int) (uint64, error) {
	t := strings.TrimSpace(tok)
	if t == "" {
		return 0, fmt.Errorf("valor vacío")
	}
	if g.viewFloat && step == 4 {
		fv, err := strconv.ParseFloat(t, 32)
		if err != nil {
			return 0, fmt.Errorf("float inválido '%s'", tok)
		}
		return uint64(math.Float32bits(float32(fv))), nil
	}
	if g.viewDec && g.viewSigned && !strings.HasPrefix(t, "0x") && !strings.HasPrefix(t, "0X") {
		sv, err := strconv.ParseInt(t, 10, 64)
		if err != nil {
			return 0, fmt.Errorf("entero con signo inválido '%s'", tok)
		}
		switch step {
		case 1:
			if sv < -128 || sv > 127 {
				return 0, fmt.Errorf("fuera de rango S8 (-128..127)")
			}
			return uint64(byte(int8(sv))), nil
		case 2:
			if sv < -32768 || sv > 32767 {
				return 0, fmt.Errorf("fuera de rango S16 (-32768..32767)")
			}
			return uint64(uint16(int16(sv))), nil
		case 4:
			if sv < -2147483648 || sv > 2147483647 {
				return 0, fmt.Errorf("fuera de rango S32")
			}
			return uint64(uint32(int32(sv))), nil
		}
	}
	var v uint64
	var err error
	if strings.HasPrefix(t, "0x") || strings.HasPrefix(t, "0X") {
		v, err = strconv.ParseUint(t[2:], 16, 64)
	} else if !g.viewDec {
		v, err = strconv.ParseUint(t, 16, 64)
	} else {
		v, err = strconv.ParseUint(t, 10, 64)
	}
	if err != nil {
		return 0, fmt.Errorf("valor inválido '%s'", tok)
	}
	maxV := g.hexMaxVal(step)
	if v > maxV {
		return 0, fmt.Errorf("valor '%s' fuera de rango (0..%s)", tok, g.hexFormatValue(maxV, step))
	}
	return v, nil
}

// hexReadDisplayCell devuelve el valor a mostrar en Hexdump/Cell value:
// cuando View Original (O) está activo lee la referencia (imgOrig/Cmp), sin modificar g.img.
func (g *guiAppState) hexReadDisplayCell(addr uint64, step int) (uint64, bool) {
	if g.viewOrigPreview && len(g.imgOrig) > 0 {
		base := g.hexOriginAddr()
		if addr >= base {
			if origSlice, okS := g.origSliceAt(int(addr-base), step); okS && len(origSlice) >= step {
				switch step {
				case 1:
					return uint64(origSlice[0]), true
				case 2:
					if g.viewBigEnd {
						return uint64(binary.BigEndian.Uint16(origSlice)), true
					}
					return uint64(binary.LittleEndian.Uint16(origSlice)), true
				case 4:
					if g.viewBigEnd {
						return uint64(binary.BigEndian.Uint32(origSlice)), true
					}
					return uint64(binary.LittleEndian.Uint32(origSlice)), true
				}
			}
		}
	}
	return g.hexReadCell(addr, step)
}

func (g *guiAppState) hexSincronizarValorSeleccionado() {
	if !g.hexEnsureSelection() {
		setCtrlText(g.edtValor, "")
		g.actualizarIndicadorSeleccion()
		return
	}
	step := g.hexStep()
	if val, ok := g.hexReadDisplayCell(g.hexSelEnd, step); ok {
		setCtrlText(g.edtValor, g.hexFormatValue(val, step))
	} else {
		setCtrlText(g.edtValor, "")
	}
	g.actualizarIndicadorSeleccion()
}

func (g *guiAppState) hexReadCellFloat(addr uint64, step int) (float64, bool) {
	raw, ok := g.hexReadCell(addr, step)
	if !ok {
		return 0, false
	}
	if g.viewFloat && step == 4 {
		return float64(math.Float32frombits(uint32(raw))), true
	}
	if g.viewSigned {
		switch step {
		case 1:
			return float64(int8(raw)), true
		case 2:
			return float64(int16(raw)), true
		case 4:
			return float64(int32(raw)), true
		}
	}
	return float64(raw), true
}

func (g *guiAppState) hexEncodeFloatCell(val float64, step int) []byte {
	if g.viewFloat && step == 4 {
		return g.hexEncodeCell(uint64(math.Float32bits(float32(val))), 4)
	}
	if g.viewSigned {
		r := math.Round(val)
		switch step {
		case 1:
			if r < -128 {
				r = -128
			} else if r > 127 {
				r = 127
			}
			return g.hexEncodeCell(uint64(byte(int8(r))), 1)
		case 2:
			if r < -32768 {
				r = -32768
			} else if r > 32767 {
				r = 32767
			}
			return g.hexEncodeCell(uint64(uint16(int16(r))), 2)
		case 4:
			if r < -2147483648 {
				r = -2147483648
			} else if r > 2147483647 {
				r = 2147483647
			}
			return g.hexEncodeCell(uint64(uint32(int32(r))), 4)
		}
	}
	r := math.Round(val)
	if r < 0 {
		r = 0
	}
	maxV := float64(g.hexMaxVal(step))
	if r > maxV {
		r = maxV
	}
	return g.hexEncodeCell(uint64(r), step)
}

func (g *guiAppState) hexIsRelativeExpr(tok string) bool {
	t := strings.TrimSpace(tok)
	if t == "" {
		return false
	}
	if strings.HasSuffix(t, "%") || strings.HasPrefix(t, "+") || strings.HasPrefix(t, "*") ||
		strings.HasPrefix(t, "/") || strings.HasPrefix(t, "=") || strings.HasPrefix(t, "-=") {
		return true
	}
	if strings.HasPrefix(t, "-") && !g.viewSigned {
		return true
	}
	return false
}

func (g *guiAppState) hexEvalExprOnCell(expr string, cur float64, step int) (float64, bool) {
	s := strings.TrimSpace(expr)
	if s == "" {
		return 0, false
	}
	parseOperand := func(t string) (float64, bool) {
		t = strings.TrimSpace(strings.ReplaceAll(t, ",", "."))
		if t == "" {
			return 0, false
		}
		if strings.HasPrefix(t, "0x") || strings.HasPrefix(t, "0X") || strings.HasPrefix(t, "-0x") || strings.HasPrefix(t, "+0x") {
			iv, err := strconv.ParseInt(t, 0, 64)
			return float64(iv), err == nil
		}
		if !g.viewDec && !strings.Contains(t, ".") {
			if uv, err := strconv.ParseUint(t, 16, 64); err == nil {
				return float64(uv), true
			}
		}
		fv, err := strconv.ParseFloat(t, 64)
		if err != nil || math.IsNaN(fv) || math.IsInf(fv, 0) {
			return 0, false
		}
		return fv, true
	}
	if strings.HasPrefix(s, "=") {
		if v, err := g.hexParseSingleToken(s[1:], step); err == nil {
			if g.viewFloat && step == 4 {
				return float64(math.Float32frombits(uint32(v))), true
			}
			if g.viewSigned {
				switch step {
				case 1:
					return float64(int8(v)), true
				case 2:
					return float64(int16(v)), true
				case 4:
					return float64(int32(v)), true
				}
			}
			return float64(v), true
		}
		return parseOperand(s[1:])
	}
	if strings.HasSuffix(s, "%") {
		body := strings.TrimSpace(strings.TrimSuffix(s, "%"))
		body = strings.TrimPrefix(body, "+=")
		neg := false
		if strings.HasPrefix(body, "-=") {
			body = strings.TrimSpace(strings.TrimPrefix(body, "-="))
			neg = true
		}
		fv, err := strconv.ParseFloat(strings.ReplaceAll(body, ",", "."), 64)
		if err != nil || math.IsNaN(fv) || math.IsInf(fv, 0) {
			return 0, false
		}
		if neg {
			fv = -fv
		}
		return cur * (1.0 + fv/100.0), true
	}
	if strings.HasPrefix(s, "+=") {
		d, ok := parseOperand(s[2:])
		return cur + d, ok
	}
	if strings.HasPrefix(s, "-=") {
		d, ok := parseOperand(s[2:])
		return cur - d, ok
	}
	if strings.HasPrefix(s, "+") {
		d, ok := parseOperand(s[1:])
		return cur + d, ok
	}
	if strings.HasPrefix(s, "-") && !g.viewSigned {
		d, ok := parseOperand(s[1:])
		return cur - d, ok
	}
	if strings.HasPrefix(s, "*") {
		f, err := strconv.ParseFloat(strings.ReplaceAll(strings.TrimSpace(s[1:]), ",", "."), 64)
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
			return 0, false
		}
		return cur * f, true
	}
	if strings.HasPrefix(s, "/") {
		f, err := strconv.ParseFloat(strings.ReplaceAll(strings.TrimSpace(s[1:]), ",", "."), 64)
		if err != nil || f == 0 || math.IsNaN(f) || math.IsInf(f, 0) {
			return 0, false
		}
		return cur / f, true
	}
	return 0, false
}

// hexAplicarDelta suma/resta delta a cada celda seleccionada en Hexdump respetando 8/16/32-bit,
// LoHi/HiLo, Signed/Unsigned, Float y selección en bloque 2D (filas × columnas).
func (g *guiAppState) hexAplicarDelta(delta int64) {
	if delta == 0 {
		return
	}
	addrs, step, ok := g.hexSelectedAddrs()
	if !ok || len(addrs) == 0 {
		g.actualizarTituloYEstado(tr("st_no_bin", "No hay binario cargado para guardar."))
		return
	}
	patches := make([]editPatch, 0, len(addrs))
	for _, addr := range addrs {
		cur, okR := g.hexReadCellFloat(addr, step)
		if !okR {
			continue
		}
		antes, err := g.img.Read(addr, step)
		if err != nil || len(antes) < step {
			continue
		}
		despues := g.hexEncodeFloatCell(cur+float64(delta), step)
		if err := g.img.Write(addr, despues); err != nil {
			continue
		}
		patches = append(patches, editPatch{addr: addr, antes: append([]byte(nil), antes...), despues: append([]byte(nil), despues...)})
	}
	if len(patches) == 0 {
		return
	}
	rCnt, cCnt := g.hexSelBlockDims()
	tag := fmt.Sprintf("0x%06X", addrs[0])
	if rCnt > 1 || cCnt > 1 {
		tag = fmt.Sprintf("%dx%d", rCnt, cCnt)
	}
	g.lastEditOp = lastEditAction{Kind: "delta", Delta: delta}
	g.registrarEdicionPatches(patches, fmt.Sprintf("Hex %s %+d (%d)", tag, delta, len(patches)))
	g.dirty = true
	g.hexSincronizarValorSeleccionado()
	if g.canvas != 0 {
		fnInvalidateRect.Call(uintptr(g.canvas), 0, 0)
	}
	g.actualizarTituloYEstado(fmt.Sprintf(tr("st_hex_delta_ok", "Hexdump %s: %+d applied (%d cells)"), tag, delta, len(patches)))
}

// hexAplicarValorEditado applies a single value or WinOLS math expression (+50, -20, +5%, *1.05, /2, =1500)
// to every cell in the selected 2D block (rows×cols) or linear range, OR writes a space-separated sequence.
func (g *guiAppState) hexAplicarValorEditado(rawStr string) {
	addrs, step, ok := g.hexSelectedAddrs()
	if !ok || len(addrs) == 0 {
		g.actualizarTituloYEstado(tr("st_no_bin", "No hay binario cargado para guardar."))
		return
	}
	trimmed := strings.TrimSpace(rawStr)
	toks := strings.Fields(trimmed)
	if len(toks) == 0 {
		g.actualizarTituloYEstado("Introduce un valor hexadecimal o decimal.")
		return
	}

	// Caso 1: Expresión matemática relativa estilo WinOLS sobre todas las celdas del bloque (+50, -10, +5%, *1.05, /2, =1200)
	if len(toks) == 1 && g.hexIsRelativeExpr(toks[0]) {
		patches := make([]editPatch, 0, len(addrs))
		for _, addr := range addrs {
			cur, okR := g.hexReadCellFloat(addr, step)
			if !okR {
				continue
			}
			target, okE := g.hexEvalExprOnCell(toks[0], cur, step)
			if !okE {
				g.actualizarTituloYEstado(fmt.Sprintf(tr("st_invalid_expr", "Invalid value or expression: '%s'"), trimmed))
				return
			}
			antes, err := g.img.Read(addr, step)
			if err != nil || len(antes) < step {
				continue
			}
			despues := g.hexEncodeFloatCell(target, step)
			if err := g.img.Write(addr, despues); err != nil {
				g.actualizarTituloYEstado(fmt.Sprintf("Error escribiendo Hexdump: %v", err))
				return
			}
			patches = append(patches, editPatch{addr: addr, antes: append([]byte(nil), antes...), despues: append([]byte(nil), despues...)})
		}
		if len(patches) == 0 {
			return
		}
		rCnt, cCnt := g.hexSelBlockDims()
		desc := fmt.Sprintf("Hex 0x%06X %s", addrs[0], trimmed)
		if len(patches) > 1 {
			desc = fmt.Sprintf("Hex %dx%d (%d) %s", rCnt, cCnt, len(patches), trimmed)
		}
		g.lastEditOp = lastEditAction{Kind: "expr", Expr: trimmed}
		g.registrarEdicionPatches(patches, desc)
		g.dirty = true
		g.hexSincronizarValorSeleccionado()
		if g.canvas != 0 {
			fnInvalidateRect.Call(uintptr(g.canvas), 0, 0)
		}
		g.actualizarTituloYEstado(fmt.Sprintf(tr("st_hex_sweep", "Hexdump 0x%06X..0x%06X (%d celdas editadas en barrido)"), addrs[0], addrs[len(addrs)-1], len(patches)))
		return
	}

	vals := make([]uint64, len(toks))
	for i, tk := range toks {
		v, err := g.hexParseSingleToken(tk, step)
		if err != nil {
			g.actualizarTituloYEstado(fmt.Sprintf("Hexdump: %v", err))
			return
		}
		vals[i] = v
	}

	// Caso 2: Secuencia horizontal más larga que la selección única (ej. "11 22 33 44" desde 1 celda)
	if len(vals) > 1 && len(addrs) == 1 {
		lo := addrs[0]
		targetCount := len(vals)
		totalBytes := targetCount * step
		antes, err := g.img.Read(lo, totalBytes)
		if err != nil || len(antes) < totalBytes {
			g.actualizarTituloYEstado(fmt.Sprintf("Hexdump: rango fuera del binario en 0x%06X", lo))
			return
		}
		despues := make([]byte, totalBytes)
		for i := 0; i < targetCount; i++ {
			copy(despues[i*step:(i+1)*step], g.hexEncodeCell(vals[i], step))
		}
		if err := g.img.Write(lo, despues); err != nil {
			g.actualizarTituloYEstado(fmt.Sprintf("Error escribiendo Hexdump: %v", err))
			return
		}
		g.hexSelStart = lo
		g.hexSelEnd = lo + uint64((targetCount-1)*step)
		hi := g.hexSelEnd
		g.registrarEdicion(lo, antes, despues, fmt.Sprintf("Hex 0x%06X..0x%06X (%d celdas)", lo, hi, targetCount))
		g.dirty = true
		g.hexSincronizarValorSeleccionado()
		if g.canvas != 0 {
			fnInvalidateRect.Call(uintptr(g.canvas), 0, 0)
		}
		g.actualizarTituloYEstado(fmt.Sprintf(tr("st_hex_sweep", "Hexdump 0x%06X..0x%06X (%d celdas editadas en barrido)"), lo, hi, targetCount))
		return
	}

	// Caso 3: Relleno constante o secuencia sobre todas las celdas del bloque rectangular (filas×columnas) o rango
	patches := make([]editPatch, 0, len(addrs))
	for i, addr := range addrs {
		var v uint64
		if len(vals) == 1 {
			v = vals[0]
		} else if i < len(vals) {
			v = vals[i]
		} else {
			v = vals[len(vals)-1]
		}
		antes, err := g.img.Read(addr, step)
		if err != nil || len(antes) < step {
			g.actualizarTituloYEstado(fmt.Sprintf("Hexdump: rango fuera del binario en 0x%06X", addr))
			return
		}
		despues := g.hexEncodeCell(v, step)
		if err := g.img.Write(addr, despues); err != nil {
			g.actualizarTituloYEstado(fmt.Sprintf("Error escribiendo Hexdump: %v", err))
			return
		}
		patches = append(patches, editPatch{addr: addr, antes: append([]byte(nil), antes...), despues: append([]byte(nil), despues...)})
	}
	if len(patches) == 0 {
		return
	}
	lo, hi := addrs[0], addrs[len(addrs)-1]
	var desc string
	if len(patches) == 1 {
		desc = fmt.Sprintf("Hex 0x%06X=%s", lo, g.hexFormatValue(vals[0], step))
	} else {
		rCnt, cCnt := g.hexSelBlockDims()
		desc = fmt.Sprintf("Hex %dx%d 0x%06X..0x%06X (%d celdas)", rCnt, cCnt, lo, hi, len(patches))
	}
	g.lastEditOp = lastEditAction{Kind: "expr", Expr: trimmed}
	g.registrarEdicionPatches(patches, desc)
	g.dirty = true
	g.hexSincronizarValorSeleccionado()
	if g.canvas != 0 {
		fnInvalidateRect.Call(uintptr(g.canvas), 0, 0)
	}
	if len(patches) == 1 {
		g.actualizarTituloYEstado(fmt.Sprintf(tr("st_hex_edited", "Hexdump 0x%06X = %s en memoria (pulsa 'Guardar' para escribir a disco)"), lo, g.hexFormatValue(vals[0], step)))
	} else {
		g.actualizarTituloYEstado(fmt.Sprintf(tr("st_hex_sweep", "Hexdump 0x%06X..0x%06X (%d celdas editadas en barrido)"), lo, hi, len(patches)))
	}
}

// hexAplicarAjustePct adjusts the selected Hexdump cell, 2D block (rows×cols), or linear range by pct%.
func (g *guiAppState) hexAplicarAjustePct(pct float64) {
	addrs, step, ok := g.hexSelectedAddrs()
	if !ok || len(addrs) == 0 {
		g.actualizarTituloYEstado(tr("st_no_bin", "No hay binario cargado para guardar."))
		return
	}
	patches := make([]editPatch, 0, len(addrs))
	for _, addr := range addrs {
		cur, okR := g.hexReadCellFloat(addr, step)
		if !okR {
			continue
		}
		antes, err := g.img.Read(addr, step)
		if err != nil || len(antes) < step {
			continue
		}
		target := cur * (1.0 + pct/100.0)
		if !(g.viewFloat && step == 4) && math.Round(target) == math.Round(cur) && pct != 0 {
			if pct > 0 {
				target = cur + 1
			} else {
				target = cur - 1
			}
		}
		despues := g.hexEncodeFloatCell(target, step)
		if err := g.img.Write(addr, despues); err != nil {
			g.actualizarTituloYEstado(fmt.Sprintf("Error ajustando Hexdump: %v", err))
			return
		}
		patches = append(patches, editPatch{addr: addr, antes: append([]byte(nil), antes...), despues: append([]byte(nil), despues...)})
	}
	if len(patches) == 0 {
		return
	}
	lo, hi := addrs[0], addrs[len(addrs)-1]
	var desc string
	if len(patches) == 1 {
		desc = fmt.Sprintf("Hex 0x%06X %+.0f%%", lo, pct)
	} else {
		rCnt, cCnt := g.hexSelBlockDims()
		desc = fmt.Sprintf("Hex %dx%d 0x%06X..0x%06X (%d) %+.0f%%", rCnt, cCnt, lo, hi, len(patches), pct)
	}
	g.lastEditOp = lastEditAction{Kind: "pct", Pct: pct}
	g.registrarEdicionPatches(patches, desc)
	g.dirty = true
	g.hexSincronizarValorSeleccionado()
	if g.canvas != 0 {
		fnInvalidateRect.Call(uintptr(g.canvas), 0, 0)
	}
	if len(patches) == 1 {
		if v, okV := g.hexReadCell(lo, step); okV {
			g.actualizarTituloYEstado(fmt.Sprintf("Hexdump 0x%06X %+.0f%% -> %s", lo, pct, g.hexFormatValue(v, step)))
		}
	} else {
		g.actualizarTituloYEstado(fmt.Sprintf("Hexdump 0x%06X..0x%06X (%d) %+.0f%%", lo, hi, len(patches), pct))
	}
}

// hexRestaurarOriginal restores every cell in the selected Hexdump block (rows×cols) or range from imgOrig.
func (g *guiAppState) hexRestaurarOriginal() {
	if len(g.imgOrig) == 0 {
		g.actualizarTituloYEstado("No hay snapshot original cargado para restaurar.")
		return
	}
	addrs, step, ok := g.hexSelectedAddrs()
	if !ok || len(addrs) == 0 {
		return
	}
	base := uint64(0)
	if len(g.img.Segmentos) > 0 {
		base = g.img.Segmentos[0].Inicio
	}
	patches := make([]editPatch, 0, len(addrs))
	for _, addr := range addrs {
		if addr < base || int(addr-base)+step > len(g.imgOrig) {
			continue
		}
		rel := int(addr - base)
		antes, err := g.img.Read(addr, step)
		if err != nil || len(antes) < step {
			continue
		}
		origSlice := append([]byte(nil), g.imgOrig[rel:rel+step]...)
		if err := g.img.Write(addr, origSlice); err != nil {
			continue
		}
		patches = append(patches, editPatch{addr: addr, antes: append([]byte(nil), antes...), despues: origSlice})
	}
	if len(patches) == 0 {
		return
	}
	lo, hi := addrs[0], addrs[len(addrs)-1]
	var desc string
	if len(patches) == 1 {
		desc = fmt.Sprintf("Restaurar Hex 0x%06X", lo)
	} else {
		rCnt, cCnt := g.hexSelBlockDims()
		desc = fmt.Sprintf("Restaurar Hex %dx%d 0x%06X..0x%06X (%d)", rCnt, cCnt, lo, hi, len(patches))
	}
	g.registrarEdicionPatches(patches, desc)
	g.hexSincronizarValorSeleccionado()
	if g.canvas != 0 {
		fnInvalidateRect.Call(uintptr(g.canvas), 0, 0)
	}
	if len(patches) == 1 {
		g.actualizarTituloYEstado(fmt.Sprintf(tr("st_hex_restored", "Hexdump 0x%06X restaurado al original"), lo))
	} else {
		g.actualizarTituloYEstado(fmt.Sprintf(tr("st_hex_restored_range", "Hexdump 0x%06X..0x%06X (%d celdas) restauradas al original"), lo, hi, len(patches)))
	}
}

// hexMoverSeleccion moves the active Hexdump cursor by deltaBytes.
// When extend is true (Shift+Arrow), keeps hexSelStart anchored to create a horizontal sweep.
func (g *guiAppState) hexMoverSeleccion(deltaBytes int64, extend bool) bool {
	if !g.hexEnsureSelection() {
		return false
	}
	g.hexNibbleHas = false
	step := g.hexStep()
	var next uint64
	if deltaBytes < 0 {
		d := uint64(-deltaBytes)
		if g.hexSelEnd < d {
			return false
		}
		next = g.hexSelEnd - d
	} else {
		next = g.hexSelEnd + uint64(deltaBytes)
	}
	if !g.hexAddrReadable(next, step) {
		return false
	}
	g.hexSelEnd = next
	if !extend {
		g.hexSelStart = next
	}
	// Auto-scroll si el cursor sale del área visible
	origin := g.hexOriginAddr() + uint64(g.hexPhaseOff)
	top := g.hexTopAddr()
	visRows := g.hexViewRows
	if visRows < 1 {
		visRows = 16
	}
	rb := uint64(g.hexRowBytes(step))
	visEnd := top + uint64(visRows)*rb
	if next < top && next >= origin {
		rel := next - origin
		g.hexScrollOff = (rel / rb) * rb
	} else if next >= visEnd && next >= origin {
		rowIdx := (next - origin) / rb
		if rowIdx >= uint64(visRows) {
			g.hexScrollOff = (rowIdx - uint64(visRows) + 1) * rb
		}
	}
	g.hexSincronizarValorSeleccionado()
	if g.canvas != 0 {
		fnInvalidateRect.Call(uintptr(g.canvas), 0, 0)
	}
	return true
}

func vkToHexNibble(vk uintptr) (byte, bool) {
	switch {
	case vk >= '0' && vk <= '9':
		return byte(vk - '0'), true
	case vk >= 0x60 && vk <= 0x69: // VK_NUMPAD0..VK_NUMPAD9
		return byte(vk - 0x60), true
	case vk >= 'A' && vk <= 'F':
		return byte(vk-'A') + 10, true
	default:
		return 0, false
	}
}

// hexTeclearNibble handles direct hex typing (0-9, A-F) on the active Hexdump byte:
// first key buffers high nibble (shows "X_"), second key writes the byte, records Undo,
// and auto-advances the cursor to the next byte.
func (g *guiAppState) hexTeclearNibble(nibble byte) bool {
	if g.img == nil || g.viewDec || !g.hexEnsureSelection() {
		return false
	}
	addr := g.hexSelEnd
	if !g.hexAddrReadable(addr, 1) {
		return false
	}
	if !g.hexNibbleHas {
		g.hexNibbleHas = true
		g.hexNibbleHi = nibble & 0x0F
		g.hexSelStart = addr
		g.actualizarIndicadorSeleccion()
		if g.canvas != 0 {
			fnInvalidateRect.Call(uintptr(g.canvas), 0, 0)
		}
		return true
	}
	val := (g.hexNibbleHi << 4) | (nibble & 0x0F)
	g.hexNibbleHas = false
	antes, err := g.img.Read(addr, 1)
	if err != nil || len(antes) < 1 {
		return false
	}
	despues := []byte{val}
	if err := g.img.Write(addr, despues); err != nil {
		g.actualizarTituloYEstado(fmt.Sprintf("Error escribiendo byte: %v", err))
		return false
	}
	g.registrarEdicion(addr, antes, despues, fmt.Sprintf("Hex 0x%06X=%02X", addr, val))
	g.dirty = true
	// Avanzar automáticamente al siguiente byte si es legible
	next := addr + 1
	if g.hexAddrReadable(next, g.hexStep()) {
		g.hexSelStart = next
		g.hexSelEnd = next
	} else {
		g.hexSelStart = addr
		g.hexSelEnd = addr
	}
	g.hexSincronizarValorSeleccionado()
	if g.canvas != 0 {
		fnInvalidateRect.Call(uintptr(g.canvas), 0, 0)
	}
	g.actualizarTituloYEstado(fmt.Sprintf(tr("st_hex_direct", "Hexdump 0x%06X = %02X (escritura directa)"), addr, val))
	return true
}

// hexFormatRowAddr formatea la dirección de fila en Hexdump respetando el origen relativo (Ctrl+J)
// y el Display Offset del procesador.
func (g *guiAppState) hexFormatRowAddr(absAddr uint64) string {
	if g.hexRelOriginActive {
		if absAddr >= g.hexRelOrigin {
			return fmt.Sprintf("+0x%06X", absAddr-g.hexRelOrigin)
		}
		return fmt.Sprintf("-0x%06X", g.hexRelOrigin-absAddr)
	}
	return g.formatDispAddr(absAddr)
}

// hexToggleRelOrigin activa/desactiva el origen relativo de direcciones en Hexdump (Ctrl+J).
func (g *guiAppState) hexToggleRelOrigin() {
	if g.img == nil {
		return
	}
	if !g.hexEnsureSelection() {
		return
	}
	if g.hexRelOriginActive && g.hexRelOrigin == g.hexSelEnd {
		g.hexRelOriginActive = false
		g.actualizarTituloYEstado(tr("st_hex_rel_off", "Origen relativo Hexdump: OFF"))
	} else {
		g.hexRelOrigin = g.hexSelEnd
		g.hexRelOriginActive = true
		g.actualizarTituloYEstado(fmt.Sprintf(tr("st_hex_rel_on", "Origen relativo Hexdump: 0x%06X (Ctrl+J para desactivar)"), g.hexRelOrigin))
	}
	if g.canvas != 0 {
		fnInvalidateRect.Call(uintptr(g.canvas), 0, 0)
	}
}

// hexPushJump guarda la dirección actual en la pila de saltos para regresar con Alt+←.
func (g *guiAppState) hexPushJump(addr uint64) {
	if len(g.hexJumpStack) > 0 && g.hexJumpStack[len(g.hexJumpStack)-1] == addr {
		return
	}
	g.hexJumpStack = append(g.hexJumpStack, addr)
	if len(g.hexJumpStack) > 64 {
		g.hexJumpStack = g.hexJumpStack[len(g.hexJumpStack)-64:]
	}
}

// hexJumpPointerUnderCursor interpreta los 2 o 4 bytes bajo el cursor del Hexdump como puntero
// (respetando LoHi/HiLo y displayOffset) y salta a esa dirección guardando el origen en la pila (J).
func (g *guiAppState) hexJumpPointerUnderCursor() bool {
	if g.img == nil || !g.hexEnsureSelection() {
		return false
	}
	cur := g.hexSelEnd
	ptrSize := g.hexStep()
	if ptrSize != 2 && ptrSize != 4 {
		if g.img.TotalBytes() > 0x10000 {
			ptrSize = 4
		} else {
			ptrSize = 2
		}
	}
	raw, err := g.img.Read(cur, ptrSize)
	if err != nil || len(raw) < ptrSize {
		g.actualizarTituloYEstado(tr("st_hex_ptr_invalid", "Puntero fuera de rango bajo el cursor."))
		return false
	}
	var target uint64
	if ptrSize == 2 {
		if g.viewBigEnd {
			target = uint64(binary.BigEndian.Uint16(raw))
		} else {
			target = uint64(binary.LittleEndian.Uint16(raw))
		}
	} else {
		if g.viewBigEnd {
			target = uint64(binary.BigEndian.Uint32(raw))
		} else {
			target = uint64(binary.LittleEndian.Uint32(raw))
		}
	}

	// Resolver displayOffset o dirección base de segmento si el puntero es absoluto
	resolved := target
	if !g.hexAddrReadable(resolved, 1) && g.displayOffset > 0 && resolved >= g.displayOffset {
		cand := resolved - g.displayOffset
		if g.hexAddrReadable(cand, 1) {
			resolved = cand
		}
	}
	if !g.hexAddrReadable(resolved, 1) {
		orig := g.hexOriginAddr()
		if g.hexAddrReadable(orig+resolved, 1) {
			resolved = orig + resolved
		}
	}
	if !g.hexAddrReadable(resolved, 1) {
		g.actualizarTituloYEstado(fmt.Sprintf(tr("st_hex_ptr_oob", "Puntero 0x%X fuera del rango del binario."), target))
		return false
	}

	g.hexPushJump(cur)
	g.hexCentrarEnDireccion(resolved, resolved)
	g.hexSincronizarValorSeleccionado()
	if g.canvas != 0 {
		fnInvalidateRect.Call(uintptr(g.canvas), 0, 0)
	}
	g.actualizarTituloYEstado(fmt.Sprintf(tr("st_hex_ptr_jump", "Salto a puntero: 0x%06X -> 0x%06X (Alt+← volver)"), cur, resolved))
	return true
}

// hexJumpBack vuelve a la dirección anterior en la pila de saltos (Alt+←).
func (g *guiAppState) hexJumpBack() bool {
	if g.img == nil || len(g.hexJumpStack) == 0 {
		g.actualizarTituloYEstado(tr("st_hex_jump_empty", "Historial de saltos vacío."))
		return false
	}
	prev := g.hexJumpStack[len(g.hexJumpStack)-1]
	g.hexJumpStack = g.hexJumpStack[:len(g.hexJumpStack)-1]
	g.hexCentrarEnDireccion(prev, prev)
	g.hexSincronizarValorSeleccionado()
	if g.canvas != 0 {
		fnInvalidateRect.Call(uintptr(g.canvas), 0, 0)
	}
	g.actualizarTituloYEstado(fmt.Sprintf(tr("st_hex_jump_back", "Regreso a 0x%06X (%d en historial)"), prev, len(g.hexJumpStack)))
	return true
}

// hexToggleCellBars activa/desactiva las barras horizontales dentro de cada celda del Hexdump (B).
func (g *guiAppState) hexToggleCellBars() {
	g.hexCellBars = !g.hexCellBars
	if g.canvas != 0 {
		fnInvalidateRect.Call(uintptr(g.canvas), 0, 0)
	}
	if g.hexCellBars {
		g.actualizarTituloYEstado(tr("st_hex_bars_on", "Hexdump: modo Bargraph por celda ON (B)"))
	} else {
		g.actualizarTituloYEstado(tr("st_hex_bars_off", "Hexdump: modo Bargraph por celda OFF (B)"))
	}
}

// hexToggleLegend activa/desactiva la leyenda de 8 categorías del minimapa Hexdump (L).
func (g *guiAppState) hexToggleLegend() {
	g.hexShowLegend = !g.hexShowLegend
	if g.canvas != 0 {
		fnInvalidateRect.Call(uintptr(g.canvas), 0, 0)
	}
	if g.hexShowLegend {
		g.actualizarTituloYEstado(tr("st_hex_leg_on", "Leyenda de minimapa (8 categorías): ON (L)"))
	} else {
		g.actualizarTituloYEstado(tr("st_hex_leg_off", "Leyenda de minimapa (8 categorías): OFF (L)"))
	}
}
