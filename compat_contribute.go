// Opt-in Zero-Trust Hub Contribution Client, Anonymous Ed25519 Node Identity,
// Lightweight SHA-256 Proof-of-Work (Anti-Sybil), Proposal Sanitizers,
// and Persistent Findings Queue for Binols Neural Mesh.
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package binols

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/bits"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"binols/neural"
)

const (
	// DefaultHubPoWDifficulty exige 12 bits cero iniciales (~4096 hashes SHA-256, ~1.5 ms en CPU honesta).
	DefaultHubPoWDifficulty = 12
	maxContribPayloadBytes  = 512 * 1024
	nodeIdentityFileName    = "node_identity.json"
	pendingFindingsFileName = "pending_findings.json"
	hubPrefsFileName        = "hub_prefs.json"
	defaultAutoShareCool    = 60 * time.Second
	// DailyAutoShareInterval aplica la cadencia automática diaria (24 h) de subida de aprendizaje federado.
	DailyAutoShareInterval  = 24 * time.Hour
)

// ErrNoPendingContribution indica que no existen muestras LoRA ni hallazgos pendientes por subir.
var ErrNoPendingContribution = errors.New("contrib: no hay aprendizaje local pendiente para compartir")

// HubMeshPrefs persiste las preferencias locales de compartición con el Hub oficial BinECU.
// Por defecto de fábrica AutoShare está activado (true) y solo se desactiva si el usuario
// lo desmarca explícitamente (AutoShareSet=true, AutoShare=false).
type HubMeshPrefs struct {
	AutoShare      bool   `json:"auto_share"`
	AutoShareSet   bool   `json:"auto_share_set,omitempty"`
	LastSharedUnix int64  `json:"last_shared_unix,omitempty"`
	CustomHubURL   string `json:"custom_hub_url,omitempty"`
	CachedHubURL   string `json:"cached_hub_url,omitempty"`
	CachedHubUnix  int64  `json:"cached_hub_unix,omitempty"`
}

// DefaultHubMeshPrefs devuelve las preferencias por defecto de fábrica (envío automático activo).
func DefaultHubMeshPrefs() HubMeshPrefs {
	return HubMeshPrefs{AutoShare: true}
}

// LoadHubMeshPrefs carga las preferencias persistidas del Hub Mesh (por defecto AutoShare=true).
func LoadHubMeshPrefs(dir string) (HubMeshPrefs, error) {
	baseDir, err := resolvePacksStorageDir(dir)
	if err != nil {
		return DefaultHubMeshPrefs(), err
	}
	raw, err := os.ReadFile(filepath.Join(baseDir, hubPrefsFileName))
	if err != nil {
		if os.IsNotExist(err) {
			return DefaultHubMeshPrefs(), nil
		}
		return DefaultHubMeshPrefs(), err
	}
	var prefs HubMeshPrefs
	if err := json.Unmarshal(raw, &prefs); err != nil {
		return DefaultHubMeshPrefs(), err
	}
	// Migrar archivos antiguos previos al valor por defecto automático (donde el usuario no eligió desactivar).
	if !prefs.AutoShareSet {
		prefs.AutoShare = true
	}
	return prefs, nil
}

// SaveHubMeshPrefs guarda atómicamente las preferencias del Hub Mesh en disco.
func SaveHubMeshPrefs(dir string, prefs HubMeshPrefs) error {
	baseDir, err := resolvePacksStorageDir(dir)
	if err != nil {
		return err
	}
	p := filepath.Join(baseDir, hubPrefsFileName)
	b, err := json.MarshalIndent(prefs, "", "  ")
	if err != nil {
		return err
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	if err := replaceFileAtomic(tmp, p); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// NodeIdentity almacena una identidad criptográfica anónima efímera local (sin vincular a hardware, IP ni usuario).
type NodeIdentity struct {
	NodeID        string `json:"node_id"`
	PublicKeyHex  string `json:"public_key_hex"`
	PrivateKeyHex string `json:"private_key_hex"`
	CreatedUnix   int64  `json:"created_unix"`
}

// HubContributeConfig controla la subida opt-in hacia el Hub oficial BinECU (o un servidor binols-hub).
type HubContributeConfig struct {
	Enabled       bool
	HubBaseURL    string        // vacío => resuelve automáticamente el Hub oficial desde gm0230199-design/BinECU
	ManifestURL   string        // opcional: URL de hub_endpoint.json (default DefaultHubEndpointManifestURL)
	PoWDifficulty int           // default DefaultHubPoWDifficulty (12 bits)
	Timeout       time.Duration // default 20s
	HTTPClient    *http.Client
	StorageDir    string // directorio de packs/identidad (%APPDATA%\Binols\packs si vacío)
}

// HubContributionWire es el contrato JSON compartido con POST /v1/contribute de binols-hub.
type HubContributionWire struct {
	NodeID        string                  `json:"node_id"`
	BaseVersion   uint64                  `json:"base_version"`
	NodePubKeyHex string                  `json:"node_pubkey_hex,omitempty"`
	TimestampUnix int64                   `json:"timestamp_unix,omitempty"`
	PoWNonce      uint64                  `json:"pow_nonce,omitempty"`
	SignatureHex  string                  `json:"signature_hex,omitempty"`
	Delta         *neural.LoRADelta       `json:"delta,omitempty"`
	ECUProposals  []ECUProfileRule        `json:"ecu_proposals,omitempty"`
	Checksums     []PluginChecksumArchivo `json:"checksum_proposals,omitempty"`
	Templates     []MapTemplateRule       `json:"map_templates,omitempty"`
}

// HubContributeResult resume la respuesta tras subir una contribución anónima al Hub.
type HubContributeResult struct {
	Accepted        int    `json:"accepted"`
	EffectiveQuorum int    `json:"effective_quorum"`
	NodeID          string `json:"node_id"`
}

func resolvePacksStorageDir(dir string) (string, error) {
	if strings.TrimSpace(dir) != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return "", err
		}
		return dir, nil
	}
	cfgDir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	out := filepath.Join(cfgDir, "Binols", "packs")
	if err := os.MkdirAll(out, 0o755); err != nil {
		return "", err
	}
	return out, nil
}

// DeriveAnonymousNodeID deriva determinísticamente el node_id anónimo desde una clave pública Ed25519.
func DeriveAnonymousNodeID(pub ed25519.PublicKey) string {
	sum := sha256.Sum256(pub)
	return "node-" + hex.EncodeToString(sum[:12])
}

// LoadOrCreateNodeIdentity carga o genera una clave Ed25519 anónima local para firmar contribuciones anti-Sybil.
func LoadOrCreateNodeIdentity(dir string) (NodeIdentity, ed25519.PrivateKey, error) {
	baseDir, err := resolvePacksStorageDir(dir)
	if err != nil {
		return NodeIdentity{}, nil, err
	}
	p := filepath.Join(baseDir, nodeIdentityFileName)
	if raw, err := os.ReadFile(p); err == nil {
		var id NodeIdentity
		if json.Unmarshal(raw, &id) == nil {
			privBytes, e1 := hex.DecodeString(strings.TrimSpace(id.PrivateKeyHex))
			pubBytes, e2 := hex.DecodeString(strings.TrimSpace(id.PublicKeyHex))
			if e1 == nil && e2 == nil && len(privBytes) == ed25519.PrivateKeySize && len(pubBytes) == ed25519.PublicKeySize {
				expectedID := DeriveAnonymousNodeID(ed25519.PublicKey(pubBytes))
				if id.NodeID == expectedID {
					return id, ed25519.PrivateKey(privBytes), nil
				}
			}
		}
	}
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return NodeIdentity{}, nil, err
	}
	id := NodeIdentity{
		NodeID:        DeriveAnonymousNodeID(pub),
		PublicKeyHex:  hex.EncodeToString(pub),
		PrivateKeyHex: hex.EncodeToString(priv),
		CreatedUnix:   time.Now().UTC().Unix(),
	}
	b, err := json.MarshalIndent(id, "", "  ")
	if err != nil {
		return NodeIdentity{}, nil, err
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return NodeIdentity{}, nil, err
	}
	if err := replaceFileAtomic(tmp, p); err != nil {
		_ = os.Remove(tmp)
		return NodeIdentity{}, nil, err
	}
	return id, priv, nil
}

// ComputeContributionContentHash calcula el digest SHA-256 canónico del contenido de una contribución.
func ComputeContributionContentHash(
	nodeID string,
	baseVer uint64,
	tsUnix int64,
	delta *neural.LoRADelta,
	ecu []ECUProfileRule,
	cs []PluginChecksumArchivo,
	tpl []MapTemplateRule,
) [32]byte {
	h := sha256.New()
	h.Write([]byte("BINOLS-CONTRIB-V1\x00"))
	h.Write([]byte(strings.TrimSpace(nodeID)))
	h.Write([]byte{0})
	var buf8 [8]byte
	binary.LittleEndian.PutUint64(buf8[:], baseVer)
	h.Write(buf8[:])
	binary.LittleEndian.PutUint64(buf8[:], uint64(tsUnix))
	h.Write(buf8[:])

	if delta != nil {
		var sc [2]byte
		binary.LittleEndian.PutUint16(sc[:], delta.SchemaVersion)
		h.Write(sc[:])
		binary.LittleEndian.PutUint64(buf8[:], uint64(delta.Rank))
		h.Write(buf8[:])
		layerNames := neural.CanonicalLoRALayerNames
		if delta.SchemaVersion == neural.FeatureSchemaV4 {
			layerNames = neural.CanonicalV4LoRALayerNames
		}
		for _, k := range layerNames {
			h.Write([]byte(k))
			vals := delta.Layers[k]
			binary.LittleEndian.PutUint64(buf8[:], uint64(len(vals)))
			h.Write(buf8[:])
		}
	}
	if len(ecu) > 0 {
		b, _ := json.Marshal(ecu)
		h.Write(b)
	}
	if len(cs) > 0 {
		b, _ := json.Marshal(cs)
		h.Write(b)
	}
	if len(tpl) > 0 {
		b, _ := json.Marshal(tpl)
		h.Write(b)
	}
	var out [32]byte
	copy(out[:], h.Sum(nil))
	return out
}

// ComputePoWDigest combina el hash de contenido con el nonce de 64 bits.
func ComputePoWDigest(contentHash [32]byte, nonce uint64) [32]byte {
	var buf [40]byte
	copy(buf[:32], contentHash[:])
	binary.LittleEndian.PutUint64(buf[32:], nonce)
	return sha256.Sum256(buf[:])
}

// LeadingZeroBits cuenta cuántos bits iniciales en cero tiene un digest SHA-256.
func LeadingZeroBits(d [32]byte) int {
	total := 0
	for _, b := range d {
		if b == 0 {
			total += 8
			continue
		}
		total += bits.LeadingZeros8(b)
		break
	}
	return total
}

// SignAndSolveContributionPoW resuelve el PoW ligero y firma criptográficamente la contribución.
func SignAndSolveContributionPoW(w *HubContributionWire, priv ed25519.PrivateKey, difficultyBits int) error {
	if w == nil || len(priv) != ed25519.PrivateKeySize {
		return errors.New("contrib: clave privada Ed25519 inválida")
	}
	pub := priv.Public().(ed25519.PublicKey)
	w.NodeID = DeriveAnonymousNodeID(pub)
	w.NodePubKeyHex = hex.EncodeToString(pub)
	if w.TimestampUnix == 0 {
		w.TimestampUnix = time.Now().UTC().Unix()
	}
	if difficultyBits < 0 {
		difficultyBits = 0
	}
	if difficultyBits > 22 {
		difficultyBits = 22
	}
	cHash := ComputeContributionContentHash(w.NodeID, w.BaseVersion, w.TimestampUnix, w.Delta, w.ECUProposals, w.Checksums, w.Templates)
	var nonce uint64
	var powDigest [32]byte
	for {
		powDigest = ComputePoWDigest(cHash, nonce)
		if LeadingZeroBits(powDigest) >= difficultyBits {
			break
		}
		nonce++
	}
	w.PoWNonce = nonce
	sig := ed25519.Sign(priv, powDigest[:])
	w.SignatureHex = hex.EncodeToString(sig)
	return nil
}

// VerifyContributionProof verifica identidad Ed25519, frescura temporal (±15 min), PoW y firma.
func VerifyContributionProof(
	nodeID, pubHex, sigHex string,
	baseVer uint64,
	tsUnix int64,
	nonce uint64,
	delta *neural.LoRADelta,
	ecu []ECUProfileRule,
	cs []PluginChecksumArchivo,
	tpl []MapTemplateRule,
	nowUnix int64,
	difficultyBits int,
) error {
	pubBytes, err := hex.DecodeString(strings.TrimSpace(pubHex))
	if err != nil || len(pubBytes) != ed25519.PublicKeySize {
		return errors.New("hub: clave pública de nodo inválida")
	}
	expectedID := DeriveAnonymousNodeID(ed25519.PublicKey(pubBytes))
	if strings.TrimSpace(nodeID) != expectedID {
		return errors.New("hub: node_id no coincide con su clave pública Ed25519")
	}
	diff := nowUnix - tsUnix
	if diff < 0 {
		diff = -diff
	}
	if diff > 900 {
		return errors.New("hub: timestamp de contribución fuera de ventana (±15 min)")
	}
	sigBytes, err := hex.DecodeString(strings.TrimSpace(sigHex))
	if err != nil || len(sigBytes) != ed25519.SignatureSize {
		return errors.New("hub: firma Ed25519 de contribución malformada")
	}
	cHash := ComputeContributionContentHash(nodeID, baseVer, tsUnix, delta, ecu, cs, tpl)
	powDigest := ComputePoWDigest(cHash, nonce)
	if difficultyBits > 0 && LeadingZeroBits(powDigest) < difficultyBits {
		return fmt.Errorf("hub: PoW insuficiente (< %d bits)", difficultyBits)
	}
	if !ed25519.Verify(ed25519.PublicKey(pubBytes), powDigest[:], sigBytes) {
		return errors.New("hub: firma Ed25519 de contribución inválida")
	}
	return nil
}

// --- Sanitización Zero-Trust de propuestas declarativas ---

func sanitizeCleanToken(s string, maxLen int) (string, bool) {
	s = strings.TrimSpace(s)
	if s == "" || len(s) > maxLen {
		return "", false
	}
	var b strings.Builder
	hexRun := 0
	for _, r := range s {
		if unicode.IsControl(r) {
			return "", false
		}
		if (r >= '0' && r <= '9') || (r >= 'a' && r <= 'f') || (r >= 'A' && r <= 'F') {
			hexRun++
			if hexRun >= 24 { // bloquear posibles dumps hexadecimales o hashes crudos largos
				return "", false
			}
		} else {
			hexRun = 0
		}
		b.WriteRune(r)
	}
	return b.String(), true
}

// SanitizeECUProfileProposal limpia y valida que una regla de ECU propuesta no contenga basura ni dumps.
func SanitizeECUProfileProposal(r ECUProfileRule) (ECUProfileRule, bool) {
	var ok bool
	if r.Fabricante, ok = sanitizeCleanToken(r.Fabricante, 48); !ok {
		return r, false
	}
	if r.Familia, ok = sanitizeCleanToken(r.Familia, 48); !ok {
		return r, false
	}
	if r.ID != "" {
		if r.ID, ok = sanitizeCleanToken(r.ID, 64); !ok {
			return r, false
		}
	}
	if r.Combustible != "" && r.Combustible != "DSL" && r.Combustible != "GAS" {
		r.Combustible = ""
	}
	if len(r.AllPatterns) > 12 || len(r.AnyPatterns) > 12 || (len(r.AllPatterns) == 0 && len(r.AnyPatterns) == 0) {
		return r, false
	}
	cleanList := func(in []string) ([]string, bool) {
		if len(in) == 0 {
			return nil, true
		}
		out := make([]string, 0, len(in))
		for _, p := range in {
			c, okP := sanitizeCleanToken(p, 40)
			if !okP {
				return nil, false
			}
			out = append(out, c)
		}
		return out, true
	}
	if r.AllPatterns, ok = cleanList(r.AllPatterns); !ok {
		return r, false
	}
	if r.AnyPatterns, ok = cleanList(r.AnyPatterns); !ok {
		return r, false
	}
	if r.Confianza < 0 || r.Confianza > 100 {
		r.Confianza = 85
	}
	return r, true
}

// SanitizeChecksumProposal valida una propuesta declarativa de checksum.
func SanitizeChecksumProposal(cs PluginChecksumArchivo) (PluginChecksumArchivo, bool) {
	var ok bool
	if cs.Nombre, ok = sanitizeCleanToken(cs.Nombre, 64); !ok {
		return cs, false
	}
	if len(cs.Reglas) == 0 || len(cs.Reglas) > 8 {
		return cs, false
	}
	for i := range cs.Reglas {
		if cs.Reglas[i].Nombre != "" {
			if cs.Reglas[i].Nombre, ok = sanitizeCleanToken(cs.Reglas[i].Nombre, 48); !ok {
				return cs, false
			}
		}
		if cs.Reglas[i].Algoritmo, ok = sanitizeCleanToken(cs.Reglas[i].Algoritmo, 32); !ok {
			return cs, false
		}
	}
	return cs, true
}

// SanitizeMapTemplateProposal valida una plantilla canónica de mapa (cerrando nombres al catálogo oficial si procede).
func SanitizeMapTemplateProposal(t MapTemplateRule) (MapTemplateRule, bool) {
	var ok bool
	if t.Rows <= 0 || t.Rows > 256 || t.Cols <= 0 || t.Cols > 256 {
		return t, false
	}
	if t.ECUFamily, ok = sanitizeCleanToken(t.ECUFamily, 48); !ok {
		return t, false
	}
	if t.ID != "" {
		if t.ID, ok = sanitizeCleanToken(t.ID, 64); !ok {
			return t, false
		}
	}
	if t.MapClass < 0 || t.MapClass >= neural.NumMapClasses {
		return t, false
	}
	// Zero-Trust: forzar nombre canónico cuando MapClass > 0 para impedir filtración de nombres con copyright
	if t.MapClass > 0 {
		t.Nombre = neural.MapClassNames[t.MapClass]
	} else if t.Nombre, ok = sanitizeCleanToken(t.Nombre, 48); !ok {
		return t, false
	}
	if t.Format != "" {
		if t.Format, ok = sanitizeCleanToken(t.Format, 24); !ok {
			return t, false
		}
	}
	if t.Unit != "" {
		if t.Unit, ok = sanitizeCleanToken(t.Unit, 16); !ok {
			return t, false
		}
	}
	return t, true
}

// --- Persistencia de cola de hallazgos y subida HTTP opt-in con backoff ---

// SavePendingFindings persiste atómicamente la cola anónima de hallazgos en disco.
func SavePendingFindings(dir string, findings []FindingRecord) error {
	baseDir, err := resolvePacksStorageDir(dir)
	if err != nil {
		return err
	}
	p := filepath.Join(baseDir, pendingFindingsFileName)
	if len(findings) == 0 {
		_ = os.Remove(p)
		return nil
	}
	b, err := json.MarshalIndent(findings, "", "  ")
	if err != nil {
		return err
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return replaceFileAtomic(tmp, p)
}

// LoadPendingFindings restaura los hallazgos pendientes desde disco al iniciar Binols.
func LoadPendingFindings(dir string) ([]FindingRecord, error) {
	baseDir, err := resolvePacksStorageDir(dir)
	if err != nil {
		return nil, err
	}
	raw, err := os.ReadFile(filepath.Join(baseDir, pendingFindingsFileName))
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var list []FindingRecord
	if err := json.Unmarshal(raw, &list); err != nil {
		return nil, err
	}
	return list, nil
}

// ContributeToHub exporta el delta LoRA recortado (L2<=8.0) y plantillas canónicas derivadas de hallazgos,
// resuelve el PoW ligero, firma con la clave Ed25519 anónima del nodo y envía a POST /v1/contribute (solo si Enabled).
func ContributeToHub(ctx context.Context, cfg HubContributeConfig, eng *NeuralEngine) (HubContributeResult, error) {
	if !cfg.Enabled {
		return HubContributeResult{}, errors.New("contrib: subida al Hub desactivada (opt-in requerido)")
	}
	if eng == nil {
		return HubContributeResult{}, errors.New("contrib: motor neuronal nulo")
	}

	eng.mu.RLock()
	model := eng.Model
	eng.mu.RUnlock()
	if model == nil {
		return HubContributeResult{}, errors.New("contrib: modelo neuronal no inicializado")
	}

	findings := eng.PendingFindings()
	hasNewLoRA := model.HasUnsharedLoRA()
	if !hasNewLoRA && len(findings) == 0 {
		return HubContributeResult{}, ErrNoPendingContribution
	}

	baseURL := strings.TrimRight(strings.TrimSpace(cfg.HubBaseURL), "/")
	if baseURL == "" {
		resolved, err := ResolveOfficialHubURL(ctx, cfg.StorageDir, cfg.ManifestURL, cfg.HTTPClient)
		if err != nil {
			return HubContributeResult{}, err
		}
		baseURL = resolved
	}
	endpoint := baseURL
	if !strings.HasSuffix(endpoint, "/v1/contribute") {
		endpoint += "/v1/contribute"
	}
	if err := validateCompatURL(endpoint); err != nil {
		return HubContributeResult{}, err
	}

	nodeID, priv, err := LoadOrCreateNodeIdentity(cfg.StorageDir)
	if err != nil {
		return HubContributeResult{}, err
	}

	var delta *neural.LoRADelta
	baseVer := model.ModelVersion
	if hasNewLoRA {
		delta = model.ExportLoRADelta(8.0)
		// No incluir prototipos locales en el paquete de red del Hub (solo matrices A/B recortadas)
		delta.MapPrototypes = nil
		delta.MapProtoCounts = nil
		baseVer = delta.BaseVersion
	}

	// Convertir hallazgos verificados en hasta 8 plantillas canónicas anónimas con dimensiones/factores reales (cero texto libre)
	var tpls []MapTemplateRule
	seenTpl := make(map[string]bool)
	for _, f := range findings {
		if !f.ChecksumOK || f.MapClass <= 0 || f.MapClass >= neural.NumMapClasses || f.ECUClass <= 0 || f.ECUClass >= neural.NumECUClasses {
			continue
		}
		fam := neural.ECUClassNames[f.ECUClass]
		fmtName := "UWORD"
		if f.FormatClass >= 0 && f.FormatClass < neural.NumFormatClasses {
			fn := neural.FormatClassNames[f.FormatClass]
			switch {
			case strings.Contains(fn, "8-bit Signed"):
				fmtName = "SBYTE"
			case strings.Contains(fn, "8-bit"):
				fmtName = "UBYTE"
			case strings.Contains(fn, "Float32"):
				fmtName = "FLOAT32_IEEE"
			case strings.Contains(fn, "32-bit"):
				fmtName = "ULONG"
			case strings.Contains(fn, "Signed"):
				fmtName = "SWORD"
			}
		}
		bigEnd := f.FormatClass == 2 || f.FormatClass == 4 || f.FormatClass == 9 || f.FormatClass == 10
		rows, cols := f.Rows, f.Cols
		if rows <= 0 || rows > 256 || cols <= 0 || cols > 256 {
			rows, cols = 16, 16
		}
		factor := f.Factor
		if factor == 0 {
			factor = 1.0
		}
		key := fmt.Sprintf("%d-%d-%dx%d-%s-%v", f.ECUClass, f.MapClass, rows, cols, fmtName, bigEnd)
		if seenTpl[key] {
			continue
		}
		seenTpl[key] = true
		cand := MapTemplateRule{
			ID:        fmt.Sprintf("tpl-mesh-e%d-m%d-%dx%d-%s", f.ECUClass, f.MapClass, rows, cols, strings.ToLower(fmtName)),
			ECUFamily: fam,
			MapClass:  f.MapClass,
			Nombre:    neural.MapClassNames[f.MapClass],
			Rows:      rows,
			Cols:      cols,
			Format:    fmtName,
			BigEndian: bigEnd,
			Unit:      UnidadSugeridaMapaNN(neural.MapClassNames[f.MapClass]),
			Factor:    factor,
			Offset:    f.Offset,
			AxisXType: f.AxisXType,
			AxisYType: f.AxisYType,
		}
		if clean, ok := SanitizeMapTemplateProposal(cand); ok {
			tpls = append(tpls, clean)
			if len(tpls) >= 8 {
				break
			}
		}
	}

	diff := cfg.PoWDifficulty
	if diff <= 0 {
		diff = DefaultHubPoWDifficulty
	}
	wire := HubContributionWire{
		BaseVersion: baseVer,
		Delta:       delta,
		Templates:   tpls,
	}
	if err := SignAndSolveContributionPoW(&wire, priv, diff); err != nil {
		return HubContributeResult{}, err
	}

	payloadBytes, err := json.Marshal(wire)
	if err != nil {
		return HubContributeResult{}, err
	}
	if len(payloadBytes) > maxContribPayloadBytes {
		return HubContributeResult{}, errors.New("contrib: payload excede 512 KiB")
	}

	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = 20 * time.Second
	}
	client := cfg.HTTPClient
	if client == nil {
		client = &http.Client{
			Timeout: timeout,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				return errors.New("contrib: no se permiten redirects en POST /v1/contribute")
			},
		}
	}

	var lastErr error
	for attempt := 0; attempt < 2; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return HubContributeResult{}, ctx.Err()
			case <-time.After(350 * time.Millisecond):
			}
		}
		req, rErr := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payloadBytes))
		if rErr != nil {
			return HubContributeResult{}, rErr
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("User-Agent", "Binols-NeuralMesh/7.2")

		resp, doErr := client.Do(req)
		if doErr != nil {
			lastErr = fmt.Errorf("contrib: error de red: %w", doErr)
			continue
		}
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 16*1024))
		_ = resp.Body.Close()

		if resp.StatusCode == http.StatusAccepted || resp.StatusCode == http.StatusOK {
			var parsed HubContributeResult
			_ = json.Unmarshal(body, &parsed)
			parsed.NodeID = nodeID.NodeID
			if hasNewLoRA {
				model.MarkLoRAShared()
				_ = eng.SaveLocalAdapter(cfg.StorageDir)
			}
			eng.ClearFindings()
			_ = SavePendingFindings(cfg.StorageDir, nil)
			if prefs, errP := LoadHubMeshPrefs(cfg.StorageDir); errP == nil {
				prefs.LastSharedUnix = time.Now().UTC().Unix()
				_ = SaveHubMeshPrefs(cfg.StorageDir, prefs)
			}
			return parsed, nil
		}
		if resp.StatusCode >= 500 {
			lastErr = fmt.Errorf("contrib: Hub respondió HTTP %d", resp.StatusCode)
			continue
		}
		return HubContributeResult{}, fmt.Errorf("contrib: rechazado por Hub (HTTP %d: %s)",
			resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return HubContributeResult{}, lastErr
}

// TryAutoContributeToHub envía en segundo plano los hallazgos/LoRA pendientes al Hub oficial
// mientras AutoShare esté activo (por defecto de fábrica) y respetando el cooldown mínimo.
// Si falla la red o el endpoint aún no está activo, conserva intacta la cola local sin perder datos.
func TryAutoContributeToHub(ctx context.Context, cfg HubContributeConfig, eng *NeuralEngine, minCooldown time.Duration) (HubContributeResult, bool, error) {
	if eng == nil {
		return HubContributeResult{}, false, nil
	}
	prefs, err := LoadHubMeshPrefs(cfg.StorageDir)
	if err != nil || !prefs.AutoShare {
		return HubContributeResult{}, false, nil
	}
	if minCooldown <= 0 {
		minCooldown = defaultAutoShareCool
	}
	nowUnix := time.Now().UTC().Unix()
	if prefs.LastSharedUnix > 0 && nowUnix-prefs.LastSharedUnix < int64(minCooldown.Seconds()) {
		return HubContributeResult{}, false, nil
	}
	eng.mu.RLock()
	model := eng.Model
	eng.mu.RUnlock()
	if model == nil {
		return HubContributeResult{}, false, nil
	}
	if !model.HasUnsharedLoRA() && len(eng.PendingFindings()) == 0 {
		return HubContributeResult{}, false, nil
	}
	cfg.Enabled = true
	res, err := ContributeToHub(ctx, cfg, eng)
	return res, true, err
}
