package binols

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/binary"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"binols/neural"
)

func TestV4FeatureExtractorStrictAnonymityAndRawPhysicalSeparation(t *testing.T) {
	mat := make([][]float64, 12)
	for r := 0; r < 12; r++ {
		mat[r] = make([]float64, 16)
		for c := 0; c < 16; c++ {
			mat[r][c] = 1000 + float64(r*110+c*75)
		}
	}
	g8, rMin, rMax, rP10, rP90 := ComputeMapSurface8x8AndRawStats(mat)
	s32 := ComputeMapSurfaceStats(mat, FormatUWord, true)

	match := WaveformMapMatch{
		Valido: true, Filas: 12, Cols: 16, Confianza: 88, Unidad: "mbar", Formato: FormatUWord,
		Entropia: 5.0, Laplaciano: 165, EjeXNombre: "RPM", EjeYNombre: "IQ",
		EjeX: []float64{800, 2000, 3500, 4800}, EjeY: []float64{10, 30, 55, 75},
		HasSurface: true, Surface: s32, HasSurface8x8: true, Surface8x8: g8,
		HasRawRange: true, RawMin: rMin, RawMax: rMax, RawP10: rP10, RawP90: rP90,
		ROMOffset: 0.35, Factor: 0.1, Offset: 0,
	}
	lo, hi := 980.0, 2650.0
	ch1 := &Characteristic{Nombre: "SECRET_CLIENT_MAP", Format: FormatUWord, Unit: "mbar", Lower: &lo, Upper: &hi, NotaOrigen: "C:\\priv\\a.bin"}
	ch2 := &Characteristic{Nombre: "OTHER_NAME", Format: FormatUWord, Unit: "mbar", Lower: &lo, Upper: &hi, NotaOrigen: "D:\\x\\b.bin"}
	p1 := PerfilECU{Fabricante: "Bosch", Familia: "ME7.5", Combustible: "GAS", SoftwareID: "VIN_WVWZZZ", Confianza: 92}
	p2 := PerfilECU{Fabricante: "Bosch", Familia: "ME7.5", Combustible: "GAS", SoftwareID: "OTHER_VIN", Confianza: 92}

	f1 := ExtractMapFeaturesV4(match, ch1, p1, nil, 1024*1024)
	f2 := ExtractMapFeaturesV4(match, ch2, p2, nil, 1024*1024)
	if f1 != f2 {
		t.Fatalf("ExtractMapFeaturesV4 leaked private metadata into feature vector")
	}
	// Coherencia ME7 en f[45]
	if f1[45] != 1.0 {
		t.Fatalf("expected ME7.5 coherent flag f[45]==1.0, got %f", f1[45])
	}
	// Separación dominio crudo vs dominio físico en vista ciega
	blindMatch := match
	blindMatch.Unidad = "raw"
	blindMatch.EjeXNombre = ""
	blindMatch.EjeYNombre = ""
	blindCh := &Characteristic{Format: FormatUWord, Unit: "raw"}
	fb := ExtractMapFeaturesV4(blindMatch, blindCh, p1, nil, 1024*1024)

	// El dominio crudo [48..53] y la rejilla 8x8 [80..143] deben permanecer idénticos en ciego vs rico
	for i := 48; i <= 53; i++ {
		if math.Abs(float64(f1[i]-fb[i])) > 1e-6 {
			t.Fatalf("raw domain feature [%d] shifted between rich and blind: rich=%f blind=%f", i, f1[i], fb[i])
		}
	}
	for i := neural.V4TabularDim; i < neural.V4InputDim; i++ {
		if f1[i] != fb[i] {
			t.Fatalf("8x8 surface cell [%d] shifted between rich and blind", i)
		}
	}
	// El dominio físico [56..59] y unidades [64..71] deben ser 0 exacto en vista ciega
	if fb[56] != 0 || fb[57] != 0 || fb[58] != 0 || fb[64] != 0 {
		t.Fatalf("expected zero physical features in blind mode, got [56..58]=(%f,%f,%f) [64]=%f", fb[56], fb[57], fb[58], fb[64])
	}
}

func TestCrossSaveDedupDAMOSRealTemplateDimsAndGenericECU(t *testing.T) {
	// 1. Generic ECU no debe contaminar Other OEM (11)
	if ecuCls, _, _ := InferirClasesParaAprendizaje(Characteristic{Nombre: "Boost"}, PerfilECU{Fabricante: "Generic ECU"}); ecuCls != -1 {
		t.Fatalf("expected Generic ECU -> ecuClass=-1, got %d", ecuCls)
	}
	// 2. Descripciones DAMOS alemanas en ch.Descripcion con nombre opaco
	damosCases := []struct {
		desc    string
		wantMap int
	}{
		{"Ladedruck Sollwert Kennfeld", 3},
		{"Zündwinkel Grundkennfeld", 9},
		{"Fahrerwunsch Drehmoment", 1},
		{"Raildruck Sollwert", 7},
		{"Momentenbegrenzung Volllast", 2},
		{"Abgasrückführung Soll", 11},
	}
	for _, tc := range damosCases {
		_, gotMap, _ := InferirClasesParaAprendizaje(Characteristic{Nombre: "MAP_OPAQUE_01", Descripcion: tc.desc, Format: FormatUWord}, PerfilECU{Fabricante: "Bosch", Familia: "EDC17"})
		if gotMap != tc.wantMap {
			t.Fatalf("DAMOS desc %q: got mapClass=%d want=%d", tc.desc, gotMap, tc.wantMap)
		}
	}

	// 3. Deduplicación cross-save + dimensiones reales (12x16) y factor real (0.01) en MapTemplateRule enviada al Hub
	raw := make([]byte, 32*1024)
	for r := 0; r < 12; r++ {
		for c := 0; c < 16; c++ {
			binary.LittleEndian.PutUint16(raw[0x1000+(r*16+c)*2:], uint16(1000+r*95+c*60))
		}
	}
	img := &MemoryImage{Segmentos: []Segmento{{Inicio: 0, Bytes: raw}}}
	addr := uint64(0x1000)
	ecu := &Ecu{
		Nombre: "ME75_TEST",
		CompuMethods: map[string]CompuMethod{
			"CM_MBAR": {Nombre: "CM_MBAR", ConversionType: "LINEAR", TieneLinear: true, CoeffsLinear: [2]float64{0.01, 100.0}},
		},
		Caracteristicas: []Characteristic{
			{
				Nombre:      "MAP_001",
				Descripcion: "Ladedruck Sollwert",
				Address:     &addr,
				Dims:        []int{12, 16},
				Format:      FormatUWord,
				ByteOrder:   "MSB_FIRST",
				Unit:        "mbar",
				Conversion:  "CM_MBAR",
				AxisXName:   "nmot_w (RPM)",
				AxisYName:   "rl_w (Load)",
			},
		},
	}
	perfil := PerfilECU{Fabricante: "Bosch", Familia: "ME7.5", Combustible: "GAS", Confianza: 92}
	eng := NewBootstrappedNeuralEngine()

	// Primer Ctrl+S -> aprende 1 mapa; segundo Ctrl+S inmediato -> deduplicado (0)!
	if n1 := AprenderProyectoGuardadoConEcu(img, ecu, perfil, eng, 24); n1 != 1 {
		t.Fatalf("first save expected 1 map learned, got %d", n1)
	}
	if n2 := AprenderProyectoGuardadoConEcu(img, ecu, perfil, eng, 24); n2 != 0 {
		t.Fatalf("second identical save expected 0 (dedup), got %d", n2)
	}

	findings := eng.PendingFindings()
	if len(findings) != 1 || findings[0].Rows != 12 || findings[0].Cols != 16 || math.Abs(findings[0].Factor-0.01) > 1e-6 || findings[0].AxisXType != "RPM" || findings[0].AxisYType != "Load" {
		t.Fatalf("unexpected FindingRecord metadata: %+v", findings)
	}

	// Verificar que ContributeToHub envía plantilla con Rows=12, Cols=16, Factor=0.01 y marca LoRA como compartido
	var gotWire HubContributionWire
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&gotWire)
		w.WriteHeader(http.StatusAccepted)
		_, _ = w.Write([]byte(`{"accepted":2,"effective_quorum":2}`))
	}))
	defer srv.Close()

	dir := t.TempDir()
	_, err := ContributeToHub(context.Background(), HubContributeConfig{
		Enabled:       true,
		HubBaseURL:    srv.URL,
		PoWDifficulty: 4,
		HTTPClient:    srv.Client(),
		StorageDir:    dir,
	}, eng)
	if err != nil {
		t.Fatalf("ContributeToHub failed: %v", err)
	}
	if len(gotWire.Templates) != 1 || gotWire.Templates[0].Rows != 12 || gotWire.Templates[0].Cols != 16 || math.Abs(gotWire.Templates[0].Factor-0.01) > 1e-6 {
		t.Fatalf("Hub wire template missing real dims/factor: %+v", gotWire.Templates)
	}
	if eng.Model.HasUnsharedLoRA() {
		t.Fatalf("expected HasUnsharedLoRA()==false after successful Hub upload")
	}

	// Segundo ContributeToHub inmediato sin nuevo aprendizaje -> ErrNoPendingContribution (fin a re-envíos repetidos)
	if _, err := ContributeToHub(context.Background(), HubContributeConfig{
		Enabled:       true,
		HubBaseURL:    srv.URL,
		PoWDifficulty: 4,
		HTTPClient:    srv.Client(),
		StorageDir:    dir,
	}, eng); err != ErrNoPendingContribution {
		t.Fatalf("expected ErrNoPendingContribution on immediate re-share, got %v", err)
	}
}

func TestLoRALifecycleNoDoubleCountAcrossOTA(t *testing.T) {
	eng := NewBootstrappedNeuralEngine()
	eng.Model.ModelVersion = 4
	m := WaveformMapMatch{Valido: true, Filas: 12, Cols: 16, Confianza: 70, Formato: FormatUWord, Entropia: 4.9, Laplaciano: 150}
	perfil := PerfilECU{Fabricante: "Bosch", Familia: "EDC17", Combustible: "DSL", Confianza: 94}

	// 1. Usuario entrena localmente y NO comparte todavía -> OTA v5 debe conservar su LoRA privado
	eng.LearnFromConfirmation(m, nil, perfil, nil, 2*1024*1024, 3, 7, 1, true)
	if !eng.Model.HasUnsharedLoRA() {
		t.Fatalf("expected unshared LoRA")
	}
	freshV5 := NewBootstrappedNeuralEngine().Model
	freshV5.ModelVersion = 5
	ApplyCompatPackHot(&LoadedCompatPack{Manifest: CompatManifest{CompatManifestUnsigned: CompatManifestUnsigned{PackVersion: 5}}, Model: freshV5}, eng)
	if eng.LocalSamplesCount() == 0 {
		t.Fatalf("expected unshared local LoRA preserved across OTA hot-reload")
	}

	// 2. Ahora usuario comparte al Hub (MarkLoRAShared) y luego llega OTA v6 -> NO debe reaplicar LoRA ya compartido!
	eng.Model.MarkLoRAShared()
	freshV6 := NewBootstrappedNeuralEngine().Model
	freshV6.ModelVersion = 6
	ApplyCompatPackHot(&LoadedCompatPack{Manifest: CompatManifest{CompatManifestUnsigned: CompatManifestUnsigned{PackVersion: 6}}, Model: freshV6}, eng)
	if eng.LocalSamplesCount() != 0 {
		t.Fatalf("expected shared LoRA NOT double-counted on newer OTA v6, got localSamples=%d", eng.LocalSamplesCount())
	}
}

func TestV4BootstrappedEngineSignedPackHotSwapAndAdapterPersistence(t *testing.T) {
	engV4 := NewBootstrappedNeuralEngineV4()
	if !engV4.Model.IsV4() || engV4.Model.SchemaVersion() != neural.FeatureSchemaV4 {
		t.Fatalf("expected v4-Pro model")
	}
	if p := engV4.Model.ParamCount(); p < 400000 {
		t.Fatalf("expected >=400k params in v4-Pro, got %d", p)
	}

	// 1. Clasificación en v4-Pro
	g8Boost, s32Boost := SynthesizeArchetypeSurface8x8(3, 16, 16, 980, 2650, FormatUWord, true)
	boostWM := WaveformMapMatch{
		Valido: true, Filas: 16, Cols: 16, Confianza: 90, Unidad: "mbar", Formato: FormatUWord,
		Entropia: 5.1, Laplaciano: 180, EjeXNombre: "RPM", EjeYNombre: "IQ",
		EjeX: []float64{800, 1600, 2400, 3200, 4000, 4800}, EjeY: []float64{0, 20, 40, 60, 75},
		HasSurface: true, Surface: s32Boost, HasSurface8x8: true, Surface8x8: g8Boost,
		HasRawRange: true, RawMin: 980, RawMax: 2650, RawP10: 1100, RawP90: 2500,
	}
	pEDC17 := PerfilECU{Fabricante: "Bosch", Familia: "EDC17", Combustible: "DSL", Confianza: 95}
	res := engV4.EvaluateWithEnsemble(boostWM, &Characteristic{Format: FormatUWord, Unit: "mbar"}, pEDC17, nil, 2*1024*1024)
	if res.Prediction.MapClass != 3 || res.Prediction.ECUClass != 3 {
		t.Fatalf("v4-Pro bootstrap misclassified Boost/EDC17: map=%d (%s) ecu=%d (%s)",
			res.Prediction.MapClass, res.Prediction.MapName, res.Prediction.ECUClass, res.Prediction.ECUName)
	}

	// 2. Empaquetar v4-Pro en .bpack firmado Ed25519 (INT8) y hacer hot-swap desde un motor v3
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 29, 20, 0, 0, 0, time.UTC)
	engV4.Model.ModelVersion = 10
	packBytes, manifest, err := BuildSignedCompatPack(CompatPackInput{
		PackVersion: 10,
		IssuedAt:    now,
		ExpiresAt:   now.Add(90 * 24 * time.Hour),
		KeyID:       "v4-test-key",
		Notes:       "v4-Pro INT8 test pack",
		Model:       engV4.Model,
		QuantMode:   neural.QuantInt8,
	}, priv)
	if err != nil {
		t.Fatalf("BuildSignedCompatPack v4 failed: %v", err)
	}
	if manifest.MinFeatureSchema != neural.FeatureSchemaV4 {
		t.Fatalf("expected MinFeatureSchema=%d, got %d", neural.FeatureSchemaV4, manifest.MinFeatureSchema)
	}
	if len(packBytes) > 550*1024 {
		t.Fatalf("expected compact v4 INT8 .bpack <= 550 KiB, got %d bytes", len(packBytes))
	}

	loaded, err := VerifyAndParseCompatPack(packBytes, CompatVerifyOptions{
		TrustedKeys: []ed25519.PublicKey{pub},
		MinVersion:  10,
		Now:         now.Add(time.Hour),
	})
	if err != nil || loaded.Model == nil || !loaded.Model.IsV4() {
		t.Fatalf("VerifyAndParseCompatPack v4 failed: loaded=%+v err=%v", loaded, err)
	}

	// Hot-swap desde un motor v3 a v4-Pro sin crash ni corrupción de adaptador
	engLive := NewBootstrappedNeuralEngine()
	ApplyCompatPackHot(loaded, engLive)
	if !engLive.Model.IsV4() || engLive.ModelVersion() != 10 {
		t.Fatalf("hot-swap v3->v4 failed: isV4=%v ver=%d", engLive.Model.IsV4(), engLive.ModelVersion())
	}

	// 3. Aprendizaje local FFA-LoRA v4 + persistencia en disco (user_adapter.json)
	dir := t.TempDir()
	for i := 0; i < 4; i++ {
		engLive.LearnFromConfirmation(boostWM, &Characteristic{Format: FormatUWord, Unit: "mbar", Dims: []int{16, 16}}, pEDC17, nil, 2*1024*1024, 3, 3, 1, true)
	}
	if err := engLive.SaveLocalAdapter(dir); err != nil {
		t.Fatalf("SaveLocalAdapter v4 failed: %v", err)
	}
	loaded2, _ := VerifyAndParseCompatPack(packBytes, CompatVerifyOptions{
		TrustedKeys: []ed25519.PublicKey{pub},
		MinVersion:  10,
		Now:         now.Add(time.Hour),
	})
	engReload := NewNeuralEngineFromModel(loaded2.Model)
	if ok, err := engReload.LoadLocalAdapter(dir); err != nil || !ok {
		t.Fatalf("LoadLocalAdapter v4 failed: ok=%v err=%v", ok, err)
	}
	if engReload.LocalSamplesCount() != engLive.LocalSamplesCount() {
		t.Fatalf("reloaded v4 adapter sample count mismatch: got %d want %d", engReload.LocalSamplesCount(), engLive.LocalSamplesCount())
	}
}
