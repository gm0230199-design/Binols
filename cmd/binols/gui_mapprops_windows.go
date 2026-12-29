//go:build windows

// Native dark Win32 Map Properties / Create Map dialog (WinOLS 5 'K' / 'F2' workflow):
//   - Unified 3-tab dark dialog: Map (Z) | X Axis (Cols) | Y Axis (Rows).
//   - Works both when creating a new map from Hexdump / 2D Binary selection AND when
//     editing/promoting an existing Potential Map or My Map.
//   - Supports Automatic, Manual (linear scale generator + per-cell editable values),
//     and From .bin (live hex address with independent format, endianness, factor & offset).
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package main

import (
	"fmt"
	"math"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"unsafe"

	"binols"
)

const (
	idMpOk     = 3101
	idMpCancel = 3102
	idMpTabZ   = 3103
	idMpTabX   = 3104
	idMpTabY   = 3105
	idMpBtnFmt    = 3106
	idMpBtnOrd    = 3107
	idMpBtnTrans  = 3108
	idMpBtnRecip  = 3109
	idMpBtnHexCur = 3125

	idMpPresetBase = 3190 // 3190..3195 (Bar, °C, RPM, %, mg/st, °BTDC)

	idMpFmtItemBase = 3110 // 3110..3116
	idMpOrdItemBase = 3120 // 3120..3121

	idMpAxXSrc         = 3130
	idMpAxXGen         = 3131
	idMpAxXFmt         = 3132
	idMpAxXOrd         = 3133
	idMpAxXMirror      = 3134
	idMpAxXHexCur      = 3135
	idMpAxXSrcItemBase = 3140 // 3140..3142
	idMpAxXFmtItemBase = 3145 // 3145..3151
	idMpAxXOrdItemBase = 3155 // 3155..3156

	idMpAxYSrc         = 3160
	idMpAxYGen         = 3161
	idMpAxYFmt         = 3162
	idMpAxYOrd         = 3163
	idMpAxYMirror      = 3164
	idMpAxYHexCur      = 3165
	idMpAxYSrcItemBase = 3170 // 3170..3172
	idMpAxYFmtItemBase = 3175 // 3175..3181
	idMpAxYOrdItemBase = 3185 // 3185..3186
)

type mapPhysPreset struct {
	Label  string
	Factor float64
	Offset float64
	Unit   string
}

var mapPhysicalPresets = []mapPhysPreset{
	{Label: "Bar", Factor: 0.001, Offset: 0, Unit: "bar"},
	{Label: "°C", Factor: 0.75, Offset: -48, Unit: "°C"},
	{Label: "RPM", Factor: 0.25, Offset: 0, Unit: "1/min"},
	{Label: "%", Factor: 0.01, Offset: 0, Unit: "%"},
	{Label: "mg/st", Factor: 0.01, Offset: 0, Unit: "mg/st"},
	{Label: "°BTDC", Factor: 0.75, Offset: 0, Unit: "°BTDC"},
}

type mapProOptions struct {
	Reciprocal   bool
	SkipBytes    int
	RowSkipBytes int
	Description  string
	HasDesc      bool
	Precision    int // -1 = auto, 0..6 = explícito
}

const (
	axisSrcAuto   = 0
	axisSrcManual = 1
	axisSrcBin    = 2
)

// mapAxisConfig encapsula la configuración de un eje (X o Y) al crear o editar un mapa.
type mapAxisConfig struct {
	Mode      int // axisSrcAuto | axisSrcManual | axisSrcBin
	Name      string
	Unit      string
	Mirror    bool               // Mapa espejo en este eje
	Values    []float64          // usado cuando Mode == axisSrcManual
	Addr      uint64             // usado cuando Mode == axisSrcBin
	Format    binols.ValueFormat // usado cuando Mode == axisSrcBin
	BigEndian bool               // usado cuando Mode == axisSrcBin
	Factor    float64            // usado cuando Mode == axisSrcBin
	Offset    float64            // usado cuando Mode == axisSrcBin
}

type mapAxisControls struct {
	isY bool

	// Comunes en la pestaña del eje
	lblNameUnit syscall.Handle
	edtName     syscall.Handle
	edtUnit     syscall.Handle
	lblSource   syscall.Handle
	btnSource   syscall.Handle
	btnMirror   syscall.Handle
	mirror      bool
	mode        int

	// Modo Automático
	lblAutoInfo syscall.Handle

	// Modo Manual (escala + celdas)
	lblScale      syscall.Handle
	edtStart      syscall.Handle
	lblArrow      syscall.Handle
	edtEnd        syscall.Handle
	btnGen        syscall.Handle
	lblCells      syscall.Handle
	edtValues     syscall.Handle
	lblManualHint syscall.Handle

	// Modo Desde .bin (dirección hex + formato + factor/offset)
	lblAddr    syscall.Handle
	edtAddr    syscall.Handle
	btnHexCur  syscall.Handle
	lblFmt     syscall.Handle
	btnFmt     syscall.Handle
	btnOrd     syscall.Handle
	selFmtIdx  int
	selOrdIdx  int
	lblFac     syscall.Handle
	edtFactor  syscall.Handle
	edtOffset  syscall.Handle
	lblBinHint syscall.Handle
}

type mapPropsDialogState struct {
	parent    *guiAppState
	hwnd      syscall.Handle
	editIdx   int // -1 = crear mapa nuevo, >=0 = editar mapa existente
	activeTab int // 0=Mapa(Z), 1=Eje X, 2=Eje Y

	btnTabZ syscall.Handle
	btnTabX syscall.Handle
	btnTabY syscall.Handle

	// Controles de pestaña 0: Mapa (Z)
	zCtrls       []syscall.Handle
	lblNombre    syscall.Handle
	lblDesc      syscall.Handle
	lblAddr      syscall.Handle
	lblDims      syscall.Handle
	lblDimsX     syscall.Handle
	lblFmt       syscall.Handle
	lblFac       syscall.Handle
	lblUnit      syscall.Handle
	lblPresets   syscall.Handle
	edtNombre    syscall.Handle
	edtDesc      syscall.Handle
	edtAddr      syscall.Handle
	btnHexCur    syscall.Handle
	edtFilas     syscall.Handle
	edtCols      syscall.Handle
	edtSkipBytes syscall.Handle
	edtRowSkip   syscall.Handle
	btnFmt       syscall.Handle
	btnOrd       syscall.Handle
	selFmtIdx    int
	selOrdIdx    int
	edtFactor    syscall.Handle
	edtOffset    syscall.Handle
	edtPrec      syscall.Handle
	btnRecip     syscall.Handle
	reciprocal   bool
	edtUnidad    syscall.Handle
	btnTrans     syscall.Handle
	transposed   bool
	btnPresets   [6]syscall.Handle
	lblZHint     syscall.Handle

	// Controles de pestañas 1 y 2: Eje X y Eje Y
	axX mapAxisControls
	axY mapAxisControls

	btnOk     syscall.Handle
	btnCancel syscall.Handle
}

var activeMapPropsDlg *mapPropsDialogState

var mapPropFormatList = []binols.ValueFormat{
	binols.FormatUByte,
	binols.FormatSByte,
	binols.FormatUWord,
	binols.FormatSWord,
	binols.FormatULong,
	binols.FormatSLong,
	binols.FormatFloat,
}

func (st *mapPropsDialogState) esControlEditPropio(h syscall.Handle) bool {
	if st == nil || h == 0 {
		return false
	}
	switch h {
	case st.edtNombre, st.edtDesc, st.edtAddr, st.edtFilas, st.edtCols, st.edtSkipBytes, st.edtRowSkip, st.edtFactor, st.edtOffset, st.edtPrec, st.edtUnidad,
		st.axX.edtName, st.axX.edtUnit, st.axX.edtStart, st.axX.edtEnd, st.axX.edtValues, st.axX.edtAddr, st.axX.edtFactor, st.axX.edtOffset,
		st.axY.edtName, st.axY.edtUnit, st.axY.edtStart, st.axY.edtEnd, st.axY.edtValues, st.axY.edtAddr, st.axY.edtFactor, st.axY.edtOffset:
		return true
	}
	return false
}

func (st *mapPropsDialogState) esLabelMuted(h syscall.Handle) bool {
	if st == nil || h == 0 {
		return false
	}
	switch h {
	case st.lblZHint,
		st.axX.lblAutoInfo, st.axX.lblManualHint, st.axX.lblBinHint,
		st.axY.lblAutoInfo, st.axY.lblManualHint, st.axY.lblBinHint:
		return true
	}
	return false
}

// generarEscalaLineal construye count valores equiespaciados de inicio a fin.
func generarEscalaLineal(inicio, fin float64, count int) []float64 {
	if count <= 0 {
		return nil
	}
	if count == 1 {
		return []float64{math.Round(inicio*10000) / 10000}
	}
	out := make([]float64, count)
	step := (fin - inicio) / float64(count-1)
	for i := 0; i < count; i++ {
		v := inicio + step*float64(i)
		out[i] = math.Round(v*10000) / 10000
	}
	return out
}

// parsearListaValoresEje parsea números separados por coma, punto y coma o espacios.
func parsearListaValoresEje(txt string) ([]float64, error) {
	fields := strings.FieldsFunc(strings.TrimSpace(txt), func(r rune) bool {
		return r == ',' || r == ';' || r == ' ' || r == '\t' || r == '\r' || r == '\n'
	})
	if len(fields) == 0 {
		return nil, fmt.Errorf("empty axis values")
	}
	out := make([]float64, 0, len(fields))
	for _, f := range fields {
		v, err := strconv.ParseFloat(f, 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			return nil, fmt.Errorf("invalid axis value %q", f)
		}
		out = append(out, v)
	}
	return out, nil
}

// normalizarValoresEje ajusta la longitud de vals a count celdas:
//   - len==count: copia exacta
//   - len==2 && count>2: rampa lineal automática entre vals[0] y vals[1]
//   - len>count: recorta a count
//   - len<count: extiende linealmente usando el último paso
func normalizarValoresEje(vals []float64, count int) []float64 {
	if count <= 0 || len(vals) == 0 {
		return nil
	}
	if len(vals) == count {
		return append([]float64(nil), vals...)
	}
	if len(vals) == 2 && count > 2 {
		return generarEscalaLineal(vals[0], vals[1], count)
	}
	if len(vals) > count {
		return append([]float64(nil), vals[:count]...)
	}
	out := make([]float64, count)
	copy(out, vals)
	step := 1.0
	if len(vals) >= 2 {
		step = vals[len(vals)-1] - vals[len(vals)-2]
	}
	for i := len(vals); i < count; i++ {
		v := out[i-1] + step
		out[i] = math.Round(v*10000) / 10000
	}
	return out
}

func formatearListaValoresEje(vals []float64) string {
	if len(vals) == 0 {
		return ""
	}
	parts := make([]string, len(vals))
	for i, v := range vals {
		parts[i] = formatAxisVal(v)
	}
	return strings.Join(parts, ", ")
}

func parsearFloatFlexible(s string) (float64, error) {
	t := strings.TrimSpace(strings.ReplaceAll(s, ",", "."))
	v, err := strconv.ParseFloat(t, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, fmt.Errorf("invalid number")
	}
	return v, nil
}

func axisSourceLabel(mode int) string {
	switch mode {
	case axisSrcManual:
		return tr("mp_ax_src_manual", "Manual (escala / celdas)")
	case axisSrcBin:
		return tr("mp_ax_src_bin", "Desde .bin (dirección hex)")
	default:
		return tr("mp_ax_src_auto", "Automático (C00.. / R00..)")
	}
}

func fmtIndexForValueFormat(f binols.ValueFormat) int {
	for i, item := range mapPropFormatList {
		if item == f {
			return i
		}
	}
	return 2 // FormatUWord por defecto
}

func (g *guiAppState) guardarPropiedadesMapa(editIdx int, nombre string, addr uint64, filas, cols int, fmtVal binols.ValueFormat, bigEnd bool, factor, offset float64, unidad string) error {
	return g.guardarPropiedadesMapaConEjes(editIdx, nombre, addr, filas, cols, fmtVal, bigEnd, factor, offset, unidad, nil, nil)
}

func (g *guiAppState) guardarPropiedadesMapaConEjes(editIdx int, nombre string, addr uint64, filas, cols int, fmtVal binols.ValueFormat, bigEnd bool, factor, offset float64, unidad string, axX, axY *mapAxisConfig) error {
	return g.guardarPropiedadesMapaPro(editIdx, nombre, addr, filas, cols, fmtVal, bigEnd, factor, offset, unidad, axX, axY, nil)
}

func (g *guiAppState) guardarPropiedadesMapaPro(editIdx int, nombre string, addr uint64, filas, cols int, fmtVal binols.ValueFormat, bigEnd bool, factor, offset float64, unidad string, axX, axY *mapAxisConfig, pro *mapProOptions) error {
	if g.img == nil {
		return fmt.Errorf("open binary first")
	}
	nombre = strings.TrimSpace(nombre)
	if nombre == "" {
		nombre = fmt.Sprintf("Map_%dx%d_0x%X", filas, cols, addr)
	}
	if filas < 1 {
		filas = 1
	}
	if cols < 1 {
		cols = 1
	}
	if filas > 64 {
		filas = 64
	}
	if cols > 64 {
		cols = 64
	}
	if factor == 0 {
		factor = 1.0
	}
	if g.ecu == nil {
		g.ecu = &binols.Ecu{
			Nombre:       filepath.Base(g.binPath) + " (My Maps)",
			CompuMethods: map[string]binols.CompuMethod{},
		}
		g.a2lPath = g.ecu.Nombre
	}
	if g.ecu.CompuMethods == nil {
		g.ecu.CompuMethods = map[string]binols.CompuMethod{}
	}

	bo := "MSB_FIRST"
	if bigEnd {
		bo = "MSB_LAST"
	}
	unitTrim := strings.TrimSpace(unidad)
	recip := pro != nil && pro.Reciprocal
	wantPrec := -1
	if pro != nil && pro.Precision >= 0 && pro.Precision <= 6 {
		wantPrec = pro.Precision
	}
	cmName := ""
	reusePrevCM := false
	if editIdx >= 0 && editIdx < len(g.ecu.Caracteristicas) {
		prev := g.ecu.Caracteristicas[editIdx]
		if prev.Conversion != "" && !strings.EqualFold(prev.Conversion, "NO_COMPU_METHOD") {
			if prevCM, ok := g.ecu.CompuMethods[prev.Conversion]; ok {
				_, _, prevRecip := prevCM.EsReciproco()
				precMatch := wantPrec < 0 || prevCM.Decimales() == wantPrec
				if prevRecip == recip && precMatch && prevCM.TieneLinear &&
					math.Abs(prevCM.CoeffsLinear[0]-factor) <= 1e-9 &&
					math.Abs(prevCM.CoeffsLinear[1]-offset) <= 1e-9 &&
					strings.TrimSpace(prevCM.Unit) == unitTrim {
					cmName = prev.Conversion
					reusePrevCM = true
				}
			}
		}
	}
	if !reusePrevCM && (recip || wantPrec >= 0 || math.Abs(factor-1.0) > 1e-9 || math.Abs(offset) > 1e-9 || unitTrim != "") {
		cmName = fmt.Sprintf("CM_USER_%X", addr)
		convType := "LINEAR"
		if recip {
			convType = "RECIPROCAL"
		}
		fmtStr := ""
		if wantPrec >= 0 {
			fmtStr = fmt.Sprintf("%%.%d", wantPrec)
		}
		g.ecu.CompuMethods[cmName] = binols.CompuMethod{
			Nombre:         cmName,
			ConversionType: convType,
			Format:         fmtStr,
			Unit:           unitTrim,
			TieneLinear:    true,
			CoeffsLinear:   [2]float64{factor, offset},
			Reciprocal:     recip,
		}
	}

	skipB, rowSkipB := 0, 0
	if pro != nil {
		if pro.SkipBytes > 0 {
			skipB = pro.SkipBytes
		}
		if pro.RowSkipBytes > 0 {
			rowSkipB = pro.RowSkipBytes
		}
	}

	aCopy := addr
	nuevo := binols.Characteristic{
		Nombre:       nombre,
		Address:      &aCopy,
		Format:       fmtVal,
		ByteOrder:    bo,
		Unit:         unitTrim,
		Dims:         []int{filas, cols},
		Conversion:   cmName,
		Deposit:      "USER_" + fmtVal.Nombre(),
		Reciprocal:   recip,
		SkipBytes:    skipB,
		RowSkipBytes: rowSkipB,
		EsPotencial:  false, // Al guardar/confirmar pasa a "My Maps"
	}

	if editIdx >= 0 && editIdx < len(g.ecu.Caracteristicas) {
		prev := g.ecu.Caracteristicas[editIdx]
		nuevo.Descripcion = prev.Descripcion
		nuevo.Folder = prev.Folder
		nuevo.TipoASAP2 = prev.TipoASAP2
		nuevo.Lower = prev.Lower
		nuevo.Upper = prev.Upper
		if prev.Deposit != "" && !strings.HasPrefix(prev.Deposit, "USER_") && prev.Format == fmtVal {
			nuevo.Deposit = prev.Deposit
		}
		nuevo.Marcado = prev.Marcado
		nuevo.A9Verified = prev.A9Verified
		nuevo.NotaOrigen = prev.NotaOrigen
		nuevo.GhidraXRefs = prev.GhidraXRefs
		nuevo.FncIndexMode = prev.FncIndexMode
		nuevo.Transposed = prev.Transposed
		if pro == nil {
			nuevo.Reciprocal = prev.Reciprocal
			nuevo.SkipBytes = prev.SkipBytes
			nuevo.RowSkipBytes = prev.RowSkipBytes
		}
		if axX == nil {
			nuevo.AxisXAddr = prev.AxisXAddr
			nuevo.AxisX = prev.AxisX
			nuevo.AxisXName = prev.AxisXName
			nuevo.AxisXUnit = prev.AxisXUnit
			nuevo.AxisXConv = prev.AxisXConv
			nuevo.AxisXFormat = prev.AxisXFormat
			nuevo.AxisXByteOrder = prev.AxisXByteOrder
			nuevo.AxisXMirror = prev.AxisXMirror
		}
		if axY == nil {
			nuevo.AxisYAddr = prev.AxisYAddr
			nuevo.AxisY = prev.AxisY
			nuevo.AxisYName = prev.AxisYName
			nuevo.AxisYUnit = prev.AxisYUnit
			nuevo.AxisYConv = prev.AxisYConv
			nuevo.AxisYFormat = prev.AxisYFormat
			nuevo.AxisYByteOrder = prev.AxisYByteOrder
			nuevo.AxisYMirror = prev.AxisYMirror
		}
	}
	if pro != nil && pro.HasDesc {
		nuevo.Descripcion = strings.TrimSpace(pro.Description)
	}
	if filas == 1 && cols == 1 {
		nuevo.Dims = nil
	}
	if axX != nil {
		nuevo.AxisXMirror = axX.Mirror
	}
	if axY != nil {
		nuevo.AxisYMirror = axY.Mirror
	}

	aplicarCfgEje := func(cfg *mapAxisConfig, count int, suf string,
		outAddr **uint64, outPts *[]float64, outName, outUnit, outConv *string,
		outFmt *binols.ValueFormat, outBO *string,
	) error {
		if cfg == nil {
			return nil
		}
		*outName = strings.TrimSpace(cfg.Name)
		*outUnit = strings.TrimSpace(cfg.Unit)
		switch cfg.Mode {
		case axisSrcAuto:
			*outAddr = nil
			*outPts = nil
			*outConv = ""
			*outFmt = binols.FormatOtro
			*outBO = ""
		case axisSrcManual:
			norm := normalizarValoresEje(cfg.Values, count)
			if len(norm) == 0 {
				return fmt.Errorf("axis %s values required", suf)
			}
			*outAddr = nil
			*outPts = norm
			*outConv = ""
			*outFmt = binols.FormatOtro
			*outBO = ""
		case axisSrcBin:
			a := cfg.Addr
			*outAddr = &a
			*outPts = nil // Lectura en vivo desde .bin (con soporte completo de edición y Undo)
			af := cfg.Format
			if af == binols.FormatOtro {
				af = binols.FormatUWord
			}
			*outFmt = af
			if cfg.BigEndian {
				*outBO = "MSB_LAST"
			} else {
				*outBO = "MSB_FIRST"
			}
			fac := cfg.Factor
			if fac == 0 {
				fac = 1.0
			}
			if math.Abs(fac-1.0) > 1e-9 || math.Abs(cfg.Offset) > 1e-9 {
				axCM := fmt.Sprintf("CM_USER_%X_%s", addr, suf)
				g.ecu.CompuMethods[axCM] = binols.CompuMethod{
					Nombre:         axCM,
					ConversionType: "LINEAR",
					Unit:           *outUnit,
					TieneLinear:    true,
					CoeffsLinear:   [2]float64{fac, cfg.Offset},
				}
				*outConv = axCM
			} else {
				*outConv = ""
			}
		}
		return nil
	}

	if err := aplicarCfgEje(axX, cols, "X",
		&nuevo.AxisXAddr, &nuevo.AxisX, &nuevo.AxisXName, &nuevo.AxisXUnit, &nuevo.AxisXConv,
		&nuevo.AxisXFormat, &nuevo.AxisXByteOrder); err != nil {
		return err
	}
	if err := aplicarCfgEje(axY, filas, "Y",
		&nuevo.AxisYAddr, &nuevo.AxisY, &nuevo.AxisYName, &nuevo.AxisYUnit, &nuevo.AxisYConv,
		&nuevo.AxisYFormat, &nuevo.AxisYByteOrder); err != nil {
		return err
	}

	if editIdx >= 0 && editIdx < len(g.ecu.Caracteristicas) {
		g.ecu.Caracteristicas[editIdx] = nuevo
		g.selCharIdx = editIdx
	} else {
		g.ecu.Caracteristicas = append(g.ecu.Caracteristicas, nuevo)
		g.selCharIdx = len(g.ecu.Caracteristicas) - 1
	}

	setCtrlText(g.btnSesion, tr("session", "Sesión")+": "+filepath.Base(g.a2lPath))
	g.refrescarLista()
	for i, ci := range g.filtradas {
		if ci == g.selCharIdx {
			g.listSelIdx = i
			break
		}
	}
	if g.lvCaracts != 0 {
		fnInvalidateRect.Call(uintptr(g.lvCaracts), 0, 0)
	}
	g.seleccionarTab(0)
	g.aprenderMapaConfirmado(nuevo)
	g.actualizarTituloYEstado(fmt.Sprintf(tr("st_map_saved", "Mapa guardado en My Maps: %s @ 0x%06X (%dx%d %s)"), nombre, addr, filas, cols, fmtVal.Nombre()))
	return nil
}

func (g *guiAppState) abrirDialogoPropiedadesMapa() {
	g.abrirDialogoPropiedadesMapaParaIndice(-1, 0)
}

func (g *guiAppState) abrirDialogoPropiedadesMapaTab(initialTab int) {
	g.abrirDialogoPropiedadesMapaParaIndice(-1, initialTab)
}

// abrirDialogoPropiedadesMapaParaIndice abre Propiedades del Mapa para explicitCharIdx si >=0
// (usado desde clic derecho en Map Selection sin cambiar el mapa activo, T9), o según la vista actual si <0.
func (g *guiAppState) abrirDialogoPropiedadesMapaParaIndice(explicitCharIdx int, initialTab int) {
	if g.img == nil {
		g.actualizarTituloYEstado(tr("st_open_bin_first", "Open a main binary (Ctrl+B) first."))
		return
	}
	if activeMapPropsDlg != nil && activeMapPropsDlg.hwnd != 0 {
		fnDestroyWindow.Call(uintptr(activeMapPropsDlg.hwnd))
	}
	if initialTab < 0 || initialTab > 2 {
		initialTab = 0
	}

	// Determinar valores por defecto según la vista actual (Hexdump, Binario 2D o mapa activo/explícito)
	editIdx := -1
	defNombre := "MyMap"
	defAddr := uint64(0)
	defFilas, defCols := 8, 8
	defFmt := binols.FormatUWord
	defBigEnd := g.viewBigEnd
	defFactor, defOffset := 1.0, 0.0
	defUnit := ""
	defDesc := ""
	defPrec := -1
	defTransposed := false
	defReciprocal := false
	defSkipBytes := 0
	defRowSkipBytes := 0

	defAxX := mapAxisConfig{Mode: axisSrcAuto, Format: binols.FormatUWord, BigEndian: g.viewBigEnd, Factor: 1.0}
	defAxY := mapAxisConfig{Mode: axisSrcAuto, Format: binols.FormatUWord, BigEndian: g.viewBigEnd, Factor: 1.0}

	targetCharIdx := explicitCharIdx
	if targetCharIdx < 0 && !(g.tabActiva == 3 && g.hexSelValid) && !(g.tabActiva == 1 && (g.viewBin2D || g.ecu == nil || g.selCharIdx < 0) && g.bin2DSelValid) {
		targetCharIdx = g.selCharIdx
	}

	if explicitCharIdx < 0 && g.tabActiva == 3 && g.hexSelValid {
		lo, _, cnt, step, ok := g.hexSelRange()
		if ok {
			defAddr = lo
			defNombre = fmt.Sprintf("Map_0x%06X", lo)
			if cnt > 1 {
				defFilas = 1
				defCols = cnt
			}
			switch step {
			case 1:
				if g.viewSigned {
					defFmt = binols.FormatSByte
				} else {
					defFmt = binols.FormatUByte
				}
			case 2:
				if g.viewSigned {
					defFmt = binols.FormatSWord
				} else {
					defFmt = binols.FormatUWord
				}
			case 4:
				if g.viewFloat {
					defFmt = binols.FormatFloat
				} else if g.viewSigned {
					defFmt = binols.FormatSLong
				} else {
					defFmt = binols.FormatULong
				}
			}
		}
	} else if explicitCharIdx < 0 && g.tabActiva == 1 && (g.viewBin2D || g.ecu == nil || g.selCharIdx < 0) && g.bin2DSelValid {
		lo, hi := g.bin2DSelStart, g.bin2DSelEnd
		if hi < lo {
			lo, hi = hi, lo
		}
		step := g.bin2DStep()
		defAddr = lo
		defNombre = fmt.Sprintf("Map_0x%06X", lo)
		defBigEnd = g.viewBigEnd
		switch step {
		case 1:
			if g.viewSigned {
				defFmt = binols.FormatSByte
			} else {
				defFmt = binols.FormatUByte
			}
		case 2:
			if g.viewSigned {
				defFmt = binols.FormatSWord
			} else {
				defFmt = binols.FormatUWord
			}
		case 4:
			if g.viewFloat {
				defFmt = binols.FormatFloat
			} else if g.viewSigned {
				defFmt = binols.FormatSLong
			} else {
				defFmt = binols.FormatULong
			}
		}
		wm := binols.AnalizarOndaSeleccion(g.img, lo, hi, step, g.viewBigEnd, g.viewSigned, g.viewFloat, g.perfilECU)
		if wm.Valido && wm.Filas >= 1 && wm.Cols >= 1 {
			defFilas = wm.Filas
			defCols = wm.Cols
			if wm.Formato != binols.FormatOtro {
				defFmt = wm.Formato
				defBigEnd = wm.BigEndian
			}
			if wm.TipoMapa != "" && wm.TipoMapa != "Mapa 2D/3D" {
				defNombre = fmt.Sprintf("%s_0x%06X", strings.ReplaceAll(wm.TipoMapa, " ", "_"), lo)
			}
			if wm.Unidad != "" && wm.Unidad != "raw" {
				defUnit = wm.Unidad
			}
			// Pre-rellenar automáticamente los ejes X/Y detectados desde la onda 2D
			if len(wm.EjeX) > 0 {
				defAxX.Mode = axisSrcManual
				defAxX.Values = append([]float64(nil), wm.EjeX...)
				defAxX.Name = wm.EjeXNombre
			}
			if len(wm.EjeY) > 0 {
				defAxY.Mode = axisSrcManual
				defAxY.Values = append([]float64(nil), wm.EjeY...)
				defAxY.Name = wm.EjeYNombre
			}
		} else {
			cells := int((hi-lo)/uint64(step)) + 1
			if cells >= 16 {
				side := int(math.Round(math.Sqrt(float64(cells))))
				if side < 2 {
					side = 2
				}
				defFilas = side
				defCols = (cells + side - 1) / side
			} else {
				defFilas = 1
				defCols = cells
			}
		}
		if eng := g.obtenerNeuralEngine(); eng != nil && defFilas >= 1 && defCols >= 1 {
			var resNN binols.NeuralEnsembleResult
			if wm.Valido {
				resNN = binols.EvaluarOndaConMotorNeuronal(g.img, defAddr, wm, defUnit, g.perfilECU, eng)
			} else {
				resNN = binols.EvaluarMapaConMotorNeuronal(g.img, defAddr, defFilas, defCols, defFmt, defBigEnd, wm.EjeX, wm.EjeY, wm.EjeXNombre, wm.EjeYNombre, defUnit, g.perfilECU, eng)
			}
			if !resNN.IsAnomalyRejected && !resNN.IsNewDiscovery && resNN.FinalConf >= 58 && resNN.FinalMapType != "" &&
				!strings.EqualFold(resNN.FinalMapType, "Unknown") && !strings.EqualFold(resNN.FinalMapType, "Axis / 1D Curve") {
				if esNombreMapaGenerico(defNombre) {
					defNombre = fmt.Sprintf("%s_0x%06X", sanitizarNombreMapaNN(resNN.FinalMapType), defAddr)
				}
				if defUnit == "" || defUnit == "raw" {
					if u := binols.UnidadSugeridaMapaNN(resNN.FinalMapType); u != "" {
						defUnit = u
					}
				}
			}
		}
	} else if g.ecu != nil && targetCharIdx >= 0 && targetCharIdx < len(g.ecu.Caracteristicas) {
		c := &g.ecu.Caracteristicas[targetCharIdx]
		editIdx = targetCharIdx
		defNombre = c.Nombre
		defDesc = c.Descripcion
		if c.Address != nil {
			defAddr = *c.Address
		}
		if len(c.Dims) >= 2 {
			defFilas, defCols = c.Dims[0], c.Dims[1]
		} else if len(c.Dims) == 1 && c.Dims[0] > 0 {
			defFilas, defCols = 1, c.Dims[0]
		} else {
			defFilas, defCols = 1, 1
		}
		defFmt = c.Format
		defBigEnd = strings.EqualFold(c.ByteOrder, "MSB_LAST")
		defUnit = c.Unit
		defTransposed = c.Transposed
		defReciprocal = c.Reciprocal
		defSkipBytes = c.SkipBytes
		defRowSkipBytes = c.RowSkipBytes
		defAxX.Mirror = c.AxisXMirror
		defAxY.Mirror = c.AxisYMirror

		// Cargar Factor/Offset existentes de Z (LINEAR, RECIPROCAL o RAT_FUNC) en vez de resetear a 1/0
		if c.Conversion != "" && g.ecu.CompuMethods != nil {
			if cm, ok := g.ecu.CompuMethods[c.Conversion]; ok {
				defPrec = cm.Decimales()
				if fac, off, isRecip := cm.EsReciproco(); isRecip {
					defFactor, defOffset = fac, off
					defReciprocal = true
				} else if fac, off, okLin := cm.FactorOffsetLineal(); okLin {
					defFactor, defOffset = fac, off
				}
			}
		}

		// Cargar configuración existente de Eje X y Eje Y
		cargarDefEje := func(dst *mapAxisConfig, addrPtr *uint64, pts []float64, name, unit, conv string, axFmt binols.ValueFormat, axBO string) {
			dst.Name = name
			dst.Unit = unit
			if axFmt != binols.FormatOtro {
				dst.Format = axFmt
			} else {
				dst.Format = binols.FormatUWord
			}
			if axBO != "" {
				dst.BigEndian = strings.EqualFold(axBO, "MSB_LAST")
			} else {
				dst.BigEndian = defBigEnd
			}
			if conv != "" && g.ecu.CompuMethods != nil {
				if cm, ok := g.ecu.CompuMethods[conv]; ok {
					if fac, off, okLin := cm.FactorOffsetLineal(); okLin {
						dst.Factor, dst.Offset = fac, off
					}
				}
			}
			if addrPtr != nil {
				dst.Addr = *addrPtr
			}
			if addrPtr != nil && len(pts) == 0 {
				dst.Mode = axisSrcBin
			} else if len(pts) > 0 {
				dst.Mode = axisSrcManual
				dst.Values = make([]float64, len(pts))
				if conv != "" && g.ecu.CompuMethods != nil {
					if cm, ok := g.ecu.CompuMethods[conv]; ok {
						for i, p := range pts {
							dst.Values[i] = cm.AValorFisico(p)
						}
					} else {
						copy(dst.Values, pts)
					}
				} else {
					copy(dst.Values, pts)
				}
			} else {
				dst.Mode = axisSrcAuto
			}
		}
		cargarDefEje(&defAxX, c.AxisXAddr, c.AxisX, c.AxisXName, c.AxisXUnit, c.AxisXConv, c.AxisXFormat, c.AxisXByteOrder)
		cargarDefEje(&defAxY, c.AxisYAddr, c.AxisY, c.AxisYName, c.AxisYUnit, c.AxisYConv, c.AxisYFormat, c.AxisYByteOrder)

		if c.EsPotencial && esNombreMapaGenerico(defNombre) && g.img != nil && defFilas >= 1 && defCols >= 1 {
			if eng := g.obtenerNeuralEngine(); eng != nil {
				resNN := binols.EvaluarMapaConMotorNeuronal(g.img, defAddr, defFilas, defCols, defFmt, defBigEnd, c.AxisX, c.AxisY, c.AxisXName, c.AxisYName, defUnit, g.perfilECU, eng)
				if !resNN.IsNewDiscovery && resNN.FinalConf >= 58 && resNN.FinalMapType != "" &&
					!strings.EqualFold(resNN.FinalMapType, "Unknown") && !strings.EqualFold(resNN.FinalMapType, "Axis / 1D Curve") {
					defNombre = fmt.Sprintf("%s (%dx%d)", resNN.FinalMapType, defFilas, defCols)
					if defUnit == "" || defUnit == "raw" {
						if u := binols.UnidadSugeridaMapaNN(resNN.FinalMapType); u != "" {
							defUnit = u
						}
					}
				}
			}
		}
	}

	hCur, _, _ := fnLoadCursorW.Call(0, gIDCArrow)
	hIconBig, hIconSm := crearIconosPikachu()
	className := utf16Ptr("BinolsMapPropsDlgClass")
	wc := gWndClassExW{
		cbSize:        uint32(unsafe.Sizeof(gWndClassExW{})),
		lpfnWndProc:   syscall.NewCallback(guiMapPropsWndProc),
		hInstance:     g.hInst,
		hIcon:         hIconBig,
		hCursor:       syscall.Handle(hCur),
		hbrBackground: g.brushBg,
		lpszClassName: className,
		hIconSm:       hIconSm,
	}
	fnRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	style := uint32(gWSOverlappedWindow | gWSVisible | gWSClipChildren)
	baseCW, baseCH := uiClampClientToScreen(uiPx32(680), uiPx32(520))
	dw, dh := ajustarTamanoVentanaCliente(baseCW, baseCH, style, 0)
	dx, dy := centrarVentanaSobrePadre(g.hwnd, dw, dh)

	title := tr("mp_title_new", "Crear Mapa (Map Pack)")
	if editIdx >= 0 {
		title = tr("mp_title_edit", "Propiedades del Mapa (Mis Mapas)")
	}

	hwnd, _, _ := fnCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(utf16Ptr(title))),
		uintptr(style),
		uintptr(dx), uintptr(dy), uintptr(dw), uintptr(dh),
		uintptr(g.hwnd), 0, uintptr(g.hInst), 0,
	)
	if hwnd == 0 {
		return
	}
	activarBarraTituloOscura(syscall.Handle(hwnd))
	aplicarScrollbarOscuraWin32(syscall.Handle(hwnd))
	aplicarIconoVentanaPikachu(syscall.Handle(hwnd), hIconBig, hIconSm)

	selFmt := fmtIndexForValueFormat(defFmt)
	ordIdx := 0
	if defBigEnd {
		ordIdx = 1
	}

	st := &mapPropsDialogState{
		parent:     g,
		hwnd:       syscall.Handle(hwnd),
		editIdx:    editIdx,
		activeTab:  initialTab,
		selFmtIdx:  selFmt,
		selOrdIdx:  ordIdx,
		transposed: defTransposed,
		reciprocal: defReciprocal,
	}
	activeMapPropsDlg = st

	mk := func(cls, txt string, style uint32, id uintptr, x, y, w, h int32, font syscall.Handle) syscall.Handle {
		ch, _, _ := fnCreateWindowExW.Call(
			0, uintptr(unsafe.Pointer(utf16Ptr(cls))), uintptr(unsafe.Pointer(utf16Ptr(txt))),
			uintptr(style), uintptr(x), uintptr(y), uintptr(w), uintptr(h),
			hwnd, id, uintptr(g.hInst), 0,
		)
		if ch != 0 && font != 0 {
			fnSendMessageW.Call(ch, gWMSetFont, uintptr(font), 1)
		}
		return syscall.Handle(ch)
	}

	lblS := uint32(gWSChild | gWSVisible | gSSLeft | 0x0080) // SS_NOPREFIX
	edtS := uint32(gWSChild | gWSVisible | gWSTabStop | gWSBorder | gESAutoHScroll)
	edtMultiS := uint32(gWSChild | gWSVisible | gWSTabStop | gWSBorder | gWSVScroll | gESMultiline | gESAutoVScroll)
	btnS := uint32(gWSChild | gWSVisible | gWSTabStop | gBSOwnerDraw)

	// Barra superior de 3 pestañas oscuras (Mapa Z | Eje X | Eje Y)
	st.btnTabZ = mk("BUTTON", tr("mp_tab_z", "Mapa (Z)"), btnS, idMpTabZ, 16, 12, 198, 30, g.fontUI)
	st.btnTabX = mk("BUTTON", tr("mp_tab_x", "Eje X (Cols)"), btnS, idMpTabX, 222, 12, 198, 30, g.fontUI)
	st.btnTabY = mk("BUTTON", tr("mp_tab_y", "Eje Y (Filas)"), btnS, idMpTabY, 428, 12, 198, 30, g.fontUI)

	// ===== Pestaña 0: Mapa (Z) =====
	addZ := func(h syscall.Handle) syscall.Handle {
		st.zCtrls = append(st.zCtrls, h)
		return h
	}
	y := int32(58)
	st.lblNombre = addZ(mk("STATIC", tr("mp_name", "Nombre:"), lblS, 0, 16, y+4, 198, 20, g.fontUI))
	st.edtNombre = addZ(mk("EDIT", defNombre, edtS, 0, 220, y, 406, 26, g.fontUI))
	y += 34

	st.lblDesc = addZ(mk("STATIC", tr("mp_desc", "Descripción:"), lblS, 0, 16, y+4, 198, 20, g.fontUI))
	st.edtDesc = addZ(mk("EDIT", defDesc, edtS, 0, 220, y, 406, 26, g.fontUI))
	y += 34

	st.lblAddr = addZ(mk("STATIC", tr("mp_addr", "Dirección (hex):"), lblS, 0, 16, y+4, 198, 20, g.fontUI))
	st.edtAddr = addZ(mk("EDIT", fmt.Sprintf("0x%06X", defAddr), edtS, 0, 220, y, 210, 26, g.fontMono))
	st.btnHexCur = addZ(mk("BUTTON", tr("mp_from_hex", "Desde cursor Hex"), btnS, idMpBtnHexCur, 440, y, 186, 26, g.fontUI))
	y += 34

	st.lblDims = addZ(mk("STATIC", tr("mp_dims", "Filas × Cols:"), lblS, 0, 16, y+4, 198, 20, g.fontUI))
	st.edtFilas = addZ(mk("EDIT", strconv.Itoa(defFilas), edtS, 0, 220, y, 72, 26, g.fontMono))
	st.lblDimsX = addZ(mk("STATIC", "×", lblS, 0, 298, y+4, 18, 20, g.fontUI))
	st.edtCols = addZ(mk("EDIT", strconv.Itoa(defCols), edtS, 0, 320, y, 72, 26, g.fontMono))
	transLbl := tr("mp_orient_normal", "Orientación: Normal")
	if defTransposed {
		transLbl = tr("mp_orient_trans", "Orientación: Transp. (T)")
	}
	st.btnTrans = addZ(mk("BUTTON", transLbl, btnS, idMpBtnTrans, 408, y, 218, 26, g.fontUI))
	y += 34

	st.lblFmt = addZ(mk("STATIC", tr("mp_fmt", "Formato / Orden:"), lblS, 0, 16, y+4, 198, 20, g.fontUI))
	ordLbl := "LoHi (LE)"
	if ordIdx == 1 {
		ordLbl = "HiLo (BE)"
	}
	st.btnFmt = addZ(mk("BUTTON", mapPropFormatList[selFmt].Nombre(), btnS, idMpBtnFmt, 220, y, 196, 26, g.fontUI))
	st.btnOrd = addZ(mk("BUTTON", ordLbl, btnS, idMpBtnOrd, 426, y, 200, 26, g.fontUI))
	y += 34

	st.lblFac = addZ(mk("STATIC", tr("mp_fac_prec", "Factor / Offset / Dec:"), lblS, 0, 16, y+4, 198, 20, g.fontUI))
	st.edtFactor = addZ(mk("EDIT", fmt.Sprintf("%g", defFactor), edtS, 0, 220, y, 100, 26, g.fontMono))
	st.edtOffset = addZ(mk("EDIT", fmt.Sprintf("%g", defOffset), edtS, 0, 326, y, 90, 26, g.fontMono))
	precInit := ""
	if defPrec >= 0 {
		precInit = strconv.Itoa(defPrec)
	}
	st.edtPrec = addZ(mk("EDIT", precInit, edtS, 0, 422, y, 48, 26, g.fontMono))
	recipLbl := tr("mp_recip_off", "Recíproco: OFF")
	if defReciprocal {
		recipLbl = tr("mp_recip_on", "Recíproco: ON (F/X)")
	}
	st.btnRecip = addZ(mk("BUTTON", recipLbl, btnS, idMpBtnRecip, 476, y, 150, 26, g.fontUI))
	y += 34

	st.lblUnit = addZ(mk("STATIC", tr("mp_unit_skip", "Unidad / Saltar B / Fila:"), lblS, 0, 16, y+4, 200, 20, g.fontUI))
	st.edtUnidad = addZ(mk("EDIT", defUnit, edtS, 0, 220, y, 172, 26, g.fontUI))
	st.edtSkipBytes = addZ(mk("EDIT", strconv.Itoa(defSkipBytes), edtS, 0, 402, y, 106, 26, g.fontMono))
	st.edtRowSkip = addZ(mk("EDIT", strconv.Itoa(defRowSkipBytes), edtS, 0, 518, y, 108, 26, g.fontMono))
	y += 34

	st.lblPresets = addZ(mk("STATIC", tr("mp_presets_lbl", "Presets físicos:"), lblS, 0, 16, y+4, 198, 20, g.fontUI))
	for pi, pr := range mapPhysicalPresets {
		px := int32(220 + pi*68)
		bw := int32(64)
		if pi == len(mapPhysicalPresets)-1 {
			bw = 68
		}
		st.btnPresets[pi] = addZ(mk("BUTTON", pr.Label, btnS, uintptr(idMpPresetBase+pi), px, y, bw, 26, g.fontUI))
	}
	y += 34

	st.lblZHint = addZ(mk("STATIC", tr("mp_z_hint_pro", "Recíproco aplica Factor/Raw+Offset. Dec fija decimales (0..6). Saltar B y Fila admiten mapas intercalados. Usa pestañas X/Y para ejes."), lblS, 0, 16, y, 610, 46, g.fontUI))

	// ===== Pestañas 1 & 2: Eje X y Eje Y =====
	crearControlesEje := func(ax *mapAxisControls, def mapAxisConfig, isY bool, idSrc, idGen, idFmt, idOrd, idMir, idHex uintptr) {
		ax.isY = isY
		ax.mode = def.Mode
		ax.mirror = def.Mirror
		ax.selFmtIdx = fmtIndexForValueFormat(def.Format)
		if def.BigEndian {
			ax.selOrdIdx = 1
		}
		ay := int32(58)
		ax.lblNameUnit = mk("STATIC", tr("mp_ax_name_unit", "Nombre / Unidad:"), lblS, 0, 16, ay+4, 156, 20, g.fontUI)
		ax.edtName = mk("EDIT", def.Name, edtS, 0, 178, ay, 250, 26, g.fontUI)
		ax.edtUnit = mk("EDIT", def.Unit, edtS, 0, 438, ay, 146, 26, g.fontUI)
		ay += 38

		ax.lblSource = mk("STATIC", tr("mp_ax_source", "Origen del eje:"), lblS, 0, 16, ay+4, 156, 20, g.fontUI)
		ax.btnSource = mk("BUTTON", axisSourceLabel(def.Mode), btnS, idSrc, 178, ay, 250, 26, g.fontUI)
		mirLbl := tr("mp_mirror_off", "Espejo: OFF")
		if def.Mirror {
			mirLbl = tr("mp_mirror_on", "Espejo: ON")
		}
		ax.btnMirror = mk("BUTTON", mirLbl, btnS, idMir, 438, ay, 146, 26, g.fontUI)
		ay += 40

		// Sub-panel Automático
		ax.lblAutoInfo = mk("STATIC", tr("mp_ax_auto_info", "Usa encabezados automáticos o detectados.\r\nElige 'Manual' para definir tu escala y valores por celda, 'Desde .bin' para enlazar una dirección hex, o haz doble clic en C00.. / R00.. en la Tabla 2D."), lblS, 0, 16, ay+4, 568, 86, g.fontUI)

		// Sub-panel Manual (escala + celdas)
		defStart, defEnd := "0", "100"
		if len(def.Values) >= 2 {
			defStart = formatAxisVal(def.Values[0])
			defEnd = formatAxisVal(def.Values[len(def.Values)-1])
		} else if len(def.Values) == 1 {
			defStart = formatAxisVal(def.Values[0])
			defEnd = defStart
		}
		ax.lblScale = mk("STATIC", tr("mp_ax_scale", "Escala (Inicio → Fin):"), lblS, 0, 16, ay+4, 156, 20, g.fontUI)
		ax.edtStart = mk("EDIT", defStart, edtS, 0, 178, ay, 120, 26, g.fontMono)
		ax.lblArrow = mk("STATIC", "→", lblS, 0, 304, ay+4, 20, 20, g.fontUI)
		ax.edtEnd = mk("EDIT", defEnd, edtS, 0, 328, ay, 120, 26, g.fontMono)
		ax.btnGen = mk("BUTTON", tr("mp_ax_gen", "Generar"), btnS, idGen, 458, ay, 126, 26, g.fontUI)

		ax.lblCells = mk("STATIC", tr("mp_ax_cells", "Valores por celda (separados por coma o espacio):"), lblS, 0, 16, ay+36, 568, 20, g.fontUI)
		ax.edtValues = mk("EDIT", formatearListaValoresEje(def.Values), edtMultiS, 0, 16, ay+60, 568, 120, g.fontMono)
		aplicarScrollbarOscuraWin32(ax.edtValues)
		ax.lblManualHint = mk("STATIC", tr("mp_ax_manual_hint", "Consejo: edita cada celda o usa Inicio → Fin + Generar. Doble clic en C00.. / F00.. en la Tabla 2D."), lblS, 0, 16, ay+188, 568, 48, g.fontUI)

		// Sub-panel Desde .bin
		ax.lblAddr = mk("STATIC", tr("mp_addr", "Dirección (hex):"), lblS, 0, 16, ay+4, 156, 20, g.fontUI)
		ax.edtAddr = mk("EDIT", fmt.Sprintf("0x%06X", def.Addr), edtS, 0, 178, ay, 210, 26, g.fontMono)
		ax.btnHexCur = mk("BUTTON", tr("mp_from_hex", "Desde cursor Hex"), btnS, idHex, 398, ay, 186, 26, g.fontUI)

		ax.lblFmt = mk("STATIC", tr("mp_fmt", "Formato / Orden:"), lblS, 0, 16, ay+42, 156, 20, g.fontUI)
		axOrdLbl := "LoHi (LE)"
		if ax.selOrdIdx == 1 {
			axOrdLbl = "HiLo (BE)"
		}
		ax.btnFmt = mk("BUTTON", mapPropFormatList[ax.selFmtIdx].Nombre(), btnS, idFmt, 178, ay+38, 196, 26, g.fontUI)
		ax.btnOrd = mk("BUTTON", axOrdLbl, btnS, idOrd, 384, ay+38, 200, 26, g.fontUI)

		ax.lblFac = mk("STATIC", tr("mp_fac", "Factor / Offset:"), lblS, 0, 16, ay+80, 156, 20, g.fontUI)
		ax.edtFactor = mk("EDIT", fmt.Sprintf("%g", def.Factor), edtS, 0, 178, ay+76, 196, 26, g.fontMono)
		ax.edtOffset = mk("EDIT", fmt.Sprintf("%g", def.Offset), edtS, 0, 384, ay+76, 200, 26, g.fontMono)

		ax.lblBinHint = mk("STATIC", tr("mp_ax_bin_hint", "Lee el eje en vivo desde el binario con su propio formato, orden y factor/offset. Soporta edición directa en C00.. / R00.. y Deshacer (Ctrl+Z)."), lblS, 0, 16, ay+118, 568, 52, g.fontUI)
	}
	crearControlesEje(&st.axX, defAxX, false, idMpAxXSrc, idMpAxXGen, idMpAxXFmt, idMpAxXOrd, idMpAxXMirror, idMpAxXHexCur)
	crearControlesEje(&st.axY, defAxY, true, idMpAxYSrc, idMpAxYGen, idMpAxYFmt, idMpAxYOrd, idMpAxYMirror, idMpAxYHexCur)

	// Botones inferiores siempre visibles
	st.btnOk = mk("BUTTON", tr("mp_save", "Guardar Mapa"), btnS, idMpOk, 342, 424, 146, 32, g.fontUI)
	st.btnCancel = mk("BUTTON", tr("mp_cancel", "Cancelar"), btnS, idMpCancel, 498, 424, 128, 32, g.fontUI)

	st.relayout()
	st.actualizarVisibilidadTabs()
	switch initialTab {
	case 1:
		fnSetFocus.Call(uintptr(st.axX.edtName))
	case 2:
		fnSetFocus.Call(uintptr(st.axY.edtName))
	default:
		fnSetFocus.Call(uintptr(st.edtNombre))
	}
}

func (st *mapPropsDialogState) relayout() {
	if st == nil || st.hwnd == 0 {
		return
	}
	var rc gRect
	fnGetClientRect.Call(uintptr(st.hwnd), uintptr(unsafe.Pointer(&rc)))
	cw := rc.Right - rc.Left
	ch := rc.Bottom - rc.Top
	if cw < 380 || ch < 320 {
		return
	}
	pad := uiPx32(16)
	gap := uiPx32(8)
	tabH := uiPx32(30)
	lblH := uiPx32(22)
	edtH := uiPx32(26)
	btnH := uiPx32(32)
	rowStep := uiPx32(34)
	okW := uiPx32(146)
	cancelW := uiPx32(128)
	innerW := cw - 2*pad

	// Pestañas superiores (3 columnas iguales)
	tabW := (innerW - 2*gap) / 3
	fnMoveWindow.Call(uintptr(st.btnTabZ), uintptr(pad), uintptr(uiPx32(12)), uintptr(tabW), uintptr(tabH), 1)
	fnMoveWindow.Call(uintptr(st.btnTabX), uintptr(pad+tabW+gap), uintptr(uiPx32(12)), uintptr(tabW), uintptr(tabH), 1)
	fnMoveWindow.Call(uintptr(st.btnTabY), uintptr(pad+2*(tabW+gap)), uintptr(uiPx32(12)), uintptr(innerW-2*(tabW+gap)), uintptr(tabH), 1)

	// Pie de ventana (Guardar / Cancelar)
	btnY := ch - btnH - uiPx32(14)
	fnMoveWindow.Call(uintptr(st.btnCancel), uintptr(cw-pad-cancelW), uintptr(btnY), uintptr(cancelW), uintptr(btnH), 1)
	fnMoveWindow.Call(uintptr(st.btnOk), uintptr(cw-pad-cancelW-uiPx32(10)-okW), uintptr(btnY), uintptr(okW), uintptr(btnH), 1)

	// Pestaña 0: Mapa (Z) — escalado a Text Zoom / DPI sin recortes verticales ni horizontales
	zLblW := uiPx32(198)
	if zLblW > innerW*34/100 {
		zLblW = innerW * 34 / 100
	}
	zFieldX := pad + zLblW + uiPx32(8)
	zFieldW := cw - pad - zFieldX
	if zFieldW < uiPx32(200) {
		zFieldW = uiPx32(200)
	}
	y := uiPx32(12) + tabH + uiPx32(16)
	availZ := btnY - uiPx32(16) - y
	if rowStep*8+uiPx32(46) > availZ && availZ > uiPx32(220) {
		rowStep = (availZ - uiPx32(46)) / 8
	}
	if rowStep < edtH+2 {
		edtH = rowStep - 2
		if edtH < uiPx32(20) {
			edtH = uiPx32(20)
		}
	}
	if lblH > edtH {
		lblH = edtH
	}
	lblOffY := (edtH - lblH) / 2
	if lblOffY < 0 {
		lblOffY = 0
	}

	moveZLbl := func(h syscall.Handle, ry int32) {
		if h != 0 {
			fnMoveWindow.Call(uintptr(h), uintptr(pad), uintptr(ry+lblOffY), uintptr(zLblW), uintptr(lblH), 1)
		}
	}
	moveZLbl(st.lblNombre, y)
	fnMoveWindow.Call(uintptr(st.edtNombre), uintptr(zFieldX), uintptr(y), uintptr(zFieldW), uintptr(edtH), 1)
	y += rowStep

	moveZLbl(st.lblDesc, y)
	fnMoveWindow.Call(uintptr(st.edtDesc), uintptr(zFieldX), uintptr(y), uintptr(zFieldW), uintptr(edtH), 1)
	y += rowStep

	moveZLbl(st.lblAddr, y)
	hexBtnW := uiPx32(186)
	if hexBtnW > zFieldW*46/100 {
		hexBtnW = zFieldW * 46 / 100
	}
	fnMoveWindow.Call(uintptr(st.edtAddr), uintptr(zFieldX), uintptr(y), uintptr(zFieldW-hexBtnW-gap), uintptr(edtH), 1)
	fnMoveWindow.Call(uintptr(st.btnHexCur), uintptr(cw-pad-hexBtnW), uintptr(y), uintptr(hexBtnW), uintptr(edtH), 1)
	y += rowStep

	moveZLbl(st.lblDims, y)
	dimW := uiPx32(66)
	xLblW := uiPx32(18)
	fnMoveWindow.Call(uintptr(st.edtFilas), uintptr(zFieldX), uintptr(y), uintptr(dimW), uintptr(edtH), 1)
	if st.lblDimsX != 0 {
		fnMoveWindow.Call(uintptr(st.lblDimsX), uintptr(zFieldX+dimW+uiPx32(4)), uintptr(y+lblOffY), uintptr(xLblW), uintptr(lblH), 1)
	}
	fnMoveWindow.Call(uintptr(st.edtCols), uintptr(zFieldX+dimW+xLblW+uiPx32(8)), uintptr(y), uintptr(dimW), uintptr(edtH), 1)
	transX := zFieldX + 2*dimW + xLblW + uiPx32(16)
	transW := cw - pad - transX
	if transW < uiPx32(110) {
		transW = uiPx32(110)
	}
	fnMoveWindow.Call(uintptr(st.btnTrans), uintptr(transX), uintptr(y), uintptr(transW), uintptr(edtH), 1)
	y += rowStep

	moveZLbl(st.lblFmt, y)
	halfZ := (zFieldW - gap) / 2
	fnMoveWindow.Call(uintptr(st.btnFmt), uintptr(zFieldX), uintptr(y), uintptr(halfZ), uintptr(edtH), 1)
	fnMoveWindow.Call(uintptr(st.btnOrd), uintptr(zFieldX+halfZ+gap), uintptr(y), uintptr(zFieldW-halfZ-gap), uintptr(edtH), 1)
	y += rowStep

	moveZLbl(st.lblFac, y)
	recipW := uiPx32(150)
	if recipW > zFieldW*38/100 {
		recipW = zFieldW * 38 / 100
	}
	precW := uiPx32(44)
	facW := (zFieldW - recipW - precW - uiPx32(18)) / 2
	if facW < uiPx32(54) {
		facW = uiPx32(54)
	}
	fnMoveWindow.Call(uintptr(st.edtFactor), uintptr(zFieldX), uintptr(y), uintptr(facW), uintptr(edtH), 1)
	fnMoveWindow.Call(uintptr(st.edtOffset), uintptr(zFieldX+facW+uiPx32(6)), uintptr(y), uintptr(facW), uintptr(edtH), 1)
	fnMoveWindow.Call(uintptr(st.edtPrec), uintptr(zFieldX+2*facW+uiPx32(12)), uintptr(y), uintptr(precW), uintptr(edtH), 1)
	fnMoveWindow.Call(uintptr(st.btnRecip), uintptr(cw-pad-recipW), uintptr(y), uintptr(recipW), uintptr(edtH), 1)
	y += rowStep

	moveZLbl(st.lblUnit, y)
	skipW := uiPx32(94)
	if skipW > zFieldW*26/100 {
		skipW = zFieldW * 26 / 100
	}
	unitW := zFieldW - 2*skipW - 2*gap
	if unitW < uiPx32(72) {
		unitW = uiPx32(72)
	}
	fnMoveWindow.Call(uintptr(st.edtUnidad), uintptr(zFieldX), uintptr(y), uintptr(unitW), uintptr(edtH), 1)
	fnMoveWindow.Call(uintptr(st.edtSkipBytes), uintptr(zFieldX+unitW+gap), uintptr(y), uintptr(skipW), uintptr(edtH), 1)
	fnMoveWindow.Call(uintptr(st.edtRowSkip), uintptr(cw-pad-skipW), uintptr(y), uintptr(skipW), uintptr(edtH), 1)
	y += rowStep

	moveZLbl(st.lblPresets, y)
	nPre := int32(len(st.btnPresets))
	preGap := uiPx32(4)
	preW := (zFieldW - (nPre-1)*preGap) / nPre
	for pi := int32(0); pi < nPre; pi++ {
		px := zFieldX + pi*(preW+preGap)
		bw := preW
		if pi == nPre-1 {
			bw = (cw - pad) - px
		}
		fnMoveWindow.Call(uintptr(st.btnPresets[pi]), uintptr(px), uintptr(y), uintptr(bw), uintptr(edtH), 1)
	}
	y += rowStep + uiPx32(4)

	zHintH := (btnY - uiPx32(12)) - y
	if zHintH < uiPx32(36) {
		zHintH = uiPx32(36)
	}
	fnMoveWindow.Call(uintptr(st.lblZHint), uintptr(pad), uintptr(y), uintptr(innerW), uintptr(zHintH), 1)

	// Pestañas 1 y 2: Eje X y Eje Y
	layoutAxis := func(ax *mapAxisControls) {
		axLblW := uiPx32(156)
		if axLblW > innerW*30/100 {
			axLblW = innerW * 30 / 100
		}
		axFieldX := pad + axLblW + uiPx32(8)
		axFieldW := cw - pad - axFieldX
		if axFieldW < uiPx32(200) {
			axFieldW = uiPx32(200)
		}
		sideW := uiPx32(146)
		if sideW > axFieldW*38/100 {
			sideW = axFieldW * 38 / 100
		}
		mainW := axFieldW - sideW - gap
		if mainW < uiPx32(110) {
			mainW = uiPx32(110)
		}
		ay := uiPx32(12) + tabH + uiPx32(16)
		axStep := rowStep + uiPx32(4)
		fnMoveWindow.Call(uintptr(ax.lblNameUnit), uintptr(pad), uintptr(ay+lblOffY), uintptr(axLblW), uintptr(lblH), 1)
		fnMoveWindow.Call(uintptr(ax.edtName), uintptr(axFieldX), uintptr(ay), uintptr(mainW), uintptr(edtH), 1)
		fnMoveWindow.Call(uintptr(ax.edtUnit), uintptr(cw-pad-sideW), uintptr(ay), uintptr(sideW), uintptr(edtH), 1)
		ay += axStep

		fnMoveWindow.Call(uintptr(ax.lblSource), uintptr(pad), uintptr(ay+lblOffY), uintptr(axLblW), uintptr(lblH), 1)
		fnMoveWindow.Call(uintptr(ax.btnSource), uintptr(axFieldX), uintptr(ay), uintptr(mainW), uintptr(edtH), 1)
		fnMoveWindow.Call(uintptr(ax.btnMirror), uintptr(cw-pad-sideW), uintptr(ay), uintptr(sideW), uintptr(edtH), 1)
		ay += axStep

		fnMoveWindow.Call(uintptr(ax.lblAutoInfo), uintptr(pad), uintptr(ay+lblOffY), uintptr(innerW), uintptr(uiPx32(92)), 1)

		genW := uiPx32(126)
		arrowW := uiPx32(20)
		rngW := (axFieldW - genW - arrowW - uiPx32(22)) / 2
		if rngW < uiPx32(60) {
			rngW = uiPx32(60)
		}
		fnMoveWindow.Call(uintptr(ax.lblScale), uintptr(pad), uintptr(ay+lblOffY), uintptr(axLblW), uintptr(lblH), 1)
		fnMoveWindow.Call(uintptr(ax.edtStart), uintptr(axFieldX), uintptr(ay), uintptr(rngW), uintptr(edtH), 1)
		fnMoveWindow.Call(uintptr(ax.lblArrow), uintptr(axFieldX+rngW+uiPx32(6)), uintptr(ay+lblOffY), uintptr(arrowW), uintptr(lblH), 1)
		fnMoveWindow.Call(uintptr(ax.edtEnd), uintptr(axFieldX+rngW+arrowW+uiPx32(10)), uintptr(ay), uintptr(rngW), uintptr(edtH), 1)
		fnMoveWindow.Call(uintptr(ax.btnGen), uintptr(cw-pad-genW), uintptr(ay), uintptr(genW), uintptr(edtH), 1)

		fnMoveWindow.Call(uintptr(ax.lblCells), uintptr(pad), uintptr(ay+axStep), uintptr(innerW), uintptr(lblH), 1)
		hintH := uiPx32(42)
		hintY := (btnY - uiPx32(14)) - hintH
		valsTop := ay + axStep + lblH + uiPx32(4)
		valsH := (hintY - uiPx32(6)) - valsTop
		if valsH < uiPx32(72) {
			valsH = uiPx32(72)
		}
		fnMoveWindow.Call(uintptr(ax.edtValues), uintptr(pad), uintptr(valsTop), uintptr(innerW), uintptr(valsH), 1)
		fnMoveWindow.Call(uintptr(ax.lblManualHint), uintptr(pad), uintptr(hintY), uintptr(innerW), uintptr(hintH), 1)

		axHexW := uiPx32(186)
		if axHexW > axFieldW*46/100 {
			axHexW = axFieldW * 46 / 100
		}
		fnMoveWindow.Call(uintptr(ax.lblAddr), uintptr(pad), uintptr(ay+lblOffY), uintptr(axLblW), uintptr(lblH), 1)
		fnMoveWindow.Call(uintptr(ax.edtAddr), uintptr(axFieldX), uintptr(ay), uintptr(axFieldW-axHexW-gap), uintptr(edtH), 1)
		fnMoveWindow.Call(uintptr(ax.btnHexCur), uintptr(cw-pad-axHexW), uintptr(ay), uintptr(axHexW), uintptr(edtH), 1)

		halfA := (axFieldW - gap) / 2
		fnMoveWindow.Call(uintptr(ax.lblFmt), uintptr(pad), uintptr(ay+axStep+lblOffY), uintptr(axLblW), uintptr(lblH), 1)
		fnMoveWindow.Call(uintptr(ax.btnFmt), uintptr(axFieldX), uintptr(ay+axStep), uintptr(halfA), uintptr(edtH), 1)
		fnMoveWindow.Call(uintptr(ax.btnOrd), uintptr(axFieldX+halfA+gap), uintptr(ay+axStep), uintptr(axFieldW-halfA-gap), uintptr(edtH), 1)
		fnMoveWindow.Call(uintptr(ax.lblFac), uintptr(pad), uintptr(ay+2*axStep+lblOffY), uintptr(axLblW), uintptr(lblH), 1)
		fnMoveWindow.Call(uintptr(ax.edtFactor), uintptr(axFieldX), uintptr(ay+2*axStep), uintptr(halfA), uintptr(edtH), 1)
		fnMoveWindow.Call(uintptr(ax.edtOffset), uintptr(axFieldX+halfA+gap), uintptr(ay+2*axStep), uintptr(axFieldW-halfA-gap), uintptr(edtH), 1)
		fnMoveWindow.Call(uintptr(ax.lblBinHint), uintptr(pad), uintptr(ay+3*axStep), uintptr(innerW), uintptr(uiPx32(68)), 1)
	}
	layoutAxis(&st.axX)
	layoutAxis(&st.axY)
	fnInvalidateRect.Call(uintptr(st.hwnd), 0, 1)
}

func showCtrl(h syscall.Handle, visible bool) {
	if h == 0 {
		return
	}
	if visible {
		fnShowWindow.Call(uintptr(h), gSWShow)
	} else {
		fnShowWindow.Call(uintptr(h), gSWHide)
	}
}

func (st *mapPropsDialogState) actualizarVisibilidadTabs() {
	if st == nil {
		return
	}
	showZ := st.activeTab == 0
	for _, h := range st.zCtrls {
		showCtrl(h, showZ)
	}
	applyAxisVis := func(ax *mapAxisControls, active bool) {
		showCtrl(ax.lblNameUnit, active)
		showCtrl(ax.edtName, active)
		showCtrl(ax.edtUnit, active)
		showCtrl(ax.lblSource, active)
		showCtrl(ax.btnSource, active)
		showCtrl(ax.btnMirror, active)

		isAuto := active && ax.mode == axisSrcAuto
		isMan := active && ax.mode == axisSrcManual
		isBin := active && ax.mode == axisSrcBin

		showCtrl(ax.lblAutoInfo, isAuto)

		showCtrl(ax.lblScale, isMan)
		showCtrl(ax.edtStart, isMan)
		showCtrl(ax.lblArrow, isMan)
		showCtrl(ax.edtEnd, isMan)
		showCtrl(ax.btnGen, isMan)
		showCtrl(ax.lblCells, isMan)
		showCtrl(ax.edtValues, isMan)
		showCtrl(ax.lblManualHint, isMan)

		showCtrl(ax.lblAddr, isBin)
		showCtrl(ax.edtAddr, isBin)
		showCtrl(ax.btnHexCur, isBin)
		showCtrl(ax.lblFmt, isBin)
		showCtrl(ax.btnFmt, isBin)
		showCtrl(ax.btnOrd, isBin)
		showCtrl(ax.lblFac, isBin)
		showCtrl(ax.edtFactor, isBin)
		showCtrl(ax.edtOffset, isBin)
		showCtrl(ax.lblBinHint, isBin)
	}
	applyAxisVis(&st.axX, st.activeTab == 1)
	applyAxisVis(&st.axY, st.activeTab == 2)

	fnInvalidateRect.Call(uintptr(st.btnTabZ), 0, 1)
	fnInvalidateRect.Call(uintptr(st.btnTabX), 0, 1)
	fnInvalidateRect.Call(uintptr(st.btnTabY), 0, 1)
	fnInvalidateRect.Call(uintptr(st.hwnd), 0, 1)
}

func (st *mapPropsDialogState) generarEscalaEnControl(ax *mapAxisControls) {
	if st == nil || ax == nil {
		return
	}
	count := 8
	if ax.isY {
		if f, err := strconv.Atoi(strings.TrimSpace(getCtrlText(st.edtFilas))); err == nil && f >= 1 {
			count = f
		}
	} else {
		if c, err := strconv.Atoi(strings.TrimSpace(getCtrlText(st.edtCols))); err == nil && c >= 1 {
			count = c
		}
	}
	if count > 64 {
		count = 64
	}
	inicio, errS := parsearFloatFlexible(getCtrlText(ax.edtStart))
	fin, errE := parsearFloatFlexible(getCtrlText(ax.edtEnd))
	if errS != nil || errE != nil {
		st.parent.actualizarTituloYEstado(tr("mp_err_scale", "Revisa Inicio y Fin de la escala (valores numéricos)."))
		return
	}
	vals := generarEscalaLineal(inicio, fin, count)
	setCtrlText(ax.edtValues, formatearListaValoresEje(vals))
}

func (st *mapPropsDialogState) leerConfigEje(ax *mapAxisControls, count int) (*mapAxisConfig, error) {
	cfg := &mapAxisConfig{
		Mode:      ax.mode,
		Name:      strings.TrimSpace(getCtrlText(ax.edtName)),
		Unit:      strings.TrimSpace(getCtrlText(ax.edtUnit)),
		Mirror:    ax.mirror,
		Format:    binols.FormatUWord,
		BigEndian: ax.selOrdIdx == 1,
		Factor:    1.0,
		Offset:    0.0,
	}
	if ax.selFmtIdx >= 0 && ax.selFmtIdx < len(mapPropFormatList) {
		cfg.Format = mapPropFormatList[ax.selFmtIdx]
	}
	tag := "X"
	if ax.isY {
		tag = "Y"
	}
	switch ax.mode {
	case axisSrcManual:
		txt := strings.TrimSpace(getCtrlText(ax.edtValues))
		if txt == "" {
			// Si el usuario dejó vacía la lista pero rellenó Inicio/Fin, generar automáticamente
			inicio, errS := parsearFloatFlexible(getCtrlText(ax.edtStart))
			fin, errE := parsearFloatFlexible(getCtrlText(ax.edtEnd))
			if errS != nil || errE != nil {
				return nil, fmt.Errorf(tr("mp_err_axis_vals", "Revisa los valores manuales del eje %s (números separados por coma o espacio)."), tag)
			}
			cfg.Values = generarEscalaLineal(inicio, fin, count)
		} else {
			vals, err := parsearListaValoresEje(txt)
			if err != nil {
				return nil, fmt.Errorf(tr("mp_err_axis_vals", "Revisa los valores manuales del eje %s (números separados por coma o espacio)."), tag)
			}
			cfg.Values = normalizarValoresEje(vals, count)
		}
	case axisSrcBin:
		addrStr := strings.TrimSpace(getCtrlText(ax.edtAddr))
		addrStr = strings.TrimPrefix(strings.TrimPrefix(addrStr, "0x"), "0X")
		a, errA := strconv.ParseUint(addrStr, 16, 64)
		fac, errF := parsearFloatFlexible(getCtrlText(ax.edtFactor))
		off, errO := parsearFloatFlexible(getCtrlText(ax.edtOffset))
		if errA != nil || errF != nil || errO != nil || fac == 0 {
			return nil, fmt.Errorf(tr("mp_err_axis_bin", "Revisa Dirección (hex), Factor y Offset del eje %s."), tag)
		}
		cfg.Addr = a
		cfg.Factor = fac
		cfg.Offset = off
	}
	return cfg, nil
}

func esNombreMapaGenerico(name string) bool {
	s := strings.ToLower(strings.TrimSpace(name))
	if s == "" {
		return true
	}
	for _, pref := range []string{"map_0x", "mapa_", "statistical ", "bosch ii ", "bosch interleaved ", "a9 map", "a9 curve", "generic", "unknown"} {
		if strings.HasPrefix(s, pref) {
			return true
		}
	}
	return false
}

func sanitizarNombreMapaNN(t string) string {
	r := strings.NewReplacer(" / ", "_", "/", "_", " ", "_", "-", "_")
	out := strings.Trim(r.Replace(strings.TrimSpace(t)), "_")
	for strings.Contains(out, "__") {
		out = strings.ReplaceAll(out, "__", "_")
	}
	return out
}

var (
	fnMapPropsSetActiveWindow     = u32.NewProc("SetActiveWindow")
	fnMapPropsSetForegroundWindow = u32.NewProc("SetForegroundWindow")
)

func cerrarDialogoPropiedadesMapa(hwnd syscall.Handle, parent *guiAppState) {
	if parent != nil && parent.hwnd != 0 {
		fnEnableWindow.Call(uintptr(parent.hwnd), 1)
		fnMapPropsSetActiveWindow.Call(uintptr(parent.hwnd))
		fnMapPropsSetForegroundWindow.Call(uintptr(parent.hwnd))
	}
	if hwnd != 0 {
		fnDestroyWindow.Call(uintptr(hwnd))
	}
	if parent != nil && parent.hwnd != 0 {
		fnMapPropsSetForegroundWindow.Call(uintptr(parent.hwnd))
		fnSetFocus.Call(uintptr(parent.hwnd))
	}
}

func guiMapPropsWndProc(hwnd syscall.Handle, msg uint32, wParam, lParam uintptr) uintptr {
	switch msg {
	case gWMGetMinMaxInfo:
		if lParam != 0 {
			mmi := (*aiMinMaxInfo)(ptrFromLParam(lParam))
			minW, minH := uiClampClientToScreen(uiPx32(600), uiPx32(476))
			mmi.MinTrackSize.X = minW
			mmi.MinTrackSize.Y = minH
			return 0
		}
	case gWMSize:
		if activeMapPropsDlg != nil && activeMapPropsDlg.hwnd == hwnd {
			activeMapPropsDlg.relayout()
			return 0
		}
	case gWMPaint:
		var ps gPaintStruct
		hdc, _, _ := fnBeginPaint.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&ps)))
		if hdc != 0 {
			var rc gRect
			fnGetClientRect.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&rc)))
			th := currentTheme()
			fillSolidRect(syscall.Handle(hdc), 0, 0, rc.Right, rc.Bottom, th.Bg.r, th.Bg.g, th.Bg.b)
			// Separadores sutiles debajo de pestañas y encima de los botones Guardar/Cancelar
			padS := uiPx32(16)
			topSepY := uiPx32(12) + uiPx32(30) + uiPx32(6)
			fillSolidRect(syscall.Handle(hdc), padS, topSepY, rc.Right-padS, topSepY+1, th.Border.r, th.Border.g, th.Border.b)
			sepY := rc.Bottom - uiPx32(56)
			if sepY < uiPx32(280) {
				sepY = uiPx32(280)
			}
			fillSolidRect(syscall.Handle(hdc), padS, sepY, rc.Right-padS, sepY+1, th.Border.r, th.Border.g, th.Border.b)
			fnEndPaint.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&ps)))
			return 0
		}
	case gWMDrawItem:
		if activeMapPropsDlg != nil && activeMapPropsDlg.parent != nil && lParam != 0 {
			st := activeMapPropsDlg
			dis := (*drawItemStruct)(ptrFromLParam(lParam))
			switch dis.ctlID {
			case idMpBtnFmt, idMpBtnOrd, idMpAxXSrc, idMpAxXFmt, idMpAxXOrd, idMpAxYSrc, idMpAxYFmt, idMpAxYOrd:
				dibujarComboDialogoOscuro(dis, st.parent.fontUI)
			case idMpTabZ:
				dibujarBotonDialogoOscuro(dis, st.activeTab == 0, false, st.parent.fontUI)
			case idMpTabX:
				dibujarBotonDialogoOscuro(dis, st.activeTab == 1, false, st.parent.fontUI)
			case idMpTabY:
				dibujarBotonDialogoOscuro(dis, st.activeTab == 2, false, st.parent.fontUI)
			case idMpBtnTrans:
				dibujarBotonDialogoOscuro(dis, st.transposed, false, st.parent.fontUI)
			case idMpBtnRecip:
				dibujarBotonDialogoOscuro(dis, st.reciprocal, false, st.parent.fontUI)
			case idMpAxXMirror:
				dibujarBotonDialogoOscuro(dis, st.axX.mirror, false, st.parent.fontUI)
			case idMpAxYMirror:
				dibujarBotonDialogoOscuro(dis, st.axY.mirror, false, st.parent.fontUI)
			default:
				dibujarBotonDialogoOscuro(dis, dis.ctlID == idMpOk, false, st.parent.fontUI)
			}
			return 1
		}
	case gWMCtlColorStatic:
		if activeMapPropsDlg != nil && activeMapPropsDlg.parent != nil {
			th := currentTheme()
			fg := th.Text
			if activeMapPropsDlg.esLabelMuted(syscall.Handle(lParam)) {
				fg = th.Muted
			}
			fnSetTextColor.Call(wParam, gRGB(fg.r, fg.g, fg.b))
			fnSetBkColor.Call(wParam, gRGB(th.Bg.r, th.Bg.g, th.Bg.b))
			return uintptr(activeMapPropsDlg.parent.brushBg)
		}
	case gWMCtlColorEdit:
		if activeMapPropsDlg != nil && activeMapPropsDlg.parent != nil {
			th := currentTheme()
			edBg := darkenRGB(th.Bg, 0.12)
			fnSetTextColor.Call(wParam, gRGB(th.Text.r, th.Text.g, th.Text.b))
			fnSetBkColor.Call(wParam, gRGB(edBg.r, edBg.g, edBg.b))
			return uintptr(activeMapPropsDlg.parent.brushEditor)
		}
	case gWMCommand:
		if activeMapPropsDlg != nil && activeMapPropsDlg.hwnd == hwnd {
			st := activeMapPropsDlg
			id := uint32(wParam & 0xFFFF)

			// Selección en popups de Mapa (Z)
			if id >= idMpFmtItemBase && int(id-idMpFmtItemBase) < len(mapPropFormatList) {
				st.selFmtIdx = int(id - idMpFmtItemBase)
				setCtrlText(st.btnFmt, mapPropFormatList[st.selFmtIdx].Nombre())
				fnInvalidateRect.Call(uintptr(st.btnFmt), 0, 1)
				return 0
			}
			if id == idMpOrdItemBase || id == idMpOrdItemBase+1 {
				st.selOrdIdx = int(id - idMpOrdItemBase)
				lbl := "LoHi (LE)"
				if st.selOrdIdx == 1 {
					lbl = "HiLo (BE)"
				}
				setCtrlText(st.btnOrd, lbl)
				fnInvalidateRect.Call(uintptr(st.btnOrd), 0, 1)
				return 0
			}

			// Helper para popups de Eje X y Eje Y
			handleAxisPopupResult := func(ax *mapAxisControls, srcBase, fmtBase, ordBase uint32) bool {
				if id >= srcBase && id <= srcBase+2 {
					ax.mode = int(id - srcBase)
					setCtrlText(ax.btnSource, axisSourceLabel(ax.mode))
					fnInvalidateRect.Call(uintptr(ax.btnSource), 0, 1)
					st.actualizarVisibilidadTabs()
					return true
				}
				if id >= fmtBase && int(id-fmtBase) < len(mapPropFormatList) {
					ax.selFmtIdx = int(id - fmtBase)
					setCtrlText(ax.btnFmt, mapPropFormatList[ax.selFmtIdx].Nombre())
					fnInvalidateRect.Call(uintptr(ax.btnFmt), 0, 1)
					return true
				}
				if id == ordBase || id == ordBase+1 {
					ax.selOrdIdx = int(id - ordBase)
					lbl := "LoHi (LE)"
					if ax.selOrdIdx == 1 {
						lbl = "HiLo (BE)"
					}
					setCtrlText(ax.btnOrd, lbl)
					fnInvalidateRect.Call(uintptr(ax.btnOrd), 0, 1)
					return true
				}
				return false
			}
			if handleAxisPopupResult(&st.axX, idMpAxXSrcItemBase, idMpAxXFmtItemBase, idMpAxXOrdItemBase) {
				return 0
			}
			if handleAxisPopupResult(&st.axY, idMpAxYSrcItemBase, idMpAxYFmtItemBase, idMpAxYOrdItemBase) {
				return 0
			}

			mostrarMenuOrigen := func(ax *mapAxisControls, btnID uint32, baseID uintptr) {
				items := []darkMenuItem{
					{id: baseID + 0, label: axisSourceLabel(axisSrcAuto), checked: ax.mode == axisSrcAuto},
					{id: baseID + 1, label: axisSourceLabel(axisSrcManual), checked: ax.mode == axisSrcManual},
					{id: baseID + 2, label: axisSourceLabel(axisSrcBin), checked: ax.mode == axisSrcBin},
				}
				st.parent.mostrarPopupOscuroDialogo(hwnd, ax.btnSource, btnID, items)
			}
			mostrarMenuFmt := func(btn syscall.Handle, selIdx int, btnID uint32, baseID uintptr) {
				items := make([]darkMenuItem, len(mapPropFormatList))
				for i, f := range mapPropFormatList {
					items[i] = darkMenuItem{id: baseID + uintptr(i), label: f.Nombre(), checked: i == selIdx}
				}
				st.parent.mostrarPopupOscuroDialogo(hwnd, btn, btnID, items)
			}
			mostrarMenuOrd := func(btn syscall.Handle, selIdx int, btnID uint32, baseID uintptr) {
				items := []darkMenuItem{
					{id: baseID, label: "LoHi (LE)", checked: selIdx == 0},
					{id: baseID + 1, label: "HiLo (BE)", checked: selIdx == 1},
				}
				st.parent.mostrarPopupOscuroDialogo(hwnd, btn, btnID, items)
			}

			if id >= idMpPresetBase && int(id-idMpPresetBase) < len(mapPhysicalPresets) {
				pr := mapPhysicalPresets[int(id-idMpPresetBase)]
				setCtrlText(st.edtFactor, fmt.Sprintf("%g", pr.Factor))
				setCtrlText(st.edtOffset, fmt.Sprintf("%g", pr.Offset))
				setCtrlText(st.edtUnidad, pr.Unit)
				st.reciprocal = false
				setCtrlText(st.btnRecip, tr("mp_recip_off", "Recíproco: OFF"))
				fnInvalidateRect.Call(uintptr(st.btnRecip), 0, 1)
				return 0
			}

			cursorHexActual := func() uint64 {
				g := st.parent
				if g.hexSelValid {
					return g.hexSelStart
				}
				if g.bin2DInspectValid {
					return g.bin2DInspectAddr
				}
				if g.bin2DSelValid {
					return g.bin2DSelStart
				}
				return g.hexOriginAddr() + g.hexScrollOff
			}

			switch id {
			case idMpTabZ:
				st.activeTab = 0
				st.actualizarVisibilidadTabs()
				return 0
			case idMpTabX:
				st.activeTab = 1
				st.actualizarVisibilidadTabs()
				return 0
			case idMpTabY:
				st.activeTab = 2
				st.actualizarVisibilidadTabs()
				return 0
			case idMpBtnFmt:
				mostrarMenuFmt(st.btnFmt, st.selFmtIdx, idMpBtnFmt, idMpFmtItemBase)
				return 0
			case idMpBtnOrd:
				mostrarMenuOrd(st.btnOrd, st.selOrdIdx, idMpBtnOrd, idMpOrdItemBase)
				return 0
			case idMpBtnHexCur:
				setCtrlText(st.edtAddr, fmt.Sprintf("0x%06X", cursorHexActual()))
				return 0
			case idMpBtnRecip:
				st.reciprocal = !st.reciprocal
				if st.reciprocal {
					setCtrlText(st.btnRecip, tr("mp_recip_on", "Recíproco: ON (F/X)"))
				} else {
					setCtrlText(st.btnRecip, tr("mp_recip_off", "Recíproco: OFF"))
				}
				fnInvalidateRect.Call(uintptr(st.btnRecip), 0, 1)
				return 0
			case idMpBtnTrans:
				st.transposed = !st.transposed
				if st.transposed {
					setCtrlText(st.btnTrans, tr("mp_orient_trans", "Orientación: Transp. (T)"))
				} else {
					setCtrlText(st.btnTrans, tr("mp_orient_normal", "Orientación: Normal"))
				}
				fnInvalidateRect.Call(uintptr(st.btnTrans), 0, 1)
				return 0
			case idMpAxXSrc:
				mostrarMenuOrigen(&st.axX, idMpAxXSrc, idMpAxXSrcItemBase)
				return 0
			case idMpAxXFmt:
				mostrarMenuFmt(st.axX.btnFmt, st.axX.selFmtIdx, idMpAxXFmt, idMpAxXFmtItemBase)
				return 0
			case idMpAxXOrd:
				mostrarMenuOrd(st.axX.btnOrd, st.axX.selOrdIdx, idMpAxXOrd, idMpAxXOrdItemBase)
				return 0
			case idMpAxXGen:
				st.generarEscalaEnControl(&st.axX)
				return 0
			case idMpAxXMirror:
				st.axX.mirror = !st.axX.mirror
				if st.axX.mirror {
					setCtrlText(st.axX.btnMirror, tr("mp_mirror_on", "Espejo: ON"))
				} else {
					setCtrlText(st.axX.btnMirror, tr("mp_mirror_off", "Espejo: OFF"))
				}
				fnInvalidateRect.Call(uintptr(st.axX.btnMirror), 0, 1)
				return 0
			case idMpAxXHexCur:
				setCtrlText(st.axX.edtAddr, fmt.Sprintf("0x%06X", cursorHexActual()))
				return 0
			case idMpAxYSrc:
				mostrarMenuOrigen(&st.axY, idMpAxYSrc, idMpAxYSrcItemBase)
				return 0
			case idMpAxYFmt:
				mostrarMenuFmt(st.axY.btnFmt, st.axY.selFmtIdx, idMpAxYFmt, idMpAxYFmtItemBase)
				return 0
			case idMpAxYOrd:
				mostrarMenuOrd(st.axY.btnOrd, st.axY.selOrdIdx, idMpAxYOrd, idMpAxYOrdItemBase)
				return 0
			case idMpAxYGen:
				st.generarEscalaEnControl(&st.axY)
				return 0
			case idMpAxYMirror:
				st.axY.mirror = !st.axY.mirror
				if st.axY.mirror {
					setCtrlText(st.axY.btnMirror, tr("mp_mirror_on", "Espejo: ON"))
				} else {
					setCtrlText(st.axY.btnMirror, tr("mp_mirror_off", "Espejo: OFF"))
				}
				fnInvalidateRect.Call(uintptr(st.axY.btnMirror), 0, 1)
				return 0
			case idMpAxYHexCur:
				setCtrlText(st.axY.edtAddr, fmt.Sprintf("0x%06X", cursorHexActual()))
				return 0
			case idMpCancel:
				cerrarDialogoPropiedadesMapa(hwnd, st.parent)
				return 0
			case idMpOk:
				nombre := getCtrlText(st.edtNombre)
				addrStr := strings.TrimSpace(getCtrlText(st.edtAddr))
				addrStr = strings.TrimPrefix(strings.TrimPrefix(addrStr, "0x"), "0X")
				addr, errA := strconv.ParseUint(addrStr, 16, 64)
				filas, errF := strconv.Atoi(strings.TrimSpace(getCtrlText(st.edtFilas)))
				cols, errC := strconv.Atoi(strings.TrimSpace(getCtrlText(st.edtCols)))
				skipB, errSk := strconv.Atoi(strings.TrimSpace(getCtrlText(st.edtSkipBytes)))
				if strings.TrimSpace(getCtrlText(st.edtSkipBytes)) == "" {
					skipB, errSk = 0, nil
				}
				rowSk, errRSk := strconv.Atoi(strings.TrimSpace(getCtrlText(st.edtRowSkip)))
				if strings.TrimSpace(getCtrlText(st.edtRowSkip)) == "" {
					rowSk, errRSk = 0, nil
				}
				factor, errFac := parsearFloatFlexible(getCtrlText(st.edtFactor))
				offset, errOff := parsearFloatFlexible(getCtrlText(st.edtOffset))
				if errA != nil || errF != nil || errC != nil || errSk != nil || errRSk != nil || skipB < 0 || rowSk < 0 || errFac != nil || errOff != nil {
					st.activeTab = 0
					st.actualizarVisibilidadTabs()
					st.parent.actualizarTituloYEstado(tr("mp_err_fields", "Revisa Dirección (hex), Filas, Cols, Factor y Offset."))
					return 0
				}
				if filas < 1 {
					filas = 1
				}
				if cols < 1 {
					cols = 1
				}
				if filas > 64 {
					filas = 64
				}
				if cols > 64 {
					cols = 64
				}

				cfgX, errX := st.leerConfigEje(&st.axX, cols)
				if errX != nil {
					st.activeTab = 1
					st.actualizarVisibilidadTabs()
					st.parent.actualizarTituloYEstado(errX.Error())
					return 0
				}
				cfgY, errY := st.leerConfigEje(&st.axY, filas)
				if errY != nil {
					st.activeTab = 2
					st.actualizarVisibilidadTabs()
					st.parent.actualizarTituloYEstado(errY.Error())
					return 0
				}

				fmtVal := binols.FormatUWord
				if st.selFmtIdx >= 0 && st.selFmtIdx < len(mapPropFormatList) {
					fmtVal = mapPropFormatList[st.selFmtIdx]
				}
				bigEnd := st.selOrdIdx == 1
				unidad := getCtrlText(st.edtUnidad)
				precVal := -1
				if pStr := strings.TrimSpace(getCtrlText(st.edtPrec)); pStr != "" {
					if pv, errP := strconv.Atoi(pStr); errP == nil && pv >= 0 && pv <= 6 {
						precVal = pv
					}
				}
				pro := &mapProOptions{
					Reciprocal:   st.reciprocal,
					SkipBytes:    skipB,
					RowSkipBytes: rowSk,
					Description:  getCtrlText(st.edtDesc),
					HasDesc:      true,
					Precision:    precVal,
				}
				if err := st.parent.guardarPropiedadesMapaPro(st.editIdx, nombre, addr, filas, cols, fmtVal, bigEnd, factor, offset, unidad, cfgX, cfgY, pro); err == nil {
					if st.parent.ecu != nil && st.parent.selCharIdx >= 0 && st.parent.selCharIdx < len(st.parent.ecu.Caracteristicas) {
						st.parent.ecu.Caracteristicas[st.parent.selCharIdx].Transposed = st.transposed
						st.parent.viewTranspose = st.transposed
						fnInvalidateRect.Call(uintptr(st.parent.canvas), 0, 0)
					}
					cerrarDialogoPropiedadesMapa(hwnd, st.parent)
				}
				return 0
			}
		}
	case gWMClose:
		var par *guiAppState
		if activeMapPropsDlg != nil && activeMapPropsDlg.hwnd == hwnd {
			par = activeMapPropsDlg.parent
		}
		cerrarDialogoPropiedadesMapa(hwnd, par)
		return 0
	case gWMDestroy:
		if activeMapPropsDlg != nil && activeMapPropsDlg.hwnd == hwnd {
			activeMapPropsDlg = nil
		}
		return 0
	}
	r, _, _ := fnDefWindowProcW.Call(uintptr(hwnd), uintptr(msg), wParam, lParam)
	return r
}
