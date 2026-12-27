// Unified 2D/3D renderable map model, automatic rectangular dimension/stride optimizer
// (eliminates diagonal wave artifacts in 12x16 vs 16x12 maps), and synchronized thermal
// palette with optional inversion for Diesel AFR/Lambda tables.
// Pure Go standard library, zero external dependencies.
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package binols

import (
	"image/color"
	"math"
)

// MapaRenderizable es la estructura única que alimenta tanto la tabla 2D como la malla 3D.
type MapaRenderizable struct {
	Filas       int
	Columnas    int
	EjeYNombre  string
	EjeYUnidad  string
	EjeYValores []float64
	EjeXNombre  string
	EjeXUnidad  string
	EjeXValores []float64
	ZUnidad     string
	ZValores    [][]float64    // Valores ya multiplicados por Factor + Offset
	ZColores    [][]color.RGBA // Color único compartido entre 2D y 3D
	MinZ        float64
	MaxZ        float64
}

// ============================================================================
// 1. AUTO-CORRECCIÓN DE DIMENSIONES (ELIMINA LAS "OLAS DIAGONALES" DEL 3D)
// ============================================================================

// ReconstruirMatrizOptima toma el bloque plano de valores (ej. 192 elementos)
// y prueba las combinaciones posibles (ej. 12x16 vs 16x12) eligiendo la que produce
// una superficie 3D más suave y sin cortes diagonales.
func ReconstruirMatrizOptima(datosPlanos []float64, filasActual, colsActual int) ([][]float64, int, int) {
	if filasActual <= 0 || colsActual <= 0 || len(datosPlanos) == 0 {
		return nil, 0, 0
	}
	matrizA := aMatriz2D(datosPlanos, filasActual, colsActual)

	// Si no es cuadrada, probamos invertir Filas x Columnas (ej. 12x16 -> 16x12)
	if filasActual != colsActual && filasActual*colsActual == len(datosPlanos) {
		matrizB := aMatriz2D(datosPlanos, colsActual, filasActual)

		rugosidadA := calcularRugosidadSuperficie(matrizA)
		rugosidadB := calcularRugosidadSuperficie(matrizB)

		// Si al cambiar las dimensiones (16x12) la superficie 3D es mucho más suave, esa es la real
		if rugosidadA > 1e-9 && rugosidadB < (rugosidadA*0.70) {
			return matrizB, colsActual, filasActual
		}
	}

	return matrizA, filasActual, colsActual
}

func aMatriz2D(planos []float64, filas, cols int) [][]float64 {
	m := make([][]float64, filas)
	for r := 0; r < filas; r++ {
		m[r] = make([]float64, cols)
		for c := 0; c < cols; c++ {
			idx := r*cols + c
			if idx < len(planos) {
				m[r][c] = planos[idx]
			}
		}
	}
	return m
}

// calcularRugosidadSuperficie mide qué tan ondulada o rota está la malla 3D comparando cada celda con sus vecinas.
func calcularRugosidadSuperficie(m [][]float64) float64 {
	var totalDiff float64
	filas := len(m)
	if filas == 0 {
		return 0
	}
	cols := len(m[0])

	for r := 0; r < filas; r++ {
		for c := 0; c < cols; c++ {
			if c > 0 {
				totalDiff += math.Abs(m[r][c] - m[r][c-1])
			}
			if r > 0 {
				totalDiff += math.Abs(m[r][c] - m[r-1][c])
			}
		}
	}
	return totalDiff
}

// ============================================================================
// 2. PALETA DE COLOR UNIFICADA (IDÉNTICA EN TABLA 2D Y SUPERFICIE 3D)
// ============================================================================

// GenerarMapaSincronizado calcula los colores una sola vez usando la misma escala Min..Max
// para que la vista 2D y la vista 3D muestren exactamente los mismos colores.
func GenerarMapaSincronizado(matrizZ [][]float64, factorZ, offsetZ float64, invertirColor bool) *MapaRenderizable {
	filas := len(matrizZ)
	if filas == 0 || len(matrizZ[0]) == 0 {
		return &MapaRenderizable{}
	}
	cols := len(matrizZ[0])
	if factorZ == 0 {
		factorZ = 1.0
	}

	res := &MapaRenderizable{
		Filas:    filas,
		Columnas: cols,
		ZValores: make([][]float64, filas),
		ZColores: make([][]color.RGBA, filas),
		MinZ:     math.MaxFloat64,
		MaxZ:     -math.MaxFloat64,
	}

	// 1. Aplicar Factor + Offset y hallar Min/Max globales reales
	for r := 0; r < filas; r++ {
		res.ZValores[r] = make([]float64, cols)
		for c := 0; c < cols; c++ {
			valReal := math.Round(((matrizZ[r][c]*factorZ)+offsetZ)*100) / 100
			res.ZValores[r][c] = valReal
			if valReal < res.MinZ {
				res.MinZ = valReal
			}
			if valReal > res.MaxZ {
				res.MaxZ = valReal
			}
		}
	}

	// 2. Asignar el mismo color RGBA a cada celda para 2D y vértice 3D
	for r := 0; r < filas; r++ {
		res.ZColores[r] = make([]color.RGBA, cols)
		for c := 0; c < cols; c++ {
			res.ZColores[r][c] = ColorTermicoWinOLS(res.ZValores[r][c], res.MinZ, res.MaxZ, invertirColor)
		}
	}

	return res
}

// ColorTermicoWinOLS genera el gradiente de 5 tramos compartido entre 2D y 3D:
// Azul (0.0) -> Cian (0.25) -> Verde (0.50) -> Amarillo/Naranja (0.75) -> Rojo (1.0).
func ColorTermicoWinOLS(val, minV, maxV float64, invertir bool) color.RGBA {
	if maxV <= minV {
		return color.RGBA{R: 46, G: 139, B: 87, A: 255} // Verde neutro
	}

	t := (val - minV) / (maxV - minV)
	t = math.Max(0.0, math.Min(1.0, t))

	if invertir {
		t = 1.0 - t // Para mapas como AFR / Lambda Diésel
	}

	var r, g, b float64
	switch {
	case t < 0.25: // Azul -> Cian
		local := t / 0.25
		r, g, b = 30, 60+(160*local), 220
	case t < 0.50: // Cian -> Verde
		local := (t - 0.25) / 0.25
		r, g, b = 30, 220, 220-(170*local)
	case t < 0.75: // Verde -> Amarillo/Naranja
		local := (t - 0.50) / 0.25
		r, g, b = 30+(220*local), 220-(40*local), 50-(30*local)
	default: // Naranja -> Rojo intenso
		local := (t - 0.75) / 0.25
		r, g, b = 250, 180-(130*local), 20
	}

	return color.RGBA{
		R: uint8(r),
		G: uint8(g),
		B: uint8(b),
		A: 255,
	}
}
