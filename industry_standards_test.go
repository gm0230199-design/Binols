// Industry Standards Compliance, Security (OWASP/CWE) & ISO/IEC 25010 Benchmark Suite for Binols 7.2.2.
//
// Standards verified:
//   - ASAM MCD-2 MC (ASAP2 1.61) A2L round-trip & physical/raw COMPU_METHOD conversions
//   - Intel HEX (IHEX32) & Motorola S-Record (S19/S28/S37) byte-exact round-trip & checksum rejection
//   - IEEE 754 Binary32 / Binary64 (Big-Endian & Little-Endian) + signed/unsigned integer encodings
//   - SAE J2012 Diagnostic Trouble Codes (P/C/B/U) & reversible DTC switch management
//   - Checksum standards: CRC-32 IEEE, CRC-32 TriCore/MPEG-2 (0x04C11DB7), Bosch ME7 Multipoint+Main,
//     Bosch TriCore FADECAFE descriptor + RSA-1024 signature verification & tamper detection
//   - OWASP / CWE Security: CWE-22 Zip-Slip, CWE-409 Zip-Bomb, CWE-918 Anti-SSRF,
//     Lua 5.4 Zero-Trust Sandbox (CWE-94 / CWE-400), TUF-lite Ed25519 & SHA-256 PoW
//   - ISO/IEC 25010 Performance Benchmarks
package binols

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/rsa"
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"math"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"binols/neural"
)

// ============================================================================
// 1. ASAM MCD-2 MC (ASAP2 1.61) COMPLIANCE
// ============================================================================

func TestIndustryStandard_ASAM_ASAP2_RoundTrip(t *testing.T) {
	u64 := func(v uint64) *uint64 { return &v }
	f64 := func(v float64) *float64 { return &v }

	ecuOrig := &Ecu{
		Nombre:       "STD_ECU_TEST",
		ModuleNombre: "MED17_STD",
		Caracteristicas: []Characteristic{
			{
				Nombre:      "KFZW_IGNITION",
				Descripcion: "Main ignition timing map",
				TipoASAP2:   "MAP",
				Address:     u64(0x0100),
				Format:      FormatSWord,
				ByteOrder:   "MSB_FIRST", // LoHi interno -> ASAP2 MSB_LAST
				Unit:        "deg",
				Dims:        []int{4, 4},
				Lower:       f64(-20.0),
				Upper:       f64(60.0),
				Conversion:  "CM_IGN",
				AxisXName:   "nmot",
				AxisXUnit:   "rpm",
				AxisX:       []float64{800, 2000, 4000, 6000},
				AxisYName:   "rl",
				AxisYUnit:   "%",
				AxisY:       []float64{20, 50, 80, 100},
			},
			{
				Nombre:      "KL_BOOST_LIMIT",
				Descripcion: "Boost pressure curve",
				TipoASAP2:   "CURVE",
				Address:     u64(0x0200),
				Format:      FormatUWord,
				ByteOrder:   "MSB_LAST", // HiLo interno -> ASAP2 MSB_FIRST
				Unit:        "mbar",
				Dims:        []int{5},
				Lower:       f64(0),
				Upper:       f64(3500),
				Conversion:  "CM_MBAR",
				AxisXName:   "nmot",
				AxisXUnit:   "rpm",
				AxisX:       []float64{1000, 2000, 3000, 4000, 5000},
			},
			{
				Nombre:      "C_RPM_MAX",
				Descripcion: "Rev limiter scalar",
				TipoASAP2:   "VALUE",
				Address:     u64(0x0300),
				Format:      FormatUWord,
				ByteOrder:   "MSB_FIRST",
				Unit:        "rpm",
				Dims:        []int{1},
				Lower:       f64(4000),
				Upper:       f64(8500),
				Conversion:  "CM_RPM",
			},
		},
		CompuMethods: map[string]CompuMethod{
			"CM_IGN": {
				Nombre:         "CM_IGN",
				ConversionType: "RAT_FUNC",
				Unit:           "deg",
				Coeffs:         [6]float64{0, 1, 0, 0, 0, 0.75}, // PHYS = 0.75 * INT
				TieneCoeffs:    true,
			},
			"CM_MBAR": {
				Nombre:         "CM_MBAR",
				ConversionType: "LINEAR",
				Unit:           "mbar",
				CoeffsLinear:   [2]float64{0.0390625, 0},
				TieneLinear:    true,
			},
			"CM_RPM": {
				Nombre:         "CM_RPM",
				ConversionType: "LINEAR",
				Unit:           "rpm",
				CoeffsLinear:   [2]float64{0.25, 0},
				TieneLinear:    true,
			},
		},
	}

	// Verificar matemática RAT_FUNC, LINEAR y Reciprocal en CompuMethod
	cmIgn := ecuOrig.CompuMethods["CM_IGN"]
	if got := cmIgn.AValorFisico(40); math.Abs(got-30.0) > 1e-6 {
		t.Fatalf("RAT_FUNC AValorFisico(40)=%v, want 30.0", got)
	}
	if got := cmIgn.AValorCrudo(30.0); math.Abs(got-40.0) > 1e-6 {
		t.Fatalf("RAT_FUNC AValorCrudo(30)=%v, want 40.0", got)
	}
	cmRecip := CompuMethod{
		Nombre:         "CM_RECIP",
		ConversionType: "RAT_FUNC",
		Coeffs:         [6]float64{0, 0, 60000000, 0, 1, 0}, // PHYS = 60e6 / INT
		TieneCoeffs:    true,
	}
	if got := cmRecip.AValorFisico(20000); math.Abs(got-3000.0) > 1e-6 {
		t.Fatalf("RECIPROCAL AValorFisico(20000)=%v, want 3000.0", got)
	}
	if got := cmRecip.AValorCrudo(3000.0); math.Abs(got-20000.0) > 1e-6 {
		t.Fatalf("RECIPROCAL AValorCrudo(3000)=%v, want 20000.0", got)
	}

	// Exportar a texto ASAP2 1.61 y re-parsear
	txt, err := GenerarTextoA2L(ecuOrig)
	if err != nil {
		t.Fatalf("GenerarTextoA2L failed: %v", err)
	}
	if !strings.Contains(txt, "ASAP2_VERSION 1 61") {
		t.Errorf("A2L export missing ASAP2_VERSION 1 61 header")
	}

	parsedA2L, err := ParseA2l(txt)
	if err != nil {
		t.Fatalf("ParseA2l round-trip failed: %v", err)
	}
	ecuRT := EcuDesdeA2l(parsedA2L)
	if len(ecuRT.Caracteristicas) != len(ecuOrig.Caracteristicas) {
		t.Fatalf("round-trip characteristics=%d, want %d", len(ecuRT.Caracteristicas), len(ecuOrig.Caracteristicas))
	}

	kfzw := ecuRT.Characteristic("KFZW_IGNITION")
	if kfzw == nil {
		t.Fatalf("KFZW_IGNITION missing after ASAP2 round-trip")
	}
	if kfzw.Address == nil || *kfzw.Address != 0x0100 {
		t.Fatalf("KFZW_IGNITION address mismatch: %v", kfzw.Address)
	}
	if kfzw.Format != FormatSWord {
		t.Fatalf("KFZW_IGNITION format=%v, want SWORD", kfzw.Format)
	}
	if len(kfzw.Dims) < 2 || kfzw.Dims[0] != 4 || kfzw.Dims[1] != 4 {
		t.Fatalf("KFZW_IGNITION dims=%v, want [4 4] or [4 4 1]", kfzw.Dims)
	}
	if kfzw.ByteOrder != "MSB_FIRST" {
		t.Fatalf("KFZW_IGNITION byteOrder=%q, want MSB_FIRST (LoHi)", kfzw.ByteOrder)
	}

	kl := ecuRT.Characteristic("KL_BOOST_LIMIT")
	if kl == nil || kl.ByteOrder != "MSB_LAST" {
		t.Fatalf("KL_BOOST_LIMIT Big-Endian round-trip failed: %+v", kl)
	}
}

// ============================================================================
// 2. INTEL HEX (IHEX32) & MOTOROLA S-RECORD (S19/S28/S37)
// ============================================================================

func TestIndustryStandard_IntelHEX_And_SRecord(t *testing.T) {
	// Imagen > 64 KiB para forzar registros tipo 04 (Extended Linear Address en IHEX32) y S2/S3 en S-Record
	raw := make([]byte, 0x18040)
	for i := range raw {
		raw[i] = byte((i*31 + 17) & 0xFF)
	}
	img := DesdeBin(raw, 0x08000000)

	// --- Intel HEX IHEX32 ---
	ihex := img.AIntelHex()
	if !strings.Contains(ihex, ":020000040800") || !strings.Contains(ihex, ":020000040801") {
		t.Fatalf("IHEX32 missing Extended Linear Address (type 04) records for 32-bit flash addressing")
	}
	if !strings.Contains(ihex, ":00000001FF") {
		t.Fatalf("IHEX32 missing EOF record :00000001FF")
	}
	imgIhex, err := DesdeIntelHex(ihex)
	if err != nil {
		t.Fatalf("DesdeIntelHex failed: %v", err)
	}
	if !bytes.Equal(imgIhex.ABin(), raw) {
		t.Fatalf("IHEX32 round-trip byte mismatch")
	}

	// Rechazo de checksum de línea corrupto en IHEX
	corruptIhex := strings.Replace(ihex, ":00000001FF", ":00000001FE", 1)
	if _, err := DesdeIntelHex(corruptIhex); err == nil {
		t.Fatalf("DesdeIntelHex accepted corrupted line checksum (0xFE instead of 0xFF)")
	}

	// --- Motorola S-Record (S37 para direcciones 32-bit) ---
	srec := img.ASRecord()
	if !strings.Contains(srec, "S3") {
		t.Fatalf("ASRecord missing S3 (32-bit address) records for base 0x08000000")
	}
	imgSrec, err := DesdeSRecord(srec)
	if err != nil {
		t.Fatalf("DesdeSRecord failed: %v", err)
	}
	if !bytes.Equal(imgSrec.ABin(), raw) {
		t.Fatalf("S-Record round-trip byte mismatch")
	}

	// Rechazo de checksum de línea corrupto en S-Record
	lines := strings.Split(strings.TrimSpace(srec), "\n")
	if len(lines) < 3 {
		t.Fatalf("unexpectedly short S-Record output")
	}
	ln := strings.TrimSpace(lines[1])
	last := ln[len(ln)-1]
	if last == '0' {
		ln = ln[:len(ln)-1] + "1"
	} else {
		ln = ln[:len(ln)-1] + "0"
	}
	lines[1] = ln
	if _, err := DesdeSRecord(strings.Join(lines, "\n")); err == nil {
		t.Fatalf("DesdeSRecord accepted corrupted record checksum")
	}
}

// ============================================================================
// 3. IEEE 754 FLOAT32 / FLOAT64 & INTEGER ENCODINGS
// ============================================================================

func TestIndustryStandard_IEEE754_And_Integers(t *testing.T) {
	img := DesdeBin(make([]byte, 256), 0)

	// IEEE 754 Binary32 & Binary64 en LoHi (MSB_FIRST interno) y HiLo (MSB_LAST interno)
	testF32 := []float32{0.0, -0.0, 1.0, -123.456, 3.1415927, 1e-38, 3.402823e38}
	for _, bo := range []string{"MSB_FIRST", "MSB_LAST"} {
		for i, want := range testF32 {
			addr := uint64(i * 8)
			if err := EscribirValorReal(img, addr, FormatFloat, bo, float64(want)); err != nil {
				t.Fatalf("EscribirValorReal f32 (%s) err: %v", bo, err)
			}
			v, err := LeerValor(img, addr, FormatFloat, bo, 4)
			if err != nil {
				t.Fatalf("LeerValor f32 (%s) err: %v", bo, err)
			}
			got := float32(v.Real)
			if math.Float32bits(got) != math.Float32bits(want) {
				t.Fatalf("IEEE754 f32 bit mismatch (%s): got %08X want %08X", bo, math.Float32bits(got), math.Float32bits(want))
			}
		}
	}

	testF64 := []float64{0.0, -1.0, math.Pi, -1e-300, 1.7976931348623157e308}
	for _, bo := range []string{"MSB_FIRST", "MSB_LAST"} {
		for i, want := range testF64 {
			addr := uint64(128 + i*8)
			if err := EscribirValorReal(img, addr, FormatDouble, bo, want); err != nil {
				t.Fatalf("EscribirValorReal f64 (%s) err: %v", bo, err)
			}
			v, err := LeerValor(img, addr, FormatDouble, bo, 8)
			if err != nil {
				t.Fatalf("LeerValor f64 (%s) err: %v", bo, err)
			}
			if math.Float64bits(v.Real) != math.Float64bits(want) {
				t.Fatalf("IEEE754 f64 bit mismatch (%s): got %016X want %016X", bo, math.Float64bits(v.Real), math.Float64bits(want))
			}
		}
	}

	// Verificación de representación de bytes exacta IEEE 754: 1.0f = 0x3F800000
	if err := EscribirValorReal(img, 0, FormatFloat, "MSB_LAST", 1.0); err != nil {
		t.Fatal(err)
	}
	bBE, _ := img.Read(0, 4)
	if !bytes.Equal(bBE, []byte{0x3F, 0x80, 0x00, 0x00}) {
		t.Fatalf("IEEE754 1.0f BE bytes=%X, want 3F800000", bBE)
	}
	if err := EscribirValorReal(img, 0, FormatFloat, "MSB_FIRST", 1.0); err != nil {
		t.Fatal(err)
	}
	bLE, _ := img.Read(0, 4)
	if !bytes.Equal(bLE, []byte{0x00, 0x00, 0x80, 0x3F}) {
		t.Fatalf("IEEE754 1.0f LE bytes=%X, want 0000803F", bLE)
	}
}

// ============================================================================
// 4. SAE J2012 DTC COMPLIANCE
// ============================================================================

func TestIndustryStandard_SAEJ2012_DTC(t *testing.T) {
	cases := []struct {
		raw   uint16
		code  string
		valid bool
	}{
		{0x0420, "P0420", true}, // Powertrain Catalyst System Efficiency
		{0x0300, "P0300", true}, // Random/Multiple Cylinder Misfire
		{0x4123, "C0123", true}, // Chassis
		{0x8100, "B0100", true}, // Body
		{0xC100, "U0100", true}, // Network / CAN lost comm
		{0x0000, "", false},
		{0xFFFF, "", false},
	}
	for _, tc := range cases {
		if got := FormatearCodigoSAEJ2012(tc.raw); got != tc.code {
			t.Errorf("SAE J2012 format(0x%04X) = %q, want %q", tc.raw, got, tc.code)
		}
		if got := EsCodigoSAEJ2012Valido(tc.raw); got != tc.valid {
			t.Errorf("SAE J2012 valid(0x%04X) = %v, want %v", tc.raw, got, tc.valid)
		}
	}
	if desc := DescripcionDTC("P0420"); desc == "" {
		t.Errorf("DescripcionDTC(P0420) should return non-empty description")
	}
}

// ============================================================================
// 5. CHECKSUMS: CRC-32 IEEE / TRICORE MPEG-2 / BOSCH ME7 / TRICORE RSA-1024
// ============================================================================

func TestIndustryStandard_Checksums_And_TriCoreRSA(t *testing.T) {
	checkVec := []byte("123456789")

	// CRC-32 IEEE 802.3 standard check value = 0xCBF43926
	if got := crc32.ChecksumIEEE(checkVec); got != 0xCBF43926 {
		t.Fatalf("stdlib CRC32-IEEE mismatch: 0x%08X", got)
	}
	if got := AlgoCRC32.Calcular(checkVec); got != 0xCBF43926 {
		t.Fatalf("AlgoCRC32('123456789') = 0x%08X, want 0xCBF43926", got)
	}
	// CRC-32/MPEG-2 (Bosch TriCore 0x04C11DB7 non-reflected, init 0xFFFFFFFF, xorout 0) = 0x0376E6E7
	if got := CRC32TriCore04C11DB7(checkVec); got != 0x0376E6E7 {
		t.Fatalf("CRC32TriCore04C11DB7('123456789') = 0x%08X, want 0x0376E6E7", got)
	}
	if got := AlgoCRC32MPEG2.Calcular(checkVec); got != 0x0376E6E7 {
		t.Fatalf("AlgoCRC32MPEG2('123456789') = 0x%08X, want 0x0376E6E7", got)
	}

	// --- Bosch ME7 Multipoint (tabla 6 bloques) + detección 1-bit + recálculo exacto ---
	rom := make([]byte, 0x80000) // 512 KB ME7 flash
	for i := range rom {
		rom[i] = byte((i*13 + 7) & 0xFF)
	}
	pref := buildPrefixSum16LE(rom)
	tableOff := 0x10000
	for i := 0; i < 6; i++ {
		fs := uint64(0x20000 + i*0x4000)
		fe := fs + 0x3FFF
		sum := sumRange16LE(pref, fs, fe)
		off := tableOff + i*16
		binary.LittleEndian.PutUint32(rom[off:off+4], uint32(0x800000+fs))
		binary.LittleEndian.PutUint32(rom[off+4:off+8], uint32(0x800000+fe))
		binary.LittleEndian.PutUint32(rom[off+8:off+12], sum)
		binary.LittleEndian.PutUint32(rom[off+12:off+16], ^sum)
	}
	blks := DetectarChecksumsME7Bytes(rom, 0)
	if len(blks) < 6 {
		t.Fatalf("ME7 detected %d blocks, want >= 6", len(blks))
	}
	for _, b := range blks {
		if !b.Valido {
			t.Fatalf("ME7 clean block invalid: %+v", b)
		}
	}
	// Corromper 1 bit en el bloque 2 y recalcular
	origCopy := append([]byte(nil), rom...)
	imgMod := DesdeBin(rom, 0)
	_ = imgMod.SetByte(0x28100, rom[0x28100]^0x01)
	blksCorrupt := DetectarChecksumsME7Bytes(imgMod.ABin(), 0)
	invalidCount := 0
	for _, b := range blksCorrupt {
		if !b.Valido {
			invalidCount++
		}
	}
	if invalidCount == 0 {
		t.Fatalf("ME7 failed to detect 1-bit flip in protected range")
	}
	fixed := RecalcularChecksumsME7DesdeOriginal(origCopy, imgMod)
	if fixed == 0 {
		t.Fatalf("RecalcularChecksumsME7DesdeOriginal fixed=0, want >= 1")
	}
	for _, b := range DetectarChecksumsME7Bytes(imgMod.ABin(), 0) {
		if !b.Valido {
			t.Fatalf("ME7 block still invalid after recalculation: %+v", b)
		}
	}

	// --- Bosch TriCore FADECAFE descriptor + RSA-1024 ---
	tcRom := make([]byte, 0x20000)
	for i := range tcRom {
		tcRom[i] = byte((i*29 + 3) & 0xFF)
	}
	crcTC := CRC32TriCore04C11DB7(tcRom[0x1000:0x8000])
	descOff := 0x0400
	binary.LittleEndian.PutUint32(tcRom[descOff:descOff+4], TriCoreMagicFadecafe)
	binary.LittleEndian.PutUint32(tcRom[descOff+4:descOff+8], 0x80001000)
	binary.LittleEndian.PutUint32(tcRom[descOff+8:descOff+12], 0x80008000)
	binary.LittleEndian.PutUint32(tcRom[descOff+12:descOff+16], crcTC)
	descs := EscanearTriCoreDescriptores(tcRom, 0)
	if len(descs) != 1 || !descs[0].Valid {
		t.Fatalf("TriCore FADECAFE scan failed: %+v", descs)
	}

	// RSA-1024 sign & verify + 1-bit tamper rejection
	priv, err := rsa.GenerateKey(rand.Reader, 1024)
	if err != nil {
		t.Fatalf("rsa.GenerateKey(1024) failed: %v", err)
	}
	modBytes := priv.N.Bytes()
	dBytes := priv.D.Bytes()
	payload := []byte("BOSCH_TRICORE_MED17_CUSTOMER_BLOCK_PAYLOAD")
	sig, err := FirmarBloqueRSATriCore(payload, dBytes, modBytes)
	if err != nil {
		t.Fatalf("FirmarBloqueRSATriCore failed: %v", err)
	}
	resOK := VerificarFirmaRSATriCore(payload, sig, modBytes, uint64(priv.E))
	if !resOK.Valid {
		t.Fatalf("VerificarFirmaRSATriCore failed on valid signature: %s", resOK.Message)
	}
	// Alterar 1 bit del payload -> DEBE fallar
	tampered := append([]byte(nil), payload...)
	tampered[5] ^= 0x01
	resBad := VerificarFirmaRSATriCore(tampered, sig, modBytes, uint64(priv.E))
	if resBad.Valid {
		t.Fatalf("VerificarFirmaRSATriCore ACCEPTED 1-bit tampered payload!")
	}
}

// ============================================================================
// 6. OWASP / CWE SECURITY COMPLIANCE
// ============================================================================

func TestIndustryStandard_OWASP_ZipSlip_And_ZipBomb(t *testing.T) {
	dir := t.TempDir()

	// Helper para construir un ZIP con nombres arbitrarios
	makeZip := func(name string, entries map[string][]byte) string {
		p := filepath.Join(dir, name)
		var buf bytes.Buffer
		zw := zip.NewWriter(&buf)
		for k, v := range entries {
			w, err := zw.Create(k)
			if err != nil {
				t.Fatal(err)
			}
			_, _ = w.Write(v)
		}
		_ = zw.Close()
		if err := os.WriteFile(p, buf.Bytes(), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}

	// CWE-22 Zip-Slip: rutas traversal (../../evil.bin) y absolutas (C:\evil.bin, /etc/evil.bin)
	slipZip := makeZip("zipslip.zip", map[string][]byte{
		"../../evil.bin": []byte("PAYLOAD_TRAVERSAL"),
	})
	if res, err := AbrirDesdeZIP(slipZip); err == nil {
		t.Errorf("CWE-22 FINDING: AbrirDesdeZIP accepted path traversal entry '../../evil.bin' (loaded as %q)", res.BinNombre)
	}

	absZip := makeZip("zipabs.zip", map[string][]byte{
		`C:\Windows\evil.bin`: []byte("PAYLOAD_ABS"),
	})
	if res, err := AbrirDesdeZIP(absZip); err == nil {
		t.Errorf("CWE-22 FINDING: AbrirDesdeZIP accepted absolute path entry 'C:\\Windows\\evil.bin' (loaded as %q)", res.BinNombre)
	}

	// CWE-409 Zip-Bomb (demasiadas entradas > 512)
	manyEntries := make(map[string][]byte, maxZipEntries+5)
	for i := 0; i < maxZipEntries+5; i++ {
		manyEntries[fmt.Sprintf("f_%04d.txt", i)] = []byte("x")
	}
	bombCountZip := makeZip("bomb_count.zip", manyEntries)
	if _, err := AbrirDesdeZIP(bombCountZip); err == nil {
		t.Errorf("CWE-409 FINDING: AbrirDesdeZIP accepted >%d entries", maxZipEntries)
	}

	// CWE-409 Zip-Bomb (entrada > 64 MiB comprimida con ceros a ~65 KB)
	bombPath := filepath.Join(dir, "bomb_size.zip")
	{
		var buf bytes.Buffer
		zw := zip.NewWriter(&buf)
		w, err := zw.Create("huge.bin")
		if err != nil {
			t.Fatal(err)
		}
		chunk := make([]byte, 1024*1024) // 1 MiB ceros
		for i := 0; i < 66; i++ {        // 66 MiB > 64 MiB limit
			_, _ = w.Write(chunk)
		}
		_ = zw.Close()
		if err := os.WriteFile(bombPath, buf.Bytes(), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := AbrirDesdeZIP(bombPath); err == nil {
		t.Errorf("CWE-409 FINDING: AbrirDesdeZIP accepted 66 MiB zip-bomb entry")
	}
}

func TestIndustryStandard_OWASP_AntiSSRF(t *testing.T) {
	blocked := []string{
		"file:///C:/Windows/win.ini",
		"ftp://example.com/latest.bpack",
		"gopher://127.0.0.1:6379/_INFO",
		"http://example.com/latest.bpack",
		"http://169.254.169.254/latest/meta-data/",
		"https://169.254.169.254/latest/meta-data/",
		"http://10.0.0.1/internal",
		"https://0.0.0.0/latest.bpack",
		"javascript:alert(1)",
	}
	for _, u := range blocked {
		if err := validateCompatURL(u); err == nil {
			t.Errorf("CWE-918 FINDING: validateCompatURL ALLOWED dangerous URL %q", u)
		}
	}
	allowed := []string{
		DefaultCompatPackURL,
		DefaultHubEndpointManifestURL,
		"http://127.0.0.1:8080/latest.bpack",
		"http://localhost:8080/health",
	}
	for _, u := range allowed {
		if err := validateCompatURL(u); err != nil {
			t.Errorf("validateCompatURL rejected valid URL %q: %v", u, err)
		}
	}
}

func TestIndustryStandard_OWASP_LuaSandbox_ZeroTrust(t *testing.T) {
	img := DesdeBin(make([]byte, 1024), 0)
	env := &LuaScriptEnv{Img: img}
	cfg := DefaultLuaSandboxConfig()
	cfg.MaxSteps = 50_000
	cfg.Timeout = 500 * time.Millisecond

	// 1. Ninguna primitiva peligrosa OS/IO/Package/Dofile disponible
	escapeAttempts := []string{
		`return os.execute("calc")`,
		`return io.open("C:\\Windows\\win.ini", "r")`,
		`return require("os")`,
		`return dofile("evil.lua")`,
		`return loadfile("evil.lua")`,
		`return httpGet("https://169.254.169.254/latest/meta-data/")`,
	}
	for _, src := range escapeAttempts {
		rep := RunWinOLSLuaScript(context.Background(), src, env, cfg)
		if rep.Success {
			t.Errorf("CWE-94 FINDING: Lua sandbox allowed escape attempt: %s", src)
		}
	}

	// 2. DoS bucle infinito detenido por cuota MaxSteps en <200 ms
	t0 := time.Now()
	repLoop := RunWinOLSLuaScript(context.Background(), `while true do end`, env, cfg)
	elapsed := time.Since(t0)
	if repLoop.Success {
		t.Fatalf("CWE-400 FINDING: Lua infinite loop succeeded!")
	}
	if elapsed > 500*time.Millisecond {
		t.Errorf("Lua infinite loop abort took %v (>500ms)", elapsed)
	}

	// 3. Open-Redirect SSRF Bypass guard: host permitido que redirige 302 a host NO permitido DEBE bloquearse
	blockedSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("SECRET_INTERNAL_METADATA"))
	}))
	defer blockedSrv.Close()
	redirSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, blockedSrv.URL, http.StatusFound)
	}))
	defer redirSrv.Close()
	uRedir, _ := url.Parse(redirSrv.URL)
	cfgRedir := cfg
	cfgRedir.AllowedHTTPHosts = []string{uRedir.Hostname()}
	// blockedSrv usa 127.0.0.1 pero redirSrv también; redirigir a un host distinto no en allowlist (ej. 169.254.169.254)
	redirIMDS := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://169.254.169.254/latest/meta-data/", http.StatusFound)
	}))
	defer redirIMDS.Close()
	uIMDS, _ := url.Parse(redirIMDS.URL)
	cfgRedir.AllowedHTTPHosts = []string{uIMDS.Hostname()}
	repRedir := RunWinOLSLuaScript(context.Background(), fmt.Sprintf(`return httpGet(%q)`, redirIMDS.URL), env, cfgRedir)
	if repRedir.Success {
		t.Fatalf("CWE-918 FINDING: Lua httpGet followed 302 redirect to blocked host 169.254.169.254!")
	}

	// 4. Escritura + Rollback atómico (API oficial WinOLS: projectSetAt / projectGetAt)
	origByte, _ := img.Byte(0x20)
	repWrite := RunWinOLSLuaScript(context.Background(), `projectSetAt(0x20, 0xAB); return projectGetAt(0x20)`, env, cfg)
	if !repWrite.Success || repWrite.BytesWritten != 1 {
		t.Fatalf("Lua valid write failed: %+v", repWrite)
	}
	if b, _ := img.Byte(0x20); b != 0xAB {
		t.Fatalf("Lua projectSetAt did not write 0xAB, got 0x%02X", b)
	}
	restored := RollbackLuaExecReport(img, repWrite)
	if restored != 1 {
		t.Fatalf("RollbackLuaExecReport restored=%d, want 1", restored)
	}
	if b, _ := img.Byte(0x20); b != origByte {
		t.Fatalf("Rollback did not restore original byte 0x%02X, got 0x%02X", origByte, b)
	}
}

func TestIndustryStandard_TUF_Ed25519_And_PoW(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	m := neural.NewModel(42)

	packBytes, _, err := BuildSignedCompatPack(CompatPackInput{
		PackVersion: 5,
		IssuedAt:    now,
		ExpiresAt:   now.Add(24 * time.Hour),
		KeyID:       "std-test",
		Model:       m,
		QuantMode:   neural.QuantInt8,
	}, priv)
	if err != nil {
		t.Fatalf("BuildSignedCompatPack failed: %v", err)
	}

	// Válido
	loaded, err := VerifyAndParseCompatPack(packBytes, CompatVerifyOptions{
		TrustedKeys: []ed25519.PublicKey{pub},
		MinVersion:  5,
		Now:         now.Add(time.Hour),
	})
	if err != nil || loaded == nil {
		t.Fatalf("VerifyAndParseCompatPack valid failed: %v", err)
	}

	// Anti-rollback
	if _, err := VerifyAndParseCompatPack(packBytes, CompatVerifyOptions{
		TrustedKeys: []ed25519.PublicKey{pub},
		MinVersion:  6,
		Now:         now.Add(time.Hour),
	}); err == nil {
		t.Errorf("TUF anti-rollback FAILED: accepted version 5 when MinVersion=6")
	}

	// Anti-freeze (expirado)
	if _, err := VerifyAndParseCompatPack(packBytes, CompatVerifyOptions{
		TrustedKeys: []ed25519.PublicKey{pub},
		MinVersion:  1,
		Now:         now.Add(48 * time.Hour),
	}); err == nil {
		t.Errorf("TUF anti-freeze FAILED: accepted expired pack")
	}

	// Tamper 1 bit -> rechazado
	tampered := append([]byte(nil), packBytes...)
	tampered[len(tampered)/2] ^= 0x01
	if _, err := VerifyAndParseCompatPack(tampered, CompatVerifyOptions{
		TrustedKeys: []ed25519.PublicKey{pub},
		MinVersion:  1,
		Now:         now.Add(time.Hour),
	}); err == nil {
		t.Errorf("Ed25519/SHA256 tamper check FAILED: accepted 1-bit corrupted .bpack")
	}

	// Verificar paquete embebido de producción EmbeddedDefaultPack con la clave pública de fábrica
	defKeys, err := DefaultTrustedPublicKeys()
	if err != nil {
		t.Fatalf("DefaultTrustedPublicKeys failed: %v", err)
	}
	if _, err := VerifyAndParseCompatPack(EmbeddedDefaultPack, CompatVerifyOptions{
		TrustedKeys:  defKeys,
		MinVersion:   1,
		AllowExpired: true, // válido aunque el reloj del sistema sea futuro
	}); err != nil {
		t.Fatalf("Production EmbeddedDefaultPack failed Ed25519/SHA256 verification: %v", err)
	}

	// PoW SHA-256 + Ed25519 contribución Hub
	wire := &HubContributionWire{
		BaseVersion:   3,
		TimestampUnix: now.Unix(),
	}
	if err := SignAndSolveContributionPoW(wire, priv, 12); err != nil {
		t.Fatalf("SignAndSolveContributionPoW failed: %v", err)
	}
	if err := VerifyContributionProof(
		wire.NodeID, wire.NodePubKeyHex, wire.SignatureHex,
		wire.BaseVersion, wire.TimestampUnix, wire.PoWNonce,
		wire.Delta, wire.ECUProposals, wire.Checksums, wire.Templates,
		now.Unix(), 12,
	); err != nil {
		t.Fatalf("VerifyContributionProof valid failed: %v", err)
	}
	// PoW insuficiente (exigir 22 bits sobre un nonce resuelto para 12)
	if err := VerifyContributionProof(
		wire.NodeID, wire.NodePubKeyHex, wire.SignatureHex,
		wire.BaseVersion, wire.TimestampUnix, wire.PoWNonce,
		wire.Delta, wire.ECUProposals, wire.Checksums, wire.Templates,
		now.Unix(), 22,
	); err == nil {
		t.Errorf("VerifyContributionProof accepted insufficient PoW difficulty")
	}
}

func TestIndustryStandard_Concurrency_RaceSafe(t *testing.T) {
	// Estrés concurrente real (16 goroutines simultáneas) bajo -race sobre:
	// Neural v3 Predict, DynamicCompat rules, Lua 5.4 VMs independientes,
	// CRC32 TriCore, Ed25519 .bpack verification y MemoryImage read-only.
	defKeys, err := DefaultTrustedPublicKeys()
	if err != nil {
		t.Fatal(err)
	}
	pack, err := VerifyAndParseCompatPack(EmbeddedDefaultPack, CompatVerifyOptions{
		TrustedKeys:  defKeys,
		AllowExpired: true,
	})
	if err != nil || pack.Model == nil {
		t.Fatalf("load embedded model: %v", err)
	}
	rom := make([]byte, 65536)
	for i := range rom {
		rom[i] = byte((i*19 + 3) & 0xFF)
	}

	var wg sync.WaitGroup
	errs := make(chan error, 64)
	for g := 0; g < 16; g++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			// 1. Inferencia concurrente Motor Neuronal v3
			var feat [neural.InputDim]float32
			feat[0] = float32(id) * 0.05
			_ = pack.Model.Predict(feat)

			// 2. Registros dinámicos protegidos por RWMutex
			SetDynamicMapTemplates(pack.MapTemplates)
			_ = DynamicMapTemplates()
			SetDynamicChecksumRules(pack.ChecksumRules)
			_ = DynamicChecksumRules()

			// 3. Sandbox Lua 5.4 aislado por goroutine
			img := DesdeBin(make([]byte, 256), 0)
			rep := RunWinOLSLuaScript(context.Background(),
				fmt.Sprintf(`projectSetAt(%d, %d); return projectGetAt(%d)`, id, id+10, id),
				&LuaScriptEnv{Img: img}, DefaultLuaSandboxConfig())
			if !rep.Success {
				errs <- fmt.Errorf("goroutine %d lua failed: %s", id, rep.ErrorMsg)
				return
			}

			// 4. CRC32 TriCore concurrente
			if CRC32TriCore04C11DB7([]byte("123456789")) != 0x0376E6E7 {
				errs <- fmt.Errorf("goroutine %d CRC32 mismatch", id)
				return
			}

			// 5. Verificación Ed25519 .bpack concurrente
			if _, err := VerifyAndParseCompatPack(EmbeddedDefaultPack, CompatVerifyOptions{
				TrustedKeys:  defKeys,
				AllowExpired: true,
			}); err != nil {
				errs <- fmt.Errorf("goroutine %d bpack verify: %w", id, err)
			}
		}(g)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
}

func TestDailyAutoUpdate_24hIntervalAndETag(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	baseTime := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	curTime := baseTime

	packV3, _, err := BuildSignedCompatPack(CompatPackInput{
		PackVersion: 3, IssuedAt: baseTime, ExpiresAt: baseTime.Add(30 * 24 * time.Hour),
		Model: neural.NewModel(1), QuantMode: neural.QuantInt8,
	}, priv)
	if err != nil {
		t.Fatal(err)
	}
	packV4, _, err := BuildSignedCompatPack(CompatPackInput{
		PackVersion: 4, IssuedAt: baseTime, ExpiresAt: baseTime.Add(30 * 24 * time.Hour),
		Model: neural.NewModel(2), QuantMode: neural.QuantInt8,
	}, priv)
	if err != nil {
		t.Fatal(err)
	}

	hits := 0
	const etagV4 = `"v4-etag-daily"`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		if r.Header.Get("If-None-Match") == etagV4 {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("ETag", etagV4)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(packV4)
	}))
	defer srv.Close()

	store, err := NewCompatStore(t.TempDir(), []ed25519.PublicKey{pub})
	if err != nil {
		t.Fatal(err)
	}
	store.SetClock(func() time.Time { return curTime })
	if _, err := store.InstallPackBytes(packV3); err != nil {
		t.Fatal(err)
	}

	cfg := CompatUpdateConfig{Enabled: true, PackURL: srv.URL, Timeout: 5 * time.Second}

	// 1. Primera vez -> debe descargar v4
	res1, att1, err := store.TryAutoUpdate(context.Background(), cfg, DailyAutoUpdateInterval)
	if err != nil || !att1 || !res1.Updated || res1.Version != 4 || hits != 1 {
		t.Fatalf("1st daily check failed: res=%+v att=%v err=%v hits=%d", res1, att1, err, hits)
	}

	// 2. 12 horas después -> 0 peticiones HTTP
	curTime = curTime.Add(12 * time.Hour)
	res2, att2, err := store.TryAutoUpdate(context.Background(), cfg, DailyAutoUpdateInterval)
	if err != nil || att2 || res2.Updated || hits != 1 {
		t.Fatalf("within 24h should NOT hit network: res=%+v att=%v err=%v hits=%d", res2, att2, err, hits)
	}

	// 3. 25 horas después -> envía ETag y recibe 304 Not Modified
	curTime = curTime.Add(13 * time.Hour)
	res3, att3, err := store.TryAutoUpdate(context.Background(), cfg, DailyAutoUpdateInterval)
	if err != nil || !att3 || res3.Updated || !res3.NotModified || hits != 2 {
		t.Fatalf("after 24h should hit with ETag 304: res=%+v att=%v err=%v hits=%d", res3, att3, err, hits)
	}
}

// ============================================================================
// 7. ISO/IEC 25010 PERFORMANCE BENCHMARKS
// ============================================================================

func BenchmarkIndustry_ME7Checksums_1MB(b *testing.B) {
	rom := make([]byte, 1024*1024)
	for i := range rom {
		rom[i] = byte((i*17 + 5) & 0xFF)
	}
	pref := buildPrefixSum16LE(rom)
	for i := 0; i < 8; i++ {
		fs := uint64(0x20000 + i*0x10000)
		fe := fs + 0xFFFF
		sum := sumRange16LE(pref, fs, fe)
		off := 0x10000 + i*16
		binary.LittleEndian.PutUint32(rom[off:off+4], uint32(0x800000+fs))
		binary.LittleEndian.PutUint32(rom[off+4:off+8], uint32(0x800000+fe))
		binary.LittleEndian.PutUint32(rom[off+8:off+12], sum)
		binary.LittleEndian.PutUint32(rom[off+12:off+16], ^sum)
	}
	orig := append([]byte(nil), rom...)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		img := DesdeBin(append([]byte(nil), orig...), 0)
		_ = img.SetByte(0x20100, orig[0x20100]^0x01)
		_ = RecalcularChecksumsME7DesdeOriginal(orig, img)
	}
}

func BenchmarkIndustry_TriCoreCRC32_1MB(b *testing.B) {
	buf := make([]byte, 1024*1024)
	for i := range buf {
		buf[i] = byte(i * 31)
	}
	b.SetBytes(int64(len(buf)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = CRC32TriCore04C11DB7(buf)
	}
}

func BenchmarkIndustry_NeuralV3_Inference(b *testing.B) {
	defKeys, err := DefaultTrustedPublicKeys()
	if err != nil {
		b.Fatal(err)
	}
	pack, err := VerifyAndParseCompatPack(EmbeddedDefaultPack, CompatVerifyOptions{
		TrustedKeys:  defKeys,
		AllowExpired: true,
	})
	if err != nil || pack.Model == nil {
		b.Fatalf("load embedded neural v3 model failed: %v", err)
	}
	var feat [neural.InputDim]float32
	for i := range feat {
		feat[i] = float32(i%7) * 0.1
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = pack.Model.Predict(feat)
	}
}

func BenchmarkIndustry_Datalog_Parse_100kRows(b *testing.B) {
	var sb strings.Builder
	sb.WriteString("Time,RPM,Boost,Load,Ignition,AFR\n")
	for i := 0; i < 100_000; i++ {
		fmt.Fprintf(&sb, "%.3f,%d,%.1f,%.1f,%.1f,%.2f\n", float64(i)*0.01, 1000+(i%5000), 1000.0+float64(i%1200), 40.0+float64(i%60), 12.5, 14.7)
	}
	raw := []byte(sb.String())
	b.SetBytes(int64(len(raw)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		dl, err := ParseDatalog(raw, "bench_100k.csv")
		if err != nil || dl.SampleCount != 100_000 {
			b.Fatalf("ParseDatalog failed: err=%v rows=%d", err, dl.SampleCount)
		}
	}
}

func BenchmarkIndustry_LuaSandbox_Script(b *testing.B) {
	img := DesdeBin(make([]byte, 4096), 0)
	env := &LuaScriptEnv{Img: img}
	cfg := DefaultLuaSandboxConfig()
	src := `local s = 0; for i = 0, 255 do s = s + projectGetAt(i) end; return s`
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		rep := RunWinOLSLuaScript(context.Background(), src, env, cfg)
		if !rep.Success {
			b.Fatalf("lua script failed: %s", rep.ErrorMsg)
		}
	}
}
