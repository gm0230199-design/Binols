package binols

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"hash/crc32"
	"math"
	"os"
	"sort"
	"strconv"
	"strings"
)

// EntradaHistorial registra un cambio reversible (Undo / Redo) sobre un rango de bytes.
type EntradaHistorial struct {
	Operacion string `json:"operacion"`
	Direccion uint64 `json:"direccion"`
	AntesHex  string `json:"antes_hex"`
	DespuesHex string `json:"despues_hex"`
}

// HistorialEdicion mantiene pilas de undo y redo serializables en JSON.
type HistorialEdicion struct {
	Undo []EntradaHistorial `json:"undo"`
	Redo []EntradaHistorial `json:"redo"`
}

// CargarHistorial lee un fichero JSON de historial (devuelve vacio si no existe).
func CargarHistorial(ruta string) (*HistorialEdicion, error) {
	b, err := os.ReadFile(ruta)
	if err != nil {
		if os.IsNotExist(err) {
			return &HistorialEdicion{}, nil
		}
		return nil, err
	}
	var h HistorialEdicion
	if err := json.Unmarshal(b, &h); err != nil {
		return nil, err
	}
	return &h, nil
}

// GuardarHistorial escribe el historial en formato JSON determinista.
func GuardarHistorial(ruta string, h *HistorialEdicion) error {
	b, err := json.MarshalIndent(h, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(ruta, append(b, '\n'), 0644)
}

// RegistrarCambio anade una entrada a la pila Undo y limpia Redo.
func (h *HistorialEdicion) RegistrarCambio(op string, dir uint64, antes, despues []byte) {
	h.Undo = append(h.Undo, EntradaHistorial{
		Operacion:  op,
		Direccion:  dir,
		AntesHex:   hex.EncodeToString(antes),
		DespuesHex: hex.EncodeToString(despues),
	})
	h.Redo = nil
}

// AplicarUndo revierte la ultima entrada del historial sobre la imagen.
func (h *HistorialEdicion) AplicarUndo(img *MemoryImage) (EntradaHistorial, error) {
	if len(h.Undo) == 0 {
		return EntradaHistorial{}, fmt.Errorf("no hay cambios para deshacer")
	}
	last := h.Undo[len(h.Undo)-1]
	antes, err := hex.DecodeString(last.AntesHex)
	if err != nil {
		return EntradaHistorial{}, err
	}
	if err := img.Write(last.Direccion, antes); err != nil {
		return EntradaHistorial{}, err
	}
	h.Undo = h.Undo[:len(h.Undo)-1]
	h.Redo = append(h.Redo, last)
	return last, nil
}

// AplicarRedo reaplica la ultima entrada deshecha sobre la imagen.
func (h *HistorialEdicion) AplicarRedo(img *MemoryImage) (EntradaHistorial, error) {
	if len(h.Redo) == 0 {
		return EntradaHistorial{}, fmt.Errorf("no hay cambios para rehacer")
	}
	last := h.Redo[len(h.Redo)-1]
	despues, err := hex.DecodeString(last.DespuesHex)
	if err != nil {
		return EntradaHistorial{}, err
	}
	if err := img.Write(last.Direccion, despues); err != nil {
		return EntradaHistorial{}, err
	}
	h.Redo = h.Redo[:len(h.Redo)-1]
	h.Undo = append(h.Undo, last)
	return last, nil
}

// FormatearCArray genera una declaracion C valida para un bloque de bytes.
func FormatearCArray(nombre string, tipo string, datos []byte, bigEndian bool) (string, error) {
	if nombre == "" {
		nombre = "bloque_ecu"
	}
	var sb strings.Builder
	switch strings.ToLower(tipo) {
	case "", "uint8", "u8", "byte":
		fmt.Fprintf(&sb, "const uint8_t %s[%d] = {\n", nombre, len(datos))
		for i, b := range datos {
			if i%16 == 0 {
				sb.WriteString("    ")
			}
			fmt.Fprintf(&sb, "0x%02X", b)
			if i+1 < len(datos) {
				sb.WriteString(", ")
			}
			if (i+1)%16 == 0 || i+1 == len(datos) {
				sb.WriteString("\n")
			}
		}
		sb.WriteString("};\n")
		return sb.String(), nil
	case "uint16", "u16", "int16", "s16":
		if len(datos)%2 != 0 {
			return "", fmt.Errorf("longitud %d no es multiplo de 2 para %s", len(datos), tipo)
		}
		n := len(datos) / 2
		cTipo := "uint16_t"
		signed := strings.HasPrefix(strings.ToLower(tipo), "int") || strings.HasPrefix(strings.ToLower(tipo), "s")
		if signed {
			cTipo = "int16_t"
		}
		fmt.Fprintf(&sb, "const %s %s[%d] = {\n", cTipo, nombre, n)
		for i := 0; i < n; i++ {
			if i%8 == 0 {
				sb.WriteString("    ")
			}
			var u uint16
			if bigEndian {
				u = binary.BigEndian.Uint16(datos[2*i : 2*i+2])
			} else {
				u = binary.LittleEndian.Uint16(datos[2*i : 2*i+2])
			}
			if signed {
				fmt.Fprintf(&sb, "%d", int16(u))
			} else {
				fmt.Fprintf(&sb, "0x%04X", u)
			}
			if i+1 < n {
				sb.WriteString(", ")
			}
			if (i+1)%8 == 0 || i+1 == n {
				sb.WriteString("\n")
			}
		}
		sb.WriteString("};\n")
		return sb.String(), nil
	default:
		return "", fmt.Errorf("tipo C-array no soportado: %s (usa uint8|uint16|int16)", tipo)
	}
}

// FirmaHexdump representa la firma determinista de un rango de memoria.
type FirmaHexdump struct {
	Inicio uint64 `json:"inicio"`
	Fin    uint64 `json:"fin"`
	Bytes  int    `json:"bytes"`
	CRC32  string `json:"crc32"`
	SHA256 string `json:"sha256"`
}

// FirmarRangoHex calcula CRC32 y SHA-256 sobre un rango de la imagen.
func FirmarRangoHex(img *MemoryImage, inicio uint64, longitud int) (FirmaHexdump, error) {
	if longitud <= 0 {
		return FirmaHexdump{}, fmt.Errorf("longitud debe ser > 0")
	}
	datos, err := img.Read(inicio, longitud)
	if err != nil {
		return FirmaHexdump{}, err
	}
	sum := sha256.Sum256(datos)
	c32 := crc32.ChecksumIEEE(datos)
	return FirmaHexdump{
		Inicio: inicio,
		Fin:    inicio + uint64(longitud) - 1,
		Bytes:  longitud,
		CRC32:  fmt.Sprintf("0x%08X", c32),
		SHA256: hex.EncodeToString(sum[:]),
	}, nil
}

func leerCeldaNum(datos []byte, idx int, fmtTipo ValueFormat, bigEndian bool) float64 {
	sz := fmtTipo.Tamano()
	off := idx * sz
	switch fmtTipo {
	case FormatUByte:
		return float64(datos[off])
	case FormatSByte:
		return float64(int8(datos[off]))
	case FormatUWord:
		if bigEndian {
			return float64(binary.BigEndian.Uint16(datos[off : off+2]))
		}
		return float64(binary.LittleEndian.Uint16(datos[off : off+2]))
	case FormatSWord:
		if bigEndian {
			return float64(int16(binary.BigEndian.Uint16(datos[off : off+2])))
		}
		return float64(int16(binary.LittleEndian.Uint16(datos[off : off+2])))
	case FormatULong:
		if bigEndian {
			return float64(binary.BigEndian.Uint32(datos[off : off+4]))
		}
		return float64(binary.LittleEndian.Uint32(datos[off : off+4]))
	case FormatSLong:
		if bigEndian {
			return float64(int32(binary.BigEndian.Uint32(datos[off : off+4])))
		}
		return float64(int32(binary.LittleEndian.Uint32(datos[off : off+4])))
	case FormatFloat:
		var u uint32
		if bigEndian {
			u = binary.BigEndian.Uint32(datos[off : off+4])
		} else {
			u = binary.LittleEndian.Uint32(datos[off : off+4])
		}
		return float64(math.Float32frombits(u))
	default:
		return float64(datos[off])
	}
}

func escribirCeldaNum(datos []byte, idx int, fmtTipo ValueFormat, bigEndian bool, v float64) {
	sz := fmtTipo.Tamano()
	off := idx * sz
	switch fmtTipo {
	case FormatUByte:
		datos[off] = byte(math.Round(clampF(v, 0, 255)))
	case FormatSByte:
		datos[off] = byte(int8(math.Round(clampF(v, -128, 127))))
	case FormatUWord:
		u := uint16(math.Round(clampF(v, 0, 65535)))
		if bigEndian {
			binary.BigEndian.PutUint16(datos[off:off+2], u)
		} else {
			binary.LittleEndian.PutUint16(datos[off:off+2], u)
		}
	case FormatSWord:
		u := uint16(int16(math.Round(clampF(v, -32768, 32767))))
		if bigEndian {
			binary.BigEndian.PutUint16(datos[off:off+2], u)
		} else {
			binary.LittleEndian.PutUint16(datos[off:off+2], u)
		}
	case FormatULong:
		u := uint32(math.Round(clampF(v, 0, 4294967295)))
		if bigEndian {
			binary.BigEndian.PutUint32(datos[off:off+4], u)
		} else {
			binary.LittleEndian.PutUint32(datos[off:off+4], u)
		}
	case FormatSLong:
		u := uint32(int32(math.Round(clampF(v, -2147483648, 2147483647))))
		if bigEndian {
			binary.BigEndian.PutUint32(datos[off:off+4], u)
		} else {
			binary.LittleEndian.PutUint32(datos[off:off+4], u)
		}
	case FormatFloat:
		u := math.Float32bits(float32(v))
		if bigEndian {
			binary.BigEndian.PutUint32(datos[off:off+4], u)
		} else {
			binary.LittleEndian.PutUint32(datos[off:off+4], u)
		}
	}
}

func clampF(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// ParseTipoNumericoCLI analiza nombres de tipos numericos de CLI (incluye alias uint8/u8/int16/s16/...).
func ParseTipoNumericoCLI(s string) (ValueFormat, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "ubyte", "byte", "uint8", "u8":
		return FormatUByte, nil
	case "sbyte", "int8", "i8", "s8":
		return FormatSByte, nil
	case "uword", "uint16", "u16", "word":
		return FormatUWord, nil
	case "sword", "int16", "i16", "s16":
		return FormatSWord, nil
	case "ulong", "uint32", "u32", "dword":
		return FormatULong, nil
	case "slong", "int32", "i32", "s32":
		return FormatSLong, nil
	case "float", "float32", "f32", "float32_ieee":
		return FormatFloat, nil
	default:
		return FormatOtro, fmt.Errorf("tipo numerico no soportado '%s' (usa ubyte|uint8|sbyte|int8|uword|uint16|sword|int16|ulong|uint32|slong|int32|float)", s)
	}
}

// LimitarYRedondear aplica redondeo opcional a paso y acotado [minV, maxV] a N celdas.
func LimitarYRedondear(img *MemoryImage, dir uint64, count int, fmtTipo ValueFormat, bigEndian bool, minV, maxV, paso float64) ([]byte, []byte, int, error) {
	if fmtTipo == FormatOtro || fmtTipo == FormatAscii || fmtTipo == FormatU64 || fmtTipo == FormatS64 || fmtTipo == FormatDouble {
		return nil, nil, 0, fmt.Errorf("tipo numerico no soportado: %s", fmtTipo.Nombre())
	}
	if count <= 0 {
		return nil, nil, 0, fmt.Errorf("count debe ser > 0")
	}
	if minV > maxV {
		return nil, nil, 0, fmt.Errorf("min (%v) > max (%v)", minV, maxV)
	}
	nbytes := count * fmtTipo.Tamano()
	antes, err := img.Read(dir, nbytes)
	if err != nil {
		return nil, nil, 0, err
	}
	despues := append([]byte(nil), antes...)
	mod := 0
	for i := 0; i < count; i++ {
		orig := leerCeldaNum(antes, i, fmtTipo, bigEndian)
		v := orig
		if paso > 0 {
			v = math.Round(v/paso) * paso
		}
		v = clampF(v, minV, maxV)
		escribirCeldaNum(despues, i, fmtTipo, bigEndian, v)
		if leerCeldaNum(despues, i, fmtTipo, bigEndian) != orig {
			mod++
		}
	}
	if err := img.Write(dir, despues); err != nil {
		return nil, nil, 0, err
	}
	return antes, despues, mod, nil
}

// InterpolarMapa aplica interpolacion lineal (x o y) o bilineal (xy) entre bordes del mapa.
func InterpolarMapa(img *MemoryImage, dir uint64, filas, cols int, fmtTipo ValueFormat, bigEndian bool, eje string) ([]byte, []byte, error) {
	if fmtTipo == FormatOtro || fmtTipo == FormatAscii || fmtTipo == FormatU64 || fmtTipo == FormatS64 || fmtTipo == FormatDouble {
		return nil, nil, fmt.Errorf("tipo numerico no soportado: %s", fmtTipo.Nombre())
	}
	if filas <= 0 || cols <= 0 {
		return nil, nil, fmt.Errorf("filas y cols deben ser > 0")
	}
	nbytes := filas * cols * fmtTipo.Tamano()
	antes, err := img.Read(dir, nbytes)
	if err != nil {
		return nil, nil, err
	}
	despues := append([]byte(nil), antes...)
	switch strings.ToLower(eje) {
	case "x":
		if cols < 2 {
			return antes, despues, nil
		}
		for r := 0; r < filas; r++ {
			v0 := leerCeldaNum(antes, r*cols, fmtTipo, bigEndian)
			v1 := leerCeldaNum(antes, r*cols+(cols-1), fmtTipo, bigEndian)
			for c := 1; c < cols-1; c++ {
				t := float64(c) / float64(cols-1)
				escribirCeldaNum(despues, r*cols+c, fmtTipo, bigEndian, v0+(v1-v0)*t)
			}
		}
	case "y":
		if filas < 2 {
			return antes, despues, nil
		}
		for c := 0; c < cols; c++ {
			v0 := leerCeldaNum(antes, c, fmtTipo, bigEndian)
			v1 := leerCeldaNum(antes, (filas-1)*cols+c, fmtTipo, bigEndian)
			for r := 1; r < filas-1; r++ {
				t := float64(r) / float64(filas-1)
				escribirCeldaNum(despues, r*cols+c, fmtTipo, bigEndian, v0+(v1-v0)*t)
			}
		}
	case "", "xy":
		if filas < 2 || cols < 2 {
			return antes, despues, nil
		}
		q00 := leerCeldaNum(antes, 0, fmtTipo, bigEndian)
		q10 := leerCeldaNum(antes, cols-1, fmtTipo, bigEndian)
		q01 := leerCeldaNum(antes, (filas-1)*cols, fmtTipo, bigEndian)
		q11 := leerCeldaNum(antes, (filas-1)*cols+(cols-1), fmtTipo, bigEndian)
		for r := 0; r < filas; r++ {
			ty := float64(r) / float64(filas-1)
			for c := 0; c < cols; c++ {
				tx := float64(c) / float64(cols-1)
				top := q00 + (q10-q00)*tx
				bot := q01 + (q11-q01)*tx
				escribirCeldaNum(despues, r*cols+c, fmtTipo, bigEndian, top+(bot-top)*ty)
			}
		}
	default:
		return nil, nil, fmt.Errorf("eje invalido '%s' (usa x|y|xy)", eje)
	}
	if err := img.Write(dir, despues); err != nil {
		return nil, nil, err
	}
	return antes, despues, nil
}

// QuitarFilaOColumna elimina una fila o columna desplazando el resto y rellenando el borde.
func QuitarFilaOColumna(img *MemoryImage, dir uint64, filas, cols int, fmtTipo ValueFormat, bigEndian bool, fila, col int, relleno float64) ([]byte, []byte, error) {
	if fmtTipo == FormatOtro || fmtTipo == FormatAscii || fmtTipo == FormatU64 || fmtTipo == FormatS64 || fmtTipo == FormatDouble {
		return nil, nil, fmt.Errorf("tipo numerico no soportado: %s", fmtTipo.Nombre())
	}
	if filas <= 0 || cols <= 0 {
		return nil, nil, fmt.Errorf("filas y cols deben ser > 0")
	}
	nbytes := filas * cols * fmtTipo.Tamano()
	antes, err := img.Read(dir, nbytes)
	if err != nil {
		return nil, nil, err
	}
	despues := append([]byte(nil), antes...)
	if fila >= 0 {
		if fila >= filas {
			return nil, nil, fmt.Errorf("fila %d fuera de rango (0..%d)", fila, filas-1)
		}
		for r := fila; r < filas-1; r++ {
			for c := 0; c < cols; c++ {
				v := leerCeldaNum(antes, (r+1)*cols+c, fmtTipo, bigEndian)
				escribirCeldaNum(despues, r*cols+c, fmtTipo, bigEndian, v)
			}
		}
		for c := 0; c < cols; c++ {
			escribirCeldaNum(despues, (filas-1)*cols+c, fmtTipo, bigEndian, relleno)
		}
	} else if col >= 0 {
		if col >= cols {
			return nil, nil, fmt.Errorf("columna %d fuera de rango (0..%d)", col, cols-1)
		}
		for r := 0; r < filas; r++ {
			for c := col; c < cols-1; c++ {
				v := leerCeldaNum(antes, r*cols+(c+1), fmtTipo, bigEndian)
				escribirCeldaNum(despues, r*cols+c, fmtTipo, bigEndian, v)
			}
			escribirCeldaNum(despues, r*cols+(cols-1), fmtTipo, bigEndian, relleno)
		}
	} else {
		return nil, nil, fmt.Errorf("debe indicar --fila N o --col N")
	}
	if err := img.Write(dir, despues); err != nil {
		return nil, nil, err
	}
	return antes, despues, nil
}

// PropiedadesProyecto serializa los metadatos del proyecto (Export/Import Projekteigenschaften).
type PropiedadesProyecto struct {
	Nombre          string            `json:"nombre"`
	NumSegmentos    int               `json:"num_segmentos"`
	NumMapas        int               `json:"num_mapas"`
	NumCaracterist  int               `json:"num_caracteristicas"`
	NumEjes         int               `json:"num_ejes"`
	BinarioBytes    int               `json:"binario_bytes,omitempty"`
	BinarioSHA256   string            `json:"binario_sha256,omitempty"`
	Atributos       map[string]string `json:"atributos,omitempty"`
}

// ExtraerPropiedadesProyecto construye PropiedadesProyecto desde un Ecu y opcionalmente una imagen.
func ExtraerPropiedadesProyecto(ecu *Ecu, img *MemoryImage) PropiedadesProyecto {
	p := PropiedadesProyecto{
		Nombre:         ecu.Nombre,
		NumSegmentos:   len(ecu.Segmentos),
		NumMapas:       len(ecu.Mapas),
		NumCaracterist: len(ecu.Caracteristicas),
		NumEjes:        len(ecu.Ejes),
		Atributos:      map[string]string{"origen": "binols"},
	}
	if img != nil {
		raw := img.ABin()
		sum := sha256.Sum256(raw)
		p.BinarioBytes = len(raw)
		p.BinarioSHA256 = hex.EncodeToString(sum[:])
	}
	return p
}

// EntradaKFActualizada representa el cruce de una fila CSV contra el A2L.
type EntradaKFActualizada struct {
	Nombre        string `json:"nombre"`
	Estado        string `json:"estado"` // "actualizada" | "nueva" | "sin_cambio"
	DireccionHex  string `json:"direccion_hex,omitempty"`
	Unidad        string `json:"unidad,omitempty"`
	Descripcion   string `json:"descripcion,omitempty"`
}

// ActualizarKFDesdeCSV cruza un CSV (nombre,direccion,unidad,descripcion) contra las caracteristicas del A2L.
func ActualizarKFDesdeCSV(ecu *Ecu, csvTexto string) ([]EntradaKFActualizada, error) {
	r := csv.NewReader(strings.NewReader(csvTexto))
	r.FieldsPerRecord = -1
	rows, err := r.ReadAll()
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, fmt.Errorf("CSV vacio")
	}
	start := 0
	if len(rows[0]) > 0 && (strings.EqualFold(strings.TrimSpace(rows[0][0]), "nombre") || strings.EqualFold(strings.TrimSpace(rows[0][0]), "name")) {
		start = 1
	}
	var out []EntradaKFActualizada
	for i := start; i < len(rows); i++ {
		row := rows[i]
		if len(row) == 0 || strings.TrimSpace(row[0]) == "" {
			continue
		}
		nombre := strings.TrimSpace(row[0])
		dir := ""
		if len(row) > 1 {
			dir = strings.TrimSpace(row[1])
		}
		uni := ""
		if len(row) > 2 {
			uni = strings.TrimSpace(row[2])
		}
		desc := ""
		if len(row) > 3 {
			desc = strings.TrimSpace(row[3])
		}
		c := ecu.Characteristic(nombre)
		estado := "nueva"
		if c != nil {
			estado = "sin_cambio"
			if uni != "" && uni != c.Unit {
				estado = "actualizada"
			}
			if dir != "" {
				if addr, err := parseAddrHexDec(dir); err == nil {
					if c.Address == nil || *c.Address != addr {
						estado = "actualizada"
					}
					dir = fmt.Sprintf("0x%X", addr)
				}
			} else if c.Address != nil {
				dir = fmt.Sprintf("0x%X", *c.Address)
			}
		}
		out = append(out, EntradaKFActualizada{
			Nombre:       nombre,
			Estado:       estado,
			DireccionHex: dir,
			Unidad:       uni,
			Descripcion:  desc,
		})
	}
	return out, nil
}

// TraduccionMapa representa una entrada traducida del A2L (Kennfeldtexte ubersetzen).
type TraduccionMapa struct {
	Original  string `json:"original"`
	Traducido string `json:"traducido"`
	Cambiado  bool   `json:"cambiado"`
}

// TraducirTextosMapas aplica un diccionario (origen -> destino) sobre los nombres de caracteristicas del A2L.
func TraducirTextosMapas(ecu *Ecu, dic map[string]string) []TraduccionMapa {
	// Ordenar claves por longitud descendente para reemplazos deterministas
	claves := make([]string, 0, len(dic))
	for k := range dic {
		if k != "" {
			claves = append(claves, k)
		}
	}
	sort.Slice(claves, func(i, j int) bool {
		if len(claves[i]) != len(claves[j]) {
			return len(claves[i]) > len(claves[j])
		}
		return claves[i] < claves[j]
	})
	out := make([]TraduccionMapa, 0, len(ecu.Caracteristicas))
	for _, c := range ecu.Caracteristicas {
		t := c.Nombre
		for _, k := range claves {
			t = strings.ReplaceAll(t, k, dic[k])
		}
		out = append(out, TraduccionMapa{
			Original:  c.Nombre,
			Traducido: t,
			Cambiado:  t != c.Nombre,
		})
	}
	return out
}

func parseAddrHexDec(s string) (uint64, error) {
	t := strings.TrimSpace(s)
	if strings.HasPrefix(t, "0x") || strings.HasPrefix(t, "0X") {
		return strconv.ParseUint(t[2:], 16, 64)
	}
	return strconv.ParseUint(t, 10, 64)
}
