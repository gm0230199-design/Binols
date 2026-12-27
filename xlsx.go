// Native OOXML Excel (.xlsx) exporter for binols.
// Generates multi-sheet .xlsx workbooks (Summary, Maps, Active Map, Diff)
// using only Go's standard library (archive/zip + encoding/xml, zero deps).
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package binols

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const maxXLSXDiffRows = 10000

type xlsxSheet struct {
	Name string
	Rows [][]xlsxCell
}

type xlsxCell struct {
	Str   string
	Num   float64
	IsNum bool
	Bold  bool
}

func cellStr(s string) xlsxCell  { return xlsxCell{Str: sanitizeXMLText(s)} }
func cellHdr(s string) xlsxCell  { return xlsxCell{Str: sanitizeXMLText(s), Bold: true} }
func cellNum(v float64) xlsxCell {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return cellStr(fmt.Sprintf("%v", v))
	}
	return xlsxCell{Num: v, IsNum: true}
}

func sanitizeXMLText(s string) string {
	var sb strings.Builder
	sb.Grow(len(s))
	for _, r := range s {
		if r == 0x09 || r == 0x0A || r == 0x0D || (r >= 0x20 && r <= 0xD7FF) || (r >= 0xE000 && r <= 0xFFFD) || (r >= 0x10000 && r <= 0x10FFFF) {
			sb.WriteRune(r)
		}
	}
	return sb.String()
}

func colLetter(idx int) string {
	var b []byte
	for idx >= 0 {
		b = append(b, byte('A'+(idx%26)))
		idx = idx/26 - 1
	}
	for i, j := 0, len(b)-1; i < j; i, j = i+1, j-1 {
		b[i], b[j] = b[j], b[i]
	}
	return string(b)
}

func xmlEsc(s string) string {
	var buf bytes.Buffer
	_ = xml.EscapeText(&buf, []byte(s))
	return buf.String()
}

func renderWorksheetXML(rows [][]xlsxCell) []byte {
	var sb strings.Builder
	sb.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`)
	sb.WriteString(`<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData>`)
	for rIdx, row := range rows {
		rNum := rIdx + 1
		fmt.Fprintf(&sb, `<row r="%d">`, rNum)
		for cIdx, c := range row {
			ref := colLetter(cIdx) + strconv.Itoa(rNum)
			styleAttr := ""
			if c.Bold {
				styleAttr = ` s="1"`
			}
			if c.IsNum {
				fmt.Fprintf(&sb, `<c r="%s"%s><v>%s</v></c>`, ref, styleAttr, strconv.FormatFloat(c.Num, 'g', -1, 64))
			} else {
				fmt.Fprintf(&sb, `<c r="%s"%s t="inlineStr"><is><t xml:space="preserve">%s</t></is></c>`, ref, styleAttr, xmlEsc(c.Str))
			}
		}
		sb.WriteString(`</row>`)
	}
	sb.WriteString(`</sheetData></worksheet>`)
	return []byte(sb.String())
}

// GenerarXLSXBytes construye un libro Excel (.xlsx) en memoria con las hojas
// Resumen, Mapas y, si hay datos disponibles, Mapa_Activo y Diff.
func GenerarXLSXBytes(ecu *Ecu, img *MemoryImage, orig []byte, selIdx int, defPath, binPath string) ([]byte, error) {
	if ecu == nil && img == nil {
		return nil, fmt.Errorf("no hay definición ECU ni imagen binaria cargada para exportar")
	}

	var sheets []xlsxSheet

	// 1. Hoja Resumen
	resRows := [][]xlsxCell{
		{cellHdr("Campo"), cellHdr("Valor")},
		{cellStr("Generador"), cellStr("binols 7.2.2 (Go puro, OOXML nativo)")},
	}
	if defPath != "" {
		resRows = append(resRows, []xlsxCell{cellStr("Archivo definición"), cellStr(filepath.Base(defPath))})
	}
	if binPath != "" {
		resRows = append(resRows, []xlsxCell{cellStr("Archivo binario"), cellStr(filepath.Base(binPath))})
	}
	if ecu != nil {
		resRows = append(resRows,
			[]xlsxCell{cellStr("ECU"), cellStr(ecu.Nombre)},
			[]xlsxCell{cellStr("Características / Mapas"), cellNum(float64(len(ecu.Caracteristicas)))},
			[]xlsxCell{cellStr("Segmentos"), cellNum(float64(len(ecu.Segmentos)))},
		)
	}
	if img != nil {
		resRows = append(resRows, []xlsxCell{cellStr("Tamaño binario (bytes)"), cellNum(float64(img.TotalBytes()))})
	}

	// Calcular Diff si hay imagen y respaldo original
	var diffRows [][]xlsxCell
	totalDiff := 0
	if img != nil && len(orig) > 0 {
		cur := img.ABin()
		n := len(cur)
		if len(orig) < n {
			n = len(orig)
		}
		for i := 0; i < n; i++ {
			if cur[i] != orig[i] {
				totalDiff++
				if len(diffRows) < maxXLSXDiffRows {
					diffRows = append(diffRows, []xlsxCell{
						cellStr(fmt.Sprintf("0x%08X", i)),
						cellStr(fmt.Sprintf("0x%02X", orig[i])),
						cellNum(float64(orig[i])),
						cellStr(fmt.Sprintf("0x%02X", cur[i])),
						cellNum(float64(cur[i])),
						cellNum(float64(int(cur[i]) - int(orig[i]))),
					})
				}
			}
		}
		resRows = append(resRows, []xlsxCell{cellStr("Bytes modificados (Diff)"), cellNum(float64(totalDiff))})
	}
	sheets = append(sheets, xlsxSheet{Name: "Resumen", Rows: resRows})

	// 2. Hoja Mapas
	if ecu != nil {
		mapRows := [][]xlsxCell{
			{cellHdr("Categoria"), cellHdr("Nombre"), cellHdr("Tipo"), cellHdr("Dims"), cellHdr("Direccion"), cellHdr("ByteOrder"), cellHdr("Valor_Crudo"), cellHdr("Valor_Fisico"), cellHdr("Unidad")},
		}
		for _, c := range ecu.Caracteristicas {
			dirStr := "-"
			rawCell := cellStr("")
			physCell := cellStr("")
			unit := c.Unit
			var cm *CompuMethod
			if c.Conversion != "" && ecu.CompuMethods != nil {
				if m, ok := ecu.CompuMethods[c.Conversion]; ok {
					cmCopy := m
					cm = &cmCopy
					if unit == "" && cm.Unit != "" {
						unit = cm.Unit
					}
				}
			}
			if c.Address != nil {
				dirStr = fmt.Sprintf("0x%X", *c.Address)
				if img != nil {
					if off, okR := ecu.ResolverDireccion(img, *c.Address); okR {
						if v, err := LeerValor(img, off, c.Format, c.ByteOrder, c.Format.Tamano()); err == nil {
							if f, errF := strconv.ParseFloat(v.String(), 64); errF == nil {
								rawCell = cellNum(f)
								if cm != nil {
									physCell = cellNum(cm.AValorFisico(f))
								} else {
									physCell = cellNum(f)
								}
							} else {
								rawCell = cellStr(v.String())
								physCell = rawCell
							}
						}
					}
				}
			}
			dims := "1x1"
			if len(c.Dims) == 1 && c.Dims[0] > 0 {
				dims = fmt.Sprintf("1x%d", c.Dims[0])
			} else if len(c.Dims) >= 2 && c.Dims[0] > 0 && c.Dims[1] > 0 {
				dims = fmt.Sprintf("%dx%d", c.Dims[0], c.Dims[1])
			}
			catInfo := ClasificarMapa(c)
			mapRows = append(mapRows, []xlsxCell{
				cellStr(catInfo.Tag + " - " + catInfo.Nombre),
				cellStr(c.Nombre),
				cellStr(c.Format.Nombre()),
				cellStr(dims),
				cellStr(dirStr),
				cellStr(c.ByteOrder),
				rawCell,
				physCell,
				cellStr(unit),
			})
		}
		sheets = append(sheets, xlsxSheet{Name: "Mapas", Rows: mapRows})
	}

	// 3. Hoja Mapa_Activo (con conversión física CompuMethod y ejes reales si existen)
	if ecu != nil && img != nil && selIdx >= 0 && selIdx < len(ecu.Caracteristicas) {
		c := ecu.Caracteristicas[selIdx]
		if c.Address != nil {
			if off, okR := ecu.ResolverDireccion(img, *c.Address); okR {
				filas, cols := 1, 1
				if len(c.Dims) == 1 && c.Dims[0] > 0 {
					cols = c.Dims[0]
				} else if len(c.Dims) >= 2 && c.Dims[0] > 0 && c.Dims[1] > 0 {
					filas, cols = c.Dims[0], c.Dims[1]
				}
				if filas > 256 {
					filas = 256
				}
				if cols > 256 {
					cols = 256
				}
				elemSz := c.Format.Tamano()
				if elemSz <= 0 {
					elemSz = 1
				}
				var cm *CompuMethod
				unit := c.Unit
				if c.Conversion != "" && ecu.CompuMethods != nil {
					if m, ok := ecu.CompuMethods[c.Conversion]; ok {
						cmCopy := m
						cm = &cmCopy
						if unit == "" && cm.Unit != "" {
							unit = cm.Unit
						}
					}
				}
				// Buscar ejes X (cols) e Y (filas) con puntos definidos
				var xPts, yPts []float64
				for _, ax := range ecu.Ejes {
					if len(xPts) == 0 && cols > 1 && len(ax.Points) == cols {
						xPts = ax.Points
					} else if len(yPts) == 0 && filas > 1 && len(ax.Points) == filas {
						yPts = ax.Points
					}
				}
				mRows := [][]xlsxCell{
					{cellHdr("Mapa"), cellStr(c.Nombre), cellHdr("Direccion"), cellStr(fmt.Sprintf("0x%X", *c.Address)), cellHdr("Tipo"), cellStr(c.Format.Nombre()), cellHdr("Unidad"), cellStr(unit)},
				}
				hdr := make([]xlsxCell, cols+1)
				hdr[0] = cellHdr("Y\\X")
				for j := 0; j < cols; j++ {
					if j < len(xPts) {
						hdr[j+1] = cellNum(xPts[j])
					} else {
						hdr[j+1] = cellHdr(fmt.Sprintf("C%02d", j))
					}
				}
				mRows = append(mRows, hdr)
				for i := 0; i < filas; i++ {
					r := make([]xlsxCell, cols+1)
					if i < len(yPts) {
						r[0] = cellNum(yPts[i])
					} else {
						r[0] = cellHdr(fmt.Sprintf("F%02d", i))
					}
					for j := 0; j < cols; j++ {
						cellOff := off + uint64((i*cols+j)*elemSz)
						if v, err := LeerValor(img, cellOff, c.Format, c.ByteOrder, elemSz); err == nil {
							if f, errF := strconv.ParseFloat(v.String(), 64); errF == nil {
								if cm != nil {
									f = cm.AValorFisico(f)
								}
								r[j+1] = cellNum(f)
							} else {
								r[j+1] = cellStr(v.String())
							}
						} else {
							r[j+1] = cellStr("-")
						}
					}
					mRows = append(mRows, r)
				}
				sheets = append(sheets, xlsxSheet{Name: "Mapa_Activo", Rows: mRows})
			}
		}
	}

	// 4. Hoja Diff (si hubo diferencias)
	if len(diffRows) > 0 {
		hdr := [][]xlsxCell{
			{cellHdr("Offset"), cellHdr("Orig_Hex"), cellHdr("Orig_Dec"), cellHdr("Mod_Hex"), cellHdr("Mod_Dec"), cellHdr("Delta")},
		}
		sheets = append(sheets, xlsxSheet{Name: "Diff", Rows: append(hdr, diffRows...)})
	}

	// Empaquetar ZIP OOXML
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)

	writeEntry := func(name string, content []byte) error {
		w, err := zw.Create(name)
		if err != nil {
			return err
		}
		_, err = w.Write(content)
		return err
	}

	// [Content_Types].xml
	var ct strings.Builder
	ct.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`)
	ct.WriteString(`<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">`)
	ct.WriteString(`<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>`)
	ct.WriteString(`<Default Extension="xml" ContentType="application/xml"/>`)
	ct.WriteString(`<Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/>`)
	ct.WriteString(`<Override PartName="/xl/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.styles+xml"/>`)
	for i := range sheets {
		fmt.Fprintf(&ct, `<Override PartName="/xl/worksheets/sheet%d.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>`, i+1)
	}
	ct.WriteString(`</Types>`)
	if err := writeEntry("[Content_Types].xml", []byte(ct.String())); err != nil {
		return nil, err
	}

	// _rels/.rels
	rels := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
		`<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
		`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/>` +
		`</Relationships>`
	if err := writeEntry("_rels/.rels", []byte(rels)); err != nil {
		return nil, err
	}

	// xl/workbook.xml & xl/_rels/workbook.xml.rels
	var wb, wbrels strings.Builder
	wb.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`)
	wb.WriteString(`<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets>`)
	wbrels.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`)
	wbrels.WriteString(`<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">`)
	for i, s := range sheets {
		id := i + 1
		fmt.Fprintf(&wb, `<sheet name="%s" sheetId="%d" r:id="rId%d"/>`, xmlEsc(s.Name), id, id)
		fmt.Fprintf(&wbrels, `<Relationship Id="rId%d" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet%d.xml"/>`, id, id)
	}
	styleRid := len(sheets) + 1
	fmt.Fprintf(&wbrels, `<Relationship Id="rId%d" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/>`, styleRid)
	wb.WriteString(`</sheets></workbook>`)
	wbrels.WriteString(`</Relationships>`)
	if err := writeEntry("xl/workbook.xml", []byte(wb.String())); err != nil {
		return nil, err
	}
	if err := writeEntry("xl/_rels/workbook.xml.rels", []byte(wbrels.String())); err != nil {
		return nil, err
	}

	// xl/styles.xml (estilo 0: normal, estilo 1: cabecera negrita)
	styles := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
		`<styleSheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">` +
		`<fonts count="2"><font><sz val="11"/><name val="Calibri"/></font><font><b/><sz val="11"/><name val="Calibri"/></font></fonts>` +
		`<fills count="2"><fill><patternFill patternType="none"/></fill><fill><patternFill patternType="gray125"/></fill></fills>` +
		`<borders count="1"><border><left/><right/><top/><bottom/><diagonal/></border></borders>` +
		`<cellStyleXfs count="1"><xf numFmtId="0" fontId="0" fillId="0" borderId="0"/></cellStyleXfs>` +
		`<cellXfs count="2"><xf numFmtId="0" fontId="0" fillId="0" borderId="0" xfId="0"/><xf numFmtId="0" fontId="1" fillId="0" borderId="0" xfId="0" applyFont="1"/></cellXfs>` +
		`</styleSheet>`
	if err := writeEntry("xl/styles.xml", []byte(styles)); err != nil {
		return nil, err
	}

	for i, s := range sheets {
		if err := writeEntry(fmt.Sprintf("xl/worksheets/sheet%d.xml", i+1), renderWorksheetXML(s.Rows)); err != nil {
			return nil, err
		}
	}

	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// ExportarXLSX genera y escribe de forma atómica un archivo .xlsx en disco.
func ExportarXLSX(ruta string, ecu *Ecu, img *MemoryImage, orig []byte, selIdx int, defPath, binPath string) error {
	data, err := GenerarXLSXBytes(ecu, img, orig, selIdx, defPath, binPath)
	if err != nil {
		return err
	}
	tmp := ruta + ".tmp"
	if err := os.WriteFile(tmp, data, 0644); err != nil {
		return err
	}
	if err := os.Rename(tmp, ruta); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}
