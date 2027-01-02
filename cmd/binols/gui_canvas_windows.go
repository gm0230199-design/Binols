//go:build windows

// Interactive double-buffered GDI visualization canvas (BinolsCanvasClass):
//   - 2D Heatmap Table with calibrated thermal palette, cell selection, and delta markers.
//   - 2D Profile Chart with dedicated legend bar and click-to-select column support.
//   - 3D Surface Viewer with perspective projection, X/Y/Z axis cage, Lambert shading, and drag rotation.
//   - Color Hexdump with mouse-wheel scrolling and amber highlighting for modified bytes.
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package main

import (
	"encoding/binary"
	"fmt"
	"math"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"binols"
)

var (
	fnBeginPaint              = u32.NewProc("BeginPaint")
	fnEndPaint                = u32.NewProc("EndPaint")
	fnSetCapture              = u32.NewProc("SetCapture")
	fnReleaseCapture          = u32.NewProc("ReleaseCapture")
	fnCreateCompatibleDC      = g32.NewProc("CreateCompatibleDC")
	fnCreateCompatibleBitmap  = g32.NewProc("CreateCompatibleBitmap")
	fnDeleteDC                = g32.NewProc("DeleteDC")
	fnBitBlt                  = g32.NewProc("BitBlt")
	fnCreatePen               = g32.NewProc("CreatePen")
	fnMoveToEx                = g32.NewProc("MoveToEx")
	fnLineTo                  = g32.NewProc("LineTo")
	fnPolygon                 = g32.NewProc("Polygon")
	fnEllipse                 = g32.NewProc("Ellipse")
)

const (
	gWMPaint       = 0x000F
	gWMEraseBkgnd  = 0x0014
	gWMMouseMove   = 0x0200
	gWMLButtonDown = 0x0201
	gWMLButtonUp   = 0x0202
	gWMLButtonDbl  = 0x0203
	gWMRButtonDown = 0x0204
	gWMRButtonUp   = 0x0205
	gSWHide        = 0
	gSWShow        = 5
	gPSSolid       = 0
)

type gPaintStruct struct {
	hDC         syscall.Handle
	fErase      int32
	rcPaint     gRect
	fRestore    int32
	fIncUpdate  int32
	rgbReserved [32]byte
}

type gPoint struct {
	X int32
	Y int32
}

type mapGridData struct {
	nombre       string
	dir          uint64
	off          uint64
	tipo         string
	unidad       string
	combustible  string // "GAS", "DSL", ""
	filas        int
	cols         int
	origRows     int
	origCols     int
	colStrd      int
	raw          [][]float64
	phys         [][]float64
	orig         [][]float64
	origPhys     [][]float64
	anomalia     [][]bool // true si la celda es una "isla" / pico aislado respecto a sus vecinos
	numAnomalias      int
	esDivergente      bool // true si el mapa cruza cero (corrección/trim/SOI)
	invertirColor     bool // true para mapas AFR / Lambda Diésel (bajo = rojo plena carga)
	sugiereTransponer bool // true si DebeTransponer o ReconstruirMatrizOptima detectan mejor orientación
	axisX        []float64
	axisY        []float64
	axisXLabel   string
	axisYLabel   string
	tieneAxisX   bool
	tieneAxisY   bool
	minV         float64
	maxV         float64
	minPhys      float64
	maxPhys      float64
	ecuResumen   string
	tieneCM      bool
	decimales    int
	valido       bool
	mensaje      string
}

func clasificarCombustibleMapa(nombre, unit, axX, axY string) string {
	all := strings.ToLower(nombre + " " + unit + " " + axX + " " + axY)
	switch {
	case strings.Contains(all, "edc15") || strings.Contains(all, "edc16") || strings.Contains(all, "edc17") ||
		strings.Contains(all, "soi") || strings.Contains(all, "eoi") || strings.Contains(all, "rail") ||
		strings.Contains(all, "frp") || strings.Contains(all, "smoke") || strings.Contains(all, "dpf") ||
		strings.Contains(all, "egr") || strings.Contains(all, "vgt") || strings.Contains(all, "n75") ||
		strings.Contains(all, "mg/str") || strings.Contains(all, "mm3") || strings.Contains(all, "iq_") ||
		strings.Contains(all, "duration"):
		return "DSL"
	case strings.Contains(all, "kfzw") || strings.Contains(all, "lamfa") || strings.Contains(all, "knock") ||
		strings.Contains(all, "dwell") || strings.Contains(all, "spark") || strings.Contains(all, "eth") ||
		strings.Contains(all, "me7") || strings.Contains(all, "med17") || strings.Contains(all, "mg1") ||
		strings.Contains(all, "afr") || strings.Contains(all, "btcd") || strings.Contains(all, "btdc"):
		return "GAS"
	}
	return ""
}

func (g *guiAppState) cargarDatosMapaActual() mapGridData {
	return g.cargarDatosMapaPorIndice(g.selCharIdx)
}

func (g *guiAppState) cargarDatosMapaPorIndice(charIdx int) mapGridData {
	var d mapGridData
	if g.ecu == nil {
		d.mensaje = tr("step1", "1. Pulsa 'Abrir A2L' (Ctrl+O) para cargar definiciones.") + "  " + tr("step2", "2. Pulsa 'Abrir Bin' (Ctrl+B) para cargar binario.")
		return d
	}
	if charIdx < 0 || charIdx >= len(g.ecu.Caracteristicas) {
		d.mensaje = tr("no_items", "Sin elementos cargados") + " — " + tr("map_sel", "Selección de mapas")
		return d
	}
	c := &g.ecu.Caracteristicas[charIdx]
	d.nombre = c.Nombre
	d.tipo = c.Format.Nombre()
	d.unidad = c.Unit
	if c.Address == nil {
		d.mensaje = fmt.Sprintf("%s no declara dirección en el A2L.", c.Nombre)
		return d
	}
	d.dir = *c.Address
	if g.img == nil {
		d.mensaje = fmt.Sprintf("%s @ 0x%08X — %s", c.Nombre, d.dir, tr("step2", "2. Pulsa 'Abrir Bin' (Ctrl+B) para cargar el binario."))
		return d
	}
	off, ok := g.ecu.ResolverDireccion(g.img, d.dir)
	if !ok {
		d.mensaje = fmt.Sprintf("%s @ 0x%08X — %s", c.Nombre, d.dir, tr("kpi_oob", "FUERA DE IMAGEN"))
		return d
	}
	d.off = off

	filas, cols := 1, 1
	if len(c.Dims) >= 2 && c.Dims[0] > 0 && c.Dims[1] > 0 {
		filas, cols = c.Dims[0], c.Dims[1]
	} else if len(c.Dims) == 1 && c.Dims[0] > 0 {
		filas, cols = 1, c.Dims[0]
	} else {
		// Escalares (1x1 / VALUE): respetar su tamaño real 1x1 sin expandir a 8x8
		filas, cols = 1, 1
	}
	colStride := cols
	if len(c.Dims) >= 2 && c.Dims[1] > 0 {
		colStride = c.Dims[1]
	}
	origRows, origCols := filas, cols
	if filas > 64 {
		filas = 64
	}
	if cols > 64 {
		cols = 64
	}
	d.filas = filas
	d.cols = cols
	d.origRows = origRows
	d.origCols = origCols
	d.colStrd = colStride

	cm, tieneCM := g.ecu.CompuMethods[c.Conversion]
	d.tieneCM = tieneCM
	if tieneCM {
		d.decimales = cm.Decimales()
	}
	fmtEf := c.Format
	if fmtEf.Nombre() == "?" {
		dep := strings.ToUpper(c.Deposit)
		switch {
		case strings.Contains(dep, "UWORD") || strings.Contains(dep, "UINT16"):
			fmtEf = binols.FormatUWord
		case strings.Contains(dep, "SWORD") || strings.Contains(dep, "INT16"):
			fmtEf = binols.FormatSWord
		case strings.Contains(dep, "ULONG") || strings.Contains(dep, "UINT32"):
			fmtEf = binols.FormatULong
		case strings.Contains(dep, "SLONG") || strings.Contains(dep, "INT32"):
			fmtEf = binols.FormatSLong
		case strings.Contains(dep, "SBYTE") || strings.Contains(dep, "INT8"):
			fmtEf = binols.FormatSByte
		case strings.Contains(dep, "UBYTE") || strings.Contains(dep, "UINT8"):
			fmtEf = binols.FormatUByte
		case g.viewBits == 16:
			fmtEf = binols.FormatUWord
		case g.viewBits == 32:
			fmtEf = binols.FormatULong
		default:
			fmtEf = binols.FormatUByte
		}
		d.tipo = fmtEf.Nombre()
	}
	// Si el usuario activó el modo +/- (Signed), interpretar tipos sin signo como con signo (ej. SOI/Timing)
	if g.viewSigned {
		switch fmtEf {
		case binols.FormatUByte:
			fmtEf = binols.FormatSByte
			d.tipo = "SBYTE (±)"
		case binols.FormatUWord:
			fmtEf = binols.FormatSWord
			d.tipo = "SWORD (±)"
		case binols.FormatULong:
			fmtEf = binols.FormatSLong
			d.tipo = "SLONG (±)"
		}
	}
	if g.viewFloat && fmtEf.Tamano() == 4 {
		fmtEf = binols.FormatFloat
		d.tipo = "FLOAT"
	}
	sz := fmtEf.Tamano()

	// Poblar ejes reales X/Y y sus unidades (A2L AXIS_PTS / FIX_AXIS / Bosch II)
	etiquetaEje := func(name, unit string) string {
		n := strings.TrimSpace(name)
		u := strings.TrimSpace(unit)
		low := strings.ToLower(n)
		lowU := strings.ToLower(u)
		// Si el usuario o A2L definió un nombre explícito legible (ej. "Engine Speed" / "Engine_Speed"),
		// respetarlo tal cual sin sobrescribirlo con abreviaturas heurísticas erróneas.
		if n != "" && !strings.EqualFold(n, "NO_INPUT_QUANTITY") {
			display := strings.TrimSpace(strings.ReplaceAll(n, "_", " "))
			isKnownShortCode := low == "nmot" || low == "rl" || low == "iq" || strings.HasPrefix(low, "iq_") ||
				low == "wped" || low == "wdk" || low == "tmot" || low == "tans" || low == "tabg" ||
				low == "pamb" || low == "ubatt" || low == "vfzg" || low == "vss" || low == "pvd" ||
				low == "ps" || low == "ml" || low == "mi" || low == "n75" || low == "frp" || low == "prail"
			if !isKnownShortCode {
				if u != "" && !strings.Contains(strings.ToLower(display), lowU) {
					return display + " (" + u + ")"
				}
				return display
			}
		}
		switch {
		case strings.Contains(low, "nmot") || strings.Contains(low, "rpm") || strings.Contains(low, "engine") || lowU == "rpm" || lowU == "1/min":
			if u == "" {
				u = "RPM"
			}
			return "RPM (" + u + ")"
		case low == "iq" || strings.HasPrefix(low, "iq_") || strings.Contains(low, "meng") || strings.Contains(u, "mg/str") || strings.Contains(u, "mm3"):
			if u == "" {
				u = "mg/str"
			}
			return "IQ (" + u + ")"
		case strings.Contains(low, "rail") || strings.Contains(low, "frp") || strings.Contains(low, "prail"):
			if u == "" {
				u = "bar"
			}
			return "Rail (" + u + ")"
		case strings.Contains(low, "soi") || strings.Contains(low, "eoi"):
			if u == "" {
				u = "°"
			}
			return "SOI/EOI (" + u + ")"
		case strings.Contains(low, "dur") || strings.Contains(low, "ipw"):
			if u == "" {
				u = "µs"
			}
			return "Dur (" + u + ")"
		case low == "rl" || strings.Contains(low, "load") || strings.Contains(low, "carga"):
			if u == "" {
				u = "%"
			}
			return "Load (" + u + ")"
		case strings.Contains(low, "wped") || strings.Contains(low, "app") || strings.Contains(low, "pedal"):
			if u == "" {
				u = "%"
			}
			return "APP (" + u + ")"
		case strings.Contains(low, "tps") || strings.Contains(low, "wdk"):
			if u == "" {
				u = "%"
			}
			return "TPS (" + u + ")"
		case strings.Contains(low, "tmot") || strings.Contains(low, "clt") || strings.Contains(low, "ect"):
			if u == "" {
				u = "°C"
			}
			return "CLT (" + u + ")"
		case strings.Contains(low, "tans") || strings.Contains(low, "iat") || strings.Contains(low, "mat"):
			if u == "" {
				u = "°C"
			}
			return "IAT (" + u + ")"
		case strings.Contains(low, "egt") || strings.Contains(low, "tabg"):
			if u == "" {
				u = "°C"
			}
			return "EGT (" + u + ")"
		case strings.Contains(low, "baro") || strings.Contains(low, "bap") || strings.Contains(low, "pamb"):
			if u == "" {
				u = "kPa"
			}
			return "Baro (" + u + ")"
		case strings.Contains(low, "batt") || strings.Contains(low, "ubatt"):
			if u == "" {
				u = "V"
			}
			return "BattV (" + u + ")"
		case strings.Contains(low, "eth") || strings.Contains(low, "e85"):
			if u == "" {
				u = "%"
			}
			return "Ethanol (" + u + ")"
		case strings.Contains(low, "vss") || strings.Contains(low, "vfzg") || (strings.Contains(low, "speed") && !strings.Contains(low, "engine")):
			if u == "" {
				u = "km/h"
			}
			return "VSS (" + u + ")"
		case strings.Contains(low, "n75") || strings.Contains(low, "vgt") || strings.Contains(low, "wgdc"):
			if u == "" {
				u = "%"
			}
			return "VGT/WGDC (" + u + ")"
		case strings.Contains(low, "pvd") || strings.Contains(low, "ps") || strings.Contains(low, "map") || strings.Contains(low, "boost"):
			if u == "" {
				u = "kPa"
			}
			return "MAP (" + u + ")"
		case strings.Contains(low, "maf") || strings.Contains(low, "ml"):
			if u == "" {
				u = "g/s"
			}
			return "MAF (" + u + ")"
		case strings.Contains(low, "mi") || strings.Contains(low, "trq") || strings.Contains(low, "torq"):
			if u == "" {
				u = "Nm"
			}
			return "Trq (" + u + ")"
		}
		if n != "" && u != "" {
			return n + " (" + u + ")"
		}
		if u != "" {
			return u
		}
		return n
	}
	d.axisXLabel = etiquetaEje(c.AxisXName, c.AxisXUnit)
	d.axisYLabel = etiquetaEje(c.AxisYName, c.AxisYUnit)

	leerEjeReal := func(pts []float64, addrPtr *uint64, axFmt binols.ValueFormat, axBO, axConv string, count int) ([]float64, bool) {
		cmAx, hasCMAx := g.ecu.CompuMethods[axConv]
		if len(pts) >= count {
			out := make([]float64, count)
			for i := 0; i < count; i++ {
				if hasCMAx {
					out[i] = cmAx.AValorFisico(pts[i])
				} else {
					out[i] = pts[i]
				}
			}
			return out, true
		}
		if addrPtr == nil {
			return nil, false
		}
		axOff, okR := g.ecu.ResolverDireccion(g.img, *addrPtr)
		if !okR {
			axOff = *addrPtr
		}
		if axFmt == binols.FormatOtro {
			axFmt = binols.FormatUWord
		}
		if axBO == "" {
			axBO = c.ByteOrder
		}
		axSz := axFmt.Tamano()
		out := make([]float64, count)
		for i := 0; i < count; i++ {
			v, err := binols.LeerValor(g.img, axOff+uint64(i*axSz), axFmt, axBO, axSz)
			if err != nil {
				return nil, false
			}
			var fv float64
			if v.Kind == binols.ValorReal {
				fv = v.Real
			} else {
				fv = float64(v.Entero)
			}
			if hasCMAx {
				fv = cmAx.AValorFisico(fv)
			}
			out[i] = fv
		}
		return out, true
	}

	d.axisX, d.tieneAxisX = leerEjeReal(c.AxisX, c.AxisXAddr, c.AxisXFormat, c.AxisXByteOrder, c.AxisXConv, cols)
	d.axisY, d.tieneAxisY = leerEjeReal(c.AxisY, c.AxisYAddr, c.AxisYFormat, c.AxisYByteOrder, c.AxisYConv, filas)
	if c.AxisXMirror && len(d.axisX) > 1 {
		rev := make([]float64, len(d.axisX))
		for i := range d.axisX {
			rev[i] = d.axisX[len(d.axisX)-1-i]
		}
		d.axisX = rev
	}
	if c.AxisYMirror && len(d.axisY) > 1 {
		rev := make([]float64, len(d.axisY))
		for i := range d.axisY {
			rev[i] = d.axisY[len(d.axisY)-1-i]
		}
		d.axisY = rev
	}

	// Si los ejes vienen crudos de binario sin etiqueta ni COMPU_METHOD, clasificarlos por perfil ECU;
	// nunca reescalar ejes manuales/explícitos (c.AxisX/c.AxisY) editados o declarados por el usuario.
	var tipoEjeX, tipoEjeY string
	if d.tieneAxisX && d.axisXLabel == "" && len(d.axisX) >= 3 && c.AxisXAddr != nil && c.AxisXConv == "" && len(c.AxisX) == 0 {
		if tp, un, esc := binols.ClasificarVectorEjeConPerfil(d.axisX, g.perfilECU); tp != "Unknown" && tp != "Generic Axis" {
			d.axisXLabel = fmt.Sprintf("%s (%s)", tp, un)
			d.axisX = esc
			tipoEjeX = tp
		}
	}
	if d.tieneAxisY && d.axisYLabel == "" && len(d.axisY) >= 3 && c.AxisYAddr != nil && c.AxisYConv == "" && len(c.AxisY) == 0 {
		if tp, un, esc := binols.ClasificarVectorEjeConPerfil(d.axisY, g.perfilECU); tp != "Unknown" && tp != "Generic Axis" {
			d.axisYLabel = fmt.Sprintf("%s (%s)", tp, un)
			d.axisY = esc
			tipoEjeY = tp
		}
	}

	// Si el mapa no declara ejes explícitos en A2L/XDF, buscar heurísticamente ejes cercanos en el binario
	// y clasificarlos automáticamente según la familia de ECU detectada y huella matemática
	if (!d.tieneAxisX || !d.tieneAxisY) && g.img != nil && filas >= 3 && cols >= 3 {
		rawBin := g.img.ABin()
		baseImg := uint64(0)
		if len(g.img.Segmentos) > 0 {
			baseImg = g.img.Segmentos[0].Inicio
		}
		if off >= baseImg {
			relOff := int(off - baseImg)
			es16 := sz >= 2
			be := strings.EqualFold(c.ByteOrder, "MSB_LAST")
			ejeYRaw, ejeXRaw := binols.BuscarEjesCercanos(rawBin, relOff, filas, cols, es16, be)
			if !d.tieneAxisX && len(ejeXRaw) == cols {
				tp, un, esc := binols.ClasificarVectorEjeConPerfil(ejeXRaw, g.perfilECU)
				d.axisX = esc
				d.tieneAxisX = true
				tipoEjeX = tp
				if d.axisXLabel == "" && tp != "Unknown" {
					if un != "" && un != "-" && un != "raw" {
						d.axisXLabel = fmt.Sprintf("%s (%s)", tp, un)
					} else {
						d.axisXLabel = tp
					}
				}
			}
			if !d.tieneAxisY && len(ejeYRaw) == filas {
				tp, un, esc := binols.ClasificarVectorEjeConPerfil(ejeYRaw, g.perfilECU)
				d.axisY = esc
				d.tieneAxisY = true
				tipoEjeY = tp
				if d.axisYLabel == "" && tp != "Unknown" {
					if un != "" && un != "-" && un != "raw" {
						d.axisYLabel = fmt.Sprintf("%s (%s)", tp, un)
					} else {
						d.axisYLabel = tp
					}
				}
			}
		}
	}
	base := uint64(0)
	if len(g.img.Segmentos) > 0 {
		base = g.img.Segmentos[0].Inicio
	}

	d.raw = make([][]float64, filas)
	d.phys = make([][]float64, filas)
	d.orig = make([][]float64, filas)
	d.origPhys = make([][]float64, filas)
	minV, maxV := math.Inf(1), math.Inf(-1)

	for r := 0; r < filas; r++ {
		d.raw[r] = make([]float64, cols)
		d.phys[r] = make([]float64, cols)
		d.orig[r] = make([]float64, cols)
		d.origPhys[r] = make([]float64, cols)
		for col := 0; col < cols; col++ {
			a := binols.CellByteOffset(off, r, col, origRows, colStride, sz, c.SkipBytes, c.RowSkipBytes, c.AxisXMirror, c.AxisYMirror)
			var fv float64
			if v, err := binols.LeerValor(g.img, a, fmtEf, c.ByteOrder, sz); err == nil {
				if v.Kind == binols.ValorReal {
					fv = v.Real
				} else {
					fv = float64(v.Entero)
				}
			}
			d.raw[r][col] = fv
			if tieneCM {
				d.phys[r][col] = cm.AValorFisico(fv)
			} else {
				d.phys[r][col] = fv
			}
			ov := fv
			if len(g.imgOrig) > 0 && a >= base {
				rel := int(a - base)
				if origSlice, okS := g.origSliceAt(rel, sz); okS {
					if vO, okO := leerOrigFloat(origSlice, fmtEf, c.ByteOrder); okO {
						ov = vO
					}
				}
			}
			d.orig[r][col] = ov
			if tieneCM {
				d.origPhys[r][col] = cm.AValorFisico(ov)
			} else {
				d.origPhys[r][col] = ov
			}
			// Modo Vista Original (K8): mostrar valores del binario Original/Referencia sin sobrescribir cambios
			if g.viewOrigPreview && len(g.imgOrig) > 0 {
				d.raw[r][col] = ov
				d.phys[r][col] = d.origPhys[r][col]
				fv = ov
			}
			if fv < minV {
				minV = fv
			}
			if fv > maxV {
				maxV = fv
			}
		}
	}
	if math.IsInf(minV, 1) {
		minV, maxV = 0, 1
	}
	d.minV = minV
	d.maxV = maxV

	// Si el mapa no tiene unidad física ni COMPU_METHOD, inferir medida Z según perfil ECU y ejes
	if !d.tieneCM && (d.unidad == "" || d.unidad == "raw") {
		if _, unitZ, fZ, oZ := binols.ClasificarMapaZ(d.raw, tipoEjeX, tipoEjeY, g.perfilECU); unitZ != "raw" {
			d.unidad = unitZ
			if fZ != 1.0 || oZ != 0.0 {
				d.tieneCM = true
				for rr := 0; rr < filas; rr++ {
					for cc := 0; cc < cols; cc++ {
						d.phys[rr][cc] = d.raw[rr][cc]*fZ + oZ
						d.origPhys[rr][cc] = d.orig[rr][cc]*fZ + oZ
					}
				}
			}
		}
	}
	minP, maxP := math.Inf(1), math.Inf(-1)
	for rr := 0; rr < filas; rr++ {
		for cc := 0; cc < cols; cc++ {
			pv := d.phys[rr][cc]
			if pv < minP {
				minP = pv
			}
			if pv > maxP {
				maxP = pv
			}
		}
	}
	if math.IsInf(minP, 1) {
		minP, maxP = minV, maxV
	}
	d.minPhys = minP
	d.maxPhys = maxP
	if g.perfilECU.Confianza > 0 {
		d.ecuResumen = g.perfilECU.Resumen()
	}

	d.esDivergente = minV < 0 && maxV > 0
	d.combustible = clasificarCombustibleMapa(d.nombre, d.unidad, d.axisXLabel, d.axisYLabel)
	if d.combustible == "" && g.perfilECU.Combustible != "" {
		d.combustible = g.perfilECU.Combustible
	}
	lowAll := strings.ToLower(d.nombre + " " + d.unidad)
	d.invertirColor = d.combustible == "DSL" && (strings.Contains(lowAll, "afr") || strings.Contains(lowAll, "lambda") || strings.Contains(lowAll, "smoke"))
	d.sugiereTransponer = binols.DebeTransponer(d.raw)
	if !d.sugiereTransponer && filas != cols && filas > 1 && cols > 1 {
		planos := make([]float64, 0, filas*cols)
		for rr := 0; rr < filas; rr++ {
			planos = append(planos, d.raw[rr]...)
		}
		if _, optR, optC := binols.ReconstruirMatrizOptima(planos, filas, cols); optR == cols && optC == filas {
			d.sugiereTransponer = true
		}
	}

	// Si el usuario activó Transpuesta (tecla T), transponer matrices y ejes coherentemente en Tabla 2D, Gráfica 2D y Vista 3D
	if g.viewTranspose && g.tabActiva <= 2 && filas > 0 && cols > 0 {
		tRaw := make([][]float64, cols)
		tPhys := make([][]float64, cols)
		tOrig := make([][]float64, cols)
		tOrigPhys := make([][]float64, cols)
		for cc := 0; cc < cols; cc++ {
			tRaw[cc] = make([]float64, filas)
			tPhys[cc] = make([]float64, filas)
			tOrig[cc] = make([]float64, filas)
			tOrigPhys[cc] = make([]float64, filas)
			for rr := 0; rr < filas; rr++ {
				tRaw[cc][rr] = d.raw[rr][cc]
				tPhys[cc][rr] = d.phys[rr][cc]
				tOrig[cc][rr] = d.orig[rr][cc]
				tOrigPhys[cc][rr] = d.origPhys[rr][cc]
			}
		}
		d.raw, d.phys, d.orig, d.origPhys = tRaw, tPhys, tOrig, tOrigPhys
		d.filas, d.cols = cols, filas
		filas, cols = d.filas, d.cols
		d.axisX, d.axisY = d.axisY, d.axisX
		d.axisXLabel, d.axisYLabel = d.axisYLabel, d.axisXLabel
		d.tieneAxisX, d.tieneAxisY = d.tieneAxisY, d.tieneAxisX
	}

	// Escaneo automático de anomalías ("islas" / picos aislados respecto a vecinos directos)
	span := maxV - minV
	d.anomalia = make([][]bool, filas)
	for r := 0; r < filas; r++ {
		d.anomalia[r] = make([]bool, cols)
	}
	if filas >= 3 && cols >= 3 && span > 1e-6 {
		thresh := span * 0.38
		for r := 0; r < filas; r++ {
			for c := 0; c < cols; c++ {
				var sum float64
				var cnt int
				if r > 0 {
					sum += d.raw[r-1][c]
					cnt++
				}
				if r+1 < filas {
					sum += d.raw[r+1][c]
					cnt++
				}
				if c > 0 {
					sum += d.raw[r][c-1]
					cnt++
				}
				if c+1 < cols {
					sum += d.raw[r][c+1]
					cnt++
				}
				if cnt >= 2 {
					avg := sum / float64(cnt)
					if math.Abs(d.raw[r][c]-avg) > thresh {
						d.anomalia[r][c] = true
						d.numAnomalias++
					}
				}
			}
		}
	}
	d.valido = true
	return d
}

// colorMapaDivergente colorea mapas con signo (+/-) como Azul (negativo) -> Neutro (0) -> Rojo (positivo).
func colorMapaDivergente(v, minV, maxV float64) (uint8, uint8, uint8) {
	if v < 0 && minV < 0 {
		u := v / minV // 0..1 hacia negativo
		if u > 1 {
			u = 1
		}
		return uint8(0x1E - 0x07*u), uint8(0x3A - 0x0B*u), uint8(0x34 + 0x48*u)
	}
	if v > 0 && maxV > 0 {
		u := v / maxV // 0..1 hacia positivo
		if u > 1 {
			u = 1
		}
		return uint8(0x1E + 0xA6*u), uint8(0x3A - 0x10*u), uint8(0x34 - 0x09*u)
	}
	return 0x1E, 0x3A, 0x34 // verde neutro oscuro en 0
}

func leerOrigFloat(buf []byte, f binols.ValueFormat, bo string) (float64, bool) {
	be := bo == "MSB_LAST" || bo == "msb_last"
	switch f {
	case binols.FormatUByte:
		return float64(buf[0]), true
	case binols.FormatSByte:
		return float64(int8(buf[0])), true
	case binols.FormatUWord:
		if len(buf) < 2 {
			return 0, false
		}
		if be {
			return float64(uint16(buf[0])<<8 | uint16(buf[1])), true
		}
		return float64(uint16(buf[1])<<8 | uint16(buf[0])), true
	case binols.FormatSWord:
		if len(buf) < 2 {
			return 0, false
		}
		var u uint16
		if be {
			u = uint16(buf[0])<<8 | uint16(buf[1])
		} else {
			u = uint16(buf[1])<<8 | uint16(buf[0])
		}
		return float64(int16(u)), true
	case binols.FormatULong:
		if len(buf) < 4 {
			return 0, false
		}
		var u uint32
		if be {
			u = uint32(buf[0])<<24 | uint32(buf[1])<<16 | uint32(buf[2])<<8 | uint32(buf[3])
		} else {
			u = uint32(buf[3])<<24 | uint32(buf[2])<<16 | uint32(buf[1])<<8 | uint32(buf[0])
		}
		return float64(u), true
	case binols.FormatSLong:
		if len(buf) < 4 {
			return 0, false
		}
		var u uint32
		if be {
			u = uint32(buf[0])<<24 | uint32(buf[1])<<16 | uint32(buf[2])<<8 | uint32(buf[3])
		} else {
			u = uint32(buf[3])<<24 | uint32(buf[2])<<16 | uint32(buf[1])<<8 | uint32(buf[0])
		}
		return float64(int32(u)), true
	default:
		return float64(buf[0]), true
	}
}

// colorMapaCalor convierte t en [0..1] a la paleta térmica activa ("classic" por defecto,
// "viridis", "plasma", "mono" o "custom" con stops configurables en .btheme).
func colorMapaCalor(t float64) (uint8, uint8, uint8) {
	if t < 0 {
		t = 0
	}
	if t > 1 {
		t = 1
	}
	type stop struct {
		p       float64
		r, g, b float64
	}
	var stops []stop
	switch activeUIConfig.HeatmapPalette {
	case "viridis":
		stops = []stop{
			{0.00, 0x44, 0x01, 0x54},
			{0.25, 0x3B, 0x52, 0x8B},
			{0.50, 0x21, 0x91, 0x8C},
			{0.75, 0x5E, 0xC9, 0x62},
			{1.00, 0xFD, 0xE7, 0x25},
		}
	case "plasma":
		stops = []stop{
			{0.00, 0x0D, 0x08, 0x87},
			{0.25, 0x7E, 0x03, 0xA8},
			{0.50, 0xCC, 0x47, 0x78},
			{0.75, 0xF8, 0x95, 0x40},
			{1.00, 0xF0, 0xF9, 0x21},
		}
	case "mono":
		stops = []stop{
			{0.00, 0x18, 0x1E, 0x29},
			{0.50, 0x52, 0x62, 0x7A},
			{1.00, 0xCB, 0xD5, 0xE1},
		}
	case "custom":
		if activeUIConfig.ViewColors.Enabled {
			mb := effectiveMapBands()
			stops = []stop{
				{0.00, float64(mb[0].r), float64(mb[0].g), float64(mb[0].b)},
				{0.25, float64(mb[1].r), float64(mb[1].g), float64(mb[1].b)},
				{0.50, float64(mb[2].r), float64(mb[2].g), float64(mb[2].b)},
				{0.75, float64(mb[3].r), float64(mb[3].g), float64(mb[3].b)},
				{1.00, float64(mb[4].r), float64(mb[4].g), float64(mb[4].b)},
			}
		} else {
			cold, mid, hot := effectiveCustomHeatStops()
			stops = []stop{
				{0.00, float64(cold.r), float64(cold.g), float64(cold.b)},
				{0.50, float64(mid.r), float64(mid.g), float64(mid.b)},
				{1.00, float64(hot.r), float64(hot.g), float64(hot.b)},
			}
		}
	default: // "classic" (paleta técnica industrial por defecto; respeta 5 bandas personalizadas si ViewColors está activo)
		if activeUIConfig.ViewColors.Enabled {
			mb := effectiveMapBands()
			stops = []stop{
				{0.00, float64(mb[0].r), float64(mb[0].g), float64(mb[0].b)},
				{0.25, float64(mb[1].r), float64(mb[1].g), float64(mb[1].b)},
				{0.50, float64(mb[2].r), float64(mb[2].g), float64(mb[2].b)},
				{0.75, float64(mb[3].r), float64(mb[3].g), float64(mb[3].b)},
				{1.00, float64(mb[4].r), float64(mb[4].g), float64(mb[4].b)},
			}
		} else {
			stops = []stop{
				{0.00, 0x17, 0x2F, 0x57}, // azul profundo calibrado
				{0.25, 0x0C, 0x5C, 0x7A}, // cian técnico
				{0.50, 0x15, 0x73, 0x47}, // verde esmeralda limpio
				{0.75, 0xC2, 0x6A, 0x10}, // ámbar vivo
				{1.00, 0xC4, 0x2B, 0x2B}, // carmesí nítido
			}
		}
	}
	for i := 0; i < len(stops)-1; i++ {
		if t >= stops[i].p && t <= stops[i+1].p {
			u := (t - stops[i].p) / (stops[i+1].p - stops[i].p)
			r := uint8(stops[i].r + (stops[i+1].r-stops[i].r)*u)
			g := uint8(stops[i].g + (stops[i+1].g-stops[i].g)*u)
			b := uint8(stops[i].b + (stops[i+1].b-stops[i].b)*u)
			return r, g, b
		}
	}
	last := stops[len(stops)-1]
	return uint8(last.r), uint8(last.g), uint8(last.b)
}

func fillSolidRect(hdc syscall.Handle, x1, y1, x2, y2 int32, r, g, b uint8) {
	br, _, _ := fnCreateSolidBrush.Call(gRGB(r, g, b))
	rc := gRect{Left: x1, Top: y1, Right: x2, Bottom: y2}
	fnFillRect.Call(uintptr(hdc), uintptr(unsafe.Pointer(&rc)), br)
	fnDeleteObject.Call(br)
}

func frameSolidRect(hdc syscall.Handle, x1, y1, x2, y2 int32, r, g, b uint8) {
	br, _, _ := fnCreateSolidBrush.Call(gRGB(r, g, b))
	rc := gRect{Left: x1, Top: y1, Right: x2, Bottom: y2}
	fnFrameRect.Call(uintptr(hdc), uintptr(unsafe.Pointer(&rc)), br)
	fnDeleteObject.Call(br)
}

func drawTextAt(hdc syscall.Handle, font syscall.Handle, txt string, x1, y1, x2, y2 int32, r, g, b uint8, flags uint32) {
	fnSelectObject.Call(uintptr(hdc), uintptr(font))
	fnSetBkMode.Call(uintptr(hdc), gTransparent)
	fnSetTextColor.Call(uintptr(hdc), gRGB(r, g, b))
	rc := gRect{Left: x1, Top: y1, Right: x2, Bottom: y2}
	fnDrawTextW.Call(uintptr(hdc), uintptr(unsafe.Pointer(utf16Ptr(txt))), ^uintptr(0), uintptr(unsafe.Pointer(&rc)), uintptr(flags|0x00000800))
}

func drawLine(hdc syscall.Handle, x1, y1, x2, y2 int32, width int32, r, g, b uint8) {
	pen, _, _ := fnCreatePen.Call(gPSSolid, uintptr(width), gRGB(r, g, b))
	old, _, _ := fnSelectObject.Call(uintptr(hdc), pen)
	fnMoveToEx.Call(uintptr(hdc), uintptr(x1), uintptr(y1), 0)
	fnLineTo.Call(uintptr(hdc), uintptr(x2), uintptr(y2))
	fnSelectObject.Call(uintptr(hdc), old)
	fnDeleteObject.Call(pen)
}

const canvasTimer3DInertia = 301

func (g *guiAppState) stop3DInertia(hwnd syscall.Handle) {
	if g == nil {
		return
	}
	if g.rot3DInertiaOn && hwnd != 0 {
		fnKillTimer.Call(uintptr(hwnd), canvasTimer3DInertia)
	}
	g.rot3DInertiaOn = false
	g.rot3DVelYaw = 0
	g.rot3DVelPitch = 0
}

func (g *guiAppState) freeCanvasBackbuffer() {
	if g == nil || g.canvasMemDC == 0 {
		return
	}
	if g.canvasOldBmp != 0 {
		fnSelectObject.Call(g.canvasMemDC, g.canvasOldBmp)
		g.canvasOldBmp = 0
	}
	if g.canvasMemBmp != 0 {
		fnDeleteObject.Call(g.canvasMemBmp)
		g.canvasMemBmp = 0
	}
	fnDeleteDC.Call(g.canvasMemDC)
	g.canvasMemDC = 0
	g.canvasMemW = 0
	g.canvasMemH = 0
}

func (g *guiAppState) pintarCanvas(hwnd syscall.Handle) {
	var ps gPaintStruct
	hdc, _, _ := fnBeginPaint.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&ps)))
	if hdc == 0 {
		return
	}
	defer fnEndPaint.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&ps)))

	var rc gRect
	fnGetClientRect.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&rc)))
	w := rc.Right - rc.Left
	h := rc.Bottom - rc.Top
	if w <= 4 || h <= 4 {
		return
	}

	// Doble buffer GDI cacheado por tamaño (evita crear/destruir bitmaps de pantalla completa en cada frame 3D)
	if g.canvasMemDC == 0 || g.canvasMemW != w || g.canvasMemH != h {
		g.freeCanvasBackbuffer()
		memDC, _, _ := fnCreateCompatibleDC.Call(hdc)
		bmp, _, _ := fnCreateCompatibleBitmap.Call(hdc, uintptr(w), uintptr(h))
		if memDC == 0 || bmp == 0 {
			if bmp != 0 {
				fnDeleteObject.Call(bmp)
			}
			if memDC != 0 {
				fnDeleteDC.Call(memDC)
			}
			return
		}
		oldBmp, _, _ := fnSelectObject.Call(memDC, bmp)
		g.canvasMemDC = memDC
		g.canvasMemBmp = bmp
		g.canvasOldBmp = oldBmp
		g.canvasMemW = w
		g.canvasMemH = h
	}
	memDC := g.canvasMemDC
	defer func() {
		fnBitBlt.Call(hdc, 0, 0, uintptr(w), uintptr(h), memDC, 0, 0, gSRCCOPY)
	}()

	mdc := syscall.Handle(memDC)
	g.resetCanvasScrollbars()
	th := currentTheme()
	fillSolidRect(mdc, 0, 0, w, h, th.Bg.r, th.Bg.g, th.Bg.b)

	// Pestañas 4..7: Dashboard visual moderno (tarjetas KPI, badges y tablas en lugar de texto de consola)
	if g.tabActiva >= 4 {
		g.pintarDashboardCanvas(mdc, w, h)
		frameSolidRect(mdc, 0, 0, w, h, th.Border.r, th.Border.g, th.Border.b)
		return
	}

	// Modo Tri-View sincronizado (Tabla 2D + 3D/2D + Hexdump en vivo)
	if g.triViewActive && g.img != nil {
		g.pintarTriViewCanvas(mdc, w, h)
		frameSolidRect(mdc, 0, 0, w, h, th.Border.r, th.Border.g, th.Border.b)
		return
	}

	// Pestaña 3: Hexdump coloreado en lienzo nativo (bytes modificados en ámbar)
	if g.tabActiva == 3 {
		g.pintarHexdumpCanvas(mdc, w, h)
		frameSolidRect(mdc, 0, 0, w, h, th.Border.r, th.Border.g, th.Border.b)
		return
	}

	// Pestaña 1 en modo Binario 2D (osciloscopio global estilo WinOLS 5)
	if g.tabActiva == 1 && g.img != nil && (g.viewBin2D || g.ecu == nil || g.selCharIdx < 0) {
		g.pintarBinario2DCanvas(mdc, w, h)
		frameSolidRect(mdc, 0, 0, w, h, th.Border.r, th.Border.g, th.Border.b)
		return
	}

	d := g.cargarDatosMapaActual()
	if !d.valido {
		drawTextAt(mdc, g.fontUI, d.mensaje, 24, 24, w-24, h-24, th.Muted.r, th.Muted.g, th.Muted.b, gDTLeft|gDTVCenter|gDTSingleLine)
		frameSolidRect(mdc, 0, 0, w, h, th.Border.r, th.Border.g, th.Border.b)
		return
	}

	if g.selRow >= d.filas {
		g.selRow = 0
	}
	if g.selCol >= d.cols {
		g.selCol = 0
	}

	// Cabecera de telemetría (30px) adaptada al tema activo
	fillGradRectV(mdc, 0, 0, w, 30, th.Surface, th.Panel)
	drawLine(mdc, 0, 30, w, 30, 1, th.Border.r, th.Border.g, th.Border.b)

	selRaw := d.raw[g.selRow][g.selCol]
	selPhys := d.phys[g.selRow][g.selCol]
	selDelta := selRaw - d.orig[g.selRow][g.selCol]
	dimTxt := fmt.Sprintf("%dx%d", d.filas, d.cols)
	if d.origRows > d.filas || d.origCols > d.cols {
		dimTxt = fmt.Sprintf("%dx%d (%dx%d)", d.origRows, d.origCols, d.filas, d.cols)
	}
	addrTxt := fmt.Sprintf("0x%06X", d.off)
	if d.dir != d.off {
		addrTxt = fmt.Sprintf("0x%X→0x%06X", d.dir, d.off)
	}
	// T5: Mostrar descripción DAMOS completa en la barra superior del mapa junto al identificador
	hdrName := d.nombre
	if g.ecu != nil && g.selCharIdx >= 0 && g.selCharIdx < len(g.ecu.Caracteristicas) {
		if descClean := limpiarDescripcionHeaderMapa(d.nombre, g.ecu.Caracteristicas[g.selCharIdx].Descripcion); descClean != "" {
			hdrName = d.nombre + " — " + descClean
		}
	}
	hdr := fmt.Sprintf("%s | %s | %s (%s) | [%d,%d]: %.0f",
		hdrName, addrTxt, d.tipo, dimTxt, g.selRow, g.selCol, selRaw)
	if d.tieneCM {
		hdr += fmt.Sprintf(" = %.*f %s", d.decimales, selPhys, d.unidad)
	}
	if math.Abs(selDelta) > 1e-6 {
		if d.tieneCM && g.viewPhys && g.selRow < len(d.origPhys) && g.selCol < len(d.origPhys[g.selRow]) {
			hdr += fmt.Sprintf(" (Δ %+.*f)", d.decimales, selPhys-d.origPhys[g.selRow][g.selCol])
		} else {
			hdr += fmt.Sprintf(" (Δ %+.0f)", selDelta)
		}
	}
	// Píldora sobria de categoría con sombreado en bordes (centro oscuro limpio, sin puntos)
	hdrX := int32(10)
	if g.ecu != nil && g.selCharIdx >= 0 && g.selCharIdx < len(g.ecu.Caracteristicas) {
		ci := binols.ClasificarMapa(g.ecu.Caracteristicas[g.selCharIdx])
		pillTxt := fmt.Sprintf("%s  %s", ci.Tag, ci.Nombre)
		pillW := medirAnchoTextoPx(mdc, g.fontMono, pillTxt) + uiPx32(20)
		if pillW > uiPx32(280) {
			pillW = uiPx32(280)
		}
		catBd := rgbColor{ci.BdR, ci.BdG, ci.BdB}
		drawEdgeGlowPill(mdc, hdrX, 4, hdrX+pillW, 26, 6, catBd)
		drawTextAt(mdc, g.fontMono, pillTxt, hdrX+6, 4, hdrX+pillW-6, 26, ci.FgR, ci.FgG, ci.FgB, gDTCenter|gDTVCenter|gDTSingleLine|0x00008000)
		hdrX += pillW + 10
	}
	hdrRight := w - 10
	g.hdrPillProps = gRect{}
	g.hdrPillTriView = gRect{}
	g.hdrPillDiffs = gRect{}
	if w >= 520 && g.img != nil {
		// Píldoras contextuales sobrias en el extremo derecho de la cabecera del lienzo (G-P2-5 + T5)
		px := w - 8
		triTxt := tr("ctx_pill_triview", "Tri-View")
		triW := medirAnchoTextoPx(mdc, g.fontUI, triTxt) + 18
		if triW < 64 {
			triW = 64
		}
		g.hdrPillTriView = gRect{Left: px - triW, Top: 4, Right: px, Bottom: 26}
		triBd := th.Border
		if g.triViewActive {
			triBd = th.Accent
		}
		drawEdgeGlowPill(mdc, g.hdrPillTriView.Left, g.hdrPillTriView.Top, g.hdrPillTriView.Right, g.hdrPillTriView.Bottom, 5, triBd)
		drawTextAt(mdc, g.fontUI, triTxt, g.hdrPillTriView.Left+4, g.hdrPillTriView.Top, g.hdrPillTriView.Right-4, g.hdrPillTriView.Bottom, th.Text.r, th.Text.g, th.Text.b, gDTCenter|gDTVCenter|gDTSingleLine)
		px = g.hdrPillTriView.Left - 6

		difTxt := tr("ctx_pill_diffs", "Diffs")
		difW := medirAnchoTextoPx(mdc, g.fontUI, difTxt) + 18
		if difW < 54 {
			difW = 54
		}
		g.hdrPillDiffs = gRect{Left: px - difW, Top: 4, Right: px, Bottom: 26}
		difBd := th.Border
		if g.diffPanelVisible {
			difBd = rgbColor{0xF9, 0x73, 0x16}
		}
		drawEdgeGlowPill(mdc, g.hdrPillDiffs.Left, g.hdrPillDiffs.Top, g.hdrPillDiffs.Right, g.hdrPillDiffs.Bottom, 5, difBd)
		drawTextAt(mdc, g.fontUI, difTxt, g.hdrPillDiffs.Left+4, g.hdrPillDiffs.Top, g.hdrPillDiffs.Right-4, g.hdrPillDiffs.Bottom, th.Text.r, th.Text.g, th.Text.b, gDTCenter|gDTVCenter|gDTSingleLine)
		px = g.hdrPillDiffs.Left - 6

		propTxt := tr("ctx_pill_props", "Props (F2)")
		propW := medirAnchoTextoPx(mdc, g.fontUI, propTxt) + 18
		if propW < 76 {
			propW = 76
		}
		g.hdrPillProps = gRect{Left: px - propW, Top: 4, Right: px, Bottom: 26}
		drawEdgeGlowPill(mdc, g.hdrPillProps.Left, g.hdrPillProps.Top, g.hdrPillProps.Right, g.hdrPillProps.Bottom, 5, th.Accent)
		drawTextAt(mdc, g.fontUI, propTxt, g.hdrPillProps.Left+4, g.hdrPillProps.Top, g.hdrPillProps.Right-4, g.hdrPillProps.Bottom, th.Text.r, th.Text.g, th.Text.b, gDTCenter|gDTVCenter|gDTSingleLine)
		hdrRight = g.hdrPillProps.Left - 10
	}
	drawTextAt(mdc, g.fontMono, hdr, hdrX, 0, hdrRight, 30, th.Text.r, th.Text.g, th.Text.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000)

	switch g.tabActiva {
	case 0:
		g.pintarHeatmap2D(mdc, w, h, &d)
	case 1:
		g.pintarGrafica2D(mdc, w, h, &d)
	case 2:
		g.pintarSuperficie3D(mdc, w, h, &d)
	}
	frameSolidRect(mdc, 0, 0, w, h, th.Border.r, th.Border.g, th.Border.b)
}

type hexMapLabelHit struct {
	rect    gRect
	charIdx int
	start   uint64
	end     uint64
	name    string
}

func (g *guiAppState) abrirMapaDesdeHexdump(charIdx int) bool {
	if g == nil || g.ecu == nil || charIdx < 0 || charIdx >= len(g.ecu.Caracteristicas) {
		return false
	}
	foundFilt := -1
	for fi, ci := range g.filtradas {
		if ci == charIdx {
			foundFilt = fi
			break
		}
	}
	if foundFilt < 0 {
		g.vistaFiltro = 0
		if g.edtFiltro != 0 {
			setCtrlText(g.edtFiltro, "")
		}
		g.refrescarLista()
		for fi, ci := range g.filtradas {
			if ci == charIdx {
				foundFilt = fi
				break
			}
		}
	}
	g.selCharIdx = charIdx
	if foundFilt >= 0 {
		g.listSelIdx = foundFilt
		g.ensureListVisible(foundFilt)
	}
	g.seleccionarTab(0)
	g.mostrarSeleccion()
	if g.lvCaracts != 0 {
		fnInvalidateRect.Call(uintptr(g.lvCaracts), 0, 0)
	}
	return true
}

func (g *guiAppState) buscarMapaEnDireccionHex(addr uint64) int {
	if g == nil || g.ecu == nil || g.img == nil {
		return -1
	}
	for i := range g.ecu.Caracteristicas {
		mc := &g.ecu.Caracteristicas[i]
		if mc.Address == nil {
			continue
		}
		mOff, okR := g.ecu.ResolverDireccion(g.img, *mc.Address)
		if !okR {
			continue
		}
		mRows, mCols := 1, 1
		if len(mc.Dims) >= 2 && mc.Dims[0] > 0 && mc.Dims[1] > 0 {
			mRows, mCols = mc.Dims[0], mc.Dims[1]
		} else if len(mc.Dims) == 1 && mc.Dims[0] > 0 {
			mCols = mc.Dims[0]
		}
		mSz := mc.Format.Tamano()
		if mSz < 1 {
			mSz = 1
		}
		mEnd := mOff + uint64(mRows*mCols*mSz)
		if addr >= mOff && addr < mEnd {
			return i
		}
	}
	return -1
}

// limpiarDescripcionHeaderMapa limpia sufijos redundantes "[Carpeta]" para la cabecera del mapa (T5).
func limpiarDescripcionHeaderMapa(nombre, desc string) string {
	d := strings.TrimSpace(desc)
	if d == "" {
		return ""
	}
	if i := strings.LastIndex(d, "["); i > 0 && strings.HasSuffix(d, "]") {
		d = strings.TrimSpace(d[:i])
	}
	if strings.EqualFold(d, strings.TrimSpace(nombre)) {
		return ""
	}
	return d
}

func formatAxisVal(v float64) string {
	if math.Abs(v-math.Round(v)) < 0.05 || math.Abs(v) >= 100 {
		return fmt.Sprintf("%.0f", v)
	}
	return fmt.Sprintf("%.1f", v)
}

func (g *guiAppState) pintarHeatmap2D(hdc syscall.Handle, w, h int32, d *mapGridData) {
	th := currentTheme()
	// Sub-barra superior minimalista: badge GAS/DSL + unidad Z + alertas (los títulos X/Y van en sus propios ejes)
	hasTopBar := d.unidad != "" || d.combustible != "" || d.numAnomalias > 0 || g.viewTranspose || d.sugiereTransponer || g.viewDiffMode != 0 || g.diffOffset != 0 || g.viewOrigPreview
	topY := int32(34)
	if hasTopBar {
		fillSolidRect(hdc, 1, 31, w-1, 51, th.Panel.r, th.Panel.g, th.Panel.b)
		drawLine(hdc, 1, 51, w-1, 51, 1, th.Border.r, th.Border.g, th.Border.b)
		zInfo := d.unidad
		if zInfo == "" {
			zInfo = d.tipo
		}
		bx := int32(10)
		if g.viewOrigPreview {
			oW := uiPx32(104)
			drawEdgeGlowPill(hdc, bx, 34, bx+oW, 48, 4, rgbColor{0xF5, 0x9E, 0x0B})
			drawTextAt(hdc, g.fontMono, tr("badge_orig_view", "ORIGINAL (O)"), bx, 34, bx+oW, 48, 0xFE, 0xF3, 0xC7, gDTCenter|gDTVCenter|gDTSingleLine)
			bx += oW + uiPx32(8)
		}
		if d.combustible != "" {
			fW := uiPx32(42)
			if d.combustible == "DSL" {
				drawEdgeGlowPill(hdc, bx, 34, bx+fW, 48, 4, rgbColor{0xF5, 0x9E, 0x0B})
				drawTextAt(hdc, g.fontMono, "DSL", bx, 34, bx+fW, 48, 0xFE, 0xF3, 0xC7, gDTCenter|gDTVCenter|gDTSingleLine)
			} else {
				drawEdgeGlowPill(hdc, bx, 34, bx+fW, 48, 4, rgbColor{0x38, 0xBD, 0xF8})
				drawTextAt(hdc, g.fontMono, "GAS", bx, 34, bx+fW, 48, 0xE0, 0xF2, 0xFE, gDTCenter|gDTVCenter|gDTSingleLine)
			}
			bx += fW + uiPx32(8)
		}
		banner := fmt.Sprintf("%s: %s", tr("z_cells", "Z (celdas)"), zInfo)
		if g.viewDiffMode == 1 {
			banner += "   |   [%] " + tr("view_pct_diff", "Difference % (Percent)")
		} else if g.viewDiffMode == 2 {
			banner += "   |   [Δ] " + tr("view_delta_diff", "Difference Δ (Delta)")
		}
		if g.diffOffset != 0 {
			banner += fmt.Sprintf("   |   Offset %+d", g.diffOffset)
		}
		if g.viewTranspose {
			banner += "   |   ⇄ " + tr("transposed", "Transpuesto (T)")
		} else if d.sugiereTransponer {
			banner += "   |   ⇄ " + tr("suggest_transpose", "Sugerido transponer (T)")
		}
		if d.numAnomalias > 0 {
			banner += "   |   ⚠ " + fmt.Sprintf(tr("isolated_peaks", "%d pico(s) aislado(s)"), d.numAnomalias)
		}
		drawTextAt(hdc, g.fontUI, banner, bx, 31, w-10, 51, th.Muted.r, th.Muted.g, th.Muted.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000)
		topY = 55
	}

	// En tablas 2D (filas >= 2) reservar franja vertical izquierda (22px) para el Eje Y;
	// en curvas 1D (1xN) y escalares (1x1) no existe Eje Y, así que eliminamos el espacio vacío.
	axisYBandW := int32(0)
	if d.filas >= 2 {
		axisYBandW = uiPx32(22)
	}
	axisXBandH := uiPx32(18)
	rowHdrLeft := int32(6)
	if axisYBandW > 0 {
		rowHdrLeft = axisYBandW + 4
	}
	leftX := rowHdrLeft + uiPx32(62)
	colHdrTop := topY + axisXBandH + 2
	sparkW := uiPx32(68) // columna de mini-barras por fila (estilo WinOLS 5)
	legendW := uiPx32(34)
	availW := w - leftX - sparkW - legendW - 20
	availH := h - colHdrTop - uiPx32(28)
	if availW < 80 || availH < 60 {
		return
	}
	z2 := g.zoom2D
	if z2 < 0.55 || z2 > 1.80 {
		z2 = 1.0
	}
	cellScale := effectiveMapCellScale()
	effScale := z2 * cellScale
	cellFont := g.fontUI
	axisFont := g.fontMono
	if effScale < 0.90 && g.fontCellCompact != 0 {
		cellFont = g.fontCellCompact
		axisFont = g.fontCellCompact
	}
	// Ancho mínimo dinámico basado en el texto real más largo de las celdas y cabeceras
	// para que ningún dígito se recorte en modo Raw, Phys, % o Δ (activando scroll horizontal si hace falta).
	minCellW := int32(math.Round(float64(uiPx32(42)) * cellScale))
	if minCellW < 24 {
		minCellW = 24
	}
	padCellText := int32(math.Round(12.0 * cellScale))
	if padCellText < 4 {
		padCellText = 4
	}
	sampleTxt := func(s string) {
		if s == "" {
			return
		}
		tw := medirAnchoTextoPx(hdc, cellFont, s) + padCellText
		if tw > minCellW {
			minCellW = tw
		}
	}
	if g.viewDiffMode == 1 {
		sampleTxt("+100.0%")
	} else if g.viewDiffMode == 2 {
		if g.viewPhys && d.tieneCM {
			sampleTxt(fmt.Sprintf("%+.*f", d.decimales, d.maxPhys-d.minPhys))
		} else if g.viewFloat {
			sampleTxt(fmt.Sprintf("%+.2f", d.maxV-d.minV))
		} else {
			sampleTxt(fmt.Sprintf("%+.0f", d.maxV-d.minV))
		}
	} else if g.viewPhys && d.tieneCM {
		sampleTxt(fmt.Sprintf("%.*f", d.decimales, d.maxPhys))
		sampleTxt(fmt.Sprintf("%.*f", d.decimales, d.minPhys))
	} else if g.viewFloat {
		sampleTxt(fmt.Sprintf("%.2f", d.maxV))
		sampleTxt(fmt.Sprintf("%.2f", d.minV))
	} else {
		sampleTxt(fmt.Sprintf("%.0f", d.maxV))
		sampleTxt(fmt.Sprintf("%.0f", d.minV))
	}
	if d.tieneAxisX {
		for _, axv := range d.axisX {
			hw := medirAnchoTextoPx(hdc, axisFont, formatAxisVal(axv)) + padCellText - 2
			if hw > minCellW {
				minCellW = hw
			}
		}
	}
	maxMinW := int32(math.Round(float64(uiPx32(96)) * cellScale))
	if maxMinW < 44 {
		maxMinW = 44
	}
	if minCellW > maxMinW {
		minCellW = maxMinW
	}
	cellW := int32(float64(availW/int32(d.cols)) * effScale)
	if cellW < minCellW {
		cellW = minCellW
	}
	maxCellW := int32(math.Round(float64(uiPx32(110)) * cellScale))
	if maxCellW < 56 {
		maxCellW = 56
	}
	if cellW > maxCellW {
		cellW = maxCellW
	}
	minCellH := int32(math.Round(float64(uiPx32(22)) * cellScale))
	if minCellH < 15 {
		minCellH = 15
	}
	maxCellH := int32(math.Round(float64(uiPx32(48)) * cellScale))
	if maxCellH < 26 {
		maxCellH = 26
	}
	cellH := int32(float64(availH/int32(d.filas)) * effScale)
	if cellH < minCellH {
		cellH = minCellH
	}
	if cellH > maxCellH {
		cellH = maxCellH
	}

	g.gridOriginX = leftX
	g.gridOriginY = colHdrTop + 20
	g.gridCellW = cellW
	g.gridCellH = cellH
	g.gridTotalR = d.filas
	g.gridTotalC = d.cols
	g.gridRowHdrLeft = rowHdrLeft
	g.gridColHdrTop = colHdrTop
	g.gridAxisXBandTop = topY
	g.gridAxisXBandBot = topY + axisXBandH
	g.gridAxisYBandR = axisYBandW + 2

	maxGridX := w - sparkW - legendW - 24
	visCols := 0
	for c := 0; c < d.cols; c++ {
		if leftX+int32(c)*cellW+cellW > maxGridX {
			break
		}
		visCols = c + 1
	}
	if visCols < 1 {
		visCols = 1
	}
	maxGridY := h - 18
	visRows := 0
	for r := 0; r < d.filas; r++ {
		y := colHdrTop + 20 + int32(r)*cellH
		if y+cellH > maxGridY {
			break
		}
		visRows = r + 1
	}
	if visRows < 1 {
		visRows = 1
	}
	g.gridRows = visRows
	g.gridCols = visCols

	maxRowOff := d.filas - visRows
	if maxRowOff < 0 {
		maxRowOff = 0
	}
	if g.gridRowOff > maxRowOff {
		g.gridRowOff = maxRowOff
	}
	if g.gridRowOff < 0 {
		g.gridRowOff = 0
	}
	maxColOff := d.cols - visCols
	if maxColOff < 0 {
		maxColOff = 0
	}
	if g.gridColOff > maxColOff {
		g.gridColOff = maxColOff
	}
	if g.gridColOff < 0 {
		g.gridColOff = 0
	}

	gridRightX := leftX + int32(visCols)*cellW - 2
	if gridRightX < leftX+40 {
		gridRightX = leftX + 40
	}

	// Franja horizontal superior del Eje X centrada exactamente sobre sus columnas
	axXTitle := d.axisXLabel
	if axXTitle == "" {
		if d.filas == 1 && d.cols == 1 {
			axXTitle = tr("scalar_1x1", "Escalar (1×1)")
		} else {
			axXTitle = tr("axis_x_cols", "Eje X (Cols)")
		}
	}
	// Franja horizontal superior del Eje X con colores técnicos
	drawGlassSurface(hdc, leftX+1, topY, gridRightX, topY+axisXBandH, 4,
		rgbColor{0x1A, 0x28, 0x3E}, rgbColor{0x12, 0x1B, 0x2B},
		rgbColor{0x2A, 0x44, 0x69}, rgbColor{0x3F, 0x66, 0x9C}, true)
	if d.filas == 1 && d.cols == 1 {
		drawTextAt(hdc, g.fontMono, axXTitle, leftX+4, topY, gridRightX-4, topY+axisXBandH, 0x7D, 0xD3, 0xFC, gDTCenter|gDTVCenter|gDTSingleLine)
	} else {
		drawTextAt(hdc, g.fontMono, "←  "+axXTitle+"  →", leftX+4, topY, gridRightX-4, topY+axisXBandH, 0x7D, 0xD3, 0xFC, gDTCenter|gDTVCenter|gDTSingleLine)
	}

	// Esquina superior izquierda: etiqueta limpia de unidad Z o Y\X
	fillSolidRect(hdc, rowHdrLeft, topY, leftX-3, colHdrTop+18, th.Panel.r, th.Panel.g, th.Panel.b)
	cornerTxt := "Y \\ X"
	if d.filas == 1 && d.cols == 1 {
		cornerTxt = tr("value_lbl", "Valor")
	} else if d.filas == 1 {
		cornerTxt = "1D"
	} else if d.unidad != "" && len(d.unidad) <= 7 {
		cornerTxt = d.unidad
	}
	drawTextAt(hdc, g.fontMono, cornerTxt, rowHdrLeft, topY, leftX-3, colHdrTop+18, th.Muted.r, th.Muted.g, th.Muted.b, gDTCenter|gDTVCenter|gDTSingleLine)

	// Cabeceras de columna (colores técnicos azul claro + resaltado de columna activa estilo WinOLS 5)
	for vc := 0; vc < visCols; vc++ {
		c := g.gridColOff + vc
		x := leftX + int32(vc)*cellW
		if c == g.selCol {
			hiBg := blendRGB(th.Panel, th.Accent, 0.28)
			fillSolidRect(hdc, x+1, colHdrTop, x+cellW-2, colHdrTop+18, hiBg.r, hiBg.g, hiBg.b)
			drawLine(hdc, x+2, colHdrTop+17, x+cellW-3, colHdrTop+17, 2, 0xFF, 0xFF, 0xFF)
		} else {
			fillSolidRect(hdc, x+1, colHdrTop, x+cellW-2, colHdrTop+18, th.Panel.r, th.Panel.g, th.Panel.b)
		}
		colLbl := fmt.Sprintf("C%02d", c)
		if d.tieneAxisX && c < len(d.axisX) {
			colLbl = formatAxisVal(d.axisX[c])
		} else if d.filas == 1 && d.cols == 1 && d.unidad != "" {
			colLbl = d.unidad
		}
		axXCol := effectiveAxisTextColor(rgbColor{0xBA, 0xE6, 0xFD})
		drawTextAt(hdc, g.fontMono, colLbl, x+1, colHdrTop, x+cellW-2, colHdrTop+18, axXCol.r, axXCol.g, axXCol.b, gDTCenter|gDTVCenter|gDTSingleLine)
	}

	span := d.maxV - d.minV
	if span <= 1e-9 {
		span = 1
	}
	traceOv := g.obtenerOverlayCellTracing(d)

	sparkX := leftX + int32(visCols)*cellW + 8
	for vr := 0; vr < visRows; vr++ {
		r := g.gridRowOff + vr
		if r >= d.filas {
			break
		}
		y := colHdrTop + 20 + int32(vr)*cellH
		// Cabecera de fila: valores reales del Eje Y, o unidad Z en curvas 1D / escalares 1x1 + resaltado fila activa
		if r == g.selRow {
			hiBg := blendRGB(th.Panel, th.Accent, 0.28)
			fillSolidRect(hdc, rowHdrLeft, y+1, leftX-3, y+cellH-2, hiBg.r, hiBg.g, hiBg.b)
			drawLine(hdc, leftX-4, y+2, leftX-4, y+cellH-3, 2, 0xFF, 0xFF, 0xFF)
		} else {
			fillSolidRect(hdc, rowHdrLeft, y+1, leftX-3, y+cellH-2, th.Panel.r, th.Panel.g, th.Panel.b)
		}
		rowLbl := fmt.Sprintf("R%02d", r)
		if d.tieneAxisY && r < len(d.axisY) {
			rowLbl = formatAxisVal(d.axisY[r])
		} else if d.filas == 1 {
			if d.unidad != "" && len(d.unidad) <= 7 {
				rowLbl = "Z: " + d.unidad
			} else if d.cols == 1 {
				rowLbl = tr("value_lbl", "Valor")
			} else {
				rowLbl = tr("curve_lbl", "Curva")
			}
		}
		axYCol := effectiveAxisTextColor(rgbColor{0x6E, 0xE7, 0xB7})
		drawTextAt(hdc, g.fontMono, rowLbl, rowHdrLeft, y+1, leftX-3, y+cellH-2, axYCol.r, axYCol.g, axYCol.b, gDTCenter|gDTVCenter|gDTSingleLine)

		for vc := 0; vc < visCols; vc++ {
			c := g.gridColOff + vc
			if c >= d.cols {
				break
			}
			x := leftX + int32(vc)*cellW
			v := d.raw[r][c]
			t := (v - d.minV) / span
			if d.invertirColor {
				t = 1.0 - t
			}
			var cr, cg, cb uint8
			if d.esDivergente {
				cr, cg, cb = colorMapaDivergente(v, d.minV, d.maxV)
			} else {
				cr, cg, cb = colorMapaCalor(t)
			}
			fillSolidRect(hdc, x+1, y+1, x+cellW-2, y+cellH-2, cr, cg, cb)

			// Rango seleccionado en Tabla 2D (rectangular o máscara condicional) y celda activa
			inSel2D := g.celdaEnSeleccion2D(r, c)
			if r == g.selRow && c == g.selCol {
				// Sombreado sutil superior-inferior mezclando el color térmico con zafiro/platino
				baseC := rgbColor{cr, cg, cb}
				topC := blendRGB(baseC, rgbColor{0x6E, 0xA8, 0xFE}, 0.34)
				botC := blendRGB(baseC, rgbColor{0x1A, 0x29, 0x42}, 0.28)
				drawGlassSurface(hdc, x+1, y+1, x+cellW-2, y+cellH-2, 4,
					topC, botC, rgbColor{0x8E, 0xC5, 0xFF}, rgbColor{0xD6, 0xEA, 0xFF}, true)
				drawFeatherGlowLine(hdc, x+4, y+cellH-3, x+cellW-5, y+cellH-2, botC, rgbColor{0xA5, 0xD2, 0xFF})
			} else if inSel2D {
				baseC := rgbColor{cr, cg, cb}
				topC := blendRGB(baseC, rgbColor{0x5A, 0x93, 0xDC}, 0.24)
				botC := blendRGB(baseC, rgbColor{0x18, 0x25, 0x3A}, 0.18)
				drawGlassSurface(hdc, x+1, y+1, x+cellW-2, y+cellH-2, 3,
					topC, botC, rgbColor{0x5C, 0x8F, 0xD6}, rgbColor{0x88, 0xB8, 0xF5}, true)
			}

			// Indicador de anomalía / "isla" aislada (punto rubí con halo oscuro para contraste en cualquier celda)
			if r < len(d.anomalia) && c < len(d.anomalia[r]) && d.anomalia[r][c] {
				fillSolidRect(hdc, x+2, y+2, x+8, y+8, 0x16, 0x0A, 0x0C)
				fillSolidRect(hdc, x+3, y+3, x+7, y+7, 0xFF, 0x45, 0x3A)
			}

			// Indicador de celda modificada respecto a original (K7: resaltado alto contraste con marco direccional + esquina)
			diffRawCell := v - d.orig[r][c]
			if math.Abs(diffRawCell) > 1e-6 {
				var dr, dg, db uint8
				if diffRawCell > 0 {
					dr, dg, db = 0x22, 0xC5, 0x5E // Verde vivo: valor incrementado
				} else {
					dr, dg, db = 0xFB, 0x71, 0x85 // Coral/rojo vivo: valor reducido
				}
				// Tinte sutil de fondo + doble marco de alto contraste + marcador ámbar/direccional de esquina
				tinted := blendRGB(rgbColor{cr, cg, cb}, rgbColor{dr, dg, db}, 0.24)
				if !(r == g.selRow && c == g.selCol) && !inSel2D {
					fillSolidRect(hdc, x+1, y+1, x+cellW-2, y+cellH-2, tinted.r, tinted.g, tinted.b)
				}
				frameSolidRect(hdc, x+1, y+1, x+cellW-2, y+cellH-2, dr, dg, db)
				frameSolidRect(hdc, x+2, y+2, x+cellW-3, y+cellH-3, 0xFB, 0xBF, 0x24)
				fillSolidRect(hdc, x+cellW-10, y+2, x+cellW-3, y+9, 0x1F, 0x14, 0x05)
				fillSolidRect(hdc, x+cellW-9, y+3, x+cellW-4, y+8, 0xFB, 0xBF, 0x24)
			}

			// Fase 5: Live Cell Tracing 2D (rastro visitado, celda activa del cursor y alerta rubí de picado/knock)
			if traceOv != nil && r < traceOv.Rows && c < traceOv.Cols {
				hits := traceOv.HitCount[r][c]
				kd := traceOv.MaxKnock[r][c]
				if hits > 0 {
					frameSolidRect(hdc, x+2, y+2, x+cellW-3, y+cellH-3, 0x22, 0xD3, 0xEE)
				}
				if kd >= 1.5 {
					frameSolidRect(hdc, x+1, y+1, x+cellW-2, y+cellH-2, 0xFF, 0x3B, 0x30)
					fillSolidRect(hdc, x+2, y+cellH-9, x+9, y+cellH-2, 0xFF, 0x3B, 0x30)
				}
				if traceOv.HasActive && traceOv.ActivePoint.MapRow == r && traceOv.ActivePoint.MapCol == c {
					frameSolidRect(hdc, x, y, x+cellW-1, y+cellH-1, 0x67, 0xE8, 0xF9)
					frameSolidRect(hdc, x+1, y+1, x+cellW-2, y+cellH-2, 0xFF, 0xFF, 0xFF)
				}
			}

			var txt string
			txtR, txtG, txtB := uint8(0xF8), uint8(0xFA), uint8(0xFC)
			curCell, refCell := v, d.orig[r][c]
			if g.viewPhys && d.tieneCM && r < len(d.origPhys) && c < len(d.origPhys[r]) {
				curCell, refCell = d.phys[r][c], d.origPhys[r][c]
			}
			if g.viewDiffMode == 1 {
				diff := curCell - refCell
				if math.Abs(diff) <= 1e-6 {
					if cellW < 50 {
						txt = "0%"
					} else {
						txt = "0.0%"
					}
					txtR, txtG, txtB = 0x94, 0xA3, 0xB8
				} else if math.Abs(refCell) > 1e-9 {
					pct := (diff / math.Abs(refCell)) * 100.0
					if cellW < 54 || math.Abs(pct-math.Round(pct)) < 0.05 || math.Abs(pct) >= 10.0 {
						txt = fmt.Sprintf("%+.0f%%", pct)
					} else {
						txt = fmt.Sprintf("%+.1f%%", pct)
					}
					txtR, txtG, txtB = 0xFE, 0xF0, 0x8A
				} else {
					txt = fmt.Sprintf("%+.0f", diff)
					txtR, txtG, txtB = 0xFE, 0xF0, 0x8A
				}
			} else if g.viewDiffMode == 2 {
				diff := curCell - refCell
				if math.Abs(diff) <= 1e-6 {
					txt = "0"
					txtR, txtG, txtB = 0x94, 0xA3, 0xB8
				} else if g.viewPhys && d.tieneCM {
					txt = fmt.Sprintf("%+.*f", d.decimales, diff)
					txtR, txtG, txtB = 0xFE, 0xF0, 0x8A
				} else if g.viewFloat {
					txt = fmt.Sprintf("%+.2f", diff)
					txtR, txtG, txtB = 0xFE, 0xF0, 0x8A
				} else {
					txt = fmt.Sprintf("%+.0f", diff)
					txtR, txtG, txtB = 0xFE, 0xF0, 0x8A
				}
			} else if g.viewPhys && d.tieneCM {
				pv := d.phys[r][c]
				txt = fmt.Sprintf("%.*f", d.decimales, pv)
			} else if g.viewFloat {
				txt = fmt.Sprintf("%.2f", v)
			} else {
				txt = fmt.Sprintf("%.0f", v)
			}
			drawTextAt(hdc, cellFont, txt, x+2, y+1, x+cellW-3, y+cellH-2, txtR, txtG, txtB, gDTCenter|gDTVCenter|gDTSingleLine)
		}

		// Mini-gráfica de barras verticales por columna (exacto estilo WinOLS 5)
		if visCols > 0 && sparkX+sparkW < w-legendW-16 {
			innerW := sparkW - 6
			innerH := cellH - 6
			if innerH < 6 {
				innerH = 6
			}
			fillSolidRect(hdc, sparkX, y+2, sparkX+sparkW-2, y+cellH-2, 0x15, 0x19, 0x22)
			drawLine(hdc, sparkX+2, y+cellH-3, sparkX+sparkW-4, y+cellH-3, 1, 0x2B, 0x32, 0x40)
			barStep := float64(innerW) / float64(visCols)
			for vc := 0; vc < visCols; vc++ {
				c := g.gridColOff + vc
				if c >= d.cols {
					break
				}
				tc := (d.raw[r][c] - d.minV) / span
				if tc < 0 {
					tc = 0
				} else if tc > 1 {
					tc = 1
				}
				bh := int32(math.Round(float64(innerH) * tc))
				if bh < 1 {
					bh = 1
				}
				bx1 := sparkX + 2 + int32(float64(vc)*barStep)
				bx2 := sparkX + 2 + int32(float64(vc+1)*barStep) - 1
				if bx2 <= bx1 {
					bx2 = bx1 + 1
				}
				sr, sg, sb := colorMapaCalor(tc)
				fillSolidRect(hdc, bx1, y+cellH-3-bh, bx2, y+cellH-3, sr, sg, sb)
			}
		}
	}

	// Franja vertical izquierda del Eje Y (texto rotado 90°, solo si hay >=2 filas visibles)
	if visRows >= 2 {
		gridTopY := colHdrTop + 20
		gridBotY := gridTopY + int32(visRows)*cellH - 2
		if gridBotY > gridTopY+40 {
			drawGlassSurface(hdc, 4, gridTopY, axisYBandW+2, gridBotY, 4,
				rgbColor{0x13, 0x2D, 0x25}, rgbColor{0x0D, 0x1E, 0x19},
				rgbColor{0x22, 0x57, 0x47}, rgbColor{0x34, 0x82, 0x6A}, true)
			axYTitle := d.axisYLabel
			if axYTitle == "" {
				axYTitle = tr("axis_y_rows", "Eje Y")
			}
			drawVerticalText90(hdc, axYTitle, 4, gridTopY, axisYBandW+2, gridBotY, 0x6E, 0xE7, 0xB7)
		}
	}

	// Mini barra lateral por fila (Row Bar opcional en borde derecho de Tabla 2D)
	if g.viewRowBar && d.filas > 0 && d.cols > 0 {
		rbX1 := w - legendW - 62
		rbX2 := w - legendW - 24
		rbW := rbX2 - rbX1
		spanRow := d.maxV - d.minV
		if spanRow < 1e-9 {
			spanRow = 1
		}
		if rbW >= 24 {
			gridTopY := colHdrTop + 20
			for r := 0; r < visRows && g.gridRowOff+r < d.filas; r++ {
				rr := g.gridRowOff + r
				sum := 0.0
				for c := 0; c < d.cols && rr < len(d.raw) && c < len(d.raw[rr]); c++ {
					sum += d.raw[rr][c]
				}
				avg := sum / float64(d.cols)
				t := (avg - d.minV) / spanRow
				if t < 0 {
					t = 0
				} else if t > 1 {
					t = 1
				}
				ry1 := gridTopY + int32(r)*cellH + 3
				ry2 := gridTopY + int32(r+1)*cellH - 4
				if ry2 > ry1+2 {
					fillSolidRect(hdc, rbX1, ry1, rbX2, ry2, th.Panel.r, th.Panel.g, th.Panel.b)
					barW := int32(t * float64(rbW-2))
					if barW < 2 {
						barW = 2
					}
					cr, cg, cb := colorMapaCalor(t)
					fillSolidRect(hdc, rbX1+1, ry1+1, rbX1+1+barW, ry2-1, cr, cg, cb)
					frameSolidRect(hdc, rbX1, ry1, rbX2, ry2, th.Border.r, th.Border.g, th.Border.b)
				}
			}
		}
	}

	// Leyenda térmica vertical a la derecha
	lx := w - legendW - 4
	ly1 := colHdrTop + 20
	ly2 := h - 18
	if ly2 > ly1+40 {
		steps := 48
		sh := float64(ly2-ly1) / float64(steps)
		for i := 0; i < steps; i++ {
			t := 1.0 - float64(i)/float64(steps-1)
			cr, cg, cb := colorMapaCalor(t)
			yy1 := ly1 + int32(float64(i)*sh)
			yy2 := ly1 + int32(float64(i+1)*sh) + 1
			fillSolidRect(hdc, lx, yy1, lx+12, yy2, cr, cg, cb)
		}
		frameSolidRect(hdc, lx, ly1, lx+12, ly2, 0x3A, 0x3A, 0x44)
		maxLeg, minLeg := fmt.Sprintf("%.0f", d.maxV), fmt.Sprintf("%.0f", d.minV)
		if g.viewPhys && d.tieneCM {
			maxLeg, minLeg = fmt.Sprintf("%.*f", d.decimales, d.maxPhys), fmt.Sprintf("%.*f", d.decimales, d.minPhys)
		}
		drawTextAt(hdc, g.fontMono, maxLeg, lx-40, ly1-16, w-3, ly1, 0xEC, 0xEE, 0xF2, gDTRight|gDTVCenter|gDTSingleLine)
		drawTextAt(hdc, g.fontMono, minLeg, lx-40, ly2+2, w-3, ly2+18, 0x8E, 0x92, 0x9B, gDTRight|gDTVCenter|gDTSingleLine)
	}

	// Marco y fondo oscuro uniforme alrededor del editor inline centrado (en Tri-View se dibuja en coordenadas del canvas principal)
	if !g.triViewActive {
		g.pintarMarcoEditorInline(hdc)
	}

	// Scrollbars oscuras interactivas (vertical y horizontal) cuando la tabla excede el área visible
	if traceOv != nil && traceOv.HasActive {
		ap := traceOv.ActivePoint
		badge := fmt.Sprintf("TRACE: %.0frpm | %.2fb | KR -%.1f° [%d,%d]", ap.RPM, ap.BoostBar, ap.KnockDeg, ap.MapRow, ap.MapCol)
		bw := int32(308)
		bx2 := w - 10
		bx1 := bx2 - bw
		if bx1 > leftX+180 {
			fillSolidRect(hdc, bx1, 29, bx2, 47, 0x0B, 0x29, 0x3A)
			bR, bG, bB := uint8(0x22), uint8(0xD3), uint8(0xEE)
			if ap.HasKnock {
				bR, bG, bB = 0xFF, 0x3B, 0x30
			}
			frameSolidRect(hdc, bx1, 29, bx2, 47, bR, bG, bB)
			drawTextAt(hdc, g.fontMono, badge, bx1+6, 29, bx2-6, 47, 0xE0, 0xF2, 0xFE, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000)
		}
	}
	gridTopY := colHdrTop + 20
	gridBotY := gridTopY + int32(visRows)*cellH - 2
	if d.filas > visRows {
		sbX1 := w - legendW - 20
		g.dibujarScrollbarVerticalCanvas(hdc, sbX1, gridTopY, sbX1+12, gridBotY, int64(g.gridRowOff), int64(visRows), int64(d.filas))
	}
	if d.cols > visCols {
		g.dibujarScrollbarHorizontalCanvas(hdc, leftX, gridBotY+3, gridRightX, gridBotY+15, int64(g.gridColOff), int64(visCols), int64(d.cols))
	}
}

// pintarMarcoEditorInline dibuja el fondo oscuro y el marco de acento de 2px alrededor de g.edtCellInline.
func (g *guiAppState) pintarMarcoEditorInline(hdc syscall.Handle) {
	if !g.inlineCellActive || g.inlineBoxRect.Right <= g.inlineBoxRect.Left || g.inlineBoxRect.Bottom <= g.inlineBoxRect.Top {
		return
	}
	th := currentTheme()
	edBg := darkenRGB(th.Bg, 0.12)
	bx1, by1, bx2, by2 := g.inlineBoxRect.Left, g.inlineBoxRect.Top, g.inlineBoxRect.Right, g.inlineBoxRect.Bottom
	fillSolidRect(hdc, bx1, by1, bx2, by2, edBg.r, edBg.g, edBg.b)
	bd := th.Accent
	if g.inlineEditKind == 1 || g.inlineEditKind == 3 {
		bd = rgbColor{0x38, 0xBD, 0xF8}
	} else if g.inlineEditKind == 2 {
		bd = rgbColor{0x34, 0xD3, 0x99}
	}
	frameSolidRect(hdc, bx1, by1, bx2, by2, bd.r, bd.g, bd.b)
	frameSolidRect(hdc, bx1+1, by1+1, bx2-1, by2-1, bd.r, bd.g, bd.b)
}

var fnTextOutW = g32.NewProc("TextOutW")

// drawVerticalText90 dibuja texto nítido rotado 90° antihorario (de abajo hacia arriba),
// centrado dentro del rectángulo [x1,y1,x2,y2] para rotular el eje vertical Y en Tabla 2D.
func drawVerticalText90(hdc syscall.Handle, text string, x1, y1, x2, y2 int32, r, g, b uint8) {
	if text == "" {
		return
	}
	face, _ := syscall.UTF16PtrFromString("Geist Mono")
	hFont, _, _ := fnCreateFontW.Call(
		uintptr(^uint32(12)+1), // -13px
		0,
		900, // escapement 90°
		900, // orientation 90°
		600, // SemiBold
		0, 0, 0,
		1, 0, 0, 5, 0,
		uintptr(unsafe.Pointer(face)),
	)
	if hFont == 0 {
		return
	}
	defer fnDeleteObject.Call(hFont)
	oldF, _, _ := fnSelectObject.Call(uintptr(hdc), hFont)
	defer fnSelectObject.Call(uintptr(hdc), oldF)

	u16, _ := syscall.UTF16FromString(text)
	if len(u16) <= 1 {
		return
	}
	var sz struct{ cx, cy int32 }
	fnGetTextExtentPoint32.Call(uintptr(hdc), uintptr(unsafe.Pointer(&u16[0])), uintptr(len(u16)-1), uintptr(unsafe.Pointer(&sz)))

	fnSetBkMode.Call(uintptr(hdc), 1) // TRANSPARENT
	fnSetTextColor.Call(uintptr(hdc), uintptr(uint32(r)|uint32(g)<<8|uint32(b)<<16))
	// Si el texto vertical excede la altura disponible, truncar limpiamente con "..."
	availH := y2 - y1 - 8
	if availH > 20 && sz.cx > availH {
		runes := []rune(text)
		for len(runes) > 3 {
			runes = runes[:len(runes)-1]
			cand := string(runes) + "…"
			u16c, _ := syscall.UTF16FromString(cand)
			if len(u16c) > 1 {
				fnGetTextExtentPoint32.Call(uintptr(hdc), uintptr(unsafe.Pointer(&u16c[0])), uintptr(len(u16c)-1), uintptr(unsafe.Pointer(&sz)))
				if sz.cx <= availH {
					u16 = u16c
					break
				}
			}
		}
	}
	tx := x1 + (x2-x1-sz.cy)/2
	ty := y1 + (y2-y1+sz.cx)/2
	if ty > y2-4 {
		ty = y2 - 4
	}
	fnTextOutW.Call(uintptr(hdc), uintptr(tx), uintptr(ty), uintptr(unsafe.Pointer(&u16[0])), uintptr(len(u16)-1))
}

func medirAnchoTextoPx(hdc syscall.Handle, font syscall.Handle, txt string) int32 {
	if txt == "" || hdc == 0 {
		return 0
	}
	u16, err := syscall.UTF16FromString(txt)
	if err != nil || len(u16) <= 1 {
		return 0
	}
	var oldF uintptr
	if font != 0 {
		oldF, _, _ = fnSelectObject.Call(uintptr(hdc), uintptr(font))
	}
	var rc gRect
	// DT_CALCRECT (0x0400) | DT_SINGLELINE (0x0020) | DT_NOPREFIX (0x0800)
	fnDrawTextW.Call(uintptr(hdc), uintptr(unsafe.Pointer(&u16[0])), uintptr(len(u16)-1), uintptr(unsafe.Pointer(&rc)), 0x0400|0x0020|0x0800)
	if oldF != 0 {
		fnSelectObject.Call(uintptr(hdc), oldF)
	}
	return rc.Right - rc.Left
}

func (g *guiAppState) pintarGrafica2D(hdc syscall.Handle, w, h int32, d *mapGridData) {
	g.pintarGrafica2DHD(hdc, w, h, d)
}

func (g *guiAppState) pintarGrafica2DLegacy(hdc syscall.Handle, w, h int32, d *mapGridData) {
	th := currentTheme()
	// Subcabecera dedicada FUERA del área de curvas (y=31..56): cero texto sobre las gráficas
	fillSolidRect(hdc, 1, 31, w-1, 56, th.Panel.r, th.Panel.g, th.Panel.b)
	drawLine(hdc, 1, 56, w-1, 56, 1, th.Border.r, th.Border.g, th.Border.b)

	usarPhys := d.tieneCM && (g.viewPhys || (d.unidad != "" && d.unidad != "raw"))
	fmtVal2D := func(v float64) string {
		av := math.Abs(v)
		if av >= 100 || (av >= 5 && math.Abs(v-math.Round(v)) < 0.05) {
			return fmt.Sprintf("%.0f", v)
		}
		if av >= 10 {
			return fmt.Sprintf("%.1f", v)
		}
		return fmt.Sprintf("%.2f", v)
	}

	r := g.selRow
	selV := d.raw[r][g.selCol]
	selDisp := selV
	zMinDisp, zMaxDisp := d.minV, d.maxV
	if usarPhys && len(d.phys) > r && len(d.phys[r]) > g.selCol {
		selDisp = d.phys[r][g.selCol]
		if d.maxPhys > d.minPhys {
			zMinDisp, zMaxDisp = d.minPhys, d.maxPhys
		}
	}
	zSpanDisp := zMaxDisp - zMinDisp
	if math.Abs(zSpanDisp) < 1e-9 {
		zSpanDisp = 1
	}
	unitSuf := ""
	if d.unidad != "" && d.unidad != "raw" {
		unitSuf = " " + d.unidad
	}

	// Indicadores de leyenda ordenados en la subcabecera (con medidas reales)
	bx := int32(10)
	if d.combustible != "" {
		if d.combustible == "DSL" {
			fillSolidRect(hdc, bx, 36, bx+36, 51, 0x3B, 0x26, 0x0A)
			frameSolidRect(hdc, bx, 36, bx+36, 51, 0xF5, 0x9E, 0x0B)
			drawTextAt(hdc, g.fontMono, "DSL", bx, 36, bx+36, 51, 0xFE, 0xF3, 0xC7, gDTCenter|gDTVCenter|gDTSingleLine)
		} else {
			fillSolidRect(hdc, bx, 36, bx+36, 51, 0x12, 0x2D, 0x45)
			frameSolidRect(hdc, bx, 36, bx+36, 51, 0x38, 0xBD, 0xF8)
			drawTextAt(hdc, g.fontMono, "GAS", bx, 36, bx+36, 51, 0xBA, 0xE6, 0xFD, gDTCenter|gDTVCenter|gDTSingleLine)
		}
		bx += 44
	}
	rowTxt := fmt.Sprintf("%s: R%02d", tr("row_lbl", "Fila"), r)
	if d.tieneAxisY && r < len(d.axisY) {
		yName := d.axisYLabel
		if yName == "" {
			yName = "Y"
		}
		rowTxt = fmt.Sprintf("%s: %s", yName, formatAxisVal(d.axisY[r]))
	}
	xTxt := fmt.Sprintf("C%d", g.selCol)
	if d.tieneAxisX && g.selCol < len(d.axisX) {
		xTxt = formatAxisVal(d.axisX[g.selCol])
	}
	subTxt := fmt.Sprintf("%s   |   Sel (%s) = %s%s   |   %s: %s..%s%s (%dx%d)",
		rowTxt, xTxt, fmtVal2D(selDisp), unitSuf, tr("range_z", "Rango Z"), fmtVal2D(zMinDisp), fmtVal2D(zMaxDisp), unitSuf, d.filas, d.cols)
	drawTextAt(hdc, g.fontMono, subTxt, bx, 31, w-12, 56, 0xE2, 0xE8, 0xF0, gDTLeft|gDTVCenter|gDTSingleLine)

	// Reservar franja vertical izquierda (22px) para el título de Z y franja inferior (20px) para el título de X
	padL, padR, padT, padB := int32(94), int32(28), int32(66), int32(52)
	pw := w - padL - padR
	ph := h - padT - padB
	if pw < 80 || ph < 60 {
		return
	}
	g.chart2DPlotL = padL
	g.chart2DPlotT = padT
	g.chart2DPlotW = pw
	g.chart2DPlotH = ph
	g.chart2DMinV = d.minV
	g.chart2DMaxV = d.maxV

	plotBg := darkenRGB(th.Bg, 0.14)
	fillSolidRect(hdc, padL, padT, padL+pw, padT+ph, plotBg.r, plotBg.g, plotBg.b)
	frameSolidRect(hdc, padL, padT, padL+pw, padT+ph, th.Border.r, th.Border.g, th.Border.b)

	// Franja vertical izquierda del Eje Z (texto rotado 90° en ámbar técnico)
	zTitle := "Z: " + d.tipo
	if d.unidad != "" {
		zTitle = "Z: " + d.unidad
	}
	fillSolidRect(hdc, 4, padT, 24, padT+ph, 0x24, 0x1B, 0x0E)
	frameSolidRect(hdc, 4, padT, 24, padT+ph, 0x6B, 0x4C, 0x15)
	drawVerticalText90(hdc, zTitle, 4, padT, 24, padT+ph, 0xFB, 0xBF, 0x24)

	span := d.maxV - d.minV
	if span <= 1e-9 {
		span = 1
	}

	gridC := th.GridLine()
	// Rejilla horizontal (5 divisiones con ticks numéricos físicos reales a la izquierda)
	for i := 0; i <= 4; i++ {
		y := padT + int32(float64(ph)*float64(i)/4.0)
		if i > 0 && i < 4 {
			drawLine(hdc, padL+1, y, padL+pw-1, y, 1, gridC.r, gridC.g, gridC.b)
		}
		drawLine(hdc, padL-4, y, padL, y, 1, 0x47, 0x55, 0x69)
		val := zMaxDisp - zSpanDisp*float64(i)/4.0
		drawTextAt(hdc, g.fontMono, fmtVal2D(val), 28, y-8, padL-7, y+8, 0xFB, 0xBF, 0x24, gDTRight|gDTVCenter|gDTSingleLine)
	}
	// Rejilla vertical por columnas + etiquetas numéricas reales del Eje X debajo del gráfico
	colStep := 1
	if d.cols > 16 {
		colStep = 2
	} else if d.cols > 8 && pw < 480 {
		colStep = 2
	}
	for c := 0; c < d.cols; c += colStep {
		x := padL
		if d.cols > 1 {
			x = padL + int32(float64(pw)*float64(c)/float64(d.cols-1))
		}
		if c > 0 && c < d.cols-1 {
			drawLine(hdc, x, padT+1, x, padT+ph-1, 1, gridC.r, gridC.g, gridC.b)
		}
		drawLine(hdc, x, padT+ph, x, padT+ph+4, 1, 0x47, 0x55, 0x69)
		colLbl := fmt.Sprintf("C%d", c)
		if d.tieneAxisX && c < len(d.axisX) {
			colLbl = formatAxisVal(d.axisX[c])
		}
		drawTextAt(hdc, g.fontMono, colLbl, x-24, padT+ph+6, x+24, padT+ph+22, 0x93, 0xC5, 0xFD, gDTCenter|gDTVCenter|gDTSingleLine)
	}
	// Franja horizontal inferior con el título real del Eje X
	xAxisTitle := tr("axis_x_cols", "Eje X (Cols)")
	if d.axisXLabel != "" {
		xAxisTitle = d.axisXLabel
	}
	xBarY1 := padT + ph + 26
	xBarY2 := xBarY1 + 18
	if xBarY2 > h-4 {
		xBarY2 = h - 4
		xBarY1 = xBarY2 - 18
	}
	fillSolidRect(hdc, padL, xBarY1, padL+pw, xBarY2, 0x12, 0x22, 0x33)
	frameSolidRect(hdc, padL, xBarY1, padL+pw, xBarY2, 0x1E, 0x4E, 0x6E)
	drawTextAt(hdc, g.fontMono, "←  "+xAxisTitle+"  →", padL+4, xBarY1, padL+pw-4, xBarY2, 0x7D, 0xD3, 0xFC, gDTCenter|gDTVCenter|gDTSingleLine)

	// Dibujar curvas de fondo (atenuadas para no saturar visualmente)
	for row := 0; row < d.filas; row++ {
		if row == g.selRow {
			continue
		}
		tRow := float64(row) / float64(maxInt(1, d.filas-1))
		cr, cg, cb := colorMapaCalor(tRow)
		// Atenuar 40% hacia el fondo para destacar claramente la fila activa
		cr = uint8(int(cr)*65/100 + 0x14*35/100)
		cg = uint8(int(cg)*65/100 + 0x17*35/100)
		cb = uint8(int(cb)*65/100 + 0x1F*35/100)
		for c := 0; c < d.cols-1; c++ {
			x1 := padL + int32(float64(pw)*float64(c)/float64(maxInt(1, d.cols-1)))
			x2 := padL + int32(float64(pw)*float64(c+1)/float64(maxInt(1, d.cols-1)))
			y1 := padT + ph - int32(float64(ph)*(d.raw[row][c]-d.minV)/span)
			y2 := padT + ph - int32(float64(ph)*(d.raw[row][c+1]-d.minV)/span)
			drawLine(hdc, x1, y1, x2, y2, 1, cr, cg, cb)
		}
	}

	// Área sombreada de diferencia ORI vs MOD + curva fantasma original
	if len(d.orig) > r && len(d.orig[r]) == d.cols && d.cols > 1 {
		hasAnyDiff := false
		for c := 0; c < d.cols; c++ {
			if math.Abs(d.raw[r][c]-d.orig[r][c]) > 1e-6 {
				hasAnyDiff = true
				break
			}
		}
		if hasAnyDiff {
			for c := 0; c < d.cols-1; c++ {
				x1 := padL + int32(float64(pw)*float64(c)/float64(d.cols-1))
				x2 := padL + int32(float64(pw)*float64(c+1)/float64(d.cols-1))
				ym1 := padT + ph - int32(float64(ph)*(d.raw[r][c]-d.minV)/span)
				ym2 := padT + ph - int32(float64(ph)*(d.raw[r][c+1]-d.minV)/span)
				yo1 := padT + ph - int32(float64(ph)*(d.orig[r][c]-d.minV)/span)
				yo2 := padT + ph - int32(float64(ph)*(d.orig[r][c+1]-d.minV)/span)
				if x2 > x1 {
					stepX := int32(3)
					for px := x1; px <= x2; px += stepX {
						t := float64(px-x1) / float64(x2-x1)
						ym := ym1 + int32(float64(ym2-ym1)*t)
						yo := yo1 + int32(float64(yo2-yo1)*t)
						if ym < yo {
							// MOD > ORI (incremento -> verde sutil)
							drawLine(hdc, px, ym, px, yo, 1, 0x16, 0x65, 0x34)
						} else if ym > yo {
							// MOD < ORI (reducción -> rojo sutil)
							drawLine(hdc, px, yo, px, ym, 1, 0x7F, 0x1D, 0x1D)
						}
					}
				}
				// Curva fantasma ORI en gris claro
				drawLine(hdc, x1, yo1, x2, yo2, 1, 0x94, 0xA3, 0xB8)
			}
		}
	}

	// Curva de la fila seleccionada destacada en cian técnico (#38BDF8) + nodos
	for c := 0; c < d.cols-1; c++ {
		x1 := padL + int32(float64(pw)*float64(c)/float64(maxInt(1, d.cols-1)))
		x2 := padL + int32(float64(pw)*float64(c+1)/float64(maxInt(1, d.cols-1)))
		y1 := padT + ph - int32(float64(ph)*(d.raw[r][c]-d.minV)/span)
		y2 := padT + ph - int32(float64(ph)*(d.raw[r][c+1]-d.minV)/span)
		drawLine(hdc, x1, y1, x2, y2, 2, 0x38, 0xBD, 0xF8)
	}
	for c := 0; c < d.cols; c++ {
		nx := padL
		if d.cols > 1 {
			nx = padL + int32(float64(pw)*float64(c)/float64(d.cols-1))
		}
		ny := padT + ph - int32(float64(ph)*(d.raw[r][c]-d.minV)/span)
		fillSolidRect(hdc, nx-2, ny-2, nx+3, ny+3, 0x38, 0xBD, 0xF8)
	}

	// Punto exacto de la celda seleccionada + línea guía vertical discreta
	sx := padL
	if d.cols > 1 {
		sx = padL + int32(float64(pw)*float64(g.selCol)/float64(d.cols-1))
	}
	sy := padT + ph - int32(float64(ph)*(selV-d.minV)/span)
	drawLine(hdc, sx, padT+1, sx, padT+ph-1, 1, 0x47, 0x55, 0x69)
	fillSolidRect(hdc, sx-5, sy-5, sx+6, sy+6, 0xF5, 0x9E, 0x0B)
	frameSolidRect(hdc, sx-5, sy-5, sx+6, sy+6, 0xFF, 0xFF, 0xFF)

	// Crosshair + tooltip flotante en vivo al pasar el ratón (hover)
	if g.chart2DHoverOn && g.chart2DHoverCol >= 0 && g.chart2DHoverCol < d.cols && d.cols > 1 {
		hc := g.chart2DHoverCol
		hx := padL + int32(float64(pw)*float64(hc)/float64(d.cols-1))
		hy := padT + ph - int32(float64(ph)*(d.raw[r][hc]-d.minV)/span)
		drawLine(hdc, hx, padT+1, hx, padT+ph-1, 1, 0x33, 0x41, 0x55)
		drawLine(hdc, padL+1, hy, padL+pw-1, hy, 1, 0x33, 0x41, 0x55)
		fillSolidRect(hdc, hx-3, hy-3, hx+4, hy+4, 0x38, 0xBD, 0xF8)
		frameSolidRect(hdc, hx-3, hy-3, hx+4, hy+4, 0xFF, 0xFF, 0xFF)

		hxLbl := fmt.Sprintf("C%d", hc)
		if d.tieneAxisX && hc < len(d.axisX) {
			hxLbl = formatAxisVal(d.axisX[hc])
		}
		hMod := d.raw[r][hc]
		if usarPhys && len(d.phys) > r && hc < len(d.phys[r]) {
			hMod = d.phys[r][hc]
		}
		tipLine1 := fmt.Sprintf("X:%s  MOD:%s%s", hxLbl, fmtVal2D(hMod), unitSuf)
		tipLine2 := ""
		if len(d.orig) > r && hc < len(d.orig[r]) {
			deltaRaw := d.raw[r][hc] - d.orig[r][hc]
			if math.Abs(deltaRaw) > 1e-6 {
				pct := 0.0
				if math.Abs(d.orig[r][hc]) > 1e-6 {
					pct = deltaRaw / math.Abs(d.orig[r][hc]) * 100.0
				}
				tipLine2 = fmt.Sprintf("ORI:%s  Δ:%+.1f (%+.1f%%)", fmtVal2D(d.orig[r][hc]), deltaRaw, pct)
			}
		}
		tw := int32(len([]rune(tipLine1))*7 + 18)
		if len([]rune(tipLine2))*7+18 > int(tw) {
			tw = int32(len([]rune(tipLine2))*7 + 18)
		}
		if tw < 130 {
			tw = 130
		}
		tipH := int32(22)
		if tipLine2 != "" {
			tipH = 38
		}
		tx := hx + 12
		ty := hy - tipH - 8
		if tx+tw > padL+pw-4 {
			tx = hx - tw - 12
		}
		if tx < padL+4 {
			tx = padL + 4
		}
		if ty < padT+4 {
			ty = hy + 10
		}
		fillSolidRect(hdc, tx, ty, tx+tw, ty+tipH, 0x0F, 0x17, 0x2A)
		frameSolidRect(hdc, tx, ty, tx+tw, ty+tipH, 0x38, 0xBD, 0xF8)
		if tipLine2 == "" {
			drawTextAt(hdc, g.fontMono, tipLine1, tx+6, ty, tx+tw-6, ty+tipH, 0xF8, 0xFA, 0xFC, gDTLeft|gDTVCenter|gDTSingleLine)
		} else {
			drawTextAt(hdc, g.fontMono, tipLine1, tx+6, ty+2, tx+tw-6, ty+19, 0xF8, 0xFA, 0xFC, gDTLeft|gDTVCenter|gDTSingleLine)
			drawTextAt(hdc, g.fontMono, tipLine2, tx+6, ty+19, tx+tw-6, ty+36, 0xFB, 0xBF, 0x24, gDTLeft|gDTVCenter|gDTSingleLine)
		}
	}
}

func clampByte(v float64) uint8 {
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return uint8(v)
}

func (g *guiAppState) pintarSuperficie3D(hdc syscall.Handle, w, h int32, d *mapGridData) {
	// Delega al motor 3D dedicado (Software Z-Buffer + Gouraud/Phong + Picking + Diff 3D,
	// con soporte opcional OpenGL opengl32.dll y fallback automático).
	g.renderSuperficie3DMotor(hdc, w, h, d)
}

func (g *guiAppState) pintarSuperficie3DLegacy(hdc syscall.Handle, w, h int32, d *mapGridData) {
	if d.filas < 2 || d.cols < 2 {
		drawTextAt(hdc, g.fontUI, "Superficie 3D requiere al menos 2×2 puntos. Selecciona un mapa 2D/3D.", 24, 50, w-24, 90, 0x94, 0xA3, 0xB8, gDTLeft|gDTVCenter|gDTSingleLine)
		return
	}
	span := d.maxV - d.minV
	if span <= 1e-9 {
		span = 1
	}

	// Subcabecera de telemetría 3D (y=31..54) fuera del área del gráfico
	fillSolidRect(hdc, 1, 31, w-1, 54, 0x16, 0x1A, 0x22)
	drawLine(hdc, 1, 54, w-1, 54, 1, 0x26, 0x2C, 0x38)
	yawDeg := int(math.Round(g.rot3DYaw * 180.0 / math.Pi))
	pitchDeg := int(math.Round(g.rot3DPitch * 180.0 / math.Pi))
	drawTextAt(hdc, g.fontMono,
		fmt.Sprintf("Escala Z: %.0f .. %.0f  |  Sel [%d,%d]=%.0f  |  Vista: Yaw %d° Pitch %d°",
			d.minV, d.maxV, g.selRow, g.selCol, d.raw[g.selRow][g.selCol], yawDeg, pitchDeg),
		12, 31, w-76, 54, 0x94, 0xA3, 0xB8, gDTLeft|gDTVCenter|gDTSingleLine)

	// Reservar margen derecho para la barra de escala térmica Z (66px)
	plotW := float64(w - 76)
	plotH := float64(h - 82)
	cx := plotW*0.52 + 12
	cy := 56.0 + plotH*0.53
	z3 := g.zoom3D
	if z3 < 0.55 || z3 > 2.20 {
		z3 = 1.0
	}
	scale := math.Min(plotW, plotH) * 0.70 * z3

	cosY := math.Cos(g.rot3DYaw)
	sinY := math.Sin(g.rot3DYaw)
	cosP := math.Cos(g.rot3DPitch)
	sinP := math.Sin(g.rot3DPitch)

	projNorm := func(u, v, zNorm float64) (int32, int32, float64) {
		nx := (u - 0.5) * 1.45
		ny := (v - 0.5) * 1.45
		nz := (zNorm - 0.38) * 0.82
		rx := nx*cosY - ny*sinY
		ry := nx*sinY + ny*cosY
		py := ry*cosP - nz*sinP
		pz := ry*sinP + nz*cosP
		persp := 2.6 / (2.6 + py + 1.15)
		sx := int32(cx + rx*scale*persp)
		sy := int32(cy - pz*scale*persp)
		return sx, sy, py
	}

	// 1) Rejilla base (z = 0) y paredes traseras de escala (u=0 y v=1) estilo MATLAB/WinOLS 5
	for k := 0; k <= 4; k++ {
		t := float64(k) / 4.0
		// Suelo
		ax1, ay1, _ := projNorm(t, 0, 0)
		ax2, ay2, _ := projNorm(t, 1, 0)
		drawLine(hdc, ax1, ay1, ax2, ay2, 1, 0x22, 0x28, 0x36)
		bx1, by1, _ := projNorm(0, t, 0)
		bx2, by2, _ := projNorm(1, t, 0)
		drawLine(hdc, bx1, by1, bx2, by2, 1, 0x22, 0x28, 0x36)
		// Líneas horizontales de altura Z en paredes traseras (u=0 y v=1)
		if k > 0 {
			p1x, p1y, _ := projNorm(0, 1, t)
			p2x, p2y, _ := projNorm(1, 1, t)
			drawLine(hdc, p1x, p1y, p2x, p2y, 1, 0x1E, 0x24, 0x32)
			q1x, q1y, _ := projNorm(1, 0, t)
			q2x, q2y, _ := projNorm(1, 1, t)
			drawLine(hdc, q1x, q1y, q2x, q2y, 1, 0x1E, 0x24, 0x32)
		}
	}
	// Ejes principales del cubo: X frontal (0,0)->(1,0), Y frontal (0,0)->(0,1), Z en esquina izquierda despejada (0,1)->(0,1,1)
	ox, oy, _ := projNorm(0, 0, 0)
	xx, xy, _ := projNorm(1, 0, 0)
	yx, yy, _ := projNorm(0, 1, 0)
	zx, zy, _ := projNorm(0, 1, 1)
	drawLine(hdc, ox, oy, xx, xy, 2, 0x38, 0xBD, 0xF8) // Eje X (Columnas)
	drawLine(hdc, ox, oy, yx, yy, 2, 0x34, 0xD3, 0x99) // Eje Y (Filas)
	drawLine(hdc, yx, yy, zx, zy, 2, 0xF5, 0x9E, 0x0B) // Eje Z (Valor, borde izquierdo libre)

	// Etiquetas numéricas de escala Z en el borde izquierdo libre (0%, 50%, 100%)
	for k := 0; k <= 4; k++ {
		t := float64(k) / 4.0
		tx, ty, _ := projNorm(0, 1, t)
		drawLine(hdc, tx-5, ty, tx, ty, 1, 0xF5, 0x9E, 0x0B)
		if k == 0 || k == 2 || k == 4 {
			zv := d.minV + span*t
			drawTextAt(hdc, g.fontMono, fmt.Sprintf("%.0f", zv), tx-62, ty-8, tx-8, ty+8, 0xFB, 0xBF, 0x24, gDTLeft|gDTVCenter|gDTSingleLine)
		}
	}
	// Etiquetas en ejes X e Y con nombres reales si existen
	lblX := fmt.Sprintf("X: Cols (C0..C%d)", d.cols-1)
	if d.axisXLabel != "" {
		lblX = "X: " + d.axisXLabel
	}
	lblY := fmt.Sprintf("Y Axis (R0..R%d)", d.filas-1)
	if d.axisYLabel != "" {
		lblY = "Y: " + d.axisYLabel
	}
	mxX, myX, _ := projNorm(0.55, 0, 0)
	drawTextAt(hdc, g.fontMono, lblX, mxX-40, myX+12, mxX+150, myX+28, 0x7D, 0xD3, 0xFC, gDTLeft|gDTVCenter|gDTSingleLine)
	mxY, myY, _ := projNorm(0, 0.45, 0)
	yLeft := mxY - 175
	if yLeft < 6 {
		yLeft = 6
	}
	drawTextAt(hdc, g.fontMono, lblY, yLeft, myY+12, mxY-6, myY+28, 0x6E, 0xE7, 0xB7, gDTRight|gDTVCenter|gDTSingleLine)

	// 2) Precalcular vértices de la superficie 3D
	ptsX := make([][]int32, d.filas)
	ptsY := make([][]int32, d.filas)
	ptsD := make([][]float64, d.filas)
	ptsZ := make([][]float64, d.filas)
	for r := 0; r < d.filas; r++ {
		ptsX[r] = make([]int32, d.cols)
		ptsY[r] = make([]int32, d.cols)
		ptsD[r] = make([]float64, d.cols)
		ptsZ[r] = make([]float64, d.cols)
		v := float64(r) / float64(d.filas-1)
		for c := 0; c < d.cols; c++ {
			u := float64(c) / float64(d.cols-1)
			z := (d.raw[r][c] - d.minV) / span
			ptsZ[r][c] = z
			ptsX[r][c], ptsY[r][c], ptsD[r][c] = projNorm(u, v, z)
		}
	}

	// 3) Quads con iluminación direccional Lambert (relieve y calidad profesional)
	type quad struct {
		r, c  int
		depth float64
		zAvg  float64
		shade float64
	}
	quads := make([]quad, 0, (d.filas-1)*(d.cols-1))
	dxStep := 1.45 / float64(d.cols-1)
	dyStep := 1.45 / float64(d.filas-1)
	for r := 0; r < d.filas-1; r++ {
		for c := 0; c < d.cols-1; c++ {
			dp := (ptsD[r][c] + ptsD[r][c+1] + ptsD[r+1][c+1] + ptsD[r+1][c]) * 0.25
			za := (ptsZ[r][c] + ptsZ[r][c+1] + ptsZ[r+1][c+1] + ptsZ[r+1][c]) * 0.25
			// Normal aproximada de la faceta para sombreado direccional
			dzx := ((ptsZ[r][c+1] + ptsZ[r+1][c+1]) - (ptsZ[r][c] + ptsZ[r+1][c])) * 0.41
			dzy := ((ptsZ[r+1][c] + ptsZ[r+1][c+1]) - (ptsZ[r][c] + ptsZ[r][c+1])) * 0.41
			nx, ny, nz := -dzx/dxStep, -dzy/dyStep, 1.0
			nLen := math.Sqrt(nx*nx + ny*ny + nz*nz)
			if nLen > 1e-6 {
				nx, ny, nz = nx/nLen, ny/nLen, nz/nLen
			}
			// Luz direccional suave desde arriba-izquierda
			dot := nx*(-0.35) + ny*(-0.28) + nz*(0.89)
			if dot < 0 {
				dot = 0
			}
			shade := 0.68 + 0.48*dot
			quads = append(quads, quad{r: r, c: c, depth: dp, zAvg: za, shade: shade})
		}
	}
	for i := 1; i < len(quads); i++ {
		cur := quads[i]
		j := i - 1
		for j >= 0 && quads[j].depth < cur.depth {
			quads[j+1] = quads[j]
			j--
		}
		quads[j+1] = cur
	}

	penWire, _, _ := fnCreatePen.Call(gPSSolid, 1, gRGB(0x16, 0x1A, 0x22))
	oldPen, _, _ := fnSelectObject.Call(uintptr(hdc), penWire)
	defer func() {
		fnSelectObject.Call(uintptr(hdc), oldPen)
		fnDeleteObject.Call(penWire)
	}()

	for _, q := range quads {
		cr, cg, cb := colorMapaCalor(q.zAvg)
		sr := clampByte(float64(cr) * q.shade)
		sg := clampByte(float64(cg) * q.shade)
		sb := clampByte(float64(cb) * q.shade)
		br, _, _ := fnCreateSolidBrush.Call(gRGB(sr, sg, sb))
		oldBr, _, _ := fnSelectObject.Call(uintptr(hdc), br)
		poly := [4]gPoint{
			{X: ptsX[q.r][q.c], Y: ptsY[q.r][q.c]},
			{X: ptsX[q.r][q.c+1], Y: ptsY[q.r][q.c+1]},
			{X: ptsX[q.r+1][q.c+1], Y: ptsY[q.r+1][q.c+1]},
			{X: ptsX[q.r+1][q.c], Y: ptsY[q.r+1][q.c]},
		}
		fnPolygon.Call(uintptr(hdc), uintptr(unsafe.Pointer(&poly[0])), 4)
		fnSelectObject.Call(uintptr(hdc), oldBr)
		fnDeleteObject.Call(br)
	}

	// 4) Drop-line + marcador de la celda seleccionada en 3D
	su := float64(g.selCol) / float64(d.cols-1)
	sv := float64(g.selRow) / float64(d.filas-1)
	bx, by, _ := projNorm(su, sv, 0)
	sx, sy := ptsX[g.selRow][g.selCol], ptsY[g.selRow][g.selCol]
	drawLine(hdc, bx, by, sx, sy, 1, 0x38, 0xBD, 0xF8)
	fillSolidRect(hdc, sx-5, sy-5, sx+6, sy+6, 0x38, 0xBD, 0xF8)
	frameSolidRect(hdc, sx-5, sy-5, sx+6, sy+6, 0xFF, 0xFF, 0xFF)

	// 5) Barra lateral de escala térmica Z con valores numéricos reales
	lx := w - 58
	ly1 := int32(72)
	ly2 := h - 38
	if ly2 > ly1+40 {
		steps := 48
		sh := float64(ly2-ly1) / float64(steps)
		for i := 0; i < steps; i++ {
			t := 1.0 - float64(i)/float64(steps-1)
			cr, cg, cb := colorMapaCalor(t)
			yA := ly1 + int32(float64(i)*sh)
			yB := ly1 + int32(float64(i+1)*sh) + 1
			fillSolidRect(hdc, lx, yA, lx+12, yB, cr, cg, cb)
		}
		frameSolidRect(hdc, lx, ly1, lx+12, ly2, 0x3B, 0x45, 0x59)
		drawTextAt(hdc, g.fontMono, fmt.Sprintf("%.0f", d.maxV), lx+15, ly1-6, w-4, ly1+10, 0xE2, 0xE8, 0xF0, gDTLeft|gDTVCenter|gDTSingleLine)
		drawTextAt(hdc, g.fontMono, fmt.Sprintf("%.0f", d.minV+span*0.5), lx+15, (ly1+ly2)/2-8, w-4, (ly1+ly2)/2+8, 0x94, 0xA3, 0xB8, gDTLeft|gDTVCenter|gDTSingleLine)
		drawTextAt(hdc, g.fontMono, fmt.Sprintf("%.0f", d.minV), lx+15, ly2-10, w-4, ly2+6, 0xE2, 0xE8, 0xF0, gDTLeft|gDTVCenter|gDTSingleLine)
	}

	drawTextAt(hdc, g.fontUI, "Arrastra con el ratón para rotar en 3D  |  Doble clic para centrar ángulo",
		12, h-22, w-70, h-4, 0x64, 0x74, 0x8B, gDTLeft|gDTVCenter|gDTSingleLine)
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func guiCanvasWndProc(hwnd syscall.Handle, msg uint32, wParam, lParam uintptr) uintptr {
	switch msg {
	case gWMEraseBkgnd:
		return 1 // Evita parpadeo al repintar con doble buffer
	case gWMCtlColorEdit:
		if guiApp != nil {
			th := currentTheme()
			edBg := darkenRGB(th.Bg, 0.12)
			trC, tgC, tbC := uint8(0xFF), uint8(0xFF), uint8(0xFF)
			if guiApp.inlineCellActive {
				if guiApp.inlineEditKind == 1 {
					trC, tgC, tbC = 0xE0, 0xF2, 0xFE
				} else if guiApp.inlineEditKind == 2 {
					trC, tgC, tbC = 0xD1, 0xFA, 0xE5
				}
			}
			fnSetTextColor.Call(wParam, gRGB(trC, tgC, tbC))
			fnSetBkColor.Call(wParam, gRGB(edBg.r, edBg.g, edBg.b))
			return uintptr(guiApp.brushEditor)
		}
	case gWMPaint:
		if guiApp != nil {
			guiApp.pintarCanvas(hwnd)
			return 0
		}
	case gWMCommand:
		if guiApp != nil && (wParam&0xFFFF) == idCtrlCellInline && ((wParam>>16)&0xFFFF) == gENKillFoc {
			if guiApp.inlineCellActive {
				guiApp.confirmarEdicionCeldaInline()
			}
			return 0
		}
	case gWMLButtonDown:
		if guiApp != nil {
			x := int32(int16(lParam & 0xFFFF))
			y := int32(int16((lParam >> 16) & 0xFFFF))
			if guiApp.inlineCellActive {
				guiApp.confirmarEdicionCeldaInline()
			}
			if guiApp.triViewMouseDown(hwnd, x, y) {
				return 0
			}
			if guiApp.canvasScrollbarMouseDown(hwnd, x, y) {
				return 0
			}
			// Píldoras contextuales en la cabecera del lienzo (G-P2-5 + T5)
			if y >= 0 && y <= 30 {
				if guiApp.tabActiva <= 2 && !guiApp.triViewActive {
					if ptInGRect(x, y, guiApp.hdrPillProps) {
						guiApp.abrirDialogoPropiedadesMapa()
						return 0
					}
					if ptInGRect(x, y, guiApp.hdrPillTriView) {
						guiApp.toggleTriView()
						return 0
					}
					if ptInGRect(x, y, guiApp.hdrPillDiffs) {
						guiApp.togglePanelDiferencias()
						return 0
					}
				} else if guiApp.tabActiva == 3 && !guiApp.triViewActive {
					if ptInGRect(x, y, guiApp.hexPillLeg) {
						guiApp.hexToggleLegend()
						return 0
					}
					if ptInGRect(x, y, guiApp.hexPillPtr) {
						guiApp.hexJumpPointerUnderCursor()
						return 0
					}
					if ptInGRect(x, y, guiApp.hexPillOrig) {
						guiApp.hexToggleRelOrigin()
						return 0
					}
					if ptInGRect(x, y, guiApp.hexPillBar) {
						guiApp.hexToggleCellBars()
						return 0
					}
					if ptInGRect(x, y, guiApp.hexPillPadZeros) {
						guiApp.hexTogglePadZeros()
						return 0
					}
					if ptInGRect(x, y, guiApp.hexPillRows) {
						guiApp.hexCycleRowDensity()
						return 0
					}
					if ptInGRect(x, y, guiApp.hexPillColsDec) {
						guiApp.hexAdjustCols(-1)
						return 0
					}
					if ptInGRect(x, y, guiApp.hexPillColsInc) {
						guiApp.hexAdjustCols(1)
						return 0
					}
					if ptInGRect(x, y, guiApp.hexPillFind) {
						guiApp.abrirDialogoBusquedaValores()
						return 0
					}
					if ptInGRect(x, y, guiApp.hexPillBin2D) {
						guiApp.abrirVista2DBinDesdeHex()
						return 0
					}
					if ptInGRect(x, y, guiApp.hexPillMaps) {
						guiApp.hexHideMapHighlight = !guiApp.hexHideMapHighlight
						fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
						return 0
					}
					if ptInGRect(x, y, guiApp.hexPillSelMode) {
						guiApp.hexToggleSelMode()
						return 0
					}
				}
			}
			if guiApp.tabActiva == 4 && guiApp.ecu == nil && guiApp.img == nil && guiApp.dash.infoTitulo == "" {
				if guiApp.welcomeHubClick(x, y) {
					return 0
				}
			}
			if guiApp.tabActiva == 0 && guiApp.gridCellW > 0 && guiApp.gridCellH > 0 {
				vc := int((x - guiApp.gridOriginX) / guiApp.gridCellW)
				vr := int((y - guiApp.gridOriginY) / guiApp.gridCellH)
				if x >= guiApp.gridOriginX && y >= guiApp.gridOriginY && vr >= 0 && vr < guiApp.gridRows && vc >= 0 && vc < guiApp.gridCols {
					r := guiApp.gridRowOff + vr
					c := guiApp.gridColOff + vc
					if r >= 0 && r < guiApp.gridTotalR && c >= 0 && c < guiApp.gridTotalC {
						fnSetFocus.Call(uintptr(hwnd))
						guiApp.limpiarMascaraSeleccion()
						shiftDown := int16(func() uintptr { r, _, _ := fnGetKeyState.Call(gVKShift); return r }()) < 0
						guiApp.selRow = r
						guiApp.selCol = c
						if !shiftDown {
							guiApp.selRowStart = r
							guiApp.selColStart = c
						}
						guiApp.drag2D = true
						fnSetCapture.Call(uintptr(hwnd))
						guiApp.sincronizarValorCeldaSeleccionada()
						fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
					}
				}
			} else if guiApp.tabActiva == 1 && guiApp.img != nil && (guiApp.viewBin2D || guiApp.ecu == nil || guiApp.selCharIdx < 0) {
				if guiApp.bin2DPlotW > 20 && x >= guiApp.bin2DPlotL && x <= guiApp.bin2DPlotL+guiApp.bin2DPlotW {
					fnSetFocus.Call(uintptr(hwnd))
					// Clic en slider de Zoom inferior
					if guiApp.bin2DZoomTrackX2 > guiApp.bin2DZoomTrackX1 &&
						x >= guiApp.bin2DZoomTrackX1-8 && x <= guiApp.bin2DZoomTrackX2+8 &&
						y >= guiApp.bin2DZoomTrackY1-4 && y <= guiApp.bin2DZoomTrackY2+4 {
						guiApp.bin2DZoomDragging = true
						guiApp.bin2DZoomDesdeX(x)
						fnSetCapture.Call(uintptr(hwnd))
						fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
					} else if guiApp.bin2DMiniY2 > guiApp.bin2DMiniY1 && y >= guiApp.bin2DMiniY1-4 && y <= guiApp.bin2DMiniY2+4 {
						// Clic en el minimapa inferior: saltar directamente a esa posición del binario
						guiApp.bin2DMiniDragging = true
						guiApp.bin2DSaltarPorMinimapa(x)
						fnSetCapture.Call(uintptr(hwnd))
						fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
					} else {
						a := guiApp.bin2DAddrFromX(x, guiApp.bin2DPlotL, guiApp.bin2DPlotW)
						guiApp.bin2DSelStart = a
						guiApp.bin2DSelEnd = a
						guiApp.bin2DSelValid = true
						guiApp.bin2DInspectAddr = a
						guiApp.bin2DInspectValid = true
						guiApp.bin2DDragging = true
						guiApp.bin2DActualizarEstadoPunto(a)
						fnSetCapture.Call(uintptr(hwnd))
						fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
					}
				}
			} else if guiApp.tabActiva == 1 && (guiApp.chart2DCols > 1 || guiApp.gridTotalC > 1) {
				padL := guiApp.chart2DPlotL
				pw := guiApp.chart2DPlotW
				if pw <= 20 {
					var rc gRect
					fnGetClientRect.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&rc)))
					padL = int32(94)
					pw = (rc.Right - rc.Left) - padL - int32(34)
				}
				if pw > 20 && x >= padL && x <= padL+pw {
					c := guiApp.chart2DColFromX(x)
					fnSetFocus.Call(uintptr(hwnd))
					shiftDown := int16(func() uintptr { r, _, _ := fnGetKeyState.Call(gVKShift); return r }()) < 0
					altDown := int16(func() uintptr { r, _, _ := fnGetKeyState.Call(0x12); return r }()) < 0 // VK_MENU (Alt)
					if shiftDown {
						// Shift+arrastre: seleccionar rango horizontal de columnas en la curva
						guiApp.selRowStart = guiApp.selRow
						guiApp.selColStart = c
						guiApp.selCol = c
						guiApp.dragChart2DRange = true
						guiApp.sincronizarValorCeldaSeleccionada()
						fnSetCapture.Call(uintptr(hwnd))
					} else {
						if nr := guiApp.chart2DPickRowAt(c, y); nr != guiApp.selRow {
							guiApp.selRow = nr
							guiApp.selRowStart = nr
							guiApp.selColStart = c
						}
						_, c0Sel, _, c1Sel := guiApp.rango2DSeleccionado()
						inRange := c1Sel > c0Sel && c >= c0Sel && c <= c1Sel && guiApp.selRow == guiApp.selRowStart
						guiApp.selCol = c
						if !inRange {
							guiApp.selRowStart = guiApp.selRow
							guiApp.selColStart = c
						}
						guiApp.sincronizarValorCeldaSeleccionada()
						guiApp.dragChart2DBell = altDown
						if guiApp.iniciarArrastreEdicionCelda(y, guiApp.chart2DMaxV-guiApp.chart2DMinV) {
							if altDown {
								guiApp.capturarVecindarioCampana2D()
							}
							guiApp.dragChart2D = true
							fnSetCapture.Call(uintptr(hwnd))
						}
					}
					fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
				}
			} else if guiApp.tabActiva == 2 {
				shiftDown := int16(func() uintptr { r, _, _ := fnGetKeyState.Call(gVKShift); return r }()) < 0
				ctrlDown := int16(func() uintptr { r, _, _ := fnGetKeyState.Call(gVKControl); return r }()) < 0
				if ctrlDown && !shiftDown {
					// T7: Ctrl+Arrastrar sobre superficie 3D dibuja rectángulo de selección de área
					guiApp.stop3DInertia(hwnd)
					fnSetFocus.Call(uintptr(hwnd))
					guiApp.drag3DBox = true
					guiApp.drag3DBoxStartX = x
					guiApp.drag3DBoxStartY = y
					guiApp.drag3DBoxCurX = x
					guiApp.drag3DBoxCurY = y
					fnSetCapture.Call(uintptr(hwnd))
					fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
				} else if shiftDown {
					if r, c, ok := guiApp.eng3D.pickCelda3D(x, y); ok {
						// Conservar selección múltiple heredada de Tabla 2D/3D si el clic cae dentro del rango seleccionado
						inExistingMulti := guiApp.celdasSeleccionadasCount(guiApp.gridTotalR, guiApp.gridTotalC) > 1 && guiApp.celdaEnSeleccion2D(r, c)
						if inExistingMulti {
							guiApp.selRow = r
							guiApp.selCol = c
						} else {
							guiApp.limpiarMascaraSeleccion()
							guiApp.selRow = r
							guiApp.selCol = c
							guiApp.selRowStart = r
							guiApp.selColStart = c
						}
						guiApp.sincronizarValorCeldaSeleccionada()
					}
					span := guiApp.eng3D.maxV - guiApp.eng3D.minV
					if span < 20 {
						span = 200
					}
					if guiApp.iniciarArrastreEdicionCelda(y, span) {
						fnSetFocus.Call(uintptr(hwnd))
						guiApp.drag3DEdit = true
						guiApp.drag3DStartX = x
						guiApp.drag3DStartY = y
						fnSetCapture.Call(uintptr(hwnd))
						fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
					}
				} else {
					guiApp.stop3DInertia(hwnd)
					guiApp.drag3D = true
					guiApp.drag3DStartX = x
					guiApp.drag3DStartY = y
					guiApp.dragLastX = x
					guiApp.dragLastY = y
					guiApp.drag3DLastMs = time.Now().UnixMilli()
					fnSetCapture.Call(uintptr(hwnd))
				}
			} else if guiApp.tabActiva == 3 && guiApp.img != nil {
				// Clic simple en etiqueta ▸ NombreMapa selecciona ese mapa dentro del propio Hexdump sin abandonarlo;
				// doble clic en la etiqueta (o menú contextual) lo abre en Tabla 2D / Pin.
				for _, mh := range guiApp.hexMapHitSpans {
					if ptInGRect(x, y, mh.rect) {
						fnSetFocus.Call(uintptr(hwnd))
						st := uint64(guiApp.hexStep())
						endA := mh.start
						if mh.end >= mh.start+st {
							endA = mh.end - st
						}
						guiApp.hexSelStart = guiApp.hexAlignAddr(mh.start, int(st))
						guiApp.hexSelEnd = guiApp.hexAlignAddr(endA, int(st))
						guiApp.hexSelValid = true
						guiApp.hexNibbleHas = false
						guiApp.hexSincronizarValorSeleccionado()
						fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
						guiApp.actualizarTituloYEstado(fmt.Sprintf("Hexdump: %s (0x%06X..0x%06X)", mh.name, mh.start, endA))
						return 0
					}
				}
				guiApp.hexSearchHlValid = false
				if guiApp.hexMiniRect.Right > guiApp.hexMiniRect.Left &&
					x >= guiApp.hexMiniRect.Left-1 && x <= guiApp.hexMiniRect.Right+1 &&
					y >= guiApp.hexMiniRect.Top && y <= guiApp.hexMiniRect.Bottom {
					fnSetFocus.Call(uintptr(hwnd))
					guiApp.hexMiniDragging = true
					guiApp.hexSaltarPorMinimapa(y)
					fnSetCapture.Call(uintptr(hwnd))
					fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
					return 0
				}
				// Clic sobre la columna de dirección (izquierda) selecciona la fila completa ("hilera")
				if x < uiHexStartX() && y >= uiHexTopY() && guiApp.hexViewRows > 0 {
					rowH := guiApp.hexViewRowH
					if rowH <= 0 {
						rowH = guiApp.hexEffectiveRowH()
					}
					row := int((y - uiHexTopY()) / rowH)
					if row >= 0 && row < guiApp.hexViewRows {
						step := guiApp.hexStep()
						perRow := guiApp.hexColsPerRow(step)
						rowBytes := uint64(perRow * step)
						rowStart := guiApp.hexViewAddr + uint64(row)*rowBytes
						rowEnd := rowStart + uint64((perRow-1)*step)
						for rowEnd > rowStart && !guiApp.hexAddrReadable(rowEnd, step) {
							rowEnd -= uint64(step)
						}
						if guiApp.hexAddrReadable(rowStart, step) {
							fnSetFocus.Call(uintptr(hwnd))
							shiftDown := int16(func() uintptr { r, _, _ := fnGetKeyState.Call(gVKShift); return r }()) < 0
							if shiftDown && guiApp.hexSelValid {
								guiApp.hexSelEnd = rowEnd
							} else {
								guiApp.hexSelStart = rowStart
								guiApp.hexSelEnd = rowEnd
								guiApp.hexSelValid = true
							}
							guiApp.hexDragging = true
							guiApp.hexNibbleHas = false
							fnSetCapture.Call(uintptr(hwnd))
							guiApp.hexSincronizarValorSeleccionado()
							fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
							return 0
						}
					}
				}
				if addr, ok := guiApp.hexHitTest(x, y, false); ok {
					fnSetFocus.Call(uintptr(hwnd))
					shiftDown := int16(func() uintptr { r, _, _ := fnGetKeyState.Call(gVKShift); return r }()) < 0
					if shiftDown && guiApp.hexSelValid {
						guiApp.hexSelEnd = addr
					} else {
						guiApp.hexSelStart = addr
						guiApp.hexSelEnd = addr
						guiApp.hexSelValid = true
					}
					guiApp.hexDragging = true
					guiApp.hexNibbleHas = false
					fnSetCapture.Call(uintptr(hwnd))
					guiApp.hexSincronizarValorSeleccionado()
					fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
				}
			}
			return 0
		}
	case gWMRButtonDown:
		if guiApp != nil && guiApp.tabActiva == 2 {
			rx := int32(int16(lParam & 0xFFFF))
			ry := int32(int16((lParam >> 16) & 0xFFFF))
			guiApp.pan3DDragging = true
			guiApp.pan3DStartX = rx
			guiApp.pan3DStartY = ry
			guiApp.pan3DLastX = rx
			guiApp.pan3DLastY = ry
			fnSetCapture.Call(uintptr(hwnd))
			return 0
		}
	case gWMRButtonUp:
		if guiApp != nil && guiApp.pan3DDragging {
			rx := int32(int16(lParam & 0xFFFF))
			ry := int32(int16((lParam >> 16) & 0xFFFF))
			guiApp.pan3DDragging = false
			fnReleaseCapture.Call()
			dx := rx - guiApp.pan3DStartX
			dy := ry - guiApp.pan3DStartY
			if dx*dx+dy*dy <= 25 {
				guiApp.mostrarMenuContextualCanvas(hwnd, rx, ry)
			}
			return 0
		}
		if guiApp != nil && (guiApp.tabActiva == 0 || guiApp.tabActiva == 1 || guiApp.tabActiva == 3) {
			x := int32(int16(lParam & 0xFFFF))
			y := int32(int16((lParam >> 16) & 0xFFFF))
			if guiApp.tabActiva == 3 {
				guiApp.hexContextMapIdx = -1
				for _, mh := range guiApp.hexMapHitSpans {
					if ptInGRect(x, y, mh.rect) {
						guiApp.hexContextMapIdx = mh.charIdx
						break
					}
				}
				if guiApp.hexContextMapIdx < 0 {
					if addr, ok := guiApp.hexHitTest(x, y, false); ok {
						guiApp.hexContextMapIdx = guiApp.buscarMapaEnDireccionHex(addr)
					}
				}
			}
			guiApp.mostrarMenuContextualCanvas(hwnd, x, y)
			return 0
		}
	case gWMMouseMove:
		if guiApp != nil {
			mx := int32(int16(lParam & 0xFFFF))
			my := int32(int16((lParam >> 16) & 0xFFFF))
			if guiApp.tabActiva == 4 && guiApp.ecu == nil && guiApp.img == nil && guiApp.dash.infoTitulo == "" {
				if guiApp.welcomeHubMouseMove(hwnd, mx, my) {
					return 0
				}
			} else if guiApp.welcomeHoverIdx != -1 {
				guiApp.welcomeHoverIdx = -1
			}
			if guiApp.triViewMouseMove(hwnd, mx, my) {
				return 0
			}
			if guiApp.canvasScrollbarMouseMove(hwnd, mx, my) {
				return 0
			}
		}
		if guiApp != nil && guiApp.pan3DDragging && guiApp.tabActiva == 2 {
			x := int32(int16(lParam & 0xFFFF))
			y := int32(int16((lParam >> 16) & 0xFFFF))
			guiApp.pan3DX += float64(x - guiApp.pan3DLastX)
			guiApp.pan3DY += float64(y - guiApp.pan3DLastY)
			guiApp.pan3DLastX = x
			guiApp.pan3DLastY = y
			fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			return 0
		}
		if guiApp != nil && guiApp.tabActiva == 1 && !guiApp.viewBin2D && !guiApp.dragChart2D && (guiApp.chart2DCols > 1 || guiApp.gridTotalC > 1) && guiApp.chart2DPlotW > 20 {
			x := int32(int16(lParam & 0xFFFF))
			y := int32(int16((lParam >> 16) & 0xFFFF))
			inPlot := x >= guiApp.chart2DPlotL && x <= guiApp.chart2DPlotL+guiApp.chart2DPlotW &&
				y >= guiApp.chart2DPlotT && y <= guiApp.chart2DPlotT+guiApp.chart2DPlotH
			if inPlot {
				hc := guiApp.chart2DColFromX(x)
				if !guiApp.chart2DHoverOn || guiApp.chart2DHoverCol != hc {
					guiApp.chart2DHoverOn = true
					guiApp.chart2DHoverCol = hc
					guiApp.chart2DHoverX = x
					guiApp.chart2DHoverY = y
					fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
				}
			} else if guiApp.chart2DHoverOn {
				guiApp.chart2DHoverOn = false
				fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			}
		}
		if guiApp != nil && guiApp.drag2D && guiApp.tabActiva == 0 && guiApp.gridCellW > 0 && guiApp.gridCellH > 0 {
			x := int32(int16(lParam & 0xFFFF))
			y := int32(int16((lParam >> 16) & 0xFFFF))
			vc := int((x - guiApp.gridOriginX) / guiApp.gridCellW)
			vr := int((y - guiApp.gridOriginY) / guiApp.gridCellH)
			if vr < 0 {
				vr = 0
			} else if vr >= guiApp.gridRows {
				vr = guiApp.gridRows - 1
			}
			if vc < 0 {
				vc = 0
			} else if vc >= guiApp.gridCols {
				vc = guiApp.gridCols - 1
			}
			r := guiApp.gridRowOff + vr
			c := guiApp.gridColOff + vc
			if r >= guiApp.gridTotalR {
				r = guiApp.gridTotalR - 1
			}
			if c >= guiApp.gridTotalC {
				c = guiApp.gridTotalC - 1
			}
			if r >= 0 && c >= 0 && (r != guiApp.selRow || c != guiApp.selCol) {
				guiApp.selRow = r
				guiApp.selCol = c
				guiApp.sincronizarValorCeldaSeleccionada()
				fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			}
			return 0
		}
		if guiApp != nil && guiApp.bin2DZoomDragging && guiApp.tabActiva == 1 {
			x := int32(int16(lParam & 0xFFFF))
			guiApp.bin2DZoomDesdeX(x)
			fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			return 0
		}
		if guiApp != nil && guiApp.bin2DMiniDragging && guiApp.tabActiva == 1 {
			x := int32(int16(lParam & 0xFFFF))
			guiApp.bin2DSaltarPorMinimapa(x)
			fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			return 0
		}
		if guiApp != nil && guiApp.bin2DDragging && guiApp.tabActiva == 1 {
			x := int32(int16(lParam & 0xFFFF))
			a := guiApp.bin2DAddrFromX(x, guiApp.bin2DPlotL, guiApp.bin2DPlotW)
			if a != guiApp.bin2DSelEnd {
				guiApp.bin2DSelEnd = a
				guiApp.bin2DInspectAddr = a
				guiApp.bin2DInspectValid = true
				fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			}
			return 0
		}
		// Hover en vivo sobre 2D Bin (crosshair + tooltip sin arrastrar)
		if guiApp != nil && guiApp.tabActiva == 1 && guiApp.img != nil && (guiApp.viewBin2D || guiApp.ecu == nil || guiApp.selCharIdx < 0) && !guiApp.bin2DDragging && !guiApp.bin2DMiniDragging {
			x := int32(int16(lParam & 0xFFFF))
			y := int32(int16((lParam >> 16) & 0xFFFF))
			inside := guiApp.bin2DPlotW > 20 && x >= guiApp.bin2DPlotL && x <= guiApp.bin2DPlotL+guiApp.bin2DPlotW && y >= guiApp.bin2DPlotT && y <= guiApp.bin2DPlotT+guiApp.bin2DPlotH
			if inside {
				a := guiApp.bin2DAddrFromX(x, guiApp.bin2DPlotL, guiApp.bin2DPlotW)
				if !guiApp.bin2DHoverOn || guiApp.bin2DHoverAddr != a {
					guiApp.bin2DHoverOn = true
					guiApp.bin2DHoverAddr = a
					fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
				}
			} else if guiApp.bin2DHoverOn {
				guiApp.bin2DHoverOn = false
				fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			}
		}
		if guiApp != nil && guiApp.dragChart2DRange && guiApp.tabActiva == 1 && (guiApp.chart2DCols > 1 || guiApp.gridTotalC > 1) && guiApp.chart2DPlotW > 20 {
			x := int32(int16(lParam & 0xFFFF))
			c := guiApp.chart2DColFromX(x)
			if c != guiApp.selCol {
				guiApp.selCol = c
				guiApp.sincronizarValorCeldaSeleccionada()
				fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			}
			return 0
		}
		if guiApp != nil && guiApp.dragChart2D && guiApp.tabActiva == 1 {
			y := int32(int16((lParam >> 16) & 0xFFFF))
			if guiApp.aplicarArrastreEdicionCelda(y, true) {
				fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			}
			return 0
		}
		if guiApp != nil && guiApp.drag3DEdit && guiApp.tabActiva == 2 {
			y := int32(int16((lParam >> 16) & 0xFFFF))
			if guiApp.aplicarArrastreEdicionCelda(y, false) {
				fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			}
			return 0
		}
		if guiApp != nil && guiApp.drag3DBox && guiApp.tabActiva == 2 {
			guiApp.drag3DBoxCurX = int32(int16(lParam & 0xFFFF))
			guiApp.drag3DBoxCurY = int32(int16((lParam >> 16) & 0xFFFF))
			fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			return 0
		}
		if guiApp != nil && guiApp.drag3D && guiApp.tabActiva == 2 {
			x := int32(int16(lParam & 0xFFFF))
			y := int32(int16((lParam >> 16) & 0xFFFF))
			dx := float64(x - guiApp.dragLastX)
			dy := float64(y - guiApp.dragLastY)
			guiApp.dragLastX = x
			guiApp.dragLastY = y
			dYaw := dx * 0.012
			dPitch := dy * 0.010
			guiApp.rot3DYaw += dYaw
			guiApp.rot3DPitch += dPitch
			if guiApp.rot3DPitch < 0.15 {
				guiApp.rot3DPitch = 0.15
			}
			if guiApp.rot3DPitch > 1.35 {
				guiApp.rot3DPitch = 1.35
			}
			guiApp.rot3DVelYaw = guiApp.rot3DVelYaw*0.45 + dYaw*0.55
			guiApp.rot3DVelPitch = guiApp.rot3DVelPitch*0.45 + dPitch*0.55
			guiApp.drag3DLastMs = time.Now().UnixMilli()
			fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			return 0
		}
		if guiApp != nil && guiApp.tabActiva == 2 && !guiApp.drag3D && !guiApp.drag3DEdit && !guiApp.drag3DBox && !guiApp.pan3DDragging {
			x := int32(int16(lParam & 0xFFFF))
			y := int32(int16((lParam >> 16) & 0xFFFF))
			if hr, hc, ok := guiApp.eng3D.pickCelda3D(x, y); ok {
				if !guiApp.hover3DOn || guiApp.hover3DRow != hr || guiApp.hover3DCol != hc {
					guiApp.hover3DOn = true
					guiApp.hover3DRow = hr
					guiApp.hover3DCol = hc
					fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
				}
			} else if guiApp.hover3DOn {
				guiApp.hover3DOn = false
				fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			}
		}
		if guiApp != nil && guiApp.hexMiniDragging && (guiApp.tabActiva == 3 || guiApp.triViewActive) {
			y := int32(int16((lParam >> 16) & 0xFFFF))
			guiApp.hexSaltarPorMinimapa(y)
			fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			return 0
		}
		if guiApp != nil && guiApp.hexDragging && guiApp.tabActiva == 3 {
			x := int32(int16(lParam & 0xFFFF))
			y := int32(int16((lParam >> 16) & 0xFFFF))
			if x < uiHexStartX() && guiApp.hexViewRows > 0 {
				rowH := guiApp.hexViewRowH
				if rowH <= 0 {
					rowH = guiApp.hexEffectiveRowH()
				}
				row := int((y - uiHexTopY()) / rowH)
				if row < 0 {
					row = 0
				} else if row >= guiApp.hexViewRows {
					row = guiApp.hexViewRows - 1
				}
				step := guiApp.hexStep()
				perRow := guiApp.hexColsPerRow(step)
				rowBytes := uint64(perRow * step)
				rowEnd := guiApp.hexViewAddr + uint64(row)*rowBytes + uint64((perRow-1)*step)
				for rowEnd > guiApp.hexViewAddr+uint64(row)*rowBytes && !guiApp.hexAddrReadable(rowEnd, step) {
					rowEnd -= uint64(step)
				}
				if guiApp.hexAddrReadable(rowEnd, step) && rowEnd != guiApp.hexSelEnd {
					guiApp.hexSelEnd = rowEnd
					guiApp.hexSincronizarValorSeleccionado()
					fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
				}
				return 0
			}
			if addr, ok := guiApp.hexHitTest(x, y, true); ok && addr != guiApp.hexSelEnd {
				guiApp.hexSelEnd = addr
				guiApp.hexSincronizarValorSeleccionado()
				fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			}
			return 0
		}
	case gWMLButtonUp:
		if guiApp != nil && guiApp.triViewMouseUp(hwnd, int32(int16(lParam&0xFFFF)), int32(int16((lParam>>16)&0xFFFF))) {
			return 0
		}
		if guiApp != nil && guiApp.canvasScrollbarMouseUp(hwnd) {
			return 0
		}
		if guiApp != nil && guiApp.drag2D {
			guiApp.drag2D = false
			fnReleaseCapture.Call()
			r0, c0, r1, c1 := guiApp.rango2DSeleccionado()
			cnt := (r1 - r0 + 1) * (c1 - c0 + 1)
			if cnt > 1 {
				guiApp.actualizarTituloYEstado(fmt.Sprintf(tr("st_2d_sel_range", "Tabla 2D selección: [%d,%d..%d,%d] (%d celdas) — usa Aplicar/+1%%/-1%%/Orig"), r0, c0, r1, c1, cnt))
			}
			return 0
		}
		if guiApp != nil && guiApp.bin2DZoomDragging {
			guiApp.bin2DZoomDragging = false
			fnReleaseCapture.Call()
			return 0
		}
		if guiApp != nil && guiApp.bin2DMiniDragging {
			guiApp.bin2DMiniDragging = false
			fnReleaseCapture.Call()
			return 0
		}
		if guiApp != nil && guiApp.bin2DDragging {
			guiApp.bin2DDragging = false
			fnReleaseCapture.Call()
			if guiApp.bin2DSelValid {
				lo, hi := guiApp.bin2DSelStart, guiApp.bin2DSelEnd
				if hi < lo {
					lo, hi = hi, lo
				}
				if lo == hi {
					guiApp.bin2DActualizarEstadoPunto(lo)
				} else {
					guiApp.actualizarTituloYEstado(fmt.Sprintf(tr("st_bin2d_sel", "Binario 2D: selección 0x%06X..0x%06X (%d B) — pulsa K para crear mapa"), lo, hi, hi-lo+uint64(guiApp.bin2DStep())))
				}
			}
			return 0
		}
		if guiApp != nil && guiApp.dragChart2DRange {
			guiApp.dragChart2DRange = false
			fnReleaseCapture.Call()
			fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			return 0
		}
		if guiApp != nil && guiApp.dragChart2D {
			guiApp.dragChart2D = false
			fnReleaseCapture.Call()
			guiApp.finalizarArrastreEdicionCelda(false)
			guiApp.dragChart2DBell = false
			return 0
		}
		if guiApp != nil && guiApp.drag3DBox {
			x := int32(int16(lParam & 0xFFFF))
			y := int32(int16((lParam >> 16) & 0xFFFF))
			guiApp.drag3DBox = false
			fnReleaseCapture.Call()
			dx := x - guiApp.drag3DBoxStartX
			dy := y - guiApp.drag3DBoxStartY
			if dx*dx+dy*dy <= 25 {
				// Clic simple con Ctrl: extender rango rectangular desde ancla hasta la celda tocada
				if r, c, ok := guiApp.eng3D.pickCelda3D(x, y); ok {
					guiApp.limpiarMascaraSeleccion()
					guiApp.selRow = r
					guiApp.selCol = c
					guiApp.sincronizarValorCeldaSeleccionada()
				}
			} else {
				// Selección por rectángulo sobre la superficie 3D: capturar todos los nodos dentro de la caja
				// Nota: pickVerts ya está en coordenadas de lienzo (incluye vpX/vpY), NO restar pickOffX/pickOffY.
				x0, x1 := guiApp.drag3DBoxStartX, x
				if x1 < x0 {
					x0, x1 = x1, x0
				}
				y0, y1 := guiApp.drag3DBoxStartY, y
				if y1 < y0 {
					y0, y1 = y1, y0
				}
				lx0 := float64(x0)
				lx1 := float64(x1)
				ly0 := float64(y0)
				ly1 := float64(y1)
				minR, maxR, minC, maxC := 1<<30, -1, 1<<30, -1
				mask := map[[2]int]bool{}
				for _, pv := range guiApp.eng3D.pickVerts {
					if pv.x >= lx0 && pv.x <= lx1 && pv.y >= ly0 && pv.y <= ly1 {
						mask[[2]int{pv.row, pv.col}] = true
						if pv.row < minR {
							minR = pv.row
						}
						if pv.row > maxR {
							maxR = pv.row
						}
						if pv.col < minC {
							minC = pv.col
						}
						if pv.col > maxC {
							maxC = pv.col
						}
					}
				}
				if len(mask) > 0 {
					guiApp.selMask = mask
					guiApp.selRowStart, guiApp.selColStart = minR, minC
					guiApp.selRow, guiApp.selCol = maxR, maxC
					guiApp.sincronizarValorCeldaSeleccionada()
					guiApp.actualizarTituloYEstado(fmt.Sprintf(tr("st_3d_sel_area", "3D selection: %d cell(s) — Shift+Drag, +/-, Enter or Shift+5 to edit Z"), len(mask)))
				}
			}
			fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			return 0
		}
		if guiApp != nil && guiApp.drag3DEdit {
			x := int32(int16(lParam & 0xFFFF))
			y := int32(int16((lParam >> 16) & 0xFFFF))
			dx := x - guiApp.drag3DStartX
			dy := y - guiApp.drag3DStartY
			wasMoved := guiApp.dragEditMoved
			guiApp.drag3DEdit = false
			fnReleaseCapture.Call()
			guiApp.finalizarArrastreEdicionCelda(true)
			if !wasMoved && dx*dx+dy*dy <= 25 {
				// Shift+Clic sin arrastre en 3D: extender selección rectangular al nodo clicado
				if r, c, ok := guiApp.eng3D.pickCelda3D(x, y); ok {
					guiApp.limpiarMascaraSeleccion()
					guiApp.selRow = r
					guiApp.selCol = c
					guiApp.sincronizarValorCeldaSeleccionada()
					fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
				}
			}
			return 0
		}
		if guiApp != nil && guiApp.drag3D {
			x := int32(int16(lParam & 0xFFFF))
			y := int32(int16((lParam >> 16) & 0xFFFF))
			dx := x - guiApp.drag3DStartX
			dy := y - guiApp.drag3DStartY
			guiApp.drag3D = false
			fnReleaseCapture.Call()
			// Si fue clic sin arrastre (<5px), aplicar Picking 3D (con Ctrl o Alt extiende selección de rango en 3D)
			if dx*dx+dy*dy <= 25 && guiApp.tabActiva == 2 {
				guiApp.stop3DInertia(hwnd)
				if r, c, ok := guiApp.eng3D.pickCelda3D(x, y); ok {
					ctrlDown := int16(func() uintptr { rv, _, _ := fnGetKeyState.Call(gVKControl); return rv }()) < 0
					guiApp.limpiarMascaraSeleccion()
					guiApp.selRow = r
					guiApp.selCol = c
					if !ctrlDown {
						guiApp.selRowStart = r
						guiApp.selColStart = c
					}
					guiApp.sincronizarValorCeldaSeleccionada()
					fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
				}
			} else if guiApp.tabActiva == 2 && time.Now().UnixMilli()-guiApp.drag3DLastMs <= 55 &&
				(math.Abs(guiApp.rot3DVelYaw) > 0.0025 || math.Abs(guiApp.rot3DVelPitch) > 0.0025) {
				// Suave inercia amortiguada al soltar un giro rápido (~60Hz, se detiene sola en ~200ms)
				if guiApp.rot3DVelYaw > 0.14 {
					guiApp.rot3DVelYaw = 0.14
				} else if guiApp.rot3DVelYaw < -0.14 {
					guiApp.rot3DVelYaw = -0.14
				}
				if guiApp.rot3DVelPitch > 0.10 {
					guiApp.rot3DVelPitch = 0.10
				} else if guiApp.rot3DVelPitch < -0.10 {
					guiApp.rot3DVelPitch = -0.10
				}
				guiApp.rot3DInertiaOn = true
				fnSetTimer.Call(uintptr(hwnd), canvasTimer3DInertia, 16, 0)
			} else {
				guiApp.stop3DInertia(hwnd)
			}
			return 0
		}
		if guiApp != nil && guiApp.hexMiniDragging {
			guiApp.hexMiniDragging = false
			fnReleaseCapture.Call()
			return 0
		}
		if guiApp != nil && guiApp.hexDragging {
			guiApp.hexDragging = false
			fnReleaseCapture.Call()
			if lo, _, cnt, _, ok := guiApp.hexSelRange(); ok {
				if cnt > 1 {
					rCnt, cCnt := guiApp.hexSelBlockDims()
					guiApp.actualizarTituloYEstado(fmt.Sprintf(tr("st_hex_block_sel", "Hexdump block %dx%d (%d cells) — type value, +/-, Shift+/-, Alt+Wheel or Enter"), rCnt, cCnt, cnt))
				} else {
					guiApp.actualizarTituloYEstado(fmt.Sprintf(tr("st_hex_cell_direct", "Hexdump cell 0x%06X — type value, +/-, Alt+Wheel, double-click or Enter"), lo))
				}
			}
			return 0
		}
	case gWMLButtonDbl:
		if guiApp != nil && guiApp.triViewActive && guiApp.tabActiva <= 3 {
			x := int32(int16(lParam & 0xFFFF))
			y := int32(int16((lParam >> 16) & 0xFFFF))
			if guiApp.triViewDblClick(hwnd, x, y) {
				return 0
			}
		}
		if guiApp != nil && guiApp.tabActiva == 0 && guiApp.gridCellW > 0 && guiApp.gridCellH > 0 {
			x := int32(int16(lParam & 0xFFFF))
			y := int32(int16((lParam >> 16) & 0xFFFF))
			if x >= guiApp.gridOriginX && y >= guiApp.gridOriginY {
				vc := int((x - guiApp.gridOriginX) / guiApp.gridCellW)
				vr := int((y - guiApp.gridOriginY) / guiApp.gridCellH)
				if vr >= 0 && vr < guiApp.gridRows && vc >= 0 && vc < guiApp.gridCols {
					r := guiApp.gridRowOff + vr
					c := guiApp.gridColOff + vc
					guiApp.abrirEdicionCeldaInline2DModo(r, c, false)
				}
			} else if x >= guiApp.gridOriginX && y >= guiApp.gridColHdrTop && y < guiApp.gridOriginY {
				vc := int((x - guiApp.gridOriginX) / guiApp.gridCellW)
				if vc >= 0 && vc < guiApp.gridCols {
					guiApp.abrirEdicionEjeInline2D(false, guiApp.gridColOff+vc)
				}
			} else if guiApp.gridTotalR >= 2 && x >= guiApp.gridRowHdrLeft && x < guiApp.gridOriginX-2 && y >= guiApp.gridOriginY {
				vr := int((y - guiApp.gridOriginY) / guiApp.gridCellH)
				if vr >= 0 && vr < guiApp.gridRows {
					guiApp.abrirEdicionEjeInline2D(true, guiApp.gridRowOff+vr)
				}
			} else if x >= guiApp.gridOriginX && y >= guiApp.gridAxisXBandTop && y <= guiApp.gridAxisXBandBot {
				if guiApp.viewTranspose {
					guiApp.abrirDialogoPropiedadesMapaTab(2)
				} else {
					guiApp.abrirDialogoPropiedadesMapaTab(1)
				}
			} else if guiApp.gridTotalR >= 2 && x >= 4 && x <= guiApp.gridAxisYBandR && y >= guiApp.gridOriginY {
				if guiApp.viewTranspose {
					guiApp.abrirDialogoPropiedadesMapaTab(1)
				} else {
					guiApp.abrirDialogoPropiedadesMapaTab(2)
				}
			}
			return 0
		}
		if guiApp != nil && guiApp.tabActiva == 1 && !guiApp.viewBin2D {
			guiApp.chart2DZoomY = 1.0
			guiApp.selRowStart = guiApp.selRow
			guiApp.selColStart = guiApp.selCol
			fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			return 0
		}
		if guiApp != nil && guiApp.tabActiva == 2 {
			guiApp.stop3DInertia(hwnd)
			guiApp.rot3DYaw = 0.65
			guiApp.rot3DPitch = 0.58
			guiApp.zoom3D = 1.0
			guiApp.pan3DX = 0
			guiApp.pan3DY = 0
			guiApp.zScale3D = 1.0
			fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			return 0
		}
		if guiApp != nil && guiApp.tabActiva == 3 && guiApp.img != nil {
			x := int32(int16(lParam & 0xFFFF))
			y := int32(int16((lParam >> 16) & 0xFFFF))
			// Doble clic explícito en la píldora lateral ▸ NombreMapa abre el mapa en Tabla 2D
			for _, mh := range guiApp.hexMapHitSpans {
				if ptInGRect(x, y, mh.rect) {
					guiApp.abrirMapaDesdeHexdump(mh.charIdx)
					return 0
				}
			}
			if addr, ok := guiApp.hexHitTest(x, y, false); ok {
				// Doble clic sobre bytes pertenecientes a un mapa definido abre ese mapa en Tabla 2D
				// (clic simple permanece en Hexdump para selección/edición rápida).
				if charIdx := guiApp.buscarMapaEnDireccionHex(addr); charIdx >= 0 {
					guiApp.abrirMapaDesdeHexdump(charIdx)
					return 0
				}
				if !(guiApp.hexSelValid && guiApp.hexAddrInSelection(addr) && guiApp.hexHasMultiSel()) {
					guiApp.hexSelStart = addr
					guiApp.hexSelEnd = addr
					guiApp.hexSelValid = true
				}
				guiApp.hexSincronizarValorSeleccionado()
				fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
				if !guiApp.abrirEdicionCeldaInlineHexEn(addr, "") && guiApp.edtValor != 0 {
					fnSetFocus.Call(uintptr(guiApp.edtValor))
					fnSendMessageW.Call(uintptr(guiApp.edtValor), gEMSetSel, 0, ^uintptr(0))
				}
			}
			return 0
		}
	case gWMMouseWhl:
		if guiApp != nil && guiApp.triViewActive && guiApp.tabActiva <= 3 {
			sx := int32(int16(lParam & 0xFFFF))
			sy := int32(int16((lParam >> 16) & 0xFFFF))
			delta := int16((wParam >> 16) & 0xFFFF)
			if guiApp.triViewMouseWheel(hwnd, sx, sy, delta) {
				return 0
			}
		}
		if guiApp != nil && guiApp.tabActiva == 2 {
			delta := int16((wParam >> 16) & 0xFFFF)
			if delta > 0 {
				guiApp.zoom3D += 0.12
			} else {
				guiApp.zoom3D -= 0.12
			}
			if guiApp.zoom3D < 0.55 {
				guiApp.zoom3D = 0.55
			}
			if guiApp.zoom3D > 2.20 {
				guiApp.zoom3D = 2.20
			}
			fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			return 0
		}
		if guiApp != nil && guiApp.tabActiva == 0 {
			ctrlDown := int16(func() uintptr { r, _, _ := fnGetKeyState.Call(gVKControl); return r }()) < 0
			altDown := int16(func() uintptr { r, _, _ := fnGetKeyState.Call(0x12); return r }()) < 0
			shiftDown := int16(func() uintptr { r, _, _ := fnGetKeyState.Call(gVKShift); return r }()) < 0
			delta := int16((wParam >> 16) & 0xFFFF)
			if altDown && !ctrlDown && guiApp.img != nil {
				guiApp.cancelarEdicionCeldaInline()
				if shiftDown {
					if delta > 0 {
						guiApp.aplicarAjustePct(1.0)
					} else {
						guiApp.aplicarAjustePct(-1.0)
					}
				} else {
					if delta > 0 {
						guiApp.aplicarDeltaEntero(1)
					} else {
						guiApp.aplicarDeltaEntero(-1)
					}
				}
				return 0
			}
			if ctrlDown {
				guiApp.cancelarEdicionCeldaInline()
				if delta > 0 {
					guiApp.zoom2D += 0.10
				} else {
					guiApp.zoom2D -= 0.10
				}
				if guiApp.zoom2D < 0.55 {
					guiApp.zoom2D = 0.55
				}
				if guiApp.zoom2D > 1.80 {
					guiApp.zoom2D = 1.80
				}
				fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
				return 0
			}
			if guiApp.gridTotalR > guiApp.gridRows && guiApp.gridRows > 0 {
				guiApp.cancelarEdicionCeldaInline()
				if delta < 0 {
					guiApp.gridRowOff += 2
				} else {
					guiApp.gridRowOff -= 2
				}
				maxR := guiApp.gridTotalR - guiApp.gridRows
				if guiApp.gridRowOff > maxR {
					guiApp.gridRowOff = maxR
				}
				if guiApp.gridRowOff < 0 {
					guiApp.gridRowOff = 0
				}
				fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
				return 0
			}
		}
		if guiApp != nil && guiApp.tabActiva >= 4 {
			delta := int16((wParam >> 16) & 0xFFFF)
			if delta < 0 {
				guiApp.dashScroll += 32
			} else if guiApp.dashScroll >= 32 {
				guiApp.dashScroll -= 32
			} else {
				guiApp.dashScroll = 0
			}
			fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			return 0
		}
		if guiApp != nil && guiApp.tabActiva == 1 && !guiApp.viewBin2D && guiApp.ecu != nil && guiApp.selCharIdx >= 0 {
			ctrlDown := int16(func() uintptr { r, _, _ := fnGetKeyState.Call(gVKControl); return r }()) < 0
			delta := int16((wParam >> 16) & 0xFFFF)
			if ctrlDown {
				z := guiApp.chart2DZoomY
				if z < 1.0 {
					z = 1.0
				}
				if delta > 0 {
					z *= 1.25
				} else {
					z /= 1.25
				}
				if z < 1.0 {
					z = 1.0
				} else if z > 8.0 {
					z = 8.0
				}
				guiApp.chart2DZoomY = z
				fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
				return 0
			}
			rows2D := guiApp.chart2DRows
			if rows2D < 2 {
				rows2D = guiApp.gridTotalR
			}
			if rows2D > 1 {
				nr := guiApp.selRow
				if delta > 0 {
					nr--
				} else {
					nr++
				}
				if nr < 0 {
					nr = 0
				} else if nr >= rows2D {
					nr = rows2D - 1
				}
				if nr != guiApp.selRow {
					guiApp.selRow = nr
					guiApp.selRowStart = nr
					guiApp.sincronizarValorCeldaSeleccionada()
					fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
				}
			}
			return 0
		}
		if guiApp != nil && guiApp.tabActiva == 1 && guiApp.img != nil && (guiApp.viewBin2D || guiApp.ecu == nil || guiApp.selCharIdx < 0) {
			ctrlDown := int16(func() uintptr { r, _, _ := fnGetKeyState.Call(gVKControl); return r }()) < 0
			delta := int16((wParam >> 16) & 0xFFFF)
			if ctrlDown {
				cur := guiApp.bin2DWindowSamples()
				if delta > 0 {
					cur = cur * 3 / 4
				} else {
					cur = cur * 4 / 3
				}
				if cur < 32 {
					cur = 32
				}
				if cur > 1024 {
					cur = 1024
				}
				guiApp.bin2DSamples = cur
			} else {
				scrollBytes := uint64(guiApp.bin2DWindowSamples() * guiApp.bin2DStep() / 4)
				if scrollBytes < 16 {
					scrollBytes = 16
				}
				if delta < 0 {
					guiApp.bin2DOff += scrollBytes
				} else if guiApp.bin2DOff >= scrollBytes {
					guiApp.bin2DOff -= scrollBytes
				} else {
					guiApp.bin2DOff = 0
				}
			}
			fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			return 0
		}
		if guiApp != nil && guiApp.tabActiva == 3 && guiApp.img != nil {
			ctrlDown := int16(func() uintptr { r, _, _ := fnGetKeyState.Call(gVKControl); return r }()) < 0
			altDown := int16(func() uintptr { r, _, _ := fnGetKeyState.Call(0x12); return r }()) < 0
			shiftDown := int16(func() uintptr { r, _, _ := fnGetKeyState.Call(gVKShift); return r }()) < 0
			delta := int16((wParam >> 16) & 0xFFFF)
			if altDown && !ctrlDown {
				guiApp.cancelarEdicionCeldaInline()
				if shiftDown {
					if delta > 0 {
						guiApp.aplicarAjustePct(1.0)
					} else {
						guiApp.aplicarAjustePct(-1.0)
					}
				} else {
					if delta > 0 {
						guiApp.aplicarDeltaEntero(1)
					} else {
						guiApp.aplicarDeltaEntero(-1)
					}
				}
				return 0
			}
			stepScroll := uint64(4 * guiApp.hexRowBytes(guiApp.hexStep()))
			if delta < 0 {
				guiApp.hexScrollOff += stepScroll
			} else if guiApp.hexScrollOff >= stepScroll {
				guiApp.hexScrollOff -= stepScroll
			} else {
				guiApp.hexScrollOff = 0
			}
			fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			return 0
		}
	case gWMTimer:
		if guiApp != nil && wParam == canvasTimer3DInertia {
			if !guiApp.rot3DInertiaOn || guiApp.tabActiva != 2 || guiApp.drag3D {
				guiApp.stop3DInertia(hwnd)
				return 0
			}
			guiApp.rot3DYaw += guiApp.rot3DVelYaw
			guiApp.rot3DPitch += guiApp.rot3DVelPitch
			if guiApp.rot3DPitch < 0.15 {
				guiApp.rot3DPitch = 0.15
				guiApp.rot3DVelPitch = 0
			} else if guiApp.rot3DPitch > 1.35 {
				guiApp.rot3DPitch = 1.35
				guiApp.rot3DVelPitch = 0
			}
			guiApp.rot3DVelYaw *= 0.84
			guiApp.rot3DVelPitch *= 0.84
			if math.Abs(guiApp.rot3DVelYaw) < 0.0007 && math.Abs(guiApp.rot3DVelPitch) < 0.0007 {
				guiApp.stop3DInertia(hwnd)
			}
			fnInvalidateRect.Call(uintptr(hwnd), 0, 0)
			return 0
		}
	case gWMDestroy:
		if guiApp != nil {
			guiApp.stop3DInertia(hwnd)
			guiApp.freeCanvasBackbuffer()
			guiApp.chart2DBuf.freeDIB()
			guiApp.eng3D.freeDIB()
		}
	}
	r, _, _ := fnDefWindowProcW.Call(uintptr(hwnd), uintptr(msg), wParam, lParam)
	return r
}

func (g *guiAppState) pintarHexdumpCanvas(hdc syscall.Handle, w, h int32) {
	th := currentTheme()
	if g.img == nil {
		drawTextAt(hdc, g.fontUI, tr("step2", "2. Pulsa 'Abrir Bin' (Ctrl+B) para cargar el archivo binario."),
			24, 24, w-24, h-24, th.Muted.r, th.Muted.g, th.Muted.b, gDTLeft|gDTVCenter|gDTSingleLine)
		return
	}
	baseImg := uint64(0)
	if len(g.img.Segmentos) > 0 {
		baseImg = g.img.Segmentos[0].Inicio
	}
	addr := g.hexTopAddr()
	selLo, selHi, selCount, _, hasSel := g.hexSelRange()

	// Cabecera de Hexdump adaptada al tema activo
	fillGradRectV(hdc, 0, 0, w, 30, th.Surface, th.Panel)
	drawLine(hdc, 0, 30, w, 30, 1, th.Border.r, th.Border.g, th.Border.b)
	selInfo := tr("m_edit", "Editar")
	if hasSel {
		if selCount > 1 {
			selInfo = fmt.Sprintf("Sel %s..%s (%d)", g.formatDispAddr(selLo), g.formatDispAddr(selHi), selCount)
		} else {
			selInfo = fmt.Sprintf("Sel %s", g.formatDispAddr(selLo))
		}
	}
	step := g.hexStep()
	perRow := g.hexColsPerRow(step)
	rowBytes := perRow * step
	colInfo := fmt.Sprintf("Cols:%d", perRow)
	if g.hexPhaseOff > 0 {
		colInfo = fmt.Sprintf("Cols:%d +%dB", perRow, g.hexPhaseOff)
	}
	var hdr string
	hexTag := "HEXDUMP"
	if g.viewOrigPreview && len(g.imgOrig) > 0 {
		hexTag = "HEXDUMP [ORIG]"
	}
	rSelCnt, cSelCnt := g.hexSelBlockDims()
	if hasSel && selCount > 1 {
		if !g.hexSelLinear && rSelCnt > 1 {
			hdr = fmt.Sprintf("%s | %s @ %s | %s | %s | Sel %dx%d (%d)",
				hexTag, filepath.Base(g.binPath), g.formatDispAddr(addr), g.modoVistaTexto(), colInfo, rSelCnt, cSelCnt, selCount)
		} else {
			hdr = fmt.Sprintf("%s | %s @ %s | %s | %s | Sel %s..%s (%d)",
				hexTag, filepath.Base(g.binPath), g.formatDispAddr(addr), g.modoVistaTexto(), colInfo, g.formatDispAddr(selLo), g.formatDispAddr(selHi), selCount)
		}
	} else {
		hdr = fmt.Sprintf("%s | %s @ %s | %s | %s | %s",
			hexTag, filepath.Base(g.binPath), g.formatDispAddr(addr), g.modoVistaTexto(), colInfo, selInfo)
	}
	g.hexPillBar = gRect{}
	g.hexPillOrig = gRect{}
	g.hexPillPtr = gRect{}
	g.hexPillLeg = gRect{}
	g.hexPillPadZeros = gRect{}
	g.hexPillRows = gRect{}
	g.hexPillColsDec = gRect{}
	g.hexPillColsInc = gRect{}
	g.hexPillFind = gRect{}
	g.hexPillBin2D = gRect{}
	g.hexPillMaps = gRect{}
	g.hexPillSelMode = gRect{}
	hdrRight := w - 10
	if w >= 480 {
		px := w - 10
		drawHexPill := func(txt string, active bool, actCol rgbColor) gRect {
			pw := medirAnchoTextoPx(hdc, g.fontUI, txt) + 12
			if pw < 30 {
				pw = 30
			}
			if px-pw < 140 {
				return gRect{}
			}
			rc := gRect{Left: px - pw, Top: 4, Right: px, Bottom: 26}
			bd := th.Border
			if active {
				bd = actCol
			}
			drawEdgeGlowPill(hdc, rc.Left, rc.Top, rc.Right, rc.Bottom, 5, bd)
			drawTextAt(hdc, g.fontUI, txt, rc.Left+3, rc.Top, rc.Right-3, rc.Bottom, th.Text.r, th.Text.g, th.Text.b, gDTCenter|gDTVCenter|gDTSingleLine)
			px = rc.Left - 4
			return rc
		}
		g.hexPillLeg = drawHexPill(tr("ctx_hex_leg", "Leyenda"), g.hexShowLegend, rgbColor{0x38, 0xBD, 0xF8})
		g.hexPillPtr = drawHexPill(tr("ctx_hex_ptr", "Ptr"), len(g.hexJumpStack) > 0, rgbColor{0xA8, 0x55, 0xF7})
		g.hexPillOrig = drawHexPill(tr("ctx_hex_orig", "Origen"), g.hexRelOriginActive, rgbColor{0x10, 0xB9, 0x81})
		g.hexPillBar = drawHexPill(tr("ctx_hex_bar", "Bargraph"), g.hexCellBars, rgbColor{0xF5, 0x9E, 0x0B})
		g.hexPillPadZeros = drawHexPill("000", !activeUIConfig.HexNoPadZeros, rgbColor{0x22, 0xC5, 0x5E})
		rowsLbl := tr("hex_pill_rows", "Filas")
		if activeUIConfig.HexRowDensity > 0 {
			rowsLbl = fmt.Sprintf("%s+%d", rowsLbl, activeUIConfig.HexRowDensity)
		} else if activeUIConfig.HexRowDensity < 0 {
			rowsLbl = rowsLbl + "-"
		}
		g.hexPillRows = drawHexPill(rowsLbl, activeUIConfig.HexRowDensity != 0, rgbColor{0x38, 0xBD, 0xF8})
		g.hexPillColsInc = drawHexPill("C+", false, th.Accent)
		g.hexPillColsDec = drawHexPill("C-", false, th.Accent)
		g.hexPillFind = drawHexPill(tr("hex_pill_find", "Buscar"), false, th.Accent)
		selModeTxt := tr("hex_pill_block", "Block")
		if g.hexSelLinear {
			selModeTxt = tr("hex_pill_linear", "Linear")
		}
		g.hexPillSelMode = drawHexPill(selModeTxt, !g.hexSelLinear, rgbColor{0x38, 0xBD, 0xF8})
		g.hexPillMaps = drawHexPill(tr("hex_pill_maps", "Mapas"), !g.hexHideMapHighlight, rgbColor{0x22, 0xC5, 0x5E})
		g.hexPillBin2D = drawHexPill(tr("hex_pill_bin2d", "Onda 2D"), false, rgbColor{0x38, 0xBD, 0xF8})
		hdrRight = px - 6
	}
	drawTextAt(hdc, g.fontMono, hdr, 10, 0, hdrRight, 30, th.Text.r, th.Text.g, th.Text.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000)

	rowH := g.hexEffectiveRowH()
	topHexY := uiHexTopY()
	startHexX := uiHexStartX()
	maxRows := int((h - topHexY - 2) / rowH)
	if maxRows < 1 {
		maxRows = 1
	}
	totalBytes := g.img.TotalBytes()
	totalRows := int64((totalBytes + rowBytes - 1) / rowBytes)
	if totalRows < 1 {
		totalRows = 1
	}
	maxOffRows := totalRows - int64(maxRows)
	if maxOffRows < 0 {
		maxOffRows = 0
	}
	if int64(g.hexScrollOff/uint64(rowBytes)) > maxOffRows {
		g.hexScrollOff = uint64(maxOffRows) * uint64(rowBytes)
		addr = g.hexTopAddr()
	}
	cellW := g.hexCellWidth(step)
	showMini := w >= 260 && h >= 80
	contentW := w - 18 // Reservar 18px a la derecha para la scrollbar vertical interactiva
	if showMini {
		contentW = w - 39 // Reservar scrollbar vertical (w-15..w-3) + barra minimapa vertical (w-35..w-21)
		g.hexMiniRect = gRect{Left: w - 35, Top: 33, Right: w - 21, Bottom: h - 3}
	} else {
		g.hexMiniRect = gRect{}
	}

	// Guardar geometría real para hit-testing preciso de clic y barrido horizontal
	g.hexViewAddr = addr
	g.hexViewRows = 0
	g.hexViewStep = step
	g.hexViewCellW = cellW
	g.hexViewRowH = rowH

	// K10 + T3 + T4: Precalcular mapas definidos visibles en el rango del viewport actual del Hexdump
	type hexMapSpan struct {
		charIdx    int
		start, end uint64
		name       string
		dims       string
	}
	g.hexMapHitSpans = g.hexMapHitSpans[:0]
	var visMaps []hexMapSpan
	if !g.hexHideMapHighlight && g.ecu != nil && len(g.ecu.Caracteristicas) > 0 {
		winStart := addr
		winEnd := addr + uint64(maxRows*rowBytes)
		for i := range g.ecu.Caracteristicas {
			mc := &g.ecu.Caracteristicas[i]
			if mc.Address == nil {
				continue
			}
			mOff, okR := g.ecu.ResolverDireccion(g.img, *mc.Address)
			if !okR {
				continue
			}
			mRows, mCols := 1, 1
			if len(mc.Dims) >= 2 && mc.Dims[0] > 0 && mc.Dims[1] > 0 {
				mRows, mCols = mc.Dims[0], mc.Dims[1]
			} else if len(mc.Dims) == 1 && mc.Dims[0] > 0 {
				mCols = mc.Dims[0]
			}
			mSz := mc.Format.Tamano()
			if mSz < 1 {
				mSz = 1
			}
			mEnd := mOff + uint64(mRows*mCols*mSz)
			if mEnd <= winStart || mOff >= winEnd {
				continue
			}
			dispNm := strings.TrimSpace(g.nombreMapaExplorador(mc))
			if dispNm == "" {
				dispNm = mc.Nombre
			}
			visMaps = append(visMaps, hexMapSpan{
				charIdx: i,
				start:   mOff,
				end:     mEnd,
				name:    dispNm,
				dims:    fmt.Sprintf("%dx%d", mRows, mCols),
			})
		}
	}
	findVisMap := func(a uint64) (hexMapSpan, bool) {
		for _, m := range visMaps {
			if a >= m.start && a < m.end {
				return m, true
			}
		}
		return hexMapSpan{}, false
	}
	drawnMapTag := map[int]bool{}

	for r := 0; r < maxRows; r++ {
		y := topHexY + int32(r)*rowH
		rowAddr := addr + uint64(r*rowBytes)
		chunk, err := g.img.Read(rowAddr, rowBytes)
		if err != nil || len(chunk) == 0 {
			break
		}
		g.hexViewRows = r + 1
		if r%2 == 1 {
			altH := blendRGB(th.Bg, th.Panel, 0.50)
			fillSolidRect(hdc, 0, y, contentW, y+rowH, altH.r, altH.g, altH.b)
		}
		// Dirección en el color de acento del tema activo o token granular HexAddr
		addrC := effectiveHexAddrColor(blendRGB(th.Text, th.Accent, 0.72))
		if g.hexRelOriginActive {
			addrC = rgbColor{0x34, 0xD3, 0x99}
		}
		drawTextAt(hdc, g.fontMono, g.hexFormatRowAddr(rowAddr), 8, y, startHexX-4, y+rowH, addrC.r, addrC.g, addrC.b, gDTLeft|gDTVCenter|gDTSingleLine)

		x := startHexX
		asc := make([]byte, 0, rowBytes)
		ascSel := make([]bool, 0, rowBytes)
		ascSearch := make([]bool, 0, rowBytes)
		rowBarVals := make([]float64, 0, perRow)
		rowBarMod := make([]bool, 0, perRow)
		var rowMapBadge *hexMapSpan
		for i := 0; i < perRow && (i+1)*step <= len(chunk); i++ {
			if x+cellW > contentW-2 {
				break
			}
			b := chunk[i*step : (i+1)*step]
			abs := rowAddr + uint64(i*step)
			mod := false
			dispB := b
			if len(g.imgOrig) > 0 && abs >= baseImg {
				rel := int(abs - baseImg)
				if origSlice, okS := g.origSliceAt(rel, step); okS {
					for k := 0; k < step; k++ {
						if b[k] != origSlice[k] {
							mod = true
							break
						}
					}
					if g.viewOrigPreview {
						dispB = origSlice
					}
				}
			}
			inSel := hasSel && g.hexAddrInSelection(abs)
			isCursor := hasSel && abs == g.hexSelEnd
			inSearchHl := g.hexSearchHlValid && abs+uint64(step) > g.hexSearchHlStart && abs <= g.hexSearchHlEnd

			var rawVal uint64
			switch step {
			case 1:
				rawVal = uint64(dispB[0])
			case 2:
				if g.viewBigEnd {
					rawVal = uint64(binary.BigEndian.Uint16(dispB))
				} else {
					rawVal = uint64(binary.LittleEndian.Uint16(dispB))
				}
			case 4:
				if g.viewBigEnd {
					rawVal = uint64(binary.BigEndian.Uint32(dispB))
				} else {
					rawVal = uint64(binary.LittleEndian.Uint32(dispB))
				}
			}
			txt := g.hexFormatValue(rawVal, step)
			maxV := float64(g.hexMaxVal(step))
			if maxV > 0 {
				rowBarVals = append(rowBarVals, float64(rawVal)/maxV)
			} else {
				rowBarVals = append(rowBarVals, 0)
			}
			rowBarMod = append(rowBarMod, mod)

			mp, hasVisMap := findVisMap(abs)
			if hasVisMap && !drawnMapTag[mp.charIdx] && rowMapBadge == nil {
				mpCopy := mp
				rowMapBadge = &mpCopy
				drawnMapTag[mp.charIdx] = true
			}

			selAcc := effectiveHexSelColor(th.Accent)
			modTok := effectiveHexModColor()
			if inSel {
				if isCursor {
					drawGlassSurface(hdc, x-1, y+1, x+cellW-2, y+rowH-1, 4,
						blendRGB(th.Surface, selAcc, 0.30), blendRGB(th.Panel, selAcc, 0.14),
						blendRGB(th.Border, selAcc, 0.75), selAcc, true)
					drawFeatherGlowLine(hdc, x+3, y+rowH-2, x+cellW-6, y+rowH-1, th.Panel, selAcc)
					if g.hexNibbleHas && step == 1 && !g.viewDec {
						txt = fmt.Sprintf("%X_", g.hexNibbleHi)
					}
				} else {
					drawGlassSurface(hdc, x-1, y+1, x+cellW-2, y+rowH-1, 4,
						blendRGB(th.Surface, selAcc, 0.18), blendRGB(th.Panel, selAcc, 0.08),
						blendRGB(th.Border, selAcc, 0.45), blendRGB(th.Border, selAcc, 0.60), true)
				}
				if inSearchHl {
					frameSolidRect(hdc, x-1, y+1, x+cellW-2, y+rowH-1, 0xFB, 0xBF, 0x24)
				}
				if mod {
					fillSolidRect(hdc, x+cellW-7, y+2, x+cellW-3, y+6, modTok.r, modTok.g, modTok.b)
				}
				drawTextAt(hdc, g.fontMono, txt, x, y, x+cellW-2, y+rowH, 0xFF, 0xFF, 0xFF, gDTCenter|gDTVCenter|gDTSingleLine)
			} else if inSearchHl {
				// T2: Resaltado nítido del rango completo buscado desde Ctrl+F
				srchBg := blendRGB(th.Bg, rgbColor{0xF5, 0x9E, 0x0B}, 0.30)
				fillSolidRect(hdc, x-1, y+1, x+cellW-2, y+rowH-1, srchBg.r, srchBg.g, srchBg.b)
				frameSolidRect(hdc, x-1, y+1, x+cellW-2, y+rowH-1, 0xFB, 0xBF, 0x24)
				drawTextAt(hdc, g.fontMono, txt, x, y, x+cellW-2, y+rowH, 0xFE, 0xF3, 0xC7, gDTCenter|gDTVCenter|gDTSingleLine)
			} else if mod {
				modTop := blendRGB(th.Bg, modTok, 0.28)
				modBot := blendRGB(th.Bg, modTok, 0.16)
				modBd := blendRGB(th.Border, modTok, 0.65)
				modTx := lightenRGB(modTok, 0.45)
				drawGlassSurface(hdc, x-1, y+1, x+cellW-2, y+rowH-1, 4,
					modTop, modBot, modBd, modTok, true)
				drawTextAt(hdc, g.fontMono, txt, x, y, x+cellW-2, y+rowH, modTx.r, modTx.g, modTx.b, gDTCenter|gDTVCenter|gDTSingleLine)
			} else {
				if hasVisMap {
					// T4: Resaltado claro y legible estilo WinOLS — fondo más luminoso + contorno exterior nítido
					isActMap := mp.charIdx == g.selCharIdx
					mapBg := lightenRGB(blendRGB(th.Bg, th.Surface, 0.78), 0.11)
					mapBd := blendRGB(th.Border, th.Accent, 0.78)
					if isActMap {
						mapBg = blendRGB(th.Surface, th.Accent, 0.28)
						mapBd = lightenRGB(th.Accent, 0.18)
					}
					xL, xR := x-1, x+cellW
					fillSolidRect(hdc, xL, y, xR, y+rowH, mapBg.r, mapBg.g, mapBg.b)
					// Dibujar contorno SOLO en los bordes externos del bloque del mapa
					if abs < mp.start+uint64(rowBytes) {
						drawLine(hdc, xL, y, xR, y, 1, mapBd.r, mapBd.g, mapBd.b)
					}
					if abs+uint64(rowBytes) >= mp.end {
						drawLine(hdc, xL, y+rowH-1, xR, y+rowH-1, 1, mapBd.r, mapBd.g, mapBd.b)
					}
					if i == 0 || abs < mp.start+uint64(step) {
						drawLine(hdc, xL, y, xL, y+rowH-1, 1, mapBd.r, mapBd.g, mapBd.b)
					}
					if i == perRow-1 || abs+uint64(step) >= mp.end {
						drawLine(hdc, xR-1, y, xR-1, y+rowH-1, 1, mapBd.r, mapBd.g, mapBd.b)
					}
				}
				if g.hexCellBars && maxV > 0 {
					frac := float64(rawVal) / maxV
					if frac < 0 {
						frac = 0
					} else if frac > 1 {
						frac = 1
					}
					bw := int32(math.Round(frac * float64(cellW-4)))
					if bw > 0 {
						barCol := blendRGB(th.Panel, th.Accent, 0.36)
						fillSolidRect(hdc, x, y+rowH-6, x+bw, y+rowH-2, barCol.r, barCol.g, barCol.b)
					}
				}
				drawTextAt(hdc, g.fontMono, txt, x, y, x+cellW-2, y+rowH, th.Text.r, th.Text.g, th.Text.b, gDTCenter|gDTVCenter|gDTSingleLine)
			}
			x += cellW + 2
			if step == 1 && perRow == 16 && i == 7 {
				x += 8 // Separador visual en mitad de fila (byte 8)
			}
			for bi, ch := range dispB {
				if ch >= 32 && ch < 127 {
					asc = append(asc, ch)
				} else {
					asc = append(asc, '.')
				}
				ascSel = append(ascSel, inSel)
				byteA := abs + uint64(bi)
				ascSearch = append(ascSearch, g.hexSearchHlValid && byteA >= g.hexSearchHlStart && byteA <= g.hexSearchHlEnd)
			}
		}
		ascW := int32(len(asc) * 8)
		if x+ascW+20 < contentW {
			drawLine(hdc, x+4, y+2, x+4, y+rowH-2, 1, 0x2E, 0x2E, 0x3A)
			ascX := x + 12
			for k := 0; k < len(asc); k++ {
				cx := ascX + int32(k*8)
				if ascSearch[k] {
					fillSolidRect(hdc, cx, y+1, cx+8, y+rowH-1, 0x6B, 0x46, 0x09)
					drawTextAt(hdc, g.fontMono, string(asc[k:k+1]), cx, y, cx+8, y+rowH, 0xFE, 0xF3, 0xC7, gDTCenter|gDTVCenter|gDTSingleLine)
				} else if ascSel[k] {
					fillGradRectV(hdc, cx, y+2, cx+8, y+rowH-2, rgbColor{0x26, 0x3C, 0x5C}, rgbColor{0x18, 0x25, 0x3B})
					drawTextAt(hdc, g.fontMono, string(asc[k:k+1]), cx, y, cx+8, y+rowH, 0xE0, 0xF2, 0xFE, gDTCenter|gDTVCenter|gDTSingleLine)
				} else {
					drawTextAt(hdc, g.fontMono, string(asc[k:k+1]), cx, y, cx+8, y+rowH, 0x8E, 0x92, 0x9B, gDTCenter|gDTVCenter|gDTSingleLine)
				}
			}
			// T3: Etiqueta clicable con el nombre del mapa a la derecha del bloque ASCII (o mini-bargraph si no hay etiqueta)
			sideX := ascX + ascW + 12
			sideAvail := contentW - sideX - 6
			if rowMapBadge != nil && sideAvail >= uiPx32(64) {
				tagTxt := fmt.Sprintf("▸ %s (%s)", rowMapBadge.name, rowMapBadge.dims)
				tagW := medirAnchoTextoPx(hdc, g.fontUI, tagTxt) + uiPx32(14)
				if tagW > sideAvail {
					tagW = sideAvail
				}
				tagRc := gRect{Left: sideX, Top: y + 1, Right: sideX + tagW, Bottom: y + rowH - 1}
				bdC := blendRGB(th.Border, th.Accent, 0.72)
				if rowMapBadge.charIdx == g.selCharIdx {
					bdC = th.Accent
				}
				drawEdgeGlowPill(hdc, tagRc.Left, tagRc.Top, tagRc.Right, tagRc.Bottom, 4, bdC)
				drawTextAt(hdc, g.fontUI, tagTxt, tagRc.Left+5, tagRc.Top, tagRc.Right-4, tagRc.Bottom, th.Text.r, th.Text.g, th.Text.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000)
				g.hexMapHitSpans = append(g.hexMapHitSpans, hexMapLabelHit{
					rect:    tagRc,
					charIdx: rowMapBadge.charIdx,
					start:   rowMapBadge.start,
					end:     rowMapBadge.end,
					name:    rowMapBadge.name,
				})
			} else if sideAvail >= 48 && len(rowBarVals) > 0 {
				barX := sideX
				barAvail := sideAvail
				if barAvail > 128 {
					barAvail = 128
				}
				drawLine(hdc, barX-6, y+2, barX-6, y+rowH-2, 1, 0x2E, 0x2E, 0x3A)
				slotW := barAvail / int32(len(rowBarVals))
				if slotW < 3 {
					slotW = 3
				}
				barMaxH := rowH - 5
				for k := 0; k < len(rowBarVals); k++ {
					bx := barX + int32(k)*slotW
					if bx+slotW-1 > contentW-4 {
						break
					}
					bh := int32(math.Round(rowBarVals[k] * float64(barMaxH)))
					if bh < 1 && rowBarVals[k] > 0 {
						bh = 1
					}
					by := y + rowH - 3 - bh
					if rowBarMod[k] {
						fillSolidRect(hdc, bx, by, bx+slotW-1, y+rowH-3, 0xF9, 0x73, 0x16)
					} else {
						fillSolidRect(hdc, bx, by, bx+slotW-1, y+rowH-3, 0x38, 0xBD, 0xF8)
					}
				}
			}
		} else if rowMapBadge != nil && contentW-x > uiPx32(72) {
			// Si el espacio ASCII no cabe, aún dibujar la etiqueta clicable del mapa en el margen derecho
			tagTxt := fmt.Sprintf("▸ %s (%s)", rowMapBadge.name, rowMapBadge.dims)
			tagW := contentW - x - 8
			tagRc := gRect{Left: x + 4, Top: y + 1, Right: x + 4 + tagW, Bottom: y + rowH - 1}
			drawEdgeGlowPill(hdc, tagRc.Left, tagRc.Top, tagRc.Right, tagRc.Bottom, 4, blendRGB(th.Border, th.Accent, 0.72))
			drawTextAt(hdc, g.fontUI, tagTxt, tagRc.Left+5, tagRc.Top, tagRc.Right-4, tagRc.Bottom, th.Text.r, th.Text.g, th.Text.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000)
			g.hexMapHitSpans = append(g.hexMapHitSpans, hexMapLabelHit{
				rect:    tagRc,
				charIdx: rowMapBadge.charIdx,
				start:   rowMapBadge.start,
				end:     rowMapBadge.end,
				name:    rowMapBadge.name,
			})
		}
	}

	// Barra minimapa vertical lateral derecha estilo WinOLS 5 (mapas en verde, activo en rojo, diffs en naranja, viewport en cian)
	visHexRows := int64(g.hexViewRows)
	if visHexRows < 1 {
		visHexRows = int64(maxRows)
	}
	if showMini {
		g.pintarHexdumpMinimapaVertical(hdc, g.hexMiniRect, baseImg, uint64(totalBytes), uint64(visHexRows)*uint64(rowBytes))
		if g.hexShowLegend {
			g.pintarLeyendaMinimapa8Cat(hdc, g.hexMiniRect)
		}
	}

	// Scrollbar vertical oscura interactiva para recorrer todo el binario de 0x000000 a EOF
	g.dibujarScrollbarVerticalCanvas(hdc, w-15, 33, w-3, h-3, int64(g.hexScrollOff/uint64(rowBytes)), visHexRows, totalRows)

	// Marco del editor inline sobre Hexdump (cuando se edita directamente en la rejilla sin ir al recuadro superior)
	if !g.triViewActive {
		g.pintarMarcoEditorInline(hdc)
	}
}

// pintarHexdumpMinimapaVertical dibuja la barra vertical de visión general del binario completo
// en el lateral derecho del Hexdump (mapas definidos/potenciales, mapa activo, diferencias y viewport).
func (g *guiAppState) pintarHexdumpMinimapaVertical(hdc syscall.Handle, rc gRect, baseImg, totalBytes, visBytes uint64) {
	th := currentTheme()
	x1, y1, x2, y2 := rc.Left, rc.Top, rc.Right, rc.Bottom
	trackH := y2 - y1
	if x2-x1 < 6 || trackH < 12 {
		return
	}
	fillSolidRect(hdc, x1, y1, x2, y2, 0x18, 0x1C, 0x24) // Categoría 8: Vacío (0x00/0xFF)
	frameSolidRect(hdc, x1, y1, x2, y2, th.Border.r, th.Border.g, th.Border.b)
	if totalBytes == 0 {
		return
	}

	inH := float64(trackH - 2)
	toY := func(off uint64) int32 {
		if off > totalBytes {
			off = totalBytes
		}
		return y1 + 1 + int32(inH*float64(off)/float64(totalBytes))
	}

	// Categoría 7: Código / Datos (regiones no 0x00 ni 0xFF)
	rawCur := g.img.ABin()
	if len(rawCur) > 0 && trackH > 4 {
		bucketCount := int(trackH - 2)
		for b := 0; b < bucketCount; b++ {
			i0 := int(int64(b) * int64(len(rawCur)) / int64(bucketCount))
			i1 := int(int64(b+1) * int64(len(rawCur)) / int64(bucketCount))
			if i1 <= i0 {
				i1 = i0 + 1
			}
			if i1 > len(rawCur) {
				i1 = len(rawCur)
			}
			stride := 1
			if i1-i0 > 48 {
				stride = (i1 - i0) / 48
			}
			hasData := false
			for k := i0; k < i1; k += stride {
				v := rawCur[k]
				if v != 0x00 && v != 0xFF {
					hasData = true
					break
				}
			}
			if hasData {
				by := y1 + 1 + int32(b)
				fillSolidRect(hdc, x1+1, by, x2-1, by+1, 0x47, 0x55, 0x69)
			}
		}
	}

	// Categorías 1, 2, 3 y 5: Mapas definidos (verde), Potenciales/Candidatos (azul cielo), Ejes X/Y (violeta) y Mapa activo (rojo)
	var selY1, selY2 int32
	hasSelMap := false
	if g.ecu != nil {
		for idx := range g.ecu.Caracteristicas {
			c := &g.ecu.Caracteristicas[idx]
			// Ejes X/Y en violeta (#A855F7)
			for _, axAddr := range []*uint64{c.AxisXAddr, c.AxisYAddr} {
				if axAddr == nil {
					continue
				}
				if aOff, okA := g.ecu.ResolverDireccion(g.img, *axAddr); okA && aOff >= baseImg && aOff-baseImg < totalBytes {
					ay1 := toY(aOff - baseImg)
					ay2 := ay1 + 2
					if ay2 > y2-1 {
						ay2 = y2 - 1
					}
					fillSolidRect(hdc, x1+1, ay1, x2-1, ay2, 0xA8, 0x55, 0xF7)
				}
			}
			if c.Address == nil {
				continue
			}
			off, ok := g.ecu.ResolverDireccion(g.img, *c.Address)
			if !ok || off < baseImg {
				continue
			}
			rel := off - baseImg
			if rel >= totalBytes {
				continue
			}
			cells := 1
			for _, dm := range c.Dims {
				if dm > 0 {
					cells *= dm
				}
			}
			mapBytes := uint64(cells * c.Format.Tamano())
			if mapBytes < 1 {
				mapBytes = 1
			}
			my1 := toY(rel)
			my2 := toY(rel + mapBytes)
			if my2 < my1+2 {
				my2 = my1 + 2
			}
			if my2 > y2-1 {
				my2 = y2 - 1
			}
			if idx == g.selCharIdx {
				selY1, selY2 = my1, my2
				hasSelMap = true
			} else if c.Marcado || strings.HasPrefix(strings.ToUpper(c.Nombre), "POT_") || strings.HasPrefix(strings.ToUpper(c.Nombre), "MAP_") {
				// Categoría 3: Mapas potenciales / marcados en azul cielo (#0EA5E9)
				fillSolidRect(hdc, x1+1, my1, x2-1, my2, 0x0E, 0xA5, 0xE9)
			} else {
				// Categoría 1: Mapas definidos en verde esmeralda (#10B981)
				fillSolidRect(hdc, x1+1, my1, x2-1, my2, 0x10, 0xB9, 0x81)
			}
		}
	}

	// Categoría 2: Mapa seleccionado actualmente en rojo vivo (#EF4444)
	if hasSelMap {
		if selY2 < selY1+3 {
			selY2 = selY1 + 3
		}
		if selY2 > y2-1 {
			selY2 = y2 - 1
		}
		fillSolidRect(hdc, x1+1, selY1, x2-1, selY2, 0xEF, 0x44, 0x44)
	}

	// Categoría 4: Diferencias ORI vs MOD en naranja (#F97316)
	if len(g.imgOrig) > 0 && trackH > 4 {
		nCmp := len(rawCur)
		if nCmp > 0 {
			bucketCount := int(trackH - 2)
			for b := 0; b < bucketCount; b++ {
				i0 := int(int64(b) * int64(nCmp) / int64(bucketCount))
				i1 := int(int64(b+1) * int64(nCmp) / int64(bucketCount))
				if i1 <= i0 {
					i1 = i0 + 1
				}
				if i1 > nCmp {
					i1 = nCmp
				}
				stride := 1
				if i1-i0 > 64 {
					stride = (i1 - i0) / 64
				}
				diffHere := false
				for k := i0; k < i1; k += stride {
					if ob, okO := g.origByteAt(k); okO && rawCur[k] != ob {
						diffHere = true
						break
					}
				}
				if diffHere {
					dy := y1 + 1 + int32(b)
					dy2 := dy + 2
					if dy2 > y2-1 {
						dy2 = y2 - 1
					}
					fillSolidRect(hdc, x1+1, dy, x2-1, dy2, 0xF9, 0x73, 0x16)
				}
			}
		}
	}

	// Categoría 6: Bookmarks / Marcadores en amarillo oro (#FACC15)
	for _, bm := range g.bookmarks {
		if bm.Addr < baseImg || bm.Addr-baseImg >= totalBytes {
			continue
		}
		by := toY(bm.Addr - baseImg)
		by2 := by + 3
		if by2 > y2-1 {
			by2 = y2 - 1
		}
		fillSolidRect(hdc, x1+1, by, x2-1, by2, 0xFA, 0xCC, 0x15)
	}

	// Ventana visible actual (viewport) en cian brillante con marco claro
	vpY1 := toY(g.hexScrollOff)
	vpY2 := toY(g.hexScrollOff + visBytes)
	if vpY2 < vpY1+8 {
		vpY2 = vpY1 + 8
	}
	if vpY2 > y2-1 {
		vpY2 = y2 - 1
		if vpY1 > vpY2-8 {
			vpY1 = vpY2 - 8
		}
	}
	if vpY1 < y1+1 {
		vpY1 = y1 + 1
	}
	fillSolidRect(hdc, x1+1, vpY1, x2-1, vpY2, 0x38, 0xBD, 0xF8)
	frameSolidRect(hdc, x1, vpY1, x2, vpY2, 0xE0, 0xF2, 0xFE)
}

func ptInGRect(x, y int32, r gRect) bool {
	return r.Right > r.Left && r.Bottom > r.Top && x >= r.Left && x < r.Right && y >= r.Top && y < r.Bottom
}

// pintarLeyendaMinimapa8Cat dibuja el panel flotante de leyenda de 8 categorías estilo WinOLS 5
// junto al minimapa vertical del Hexdump (tecla O).
func (g *guiAppState) pintarLeyendaMinimapa8Cat(hdc syscall.Handle, miniRc gRect) {
	th := currentTheme()
	panelW := int32(236)
	rowH := int32(20)
	panelH := int32(30) + 8*rowH + 10
	px2 := miniRc.Left - 8
	px1 := px2 - panelW
	py1 := miniRc.Top + 6
	py2 := py1 + panelH
	if px1 < 8 || py2 > miniRc.Bottom {
		return
	}
	fillSolidRect(hdc, px1, py1, px2, py2, th.Panel.r, th.Panel.g, th.Panel.b)
	frameSolidRect(hdc, px1, py1, px2, py2, th.Accent.r, th.Accent.g, th.Accent.b)
	fillSolidRect(hdc, px1+1, py1+1, px2-1, py1+26, th.Surface.r, th.Surface.g, th.Surface.b)
	drawTextAt(hdc, g.fontUI, tr("hex_leg_title", "Vista general (8 categorías)"), px1+10, py1+2, px2-8, py1+26, th.Text.r, th.Text.g, th.Text.b, gDTLeft|gDTVCenter|gDTSingleLine)

	cats := [8]struct {
		col rgbColor
		lbl string
	}{
		{rgbColor{0x10, 0xB9, 0x81}, tr("hex_cat_maps", "Mapas definidos")},
		{rgbColor{0xEF, 0x44, 0x44}, tr("hex_cat_active", "Mapa activo")},
		{rgbColor{0x0E, 0xA5, 0xE9}, tr("hex_cat_pot", "Mapas potenciales")},
		{rgbColor{0xF9, 0x73, 0x16}, tr("hex_cat_diffs", "Diferencias (Ori vs Mod)")},
		{rgbColor{0xA8, 0x55, 0xF7}, tr("hex_cat_axes", "Ejes / Descriptores")},
		{rgbColor{0xFA, 0xCC, 0x15}, tr("hex_cat_bms", "Marcadores (Bookmarks)")},
		{rgbColor{0x47, 0x55, 0x69}, tr("hex_cat_code", "Código / Datos")},
		{rgbColor{0x18, 0x1C, 0x24}, tr("hex_cat_empty", "Vacío (0x00 / 0xFF)")},
	}
	for i, c := range cats {
		ry := py1 + 30 + int32(i)*rowH
		fillSolidRect(hdc, px1+10, ry+4, px1+24, ry+16, c.col.r, c.col.g, c.col.b)
		frameSolidRect(hdc, px1+10, ry+4, px1+24, ry+16, th.Border.r, th.Border.g, th.Border.b)
		drawTextAt(hdc, g.fontUI, c.lbl, px1+32, ry, px2-8, ry+rowH, th.Text.r, th.Text.g, th.Text.b, gDTLeft|gDTVCenter|gDTSingleLine)
	}
}

func clampRawForFormat(f binols.ValueFormat, v float64) int64 {
	r := math.Round(v)
	switch f {
	case binols.FormatUByte:
		if r < 0 {
			r = 0
		} else if r > 255 {
			r = 255
		}
	case binols.FormatSByte:
		if r < -128 {
			r = -128
		} else if r > 127 {
			r = 127
		}
	case binols.FormatUWord:
		if r < 0 {
			r = 0
		} else if r > 65535 {
			r = 65535
		}
	case binols.FormatSWord:
		if r < -32768 {
			r = -32768
		} else if r > 32767 {
			r = 32767
		}
	case binols.FormatULong:
		if r < 0 {
			r = 0
		} else if r > 4294967295 {
			r = 4294967295
		}
	case binols.FormatSLong:
		if r < -2147483648 {
			r = -2147483648
		} else if r > 2147483647 {
			r = 2147483647
		}
	}
	return int64(r)
}

type dragCellOrig struct {
	row, col int
	addr     uint64
	antes    []byte
	startRaw float64
}

func (g *guiAppState) iniciarArrastreEdicionCelda(startY int32, span float64) bool {
	addr, c, ok := g.offsetCeldaSeleccionada()
	if !ok || g.img == nil {
		return false
	}
	sz := c.Format.Tamano()
	antes, err := g.img.Read(addr, sz)
	if err != nil {
		return false
	}
	val, err := binols.LeerValor(g.img, addr, c.Format, c.ByteOrder, sz)
	if err != nil {
		return false
	}
	if span < 10 {
		span = 100
	}
	// Capturar bloque completo [r0..r1, c0..c1] o máscara condicional activa para edición por región en 2D/3D
	var cells []dragCellOrig
	if g.tieneMascaraSeleccion() && g.gridTotalR > 0 && g.gridTotalC > 0 {
		for r := 0; r < g.gridTotalR; r++ {
			for col := 0; col < g.gridTotalC; col++ {
				if !g.celdaEnSeleccion2D(r, col) {
					continue
				}
				a, _, okA := g.offsetCeldaEn(r, col)
				if !okA {
					continue
				}
				ab, errR := g.img.Read(a, sz)
				if errR != nil {
					continue
				}
				av, errV := binols.LeerValor(g.img, a, c.Format, c.ByteOrder, sz)
				if errV != nil {
					continue
				}
				cells = append(cells, dragCellOrig{
					row: r, col: col, addr: a,
					antes:    append([]byte(nil), ab...),
					startRaw: float64(av.Entero),
				})
			}
		}
	} else {
		r0, c0, r1, c1 := g.rango2DSeleccionado()
		cells = make([]dragCellOrig, 0, (r1-r0+1)*(c1-c0+1))
		for r := r0; r <= r1; r++ {
			for col := c0; col <= c1; col++ {
				a, _, okA := g.offsetCeldaEn(r, col)
				if !okA {
					continue
				}
				ab, errR := g.img.Read(a, sz)
				if errR != nil {
					continue
				}
				av, errV := binols.LeerValor(g.img, a, c.Format, c.ByteOrder, sz)
				if errV != nil {
					continue
				}
				cells = append(cells, dragCellOrig{
					row: r, col: col, addr: a,
					antes:    append([]byte(nil), ab...),
					startRaw: float64(av.Entero),
				})
			}
		}
	}
	g.dragEditAddr = addr
	g.dragEditAntes = append([]byte(nil), antes...)
	g.dragEditCells = cells
	g.dragEditStartY = startY
	g.dragEditStartRaw = float64(val.Entero)
	g.dragEditSpan = span
	g.dragEditMoved = false
	return true
}

// capturarVecindarioCampana2D captura hasta 5 celdas centradas en (selRow, selCol)
// para edición suave por campana (Alt+arrastre) en la Gráfica 2D.
func (g *guiAppState) capturarVecindarioCampana2D() {
	if g.img == nil || g.ecu == nil || g.selCharIdx < 0 || g.selCharIdx >= len(g.ecu.Caracteristicas) {
		return
	}
	c := &g.ecu.Caracteristicas[g.selCharIdx]
	sz := c.Format.Tamano()
	var cells []dragCellOrig
	for dc := -2; dc <= 2; dc++ {
		col := g.selCol + dc
		if col < 0 || col >= g.gridCols {
			continue
		}
		a, _, okA := g.offsetCeldaEn(g.selRow, col)
		if !okA {
			continue
		}
		ab, errA := g.img.Read(a, sz)
		if errA != nil || len(ab) != sz {
			continue
		}
		av, errV := binols.LeerValor(g.img, a, c.Format, c.ByteOrder, sz)
		if errV != nil {
			continue
		}
		cells = append(cells, dragCellOrig{
			row: g.selRow, col: col, addr: a,
			antes:    append([]byte(nil), ab...),
			startRaw: float64(av.Entero),
		})
	}
	if len(cells) > 0 {
		g.dragEditCells = cells
	}
}

func (g *guiAppState) aplicarArrastreEdicionCelda(curY int32, absolutePlot bool) bool {
	if g.img == nil || len(g.dragEditAntes) == 0 {
		return false
	}
	dy := g.dragEditStartY - curY
	if !g.dragEditMoved && dy > -3 && dy < 3 {
		return false
	}
	_, c, ok := g.offsetCeldaSeleccionada()
	if !ok {
		return false
	}
	if len(g.dragEditCells) > 1 {
		var delta float64
		if absolutePlot && g.chart2DPlotH > 20 {
			delta = (float64(dy) / float64(g.chart2DPlotH-20)) * g.dragEditSpan
		} else {
			delta = (float64(dy) / 180.0) * g.dragEditSpan
		}
		for _, cell := range g.dragEditCells {
			w := 1.0
			if g.dragChart2DBell {
				dist := cell.col - g.selCol
				if dist < 0 {
					dist = -dist
				}
				switch dist {
				case 0:
					w = 1.0
				case 1:
					w = 0.60
				case 2:
					w = 0.25
				default:
					w = 0.0
				}
			}
			nuevo := clampRawForFormat(c.Format, cell.startRaw+delta*w)
			_ = binols.EscribirValor(g.img, cell.addr, c.Format, c.ByteOrder, nuevo)
		}
		g.dragEditMoved = true
		g.dirty = true
		g.sincronizarValorCeldaSeleccionada()
		g.notificarVistasFlotantes()
		return true
	}
	var target float64
	if absolutePlot && g.chart2DPlotH > 20 {
		norm := 1.0 - float64(curY-(g.chart2DPlotT+10))/float64(g.chart2DPlotH-20)
		if norm < -0.25 {
			norm = -0.25
		} else if norm > 1.25 {
			norm = 1.25
		}
		target = g.chart2DMinV + norm*g.dragEditSpan
	} else {
		target = g.dragEditStartRaw + (float64(dy)/180.0)*g.dragEditSpan
	}
	nuevo := clampRawForFormat(c.Format, target)
	if err := binols.EscribirValor(g.img, g.dragEditAddr, c.Format, c.ByteOrder, nuevo); err != nil {
		return false
	}
	g.dragEditMoved = true
	g.dirty = true
	g.sincronizarValorCeldaSeleccionada()
	g.notificarVistasFlotantes()
	return true
}

func (g *guiAppState) finalizarArrastreEdicionCelda(is3D bool) {
	if !g.dragEditMoved || g.img == nil || len(g.dragEditAntes) == 0 {
		g.dragEditAntes = nil
		g.dragEditCells = nil
		return
	}
	_, c, ok := g.offsetCeldaSeleccionada()
	if !ok {
		g.dragEditAntes = nil
		g.dragEditCells = nil
		return
	}
	vista := tr("tab_g2d", "Gráfica 2D")
	if is3D {
		vista = tr("tab_3d", "Vista 3D")
	}
	if len(g.dragEditCells) > 1 {
		patches := make([]editPatch, 0, len(g.dragEditCells))
		for _, cell := range g.dragEditCells {
			desp, err := g.img.Read(cell.addr, len(cell.antes))
			if err != nil {
				continue
			}
			patches = append(patches, editPatch{
				addr:    cell.addr,
				antes:   cell.antes,
				despues: append([]byte(nil), desp...),
			})
		}
		if len(patches) > 0 {
			r0, c0, r1, c1 := g.rango2DSeleccionado()
			desc := fmt.Sprintf("%s %s [%d,%d..%d,%d] (%d)", vista, c.Nombre, r0, c0, r1, c1, len(patches))
			g.registrarEdicionPatches(patches, desc)
			g.actualizarTituloYEstado(fmt.Sprintf(tr("st_edited_range", "%s [%d,%d..%d,%d] (%d celdas editadas en memoria)"), c.Nombre, r0, c0, r1, c1, len(patches)))
		}
		g.dragEditAntes = nil
		g.dragEditCells = nil
		g.dragEditMoved = false
		return
	}
	despues, err := g.img.Read(g.dragEditAddr, len(g.dragEditAntes))
	if err != nil {
		g.dragEditAntes = nil
		g.dragEditCells = nil
		return
	}
	changed := len(despues) != len(g.dragEditAntes)
	if !changed {
		for i := range despues {
			if despues[i] != g.dragEditAntes[i] {
				changed = true
				break
			}
		}
	}
	if changed {
		val, _ := binols.LeerValor(g.img, g.dragEditAddr, c.Format, c.ByteOrder, c.Format.Tamano())
		desc := fmt.Sprintf("%s %s [%d,%d]=%d", vista, c.Nombre, g.selRow, g.selCol, val.Entero)
		g.registrarEdicionPatches([]editPatch{{
			addr:    g.dragEditAddr,
			antes:   g.dragEditAntes,
			despues: append([]byte(nil), despues...),
		}}, desc)
		g.actualizarTituloYEstado(fmt.Sprintf(tr("st_drag_edited", "%s: %s [%d,%d] = %d en memoria (Ctrl+Z deshace, Ctrl+S guarda)"), vista, c.Nombre, g.selRow, g.selCol, val.Entero))
	}
	g.dragEditAntes = nil
	g.dragEditCells = nil
	g.dragEditMoved = false
}
