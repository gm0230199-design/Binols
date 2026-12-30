// Binols Hub — Pure-Go Federated Knowledge & Compatibility Pack Server:
//   - GET  /v1/health             : hub status, active pack version, effective quorum
//   - GET  /v1/pack/latest        : serves signed latest.bpack with ETag / 304 Not Modified
//   - POST /v1/contribute         : opt-in anonymous contributions (<= 512 KiB, IP rate-limit,
//                                   anti-Sybil Ed25519+PoW & per-IP node cap, adaptive quorum + TTL)
//   - Admin endpoints (Bearer AdminToken, or explicit opt-in loopback):
//       GET  /v1/admin/quarantine : inspect pending candidates sorted by votes
//       POST /v1/admin/approve    : manually approve a rare ECU/map candidate
//       POST /v1/admin/reject     : reject & purge a noisy/malicious candidate
//       POST /v1/admin/consolidate: trigger quorum promotion + Trimmed Mean + INT8 Gatekeeper
//                                   and publish signed pack (or unsigned candidate for offline sign)
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package hub

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"binols"
	"binols/neural"
)

const (
	maxContributionBytes  = 512 * 1024 // 512 KiB hard cap per POST /v1/contribute (Motor v3 LoRA + propuestas)
	maxRatePerMinute      = 30         // per-IP in-memory rate limit (no IPs persisted)
	maxProposalsPerSubmit = 16
	maxQuarantineItems    = 2048
	maxActiveNodes        = 50000
	defaultQuarantineTTL  = 30 * 24 * time.Hour
)

// ContributionPayload es el cuerpo JSON anónimo que envía un nodo Binols (opt-in).
type ContributionPayload struct {
	NodeID        string                         `json:"node_id"`
	BaseVersion   uint64                         `json:"base_version"`
	NodePubKeyHex string                         `json:"node_pubkey_hex,omitempty"`
	TimestampUnix int64                          `json:"timestamp_unix,omitempty"`
	PoWNonce      uint64                         `json:"pow_nonce,omitempty"`
	SignatureHex  string                         `json:"signature_hex,omitempty"`
	Delta         *neural.LoRADelta              `json:"delta,omitempty"`
	ECUProposals  []binols.ECUProfileRule        `json:"ecu_proposals,omitempty"`
	Checksums     []binols.PluginChecksumArchivo `json:"checksum_proposals,omitempty"`
	Templates     []binols.MapTemplateRule       `json:"map_templates,omitempty"`
}

// QuarantineItem representa un candidato estructural esperando alcanzar quórum.
type QuarantineItem struct {
	ID            string                        `json:"id"`
	Kind          string                        `json:"kind"` // "ecu" | "checksum" | "template"
	Voters        map[string]int64              `json:"voters"`
	FirstSeenUnix int64                         `json:"first_seen_unix"`
	LastSeenUnix  int64                         `json:"last_seen_unix"`
	ECURule       *binols.ECUProfileRule        `json:"ecu_rule,omitempty"`
	ChecksumRule  *binols.PluginChecksumArchivo `json:"checksum_rule,omitempty"`
	MapTemplate   *binols.MapTemplateRule       `json:"map_template,omitempty"`
}

// QuarantineSummary es la vista ordenada para inspección administrativa.
type QuarantineSummary struct {
	ID            string `json:"id"`
	Kind          string `json:"kind"`
	Votes         int    `json:"votes"`
	RequiredVotes int    `json:"required_votes"`
	Label         string `json:"label"`
	LastSeenUnix  int64  `json:"last_seen_unix"`
}

// CandidateBundle guarda un paquete consolidado listo para firma offline (Modo Revisión Humana).
type CandidateBundle struct {
	PackVersion    uint64                         `json:"pack_version"`
	GeneratedUnix  int64                          `json:"generated_unix"`
	ModelBNNBase64 []byte                         `json:"model_bnn"`
	ECUProfiles    []binols.ECUProfileRule        `json:"ecu_profiles,omitempty"`
	ChecksumRules  []binols.PluginChecksumArchivo `json:"checksum_rules,omitempty"`
	MapTemplates   []binols.MapTemplateRule       `json:"map_templates,omitempty"`
	Metrics        GoldenMetrics                  `json:"golden_metrics"`
	Notes          string                         `json:"notes,omitempty"`
}

// ConsolidateResult resume el resultado de una ronda de consolidación.
type ConsolidateResult struct {
	Published         bool              `json:"published"`
	CandidateWritten  string            `json:"candidate_written,omitempty"`
	NewVersion        uint64            `json:"new_version"`
	EffectiveQuorum   int               `json:"effective_quorum"`
	PromotedECU       int               `json:"promoted_ecu"`
	PromotedChecksums int               `json:"promoted_checksums"`
	PromotedTemplates int               `json:"promoted_templates"`
	PurgedExpired     int               `json:"purged_expired"`
	DeltaReport       AggregationReport `json:"delta_report"`
	BaseMetrics       GoldenMetrics     `json:"base_metrics"`
	CandidateMetrics  GoldenMetrics     `json:"candidate_metrics"`
	ETag              string            `json:"etag,omitempty"`
}

// Config configura el comportamiento de Hub.
type Config struct {
	DataDir                    string
	Quorum                     QuorumConfig
	QuarantineTTL              time.Duration
	ConsolidateInterval        time.Duration
	AdminToken                 string              // token Bearer recomendado/obligatorio para /v1/admin/*
	AllowInsecureLoopbackAdmin bool                // solo true cuando se solicita explícitamente en local sin reverse proxy
	TrustedProxies             []string            // IPs/CIDRs de proxies confiables (Caddy/Cloudflare) para X-Forwarded-For
	RequireSignedPoW           bool                // exige firma Ed25519 anónima + PoW en POST /v1/contribute
	PoWDifficulty              int                 // default 12 bits si RequireSignedPoW
	MaxNodesPerIP              int                 // límite anti-Sybil de node_id únicos por IP en ventana (0 => 3 para IPs no-loopback)
	SignKey                    ed25519.PrivateKey  // si es nil -> modo candidato offline
	VerifyKeys                 []ed25519.PublicKey // claves públicas para cargar latest.bpack en modo offline
	KeyID                      string
	PackValidity               time.Duration // default 90 días
	TrimFraction               float64       // default 0.20
	MinCosine                  float64       // default 0.10
}

type hubDiskState struct {
	ActiveVersion uint64                         `json:"active_version"`
	ETag          string                         `json:"etag,omitempty"`
	ActiveNodes   map[string]int64               `json:"active_nodes"`
	Quarantine    map[string]*QuarantineItem     `json:"quarantine"`
	ApprovedECU   []binols.ECUProfileRule        `json:"approved_ecu,omitempty"`
	ApprovedCS    []binols.PluginChecksumArchivo `json:"approved_cs,omitempty"`
	ApprovedTpl   []binols.MapTemplateRule       `json:"approved_tpl,omitempty"`
	PendingDeltas map[string]*neural.LoRADelta   `json:"pending_deltas,omitempty"`
}

type ipNodeBucket struct {
	nodes map[string]int64
}

// Hub gestiona ingesta, cuarentena con quórum adaptativo, agregación Bizantina y distribución OTA.
type Hub struct {
	mu             sync.RWMutex
	cfg            Config
	trustedNets    []*net.IPNet
	trustedIPs     []net.IP
	nowFn          func() time.Time
	goldenCases    []GoldenCase
	model          *neural.Model
	latestPackBytes []byte
	state          hubDiskState

	// Rate-limiter y anti-Sybil ligeros en memoria (jamás persisten IPs a disco).
	rateMu  sync.Mutex
	rates   map[string][]int64
	ipNodes map[string]*ipNodeBucket
}

// New crea o carga un Hub sobre cfg.DataDir.
func New(cfg Config) (*Hub, error) {
	if strings.TrimSpace(cfg.DataDir) == "" {
		return nil, errors.New("hub: DataDir es obligatorio")
	}
	if cfg.Quorum.Mode == "" {
		cfg.Quorum.Mode = QuorumAuto
	}
	if cfg.Quorum.Min < 1 {
		cfg.Quorum.Min = 2
	}
	if cfg.Quorum.Max < cfg.Quorum.Min {
		cfg.Quorum.Max = 10
	}
	if cfg.QuarantineTTL <= 0 {
		cfg.QuarantineTTL = defaultQuarantineTTL
	}
	if cfg.PackValidity <= 0 {
		cfg.PackValidity = 90 * 24 * time.Hour
	}
	if cfg.TrimFraction <= 0 {
		cfg.TrimFraction = 0.20
	}
	if cfg.MinCosine == 0 {
		cfg.MinCosine = 0.10
	}
	if cfg.RequireSignedPoW && cfg.PoWDifficulty <= 0 {
		cfg.PoWDifficulty = binols.DefaultHubPoWDifficulty
	}

	var tNets []*net.IPNet
	var tIPs []net.IP
	for _, raw := range cfg.TrustedProxies {
		s := strings.TrimSpace(raw)
		if s == "" {
			continue
		}
		if _, cidr, err := net.ParseCIDR(s); err == nil {
			tNets = append(tNets, cidr)
		} else if ip := net.ParseIP(s); ip != nil {
			tIPs = append(tIPs, ip)
		}
	}

	for _, sub := range []string{"packs", "quarantine", "candidates"} {
		if err := os.MkdirAll(filepath.Join(cfg.DataDir, sub), 0o755); err != nil {
			return nil, err
		}
	}

	h := &Hub{
		cfg:         cfg,
		trustedNets: tNets,
		trustedIPs:  tIPs,
		nowFn:       func() time.Time { return time.Now().UTC() },
		goldenCases: DefaultGoldenCases(),
		rates:       make(map[string][]int64),
		ipNodes:     make(map[string]*ipNodeBucket),
		state: hubDiskState{
			ActiveVersion: 1,
			ActiveNodes:   make(map[string]int64),
			Quarantine:    make(map[string]*QuarantineItem),
			PendingDeltas: make(map[string]*neural.LoRADelta),
		},
	}

	_ = h.loadDiskStateLocked()

	// Cargar modelo base desde latest.bpack tanto en modo auto-sign como en modo firma offline
	latestPath := filepath.Join(cfg.DataDir, "packs", "latest.bpack")
	if b, err := os.ReadFile(latestPath); err == nil && len(b) > 0 {
		h.latestPackBytes = b
		var verifyKeys []ed25519.PublicKey
		if len(cfg.SignKey) == ed25519.PrivateKeySize {
			verifyKeys = append(verifyKeys, cfg.SignKey.Public().(ed25519.PublicKey))
		}
		verifyKeys = append(verifyKeys, cfg.VerifyKeys...)
		if len(verifyKeys) == 0 {
			if defKeys, errK := binols.DefaultTrustedPublicKeys(); errK == nil {
				verifyKeys = defKeys
			}
		}
		if len(verifyKeys) > 0 {
			if loaded, err := binols.VerifyAndParseCompatPack(b, binols.CompatVerifyOptions{
				TrustedKeys:  verifyKeys,
				AllowExpired: true,
			}); err == nil && loaded.Model != nil {
				h.model = loaded.Model
				h.state.ActiveVersion = loaded.Manifest.PackVersion
			}
		}
	}
	if h.model == nil {
		eng := binols.NewBootstrappedNeuralEngine()
		h.model = eng.Model
		h.model.ModelVersion = h.state.ActiveVersion
	}

	if len(h.latestPackBytes) == 0 && len(cfg.SignKey) == ed25519.PrivateKeySize {
		if err := h.publishSignedPackLocked("initial bootstrap pack"); err != nil {
			return nil, err
		}
	}
	return h, nil
}

// SetClock inyecta reloj para tests deterministas.
func (h *Hub) SetClock(fn func() time.Time) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if fn == nil {
		h.nowFn = func() time.Time { return time.Now().UTC() }
	} else {
		h.nowFn = fn
	}
}

// StartAutoConsolidator lanza un ciclo periódico de consolidación automática en segundo plano.
func (h *Hub) StartAutoConsolidator(ctx context.Context) {
	interval := h.cfg.ConsolidateInterval
	if interval <= 0 {
		return
	}
	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				_, _ = h.Consolidate()
			}
		}
	}()
}

// Handler devuelve el http.Handler completo de la API del hub.
func (h *Hub) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/health", h.handleHealth)
	mux.HandleFunc("/v1/pack/latest", h.handleLatestPack)
	mux.HandleFunc("/v1/contribute", h.handleContribute)
	mux.HandleFunc("/v1/admin/quarantine", h.requireAdmin(h.handleAdminQuarantine))
	mux.HandleFunc("/v1/admin/approve", h.requireAdmin(h.handleAdminApprove))
	mux.HandleFunc("/v1/admin/reject", h.requireAdmin(h.handleAdminReject))
	mux.HandleFunc("/v1/admin/consolidate", h.requireAdmin(h.handleAdminConsolidate))
	return mux
}

// SubmitContribution procesa una contribución anónima validando identidad/PoW (si activo) y sanitizando propuestas.
func (h *Hub) SubmitContribution(p ContributionPayload) (int, error) {
	nodeID := strings.TrimSpace(p.NodeID)
	if len(nodeID) < 4 || len(nodeID) > 64 {
		return 0, errors.New("hub: node_id anónimo inválido (4..64 chars)")
	}
	for _, r := range nodeID {
		if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_') {
			return 0, errors.New("hub: node_id contiene caracteres no permitidos")
		}
	}
	if p.Delta == nil && len(p.ECUProposals) == 0 && len(p.Checksums) == 0 && len(p.Templates) == 0 {
		return 0, errors.New("hub: contribución vacía")
	}
	if len(p.ECUProposals) > maxProposalsPerSubmit || len(p.Checksums) > maxProposalsPerSubmit || len(p.Templates) > maxProposalsPerSubmit {
		return 0, errors.New("hub: demasiadas propuestas en una sola petición")
	}

	now := h.nowFn().Unix()
	// Si RequireSignedPoW está activo o el cliente adjuntó prueba criptográfica, verificar Ed25519 + PoW
	if h.cfg.RequireSignedPoW || p.SignatureHex != "" || p.NodePubKeyHex != "" {
		diff := h.cfg.PoWDifficulty
		if !h.cfg.RequireSignedPoW && diff < 0 {
			diff = 0
		}
		if err := binols.VerifyContributionProof(
			nodeID, p.NodePubKeyHex, p.SignatureHex,
			p.BaseVersion, p.TimestampUnix, p.PoWNonce,
			p.Delta, p.ECUProposals, p.Checksums, p.Templates,
			now, diff,
		); err != nil {
			return 0, err
		}
	}

	h.mu.Lock()
	defer h.mu.Unlock()

	h.pruneInactiveNodesLocked(now)
	if _, exists := h.state.ActiveNodes[nodeID]; !exists && len(h.state.ActiveNodes) >= maxActiveNodes {
		return 0, errors.New("hub: límite máximo de nodos activos alcanzado")
	}
	h.state.ActiveNodes[nodeID] = now

	accepted := 0
	if p.Delta != nil {
		wantSchema := neural.FeatureSchemaVersion
		if h.model != nil {
			wantSchema = h.model.SchemaVersion()
		}
		if p.Delta.SchemaVersion != wantSchema {
			return 0, errors.New("hub: esquema neuronal de delta incompatible")
		}
		if h.model != nil && (p.Delta.Rank != h.model.LoRARank || !deltaMatchesAuthShapes(p.Delta, h.model.ExpectedLoRALayerSizes())) {
			return 0, errors.New("hub: dimensiones de delta LoRA incompatibles con modelo activo")
		}
		if len(h.state.PendingDeltas) >= maxQuarantineItems {
			if _, ok := h.state.PendingDeltas[nodeID]; !ok {
				return 0, errors.New("hub: cola de deltas pendientes llena")
			}
		}
		h.state.PendingDeltas[nodeID] = p.Delta
		accepted++
	}

	for i := range p.ECUProposals {
		rule, ok := binols.SanitizeECUProfileProposal(p.ECUProposals[i])
		if !ok {
			continue
		}
		key := canonicalKey("ecu", rule)
		if h.recordQuarantineVoteLocked(key, "ecu", nodeID, now, func(it *QuarantineItem) {
			cp := rule
			it.ECURule = &cp
		}) {
			accepted++
		}
	}
	for i := range p.Checksums {
		cs, ok := binols.SanitizeChecksumProposal(p.Checksums[i])
		if !ok {
			continue
		}
		key := canonicalKey("checksum", cs)
		if h.recordQuarantineVoteLocked(key, "checksum", nodeID, now, func(it *QuarantineItem) {
			cp := cs
			it.ChecksumRule = &cp
		}) {
			accepted++
		}
	}
	for i := range p.Templates {
		tpl, ok := binols.SanitizeMapTemplateProposal(p.Templates[i])
		if !ok {
			continue
		}
		key := canonicalKey("template", tpl)
		if h.recordQuarantineVoteLocked(key, "template", nodeID, now, func(it *QuarantineItem) {
			cp := tpl
			it.MapTemplate = &cp
		}) {
			accepted++
		}
	}

	_ = h.saveDiskStateLocked()
	return accepted, nil
}

// EffectiveQuorum devuelve el quórum activo actual según población de nodos (30d).
func (h *Hub) EffectiveQuorum() int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.cfg.Quorum.EffectiveQuorum(len(h.state.ActiveNodes))
}

// ListQuarantine devuelve los elementos pendientes ordenados por nº de votos descendente.
func (h *Hub) ListQuarantine() []QuarantineSummary {
	h.mu.RLock()
	defer h.mu.RUnlock()

	req := h.cfg.Quorum.EffectiveQuorum(len(h.state.ActiveNodes))
	out := make([]QuarantineSummary, 0, len(h.state.Quarantine))
	for _, it := range h.state.Quarantine {
		out = append(out, QuarantineSummary{
			ID:            it.ID,
			Kind:          it.Kind,
			Votes:         len(it.Voters),
			RequiredVotes: req,
			Label:         quarantineLabel(it),
			LastSeenUnix:  it.LastSeenUnix,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Votes != out[j].Votes {
			return out[i].Votes > out[j].Votes
		}
		return out[i].LastSeenUnix > out[j].LastSeenUnix
	})
	return out
}

// ApproveQuarantine aprueba manualmente un candidato (p. ej. ECU exótica con 1 voto).
func (h *Hub) ApproveQuarantine(id string) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	it, ok := h.state.Quarantine[id]
	if !ok {
		return fmt.Errorf("hub: candidato %q no encontrado en cuarentena", id)
	}
	h.promoteItemLocked(it)
	delete(h.state.Quarantine, id)
	return h.saveDiskStateLocked()
}

// RejectQuarantine rechaza y elimina un candidato de cuarentena.
func (h *Hub) RejectQuarantine(id string) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if _, ok := h.state.Quarantine[id]; !ok {
		return fmt.Errorf("hub: candidato %q no encontrado en cuarentena", id)
	}
	delete(h.state.Quarantine, id)
	return h.saveDiskStateLocked()
}

// Consolidate ejecuta el ciclo completo:
//  1) Purga candidatos expirados por TTL.
//  2) Promueve candidatos en cuarentena que alcanzaron el quórum adaptativo efectivo.
//  3) Si hay >= quórum deltas LoRA, ejecuta validación contra h.model + L2 Clip + Cosine Filter + Trimmed Mean
//     y evalúa Golden Gatekeeper sobre el modelo YA cuantizado a INT8 (purgando deltas fallidos para evitar bloqueo).
//  4) Si hay mejoras válidas, publica un nuevo latest.bpack firmado (o candidate-vN.json offline).
func (h *Hub) Consolidate() (ConsolidateResult, error) {
	h.mu.Lock()
	defer h.mu.Unlock()

	now := h.nowFn().Unix()
	h.pruneInactiveNodesLocked(now)
	reqQuorum := h.cfg.Quorum.EffectiveQuorum(len(h.state.ActiveNodes))

	res := ConsolidateResult{
		NewVersion:      h.state.ActiveVersion,
		EffectiveQuorum: reqQuorum,
		BaseMetrics:     EvaluateGolden(h.model, h.goldenCases),
	}

	ttlSec := int64(h.cfg.QuarantineTTL.Seconds())
	for id, it := range h.state.Quarantine {
		if len(it.Voters) >= reqQuorum {
			switch it.Kind {
			case "ecu":
				res.PromotedECU++
			case "checksum":
				res.PromotedChecksums++
			case "template":
				res.PromotedTemplates++
			}
			h.promoteItemLocked(it)
			delete(h.state.Quarantine, id)
			continue
		}
		if now-it.LastSeenUnix > ttlSec {
			delete(h.state.Quarantine, id)
			res.PurgedExpired++
		}
	}

	modelUpdated := false
	candidateModel := h.model
	if len(h.state.PendingDeltas) >= reqQuorum {
		deltas := make([]*neural.LoRADelta, 0, len(h.state.PendingDeltas))
		for _, d := range h.state.PendingDeltas {
			deltas = append(deltas, d)
		}
		minBase := uint64(1)
		if h.state.ActiveVersion > 1 {
			minBase = h.state.ActiveVersion - 1
		}
		aggDW, rep, err := AggregateEffectiveDeltaW(deltas, minBase, h.state.ActiveVersion, h.cfg.TrimFraction, h.cfg.MinCosine, h.model)
		res.DeltaReport = rep
		// Limpiar siempre la ronda procesada para que deltas rechazados/envenenados no bloqueen rondas futuras
		h.state.PendingDeltas = make(map[string]*neural.LoRADelta)

		if err == nil && aggDW != nil {
			rawBase, sErr := neural.SaveBNN(h.model, neural.SaveOptions{QuantMode: neural.QuantFP32})
			if sErr == nil {
				if clone, _, lErr := neural.LoadBNN(rawBase, neural.LoadOptions{}); lErr == nil {
					if mErr := clone.MergeEffectiveDeltaW(aggDW, 0.50); mErr == nil {
						// Evaluar Gatekeeper sobre la versión cuantizada INT8 real que recibirá el cliente
						evalModel := clone
						if rawInt8, qErr := neural.SaveBNN(clone, neural.SaveOptions{QuantMode: neural.QuantInt8}); qErr == nil {
							if qClone, _, qlErr := neural.LoadBNN(rawInt8, neural.LoadOptions{}); qlErr == nil {
								evalModel = qClone
							}
						}
						candMetrics := EvaluateGolden(evalModel, h.goldenCases)
						res.CandidateMetrics = candMetrics
						if gErr := PassesGatekeeper(res.BaseMetrics, candMetrics); gErr == nil {
							candidateModel = clone
							modelUpdated = true
						}
					}
				}
			}
		}
	}

	hasChanges := modelUpdated || res.PromotedECU > 0 || res.PromotedChecksums > 0 || res.PromotedTemplates > 0
	if !hasChanges {
		_ = h.saveDiskStateLocked()
		return res, nil
	}

	nextVer := h.state.ActiveVersion + 1
	candidateModel.ModelVersion = nextVer
	h.model = candidateModel
	h.state.ActiveVersion = nextVer
	res.NewVersion = nextVer

	notes := fmt.Sprintf("auto-consolidated v%d (quorum=%d ecu=+%d cs=+%d tpl=+%d deltas=%d/%d)",
		nextVer, reqQuorum, res.PromotedECU, res.PromotedChecksums, res.PromotedTemplates,
		res.DeltaReport.AcceptedCount, res.DeltaReport.TotalReceived)

	if len(h.cfg.SignKey) == ed25519.PrivateKeySize {
		if err := h.publishSignedPackLocked(notes); err != nil {
			return res, err
		}
		res.Published = true
		res.ETag = h.state.ETag
	} else {
		candPath, err := h.writeCandidateBundleLocked(notes, res.CandidateMetrics)
		if err != nil {
			return res, err
		}
		res.CandidateWritten = candPath
	}

	_ = h.saveDiskStateLocked()
	return res, nil
}

// PublishSignedBytes permite inyectar un paquete ya firmado offline (sin TOCTOU y exigiendo versión monotónica).
func (h *Hub) PublishSignedBytes(zipBytes []byte, trustedPubs []ed25519.PublicKey) error {
	h.mu.Lock()
	defer h.mu.Unlock()

	minVer := h.state.ActiveVersion
	if len(h.latestPackBytes) > 0 {
		minVer = h.state.ActiveVersion + 1
	}
	loaded, err := binols.VerifyAndParseCompatPack(zipBytes, binols.CompatVerifyOptions{
		TrustedKeys: trustedPubs,
		MinVersion:  minVer,
		Now:         h.nowFn(),
	})
	if err != nil {
		return err
	}
	if err := h.writePackFilesLocked(zipBytes, loaded.Manifest.PackVersion); err != nil {
		return err
	}
	if loaded.Model != nil {
		h.model = loaded.Model
	}
	h.state.ActiveVersion = loaded.Manifest.PackVersion
	return h.saveDiskStateLocked()
}

func (h *Hub) publishSignedPackLocked(notes string) error {
	now := h.nowFn()
	zipBytes, _, err := binols.BuildSignedCompatPack(binols.CompatPackInput{
		PackVersion:   h.state.ActiveVersion,
		IssuedAt:      now,
		ExpiresAt:     now.Add(h.cfg.PackValidity),
		KeyID:         h.cfg.KeyID,
		Notes:         notes,
		Model:         h.model,
		QuantMode:     neural.QuantInt8,
		ECUProfiles:   h.state.ApprovedECU,
		ChecksumRules: h.state.ApprovedCS,
		MapTemplates:  h.state.ApprovedTpl,
	}, h.cfg.SignKey)
	if err != nil {
		return err
	}
	return h.writePackFilesLocked(zipBytes, h.state.ActiveVersion)
}

func (h *Hub) writePackFilesLocked(zipBytes []byte, ver uint64) error {
	sum := sha256.Sum256(zipBytes)
	etag := fmt.Sprintf(`"bpack-v%d-%s"`, ver, hex.EncodeToString(sum[:8]))

	verPath := filepath.Join(h.cfg.DataDir, "packs", fmt.Sprintf("pack-v%d.bpack", ver))
	if err := os.WriteFile(verPath, zipBytes, 0o644); err != nil {
		return err
	}
	latestPath := filepath.Join(h.cfg.DataDir, "packs", "latest.bpack")
	tmpPath := latestPath + ".tmp"
	if err := os.WriteFile(tmpPath, zipBytes, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, latestPath); err != nil {
		_ = os.Remove(latestPath)
		if err2 := os.Rename(tmpPath, latestPath); err2 != nil {
			return err2
		}
	}
	h.latestPackBytes = append([]byte(nil), zipBytes...)
	h.state.ETag = etag
	return nil
}

func (h *Hub) writeCandidateBundleLocked(notes string, metrics GoldenMetrics) (string, error) {
	bnnBytes, err := neural.SaveBNN(h.model, neural.SaveOptions{QuantMode: neural.QuantInt8})
	if err != nil {
		return "", err
	}
	bundle := CandidateBundle{
		PackVersion:    h.state.ActiveVersion,
		GeneratedUnix:  h.nowFn().Unix(),
		ModelBNNBase64: bnnBytes,
		ECUProfiles:    h.state.ApprovedECU,
		ChecksumRules:  h.state.ApprovedCS,
		MapTemplates:   h.state.ApprovedTpl,
		Metrics:        metrics,
		Notes:          notes,
	}
	data, err := json.MarshalIndent(bundle, "", "  ")
	if err != nil {
		return "", err
	}
	outPath := filepath.Join(h.cfg.DataDir, "candidates", fmt.Sprintf("candidate-v%d.json", h.state.ActiveVersion))
	if err := os.WriteFile(outPath, data, 0o600); err != nil {
		return "", err
	}
	return outPath, nil
}

func (h *Hub) recordQuarantineVoteLocked(id, kind, nodeID string, now int64, setPayload func(*QuarantineItem)) bool {
	it, ok := h.state.Quarantine[id]
	if !ok {
		if len(h.state.Quarantine) >= maxQuarantineItems {
			return false
		}
		it = &QuarantineItem{
			ID:            id,
			Kind:          kind,
			Voters:        make(map[string]int64),
			FirstSeenUnix: now,
		}
		setPayload(it)
		h.state.Quarantine[id] = it
	}
	it.Voters[nodeID] = now
	it.LastSeenUnix = now
	return true
}

func (h *Hub) promoteItemLocked(it *QuarantineItem) {
	switch it.Kind {
	case "ecu":
		if it.ECURule != nil {
			for i, existing := range h.state.ApprovedECU {
				if existing.ID == it.ECURule.ID && existing.ID != "" {
					h.state.ApprovedECU[i] = *it.ECURule
					return
				}
			}
			h.state.ApprovedECU = append(h.state.ApprovedECU, *it.ECURule)
		}
	case "checksum":
		if it.ChecksumRule != nil {
			for i, existing := range h.state.ApprovedCS {
				if existing.Nombre == it.ChecksumRule.Nombre && existing.Nombre != "" {
					h.state.ApprovedCS[i] = *it.ChecksumRule
					return
				}
			}
			h.state.ApprovedCS = append(h.state.ApprovedCS, *it.ChecksumRule)
		}
	case "template":
		if it.MapTemplate != nil {
			for i, existing := range h.state.ApprovedTpl {
				if existing.ID == it.MapTemplate.ID && existing.ID != "" {
					h.state.ApprovedTpl[i] = *it.MapTemplate
					return
				}
			}
			h.state.ApprovedTpl = append(h.state.ApprovedTpl, *it.MapTemplate)
		}
	}
}

func (h *Hub) pruneInactiveNodesLocked(now int64) {
	cutoff := now - int64((30 * 24 * time.Hour).Seconds())
	for id, ts := range h.state.ActiveNodes {
		if ts < cutoff {
			delete(h.state.ActiveNodes, id)
		}
	}
}

// --- HTTP Handlers ---

func (h *Hub) handleHealth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	h.mu.RLock()
	resp := map[string]any{
		"status":           "ok",
		"active_version":   h.state.ActiveVersion,
		"etag":             h.state.ETag,
		"active_nodes_30d": len(h.state.ActiveNodes),
		"effective_quorum": h.cfg.Quorum.EffectiveQuorum(len(h.state.ActiveNodes)),
		"quorum_mode":      h.cfg.Quorum.Mode,
		"quarantine_items": len(h.state.Quarantine),
		"pending_deltas":   len(h.state.PendingDeltas),
		"auto_sign":        len(h.cfg.SignKey) == ed25519.PrivateKeySize,
		"require_pow":      h.cfg.RequireSignedPoW,
	}
	h.mu.RUnlock()
	writeJSON(w, http.StatusOK, resp)
}

func (h *Hub) handleLatestPack(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	h.mu.RLock()
	pack := h.latestPackBytes
	etag := h.state.ETag
	h.mu.RUnlock()

	if len(pack) == 0 {
		http.Error(w, "no signed pack published yet", http.StatusNotFound)
		return
	}
	if etag != "" && strings.TrimSpace(r.Header.Get("If-None-Match")) == etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	if etag != "" {
		w.Header().Set("ETag", etag)
	}
	w.Header().Set("Cache-Control", "public, max-age=300")
	w.Header().Set("Content-Type", "application/octet-stream")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(pack)
}

func (h *Hub) handleContribute(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	ipStr := h.realClientIP(r)
	if !h.allowIP(ipStr) {
		http.Error(w, "rate limit exceeded", http.StatusTooManyRequests)
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, maxContributionBytes+1))
	if err != nil {
		http.Error(w, "bad body", http.StatusBadRequest)
		return
	}
	if len(body) > maxContributionBytes {
		http.Error(w, "payload too large", http.StatusRequestEntityTooLarge)
		return
	}
	var payload ContributionPayload
	if err := json.Unmarshal(body, &payload); err != nil {
		http.Error(w, "invalid json", http.StatusBadRequest)
		return
	}
	if !h.allowNodeForIP(ipStr, strings.TrimSpace(payload.NodeID)) {
		http.Error(w, "sybil guard: max unique node_ids per IP exceeded", http.StatusTooManyRequests)
		return
	}
	accepted, err := h.SubmitContribution(payload)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{
		"accepted":         accepted,
		"effective_quorum": h.EffectiveQuorum(),
	})
}

func (h *Hub) handleAdminQuarantine(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	writeJSON(w, http.StatusOK, h.ListQuarantine())
}

func (h *Hub) handleAdminApprove(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req); err != nil || req.ID == "" {
		http.Error(w, "id required", http.StatusBadRequest)
		return
	}
	if err := h.ApproveQuarantine(req.ID); err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"approved": req.ID})
}

func (h *Hub) handleAdminReject(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req); err != nil || req.ID == "" {
		http.Error(w, "id required", http.StatusBadRequest)
		return
	}
	if err := h.RejectQuarantine(req.ID); err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"rejected": req.ID})
}

func (h *Hub) handleAdminConsolidate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	res, err := h.Consolidate()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (h *Hub) requireAdmin(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h.cfg.AdminToken != "" {
			auth := r.Header.Get("Authorization")
			const prefix = "Bearer "
			if strings.HasPrefix(auth, prefix) {
				got := auth[len(prefix):]
				if subtle.ConstantTimeCompare([]byte(got), []byte(h.cfg.AdminToken)) == 1 {
					next(w, r)
					return
				}
			}
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		if !h.cfg.AllowInsecureLoopbackAdmin {
			http.Error(w, "admin token required", http.StatusForbidden)
			return
		}
		// Solo si se habilitó explícitamente AllowInsecureLoopbackAdmin y la IP real (descontando proxy) es loopback.
		ip := net.ParseIP(h.realClientIP(r))
		if ip == nil || !ip.IsLoopback() {
			http.Error(w, "admin endpoints restricted to loopback", http.StatusForbidden)
			return
		}
		next(w, r)
	}
}

func (h *Hub) allowIP(ip string) bool {
	h.rateMu.Lock()
	defer h.rateMu.Unlock()
	now := h.nowFn().Unix()
	cutoff := now - 60

	if len(h.rates) > 2048 {
		for k, timestamps := range h.rates {
			if len(timestamps) == 0 || timestamps[len(timestamps)-1] < cutoff {
				delete(h.rates, k)
			}
		}
	}

	hist := h.rates[ip]
	kept := hist[:0]
	for _, ts := range hist {
		if ts >= cutoff {
			kept = append(kept, ts)
		}
	}
	if len(kept) == 0 {
		delete(h.rates, ip)
	}
	if len(kept) >= maxRatePerMinute {
		h.rates[ip] = kept
		return false
	}
	h.rates[ip] = append(kept, now)
	return true
}

func (h *Hub) allowNodeForIP(ipStr, nodeID string) bool {
	if nodeID == "" {
		return true
	}
	limit := h.cfg.MaxNodesPerIP
	if limit <= 0 {
		ip := net.ParseIP(ipStr)
		if ip != nil && ip.IsLoopback() {
			return true // tests locales directos sobre 127.0.0.1 sin TrustedProxy
		}
		limit = 3
	}

	h.rateMu.Lock()
	defer h.rateMu.Unlock()
	now := h.nowFn().Unix()
	cutoff := now - 3600 // ventana anti-Sybil de 1 hora por IP

	if len(h.ipNodes) > 4096 {
		for k, b := range h.ipNodes {
			for n, ts := range b.nodes {
				if ts < cutoff {
					delete(b.nodes, n)
				}
			}
			if len(b.nodes) == 0 {
				delete(h.ipNodes, k)
			}
		}
	}

	b, ok := h.ipNodes[ipStr]
	if !ok {
		b = &ipNodeBucket{nodes: make(map[string]int64)}
		h.ipNodes[ipStr] = b
	}
	for n, ts := range b.nodes {
		if ts < cutoff {
			delete(b.nodes, n)
		}
	}
	if _, exists := b.nodes[nodeID]; exists {
		b.nodes[nodeID] = now
		return true
	}
	if len(b.nodes) >= limit {
		return false
	}
	b.nodes[nodeID] = now
	return true
}

func (h *Hub) isTrustedProxy(remoteIP net.IP) bool {
	if remoteIP == nil {
		return false
	}
	for _, tip := range h.trustedIPs {
		if tip.Equal(remoteIP) {
			return true
		}
	}
	for _, cidr := range h.trustedNets {
		if cidr.Contains(remoteIP) {
			return true
		}
	}
	return false
}

func (h *Hub) realClientIP(r *http.Request) string {
	rawHost := strings.TrimSpace(r.RemoteAddr)
	if host, _, err := net.SplitHostPort(rawHost); err == nil {
		rawHost = host
	}
	remoteIP := net.ParseIP(rawHost)
	if h.isTrustedProxy(remoteIP) {
		if cf := strings.TrimSpace(r.Header.Get("CF-Connecting-IP")); cf != "" {
			if ip := net.ParseIP(cf); ip != nil {
				return ip.String()
			}
		}
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			parts := strings.Split(xff, ",")
			// Recorrer de derecha a izquierda descartando saltos de proxies confiables
			for i := len(parts) - 1; i >= 0; i-- {
				cand := strings.TrimSpace(parts[i])
				ip := net.ParseIP(cand)
				if ip == nil {
					continue
				}
				if !h.isTrustedProxy(ip) {
					return ip.String()
				}
			}
		}
	}
	return rawHost
}

func (h *Hub) loadDiskStateLocked() error {
	b, err := os.ReadFile(filepath.Join(h.cfg.DataDir, "packs", "state.json"))
	if err != nil {
		return err
	}
	var st hubDiskState
	if err := json.Unmarshal(b, &st); err != nil {
		return err
	}
	if st.ActiveNodes == nil {
		st.ActiveNodes = make(map[string]int64)
	}
	if st.Quarantine == nil {
		st.Quarantine = make(map[string]*QuarantineItem)
	}
	if st.PendingDeltas == nil {
		st.PendingDeltas = make(map[string]*neural.LoRADelta)
	}
	if st.ActiveVersion == 0 {
		st.ActiveVersion = 1
	}
	h.state = st
	return nil
}

func (h *Hub) saveDiskStateLocked() error {
	b, err := json.MarshalIndent(h.state, "", "  ")
	if err != nil {
		return err
	}
	dst := filepath.Join(h.cfg.DataDir, "packs", "state.json")
	tmp := dst + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, dst); err != nil {
		_ = os.Remove(dst)
		return os.Rename(tmp, dst)
	}
	return nil
}

func canonicalKey(kind string, v any) string {
	b, _ := json.Marshal(v)
	sum := sha256.Sum256(append([]byte(kind+":"), bytes.ToLower(b)...))
	return kind + "-" + hex.EncodeToString(sum[:16])
}

func quarantineLabel(it *QuarantineItem) string {
	switch it.Kind {
	case "ecu":
		if it.ECURule != nil {
			return it.ECURule.Fabricante + " " + it.ECURule.Familia
		}
	case "checksum":
		if it.ChecksumRule != nil {
			return it.ChecksumRule.Nombre
		}
	case "template":
		if it.MapTemplate != nil {
			return it.MapTemplate.ECUFamily + " / " + it.MapTemplate.Nombre
		}
	}
	return it.ID
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
