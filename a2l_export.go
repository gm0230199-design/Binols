// Native ASAP2 (.a2l) exporter for Binols.
// Exports user-defined and detected maps (CHARACTERISTIC, AXIS_PTS,
// COMPU_METHOD, RECORD_LAYOUT, MEMORY_SEGMENT) in standard ASAP2 1.61 format,
// reloadable by Binols and external A2L/DAMOS calibration tools.
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package binols

import (
	"fmt"
	"math"
	"os"
	"sort"
	"strconv"
	"strings"
)

func cleanA2LIdent(s string, fallback string) string {
	var sb strings.Builder
	prevUs := false
	for _, r := range strings.TrimSpace(s) {
		ok := (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_'
		if ok {
			sb.WriteRune(r)
			prevUs = (r == '_')
		} else if !prevUs && sb.Len() > 0 {
			sb.WriteByte('_')
			prevUs = true
		}
	}
	out := strings.Trim(sb.String(), "_")
	if out == "" {
		return fallback
	}
	if out[0] >= '0' && out[0] <= '9' {
		out = "M_" + out
	}
	if len(out) > 100 {
		out = out[:100]
	}
	return out
}

func escapeA2LString(s string) string {
	s = strings.ReplaceAll(s, "\\", "\\\\")
	s = strings.ReplaceAll(s, "\"", "\\\"")
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	return s
}

func asap2DatatypeName(f ValueFormat) string {
	switch f {
	case FormatUByte:
		return "UBYTE"
	case FormatSByte:
		return "SBYTE"
	case FormatUWord:
		return "UWORD"
	case FormatSWord:
		return "SWORD"
	case FormatULong:
		return "ULONG"
	case FormatSLong:
		return "SLONG"
	case FormatU64:
		return "A_UINT64"
	case FormatS64:
		return "A_INT64"
	case FormatFloat:
		return "FLOAT32_IEEE"
	case FormatDouble:
		return "FLOAT64_IEEE"
	default:
		return "UBYTE"
	}
}

func defaultBoundsForFormat(f ValueFormat) (float64, float64) {
	switch f {
	case FormatUByte:
		return 0, 255
	case FormatSByte:
		return -128, 127
	case FormatUWord:
		return 0, 65535
	case FormatSWord:
		return -32768, 32767
	case FormatULong:
		return 0, 4294967295
	case FormatSLong:
		return -2147483648, 2147483647
	case FormatFloat, FormatDouble:
		return -1e9, 1e9
	default:
		return 0, 65535
	}
}

func formatA2LFloat(v float64) string {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return "0"
	}
	return fmt.Sprintf("%.9g", v)
}

type a2lExportAxis struct {
	name      string
	addr      uint64
	inputQty  string
	rlName    string
	convName  string
	numPts    int
	lower     float64
	upper     float64
	byteOrder string
}

// GenerarTextoA2L serializa un Ecu completo a texto ASAP2 1.61 estándar.
func GenerarTextoA2L(ecu *Ecu) (string, error) {
	if ecu == nil || len(ecu.Caracteristicas) == 0 {
		return "", fmt.Errorf("no hay mapas definidos para exportar a A2L")
	}

	projName := cleanA2LIdent(ecu.Nombre, "BINOLS_PROJECT")
	modName := cleanA2LIdent(ecu.ModuleNombre, projName)

	type fncRLSpec struct {
		fmtVal    ValueFormat
		indexMode string
	}
	usedFncRL := map[string]fncRLSpec{}
	usedAxisRL := map[string]ValueFormat{}
	usedCM := map[string]CompuMethod{}
	var axisPtsList []a2lExportAxis
	axisPtsSeen := map[string]bool{}

	ensureFncRL := func(f ValueFormat, indexMode string) string {
		if f == FormatOtro || f == FormatAscii {
			f = FormatUByte
		}
		mode := "ROW_DIR"
		prefix := "RL_FNC_"
		if strings.EqualFold(strings.TrimSpace(indexMode), "COLUMN_DIR") {
			mode = "COLUMN_DIR"
			prefix = "RL_FNC_COL_"
		}
		nm := prefix + asap2DatatypeName(f)
		usedFncRL[nm] = fncRLSpec{fmtVal: f, indexMode: mode}
		return nm
	}
	ensureAxisRL := func(f ValueFormat) string {
		if f == FormatOtro || f == FormatAscii {
			f = FormatUWord
		}
		nm := "RL_AXIS_" + asap2DatatypeName(f)
		usedAxisRL[nm] = f
		return nm
	}

	// Recolectar CompuMethods referenciados
	inferDecimalsFromPts := func(pts []float64) int {
		dec := 0
		for _, p := range pts {
			s := strconv.FormatFloat(p, 'f', 3, 64)
			s = strings.TrimRight(s, "0")
			if dot := strings.IndexByte(s, '.'); dot >= 0 {
				if d := len(s) - dot - 1; d > dec {
					dec = d
				}
			}
		}
		return dec
	}
	copyCM := func(convName, fallbackUnit string, samplePts []float64) string {
		convName = strings.TrimSpace(convName)
		if convName == "" || strings.EqualFold(convName, "NO_COMPU_METHOD") {
			if fallbackUnit == "" {
				return "NO_COMPU_METHOD"
			}
			cmName := cleanA2LIdent("CM_UNIT_"+fallbackUnit, "CM_UNIT")
			needDec := inferDecimalsFromPts(samplePts)
			if prev, ok := usedCM[cmName]; !ok {
				fmtStr := ""
				if needDec > 0 {
					fmtStr = fmt.Sprintf("%%6.%d", needDec)
				}
				usedCM[cmName] = CompuMethod{
					Nombre:         cmName,
					ConversionType: "LINEAR",
					Format:         fmtStr,
					Unit:           fallbackUnit,
					CoeffsLinear:   [2]float64{1, 0},
					TieneLinear:    true,
				}
			} else if needDec > prev.Decimales() {
				prev.Format = fmt.Sprintf("%%6.%d", needDec)
				usedCM[cmName] = prev
			}
			return cmName
		}
		if cm, ok := ecu.CompuMethods[convName]; ok {
			id := cleanA2LIdent(convName, "CM_CONV")
			cmCopy := cm
			cmCopy.Nombre = id
			if cmCopy.Unit == "" && fallbackUnit != "" {
				cmCopy.Unit = fallbackUnit
			}
			usedCM[id] = cmCopy
			return id
		}
		return "NO_COMPU_METHOD"
	}

	// Preparar características válidas con nombres únicos
	seenChar := map[string]bool{}
	uniqueCharName := func(raw string) string {
		base := cleanA2LIdent(raw, "MAP")
		nm := base
		for k := 2; seenChar[nm]; k++ {
			nm = fmt.Sprintf("%s_%d", base, k)
		}
		seenChar[nm] = true
		return nm
	}

	var charBlocks strings.Builder
	exportedCount := 0
	cntLE, cntBE := 0, 0

	for _, c := range ecu.Caracteristicas {
		if c.Address == nil {
			continue
		}
		exportedCount++
		charName := uniqueCharName(c.Nombre)
		fmtVal := c.Format
		if fmtVal == FormatOtro || fmtVal == FormatAscii {
			fmtVal = FormatUByte
		}
		isColDir := strings.EqualFold(strings.TrimSpace(c.FncIndexMode), "COLUMN_DIR")
		rlName := ensureFncRL(fmtVal, c.FncIndexMode)
		cmName := copyCM(c.Conversion, c.Unit, nil)

		// Estándar ASAM ASAP2 1.61 (compatible WinOLS 5 / ETAS INCA / CANape):
		// MSB_LAST = Intel/Little-Endian (LoHi), MSB_FIRST = Motorola/Big-Endian (HiLo).
		boASAP2 := BinolsOrderToASAP2(c.ByteOrder)
		if boASAP2 == "MSB_LAST" {
			cntLE++
		} else {
			cntBE++
		}

		lo, hi := defaultBoundsForFormat(fmtVal)
		if c.Lower != nil {
			lo = *c.Lower
		}
		if c.Upper != nil {
			hi = *c.Upper
		}

		rows, cols := 1, 1
		charKind := "VALUE"
		if len(c.Dims) >= 2 && c.Dims[0] > 1 && c.Dims[1] > 1 {
			rows, cols = c.Dims[0], c.Dims[1]
			charKind = "MAP"
		} else if len(c.Dims) >= 2 && (c.Dims[0] > 1 || c.Dims[1] > 1) {
			rows, cols = c.Dims[0], c.Dims[1]
			if rows < 1 {
				rows = 1
			}
			if cols < 1 {
				cols = 1
			}
			if strings.EqualFold(c.TipoASAP2, "MAP") {
				charKind = "MAP"
			} else {
				charKind = "CURVE"
				if rows > cols {
					cols = rows
				}
				rows = 1
			}
		} else if len(c.Dims) == 1 && c.Dims[0] > 1 {
			cols = c.Dims[0]
			charKind = "CURVE"
		}

		rawDesc := strings.TrimSpace(c.Descripcion)
		if rawDesc == "" {
			rawDesc = c.Nombre
		}
		desc := escapeA2LString(rawDesc)
		fmt.Fprintf(&charBlocks, "    /begin CHARACTERISTIC %s \"%s\"\n", charName, desc)
		fmt.Fprintf(&charBlocks, "      %s 0x%X %s 0 %s %s %s\n",
			charKind, *c.Address, rlName, cmName, formatA2LFloat(lo), formatA2LFloat(hi))
		fmt.Fprintf(&charBlocks, "      BYTE_ORDER %s\n", boASAP2)
		if c.Unit != "" {
			fmt.Fprintf(&charBlocks, "      PHYS_UNIT \"%s\"\n", escapeA2LString(c.Unit))
		}
		if charKind == "MAP" {
			fmt.Fprintf(&charBlocks, "      MATRIX_DIM %d %d 1\n", rows, cols)
		} else if charKind == "CURVE" {
			fmt.Fprintf(&charBlocks, "      NUMBER %d\n", cols)
		}

		emitAxis := func(suffix string, nPts int, addr *uint64, pts []float64, inQty, axUnit, axConv string, axFmt ValueFormat, axBO string, forceDefault bool) {
			if !forceDefault && nPts <= 1 && addr == nil && len(pts) == 0 {
				return
			}
			if nPts < 1 {
				if len(pts) > 0 {
					nPts = len(pts)
				} else {
					nPts = 1
				}
			}
			iq := cleanA2LIdent(inQty, "NO_INPUT_QUANTITY")
			if strings.TrimSpace(inQty) == "" {
				iq = "NO_INPUT_QUANTITY"
			}
			axCM := copyCM(axConv, axUnit, pts)
			if axFmt == FormatOtro || axFmt == FormatAscii {
				axFmt = FormatUWord
			}
			axBOASAP2 := boASAP2
			if strings.TrimSpace(axBO) != "" {
				axBOASAP2 = BinolsOrderToASAP2(axBO)
			}
			alo, ahi := defaultBoundsForFormat(axFmt)
			if len(pts) > 0 {
				alo, ahi = pts[0], pts[0]
				for _, p := range pts {
					if p < alo {
						alo = p
					}
					if p > ahi {
						ahi = p
					}
				}
			}
			if addr != nil {
				axRL := ensureAxisRL(axFmt)
				axName := cleanA2LIdent(fmt.Sprintf("AX_%s_%s", charName, suffix), "AX_"+suffix)
				for k := 2; axisPtsSeen[axName]; k++ {
					axName = fmt.Sprintf("AX_%s_%s_%d", charName, suffix, k)
				}
				axisPtsSeen[axName] = true
				axisPtsList = append(axisPtsList, a2lExportAxis{
					name:      axName,
					addr:      *addr,
					inputQty:  iq,
					rlName:    axRL,
					convName:  axCM,
					numPts:    nPts,
					lower:     alo,
					upper:     ahi,
					byteOrder: axBOASAP2,
				})
				fmt.Fprintf(&charBlocks, "      /begin AXIS_DESCR\n")
				fmt.Fprintf(&charBlocks, "        COM_AXIS %s %s %d %s %s\n",
					iq, axCM, nPts, formatA2LFloat(alo), formatA2LFloat(ahi))
				fmt.Fprintf(&charBlocks, "        AXIS_PTS_REF %s\n", axName)
				fmt.Fprintf(&charBlocks, "      /end AXIS_DESCR\n")
			} else if len(pts) > 0 || forceDefault {
				usePts := pts
				if len(usePts) == 0 {
					usePts = make([]float64, nPts)
					for k := 0; k < nPts; k++ {
						usePts[k] = float64(k)
					}
					alo, ahi = 0, float64(nPts-1)
				}
				fmt.Fprintf(&charBlocks, "      /begin AXIS_DESCR\n")
				fmt.Fprintf(&charBlocks, "        FIX_AXIS %s %s %d %s %s\n",
					iq, axCM, len(usePts), formatA2LFloat(alo), formatA2LFloat(ahi))
				fmt.Fprintf(&charBlocks, "        /begin FIX_AXIS_PAR_LIST\n         ")
				for _, p := range usePts {
					charBlocks.WriteByte(' ')
					charBlocks.WriteString(formatA2LFloat(p))
				}
				fmt.Fprintf(&charBlocks, "\n        /end FIX_AXIS_PAR_LIST\n      /end AXIS_DESCR\n")
			}
		}

		if charKind == "CURVE" {
			emitAxis("X", cols, c.AxisXAddr, c.AxisX, c.AxisXName, c.AxisXUnit, c.AxisXConv, c.AxisXFormat, c.AxisXByteOrder, false)
		} else if charKind == "MAP" {
			hasX := c.AxisXAddr != nil || len(c.AxisX) > 0
			hasY := c.AxisYAddr != nil || len(c.AxisY) > 0
			needBoth := hasX || hasY
			if isColDir {
				emitAxis("Y", rows, c.AxisYAddr, c.AxisY, c.AxisYName, c.AxisYUnit, c.AxisYConv, c.AxisYFormat, c.AxisYByteOrder, needBoth && !hasY)
				emitAxis("X", cols, c.AxisXAddr, c.AxisX, c.AxisXName, c.AxisXUnit, c.AxisXConv, c.AxisXFormat, c.AxisXByteOrder, needBoth && !hasX)
			} else {
				emitAxis("X", cols, c.AxisXAddr, c.AxisX, c.AxisXName, c.AxisXUnit, c.AxisXConv, c.AxisXFormat, c.AxisXByteOrder, needBoth && !hasX)
				emitAxis("Y", rows, c.AxisYAddr, c.AxisY, c.AxisYName, c.AxisYUnit, c.AxisYConv, c.AxisYFormat, c.AxisYByteOrder, needBoth && !hasY)
			}
		}

		fmt.Fprintf(&charBlocks, "    /end CHARACTERISTIC\n\n")
	}

	if exportedCount == 0 {
		return "", fmt.Errorf("no hay mapas con dirección válida para exportar a A2L")
	}

	modBO := "MSB_LAST"
	if cntBE > cntLE {
		modBO = "MSB_FIRST"
	}

	var sb strings.Builder
	sb.WriteString("ASAP2_VERSION 1 61\n")
	sb.WriteString("/* ASAP2_BYTE_ORDER: STANDARD (MSB_LAST=LoHi/Intel, MSB_FIRST=HiLo/Motorola) */\n")
	fmt.Fprintf(&sb, "/begin PROJECT %s \"Exported by Binols 7.2.2\"\n\n", projName)
	fmt.Fprintf(&sb, "  /begin MODULE %s \"Binols Calibration Module\"\n\n", modName)
	sb.WriteString("    /begin MOD_COMMON \"Standard ASAP2 Module Common\"\n")
	fmt.Fprintf(&sb, "      BYTE_ORDER %s\n", modBO)
	sb.WriteString("    /end MOD_COMMON\n\n")

	// MEMORY_SEGMENT (si existen)
	if len(ecu.Segmentos) > 0 {
		sb.WriteString("    /begin MOD_PAR \"\"\n")
		for i, seg := range ecu.Segmentos {
			if seg.Address == nil || seg.Size == nil {
				continue
			}
			segName := cleanA2LIdent(seg.Nombre, fmt.Sprintf("SEG_%d", i+1))
			prgType := seg.PrgType
			if prgType == "" {
				prgType = "DATA"
			}
			memType := seg.MemoryType
			if memType == "" {
				memType = "FLASH"
			}
			attr := seg.Attribute
			if attr == "" {
				attr = "EXTERN"
			}
			fmt.Fprintf(&sb, "      /begin MEMORY_SEGMENT %s \"\" %s %s %s 0x%X 0x%X %d %d %d %d %d\n",
				segName, prgType, memType, attr, *seg.Address, *seg.Size,
				seg.Offsets[0], seg.Offsets[1], seg.Offsets[2], seg.Offsets[3], seg.Offsets[4])
			sb.WriteString("      /end MEMORY_SEGMENT\n")
		}
		sb.WriteString("    /end MOD_PAR\n\n")
	}

	// RECORD_LAYOUT ordenados determinísticamente
	rlNames := make([]string, 0, len(usedFncRL)+len(usedAxisRL))
	for k := range usedFncRL {
		rlNames = append(rlNames, k)
	}
	for k := range usedAxisRL {
		rlNames = append(rlNames, k)
	}
	sort.Strings(rlNames)
	for _, nm := range rlNames {
		if sp, ok := usedFncRL[nm]; ok {
			fmt.Fprintf(&sb, "    /begin RECORD_LAYOUT %s\n", nm)
			fmt.Fprintf(&sb, "      FNC_VALUES 1 %s %s DIRECT\n", asap2DatatypeName(sp.fmtVal), sp.indexMode)
			sb.WriteString("    /end RECORD_LAYOUT\n\n")
		} else if f, ok := usedAxisRL[nm]; ok {
			fmt.Fprintf(&sb, "    /begin RECORD_LAYOUT %s\n", nm)
			fmt.Fprintf(&sb, "      AXIS_PTS_X 1 %s INDEX_INCR DIRECT\n", asap2DatatypeName(f))
			sb.WriteString("    /end RECORD_LAYOUT\n\n")
		}
	}

	// COMPU_METHOD ordenados determinísticamente
	cmNames := make([]string, 0, len(usedCM))
	for k := range usedCM {
		cmNames = append(cmNames, k)
	}
	sort.Strings(cmNames)
	for _, nm := range cmNames {
		cm := usedCM[nm]
		unit := escapeA2LString(cm.Unit)
		fmtStr := strings.TrimSpace(strings.Trim(cm.Format, "\""))
		if fmtStr == "" {
			fmtStr = fmt.Sprintf("%%6.%d", cm.Decimales())
		}
		fmt.Fprintf(&sb, "    /begin COMPU_METHOD %s \"\"\n", nm)
		if facR, offR, isRecip := cm.EsReciproco(); isRecip {
			// Estándar ASAM ASAP2 RAT_FUNC para PHYS = fac/INT + off:
			// INT = (0*P^2 + 0*P + fac) / (0*P^2 + 1*P - off)
			fmt.Fprintf(&sb, "      RAT_FUNC \"%s\" \"%s\"\n", escapeA2LString(fmtStr), unit)
			fmt.Fprintf(&sb, "      COEFFS 0 0 %s 0 1 %s\n", formatA2LFloat(facR), formatA2LFloat(-offR))
		} else if cm.TieneLinear {
			fmt.Fprintf(&sb, "      LINEAR \"%s\" \"%s\"\n", escapeA2LString(fmtStr), unit)
			fmt.Fprintf(&sb, "      COEFFS_LINEAR %s %s\n", formatA2LFloat(cm.CoeffsLinear[0]), formatA2LFloat(cm.CoeffsLinear[1]))
		} else if cm.TieneCoeffs {
			fmt.Fprintf(&sb, "      RAT_FUNC \"%s\" \"%s\"\n", escapeA2LString(fmtStr), unit)
			fmt.Fprintf(&sb, "      COEFFS %s %s %s %s %s %s\n",
				formatA2LFloat(cm.Coeffs[0]), formatA2LFloat(cm.Coeffs[1]), formatA2LFloat(cm.Coeffs[2]),
				formatA2LFloat(cm.Coeffs[3]), formatA2LFloat(cm.Coeffs[4]), formatA2LFloat(cm.Coeffs[5]))
		} else {
			fmt.Fprintf(&sb, "      LINEAR \"%s\" \"%s\"\n", escapeA2LString(fmtStr), unit)
			sb.WriteString("      COEFFS_LINEAR 1 0\n")
		}
		sb.WriteString("    /end COMPU_METHOD\n\n")
	}

	// AXIS_PTS
	for _, ax := range axisPtsList {
		fmt.Fprintf(&sb, "    /begin AXIS_PTS %s \"\"\n", ax.name)
		fmt.Fprintf(&sb, "      0x%X %s %s 0 %s %d %s %s\n",
			ax.addr, ax.inputQty, ax.rlName, ax.convName, ax.numPts, formatA2LFloat(ax.lower), formatA2LFloat(ax.upper))
		fmt.Fprintf(&sb, "      BYTE_ORDER %s\n", ax.byteOrder)
		sb.WriteString("    /end AXIS_PTS\n\n")
	}

	// CHARACTERISTIC
	sb.WriteString(charBlocks.String())

	sb.WriteString("  /end MODULE\n")
	sb.WriteString("/end PROJECT\n")
	return sb.String(), nil
}

// ExportarA2L escribe el Ecu actual en formato ASAP2 (.a2l) de forma atómica.
func ExportarA2L(ruta string, ecu *Ecu) error {
	txt, err := GenerarTextoA2L(ecu)
	if err != nil {
		return err
	}
	tmp := ruta + ".binols.tmp"
	if err := os.WriteFile(tmp, []byte(txt), 0644); err != nil {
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
