// Binary codec BNN1 (FeatureSchemaVersion=3) for Motor v4-Pro models:
//   - Row-wise symmetric INT8 or lossless FP32 for Conv2D3x3, Stem, 3xSwiGLU, and 2-layer heads
//   - Compact INT16 Replay Seed exemplars (V4InputDim=144) + 256-dim OOD Prototypes + per-head temperatures
//   - Ed25519 signature & SHA-256 payload digest via canonical BNN1 140-byte header
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package neural

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
)

func saveBNNV4Locked(m *Model, opts SaveOptions) ([]byte, error) {
	c := m.v4
	var payload bytes.Buffer

	// 1. FeatureScalerV4 [80]
	writeFloat32Slice(&payload, c.Scaler.Mean[:])
	writeFloat32Slice(&payload, c.Scaler.Std[:])

	// 2. Rama CNN 2D 8x8
	writeMatrix(&payload, c.Conv1.W, opts.QuantMode)
	writeFloat32Slice(&payload, c.Conv1.B)
	writeMatrix(&payload, c.Conv2.W, opts.QuantMode)
	writeFloat32Slice(&payload, c.Conv2.B)

	// 3. Stem + StemNorm
	writeMatrix(&payload, c.Stem.W, opts.QuantMode)
	writeFloat32Slice(&payload, c.Stem.B)
	writeFloat32Slice(&payload, c.StemNorm.Gamma)

	// 4. 3 bloques residuales Pre-RMSNorm SwiGLU
	for bi := 0; bi < V4NumBlocks; bi++ {
		b := c.Blocks[bi]
		writeFloat32Slice(&payload, b.Norm.Gamma)
		writeMatrix(&payload, b.WGate.W, opts.QuantMode)
		writeFloat32Slice(&payload, b.WGate.B)
		writeMatrix(&payload, b.WVal.W, opts.QuantMode)
		writeFloat32Slice(&payload, b.WVal.B)
		writeMatrix(&payload, b.WOut.W, opts.QuantMode)
		writeFloat32Slice(&payload, b.WOut.B)
	}
	writeFloat32Slice(&payload, c.FinalNorm.Gamma)

	// 5. Cabezas 2-capas Map/ECU + cabezas Format/Anomaly
	for _, lin := range []*Linear{
		c.HeadMap1, c.HeadMap2, c.HeadECU1, c.HeadECU2, c.HeadFormat, c.HeadAnomaly,
	} {
		writeMatrix(&payload, lin.W, opts.QuantMode)
		writeFloat32Slice(&payload, lin.B)
	}

	// 6. Prototipos OOD 256-dim
	for k := 0; k < NumMapClasses; k++ {
		_ = binary.Write(&payload, binary.LittleEndian, c.MapProtoCounts[k])
		writeFloat32Slice(&payload, c.MapPrototypes[k][:])
	}

	flags := uint8(0)
	// 7. FFA-LoRA opcional (16 capas en orden canónico)
	if opts.IncludeLoRA {
		flags |= flagHasLoRA
		_ = binary.Write(&payload, binary.LittleEndian, c.LoRA["stem"].Alpha)
		for _, base := range CanonicalV4LoRABaseLayers {
			la := c.LoRA[base]
			writeFloat32Slice(&payload, la.A.Data)
			writeFloat32Slice(&payload, la.B.Data)
		}
	}

	// 8. Semilla compacta Replay v4 (INT16 cuantizado por ejemplar, máx 32 muestras)
	seed := c.baseReplay
	if len(seed) == 0 && len(c.replay) > 0 {
		seed = selectCompactReplaySeedV4(c.replay, maxSerializedReplayPerClass)
	}
	if len(seed) > 0 {
		flags |= flagHasReplaySeed
		if len(seed) > 64 {
			seed = seed[:64]
		}
		_ = binary.Write(&payload, binary.LittleEndian, uint16(len(seed)))
		for _, s := range seed {
			writeCompactReplaySampleV4(&payload, s)
		}
	}

	// 9. Temperaturas por cabeza
	flags |= flagHasPerHeadTemp
	_ = binary.Write(&payload, binary.LittleEndian, m.effTempECU())
	_ = binary.Write(&payload, binary.LittleEndian, m.effTempFmt())

	if len(opts.SignKey) == ed25519.PrivateKeySize {
		flags |= flagHasSignature
	}

	payBytes := payload.Bytes()
	digest := sha256.Sum256(payBytes)

	hdr := BNNHeader{
		FormatVersion:        bnnFormatVersion,
		FeatureSchemaVersion: FeatureSchemaV4,
		ModelVersion:         m.ModelVersion,
		QuantMode:            opts.QuantMode,
		Flags:                flags,
		InputDim:             V4InputDim,
		HiddenDim:            V4HiddenDim,
		LoRARank:             uint16(c.LoRARank),
		NumECU:               NumECUClasses,
		NumMap:               NumMapClasses,
		NumFormat:            NumFormatClasses,
		Temperature:          m.effTempMap(),
		OODThreshold:         m.OODThreshold,
		PayloadLen:           uint32(len(payBytes)),
		PayloadSHA256:        digest,
	}

	signable := encodeHeaderSignable(hdr)
	if len(opts.SignKey) == ed25519.PrivateKeySize {
		sig := ed25519.Sign(opts.SignKey, signable)
		copy(hdr.Signature[:], sig)
	}

	out := make([]byte, 0, bnnHeaderSize+len(payBytes))
	out = append(out, signable...)
	out = append(out, hdr.Signature[:]...)
	out = append(out, payBytes...)
	return out, nil
}

func loadBNNV4Payload(payBytes []byte, hdr BNNHeader) (*Model, error) {
	m := NewModelV4(72401)
	m.ModelVersion = hdr.ModelVersion
	if hdr.Temperature > 0.05 && hdr.Temperature < 20 {
		m.Temperature = hdr.Temperature
		m.TempECU = hdr.Temperature
		m.TempFormat = hdr.Temperature
	}
	if hdr.OODThreshold > 0.05 && hdr.OODThreshold < 0.99 {
		m.OODThreshold = hdr.OODThreshold
	}
	c := m.v4
	pr := bytes.NewReader(payBytes)

	if err := readFloat32Slice(pr, c.Scaler.Mean[:]); err != nil {
		return nil, err
	}
	if err := readFloat32Slice(pr, c.Scaler.Std[:]); err != nil {
		return nil, err
	}

	for _, conv := range []*Conv2D3x3{c.Conv1, c.Conv2} {
		if err := readMatrix(pr, &conv.W, hdr.QuantMode); err != nil {
			return nil, err
		}
		if err := readFloat32Slice(pr, conv.B); err != nil {
			return nil, err
		}
	}

	if err := readMatrix(pr, &c.Stem.W, hdr.QuantMode); err != nil {
		return nil, err
	}
	if err := readFloat32Slice(pr, c.Stem.B); err != nil {
		return nil, err
	}
	if err := readFloat32Slice(pr, c.StemNorm.Gamma); err != nil {
		return nil, err
	}

	for bi := 0; bi < V4NumBlocks; bi++ {
		b := c.Blocks[bi]
		if err := readFloat32Slice(pr, b.Norm.Gamma); err != nil {
			return nil, err
		}
		for _, lin := range []*Linear{b.WGate, b.WVal, b.WOut} {
			if err := readMatrix(pr, &lin.W, hdr.QuantMode); err != nil {
				return nil, err
			}
			if err := readFloat32Slice(pr, lin.B); err != nil {
				return nil, err
			}
		}
	}
	if err := readFloat32Slice(pr, c.FinalNorm.Gamma); err != nil {
		return nil, err
	}

	for _, lin := range []*Linear{
		c.HeadMap1, c.HeadMap2, c.HeadECU1, c.HeadECU2, c.HeadFormat, c.HeadAnomaly,
	} {
		if err := readMatrix(pr, &lin.W, hdr.QuantMode); err != nil {
			return nil, err
		}
		if err := readFloat32Slice(pr, lin.B); err != nil {
			return nil, err
		}
	}

	for k := 0; k < NumMapClasses; k++ {
		if err := binary.Read(pr, binary.LittleEndian, &c.MapProtoCounts[k]); err != nil {
			return nil, err
		}
		if err := readFloat32Slice(pr, c.MapPrototypes[k][:]); err != nil {
			return nil, err
		}
	}

	if hdr.Flags&flagHasLoRA != 0 {
		if int(hdr.LoRARank) != c.LoRARank {
			return nil, fmt.Errorf("neural: rango LoRA v4 incompatible (%d != %d)", hdr.LoRARank, c.LoRARank)
		}
		var alpha float32
		if err := binary.Read(pr, binary.LittleEndian, &alpha); err != nil {
			return nil, err
		}
		for _, base := range CanonicalV4LoRABaseLayers {
			la := c.LoRA[base]
			la.Alpha = alpha
			if err := readFloat32Slice(pr, la.A.Data); err != nil {
				return nil, err
			}
			if err := readFloat32Slice(pr, la.B.Data); err != nil {
				return nil, err
			}
		}
	}

	if hdr.Flags&flagHasReplaySeed != 0 {
		var count uint16
		if err := binary.Read(pr, binary.LittleEndian, &count); err != nil {
			return nil, err
		}
		if count > 256 {
			return nil, errors.New("neural: semilla de replay v4 excesiva")
		}
		for i := 0; i < int(count); i++ {
			s, err := readCompactReplaySampleV4(pr)
			if err != nil {
				return nil, err
			}
			c.pushReplayBalancedLocked(s)
		}
	}

	if hdr.Flags&flagHasPerHeadTemp != 0 {
		var tECU, tFmt float32
		if err := binary.Read(pr, binary.LittleEndian, &tECU); err != nil {
			return nil, err
		}
		if err := binary.Read(pr, binary.LittleEndian, &tFmt); err != nil {
			return nil, err
		}
		if tECU > 0.05 && tECU < 20 {
			m.TempECU = tECU
		}
		if tFmt > 0.05 && tFmt < 20 {
			m.TempFormat = tFmt
		}
	}

	c.snapshotBaseLocked()
	return m, nil
}

func writeCompactReplaySampleV4(w io.Writer, s SampleV4) {
	_ = binary.Write(w, binary.LittleEndian, int16(s.ECUClass))
	_ = binary.Write(w, binary.LittleEndian, int16(s.MapClass))
	_ = binary.Write(w, binary.LittleEndian, int16(s.FormatClass))
	_ = binary.Write(w, binary.LittleEndian, s.AnomalyLabel)

	maxAbs := float32(0)
	for _, f := range s.Features {
		if math.IsNaN(float64(f)) || math.IsInf(float64(f), 0) {
			continue
		}
		if a := float32(math.Abs(float64(f))); a > maxAbs {
			maxAbs = a
		}
	}
	scale := maxAbs / 32000.0
	if scale < 1e-8 {
		scale = 1.0 / 32000.0
	}
	_ = binary.Write(w, binary.LittleEndian, scale)
	inv := 1.0 / scale
	for _, f := range s.Features {
		if math.IsNaN(float64(f)) || math.IsInf(float64(f), 0) {
			_ = binary.Write(w, binary.LittleEndian, int16(0))
			continue
		}
		q := int(math.Round(float64(f * inv)))
		if q > 32000 {
			q = 32000
		} else if q < -32000 {
			q = -32000
		}
		_ = binary.Write(w, binary.LittleEndian, int16(q))
	}
}

func readCompactReplaySampleV4(r io.Reader) (SampleV4, error) {
	var s SampleV4
	var ecu, mp, fm int16
	if err := binary.Read(r, binary.LittleEndian, &ecu); err != nil {
		return s, err
	}
	if err := binary.Read(r, binary.LittleEndian, &mp); err != nil {
		return s, err
	}
	if err := binary.Read(r, binary.LittleEndian, &fm); err != nil {
		return s, err
	}
	if err := binary.Read(r, binary.LittleEndian, &s.AnomalyLabel); err != nil {
		return s, err
	}
	var scale float32
	if err := binary.Read(r, binary.LittleEndian, &scale); err != nil {
		return s, err
	}
	if math.IsNaN(float64(scale)) || math.IsInf(float64(scale), 0) || scale <= 0 {
		return s, errors.New("neural: escala replay v4 int16 inválida")
	}
	for i := 0; i < V4InputDim; i++ {
		var q int16
		if err := binary.Read(r, binary.LittleEndian, &q); err != nil {
			return s, err
		}
		s.Features[i] = float32(q) * scale
	}
	s.ECUClass = int(ecu)
	s.MapClass = int(mp)
	s.FormatClass = int(fm)
	s.Weight = 1.0
	return s, nil
}
