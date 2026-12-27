package binols

import "testing"

func TestReconstruirMatrizOptima(t *testing.T) {
	// Generar datos planos de una superficie real 16x12 (16 filas, 12 cols) con perfil realista por fila
	const realRows, realCols = 16, 12
	planos := make([]float64, realRows*realCols)
	for r := 0; r < realRows; r++ {
		for c := 0; c < realCols; c++ {
			planos[r*realCols+c] = float64(r*15 + c*120)
		}
	}

	// Si nos pasan las dimensiones invertidas (12x16), ReconstruirMatrizOptima debe recuperar 16x12
	m, fr, fc := ReconstruirMatrizOptima(planos, 12, 16)
	if fr != 16 || fc != 12 || len(m) != 16 || len(m[0]) != 12 {
		t.Fatalf("esperado 16x12 óptimo, obtenido %dx%d", fr, fc)
	}
}

func TestGenerarMapaSincronizadoEInversionAFR(t *testing.T) {
	z := [][]float64{
		{100, 200},
		{300, 400},
	}
	norm := GenerarMapaSincronizado(z, 0.1, 0, false)
	if norm.MinZ != 10 || norm.MaxZ != 40 {
		t.Fatalf("esperado MinZ=10 MaxZ=40, obtenido %.1f..%.1f", norm.MinZ, norm.MaxZ)
	}
	inv := GenerarMapaSincronizado(z, 0.1, 0, true)
	// Con invertirColor=true, el mínimo (10) toma el color rojo y el máximo (40) el azul
	if inv.ZColores[0][0].R <= inv.ZColores[1][1].R {
		t.Fatalf("inversión de color AFR falló: min=%+v max=%+v", inv.ZColores[0][0], inv.ZColores[1][1])
	}
}
