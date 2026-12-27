package binols

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// VentanaMDI representa una ventana de documento dentro de una sesion de trabajo.
type VentanaMDI struct {
	ID     int    `json:"id"`
	Titulo string `json:"titulo"`
	Tipo   string `json:"tipo"` // hexdump | 2d | 3d | texto
	Dir    uint64 `json:"dir"`
	X      int    `json:"x"`
	Y      int    `json:"y"`
	W      int    `json:"w"`
	H      int    `json:"h"`
}

// SesionMDI almacena el conjunto de ventanas abiertas y la ventana activa.
type SesionMDI struct {
	FlotantesVisibles bool         `json:"flotantes_visibles"`
	ActivaID          int          `json:"activa_id"`
	Cerrada           bool         `json:"cerrada,omitempty"`
	Ventanas          []VentanaMDI `json:"ventanas"`
}

func CargarSesionMDI(ruta string) (*SesionMDI, error) {
	b, err := os.ReadFile(ruta)
	if err != nil {
		if os.IsNotExist(err) {
			return &SesionMDI{FlotantesVisibles: true}, nil
		}
		return nil, err
	}
	var s SesionMDI
	if err := json.Unmarshal(b, &s); err != nil {
		return nil, err
	}
	return &s, nil
}

func GuardarSesionMDI(ruta string, s *SesionMDI) error {
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(ruta, append(b, '\n'), 0644)
}

func (s *SesionMDI) NuevaVentana(titulo, tipo string, dir uint64) VentanaMDI {
	maxID := 0
	for _, v := range s.Ventanas {
		if v.ID > maxID {
			maxID = v.ID
		}
	}
	if tipo == "" {
		tipo = "hexdump"
	}
	v := VentanaMDI{
		ID:     maxID + 1,
		Titulo: titulo,
		Tipo:   tipo,
		Dir:    dir,
		X:      20 * len(s.Ventanas),
		Y:      20 * len(s.Ventanas),
		W:      640,
		H:      420,
	}
	s.Ventanas = append(s.Ventanas, v)
	s.ActivaID = v.ID
	s.Cerrada = false
	return v
}

func (s *SesionMDI) OrganizarCascada(ancho, alto int) {
	if ancho <= 0 {
		ancho = 1024
	}
	if alto <= 0 {
		alto = 640
	}
	n := len(s.Ventanas)
	if n == 0 {
		return
	}
	step := 28
	w := ancho - step*(n-1)
	h := alto - step*(n-1)
	if w < 240 {
		w = 240
	}
	if h < 180 {
		h = 180
	}
	for i := range s.Ventanas {
		s.Ventanas[i].X = i * step
		s.Ventanas[i].Y = i * step
		s.Ventanas[i].W = w
		s.Ventanas[i].H = h
	}
}

func (s *SesionMDI) OrganizarMosaico(ancho, alto int, horizontal bool) {
	if ancho <= 0 {
		ancho = 1024
	}
	if alto <= 0 {
		alto = 640
	}
	n := len(s.Ventanas)
	if n == 0 {
		return
	}
	if horizontal {
		w := ancho / n
		for i := range s.Ventanas {
			s.Ventanas[i].X = i * w
			s.Ventanas[i].Y = 0
			s.Ventanas[i].W = w
			s.Ventanas[i].H = alto
		}
	} else {
		h := alto / n
		for i := range s.Ventanas {
			s.Ventanas[i].X = 0
			s.Ventanas[i].Y = i * h
			s.Ventanas[i].W = ancho
			s.Ventanas[i].H = h
		}
	}
}

func (s *SesionMDI) BuscarVentanaIdx(id int) int {
	for i := range s.Ventanas {
		if s.Ventanas[i].ID == id {
			return i
		}
	}
	if id >= 1 && id <= len(s.Ventanas) {
		return id - 1
	}
	return -1
}

// AplicarEdicionAjuste aplica suma, multiplicacion o porcentaje sobre N celdas (Andern einstellen).
func AplicarEdicionAjuste(img *MemoryImage, dir uint64, count int, fmtTipo ValueFormat, bigEndian bool, suma, mult, pct float64) ([]byte, []byte, error) {
	if fmtTipo == FormatOtro || fmtTipo == FormatAscii || fmtTipo == FormatU64 || fmtTipo == FormatS64 || fmtTipo == FormatDouble {
		return nil, nil, fmt.Errorf("tipo numerico no soportado: %s", fmtTipo.Nombre())
	}
	if count <= 0 {
		return nil, nil, fmt.Errorf("count debe ser > 0")
	}
	nbytes := count * fmtTipo.Tamano()
	antes, err := img.Read(dir, nbytes)
	if err != nil {
		return nil, nil, err
	}
	despues := append([]byte(nil), antes...)
	for i := 0; i < count; i++ {
		v := leerCeldaNum(antes, i, fmtTipo, bigEndian)
		if pct != 0 {
			v = v * (1.0 + pct/100.0)
		}
		if mult != 0 && mult != 1.0 {
			v = v * mult
		}
		if suma != 0 {
			v = v + suma
		}
		escribirCeldaNum(despues, i, fmtTipo, bigEndian, v)
	}
	if err := img.Write(dir, despues); err != nil {
		return nil, nil, err
	}
	return antes, despues, nil
}

// EvaluarExpresionCalc evalua una expresion aritmetica/hexadecimal segura (Taschenrechner).
// Soporta +, -, *, /, %, (), literales decimales, flotantes y hexadecimales (0x...).
func EvaluarExpresionCalc(expr string) (float64, error) {
	p := &calcParser{s: strings.TrimSpace(expr)}
	if p.s == "" {
		return 0, fmt.Errorf("expresion vacia")
	}
	v, err := p.parseExpr()
	if err != nil {
		return 0, err
	}
	p.skipWS()
	if p.pos < len(p.s) {
		return 0, fmt.Errorf("token inesperado en '%s'", p.s[p.pos:])
	}
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, fmt.Errorf("resultado no finito")
	}
	return v, nil
}

type calcParser struct {
	s   string
	pos int
}

func (p *calcParser) skipWS() {
	for p.pos < len(p.s) && (p.s[p.pos] == ' ' || p.s[p.pos] == '\t') {
		p.pos++
	}
}

func (p *calcParser) parseExpr() (float64, error) {
	v, err := p.parseTerm()
	if err != nil {
		return 0, err
	}
	for {
		p.skipWS()
		if p.pos >= len(p.s) {
			break
		}
		op := p.s[p.pos]
		if op != '+' && op != '-' {
			break
		}
		p.pos++
		r, err := p.parseTerm()
		if err != nil {
			return 0, err
		}
		if op == '+' {
			v += r
		} else {
			v -= r
		}
	}
	return v, nil
}

func (p *calcParser) parseTerm() (float64, error) {
	v, err := p.parseFactor()
	if err != nil {
		return 0, err
	}
	for {
		p.skipWS()
		if p.pos >= len(p.s) {
			break
		}
		op := p.s[p.pos]
		if op != '*' && op != '/' && op != '%' {
			break
		}
		p.pos++
		r, err := p.parseFactor()
		if err != nil {
			return 0, err
		}
		switch op {
		case '*':
			v *= r
		case '/':
			if r == 0 {
				return 0, fmt.Errorf("division por cero")
			}
			v /= r
		case '%':
			if r == 0 {
				return 0, fmt.Errorf("modulo por cero")
			}
			v = math.Mod(v, r)
		}
	}
	return v, nil
}

func (p *calcParser) parseFactor() (float64, error) {
	p.skipWS()
	if p.pos >= len(p.s) {
		return 0, fmt.Errorf("expresion incompleta")
	}
	if p.s[p.pos] == '+' {
		p.pos++
		return p.parseFactor()
	}
	if p.s[p.pos] == '-' {
		p.pos++
		v, err := p.parseFactor()
		return -v, err
	}
	if p.s[p.pos] == '(' {
		p.pos++
		v, err := p.parseExpr()
		if err != nil {
			return 0, err
		}
		p.skipWS()
		if p.pos >= len(p.s) || p.s[p.pos] != ')' {
			return 0, fmt.Errorf("falta parentesis de cierre")
		}
		p.pos++
		return v, nil
	}
	start := p.pos
	if p.pos+2 <= len(p.s) && p.s[p.pos] == '0' && (p.s[p.pos+1] == 'x' || p.s[p.pos+1] == 'X') {
		p.pos += 2
		for p.pos < len(p.s) && isHexDigit(p.s[p.pos]) {
			p.pos++
		}
		u, err := strconv.ParseUint(p.s[start+2:p.pos], 16, 64)
		if err != nil {
			return 0, fmt.Errorf("hex invalido '%s'", p.s[start:p.pos])
		}
		return float64(u), nil
	}
	for p.pos < len(p.s) && ((p.s[p.pos] >= '0' && p.s[p.pos] <= '9') || p.s[p.pos] == '.') {
		p.pos++
	}
	if p.pos == start {
		return 0, fmt.Errorf("numero esperado en '%s'", p.s[p.pos:])
	}
	return strconv.ParseFloat(p.s[start:p.pos], 64)
}

func isHexDigit(b byte) bool {
	return (b >= '0' && b <= '9') || (b >= 'a' && b <= 'f') || (b >= 'A' && b <= 'F')
}

// ConfigImpresion guarda los parametros de Druckereinrichtung.
type ConfigImpresion struct {
	Papel       string `json:"papel"`
	Orientacion string `json:"orientacion"`
	MargenMm    int    `json:"margen_mm"`
}

// EntradaDirProyecto representa un fichero ECU descubierto en Verzeichnis importieren.
type EntradaDirProyecto struct {
	Ruta   string `json:"ruta"`
	Ext    string `json:"ext"`
	Bytes  int64  `json:"bytes"`
	SHA256 string `json:"sha256"`
}

// EscanearDirectorioProyecto indexa ficheros ECU en una carpeta local.
func EscanearDirectorioProyecto(dir string) ([]EntradaDirProyecto, error) {
	exts := map[string]bool{
		".a2l": true, ".bin": true, ".hex": true, ".s19": true,
		".s28": true, ".s29": true, ".kp": true, ".ols": true, ".olc": true, ".pep": true,
	}
	var out []EntradaDirProyecto
	err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		ext := strings.ToLower(filepath.Ext(d.Name()))
		if !exts[ext] {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return nil
		}
		sum := sha256.Sum256(b)
		rel, _ := filepath.Rel(dir, path)
		out = append(out, EntradaDirProyecto{
			Ruta:   rel,
			Ext:    ext,
			Bytes:  info.Size(),
			SHA256: hex.EncodeToString(sum[:]),
		})
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Ruta < out[j].Ruta })
	return out, nil
}

// TipsCalibracion contiene los consejos locales (Ein kleiner Tipp / Tipp des Tages).
var TipsCalibracion = []string{
	"Usa 'verify <a2l> <bin>' antes de guardar para validar direcciones y round-trip byte a byte.",
	"Usa 'shadow <a2l> <ori.bin> <mod.bin>' para detectar cambios fuera de los mapas declarados.",
	"Guarda siempre el binario original: 'valor-original' y 'seleccion-original' restauran cualquier rango.",
	"Con 'checksum-scan <bin>' puedes localizar bloques de checksum sin plugins externos.",
	"Usa 'copiar-c-array' para exportar cualquier tabla ECU directamente como array C listo para compilar.",
	"Con 'diff-primero' / 'diff-siguiente' navegas todas las diferencias entre dos calibraciones.",
}
