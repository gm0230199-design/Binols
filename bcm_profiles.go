// Clean-Room Body Control Module (BCM) DFlash Decoder Framework for Binols 7.2.2.
// Starts with Porsche / Continental BCM DFlash (16 KB = 0x4000 bytes, also supports 32/64 KB):
//   - Decodes Porsche Part Number (7PP.907.064.*, 991.618.*, 970.618.*, 95B.907.*, 9P1.*)
//   - Validates & extracts 17-char ISO 3779 VIN
//   - Extracts Continental / Temic supplier, HW/SW version strings
//   - Verifies CRC-16 CCITT integrity of configuration DFlash blocks
// Extensible registry for additional BCM/TCU modules.
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package binols

import (
	"encoding/binary"
	"fmt"
	"strings"
)

// BCMBlockInfo describe un bloque lógico dentro de la DFlash del BCM.
type BCMBlockInfo struct {
	Name        string `json:"name"`
	Offset      uint64 `json:"offset"`
	Size        int    `json:"size"`
	CRC16Stored uint16 `json:"crc16_stored"`
	CRC16Calc   uint16 `json:"crc16_calc"`
	CRCValid    bool   `json:"crc_valid"`
	NonEmpty    bool   `json:"non_empty"`
	Summary     string `json:"summary"`
}

// BCMDecodeResult contiene todos los metadatos decodificados del módulo BCM.
type BCMDecodeResult struct {
	ProfileID    string         `json:"profile_id"`
	Manufacturer string         `json:"manufacturer"`
	ModuleName   string         `json:"module_name"`
	DumpSize     int            `json:"dump_size"`
	PartNumber   string         `json:"part_number"`
	VIN          string         `json:"vin"`
	HardwareVer  string         `json:"hardware_ver"`
	SoftwareVer  string         `json:"software_ver"`
	Supplier     string         `json:"supplier"`
	Blocks       []BCMBlockInfo `json:"blocks"`
	ValidBlocks  int            `json:"valid_blocks"`
	ActiveBlocks int            `json:"active_blocks"`
	Warnings     []string       `json:"warnings,omitempty"`
	Detected     bool           `json:"detected"`
}

// EsVINValidoISO3779 valida un VIN de 17 caracteres alfanuméricos sin I, O ni Q.
func EsVINValidoISO3779(s string) bool {
	if len(s) != 17 {
		return false
	}
	hasAlpha, hasDigit := false, false
	for i := 0; i < 17; i++ {
		c := s[i]
		if c == 'I' || c == 'O' || c == 'Q' {
			return false
		}
		if c >= 'A' && c <= 'Z' {
			hasAlpha = true
		} else if c >= '0' && c <= '9' {
			hasDigit = true
		} else {
			return false
		}
	}
	// WMI Porsche típico (WP0, WP1) o general ISO 3779 (letras + dígitos, últimos 4 dígitos numéricos)
	if !hasAlpha || !hasDigit {
		return false
	}
	for i := 13; i < 17; i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func extraerCadenasASCII(data []byte, minLen int) []string {
	var out []string
	start := -1
	for i, b := range data {
		printable := b >= 0x20 && b <= 0x7E
		if printable && start < 0 {
			start = i
		} else if !printable && start >= 0 {
			if i-start >= minLen {
				out = append(out, strings.TrimSpace(string(data[start:i])))
			}
			start = -1
		}
	}
	if start >= 0 && len(data)-start >= minLen {
		out = append(out, strings.TrimSpace(string(data[start:])))
	}
	return out
}

func extraerVINDeBuffer(data []byte) string {
	// Primero priorizar WMI Porsche WP0 / WP1
	for i := 0; i+17 <= len(data); i++ {
		if data[i] == 'W' && data[i+1] == 'P' && (data[i+2] == '0' || data[i+2] == '1') {
			cand := string(data[i : i+17])
			if EsVINValidoISO3779(cand) {
				return cand
			}
		}
	}
	// Fallback general ISO 3779
	for i := 0; i+17 <= len(data); i++ {
		c0 := data[i]
		if !((c0 >= 'A' && c0 <= 'Z') || (c0 >= '1' && c0 <= '9')) {
			continue
		}
		cand := string(data[i : i+17])
		if EsVINValidoISO3779(cand) {
			return cand
		}
	}
	return ""
}

func esBloqueVacioFF00(b []byte) bool {
	if len(b) == 0 {
		return true
	}
	first := b[0]
	if first != 0x00 && first != 0xFF {
		return false
	}
	for _, v := range b[1:] {
		if v != first {
			return false
		}
	}
	return true
}

func crc16CCITTBCM(b []byte) uint16 {
	var crc uint16 = 0xFFFF
	for _, v := range b {
		crc ^= uint16(v) << 8
		for bit := 0; bit < 8; bit++ {
			if (crc & 0x8000) != 0 {
				crc = (crc << 1) ^ 0x1021
			} else {
				crc <<= 1
			}
		}
	}
	return crc
}

// DecodificarBCM analiza un volcado DFlash de módulo BCM (Porsche/Continental 16 KB, 32 KB o 64 KB).
func DecodificarBCM(data []byte) *BCMDecodeResult {
	res := &BCMDecodeResult{
		DumpSize: len(data),
	}
	if len(data) == 0 {
		res.Warnings = append(res.Warnings, "Empty buffer")
		return res
	}

	strs := extraerCadenasASCII(data, 4)
	upperJoined := strings.ToUpper(strings.Join(strs, " | "))

	// Detección de proveedor, fabricante y nº de pieza Porsche/Continental
	porschePrefixes := []string{"7PP907064", "7PP.907.064", "991618", "991.618", "970618", "970.618", "95B907", "95B.907", "9P1907", "9P1.907"}
	for _, s := range strs {
		su := strings.ToUpper(strings.TrimSpace(s))
		if res.PartNumber == "" {
			for _, pp := range porschePrefixes {
				if idx := strings.Index(su, pp); idx >= 0 {
					pn := strings.Fields(su[idx:])[0]
					if len(pn) > 18 {
						pn = pn[:18]
					}
					res.PartNumber = pn
					break
				}
			}
		}
		if res.Supplier == "" {
			if strings.Contains(su, "CONTINENTAL") {
				res.Supplier = "Continental"
			} else if strings.Contains(su, "TEMIC") {
				res.Supplier = "Temic / Continental"
			} else if strings.Contains(su, "SIEMENS") {
				res.Supplier = "Siemens VDO"
			}
		}
		if res.HardwareVer == "" && (strings.HasPrefix(su, "HW:") || strings.HasPrefix(su, "HW ") || strings.HasPrefix(su, "H0") || strings.HasPrefix(su, "H1") || strings.HasPrefix(su, "H2")) {
			tok := strings.Fields(su)[0]
			if len(tok) <= 12 {
				res.HardwareVer = strings.TrimPrefix(strings.TrimPrefix(su, "HW:"), "HW ")
				if len(res.HardwareVer) > 12 {
					res.HardwareVer = res.HardwareVer[:12]
				}
			}
		}
		if res.SoftwareVer == "" && (strings.HasPrefix(su, "SW:") || strings.HasPrefix(su, "SW ") || strings.HasPrefix(su, "S0") || strings.HasPrefix(su, "S1") || strings.HasPrefix(su, "S2")) {
			res.SoftwareVer = strings.TrimPrefix(strings.TrimPrefix(su, "SW:"), "SW ")
			if len(res.SoftwareVer) > 12 {
				res.SoftwareVer = res.SoftwareVer[:12]
			}
		}
	}

	res.VIN = extraerVINDeBuffer(data)

	isPorscheSize := len(data) == 0x4000 || len(data) == 0x8000 || len(data) == 0x10000
	isPorscheBrand := strings.Contains(upperJoined, "PORSCHE") ||
		strings.Contains(upperJoined, "BCM") ||
		strings.HasPrefix(res.VIN, "WP0") ||
		strings.HasPrefix(res.VIN, "WP1") ||
		res.PartNumber != ""

	if isPorscheSize && (isPorscheBrand || res.Supplier != "") {
		res.Detected = true
		res.ProfileID = "PORSCHE_CONTINENTAL_BCM_DFLASH"
		res.Manufacturer = "Porsche"
		if res.Supplier == "" {
			res.Supplier = "Continental"
		}
		res.ModuleName = fmt.Sprintf("Porsche / %s BCM DFlash (%d KB)", res.Supplier, len(data)/1024)
	} else {
		res.ProfileID = "GENERIC_BCM_DFLASH"
		res.ModuleName = fmt.Sprintf("Generic Body Module Dump (%d B)", len(data))
		if !isPorscheSize {
			res.Warnings = append(res.Warnings, fmt.Sprintf("Expected 16 KB (0x4000) Porsche/Continental BCM DFlash; got %d B.", len(data)))
		}
	}

	// Analizar bloques lógicos de 1024 B (16 bloques en DFlash de 16 KB) comprobando CRC-16 CCITT (BE o LE al final del bloque)
	blockSize := 0x400
	if len(data) < blockSize {
		blockSize = len(data)
	}
	blockNames := []string{
		"Boot / Module ID", "VIN & Vehicle Coding", "Immobilizer / Key Table", "Key Learning Mirror",
		"Central Locking & Alarm", "Exterior Lighting Config", "Interior & Comfort", "CAN Gateway Routing",
		"Wiper / Rain Sensor", "TPMS & Tire Config", "Diagnostic & Fault Log", "Calibration Mirror A",
		"Calibration Mirror B", "EEPROM Emulation Ring A", "EEPROM Emulation Ring B", "Trailer / Reserved",
	}
	for off, idx := 0, 0; off+blockSize <= len(data) && idx < 64; off, idx = off+blockSize, idx+1 {
		blk := data[off : off+blockSize]
		nonEmpty := !esBloqueVacioFF00(blk)
		name := fmt.Sprintf("Block %02d", idx)
		if idx < len(blockNames) {
			name = blockNames[idx]
		}
		calc := crc16CCITTBCM(blk[:blockSize-2])
		storedBE := binary.BigEndian.Uint16(blk[blockSize-2:])
		storedLE := binary.LittleEndian.Uint16(blk[blockSize-2:])
		stored := storedBE
		valid := false
		if nonEmpty {
			res.ActiveBlocks++
			if storedBE == calc {
				valid = true
				stored = storedBE
			} else if storedLE == calc {
				valid = true
				stored = storedLE
			}
			if valid {
				res.ValidBlocks++
			}
		}
		sum := "Empty (0xFF/0x00)"
		if nonEmpty {
			if valid {
				sum = fmt.Sprintf("Active · CRC16 OK (0x%04X)", calc)
			} else {
				sum = fmt.Sprintf("Active · Raw/Custom CRC (stored 0x%04X, ccitt 0x%04X)", stored, calc)
			}
		}
		res.Blocks = append(res.Blocks, BCMBlockInfo{
			Name:        name,
			Offset:      uint64(off),
			Size:        blockSize,
			CRC16Stored: stored,
			CRC16Calc:   calc,
			CRCValid:    valid,
			NonEmpty:    nonEmpty,
			Summary:     sum,
		})
	}
	return res
}

// FormatearResumenBCM genera un resumen legible estructurado del análisis BCM.
func FormatearResumenBCM(r *BCMDecodeResult) string {
	if r == nil {
		return "No BCM dump loaded."
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "Module: %s (%s)\n", r.ModuleName, r.ProfileID)
	fmt.Fprintf(&sb, "Part Number: %s | VIN: %s\n", fallbackDash(r.PartNumber), fallbackDash(r.VIN))
	fmt.Fprintf(&sb, "Supplier: %s | HW: %s | SW: %s\n", fallbackDash(r.Supplier), fallbackDash(r.HardwareVer), fallbackDash(r.SoftwareVer))
	fmt.Fprintf(&sb, "Blocks: %d total | %d active | %d CRC16 verified\n", len(r.Blocks), r.ActiveBlocks, r.ValidBlocks)
	for _, w := range r.Warnings {
		fmt.Fprintf(&sb, "Warning: %s\n", w)
	}
	return sb.String()
}

func fallbackDash(s string) string {
	if strings.TrimSpace(s) == "" {
		return "-"
	}
	return s
}
