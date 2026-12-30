// binols-train — Pure-Go Zero-Trust ECU Corpus Extractor & Neural Trainer (CGO_ENABLED=0, 0 deps).
//
// Security & Anti-Prompt-Injection guarantees:
//   - Parses ONLY whitelisted calibration files (.xdf, .xml, .a2l, .bin, .ori).
//   - Disables XML entity expansion (zero XXE / billion-laughs surface).
//   - Extracts ONLY anonymous 64-float mathematical feature vectors and closed-set integer class IDs.
//   - Never emits raw third-party text into models, templates, prompts, or binaries.
//   - Performs 80/20 stratified validation + Golden Gatekeeper comparison (v1 vs v2).
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"encoding/xml"
	"flag"
	"fmt"
	"io"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"binols"
	"binols/neural"
)

type corpusRecord struct {
	GroupKey      string           // clave de archivo .bin/.xdf/.xml/.a2l/.dam/.kp/.ols para Group-Split sin fuga
	Sample        neural.Sample
	BlindSample   *neural.Sample   // Vista 100% ciega v3 (solo bytes reales del .bin, cero ejes sintetizados)
	SampleV4      neural.SampleV4  // Vista rica v4-Pro (80 tabulares limpios + rejilla 8x8)
	BlindSampleV4 *neural.SampleV4 // Vista 100% ciega v4-Pro (0 unidades físicas, solo crudo + 8x8)
	HasRealBin    bool
	Rows          int
	Cols          int
	Format        binols.ValueFormat
	BigEndian     bool
	Unit          string
	AxisXType     string
	AxisYType     string
}

type templateKey struct {
	ECUClass  int
	MapClass  int
	Rows      int
	Cols      int
	Format    string
	BigEndian bool
}

type templateAgg struct {
	Key       templateKey
	Count     int
	Unit      string
	AxisXType string
	AxisYType string
}

func main() {
	corpusDir := flag.String("corpus", "", "directorio raíz del corpus abierto (.xdf/.xml/.a2l/.dam/.kp/.ols/.bin)")
	arch := flag.String("arch", "v3", "arquitectura del motor neuronal: v3 (~84k) o v4 (~440k v4-Pro CNN 8x8 + 3xSwiGLU)")
	outModel := flag.String("out-model", "model_v3.bnn", "ruta de salida del modelo maestro FP32 (.bnn)")
	outInt8 := flag.String("out-int8", "", "opcional: ruta de salida del modelo cuantizado INT8 (.bnn) listo para .bpack")
	outTemplates := flag.String("out-templates", "", "opcional: ruta JSON de []MapTemplateRule agregadas (solo nombres canónicos)")
	modelVer := flag.Uint64("version", 3, "versión del modelo entrenado")
	epochs := flag.Int("epochs", 40, "épocas de entrenamiento AdamW")
	maxPerBucket := flag.Int("max-bucket", 240, "límite máximo de muestras por par (ECUClass, MapClass) para balanceo")
	dropout := flag.Float64("dropout", 0.12, "tasa de Dropout durante entrenamiento v4-Pro (0..0.4)")
	labelSmooth := flag.Float64("label-smooth", 0.05, "Label Smoothing en entrenamiento v4-Pro (0..0.2)")
	flag.Parse()

	if strings.TrimSpace(*corpusDir) == "" {
		fmt.Fprintln(os.Stderr, "uso: binols-train -corpus <dir> [-arch v3|v4] -out-model <model.bnn> [-out-int8 <model_int8.bnn>] [-out-templates <tpl.json>]")
		os.Exit(2)
	}

	if strings.EqualFold(strings.TrimSpace(*arch), "v4") || strings.EqualFold(strings.TrimSpace(*arch), "v4-pro") {
		runTrainV4(*corpusDir, *outModel, *outInt8, *outTemplates, *modelVer, *epochs, *maxPerBucket, float32(*dropout), float32(*labelSmooth))
		return
	}

	fmt.Printf("=== Binols Neural Trainer v%d (Zero-Trust Pure-Go, arch=v3) ===\n", *modelVer)
	recs, stats, err := extractCorpus(*corpusDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error extrayendo corpus: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("Archivos procesados: xdf=%d xml=%d a2l=%d dam=%d kp=%d ols=%d bins_emparejados=%d | muestras crudas=%d (con_bin_real=%d)\n",
		stats.xdfFiles, stats.xmlFiles, stats.a2lFiles, stats.damFiles, stats.kpFiles, stats.olsFiles, stats.pairedBins, len(recs), stats.realBinSamples)

	if len(recs) < 50 {
		fmt.Fprintf(os.Stderr, "corpus insuficiente (%d muestras)\n", len(recs))
		os.Exit(1)
	}

	// Balancear por cubo (ECUClass, MapClass) para evitar dominio de una sola marca (ej. Subaru/Denso)
	balanced, ecuDist, mapDist := balanceCorpus(recs, *maxPerBucket, 72209)
	fmt.Printf("Dataset balanceado: %d muestras reales | familias ECU activas=%d | clases mapa activas=%d\n",
		len(balanced), len(ecuDist), len(mapDist))
	printDistribution("Distribución ECU", ecuDist, neural.ECUClassNames[:])
	printDistribution("Distribución Mapas", mapDist, neural.MapClassNames[:])

	// Split agrupado por archivo/ECU (80% train / 20% val) para cero leakage entre mapas hermanos de la misma ROM
	trainRecs, valRecs := splitGroupedRecords(balanced, 0.80, 72211)
	var trainReal, valReal, valBlindReal []neural.Sample
	for _, r := range trainRecs {
		trainReal = append(trainReal, r.Sample)
		if r.BlindSample != nil {
			trainReal = append(trainReal, *r.BlindSample)
		}
	}
	for _, r := range valRecs {
		valReal = append(valReal, r.Sample)
		if r.BlindSample != nil {
			valBlindReal = append(valBlindReal, *r.BlindSample)
		}
	}

	// Separar arquetipos físicos en entrenamiento (seed 72201) y hold-out independiente (seed 79999, fuera de allTrain)
	anchorTrain := generateAnchorSamples(72201, 24)
	anchorHoldout := generateAnchorSamples(79999, 10)
	// Muestras negativas/ruido + hard negatives (tablas de código/structs sin pista EsRuido)
	allNoise := extractNoiseSamplesFromBins(*corpusDir, 640, 72213)
	noiseCut := (len(allNoise) * 4) / 5
	noiseTrain, noiseVal := allNoise[:noiseCut], allNoise[noiseCut:]
	fmt.Printf("Split agrupado: train_real=%d | val_real=%d | val_bin_ciego=%d | anchor_train=%d | golden_holdout=%d | ruido_train=%d | ruido_val=%d\n",
		len(trainReal), len(valReal), len(valBlindReal), len(anchorTrain), len(anchorHoldout), len(noiseTrain), len(noiseVal))

	v1 := binols.NewBootstrappedNeuralEngine().Model
	v1Val := evaluateModel(v1, valReal)
	v1Blind := evaluateModel(v1, valBlindReal)
	v1Golden := evaluateModel(v1, anchorHoldout)
	v1NoiseRej := evaluateNoiseRejection(v1, noiseVal)
	fmt.Printf("\n[ANTES - Modelo base bootstrap]\n"+
		"  Validación real (%d):       MapAcc=%.2f%% | ECUAcc=%.2f%% | FmtAcc=%.2f%% | OOD=%.1f%%\n"+
		"  Validación .bin ciego (%d): MapAcc=%.2f%% | ECUAcc=%.2f%% | FmtAcc=%.2f%%\n"+
		"  Golden hold-out (%d):       MapAcc=%.2f%% | ECUAcc=%.2f%% | FmtAcc=%.2f%%\n"+
		"  Rechazo ruido+hard (%d):    %.2f%%\n",
		len(valReal), v1Val.mapAcc*100, v1Val.ecuAcc*100, v1Val.fmtAcc*100, v1Val.oodRate*100,
		len(valBlindReal), v1Blind.mapAcc*100, v1Blind.ecuAcc*100, v1Blind.fmtAcc*100,
		len(anchorHoldout), v1Golden.mapAcc*100, v1Golden.ecuAcc*100, v1Golden.fmtAcc*100,
		len(noiseVal), v1NoiseRej*100)

	allTrain := make([]neural.Sample, 0, len(trainReal)+len(anchorTrain)+len(noiseTrain))
	allTrain = append(allTrain, trainReal...)
	allTrain = append(allTrain, anchorTrain...)
	allTrain = append(allTrain, noiseTrain...)

	m := neural.NewModel(72220)
	rawXs := make([][neural.InputDim]float32, len(allTrain))
	for i := range allTrain {
		rawXs[i] = allTrain[i].Features
	}
	m.Scaler.Fit(rawXs)

	rng := rand.New(rand.NewSource(72221))
	order := make([]int, len(allTrain))
	for i := range order {
		order[i] = i
	}
	const batchSize = 32
	for ep := 0; ep < *epochs; ep++ {
		rng.Shuffle(len(order), func(i, j int) { order[i], order[j] = order[j], order[i] })
		prog := float64(ep) / float64(maxInt(1, *epochs))
		lr := float32(0.0012 + 0.5*(0.014-0.0012)*(1.0+math.Cos(math.Pi*prog)))
		var lossSum float32
		batches := 0
		for s := 0; s < len(order); s += batchSize {
			e := s + batchSize
			if e > len(order) {
				e = len(order)
			}
			batch := make([]neural.Sample, 0, e-s)
			for _, idx := range order[s:e] {
				smp := allTrain[idx]
				// Regularización suave sobre descriptores continuos (escala/entropía/superficie 2D)
				for d := 0; d < 12; d++ {
					if d != 3 && d != 4 && d != 5 {
						smp.Features[d] += float32(rng.NormFloat64() * 0.012)
					}
				}
				// Invariancia a lecturas parciales de calibración OBD (8 KB..4 MB)
				if rng.Float32() < 0.15 {
					smp.Features[35] = float32(0.50 + rng.Float64()*0.42)
				}
				for d := 64; d < neural.InputDim; d++ {
					if d != 94 && d != 95 {
						smp.Features[d] += float32(rng.NormFloat64() * 0.010)
					}
				}
				batch = append(batch, smp)
			}
			st := m.TrainBaseBatch(batch, lr, 5e-4)
			lossSum += st.Loss
			batches++
		}
		if ep == 0 || (ep+1)%8 == 0 || ep == *epochs-1 {
			fmt.Printf("  epoch %02d/%02d | lr=%.4f | loss=%.4f\n", ep+1, *epochs, lr, lossSum/float32(maxInt(1, batches)))
		}
	}

	recomputePrototypes(m, allTrain)
	m.ModelVersion = *modelVer
	m.CalibrateTemperatures(valReal)
	m.OODThreshold = 0.66
	m.SnapshotBaseState()

	// Evaluar sobre el modelo YA cuantizado a INT8 (exactamente lo que recibe el usuario en .bpack)
	int8Probe, err := neural.SaveBNN(m, neural.SaveOptions{QuantMode: neural.QuantInt8})
	if err != nil {
		fmt.Fprintf(os.Stderr, "error cuantizando INT8: %v\n", err)
		os.Exit(1)
	}
	mInt8, _, err := neural.LoadBNN(int8Probe, neural.LoadOptions{})
	if err != nil {
		fmt.Fprintf(os.Stderr, "error recargando INT8: %v\n", err)
		os.Exit(1)
	}

	v3Val := evaluateModel(mInt8, valReal)
	v3Blind := evaluateModel(mInt8, valBlindReal)
	v3Golden := evaluateModel(mInt8, anchorHoldout)
	v3NoiseRej := evaluateNoiseRejection(mInt8, noiseVal)
	fmt.Printf("\n[DESPUÉS - Modelo v%d INT8 real (esquema v%d, 96 features, 2xRes128, replay=%d)]\n"+
		"  Validación real (%d):       MapAcc=%.2f%% (Δ%+.2fpp) | ECUAcc=%.2f%% (Δ%+.2fpp) | FmtAcc=%.2f%% (Δ%+.2fpp) | OOD=%.1f%%\n"+
		"  Validación .bin ciego (%d): MapAcc=%.2f%% (Δ%+.2fpp) | ECUAcc=%.2f%% (Δ%+.2fpp) | FmtAcc=%.2f%%\n"+
		"  Golden hold-out (%d):       MapAcc=%.2f%% | ECUAcc=%.2f%% | FmtAcc=%.2f%%\n"+
		"  Rechazo ruido+hard (%d):    %.2f%% | Temps=(Map:%.2f ECU:%.2f Fmt:%.2f)\n",
		*modelVer, neural.FeatureSchemaVersion, mInt8.ReplayCount(),
		len(valReal),
		v3Val.mapAcc*100, (v3Val.mapAcc-v1Val.mapAcc)*100,
		v3Val.ecuAcc*100, (v3Val.ecuAcc-v1Val.ecuAcc)*100,
		v3Val.fmtAcc*100, (v3Val.fmtAcc-v1Val.fmtAcc)*100,
		v3Val.oodRate*100,
		len(valBlindReal),
		v3Blind.mapAcc*100, (v3Blind.mapAcc-v1Blind.mapAcc)*100,
		v3Blind.ecuAcc*100, (v3Blind.ecuAcc-v1Blind.ecuAcc)*100,
		v3Blind.fmtAcc*100,
		len(anchorHoldout), v3Golden.mapAcc*100, v3Golden.ecuAcc*100, v3Golden.fmtAcc*100,
		len(noiseVal), v3NoiseRej*100, m.Temperature, m.TempECU, m.TempFormat)

	if v3Val.mapAcc < v1Val.mapAcc || v3Golden.mapAcc < 0.88 {
		fmt.Fprintf(os.Stderr, "GATEKEEPER INT8 RECHAZADO: v3Val.mapAcc=%.4f (v1=%.4f) v3Golden.mapAcc=%.4f\n",
			v3Val.mapAcc, v1Val.mapAcc, v3Golden.mapAcc)
		os.Exit(1)
	}

	bnnBytes, err := neural.SaveBNN(m, neural.SaveOptions{QuantMode: neural.QuantFP32})
	if err != nil {
		fmt.Fprintf(os.Stderr, "error guardando BNN: %v\n", err)
		os.Exit(1)
	}
	if err := os.WriteFile(*outModel, bnnBytes, 0o644); err != nil {
		fmt.Fprintf(os.Stderr, "error escribiendo %s: %v\n", *outModel, err)
		os.Exit(1)
	}
	fmt.Printf("\nModelo v%d guardado -> %s (%d bytes FP32)\n", *modelVer, *outModel, len(bnnBytes))
	if strings.TrimSpace(*outInt8) != "" {
		if err := os.WriteFile(*outInt8, int8Probe, 0o644); err != nil {
			fmt.Fprintf(os.Stderr, "error escribiendo %s: %v\n", *outInt8, err)
			os.Exit(1)
		}
		fmt.Printf("Modelo v%d INT8 guardado -> %s (%d bytes INT8)\n", *modelVer, *outInt8, len(int8Probe))
	}

	if strings.TrimSpace(*outTemplates) != "" {
		tpls := buildCanonicalTemplates(recs, 64)
		rawTpl, err := json.MarshalIndent(tpls, "", "  ")
		if err != nil {
			fmt.Fprintf(os.Stderr, "error serializando plantillas: %v\n", err)
			os.Exit(1)
		}
		if err := os.WriteFile(*outTemplates, rawTpl, 0o644); err != nil {
			fmt.Fprintf(os.Stderr, "error escribiendo %s: %v\n", *outTemplates, err)
			os.Exit(1)
		}
		fmt.Printf("Plantillas canónicas agregadas -> %s (%d plantillas, 0 texto externo crudo)\n", *outTemplates, len(tpls))
	}
}

type extractStats struct {
	xdfFiles       int
	xmlFiles       int
	a2lFiles       int
	damFiles       int
	kpFiles        int
	olsFiles       int
	pairedBins     int
	realBinSamples int
}

func extractCorpus(root string) ([]corpusRecord, extractStats, error) {
	var stats extractStats
	var out []corpusRecord

	// 1. Indexar todos los .bin / .ori por carpeta Y por repositorio raíz para emparejar con .xdf / .xml / .a2l
	binsByDir := map[string][]string{}
	binsByRepo := map[string][]string{}
	var defFiles []string
	var baseXMLFiles []string
	repoOf := func(path string) string {
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return ""
		}
		parts := strings.Split(filepath.ToSlash(rel), "/")
		if len(parts) > 0 {
			return parts[0]
		}
		return ""
	}
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		ext := strings.ToLower(filepath.Ext(d.Name()))
		repo := repoOf(path)
		switch ext {
		case ".bin", ".ori":
			dir := filepath.Dir(path)
			binsByDir[dir] = append(binsByDir[dir], path)
			if repo != "" {
				binsByRepo[repo] = append(binsByRepo[repo], path)
			}
		case ".xdf", ".xml", ".a2l", ".dam", ".kp", ".ols", ".olsx":
			defFiles = append(defFiles, path)
			if ext == ".xml" {
				ln := strings.ToLower(d.Name())
				if strings.Contains(ln, "base") || ln == "a2l.xml" {
					baseXMLFiles = append(baseXMLFiles, path)
				}
			}
		}
		return nil
	})
	if err != nil {
		return nil, stats, err
	}

	// 1b. Pre-indexar tablas base de EcuFlash/RomRaider (*BASE*.xml) por repo (solo metadatos estructurados)
	baseDefsByRepo := map[string]map[string]xmlBaseTable{}
	for _, bp := range baseXMLFiles {
		repo := repoOf(bp)
		if baseDefsByRepo[repo] == nil {
			baseDefsByRepo[repo] = map[string]xmlBaseTable{}
		}
		collectXMLBaseTables(bp, baseDefsByRepo[repo])
	}

	binCache := map[string]*binols.MemoryImage{}
	perfilCache := map[string]binols.PerfilECU{}
	loadBin := func(p string) (*binols.MemoryImage, binols.PerfilECU) {
		if img, ok := binCache[p]; ok {
			return img, perfilCache[p]
		}
		img, _, err := binols.LeerImagenConFormato(p)
		if err != nil || img == nil {
			return nil, binols.PerfilECU{}
		}
		perf := binols.DetectarPerfilECU(img.ABin())
		binCache[p] = img
		perfilCache[p] = perf
		return img, perf
	}

	findPairedBin := func(defPath string) (*binols.MemoryImage, binols.PerfilECU, string) {
		dir := filepath.Dir(defPath)
		repo := repoOf(defPath)
		baseNoExt := strings.ToLower(strings.TrimSuffix(filepath.Base(defPath), filepath.Ext(defPath)))
		defTokens := extractIDTokens(filepath.ToSlash(defPath))

		seenCand := map[string]bool{}
		var candidates []string
		addCands := func(list []string) {
			for _, c := range list {
				if !seenCand[c] {
					seenCand[c] = true
					candidates = append(candidates, c)
				}
			}
		}
		addCands(binsByDir[dir])
		addCands(binsByDir[filepath.Dir(dir)])
		addCands(binsByRepo[repo])
		if len(candidates) == 0 {
			return nil, binols.PerfilECU{}, ""
		}

		best := ""
		bestScore := 0
		for _, c := range candidates {
			cb := strings.ToLower(strings.TrimSuffix(filepath.Base(c), filepath.Ext(c)))
			cSlash := strings.ToLower(filepath.ToSlash(c))
			sc := 0
			if cb == baseNoExt {
				sc = 100
			} else if len(cb) >= 6 && len(baseNoExt) >= 6 && (strings.Contains(cb, baseNoExt) || strings.Contains(baseNoExt, cb)) {
				sc = 85
			}
			// Coincidencia exacta de token OS/SW (ej. 12202088, 12208322, 00ENFP, 430069, 0044560)
			for _, tok := range defTokens {
				if strings.Contains(cSlash, tok) {
					if 90 > sc {
						sc = 90
					}
					break
				}
			}
			// Solo emparejar por carpeta compartida cuando la carpeta tiene exactamente 1 ROM dedicada
			if sc == 0 && filepath.Dir(c) == dir && len(binsByDir[dir]) == 1 {
				sc = 65
			}
			if sc > bestScore {
				bestScore = sc
				best = c
			}
		}
		if best == "" || bestScore < 60 {
			return nil, binols.PerfilECU{}, ""
		}
		img, perf := loadBin(best)
		return img, perf, best
	}

	seenBinFiles := map[string]bool{}
	for _, p := range defFiles {
		ext := strings.ToLower(filepath.Ext(p))
		rel, _ := filepath.Rel(root, p)
		repo := repoOf(p)
		folderPerfil, folderECUClass := inferECUFromPath(rel)
		pairedImg, pairedPerfil, pairedPath := findPairedBin(p)
		if pairedImg != nil {
			if !seenBinFiles[pairedPath] {
				seenBinFiles[pairedPath] = true
				stats.pairedBins++
			}
			if pairedPerfil.Confianza > folderPerfil.Confianza {
				folderPerfil = pairedPerfil
			}
		}

		groupKey := p
		if pairedPath != "" {
			groupKey = pairedPath
		}

		switch ext {
		case ".xdf":
			ecu, err := binols.LeerXDF(p)
			if err != nil || ecu == nil {
				continue
			}
			stats.xdfFiles++
			added := charsToCorpusRecords(groupKey, ecu.Caracteristicas, pairedImg, folderPerfil, folderECUClass)
			for _, r := range added {
				if r.HasRealBin {
					stats.realBinSamples++
				}
			}
			out = append(out, added...)
		case ".a2l":
			rawA2L, err := os.ReadFile(p)
			if err != nil {
				continue
			}
			a2lDoc, err := binols.ParseA2l(string(rawA2L))
			if err != nil || a2lDoc == nil {
				continue
			}
			ecu := binols.EcuDesdeA2l(a2lDoc)
			if ecu == nil {
				continue
			}
			stats.a2lFiles++
			added := charsToCorpusRecords(groupKey, ecu.Caracteristicas, pairedImg, folderPerfil, folderECUClass)
			for _, r := range added {
				if r.HasRealBin {
					stats.realBinSamples++
				}
			}
			out = append(out, added...)
		case ".xml":
			chars, xmlPerfil, xmlECUClass := parseRomRaiderOrEcuFlashXML(p, baseDefsByRepo[repo])
			if len(chars) == 0 {
				continue
			}
			stats.xmlFiles++
			effPerfil := folderPerfil
			if xmlPerfil.Confianza > effPerfil.Confianza {
				effPerfil = xmlPerfil
			}
			effECU := folderECUClass
			if xmlECUClass > 0 {
				effECU = xmlECUClass
			}
			added := charsToCorpusRecords(groupKey, chars, pairedImg, effPerfil, effECU)
			for _, r := range added {
				if r.HasRealBin {
					stats.realBinSamples++
				}
			}
			out = append(out, added...)
		case ".dam":
			ecu, err := binols.LeerDAM(p)
			if err != nil || ecu == nil || len(ecu.Caracteristicas) == 0 {
				continue
			}
			stats.damFiles++
			added := charsToCorpusRecords(groupKey, ecu.Caracteristicas, pairedImg, folderPerfil, folderECUClass)
			for _, r := range added {
				if r.HasRealBin {
					stats.realBinSamples++
				}
			}
			out = append(out, added...)
		case ".kp":
			rawKP, err := os.ReadFile(p)
			if err != nil || len(rawKP) == 0 {
				continue
			}
			ecu, ok := binols.ParsearEcuDesdeKpBinario(rawKP, filepath.Base(p))
			if !ok || ecu == nil || len(ecu.Caracteristicas) == 0 {
				continue
			}
			stats.kpFiles++
			added := charsToCorpusRecords(groupKey, ecu.Caracteristicas, pairedImg, folderPerfil, folderECUClass)
			for _, r := range added {
				if r.HasRealBin {
					stats.realBinSamples++
				}
			}
			out = append(out, added...)
		case ".ols", ".olsx":
			proj, err := binols.LeerProyectoOLSArchivo(p, "")
			if err != nil || proj == nil || proj.Ecu == nil || len(proj.Ecu.Caracteristicas) == 0 {
				continue
			}
			stats.olsFiles++
			olsImg := pairedImg
			olsPerf := folderPerfil
			if olsImg == nil && len(proj.Versiones) > 0 && len(proj.Versiones[0].Data) >= 4096 {
				v0 := proj.Versiones[0]
				olsImg = binols.DesdeBin(v0.Data, v0.BaseAddr)
				if det := binols.DetectarPerfilECU(v0.Data); det.Confianza > olsPerf.Confianza {
					olsPerf = det
				}
				stats.pairedBins++
			}
			added := charsToCorpusRecords(groupKey, proj.Ecu.Caracteristicas, olsImg, olsPerf, folderECUClass)
			for _, r := range added {
				if r.HasRealBin {
					stats.realBinSamples++
				}
			}
			out = append(out, added...)
		}
	}
	return out, stats, nil
}

func charsToCorpusRecords(groupKey string, chars []binols.Characteristic, img *binols.MemoryImage, perfil binols.PerfilECU, fallbackECUClass int) []corpusRecord {
	var out []corpusRecord
	var raw []byte
	var base uint64
	romBytes := 1024 * 1024
	if img != nil {
		raw = img.ABin()
		romBytes = len(raw)
		if len(img.Segmentos) > 0 {
			base = img.Segmentos[0].Inicio
		}
	}

	for i := range chars {
		c := chars[i]
		r, col := 1, 1
		if len(c.Dims) >= 2 {
			r, col = c.Dims[0], c.Dims[1]
		} else if len(c.Dims) == 1 && c.Dims[0] > 0 {
			col = c.Dims[0]
		}
		// Omitir escalares 1x1 sin estructura de mapa/curva (a menos que sea limitador explícito)
		if r*col < 4 || r > 128 || col > 128 {
			continue
		}
		ecuCls, mapCls, fmtCls := binols.InferirClasesParaAprendizaje(c, perfil)
		if ecuCls <= 0 {
			ecuCls = fallbackECUClass
		}
		if ecuCls <= 0 || mapCls <= 0 || fmtCls < 0 {
			continue
		}
		// Excluir clases demasiado ambiguas si no tienen pistas reales
		if mapCls == 15 && r > 1 {
			continue
		}

		bigEnd := strings.EqualFold(c.ByteOrder, "MSB_LAST")
		ent, lap := syntheticWaveformStats(mapCls, r, col, c.Format)
		hasRealBin := false
		tmpC := c
		// Conservar ejes reales del binario antes de cualquier síntesis desde nombre XDF
		realAxesX := append([]float64(nil), c.AxisX...)
		realAxesY := append([]float64(nil), c.AxisY...)
		var realSurface [32]float32
		var realSurface8 [64]float32
		var rawMin, rawMax, rawP10, rawP90 float64
		var romOff float32
		var auto *binols.ResultadoAutoDeteccion

		if len(raw) > 0 && c.Address != nil && *c.Address >= base {
			elemSize := c.Format.Tamano()
			if elemSize <= 0 {
				elemSize = 2
			}
			dataOff := int(*c.Address - base)
			byteLen := r * col * elemSize
			if dataOff >= 0 && byteLen >= 8 && dataOff+byteLen <= len(raw) {
				slice := raw[dataOff : dataOff+byteLen]
				realEnt := calcEntropy(slice)
				mat, minV, maxV := readMatrix(slice, r, col, c.Format, bigEnd)
				realLap := calcLaplacian(mat)
				if realEnt > 0.35 && maxV > minV {
					ent = realEnt
					lap = realLap
					lo, hi := minV, maxV
					tmpC.Lower = &lo
					tmpC.Upper = &hi
					realSurface = binols.ComputeMapSurfaceStats(mat, c.Format, len(realAxesX) > 0 || len(realAxesY) > 0)
					realSurface8, rawMin, rawMax, rawP10, rawP90 = binols.ComputeMapSurface8x8AndRawStats(mat)
					if len(raw) > 0 {
						romOff = float32(float64(dataOff) / float64(len(raw)))
					}
					auto = &binols.ResultadoAutoDeteccion{Transpuesto: binols.DebeTransponer(mat)}
					hasRealBin = true
				}
			}
		}

		// Sintetizar ejes y superficie física solo para la vista rica con metadatos de definición
		if len(tmpC.AxisX) == 0 && col >= 3 {
			tmpC.AxisX = synthAxisValues(tmpC.AxisXName, col)
		}
		if len(tmpC.AxisY) == 0 && r >= 3 {
			tmpC.AxisY = synthAxisValues(tmpC.AxisYName, r)
		}
		surf := realSurface
		surf8 := realSurface8
		if !hasRealBin {
			lo, hi := 0.0, 1000.0
			if tmpC.Lower != nil {
				lo = *tmpC.Lower
			}
			if tmpC.Upper != nil && *tmpC.Upper > lo {
				hi = *tmpC.Upper
			}
			surf8, surf = binols.SynthesizeArchetypeSurface8x8(mapCls, r, col, lo, hi, tmpC.Format, len(tmpC.AxisX) > 0 || len(tmpC.AxisY) > 0)
			rawMin, rawMax = lo, hi
			rawP10 = lo + 0.10*(hi-lo)
			rawP90 = lo + 0.90*(hi-lo)
		}

		wm := binols.WaveformMapMatch{
			Valido:        true,
			Filas:         r,
			Cols:          col,
			Confianza:     80,
			TipoMapa:      "",
			Unidad:        tmpC.Unit,
			Formato:       tmpC.Format,
			BigEndian:     bigEnd,
			Entropia:      ent,
			Laplaciano:    lap,
			EjeX:          tmpC.AxisX,
			EjeY:          tmpC.AxisY,
			EjeXNombre:    tmpC.AxisXName,
			EjeYNombre:    tmpC.AxisYName,
			EsCurva1D:     r == 1,
			HasSurface:    true,
			Surface:       surf,
			HasSurface8x8: true,
			Surface8x8:    surf8,
			HasRawRange:   true,
			RawMin:        rawMin,
			RawMax:        rawMax,
			RawP10:        rawP10,
			RawP90:        rawP90,
			ROMOffset:     romOff,
		}
		feats := binols.ExtractMapFeatures(wm, &tmpC, perfil, auto, romBytes)
		featsV4 := binols.ExtractMapFeaturesV4(wm, &tmpC, perfil, auto, romBytes)

		w := float32(1.0)
		var blindSample *neural.Sample
		var blindSampleV4 *neural.SampleV4
		if hasRealBin {
			w = 2.0
			// Vista 100% ciega (CERO ejes sintetizados desde XDF, CERO unidad, CERO nombres de eje)
			blindC := tmpC
			blindC.Unit = "raw"
			blindC.AxisXName = ""
			blindC.AxisYName = ""
			blindC.AxisX = realAxesX
			blindC.AxisY = realAxesY
			blindWM := wm
			blindWM.Unidad = "raw"
			blindWM.Confianza = 42
			blindWM.EjeXNombre = ""
			blindWM.EjeYNombre = ""
			blindWM.EjeX = realAxesX
			blindWM.EjeY = realAxesY
			blindFeats := binols.ExtractMapFeatures(blindWM, &blindC, perfil, auto, romBytes)
			bs := neural.Sample{
				Features:     blindFeats,
				ECUClass:     ecuCls,
				MapClass:     mapCls,
				FormatClass:  fmtCls,
				AnomalyLabel: 0.0,
				Weight:       1.9,
			}
			blindSample = &bs
			blindFeatsV4 := binols.ExtractMapFeaturesV4(blindWM, &blindC, perfil, auto, romBytes)
			bs4 := neural.SampleV4{
				Features:     blindFeatsV4,
				ECUClass:     ecuCls,
				MapClass:     mapCls,
				FormatClass:  fmtCls,
				AnomalyLabel: 0.0,
				Weight:       1.9,
			}
			blindSampleV4 = &bs4
		}
		recGroup := groupKey
		if hasRealBin && c.Address != nil {
			// Agrupar por sector flash de 16 KB dentro de cada ROM para cero leakage entre mapas
			// vecinos/solapados sin dejar a ninguna familia ECU con un único .bin fuera de train.
			recGroup = fmt.Sprintf("%s#sec%04X", groupKey, (*c.Address)>>14)
		}
		out = append(out, corpusRecord{
			GroupKey: recGroup,
			Sample: neural.Sample{
				Features:     feats,
				ECUClass:     ecuCls,
				MapClass:     mapCls,
				FormatClass:  fmtCls,
				AnomalyLabel: 0.0,
				Weight:       w,
			},
			BlindSample: blindSample,
			SampleV4: neural.SampleV4{
				Features:     featsV4,
				ECUClass:     ecuCls,
				MapClass:     mapCls,
				FormatClass:  fmtCls,
				AnomalyLabel: 0.0,
				Weight:       w,
			},
			BlindSampleV4: blindSampleV4,
			HasRealBin:    hasRealBin,
			Rows:          r,
			Cols:          col,
			Format:        tmpC.Format,
			BigEndian:     bigEnd,
			Unit:          tmpC.Unit,
			AxisXType:     tmpC.AxisXName,
			AxisYType:     tmpC.AxisYName,
		})
	}
	return out
}

type xmlBaseTable struct {
	Category    string
	StorageType string
	Endian      string
	Unit        string
	Rows        int
	Cols        int
	AxisXName   string
	AxisYName   string
}

// extractIDTokens extrae códigos identificadores OS/SW (ej. 12202088, 00ENFP, 430069, 456BO02S)
// de una ruta para emparejar definiciones con su .bin real correspondiente dentro del mismo repo.
func extractIDTokens(path string) []string {
	s := strings.ToLower(path)
	var toks []string
	seen := map[string]bool{}
	var cur strings.Builder
	flush := func() {
		if cur.Len() == 0 {
			return
		}
		t := cur.String()
		cur.Reset()
		if len(t) < 5 || len(t) > 12 {
			return
		}
		hasDigit := false
		for i := 0; i < len(t); i++ {
			if t[i] >= '0' && t[i] <= '9' {
				hasDigit = true
				break
			}
		}
		if !hasDigit || t == "512kb" || t == "1024kb" || t == "2048kb" || t == "stock" {
			return
		}
		if !seen[t] {
			seen[t] = true
			toks = append(toks, t)
		}
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') {
			cur.WriteByte(c)
		} else {
			flush()
		}
	}
	flush()
	return toks
}

func collectXMLBaseTables(path string, dst map[string]xmlBaseTable) {
	chars, _, _ := parseRomRaiderOrEcuFlashXML(path, nil)
	for _, c := range chars {
		key := strings.ToLower(strings.TrimSpace(c.Nombre))
		if key == "" {
			continue
		}
		r, col := 1, 1
		if len(c.Dims) >= 2 {
			r, col = c.Dims[0], c.Dims[1]
		} else if len(c.Dims) == 1 {
			col = c.Dims[0]
		}
		bo := "little"
		if strings.EqualFold(c.ByteOrder, "MSB_LAST") {
			bo = "big"
		}
		bt := xmlBaseTable{
			Category:    c.Nombre,
			StorageType: c.Format.Nombre(),
			Endian:      bo,
			Unit:        c.Unit,
			Rows:        r,
			Cols:        col,
			AxisXName:   c.AxisXName,
			AxisYName:   c.AxisYName,
		}
		dst[key] = bt
		// Guardar también clave sin prefijo de categoría para matching por nombre exacto de tabla
		if idx := strings.LastIndex(key, "  "); idx >= 0 {
			dst[strings.TrimSpace(key[idx+2:])] = bt
		}
	}
}

// parseRomRaiderOrEcuFlashXML extrae tablas 1D/2D/3D de XML RomRaider y EcuFlash con cero expansión de entidades.
func parseRomRaiderOrEcuFlashXML(path string, baseTables map[string]xmlBaseTable) ([]binols.Characteristic, binols.PerfilECU, int) {
	raw, err := os.ReadFile(path)
	if err != nil || len(raw) < 64 {
		return nil, binols.PerfilECU{}, 0
	}
	// Descartar XML que no sean definiciones ECU (ej. manifests, pom.xml, configs)
	head := strings.ToLower(string(raw[:minInt(1024, len(raw))]))
	if !strings.Contains(head, "<rom") && !strings.Contains(head, "<table") {
		return nil, binols.PerfilECU{}, 0
	}

	type xmlScaling struct {
		Name        string `xml:"name,attr"`
		Units       string `xml:"units,attr"`
		StorageType string `xml:"storagetype,attr"`
		Endian      string `xml:"endian,attr"`
	}
	type xmlTable struct {
		Name        string     `xml:"name,attr"`
		Type        string     `xml:"type,attr"`
		Category    string     `xml:"category,attr"`
		StorageAddr string     `xml:"storageaddress,attr"`
		Address     string     `xml:"address,attr"`
		StorageType string     `xml:"storagetype,attr"`
		Endian      string     `xml:"endian,attr"`
		Scaling     string     `xml:"scaling,attr"`
		SizeY       int        `xml:"sizey,attr"`
		SizeX       int        `xml:"sizex,attr"`
		Elements    int        `xml:"elements,attr"`
		DataVals    []string   `xml:"data"`
		SubTables   []xmlTable `xml:"table"`
	}
	type xmlRomID struct {
		Make      string `xml:"make"`
		Model     string `xml:"model"`
		FlashMeth string `xml:"flashmethod"`
		MemModel  string `xml:"memmodel"`
	}

	scalings := map[string]xmlScaling{}
	var tables []xmlTable
	var romID xmlRomID

	dec := xml.NewDecoder(bytes.NewReader(raw))
	dec.Strict = false
	dec.Entity = map[string]string{} // Seguridad: cero expansión de entidades externas (anti-XXE)

	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			break
		}
		se, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		switch strings.ToLower(se.Name.Local) {
		case "scaling":
			var sc xmlScaling
			if dec.DecodeElement(&sc, &se) == nil && sc.Name != "" {
				scalings[strings.ToLower(sc.Name)] = sc
			}
		case "romid":
			_ = dec.DecodeElement(&romID, &se)
		case "table":
			var tbl xmlTable
			if dec.DecodeElement(&tbl, &se) == nil && tbl.Name != "" {
				tables = append(tables, tbl)
			}
		}
	}

	if len(tables) == 0 {
		return nil, binols.PerfilECU{}, 0
	}

	var perf binols.PerfilECU
	ecuCls := 0
	idStr := strings.ToUpper(romID.Make + " " + romID.Model + " " + romID.FlashMeth + " " + romID.MemModel)
	switch {
	case strings.Contains(idStr, "BMW") || strings.Contains(idStr, "MS41") || strings.Contains(idStr, "MS43") || strings.Contains(idStr, "MS45"):
		perf = binols.PerfilECU{Fabricante: "Siemens", Familia: "MS4x", Combustible: "GAS", Confianza: 80}
		ecuCls = 5
	case strings.Contains(idStr, "SUBARU") || strings.Contains(idStr, "NISSAN") || strings.Contains(idStr, "MAZDA") || strings.Contains(idStr, "SH705") || strings.Contains(idStr, "SH725"):
		perf = binols.PerfilECU{Fabricante: "Denso", Familia: "SH705x", Combustible: "GAS", BigEndian: true, Confianza: 80}
		ecuCls = 8
	case strings.Contains(idStr, "MITSUBISHI") || strings.Contains(idStr, "EVO") || strings.Contains(idStr, "VR4"):
		perf = binols.PerfilECU{Fabricante: "Mitsubishi", Familia: "Hitachi", Combustible: "GAS", BigEndian: true, Confianza: 75}
		ecuCls = 11
	}

	var chars []binols.Characteristic
	for _, t := range tables {
		tl := strings.ToLower(t.Type)
		if strings.Contains(tl, "axis") {
			continue
		}
		rows, cols := t.SizeY, t.SizeX
		axisXName, axisYName := "", ""
		var axisXData, axisYData []float64
		for _, sub := range t.SubTables {
			stl := strings.ToLower(sub.Type)
			snl := strings.ToLower(strings.TrimSpace(sub.Name))
			nElem := sub.Elements
			if nElem == 0 && sub.SizeX > 0 {
				nElem = sub.SizeX
			}
			if nElem == 0 && len(sub.DataVals) > 0 {
				nElem = len(sub.DataVals)
			}
			isX := strings.Contains(stl, "x axis") || stl == "x" || snl == "x" || strings.HasPrefix(snl, "x ")
			isY := strings.Contains(stl, "y axis") || stl == "y" || snl == "y" || strings.HasPrefix(snl, "y ")
			if isX {
				if nElem > 0 {
					cols = nElem
				}
				if h := classifyAxisHint(sub.Name); h != "" {
					axisXName = h
				}
				if len(sub.DataVals) >= 3 {
					for _, ds := range sub.DataVals {
						if fv, err := strconv.ParseFloat(strings.TrimSpace(ds), 64); err == nil {
							axisXData = append(axisXData, fv)
						}
					}
				}
			} else if isY {
				if nElem > 0 {
					rows = nElem
				}
				if h := classifyAxisHint(sub.Name); h != "" {
					axisYName = h
				}
				if len(sub.DataVals) >= 3 {
					for _, ds := range sub.DataVals {
						if fv, err := strconv.ParseFloat(strings.TrimSpace(ds), 64); err == nil {
							axisYData = append(axisYData, fv)
						}
					}
				}
			}
		}

		// Heredar metadatos de tabla base (*BASE*.xml) si el XML hijo solo trae dirección/elementos
		var baseMatch xmlBaseTable
		hasBase := false
		if len(baseTables) > 0 {
			if bt, ok := baseTables[strings.ToLower(strings.TrimSpace(t.Name))]; ok {
				baseMatch = bt
				hasBase = true
			}
		}
		if hasBase {
			if rows == 0 {
				rows = baseMatch.Rows
			}
			if cols == 0 {
				cols = baseMatch.Cols
			}
			if axisXName == "" {
				axisXName = baseMatch.AxisXName
			}
			if axisYName == "" {
				axisYName = baseMatch.AxisYName
			}
		}

		if rows == 0 && cols == 0 && t.Elements >= 4 {
			rows, cols = 1, t.Elements
		} else if rows == 0 && cols > 0 {
			rows = 1
		} else if cols == 0 && rows > 0 {
			cols, rows = rows, 1
		}
		if rows <= 0 || cols <= 0 || rows*cols < 4 {
			continue
		}

		stType := strings.ToLower(t.StorageType)
		endian := strings.ToLower(t.Endian)
		unit := ""
		if sc, ok := scalings[strings.ToLower(t.Scaling)]; ok {
			if stType == "" {
				stType = strings.ToLower(sc.StorageType)
			}
			if endian == "" {
				endian = strings.ToLower(sc.Endian)
			}
			unit = strings.TrimSpace(sc.Units)
		}
		if hasBase {
			if stType == "" {
				stType = strings.ToLower(baseMatch.StorageType)
			}
			if endian == "" {
				endian = strings.ToLower(baseMatch.Endian)
			}
			if unit == "" {
				unit = baseMatch.Unit
			}
		}

		fmtVal := binols.FormatUWord
		switch {
		case strings.Contains(stType, "float"):
			fmtVal = binols.FormatFloat
		case strings.Contains(stType, "uint8") || stType == "byte" || stType == "ubyte":
			fmtVal = binols.FormatUByte
		case strings.Contains(stType, "int8") || stType == "sbyte":
			fmtVal = binols.FormatSByte
		case (strings.Contains(stType, "int16") && !strings.Contains(stType, "uint")) || stType == "sword":
			fmtVal = binols.FormatSWord
		case strings.Contains(stType, "uint32") || stType == "ulong":
			fmtVal = binols.FormatULong
		case strings.Contains(stType, "int32") || stType == "slong":
			fmtVal = binols.FormatSLong
		}
		bo := "MSB_FIRST"
		if strings.Contains(endian, "big") || (endian == "" && perf.BigEndian) {
			bo = "MSB_LAST"
		}

		var addrPtr *uint64
		addrStr := strings.TrimSpace(t.StorageAddr)
		if addrStr == "" {
			addrStr = strings.TrimSpace(t.Address)
		}
		addrStr = strings.TrimPrefix(strings.TrimPrefix(addrStr, "0x"), "0X")
		if addrStr != "" {
			if v, err := strconv.ParseUint(addrStr, 16, 64); err == nil {
				addrPtr = &v
			}
		}

		fullName := t.Name
		if t.Category != "" && !strings.Contains(strings.ToLower(fullName), strings.ToLower(t.Category)) {
			fullName = t.Category + "  " + fullName
		} else if hasBase && baseMatch.Category != "" && !strings.Contains(strings.ToLower(fullName), strings.ToLower(baseMatch.Category)) {
			fullName = baseMatch.Category
		}
		chars = append(chars, binols.Characteristic{
			Nombre:      fullName,
			Address:     addrPtr,
			Format:      fmtVal,
			ByteOrder:   bo,
			Dims:        []int{rows, cols},
			Unit:        unit,
			AxisX:       axisXData,
			AxisY:       axisYData,
			AxisXName:   axisXName,
			AxisYName:   axisYName,
			EsPotencial: true,
		})
	}
	return chars, perf, ecuCls
}

func inferECUFromPath(rel string) (binols.PerfilECU, int) {
	s := strings.ToLower(filepath.ToSlash(rel))
	switch {
	case strings.Contains(s, "edc15"):
		return binols.PerfilECU{Fabricante: "Bosch", Familia: "EDC15", Combustible: "DSL", BigEndian: false, Confianza: 85}, 1
	case strings.Contains(s, "edc16"):
		return binols.PerfilECU{Fabricante: "Bosch", Familia: "EDC16", Combustible: "DSL", BigEndian: true, Confianza: 85}, 2
	case strings.Contains(s, "edc17") || strings.Contains(s, "med17"):
		return binols.PerfilECU{Fabricante: "Bosch", Familia: "EDC17", Combustible: "DSL", BigEndian: false, Confianza: 85}, 3
	case strings.Contains(s, "md1") || strings.Contains(s, "mg1"):
		return binols.PerfilECU{Fabricante: "Bosch", Familia: "MD1", Combustible: "DSL", BigEndian: false, Confianza: 85}, 4
	case strings.Contains(s, "me7") || strings.Contains(s, "med9") || strings.Contains(s, "bosch"):
		return binols.PerfilECU{Fabricante: "Bosch", Familia: "ME7", Combustible: "GAS", BigEndian: false, Confianza: 80}, 3
	case strings.Contains(s, "simos") || strings.Contains(s, "pcr"):
		return binols.PerfilECU{Fabricante: "Siemens", Familia: "Simos", Combustible: "GAS", BigEndian: false, Confianza: 85}, 6
	case strings.Contains(s, "siemens") || strings.Contains(s, "ms41") || strings.Contains(s, "ms43") || strings.Contains(s, "ms45") || strings.Contains(s, "mss52") || strings.Contains(s, "bmw"):
		return binols.PerfilECU{Fabricante: "Siemens", Familia: "SID/MS4x", Combustible: "GAS", BigEndian: false, Confianza: 80}, 5
	case strings.Contains(s, "delphi") || strings.Contains(s, "dcm"):
		return binols.PerfilECU{Fabricante: "Delphi", Familia: "DCM", Combustible: "DSL", BigEndian: false, Confianza: 80}, 7
	case strings.Contains(s, "denso") || strings.Contains(s, "subaru") || strings.Contains(s, "nissan") || strings.Contains(s, "mazda"):
		return binols.PerfilECU{Fabricante: "Denso", Familia: "SH705x", Combustible: "GAS", BigEndian: true, Confianza: 85}, 8
	case strings.Contains(s, "marelli") || strings.Contains(s, "mjd") || strings.Contains(s, "iaw"):
		return binols.PerfilECU{Fabricante: "Magneti Marelli", Familia: "MJD", Combustible: "DSL", BigEndian: true, Confianza: 80}, 9
	case strings.Contains(s, "acdelco") || strings.Contains(s, "gm") || strings.Contains(s, "p01") || strings.Contains(s, "p59"):
		return binols.PerfilECU{Fabricante: "ACDelco", Familia: "GM-P01/P59", Combustible: "GAS", BigEndian: true, Confianza: 85}, 10
	default:
		return binols.PerfilECU{Fabricante: "OEM", Familia: "Other", Combustible: "GAS", Confianza: 60}, 11
	}
}

func classifyAxisHint(name string) string {
	s := strings.ToLower(name)
	switch {
	case strings.Contains(s, "rpm") || strings.Contains(s, "engine speed"):
		return "RPM"
	case strings.Contains(s, "load") || strings.Contains(s, "g/rev") || strings.Contains(s, "airmass"):
		return "Engine Load"
	case strings.Contains(s, "iq") || strings.Contains(s, "fuel") || strings.Contains(s, "mg/"):
		return "IQ (Fuel)"
	case strings.Contains(s, "throttle") || strings.Contains(s, "pedal") || strings.Contains(s, "aps"):
		return "Pedal (%)"
	case strings.Contains(s, "temp") || strings.Contains(s, "coolant") || strings.Contains(s, "iat") || strings.Contains(s, "ect"):
		return "Temp (°C)"
	case strings.Contains(s, "map") || strings.Contains(s, "boost") || strings.Contains(s, "press") || strings.Contains(s, "mbar") || strings.Contains(s, "kpa"):
		return "MAP (Pressure)"
	case strings.Contains(s, "speed") || strings.Contains(s, "vss") || strings.Contains(s, "km/h"):
		return "Speed (km/h)"
	default:
		return ""
	}
}

func synthAxisValues(axisName string, n int) []float64 {
	out := make([]float64, n)
	lo, hi := 0.0, 100.0
	switch axisName {
	case "RPM":
		lo, hi = 700, 6500
	case "IQ (Fuel)":
		lo, hi = 0, 80
	case "MAP (Pressure)":
		lo, hi = 900, 2600
	case "Temp (°C)":
		lo, hi = -20, 110
	case "Engine Load":
		lo, hi = 10, 190
	}
	for i := 0; i < n; i++ {
		if n == 1 {
			out[i] = lo
		} else {
			out[i] = lo + (hi-lo)*float64(i)/float64(n-1)
		}
	}
	return out
}

func syntheticWaveformStats(mapCls, r, c int, fmtVal binols.ValueFormat) (ent, lap float64) {
	ent = 4.6
	lap = 45.0
	if fmtVal == binols.FormatUByte || fmtVal == binols.FormatSByte {
		ent = 3.8
		lap = 12.0
	} else if fmtVal == binols.FormatFloat {
		ent = 5.4
		lap = 18.0
	}
	if r == 1 {
		lap *= 0.45
	}
	if mapCls == 14 { // DTC / Switch
		ent = 2.1
		lap = 4.0
	}
	return ent, lap
}

func extractNoiseSamplesFromBins(root string, maxSamples int, seed int64) []neural.Sample {
	rng := rand.New(rand.NewSource(seed))
	var bins []string
	_ = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		ext := strings.ToLower(filepath.Ext(d.Name()))
		if ext == ".bin" || ext == ".ori" {
			bins = append(bins, path)
		}
		return nil
	})
	if len(bins) == 0 {
		return nil
	}
	var out []neural.Sample
	for _, bp := range bins {
		if len(out) >= maxSamples {
			break
		}
		raw, err := os.ReadFile(bp)
		if err != nil || len(raw) < 4096 {
			continue
		}
		perf := binols.DetectarPerfilECU(raw)
		fmts := []binols.ValueFormat{binols.FormatUWord, binols.FormatUByte, binols.FormatULong}
		for tries := 0; tries < 32 && len(out) < maxSamples; tries++ {
			fPick := fmts[tries%len(fmts)]
			r, c := 16, 16
			if tries%5 == 0 {
				r, c = 8, 16
			}
			bLen := r * c * fPick.Tamano()
			if len(raw) <= bLen+64 {
				continue
			}
			off := rng.Intn(len(raw) - bLen)
			slice := raw[off : off+bLen]
			ent := calcEntropy(slice)
			mat, minV, maxV := readMatrix(slice, r, c, fPick, perf.BigEndian)
			lap := calcLaplacian(mat)
			surf := binols.ComputeMapSurfaceStats(mat, fPick, false)
			// Incluir tanto ruido extremo como HARD NEGATIVES (código/structs con EsRuido=false, Valido=true)
			// para que la red aprenda por superficie 2D y no por el flag trivial EsRuido.
			isExtreme := (ent > 7.0 && lap > 3500) || ent < 0.15
			isHardCode := ent > 5.85 && surf[16+7] > 0.35 // alta curvatura caótica normalizada
			if isExtreme || isHardCode {
				lo, hi := minV, maxV
				chN := &binols.Characteristic{Format: fPick, Dims: []int{r, c}, Unit: "raw", Lower: &lo, Upper: &hi, EsPotencial: true}
				wm := binols.WaveformMapMatch{
					Valido:     !isExtreme,
					Filas:      r,
					Cols:       c,
					Confianza:  35,
					Unidad:     "raw",
					Formato:    fPick,
					BigEndian:  perf.BigEndian,
					Entropia:   ent,
					Laplaciano: lap,
					EsRuido:    isExtreme,
					HasSurface: true,
					Surface:    surf,
				}
				feats := binols.ExtractMapFeatures(wm, chN, perf, nil, len(raw))
				out = append(out, neural.Sample{
					Features:     feats,
					ECUClass:     -1,
					MapClass:     0,
					FormatClass:  -1,
					AnomalyLabel: 1.0,
					Weight:       0.85,
				})
			}
		}
	}
	return out
}

func balanceCorpus(recs []corpusRecord, maxPerBucket int, seed int64) ([]corpusRecord, map[int]int, map[int]int) {
	type bkey struct{ ecu, mp int }
	buckets := map[bkey][]corpusRecord{}
	for _, r := range recs {
		k := bkey{r.Sample.ECUClass, r.Sample.MapClass}
		buckets[k] = append(buckets[k], r)
	}
	keys := make([]bkey, 0, len(buckets))
	for k := range buckets {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].ecu != keys[j].ecu {
			return keys[i].ecu < keys[j].ecu
		}
		return keys[i].mp < keys[j].mp
	})

	rng := rand.New(rand.NewSource(seed))
	ecuDist := map[int]int{}
	mapDist := map[int]int{}
	var out []corpusRecord
	for _, k := range keys {
		list := buckets[k]
		// Priorizar muestras con .bin real emparejado primero
		sort.SliceStable(list, func(i, j int) bool {
			return list[i].HasRealBin && !list[j].HasRealBin
		})
		if len(list) > maxPerBucket {
			// Mantener todas las de bin real (hasta límite) y muestrear aleatoriamente el resto
			realCut := 0
			for realCut < len(list) && list[realCut].HasRealBin {
				realCut++
			}
			if realCut >= maxPerBucket {
				list = list[:maxPerBucket]
			} else {
				rest := list[realCut:]
				rng.Shuffle(len(rest), func(i, j int) { rest[i], rest[j] = rest[j], rest[i] })
				list = append(list[:realCut], rest[:maxPerBucket-realCut]...)
			}
		} else if len(list) > 0 && len(list) < 12 {
			// Oversampling moderado de clases escasas (máx x3 hasta 12) conservando el mismo GroupKey
			origLen := len(list)
			for len(list) < 12 && len(list) < origLen*3 {
				list = append(list, list[len(list)%origLen])
			}
		}
		for _, r := range list {
			out = append(out, r)
			ecuDist[r.Sample.ECUClass]++
			mapDist[r.Sample.MapClass]++
		}
	}
	return out, ecuDist, mapDist
}

// splitGroupedRecords agrupa estrictamente por GroupKey (.bin/.xdf/.xml/.a2l) para evitar que mapas
// hermanos del mismo archivo aparezcan simultáneamente en entrenamiento y validación, estratificando
// por separado los grupos con .bin real y los grupos de solo definición (~80% train / ~20% val).
func splitGroupedRecords(recs []corpusRecord, trainRatio float64, seed int64) (train, val []corpusRecord) {
	byGroup := map[string][]corpusRecord{}
	groupHasBin := map[string]bool{}
	for _, r := range recs {
		gk := r.GroupKey
		if gk == "" {
			gk = fmt.Sprintf("anon-%d-%d", r.Sample.ECUClass, r.Sample.MapClass)
		}
		byGroup[gk] = append(byGroup[gk], r)
		if r.HasRealBin {
			groupHasBin[gk] = true
		}
	}
	if len(byGroup) <= 1 {
		return splitStratifiedRecords(recs, trainRatio, seed)
	}

	type ecuPoolKey struct {
		ecu    int
		hasBin bool
	}
	pools := map[ecuPoolKey][]string{}
	groupKeyOf := func(g string) ecuPoolKey {
		items := byGroup[g]
		ecu := 0
		if len(items) > 0 {
			ecu = items[0].Sample.ECUClass
		}
		return ecuPoolKey{ecu: ecu, hasBin: groupHasBin[g]}
	}
	for g := range byGroup {
		pk := groupKeyOf(g)
		pools[pk] = append(pools[pk], g)
	}
	var pkeys []ecuPoolKey
	for pk := range pools {
		sort.Strings(pools[pk])
		pkeys = append(pkeys, pk)
	}
	sort.Slice(pkeys, func(i, j int) bool {
		if pkeys[i].ecu != pkeys[j].ecu {
			return pkeys[i].ecu < pkeys[j].ecu
		}
		return !pkeys[i].hasBin && pkeys[j].hasBin
	})

	rng := rand.New(rand.NewSource(seed))
	splitPool := func(pool []string) {
		if len(pool) == 0 {
			return
		}
		if len(pool) == 1 {
			// Si solo existiera 1 grupo en este sub-pool, partir estratificado dentro de él
			tr, vl := splitStratifiedRecords(byGroup[pool[0]], trainRatio, seed+17)
			train = append(train, tr...)
			val = append(val, vl...)
			return
		}
		rng.Shuffle(len(pool), func(i, j int) { pool[i], pool[j] = pool[j], pool[i] })
		totalPool := 0
		for _, g := range pool {
			totalPool += len(byGroup[g])
		}
		targetVal := int(math.Round(float64(totalPool) * (1.0 - trainRatio)))
		if targetVal < 1 {
			targetVal = 1
		}
		maxVal := totalPool / 3
		if maxVal < 1 {
			maxVal = 1
		}
		poolTrain, poolVal := 0, 0
		for i, g := range pool {
			items := byGroup[g]
			// Reservar al menos 1 grupo para validación sin superar ~33% del pool si hay un grupo grande
			needVal := poolVal == 0 && i == len(pool)-1
			fitsVal := poolVal < targetVal && (poolVal+len(items) <= maxVal || poolVal == 0 && len(items) <= totalPool/2)
			if (needVal || fitsVal) && (poolTrain > 0 || i < len(pool)-1) {
				val = append(val, items...)
				poolVal += len(items)
			} else {
				train = append(train, items...)
				poolTrain += len(items)
			}
		}
		// Garantizar que si ningún grupo cupo en val (ej. 2 grupos desbalanceados), el menor va a val
		if poolVal == 0 && len(pool) >= 2 {
			smallest := pool[0]
			for _, g := range pool[1:] {
				if len(byGroup[g]) < len(byGroup[smallest]) {
					smallest = g
				}
			}
			var filtered []corpusRecord
			for _, r := range train {
				if r.GroupKey == smallest {
					val = append(val, r)
				} else {
					filtered = append(filtered, r)
				}
			}
			train = filtered
		}
	}

	for _, pk := range pkeys {
		splitPool(pools[pk])
	}
	return train, val
}

func splitStratifiedRecords(recs []corpusRecord, trainRatio float64, seed int64) (train, val []corpusRecord) {
	byMap := map[int][]corpusRecord{}
	for _, r := range recs {
		byMap[r.Sample.MapClass] = append(byMap[r.Sample.MapClass], r)
	}
	keys := make([]int, 0, len(byMap))
	for k := range byMap {
		keys = append(keys, k)
	}
	sort.Ints(keys)
	rng := rand.New(rand.NewSource(seed))
	for _, k := range keys {
		list := byMap[k]
		rng.Shuffle(len(list), func(i, j int) { list[i], list[j] = list[j], list[i] })
		cut := int(math.Round(float64(len(list)) * trainRatio))
		if cut < 1 && len(list) > 1 {
			cut = 1
		}
		if cut >= len(list) && len(list) > 1 {
			cut = len(list) - 1
		}
		train = append(train, list[:cut]...)
		val = append(val, list[cut:]...)
	}
	return train, val
}

func recomputePrototypes(m *neural.Model, samples []neural.Sample) {
	var sums [neural.NumMapClasses][neural.HiddenDim]float64
	var counts [neural.NumMapClasses]uint32
	for _, s := range samples {
		if s.MapClass <= 0 || s.MapClass >= neural.NumMapClasses || s.AnomalyLabel > 0.5 {
			continue
		}
		p := m.Predict(s.Features)
		for d := 0; d < neural.HiddenDim; d++ {
			sums[s.MapClass][d] += float64(p.Embedding[d])
		}
		counts[s.MapClass]++
	}
	for c := 0; c < neural.NumMapClasses; c++ {
		m.MapProtoCounts[c] = counts[c]
		if counts[c] == 0 {
			for d := 0; d < neural.HiddenDim; d++ {
				m.MapPrototypes[c][d] = 0
			}
			continue
		}
		var norm2 float64
		for d := 0; d < neural.HiddenDim; d++ {
			v := sums[c][d] / float64(counts[c])
			norm2 += v * v
		}
		inv := 1.0 / (math.Sqrt(norm2) + 1e-12)
		for d := 0; d < neural.HiddenDim; d++ {
			m.MapPrototypes[c][d] = float32((sums[c][d] / float64(counts[c])) * inv)
		}
	}
}

func evaluateNoiseRejection(m *neural.Model, noise []neural.Sample) float64 {
	if len(noise) == 0 {
		return 0
	}
	rejected := 0
	for _, s := range noise {
		p := m.Predict(s.Features)
		if p.AnomalyScore >= 0.50 || p.MapClass == 0 || p.IsOOD {
			rejected++
		}
	}
	return float64(rejected) / float64(len(noise))
}

func generateAnchorSamples(seed int64, reps int) []neural.Sample {
	// Arquetipos físicos sintéticos balanceados para familias menos presentes en GitHub público (EDC15/17/MD1/Delphi/Marelli)
	rng := rand.New(rand.NewSource(seed))
	type arch struct {
		ecuCls int
		perfil binols.PerfilECU
		mapCls int
		rows   int
		cols   int
		fmtVal binols.ValueFormat
		bigEnd bool
		unit   string
		axX    string
		axY    string
		ent    float64
		lap    float64
		lo, hi float64
	}
	archs := []arch{
		{1, binols.PerfilECU{Fabricante: "Bosch", Familia: "EDC15", Combustible: "DSL", Confianza: 90}, 1, 8, 16, binols.FormatUWord, false, "%", "RPM", "Pedal (%)", 4.4, 30, 0, 10000},
		{1, binols.PerfilECU{Fabricante: "Bosch", Familia: "EDC15", Combustible: "DSL", Confianza: 90}, 2, 1, 19, binols.FormatUWord, false, "Nm", "RPM", "", 3.6, 15, 1000, 4500},
		{2, binols.PerfilECU{Fabricante: "Bosch", Familia: "EDC16", Combustible: "DSL", BigEndian: true, Confianza: 92}, 3, 10, 16, binols.FormatUWord, true, "mbar", "RPM", "IQ (Fuel)", 4.8, 42, 980, 2600},
		{2, binols.PerfilECU{Fabricante: "Bosch", Familia: "EDC16", Combustible: "DSL", BigEndian: true, Confianza: 92}, 10, 13, 16, binols.FormatUWord, true, "mg/str", "RPM", "MAP (Pressure)", 4.6, 38, 1500, 7500},
		{3, binols.PerfilECU{Fabricante: "Bosch", Familia: "EDC17", Combustible: "DSL", Confianza: 95}, 3, 16, 16, binols.FormatUWord, false, "mbar", "RPM", "IQ (Fuel)", 4.7, 36, 1000, 2900},
		{3, binols.PerfilECU{Fabricante: "Bosch", Familia: "EDC17", Combustible: "DSL", Confianza: 95}, 7, 16, 16, binols.FormatUWord, false, "bar", "RPM", "IQ (Fuel)", 4.9, 44, 2500, 18000},
		{3, binols.PerfilECU{Fabricante: "Bosch", Familia: "EDC17", Combustible: "DSL", Confianza: 95}, 5, 16, 16, binols.FormatUWord, false, "mg/str", "RPM", "Engine Load", 4.7, 40, 200, 9500},
		{3, binols.PerfilECU{Fabricante: "Bosch", Familia: "EDC17", Combustible: "DSL", Confianza: 95}, 6, 14, 16, binols.FormatSWord, false, "deg", "RPM", "IQ (Fuel)", 4.5, 28, -500, 2500},
		{3, binols.PerfilECU{Fabricante: "Bosch", Familia: "MED17", Combustible: "GAS", Confianza: 92}, 8, 12, 16, binols.FormatUWord, false, "lambda", "RPM", "Engine Load", 4.1, 20, 7500, 10200},
		{3, binols.PerfilECU{Fabricante: "Bosch", Familia: "MED17", Combustible: "GAS", Confianza: 92}, 9, 12, 16, binols.FormatSByte, false, "deg", "RPM", "Engine Load", 4.2, 18, -10, 48},
		{4, binols.PerfilECU{Fabricante: "Bosch", Familia: "MD1", Combustible: "DSL", Confianza: 94}, 3, 16, 16, binols.FormatUWord, false, "mbar", "RPM", "IQ (Fuel)", 4.8, 38, 1000, 3200},
		{4, binols.PerfilECU{Fabricante: "Bosch", Familia: "MD1", Combustible: "DSL", Confianza: 94}, 2, 16, 16, binols.FormatFloat, false, "Nm", "RPM", "Pedal (%)", 5.3, 16, 0, 620},
		{4, binols.PerfilECU{Fabricante: "Bosch", Familia: "MD1", Combustible: "DSL", Confianza: 94}, 7, 16, 16, binols.FormatUWord, false, "bar", "RPM", "IQ (Fuel)", 5.0, 46, 3000, 22000},
		{4, binols.PerfilECU{Fabricante: "Bosch", Familia: "MG1", Combustible: "GAS", Confianza: 94}, 8, 12, 16, binols.FormatFloat, false, "lambda", "RPM", "Engine Load", 5.1, 0.12, 0.72, 1.05},
		{5, binols.PerfilECU{Fabricante: "Siemens", Familia: "SID", Combustible: "DSL", Confianza: 88}, 4, 16, 16, binols.FormatUWord, false, "%", "RPM", "IQ (Fuel)", 4.6, 35, 1000, 9500},
		{6, binols.PerfilECU{Fabricante: "Siemens", Familia: "PCR", Combustible: "DSL", Confianza: 88}, 11, 16, 16, binols.FormatUWord, false, "%", "RPM", "IQ (Fuel)", 4.4, 30, 0, 10000},
		{7, binols.PerfilECU{Fabricante: "Delphi", Familia: "DCM", Combustible: "DSL", Confianza: 88}, 7, 16, 16, binols.FormatUWord, false, "bar", "RPM", "IQ (Fuel)", 4.8, 42, 2500, 18000},
		{7, binols.PerfilECU{Fabricante: "Delphi", Familia: "DCM", Combustible: "DSL", Confianza: 88}, 2, 16, 16, binols.FormatUWord, false, "Nm", "RPM", "Pedal (%)", 4.6, 34, 0, 5000},
		{9, binols.PerfilECU{Fabricante: "Magneti Marelli", Familia: "MJD", Combustible: "DSL", BigEndian: true, Confianza: 88}, 3, 12, 16, binols.FormatUWord, true, "mbar", "RPM", "IQ (Fuel)", 4.7, 36, 1000, 2500},
		{9, binols.PerfilECU{Fabricante: "Magneti Marelli", Familia: "MJD", Combustible: "DSL", BigEndian: true, Confianza: 88}, 12, 8, 8, binols.FormatUWord, true, "°C", "Temp (°C)", "RPM", 3.9, 22, 600, 950},
		{3, binols.PerfilECU{Fabricante: "Bosch", Familia: "EDC17", Combustible: "DSL", Confianza: 90}, 13, 1, 16, binols.FormatUWord, false, "RPM", "RPM", "", 3.4, 12, 4200, 6800},
		{3, binols.PerfilECU{Fabricante: "Bosch", Familia: "EDC17", Combustible: "DSL", Confianza: 90}, 14, 8, 16, binols.FormatUByte, false, "", "", "", 2.0, 4, 0, 255},
	}

	var out []neural.Sample
	for _, a := range archs {
		for rep := 0; rep < reps; rep++ {
			jitter := func(v, pct float64) float64 {
				return v * (1.0 + (rng.Float64()*2-1)*pct)
			}
			bo := "MSB_FIRST"
			if a.bigEnd {
				bo = "MSB_LAST"
			}
			lo, hi := jitter(a.lo, 0.12), jitter(a.hi, 0.12)
			ch := binols.Characteristic{
				Format:      a.fmtVal,
				ByteOrder:   bo,
				Dims:        []int{a.rows, a.cols},
				Unit:        a.unit,
				AxisXName:   a.axX,
				AxisYName:   a.axY,
				AxisX:       synthAxisValues(a.axX, a.cols),
				AxisY:       synthAxisValues(a.axY, a.rows),
				Lower:       &lo,
				Upper:       &hi,
				EsPotencial: true,
			}
			wm := binols.WaveformMapMatch{
				Valido:     true,
				Filas:      a.rows,
				Cols:       a.cols,
				Confianza:  85,
				Unidad:     a.unit,
				Formato:    a.fmtVal,
				BigEndian:  a.bigEnd,
				Entropia:   jitter(a.ent, 0.12),
				Laplaciano: jitter(a.lap, 0.20),
				EjeX:       ch.AxisX,
				EjeY:       ch.AxisY,
				EjeXNombre: a.axX,
				EjeYNombre: a.axY,
				EsCurva1D:  a.rows == 1,
				HasSurface: true,
				Surface:    binols.SynthesizeArchetypeSurface(a.mapCls, a.rows, a.cols, lo, hi, a.fmtVal, len(ch.AxisX) > 0 || len(ch.AxisY) > 0),
			}
			feats := binols.ExtractMapFeatures(wm, &ch, a.perfil, nil, 2*1024*1024)
			_, _, fmtCls := binols.InferirClasesParaAprendizaje(ch, a.perfil)
			out = append(out, neural.Sample{
				Features:     feats,
				ECUClass:     a.ecuCls,
				MapClass:     a.mapCls,
				FormatClass:  fmtCls,
				AnomalyLabel: 0.0,
				Weight:       1.0,
			})
			// En entrenamiento (reps >= 16), emitir vista ciega para aprender por topología 2D sin depender de unidad/ejes
			if reps >= 16 && rep%2 == 1 {
				blindCh := ch
				blindCh.Unit = "raw"
				blindCh.AxisXName = ""
				blindCh.AxisYName = ""
				blindCh.AxisX = nil
				blindCh.AxisY = nil
				blindWM := wm
				blindWM.Unidad = "raw"
				blindWM.Confianza = 44
				blindWM.EjeXNombre = ""
				blindWM.EjeYNombre = ""
				blindWM.EjeX = nil
				blindWM.EjeY = nil
				blindWM.Surface = binols.SynthesizeArchetypeSurface(a.mapCls, a.rows, a.cols, lo, hi, a.fmtVal, false)
				bFeats := binols.ExtractMapFeatures(blindWM, &blindCh, a.perfil, nil, 2*1024*1024)
				out = append(out, neural.Sample{
					Features:     bFeats,
					ECUClass:     a.ecuCls,
					MapClass:     a.mapCls,
					FormatClass:  fmtCls,
					AnomalyLabel: 0.0,
					Weight:       0.95,
				})
			}
		}
	}
	return out
}

type evalMetrics struct {
	mapAcc  float64
	ecuAcc  float64
	fmtAcc  float64
	oodRate float64
}

func evaluateModel(m *neural.Model, samples []neural.Sample) evalMetrics {
	if len(samples) == 0 {
		return evalMetrics{}
	}
	var mapOK, mapTot, ecuOK, ecuTot, fmtOK, fmtTot, oodCnt int
	for _, s := range samples {
		p := m.Predict(s.Features)
		if p.IsOOD {
			oodCnt++
		}
		if s.MapClass >= 0 {
			mapTot++
			if p.MapClass == s.MapClass {
				mapOK++
			}
		}
		if s.ECUClass >= 0 {
			ecuTot++
			if p.ECUClass == s.ECUClass {
				ecuOK++
			}
		}
		if s.FormatClass >= 0 {
			fmtTot++
			if p.FormatClass == s.FormatClass {
				fmtOK++
			}
		}
	}
	div := func(a, b int) float64 {
		if b == 0 {
			return 0
		}
		return float64(a) / float64(b)
	}
	return evalMetrics{
		mapAcc:  div(mapOK, mapTot),
		ecuAcc:  div(ecuOK, ecuTot),
		fmtAcc:  div(fmtOK, fmtTot),
		oodRate: div(oodCnt, len(samples)),
	}
}

func buildCanonicalTemplates(recs []corpusRecord, maxTemplates int) []binols.MapTemplateRule {
	agg := map[templateKey]*templateAgg{}
	for _, r := range recs {
		if r.Sample.ECUClass <= 0 || r.Sample.ECUClass >= neural.NumECUClasses ||
			r.Sample.MapClass <= 0 || r.Sample.MapClass >= neural.NumMapClasses {
			continue
		}
		k := templateKey{
			ECUClass:  r.Sample.ECUClass,
			MapClass:  r.Sample.MapClass,
			Rows:      r.Rows,
			Cols:      r.Cols,
			Format:    r.Format.Nombre(),
			BigEndian: r.BigEndian,
		}
		a, ok := agg[k]
		if !ok {
			a = &templateAgg{Key: k}
			agg[k] = a
		}
		a.Count++
		if a.Unit == "" && r.Unit != "" && r.Unit != "raw" && len(r.Unit) <= 12 {
			a.Unit = r.Unit
		}
		if a.AxisXType == "" && r.AxisXType != "" {
			a.AxisXType = r.AxisXType
		}
		if a.AxisYType == "" && r.AxisYType != "" {
			a.AxisYType = r.AxisYType
		}
	}
	list := make([]*templateAgg, 0, len(agg))
	for _, a := range agg {
		if a.Count >= 2 {
			list = append(list, a)
		}
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].Count != list[j].Count {
			return list[i].Count > list[j].Count
		}
		if list[i].Key.ECUClass != list[j].Key.ECUClass {
			return list[i].Key.ECUClass < list[j].Key.ECUClass
		}
		return list[i].Key.MapClass < list[j].Key.MapClass
	})
	if len(list) > maxTemplates {
		list = list[:maxTemplates]
	}

	out := make([]binols.MapTemplateRule, 0, len(list))
	for i, a := range list {
		ecuFam := neural.ECUClassNames[a.Key.ECUClass]
		mapName := neural.MapClassNames[a.Key.MapClass]
		u := binols.UnidadSugeridaMapaNN(mapName)
		if u == "" {
			u = "raw"
		}
		out = append(out, binols.MapTemplateRule{
			ID:        fmt.Sprintf("tpl-v2-%03d-%dx%d", i+1, a.Key.Rows, a.Key.Cols),
			ECUFamily: ecuFam,
			MapClass:  a.Key.MapClass,
			Nombre:    mapName,
			Rows:      a.Key.Rows,
			Cols:      a.Key.Cols,
			Format:    a.Key.Format,
			BigEndian: a.Key.BigEndian,
			Unit:      u,
			Factor:    1.0,
			Offset:    0.0,
			AxisXType: a.AxisXType,
			AxisYType: a.AxisYType,
		})
	}
	return out
}

func readMatrix(slice []byte, r, col int, format binols.ValueFormat, bigEnd bool) ([][]float64, float64, float64) {
	mat := make([][]float64, r)
	minV, maxV := math.Inf(1), math.Inf(-1)
	elemSize := format.Tamano()
	if elemSize <= 0 {
		elemSize = 2
	}
	for i := 0; i < r; i++ {
		row := make([]float64, col)
		for j := 0; j < col; j++ {
			off := (i*col + j) * elemSize
			var v float64
			if off+elemSize <= len(slice) {
				switch format {
				case binols.FormatUByte:
					v = float64(slice[off])
				case binols.FormatSByte:
					v = float64(int8(slice[off]))
				case binols.FormatSWord:
					if bigEnd {
						v = float64(int16(binary.BigEndian.Uint16(slice[off : off+2])))
					} else {
						v = float64(int16(binary.LittleEndian.Uint16(slice[off : off+2])))
					}
				case binols.FormatULong:
					if bigEnd {
						v = float64(binary.BigEndian.Uint32(slice[off : off+4]))
					} else {
						v = float64(binary.LittleEndian.Uint32(slice[off : off+4]))
					}
				case binols.FormatSLong:
					if bigEnd {
						v = float64(int32(binary.BigEndian.Uint32(slice[off : off+4])))
					} else {
						v = float64(int32(binary.LittleEndian.Uint32(slice[off : off+4])))
					}
				case binols.FormatFloat:
					var u uint32
					if bigEnd {
						u = binary.BigEndian.Uint32(slice[off : off+4])
					} else {
						u = binary.LittleEndian.Uint32(slice[off : off+4])
					}
					fv := float64(math.Float32frombits(u))
					if !math.IsNaN(fv) && !math.IsInf(fv, 0) {
						v = fv
					}
				default:
					if bigEnd {
						v = float64(binary.BigEndian.Uint16(slice[off : off+2]))
					} else {
						v = float64(binary.LittleEndian.Uint16(slice[off : off+2]))
					}
				}
			}
			row[j] = v
			if v < minV {
				minV = v
			}
			if v > maxV {
				maxV = v
			}
		}
		mat[i] = row
	}
	if math.IsInf(minV, 0) {
		minV, maxV = 0, 0
	}
	return mat, minV, maxV
}

func calcEntropy(b []byte) float64 {
	if len(b) == 0 {
		return 0
	}
	var freq [256]int
	for _, x := range b {
		freq[x]++
	}
	inv := 1.0 / float64(len(b))
	ent := 0.0
	for _, c := range freq {
		if c > 0 {
			p := float64(c) * inv
			ent -= p * math.Log2(p)
		}
	}
	return ent
}

func calcLaplacian(mat [][]float64) float64 {
	r := len(mat)
	if r < 2 || len(mat[0]) < 2 {
		return 0
	}
	c := len(mat[0])
	sum, cnt := 0.0, 0
	for i := 1; i < r-1; i++ {
		for j := 1; j < c-1; j++ {
			sum += math.Abs(4*mat[i][j] - mat[i-1][j] - mat[i+1][j] - mat[i][j-1] - mat[i][j+1])
			cnt++
		}
	}
	if cnt == 0 {
		for i := 0; i < r; i++ {
			for j := 1; j < c; j++ {
				sum += math.Abs(mat[i][j] - mat[i][j-1])
				cnt++
			}
		}
	}
	if cnt == 0 {
		return 0
	}
	return sum / float64(cnt)
}

func printDistribution(title string, dist map[int]int, names []string) {
	keys := make([]int, 0, len(dist))
	for k := range dist {
		keys = append(keys, k)
	}
	sort.Ints(keys)
	var parts []string
	for _, k := range keys {
		lbl := strconv.Itoa(k)
		if k >= 0 && k < len(names) {
			lbl = names[k]
		}
		parts = append(parts, fmt.Sprintf("%s=%d", lbl, dist[k]))
	}
	fmt.Printf("  %s: %s\n", title, strings.Join(parts, ", "))
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
