package binols

import (
	"math"
	"sort"
	"strconv"
	"strings"
)

// RecordLayout representa un bloque /begin RECORD_LAYOUT de ASAP2.
type RecordLayout struct {
	Nombre        string
	FncDatatype   ValueFormat
	FncPos        int
	FncIndexMode  string // ROW_DIR | COLUMN_DIR | ...
	AxisXDatatype ValueFormat
	AxisYDatatype ValueFormat
}

// CompuMethod representa un bloque /begin COMPU_METHOD de ASAP2.
type CompuMethod struct {
	Nombre         string
	Descripcion    string
	ConversionType string // RAT_FUNC | LINEAR | IDENTICAL | TAB_VERB | FORM | RECIPROCAL | ...
	Format         string
	Unit           string
	Coeffs         [6]float64
	TieneCoeffs    bool
	CoeffsLinear   [2]float64
	TieneLinear    bool
	Reciprocal     bool // si true: PHYS = CoeffsLinear[0]/INT + CoeffsLinear[1]
}

// EsReciproco indica si el COMPU_METHOD aplica conversión recíproca PHYS = fac/INT + off
// (ya sea mediante Reciprocal=true o un RAT_FUNC estándar con a=0, b=0, d=0, e!=0).
func (cm *CompuMethod) EsReciproco() (factor, offset float64, ok bool) {
	if cm == nil {
		return 1.0, 0.0, false
	}
	if cm.Reciprocal && cm.TieneLinear {
		return cm.CoeffsLinear[0], cm.CoeffsLinear[1], true
	}
	if strings.EqualFold(cm.ConversionType, "RAT_FUNC") && cm.TieneCoeffs {
		a, b, c, d, e, f := cm.Coeffs[0], cm.Coeffs[1], cm.Coeffs[2], cm.Coeffs[3], cm.Coeffs[4], cm.Coeffs[5]
		if a == 0 && b == 0 && d == 0 && math.Abs(e) > 1e-15 {
			return c / e, -f / e, true
		}
	}
	return 1.0, 0.0, false
}

// AValorFisico convierte un valor crudo (INT) a valor fisico (PHYS) segun el COMPU_METHOD.
func (cm *CompuMethod) AValorFisico(raw float64) float64 {
	if cm == nil {
		return raw
	}
	if fac, off, isRecip := cm.EsReciproco(); isRecip {
		if math.Abs(raw) < 1e-12 {
			return off
		}
		return fac/raw + off
	}
	switch strings.ToUpper(cm.ConversionType) {
	case "LINEAR":
		if cm.TieneLinear {
			return cm.CoeffsLinear[0]*raw + cm.CoeffsLinear[1]
		}
	case "RAT_FUNC":
		if cm.TieneCoeffs {
			a, b, c, d, e, f := cm.Coeffs[0], cm.Coeffs[1], cm.Coeffs[2], cm.Coeffs[3], cm.Coeffs[4], cm.Coeffs[5]
			// En ASAP2: INT = (a*PHYS^2 + b*PHYS + c) / (d*PHYS^2 + e*PHYS + f)
			// Caso lineal estandar (a == 0 && d == 0): PHYS = (f*INT - c) / (b - e*INT)
			if a == 0 && d == 0 {
				den := b - e*raw
				if math.Abs(den) > 1e-15 {
					return (f*raw - c) / den
				}
			}
		}
	}
	return raw
}

// AValorCrudo convierte un valor fisico (PHYS) de vuelta a crudo (INT) segun el COMPU_METHOD.
func (cm *CompuMethod) AValorCrudo(phys float64) float64 {
	if cm == nil {
		return phys
	}
	if fac, off, isRecip := cm.EsReciproco(); isRecip {
		den := phys - off
		if math.Abs(den) < 1e-12 {
			return 0
		}
		return fac / den
	}
	switch strings.ToUpper(cm.ConversionType) {
	case "LINEAR":
		if cm.TieneLinear && math.Abs(cm.CoeffsLinear[0]) > 1e-15 {
			return (phys - cm.CoeffsLinear[1]) / cm.CoeffsLinear[0]
		}
	case "RAT_FUNC":
		if cm.TieneCoeffs {
			a, b, c, d, e, f := cm.Coeffs[0], cm.Coeffs[1], cm.Coeffs[2], cm.Coeffs[3], cm.Coeffs[4], cm.Coeffs[5]
			// En ASAP2: INT = (a*PHYS^2 + b*PHYS + c) / (d*PHYS^2 + e*PHYS + f)
			num := a*phys*phys + b*phys + c
			den := d*phys*phys + e*phys + f
			if math.Abs(den) > 1e-15 {
				return num / den
			}
		}
	}
	return phys
}

// FactorOffsetLineal extrae (factor, offset) equivalentes a PHYS = factor*INT + offset
// para COMPU_METHOD LINEAR, RAT_FUNC lineal (a=d=e=0), RECIPROCAL o IDENTICAL.
func (cm *CompuMethod) FactorOffsetLineal() (factor, offset float64, ok bool) {
	if cm == nil {
		return 1.0, 0.0, false
	}
	if fac, off, isRecip := cm.EsReciproco(); isRecip {
		return fac, off, true
	}
	switch strings.ToUpper(cm.ConversionType) {
	case "IDENTICAL":
		return 1.0, 0.0, true
	case "LINEAR":
		if cm.TieneLinear {
			return cm.CoeffsLinear[0], cm.CoeffsLinear[1], true
		}
	case "RAT_FUNC":
		if cm.TieneCoeffs {
			a, b, c, d, e, f := cm.Coeffs[0], cm.Coeffs[1], cm.Coeffs[2], cm.Coeffs[3], cm.Coeffs[4], cm.Coeffs[5]
			if a == 0 && d == 0 && e == 0 && math.Abs(b) > 1e-15 {
				return f / b, -c / b, true
			}
		}
	}
	return 1.0, 0.0, false
}

// Decimales devuelve la cantidad recomendada de decimales para mostrar/editar
// valores fisicos segun FORMAT de ASAP2 (p. ej. "%6.0" -> 0, "%5.3" -> 3)
// o, si no esta especificado, segun la resolucion del factor lineal.
func (cm *CompuMethod) Decimales() int {
	if cm == nil {
		return 0
	}
	f := strings.TrimSpace(strings.Trim(cm.Format, "\""))
	if dot := strings.LastIndexByte(f, '.'); dot >= 0 && dot+1 < len(f) {
		end := dot + 1
		for end < len(f) && f[end] >= '0' && f[end] <= '9' {
			end++
		}
		if end > dot+1 {
			if d, err := strconv.Atoi(f[dot+1 : end]); err == nil {
				if d < 0 {
					return 0
				}
				if d > 6 {
					return 6
				}
				return d
			}
		}
	}
	if fac, off, ok := cm.FactorOffsetLineal(); ok {
		af := math.Abs(fac)
		if af >= 1.0 && math.Abs(fac-math.Round(fac)) < 1e-9 && math.Abs(off-math.Round(off)) < 1e-9 {
			return 0
		}
		if af >= 0.1 {
			return 1
		}
		if af >= 0.01 {
			return 2
		}
		if af > 0 {
			return 3
		}
	}
	return 2
}

// FormatearFisico formatea un valor fisico con los decimales exactos del COMPU_METHOD.
func (cm *CompuMethod) FormatearFisico(phys float64) string {
	dec := cm.Decimales()
	return strconv.FormatFloat(phys, 'f', dec, 64)
}

// tokenizarLineaASAP2 separa tokens respetando cadenas entre comillas y comentarios /* */ o //.
func tokenizarLineaASAP2(linea string, enComentario *bool) []string {
	var toks []string
	i := 0
	n := len(linea)
	for i < n {
		if *enComentario {
			if idx := strings.Index(linea[i:], "*/"); idx >= 0 {
				i += idx + 2
				*enComentario = false
				continue
			}
			break
		}
		c := linea[i]
		if c == ' ' || c == '\t' || c == '\r' || c == '\n' {
			i++
			continue
		}
		if c == '/' && i+1 < n && linea[i+1] == '*' {
			*enComentario = true
			i += 2
			continue
		}
		if c == '/' && i+1 < n && linea[i+1] == '/' {
			break
		}
		if c == '"' {
			start := i
			i++
			for i < n {
				if linea[i] == '\\' && i+1 < n {
					i += 2
					continue
				}
				if linea[i] == '"' {
					if i+1 < n && linea[i+1] == '"' {
						i += 2
						continue
					}
					i++
					break
				}
				i++
			}
			toks = append(toks, linea[start:i])
			continue
		}
		start := i
		for i < n {
			ch := linea[i]
			if ch == ' ' || ch == '\t' || ch == '\r' || ch == '\n' {
				break
			}
			if ch == '/' && i+1 < n && (linea[i+1] == '*' || linea[i+1] == '/') {
				break
			}
			i++
		}
		toks = append(toks, linea[start:i])
	}
	return toks
}

func quitarComillasASAP2(s string) string {
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		return s[1 : len(s)-1]
	}
	return s
}

func isASAP2CharKind(s string) bool {
	switch strings.ToUpper(s) {
	case "VALUE", "CURVE", "MAP", "CUBOID", "CUBE_4", "CUBE_5", "VAL_BLK", "ASCII":
		return true
	}
	return false
}

// AxisDescrASAP2 describe un eje X/Y declarado dentro de /begin CHARACTERISTIC.
type AxisDescrASAP2 struct {
	Attribute     string
	InputQuantity string
	Conversion    string
	MaxAxisPts    int
	AxisPtsRef    string
	FixPoints     []float64
}

// extraerAxisDescrASAP2 extrae los metadatos completos de cada /begin AXIS_DESCR dentro de CHARACTERISTIC:
// InputQuantity, Conversion, MaxAxisPts, AXIS_PTS_REF y FIX_AXIS_PAR/DIST si aplica.
func extraerAxisDescrASAP2(a2l *A2l, b *Block) []AxisDescrASAP2 {
	lines := a2l.Lines()
	endLine := b.End
	if endLine >= len(lines) {
		endLine = len(lines) - 1
	}
	var out []AxisDescrASAP2
	enCom := false
	for li := b.KeyLine + 1; li <= endLine; li++ {
		t := strings.TrimSpace(lines[li])
		rest, ok := QuitarMarca(t, "/begin")
		if !ok || !strings.EqualFold(claveDe(rest), "AXIS_DESCR") {
			continue
		}
		var toks []string
		first := tokenizarLineaASAP2(lines[li], &enCom)
		if len(first) > 2 {
			toks = append(toks, first[2:]...)
		}
		var refName string
		var fixPts []float64
		for lj := li + 1; lj <= endLine; lj++ {
			lt := strings.TrimSpace(lines[lj])
			if lt == "" {
				continue
			}
			low := strings.ToLower(lt)
			if strings.HasPrefix(low, "/end") {
				li = lj
				break
			}
			if strings.HasPrefix(low, "/begin") {
				btoks := tokenizarLineaASAP2(lines[lj], &enCom)
				if len(btoks) >= 2 && strings.EqualFold(btoks[1], "FIX_AXIS_PAR_LIST") {
					// Bloque estándar ASAM ASAP2: /begin FIX_AXIS_PAR_LIST ... /end FIX_AXIS_PAR_LIST
					for _, tok := range btoks[2:] {
						if fv, err := strconv.ParseFloat(tok, 64); err == nil {
							fixPts = append(fixPts, fv)
						}
					}
					for lk := lj + 1; lk <= endLine; lk++ {
						lkt := strings.TrimSpace(lines[lk])
						if lkt == "" {
							continue
						}
						if strings.HasPrefix(strings.ToLower(lkt), "/end") {
							lj = lk
							break
						}
						for _, tok := range tokenizarLineaASAP2(lines[lk], &enCom) {
							if fv, err := strconv.ParseFloat(tok, 64); err == nil {
								fixPts = append(fixPts, fv)
							}
						}
						lj = lk
					}
					continue
				}
				break
			}
			ltoks := tokenizarLineaASAP2(lines[lj], &enCom)
			if len(ltoks) == 0 {
				continue
			}
			kw := strings.ToUpper(ltoks[0])
			switch kw {
			case "AXIS_PTS_REF":
				if len(ltoks) >= 2 {
					refName = quitarComillasASAP2(ltoks[1])
				}
			case "FIX_AXIS_PAR_LIST":
				// Formato en línea: FIX_AXIS_PAR_LIST 50 60 70 80 90 100
				for _, tok := range ltoks[1:] {
					if fv, err := strconv.ParseFloat(tok, 64); err == nil {
						fixPts = append(fixPts, fv)
					}
				}
			case "FIX_AXIS_PAR_DIST":
				if len(ltoks) >= 4 {
					offV, err1 := strconv.ParseFloat(ltoks[1], 64)
					distV, err2 := strconv.ParseFloat(ltoks[2], 64)
					cntV, err3 := strconv.Atoi(ltoks[3])
					if err1 == nil && err2 == nil && err3 == nil && cntV > 0 && cntV <= 64 {
						fixPts = make([]float64, cntV)
						for k := 0; k < cntV; k++ {
							fixPts[k] = offV + float64(k)*distV
						}
					}
				}
			case "FIX_AXIS_PAR":
				if len(ltoks) >= 4 {
					offV, err1 := strconv.ParseFloat(ltoks[1], 64)
					shiftV, err2 := strconv.Atoi(ltoks[2])
					cntV, err3 := strconv.Atoi(ltoks[3])
					if err1 == nil && err2 == nil && err3 == nil && cntV > 0 && cntV <= 64 && shiftV >= 0 && shiftV < 30 {
						stepV := float64(int(1) << shiftV)
						fixPts = make([]float64, cntV)
						for k := 0; k < cntV; k++ {
							fixPts[k] = offV + float64(k)*stepV
						}
					}
				}
			default:
				if len(toks) < 6 && !keywordsAtributoASAP2[kw] {
					toks = append(toks, ltoks...)
				}
			}
		}
		var ad AxisDescrASAP2
		if len(toks) >= 1 {
			ad.Attribute = quitarComillasASAP2(toks[0])
		}
		if len(toks) >= 2 {
			ad.InputQuantity = quitarComillasASAP2(toks[1])
		}
		if len(toks) >= 3 {
			ad.Conversion = quitarComillasASAP2(toks[2])
		}
		if len(toks) >= 4 {
			if n, err := strconv.Atoi(toks[3]); err == nil && n > 0 {
				ad.MaxAxisPts = n
			}
		}
		ad.AxisPtsRef = refName
		ad.FixPoints = fixPts
		if ad.MaxAxisPts > 0 || ad.AxisPtsRef != "" || ad.InputQuantity != "" {
			out = append(out, ad)
		}
	}
	return out
}

// extraerDimsAxisDescrASAP2 extrae MaxAxisPts de los sub-bloques /begin AXIS_DESCR dentro de CHARACTERISTIC.
// Sintaxis ASAP2: /begin AXIS_DESCR Attribute InputQuantity Conversion MaxAxisPts LowerLimit UpperLimit ...
func extraerDimsAxisDescrASAP2(a2l *A2l, b *Block) []int {
	ads := extraerAxisDescrASAP2(a2l, b)
	var dims []int
	for _, ad := range ads {
		if ad.MaxAxisPts > 0 {
			dims = append(dims, ad.MaxAxisPts)
		}
	}
	return dims
}

var keywordsAtributoASAP2 = map[string]bool{
	"DISPLAY_IDENTIFIER": true, "FORMAT": true, "BYTE_ORDER": true, "MATRIX_DIM": true,
	"NUMBER": true, "EXTENDED_LIMITS": true, "BIT_MASK": true, "PHYS_UNIT": true,
	"READ_ONLY": true, "DEPOSIT": true, "ECU_ADDRESS_EXTENSION": true, "REF_MEMORY_SEGMENT": true,
	"SYMBOL_LINK": true, "ANNOTATION": true, "FUNCTION_LIST": true, "IF_DATA": true,
	"GUARD_RAILS": true, "COMPARISON_QUANTITY": true, "CALIBRATION_ACCESS": true,
	"DEPENDENT_CHARACTERISTIC": true, "VIRTUAL_CHARACTERISTIC": true, "STEP_SIZE": true,
	"DISCRETE": true, "MAX_REFRESH": true, "COEFFS": true, "COEFFS_LINEAR": true,
	"COMPU_TAB_REF": true, "REF_UNIT": true, "STATUS_STRING_REF": true,
	"ADDRESS": true, "TYPE": true, "UNIT": true, "CONVERSION": true,
	"PRG_TYPE": true, "MEMORY_TYPE": true, "SIZE": true, "ECU_ADDRESS": true,
}

// tokensCabeceraBloque extrae los tokens posicionales de cabecera de un bloque /begin KW ... /end KW,
// deteniendose al llegar al primer sub-bloque /begin o keyword de atributo opcional.
func tokensCabeceraBloque(a2l *A2l, b *Block) []string {
	lines := a2l.Lines()
	if b.KeyLine < 0 || b.KeyLine >= len(lines) {
		return nil
	}
	var out []string
	enCom := false
	// Primera linea: /begin KEYWORD [Name ...]
	firstToks := tokenizarLineaASAP2(lines[b.KeyLine], &enCom)
	// Saltar "/begin" y KEYWORD
	startIdx := 0
	if len(firstToks) >= 2 && strings.EqualFold(firstToks[0], "/begin") {
		startIdx = 2
	} else if len(firstToks) >= 1 && strings.EqualFold(firstToks[0], b.Keyword) {
		startIdx = 1
	}
	for _, t := range firstToks[startIdx:] {
		out = append(out, t)
	}
	endLine := b.End
	if endLine >= len(lines) {
		endLine = len(lines) - 1
	}
	for li := b.KeyLine + 1; li <= endLine; li++ {
		t := strings.TrimSpace(lines[li])
		if t == "" {
			continue
		}
		if strings.HasPrefix(strings.ToLower(t), "/end") || strings.EqualFold(t, "end_block") {
			break
		}
		if strings.HasPrefix(strings.ToLower(t), "/begin") || strings.EqualFold(t, "begin_block") {
			break
		}
		toks := tokenizarLineaASAP2(lines[li], &enCom)
		if len(toks) == 0 {
			continue
		}
		if keywordsAtributoASAP2[strings.ToUpper(toks[0])] {
			break
		}
		out = append(out, toks...)
	}
	return out
}

func parseRecordLayoutsASAP2(a2l *A2l) map[string]RecordLayout {
	out := make(map[string]RecordLayout)
	lines := a2l.Lines()
	for _, b := range a2l.BlocksKeyword("RECORD_LAYOUT") {
		blk := b
		nombre, _ := a2l.NombreDeBloque(&blk)
		if nombre == "" {
			hdr := tokensCabeceraBloque(a2l, &blk)
			if len(hdr) > 0 {
				nombre = quitarComillasASAP2(hdr[0])
			}
		}
		if nombre == "" {
			continue
		}
		rl := RecordLayout{
			Nombre:        nombre,
			FncDatatype:   FormatOtro,
			AxisXDatatype: FormatOtro,
			AxisYDatatype: FormatOtro,
		}
		endLine := blk.End
		if endLine >= len(lines) {
			endLine = len(lines) - 1
		}
		enCom := false
		for li := blk.KeyLine + 1; li <= endLine; li++ {
			toks := tokenizarLineaASAP2(lines[li], &enCom)
			if len(toks) < 3 {
				continue
			}
			kw := strings.ToUpper(toks[0])
			switch kw {
			case "FNC_VALUES":
				if pos, err := strconv.Atoi(toks[1]); err == nil {
					rl.FncPos = pos
				}
				rl.FncDatatype = ParseValueFormat(toks[2])
				if len(toks) >= 4 {
					rl.FncIndexMode = strings.ToUpper(toks[3])
				}
			case "AXIS_PTS_X":
				rl.AxisXDatatype = ParseValueFormat(toks[2])
			case "AXIS_PTS_Y":
				rl.AxisYDatatype = ParseValueFormat(toks[2])
			}
		}
		out[nombre] = rl
	}
	return out
}

func parseCompuMethodsASAP2(a2l *A2l) map[string]CompuMethod {
	out := make(map[string]CompuMethod)
	lines := a2l.Lines()
	for _, b := range a2l.BlocksKeyword("COMPU_METHOD") {
		blk := b
		hdr := tokensCabeceraBloque(a2l, &blk)
		if len(hdr) == 0 {
			continue
		}
		cm := CompuMethod{Nombre: quitarComillasASAP2(hdr[0])}
		if len(hdr) > 1 {
			cm.Descripcion = quitarComillasASAP2(hdr[1])
		}
		if len(hdr) > 2 {
			cm.ConversionType = quitarComillasASAP2(hdr[2])
		}
		if len(hdr) > 3 {
			cm.Format = quitarComillasASAP2(hdr[3])
		}
		if len(hdr) > 4 {
			cm.Unit = quitarComillasASAP2(hdr[4])
		}
		endLine := blk.End
		if endLine >= len(lines) {
			endLine = len(lines) - 1
		}
		enCom := false
		for li := blk.KeyLine + 1; li <= endLine; li++ {
			toks := tokenizarLineaASAP2(lines[li], &enCom)
			if len(toks) == 0 {
				continue
			}
			kw := strings.ToUpper(toks[0])
			if kw == "COEFFS" && len(toks) >= 7 {
				ok := true
				for k := 0; k < 6; k++ {
					v, err := strconv.ParseFloat(toks[1+k], 64)
					if err != nil {
						ok = false
						break
					}
					cm.Coeffs[k] = v
				}
				cm.TieneCoeffs = ok
			} else if kw == "COEFFS_LINEAR" && len(toks) >= 3 {
				v0, e0 := strconv.ParseFloat(toks[1], 64)
				v1, e1 := strconv.ParseFloat(toks[2], 64)
				if e0 == nil && e1 == nil {
					cm.CoeffsLinear = [2]float64{v0, v1}
					cm.TieneLinear = true
				}
			}
		}
		out[cm.Nombre] = cm
	}
	return out
}

// ResolverDireccion traduce una direccion de ECU al desplazamiento valido dentro de img.
// Si dir ya existe directamente en img (demo_ecu, Intel HEX, S-record), devuelve (dir, true).
// Si img es un binario plano (base 0) y dir pertenece a un MEMORY_SEGMENT FLASH, calcula el offset real.
func (e *Ecu) ResolverDireccion(img *MemoryImage, dir uint64) (uint64, bool) {
	if img == nil {
		return 0, false
	}
	if _, ok := img.Byte(dir); ok {
		return dir, true
	}
	if e == nil || len(e.Segmentos) == 0 {
		return 0, false
	}
	total := uint64(img.TotalBytes())
	if total == 0 {
		return 0, false
	}

	// Buscar el segmento que contiene dir
	var target *MemorySegment
	for i := range e.Segmentos {
		s := &e.Segmentos[i]
		if s.Address == nil || s.Size == nil || *s.Size == 0 {
			continue
		}
		start := *s.Address
		end := start + *s.Size
		if dir >= start && dir < end {
			target = s
			break
		}
	}
	if target == nil {
		return 0, false
	}

	// 1) Si el segmento declara Offset[0] >= 0 en ASAP2, probar ese desplazamiento
	if target.TieneOffsets && target.Offsets[0] >= 0 {
		off := uint64(target.Offsets[0]) + (dir - *target.Address)
		if _, ok := img.Byte(off); ok {
			return off, true
		}
	}

	// 2) Agrupar segmentos del mismo tipo de memoria (p.ej. FLASH) que forman una ventana <= total bytes
	type segSpan struct {
		start, end uint64
		prg        string
	}
	var mismos []segSpan
	for i := range e.Segmentos {
		s := &e.Segmentos[i]
		if s.Address == nil || s.Size == nil || *s.Size == 0 {
			continue
		}
		if target.MemoryType != "" && !strings.EqualFold(s.MemoryType, target.MemoryType) {
			continue
		}
		mismos = append(mismos, segSpan{start: *s.Address, end: *s.Address + *s.Size, prg: strings.ToUpper(s.PrgType)})
	}
	sort.Slice(mismos, func(i, j int) bool { return mismos[i].start < mismos[j].start })

	tStart := *target.Address
	tEnd := tStart + *target.Size

	// Buscar el inicio de cluster mas bajo cuya ventana hasta maxEnd (incluyendo target) quepa exactamente en total
	// Primero priorizar coincidencia exacta (maxEnd - base == total), luego la ventana mas ajustada <= total.
	var exactBase uint64
	hasExact := false
	var bestBase uint64
	hasBest := false

	for i, s := range mismos {
		if s.start > tStart {
			break
		}
		if tEnd-s.start > total {
			continue
		}
		// Calcular el fin maximo de segmentos dentro de [s.start, s.start+total]
		maxEnd := tEnd
		for j := i; j < len(mismos); j++ {
			if mismos[j].end > s.start+total {
				break
			}
			if mismos[j].end > maxEnd {
				maxEnd = mismos[j].end
			}
		}
		if maxEnd-s.start == total {
			exactBase = s.start
			hasExact = true
			break
		}
		if !hasBest || s.start < bestBase {
			bestBase = s.start
			hasBest = true
		}
	}

	if hasExact {
		off := dir - exactBase
		if _, ok := img.Byte(off); ok {
			return off, true
		}
	}
	if hasBest {
		off := dir - bestBase
		if _, ok := img.Byte(off); ok {
			return off, true
		}
	}

	// 3) Fallback: desplazamiento relativo al inicio del propio segmento
	if *target.Size <= total {
		off := dir - *target.Address
		if _, ok := img.Byte(off); ok {
			return off, true
		}
	}
	return 0, false
}

// BinolsOrderToASAP2 convierte la convención interna de Binols/winos
// ("MSB_FIRST"=LoHi/Little-Endian, "MSB_LAST"=HiLo/Big-Endian)
// al estándar ASAM ASAP2 / WinOLS 5 ("MSB_LAST"=LoHi/Intel, "MSB_FIRST"=HiLo/Motorola).
func BinolsOrderToASAP2(bo string) string {
	if strings.EqualFold(strings.TrimSpace(bo), "MSB_LAST") {
		return "MSB_FIRST"
	}
	return "MSB_LAST"
}

// ASAP2OrderToBinols convierte el estándar ASAM ASAP2 / WinOLS 5
// ("MSB_LAST"=LoHi/Intel, "MSB_FIRST"=HiLo/Motorola)
// a la convención interna de Binols/winos ("MSB_FIRST"=LoHi, "MSB_LAST"=HiLo).
func ASAP2OrderToBinols(bo string) string {
	switch strings.ToUpper(strings.TrimSpace(bo)) {
	case "MSB_LAST":
		return "MSB_FIRST"
	case "MSB_FIRST":
		return "MSB_LAST"
	default:
		return "MSB_FIRST"
	}
}

// A2lUsaOrdenEstandarASAP2 determina si un A2L fue generado siguiendo la especificación
// estándar ASAM MCD-2 MC (MSB_LAST=Little-Endian/Intel, MSB_FIRST=Big-Endian/Motorola),
// como WinOLS 5, ETAS INCA, Vector CANape, Bosch DAMOS o el exportador de Binols 7.2.2,
// frente a archivos heredados de la convención winos.
func A2lUsaOrdenEstandarASAP2(a2l *A2l) bool {
	if a2l == nil {
		return false
	}
	lines := a2l.Lines()
	maxScan := len(lines)
	if maxScan > 40 {
		maxScan = 40
	}
	for i := 0; i < maxScan; i++ {
		low := strings.ToLower(lines[i])
		if strings.Contains(low, "asap2_byte_order: standard") ||
			strings.Contains(low, "exported by binols") ||
			strings.Contains(low, "winols") ||
			strings.Contains(low, "asap2 tool-set") ||
			strings.Contains(low, "etas") ||
			strings.Contains(low, "vector informatik") ||
			strings.Contains(low, "canape") ||
			strings.Contains(low, "inca") {
			return true
		}
	}
	for _, b := range a2l.BlocksKeyword("MOD_COMMON") {
		blk := b
		for _, kw := range []string{"CPU_TYPE", "DATA_SIZE", "S_REC_LAYOUT", "ALIGNMENT_BYTE", "ALIGNMENT_WORD", "ALIGNMENT_LONG", "ALIGNMENT_FLOAT32_IEEE"} {
			if _, ok := a2l.ValorEnBloque(&blk, kw); ok {
				return true
			}
		}
	}
	return false
}

// AutoAjustarByteOrderConBinario verifica matemáticamente contra el binario real si
// los mapas y ejes multi-byte (16/32-bit) de un Ecu importado desde A2L externo tienen
// el BYTE_ORDER invertido (p. ej. A2L estándar ASAP2 sin cabecera de herramienta).
// Solo invierte cuando la evidencia contra límites [Lower, Upper] y monotonicidad de ejes
// es concluyente, evitando falsos positivos. Devuelve el número de características ajustadas.
func AutoAjustarByteOrderConBinario(ecu *Ecu, img *MemoryImage) int {
	if ecu == nil || img == nil || len(ecu.Caracteristicas) == 0 {
		return 0
	}
	evalOrder := func(invert bool) (score, total int) {
		pickBO := func(bo string) string {
			if bo == "" {
				bo = "MSB_LAST"
			}
			if invert {
				return ASAP2OrderToBinols(bo)
			}
			return bo
		}
		evalAxis := func(addr *uint64, axFmt ValueFormat, axBO, axConv string, n int) {
			if addr == nil || n < 4 || axFmt.Tamano() < 2 {
				return
			}
			off, ok := ecu.ResolverDireccion(img, *addr)
			if !ok {
				return
			}
			bo := pickBO(axBO)
			sz := axFmt.Tamano()
			cm, hasCM := ecu.CompuMethods[axConv]
			vals := make([]float64, 0, n)
			for i := 0; i < n && i < 32; i++ {
				v, err := LeerValor(img, off+uint64(i*sz), axFmt, bo, sz)
				if err != nil {
					return
				}
				fv := float64(v.Entero)
				if v.Kind == ValorReal {
					fv = v.Real
				}
				if hasCM {
					fv = cm.AValorFisico(fv)
				}
				vals = append(vals, fv)
			}
			if len(vals) < 4 {
				return
			}
			total += 2
			inc, dec := 0, 0
			for i := 1; i < len(vals); i++ {
				if vals[i] >= vals[i-1] {
					inc++
				}
				if vals[i] <= vals[i-1] {
					dec++
				}
			}
			if (inc == len(vals)-1 || dec == len(vals)-1) && vals[0] != vals[len(vals)-1] {
				score += 2
			}
		}

		for i := range ecu.Caracteristicas {
			c := &ecu.Caracteristicas[i]
			if c.Address == nil {
				continue
			}
			if c.Format.Tamano() >= 2 && c.Lower != nil && c.Upper != nil && *c.Upper > *c.Lower {
				if off, ok := ecu.ResolverDireccion(img, *c.Address); ok {
					bo := pickBO(c.ByteOrder)
					sz := c.Format.Tamano()
					cm, hasCM := ecu.CompuMethods[c.Conversion]
					nSample := 1
					if len(c.Dims) >= 2 && c.Dims[0]*c.Dims[1] > 1 {
						nSample = c.Dims[0] * c.Dims[1]
					} else if len(c.Dims) == 1 && c.Dims[0] > 1 {
						nSample = c.Dims[0]
					}
					if nSample > 16 {
						nSample = 16
					}
					inRange := 0
					readOK := 0
					span := *c.Upper - *c.Lower
					loTol := *c.Lower - span*0.05
					hiTol := *c.Upper + span*0.05
					for k := 0; k < nSample; k++ {
						v, err := LeerValor(img, off+uint64(k*sz), c.Format, bo, sz)
						if err != nil {
							break
						}
						fv := float64(v.Entero)
						if v.Kind == ValorReal {
							fv = v.Real
						}
						if hasCM {
							fv = cm.AValorFisico(fv)
						}
						readOK++
						if fv >= loTol && fv <= hiTol {
							inRange++
						}
					}
					if readOK > 0 {
						total++
						if float64(inRange)/float64(readOK) >= 0.80 {
							score++
						}
					}
				}
			}
			nx, ny := 0, 0
			if len(c.Dims) >= 2 {
				ny, nx = c.Dims[0], c.Dims[1]
			} else if len(c.Dims) == 1 {
				nx = c.Dims[0]
			}
			evalAxis(c.AxisXAddr, c.AxisXFormat, c.AxisXByteOrder, c.AxisXConv, nx)
			evalAxis(c.AxisYAddr, c.AxisYFormat, c.AxisYByteOrder, c.AxisYConv, ny)
		}
		return score, total
	}

	curScore, total := evalOrder(false)
	if total < 2 {
		return 0
	}
	invScore, _ := evalOrder(true)
	if invScore > curScore && invScore*10 >= total*7 && curScore*2 <= invScore {
		changed := 0
		for i := range ecu.Caracteristicas {
			c := &ecu.Caracteristicas[i]
			if c.ByteOrder != "" {
				c.ByteOrder = ASAP2OrderToBinols(c.ByteOrder)
				changed++
			}
			if c.AxisXByteOrder != "" {
				c.AxisXByteOrder = ASAP2OrderToBinols(c.AxisXByteOrder)
			}
			if c.AxisYByteOrder != "" {
				c.AxisYByteOrder = ASAP2OrderToBinols(c.AxisYByteOrder)
			}
		}
		return changed
	}
	return 0
}
