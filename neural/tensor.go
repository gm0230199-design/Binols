// Pure-Go float32 neural primitives (zero external dependencies, CGO_ENABLED=0):
// Linear, LoRA low-rank adapters, RMSNorm, GELU, temperature-scaled Softmax,
// Cross-Entropy, gradient clipping, AdamW with L2 anchor, and FeatureScaler.
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package neural

import (
	"math"
	"math/rand"
)

const (
	// InputDim es el tamaño fijo del vector de características anónimas v3 (esquema v2: 64 base + 32 rasgos espaciales 2D).
	InputDim = 96
	// LegacyV1InputDim dimensión del esquema legado v1 (64 floats) soportada en carga/migración BNN1.
	LegacyV1InputDim = 64
	// HiddenDim es el ancho del encoder residual profundo de 2 bloques.
	HiddenDim = 128
	// LegacyV1HiddenDim ancho oculto de modelos legados v1/v2.
	LegacyV1HiddenDim = 64
	// DefaultLoRARank es el rango de los adaptadores incrementales locales.
	DefaultLoRARank = 6
	// DefaultLoRAAlpha escala la contribución de LoRA (scale = alpha / rank = 1.0).
	DefaultLoRAAlpha = 6.0

	rmsNormEps = float32(1e-5)
)

// Matrix representa una matriz 2D densa en orden row-major [Rows x Cols].
type Matrix struct {
	Rows int
	Cols int
	Data []float32
}

// NewMatrix crea una matriz inicializada a cero.
func NewMatrix(rows, cols int) Matrix {
	return Matrix{
		Rows: rows,
		Cols: cols,
		Data: make([]float32, rows*cols),
	}
}

// Clone devuelve una copia profunda de la matriz.
func (m Matrix) Clone() Matrix {
	cp := make([]float32, len(m.Data))
	copy(cp, m.Data)
	return Matrix{Rows: m.Rows, Cols: m.Cols, Data: cp}
}

// Zero pone a cero todos los elementos.
func (m *Matrix) Zero() {
	for i := range m.Data {
		m.Data[i] = 0
	}
}

// InitKaiming inicializa pesos con escala He/Kaiming (estable con GELU/ReLU).
func (m *Matrix) InitKaiming(rng *rand.Rand) {
	if m.Cols <= 0 {
		return
	}
	scale := float32(math.Sqrt(2.0 / float64(m.Cols)))
	for i := range m.Data {
		m.Data[i] = float32(rng.NormFloat64()) * scale
	}
}

// InitXavier inicializa pesos con escala Glorot/Xavier (cabezas de clasificación).
func (m *Matrix) InitXavier(rng *rand.Rand) {
	denom := m.Rows + m.Cols
	if denom <= 0 {
		return
	}
	scale := float32(math.Sqrt(2.0 / float64(denom)))
	for i := range m.Data {
		m.Data[i] = float32(rng.NormFloat64()) * scale
	}
}

// Linear implementa y = W*x + b con estado de optimizador AdamW.
type Linear struct {
	W Matrix
	B []float32

	// Momentos de AdamW para entrenamiento base.
	mW, vW []float32
	mB, vB []float32
}

// NewLinear crea una capa lineal [out x in].
func NewLinear(in, out int, rng *rand.Rand, xavier bool) *Linear {
	w := NewMatrix(out, in)
	if xavier {
		w.InitXavier(rng)
	} else {
		w.InitKaiming(rng)
	}
	return &Linear{
		W:  w,
		B:  make([]float32, out),
		mW: make([]float32, out*in),
		vW: make([]float32, out*in),
		mB: make([]float32, out),
		vB: make([]float32, out),
	}
}

// Forward calcula out = W*x + b (desenrollado 4x para mejor pipelining FPU en Go puro).
func (l *Linear) Forward(x []float32, out []float32) {
	rows, cols := l.W.Rows, l.W.Cols
	w := l.W.Data
	if cols <= 0 {
		for r := 0; r < rows; r++ {
			out[r] = l.B[r]
		}
		return
	}
	_ = x[cols-1]
	cols4 := cols &^ 3
	for r := 0; r < rows; r++ {
		row := w[r*cols : r*cols+cols]
		s0 := l.B[r]
		var s1, s2, s3 float32
		c := 0
		for ; c < cols4; c += 4 {
			s0 += row[c] * x[c]
			s1 += row[c+1] * x[c+1]
			s2 += row[c+2] * x[c+2]
			s3 += row[c+3] * x[c+3]
		}
		sum := (s0 + s1) + (s2 + s3)
		for ; c < cols; c++ {
			sum += row[c] * x[c]
		}
		out[r] = sum
	}
}

// Backward acumula dW y dB, y escribe dx = W^T * dy (sobrescribe dx si addToDX es false).
func (l *Linear) Backward(x, dy, dx, dW, dB []float32, addToDX bool) {
	rows, cols := l.W.Rows, l.W.Cols
	w := l.W.Data
	if dx != nil && !addToDX {
		for c := 0; c < cols; c++ {
			dx[c] = 0
		}
	}
	c4 := cols &^ 3
	for r := 0; r < rows; r++ {
		g := dy[r]
		if g == 0 {
			continue
		}
		if dB != nil {
			dB[r] += g
		}
		rowOff := r * cols
		if dW != nil {
			dwRow := dW[rowOff : rowOff+cols]
			var c int
			for c = 0; c < c4; c += 4 {
				dwRow[c] += g * x[c]
				dwRow[c+1] += g * x[c+1]
				dwRow[c+2] += g * x[c+2]
				dwRow[c+3] += g * x[c+3]
			}
			for ; c < cols; c++ {
				dwRow[c] += g * x[c]
			}
		}
		if dx != nil {
			wRow := w[rowOff : rowOff+cols]
			var c int
			for c = 0; c < c4; c += 4 {
				dx[c] += wRow[c] * g
				dx[c+1] += wRow[c+1] * g
				dx[c+2] += wRow[c+2] * g
				dx[c+3] += wRow[c+3] * g
			}
			for ; c < cols; c++ {
				dx[c] += wRow[c] * g
			}
		}
	}
}

// LoRAAdapter implementa un adaptador de rango bajo y += (alpha/rank) * B * (A * x).
// A se inicializa con Kaiming y B en cero, garantizando impacto nulo al inicio.
type LoRAAdapter struct {
	In    int
	Out   int
	Rank  int
	Alpha float32

	A Matrix // [Rank x In]
	B Matrix // [Out x Rank]

	// Momentos AdamW para aprendizaje local incremental.
	mA, vA []float32
	mB, vB []float32
}

// NewLoRAAdapter crea un adaptador LoRA listo para aprendizaje incremental.
func NewLoRAAdapter(in, out, rank int, alpha float32, rng *rand.Rand) *LoRAAdapter {
	a := NewMatrix(rank, in)
	a.InitKaiming(rng)
	b := NewMatrix(out, rank) // B arranca en 0 exacto
	return &LoRAAdapter{
		In:    in,
		Out:   out,
		Rank:  rank,
		Alpha: alpha,
		A:     a,
		B:     b,
		mA:    make([]float32, rank*in),
		vA:    make([]float32, rank*in),
		mB:    make([]float32, out*rank),
		vB:    make([]float32, out*rank),
	}
}

// Scale devuelve alpha/rank.
func (la *LoRAAdapter) Scale() float32 {
	if la.Rank <= 0 {
		return 0
	}
	return la.Alpha / float32(la.Rank)
}

// Reset pone B a cero y reinicia momentos AdamW, anulando la adaptación local.
func (la *LoRAAdapter) Reset() {
	la.B.Zero()
	for i := range la.mA {
		la.mA[i] = 0
		la.vA[i] = 0
	}
	for i := range la.mB {
		la.mB[i] = 0
		la.vB[i] = 0
	}
}

// ForwardAdd suma (alpha/rank)*B*(A*x) sobre out y guarda h = A*x para el backward.
func (la *LoRAAdapter) ForwardAdd(x, h, out []float32) {
	if la == nil || la.Rank <= 0 {
		return
	}
	scale := la.Scale()
	// h = A * x
	for r := 0; r < la.Rank; r++ {
		var sum float32
		off := r * la.In
		for c := 0; c < la.In; c++ {
			sum += la.A.Data[off+c] * x[c]
		}
		h[r] = sum
	}
	// out += scale * B * h
	for o := 0; o < la.Out; o++ {
		var sum float32
		off := o * la.Rank
		for r := 0; r < la.Rank; r++ {
			sum += la.B.Data[off+r] * h[r]
		}
		out[o] += scale * sum
	}
}

// Backward acumula dA y dB y suma la contribución del adaptador a dx.
func (la *LoRAAdapter) Backward(x, h, dy, dA, dB, dx []float32) {
	if la == nil || la.Rank <= 0 {
		return
	}
	scale := la.Scale()
	dh := make([]float32, la.Rank)
	// dB += scale * dy * h^T ; dh = scale * B^T * dy
	for o := 0; o < la.Out; o++ {
		g := dy[o] * scale
		off := o * la.Rank
		for r := 0; r < la.Rank; r++ {
			if dB != nil {
				dB[off+r] += g * h[r]
			}
			dh[r] += la.B.Data[off+r] * g
		}
	}
	// dA += dh * x^T ; dx += A^T * dh
	for r := 0; r < la.Rank; r++ {
		g := dh[r]
		off := r * la.In
		for c := 0; c < la.In; c++ {
			if dA != nil {
				dA[off+c] += g * x[c]
			}
			if dx != nil {
				dx[c] += la.A.Data[off+c] * g
			}
		}
	}
}

// RMSNorm normaliza por raíz cuadrática media (más rápida y estable que LayerNorm).
type RMSNorm struct {
	Dim   int
	Gamma []float32
	mG    []float32
	vG    []float32
}

// NewRMSNorm crea una capa RMSNorm con gamma inicializado a 1.
func NewRMSNorm(dim int) *RMSNorm {
	g := make([]float32, dim)
	for i := range g {
		g[i] = 1.0
	}
	return &RMSNorm{
		Dim:   dim,
		Gamma: g,
		mG:    make([]float32, dim),
		vG:    make([]float32, dim),
	}
}

// Forward calcula out = (x / rms) * gamma y devuelve invRMS para backward exacto.
func (rn *RMSNorm) Forward(x, out []float32) float32 {
	var sq float32
	for i := 0; i < rn.Dim; i++ {
		sq += x[i] * x[i]
	}
	invRMS := float32(1.0 / math.Sqrt(float64(sq)/float64(rn.Dim)+float64(rmsNormEps)))
	for i := 0; i < rn.Dim; i++ {
		out[i] = x[i] * invRMS * rn.Gamma[i]
	}
	return invRMS
}

// Backward calcula dx analítico exacto y acumula dGamma.
func (rn *RMSNorm) Backward(x, dy, dx, dGamma []float32, invRMS float32) {
	// y_i = gamma_i * x_i * invRMS
	// dL/dx_i = invRMS * (dy_i * gamma_i - x_i * (invRMS^2 / D) * sum_j(dy_j * gamma_j * x_j))
	var dot float32
	for i := 0; i < rn.Dim; i++ {
		u := dy[i] * rn.Gamma[i]
		dot += u * x[i]
		if dGamma != nil {
			dGamma[i] += dy[i] * x[i] * invRMS
		}
	}
	coeff := dot * invRMS * invRMS / float32(rn.Dim)
	for i := 0; i < rn.Dim; i++ {
		dx[i] = invRMS * (dy[i]*rn.Gamma[i] - x[i]*coeff)
	}
}

// geluForward aplica la aproximación tanh estándar de GELU (Hendrycks & Gimpel).
func geluForward(x float32) float32 {
	const c = 0.7978845608028654 // sqrt(2/pi)
	xf := float64(x)
	t := math.Tanh(c * (xf + 0.044715*xf*xf*xf))
	return float32(0.5 * xf * (1.0 + t))
}

// geluGrad devuelve dGELU/dx.
func geluGrad(x float32) float32 {
	const c = 0.7978845608028654
	xf := float64(x)
	x2 := xf * xf
	inner := c * (xf + 0.044715*x2*xf)
	t := math.Tanh(inner)
	sech2 := 1.0 - t*t
	dInner := c * (1.0 + 3.0*0.044715*x2)
	return float32(0.5*(1.0+t) + 0.5*xf*sech2*dInner)
}

func sigmoid32(x float32) float32 {
	if x >= 0 {
		e := float32(math.Exp(float64(-x)))
		return 1.0 / (1.0 + e)
	}
	e := float32(math.Exp(float64(x)))
	return e / (1.0 + e)
}

// SoftmaxTemp aplica softmax estable con calibración por temperatura (> 0).
func SoftmaxTemp(logits []float32, temp float32) []float32 {
	if temp <= 0.05 {
		temp = 1.0
	}
	n := len(logits)
	probs := make([]float32, n)
	if n == 0 {
		return probs
	}
	maxV := logits[0] / temp
	for i := 1; i < n; i++ {
		v := logits[i] / temp
		if v > maxV {
			maxV = v
		}
	}
	var sum float64
	for i := 0; i < n; i++ {
		e := math.Exp(float64(logits[i]/temp - maxV))
		probs[i] = float32(e)
		sum += e
	}
	if sum <= 0 {
		u := float32(1.0 / float64(n))
		for i := range probs {
			probs[i] = u
		}
		return probs
	}
	inv := float32(1.0 / sum)
	for i := range probs {
		probs[i] *= inv
	}
	return probs
}

// CrossEntropyLossAndGrad calcula pérdida y gradiente respecto a los logits crudos.
func CrossEntropyLossAndGrad(logits []float32, target int, temp float32, weight float32) (float32, []float32) {
	if temp <= 0.05 {
		temp = 1.0
	}
	probs := SoftmaxTemp(logits, temp)
	grad := make([]float32, len(logits))
	if target < 0 || target >= len(logits) || weight <= 0 {
		return 0, grad
	}
	p := probs[target]
	if p < 1e-7 {
		p = 1e-7
	}
	loss := -float32(math.Log(float64(p))) * weight
	invT := weight / temp
	for i := range probs {
		g := probs[i]
		if i == target {
			g -= 1.0
		}
		grad[i] = g * invT
	}
	return loss, grad
}

// PredictiveEntropyNormalized devuelve la entropía normalizada en [0, 1].
// 0 = certeza absoluta; 1 = máxima incertidumbre (distribución uniforme).
func PredictiveEntropyNormalized(probs []float32) float32 {
	n := len(probs)
	if n <= 1 {
		return 0
	}
	var h float64
	for _, p := range probs {
		if p > 1e-9 {
			pf := float64(p)
			h -= pf * math.Log(pf)
		}
	}
	norm := h / math.Log(float64(n))
	if norm < 0 {
		return 0
	}
	if norm > 1 {
		return 1
	}
	return float32(norm)
}

// ClipSlices recorta la norma L2 conjunta de varios buffers de gradientes.
func ClipSlices(maxNorm float32, slices ...[]float32) float32 {
	if maxNorm <= 0 {
		return 0
	}
	var sq float64
	for _, s := range slices {
		for _, v := range s {
			if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
				continue
			}
			sq += float64(v) * float64(v)
		}
	}
	norm := float32(math.Sqrt(sq))
	if norm <= maxNorm || norm == 0 {
		return norm
	}
	scale := maxNorm / norm
	for _, s := range slices {
		for i, v := range s {
			if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
				s[i] = 0
			} else {
				s[i] = v * scale
			}
		}
	}
	return norm
}

// AdamWStep aplica una actualización AdamW desacoplada (regularización L2 hacia 0).
func AdamWStep(param, grad, m, v []float32, lr, weightDecay float32, step int) {
	const (
		beta1 = float32(0.9)
		beta2 = float32(0.999)
		eps   = float32(1e-8)
	)
	if step < 1 {
		step = 1
	}
	bc1 := float32(1.0 - math.Pow(float64(beta1), float64(step)))
	bc2 := float32(1.0 - math.Pow(float64(beta2), float64(step)))
	for i := range param {
		g := grad[i]
		if math.IsNaN(float64(g)) || math.IsInf(float64(g), 0) {
			g = 0
		}
		m[i] = beta1*m[i] + (1-beta1)*g
		v[i] = beta2*v[i] + (1-beta2)*g*g
		mHat := m[i] / bc1
		vHat := v[i] / bc2
		upd := mHat / (float32(math.Sqrt(float64(vHat))) + eps)
		param[i] = param[i]*(1-lr*weightDecay) - lr*upd
	}
}

// FeatureScaler almacena estadísticas por característica dentro del archivo .bnn
// para garantizar consistencia entre cliente y servidor.
type FeatureScaler struct {
	Mean [InputDim]float32
	Std  [InputDim]float32
}

// DefaultFeatureScaler inicializa un escalador identidad (media=0, std=1).
func DefaultFeatureScaler() FeatureScaler {
	var fs FeatureScaler
	for i := 0; i < InputDim; i++ {
		fs.Std[i] = 1.0
	}
	return fs
}

// Fit calcula media y desviación estándar robusta desde un conjunto de muestras.
func (fs *FeatureScaler) Fit(xs [][InputDim]float32) {
	n := len(xs)
	if n == 0 {
		*fs = DefaultFeatureScaler()
		return
	}
	var mean [InputDim]float64
	for _, x := range xs {
		for i := 0; i < InputDim; i++ {
			v := float64(x[i])
			if math.IsNaN(v) || math.IsInf(v, 0) {
				v = 0
			}
			mean[i] += v
		}
	}
	for i := 0; i < InputDim; i++ {
		mean[i] /= float64(n)
		fs.Mean[i] = float32(mean[i])
	}
	var variance [InputDim]float64
	for _, x := range xs {
		for i := 0; i < InputDim; i++ {
			v := float64(x[i])
			if math.IsNaN(v) || math.IsInf(v, 0) {
				v = mean[i]
			}
			d := v - mean[i]
			variance[i] += d * d
		}
	}
	for i := 0; i < InputDim; i++ {
		sd := math.Sqrt(variance[i] / float64(n))
		if sd < 1e-4 {
			sd = 1.0
		} else if sd < 0.08 {
			// Piso robusto para evitar z-scores explosivos en lecturas parciales (ej. dumps 8KB-64KB)
			sd = 0.08
		}
		fs.Std[i] = float32(sd)
	}
}

// Transform normaliza un vector de entrada con saneamiento y clamping seguro [-5, 5].
func (fs *FeatureScaler) Transform(raw [InputDim]float32) [InputDim]float32 {
	var out [InputDim]float32
	for i := 0; i < InputDim; i++ {
		v := raw[i]
		if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
			v = fs.Mean[i]
		}
		sd := fs.Std[i]
		if sd < 1e-4 {
			sd = 1.0
		}
		z := (v - fs.Mean[i]) / sd
		if z > 5 {
			z = 5
		} else if z < -5 {
			z = -5
		}
		out[i] = z
	}
	return out
}

func cosineSimilarity(a, b []float32) float32 {
	if len(a) != len(b) || len(a) == 0 {
		return 0
	}
	var dot, na, nb float64
	for i := range a {
		af, bf := float64(a[i]), float64(b[i])
		dot += af * bf
		na += af * af
		nb += bf * bf
	}
	if na < 1e-12 || nb < 1e-12 {
		return 0
	}
	return float32(dot / (math.Sqrt(na) * math.Sqrt(nb)))
}
