// External JSON Checksum Plugin Loader for binols.
// Allows loading custom ECU checksum rules from external .json files (e.g., plugins/*.json)
// without recompiling binols (safe pure-Go counterpart to WinOLS DLL checksum plugins).
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package binols

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"hash/crc32"
	"os"
	"path/filepath"
	"strings"
)

// PluginChecksumArchivo representa un archivo JSON con una o más reglas de checksum.
type PluginChecksumArchivo struct {
	Nombre string                 `json:"nombre"`
	Autor  string                 `json:"autor,omitempty"`
	Reglas []PluginChecksumRegla  `json:"reglas"`
}

// PluginChecksumRegla define un bloque de verificación sobre la imagen binaria.
type PluginChecksumRegla struct {
	Nombre    string `json:"nombre"`
	Inicio    uint64 `json:"inicio"`
	Fin       uint64 `json:"fin"`       // exclusivo
	OffsetCS  uint64 `json:"offset_cs"` // posición del checksum almacenado
	Algoritmo string `json:"algoritmo"` // sum8 | sum16_le | sum16_be | crc32_le | crc32_be
}

// ResultadoPluginChecksum almacena el resultado de evaluar una regla externa.
type ResultadoPluginChecksum struct {
	Plugin    string
	Regla     string
	Algoritmo string
	OffsetCS  uint64
	Almacen   uint32
	Calculado uint32
	OK        bool
	Error     string
}

// EvaluarPluginChecksumJSON carga un archivo JSON de reglas y las evalúa contra img.
func EvaluarPluginChecksumJSON(ruta string, img *MemoryImage) ([]ResultadoPluginChecksum, error) {
	data, err := os.ReadFile(ruta)
	if err != nil {
		return nil, err
	}
	var p PluginChecksumArchivo
	if err := json.Unmarshal(data, &p); err != nil {
		return nil, fmt.Errorf("JSON de plugin inválido (%s): %w", filepath.Base(ruta), err)
	}
	if p.Nombre == "" {
		p.Nombre = filepath.Base(ruta)
	}
	if img == nil {
		return nil, fmt.Errorf("no hay imagen binaria cargada")
	}
	raw := img.ABin()
	var out []ResultadoPluginChecksum
	for _, r := range p.Reglas {
		out = append(out, evaluarReglaPlugin(p.Nombre, r, raw))
	}
	return out, nil
}

func evaluarReglaPlugin(pluginNombre string, r PluginChecksumRegla, raw []byte) ResultadoPluginChecksum {
	res := ResultadoPluginChecksum{
		Plugin:    pluginNombre,
		Regla:     r.Nombre,
		Algoritmo: strings.ToLower(strings.TrimSpace(r.Algoritmo)),
		OffsetCS:  r.OffsetCS,
	}
	if r.Fin <= r.Inicio || r.Fin > uint64(len(raw)) {
		res.Error = "rango fuera de la imagen"
		return res
	}
	bloque := raw[r.Inicio:r.Fin]
	switch res.Algoritmo {
	case "sum8":
		if r.OffsetCS+1 > uint64(len(raw)) {
			res.Error = "offset_cs fuera de rango"
			break
		}
		var s uint32
		for _, b := range bloque {
			s += uint32(b)
		}
		res.Calculado = s & 0xFF
		res.Almacen = uint32(raw[r.OffsetCS])
		res.OK = res.Calculado == res.Almacen
	case "sum16_le", "sum16_be":
		if r.OffsetCS+2 > uint64(len(raw)) {
			res.Error = "offset_cs fuera de rango"
			break
		}
		var s uint32
		for _, b := range bloque {
			s += uint32(b)
		}
		res.Calculado = s & 0xFFFF
		if res.Algoritmo == "sum16_le" {
			res.Almacen = uint32(binary.LittleEndian.Uint16(raw[r.OffsetCS : r.OffsetCS+2]))
		} else {
			res.Almacen = uint32(binary.BigEndian.Uint16(raw[r.OffsetCS : r.OffsetCS+2]))
		}
		res.OK = res.Calculado == res.Almacen
	case "crc32_le", "crc32_be":
		if r.OffsetCS+4 > uint64(len(raw)) {
			res.Error = "offset_cs fuera de rango"
			break
		}
		res.Calculado = crc32.ChecksumIEEE(bloque)
		if res.Algoritmo == "crc32_le" {
			res.Almacen = binary.LittleEndian.Uint32(raw[r.OffsetCS : r.OffsetCS+4])
		} else {
			res.Almacen = binary.BigEndian.Uint32(raw[r.OffsetCS : r.OffsetCS+4])
		}
		res.OK = res.Calculado == res.Almacen
	default:
		res.Error = "algoritmo no soportado: " + r.Algoritmo
	}
	return res
}
