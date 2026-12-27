package binols

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"binols/neural"
)

func TestHubMeshPrefsPersistence(t *testing.T) {
	dir := t.TempDir()
	p0, err := LoadHubMeshPrefs(dir)
	if err != nil {
		t.Fatalf("LoadHubMeshPrefs empty failed: %v", err)
	}
	if !p0.AutoShare || p0.LastSharedUnix != 0 {
		t.Fatalf("expected factory AutoShare=true default prefs, got %+v", p0)
	}

	// Un archivo legacy sin auto_share_set debe migrar automáticamente a AutoShare=true
	legacyPath := filepath.Join(dir, hubPrefsFileName)
	if err := os.WriteFile(legacyPath, []byte(`{"auto_share":false,"cached_hub_url":"https://hub.example.org"}`), 0o600); err != nil {
		t.Fatalf("write legacy prefs failed: %v", err)
	}
	pLegacy, err := LoadHubMeshPrefs(dir)
	if err != nil {
		t.Fatalf("LoadHubMeshPrefs legacy failed: %v", err)
	}
	if !pLegacy.AutoShare || pLegacy.CachedHubURL != "https://hub.example.org" {
		t.Fatalf("expected legacy migration to AutoShare=true, got %+v", pLegacy)
	}

	// Si el usuario desmarca explícitamente (AutoShareSet=true, AutoShare=false), debe respetarse
	optOut := HubMeshPrefs{AutoShare: false, AutoShareSet: true}
	if err := SaveHubMeshPrefs(dir, optOut); err != nil {
		t.Fatalf("SaveHubMeshPrefs optOut failed: %v", err)
	}
	gotOptOut, err := LoadHubMeshPrefs(dir)
	if err != nil {
		t.Fatalf("LoadHubMeshPrefs optOut reload failed: %v", err)
	}
	if gotOptOut.AutoShare || !gotOptOut.AutoShareSet {
		t.Fatalf("expected explicit opt-out preserved, got %+v", gotOptOut)
	}

	want := HubMeshPrefs{
		AutoShare:      true,
		AutoShareSet:   true,
		LastSharedUnix: 1700000123,
		CachedHubURL:   "https://hub.example.org",
		CachedHubUnix:  1700000100,
	}
	if err := SaveHubMeshPrefs(dir, want); err != nil {
		t.Fatalf("SaveHubMeshPrefs failed: %v", err)
	}
	got, err := LoadHubMeshPrefs(dir)
	if err != nil {
		t.Fatalf("LoadHubMeshPrefs reload failed: %v", err)
	}
	if got != want {
		t.Fatalf("prefs mismatch: got %+v want %+v", got, want)
	}
}

func TestResolveOfficialHubURLAndZeroURLContribute(t *testing.T) {
	t.Setenv("BINOLS_HUB_URL", "")
	dir := t.TempDir()

	var contributeHits atomic.Int32
	var hubSrv *httptest.Server
	hubSrv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/hub_endpoint.json":
			active := true
			_ = json.NewEncoder(w).Encode(HubEndpointManifest{
				HubURL: hubSrv.URL,
				Active: &active,
			})
		case "/hub_paused.json":
			active := false
			_ = json.NewEncoder(w).Encode(HubEndpointManifest{
				HubURL: hubSrv.URL,
				Active: &active,
			})
		case "/hub_insecure.json":
			active := true
			_ = json.NewEncoder(w).Encode(HubEndpointManifest{
				HubURL: "http://example.com/hub",
				Active: &active,
			})
		case "/v1/contribute":
			contributeHits.Add(1)
			var wire HubContributionWire
			if err := json.NewDecoder(r.Body).Decode(&wire); err != nil {
				http.Error(w, "bad json", http.StatusBadRequest)
				return
			}
			if err := VerifyContributionProof(
				wire.NodeID, wire.NodePubKeyHex, wire.SignatureHex,
				wire.BaseVersion, wire.TimestampUnix, wire.PoWNonce,
				wire.Delta, wire.ECUProposals, wire.Checksums, wire.Templates,
				time.Now().UTC().Unix(), 4,
			); err != nil {
				http.Error(w, err.Error(), http.StatusForbidden)
				return
			}
			w.WriteHeader(http.StatusAccepted)
			_ = json.NewEncoder(w).Encode(HubContributeResult{
				Accepted:        1,
				EffectiveQuorum: 2,
				NodeID:          wire.NodeID,
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer hubSrv.Close()

	// 1. 404 y active=false deben devolver ErrOfficialHubNotPublished
	if _, err := ResolveOfficialHubURL(context.Background(), dir, hubSrv.URL+"/missing.json", hubSrv.Client()); !errors.Is(err, ErrOfficialHubNotPublished) {
		t.Fatalf("expected ErrOfficialHubNotPublished on 404, got %v", err)
	}
	if _, err := ResolveOfficialHubURL(context.Background(), dir, hubSrv.URL+"/hub_paused.json", hubSrv.Client()); !errors.Is(err, ErrOfficialHubNotPublished) {
		t.Fatalf("expected ErrOfficialHubNotPublished on active=false, got %v", err)
	}
	// 2. Anti-SSRF: HTTP no-loopback debe rechazarse
	if _, err := ResolveOfficialHubURL(context.Background(), dir, hubSrv.URL+"/hub_insecure.json", hubSrv.Client()); err == nil {
		t.Fatalf("expected anti-SSRF rejection for remote http:// hub_url")
	}

	// 3. Cola vacía devuelve ErrNoPendingContribution sin hacer llamadas HTTP
	eng := NewBootstrappedNeuralEngine()
	if _, err := ContributeToHub(context.Background(), HubContributeConfig{
		Enabled:       true,
		ManifestURL:   hubSrv.URL + "/hub_endpoint.json",
		PoWDifficulty: 4,
		HTTPClient:    hubSrv.Client(),
		StorageDir:    dir,
	}, eng); !errors.Is(err, ErrNoPendingContribution) {
		t.Fatalf("expected ErrNoPendingContribution, got %v", err)
	}
	if contributeHits.Load() != 0 {
		t.Fatalf("expected 0 hub hits when queue is empty")
	}

	// 4. Agregar un hallazgo pendiente y contribuir SIN HubBaseURL manual (1 clic automático)
	eng.RestoreFindings([]FindingRecord{{
		SchemaVersion: neural.FeatureSchemaVersion,
		ECUClass:      1,
		MapClass:      3,
		FormatClass:   1,
		ChecksumOK:    true,
	}})
	res, err := ContributeToHub(context.Background(), HubContributeConfig{
		Enabled:       true,
		HubBaseURL:    "", // vacío: debe resolverse en automático vía ManifestURL
		ManifestURL:   hubSrv.URL + "/hub_endpoint.json",
		PoWDifficulty: 4,
		HTTPClient:    hubSrv.Client(),
		StorageDir:    dir,
	}, eng)
	if err != nil {
		t.Fatalf("zero-URL ContributeToHub failed: %v", err)
	}
	if res.Accepted != 1 || res.NodeID == "" || contributeHits.Load() != 1 {
		t.Fatalf("unexpected contribute result: %+v hits=%d", res, contributeHits.Load())
	}
	if len(eng.PendingFindings()) != 0 {
		t.Fatalf("expected pending findings cleared after accepted contribution")
	}

	// 5. TryAutoContributeToHub respeta desactivación explícita (AutoShare=false, AutoShareSet=true => 0 tráfico)
	// y conserva cola si Hub no está publicado cuando AutoShare=true (valor de fábrica).
	if err := SaveHubMeshPrefs(dir, HubMeshPrefs{AutoShare: false, AutoShareSet: true}); err != nil {
		t.Fatalf("SaveHubMeshPrefs opt-out failed: %v", err)
	}
	eng.RestoreFindings([]FindingRecord{{SchemaVersion: neural.FeatureSchemaVersion, ECUClass: 1, MapClass: 2, FormatClass: 1, ChecksumOK: true}})
	_, attempted, err := TryAutoContributeToHub(context.Background(), HubContributeConfig{
		ManifestURL:   hubSrv.URL + "/hub_endpoint.json",
		PoWDifficulty: 4,
		HTTPClient:    hubSrv.Client(),
		StorageDir:    dir,
	}, eng, time.Second)
	if err != nil || attempted {
		t.Fatalf("expected no auto-share when explicitly disabled, got attempted=%v err=%v", attempted, err)
	}

	// Reactivar AutoShare y probar con Hub 404 => la cola local debe mantenerse intacta
	if err := SaveHubMeshPrefs(dir, HubMeshPrefs{AutoShare: true, AutoShareSet: true}); err != nil {
		t.Fatalf("SaveHubMeshPrefs failed: %v", err)
	}
	_, attempted, err = TryAutoContributeToHub(context.Background(), HubContributeConfig{
		ManifestURL:   hubSrv.URL + "/missing.json",
		PoWDifficulty: 4,
		HTTPClient:    hubSrv.Client(),
		StorageDir:    dir,
	}, eng, time.Second)
	if !attempted || !errors.Is(err, ErrOfficialHubNotPublished) {
		t.Fatalf("expected ErrOfficialHubNotPublished with AutoShare=true on 404, got attempted=%v err=%v", attempted, err)
	}
	if len(eng.PendingFindings()) != 1 {
		t.Fatalf("pending findings must be preserved when Hub is unavailable, got %d", len(eng.PendingFindings()))
	}

	// Ahora contra el Hub activo => sube automáticamente y vacía la cola
	resAuto, attempted, err := TryAutoContributeToHub(context.Background(), HubContributeConfig{
		ManifestURL:   hubSrv.URL + "/hub_endpoint.json",
		PoWDifficulty: 4,
		HTTPClient:    hubSrv.Client(),
		StorageDir:    dir,
	}, eng, time.Second)
	if err != nil || !attempted || resAuto.Accepted != 1 {
		t.Fatalf("expected successful auto-share, got res=%+v attempted=%v err=%v", resAuto, attempted, err)
	}
	if len(eng.PendingFindings()) != 0 {
		t.Fatalf("expected queue cleared after successful auto-share")
	}

	// Inmediatamente después, el cooldown debe evitar re-envíos redundantes
	eng.RestoreFindings([]FindingRecord{{SchemaVersion: neural.FeatureSchemaVersion, ECUClass: 1, MapClass: 4, FormatClass: 1, ChecksumOK: true}})
	_, attempted, err = TryAutoContributeToHub(context.Background(), HubContributeConfig{
		ManifestURL:   hubSrv.URL + "/hub_endpoint.json",
		PoWDifficulty: 4,
		HTTPClient:    hubSrv.Client(),
		StorageDir:    dir,
	}, eng, 5*time.Minute)
	if err != nil || attempted {
		t.Fatalf("expected cooldown to skip immediate re-upload, got attempted=%v err=%v", attempted, err)
	}
}

func TestAprenderProyectoGuardadoYAutoCompartirAlHub(t *testing.T) {
	t.Setenv("BINOLS_HUB_URL", "")
	dir := t.TempDir()

	// Imagen sintética 64 KB con 3 superficies 2D suaves válidas (8x8 uint16 LoHi)
	raw := make([]byte, 64*1024)
	writeSurface := func(base int, scale uint16) {
		for r := 0; r < 8; r++ {
			for c := 0; c < 8; c++ {
				v := uint16(1000 + r*int(scale) + c*int(scale)/2)
				binary.LittleEndian.PutUint16(raw[base+(r*8+c)*2:], v)
			}
		}
	}
	writeSurface(0x1000, 120)
	writeSurface(0x2000, 80)
	writeSurface(0x3000, 150)

	img := &MemoryImage{Segmentos: []Segmento{{Inicio: 0, Bytes: raw}}}
	addr1, addr2, addr3, addrScalar := uint64(0x1000), uint64(0x2000), uint64(0x3000), uint64(0x4000)
	ecu := &Ecu{
		Nombre: "EDC16_TEST",
		Caracteristicas: []Characteristic{
			{Nombre: "Boost_Pressure_Target", Address: &addr1, Dims: []int{8, 8}, Format: FormatUWord, ByteOrder: "MSB_FIRST", Unit: "mbar"},
			{Nombre: "Boost_Pressure_Dup", Address: &addr1, Dims: []int{8, 8}, Format: FormatUWord, ByteOrder: "MSB_FIRST", Unit: "mbar"}, // duplicado misma dirección
			{Nombre: "Fuel_Injection_Qty", Address: &addr2, Dims: []int{8, 8}, Format: FormatUWord, ByteOrder: "MSB_FIRST", Unit: "mg/str"},
			{Nombre: "Torque_Limiter_Max", Address: &addr3, Dims: []int{8, 8}, Format: FormatUWord, ByteOrder: "MSB_FIRST", Unit: "Nm"},
			{Nombre: "Scalar_Single", Address: &addrScalar, Dims: []int{1, 1}, Format: FormatUWord, ByteOrder: "MSB_FIRST", Unit: "Nm"}, // escalar <4 celdas
		},
	}
	perfil := PerfilECU{Fabricante: "Bosch", Familia: "EDC16"}
	eng := NewBootstrappedNeuralEngine()

	learned := AprenderProyectoGuardadoConEcu(img, ecu, perfil, eng, 24)
	if learned != 3 {
		t.Fatalf("expected 3 unique classified maps learned from saved project, got %d", learned)
	}
	if len(eng.PendingFindings()) != 3 {
		t.Fatalf("expected 3 pending findings queued after project save, got %d", len(eng.PendingFindings()))
	}

	// Sin tocar hub_prefs.json (AutoShare activo de fábrica), debe enviar automáticamente al Hub
	var hits atomic.Int32
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/hub_endpoint.json":
			active := true
			_ = json.NewEncoder(w).Encode(HubEndpointManifest{HubURL: srv.URL, Active: &active})
		case "/v1/contribute":
			hits.Add(1)
			var wire HubContributionWire
			if err := json.NewDecoder(r.Body).Decode(&wire); err != nil {
				http.Error(w, "bad json", http.StatusBadRequest)
				return
			}
			if wire.Delta == nil || len(wire.Templates) == 0 {
				http.Error(w, "missing delta/templates", http.StatusBadRequest)
				return
			}
			w.WriteHeader(http.StatusAccepted)
			_ = json.NewEncoder(w).Encode(HubContributeResult{Accepted: 1, EffectiveQuorum: 1, NodeID: wire.NodeID})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	res, attempted, err := TryAutoContributeToHub(context.Background(), HubContributeConfig{
		ManifestURL:   srv.URL + "/hub_endpoint.json",
		PoWDifficulty: 4,
		HTTPClient:    srv.Client(),
		StorageDir:    dir,
	}, eng, time.Second)
	if err != nil || !attempted || res.Accepted != 1 || hits.Load() != 1 {
		t.Fatalf("expected factory AutoShare after project save to succeed, got res=%+v attempted=%v hits=%d err=%v", res, attempted, hits.Load(), err)
	}
	if len(eng.PendingFindings()) != 0 {
		t.Fatalf("expected findings queue cleared after auto-share, got %d", len(eng.PendingFindings()))
	}
}
