package binols

import (
	"fmt"
	"strings"
)

// CeldaInforme representa una celda de un informe de mapa.
type CeldaInforme struct {
	Direccion uint64
	Bruto     uint64
	Fisico    *float64
}

// InformeMapa contiene los datos para exportar un mapa en texto, CSV o HTML.
type InformeMapa struct {
	Ecu       string
	Mapa      string
	Direccion uint64
	Filas     int
	Columnas  int
	Celdas    []CeldaInforme
	Checksums []string
	Nota      string
}

// InformeDeMapa construye el informe leyendo filas*columnas bytes desde direccion.
func InformeDeMapa(img *MemoryImage, ecu *Ecu, mapa string, direccion uint64, filas, columnas int) InformeMapa {
	inf := InformeMapa{
		Ecu:       ecu.Nombre,
		Mapa:      mapa,
		Direccion: direccion,
		Filas:     filas,
		Columnas:  columnas,
	}
	ch := ecu.Characteristic(mapa)
	factor := 1.0
	offset := 0.0
	conv := ""
	if ch != nil {
		conv = ch.Conversion
		coef := CoeficientesDe(conv)
		if len(coef) >= 1 {
			factor = coef[0]
		}
		if len(coef) >= 2 {
			offset = coef[1]
		}
	}
	total := filas * columnas
	if total < 0 {
		total = 0
	}
	inf.Celdas = make([]CeldaInforme, 0, total)
	for i := 0; i < total; i++ {
		addr := direccion + uint64(i)
		var bruto uint64
		if b, err := img.Read(addr, 1); err == nil && len(b) > 0 {
			bruto = uint64(b[0])
		}
		fis, ok := ValorFisico(float64(bruto), conv)
		if !ok {
			fis = float64(bruto)*factor + offset
		}
		fv := fis
		inf.Celdas = append(inf.Celdas, CeldaInforme{
			Direccion: addr,
			Bruto:     bruto,
			Fisico:    &fv,
		})
	}
	return inf
}

// InformeACSV serializa el informe en formato CSV.
func InformeACSV(inf *InformeMapa) string {
	var sb strings.Builder
	sb.WriteString("direccion,fila,columna,bruto,fisico\n")
	cols := inf.Columnas
	if cols < 1 {
		cols = 1
	}
	for i, c := range inf.Celdas {
		fila := i / cols
		col := i % cols
		fis := ""
		if c.Fisico != nil {
			fis = fmt.Sprintf("%.6f", *c.Fisico)
		}
		fmt.Fprintf(&sb, "%X,%d,%d,%d,%s\n", c.Direccion, fila, col, c.Bruto, fis)
	}
	return sb.String()
}

func escapeHTMLInforme(t string) string {
	r := strings.ReplaceAll(t, "&", "&amp;")
	r = strings.ReplaceAll(r, "<", "&lt;")
	r = strings.ReplaceAll(r, ">", "&gt;")
	return r
}

// InformeAHTML serializa el informe en HTML imprimible.
func InformeAHTML(inf *InformeMapa) string {
	var sb strings.Builder
	sb.WriteString("<!DOCTYPE html>\n<html lang=\"es\">\n<head>\n<meta charset=\"utf-8\">\n")
	fmt.Fprintf(&sb, "<title>Informe %s - %s</title>\n", escapeHTMLInforme(inf.Mapa), escapeHTMLInforme(inf.Ecu))
	sb.WriteString("<style>\n" +
		"body{font-family:system-ui,Segoe UI,sans-serif;margin:24px;color:#111}\n" +
		"h1{font-size:20px;margin:0 0 4px}\n" +
		".meta{color:#555;font-size:13px;margin-bottom:16px}\n" +
		"table{border-collapse:collapse;font-size:12px}\n" +
		"td,th{border:1px solid #bbb;padding:2px 6px;text-align:right}\n" +
		"th{background:#eee}\n" +
		".dir{color:#777}\n" +
		"@media print{body{margin:10mm}}\n" +
		"</style>\n</head>\n<body>\n")
	fmt.Fprintf(&sb, "<h1>%s</h1>\n", escapeHTMLInforme(inf.Mapa))
	fmt.Fprintf(&sb, "<div class=\"meta\">ECU: %s &middot; Direccion: %X &middot; %dx%d celdas</div>\n",
		escapeHTMLInforme(inf.Ecu), inf.Direccion, inf.Filas, inf.Columnas)
	if len(inf.Checksums) > 0 {
		sb.WriteString("<p><b>Checksums:</b> ")
		for i, c := range inf.Checksums {
			if i > 0 {
				sb.WriteString(" &middot; ")
			}
			sb.WriteString(escapeHTMLInforme(c))
		}
		sb.WriteString("</p>\n")
	}
	if inf.Nota != "" {
		fmt.Fprintf(&sb, "<p><b>Nota:</b> %s</p>\n", escapeHTMLInforme(inf.Nota))
	}
	sb.WriteString("<table>\n<tr><th>Fila</th><th>Col</th><th>Dir</th><th>Bruto</th><th>Fisico</th></tr>\n")
	cols := inf.Columnas
	if cols < 1 {
		cols = 1
	}
	for i, c := range inf.Celdas {
		fila := i / cols
		col := i % cols
		fis := ""
		if c.Fisico != nil {
			fis = fmt.Sprintf("%.4f", *c.Fisico)
		}
		fmt.Fprintf(&sb, "<tr><td>%d</td><td>%d</td><td class=\"dir\">%X</td><td>%d</td><td>%s</td></tr>\n",
			fila, col, c.Direccion, c.Bruto, fis)
	}
	sb.WriteString("</table>\n</body>\n</html>\n")
	return sb.String()
}

// InformeATexto serializa el informe en texto plano.
func InformeATexto(inf *InformeMapa) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "Informe de mapa: %s\nECU: %s\nDireccion: %X\n", inf.Mapa, inf.Ecu, inf.Direccion)
	fmt.Fprintf(&sb, "%dx%d celdas\n\n", inf.Filas, inf.Columnas)
	sb.WriteString("fila  col  dir    bruto   fisico\n")
	cols := inf.Columnas
	if cols < 1 {
		cols = 1
	}
	for i, c := range inf.Celdas {
		fila := i / cols
		col := i % cols
		fis := "-"
		if c.Fisico != nil {
			fis = fmt.Sprintf("%.4f", *c.Fisico)
		}
		fmt.Fprintf(&sb, "%4d  %3d  %5X  %6d  %s\n", fila, col, c.Direccion, c.Bruto, fis)
	}
	if len(inf.Checksums) > 0 {
		fmt.Fprintf(&sb, "\nChecksums: %s\n", strings.Join(inf.Checksums, ", "))
	}
	return sb.String()
}
