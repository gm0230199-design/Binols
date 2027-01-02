package binols

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"
)

// PropietarioErrorKind clasifica los errores al leer formatos propietarios (.olc, .kp, .pep).
type PropietarioErrorKind int

const (
	PropErrVacio PropietarioErrorKind = iota + 1
	PropErrCabeceraInvalida
	PropErrTruncado
	PropErrLongitudInvalida
)

// PropietarioError representa un error al leer un formato propietario de WinOLS.
type PropietarioError struct {
	Kind    PropietarioErrorKind
	Mensaje string
}

func (e *PropietarioError) Error() string {
	switch e.Kind {
	case PropErrVacio:
		return "el fichero esta vacio"
	case PropErrCabeceraInvalida:
		return fmt.Sprintf("cabecera invalida: %s", e.Mensaje)
	case PropErrTruncado:
		return fmt.Sprintf("fichero truncado: %s", e.Mensaje)
	case PropErrLongitudInvalida:
		return fmt.Sprintf("longitud incoherente: %s", e.Mensaje)
	default:
		return "error de formato propietario"
	}
}

// textoLossy imita String::from_utf8_lossy de Rust.
func textoLossy(b []byte) string {
	if utf8.Valid(b) {
		return string(b)
	}
	var sb strings.Builder
	sb.Grow(len(b))
	for len(b) > 0 {
		r, size := utf8.DecodeRune(b)
		if r == utf8.RuneError && size == 1 {
			sb.WriteRune('\uFFFD')
			b = b[1:]
		} else {
			sb.WriteRune(r)
			b = b[size:]
		}
	}
	return sb.String()
}

func textoSinNul(b []byte) string {
	fin := len(b)
	for fin > 0 && b[fin-1] == 0 {
		fin--
	}
	return DecodificarTextoWinOLS(b[:fin])
}

// --- .olc (descripcion de chip / adaptador de ECU) ---

// FamiliaChip representa la familia de chip deducida de un .olc.
type FamiliaChip int

const (
	FamiliaEprom27xx FamiliaChip = iota
	FamiliaFlashSiemens10_16
	FamiliaFlash27400_28f100
	FamiliaAmdAm29bl
	FamiliaLatcheprom87c5
	FamiliaSpezialbaustein87bc6
	FamiliaSpezialbausteinCc460
	FamiliaDesconocida
)

// Nombre devuelve el nombre corto de la familia.
func (f FamiliaChip) Nombre() string {
	switch f {
	case FamiliaEprom27xx:
		return "EPROM 27xx"
	case FamiliaFlashSiemens10_16:
		return "Flash Siemens 10/16"
	case FamiliaFlash27400_28f100:
		return "Flash 27400 / 28F100"
	case FamiliaAmdAm29bl:
		return "AMD Am29BL"
	case FamiliaLatcheprom87c5:
		return "Latcheprom 87C5"
	case FamiliaSpezialbaustein87bc6:
		return "Spezialbaustein 87BC6"
	case FamiliaSpezialbausteinCc460:
		return "Spezialbaustein CC460"
	default:
		return "desconocida"
	}
}

func (f FamiliaChip) String() string { return f.Nombre() }

// DetectarFamiliaChip deduce la familia a partir de la descripcion textual del .olc.
func DetectarFamiliaChip(descripcion string) FamiliaChip {
	prefijo := descripcion
	if idx := strings.IndexByte(descripcion, ':'); idx >= 0 {
		prefijo = descripcion[:idx]
	}
	prefijo = strings.TrimSpace(prefijo)
	if f, ok := familiaPorTexto(prefijo); ok {
		return f
	}
	if f, ok := familiaPorTexto(descripcion); ok {
		return f
	}
	return FamiliaDesconocida
}

func familiaPorTexto(texto string) (FamiliaChip, bool) {
	t := strings.ToLower(texto)
	switch {
	case strings.Contains(t, "latcheprom"):
		return FamiliaLatcheprom87c5, true
	case strings.Contains(t, "rom/flash"):
		return FamiliaFlash27400_28f100, true
	case strings.Contains(t, "am29bl"):
		return FamiliaAmdAm29bl, true
	case strings.Contains(t, "87bc6"):
		return FamiliaSpezialbaustein87bc6, true
	case strings.Contains(t, "cc460"):
		return FamiliaSpezialbausteinCc460, true
	case strings.Contains(t, "8 bit standard"):
		return FamiliaEprom27xx, true
	case strings.Contains(t, "16 bit standard"):
		return FamiliaFlashSiemens10_16, true
	default:
		return FamiliaDesconocida, false
	}
}

// Olc representa un fichero .olc de WinOLS.
type Olc struct {
	Descripcion string
	Familia     FamiliaChip
	Flags       [4]uint16
	Meta        map[byte]string
	Payload     []byte
}

// LeerOlc analiza un fichero .olc.
func LeerOlc(data []byte) (*Olc, error) {
	if len(data) == 0 {
		return nil, &PropietarioError{Kind: PropErrVacio}
	}
	finDesc := bytes.IndexByte(data, 0)
	if finDesc < 0 {
		return nil, &PropietarioError{Kind: PropErrTruncado, Mensaje: "descripcion del .olc sin NUL final"}
	}
	descripcion := textoLossy(data[:finDesc])
	p := finDesc + 1

	if p >= len(data) {
		return nil, &PropietarioError{Kind: PropErrTruncado, Mensaje: "falta la constante 0x09 de la cabecera del .olc"}
	}
	if data[p] != 0x09 {
		return nil, &PropietarioError{
			Kind:    PropErrCabeceraInvalida,
			Mensaje: fmt.Sprintf("constante de cabecera del .olc esperada 0x09, encontrada 0x%02X", data[p]),
		}
	}
	p++

	var flags [4]uint16
	for i := 0; i < 4; i++ {
		if p+2 > len(data) {
			return nil, &PropietarioError{Kind: PropErrTruncado, Mensaje: "faltan marcas en la cabecera del .olc"}
		}
		flags[i] = binary.BigEndian.Uint16(data[p : p+2])
		p += 2
	}

	if p+3 > len(data) {
		return nil, &PropietarioError{Kind: PropErrTruncado, Mensaje: "faltan constantes en la cabecera del .olc"}
	}
	if data[p] != 0x00 || data[p+1] != 0x00 || data[p+2] != 0x01 {
		return nil, &PropietarioError{Kind: PropErrCabeceraInvalida, Mensaje: "constantes de cabecera del .olc esperadas 00 00 01"}
	}
	p += 3

	meta := make(map[byte]string)
	for p+3 <= len(data) {
		letra := data[p]
		if letra < 'a' || letra > 'e' {
			break
		}
		if data[p+1] != 0x00 {
			return nil, &PropietarioError{
				Kind:    PropErrCabeceraInvalida,
				Mensaje: fmt.Sprintf("tabla de metadatos del .olc mal formada en la letra '%c'", letra),
			}
		}
		largo := int(data[p+2])
		p += 3
		if largo == 0 {
			meta[letra] = ""
			if letra == 'e' {
				break
			}
			continue
		}
		if p+largo > len(data) {
			return nil, &PropietarioError{
				Kind:    PropErrTruncado,
				Mensaje: fmt.Sprintf("registro '%c' del .olc truncado", letra),
			}
		}
		meta[letra] = textoLossy(data[p : p+largo-1])
		p += largo
		if letra == 'e' {
			break
		}
	}

	payload := make([]byte, len(data)-p)
	copy(payload, data[p:])

	return &Olc{
		Descripcion: descripcion,
		Familia:     DetectarFamiliaChip(descripcion),
		Flags:       flags,
		Meta:        meta,
		Payload:     payload,
	}, nil
}

// EscribirOlc serializa un .olc byte a byte.
func EscribirOlc(olc *Olc) []byte {
	out := make([]byte, 0, 64+len(olc.Payload))
	out = append(out, []byte(olc.Descripcion)...)
	out = append(out, 0, 0x09)
	for _, m := range olc.Flags {
		out = append(out, byte(m>>8), byte(m))
	}
	out = append(out, 0x00, 0x00, 0x01)

	for _, letra := range []byte{'a', 'b', 'c', 'd'} {
		val, ok := olc.Meta[letra]
		if !ok {
			continue
		}
		cuerpo := []byte(val)
		if len(cuerpo) > 254 {
			cuerpo = cuerpo[:254]
		}
		out = append(out, letra, 0x00, byte(len(cuerpo)+1))
		out = append(out, cuerpo...)
		out = append(out, 0)
	}
	out = append(out, 'e', 0x00, 0x00)
	out = append(out, olc.Payload...)
	return out
}

// ResumenOlc devuelve el resumen legible identico a Rust resumen_olc.
func ResumenOlc(olc *Olc) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "OLC: %s\n", olc.Descripcion)
	fmt.Fprintf(&sb, "Familia: %s\n", olc.Familia.Nombre())
	fmt.Fprintf(&sb, "Marcas: 0x%04X 0x%04X 0x%04X 0x%04X\n",
		olc.Flags[0], olc.Flags[1], olc.Flags[2], olc.Flags[3])
	sb.WriteString("Meta:\n")
	keys := make([]int, 0, len(olc.Meta))
	for k := range olc.Meta {
		keys = append(keys, int(k))
	}
	sort.Ints(keys)
	for _, k := range keys {
		fmt.Fprintf(&sb, "  %c: %s\n", byte(k), olc.Meta[byte(k)])
	}
	fmt.Fprintf(&sb, "Payload: %d bytes (opaco, codificacion propietaria)\n", len(olc.Payload))
	return sb.String()
}

// --- .kp (proyecto WinOLS serializado) ---

var magicKp = []byte("WinOLS File")

const (
	reservadoKp = 73
	maxCadenaKp = 4096
)

// Kp representa un proyecto WinOLS serializado (.kp).
type Kp struct {
	Flags   uint32
	Nombre  string
	Version string
	Cadenas []string
	Mapas   []string
	Cuerpo  []byte
	Raw     []byte
}

func bloqueReservadoCero(data []byte, pos int) bool {
	return bloqueReservadoCeroLen(data, pos, reservadoKp)
}

func bloqueReservadoCeroLen(data []byte, pos, n int) bool {
	if pos < 0 || n <= 0 || pos+n > len(data) {
		return false
	}
	for i := pos; i < pos+n; i++ {
		if data[i] != 0 {
			return false
		}
	}
	return true
}

func leerTextoCampoKp(data []byte, p *int, que string) (string, error) {
	if *p+4 > len(data) {
		return "", &PropietarioError{
			Kind:    PropErrTruncado,
			Mensaje: fmt.Sprintf("falta la longitud del %s en el .kp", que),
		}
	}
	largo := int(binary.LittleEndian.Uint32(data[*p : *p+4]))
	*p += 4
	if largo > len(data)-*p {
		return "", &PropietarioError{
			Kind:    PropErrLongitudInvalida,
			Mensaje: fmt.Sprintf("longitud del %s incoherente en el .kp: %d", que, largo),
		}
	}
	bruto := data[*p : *p+largo]
	*p += largo
	val := textoSinNul(bruto)
	if len(bruto) > 0 && bruto[len(bruto)-1] != 0 && *p < len(data) && data[*p] == 0 {
		*p++
	}
	return val, nil
}

func isASCIIGraphicOrSpace(b byte) bool {
	return b >= 0x20 && b <= 0x7E
}

func extraerCadenasKp(cuerpo []byte) []string {
	var cadenas []string
	for i := 0; i+4 <= len(cuerpo); {
		largo := int(binary.LittleEndian.Uint32(cuerpo[i : i+4]))
		if largo > 0 && largo <= maxCadenaKp && i+4+largo < len(cuerpo) {
			ini := i + 4
			fin := ini + largo
			ascii := true
			for j := ini; j < fin; j++ {
				if !isASCIIGraphicOrSpace(cuerpo[j]) {
					ascii = false
					break
				}
			}
			if ascii && cuerpo[fin] == 0 {
				cadenas = append(cadenas, textoLossy(cuerpo[ini:fin]))
				i = fin + 1
				continue
			}
		}
		i++
	}
	return cadenas
}

func esMapaNegocio(cadena string) bool {
	t := strings.TrimSpace(cadena)
	if strings.HasPrefix(t, `Map "`) {
		return false
	}
	if strings.HasPrefix(strings.ToLower(t), "intern") {
		return false
	}
	if t == "Hexdump" || t == "My maps" {
		return false
	}
	if t == "Passenger car" || t == "Engine" {
		return false
	}
	if t == "Original" || strings.HasPrefix(t, "Version ") {
		return false
	}
	return true
}

func mapasDeNegocio(cadenas []string) []string {
	var mapas []string
	vistos := make(map[string]bool)
	for _, c := range cadenas {
		if esMapaNegocio(c) && !vistos[c] {
			vistos[c] = true
			mapas = append(mapas, c)
		}
	}
	return mapas
}

// LeerKp analiza un fichero .kp.
func LeerKp(data []byte) (*Kp, error) {
	if len(data) == 0 {
		return nil, &PropietarioError{Kind: PropErrVacio}
	}
	if len(data) < 4 {
		return nil, &PropietarioError{Kind: PropErrTruncado, Mensaje: "cabecera del .kp incompleta"}
	}
	largoMagic := int(binary.LittleEndian.Uint32(data[:4]))
	if largoMagic != len(magicKp) {
		return nil, &PropietarioError{
			Kind:    PropErrCabeceraInvalida,
			Mensaje: fmt.Sprintf("longitud de magic inesperada en el .kp: %d", largoMagic),
		}
	}
	if len(data) < 4+len(magicKp) {
		return nil, &PropietarioError{Kind: PropErrTruncado, Mensaje: "magic del .kp incompleto"}
	}
	if !bytes.Equal(data[4:4+len(magicKp)], magicKp) {
		return nil, &PropietarioError{Kind: PropErrCabeceraInvalida, Mensaje: "el fichero no es un proyecto WinOLS (.kp)"}
	}

	pMarcas := 4 + len(magicKp)
	if pMarcas < len(data) && data[pMarcas] == 0 {
		pMarcas++
	}

	if pMarcas+4 > len(data) {
		return nil, &PropietarioError{Kind: PropErrTruncado, Mensaje: "faltan las marcas de la cabecera del .kp"}
	}
	flags := binary.LittleEndian.Uint32(data[pMarcas : pMarcas+4])

	pReservado := pMarcas + 4
	// En .kp v292 / v503 / v597 / v8xx hay 4 bytes extra (file length) antes del bloque reservado.
	// En WinOLS 5.0 (v859+, p.ej. MM10JA_DTC.kp), el NUL tras "WinOLS File" consume 1 byte del
	// relleno y el bloque de ceros mide 72 bytes (0x18..0x5F -> nombre en 0x60) en lugar de 73.
	resLen := reservadoKp
	if !bloqueReservadoCero(data, pReservado) {
		if bloqueReservadoCero(data, pReservado+4) {
			pReservado += 4
		} else if bloqueReservadoCeroLen(data, pReservado+4, reservadoKp-1) {
			pReservado += 4
			resLen = reservadoKp - 1
		}
	}
	if pReservado+resLen > len(data) {
		return nil, &PropietarioError{Kind: PropErrTruncado, Mensaje: "falta el bloque reservado de la cabecera del .kp"}
	}
	p := pReservado + resLen

	nombre, err := leerTextoCampoKp(data, &p, "nombre del proyecto")
	if err != nil {
		return nil, err
	}
	version, err := leerTextoCampoKp(data, &p, "version del proyecto")
	if err != nil {
		return nil, err
	}

	cuerpo := make([]byte, len(data)-p)
	copy(cuerpo, data[p:])
	rawCopy := make([]byte, len(data))
	copy(rawCopy, data)
	cadenas := extraerCadenasKp(cuerpo)
	mapas := mapasDeNegocio(cadenas)

	return &Kp{
		Flags:   flags,
		Nombre:  nombre,
		Version: version,
		Cadenas: cadenas,
		Mapas:   mapas,
		Cuerpo:  cuerpo,
		Raw:     rawCopy,
	}, nil
}

// EscribirKp serializa un .kp.
func EscribirKp(kp *Kp) []byte {
	var out []byte
	var buf4 [4]byte
	binary.LittleEndian.PutUint32(buf4[:], uint32(len(magicKp)))
	out = append(out, buf4[:]...)
	out = append(out, magicKp...)
	binary.LittleEndian.PutUint32(buf4[:], kp.Flags)
	out = append(out, buf4[:]...)
	out = append(out, make([]byte, reservadoKp)...)
	binary.LittleEndian.PutUint32(buf4[:], uint32(len(kp.Nombre)))
	out = append(out, buf4[:]...)
	out = append(out, []byte(kp.Nombre)...)
	out = append(out, 0)
	binary.LittleEndian.PutUint32(buf4[:], uint32(len(kp.Version)))
	out = append(out, buf4[:]...)
	out = append(out, []byte(kp.Version)...)
	out = append(out, 0)

	if len(kp.Cuerpo) == 0 && len(kp.Cadenas) > 0 {
		for _, c := range kp.Cadenas {
			binary.LittleEndian.PutUint32(buf4[:], uint32(len(c)))
			out = append(out, buf4[:]...)
			out = append(out, []byte(c)...)
			out = append(out, 0)
		}
	} else {
		out = append(out, kp.Cuerpo...)
	}
	return out
}

// ResumenKp devuelve el resumen legible identico a Rust resumen_kp.
func ResumenKp(kp *Kp) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "Proyecto WinOLS: %s\n", kp.Nombre)
	fmt.Fprintf(&sb, "Version: %s\n", kp.Version)
	fmt.Fprintf(&sb, "Marcas: 0x%08X (semantica no determinada)\n", kp.Flags)
	fmt.Fprintf(&sb, "Cuerpo: %d bytes (opaco, no reubicable)\n", len(kp.Cuerpo))
	fmt.Fprintf(&sb, "Cadenas: %d\n", len(kp.Cadenas))
	fmt.Fprintf(&sb, "Mapas de negocio: %d\n", len(kp.Mapas))
	for _, m := range kp.Mapas {
		fmt.Fprintf(&sb, "  %s\n", m)
	}
	return sb.String()
}

// --- .pep (Prog-Express INI) ---

const delimiterPep = ";**************************************"

// SeccionPep representa una seccion de un fichero .pep.
type SeccionPep struct {
	Modo        string
	Claves      [][2]string
	Comentarios []string
}

// Pep representa un fichero .pep de Prog-Express.
type Pep struct {
	Version   string
	Modo      string
	Secciones []SeccionPep
}

func esDelimitadorPep(linea string) bool {
	if !strings.HasPrefix(linea, ";") {
		return false
	}
	resto := linea[1:]
	if len(resto) < 3 {
		return false
	}
	for i := 0; i < len(resto); i++ {
		if resto[i] != '*' {
			return false
		}
	}
	return true
}

func separarClavePep(linea string) (string, string, bool) {
	pos := strings.IndexByte(linea, ':')
	if pos < 0 {
		return "", "", false
	}
	clave := strings.TrimSpace(linea[:pos])
	if clave == "" {
		return "", "", false
	}
	valor := strings.TrimSpace(linea[pos+1:])
	return clave, valor, true
}

// LeerPep analiza un fichero .pep.
func LeerPep(textoPep string) (*Pep, error) {
	version := ""
	modoActivo := ""
	var secciones []SeccionPep
	var abierta *SeccionPep

	for _, linea := range splitRustLines(textoPep) {
		t := strings.TrimSpace(linea)
		if t == "" || esDelimitadorPep(t) {
			continue
		}
		if strings.HasPrefix(t, ";") {
			contenido := strings.TrimSpace(t[1:])
			if abierta != nil {
				abierta.Comentarios = append(abierta.Comentarios, contenido)
			}
			continue
		}
		clave, valor, ok := separarClavePep(t)
		if !ok {
			continue
		}
		if clave == "Mode" {
			if abierta != nil {
				if len(abierta.Claves) > 0 || len(abierta.Comentarios) > 0 {
					secciones = append(secciones, *abierta)
				}
			}
			abierta = &SeccionPep{Modo: valor}
			continue
		}
		if abierta != nil {
			abierta.Claves = append(abierta.Claves, [2]string{clave, valor})
		} else {
			if clave == "PEP-Version" {
				version = valor
			} else if clave == "Active Prog-Express mode" {
				modoActivo = valor
			}
		}
	}
	if abierta != nil {
		secciones = append(secciones, *abierta)
	}
	modo := modoActivo
	if len(secciones) > 0 {
		modo = secciones[0].Modo
	}
	return &Pep{
		Version:   version,
		Modo:      modo,
		Secciones: secciones,
	}, nil
}

// EscribirPep serializa un .pep.
func EscribirPep(pep *Pep) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "PEP-Version: %s\n", pep.Version)
	fmt.Fprintf(&sb, "Active Prog-Express mode: %s\n\n", pep.Modo)
	for _, s := range pep.Secciones {
		sb.WriteString(delimiterPep + "\n")
		fmt.Fprintf(&sb, " Mode: %s\n", s.Modo)
		sb.WriteString(delimiterPep + "\n")
		for _, c := range s.Comentarios {
			fmt.Fprintf(&sb, " ; %s\n", c)
		}
		for _, kv := range s.Claves {
			fmt.Fprintf(&sb, "    %s: %s\n", kv[0], kv[1])
		}
	}
	return sb.String()
}

// ResumenPep devuelve el resumen legible identico a Rust resumen_pep.
func ResumenPep(pep *Pep) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "Prog-Express (PEP) version %s\n", pep.Version)
	fmt.Fprintf(&sb, "Modo: %s\n", pep.Modo)
	for i, s := range pep.Secciones {
		fmt.Fprintf(&sb, "Seccion %d: %s\n", i+1, s.Modo)
		for _, c := range s.Comentarios {
			fmt.Fprintf(&sb, "  ; %s\n", c)
		}
		for _, kv := range s.Claves {
			fmt.Fprintf(&sb, "  %s: %s\n", kv[0], kv[1])
		}
	}
	return sb.String()
}
