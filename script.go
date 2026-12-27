package binols

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode"
)

// ScriptErrorKind clasifica los errores de analisis/ejecucion de .winolsskript.
type ScriptErrorKind int

const (
	ScriptErrLineaDesconocida ScriptErrorKind = iota + 1
	ScriptErrArgumentosInvalidos
	ScriptErrFormatoDesconocido
	ScriptErrModoDesconocido
	ScriptErrDireccionInvalida
	ScriptErrValorInvalido
	ScriptErrImagen
)

// ScriptError representa un error al analizar o ejecutar un script WinOLS.
type ScriptError struct {
	Kind     ScriptErrorKind
	Linea    int
	Texto    string
	Verbo    string
	Esperado int
	Recibido int
}

func (e *ScriptError) Error() string {
	switch e.Kind {
	case ScriptErrLineaDesconocida:
		return fmt.Sprintf("linea %d: sentencia desconocida: %s", e.Linea, e.Texto)
	case ScriptErrArgumentosInvalidos:
		return fmt.Sprintf("linea %d: '%s' espera %d argumentos y recibe %d", e.Linea, e.Verbo, e.Esperado, e.Recibido)
	case ScriptErrFormatoDesconocido:
		return fmt.Sprintf("formato de valor desconocido: %s", e.Texto)
	case ScriptErrModoDesconocido:
		return fmt.Sprintf("modo de representacion desconocido: %s", e.Texto)
	case ScriptErrDireccionInvalida:
		return fmt.Sprintf("direccion invalida: %s", e.Texto)
	case ScriptErrValorInvalido:
		return fmt.Sprintf("valor invalido: %s", e.Texto)
	case ScriptErrImagen:
		return fmt.Sprintf("error sobre la imagen: %s", e.Texto)
	default:
		return "error de script"
	}
}

// ScriptFormato representa eLoHi / eHiLo / eByte.
type ScriptFormato int

const (
	ScriptLoHi ScriptFormato = iota
	ScriptHiLo
	ScriptByte
)

func ParseScriptFormato(s string) (ScriptFormato, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "elohi":
		return ScriptLoHi, nil
	case "ehilo":
		return ScriptHiLo, nil
	case "ebyte":
		return ScriptByte, nil
	default:
		return 0, &ScriptError{Kind: ScriptErrFormatoDesconocido, Texto: strings.ToLower(strings.TrimSpace(s))}
	}
}

func (f ScriptFormato) Ancho() int {
	if f == ScriptByte {
		return 1
	}
	return 2
}

func (f ScriptFormato) BigEndian() bool { return f == ScriptHiLo }

func (f ScriptFormato) Nombre() string {
	switch f {
	case ScriptLoHi:
		return "eLoHi"
	case ScriptHiLo:
		return "eHiLo"
	default:
		return "eByte"
	}
}

// ScriptModo representa percent / absolute / difference2.
type ScriptModo int

const (
	ScriptModoPercent ScriptModo = iota
	ScriptModoAbsolute
	ScriptModoDifference2
)

func ParseScriptModo(s string) (ScriptModo, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "percent", "prozent":
		return ScriptModoPercent, nil
	case "absolute", "absolut":
		return ScriptModoAbsolute, nil
	case "difference2":
		return ScriptModoDifference2, nil
	default:
		return 0, &ScriptError{Kind: ScriptErrModoDesconocido, Texto: strings.ToLower(strings.TrimSpace(s))}
	}
}

func (m ScriptModo) Nombre() string {
	switch m {
	case ScriptModoPercent:
		return "percent"
	case ScriptModoAbsolute:
		return "absolute"
	default:
		return "difference2"
	}
}

// CeldaScript representa un valor conocido o '?' (desconocida).
type CeldaScript struct {
	Conocida bool
	Valor    float64
}

// VerboScript identifica los 14 verbos del lenguaje .winolsskript.
type VerboScript int

const (
	VerboRequiresWinols VerboScript = iota
	VerboRequiresHexdump
	VerboRequiresMap
	VerboReplaceMode
	VerboCheckProperty
	VerboSearch
	VerboReplace
	VerboSetMapProperty
	VerboBeginInsertMap
	VerboEndInsertMap
	VerboBeginRequires
	VerboEndRequires
	VerboBeginExecutable
	VerboEndExecutable
)

func (v VerboScript) Nombre() string {
	switch v {
	case VerboRequiresWinols:
		return "requires_winols"
	case VerboRequiresHexdump:
		return "requires_hexdump"
	case VerboRequiresMap:
		return "requires_map"
	case VerboReplaceMode:
		return "replace_mode"
	case VerboCheckProperty:
		return "check_property"
	case VerboSearch:
		return "search"
	case VerboReplace:
		return "replace"
	case VerboSetMapProperty:
		return "set_map_property"
	case VerboBeginInsertMap:
		return "begin_insert_map"
	case VerboEndInsertMap:
		return "end_insert_map"
	case VerboBeginRequires:
		return "begin_requires"
	case VerboEndRequires:
		return "end_requires"
	case VerboBeginExecutable:
		return "begin_executable"
	case VerboEndExecutable:
		return "end_executable"
	default:
		return ""
	}
}

// SentenciaScript representa una sentencia parseada de un .winolsskript.
type SentenciaScript struct {
	Linea      int
	Verbo      VerboScript
	Arg1       string
	Arg2       string
	Cols       uint32
	Filas      uint32
	Modos      []ScriptModo
	Mapa       string
	Formato    ScriptFormato
	Direccion  uint64
	Memsize    uint64
	Tolerancia uint8
	Referencia string
	Modo       ScriptModo
	Valores    []CeldaScript
}

// Script representa un fichero .winolsskript analizado.
type Script struct {
	Sentencias []SentenciaScript
	Avisos     []string
}

func (s *Script) Len() int      { return len(s.Sentencias) }
func (s *Script) IsEmpty() bool { return len(s.Sentencias) == 0 }

// Cuenta cuenta cuantas veces aparece un verbo por nombre.
func (s *Script) Cuenta(verbo string) int {
	n := 0
	for i := range s.Sentencias {
		if s.Sentencias[i].Verbo.Nombre() == verbo {
			n++
		}
	}
	return n
}

func quitaComentarioScript(linea string) string {
	enComillas := false
	for i := 0; i < len(linea); i++ {
		if linea[i] == '"' {
			enComillas = !enComillas
		} else if !enComillas && linea[i] == '/' && i+1 < len(linea) && linea[i+1] == '/' {
			return linea[:i]
		}
	}
	return linea
}

func tokenizarScript(linea string) []string {
	var out []string
	var actual strings.Builder
	dentro := false
	tieneToken := false
	for _, c := range linea {
		if c == '"' {
			dentro = !dentro
			tieneToken = true
			continue
		}
		if unicode.IsSpace(c) && !dentro {
			if tieneToken {
				out = append(out, actual.String())
				actual.Reset()
				tieneToken = false
			}
			continue
		}
		actual.WriteRune(c)
		tieneToken = true
	}
	if tieneToken {
		out = append(out, actual.String())
	}
	return out
}

func expectScriptArgs(linea int, verbo string, args []string, n int) error {
	if len(args) != n {
		return &ScriptError{
			Kind:     ScriptErrArgumentosInvalidos,
			Linea:    linea,
			Verbo:    verbo,
			Esperado: n,
			Recibido: len(args),
		}
	}
	return nil
}

func parseScriptDir(s string) (uint64, error) {
	t := strings.TrimSpace(s)
	h := t
	if strings.HasPrefix(t, "0x") || strings.HasPrefix(t, "0X") {
		h = t[2:]
	}
	v, err := strconv.ParseUint(h, 16, 64)
	if err != nil {
		return 0, &ScriptError{Kind: ScriptErrDireccionInvalida, Texto: s}
	}
	return v, nil
}

func parseScriptTolerancia(s string) (uint8, error) {
	t := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(s), "%"))
	v, err := strconv.ParseUint(t, 10, 8)
	if err != nil {
		return 0, &ScriptError{Kind: ScriptErrValorInvalido, Texto: fmt.Sprintf("tolerancia invalida: %s", s)}
	}
	return uint8(v), nil
}

func parseScriptCeldas(linea int, s string) ([]CeldaScript, error) {
	var out []CeldaScript
	for _, tok := range strings.Fields(s) {
		if tok == "?" {
			out = append(out, CeldaScript{Conocida: false})
			continue
		}
		v, err := strconv.ParseFloat(strings.ReplaceAll(tok, ",", "."), 64)
		if err != nil {
			return nil, &ScriptError{Kind: ScriptErrValorInvalido, Texto: fmt.Sprintf("linea %d: valor invalido '%s'", linea, tok)}
		}
		out = append(out, CeldaScript{Conocida: true, Valor: v})
	}
	return out, nil
}

// AnalizarScript analiza un fichero .winolsskript (14 verbos).
func AnalizarScript(texto string) (*Script, error) {
	script := &Script{}
	var pilaInsert []string
	ejecutableAbierto := false

	for i, linea := range splitRustLines(texto) {
		n := i + 1
		limpia := quitaComentarioScript(linea)
		t := strings.TrimSpace(limpia)
		if t == "" {
			continue
		}
		tokens := tokenizarScript(t)
		if len(tokens) == 0 {
			continue
		}
		verbo := tokens[0]
		args := tokens[1:]
		sent := SentenciaScript{Linea: n}

		switch verbo {
		case "requires_winols":
			if err := expectScriptArgs(n, verbo, args, 1); err != nil {
				return nil, err
			}
			sent.Verbo = VerboRequiresWinols
			sent.Arg1 = args[0]
		case "requires_hexdump":
			if err := expectScriptArgs(n, verbo, args, 0); err != nil {
				return nil, err
			}
			sent.Verbo = VerboRequiresHexdump
		case "requires_map":
			if err := expectScriptArgs(n, verbo, args, 2); err != nil {
				return nil, err
			}
			c, err := strconv.ParseUint(args[0], 10, 32)
			if err != nil {
				return nil, &ScriptError{Kind: ScriptErrValorInvalido, Texto: fmt.Sprintf("linea %d: '%s' no es un numero", n, args[0])}
			}
			f, err := strconv.ParseUint(args[1], 10, 32)
			if err != nil {
				return nil, &ScriptError{Kind: ScriptErrValorInvalido, Texto: fmt.Sprintf("linea %d: '%s' no es un numero", n, args[1])}
			}
			sent.Verbo = VerboRequiresMap
			sent.Cols = uint32(c)
			sent.Filas = uint32(f)
		case "replace_mode":
			if err := expectScriptArgs(n, verbo, args, 3); err != nil {
				return nil, err
			}
			modos := make([]ScriptModo, 0, 3)
			for _, a := range args {
				m, err := ParseScriptModo(a)
				if err != nil {
					return nil, err
				}
				modos = append(modos, m)
			}
			sent.Verbo = VerboReplaceMode
			sent.Modos = modos
		case "check_property":
			if err := expectScriptArgs(n, verbo, args, 2); err != nil {
				return nil, err
			}
			sent.Verbo = VerboCheckProperty
			sent.Arg1 = args[0]
			sent.Arg2 = args[1]
		case "search":
			if err := expectScriptArgs(n, verbo, args, 6); err != nil {
				return nil, err
			}
			fmtVal, err := ParseScriptFormato(args[1])
			if err != nil {
				return nil, err
			}
			dir, err := parseScriptDir(args[2])
			if err != nil {
				return nil, err
			}
			memsize, err := strconv.ParseUint(args[3], 10, 64)
			if err != nil {
				return nil, &ScriptError{Kind: ScriptErrValorInvalido, Texto: fmt.Sprintf("linea %d: '%s' no es un numero", n, args[3])}
			}
			tol, err := parseScriptTolerancia(args[4])
			if err != nil {
				return nil, err
			}
			vals, err := parseScriptCeldas(n, args[5])
			if err != nil {
				return nil, err
			}
			sent.Verbo = VerboSearch
			sent.Mapa = args[0]
			sent.Formato = fmtVal
			sent.Direccion = dir
			sent.Memsize = memsize
			sent.Tolerancia = tol
			sent.Valores = vals
		case "replace":
			if err := expectScriptArgs(n, verbo, args, 6); err != nil {
				return nil, err
			}
			fmtVal, err := ParseScriptFormato(args[1])
			if err != nil {
				return nil, err
			}
			dir, err := parseScriptDir(args[2])
			if err != nil {
				return nil, err
			}
			modo, err := ParseScriptModo(args[4])
			if err != nil {
				return nil, err
			}
			vals, err := parseScriptCeldas(n, args[5])
			if err != nil {
				return nil, err
			}
			sent.Verbo = VerboReplace
			sent.Mapa = args[0]
			sent.Formato = fmtVal
			sent.Direccion = dir
			sent.Referencia = args[3]
			sent.Modo = modo
			sent.Valores = vals
		case "set_map_property":
			if err := expectScriptArgs(n, verbo, args, 2); err != nil {
				return nil, err
			}
			sent.Verbo = VerboSetMapProperty
			sent.Arg1 = args[0]
			sent.Arg2 = args[1]
		case "begin_insert_map":
			if err := expectScriptArgs(n, verbo, args, 1); err != nil {
				return nil, err
			}
			sent.Verbo = VerboBeginInsertMap
			sent.Arg1 = args[0]
			pilaInsert = append(pilaInsert, args[0])
		case "end_insert_map":
			if err := expectScriptArgs(n, verbo, args, 0); err != nil {
				return nil, err
			}
			if len(pilaInsert) == 0 {
				script.Avisos = append(script.Avisos, fmt.Sprintf("linea %d: 'end_insert_map' sin 'begin_insert_map'", n))
			} else {
				pilaInsert = pilaInsert[:len(pilaInsert)-1]
			}
			sent.Verbo = VerboEndInsertMap
		case "begin_requires":
			if err := expectScriptArgs(n, verbo, args, 0); err != nil {
				return nil, err
			}
			sent.Verbo = VerboBeginRequires
		case "end_requires":
			if err := expectScriptArgs(n, verbo, args, 0); err != nil {
				return nil, err
			}
			sent.Verbo = VerboEndRequires
		case "begin_executable":
			if err := expectScriptArgs(n, verbo, args, 0); err != nil {
				return nil, err
			}
			if ejecutableAbierto {
				script.Avisos = append(script.Avisos, fmt.Sprintf("linea %d: 'begin_executable' dentro de otro", n))
			}
			ejecutableAbierto = true
			sent.Verbo = VerboBeginExecutable
		case "end_executable":
			if err := expectScriptArgs(n, verbo, args, 0); err != nil {
				return nil, err
			}
			if !ejecutableAbierto {
				script.Avisos = append(script.Avisos, fmt.Sprintf("linea %d: 'end_executable' sin 'begin_executable'", n))
			}
			ejecutableAbierto = false
			sent.Verbo = VerboEndExecutable
		default:
			return nil, &ScriptError{Kind: ScriptErrLineaDesconocida, Linea: n, Texto: verbo}
		}
		script.Sentencias = append(script.Sentencias, sent)
	}

	if len(pilaInsert) > 0 {
		script.Avisos = append(script.Avisos, fmt.Sprintf("%d bloque(s) 'begin_insert_map' sin cerrar", len(pilaInsert)))
	}
	if ejecutableAbierto {
		script.Avisos = append(script.Avisos, "falta 'end_executable': el script esta truncado")
	}
	return script, nil
}

func celdasATexto(celdas []CeldaScript) string {
	partes := make([]string, len(celdas))
	for i, c := range celdas {
		if !c.Conocida {
			partes[i] = "?"
		} else {
			partes[i] = fmt.Sprintf("%.2f", c.Valor)
		}
	}
	return strings.Join(partes, " ")
}

// EscribirScript serializa un Script a texto .winolsskript canonico.
func EscribirScript(script *Script) string {
	var sb strings.Builder
	for i := range script.Sentencias {
		s := &script.Sentencias[i]
		switch s.Verbo {
		case VerboRequiresWinols:
			fmt.Fprintf(&sb, "requires_winols \"%s\"\n", s.Arg1)
		case VerboRequiresHexdump:
			sb.WriteString("requires_hexdump\n")
		case VerboRequiresMap:
			fmt.Fprintf(&sb, "requires_map %d %d\n", s.Cols, s.Filas)
		case VerboReplaceMode:
			ms := make([]string, len(s.Modos))
			for j, m := range s.Modos {
				ms[j] = m.Nombre()
			}
			fmt.Fprintf(&sb, "replace_mode %s\n", strings.Join(ms, " "))
		case VerboCheckProperty:
			fmt.Fprintf(&sb, "check_property \"%s\" \"%s\"\n", s.Arg1, s.Arg2)
		case VerboSearch:
			fmt.Fprintf(&sb, "search %s %s 0x%X %d %d%% \"%s\"\n",
				s.Mapa, s.Formato.Nombre(), s.Direccion, s.Memsize, s.Tolerancia, celdasATexto(s.Valores))
		case VerboReplace:
			fmt.Fprintf(&sb, "replace %s %s 0x%X %s %s \"%s\"\n",
				s.Mapa, s.Formato.Nombre(), s.Direccion, s.Referencia, s.Modo.Nombre(), celdasATexto(s.Valores))
		case VerboSetMapProperty:
			fmt.Fprintf(&sb, "set_map_property \"%s\" \"%s\"\n", s.Arg1, s.Arg2)
		case VerboBeginInsertMap:
			fmt.Fprintf(&sb, "begin_insert_map %s\n", s.Arg1)
		case VerboEndInsertMap:
			sb.WriteString("end_insert_map\n")
		case VerboBeginRequires:
			sb.WriteString("begin_requires\n")
		case VerboEndRequires:
			sb.WriteString("end_requires\n")
		case VerboBeginExecutable:
			sb.WriteString("begin_executable\n")
		case VerboEndExecutable:
			sb.WriteString("end_executable\n")
		}
	}
	return sb.String()
}

// --- Ejecucion ---

type ContextoScript struct {
	Propiedades map[string]string
	Mapas       []string
}

func NuevoContextoScript() *ContextoScript {
	return &ContextoScript{Propiedades: make(map[string]string)}
}

func (c *ContextoScript) ConPropiedad(clave, valor string) *ContextoScript {
	c.Propiedades[clave] = valor
	return c
}

type DesviacionScript struct {
	Indice        int
	Direccion     uint64
	Esperado      float64
	Actual        float64
	DesviacionPct float64
}

type ResultadoSearch struct {
	Mapa         string
	Direccion    uint64
	Comparadas   int
	Desviaciones []DesviacionScript
}

type ResultadoReplace struct {
	Mapa      string
	Direccion uint64
	Modo      ScriptModo
	Escritas  int
	Saltadas  int
	Valores   []struct {
		Dir   uint64
		Valor float64
	}
}

type RequisitoScript struct {
	Texto    string
	Cumplido bool
}

type DescripcionMapaScript struct {
	Nombre      string
	Tipo        string
	Vista       string
	Columnas    int
	Filas       int
	Propiedades [][2]string
}

type InformeScript struct {
	Searches   []ResultadoSearch
	Reemplazos []ResultadoReplace
	Mapas      []DescripcionMapaScript
	Requisitos []RequisitoScript
	Avisos     []string
}

func (inf *InformeScript) EsCorrecto() bool {
	for i := range inf.Searches {
		if len(inf.Searches[i].Desviaciones) > 0 {
			return false
		}
	}
	for i := range inf.Requisitos {
		if !inf.Requisitos[i].Cumplido {
			return false
		}
	}
	return true
}

func (inf *InformeScript) Texto() string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "%d search, %d replace, %d mapas definidos\n",
		len(inf.Searches), len(inf.Reemplazos), len(inf.Mapas))
	for _, r := range inf.Searches {
		fmt.Fprintf(&sb, "  search %s en 0x%X: %d celdas, %d desviaciones\n",
			r.Mapa, r.Direccion, r.Comparadas, len(r.Desviaciones))
	}
	for _, r := range inf.Reemplazos {
		fmt.Fprintf(&sb, "  replace %s en 0x%X (%s): %d escritas, %d saltadas\n",
			r.Mapa, r.Direccion, r.Modo.Nombre(), r.Escritas, r.Saltadas)
	}
	for _, r := range inf.Requisitos {
		ok := "no"
		if r.Cumplido {
			ok = "ok"
		}
		fmt.Fprintf(&sb, "  requisito [%s] %s\n", ok, r.Texto)
	}
	for _, a := range inf.Avisos {
		fmt.Fprintf(&sb, "  aviso: %s\n", a)
	}
	return sb.String()
}

func leerCeldaScript(img *MemoryImage, dir uint64, f ScriptFormato) (float64, bool) {
	if f == ScriptByte {
		b, ok := img.Byte(dir)
		return float64(b), ok
	}
	raw, err := img.Read(dir, 2)
	if err != nil {
		return 0, false
	}
	if f.BigEndian() {
		return float64(uint64(raw[0])<<8 | uint64(raw[1])), true
	}
	return float64(uint64(raw[1])<<8 | uint64(raw[0])), true
}

func clampF64(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func escribirCeldaScript(img *MemoryImage, dir uint64, f ScriptFormato, valor float64) error {
	if f == ScriptByte {
		b := byte(clampF64(math.Round(valor), 0, 255))
		return img.Write(dir, []byte{b})
	}
	v := uint16(clampF64(math.Round(valor), 0, 65535))
	var b [2]byte
	if f.BigEndian() {
		b[0], b[1] = byte(v>>8), byte(v)
	} else {
		b[0], b[1] = byte(v), byte(v>>8)
	}
	return img.Write(dir, b[:])
}

// EjecutarScript ejecuta un Script sobre img en el contexto ctx.
func EjecutarScript(script *Script, img *MemoryImage, ctx *ContextoScript) (*InformeScript, error) {
	inf := &InformeScript{}
	inf.Avisos = append(inf.Avisos, script.Avisos...)
	var mapaActual *DescripcionMapaScript
	dentroEjecutable := false

	for i := range script.Sentencias {
		s := &script.Sentencias[i]
		switch s.Verbo {
		case VerboRequiresWinols:
			inf.Requisitos = append(inf.Requisitos, RequisitoScript{
				Texto: fmt.Sprintf("WinOLS %s o superior", s.Arg1), Cumplido: true,
			})
		case VerboRequiresHexdump:
			inf.Requisitos = append(inf.Requisitos, RequisitoScript{
				Texto: "vista hexdump", Cumplido: true,
			})
		case VerboRequiresMap:
			inf.Requisitos = append(inf.Requisitos, RequisitoScript{
				Texto: fmt.Sprintf("mapa de %d columnas x %d filas", s.Cols, s.Filas), Cumplido: true,
			})
		case VerboReplaceMode:
			ms := make([]string, len(s.Modos))
			for j, m := range s.Modos {
				ms[j] = m.Nombre()
			}
			inf.Avisos = append(inf.Avisos, fmt.Sprintf("linea %d: representacion %s", s.Linea, strings.Join(ms, ", ")))
		case VerboCheckProperty:
			actual := ""
			if ctx != nil {
				actual = ctx.Propiedades[s.Arg1]
			}
			cumplido := strings.EqualFold(actual, s.Arg2)
			inf.Requisitos = append(inf.Requisitos, RequisitoScript{
				Texto: fmt.Sprintf("%s = \"%s\"", s.Arg1, s.Arg2), Cumplido: cumplido,
			})
			if !cumplido {
				inf.Avisos = append(inf.Avisos, fmt.Sprintf("linea %d: '%s' es \"%s\", el script exige \"%s\"",
					s.Linea, s.Arg1, actual, s.Arg2))
			}
		case VerboSearch:
			ancho := uint64(s.Formato.Ancho())
			res := ResultadoSearch{Mapa: s.Mapa, Direccion: s.Direccion}
			for idx, c := range s.Valores {
				if !c.Conocida {
					continue
				}
				dir := s.Direccion + uint64(idx)*ancho
				actual, ok := leerCeldaScript(img, dir, s.Formato)
				if !ok {
					continue
				}
				res.Comparadas++
				var desvio float64
				if c.Valor == 0 {
					if actual != 0 {
						desvio = 100
					}
				} else {
					desvio = (math.Abs(c.Valor-actual) / math.Abs(c.Valor)) * 100.0
				}
				if desvio > float64(s.Tolerancia) {
					res.Desviaciones = append(res.Desviaciones, DesviacionScript{
						Indice: idx, Direccion: dir, Esperado: c.Valor, Actual: actual, DesviacionPct: desvio,
					})
				}
			}
			inf.Searches = append(inf.Searches, res)
		case VerboReplace:
			if !dentroEjecutable {
				inf.Avisos = append(inf.Avisos, fmt.Sprintf("linea %d: 'replace' fuera de un bloque 'begin_executable'", s.Linea))
			}
			ancho := uint64(s.Formato.Ancho())
			res := ResultadoReplace{Mapa: s.Mapa, Direccion: s.Direccion, Modo: s.Modo}
			for idx, c := range s.Valores {
				if !c.Conocida {
					res.Saltadas++
					continue
				}
				dir := s.Direccion + uint64(idx)*ancho
				ref, _ := leerCeldaScript(img, dir, s.Formato)
				var nuevo float64
				switch s.Modo {
				case ScriptModoAbsolute:
					nuevo = c.Valor
				case ScriptModoPercent:
					nuevo = ref * (1.0 + c.Valor/100.0)
				case ScriptModoDifference2:
					nuevo = ref + c.Valor
				}
				if escribirCeldaScript(img, dir, s.Formato, nuevo) == nil {
					res.Escritas++
					res.Valores = append(res.Valores, struct {
						Dir   uint64
						Valor float64
					}{Dir: dir, Valor: nuevo})
				}
			}
			inf.Reemplazos = append(inf.Reemplazos, res)
		case VerboSetMapProperty:
			if mapaActual != nil {
				mapaActual.Propiedades = append(mapaActual.Propiedades, [2]string{s.Arg1, s.Arg2})
				switch s.Arg1 {
				case "Typ":
					mapaActual.Tipo = s.Arg2
				case "ViewMode":
					mapaActual.Vista = s.Arg2
				case "Spalten":
					if v, err := strconv.Atoi(s.Arg2); err == nil {
						mapaActual.Columnas = v
					}
				case "Zeilen":
					if v, err := strconv.Atoi(s.Arg2); err == nil {
						mapaActual.Filas = v
					}
				}
			}
		case VerboBeginInsertMap:
			mapaActual = &DescripcionMapaScript{Nombre: s.Arg1}
		case VerboEndInsertMap:
			if mapaActual != nil {
				inf.Mapas = append(inf.Mapas, *mapaActual)
				mapaActual = nil
			}
		case VerboBeginExecutable:
			dentroEjecutable = true
		case VerboEndExecutable:
			dentroEjecutable = false
		}
	}
	if mapaActual != nil {
		nombre := mapaActual.Nombre
		inf.Mapas = append(inf.Mapas, *mapaActual)
		inf.Avisos = append(inf.Avisos, fmt.Sprintf("mapa '%s' sin cerrar", nombre))
	}
	return inf, nil
}
