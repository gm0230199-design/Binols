package binols

import (
	"encoding/binary"
	"math"
	"testing"
)

func TestSameROMTwinMapFingerprinting(t *testing.T) {
	// Build a 16 KB ROM with 2 twin 8x8 maps (second one scaled + offset to prove scale/offset invariance)
	// plus 1 totally unrelated noise map.
	rom := make([]byte, 0x4000)
	writeMap := func(off int, scale, bias float64) {
		for r := 0; r < 8; r++ {
			for c := 0; c < 8; c++ {
				v := 100.0 + float64(r*r*4+c*12)
				raw := uint16(v*scale + bias)
				binary.LittleEndian.PutUint16(rom[off+(r*8+c)*2:off+(r*8+c)*2+2], raw)
			}
		}
	}
	writeMap(0x0400, 1.0, 0)     // Reference Map A
	writeMap(0x1000, 1.25, 250)  // Twin Map B (A2L, scaled+shifted!)
	writeMap(0x2000, 1.0, 0)     // Unlabelled Twin Map C in Raw ROM!
	for i := 0; i < 64; i++ {
		binary.LittleEndian.PutUint16(rom[0x1800+i*2:0x1800+i*2+2], uint16(((i*97)%500)*((i%3)+1)))
	}

	img := DesdeBin(rom, 0)
	aA, aB, aNoise := uint64(0x0400), uint64(0x1000), uint64(0x1800)
	ecu := &Ecu{
		Caracteristicas: []Characteristic{
			{Nombre: "KFZW_1", Address: &aA, Format: FormatUWord, ByteOrder: "MSB_FIRST", Dims: []int{8, 8}},
			{Nombre: "KFZW_2", Address: &aB, Format: FormatUWord, ByteOrder: "MSB_FIRST", Dims: []int{8, 8}},
			{Nombre: "NOISE_MAP", Address: &aNoise, Format: FormatUWord, ByteOrder: "MSB_FIRST", Dims: []int{8, 8}},
		},
	}

	twins := BuscarMapasGemelosEnROM(img, ecu, 0, 80.0, true)
	if len(twins) < 2 {
		t.Fatalf("expected at least 2 twin maps (A2L + RawROM), got %+v", twins)
	}
	foundB, foundRaw := false, false
	for _, tw := range twins {
		if tw.Addr == 0x1000 && tw.Source == "A2L/MapPack" && tw.SimilarityPct >= 95.0 {
			foundB = true
		}
		if tw.Addr == 0x2000 && tw.Source == "RawROM" && tw.SimilarityPct >= 99.0 {
			foundRaw = true
		}
	}
	if !foundB || !foundRaw {
		t.Fatalf("missing expected twin matches (foundB=%v foundRaw=%v): %+v", foundB, foundRaw, twins)
	}
}

func TestPhysicalNumericValueSearchWithTolerance(t *testing.T) {
	rom := make([]byte, 0x2000)
	// Write 2500 (phys 250.0 with factor 0.1) at 0x0400, 2530 (253.0) at 0x0800, Float32 1.85 at 0x0C00
	binary.LittleEndian.PutUint16(rom[0x0400:0x0402], 2500)
	binary.LittleEndian.PutUint16(rom[0x0800:0x0802], 2530)
	binary.LittleEndian.PutUint32(rom[0x0C00:0x0C04], math.Float32bits(1.85))

	img := DesdeBin(rom, 0)
	aMap := uint64(0x0400)
	ecu := &Ecu{
		Caracteristicas: []Characteristic{
			{Nombre: "VehV_vMax_C", Address: &aMap, Format: FormatUWord, ByteOrder: "MSB_FIRST", Dims: []int{1}},
		},
	}

	hits := BuscarValoresNumericos(img, ecu, ValueSearchSpec{
		Format:     FormatUWord,
		BigEndian:  false,
		Factor:     0.1,
		Offset:     0,
		TargetPhys: 251.0,
		Tolerance:  2.5,
	})
	if len(hits) != 2 {
		t.Fatalf("expected 2 UWORD hits in 251±2.5, got %+v", hits)
	}
	if hits[0].Addr != 0x0400 || hits[0].MapName != "VehV_vMax_C" {
		t.Fatalf("expected annotated hit at 0x0400, got %+v", hits[0])
	}

	hitsF := BuscarValoresNumericos(img, ecu, ValueSearchSpec{
		Format:     FormatFloat,
		BigEndian:  false,
		Factor:     1.0,
		TargetPhys: 1.85,
		Tolerance:  0.02,
	})
	if len(hitsF) != 1 || hitsF[0].Addr != 0x0C00 {
		t.Fatalf("expected 1 Float32 hit at 0x0C00, got %+v", hitsF)
	}
}
