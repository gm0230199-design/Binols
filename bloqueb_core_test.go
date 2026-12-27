package binols

import (
	"strings"
	"testing"
	"time"
)

func TestVehicleDBExpandedCatalog2000Plus(t *testing.T) {
	total := TotalVehiculosDB()
	if total < 2000 {
		t.Fatalf("expected >= 2000 verified profiles in offline vehicle DB, got %d", total)
	}
	brands := ListarMarcasVehiculoDB()
	if len(brands) < 25 {
		t.Fatalf("expected >= 25 brands, got %d", len(brands))
	}

	// Verificar que no hay marcas duplicadas tras fusionar extendedVehicleSeeds
	seen := make(map[string]bool)
	for _, b := range brands {
		lo := strings.ToLower(b)
		if seen[lo] {
			t.Fatalf("duplicate brand in ListarMarcasVehiculoDB: %s", b)
		}
		seen[lo] = true
	}

	// Verificar consultas clave de familias modernas ECU (MG1/MD1, Simos 19, Transtron, Cummins, Marelli, BMSMP)
	queries := []string{
		"MG1CS024",
		"MD1CS004",
		"Simos 19.6",
		"Transtron 4JJ3",
		"Cummins CM2350B",
		"Marelli MM10JA",
		"BMSMP",
		"Denso Gen3",
		"Delphi DCM7.1A",
		"Hitachi BED501",
	}
	t0 := time.Now()
	for _, q := range queries {
		res := BuscarVehiculosDB("", q, 20)
		if len(res) == 0 {
			t.Errorf("expected matches for ECU query %q, got 0", q)
		}
	}
	if elapsed := time.Since(t0); elapsed > 200*time.Millisecond {
		t.Errorf("10 fuzzy searches across %d profiles took too long: %v", total, elapsed)
	}

	// Emblemas vectoriales nuevos
	for _, hint := range []string{"MINI Cooper JCW", "Dacia Duster", "Suzuki Swift", "Isuzu D-Max", "Ducati Panigale"} {
		em := ObtenerEmblemaMarca(hint)
		if em.Monogram == "ECU" {
			t.Errorf("expected dedicated brand emblem for %q, got generic ECU fallback", hint)
		}
	}
}
