package binols

import (
	"bytes"
	"debug/pe"
	"encoding/binary"
	"fmt"
	"math"
	"os"
)

// PluginChecksumMeta describe un plugin de checksum OLS2xx y su estado de portabilidad.
type PluginChecksumMeta struct {
	Alias          string
	OriginalDLL    string
	ExportSymbol   string
	AlgoritmosPuro []Algoritmo
	NoPortable     string
}

// Tablas de lookup de 256 entradas identicas byte a byte a las incrustadas en .rdata/.text1
// de los 34 plugins chklib01.dll..chklib34.dll.
var (
	TablaCRC16Genibus = generarTablaCRC16(0x8408, true)
	TablaCRC16Modbus  = generarTablaCRC16(0xA001, true)
	TablaCRC16CCITT   = generarTablaCRC16(0x1021, false)
	TablaCRC32IEEE    = generarTablaCRC32(0xEDB88320, true)
)

func generarTablaCRC16(poly uint16, reflejado bool) [256]uint16 {
	var t [256]uint16
	for i := 0; i < 256; i++ {
		var c uint16
		if reflejado {
			c = uint16(i)
			for b := 0; b < 8; b++ {
				if c&1 != 0 {
					c = (c >> 1) ^ poly
				} else {
					c >>= 1
				}
			}
		} else {
			c = uint16(i) << 8
			for b := 0; b < 8; b++ {
				if c&0x8000 != 0 {
					c = (c << 1) ^ poly
				} else {
					c <<= 1
				}
			}
		}
		t[i] = c
	}
	return t
}

func generarTablaCRC32(poly uint32, reflejado bool) [256]uint32 {
	var t [256]uint32
	for i := 0; i < 256; i++ {
		var c uint32
		if reflejado {
			c = uint32(i)
			for b := 0; b < 8; b++ {
				if c&1 != 0 {
					c = (c >> 1) ^ poly
				} else {
					c >>= 1
				}
			}
		} else {
			c = uint32(i) << 24
			for b := 0; b < 8; b++ {
				if c&0x80000000 != 0 {
					c = (c << 1) ^ poly
				} else {
					c <<= 1
				}
			}
		}
		t[i] = c
	}
	return t
}

// CRC16GenibusTabla calcula CRC-16/GENIBUS (X-25/KERPolyForm-NC 1.0) usando la tabla 0x8408 de los plugins.
// Init=0xFFFF, XorOut=0xFFFF.
func CRC16GenibusTabla(datos []byte) uint16 {
	var crc uint16 = 0xFFFF
	for _, b := range datos {
		crc = (crc >> 8) ^ TablaCRC16Genibus[byte(crc)^b]
	}
	return ^crc
}

// CRC16ModbusTabla calcula CRC-16/MODBUS usando la tabla 0xA001 de los plugins.
// Init=0xFFFF, XorOut=0x0000.
func CRC16ModbusTabla(datos []byte) uint16 {
	var crc uint16 = 0xFFFF
	for _, b := range datos {
		crc = (crc >> 8) ^ TablaCRC16Modbus[byte(crc)^b]
	}
	return crc
}

// CRC16CCITTTabla calcula CRC-16/CCITT-FALSE usando la tabla 0x1021 de los plugins.
// Init=0xFFFF, XorOut=0x0000.
func CRC16CCITTTabla(datos []byte) uint16 {
	var crc uint16 = 0xFFFF
	for _, b := range datos {
		crc = (crc << 8) ^ TablaCRC16CCITT[byte(crc>>8)^b]
	}
	return crc
}

// CRC32IEEETabla calcula CRC-32/IEEE usando la tabla 0xEDB88320 de los plugins.
// Init=0xFFFFFFFF, XorOut=0xFFFFFFFF.
func CRC32IEEETabla(datos []byte) uint32 {
	var crc uint32 = 0xFFFFFFFF
	for _, b := range datos {
		crc = (crc >> 8) ^ TablaCRC32IEEE[byte(crc)^b]
	}
	return ^crc
}

// TablaU16Bytes serializa una tabla de 256 uint16 en little-endian (512 bytes),
// formato exacto de .rdata en los plugins WinOLS.
func TablaU16Bytes(t [256]uint16) []byte {
	out := make([]byte, 512)
	for i, v := range t {
		binary.LittleEndian.PutUint16(out[i*2:], v)
	}
	return out
}

// TablaU32Bytes serializa una tabla de 256 uint32 en little-endian (1024 bytes).
func TablaU32Bytes(t [256]uint32) []byte {
	out := make([]byte, 1024)
	for i, v := range t {
		binary.LittleEndian.PutUint32(out[i*4:], v)
	}
	return out
}

// InspeccionPlugin resume el analisis estatico PE32 de una DLL de plugin.
type InspeccionPlugin struct {
	Ruta             string
	ImageBase        uint32
	EntryPointVA     uint32
	TextRawSize      uint32
	PdataEntropy     float64
	TieneGenibus     bool
	TieneModbus      bool
	TieneCCITT       bool
	TieneCRC32       bool
	TieneDllInitSym  bool
}

func entropiaShannon(datos []byte) float64 {
	if len(datos) == 0 {
		return 0
	}
	var freq [256]int
	for _, b := range datos {
		freq[b]++
	}
	n := float64(len(datos))
	h := 0.0
	for _, c := range freq {
		if c > 0 {
			p := float64(c) / n
			h -= p * math.Log2(p)
		}
	}
	return h
}

// InspeccionarPluginDLL inspecciona estaticamente una DLL PE32 de plugin de checksum
// sin ejecutarla ni cargarla mediante LoadLibrary.
func InspeccionarPluginDLL(ruta string) (*InspeccionPlugin, error) {
	raw, err := os.ReadFile(ruta)
	if err != nil {
		return nil, fmt.Errorf("no se lee %s: %v", ruta, err)
	}
	f, err := pe.NewFile(bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("%s no es PE valido: %v", ruta, err)
	}
	defer f.Close()

	oh, ok := f.OptionalHeader.(*pe.OptionalHeader32)
	if !ok {
		return nil, fmt.Errorf("%s no es PE32 (x86)", ruta)
	}

	res := &InspeccionPlugin{
		Ruta:         ruta,
		ImageBase:    oh.ImageBase,
		EntryPointVA: oh.ImageBase + oh.AddressOfEntryPoint,
	}

	var rdataBytes []byte
	for _, s := range f.Sections {
		switch s.Name {
		case ".text":
			res.TextRawSize = s.Size
		case ".pdata":
			if d, err := s.Data(); err == nil {
				res.PdataEntropy = entropiaShannon(d)
			}
		case ".rdata":
			if d, err := s.Data(); err == nil {
				rdataBytes = d
			}
		}
	}

	res.TieneGenibus = bytes.Contains(rdataBytes, TablaU16Bytes(TablaCRC16Genibus))
	res.TieneModbus = bytes.Contains(rdataBytes, TablaU16Bytes(TablaCRC16Modbus))
	res.TieneCCITT = bytes.Contains(rdataBytes, TablaU16Bytes(TablaCRC16CCITT))
	res.TieneCRC32 = bytes.Contains(raw, TablaU32Bytes(TablaCRC32IEEE))
	res.TieneDllInitSym = bytes.Contains(rdataBytes, []byte("?DllInit@@YA_NPAVCChecksumInterface@@K@Z"))
	return res, nil
}
