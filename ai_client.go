// Pure-Go AI Agent Provider Client (zero external deps, CGO_ENABLED=0, strictly opt-in):
//   - Local free offline providers : Ollama, LM Studio, llama-server (loopback http://127.0.0.1)
//   - Cloud free-tier / BYOK       : Google Gemini (AI Studio), Groq, OpenRouter (:free), DeepSeek,
//                                    OpenAI, Anthropic, or any custom OpenAI-compatible endpoint
//   - Zero network access unless Enabled == true; enforces HTTPS for remote endpoints
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package binols

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const (
	maxAIResponseBytes    = 2 * 1024 * 1024 // 2 MiB hard limit
	defaultAITimeout      = 60 * time.Second
	defaultLocalAITimeout = 180 * time.Second // motores locales (Ollama/LM Studio) pueden tardar al cargar VRAM en frío
)

// AIProviderID identifica un preset de proveedor soportado por el agente IA.
type AIProviderID string

const (
	AIProviderOllama      AIProviderID = "ollama"
	AIProviderLMStudio    AIProviderID = "lmstudio"
	AIProviderLlamaServer AIProviderID = "llama-server"
	AIProviderGemini      AIProviderID = "gemini"
	AIProviderGroq        AIProviderID = "groq"
	AIProviderOpenRouter  AIProviderID = "openrouter"
	AIProviderOpenAI      AIProviderID = "openai"
	AIProviderDeepSeek    AIProviderID = "deepseek"
	AIProviderAnthropic   AIProviderID = "anthropic"
	AIProviderCustom      AIProviderID = "custom"
)

// AIMode controla qué permisos tiene el agente IA sobre el proyecto abierto.
type AIMode string

const (
	// AIModeReadOnly solo analiza, explica y recomienda; rechaza cualquier propuesta de escritura.
	AIModeReadOnly AIMode = "readonly"
	// AIModePropose permite generar propuestas estructuradas sobre DAMOS y .bin que SIEMPRE requieren confirmación humana.
	AIModePropose AIMode = "propose"
)

// AIProviderPreset describe los valores por defecto de cada proveedor.
type AIProviderPreset struct {
	ID            AIProviderID `json:"id"`
	Label         string       `json:"label"`
	BaseURL       string       `json:"base_url"`
	DefaultModel  string       `json:"default_model"`
	RequiresKey   bool         `json:"requires_key"`
	LocalOffline  bool         `json:"local_offline"`
	FreeTier      bool         `json:"free_tier"`
	WireProtocol  string       `json:"wire_protocol"` // "openai" | "anthropic"
}

// AIProviderPresets devuelve el catálogo oficial de presets (locales gratis + cloud gratis/BYOK).
func AIProviderPresets() []AIProviderPreset {
	return []AIProviderPreset{
		{ID: AIProviderOllama, Label: "Ollama (Local Offline Free)", BaseURL: "http://127.0.0.1:11434/v1", DefaultModel: "qwen2.5:7b", RequiresKey: false, LocalOffline: true, FreeTier: true, WireProtocol: "openai"},
		{ID: AIProviderLMStudio, Label: "LM Studio (Local Offline Free)", BaseURL: "http://127.0.0.1:1234/v1", DefaultModel: "local-model", RequiresKey: false, LocalOffline: true, FreeTier: true, WireProtocol: "openai"},
		{ID: AIProviderLlamaServer, Label: "llama.cpp server (Local Offline Free)", BaseURL: "http://127.0.0.1:8080/v1", DefaultModel: "local-model", RequiresKey: false, LocalOffline: true, FreeTier: true, WireProtocol: "openai"},
		{ID: AIProviderGemini, Label: "Google Gemini (AI Studio Free/BYOK)", BaseURL: "https://generativelanguage.googleapis.com/v1beta/openai", DefaultModel: "gemini-3.6-flash", RequiresKey: true, LocalOffline: false, FreeTier: true, WireProtocol: "openai"},
		{ID: AIProviderGroq, Label: "Groq (Free Tier / BYOK)", BaseURL: "https://api.groq.com/openai/v1", DefaultModel: "llama-3.3-70b-versatile", RequiresKey: true, LocalOffline: false, FreeTier: true, WireProtocol: "openai"},
		{ID: AIProviderOpenRouter, Label: "OpenRouter (:free / BYOK)", BaseURL: "https://openrouter.ai/api/v1", DefaultModel: "openrouter/free", RequiresKey: true, LocalOffline: false, FreeTier: true, WireProtocol: "openai"},
		{ID: AIProviderOpenAI, Label: "OpenAI (BYOK)", BaseURL: "https://api.openai.com/v1", DefaultModel: "gpt-4.1-mini", RequiresKey: true, LocalOffline: false, FreeTier: false, WireProtocol: "openai"},
		{ID: AIProviderDeepSeek, Label: "DeepSeek (BYOK)", BaseURL: "https://api.deepseek.com/v1", DefaultModel: "deepseek-chat", RequiresKey: true, LocalOffline: false, FreeTier: false, WireProtocol: "openai"},
		{ID: AIProviderAnthropic, Label: "Anthropic Claude (BYOK)", BaseURL: "https://api.anthropic.com/v1", DefaultModel: "claude-sonnet-5-5", RequiresKey: true, LocalOffline: false, FreeTier: false, WireProtocol: "anthropic"},
		{ID: AIProviderCustom, Label: "Custom OpenAI-Compatible Endpoint", BaseURL: "http://127.0.0.1:11434/v1", DefaultModel: "default", RequiresKey: false, LocalOffline: false, FreeTier: false, WireProtocol: "openai"},
	}
}

// FindAIProviderPreset busca un preset por su ID.
func FindAIProviderPreset(id AIProviderID) (AIProviderPreset, bool) {
	for _, p := range AIProviderPresets() {
		if p.ID == id {
			return p, true
		}
	}
	return AIProviderPreset{}, false
}

// AIProviderTier devuelve el grupo simple del proveedor ("local", "free" o "paid").
func AIProviderTier(id AIProviderID) string {
	p, ok := FindAIProviderPreset(id)
	if !ok {
		return "paid"
	}
	if p.LocalOffline {
		return "local"
	}
	if p.FreeTier {
		return "free"
	}
	return "paid"
}

// AIProviderPresetsByTier filtra los proveedores por categoría ("local", "free" o "paid").
func AIProviderPresetsByTier(tier string) []AIProviderPreset {
	t := strings.ToLower(strings.TrimSpace(tier))
	var out []AIProviderPreset
	for _, p := range AIProviderPresets() {
		if AIProviderTier(p.ID) == t {
			out = append(out, p)
		}
	}
	return out
}

// AIConfig contiene la configuración activa del agente IA (en memoria; en disco las APIKeys van cifradas con DPAPI).
type AIConfig struct {
	Enabled        bool                    `json:"enabled"`
	Provider       AIProviderID            `json:"provider"`
	Mode           AIMode                  `json:"mode"`
	BaseURL        string                  `json:"base_url"`
	Model          string                  `json:"model"`
	APIKey         string                  `json:"-"` // NUNCA se serializa en claro a JSON
	ProviderKeys   map[AIProviderID]string `json:"-"` // Claves aisladas por proveedor (cifradas por separado en DPAPI)
	ProviderModels map[AIProviderID]string `json:"provider_models,omitempty"`
	CustomBaseURL  string                  `json:"custom_base_url,omitempty"`
	MaxDeltaPct    float64                 `json:"max_delta_pct"` // umbral de alerta de riesgo (default 15.0%)
	Temperature    float64                 `json:"temperature"`   // default 0.2 (precisión técnica)
	MaxTokens      int                     `json:"max_tokens"`    // default 3072
	Timeout        time.Duration           `json:"-"`
	HTTPClient     *http.Client            `json:"-"`
}

// EffectiveAPIKey devuelve la API key asignada al proveedor indicado sin mezclar claves entre proveedores.
func (cfg AIConfig) EffectiveAPIKey(id AIProviderID) string {
	if id == "" {
		id = cfg.Provider
	}
	if cfg.ProviderKeys != nil {
		if k := strings.TrimSpace(cfg.ProviderKeys[id]); k != "" {
			return k
		}
	}
	if id == cfg.Provider {
		return strings.TrimSpace(cfg.APIKey)
	}
	return ""
}

// SetProviderAPIKey guarda (o limpia si vacía) la API key de un proveedor concreto sin tocar los demás.
func (cfg *AIConfig) SetProviderAPIKey(id AIProviderID, key string) {
	if cfg == nil {
		return
	}
	if id == "" {
		id = cfg.Provider
	}
	k := strings.TrimSpace(key)
	if cfg.ProviderKeys == nil {
		cfg.ProviderKeys = make(map[AIProviderID]string)
	}
	if k == "" {
		delete(cfg.ProviderKeys, id)
	} else {
		cfg.ProviderKeys[id] = k
	}
	if id == cfg.Provider {
		cfg.APIKey = k
	}
}

// SwitchProvider cambia al proveedor target preservando las API keys, modelos y URL custom de cada proveedor.
func (cfg *AIConfig) SwitchProvider(target AIProviderID) {
	if cfg == nil || target == "" {
		return
	}
	prev := cfg.Provider
	if prev != "" {
		if cfg.ProviderModels == nil {
			cfg.ProviderModels = make(map[AIProviderID]string)
		}
		if m := strings.TrimSpace(cfg.Model); m != "" {
			cfg.ProviderModels[prev] = m
		}
		if prev == AIProviderCustom && strings.TrimSpace(cfg.BaseURL) != "" {
			cfg.CustomBaseURL = strings.TrimSpace(cfg.BaseURL)
		}
		if k := strings.TrimSpace(cfg.APIKey); k != "" {
			if cfg.ProviderKeys == nil {
				cfg.ProviderKeys = make(map[AIProviderID]string)
			}
			if _, exists := cfg.ProviderKeys[prev]; !exists {
				cfg.ProviderKeys[prev] = k
			}
		}
	}

	cfg.Provider = target
	cfg.APIKey = ""
	p, ok := FindAIProviderPreset(target)
	if target == AIProviderCustom {
		if strings.TrimSpace(cfg.CustomBaseURL) != "" {
			cfg.BaseURL = strings.TrimSpace(cfg.CustomBaseURL)
		} else if ok {
			cfg.BaseURL = p.BaseURL
		}
	} else if ok {
		cfg.BaseURL = p.BaseURL
	}

	savedModel := ""
	if cfg.ProviderModels != nil {
		savedModel = strings.TrimSpace(cfg.ProviderModels[target])
	}
	if savedModel != "" {
		cfg.Model = savedModel
	} else if ok {
		cfg.Model = p.DefaultModel
	}
	cfg.APIKey = cfg.EffectiveAPIKey(target)
}

// Clases estructuradas de error de proveedor cloud para diagnóstico claro en GUI y CLI.
const (
	AIErrAuth       = "auth"
	AIErrQuota      = "quota"
	AIErrModel      = "model"
	AIErrRateLimit  = "rate_limit"
	AIErrBadRequest = "bad_request"
	AIErrServer     = "server"
)

// AIProviderError describe un fallo HTTP de un proveedor cloud con causa clasificada y libre de secretos.
type AIProviderError struct {
	Kind       string
	StatusCode int
	Provider   AIProviderID
	Message    string
}

func (e *AIProviderError) Error() string {
	if e == nil {
		return ""
	}
	prov := string(e.Provider)
	if p, ok := FindAIProviderPreset(e.Provider); ok {
		prov = p.Label
	}
	if e.Message != "" {
		return fmt.Sprintf("ai: %s HTTP %d (%s): %s", prov, e.StatusCode, e.Kind, e.Message)
	}
	return fmt.Sprintf("ai: %s HTTP %d (%s)", prov, e.StatusCode, e.Kind)
}

// DefaultAIConfig devuelve la configuración segura por defecto (desactivada y solo lectura).
func DefaultAIConfig() AIConfig {
	p, _ := FindAIProviderPreset(AIProviderOllama)
	return AIConfig{
		Enabled:     false,
		Provider:    AIProviderOllama,
		Mode:        AIModeReadOnly,
		BaseURL:     p.BaseURL,
		Model:       p.DefaultModel,
		MaxDeltaPct: 15.0,
		Temperature: 0.2,
		MaxTokens:   3072,
		Timeout:     defaultAITimeout,
	}
}

// AIChatMessage representa un mensaje estándar system/user/assistant.
type AIChatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// AICompletionResponse encapsula la respuesta textual y metadatos de uso del proveedor.
type AICompletionResponse struct {
	Content          string `json:"content"`
	Model            string `json:"model"`
	PromptTokens     int    `json:"prompt_tokens,omitempty"`
	CompletionTokens int    `json:"completion_tokens,omitempty"`
}

// AIClient ejecuta llamadas opt-in a cualquier proveedor local o cloud configurado por el usuario.
type AIClient struct {
	cfg AIConfig
}

// NewAIClient valida la configuración y crea un cliente listo para operar.
func NewAIClient(cfg AIConfig) (*AIClient, error) {
	if preset, ok := FindAIProviderPreset(cfg.Provider); ok {
		if strings.TrimSpace(cfg.BaseURL) == "" {
			cfg.BaseURL = preset.BaseURL
		}
		if strings.TrimSpace(cfg.Model) == "" {
			cfg.Model = preset.DefaultModel
		}
	}
	cfg.APIKey = cfg.EffectiveAPIKey(cfg.Provider)
	if cfg.Mode == "" {
		cfg.Mode = AIModeReadOnly
	}
	if cfg.MaxDeltaPct <= 0 {
		cfg.MaxDeltaPct = 15.0
	}
	if cfg.MaxTokens < 2048 {
		cfg.MaxTokens = 3072
	}
	if cfg.Timeout <= 0 {
		if preset, ok := FindAIProviderPreset(cfg.Provider); ok && preset.LocalOffline {
			cfg.Timeout = defaultLocalAITimeout
		} else {
			cfg.Timeout = defaultAITimeout
		}
	}
	return &AIClient{cfg: cfg}, nil
}

// Config devuelve una copia de la configuración efectiva (sin exponer secretos en logs).
func (c *AIClient) Config() AIConfig {
	return c.cfg
}

// Complete envía un único turno al proveedor configurado respetando opt-in, TLS/loopback y cancelación.
func (c *AIClient) Complete(ctx context.Context, systemPrompt, userPrompt string, forceJSON bool) (AICompletionResponse, error) {
	return c.CompleteMessages(ctx, systemPrompt, []AIChatMessage{{Role: "user", Content: userPrompt}}, forceJSON)
}

// CompleteMessages envía una conversación multi-turno (historial + turno actual) al proveedor configurado.
func (c *AIClient) CompleteMessages(ctx context.Context, systemPrompt string, messages []AIChatMessage, forceJSON bool) (AICompletionResponse, error) {
	if !c.cfg.Enabled {
		return AICompletionResponse{}, errors.New("ai: asistente IA desactivado (opt-in requerido)")
	}
	if err := validateCompatURL(c.cfg.BaseURL); err != nil {
		return AICompletionResponse{}, fmt.Errorf("ai: URL de proveedor rechazada: %w", err)
	}
	if strings.TrimSpace(c.cfg.Model) == "" {
		return AICompletionResponse{}, errors.New("ai: falta especificar el nombre del modelo")
	}
	if preset, ok := FindAIProviderPreset(c.cfg.Provider); ok && preset.RequiresKey && strings.TrimSpace(c.cfg.APIKey) == "" {
		return AICompletionResponse{}, fmt.Errorf("ai: el proveedor %s requiere API key personal (BYOK)", preset.Label)
	}
	cleanMsgs := make([]AIChatMessage, 0, len(messages))
	for _, m := range messages {
		role := strings.ToLower(strings.TrimSpace(m.Role))
		if role != "user" && role != "assistant" {
			continue
		}
		if strings.TrimSpace(m.Content) == "" {
			continue
		}
		cleanMsgs = append(cleanMsgs, AIChatMessage{Role: role, Content: m.Content})
	}
	if len(cleanMsgs) == 0 {
		return AICompletionResponse{}, errors.New("ai: no hay mensajes para enviar")
	}

	proto := "openai"
	if preset, ok := FindAIProviderPreset(c.cfg.Provider); ok && preset.WireProtocol != "" {
		proto = preset.WireProtocol
	}
	if proto == "anthropic" {
		return c.completeAnthropic(ctx, systemPrompt, cleanMsgs)
	}
	if c.cfg.Provider == AIProviderOllama {
		if resp, fallback, err := c.completeOllamaNative(ctx, systemPrompt, cleanMsgs, forceJSON); !fallback {
			return resp, err
		}
	}
	return c.completeOpenAICompat(ctx, systemPrompt, cleanMsgs, forceJSON)
}

// completeOllamaNative usa el endpoint nativo /api/chat de Ollama con think=false y num_ctx=8192
// para evitar que modelos de razonamiento (p. ej. qwen3.5 / deepseek-r1) o variantes -ctx64k
// agoten VRAM o excedan el timeout esperando cabeceras. Si el servidor devuelve 404 (proxy OpenAI),
// indica fallback=true para usar /v1/chat/completions sin fallo.
func (c *AIClient) completeOllamaNative(ctx context.Context, systemPrompt string, messages []AIChatMessage, forceJSON bool) (AICompletionResponse, bool, error) {
	base := strings.TrimRight(strings.TrimSpace(c.cfg.BaseURL), "/")
	if strings.HasSuffix(strings.ToLower(base), "/v1") {
		base = base[:len(base)-3]
	}
	endpoint := base + "/api/chat"

	allMsgs := make([]AIChatMessage, 0, len(messages)+1)
	if strings.TrimSpace(systemPrompt) != "" {
		allMsgs = append(allMsgs, AIChatMessage{Role: "system", Content: systemPrompt})
	}
	allMsgs = append(allMsgs, messages...)

	doCall := func(includeThink bool) (AICompletionResponse, int, string, error) {
		reqBody := map[string]any{
			"model":      c.cfg.Model,
			"stream":     false,
			"messages":   allMsgs,
			"keep_alive": "10m",
			"options": map[string]any{
				"num_ctx":     8192,
				"temperature": c.cfg.Temperature,
				"num_predict": c.cfg.MaxTokens,
			},
		}
		if includeThink {
			reqBody["think"] = false
		}
		if forceJSON {
			reqBody["format"] = "json"
		}
		rawReq, err := json.Marshal(reqBody)
		if err != nil {
			return AICompletionResponse{}, 0, "", err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(rawReq))
		if err != nil {
			return AICompletionResponse{}, 0, "", err
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("User-Agent", "Binols-AIAgent/7.2")
		if strings.TrimSpace(c.cfg.APIKey) != "" {
			req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(c.cfg.APIKey))
		}
		resp, err := c.httpClient().Do(req)
		if err != nil {
			return AICompletionResponse{}, 0, "", fmt.Errorf("ai: error de conexión Ollama: %w", err)
		}
		defer resp.Body.Close()

		body, err := io.ReadAll(io.LimitReader(resp.Body, maxAIResponseBytes+1))
		if err != nil {
			return AICompletionResponse{}, resp.StatusCode, "", err
		}
		if len(body) > maxAIResponseBytes {
			return AICompletionResponse{}, resp.StatusCode, "", errors.New("ai: respuesta excede el límite seguro de 2 MiB")
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			msg := strings.TrimSpace(string(body))
			if len(msg) > 240 {
				msg = msg[:240] + "..."
			}
			return AICompletionResponse{}, resp.StatusCode, msg, fmt.Errorf("ai: HTTP %d: %s", resp.StatusCode, msg)
		}
		var parsed struct {
			Model   string `json:"model"`
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
			PromptEvalCount int `json:"prompt_eval_count"`
			EvalCount       int `json:"eval_count"`
		}
		if err := json.Unmarshal(body, &parsed); err != nil {
			return AICompletionResponse{}, resp.StatusCode, "", fmt.Errorf("ai: respuesta JSON inválida de Ollama: %w", err)
		}
		if strings.TrimSpace(parsed.Message.Content) == "" {
			return AICompletionResponse{}, resp.StatusCode, "", errors.New("ai: Ollama devolvió una respuesta vacía")
		}
		return AICompletionResponse{
			Content:          strings.TrimSpace(parsed.Message.Content),
			Model:            parsed.Model,
			PromptTokens:     parsed.PromptEvalCount,
			CompletionTokens: parsed.EvalCount,
		}, resp.StatusCode, "", nil
	}

	res, status, msg, err := doCall(true)
	if err == nil {
		return res, false, nil
	}
	// Si el servidor no expone /api/chat (p. ej. proxy OpenAI-compatible o test mock), caer a /v1/chat/completions
	if status == http.StatusNotFound || status == http.StatusMethodNotAllowed {
		return AICompletionResponse{}, true, nil
	}
	// Compatibilidad con versiones antiguas de Ollama que no soportan el campo "think"
	if status == http.StatusBadRequest && strings.Contains(strings.ToLower(msg), "think") {
		res2, _, _, err2 := doCall(false)
		return res2, false, err2
	}
	return AICompletionResponse{}, false, err
}

func (c *AIClient) httpClient() *http.Client {
	if c.cfg.HTTPClient != nil {
		return c.cfg.HTTPClient
	}
	return &http.Client{Timeout: c.cfg.Timeout}
}

func isOpenAIReasoningModel(provider AIProviderID, model string) bool {
	m := strings.ToLower(strings.TrimSpace(model))
	if idx := strings.LastIndex(m, "/"); idx >= 0 {
		m = m[idx+1:]
	}
	if provider != AIProviderOpenAI && provider != AIProviderCustom {
		return false
	}
	for _, pref := range []string{"o1", "o3", "o4", "gpt-5"} {
		if m == pref || strings.HasPrefix(m, pref+"-") || strings.HasPrefix(m, pref+".") {
			return true
		}
	}
	return false
}

func isDeepSeekReasoner(provider AIProviderID, model string) bool {
	m := strings.ToLower(strings.TrimSpace(model))
	return provider == AIProviderDeepSeek && (strings.Contains(m, "reasoner") || strings.Contains(m, "deepseek-r1"))
}

func extractAPIErrorMessage(body []byte, apiKey string) string {
	type errObj struct {
		Error struct {
			Message string `json:"message"`
			Type    string `json:"type"`
			Status  string `json:"status"`
		} `json:"error"`
		Message string `json:"message"`
		Detail  string `json:"detail"`
	}
	msg := ""
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) > 0 && trimmed[0] == '[' {
		// Google Gemini OpenAI-compat devuelve errores como array: [{"error":{"message":"..."}}]
		var arr []errObj
		if json.Unmarshal(trimmed, &arr) == nil && len(arr) > 0 {
			msg = strings.TrimSpace(arr[0].Error.Message)
			if msg == "" {
				msg = strings.TrimSpace(arr[0].Message)
			}
		}
	} else if len(trimmed) > 0 && trimmed[0] == '{' {
		var obj errObj
		if json.Unmarshal(trimmed, &obj) == nil {
			msg = strings.TrimSpace(obj.Error.Message)
			if msg == "" {
				msg = strings.TrimSpace(obj.Message)
			}
			if msg == "" {
				msg = strings.TrimSpace(obj.Detail)
			}
		}
	}
	if msg == "" {
		msg = strings.TrimSpace(string(trimmed))
	}
	msg = strings.ReplaceAll(strings.ReplaceAll(msg, "\r", " "), "\n", " ")
	if k := strings.TrimSpace(apiKey); len(k) >= 6 {
		msg = strings.ReplaceAll(msg, k, "[REDACTED]")
	}
	if len(msg) > 260 {
		msg = msg[:260] + "..."
	}
	return msg
}

func classifyAIHTTPError(provider AIProviderID, status int, body []byte, apiKey string) *AIProviderError {
	msg := extractAPIErrorMessage(body, apiKey)
	low := strings.ToLower(msg)
	kind := AIErrServer
	switch {
	case status == http.StatusUnauthorized || status == http.StatusForbidden ||
		strings.Contains(low, "api key not valid") || strings.Contains(low, "valid api key") ||
		strings.Contains(low, "invalid api key") || strings.Contains(low, "invalid_api_key") ||
		strings.Contains(low, "authentication") || strings.Contains(low, "incorrect api key"):
		kind = AIErrAuth
	case status == http.StatusPaymentRequired ||
		strings.Contains(low, "insufficient_quota") || strings.Contains(low, "insufficient balance") ||
		strings.Contains(low, "credit balance") || strings.Contains(low, "billing") ||
		strings.Contains(low, "exceeded your current quota"):
		kind = AIErrQuota
	case status == http.StatusNotFound ||
		strings.Contains(low, "model_not_found") || strings.Contains(low, "does not exist") ||
		strings.Contains(low, "decommissioned") || strings.Contains(low, "not found"):
		kind = AIErrModel
	case status == http.StatusTooManyRequests ||
		strings.Contains(low, "rate limit") || strings.Contains(low, "rate_limit") ||
		strings.Contains(low, "resource_exhausted") || strings.Contains(low, "too many requests"):
		kind = AIErrRateLimit
	case status >= 400 && status < 500:
		kind = AIErrBadRequest
	default:
		kind = AIErrServer
	}
	return &AIProviderError{
		Kind:       kind,
		StatusCode: status,
		Provider:   provider,
		Message:    msg,
	}
}

func (c *AIClient) completeOpenAICompat(ctx context.Context, systemPrompt string, messages []AIChatMessage, forceJSON bool) (AICompletionResponse, error) {
	endpoint := strings.TrimRight(c.cfg.BaseURL, "/") + "/chat/completions"
	allMsgs := make([]AIChatMessage, 0, len(messages)+1)
	if strings.TrimSpace(systemPrompt) != "" {
		allMsgs = append(allMsgs, AIChatMessage{Role: "system", Content: systemPrompt})
	}
	allMsgs = append(allMsgs, messages...)

	useMaxCompletion := isOpenAIReasoningModel(c.cfg.Provider, c.cfg.Model)
	sendTemp := !useMaxCompletion && !isDeepSeekReasoner(c.cfg.Provider, c.cfg.Model)
	sendJSONFmt := forceJSON && c.cfg.Provider != AIProviderOllama && !isDeepSeekReasoner(c.cfg.Provider, c.cfg.Model)

	doReq := func(useMaxComp, withTemp, withJSONFmt bool) (AICompletionResponse, int, []byte, error) {
		maxTok := c.cfg.MaxTokens
		if useMaxComp && maxTok < 4096 {
			maxTok = 4096 // reasoning models comparten presupuesto entre pensamiento y salida visible
		}
		reqBody := map[string]any{
			"model":    c.cfg.Model,
			"messages": allMsgs,
		}
		if useMaxComp {
			reqBody["max_completion_tokens"] = maxTok
		} else {
			reqBody["max_tokens"] = maxTok
		}
		if withTemp {
			reqBody["temperature"] = c.cfg.Temperature
		}
		if withJSONFmt {
			reqBody["response_format"] = map[string]string{"type": "json_object"}
		}

		rawReq, err := json.Marshal(reqBody)
		if err != nil {
			return AICompletionResponse{}, 0, nil, err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(rawReq))
		if err != nil {
			return AICompletionResponse{}, 0, nil, err
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("User-Agent", "Binols-AIAgent/7.2")
		if strings.TrimSpace(c.cfg.APIKey) != "" {
			req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(c.cfg.APIKey))
		}
		if c.cfg.Provider == AIProviderOpenRouter {
			req.Header.Set("HTTP-Referer", "https://github.com/gm0230199-design/BinECU")
			req.Header.Set("X-Title", "Binols ECU Calibration Editor")
		}

		resp, err := c.httpClient().Do(req)
		if err != nil {
			return AICompletionResponse{}, 0, nil, fmt.Errorf("ai: error de conexión: %w", err)
		}
		defer resp.Body.Close()

		body, err := io.ReadAll(io.LimitReader(resp.Body, maxAIResponseBytes+1))
		if err != nil {
			return AICompletionResponse{}, resp.StatusCode, nil, err
		}
		if len(body) > maxAIResponseBytes {
			return AICompletionResponse{}, resp.StatusCode, nil, errors.New("ai: respuesta excede el límite seguro de 2 MiB")
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return AICompletionResponse{}, resp.StatusCode, body, classifyAIHTTPError(c.cfg.Provider, resp.StatusCode, body, c.cfg.APIKey)
		}

		var parsed struct {
			Model   string `json:"model"`
			Choices []struct {
				Message struct {
					Content          string `json:"content"`
					ReasoningContent string `json:"reasoning_content"`
				} `json:"message"`
			} `json:"choices"`
			Usage struct {
				PromptTokens     int `json:"prompt_tokens"`
				CompletionTokens int `json:"completion_tokens"`
			} `json:"usage"`
		}
		if err := json.Unmarshal(body, &parsed); err != nil {
			return AICompletionResponse{}, resp.StatusCode, body, fmt.Errorf("ai: respuesta JSON inválida: %w", err)
		}
		if len(parsed.Choices) == 0 {
			return AICompletionResponse{}, resp.StatusCode, body, errors.New("ai: el proveedor devolvió 0 opciones")
		}
		content := strings.TrimSpace(parsed.Choices[0].Message.Content)
		if content == "" {
			content = strings.TrimSpace(parsed.Choices[0].Message.ReasoningContent)
		}
		if content == "" {
			return AICompletionResponse{}, resp.StatusCode, body, errors.New("ai: el proveedor devolvió una respuesta vacía")
		}
		return AICompletionResponse{
			Content:          content,
			Model:            parsed.Model,
			PromptTokens:     parsed.Usage.PromptTokens,
			CompletionTokens: parsed.Usage.CompletionTokens,
		}, resp.StatusCode, body, nil
	}

	res, status, rawErrBody, err := doReq(useMaxCompletion, sendTemp, sendJSONFmt)
	if err == nil {
		return res, nil
	}
	// Reintento automático 1 sola vez ante HTTP 400/422 por parámetros no soportados
	// (ej. response_format json_object en modelos :free de OpenRouter/Groq, temperature/max_tokens en modelos reasoning).
	var pErr *AIProviderError
	if errors.As(err, &pErr) && pErr.Kind == AIErrBadRequest && (status == http.StatusBadRequest || status == http.StatusUnprocessableEntity) {
		low := strings.ToLower(extractAPIErrorMessage(rawErrBody, c.cfg.APIKey))
		nextMaxComp, nextTemp, nextJSON := useMaxCompletion, sendTemp, sendJSONFmt
		changed := false
		if nextJSON && (strings.Contains(low, "response_format") || strings.Contains(low, "json_object") || strings.Contains(low, "json_validate") || strings.Contains(low, "json mode")) {
			nextJSON = false
			changed = true
		}
		if nextTemp && strings.Contains(low, "temperature") {
			nextTemp = false
			changed = true
		}
		if !nextMaxComp && strings.Contains(low, "max_completion_tokens") {
			nextMaxComp = true
			nextTemp = false
			changed = true
		} else if nextMaxComp && strings.Contains(low, "max_completion_tokens") {
			nextMaxComp = false
			changed = true
		}
		if !changed && nextJSON && (strings.Contains(low, "unsupported") || strings.Contains(low, "not supported") || strings.Contains(low, "invalid")) {
			nextJSON = false
			changed = true
		}
		if changed {
			res2, _, _, err2 := doReq(nextMaxComp, nextTemp, nextJSON)
			return res2, err2
		}
	}
	return AICompletionResponse{}, err
}

func (c *AIClient) completeAnthropic(ctx context.Context, systemPrompt string, messages []AIChatMessage) (AICompletionResponse, error) {
	endpoint := strings.TrimRight(c.cfg.BaseURL, "/") + "/messages"
	// Anthropic requiere alternancia user/assistant comenzando en user
	anthMsgs := make([]AIChatMessage, 0, len(messages))
	for _, m := range messages {
		if len(anthMsgs) == 0 && m.Role != "user" {
			continue
		}
		if len(anthMsgs) > 0 && anthMsgs[len(anthMsgs)-1].Role == m.Role {
			anthMsgs[len(anthMsgs)-1].Content += "\n\n" + m.Content
			continue
		}
		anthMsgs = append(anthMsgs, m)
	}
	if len(anthMsgs) == 0 {
		anthMsgs = append(anthMsgs, AIChatMessage{Role: "user", Content: "Analyze."})
	}
	reqBody := map[string]any{
		"model":       c.cfg.Model,
		"max_tokens":  c.cfg.MaxTokens,
		"temperature": c.cfg.Temperature,
		"system":      systemPrompt,
		"messages":    anthMsgs,
	}
	rawReq, err := json.Marshal(reqBody)
	if err != nil {
		return AICompletionResponse{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(rawReq))
	if err != nil {
		return AICompletionResponse{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-api-key", strings.TrimSpace(c.cfg.APIKey))
	req.Header.Set("anthropic-version", "2023-06-01")
	req.Header.Set("User-Agent", "Binols-AIAgent/7.2")

	resp, err := c.httpClient().Do(req)
	if err != nil {
		return AICompletionResponse{}, fmt.Errorf("ai: error de conexión Anthropic: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxAIResponseBytes+1))
	if err != nil {
		return AICompletionResponse{}, err
	}
	if len(body) > maxAIResponseBytes {
		return AICompletionResponse{}, errors.New("ai: respuesta excede 2 MiB")
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return AICompletionResponse{}, classifyAIHTTPError(AIProviderAnthropic, resp.StatusCode, body, c.cfg.APIKey)
	}

	var parsed struct {
		Model   string `json:"model"`
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
		Usage struct {
			InputTokens  int `json:"input_tokens"`
			OutputTokens int `json:"output_tokens"`
		} `json:"usage"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return AICompletionResponse{}, fmt.Errorf("ai: respuesta JSON inválida de Anthropic: %w", err)
	}
	var sb strings.Builder
	for _, block := range parsed.Content {
		if block.Type == "text" {
			sb.WriteString(block.Text)
		}
	}
	txt := strings.TrimSpace(sb.String())
	if txt == "" {
		return AICompletionResponse{}, errors.New("ai: Anthropic devolvió una respuesta vacía")
	}
	return AICompletionResponse{
		Content:          txt,
		Model:            parsed.Model,
		PromptTokens:     parsed.Usage.InputTokens,
		CompletionTokens: parsed.Usage.OutputTokens,
	}, nil
}

// RecommendedModelsForProvider devuelve modelos recomendados de 1 clic para cada proveedor,
// verificados contra los catálogos activos (evitando slugs retirados).
func RecommendedModelsForProvider(id AIProviderID) []string {
	switch id {
	case AIProviderOllama:
		return []string{"qwen2.5:7b", "llama3.2:3b", "deepseek-r1:8b", "qwen2.5-coder:7b", "mistral:7b"}
	case AIProviderLMStudio, AIProviderLlamaServer:
		return []string{"local-model"}
	case AIProviderGemini:
		return []string{"gemini-3.6-flash", "gemini-3.8-flash", "gemini-3.5-flash-lite", "gemini-4-hydrogen", "gemini-2.5-flash-lite"}
	case AIProviderGroq:
		return []string{"llama-3.3-70b-versatile", "openai/gpt-oss-120b", "openai/gpt-oss-20b"}
	case AIProviderOpenRouter:
		return []string{
			"openrouter/free",
			"google/gemma-4-31b-it:free",
			"google/gemma-4-26b-a4b-it:free",
			"z-ai/glm-5.3:free",
			"nvidia/nemotron-3.5-lightning:free",
			"nvidia/nemotron-3-ultra-550b-a55b:free",
		}
	case AIProviderOpenAI:
		return []string{"gpt-4.1-mini", "gpt-4.1", "gpt-5.2", "gpt-5", "gpt-4o-mini", "gpt-4o"}
	case AIProviderDeepSeek:
		return []string{"deepseek-chat", "deepseek-reasoner"}
	case AIProviderAnthropic:
		return []string{"claude-sonnet-5-5", "claude-haiku-5-5", "claude-sonnet-4-6", "claude-haiku-4-5", "claude-opus-5-5"}
	default:
		return []string{"default"}
	}
}

func isNonChatModelID(id string) bool {
	low := strings.ToLower(strings.TrimSpace(id))
	if low == "" {
		return true
	}
	for _, skip := range []string{
		"embed", "whisper", "tts", "dall-e", "sora", "imagen", "veo",
		"moderation", "prompt-guard", "safeguard", "guard", "transcribe",
		"realtime", "audio", "aqa", "babbage", "davinci", ":batch", ":tee",
		"-image", "image-preview", "computer-use", "nano-banana",
	} {
		if strings.Contains(low, skip) {
			return true
		}
	}
	return false
}

// FetchCloudProviderModels consulta la lista real de modelos disponibles en el proveedor cloud
// (OpenRouter /models es público sin clave; Gemini, Groq, OpenAI, DeepSeek y Anthropic usan la API key del usuario).
func FetchCloudProviderModels(ctx context.Context, cfg AIConfig) ([]string, error) {
	preset, ok := FindAIProviderPreset(cfg.Provider)
	baseURL := strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	if baseURL == "" && ok {
		baseURL = strings.TrimRight(preset.BaseURL, "/")
	}
	if err := validateCompatURL(baseURL); err != nil {
		return nil, fmt.Errorf("ai: URL de proveedor rechazada: %w", err)
	}
	apiKey := cfg.EffectiveAPIKey(cfg.Provider)
	if ok && preset.RequiresKey && cfg.Provider != AIProviderOpenRouter && apiKey == "" {
		return nil, fmt.Errorf("ai: el proveedor %s requiere API key personal (BYOK)", preset.Label)
	}

	cctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(cctx, http.MethodGet, baseURL+"/models", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Binols-AIAgent/7.2")
	if ok && preset.WireProtocol == "anthropic" {
		req.Header.Set("x-api-key", apiKey)
		req.Header.Set("anthropic-version", "2023-06-01")
	} else if apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+apiKey)
	}
	if cfg.Provider == AIProviderOpenRouter {
		req.Header.Set("HTTP-Referer", "https://github.com/gm0230199-design/BinECU")
		req.Header.Set("X-Title", "Binols ECU Calibration Editor")
	}

	client := cfg.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("ai: error de conexión: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxAIResponseBytes+1))
	if err != nil {
		return nil, err
	}
	if len(body) > maxAIResponseBytes {
		return nil, errors.New("ai: catálogo de modelos excede 2 MiB")
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, classifyAIHTTPError(cfg.Provider, resp.StatusCode, body, apiKey)
	}

	var parsed struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, fmt.Errorf("ai: respuesta /models inválida: %w", err)
	}

	seen := make(map[string]bool)
	live := make([]string, 0, len(parsed.Data))
	for _, m := range parsed.Data {
		id := strings.TrimSpace(m.ID)
		if cfg.Provider == AIProviderGemini {
			id = strings.TrimPrefix(id, "models/")
		}
		if id == "" || isNonChatModelID(id) {
			continue
		}
		if cfg.Provider == AIProviderOpenRouter {
			// En el tier gratuito de OpenRouter priorizamos openrouter/free + slugs :free reales
			if id != "openrouter/free" && !strings.HasSuffix(strings.ToLower(id), ":free") {
				continue
			}
			if strings.HasPrefix(id, "~") {
				continue
			}
		}
		if !seen[id] {
			seen[id] = true
			live = append(live, id)
		}
	}
	if len(live) == 0 {
		return nil, errors.New("ai: no se encontraron modelos de chat disponibles en este proveedor")
	}

	// Priorizar los modelos recomendados que existan en vivo, seguidos del resto (máx 24)
	rec := RecommendedModelsForProvider(cfg.Provider)
	out := make([]string, 0, 24)
	added := make(map[string]bool)
	if cfg.Provider == AIProviderOpenRouter && seen["openrouter/free"] {
		out = append(out, "openrouter/free")
		added["openrouter/free"] = true
	}
	for _, r := range rec {
		if seen[r] && !added[r] {
			out = append(out, r)
			added[r] = true
		}
	}
	for _, id := range live {
		if len(out) >= 24 {
			break
		}
		if !added[id] {
			out = append(out, id)
			added[id] = true
		}
	}
	return out, nil
}

// TestAIConnection comprueba conectividad y validez real de la API key del proveedor configurado
// (Local loopback o Cloud Free/Paid) devolviendo los modelos disponibles en la cuenta.
func TestAIConnection(ctx context.Context, cfg AIConfig) ([]string, error) {
	preset, ok := FindAIProviderPreset(cfg.Provider)
	baseURL := strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	if baseURL == "" && ok {
		baseURL = strings.TrimRight(preset.BaseURL, "/")
	}
	if err := validateCompatURL(baseURL); err != nil {
		return nil, fmt.Errorf("ai: URL de proveedor rechazada: %w", err)
	}
	cfg.BaseURL = baseURL
	cfg.APIKey = cfg.EffectiveAPIKey(cfg.Provider)

	if ok && preset.LocalOffline {
		return FetchLocalProviderModels(ctx, baseURL)
	}
	if ok && preset.RequiresKey && cfg.APIKey == "" {
		return nil, fmt.Errorf("ai: el proveedor %s requiere API key personal (BYOK)", preset.Label)
	}

	// En OpenRouter /models es público, así que validamos primero la API Key contra /key
	if cfg.Provider == AIProviderOpenRouter {
		cctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		req, err := http.NewRequestWithContext(cctx, http.MethodGet, baseURL+"/key", nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Authorization", "Bearer "+cfg.APIKey)
		req.Header.Set("HTTP-Referer", "https://github.com/gm0230199-design/BinECU")
		req.Header.Set("X-Title", "Binols ECU Calibration Editor")
		req.Header.Set("User-Agent", "Binols-AIAgent/7.2")
		client := cfg.HTTPClient
		if client == nil {
			client = &http.Client{Timeout: 10 * time.Second}
		}
		resp, err := client.Do(req)
		if err != nil {
			return nil, fmt.Errorf("ai: error de conexión: %w", err)
		}
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
		resp.Body.Close()
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return nil, classifyAIHTTPError(AIProviderOpenRouter, resp.StatusCode, body, cfg.APIKey)
		}
	}

	models, err := FetchCloudProviderModels(ctx, cfg)
	if err == nil {
		return models, nil
	}
	// Para endpoints Custom que no implementen GET /models (404/405), hacer ping mínimo a /chat/completions
	var pErr *AIProviderError
	if cfg.Provider == AIProviderCustom && errors.As(err, &pErr) && (pErr.StatusCode == http.StatusNotFound || pErr.StatusCode == http.StatusMethodNotAllowed) {
		pingCfg := cfg
		pingCfg.Enabled = true
		pingCfg.MaxTokens = 2048
		cl, cErr := NewAIClient(pingCfg)
		if cErr != nil {
			return nil, cErr
		}
		resp, compErr := cl.Complete(ctx, "Reply OK.", "ping", false)
		if compErr != nil {
			return nil, compErr
		}
		m := strings.TrimSpace(resp.Model)
		if m == "" {
			m = cfg.Model
		}
		return []string{m}, nil
	}
	return nil, err
}

// FetchLocalProviderModels consulta la lista real de modelos instalados en un servidor local loopback
// (Ollama :11434, LM Studio :1234 o llama-server :8080) sin salir a Internet.
func FetchLocalProviderModels(ctx context.Context, baseURL string) ([]string, error) {
	u := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if !strings.HasPrefix(u, "http://127.0.0.1") && !strings.HasPrefix(u, "http://localhost") {
		return nil, errors.New("ai: autodetección limitada a motores locales loopback")
	}
	cctx, cancel := context.WithTimeout(ctx, 900*time.Millisecond)
	defer cancel()
	req, err := http.NewRequestWithContext(cctx, http.MethodGet, u+"/models", nil)
	if err != nil {
		return nil, err
	}
	client := &http.Client{Timeout: 900 * time.Millisecond}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 256*1024))
	if err != nil {
		return nil, err
	}
	var parsed struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, err
	}
	var models []string
	for _, m := range parsed.Data {
		id := strings.TrimSpace(m.ID)
		if id != "" {
			models = append(models, id)
		}
	}
	if len(models) == 0 {
		return nil, errors.New("sin modelos cargados")
	}
	return models, nil
}

// PickBestLocalModel selecciona el modelo local más ágil y equilibrado de la lista instalada,
// evitando elegir por defecto variantes pesadas con caché de contexto gigante (-ctx64k/-ctx128k/-orig)
// o modelos gigantes cuando existen equivalentes estándar más rápidos.
func PickBestLocalModel(models []string) string {
	if len(models) == 0 {
		return ""
	}
	best := models[0]
	bestScore := -9999
	for _, m := range models {
		low := strings.ToLower(strings.TrimSpace(m))
		score := 0
		if strings.Contains(low, "ctx64") || strings.Contains(low, "ctx128") || strings.Contains(low, "ctx32") {
			score -= 40
		}
		if strings.Contains(low, "-orig") || strings.Contains(low, "embed") || strings.Contains(low, "nomic-embed") {
			score -= 60
		}
		if strings.Contains(low, ":3b") || strings.Contains(low, ":4b") || strings.Contains(low, ":7b") || strings.Contains(low, ":8b") || strings.Contains(low, ":9b") {
			score += 25
		} else if strings.Contains(low, ":14b") || strings.Contains(low, ":12b") {
			score += 10
		} else if strings.Contains(low, ":32b") || strings.Contains(low, ":70b") {
			score -= 15
		}
		if strings.Contains(low, "qwen") || strings.Contains(low, "llama") || strings.Contains(low, "mistral") || strings.Contains(low, "gemma") {
			score += 10
		}
		if score > bestScore {
			bestScore = score
			best = m
		}
	}
	return best
}

// AutoDetectLocalAI comprueba automáticamente si hay un motor IA local corriendo en el PC del usuario
// (Ollama, LM Studio o llama.cpp) y devuelve el proveedor y sus modelos instalados listos para usar.
func AutoDetectLocalAI(ctx context.Context) (provider AIProviderID, baseURL string, model string, models []string, found bool) {
	candidates := []struct {
		id  AIProviderID
		url string
	}{
		{AIProviderOllama, "http://127.0.0.1:11434/v1"},
		{AIProviderLMStudio, "http://127.0.0.1:1234/v1"},
		{AIProviderLlamaServer, "http://127.0.0.1:8080/v1"},
	}
	for _, c := range candidates {
		if ms, err := FetchLocalProviderModels(ctx, c.url); err == nil && len(ms) > 0 {
			return c.id, c.url, PickBestLocalModel(ms), ms, true
		}
	}
	return "", "", "", nil, false
}
