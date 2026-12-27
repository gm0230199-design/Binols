package binols

import (
	"encoding/binary"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

// DamosErrorKind clasifica los errores de importacion DAMOS.
type DamosErrorKind int

const (
	DamosErrFormato DamosErrorKind = iota + 1
	DamosErrSinDireccion
	DamosErrSinIdentificador
	DamosErrDireccionInvalida
	DamosErrValorInvalido
	DamosErrFueraDeRango
)

// DamosError representa un error al leer o aplicar una lista DAMOS.
type DamosError struct {
	Kind    DamosErrorKind
	Mensaje string
	Addr    uint64
}

func (e *DamosError) Error() string {
	switch e.Kind {
	case DamosErrFormato:
		return fmt.Sprintf("formato no reconocido: %s", e.Mensaje)
	case DamosErrSinDireccion:
		return "falta la columna de direccion (address)"
	case DamosErrSinIdentificador:
		return "falta la columna de identificador (id o name)"
	case DamosErrDireccionInvalida:
		return fmt.Sprintf("direccion invalida: %s", e.Mensaje)
	case DamosErrValorInvalido:
		return fmt.Sprintf("valor invalido: %s", e.Mensaje)
	case DamosErrFueraDeRango:
		return fmt.Sprintf("la direccion %X no existe en la imagen", e.Addr)
	default:
		return "error DAMOS"
	}
}

// EntradaDamos representa una entrada DAMOS (direccion, identificador, valor opcional, bits opcional).
type EntradaDamos struct {
	Direccion     uint64
	Identificador string
	Valor         *float64
	Bits          *uint8
}

// ResultadoDamos resume la aplicacion de una lista DAMOS sobre una imagen.
type ResultadoDamos struct {
	Escritas    int
	Omitidas    int
	Direcciones []uint64
}

// ParsearDamos parsea una lista DAMOS en CSV o JSON segun contenido.
func ParsearDamos(texto string) ([]EntradaDamos, error) {
	t := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(texto), "\uFEFF"))
	if t == "" {
		return nil, &DamosError{Kind: DamosErrFormato, Mensaje: "texto vacio"}
	}
	if strings.HasPrefix(t, "[") || strings.HasPrefix(t, "{") {
		if v, err := ParsearDamosJSON(t); err == nil {
			return v, nil
		}
	}
	return ParsearDamosCSV(t)
}

// ParsearDamosCSV parsea una lista DAMOS en formato CSV.
func ParsearDamosCSV(texto string) ([]EntradaDamos, error) {
	var lineas []string
	for _, l := range splitRustLines(texto) {
		if strings.TrimSpace(l) != "" {
			lineas = append(lineas, l)
		}
	}
	if len(lineas) == 0 {
		return nil, &DamosError{Kind: DamosErrFormato, Mensaje: "sin lineas"}
	}
	cabecera := partirCSV(lineas[0])
	lineas = lineas[1:]

	idxDir, idxID, idxVal, idxBits := -1, -1, -1, -1
	for i, c := range cabecera {
		switch normDamos(c) {
		case "address", "addr", "adresse", "startadress", "offset":
			if idxDir < 0 {
				idxDir = i
			}
		case "id", "name", "ident", "symbol", "bezeichnung":
			if idxID < 0 {
				idxID = i
			}
		case "value", "wert", "valor", "phys":
			if idxVal < 0 {
				idxVal = i
			}
		case "bit", "bits", "size", "laenge":
			if idxBits < 0 {
				idxBits = i
			}
		}
	}

	if idxDir < 0 {
		return nil, &DamosError{Kind: DamosErrSinDireccion}
	}
	if idxID < 0 {
		return nil, &DamosError{Kind: DamosErrSinIdentificador}
	}

	var out []EntradaDamos
	for _, linea := range lineas {
		celdas := partirCSV(linea)
		dirTxt := ""
		if idxDir < len(celdas) {
			dirTxt = strings.TrimSpace(celdas[idxDir])
		}
		if dirTxt == "" {
			continue
		}
		dir, ok := parsearDireccionDamos(dirTxt)
		if !ok {
			return nil, &DamosError{Kind: DamosErrDireccionInvalida, Mensaje: dirTxt}
		}
		ident := ""
		if idxID < len(celdas) {
			ident = strings.TrimSpace(celdas[idxID])
		}
		var valor *float64
		if idxVal >= 0 && idxVal < len(celdas) {
			if v, err := strconv.ParseFloat(strings.TrimSpace(celdas[idxVal]), 64); err == nil {
				valor = &v
			}
		}
		var bits *uint8
		if idxBits >= 0 && idxBits < len(celdas) {
			if b, err := strconv.ParseUint(strings.TrimSpace(celdas[idxBits]), 10, 8); err == nil {
				bv := uint8(b)
				bits = &bv
			}
		}
		out = append(out, EntradaDamos{
			Direccion:     dir,
			Identificador: ident,
			Valor:         valor,
			Bits:          bits,
		})
	}
	return out, nil
}

// ParsearDamosJSON parsea una lista DAMOS en formato JSON.
func ParsearDamosJSON(texto string) ([]EntradaDamos, error) {
	valor, err := parseDamosLite(texto)
	if err != nil {
		return nil, &DamosError{Kind: DamosErrFormato, Mensaje: fmt.Sprintf("JSON invalido: %s", err.Error())}
	}
	var objetos []*damosLiteVal
	switch valor.kind {
	case dlLista:
		for i := range valor.lista {
			objetos = append(objetos, &valor.lista[i])
		}
	case dlObjeto:
		var encontrada *damosLiteVal
		for _, k := range []string{"maps", "data", "entries", "rows", "list"} {
			for i := range valor.objeto {
				if normDamos(valor.objeto[i].k) == k {
					encontrada = &valor.objeto[i].v
					break
				}
			}
			if encontrada != nil {
				break
			}
		}
		if encontrada != nil && encontrada.kind == dlLista {
			for i := range encontrada.lista {
				objetos = append(objetos, &encontrada.lista[i])
			}
		} else {
			objetos = []*damosLiteVal{&valor}
		}
	default:
		return nil, &DamosError{Kind: DamosErrFormato, Mensaje: "JSON no es lista ni objeto"}
	}

	var out []EntradaDamos
	for _, obj := range objetos {
		if obj.kind != dlObjeto {
			continue
		}
		buscar := func(nombres []string) (string, bool) {
			for i := range obj.objeto {
				kn := normDamos(obj.objeto[i].k)
				for _, n := range nombres {
					if kn == n {
						return obj.objeto[i].v.aTexto(), true
					}
				}
			}
			return "", false
		}
		dirRaw, ok := buscar([]string{"address", "addr", "adresse", "startadress", "offset"})
		if !ok {
			return nil, &DamosError{Kind: DamosErrSinDireccion}
		}
		dirTxt := strings.Trim(strings.TrimSpace(dirRaw), "\"")
		if dirTxt == "" {
			continue
		}
		dir, ok := parsearDireccionDamos(dirTxt)
		if !ok {
			return nil, &DamosError{Kind: DamosErrDireccionInvalida, Mensaje: dirTxt}
		}
		identRaw, _ := buscar([]string{"id", "name", "ident", "symbol", "bezeichnung"})
		ident := strings.Trim(strings.TrimSpace(identRaw), "\"")
		var val *float64
		if vRaw, ok := buscar([]string{"value", "wert", "valor", "phys"}); ok {
			if v, err := strconv.ParseFloat(strings.Trim(strings.TrimSpace(vRaw), "\""), 64); err == nil {
				val = &v
			}
		}
		var bits *uint8
		if bRaw, ok := buscar([]string{"bit", "bits", "size", "laenge"}); ok {
			if b, err := strconv.ParseUint(strings.Trim(strings.TrimSpace(bRaw), "\""), 10, 8); err == nil {
				bv := uint8(b)
				bits = &bv
			}
		}
		out = append(out, EntradaDamos{
			Direccion:     dir,
			Identificador: ident,
			Valor:         val,
			Bits:          bits,
		})
	}
	return out, nil
}

// AplicarDamos aplica las entradas DAMOS sobre la imagen sin ampliarla nunca.
func AplicarDamos(img *MemoryImage, entradas []EntradaDamos) (ResultadoDamos, error) {
	var r ResultadoDamos
	vistos := make(map[uint64]bool)
	for i := range entradas {
		e := &entradas[i]
		if e.Valor == nil {
			continue
		}
		if _, ok := img.Byte(e.Direccion); !ok {
			r.Omitidas++
			continue
		}
		bytes, err := valorABytesDamos(*e.Valor, e.Bits)
		if err != nil {
			return r, err
		}
		if err := img.Write(e.Direccion, bytes); err != nil {
			return r, &DamosError{Kind: DamosErrFueraDeRango, Addr: e.Direccion}
		}
		r.Escritas++
		if !vistos[e.Direccion] {
			vistos[e.Direccion] = true
			r.Direcciones = append(r.Direcciones, e.Direccion)
		}
	}
	sort.Slice(r.Direcciones, func(i, j int) bool { return r.Direcciones[i] < r.Direcciones[j] })
	return r, nil
}

func valorABytesDamos(valor float64, bits *uint8) ([]byte, error) {
	ancho := uint8(16)
	if bits != nil {
		ancho = *bits
	}
	switch ancho {
	case 8:
		return []byte{byte(int64(math.Round(valor)) & 0xFF)}, nil
	case 16:
		v := int64(math.Round(valor))
		if v < -32768 || v > 32767 {
			return nil, &DamosError{
				Kind:    DamosErrValorInvalido,
				Mensaje: fmt.Sprintf("%s no cabe en 16 bits con signo", FormatFloatRust(valor)),
			}
		}
		out := make([]byte, 2)
		binary.BigEndian.PutUint16(out, uint16(int16(v)))
		return out, nil
	case 32:
		v := int64(math.Round(valor))
		if v < -2147483648 || v > 2147483647 {
			return nil, &DamosError{
				Kind:    DamosErrValorInvalido,
				Mensaje: fmt.Sprintf("%s no cabe en 32 bits con signo", FormatFloatRust(valor)),
			}
		}
		out := make([]byte, 4)
		binary.BigEndian.PutUint32(out, uint32(int32(v)))
		return out, nil
	default:
		return nil, &DamosError{
			Kind:    DamosErrValorInvalido,
			Mensaje: fmt.Sprintf("ancho no soportado: %d bits", ancho),
		}
	}
}

func parsearDireccionDamos(txt string) (uint64, bool) {
	t := strings.TrimSpace(txt)
	if strings.HasPrefix(t, "0x") || strings.HasPrefix(t, "0X") {
		v, err := strconv.ParseUint(t[2:], 16, 64)
		return v, err == nil
	}
	soloDigitos := len(t) > 0
	for i := 0; i < len(t); i++ {
		if t[i] < '0' || t[i] > '9' {
			soloDigitos = false
			break
		}
	}
	if soloDigitos {
		v, err := strconv.ParseUint(t, 10, 64)
		return v, err == nil
	}
	v, err := strconv.ParseUint(t, 16, 64)
	return v, err == nil
}

func normDamos(s string) string {
	t := strings.TrimPrefix(strings.Trim(strings.TrimSpace(s), "\""), "\uFEFF")
	return strings.ToLower(t)
}

func partirCSV(linea string) []string {
	var campos []string
	var actual strings.Builder
	enCitas := false
	runes := []rune(linea)
	for i := 0; i < len(runes); i++ {
		c := runes[i]
		switch {
		case c == '"':
			if enCitas && i+1 < len(runes) && runes[i+1] == '"' {
				actual.WriteByte('"')
				i++
			} else {
				enCitas = !enCitas
			}
		case c == ',' && !enCitas:
			campos = append(campos, actual.String())
			actual.Reset()
		case c == '\r':
			// ignorar
		default:
			actual.WriteRune(c)
		}
	}
	campos = append(campos, actual.String())
	return campos
}

// --- analizador JSON minimo compatible con damos.rs::serde_lite ---

type dlKind int

const (
	dlObjeto dlKind = iota
	dlLista
	dlEscalar
)

type dlPair struct {
	k string
	v damosLiteVal
}

type damosLiteVal struct {
	kind    dlKind
	objeto  []dlPair
	lista   []damosLiteVal
	escalar string
}

func (v *damosLiteVal) aTexto() string {
	if v.kind == dlEscalar {
		return v.escalar
	}
	return ""
}

type dlParser struct {
	b []byte
	i int
}

func parseDamosLite(s string) (damosLiteVal, error) {
	p := &dlParser{b: []byte(s)}
	p.ws()
	v, err := p.valor()
	if err != nil {
		return damosLiteVal{}, err
	}
	p.ws()
	if p.i != len(p.b) {
		return damosLiteVal{}, fmt.Errorf("sobran bytes al final")
	}
	return v, nil
}

func (p *dlParser) ws() {
	for p.i < len(p.b) && isASCIIWhitespace(p.b[p.i]) {
		p.i++
	}
}

func (p *dlParser) valor() (damosLiteVal, error) {
	if p.i >= len(p.b) {
		return damosLiteVal{}, fmt.Errorf("fin inesperado")
	}
	switch p.b[p.i] {
	case '{':
		return p.objeto()
	case '[':
		return p.lista()
	case '"':
		s, err := p.cadena()
		if err != nil {
			return damosLiteVal{}, err
		}
		return damosLiteVal{kind: dlEscalar, escalar: s}, nil
	default:
		return p.escalar()
	}
}

func (p *dlParser) objeto() (damosLiteVal, error) {
	p.i++ // '{'
	var items []dlPair
	p.ws()
	if p.i < len(p.b) && p.b[p.i] == '}' {
		p.i++
		return damosLiteVal{kind: dlObjeto, objeto: items}, nil
	}
	for {
		p.ws()
		k, err := p.cadena()
		if err != nil {
			return damosLiteVal{}, err
		}
		p.ws()
		if p.i >= len(p.b) || p.b[p.i] != ':' {
			return damosLiteVal{}, fmt.Errorf("falta ':'")
		}
		p.i++
		p.ws()
		v, err := p.valor()
		if err != nil {
			return damosLiteVal{}, err
		}
		items = append(items, dlPair{k: k, v: v})
		p.ws()
		if p.i >= len(p.b) {
			return damosLiteVal{}, fmt.Errorf("falta ',' o '}'")
		}
		switch p.b[p.i] {
		case ',':
			p.i++
		case '}':
			p.i++
			return damosLiteVal{kind: dlObjeto, objeto: items}, nil
		default:
			return damosLiteVal{}, fmt.Errorf("falta ',' o '}'")
		}
	}
}

func (p *dlParser) lista() (damosLiteVal, error) {
	p.i++ // '['
	var items []damosLiteVal
	p.ws()
	if p.i < len(p.b) && p.b[p.i] == ']' {
		p.i++
		return damosLiteVal{kind: dlLista, lista: items}, nil
	}
	for {
		p.ws()
		v, err := p.valor()
		if err != nil {
			return damosLiteVal{}, err
		}
		items = append(items, v)
		p.ws()
		if p.i >= len(p.b) {
			return damosLiteVal{}, fmt.Errorf("falta ',' o ']'")
		}
		switch p.b[p.i] {
		case ',':
			p.i++
		case ']':
			p.i++
			return damosLiteVal{kind: dlLista, lista: items}, nil
		default:
			return damosLiteVal{}, fmt.Errorf("falta ',' o ']'")
		}
	}
}

func (p *dlParser) cadena() (string, error) {
	if p.i >= len(p.b) || p.b[p.i] != '"' {
		return "", fmt.Errorf("falta '\"'")
	}
	p.i++
	var sb strings.Builder
	for p.i < len(p.b) {
		switch p.b[p.i] {
		case '"':
			p.i++
			return sb.String(), nil
		case '\\':
			p.i++
			if p.i >= len(p.b) {
				break
			}
			switch p.b[p.i] {
			case 'n':
				sb.WriteByte('\n')
			case 't':
				sb.WriteByte('\t')
			case 'r':
				sb.WriteByte('\r')
			case 'u':
				if p.i+4 < len(p.b) {
					hex := string(p.b[p.i+1 : p.i+5])
					cp, err := strconv.ParseUint(hex, 16, 32)
					if err == nil && cp <= 0x10FFFF && !(cp >= 0xD800 && cp <= 0xDFFF) {
						sb.WriteRune(rune(cp))
					}
					p.i += 4
				}
			default:
				sb.WriteByte(p.b[p.i])
			}
			p.i++
		default:
			r, size := utf8.DecodeRune(p.b[p.i:])
			if r == utf8.RuneError && size == 1 {
				p.i++
			} else {
				sb.WriteRune(r)
				p.i += size
			}
		}
	}
	return "", fmt.Errorf("cadena sin cerrar")
}

func (p *dlParser) escalar() (damosLiteVal, error) {
	inicio := p.i
	for p.i < len(p.b) {
		switch p.b[p.i] {
		case ',', '}', ']', ' ', '\t', '\r', '\n':
			goto done
		default:
			p.i++
		}
	}
done:
	if inicio == p.i {
		return damosLiteVal{}, fmt.Errorf("escalar vacio")
	}
	return damosLiteVal{kind: dlEscalar, escalar: string(p.b[inicio:p.i])}, nil
}
