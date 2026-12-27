// Clean-Room Bosch TriCore MED17 / EDC17 Checksum & RSA-1024 Customer Block Engine.
// Pure Go (CGO_ENABLED=0, zero external dependencies, zero proprietary vendor keys):
//   - Scans FADECAFE / CAFEAFFE / DEADBEEF block descriptor headers
//   - Non-reflected CRC-32 0x04C11DB7 (TriCore / MPEG-2 standard) & additive 32-bit block tables
//   - Pure-Go math/big RSA-1024 (e=3 / e=65537) verification and optional BYO/unlocked signing
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package binols

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"math/big"
)

const (
	TriCoreMagicFadecafe uint32 = 0xFADECAFE
	TriCoreMagicCafeaffe uint32 = 0xCAFEAFFE
	TriCoreMagicDeadbeef uint32 = 0xDEADBEEF
)

// TriCoreDescriptorBlock describe un bloque TriCore localizado mediante marcador FADECAFE/CAFEAFFE/DEADBEEF.
type TriCoreDescriptorBlock struct {
	Magic       uint32
	MagicName   string
	DescOff     uint64
	ChecksumOff uint64
	Start       uint64
	End         uint64 // exclusive
	AlgoName    string // "CRC32-0x04C11DB7" o "SUM32-LE"
	Stored      uint32
	Calculated  uint32
	Valid       bool
	HasInverse  bool
}

// TriCoreRSAResult resume la verificación matemática RSA-1024 (e=3) de un Customer Block.
type TriCoreRSAResult struct {
	Present   bool
	Valid     bool
	KeyBits   int
	Exponent  uint64
	DigestHex string
	Message   string
}

var triCoreCRC32Table = func() [256]uint32 {
	var t [256]uint32
	const poly uint32 = 0x04C11DB7
	for i := 0; i < 256; i++ {
		c := uint32(i) << 24
		for b := 0; b < 8; b++ {
			if (c & 0x80000000) != 0 {
				c = (c << 1) ^ poly
			} else {
				c <<= 1
			}
		}
		t[i] = c
	}
	return t
}()

// CRC32TriCore04C11DB7 calcula el CRC-32 no reflejado estándar de Bosch TriCore
// (polinomio 0x04C11DB7, init 0xFFFFFFFF, xorout 0x00000000, MSB-first).
func CRC32TriCore04C11DB7(data []byte) uint32 {
	crc := uint32(0xFFFFFFFF)
	for _, b := range data {
		idx := byte((crc >> 24) ^ uint32(b))
		crc = (crc << 8) ^ triCoreCRC32Table[idx]
	}
	return crc
}

func magicNameTriCore(m uint32) string {
	switch m {
	case TriCoreMagicFadecafe:
		return "FADECAFE"
	case TriCoreMagicCafeaffe:
		return "CAFEAFFE"
	case TriCoreMagicDeadbeef:
		return "DEADBEEF"
	default:
		return fmt.Sprintf("0x%08X", m)
	}
}

// EscanearTriCoreDescriptores busca descriptores FADECAFE / CAFEAFFE / DEADBEEF en la flash TriCore.
// Soporta formato 16B: [Magic LE][Start LE][End LE][CRC32-04C11DB7 LE]
// y formato 20B aditivo: [Magic LE][Start LE][End LE][Sum32 LE][~Sum32 LE].
func EscanearTriCoreDescriptores(buf []byte, baseImg uint64) []TriCoreDescriptorBlock {
	n := uint64(len(buf))
	if n < 0x1000 {
		return nil
	}
	var out []TriCoreDescriptorBlock
	var pref32 []uint32

	for off := uint64(0); off+16 <= n; off += 4 {
		mLE := binary.LittleEndian.Uint32(buf[off : off+4])
		mBE := binary.BigEndian.Uint32(buf[off : off+4])
		var magic uint32
		if mLE == TriCoreMagicFadecafe || mLE == TriCoreMagicCafeaffe || mLE == TriCoreMagicDeadbeef {
			magic = mLE
		} else if mBE == TriCoreMagicFadecafe || mBE == TriCoreMagicCafeaffe || mBE == TriCoreMagicDeadbeef {
			magic = mBE
		} else {
			continue
		}

		sRaw := uint64(binary.LittleEndian.Uint32(buf[off+4 : off+8]))
		eRaw := uint64(binary.LittleEndian.Uint32(buf[off+8 : off+12]))
		if eRaw <= sRaw || (eRaw-sRaw) < 0x40 || (eRaw-sRaw) > n {
			continue
		}

		// Mapear dirección TriCore flash (0x80000000 / 0xA0000000 / 0x00000000 / baseImg)
		fs, fe, ok := mapearRangoFlashTriCore(sRaw, eRaw, baseImg, n)
		if !ok || fe > n || fe <= fs {
			continue
		}
		// Evitar que el propio descriptor caiga dentro de su rango protegido si es CRC directo
		ckOff := off + 12
		if ckOff >= fs && ckOff+4 <= fe {
			continue
		}

		stored := binary.LittleEndian.Uint32(buf[ckOff : ckOff+4])
		// 1) Comprobar si hay pareja <Sum32, ~Sum32> de 20 bytes
		if off+20 <= n {
			inv := binary.LittleEndian.Uint32(buf[off+16 : off+20])
			if (stored^inv) == 0xFFFFFFFF && fs%4 == 0 && (fe-fs)%4 == 0 {
				if pref32 == nil {
					pref32 = buildPrefixSum32LE(buf)
				}
				calc := sumRangeDword(pref32, fs, fe)
				out = append(out, TriCoreDescriptorBlock{
					Magic:       magic,
					MagicName:   magicNameTriCore(magic),
					DescOff:     baseImg + off,
					ChecksumOff: baseImg + ckOff,
					Start:       baseImg + fs,
					End:         baseImg + fe,
					AlgoName:    "SUM32-LE",
					Stored:      stored,
					Calculated:  calc,
					Valid:       calc == stored,
					HasInverse:  true,
				})
				continue
			}
		}

		// 2) CRC-32 0x04C11DB7 no reflejado estándar TriCore
		calcCRC := CRC32TriCore04C11DB7(buf[fs:fe])
		out = append(out, TriCoreDescriptorBlock{
			Magic:       magic,
			MagicName:   magicNameTriCore(magic),
			DescOff:     baseImg + off,
			ChecksumOff: baseImg + ckOff,
			Start:       baseImg + fs,
			End:         baseImg + fe,
			AlgoName:    "CRC32-0x04C11DB7",
			Stored:      stored,
			Calculated:  calcCRC,
			Valid:       calcCRC == stored,
		})
	}
	return out
}

func mapearRangoFlashTriCore(sRaw, eRaw, baseImg, imgLen uint64) (fs, fe uint64, ok bool) {
	bases := []uint64{0, baseImg, 0x80000000, 0xA0000000}
	for _, b := range bases {
		if sRaw >= b && eRaw >= b {
			cs := sRaw - b
			ce := eRaw - b
			// Aceptar tanto end inclusivo (termina en 0x...F / impar) como exclusivo
			if ce < imgLen && (ce-cs+1)%4 == 0 && (ce%4 == 3) {
				ce++
			}
			if ce <= imgLen && ce > cs {
				return cs, ce, true
			}
		}
	}
	return 0, 0, false
}

// detectarTriCoreDescriptoresBloques convierte los descriptores TriCore al formato universal ResultadoEstructural.
func detectarTriCoreDescriptoresBloques(buf []byte, baseImg uint64) ResultadoEstructural {
	descs := EscanearTriCoreDescriptores(buf, baseImg)
	if len(descs) == 0 {
		return ResultadoEstructural{}
	}
	bloques := make([]BloqueEstructural, 0, len(descs))
	for _, d := range descs {
		alg := AlgoCRC32MPEG2
		if d.AlgoName == "SUM32-LE" {
			alg = AlgoSum32
		}
		bloques = append(bloques, BloqueEstructural{
			Familia:     "Bosch EDC17/MED17 TriCore",
			PerfilID:    "TRICORE_" + d.MagicName,
			Algoritmo:   alg,
			BigEndian:   false,
			Inverso:     d.HasInverse,
			Ancho:       4,
			ChecksumOff: d.ChecksumOff,
			Inicio:      d.Start,
			Fin:         d.End,
			Actual:      uint64(d.Stored),
			Esperado:    uint64(d.Calculated),
			Valido:      d.Valid,
		})
	}
	_, alertaRSA := DetectarFirmaTriCoreRSA(buf)
	adv := ""
	if alertaRSA {
		adv = "TriCore TPROT/RSA detected: CRC32/Sum32 blocks corrected; RSA signature requires unlocked bootloader or BYO key."
	}
	return ResultadoEstructural{
		Familia:     "Bosch EDC17/MED17 TriCore",
		Bloques:     ordenarBloquesEstructurales(bloques),
		AlertaRSA:   alertaRSA,
		Advertencia: adv,
	}
}

// VerificarFirmaRSATriCore verifica una firma RSA-1024 (e=3 o e=65537) usando math/big puro
// sobre el hash SHA-256 de payload (Customer Block / Boot Block).
func VerificarFirmaRSATriCore(payload, signature, modulus []byte, exponent uint64) TriCoreRSAResult {
	if exponent == 0 {
		exponent = 3
	}
	res := TriCoreRSAResult{
		Present:  len(signature) > 0 && len(modulus) > 0,
		KeyBits:  len(modulus) * 8,
		Exponent: exponent,
	}
	if !res.Present {
		res.Message = "No RSA modulus/signature provided."
		return res
	}
	digest := sha256.Sum256(payload)
	res.DigestHex = fmt.Sprintf("%X", digest[:])

	n := new(big.Int).SetBytes(modulus)
	if n.Sign() <= 0 {
		res.Message = "Invalid RSA modulus."
		return res
	}
	sig := new(big.Int).SetBytes(signature)
	e := new(big.Int).SetUint64(exponent)
	em := new(big.Int).Exp(sig, e, n)

	k := len(modulus)
	emBytes := make([]byte, k)
	raw := em.Bytes()
	if len(raw) <= k {
		copy(emBytes[k-len(raw):], raw)
	}
	// Comprobar formato PKCS#1 v1.5 simplificado o coincidencia directa de los últimos 32 bytes con SHA-256
	if k >= 32 && equalBytes32(emBytes[k-32:], digest[:]) {
		res.Valid = true
		res.Message = fmt.Sprintf("RSA-%d (e=%d) signature VALID.", res.KeyBits, exponent)
		return res
	}
	res.Valid = false
	res.Message = fmt.Sprintf("RSA-%d (e=%d) signature MISMATCH (expected SHA-256 tail).", res.KeyBits, exponent)
	return res
}

// FirmarBloqueRSATriCore calcula una firma RSA clean-room (m^d mod N) usando math/big puro
// cuando el usuario dispone de clave privada propia (Customer Block de banco/desarrollo o bootloader desbloqueado).
func FirmarBloqueRSATriCore(payload, privateExpD, modulus []byte) ([]byte, error) {
	if len(modulus) < 64 || len(privateExpD) == 0 {
		return nil, fmt.Errorf("RSA modulus (>=512-bit) and private exponent are required")
	}
	k := len(modulus)
	digest := sha256.Sum256(payload)
	// Empaquetado determinista PKCS#1 v1.5 padding: 0x00 0x01 0xFF...0xFF 0x00 || SHA256(payload)
	if k < 44 {
		return nil, fmt.Errorf("modulus too small for SHA-256 padding")
	}
	em := make([]byte, k)
	em[0] = 0x00
	em[1] = 0x01
	padEnd := k - 33
	for i := 2; i < padEnd; i++ {
		em[i] = 0xFF
	}
	em[padEnd] = 0x00
	copy(em[k-32:], digest[:])

	m := new(big.Int).SetBytes(em)
	d := new(big.Int).SetBytes(privateExpD)
	n := new(big.Int).SetBytes(modulus)
	sig := new(big.Int).Exp(m, d, n)

	out := make([]byte, k)
	sb := sig.Bytes()
	if len(sb) > k {
		return nil, fmt.Errorf("signature overflow")
	}
	copy(out[k-len(sb):], sb)
	return out, nil
}

func equalBytes32(a, b []byte) bool {
	if len(a) != 32 || len(b) != 32 {
		return false
	}
	var diff byte
	for i := 0; i < 32; i++ {
		diff |= a[i] ^ b[i]
	}
	return diff == 0
}
