// Motor v4-Pro training pipeline for binols-train (pure Go, CGO_ENABLED=0, 0 deps):
//   - High-capacity dual-branch CNN 2D 8x8 + 3x SwiGLU(256) (~440k params, 5.2x v3)
//   - 50% Modality Dropout (forces spatial 8x8 + raw domain mastery for blind .bin scans)
//   - Inverse-sqrt class balancing + Dropout + Label Smoothing + Cosine LR schedule
//   - Honest real-INT8 evaluation (Val real, .bin 100% blind, Golden hold-out, Hard Noise)
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package main

import (
	"encoding/json"
	"fmt"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"strings"

	"binols"
	"binols/neural"
)

func runTrainV4(corpusDir, outModel, outInt8, outTemplates string, modelVer uint64, epochs, maxPerBucket int, dropout, labelSmooth float32) {
	fmt.Printf("=== Binols Neural Trainer v%d (Zero-Trust Pure-Go, arch=v4-Pro ~440k) ===\n", modelVer)
	recs, stats, err := extractCorpus(corpusDir)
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

	balanced, ecuDist, mapDist := balanceCorpus(recs, maxPerBucket, 72409)
	fmt.Printf("Dataset balanceado: %d muestras reales | familias ECU activas=%d | clases mapa activas=%d\n",
		len(balanced), len(ecuDist), len(mapDist))
	printDistribution("Distribución ECU", ecuDist, neural.ECUClassNames[:])
	printDistribution("Distribución Mapas", mapDist, neural.MapClassNames[:])

	trainRecs, valRecs := splitGroupedRecords(balanced, 0.80, 72411)
	var trainReal, valReal, valBlindReal []neural.SampleV4
	for _, r := range trainRecs {
		trainReal = append(trainReal, r.SampleV4)
		if r.BlindSampleV4 != nil {
			trainReal = append(trainReal, *r.BlindSampleV4)
		}
	}
	for _, r := range valRecs {
		valReal = append(valReal, r.SampleV4)
		if r.BlindSampleV4 != nil {
			valBlindReal = append(valBlindReal, *r.BlindSampleV4)
		}
	}

	// Pesos balanceados por frecuencia inversa 1/sqrt(freq) para clases minoritarias en trainReal
	clsFreq := make(map[int]int, neural.NumMapClasses)
	for _, s := range trainReal {
		if s.MapClass > 0 {
			clsFreq[s.MapClass]++
		}
	}
	var avgFreq float64
	for _, c := range clsFreq {
		avgFreq += float64(c)
	}
	if len(clsFreq) > 0 {
		avgFreq /= float64(len(clsFreq))
	}
	for i := range trainReal {
		if f := clsFreq[trainReal[i].MapClass]; f > 0 && avgFreq > 0 {
			boost := math.Sqrt(avgFreq / float64(f))
			if boost < 0.65 {
				boost = 0.65
			} else if boost > 2.2 {
				boost = 2.2
			}
			trainReal[i].Weight *= float32(boost)
		}
	}

	anchorTrain := projectSamplesToV4(generateAnchorSamples(72401, 24))
	anchorHoldout := projectSamplesToV4(generateAnchorSamples(79999, 10))
	allNoise := extractNoiseSamplesV4FromBins(corpusDir, 640, 72413)
	noiseCut := (len(allNoise) * 4) / 5
	noiseTrain, noiseVal := allNoise[:noiseCut], allNoise[noiseCut:]
	fmt.Printf("Split agrupado v4: train_real=%d | val_real=%d | val_bin_ciego=%d | anchor_train=%d | golden_holdout=%d | ruido_train=%d | ruido_val=%d\n",
		len(trainReal), len(valReal), len(valBlindReal), len(anchorTrain), len(anchorHoldout), len(noiseTrain), len(noiseVal))

	baseV4 := binols.NewBootstrappedNeuralEngineV4().Model
	bVal := evaluateModelV4(baseV4, valReal)
	bBlind := evaluateModelV4(baseV4, valBlindReal)
	bGolden := evaluateModelV4(baseV4, anchorHoldout)
	bNoiseRej := evaluateNoiseRejectionV4(baseV4, noiseVal)
	fmt.Printf("\n[ANTES - Modelo base bootstrap v4-Pro (%d params)]\n"+
		"  Validación real (%d):       MapAcc=%.2f%% | ECUAcc=%.2f%% | FmtAcc=%.2f%% | OOD=%.1f%%\n"+
		"  Validación .bin ciego (%d): MapAcc=%.2f%% | ECUAcc=%.2f%% | FmtAcc=%.2f%%\n"+
		"  Golden hold-out (%d):       MapAcc=%.2f%% | ECUAcc=%.2f%% | FmtAcc=%.2f%%\n"+
		"  Rechazo ruido+hard (%d):    %.2f%%\n",
		baseV4.ParamCount(),
		len(valReal), bVal.mapAcc*100, bVal.ecuAcc*100, bVal.fmtAcc*100, bVal.oodRate*100,
		len(valBlindReal), bBlind.mapAcc*100, bBlind.ecuAcc*100, bBlind.fmtAcc*100,
		len(anchorHoldout), bGolden.mapAcc*100, bGolden.ecuAcc*100, bGolden.fmtAcc*100,
		len(noiseVal), bNoiseRej*100)

	allTrain := make([]neural.SampleV4, 0, len(trainReal)+len(anchorTrain)+len(noiseTrain))
	allTrain = append(allTrain, trainReal...)
	allTrain = append(allTrain, anchorTrain...)
	allTrain = append(allTrain, noiseTrain...)

	m := neural.NewModelV4(72420)
	rawXs := make([][neural.V4InputDim]float32, len(allTrain))
	for i := range allTrain {
		rawXs[i] = allTrain[i].Features
	}
	m.FitScalerV4(rawXs)

	rng := rand.New(rand.NewSource(72421))
	order := make([]int, len(allTrain))
	for i := range order {
		order[i] = i
	}
	const batchSize = 64
	for ep := 0; ep < epochs; ep++ {
		rng.Shuffle(len(order), func(i, j int) { order[i], order[j] = order[j], order[i] })
		prog := float64(ep) / float64(maxInt(1, epochs))
		lr := float32(0.0005 + 0.5*(0.0045-0.0005)*(1.0+math.Cos(math.Pi*prog)))
		var lossSum float32
		batches := 0
		for s := 0; s < len(order); s += batchSize {
			e := s + batchSize
			if e > len(order) {
				e = len(order)
			}
			batch := make([]neural.SampleV4, 0, e-s)
			for _, idx := range order[s:e] {
				smp := allTrain[idx]
				// Modality Dropout 50%: fuerza a la mini-CNN 8x8 y stats crudos a dominar sin depender de unidades/ejes
				if smp.AnomalyLabel <= 0.5 && rng.Float32() < 0.50 {
					smp.Features[18] = 0
					smp.Features[56] = 0
					smp.Features[57] = 0
					smp.Features[58] = 0
					smp.Features[59] = 0
					for k := 64; k <= 71; k++ {
						smp.Features[k] = 0
					}
					smp.Features[26] = 0
					smp.Features[27] = 0
					smp.Features[62] = 0
					smp.Features[63] = 0
				}
				// Invariancia a lecturas parciales de calibración OBD (8 KB..4 MB)
				if rng.Float32() < 0.15 {
					smp.Features[35] = float32(0.50 + rng.Float64()*0.42)
				}
				// Ruido gaussiano suave sobre rejilla espacial 8x8
				for g := 0; g < neural.V4SurfaceDim; g++ {
					v := smp.Features[neural.V4TabularDim+g] + float32(rng.NormFloat64()*0.015)
					if v < 0 {
						v = 0
					} else if v > 1 {
						v = 1
					}
					smp.Features[neural.V4TabularDim+g] = v
				}
				batch = append(batch, smp)
			}
			st := m.TrainBaseBatchV4(batch, neural.TrainV4Options{
				LR:          lr,
				WeightDecay: 5e-4,
				Dropout:     dropout,
				LabelSmooth: labelSmooth,
			})
			lossSum += st.Loss
			batches++
		}
		if ep == 0 || (ep+1)%3 == 0 || ep == epochs-1 {
			fmt.Printf("  epoch %02d/%02d | lr=%.4f | loss=%.4f\n", ep+1, epochs, lr, lossSum/float32(maxInt(1, batches)))
		}
	}

	m.ModelVersion = modelVer
	m.CalibrateTemperaturesV4(valReal)
	m.OODThreshold = 0.66
	m.SnapshotBaseState()

	int8Probe, err := neural.SaveBNN(m, neural.SaveOptions{QuantMode: neural.QuantInt8})
	if err != nil {
		fmt.Fprintf(os.Stderr, "error cuantizando v4 INT8: %v\n", err)
		os.Exit(1)
	}
	mInt8, _, err := neural.LoadBNN(int8Probe, neural.LoadOptions{})
	if err != nil {
		fmt.Fprintf(os.Stderr, "error recargando v4 INT8: %v\n", err)
		os.Exit(1)
	}

	v4Val := evaluateModelV4(mInt8, valReal)
	v4Blind := evaluateModelV4(mInt8, valBlindReal)
	v4Golden := evaluateModelV4(mInt8, anchorHoldout)
	v4NoiseRej := evaluateNoiseRejectionV4(mInt8, noiseVal)
	fmt.Printf("\n[DESPUÉS - Modelo v%d v4-Pro INT8 real (%d params, %d bytes INT8, esquema v%d, CNN 8x8 + 3xSwiGLU(256), replay=%d)]\n"+
		"  Validación real (%d):       MapAcc=%.2f%% (Δ%+.2fpp) | ECUAcc=%.2f%% (Δ%+.2fpp) | FmtAcc=%.2f%% (Δ%+.2fpp) | OOD=%.1f%%\n"+
		"  Validación .bin ciego (%d): MapAcc=%.2f%% (Δ%+.2fpp) | ECUAcc=%.2f%% (Δ%+.2fpp) | FmtAcc=%.2f%%\n"+
		"  Golden hold-out (%d):       MapAcc=%.2f%% | ECUAcc=%.2f%% | FmtAcc=%.2f%%\n"+
		"  Rechazo ruido+hard (%d):    %.2f%% | Temps=(Map:%.2f ECU:%.2f Fmt:%.2f)\n",
		modelVer, mInt8.ParamCount(), len(int8Probe), neural.FeatureSchemaV4, mInt8.ReplayCount(),
		len(valReal),
		v4Val.mapAcc*100, (v4Val.mapAcc-bVal.mapAcc)*100,
		v4Val.ecuAcc*100, (v4Val.ecuAcc-bVal.ecuAcc)*100,
		v4Val.fmtAcc*100, (v4Val.fmtAcc-bVal.fmtAcc)*100,
		v4Val.oodRate*100,
		len(valBlindReal),
		v4Blind.mapAcc*100, (v4Blind.mapAcc-bBlind.mapAcc)*100,
		v4Blind.ecuAcc*100, (v4Blind.ecuAcc-bBlind.ecuAcc)*100,
		v4Blind.fmtAcc*100,
		len(anchorHoldout), v4Golden.mapAcc*100, v4Golden.ecuAcc*100, v4Golden.fmtAcc*100,
		len(noiseVal), v4NoiseRej*100, m.Temperature, m.TempECU, m.TempFormat)

	if v4Val.mapAcc < bVal.mapAcc || v4Golden.mapAcc < 0.85 {
		fmt.Fprintf(os.Stderr, "GATEKEEPER v4 INT8 RECHAZADO: v4Val.mapAcc=%.4f (base=%.4f) v4Golden.mapAcc=%.4f\n",
			v4Val.mapAcc, bVal.mapAcc, v4Golden.mapAcc)
		os.Exit(1)
	}

	bnnFP32, err := neural.SaveBNN(m, neural.SaveOptions{QuantMode: neural.QuantFP32})
	if err != nil {
		fmt.Fprintf(os.Stderr, "error guardando v4 FP32: %v\n", err)
		os.Exit(1)
	}
	if err := os.WriteFile(outModel, bnnFP32, 0o644); err != nil {
		fmt.Fprintf(os.Stderr, "error escribiendo %s: %v\n", outModel, err)
		os.Exit(1)
	}
	fmt.Printf("\nModelo maestro v%d v4-Pro guardado -> %s (%d bytes FP32)\n", modelVer, outModel, len(bnnFP32))

	if strings.TrimSpace(outInt8) != "" {
		if err := os.WriteFile(outInt8, int8Probe, 0o644); err != nil {
			fmt.Fprintf(os.Stderr, "error escribiendo %s: %v\n", outInt8, err)
			os.Exit(1)
		}
		fmt.Printf("Modelo v%d v4-Pro INT8 guardado -> %s (%d bytes INT8)\n", modelVer, outInt8, len(int8Probe))
	}

	if strings.TrimSpace(outTemplates) != "" {
		tpls := buildCanonicalTemplates(recs, 96)
		rawTpl, err := json.MarshalIndent(tpls, "", "  ")
		if err != nil {
			fmt.Fprintf(os.Stderr, "error serializando plantillas: %v\n", err)
			os.Exit(1)
		}
		if err := os.WriteFile(outTemplates, rawTpl, 0o644); err != nil {
			fmt.Fprintf(os.Stderr, "error escribiendo %s: %v\n", outTemplates, err)
			os.Exit(1)
		}
		fmt.Printf("Plantillas canónicas agregadas -> %s (%d plantillas, 0 texto externo crudo)\n", outTemplates, len(tpls))
	}
}

func projectSamplesToV4(in []neural.Sample) []neural.SampleV4 {
	out := make([]neural.SampleV4, len(in))
	for i, s := range in {
		out[i] = neural.SampleV4{
			Features:     neural.ProjectV3FeaturesToV4(s.Features),
			ECUClass:     s.ECUClass,
			MapClass:     s.MapClass,
			FormatClass:  s.FormatClass,
			AnomalyLabel: s.AnomalyLabel,
			Weight:       s.Weight,
		}
	}
	return out
}

func extractNoiseSamplesV4FromBins(root string, maxSamples int, seed int64) []neural.SampleV4 {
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
	var out []neural.SampleV4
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
			surf8, rawMin, rawMax, rawP10, rawP90 := binols.ComputeMapSurface8x8AndRawStats(mat)
			isExtreme := (ent > 7.0 && lap > 3500) || ent < 0.15
			isHardCode := ent > 5.85 && surf[16+7] > 0.35
			if isExtreme || isHardCode {
				lo, hi := minV, maxV
				chN := &binols.Characteristic{Format: fPick, Dims: []int{r, c}, Unit: "raw", Lower: &lo, Upper: &hi, EsPotencial: true}
				wm := binols.WaveformMapMatch{
					Valido:        !isExtreme,
					Filas:         r,
					Cols:          c,
					Confianza:     35,
					Unidad:        "raw",
					Formato:       fPick,
					BigEndian:     perf.BigEndian,
					Entropia:      ent,
					Laplaciano:    lap,
					EsRuido:       isExtreme,
					HasSurface:    true,
					Surface:       surf,
					HasSurface8x8: true,
					Surface8x8:    surf8,
					HasRawRange:   true,
					RawMin:        rawMin,
					RawMax:        rawMax,
					RawP10:        rawP10,
					RawP90:        rawP90,
					ROMOffset:     float32(float64(off) / float64(len(raw))),
				}
				feats := binols.ExtractMapFeaturesV4(wm, chN, perf, nil, len(raw))
				out = append(out, neural.SampleV4{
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

func evaluateModelV4(m *neural.Model, samples []neural.SampleV4) evalMetrics {
	if len(samples) == 0 {
		return evalMetrics{}
	}
	var mapOK, mapTot, ecuOK, ecuTot, fmtOK, fmtTot, oodCnt int
	for _, s := range samples {
		p := m.PredictV4(s.Features)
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

func evaluateNoiseRejectionV4(m *neural.Model, noise []neural.SampleV4) float64 {
	if len(noise) == 0 {
		return 0
	}
	rejected := 0
	for _, s := range noise {
		p := m.PredictV4(s.Features)
		if p.AnomalyScore >= 0.50 || p.MapClass == 0 || p.IsOOD {
			rejected++
		}
	}
	return float64(rejected) / float64(len(noise))
}
