// Native Bosch DAMOS (.dam) parser for Binols (Pure Go, zero external dependencies):
//   - Supports classic Bosch DAMOS slash-command records (/FWE, /KLI, /KFW, /GKF, /STU,
//     /SST, /UMR, /FKT, /GRP, /GRUPPE, /SPZ) including multi-line records, {...} descriptions,
//     Windows-1252 / Latin-1 umlauts, hex addresses ($1A240, 0x1A240, 1A240h, H'1A240'),
//     conversion factors/offsets/units, axis links, and WinOLS folder hierarchy.
//   - Supports DCM/DAMOS keyword-block syntax (FESTWERT, KENNLINIE, KENNFELD,
//     GRUPPENKENNFELD, STUETZSTELLENVERTEILUNG ... END).
//   - Automatically delegates ASAP2 files renamed to .dam (/begin CHARACTERISTIC).
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package binols

import (
	"bytes"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"
)

// decodeWindows1252ToUTF8 convierte bytes Windows-1252 / ISO-8859-1 a UTF-8 válido
// conservando diéresis y símbolos técnicos alemanes (ä ö ü ß ° µ).
func decodeWindows1252ToUTF8(raw []byte) string {
	raw = bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})
	if utf8.Valid(raw) {
		return string(raw)
	}
	cp1252 := [32]rune{
		0x20AC, 0x0081, 0x201A, 0x0192, 0x201E, 0x2026, 0x2020, 0x2021,
		0x02C6, 0x2030, 0x0160, 0x2039, 0x0152, 0x008D, 0x017D, 0x008F,
		0x0090, 0x2018, 0x2019, 0x201C, 0x201D, 0x2022, 0x2013, 0x2014,
		0x02DC, 0x2122, 0x0161, 0x203A, 0x0153, 0x009D, 0x017E, 0x0178,
	}
	var sb strings.Builder
	sb.Grow(len(raw) + len(raw)/8)
	for _, b := range raw {
		if b < 0x80 {
			sb.WriteByte(b)
		} else if b < 0xA0 {
			sb.WriteRune(cp1252[b-0x80])
		} else {
			sb.WriteRune(rune(b))
		}
	}
	return sb.String()
}

// PareceDAMOS detecta de forma rápida y fiable si un buffer corresponde a un archivo Bosch DAMOS (.dam)
// (útil también cuando el usuario renombra un .dam a .a2l).
func PareceDAMOS(raw []byte) bool {
	if len(raw) == 0 {
		return false
	}
	sampleLen := len(raw)
	if sampleLen > 65536 {
		sampleLen = 65536
	}
	txt := decodeWindows1252ToUTF8(raw[:sampleLen])
	if strings.Contains(txt, "/begin CHARACTERISTIC") || strings.Contains(txt, "/begin PROJECT") {
		return false
	}
	slashHits := 0
	kwHits := 0
	for _, line := range strings.Split(txt, "\n") {
		t := strings.TrimSpace(line)
		if t == "" {
			continue
		}
		up := strings.ToUpper(t)
		if strings.HasPrefix(up, "DAMOS") {
			return true
		}
		if strings.HasPrefix(up, "/FWE") || strings.HasPrefix(up, "/KLI") ||
			strings.HasPrefix(up, "/KFW") || strings.HasPrefix(up, "/GKF") ||
			strings.HasPrefix(up, "/STU") || strings.HasPrefix(up, "/UMR") ||
			strings.HasPrefix(up, "/SPZ") || strings.HasPrefix(up, "/FKT") ||
			strings.HasPrefix(up, "/GRUPPE") || strings.HasPrefix(up, "/FWA") ||
			strings.HasPrefix(up, "/KLA") || strings.HasPrefix(up, "/KFA") {
			slashHits++
			if slashHits >= 2 {
				return true
			}
		}
		if strings.HasPrefix(up, "FESTWERT ") || strings.HasPrefix(up, "KENNLINIE ") ||
			strings.HasPrefix(up, "KENNFELD ") || strings.HasPrefix(up, "GRUPPENKENNFELD ") ||
			strings.HasPrefix(up, "STUETZSTELLENVERTEILUNG ") {
			kwHits++
			if kwHits >= 1 {
				return true
			}
		}
	}
	return slashHits >= 1 || kwHits >= 1
}

// LeerDAM lee y parsea un archivo Bosch DAMOS (.dam) desde disco.
func LeerDAM(path string) (*Ecu, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return ParsearDAM(raw, filepath.Base(path))
}

type damUMR struct {
	ID         string
	Name       string
	Unit       string
	Factor     float64
	Offset     float64
	Reciprocal bool
}

type damAxis struct {
	Name   string
	Desc   string
	Addr   uint64
	HasAdr bool
	Len    int
	Format ValueFormat
	BO     string
	UMR    string
	Unit   string
}

// ParsearDAM parsea un archivo Bosch DAMOS (.dam) tanto en sintaxis clásica de comandos con barra
// (/FWE, /KLI, /KFW, /STU, /UMR, /FKT) como en bloques de texto (FESTWERT/KENNLINIE/KENNFELD),
// o delega automáticamente a ASAP2 si el contenido es un A2L renombrado.
func ParsearDAM(raw []byte, nombre string) (*Ecu, error) {
	if len(raw) == 0 {
		return nil, fmt.Errorf("archivo DAMOS vacío")
	}
	txt := decodeWindows1252ToUTF8(raw)
	if strings.Contains(txt, "/begin CHARACTERISTIC") || strings.Contains(txt, "/begin MODULE") {
		a2l, err := ParseA2l(txt)
		if err == nil {
			ecu := EcuDesdeA2l(a2l)
			if len(ecu.Caracteristicas) > 0 {
				if ecu.Nombre == "" {
					ecu.Nombre = nombre
				}
				return ecu, nil
			}
		}
	}

	ecuSlash := parsearDAMSlashRecords(txt, nombre)
	ecuKw := parsearDAMKeywordBlocks(txt, nombre)
	if len(ecuSlash.Caracteristicas) >= len(ecuKw.Caracteristicas) && len(ecuSlash.Caracteristicas) > 0 {
		return ecuSlash, nil
	}
	if len(ecuKw.Caracteristicas) > 0 {
		return ecuKw, nil
	}
	return nil, fmt.Errorf("no se encontraron mapas o parámetros válidos en el archivo DAMOS (.dam)")
}

// splitDAMFields separa campos DAMOS por comas respetando bloques {...}, comillas "..." y paréntesis (...).
func splitDAMFields(rec string) []string {
	var out []string
	var cur strings.Builder
	braceDepth := 0
	parenDepth := 0
	inQuote := false
	for i := 0; i < len(rec); i++ {
		ch := rec[i]
		if ch == '"' && braceDepth == 0 {
			inQuote = !inQuote
			cur.WriteByte(ch)
			continue
		}
		if !inQuote {
			if ch == '{' {
				braceDepth++
				cur.WriteByte(ch)
				continue
			}
			if ch == '}' && braceDepth > 0 {
				braceDepth--
				cur.WriteByte(ch)
				continue
			}
			if ch == '(' && braceDepth == 0 {
				parenDepth++
				cur.WriteByte(ch)
				continue
			}
			if ch == ')' && braceDepth == 0 && parenDepth > 0 {
				parenDepth--
				cur.WriteByte(ch)
				continue
			}
			if ch == ',' && braceDepth == 0 && parenDepth == 0 {
				out = append(out, strings.TrimSpace(cur.String()))
				cur.Reset()
				continue
			}
		}
		cur.WriteByte(ch)
	}
	if cur.Len() > 0 {
		out = append(out, strings.TrimSpace(cur.String()))
	}
	return out
}

func cleanDAMToken(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 2 && s[0] == '{' && s[len(s)-1] == '}' {
		s = strings.TrimSpace(s[1 : len(s)-1])
	}
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		s = strings.TrimSpace(s[1 : len(s)-1])
	}
	return strings.TrimSpace(s)
}

func parseDAMAddr(tok string) (uint64, bool) {
	t := strings.TrimSpace(cleanDAMToken(tok))
	if t == "" {
		return 0, false
	}
	// Quitar prefijo clave opcional: ADR=..., ADDR=...
	if eq := strings.IndexByte(t, '='); eq >= 0 {
		k := strings.ToUpper(strings.TrimSpace(t[:eq]))
		if k == "ADR" || k == "ADDR" || k == "ADRESSE" || k == "ADDRESS" {
			t = strings.TrimSpace(t[eq+1:])
		}
	}
	up := strings.ToUpper(t)
	if strings.HasPrefix(up, "$") {
		v, err := strconv.ParseUint(up[1:], 16, 64)
		return v, err == nil
	}
	if strings.HasPrefix(up, "0X") {
		v, err := strconv.ParseUint(up[2:], 16, 64)
		return v, err == nil
	}
	if strings.HasPrefix(up, "H'") && strings.HasSuffix(up, "'") && len(up) > 3 {
		v, err := strconv.ParseUint(up[2:len(up)-1], 16, 64)
		return v, err == nil
	}
	if strings.HasSuffix(up, "H") && len(up) > 1 {
		v, err := strconv.ParseUint(up[:len(up)-1], 16, 64)
		return v, err == nil
	}
	// Si tiene dígitos hex A-F y solo caracteres hex, tratar como hex
	hasHexAlpha := false
	allHex := true
	for _, r := range up {
		if (r >= 'A' && r <= 'F') {
			hasHexAlpha = true
		} else if r < '0' || r > '9' {
			allHex = false
			break
		}
	}
	if allHex && hasHexAlpha {
		v, err := strconv.ParseUint(up, 16, 64)
		return v, err == nil
	}
	if allHex && len(up) >= 4 {
		// En Bosch DAMOS muchas direcciones vienen en hex puro sin $ ni 0x (ej. 01819F o 812340)
		v, err := strconv.ParseUint(up, 16, 64)
		return v, err == nil
	}
	return 0, false
}

func parseDAMFloat(tok string) (float64, bool) {
	t := strings.TrimSpace(strings.ReplaceAll(cleanDAMToken(tok), ",", "."))
	if t == "" {
		return 0, false
	}
	v, err := strconv.ParseFloat(t, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, false
	}
	return v, true
}

func parseDAMFormatAndOrder(tokens []string, defaultBO string) (ValueFormat, string) {
	fmtVal := FormatOtro
	bo := defaultBO
	for _, raw := range tokens {
		u := strings.ToUpper(strings.TrimSpace(cleanDAMToken(raw)))
		if u == "" {
			continue
		}
		switch {
		case strings.Contains(u, "HILO") || strings.Contains(u, "MOTOROLA") || u == "BE" || u == "MSB_LAST":
			bo = "MSB_LAST"
		case strings.Contains(u, "LOHI") || strings.Contains(u, "INTEL") || u == "LE" || u == "MSB_FIRST":
			bo = "MSB_FIRST"
		}
		switch u {
		case "UBYTE", "BYTE", "BYTE_U", "8BIT", "UINT8", "U8", "B", "1B":
			fmtVal = FormatUByte
		case "SBYTE", "BYTE_S", "INT8", "S8", "SB":
			fmtVal = FormatSByte
		case "UWORD", "WORD", "WORD_U", "16BIT", "UINT16", "U16", "W", "2B":
			fmtVal = FormatUWord
		case "SWORD", "WORD_S", "INT16", "S16", "SW":
			fmtVal = FormatSWord
		case "ULONG", "LONG", "LONG_U", "32BIT", "UINT32", "U32", "L", "4B":
			fmtVal = FormatULong
		case "SLONG", "LONG_S", "INT32", "S32", "SL":
			fmtVal = FormatSLong
		case "FLOAT", "FLOAT32", "IEEE32", "REAL":
			fmtVal = FormatFloat
		}
	}
	if fmtVal == FormatOtro {
		fmtVal = FormatUWord
	}
	if bo == "" {
		bo = "MSB_FIRST"
	}
	return fmtVal, bo
}

func parsearDAMSlashRecords(txt, ecuName string) *Ecu {
	ecu := &Ecu{
		Nombre:        ecuName,
		CompuMethods:  map[string]CompuMethod{},
		RecordLayouts: map[string]RecordLayout{},
	}
	umrs := map[string]damUMR{}
	folders := map[string]string{}
	axes := map[string]damAxis{}
	defaultBO := "MSB_FIRST"

	// Unir líneas de continuación en registros lógicos que empiezan con '/'
	var records []string
	var cur strings.Builder
	flush := func() {
		s := strings.TrimSpace(cur.String())
		if s != "" {
			records = append(records, s)
		}
		cur.Reset()
	}
	for _, rawLine := range strings.Split(strings.ReplaceAll(txt, "\r\n", "\n"), "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" || strings.HasPrefix(line, "*") || strings.HasPrefix(line, ";") {
			continue
		}
		if strings.HasPrefix(line, "/") {
			flush()
			cur.WriteString(line)
		} else if cur.Len() > 0 {
			cur.WriteByte(' ')
			cur.WriteString(line)
		}
	}
	flush()

	// Primera pasada: recolectar /SPZ (endianness), /FKT /GRUPPE (carpetas), /UMR (conversiones) y /STU (ejes)
	activeFolder := ""
	for _, rec := range records {
		fields := splitDAMFields(rec)
		if len(fields) == 0 {
			continue
		}
		cmd := strings.ToUpper(strings.TrimSpace(fields[0]))
		// Algunos archivos escriben "/KFW nombre, ..." sin coma tras el comando
		if sp := strings.IndexAny(cmd, " \t"); sp > 0 {
			rest := strings.TrimSpace(fields[0][sp:])
			cmd = cmd[:sp]
			fields = append([]string{cmd, rest}, fields[1:]...)
		}
		switch cmd {
		case "/SPZ", "/HDR", "/PRO":
			up := strings.ToUpper(rec)
			if strings.Contains(up, "MOTOROLA") || strings.Contains(up, "HILO") || strings.Contains(up, "MSB_LAST") {
				defaultBO = "MSB_LAST"
			}
		case "/FKT", "/GRP", "/GRUPPE", "/KAP":
			if len(fields) >= 3 {
				id := cleanDAMToken(fields[1])
				nm := cleanDAMToken(fields[2])
				if nm == "" {
					nm = id
				}
				if id != "" {
					folders[strings.ToUpper(id)] = nm
				}
				activeFolder = nm
			} else if len(fields) == 2 {
				activeFolder = cleanDAMToken(fields[1])
			}
		case "/UMR":
			// Formatos habituales:
			//   /UMR, id, name, unit, factor, offset
			//   /UMR, id, unit, A, B, C, D, E, F (o factor/offset)
			if len(fields) < 3 {
				continue
			}
			id := cleanDAMToken(fields[1])
			u := damUMR{ID: id, Name: id, Factor: 1.0}
			var nums []float64
			for _, f := range fields[2:] {
				cf := cleanDAMToken(f)
				if cf == "" {
					continue
				}
				if v, ok := parseDAMFloat(cf); ok {
					nums = append(nums, v)
				} else if u.Unit == "" && len(cf) <= 24 && !strings.HasPrefix(cf, "/") {
					if u.Name == id && len(fields) >= 5 && !strings.ContainsAny(cf, "/%°") {
						u.Name = cf
					} else {
						u.Unit = cf
					}
				}
			}
			if len(nums) >= 2 && nums[0] != 0 {
				// Si hay 1 o 2 valores: factor, offset; si hay 4+ (p.ej. rat_func/a,b,c,d): detectar lineal
				if len(nums) <= 3 {
					u.Factor = nums[0]
					u.Offset = nums[1]
				} else if nums[1] != 0 {
					// Bosch UMR estándar frecuente: p0=divisor/0, p1=mult, p2=offset o A/B/C/D
					u.Factor = nums[0]
					if u.Factor == 0 {
						u.Factor = nums[1]
					}
					u.Offset = nums[len(nums)-1]
				}
			} else if len(nums) == 1 && nums[0] != 0 {
				u.Factor = nums[0]
			}
			if id != "" {
				umrs[strings.ToUpper(id)] = u
				cmName := "UMR_" + id
				ecu.CompuMethods[cmName] = CompuMethod{
					Nombre:         cmName,
					ConversionType: "LINEAR",
					Unit:           u.Unit,
					CoeffsLinear:   [2]float64{u.Factor, u.Offset},
					TieneLinear:    true,
				}
			}
		case "/STU", "/SST":
			if len(fields) < 4 {
				continue
			}
			ax := damAxis{
				Name:   cleanDAMToken(fields[1]),
				Format: FormatUWord,
				BO:     defaultBO,
			}
			for _, f := range fields[2:] {
				cf := strings.TrimSpace(f)
				if strings.HasPrefix(cf, "{") {
					ax.Desc = cleanDAMToken(cf)
					continue
				}
				if !ax.HasAdr {
					if a, ok := parseDAMAddr(cf); ok {
						ax.Addr = a
						ax.HasAdr = true
						continue
					}
				}
				if ax.Len == 0 {
					if n, err := strconv.Atoi(cleanDAMToken(cf)); err == nil && n >= 2 && n <= 512 {
						ax.Len = n
						continue
					}
				}
				if um, ok := umrs[strings.ToUpper(cleanDAMToken(cf))]; ok {
					ax.UMR = "UMR_" + um.ID
					ax.Unit = um.Unit
				}
			}
			ax.Format, ax.BO = parseDAMFormatAndOrder(fields[2:], defaultBO)
			if ax.Name != "" {
				axes[strings.ToUpper(ax.Name)] = ax
			}
		}
	}

	// Segunda pasada: extraer /FWE (escalares), /KLI (curvas 1D), /KFW /GKF (mapas 2D)
	curFolder := ""
	_ = activeFolder
	for _, rec := range records {
		fields := splitDAMFields(rec)
		if len(fields) == 0 {
			continue
		}
		cmd := strings.ToUpper(strings.TrimSpace(fields[0]))
		if sp := strings.IndexAny(cmd, " \t"); sp > 0 {
			rest := strings.TrimSpace(fields[0][sp:])
			cmd = cmd[:sp]
			fields = append([]string{cmd, rest}, fields[1:]...)
		}
		if cmd == "/FKT" || cmd == "/GRP" || cmd == "/GRUPPE" || cmd == "/KAP" {
			if len(fields) >= 3 && cleanDAMToken(fields[2]) != "" {
				curFolder = cleanDAMToken(fields[2])
			} else if len(fields) >= 2 {
				curFolder = cleanDAMToken(fields[1])
			}
			continue
		}
		kind := 0 // 1=scalar, 2=curve 1D, 3=map 2D
		switch cmd {
		case "/FWE", "/FWA", "/FW", "/SCAL":
			kind = 1
		case "/KLI", "/KLA", "/KL":
			kind = 2
		case "/KFW", "/KFA", "/GKF", "/KFM", "/KF":
			kind = 3
		default:
			continue
		}
		if len(fields) < 3 {
			continue
		}
		name := cleanDAMToken(fields[1])
		if name == "" {
			continue
		}
		desc := ""
		var addr uint64
		hasAddr := false
		var smallInts []int
		convName := ""
		unit := ""
		folder := curFolder
		var axRefs []damAxis
		var fmtHints []string

		for _, rawF := range fields[2:] {
			rf := strings.TrimSpace(rawF)
			if rf == "" {
				continue
			}
			if strings.HasPrefix(rf, "{") || strings.HasPrefix(rf, "\"") {
				if desc == "" {
					desc = cleanDAMToken(rf)
				}
				continue
			}
			cf := cleanDAMToken(rf)
			up := strings.ToUpper(cf)

			// Dirección hex (primera dirección válida que aparezca)
			if !hasAddr && (strings.HasPrefix(cf, "$") || strings.HasPrefix(up, "0X") || strings.HasSuffix(up, "H") || strings.HasPrefix(up, "H'") || strings.HasPrefix(up, "ADR=")) {
				if a, ok := parseDAMAddr(cf); ok {
					addr = a
					hasAddr = true
					continue
				}
			}
			// Referencia a eje /STU conocido
			if ax, okAx := axes[up]; okAx {
				axRefs = append(axRefs, ax)
				continue
			}
			// Referencia a conversión /UMR conocida
			if um, okU := umrs[up]; okU {
				convName = "UMR_" + um.ID
				unit = um.Unit
				continue
			}
			// Referencia a carpeta /FKT conocida
			if fn, okF := folders[up]; okF {
				folder = fn
				continue
			}
			// Entero pequeño: dimensiones (X, Y) o ancho en bytes (1/2/4)
			if n, err := strconv.Atoi(cf); err == nil {
				if n >= 1 && n <= 256 {
					smallInts = append(smallInts, n)
					continue
				}
			}
			// Fallback dirección hex pura (>=4 hex chars sin prefijo)
			if !hasAddr && len(cf) >= 4 {
				if a, ok := parseDAMAddr(cf); ok {
					addr = a
					hasAddr = true
					continue
				}
			}
			fmtHints = append(fmtHints, cf)
		}
		if !hasAddr {
			continue
		}

		fmtVal, bo := parseDAMFormatAndOrder(fmtHints, defaultBO)
		// Interpretar dimensiones según tipo (/FWE, /KLI, /KFW)
		var dims []int
		switch kind {
		case 1:
			dims = nil // 1x1 escalar verdadero
			if fmtVal == FormatUWord && len(smallInts) > 0 && smallInts[0] == 1 {
				fmtVal = FormatUByte
			}
		case 2:
			n := 1
			if len(smallInts) >= 1 && smallInts[0] > 1 {
				n = smallInts[0]
			} else if len(axRefs) >= 1 && axRefs[0].Len > 1 {
				n = axRefs[0].Len
			}
			if n > 1 {
				dims = []int{n}
			}
			if len(smallInts) >= 2 && fmtVal == FormatUWord {
				if smallInts[1] == 1 {
					fmtVal = FormatUByte
				} else if smallInts[1] == 4 {
					fmtVal = FormatULong
				}
			}
		case 3:
			rows, cols := 0, 0
			if len(smallInts) >= 2 && smallInts[0] >= 2 && smallInts[1] >= 2 {
				cols, rows = smallInts[0], smallInts[1]
			} else if len(axRefs) >= 2 && axRefs[0].Len >= 2 && axRefs[1].Len >= 2 {
				cols, rows = axRefs[0].Len, axRefs[1].Len
			} else if len(smallInts) >= 1 && smallInts[0] >= 2 {
				rows, cols = smallInts[0], smallInts[0]
			}
			if rows >= 2 && cols >= 2 {
				dims = []int{rows, cols}
			}
			if len(smallInts) >= 3 && fmtVal == FormatUWord {
				if smallInts[2] == 1 {
					fmtVal = FormatUByte
				} else if smallInts[2] == 4 {
					fmtVal = FormatULong
				}
			}
		}

		aCopy := addr
		ch := Characteristic{
			Nombre:      name,
			Descripcion: desc,
			Folder:      folder,
			Address:     &aCopy,
			Format:      fmtVal,
			ByteOrder:   bo,
			Dims:        dims,
			Unit:        unit,
			Conversion:  convName,
			NotaOrigen:  "DAMOS",
		}
		if len(axRefs) >= 1 && axRefs[0].HasAdr {
			xa := axRefs[0].Addr
			ch.AxisXAddr = &xa
			ch.AxisXName = axRefs[0].Name
			ch.AxisXUnit = axRefs[0].Unit
			ch.AxisXFormat = axRefs[0].Format
			ch.AxisXByteOrder = axRefs[0].BO
			ch.AxisXConv = axRefs[0].UMR
		}
		if len(axRefs) >= 2 && axRefs[1].HasAdr {
			ya := axRefs[1].Addr
			ch.AxisYAddr = &ya
			ch.AxisYName = axRefs[1].Name
			ch.AxisYUnit = axRefs[1].Unit
			ch.AxisYFormat = axRefs[1].Format
			ch.AxisYByteOrder = axRefs[1].BO
			ch.AxisYConv = axRefs[1].UMR
		}
		ecu.Caracteristicas = append(ecu.Caracteristicas, ch)
	}
	return ecu
}

// parsearDAMKeywordBlocks soporta archivos DAMOS/DCM de bloque (FESTWERT / KENNLINIE / KENNFELD ... END).
func parsearDAMKeywordBlocks(txt, ecuName string) *Ecu {
	ecu := &Ecu{
		Nombre:        ecuName,
		CompuMethods:  map[string]CompuMethod{},
		RecordLayouts: map[string]RecordLayout{},
	}
	lines := strings.Split(strings.ReplaceAll(txt, "\r\n", "\n"), "\n")
	cmIdx := 0
	for i := 0; i < len(lines); i++ {
		ln := strings.TrimSpace(lines[i])
		if ln == "" || strings.HasPrefix(ln, "*") || strings.HasPrefix(ln, "!") {
			continue
		}
		parts := strings.Fields(ln)
		if len(parts) < 2 {
			continue
		}
		kw := strings.ToUpper(parts[0])
		kind := 0
		switch kw {
		case "FESTWERT":
			kind = 1
		case "KENNLINIE", "FESTWERTEBLOCK":
			kind = 2
		case "KENNFELD", "GRUPPENKENNFELD":
			kind = 3
		default:
			continue
		}
		name := cleanDAMToken(parts[1])
		rows, cols := 1, 1
		if kind == 2 && len(parts) >= 3 {
			if n, err := strconv.Atoi(parts[2]); err == nil && n > 1 {
				cols = n
			}
		} else if kind == 3 && len(parts) >= 4 {
			if nx, err := strconv.Atoi(parts[2]); err == nil && nx > 1 {
				cols = nx
			}
			if ny, err := strconv.Atoi(parts[3]); err == nil && ny > 1 {
				rows = ny
			}
		}
		desc, folder, unit := "", "", ""
		var addr uint64
		hasAddr := false
		fmtVal := FormatUWord
		bo := "MSB_FIRST"
		factor, offset := 1.0, 0.0
		var axX, axY []float64

		for i++; i < len(lines); i++ {
			sub := strings.TrimSpace(lines[i])
			if sub == "" {
				continue
			}
			upSub := strings.ToUpper(sub)
			if upSub == "END" || strings.HasPrefix(upSub, "END ") {
				break
			}
			sp := strings.Fields(sub)
			if len(sp) < 2 {
				continue
			}
			tag := strings.ToUpper(sp[0])
			rest := strings.TrimSpace(sub[len(sp[0]):])
			switch tag {
			case "LANGNAME", "BESCHREIBUNG", "DESC":
				desc = cleanDAMToken(rest)
			case "FUNKTION", "GRUPPE", "FOLDER":
				folder = cleanDAMToken(rest)
			case "EINHEIT_W", "UNIT":
				unit = cleanDAMToken(rest)
			case "ADRESSE", "ADR", "ADDRESS", "STARTADDR":
				if a, ok := parseDAMAddr(sp[1]); ok {
					addr = a
					hasAddr = true
				}
			case "FAKTOR", "FACTOR":
				if v, ok := parseDAMFloat(sp[1]); ok && v != 0 {
					factor = v
				}
			case "OFFSET":
				if v, ok := parseDAMFloat(sp[1]); ok {
					offset = v
				}
			case "TYP", "TYPE", "FORMAT", "DATATYPE":
				fmtVal, bo = parseDAMFormatAndOrder(sp[1:], bo)
			case "ST/X":
				for _, t := range sp[1:] {
					if v, ok := parseDAMFloat(t); ok {
						axX = append(axX, v)
					}
				}
			case "ST/Y":
				for _, t := range sp[1:] {
					if v, ok := parseDAMFloat(t); ok {
						axY = append(axY, v)
					}
				}
			}
		}
		if !hasAddr || name == "" {
			continue
		}
		var dims []int
		if rows > 1 && cols > 1 {
			dims = []int{rows, cols}
		} else if cols > 1 {
			dims = []int{cols}
		}
		convName := ""
		if math.Abs(factor-1.0) > 1e-9 || math.Abs(offset) > 1e-9 || unit != "" {
			cmIdx++
			convName = fmt.Sprintf("CM_DAM_%d", cmIdx)
			ecu.CompuMethods[convName] = CompuMethod{
				Nombre:         convName,
				ConversionType: "LINEAR",
				Unit:           unit,
				CoeffsLinear:   [2]float64{factor, offset},
				TieneLinear:    true,
			}
		}
		aCopy := addr
		ecu.Caracteristicas = append(ecu.Caracteristicas, Characteristic{
			Nombre:      name,
			Descripcion: desc,
			Folder:      folder,
			Address:     &aCopy,
			Format:      fmtVal,
			ByteOrder:   bo,
			Dims:        dims,
			Unit:        unit,
			Conversion:  convName,
			AxisX:       axX,
			AxisY:       axY,
			NotaOrigen:  "DAMOS",
		})
	}
	return ecu
}
