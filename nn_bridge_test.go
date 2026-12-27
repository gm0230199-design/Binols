package binols

import (
	"testing"

	"binols/neural"
)

func TestExtractMapFeaturesStrictAnonymity(t *testing.T) {
	match := WaveformMapMatch{
		Valido:     true,
		Filas:      16,
		Cols:       16,
		Confianza:  88,
		TipoMapa:   "Boost Target",
		Unidad:     "mbar",
		Formato:    FormatUWord,
		Entropia:   5.1,
		Laplaciano: 175,
		EjeX:       []float64{800, 1500, 2500, 3500, 4500},
		EjeY:       []float64{10, 25, 45, 65},
		EjeXNombre: "RPM",
		EjeYNombre: "IQ",
	}

	ch1 := &Characteristic{
		Nombre:      "CLIENT_JOHN_DOE_SECRET_BOOST_MAP",
		Format:      FormatUWord,
		Unit:        "mbar",
		NotaOrigen:  "C:\\Users\\taller\\Desktop\\cliente_privado.bin",
		GhidraXRefs: []string{"FUN_80012340:ld.hu"},
	}
	ch2 := &Characteristic{
		Nombre:      "OTHER_NAME_XYZ",
		Format:      FormatUWord,
		Unit:        "mbar",
		NotaOrigen:  "D:\\otro\\archivo.bin",
		GhidraXRefs: nil,
	}

	p1 := PerfilECU{Fabricante: "Bosch", Familia: "EDC17", Combustible: "DSL", SoftwareID: "1037512345_VIN_WVWZZZ1KZ", Confianza: 94}
	p2 := PerfilECU{Fabricante: "Bosch", Familia: "EDC17", Combustible: "DSL", SoftwareID: "9999999999_OTHER_VIN", Confianza: 94}

	f1 := ExtractMapFeatures(match, ch1, p1, nil, 2*1024*1024)
	f2 := ExtractMapFeatures(match, ch2, p2, nil, 2*1024*1024)

	if f1 != f2 {
		t.Fatalf("ExtractMapFeatures leaked private metadata (SoftwareID/Nombre/NotaOrigen) into feature vector")
	}
}

func TestBootstrappedNeuralEngineClassifiesArchetypes(t *testing.T) {
	eng := NewBootstrappedNeuralEngine()

	// Caso 1: Boost Target en Bosch EDC17 (16x16 mbar)
	boostMatch := WaveformMapMatch{
		Valido: true, Filas: 16, Cols: 16, Confianza: 90,
		TipoMapa: "Boost Target", Unidad: "mbar", Formato: FormatUWord,
		Entropia: 5.05, Laplaciano: 175,
		EjeX: []float64{800, 1200, 1600, 2000, 2400, 2800, 3200, 3600, 4000, 4400, 4800},
		EjeY: []float64{5, 15, 25, 35, 45, 55, 65, 75},
		EjeXNombre: "RPM", EjeYNombre: "IQ",
	}
	pEDC17 := PerfilECU{Fabricante: "Bosch", Familia: "EDC17", Combustible: "DSL", Confianza: 95}
	resBoost := eng.EvaluateWithEnsemble(boostMatch, &Characteristic{Format: FormatUWord, Unit: "mbar"}, pEDC17, nil, 2*1024*1024)
	if resBoost.Prediction.MapClass != 3 {
		t.Fatalf("expected Boost Target (class 3), got %d (%s, conf=%.2f)",
			resBoost.Prediction.MapClass, resBoost.Prediction.MapName, resBoost.Prediction.MapConf)
	}
	if resBoost.Prediction.ECUClass != 3 {
		t.Fatalf("expected Bosch EDC17/MED17 (class 3), got %d (%s)",
			resBoost.Prediction.ECUClass, resBoost.Prediction.ECUName)
	}

	// Caso 2: Rail Pressure en Bosch MD1
	railMatch := WaveformMapMatch{
		Valido: true, Filas: 16, Cols: 16, Confianza: 91,
		TipoMapa: "Rail Pressure", Unidad: "bar", Formato: FormatUWord,
		Entropia: 5.0, Laplaciano: 160,
		EjeX: []float64{800, 1600, 2400, 3200, 4000, 4800},
		EjeY: []float64{0, 20, 40, 60, 75},
		EjeXNombre: "RPM", EjeYNombre: "IQ",
	}
	pMD1 := PerfilECU{Fabricante: "Bosch", Familia: "MD1", Combustible: "DSL", Confianza: 95}
	resRail := eng.EvaluateWithEnsemble(railMatch, &Characteristic{Format: FormatUWord, Unit: "bar"}, pMD1, nil, 8*1024*1024)
	if resRail.Prediction.MapClass != 7 {
		t.Fatalf("expected Rail Pressure (class 7), got %d (%s, conf=%.2f)",
			resRail.Prediction.MapClass, resRail.Prediction.MapName, resRail.Prediction.MapConf)
	}

	// Caso 3: Ruido cifrado debe reportar alta anomalía
	noiseMatch := WaveformMapMatch{
		Valido: false, Filas: 1, Cols: 1, Confianza: 5, EsRuido: true,
		Formato: FormatUByte, Entropia: 7.95, Laplaciano: 9800,
	}
	resNoise := eng.EvaluateWithEnsemble(noiseMatch, &Characteristic{Format: FormatUByte}, PerfilECU{}, nil, 512*1024)
	if resNoise.Prediction.AnomalyScore < 0.7 {
		t.Fatalf("expected high anomaly score on encrypted/random noise, got %.3f", resNoise.Prediction.AnomalyScore)
	}
}

func TestEnsembleZeroRegressionOnOODAndLocalLearning(t *testing.T) {
	eng := NewBootstrappedNeuralEngine()
	// Forzar umbral OOD estricto sobre un caso ambiguo para comprobar fallback 0-regresión
	eng.Model.OODThreshold = 0.20

	ambiguous := WaveformMapMatch{
		Valido: true, Filas: 7, Cols: 11, Confianza: 72,
		TipoMapa: "Custom Heuristic Map", Formato: FormatUWord,
		Entropia: 6.4, Laplaciano: 2200,
	}
	res := eng.EvaluateWithEnsemble(ambiguous, nil, PerfilECU{}, nil, 1024*1024)
	if res.Source != "heuristic" || res.FinalMapType != "Custom Heuristic Map" {
		t.Fatalf("expected heuristic fallback on OOD, got source=%q type=%q", res.Source, res.FinalMapType)
	}
	if !res.IsNewDiscovery {
		t.Fatalf("expected IsNewDiscovery=true when OOD triggers")
	}

	// Confirmación del usuario entrena LoRA y encola hallazgo anónimo
	eng.Model.OODThreshold = 0.85
	for i := 0; i < 8; i++ {
		eng.LearnFromConfirmation(ambiguous, nil, PerfilECU{Fabricante: "Denso", Familia: "SH7058", BigEndian: true, Confianza: 85}, nil, 1024*1024, 8, 10, 2, true)
	}
	findings := eng.PendingFindings()
	if len(findings) != 8 {
		t.Fatalf("expected 8 pending anonymous findings, got %d", len(findings))
	}
	if findings[0].SchemaVersion != neural.FeatureSchemaVersion || !findings[0].ChecksumOK {
		t.Fatalf("unexpected finding metadata: %+v", findings[0])
	}
	eng.ClearFindings()
	if len(eng.PendingFindings()) != 0 {
		t.Fatalf("expected empty findings after ClearFindings")
	}
}

func TestNeuralEngineLocalAdapterDiskPersistence(t *testing.T) {
	dir := t.TempDir()
	eng1 := NewBootstrappedNeuralEngine()
	m := WaveformMapMatch{
		Valido: true, Filas: 12, Cols: 12, Confianza: 75,
		Formato: FormatUWord, Entropia: 5.2, Laplaciano: 310,
	}
	perfil := PerfilECU{Fabricante: "Denso", Familia: "SH7058", BigEndian: true, Confianza: 88}

	for i := 0; i < 6; i++ {
		eng1.LearnFromConfirmation(m, nil, perfil, nil, 1024*1024, 8, 11, 2, true)
	}
	pred1 := eng1.EvaluateWithEnsemble(m, nil, perfil, nil, 1024*1024).Prediction

	if err := eng1.SaveLocalAdapter(dir); err != nil {
		t.Fatalf("SaveLocalAdapter failed: %v", err)
	}

	// Simular reinicio limpio de Binols: nuevo motor base que carga user_adapter.json
	eng2 := NewBootstrappedNeuralEngine()
	loaded, err := eng2.LoadLocalAdapter(dir)
	if err != nil || !loaded {
		t.Fatalf("LoadLocalAdapter failed: loaded=%v err=%v", loaded, err)
	}
	pred2 := eng2.EvaluateWithEnsemble(m, nil, perfil, nil, 1024*1024).Prediction
	if pred1.MapClass != pred2.MapClass || pred1.ECUClass != pred2.ECUClass {
		t.Fatalf("persisted LoRA prediction mismatch: before=(%d,%d) after=(%d,%d)",
			pred1.ECUClass, pred1.MapClass, pred2.ECUClass, pred2.MapClass)
	}
}
