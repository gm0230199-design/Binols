// Pure-Go high-capacity neural primitives for Motor v4-Pro (CGO_ENABLED=0, 0 deps):
//   - Conv2D 3x3 (padding=1) with exact analytical backward & row-major W for INT8 codec reuse
//   - Global Avg + Max 2D Pooling with exact max-index routing in backward
//   - SiLU activation & SwiGLU gated residual block (Pre-RMSNorm)
//   - Label-smoothed Cross-Entropy & Inverted Dropout
//   - FeatureScalerV4 for the 80 clean tabular/axis/ROM features (leaving 8x8 surface in [0..1])
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package neural

import (
	"math"
	"math/rand"
)

const (
	// V4TabularDim número de características tabulares limpias (dominio crudo y físico separados).
	V4TabularDim = 80
	// V4SurfaceGrid resolución espacial 2D de entrada a la mini-CNN (8x8 = 64 celdas).
	V4SurfaceGrid = 8
	// V4SurfaceDim número de celdas espaciales 2D (8*8 = 64).
	V4SurfaceDim = V4SurfaceGrid * V4SurfaceGrid
	// V4InputDim dimensión total del vector v4-Pro (80 tabulares + 64 espaciales 8x8 = 144 floats).
	V4InputDim = V4TabularDim + V4SurfaceDim

	// Arquitectura Motor v4-Pro (~440k parámetros, ~5.2x Motor v3)
	V4Conv1Ch     = 16
	V4Conv2Ch     = 32
	V4VisualDim   = V4Conv2Ch * 2              // 32 AvgPool + 32 MaxPool = 64
	V4StemInDim   = V4TabularDim + V4VisualDim // 80 + 64 = 144
	V4HiddenDim   = 256
	V4SwiGLUInner = 144
	V4NumBlocks   = 3
	V4MapHeadMid  = 128
	V4ECUHeadMid  = 96
	V4LoRARank    = 8
	V4LoRAAlpha   = 8.0
)

// siluForward calcula SiLU(x) = x * sigmoid(x).
func siluForward(x float32) float32 {
	return x * sigmoid32(x)
}

// siluGrad calcula dSiLU/dx = s * (1 + x*(1 - s)) con s = sigmoid(x).
func siluGrad(x float32) float32 {
	s := sigmoid32(x)
	return s * (1.0 + x*(1.0-s))
}

// Conv2D3x3 implementa una convolución 2D 3x3 con padding=1 (mismo tamaño espacial HxW).
// Almacena W como Matrix [OutCh x (InCh*9)] para reutilizar cuantización INT8 simétrica por fila.
type Conv2D3x3 struct {
	InCh  int
	OutCh int
	W     Matrix    // [OutCh x (InCh*9)]
	B     []float32 // [OutCh]

	mW, vW []float32
	mB, vB []float32
}

// NewConv2D3x3 crea una capa convolucional 3x3 inicializada con Kaiming.
func NewConv2D3x3(inCh, outCh int, rng *rand.Rand) *Conv2D3x3 {
	w := NewMatrix(outCh, inCh*9)
	w.InitKaiming(rng)
	return &Conv2D3x3{
		InCh:  inCh,
		OutCh: outCh,
		W:     w,
		B:     make([]float32, outCh),
		mW:    make([]float32, outCh*inCh*9),
		vW:    make([]float32, outCh*inCh*9),
		mB:    make([]float32, outCh),
		vB:    make([]float32, outCh),
	}
}

// Forward calcula out [OutCh * H * W] desde in [InCh * H * W] con padding cero = 1.
func (c *Conv2D3x3) Forward(in []float32, h, w int, out []float32) {
	hw := h * w
	inCols := c.InCh * 9
	wData := c.W.Data
	for oc := 0; oc < c.OutCh; oc++ {
		bias := c.B[oc]
		wRow := oc * inCols
		outBase := oc * hw
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				sum := bias
				for ic := 0; ic < c.InCh; ic++ {
					inBase := ic * hw
					kBase := wRow + ic*9
					for ky := -1; ky <= 1; ky++ {
						iy := y + ky
						if iy < 0 || iy >= h {
							continue
						}
						iyOff := inBase + iy*w
						kyOff := kBase + (ky+1)*3
						for kx := -1; kx <= 1; kx++ {
							ix := x + kx
							if ix < 0 || ix >= w {
								continue
							}
							sum += wData[kyOff+(kx+1)] * in[iyOff+ix]
						}
					}
				}
				out[outBase+y*w+x] = sum
			}
		}
	}
}

// Backward acumula dW y dB, y calcula dx (sobrescribiendo dx si no es nil).
func (c *Conv2D3x3) Backward(in, dy, dx, dW, dB []float32, h, w int) {
	hw := h * w
	inCols := c.InCh * 9
	wData := c.W.Data
	if dx != nil {
		for i := range dx {
			dx[i] = 0
		}
	}
	for oc := 0; oc < c.OutCh; oc++ {
		wRow := oc * inCols
		outBase := oc * hw
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				g := dy[outBase+y*w+x]
				if g == 0 {
					continue
				}
				if dB != nil {
					dB[oc] += g
				}
				for ic := 0; ic < c.InCh; ic++ {
					inBase := ic * hw
					kBase := wRow + ic*9
					for ky := -1; ky <= 1; ky++ {
						iy := y + ky
						if iy < 0 || iy >= h {
							continue
						}
						iyOff := inBase + iy*w
						kyOff := kBase + (ky+1)*3
						for kx := -1; kx <= 1; kx++ {
							ix := x + kx
							if ix < 0 || ix >= w {
								continue
							}
							wIdx := kyOff + (kx + 1)
							inIdx := iyOff + ix
							if dW != nil {
								dW[wIdx] += g * in[inIdx]
							}
							if dx != nil {
								dx[inIdx] += wData[wIdx] * g
							}
						}
					}
				}
			}
		}
	}
}

// GlobalAvgMaxPool2D extrae [Avg(ch) || Max(ch)] de un tensor [ch * h * w] y guarda los índices del máximo.
func GlobalAvgMaxPool2D(in []float32, ch, h, w int, out []float32, maxIdx []int) {
	hw := h * w
	invHW := float32(1.0 / float64(hw))
	for c := 0; c < ch; c++ {
		base := c * hw
		var sum float32
		bestV := in[base]
		bestI := 0
		for i := 0; i < hw; i++ {
			v := in[base+i]
			sum += v
			if v > bestV {
				bestV = v
				bestI = i
			}
		}
		out[c] = sum * invHW
		out[ch+c] = bestV
		if maxIdx != nil {
			maxIdx[c] = bestI
		}
	}
}

// GlobalAvgMaxPool2DBackward propaga el gradiente exacto desde [Avg(ch) || Max(ch)] hacia [ch * h * w].
func GlobalAvgMaxPool2DBackward(dy []float32, ch, h, w int, maxIdx []int, dx []float32) {
	hw := h * w
	invHW := float32(1.0 / float64(hw))
	for c := 0; c < ch; c++ {
		base := c * hw
		gAvg := dy[c] * invHW
		for i := 0; i < hw; i++ {
			dx[base+i] = gAvg
		}
		dx[base+maxIdx[c]] += dy[ch+c]
	}
}

// SwiGLUBlock implementa un bloque residual Pre-RMSNorm SwiGLU moderno:
//   n = RMSNorm(x)
//   y = x + WOut(SiLU(WGate(n)) ⊙ WVal(n))
type SwiGLUBlock struct {
	Norm  *RMSNorm
	WGate *Linear
	WVal  *Linear
	WOut  *Linear
}

// NewSwiGLUBlock crea un bloque residual SwiGLU con inicialización estable para profundidad residual.
func NewSwiGLUBlock(dim, inner int, rng *rand.Rand) *SwiGLUBlock {
	b := &SwiGLUBlock{
		Norm:  NewRMSNorm(dim),
		WGate: NewLinear(dim, inner, rng, false),
		WVal:  NewLinear(dim, inner, rng, false),
		WOut:  NewLinear(inner, dim, rng, false),
	}
	// Escala residual 1/sqrt(2*L) en WOut para arranque muy estable en bloques profundos
	resScale := float32(1.0 / math.Sqrt(float64(2*V4NumBlocks)))
	for i := range b.WOut.W.Data {
		b.WOut.W.Data[i] *= resScale
	}
	return b
}

// CrossEntropySmoothLossAndGrad calcula entropía cruzada con Label Smoothing opcional [0..0.25].
func CrossEntropySmoothLossAndGrad(logits []float32, target int, temp, weight, labelSmooth float32) (float32, []float32) {
	if labelSmooth <= 0 {
		return CrossEntropyLossAndGrad(logits, target, temp, weight)
	}
	if temp <= 0.05 {
		temp = 1.0
	}
	n := len(logits)
	probs := SoftmaxTemp(logits, temp)
	grad := make([]float32, n)
	if target < 0 || target >= n || weight <= 0 {
		return 0, grad
	}
	if labelSmooth > 0.25 {
		labelSmooth = 0.25
	}
	eps := labelSmooth
	smoothOff := eps / float32(n)
	smoothOn := 1.0 - eps + smoothOff

	var loss float64
	invT := weight / temp
	for i := 0; i < n; i++ {
		q := smoothOff
		if i == target {
			q = smoothOn
		}
		p := float64(probs[i])
		if p < 1e-7 {
			p = 1e-7
		}
		loss -= float64(q) * math.Log(p)
		grad[i] = (probs[i] - q) * invT
	}
	return float32(loss) * weight, grad
}

// FeatureScalerV4 almacena media y desviación estándar robusta únicamente para los 80 features tabulares v4
// (las 64 celdas espaciales 8x8 permanecen en [0..1] para la mini-CNN 2D).
type FeatureScalerV4 struct {
	Mean [V4TabularDim]float32
	Std  [V4TabularDim]float32
}

// DefaultFeatureScalerV4 crea un escalador identidad (media=0, std=1).
func DefaultFeatureScalerV4() FeatureScalerV4 {
	var fs FeatureScalerV4
	for i := 0; i < V4TabularDim; i++ {
		fs.Std[i] = 1.0
	}
	return fs
}

// Fit calcula media y desviación estándar robusta sobre muestras v4 [V4InputDim].
func (fs *FeatureScalerV4) Fit(xs [][V4InputDim]float32) {
	n := len(xs)
	if n == 0 {
		*fs = DefaultFeatureScalerV4()
		return
	}
	var mean [V4TabularDim]float64
	for _, x := range xs {
		for i := 0; i < V4TabularDim; i++ {
			v := float64(x[i])
			if math.IsNaN(v) || math.IsInf(v, 0) {
				v = 0
			}
			mean[i] += v
		}
	}
	for i := 0; i < V4TabularDim; i++ {
		mean[i] /= float64(n)
		fs.Mean[i] = float32(mean[i])
	}
	var variance [V4TabularDim]float64
	for _, x := range xs {
		for i := 0; i < V4TabularDim; i++ {
			v := float64(x[i])
			if math.IsNaN(v) || math.IsInf(v, 0) {
				v = mean[i]
			}
			d := v - mean[i]
			variance[i] += d * d
		}
	}
	for i := 0; i < V4TabularDim; i++ {
		sd := math.Sqrt(variance[i] / float64(n))
		if sd < 1e-4 {
			sd = 1.0
		} else if sd < 0.08 {
			sd = 0.08
		}
		fs.Std[i] = float32(sd)
	}
}

// Transform normaliza los 80 rasgos tabulares en [-5, 5] y sanea la rejilla 8x8 en [0, 1].
func (fs *FeatureScalerV4) Transform(raw [V4InputDim]float32) (tab [V4TabularDim]float32, grid [V4SurfaceDim]float32) {
	for i := 0; i < V4TabularDim; i++ {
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
		tab[i] = z
	}
	for i := 0; i < V4SurfaceDim; i++ {
		v := raw[V4TabularDim+i]
		if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
			v = 0
		}
		if v < 0 {
			v = 0
		} else if v > 1 {
			v = 1
		}
		grid[i] = v
	}
	return tab, grid
}

// ProjectV3FeaturesToV4 adapta de forma retrocompatible un vector v3 (96 floats) a v4 (144 floats),
// upsampleando la miniatura 4x4 a 8x8 para permitir inferencia fluida sin romper callers legacy.
func ProjectV3FeaturesToV4(v3 [InputDim]float32) [V4InputDim]float32 {
	var v4 [V4InputDim]float32
	// [0..47] geometría, formato, ejes y perfil ECU idénticos
	copy(v4[:48], v3[:48])
	// [48..49] en v3 mezclaba crudo/físico: propagar a ambos con bandera de unidad física en [56]
	hasPhys := v3[18]
	v4[48] = v3[48]
	v4[49] = v3[49]
	v4[50] = v3[48]
	v4[51] = v3[49]
	if hasPhys > 0.5 {
		v4[56] = 1.0
		v4[57] = v3[48]
		v4[58] = v3[49]
	}
	v4[60] = v3[50] // A9Verified
	v4[61] = v3[51] // EsPotencial
	// [64..71] unidades físicas one-hot
	v4[64] = v3[52] // pressure
	v4[65] = v3[53] // Nm
	v4[66] = v3[54] // mg/mm3
	v4[67] = v3[55] // deg
	v4[68] = v3[56] // lambda/afr
	v4[69] = v3[57] // %
	v4[70] = v3[58] // rpm/kmh
	if v3[59] > 0.5 || v3[60] > 0.5 {
		v4[71] = 1.0 // temp/us
	}
	// [61..63] one-hot de ejes -> [62..63] + [54..55]
	v4[62] = v3[61]
	v4[63] = v3[62]
	v4[54] = v3[28]
	v4[55] = v3[29]
	// [72..79] 8 descriptores espaciales escalares desde v3[80..95]
	v4[72] = v3[80] // meanDX
	v4[73] = v3[81] // meanDY
	v4[74] = v3[82] // anisotropy
	v4[75] = v3[83] // monoX
	v4[76] = v3[84] // monoY
	v4[77] = v3[87] // curvatura 2D
	v4[78] = v3[91] // skewness
	v4[79] = v3[94] // diversidad discreta

	// [80..143] Upsample bilineal 4x4 (v3[64..79]) -> 8x8
	for r := 0; r < V4SurfaceGrid; r++ {
		sy := float64(r) * 3.0 / 7.0
		y0 := int(math.Floor(sy))
		y1 := y0 + 1
		if y1 > 3 {
			y1 = 3
		}
		wy := float32(sy - float64(y0))
		for c := 0; c < V4SurfaceGrid; c++ {
			sx := float64(c) * 3.0 / 7.0
			x0 := int(math.Floor(sx))
			x1 := x0 + 1
			if x1 > 3 {
				x1 = 3
			}
			wx := float32(sx - float64(x0))
			v00 := v3[64+y0*4+x0]
			v01 := v3[64+y0*4+x1]
			v10 := v3[64+y1*4+x0]
			v11 := v3[64+y1*4+x1]
			top := v00*(1-wx) + v01*wx
			bot := v10*(1-wx) + v11*wx
			v4[V4TabularDim+r*V4SurfaceGrid+c] = top*(1-wy) + bot*wy
		}
	}
	return v4
}

// ProjectV4FeaturesToV3 proyecta un vector v4 (144 floats) a v3 (96 floats) haciendo downsampling 8x8 -> 4x4.
func ProjectV4FeaturesToV3(v4 [V4InputDim]float32) [InputDim]float32 {
	var v3 [InputDim]float32
	copy(v3[:48], v4[:48])
	if v4[56] > 0.5 {
		v3[48] = v4[57]
		v3[49] = v4[58]
	} else {
		v3[48] = v4[48]
		v3[49] = v4[49]
	}
	v3[50] = v4[60]
	v3[51] = v4[61]
	v3[52] = v4[64]
	v3[53] = v4[65]
	v3[54] = v4[66]
	v3[55] = v4[67]
	v3[56] = v4[68]
	v3[57] = v4[69]
	v3[58] = v4[70]
	v3[59] = v4[71]
	v3[61] = v4[62]
	v3[62] = v4[63]

	// Downsample 8x8 -> 4x4 (promedio de bloques 2x2)
	for gr := 0; gr < 4; gr++ {
		for gc := 0; gc < 4; gc++ {
			var sum float32
			for dr := 0; dr < 2; dr++ {
				for dc := 0; dc < 2; dc++ {
					sum += v4[V4TabularDim+(gr*2+dr)*V4SurfaceGrid+(gc*2+dc)]
				}
			}
			v3[64+gr*4+gc] = sum * 0.25
		}
	}
	v3[80] = v4[72]
	v3[81] = v4[73]
	v3[82] = v4[74]
	v3[83] = v4[75]
	v3[84] = v4[76]
	v3[87] = v4[77]
	v3[91] = v4[78]
	v3[94] = v4[79]
	return v3
}
