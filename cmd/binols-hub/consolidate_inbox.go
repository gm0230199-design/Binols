// Batch offline/CI consolidator for Cloudflare KV inbox contributions.
// Verifies Ed25519 + SHA-256 PoW, applies Byzantine-resilient Trimmed Mean + Golden Gatekeeper,
// deduplicates quorum-approved rules/templates, and signs the next monotonic latest.bpack.
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0
package main

import (
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"binols"
	"binols/hub"
	"binols/neural"
)

type inboxConsolidateReport struct {
	Published      bool     `json:"published"`
	BaseVersion    uint64   `json:"base_version"`
	NewVersion     uint64   `json:"new_version"`
	TotalFiles     int      `json:"total_files"`
	ValidContribs  int      `json:"valid_contribs"`
	RejectedFiles  int      `json:"rejected_files"`
	DeltasApplied  int      `json:"deltas_applied"`
	RejectedCosine int      `json:"rejected_cosine,omitempty"`
	MasterFP32Used bool     `json:"master_fp32_used,omitempty"`
	AddedECU       int      `json:"added_ecu"`
	AddedChecksums int      `json:"added_checksums"`
	AddedTemplates int      `json:"added_templates"`
	GatekeeperNote string   `json:"gatekeeper_note,omitempty"`
	ConsumedFiles  []string `json:"consumed_files,omitempty"`
}

func runConsolidateInbox(args []string) error {
	fs := flag.NewFlagSet("consolidate-inbox", flag.ExitOnError)
	basePackPath := fs.String("base-pack", "", "ruta al latest.bpack vigente")
	inboxDir := fs.String("inbox-dir", "", "directorio con archivos .json descargados de Cloudflare KV")
	outPath := fs.String("out", "latest.bpack", "ruta de salida del nuevo .bpack firmado")
	masterFP32Path := fs.String("master-fp32", "", "opcional: checkpoint maestro FP32 (.bnn) para evitar pérdida generacional INT8")
	reportPath := fs.String("report", "", "opcional: ruta JSON de resumen de consolidación")
	keyPath := fs.String("key", "", "ruta a clave privada Ed25519 (.hex); si vacío usa env BINOLS_SIGNING_PRIVATE_HEX")
	qMin := fs.Int("quorum-min", 2, "quórum mínimo de nodos distintos para aceptar reglas o deltas")
	powBits := fs.Int("pow-bits", binols.DefaultHubPoWDifficulty, "dificultad mínima PoW en bits")
	validDays := fs.Int("valid-days", 180, "días de validez del pack firmado (anti-freeze)")
	mergeScale := fs.Float64("merge-scale", 0.35, "factor de amortiguación (0..1] al fusionar ΔW federado en el modelo maestro")
	minCosine := fs.Float64("min-cosine", 0.10, "umbral mínimo de similitud coseno contra la mediana (defensa Bizantina)")
	baseWindow := fs.Uint64("base-window", 1, "ventana de versiones base aceptadas [V-window..V] para deltas rezagados")
	_ = fs.Parse(args)

	if strings.TrimSpace(*basePackPath) == "" || strings.TrimSpace(*inboxDir) == "" {
		return fmt.Errorf("consolidate-inbox: se requieren --base-pack y --inbox-dir")
	}

	priv, err := loadSigningKeyForCI(*keyPath)
	if err != nil {
		return err
	}
	pub := priv.Public().(ed25519.PublicKey)

	// 1. Cargar pack base verificado (acepta clave activa + claves de confianza por defecto)
	defKeys, err := binols.DefaultTrustedPublicKeys(hex.EncodeToString(pub))
	if err != nil {
		return err
	}
	baseBytes, err := os.ReadFile(*basePackPath)
	if err != nil {
		return fmt.Errorf("consolidate-inbox: leer base-pack: %w", err)
	}
	basePack, err := binols.VerifyAndParseCompatPack(baseBytes, binols.CompatVerifyOptions{
		TrustedKeys:  defKeys,
		MinVersion:   1,
		AllowExpired: true,
	})
	if err != nil {
		return fmt.Errorf("consolidate-inbox: base-pack inválido: %w", err)
	}
	if basePack.Model == nil {
		return fmt.Errorf("consolidate-inbox: base-pack no contiene model.bnn")
	}

	rep := inboxConsolidateReport{
		BaseVersion: basePack.Manifest.PackVersion,
		NewVersion:  basePack.Manifest.PackVersion,
	}

	// Si existe un checkpoint maestro FP32 compatible, usarlo como base sin pérdida de cuantización INT8.
	masterModel := basePack.Model
	if mp := strings.TrimSpace(*masterFP32Path); mp != "" {
		if mBytes, rErr := os.ReadFile(mp); rErr == nil && len(mBytes) > 0 {
			if loadedFP32, _, lErr := neural.LoadBNN(mBytes, neural.LoadOptions{}); lErr == nil &&
				loadedFP32 != nil && loadedFP32.SchemaVersion() == basePack.Model.SchemaVersion() {
				loadedFP32.ModelVersion = basePack.Manifest.PackVersion
				masterModel = loadedFP32
				rep.MasterFP32Used = true
			}
		}
	}

	minBaseVer := uint64(1)
	if basePack.Manifest.PackVersion > *baseWindow {
		minBaseVer = basePack.Manifest.PackVersion - *baseWindow
	}

	// 2. Leer y verificar criptográficamente todas las contribuciones en inbox-dir
	entries, err := os.ReadDir(*inboxDir)
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("consolidate-inbox: leer inbox-dir: %w", err)
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })

	var deltas []*neural.LoRADelta
	deltaNodes := map[string]bool{}
	ecuVotes := map[string]map[string]bool{}
	ecuByKey := map[string]binols.ECUProfileRule{}
	csVotes := map[string]map[string]bool{}
	csByKey := map[string]binols.PluginChecksumArchivo{}
	tplVotes := map[string]map[string]bool{}
	tplByKey := map[string]binols.MapTemplateRule{}

	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(strings.ToLower(e.Name()), ".json") {
			continue
		}
		rep.TotalFiles++
		p := filepath.Join(*inboxDir, e.Name())
		raw, rErr := os.ReadFile(p)
		if rErr != nil {
			rep.RejectedFiles++
			continue
		}
		var w binols.HubContributionWire
		if err := json.Unmarshal(raw, &w); err != nil {
			rep.RejectedFiles++
			continue
		}
		// En batch diario/semanal usamos w.TimestampUnix como referencia porque el borde Cloudflare
		// ya validó la ventana ±15 min en el instante exacto de recepción.
		if err := binols.VerifyContributionProof(
			w.NodeID, w.NodePubKeyHex, w.SignatureHex,
			w.BaseVersion, w.TimestampUnix, w.PoWNonce,
			w.Delta, w.ECUProposals, w.Checksums, w.Templates,
			w.TimestampUnix, *powBits,
		); err != nil {
			rep.RejectedFiles++
			continue
		}

		rep.ValidContribs++
		rep.ConsumedFiles = append(rep.ConsumedFiles, e.Name())

		if w.Delta != nil &&
			w.BaseVersion >= minBaseVer && w.BaseVersion <= basePack.Manifest.PackVersion &&
			w.Delta.SchemaVersion == masterModel.SchemaVersion() &&
			!deltaNodes[w.NodeID] {
			deltaNodes[w.NodeID] = true
			deltas = append(deltas, w.Delta)
		}
		for _, r := range w.ECUProposals {
			if clean, ok := binols.SanitizeECUProfileProposal(r); ok {
				k := strings.ToLower(clean.ID + "|" + clean.Fabricante + "|" + clean.Familia)
				if ecuVotes[k] == nil {
					ecuVotes[k] = map[string]bool{}
				}
				ecuVotes[k][w.NodeID] = true
				ecuByKey[k] = clean
			}
		}
		for _, cs := range w.Checksums {
			if clean, ok := binols.SanitizeChecksumProposal(cs); ok {
				b, _ := json.Marshal(clean)
				k := string(b)
				if csVotes[k] == nil {
					csVotes[k] = map[string]bool{}
				}
				csVotes[k][w.NodeID] = true
				csByKey[k] = clean
			}
		}
		for _, t := range w.Templates {
			if clean, ok := binols.SanitizeMapTemplateProposal(t); ok {
				k := strings.ToLower(fmt.Sprintf("%s|%d|%dx%d|%s", clean.ECUFamily, clean.MapClass, clean.Rows, clean.Cols, clean.Format))
				if tplVotes[k] == nil {
					tplVotes[k] = map[string]bool{}
				}
				tplVotes[k][w.NodeID] = true
				tplByKey[k] = clean
			}
		}
	}

	quorum := *qMin
	if quorum < 1 {
		quorum = 1
	}

	// 3. Evaluar consolidación de deltas en espacio efectivo ΔW (cero término cruzado) + Trimmed Mean + Golden Gatekeeper (INT8 real)
	modelOut := masterModel
	stepScale := float32(*mergeScale)
	if stepScale <= 0 || stepScale > 1.0 {
		stepScale = 0.35
	}
	if len(deltas) >= quorum {
		aggDW, aggRep, aggErr := hub.AggregateEffectiveDeltaW(deltas, minBaseVer, basePack.Manifest.PackVersion, 0.20, *minCosine, masterModel)
		rep.RejectedCosine = aggRep.RejectedCosine
		if aggErr == nil && aggDW != nil {
			rawBase, sErr := neural.SaveBNN(masterModel, neural.SaveOptions{QuantMode: neural.QuantFP32})
			if sErr == nil {
				if cand, _, lErr := neural.LoadBNN(rawBase, neural.LoadOptions{}); lErr == nil {
					if mergeErr := cand.MergeEffectiveDeltaW(aggDW, stepScale); mergeErr == nil {
						evalModel := cand
						if rawInt8, qErr := neural.SaveBNN(cand, neural.SaveOptions{QuantMode: neural.QuantInt8}); qErr == nil {
							if qClone, _, qlErr := neural.LoadBNN(rawInt8, neural.LoadOptions{}); qlErr == nil {
								evalModel = qClone
							}
						}
						golden := hub.DefaultGoldenCases()
						baseMetrics := hub.EvaluateGolden(basePack.Model, golden)
						candMetrics := hub.EvaluateGolden(evalModel, golden)
						if gkErr := hub.PassesGatekeeper(baseMetrics, candMetrics); gkErr == nil {
							modelOut = cand
							rep.DeltasApplied = aggRep.AcceptedCount
							rep.GatekeeperNote = fmt.Sprintf("PASS (base=%.1f%% blind=%.1f%% -> cand=%.1f%% blind=%.1f%% scale=%.2f)",
								baseMetrics.MapAccuracy*100, baseMetrics.BlindMapAccuracy*100,
								candMetrics.MapAccuracy*100, candMetrics.BlindMapAccuracy*100, stepScale)
						} else {
							rep.GatekeeperNote = "REJECTED: " + gkErr.Error()
						}
					}
				}
			}
		} else if aggErr != nil {
			rep.GatekeeperNote = "AGG_SKIP: " + aggErr.Error()
		}
	}

	// 4. Promover reglas/plantillas que alcancen quórum y no existan ya en el pack base
	ecuOut := append([]binols.ECUProfileRule(nil), basePack.ECUProfiles...)
	ecuSeen := map[string]bool{}
	for _, r := range ecuOut {
		ecuSeen[strings.ToLower(r.ID+"|"+r.Fabricante+"|"+r.Familia)] = true
	}
	for k, voters := range ecuVotes {
		if len(voters) >= quorum && !ecuSeen[k] {
			ecuSeen[k] = true
			ecuOut = append(ecuOut, ecuByKey[k])
			rep.AddedECU++
		}
	}

	csOut := append([]binols.PluginChecksumArchivo(nil), basePack.ChecksumRules...)
	csSeen := map[string]bool{}
	for _, c := range csOut {
		b, _ := json.Marshal(c)
		csSeen[string(b)] = true
	}
	for k, voters := range csVotes {
		if len(voters) >= quorum && !csSeen[k] {
			csSeen[k] = true
			csOut = append(csOut, csByKey[k])
			rep.AddedChecksums++
		}
	}

	tplOut := append([]binols.MapTemplateRule(nil), basePack.MapTemplates...)
	tplSeen := map[string]bool{}
	for _, t := range tplOut {
		tplSeen[strings.ToLower(fmt.Sprintf("%s|%d|%dx%d|%s", t.ECUFamily, t.MapClass, t.Rows, t.Cols, t.Format))] = true
	}
	for k, voters := range tplVotes {
		if len(voters) >= quorum && !tplSeen[k] {
			tplSeen[k] = true
			tplOut = append(tplOut, tplByKey[k])
			rep.AddedTemplates++
		}
	}

	// 5. Publicar nueva versión SOLO si hubo mejoras aceptadas
	if rep.DeltasApplied > 0 || rep.AddedECU > 0 || rep.AddedChecksums > 0 || rep.AddedTemplates > 0 {
		newVer := basePack.Manifest.PackVersion + 1
		modelOut.ModelVersion = newVer
		now := time.Now().UTC()
		zipBytes, _, err := binols.BuildSignedCompatPack(binols.CompatPackInput{
			PackVersion:   newVer,
			IssuedAt:      now,
			ExpiresAt:     now.Add(time.Duration(*validDays) * 24 * time.Hour),
			KeyID:         "binols-auto-ed25519",
			Notes:         fmt.Sprintf("Daily federated consolidation v%d (deltas=%d, ecu=+%d, cs=+%d, tpl=+%d)", newVer, rep.DeltasApplied, rep.AddedECU, rep.AddedChecksums, rep.AddedTemplates),
			Model:         modelOut,
			QuantMode:     neural.QuantInt8,
			ECUProfiles:   ecuOut,
			ChecksumRules: csOut,
			MapTemplates:  tplOut,
		}, priv)
		if err != nil {
			return fmt.Errorf("consolidate-inbox: firmar pack v%d: %w", newVer, err)
		}
		if err := os.WriteFile(*outPath, zipBytes, 0o644); err != nil {
			return fmt.Errorf("consolidate-inbox: escribir %s: %w", *outPath, err)
		}
		// Persistir checkpoint maestro FP32 actualizado si --master-fp32 fue especificado
		if mp := strings.TrimSpace(*masterFP32Path); mp != "" {
			if fp32Bytes, fErr := neural.SaveBNN(modelOut, neural.SaveOptions{
				QuantMode: neural.QuantFP32,
				SignKey:   priv,
			}); fErr == nil {
				_ = os.WriteFile(mp, fp32Bytes, 0o644)
			}
		}
		rep.Published = true
		rep.NewVersion = newVer
	}

	repBytes, _ := json.MarshalIndent(rep, "", "  ")
	if strings.TrimSpace(*reportPath) != "" {
		if err := os.WriteFile(*reportPath, repBytes, 0o644); err != nil {
			return err
		}
	}
	fmt.Println(string(repBytes))
	return nil
}

func loadSigningKeyForCI(keyPath string) (ed25519.PrivateKey, error) {
	if strings.TrimSpace(keyPath) != "" {
		return loadPrivateKeyHex(keyPath)
	}
	envHex := strings.TrimSpace(os.Getenv("BINOLS_SIGNING_PRIVATE_HEX"))
	if envHex == "" {
		return nil, fmt.Errorf("se requiere --key <file> o variable de entorno BINOLS_SIGNING_PRIVATE_HEX")
	}
	raw, err := hex.DecodeString(envHex)
	if err != nil || len(raw) != ed25519.PrivateKeySize {
		return nil, fmt.Errorf("BINOLS_SIGNING_PRIVATE_HEX inválida (se esperan 128 chars hex)")
	}
	return ed25519.PrivateKey(raw), nil
}
