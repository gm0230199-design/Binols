package binols

import (
	"sort"
	"strings"
	"unicode"
)

// IndiceBusqueda indexa nombre, unidad, deposito y conversion de caracteristicas.
type IndiceBusqueda struct {
	textos  []string
	nombres []string
}

// ResultadoBusqueda representa un resultado de busqueda full-text.
type ResultadoBusqueda struct {
	Nombre     string
	Puntuacion float64
	Direccion  *uint64
	Casados    int
}

func asciiLower(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + ('a' - 'A')
		}
	}
	return string(b)
}

func asciiLowerRune(r rune) rune {
	if r >= 'A' && r <= 'Z' {
		return r + ('a' - 'A')
	}
	return r
}

// IndexarCaracteristicas construye el indice de una lista de caracteristicas.
func IndexarCaracteristicas(caracteristicas []Characteristic) IndiceBusqueda {
	ind := IndiceBusqueda{
		textos:  make([]string, 0, len(caracteristicas)),
		nombres: make([]string, 0, len(caracteristicas)),
	}
	for i := range caracteristicas {
		c := &caracteristicas[i]
		ind.nombres = append(ind.nombres, c.Nombre)
		var sb strings.Builder
		sb.WriteString(c.Nombre)
		if c.Unit != "" {
			sb.WriteByte(' ')
			sb.WriteString(c.Unit)
		}
		if c.Deposit != "" {
			sb.WriteByte(' ')
			sb.WriteString(c.Deposit)
		}
		if c.Conversion != "" {
			sb.WriteByte(' ')
			sb.WriteString(c.Conversion)
		}
		ind.textos = append(ind.textos, asciiLower(sb.String()))
	}
	return ind
}

// TokenizarConsulta divide un texto en terminos en minusculas.
func TokenizarConsulta(texto string) []string {
	var terminos []string
	var actual strings.Builder
	for _, c := range texto {
		if unicode.IsLetter(c) || unicode.IsDigit(c) || c == '_' || (c == '-' && actual.Len() > 0) {
			actual.WriteRune(asciiLowerRune(c))
		} else if actual.Len() > 0 {
			s := actual.String()
			if len(s) > 1 || (len(s) == 1 && s[0] >= '0' && s[0] <= '9') {
				terminos = append(terminos, s)
			}
			actual.Reset()
		}
	}
	if actual.Len() > 0 {
		terminos = append(terminos, actual.String())
	}
	return terminos
}

// BuscarEnIndice busca en el indice y devuelve hasta limite resultados ordenados.
func BuscarEnIndice(indice *IndiceBusqueda, consulta string, limite int) []ResultadoBusqueda {
	terminos := TokenizarConsulta(consulta)
	if len(terminos) == 0 {
		return nil
	}
	type punt struct {
		idx     int
		total   float64
		casados int
	}
	var puntuaciones []punt
	for i, c := range indice.nombres {
		total := 0.0
		casados := 0
		minus := asciiLower(c)
		texto := ""
		if i < len(indice.textos) {
			texto = indice.textos[i]
		}
		for _, t := range terminos {
			if !strings.Contains(texto, t) {
				continue
			}
			casados++
			peso := 1.0
			if strings.HasPrefix(minus, t) {
				peso += 1.5
			} else if strings.Contains(minus, t) {
				peso += 0.5
			}
			clen := len(c)
			if clen < 1 {
				clen = 1
			}
			peso += 12.0 / float64(clen)
			total += peso
		}
		if casados == len(terminos) {
			puntuaciones = append(puntuaciones, punt{idx: i, total: total, casados: casados})
		}
	}
	sort.SliceStable(puntuaciones, func(i, j int) bool {
		return puntuaciones[i].total > puntuaciones[j].total
	})
	if len(puntuaciones) > limite {
		puntuaciones = puntuaciones[:limite]
	}
	out := make([]ResultadoBusqueda, len(puntuaciones))
	for i, p := range puntuaciones {
		out[i] = ResultadoBusqueda{
			Nombre:     indice.nombres[p.idx],
			Puntuacion: p.total,
			Casados:    p.casados,
		}
	}
	return out
}

// BuscarCaracteristicas busca directamente sobre una lista de caracteristicas.
func BuscarCaracteristicas(caracteristicas []Characteristic, consulta string, limite int) []ResultadoBusqueda {
	ind := IndexarCaracteristicas(caracteristicas)
	res := BuscarEnIndice(&ind, consulta, limite)
	for i := range res {
		for j := range caracteristicas {
			if caracteristicas[j].Nombre == res[i].Nombre {
				res[i].Direccion = caracteristicas[j].Address
				break
			}
		}
	}
	return res
}
