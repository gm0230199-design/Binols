package binols

import (
	"encoding/binary"
	"fmt"
	"sort"
)

// AnchoPuntero indica el ancho en bits de un puntero Zeiger.
type AnchoPuntero int

const (
	AnchoBits16 AnchoPuntero = iota
	AnchoBits32
)

// Bytes devuelve los bytes que ocupa el puntero.
func (a AnchoPuntero) Bytes() int {
	if a == AnchoBits32 {
		return 4
	}
	return 2
}

// Nombre devuelve la etiqueta legible del ancho.
func (a AnchoPuntero) Nombre() string {
	if a == AnchoBits32 {
		return "32 bits"
	}
	return "16 bits"
}

// Puntero representa una referencia en flash hacia una caracteristica o mapa.
type Puntero struct {
	Direccion uint64
	Ancho     AnchoPuntero
	Objetivo  uint64
	Nombre    string
}

// Texto formatea el puntero igual que Rust Puntero::texto().
func (p Puntero) Texto() string {
	return fmt.Sprintf("0x%X -> 0x%X (%s, %s)", p.Direccion, p.Objetivo, p.Ancho.Nombre(), p.Nombre)
}

// TablaDePunteros busca punteros de 16 y 32 bits (BE y LE) hacia direcciones conocidas del A2L.
func TablaDePunteros(ecu *Ecu, img *MemoryImage) []Puntero {
	destinos := make(map[uint64]string)
	for i := range ecu.Caracteristicas {
		c := &ecu.Caracteristicas[i]
		if c.Address != nil {
			if _, ok := destinos[*c.Address]; !ok {
				destinos[*c.Address] = c.Nombre
			}
		}
	}
	for i := range ecu.Mapas {
		m := &ecu.Mapas[i]
		if len(m.RefCharacteristic) > 0 {
			primero := m.RefCharacteristic[0]
			for j := range ecu.Caracteristicas {
				if ecu.Caracteristicas[j].Nombre == primero {
					if ecu.Caracteristicas[j].Address != nil {
						a := *ecu.Caracteristicas[j].Address
						if _, ok := destinos[a]; !ok {
							destinos[a] = m.Nombre
						}
					}
					break
				}
			}
		}
	}
	if len(destinos) == 0 {
		return nil
	}

	var punteros []Puntero
	for si := range img.Segmentos {
		seg := &img.Segmentos[si]
		b := seg.Bytes
		n := len(b)
		for i := 0; i < n; i++ {
			dir := seg.Inicio + uint64(i)
			if i+4 <= n {
				be := uint64(binary.BigEndian.Uint32(b[i : i+4]))
				le := uint64(binary.LittleEndian.Uint32(b[i : i+4]))
				if nombre, ok := destinos[be]; ok {
					punteros = append(punteros, Puntero{
						Direccion: dir,
						Ancho:     AnchoBits32,
						Objetivo:  be,
						Nombre:    nombre,
					})
				}
				if nombre, ok := destinos[le]; ok {
					punteros = append(punteros, Puntero{
						Direccion: dir,
						Ancho:     AnchoBits32,
						Objetivo:  le,
						Nombre:    nombre,
					})
				}
			}
			if i+2 <= n {
				be := (uint64(b[i]) << 8) | uint64(b[i+1])
				le := (uint64(b[i+1]) << 8) | uint64(b[i])
				if nombre, ok := destinos[be]; ok {
					punteros = append(punteros, Puntero{
						Direccion: dir,
						Ancho:     AnchoBits16,
						Objetivo:  be,
						Nombre:    nombre,
					})
				}
				if nombre, ok := destinos[le]; ok {
					punteros = append(punteros, Puntero{
						Direccion: dir,
						Ancho:     AnchoBits16,
						Objetivo:  le,
						Nombre:    nombre,
					})
				}
			}
		}
	}
	return punteros
}

// ResumenZeiger devuelve el resumen de la tabla de punteros.
func ResumenZeiger(punteros []Puntero) string {
	if len(punteros) == 0 {
		return "sin tabla de punteros"
	}
	n16, n32 := 0, 0
	nombres := make([]string, len(punteros))
	for i, p := range punteros {
		if p.Ancho == AnchoBits16 {
			n16++
		} else {
			n32++
		}
		nombres[i] = p.Nombre
	}
	sort.Strings(nombres)
	unicos := 0
	for i := range nombres {
		if i == 0 || nombres[i] != nombres[i-1] {
			unicos++
		}
	}
	return fmt.Sprintf("%d punteros (%d de 16 bits, %d de 32 bits) sobre %d caracteristicas",
		len(punteros), n16, n32, unicos)
}
