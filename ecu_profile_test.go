package binols

import (
	"strings"
	"testing"
)

func TestDetectarPerfilECU(t *testing.T) {
	casos := []struct {
		nombre     string
		payload    string
		wantFab    string
		wantFam    string
		wantComb   string
		wantBigEnd bool
	}{
		{"Bosch EDC17", "....BOSCH EDC17CP14 0281015123 1037504912....", "Bosch", "EDC17", "DSL", false},
		{"Bosch EDC16", "....EDC16U34 0281012345....", "Bosch", "EDC16", "DSL", true},
		{"Bosch ME7", "....ME7.5 0261207123....", "Bosch", "ME7", "GAS", false},
		{"Siemens PCR2.1", "....CONTINENTAL PCR2.1 CAYC....", "Continental", "PCR2.1", "DSL", false},
		{"Marelli MJD", "....MJD6F3HW03P MARELLI....", "Magneti Marelli", "MJD", "DSL", true},
		{"Denso Toyota", "....DENSO 89661-02B10....", "Denso", "Denso SH", "", true},
		{"Delphi DCM", "....DELPHI DCM3.7AP....", "Delphi", "DCM", "DSL", false},
		{"Generica", "\x00\x01\x02\x03\x04\x05\x06\x07", "Genérica", "Desconocida", "", false},
	}

	for _, tc := range casos {
		p := DetectarPerfilECU([]byte(tc.payload))
		if p.Fabricante != tc.wantFab || p.Familia != tc.wantFam {
			t.Errorf("%s: obtenido %s/%s, esperado %s/%s", tc.nombre, p.Fabricante, p.Familia, tc.wantFab, tc.wantFam)
		}
		if p.Combustible != tc.wantComb {
			t.Errorf("%s: combustible %q, esperado %q", tc.nombre, p.Combustible, tc.wantComb)
		}
		if p.BigEndian != tc.wantBigEnd {
			t.Errorf("%s: bigEndian=%v, esperado %v", tc.nombre, p.BigEndian, tc.wantBigEnd)
		}
		if tc.wantFam != "Desconocida" && !strings.Contains(p.Resumen(), tc.wantFam) {
			t.Errorf("%s: resumen %q no contiene familia %q", tc.nombre, p.Resumen(), tc.wantFam)
		}
	}
}
