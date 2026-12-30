// 5-Stage Mathematical & Statistical Waveform-to-Map Engine for raw ECU binaries
// (100% pure Go, zero external dependencies, <5 ms interactive execution):
//   Stage 1: Shannon Entropy & Flat-Zone Fast Filter
//   Stage 2: Byte-Lane Entropy/Smoothness Format & Endianness Detector (8-bit / 16-bit LoHi / HiLo)
//   Stage 3: Lag Autocorrelation (k=4..32) + 2D Discrete Laplacian Curvature Energy
//   Stage 4: On-Demand Change-Point Boundary Expansion (Snap-to-Map, key 'E' in 2D Bin HD)
//   Stage 5: Distribution Profiling (Histogram Uniformity / Kurtosis) + Axis & Physical Classification
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package binols

import (
	"encoding/binary"
	"fmt"
	"math"
)

// WaveformMapMatch describe la firma matemática/estadística inferida para un rango de onda en 2D Bin.
type WaveformMapMatch struct {
	Valido          bool
	Filas           int
	Cols            int
	Confianza       int // 0..100
	TipoMapa        string
	Unidad          string
	Resumen         string
	Formato         ValueFormat
	BigEndian       bool
	FormatoSugerido string // p.ej. "16-bit LoHi" si la vista actual no coincide con el formato real del bloque
	Entropia        float64
	Laplaciano      float64
	EjeX            []float64
	EjeY            []float64
	EjeXNombre      string
	EjeYNombre      string
	EsEje1D         bool
	EsCurva1D       bool
	EsRuido         bool
	HasSurface      bool
	Surface         [32]float32 // Rasgos espaciales 2D (miniatura 4x4, gradientes dx/dy, cuantiles, saturación)
	HasSurface8x8   bool
	Surface8x8      [64]float32 // Miniatura espacial 2D 8x8 normalizada [0..1] para Motor v4-Pro (CNN 2D)
	HasRawRange     bool
	RawMin          float64
	RawMax          float64
	RawP10          float64
	RawP90          float64
	ROMOffset       float32 // Posición relativa [0..1] dentro de la ROM (addr / romBytes)
	Factor          float64 // Factor físico opcional (desde COMPU_METHOD si existe)
	Offset          float64 // Offset físico opcional (desde COMPU_METHOD si existe)
}

// AnalizarOndaSeleccion ejecuta el pipeline matemático de 5 etapas sobre [startAddr..endAddr].
func AnalizarOndaSeleccion(img *MemoryImage, startAddr, endAddr uint64, step int, bigEnd, signed, isFloat bool, perfil PerfilECU) WaveformMapMatch {
	out := WaveformMapMatch{
		BigEndian: bigEnd,
		Formato:   formatoDesdeVista(step, signed, isFloat),
	}
	if img == nil {
		return out
	}
	if step != 1 && step != 2 && step != 4 {
		step = 1
	}
	if endAddr < startAddr {
		startAddr, endAddr = endAddr, startAddr
	}
	totalBytes := int(endAddr-startAddr) + step
	if totalBytes < step*4 || totalBytes > 65536 {
		return out
	}
	chunk, err := img.Read(startAddr, totalBytes)
	if err != nil || len(chunk) < step*4 {
		return out
	}

	// === ETAPA 1: Entropía de Shannon (filtro rápido de relleno y cifrado/código) ===
	out.Entropia = entropiaShannonBytes(chunk)

	// === ETAPA 2: Auto-detección de formato real (8-bit vs 16-bit LoHi vs 16-bit HiLo) ===
	effStep := step
	effBE := bigEnd
	sugStep, sugBE, sugConf := detectarFormatoBytesOnda(chunk)
	if sugConf >= 0.65 {
		if sugStep == 2 && (step != 2 || bigEnd != sugBE) {
			if sugBE {
				out.FormatoSugerido = "16-bit HiLo"
			} else {
				out.FormatoSugerido = "16-bit LoHi"
			}
			// Analizar dimensiones y pre-rellenar K con muestras reales de 16 bits cuando el bloque es par
			if !isFloat && len(chunk) >= 16 && len(chunk)%2 == 0 {
				effStep = 2
				effBE = sugBE
				out.BigEndian = sugBE
				out.Formato = formatoDesdeVista(2, signed, false)
			}
		}
	}

	n := len(chunk) / effStep
	vals := make([]float64, n)
	minV, maxV := math.Inf(1), math.Inf(-1)
	for i := 0; i < n; i++ {
		v := leerMuestraOnda(chunk[i*effStep:(i+1)*effStep], effStep, effBE, signed, isFloat)
		vals[i] = v
		if v < minV {
			minV = v
		}
		if v > maxV {
			maxV = v
		}
	}
	span := maxV - minV
	if span < 1e-6 || out.Entropia < 0.25 {
		out.EsRuido = true
		out.TipoMapa = "Constante / Vacío"
		out.Resumen = fmt.Sprintf("Zona plana (%d muestras, H=%.1f)", n, out.Entropia)
		return out
	}

	// Helper para añadir sugerencia de formato al resumen si difiere de la vista actual
	addFmtHint := func(base string) string {
		if out.FormatoSugerido != "" {
			return base + " [Sug: " + out.FormatoSugerido + "]"
		}
		return base
	}

	// 1D Monotone Axis / Breakpoint check (RPM, Carga, Temp, Presión...)
	if n >= 4 && n <= 32 {
		asc, desc := 0, 0
		for i := 0; i < n-1; i++ {
			if vals[i+1] > vals[i] {
				asc++
			} else if vals[i+1] < vals[i] {
				desc++
			}
		}
		if asc == n-1 || (asc >= n-2 && desc == 0) {
			tipo, unit, _ := ClasificarVectorEjeConPerfil(vals, perfil)
			if tipo == "" || tipo == "Unknown" {
				tipo = "Eje / Breakpoints"
			}
			out.Valido = true
			out.EsEje1D = true
			out.Filas = 1
			out.Cols = n
			out.Confianza = 88
			if unit != "" && unit != "raw" {
				out.Confianza = 94
			}
			out.TipoMapa = tipo
			out.Unidad = unit
			out.Resumen = addFmtHint(fmt.Sprintf("Eje 1x%d (%d%%) — %s", n, out.Confianza, tipo))
			return out
		}
	}

	// === ETAPA 3: Autocorrelación de retardos (k=4..32) + Laplaciano 2D (2ª derivada) ===
	lagScores := autocorrelacionRetardos(vals, 4, 32)
	candCols := []int{16, 15, 12, 8, 20, 10, 14, 13, 6, 24, 32, 9, 7, 5, 4, 18}
	bestScore := -1.0
	bestLap := 1.0
	bestR, bestC := 0, 0

	for _, c := range candCols {
		if n < c*2 {
			continue
		}
		r := n / c
		if r < 2 || r > 64 {
			continue
		}
		remFrac := float64(n-r*c) / float64(n)
		if remFrac > 0.14 {
			continue
		}
		sub := vals[:r*c]
		corr := correlacionFilas2D(sub, r, c)
		gradSmooth := suavidadInterna2D(sub, r, c, span)
		lapEnergy := energiaLaplaciano2D(sub, r, c, span)
		lapSmooth := clampF64(1.0-lapEnergy*1.85, 0, 1)
		lagBonus := 0.0
		if c < len(lagScores) && lagScores[c] > 0.25 {
			lagBonus = lagScores[c] * 0.10
		}

		// En bloques muy cortos (<16 muestras), exigir correlación fuerte entre filas para no confundir curvas 1D con 3x4
		if r*c < 16 && corr < 0.65 {
			continue
		}
		// Combinación matemática: periodicidad filas (38%) + Laplaciano 2D (34%) + gradiente (28%)
		score := corr*0.38 + lapSmooth*0.34 + gradSmooth*0.28 + lagBonus - remFrac*0.45
		if n%c == 0 {
			score += 0.07
		}
		if (c == 16 || c == 12 || c == 8 || c == 15 || c == 20) && (r == 16 || r == 12 || r == 8 || r == 15 || r == 10 || r == 20) {
			score += 0.03
		}
		// Penalización si la entropía sugiere cifrado/código aleatorio sin periodicidad fuerte
		if out.Entropia > 7.35 && corr < 0.72 {
			score -= 0.25
		}
		if score > bestScore {
			bestScore = score
			bestLap = lapEnergy
			bestR = r
			bestC = c
		}
	}
	out.Laplaciano = bestLap

	// === ETAPA 5: Perfilado de distribución (Histograma) + Ejes + Clasificación física ECU ===
	// Rechazar tablas uniformes/CRC/ruido si el histograma es completamente plano y el Laplaciano es alto
	unif := uniformidadHistograma(vals, minV, maxV)
	if bestR >= 2 && bestC >= 4 && bestScore >= 0.50 && !(unif > 0.90 && bestLap > 0.35) {
		conf := int(math.Round(clampF64(bestScore*98.0, 52, 99)))
		out.Valido = true
		out.Filas = bestR
		out.Cols = bestC
		out.Confianza = conf
		out.TipoMapa = "Mapa 2D/3D"
		out.Unidad = "raw"

		mat := make([][]float64, bestR)
		for i := 0; i < bestR; i++ {
			mat[i] = make([]float64, bestC)
			copy(mat[i], vals[i*bestC:(i+1)*bestC])
		}
		rawAll := img.ABin()
		base := uint64(0)
		if len(img.Segmentos) > 0 {
			base = img.Segmentos[0].Inicio
		}
		tx, ty := "", ""
		if startAddr >= base && effStep <= 2 {
			dataOff := int(startAddr - base)
			ay, ax := BuscarEjesCercanos(rawAll, dataOff, bestR, bestC, effStep == 2, effBE)
			if len(ax) == bestC {
				tipo, _, esc := ClasificarVectorEjeConPerfil(ax, perfil)
				if tipo != "Generic Axis" && tipo != "Unknown" {
					out.EjeX = esc
					out.EjeXNombre = tipo
					tx = tipo
				}
			}
			if len(ay) == bestR {
				tipo, _, esc := ClasificarVectorEjeConPerfil(ay, perfil)
				if tipo != "Generic Axis" && tipo != "Unknown" {
					out.EjeY = esc
					out.EjeYNombre = tipo
					ty = tipo
				}
			}
		}
		tipoZ, unitZ, _, _ := ClasificarMapaZ(mat, tx, ty, perfil)
		if tipoZ != "" && tipoZ != "Mapa Genérico" && unitZ != "raw" {
			out.TipoMapa = tipoZ
			out.Unidad = unitZ
			if out.Confianza < 96 {
				out.Confianza += 3
			}
		} else if monoR, monoC := monotonicidadMatriz2D(mat); monoR > 0.78 && monoC > 0.78 {
			out.TipoMapa = "Mapa 2D/3D (Superficie Monotónica)"
		}
		hasAxes := len(out.EjeX) > 0 || len(out.EjeY) > 0
		out.Surface = ComputeMapSurfaceStats(mat, out.Formato, hasAxes)
		out.HasSurface = true
		g8, rMin, rMax, rP10, rP90 := ComputeMapSurface8x8AndRawStats(mat)
		out.Surface8x8 = g8
		out.HasSurface8x8 = true
		out.RawMin, out.RawMax, out.RawP10, out.RawP90 = rMin, rMax, rP10, rP90
		out.HasRawRange = true
		if tb := img.TotalBytes(); tb > 0 {
			base := uint64(0)
			if len(img.Segmentos) > 0 {
				base = img.Segmentos[0].Inicio
			}
			if startAddr >= base {
				out.ROMOffset = clamp01(float32(float64(startAddr-base) / float64(tb)))
			}
		}
		if out.Unidad != "" && out.Unidad != "raw" {
			out.Resumen = addFmtHint(fmt.Sprintf("Firma: %dx%d (%d%%) — %s [%s]", out.Filas, out.Cols, out.Confianza, out.TipoMapa, out.Unidad))
		} else {
			out.Resumen = addFmtHint(fmt.Sprintf("Firma: %dx%d (%d%%) — %s", out.Filas, out.Cols, out.Confianza, out.TipoMapa))
		}
		return out
	}

	// Evaluar curva / limitador 1D suave (p. ej. Limitador de par, Boost 1D, N75 1D)
	if n >= 6 && n <= 48 {
		smooth1D := suavidad1D(vals, span)
		if smooth1D >= 0.62 {
			conf := int(math.Round(clampF64(smooth1D*95.0, 55, 94)))
			out.Valido = true
			out.EsCurva1D = true
			out.Filas = 1
			out.Cols = n
			out.Confianza = conf
			out.TipoMapa = "Curva / Limitador 1D"
			out.Unidad = "raw"
			mat1D := [][]float64{vals}
			out.Surface = ComputeMapSurfaceStats(mat1D, out.Formato, len(out.EjeX) > 0)
			out.HasSurface = true
			g8, rMin, rMax, rP10, rP90 := ComputeMapSurface8x8AndRawStats(mat1D)
			out.Surface8x8 = g8
			out.HasSurface8x8 = true
			out.RawMin, out.RawMax, out.RawP10, out.RawP90 = rMin, rMax, rP10, rP90
			out.HasRawRange = true
			if tb := img.TotalBytes(); tb > 0 {
				base := uint64(0)
				if len(img.Segmentos) > 0 {
					base = img.Segmentos[0].Inicio
				}
				if startAddr >= base {
					out.ROMOffset = clamp01(float32(float64(startAddr-base) / float64(tb)))
				}
			}
			out.Resumen = addFmtHint(fmt.Sprintf("Firma: 1x%d (%d%%) — %s", n, conf, out.TipoMapa))
			return out
		}
	}

	out.EsRuido = true
	out.TipoMapa = "Sin patrón claro (código/datos)"
	out.Confianza = int(math.Round(clampF64(bestScore*100.0, 0, 45)))
	out.Resumen = addFmtHint(fmt.Sprintf("Sin firma clara (%d muestras, H=%.1f)", n, out.Entropia))
	return out
}

// === ETAPA 4: Change-Point / Snap-to-Map bajo demanda (tecla 'E' en 2D Bin HD) ===

// ExpandirOndaAMapaConPunteros combina la expansión de bordes por puntos de cambio
// con límites exactos al byte de la tabla maestra de punteros (A9 / Zeiger) si está disponible.
func ExpandirOndaAMapaConPunteros(img *MemoryImage, seedAddr uint64, step int, bigEnd, signed, isFloat bool, perfil PerfilECU, pt PointerTableInfo) (startAddr, endAddr uint64, match WaveformMapMatch, ok bool) {
	if pt.Found && img != nil && len(img.Segmentos) > 0 {
		base := img.Segmentos[0].Inicio
		if seedAddr >= base {
			fileOff := seedAddr - base
			if e, found := pt.BuscarEntradaPorOffset(fileOff, uint64(step*2)); found && e.SpanBytes >= step*2 && e.SpanBytes <= 4096 {
				sAddr := base + e.TargetOffset
				eAddr := base + e.TargetOffset + uint64(e.SpanBytes-step)
				m := AnalizarOndaSeleccion(img, sAddr, eAddr, step, bigEnd, signed, isFloat, perfil)
				if m.Valido || e.SpanBytes <= 64 {
					m.Valido = true
					if m.Confianza < 88 {
						m.Confianza = 92
					}
					m.Resumen = fmt.Sprintf("[A9 0x%08X] %s", e.RawPtr, m.Resumen)
					return sAddr, eAddr, m, true
				}
			}
		}
	}
	return ExpandirOndaAMapa(img, seedAddr, step, bigEnd, signed, isFloat, perfil)
}

// ExpandirOndaAMapa expande desde una dirección clicada/semilla hacia izquierda y derecha
// usando detección de puntos de cambio (zonas planas + saltos bruscos de varianza/gradiente)
// para localizar el inicio y fin exacto de la forma de onda de mapa en el binario.
func ExpandirOndaAMapa(img *MemoryImage, seedAddr uint64, step int, bigEnd, signed, isFloat bool, perfil PerfilECU) (startAddr, endAddr uint64, match WaveformMapMatch, ok bool) {
	if img == nil || len(img.Segmentos) == 0 {
		return seedAddr, seedAddr, WaveformMapMatch{}, false
	}
	if step != 1 && step != 2 && step != 4 {
		step = 1
	}
	base := img.Segmentos[0].Inicio
	total := uint64(img.TotalBytes())
	if seedAddr < base || seedAddr >= base+total {
		return seedAddr, seedAddr, WaveformMapMatch{}, false
	}
	// Alinear semilla al paso de muestra
	relSeed := ((seedAddr - base) / uint64(step)) * uint64(step)
	winRadius := uint64(1024 * step)
	relStart := uint64(0)
	if relSeed > winRadius {
		relStart = relSeed - winRadius
	}
	relEnd := relSeed + winRadius
	if relEnd > total {
		relEnd = (total / uint64(step)) * uint64(step)
	}
	chunk, err := img.Read(base+relStart, int(relEnd-relStart))
	if err != nil || len(chunk) < step*8 {
		return seedAddr, seedAddr, WaveformMapMatch{}, false
	}
	n := len(chunk) / step
	vals := make([]float64, n)
	for i := 0; i < n; i++ {
		vals[i] = leerMuestraOnda(chunk[i*step:(i+1)*step], step, bigEnd, signed, isFloat)
	}
	idxSeed := int((relSeed - relStart) / uint64(step))
	if idxSeed < 0 || idxSeed >= n {
		return seedAddr, seedAddr, WaveformMapMatch{}, false
	}

	// Estimar escala local alrededor de la semilla (ventana ±16 muestras)
	l0 := maxIntLocal(0, idxSeed-16)
	l1 := minIntLocal(n-1, idxSeed+16)
	locMin, locMax := vals[idxSeed], vals[idxSeed]
	var locDiffSum float64
	for i := l0; i <= l1; i++ {
		if vals[i] < locMin {
			locMin = vals[i]
		}
		if vals[i] > locMax {
			locMax = vals[i]
		}
		if i > l0 {
			locDiffSum += math.Abs(vals[i] - vals[i-1])
		}
	}
	locSpan := locMax - locMin
	if locSpan < 1e-6 {
		return seedAddr, seedAddr, WaveformMapMatch{}, false
	}
	avgLocalStep := locDiffSum / float64(maxIntLocal(1, l1-l0))
	flatEps := math.Max(1.0, locSpan*0.015)

	// Función auxiliar: detecta si una corrida de 4 muestras es zona plana (relleno 00/FF o separador)
	esCorridaPlana := func(pos int) bool {
		if pos < 0 || pos+3 >= n {
			return true
		}
		mn, mx := vals[pos], vals[pos]
		for k := 1; k < 4; k++ {
			if vals[pos+k] < mn {
				mn = vals[pos+k]
			}
			if vals[pos+k] > mx {
				mx = vals[pos+k]
			}
		}
		return (mx - mn) <= flatEps && (math.Abs(mn) < flatEps || math.Abs(mx-255) < flatEps || math.Abs(mx-65535) < flatEps)
	}

	// Función auxiliar: detecta salto brusco de régimen (change-point CUSUM local de media/gradiente)
	esSaltoRegimen := func(pos int) bool {
		if pos < 4 || pos+4 >= n {
			return false
		}
		var dLeft, dRight float64
		for k := 1; k <= 4; k++ {
			dLeft += math.Abs(vals[pos-k+1] - vals[pos-k])
			dRight += math.Abs(vals[pos+k] - vals[pos+k-1])
		}
		dLeft /= 4.0
		dRight /= 4.0
		// Cambio drástico de rugosidad (>4.5x respecto al paso local) indica frontera mapa <-> código aleatorio
		if avgLocalStep > 0 && (dRight > avgLocalStep*4.5 && dLeft < avgLocalStep*2.2 || dLeft > avgLocalStep*4.5 && dRight < avgLocalStep*2.2) {
			return true
		}
		return false
	}

	// Expandir izquierda hasta frontera
	left := idxSeed
	for left > 0 && idxSeed-left < 512 {
		if left >= 4 && esCorridaPlana(left-4) {
			break
		}
		if esSaltoRegimen(left) && idxSeed-left >= 8 {
			break
		}
		left--
	}
	// Recortar ceros/relleno exactos en el borde izquierdo
	for left < idxSeed && (math.Abs(vals[left]) < flatEps || math.Abs(vals[left]-255) < flatEps || math.Abs(vals[left]-65535) < flatEps) {
		if left+1 < n && math.Abs(vals[left+1]-vals[left]) <= flatEps {
			left++
		} else {
			break
		}
	}

	// Expandir derecha hasta frontera
	right := idxSeed
	for right+1 < n && right-idxSeed < 512 {
		if right+4 < n && esCorridaPlana(right+1) {
			break
		}
		if esSaltoRegimen(right) && right-idxSeed >= 8 {
			break
		}
		right++
	}
	// Recortar ceros/relleno exactos en el borde derecho
	for right > idxSeed && (math.Abs(vals[right]) < flatEps || math.Abs(vals[right]-255) < flatEps || math.Abs(vals[right]-65535) < flatEps) {
		if right-1 >= 0 && math.Abs(vals[right]-vals[right-1]) <= flatEps {
			right--
		} else {
			break
		}
	}

	if right-left+1 < 6 {
		return seedAddr, seedAddr, WaveformMapMatch{}, false
	}
	sAddr := base + relStart + uint64(left*step)
	eAddr := base + relStart + uint64(right*step)
	m := AnalizarOndaSeleccion(img, sAddr, eAddr, step, bigEnd, signed, isFloat, perfil)
	// Si el analizador encontró una matriz exacta RxC ligeramente menor por resto en el borde derecho, ajustar al múltiplo exacto
	if m.Valido && m.Filas >= 2 && m.Cols >= 4 {
		exactLen := m.Filas * m.Cols
		curLen := right - left + 1
		if curLen > exactLen && curLen-exactLen <= m.Cols/2 {
			eAddr = sAddr + uint64((exactLen-1)*step)
			m = AnalizarOndaSeleccion(img, sAddr, eAddr, step, bigEnd, signed, isFloat, perfil)
		}
	}
	return sAddr, eAddr, m, true
}

// === FUNCIONES MATEMÁTICAS DE SOPORTE ===

// entropiaShannonBytes calcula la entropía de Shannon H en bits/byte [0..8].
func entropiaShannonBytes(b []byte) float64 {
	if len(b) == 0 {
		return 0
	}
	var freq [256]int
	for _, v := range b {
		freq[v]++
	}
	invN := 1.0 / float64(len(b))
	var h float64
	for _, c := range freq {
		if c > 0 {
			p := float64(c) * invN
			h -= p * math.Log2(p)
		}
	}
	return h
}

// detectarFormatoBytesOnda compara entropía y suavidad de bytes pares vs impares
// para distinguir 8-bit, 16-bit LoHi (byte alto = impar) y 16-bit HiLo (byte alto = par).
func detectarFormatoBytesOnda(chunk []byte) (step int, bigEnd bool, conf float64) {
	if len(chunk) < 32 {
		return 1, false, 0
	}
	pairs := len(chunk) / 2
	even := make([]byte, pairs)
	odd := make([]byte, pairs)
	for i := 0; i < pairs; i++ {
		even[i] = chunk[i*2]
		odd[i] = chunk[i*2+1]
	}
	hEven := entropiaShannonBytes(even)
	hOdd := entropiaShannonBytes(odd)

	var dEven, dOdd float64
	for i := 1; i < pairs; i++ {
		dEven += math.Abs(float64(even[i]) - float64(even[i-1]))
		dOdd += math.Abs(float64(odd[i]) - float64(odd[i-1]))
	}
	dEven /= float64(maxIntLocal(1, pairs-1))
	dOdd /= float64(maxIntLocal(1, pairs-1))

	// En 16-bit LoHi: los bytes impares (MSB) tienen entropía y saltos mucho menores que los pares (LSB)
	if hEven-hOdd >= 1.1 && dEven > dOdd*1.8+2.0 {
		c := clampF64((hEven-hOdd)/3.0, 0.65, 0.98)
		return 2, false, c
	}
	// En 16-bit HiLo: los bytes pares (MSB) tienen entropía y saltos mucho menores que los impares (LSB)
	if hOdd-hEven >= 1.1 && dOdd > dEven*1.8+2.0 {
		c := clampF64((hOdd-hEven)/3.0, 0.65, 0.98)
		return 2, true, c
	}
	return 1, false, 0.5
}

// autocorrelacionRetardos calcula la autocorrelación normalizada en retardos [minLag..maxLag]
// sobre la primera diferencia de la señal para detectar periodicidad de filas (stride C).
func autocorrelacionRetardos(vals []float64, minLag, maxLag int) []float64 {
	res := make([]float64, maxLag+1)
	if len(vals) < minLag*2+2 {
		return res
	}
	diffs := make([]float64, len(vals)-1)
	var mean float64
	for i := range diffs {
		diffs[i] = vals[i+1] - vals[i]
		mean += diffs[i]
	}
	mean /= float64(len(diffs))
	var energy float64
	for i := range diffs {
		diffs[i] -= mean
		energy += diffs[i] * diffs[i]
	}
	if energy <= 1e-9 {
		return res
	}
	for k := minLag; k <= maxLag && k < len(diffs)-2; k++ {
		var num, e1, e2 float64
		lim := len(diffs) - k
		for i := 0; i < lim; i++ {
			a, b := diffs[i], diffs[i+k]
			num += a * b
			e1 += a * a
			e2 += b * b
		}
		if e1 > 1e-9 && e2 > 1e-9 {
			r := num / math.Sqrt(e1*e2)
			if r > 0 {
				res[k] = r
			}
		}
	}
	return res
}

// energiaLaplaciano2D calcula la 2ª derivada discreta normalizada |f(r-1,c)+f(r+1,c)+f(r,c-1)+f(r,c+1)-4f(r,c)| / (4*span).
// Es mínima en superficies calibradas con el ancho C exacto y se dispara si el ancho C está desfasado.
func energiaLaplaciano2D(vals []float64, r, c int, span float64) float64 {
	if span <= 1e-9 || r < 2 || c < 2 {
		return 1.0
	}
	var sum float64
	cnt := 0
	for i := 0; i < r; i++ {
		for j := 0; j < c; j++ {
			center := vals[i*c+j]
			if i > 0 && i+1 < r && j > 0 && j+1 < c {
				lap := vals[(i-1)*c+j] + vals[(i+1)*c+j] + vals[i*c+j-1] + vals[i*c+j+1] - 4.0*center
				sum += math.Abs(lap) / (4.0 * span)
				cnt++
			} else if j > 0 && j+1 < c {
				lap := vals[i*c+j-1] + vals[i*c+j+1] - 2.0*center
				sum += math.Abs(lap) / (2.0 * span)
				cnt++
			} else if i > 0 && i+1 < r {
				lap := vals[(i-1)*c+j] + vals[(i+1)*c+j] - 2.0*center
				sum += math.Abs(lap) / (2.0 * span)
				cnt++
			}
		}
	}
	if cnt == 0 {
		return 1.0
	}
	return sum / float64(cnt)
}

// uniformidadHistograma devuelve 1.0 si los valores se reparten uniformemente en 16 bins (ruido/CRC),
// y valores más bajos si están concentrados en rangos físicos acotados.
func uniformidadHistograma(vals []float64, minV, maxV float64) float64 {
	if len(vals) < 16 || maxV-minV <= 1e-9 {
		return 0
	}
	var bins [16]int
	span := maxV - minV
	for _, v := range vals {
		idx := int((v - minV) / span * 15.999)
		if idx < 0 {
			idx = 0
		} else if idx > 15 {
			idx = 15
		}
		bins[idx]++
	}
	invN := 1.0 / float64(len(vals))
	var h float64
	for _, c := range bins {
		if c > 0 {
			p := float64(c) * invN
			h -= p * math.Log2(p)
		}
	}
	return h / 4.0 // log2(16) = 4.0
}

func monotonicidadMatriz2D(mat [][]float64) (monoRow, monoCol float64) {
	r := len(mat)
	if r < 2 || len(mat[0]) < 2 {
		return 0, 0
	}
	c := len(mat[0])
	var rScore, cScore float64
	for i := 0; i < r; i++ {
		inc, dec := 0, 0
		for j := 0; j < c-1; j++ {
			if mat[i][j+1] >= mat[i][j] {
				inc++
			}
			if mat[i][j+1] <= mat[i][j] {
				dec++
			}
		}
		best := inc
		if dec > best {
			best = dec
		}
		rScore += float64(best) / float64(c-1)
	}
	for j := 0; j < c; j++ {
		inc, dec := 0, 0
		for i := 0; i < r-1; i++ {
			if mat[i+1][j] >= mat[i][j] {
				inc++
			}
			if mat[i+1][j] <= mat[i][j] {
				dec++
			}
		}
		best := inc
		if dec > best {
			best = dec
		}
		cScore += float64(best) / float64(r-1)
	}
	return rScore / float64(r), cScore / float64(c)
}

func formatoDesdeVista(step int, signed, isFloat bool) ValueFormat {
	if isFloat && step == 4 {
		return FormatFloat
	}
	switch step {
	case 1:
		if signed {
			return FormatSByte
		}
		return FormatUByte
	case 2:
		if signed {
			return FormatSWord
		}
		return FormatUWord
	case 4:
		if signed {
			return FormatSLong
		}
		return FormatULong
	default:
		return FormatUByte
	}
}

func leerMuestraOnda(b []byte, step int, bigEnd, signed, isFloat bool) float64 {
	if len(b) < step {
		return 0
	}
	if isFloat && step == 4 {
		var u uint32
		if bigEnd {
			u = binary.BigEndian.Uint32(b)
		} else {
			u = binary.LittleEndian.Uint32(b)
		}
		f := float64(math.Float32frombits(u))
		if math.IsNaN(f) || math.IsInf(f, 0) {
			return 0
		}
		return f
	}
	switch step {
	case 1:
		if signed {
			return float64(int8(b[0]))
		}
		return float64(b[0])
	case 2:
		var u uint16
		if bigEnd {
			u = binary.BigEndian.Uint16(b)
		} else {
			u = binary.LittleEndian.Uint16(b)
		}
		if signed {
			return float64(int16(u))
		}
		return float64(u)
	case 4:
		var u uint32
		if bigEnd {
			u = binary.BigEndian.Uint32(b)
		} else {
			u = binary.LittleEndian.Uint32(b)
		}
		if signed {
			return float64(int32(u))
		}
		return float64(u)
	default:
		return float64(b[0])
	}
}

// correlacionFilas2D mide la similitud media de Pearson entre filas adyacentes de una matriz RxC.
func correlacionFilas2D(vals []float64, r, c int) float64 {
	if r < 2 || c < 2 {
		return 0
	}
	var sumCorr float64
	validPairs := 0
	for i := 0; i < r-1; i++ {
		a := vals[i*c : (i+1)*c]
		b := vals[(i+1)*c : (i+2)*c]
		var ma, mb float64
		for j := 0; j < c; j++ {
			ma += a[j]
			mb += b[j]
		}
		ma /= float64(c)
		mb /= float64(c)
		var num, da, db float64
		for j := 0; j < c; j++ {
			xa := a[j] - ma
			xb := b[j] - mb
			num += xa * xb
			da += xa * xa
			db += xb * xb
		}
		if da > 1e-9 && db > 1e-9 {
			p := num / math.Sqrt(da*db)
			if p < 0 {
				p = 0
			}
			sumCorr += p
			validPairs++
		} else if da <= 1e-9 && db <= 1e-9 {
			sumCorr += 0.65
			validPairs++
		}
	}
	if validPairs == 0 {
		return 0
	}
	return sumCorr / float64(validPairs)
}

func suavidadInterna2D(vals []float64, r, c int, span float64) float64 {
	if span <= 1e-9 || r < 2 || c < 2 {
		return 0
	}
	var sumDiff float64
	cnt := 0
	for i := 0; i < r; i++ {
		for j := 0; j < c; j++ {
			v := vals[i*c+j]
			if j+1 < c {
				sumDiff += math.Abs(vals[i*c+j+1]-v) / span
				cnt++
			}
			if i+1 < r {
				sumDiff += math.Abs(vals[(i+1)*c+j]-v) / span
				cnt++
			}
		}
	}
	if cnt == 0 {
		return 0
	}
	avgStep := sumDiff / float64(cnt)
	return clampF64(1.0-avgStep*2.4, 0, 1)
}

func suavidad1D(vals []float64, span float64) float64 {
	if len(vals) < 3 || span <= 1e-9 {
		return 0
	}
	var sumStep float64
	for i := 0; i < len(vals)-1; i++ {
		sumStep += math.Abs(vals[i+1]-vals[i]) / span
	}
	avg := sumStep / float64(len(vals)-1)
	return clampF64(1.0-avg*2.2, 0, 1)
}

func maxIntLocal(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func minIntLocal(a, b int) int {
	if a < b {
		return a
	}
	return b
}
