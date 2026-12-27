package binols

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGenerarYExportarXLSX(t *testing.T) {
	addr := uint64(0x10)
	ecu := &Ecu{
		Nombre: "ECU_Test_<>&",
		CompuMethods: map[string]CompuMethod{
			"CM_BOOST": {
				Nombre:         "CM_BOOST",
				ConversionType: "LINEAR",
				Unit:           "bar",
				CoeffsLinear:   [2]float64{0.1, 0},
				TieneLinear:    true,
			},
		},
		Ejes: []Axis{
			{Nombre: "RPM", Points: []float64{1000, 2000}},
			{Nombre: "LOAD", Points: []float64{20, 80}},
		},
		Caracteristicas: []Characteristic{
			{
				Nombre:     "Boost_Map",
				Address:    &addr,
				Format:     FormatUWord,
				ByteOrder:  "MSB_FIRST",
				Dims:       []int{2, 2},
				Conversion: "CM_BOOST",
				Unit:       "mbar",
			},
		},
	}

	orig := make([]byte, 64)
	mod := make([]byte, 64)
	// Mapa 2x2 u16 LE en offset 0x10: 1000, 1200, 1400, 1600
	vals := []uint16{1000, 1200, 1400, 1600}
	for i, v := range vals {
		orig[0x10+i*2] = byte(v & 0xFF)
		orig[0x10+i*2+1] = byte(v >> 8)
		mod[0x10+i*2] = byte((v + 50) & 0xFF)
		mod[0x10+i*2+1] = byte((v + 50) >> 8)
	}
	img := &MemoryImage{Segmentos: []Segmento{{Inicio: 0, Bytes: mod}}}

	raw, err := GenerarXLSXBytes(ecu, img, orig, 0, "demo.a2l", "demo.bin")
	if err != nil {
		t.Fatalf("GenerarXLSXBytes falló: %v", err)
	}

	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatalf("XLSX no es ZIP válido: %v", err)
	}

	entries := map[string]string{}
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatalf("Error abriendo %s: %v", f.Name, err)
		}
		b, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			t.Fatalf("Error leyendo %s: %v", f.Name, err)
		}
		// Validar XML bien formado en cada entrada
		dec := xml.NewDecoder(bytes.NewReader(b))
		for {
			_, err := dec.Token()
			if err == io.EOF {
				break
			}
			if err != nil {
				t.Fatalf("XML inválido en %s: %v", f.Name, err)
			}
		}
		entries[f.Name] = string(b)
	}

	required := []string{
		"[Content_Types].xml",
		"_rels/.rels",
		"xl/workbook.xml",
		"xl/_rels/workbook.xml.rels",
		"xl/styles.xml",
		"xl/worksheets/sheet1.xml", // Resumen
		"xl/worksheets/sheet2.xml", // Mapas
		"xl/worksheets/sheet3.xml", // Mapa_Activo
		"xl/worksheets/sheet4.xml", // Diff
	}
	for _, req := range required {
		if _, ok := entries[req]; !ok {
			t.Errorf("Falta entrada OOXML requerida: %s", req)
		}
	}

	if !strings.Contains(entries["xl/workbook.xml"], `name="Resumen"`) ||
		!strings.Contains(entries["xl/workbook.xml"], `name="Mapas"`) ||
		!strings.Contains(entries["xl/workbook.xml"], `name="Mapa_Activo"`) ||
		!strings.Contains(entries["xl/workbook.xml"], `name="Diff"`) {
		t.Errorf("workbook.xml no contiene las 4 hojas esperadas: %s", entries["xl/workbook.xml"])
	}
	if !strings.Contains(entries["xl/worksheets/sheet3.xml"], ">105<") {
		t.Errorf("Hoja Mapa_Activo no contiene valor fisico convertido 105 (1050*0.1): %s", entries["xl/worksheets/sheet3.xml"])
	}
	if !strings.Contains(entries["xl/worksheets/sheet3.xml"], ">2000<") || !strings.Contains(entries["xl/worksheets/sheet3.xml"], ">80<") {
		t.Errorf("Hoja Mapa_Activo no contiene cabeceras de ejes reales (2000 / 80)")
	}
	if !strings.Contains(entries["xl/worksheets/sheet4.xml"], "0x00000010") {
		t.Errorf("Hoja Diff no contiene offset 0x00000010")
	}

	// Probar ExportarXLSX atómico en disco
	tmpDir := t.TempDir()
	dst := filepath.Join(tmpDir, "out.xlsx")
	if err := ExportarXLSX(dst, ecu, img, orig, 0, "demo.a2l", "demo.bin"); err != nil {
		t.Fatalf("ExportarXLSX falló: %v", err)
	}
	fi, err := os.Stat(dst)
	if err != nil || fi.Size() == 0 {
		t.Fatalf("Archivo .xlsx no generado correctamente")
	}
}
