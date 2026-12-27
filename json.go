package binols

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode"
)

// JsonKind indica el tipo de un valor JSON.
type JsonKind int

const (
	JsonNull JsonKind = iota
	JsonBool
	JsonNum
	JsonStr
	JsonArr
	JsonObj
)

// JsonPair representa un par clave-valor ordenado dentro de un objeto JSON.
type JsonPair struct {
	Key   string
	Value Json
}

// Json representa un valor JSON preservando el orden de insercion en objetos.
type Json struct {
	Kind JsonKind
	Bool bool
	Num  float64
	Str  string
	Arr  []Json
	Obj  []JsonPair
}

// JsonError representa un error de analisis JSON.
type JsonError struct {
	Mensaje  string
	Posicion int
}

func (e *JsonError) Error() string {
	return fmt.Sprintf("JSON invalido en %d: %s", e.Posicion, e.Mensaje)
}

const jsonProfundidadMax = 64

// ParseJson analiza un documento JSON.
func ParseJson(texto string) (Json, error) {
	runes := []rune(texto)
	p := &jsonParser{c: runes}
	p.saltarEspacios()
	v, err := p.valor()
	if err != nil {
		return Json{}, err
	}
	p.saltarEspacios()
	if p.i < len(p.c) {
		return Json{}, p.err("sobra contenido tras el valor")
	}
	return v, nil
}

// NewJsonObj crea un objeto JSON a partir de pares.
func NewJsonObj(pares []JsonPair) Json {
	return Json{Kind: JsonObj, Obj: pares}
}

// NewJsonStr crea una cadena JSON.
func NewJsonStr(s string) Json {
	return Json{Kind: JsonStr, Str: s}
}

// NewJsonInt crea un numero entero JSON.
func NewJsonInt(v int64) Json {
	return Json{Kind: JsonNum, Num: float64(v)}
}

// NewJsonFloat crea un numero flotante JSON.
func NewJsonFloat(v float64) Json {
	return Json{Kind: JsonNum, Num: v}
}

// Get devuelve un miembro de un objeto por clave.
func (j *Json) Get(clave string) (*Json, bool) {
	if j.Kind != JsonObj {
		return nil, false
	}
	for i := range j.Obj {
		if j.Obj[i].Key == clave {
			return &j.Obj[i].Value, true
		}
	}
	return nil, false
}

// AsStr devuelve el valor como cadena.
func (j *Json) AsStr() (string, bool) {
	if j.Kind == JsonStr {
		return j.Str, true
	}
	return "", false
}

// AsF64 devuelve el valor como float64.
func (j *Json) AsF64() (float64, bool) {
	if j.Kind == JsonNum {
		return j.Num, true
	}
	return 0, false
}

// AsI64 devuelve el valor como int64.
func (j *Json) AsI64() (int64, bool) {
	if j.Kind == JsonNum {
		return int64(j.Num), true
	}
	return 0, false
}

// AsBool devuelve el valor como bool.
func (j *Json) AsBool() (bool, bool) {
	if j.Kind == JsonBool {
		return j.Bool, true
	}
	return false, false
}

// AsArray devuelve el valor como slice de Json.
func (j *Json) AsArray() ([]Json, bool) {
	if j.Kind == JsonArr {
		return j.Arr, true
	}
	return nil, false
}

// AsObject devuelve el valor como slice de JsonPair.
func (j *Json) AsObject() ([]JsonPair, bool) {
	if j.Kind == JsonObj {
		return j.Obj, true
	}
	return nil, false
}

// ToCompact serializa el JSON en una sola linea.
func (j *Json) ToCompact() string {
	var sb strings.Builder
	j.escribir(&sb, 0, false, 0)
	return sb.String()
}

// ToPretty serializa el JSON con sangrado de dos espacios.
func (j *Json) ToPretty() string {
	var sb strings.Builder
	j.escribir(&sb, 2, true, 0)
	return sb.String()
}

func (j *Json) escribir(out *strings.Builder, sangria int, pretty bool, nivel int) {
	switch j.Kind {
	case JsonNull:
		out.WriteString("null")
	case JsonBool:
		if j.Bool {
			out.WriteString("true")
		} else {
			out.WriteString("false")
		}
	case JsonNum:
		_, frac := math.Modf(j.Num)
		if frac == 0.0 && math.Abs(j.Num) < 9e15 {
			out.WriteString(strconv.FormatInt(int64(j.Num), 10))
		} else {
			out.WriteString(strconv.FormatFloat(j.Num, 'g', -1, 64))
		}
	case JsonStr:
		out.WriteByte('"')
		for _, c := range j.Str {
			switch c {
			case '"':
				out.WriteString(`\"`)
			case '\\':
				out.WriteString(`\\`)
			case '\n':
				out.WriteString(`\n`)
			case '\r':
				out.WriteString(`\r`)
			case '\t':
				out.WriteString(`\t`)
			default:
				if c < 0x20 {
					fmt.Fprintf(out, `\u%04x`, c)
				} else {
					out.WriteRune(c)
				}
			}
		}
		out.WriteByte('"')
	case JsonArr:
		if len(j.Arr) == 0 {
			out.WriteString("[]")
			return
		}
		out.WriteByte('[')
		for i := range j.Arr {
			if i > 0 {
				out.WriteByte(',')
			}
			if pretty {
				out.WriteByte('\n')
				out.WriteString(strings.Repeat(" ", sangria*(nivel+1)))
			}
			j.Arr[i].escribir(out, sangria, pretty, nivel+1)
		}
		if pretty {
			out.WriteByte('\n')
			out.WriteString(strings.Repeat(" ", sangria*nivel))
		}
		out.WriteByte(']')
	case JsonObj:
		if len(j.Obj) == 0 {
			out.WriteString("{}")
			return
		}
		out.WriteByte('{')
		for i := range j.Obj {
			if i > 0 {
				out.WriteByte(',')
			}
			if pretty {
				out.WriteByte('\n')
				out.WriteString(strings.Repeat(" ", sangria*(nivel+1)))
			}
			esc := Json{Kind: JsonStr, Str: j.Obj[i].Key}
			esc.escribir(out, sangria, pretty, nivel+1)
			out.WriteByte(':')
			if pretty {
				out.WriteByte(' ')
			}
			j.Obj[i].Value.escribir(out, sangria, pretty, nivel+1)
		}
		if pretty {
			out.WriteByte('\n')
			out.WriteString(strings.Repeat(" ", sangria*nivel))
		}
		out.WriteByte('}')
	}
}

type jsonParser struct {
	c           []rune
	i           int
	profundidad int
}

func (p *jsonParser) err(m string) error {
	return &JsonError{Mensaje: m, Posicion: p.i}
}

func (p *jsonParser) saltarEspacios() {
	for p.i < len(p.c) && unicode.IsSpace(p.c[p.i]) {
		p.i++
	}
}

func (p *jsonParser) valor() (Json, error) {
	if p.profundidad > jsonProfundidadMax {
		return Json{}, p.err("anidamiento demasiado profundo")
	}
	p.saltarEspacios()
	if p.i >= len(p.c) {
		return Json{}, p.err("fin de documento")
	}
	switch p.c[p.i] {
	case '{':
		return p.objeto()
	case '[':
		return p.array()
	case '"':
		s, err := p.cadena()
		if err != nil {
			return Json{}, err
		}
		return Json{Kind: JsonStr, Str: s}, nil
	case 't':
		return p.literal("true", Json{Kind: JsonBool, Bool: true})
	case 'f':
		return p.literal("false", Json{Kind: JsonBool, Bool: false})
	case 'n':
		return p.literal("null", Json{Kind: JsonNull})
	default:
		return p.numero()
	}
}

func (p *jsonParser) literal(lit string, v Json) (Json, error) {
	for _, ch := range lit {
		if p.i >= len(p.c) {
			return Json{}, p.err("fin de documento")
		}
		if p.c[p.i] != ch {
			return Json{}, p.err("literal inesperado")
		}
		p.i++
	}
	return v, nil
}

func (p *jsonParser) numero() (Json, error) {
	inicio := p.i
	if p.i < len(p.c) && (p.c[p.i] == '-' || p.c[p.i] == '+') {
		p.i++
	}
	for p.i < len(p.c) {
		ch := p.c[p.i]
		if (ch >= '0' && ch <= '9') || ch == '.' || ch == 'e' || ch == 'E' || ch == '-' || ch == '+' {
			p.i++
		} else {
			break
		}
	}
	txt := string(p.c[inicio:p.i])
	f, err := strconv.ParseFloat(txt, 64)
	if err != nil {
		return Json{}, &JsonError{Mensaje: "numero invalido", Posicion: inicio}
	}
	return Json{Kind: JsonNum, Num: f}, nil
}

func (p *jsonParser) cadena() (string, error) {
	p.i++ // '"'
	var sb strings.Builder
	for p.i < len(p.c) {
		ch := p.c[p.i]
		p.i++
		switch ch {
		case '"':
			return sb.String(), nil
		case '\\':
			if p.i >= len(p.c) {
				return "", p.err("escape incompleto")
			}
			esc := p.c[p.i]
			p.i++
			switch esc {
			case '"':
				sb.WriteByte('"')
			case '\\':
				sb.WriteByte('\\')
			case '/':
				sb.WriteByte('/')
			case 'b':
				sb.WriteByte('\b')
			case 'f':
				sb.WriteByte('\f')
			case 'n':
				sb.WriteByte('\n')
			case 'r':
				sb.WriteByte('\r')
			case 't':
				sb.WriteByte('\t')
			case 'u':
				end := p.i + 4
				if end > len(p.c) {
					end = len(p.c)
				}
				hex := string(p.c[p.i:end])
				p.i += 4
				cp, err := strconv.ParseUint(hex, 16, 32)
				if err != nil {
					return "", p.err("escape unicode invalido")
				}
				r := rune(cp)
				if cp > 0x10FFFF || (cp >= 0xD800 && cp <= 0xDFFF) {
					r = '\uFFFD'
				}
				sb.WriteRune(r)
			default:
				return "", p.err("escape desconocido")
			}
		default:
			sb.WriteRune(ch)
		}
	}
	return "", p.err("cadena sin cerrar")
}

func (p *jsonParser) array() (Json, error) {
	p.i++ // '['
	p.profundidad++
	var v []Json
	p.saltarEspacios()
	if p.i < len(p.c) && p.c[p.i] == ']' {
		p.i++
		p.profundidad--
		return Json{Kind: JsonArr, Arr: v}, nil
	}
	for {
		elem, err := p.valor()
		if err != nil {
			return Json{}, err
		}
		v = append(v, elem)
		p.saltarEspacios()
		if p.i >= len(p.c) {
			return Json{}, p.err("array mal formado")
		}
		switch p.c[p.i] {
		case ',':
			p.i++
		case ']':
			p.i++
			p.profundidad--
			return Json{Kind: JsonArr, Arr: v}, nil
		default:
			return Json{}, p.err("array mal formado")
		}
	}
}

func (p *jsonParser) objeto() (Json, error) {
	p.i++ // '{'
	p.profundidad++
	var pares []JsonPair
	p.saltarEspacios()
	if p.i < len(p.c) && p.c[p.i] == '}' {
		p.i++
		p.profundidad--
		return Json{Kind: JsonObj, Obj: pares}, nil
	}
	for {
		p.saltarEspacios()
		if p.i >= len(p.c) || p.c[p.i] != '"' {
			return Json{}, p.err("se esperaba una clave")
		}
		k, err := p.cadena()
		if err != nil {
			return Json{}, err
		}
		p.saltarEspacios()
		if p.i >= len(p.c) || p.c[p.i] != ':' {
			return Json{}, p.err("se esperaba ':'")
		}
		p.i++
		val, err := p.valor()
		if err != nil {
			return Json{}, err
		}
		pares = append(pares, JsonPair{Key: k, Value: val})
		p.saltarEspacios()
		if p.i >= len(p.c) {
			return Json{}, p.err("objeto mal formado")
		}
		switch p.c[p.i] {
		case ',':
			p.i++
		case '}':
			p.i++
			p.profundidad--
			return Json{Kind: JsonObj, Obj: pares}, nil
		default:
			return Json{}, p.err("objeto mal formado")
		}
	}
}
