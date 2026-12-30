// Potential ECU map detector for raw binary dumps (without A2L/XDF).
// Combines:
//   1) Bosch II 16-bit axis-header recognition ([dimX, dimY, axisX..., axisY..., data...])
//      supporting real non-square matrices (e.g. 16x15, 13x20, 12x16, 20x16, 8x8) in LoHi/HiLo
//      with real monotonic X/Y axes extracted automatically.
//   2) Statistical 16-bit & 8-bit smoothness fallback for headerless maps.
// Pure Go standard library, zero external dependencies.
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package binols

import (
	"encoding/binary"
	"fmt"
	"math"
	"sort"
	"strings"
)

// DetectarMapasPotenciales escanea una imagen binaria cruda en busca de:
//   - Mapas con cabecera de ejes Bosch II 16-bit (tamaños reales 4..32 x 4..32 con ejes X/Y monotónicos)
//   - Mapas estadísticos 16-bit suaves sin cabecera
// Devuelve un modelo *Ecu ordenado por tamaño de matriz (mayor primero, estilo WinOLS 5).
func DetectarMapasPotenciales(img *MemoryImage, nombreBin string, maxMapas int) *Ecu {
	return DetectarMapasPotencialesConMotor(img, nombreBin, maxMapas, nil)
}

// DetectarMapasPotencialesConMotor ejecuta la detección de mapas potenciales y, si eng != nil,
// clasifica automáticamente cada mapa candidato con EvaluateWithEnsemble (reglas + red neuronal + LoRA),
// garantizando 0 regresiones: solo etiqueta mapas con confianza >= 58% fuera de región OOD.
func DetectarMapasPotencialesConMotor(img *MemoryImage, nombreBin string, maxMapas int, eng *NeuralEngine) *Ecu {
	if maxMapas <= 0 {
		maxMapas = 512
	}
	ecu := &Ecu{
		Nombre:       fmt.Sprintf("%s (Potential Maps)", nombreBin),
		CompuMethods: map[string]CompuMethod{},
	}
	if img == nil || img.TotalBytes() < 128 {
		return ecu
	}
	raw := img.ABin()
	perfil := DetectarPerfilECU(raw)
	if perfil.Confianza > 0 {
		ecu.Nombre = fmt.Sprintf("%s — %s", perfil.Resumen(), nombreBin)
	}
	base := uint64(0)
	if len(img.Segmentos) > 0 {
		base = img.Segmentos[0].Inicio
	}
	n := len(raw)
	ocupado := make([]bool, n)
	pt := DetectarTablaPunteros(raw)

	enriquecerPotencial := func(c *Characteristic, dataOff int, bigEnd bool) {
		if len(c.Dims) < 2 {
			return
		}
		r, col := c.Dims[0], c.Dims[1]
		if len(c.AxisX) == 0 && len(c.AxisY) == 0 {
			ay, ax := BuscarEjesCercanos(raw, dataOff, r, col, true, bigEnd)
			if len(ax) == col {
				c.AxisX = ax
			}
			if len(ay) == r {
				c.AxisY = ay
			}
		}
		var tx, ty string
		if len(c.AxisX) == col {
			tipo, unit, esc := ClasificarVectorEjeConPerfil(c.AxisX, perfil)
			if tipo != "Generic Axis" && tipo != "Unknown" {
				c.AxisXName = tipo
				c.AxisXUnit = unit
				c.AxisX = esc
				tx = tipo
			}
		}
		if len(c.AxisY) == r {
			tipo, unit, esc := ClasificarVectorEjeConPerfil(c.AxisY, perfil)
			if tipo != "Generic Axis" && tipo != "Unknown" {
				c.AxisYName = tipo
				c.AxisYUnit = unit
				c.AxisY = esc
				ty = tipo
			}
		}
		// Clasificar medida Z usando los datos crudos del mapa y el perfil de ECU
		if dataOff+r*col*2 <= n {
			mat := make([][]float64, r)
			for i := 0; i < r; i++ {
				mat[i] = make([]float64, col)
				for j := 0; j < col; j++ {
					p := dataOff + (i*col+j)*2
					mat[i][j] = float64(readU16Order(raw[p:p+2], bigEnd))
				}
			}
			tipoZ, unitZ, _, _ := ClasificarMapaZ(mat, tx, ty, perfil)
			if unitZ != "raw" {
				c.Unit = unitZ
				c.Nombre = fmt.Sprintf("%s (%dx%d) [%s]", tipoZ, r, col, unitZ)
			}
		}
	}

	// Fase 1: Escaneo de firmas Bosch 16-bit:
	//   (a) Bosch II contiguo:   [dimX, dimY, axisX[dimX], axisY[dimY], data[dimY*dimX]]
	//   (b) Bosch EDC15/EDC16 intercalado: [dimX, axisX[dimX], dimY, axisY[dimY], data[dimY*dimX]]
	for off := 0; off+32 < n && len(ecu.Caracteristicas) < maxMapas; off += 2 {
		if ocupado[off] {
			continue
		}
		matched := false
		for _, be := range []bool{false, true} {
			if c, dataEnd, ok := detectarBoschII16(raw, off, base, be); ok {
				dataOff := int(*c.Address - base)
				enriquecerPotencial(&c, dataOff, be)
				ecu.Caracteristicas = append(ecu.Caracteristicas, c)
				for k := off; k < dataEnd && k < n; k++ {
					ocupado[k] = true
				}
				off = dataEnd - 2
				matched = true
				break
			}
			if c, dataEnd, ok := detectarBoschInterleaved16(raw, off, base, be); ok {
				dataOff := int(*c.Address - base)
				enriquecerPotencial(&c, dataOff, be)
				ecu.Caracteristicas = append(ecu.Caracteristicas, c)
				for k := off; k < dataEnd && k < n; k++ {
					ocupado[k] = true
				}
				off = dataEnd - 2
				matched = true
				break
			}
		}
		if matched {
			continue
		}
	}

	// Fase 1b: Curvas características Bosch 1D ([dimX 8..32, axisX[dimX], data[dimX]]) en zonas libres
	for off := 0; off+34 < n && len(ecu.Caracteristicas) < maxMapas; off += 2 {
		if ocupado[off] {
			continue
		}
		for _, be := range []bool{false, true} {
			if c, dataEnd, ok := detectarBoschCurva1D16(raw, off, base, be, perfil); ok {
				ecu.Caracteristicas = append(ecu.Caracteristicas, c)
				for k := off; k < dataEnd && k < n; k++ {
					ocupado[k] = true
				}
				off = dataEnd - 2
				break
			}
		}
	}

	// Fase 2: Descubrimiento guiado por Tabla de Punteros (A9 / Zeiger sin A2L)
	// Se ejecuta ANTES del escaneo estadístico ciego para respetar fronteras exactas al byte
	// y evitar que mapas contiguos se fusionen en falsas matrices gigantes.
	if pt.Found {
		a9Added := 0
		boPtr := "MSB_FIRST"
		if pt.BigEndian {
			boPtr = "MSB_LAST"
		}
		for _, e := range pt.Entries {
			if len(ecu.Caracteristicas) >= maxMapas || a9Added >= 96 {
				break
			}
			off := int(e.TargetOffset)
			span := e.SpanBytes
			if off < 0 || span < 4 || span > 2048 || off+span > n {
				continue
			}
			if ocupado[off] {
				continue
			}
			if span%2 == 0 && span >= 16 {
				cells := span / 2
				bestR, bestC := 1, cells
				for _, candC := range []int{16, 12, 10, 8, 20, 6, 4} {
					if cells >= candC*4 && cells%candC == 0 {
						r := cells / candC
						if r >= 4 && r <= 32 {
							bestR, bestC = r, candC
							break
						}
					}
				}
				if bestR >= 4 && bestC >= 4 {
					if _, ok := suavidadTabla16Orden(raw[off:off+span], bestR, bestC, pt.BigEndian); ok {
						addr := base + uint64(off)
						ch := Characteristic{
							Nombre:      fmt.Sprintf("A9 Map (%dx%d) @ 0x%X", bestR, bestC, addr),
							Address:     &addr,
							Format:      FormatUWord,
							ByteOrder:   boPtr,
							Dims:        []int{bestR, bestC},
							Unit:        "raw",
							EsPotencial: true,
							A9Verified:  true,
							NotaOrigen:  fmt.Sprintf("[A9 0x%08X] %s (%d B)", e.RawPtr, pt.Arch, span),
						}
						enriquecerPotencial(&ch, off, pt.BigEndian)
						ecu.Caracteristicas = append(ecu.Caracteristicas, ch)
						for k := off; k < off+span && k < n; k++ {
							ocupado[k] = true
						}
						a9Added++
						continue
					}
				}
				if cells >= 6 && cells <= 32 {
					vals := make([]float64, cells)
					minV, maxV := math.Inf(1), math.Inf(-1)
					for i := 0; i < cells; i++ {
						v := float64(readU16Order(raw[off+i*2:off+i*2+2], pt.BigEndian))
						vals[i] = v
						if v < minV {
							minV = v
						}
						if v > maxV {
							maxV = v
						}
					}
					if maxV-minV >= 10 && maxV <= 64000 && suavidad1D(vals, maxV-minV) >= 0.45 {
						addr := base + uint64(off)
						ch := Characteristic{
							Nombre:      fmt.Sprintf("A9 Curve (1x%d) @ 0x%X", cells, addr),
							Address:     &addr,
							Format:      FormatUWord,
							ByteOrder:   boPtr,
							Dims:        []int{1, cells},
							Unit:        "raw",
							EsPotencial: true,
							A9Verified:  true,
							NotaOrigen:  fmt.Sprintf("[A9 0x%08X] %s (%d B)", e.RawPtr, pt.Arch, span),
						}
						ecu.Caracteristicas = append(ecu.Caracteristicas, ch)
						for k := off; k < off+span && k < n; k++ {
							ocupado[k] = true
						}
						a9Added++
					}
				}
			}
		}
	}

	// Fase 3: Escaneo estadístico 16-bit (con fallback dual-endian si la ECU no tiene firma explícita)
	candidatos := [][2]int{{16, 16}, {16, 15}, {12, 16}, {12, 12}, {8, 12}, {8, 8}}
	step := 32
	ordenes := []bool{perfil.BigEndian}
	if perfil.Confianza < 85 {
		ordenes = append(ordenes, !perfil.BigEndian)
	}
	for off := 0; off+128 < n && len(ecu.Caracteristicas) < maxMapas; {
		if ocupado[off] {
			off += step
			continue
		}
		encontrado := false
		for _, useBE := range ordenes {
			boStat := "MSB_FIRST"
			if useBE {
				boStat = "MSB_LAST"
			}
			for _, dim := range candidatos {
				r, c := dim[0], dim[1]
				byteLen := r * c * 2
				if off+byteLen > n {
					continue
				}
				overlap := false
				for k := off; k < off+byteLen; k += 16 {
					if ocupado[k] {
						overlap = true
						break
					}
				}
				if overlap {
					continue
				}
				if _, ok := suavidadTabla16Orden(raw[off:off+byteLen], r, c, useBE); ok {
					// Refinar alineación: si un offset cercano (+step..+byteLen/2) produce una
					// superficie significativamente más suave, alinear al inicio real de la tabla.
					bestOff := off
					bestRatio, _ := suavidadTabla16Orden(raw[off:off+byteLen], r, c, useBE)
					maxShift := byteLen / 2
					if maxShift > 128 {
						maxShift = 128
					}
					for shift := step; shift <= maxShift && off+shift+byteLen <= n; shift += step {
						if r2, ok2 := suavidadTabla16Orden(raw[off+shift:off+shift+byteLen], r, c, useBE); ok2 && r2 < bestRatio*0.85 {
							bestRatio = r2
							bestOff = off + shift
						}
					}
					off = bestOff
					addr := base + uint64(off)
					ch := Characteristic{
						Nombre:      fmt.Sprintf("Statistical 16 (%dx%d) @ 0x%X", r, c, addr),
						Address:     &addr,
						Format:      FormatUWord,
						ByteOrder:   boStat,
						Dims:        []int{r, c},
						Unit:        "raw",
						EsPotencial: true,
					}
					enriquecerPotencial(&ch, off, useBE)
					ecu.Caracteristicas = append(ecu.Caracteristicas, ch)
					for k := off; k < off+byteLen && k < n; k++ {
						ocupado[k] = true
					}
					off += byteLen
					encontrado = true
					break
				}
			}
			if encontrado {
				break
			}
		}
		if !encontrado {
			off += step
		}
	}

	// Fase 3b: Mapas Float32 IEEE (TriCore MED17/MD1/MG1) y tablas 8-bit suaves (Motronic/Denso/Marelli)
	if len(ecu.Caracteristicas) < maxMapas {
		detectarPotencialesFloat32Y8Bit(ecu, raw, base, ocupado, maxMapas, perfil)
	}

	// Etiquetar mapas Bosch II o estadísticos cuya dirección coincide con la tabla maestra de punteros A9
	if pt.Found {
		for i := range ecu.Caracteristicas {
			c := &ecu.Caracteristicas[i]
			if c.A9Verified || c.Address == nil || *c.Address < base {
				continue
			}
			fileOff := *c.Address - base
			if e, ok := pt.BuscarEntradaPorOffset(fileOff, 8); ok {
				c.A9Verified = true
				c.NotaOrigen = fmt.Sprintf("[A9 0x%08X] %s", e.RawPtr, pt.Arch)
			}
		}
	}

	// Fase 4: Filtrado de falsos positivos + Clasificación + Re-ranking neuronal v3
	var nnScores map[uint64]int
	if eng != nil && len(ecu.Caracteristicas) > 0 {
		nnScores = clasificarPotencialesConMotorNeuronal(ecu, raw, base, perfil, eng)
	}

	// Ordenar priorizando verificación estructural + confianza neuronal + área de matriz
	sort.SliceStable(ecu.Caracteristicas, func(i, j int) bool {
		ci, cj := &ecu.Caracteristicas[i], &ecu.Caracteristicas[j]
		if ci.A9Verified != cj.A9Verified {
			return ci.A9Verified
		}
		si, sj := 0, 0
		if nnScores != nil {
			if ci.Address != nil {
				si = nnScores[*ci.Address]
			}
			if cj.Address != nil {
				sj = nnScores[*cj.Address]
			}
		}
		ai := areaDims(ci.Dims)
		aj := areaDims(cj.Dims)
		// Buckets combinados: área ponderada con bonus neuronal cuando la red identificó con confianza
		bi := ai + (si * 2)
		bj := aj + (sj * 2)
		if bi != bj {
			return bi > bj
		}
		di, dj := uint64(0), uint64(0)
		if ci.Address != nil {
			di = *ci.Address
		}
		if cj.Address != nil {
			dj = *cj.Address
		}
		return di < dj
	})
	return ecu
}

// EvaluarMapaConMotorNeuronal calcula características matemáticas anónimas reales sobre los datos
// de un mapa en img y ejecuta EvaluateWithEnsemble con el motor neuronal + adaptador LoRA activo.
func EvaluarMapaConMotorNeuronal(
	img *MemoryImage,
	addr uint64,
	filas, cols int,
	format ValueFormat,
	bigEnd bool,
	axisX, axisY []float64,
	axisXName, axisYName, unit string,
	perfil PerfilECU,
	eng *NeuralEngine,
) NeuralEnsembleResult {
	if eng == nil || img == nil || filas <= 0 || cols <= 0 {
		return NeuralEnsembleResult{}
	}
	elemSize := format.Tamano()
	if elemSize <= 0 {
		elemSize = 2
	}
	byteLen := filas * cols * elemSize
	if byteLen <= 0 {
		return NeuralEnsembleResult{}
	}
	slice, err := img.Read(addr, byteLen)
	if err != nil || len(slice) < byteLen {
		raw := img.ABin()
		base := uint64(0)
		if len(img.Segmentos) > 0 {
			base = img.Segmentos[0].Inicio
		}
		if addr < base || int(addr-base)+byteLen > len(raw) {
			return NeuralEnsembleResult{}
		}
		slice = raw[int(addr-base) : int(addr-base)+byteLen]
	}
	romBytes := img.TotalBytes()
	mat, minV, maxV := extraerMatrizNumerica(slice, filas, cols, format, bigEnd)
	ent := shannonEntropyBytes(slice)
	lap := laplacian2DNorm(mat)
	hasAxes := len(axisX) > 0 || len(axisY) > 0
	surf := ComputeMapSurfaceStats(mat, format, hasAxes)
	surf8, rawMin, rawMax, rawP10, rawP90 := ComputeMapSurface8x8AndRawStats(mat)
	auto := &ResultadoAutoDeteccion{Transpuesto: DebeTransponer(mat)}
	var romOff float32
	if romBytes > 0 {
		base := uint64(0)
		if len(img.Segmentos) > 0 {
			base = img.Segmentos[0].Inicio
		}
		if addr >= base {
			romOff = clamp01(float32(float64(addr-base) / float64(romBytes)))
		}
	}

	bo := "MSB_FIRST"
	if bigEnd {
		bo = "MSB_LAST"
	}
	addrCopy := addr
	lo, hi := minV, maxV
	tmpC := Characteristic{
		Address:     &addrCopy,
		Format:      format,
		ByteOrder:   bo,
		Dims:        []int{filas, cols},
		Unit:        unit,
		AxisX:       axisX,
		AxisY:       axisY,
		AxisXName:   axisXName,
		AxisYName:   axisYName,
		Lower:       &lo,
		Upper:       &hi,
		EsPotencial: true,
	}

	tipoZ, unitZ, _, _ := ClasificarMapaZ(mat, axisXName, axisYName, perfil)
	hintTipo := ""
	hintConf := 42
	if unitZ != "" && unitZ != "raw" {
		hintTipo = tipoZ
		hintConf = 72
		if tmpC.Unit == "" || tmpC.Unit == "raw" {
			tmpC.Unit = unitZ
		}
	}
	wm := WaveformMapMatch{
		Valido:        true,
		Filas:         filas,
		Cols:          cols,
		Confianza:     hintConf,
		TipoMapa:      hintTipo,
		Unidad:        tmpC.Unit,
		Formato:       format,
		BigEndian:     bigEnd,
		Entropia:      ent,
		Laplaciano:    lap,
		EjeX:          axisX,
		EjeY:          axisY,
		EjeXNombre:    axisXName,
		EjeYNombre:    axisYName,
		EsCurva1D:     filas == 1,
		HasSurface:    true,
		Surface:       surf,
		HasSurface8x8: true,
		Surface8x8:    surf8,
		HasRawRange:   true,
		RawMin:        rawMin,
		RawMax:        rawMax,
		RawP10:        rawP10,
		RawP90:        rawP90,
		ROMOffset:     romOff,
	}
	return eng.EvaluateWithEnsemble(wm, &tmpC, perfil, auto, romBytes)
}

// EvaluarOndaConMotorNeuronal reutiliza directamente el análisis de 5 etapas de AnalizarOndaSeleccion
// (sin descartar su Entropia, Laplaciano, EsRuido ni Surface) al abrir el diálogo K / F2.
func EvaluarOndaConMotorNeuronal(
	img *MemoryImage,
	addr uint64,
	wm WaveformMapMatch,
	unit string,
	perfil PerfilECU,
	eng *NeuralEngine,
) NeuralEnsembleResult {
	if eng == nil || img == nil || wm.Filas <= 0 || wm.Cols <= 0 {
		return NeuralEnsembleResult{}
	}
	elemSize := wm.Formato.Tamano()
	if elemSize <= 0 {
		elemSize = 2
	}
	byteLen := wm.Filas * wm.Cols * elemSize
	var loPtr, hiPtr *float64
	var auto *ResultadoAutoDeteccion
	if slice, err := img.Read(addr, byteLen); err == nil && len(slice) == byteLen {
		mat, minV, maxV := extraerMatrizNumerica(slice, wm.Filas, wm.Cols, wm.Formato, wm.BigEndian)
		lo, hi := minV, maxV
		loPtr, hiPtr = &lo, &hi
		if !wm.HasSurface {
			wm.Surface = ComputeMapSurfaceStats(mat, wm.Formato, len(wm.EjeX) > 0 || len(wm.EjeY) > 0)
			wm.HasSurface = true
		}
		if !wm.HasSurface8x8 || !wm.HasRawRange {
			g8, rMin, rMax, rP10, rP90 := ComputeMapSurface8x8AndRawStats(mat)
			wm.Surface8x8 = g8
			wm.HasSurface8x8 = true
			wm.RawMin, wm.RawMax, wm.RawP10, wm.RawP90 = rMin, rMax, rP10, rP90
			wm.HasRawRange = true
		}
		if wm.ROMOffset == 0 && img.TotalBytes() > 0 {
			base := uint64(0)
			if len(img.Segmentos) > 0 {
				base = img.Segmentos[0].Inicio
			}
			if addr >= base {
				wm.ROMOffset = clamp01(float32(float64(addr-base) / float64(img.TotalBytes())))
			}
		}
		auto = &ResultadoAutoDeteccion{Transpuesto: DebeTransponer(mat)}
	}
	bo := "MSB_FIRST"
	if wm.BigEndian {
		bo = "MSB_LAST"
	}
	addrCopy := addr
	if unit == "" {
		unit = wm.Unidad
	}
	tmpC := Characteristic{
		Address:     &addrCopy,
		Format:      wm.Formato,
		ByteOrder:   bo,
		Dims:        []int{wm.Filas, wm.Cols},
		Unit:        unit,
		AxisX:       wm.EjeX,
		AxisY:       wm.EjeY,
		AxisXName:   wm.EjeXNombre,
		AxisYName:   wm.EjeYNombre,
		Lower:       loPtr,
		Upper:       hiPtr,
		EsPotencial: true,
	}
	return eng.EvaluateWithEnsemble(wm, &tmpC, perfil, auto, img.TotalBytes())
}

func clasificarPotencialesConMotorNeuronal(ecu *Ecu, raw []byte, base uint64, perfil PerfilECU, eng *NeuralEngine) map[uint64]int {
	scores := make(map[uint64]int)
	if ecu == nil || eng == nil || len(raw) == 0 {
		return scores
	}
	n := len(raw)
	kept := make([]Characteristic, 0, len(ecu.Caracteristicas))

	for i := range ecu.Caracteristicas {
		c := ecu.Caracteristicas[i]
		if c.Address == nil || *c.Address < base || len(c.Dims) == 0 {
			kept = append(kept, c)
			continue
		}
		r, col := 1, c.Dims[0]
		if len(c.Dims) >= 2 {
			r, col = c.Dims[0], c.Dims[1]
		}
		if r <= 0 || col <= 0 {
			kept = append(kept, c)
			continue
		}
		elemSize := c.Format.Tamano()
		if elemSize <= 0 {
			elemSize = 2
		}
		dataOff := int(*c.Address - base)
		byteLen := r * col * elemSize
		if dataOff < 0 || dataOff+byteLen > n {
			kept = append(kept, c)
			continue
		}
		bigEnd := strings.EqualFold(c.ByteOrder, "MSB_LAST")
		slice := raw[dataOff : dataOff+byteLen]
		mat, minV, maxV := extraerMatrizNumerica(slice, r, col, c.Format, bigEnd)
		ent := shannonEntropyBytes(slice)
		lap := laplacian2DNorm(mat)
		surf := ComputeMapSurfaceStats(mat, c.Format, len(c.AxisX) > 0 || len(c.AxisY) > 0)
		surf8, rawMin, rawMax, rawP10, rawP90 := ComputeMapSurface8x8AndRawStats(mat)
		auto := &ResultadoAutoDeteccion{Transpuesto: DebeTransponer(mat)}
		var romOff float32
		if n > 0 {
			romOff = clamp01(float32(float64(dataOff) / float64(n)))
		}

		hintTipo := ""
		hintConf := 40
		if c.Unit != "" && c.Unit != "raw" {
			hintTipo = c.Nombre
			if idx := strings.Index(hintTipo, " ("); idx > 0 {
				hintTipo = strings.TrimSpace(hintTipo[:idx])
			}
			hintConf = 72
		}

		lo, hi := minV, maxV
		tmpC := c
		if tmpC.Lower == nil {
			tmpC.Lower = &lo
		}
		if tmpC.Upper == nil {
			tmpC.Upper = &hi
		}

		wm := WaveformMapMatch{
			Valido:        true,
			Filas:         r,
			Cols:          col,
			Confianza:     hintConf,
			TipoMapa:      hintTipo,
			Unidad:        c.Unit,
			Formato:       c.Format,
			BigEndian:     bigEnd,
			Entropia:      ent,
			Laplaciano:    lap,
			EjeX:          c.AxisX,
			EjeY:          c.AxisY,
			EjeXNombre:    c.AxisXName,
			EjeYNombre:    c.AxisYName,
			EsCurva1D:     r == 1,
			HasSurface:    true,
			Surface:       surf,
			HasSurface8x8: true,
			Surface8x8:    surf8,
			HasRawRange:   true,
			RawMin:        rawMin,
			RawMax:        rawMax,
			RawP10:        rawP10,
			RawP90:        rawP90,
			ROMOffset:     romOff,
		}

		res := eng.EvaluateWithEnsemble(wm, &tmpC, perfil, auto, n)

		// Filtrado neuronal activo de falsos positivos puramente estadísticos (no-A9 y sin ejes verificados)
		isPureStat := !c.A9Verified && len(c.AxisX) == 0 && len(c.AxisY) == 0 && strings.HasPrefix(c.Nombre, "Statistical")
		if isPureStat && (res.IsAnomalyRejected || res.Prediction.AnomalyScore >= 0.78) {
			continue
		}

		// Etiquetar descubrimientos genuinos fuera de distribución (OOD limpio)
		if res.IsNewDiscovery {
			if c.NotaOrigen == "" {
				c.NotaOrigen = "[OOD]"
			} else if !strings.Contains(c.NotaOrigen, "[OOD]") {
				c.NotaOrigen += " [OOD]"
			}
			kept = append(kept, c)
			continue
		}

		if res.FinalConf >= 58 && res.FinalMapType != "" &&
			!strings.EqualFold(res.FinalMapType, "Unknown") &&
			!strings.EqualFold(res.FinalMapType, "Axis / 1D Curve") &&
			(res.Source == "neural" || res.Source == "ensemble") {
			if (c.Unit == "" || c.Unit == "raw") && UnidadSugeridaMapaNN(res.FinalMapType) != "" {
				c.Unit = UnidadSugeridaMapaNN(res.FinalMapType)
			}
			c.Nombre = fmt.Sprintf("%s (%dx%d) [NN %d%%]", res.FinalMapType, r, col, res.FinalConf)
			tag := fmt.Sprintf("[NN %d%% %s]", res.FinalConf, res.Source)
			if c.NotaOrigen == "" {
				c.NotaOrigen = tag
			} else if !strings.Contains(c.NotaOrigen, "[NN ") {
				c.NotaOrigen = c.NotaOrigen + " " + tag
			}
			scores[*c.Address] = res.FinalConf
		}
		kept = append(kept, c)
	}
	ecu.Caracteristicas = kept
	return scores
}

func detectarPotencialesFloat32Y8Bit(ecu *Ecu, raw []byte, base uint64, ocupado []bool, maxMapas int, perfil PerfilECU) {
	n := len(raw)
	if n < 256 {
		return
	}
	isOccupied := func(off, length int) bool {
		if off < 0 || off+length > n {
			return true
		}
		for k := off; k < off+length; k += 8 {
			if ocupado[k] {
				return true
			}
		}
		return false
	}
	markOccupied := func(off, length int) {
		for k := off; k < off+length && k < n; k++ {
			ocupado[k] = true
		}
	}

	// 1) Float32 IEEE 2D (típico en TriCore MED17/MD1/MG1 y MPC55xx)
	f32Dims := [][2]int{{16, 16}, {12, 16}, {12, 12}, {8, 8}}
	f32Added := 0
	for off := 0; off+256 <= n && len(ecu.Caracteristicas) < maxMapas && f32Added < 24; off += 64 {
		if ocupado[off] {
			continue
		}
		matched := false
		for _, dim := range f32Dims {
			r, col := dim[0], dim[1]
			bLen := r * col * 4
			if isOccupied(off, bLen) {
				continue
			}
			if suavidadTablaFloat32(raw[off:off+bLen], r, col, perfil.BigEndian) {
				addr := base + uint64(off)
				bo := "MSB_FIRST"
				if perfil.BigEndian {
					bo = "MSB_LAST"
				}
				ecu.Caracteristicas = append(ecu.Caracteristicas, Characteristic{
					Nombre:      fmt.Sprintf("Statistical Float32 (%dx%d) @ 0x%X", r, col, addr),
					Address:     &addr,
					Format:      FormatFloat,
					ByteOrder:   bo,
					Dims:        []int{r, col},
					Unit:        "raw",
					EsPotencial: true,
				})
				markOccupied(off, bLen)
				off += bLen - 64
				f32Added++
				matched = true
				break
			}
		}
		if matched {
			continue
		}
	}

	// 2) Tablas 8-bit 2D estructuradas suaves (Motronic antiguo, Denso, Marelli)
	u8Dims := [][2]int{{16, 16}, {12, 16}}
	u8Added := 0
	for off := 0; off+256 <= n && len(ecu.Caracteristicas) < maxMapas && u8Added < 20; off += 64 {
		if ocupado[off] {
			continue
		}
		for _, dim := range u8Dims {
			r, col := dim[0], dim[1]
			bLen := r * col
			if isOccupied(off, bLen) {
				continue
			}
			if suavidadTabla8Bit(raw[off:off+bLen], r, col) {
				addr := base + uint64(off)
				ecu.Caracteristicas = append(ecu.Caracteristicas, Characteristic{
					Nombre:      fmt.Sprintf("Statistical 8 (%dx%d) @ 0x%X", r, col, addr),
					Address:     &addr,
					Format:      FormatUByte,
					ByteOrder:   "MSB_FIRST",
					Dims:        []int{r, col},
					Unit:        "raw",
					EsPotencial: true,
				})
				markOccupied(off, bLen)
				off += bLen - 64
				u8Added++
				break
			}
		}
	}
}

func suavidadTablaFloat32(slice []byte, r, col int, bigEnd bool) bool {
	cells := r * col
	if len(slice) < cells*4 || cells < 64 {
		return false
	}
	vals := make([]float64, cells)
	minV, maxV := math.Inf(1), math.Inf(-1)
	zeros := 0
	for i := 0; i < cells; i++ {
		var u uint32
		if bigEnd {
			u = binary.BigEndian.Uint32(slice[i*4 : i*4+4])
		} else {
			u = binary.LittleEndian.Uint32(slice[i*4 : i*4+4])
		}
		// Rechazar subnormales extremos o exponentes basura típicos de código máquina ARM/TriCore
		if u != 0 && ((u>>23)&0xFF < 100 || (u>>23)&0xFF > 152) {
			return false
		}
		fv := float64(math.Float32frombits(u))
		if math.IsNaN(fv) || math.IsInf(fv, 0) || math.Abs(fv) > 2e5 {
			return false
		}
		if fv == 0 {
			zeros++
		}
		vals[i] = fv
		if fv < minV {
			minV = fv
		}
		if fv > maxV {
			maxV = fv
		}
	}
	span := maxV - minV
	if zeros > cells/3 || span < 1.5 || span > 1e5 {
		return false
	}
	var sumStep float64
	steps := 0
	for i := 0; i < r; i++ {
		for j := 1; j < col; j++ {
			d := math.Abs(vals[i*col+j] - vals[i*col+j-1])
			if d > span*0.55 {
				return false
			}
			sumStep += d
			steps++
		}
	}
	for i := 1; i < r; i++ {
		for j := 0; j < col; j++ {
			d := math.Abs(vals[i*col+j] - vals[(i-1)*col+j])
			if d > span*0.55 {
				return false
			}
			sumStep += d
			steps++
		}
	}
	if steps == 0 {
		return false
	}
	ratio := (sumStep / float64(steps)) / span
	return ratio >= 0.008 && ratio <= 0.16
}

func suavidadTabla8Bit(slice []byte, r, col int) bool {
	cells := r * col
	if len(slice) < cells || cells < 192 {
		return false
	}
	ent := shannonEntropyBytes(slice[:cells])
	if ent < 3.1 || ent > 5.8 {
		return false
	}
	minB, maxB := int(slice[0]), int(slice[0])
	zeros, ffs := 0, 0
	for i := 0; i < cells; i++ {
		v := int(slice[i])
		if v == 0 {
			zeros++
		} else if v == 0xFF {
			ffs++
		}
		if v < minB {
			minB = v
		}
		if v > maxB {
			maxB = v
		}
	}
	span := float64(maxB - minB)
	if zeros > cells/4 || ffs > cells/6 || span < 28 {
		return false
	}
	var sumStep float64
	steps := 0
	bigJumps := 0
	for i := 0; i < r; i++ {
		for j := 1; j < col; j++ {
			d := math.Abs(float64(int(slice[i*col+j]) - int(slice[i*col+j-1])))
			if d > span*0.45 {
				bigJumps++
			}
			sumStep += d
			steps++
		}
	}
	for i := 1; i < r; i++ {
		for j := 0; j < col; j++ {
			d := math.Abs(float64(int(slice[i*col+j]) - int(slice[(i-1)*col+j])))
			if d > span*0.45 {
				bigJumps++
			}
			sumStep += d
			steps++
		}
	}
	if bigJumps > steps/25 {
		return false
	}
	ratio := (sumStep / float64(steps)) / span
	return ratio >= 0.012 && ratio <= 0.14
}

// UnidadSugeridaMapaNN devuelve una unidad física estándar orientativa para una clase del motor neuronal.
func UnidadSugeridaMapaNN(mapType string) string {
	s := strings.ToLower(strings.TrimSpace(mapType))
	switch {
	case strings.Contains(s, "boost target"):
		return "mbar"
	case strings.Contains(s, "n75") || strings.Contains(s, "vgt") || strings.Contains(s, "pedal") || strings.Contains(s, "egr"):
		return "%"
	case strings.Contains(s, "torque"):
		return "Nm"
	case strings.Contains(s, "rail"):
		return "bar"
	case strings.Contains(s, "iq") || strings.Contains(s, "smoke"):
		return "mg/str"
	case strings.Contains(s, "soi") || strings.Contains(s, "ignition") || strings.Contains(s, "advance"):
		return "deg"
	case strings.Contains(s, "lambda") || strings.Contains(s, "afr"):
		return "lambda"
	case strings.Contains(s, "temperature"):
		return "°C"
	case strings.Contains(s, "rpm"):
		return "RPM"
	default:
		return ""
	}
}

func extraerMatrizNumerica(slice []byte, r, col int, format ValueFormat, bigEnd bool) ([][]float64, float64, float64) {
	mat := make([][]float64, r)
	minV, maxV := math.Inf(1), math.Inf(-1)
	elemSize := format.Tamano()
	if elemSize <= 0 {
		elemSize = 2
	}
	for i := 0; i < r; i++ {
		row := make([]float64, col)
		for j := 0; j < col; j++ {
			off := (i*col + j) * elemSize
			var v float64
			if off+elemSize <= len(slice) {
				switch format {
				case FormatUByte:
					v = float64(slice[off])
				case FormatSByte:
					v = float64(int8(slice[off]))
				case FormatSWord:
					v = float64(int16(readU16Order(slice[off:off+2], bigEnd)))
				case FormatULong:
					if bigEnd {
						v = float64(binary.BigEndian.Uint32(slice[off : off+4]))
					} else {
						v = float64(binary.LittleEndian.Uint32(slice[off : off+4]))
					}
				case FormatSLong:
					if bigEnd {
						v = float64(int32(binary.BigEndian.Uint32(slice[off : off+4])))
					} else {
						v = float64(int32(binary.LittleEndian.Uint32(slice[off : off+4])))
					}
				case FormatFloat:
					var u uint32
					if bigEnd {
						u = binary.BigEndian.Uint32(slice[off : off+4])
					} else {
						u = binary.LittleEndian.Uint32(slice[off : off+4])
					}
					fv := math.Float32frombits(u)
					if !math.IsNaN(float64(fv)) && !math.IsInf(float64(fv), 0) {
						v = float64(fv)
					}
				default:
					v = float64(readU16Order(slice[off:off+2], bigEnd))
				}
			}
			row[j] = v
			if v < minV {
				minV = v
			}
			if v > maxV {
				maxV = v
			}
		}
		mat[i] = row
	}
	if math.IsInf(minV, 0) {
		minV, maxV = 0, 0
	}
	return mat, minV, maxV
}

func shannonEntropyBytes(b []byte) float64 {
	if len(b) == 0 {
		return 0
	}
	var freq [256]int
	for _, x := range b {
		freq[x]++
	}
	inv := 1.0 / float64(len(b))
	ent := 0.0
	for _, c := range freq {
		if c > 0 {
			p := float64(c) * inv
			ent -= p * math.Log2(p)
		}
	}
	return ent
}

func laplacian2DNorm(mat [][]float64) float64 {
	r := len(mat)
	if r < 2 || len(mat[0]) < 2 {
		return 0
	}
	c := len(mat[0])
	sum := 0.0
	cnt := 0
	for i := 1; i < r-1; i++ {
		for j := 1; j < c-1; j++ {
			lap := math.Abs(4*mat[i][j] - mat[i-1][j] - mat[i+1][j] - mat[i][j-1] - mat[i][j+1])
			sum += lap
			cnt++
		}
	}
	if cnt == 0 {
		for i := 0; i < r; i++ {
			for j := 1; j < c; j++ {
				sum += math.Abs(mat[i][j] - mat[i][j-1])
				cnt++
			}
		}
	}
	if cnt == 0 {
		return 0
	}
	return sum / float64(cnt)
}

// InferirClasesParaAprendizaje mapea un Characteristic confirmado por el usuario y su PerfilECU
// a los IDs canónicos de clase del motor neuronal (ecuClass 1..11, mapClass 1..15, formatClass 0..6),
// devolviendo -1 cuando una cabeza no tiene etiqueta concluyente.
func InferirClasesParaAprendizaje(ch Characteristic, perfil PerfilECU) (ecuClass, mapClass, formatClass int) {
	ecuClass = -1
	fab := strings.ToUpper(strings.TrimSpace(perfil.Fabricante + " " + perfil.Familia))
	isGenericECU := fab == "" ||
		strings.Contains(fab, "GENERIC") ||
		strings.Contains(fab, "UNKNOWN") ||
		strings.Contains(fab, "DESCONOCID") ||
		strings.Contains(fab, "GENÉRIC") ||
		strings.Contains(fab, "GENERICO")
	switch {
	case isGenericECU:
		ecuClass = -1
	case strings.Contains(fab, "EDC15"):
		ecuClass = 1
	case strings.Contains(fab, "EDC16"):
		ecuClass = 2
	case strings.Contains(fab, "EDC17") || strings.Contains(fab, "MED17") || strings.Contains(fab, "ME17") || strings.Contains(fab, "ME7") || strings.Contains(fab, "MED9"):
		ecuClass = 3
	case strings.Contains(fab, "MD1") || strings.Contains(fab, "MG1"):
		ecuClass = 4
	case strings.Contains(fab, "SID") || strings.Contains(fab, "CONTINENTAL") || strings.Contains(fab, "SIEMENS") || strings.Contains(fab, "SIMOS") || strings.Contains(fab, "PCR"):
		if strings.Contains(fab, "PCR") || strings.Contains(fab, "SIMOS") {
			ecuClass = 6
		} else {
			ecuClass = 5
		}
	case strings.Contains(fab, "DELPHI") || strings.Contains(fab, "DCM"):
		ecuClass = 7
	case strings.Contains(fab, "DENSO"):
		ecuClass = 8
	case strings.Contains(fab, "MARELLI") || strings.Contains(fab, "IAW") || strings.Contains(fab, "MJD"):
		ecuClass = 9
	case strings.Contains(fab, "DELCO") || strings.Contains(fab, "GM"):
		ecuClass = 10
	default:
		ecuClass = 11
	}

	mapClass = -1
	n := strings.ToUpper(ch.Nombre + " " + ch.Descripcion)
	u := strings.ToLower(strings.TrimSpace(ch.Unit))
	has := func(pats ...string) bool {
		for _, p := range pats {
			if strings.Contains(n, p) {
				return true
			}
		}
		return false
	}
	switch {
	case has("DRIVER", "WISH", "PEDAL", "ACCEL", "KFMIRL", "FAHRERWUNSCH", "PEDALWERT", "PEDALKENNFELD"):
		mapClass = 1
	case (has("TORQ", "TRQ", "KFMIOP", "KFMIZU", "DREHMOMENT", "MOMENT") && has("LIM", "MAX", "BEGRENZ")) || has("TORQUE LIMITER", "MOMENTENBEGRENZUNG"):
		mapClass = 2
	case has("N75", "VGT", "WGDC", "WASTEGATE", "TAKTVERHÄLTNIS", "TAKTVERHAELTNIS", "LADERSTELLER"):
		mapClass = 4
	case has("BOOST", "LDRXN", "KFLDHBN", "KFLDIMX", "TURBO", "LADEDRUCK") || u == "mbar":
		mapClass = 3
	case has("SOI", "EOI", "FÖRDERBEGINN", "FOERDERBEGINN", "EINSPRITZBEGINN") || (has("INJ") && has("TIMING")):
		mapClass = 6
	case has("RAIL", "FUP", "RAILDRUCK", "KRAFTSTOFFDRUCK") || (u == "bar" && has("PRESS", "DRUCK")):
		mapClass = 7
	case has("IQ", "DURAT", "INJ", "FUEL", "TI_", "_TI", "EINSPRITZMENGE", "EINSPRITZDAUER", "ANSTEUERDAUER") || strings.Contains(u, "mg/"):
		mapClass = 5
	case has("LAMBDA", "AFR", "LAMFA", "KFLBTS", "STOICH", "GEMISCH") || u == "lambda":
		mapClass = 8
	case has("IGN", "KFZW", "SPARK", "ADVANCE", "KNOCK", "ZÜNDWINKEL", "ZUENDWINKEL", "KLOPF"):
		mapClass = 9
	case has("SMOKE", "HUMO", "RAUCHBEGRENZ", "TRÜBUNG", "TRUEBUNG"):
		mapClass = 10
	case has("EGR", "MAF", "AIR_MASS", "AIR MASS", "AIRFLOW", "ABGASRÜCKFÜHR", "ABGASRUECKFUEHR", "LUFTMASSE", "AGR_"):
		mapClass = 11
	case has("TEMP", "EGT", "COOL", "FAN", "THERM", "ABGASTEMP", "KÜHLWASSER", "KUEHLWASSER", "ÖLTEMP") || u == "°c" || u == "degc":
		mapClass = 12
	case has("NMAX", "VMAX", "REV_LIM", "REVLIM", "SPEED_LIM", "SPEEDLIM", "SVBL", "SVRL", "DREHZAHLBEGRENZ", "GESCHWINDIGKEITSBEGRENZ") ||
		(has("RPM", "SPEED", "REV", "DREHZAHL", "GESCHWINDIGKEIT") && has("LIM", "MAX", "BEGRENZ")) || u == "km/h":
		mapClass = 13
	case has("DTC", "SWITCH", "DPF", "SCR", "PFLT", "ADBLUE", "CODEWORD", "FEHLERKLASSE", "FEHLERPFAD", "SCHALTER"):
		mapClass = 14
	case has("TORQ", "TRQ", "DREHMOMENT") || u == "nm":
		mapClass = 2
	case (len(ch.Dims) == 1 || (len(ch.Dims) >= 2 && ch.Dims[0] == 1)) && has("AXIS", "EJE", "BREAKPOINT", "STÜTZ", "STUETZ", "AX_"):
		mapClass = 15
	}

	bigEnd := strings.EqualFold(ch.ByteOrder, "MSB_LAST")
	switch ch.Format {
	case FormatUByte:
		formatClass = 0
	case FormatSByte:
		formatClass = 8
	case FormatUWord:
		if bigEnd {
			formatClass = 2
		} else {
			formatClass = 1
		}
	case FormatSWord:
		if bigEnd {
			formatClass = 4
		} else {
			formatClass = 3
		}
	case FormatULong, FormatSLong:
		if bigEnd {
			formatClass = 9
		} else {
			formatClass = 5
		}
	case FormatFloat, FormatDouble:
		if bigEnd {
			formatClass = 10
		} else {
			formatClass = 6
		}
	default:
		formatClass = -1
	}
	return ecuClass, mapClass, formatClass
}

// AprenderMapaConfirmadoConImagen extrae las características reales de un mapa confirmado/corregido
// por el usuario y entrena el adaptador LoRA local (resolviendo también direcciones virtuales si procede).
func AprenderMapaConfirmadoConImagen(img *MemoryImage, ch Characteristic, perfil PerfilECU, eng *NeuralEngine) bool {
	return AprenderMapaConfirmadoConEcu(img, nil, ch, perfil, eng)
}

// AprenderMapaConfirmadoConEcu resuelve direcciones virtuales A2L/HEX mediante ecu.ResolverDireccion,
// calcula la superficie 2D real + auto-transpuesta y entrena LoRA sin fuga de etiquetas.
func AprenderMapaConfirmadoConEcu(img *MemoryImage, ecu *Ecu, ch Characteristic, perfil PerfilECU, eng *NeuralEngine) bool {
	if img == nil || eng == nil || ch.Address == nil {
		return false
	}
	r, col := 1, 1
	if len(ch.Dims) >= 2 {
		r, col = ch.Dims[0], ch.Dims[1]
	} else if len(ch.Dims) == 1 && ch.Dims[0] > 0 {
		col = ch.Dims[0]
	}
	if r <= 0 || col <= 0 {
		return false
	}
	elemSize := ch.Format.Tamano()
	if elemSize <= 0 {
		elemSize = 2
	}
	byteLen := r * col * elemSize
	if byteLen <= 0 {
		return false
	}

	resolvedAddr := *ch.Address
	if ecu != nil {
		if a, ok := ecu.ResolverDireccion(img, resolvedAddr); ok {
			resolvedAddr = a
		}
	}
	slice, err := img.Read(resolvedAddr, byteLen)
	if err != nil || len(slice) < byteLen {
		// Fallback a máscara de offset ROM habitual (p. ej. 0x80040000 -> 0x040000 en TriCore)
		raw := img.ABin()
		if len(raw) > 0 && (len(raw)&(len(raw)-1)) == 0 {
			masked := int(resolvedAddr & uint64(len(raw)-1))
			if masked >= 0 && masked+byteLen <= len(raw) {
				slice = raw[masked : masked+byteLen]
			}
		}
	}

	ent, lap := 0.0, 0.0
	var surf [32]float32
	var surf8 [64]float32
	hasSurf := false
	hasRaw := false
	var rawMin, rawMax, rawP10, rawP90 float64
	var auto *ResultadoAutoDeteccion
	bigEnd := strings.EqualFold(ch.ByteOrder, "MSB_LAST")
	tmpC := ch
	if len(slice) == byteLen {
		mat, minV, maxV := extraerMatrizNumerica(slice, r, col, ch.Format, bigEnd)
		ent = shannonEntropyBytes(slice)
		lap = laplacian2DNorm(mat)
		surf = ComputeMapSurfaceStats(mat, ch.Format, len(ch.AxisX) > 0 || len(ch.AxisY) > 0)
		surf8, rawMin, rawMax, rawP10, rawP90 = ComputeMapSurface8x8AndRawStats(mat)
		hasSurf = true
		hasRaw = true
		auto = &ResultadoAutoDeteccion{Transpuesto: DebeTransponer(mat)}
		lo, hi := minV, maxV
		if tmpC.Lower == nil {
			tmpC.Lower = &lo
		}
		if tmpC.Upper == nil {
			tmpC.Upper = &hi
		}
	}
	ecuCls, mapCls, fmtCls := InferirClasesParaAprendizaje(tmpC, perfil)
	if auto != nil && auto.Transpuesto && elemSize == 2 {
		fmtCls = 7
	}
	if ecuCls < 0 && mapCls < 0 && fmtCls < 0 {
		return false
	}
	var romOff float32
	if tb := img.TotalBytes(); tb > 0 {
		base := uint64(0)
		if len(img.Segmentos) > 0 {
			base = img.Segmentos[0].Inicio
		}
		if resolvedAddr >= base {
			romOff = clamp01(float32(float64(resolvedAddr-base) / float64(tb)))
		}
	}
	physFactor, physOffset := 1.0, 0.0
	if ecu != nil && tmpC.Conversion != "" && ecu.CompuMethods != nil {
		if cm, ok := ecu.CompuMethods[tmpC.Conversion]; ok && !cm.Reciprocal {
			p0 := cm.AValorFisico(0)
			p1 := cm.AValorFisico(1)
			f := p1 - p0
			if !math.IsNaN(f) && !math.IsInf(f, 0) && math.Abs(f) > 1e-12 && !math.IsNaN(p0) && !math.IsInf(p0, 0) {
				physFactor = f
				physOffset = p0
			}
		}
	}
	wm := WaveformMapMatch{
		Valido:        true,
		Filas:         r,
		Cols:          col,
		Confianza:     72,
		TipoMapa:      "", // Cero fuga de etiqueta textual
		Unidad:        tmpC.Unit,
		Formato:       tmpC.Format,
		BigEndian:     bigEnd,
		Entropia:      ent,
		Laplaciano:    lap,
		EjeX:          tmpC.AxisX,
		EjeY:          tmpC.AxisY,
		EjeXNombre:    tmpC.AxisXName,
		EjeYNombre:    tmpC.AxisYName,
		EsCurva1D:     r == 1,
		HasSurface:    hasSurf,
		Surface:       surf,
		HasSurface8x8: hasSurf,
		Surface8x8:    surf8,
		HasRawRange:   hasRaw,
		RawMin:        rawMin,
		RawMax:        rawMax,
		RawP10:        rawP10,
		RawP90:        rawP90,
		ROMOffset:     romOff,
		Factor:        physFactor,
		Offset:        physOffset,
	}
	eng.LearnFromConfirmation(wm, &tmpC, perfil, auto, img.TotalBytes(), ecuCls, mapCls, fmtCls, true)
	return true
}

// AprenderProyectoGuardadoConEcu alimenta el adaptador LoRA local y la cola anónima de hallazgos
// con los mapas clasificados y únicos del proyecto guardado (acotado por maxMaps para evitar
// olvido catastrófico y mantener la ejecución rápida en segundo plano).
func AprenderProyectoGuardadoConEcu(img *MemoryImage, ecu *Ecu, perfil PerfilECU, eng *NeuralEngine, maxMaps int) int {
	if img == nil || ecu == nil || eng == nil || len(ecu.Caracteristicas) == 0 {
		return 0
	}
	if maxMaps <= 0 {
		maxMaps = 24
	}
	type mapKey struct {
		addr   uint64
		r, c   int
		format ValueFormat
		order  string
	}
	seen := make(map[mapKey]bool, len(ecu.Caracteristicas))
	learned := 0
	for _, ch := range ecu.Caracteristicas {
		if learned >= maxMaps {
			break
		}
		if ch.Address == nil {
			continue
		}
		r, col := 1, 1
		if len(ch.Dims) >= 2 {
			r, col = ch.Dims[0], ch.Dims[1]
		} else if len(ch.Dims) == 1 && ch.Dims[0] > 0 {
			col = ch.Dims[0]
		}
		if r*col < 4 {
			continue
		}
		ecuCls, mapCls, fmtCls := InferirClasesParaAprendizaje(ch, perfil)
		if mapCls <= 0 || fmtCls < 0 {
			continue
		}
		resolved := *ch.Address
		if a, ok := ecu.ResolverDireccion(img, resolved); ok {
			resolved = a
		}
		k := mapKey{
			addr:   resolved,
			r:      r,
			c:      col,
			format: ch.Format,
			order:  strings.ToUpper(strings.TrimSpace(ch.ByteOrder)),
		}
		if seen[k] {
			continue
		}
		seen[k] = true
		// Deduplicación cross-save: evita re-entrenar los mismos mapas en cada Ctrl+S (fin a la explosión de LoRA)
		fp := projectMapLearnFingerprint(resolved, r, col, ch.Format, k.order, ecuCls, mapCls, img.TotalBytes())
		if !eng.MarkLearnedMapFingerprint(fp) {
			continue
		}
		if AprenderMapaConfirmadoConEcu(img, ecu, ch, perfil, eng) {
			learned++
		}
	}
	return learned
}

func areaDims(d []int) int {
	if len(d) >= 2 {
		return d[0] * d[1]
	}
	if len(d) == 1 {
		return d[0]
	}
	return 1
}

func readU16Order(b []byte, bigEnd bool) uint16 {
	if bigEnd {
		return binary.BigEndian.Uint16(b)
	}
	return binary.LittleEndian.Uint16(b)
}

func dimsBosch2DValidas(dimX, dimY int) bool {
	if dimX < 3 || dimX > 32 || dimY < 3 || dimY > 32 {
		return false
	}
	if dimX >= 4 && dimY >= 4 {
		return true
	}
	return (dimX >= 8 && dimY >= 3) || (dimY >= 8 && dimX >= 3)
}

// detectarBoschII16 reconoce cabeceras estándar Bosch II 16-bit:
// [dimX:u16][dimY:u16][axisX:dimX*u16][axisY:dimY*u16][data:dimX*dimY*u16].
func detectarBoschII16(raw []byte, off int, base uint64, bigEnd bool) (Characteristic, int, bool) {
	n := len(raw)
	if off+4 > n {
		return Characteristic{}, 0, false
	}
	dimX := int(readU16Order(raw[off:off+2], bigEnd))
	dimY := int(readU16Order(raw[off+2:off+4], bigEnd))
	if !dimsBosch2DValidas(dimX, dimY) {
		return Characteristic{}, 0, false
	}
	axXOff := off + 4
	axYOff := axXOff + dimX*2
	dataOff := axYOff + dimY*2
	dataLen := dimX * dimY * 2
	dataEnd := dataOff + dataLen
	if dataEnd > n {
		return Characteristic{}, 0, false
	}

	// Verificar que ambos ejes son estrictamente crecientes y con valores plausibles
	axX := make([]float64, dimX)
	for i := 0; i < dimX; i++ {
		v := readU16Order(raw[axXOff+i*2:axXOff+i*2+2], bigEnd)
		if v > 62000 {
			return Characteristic{}, 0, false
		}
		if i > 0 && float64(v) <= axX[i-1] {
			return Characteristic{}, 0, false
		}
		axX[i] = float64(v)
	}
	axY := make([]float64, dimY)
	for i := 0; i < dimY; i++ {
		v := readU16Order(raw[axYOff+i*2:axYOff+i*2+2], bigEnd)
		if v > 62000 {
			return Characteristic{}, 0, false
		}
		if i > 0 && float64(v) <= axY[i-1] {
			return Characteristic{}, 0, false
		}
		axY[i] = float64(v)
	}

	// Comprobar que el bloque de datos no es todo ceros/FF ni ruido aleatorio
	if !esTabla16PlausibleOrden(raw[dataOff:dataEnd], dimY, dimX, bigEnd) {
		return Characteristic{}, 0, false
	}

	dataAddr := base + uint64(dataOff)
	axXAddr := base + uint64(axXOff)
	axYAddr := base + uint64(axYOff)
	bo := "MSB_FIRST"
	tag := "Bosch II 16"
	if bigEnd {
		bo = "MSB_LAST"
		tag = "Bosch II 16 HiLo"
	}
	return Characteristic{
		Nombre:      fmt.Sprintf("%s (%dx%d)", tag, dimY, dimX),
		Address:     &dataAddr,
		Format:      FormatUWord,
		ByteOrder:   bo,
		Dims:        []int{dimY, dimX},
		Unit:        "raw",
		AxisXAddr:   &axXAddr,
		AxisYAddr:   &axYAddr,
		AxisX:       axX,
		AxisY:       axY,
		EsPotencial: true,
	}, dataEnd, true
}

// detectarBoschInterleaved16 reconoce cabeceras Bosch EDC15 / EDC16 intercaladas:
// [dimX:u16][axisX:dimX*u16][dimY:u16][axisY:dimY*u16][data:dimY*dimX*u16].
func detectarBoschInterleaved16(raw []byte, off int, base uint64, bigEnd bool) (Characteristic, int, bool) {
	n := len(raw)
	if off+6 > n {
		return Characteristic{}, 0, false
	}
	dimX := int(readU16Order(raw[off:off+2], bigEnd))
	if dimX < 3 || dimX > 32 {
		return Characteristic{}, 0, false
	}
	axXOff := off + 2
	dimYOff := axXOff + dimX*2
	if dimYOff+2 > n {
		return Characteristic{}, 0, false
	}
	dimY := int(readU16Order(raw[dimYOff:dimYOff+2], bigEnd))
	if !dimsBosch2DValidas(dimX, dimY) {
		return Characteristic{}, 0, false
	}
	axYOff := dimYOff + 2
	dataOff := axYOff + dimY*2
	dataLen := dimX * dimY * 2
	dataEnd := dataOff + dataLen
	if dataEnd > n {
		return Characteristic{}, 0, false
	}

	axX := make([]float64, dimX)
	for i := 0; i < dimX; i++ {
		v := readU16Order(raw[axXOff+i*2:axXOff+i*2+2], bigEnd)
		if v > 62000 || (i > 0 && float64(v) <= axX[i-1]) {
			return Characteristic{}, 0, false
		}
		axX[i] = float64(v)
	}
	axY := make([]float64, dimY)
	for i := 0; i < dimY; i++ {
		v := readU16Order(raw[axYOff+i*2:axYOff+i*2+2], bigEnd)
		if v > 62000 || (i > 0 && float64(v) <= axY[i-1]) {
			return Characteristic{}, 0, false
		}
		axY[i] = float64(v)
	}
	if !esTabla16PlausibleOrden(raw[dataOff:dataEnd], dimY, dimX, bigEnd) {
		return Characteristic{}, 0, false
	}

	dataAddr := base + uint64(dataOff)
	axXAddr := base + uint64(axXOff)
	axYAddr := base + uint64(axYOff)
	bo := "MSB_FIRST"
	tag := "Bosch 16"
	if bigEnd {
		bo = "MSB_LAST"
		tag = "Bosch 16 HiLo"
	}
	return Characteristic{
		Nombre:      fmt.Sprintf("%s (%dx%d)", tag, dimY, dimX),
		Address:     &dataAddr,
		Format:      FormatUWord,
		ByteOrder:   bo,
		Dims:        []int{dimY, dimX},
		Unit:        "raw",
		AxisXAddr:   &axXAddr,
		AxisYAddr:   &axYAddr,
		AxisX:       axX,
		AxisY:       axY,
		EsPotencial: true,
	}, dataEnd, true
}

// detectarBoschCurva1D16 reconoce curvas características Bosch 1D:
// [dimX:u16 (8..32)][axisX:dimX*u16 estrictamente creciente][data:dimX*u16 suave].
func detectarBoschCurva1D16(raw []byte, off int, base uint64, bigEnd bool, perfil PerfilECU) (Characteristic, int, bool) {
	n := len(raw)
	if off+34 > n {
		return Characteristic{}, 0, false
	}
	dimX := int(readU16Order(raw[off:off+2], bigEnd))
	if dimX < 8 || dimX > 32 {
		return Characteristic{}, 0, false
	}
	axXOff := off + 2
	dataOff := axXOff + dimX*2
	dataEnd := dataOff + dimX*2
	if dataEnd > n {
		return Characteristic{}, 0, false
	}
	axX := make([]float64, dimX)
	for i := 0; i < dimX; i++ {
		v := readU16Order(raw[axXOff+i*2:axXOff+i*2+2], bigEnd)
		if v > 62000 || (i > 0 && float64(v) <= axX[i-1]) {
			return Characteristic{}, 0, false
		}
		axX[i] = float64(v)
	}
	if axX[dimX-1]-axX[0] < float64(dimX*4) {
		return Characteristic{}, 0, false
	}
	vals := make([]float64, dimX)
	minV, maxV := math.Inf(1), math.Inf(-1)
	zeros, ffs := 0, 0
	for i := 0; i < dimX; i++ {
		u := readU16Order(raw[dataOff+i*2:dataOff+i*2+2], bigEnd)
		if u == 0 {
			zeros++
		} else if u == 0xFFFF {
			ffs++
		}
		v := float64(u)
		vals[i] = v
		if v < minV {
			minV = v
		}
		if v > maxV {
			maxV = v
		}
	}
	if zeros > dimX/2 || ffs > dimX/3 || maxV > 63000 || maxV-minV < 16 {
		return Characteristic{}, 0, false
	}
	if suavidad1D(vals, maxV-minV) < 0.55 {
		return Characteristic{}, 0, false
	}

	dataAddr := base + uint64(dataOff)
	axXAddr := base + uint64(axXOff)
	bo := "MSB_FIRST"
	tag := "Bosch Curve 16"
	if bigEnd {
		bo = "MSB_LAST"
		tag = "Bosch Curve 16 HiLo"
	}
	axName, axUnit := "", ""
	if tipo, unit, esc := ClasificarVectorEjeConPerfil(axX, perfil); tipo != "Generic Axis" && tipo != "Unknown" {
		axName = tipo
		axUnit = unit
		axX = esc
	}
	return Characteristic{
		Nombre:      fmt.Sprintf("%s (1x%d)", tag, dimX),
		Address:     &dataAddr,
		Format:      FormatUWord,
		ByteOrder:   bo,
		Dims:        []int{1, dimX},
		Unit:        "raw",
		AxisXAddr:   &axXAddr,
		AxisX:       axX,
		AxisXName:   axName,
		AxisXUnit:   axUnit,
		EsPotencial: true,
	}, dataEnd, true
}

func esTabla16Plausible(b []byte, filas, cols int) bool {
	return esTabla16PlausibleOrden(b, filas, cols, false)
}

// esTabla16PlausibleOrden evalúa si un bloque de bytes u16 tiene características
// de mapa de calibración real: sin relleno constante (0x0000/0xFFFF), rango no
// degenerado y suavidad local entre celdas vecinas (bajo gradiente relativo).
func esTabla16PlausibleOrden(b []byte, filas, cols int, bigEnd bool) bool {
	_, ok := suavidadTabla16Orden(b, filas, cols, bigEnd)
	return ok
}

func suavidadTabla16Orden(b []byte, filas, cols int, bigEnd bool) (float64, bool) {
	cells := filas * cols
	if len(b) < cells*2 || cells < 16 {
		return 0, false
	}
	vals := make([]uint16, cells)
	minV, maxV := uint16(0xFFFF), uint16(0)
	zeros, ffs := 0, 0
	for i := 0; i < cells; i++ {
		v := readU16Order(b[i*2:i*2+2], bigEnd)
		vals[i] = v
		if v < minV {
			minV = v
		}
		if v > maxV {
			maxV = v
		}
		if v == 0 {
			zeros++
		} else if v == 0xFFFF {
			ffs++
		}
	}
	if zeros > cells/3 || ffs > cells/6 {
		return 0, false
	}
	span := float64(maxV - minV)
	if span < 20 || maxV > 64000 {
		return 0, false
	}

	firstZeros, lastZeros := 0, 0
	for c := 0; c < cols; c++ {
		if vals[c] == 0 {
			firstZeros++
		}
		if vals[(filas-1)*cols+c] == 0 {
			lastZeros++
		}
		if c+1 < cols {
			if math.Abs(float64(vals[c])-float64(vals[c+1])) > span*0.60 {
				return 0, false
			}
			if math.Abs(float64(vals[(filas-1)*cols+c])-float64(vals[(filas-1)*cols+c+1])) > span*0.60 {
				return 0, false
			}
		}
	}
	if firstZeros > cols/2 || lastZeros > cols/2 {
		return 0, false
	}

	// Rechazar fronteras abruptas entre filas (típicas de una ventana desalineada
	// que mezcla código/ruido con el inicio de un mapa real).
	for r := 0; r+1 < filas; r++ {
		bigJumps := 0
		for c := 0; c < cols; c++ {
			if math.Abs(float64(vals[r*cols+c])-float64(vals[(r+1)*cols+c])) > span*0.55 {
				bigJumps++
			}
		}
		if bigJumps > cols/2 {
			return 0, false
		}
	}

	var sumDiff float64
	var pairs int
	for r := 0; r < filas; r++ {
		for c := 0; c < cols; c++ {
			v := float64(vals[r*cols+c])
			if c+1 < cols {
				sumDiff += math.Abs(v - float64(vals[r*cols+c+1]))
				pairs++
			}
			if r+1 < filas {
				sumDiff += math.Abs(v - float64(vals[(r+1)*cols+c]))
				pairs++
			}
		}
	}
	if pairs == 0 {
		return 0, false
	}
	avgStep := sumDiff / float64(pairs)
	ratio := avgStep / span
	return ratio, ratio >= 0.004 && ratio <= 0.24
}

// BuscarSecuenciaHex busca una secuencia de bytes (ej. "AA BB CC" o "1037") en la imagen
// y devuelve el offset del primer hallazgo.
func BuscarSecuenciaHex(img *MemoryImage, patron []byte) (uint64, bool) {
	if img == nil || len(patron) == 0 {
		return 0, false
	}
	raw := img.ABin()
	if len(patron) > len(raw) {
		return 0, false
	}
	for i := 0; i <= len(raw)-len(patron); i++ {
		ok := true
		for j := 0; j < len(patron); j++ {
			if raw[i+j] != patron[j] {
				ok = false
				break
			}
		}
		if ok {
			return uint64(i), true
		}
	}
	return 0, false
}
