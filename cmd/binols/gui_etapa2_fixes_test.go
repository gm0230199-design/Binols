//go:build windows

package main

import (
	"math"
	"testing"

	"binols"
)

func TestEtapa2EtiquetaEjeRespetaNombreUsuarioYNoConfundeEngineSpeedConVSS(t *testing.T) {
	raw := make([]byte, 0x600)
	addr := uint64(0x100)
	ecu := &binols.Ecu{
		Nombre: "TestECU",
		CompuMethods: map[string]binols.CompuMethod{
			"CM_MBAR": {Nombre: "CM_MBAR", ConversionType: "LINEAR", Format: "%6.1", Unit: "mbar", TieneLinear: true, CoeffsLinear: [2]float64{0.1, 0}},
		},
		Caracteristicas: []binols.Characteristic{
			{
				Nombre:     "Boost_Target_12x16",
				Address:    &addr,
				Format:     binols.FormatUWord,
				ByteOrder:  "MSB_FIRST",
				Unit:       "mbar",
				Conversion: "CM_MBAR",
				Dims:       []int{12, 16},
				AxisXName:  "Engine Speed",
				AxisXUnit:  "rpm",
				AxisYName:  "vfzg",
				AxisYUnit:  "km/h",
			},
		},
	}
	g := &guiAppState{
		ecu:        ecu,
		img:        binols.DesdeBin(raw, 0),
		selCharIdx: 0,
		viewPhys:   true,
	}
	d := g.cargarDatosMapaActual()
	if !d.valido {
		t.Fatalf("cargarDatosMapaActual inválido: %s", d.mensaje)
	}
	if d.axisXLabel != "Engine Speed (rpm)" {
		t.Fatalf("H5: Engine Speed fue sobrescrito como %q (esperado 'Engine Speed (rpm)')", d.axisXLabel)
	}
	if d.axisYLabel != "VSS (km/h)" {
		t.Fatalf("código corto vfzg esperado 'VSS (km/h)', got %q", d.axisYLabel)
	}
	// También tras round-trip A2L con guión bajo
	ecu.Caracteristicas[0].AxisXName = "Engine_Speed"
	d2 := g.cargarDatosMapaActual()
	if d2.axisXLabel != "Engine Speed (rpm)" {
		t.Fatalf("H5 round-trip: Engine_Speed esperado 'Engine Speed (rpm)', got %q", d2.axisXLabel)
	}
}

func TestEtapa2F2PreservaUpperLimitDescripcionYCompuMethod(t *testing.T) {
	raw := make([]byte, 0x600)
	addr := uint64(0x100)
	lo, hi := 0.0, 3500.0
	ecu := &binols.Ecu{
		Nombre: "Bosch_EDC17_Audit",
		CompuMethods: map[string]binols.CompuMethod{
			"CM_MBAR": {Nombre: "CM_MBAR", ConversionType: "LINEAR", Format: "%6.1", Unit: "mbar", TieneLinear: true, CoeffsLinear: [2]float64{0.1, 0}},
		},
		Caracteristicas: []binols.Characteristic{
			{
				Nombre:      "Boost_Target_12x16",
				Descripcion: "Boost target",
				TipoASAP2:   "MAP",
				Address:     &addr,
				Format:      binols.FormatUWord,
				ByteOrder:   "MSB_FIRST",
				Unit:        "mbar",
				Conversion:  "CM_MBAR",
				Lower:       &lo,
				Upper:       &hi,
				Dims:        []int{12, 16},
			},
		},
	}
	g := &guiAppState{
		ecu:        ecu,
		img:        binols.DesdeBin(raw, 0),
		selCharIdx: 0,
		a2lPath:    "ori.a2l",
		binPath:    "ori.bin",
	}
	axX := &mapAxisConfig{
		Mode:   axisSrcManual,
		Name:   "Engine Speed",
		Unit:   "rpm",
		Values: []float64{0, 10, 20, 30, 40, 50, 60, 70, 80, 90, 100, 110, 120, 130, 140, 150},
	}
	if err := g.guardarPropiedadesMapaConEjes(0, "Boost_Target_12x16", addr, 12, 16, binols.FormatUWord, false, 0.1, 0, "mbar", axX, nil); err != nil {
		t.Fatalf("guardarPropiedadesMapaConEjes: %v", err)
	}
	c := g.ecu.Caracteristicas[0]
	if c.Descripcion != "Boost target" {
		t.Fatalf("H3: F2 perdió Descripcion: got %q", c.Descripcion)
	}
	if c.Conversion != "CM_MBAR" {
		t.Fatalf("H3: F2 sobrescribió CM_MBAR con %q", c.Conversion)
	}
	if c.Upper == nil || math.Abs(*c.Upper-3500) > 1e-6 {
		t.Fatalf("H3: F2 perdió UpperLimit 3500: got %v", c.Upper)
	}
	if c.AxisXName != "Engine Speed" || c.AxisXUnit != "rpm" {
		t.Fatalf("H3/H5: AxisX no guardado: %q / %q", c.AxisXName, c.AxisXUnit)
	}
}

func TestEtapa2ModoVistaTextoReflejaMapaActivo(t *testing.T) {
	addr := uint64(0x100)
	ecu := &binols.Ecu{
		CompuMethods: map[string]binols.CompuMethod{
			"CM_MBAR": {Nombre: "CM_MBAR", ConversionType: "LINEAR", Format: "%6.1", Unit: "mbar", TieneLinear: true, CoeffsLinear: [2]float64{0.1, 0}},
		},
		Caracteristicas: []binols.Characteristic{
			{Nombre: "Boost", Address: &addr, Format: binols.FormatUWord, ByteOrder: "MSB_FIRST", Conversion: "CM_MBAR", Dims: []int{12, 16}},
		},
	}
	g := &guiAppState{
		ecu:        ecu,
		selCharIdx: 0,
		tabActiva:  0,
		viewPhys:   true,
		viewBits:   8,
	}
	if got := g.modoVistaTexto(); got != "UWORD LoHi Phys" {
		t.Fatalf("H8: modoVistaTexto en Tabla 2D Phys esperado 'UWORD LoHi Phys', got %q", got)
	}
	g.tabActiva = 3
	if got := g.modoVistaTexto(); got != "8-bit LoHi Hex(FF)" {
		t.Fatalf("H8: modoVistaTexto en Hexdump esperado '8-bit LoHi Hex(FF)', got %q", got)
	}
}
