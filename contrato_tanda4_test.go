package binols

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestEvaluarExpresionCalc(t *testing.T) {
	cases := []struct {
		expr string
		want float64
	}{
		{"0x10 + 4 * 5", 36},
		{"(0x96E0796 - 0x9000000)", 0x6E0796},
		{"100 * 1.15 - 5", 110},
		{"-10 + 25", 15},
	}
	for _, tc := range cases {
		got, err := EvaluarExpresionCalc(tc.expr)
		if err != nil || math.Abs(got-tc.want) > 1e-9 {
			t.Fatalf("calc(%q): got=%v err=%v want=%v", tc.expr, got, err, tc.want)
		}
	}
	if _, err := EvaluarExpresionCalc("10 / 0"); err == nil {
		t.Fatalf("division por cero deberia fallar")
	}
}

func TestSesionMDILayouts(t *testing.T) {
	tmp := filepath.Join(t.TempDir(), "mdi.json")
	s := &SesionMDI{FlotantesVisibles: true}
	v1 := s.NuevaVentana("Hex 1", "hexdump", 0x100)
	v2 := s.NuevaVentana("Mapa 2D", "2d", 0x200)
	if v1.ID != 1 || v2.ID != 2 || s.ActivaID != 2 {
		t.Fatalf("ventanas nuevas inesperadas: %+v", s)
	}
	s.OrganizarMosaico(1000, 600, true)
	if s.Ventanas[0].W != 500 || s.Ventanas[1].X != 500 {
		t.Fatalf("mosaico-h inesperado: %+v", s.Ventanas)
	}
	s.OrganizarCascada(1000, 600)
	if s.Ventanas[1].X != 28 || s.Ventanas[1].Y != 28 {
		t.Fatalf("cascada inesperada: %+v", s.Ventanas)
	}
	if err := GuardarSesionMDI(tmp, s); err != nil {
		t.Fatal(err)
	}
	s2, err := CargarSesionMDI(tmp)
	if err != nil || len(s2.Ventanas) != 2 {
		t.Fatalf("round-trip MDI fallo: %+v err=%v", s2, err)
	}
}

func TestAplicarEdicionAjuste(t *testing.T) {
	f8, err := ParseTipoNumericoCLI("uint8")
	if err != nil || f8 != FormatUByte {
		t.Fatalf("ParseTipoNumericoCLI(uint8) fallo: f=%v err=%v", f8, err)
	}
	if _, err := ParseTipoNumericoCLI("desconocido"); err == nil {
		t.Fatalf("ParseTipoNumericoCLI deberia rechazar tipos invalidos")
	}
	img := DesdeBin([]byte{10, 20, 40, 100}, 0)
	if _, _, err := AplicarEdicionAjuste(img, 0, 4, f8, false, 5, 1.0, 10.0); err != nil {
		t.Fatal(err)
	}
	got, _ := img.Read(0, 4)
	want := []byte{16, 27, 49, 115}
	if !bytes.Equal(got, want) {
		t.Fatalf("ajuste fallo: got=%v want=%v", got, want)
	}
	if _, _, err := AplicarEdicionAjuste(img, 0, 4, FormatOtro, false, 1, 1, 0); err == nil {
		t.Fatalf("FormatOtro no puede ser un no-op silencioso")
	}
}

func TestEscanearDirectorioProyecto(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "ecu.bin"), []byte{1, 2, 3, 4}, 0644)
	_ = os.WriteFile(filepath.Join(dir, "desc.a2l"), []byte("ASAP2"), 0644)
	_ = os.WriteFile(filepath.Join(dir, "ignorar.txt"), []byte("hola"), 0644)
	res, err := EscanearDirectorioProyecto(dir)
	if err != nil || len(res) != 2 {
		t.Fatalf("escaneo directorio inesperado: len=%d err=%v", len(res), err)
	}
}
