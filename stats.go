package binols

import (
	"fmt"
	"math"
	"sort"
	"strings"
)

// ParFrecuencia representa un valor de byte y su cuenta de apariciones.
type ParFrecuencia struct {
	Valor  byte
	Cuenta int
}

// Estadisticas contiene la distribucion de bytes de una imagen binaria.
type Estadisticas struct {
	Total      int
	Relleno    byte
	RellenoPct float64
	Min        byte
	Max        byte
	Media      float64
	Desviacion float64
	Distintos  int
	Histograma [256]int
}

// PorcentajeDe devuelve el porcentaje de ocupacion de un valor de byte.
func (e *Estadisticas) PorcentajeDe(valor byte) float64 {
	if e.Total == 0 {
		return 0.0
	}
	return float64(e.Histograma[valor]) * 100.0 / float64(e.Total)
}

// MasFrecuentes devuelve hasta n valores mas frecuentes (cuenta desc, valor asc).
func (e *Estadisticas) MasFrecuentes(n int) []ParFrecuencia {
	v := make([]ParFrecuencia, 0, e.Distintos)
	for i := 0; i < 256; i++ {
		if e.Histograma[i] > 0 {
			v = append(v, ParFrecuencia{Valor: byte(i), Cuenta: e.Histograma[i]})
		}
	}
	sort.Slice(v, func(i, j int) bool {
		if v[i].Cuenta != v[j].Cuenta {
			return v[i].Cuenta > v[j].Cuenta
		}
		return v[i].Valor < v[j].Valor
	})
	if len(v) > n {
		v = v[:n]
	}
	return v
}

// CalcularEstadisticas calcula el histograma y estadisticas basicas de una imagen.
func CalcularEstadisticas(img *MemoryImage) Estadisticas {
	var hist [256]int
	total := 0
	suma := 0.0
	suma2 := 0.0
	minVal := byte(255)
	maxVal := byte(0)

	for i := range img.Segmentos {
		for _, b := range img.Segmentos[i].Bytes {
			hist[b]++
			total++
			fb := float64(b)
			suma += fb
			suma2 += fb * fb
			if b < minVal {
				minVal = b
			}
			if b > maxVal {
				maxVal = b
			}
		}
	}

	var relleno byte
	var rellenoPct float64
	if total > 0 {
		mejor := 0
		for i := 0; i < 256; i++ {
			if hist[i] > mejor {
				mejor = hist[i]
				relleno = byte(i)
			}
		}
		rellenoPct = float64(mejor) * 100.0 / float64(total)
	}

	var media, desviacion float64
	if total > 0 {
		media = suma / float64(total)
		v := suma2/float64(total) - media*media
		if v < 0.0 {
			v = 0.0
		}
		desviacion = math.Sqrt(v)
	}

	distintos := 0
	for i := 0; i < 256; i++ {
		if hist[i] > 0 {
			distintos++
		}
	}

	return Estadisticas{
		Total:      total,
		Relleno:    relleno,
		RellenoPct: rellenoPct,
		Min:        minVal,
		Max:        maxVal,
		Media:      media,
		Desviacion: desviacion,
		Distintos:  distintos,
		Histograma: hist,
	}
}

// RangoCobertura representa un rango cubierto [Inicio, Fin).
type RangoCobertura struct {
	Inicio uint64
	Fin    uint64
}

// Cobertura almacena rangos ordenados y sin solapes cubiertos por mapas.
type Cobertura struct {
	Rangos []RangoCobertura
}

// Anade agrega un rango valido a la cobertura.
func (c *Cobertura) Anade(inicio, fin uint64) {
	if fin > inicio {
		c.Rangos = append(c.Rangos, RangoCobertura{Inicio: inicio, Fin: fin})
	}
}

// Normaliza ordena y fusiona rangos solapados o contiguos.
func (c *Cobertura) Normaliza() {
	sort.Slice(c.Rangos, func(i, j int) bool {
		if c.Rangos[i].Inicio != c.Rangos[j].Inicio {
			return c.Rangos[i].Inicio < c.Rangos[j].Inicio
		}
		return c.Rangos[i].Fin < c.Rangos[j].Fin
	})
	out := make([]RangoCobertura, 0, len(c.Rangos))
	for _, r := range c.Rangos {
		if n := len(out); n > 0 && r.Inicio <= out[n-1].Fin {
			if r.Fin > out[n-1].Fin {
				out[n-1].Fin = r.Fin
			}
		} else {
			out = append(out, r)
		}
	}
	c.Rangos = out
}

// Cubre devuelve true si direccion pertenece a algun rango cubierto.
func (c *Cobertura) Cubre(direccion uint64) bool {
	lo, hi := 0, len(c.Rangos)
	for lo < hi {
		mid := lo + (hi-lo)/2
		r := c.Rangos[mid]
		if direccion < r.Inicio {
			hi = mid
		} else if direccion >= r.Fin {
			lo = mid + 1
		} else {
			return true
		}
	}
	return false
}

// BytesCubiertos devuelve el total de bytes cubiertos.
func (c *Cobertura) BytesCubiertos() uint64 {
	var total uint64
	for _, r := range c.Rangos {
		total += r.Fin - r.Inicio
	}
	return total
}

// CoberturaDeEcu deriva la cobertura completa de las caracteristicas declaradas en ecu
// multiplicando el tamano de elemento por el producto de sus dimensiones (curvas y mapas 2D/3D).
func CoberturaDeEcu(ecu *Ecu) Cobertura {
	var c Cobertura
	for i := range ecu.Caracteristicas {
		ch := &ecu.Caracteristicas[i]
		if ch.Address != nil {
			tam := ch.Format.Tamano()
			if tam < 1 {
				tam = 1
			}
			elems := uint64(1)
			for _, d := range ch.Dims {
				if d > 0 {
					elems *= uint64(d)
				}
			}
			c.Anade(*ch.Address, *ch.Address+uint64(tam)*elems)
		}
	}
	c.Normaliza()
	return c
}

// CambioByte representa un byte que difiere entre dos imagenes.
type CambioByte struct {
	Direccion uint64
	Antes     byte
	Despues   byte
}

// BloqueShadow representa un bloque contiguo de bytes cambiados.
type BloqueShadow struct {
	Inicio uint64
	Fin    uint64
	Cuenta int
}

// CambiosTotales devuelve todos los bytes que difieren entre imgA e imgB.
func CambiosTotales(imgA, imgB *MemoryImage) []CambioByte {
	var out []CambioByte
	for si := range imgA.Segmentos {
		s := &imgA.Segmentos[si]
		for i, a := range s.Bytes {
			addr := s.Inicio + uint64(i)
			if b, ok := imgB.Byte(addr); ok && a != b {
				out = append(out, CambioByte{Direccion: addr, Antes: a, Despues: b})
			}
		}
	}
	return out
}

// CambiosVisibles devuelve los cambios explicados por la cobertura.
func CambiosVisibles(imgA, imgB *MemoryImage, cob *Cobertura) []CambioByte {
	var out []CambioByte
	for _, c := range CambiosTotales(imgA, imgB) {
		if cob.Cubre(c.Direccion) {
			out = append(out, c)
		}
	}
	return out
}

// CambiosOcultos devuelve los cambios fuera de la cobertura (shadow data).
func CambiosOcultos(imgA, imgB *MemoryImage, cob *Cobertura) []CambioByte {
	var out []CambioByte
	for _, c := range CambiosTotales(imgA, imgB) {
		if !cob.Cubre(c.Direccion) {
			out = append(out, c)
		}
	}
	return out
}

// AgruparCambios agrupa cambios consecutivos en bloques contiguos.
func AgruparCambios(cambios []CambioByte) []BloqueShadow {
	var out []BloqueShadow
	hasActual := false
	var actual BloqueShadow
	for _, c := range cambios {
		if hasActual && c.Direccion == actual.Fin {
			actual.Fin = c.Direccion + 1
			actual.Cuenta++
		} else {
			if hasActual {
				out = append(out, actual)
			}
			actual = BloqueShadow{Inicio: c.Direccion, Fin: c.Direccion + 1, Cuenta: 1}
			hasActual = true
		}
	}
	if hasActual {
		out = append(out, actual)
	}
	return out
}

// ResumenShadow devuelve el resumen legible de los cambios ocultos.
func ResumenShadow(cambios []CambioByte) string {
	if len(cambios) == 0 {
		return "sin shadow data (todos los cambios estan cubiertos por los mapas)"
	}
	bloques := AgruparCambios(cambios)
	partes := make([]string, len(bloques))
	for i, b := range bloques {
		partes[i] = fmt.Sprintf("%X..%X (%d)", b.Inicio, b.Fin, b.Cuenta)
	}
	return fmt.Sprintf("%d bytes ocultos en %d bloque(s): %s",
		len(cambios), len(bloques), strings.Join(partes, ", "))
}
