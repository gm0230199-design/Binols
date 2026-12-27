package binols

import (
	"path/filepath"
	"testing"
)

func TestEstadoVistaRoundTrip(t *testing.T) {
	tmp := filepath.Join(t.TempDir(), "vista.json")
	v, err := CargarEstadoVista(tmp)
	if err != nil || v.Columnas != 16 || v.Zoom != 1.0 {
		t.Fatalf("estado defecto inesperado: %+v err=%v", v, err)
	}
	v.Origen = 0x40
	v.Columnas = 24
	v.Zoom = 1.5
	v.Acoplado = true
	v.GrupoAcoplado = "G1"
	if err := GuardarEstadoVista(tmp, v); err != nil {
		t.Fatal(err)
	}
	v2, err := CargarEstadoVista(tmp)
	if err != nil || v2.Origen != 0x40 || v2.Columnas != 24 || v2.Zoom != 1.5 || !v2.Acoplado {
		t.Fatalf("round-trip vista fallo: %+v err=%v", v2, err)
	}
}

func TestCalcularVistaPorcentaje(t *testing.T) {
	ori := DesdeBin([]byte{100, 50, 0, 200}, 0)
	mod := DesdeBin([]byte{120, 25, 10, 200}, 0)
	res, err := CalcularVistaPorcentaje(mod, ori, 0, 4)
	if err != nil {
		t.Fatal(err)
	}
	if len(res) != 4 || res[0].Pct != 20 || res[1].Pct != -50 || res[2].Pct != 100 || res[3].Delta != 0 {
		t.Fatalf("porcentaje inesperado: %+v", res)
	}
}

func TestNavegarDiferencia(t *testing.T) {
	a := DesdeBin([]byte{1, 2, 3, 4, 5, 6, 7, 8}, 0)
	b := DesdeBin([]byte{1, 9, 3, 9, 5, 6, 9, 8}, 0)
	d, tot, ok, err := NavegarDiferencia(a, b, "primero", 0)
	if err != nil || !ok || d != 1 || tot != 3 {
		t.Fatalf("primero fallo: d=%d tot=%d ok=%v err=%v", d, tot, ok, err)
	}
	d, _, ok, _ = NavegarDiferencia(a, b, "ultimo", 0)
	if !ok || d != 6 {
		t.Fatalf("ultimo fallo: d=%d ok=%v", d, ok)
	}
	d, _, ok, _ = NavegarDiferencia(a, b, "anterior", 5)
	if !ok || d != 3 {
		t.Fatalf("anterior fallo: d=%d ok=%v", d, ok)
	}
	d, _, ok, _ = NavegarDiferencia(a, b, "siguiente", 3)
	if !ok || d != 6 {
		t.Fatalf("siguiente fallo: d=%d ok=%v", d, ok)
	}
}

func TestOptimizarRangoValores(t *testing.T) {
	img := DesdeBin([]byte{10, 20, 30, 110}, 0)
	r, err := OptimizarRangoValores(img, 0, 4, FormatUByte, false)
	if err != nil {
		t.Fatal(err)
	}
	if r.Min != 10 || r.Max != 110 || r.SugMin != 5 || r.SugMax != 115 {
		t.Fatalf("rango optimizado inesperado: %+v", r)
	}
}
