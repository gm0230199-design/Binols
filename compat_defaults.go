// Default Option 2 (GitHub Releases / R2) compatibility pack settings & Ed25519 key parsing.
// No secrets or private keys are ever stored here: only the public release URL and public keys.
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package binols

import (
	"context"
	"crypto/ed25519"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

const (
	// DefaultCompatRepoSlug identifica el repositorio oficial de distribución de BinECU.
	DefaultCompatRepoSlug = "gm0230199-design/BinECU"
	// DefaultCompatPackURL apunta al último paquete firmado publicado en GitHub Releases (Opción 2, 0 EUR/mes).
	DefaultCompatPackURL = "https://github.com/gm0230199-design/BinECU/releases/latest/download/latest.bpack"
	// DefaultHubEndpointManifestURL apunta al manifiesto oficial en BinECU que declara el endpoint HTTPS
	// activo de ingesta del Hub Mesh sin requerir que el usuario escriba URLs ni recompilar Binols.
	DefaultHubEndpointManifestURL = "https://raw.githubusercontent.com/gm0230199-design/BinECU/main/hub_endpoint.json"
	// DefaultTrustedPublicKeyHex es la clave pública Ed25519 oficial permanente embebida de fábrica
	// para verificar packs .bpack sin pedir ninguna configuración criptográfica manual al usuario.
	DefaultTrustedPublicKeyHex = "4491defc03933571d3d27548430b89403641709c774d43ba77ee589e0b84772e"
	// legacyTrustedPublicKeyHex conserva la clave pública histórica v1/v3 inicial (rotación TUF sin ruptura).
	legacyTrustedPublicKeyHex = "196d75bb276e5bc2edf57f8a35cad3ebfcc67253b9e139110b5b3aaa987f6b1c"

	hubEndpointCacheTTL = 15 * time.Minute
	maxHubManifestBytes = 8 * 1024
)

// ErrOfficialHubNotPublished indica que el repositorio oficial BinECU aún no ha publicado
// o tiene temporalmente pausado el endpoint HTTPS de recepción del Hub Mesh.
var ErrOfficialHubNotPublished = errors.New("hub: el endpoint oficial de recepción en BinECU aún no está publicado o está en mantenimiento")

// HubEndpointManifest es el JSON mínimo publicado en BinECU (hub_endpoint.json) para resolver el Hub sin escribir enlaces.
type HubEndpointManifest struct {
	HubURL    string `json:"hub_url"`
	UpdatedAt string `json:"updated_at,omitempty"`
	Active    *bool  `json:"active,omitempty"`
}

// EmbeddedDefaultPackV1 contiene el paquete oficial v1 firmado con Ed25519 (conservado para pruebas de migración).
//
//go:embed packs_src/default_v1.bpack
var EmbeddedDefaultPackV1 []byte

// EmbeddedDefaultPackV3 conserva el paquete oficial v3 firmado con Ed25519 (intacto para retrocompatibilidad).
//
//go:embed packs_src/default_v3.bpack
var EmbeddedDefaultPackV3 []byte

// EmbeddedDefaultPack contiene el paquete oficial vigente (v6 / Motor Neuronal v4-Pro) firmado con Ed25519 listo de fábrica:
// 440,488 parámetros (CNN 2D 8x8 + 80 rasgos crudo/físico separados + 3xSwiGLU(256) + FFA-LoRA, INT8 real, replay seed) y 96 plantillas canónicas.
//
//go:embed packs_src/default_v4.bpack
var EmbeddedDefaultPack []byte

// DefaultCompatUpdateConfig devuelve la configuración segura por defecto.
func DefaultCompatUpdateConfig() CompatUpdateConfig {
	return CompatUpdateConfig{
		Enabled: false,
		PackURL: DefaultCompatPackURL,
	}
}

// DefaultHubContributeConfig devuelve la configuración lista de fábrica hacia el Hub oficial BinECU
// (resuelve automáticamente el endpoint oficial sin exigir al usuario escribir ninguna URL).
func DefaultHubContributeConfig(storageDir string) HubContributeConfig {
	return HubContributeConfig{
		Enabled:       true,
		ManifestURL:   DefaultHubEndpointManifestURL,
		PoWDifficulty: DefaultHubPoWDifficulty,
		StorageDir:    storageDir,
	}
}

// ResolveOfficialHubURL resuelve automáticamente la URL HTTPS del Hub oficial BinECU sin pedir nada al usuario:
//  1) Variable de entorno BINOLS_HUB_URL (override opcional para pruebas/desarrollo).
//  2) CustomHubURL en hub_prefs.json (solo si un usuario avanzado la definió manualmente).
//  3) Caché local vigente (15 min) del manifiesto oficial.
//  4) Manifiesto remoto oficial hub_endpoint.json en gm0230199-design/BinECU (anti-SSRF HTTPS/loopback).
func ResolveOfficialHubURL(ctx context.Context, storageDir, manifestURL string, httpClient *http.Client) (string, error) {
	if envURL := strings.TrimRight(strings.TrimSpace(os.Getenv("BINOLS_HUB_URL")), "/"); envURL != "" {
		if err := validateCompatURL(envURL); err != nil {
			return "", fmt.Errorf("hub: BINOLS_HUB_URL inválida: %w", err)
		}
		return envURL, nil
	}

	prefs, _ := LoadHubMeshPrefs(storageDir)
	if custom := strings.TrimRight(strings.TrimSpace(prefs.CustomHubURL), "/"); custom != "" {
		if err := validateCompatURL(custom); err != nil {
			return "", fmt.Errorf("hub: custom_hub_url inválida: %w", err)
		}
		return custom, nil
	}

	mURL := strings.TrimSpace(manifestURL)
	useDefaultManifest := mURL == "" || mURL == DefaultHubEndpointManifestURL
	if mURL == "" {
		mURL = DefaultHubEndpointManifestURL
	}
	if err := validateCompatURL(mURL); err != nil {
		return "", err
	}

	nowUnix := time.Now().UTC().Unix()
	if useDefaultManifest && strings.TrimSpace(prefs.CachedHubURL) != "" &&
		nowUnix-prefs.CachedHubUnix >= 0 && nowUnix-prefs.CachedHubUnix < int64(hubEndpointCacheTTL.Seconds()) {
		cached := strings.TrimRight(strings.TrimSpace(prefs.CachedHubURL), "/")
		if validateCompatURL(cached) == nil {
			return cached, nil
		}
	}

	redirectGuard := func(req *http.Request, via []*http.Request) error {
		if len(via) >= 5 {
			return errors.New("hub: demasiados redirects al consultar manifiesto")
		}
		return validateCompatURL(req.URL.String())
	}
	var client *http.Client
	if httpClient == nil {
		client = &http.Client{Timeout: 10 * time.Second, CheckRedirect: redirectGuard}
	} else {
		cp := *httpClient
		if cp.Timeout <= 0 {
			cp.Timeout = 10 * time.Second
		}
		orig := cp.CheckRedirect
		cp.CheckRedirect = func(req *http.Request, via []*http.Request) error {
			if err := redirectGuard(req, via); err != nil {
				return err
			}
			if orig != nil {
				return orig(req, via)
			}
			return nil
		}
		client = &cp
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, mURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "Binols-NeuralMesh/7.2")

	resp, err := client.Do(req)
	if err != nil {
		if useDefaultManifest && strings.TrimSpace(prefs.CachedHubURL) != "" {
			cached := strings.TrimRight(strings.TrimSpace(prefs.CachedHubURL), "/")
			if validateCompatURL(cached) == nil {
				return cached, nil
			}
		}
		return "", fmt.Errorf("hub: no se pudo consultar el manifiesto oficial BinECU: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return "", ErrOfficialHubNotPublished
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("hub: manifiesto oficial respondió HTTP %d", resp.StatusCode)
	}

	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxHubManifestBytes+1))
	if err != nil {
		return "", err
	}
	if len(raw) > maxHubManifestBytes {
		return "", errors.New("hub: manifiesto oficial excede 8 KiB")
	}

	var manifest HubEndpointManifest
	if err := json.Unmarshal(raw, &manifest); err != nil {
		return "", fmt.Errorf("hub: manifiesto oficial inválido: %w", err)
	}
	if manifest.Active != nil && !*manifest.Active {
		return "", ErrOfficialHubNotPublished
	}
	resolved := strings.TrimRight(strings.TrimSpace(manifest.HubURL), "/")
	if resolved == "" {
		return "", ErrOfficialHubNotPublished
	}
	if err := validateCompatURL(resolved); err != nil {
		return "", fmt.Errorf("hub: URL del manifiesto oficial bloqueada: %w", err)
	}

	if useDefaultManifest {
		prefs.CachedHubURL = resolved
		prefs.CachedHubUnix = nowUnix
		_ = SaveHubMeshPrefs(storageDir, prefs)
	}
	return resolved, nil
}

// DefaultTrustedPublicKeys devuelve la clave pública oficial embebida, la clave histórica de rotación
// y cualquier clave extra de rotación.
func DefaultTrustedPublicKeys(extraHex ...string) ([]ed25519.PublicKey, error) {
	list := make([]string, 0, 2+len(extraHex))
	list = append(list, DefaultTrustedPublicKeyHex, legacyTrustedPublicKeyHex)
	for _, k := range extraHex {
		k = strings.TrimSpace(k)
		if k != "" && !strings.EqualFold(k, DefaultTrustedPublicKeyHex) && !strings.EqualFold(k, legacyTrustedPublicKeyHex) {
			list = append(list, k)
		}
	}
	return ParseTrustedPublicKeysHex(list)
}

// InitDefaultCompatStoreAndPack inicializa el almacén de packs con la clave oficial embebida,
// instala o actualiza transparentemente al pack base firmado embebido si es más reciente que el local,
// y lo activa en caliente conservando el adaptador LoRA personal del usuario.
func InitDefaultCompatStoreAndPack(dir string, eng *NeuralEngine) (*CompatStore, *LoadedCompatPack, error) {
	keys, err := DefaultTrustedPublicKeys()
	if err != nil {
		return nil, nil, err
	}
	store, err := NewCompatStore(dir, keys)
	if err != nil {
		return nil, nil, err
	}
	// Cargar primero el pack activo persistido en disco (p. ej. OTA v3+ o instalación previa)
	// para no reinstalar en cada arranque ni pisar previous.bpack.
	pack, _, _ := store.LoadActive()

	defaultPackBytes := EmbeddedDefaultPack
	if len(defaultPackBytes) == 0 {
		defaultPackBytes = EmbeddedDefaultPackV1
	}
	if len(defaultPackBytes) > 0 {
		needInstall := pack == nil
		if !needInstall {
			// Verificar si el pack embebido en el ejecutable es más reciente que el guardado en disco
			if emb, errV := VerifyAndParseCompatPack(defaultPackBytes, CompatVerifyOptions{
				TrustedKeys: keys,
				MinVersion:  1,
				Now:         store.nowFn(),
			}); errV == nil && emb != nil && emb.Manifest.PackVersion > pack.Manifest.PackVersion {
				needInstall = true
			}
		}
		if needInstall {
			if installed, errInst := store.InstallPackBytes(defaultPackBytes); errInst == nil {
				pack = installed
			}
		}
	}
	if pack != nil {
		ApplyCompatPackHot(pack, eng)
	}
	return store, pack, nil
}

// ParseTrustedPublicKeysHex decodifica una lista de claves públicas Ed25519 en hexadecimal
// (soporta rotación de claves: clave activa + clave de respaldo simultáneas).
func ParseTrustedPublicKeysHex(hexKeys []string) ([]ed25519.PublicKey, error) {
	out := make([]ed25519.PublicKey, 0, len(hexKeys))
	for _, raw := range hexKeys {
		h := strings.TrimSpace(raw)
		if h == "" {
			continue
		}
		b, err := hex.DecodeString(h)
		if err != nil || len(b) != ed25519.PublicKeySize {
			return nil, fmt.Errorf("compat: clave pública Ed25519 inválida (%q)", h)
		}
		out = append(out, ed25519.PublicKey(b))
	}
	return out, nil
}
