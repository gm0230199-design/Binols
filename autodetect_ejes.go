// Universal mathematical fingerprint axis classifier, heuristic backward axis scanner,
// and automatic matrix orientation (transpose) detector for raw ECU binaries.
// Pure Go standard library, zero external dependencies.
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package binols

import (
	"encoding/binary"
	"math"
)

// ResultadoAutoDeteccion agrupa los ejes X/Y detectados por huella matemática
// y la recomendación de orientación (transpuesta) de un mapa ECU.
type ResultadoAutoDeteccion struct {
	EjeXTipo     string
	EjeXUnidad   string
	EjeXValores  []float64
	EjeYTipo     string
	EjeYUnidad   string
	EjeYValores  []float64
	CeldaZTipo   string
	CeldaZUnidad string
	FactorZ      float64
	Transpuesto  bool
}

// ============================================================================
// 1. CLASIFICADOR UNIVERSAL POR HUELLA MATEMÁTICA (SIRVE PARA CUALQUIER ECU)
// ============================================================================

// ClasificarVectorEje identifica el tipo físico de un vector de eje (RPM, TPS/APP,
// MAP, Engine Load, IQ Diésel, Rail, Temp, Torque, BattV) probando factores estándar.
func ClasificarVectorEje(crudos []float64) (tipo string, unidad string, escalados []float64) {
	return ClasificarVectorEjeConPerfil(crudos, perfilGenerico())
}

// ClasificarVectorEjeConPerfil clasifica un vector de eje priorizando los factores
// de escala propios de la familia de ECU detectada y cayendo en huellas universales.
func ClasificarVectorEjeConPerfil(crudos []float64, perfil PerfilECU) (tipo string, unidad string, escalados []float64) {
	if len(crudos) < 3 {
		return "Unknown", "-", crudos
	}

	// 0. Probar primero factores específicos de la ECU detectada (si tiene confianza > 0)
	if perfil.Confianza > 0 {
		maxRPM := 11000.0
		if perfil.Combustible == "DSL" {
			maxRPM = 6200.0
		}
		for _, ef := range perfil.FactoresRPM {
			minV := crudos[0]*ef.Factor + ef.Offset
			maxV := crudos[len(crudos)-1]*ef.Factor + ef.Offset
			if minV >= 400 && minV <= 1500 && maxV >= 4000 && maxV <= maxRPM {
				return "RPM", ef.Unidad, aplicarEscala(crudos, ef.Factor, ef.Offset)
			}
		}
		if perfil.Combustible == "DSL" {
			for _, ef := range perfil.FactoresIQ {
				minV := crudos[0]*ef.Factor + ef.Offset
				maxV := crudos[len(crudos)-1]*ef.Factor + ef.Offset
				if minV >= 0 && minV <= 12 && maxV >= 40 && maxV <= 130 {
					return "IQ (Fuel)", ef.Unidad, aplicarEscala(crudos, ef.Factor, ef.Offset)
				}
			}
			for _, ef := range perfil.FactoresRail {
				minV := crudos[0]*ef.Factor + ef.Offset
				maxV := crudos[len(crudos)-1]*ef.Factor + ef.Offset
				if minV >= 150 && minV <= 450 && maxV >= 1200 && maxV <= 2600 {
					return "Rail Pressure", ef.Unidad, aplicarEscala(crudos, ef.Factor, ef.Offset)
				}
			}
		}
		for _, ef := range perfil.FactoresCarga {
			minV := crudos[0]*ef.Factor + ef.Offset
			maxV := crudos[len(crudos)-1]*ef.Factor + ef.Offset
			if minV >= 5 && minV <= 30 && maxV >= 95 && maxV <= 240 {
				return "Engine Load", ef.Unidad, aplicarEscala(crudos, ef.Factor, ef.Offset)
			}
		}
		for _, ef := range perfil.FactoresPresion {
			minV := crudos[0]*ef.Factor + ef.Offset
			maxV := crudos[len(crudos)-1]*ef.Factor + ef.Offset
			if ef.Unidad == "mbar" && minV >= 600 && minV <= 1100 && maxV >= 1800 && maxV <= 3600 {
				return "Boost / MAP", "mbar", aplicarEscala(crudos, ef.Factor, ef.Offset)
			}
			if ef.Unidad == "kPa" && minV >= 15 && minV <= 55 && maxV >= 100 && maxV <= 400 {
				return "MAP (Pressure)", "kPa", aplicarEscala(crudos, ef.Factor, ef.Offset)
			}
		}
		for _, ef := range perfil.FactoresTemp {
			minV := crudos[0]*ef.Factor + ef.Offset
			maxV := crudos[len(crudos)-1]*ef.Factor + ef.Offset
			if minV >= -45 && minV <= 10 && maxV >= 80 && maxV <= 140 {
				return "Temp", ef.Unidad, aplicarEscala(crudos, ef.Factor, ef.Offset)
			}
		}
	}

	// Factores estándar usados por el 99% de fabricantes (Bosch, Denso, Siemens, Delphi, Marelli)
	factores := []float64{1.0, 40.0, 0.25, 0.5, 0.75, 0.1, 0.01, 10.0}

	for _, f := range factores {
		minV := crudos[0] * f
		maxV := crudos[len(crudos)-1] * f

		// 1. Huella de RPM (ej. 600..7500 RPM o 500..5000 en diésel)
		if minV >= 400 && minV <= 1500 && maxV >= 4000 && maxV <= 11000 {
			return "RPM", "RPM", aplicarFactor(crudos, f)
		}

		// 2. Huella de Pedal / Mariposa (0% a 100% exacto)
		if minV >= 0 && minV <= 2 && maxV >= 98 && maxV <= 100.5 {
			return "TPS / APP", "%", aplicarFactor(crudos, f)
		}

		// 3. Huella de Presión MAP (20 kPa vacío a 250-400 kPa turbo)
		if minV >= 15 && minV <= 50 && maxV >= 100 && maxV <= 400 {
			return "MAP (Pressure)", "kPa", aplicarFactor(crudos, f)
		}

		// 4. Huella de Carga Motor (Engine Load 10% a 220%)
		if minV >= 5 && minV <= 30 && maxV >= 100 && maxV <= 240 {
			return "Engine Load", "%", aplicarFactor(crudos, f)
		}

		// 5. Huella de Caudal Diésel IQ (0..100 mg/str) — nunca asignar a motores Gasolina
		if perfil.Combustible != "GAS" && minV >= 0 && minV <= 10 && maxV >= 45 && maxV <= 120 {
			return "IQ (Fuel)", "mg/str", aplicarFactor(crudos, f)
		}

		// 6. Huella de Voltaje Batería (6V a 18V)
		if minV >= 6 && minV <= 10 && maxV >= 14 && maxV <= 18 {
			return "BattV", "V", aplicarFactor(crudos, f)
		}

		// 7. Huella de Boost absoluto en mbar (700..3500 mbar)
		if f == 1.0 && minV >= 700 && minV <= 1150 && maxV >= 1800 && maxV <= 3500 {
			return "Boost / MAP", "mbar", aplicarFactor(crudos, f)
		}

		// 8. Huella de Torque en Nm (0..800 Nm)
		if minV >= 0 && minV <= 50 && maxV >= 250 && maxV <= 900 {
			return "Torque", "Nm", aplicarFactor(crudos, f)
		}
	}

	// 9. Temperatura con offset estándar (-40 °C o Kelvin*0.1 - 273.1)
	if crudos[0] >= 0 && crudos[0] <= 50 && crudos[len(crudos)-1] >= 120 && crudos[len(crudos)-1] <= 180 {
		return "Temp", "°C", aplicarEscala(crudos, 1.0, -40.0)
	}
	if crudos[0] >= 2200 && crudos[0] <= 2900 && crudos[len(crudos)-1] >= 3500 && crudos[len(crudos)-1] <= 4100 {
		return "Temp", "°C", aplicarEscala(crudos, 0.1, -273.1)
	}

	return "Generic Axis", "raw", crudos
}

func aplicarFactor(vals []float64, factor float64) []float64 {
	return aplicarEscala(vals, factor, 0)
}

func aplicarEscala(vals []float64, factor, offset float64) []float64 {
	res := make([]float64, len(vals))
	for i, v := range vals {
		res[i] = math.Round((v*factor+offset)*100) / 100
	}
	return res
}

// ClasificarMapaZ infiere el parámetro físico del eje Z (unidad, factor y offset sugerido)
// combinando el perfil de ECU, los tipos de ejes X/Y y el rango numérico de la matriz.
func ClasificarMapaZ(valores [][]float64, ejeXTipo, ejeYTipo string, perfil PerfilECU) (tipoZ, unidadZ string, factorZ, offsetZ float64) {
	if len(valores) == 0 || len(valores[0]) == 0 {
		return "Value", "raw", 1.0, 0.0
	}
	minV, maxV := valores[0][0], valores[0][0]
	for r := range valores {
		for c := range valores[r] {
			v := valores[r][c]
			if v < minV {
				minV = v
			}
			if v > maxV {
				maxV = v
			}
		}
	}
	if maxV <= minV {
		return "Value", "raw", 1.0, 0.0
	}

	esDSL := perfil.Combustible == "DSL" || ejeXTipo == "IQ (Fuel)" || ejeYTipo == "IQ (Fuel)" || ejeXTipo == "Rail Pressure" || ejeYTipo == "Rail Pressure"
	esGAS := perfil.Combustible == "GAS"

	if esDSL {
		// Presión Rail (0.1 bar -> 150..2500 bar)
		if minV >= 1500 && minV <= 5000 && maxV >= 12000 && maxV <= 26000 {
			return "Rail Pressure", "bar", 0.1, 0.0
		}
		// Boost Target (mbar -> 900..3500 mbar)
		if minV >= 850 && minV <= 1250 && maxV >= 1800 && maxV <= 3600 {
			return "Boost Target", "mbar", 1.0, 0.0
		}
		// Driver Wish / IQ (0.01 mg/str -> 0..110 mg/str)
		if minV >= 0 && minV <= 500 && maxV >= 4000 && maxV <= 11500 {
			return "IQ (Fuel)", "mg/str", 0.01, 0.0
		}
		// Torque (0.1 Nm -> 0..900 Nm)
		if minV >= 0 && minV <= 1000 && maxV >= 2000 && maxV <= 9500 && (ejeXTipo == "RPM" || ejeYTipo == "RPM") {
			return "Torque", "Nm", 0.1, 0.0
		}
	}

	if esGAS {
		// Lambda (0.001 -> 0.65..1.50 λ)
		if minV >= 650 && minV <= 980 && maxV >= 1000 && maxV <= 1600 {
			return "Lambda", "λ", 0.001, 0.0
		}
		// Boost Target en mbar
		if minV >= 850 && minV <= 1250 && maxV >= 1700 && maxV <= 3200 {
			return "Boost Target", "mbar", 1.0, 0.0
		}
		// Avance de encendido 8-bit Bosch (0.75° por LSB)
		if minV >= 0 && minV <= 30 && maxV >= 35 && maxV <= 95 && (ejeXTipo == "RPM" || ejeYTipo == "RPM") {
			return "Timing", "°", 0.75, 0.0
		}
	}

	// Reglas universales de alta precisión (independientes de combustible)
	if minV >= 900 && minV <= 1200 && maxV >= 1900 && maxV <= 3400 && (ejeXTipo == "RPM" || ejeYTipo == "RPM") {
		return "Boost Target", "mbar", 1.0, 0.0
	}
	if minV >= 700 && minV <= 950 && maxV >= 1000 && maxV <= 1350 && (ejeXTipo == "RPM" || ejeYTipo == "RPM") {
		return "Lambda", "λ", 0.001, 0.0
	}
	return "Value", "raw", 1.0, 0.0
}

// ============================================================================
// 2. BUSCADOR HEURÍSTICO DE EJES EN EL ARCHIVO BINARIO (.BIN)
// ============================================================================

// BuscarEjesCercanos escanea hacia atrás desde la dirección del mapa (offsetMapa)
// buscando dos vectores estrictamente crecientes no solapados de longitud `columnas` (ejeX)
// y `filas` (ejeY) dentro de los 2048 bytes previos al mapa.
func BuscarEjesCercanos(bin []byte, offsetMapa, filas, columnas int, es16Bit, bigEndian bool) (ejeY, ejeX []float64) {
	if len(bin) == 0 || offsetMapa <= 0 || filas < 3 || columnas < 3 {
		return nil, nil
	}
	if offsetMapa > len(bin) {
		offsetMapa = len(bin)
	}
	paso := 1
	if es16Bit {
		paso = 2
	}

	inicioBusqueda := offsetMapa - 2048
	if inicioBusqueda < 0 {
		inicioBusqueda = 0
	}

	// Buscar primero el eje más cercano al mapa (ejeX) y luego el anterior (ejeY) sin solaparlos
	var posX int
	ejeX, posX = encontrarVectorCrecientePos(bin, inicioBusqueda, offsetMapa, columnas, paso, bigEndian)
	hastaY := offsetMapa
	if len(ejeX) > 0 && posX > inicioBusqueda {
		hastaY = posX
	}
	ejeY, _ = encontrarVectorCrecientePos(bin, inicioBusqueda, hastaY, filas, paso, bigEndian)

	// Si no se encontró algún eje con el ancho nativo del mapa, probar el ancho alternativo (ej. ejes 16-bit para mapa 8-bit)
	if len(ejeX) == 0 && len(ejeY) == 0 {
		pasoAlt := 2
		if paso == 2 {
			pasoAlt = 1
		}
		ejeX, posX = encontrarVectorCrecientePos(bin, inicioBusqueda, offsetMapa, columnas, pasoAlt, bigEndian)
		hastaY = offsetMapa
		if len(ejeX) > 0 && posX > inicioBusqueda {
			hastaY = posX
		}
		ejeY, _ = encontrarVectorCrecientePos(bin, inicioBusqueda, hastaY, filas, pasoAlt, bigEndian)
	}
	return ejeY, ejeX
}

func encontrarVectorCrecientePos(bin []byte, desde, hasta, longitud, paso int, bigEndian bool) ([]float64, int) {
	bytesNecesarios := longitud * paso
	if hasta-desde < bytesNecesarios {
		return nil, -1
	}
	for pos := hasta - bytesNecesarios; pos >= desde; pos -= paso {
		vec := leerVector(bin, pos, longitud, paso, bigEndian)
		if esEstrictamenteCreciente(vec) {
			return vec, pos
		}
	}
	return nil, -1
}

func leerVector(bin []byte, offset, longitud, paso int, bigEndian bool) []float64 {
	vec := make([]float64, longitud)
	for i := 0; i < longitud; i++ {
		idx := offset + (i * paso)
		if paso == 1 {
			vec[i] = float64(bin[idx])
		} else if bigEndian {
			vec[i] = float64(binary.BigEndian.Uint16(bin[idx : idx+2]))
		} else {
			vec[i] = float64(binary.LittleEndian.Uint16(bin[idx : idx+2]))
		}
	}
	return vec
}

func esEstrictamenteCreciente(vec []float64) bool {
	if len(vec) < 3 {
		return false
	}
	// Descartar vectores llenos de ceros o 0xFF / 0xFFFF
	if vec[0] == vec[len(vec)-1] || vec[len(vec)-1] == 255 || vec[len(vec)-1] == 65535 {
		return false
	}
	for i := 1; i < len(vec); i++ {
		if vec[i] <= vec[i-1] {
			return false
		}
	}
	return true
}

// ============================================================================
// 3. DETECTOR AUTOMÁTICO DE ORIENTACIÓN (EVITA EL ERROR DE DIAGONAL)
// ============================================================================

// DebeTransponer compara la suavidad horizontal vs vertical de la matriz.
// Si al transponer hay menos saltos bruscos (factor < 0.75), devuelve true.
func DebeTransponer(matriz [][]float64) bool {
	filas := len(matriz)
	if filas < 2 {
		return false
	}
	cols := len(matriz[0])
	if cols < 2 {
		return false
	}

	rugosidadActual := calcularRugosidad(matriz)
	if rugosidadActual <= 1e-9 {
		return false
	}

	transpuesta := make([][]float64, cols)
	for c := 0; c < cols; c++ {
		transpuesta[c] = make([]float64, filas)
		for r := 0; r < filas; r++ {
			transpuesta[c][r] = matriz[r][c]
		}
	}
	rugosidadTranspuesta := calcularRugosidad(transpuesta)

	return rugosidadTranspuesta < (rugosidadActual * 0.75)
}

func calcularRugosidad(m [][]float64) float64 {
	var sumaDiff float64
	for r := 0; r < len(m); r++ {
		for c := 1; c < len(m[r]); c++ {
			sumaDiff += math.Abs(m[r][c] - m[r][c-1])
		}
	}
	return sumaDiff
}
