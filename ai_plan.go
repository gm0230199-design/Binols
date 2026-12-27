// Safe, deterministic AI Action Plan validator & atomic reversible executor for DAMOS and .bin:
//   - Parses structured JSON recommendations & edit proposals from any LLM provider
//   - Hard deterministic guardrails in Go: blocks edits in AIModeReadOnly, verifies map bounds,
//     flags HIGH risk when |delta| > MaxDeltaPct or outside physical limits
//   - Applies ONLY explicitly user-approved actions (Approved == true)
//   - Returns an AIApplyTransaction capturing exact prior bytes & DAMOS snapshots for 1-click Undo
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package binols

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// AIDAMOSAction describe una propuesta estructurada sobre definiciones DAMOS (.a2l/.xdf/My Maps).
type AIDAMOSAction struct {
	Action        string `json:"action"` // rename_map | set_unit | set_axes | create_map
	TargetMap     string `json:"target_map,omitempty"`
	NewName       string `json:"new_name,omitempty"`
	Unit          string `json:"unit,omitempty"`
	AxisXName     string `json:"axis_x_name,omitempty"`
	AxisYName     string `json:"axis_y_name,omitempty"`
	AddressHex    string `json:"address_hex,omitempty"`
	Rows          int    `json:"rows,omitempty"`
	Cols          int    `json:"cols,omitempty"`
	Format        string `json:"format,omitempty"`
	ByteOrder     string `json:"byte_order,omitempty"`
	Reason        string `json:"reason"`
	Approved      bool   `json:"approved,omitempty"`       // DEBE ser marcado por el usuario
	ValidationErr string `json:"validation_err,omitempty"` // relleno por ValidateAIPlan
}

// AIBinAction describe una propuesta matemática acotada sobre celdas de un mapa en el .bin.
type AIBinAction struct {
	Op             string  `json:"op"` // scale_pct | add_offset | set_value | clamp_limits | restore_orig
	TargetMap      string  `json:"target_map"`
	AddressHex     string  `json:"address_hex,omitempty"`
	RowStart       int     `json:"row_start"`
	RowEnd         int     `json:"row_end"` // inclusivo
	ColStart       int     `json:"col_start"`
	ColEnd         int     `json:"col_end"` // inclusivo
	Value          float64 `json:"value"`   // ej. +5.0 para +5% en scale_pct, o delta en add_offset
	Reason         string  `json:"reason"`
	RiskLevel      string  `json:"risk_level,omitempty"`      // LOW | MEDIUM | HIGH
	EstimatedCells int     `json:"estimated_cells,omitempty"` // nº de celdas afectadas
	Approved       bool    `json:"approved,omitempty"`        // DEBE ser marcado por el usuario
	ValidationErr  string  `json:"validation_err,omitempty"`  // relleno por ValidateAIPlan
}

// AIActionPlan es la salida estructurada y auditable del agente IA.
type AIActionPlan struct {
	Analysis         string          `json:"analysis"`
	Recommendations  []string        `json:"recommendations,omitempty"`
	Warnings         []string        `json:"warnings,omitempty"`
	DAMOSActions     []AIDAMOSAction `json:"damos_actions,omitempty"`
	BinActions       []AIBinAction   `json:"bin_actions,omitempty"`
	RawModel         string          `json:"raw_model,omitempty"`
	PromptTokens     int             `json:"prompt_tokens,omitempty"`
	CompletionTokens int             `json:"completion_tokens,omitempty"`
	ActiveMapName    string          `json:"-"` // pista interna para resolver target_map duplicado/abreviado
	ActiveMapAddr    string          `json:"-"` // dirección hex exacta del mapa activo al momento de consultar
}

// AIByteBackup guarda los bytes exactos previos de una dirección para deshacer atómicamente.
type AIByteBackup struct {
	Addr     uint64
	OldBytes []byte
}

// AIDAMOSBackup guarda el estado previo de una característica DAMOS (o indica que fue creada nueva).
type AIDAMOSBackup struct {
	Index      int
	WasCreated bool
	Previous   Characteristic
}

// AIApplyTransaction permite revertir al 100 % un lote completo aplicado por el agente IA.
type AIApplyTransaction struct {
	AppliedDAMOS int
	AppliedBin   int
	ModifiedCells int
	ByteBackups  []AIByteBackup
	DAMOSBackups []AIDAMOSBackup
}

// stripThinkingTags elimina bloques <think>...</think> o <thought>...</thought> emitidos por
// modelos de razonamiento (DeepSeek-R1, Qwen3, Gemini Thinking, etc.) para que no interfieran
// con el extractor JSON ni ensucien la respuesta mostrada al usuario.
func stripThinkingTags(raw string) string {
	s := raw
	for _, tag := range [][2]string{{"<think>", "</think>"}, {"<thought>", "</thought>"}} {
		openTag, closeTag := tag[0], tag[1]
		for {
			low := strings.ToLower(s)
			i := strings.Index(low, openTag)
			if i < 0 {
				break
			}
			j := strings.Index(low[i+len(openTag):], closeTag)
			if j < 0 {
				// Bloque <think> sin cerrar: conservar lo previo si existe, o buscar JSON posterior
				before := strings.TrimSpace(s[:i])
				if before != "" {
					s = before
				} else if k := strings.Index(s[i+len(openTag):], "{"); k >= 0 {
					s = s[i+len(openTag)+k:]
				} else {
					s = strings.TrimSpace(s[i+len(openTag):])
				}
				break
			}
			end := i + len(openTag) + j + len(closeTag)
			s = strings.TrimSpace(s[:i] + "\n" + s[end:])
		}
	}
	return strings.TrimSpace(s)
}

// ParseAIActionPlan extrae un AIActionPlan desde JSON puro, markdown ```json o JSON flexible de LLMs
// locales/cloud (tolerando bloques <think>, números/objetos en recomendaciones o texto plano sin fallar).
func ParseAIActionPlan(raw string) (*AIActionPlan, error) {
	orig := stripThinkingTags(strings.TrimSpace(raw))
	if orig == "" {
		return nil, errors.New("ai: respuesta vacía del modelo")
	}
	s := orig
	hasJSON := false
	// Extraer bloque JSON si el modelo lo rodeó de texto o ```json ... ```
	if start := strings.Index(s, "{"); start >= 0 {
		if end := strings.LastIndex(s, "}"); end > start {
			s = s[start : end+1]
			hasJSON = true
		}
	}
	var plan AIActionPlan
	parsedOK := false
	if hasJSON {
		if err := json.Unmarshal([]byte(s), &plan); err == nil {
			parsedOK = true
			// Si alguno de los arreglos de acciones llegó vacío porque el modelo usó alias comunes
			// (edits/map_actions/damos/etc.), rescatarlo del mapa JSON.
			if len(plan.DAMOSActions) == 0 || len(plan.BinActions) == 0 {
				var obj map[string]any
				if err2 := json.Unmarshal([]byte(s), &obj); err2 == nil {
					flex := parseFlexibleAIPlanMap(obj)
					if len(plan.DAMOSActions) == 0 && len(flex.DAMOSActions) > 0 {
						plan.DAMOSActions = flex.DAMOSActions
					}
					if len(plan.BinActions) == 0 && len(flex.BinActions) > 0 {
						plan.BinActions = flex.BinActions
					}
				}
			}
		} else {
			// Fallback tolerante: muchos modelos locales/cloud devuelven números, objetos o strings
			// dentro de analysis / recommendations / warnings / actions.
			var obj map[string]any
			if err2 := json.Unmarshal([]byte(s), &obj); err2 == nil {
				plan = parseFlexibleAIPlanMap(obj)
				if strings.TrimSpace(plan.Analysis) != "" || len(plan.Recommendations) > 0 || len(plan.Warnings) > 0 || len(plan.DAMOSActions) > 0 || len(plan.BinActions) > 0 {
					parsedOK = true
				}
			}
		}
	}
	if !parsedOK {
		// Si el modelo empezó un JSON y se truncó (sin '}' final o comilla sin cerrar),
		// extraer limpiamente los campos legibles para NUNCA mostrar JSON crudo en el chat.
		if partial, ok := extractPartialJSONPlan(orig); ok {
			plan = partial
		} else {
			// El modelo respondió en texto libre sin JSON -> mostrar análisis seguro sin acciones
			plan.Analysis = orig
		}
	}
	plan.Recommendations = filterNonEmptyStrings(plan.Recommendations)
	plan.Warnings = filterNonEmptyStrings(plan.Warnings)
	// Normalizar alias de acción/operación y forzar Approved=false por seguridad.
	for i := range plan.DAMOSActions {
		plan.DAMOSActions[i].Action = normalizeDAMOSActionName(plan.DAMOSActions[i].Action)
		plan.DAMOSActions[i].Approved = false
	}
	for i := range plan.BinActions {
		op, neg := normalizeBinOpName(plan.BinActions[i].Op)
		plan.BinActions[i].Op = op
		if neg && plan.BinActions[i].Value > 0 {
			plan.BinActions[i].Value = -plan.BinActions[i].Value
		}
		plan.BinActions[i].Approved = false
	}
	return &plan, nil
}

// extractPartialJSONPlan rescata texto legible cuando un LLM trunca o corrompe el cierre de un JSON
// (ej. `{"analysis":"...","recommendations":["...`), evitando mostrar sintaxis JSON cruda al usuario.
func extractPartialJSONPlan(raw string) (AIActionPlan, bool) {
	var plan AIActionPlan
	start := strings.Index(raw, "{")
	if start < 0 {
		return plan, false
	}
	sub := raw[start:]
	low := strings.ToLower(sub)
	if !strings.Contains(low, `"analysis"`) && !strings.Contains(low, `"recommendations"`) &&
		!strings.Contains(low, `"summary"`) && !strings.Contains(low, `"explanation"`) {
		return plan, false
	}

	for _, key := range []string{"analysis", "summary", "explanation", "response", "text"} {
		if v, ok := extractJSONStringField(sub, key); ok && strings.TrimSpace(v) != "" {
			plan.Analysis = strings.TrimSpace(v)
			break
		}
	}
	if recs := extractJSONStringArrayField(sub, "recommendations"); len(recs) > 0 {
		plan.Recommendations = recs
	}
	if warns := extractJSONStringArrayField(sub, "warnings"); len(warns) > 0 {
		plan.Warnings = warns
	}
	if plan.Analysis == "" && len(plan.Recommendations) == 0 && len(plan.Warnings) == 0 {
		return plan, false
	}
	return plan, true
}

func findJSONKeyValueStart(s, key string) int {
	needle := `"` + key + `"`
	inStr := false
	esc := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if inStr {
			if esc {
				esc = false
				continue
			}
			if c == '\\' {
				esc = true
				continue
			}
			if c == '"' {
				inStr = false
			}
			continue
		}
		if c == '"' {
			if i+len(needle) <= len(s) && strings.EqualFold(s[i:i+len(needle)], needle) {
				j := i + len(needle)
				for j < len(s) && (s[j] == ' ' || s[j] == '\t' || s[j] == '\r' || s[j] == '\n') {
					j++
				}
				if j < len(s) && s[j] == ':' {
					j++
					for j < len(s) && (s[j] == ' ' || s[j] == '\t' || s[j] == '\r' || s[j] == '\n') {
						j++
					}
					return j
				}
			}
			inStr = true
		}
	}
	return -1
}

// decodeJSONStringAt lee un string JSON a partir de s[pos] == '"', tolerando truncamiento al final.
func decodeJSONStringAt(s string, pos int) (val string, nextPos int, closed bool) {
	if pos < 0 || pos >= len(s) || s[pos] != '"' {
		return "", pos, false
	}
	var sb strings.Builder
	i := pos + 1
	for i < len(s) {
		c := s[i]
		if c == '\\' {
			if i+1 >= len(s) {
				break
			}
			nxt := s[i+1]
			switch nxt {
			case '"', '\\', '/':
				sb.WriteByte(nxt)
				i += 2
			case 'n':
				sb.WriteByte('\n')
				i += 2
			case 'r':
				sb.WriteByte('\r')
				i += 2
			case 't':
				sb.WriteByte('\t')
				i += 2
			case 'u':
				if i+6 <= len(s) {
					if r, err := strconv.ParseInt(s[i+2:i+6], 16, 32); err == nil {
						sb.WriteRune(rune(r))
						i += 6
						continue
					}
				}
				i += 2
			default:
				sb.WriteByte(nxt)
				i += 2
			}
			continue
		}
		if c == '"' {
			return sb.String(), i + 1, true
		}
		sb.WriteByte(c)
		i++
	}
	return sb.String(), i, false
}

func extractJSONStringField(s, key string) (string, bool) {
	pos := findJSONKeyValueStart(s, key)
	if pos < 0 || pos >= len(s) || s[pos] != '"' {
		return "", false
	}
	val, _, _ := decodeJSONStringAt(s, pos)
	return val, true
}

func extractJSONStringArrayField(s, key string) []string {
	pos := findJSONKeyValueStart(s, key)
	if pos < 0 || pos >= len(s) || s[pos] != '[' {
		return nil
	}
	var out []string
	i := pos + 1
	for i < len(s) {
		for i < len(s) && (s[i] == ' ' || s[i] == '\t' || s[i] == '\r' || s[i] == '\n' || s[i] == ',') {
			i++
		}
		if i >= len(s) || s[i] == ']' {
			break
		}
		if s[i] == '"' {
			val, next, closed := decodeJSONStringAt(s, i)
			val = strings.TrimSpace(val)
			if val != "" {
				if !closed {
					val += "…"
				}
				out = append(out, val)
			}
			i = next
			if !closed {
				break
			}
			continue
		}
		// Saltar objetos/valores anidados hasta siguiente coma o cierre
		if s[i] == '{' {
			depth := 1
			inStr := false
			esc := false
			i++
			for i < len(s) && depth > 0 {
				if inStr {
					if esc {
						esc = false
					} else if s[i] == '\\' {
						esc = true
					} else if s[i] == '"' {
						inStr = false
					}
				} else {
					if s[i] == '"' {
						inStr = true
					} else if s[i] == '{' {
						depth++
					} else if s[i] == '}' {
						depth--
					}
				}
				i++
			}
			continue
		}
		break
	}
	return out
}

func parseFlexibleAIPlanMap(obj map[string]any) AIActionPlan {
	var plan AIActionPlan
	for _, k := range []string{"analysis", "summary", "explanation", "response", "text"} {
		if v, ok := obj[k]; ok {
			if txt := aiCoerceString(v); txt != "" {
				plan.Analysis = txt
				break
			}
		}
	}
	if v, ok := obj["recommendations"]; ok {
		plan.Recommendations = aiCoerceStringSlice(v)
	}
	if v, ok := obj["warnings"]; ok {
		plan.Warnings = aiCoerceStringSlice(v)
	}
	for _, key := range []string{"damos_actions", "damos", "metadata_actions"} {
		if arr, ok := obj[key].([]any); ok {
			for _, item := range arr {
				m, ok := item.(map[string]any)
				if !ok {
					continue
				}
				plan.DAMOSActions = append(plan.DAMOSActions, AIDAMOSAction{
					Action:     normalizeDAMOSActionName(firstNonEmptyCoerce(m, "action", "type", "op")),
					TargetMap:  firstNonEmptyCoerce(m, "target_map", "map_name", "map", "target"),
					NewName:    firstNonEmptyCoerce(m, "new_name", "name"),
					Unit:       firstNonEmptyCoerce(m, "unit", "units"),
					AxisXName:  firstNonEmptyCoerce(m, "axis_x_name", "axis_x"),
					AxisYName:  firstNonEmptyCoerce(m, "axis_y_name", "axis_y"),
					AddressHex: firstNonEmptyCoerce(m, "address_hex", "address", "addr"),
					Rows:       aiCoerceInt(m["rows"]),
					Cols:       aiCoerceInt(m["cols"]),
					Format:     aiCoerceString(m["format"]),
					ByteOrder:  aiCoerceString(m["byte_order"]),
					Reason:     firstNonEmptyCoerce(m, "reason", "description", "detail"),
				})
			}
			if len(plan.DAMOSActions) > 0 {
				break
			}
		}
	}
	for _, key := range []string{"bin_actions", "bin", "cell_actions", "map_actions", "edits", "modifications"} {
		if arr, ok := obj[key].([]any); ok {
			for _, item := range arr {
				m, ok := item.(map[string]any)
				if !ok {
					continue
				}
				op, neg := normalizeBinOpName(firstNonEmptyCoerce(m, "op", "operation", "action", "type"))
				val := firstNonZeroFloatCoerce(m, "value", "delta_pct", "percent", "pct", "delta", "offset", "amount")
				if neg && val > 0 {
					val = -val
				}
				plan.BinActions = append(plan.BinActions, AIBinAction{
					Op:         op,
					TargetMap:  firstNonEmptyCoerce(m, "target_map", "map_name", "map", "target"),
					AddressHex: firstNonEmptyCoerce(m, "address_hex", "address", "addr"),
					RowStart:   aiCoerceInt(m["row_start"]),
					RowEnd:     aiCoerceInt(m["row_end"]),
					ColStart:   aiCoerceInt(m["col_start"]),
					ColEnd:     aiCoerceInt(m["col_end"]),
					Value:      val,
					Reason:     firstNonEmptyCoerce(m, "reason", "description", "detail"),
				})
			}
			if len(plan.BinActions) > 0 {
				break
			}
		}
	}
	return plan
}

func firstNonEmptyCoerce(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if v, ok := m[k]; ok {
			if s := aiCoerceString(v); s != "" {
				return s
			}
		}
	}
	return ""
}

func firstNonZeroFloatCoerce(m map[string]any, keys ...string) float64 {
	for _, k := range keys {
		if v, ok := m[k]; ok {
			if f := aiCoerceFloat(v); f != 0 {
				return f
			}
		}
	}
	if v, ok := m["value"]; ok {
		return aiCoerceFloat(v)
	}
	return 0
}

func filterNonEmptyStrings(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	out := make([]string, 0, len(in))
	for _, s := range in {
		if t := strings.TrimSpace(s); t != "" {
			out = append(out, t)
		}
	}
	return out
}

func normalizeDAMOSActionName(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	switch s {
	case "rename", "rename_map", "set_name":
		return "rename_map"
	case "unit", "set_unit", "change_unit", "update_unit":
		return "set_unit"
	case "axes", "set_axes", "set_axis", "update_axes":
		return "set_axes"
	case "create", "create_map", "add_map", "new_map":
		return "create_map"
	default:
		return s
	}
}

func normalizeBinOpName(raw string) (string, bool) {
	s := strings.ToLower(strings.TrimSpace(raw))
	switch s {
	case "scale_pct", "scale", "scale_percent", "multiply_pct", "increase_pct", "adjust_pct":
		return "scale_pct", false
	case "decrease_pct", "reduce_pct":
		return "scale_pct", true
	case "add_offset", "offset", "add", "shift":
		return "add_offset", false
	case "set_value", "set", "set_cells", "assign":
		return "set_value", false
	case "clamp_limits", "clamp", "limit":
		return "clamp_limits", false
	case "restore_orig", "restore", "reset", "revert":
		return "restore_orig", false
	default:
		return s, false
	}
}

func aiCoerceString(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return strings.TrimSpace(x)
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case bool:
		if x {
			return "true"
		}
		return "false"
	case []any:
		parts := aiCoerceStringSlice(x)
		return strings.Join(parts, "\n")
	case map[string]any:
		// Priorizar campos legibles habituales en objetos devueltos por LLMs
		var title, body string
		for _, k := range []string{"title", "name", "topic", "map", "id"} {
			if s := aiCoerceString(x[k]); s != "" {
				title = s
				break
			}
		}
		for _, k := range []string{"detail", "description", "recommendation", "text", "summary", "reason", "message", "value", "action"} {
			if s := aiCoerceString(x[k]); s != "" {
				body = s
				break
			}
		}
		if title != "" && body != "" && title != body {
			return title + ": " + body
		}
		if body != "" {
			return body
		}
		if title != "" {
			return title
		}
		var parts []string
		for k, val := range x {
			if s := aiCoerceString(val); s != "" {
				parts = append(parts, fmt.Sprintf("%s: %s", k, s))
			}
		}
		return strings.Join(parts, "; ")
	default:
		return strings.TrimSpace(fmt.Sprintf("%v", v))
	}
}

func aiCoerceStringSlice(v any) []string {
	switch x := v.(type) {
	case nil:
		return nil
	case string:
		if s := strings.TrimSpace(x); s != "" {
			return []string{s}
		}
		return nil
	case []any:
		out := make([]string, 0, len(x))
		for _, item := range x {
			if s := aiCoerceString(item); s != "" {
				out = append(out, s)
			}
		}
		return out
	default:
		if s := aiCoerceString(v); s != "" {
			return []string{s}
		}
		return nil
	}
}

func aiCoerceInt(v any) int {
	switch x := v.(type) {
	case float64:
		return int(math.Round(x))
	case int:
		return x
	case string:
		n, _ := strconv.Atoi(strings.TrimSpace(x))
		return n
	default:
		return 0
	}
}

func aiCoerceFloat(v any) float64 {
	switch x := v.(type) {
	case float64:
		return x
	case int:
		return float64(x)
	case string:
		s := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(x), "%"))
		f, _ := strconv.ParseFloat(s, 64)
		return f
	default:
		return 0
	}
}

// ValidateAIPlan ejecuta las barreras deterministas en Go sobre cada propuesta del plan.
func ValidateAIPlan(plan *AIActionPlan, ecu *Ecu, img *MemoryImage, mode AIMode, maxDeltaPct float64) {
	if plan == nil {
		return
	}
	if maxDeltaPct <= 0 {
		maxDeltaPct = 15.0
	}

	for i := range plan.DAMOSActions {
		a := &plan.DAMOSActions[i]
		a.ValidationErr = ""
		if mode != AIModePropose {
			a.ValidationErr = "bloqueado: agente en modo solo lectura"
			continue
		}
		if ecu == nil {
			a.ValidationErr = "no hay proyecto DAMOS/ECU abierto"
			continue
		}
		a.Action = normalizeDAMOSActionName(a.Action)
		switch a.Action {
		case "rename_map":
			idx := resolveTargetCharacteristicIdx(ecu, a.TargetMap, a.AddressHex, plan.ActiveMapName, plan.ActiveMapAddr)
			if idx < 0 {
				a.ValidationErr = "mapa destino no encontrado"
			} else if strings.TrimSpace(a.NewName) == "" {
				a.ValidationErr = "new_name vacío"
			} else {
				pinActionTarget(&a.TargetMap, &a.AddressHex, ecu.Caracteristicas[idx])
			}
		case "set_unit":
			idx := resolveTargetCharacteristicIdx(ecu, a.TargetMap, a.AddressHex, plan.ActiveMapName, plan.ActiveMapAddr)
			if idx < 0 {
				a.ValidationErr = "mapa destino no encontrado"
			} else if strings.TrimSpace(a.Unit) == "" {
				a.ValidationErr = "unit vacío"
			} else {
				pinActionTarget(&a.TargetMap, &a.AddressHex, ecu.Caracteristicas[idx])
			}
		case "set_axes":
			idx := resolveTargetCharacteristicIdx(ecu, a.TargetMap, a.AddressHex, plan.ActiveMapName, plan.ActiveMapAddr)
			if idx < 0 {
				a.ValidationErr = "mapa destino no encontrado"
			} else if strings.TrimSpace(a.AxisXName) == "" && strings.TrimSpace(a.AxisYName) == "" {
				a.ValidationErr = "indique al menos axis_x_name o axis_y_name"
			} else {
				pinActionTarget(&a.TargetMap, &a.AddressHex, ecu.Caracteristicas[idx])
			}
		case "create_map":
			if strings.TrimSpace(a.NewName) == "" {
				a.ValidationErr = "new_name requerido para create_map"
			} else if a.Rows <= 0 || a.Cols <= 0 || a.Rows > 128 || a.Cols > 128 {
				a.ValidationErr = "dimensiones rows/cols fuera de rango (1..128)"
			} else if _, err := aiParseHexAddr(a.AddressHex); err != nil {
				a.ValidationErr = "address_hex inválida"
			}
		default:
			a.ValidationErr = fmt.Sprintf("acción DAMOS no permitida: %q", a.Action)
		}
	}

	for i := range plan.BinActions {
		b := &plan.BinActions[i]
		b.ValidationErr = ""
		b.RiskLevel = "LOW"
		op, neg := normalizeBinOpName(b.Op)
		b.Op = op
		if neg && b.Value > 0 {
			b.Value = -b.Value
		}
		if mode != AIModePropose {
			b.ValidationErr = "bloqueado: agente en modo solo lectura"
			continue
		}
		if ecu == nil || img == nil {
			b.ValidationErr = "se requiere proyecto ECU e imagen binaria cargada"
			continue
		}
		idx := resolveTargetCharacteristicIdx(ecu, b.TargetMap, b.AddressHex, plan.ActiveMapName, plan.ActiveMapAddr)
		if idx < 0 {
			b.ValidationErr = "mapa destino no encontrado en el proyecto"
			continue
		}
		ch := ecu.Caracteristicas[idx]
		pinActionTarget(&b.TargetMap, &b.AddressHex, ch)
		if ch.Address == nil {
			b.ValidationErr = "el mapa destino no tiene dirección válida"
			continue
		}
		rows, cols := mapDimensions(ch)
		// Corregir off-by-one habitual en LLMs (ej. row_end=16 en mapa 16x16 o -1 para "hasta el final")
		if b.RowStart >= 0 && b.RowStart < rows && (b.RowEnd == rows || b.RowEnd < 0) {
			b.RowEnd = rows - 1
		}
		if b.ColStart >= 0 && b.ColStart < cols && (b.ColEnd == cols || b.ColEnd < 0) {
			b.ColEnd = cols - 1
		}
		if b.RowStart < 0 || b.RowEnd < b.RowStart || b.RowEnd >= rows ||
			b.ColStart < 0 || b.ColEnd < b.ColStart || b.ColEnd >= cols {
			b.ValidationErr = fmt.Sprintf("rango [%d..%d, %d..%d] fuera de límites del mapa (%dx%d)",
				b.RowStart, b.RowEnd, b.ColStart, b.ColEnd, rows, cols)
			continue
		}
		b.EstimatedCells = (b.RowEnd - b.RowStart + 1) * (b.ColEnd - b.ColStart + 1)

		// Verificar que el formato y el último byte del mapa caen dentro de la imagen (con segmentos virtuales A2L)
		step := uint64(ch.Format.Tamano())
		if step == 0 {
			b.ValidationErr = "formato de celda sin tamaño definido"
			continue
		}
		baseAddr, okBase := resolveMapBaseAddr(ecu, img, *ch.Address)
		if !okBase {
			b.ValidationErr = "dirección del mapa fuera de la imagen binaria (OOB)"
			continue
		}
		lastAddr := baseAddr + uint64(b.RowEnd*cols+b.ColEnd)*step
		if _, err := img.Read(lastAddr, int(step)); err != nil {
			b.ValidationErr = "dirección del mapa fuera de la imagen binaria (OOB)"
			continue
		}

		if math.IsNaN(b.Value) || math.IsInf(b.Value, 0) {
			b.ValidationErr = "valor numérico inválido (NaN/Inf)"
			continue
		}

		switch strings.ToLower(strings.TrimSpace(b.Op)) {
		case "scale_pct":
			absPct := math.Abs(b.Value)
			if absPct > 80.0 {
				b.ValidationErr = fmt.Sprintf("delta porcentual extremo (%.1f%% > 80%% bloqueado)", b.Value)
			} else if absPct > maxDeltaPct {
				b.RiskLevel = "HIGH"
			} else if absPct > maxDeltaPct*0.5 {
				b.RiskLevel = "MEDIUM"
			}
		case "add_offset":
			if math.Abs(b.Value) > 0 {
				b.RiskLevel = "MEDIUM"
			}
		case "set_value":
			b.RiskLevel = "MEDIUM"
			if (ch.Lower != nil && b.Value < *ch.Lower) || (ch.Upper != nil && b.Value > *ch.Upper) {
				b.RiskLevel = "HIGH"
			}
		case "clamp_limits":
			b.RiskLevel = "LOW"
			if ch.Upper == nil && b.Value > 0 {
				if v0, err := LeerValor(img, baseAddr+uint64(b.RowStart*cols+b.ColStart)*step, ch.Format, ch.ByteOrder, int(step)); err == nil {
					raw0 := math.Abs(valorToFloat(v0))
					if raw0 > 0 && b.Value < raw0*0.2 {
						b.ValidationErr = fmt.Sprintf("límite clamp_limits (%.4g) incompatible con magnitud cruda del mapa (%.4g); use scale_pct", b.Value, raw0)
					}
				}
			}
		case "restore_orig":
			b.RiskLevel = "LOW"
		default:
			b.ValidationErr = fmt.Sprintf("operación binaria no permitida: %q", b.Op)
		}
	}
}

// ApplyAIPlan aplica ÚNICAMENTE las acciones aprobadas y válidas, devolviendo una transacción
// 100 % reversible para enlazarla con el Undo/Redo de Binols.
func ApplyAIPlan(plan *AIActionPlan, ecu *Ecu, img *MemoryImage, orig *MemoryImage) (*AIApplyTransaction, error) {
	if plan == nil {
		return nil, errors.New("ai: plan nulo")
	}
	tx := &AIApplyTransaction{}
	renamed := make(map[string]string)

	// 1. Aplicar acciones DAMOS aprobadas
	if ecu != nil {
		for _, a := range plan.DAMOSActions {
			if !a.Approved || a.ValidationErr != "" {
				continue
			}
			switch strings.ToLower(strings.TrimSpace(a.Action)) {
			case "rename_map":
				idx := resolveTargetCharacteristicIdx(ecu, a.TargetMap, a.AddressHex, plan.ActiveMapName, plan.ActiveMapAddr)
				if idx < 0 {
					continue
				}
				tx.DAMOSBackups = append(tx.DAMOSBackups, AIDAMOSBackup{Index: idx, Previous: ecu.Caracteristicas[idx]})
				oldName := ecu.Caracteristicas[idx].Nombre
				newName := SanitizeUntrustedECUText(a.NewName, maxUntrustedStrLen)
				ecu.Caracteristicas[idx].Nombre = newName
				renamed[strings.ToLower(strings.TrimSpace(oldName))] = newName
				tx.AppliedDAMOS++
			case "set_unit":
				idx := resolveTargetCharacteristicIdx(ecu, a.TargetMap, a.AddressHex, plan.ActiveMapName, plan.ActiveMapAddr)
				if idx < 0 {
					continue
				}
				tx.DAMOSBackups = append(tx.DAMOSBackups, AIDAMOSBackup{Index: idx, Previous: ecu.Caracteristicas[idx]})
				ecu.Caracteristicas[idx].Unit = SanitizeUntrustedECUText(a.Unit, 24)
				tx.AppliedDAMOS++
			case "set_axes":
				idx := resolveTargetCharacteristicIdx(ecu, a.TargetMap, a.AddressHex, plan.ActiveMapName, plan.ActiveMapAddr)
				if idx < 0 {
					continue
				}
				tx.DAMOSBackups = append(tx.DAMOSBackups, AIDAMOSBackup{Index: idx, Previous: ecu.Caracteristicas[idx]})
				if strings.TrimSpace(a.AxisXName) != "" {
					ecu.Caracteristicas[idx].AxisXName = SanitizeUntrustedECUText(a.AxisXName, 32)
				}
				if strings.TrimSpace(a.AxisYName) != "" {
					ecu.Caracteristicas[idx].AxisYName = SanitizeUntrustedECUText(a.AxisYName, 32)
				}
				tx.AppliedDAMOS++
			case "create_map":
				addr, err := aiParseHexAddr(a.AddressHex)
				if err != nil {
					continue
				}
				fmtVal := ParseValueFormat(a.Format)
				if fmtVal == FormatOtro {
					fmtVal = FormatUWord
				}
				bo := strings.TrimSpace(a.ByteOrder)
				if bo == "" {
					bo = "MSB_FIRST"
				}
				aCopy := addr
				ecu.Caracteristicas = append(ecu.Caracteristicas, Characteristic{
					Nombre:    SanitizeUntrustedECUText(a.NewName, maxUntrustedStrLen),
					Address:   &aCopy,
					Format:    fmtVal,
					ByteOrder: bo,
					Unit:      SanitizeUntrustedECUText(a.Unit, 24),
					Dims:      []int{a.Rows, a.Cols},
					AxisXName: SanitizeUntrustedECUText(a.AxisXName, 32),
					AxisYName: SanitizeUntrustedECUText(a.AxisYName, 32),
				})
				tx.DAMOSBackups = append(tx.DAMOSBackups, AIDAMOSBackup{Index: len(ecu.Caracteristicas) - 1, WasCreated: true})
				tx.AppliedDAMOS++
			}
		}
	}

	// 2. Aplicar acciones sobre el binario aprobadas (con backup exacto byte a byte)
	if ecu != nil && img != nil {
		for _, b := range plan.BinActions {
			if !b.Approved || b.ValidationErr != "" {
				continue
			}
			idx := resolveTargetCharacteristicIdx(ecu, b.TargetMap, b.AddressHex, plan.ActiveMapName, plan.ActiveMapAddr)
			if idx < 0 {
				if mapped, ok := renamed[strings.ToLower(strings.TrimSpace(b.TargetMap))]; ok {
					idx = resolveTargetCharacteristicIdx(ecu, mapped, b.AddressHex, plan.ActiveMapName, plan.ActiveMapAddr)
				}
			}
			if idx < 0 {
				continue
			}
			ch := ecu.Caracteristicas[idx]
			if ch.Address == nil {
				continue
			}
			_, cols := mapDimensions(ch)
			step := uint64(ch.Format.Tamano())
			if step == 0 {
				continue
			}
			baseAddr, okBase := resolveMapBaseAddr(ecu, img, *ch.Address)
			if !okBase {
				continue
			}
			op := strings.ToLower(strings.TrimSpace(b.Op))

			for r := b.RowStart; r <= b.RowEnd; r++ {
				for col := b.ColStart; col <= b.ColEnd; col++ {
					addr := baseAddr + uint64(r*cols+col)*step
					oldBytes, err := img.Read(addr, int(step))
					if err != nil {
						return tx, err
					}
					v, err := LeerValor(img, addr, ch.Format, ch.ByteOrder, int(step))
					if err != nil {
						return tx, err
					}
					cur := valorToFloat(v)
					next := cur

					switch op {
					case "scale_pct":
						next = cur * (1.0 + b.Value/100.0)
					case "add_offset":
						next = cur + b.Value
					case "set_value":
						next = b.Value
					case "clamp_limits":
						if ch.Lower != nil && next < *ch.Lower {
							next = *ch.Lower
						}
						if ch.Upper != nil && next > *ch.Upper {
							next = *ch.Upper
						} else if ch.Upper == nil && b.Value > 0 && next > b.Value {
							next = b.Value
						}
					case "restore_orig":
						if orig != nil {
							if vo, oErr := LeerValor(orig, addr, ch.Format, ch.ByteOrder, int(step)); oErr == nil {
								next = valorToFloat(vo)
							}
						}
					}

					next = saturateToValueFormat(next, ch.Format)
					cpOld := make([]byte, len(oldBytes))
					copy(cpOld, oldBytes)
					tx.ByteBackups = append(tx.ByteBackups, AIByteBackup{Addr: addr, OldBytes: cpOld})

					if err := EscribirValorReal(img, addr, ch.Format, ch.ByteOrder, next); err != nil {
						return tx, err
					}
					tx.ModifiedCells++
				}
			}
			tx.AppliedBin++
		}
	}
	return tx, nil
}

// RevertAIApplyTransaction revierte en orden inverso todos los bytes y cambios DAMOS
// de una transacción del agente IA (garantía 100 % Undo).
func RevertAIApplyTransaction(tx *AIApplyTransaction, ecu *Ecu, img *MemoryImage) error {
	if tx == nil {
		return nil
	}
	if img != nil {
		for i := len(tx.ByteBackups) - 1; i >= 0; i-- {
			b := tx.ByteBackups[i]
			if err := img.Write(b.Addr, b.OldBytes); err != nil {
				return err
			}
		}
	}
	if ecu != nil {
		for i := len(tx.DAMOSBackups) - 1; i >= 0; i-- {
			d := tx.DAMOSBackups[i]
			if d.WasCreated {
				if d.Index >= 0 && d.Index < len(ecu.Caracteristicas) {
					ecu.Caracteristicas = append(ecu.Caracteristicas[:d.Index], ecu.Caracteristicas[d.Index+1:]...)
				}
			} else if d.Index >= 0 && d.Index < len(ecu.Caracteristicas) {
				ecu.Caracteristicas[d.Index] = d.Previous
			}
		}
	}
	return nil
}

// RunAIAgent ejecuta un turno único: construye prompt seguro, consulta al proveedor,
// parsea el plan estructurado y ejecuta todas las barreras deterministas de ValidateAIPlan.
func RunAIAgent(ctx context.Context, client *AIClient, userGoal string, pctx AIProjectContext, ecu *Ecu, img *MemoryImage) (*AIActionPlan, error) {
	return RunAIAgentChat(ctx, client, nil, userGoal, pctx, ecu, img)
}

// RunAIAgentChat ejecuta un turno conversacional conservando los últimos turnos del historial de chat
// junto con el contexto ECU/mapa actualizado, validando cualquier propuesta con ValidateAIPlan.
func RunAIAgentChat(ctx context.Context, client *AIClient, history []AIChatMessage, userGoal string, pctx AIProjectContext, ecu *Ecu, img *MemoryImage) (*AIActionPlan, error) {
	if client == nil {
		return nil, errors.New("ai: cliente nulo")
	}
	cfg := client.Config()
	sysPrompt := BuildAISystemPrompt(cfg.Mode, cfg.MaxDeltaPct)
	usrPrompt, err := BuildAIUserPrompt(userGoal, pctx)
	if err != nil {
		return nil, err
	}
	// Mantener hasta los últimos 8 mensajes del historial (recortados para no saturar ventanas locales de 8K)
	const maxHistMsgs = 8
	const maxHistChars = 1600
	start := 0
	if len(history) > maxHistMsgs {
		start = len(history) - maxHistMsgs
	}
	msgs := make([]AIChatMessage, 0, len(history)-start+1)
	for _, h := range history[start:] {
		role := strings.ToLower(strings.TrimSpace(h.Role))
		if role != "user" && role != "assistant" {
			continue
		}
		txt := strings.TrimSpace(h.Content)
		if txt == "" {
			continue
		}
		if len(txt) > maxHistChars {
			txt = txt[:maxHistChars] + "..."
		}
		msgs = append(msgs, AIChatMessage{Role: role, Content: txt})
	}
	msgs = append(msgs, AIChatMessage{Role: "user", Content: usrPrompt})

	resp, err := client.CompleteMessages(ctx, sysPrompt, msgs, true)
	if err != nil {
		return nil, err
	}
	plan, err := ParseAIActionPlan(resp.Content)
	if err != nil {
		return nil, err
	}
	plan.RawModel = resp.Model
	plan.PromptTokens = resp.PromptTokens
	plan.CompletionTokens = resp.CompletionTokens
	if pctx.ActiveMap != nil {
		plan.ActiveMapName = pctx.ActiveMap.Summary.Name
		plan.ActiveMapAddr = pctx.ActiveMap.Summary.AddressHex
	}
	ValidateAIPlan(plan, ecu, img, cfg.Mode, cfg.MaxDeltaPct)
	return plan, nil
}

func pinActionTarget(targetMap, addrHex *string, ch Characteristic) {
	if targetMap != nil && strings.TrimSpace(ch.Nombre) != "" {
		*targetMap = ch.Nombre
	}
	if addrHex != nil && ch.Address != nil {
		*addrHex = fmt.Sprintf("0x%X", *ch.Address)
	}
}

func findCharacteristicByAddr(ecu *Ecu, addrHex string) int {
	if ecu == nil || strings.TrimSpace(addrHex) == "" {
		return -1
	}
	addr, err := aiParseHexAddr(addrHex)
	if err != nil {
		return -1
	}
	for i := range ecu.Caracteristicas {
		if ecu.Caracteristicas[i].Address != nil && *ecu.Caracteristicas[i].Address == addr {
			return i
		}
	}
	return -1
}

func normalizeMapMatchName(s string) string {
	t := strings.TrimSpace(s)
	if idx := strings.Index(t, "[NN"); idx > 0 {
		t = strings.TrimSpace(t[:idx])
	}
	if idx := strings.Index(t, " @ 0x"); idx > 0 {
		t = strings.TrimSpace(t[:idx])
	}
	if idx := strings.Index(t, " ("); idx > 0 {
		t = strings.TrimSpace(t[:idx])
	}
	t = strings.ToLower(t)
	// Normalizar identificadores XDF/A2L con '_' o '-' (ej. "Torque_Limiter_16x16_NN_100" <-> "Torque Limiter")
	t = strings.NewReplacer("_", " ", "-", " ").Replace(t)
	parts := strings.Fields(t)
	return strings.Join(parts, " ")
}

// resolveTargetCharacteristicIdx resuelve target_map con prioridad sobre el mapa activo exacto
// (por dirección hex cuando varios mapas potenciales comparten etiqueta neuronal), tolerando
// nombres abreviados por LLMs ("Torque Limiter" -> "Torque_Limiter_16x16_NN_100" o "Torque Limiter (16x16) [NN 100%]") o direcciones hex.
func resolveTargetCharacteristicIdx(ecu *Ecu, targetName, actionAddrHex, activeName, activeAddrHex string) int {
	if ecu == nil || len(ecu.Caracteristicas) == 0 {
		return -1
	}
	// 1. Dirección explícita en la acción -> coincidencia exacta sin ambigüedad
	if idx := findCharacteristicByAddr(ecu, actionAddrHex); idx >= 0 {
		return idx
	}
	t := strings.TrimSpace(targetName)
	activeIdx := findCharacteristicByAddr(ecu, activeAddrHex)
	if activeIdx < 0 && strings.TrimSpace(activeName) != "" {
		activeIdx = findCharacteristicIdx(ecu, activeName)
	}

	// 2. target_map vacío o genérico ("active_map", "active", "current") -> mapa activo
	tl := strings.ToLower(t)
	if tl == "" || tl == "active_map" || tl == "active" || tl == "current" || tl == "current_map" || tl == "mapa_activo" {
		return activeIdx
	}

	// 3. target_map expresado como dirección hex ("0xCE20" / "0x00CE20")
	if strings.HasPrefix(tl, "0x") {
		if idx := findCharacteristicByAddr(ecu, t); idx >= 0 {
			return idx
		}
	}

	// 4. Si target_map coincide (exacto, normalizado sin '_'/'-' o prefijo) con el mapa activo,
	//    priorizar activeIdx para evitar tocar otro mapa homónimo en distinta dirección.
	if activeIdx >= 0 {
		acName := ecu.Caracteristicas[activeIdx].Nombre
		nac := normalizeMapMatchName(acName)
		nt := normalizeMapMatchName(t)
		if strings.EqualFold(acName, t) ||
			(activeName != "" && strings.EqualFold(activeName, t)) ||
			(nac != "" && nt != "" && (nac == nt || strings.HasPrefix(nac, nt+" ") || strings.HasPrefix(nt, nac+" "))) ||
			strings.HasPrefix(strings.ToLower(acName), tl) {
			return activeIdx
		}
	}

	// 5. Coincidencia exacta por nombre en el catálogo
	if idx := findCharacteristicIdx(ecu, t); idx >= 0 {
		return idx
	}

	// 6. Coincidencia normalizada única en el catálogo (sin sufijos [NN ...] / (16x16) y tolerando '_' <-> ' ')
	nt := normalizeMapMatchName(t)
	if nt != "" {
		matchIdx := -1
		for i := range ecu.Caracteristicas {
			nc := normalizeMapMatchName(ecu.Caracteristicas[i].Nombre)
			if nc == nt || strings.HasPrefix(nc, nt+" ") || strings.HasPrefix(strings.ToLower(ecu.Caracteristicas[i].Nombre), tl) {
				if matchIdx >= 0 {
					return -1 // ambiguo si hay varios distintos al mapa activo
				}
				matchIdx = i
			}
		}
		if matchIdx >= 0 {
			return matchIdx
		}
	}
	return -1
}

func findCharacteristicIdx(ecu *Ecu, name string) int {
	t := strings.TrimSpace(name)
	if ecu == nil || t == "" {
		return -1
	}
	for i := range ecu.Caracteristicas {
		if strings.EqualFold(ecu.Caracteristicas[i].Nombre, t) {
			return i
		}
	}
	return -1
}

func aiParseHexAddr(s string) (uint64, error) {
	t := strings.TrimSpace(s)
	t = strings.TrimPrefix(strings.TrimPrefix(t, "0x"), "0X")
	if t == "" {
		return 0, errors.New("empty hex")
	}
	return strconv.ParseUint(t, 16, 64)
}

func saturateToValueFormat(v float64, f ValueFormat) float64 {
	switch f {
	case FormatUByte:
		return math.Max(0, math.Min(255, math.Round(v)))
	case FormatSByte:
		return math.Max(-128, math.Min(127, math.Round(v)))
	case FormatUWord:
		return math.Max(0, math.Min(65535, math.Round(v)))
	case FormatSWord:
		return math.Max(-32768, math.Min(32767, math.Round(v)))
	case FormatULong:
		return math.Max(0, math.Min(4294967295, math.Round(v)))
	case FormatSLong:
		return math.Max(-2147483648, math.Min(2147483647, math.Round(v)))
	default:
		return v
	}
}
