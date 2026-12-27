// Selective A2L/ASAP2 import grouping, prefix tree, and honest A2L<->ROM
// compatibility evaluator for Binols 7.2.2 (zero false-negative compatibility warnings).
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package binols

import (
	"bytes"
	"sort"
	"strings"
)

// A2LCompatVerdict clasifica de forma honesta la compatibilidad de un A2L contra la ROM cargada.
type A2LCompatVerdict string

const (
	A2LCompatOK           A2LCompatVerdict = "OK"
	A2LCompatOKNoEPK      A2LCompatVerdict = "OK_NO_EPK"
	A2LCompatWarnPartial  A2LCompatVerdict = "WARN_PARTIAL"
	A2LCompatIncompatible A2LCompatVerdict = "INCOMPATIBLE"
	A2LCompatNoROM        A2LCompatVerdict = "NO_ROM"
)

// A2LCompatReport resume la verificación real de un archivo A2L frente a un binario en memoria.
type A2LCompatReport struct {
	Total           int
	WithAddress     int
	ValidInROM      int
	OutOfRange      int
	CountMaps       int
	CountCurves     int
	CountValues     int
	PctInROM        float64
	EPKInA2L        string
	EPKMatchedInROM bool
	Verdict         A2LCompatVerdict
}

// A2LPrefixGroup agrupa índices de características por prefijo técnico (ej. "KFMIOP", "KFMIRL", "LDRXN").
type A2LPrefixGroup struct {
	Prefix  string
	Indices []int
}

// EvaluarCompatibilidadA2L calcula cobertura de direcciones reales y verificación EPK sin falsos negativos.
// Si no hay EPK en el A2L pero las direcciones válidas caen en rango (>=80 %), el veredicto es OK_NO_EPK (nunca 0 % incompatible).
func EvaluarCompatibilidadA2L(a2l *A2l, ecu *Ecu, img *MemoryImage) A2LCompatReport {
	var rep A2LCompatReport
	if ecu == nil {
		rep.Verdict = A2LCompatNoROM
		return rep
	}
	rep.Total = len(ecu.Caracteristicas)
	for i := range ecu.Caracteristicas {
		c := &ecu.Caracteristicas[i]
		if len(c.Dims) >= 2 {
			rep.CountMaps++
		} else if len(c.Dims) == 1 && c.Dims[0] > 1 {
			rep.CountCurves++
		} else {
			rep.CountValues++
		}
		if c.Address != nil {
			rep.WithAddress++
			if img != nil {
				if _, ok := ecu.ResolverDireccion(img, *c.Address); ok {
					rep.ValidInROM++
				} else {
					rep.OutOfRange++
				}
			}
		}
	}

	if a2l != nil {
		if epk := extraerEPKDesdeA2L(a2l); epk != "" {
			rep.EPKInA2L = epk
			if img != nil {
				raw := img.ABin()
				if len(raw) > 0 && bytes.Contains(raw, []byte(epk)) {
					rep.EPKMatchedInROM = true
				}
			}
		}
	}

	if img == nil {
		rep.Verdict = A2LCompatNoROM
		return rep
	}
	if rep.WithAddress == 0 {
		rep.Verdict = A2LCompatWarnPartial
		return rep
	}
	rep.PctInROM = 100.0 * float64(rep.ValidInROM) / float64(rep.WithAddress)
	switch {
	case rep.PctInROM >= 80.0:
		if rep.EPKInA2L != "" && rep.EPKMatchedInROM {
			rep.Verdict = A2LCompatOK
		} else if rep.EPKInA2L == "" {
			rep.Verdict = A2LCompatOKNoEPK
		} else {
			// EPK no coincide textualmente pero direcciones sí caen en rango
			rep.Verdict = A2LCompatWarnPartial
		}
	case rep.PctInROM >= 35.0:
		rep.Verdict = A2LCompatWarnPartial
	default:
		rep.Verdict = A2LCompatIncompatible
	}
	return rep
}

func extraerEPKDesdeA2L(a2l *A2l) string {
	if a2l == nil {
		return ""
	}
	for _, ln := range a2l.lines {
		s := strings.TrimSpace(ln)
		if len(s) < 5 {
			continue
		}
		if strings.HasPrefix(strings.ToUpper(s), "EPK") && (s[3] == ' ' || s[3] == '\t' || s[3] == '"') {
			rest := strings.TrimSpace(s[3:])
			if q1 := strings.IndexByte(rest, '"'); q1 >= 0 {
				if q2 := strings.IndexByte(rest[q1+1:], '"'); q2 >= 4 {
					return rest[q1+1 : q1+1+q2]
				}
			}
			toks := strings.Fields(rest)
			if len(toks) > 0 && len(toks[0]) >= 4 {
				return strings.Trim(toks[0], "\"")
			}
		}
	}
	return ""
}

// PrefijoGrupoA2L obtiene el prefijo técnico antes del primer '_' o '.' (mayúsculas), o "MISC".
func PrefijoGrupoA2L(nombre string) string {
	n := strings.TrimSpace(nombre)
	if n == "" {
		return "MISC"
	}
	cut := len(n)
	for _, sep := range []byte{'_', '.', ' ', '-'} {
		if p := strings.IndexByte(n, sep); p > 0 && p < cut {
			cut = p
		}
	}
	if cut == len(n) && len(n) > 8 {
		cut = 6
	}
	p := strings.ToUpper(n[:cut])
	if p == "" {
		return "MISC"
	}
	return p
}

// AgruparCaracteristicasA2L agrupa los índices de Ecu.Caracteristicas por prefijo técnico ordenado.
func AgruparCaracteristicasA2L(ecu *Ecu) []A2LPrefixGroup {
	if ecu == nil || len(ecu.Caracteristicas) == 0 {
		return nil
	}
	byPref := make(map[string][]int, 64)
	for i := range ecu.Caracteristicas {
		pref := PrefijoGrupoA2L(ecu.Caracteristicas[i].Nombre)
		byPref[pref] = append(byPref[pref], i)
	}
	keys := make([]string, 0, len(byPref))
	for k := range byPref {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]A2LPrefixGroup, 0, len(keys))
	for _, k := range keys {
		out = append(out, A2LPrefixGroup{Prefix: k, Indices: byPref[k]})
	}
	return out
}

// FiltrarEcuPorSeleccion crea una copia superficial de Ecu conservando solo los índices seleccionados.
func FiltrarEcuPorSeleccion(ecu *Ecu, selected map[int]bool) *Ecu {
	if ecu == nil {
		return nil
	}
	cp := *ecu
	cp.Caracteristicas = make([]Characteristic, 0, len(selected))
	for i := range ecu.Caracteristicas {
		if selected[i] {
			cp.Caracteristicas = append(cp.Caracteristicas, ecu.Caracteristicas[i])
		}
	}
	return &cp
}
