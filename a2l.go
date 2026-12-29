package binols

import (
	"fmt"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

// A2lErrorKind clasifica los errores de analisis estructural de un A2L.
type A2lErrorKind int

const (
	A2lErrSinCerrar A2lErrorKind = iota + 1
	A2lErrSinAbrir
	A2lErrNoA2l
)

// A2lError representa un error de analisis (no semantico) de un A2L.
type A2lError struct {
	Kind    A2lErrorKind
	Keyword string
}

func (e *A2lError) Error() string {
	switch e.Kind {
	case A2lErrSinCerrar:
		return fmt.Sprintf("bloque '%s' sin end_block", e.Keyword)
	case A2lErrSinAbrir:
		return "end_block sin begin_block"
	case A2lErrNoA2l:
		return "el fichero no parece un A2L"
	default:
		return "error de A2L"
	}
}

// Block representa un bloque o clave simple de un fichero A2L.
type Block struct {
	Keyword     string
	Start       int
	End         int
	Params      []string
	TieneCuerpo bool
	KeyLine     int
}

// A2l representa un fichero A2L completo de forma lossless (byte a byte).
type A2l struct {
	lines      []string
	eol        string
	saltoFinal bool
}

// ParseA2l analiza un A2L y valida su estructura de bloques.
func ParseA2l(texto string) (*A2l, error) {
	if strings.TrimSpace(texto) == "" {
		return nil, &A2lError{Kind: A2lErrNoA2l}
	}
	eol := "\n"
	if strings.Contains(texto, "\r\n") {
		eol = "\r\n"
	}
	saltoFinal := strings.HasSuffix(texto, "\n")
	rawLines := strings.Split(texto, "\n")
	if saltoFinal {
		rawLines = rawLines[:len(rawLines)-1]
	}
	lines := make([]string, len(rawLines))
	for i, l := range rawLines {
		lines[i] = strings.TrimRight(l, "\r")
	}

	a := &A2l{
		lines:      lines,
		eol:        eol,
		saltoFinal: saltoFinal,
	}
	if err := a.validar(); err != nil {
		return nil, err
	}
	return a, nil
}

// buscarEndEnMismaLinea detecta un "/end <KW>" fuera de comillas en la misma línea de un "/begin".
func buscarEndEnMismaLinea(rest string) (string, bool) {
	inQuotes := false
	low := strings.ToLower(rest)
	for i := 0; i < len(rest); i++ {
		if rest[i] == '"' {
			if inQuotes && i+1 < len(rest) && rest[i+1] == '"' {
				i++
				continue
			}
			inQuotes = !inQuotes
			continue
		}
		if inQuotes {
			continue
		}
		if i > 0 && isASCIIWhitespace(rest[i-1]) && strings.HasPrefix(low[i:], "/end") {
			after := i + 4
			if after == len(rest) || isASCIIWhitespace(rest[after]) {
				return strings.TrimSpace(rest[:i]), true
			}
		}
	}
	return rest, false
}

func (a *A2l) validar() error {
	var pila []string
	pendiente := ""
	tienePendiente := false

	for i, linea := range a.lines {
		t := strings.TrimSpace(linea)
		if strings.EqualFold(t, "begin_block") {
			kw := ""
			if tienePendiente {
				kw = pendiente
				pendiente = ""
				tienePendiente = false
			}
			pila = append(pila, kw)
			continue
		}
		if strings.EqualFold(t, "end_block") {
			if len(pila) == 0 {
				return &A2lError{Kind: A2lErrSinAbrir}
			}
			pila = pila[:len(pila)-1]
			continue
		}
		if rest, ok := QuitarMarca(t, "/begin"); ok {
			if _, inlineEnd := buscarEndEnMismaLinea(rest); inlineEnd {
				continue
			}
			pila = append(pila, claveDe(rest))
			continue
		}
		if _, ok := QuitarMarca(t, "/end"); ok {
			if len(pila) == 0 {
				return &A2lError{Kind: A2lErrSinAbrir}
			}
			pila = pila[:len(pila)-1]
			continue
		}
		if EsClave(t) {
			if i+1 < len(a.lines) && strings.EqualFold(strings.TrimSpace(a.lines[i+1]), "begin_block") {
				pendiente = claveDe(t)
				tienePendiente = true
			}
		}
	}
	if len(pila) > 0 {
		return &A2lError{Kind: A2lErrSinCerrar, Keyword: pila[len(pila)-1]}
	}
	return nil
}

// Lines devuelve las lineas originales.
func (a *A2l) Lines() []string {
	return a.lines
}

// Len devuelve el numero de lineas.
func (a *A2l) Len() int {
	return len(a.lines)
}

// IsEmpty indica si el A2L no tiene lineas.
func (a *A2l) IsEmpty() bool {
	return len(a.lines) == 0
}

// ToText reconstruye el texto original byte a byte (si no se ha editado nada).
func (a *A2l) ToText() string {
	s := strings.Join(a.lines, a.eol)
	if a.saltoFinal {
		s += a.eol
	}
	return s
}

// SetLine sustituye una linea por indice (0 = primera linea).
func (a *A2l) SetLine(indice int, nuevo string) {
	if indice >= 0 && indice < len(a.lines) {
		a.lines[indice] = nuevo
	}
}

type pilaBloque struct {
	kw      string
	keyLine int
	params  []string
	inicio  int
}

type rangoBloque struct {
	ini int
	fin int
}

// Blocks devuelve todos los bloques en orden de aparicion.
func (a *A2l) Blocks() []Block {
	var out []Block
	var pila []pilaBloque
	var pendiente *pilaBloque
	var rangos []rangoBloque

	for i, linea := range a.lines {
		t := strings.TrimSpace(linea)

		if strings.EqualFold(t, "begin_block") {
			var pb pilaBloque
			if pendiente != nil {
				pb = *pendiente
				pendiente = nil
			}
			pb.inicio = i + 1
			pila = append(pila, pb)
			continue
		}
		if strings.EqualFold(t, "end_block") {
			if len(pila) > 0 {
				top := pila[len(pila)-1]
				pila = pila[:len(pila)-1]
				rangos = append(rangos, rangoBloque{ini: top.inicio, fin: i})
				out = append(out, Block{
					Keyword:     top.kw,
					Start:       top.inicio,
					End:         i,
					Params:      top.params,
					TieneCuerpo: true,
					KeyLine:     top.keyLine,
				})
			}
			continue
		}

		if rest, ok := QuitarMarca(t, "/begin"); ok {
			if bodyBeforeEnd, inlineEnd := buscarEndEnMismaLinea(rest); inlineEnd {
				kw, params := claveYParams(bodyBeforeEnd)
				out = append(out, Block{
					Keyword:     kw,
					Start:       i,
					End:         i + 1,
					Params:      params,
					TieneCuerpo: true,
					KeyLine:     i,
				})
				continue
			}
			kw, params := claveYParams(rest)
			pila = append(pila, pilaBloque{
				kw:      kw,
				keyLine: i,
				params:  params,
				inicio:  i + 1,
			})
			continue
		}
		if _, ok := QuitarMarca(t, "/end"); ok {
			if len(pila) > 0 {
				top := pila[len(pila)-1]
				pila = pila[:len(pila)-1]
				rangos = append(rangos, rangoBloque{ini: top.inicio, fin: i})
				out = append(out, Block{
					Keyword:     top.kw,
					Start:       top.inicio,
					End:         i,
					Params:      top.params,
					TieneCuerpo: true,
					KeyLine:     top.keyLine,
				})
			}
			continue
		}

		if EsClave(t) {
			kw, params := claveYParams(t)
			siguiente := i+1 < len(a.lines) && strings.EqualFold(strings.TrimSpace(a.lines[i+1]), "begin_block")
			if siguiente {
				pendiente = &pilaBloque{
					kw:      kw,
					keyLine: i,
					params:  params,
				}
			} else {
				out = append(out, Block{
					Keyword:     kw,
					Start:       i,
					End:         i + 1,
					Params:      params,
					TieneCuerpo: false,
					KeyLine:     i,
				})
			}
		}
	}

	filtered := out[:0]
	for _, b := range out {
		if b.TieneCuerpo {
			filtered = append(filtered, b)
			continue
		}
		dentro := false
		for _, r := range rangos {
			if b.KeyLine >= r.ini && b.KeyLine < r.fin {
				dentro = true
				break
			}
		}
		if !dentro {
			filtered = append(filtered, b)
		}
	}
	sort.SliceStable(filtered, func(i, j int) bool {
		return filtered[i].Start < filtered[j].Start
	})
	return filtered
}

// NombreDeBloque devuelve el nombre del objeto de un bloque (primer parametro).
func (a *A2l) NombreDeBloque(b *Block) (string, bool) {
	if len(b.Params) == 0 {
		return "", false
	}
	s := strings.TrimSpace(strings.Trim(b.Params[0], "\""))
	if s == "" {
		return "", false
	}
	return s, true
}

// BlocksKeyword devuelve los bloques con una palabra clave concreta.
func (a *A2l) BlocksKeyword(keyword string) []Block {
	var res []Block
	for _, b := range a.Blocks() {
		if strings.EqualFold(b.Keyword, keyword) {
			res = append(res, b)
		}
	}
	return res
}

// Contenido devuelve el texto del cuerpo de un bloque.
func (a *A2l) Contenido(b *Block) string {
	if !b.TieneCuerpo {
		return ""
	}
	ini := b.Start
	fin := b.End
	if fin > len(a.lines) {
		fin = len(a.lines)
	}
	if ini >= fin {
		return ""
	}
	return strings.Join(a.lines[ini:fin], "\n")
}

// ValorEnBloque busca una clave dentro del bloque y devuelve su valor sin comillas.
func (a *A2l) ValorEnBloque(b *Block, clave string) (string, bool) {
	fin := b.End
	if fin > len(a.lines) {
		fin = len(a.lines)
	}
	for i := b.Start; i < fin; i++ {
		t := strings.TrimSpace(a.lines[i])
		if len(t) > len(clave) && strings.EqualFold(t[:len(clave)], clave) && isASCIIWhitespace(t[len(clave)]) {
			v := strings.TrimSpace(t[len(clave):])
			v = strings.Trim(v, "\"")
			return v, true
		}
	}
	// Soporte para bloques /begin ... /end en una sola línea (ej. CHARACTERISTIC ... MATRIX_DIM 8 8 1 /end CHARACTERISTIC)
	if b.Start == b.KeyLine && b.End == b.Start+1 && len(b.Params) > 1 {
		for idx := 0; idx < len(b.Params)-1; idx++ {
			if strings.EqualFold(b.Params[idx], clave) {
				var vals []string
				for j := idx + 1; j < len(b.Params); j++ {
					tok := b.Params[j]
					if strings.HasPrefix(tok, "/") {
						break
					}
					if strings.EqualFold(clave, "MATRIX_DIM") || strings.EqualFold(clave, "COEFFS") || strings.EqualFold(clave, "COEFFS_LINEAR") {
						c0 := tok[0]
						if !((c0 >= '0' && c0 <= '9') || c0 == '-' || c0 == '+' || c0 == '.') {
							break
						}
					}
					vals = append(vals, strings.Trim(tok, "\""))
					if !strings.EqualFold(clave, "MATRIX_DIM") && !strings.EqualFold(clave, "COEFFS") && !strings.EqualFold(clave, "COEFFS_LINEAR") {
						break
					}
				}
				if len(vals) > 0 {
					return strings.Join(vals, " "), true
				}
			}
		}
	}
	return "", false
}

// LineaDeClave devuelve el indice de linea donde esta la clave dentro del bloque.
func (a *A2l) LineaDeClave(b *Block, clave string) (int, bool) {
	fin := b.End
	if fin > len(a.lines) {
		fin = len(a.lines)
	}
	for i := b.Start; i < fin; i++ {
		t := strings.TrimSpace(a.lines[i])
		if len(t) > len(clave) && strings.EqualFold(t[:len(clave)], clave) && isASCIIWhitespace(t[len(clave)]) {
			return i, true
		}
	}
	return 0, false
}

// SetValorEnBloque sustituye el valor de una clave dentro de un bloque conservando el resto de la linea.
func (a *A2l) SetValorEnBloque(b *Block, clave string, valor string) bool {
	i, ok := a.LineaDeClave(b, clave)
	if !ok {
		return false
	}
	linea := a.lines[i]
	recortada := strings.TrimLeftFunc(linea, unicode.IsSpace)
	sangria := linea[:len(linea)-len(recortada)]
	campos := strings.Fields(recortada)
	claveReal := ""
	if len(campos) > 0 {
		claveReal = campos[0]
	}
	resto := strings.TrimLeftFunc(recortada[len(claveReal):], unicode.IsSpace)
	extra := ""
	if idx := strings.IndexFunc(resto, unicode.IsSpace); idx >= 0 {
		extra = strings.TrimSpace(resto[idx:])
	}

	var sb strings.Builder
	sb.Grow(len(linea) + len(valor))
	sb.WriteString(sangria)
	sb.WriteString(claveReal)
	sb.WriteByte(' ')
	sb.WriteString(valor)
	if extra != "" {
		sb.WriteByte(' ')
		sb.WriteString(extra)
	}
	a.lines[i] = sb.String()
	return true
}

func isASCIIWhitespace(b byte) bool {
	return b == ' ' || b == '\t' || b == '\n' || b == '\r' || b == '\f'
}

// EsClave indica si la linea comienza con una palabra clave de A2L.
func EsClave(t string) bool {
	if t == "" || strings.HasPrefix(t, "//") || strings.HasPrefix(t, "/*") {
		return false
	}
	campos := strings.Fields(t)
	if len(campos) == 0 {
		return false
	}
	primero := campos[0]
	if primero[0] < 'A' || primero[0] > 'Z' {
		return false
	}
	for i := 0; i < len(primero); i++ {
		c := primero[i]
		if !((c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_') {
			return false
		}
	}
	return true
}

// QuitarMarca quita una marca de bloque (/begin, /end) y devuelve el resto.
func QuitarMarca(t string, marca string) (string, bool) {
	if len(t) > len(marca) && strings.EqualFold(t[:len(marca)], marca) {
		resto := t[len(marca):]
		if resto == "" {
			return "", true
		}
		r, _ := utf8.DecodeRuneInString(resto)
		if unicode.IsSpace(r) {
			return strings.TrimSpace(resto), true
		}
	}
	return "", false
}

func claveDe(t string) string {
	campos := strings.Fields(t)
	if len(campos) == 0 {
		return ""
	}
	return campos[0]
}

func claveYParams(t string) (string, []string) {
	campos := strings.Fields(t)
	if len(campos) == 0 {
		return "", nil
	}
	kw := campos[0]
	params := make([]string, 0, len(campos)-1)
	for _, s := range campos[1:] {
		params = append(params, strings.Trim(s, "\""))
	}
	return kw, params
}

// EsMarcaDeBloque indica si la linea abre o cierra un bloque A2L.
func EsMarcaDeBloque(t string) bool {
	if strings.EqualFold(t, "begin_block") || strings.EqualFold(t, "end_block") {
		return true
	}
	if _, ok := QuitarMarca(t, "/begin"); ok {
		return true
	}
	if _, ok := QuitarMarca(t, "/end"); ok {
		return true
	}
	return false
}
