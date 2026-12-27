// Global Executive Project Tune Report generator (Stock vs Modified HTML printable to PDF)
// for Binols 7.2.2: extends informe.go + project_metrics.go with vehicle/ECU metadata,
// SHA-256 / CRC32 / CVN / 8-bit Sum, checksum status, and physical Min/Max/Avg/Δ% summary
// across every modified map in the project.
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package binols

import (
	"fmt"
	"math"
	"strings"
	"time"
)

// TuneMapSummary resume la variación física Stock vs Modificado de un mapa del proyecto.
type TuneMapSummary struct {
	Name          string
	Folder        string
	Addr          uint64
	Rows          int
	Cols          int
	Unit          string
	TouchedCells  int
	TotalCells    int
	OrigMin       float64
	OrigMax       float64
	OrigAvg       float64
	ModMin        float64
	ModMax        float64
	ModAvg        float64
	AvgDelta      float64
	MaxAbsDeltaPc float64
}

// TuneReportData consolida toda la auditoría ejecutiva de un proyecto calibrado.
type TuneReportData struct {
	ProjectName   string
	ActiveVersion string
	GeneratedAt   string
	Metadata      ProyectoMetadata
	OrigSHA256    string
	ModSHA256     string
	Metrics       MetricasBinario
	ChecksumOK    int
	ChecksumDiff  int
	TotalMaps     int
	ModifiedMaps  []TuneMapSummary
}

// ConstruirTuneReportData calcula métricas binarias, estado de checksums y tabla física Stock vs Mod
// de todos los mapas modificados del proyecto.
func ConstruirTuneReportData(proy *ProyectoBinols, orig, mod []byte, base uint64, ecu *Ecu) TuneReportData {
	rep := TuneReportData{
		ProjectName:   "Binols Calibration Report",
		ActiveVersion: "Modified",
		GeneratedAt:   time.Now().Format("2006-01-02 15:04:05"),
		OrigSHA256:    sha256HexBytes(orig),
		ModSHA256:     sha256HexBytes(mod),
		Metrics:       CalcularMetricasBinario(orig, mod),
	}
	if proy != nil {
		if proy.Name != "" {
			rep.ProjectName = proy.Name
		}
		rep.Metadata = proy.Metadata
		if proy.ActiveVersion >= 0 && proy.ActiveVersion < len(proy.Versions) {
			rep.ActiveVersion = proy.Versions[proy.ActiveVersion].Name
		}
	}

	if len(orig) == 0 || len(mod) == 0 {
		return rep
	}
	imgOrig := &MemoryImage{Segmentos: []Segmento{{Inicio: base, Bytes: orig}}}
	imgMod := &MemoryImage{Segmentos: []Segmento{{Inicio: base, Bytes: mod}}}

	// Diagnóstico rápido de checksums sobre la imagen modificada (usando referencia stock si coincide tamaño)
	if len(orig) == len(mod) {
		tmpMod := &MemoryImage{Segmentos: []Segmento{{Inicio: base, Bytes: append([]byte(nil), mod...)}}}
		fixed, perfiles := RecalcularDesdeOriginal(orig, tmpMod)
		rep.ChecksumDiff = fixed
		if perfiles > fixed {
			rep.ChecksumOK = perfiles - fixed
		}
	}

	if ecu == nil {
		return rep
	}
	rep.TotalMaps = len(ecu.Caracteristicas)

	for i := range ecu.Caracteristicas {
		c := &ecu.Caracteristicas[i]
		if c.Address == nil || c.Nombre == "" {
			continue
		}
		off, ok := ecu.ResolverDireccion(imgOrig, *c.Address)
		if !ok {
			continue
		}
		rows, cols := dimsDeMapa(c)
		total := rows * cols
		if total <= 0 || total > 65536 {
			continue
		}
		var oMin, oMax, oSum float64
		var mMin, mMax, mSum float64
		var maxPct float64
		first := true
		touched := 0
		valid := 0
		for r := 0; r < rows; r++ {
			for col := 0; col < cols; col++ {
				a := addrCeldaEnMapa(off, c, r, col, cols)
				vo, okO := leerValorFisicoCelda(imgOrig, ecu, c, a)
				vm, okM := leerValorFisicoCelda(imgMod, ecu, c, a)
				if !okO || !okM {
					continue
				}
				if first {
					oMin, oMax, mMin, mMax = vo, vo, vm, vm
					first = false
				} else {
					if vo < oMin {
						oMin = vo
					}
					if vo > oMax {
						oMax = vo
					}
					if vm < mMin {
						mMin = vm
					}
					if vm > mMax {
						mMax = vm
					}
				}
				oSum += vo
				mSum += vm
				valid++
				diff := vm - vo
				if math.Abs(diff) > 1e-6 {
					touched++
					if math.Abs(vo) > 1e-6 {
						pct := 100.0 * diff / math.Abs(vo)
						if math.Abs(pct) > math.Abs(maxPct) {
							maxPct = pct
						}
					}
				}
			}
		}
		if touched > 0 && valid > 0 {
			oAvg := oSum / float64(valid)
			mAvg := mSum / float64(valid)
			rep.ModifiedMaps = append(rep.ModifiedMaps, TuneMapSummary{
				Name:          c.Nombre,
				Folder:        inferirCarpetaMapa(c),
				Addr:          off,
				Rows:          rows,
				Cols:          cols,
				Unit:          c.Unit,
				TouchedCells:  touched,
				TotalCells:    total,
				OrigMin:       oMin,
				OrigMax:       oMax,
				OrigAvg:       oAvg,
				ModMin:        mMin,
				ModMax:        mMax,
				ModAvg:        mAvg,
				AvgDelta:      mAvg - oAvg,
				MaxAbsDeltaPc: maxPct,
			})
		}
	}
	return rep
}

// GenerarInformeEjecutivoHTML renderiza un documento HTML5 autónomo imprimible a PDF (@media print)
// con comparativa ejecutiva Stock vs Modificado de todo el proyecto.
func GenerarInformeEjecutivoHTML(data TuneReportData) string {
	var sb strings.Builder
	sb.WriteString("<!DOCTYPE html>\n<html lang=\"es\">\n<head>\n<meta charset=\"utf-8\">\n")
	fmt.Fprintf(&sb, "<title>Binols Tune Report — %s</title>\n", escapeHTMLInforme(data.ProjectName))
	sb.WriteString(`<style>
:root{--bg:#0f172a;--card:#1e293b;--fg:#f1f5f9;--muted:#94a3b8;--acc:#38bdf8;--ok:#22c55e;--warn:#f59e0b;--bd:#334155}
body{font-family:system-ui,-apple-system,Segoe UI,Roboto,sans-serif;margin:0;padding:24px;background:#f8fafc;color:#0f172a}
.wrap{max-width:1080px;margin:0 auto;background:#fff;border:1px solid #cbd5e1;border-radius:10px;padding:28px;box-shadow:0 4px 18px rgba(15,23,42,.06)}
header{display:flex;justify-content:space-between;align-items:flex-end;border-bottom:2px solid #0f172a;padding-bottom:14px;margin-bottom:20px}
h1{font-size:22px;margin:0;color:#0f172a}
.sub{color:#475569;font-size:13px;margin-top:4px}
.badge{display:inline-block;padding:4px 10px;border-radius:999px;font-size:12px;font-weight:700}
.badge-ok{background:#dcfce7;color:#166534}.badge-warn{background:#fef3c7;color:#92400e}
.grid{display:grid;grid-template-columns:repeat(4,1fr);gap:12px;margin-bottom:20px}
.kpi{border:1px solid #e2e8f0;border-radius:8px;padding:12px;background:#f8fafc}
.kpi .lbl{font-size:11px;text-transform:uppercase;color:#64748b;letter-spacing:.04em}
.kpi .val{font-size:18px;font-weight:700;margin-top:4px;color:#0f172a}
.meta-tbl,.map-tbl{width:100%;border-collapse:collapse;font-size:12.5px;margin-bottom:20px}
.meta-tbl td{padding:6px 10px;border:1px solid #e2e8f0}
.meta-tbl td.k{background:#f1f5f9;font-weight:600;width:160px;color:#334155}
.map-tbl th{background:#0f172a;color:#f8fafc;padding:8px 8px;text-align:left;font-weight:600}
.map-tbl td{padding:7px 8px;border-bottom:1px solid #e2e8f0;font-variant-numeric:tabular-nums}
.map-tbl tr:nth-child(even){background:#f8fafc}
.num{text-align:right;font-family:Consolas,monospace}
.pos{color:#15803d;font-weight:600}.neg{color:#b91c1c;font-weight:600}
.bar{height:8px;background:#e2e8f0;border-radius:4px;overflow:hidden;min-width:64px}
.bar>span{display:block;height:100%;background:#0284c7}
.hash{font-family:Consolas,monospace;font-size:11.5px;word-break:break-all;color:#334155}
footer{margin-top:18px;font-size:11.5px;color:#64748b;display:flex;justify-content:space-between;border-top:1px solid #e2e8f0;padding-top:10px}
@media print{body{background:#fff;padding:0}.wrap{box-shadow:none;border:none;padding:0}@page{margin:12mm}}
</style>
</head>
<body>
<div class="wrap">
`)
	csBadge := `<span class="badge badge-ok">Checksums OK</span>`
	if data.ChecksumDiff > 0 {
		csBadge = fmt.Sprintf(`<span class="badge badge-warn">%d Checksum DIFF</span>`, data.ChecksumDiff)
	}
	fmt.Fprintf(&sb, "<header><div><h1>%s</h1><div class=\"sub\">Binols 7.2.2 Executive Calibration Report &middot; Version: <b>%s</b> &middot; %s</div></div><div>%s</div></header>\n",
		escapeHTMLInforme(data.ProjectName), escapeHTMLInforme(data.ActiveVersion), escapeHTMLInforme(data.GeneratedAt), csBadge)

	// Tarjetas KPI
	fmt.Fprintf(&sb, `<div class="grid">
<div class="kpi"><div class="lbl">ROM Size</div><div class="val">%d B</div></div>
<div class="kpi"><div class="lbl">Modified Bytes</div><div class="val">%d B (%d blk)</div></div>
<div class="kpi"><div class="lbl">Modified Maps</div><div class="val">%d / %d</div></div>
<div class="kpi"><div class="lbl">CVN / CRC32</div><div class="val">0x%08X</div></div>
</div>
`, data.Metrics.SizeBytes, data.Metrics.DiffBytes, data.Metrics.DiffBlocks, len(data.ModifiedMaps), data.TotalMaps, data.Metrics.CurCRC32)

	// Ficha de vehículo / ECU / Integridad
	veh := data.Metadata.Vehicle
	if veh == "" {
		veh = "—"
	}
	eng := data.Metadata.Engine
	if eng == "" {
		eng = "—"
	}
	ecu := data.Metadata.EcuType
	if ecu == "" {
		ecu = "—"
	}
	hwsw := strings.TrimSpace(data.Metadata.HWNumber + " / " + data.Metadata.SWNumber)
	if hwsw == "/" || hwsw == "" {
		hwsw = "—"
	}
	author := data.Metadata.Author
	if author == "" {
		author = "—"
	}
	fmt.Fprintf(&sb, `<table class="meta-tbl">
<tr><td class="k">Vehicle</td><td>%s</td><td class="k">Engine / Gearbox</td><td>%s</td></tr>
<tr><td class="k">ECU Family</td><td>%s</td><td class="k">HW / SW</td><td>%s</td></tr>
<tr><td class="k">Author / Shop</td><td>%s</td><td class="k">8-bit Sum (Ori → Mod)</td><td class="hash">0x%08X → 0x%08X</td></tr>
<tr><td class="k">Original SHA-256</td><td class="hash" colspan="3">%s</td></tr>
<tr><td class="k">Modified SHA-256</td><td class="hash" colspan="3">%s</td></tr>
</table>
`, escapeHTMLInforme(veh), escapeHTMLInforme(eng), escapeHTMLInforme(ecu), escapeHTMLInforme(hwsw),
		escapeHTMLInforme(author), data.Metrics.OrigSum8, data.Metrics.CurSum8,
		escapeHTMLInforme(data.OrigSHA256), escapeHTMLInforme(data.ModSHA256))

	// Tabla de mapas modificados
	sb.WriteString("<h2>Modified Calibration Maps (Stock vs Modified)</h2>\n")
	if len(data.ModifiedMaps) == 0 {
		sb.WriteString("<p style=\"color:#64748b\">No defined ECU maps were modified in this calibration version.</p>\n")
	} else {
		sb.WriteString(`<table class="map-tbl">
<thead><tr>
<th>Map</th><th>Addr</th><th>Dims</th><th>Unit</th><th class="num">Touched</th>
<th class="num">Orig Min/Max</th><th class="num">Mod Min/Max</th><th class="num">Avg Δ</th><th class="num">Peak Δ%</th><th>Bar</th>
</tr></thead><tbody>
`)
		for _, m := range data.ModifiedMaps {
			cls := "pos"
			if m.AvgDelta < 0 {
				cls = "neg"
			}
			barPct := int(math.Min(100, math.Abs(m.MaxAbsDeltaPc)*2.5))
			if barPct < 6 {
				barPct = 6
			}
			fmt.Fprintf(&sb, `<tr>
<td><b>%s</b><div style="font-size:11px;color:#64748b">%s</div></td>
<td class="num">0x%06X</td>
<td class="num">%dx%d</td>
<td>%s</td>
<td class="num">%d/%d</td>
<td class="num">%.2f .. %.2f</td>
<td class="num">%.2f .. %.2f</td>
<td class="num %s">%+.2f</td>
<td class="num %s">%+.1f%%</td>
<td><div class="bar"><span style="width:%d%%"></span></div></td>
</tr>
`, escapeHTMLInforme(m.Name), escapeHTMLInforme(m.Folder), m.Addr, m.Rows, m.Cols, escapeHTMLInforme(m.Unit),
				m.TouchedCells, m.TotalCells, m.OrigMin, m.OrigMax, m.ModMin, m.ModMax,
				cls, m.AvgDelta, cls, m.MaxAbsDeltaPc, barPct)
		}
		sb.WriteString("</tbody></table>\n")
	}

	if strings.TrimSpace(data.Metadata.Notes) != "" {
		fmt.Fprintf(&sb, "<p><b>Calibration Notes:</b> %s</p>\n", escapeHTMLInforme(data.Metadata.Notes))
	}
	sb.WriteString(`<footer><span>Generated offline by Binols 7.2.2 (100% Local — Zero Telemetry)</span><span>Print / Save as PDF via Ctrl+P</span></footer>
</div></body></html>
`)
	return sb.String()
}
