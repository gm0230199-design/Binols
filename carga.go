package binols

import (
	"fmt"
	"os"
	"strings"
	"unicode/utf8"
)

// Formato representa el formato en disco de una imagen de ECU.
type Formato int

const (
	FormatoPlano Formato = iota
	FormatoIntelHex
	FormatoSRecord
)

// Nombre devuelve el nombre legible del formato.
func (f Formato) Nombre() string {
	switch f {
	case FormatoPlano:
		return "binario plano"
	case FormatoIntelHex:
		return "Intel HEX"
	case FormatoSRecord:
		return "S-record"
	default:
		return "binario plano"
	}
}

// Escribir serializa la imagen en este formato.
func (f Formato) Escribir(img *MemoryImage) []byte {
	switch f {
	case FormatoIntelHex:
		return []byte(img.AIntelHex())
	case FormatoSRecord:
		return []byte(img.ASRecord())
	default:
		return img.ABin()
	}
}

var (
	extPlano   = map[string]bool{"bin": true, "bak": true, "bkp": true, "mpc": true, "fls": true, "epr": true, "dec": true, "read": true, "org": true, "tuned": true, "flash": true, "int": true, "ext": true, "dump": true, "mod": true, "ori": true, "orig": true, "abs": true, "frf": true, "ecuflash": true, "ecu": true}
	extSRecord = map[string]bool{"s19": true, "s28": true, "s29": true, "s37": true, "mot": true, "srec": true}
	extHex     = map[string]bool{"hex": true, "ihex": true, "ihx": true, "h16": true, "intel": true}
)

func extensionLower(ruta string) string {
	baja := strings.ToLower(ruta)
	if idx := strings.LastIndexByte(baja, '.'); idx >= 0 {
		return baja[idx+1:]
	}
	return baja
}

// LeerImagen lee una imagen de ECU desde disco.
func LeerImagen(ruta string) (*MemoryImage, error) {
	img, _, err := LeerImagenConFormato(ruta)
	return img, err
}

// LeerImagenConFormato lee una imagen de ECU y devuelve el formato detectado.
func LeerImagenConFormato(ruta string) (*MemoryImage, Formato, error) {
	ext := extensionLower(ruta)
	datos, err := os.ReadFile(ruta)
	if err != nil {
		return nil, FormatoPlano, fmt.Errorf("no se lee %s: %v", ruta, err)
	}

	if extPlano[ext] {
		return DesdeBin(datos, 0), FormatoPlano, nil
	}
	if extSRecord[ext] {
		if !utf8.Valid(datos) {
			return nil, FormatoPlano, fmt.Errorf("%s: no es un S-record", ruta)
		}
		img, err := DesdeSRecord(string(datos))
		if err != nil {
			return nil, FormatoPlano, fmt.Errorf("%s: %v", ruta, err)
		}
		return img, FormatoSRecord, nil
	}
	if extHex[ext] {
		if !utf8.Valid(datos) {
			return nil, FormatoPlano, fmt.Errorf("%s: no es un Intel HEX", ruta)
		}
		img, err := DesdeIntelHex(string(datos))
		if err != nil {
			return nil, FormatoPlano, fmt.Errorf("%s: %v", ruta, err)
		}
		return img, FormatoIntelHex, nil
	}

	if utf8.Valid(datos) {
		texto := string(datos)
		primera := ""
		for _, l := range splitRustLines(texto) {
			t := strings.TrimSpace(l)
			if t != "" {
				primera = t
				break
			}
		}
		if strings.HasPrefix(primera, ":") {
			img, err := DesdeIntelHex(texto)
			if err != nil {
				return nil, FormatoPlano, fmt.Errorf("%s: %v", ruta, err)
			}
			return img, FormatoIntelHex, nil
		}
		if len(primera) >= 2 && primera[0] == 'S' && primera[1] >= '0' && primera[1] <= '9' {
			img, err := DesdeSRecord(texto)
			if err != nil {
				return nil, FormatoPlano, fmt.Errorf("%s: %v", ruta, err)
			}
			return img, FormatoSRecord, nil
		}
		return DesdeBin(datos, 0), FormatoPlano, nil
	}

	return DesdeBin(datos, 0), FormatoPlano, nil
}

// EscribirImagen escribe la imagen en el formato indicado.
func EscribirImagen(ruta string, img *MemoryImage, formato Formato) error {
	if err := os.WriteFile(ruta, formato.Escribir(img), 0644); err != nil {
		return fmt.Errorf("no se escribe %s: %v", ruta, err)
	}
	return nil
}

// FormatoPorExtension decide el formato de exportacion segun la extension.
func FormatoPorExtension(ruta string) Formato {
	ext := extensionLower(ruta)
	if extSRecord[ext] {
		return FormatoSRecord
	}
	if extHex[ext] {
		return FormatoIntelHex
	}
	return FormatoPlano
}
