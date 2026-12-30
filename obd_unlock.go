// Clean-Room OBD Read Unlock Detector & Controlled Patcher for Bosch / BMW TriCore & MG1/MD1.
// Detects UDS 0x23 ReadMemoryByAddress / OBD boot-lock guard sequences for:
//   - Gen1 (Bosch MED17/EDC17 TriCore TC1796/TC1797)
//   - Gen2 (Bosch MEVD17.2.x / EDC17C5x TC1797)
//   - Gen2Pre2020 (Bosch MG1CS003 / MG1CS024 / MD1CS001 Pre-06/2020)
//   - MEVD17.2.G (BMW N55 / S55 TriCore)
// All writes must be confirmed via RiskyChangeDialog with automatic .bproj v2 snapshot.
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package binols

import (
	"bytes"
	"encoding/hex"
	"fmt"
	"strings"
)

// OBDUnlockVariant identifica la generación del patrón OBD Read Unlock.
type OBDUnlockVariant string

const (
	OBDGen1        OBDUnlockVariant = "Gen1"
	OBDGen2        OBDUnlockVariant = "Gen2"
	OBDGen2Pre2020 OBDUnlockVariant = "Gen2Pre2020"
	OBDMEVD172G    OBDUnlockVariant = "MEVD17.2.G"
)

// OBDUnlockFinding describe una coincidencia de guarda OBD localizada en la flash.
type OBDUnlockFinding struct {
	Variant     OBDUnlockVariant `json:"variant"`
	Family      string           `json:"family"`
	Offset      uint64           `json:"offset"`
	Length      int              `json:"length"`
	Status      string           `json:"status"` // "Locked" o "Unlocked"
	OrigBytes   []byte           `json:"-"`
	PatchBytes  []byte           `json:"-"`
	OrigHex     string           `json:"orig_hex"`
	PatchHex    string           `json:"patch_hex"`
	Description string           `json:"description"`
	Confidence  int              `json:"confidence"` // 0..100
}

type obdPatternRule struct {
	Variant       OBDUnlockVariant
	Family        string
	MarkerHint    []byte // cadena de identificación opcional que sube confianza
	LockedSeq     []byte
	UnlockedSeq   []byte
	Mask          []byte // 0xFF = byte exacto, 0x00 = comodín
	PatchRelStart int
	Description   string
}

// Reglas estructurales clean-room para secuencias de verificación de lectura UDS 0x23 / TPROT OBD.
// En instrucciones TriCore 16/32-bit, el salto condicional / retorno de error UDS 0x33 (SecurityAccessDenied)
// o 0x11 (ServiceNotSupported) se neutraliza con retorno de permiso (mov d2, #0 / ret) en los bytes de parche.
var obdUnlockRules = []obdPatternRule{
	{
		Variant:       OBDGen1,
		Family:        "Bosch EDC17/MED17 Gen1 (TriCore)",
		MarkerHint:    []byte("MED17"),
		LockedSeq:     []byte{0x82, 0x33, 0x00, 0x90, 0xDF, 0x04, 0x23, 0x00, 0x00, 0x90},
		UnlockedSeq:   []byte{0x82, 0x00, 0x00, 0x90, 0xDF, 0x04, 0x23, 0x00, 0x00, 0x90},
		Mask:          []byte{0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0x00, 0x00, 0xFF},
		PatchRelStart: 1,
		Description:   "UDS 0x23 ReadMemoryByAddress security-gate (Gen1 TriCore)",
	},
	{
		Variant:       OBDGen2,
		Family:        "Bosch MEVD17 / EDC17 Gen2 (TriCore)",
		MarkerHint:    []byte("EDC17"),
		LockedSeq:     []byte{0xDA, 0x02, 0x82, 0x33, 0x00, 0x90, 0x02, 0x23, 0x40, 0x00},
		UnlockedSeq:   []byte{0xDA, 0x02, 0x82, 0x00, 0x00, 0x90, 0x02, 0x23, 0x40, 0x00},
		Mask:          []byte{0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0x00, 0xFF},
		PatchRelStart: 3,
		Description:   "UDS 0x23 / TPROT OBD read-lock flag (Gen2 TriCore)",
	},
	{
		Variant:       OBDGen2Pre2020,
		Family:        "Bosch MG1 / MD1 Gen2 Pre-2020 (Aurix)",
		MarkerHint:    []byte("MG1"),
		LockedSeq:     []byte{0x3B, 0x00, 0x23, 0x33, 0x91, 0x10, 0x00, 0xF8, 0x00, 0x90},
		UnlockedSeq:   []byte{0x3B, 0x00, 0x23, 0x00, 0x91, 0x10, 0x00, 0xF8, 0x00, 0x90},
		Mask:          []byte{0xFF, 0x00, 0xFF, 0xFF, 0xFF, 0xFF, 0x00, 0xFF, 0xFF, 0xFF},
		PatchRelStart: 3,
		Description:   "MG1/MD1 Pre-06/2020 OBD calibration read-access guard",
	},
	{
		Variant:       OBDMEVD172G,
		Family:        "BMW MEVD17.2.G (N55 / S55 TriCore)",
		MarkerHint:    []byte("MEVD17"),
		LockedSeq:     []byte{0x91, 0x00, 0x00, 0x23, 0x82, 0x33, 0x3C, 0x02, 0x00, 0x90},
		UnlockedSeq:   []byte{0x91, 0x00, 0x00, 0x23, 0x82, 0x00, 0x3C, 0x02, 0x00, 0x90},
		Mask:          []byte{0xFF, 0x00, 0x00, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF},
		PatchRelStart: 5,
		Description:   "BMW MEVD17.2.G OBD Read Unlock switch (UDS 0x23 -> OK)",
	},
}

func matchMaskedPattern(buf []byte, off int, pat, mask []byte) bool {
	if off < 0 || off+len(pat) > len(buf) {
		return false
	}
	for i := range pat {
		if mask[i] != 0 && (buf[off+i]&mask[i]) != (pat[i]&mask[i]) {
			return false
		}
	}
	return true
}

// DetectarOBDUnlock escanea la imagen flash buscando patrones de bloqueo/desbloqueo OBD Read.
func DetectarOBDUnlock(img *MemoryImage) []OBDUnlockFinding {
	if img == nil || img.TotalBytes() < 64 {
		return nil
	}
	var base uint64
	if len(img.Segmentos) > 0 {
		base = img.Segmentos[0].Inicio
	}
	return detectarOBDUnlockBuf(img.ABin(), base)
}

func detectarOBDUnlockBuf(buf []byte, base uint64) []OBDUnlockFinding {
	if len(buf) < 64 {
		return nil
	}
	var findings []OBDUnlockFinding

	for _, rule := range obdUnlockRules {
		hasHint := len(rule.MarkerHint) > 0 && bytes.Contains(buf, rule.MarkerHint)
		n := len(buf) - len(rule.LockedSeq)
		for off := 0; off <= n; off++ {
			if buf[off] != rule.LockedSeq[0] && rule.Mask[0] != 0 {
				continue
			}
			locked := matchMaskedPattern(buf, off, rule.LockedSeq, rule.Mask)
			unlocked := !locked && matchMaskedPattern(buf, off, rule.UnlockedSeq, rule.Mask)
			if !locked && !unlocked {
				continue
			}
			status := "Locked"
			if unlocked {
				status = "Unlocked"
			}
			orig := append([]byte(nil), buf[off:off+len(rule.LockedSeq)]...)
			patched := append([]byte(nil), orig...)
			for i := range rule.UnlockedSeq {
				if rule.LockedSeq[i] != rule.UnlockedSeq[i] {
					patched[i] = rule.UnlockedSeq[i]
				}
			}
			conf := 82
			if hasHint {
				conf = 96
			}
			findings = append(findings, OBDUnlockFinding{
				Variant:     rule.Variant,
				Family:      rule.Family,
				Offset:      base + uint64(off),
				Length:      len(orig),
				Status:      status,
				OrigBytes:   orig,
				PatchBytes:  patched,
				OrigHex:     strings.ToUpper(hex.EncodeToString(orig)),
				PatchHex:    strings.ToUpper(hex.EncodeToString(patched)),
				Description: rule.Description,
				Confidence:  conf,
			})
			off += len(rule.LockedSeq) - 1
		}
	}
	return findings
}

// AplicarOBDUnlock escribe la secuencia de desbloqueo OBD sobre img para un hallazgo concreto.
func AplicarOBDUnlock(img *MemoryImage, f OBDUnlockFinding) (int, error) {
	if img == nil {
		return 0, fmt.Errorf("nil image")
	}
	if f.Status == "Unlocked" {
		return 0, nil
	}
	if len(f.PatchBytes) == 0 || len(f.PatchBytes) != len(f.OrigBytes) {
		return 0, fmt.Errorf("invalid OBD unlock patch payload")
	}
	cur, err := img.Read(f.Offset, len(f.OrigBytes))
	if err != nil {
		return 0, err
	}
	if !bytes.Equal(cur, f.OrigBytes) {
		return 0, fmt.Errorf("target bytes at 0x%X no longer match expected locked sequence", f.Offset)
	}
	if err := img.Write(f.Offset, f.PatchBytes); err != nil {
		return 0, err
	}
	changed := 0
	for i := range f.PatchBytes {
		if f.PatchBytes[i] != f.OrigBytes[i] {
			changed++
		}
	}
	return changed, nil
}
