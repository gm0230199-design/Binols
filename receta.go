package binols

import (
	"encoding/binary"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
)

// OrdenReceta indica el endianness de una receta OpenDAMOS.
type OrdenReceta int

const (
	OrdenLE OrdenReceta = iota
	OrdenBE
)

func (o OrdenReceta) Nombre() string {
	if o == OrdenBE {
		return "BE"
	}
	return "LE"
}

// TipoDatoReceta representa el tipo de dato de un mapa o eje en una receta.
type TipoDatoReceta int

const (
	TipoU8 TipoDatoReceta = iota
	TipoS8
	TipoU16
	TipoS16
	TipoU32
	TipoS32
)

func (t TipoDatoReceta) Tamano() int {
	switch t {
	case TipoU8, TipoS8:
		return 1
	case TipoU16, TipoS16:
		return 2
	case TipoU32, TipoS32:
		return 4
	default:
		return 1
	}
}

func (t TipoDatoReceta) ValorConOrden(b []byte, orden OrdenReceta) float64 {
	switch t {
	case TipoU8:
		if len(b) >= 1 {
			return float64(b[0])
		}
	case TipoS8:
		if len(b) >= 1 {
			return float64(int8(b[0]))
		}
	case TipoU16:
		if len(b) >= 2 {
			if orden == OrdenBE {
				return float64(binary.BigEndian.Uint16(b[:2]))
			}
			return float64(binary.LittleEndian.Uint16(b[:2]))
		}
	case TipoS16:
		if len(b) >= 2 {
			if orden == OrdenBE {
				return float64(int16(binary.BigEndian.Uint16(b[:2])))
			}
			return float64(int16(binary.LittleEndian.Uint16(b[:2])))
		}
	case TipoU32:
		if len(b) >= 4 {
			if orden == OrdenBE {
				return float64(binary.BigEndian.Uint32(b[:4]))
			}
			return float64(binary.LittleEndian.Uint32(b[:4]))
		}
	case TipoS32:
		if len(b) >= 4 {
			if orden == OrdenBE {
				return float64(int32(binary.BigEndian.Uint32(b[:4])))
			}
			return float64(int32(binary.LittleEndian.Uint32(b[:4])))
		}
	}
	return 0
}

func TipoDatoDesdeTexto(s string) (TipoDatoReceta, bool) {
	t := strings.ToUpper(strings.TrimSpace(s))
	t = strings.ReplaceAll(strings.ReplaceAll(t, "_LE", ""), "_BE", "")
	switch t {
	case "UBYTE", "U8", "BYTE":
		return TipoU8, true
	case "SBYTE", "S8":
		return TipoS8, true
	case "UWORD", "U16", "WORD":
		return TipoU16, true
	case "SWORD", "S16":
		return TipoS16, true
	case "ULONG", "U32", "DWORD":
		return TipoU32, true
	case "SLONG", "S32":
		return TipoS32, true
	default:
		return 0, false
	}
}

// EjeReceta representa un eje de un mapa en una receta OpenDAMOS.
type EjeReceta struct {
	Cantidad string
	Unidad   string
	Factor   float64
	Offset   float64
	Tipo     TipoDatoReceta
	Huella   []float64
}

// MapaReceta describe un mapa dentro de una receta OpenDAMOS.
type MapaReceta struct {
	Nombre      string
	Descripcion string
	Tipo        TipoDatoReceta
	Factor      float64
	Offset      float64
	Nx          int
	Ny          int
	Direccion   *uint64
	HeaderBytes int
	Ejes        []EjeReceta
}

// DireccionDatos deduce la direccion real de los datos: base + cabecera + ejes.
func (m *MapaReceta) DireccionDatos() (uint64, bool) {
	if m.Direccion == nil {
		return 0, false
	}
	ejesBytes := 0
	for i := range m.Ejes {
		ejesBytes += len(m.Ejes[i].Huella) * m.Ejes[i].Tipo.Tamano()
	}
	return *m.Direccion + uint64(m.HeaderBytes) + uint64(ejesBytes), true
}

// GeometriaCoherente comprueba que los ejes encajan con las dimensiones declaradas.
func (m *MapaReceta) GeometriaCoherente() bool {
	if len(m.Ejes) == 0 {
		return m.Nx == 0 && m.Ny == 0
	}
	dims := []int{m.Nx, m.Ny}
	sort.Ints(dims)
	largos := make([]int, len(m.Ejes))
	for i := range m.Ejes {
		largos[i] = len(m.Ejes[i].Huella)
	}
	sort.Ints(largos)
	if len(dims) != len(largos) {
		return false
	}
	for i := range dims {
		if dims[i] != largos[i] {
			return false
		}
	}
	return true
}

// Celdas devuelve el numero de celdas de datos del mapa.
func (m *MapaReceta) Celdas() int {
	if m.Nx == 0 && m.Ny == 0 {
		return 1
	}
	return m.Nx * m.Ny
}

// Receta representa una receta OpenDAMOS completa.
type Receta struct {
	Ecu    string
	Nombre string
	Orden  OrdenReceta
	Mapas  []MapaReceta
}

// LeerReceta analiza una receta OpenDAMOS en JSON.
func LeerReceta(texto string) (*Receta, error) {
	v, err := ParseJson(texto)
	if err != nil {
		return nil, err
	}
	ecu := "desconocida"
	if x, ok := v.Get("ecu"); ok {
		if s, ok := x.AsStr(); ok {
			ecu = s
		}
	}
	nombre := ecu
	if x, ok := v.Get("name"); ok {
		if s, ok := x.AsStr(); ok {
			nombre = s
		}
	}
	bo := ""
	if x, ok := v.Get("byteOrder"); ok {
		if s, ok := x.AsStr(); ok {
			bo = strings.ToUpper(s)
		}
	}
	var orden OrdenReceta
	switch bo {
	case "BE":
		orden = OrdenBE
	case "LE":
		orden = OrdenLE
	default:
		if strings.Contains(v.ToCompact(), "_BE") {
			orden = OrdenBE
		} else {
			orden = OrdenLE
		}
	}

	layouts, hasLayouts := v.Get("recordLayouts")
	charsVal, ok := v.Get("characteristics")
	if !ok {
		return nil, fmt.Errorf("la receta no tiene 'characteristics'")
	}
	chars, ok := charsVal.AsArray()
	if !ok {
		return nil, fmt.Errorf("la receta no tiene 'characteristics'")
	}

	var mapas []MapaReceta
	for i := range chars {
		c := &chars[i]
		nmVal, ok := c.Get("name")
		if !ok {
			continue
		}
		nombreMapa, ok := nmVal.AsStr()
		if !ok {
			continue
		}
		var layout *Json
		if hasLayouts {
			if rlVal, ok := c.Get("recordLayout"); ok {
				if rl, ok := rlVal.AsStr(); ok {
					if l, ok := layouts.Get(rl); ok {
						layout = l
					}
				}
			}
		}
		tipoTexto := ""
		if dt, ok := c.Get("dataType"); ok {
			if s, ok := dt.AsStr(); ok {
				tipoTexto = s
			}
		}
		if tipoTexto == "" && layout != nil {
			if dt, ok := layout.Get("dataType"); ok {
				if s, ok := dt.AsStr(); ok {
					tipoTexto = s
				}
			}
		}
		headerBytes := 0
		if layout != nil {
			if hb, ok := layout.Get("headerBytes"); ok {
				if n, ok := hb.AsI64(); ok && n > 0 {
					headerBytes = int(n)
				}
			}
		}
		tipo, ok := TipoDatoDesdeTexto(tipoTexto)
		if !ok {
			continue
		}
		factor := 1.0
		offset := 0.0
		if d, ok := c.Get("data"); ok {
			if f, ok := d.Get("factor"); ok {
				if fv, ok := f.AsF64(); ok {
					factor = fv
				}
			}
			if o, ok := d.Get("offset"); ok {
				if ov, ok := o.AsF64(); ok {
					offset = ov
				}
			}
		}
		nx, ny := 0, 0
		if d, ok := c.Get("dims"); ok {
			if x, ok := d.Get("nx"); ok {
				if n, ok := x.AsI64(); ok && n > 0 {
					nx = int(n)
				}
			}
			if y, ok := d.Get("ny"); ok {
				if n, ok := y.AsI64(); ok && n > 0 {
					ny = int(n)
				}
			}
		}
		var dir *uint64
		if da, ok := c.Get("defaultAddress"); ok {
			if s, ok := da.AsStr(); ok {
				t := strings.TrimSpace(s)
				if strings.HasPrefix(t, "0x") || strings.HasPrefix(t, "0X") {
					if parsed, err := strconv.ParseUint(t[2:], 16, 64); err == nil {
						dir = &parsed
					}
				}
			}
		}
		var ejes []EjeReceta
		if axesVal, ok := c.Get("axes"); ok {
			if arr, ok := axesVal.AsArray(); ok {
				for j := range arr {
					a := &arr[j]
					tipoEje := tipo
					if dt, ok := a.Get("dataType"); ok {
						if s, ok := dt.AsStr(); ok {
							if td, ok := TipoDatoDesdeTexto(s); ok {
								tipoEje = td
							}
						}
					}
					var huella []float64
					if fp, ok := a.Get("fingerprint"); ok {
						if fa, ok := fp.AsArray(); ok {
							for k := range fa {
								if fv, ok := fa[k].AsF64(); ok {
									huella = append(huella, fv)
								}
							}
						}
					}
					cant := ""
					if x, ok := a.Get("inputQuantity"); ok {
						cant, _ = x.AsStr()
					}
					unid := ""
					if x, ok := a.Get("unit"); ok {
						unid, _ = x.AsStr()
					}
					ef := 1.0
					if x, ok := a.Get("factor"); ok {
						if fv, ok := x.AsF64(); ok {
							ef = fv
						}
					}
					eo := 0.0
					if x, ok := a.Get("offset"); ok {
						if ov, ok := x.AsF64(); ok {
							eo = ov
						}
					}
					ejes = append(ejes, EjeReceta{
						Cantidad: cant,
						Unidad:   unid,
						Factor:   ef,
						Offset:   eo,
						Tipo:     tipoEje,
						Huella:   huella,
					})
				}
			}
		}
		desc := ""
		if x, ok := c.Get("description"); ok {
			desc, _ = x.AsStr()
		}
		mapas = append(mapas, MapaReceta{
			Nombre:      nombreMapa,
			Descripcion: desc,
			Tipo:        tipo,
			Factor:      factor,
			Offset:      offset,
			Nx:          nx,
			Ny:          ny,
			Direccion:   dir,
			HeaderBytes: headerBytes,
			Ejes:        ejes,
		})
	}
	return &Receta{
		Ecu:    ecu,
		Nombre: nombre,
		Orden:  orden,
		Mapas:  mapas,
	}, nil
}

// HallazgoReceta asocia un mapa localizado con su direccion en la imagen.
type HallazgoReceta struct {
	Nombre    string
	Direccion uint64
}

// LeerValorOrdenReceta lee un valor escalar de img en dir con tipo y orden.
func LeerValorOrdenReceta(img *MemoryImage, dir uint64, tipo TipoDatoReceta, orden OrdenReceta) (float64, bool) {
	b, err := img.Read(dir, tipo.Tamano())
	if err != nil {
		return 0, false
	}
	return tipo.ValorConOrden(b, orden), true
}

func satSubU64(a, b uint64) uint64 {
	if b >= a {
		return 0
	}
	return a - b
}

func coincideEjeReceta(img *MemoryImage, dir uint64, eje *EjeReceta, orden OrdenReceta) bool {
	if len(eje.Huella) == 0 {
		return false
	}
	tam := eje.Tipo.Tamano()
	for i, esperado := range eje.Huella {
		raw, ok := LeerValorOrdenReceta(img, dir+uint64(i*tam), eje.Tipo, orden)
		if !ok {
			return false
		}
		var valor float64
		if eje.Factor != 0.0 {
			valor = raw*eje.Factor + eje.Offset
		} else {
			valor = raw + eje.Offset
		}
		tolerancia := math.Abs(esperado)*0.01 + 0.5
		if math.Abs(valor-esperado) > tolerancia {
			return false
		}
	}
	return true
}

// LocalizarMapaReceta busca la direccion de un mapa en la imagen por la huella de sus ejes.
func LocalizarMapaReceta(img *MemoryImage, mapa *MapaReceta, orden OrdenReceta) (uint64, bool) {
	total := uint64(img.TotalBytes())
	if total == 0 {
		return 0, false
	}
	if mapa.Direccion != nil {
		d := *mapa.Direccion
		allDirect := true
		for i := range mapa.Ejes {
			if !coincideEjeReceta(img, d, &mapa.Ejes[i], orden) {
				allDirect = false
				break
			}
		}
		allBefore := true
		if !allDirect {
			for i := range mapa.Ejes {
				e := &mapa.Ejes[i]
				off := uint64(len(e.Huella)) * uint64(e.Tipo.Tamano())
				if !coincideEjeReceta(img, satSubU64(d, off), e, orden) {
					allBefore = false
					break
				}
			}
		}
		if allDirect || allBefore {
			return d, true
		}
	}
	if len(mapa.Ejes) == 0 {
		return 0, false
	}
	ejeX := &mapa.Ejes[0]
	tam := ejeX.Tipo.Tamano()
	largo := uint64(len(ejeX.Huella)) * uint64(tam)
	limite := satSubU64(total, largo)
	for d := uint64(0); d < limite; d++ {
		if !coincideEjeReceta(img, d, ejeX, orden) {
			continue
		}
		for i := 1; i < len(mapa.Ejes); i++ {
			e := &mapa.Ejes[i]
			y := satSubU64(d, uint64(len(e.Huella))*uint64(e.Tipo.Tamano()))
			if !coincideEjeReceta(img, y, e, orden) {
				return 0, false
			}
		}
		return d + largo, true
	}
	return 0, false
}

// LocalizarTodosReceta localiza todos los mapas de la receta en la imagen.
func LocalizarTodosReceta(img *MemoryImage, receta *Receta) []HallazgoReceta {
	var out []HallazgoReceta
	for i := range receta.Mapas {
		if d, ok := LocalizarMapaReceta(img, &receta.Mapas[i], receta.Orden); ok {
			out = append(out, HallazgoReceta{Nombre: receta.Mapas[i].Nombre, Direccion: d})
		}
	}
	return out
}

// ResumenReceta devuelve el resumen legible de la localizacion.
func ResumenReceta(receta *Receta, encontrados []HallazgoReceta) string {
	return fmt.Sprintf("Receta %s: %d mapas descritos, %d localizados (por huella de ejes)",
		receta.Ecu, len(receta.Mapas), len(encontrados))
}
