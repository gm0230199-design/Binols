//go:build windows

// Pro ECU calibration tools for Binols 7.2.2:
//   - Smooth (2D Gaussian / 1D weighted smoothing with atomic Undo/Redo)
//   - Interpolate (bilinear 2D / linear 1D interpolation with atomic Undo/Redo)
//   - Preflight safety validator before disk save (A2L Lower/Upper bounds check)
//   - Portable Diff Patch (.json) export & apply with atomic Undo/Redo
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package main

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"binols"
)

type diffPatchEntry struct {
	Addr uint64 `json:"addr"`
	Orig byte   `json:"orig"`
	Mod  byte   `json:"mod"`
}

type diffPatchFile struct {
	Version   string           `json:"version"`
	SourceBin string           `json:"source_bin"`
	TotalDiff int              `json:"total_diff"`
	Entries   []diffPatchEntry `json:"entries"`
}

// suavizarSeleccion aplica un filtro suavizador 2D/1D a la selección activa del mapa
// (evita picos bruscos que pueden provocar detonación o sobrepresión).
func (g *guiAppState) suavizarSeleccion() {
	if g.ecu == nil || g.img == nil || g.selCharIdx < 0 {
		return
	}
	_, c, ok := g.offsetCeldaSeleccionada()
	if !ok {
		return
	}
	r0, c0, r1, c1 := g.rango2DSeleccionado()
	rows, cols := g.gridRows, g.gridCols
	if rows <= 0 || cols <= 0 {
		return
	}
	sz := c.Format.Tamano()
	readGrid := func(r, col int) (float64, bool) {
		if r < 0 || r >= rows || col < 0 || col >= cols {
			return 0, false
		}
		a, _, okA := g.offsetCeldaEn(r, col)
		if !okA {
			return 0, false
		}
		v, err := binols.LeerValor(g.img, a, c.Format, c.ByteOrder, sz)
		if err != nil {
			return 0, false
		}
		return float64(v.Entero), true
	}

	type targetCell struct {
		addr uint64
		val  int64
	}
	targets := make([]targetCell, 0, (r1-r0+1)*(c1-c0+1))
	for r := r0; r <= r1; r++ {
		for col := c0; col <= c1; col++ {
			a, _, okA := g.offsetCeldaEn(r, col)
			if !okA {
				continue
			}
			center, okC := readGrid(r, col)
			if !okC {
				continue
			}
			sum := center * 4.0
			wSum := 4.0
			neighbors := [][3]int{
				{-1, 0, 2}, {1, 0, 2}, {0, -1, 2}, {0, 1, 2},
				{-1, -1, 1}, {-1, 1, 1}, {1, -1, 1}, {1, 1, 1},
			}
			for _, nb := range neighbors {
				if nv, okN := readGrid(r+nb[0], col+nb[1]); okN {
					w := float64(nb[2])
					sum += nv * w
					wSum += w
				}
			}
			targets = append(targets, targetCell{
				addr: a,
				val:  clampRawForFormat(c.Format, sum/wSum),
			})
		}
	}
	if len(targets) == 0 {
		return
	}
	patches := make([]editPatch, 0, len(targets))
	for _, tc := range targets {
		antes, err := g.img.Read(tc.addr, sz)
		if err != nil {
			continue
		}
		if err := binols.EscribirValor(g.img, tc.addr, c.Format, c.ByteOrder, tc.val); err != nil {
			continue
		}
		despues, err := g.img.Read(tc.addr, sz)
		if err != nil {
			continue
		}
		patches = append(patches, editPatch{addr: tc.addr, antes: antes, despues: despues})
	}
	if len(patches) == 0 {
		return
	}
	desc := fmt.Sprintf("Smooth %s [%d,%d..%d,%d] (%d)", c.Nombre, r0, c0, r1, c1, len(patches))
	g.registrarEdicionPatches(patches, desc)
	g.dirty = true
	g.sincronizarValorCeldaSeleccionada()
	if g.canvas != 0 {
		fnInvalidateRect.Call(uintptr(g.canvas), 0, 0)
	}
	g.actualizarTituloYEstado(fmt.Sprintf(tr("st_edited_range", "%s [%d,%d..%d,%d] (%d celdas editadas en memoria)"), c.Nombre, r0, c0, r1, c1, len(patches)))
}

// interpolarSeleccion aplica interpolación bilineal (2D) o lineal (1D)
// usando las esquinas/extremos del bloque seleccionado.
func (g *guiAppState) interpolarSeleccion() {
	if g.ecu == nil || g.img == nil || g.selCharIdx < 0 {
		return
	}
	_, c, ok := g.offsetCeldaSeleccionada()
	if !ok {
		return
	}
	r0, c0, r1, c1 := g.rango2DSeleccionado()
	if r0 == r1 && c0 == c1 {
		return
	}
	sz := c.Format.Tamano()
	readCorner := func(r, col int) (float64, bool) {
		a, _, okA := g.offsetCeldaEn(r, col)
		if !okA {
			return 0, false
		}
		v, err := binols.LeerValor(g.img, a, c.Format, c.ByteOrder, sz)
		if err != nil {
			return 0, false
		}
		return float64(v.Entero), true
	}
	v00, ok00 := readCorner(r0, c0)
	v01, ok01 := readCorner(r0, c1)
	v10, ok10 := readCorner(r1, c0)
	v11, ok11 := readCorner(r1, c1)
	if !ok00 || !ok01 || !ok10 || !ok11 {
		return
	}
	patches := make([]editPatch, 0, (r1-r0+1)*(c1-c0+1))
	for r := r0; r <= r1; r++ {
		ty := 0.0
		if r1 > r0 {
			ty = float64(r-r0) / float64(r1-r0)
		}
		for col := c0; col <= c1; col++ {
			tx := 0.0
			if c1 > c0 {
				tx = float64(col-c0) / float64(c1-c0)
			}
			top := v00*(1-tx) + v01*tx
			bot := v10*(1-tx) + v11*tx
			interp := top*(1-ty) + bot*ty
			a, _, okA := g.offsetCeldaEn(r, col)
			if !okA {
				continue
			}
			antes, err := g.img.Read(a, sz)
			if err != nil {
				continue
			}
			nuevo := clampRawForFormat(c.Format, interp)
			if err := binols.EscribirValor(g.img, a, c.Format, c.ByteOrder, nuevo); err != nil {
				continue
			}
			despues, err := g.img.Read(a, sz)
			if err != nil {
				continue
			}
			patches = append(patches, editPatch{addr: a, antes: antes, despues: despues})
		}
	}
	if len(patches) == 0 {
		return
	}
	desc := fmt.Sprintf("Interpolate %s [%d,%d..%d,%d] (%d)", c.Nombre, r0, c0, r1, c1, len(patches))
	g.registrarEdicionPatches(patches, desc)
	g.dirty = true
	g.sincronizarValorCeldaSeleccionada()
	if g.canvas != 0 {
		fnInvalidateRect.Call(uintptr(g.canvas), 0, 0)
	}
	g.actualizarTituloYEstado(fmt.Sprintf(tr("st_edited_range", "%s [%d,%d..%d,%d] (%d celdas editadas en memoria)"), c.Nombre, r0, c0, r1, c1, len(patches)))
}

// parsearRampaProgresiva analiza expresiones de rampa estilo calibración pro:
//   - "0%..+10%" (porcentaje progresivo)
//   - "+0..+50"   (incremento progresivo)
//   - "=100..200" o "100..200" (valor objetivo progresivo)
//   - Sufijo opcional ":x" / ":c" (por columnas), ":y" / ":r" (por filas), ":2d" (diagonal 2D).
func parsearRampaProgresiva(rawStr string) (startExpr, endExpr, mode string, ok bool) {
	s := strings.TrimSpace(rawStr)
	if !strings.Contains(s, "..") {
		return "", "", "", false
	}
	mode = "auto"
	if idx := strings.LastIndexByte(s, ':'); idx > 0 {
		suf := strings.ToLower(strings.TrimSpace(s[idx+1:]))
		switch suf {
		case "x", "c", "col", "cols":
			mode = "x"
			s = strings.TrimSpace(s[:idx])
		case "y", "r", "row", "rows":
			mode = "y"
			s = strings.TrimSpace(s[:idx])
		case "2d", "xy", "diag":
			mode = "2d"
			s = strings.TrimSpace(s[:idx])
		}
	}
	parts := strings.Split(s, "..")
	if len(parts) != 2 {
		return "", "", "", false
	}
	a := strings.TrimSpace(parts[0])
	b := strings.TrimSpace(parts[1])
	if a == "" || b == "" {
		return "", "", "", false
	}
	// Si empieza con "=" y la parte derecha no tiene prefijo, propagar "="
	if strings.HasPrefix(a, "=") && !strings.HasPrefix(b, "=") && !strings.HasPrefix(b, "+") && !strings.HasPrefix(b, "*") && !strings.HasPrefix(b, "/") && !strings.HasSuffix(b, "%") {
		b = "=" + b
	}
	return a, b, mode, true
}

// aplicarRampaProgresiva aplica una rampa lineal/2D progresiva sobre la selección activa,
// respetando el modo Phys (si está activo con COMPU_METHOD) y registrando un Undo atómico.
func (g *guiAppState) aplicarRampaProgresiva(startExpr, endExpr, mode string) bool {
	if g.ecu == nil || g.img == nil || g.selCharIdx < 0 {
		return false
	}
	_, c, ok := g.offsetCeldaSeleccionada()
	if !ok {
		return false
	}
	cm, usePhys := g.compuMethodActivo(c)
	evalFmt := c.Format
	if usePhys {
		evalFmt = binols.FormatFloat
	}
	if _, okA := evaluarExpresionCeldaWinOLS(startExpr, 100.0, evalFmt); !okA {
		return false
	}
	if _, okB := evaluarExpresionCeldaWinOLS(endExpr, 100.0, evalFmt); !okB {
		return false
	}

	r0, c0, r1, c1 := g.rango2DSeleccionado()
	sz := c.Format.Tamano()
	patches := make([]editPatch, 0, (r1-r0+1)*(c1-c0+1))

	for r := r0; r <= r1; r++ {
		ty := 0.0
		if r1 > r0 {
			ty = float64(r-r0) / float64(r1-r0)
		}
		for col := c0; col <= c1; col++ {
			tx := 0.0
			if c1 > c0 {
				tx = float64(col-c0) / float64(c1-c0)
			}
			var t float64
			switch mode {
			case "x":
				t = tx
			case "y":
				t = ty
			case "2d":
				t = 0.5 * (tx + ty)
			default:
				if r1 == r0 {
					t = tx
				} else if c1 == c0 {
					t = ty
				} else {
					t = 0.5 * (tx + ty)
				}
			}

			addr, _, okA := g.offsetCeldaEn(r, col)
			if !okA {
				continue
			}
			curRaw := 0.0
			if vCur, errR := binols.LeerValor(g.img, addr, c.Format, c.ByteOrder, sz); errR == nil {
				if vCur.Kind == binols.ValorReal {
					curRaw = vCur.Real
				} else {
					curRaw = float64(vCur.Entero)
				}
			}
			curVal := curRaw
			if usePhys {
				curVal = cm.AValorFisico(curRaw)
			}
			vStart, ok1 := evaluarExpresionCeldaWinOLS(startExpr, curVal, evalFmt)
			vEnd, ok2 := evaluarExpresionCeldaWinOLS(endExpr, curVal, evalFmt)
			if !ok1 || !ok2 {
				continue
			}
			target := vStart*(1.0-t) + vEnd*t
			targetRaw := target
			if usePhys {
				targetRaw = cm.AValorCrudo(target)
			}
			antes, err := g.img.Read(addr, sz)
			if err != nil {
				continue
			}
			if _, err := escribirCeldaConFormato(g.img, addr, c.Format, c.ByteOrder, targetRaw); err != nil {
				continue
			}
			despues, err := g.img.Read(addr, sz)
			if err != nil {
				continue
			}
			patches = append(patches, editPatch{addr: addr, antes: antes, despues: despues})
		}
	}
	if len(patches) == 0 {
		return false
	}
	desc := fmt.Sprintf("Ramp %s %s..%s [%d,%d..%d,%d] (%d)", c.Nombre, startExpr, endExpr, r0, c0, r1, c1, len(patches))
	g.lastEditOp = lastEditAction{Kind: "ramp", RampStart: startExpr, RampEnd: endExpr, RampMode: mode}
	g.registrarEdicionPatches(patches, desc)
	g.dirty = true
	g.sincronizarValorCeldaSeleccionada()
	if g.tabActiva <= 3 && g.canvas != 0 {
		fnInvalidateRect.Call(uintptr(g.canvas), 0, 0)
	} else {
		g.mostrarSeleccion()
	}
	g.actualizarTituloYEstado(fmt.Sprintf(tr("st_ramp_applied", "Rampa %s..%s aplicada a %s (%d celdas)"), startExpr, endExpr, c.Nombre, len(patches)))
	return true
}

// iniciarRampaProgresivaUI prepara el cuadro Valor celda con una rampa ejemplo seleccionada.
func (g *guiAppState) iniciarRampaProgresivaUI() {
	if g.ecu == nil || g.img == nil || g.selCharIdx < 0 {
		g.actualizarTituloYEstado(tr("st_select_char", "Select a characteristic with definition and binary loaded."))
		return
	}
	if g.edtValor != 0 {
		setCtrlText(g.edtValor, "0%..+10%")
		fnSetFocus.Call(uintptr(g.edtValor))
		fnSendMessageW.Call(uintptr(g.edtValor), gEMSetSel, 0, ^uintptr(0))
	}
	g.actualizarTituloYEstado(tr("st_ramp_hint", "Escribe una rampa (ej. 0%..+10%, +0..+50, =100..200) y pulsa Enter."))
}

// restaurarMapaCompletoOriginal revierte todas las celdas del mapa activo a sus bytes originales
// en g.imgOrig con una única entrada atómica en Undo/Redo.
func (g *guiAppState) restaurarMapaCompletoOriginal() {
	if g.ecu == nil || g.img == nil || len(g.imgOrig) == 0 || g.selCharIdx < 0 || g.selCharIdx >= len(g.ecu.Caracteristicas) {
		g.actualizarTituloYEstado(tr("st_select_char", "Select a characteristic with definition and binary loaded."))
		return
	}
	c := &g.ecu.Caracteristicas[g.selCharIdx]
	if c.Address == nil {
		return
	}
	off, ok := g.ecu.ResolverDireccion(g.img, *c.Address)
	if !ok {
		return
	}
	totalCells := 1
	for _, dim := range c.Dims {
		if dim > 0 {
			totalCells *= dim
		}
	}
	sz := c.Format.Tamano()
	totalBytes := totalCells * sz
	if totalBytes <= 0 {
		return
	}
	base := uint64(0)
	if len(g.img.Segmentos) > 0 {
		base = g.img.Segmentos[0].Inicio
	}
	if off < base || int(off-base)+totalBytes > len(g.imgOrig) {
		return
	}
	rel := int(off - base)
	antes, err := g.img.Read(off, totalBytes)
	if err != nil || len(antes) != totalBytes {
		return
	}
	origSlice := append([]byte(nil), g.imgOrig[rel:rel+totalBytes]...)
	changed := 0
	for i := range antes {
		if antes[i] != origSlice[i] {
			changed++
		}
	}
	if changed == 0 {
		g.actualizarTituloYEstado(fmt.Sprintf(tr("st_map_already_orig", "%s ya coincide con el original (0 bytes modificados)"), c.Nombre))
		return
	}
	if err := g.img.Write(off, origSlice); err != nil {
		return
	}
	g.registrarEdicionPatches([]editPatch{{addr: off, antes: antes, despues: origSlice}},
		fmt.Sprintf("Revert Map %s (%d B)", c.Nombre, changed))
	g.sincronizarValorCeldaSeleccionada()
	if g.tabActiva <= 3 && g.canvas != 0 {
		fnInvalidateRect.Call(uintptr(g.canvas), 0, 0)
	} else {
		g.mostrarSeleccion()
	}
	g.actualizarTituloYEstado(fmt.Sprintf(tr("st_map_reverted", "Mapa completo %s revertido al original (%d bytes restaurados)"), c.Nombre, changed))
}

// verificarPreflightGuardado comprueba si existen celdas fuera de límites A2L (Lower/Upper)
// en las características modificadas antes de escribir a disco.
func (g *guiAppState) verificarPreflightGuardado() int {
	if g.ecu == nil || g.img == nil {
		return 0
	}
	oob := 0
	for _, c := range g.ecu.Caracteristicas {
		if c.Address == nil || (c.Lower == nil && c.Upper == nil) {
			continue
		}
		off, ok := g.ecu.ResolverDireccion(g.img, *c.Address)
		if !ok {
			continue
		}
		sz := c.Format.Tamano()
		total := 1
		for _, d := range c.Dims {
			if d > 0 {
				total *= d
			}
		}
		if total > 512 {
			total = 512
		}
		var cm *binols.CompuMethod
		if m, okCM := g.ecu.CompuMethods[c.Conversion]; okCM {
			mc := m
			cm = &mc
		}
		for i := 0; i < total; i++ {
			v, err := binols.LeerValor(g.img, off+uint64(i*sz), c.Format, c.ByteOrder, sz)
			if err != nil {
				break
			}
			val := float64(v.Entero)
			if cm != nil {
				val = cm.AValorFisico(val)
			}
			if math.IsNaN(val) || math.IsInf(val, 0) {
				oob++
				continue
			}
			if c.Lower != nil && val < *c.Lower-1e-4 {
				oob++
			} else if c.Upper != nil && val > *c.Upper+1e-4 {
				oob++
			}
		}
	}
	return oob
}

// exportarParcheDiffJSON guarda todas las diferencias byte a byte (ORI vs MOD)
// en un archivo JSON portable y reproducible.
func (g *guiAppState) exportarParcheDiffJSON() {
	if g.img == nil || len(g.imgOrig) == 0 {
		g.actualizarTituloYEstado(tr("st_no_bin", "No hay binario cargado para guardar."))
		return
	}
	cur := g.img.ABin()
	base := uint64(0)
	if len(g.img.Segmentos) > 0 {
		base = g.img.Segmentos[0].Inicio
	}
	n := len(cur)
	if len(g.imgOrig) < n {
		n = len(g.imgOrig)
	}
	entries := make([]diffPatchEntry, 0, 64)
	for i := 0; i < n; i++ {
		if cur[i] != g.imgOrig[i] {
			entries = append(entries, diffPatchEntry{
				Addr: base + uint64(i),
				Orig: g.imgOrig[i],
				Mod:  cur[i],
			})
		}
	}
	if len(entries) == 0 {
		g.actualizarTituloYEstado(fmt.Sprintf(tr("st_diff_bytes", "Diff: %d byte(s) modificados respecto al original"), 0))
		return
	}
	defName := "binols_diff.patch.json"
	if g.binPath != "" {
		defName = strings.TrimSuffix(filepath.Base(g.binPath), filepath.Ext(g.binPath)) + ".patch.json"
	}
	flt := makeFilterUTF16("Diff Patch JSON (*.json)", "*.json", tr("flt_all", "All Files (*.*)"), "*.*")
	dst, ok := dialogGuardarArchivo(g.hwnd, tr("exp_patch", "Export Diff Patch (.json)..."), defName, flt)
	if !ok {
		return
	}
	if !strings.EqualFold(filepath.Ext(dst), ".json") {
		dst += ".json"
	}
	pf := diffPatchFile{
		Version:   "binols-patch-1.0",
		SourceBin: filepath.Base(g.binPath),
		TotalDiff: len(entries),
		Entries:   entries,
	}
	raw, err := json.MarshalIndent(pf, "", "  ")
	if err != nil {
		return
	}
	if err := os.WriteFile(dst, raw, 0644); err != nil {
		return
	}
	g.actualizarTituloYEstado(fmt.Sprintf(tr("st_diff_bytes", "Diff: %d byte(s) modificados respecto al original"), len(entries)))
}

// aplicarParcheDiffJSON importa un parche JSON de diferencias y lo aplica al binario
// en memoria con soporte completo de Undo/Redo.
func (g *guiAppState) aplicarParcheDiffJSON() {
	if g.img == nil {
		g.actualizarTituloYEstado(tr("st_no_bin", "No hay binario cargado para guardar."))
		return
	}
	flt := makeFilterUTF16("Diff Patch JSON (*.json)", "*.json", tr("flt_all", "All Files (*.*)"), "*.*")
	src, ok := dialogAbrirArchivo(g.hwnd, tr("imp_patch", "Apply Diff Patch (.json)..."), flt)
	if !ok {
		return
	}
	raw, err := os.ReadFile(src)
	if err != nil {
		return
	}
	var pf diffPatchFile
	if err := json.Unmarshal(raw, &pf); err != nil || len(pf.Entries) == 0 {
		return
	}
	patches := make([]editPatch, 0, len(pf.Entries))
	for _, e := range pf.Entries {
		antes, errR := g.img.Read(e.Addr, 1)
		if errR != nil {
			continue
		}
		if errW := g.img.Write(e.Addr, []byte{e.Mod}); errW != nil {
			continue
		}
		patches = append(patches, editPatch{addr: e.Addr, antes: antes, despues: []byte{e.Mod}})
	}
	if len(patches) == 0 {
		return
	}
	g.registrarEdicionPatches(patches, fmt.Sprintf("Patch %s (%d B)", filepath.Base(src), len(patches)))
	g.dirty = true
	g.sincronizarValorCeldaSeleccionada()
	if g.canvas != 0 {
		fnInvalidateRect.Call(uintptr(g.canvas), 0, 0)
	}
	g.actualizarTituloYEstado(fmt.Sprintf(tr("st_diff_bytes", "Diff: %d byte(s) modificados respecto al original"), len(patches)))
}
