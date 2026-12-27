package binols

import (
	"bytes"
	"fmt"
	"strings"
)

// CambioRestaurado resume un mapa restaurado a sus bytes de fabrica.
type CambioRestaurado struct {
	Nombre          string
	Direccion       uint64
	Celdas          int
	CeldasCambiadas int
}

// OmitidaRestauracion indica un mapa que no se pudo restaurar y el motivo.
type OmitidaRestauracion struct {
	Nombre string
	Motivo string
}

// InformeRestauracion resume el resultado de Restaurar.
type InformeRestauracion struct {
	Restaurados     []CambioRestaurado
	Omitidas        []OmitidaRestauracion
	CeldasCambiadas int
}

func celdasCaracteristica(c *Characteristic) int {
	if len(c.Dims) == 0 {
		return 1
	}
	p := 1
	for _, d := range c.Dims {
		p *= d
	}
	if p < 1 {
		return 1
	}
	return p
}

func enListaFiltro(nombre string, filtro []string) bool {
	for _, f := range filtro {
		if strings.EqualFold(f, nombre) {
			return true
		}
	}
	return false
}

// Restaurar copia de vuelta en destino los bytes de fabrica desde original para los mapas del A2L.
func Restaurar(ecu *Ecu, destino, original *MemoryImage, filtro []string) InformeRestauracion {
	var inf InformeRestauracion
	for i := range ecu.Caracteristicas {
		c := &ecu.Caracteristicas[i]
		if len(filtro) > 0 && !enListaFiltro(c.Nombre, filtro) {
			continue
		}
		if c.Address == nil {
			inf.Omitidas = append(inf.Omitidas, OmitidaRestauracion{
				Nombre: c.Nombre,
				Motivo: "sin ADDRESS: no se sabe donde esta",
			})
			continue
		}
		dir := *c.Address
		nbytes := c.Format.Tamano()
		celdas := celdasCaracteristica(c)
		cambiadas := 0
		fallo := ""
		for idx := 0; idx < celdas; idx++ {
			addr := dir + uint64(idx)*uint64(nbytes)
			fuente, err := original.Read(addr, nbytes)
			if err != nil {
				fallo = fmt.Sprintf("no se puede leer 0x%X del original: %v", addr, err)
				break
			}
			actual, err := destino.Read(addr, nbytes)
			if err != nil {
				fallo = fmt.Sprintf("no se puede leer 0x%X del destino: %v", addr, err)
				break
			}
			if bytes.Equal(actual, fuente) {
				continue
			}
			if err := destino.Write(addr, fuente); err != nil {
				fallo = fmt.Sprintf("no se escribe 0x%X: %v", addr, err)
				break
			}
			cambiadas++
		}
		if fallo != "" {
			inf.Omitidas = append(inf.Omitidas, OmitidaRestauracion{
				Nombre: c.Nombre,
				Motivo: fallo,
			})
		} else if cambiadas > 0 {
			inf.CeldasCambiadas += cambiadas
			inf.Restaurados = append(inf.Restaurados, CambioRestaurado{
				Nombre:          c.Nombre,
				Direccion:       dir,
				Celdas:          celdas,
				CeldasCambiadas: cambiadas,
			})
		}
	}
	return inf
}

// DiferenciasRestauracion devuelve los nombres de mapas del A2L que aun difieren entre a y b.
func DiferenciasRestauracion(ecu *Ecu, a, b *MemoryImage, filtro []string) []string {
	var out []string
	for i := range ecu.Caracteristicas {
		c := &ecu.Caracteristicas[i]
		if len(filtro) > 0 && !enListaFiltro(c.Nombre, filtro) {
			continue
		}
		if c.Address == nil {
			continue
		}
		dir := *c.Address
		nbytes := c.Format.Tamano()
		celdas := celdasCaracteristica(c)
		distinto := false
		for idx := 0; idx < celdas; idx++ {
			addr := dir + uint64(idx)*uint64(nbytes)
			va, errA := a.Read(addr, nbytes)
			vb, errB := b.Read(addr, nbytes)
			if errA != nil || errB != nil || !bytes.Equal(va, vb) {
				distinto = true
				break
			}
		}
		if distinto {
			out = append(out, c.Nombre)
		}
	}
	return out
}
