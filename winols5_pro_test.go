package binols

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestCompuMethodDecimalesYFormato(t *testing.T) {
	cases := []struct {
		name string
		cm   CompuMethod
		val  float64
		dec  int
		want string
	}{
		{
			name: "ASAP2_Format_0",
			cm:   CompuMethod{ConversionType: "LINEAR", Format: "%6.0", TieneLinear: true, CoeffsLinear: [2]float64{0.25, 0}},
			val:  7000.0,
			dec:  0,
			want: "7000",
		},
		{
			name: "ASAP2_Format_3",
			cm:   CompuMethod{ConversionType: "LINEAR", Format: "%5.3", TieneLinear: true, CoeffsLinear: [2]float64{0.0078125, 0}},
			val:  0.852,
			dec:  3,
			want: "0.852",
		},
		{
			name: "Fallback_Factor_0.75",
			cm:   CompuMethod{ConversionType: "LINEAR", TieneLinear: true, CoeffsLinear: [2]float64{0.75, -23.4}},
			val:  15.75,
			dec:  1,
			want: "15.8",
		},
		{
			name: "Fallback_Factor_0.001",
			cm:   CompuMethod{ConversionType: "LINEAR", TieneLinear: true, CoeffsLinear: [2]float64{0.001, 0}},
			val:  1.234,
			dec:  3,
			want: "1.234",
		},
		{
			name: "Fallback_Integer_Factor",
			cm:   CompuMethod{ConversionType: "LINEAR", TieneLinear: true, CoeffsLinear: [2]float64{1, 0}},
			val:  42.0,
			dec:  0,
			want: "42",
		},
	}
	for _, tc := range cases {
		if got := tc.cm.Decimales(); got != tc.dec {
			t.Errorf("%s: Decimales()=%d, want %d", tc.name, got, tc.dec)
		}
		if got := tc.cm.FormatearFisico(tc.val); got != tc.want {
			t.Errorf("%s: FormatearFisico(%v)=%q, want %q", tc.name, tc.val, got, tc.want)
		}
	}
}

func TestProyectoBProjMultiVersionRoundTrip(t *testing.T) {
	orig := make([]byte, 4096)
	for i := range orig {
		orig[i] = byte((i*31 + 7) & 0xFF)
	}
	addr := uint64(0x100)
	ecu := &Ecu{
		Nombre: "Test_ME75",
		Caracteristicas: []Characteristic{
			{
				Nombre:       "KFMIRL",
				Address:      &addr,
				Format:       FormatUWord,
				ByteOrder:    "MSB_FIRST",
				Dims:         []int{16, 16},
				FncIndexMode: "COLUMN_DIR",
				Transposed:   true,
			},
		},
		CompuMethods: map[string]CompuMethod{
			"CM_RPM": {Nombre: "CM_RPM", ConversionType: "LINEAR", Format: "%6.0", Unit: "rpm", TieneLinear: true, CoeffsLinear: [2]float64{0.25, 0}},
		},
	}

	p := NuevoProyectoBinols("Bora_18T", "ori.bin", "ori.a2l", orig, 0, ecu)
	if len(p.Versions) != 1 || p.Versions[0].Name != "Original" {
		t.Fatalf("expected 1 Original version, got %d", len(p.Versions))
	}

	v1 := append([]byte(nil), orig...)
	for i := 0x100; i < 0x120; i++ {
		v1[i] ^= 0x55
	}
	idx1 := p.AgregarVersion("Stage 1 v1", "Conservative boost", v1)
	if idx1 != 1 || p.Versions[1].DiffCount != 32 {
		t.Fatalf("v1 diff=%d, want 32", p.Versions[1].DiffCount)
	}

	v2 := append([]byte(nil), v1...)
	for i := 0x400; i < 0x410; i++ {
		v2[i] = 0xAA
	}
	idx2 := p.AgregarVersion("Stage 1 v2", "Higher NMAX", v2)
	if idx2 != 2 || p.Versions[2].DiffCount < 32 {
		t.Fatalf("v2 unexpected diff=%d", p.Versions[2].DiffCount)
	}

	dst := filepath.Join(t.TempDir(), "bora.bproj")
	if err := GuardarProyectoBProj(dst, p); err != nil {
		t.Fatalf("GuardarProyectoBProj failed: %v", err)
	}
	rawFile, err := os.ReadFile(dst)
	if err != nil || len(rawFile) < 2 || rawFile[0] != 0x1F || rawFile[1] != 0x8B {
		t.Fatalf("expected gzip .bproj file, got len=%d", len(rawFile))
	}

	loaded, err := CargarProyectoBProj(dst)
	if err != nil {
		t.Fatalf("CargarProyectoBProj failed: %v", err)
	}
	if loaded.ActiveVersion != 2 || len(loaded.Versions) != 3 {
		t.Fatalf("loaded active=%d versions=%d", loaded.ActiveVersion, len(loaded.Versions))
	}
	if loaded.Ecu == nil || len(loaded.Ecu.Caracteristicas) != 1 || !loaded.Ecu.Caracteristicas[0].Transposed {
		t.Fatalf("Transposed flag lost in .bproj round-trip")
	}

	rec0, err := loaded.ReconstruirVersion(0)
	if err != nil || !bytes.Equal(rec0, orig) {
		t.Fatalf("v0 reconstruction mismatch: %v", err)
	}
	rec1, err := loaded.ReconstruirVersion(1)
	if err != nil || !bytes.Equal(rec1, v1) {
		t.Fatalf("v1 reconstruction mismatch: %v", err)
	}
	rec2, err := loaded.ReconstruirVersion(2)
	if err != nil || !bytes.Equal(rec2, v2) {
		t.Fatalf("v2 reconstruction mismatch: %v", err)
	}
}

func TestChecksumsEstructuralesMultiFamilia(t *testing.T) {
	t.Run("Bosch_EDC15_Descriptors", func(t *testing.T) {
		buf := make([]byte, 0x80000) // 512 KB
		for i := range buf {
			buf[i] = byte((i*17 + 3) & 0xFF)
		}
		// 4 bloques descriptores en 0x10000: <start LE, end LE, sum32 LE, ~sum32 LE>
		pref := buildPrefixSum32LE(buf)
		for b := 0; b < 4; b++ {
			s := uint32(0x20000 + b*0x10000)
			e := s + 0xFFFF
			sm := sumRangeDword(pref, uint64(s), uint64(e)+1)
			off := 0x10000 + b*16
			binary.LittleEndian.PutUint32(buf[off:off+4], s)
			binary.LittleEndian.PutUint32(buf[off+4:off+8], e)
			binary.LittleEndian.PutUint32(buf[off+8:off+12], sm)
			binary.LittleEndian.PutUint32(buf[off+12:off+16], ^sm)
		}
		orig := append([]byte(nil), buf...)
		buf[0x20100] ^= 0xFF // modificar bloque 0

		t0 := time.Now()
		img := DesdeBin(buf, 0)
		res := DetectarChecksumsEstructurales(img)
		if time.Since(t0) > 200*time.Millisecond {
			t.Errorf("EDC15 scan too slow: %v", time.Since(t0))
		}
		if res.Familia != "Bosch EDC15" || len(res.Bloques) != 4 {
			t.Fatalf("EDC15 detect: familia=%q bloques=%d", res.Familia, len(res.Bloques))
		}
		fixed, fam := RecalcularChecksumsEstructuralesDesdeOriginal(orig, img)
		if fixed != 1 || fam != "Bosch EDC15" {
			t.Fatalf("EDC15 recalc: fixed=%d fam=%q", fixed, fam)
		}
		resAfter := DetectarChecksumsEstructurales(img)
		for _, blk := range resAfter.Bloques {
			if !blk.Valido {
				t.Errorf("EDC15 block still DIFF after recalc: %+v", blk)
			}
		}
	})

	t.Run("Bosch_MED9_BigEndian", func(t *testing.T) {
		buf := make([]byte, 0x80000)
		for i := range buf {
			buf[i] = byte((i*29 + 11) & 0xFF)
		}
		copy(buf[0x100:], []byte("BOSCH MED9.1 MPC562"))
		prefBE := buildPrefixSum32BE(buf)
		for b := 0; b < 4; b++ {
			s := uint32(0x20000 + b*0x10000)
			e := s + 0xFFFF
			sm := sumRangeDword(prefBE, uint64(s), uint64(e)+1)
			off := 0x08000 + b*16
			binary.BigEndian.PutUint32(buf[off:off+4], s)
			binary.BigEndian.PutUint32(buf[off+4:off+8], e)
			binary.BigEndian.PutUint32(buf[off+8:off+12], sm)
			binary.BigEndian.PutUint32(buf[off+12:off+16], ^sm)
		}
		buf[0x30500] ^= 0x3C // modificar bloque 1
		img := DesdeBin(buf, 0)
		fixed, res := CorregirChecksumsEstructurales(img)
		if res.Familia != "Bosch MED9/ME9" || fixed != 1 {
			t.Fatalf("MED9 fix: familia=%q fixed=%d bloques=%d", res.Familia, fixed, len(res.Bloques))
		}
		resAfter := DetectarChecksumsEstructurales(img)
		for _, blk := range resAfter.Bloques {
			if !blk.Valido {
				t.Errorf("MED9 block still DIFF: %+v", blk)
			}
		}
	})

	t.Run("Siemens_MS43_CRC16", func(t *testing.T) {
		buf := make([]byte, 0x30000) // 3 sectores de 64 KiB
		for i := range buf {
			buf[i] = byte((i*13 + 5) & 0xFF)
		}
		copy(buf[0x20:], []byte("SIEMENS MS43 5WK90015"))
		for sec := 0; sec < 3; sec++ {
			s := sec * 0x10000
			ck := s + 0x10000 - 2
			c := uint16(AlgoCRC16CCITT.Calcular(buf[s:ck]))
			binary.LittleEndian.PutUint16(buf[ck:ck+2], c)
		}
		orig := append([]byte(nil), buf...)
		buf[0x10200] ^= 0x0F // modificar sector 1
		img := DesdeBin(buf, 0)
		fixed, fam := RecalcularChecksumsEstructuralesDesdeOriginal(orig, img)
		if fam != "Siemens MS42/MS43" || fixed != 1 {
			t.Fatalf("MS43 recalc: fam=%q fixed=%d", fam, fixed)
		}
		resAfter := DetectarChecksumsEstructurales(img)
		for _, blk := range resAfter.Bloques {
			if !blk.Valido {
				t.Errorf("MS43 sector still DIFF: %+v", blk)
			}
		}
	})

	t.Run("Bosch_EDC17_TriCore_CRC32_And_RSA_Warning", func(t *testing.T) {
		buf := make([]byte, 0x80000)
		for i := range buf {
			buf[i] = byte((i*41 + 9) & 0xFF)
		}
		copy(buf[0x200:], []byte("BOSCH EDC17CP14 TC1796 TPROT_V07"))
		for b := 0; b < 3; b++ {
			s := uint32(0x80020000 + b*0x10000)
			e := s + 0xFFFF
			fs := s - 0x80000000
			fe := e - 0x80000000
			c := crc32.ChecksumIEEE(buf[fs : fe+1])
			off := 0x04000 + b*16
			binary.LittleEndian.PutUint32(buf[off:off+4], s)
			binary.LittleEndian.PutUint32(buf[off+4:off+8], e)
			binary.LittleEndian.PutUint32(buf[off+8:off+12], c)
			binary.LittleEndian.PutUint32(buf[off+12:off+16], ^c)
		}
		buf[0x20123] ^= 0x77 // modificar bloque 0
		img := DesdeBin(buf, 0)
		res := DetectarChecksumsEstructurales(img)
		if res.Familia != "Bosch EDC17/MED17 TriCore" || !res.AlertaRSA || len(res.Bloques) != 3 {
			t.Fatalf("EDC17 detect: fam=%q rsa=%v bloques=%d", res.Familia, res.AlertaRSA, len(res.Bloques))
		}
		fixed, resFix := CorregirChecksumsEstructurales(img)
		if fixed != 1 || !resFix.AlertaRSA {
			t.Fatalf("EDC17 fix: fixed=%d rsa=%v", fixed, resFix.AlertaRSA)
		}
		resAfter := DetectarChecksumsEstructurales(img)
		for _, blk := range resAfter.Bloques {
			if !blk.Valido {
				t.Errorf("EDC17 block still DIFF: %+v", blk)
			}
		}
	})
}
