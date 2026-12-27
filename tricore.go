package binols

import (
	"encoding/binary"
	"fmt"
	"strings"
)

// Constantes Bosch Tricore (EDC16 / EDC17 / MED17).
const (
	TricoreFinDeBloque  uint32 = 0xDEADBEEF
	TricoreSemillaCRC32 uint32 = 0xFADECAFE
	TricoreResiduoCRC32 uint32 = 0x35015001
	TricoreSemillaAdd   uint32 = 0xFADECAFE
	TricoreResiduoAdd32 uint32 = 0xCAFEAFFE
)

// BloqueTricore representa un bloque de flash detectado por cabecera Bosch.
type BloqueTricore struct {
	Inicio uint64
	Tamano int
	Tipo   byte
}

// TipoNombre devuelve el nombre legible del tipo de bloque.
func (b BloqueTricore) TipoNombre() string {
	switch b.Tipo {
	case 0x10:
		return "arranque (startup)"
	case 0x30:
		return "cliente (customer)"
	case 0x40:
		return "software de aplicacion"
	case 0x60:
		return "dataset"
	case 0xC0:
		return "constantes absolutas"
	default:
		return "desconocido"
	}
}

// Texto formatea la descripcion del bloque.
func (b BloqueTricore) Texto() string {
	return fmt.Sprintf("0x%08X  %8d bytes  0x%02X (%s)", b.Inicio, b.Tamano, b.Tipo, b.TipoNombre())
}

// TricoreCRC32 calcula CRC-32 reflejado (0xEDB88320) con semilla parametrizable.
func TricoreCRC32(datos []byte, semilla uint32) uint32 {
	crc := semilla
	for _, b := range datos {
		crc ^= uint32(b)
		for i := 0; i < 8; i++ {
			if crc&1 != 0 {
				crc = (crc >> 1) ^ 0xEDB88320
			} else {
				crc >>= 1
			}
		}
	}
	return crc
}

// TricoreCVN calcula el CRC-32 OBD (semilla y xor final 0xFFFFFFFF).
func TricoreCVN(datos []byte) uint32 {
	return TricoreCRC32(datos, 0xFFFFFFFF) ^ 0xFFFFFFFF
}

// TricoreCRC32Seed calcula el CRC-32 de la familia Tricore (semilla 0xFADECAFE).
func TricoreCRC32Seed(datos []byte) uint32 {
	return TricoreCRC32(datos, TricoreSemillaCRC32)
}

// TricoreAdd32 suma palabras u32 little endian desde semilla.
func TricoreAdd32(datos []byte, semilla uint32) uint32 {
	suma := semilla
	for i := 0; i+4 <= len(datos); i += 4 {
		suma += binary.LittleEndian.Uint32(datos[i : i+4])
	}
	return suma
}

// TricoreAdd16 suma palabras u16 little endian desde semilla.
func TricoreAdd16(datos []byte, semilla uint16) uint16 {
	suma := semilla
	for i := 0; i+2 <= len(datos); i += 2 {
		suma += binary.LittleEndian.Uint16(datos[i : i+2])
	}
	return suma
}

func esTipoTricore(t byte) bool {
	return t == 0x10 || t == 0x30 || t == 0x40 || t == 0x60 || t == 0xC0
}

// DetectarBloquesTricore localiza la tabla de bloques Bosch en la imagen.
func DetectarBloquesTricore(img *MemoryImage) []BloqueTricore {
	var bloques []BloqueTricore
	for si := range img.Segmentos {
		seg := &img.Segmentos[si]
		bytes := seg.Bytes
		for i := 0; i+8 <= len(bytes); {
			cab := binary.LittleEndian.Uint32(bytes[i : i+4])
			tipo := byte(cab & 0xFF)
			if esTipoTricore(tipo) {
				tam := int(binary.LittleEndian.Uint32(bytes[i+4 : i+8]))
				if tam >= 0x40 && i+tam <= len(bytes) && tam >= 8 {
					fin := i + tam - 4
					centinela := binary.LittleEndian.Uint32(bytes[fin : fin+4])
					if centinela == TricoreFinDeBloque {
						bloques = append(bloques, BloqueTricore{
							Inicio: seg.Inicio + uint64(i),
							Tamano: tam,
							Tipo:   tipo,
						})
						i += tam
						continue
					}
				}
			}
			i += 4
		}
	}
	return bloques
}

// EstadoTricoreKind clasifica el resultado de verificacion de un bloque Tricore.
type EstadoTricoreKind int

const (
	TricoreCorrecto EstadoTricoreKind = iota
	TricoreIncorrecto
	TricoreSinEspacio
)

// EstadoTricore describe el estado del checksum CRC32 de un bloque.
type EstadoTricore struct {
	Kind      EstadoTricoreKind
	Guardado  uint32
	Calculado uint32
}

// VerificarTricoreCRC32 verifica el CRC32 Tricore del bloque.
func VerificarTricoreCRC32(bloque BloqueTricore, img *MemoryImage) EstadoTricore {
	datos, err := img.Read(bloque.Inicio, bloque.Tamano)
	if err != nil || len(datos) < 8 {
		return EstadoTricore{Kind: TricoreSinEspacio}
	}
	guardado := binary.LittleEndian.Uint32(datos[len(datos)-4:])
	copia := make([]byte, len(datos))
	copy(copia, datos)
	for i := len(copia) - 4; i < len(copia); i++ {
		copia[i] = 0
	}
	calculado := TricoreCRC32Seed(copia)
	if calculado == guardado {
		return EstadoTricore{Kind: TricoreCorrecto, Guardado: guardado, Calculado: calculado}
	}
	return EstadoTricore{Kind: TricoreIncorrecto, Guardado: guardado, Calculado: calculado}
}

// TextoEstadoTricore formatea el estado de verificacion.
func TextoEstadoTricore(e EstadoTricore) string {
	switch e.Kind {
	case TricoreCorrecto:
		return "checksum correcto"
	case TricoreIncorrecto:
		return fmt.Sprintf("checksum incorrecto: guardado %08X, calculado %08X", e.Guardado, e.Calculado)
	default:
		return "el bloque no tiene sitio para el checksum"
	}
}

// ResumenTricore devuelve un resumen legible de la tabla de bloques.
func ResumenTricore(bloques []BloqueTricore) string {
	if len(bloques) == 0 {
		return "sin tabla de bloques (esta imagen no es de la familia Tricore)"
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "%d bloques detectados:\n", len(bloques))
	for _, b := range bloques {
		fmt.Fprintf(&sb, "  %s\n", b.Texto())
	}
	return sb.String()
}
