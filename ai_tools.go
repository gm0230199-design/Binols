// Deterministic 56-Tool AI Agent Toolkit, Live Token/Cost Estimator, Execution Policy
// (Ask / Plan / Auto-Snapshot), and Persistent .bproj v2 AIChatHistory Bridge (N7)
// for Binols 7.2.2.
//
// All 56 tools execute deterministically in pure Go with zero network calls and
// strict read-only safety unless explicitly approved via RiskyChangeDialog / Snapshot.
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package binols

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// AIAgentPolicy define la política de confirmación del agente multi-paso.
type AIAgentPolicy string

const (
	AIPolicyAsk          AIAgentPolicy = "ask"           // Preguntar antes de cualquier cambio
	AIPolicyPlan         AIAgentPolicy = "plan"          // Generar plan multi-paso sin escribir
	AIPolicyAutoSnapshot AIAgentPolicy = "auto_snapshot" // Snapshot automático en .bproj v2 antes de aplicar
)

// AIToolSpec describe una herramienta determinista disponible para el agente IA.
type AIToolSpec struct {
	Name        string `json:"name"`
	Category    string `json:"category"`
	Description string `json:"description"`
	ReadOnly    bool   `json:"read_only"`
}

// AIToolEnv agrupa el estado vivo del proyecto accesible por las 56 herramientas deterministas.
type AIToolEnv struct {
	Project        *ProyectoBinols
	Ecu            *Ecu
	Img            *MemoryImage
	OrigImg        *MemoryImage
	Perfil         PerfilECU
	ActiveMapIdx   int
	Datalog        *Datalog
	CompareDatalog *Datalog
	Neural         *NeuralEngine
	Catalog        *LocalCatalogIndex
	Consensus      *ConsensusMineReport
	LangCode       string
	DAMOSCache     *DAMOSTranslationCache
	SessionPromptT int
	SessionCompT   int
	Provider       AIProviderID
	Model          string
}

// AIToolResult encapsula la salida estructurada y determinista de una herramienta IA.
type AIToolResult struct {
	ToolName   string `json:"tool_name"`
	OK         bool   `json:"ok"`
	Summary    string `json:"summary"`
	JSONData   string `json:"json_data,omitempty"`
	DurationMs int64  `json:"duration_ms"`
}

// ListAITools devuelve el catálogo completo de 56 herramientas deterministas del agente IA.
func ListAITools() []AIToolSpec {
	return []AIToolSpec{
		// 1. Proyecto & Binario (10)
		{Name: "project_info", Category: "Project", Description: "Summary of active .bproj v2 metadata, versions, SHA-256 and counts", ReadOnly: true},
		{Name: "project_versions_list", Category: "Project", Description: "List all named calibration versions and delta branches", ReadOnly: true},
		{Name: "project_diff_summary", Category: "Project", Description: "Count modified bytes and diff blocks between ORI and MOD", ReadOnly: true},
		{Name: "project_checksum_status", Category: "Project", Description: "Evaluate structural checksum families on active binary", ReadOnly: true},
		{Name: "project_linked_roms", Category: "Project", Description: "List linked ROM references stored in .bproj v2", ReadOnly: true},
		{Name: "project_bookmarks_list", Category: "Project", Description: "List persistent user bookmarks and address comments", ReadOnly: true},
		{Name: "project_dyno_logs", Category: "Project", Description: "List persisted DynoLog entries linked to calibration versions", ReadOnly: true},
		{Name: "project_add_dyno_note", Category: "Project", Description: "Append a structured DynoLog note entry to .bproj v2", ReadOnly: false},
		{Name: "rom_info_segments", Category: "Project", Description: "Inspect ROM base addresses, segment lengths and total size", ReadOnly: true},
		{Name: "rom_search_hex_pattern", Category: "Project", Description: "Search an exact hex byte sequence across the active ROM", ReadOnly: true},

		// 2. Mapas & Topología (12)
		{Name: "maps_list_all", Category: "Maps", Description: "List defined and detected maps with addresses, dims and units", ReadOnly: true},
		{Name: "maps_search_wildcard", Category: "Maps", Description: "Search maps by wildcard or fuzzy query (e.g. *KFZW*, *LDR*)", ReadOnly: true},
		{Name: "maps_by_category", Category: "Maps", Description: "Group all maps by semantic ECU category (BST, TRQ, IGN, INJ, AFR)", ReadOnly: true},
		{Name: "map_details", Category: "Maps", Description: "Full metadata, conversion factor/offset, format and byte order of a map", ReadOnly: true},
		{Name: "map_read_matrix", Category: "Maps", Description: "Read raw/physical 2D cell matrix of a map", ReadOnly: true},
		{Name: "map_stats_summary", Category: "Maps", Description: "Compute min, max, mean, monotonicity and anomaly count of a map", ReadOnly: true},
		{Name: "map_axis_info", Category: "Maps", Description: "Inspect X and Y axis labels, units, addresses and breakpoints", ReadOnly: true},
		{Name: "map_sibling_axes", Category: "Maps", Description: "Find sibling maps sharing the same X or Y axis addresses/dimensions", ReadOnly: true},
		{Name: "map_anomalies_detect", Category: "Maps", Description: "Detect isolated spikes, zero holes or out-of-range cells in a map", ReadOnly: true},
		{Name: "map_compare_ori_mod", Category: "Maps", Description: "Compare Original vs Modified cells of a map (abs & % delta)", ReadOnly: true},
		{Name: "map_find_twins_same_rom", Category: "Maps", Description: "Find structurally identical twin maps inside the same ROM", ReadOnly: true},
		{Name: "map_search_physical_value", Category: "Maps", Description: "Search a physical or raw numeric value ±tolerance across the ROM", ReadOnly: true},

		// 3. Traductor DAMOS Bosch (6)
		{Name: "damos_translate_symbol", Category: "DAMOS", Description: "Translate a Bosch/Continental German symbol offline (<1 ms)", ReadOnly: true},
		{Name: "damos_translate_all_offline", Category: "DAMOS", Description: "Translate all maps in the active ECU to target language offline", ReadOnly: true},
		{Name: "damos_explain_acronym", Category: "DAMOS", Description: "Decompose a Bosch acronym into morphological components", ReadOnly: true},
		{Name: "damos_find_by_function", Category: "DAMOS", Description: "Find maps matching a functional concept (boost, knock, lambda, torque)", ReadOnly: true},
		{Name: "damos_untranslated_count", Category: "DAMOS", Description: "Count maps whose translated name differs from raw German ID", ReadOnly: true},
		{Name: "damos_glossary_lookup", Category: "DAMOS", Description: "Lookup German automotive terms in the embedded morphological glossary", ReadOnly: true},

		// 4. DTCs, Recetas & ECU Suite (8)
		{Name: "dtc_scan_all", Category: "ECU", Description: "Run offline Path A (A2L) + Path B (SAE J2012 binary) DTC scanner", ReadOnly: true},
		{Name: "dtc_lookup_code", Category: "ECU", Description: "Find a specific P/U/B/C DTC code and its enable/disable mask address", ReadOnly: true},
		{Name: "dtc_filter_active", Category: "ECU", Description: "List currently enabled DTC entries in the active binary", ReadOnly: true},
		{Name: "dtc_list_disabled", Category: "ECU", Description: "List currently disabled (zeroed) DTC entries", ReadOnly: true},
		{Name: "recipes_list_catalog", Category: "ECU", Description: "List all 8 built-in 1-click tuning recipes (EGR/DPF/SCR/VMAX/etc.)", ReadOnly: true},
		{Name: "recipes_analyze_project", Category: "ECU", Description: "Analyze which tuning recipes match maps & DTCs in the active ECU", ReadOnly: true},
		{Name: "ecu_profile_detect", Category: "ECU", Description: "Detect ECU family, MCU architecture, endianness and flash layout", ReadOnly: true},
		{Name: "ecu_tricore_rsa_check", Category: "ECU", Description: "Inspect TriCore FADECAFE/CAFEAFFE/DEADBEEF blocks and RSA signatures", ReadOnly: true},

		// 5. Datalogs, Pulls & Live Cell Tracing (8)
		{Name: "datalog_summary", Category: "Telemetry", Description: "Summary of loaded datalog format, duration, sample rate and channels", ReadOnly: true},
		{Name: "datalog_channels_list", Category: "Telemetry", Description: "List normalized datalog channels with min/max/mean and units", ReadOnly: true},
		{Name: "datalog_pulls_summary", Category: "Telemetry", Description: "Summarize WOT pulls (gear, RPM, boost, torque/HP, IAT, AFR, knock)", ReadOnly: true},
		{Name: "datalog_knock_events", Category: "Telemetry", Description: "List timestamps and RPM/Boost where knock retard >= 1.5°KW occurred", ReadOnly: true},
		{Name: "datalog_compare_two_logs", Category: "Telemetry", Description: "Compare Stock vs Stage 1 datalogs (ΔBoost, ΔTorque, ΔHP, ΔIAT, ΔKnock)", ReadOnly: true},
		{Name: "datalog_trace_map_cells", Category: "Telemetry", Description: "Project datalog samples onto active map axes (visited cells & knock)", ReadOnly: true},
		{Name: "datalog_risk_cells", Category: "Telemetry", Description: "List localized map cells where knock/lean alerts occurred", ReadOnly: true},
		{Name: "datalog_neural_absorb_status", Category: "Telemetry", Description: "Run or inspect Neural Engine v3 absorption of loaded datalog", ReadOnly: true},

		// 6. Motor Neuronal v3 & Consenso LEGION (6)
		{Name: "neural_engine_status", Category: "Neural", Description: "Report Neural Engine v3 model version, LoRA sample count and queue", ReadOnly: true},
		{Name: "neural_predict_map", Category: "Neural", Description: "Run 4-head neural inference (ECU, Map class, Format, Anomaly/OOD)", ReadOnly: true},
		{Name: "neural_pending_findings", Category: "Neural", Description: "Count anonymous SchemaVersion=2 FindingRecords queued for Mesh", ReadOnly: true},
		{Name: "catalog_find_twin_projects", Category: "Consensus", Description: "Search local workshop catalog with One-Permutation MinHash", ReadOnly: true},
		{Name: "consensus_mine_twins", Category: "Consensus", Description: "Summarize LEGION consensus clusters, tiers and Δ ± σ", ReadOnly: true},
		{Name: "consensus_explain_map_delta", Category: "Consensus", Description: "Explain mean delta, sigma and agreement % for a specific map", ReadOnly: true},

		// 7. Seguridad, Parches & Informes (6)
		{Name: "patch_preview_changes", Category: "Safety", Description: "Preview modified byte runs ready for portable .bpatch/.rxpatch export", ReadOnly: true},
		{Name: "risk_assess_edit", Category: "Safety", Description: "Evaluate whether an edit requires RiskyChangeDialog confirmation", ReadOnly: true},
		{Name: "obd_unlock_check", Category: "Safety", Description: "Detect BMW/MINI F/G-Series OBD Unlock patch compatibility", ReadOnly: true},
		{Name: "bcm_decode_summary", Category: "Safety", Description: "Inspect Porsche/Continental 16 KB BCM DFlash decoding status", ReadOnly: true},
		{Name: "report_executive_summary", Category: "Safety", Description: "Generate text executive summary of active calibration changes", ReadOnly: true},
		{Name: "ai_session_cost_estimate", Category: "Safety", Description: "Compute live session token usage and estimated USD cost", ReadOnly: true},
	}
}

// ExecuteAITool ejecuta cualquiera de las 56 herramientas deterministas de forma segura y auditada.
func ExecuteAITool(name string, args map[string]string, env *AIToolEnv) AIToolResult {
	t0 := time.Now()
	res := AIToolResult{ToolName: name}
	if env == nil {
		env = &AIToolEnv{}
	}
	if args == nil {
		args = map[string]string{}
	}
	lang := env.LangCode
	if lang == "" {
		lang = "en"
	}

	okJSON := func(summary string, payload any) AIToolResult {
		res.OK = true
		res.Summary = summary
		if payload != nil {
			if b, err := json.Marshal(payload); err == nil {
				res.JSONData = string(b)
			}
		}
		res.DurationMs = time.Since(t0).Milliseconds()
		return res
	}

	resolveMap := func() (*Characteristic, int) {
		if env.Ecu == nil || len(env.Ecu.Caracteristicas) == 0 {
			return nil, -1
		}
		q := strings.TrimSpace(args["map"])
		if q != "" {
			lo := strings.ToLower(q)
			for i := range env.Ecu.Caracteristicas {
				if strings.EqualFold(env.Ecu.Caracteristicas[i].Nombre, q) {
					return &env.Ecu.Caracteristicas[i], i
				}
			}
			for i := range env.Ecu.Caracteristicas {
				if strings.Contains(strings.ToLower(env.Ecu.Caracteristicas[i].Nombre), lo) {
					return &env.Ecu.Caracteristicas[i], i
				}
			}
		}
		if env.ActiveMapIdx >= 0 && env.ActiveMapIdx < len(env.Ecu.Caracteristicas) {
			return &env.Ecu.Caracteristicas[env.ActiveMapIdx], env.ActiveMapIdx
		}
		return &env.Ecu.Caracteristicas[0], 0
	}

	switch name {
	// ---- 1. Project ----
	case "project_info":
		info := map[string]any{"loaded": env.Project != nil, "ecu_maps": 0, "rom_bytes": romTotalLen(env.Img)}
		if env.Ecu != nil {
			info["ecu_maps"] = len(env.Ecu.Caracteristicas)
			info["ecu_name"] = env.Ecu.Nombre
		}
		if env.Project != nil {
			info["name"] = env.Project.Name
			info["format_version"] = env.Project.FormatVersion
			info["versions"] = len(env.Project.Versions)
			info["dyno_logs"] = len(env.Project.DynoLogs)
			info["chat_turns"] = len(env.Project.AIChatHistory)
		}
		return okJSON(fmt.Sprintf("Project maps=%v ROM=%v B", info["ecu_maps"], info["rom_bytes"]), info)

	case "project_versions_list":
		var vers []string
		if env.Project != nil {
			for _, v := range env.Project.Versions {
				vers = append(vers, fmt.Sprintf("%s (diffs=%d)", v.Name, v.DiffCount))
			}
		}
		return okJSON(fmt.Sprintf("%d version(s)", len(vers)), vers)

	case "project_diff_summary":
		diffs := countImgDiffs(env.OrigImg, env.Img)
		return okJSON(fmt.Sprintf("%d modified byte(s)", diffs), map[string]int{"modified_bytes": diffs})

	case "project_checksum_status":
		if env.Img == nil {
			return okJSON("No binary loaded", nil)
		}
		fams := DetectarChecksumsEstructurales(env.Img)
		return okJSON(fmt.Sprintf("%d structural checksum block(s) [%s]", len(fams.Bloques), fams.Familia), fams)

	case "project_linked_roms":
		if env.Project == nil {
			return okJSON("0 linked ROMs", nil)
		}
		return okJSON(fmt.Sprintf("%d linked ROM(s)", len(env.Project.LinkedROMs)), env.Project.LinkedROMs)

	case "project_bookmarks_list":
		if env.Project == nil {
			return okJSON("0 bookmarks", nil)
		}
		return okJSON(fmt.Sprintf("%d bookmark(s)", len(env.Project.Bookmarks)), env.Project.Bookmarks)

	case "project_dyno_logs":
		if env.Project == nil {
			return okJSON("0 dyno logs", nil)
		}
		return okJSON(fmt.Sprintf("%d dyno log(s)", len(env.Project.DynoLogs)), env.Project.DynoLogs)

	case "project_add_dyno_note":
		note := strings.TrimSpace(args["note"])
		if note == "" {
			note = "AI calibration checkpoint"
		}
		entry := DynoLogEntry{
			ID:    fmt.Sprintf("ai-%d", time.Now().Unix()),
			Date:  time.Now().UTC().Format("2006-01-02 15:04"),
			Notes: note,
		}
		if env.Project != nil {
			env.Project.DynoLogs = append(env.Project.DynoLogs, entry)
		}
		return okJSON("Added DynoLog note", entry)

	case "rom_info_segments":
		if env.Img == nil {
			return okJSON("No binary loaded", nil)
		}
		segs := make([]map[string]any, 0, len(env.Img.Segmentos))
		for _, s := range env.Img.Segmentos {
			segs = append(segs, map[string]any{"start": fmt.Sprintf("0x%X", s.Inicio), "bytes": len(s.Bytes)})
		}
		return okJSON(fmt.Sprintf("%d segment(s), %d B total", len(segs), romTotalLen(env.Img)), segs)

	case "rom_search_hex_pattern":
		pat := strings.ReplaceAll(strings.TrimSpace(args["hex"]), " ", "")
		if env.Img == nil || len(pat) < 2 || len(pat)%2 != 0 {
			return okJSON("Provide valid hex pattern", nil)
		}
		needle := make([]byte, len(pat)/2)
		for i := 0; i < len(needle); i++ {
			var b byte
			_, _ = fmt.Sscanf(pat[i*2:i*2+2], "%02x", &b)
			needle[i] = b
		}
		var hits []string
		for _, s := range env.Img.Segmentos {
			for off := 0; off+len(needle) <= len(s.Bytes) && len(hits) < 32; off++ {
				match := true
				for k := range needle {
					if s.Bytes[off+k] != needle[k] {
						match = false
						break
					}
				}
				if match {
					hits = append(hits, fmt.Sprintf("0x%X", s.Inicio+uint64(off)))
				}
			}
		}
		return okJSON(fmt.Sprintf("%d hex hit(s)", len(hits)), hits)

	// ---- 2. Maps ----
	case "maps_list_all":
		if env.Ecu == nil {
			return okJSON("0 maps", nil)
		}
		out := make([]string, 0, minIntTool(50, len(env.Ecu.Caracteristicas)))
		for i, c := range env.Ecu.Caracteristicas {
			if i >= 50 {
				break
			}
			addr := uint64(0)
			if c.Address != nil {
				addr = *c.Address
			}
			out = append(out, fmt.Sprintf("%s @0x%X %v %s", c.Nombre, addr, c.Dims, c.Unit))
		}
		return okJSON(fmt.Sprintf("%d total map(s)", len(env.Ecu.Caracteristicas)), out)

	case "maps_search_wildcard":
		q := strings.ToLower(strings.TrimSpace(args["query"]))
		if env.Ecu == nil {
			return okJSON("0 matches", nil)
		}
		var hits []string
		for _, c := range env.Ecu.Caracteristicas {
			if q == "" || wildcardMatch(q, strings.ToLower(c.Nombre)) || strings.Contains(strings.ToLower(c.Nombre+" "+c.Descripcion), strings.Trim(q, "*")) {
				hits = append(hits, c.Nombre)
				if len(hits) >= 40 {
					break
				}
			}
		}
		return okJSON(fmt.Sprintf("%d matching map(s)", len(hits)), hits)

	case "maps_by_category":
		cats := map[string]int{}
		if env.Ecu != nil {
			for _, c := range env.Ecu.Caracteristicas {
				ci := ClasificarMapa(c)
				cats[ci.Tag]++
			}
		}
		return okJSON(fmt.Sprintf("%d categories", len(cats)), cats)

	case "map_details":
		ch, _ := resolveMap()
		if ch == nil {
			return okJSON("No active map", nil)
		}
		return okJSON(fmt.Sprintf("Map %s (%v, %s)", ch.Nombre, ch.Dims, ch.Unit), ch)

	case "map_read_matrix":
		ch, _ := resolveMap()
		if ch == nil || env.Img == nil {
			return okJSON("No map/binary", nil)
		}
		r, c := mapDimsForTelemetry(*ch)
		if r <= 0 || c <= 0 {
			return okJSON("Scalar/invalid dims", nil)
		}
		mat, _, _, ok := readMapMatrixAndAxesForTelemetry(env.Img, env.Ecu, *ch, r, c)
		if !ok {
			return okJSON("Failed reading matrix", nil)
		}
		return okJSON(fmt.Sprintf("Read %dx%d matrix of %s", r, c, ch.Nombre), mat)

	case "map_stats_summary":
		ch, _ := resolveMap()
		if ch == nil || env.Img == nil {
			return okJSON("No map/binary", nil)
		}
		r, c := mapDimsForTelemetry(*ch)
		mat, _, _, ok := readMapMatrixAndAxesForTelemetry(env.Img, env.Ecu, *ch, r, c)
		if !ok {
			return okJSON("Failed reading map", nil)
		}
		minV, maxV, sumV := math.Inf(1), math.Inf(-1), 0.0
		cnt := 0
		for _, row := range mat {
			for _, v := range row {
				if v < minV {
					minV = v
				}
				if v > maxV {
					maxV = v
				}
				sumV += v
				cnt++
			}
		}
		meanV := sumV / float64(maxIntTool(1, cnt))
		return okJSON(fmt.Sprintf("%s: min=%.2f max=%.2f mean=%.2f", ch.Nombre, minV, maxV, meanV), map[string]float64{"min": minV, "max": maxV, "mean": meanV})

	case "map_axis_info":
		ch, _ := resolveMap()
		if ch == nil {
			return okJSON("No active map", nil)
		}
		return okJSON(fmt.Sprintf("X=%s(%s) Y=%s(%s)", ch.AxisXName, ch.AxisXUnit, ch.AxisYName, ch.AxisYUnit), map[string]any{
			"x_name": ch.AxisXName, "x_unit": ch.AxisXUnit, "x_pts": ch.AxisX,
			"y_name": ch.AxisYName, "y_unit": ch.AxisYUnit, "y_pts": ch.AxisY,
		})

	case "map_sibling_axes":
		ch, idx := resolveMap()
		if ch == nil || env.Ecu == nil {
			return okJSON("0 siblings", nil)
		}
		var sibs []string
		for i, o := range env.Ecu.Caracteristicas {
			if i == idx {
				continue
			}
			sameX := ch.AxisXAddr != nil && o.AxisXAddr != nil && *ch.AxisXAddr == *o.AxisXAddr
			sameY := ch.AxisYAddr != nil && o.AxisYAddr != nil && *ch.AxisYAddr == *o.AxisYAddr
			sameDims := len(ch.Dims) == len(o.Dims) && len(ch.Dims) >= 2 && ch.Dims[0] == o.Dims[0] && ch.Dims[1] == o.Dims[1]
			if sameX || sameY || sameDims {
				sibs = append(sibs, o.Nombre)
				if len(sibs) >= 20 {
					break
				}
			}
		}
		return okJSON(fmt.Sprintf("%d sibling map(s)", len(sibs)), sibs)

	case "map_anomalies_detect":
		ch, _ := resolveMap()
		if ch == nil || env.Img == nil {
			return okJSON("No map/binary", nil)
		}
		r, c := mapDimsForTelemetry(*ch)
		mat, _, _, ok := readMapMatrixAndAxesForTelemetry(env.Img, env.Ecu, *ch, r, c)
		if !ok {
			return okJSON("Could not read map", nil)
		}
		spikes := detectMatrixSpikes(mat)
		return okJSON(fmt.Sprintf("%d spike anomaly(ies) in %s", len(spikes), ch.Nombre), spikes)

	case "map_compare_ori_mod":
		ch, _ := resolveMap()
		if ch == nil || env.Img == nil || env.OrigImg == nil {
			return okJSON("Need active map + ORI/MOD binary", nil)
		}
		r, c := mapDimsForTelemetry(*ch)
		mMod, _, _, ok1 := readMapMatrixAndAxesForTelemetry(env.Img, env.Ecu, *ch, r, c)
		mOri, _, _, ok2 := readMapMatrixAndAxesForTelemetry(env.OrigImg, env.Ecu, *ch, r, c)
		if !ok1 || !ok2 {
			return okJSON("Could not read ORI/MOD matrices", nil)
		}
		changed, maxD := 0, 0.0
		for i := 0; i < r; i++ {
			for j := 0; j < c; j++ {
				d := math.Abs(mMod[i][j] - mOri[i][j])
				if d > 1e-6 {
					changed++
					if d > maxD {
						maxD = d
					}
				}
			}
		}
		return okJSON(fmt.Sprintf("%s: %d changed cell(s), max |Δ|=%.2f", ch.Nombre, changed, maxD), map[string]any{"changed": changed, "max_delta": maxD})

	case "map_find_twins_same_rom":
		ch, idx := resolveMap()
		if ch == nil || env.Img == nil {
			return okJSON("No map/binary", nil)
		}
		twins := BuscarMapasGemelosEnROM(env.Img, env.Ecu, idx, 80.0, true)
		return okJSON(fmt.Sprintf("%d twin map(s) found", len(twins)), twins)

	case "map_search_physical_value":
		if env.Img == nil {
			return okJSON("No binary loaded", nil)
		}
		val := 0.0
		tol := 1.0
		_, _ = fmt.Sscanf(args["value"], "%f", &val)
		if args["tol"] != "" {
			_, _ = fmt.Sscanf(args["tol"], "%f", &tol)
		}
		hits := BuscarValoresNumericos(env.Img, env.Ecu, ValueSearchSpec{
			TargetPhys: val,
			Tolerance:  tol,
			Format:     FormatUWord,
			Factor:     1.0,
			MaxResults: 25,
		})
		return okJSON(fmt.Sprintf("%d numeric hit(s)", len(hits)), hits)

	// ---- 3. DAMOS Translator ----
	case "damos_translate_symbol":
		sym := args["symbol"]
		if sym == "" {
			if ch, _ := resolveMap(); ch != nil {
				sym = ch.Nombre
			}
		}
		tr := TranslateDAMOSSymbolOffline(sym, args["desc"], lang, env.DAMOSCache)
		return okJSON(fmt.Sprintf("%s -> %s (%s)", tr.Symbol, tr.Translated, tr.Source), tr)

	case "damos_translate_all_offline":
		m := TranslateEcuDAMOSBatch(context.Background(), env.Ecu, lang, env.DAMOSCache)
		return okJSON(fmt.Sprintf("Translated %d symbols offline", len(m)), m)

	case "damos_explain_acronym":
		sym := args["symbol"]
		tr := TranslateDAMOSSymbolOffline(sym, "", lang, env.DAMOSCache)
		return okJSON(tr.Translated, tr)

	case "damos_find_by_function":
		fn := strings.ToLower(strings.TrimSpace(args["function"]))
		var hits []string
		if env.Ecu != nil {
			for _, c := range env.Ecu.Caracteristicas {
				tr := TranslateDAMOSSymbolOffline(c.Nombre, c.Descripcion, lang, env.DAMOSCache)
				if strings.Contains(strings.ToLower(c.Nombre+" "+tr.Translated), fn) {
					hits = append(hits, fmt.Sprintf("%s (%s)", c.Nombre, tr.Translated))
					if len(hits) >= 30 {
						break
					}
				}
			}
		}
		return okJSON(fmt.Sprintf("%d map(s) for '%s'", len(hits), fn), hits)

	case "damos_untranslated_count":
		cnt := 0
		if env.Ecu != nil {
			for _, c := range env.Ecu.Caracteristicas {
				tr := TranslateDAMOSSymbolOffline(c.Nombre, c.Descripcion, lang, env.DAMOSCache)
				if !strings.EqualFold(tr.Translated, c.Nombre) {
					cnt++
				}
			}
		}
		return okJSON(fmt.Sprintf("%d translatable Bosch/German symbols", cnt), map[string]int{"translatable": cnt})

	case "damos_glossary_lookup":
		term := strings.ToLower(strings.TrimSpace(args["term"]))
		if v, ok := germanTechTokensEN[term]; ok {
			return okJSON(fmt.Sprintf("%s = %s", term, localizeTechPhrase(v, lang)), map[string]string{"term": term, "en": v, "local": localizeTechPhrase(v, lang)})
		}
		return okJSON("Term not in glossary", nil)

	// ---- 4. DTCs, Recipes, ECU Suite ----
	case "dtc_scan_all":
		if env.Img == nil {
			return okJSON("No binary loaded", nil)
		}
		tbl := DetectarDTCs(env.Img, firstSegBytes(env.OrigImg), env.Ecu)
		if tbl == nil {
			return okJSON("0 DTCs detected", nil)
		}
		return okJSON(fmt.Sprintf("%d DTC(s) scanned offline (%s)", len(tbl.Entries), tbl.Source), tbl)

	case "dtc_lookup_code":
		code := strings.ToUpper(strings.TrimSpace(args["code"]))
		if env.Img == nil {
			return okJSON("No binary loaded", nil)
		}
		tbl := DetectarDTCs(env.Img, firstSegBytes(env.OrigImg), env.Ecu)
		var hits []DTCEntry
		if tbl != nil {
			for _, d := range tbl.Entries {
				if code == "" || strings.EqualFold(d.Code, code) {
					hits = append(hits, d)
				}
			}
		}
		return okJSON(fmt.Sprintf("%d DTC match(es) for %s", len(hits), code), hits)

	case "dtc_filter_active":
		if env.Img == nil {
			return okJSON("0 active DTCs", nil)
		}
		tbl := DetectarDTCs(env.Img, firstSegBytes(env.OrigImg), env.Ecu)
		sum := ContarResumenDTC(tbl)
		return okJSON(fmt.Sprintf("%d active DTC(s)", sum.Active), sum)

	case "dtc_list_disabled":
		if env.Img == nil {
			return okJSON("0 disabled DTCs", nil)
		}
		tbl := DetectarDTCs(env.Img, firstSegBytes(env.OrigImg), env.Ecu)
		var dis []string
		if tbl != nil {
			for _, d := range tbl.Entries {
				if !d.Active {
					dis = append(dis, d.Code)
				}
			}
		}
		return okJSON(fmt.Sprintf("%d disabled DTC(s)", len(dis)), dis)

	case "recipes_list_catalog":
		cat := CatalogoRecetasTuning()
		return okJSON(fmt.Sprintf("%d 1-click tuning recipes", len(cat)), cat)

	case "recipes_analyze_project":
		if env.Img == nil {
			return okJSON("No binary loaded", nil)
		}
		cat := CatalogoRecetasTuning()
		tbl := DetectarDTCs(env.Img, firstSegBytes(env.OrigImg), env.Ecu)
		matched := 0
		for _, r := range cat {
			an := AnalizarRecetaTuning(r.ID, env.Ecu, env.Img, tbl, r.DefaultParam)
			if an != nil && (len(an.Candidates) > 0 || len(an.RelatedDTCIdx) > 0) {
				matched++
			}
		}
		return okJSON(fmt.Sprintf("%d/%d recipes matched active project", matched, len(cat)), map[string]int{"matched": matched, "total": len(cat)})

	case "ecu_profile_detect":
		if env.Img == nil || len(env.Img.Segmentos) == 0 {
			return okJSON("No binary loaded", nil)
		}
		p := DetectarPerfilECU(env.Img.Segmentos[0].Bytes)
		return okJSON(p.Resumen(), p)

	case "ecu_tricore_rsa_check":
		if env.Img == nil || len(env.Img.Segmentos) == 0 {
			return okJSON("No binary loaded", nil)
		}
		buf := env.Img.Segmentos[0].Bytes
		base := env.Img.Segmentos[0].Inicio
		blks := EscanearTriCoreDescriptores(buf, base)
		esTC, alertaRSA := DetectarFirmaTriCoreRSA(buf)
		return okJSON(fmt.Sprintf("TriCore=%v blocks=%d RSA=%v", esTC, len(blks), alertaRSA), map[string]any{"tricore": esTC, "blocks": len(blks), "rsa_alert": alertaRSA})

	// ---- 5. Datalogs & Telemetry ----
	case "datalog_summary":
		if env.Datalog == nil {
			return okJSON("No datalog loaded", nil)
		}
		return okJSON(fmt.Sprintf("%s [%s]: %d samples, %.1f Hz, %d pulls", env.Datalog.Name, env.Datalog.Format, env.Datalog.SampleCount, env.Datalog.SampleRateHz, len(env.Datalog.Pulls)), env.Datalog)

	case "datalog_channels_list":
		if env.Datalog == nil {
			return okJSON("No datalog loaded", nil)
		}
		return okJSON(fmt.Sprintf("%d channels", len(env.Datalog.Channels)), env.Datalog.Channels)

	case "datalog_pulls_summary":
		if env.Datalog == nil {
			return okJSON("No datalog loaded", nil)
		}
		return okJSON(fmt.Sprintf("%d WOT pull(s)", len(env.Datalog.Pulls)), env.Datalog.Pulls)

	case "datalog_knock_events":
		if env.Datalog == nil {
			return okJSON("No datalog loaded", nil)
		}
		ev := 0
		maxK := 0.0
		for r := 0; r < env.Datalog.SampleCount; r++ {
			ks, km := env.Datalog.KnockMagnitudeAt(r)
			if km >= 1.5 || ks >= 2.0 {
				ev++
				if ks > maxK {
					maxK = ks
				}
			}
		}
		return okJSON(fmt.Sprintf("%d knock sample(s), max sum=%.2f°KW", ev, maxK), map[string]any{"events": ev, "max_sum_deg": maxK})

	case "datalog_compare_two_logs":
		if env.Datalog == nil || env.CompareDatalog == nil {
			return okJSON("Load 2 datalogs to compare", nil)
		}
		cmp := CompareDatalogs(env.CompareDatalog, env.Datalog)
		return okJSON(fmt.Sprintf("ΔBoost %+.2f bar | ΔTorque %+.0f Nm | ΔKnock %+.1f°", cmp.DeltaPeakBoost, cmp.DeltaPeakTorque, cmp.DeltaKnockSum), cmp)

	case "datalog_trace_map_cells":
		ch, _ := resolveMap()
		if env.Datalog == nil || ch == nil {
			return okJSON("Need datalog and active map", nil)
		}
		r, c := mapDimsForTelemetry(*ch)
		ov := BuildMapTraceOverlay(env.Datalog, r, c, ch.AxisX, ch.AxisY, ch.AxisXName, ch.AxisYName, 0, env.Datalog.SampleCount-1, env.Datalog.SampleCount/2)
		if ov == nil {
			return okJSON("Could not build trace overlay", nil)
		}
		return okJSON(fmt.Sprintf("Visited %d/%d cells | Knock cells: %d", ov.VisitedCells, r*c, ov.KnockCells), map[string]int{"visited": ov.VisitedCells, "knock_cells": ov.KnockCells})

	case "datalog_risk_cells":
		if env.Datalog == nil {
			return okJSON("No datalog loaded", nil)
		}
		rep := IngestDatalogIntoNeuralEngine(nil, env.Datalog, env.Img, env.Ecu, env.Perfil, 16)
		return okJSON(fmt.Sprintf("%d risk cell(s)", len(rep.RiskCells)), rep.RiskCells)

	case "datalog_neural_absorb_status":
		if env.Datalog == nil {
			return okJSON("No datalog loaded", nil)
		}
		rep := IngestDatalogIntoNeuralEngine(env.Neural, env.Datalog, env.Img, env.Ecu, env.Perfil, 16)
		return okJSON(rep.SummaryLine, rep)

	// ---- 6. Neural & Consensus ----
	case "neural_engine_status":
		if env.Neural == nil || env.Neural.Model == nil {
			return okJSON("Neural Engine not initialized", nil)
		}
		st := map[string]any{
			"model_version":    env.Neural.ModelVersion(),
			"lora_samples":     env.Neural.Model.LocalSamplesCount(),
			"pending_findings": len(env.Neural.PendingFindings()),
		}
		return okJSON(fmt.Sprintf("Neural v3 ver=%d LoRA=%d findings=%d", st["model_version"], st["lora_samples"], st["pending_findings"]), st)

	case "neural_predict_map":
		ch, _ := resolveMap()
		if env.Neural == nil || ch == nil || env.Img == nil {
			return okJSON("Need neural engine + map + binary", nil)
		}
		r, c := mapDimsForTelemetry(*ch)
		mat, _, _, ok := readMapMatrixAndAxesForTelemetry(env.Img, env.Ecu, *ch, r, c)
		if !ok {
			return okJSON("Could not read map", nil)
		}
		wm := buildWaveformMatchFromMatrix(*ch, mat, r, c)
		er := env.Neural.EvaluateWithEnsemble(wm, ch, env.Perfil, nil, romTotalLen(env.Img))
		return okJSON(fmt.Sprintf("Class=%s (%d%%) ECU=%s OOD=%v", er.FinalMapType, er.FinalConf, er.FinalECUFamily, er.IsNewDiscovery), er)

	case "neural_pending_findings":
		cnt := 0
		if env.Neural != nil {
			cnt = len(env.Neural.PendingFindings())
		}
		return okJSON(fmt.Sprintf("%d pending anonymous finding(s)", cnt), map[string]int{"pending": cnt})

	case "catalog_find_twin_projects":
		if env.Catalog == nil || env.Img == nil || len(env.Img.Segmentos) == 0 {
			return okJSON("0 twin projects", nil)
		}
		twins := env.Catalog.FindTwinProjects(env.Img.Segmentos[0].Bytes, env.Perfil.Resumen(), 20.0, 20)
		return okJSON(fmt.Sprintf("%d twin project(s) found", len(twins)), twins)

	case "consensus_mine_twins":
		if env.Consensus == nil {
			return okJSON("No consensus mined yet", nil)
		}
		return okJSON(fmt.Sprintf("%d cluster(s), %d consensus map(s)", len(env.Consensus.Clusters), len(env.Consensus.AllMaps)), env.Consensus)

	case "consensus_explain_map_delta":
		if env.Consensus == nil {
			return okJSON("No consensus mined yet", nil)
		}
		q := strings.ToLower(strings.TrimSpace(args["map"]))
		for _, m := range env.Consensus.AllMaps {
			if q == "" || strings.Contains(strings.ToLower(m.MapName), q) {
				return okJSON(fmt.Sprintf("%s [%s %.0f%%]: Δ=%.2f ± %.2f", m.MapName, m.Tier, m.AgreementPct, m.MeanDelta, m.Sigma), m)
			}
		}
		return okJSON("Map not in consensus report", nil)

	// ---- 7. Safety, Patches, Reports ----
	case "patch_preview_changes":
		if env.OrigImg == nil || env.Img == nil {
			return okJSON("Need ORI and MOD binaries", nil)
		}
		diffs := countImgDiffs(env.OrigImg, env.Img)
		return okJSON(fmt.Sprintf("%d bytes changed ready for .bpatch/.rxpatch", diffs), map[string]int{"changed_bytes": diffs})

	case "risk_assess_edit":
		mapsN, dtcsN := 0, 0
		_, _ = fmt.Sscanf(args["maps"], "%d", &mapsN)
		_, _ = fmt.Sscanf(args["dtcs"], "%d", &dtcsN)
		risky := mapsN > 50 || dtcsN > 10
		return okJSON(fmt.Sprintf("Risky=%v (maps=%d dtcs=%d)", risky, mapsN, dtcsN), map[string]any{"requires_typed_confirm": risky})

	case "obd_unlock_check":
		if env.Img == nil {
			return okJSON("No binary loaded", nil)
		}
		findings := DetectarOBDUnlock(env.Img)
		return okJSON(fmt.Sprintf("OBD Unlock matches=%d", len(findings)), findings)

	case "bcm_decode_summary":
		if env.Img == nil || len(env.Img.Segmentos) == 0 {
			return okJSON("No binary loaded", nil)
		}
		bcm := DecodificarBCM(env.Img.Segmentos[0].Bytes)
		if bcm == nil || !bcm.Detected {
			return okJSON("Not a 16KB Porsche BCM DFlash", nil)
		}
		return okJSON(fmt.Sprintf("BCM VIN=%s ValidBlocks=%d/%d", bcm.VIN, bcm.ValidBlocks, len(bcm.Blocks)), bcm)

	case "report_executive_summary":
		summary := fmt.Sprintf("ECU=%s | Maps=%d | Diffs=%d B | Pulls=%d",
			env.Perfil.Resumen(),
			func() int {
				if env.Ecu == nil {
					return 0
				}
				return len(env.Ecu.Caracteristicas)
			}(),
			countImgDiffs(env.OrigImg, env.Img),
			func() int {
				if env.Datalog == nil {
					return 0
				}
				return len(env.Datalog.Pulls)
			}(),
		)
		return okJSON(summary, map[string]string{"summary": summary})

	case "ai_session_cost_estimate":
		cost := EstimateAICostUSD(env.Provider, env.Model, env.SessionPromptT, env.SessionCompT)
		chip := FormatTokenCostChip(env.Provider, env.Model, env.SessionPromptT, env.SessionCompT)
		return okJSON(chip, map[string]any{"prompt_tokens": env.SessionPromptT, "completion_tokens": env.SessionCompT, "usd": cost})

	default:
		res.OK = false
		res.Summary = fmt.Sprintf("Unknown AI tool: %s", name)
		res.DurationMs = time.Since(t0).Milliseconds()
		return res
	}
}

// EstimateAICostUSD calcula el coste estimado en USD según proveedor/modelo y tokens consumidos.
func EstimateAICostUSD(provider AIProviderID, model string, promptTokens, completionTokens int) float64 {
	if promptTokens <= 0 && completionTokens <= 0 {
		return 0
	}
	if p, ok := FindAIProviderPreset(provider); ok && (p.LocalOffline || p.FreeTier) {
		return 0
	}
	lo := strings.ToLower(model)
	var inPer1M, outPer1M float64
	switch provider {
	case AIProviderDeepSeek:
		inPer1M, outPer1M = 0.27, 1.10
		if strings.Contains(lo, "reasoner") {
			inPer1M, outPer1M = 0.55, 2.19
		}
	case AIProviderAnthropic:
		inPer1M, outPer1M = 3.00, 15.00
		if strings.Contains(lo, "haiku") {
			inPer1M, outPer1M = 0.80, 4.00
		}
	case AIProviderOpenAI:
		inPer1M, outPer1M = 0.40, 1.60
		if strings.Contains(lo, "5") || strings.Contains(lo, "4.1") && !strings.Contains(lo, "mini") {
			inPer1M, outPer1M = 2.00, 8.00
		}
	default:
		inPer1M, outPer1M = 0.50, 1.50
	}
	return (float64(promptTokens)*inPer1M + float64(completionTokens)*outPer1M) / 1_000_000.0
}

// FormatTokenCostChip formatea el chip compacto en vivo de tokens, coste y herramientas.
func FormatTokenCostChip(provider AIProviderID, model string, promptTokens, completionTokens int) string {
	tot := promptTokens + completionTokens
	cost := EstimateAICostUSD(provider, model, promptTokens, completionTokens)
	if cost <= 0 {
		return fmt.Sprintf("Tokens: %d (Free/$0.00) | Tools: %d", tot, len(ListAITools()))
	}
	return fmt.Sprintf("Tokens: %d (~$%.4f) | Tools: %d", tot, cost, len(ListAITools()))
}

// AppendAIChatTurnToProject persiste un turno de chat en ProyectoBinols.AIChatHistory (.bproj v2).
func AppendAIChatTurnToProject(proj *ProyectoBinols, role, content string, provider AIProviderID, model string, tokens int) {
	if proj == nil || strings.TrimSpace(content) == "" {
		return
	}
	proj.AIChatHistory = append(proj.AIChatHistory, AIChatTurn{
		Role:       role,
		Content:    content,
		Timestamp:  time.Now().UTC().Format(time.RFC3339),
		Provider:   string(provider),
		Model:      model,
		TokensUsed: tokens,
	})
	if len(proj.AIChatHistory) > 100 {
		proj.AIChatHistory = proj.AIChatHistory[len(proj.AIChatHistory)-100:]
	}
	proj.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
}

func firstSegBytes(img *MemoryImage) []byte {
	if img == nil || len(img.Segmentos) == 0 {
		return nil
	}
	return img.Segmentos[0].Bytes
}

func romTotalLen(img *MemoryImage) int {
	if img == nil {
		return 0
	}
	tot := 0
	for _, s := range img.Segmentos {
		tot += len(s.Bytes)
	}
	return tot
}

func countImgDiffs(ori, mod *MemoryImage) int {
	if ori == nil || mod == nil || len(ori.Segmentos) == 0 || len(mod.Segmentos) == 0 {
		return 0
	}
	a := ori.Segmentos[0].Bytes
	b := mod.Segmentos[0].Bytes
	lim := len(a)
	if len(b) < lim {
		lim = len(b)
	}
	cnt := 0
	for i := 0; i < lim; i++ {
		if a[i] != b[i] {
			cnt++
		}
	}
	return cnt
}

func wildcardMatch(pattern, text string) bool {
	ok, err := filepath.Match(pattern, text)
	if err != nil {
		return strings.Contains(text, strings.Trim(pattern, "*"))
	}
	return ok
}

func detectMatrixSpikes(mat [][]float64) [][2]int {
	rows := len(mat)
	if rows < 3 || len(mat[0]) < 3 {
		return nil
	}
	cols := len(mat[0])
	var out [][2]int
	for r := 1; r < rows-1; r++ {
		for c := 1; c < cols-1; c++ {
			nbAvg := (mat[r-1][c] + mat[r+1][c] + mat[r][c-1] + mat[r][c+1]) / 4.0
			diff := math.Abs(mat[r][c] - nbAvg)
			if nbAvg > 1 && diff/math.Abs(nbAvg) > 0.35 {
				out = append(out, [2]int{r, c})
			}
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i][0] != out[j][0] {
			return out[i][0] < out[j][0]
		}
		return out[i][1] < out[j][1]
	})
	return out
}

func minIntTool(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func maxIntTool(a, b int) int {
	if a > b {
		return a
	}
	return b
}
