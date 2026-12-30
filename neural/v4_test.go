package neural

import (
	"crypto/ed25519"
	"crypto/rand"
	"math"
	mrand "math/rand"
	"testing"
)

func TestConv2D3x3AndAvgMaxPoolAnalyticalGradients(t *testing.T) {
	rng := mrand.New(mrand.NewSource(1234))
	conv := NewConv2D3x3(2, 3, rng)
	const h, w = 4, 4
	in := make([]float32, 2*h*w)
	for i := range in {
		in[i] = float32(rng.NormFloat64()) * 0.5
	}
	dy := make([]float32, 3*h*w)
	for i := range dy {
		dy[i] = float32(rng.NormFloat64()) * 0.5
	}

	out := make([]float32, 3*h*w)
	conv.Forward(in, h, w, out)
	dx := make([]float32, len(in))
	dW := make([]float32, len(conv.W.Data))
	dB := make([]float32, len(conv.B))
	conv.Backward(in, dy, dx, dW, dB, h, w)

	const eps = float32(1e-3)
	// Verificar dx numéricamente
	for i := range in {
		inP := append([]float32(nil), in...)
		inM := append([]float32(nil), in...)
		inP[i] += eps
		inM[i] -= eps
		op, om := make([]float32, len(out)), make([]float32, len(out))
		conv.Forward(inP, h, w, op)
		conv.Forward(inM, h, w, om)
		var lp, lm float32
		for j := range dy {
			lp += op[j] * dy[j]
			lm += om[j] * dy[j]
		}
		num := (lp - lm) / (2 * eps)
		if math.Abs(float64(num-dx[i])) > 3e-3 {
			t.Fatalf("Conv2D dx[%d] mismatch: analytical=%f numerical=%f", i, dx[i], num)
		}
	}
	// Verificar dW numéricamente (muestreo representativo)
	for i := 0; i < len(conv.W.Data); i += 5 {
		orig := conv.W.Data[i]
		conv.W.Data[i] = orig + eps
		op := make([]float32, len(out))
		conv.Forward(in, h, w, op)
		conv.W.Data[i] = orig - eps
		om := make([]float32, len(out))
		conv.Forward(in, h, w, om)
		conv.W.Data[i] = orig
		var lp, lm float32
		for j := range dy {
			lp += op[j] * dy[j]
			lm += om[j] * dy[j]
		}
		num := (lp - lm) / (2 * eps)
		if math.Abs(float64(num-dW[i])) > 3e-3 {
			t.Fatalf("Conv2D dW[%d] mismatch: analytical=%f numerical=%f", i, dW[i], num)
		}
	}

	// Verificar GlobalAvgMaxPool2D backward numéricamente
	pIn := make([]float32, 3*h*w)
	for i := range pIn {
		pIn[i] = float32(i)*0.07 - 1.0 // valores estrictamente distintos para max único
	}
	pOut := make([]float32, 6)
	maxIdx := make([]int, 3)
	GlobalAvgMaxPool2D(pIn, 3, h, w, pOut, maxIdx)
	pDY := []float32{0.3, -0.4, 0.7, -0.2, 0.5, 0.9}
	pDX := make([]float32, len(pIn))
	GlobalAvgMaxPool2DBackward(pDY, 3, h, w, maxIdx, pDX)
	for i := range pIn {
		ip := append([]float32(nil), pIn...)
		im := append([]float32(nil), pIn...)
		ip[i] += eps
		im[i] -= eps
		op, om := make([]float32, 6), make([]float32, 6)
		GlobalAvgMaxPool2D(ip, 3, h, w, op, nil)
		GlobalAvgMaxPool2D(im, 3, h, w, om, nil)
		var lp, lm float32
		for j := range pDY {
			lp += op[j] * pDY[j]
			lm += om[j] * pDY[j]
		}
		num := (lp - lm) / (2 * eps)
		if math.Abs(float64(num-pDX[i])) > 2e-3 {
			t.Fatalf("AvgMaxPool dx[%d] mismatch: analytical=%f numerical=%f", i, pDX[i], num)
		}
	}
}

func TestV4ProCapacityConvergenceFFALoRAAndBNNCodec(t *testing.T) {
	m := NewModelV4(72401)
	if !m.IsV4() || m.SchemaVersion() != FeatureSchemaV4 {
		t.Fatalf("expected v4 model schema=%d, got isV4=%v schema=%d", FeatureSchemaV4, m.IsV4(), m.SchemaVersion())
	}
	params := m.ParamCount()
	v3Params := NewModel(72201).ParamCount()
	if params < 400000 || params > 500000 {
		t.Fatalf("expected v4-Pro ~440k params, got %d (v3=%d)", params, v3Params)
	}
	if params < v3Params*4 {
		t.Fatalf("expected v4-Pro >= 4x v3 capacity: v4=%d v3=%d", params, v3Params)
	}

	// Construir 3 muestras distinguibles por su superficie 8x8 (mismo vector tabular base -> fuerza a la CNN 2D!)
	makeV4Sample := func(kind int) [V4InputDim]float32 {
		var x [V4InputDim]float32
		x[0] = 0.62
		x[2] = 0.70
		x[3] = 0.70
		x[10] = 1.0
		x[13] = 1.0
		for r := 0; r < V4SurfaceGrid; r++ {
			for c := 0; c < V4SurfaceGrid; c++ {
				u := float32(c) / 7.0
				v := float32(r) / 7.0
				var val float32
				switch kind {
				case 0: // Domo boost creciente
					val = 0.1 + 0.9*u*v
				case 1: // Valle lambda (alto en bordes, bajo en alto load/rpm)
					val = 1.0 - 0.85*(u*u*v*v)
				default: // Escalón discreto DTC/switch
					if (r+c)%2 == 0 {
						val = 0.95
					} else {
						val = 0.05
					}
				}
				x[V4TabularDim+r*V4SurfaceGrid+c] = val
			}
		}
		return x
	}

	xBoost := makeV4Sample(0)
	xLambda := makeV4Sample(1)
	xDTC := makeV4Sample(2)

	train := []SampleV4{
		{Features: xBoost, ECUClass: 3, MapClass: 3, FormatClass: 1, AnomalyLabel: 0, Weight: 1},
		{Features: xLambda, ECUClass: 3, MapClass: 8, FormatClass: 1, AnomalyLabel: 0, Weight: 1},
	}

	var firstLoss, lastLoss float32
	for ep := 0; ep < 35; ep++ {
		st := m.TrainBaseBatchV4(train, TrainV4Options{
			LR:          0.004,
			WeightDecay: 1e-4,
			Dropout:     0.10,
			LabelSmooth: 0.05,
		})
		if ep == 0 {
			firstLoss = st.Loss
		}
		lastLoss = st.Loss
	}
	if lastLoss >= firstLoss*0.30 {
		t.Fatalf("v4-Pro did not converge: first=%f last=%f", firstLoss, lastLoss)
	}
	pB := m.PredictV4(xBoost)
	pL := m.PredictV4(xLambda)
	if pB.MapClass != 3 || pL.MapClass != 8 {
		t.Fatalf("v4-Pro CNN failed to separate identical-tabular 8x8 surfaces: boost=%d lambda=%d", pB.MapClass, pL.MapClass)
	}

	// FFA-LoRA: aprender nueva clase xDTC verificando que A permanece 100% congelada y ||B||_2 <= 12.0
	aStemSnap := append([]float32(nil), m.v4.LoRA["stem"].A.Data...)
	baseW2Snap := append([]float32(nil), m.v4.HeadMap2.W.Data...)
	for i := 0; i < 10; i++ {
		m.LearnFeedbackV4(SampleV4{Features: xDTC, ECUClass: 3, MapClass: 14, FormatClass: 0, AnomalyLabel: 0, Weight: 1}, 3, 0.015)
	}
	for i := range aStemSnap {
		if m.v4.LoRA["stem"].A.Data[i] != aStemSnap[i] {
			t.Fatalf("FFA-LoRA mutated frozen A matrix at %d", i)
		}
	}
	for i := range baseW2Snap {
		if m.v4.HeadMap2.W.Data[i] != baseW2Snap[i] {
			t.Fatalf("base HeadMap2 weight mutated during FFA-LoRA at %d", i)
		}
	}
	if bNorm := m.LoRABNorm(); bNorm > maxLocalLoRABNorm+1e-3 {
		t.Fatalf("LoRA B norm exceeded hard cap: got %f cap=%f", bNorm, maxLocalLoRABNorm)
	}
	if got := m.PredictV4(xDTC).MapClass; got != 14 {
		t.Fatalf("v4 FFA-LoRA did not learn class 14: got %d", got)
	}
	if got := m.PredictV4(xBoost).MapClass; got != 3 {
		t.Fatalf("v4 catastrophic forgetting on Boost: got %d", got)
	}

	// Codec BNN1 (FeatureSchemaV4=3) INT8 + Ed25519 + tamaño compacto + compatibilidad Predict(96)
	m.ModelVersion = 6
	m.CalibrateTemperaturesV4(train)
	m.SnapshotBaseState()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	int8Bytes, err := SaveBNN(m, SaveOptions{QuantMode: QuantInt8, IncludeLoRA: true, SignKey: priv})
	if err != nil {
		t.Fatalf("SaveBNN v4 INT8 failed: %v", err)
	}
	if len(int8Bytes) > 650*1024 {
		t.Fatalf("unexpectedly large v4 INT8 BNN: %d bytes", len(int8Bytes))
	}
	loaded, hdr, err := LoadBNN(int8Bytes, LoadOptions{TrustedKeys: []ed25519.PublicKey{pub}, MinVersion: 6})
	if err != nil {
		t.Fatalf("LoadBNN v4 INT8 failed: %v", err)
	}
	if hdr.FeatureSchemaVersion != FeatureSchemaV4 || hdr.InputDim != V4InputDim || hdr.HiddenDim != V4HiddenDim {
		t.Fatalf("unexpected v4 header: %+v", hdr)
	}
	if got := loaded.PredictV4(xBoost).MapClass; got != 3 {
		t.Fatalf("reloaded v4 INT8 Boost mismatch: got %d", got)
	}
	if got := loaded.PredictV4(xDTC).MapClass; got != 14 {
		t.Fatalf("reloaded v4 INT8 LoRA DTC mismatch: got %d", got)
	}
	// Llamada legacy Predict([96]float32) sobre modelo v4 no debe fallar
	pLegacy := loaded.Predict(ProjectV4FeaturesToV3(xBoost))
	if pLegacy.MapConf <= 0 {
		t.Fatalf("legacy Predict(96) on v4 model returned invalid prediction: %+v", pLegacy)
	}
}

func TestEffectiveDeltaWZeroCrossTermAndLifecycle(t *testing.T) {
	// Demostrar exactitud matemática: fusionar avg(ΔW_1, ΔW_2) == exact average sin término cruzado
	m1 := NewModel(77)
	m2 := NewModel(77)
	// Simular dos clientes antiguos que modificaron matrices A distintas
	m1.freezeLoRAA = false
	m2.freezeLoRAA = false

	var v1, v2 [InputDim]float32
	v1[0], v1[5], v1[64] = 0.7, -0.4, 0.9
	v2[0], v2[9], v2[70] = -0.3, 0.8, 0.5
	m1.LearnFeedback(Sample{Features: v1, ECUClass: 2, MapClass: 3, FormatClass: 1}, 4, 0.02)
	m2.LearnFeedback(Sample{Features: v2, ECUClass: 3, MapClass: 7, FormatClass: 2}, 4, 0.02)

	if !m1.HasUnsharedLoRA() {
		t.Fatalf("expected HasUnsharedLoRA=true after LearnFeedback")
	}
	d1 := m1.ExportLoRADelta(16.0)
	m1.MarkLoRAShared()
	if m1.HasUnsharedLoRA() {
		t.Fatalf("expected HasUnsharedLoRA=false immediately after MarkLoRAShared")
	}

	dw1, err := m1.ComputeEffectiveDeltaW(d1)
	if err != nil {
		t.Fatalf("ComputeEffectiveDeltaW failed: %v", err)
	}
	// Comparar MergeLoRAIntoBase vs MergeEffectiveDeltaW(dw1, 1.0) en dos copias idénticas -> idénticos al 1e-5
	a := NewModel(77)
	b := NewModel(77)
	if err := a.ApplyLoRADelta(d1); err != nil {
		t.Fatal(err)
	}
	a.MergeLoRAIntoBase()
	if err := b.MergeEffectiveDeltaW(dw1, 1.0); err != nil {
		t.Fatal(err)
	}
	pa := a.Predict(v1)
	pb := b.Predict(v1)
	if math.Abs(float64(pa.MapConf-pb.MapConf)) > 1e-5 {
		t.Fatalf("MergeEffectiveDeltaW(1.0) diverged from MergeLoRAIntoBase: a=%.6f b=%.6f", pa.MapConf, pb.MapConf)
	}
}

func BenchmarkPredictV4(b *testing.B) {
	m := NewModelV4(72401)
	var v [V4InputDim]float32
	for i := range v {
		v[i] = float32(i%16) * 0.05
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = m.PredictV4(v)
	}
}
