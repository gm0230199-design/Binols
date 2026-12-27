package binols

import (
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestEtapa4B_ReciprocalAndA2LXDFRoundTrip(t *testing.T) {
	cm := CompuMethod{
		Nombre:         "CM_RECIP_RPM",
		ConversionType: "RECIPROCAL",
		Unit:           "1/min",
		TieneLinear:    true,
		CoeffsLinear:   [2]float64{600000.0, 10.0},
		Reciprocal:     true,
	}
	if fac, off, ok := cm.EsReciproco(); !ok || fac != 600000.0 || off != 10.0 {
		t.Fatalf("EsReciproco failed: fac=%v off=%v ok=%v", fac, off, ok)
	}
	// PHYS = 600000 / 200 + 10 = 3010
	if got := cm.AValorFisico(200); math.Abs(got-3010.0) > 1e-6 {
		t.Fatalf("AValorFisico(200)=%v, want 3010", got)
	}
	// Guard against division by zero
	if got := cm.AValorFisico(0); math.Abs(got-10.0) > 1e-6 {
		t.Fatalf("AValorFisico(0)=%v, want offset 10", got)
	}
	// Inverse: raw = 600000 / (3010 - 10) = 200
	if got := cm.AValorCrudo(3010.0); math.Abs(got-200.0) > 1e-6 {
		t.Fatalf("AValorCrudo(3010)=%v, want 200", got)
	}

	// Round-trip A2L (RAT_FUNC)
	addr := uint64(0x100)
	ecu := &Ecu{
		Nombre:       "RecipTest",
		CompuMethods: map[string]CompuMethod{"CM_RECIP_RPM": cm},
		Caracteristicas: []Characteristic{{
			Nombre:     "MapRecip",
			Address:    &addr,
			Format:     FormatUWord,
			ByteOrder:  "MSB_FIRST",
			Unit:       "1/min",
			Dims:       []int{2, 2},
			Conversion: "CM_RECIP_RPM",
			Reciprocal: true,
		}},
	}
	a2lTxt, err := GenerarTextoA2L(ecu)
	if err != nil {
		t.Fatalf("GenerarTextoA2L: %v", err)
	}
	a2lParsed, err := ParseA2l(a2lTxt)
	if err != nil {
		t.Fatalf("ParseA2l: %v", err)
	}
	ecu2 := EcuDesdeA2l(a2lParsed)
	cm2, ok := ecu2.CompuMethods["CM_RECIP_RPM"]
	if !ok {
		t.Fatalf("CM_RECIP_RPM missing after A2L round-trip")
	}
	if _, _, isR := cm2.EsReciproco(); !isR {
		t.Fatalf("re-parsed A2L CM should be detected as reciprocal: %+v", cm2)
	}
	if got := cm2.AValorFisico(200); math.Abs(got-3010.0) > 1e-4 {
		t.Fatalf("A2L round-trip AValorFisico(200)=%v, want 3010", got)
	}

	// Round-trip XDF
	tmpXdf := filepath.Join(t.TempDir(), "recip.xdf")
	if err := ExportarXDF(tmpXdf, ecu); err != nil {
		t.Fatalf("ExportarXDF: %v", err)
	}
	ecuX, err := LeerXDF(tmpXdf)
	if err != nil {
		t.Fatalf("LeerXDF: %v", err)
	}
	if len(ecuX.Caracteristicas) != 1 {
		t.Fatalf("expected 1 XDF map, got %d", len(ecuX.Caracteristicas))
	}
	cmX, ok := ecuX.CompuMethods[ecuX.Caracteristicas[0].Conversion]
	if !ok {
		t.Fatalf("missing XDF CompuMethod for %q", ecuX.Caracteristicas[0].Conversion)
	}
	if got := cmX.AValorFisico(200); math.Abs(got-3010.0) > 1e-3 {
		t.Fatalf("XDF round-trip AValorFisico(200)=%v, want 3010", got)
	}

	// Round-trip .bproj (preserves Reciprocal, SkipBytes, RowSkipBytes, AxisXMirror, AxisYMirror)
	ecu.Caracteristicas[0].SkipBytes = 2
	ecu.Caracteristicas[0].RowSkipBytes = 4
	ecu.Caracteristicas[0].AxisXMirror = true
	ecu.Caracteristicas[0].AxisYMirror = true
	proj := NuevoProyectoBinols("P4B", "ori.bin", "ori.a2l", make([]byte, 512), 0, ecu)
	tmpProj := filepath.Join(t.TempDir(), "p4b.bproj")
	if err := GuardarProyectoBProj(tmpProj, proj); err != nil {
		t.Fatalf("GuardarProyectoBProj: %v", err)
	}
	defer os.Remove(tmpProj)
	proj2, err := CargarProyectoBProj(tmpProj)
	if err != nil {
		t.Fatalf("CargarProyectoBProj: %v", err)
	}
	c2 := proj2.Ecu.Caracteristicas[0]
	if !c2.Reciprocal || c2.SkipBytes != 2 || c2.RowSkipBytes != 4 || !c2.AxisXMirror || !c2.AxisYMirror {
		t.Fatalf("bproj round-trip lost Pro fields: %+v", c2)
	}
}

func TestEtapa4B_CellByteOffsetStrideAndMirror(t *testing.T) {
	// 2x3 UWORD (elemSize=2), skipBytes=2 (cellStep=4), rowSkipBytes=4 (rowBytes=3*4+4=16)
	base := uint64(0x1000)
	if got := CellByteOffset(base, 0, 0, 2, 3, 2, 2, 4, false, false); got != 0x1000 {
		t.Fatalf("cell(0,0)=0x%X want 0x1000", got)
	}
	if got := CellByteOffset(base, 0, 2, 2, 3, 2, 2, 4, false, false); got != 0x1008 {
		t.Fatalf("cell(0,2)=0x%X want 0x1008", got)
	}
	if got := CellByteOffset(base, 1, 1, 2, 3, 2, 2, 4, false, false); got != 0x1014 {
		t.Fatalf("cell(1,1)=0x%X want 0x1014", got)
	}
	// Mirror X & Y: (0,0) maps to physical (1,2) -> 0x1000 + 16 + 8 = 0x1018
	if got := CellByteOffset(base, 0, 0, 2, 3, 2, 2, 4, true, true); got != 0x1018 {
		t.Fatalf("mirror cell(0,0)=0x%X want 0x1018", got)
	}
}
