package hub

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"binols"
	"binols/neural"
)

func TestAdaptiveAutoQuorumScaling(t *testing.T) {
	cfg := QuorumConfig{Mode: QuorumAuto, Min: 2, Max: 10}
	cases := []struct {
		nodes int
		want  int
	}{
		{0, 2},
		{5, 2},
		{10, 2},
		{25, 3},
		{120, 5},
		{500, 10}, // ceil(sqrt(500)/2)=12 -> clamped to Max=10
	}
	for _, tc := range cases {
		if got := cfg.EffectiveQuorum(tc.nodes); got != tc.want {
			t.Fatalf("EffectiveQuorum(%d) = %d, want %d", tc.nodes, got, tc.want)
		}
	}
	fixed := QuorumConfig{Mode: QuorumFixed, Min: 4, Max: 10}
	if got := fixed.EffectiveQuorum(500); got != 4 {
		t.Fatalf("fixed quorum expected 4, got %d", got)
	}
}

func TestEndToEndMultiNodeByzantineDefenseAndClientSync(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 15, 18, 0, 0, 0, time.UTC)

	h, err := New(Config{
		DataDir: t.TempDir(),
		Quorum:  QuorumConfig{Mode: QuorumAuto, Min: 3, Max: 10},
		SignKey: priv,
		KeyID:   "hub-test-key",
	})
	if err != nil {
		t.Fatal(err)
	}
	h.SetClock(func() time.Time { return now })

	srv := httptest.NewServer(h.Handler())
	defer srv.Close()

	// 1. Cliente Binols descarga v1 inicial
	clientStore, err := binols.NewCompatStore(t.TempDir(), []ed25519.PublicKey{pub})
	if err != nil {
		t.Fatal(err)
	}
	clientStore.SetClock(func() time.Time { return now })

	upd1, err := clientStore.CheckAndUpdate(context.Background(), binols.CompatUpdateConfig{
		Enabled: true,
		PackURL: srv.URL + "/v1/pack/latest",
	})
	if err != nil || !upd1.Updated || upd1.Version != 1 {
		t.Fatalf("client initial sync failed: res=%+v err=%v", upd1, err)
	}

	// 2. Simular 5 nodos honestos entrenando un nuevo arquetipo y proponiendo una nueva ECU
	newECURule := binols.ECUProfileRule{
		ID:          "ecu-continental-sid321",
		AllPatterns: []string{"CONTINENTAL", "SID321"},
		Fabricante:  "Continental",
		Familia:     "SID321",
		Combustible: "DSL",
		BigEndian:   false,
		Confianza:   93,
	}
	newFeat := binols.ExtractMapFeatures(
		binols.WaveformMapMatch{Valido: true, Filas: 16, Cols: 16, Confianza: 88, TipoMapa: "Boost Target", Unidad: "mbar", Formato: binols.FormatUWord, Entropia: 5.1, Laplaciano: 185},
		&binols.Characteristic{Format: binols.FormatUWord, Unit: "mbar"},
		binols.PerfilECU{Fabricante: "Continental", Familia: "SID321", Combustible: "DSL", Confianza: 93}, nil, 4*1024*1024,
	)

	postContrib := func(p ContributionPayload) {
		t.Helper()
		b, _ := json.Marshal(p)
		resp, err := http.Post(srv.URL+"/v1/contribute", "application/json", bytes.NewReader(b))
		if err != nil {
			t.Fatalf("POST /v1/contribute failed: %v", err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusAccepted {
			t.Fatalf("expected 202 Accepted, got %d", resp.StatusCode)
		}
	}

	// Spammer intenta votar 5 veces con el mismo NodeID -> solo debe contar como 1 voto
	for i := 0; i < 5; i++ {
		postContrib(ContributionPayload{
			NodeID:       "spam-node-01",
			BaseVersion:  1,
			ECUProposals: []binols.ECUProfileRule{{ID: "fake-ecu", AllPatterns: []string{"FAKE_ONLY_1_NODE"}, Fabricante: "Fake", Familia: "X1"}},
		})
	}
	// 5 nodos honestos envían delta LoRA + nueva ECU SID321
	for i := 1; i <= 5; i++ {
		localModel := binols.NewBootstrappedNeuralEngine().Model
		localModel.ModelVersion = 1
		localModel.LearnFeedback(neural.Sample{Features: newFeat, ECUClass: 5, MapClass: 3, FormatClass: 1, AnomalyLabel: 0}, 3, 0.01)
		delta := localModel.ExportLoRADelta(16.0)
		postContrib(ContributionPayload{
			NodeID:       "honest-node-0" + string(rune('0'+i)),
			BaseVersion:  1,
			Delta:        delta,
			ECUProposals: []binols.ECUProfileRule{newECURule},
		})
	}

	// 1 atacante bizantino envía un delta invertido extremo (envenenamiento)
	poisonModel := binols.NewBootstrappedNeuralEngine().Model
	poisonModel.ModelVersion = 1
	poisonModel.LearnFeedback(neural.Sample{Features: newFeat, ECUClass: 5, MapClass: 3, FormatClass: 1}, 2, 0.01)
	poisonDelta := poisonModel.ExportLoRADelta(16.0)
	for k, vals := range poisonDelta.Layers {
		for j := range vals {
			poisonDelta.Layers[k][j] = -vals[j] * 40.0
		}
	}
	postContrib(ContributionPayload{
		NodeID:      "attacker-node-99",
		BaseVersion: 1,
		Delta:       poisonDelta,
	})

	// 3. Consolidar: debe promover SID321, NO promover fake-ecu (solo 1 voto),
	//    rechazar el delta envenenado por filtro coseno y pasar Golden Gatekeeper -> publicar v2!
	res, err := h.Consolidate()
	if err != nil {
		t.Fatalf("Consolidate failed: %v", err)
	}
	if !res.Published || res.NewVersion != 2 {
		t.Fatalf("expected published v2, got %+v", res)
	}
	if res.PromotedECU != 1 {
		t.Fatalf("expected exactly 1 promoted ECU (SID321), got %d", res.PromotedECU)
	}
	if res.DeltaReport.RejectedCosine < 1 {
		t.Fatalf("expected poisoned attacker delta to be rejected by cosine filter: %+v", res.DeltaReport)
	}

	// Confirmar que fake-ecu sigue atrapada en cuarentena con 1 solo voto
	q := h.ListQuarantine()
	if len(q) != 1 || q[0].Votes != 1 {
		t.Fatalf("expected fake-ecu to stay in quarantine with 1 vote, got %+v", q)
	}

	// 4. Todos los clientes Binols descargan automáticamente v2 y reconocen SID321 en caliente
	upd2, err := clientStore.CheckAndUpdate(context.Background(), binols.CompatUpdateConfig{
		Enabled: true,
		PackURL: srv.URL + "/v1/pack/latest",
	})
	if err != nil || !upd2.Updated || upd2.Version != 2 {
		t.Fatalf("client sync to v2 failed: res=%+v err=%v", upd2, err)
	}
	defer binols.SetDynamicECUProfileRules(nil)
	binols.ApplyCompatPackHot(upd2.Pack, nil)
	perfil := binols.DetectarPerfilECU([]byte("HEADER_CONTINENTAL_SID321_FLASH"))
	if perfil.Fabricante != "Continental" || perfil.Familia != "SID321" {
		t.Fatalf("client did not hot-load newly learned ECU SID321: %+v", perfil)
	}

	// 5. Siguiente consulta del cliente -> 304 Not Modified
	upd3, err := clientStore.CheckAndUpdate(context.Background(), binols.CompatUpdateConfig{
		Enabled: true,
		PackURL: srv.URL + "/v1/pack/latest",
	})
	if err != nil || !upd3.NotModified {
		t.Fatalf("expected 304 NotModified after v2 sync, got res=%+v err=%v", upd3, err)
	}
}
