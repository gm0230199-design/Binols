package binols

import (
	"fmt"
	"sort"
	"strings"
)

// VersionFormatoProyecto identifica el formato de intercambio de proyecto.
const VersionFormatoProyecto = "winos-project/1"

// MapaProyecto describe un mapa dentro de una version de proyecto.
type MapaProyecto struct {
	Nombre    string
	Direccion uint64
	Bytes     int
	Tipo      string
}

// VersionProyecto agrupa los mapas de una version de calibracion.
type VersionProyecto struct {
	Nombre  string
	Archivo string
	Mapas   []MapaProyecto
}

// Proyecto agrupa versiones y mapas de una ECU.
type Proyecto struct {
	Nombre    string
	Versiones []VersionProyecto
}

// TotalMapas devuelve el numero total de mapas en el proyecto.
func (p *Proyecto) TotalMapas() int {
	total := 0
	for i := range p.Versiones {
		total += len(p.Versiones[i].Mapas)
	}
	return total
}

// FiltroProyectoKind indica el tipo de filtro aplicable a mapas.
type FiltroProyectoKind int

const (
	FiltroNinguno FiltroProyectoKind = iota
	FiltroTexto
	FiltroTipo
	FiltroRango
)

// FiltroProyecto filtra mapas del proyecto.
type FiltroProyecto struct {
	Kind   FiltroProyectoKind
	Texto  string
	Inicio uint64
	Fin    uint64
}

// Aplica indica si m pasa el filtro.
func (f FiltroProyecto) Aplica(m *MapaProyecto) bool {
	switch f.Kind {
	case FiltroNinguno:
		return true
	case FiltroTexto:
		t := asciiLower(strings.TrimSpace(f.Texto))
		return t == "" || strings.Contains(asciiLower(m.Nombre), t)
	case FiltroTipo:
		t := asciiLower(strings.TrimSpace(f.Texto))
		return t == "" || strings.HasPrefix(asciiLower(m.Tipo), t)
	case FiltroRango:
		fin := m.Direccion + uint64(m.Bytes)
		return fin > f.Inicio && m.Direccion < f.Fin
	default:
		return true
	}
}

// Descripcion devuelve el texto legible del filtro.
func (f FiltroProyecto) Descripcion() string {
	switch f.Kind {
	case FiltroNinguno:
		return "sin filtro"
	case FiltroTexto:
		return fmt.Sprintf("nombre contiene '%s'", f.Texto)
	case FiltroTipo:
		return fmt.Sprintf("tipo '%s'", f.Texto)
	case FiltroRango:
		return fmt.Sprintf("rango %X..%X", f.Inicio, f.Fin)
	default:
		return "sin filtro"
	}
}

// VersionDesdeEcu construye una version de proyecto a partir de un ECU A2L.
func VersionDesdeEcu(nombre, archivo string, ecu *Ecu) VersionProyecto {
	var mapas []MapaProyecto
	for i := range ecu.Mapas {
		cm := &ecu.Mapas[i]
		tipo := "2D"
		if cm.Kind == MapTabla3D {
			tipo = "3D"
		}
		for _, refCh := range cm.RefCharacteristic {
			ch := ecu.Characteristic(refCh)
			if ch != nil && ch.Address != nil {
				celdas := 1
				for _, d := range ch.Dims {
					celdas *= d
				}
				if celdas < 1 {
					celdas = 1
				}
				mapas = append(mapas, MapaProyecto{
					Nombre:    cm.Nombre,
					Direccion: *ch.Address,
					Bytes:     celdas * ch.Format.Tamano(),
					Tipo:      tipo,
				})
			}
		}
	}
	for i := range ecu.Caracteristicas {
		ch := &ecu.Caracteristicas[i]
		if len(ch.Dims) >= 2 {
			addrCheck := uint64(0)
			if ch.Address != nil {
				addrCheck = *ch.Address
			}
			yaExiste := false
			for j := range mapas {
				if mapas[j].Direccion == addrCheck {
					yaExiste = true
					break
				}
			}
			if yaExiste {
				continue
			}
			if ch.Address != nil {
				celdas := 1
				for _, d := range ch.Dims {
					celdas *= d
				}
				mapas = append(mapas, MapaProyecto{
					Nombre:    ch.Nombre,
					Direccion: *ch.Address,
					Bytes:     celdas * ch.Format.Tamano(),
					Tipo:      fmt.Sprintf("%dD", len(ch.Dims)),
				})
			}
		}
	}
	sort.SliceStable(mapas, func(i, j int) bool {
		return mapas[i].Direccion < mapas[j].Direccion
	})
	return VersionProyecto{
		Nombre:  nombre,
		Archivo: archivo,
		Mapas:   mapas,
	}
}

// ProyectoDesdeEcu construye un proyecto con una unica version "Original".
func ProyectoDesdeEcu(nombre, archivo string, ecu *Ecu) Proyecto {
	return Proyecto{
		Nombre:    nombre,
		Versiones: []VersionProyecto{VersionDesdeEcu("Original", archivo, ecu)},
	}
}

// ProyectoAJson serializa un proyecto a Json ordenado.
func ProyectoAJson(p *Proyecto) Json {
	versiones := make([]Json, len(p.Versiones))
	for i := range p.Versiones {
		v := &p.Versiones[i]
		mapas := make([]Json, len(v.Mapas))
		for j := range v.Mapas {
			m := &v.Mapas[j]
			mapas[j] = NewJsonObj([]JsonPair{
				{Key: "nombre", Value: NewJsonStr(m.Nombre)},
				{Key: "direccion", Value: NewJsonInt(int64(m.Direccion))},
				{Key: "bytes", Value: NewJsonInt(int64(m.Bytes))},
				{Key: "tipo", Value: NewJsonStr(m.Tipo)},
			})
		}
		versiones[i] = NewJsonObj([]JsonPair{
			{Key: "nombre", Value: NewJsonStr(v.Nombre)},
			{Key: "archivo", Value: NewJsonStr(v.Archivo)},
			{Key: "mapas", Value: Json{Kind: JsonArr, Arr: mapas}},
		})
	}
	return NewJsonObj([]JsonPair{
		{Key: "formato", Value: NewJsonStr(VersionFormatoProyecto)},
		{Key: "nombre", Value: NewJsonStr(p.Nombre)},
		{Key: "versiones", Value: Json{Kind: JsonArr, Arr: versiones}},
	})
}

// ProyectoATexto serializa el proyecto en formato .winosproj.
func ProyectoATexto(p *Proyecto) string {
	var sb strings.Builder
	sb.WriteString(VersionFormatoProyecto)
	sb.WriteByte('\n')
	fmt.Fprintf(&sb, "proyecto: %s\n", p.Nombre)
	for i := range p.Versiones {
		v := &p.Versiones[i]
		fmt.Fprintf(&sb, "version: %s  (fichero: %s)\n", v.Nombre, v.Archivo)
		for j := range v.Mapas {
			m := &v.Mapas[j]
			fmt.Fprintf(&sb, "  mapa: %s @ %X (%d bytes, %s)\n", m.Nombre, m.Direccion, m.Bytes, m.Tipo)
		}
	}
	return sb.String()
}

// ProyectoArbol devuelve la representacion en arbol filtrada para consola.
func ProyectoArbol(p *Proyecto, filtro FiltroProyecto) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "Proyecto: %s\n", p.Nombre)
	for i := range p.Versiones {
		v := &p.Versiones[i]
		fmt.Fprintf(&sb, "  Version: %s  (%s)\n", v.Nombre, v.Archivo)
		for vi := range p.Versiones {
			ver := &p.Versiones[vi]
			if ver.Nombre != v.Nombre {
				continue
			}
			for mi := range ver.Mapas {
				m := &ver.Mapas[mi]
				if filtro.Aplica(m) {
					fmt.Fprintf(&sb, "    %X  %-28s %6d B  %s\n", m.Direccion, m.Nombre, m.Bytes, m.Tipo)
				}
			}
		}
	}
	return sb.String()
}
