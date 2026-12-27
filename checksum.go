package binols

import (
	"encoding/binary"
	"fmt"
	"math/bits"
	"runtime"
	"sort"
	"strings"
	"sync"
)

// Algoritmo representa los algoritmos de checksum del nucleo y extensiones explicitas.
type Algoritmo uint8

const (
	AlgoCRC8 Algoritmo = iota
	AlgoCRC16CCITT
	AlgoCRC16Modbus
	AlgoCRC16Genibus
	AlgoAdler32
	AlgoCRC32
	AlgoSum8
	AlgoSum16
	AlgoSum32
	AlgoComplemento
	// Extensiones explicitas (solo en checksum <bin> <alg> y perfiles extendidos, nunca en checksum-scan base)
	AlgoCRC16En13757
	AlgoCRC24FlexRayA
	AlgoCRC24FlexRayB
	AlgoCRC32C
	AlgoCRC16Arc
	AlgoCRC8SAEJ1850
	AlgoCRC8Autosar
	AlgoCRC16XModem
	AlgoCRC16Kermit
	AlgoCRC16USB
	AlgoCRC32MPEG2
	AlgoCRC32BZIP2
	AlgoCRC32Simos
	AlgoCRC32JamCRC
	AlgoSum16BE
	AlgoSum32BE
	AlgoXOR8
	AlgoFletcher16
	AlgoCRC32NoZero
	AlgoCRC32SalPos
	AlgoCRC32Hibrido
)

// Nombre devuelve el identificador estable del algoritmo.
func (a Algoritmo) Nombre() string {
	switch a {
	case AlgoCRC8:
		return "crc8"
	case AlgoCRC16CCITT:
		return "crc16-ccitt"
	case AlgoCRC16Modbus:
		return "crc16-modbus"
	case AlgoCRC16Genibus:
		return "crc16-genibus"
	case AlgoAdler32:
		return "adler32"
	case AlgoCRC32:
		return "crc32"
	case AlgoSum8:
		return "sum8"
	case AlgoSum16:
		return "sum16"
	case AlgoSum32:
		return "sum32"
	case AlgoComplemento:
		return "complemento"
	case AlgoCRC16En13757:
		return "crc-16-en-13757"
	case AlgoCRC24FlexRayA:
		return "crc-24-flexray-a"
	case AlgoCRC24FlexRayB:
		return "crc-24-flexray-b"
	case AlgoCRC32C:
		return "crc-32c"
	case AlgoCRC16Arc:
		return "crc-16-arc"
	case AlgoCRC8SAEJ1850:
		return "crc8-sae-j1850"
	case AlgoCRC8Autosar:
		return "crc8-autosar"
	case AlgoCRC16XModem:
		return "crc16-xmodem"
	case AlgoCRC16Kermit:
		return "crc16-kermit"
	case AlgoCRC16USB:
		return "crc16-usb"
	case AlgoCRC32MPEG2:
		return "crc32-mpeg2"
	case AlgoCRC32BZIP2:
		return "crc32-bzip2"
	case AlgoCRC32Simos:
		return "crc32-simos"
	case AlgoCRC32JamCRC:
		return "crc32-jamcrc"
	case AlgoSum16BE:
		return "sum16-be"
	case AlgoSum32BE:
		return "sum32-be"
	case AlgoXOR8:
		return "xor8"
	case AlgoFletcher16:
		return "fletcher16"
	case AlgoCRC32NoZero:
		return "crc32-nozero"
	case AlgoCRC32SalPos:
		return "crc32-salpos"
	case AlgoCRC32Hibrido:
		return "crc32-hibrido"
	default:
		return "desconocido"
	}
}

func (a Algoritmo) String() string {
	return a.Nombre()
}

// Ancho devuelve los bytes que ocupa el valor de checksum.
func (a Algoritmo) Ancho() int {
	switch a {
	case AlgoCRC8, AlgoSum8, AlgoComplemento, AlgoCRC8SAEJ1850, AlgoCRC8Autosar, AlgoXOR8:
		return 1
	case AlgoCRC16CCITT, AlgoCRC16Modbus, AlgoCRC16Genibus, AlgoSum16, AlgoCRC16En13757, AlgoCRC16Arc,
		AlgoCRC16XModem, AlgoCRC16Kermit, AlgoCRC16USB, AlgoSum16BE, AlgoFletcher16:
		return 2
	case AlgoCRC24FlexRayA, AlgoCRC24FlexRayB:
		return 3
	case AlgoCRC32, AlgoSum32, AlgoAdler32, AlgoCRC32C,
		AlgoCRC32MPEG2, AlgoCRC32BZIP2, AlgoCRC32Simos, AlgoCRC32JamCRC, AlgoSum32BE,
		AlgoCRC32NoZero, AlgoCRC32SalPos, AlgoCRC32Hibrido:
		return 4
	default:
		return 0
	}
}

// ParseAlgoritmo analiza el nombre de un algoritmo de checksum.
func ParseAlgoritmo(s string) (Algoritmo, bool) {
	t := strings.ReplaceAll(strings.ToLower(strings.TrimSpace(s)), "_", "-")
	switch t {
	case "crc8", "crc-8":
		return AlgoCRC8, true
	case "crc16-ccitt", "ccitt", "crc16":
		return AlgoCRC16CCITT, true
	case "crc16-modbus", "modbus":
		return AlgoCRC16Modbus, true
	case "crc16-genibus", "genibus", "kermit", "x25":
		return AlgoCRC16Genibus, true
	case "adler32", "adler":
		return AlgoAdler32, true
	case "crc32", "crc-32":
		return AlgoCRC32, true
	case "sum8", "sum-8", "suma8":
		return AlgoSum8, true
	case "sum16", "sum-16", "suma16":
		return AlgoSum16, true
	case "sum32", "sum-32", "suma32":
		return AlgoSum32, true
	case "complemento", "ones-complement", "ones":
		return AlgoComplemento, true
	case "crc-16-en-13757", "crc16-en-13757":
		return AlgoCRC16En13757, true
	case "crc-24-flexray-a", "crc24-flexray-a":
		return AlgoCRC24FlexRayA, true
	case "crc-24-flexray-b", "crc24-flexray-b":
		return AlgoCRC24FlexRayB, true
	case "crc-32c", "crc32c":
		return AlgoCRC32C, true
	case "crc-16-arc", "crc16-arc", "crc16-ibm":
		return AlgoCRC16Arc, true
	case "crc8-sae-j1850", "crc-8-sae-j1850", "sae-j1850", "j1850":
		return AlgoCRC8SAEJ1850, true
	case "crc8-autosar", "crc-8-autosar", "autosar":
		return AlgoCRC8Autosar, true
	case "crc16-xmodem", "crc-16-xmodem", "xmodem":
		return AlgoCRC16XModem, true
	case "crc16-kermit", "crc-16-kermit":
		return AlgoCRC16Kermit, true
	case "crc16-usb", "crc-16-usb":
		return AlgoCRC16USB, true
	case "crc32-mpeg2", "crc-32-mpeg2", "mpeg2":
		return AlgoCRC32MPEG2, true
	case "crc32-bzip2", "crc-32-bzip2", "bzip2":
		return AlgoCRC32BZIP2, true
	case "crc32-simos", "crc-32-simos", "simos":
		return AlgoCRC32Simos, true
	case "crc32-jamcrc", "crc-32-jamcrc", "jamcrc":
		return AlgoCRC32JamCRC, true
	case "sum16-be", "word-sum16-be":
		return AlgoSum16BE, true
	case "sum32-be", "word-sum32-be":
		return AlgoSum32BE, true
	case "xor8", "xor-8":
		return AlgoXOR8, true
	case "fletcher16", "fletcher-16":
		return AlgoFletcher16, true
	case "crc32-nozero", "crc-32-nozero":
		return AlgoCRC32NoZero, true
	case "crc32-salpos", "crc-32-salpos":
		return AlgoCRC32SalPos, true
	case "crc32-hibrido", "crc-32-hibrido":
		return AlgoCRC32Hibrido, true
	default:
		return 0, false
	}
}

type crcParam struct {
	ancho  uint8
	poly   uint32
	init   uint32
	refl   bool
	xorout uint32
}

// tablaCRC concentra todos los parametros CRC en una sola tabla.
// Anadir una variante es anadir una fila, sin hash/crc32.
var tablaCRC = [...]crcParam{
	AlgoCRC8:          {ancho: 8, poly: 0x07, init: 0x00, refl: false, xorout: 0x00},
	AlgoCRC16CCITT:    {ancho: 16, poly: 0x1021, init: 0xFFFF, refl: false, xorout: 0x0000},
	AlgoCRC16Modbus:   {ancho: 16, poly: 0x8005, init: 0xFFFF, refl: true, xorout: 0x0000},
	AlgoCRC16Genibus:  {ancho: 16, poly: 0x1021, init: 0xFFFF, refl: true, xorout: 0xFFFF},
	AlgoCRC32:         {ancho: 32, poly: 0x04C11DB7, init: 0xFFFFFFFF, refl: true, xorout: 0xFFFFFFFF},
	AlgoCRC16En13757:  {ancho: 16, poly: 0x3D65, init: 0x0000, refl: false, xorout: 0xFFFF},
	AlgoCRC24FlexRayA: {ancho: 24, poly: 0x5D6DCB, init: 0xFEDCBA, refl: false, xorout: 0x000000},
	AlgoCRC24FlexRayB: {ancho: 24, poly: 0x5D6DCB, init: 0xABCDEF, refl: false, xorout: 0x000000},
	AlgoCRC32C:        {ancho: 32, poly: 0x1EDC6F41, init: 0xFFFFFFFF, refl: true, xorout: 0xFFFFFFFF},
	AlgoCRC16Arc:      {ancho: 16, poly: 0x8005, init: 0x0000, refl: true, xorout: 0x0000},
	AlgoCRC8SAEJ1850:  {ancho: 8, poly: 0x1D, init: 0xFF, refl: false, xorout: 0xFF},
	AlgoCRC8Autosar:   {ancho: 8, poly: 0x2F, init: 0xFF, refl: false, xorout: 0xFF},
	AlgoCRC16XModem:   {ancho: 16, poly: 0x1021, init: 0x0000, refl: false, xorout: 0x0000},
	AlgoCRC16Kermit:   {ancho: 16, poly: 0x1021, init: 0x0000, refl: true, xorout: 0x0000},
	AlgoCRC16USB:      {ancho: 16, poly: 0x8005, init: 0xFFFF, refl: true, xorout: 0xFFFF},
	AlgoCRC32MPEG2:    {ancho: 32, poly: 0x04C11DB7, init: 0xFFFFFFFF, refl: false, xorout: 0x00000000},
	AlgoCRC32BZIP2:    {ancho: 32, poly: 0x04C11DB7, init: 0xFFFFFFFF, refl: false, xorout: 0xFFFFFFFF},
	AlgoCRC32Simos:    {ancho: 32, poly: 0x04C11DB7, init: 0x00000000, refl: false, xorout: 0x00000000},
	AlgoCRC32JamCRC:   {ancho: 32, poly: 0x04C11DB7, init: 0xFFFFFFFF, refl: true, xorout: 0x00000000},
}

var tablaCRCLookup [len(tablaCRC)][256]uint32

func init() {
	for idx, p := range tablaCRC {
		if p.ancho == 0 {
			continue
		}
		mask := uint32((uint64(1) << p.ancho) - 1)
		if p.refl {
			polyRef := bits.Reverse32(p.poly) >> (32 - p.ancho)
			for i := 0; i < 256; i++ {
				c := uint32(i)
				for j := 0; j < 8; j++ {
					if c&1 != 0 {
						c = (c >> 1) ^ polyRef
					} else {
						c >>= 1
					}
				}
				tablaCRCLookup[idx][i] = c & mask
			}
		} else {
			topBit := uint32(1) << (p.ancho - 1)
			shift := p.ancho - 8
			for i := 0; i < 256; i++ {
				c := uint32(i) << shift
				for j := 0; j < 8; j++ {
					if c&topBit != 0 {
						c = ((c << 1) ^ p.poly) & mask
					} else {
						c = (c << 1) & mask
					}
				}
				tablaCRCLookup[idx][i] = c & mask
			}
		}
	}
}

func calcularCRCParam(datos []byte, idx Algoritmo, p crcParam) uint64 {
	mask := uint32((uint64(1) << p.ancho) - 1)
	crc := p.init & mask
	tbl := &tablaCRCLookup[idx]
	if p.refl {
		for _, b := range datos {
			crc = (crc >> 8) ^ tbl[(crc^uint32(b))&0xFF]
		}
		return uint64((crc ^ p.xorout) & mask)
	}
	shift := p.ancho - 8
	for _, b := range datos {
		crc = ((crc << 8) ^ tbl[((crc>>shift)^uint32(b))&0xFF]) & mask
	}
	return uint64((crc ^ p.xorout) & mask)
}

// Calcular calcula el checksum de un bloque de bytes.
func (a Algoritmo) Calcular(datos []byte) uint64 {
	if int(a) < len(tablaCRC) && tablaCRC[a].ancho > 0 {
		return calcularCRCParam(datos, a, tablaCRC[a])
	}
	switch a {
	case AlgoAdler32:
		return uint64(adler32Bytes(datos))
	case AlgoSum8:
		var s uint64
		for _, b := range datos {
			s += uint64(b)
		}
		return s & 0xFF
	case AlgoSum16:
		var s uint64
		for _, b := range datos {
			s += uint64(b)
		}
		return s & 0xFFFF
	case AlgoSum32:
		var s uint64
		for _, b := range datos {
			s += uint64(b)
		}
		return s & 0xFFFFFFFF
	case AlgoComplemento:
		var s uint64
		for _, b := range datos {
			s += uint64(b)
		}
		return (^s) & 0xFF
	case AlgoSum16BE:
		var s uint64
		for i := 0; i+1 < len(datos); i += 2 {
			s += uint64(binary.BigEndian.Uint16(datos[i : i+2]))
		}
		if len(datos)%2 == 1 {
			s += uint64(datos[len(datos)-1]) << 8
		}
		return s & 0xFFFF
	case AlgoSum32BE:
		var s uint64
		for i := 0; i+3 < len(datos); i += 4 {
			s += uint64(binary.BigEndian.Uint32(datos[i : i+4]))
		}
		return s & 0xFFFFFFFF
	case AlgoXOR8:
		var x byte
		for _, b := range datos {
			x ^= b
		}
		return uint64(x)
	case AlgoFletcher16:
		var s1, s2 uint32
		for _, b := range datos {
			s1 = (s1 + uint32(b)) % 255
			s2 = (s2 + s1) % 255
		}
		return uint64((s2 << 8) | s1)
	case AlgoCRC32NoZero:
		return uint64(CRC32ReflejadoNoZero(datos, 0xFFFFFFFF, false))
	case AlgoCRC32SalPos:
		return uint64(CRC32ReflejadoConSalPos(datos, 0xFFFFFFFF, false))
	case AlgoCRC32Hibrido:
		return uint64(CRC32Hibrido(datos, 0xFFFFFFFF))
	default:
		return 0
	}
}

// CampoTrasRango son los bytes de separacion entre el rango protegido y el campo de checksum.
const CampoTrasRango uint64 = 4

// CampoDeChecksum devuelve la direccion del campo de checksum segun la regla OLS2xx.
func CampoDeChecksum(inicio, offset, longitud uint64) uint64 {
	return inicio + offset + longitud + CampoTrasRango
}

func adler32Bytes(datos []byte) uint32 {
	var a uint32 = 1
	var b uint32
	for _, x := range datos {
		a = (a + uint32(x)) % 65521
		b = (b + a) % 65521
	}
	return (b << 16) | a
}

// Perfil define un checksum concreto: algoritmo, rango cubierto y posicion del campo.
type Perfil struct {
	Nombre            string
	Algoritmo         Algoritmo
	Inicio            uint64
	Fin               uint64
	DireccionChecksum uint64
	BigEndian         bool
}

// NuevoPerfil crea un perfil de checksum en big endian.
func NuevoPerfil(nombre string, alg Algoritmo, inicio, fin, dirChecksum uint64) Perfil {
	return Perfil{
		Nombre:            nombre,
		Algoritmo:         alg,
		Inicio:            inicio,
		Fin:               fin,
		DireccionChecksum: dirChecksum,
		BigEndian:         true,
	}
}

// Rango devuelve el rango (inicio, fin) cubierto por el perfil.
func (p *Perfil) Rango() (uint64, uint64) {
	return p.Inicio, p.Fin
}

// Calcular calcula el checksum esperado sobre la imagen excluyendo el propio campo.
func (p *Perfil) Calcular(img *MemoryImage) (uint64, bool) {
	if p.Fin <= p.Inicio {
		return p.Algoritmo.Calcular(nil), true
	}
	ancho := uint64(p.Algoritmo.Ancho())
	// Vía rápida sin copias cuando el campo de checksum está fuera de [Inicio, Fin)
	if p.DireccionChecksum >= p.Fin || p.DireccionChecksum+ancho <= p.Inicio {
		span := int(p.Fin - p.Inicio)
		if view, ok := img.SliceView(p.Inicio, span); ok {
			return p.Algoritmo.Calcular(view), true
		}
		buf, err := img.Read(p.Inicio, span)
		if err != nil {
			return 0, false
		}
		return p.Algoritmo.Calcular(buf), true
	}
	// Si el campo cae dentro de [Inicio, Fin), concatenar los dos tramos contiguos
	var leftLen, rightLen int
	if p.DireccionChecksum > p.Inicio {
		leftLen = int(p.DireccionChecksum - p.Inicio)
	}
	afterCk := p.DireccionChecksum + ancho
	if afterCk < p.Fin {
		rightLen = int(p.Fin - afterCk)
	}
	datos := make([]byte, leftLen+rightLen)
	if leftLen > 0 {
		if err := img.ReadInto(p.Inicio, datos[:leftLen]); err != nil {
			return 0, false
		}
	}
	if rightLen > 0 {
		if err := img.ReadInto(afterCk, datos[leftLen:]); err != nil {
			return 0, false
		}
	}
	return p.Algoritmo.Calcular(datos), true
}

// ValorActual lee el valor de checksum almacenado actualmente en la imagen.
func (p *Perfil) ValorActual(img *MemoryImage) (uint64, bool) {
	ancho := p.Algoritmo.Ancho()
	bytes, err := img.Read(p.DireccionChecksum, ancho)
	if err != nil {
		return 0, false
	}
	switch ancho {
	case 1:
		return uint64(bytes[0]), true
	case 2:
		if p.BigEndian {
			return uint64(binary.BigEndian.Uint16(bytes)), true
		}
		return uint64(binary.LittleEndian.Uint16(bytes)), true
	case 4:
		if p.BigEndian {
			return uint64(binary.BigEndian.Uint32(bytes)), true
		}
		return uint64(binary.LittleEndian.Uint32(bytes)), true
	default:
		return 0, false
	}
}

// EstadoChecksum representa el resultado de verificar un perfil.
type EstadoChecksum struct {
	Correcto bool
	Esperado uint64
	Actual   uint64
}

// Texto devuelve el texto formateado del estado.
func (e EstadoChecksum) Texto() string {
	if e.Correcto {
		return "correcto"
	}
	return fmt.Sprintf("incorrecto (esperado %X, actual %X)", e.Esperado, e.Actual)
}

// EsCorrecto indica si el checksum coincide.
func (e EstadoChecksum) EsCorrecto() bool {
	return e.Correcto
}

// Verificar comprueba si el checksum de la imagen coincide con el esperado.
func (p *Perfil) Verificar(img *MemoryImage) (EstadoChecksum, bool) {
	esperado, ok := p.Calcular(img)
	if !ok {
		return EstadoChecksum{}, false
	}
	actual, ok := p.ValorActual(img)
	if !ok {
		return EstadoChecksum{}, false
	}
	if esperado == actual {
		return EstadoChecksum{Correcto: true, Esperado: esperado, Actual: actual}, true
	}
	return EstadoChecksum{Correcto: false, Esperado: esperado, Actual: actual}, true
}

// Corregir calcula y escribe el checksum en la imagen sin ampliarla.
func (p *Perfil) Corregir(img *MemoryImage) ([]byte, bool) {
	valor, ok := p.Calcular(img)
	if !ok {
		return nil, false
	}
	ancho := p.Algoritmo.Ancho()
	if ancho <= 0 || valor > (uint64(1)<<(ancho*8)) {
		return nil, false
	}
	var out []byte
	switch ancho {
	case 1:
		out = []byte{byte(valor & 0xFF)}
	case 2:
		out = make([]byte, 2)
		if p.BigEndian {
			binary.BigEndian.PutUint16(out, uint16(valor&0xFFFF))
		} else {
			binary.LittleEndian.PutUint16(out, uint16(valor&0xFFFF))
		}
	case 4:
		out = make([]byte, 4)
		if p.BigEndian {
			binary.BigEndian.PutUint32(out, uint32(valor&0xFFFFFFFF))
		} else {
			binary.LittleEndian.PutUint32(out, uint32(valor&0xFFFFFFFF))
		}
	default:
		return nil, false
	}
	if err := img.Write(p.DireccionChecksum, out); err != nil {
		return nil, false
	}
	return out, true
}

// Hallazgo representa un checksum reconocido automaticamente en la imagen.
type Hallazgo struct {
	Algoritmo         Algoritmo
	DireccionChecksum uint64
	Inicio            uint64
	Fin               uint64
	Esperado          uint64
	Actual            uint64
}

// Texto formatea un hallazgo identicamente a Rust Hallazgo::texto().
func (h Hallazgo) Texto() string {
	return fmt.Sprintf("%s en %X (rango %X..%X, esperado %X, actual %X)",
		h.Algoritmo.Nombre(), h.DireccionChecksum, h.Inicio, h.Fin, h.Esperado, h.Actual)
}

// Limites configura el barrido automatico de checksums.
type Limites struct {
	Inicio        uint64
	Fin           uint64
	RangoMax      int
	RangoMin      int
	Algoritmos    []Algoritmo
	MaxPosiciones int
}

var algoritmosDefectoScan = []Algoritmo{
	AlgoCRC8,
	AlgoCRC16CCITT,
	AlgoCRC16Modbus,
	AlgoCRC32,
	AlgoSum8,
	AlgoSum16,
}

// LimitesDefecto devuelve la configuracion por defecto de checksum-scan.
func LimitesDefecto(inicio, fin uint64) Limites {
	return Limites{
		Inicio:        inicio,
		Fin:           fin,
		RangoMax:      4096,
		RangoMin:      8,
		MaxPosiciones: 20000,
		Algoritmos:    algoritmosDefectoScan,
	}
}

// Reconocer busca checksums en la imagen usando los limites dados.
func Reconocer(img *MemoryImage, lim Limites) []Hallazgo {
	h, _ := ReconocerConEstado(img, lim, lim.Algoritmos)
	return h
}

// ReconocerCon busca checksums usando una lista dinamica de algoritmos.
func ReconocerCon(img *MemoryImage, lim Limites, algoritmos []Algoritmo) []Hallazgo {
	h, _ := ReconocerConEstado(img, lim, algoritmos)
	return h
}

var scanBufPool = sync.Pool{
	New: func() any {
		b := make([]byte, 4096)
		return &b
	},
}

// ReconocerConEstado busca checksums e indica si el barrido fue exhaustivo.
func ReconocerConEstado(img *MemoryImage, lim Limites, algoritmos []Algoritmo) ([]Hallazgo, bool) {
	var hallazgos []Hallazgo
	if lim.Fin <= lim.Inicio {
		return hallazgos, true
	}
	if len(algoritmos) == 0 {
		algoritmos = algoritmosDefectoScan
	}

	var longitudes []int
	seenLen := map[int]bool{}
	for l := lim.RangoMin; l <= lim.RangoMax; {
		if !seenLen[l] {
			seenLen[l] = true
			longitudes = append(longitudes, l)
		}
		if l < 64 {
			l *= 2
		} else {
			l += l / 2
		}
	}
	for _, stdLen := range []int{256, 512, 1024, 2048, 4096} {
		if stdLen >= lim.RangoMin && stdLen <= lim.RangoMax && !seenLen[stdLen] {
			seenLen[stdLen] = true
			longitudes = append(longitudes, stdLen)
		}
	}
	sort.Ints(longitudes)

	posiciones := lim.Fin - lim.Inicio
	var paso uint64 = 1
	if lim.MaxPosiciones > 0 && posiciones > uint64(lim.MaxPosiciones) {
		mp := uint64(lim.MaxPosiciones)
		paso = (posiciones + mp - 1) / mp
		if paso < 1 {
			paso = 1
		}
	}
	exhaustivo := paso == 1

	// Agrupar algoritmos por ancho de campo (1..4 bytes) para leer memoria una sola vez por (dirCk, length)
	var algsByWidth [5][]Algoritmo
	var hasWidth [5]bool
	for _, alg := range algoritmos {
		w := alg.Ancho()
		if w >= 1 && w <= 4 {
			algsByWidth[w] = append(algsByWidth[w], alg)
			hasWidth[w] = true
		}
	}

	scanRange := func(startStep, endStep uint64) []Hallazgo {
		bufPtr := scanBufPool.Get().(*[]byte)
		if cap(*bufPtr) < lim.RangoMax {
			*bufPtr = make([]byte, lim.RangoMax)
		}
		defer scanBufPool.Put(bufPtr)
		backing := *bufPtr
		var local []Hallazgo

		viewOrCopy := func(ini uint64, length int) ([]byte, bool) {
			if view, ok := img.SliceView(ini, length); ok {
				return view, true
			}
			buf := backing[:length]
			if err := img.ReadInto(ini, buf); err == nil {
				return buf, true
			}
			return nil, false
		}

		for st := startStep; st < endStep; st++ {
			dirCk := lim.Inicio + st*paso
			if dirCk >= lim.Fin {
				break
			}
			var actualW [5]uint64
			var okW [5]bool
			anyValid := false
			for w := 1; w <= 4; w++ {
				if !hasWidth[w] || dirCk+uint64(w) > lim.Fin {
					continue
				}
				if v, ok := leerValorCampo(img, dirCk, uint64(w)); ok {
					actualW[w] = v
					okW[w] = true
					anyValid = true
				}
			}
			if !anyValid {
				continue
			}

			// (a) bloque inmediatamente anterior al campo de checksum: compartido para todos los anchos válidos
			for _, length := range longitudes {
				l := uint64(length)
				if dirCk < l {
					continue
				}
				ini := dirCk - l
				buf, ok := viewOrCopy(ini, length)
				if !ok {
					continue
				}
				for w := 1; w <= 4; w++ {
					if !okW[w] {
						continue
					}
					expectedField := actualW[w]
					for _, alg := range algsByWidth[w] {
						if alg.Calcular(buf) == expectedField {
							registrarHallazgo(&local, Hallazgo{
								Algoritmo:         alg,
								DireccionChecksum: dirCk,
								Inicio:            ini,
								Fin:               dirCk,
								Esperado:          expectedField,
								Actual:            expectedField,
							})
						}
					}
				}
			}

			// (b) bloque inmediatamente posterior al campo de checksum: depende de ancho w
			for w := 1; w <= 4; w++ {
				if !okW[w] {
					continue
				}
				expectedField := actualW[w]
				ini := dirCk + uint64(w)
				for _, length := range longitudes {
					l := uint64(length)
					if ini+l > lim.Fin {
						continue
					}
					buf, ok := viewOrCopy(ini, length)
					if !ok {
						continue
					}
					for _, alg := range algsByWidth[w] {
						if alg.Calcular(buf) == expectedField {
							registrarHallazgo(&local, Hallazgo{
								Algoritmo:         alg,
								DireccionChecksum: dirCk,
								Inicio:            ini,
								Fin:               ini + l,
								Esperado:          expectedField,
								Actual:            expectedField,
							})
						}
					}
				}
			}
		}
		return local
	}

	totalSteps := (posiciones + paso - 1) / paso
	workers := runtime.GOMAXPROCS(0)
	if workers < 1 {
		workers = 1
	}
	if workers > 8 {
		workers = 8
	}
	if workers == 1 || totalSteps < 512 {
		hallazgos = scanRange(0, totalSteps)
	} else {
		partes := make([][]Hallazgo, workers)
		var wg sync.WaitGroup
		chunk := (totalSteps + uint64(workers) - 1) / uint64(workers)
		for w := 0; w < workers; w++ {
			s := uint64(w) * chunk
			if s >= totalSteps {
				break
			}
			e := s + chunk
			if e > totalSteps {
				e = totalSteps
			}
			wg.Add(1)
			go func(idx int, st, en uint64) {
				defer wg.Done()
				partes[idx] = scanRange(st, en)
			}(w, s, e)
		}
		wg.Wait()
		for _, p := range partes {
			hallazgos = append(hallazgos, p...)
		}
	}

	sort.SliceStable(hallazgos, func(i, j int) bool {
		a, b := hallazgos[i], hallazgos[j]
		if a.DireccionChecksum != b.DireccionChecksum {
			return a.DireccionChecksum < b.DireccionChecksum
		}
		an, bn := a.Algoritmo.Nombre(), b.Algoritmo.Nombre()
		if an != bn {
			return an < bn
		}
		return a.Inicio < b.Inicio
	})
	return hallazgos, exhaustivo
}

func registrarHallazgo(hallazgos *[]Hallazgo, nuevo Hallazgo) {
	anchoNuevo := nuevo.Fin - nuevo.Inicio
	for i := range *hallazgos {
		h := &(*hallazgos)[i]
		if h.DireccionChecksum == nuevo.DireccionChecksum && h.Algoritmo == nuevo.Algoritmo {
			if h.Fin-h.Inicio >= anchoNuevo {
				return
			}
			*h = nuevo
			return
		}
	}
	*hallazgos = append(*hallazgos, nuevo)
}

func leerValorCampo(img *MemoryImage, dir, ancho uint64) (uint64, bool) {
	if ancho == 0 || ancho > 4 {
		return 0, false
	}
	var tmp [4]byte
	if err := img.ReadInto(dir, tmp[:ancho]); err != nil {
		return 0, false
	}
	switch ancho {
	case 1:
		return uint64(tmp[0]), true
	case 2:
		return uint64(binary.BigEndian.Uint16(tmp[:2])), true
	case 3:
		return (uint64(tmp[0]) << 16) | (uint64(tmp[1]) << 8) | uint64(tmp[2]), true
	case 4:
		return uint64(binary.BigEndian.Uint32(tmp[:4])), true
	default:
		return 0, false
	}
}

// ChecksumDeRango calcula el checksum de un rango [inicio, fin) de la imagen.
func ChecksumDeRango(img *MemoryImage, alg Algoritmo, inicio, fin uint64) (uint64, bool) {
	if fin <= inicio {
		return 0, false
	}
	datos, err := img.Read(inicio, int(fin-inicio))
	if err != nil {
		return 0, false
	}
	return alg.Calcular(datos), true
}

// LeerConFormato lee un valor entero de 1 byte usando el modelo.
func LeerConFormato(img *MemoryImage, dir uint64, formato ValueFormat, bigEndian bool) (uint64, bool) {
	order := "MSB_FIRST"
	if bigEndian {
		order = "MSB_LAST"
	}
	v, err := LeerValor(img, dir, formato, order, 1)
	if err != nil || v.Kind != ValorEntero {
		return 0, false
	}
	return uint64(v.Entero), true
}
