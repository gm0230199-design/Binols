// Native TunerPro XDF (.xdf) parser for binols.
// Converts XDF tables and constants directly into the core Ecu domain model
// using only Go's standard library (encoding/xml, zero external dependencies).
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package binols

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"
)

type xdfFile struct {
	XMLName   xml.Name      `xml:"XDFFORMAT"`
	Header    xdfHeader     `xml:"XDFHEADER"`
	Tables    []xdfTable    `xml:"XDFTABLE"`
	Constants []xdfConstant `xml:"XDFCONSTANT"`
}

type xdfHeader struct {
	Title          string          `xml:"deftitle"`
	Description    string          `xml:"description"`
	BaseOffsetText string          `xml:"baseoffset"`
	BaseOffsetElem *xdfBaseOffset  `xml:"BASEOFFSET"`
	Defaults       *xdfDefaults    `xml:"DEFAULTS"`
	Categories     []xdfCategory   `xml:"CATEGORY"`
}

type xdfBaseOffset struct {
	Offset   string `xml:"offset,attr"`
	Subtract int    `xml:"subtract,attr"`
}

type xdfDefaults struct {
	DataSizeBits int `xml:"datasizeinbits,attr"`
	Signed       int `xml:"signed,attr"`
	LSBFirst     int `xml:"lsbfirst,attr"`
	Float        int `xml:"float,attr"`
}

type xdfCategory struct {
	Index string `xml:"index,attr"`
	Name  string `xml:"name,attr"`
}

type xdfTable struct {
	Title       string    `xml:"title"`
	Description string    `xml:"description"`
	Axes        []xdfAxis `xml:"XDFAXIS"`
}

type xdfAxis struct {
	ID         string          `xml:"id,attr"`
	IndexCount int             `xml:"indexcount"`
	Units      string          `xml:"units"`
	Embedded   xdfEmbeddedData `xml:"EMBEDDEDDATA"`
	Math       xdfMath         `xml:"MATH"`
	Labels     []xdfLabel      `xml:"LABEL"`
}

type xdfConstant struct {
	Title       string          `xml:"title"`
	Description string          `xml:"description"`
	Units       string          `xml:"units"`
	Embedded    xdfEmbeddedData `xml:"EMBEDDEDDATA"`
	Math        xdfMath         `xml:"MATH"`
}

type xdfMath struct {
	Equation string `xml:"equation,attr"`
}

type xdfLabel struct {
	Index int    `xml:"index,attr"`
	Value string `xml:"value,attr"`
}

type xdfEmbeddedData struct {
	Address   string `xml:"mmedaddress,attr"`
	Bits      int    `xml:"mmedelementsizebits,attr"`
	TypeFlags string `xml:"mmedtypeflags,attr"`
	RowCount  int    `xml:"mmedrowcount,attr"`
	ColCount  int    `xml:"mmedcolcount,attr"`
}

func parseXDFHexUint(s string) (uint64, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, false
	}
	s = strings.TrimPrefix(strings.TrimPrefix(s, "0x"), "0X")
	v, err := strconv.ParseUint(s, 16, 64)
	if err != nil {
		return 0, false
	}
	return v, true
}

func parseXDFFlags(s string) uint64 {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0
	}
	if strings.HasPrefix(s, "0x") || strings.HasPrefix(s, "0X") {
		v, _ := strconv.ParseUint(s[2:], 16, 64)
		return v
	}
	v, _ := strconv.ParseUint(s, 10, 64)
	return v
}

func xdfFormatAndOrder(bits int, flags uint64) (ValueFormat, string) {
	signed := (flags & 1) != 0
	lsbFirst := (flags & 2) != 0
	isFloat := (flags & 0x10000) != 0
	// En model.go (LeerValor/EscribirValor), "MSB_FIRST" selecciona Little Endian
	// y "MSB_LAST" selecciona Big Endian (convención del oráculo).
	bo := "MSB_LAST"
	if lsbFirst {
		bo = "MSB_FIRST"
	}
	if isFloat {
		if bits == 64 {
			return FormatDouble, bo
		}
		return FormatFloat, bo
	}
	switch bits {
	case 16:
		if signed {
			return FormatSWord, bo
		}
		return FormatUWord, bo
	case 32:
		if signed {
			return FormatSLong, bo
		}
		return FormatULong, bo
	default:
		if signed {
			return FormatSByte, bo
		}
		return FormatUByte, bo
	}
}

func xdfTypeFlags(f ValueFormat, byteOrder string) int {
	typeFlags := 0
	switch f {
	case FormatSByte, FormatSWord, FormatSLong, FormatS64:
		typeFlags |= 0x01 // signed
	case FormatFloat, FormatDouble:
		typeFlags |= 0x10000 // float
	}
	// En model.go: MSB_FIRST = Little Endian (bit 1 = 1 en XDF), MSB_LAST = Big Endian (bit 1 = 0)
	if !strings.EqualFold(byteOrder, "MSB_LAST") {
		typeFlags |= 0x02
	}
	return typeFlags
}

// evalXDFExpr evalúa expresiones aritméticas simples (+, -, *, /, paréntesis, X)
// usadas en <MATH equation="..."/> de archivos TunerPro XDF.
type xdfExprParser struct {
	s   string
	pos int
	x   float64
}

func (p *xdfExprParser) skipWS() {
	for p.pos < len(p.s) && (p.s[p.pos] == ' ' || p.s[p.pos] == '\t' || p.s[p.pos] == '\r' || p.s[p.pos] == '\n') {
		p.pos++
	}
}

func (p *xdfExprParser) parseAddSub() (float64, bool) {
	v, ok := p.parseMulDiv()
	if !ok {
		return 0, false
	}
	for {
		p.skipWS()
		if p.pos >= len(p.s) {
			break
		}
		op := p.s[p.pos]
		if op != '+' && op != '-' {
			break
		}
		p.pos++
		r, ok := p.parseMulDiv()
		if !ok {
			return 0, false
		}
		if op == '+' {
			v += r
		} else {
			v -= r
		}
	}
	return v, true
}

func (p *xdfExprParser) parseMulDiv() (float64, bool) {
	v, ok := p.parseUnary()
	if !ok {
		return 0, false
	}
	for {
		p.skipWS()
		if p.pos >= len(p.s) {
			break
		}
		op := p.s[p.pos]
		if op != '*' && op != '/' {
			break
		}
		p.pos++
		r, ok := p.parseUnary()
		if !ok {
			return 0, false
		}
		if op == '*' {
			v *= r
		} else {
			if r == 0 {
				return 0, false
			}
			v /= r
		}
	}
	return v, true
}

func (p *xdfExprParser) parseUnary() (float64, bool) {
	p.skipWS()
	if p.pos < len(p.s) && (p.s[p.pos] == '+' || p.s[p.pos] == '-') {
		op := p.s[p.pos]
		p.pos++
		v, ok := p.parseUnary()
		if !ok {
			return 0, false
		}
		if op == '-' {
			return -v, true
		}
		return v, true
	}
	return p.parsePrimary()
}

func (p *xdfExprParser) parsePrimary() (float64, bool) {
	p.skipWS()
	if p.pos >= len(p.s) {
		return 0, false
	}
	if p.s[p.pos] == '(' {
		p.pos++
		v, ok := p.parseAddSub()
		if !ok {
			return 0, false
		}
		p.skipWS()
		if p.pos >= len(p.s) || p.s[p.pos] != ')' {
			return 0, false
		}
		p.pos++
		return v, true
	}
	if p.s[p.pos] == 'X' || p.s[p.pos] == 'x' {
		p.pos++
		return p.x, true
	}
	start := p.pos
	hasDot := false
	for p.pos < len(p.s) {
		c := p.s[p.pos]
		if c >= '0' && c <= '9' {
			p.pos++
		} else if c == '.' && !hasDot {
			hasDot = true
			p.pos++
		} else if (c == 'e' || c == 'E') && p.pos > start {
			p.pos++
			if p.pos < len(p.s) && (p.s[p.pos] == '+' || p.s[p.pos] == '-') {
				p.pos++
			}
		} else {
			break
		}
	}
	if p.pos == start {
		return 0, false
	}
	v, err := strconv.ParseFloat(p.s[start:p.pos], 64)
	if err != nil {
		return 0, false
	}
	return v, true
}

func parseXDFMathLinear(eq string) (factor float64, offset float64, ok bool) {
	eq = strings.TrimSpace(eq)
	if eq == "" || strings.EqualFold(eq, "X") {
		return 1, 0, false
	}
	evalAt := func(xv float64) (float64, bool) {
		p := xdfExprParser{s: eq, x: xv}
		v, ok := p.parseAddSub()
		if !ok {
			return 0, false
		}
		p.skipWS()
		if p.pos != len(p.s) || math.IsNaN(v) || math.IsInf(v, 0) {
			return 0, false
		}
		return v, true
	}
	y0, ok0 := evalAt(0)
	y1, ok1 := evalAt(1)
	y2, ok2 := evalAt(2)
	if !ok0 || !ok1 || !ok2 {
		return 1, 0, false
	}
	f := y1 - y0
	off := y0
	if math.Abs((2*f+off)-y2) > 1e-5*(1+math.Abs(y2)) {
		return 1, 0, false
	}
	if math.Abs(f-1) < 1e-9 && math.Abs(off) < 1e-9 {
		return 1, 0, false
	}
	return f, off, true
}

func parseXDFMathReciprocal(eq string) (factor float64, offset float64, ok bool) {
	eq = strings.TrimSpace(eq)
	if eq == "" || !strings.Contains(eq, "/") {
		return 1, 0, false
	}
	evalAt := func(xv float64) (float64, bool) {
		p := xdfExprParser{s: eq, x: xv}
		v, ok := p.parseAddSub()
		if !ok {
			return 0, false
		}
		p.skipWS()
		if p.pos != len(p.s) || math.IsNaN(v) || math.IsInf(v, 0) {
			return 0, false
		}
		return v, true
	}
	y1, ok1 := evalAt(1)
	y2, ok2 := evalAt(2)
	y4, ok4 := evalAt(4)
	if !ok1 || !ok2 || !ok4 {
		return 1, 0, false
	}
	f := 2.0 * (y1 - y2)
	off := y1 - f
	if math.Abs(f) < 1e-9 {
		return 1, 0, false
	}
	if math.Abs((f/4.0+off)-y4) > 1e-4*(1+math.Abs(y4)) {
		return 1, 0, false
	}
	return f, off, true
}

func formatXDFEquation(ecu *Ecu, convName string) string {
	eq := "X"
	if cm, ok := ecu.CompuMethods[convName]; ok {
		if f, off, isRecip := cm.EsReciproco(); isRecip {
			if math.Abs(off) > 1e-9 {
				eq = fmt.Sprintf("(%g/X)+(%g)", f, off)
			} else {
				eq = fmt.Sprintf("%g/X", f)
			}
			return eq
		}
		if cm.TieneLinear {
			f, off := cm.CoeffsLinear[0], cm.CoeffsLinear[1]
			if math.Abs(off) > 1e-9 {
				eq = fmt.Sprintf("X*%g+(%g)", f, off)
			} else {
				eq = fmt.Sprintf("X*%g", f)
			}
		} else if cm.TieneCoeffs && cm.Coeffs[1] != 0 && cm.Coeffs[0] == 0 && cm.Coeffs[3] == 0 && cm.Coeffs[4] == 0 {
			f := cm.Coeffs[5] / cm.Coeffs[1]
			off := -cm.Coeffs[2] / cm.Coeffs[1]
			if math.Abs(off) > 1e-9 {
				eq = fmt.Sprintf("X*%g+(%g)", f, off)
			} else {
				eq = fmt.Sprintf("X*%g", f)
			}
		}
	}
	return eq
}

func cleanXDFIdent(s string) string {
	var sb strings.Builder
	prevUs := false
	for _, r := range strings.TrimSpace(s) {
		ok := (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9')
		if ok {
			sb.WriteRune(r)
			prevUs = false
		} else if !prevUs && sb.Len() > 0 {
			sb.WriteByte('_')
			prevUs = true
		}
	}
	out := strings.Trim(sb.String(), "_")
	if out == "" {
		return "XDF_Map"
	}
	if out[0] >= '0' && out[0] <= '9' {
		out = "M_" + out
	}
	if len(out) > 48 {
		out = out[:48]
	}
	return out
}

// LeerXDF parses a TunerPro .xdf definition file and returns a populated Ecu model.
func LeerXDF(ruta string) (*Ecu, error) {
	raw, err := os.ReadFile(ruta)
	if err != nil {
		return nil, err
	}
	return LeerXDFBytes(raw, ruta)
}

func xdfSanitizeUTF8(raw []byte) []byte {
	if utf8.Valid(raw) {
		return raw
	}
	var out bytes.Buffer
	out.Grow(len(raw) + 64)
	for len(raw) > 0 {
		r, sz := utf8.DecodeRune(raw)
		if r == utf8.RuneError && sz == 1 {
			out.WriteRune(rune(raw[0]))
			raw = raw[1:]
		} else {
			out.WriteRune(r)
			raw = raw[sz:]
		}
	}
	return out.Bytes()
}

func xdfApplyBaseOffset(addr uint64, baseOff int64) uint64 {
	res := int64(addr) + baseOff
	if res < 0 {
		return addr
	}
	return uint64(res)
}

func xdfParseIntOrHex(s string) (int64, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, false
	}
	neg := false
	if strings.HasPrefix(s, "-") {
		neg = true
		s = strings.TrimSpace(s[1:])
	} else if strings.HasPrefix(s, "+") {
		s = strings.TrimSpace(s[1:])
	}
	var v int64
	var err error
	if strings.HasPrefix(s, "0x") || strings.HasPrefix(s, "0X") {
		var u uint64
		u, err = strconv.ParseUint(s[2:], 16, 64)
		v = int64(u)
	} else {
		v, err = strconv.ParseInt(s, 10, 64)
	}
	if err != nil {
		return 0, false
	}
	if neg {
		v = -v
	}
	return v, true
}

func xdfDefaultTypeFlags(def *xdfDefaults) uint64 {
	if def == nil {
		return 0
	}
	var f uint64
	if def.Signed != 0 {
		f |= 0x01
	}
	if def.LSBFirst != 0 {
		f |= 0x02
	}
	if def.Float != 0 {
		f |= 0x10000
	}
	return f
}

// leerXDFLegacyV111 parsea archivos TunerPro XDF v1.11 en formato texto (%%HEADER%% / %%TABLE%% / %%CONSTANT%%).
func leerXDFLegacyV111(raw []byte, ruta string) (*Ecu, error) {
	txt := string(xdfSanitizeUTF8(raw))
	txt = strings.ReplaceAll(txt, "\r\n", "\n")
	lines := strings.Split(txt, "\n")

	ecu := &Ecu{
		Nombre:        strings.TrimSuffix(filepath.Base(ruta), filepath.Ext(ruta)),
		CompuMethods:  map[string]CompuMethod{},
		RecordLayouts: map[string]RecordLayout{},
	}
	seen := map[string]bool{}
	uniqueName := func(rawTitle string) string {
		base := cleanXDFIdent(rawTitle)
		nm := base
		for k := 2; seen[nm]; k++ {
			nm = fmt.Sprintf("%s_%d", base, k)
		}
		seen[nm] = true
		return nm
	}
	registerMath := func(cmName, eqRaw, unit string) string {
		eq := strings.TrimSpace(eqRaw)
		if idx := strings.IndexByte(eq, ','); idx >= 0 {
			eq = strings.TrimSpace(eq[:idx])
		}
		if f, off, ok := parseXDFMathLinear(eq); ok {
			ecu.CompuMethods[cmName] = CompuMethod{
				Nombre:         cmName,
				ConversionType: "LINEAR",
				Unit:           strings.TrimSpace(unit),
				CoeffsLinear:   [2]float64{f, off},
				TieneLinear:    true,
			}
			return cmName
		}
		if f, off, ok := parseXDFMathReciprocal(eq); ok {
			ecu.CompuMethods[cmName] = CompuMethod{
				Nombre:         cmName,
				ConversionType: "RECIPROCAL",
				Unit:           strings.TrimSpace(unit),
				CoeffsLinear:   [2]float64{f, off},
				TieneLinear:    true,
				Reciprocal:     true,
			}
			return cmName
		}
		return ""
	}

	var baseOff int64
	section := ""
	kv := map[string]string{}

	flushSection := func() {
		if section == "HEADER" {
			if t := strings.Trim(kv["DefTitle"], `"`); strings.TrimSpace(t) != "" {
				ecu.Nombre = strings.TrimSpace(t)
			}
			if bo, ok := xdfParseIntOrHex(kv["BaseOffset"]); ok {
				baseOff = bo
			}
			return
		}
		if section != "TABLE" && section != "CONSTANT" {
			return
		}
		addrStr := strings.TrimSpace(kv["Address"])
		addrRaw, ok := parseXDFHexUint(addrStr)
		if !ok {
			if dec, okD := xdfParseIntOrHex(addrStr); okD && dec >= 0 {
				addrRaw = uint64(dec)
				ok = true
			}
		}
		if !ok {
			return
		}
		addr := xdfApplyBaseOffset(addrRaw, baseOff)

		bits := 8
		if b, okB := xdfParseIntOrHex(kv["SizeInBits"]); okB && b > 0 {
			bits = int(b)
		}
		flags := parseXDFFlags(kv["Flags"])
		// En XDF v1.11: bit 0 (0x1)=Signed, bit 1 (0x2)=LSBFirst (Intel/LoHi)
		vf, bo := xdfFormatAndOrder(bits, flags)

		title := strings.Trim(kv["Title"], `"`)
		desc := strings.Trim(kv["Desc"], `"`)
		if title == "" {
			title = fmt.Sprintf("XDF_%06X", addr)
		}
		mapName := uniqueName(title)
		zUnit := strings.Trim(kv["ZUnits"], `"`)
		if zUnit == "" {
			zUnit = strings.Trim(kv["Units"], `"`)
		}
		zEq := kv["ZEq"]
		if zEq == "" {
			zEq = kv["Equation"]
		}
		conv := registerMath("CM_XDF_"+mapName, zEq, zUnit)

		var dims []int
		if section == "TABLE" {
			rows, cols := 1, 1
			if r, okR := xdfParseIntOrHex(kv["Rows"]); okR && r > 0 {
				rows = int(r)
			}
			if c, okC := xdfParseIntOrHex(kv["Cols"]); okC && c > 0 {
				cols = int(c)
			}
			if rows > 1 && cols > 1 {
				dims = []int{rows, cols}
			} else if rows > 1 || cols > 1 {
				n := rows
				if cols > n {
					n = cols
				}
				dims = []int{n}
			}
		}

		aCopy := addr
		ch := Characteristic{
			Nombre:      mapName,
			Descripcion: desc,
			Address:     &aCopy,
			Format:      vf,
			ByteOrder:   bo,
			Unit:        strings.TrimSpace(zUnit),
			Dims:        dims,
			Conversion:  conv,
			Deposit:     "XDF111_" + vf.Nombre(),
		}

		if section == "TABLE" {
			if xaRaw, okX := parseXDFHexUint(kv["XAddress"]); okX {
				xa := xdfApplyBaseOffset(xaRaw, baseOff)
				ch.AxisXAddr = &xa
				xb := 16
				if ds, okD := xdfParseIntOrHex(kv["XDataSize"]); okD && (ds == 1 || ds == 2 || ds == 4) {
					xb = int(ds * 8)
				} else if st, okS := xdfParseIntOrHex(kv["XAddrStep"]); okS && (st == 1 || st == 2 || st == 4) {
					xb = int(st * 8)
				}
				ch.AxisXFormat, ch.AxisXByteOrder = xdfFormatAndOrder(xb, flags)
			}
			ch.AxisXUnit = strings.Trim(kv["XUnits"], `"`)
			ch.AxisXConv = registerMath("CM_XDF_"+mapName+"_X", kv["XEq"], ch.AxisXUnit)

			if yaRaw, okY := parseXDFHexUint(kv["YAddress"]); okY {
				ya := xdfApplyBaseOffset(yaRaw, baseOff)
				ch.AxisYAddr = &ya
				yb := 16
				if ds, okD := xdfParseIntOrHex(kv["YDataSize"]); okD && (ds == 1 || ds == 2 || ds == 4) {
					yb = int(ds * 8)
				} else if st, okS := xdfParseIntOrHex(kv["YAddrStep"]); okS && (st == 1 || st == 2 || st == 4) {
					yb = int(st * 8)
				}
				ch.AxisYFormat, ch.AxisYByteOrder = xdfFormatAndOrder(yb, flags)
			}
			ch.AxisYUnit = strings.Trim(kv["YUnits"], `"`)
			ch.AxisYConv = registerMath("CM_XDF_"+mapName+"_Y", kv["YEq"], ch.AxisYUnit)
		}
		ecu.Caracteristicas = append(ecu.Caracteristicas, ch)
	}

	for _, ln := range lines {
		t := strings.TrimSpace(ln)
		switch t {
		case "%%HEADER%%":
			section = "HEADER"
			kv = map[string]string{}
			continue
		case "%%TABLE%%":
			section = "TABLE"
			kv = map[string]string{}
			continue
		case "%%CONSTANT%%":
			section = "CONSTANT"
			kv = map[string]string{}
			continue
		case "%%END%%":
			flushSection()
			section = ""
			kv = map[string]string{}
			continue
		}
		if section == "" || t == "" {
			continue
		}
		eqIdx := strings.IndexByte(t, '=')
		if eqIdx <= 0 {
			continue
		}
		leftFields := strings.Fields(t[:eqIdx])
		if len(leftFields) == 0 {
			continue
		}
		key := leftFields[len(leftFields)-1]
		val := strings.TrimSpace(t[eqIdx+1:])
		kv[key] = val
	}

	if len(ecu.Caracteristicas) == 0 {
		return nil, fmt.Errorf("el archivo XDF v1.11 '%s' no contiene tablas ni constantes con dirección válida", filepath.Base(ruta))
	}
	return ecu, nil
}

// LeerXDFBytes parses a TunerPro .xdf definition directly from in-memory bytes
// (supports both modern XML <XDFFORMAT> v1.50-1.70 and legacy text XDF v1.11).
func LeerXDFBytes(raw []byte, ruta string) (*Ecu, error) {
	trimmed := bytes.TrimSpace(raw)
	if bytes.HasPrefix(trimmed, []byte("XDF")) || bytes.Contains(trimmed[:minIntOLS(len(trimmed), 1024)], []byte("%%HEADER%%")) {
		return leerXDFLegacyV111(raw, ruta)
	}
	cleanXML := xdfSanitizeUTF8(raw)
	var doc xdfFile
	if err := xml.Unmarshal(cleanXML, &doc); err != nil {
		return nil, fmt.Errorf("error parseando XDF '%s': %w", filepath.Base(ruta), err)
	}
	nombre := strings.TrimSpace(doc.Header.Title)
	if nombre == "" {
		nombre = strings.TrimSuffix(filepath.Base(ruta), filepath.Ext(ruta))
	}
	var baseOff int64
	if doc.Header.BaseOffsetElem != nil {
		if v, ok := xdfParseIntOrHex(doc.Header.BaseOffsetElem.Offset); ok {
			if doc.Header.BaseOffsetElem.Subtract != 0 {
				baseOff = -v
			} else {
				baseOff = v
			}
		}
	} else if v, ok := xdfParseIntOrHex(doc.Header.BaseOffsetText); ok {
		baseOff = v
	}
	defFlags := xdfDefaultTypeFlags(doc.Header.Defaults)
	defBits := 8
	if doc.Header.Defaults != nil && doc.Header.Defaults.DataSizeBits > 0 {
		defBits = doc.Header.Defaults.DataSizeBits
	}
	resolveFlags := func(rawFlags string) uint64 {
		if strings.TrimSpace(rawFlags) == "" {
			return defFlags
		}
		return parseXDFFlags(rawFlags)
	}
	ecu := &Ecu{
		Nombre:        nombre,
		CompuMethods:  map[string]CompuMethod{},
		RecordLayouts: map[string]RecordLayout{},
	}
	seen := map[string]bool{}
	uniqueName := func(rawTitle string) string {
		base := cleanXDFIdent(rawTitle)
		nm := base
		for k := 2; seen[nm]; k++ {
			nm = fmt.Sprintf("%s_%d", base, k)
		}
		seen[nm] = true
		return nm
	}

	registerMath := func(cmName, eq, unit string) string {
		if f, off, ok := parseXDFMathLinear(eq); ok {
			ecu.CompuMethods[cmName] = CompuMethod{
				Nombre:         cmName,
				ConversionType: "LINEAR",
				Unit:           strings.TrimSpace(unit),
				CoeffsLinear:   [2]float64{f, off},
				TieneLinear:    true,
			}
			return cmName
		}
		if f, off, ok := parseXDFMathReciprocal(eq); ok {
			ecu.CompuMethods[cmName] = CompuMethod{
				Nombre:         cmName,
				ConversionType: "RECIPROCAL",
				Unit:           strings.TrimSpace(unit),
				CoeffsLinear:   [2]float64{f, off},
				TieneLinear:    true,
				Reciprocal:     true,
			}
			return cmName
		}
		return ""
	}

	parseAxisLabels := func(labels []xdfLabel, expected int) []float64 {
		if len(labels) == 0 {
			return nil
		}
		pts := make([]float64, 0, len(labels))
		for _, lb := range labels {
			v, err := strconv.ParseFloat(strings.TrimSpace(lb.Value), 64)
			if err != nil {
				return nil
			}
			pts = append(pts, v)
		}
		if expected > 0 && len(pts) > expected {
			pts = pts[:expected]
		}
		return pts
	}

	for _, tbl := range doc.Tables {
		rows, cols := 1, 1
		var xAxis, yAxis, zAxis *xdfAxis
		for i := range tbl.Axes {
			ax := &tbl.Axes[i]
			switch strings.ToLower(strings.TrimSpace(ax.ID)) {
			case "x":
				xAxis = ax
				if ax.IndexCount > 0 {
					cols = ax.IndexCount
				}
			case "y":
				yAxis = ax
				if ax.IndexCount > 0 {
					rows = ax.IndexCount
				}
			case "z":
				zAxis = ax
			}
		}
		if zAxis == nil {
			continue
		}
		if rows <= 1 && zAxis.Embedded.RowCount > 1 {
			rows = zAxis.Embedded.RowCount
		}
		if cols <= 1 && zAxis.Embedded.ColCount > 1 {
			cols = zAxis.Embedded.ColCount
		}
		addrRaw, ok := parseXDFHexUint(zAxis.Embedded.Address)
		if !ok {
			continue
		}
		addr := xdfApplyBaseOffset(addrRaw, baseOff)
		bits := zAxis.Embedded.Bits
		if bits <= 0 {
			bits = defBits
		}
		vf, bo := xdfFormatAndOrder(bits, resolveFlags(zAxis.Embedded.TypeFlags))
		aCopy := addr
		var dims []int
		if rows > 1 && cols > 1 {
			dims = []int{rows, cols}
		} else if rows > 1 || cols > 1 {
			n := rows
			if cols > n {
				n = cols
			}
			dims = []int{n}
		}
		mapName := uniqueName(tbl.Title)
		conv := registerMath("CM_XDF_"+mapName, zAxis.Math.Equation, zAxis.Units)
		ch := Characteristic{
			Nombre:      mapName,
			Descripcion: strings.TrimSpace(tbl.Description),
			Address:     &aCopy,
			Format:      vf,
			ByteOrder:   bo,
			Unit:        strings.TrimSpace(zAxis.Units),
			Dims:        dims,
			Conversion:  conv,
			Deposit:     "XDF_" + vf.Nombre(),
		}
		if xAxis != nil {
			ch.AxisXUnit = strings.TrimSpace(xAxis.Units)
			if xaRaw, ok := parseXDFHexUint(xAxis.Embedded.Address); ok {
				xCopy := xdfApplyBaseOffset(xaRaw, baseOff)
				ch.AxisXAddr = &xCopy
				xb := xAxis.Embedded.Bits
				if xb <= 0 {
					xb = 16
				}
				ch.AxisXFormat, ch.AxisXByteOrder = xdfFormatAndOrder(xb, resolveFlags(xAxis.Embedded.TypeFlags))
			}
			ch.AxisXConv = registerMath("CM_XDF_"+mapName+"_X", xAxis.Math.Equation, xAxis.Units)
			if pts := parseAxisLabels(xAxis.Labels, cols); len(pts) > 0 {
				ch.AxisX = pts
			}
		}
		if yAxis != nil {
			ch.AxisYUnit = strings.TrimSpace(yAxis.Units)
			if yaRaw, ok := parseXDFHexUint(yAxis.Embedded.Address); ok {
				yCopy := xdfApplyBaseOffset(yaRaw, baseOff)
				ch.AxisYAddr = &yCopy
				yb := yAxis.Embedded.Bits
				if yb <= 0 {
					yb = 16
				}
				ch.AxisYFormat, ch.AxisYByteOrder = xdfFormatAndOrder(yb, resolveFlags(yAxis.Embedded.TypeFlags))
			}
			ch.AxisYConv = registerMath("CM_XDF_"+mapName+"_Y", yAxis.Math.Equation, yAxis.Units)
			if pts := parseAxisLabels(yAxis.Labels, rows); len(pts) > 0 {
				ch.AxisY = pts
			}
		}
		ecu.Caracteristicas = append(ecu.Caracteristicas, ch)
	}

	for _, cst := range doc.Constants {
		addrRaw, ok := parseXDFHexUint(cst.Embedded.Address)
		if !ok {
			continue
		}
		addr := xdfApplyBaseOffset(addrRaw, baseOff)
		bits := cst.Embedded.Bits
		if bits <= 0 {
			bits = defBits
		}
		vf, bo := xdfFormatAndOrder(bits, resolveFlags(cst.Embedded.TypeFlags))
		aCopy := addr
		cstName := uniqueName(cst.Title)
		conv := registerMath("CM_XDF_"+cstName, cst.Math.Equation, cst.Units)
		ecu.Caracteristicas = append(ecu.Caracteristicas, Characteristic{
			Nombre:      cstName,
			Descripcion: strings.TrimSpace(cst.Description),
			Address:     &aCopy,
			Format:      vf,
			ByteOrder:   bo,
			Unit:        strings.TrimSpace(cst.Units),
			Conversion:  conv,
			Deposit:     "XDF_" + vf.Nombre(),
		})
	}

	if len(ecu.Caracteristicas) == 0 {
		return nil, fmt.Errorf("el archivo XDF '%s' no contiene tablas ni constantes con dirección válida", filepath.Base(ruta))
	}
	return ecu, nil
}

// ExportarXDF guarda las características/mapas del proyecto actual en formato
// TunerPro XDF estándar (reutilizable como Map Pack propio en Binols o TunerPro).
func ExportarXDF(ruta string, ecu *Ecu) error {
	if ecu == nil || len(ecu.Caracteristicas) == 0 {
		return fmt.Errorf("no hay mapas definidos para exportar a XDF")
	}
	var sb strings.Builder
	sb.WriteString("<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n")
	sb.WriteString("<XDFFORMAT version=\"1.60\">\n")
	sb.WriteString("  <XDFHEADER>\n")
	fmt.Fprintf(&sb, "    <deftitle>%s</deftitle>\n", xmlEscapeXDF(ecu.Nombre))
	sb.WriteString("    <description>Exported by Binols 7.2.2</description>\n")
	sb.WriteString("  </XDFHEADER>\n")

	for i, c := range ecu.Caracteristicas {
		if c.Address == nil {
			continue
		}
		bits := c.Format.Tamano() * 8
		typeFlags := xdfTypeFlags(c.Format, c.ByteOrder)
		eq := formatXDFEquation(ecu, c.Conversion)

		rows, cols := 1, 1
		if len(c.Dims) >= 2 && c.Dims[0] > 0 && c.Dims[1] > 0 {
			rows, cols = c.Dims[0], c.Dims[1]
		} else if len(c.Dims) == 1 && c.Dims[0] > 0 {
			cols = c.Dims[0]
		}
		writeAxis := func(id string, count int, addr *uint64, pts []float64, unit, conv string, axFmt ValueFormat, axBO string) {
			hasExtra := addr != nil || len(pts) > 0 || unit != "" || formatXDFEquation(ecu, conv) != "X"
			if !hasExtra {
				fmt.Fprintf(&sb, "    <XDFAXIS id=\"%s\"><indexcount>%d</indexcount></XDFAXIS>\n", id, count)
				return
			}
			fmt.Fprintf(&sb, "    <XDFAXIS id=\"%s\">\n", id)
			if addr != nil {
				af := axFmt
				if af == FormatOtro || af == FormatAscii {
					af = FormatUWord
				}
				abo := axBO
				if abo == "" {
					abo = c.ByteOrder
				}
				fmt.Fprintf(&sb, "      <EMBEDDEDDATA mmedtypeflags=\"0x%02X\" mmedaddress=\"0x%X\" mmedelementsizebits=\"%d\" mmedcolcount=\"%d\" />\n",
					xdfTypeFlags(af, abo), *addr, af.Tamano()*8, count)
			}
			fmt.Fprintf(&sb, "      <indexcount>%d</indexcount>\n", count)
			if unit != "" {
				fmt.Fprintf(&sb, "      <units>%s</units>\n", xmlEscapeXDF(unit))
			}
			if axEq := formatXDFEquation(ecu, conv); axEq != "X" {
				fmt.Fprintf(&sb, "      <MATH equation=\"%s\"><VAR id=\"X\" /></MATH>\n", xmlEscapeXDF(axEq))
			}
			for li, pv := range pts {
				fmt.Fprintf(&sb, "      <LABEL index=\"%d\" value=\"%g\" />\n", li, pv)
			}
			fmt.Fprintf(&sb, "    </XDFAXIS>\n")
		}
		fmt.Fprintf(&sb, "  <XDFTABLE uniqueid=\"0x%X\">\n", i+1)
		fmt.Fprintf(&sb, "    <title>%s</title>\n", xmlEscapeXDF(c.Nombre))
		writeAxis("x", cols, c.AxisXAddr, c.AxisX, c.AxisXUnit, c.AxisXConv, c.AxisXFormat, c.AxisXByteOrder)
		writeAxis("y", rows, c.AxisYAddr, c.AxisY, c.AxisYUnit, c.AxisYConv, c.AxisYFormat, c.AxisYByteOrder)
		fmt.Fprintf(&sb, "    <XDFAXIS id=\"z\">\n")
		fmt.Fprintf(&sb, "      <EMBEDDEDDATA mmedtypeflags=\"0x%02X\" mmedaddress=\"0x%X\" mmedelementsizebits=\"%d\" mmedrowcount=\"%d\" mmedcolcount=\"%d\" />\n",
			typeFlags, *c.Address, bits, rows, cols)
		if c.Unit != "" {
			fmt.Fprintf(&sb, "      <units>%s</units>\n", xmlEscapeXDF(c.Unit))
		}
		fmt.Fprintf(&sb, "      <MATH equation=\"%s\"><VAR id=\"X\" /></MATH>\n", xmlEscapeXDF(eq))
		fmt.Fprintf(&sb, "    </XDFAXIS>\n")
		fmt.Fprintf(&sb, "  </XDFTABLE>\n")
	}
	sb.WriteString("</XDFFORMAT>\n")

	tmp := ruta + ".binols.tmp"
	if err := os.WriteFile(tmp, []byte(sb.String()), 0644); err != nil {
		return err
	}
	if err := os.Rename(tmp, ruta); err != nil {
		_ = os.Remove(ruta)
		if err2 := os.Rename(tmp, ruta); err2 != nil {
			_ = os.Remove(tmp)
			return err2
		}
	}
	return nil
}

func xmlEscapeXDF(s string) string {
	var b strings.Builder
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}
