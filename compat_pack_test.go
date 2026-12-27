package binols

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"binols/neural"
)

func buildTestPack(t *testing.T, priv ed25519.PrivateKey, ver uint64, now, exp time.Time, family string) []byte {
	t.Helper()
	m := neural.NewModel(72201)
	m.ModelVersion = ver
	zipBytes, _, err := BuildSignedCompatPack(CompatPackInput{
		PackVersion: ver,
		IssuedAt:    now,
		ExpiresAt:   exp,
		KeyID:       "key-2026-main",
		Notes:       "test pack",
		Model:       m,
		QuantMode:   neural.QuantInt8,
		ECUProfiles: []ECUProfileRule{
			{
				ID:          "ecu-kefico-" + family,
				AllPatterns: []string{"KEFICO", family},
				Fabricante:  "Hyundai/Kefico",
				Familia:     family,
				Combustible: "GAS",
				BigEndian:   false,
				Confianza:   94,
			},
		},
		ChecksumRules: []PluginChecksumArchivo{
			{
				Nombre: "Kefico-CRC32",
				Reglas: []PluginChecksumRegla{
					{Nombre: "MainFlash", Inicio: 0, Fin: 64, OffsetCS: 64, Algoritmo: "crc32_le"},
				},
			},
		},
		MapTemplates: []MapTemplateRule{
			{ID: "tpl-boost", ECUFamily: family, MapClass: 3, Nombre: "Boost Target", Rows: 16, Cols: 16, Format: "UWORD", Unit: "mbar"},
		},
	}, priv)
	if err != nil {
		t.Fatalf("BuildSignedCompatPack v%d failed: %v", ver, err)
	}
	return zipBytes
}

func TestCompatPackSignVerifyKeyRotationAndSecurityGuards(t *testing.T) {
	pub1, priv1, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	pub2, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}

	now := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)
	packBytes := buildTestPack(t, priv1, 3, now, now.Add(30*24*time.Hour), "CPEGD2")

	// 1. Verificación válida con rotación de claves ([pub2 respaldo, pub1 activa])
	loaded, err := VerifyAndParseCompatPack(packBytes, CompatVerifyOptions{
		TrustedKeys: []ed25519.PublicKey{pub2, pub1},
		MinVersion:  3,
		Now:         now.Add(24 * time.Hour),
	})
	if err != nil {
		t.Fatalf("VerifyAndParseCompatPack failed: %v", err)
	}
	if loaded.Model == nil || len(loaded.ECUProfiles) != 1 || len(loaded.ChecksumRules) != 1 || len(loaded.MapTemplates) != 1 {
		t.Fatalf("unexpected loaded pack contents: %+v", loaded.Manifest)
	}

	// 2. Clave pública incorrecta -> rechazo
	if _, err := VerifyAndParseCompatPack(packBytes, CompatVerifyOptions{
		TrustedKeys: []ed25519.PublicKey{pub2},
		Now:         now,
	}); err == nil {
		t.Fatalf("expected Ed25519 rejection with untrusted key")
	}

	// 3. Anti-rollback -> MinVersion > PackVersion rechazado
	if _, err := VerifyAndParseCompatPack(packBytes, CompatVerifyOptions{
		TrustedKeys: []ed25519.PublicKey{pub1},
		MinVersion:  4,
		Now:         now,
	}); err == nil {
		t.Fatalf("expected anti-rollback error")
	}

	// 4. Anti-freeze (expiración) -> rechazado tras ExpiresAt
	if _, err := VerifyAndParseCompatPack(packBytes, CompatVerifyOptions{
		TrustedKeys: []ed25519.PublicKey{pub1},
		Now:         now.Add(31 * 24 * time.Hour),
	}); err == nil {
		t.Fatalf("expected expiration rejection")
	}

	// 5. Rechazar archivo ejecutable/no permitido inyectado en el ZIP (.dll)
	var evilBuf bytes.Buffer
	zw := zip.NewWriter(&evilBuf)
	zr, _ := zip.NewReader(bytes.NewReader(packBytes), int64(len(packBytes)))
	for _, f := range zr.File {
		rc, _ := f.Open()
		w, _ := zw.Create(f.Name)
		_, _ = io.Copy(w, rc)
		_ = rc.Close()
	}
	ew, _ := zw.Create("payload.dll")
	_, _ = ew.Write([]byte("MZ_FAKE_DLL"))
	_ = zw.Close()

	if _, err := VerifyAndParseCompatPack(evilBuf.Bytes(), CompatVerifyOptions{
		TrustedKeys: []ed25519.PublicKey{pub1},
		Now:         now,
	}); err == nil {
		t.Fatalf("expected rejection of disallowed .dll entry in .bpack")
	}
}

func TestCompatStoreAtomicInstallHotReloadAndAutoRollback(t *testing.T) {
	defer func() {
		SetDynamicECUProfileRules(nil)
		SetDynamicChecksumRules(nil)
		SetDynamicMapTemplates(nil)
	}()

	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)
	dir := t.TempDir()

	store, err := NewCompatStore(dir, []ed25519.PublicKey{pub})
	if err != nil {
		t.Fatal(err)
	}
	store.SetClock(func() time.Time { return now })

	// Instalar v1 y aplicar en caliente
	packV1 := buildTestPack(t, priv, 1, now, now.Add(30*24*time.Hour), "CPEGD2")
	loadedV1, err := store.InstallPackBytes(packV1)
	if err != nil {
		t.Fatalf("Install v1 failed: %v", err)
	}

	eng := NewBootstrappedNeuralEngine()
	ApplyCompatPackHot(loadedV1, eng)

	// Confirmar que DetectarPerfilECU reconoce en caliente la nueva ECU del pack
	dump := make([]byte, 128)
	copy(dump[8:], []byte("KEFICO_CPEGD2_SW1234"))
	crc := crc32.ChecksumIEEE(dump[:64])
	binary.LittleEndian.PutUint32(dump[64:68], crc)

	perfil := DetectarPerfilECU(dump)
	if perfil.Fabricante != "Hyundai/Kefico" || perfil.Familia != "CPEGD2" {
		t.Fatalf("expected hot-loaded ECU profile Hyundai/Kefico CPEGD2, got %+v", perfil)
	}

	// Confirmar evaluación de reglas de checksum declarativas del pack
	img := &MemoryImage{Segmentos: []Segmento{{Inicio: 0, Bytes: dump}}}
	csRes := EvaluarReglasChecksumPack(DynamicChecksumRules(), img)
	if len(csRes) != 1 || !csRes[0].OK {
		t.Fatalf("expected declarative checksum rule OK, got %+v", csRes)
	}

	// Instalar v2 (v1 pasa automáticamente a previous.bpack)
	packV2 := buildTestPack(t, priv, 2, now, now.Add(30*24*time.Hour), "CPEGD3")
	if _, err := store.InstallPackBytes(packV2); err != nil {
		t.Fatalf("Install v2 failed: %v", err)
	}
	if store.State().ActiveVersion != 2 || store.State().PreviousVersion != 1 {
		t.Fatalf("unexpected store state after v2: %+v", store.State())
	}

	// ValidateHook rechaza v3 sin dañar v2
	store.SetValidateHook(func(p *LoadedCompatPack) error {
		if p.Manifest.PackVersion == 3 {
			return errors.New("golden accuracy regression")
		}
		return nil
	})
	packV3 := buildTestPack(t, priv, 3, now, now.Add(30*24*time.Hour), "CPEGD4")
	if _, err := store.InstallPackBytes(packV3); err == nil {
		t.Fatalf("expected ValidateHook to reject v3")
	}
	if store.State().ActiveVersion != 2 {
		t.Fatalf("active version should stay at 2 after rejected v3, got %d", store.State().ActiveVersion)
	}

	// Corromper active.bpack en disco y confirmar rollback automático a previous.bpack (v1)
	store.SetValidateHook(nil)
	if err := os.WriteFile(filepath.Join(dir, activePackFileName), []byte("CORRUPTED_PACK"), 0o600); err != nil {
		t.Fatal(err)
	}
	restored, rolledBack, err := store.LoadActive()
	if err != nil {
		t.Fatalf("expected automatic rollback to previous.bpack, got error: %v", err)
	}
	if !rolledBack || restored == nil || restored.Manifest.PackVersion != 1 {
		t.Fatalf("expected rolledBack=true version=1, got rolledBack=%v pack=%+v", rolledBack, restored)
	}
}

func TestCompatStoreHTTPUpdaterOptInSSRFAndETag304(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)
	store, err := NewCompatStore(t.TempDir(), []ed25519.PublicKey{pub})
	if err != nil {
		t.Fatal(err)
	}
	store.SetClock(func() time.Time { return now })

	// 1. Desactivado por defecto -> 0 tráfico de red
	if _, err := store.CheckAndUpdate(context.Background(), CompatUpdateConfig{
		Enabled: false,
		PackURL: "https://example.invalid/pack.bpack",
	}); err == nil {
		t.Fatalf("expected error when updater is disabled")
	}

	// 2. Anti-SSRF / TLS: rechazar http:// remoto no loopback y esquemas file://
	for _, bad := range []string{"http://example.com/pack.bpack", "file:///C:/Windows/win.ini", "ftp://host/pack"} {
		if _, err := store.CheckAndUpdate(context.Background(), CompatUpdateConfig{
			Enabled: true,
			PackURL: bad,
		}); err == nil {
			t.Fatalf("expected URL guard to reject %q", bad)
		}
	}

	// 3. Servidor local loopback con ETag + 304 Not Modified + upgrade v1 -> v2
	currentPack := buildTestPack(t, priv, 1, now, now.Add(30*24*time.Hour), "CPEGD2")
	currentETag := `"bpack-v1"`
	hits := 0

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		if r.Header.Get("If-None-Match") == currentETag {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("ETag", currentETag)
		w.Header().Set("Content-Type", "application/octet-stream")
		_, _ = w.Write(currentPack)
	}))
	defer srv.Close()

	// Primera consulta -> descarga e instala v1
	res1, err := store.CheckAndUpdate(context.Background(), CompatUpdateConfig{
		Enabled: true,
		PackURL: srv.URL + "/latest.bpack",
	})
	if err != nil || !res1.Updated || res1.Version != 1 {
		t.Fatalf("first update failed: res=%+v err=%v", res1, err)
	}

	// Segunda consulta -> 304 Not Modified (0 bytes transferidos)
	res2, err := store.CheckAndUpdate(context.Background(), CompatUpdateConfig{
		Enabled: true,
		PackURL: srv.URL + "/latest.bpack",
	})
	if err != nil || res2.Updated || !res2.NotModified || res2.Version != 1 {
		t.Fatalf("expected 304 NotModified, got res=%+v err=%v", res2, err)
	}

	// Publicar v2 -> tercera consulta actualiza a v2
	currentPack = buildTestPack(t, priv, 2, now, now.Add(30*24*time.Hour), "CPEGD3")
	currentETag = `"bpack-v2"`
	res3, err := store.CheckAndUpdate(context.Background(), CompatUpdateConfig{
		Enabled: true,
		PackURL: srv.URL + "/latest.bpack",
	})
	if err != nil || !res3.Updated || res3.Version != 2 || hits != 3 {
		t.Fatalf("upgrade to v2 failed: res=%+v hits=%d err=%v", res3, hits, err)
	}
}

func TestCompatStoreGitHubReleaseRedirect302AndDowngradeBlock(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 15, 18, 0, 0, 0, time.UTC)
	packV1 := buildTestPack(t, priv, 1, now, now.Add(30*24*time.Hour), "MD1CS")
	etag := `"gh-release-v1"`

	// Servidor simulando GitHub Releases: /releases/latest/download/latest.bpack -> 302 -> /cdn/latest.bpack
	mux := http.NewServeMux()
	mux.HandleFunc("/releases/latest/download/latest.bpack", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/cdn/latest.bpack", http.StatusFound)
	})
	mux.HandleFunc("/cdn/latest.bpack", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("If-None-Match") == etag {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("ETag", etag)
		_, _ = w.Write(packV1)
	})
	mux.HandleFunc("/downgrade", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://evil-remote.example.com/latest.bpack", http.StatusFound)
	})

	srv := httptest.NewServer(mux)
	defer srv.Close()

	store, err := NewCompatStore(t.TempDir(), []ed25519.PublicKey{pub})
	if err != nil {
		t.Fatal(err)
	}
	store.SetClock(func() time.Time { return now })

	// 1. Seguir redirect 302 e instalar v1
	res1, err := store.CheckAndUpdate(context.Background(), CompatUpdateConfig{
		Enabled: true,
		PackURL: srv.URL + "/releases/latest/download/latest.bpack",
	})
	if err != nil || !res1.Updated || res1.Version != 1 {
		t.Fatalf("redirect 302 install failed: res=%+v err=%v", res1, err)
	}

	// 2. Segunda consulta por el mismo redirect -> 304 Not Modified preservando ETag
	res2, err := store.CheckAndUpdate(context.Background(), CompatUpdateConfig{
		Enabled: true,
		PackURL: srv.URL + "/releases/latest/download/latest.bpack",
	})
	if err != nil || !res2.NotModified {
		t.Fatalf("expected 304 across 302 redirect, got res=%+v err=%v", res2, err)
	}

	// 3. Redirect hacia HTTP remoto no-TLS debe bloquearse
	if _, err := store.CheckAndUpdate(context.Background(), CompatUpdateConfig{
		Enabled: true,
		PackURL: srv.URL + "/downgrade",
	}); err == nil {
		t.Fatalf("expected CheckRedirect to block remote cleartext HTTP downgrade")
	}

	// 4. DefaultCompatUpdateConfig apunta a gm0230199-design/BinECU y está desactivado por defecto
	def := DefaultCompatUpdateConfig()
	if def.Enabled || def.PackURL != DefaultCompatPackURL {
		t.Fatalf("unexpected default compat config: %+v", def)
	}
}
