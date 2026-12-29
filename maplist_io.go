// Map definition list import/export (.csv and .json) for Binols 7.2.2:
// Cleanly exchanges full map catalogs (Address, Dims, Format, ByteOrder, Factor,
// Offset, Unit, AxisX/Y addresses, Description, Folder) with spreadsheets and scripts.
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package binols

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// MapListEntry representa una definición de mapa portable para intercambio CSV / JSON.
type MapListEntry struct {
	Name        string  `json:"name"`
	AddressHex  string  `json:"address"`
	Rows        int     `json:"rows"`
	Cols        int     `json:"cols"`
	Format      string  `json:"format"`
	ByteOrder   string  `json:"byte_order"`
	Factor      float64 `json:"factor"`
	Offset      float64 `json:"offset"`
	Unit        string  `json:"unit,omitempty"`
	AxisXAddr   string  `json:"axis_x_addr,omitempty"`
	AxisYAddr   string  `json:"axis_y_addr,omitempty"`
	Description string  `json:"description,omitempty"`
	Folder      string  `json:"folder,omitempty"`
}

// MapListDocument es el contenedor JSON de definiciones de mapas (.json).
type MapListDocument struct {
	FormatVersion int            `json:"format_version"`
	EcuName       string         `json:"ecu_name"`
	Maps          []MapListEntry `json:"maps"`
}

func formatValueFormatName(f ValueFormat) string {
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
	case FormatFloat:
		return "FLOAT32"
	case FormatDouble:
		return "FLOAT64"
	default:
		return "UWORD"
	}
}

func inferirCarpetaMapa(c *Characteristic) string {
	if c == nil {
		return "My Maps"
	}
	if strings.HasPrefix(c.NotaOrigen, "folder:") {
		return strings.TrimSpace(strings.TrimPrefix(c.NotaOrigen, "folder:"))
	}
	up := strings.ToUpper(c.Nombre)
	switch {
	case strings.Contains(up, "ZW") || strings.Contains(up, "IGN") || strings.Contains(up, "SPARK"):
		return "Ignition"
	case strings.Contains(up, "LDR") || strings.Contains(up, "BOOST") || strings.Contains(up, "VTG") || strings.Contains(up, "TURBO"):
		return "Boost / Turbo"
	case strings.Contains(up, "LAM") || strings.Contains(up, "FUEL") || strings.Contains(up, "INJ") || strings.Contains(up, "KRKTE") || strings.Contains(up, "SOI"):
		return "Fuel / Injection"
	case strings.Contains(up, "MIOP") || strings.Contains(up, "MIRL") || strings.Contains(up, "TORQ") || strings.Contains(up, "MD") || strings.Contains(up, "PEDAL") || strings.Contains(up, "DW"):
		return "Torque & Driver Wish"
	case strings.Contains(up, "EGR") || strings.Contains(up, "DPF") || strings.Contains(up, "SCR") || strings.Contains(up, "KAT") || strings.Contains(up, "DTC"):
		return "Emissions / Diagnostics"
	case strings.Contains(up, "VMAX") || strings.Contains(up, "NMAX") || strings.Contains(up, "LIM"):
		return "Limiters"
	default:
		return "My Maps"
	}
}

func ecuAMapListEntries(ecu *Ecu, img *MemoryImage) []MapListEntry {
	if ecu == nil {
		return nil
	}
	out := make([]MapListEntry, 0, len(ecu.Caracteristicas))
	for i := range ecu.Caracteristicas {
		c := &ecu.Caracteristicas[i]
		addrStr := ""
		if c.Address != nil {
			a := *c.Address
			if img != nil {
				if off, ok := ecu.ResolverDireccion(img, *c.Address); ok {
					a = off
				}
			}
			addrStr = fmt.Sprintf("0x%06X", a)
		}
		rows, cols := dimsDeMapa(c)
		factor, offset := 1.0, 0.0
		unit := c.Unit
		if cm, ok := ecu.CompuMethods[c.Conversion]; ok {
			if cm.TieneLinear {
				factor = cm.CoeffsLinear[0]
				offset = cm.CoeffsLinear[1]
			}
			if unit == "" {
				unit = cm.Unit
			}
		}
		axX, axY := "", ""
		if c.AxisXAddr != nil {
			axX = fmt.Sprintf("0x%06X", *c.AxisXAddr)
		}
		if c.AxisYAddr != nil {
			axY = fmt.Sprintf("0x%06X", *c.AxisYAddr)
		}
		bo := c.ByteOrder
		if bo == "" {
			bo = "MSB_FIRST"
		}
		out = append(out, MapListEntry{
			Name:        c.Nombre,
			AddressHex:  addrStr,
			Rows:        rows,
			Cols:        cols,
			Format:      formatValueFormatName(c.Format),
			ByteOrder:   bo,
			Factor:      factor,
			Offset:      offset,
			Unit:        unit,
			AxisXAddr:   axX,
			AxisYAddr:   axY,
			Description: c.Descripcion,
			Folder:      inferirCarpetaMapa(c),
		})
	}
	return out
}

func mapListEntriesAEcu(ecuName string, entries []MapListEntry) *Ecu {
	if strings.TrimSpace(ecuName) == "" {
		ecuName = "Imported Map List"
	}
	ecu := &Ecu{
		Nombre:        ecuName,
		CompuMethods:  map[string]CompuMethod{},
		RecordLayouts: map[string]RecordLayout{},
	}
	for idx, e := range entries {
		if strings.TrimSpace(e.Name) == "" {
			continue
		}
		var addrPtr *uint64
		if strings.TrimSpace(e.AddressHex) != "" {
			a := parseHexUint64Flex(e.AddressHex)
			addrPtr = &a
		}
		var axXPtr, axYPtr *uint64
		if strings.TrimSpace(e.AxisXAddr) != "" {
			a := parseHexUint64Flex(e.AxisXAddr)
			axXPtr = &a
		}
		if strings.TrimSpace(e.AxisYAddr) != "" {
			a := parseHexUint64Flex(e.AxisYAddr)
			axYPtr = &a
		}
		fmtVal := ParseValueFormat(e.Format)
		if fmtVal == FormatOtro {
			fmtVal = FormatUWord
		}
		bo := strings.TrimSpace(e.ByteOrder)
		if bo == "" || strings.EqualFold(bo, "LoHi") || strings.EqualFold(bo, "LE") {
			bo = "MSB_FIRST"
		} else if strings.EqualFold(bo, "HiLo") || strings.EqualFold(bo, "BE") {
			bo = "MSB_LAST"
		}
		var dims []int
		if e.Rows > 1 && e.Cols > 1 {
			dims = []int{e.Rows, e.Cols}
		} else if e.Cols > 1 {
			dims = []int{e.Cols}
		} else if e.Rows > 1 {
			dims = []int{e.Rows}
		}
		factor := e.Factor
		if factor == 0 {
			factor = 1.0
		}
		convName := ""
		if math.Abs(factor-1.0) > 1e-9 || math.Abs(e.Offset) > 1e-9 || e.Unit != "" {
			convName = fmt.Sprintf("CM_ML_%d", idx+1)
			ecu.CompuMethods[convName] = CompuMethod{
				Nombre:         convName,
				ConversionType: "LINEAR",
				Unit:           e.Unit,
				CoeffsLinear:   [2]float64{factor, e.Offset},
				TieneLinear:    true,
			}
		}
		nota := ""
		folder := strings.TrimSpace(e.Folder)
		if folder != "" {
			nota = "folder:" + folder
		}
		ecu.Caracteristicas = append(ecu.Caracteristicas, Characteristic{
			Nombre:      strings.TrimSpace(e.Name),
			Descripcion: strings.TrimSpace(e.Description),
			Folder:      folder,
			Address:     addrPtr,
			Format:      fmtVal,
			ByteOrder:   bo,
			Dims:        dims,
			Unit:        strings.TrimSpace(e.Unit),
			Conversion:  convName,
			AxisXAddr:   axXPtr,
			AxisYAddr:   axYPtr,
			NotaOrigen:  nota,
		})
	}
	return ecu
}

// ExportarListaMapasCSV exporta el catálogo completo de definiciones de mapas del ECU en formato CSV estándar.
func ExportarListaMapasCSV(ecu *Ecu, img *MemoryImage) string {
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	_ = w.Write([]string{
		"Name", "Address", "Rows", "Cols", "Format", "ByteOrder",
		"Factor", "Offset", "Unit", "AxisXAddr", "AxisYAddr", "Description", "Folder",
	})
	for _, e := range ecuAMapListEntries(ecu, img) {
		_ = w.Write([]string{
			e.Name,
			e.AddressHex,
			strconv.Itoa(e.Rows),
			strconv.Itoa(e.Cols),
			e.Format,
			e.ByteOrder,
			strconv.FormatFloat(e.Factor, 'g', 10, 64),
			strconv.FormatFloat(e.Offset, 'g', 10, 64),
			e.Unit,
			e.AxisXAddr,
			e.AxisYAddr,
			e.Description,
			e.Folder,
		})
	}
	w.Flush()
	return buf.String()
}

// EsCSVMapPack inspecciona la cabecera de un archivo .csv para distinguir si se trata de un
// Map Pack / lista de mapas (WinOLS, Binols, DAMOS, ECM) frente a un Datalog de telemetría.
func EsCSVMapPack(raw []byte) bool {
	if len(raw) == 0 {
		return false
	}
	sample := raw
	if len(sample) > 8192 {
		sample = sample[:8192]
	}
	txt := decodeWindows1252ToUTF8(sample)
	for _, line := range strings.Split(strings.ReplaceAll(txt, "\r\n", "\n"), "\n") {
		t := strings.TrimSpace(line)
		if t == "" || strings.HasPrefix(t, "#") {
			continue
		}
		delim := detectCSVDelimiter(t)
		r := csv.NewReader(strings.NewReader(t))
		r.Comma = delim
		r.LazyQuotes = true
		cols, err := r.Read()
		if err != nil || len(cols) < 2 {
			continue
		}
		hasAddr, hasNameOrDims := false, false
		for _, c := range cols {
			k := normCSVHeaderKey(c)
			switch k {
			case "address", "addr", "startaddr", "fieldvaluesstartaddr", "adresse", "startadresse", "direccion", "mapaddress", "hexaddress":
				hasAddr = true
			case "name", "idname", "nombre", "bezeichnung", "map", "mapname", "rows", "cols", "columns", "size", "dataorg", "foldername", "folder":
				hasNameOrDims = true
			}
		}
		if hasAddr && hasNameOrDims {
			return true
		}
		// Solo revisar primeras líneas no vacías (cabecera real)
		if len(cols) >= 3 {
			return false
		}
	}
	return false
}

func normCSVHeaderKey(s string) string {
	s = strings.ToLower(strings.TrimSpace(strings.Trim(s, "\"")))
	var sb strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			sb.WriteRune(r)
		}
	}
	return sb.String()
}

func detectCSVDelimiter(headerLine string) rune {
	inQ := false
	cntSemi, cntComma, cntTab := 0, 0, 0
	for i := 0; i < len(headerLine); i++ {
		switch headerLine[i] {
		case '"':
			inQ = !inQ
		case ';':
			if !inQ {
				cntSemi++
			}
		case ',':
			if !inQ {
				cntComma++
			}
		case '\t':
			if !inQ {
				cntTab++
			}
		}
	}
	if cntSemi >= cntComma && cntSemi >= cntTab && cntSemi > 0 {
		return ';'
	}
	if cntTab > cntComma && cntTab > 0 {
		return '\t'
	}
	return ','
}

func parseWinOLSCSVDataOrg(org, signedStr, boStr string) (string, string) {
	u := strings.ToUpper(strings.TrimSpace(org))
	signed := strings.EqualFold(strings.TrimSpace(signedStr), "1") ||
		strings.EqualFold(strings.TrimSpace(signedStr), "true") ||
		strings.EqualFold(strings.TrimSpace(signedStr), "yes") ||
		strings.Contains(u, "SIGN") || strings.HasPrefix(u, "S") && (u == "SBYTE" || u == "SWORD" || u == "SLONG")
	bo := strings.TrimSpace(boStr)
	if bo == "" {
		switch {
		case strings.Contains(u, "HILO") || strings.Contains(u, "MOTOROLA") || strings.Contains(u, "MSB_LAST") || u == "BE":
			bo = "MSB_LAST"
		case strings.Contains(u, "LOHI") || strings.Contains(u, "INTEL") || strings.Contains(u, "MSB_FIRST") || u == "LE":
			bo = "MSB_FIRST"
		}
	}
	switch {
	case strings.Contains(u, "FLOAT64") || strings.Contains(u, "DOUBLE"):
		return "FLOAT64", bo
	case strings.Contains(u, "FLOAT") || strings.Contains(u, "IEEE"):
		return "FLOAT32", bo
	case strings.Contains(u, "32") || strings.Contains(u, "LONG") || strings.Contains(u, "LOHILOHI") || strings.Contains(u, "HILOHILO"):
		if signed {
			return "SLONG", bo
		}
		return "ULONG", bo
	case strings.Contains(u, "8BIT") || u == "EBYTE" || u == "BYTE" || u == "UBYTE" || u == "SBYTE" || u == "1" || u == "8":
		if signed {
			return "SBYTE", bo
		}
		return "UBYTE", bo
	case strings.Contains(u, "16") || strings.Contains(u, "WORD") || u == "ELOHI" || u == "EHILO" || u == "2":
		if signed {
			return "SWORD", bo
		}
		return "UWORD", bo
	}
	return org, bo
}

func parseCSVFloatFlex(s string) (float64, bool) {
	t := strings.TrimSpace(strings.ReplaceAll(s, ",", "."))
	if t == "" {
		return 0, false
	}
	v, err := strconv.ParseFloat(t, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, false
	}
	return v, true
}

func parseCSVDualDims(sz string) (int, int) {
	s := strings.ToLower(strings.TrimSpace(sz))
	s = strings.ReplaceAll(s, "×", "x")
	s = strings.ReplaceAll(s, "*", "x")
	if p := strings.IndexByte(s, 'x'); p > 0 {
		a, err1 := strconv.Atoi(strings.TrimSpace(s[:p]))
		b, err2 := strconv.Atoi(strings.TrimSpace(s[p+1:]))
		if err1 == nil && err2 == nil && a >= 1 && b >= 1 {
			return a, b
		}
	}
	return 0, 0
}

// ImportarListaMapasCSV lee una lista CSV de definiciones de mapas (WinOLS Map Pack CSV con ';' o ',',
// Binols CSV, DAMOS CSV y tabulados) y devuelve un *Ecu listo para cargar o fusionar.
func ImportarListaMapasCSV(csvText, ecuName string) (*Ecu, error) {
	cleanTxt := decodeWindows1252ToUTF8([]byte(csvText))
	cleanTxt = strings.TrimPrefix(cleanTxt, "\uFEFF")
	rawLines := strings.Split(strings.ReplaceAll(cleanTxt, "\r\n", "\n"), "\n")

	// Localizar la línea real de cabecera (saltando líneas vacías o metadatos de comentario)
	hdrLineIdx := -1
	var delim rune = ','
	for i, ln := range rawLines {
		t := strings.TrimSpace(ln)
		if t == "" || strings.HasPrefix(t, "#") {
			continue
		}
		d := detectCSVDelimiter(t)
		rd := csv.NewReader(strings.NewReader(t))
		rd.Comma = d
		rd.LazyQuotes = true
		cols, err := rd.Read()
		if err != nil || len(cols) < 2 {
			continue
		}
		hdrLineIdx = i
		delim = d
		break
	}
	if hdrLineIdx < 0 {
		return nil, fmt.Errorf("el CSV no contiene filas de mapas")
	}

	r := csv.NewReader(strings.NewReader(strings.Join(rawLines[hdrLineIdx:], "\n")))
	r.Comma = delim
	r.FieldsPerRecord = -1
	r.LazyQuotes = true
	rows, err := r.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("CSV de lista de mapas inválido: %w", err)
	}
	if len(rows) < 2 {
		return nil, fmt.Errorf("el CSV no contiene filas de mapas")
	}

	colIdx := map[string]int{}
	for i, h := range rows[0] {
		k := normCSVHeaderKey(h)
		if k != "" {
			if _, exists := colIdx[k]; !exists {
				colIdx[k] = i
			}
		}
	}
	getCol := func(row []string, keys ...string) string {
		for _, k := range keys {
			if idx, ok := colIdx[k]; ok && idx < len(row) {
				v := strings.TrimSpace(row[idx])
				if v != "" {
					return v
				}
			}
		}
		return ""
	}

	var entries []MapListEntry
	for _, row := range rows[1:] {
		idNm := getCol(row, "idname", "id", "symbol", "ident", "shortname")
		fullNm := getCol(row, "name", "nombre", "bezeichnung", "mapname", "map")
		desc := getCol(row, "description", "desc", "descripcion", "comment", "kommentar")
		nm := fullNm
		if idNm != "" {
			nm = idNm
			if desc == "" && fullNm != "" && !strings.EqualFold(fullNm, idNm) {
				desc = fullNm
			}
		}
		addrStr := getCol(row, "address", "addr", "startaddr", "fieldvaluesstartaddr", "adresse", "startadresse", "direccion", "mapaddress", "hexaddress", "offsethex")
		if nm == "" && addrStr == "" {
			continue
		}
		if nm == "" {
			nm = "Map_" + addrStr
		}
		// Limpiar prefijo '$' estilo WinOLS en direcciones hex (ej. $1A240 -> 0x1A240)
		addrClean := strings.TrimSpace(addrStr)
		if strings.HasPrefix(addrClean, "$") {
			addrClean = "0x" + addrClean[1:]
		}

		rowsN, _ := strconv.Atoi(getCol(row, "rows", "filas", "ysize", "nrows", "y"))
		colsN, _ := strconv.Atoi(getCol(row, "cols", "columns", "columnas", "xsize", "ncols", "x"))
		if rowsN < 1 && colsN < 1 {
			if a, b := parseCSVDualDims(getCol(row, "size", "dims", "dimensions", "dimension", "groesse")); a > 0 && b > 0 {
				colsN, rowsN = a, b
			}
		}
		if rowsN < 1 {
			rowsN = 1
		}
		if colsN < 1 {
			colsN = 1
		}

		fac, okF := parseCSVFloatFlex(getCol(row, "factor", "fieldvaluesfactor", "faktor", "zfactor", "mult"))
		if !okF || fac == 0 {
			fac = 1.0
		}
		off, _ := parseCSVFloatFlex(getCol(row, "offset", "fieldvaluesoffset", "zoffset"))

		rawOrg := getCol(row, "format", "dataorg", "type", "formato", "valuetype", "org", "organization", "datatype")
		rawSigned := getCol(row, "bsigned", "signed", "sign")
		rawBO := getCol(row, "byteorder", "endian", "order")
		fmtNorm, boNorm := parseWinOLSCSVDataOrg(rawOrg, rawSigned, rawBO)

		axX := strings.TrimPrefix(getCol(row, "axisxaddr", "axisxdataaddr", "xaxisaddr", "xaddr", "axisxstartaddr"), "$")
		axY := strings.TrimPrefix(getCol(row, "axisyaddr", "axisydataaddr", "yaxisaddr", "yaddr", "axisystartaddr"), "$")

		entries = append(entries, MapListEntry{
			Name:        nm,
			AddressHex:  addrClean,
			Rows:        rowsN,
			Cols:        colsN,
			Format:      fmtNorm,
			ByteOrder:   boNorm,
			Factor:      fac,
			Offset:      off,
			Unit:        getCol(row, "unit", "fieldvaluesunit", "unidad", "einheit", "zunit"),
			AxisXAddr:   axX,
			AxisYAddr:   axY,
			Description: desc,
			Folder:      getCol(row, "folder", "foldername", "carpeta", "category", "group", "gruppe", "ordner"),
		})
	}
	if len(entries) == 0 {
		return nil, fmt.Errorf("no se encontraron definiciones de mapas válidas en el CSV")
	}
	return mapListEntriesAEcu(ecuName, entries), nil
}

// ExportarListaMapasJSON exporta las definiciones de mapas en formato JSON estructurado.
func ExportarListaMapasJSON(ecu *Ecu, img *MemoryImage) ([]byte, error) {
	if ecu == nil {
		return nil, fmt.Errorf("ECU nulo")
	}
	doc := MapListDocument{
		FormatVersion: 1,
		EcuName:       ecu.Nombre,
		Maps:          ecuAMapListEntries(ecu, img),
	}
	return json.MarshalIndent(doc, "", "  ")
}

// ImportarListaMapasJSON importa un archivo JSON de lista de mapas (MapListDocument o array plano []MapListEntry).
func ImportarListaMapasJSON(raw []byte) (*Ecu, error) {
	var doc MapListDocument
	if err := json.Unmarshal(raw, &doc); err == nil && len(doc.Maps) > 0 {
		return mapListEntriesAEcu(doc.EcuName, doc.Maps), nil
	}
	var arr []MapListEntry
	if err := json.Unmarshal(raw, &arr); err == nil && len(arr) > 0 {
		return mapListEntriesAEcu("Imported JSON Maps", arr), nil
	}
	return nil, fmt.Errorf("JSON de lista de mapas inválido o vacío")
}
