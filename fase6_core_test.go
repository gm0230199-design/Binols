package binols

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"binols/neural"
)

func TestDAMOSTranslatorOfflineMorphologicalAndCache(t *testing.T) {
	cachePath := filepath.Join(t.TempDir(), "damos_cache.json")
	cache := NewDAMOSTranslationCache(cachePath)

	// Símbolos exactos Bosch en ES y EN
	r1 := TranslateDAMOSSymbolOffline("KFMIOP", "", "es", cache)
	if !strings.Contains(strings.ToLower(r1.Translated), "par motor") {
		t.Fatalf("expected Spanish torque translation for KFMIOP, got %+v", r1)
	}
	r2 := TranslateDAMOSSymbolOffline("LDRXN", "", "en", cache)
	if !strings.Contains(strings.ToLower(r2.Translated), "boost") {
		t.Fatalf("expected English boost translation for LDRXN, got %+v", r2)
	}
	// Descomposición morfológica de símbolo alemán compuesto
	r3 := TranslateDAMOSSymbolOffline("KFLDR_Ladedruckbegrenzung", "Abgastemperatur", "es", cache)
	if !strings.Contains(strings.ToLower(r3.Translated), "turbo") && !strings.Contains(strings.ToLower(r3.Translated), "limitador") {
		t.Fatalf("expected morphological German translation, got %+v", r3)
	}

	// Benchmark batch 500 mapas < 50 ms
	ecu := &Ecu{Nombre: "Bench"}
	syms := []string{"KFMIOP", "KFMIRL", "LDRXN", "KFLBTS", "LAMFA", "KFZW", "CWMDAPP", "NMAX", "VMAX", "SVBL"}
	for i := 0; i < 500; i++ {
		ecu.Caracteristicas = append(ecu.Caracteristicas, Characteristic{Nombre: syms[i%len(syms)]})
	}
	t0 := time.Now()
	m := TranslateEcuDAMOSBatch(context.Background(), ecu, "es", cache)
	if time.Since(t0) > 50*time.Millisecond || len(m) != len(syms) {
		t.Fatalf("batch translation failed/slow: %v len=%d", time.Since(t0), len(m))
	}

	// Caché persistente
	cache.Set("es", "CUSTOM_SYM", "Mapa Personalizado IA")
	if err := cache.Save(); err != nil {
		t.Fatalf("cache.Save failed: %v", err)
	}
	cache2 := NewDAMOSTranslationCache(cachePath)
	r4 := TranslateDAMOSSymbolOffline("CUSTOM_SYM", "", "es", cache2)
	if r4.Source != "cache" || r4.Translated != "Mapa Personalizado IA" {
		t.Fatalf("expected cached translation, got %+v", r4)
	}

	// Limpieza de sufijos compuestos con dimensiones y etiquetas [RAW] / [NN 99%]
	rComp := TranslateDAMOSSymbolOffline("EGR / Air Mass (16x16) [RAW]", "", "es", cache)
	if strings.Contains(rComp.Translated, "[RAW]") || strings.Contains(rComp.Translated, "( /") || !strings.Contains(rComp.Translated, "Masa de Aire") {
		t.Fatalf("expected clean Spanish compound DAMOS translation without [RAW] or stray slash, got %+v", rComp)
	}
	rNN := TranslateDAMOSSymbolOffline("RPM / Speed Limiter (16x16) [NN 99%]", "", "es", cache)
	if strings.Contains(rNN.Translated, "[NN") || strings.Contains(rNN.Translated, "(16x16)") || !strings.Contains(rNN.Translated, "Limitador") {
		t.Fatalf("expected clean Spanish NN map translation, got %+v", rNN)
	}

	// Modos de visualización en explorador
	if got := FormatMapExplorerLabel("KFMIOP", "Mapa de Par Motor Óptimo", DAMOSDisplayBoth); got != "KFMIOP — Mapa de Par Motor Óptimo" {
		t.Fatalf("unexpected Both display label: %s", got)
	}
}

func TestCatalogIndexMinHashTwinFinderAndLEGIONConsensusToNeural(t *testing.T) {
	pairs, ecu, orig := GenerateDemoWorkshopConsensus()

	// 1. One-Permutation MinHash TwinFinder sobre carpeta real temporal
	dir := t.TempDir()
	for _, p := range pairs {
		_ = os.WriteFile(filepath.Join(dir, strings.TrimSuffix(p.Name, ".bproj")+".bin"), p.ModBytes, 0o600)
	}
	idxPath := filepath.Join(t.TempDir(), "catalog_index.json")
	idx := LoadCatalogIndex(idxPath)
	added, _, err := idx.ScanLocalDirectory(context.Background(), dir, 50)
	if err != nil || added != 5 {
		t.Fatalf("ScanLocalDirectory expected 5 added, got %d err=%v", added, err)
	}
	if err := idx.Save(idxPath); err != nil {
		t.Fatalf("catalog Save failed: %v", err)
	}
	twins := idx.FindTwinProjects(orig, "", 30.0, 10)
	if len(twins) < 4 {
		t.Fatalf("expected >=4 MinHash twin projects, got %d", len(twins))
	}
	if twins[0].JaccardPct < 50.0 {
		t.Fatalf("expected high MinHash similarity for near-identical ROMs, got %.1f%%", twins[0].JaccardPct)
	}

	// 2. Minería de Consenso LEGION (Jaccard clustering + Δ ± σ + Tiers)
	rep := MineWorkshopConsensus(pairs, ecu)
	if rep.TotalProjects != 5 || len(rep.Clusters) < 2 || len(rep.AllMaps) < 3 {
		t.Fatalf("unexpected LEGION consensus report: %+v", rep)
	}
	foundUnanimous := false
	for _, m := range rep.AllMaps {
		if m.MapName == "LDRXN" && m.Tier == TierUnanimous && m.MeanDelta > 200 {
			foundUnanimous = true
		}
	}
	if !foundUnanimous {
		t.Fatalf("expected LDRXN to be Unanimous with mean delta >200, got %+v", rep.AllMaps)
	}

	// 3. Aplicación atómica con deslizador de consenso mínimo + verificación de bytes
	img := &MemoryImage{Segmentos: []Segmento{{Inicio: 0, Bytes: append([]byte(nil), orig...)}}}
	am, ac, backups, err := ApplyConsensusToROM(img, rep.AllMaps, 95.0)
	if err != nil || am < 2 || ac == 0 || len(backups) != ac {
		t.Fatalf("ApplyConsensusToROM failed: maps=%d cells=%d backups=%d err=%v", am, ac, len(backups), err)
	}

	// 4. Alimentación directa al Motor Neuronal v3 (LoRA + FindingRecord anónimo v2)
	ne := NewBootstrappedNeuralEngine()
	beforeLoRA := ne.Model.LocalSamplesCount()
	feed := FeedConsensusIntoNeuralEngine(ne, rep, img, ecu, PerfilECU{Familia: "Bosch MED17"}, 75.0)
	if feed.MapsFed < 2 || feed.LoRASamplesNow <= beforeLoRA {
		t.Fatalf("expected LEGION consensus to train Neural Engine LoRA, got %+v", feed)
	}
	fQueue := ne.PendingFindings()
	if len(fQueue) == 0 || fQueue[0].SchemaVersion != neural.FeatureSchemaVersion {
		t.Fatalf("expected anonymous FindingRecord SchemaVersion=%d, got %d", neural.FeatureSchemaVersion, len(fQueue))
	}
}

func TestAIToolkit56ToolsCostChipAndBProjChatPersistence(t *testing.T) {
	tools := ListAITools()
	if len(tools) < 55 {
		t.Fatalf("expected >= 55 deterministic AI tools, got %d", len(tools))
	}

	pairs, ecu, orig := GenerateDemoWorkshopConsensus()
	rep := MineWorkshopConsensus(pairs, ecu)
	img := &MemoryImage{Segmentos: []Segmento{{Inicio: 0, Bytes: append([]byte(nil), orig...)}}}
	origImg := &MemoryImage{Segmentos: []Segmento{{Inicio: 0, Bytes: append([]byte(nil), orig...)}}}
	proj := &ProyectoBinols{Name: "Fase6Test", FormatVersion: BProjFormatVersion}
	dl := GenerateDemoDatalog(true)
	ne := NewBootstrappedNeuralEngine()

	env := &AIToolEnv{
		Project:        proj,
		Ecu:            ecu,
		Img:            img,
		OrigImg:        origImg,
		Perfil:         PerfilECU{Familia: "Bosch MED17"},
		ActiveMapIdx:   0,
		Datalog:        dl,
		CompareDatalog: GenerateDemoDatalog(false),
		Neural:         ne,
		Consensus:      &rep,
		LangCode:       "es",
		SessionPromptT: 1500,
		SessionCompT:   500,
		Provider:       AIProviderOpenAI,
		Model:          "gpt-4.1-mini",
	}

	// Ejecutar TODAS las 56 herramientas y verificar que ninguna falle ni haga panic
	for _, spec := range tools {
		res := ExecuteAITool(spec.Name, map[string]string{"query": "*LDR*", "symbol": "KFMIOP", "term": "ladedruck"}, env)
		if !res.OK {
			t.Fatalf("tool %q returned OK=false: %s", spec.Name, res.Summary)
		}
	}

	// Coste y chip
	cost := EstimateAICostUSD(AIProviderOpenAI, "gpt-4.1-mini", 10000, 5000)
	if cost <= 0 {
		t.Fatalf("expected positive USD cost for OpenAI BYOK, got %f", cost)
	}
	if freeCost := EstimateAICostUSD(AIProviderOllama, "qwen2.5:7b", 10000, 5000); freeCost != 0 {
		t.Fatalf("expected $0.00 cost for local Ollama, got %f", freeCost)
	}
	chip := FormatTokenCostChip(AIProviderOpenAI, "gpt-4.1-mini", 1500, 500)
	if !strings.Contains(chip, "2000") || !strings.Contains(chip, "56") {
		t.Fatalf("unexpected token/cost chip: %s", chip)
	}

	// Persistencia en .bproj v2
	AppendAIChatTurnToProject(proj, "user", "Analiza LDRXN", AIProviderOpenAI, "gpt-4.1-mini", 0)
	AppendAIChatTurnToProject(proj, "assistant", "LDRXN OK", AIProviderOpenAI, "gpt-4.1-mini", 320)
	if len(proj.AIChatHistory) != 2 || proj.AIChatHistory[1].TokensUsed != 320 {
		t.Fatalf("expected 2 persisted AI chat turns in .bproj v2, got %+v", proj.AIChatHistory)
	}
}
