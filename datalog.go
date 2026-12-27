// Universal pure-Go ECU Datalog Parser, Pixel Min/Max Decimator, 2-Log Comparator,
// Sidecar Auto-Discovery, and Live Cell Tracing Engine (2D/3D Map Overlay) for Binols 7.2.2.
//
// Supported formats:
//   - VehiCAL CSV
//   - Autotuner CSV
//   - Ross-Tech VCDS CSV (including Marker/TIME/STAMP blocks & European decimal commas)
//   - ME7Logger CSV (Bosch ME7/MED9 semicolon comments + nmot_w/rl_w/pvdkds_w/wkrma_*)
//   - Generic OBD-II / CAN / Dyno CSV / TSV
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package binols

import (
	"bytes"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// DatalogFormat identifica el formato detectado automáticamente en el archivo de telemetría.
type DatalogFormat string

const (
	DatalogFmtUnknown    DatalogFormat = "Unknown"
	DatalogFmtVehiCAL    DatalogFormat = "VehiCAL"
	DatalogFmtAutotuner  DatalogFormat = "Autotuner"
	DatalogFmtVCDS       DatalogFormat = "Ross-Tech VCDS"
	DatalogFmtME7Logger  DatalogFormat = "ME7Logger"
	DatalogFmtGenericCSV DatalogFormat = "Generic OBD/CAN CSV"
)

// DatalogChannel representa una serie temporal normalizada de un canal de telemetría.
type DatalogChannel struct {
	Index       int              `json:"index"`
	RawName     string           `json:"raw_name"`
	DisplayName string           `json:"display_name"`
	RawUnit     string           `json:"raw_unit,omitempty"`
	Unit        string           `json:"unit"`
	Canonical   CanonicalChannel `json:"canonical"`
	Values      []float64        `json:"-"`
	Min         float64          `json:"min"`
	Max         float64          `json:"max"`
	Mean        float64          `json:"mean"`
	Visible     bool             `json:"visible"`
}

// Datalog almacena un log completo parseado, normalizado e indexado por canal canónico.
type Datalog struct {
	SourcePath   string                   `json:"source_path,omitempty"`
	Name         string                   `json:"name"`
	Format       DatalogFormat            `json:"format"`
	SampleCount  int                      `json:"sample_count"`
	DurationSec  float64                  `json:"duration_sec"`
	SampleRateHz float64                  `json:"sample_rate_hz"`
	TimeSec      []float64                `json:"-"`
	Channels     []DatalogChannel         `json:"channels"`
	CanonicalIdx map[CanonicalChannel]int `json:"-"`
	KnockIdxs    []int                    `json:"-"`
	Pulls        []DatalogPull            `json:"pulls,omitempty"`
}

// DecimatedBucket guarda el mínimo y máximo exacto dentro de un píxel horizontal (evita perder picos).
type DecimatedBucket struct {
	PixelX int
	MinVal float64
	MaxVal float64
	AvgVal float64
	RowMin int
	RowMax int
}

// MapTracePoint describe el punto exacto trazado en un mapa 2D/3D para una muestra del datalog.
type MapTracePoint struct {
	RowIdx    int     // índice de muestra en el datalog
	TimeSec   float64 // tiempo (s)
	MapRow    int     // fila del mapa [0..rows-1]
	MapCol    int     // columna del mapa [0..cols-1]
	MapRowF   float64 // coordenada continua [0..rows-1] para vista 3D suave
	MapColF   float64 // coordenada continua [0..cols-1]
	XVal      float64 // valor físico del canal X
	YVal      float64 // valor físico del canal Y
	KnockDeg  float64 // retraso por picado acumulado en esta muestra (°KW, magnitud positiva)
	HasKnock  bool    // true si KnockDeg >= 1.5°
	BoostBar  float64
	RPM       float64
	AFR       float64
}

// MapTraceOverlay agrega el rastro completo y las estadísticas por celda para Live Cell Tracing 2D/3D.
type MapTraceOverlay struct {
	XChannel     CanonicalChannel
	YChannel     CanonicalChannel
	Rows         int
	Cols         int
	HitCount     [][]int     // visitas por celda [r][c]
	MaxKnock     [][]float64 // máximo picado registrado por celda [r][c] (°KW)
	MaxHits      int
	ActivePoint  MapTracePoint
	HasActive    bool
	Trail        []MapTracePoint // rastro reciente/de lanzada para dibujar trayectoria 2D/3D
	KnockCells   int             // cuántas celdas únicas presentaron picado >= 1.5°
	VisitedCells int             // cuántas celdas únicas fueron visitadas
}

// DatalogComparison resume la comparación directa de 2 datalogs (p. ej. Stock vs Stage 1).
type DatalogComparison struct {
	LogAName        string
	LogBName        string
	DeltaPeakBoost  float64 // B - A (bar)
	DeltaPeakTorque float64 // B - A (Nm)
	DeltaPeakHP     float64 // B - A (HP)
	DeltaMaxIAT     float64 // B - A (°C)
	DeltaKnockSum   float64 // B - A (°KW)
	DeltaWOTTime    float64 // B - A (s, negativo = más rápido)
	DeltaAFRAtPeak  float64 // B - A
}

// ParseDatalogFile carga y parsea un archivo de datalog desde disco.
func ParseDatalogFile(path string) (*Datalog, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	dl, err := ParseDatalog(b, filepath.Base(path))
	if err != nil {
		return nil, err
	}
	dl.SourcePath = path
	return dl, nil
}

// ParseDatalog detecta formato, delimitador, cabeceras y unidades y normaliza todos los canales en Go puro.
func ParseDatalog(data []byte, name string) (*Datalog, error) {
	if len(data) == 0 {
		return nil, fmt.Errorf("datalog vacío")
	}
	// Eliminar BOM UTF-8 si existe
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	rawLines := strings.Split(text, "\n")

	fmtDet := DetectDatalogFormat(rawLines)

	// Localizar línea de cabeceras, línea opcional de unidades y primera línea de datos
	headerIdx, unitIdx, dataStartIdx, delim := locateDatalogStructure(rawLines, fmtDet)
	if headerIdx < 0 || dataStartIdx < 0 || dataStartIdx >= len(rawLines) {
		return nil, fmt.Errorf("no se encontraron cabeceras ni filas numéricas válidas en el datalog")
	}

	rawHeaders := splitDelimLine(rawLines[headerIdx], delim)
	var rawUnits []string
	if unitIdx >= 0 && unitIdx < len(rawLines) {
		rawUnits = splitDelimLine(rawLines[unitIdx], delim)
	}

	numCols := len(rawHeaders)
	if numCols == 0 {
		return nil, fmt.Errorf("cabecera de datalog sin columnas")
	}

	// Preparar columnas crudas
	colVals := make([][]float64, numCols)
	estRows := len(rawLines) - dataStartIdx
	if estRows < 16 {
		estRows = 16
	}
	for c := 0; c < numCols; c++ {
		colVals[c] = make([]float64, 0, estRows)
	}

	commaDecimal := (delim == ';' || delim == '\t')
	validRows := 0
	for i := dataStartIdx; i < len(rawLines); i++ {
		ln := strings.TrimSpace(rawLines[i])
		if ln == "" || strings.HasPrefix(ln, "#") || strings.HasPrefix(ln, "//") {
			continue
		}
		if fmtDet == DatalogFmtME7Logger && strings.HasPrefix(ln, ";") {
			continue
		}
		parts := splitDelimLine(ln, delim)
		if len(parts) < 2 {
			continue
		}
		// Verificar que al menos 2 columnas parseen como número (ignora separadores repetidos o pies de archivo)
		rowNums := make([]float64, numCols)
		numOK := 0
		for c := 0; c < numCols; c++ {
			if c < len(parts) {
				if v, ok := parseLogFloat(parts[c], commaDecimal); ok {
					rowNums[c] = v
					numOK++
				} else {
					rowNums[c] = math.NaN()
				}
			} else {
				rowNums[c] = math.NaN()
			}
		}
		if numOK < 2 {
			continue
		}
		for c := 0; c < numCols; c++ {
			colVals[c] = append(colVals[c], rowNums[c])
		}
		validRows++
	}

	if validRows == 0 {
		return nil, fmt.Errorf("el datalog no contiene muestras numéricas válidas")
	}

	// Rellenar NaN con último valor válido (sample-and-hold) o 0 para estabilidad gráfica
	for c := 0; c < numCols; c++ {
		last := 0.0
		hasLast := false
		for r := 0; r < validRows; r++ {
			if !math.IsNaN(colVals[c][r]) && !math.IsInf(colVals[c][r], 0) {
				last = colVals[c][r]
				hasLast = true
			} else if hasLast {
				colVals[c][r] = last
			} else {
				colVals[c][r] = 0
			}
		}
	}

	dl := &Datalog{
		Name:         name,
		Format:       fmtDet,
		SampleCount:  validRows,
		CanonicalIdx: make(map[CanonicalChannel]int),
	}

	timeColIdx := -1
	for c := 0; c < numCols; c++ {
		hName, hUnit := ParseHeaderNameAndUnit(rawHeaders[c])
		if hUnit == "" && c < len(rawUnits) {
			u := strings.Trim(strings.TrimSpace(rawUnits[c]), "\"'[]()")
			if !isNumericToken(u, commaDecimal) {
				hUnit = u
			}
		}
		if hName == "" {
			// Ignorar columnas vacías como "Marker" en VCDS si no tienen datos útiles
			hName = fmt.Sprintf("Ch%d", c+1)
		}
		loH := strings.ToLower(hName)
		if loH == "marker" {
			continue
		}

		canon := ClassifyChannelCanonical(hName, hUnit)
		normVals, normUnit := NormalizeChannelValues(canon, hUnit, colVals[c])

		// Si es VCDS, suele traer columnas "STAMP" repetidas por grupo: usar la primera como Time
		if canon == ChanTime {
			if timeColIdx < 0 {
				timeColIdx = len(dl.Channels)
			} else {
				// Evitar duplicar múltiples columnas STAMP de VCDS como canales ruidosos
				continue
			}
		}

		minV, maxV, sumV := math.Inf(1), math.Inf(-1), 0.0
		for _, v := range normVals {
			if v < minV {
				minV = v
			}
			if v > maxV {
				maxV = v
			}
			sumV += v
		}
		meanV := sumV / float64(len(normVals))

		ch := DatalogChannel{
			Index:       len(dl.Channels),
			RawName:     rawHeaders[c],
			DisplayName: hName,
			RawUnit:     hUnit,
			Unit:        normUnit,
			Canonical:   canon,
			Values:      normVals,
			Min:         minV,
			Max:         maxV,
			Mean:        meanV,
			Visible:     defaultChannelVisibility(canon),
		}
		idx := len(dl.Channels)
		dl.Channels = append(dl.Channels, ch)
		if canon != ChanUnknown {
			if _, exists := dl.CanonicalIdx[canon]; !exists {
				dl.CanonicalIdx[canon] = idx
			}
			if canon.IsKnockChannel() {
				dl.KnockIdxs = append(dl.KnockIdxs, idx)
			}
		}
	}

	// Construir eje temporal TimeSec relativo desde 0.0 s
	dl.TimeSec = make([]float64, validRows)
	if tIdx, ok := dl.CanonicalIdx[ChanTime]; ok && tIdx < len(dl.Channels) {
		tv := dl.Channels[tIdx].Values
		t0 := tv[0]
		monotonic := true
		for i := 0; i < validRows; i++ {
			dl.TimeSec[i] = tv[i] - t0
			if i > 0 && dl.TimeSec[i] < dl.TimeSec[i-1]-1e-6 {
				monotonic = false
			}
		}
		if !monotonic || (validRows > 1 && dl.TimeSec[validRows-1] <= 0) {
			for i := 0; i < validRows; i++ {
				dl.TimeSec[i] = float64(i) * 0.05 // 20 Hz fallback
			}
		}
	} else {
		for i := 0; i < validRows; i++ {
			dl.TimeSec[i] = float64(i) * 0.05 // 20 Hz fallback
		}
	}

	if validRows > 1 {
		dl.DurationSec = dl.TimeSec[validRows-1] - dl.TimeSec[0]
		if dl.DurationSec > 0 {
			dl.SampleRateHz = float64(validRows-1) / dl.DurationSec
		}
	}

	// Garantizar que al menos 2-4 canales estén visibles inicialmente aunque sean genéricos
	visCount := 0
	for _, ch := range dl.Channels {
		if ch.Visible {
			visCount++
		}
	}
	if visCount == 0 {
		for i := range dl.Channels {
			if dl.Channels[i].Canonical == ChanTime {
				continue
			}
			dl.Channels[i].Visible = true
			visCount++
			if visCount >= 4 {
				break
			}
		}
	}

	// Detectar lanzadas automáticamente con PullDetector
	dl.Pulls = DetectPulls(dl, DefaultPullDetectConfig())
	return dl, nil
}

func defaultChannelVisibility(c CanonicalChannel) bool {
	switch c {
	case ChanRPM, ChanBoost, ChanLoad, ChanIgnAngle, ChanLambda, ChanAFR, ChanTorque, ChanKnockSum, ChanKnock1:
		return true
	default:
		return false
	}
}

// DetectDatalogFormat identifica automáticamente el formato del log por su cabecera y tokens característicos.
func DetectDatalogFormat(lines []string) DatalogFormat {
	limit := len(lines)
	if limit > 30 {
		limit = 30
	}
	joined := strings.ToLower(strings.Join(lines[:limit], "\n"))
	if strings.Contains(joined, "vehical") {
		return DatalogFmtVehiCAL
	}
	if strings.Contains(joined, "autotuner") {
		return DatalogFmtAutotuner
	}
	if strings.Contains(joined, "vcds") || strings.Contains(joined, "ross-tech") ||
		(strings.Contains(joined, "marker") && strings.Contains(joined, "stamp")) ||
		strings.Contains(joined, "group a:") {
		return DatalogFmtVCDS
	}
	if strings.Contains(joined, "me7logger") || strings.Contains(joined, "nmot_w") ||
		strings.Contains(joined, "pvdkds_w") || strings.Contains(joined, "wkrma_0") {
		return DatalogFmtME7Logger
	}
	return DatalogFmtGenericCSV
}

func locateDatalogStructure(lines []string, fmtDet DatalogFormat) (headerIdx, unitIdx, dataStartIdx int, delim rune) {
	headerIdx, unitIdx, dataStartIdx = -1, -1, -1
	delim = ','

	maxScan := len(lines)
	if maxScan > 60 {
		maxScan = 60
	}

	// Primero detectar la primera línea de datos puramente numérica (>=2 números con delimitador consistente)
	for i := 0; i < maxScan; i++ {
		ln := strings.TrimSpace(lines[i])
		if ln == "" || strings.HasPrefix(ln, "#") || strings.HasPrefix(ln, "//") {
			continue
		}
		if fmtDet == DatalogFmtME7Logger && strings.HasPrefix(ln, ";") {
			continue
		}
		d := detectLineDelimiter(ln)
		parts := splitDelimLine(ln, d)
		if len(parts) < 2 {
			continue
		}
		commaDec := (d == ';' || d == '\t')
		numOK := 0
		for _, p := range parts {
			if _, ok := parseLogFloat(p, commaDec); ok {
				numOK++
			}
		}
		// Al menos 60% numéricos y mínimo 2 columnas
		if numOK >= 2 && float64(numOK)/float64(len(parts)) >= 0.60 {
			dataStartIdx = i
			delim = d
			break
		}
	}
	if dataStartIdx <= 0 {
		return -1, -1, -1, ','
	}

	dataCols := len(splitDelimLine(strings.TrimSpace(lines[dataStartIdx]), delim))

	// Buscar hacia atrás desde dataStartIdx la fila de unidades (opcional) y la fila de cabeceras
	candLines := make([]int, 0, 4)
	for i := dataStartIdx - 1; i >= 0 && len(candLines) < 4; i-- {
		ln := strings.TrimSpace(lines[i])
		if ln == "" || strings.HasPrefix(ln, "#") || strings.HasPrefix(ln, "//") {
			continue
		}
		if fmtDet == DatalogFmtME7Logger && strings.HasPrefix(ln, ";") {
			continue
		}
		parts := splitDelimLine(ln, delim)
		if len(parts) >= 2 && absIntDL(len(parts)-dataCols) <= 2 {
			candLines = append(candLines, i)
		}
	}

	if len(candLines) == 0 {
		return -1, -1, -1, delim
	}
	if len(candLines) == 1 {
		headerIdx = candLines[0]
		return headerIdx, -1, dataStartIdx, delim
	}

	// Comprobar si candLines[0] (justo encima de datos) parece fila de unidades (p. ej. "s, rpm, mbar, °C, %")
	p0 := splitDelimLine(strings.TrimSpace(lines[candLines[0]]), delim)
	if looksLikeUnitRow(p0) {
		unitIdx = candLines[0]
		headerIdx = candLines[1]
	} else {
		headerIdx = candLines[0]
	}
	return headerIdx, unitIdx, dataStartIdx, delim
}

func looksLikeUnitRow(parts []string) bool {
	if len(parts) == 0 {
		return false
	}
	unitTokens := 0
	nonEmpty := 0
	for _, raw := range parts {
		t := strings.ToLower(strings.Trim(strings.TrimSpace(raw), "\"'[]()"))
		if t == "" || t == "-" || t == "n/a" {
			continue
		}
		nonEmpty++
		switch t {
		case "s", "sec", "ms", "rpm", "1/min", "/min", "bar", "mbar", "hpa", "kpa", "psi",
			"%", "°c", "c", "degc", "°f", "f", "degf", "°", "°kw", "deg", "kw", "btcd", "btdc",
			"nm", "hp", "ps", "km/h", "mph", "g/s", "mg/str", "mg/hub", "mm3", "lambda", "λ", "afr", "v", "volt", "a", "gear":
			unitTokens++
		}
	}
	if nonEmpty == 0 {
		return false
	}
	return unitTokens >= 2 || (nonEmpty <= 3 && unitTokens >= 1)
}

func detectLineDelimiter(ln string) rune {
	cComma := strings.Count(ln, ",")
	cSemi := strings.Count(ln, ";")
	cTab := strings.Count(ln, "\t")
	if cTab >= cComma && cTab >= cSemi && cTab > 0 {
		return '\t'
	}
	if cSemi >= cComma && cSemi > 0 {
		return ';'
	}
	return ','
}

func splitDelimLine(ln string, delim rune) []string {
	var out []string
	var cur strings.Builder
	inQuotes := false
	for _, r := range ln {
		if r == '"' {
			inQuotes = !inQuotes
			continue
		}
		if r == delim && !inQuotes {
			out = append(out, strings.TrimSpace(cur.String()))
			cur.Reset()
			continue
		}
		cur.WriteRune(r)
	}
	out = append(out, strings.TrimSpace(cur.String()))
	return out
}

func parseLogFloat(tok string, commaDecimal bool) (float64, bool) {
	s := strings.TrimSpace(strings.Trim(tok, "\"'"))
	if s == "" || s == "-" || strings.EqualFold(s, "nan") || strings.EqualFold(s, "n/a") {
		return 0, false
	}
	if commaDecimal && strings.Contains(s, ",") && !strings.Contains(s, ".") {
		s = strings.ReplaceAll(s, ",", ".")
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, false
	}
	return v, true
}

func isNumericToken(tok string, commaDecimal bool) bool {
	_, ok := parseLogFloat(tok, commaDecimal)
	return ok
}

func absIntDL(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// ChannelByCanonical devuelve el puntero al canal canónico o nil si no está presente.
func (dl *Datalog) ChannelByCanonical(c CanonicalChannel) *DatalogChannel {
	if dl == nil {
		return nil
	}
	idx, ok := dl.CanonicalIdx[c]
	if !ok || idx < 0 || idx >= len(dl.Channels) {
		return nil
	}
	return &dl.Channels[idx]
}

// ValueAt devuelve el valor de un canal canónico en una fila dada (con fallback ok=false).
func (dl *Datalog) ValueAt(c CanonicalChannel, row int) (float64, bool) {
	ch := dl.ChannelByCanonical(c)
	if ch == nil || row < 0 || row >= len(ch.Values) {
		return 0, false
	}
	return ch.Values[row], true
}

// KnockMagnitudeAt devuelve el retraso acumulado por picado en magnitud positiva (°KW) en una fila.
func (dl *Datalog) KnockMagnitudeAt(row int) (sumDeg float64, maxCylDeg float64) {
	if dl == nil || row < 0 || row >= dl.SampleCount {
		return 0, 0
	}
	if sCh := dl.ChannelByCanonical(ChanKnockSum); sCh != nil && row < len(sCh.Values) {
		v := math.Abs(sCh.Values[row])
		return v, v
	}
	for _, idx := range dl.KnockIdxs {
		if idx >= 0 && idx < len(dl.Channels) && row < len(dl.Channels[idx].Values) {
			v := math.Abs(dl.Channels[idx].Values[row])
			sumDeg += v
			if v > maxCylDeg {
				maxCylDeg = v
			}
		}
	}
	return sumDeg, maxCylDeg
}

// AFRAt devuelve la mezcla expresada en AFR (convirtiendo desde Lambda si es necesario).
func (dl *Datalog) AFRAt(row int) (float64, bool) {
	if v, ok := dl.ValueAt(ChanAFR, row); ok {
		return v, true
	}
	if lam, ok := dl.ValueAt(ChanLambda, row); ok {
		return lam * 14.7, true
	}
	return 0, false
}

// DecimateChannelMinMax reduce una serie de hasta >100,000 filas a `widthPx` buckets preservando
// los picos exactos (mínimo y máximo por píxel horizontal) dentro del rango [startRow..endRow].
func DecimateChannelMinMax(vals []float64, startRow, endRow, widthPx int) []DecimatedBucket {
	n := len(vals)
	if n == 0 || widthPx <= 0 {
		return nil
	}
	if startRow < 0 {
		startRow = 0
	}
	if endRow >= n {
		endRow = n - 1
	}
	if endRow < startRow {
		return nil
	}
	span := endRow - startRow + 1
	if span <= widthPx {
		out := make([]DecimatedBucket, span)
		for i := 0; i < span; i++ {
			r := startRow + i
			px := 0
			if span > 1 {
				px = int(math.Round(float64(i) * float64(widthPx-1) / float64(span-1)))
			}
			v := vals[r]
			out[i] = DecimatedBucket{
				PixelX: px,
				MinVal: v,
				MaxVal: v,
				AvgVal: v,
				RowMin: r,
				RowMax: r,
			}
		}
		return out
	}

	out := make([]DecimatedBucket, 0, widthPx)
	step := float64(span) / float64(widthPx)
	for px := 0; px < widthPx; px++ {
		r0 := startRow + int(math.Floor(float64(px)*step))
		r1 := startRow + int(math.Floor(float64(px+1)*step))
		if r1 <= r0 {
			r1 = r0 + 1
		}
		if r1 > endRow+1 {
			r1 = endRow + 1
		}
		if r0 >= r1 {
			continue
		}
		minV, maxV := vals[r0], vals[r0]
		rowMin, rowMax := r0, r0
		sum := 0.0
		cnt := 0
		for r := r0; r < r1; r++ {
			v := vals[r]
			if v < minV {
				minV = v
				rowMin = r
			}
			if v > maxV {
				maxV = v
				rowMax = r
			}
			sum += v
			cnt++
		}
		out = append(out, DecimatedBucket{
			PixelX: px,
			MinVal: minV,
			MaxVal: maxV,
			AvgVal: sum / float64(cnt),
			RowMin: rowMin,
			RowMax: rowMax,
		})
	}
	return out
}

// DiscoverDatalogSidecars busca automáticamente datalogs sidecar (.csv/.log/.dl) junto a un binario o proyecto.
func DiscoverDatalogSidecars(basePath string) []string {
	basePath = strings.TrimSpace(basePath)
	if basePath == "" {
		return nil
	}
	dir := filepath.Dir(basePath)
	stem := strings.ToLower(strings.TrimSuffix(filepath.Base(basePath), filepath.Ext(basePath)))
	exts := map[string]bool{".csv": true, ".log": true, ".dl": true}

	var found []string
	seen := map[string]bool{}
	scanDir := func(d string, requirePrefix bool) {
		entries, err := os.ReadDir(d)
		if err != nil {
			return
		}
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			ext := strings.ToLower(filepath.Ext(e.Name()))
			if !exts[ext] {
				continue
			}
			loName := strings.ToLower(e.Name())
			if requirePrefix && stem != "" && !strings.HasPrefix(loName, stem) && !strings.Contains(loName, "log") && !strings.Contains(loName, "pull") && !strings.Contains(loName, "dyno") {
				continue
			}
			full := filepath.Join(d, e.Name())
			if !seen[strings.ToLower(full)] {
				seen[strings.ToLower(full)] = true
				found = append(found, full)
			}
		}
	}
	scanDir(dir, true)
	scanDir(filepath.Join(dir, "logs"), false)
	scanDir(filepath.Join(dir, "datalogs"), false)
	sort.Strings(found)
	return found
}

// CompareDatalogs compara la mejor lanzada (o el log completo) de dos datalogs (p. ej. Stock vs Stage 1).
func CompareDatalogs(logA, logB *Datalog) DatalogComparison {
	cmp := DatalogComparison{}
	if logA == nil || logB == nil {
		return cmp
	}
	cmp.LogAName = logA.Name
	cmp.LogBName = logB.Name

	pickBest := func(dl *Datalog) (boost, trq, hp, iat, knock, wot, afr float64) {
		if len(dl.Pulls) > 0 {
			best := dl.Pulls[0]
			for _, p := range dl.Pulls[1:] {
				if p.WOTDurationSec > best.WOTDurationSec {
					best = p
				}
			}
			return best.PeakBoostBar, best.PeakTorqueNm, best.PeakHP, best.MaxIATC, best.KnockSumDeg, best.WOTDurationSec, best.AFRAtPeakBoost
		}
		if ch := dl.ChannelByCanonical(ChanBoost); ch != nil {
			boost = ch.Max
		}
		if ch := dl.ChannelByCanonical(ChanTorque); ch != nil {
			trq = ch.Max
		}
		if ch := dl.ChannelByCanonical(ChanIAT); ch != nil {
			iat = ch.Max
		}
		for r := 0; r < dl.SampleCount; r++ {
			k, _ := dl.KnockMagnitudeAt(r)
			if k > knock {
				knock = k
			}
		}
		wot = dl.DurationSec
		return
	}

	bA, tA, hpA, iA, kA, wA, aA := pickBest(logA)
	bB, tB, hpB, iB, kB, wB, aB := pickBest(logB)
	cmp.DeltaPeakBoost = bB - bA
	cmp.DeltaPeakTorque = tB - tA
	cmp.DeltaPeakHP = hpB - hpA
	cmp.DeltaMaxIAT = iB - iA
	cmp.DeltaKnockSum = kB - kA
	cmp.DeltaWOTTime = wB - wA
	cmp.DeltaAFRAtPeak = aB - aA
	return cmp
}

// BuildMapTraceOverlay proyecta las muestras de un datalog sobre los ejes X/Y de un mapa 2D/3D,
// generando la matriz de visitas, alertas de picado por celda y el punto activo en cursorRow.
func BuildMapTraceOverlay(dl *Datalog, rows, cols int, axisX, axisY []float64, axisXLabel, axisYLabel string, startRow, endRow, cursorRow int) *MapTraceOverlay {
	if dl == nil || dl.SampleCount == 0 || rows <= 0 || cols <= 0 {
		return nil
	}
	if startRow < 0 {
		startRow = 0
	}
	if endRow < startRow || endRow >= dl.SampleCount {
		endRow = dl.SampleCount - 1
	}

	chX := MatchAxisToCanonicalChannel(axisXLabel, axisX)
	chY := MatchAxisToCanonicalChannel(axisYLabel, axisY)

	// Fallback inteligente si algún eje no tenía etiqueta/rango claro
	if chX == ChanUnknown || dl.ChannelByCanonical(chX) == nil {
		if dl.ChannelByCanonical(ChanRPM) != nil && chY != ChanRPM {
			chX = ChanRPM
		} else if dl.ChannelByCanonical(ChanLoad) != nil && chY != ChanLoad {
			chX = ChanLoad
		} else if dl.ChannelByCanonical(ChanBoost) != nil && chY != ChanBoost {
			chX = ChanBoost
		}
	}
	if chY == ChanUnknown || dl.ChannelByCanonical(chY) == nil {
		for _, cand := range []CanonicalChannel{ChanLoad, ChanBoost, ChanIQ, ChanPedal, ChanTorque, ChanRPM} {
			if cand != chX && dl.ChannelByCanonical(cand) != nil {
				chY = cand
				break
			}
		}
	}
	xSer := dl.ChannelByCanonical(chX)
	ySer := dl.ChannelByCanonical(chY)
	if xSer == nil && ySer == nil {
		return nil
	}

	// Construir ejes de referencia si faltaban en el mapa
	axX := axisX
	if len(axX) != cols {
		axX = makeSyntheticAxis(xSer, cols)
	}
	axY := axisY
	if len(axY) != rows {
		axY = makeSyntheticAxis(ySer, rows)
	}

	ov := &MapTraceOverlay{
		XChannel: chX,
		YChannel: chY,
		Rows:     rows,
		Cols:     cols,
		HitCount: make([][]int, rows),
		MaxKnock: make([][]float64, rows),
	}
	for r := 0; r < rows; r++ {
		ov.HitCount[r] = make([]int, cols)
		ov.MaxKnock[r] = make([]float64, cols)
	}

	makePoint := func(sampleIdx int) MapTracePoint {
		xv, yv := 0.0, 0.0
		if xSer != nil && sampleIdx < len(xSer.Values) {
			xv = xSer.Values[sampleIdx]
		}
		if ySer != nil && sampleIdx < len(ySer.Values) {
			yv = ySer.Values[sampleIdx]
		}
		colF := interpolateAxisIndex(axX, xv)
		rowF := interpolateAxisIndex(axY, yv)
		colI := clampIntDL(int(math.Round(colF)), 0, cols-1)
		rowI := clampIntDL(int(math.Round(rowF)), 0, rows-1)
		kSum, kMax := dl.KnockMagnitudeAt(sampleIdx)
		knockVal := kMax
		if kSum > knockVal {
			knockVal = kSum
		}
		rpmV, _ := dl.ValueAt(ChanRPM, sampleIdx)
		bstV, _ := dl.ValueAt(ChanBoost, sampleIdx)
		afrV, _ := dl.AFRAt(sampleIdx)
		return MapTracePoint{
			RowIdx:   sampleIdx,
			TimeSec:  dl.TimeSec[sampleIdx],
			MapRow:   rowI,
			MapCol:   colI,
			MapRowF:  rowF,
			MapColF:  colF,
			XVal:     xv,
			YVal:     yv,
			KnockDeg: knockVal,
			HasKnock: knockVal >= 1.5,
			BoostBar: bstV,
			RPM:      rpmV,
			AFR:      afrV,
		}
	}

	// Submuestrear trail si la ventana es enorme para mantener 60 FPS en 3D/2D
	totalSpan := endRow - startRow + 1
	trailStep := 1
	if totalSpan > 400 {
		trailStep = totalSpan / 400
	}

	for s := startRow; s <= endRow; s++ {
		pt := makePoint(s)
		ov.HitCount[pt.MapRow][pt.MapCol]++
		if ov.HitCount[pt.MapRow][pt.MapCol] > ov.MaxHits {
			ov.MaxHits = ov.HitCount[pt.MapRow][pt.MapCol]
		}
		if pt.KnockDeg > ov.MaxKnock[pt.MapRow][pt.MapCol] {
			ov.MaxKnock[pt.MapRow][pt.MapCol] = pt.KnockDeg
		}
		if (s-startRow)%trailStep == 0 || pt.HasKnock || s == cursorRow {
			ov.Trail = append(ov.Trail, pt)
		}
	}

	for r := 0; r < rows; r++ {
		for c := 0; c < cols; c++ {
			if ov.HitCount[r][c] > 0 {
				ov.VisitedCells++
			}
			if ov.MaxKnock[r][c] >= 1.5 {
				ov.KnockCells++
			}
		}
	}

	if cursorRow >= 0 && cursorRow < dl.SampleCount {
		ov.ActivePoint = makePoint(cursorRow)
		ov.HasActive = true
	}
	return ov
}

func makeSyntheticAxis(ch *DatalogChannel, n int) []float64 {
	ax := make([]float64, n)
	minV, maxV := 0.0, float64(n-1)
	if ch != nil && ch.Max > ch.Min {
		minV, maxV = ch.Min, ch.Max
	}
	for i := 0; i < n; i++ {
		if n == 1 {
			ax[i] = minV
		} else {
			ax[i] = minV + (maxV-minV)*float64(i)/float64(n-1)
		}
	}
	return ax
}

func interpolateAxisIndex(axis []float64, val float64) float64 {
	n := len(axis)
	if n <= 1 {
		return 0
	}
	asc := axis[n-1] >= axis[0]
	if asc {
		if val <= axis[0] {
			return 0
		}
		if val >= axis[n-1] {
			return float64(n - 1)
		}
		for i := 0; i < n-1; i++ {
			if val >= axis[i] && val <= axis[i+1] {
				den := axis[i+1] - axis[i]
				if math.Abs(den) < 1e-9 {
					return float64(i)
				}
				return float64(i) + (val-axis[i])/den
			}
		}
	} else {
		if val >= axis[0] {
			return 0
		}
		if val <= axis[n-1] {
			return float64(n - 1)
		}
		for i := 0; i < n-1; i++ {
			if val <= axis[i] && val >= axis[i+1] {
				den := axis[i] - axis[i+1]
				if math.Abs(den) < 1e-9 {
					return float64(i)
				}
				return float64(i) + (axis[i]-val)/den
			}
		}
	}
	// Fallback por vecino más cercano si el eje no es estrictamente monótono
	bestIdx := 0
	bestDist := math.Abs(axis[0] - val)
	for i := 1; i < n; i++ {
		if d := math.Abs(axis[i] - val); d < bestDist {
			bestDist = d
			bestIdx = i
		}
	}
	return float64(bestIdx)
}

func clampIntDL(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// GenerateDemoDatalog crea un datalog realista de calibración Stage 1 con 2 lanzadas WOT (3ª y 4ª marcha),
// boost pico ~1.52 bar, torque ~435 Nm y un leve evento de picado (-3.0°KW a 5400 rpm) para pruebas instantáneas.
func GenerateDemoDatalog(stage1 bool) *Datalog {
	var sb strings.Builder
	sb.WriteString("Time [s],RPM [rpm],Boost [mbar],BoostTarget [mbar],Load [%],Pedal [%],IAT [°C],IgnAngle [°KW],Knock1 [°KW],Knock2 [°KW],Lambda [λ],Torque [Nm],Speed [km/h],Gear\n")
	t := 0.0
	dt := 0.05 // 20 Hz -> 240 muestras = 12.0 s
	boostScale := 1.0
	trqScale := 1.0
	if stage1 {
		boostScale = 1.24
		trqScale = 1.22
	}
	for i := 0; i < 240; i++ {
		var rpm, boostMbar, targetMbar, load, pedal, iat, ign, k1, k2, lam, trq, spd, gear float64
		switch {
		case i < 20: // Crucero suave antes de Pull 1
			rpm = 2000 + float64(i)*12
			pedal = 25
			load = 42
			boostMbar = 1010
			targetMbar = 1020
			iat = 31.0
			ign = 24.0
			lam = 1.00
			trq = 110
			spd = 52
			gear = 3
		case i < 100: // Pull 1 WOT en 3ª marcha (2200 -> 6600 rpm, 4.0 s)
			p := float64(i-20) / 79.0
			rpm = 2200 + p*4400
			pedal = 100
			load = 125 + 68*math.Sin(p*math.Pi*0.85)
			boostMbar = (1050 + 1150*math.Sin(math.Pow(p, 0.7)*math.Pi*0.82)) * boostScale
			targetMbar = boostMbar * 1.02
			iat = 31.5 + p*14.5
			ign = 14.5 - 6.0*math.Sin(p*math.Pi*0.6) + 5.5*p
			if stage1 && rpm >= 5100 && rpm <= 5650 {
				k1 = -3.0
				k2 = -1.5
			}
			lam = 0.84 - 0.06*p
			trq = (275 + 90*math.Sin(p*math.Pi*0.88)) * trqScale
			spd = rpm / 42.0
			gear = 3
		case i < 130: // Cambio de marcha / deceleración
			p := float64(i-100) / 29.0
			rpm = 6500 - p*3500
			pedal = 10
			load = 22
			boostMbar = 980
			targetMbar = 1000
			iat = 45.0 - p*5.0
			ign = 22.0
			lam = 1.02
			trq = 40
			spd = 135 - p*35
			gear = 4
		case i < 220: // Pull 2 WOT en 4ª marcha (3000 -> 6500 rpm, 4.5 s)
			p := float64(i-130) / 89.0
			rpm = 3000 + p*3500
			pedal = 99
			load = 132 + 64*math.Sin(p*math.Pi*0.85)
			boostMbar = (1080 + 1180*math.Sin(math.Pow(p, 0.65)*math.Pi*0.82)) * boostScale
			targetMbar = boostMbar * 1.015
			iat = 40.0 + p*16.0
			ign = 13.0 - 5.0*math.Sin(p*math.Pi*0.6) + 5.0*p
			if stage1 && rpm >= 4800 && rpm <= 5300 {
				k1 = -2.25
				k2 = -0.75
			}
			lam = 0.83 - 0.05*p
			trq = (280 + 88*math.Sin(p*math.Pi*0.86)) * trqScale
			spd = rpm / 32.0
			gear = 4
		default: // Cool-down
			rpm = 2400
			pedal = 18
			load = 35
			boostMbar = 1000
			targetMbar = 1000
			iat = 44.0
			ign = 25.0
			lam = 1.00
			trq = 95
			spd = 90
			gear = 5
		}
		fmt.Fprintf(&sb, "%.2f,%.0f,%.0f,%.0f,%.1f,%.1f,%.1f,%.2f,%.2f,%.2f,%.3f,%.1f,%.1f,%.0f\n",
			t, rpm, boostMbar, targetMbar, load, pedal, iat, ign, k1, k2, lam, trq, spd, gear)
		t += dt
	}
	name := "Demo_Stock_2Pulls.csv"
	if stage1 {
		name = "Demo_Stage1_2Pulls.csv"
	}
	dl, _ := ParseDatalog([]byte(sb.String()), name)
	return dl
}
