package binols

import (
	"encoding/binary"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// ValueFormat representa el tipo de dato de una caracteristica A2L.
type ValueFormat int

const (
	FormatUByte ValueFormat = iota
	FormatSByte
	FormatUWord
	FormatSWord
	FormatULong
	FormatSLong
	FormatU64
	FormatS64
	FormatFloat
	FormatDouble
	FormatAscii
	FormatOtro
)

// ParseValueFormat analiza el texto de TYPE.
func ParseValueFormat(s string) ValueFormat {
	switch strings.ToUpper(s) {
	case "UBYTE", "BYTE":
		return FormatUByte
	case "SBYTE":
		return FormatSByte
	case "UWORD":
		return FormatUWord
	case "SWORD":
		return FormatSWord
	case "ULONG":
		return FormatULong
	case "SLONG":
		return FormatSLong
	case "U64", "A_UINT64":
		return FormatU64
	case "S64", "A_INT64":
		return FormatS64
	case "FLOAT", "FLOAT32", "FLOAT32_IEEE":
		return FormatFloat
	case "DOUBLE", "FLOAT64", "FLOAT64_IEEE":
		return FormatDouble
	case "ASCII":
		return FormatAscii
	default:
		return FormatOtro
	}
}

// InferirFormatoRecordLayout deduce el ValueFormat estándar ASAP2 a partir del nombre
// de un RECORD_LAYOUT implícito (p. ej. "__UWORD_S", "__SWORD_Z", "Scalar_UBYTE", "Map_Float32")
// cuando el archivo .a2l omite la declaración explícita /begin RECORD_LAYOUT.
func InferirFormatoRecordLayout(deposit string) ValueFormat {
	d := strings.ToUpper(strings.TrimSpace(deposit))
	if d == "" {
		return FormatOtro
	}
	if f := ParseValueFormat(d); f != FormatOtro {
		return f
	}
	switch {
	case strings.Contains(d, "FLOAT64") || strings.Contains(d, "DOUBLE") || strings.Contains(d, "F64"):
		return FormatDouble
	case strings.Contains(d, "FLOAT") || strings.Contains(d, "IEEE") || strings.Contains(d, "F32"):
		return FormatFloat
	case strings.Contains(d, "SWORD") || strings.Contains(d, "INT16") || strings.Contains(d, "S16"):
		return FormatSWord
	case strings.Contains(d, "UWORD") || strings.Contains(d, "UINT16") || strings.Contains(d, "U16") || strings.Contains(d, "WORD"):
		return FormatUWord
	case strings.Contains(d, "SLONG") || strings.Contains(d, "INT32") || strings.Contains(d, "S32"):
		return FormatSLong
	case strings.Contains(d, "ULONG") || strings.Contains(d, "UINT32") || strings.Contains(d, "U32") || strings.Contains(d, "LONG"):
		return FormatULong
	case strings.Contains(d, "SBYTE") || strings.Contains(d, "INT8") || strings.Contains(d, "S8"):
		return FormatSByte
	case strings.Contains(d, "UBYTE") || strings.Contains(d, "UINT8") || strings.Contains(d, "U8") || strings.Contains(d, "BYTE"):
		return FormatUByte
	case strings.Contains(d, "A_INT64") || strings.Contains(d, "SINT64") || strings.Contains(d, "S64"):
		return FormatS64
	case strings.Contains(d, "A_UINT64") || strings.Contains(d, "UINT64") || strings.Contains(d, "U64"):
		return FormatU64
	case strings.Contains(d, "ASCII"):
		return FormatAscii
	}
	return FormatOtro
}

// Tamano devuelve los bytes que ocupa el valor.
func (f ValueFormat) Tamano() int {
	switch f {
	case FormatUByte, FormatSByte:
		return 1
	case FormatUWord, FormatSWord:
		return 2
	case FormatULong, FormatSLong, FormatFloat:
		return 4
	case FormatU64, FormatS64, FormatDouble:
		return 8
	default:
		return 1
	}
}

// Nombre devuelve el texto original del tipo.
func (f ValueFormat) Nombre() string {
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
		return "U64"
	case FormatS64:
		return "S64"
	case FormatFloat:
		return "FLOAT"
	case FormatDouble:
		return "DOUBLE"
	case FormatAscii:
		return "ASCII"
	default:
		return "?"
	}
}

// MemorySegment representa un segmento de memoria declarado en el A2L.
type MemorySegment struct {
	Nombre              string
	Address             *uint64
	Size                *uint64
	PrgType             string
	MemoryType          string
	Attribute           string
	Offsets             [5]int64
	TieneOffsets        bool
	EcuAddress          *uint64
	EcuAddressExtension *uint64
	Deposit             string
}

// Characteristic representa una caracteristica calibrable.
type Characteristic struct {
	Nombre         string
	Descripcion    string
	Folder         string      // carpeta / grupo WinOLS (.kp / .a2l / .xdf)
	TipoASAP2      string
	Address        *uint64
	Format      ValueFormat
	ByteOrder   string
	Unit        string
	Dims        []int
	Lower       *float64
	Upper       *float64
	Conversion     string
	Deposit        string
	FncIndexMode   string      // ROW_DIR | COLUMN_DIR (desde RECORD_LAYOUT FNC_VALUES)
	Transposed     bool        // orientación transpuesta persistente por mapa (tecla T / Propiedades)
	Reciprocal     bool        // conversión recíproca: PHYS = Factor / Raw + Offset (WinOLS 5)
	SkipBytes      int         // bytes extra a saltar entre celdas consecutivas (stride intercalado)
	RowSkipBytes   int         // bytes extra a omitir al final de cada fila
	AxisXMirror    bool        // invertir orden de lectura/visualización del eje X (Mapa espejo)
	AxisYMirror    bool        // invertir orden de lectura/visualización del eje Y (Mapa espejo)
	AxisXAddr      *uint64     // dirección opcional del eje X en el binario
	AxisYAddr      *uint64     // dirección opcional del eje Y en el binario
	AxisX          []float64   // valores opcionales del eje X
	AxisY          []float64   // valores opcionales del eje Y
	AxisXName      string      // variable de entrada eje X (ej. RPM, nmot, MAP)
	AxisYName      string      // variable de entrada eje Y (ej. Load, rl, APP)
	AxisXUnit      string      // unidad física eje X (ej. 1/min, %, kPa, Nm)
	AxisYUnit      string      // unidad física eje Y (ej. %, mg/hub, °C)
	AxisXConv      string      // COMPU_METHOD del eje X
	AxisYConv      string      // COMPU_METHOD del eje Y
	AxisXFormat    ValueFormat // formato binario del eje X
	AxisYFormat    ValueFormat // formato binario del eje Y
	AxisXByteOrder string      // endianness del eje X
	AxisYByteOrder string      // endianness del eje Y
	EsPotencial    bool        // true si proviene de auto-detección (Potential Map)
	Marcado        bool        // bandera roja de candidato marcado (estilo WinOLS)
	A9Verified     bool        // true si coincide con la tabla maestra de punteros (A9 / Zeiger)
	NotaOrigen     string      // metadato técnico breve (p. ej. puntero A9 o XREF de Ghidra)
	GhidraXRefs    []string    // referencias cruzadas importadas desde Ghidra (p. ej. FUN_800576f4:ld.bu)
}

// Axis representa un eje de tabla.
type Axis struct {
	Nombre     string
	Address    *uint64
	Points     []float64
	Deposit    string
	InputQty   string
	Conversion string
	Unit       string
	Format     ValueFormat
	ByteOrder  string
}

// MapKind indica si un mapa compuesto es 2D o 3D.
type MapKind int

const (
	MapTabla2D MapKind = iota
	MapTabla3D
)

func (k MapKind) String() string {
	if k == MapTabla3D {
		return "Tabla3D"
	}
	return "Tabla2D"
}

// CompositeMethod representa una tabla de calibracion.
type CompositeMethod struct {
	Nombre            string
	RefCharacteristic []string
	RefAxis           []string
	Kind              MapKind
}

// Ecu representa el modelo completo extraido de un A2L.
type Ecu struct {
	Nombre          string
	ModuleNombre    string
	Segmentos       []MemorySegment
	Caracteristicas []Characteristic
	Ejes            []Axis
	Mapas           []CompositeMethod
	RecordLayouts   map[string]RecordLayout
	CompuMethods    map[string]CompuMethod
}

func hexU64Ptr(s string) *uint64 {
	t := strings.Trim(strings.TrimSpace(s), "\"")
	if t == "" {
		return nil
	}
	if strings.HasPrefix(t, "0x") || strings.HasPrefix(t, "0X") {
		v, err := strconv.ParseUint(t[2:], 16, 64)
		if err != nil {
			return nil
		}
		return &v
	}
	v, err := strconv.ParseUint(t, 10, 64)
	if err != nil {
		return nil
	}
	return &v
}

func primerTokenDoublePtr(s string) *float64 {
	campos := strings.Fields(s)
	if len(campos) == 0 {
		return nil
	}
	v, err := strconv.ParseFloat(campos[0], 64)
	if err != nil {
		return nil
	}
	return &v
}

func tipoEnParams(params []string) ValueFormat {
	for _, p := range params {
		f := ParseValueFormat(p)
		if f != FormatOtro {
			return f
		}
	}
	return FormatOtro
}

func puntosDeEje(a2l *A2l, b *Block) []float64 {
	if v, ok := a2l.ValorEnBloque(b, "AXIS_PTS"); ok {
		var ps []float64
		for _, tok := range strings.Fields(v) {
			if x, err := strconv.ParseFloat(tok, 64); err == nil {
				ps = append(ps, x)
			}
		}
		if len(ps) > 0 {
			return ps
		}
	}
	var ps []float64
	lineas := a2l.Lines()
	for i := b.KeyLine + 1; i < len(lineas); i++ {
		t := strings.TrimSpace(lineas[i])
		if t == "" {
			continue
		}
		if EsMarcaDeBloque(t) || EsClave(t) {
			break
		}
		for _, tok := range strings.Fields(t) {
			if x, err := strconv.ParseFloat(tok, 64); err == nil {
				ps = append(ps, x)
			}
		}
	}
	return ps
}

// EcuDesdeA2l construye el modelo de ECU a partir de un A2L.
func EcuDesdeA2l(a2l *A2l) *Ecu {
	ecu := &Ecu{
		RecordLayouts: parseRecordLayoutsASAP2(a2l),
		CompuMethods:  parseCompuMethodsASAP2(a2l),
	}

	if ecus := a2l.BlocksKeyword("ECU"); len(ecus) > 0 {
		b := &ecus[0]
		if n, ok := a2l.NombreDeBloque(b); ok {
			ecu.Nombre = n
		} else if n, ok := a2l.ValorEnBloque(b, "ECU_NAME"); ok {
			ecu.Nombre = n
		} else if n, ok := a2l.ValorEnBloque(b, "ECU_NUMBER"); ok {
			ecu.Nombre = n
		}
	}
	if projs := a2l.BlocksKeyword("PROJECT"); len(projs) > 0 && ecu.Nombre == "" {
		b := &projs[0]
		if hdr := tokensCabeceraBloque(a2l, b); len(hdr) > 0 {
			ecu.Nombre = quitarComillasASAP2(hdr[0])
		} else if n, ok := a2l.NombreDeBloque(b); ok {
			ecu.Nombre = n
		}
	}
	if mods := a2l.BlocksKeyword("MODULE"); len(mods) > 0 {
		b := &mods[0]
		if hdr := tokensCabeceraBloque(a2l, b); len(hdr) > 0 {
			ecu.ModuleNombre = quitarComillasASAP2(hdr[0])
		} else if n, ok := a2l.NombreDeBloque(b); ok {
			ecu.ModuleNombre = n
		}
		if ecu.Nombre == "" && ecu.ModuleNombre != "" {
			ecu.Nombre = ecu.ModuleNombre
		}
	}

	for _, b := range a2l.BlocksKeyword("MEMORY_SEGMENT") {
		blk := b
		hdr := tokensCabeceraBloque(a2l, &blk)
		nombre, _ := a2l.NombreDeBloque(&blk)
		if nombre == "" && len(hdr) > 0 {
			nombre = quitarComillasASAP2(hdr[0])
		}
		var addr *uint64
		if v, ok := a2l.ValorEnBloque(&blk, "ADDRESS"); ok {
			addr = hexU64Ptr(v)
		}
		if addr == nil && len(blk.Params) > 1 {
			addr = hexU64Ptr(blk.Params[1])
		}
		var size *uint64
		if v, ok := a2l.ValorEnBloque(&blk, "SIZE"); ok {
			size = hexU64Ptr(v)
		}
		if size == nil && len(blk.Params) > 2 {
			size = hexU64Ptr(blk.Params[2])
		}
		prgType, _ := a2l.ValorEnBloque(&blk, "PRG_TYPE")
		memType, _ := a2l.ValorEnBloque(&blk, "MEMORY_TYPE")
		attr := ""
		var offsets [5]int64
		tieneOffsets := false
		// Formato ASAP2 estandar posicional:
		// Name "LongId" PrgType MemoryType Attribute Address Size Off0 Off1 Off2 Off3 Off4
		if len(hdr) >= 7 {
			if prgType == "" {
				prgType = quitarComillasASAP2(hdr[2])
			}
			if memType == "" {
				memType = quitarComillasASAP2(hdr[3])
			}
			attr = quitarComillasASAP2(hdr[4])
			if addr == nil {
				addr = hexU64Ptr(hdr[5])
			}
			if size == nil {
				size = hexU64Ptr(hdr[6])
			}
			if len(hdr) >= 12 {
				okOff := true
				for k := 0; k < 5; k++ {
					ov, err := strconv.ParseInt(hdr[7+k], 0, 64)
					if err != nil {
						okOff = false
						break
					}
					offsets[k] = ov
				}
				tieneOffsets = okOff
			}
		}
		var ecuAddr *uint64
		if v, ok := a2l.ValorEnBloque(&blk, "ECU_ADDRESS"); ok {
			ecuAddr = hexU64Ptr(v)
		}
		var ecuAddrExt *uint64
		if v, ok := a2l.ValorEnBloque(&blk, "ECU_ADDRESS_EXTENSION"); ok {
			ecuAddrExt = hexU64Ptr(v)
		}
		deposit, _ := a2l.ValorEnBloque(&blk, "DEPOSIT")

		ecu.Segmentos = append(ecu.Segmentos, MemorySegment{
			Nombre:              nombre,
			Address:             addr,
			Size:                size,
			PrgType:             prgType,
			MemoryType:          memType,
			Attribute:           attr,
			Offsets:             offsets,
			TieneOffsets:        tieneOffsets,
			EcuAddress:          ecuAddr,
			EcuAddressExtension: ecuAddrExt,
			Deposit:             deposit,
		})
	}

	// Detectar si el A2L sigue la convención estándar ASAM ASAP2 (MSB_LAST=LoHi, MSB_FIRST=HiLo)
	// frente a la convención heredada de winos (MSB_FIRST=LoHi, MSB_LAST=HiLo).
	stdASAP2 := A2lUsaOrdenEstandarASAP2(a2l)
	modByteOrder := ""
	for _, b := range a2l.BlocksKeyword("MOD_COMMON") {
		blk := b
		if v, ok := a2l.ValorEnBloque(&blk, "BYTE_ORDER"); ok {
			if stdASAP2 {
				modByteOrder = ASAP2OrderToBinols(v)
			} else {
				modByteOrder = strings.ToUpper(strings.TrimSpace(v))
			}
			break
		}
	}

	for _, b := range a2l.BlocksKeyword("CHARACTERISTIC") {
		blk := b
		hdr := tokensCabeceraBloque(a2l, &blk)
		var dims []int
		hasExplicitDims := false
		if v, ok := a2l.ValorEnBloque(&blk, "MATRIX_DIM"); ok {
			for _, tok := range strings.Fields(v) {
				if x, err := strconv.Atoi(tok); err == nil && x >= 0 {
					dims = append(dims, x)
				}
			}
			hasExplicitDims = len(dims) > 0
		} else if v, ok := a2l.ValorEnBloque(&blk, "NUMBER"); ok {
			if x, err := strconv.Atoi(strings.TrimSpace(v)); err == nil && x > 0 {
				dims = []int{x}
				hasExplicitDims = true
			}
		}
		var lower, upper *float64
		if f, ok := a2l.ValorEnBloque(&blk, "FORMAT"); ok {
			partes := strings.Fields(f)
			if len(partes) > 1 {
				lower = primerTokenDoublePtr(partes[1])
			}
			if len(partes) > 2 {
				upper = primerTokenDoublePtr(partes[2])
			}
		}
		nombre, _ := a2l.NombreDeBloque(&blk)
		if nombre == "" && len(hdr) > 0 {
			nombre = quitarComillasASAP2(hdr[0])
		}
		var addr *uint64
		if v, ok := a2l.ValorEnBloque(&blk, "ADDRESS"); ok {
			addr = hexU64Ptr(v)
		}
		if addr == nil && len(blk.Params) > 1 {
			addr = hexU64Ptr(blk.Params[1])
		}
		var format ValueFormat
		if v, ok := a2l.ValorEnBloque(&blk, "TYPE"); ok {
			format = ParseValueFormat(v)
		} else {
			format = tipoEnParams(blk.Params)
		}
		byteOrder, okBO := a2l.ValorEnBloque(&blk, "BYTE_ORDER")
		if okBO {
			if stdASAP2 {
				byteOrder = ASAP2OrderToBinols(byteOrder)
			} else {
				byteOrder = strings.ToUpper(strings.TrimSpace(byteOrder))
			}
		} else if modByteOrder != "" {
			byteOrder = modByteOrder
		} else {
			byteOrder = "MSB_LAST"
		}
		unit, _ := a2l.ValorEnBloque(&blk, "UNIT")
		if unit == "" {
			if pu, ok := a2l.ValorEnBloque(&blk, "PHYS_UNIT"); ok {
				unit = quitarComillasASAP2(pu)
			}
		}
		conversion, _ := a2l.ValorEnBloque(&blk, "CONVERSION")
		deposit, _ := a2l.ValorEnBloque(&blk, "DEPOSIT")

		// Formato ASAP2 estandar posicional:
		// Name "LongId" Type Address Deposit MaxDiff Conversion LowerLimit UpperLimit
		descripcion := ""
		tipoASAP2 := ""
		if len(hdr) >= 5 {
			if strings.HasPrefix(hdr[1], "\"") {
				descripcion = quitarComillasASAP2(hdr[1])
			}
			if isASAP2CharKind(hdr[2]) {
				tipoASAP2 = strings.ToUpper(quitarComillasASAP2(hdr[2]))
			}
			if addr == nil {
				addr = hexU64Ptr(hdr[3])
			}
			// En ASAP2 estandar, hdr[4] es el RECORD_LAYOUT real de la caracteristica;
			// un sub-bloque interno AXIS_DESCR puede tener "DEPOSIT ABSOLUTE", que NO es el layout.
			if isASAP2CharKind(hdr[2]) || deposit == "" || strings.EqualFold(deposit, "ABSOLUTE") || strings.EqualFold(deposit, "DIFFERENCE") {
				deposit = quitarComillasASAP2(hdr[4])
			}
			if len(hdr) >= 7 && conversion == "" {
				conversion = quitarComillasASAP2(hdr[6])
			}
			if len(hdr) >= 8 && lower == nil {
				lower = primerTokenDoublePtr(hdr[7])
			}
			if len(hdr) >= 9 && upper == nil {
				upper = primerTokenDoublePtr(hdr[8])
			}
		}

		// Resolver formato y FncIndexMode desde RECORD_LAYOUT explícito o alias estándar ASAP2 implícito
		fncIndexMode := ""
		if deposit != "" {
			if rl, ok := ecu.RecordLayouts[deposit]; ok {
				fncIndexMode = rl.FncIndexMode
				if format == FormatOtro && rl.FncDatatype != FormatOtro {
					format = rl.FncDatatype
				}
			} else if format == FormatOtro {
				if inf := InferirFormatoRecordLayout(deposit); inf != FormatOtro {
					format = inf
				}
			}
		}
		if !hasExplicitDims {
			dims = extraerDimsAxisDescrASAP2(a2l, &blk)
			// En ASAP2 sin MATRIX_DIM, ROW_DIR declara AXIS_DESCR[0]=X (cols) y AXIS_DESCR[1]=Y (filas),
			// mientras que en nuestro modelo Dims=[filas(Y), cols(X)].
			if len(dims) >= 2 && strings.EqualFold(fncIndexMode, "ROW_DIR") {
				dims[0], dims[1] = dims[1], dims[0]
			}
		}
		// Resolver unidad desde COMPU_METHOD (OP-032.3)
		if unit == "" && conversion != "" && !strings.EqualFold(conversion, "NO_COMPU_METHOD") {
			if cm, ok := ecu.CompuMethods[conversion]; ok && cm.Unit != "" {
				unit = cm.Unit
			}
		}

		ecu.Caracteristicas = append(ecu.Caracteristicas, Characteristic{
			Nombre:       nombre,
			Descripcion:  descripcion,
			TipoASAP2:    tipoASAP2,
			Address:      addr,
			Format:       format,
			ByteOrder:    byteOrder,
			Unit:         unit,
			Dims:         dims,
			Lower:        lower,
			Upper:        upper,
			Conversion:   conversion,
			Deposit:      deposit,
			FncIndexMode: fncIndexMode,
		})
	}

	for _, b := range a2l.BlocksKeyword("AXIS_PTS") {
		blk := b
		nombre, _ := a2l.NombreDeBloque(&blk)
		hdr := tokensCabeceraBloque(a2l, &blk)
		var addr *uint64
		if v, ok := a2l.ValorEnBloque(&blk, "ADDRESS"); ok {
			addr = hexU64Ptr(v)
		}
		if addr == nil && len(hdr) >= 3 {
			addr = hexU64Ptr(hdr[2])
		}
		if addr == nil && len(blk.Params) > 1 {
			addr = hexU64Ptr(blk.Params[1])
		}
		deposit, _ := a2l.ValorEnBloque(&blk, "DEPOSIT")
		if len(hdr) >= 5 && (deposit == "" || strings.EqualFold(deposit, "ABSOLUTE") || strings.EqualFold(deposit, "DIFFERENCE")) {
			deposit = quitarComillasASAP2(hdr[4])
		}
		inputQty := ""
		if len(hdr) >= 4 {
			inputQty = quitarComillasASAP2(hdr[3])
		}
		conv := ""
		if len(hdr) >= 7 {
			conv = quitarComillasASAP2(hdr[6])
		}
		unit := ""
		if cm, ok := ecu.CompuMethods[conv]; ok {
			unit = cm.Unit
		}
		axFmt := FormatUWord
		if rl, ok := ecu.RecordLayouts[deposit]; ok {
			if rl.AxisXDatatype != FormatOtro {
				axFmt = rl.AxisXDatatype
			} else if rl.FncDatatype != FormatOtro {
				axFmt = rl.FncDatatype
			}
		} else if inf := InferirFormatoRecordLayout(deposit); inf != FormatOtro {
			axFmt = inf
		}
		axBO, hasAxBO := a2l.ValorEnBloque(&blk, "BYTE_ORDER")
		if hasAxBO {
			if stdASAP2 {
				axBO = ASAP2OrderToBinols(axBO)
			} else {
				axBO = strings.ToUpper(strings.TrimSpace(axBO))
			}
		}
		ecu.Ejes = append(ecu.Ejes, Axis{
			Nombre:     nombre,
			Address:    addr,
			Points:     puntosDeEje(a2l, &blk),
			Deposit:    deposit,
			InputQty:   inputQty,
			Conversion: conv,
			Unit:       unit,
			Format:     axFmt,
			ByteOrder:  axBO,
		})
	}

	// Enlazar ejes reales (AXIS_DESCR -> AXIS_PTS) a cada Characteristic para mostrar breakpoints y unidades en Tabla 2D
	ejePorNombre := make(map[string]*Axis, len(ecu.Ejes))
	for i := range ecu.Ejes {
		ejePorNombre[strings.ToUpper(ecu.Ejes[i].Nombre)] = &ecu.Ejes[i]
	}
	charBlocks := a2l.BlocksKeyword("CHARACTERISTIC")
	for i := range ecu.Caracteristicas {
		if i >= len(charBlocks) {
			break
		}
		blk := charBlocks[i]
		ads := extraerAxisDescrASAP2(a2l, &blk)
		c := &ecu.Caracteristicas[i]
		assignAxis := func(ad AxisDescrASAP2, isY bool) {
			name := ad.InputQuantity
			conv := ad.Conversion
			unit := ""
			var addr *uint64
			var pts []float64
			axFmt := FormatUWord
			axBO := c.ByteOrder
			if len(ad.FixPoints) > 0 {
				pts = ad.FixPoints
			}
			if ad.AxisPtsRef != "" {
				if ax, ok := ejePorNombre[strings.ToUpper(ad.AxisPtsRef)]; ok {
					addr = ax.Address
					if addr == nil && len(pts) == 0 && len(ax.Points) > 0 {
						pts = ax.Points
					}
					if name == "" || strings.EqualFold(name, "NO_INPUT_QUANTITY") {
						name = ax.InputQty
					}
					if conv == "" || strings.EqualFold(conv, "NO_COMPU_METHOD") {
						conv = ax.Conversion
					}
					if ax.Unit != "" {
						unit = ax.Unit
					}
					axFmt = ax.Format
					if ax.ByteOrder != "" {
						axBO = ax.ByteOrder
					}
				}
			}
			if unit == "" && conv != "" {
				if cm, ok := ecu.CompuMethods[conv]; ok {
					unit = cm.Unit
				}
			}
			if strings.EqualFold(name, "NO_INPUT_QUANTITY") {
				name = ""
			}
			if isY {
				c.AxisYAddr = addr
				c.AxisY = pts
				c.AxisYName = name
				c.AxisYUnit = unit
				c.AxisYConv = conv
				c.AxisYFormat = axFmt
				c.AxisYByteOrder = axBO
			} else {
				c.AxisXAddr = addr
				c.AxisX = pts
				c.AxisXName = name
				c.AxisXUnit = unit
				c.AxisXConv = conv
				c.AxisXFormat = axFmt
				c.AxisXByteOrder = axBO
			}
		}
		if len(ads) >= 2 {
			// En mapas 2D/3D ASAP2: alinear con Dims[0]=filas (Y) y Dims[1]=cols (X).
			// Si las dimensiones son distintas, alinear por MaxAxisPts; si es cuadrada,
			// respetar FncIndexMode del RECORD_LAYOUT (ROW_DIR => ads[0]=X, COLUMN_DIR => ads[0]=Y).
			isRowDir := false
			if rl, ok := ecu.RecordLayouts[c.Deposit]; ok && strings.EqualFold(rl.FncIndexMode, "ROW_DIR") {
				isRowDir = true
			}
			if len(c.Dims) >= 2 && c.Dims[0] != c.Dims[1] && ads[0].MaxAxisPts == c.Dims[0] && ads[1].MaxAxisPts == c.Dims[1] {
				assignAxis(ads[0], true)  // Y = filas
				assignAxis(ads[1], false) // X = columnas
			} else if len(c.Dims) >= 2 && c.Dims[0] != c.Dims[1] && ads[0].MaxAxisPts == c.Dims[1] && ads[1].MaxAxisPts == c.Dims[0] {
				assignAxis(ads[0], false) // X = columnas
				assignAxis(ads[1], true)  // Y = filas
			} else if isRowDir {
				assignAxis(ads[0], false) // X = columnas (ROW_DIR)
				assignAxis(ads[1], true)  // Y = filas
			} else {
				assignAxis(ads[0], true)  // Y = filas (COLUMN_DIR)
				assignAxis(ads[1], false) // X = columnas
			}
		} else if len(ads) == 1 {
			assignAxis(ads[0], false)
		}
	}

	for _, b := range a2l.BlocksKeyword("COMPOSITE_METHOD") {
		blk := b
		nombre, _ := a2l.NombreDeBloque(&blk)
		var refsC []string
		if v, ok := a2l.ValorEnBloque(&blk, "REF_CHARACTERISTIC"); ok {
			refsC = strings.Fields(v)
		}
		var refsA []string
		if v, ok := a2l.ValorEnBloque(&blk, "REF_AXIS"); ok {
			refsA = strings.Fields(v)
		}
		kind := MapTabla2D
		if len(refsA) >= 2 {
			kind = MapTabla3D
		}
		ecu.Mapas = append(ecu.Mapas, CompositeMethod{
			Nombre:            nombre,
			RefCharacteristic: refsC,
			RefAxis:           refsA,
			Kind:              kind,
		})
	}

	return ecu
}

// Characteristic busca una caracteristica por nombre (case-insensitive).
func (e *Ecu) Characteristic(nombre string) *Characteristic {
	for i := range e.Caracteristicas {
		if strings.EqualFold(e.Caracteristicas[i].Nombre, nombre) {
			return &e.Caracteristicas[i]
		}
	}
	return nil
}

// DireccionDe devuelve la direccion de CPU de una caracteristica.
func (e *Ecu) DireccionDe(nombre string) (uint64, bool) {
	c := e.Characteristic(nombre)
	if c == nil || c.Address == nil {
		return 0, false
	}
	return *c.Address, true
}

// ValorKind indica el tipo de un valor leido de la imagen.
type ValorKind int

const (
	ValorEntero ValorKind = iota
	ValorReal
	ValorBytes
)

// Valor representa un valor leido de la imagen de memoria.
type Valor struct {
	Kind   ValorKind
	Entero int64
	Real   float64
	Bytes  []byte
}

// String formatea el valor con la misma convencion que Display en Rust.
func (v Valor) String() string {
	switch v.Kind {
	case ValorEntero:
		return strconv.FormatInt(v.Entero, 10)
	case ValorReal:
		return strconv.FormatFloat(v.Real, 'g', -1, 64)
	case ValorBytes:
		return toHexUpper(v.Bytes)
	default:
		return ""
	}
}

// Equal compara dos valores.
func (v Valor) Equal(o Valor) bool {
	if v.Kind != o.Kind {
		return false
	}
	switch v.Kind {
	case ValorEntero:
		return v.Entero == o.Entero
	case ValorReal:
		return v.Real == o.Real
	case ValorBytes:
		if len(v.Bytes) != len(o.Bytes) {
			return false
		}
		for i := range v.Bytes {
			if v.Bytes[i] != o.Bytes[i] {
				return false
			}
		}
		return true
	default:
		return true
	}
}

// LeerValor lee el valor de una caracteristica desde la imagen.
func LeerValor(img *MemoryImage, dir uint64, formato ValueFormat, byteOrder string, nbytes int) (Valor, error) {
	bigEndian := !strings.EqualFold(byteOrder, "MSB_FIRST")
	datos, err := img.Read(dir, nbytes)
	if err != nil {
		return Valor{}, err
	}
	switch formato {
	case FormatUByte:
		return Valor{Kind: ValorEntero, Entero: int64(datos[0])}, nil
	case FormatSByte:
		return Valor{Kind: ValorEntero, Entero: int64(int8(datos[0]))}, nil
	case FormatUWord:
		var v uint16
		if bigEndian {
			v = binary.BigEndian.Uint16(datos[:2])
		} else {
			v = binary.LittleEndian.Uint16(datos[:2])
		}
		return Valor{Kind: ValorEntero, Entero: int64(v)}, nil
	case FormatSWord:
		var v uint16
		if bigEndian {
			v = binary.BigEndian.Uint16(datos[:2])
		} else {
			v = binary.LittleEndian.Uint16(datos[:2])
		}
		return Valor{Kind: ValorEntero, Entero: int64(int16(v))}, nil
	case FormatULong:
		var v uint32
		if bigEndian {
			v = binary.BigEndian.Uint32(datos[:4])
		} else {
			v = binary.LittleEndian.Uint32(datos[:4])
		}
		return Valor{Kind: ValorEntero, Entero: int64(v)}, nil
	case FormatSLong:
		var v uint32
		if bigEndian {
			v = binary.BigEndian.Uint32(datos[:4])
		} else {
			v = binary.LittleEndian.Uint32(datos[:4])
		}
		return Valor{Kind: ValorEntero, Entero: int64(int32(v))}, nil
	case FormatU64:
		var v uint64
		if bigEndian {
			v = binary.BigEndian.Uint64(datos[:8])
		} else {
			v = binary.LittleEndian.Uint64(datos[:8])
		}
		return Valor{Kind: ValorEntero, Entero: int64(v)}, nil
	case FormatS64:
		var v uint64
		if bigEndian {
			v = binary.BigEndian.Uint64(datos[:8])
		} else {
			v = binary.LittleEndian.Uint64(datos[:8])
		}
		return Valor{Kind: ValorEntero, Entero: int64(v)}, nil
	case FormatFloat:
		var bits uint32
		if bigEndian {
			bits = binary.BigEndian.Uint32(datos[:4])
		} else {
			bits = binary.LittleEndian.Uint32(datos[:4])
		}
		return Valor{Kind: ValorReal, Real: float64(math.Float32frombits(bits))}, nil
	case FormatDouble:
		var bits uint64
		if bigEndian {
			bits = binary.BigEndian.Uint64(datos[:8])
		} else {
			bits = binary.LittleEndian.Uint64(datos[:8])
		}
		return Valor{Kind: ValorReal, Real: math.Float64frombits(bits)}, nil
	default:
		return Valor{Kind: ValorBytes, Bytes: datos}, nil
	}
}

// EscribirValor escribe un valor entero en la imagen sin ampliarla.
func EscribirValor(img *MemoryImage, dir uint64, formato ValueFormat, byteOrder string, valor int64) error {
	bigEndian := !strings.EqualFold(byteOrder, "MSB_FIRST")
	var bytes []byte
	switch formato {
	case FormatUByte:
		bytes = []byte{byte(valor)}
	case FormatSByte:
		bytes = []byte{byte(int8(valor))}
	case FormatUWord:
		bytes = make([]byte, 2)
		if bigEndian {
			binary.BigEndian.PutUint16(bytes, uint16(valor))
		} else {
			binary.LittleEndian.PutUint16(bytes, uint16(valor))
		}
	case FormatSWord:
		bytes = make([]byte, 2)
		if bigEndian {
			binary.BigEndian.PutUint16(bytes, uint16(int16(valor)))
		} else {
			binary.LittleEndian.PutUint16(bytes, uint16(int16(valor)))
		}
	case FormatULong:
		bytes = make([]byte, 4)
		if bigEndian {
			binary.BigEndian.PutUint32(bytes, uint32(valor))
		} else {
			binary.LittleEndian.PutUint32(bytes, uint32(valor))
		}
	case FormatSLong:
		bytes = make([]byte, 4)
		if bigEndian {
			binary.BigEndian.PutUint32(bytes, uint32(int32(valor)))
		} else {
			binary.LittleEndian.PutUint32(bytes, uint32(int32(valor)))
		}
	case FormatU64, FormatS64:
		bytes = make([]byte, 8)
		if bigEndian {
			binary.BigEndian.PutUint64(bytes, uint64(valor))
		} else {
			binary.LittleEndian.PutUint64(bytes, uint64(valor))
		}
	default:
		return &HexError{Kind: HexErrLineaInvalida, Linea: 0, Texto: "tipo no editable como entero"}
	}
	return img.Write(dir, bytes)
}

// EscribirValorReal escribe un valor en punto flotante IEEE-754 (FormatFloat / FormatDouble) en la imagen.
func EscribirValorReal(img *MemoryImage, dir uint64, formato ValueFormat, byteOrder string, valor float64) error {
	bigEndian := !strings.EqualFold(byteOrder, "MSB_FIRST")
	var out []byte
	switch formato {
	case FormatFloat:
		out = make([]byte, 4)
		bits := math.Float32bits(float32(valor))
		if bigEndian {
			binary.BigEndian.PutUint32(out, bits)
		} else {
			binary.LittleEndian.PutUint32(out, bits)
		}
	case FormatDouble:
		out = make([]byte, 8)
		bits := math.Float64bits(valor)
		if bigEndian {
			binary.BigEndian.PutUint64(out, bits)
		} else {
			binary.LittleEndian.PutUint64(out, bits)
		}
	default:
		return EscribirValor(img, dir, formato, byteOrder, int64(math.Round(valor)))
	}
	return img.Write(dir, out)
}

// ValorFisico calcula el valor fisico si la conversion es directa.
func ValorFisico(bruto float64, conversion string) (float64, bool) {
	c := strings.TrimSpace(conversion)
	if c == "" || strings.EqualFold(c, "COMPUTED") {
		return bruto, true
	}
	return 0, false
}

// AplicarLineal aplica una conversion lineal f = a0 + a1*x.
func AplicarLineal(coef []float64, x float64) float64 {
	switch len(coef) {
	case 0:
		return x
	case 1:
		return coef[0]
	default:
		return coef[0] + coef[1]*x
	}
}

// CoeficientesDe extrae los coeficientes numericos de una linea de conversion.
func CoeficientesDe(conversion string) []float64 {
	campos := strings.Fields(conversion)
	if len(campos) <= 1 {
		return nil
	}
	var out []float64
	for _, tok := range campos[1:] {
		if v, err := strconv.ParseFloat(tok, 64); err == nil {
			out = append(out, v)
		}
	}
	return out
}

// BloqueDeCharacteristic localiza el bloque de una caracteristica dentro del A2L.
func BloqueDeCharacteristic(a2l *A2l, nombre string) (*Block, bool) {
	for _, b := range a2l.BlocksKeyword("CHARACTERISTIC") {
		blk := b
		if v, ok := a2l.ValorEnBloque(&blk, "CHARACTERISTIC"); ok {
			if strings.EqualFold(strings.Trim(v, "\""), nombre) {
				return &blk, true
			}
		}
	}
	return nil, false
}

// FormatFloatRust formatea un float64 como lo hace Display en Rust (ej. 0 -> "0", 1.5 -> "1.5").
func FormatFloatRust(f float64) string {
	return strconv.FormatFloat(f, 'g', -1, 64)
}

// FormatStringSliceRust formatea un slice de strings como Debug {:?} en Rust.
func FormatStringSliceRust(s []string) string {
	if len(s) == 0 {
		return "[]"
	}
	var sb strings.Builder
	sb.WriteByte('[')
	for i, item := range s {
		if i > 0 {
			sb.WriteString(", ")
		}
		sb.WriteString(strconv.Quote(item))
	}
	sb.WriteByte(']')
	return sb.String()
}

// FormatIntSliceRust formatea un slice de ints como Debug {:?} en Rust.
func FormatIntSliceRust(s []int) string {
	if len(s) == 0 {
		return "[]"
	}
	var sb strings.Builder
	sb.WriteByte('[')
	for i, item := range s {
		if i > 0 {
			sb.WriteString(", ")
		}
		sb.WriteString(strconv.Itoa(item))
	}
	sb.WriteByte(']')
	return sb.String()
}

// ParseDireccion analiza una direccion decimal o 0x hexadecimal.
func ParseDireccion(txt string) (uint64, bool) {
	t := strings.TrimSpace(txt)
	if strings.HasPrefix(t, "0x") || strings.HasPrefix(t, "0X") {
		v, err := strconv.ParseUint(t[2:], 16, 64)
		return v, err == nil
	}
	v, err := strconv.ParseUint(t, 10, 64)
	return v, err == nil
}

// FormatHexAddr formatea una direccion opcional como 0x... o "-".
func FormatHexAddr(d *uint64) string {
	if d == nil {
		return "-"
	}
	return fmt.Sprintf("0x%X", *d)
}

// CellByteOffset calcula el desplazamiento absoluto en bytes de la celda (r, col)
// soportando stride intercalado (skipBytes), salto por fila (rowSkipBytes) y ejes espejo (mirrorX/mirrorY).
func CellByteOffset(base uint64, r, col, rows, cols, elemSize, skipBytes, rowSkipBytes int, mirrorX, mirrorY bool) uint64 {
	if elemSize < 1 {
		elemSize = 1
	}
	if skipBytes < 0 {
		skipBytes = 0
	}
	if rowSkipBytes < 0 {
		rowSkipBytes = 0
	}
	if r < 0 {
		r = 0
	}
	if col < 0 {
		col = 0
	}
	if mirrorY && rows > 1 && r < rows {
		r = rows - 1 - r
	}
	if mirrorX && cols > 1 && col < cols {
		col = cols - 1 - col
	}
	if cols < 1 {
		cols = 1
	}
	cellStep := elemSize + skipBytes
	rowBytes := cols*cellStep + rowSkipBytes
	return base + uint64(r*rowBytes+col*cellStep)
}
