// Pure-Go Cross-Platform Interactive BGRA GUI Workspace for Binols 7.2.2 (N12 / Punto 8).
// Renders a complete dark automotive calibration workspace (Explorer, 2D Table Heatmap,
// 2D Curve Chart, Hexdump & Project Summary) directly to a 32-bit BGRA framebuffer with
// mouse/keyboard interaction, zero CGO and zero external GUI toolkits.
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package ui

import (
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// CrossMapEntry describe un mapa calibrable ligero cargado para el visor multiplataforma.
type CrossMapEntry struct {
	Name    string
	Address uint64
	Rows    int
	Cols    int
	Bits    int
	BigEnd  bool
}

// CrossPlatformApp encapsula el estado interactivo del workspace BGRA portable (Linux/macOS/CI).
type CrossPlatformApp struct {
	Title       string
	BinPath     string
	A2LPath     string
	Raw         []byte
	Maps        []CrossMapEntry
	SelectedMap int
	MapScroll   int
	ActiveTab   int // 0=Tabla 2D, 1=Gráfica 2D, 2=Hexdump, 3=Resumen
	SelRow      int
	SelCol      int
	HexScroll   int
	Width       int
	Height      int
	Theme       Theme
	Status      string
	BackendName string
	Closed      bool
}

// NewCrossPlatformApp crea la aplicación BGRA portable y carga opcionalmente un .a2l y .bin.
func NewCrossPlatformApp(title, a2lPath, binPath string) *CrossPlatformApp {
	if strings.TrimSpace(title) == "" {
		title = "Binols 7.2.2"
	}
	app := &CrossPlatformApp{
		Title:   title,
		A2LPath: a2lPath,
		BinPath: binPath,
		Width:   1280,
		Height:  800,
		Theme:   DefaultTheme(),
		Status:  "Ready (Pure-Go BGRA Cross-Platform Workspace)",
	}
	if binPath != "" {
		if raw, err := os.ReadFile(binPath); err == nil {
			app.Raw = raw
		}
	}
	if a2lPath != "" {
		if rawA2L, err := os.ReadFile(a2lPath); err == nil {
			app.Maps = parseQuickA2LMaps(string(rawA2L))
		}
	}
	if len(app.Maps) == 0 && len(app.Raw) > 0 {
		// Crear entrada base de inspección cuando se abre solo un .bin
		rows, cols := 8, 8
		if len(app.Raw) < rows*cols*2 {
			rows, cols = 4, 4
		}
		app.Maps = []CrossMapEntry{{
			Name:    filepath.Base(binPath),
			Address: 0,
			Rows:    rows,
			Cols:    cols,
			Bits:    16,
		}}
	}
	if len(app.Raw) == 0 {
		app.ActiveTab = 3 // Resumen / Welcome si no hay archivo cargado
	}
	return app
}

func parseQuickA2LMaps(src string) []CrossMapEntry {
	var out []CrossMapEntry
	lines := strings.Split(src, "\n")
	for i := 0; i < len(lines); i++ {
		l := strings.TrimSpace(lines[i])
		if !strings.HasPrefix(strings.ToUpper(l), "/BEGIN CHARACTERISTIC") {
			continue
		}
		fields := strings.Fields(l)
		name := ""
		var addr uint64
		hasAddr := false
		rows, cols := 1, 1
		bits := 16
		// Escanear bloque hasta /END CHARACTERISTIC
		var tokens []string
		if len(fields) > 2 {
			tokens = append(tokens, fields[2:]...)
		}
		for j := i + 1; j < len(lines) && j < i+40; j++ {
			sub := strings.TrimSpace(lines[j])
			up := strings.ToUpper(sub)
			if strings.HasPrefix(up, "/END CHARACTERISTIC") {
				i = j
				break
			}
			if strings.HasPrefix(up, "MATRIX_DIM") {
				mf := strings.Fields(sub)
				if len(mf) >= 3 {
					if c, err := strconv.Atoi(mf[1]); err == nil && c > 0 {
						cols = c
					}
					if r, err := strconv.Atoi(mf[2]); err == nil && r > 0 {
						rows = r
					}
				}
				continue
			}
			if strings.Contains(up, "UBYTE") || strings.Contains(up, "SBYTE") {
				bits = 8
			} else if strings.Contains(up, "ULONG") || strings.Contains(up, "SLONG") || strings.Contains(up, "FLOAT") {
				bits = 32
			}
			if len(tokens) < 8 {
				tokens = append(tokens, strings.Fields(sub)...)
			}
		}
		if len(tokens) > 0 {
			name = strings.Trim(tokens[0], "\"")
		}
		for _, tok := range tokens {
			if strings.HasPrefix(tok, "0x") || strings.HasPrefix(tok, "0X") {
				if v, err := strconv.ParseUint(tok[2:], 16, 64); err == nil {
					addr = v
					hasAddr = true
					break
				}
			}
		}
		if name != "" && hasAddr {
			out = append(out, CrossMapEntry{
				Name:    name,
				Address: addr,
				Rows:    rows,
				Cols:    cols,
				Bits:    bits,
			})
		}
	}
	return out
}

func (a *CrossPlatformApp) readCell(m CrossMapEntry, r, c int) float64 {
	if len(a.Raw) == 0 || m.Cols <= 0 || m.Rows <= 0 {
		return 0
	}
	step := m.Bits / 8
	if step <= 0 {
		step = 2
	}
	off := int(m.Address) + (r*m.Cols+c)*step
	if off < 0 || off+step > len(a.Raw) {
		return 0
	}
	switch step {
	case 1:
		return float64(a.Raw[off])
	case 4:
		if m.BigEnd {
			return float64(binary.BigEndian.Uint32(a.Raw[off : off+4]))
		}
		return float64(binary.LittleEndian.Uint32(a.Raw[off : off+4]))
	default:
		if m.BigEnd {
			return float64(binary.BigEndian.Uint16(a.Raw[off : off+2]))
		}
		return float64(binary.LittleEndian.Uint16(a.Raw[off : off+2]))
	}
}

func (a *CrossPlatformApp) adjustSelectedCell(delta int) {
	if len(a.Raw) == 0 || a.SelectedMap < 0 || a.SelectedMap >= len(a.Maps) {
		return
	}
	m := a.Maps[a.SelectedMap]
	step := m.Bits / 8
	if step <= 0 {
		step = 2
	}
	off := int(m.Address) + (a.SelRow*m.Cols+a.SelCol)*step
	if off < 0 || off+step > len(a.Raw) {
		return
	}
	switch step {
	case 1:
		v := int(a.Raw[off]) + delta
		if v < 0 {
			v = 0
		}
		if v > 255 {
			v = 255
		}
		a.Raw[off] = byte(v)
	default:
		var cur uint16
		if m.BigEnd {
			cur = binary.BigEndian.Uint16(a.Raw[off : off+2])
		} else {
			cur = binary.LittleEndian.Uint16(a.Raw[off : off+2])
		}
		nv := int(cur) + delta
		if nv < 0 {
			nv = 0
		}
		if nv > 65535 {
			nv = 65535
		}
		if m.BigEnd {
			binary.BigEndian.PutUint16(a.Raw[off:off+2], uint16(nv))
		} else {
			binary.LittleEndian.PutUint16(a.Raw[off:off+2], uint16(nv))
		}
	}
	a.Status = fmt.Sprintf("Edited %s [%d,%d] (%+d)", m.Name, a.SelRow, a.SelCol, delta)
}

// HandleEvent procesa eventos portables de ratón, teclado, rueda y redimensionado.
func (a *CrossPlatformApp) HandleEvent(ev SurfaceEvent) bool {
	switch ev.Kind {
	case EventClose:
		a.Closed = true
		return true
	case EventResize:
		if ev.Width >= 320 && ev.Height >= 240 {
			a.Width = ev.Width
			a.Height = ev.Height
			return true
		}
	case EventKeyDown:
		switch ev.Key {
		case 9, 27: // Esc (X11 keycode 9 o ASCII 27)
			a.Closed = true
			return true
		case 10, '1':
			a.ActiveTab = 0
			return true
		case 11, '2':
			a.ActiveTab = 1
			return true
		case 12, '3':
			a.ActiveTab = 2
			return true
		case 13, '4':
			a.ActiveTab = 3
			return true
		case '+', '=':
			a.adjustSelectedCell(1)
			return true
		case '-', '_':
			a.adjustSelectedCell(-1)
			return true
		case 111: // Up
			if a.SelectedMap > 0 {
				a.SelectedMap--
				return true
			}
		case 116: // Down
			if a.SelectedMap+1 < len(a.Maps) {
				a.SelectedMap++
				return true
			}
		}
	case EventWheel:
		if a.ActiveTab == 2 {
			if ev.Delta > 0 && a.HexScroll > 0 {
				a.HexScroll -= 4
			} else if ev.Delta < 0 {
				a.HexScroll += 4
			}
			if a.HexScroll < 0 {
				a.HexScroll = 0
			}
			return true
		}
		if ev.Delta > 0 && a.MapScroll > 0 {
			a.MapScroll--
			return true
		}
		if ev.Delta < 0 && a.MapScroll+1 < len(a.Maps) {
			a.MapScroll++
			return true
		}
	case EventMouseDown:
		// Pestañas superiores (y: 36..66, x >= 260)
		if ev.Y >= 36 && ev.Y <= 66 && ev.X >= 260 {
			tabW := (a.Width - 270) / 4
			if tabW > 0 {
				idx := (ev.X - 260) / tabW
				if idx >= 0 && idx < 4 {
					a.ActiveTab = idx
					return true
				}
			}
		}
		// Panel izquierdo explorador (x: 8..252, y >= 72)
		if ev.X >= 8 && ev.X <= 252 && ev.Y >= 72 && ev.Y < a.Height-28 {
			row := (ev.Y - 72) / 22
			idx := a.MapScroll + row
			if idx >= 0 && idx < len(a.Maps) {
				a.SelectedMap = idx
				a.SelRow, a.SelCol = 0, 0
				a.Status = fmt.Sprintf("Selected %s @ 0x%X", a.Maps[idx].Name, a.Maps[idx].Address)
				return true
			}
		}
	}
	return false
}

// RenderBGRA dibuja el workspace completo sobre un framebuffer BGRA 32-bit de dimensiones a.Width × a.Height.
func (a *CrossPlatformApp) RenderBGRA() []uint32 {
	w, h := a.Width, a.Height
	if w < 320 {
		w = 320
	}
	if h < 240 {
		h = 240
	}
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	th := a.Theme

	// Fondo general
	fillRect(img, 0, 0, w, h, th.BgCanvas)

	// Barra de título / cabecera superior (0..34)
	fillRect(img, 0, 0, w, 34, th.BgHeader)
	fillRect(img, 0, 33, w, 1, th.BorderStrong)
	hdrTxt := fmt.Sprintf("BINOLS 7.2.2  |  CROSS-PLATFORM BGRA  |  %s", filepath.Base(a.BinPath))
	if a.BinPath == "" {
		hdrTxt = "BINOLS 7.2.2  |  CROSS-PLATFORM BGRA WORKSPACE (CGO_ENABLED=0)"
	}
	drawText(img, 12, 12, hdrTxt, th.TextPrimary, 1)

	// Explorador izquierdo (8..252)
	const leftW = 246
	fillRect(img, 6, 38, leftW, h-70, th.BgSurface)
	strokeRect(img, 6, 38, leftW, h-70, th.BorderSubtle)
	fillRect(img, 6, 38, leftW, 28, th.BgChrome)
	drawText(img, 14, 48, fmt.Sprintf("MAPS (%d)", len(a.Maps)), th.AccentSelect, 1)

	maxVis := (h - 104) / 22
	if maxVis < 1 {
		maxVis = 1
	}
	for i := 0; i < maxVis; i++ {
		idx := a.MapScroll + i
		if idx >= len(a.Maps) {
			break
		}
		m := a.Maps[idx]
		ry := 72 + i*22
		if idx == a.SelectedMap {
			fillRect(img, 8, ry, leftW-4, 20, th.AccentActive)
		}
		lbl := m.Name
		if len(lbl) > 22 {
			lbl = lbl[:21] + "."
		}
		drawText(img, 14, ry+6, fmt.Sprintf("%-22s %05X", lbl, m.Address), th.TextPrimary, 1)
	}

	// Barra de 4 pestañas derecha (x=260, y=38..66)
	mainX := 260
	mainW := w - mainX - 8
	tabNames := [4]string{"[1] 2D TABLE", "[2] 2D CHART", "[3] HEXDUMP", "[4] SUMMARY"}
	tabW := mainW / 4
	for i := 0; i < 4; i++ {
		tx := mainX + i*tabW
		tw := tabW - 4
		bg := th.BgChrome
		tc := th.TextSecondary
		if i == a.ActiveTab {
			bg = th.AccentActive
			tc = th.TextPrimary
		}
		fillRect(img, tx, 38, tw, 28, bg)
		strokeRect(img, tx, 38, tw, 28, th.BorderSubtle)
		drawText(img, tx+10, 48, tabNames[i], tc, 1)
	}

	// Lienzo central
	cx, cy, cw, ch := mainX, 72, mainW, h-104
	fillRect(img, cx, cy, cw, ch, th.BgSurface)
	strokeRect(img, cx, cy, cw, ch, th.BorderSubtle)

	switch a.ActiveTab {
	case 0:
		a.render2DTable(img, cx+8, cy+8, cw-16, ch-16)
	case 1:
		a.render2DChart(img, cx+8, cy+8, cw-16, ch-16)
	case 2:
		a.renderHexdump(img, cx+8, cy+8, cw-16, ch-16)
	default:
		a.renderSummary(img, cx+16, cy+16, cw-32, ch-32)
	}

	// Barra de estado inferior
	fillRect(img, 0, h-26, w, 26, th.BgHeader)
	fillRect(img, 0, h-26, w, 1, th.BorderStrong)
	st := fmt.Sprintf("%s  |  %dx%d  |  %s", a.Status, w, h, a.BackendName)
	drawText(img, 10, h-17, st, th.TextSecondary, 1)

	// Convertir RGBA -> BGRA uint32 (formato X11 ZPixmap LSBFirst & SurfaceBackend)
	bgra := make([]uint32, w*h)
	pix := img.Pix
	for i := 0; i < w*h; i++ {
		r := uint32(pix[i*4+0])
		g := uint32(pix[i*4+1])
		b := uint32(pix[i*4+2])
		al := uint32(pix[i*4+3])
		bgra[i] = (al << 24) | (r << 16) | (g << 8) | b
	}
	return bgra
}

func (a *CrossPlatformApp) render2DTable(img *image.RGBA, x, y, w, h int) {
	if a.SelectedMap < 0 || a.SelectedMap >= len(a.Maps) || len(a.Raw) == 0 {
		drawText(img, x+12, y+16, "NO BINARY LOADED - OPEN A .BIN / .A2L TO INSPECT 2D TABLE", a.Theme.TextMuted, 1)
		return
	}
	m := a.Maps[a.SelectedMap]
	drawText(img, x, y+2, fmt.Sprintf("MAP: %s  @0x%X  (%dx%d, %d-bit)", m.Name, m.Address, m.Rows, m.Cols, m.Bits), a.Theme.AccentSelect, 1)
	rows, cols := m.Rows, m.Cols
	if rows > 20 {
		rows = 20
	}
	if cols > 16 {
		cols = 16
	}
	minV, maxV := math.Inf(1), math.Inf(-1)
	for r := 0; r < rows; r++ {
		for c := 0; c < cols; c++ {
			v := a.readCell(m, r, c)
			if v < minV {
				minV = v
			}
			if v > maxV {
				maxV = v
			}
		}
	}
	span := maxV - minV
	if span < 1e-9 {
		span = 1
	}
	cellW := (w - 48) / maxInt(cols, 1)
	cellH := (h - 36) / maxInt(rows, 1)
	if cellW < 42 {
		cellW = 42
	}
	if cellH < 18 {
		cellH = 18
	}
	if cellH > 32 {
		cellH = 32
	}
	for r := 0; r < rows; r++ {
		ry := y + 24 + r*cellH
		if ry+cellH > y+h {
			break
		}
		drawText(img, x, ry+cellH/2-3, fmt.Sprintf("R%02d", r), a.Theme.TextMuted, 1)
		for c := 0; c < cols; c++ {
			cx := x + 36 + c*cellW
			if cx+cellW > x+w {
				break
			}
			v := a.readCell(m, r, c)
			t := (v - minV) / span
			fillRect(img, cx, ry, cellW-2, cellH-2, heatColor(t, a.Theme))
			if r == a.SelRow && c == a.SelCol {
				strokeRect(img, cx, ry, cellW-2, cellH-2, color.RGBA{255, 255, 255, 255})
			}
			drawText(img, cx+4, ry+cellH/2-3, fmt.Sprintf("%.0f", v), color.RGBA{12, 14, 18, 255}, 1)
		}
	}
}

func (a *CrossPlatformApp) render2DChart(img *image.RGBA, x, y, w, h int) {
	if a.SelectedMap < 0 || a.SelectedMap >= len(a.Maps) || len(a.Raw) == 0 {
		drawText(img, x+12, y+16, "NO BINARY LOADED FOR 2D CURVE CHART", a.Theme.TextMuted, 1)
		return
	}
	m := a.Maps[a.SelectedMap]
	drawText(img, x, y+2, fmt.Sprintf("2D CURVES: %s (%dx%d)", m.Name, m.Rows, m.Cols), a.Theme.AccentSelect, 1)
	gx, gy, gw, gh := x+12, y+26, w-24, h-40
	fillRect(img, gx, gy, gw, gh, a.Theme.BgCanvas)
	strokeRect(img, gx, gy, gw, gh, a.Theme.BorderSubtle)
	if m.Cols < 2 {
		return
	}
	minV, maxV := math.Inf(1), math.Inf(-1)
	for r := 0; r < m.Rows; r++ {
		for c := 0; c < m.Cols; c++ {
			v := a.readCell(m, r, c)
			if v < minV {
				minV = v
			}
			if v > maxV {
				maxV = v
			}
		}
	}
	span := maxV - minV
	if span < 1e-9 {
		span = 1
	}
	for r := 0; r < minInt(m.Rows, 12); r++ {
		col := heatColor(float64(r)/float64(maxInt(m.Rows-1, 1)), a.Theme)
		for c := 0; c < m.Cols-1; c++ {
			v0 := (a.readCell(m, r, c) - minV) / span
			v1 := (a.readCell(m, r, c+1) - minV) / span
			x0 := gx + 6 + (c*(gw-12))/(m.Cols-1)
			x1 := gx + 6 + ((c+1)*(gw-12))/(m.Cols-1)
			y0 := gy + gh - 8 - int(v0*float64(gh-16))
			y1 := gy + gh - 8 - int(v1*float64(gh-16))
			drawLine(img, x0, y0, x1, y1, col)
		}
	}
}

func (a *CrossPlatformApp) renderHexdump(img *image.RGBA, x, y, w, h int) {
	if len(a.Raw) == 0 {
		drawText(img, x+12, y+16, "NO BINARY LOADED FOR HEXDUMP", a.Theme.TextMuted, 1)
		return
	}
	drawText(img, x, y+2, fmt.Sprintf("HEXDUMP (%d BYTES)  SCROLL ROW: %d", len(a.Raw), a.HexScroll), a.Theme.AccentSelect, 1)
	rows := (h - 28) / 14
	if rows < 1 {
		rows = 1
	}
	for r := 0; r < rows; r++ {
		base := (a.HexScroll + r) * 16
		if base >= len(a.Raw) {
			break
		}
		var hb strings.Builder
		var ab strings.Builder
		fmt.Fprintf(&hb, "%06X: ", base)
		for c := 0; c < 16; c++ {
			if base+c < len(a.Raw) {
				b := a.Raw[base+c]
				fmt.Fprintf(&hb, "%02X ", b)
				if b >= 32 && b < 127 {
					ab.WriteByte(b)
				} else {
					ab.WriteByte('.')
				}
			} else {
				hb.WriteString("   ")
				ab.WriteByte(' ')
			}
		}
		drawText(img, x+4, y+22+r*14, hb.String()+" | "+ab.String(), a.Theme.TextPrimary, 1)
	}
}

func (a *CrossPlatformApp) renderSummary(img *image.RGBA, x, y, w, h int) {
	fillRect(img, x, y, w, 92, a.Theme.BgChrome)
	fillRect(img, x, y, 4, 92, a.Theme.AccentSelect)
	strokeRect(img, x, y, w, 92, a.Theme.BorderStrong)
	drawText(img, x+16, y+14, "BINOLS 7.2.2 - CROSS-PLATFORM PURE-GO WORKSPACE", a.Theme.TextPrimary, 2)
	drawText(img, x+16, y+44, "ZERO CGO  |  ZERO QT/GTK/DLLS  |  32-BIT BGRA DIRECT FRAMEBUFFER", a.Theme.TextSecondary, 1)
	drawText(img, x+16, y+64, fmt.Sprintf("BACKEND: %s", a.BackendName), a.Theme.AccentSelect, 1)

	info := []string{
		fmt.Sprintf("BINARY FILE : %s (%d bytes)", a.BinPath, len(a.Raw)),
		fmt.Sprintf("A2L PROJECT : %s (%d maps loaded)", a.A2LPath, len(a.Maps)),
		"SHORTCUTS   : [1] 2D Table  [2] 2D Chart  [3] Hexdump  [4] Summary  [+/-] Edit Cell  [Esc] Quit",
	}
	for i, line := range info {
		drawText(img, x+8, y+116+i*22, line, a.Theme.TextPrimary, 1)
	}
}

// RunLoop ejecuta el bucle interactivo portable sobre cualquier SurfaceBackend (X11/macOS/Headless).
func (a *CrossPlatformApp) RunLoop(be SurfaceBackend, autoCloseMs int) error {
	if be == nil {
		be = NewHeadlessSurfaceBackend()
	}
	a.BackendName = be.BackendName()
	if err := be.Open(a.Title, a.Width, a.Height); err != nil {
		return err
	}
	defer be.Close()

	if err := be.PresentBGRA(a.Width, a.Height, a.RenderBGRA()); err != nil {
		return err
	}
	deadline := time.Time{}
	if autoCloseMs > 0 {
		deadline = time.Now().Add(time.Duration(autoCloseMs) * time.Millisecond)
	}
	for !a.Closed {
		if !deadline.IsZero() && time.Now().After(deadline) {
			break
		}
		ev, ok := be.PollEvent()
		if ok {
			if a.HandleEvent(ev) && !a.Closed {
				if err := be.PresentBGRA(a.Width, a.Height, a.RenderBGRA()); err != nil {
					return err
				}
			}
		} else {
			if autoCloseMs <= 0 && strings.Contains(a.BackendName, "Headless") {
				// En modo estrictamente headless sin autoCloseMs, presentar 1 frame limpio y salir sin colgarse
				break
			}
			time.Sleep(16 * time.Millisecond)
		}
	}
	return nil
}
