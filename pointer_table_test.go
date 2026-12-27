package binols

import (
	"encoding/binary"
	"strings"
	"testing"
)

func buildSyntheticTriCoreBin() []byte {
	// 128 KB synthetic TriCore flash dump (base 0x80000000)
	buf := make([]byte, 0x20000)
	// Fill code region with pseudo-random bytes so it doesn't look like maps
	for i := 0; i < 0x10000; i++ {
		buf[i] = byte((i*73 + 19) ^ (i >> 3))
	}
	// Place a calibration pointer table (A9) at file offset 0x08000 (real 0x80008000)
	// pointing to 32 calibration items starting at 0x12000
	tableOff := 0x08000
	calOff := uint32(0x12000)
	for i := 0; i < 32; i++ {
		ptr := uint32(0x80000000) + calOff
		binary.LittleEndian.PutUint32(buf[tableOff+i*4:], ptr)
		if i == 0 {
			// Put a smooth 8x8 16-bit map without Bosch II header (128 bytes)
			for r := 0; r < 8; r++ {
				for c := 0; c < 8; c++ {
					v := uint16(1000 + r*200 + c*150)
					binary.LittleEndian.PutUint16(buf[int(calOff)+(r*8+c)*2:], v)
				}
			}
			calOff += 128
		} else if i == 1 {
			// Put a smooth 1x12 16-bit 1D curve (24 bytes)
			for c := 0; c < 12; c++ {
				v := uint16(500 + c*120)
				binary.LittleEndian.PutUint16(buf[int(calOff)+c*2:], v)
			}
			calOff += 24
		} else {
			// Generic calibration entries (32 bytes each)
			for k := 0; k < 16; k++ {
				binary.LittleEndian.PutUint16(buf[int(calOff)+k*2:], uint16(2000+i*10+k*5))
			}
			calOff += 32
		}
	}
	return buf
}

func TestDetectarTablaPunterosTriCore(t *testing.T) {
	raw := buildSyntheticTriCoreBin()
	pt := DetectarTablaPunteros(raw)
	if !pt.Found {
		t.Fatalf("expected TriCore A9 pointer table to be detected")
	}
	if pt.BaseAddr != 0x80000000 {
		t.Fatalf("expected BaseAddr 0x80000000, got 0x%X", pt.BaseAddr)
	}
	if pt.TableFileOffset != 0x08000 || pt.TableRealAddr != 0x80008000 {
		t.Fatalf("unexpected table offset/addr: file=0x%X real=0x%X", pt.TableFileOffset, pt.TableRealAddr)
	}
	if pt.EntryCount != 32 {
		t.Fatalf("expected 32 entries, got %d", pt.EntryCount)
	}
	if pt.Entries[0].TargetOffset != 0x12000 || pt.Entries[0].SpanBytes != 128 {
		t.Fatalf("unexpected first entry: %+v", pt.Entries[0])
	}
	if pt.Entries[1].TargetOffset != 0x12080 || pt.Entries[1].SpanBytes != 24 {
		t.Fatalf("unexpected second entry (1D curve): %+v", pt.Entries[1])
	}
	off, arch := SugerirDisplayOffset(raw)
	if off != 0x80000000 || !strings.Contains(arch, "TriCore") {
		t.Fatalf("expected SugerirDisplayOffset=0x80000000/TriCore, got 0x%X / %q", off, arch)
	}
}

func TestDetectarMapasPotencialesYExpandirConA9(t *testing.T) {
	raw := buildSyntheticTriCoreBin()
	img := &MemoryImage{Segmentos: []Segmento{{Inicio: 0, Bytes: raw}}}
	pt := DetectarTablaPunteros(raw)

	ecu := DetectarMapasPotenciales(img, "synth_edc17.bin", 128)
	foundCurve := false
	foundA9Verified := false
	for _, c := range ecu.Caracteristicas {
		if c.A9Verified && strings.Contains(c.NotaOrigen, "[A9") {
			foundA9Verified = true
		}
		if c.Address != nil && *c.Address == 0x12080 && len(c.Dims) == 2 && c.Dims[0] == 1 && c.Dims[1] == 12 {
			foundCurve = true
		}
	}
	if !foundA9Verified {
		t.Fatalf("expected at least one A9-verified/guided map in DetectarMapasPotenciales")
	}
	if !foundCurve {
		t.Fatalf("expected 1x12 1D curve at 0x12080 guided by A9 pointer table")
	}

	// Test Snap-to-Map with A9 pointer bounds
	sAddr, eAddr, m, ok := ExpandirOndaAMapaConPunteros(img, 0x12020, 2, false, false, false, PerfilECU{}, pt)
	if !ok || sAddr != 0x12000 || eAddr != 0x1207E {
		t.Fatalf("expected exact A9 snap [0x12000..0x1207E], got ok=%v [0x%X..0x%X] (%s)", ok, sAddr, eAddr, m.Resumen)
	}
}
