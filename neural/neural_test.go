package neural

import (
	"crypto/ed25519"
	"crypto/rand"
	"math"
	mrand "math/rand"
	"testing"
)

func TestRMSNormAnalyticalGradient(t *testing.T) {
	rn := NewRMSNorm(8)
	for i := range rn.Gamma {
		rn.Gamma[i] = 0.7 + float32(i)*0.15
	}
	x := []float32{0.5, -1.2, 0.3, 2.1, -0.7, 1.4, -0.2, 0.9}
	dy := []float32{0.2, -0.5, 0.8, 0.1, -0.3, 0.6, -0.4, 0.7}

	out := make([]float32, 8)
	invRMS := rn.Forward(x, out)
	dx := make([]float32, 8)
	dG := make([]float32, 8)
	rn.Backward(x, dy, dx, dG, invRMS)

	const eps = float32(1e-3)
	for i := range x {
		xp := append([]float32(nil), x...)
		xm := append([]float32(nil), x...)
		xp[i] += eps
		xm[i] -= eps
		op, om := make([]float32, 8), make([]float32, 8)
		rn.Forward(xp, op)
		rn.Forward(xm, om)
		var lp, lm float32
		for j := range dy {
			lp += op[j] * dy[j]
			lm += om[j] * dy[j]
		}
		num := (lp - lm) / (2 * eps)
		if math.Abs(float64(num-dx[i])) > 2e-3 {
			t.Fatalf("RMSNorm dx[%d] mismatch: analytical=%f numerical=%f", i, dx[i], num)
		}
	}
}

func TestTrainBaseConvergenceAndLoRAWithoutForgetting(t *testing.T) {
	m := NewModel(42)

	makeVec := func(seed float32) [InputDim]float32 {
		var v [InputDim]float32
		for i := 0; i < InputDim; i++ {
			v[i] = float32(math.Sin(float64(i+1)*float64(seed))) * 0.9
		}
		return v
	}

	vA := makeVec(1.1)
	vB := makeVec(2.7)
	vC := makeVec(4.9)

	baseData := []Sample{
		{Features: vA, ECUClass: 1, MapClass: 3, FormatClass: 1, AnomalyLabel: 0, Weight: 1},
		{Features: vB, ECUClass: 2, MapClass: 7, FormatClass: 2, AnomalyLabel: 0, Weight: 1},
	}

	firstLoss := float32(0)
	lastLoss := float32(0)
	for i := 0; i < 60; i++ {
		st := m.TrainBaseBatch(baseData, 0.02, 1e-4)
		if i == 0 {
			firstLoss = st.Loss
		}
		lastLoss = st.Loss
	}
	if lastLoss >= firstLoss*0.25 {
		t.Fatalf("loss did not converge sufficiently: first=%f last=%f", firstLoss, lastLoss)
	}

	pA := m.Predict(vA)
	pB := m.Predict(vB)
	if pA.MapClass != 3 || pB.MapClass != 7 {
		t.Fatalf("base classes incorrect: A=%d B=%d", pA.MapClass, pB.MapClass)
	}

	// Guardar copia exacta de pesos base para verificar congelación durante LoRA.
	baseHeadSnap := append([]float32(nil), m.HeadMap.W.Data...)
	baseInSnap := append([]float32(nil), m.InProj.W.Data...)

	// Entrenar adaptación local LoRA con muestra nueva vC (MapClass=11, ECU=5)
	// e inyectar un recuerdo de base para simular replay real.
	m.LearnFeedback(baseData[0], 2, 0.015)
	m.LearnFeedback(baseData[1], 2, 0.015)
	sampleC := Sample{Features: vC, ECUClass: 5, MapClass: 11, FormatClass: 3, AnomalyLabel: 0, Weight: 1}
	for i := 0; i < 12; i++ {
		m.LearnFeedback(sampleC, 3, 0.02)
	}

	// 1. Pesos base intactos al 100 %
	for i := range baseHeadSnap {
		if m.HeadMap.W.Data[i] != baseHeadSnap[i] {
			t.Fatalf("base HeadMap weight mutated at %d during LoRA learning", i)
		}
	}
	for i := range baseInSnap {
		if m.InProj.W.Data[i] != baseInSnap[i] {
			t.Fatalf("base InProj weight mutated at %d during LoRA learning", i)
		}
	}

	// 2. Clase nueva aprendida sin olvidar A ni B
	pC := m.Predict(vC)
	pAAfter := m.Predict(vA)
	pBAfter := m.Predict(vB)
	if pC.MapClass != 11 {
		t.Fatalf("LoRA did not learn new class C: got %d (conf=%.2f)", pC.MapClass, pC.MapConf)
	}
	if pAAfter.MapClass != 3 || pBAfter.MapClass != 7 {
		t.Fatalf("catastrophic forgetting detected: A=%d B=%d", pAAfter.MapClass, pBAfter.MapClass)
	}

	// 3. ResetAdapter restaura comportamiento base exactamente
	m.ResetAdapter()
	pAReset := m.Predict(vA)
	if math.Abs(float64(pAReset.MapConf-pA.MapConf)) > 1e-5 {
		t.Fatalf("ResetAdapter did not restore base prediction: got %.6f want %.6f", pAReset.MapConf, pA.MapConf)
	}
}

func TestBNN1CodecFP32Int8SignatureAndAntiRollback(t *testing.T) {
	m := NewModel(99)
	m.ModelVersion = 5

	rng := mrand.New(mrand.NewSource(99))
	var v [InputDim]float32
	for i := range v {
		v[i] = float32(rng.NormFloat64())
	}
	// Entrenar brevemente para tener pesos y prototipos reales
	m.TrainBaseBatch([]Sample{{Features: v, ECUClass: 3, MapClass: 4, FormatClass: 1, AnomalyLabel: 0}}, 0.02, 0)
	m.LearnFeedback(Sample{Features: v, ECUClass: 3, MapClass: 4, FormatClass: 1, AnomalyLabel: 0}, 3, 0.02)

	origPred := m.Predict(v)

	pub1, priv1, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	pub2, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}

	// 1. FP32 firmado con LoRA
	fp32Bytes, err := SaveBNN(m, SaveOptions{QuantMode: QuantFP32, IncludeLoRA: true, SignKey: priv1})
	if err != nil {
		t.Fatalf("SaveBNN FP32 failed: %v", err)
	}
	// Verificación con rotación de claves (pub2 respaldo + pub1 activa)
	loadedFP32, hdr, err := LoadBNN(fp32Bytes, LoadOptions{TrustedKeys: []ed25519.PublicKey{pub2, pub1}, MinVersion: 5})
	if err != nil {
		t.Fatalf("LoadBNN FP32 failed: %v", err)
	}
	if hdr.ModelVersion != 5 {
		t.Fatalf("unexpected model version: %d", hdr.ModelVersion)
	}
	pFP32 := loadedFP32.Predict(v)
	if math.Abs(float64(pFP32.MapConf-origPred.MapConf)) > 1e-5 {
		t.Fatalf("FP32 roundtrip mismatch: got %.6f want %.6f", pFP32.MapConf, origPred.MapConf)
	}

	// 2. INT8 cuantizado (debe ser significativamente menor y preservar predicción)
	int8Bytes, err := SaveBNN(m, SaveOptions{QuantMode: QuantInt8, IncludeLoRA: false, SignKey: priv1})
	if err != nil {
		t.Fatalf("SaveBNN INT8 failed: %v", err)
	}
	if len(int8Bytes) >= len(fp32Bytes)/2 {
		t.Fatalf("expected INT8 BNN to be <50%% of FP32 size: int8=%d fp32=%d", len(int8Bytes), len(fp32Bytes))
	}
	loadedInt8, _, err := LoadBNN(int8Bytes, LoadOptions{TrustedKeys: []ed25519.PublicKey{pub1}, MinVersion: 5})
	if err != nil {
		t.Fatalf("LoadBNN INT8 failed: %v", err)
	}
	pInt8 := loadedInt8.Predict(v)
	if pInt8.MapClass != origPred.MapClass {
		t.Fatalf("INT8 class mismatch: got %d want %d", pInt8.MapClass, origPred.MapClass)
	}

	// 3. Anti-rollback debe rechazar MinVersion > ModelVersion
	if _, _, err := LoadBNN(fp32Bytes, LoadOptions{TrustedKeys: []ed25519.PublicKey{pub1}, MinVersion: 6}); err == nil {
		t.Fatalf("expected anti-rollback error for MinVersion=6 on ModelVersion=5")
	}

	// 4. Clave pública equivocada debe fallar
	if _, _, err := LoadBNN(fp32Bytes, LoadOptions{TrustedKeys: []ed25519.PublicKey{pub2}}); err == nil {
		t.Fatalf("expected Ed25519 verification failure with wrong public key")
	}

	// 5. Payload manipulado debe fallar SHA-256
	tampered := append([]byte(nil), fp32Bytes...)
	tampered[len(tampered)-1] ^= 0xFF
	if _, _, err := LoadBNN(tampered, LoadOptions{TrustedKeys: []ed25519.PublicKey{pub1}}); err == nil {
		t.Fatalf("expected SHA-256 failure on tampered payload")
	}
}

func TestLoRADeltaExportImportAndMerge(t *testing.T) {
	m1 := NewModel(77)
	var v [InputDim]float32
	v[0], v[3], v[12] = 0.8, 1.2, -0.7
	m1.LearnFeedback(Sample{Features: v, ECUClass: 2, MapClass: 5, FormatClass: 1}, 5, 0.03)

	// 1. Verificar recorte estricto L2 (para seguridad federada)
	clipped := m1.ExportLoRADelta(1.5)
	if clipped.L2Norm > 1.501 {
		t.Fatalf("expected clipped delta norm <= 1.5, got %f", clipped.L2Norm)
	}

	// 2. Round-trip sin recorte (maxL2Norm alto) debe preservar predicción exacta
	delta := m1.ExportLoRADelta(64.0)
	js, err := ExportDeltaJSON(delta)
	if err != nil {
		t.Fatalf("ExportDeltaJSON failed: %v", err)
	}
	decoded, err := ImportDeltaJSON(js)
	if err != nil {
		t.Fatalf("ImportDeltaJSON failed: %v", err)
	}

	m2 := NewModel(77)
	if err := m2.ApplyLoRADelta(decoded); err != nil {
		t.Fatalf("ApplyLoRADelta failed: %v", err)
	}
	p1 := m1.Predict(v)
	p2 := m2.Predict(v)
	if math.Abs(float64(p1.MapConf-p2.MapConf)) > 1e-4 {
		t.Fatalf("applied LoRA delta mismatch: m1=%.5f m2=%.5f", p1.MapConf, p2.MapConf)
	}

	// MergeLoRAIntoBase consolida y deja exactamente la misma predicción
	m2.MergeLoRAIntoBase()
	pMerged := m2.Predict(v)
	if math.Abs(float64(pMerged.MapConf-p2.MapConf)) > 1e-4 {
		t.Fatalf("MergeLoRAIntoBase shifted prediction: before=%.5f after=%.5f", p2.MapConf, pMerged.MapConf)
	}
}

func TestV3ReplaySeedPersistencePerHeadTempAndAnomalyLoRA(t *testing.T) {
	m := NewModel(101)
	var v1, v2, vNoise [InputDim]float32
	for i := 0; i < InputDim; i++ {
		v1[i] = float32(math.Sin(float64(i)*0.3))
		v2[i] = float32(math.Cos(float64(i)*0.5))
		vNoise[i] = float32((i%5)-2) * 1.4
	}
	train := []Sample{
		{Features: v1, ECUClass: 3, MapClass: 4, FormatClass: 9, AnomalyLabel: 0},
		{Features: v2, ECUClass: 4, MapClass: 13, FormatClass: 10, AnomalyLabel: 0}, // clase >= 9 para probar no-inanición
	}
	for ep := 0; ep < 45; ep++ {
		m.TrainBaseBatch(train, 0.018, 1e-4)
	}
	m.CalibrateTemperatures(train)
	m.SnapshotBaseState()

	bnn, err := SaveBNN(m, SaveOptions{QuantMode: QuantInt8})
	if err != nil {
		t.Fatalf("SaveBNN failed: %v", err)
	}
	loaded, _, err := LoadBNN(bnn, LoadOptions{})
	if err != nil {
		t.Fatalf("LoadBNN failed: %v", err)
	}
	if loaded.ReplayCount() < 2 {
		t.Fatalf("expected replay seed embedded in BNN1, got %d", loaded.ReplayCount())
	}

	// Adaptar LoRAAnomaly para rechazar vNoise sin olvidar clases base (incluyendo clase 13)
	for i := 0; i < 10; i++ {
		loaded.LearnFeedback(Sample{Features: vNoise, ECUClass: -1, MapClass: 0, FormatClass: -1, AnomalyLabel: 1.0}, 3, 0.02)
	}
	if loaded.Predict(vNoise).AnomalyScore < 0.70 {
		t.Fatalf("expected LoRAAnomaly to learn noise rejection >= 0.70, got %.3f", loaded.Predict(vNoise).AnomalyScore)
	}
	if loaded.Predict(v2).MapClass != 13 {
		t.Fatalf("expected class 13 preserved via random replay seed, got %d", loaded.Predict(v2).MapClass)
	}
}

func BenchmarkPredict(b *testing.B) {
	m := NewModel(72201)
	var v [InputDim]float32
	for i := range v {
		v[i] = float32(i) * 0.01
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = m.Predict(v)
	}
}
