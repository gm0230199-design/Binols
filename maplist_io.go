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
		if strings.TrimSpace(e.Folder) != "" {
			nota = "folder:" + strings.TrimSpace(e.Folder)
		}
		ecu.Caracteristicas = append(ecu.Caracteristicas, Characteristic{
			Nombre:      strings.TrimSpace(e.Name),
			Descripcion: strings.TrimSpace(e.Description),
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

// ImportarListaMapasCSV lee una lista CSV de definiciones de mapas y devuelve un *Ecu listo para cargar o fusionar.
func ImportarListaMapasCSV(csvText, ecuName string) (*Ecu, error) {
	r := csv.NewReader(strings.NewReader(strings.TrimPrefix(csvText, "\uFEFF")))
	r.FieldsPerRecord = -1
	rows, err := r.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("CSV de lista de mapas inválido: %w", err)
	}
	if len(rows) < 2 {
		return nil, fmt.Errorf("el CSV no contiene filas de mapas")
	}
	colIdx := map[string]int{}
	for i, h := range rows[0] {
		colIdx[strings.ToLower(strings.TrimSpace(h))] = i
	}
	getCol := func(row []string, keys ...string) string {
		for _, k := range keys {
			if idx, ok := colIdx[k]; ok && idx < len(row) {
				return strings.TrimSpace(row[idx])
			}
		}
		return ""
	}

	var entries []MapListEntry
	for _, row := range rows[1:] {
		nm := getCol(row, "name", "nombre", "id", "map")
		if nm == "" {
			continue
		}
		rowsN, _ := strconv.Atoi(getCol(row, "rows", "filas"))
		colsN, _ := strconv.Atoi(getCol(row, "cols", "columns", "columnas"))
		if rowsN < 1 {
			rowsN = 1
		}
		if colsN < 1 {
			colsN = 1
		}
		fac, errF := strconv.ParseFloat(getCol(row, "factor"), 64)
		if errF != nil || fac == 0 {
			fac = 1.0
		}
		off, _ := strconv.ParseFloat(getCol(row, "offset"), 64)
		entries = append(entries, MapListEntry{
			Name:        nm,
			AddressHex:  getCol(row, "address", "addr", "direccion"),
			Rows:        rowsN,
			Cols:        colsN,
			Format:      getCol(row, "format", "type", "formato"),
			ByteOrder:   getCol(row, "byteorder", "byte_order", "endian"),
			Factor:      fac,
			Offset:      off,
			Unit:        getCol(row, "unit", "unidad"),
			AxisXAddr:   getCol(row, "axisxaddr", "axis_x_addr"),
			AxisYAddr:   getCol(row, "axisyaddr", "axis_y_addr"),
			Description: getCol(row, "description", "desc", "descripcion"),
			Folder:      getCol(row, "folder", "carpeta", "category"),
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
