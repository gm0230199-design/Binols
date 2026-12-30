package hub

import (
	"math"
	"sync"
	"testing"

	"binols"
	"binols/neural"
)

var (
	sharedV4Once     sync.Once
	sharedV4FP32Data []byte
)

func cloneSharedV4Bootstrap(t *testing.T) *neural.Model {
	t.Helper()
	sharedV4Once.Do(func() {
		m := binols.NewBootstrappedNeuralEngineV4().Model
		raw, err := neural.SaveBNN(m, neural.SaveOptions{QuantMode: neural.QuantFP32})
		if err == nil {
			sharedV4FP32Data = raw
		}
	})
	if len(sharedV4FP32Data) == 0 {
		t.Fatal("failed to build shared v4 bootstrap bytes")
	}
	m, _, err := neural.LoadBNN(sharedV4FP32Data, neural.LoadOptions{})
	if err != nil {
		t.Fatalf("failed to clone shared v4 model: %v", err)
	}
	return m
}

func TestAggregateEffectiveDeltaWWindowByzantineAndV4(t *testing.T) {
	// Probar sobre Motor v4-Pro (~440k params, FFA-LoRA r=8)
	base := cloneSharedV4Bootstrap(t)
	base.ModelVersion = 5

	g8, s32 := binols.SynthesizeArchetypeSurface8x8(3, 16, 16, 980, 2650, binols.FormatUWord, true)
	wm := binols.WaveformMapMatch{
		Valido: true, Filas: 16, Cols: 16, Confianza: 88, Unidad: "mbar", Formato: binols.FormatUWord,
		Entropia: 5.0, Laplaciano: 170, EjeXNombre: "RPM", EjeYNombre: "IQ",
		HasSurface: true, Surface: s32, HasSurface8x8: true, Surface8x8: g8,
		HasRawRange: true, RawMin: 980, RawMax: 2650, RawP10: 1100, RawP90: 2500,
	}
	feat := binols.ExtractMapFeaturesV4(wm, &binols.Characteristic{Format: binols.FormatUWord, Unit: "mbar"},
		binols.PerfilECU{Fabricante: "Continental", Familia: "SID321", Combustible: "DSL", Confianza: 92}, nil, 4*1024*1024)

	makeNodeDelta := func(baseVer uint64) *neural.LoRADelta {
		raw, err := neural.SaveBNN(base, neural.SaveOptions{QuantMode: neural.QuantFP32})
		if err != nil {
			t.Fatal(err)
		}
		m, _, err := neural.LoadBNN(raw, neural.LoadOptions{})
		if err != nil {
			t.Fatal(err)
		}
		m.ModelVersion = baseVer
		m.LearnFeedbackV4(neural.SampleV4{Features: feat, ECUClass: 5, MapClass: 3, FormatClass: 1, AnomalyLabel: 0, Weight: 1}, 3, 0.008)
		return m.ExportLoRADelta(8.0)
	}

	// 2 nodos en v5 + 2 nodos rezagados en v4 (ventana [V-1, V] debe aceptarlos)
	d1 := makeNodeDelta(5)
	d2 := makeNodeDelta(5)
	d3 := makeNodeDelta(4)
	d4 := makeNodeDelta(4)
	// 1 nodo obsoleto en v2 (fuera de ventana [4..5] -> rechazado por shape/version)
	dStale := makeNodeDelta(2)
	// 1 atacante que invierte solo B (invierte ΔW)
	dFlipB := makeNodeDelta(5)
	for k, vals := range dFlipB.Layers {
		if len(k) >= 2 && k[len(k)-2:] == ".B" {
			for i := range vals {
				vals[i] = -vals[i] * 25.0
			}
		}
	}
	// 1 atacante que invierte A y B a la vez (doble signo negativo en ΔW pero opuesto en B)
	dFlipBoth := makeNodeDelta(5)
	for _, vals := range dFlipBoth.Layers {
		for i := range vals {
			vals[i] = -vals[i] * 25.0
		}
	}

	aggDW, rep, err := AggregateEffectiveDeltaW([]*neural.LoRADelta{d1, d2, d3, d4, dStale, dFlipB, dFlipBoth}, 4, 5, 0.20, 0.10, base)
	if err != nil {
		t.Fatalf("AggregateEffectiveDeltaW v4 failed: %v", err)
	}
	if rep.RejectedShape != 1 {
		t.Fatalf("expected 1 stale delta rejected by window [4..5], got %+v", rep)
	}
	if rep.RejectedCosine != 2 {
		t.Fatalf("expected both Byzantine attackers (flipB + flipBoth) rejected by dual cosine guard, got %+v", rep)
	}
	if rep.AcceptedCount != 4 {
		t.Fatalf("expected 4 honest deltas accepted across [V-1, V], got %+v", rep)
	}

	// Fusionar ΔW amortiguado (0.35) en v4 y pasar Golden Gatekeeper ampliado (20 casos)
	golden := DefaultGoldenCases()
	baseMetrics := EvaluateGolden(base, golden)
	if err := base.MergeEffectiveDeltaW(aggDW, 0.35); err != nil {
		t.Fatalf("MergeEffectiveDeltaW v4 failed: %v", err)
	}
	candMetrics := EvaluateGolden(base, golden)
	if err := PassesGatekeeper(baseMetrics, candMetrics); err != nil {
		t.Fatalf("v4 merged model failed Gatekeeper: %v (base=%+v cand=%+v)", err, baseMetrics, candMetrics)
	}
}

func TestGoldenGatekeeper20CasesV3AndV4(t *testing.T) {
	cases := DefaultGoldenCases()
	if len(cases) != 20 {
		t.Fatalf("expected 20 expanded Golden cases (10 rich + 8 blind + 2 noise), got %d", len(cases))
	}

	// 1. Verificar con EmbeddedDefaultPack (v3 producción real)
	keys, err := binols.DefaultTrustedPublicKeys()
	if err != nil {
		t.Fatal(err)
	}
	pack, err := binols.VerifyAndParseCompatPack(binols.EmbeddedDefaultPack, binols.CompatVerifyOptions{
		TrustedKeys:  keys,
		AllowExpired: true,
	})
	if err != nil || pack.Model == nil {
		t.Fatalf("failed to load EmbeddedDefaultPack: %v", err)
	}
	gmV3 := EvaluateGolden(pack.Model, cases)
	if gmV3.Total != 20 || gmV3.BlindTotal != 8 || gmV3.NoiseTotal != 2 {
		t.Fatalf("unexpected Golden breakdown: %+v", gmV3)
	}
	if gmV3.NoiseRejected != 2 {
		t.Fatalf("expected embedded v3 to reject 2/2 hard noise cases, got %d/%d", gmV3.NoiseRejected, gmV3.NoiseTotal)
	}

	// 2. Verificar con v4-Pro bootstrap (rico + ciego + ruido)
	v4 := cloneSharedV4Bootstrap(t)
	gmV4 := EvaluateGolden(v4, cases)
	if gmV4.NoiseRejected != 2 {
		t.Fatalf("expected v4-Pro bootstrap to reject 2/2 hard noise cases, got %d/%d", gmV4.NoiseRejected, gmV4.NoiseTotal)
	}
	if gmV4.MapAccuracy < 0.70 || gmV4.BlindMapAccuracy < 0.50 || math.IsNaN(gmV4.MapAccuracy) {
		t.Fatalf("v4-Pro bootstrap Golden accuracy unexpectedly low: %+v", gmV4)
	}
	t.Logf("Golden 20-case comparison | v3-embedded: Map=%.1f%% Blind=%.1f%% ECU=%.1f%% Noise=%d/%d | v4-Pro-bootstrap: Map=%.1f%% Blind=%.1f%% ECU=%.1f%% Noise=%d/%d",
		gmV3.MapAccuracy*100, gmV3.BlindMapAccuracy*100, gmV3.ECUAccuracy*100, gmV3.NoiseRejected, gmV3.NoiseTotal,
		gmV4.MapAccuracy*100, gmV4.BlindMapAccuracy*100, gmV4.ECUAccuracy*100, gmV4.NoiseRejected, gmV4.NoiseTotal)
}
