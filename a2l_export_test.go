package binols

import (
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestExportarA2LRoundTrip(t *testing.T) {
	addrMap := uint64(0x10000)
	addrX := uint64(0x10200)
	addrY := uint64(0x10220)
	addrCurve := uint64(0x10400)
	addrVal := uint64(0x10500)
	lo, hi := 0.0, 2500.0

	ecu := &Ecu{
		Nombre: "MED17_Custom_MapPack",
		CompuMethods: map[string]CompuMethod{
			"CM_BOOST": {
				Nombre:         "CM_BOOST",
				ConversionType: "LINEAR",
				Unit:           "mbar",
				CoeffsLinear:   [2]float64{0.1, 100.0},
				TieneLinear:    true,
			},
			"CM_RPM": {
				Nombre:         "CM_RPM",
				ConversionType: "LINEAR",
				Unit:           "rpm",
				CoeffsLinear:   [2]float64{40.0, 0.0},
				TieneLinear:    true,
			},
		},
		RecordLayouts: map[string]RecordLayout{},
		Caracteristicas: []Characteristic{
			{
				Nombre:         "Boost Target 16x8",
				Address:        &addrMap,
				Format:         FormatUWord,
				ByteOrder:      "MSB_FIRST",
				Unit:           "mbar",
				Dims:           []int{8, 16},
				Lower:          &lo,
				Upper:          &hi,
				Conversion:     "CM_BOOST",
				AxisXAddr:      &addrX,
				AxisYAddr:      &addrY,
				AxisXName:      "RPM",
				AxisYName:      "Load",
				AxisXUnit:      "rpm",
				AxisYUnit:      "%",
				AxisXConv:      "CM_RPM",
				AxisXFormat:    FormatUWord,
				AxisYFormat:    FormatUByte,
				AxisXByteOrder: "MSB_FIRST",
				AxisYByteOrder: "MSB_FIRST",
			},
			{
				Nombre:    "Torque_Limiter",
				Address:   &addrCurve,
				Format:    FormatSWord,
				ByteOrder: "MSB_LAST",
				Unit:      "Nm",
				Dims:      []int{6},
				AxisX:     []float64{1000, 2000, 3000, 4000, 5000, 6000},
				AxisXName: "RPM",
			},
			{
				Nombre:    "Rev_Limit",
				Address:   &addrVal,
				Format:    FormatUWord,
				ByteOrder: "MSB_FIRST",
				Unit:      "rpm",
			},
		},
	}

	tmpPath := filepath.Join(t.TempDir(), "custom.a2l")
	if err := ExportarA2L(tmpPath, ecu); err != nil {
		t.Fatalf("ExportarA2L falló: %v", err)
	}

	raw, err := os.ReadFile(tmpPath)
	if err != nil {
		t.Fatalf("os.ReadFile falló: %v", err)
	}
	a2l, err := ParseA2l(string(raw))
	if err != nil {
		t.Fatalf("ParseA2l falló sobre A2L exportado: %v", err)
	}
	reloaded := EcuDesdeA2l(a2l)
	if len(reloaded.Caracteristicas) != 3 {
		t.Fatalf("esperados 3 mapas tras round-trip A2L, obtenidos %d", len(reloaded.Caracteristicas))
	}

	// Mapa 2D
	m0 := reloaded.Caracteristicas[0]
	if m0.Address == nil || *m0.Address != addrMap {
		t.Fatalf("addr m0 incorrecta: %v", m0.Address)
	}
	if m0.Format != FormatUWord || m0.ByteOrder != "MSB_FIRST" {
		t.Fatalf("formato/orden m0 incorrecto: %v / %s", m0.Format, m0.ByteOrder)
	}
	if len(m0.Dims) < 2 || m0.Dims[0] != 8 || m0.Dims[1] != 16 {
		t.Fatalf("dims m0 incorrectas: %v", m0.Dims)
	}
	if m0.Unit != "mbar" {
		t.Fatalf("unidad m0 esperada 'mbar', obtenida %q", m0.Unit)
	}
	cm, ok := reloaded.CompuMethods[m0.Conversion]
	if !ok || !cm.TieneLinear || math.Abs(cm.CoeffsLinear[0]-0.1) > 1e-6 || math.Abs(cm.CoeffsLinear[1]-100.0) > 1e-6 {
		t.Fatalf("COMPU_METHOD m0 incorrecto: %+v (ok=%v)", cm, ok)
	}
	if m0.AxisXAddr == nil || *m0.AxisXAddr != addrX {
		t.Fatalf("AxisXAddr no preservado: %v", m0.AxisXAddr)
	}
	if m0.AxisYAddr == nil || *m0.AxisYAddr != addrY {
		t.Fatalf("AxisYAddr no preservado: %v", m0.AxisYAddr)
	}

	// Curva 1D con puntos fijos
	m1 := reloaded.Caracteristicas[1]
	if m1.Format != FormatSWord || m1.ByteOrder != "MSB_LAST" || len(m1.Dims) != 1 || m1.Dims[0] != 6 {
		t.Fatalf("m1 incorrecto: fmt=%v bo=%s dims=%v", m1.Format, m1.ByteOrder, m1.Dims)
	}
	if len(m1.AxisX) != 6 || math.Abs(m1.AxisX[5]-6000) > 1e-6 {
		t.Fatalf("AxisX fijo m1 no preservado: %v", m1.AxisX)
	}

	// Escalar
	m2 := reloaded.Caracteristicas[2]
	if m2.Address == nil || *m2.Address != addrVal || m2.Format != FormatUWord {
		t.Fatalf("m2 escalar incorrecto: %+v", m2)
	}
}
