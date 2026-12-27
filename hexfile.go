package binols

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// HexErrorKind clasifica los errores de imagen de memoria.
type HexErrorKind int

const (
	HexErrLineaInvalida HexErrorKind = iota + 1
	HexErrChecksum
	HexErrRegistroDesconocido
	HexErrDireccionInvalida
	HexErrFueraDeImagen
)

// HexError representa un error al leer o escribir un fichero de imagen.
type HexError struct {
	Kind  HexErrorKind
	Linea int
	Texto string
	Tipo  byte
	Addr  uint64
}

func (e *HexError) Error() string {
	switch e.Kind {
	case HexErrLineaInvalida:
		return fmt.Sprintf("linea %d invalida: %s", e.Linea, e.Texto)
	case HexErrChecksum:
		return fmt.Sprintf("checksum incorrecto en la linea %d", e.Linea)
	case HexErrRegistroDesconocido:
		return fmt.Sprintf("tipo de registro %d desconocido en la linea %d", e.Tipo, e.Linea)
	case HexErrDireccionInvalida:
		return fmt.Sprintf("direccion fuera de rango: 0x%x", e.Addr)
	case HexErrFueraDeImagen:
		return fmt.Sprintf("la direccion 0x%x no esta en la imagen", e.Addr)
	default:
		return "error de imagen de memoria"
	}
}

// Segmento es un trozo contiguo de la imagen de memoria.
type Segmento struct {
	Inicio uint64
	Bytes  []byte
}

// Fin devuelve la direccion exclusiva final del segmento.
func (s *Segmento) Fin() uint64 {
	return s.Inicio + uint64(len(s.Bytes))
}

// OffsetDe devuelve el indice del byte en addr si esta dentro del segmento.
func (s *Segmento) OffsetDe(addr uint64) (int, bool) {
	if addr >= s.Inicio && addr < s.Fin() {
		return int(addr - s.Inicio), true
	}
	return 0, false
}

// MemoryImage representa una imagen de memoria de ECU como segmentos direccionados.
type MemoryImage struct {
	Segmentos []Segmento
}

// NuevaMemoryImage crea una imagen vacia.
func NuevaMemoryImage() *MemoryImage {
	return &MemoryImage{}
}

// TotalBytes devuelve el numero total de bytes en la imagen.
func (m *MemoryImage) TotalBytes() int {
	total := 0
	for i := range m.Segmentos {
		total += len(m.Segmentos[i].Bytes)
	}
	return total
}

// NumSegmentos devuelve el numero de segmentos.
func (m *MemoryImage) NumSegmentos() int {
	return len(m.Segmentos)
}

// Compactar ordena y fusiona segmentos contiguos o solapados.
func (m *MemoryImage) Compactar() {
	sort.SliceStable(m.Segmentos, func(i, j int) bool {
		return m.Segmentos[i].Inicio < m.Segmentos[j].Inicio
	})
	fuera := make([]Segmento, 0, len(m.Segmentos))
	for _, s := range m.Segmentos {
		if len(fuera) > 0 && s.Inicio <= fuera[len(fuera)-1].Fin() {
			prev := &fuera[len(fuera)-1]
			needed := int(prev.Fin() - s.Inicio)
			if len(s.Bytes) > needed {
				prev.Bytes = append(prev.Bytes, s.Bytes[needed:]...)
			}
		} else {
			fuera = append(fuera, s)
		}
	}
	m.Segmentos = fuera
}

// Byte devuelve el byte en addr si existe en la imagen.
func (m *MemoryImage) Byte(addr uint64) (byte, bool) {
	for i := range m.Segmentos {
		if off, ok := m.Segmentos[i].OffsetDe(addr); ok {
			return m.Segmentos[i].Bytes[off], true
		}
	}
	return 0, false
}

// SetByte escribe un byte sin ampliar nunca la imagen.
func (m *MemoryImage) SetByte(addr uint64, valor byte) error {
	for i := range m.Segmentos {
		if off, ok := m.Segmentos[i].OffsetDe(addr); ok {
			m.Segmentos[i].Bytes[off] = valor
			return nil
		}
	}
	return &HexError{Kind: HexErrFueraDeImagen, Addr: addr}
}

// Write escribe varios bytes seguidos sin ampliar la imagen.
func (m *MemoryImage) Write(addr uint64, datos []byte) error {
	for i, b := range datos {
		if err := m.SetByte(addr+uint64(i), b); err != nil {
			return err
		}
	}
	return nil
}

// SliceView devuelve una vista de solo lectura sin copia cuando el rango [addr, addr+n)
// cae íntegramente dentro de un único segmento contiguo de memoria.
func (m *MemoryImage) SliceView(addr uint64, n int) ([]byte, bool) {
	if n == 0 {
		return nil, true
	}
	for i := range m.Segmentos {
		s := &m.Segmentos[i]
		if addr >= s.Inicio && addr+uint64(n) <= s.Fin() {
			off := int(addr - s.Inicio)
			return s.Bytes[off : off+n], true
		}
	}
	return nil, false
}

// ReadInto lee len(buf) bytes consecutivos desde addr dentro de buf sin alocar.
func (m *MemoryImage) ReadInto(addr uint64, buf []byte) error {
	n := len(buf)
	if n == 0 {
		return nil
	}
	for i := range m.Segmentos {
		s := &m.Segmentos[i]
		if addr >= s.Inicio && addr+uint64(n) <= s.Fin() {
			off := int(addr - s.Inicio)
			copy(buf, s.Bytes[off:off+n])
			return nil
		}
	}
	for i := 0; i < n; i++ {
		b, ok := m.Byte(addr + uint64(i))
		if !ok {
			return &HexError{Kind: HexErrFueraDeImagen, Addr: addr + uint64(i)}
		}
		buf[i] = b
	}
	return nil
}

// Read lee n bytes consecutivos desde addr.
func (m *MemoryImage) Read(addr uint64, n int) ([]byte, error) {
	out := make([]byte, n)
	if err := m.ReadInto(addr, out); err != nil {
		return nil, err
	}
	return out, nil
}

// DesdeBin carga un binario plano desde base.
func DesdeBin(datos []byte, base uint64) *MemoryImage {
	img := NuevaMemoryImage()
	if len(datos) > 0 {
		copia := make([]byte, len(datos))
		copy(copia, datos)
		img.Segmentos = append(img.Segmentos, Segmento{
			Inicio: base,
			Bytes:  copia,
		})
	}
	return img
}

// ABin serializa la imagen como binario plano.
func (m *MemoryImage) ABin() []byte {
	out := make([]byte, 0, m.TotalBytes())
	for i := range m.Segmentos {
		out = append(out, m.Segmentos[i].Bytes...)
	}
	return out
}

func splitRustLines(texto string) []string {
	if texto == "" {
		return nil
	}
	raw := strings.Split(texto, "\n")
	if strings.HasSuffix(texto, "\n") {
		raw = raw[:len(raw)-1]
	}
	for i, l := range raw {
		raw[i] = strings.TrimSuffix(l, "\r")
	}
	return raw
}

// DesdeIntelHex analiza un fichero Intel HEX.
func DesdeIntelHex(texto string) (*MemoryImage, error) {
	img := NuevaMemoryImage()
	var base uint64
	var segmentos []Segmento
	var actual *Segmento

	for n, linea := range splitRustLines(texto) {
		l := strings.TrimSpace(linea)
		if l == "" {
			continue
		}
		if !strings.HasPrefix(l, ":") {
			return nil, &HexError{Kind: HexErrLineaInvalida, Linea: n + 1, Texto: l}
		}
		bytes, ok := parseHexBytes(l[1:])
		if !ok || len(bytes) < 5 {
			return nil, &HexError{Kind: HexErrLineaInvalida, Linea: n + 1, Texto: l}
		}
		cuenta := int(bytes[0])
		if len(bytes) != cuenta+5 {
			return nil, &HexError{Kind: HexErrLineaInvalida, Linea: n + 1, Texto: l}
		}
		var suma byte
		for _, b := range bytes[:len(bytes)-1] {
			suma += b
		}
		esperado := byte(0) - suma
		if bytes[len(bytes)-1] != esperado {
			return nil, &HexError{Kind: HexErrChecksum, Linea: n + 1}
		}
		tipo := bytes[3]
		addr := (uint64(bytes[1]) << 8) | uint64(bytes[2])
		switch tipo {
		case 0x00:
			datos := bytes[4 : 4+cuenta]
			abs := base + addr
			if actual != nil && actual.Fin() == abs {
				actual.Bytes = append(actual.Bytes, datos...)
			} else {
				if actual != nil {
					segmentos = append(segmentos, *actual)
				}
				copia := make([]byte, len(datos))
				copy(copia, datos)
				actual = &Segmento{Inicio: abs, Bytes: copia}
			}
		case 0x01:
			if actual != nil {
				segmentos = append(segmentos, *actual)
				actual = nil
			}
		case 0x02:
			if actual != nil {
				segmentos = append(segmentos, *actual)
				actual = nil
			}
			base = ((uint64(bytes[4]) << 8) | uint64(bytes[5])) << 4
		case 0x04:
			if actual != nil {
				segmentos = append(segmentos, *actual)
				actual = nil
			}
			base = ((uint64(bytes[4]) << 8) | uint64(bytes[5])) << 16
		case 0x03, 0x05:
			// ignorados
		default:
			return nil, &HexError{Kind: HexErrRegistroDesconocido, Linea: n + 1, Tipo: tipo}
		}
	}
	if actual != nil {
		segmentos = append(segmentos, *actual)
	}
	img.Segmentos = segmentos
	img.Compactar()
	return img, nil
}

// AIntelHex serializa la imagen en formato Intel HEX (registros 00/01/04).
func (m *MemoryImage) AIntelHex() string {
	var out strings.Builder
	var base uint64
	primero := true
	for i := range m.Segmentos {
		seg := &m.Segmentos[i]
		for off := 0; off < len(seg.Bytes); off += 16 {
			end := off + 16
			if end > len(seg.Bytes) {
				end = len(seg.Bytes)
			}
			chunk := seg.Bytes[off:end]
			addr := seg.Inicio + uint64(off)
			if !primero && (addr>>16) != (base>>16) {
				out.WriteString(registroExt(0x04, uint16(addr>>16)))
				base = addr &^ 0xFFFF
			} else if primero {
				out.WriteString(registroExt(0x04, uint16(addr>>16)))
				base = addr &^ 0xFFFF
				primero = false
			}
			out.WriteString(registroDatos(0x00, uint16(addr&0xFFFF), chunk))
		}
	}
	out.WriteString(registroExt(0x01, 0))
	return out.String()
}

// DesdeSRecord analiza un fichero Motorola S-record (S0/S1/S2/S3/S5..S9).
func DesdeSRecord(texto string) (*MemoryImage, error) {
	img := NuevaMemoryImage()
	var segmentos []Segmento

	for n, linea := range splitRustLines(texto) {
		l := strings.TrimSpace(linea)
		if l == "" {
			continue
		}
		if !strings.HasPrefix(l, "S") || len(l) < 4 {
			return nil, &HexError{Kind: HexErrLineaInvalida, Linea: n + 1, Texto: l}
		}
		if l[1] < '0' || l[1] > '9' {
			return nil, &HexError{Kind: HexErrLineaInvalida, Linea: n + 1, Texto: l}
		}
		tipo := l[1] - '0'
		bytes, ok := parseHexBytes(l[2:])
		if !ok || len(bytes) < 2 {
			return nil, &HexError{Kind: HexErrLineaInvalida, Linea: n + 1, Texto: l}
		}
		cuenta := int(bytes[0])
		if len(bytes) != cuenta+1 {
			return nil, &HexError{Kind: HexErrLineaInvalida, Linea: n + 1, Texto: l}
		}
		var suma byte
		for _, b := range bytes[:len(bytes)-1] {
			suma += b
		}
		esperado := byte(0xFF) - suma
		if bytes[len(bytes)-1] != esperado {
			return nil, &HexError{Kind: HexErrChecksum, Linea: n + 1}
		}
		nDir := 0
		switch tipo {
		case 1:
			nDir = 2
		case 2:
			nDir = 3
		case 3:
			nDir = 4
		default:
			nDir = 0
		}
		if nDir == 0 {
			continue
		}
		if 1+nDir > len(bytes)-1 {
			return nil, &HexError{Kind: HexErrLineaInvalida, Linea: n + 1, Texto: l}
		}
		var addr uint64
		for _, b := range bytes[1 : 1+nDir] {
			addr = (addr << 8) | uint64(b)
		}
		datos := bytes[1+nDir : len(bytes)-1]
		if len(datos) > 0 {
			copia := make([]byte, len(datos))
			copy(copia, datos)
			segmentos = append(segmentos, Segmento{
				Inicio: addr,
				Bytes:  copia,
			})
		}
	}
	img.Segmentos = segmentos
	img.Compactar()
	return img, nil
}

// ASRecord serializa la imagen en formato Motorola S-record (S0 / S1-S2-S3 / S5).
func (m *MemoryImage) ASRecord() string {
	var out strings.Builder
	out.WriteString(sRecord(0x00, nil, 0))
	var nRegistros uint32
	for i := range m.Segmentos {
		seg := &m.Segmentos[i]
		for off := 0; off < len(seg.Bytes); off += 16 {
			end := off + 16
			if end > len(seg.Bytes) {
				end = len(seg.Bytes)
			}
			chunk := seg.Bytes[off:end]
			out.WriteString(sRecordDatos(chunk, seg.Inicio+uint64(off)))
			nRegistros++
		}
	}
	out.WriteString(sRecord(0x05, nil, uint64(nRegistros)))
	return out.String()
}

func registroExt(tipo byte, valor uint16) string {
	var v []byte
	if tipo == 0x04 {
		v = []byte{2, 0, 0, 0x04, byte(valor >> 8), byte(valor)}
	} else {
		v = []byte{0, 0, 0, tipo}
	}
	var suma byte
	for _, b := range v {
		suma += b
	}
	v = append(v, byte(0)-suma)
	return fmt.Sprintf(":%s\n", toHexUpper(v))
}

func registroDatos(tipo byte, addr uint16, datos []byte) string {
	v := make([]byte, 0, 4+len(datos)+1)
	v = append(v, byte(len(datos)), byte(addr>>8), byte(addr), tipo)
	v = append(v, datos...)
	var suma byte
	for _, b := range v {
		suma += b
	}
	v = append(v, byte(0)-suma)
	return fmt.Sprintf(":%s\n", toHexUpper(v))
}

func sRecord(tipo byte, datos []byte, addr uint64) string {
	nDir := 2
	switch tipo {
	case 0x02, 0x06, 0x08:
		nDir = 3
	case 0x03, 0x07:
		nDir = 4
	}
	v := make([]byte, 0, nDir+len(datos))
	for i := nDir - 1; i >= 0; i-- {
		v = append(v, byte((addr>>(8*uint(i)))&0xFF))
	}
	v = append(v, datos...)
	count := len(v) + 1
	cab := make([]byte, 0, 1+len(v)+1)
	cab = append(cab, byte(count))
	cab = append(cab, v...)
	var suma byte
	for _, b := range cab {
		suma += b
	}
	cab = append(cab, byte(0xFF)-suma)
	return fmt.Sprintf("S%d%s\n", tipo, toHexUpper(cab))
}

func sRecordDatos(datos []byte, addr uint64) string {
	var tipo byte
	switch {
	case addr <= 0xFFFF:
		tipo = 0x01
	case addr <= 0xFFFFFF:
		tipo = 0x02
	default:
		tipo = 0x03
	}
	return sRecord(tipo, datos, addr)
}

func toHexUpper(b []byte) string {
	const digits = "0123456789ABCDEF"
	out := make([]byte, len(b)*2)
	for i, x := range b {
		out[i*2] = digits[x>>4]
		out[i*2+1] = digits[x&0x0F]
	}
	return string(out)
}

func parseHexBytes(s string) ([]byte, bool) {
	if len(s)%2 != 0 {
		return nil, false
	}
	out := make([]byte, len(s)/2)
	for i := 0; i < len(s); i += 2 {
		v, err := strconv.ParseUint(s[i:i+2], 16, 8)
		if err != nil {
			return nil, false
		}
		out[i/2] = byte(v)
	}
	return out, true
}
