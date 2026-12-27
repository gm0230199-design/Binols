package binols

import (
	"encoding/binary"
	"math"
	"strings"
)

// TipoMapa representa un formato de almacenamiento propietario de WinOLS.
type TipoMapa int

const (
	TipoMapaBosch8 TipoMapa = iota
	TipoMapaBosch16
	TipoMapaBoschII
	TipoMapaBoschIII
	TipoMapaBoschIV
	TipoMapaTemic
	TipoMapaSiemens
	TipoMapaFloat
)

// TodosTiposMapa devuelve los 8 tipos soportados en orden estable.
func TodosTiposMapa() []TipoMapa {
	return []TipoMapa{
		TipoMapaBosch8,
		TipoMapaBosch16,
		TipoMapaBoschII,
		TipoMapaBoschIII,
		TipoMapaBoschIV,
		TipoMapaTemic,
		TipoMapaSiemens,
		TipoMapaFloat,
	}
}

// Nombre devuelve el nombre CLI estable del tipo de mapa.
func (t TipoMapa) Nombre() string {
	switch t {
	case TipoMapaBosch8:
		return "bosch8"
	case TipoMapaBosch16:
		return "bosch16"
	case TipoMapaBoschII:
		return "bosch2"
	case TipoMapaBoschIII:
		return "bosch3"
	case TipoMapaBoschIV:
		return "bosch4"
	case TipoMapaTemic:
		return "temic"
	case TipoMapaSiemens:
		return "siemens"
	case TipoMapaFloat:
		return "float"
	default:
		return "desconocido"
	}
}

// Etiqueta devuelve la etiqueta legible al estilo WinOLS.
func (t TipoMapa) Etiqueta() string {
	switch t {
	case TipoMapaBosch8:
		return "Bosch 8 bit"
	case TipoMapaBosch16:
		return "Bosch 16 bit"
	case TipoMapaBoschII:
		return "Bosch II"
	case TipoMapaBoschIII:
		return "Bosch III"
	case TipoMapaBoschIV:
		return "Bosch IV"
	case TipoMapaTemic:
		return "Temic"
	case TipoMapaSiemens:
		return "Siemens"
	case TipoMapaFloat:
		return "Float"
	default:
		return "Desconocido"
	}
}

// ParseTipoMapa analiza el nombre estable o la etiqueta de un tipo de mapa.
func ParseTipoMapa(s string) (TipoMapa, bool) {
	t := asciiLower(strings.TrimSpace(s))
	t = strings.NewReplacer(" ", "", "-", "", "_", "").Replace(t)
	switch t {
	case "bosch8", "bosch8bit":
		return TipoMapaBosch8, true
	case "bosch16", "bosch16bit":
		return TipoMapaBosch16, true
	case "bosch2", "boschii":
		return TipoMapaBoschII, true
	case "bosch3", "boschiii":
		return TipoMapaBoschIII, true
	case "bosch4", "boschiv":
		return TipoMapaBoschIV, true
	case "temic":
		return TipoMapaTemic, true
	case "siemens":
		return TipoMapaSiemens, true
	case "float", "float32", "ieee754":
		return TipoMapaFloat, true
	default:
		return 0, false
	}
}

// Bits devuelve los bits por valor.
func (t TipoMapa) Bits() int {
	switch t {
	case TipoMapaBosch8:
		return 8
	case TipoMapaFloat:
		return 32
	default:
		return 16
	}
}

// Ancho devuelve los bytes por valor.
func (t TipoMapa) Ancho() int {
	return t.Bits() / 8
}

// Familia devuelve la familia de ECU a la que pertenece el tipo.
func (t TipoMapa) Familia() string {
	switch t {
	case TipoMapaTemic:
		return "Temic"
	case TipoMapaSiemens:
		return "Siemens"
	case TipoMapaFloat:
		return "IEEE"
	default:
		return "Bosch"
	}
}

// LecturaMapa contiene los valores leidos de un mapa propietario.
type LecturaMapa struct {
	Valores []float64
	Ancho   int
	Tipo    TipoMapa
}

// Valor devuelve el valor en (fila, columna).
func (l *LecturaMapa) Valor(fila, columna, columnas int) (float64, bool) {
	idx := fila*columnas + columna
	if idx < 0 || idx >= len(l.Valores) {
		return 0, false
	}
	return l.Valores[idx], true
}

// DecodificarTipoMapa decodifica un valor crudo segun el tipo.
func DecodificarTipoMapa(b []byte, tipo TipoMapa) float64 {
	switch tipo {
	case TipoMapaBosch8:
		return float64(b[0])
	case TipoMapaBosch16, TipoMapaTemic, TipoMapaSiemens:
		return float64(binary.BigEndian.Uint16(b[:2]))
	case TipoMapaBoschII, TipoMapaBoschIII, TipoMapaBoschIV:
		return float64(int16(binary.BigEndian.Uint16(b[:2])))
	case TipoMapaFloat:
		return float64(math.Float32frombits(binary.BigEndian.Uint32(b[:4])))
	default:
		return 0
	}
}

// LeerMapaPropietario lee filas*columnas valores desde direccion con el tipo indicado.
func LeerMapaPropietario(img *MemoryImage, direccion uint64, filas, columnas int, tipo TipoMapa) (*LecturaMapa, bool) {
	ancho := tipo.Ancho()
	if filas < 0 || columnas < 0 {
		return nil, false
	}
	total := filas * columnas
	if filas > 0 && total/filas != columnas {
		return nil, false
	}
	bytes, err := img.Read(direccion, total*ancho)
	if err != nil {
		return nil, false
	}
	valores := make([]float64, total)
	for i := 0; i < total; i++ {
		valores[i] = DecodificarTipoMapa(bytes[i*ancho:(i+1)*ancho], tipo)
	}
	return &LecturaMapa{
		Valores: valores,
		Ancho:   ancho,
		Tipo:    tipo,
	}, true
}
