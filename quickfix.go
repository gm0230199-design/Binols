package binols

import "fmt"

// TipoFix clasifica una correccion propuesta por QuickFix.
type TipoFix int

const (
	TipoFixFueraDeRango TipoFix = iota
	TipoFixNombre
	TipoFixChecksum
)

// PropuestaFix representa una correccion automatica propuesta.
type PropuestaFix struct {
	Tipo        TipoFix
	Nombre      string
	Direccion   *uint64
	ValorActual float64
	ValorNuevo  float64
	Motivo      string
	NombreNuevo *string
	Aplicada    bool
}

// Texto formatea la propuesta igual que Rust Propuesta::texto().
func (p *PropuestaFix) Texto() string {
	if p.Tipo == TipoFixNombre {
		nuevo := "-"
		if p.NombreNuevo != nil {
			nuevo = *p.NombreNuevo
		}
		return fmt.Sprintf("[nombre] %s -> %s (%s)", p.Nombre, nuevo, p.Motivo)
	}
	etiqueta := "rango"
	if p.Tipo == TipoFixChecksum {
		etiqueta = "checksum"
	}
	return fmt.Sprintf("[%s] %s -> %s (%s)", etiqueta, p.Nombre, FormatFloatRust(p.ValorNuevo), p.Motivo)
}

// ProponerQuickFix propone correcciones sin barrido de checksums (modo rapido CLI).
func ProponerQuickFix(ecu *Ecu, caracteristicas []Characteristic, reglas []ReglaNombre, img *MemoryImage) []PropuestaFix {
	props, _ := ProponerQuickFixCon(ecu, caracteristicas, reglas, img, false)
	return props
}

// ProponerQuickFixCon propone correcciones con o sin barrido de checksums.
func ProponerQuickFixCon(ecu *Ecu, caracteristicas []Characteristic, reglas []ReglaNombre, img *MemoryImage, incluirChecksums bool) ([]PropuestaFix, bool) {
	var propuestas []PropuestaFix

	// OP-032.5: si hay caracteristicas declaradas pero ninguna tiene direccion y formato resoluble,
	// no proponer correcciones falsas sobre un A2L que no se pudo leer.
	if len(caracteristicas) > 0 {
		resolubles := 0
		for i := range caracteristicas {
			if caracteristicas[i].Address != nil && caracteristicas[i].Format != FormatOtro {
				resolubles++
			}
		}
		if resolubles == 0 {
			return nil, true
		}
	}

	// 1. Valores fuera de los limites declarados en el A2L.
	for i := range caracteristicas {
		c := &caracteristicas[i]
		if c.Address == nil || c.Format == FormatOtro {
			continue
		}
		readAddr := *c.Address
		if ecu != nil {
			if off, ok := ecu.ResolverDireccion(img, readAddr); ok {
				readAddr = off
			}
		}
		v, err := LeerValor(img, readAddr, c.Format, c.ByteOrder, c.Format.Tamano())
		if err != nil {
			continue
		}
		var valor float64
		switch v.Kind {
		case ValorEntero:
			valor = float64(v.Entero)
		case ValorReal:
			valor = v.Real
		default:
			continue
		}
		if ecu != nil && c.Conversion != "" {
			if cm, ok := ecu.CompuMethods[c.Conversion]; ok {
				valor = cm.AValorFisico(valor)
			}
		}
		if c.Lower != nil && valor < *c.Lower {
			propuestas = append(propuestas, PropuestaFix{
				Tipo:        TipoFixFueraDeRango,
				Nombre:      c.Nombre,
				Direccion:   c.Address,
				ValorActual: valor,
				ValorNuevo:  *c.Lower,
				Motivo:      fmt.Sprintf("por debajo del limite inferior %s", FormatFloatRust(*c.Lower)),
			})
			continue
		}
		if c.Upper != nil && valor > *c.Upper {
			propuestas = append(propuestas, PropuestaFix{
				Tipo:        TipoFixFueraDeRango,
				Nombre:      c.Nombre,
				Direccion:   c.Address,
				ValorActual: valor,
				ValorNuevo:  *c.Upper,
				Motivo:      fmt.Sprintf("por encima del limite superior %s", FormatFloatRust(*c.Upper)),
			})
		}
	}

	// 2. Nombres que las reglas renombrarian.
	contadores := make([]int, len(reglas))
	for i := range caracteristicas {
		c := &caracteristicas[i]
		rIdx := -1
		for j := range reglas {
			if reglas[j].Activa && reglas[j].AplicaA(c.Nombre) {
				rIdx = j
				break
			}
		}
		if rIdx < 0 {
			continue
		}
		contadores[rIdx]++
		nuevo := reglas[rIdx].NombreNuevo(c.Nombre, i, contadores[rIdx])
		if nuevo == c.Nombre {
			continue
		}
		nn := nuevo
		propuestas = append(propuestas, PropuestaFix{
			Tipo:        TipoFixNombre,
			Nombre:      c.Nombre,
			Direccion:   c.Address,
			NombreNuevo: &nn,
			Motivo:      fmt.Sprintf("la regla '%s' lo renombraria a '%s'", reglas[rIdx].Nombre, nuevo),
		})
	}

	// 3. Checksums (solo si se pide explicitamente).
	exhaustivo := true
	if incluirChecksums {
		lim := LimitesDefecto(0, uint64(img.TotalBytes()))
		aplics, ex := EscanearTodosPerfilesEstado(img, lim)
		exhaustivo = ex
		for _, a := range aplics {
			if a.Esperado != a.Actual {
				dir := a.DireccionChecksum
				propuestas = append(propuestas, PropuestaFix{
					Tipo:        TipoFixChecksum,
					Nombre:      a.Perfil,
					Direccion:   &dir,
					ValorActual: float64(a.Actual),
					ValorNuevo:  float64(a.Esperado),
					Motivo: fmt.Sprintf("checksum %s incorrecto en 0x%X (rango %X..%X)",
						a.Algoritmo.Nombre(), a.DireccionChecksum, a.Inicio, a.Fin),
				})
			}
		}
	}

	return propuestas, exhaustivo
}
