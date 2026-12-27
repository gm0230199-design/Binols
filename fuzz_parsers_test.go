package binols

import (
	"fmt"
	"math"
	"testing"
)

// FuzzParseA2L verifica que entradas arbitrarias o corruptas nunca produzcan panic
// al parsear un A2L ni al construir el modelo Ecu.
func FuzzParseA2L(f *testing.F) {
	f.Add("ASAP2_VERSION 1 61\n/begin PROJECT P \"\"\n/begin MODULE M \"\"\n/begin CHARACTERISTIC C \"\" VALUE 0x100 RL 0 CM 0 255\n/end CHARACTERISTIC\n/end MODULE\n/end PROJECT\n")
	f.Add("")
	f.Add("/begin CHARACTERISTIC")
	f.Add("/end PROJECT\n\x00\xff\xfe")
	f.Fuzz(func(t *testing.T, data string) {
		a2l, err := ParseA2l(data)
		if err == nil && a2l != nil {
			_ = EcuDesdeA2l(a2l)
		}
	})
}

// FuzzParseXDFMath verifica que ecuaciones <MATH> arbitrarias o malformadas
// nunca causen panic ni devuelvan NaN/Inf.
func FuzzParseXDFMath(f *testing.F) {
	f.Add("X*0.75-40")
	f.Add("(X+10)/2.5")
	f.Add("X/0")
	f.Add("((((")
	f.Add("X*X+1")
	f.Fuzz(func(t *testing.T, eq string) {
		fac, off, ok := parseXDFMathLinear(eq)
		if ok {
			if math.IsNaN(fac) || math.IsInf(fac, 0) || math.IsNaN(off) || math.IsInf(off, 0) {
				t.Fatalf("parseXDFMathLinear devolvió NaN/Inf para %q: f=%v off=%v", eq, fac, off)
			}
		}
	})
}

// FuzzParseIntelHexYSRecord verifica que archivos Intel HEX / Motorola S-Record
// corruptos o truncados nunca causen panic.
func FuzzParseIntelHexYSRecord(f *testing.F) {
	f.Add(":020000040000FA\n:0400000001020304F2\n:00000001FF\n")
	f.Add("S00600004844521B\nS107000001020304EE\nS9030000FC\n")
	f.Add("::::::\nS99999999")
	f.Fuzz(func(t *testing.T, raw string) {
		_, _ = DesdeIntelHex(raw)
		_, _ = DesdeSRecord(raw)
	})
}

// TestPropertyCompuMethodYMathLinear verifica propiedades algebraicas de linealidad
// en decenas de combinaciones (factor, offset) entre XDF <MATH> y ASAP2 COMPU_METHOD.
func TestPropertyCompuMethodYMathLinear(t *testing.T) {
	factors := []float64{-2.5, -0.5, 0.01, 0.1, 0.75, 1.0, 2.0, 40.0}
	offsets := []float64{-273.15, -40.0, 0.0, 12.5, 100.0}
	for _, f := range factors {
		for _, off := range offsets {
			if math.Abs(f-1.0) < 1e-9 && math.Abs(off) < 1e-9 {
				continue
			}
			eq := fmt.Sprintf("X*%g+(%g)", f, off)
			pf, poff, ok := parseXDFMathLinear(eq)
			if !ok {
				t.Fatalf("fallo parseando ecuación lineal %q", eq)
			}
			if math.Abs(pf-f) > 1e-5 || math.Abs(poff-off) > 1e-5 {
				t.Fatalf("desajuste en %q: got=(%g,%g) want=(%g,%g)", eq, pf, poff, f, off)
			}
			cm := CompuMethod{
				Nombre:         "CM_PROP",
				ConversionType: "LINEAR",
				CoeffsLinear:   [2]float64{pf, poff},
				TieneLinear:    true,
			}
			for _, x := range []float64{0, 1, 50, 255} {
				got := cm.AValorFisico(x)
				want := f*x + off
				if math.Abs(got-want) > 1e-4*(1+math.Abs(want)) {
					t.Fatalf("CompuMethod(%g) en %q: got=%g want=%g", x, eq, got, want)
				}
			}
		}
	}
}
