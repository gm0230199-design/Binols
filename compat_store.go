// Atomic Compatibility Pack Store, Auto-Rollback & Opt-In HTTP Updater (ETag 304):
//   - Offline by default: zero network requests unless UpdateConfig.Enabled == true
//   - Anti-SSRF URL guard: allows only https:// or loopback http://127.0.0.1 / localhost
//   - Atomic .tmp -> active.bpack replacement keeping previous.bpack for instant rollback
//   - Automatic fallback to previous.bpack if active.bpack fails verification or self-check
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package binols

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"binols/neural"
)

const (
	activePackFileName   = "active.bpack"
	previousPackFileName = "previous.bpack"
	storeStateFileName   = "state.json"

	// DailyAutoUpdateInterval controla la comprobación automática diaria (24 h) de paquetes OTA firmados.
	DailyAutoUpdateInterval = 24 * time.Hour
)

// CompatStoreState persiste el estado mínimo anti-rollback y caché ETag en disco.
type CompatStoreState struct {
	ActiveVersion   uint64 `json:"active_version"`
	PreviousVersion uint64 `json:"previous_version"`
	ETag            string `json:"etag,omitempty"`
	LastCheckedUnix int64  `json:"last_checked_unix,omitempty"`
	LastError       string `json:"last_error,omitempty"`
}

// CompatUpdateConfig controla el actualizador HTTP estrictamente opt-in.
type CompatUpdateConfig struct {
	Enabled    bool          // DEBE ser true explícitamente; por defecto 0 tráfico de red
	PackURL    string        // URL del paquete .bpack (https:// o loopback 127.0.0.1/localhost)
	Timeout    time.Duration // default 20s
	HTTPClient *http.Client  // opcional para tests o proxy configurado por el usuario
}

// CompatUpdateResult describe el resultado de una comprobación/actualización OTA.
type CompatUpdateResult struct {
	Updated     bool
	NotModified bool // true si servidor respondió 304 Not Modified (0 bytes transferidos)
	Version     uint64
	ETag        string
	Pack        *LoadedCompatPack
}

// CompatStore gestiona el ciclo de vida en disco y en memoria de los paquetes .bpack.
type CompatStore struct {
	mu           sync.RWMutex
	dir          string
	trustedKeys  []ed25519.PublicKey
	nowFn        func() time.Time
	validateHook func(*LoadedCompatPack) error

	state  CompatStoreState
	active *LoadedCompatPack
}

// NewCompatStore inicializa un almacén de packs en dir (si dir == "", usa %APPDATA%\Binols\packs).
func NewCompatStore(dir string, trustedKeys []ed25519.PublicKey) (*CompatStore, error) {
	if len(trustedKeys) == 0 {
		return nil, errors.New("compat: se requiere al menos una clave pública Ed25519 de confianza")
	}
	if strings.TrimSpace(dir) == "" {
		cfgDir, err := os.UserConfigDir()
		if err != nil {
			return nil, fmt.Errorf("compat: no se pudo resolver directorio de usuario: %w", err)
		}
		dir = filepath.Join(cfgDir, "Binols", "packs")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("compat: no se pudo crear %s: %w", dir, err)
	}
	keysCopy := make([]ed25519.PublicKey, len(trustedKeys))
	for i, k := range trustedKeys {
		kc := make(ed25519.PublicKey, len(k))
		copy(kc, k)
		keysCopy[i] = kc
	}
	s := &CompatStore{
		dir:         dir,
		trustedKeys: keysCopy,
		nowFn:       func() time.Time { return time.Now().UTC() },
	}
	_ = s.loadStateLocked()
	return s, nil
}

// SetValidateHook registra un auto-chequeo (p. ej. golden sanity check) que debe pasar
// antes de activar un paquete nuevo. Si falla, el paquete se rechaza sin tocar el activo.
func (s *CompatStore) SetValidateHook(fn func(*LoadedCompatPack) error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.validateHook = fn
}

// SetClock inyecta un reloj determinista (útil para pruebas de expiración).
func (s *CompatStore) SetClock(fn func() time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if fn == nil {
		s.nowFn = func() time.Time { return time.Now().UTC() }
	} else {
		s.nowFn = fn
	}
}

// State devuelve una copia del estado persistido del almacén.
func (s *CompatStore) State() CompatStoreState {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.state
}

// ActivePack devuelve el paquete actualmente cargado en memoria (nil si se usa catálogo base).
func (s *CompatStore) ActivePack() *LoadedCompatPack {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.active
}

// InstallPackBytes verifica criptográficamente un .bpack, ejecuta ValidateHook,
// respalda el paquete anterior e instala atómicamente el nuevo.
func (s *CompatStore) InstallPackBytes(zipBytes []byte) (*LoadedCompatPack, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.installPackBytesLocked(zipBytes, "")
}

func (s *CompatStore) installPackBytesLocked(zipBytes []byte, etag string) (*LoadedCompatPack, error) {
	minVer := s.state.ActiveVersion
	if minVer == 0 {
		minVer = 1
	}
	pack, err := VerifyAndParseCompatPack(zipBytes, CompatVerifyOptions{
		TrustedKeys: s.trustedKeys,
		MinVersion:  minVer,
		Now:         s.nowFn(),
	})
	if err != nil {
		s.state.LastError = err.Error()
		_ = s.saveStateLocked()
		return nil, err
	}
	if s.validateHook != nil {
		if err := s.validateHook(pack); err != nil {
			s.state.LastError = fmt.Sprintf("self-check falló: %v", err)
			_ = s.saveStateLocked()
			return nil, fmt.Errorf("compat: self-check rechazó el pack v%d: %w", pack.Manifest.PackVersion, err)
		}
	}

	activePath := filepath.Join(s.dir, activePackFileName)
	prevPath := filepath.Join(s.dir, previousPackFileName)
	tmpPath := activePath + ".tmp"

	if err := os.WriteFile(tmpPath, zipBytes, 0o600); err != nil {
		return nil, fmt.Errorf("compat: error escribiendo temporal: %w", err)
	}
	// Respaldar el pack activo anterior antes de sustituirlo
	if curBytes, err := os.ReadFile(activePath); err == nil && len(curBytes) > 0 {
		prevTmp := prevPath + ".tmp"
		if wErr := os.WriteFile(prevTmp, curBytes, 0o600); wErr == nil {
			_ = replaceFileAtomic(prevTmp, prevPath)
			s.state.PreviousVersion = s.state.ActiveVersion
		}
	}
	if err := replaceFileAtomic(tmpPath, activePath); err != nil {
		_ = os.Remove(tmpPath)
		return nil, fmt.Errorf("compat: error en reemplazo atómico: %w", err)
	}

	s.active = pack
	s.state.ActiveVersion = pack.Manifest.PackVersion
	if etag != "" {
		s.state.ETag = etag
	}
	s.state.LastError = ""
	_ = s.saveStateLocked()
	return pack, nil
}

// LoadActive carga active.bpack al iniciar Binols. Si está corrupto o falla ValidateHook,
// ejecuta rollback automático a previous.bpack (si existe y es válido).
func (s *CompatStore) LoadActive() (*LoadedCompatPack, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	activePath := filepath.Join(s.dir, activePackFileName)
	data, err := os.ReadFile(activePath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, false, nil
		}
		return nil, false, err
	}

	pack, vErr := VerifyAndParseCompatPack(data, CompatVerifyOptions{
		TrustedKeys: s.trustedKeys,
		MinVersion:  1,
		Now:         s.nowFn(),
	})
	if vErr == nil && s.validateHook != nil {
		vErr = s.validateHook(pack)
	}
	if vErr == nil {
		s.active = pack
		s.state.ActiveVersion = pack.Manifest.PackVersion
		s.state.LastError = ""
		_ = s.saveStateLocked()
		return pack, false, nil
	}

	// Intento de rollback automático a previous.bpack
	rbPack, rbErr := s.rollbackLocked()
	if rbErr == nil && rbPack != nil {
		s.state.LastError = fmt.Sprintf("active.bpack inválido (%v); restaurado previous v%d", vErr, rbPack.Manifest.PackVersion)
		_ = s.saveStateLocked()
		return rbPack, true, nil
	}
	s.state.LastError = vErr.Error()
	_ = s.saveStateLocked()
	return nil, false, vErr
}

// Rollback restaura manualmente el paquete previous.bpack como activo.
func (s *CompatStore) Rollback() (*LoadedCompatPack, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.rollbackLocked()
}

func (s *CompatStore) rollbackLocked() (*LoadedCompatPack, error) {
	prevPath := filepath.Join(s.dir, previousPackFileName)
	prevBytes, err := os.ReadFile(prevPath)
	if err != nil {
		return nil, fmt.Errorf("compat: no hay pack anterior disponible para rollback: %w", err)
	}
	pack, err := VerifyAndParseCompatPack(prevBytes, CompatVerifyOptions{
		TrustedKeys: s.trustedKeys,
		MinVersion:  1,
		Now:         s.nowFn(),
	})
	if err != nil {
		return nil, fmt.Errorf("compat: previous.bpack tampoco es válido: %w", err)
	}
	if s.validateHook != nil {
		if err := s.validateHook(pack); err != nil {
			return nil, fmt.Errorf("compat: previous.bpack falló self-check: %w", err)
		}
	}
	activePath := filepath.Join(s.dir, activePackFileName)
	tmpPath := activePath + ".rb.tmp"
	if err := os.WriteFile(tmpPath, prevBytes, 0o600); err != nil {
		return nil, err
	}
	if err := replaceFileAtomic(tmpPath, activePath); err != nil {
		_ = os.Remove(tmpPath)
		return nil, err
	}
	s.active = pack
	s.state.ActiveVersion = pack.Manifest.PackVersion
	s.state.ETag = "" // forzar revalidación en la siguiente comprobación
	_ = s.saveStateLocked()
	return pack, nil
}

// CheckAndUpdate consulta la URL configurada (solo si cfg.Enabled == true) usando ETag
// para ahorrar ancho de banda (`304 Not Modified`), verifica Ed25519 e instala atómicamente.
func (s *CompatStore) CheckAndUpdate(ctx context.Context, cfg CompatUpdateConfig) (CompatUpdateResult, error) {
	if !cfg.Enabled {
		return CompatUpdateResult{}, errors.New("compat: actualización de red desactivada (opt-in requerido)")
	}
	if err := validateCompatURL(cfg.PackURL); err != nil {
		return CompatUpdateResult{}, err
	}
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = 20 * time.Second
	}
	s.mu.RLock()
	curETag := s.state.ETag
	curVer := s.state.ActiveVersion
	s.mu.RUnlock()

	redirectGuard := func(req *http.Request, via []*http.Request) error {
		if len(via) >= 5 {
			return errors.New("compat: demasiados redirects HTTP")
		}
		if err := validateCompatURL(req.URL.String()); err != nil {
			return fmt.Errorf("compat: redirect bloqueado: %w", err)
		}
		if curETag != "" && req.Header.Get("If-None-Match") == "" {
			req.Header.Set("If-None-Match", curETag)
		}
		return nil
	}
	var client *http.Client
	if cfg.HTTPClient == nil {
		client = &http.Client{
			Timeout:       timeout,
			CheckRedirect: redirectGuard,
		}
	} else {
		cp := *cfg.HTTPClient
		if cp.Timeout <= 0 {
			cp.Timeout = timeout
		}
		origCheck := cp.CheckRedirect
		cp.CheckRedirect = func(req *http.Request, via []*http.Request) error {
			if err := redirectGuard(req, via); err != nil {
				return err
			}
			if origCheck != nil {
				return origCheck(req, via)
			}
			return nil
		}
		client = &cp
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, cfg.PackURL, nil)
	if err != nil {
		return CompatUpdateResult{}, err
	}
	req.Header.Set("User-Agent", "Binols-CompatUpdater/7.2")
	if curETag != "" {
		req.Header.Set("If-None-Match", curETag)
	}

	resp, err := client.Do(req)
	if err != nil {
		return CompatUpdateResult{}, fmt.Errorf("compat: error de red: %w", err)
	}
	defer resp.Body.Close()

	s.mu.Lock()
	s.state.LastCheckedUnix = s.nowFn().Unix()
	s.mu.Unlock()

	if resp.StatusCode == http.StatusNotModified {
		s.mu.Lock()
		_ = s.saveStateLocked()
		s.mu.Unlock()
		return CompatUpdateResult{
			Updated:     false,
			NotModified: true,
			Version:     curVer,
			ETag:        curETag,
			Pack:        s.ActivePack(),
		}, nil
	}
	if resp.StatusCode != http.StatusOK {
		return CompatUpdateResult{}, fmt.Errorf("compat: servidor respondió HTTP %d", resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxCompatPackBytes+1))
	if err != nil {
		return CompatUpdateResult{}, err
	}
	if len(body) > maxCompatPackBytes {
		return CompatUpdateResult{}, errors.New("compat: descarga excede límite seguro (16 MiB)")
	}

	newETag := strings.TrimSpace(resp.Header.Get("ETag"))
	// Si la versión descargada ya coincide con la activa (p. ej. primera comprobación sin ETag previo),
	// guardar el ETag y la marca temporal sin sobrescribir previous.bpack.
	if curVer > 0 && s.ActivePack() != nil {
		if peek, pErr := VerifyAndParseCompatPack(body, CompatVerifyOptions{
			TrustedKeys: s.trustedKeys,
			MinVersion:  curVer,
			Now:         s.nowFn(),
		}); pErr == nil && peek != nil && peek.Manifest.PackVersion == curVer {
			s.mu.Lock()
			if newETag != "" {
				s.state.ETag = newETag
			}
			s.state.LastError = ""
			_ = s.saveStateLocked()
			s.mu.Unlock()
			return CompatUpdateResult{
				Updated:     false,
				NotModified: true,
				Version:     curVer,
				ETag:        newETag,
				Pack:        s.ActivePack(),
			}, nil
		}
	}
	s.mu.Lock()
	pack, err := s.installPackBytesLocked(body, newETag)
	s.mu.Unlock()
	if err != nil {
		return CompatUpdateResult{}, err
	}
	return CompatUpdateResult{
		Updated: true,
		Version: pack.Manifest.PackVersion,
		ETag:    newETag,
		Pack:    pack,
	}, nil
}

// TryAutoUpdate comprueba automáticamente actualizaciones OTA firmadas respetando un intervalo
// mínimo entre comprobaciones (por defecto DailyAutoUpdateInterval = 24 h).
// Devuelve (result, attempted, err); si aún no transcurrió el intervalo devuelve attempted=false sin red.
func (s *CompatStore) TryAutoUpdate(ctx context.Context, cfg CompatUpdateConfig, interval time.Duration) (CompatUpdateResult, bool, error) {
	if s == nil || !cfg.Enabled {
		return CompatUpdateResult{}, false, nil
	}
	if interval <= 0 {
		interval = DailyAutoUpdateInterval
	}
	s.mu.RLock()
	last := s.state.LastCheckedUnix
	now := s.nowFn().Unix()
	s.mu.RUnlock()
	if last > 0 && now-last >= 0 && now-last < int64(interval.Seconds()) {
		return CompatUpdateResult{
			Updated:     false,
			NotModified: true,
			Version:     s.State().ActiveVersion,
			Pack:        s.ActivePack(),
		}, false, nil
	}
	res, err := s.CheckAndUpdate(ctx, cfg)
	return res, true, err
}

// ApplyCompatPackHot aplica en caliente un paquete verificado sobre los subsistemas
// vivos de Binols (reglas dinámicas de ECU, plantillas y motor neuronal) sin reiniciar.
func ApplyCompatPackHot(pack *LoadedCompatPack, eng *NeuralEngine) {
	if pack == nil {
		return
	}
	SetDynamicECUProfileRules(pack.ECUProfiles)
	SetDynamicChecksumRules(pack.ChecksumRules)
	SetDynamicMapTemplates(pack.MapTemplates)
	if eng != nil && pack.Model != nil {
		eng.mu.Lock()
		// Conservar el adaptador LoRA personal únicamente si tiene aprendizaje local aún NO
		// compartido al Hub (o si es la misma versión base) y coincide en esquema y rango,
		// evitando doble conteo cuando llega un pack OTA nuevo que ya absorbió el envío previo.
		var prevDelta *neural.LoRADelta
		if eng.Model != nil && eng.Model.LocalSamplesCount() > 0 {
			sameBase := pack.Manifest.PackVersion <= eng.Model.ModelVersion
			if sameBase || eng.Model.HasUnsharedLoRA() {
				prevDelta = eng.Model.ExportLoRADelta(64.0)
			}
		}
		eng.Model = pack.Model
		if prevDelta != nil &&
			prevDelta.SchemaVersion == eng.Model.SchemaVersion() &&
			prevDelta.Rank == eng.Model.LoRARank {
			_ = eng.Model.ApplyLoRADelta(prevDelta)
		}
		eng.mu.Unlock()
	}
}

// validateCompatURL bloquea esquemas peligrosos, IPs link-local/cloud-metadata (CWE-918 SSRF)
// o HTTP en texto claro hacia Internet.
// Permite https:// hacia destinos válidos, y http:// únicamente hacia loopback local (127.0.0.1 / localhost / ::1).
func validateCompatURL(rawURL string) error {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || u.Host == "" {
		return errors.New("compat: URL de actualización inválida")
	}
	scheme := strings.ToLower(u.Scheme)
	host := strings.ToLower(strings.TrimSpace(u.Hostname()))
	if host == "" {
		return errors.New("compat: host de URL vacío")
	}
	if ip := net.ParseIP(host); ip != nil {
		if ip.IsUnspecified() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsMulticast() {
			return fmt.Errorf("compat: dirección IP bloqueada por política anti-SSRF (%s)", host)
		}
	}
	if scheme == "https" {
		return nil
	}
	if scheme == "http" {
		if host == "127.0.0.1" || host == "localhost" || host == "::1" {
			return nil
		}
		return errors.New("compat: HTTP sin TLS solo permitido en loopback local (use https://)")
	}
	return fmt.Errorf("compat: esquema URL no permitido (%q)", u.Scheme)
}

func (s *CompatStore) loadStateLocked() error {
	b, err := os.ReadFile(filepath.Join(s.dir, storeStateFileName))
	if err != nil {
		return err
	}
	return json.Unmarshal(b, &s.state)
}

func (s *CompatStore) saveStateLocked() error {
	b, err := json.MarshalIndent(s.state, "", "  ")
	if err != nil {
		return err
	}
	p := filepath.Join(s.dir, storeStateFileName)
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return replaceFileAtomic(tmp, p)
}

func replaceFileAtomic(src, dst string) error {
	if err := os.Rename(src, dst); err == nil {
		return nil
	}
	// En Windows os.Rename puede fallar si dst ya existe; quitar destino y renombrar.
	_ = os.Remove(dst)
	return os.Rename(src, dst)
}

// --- Registros dinámicos en memoria (checksums y plantillas cargadas en caliente) ---

var (
	dynamicCompatMu       sync.RWMutex
	dynamicChecksumRules  []PluginChecksumArchivo
	dynamicMapTemplates   []MapTemplateRule
)

// SetDynamicChecksumRules reemplaza en caliente las reglas de checksum declarativas del pack activo.
func SetDynamicChecksumRules(rules []PluginChecksumArchivo) {
	dynamicCompatMu.Lock()
	cp := make([]PluginChecksumArchivo, len(rules))
	copy(cp, rules)
	dynamicChecksumRules = cp
	dynamicCompatMu.Unlock()
}

// DynamicChecksumRules devuelve una copia de las reglas de checksum del pack activo.
func DynamicChecksumRules() []PluginChecksumArchivo {
	dynamicCompatMu.RLock()
	defer dynamicCompatMu.RUnlock()
	cp := make([]PluginChecksumArchivo, len(dynamicChecksumRules))
	copy(cp, dynamicChecksumRules)
	return cp
}

// SetDynamicMapTemplates reemplaza en caliente las plantillas de mapas del pack activo.
func SetDynamicMapTemplates(templates []MapTemplateRule) {
	dynamicCompatMu.Lock()
	cp := make([]MapTemplateRule, len(templates))
	copy(cp, templates)
	dynamicMapTemplates = cp
	dynamicCompatMu.Unlock()
}

// DynamicMapTemplates devuelve las plantillas de mapas cargadas desde el pack activo.
func DynamicMapTemplates() []MapTemplateRule {
	dynamicCompatMu.RLock()
	defer dynamicCompatMu.RUnlock()
	cp := make([]MapTemplateRule, len(dynamicMapTemplates))
	copy(cp, dynamicMapTemplates)
	return cp
}
