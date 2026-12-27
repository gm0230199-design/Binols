package binols

import (
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestLeerXDFBasico(t *testing.T) {
	sample := `<?xml version="1.0" encoding="utf-8"?>
<XDFFORMAT version="1.60">
  <XDFHEADER>
    <deftitle>Test ECU XDF</deftitle>
  </XDFHEADER>
  <XDFTABLE>
    <title>KFMIRL Engine Load</title>
    <XDFAXIS id="x"><indexcount>16</indexcount></XDFAXIS>
    <XDFAXIS id="y"><indexcount>12</indexcount></XDFAXIS>
    <XDFAXIS id="z">
      <units>%</units>
      <EMBEDDEDDATA mmedaddress="0x1589A" mmedelementsizebits="16" mmedtypeflags="0x02" />
    </XDFAXIS>
  </XDFTABLE>
  <XDFCONSTANT>
    <title>NMAX Rev Limiter</title>
    <units>RPM</units>
    <EMBEDDEDDATA mmedaddress="0x12000" mmedelementsizebits="16" mmedtypeflags="0x00" />
  </XDFCONSTANT>
</XDFFORMAT>`
	p := filepath.Join(t.TempDir(), "test.xdf")
	if err := os.WriteFile(p, []byte(sample), 0644); err != nil {
		t.Fatal(err)
	}
	ecu, err := LeerXDF(p)
	if err != nil {
		t.Fatalf("LeerXDF fallo: %v", err)
	}
	if ecu.Nombre != "Test ECU XDF" {
		t.Fatalf("nombre esperado 'Test ECU XDF', got %q", ecu.Nombre)
	}
	if len(ecu.Caracteristicas) != 2 {
		t.Fatalf("esperadas 2 caracteristicas, got %d", len(ecu.Caracteristicas))
	}
	c0 := ecu.Caracteristicas[0]
	if c0.Address == nil || *c0.Address != 0x1589A || c0.Format != FormatUWord || c0.ByteOrder != "MSB_FIRST" {
		t.Fatalf("caracteristica 0 invalida: %+v", c0)
	}
	if len(c0.Dims) != 2 || c0.Dims[0] != 12 || c0.Dims[1] != 16 {
		t.Fatalf("dims esperadas [12 16], got %v", c0.Dims)
	}
	// Verificar lectura real de bytes con LeerValor (LSB first = Little Endian, default = Big Endian)
	c1 := ecu.Caracteristicas[1]
	imgLE := &MemoryImage{Segmentos: []Segmento{{Inicio: 0x1589A, Bytes: []byte{0x34, 0x12}}}}
	vLE, err := LeerValor(imgLE, 0x1589A, c0.Format, c0.ByteOrder, 2)
	if err != nil || vLE.Entero != 0x1234 {
		t.Fatalf("XDF lsbFirst esperado 0x1234, got %+v (err=%v)", vLE, err)
	}
	imgBE := &MemoryImage{Segmentos: []Segmento{{Inicio: 0x12000, Bytes: []byte{0x12, 0x34}}}}
	vBE, err := LeerValor(imgBE, 0x12000, c1.Format, c1.ByteOrder, 2)
	if err != nil || vBE.Entero != 0x1234 {
		t.Fatalf("XDF big-endian esperado 0x1234, got %+v (err=%v)", vBE, err)
	}
}

func TestExportarYLeerXDFRoundTripMathYEjes(t *testing.T) {
	addr := uint64(0x20000)
	axX := uint64(0x20100)
	axY := uint64(0x20120)
	ecu := &Ecu{
		Nombre: "Test_XDF_RoundTrip",
		CompuMethods: map[string]CompuMethod{
			"CM_Z": {Nombre: "CM_Z", ConversionType: "LINEAR", Unit: "deg", CoeffsLinear: [2]float64{0.75, -40.0}, TieneLinear: true},
			"CM_X": {Nombre: "CM_X", ConversionType: "LINEAR", Unit: "rpm", CoeffsLinear: [2]float64{40.0, 0.0}, TieneLinear: true},
		},
		RecordLayouts: map[string]RecordLayout{},
		Caracteristicas: []Characteristic{
			{
				Nombre:         "Ignition_Main",
				Address:        &addr,
				Format:         FormatSByte,
				ByteOrder:      "MSB_FIRST",
				Unit:           "deg",
				Dims:           []int{4, 6},
				Conversion:     "CM_Z",
				AxisXAddr:      &axX,
				AxisYAddr:      &axY,
				AxisXUnit:      "rpm",
				AxisYUnit:      "%",
				AxisXConv:      "CM_X",
				AxisXFormat:    FormatUWord,
				AxisYFormat:    FormatUByte,
				AxisXByteOrder: "MSB_FIRST",
				AxisYByteOrder: "MSB_FIRST",
				AxisY:          []float64{20, 40, 60, 80},
			},
		},
	}

	p := filepath.Join(t.TempDir(), "roundtrip.xdf")
	if err := ExportarXDF(p, ecu); err != nil {
		t.Fatalf("ExportarXDF fallo: %v", err)
	}
	reloaded, err := LeerXDF(p)
	if err != nil {
		t.Fatalf("LeerXDF fallo: %v", err)
	}
	if len(reloaded.Caracteristicas) != 1 {
		t.Fatalf("esperada 1 caracteristica, got %d", len(reloaded.Caracteristicas))
	}
	c := reloaded.Caracteristicas[0]
	cmZ, ok := reloaded.CompuMethods[c.Conversion]
	if !ok || !cmZ.TieneLinear || math.Abs(cmZ.CoeffsLinear[0]-0.75) > 1e-6 || math.Abs(cmZ.CoeffsLinear[1]-(-40.0)) > 1e-6 {
		t.Fatalf("MATH Z no preservado: %+v (ok=%v)", cmZ, ok)
	}
	if c.AxisXAddr == nil || *c.AxisXAddr != axX || c.AxisYAddr == nil || *c.AxisYAddr != axY {
		t.Fatalf("AxisXAddr/AxisYAddr no preservados: %v / %v", c.AxisXAddr, c.AxisYAddr)
	}
	cmX, ok := reloaded.CompuMethods[c.AxisXConv]
	if !ok || math.Abs(cmX.CoeffsLinear[0]-40.0) > 1e-6 {
		t.Fatalf("MATH X no preservado: %+v (ok=%v)", cmX, ok)
	}
	if len(c.AxisY) != 4 || math.Abs(c.AxisY[3]-80) > 1e-6 {
		t.Fatalf("AxisY labels no preservados: %v", c.AxisY)
	}
}
