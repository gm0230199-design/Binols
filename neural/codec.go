// Binary codec BNN1 for Binols neural models v3 (pure Go, zero external deps):
//   - Canonical header with Magic("BNN1"), monotonic ModelVersion (anti-rollback),
//     FeatureSchemaVersion, SHA-256 payload digest, and Ed25519 signature.
//   - Supports FP32 (lossless) and symmetric per-row INT8 quantization (~4x smaller OTA).
//   - Embeds compact INT16-quantized Replay Seed exemplars + per-head temperatures.
//   - Transparently loads legacy FeatureSchemaVersion=1 (64x64 1-block) models for zero-downtime migration.
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package neural

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
)

const (
	bnnMagic         = "BNN1"
	bnnFormatVersion = uint16(1)
	bnnHeaderSize    = 140 // 4+2+2+8+1+1+2+12+4+4+4+32+64 = 140 bytes exactos

	// QuantFP32 almacena pesos base sin pérdida en float32.
	QuantFP32 uint8 = 0
	// QuantInt8 almacena matrices base en int8 simétrico por fila (~4x menor).
	QuantInt8 uint8 = 1

	flagHasSignature   uint8 = 1 << 0
	flagHasLoRA        uint8 = 1 << 1
	flagHasReplaySeed  uint8 = 1 << 2
	flagHasPerHeadTemp uint8 = 1 << 3
)

// BNNHeader contiene la cabecera canónica verificable de un archivo .bnn.
type BNNHeader struct {
	FormatVersion        uint16
	FeatureSchemaVersion uint16
	ModelVersion         uint64
	QuantMode            uint8
	Flags                uint8
	InputDim             uint16
	HiddenDim            uint16
	LoRARank             uint16
	NumECU               uint16
	NumMap               uint16
	NumFormat            uint16
	Temperature          float32
	OODThreshold         float32
	PayloadLen           uint32
	PayloadSHA256        [32]byte
	Signature            [ed25519.SignatureSize]byte
}

// SaveOptions controla la serialización de un modelo .bnn.
type SaveOptions struct {
	QuantMode   uint8              // QuantFP32 o QuantInt8
	IncludeLoRA bool               // incluir pesos LoRA locales
	SignKey     ed25519.PrivateKey // opcional: firma Ed25519 sobre cabecera+SHA256
}

// LoadOptions controla la validación de seguridad al cargar un .bnn.
type LoadOptions struct {
	// TrustedKeys habilita verificación criptográfica obligatoria Ed25519.
	// Soporta múltiples claves simultáneas para rotación limpia (activa + respaldo).
	TrustedKeys []ed25519.PublicKey
	// MinVersion rechaza paquetes antiguos (protección anti-rollback estilo TUF).
	MinVersion uint64
}

// SaveBNN serializa el modelo v3 a formato binario BNN1 (FP32 o INT8) con SHA-256,
// semilla compacta de replay anti-olvido, temperaturas por cabeza y firma Ed25519 opcional.
func SaveBNN(m *Model, opts SaveOptions) ([]byte, error) {
	if m == nil {
		return nil, errors.New("neural: modelo nulo")
	}
	if opts.QuantMode != QuantFP32 && opts.QuantMode != QuantInt8 {
		return nil, fmt.Errorf("neural: modo de cuantización inválido (%d)", opts.QuantMode)
	}
	if len(opts.SignKey) != 0 && len(opts.SignKey) != ed25519.PrivateKeySize {
		return nil, errors.New("neural: clave privada Ed25519 inválida")
	}

	m.mu.RLock()
	defer m.mu.RUnlock()

	if m.v4 != nil {
		return saveBNNV4Locked(m, opts)
	}

	var payload bytes.Buffer
	// 1. FeatureScaler [InputDim]
	writeFloat32Slice(&payload, m.Scaler.Mean[:])
	writeFloat32Slice(&payload, m.Scaler.Std[:])

	// 2. Pesos base de 2 bloques residuales + 4 cabezas
	writeMatrix(&payload, m.InProj.W, opts.QuantMode)
	writeFloat32Slice(&payload, m.InProj.B)
	writeFloat32Slice(&payload, m.RMSNorm1.Gamma)

	writeMatrix(&payload, m.Res1.W, opts.QuantMode)
	writeFloat32Slice(&payload, m.Res1.B)
	writeMatrix(&payload, m.Res2.W, opts.QuantMode)
	writeFloat32Slice(&payload, m.Res2.B)
	writeFloat32Slice(&payload, m.RMSNorm2.Gamma)

	writeMatrix(&payload, m.Res3.W, opts.QuantMode)
	writeFloat32Slice(&payload, m.Res3.B)
	writeMatrix(&payload, m.Res4.W, opts.QuantMode)
	writeFloat32Slice(&payload, m.Res4.B)
	writeFloat32Slice(&payload, m.RMSNorm3.Gamma)

	writeMatrix(&payload, m.HeadECU.W, opts.QuantMode)
	writeFloat32Slice(&payload, m.HeadECU.B)
	writeMatrix(&payload, m.HeadMap.W, opts.QuantMode)
	writeFloat32Slice(&payload, m.HeadMap.B)
	writeMatrix(&payload, m.HeadFormat.W, opts.QuantMode)
	writeFloat32Slice(&payload, m.HeadFormat.B)
	writeMatrix(&payload, m.HeadAnomaly.W, opts.QuantMode)
	writeFloat32Slice(&payload, m.HeadAnomaly.B)

	// 3. Prototipos OOD
	for k := 0; k < NumMapClasses; k++ {
		_ = binary.Write(&payload, binary.LittleEndian, m.MapProtoCounts[k])
		writeFloat32Slice(&payload, m.MapPrototypes[k][:])
	}

	flags := uint8(0)
	// 4. LoRA opcional (9 adaptadores en v3, incluyendo Res3, Res4 y HeadAnomaly)
	if opts.IncludeLoRA {
		flags |= flagHasLoRA
		_ = binary.Write(&payload, binary.LittleEndian, m.LoRAIn.Alpha)
		for _, la := range []*LoRAAdapter{
			m.LoRAIn, m.LoRARes1, m.LoRARes2, m.LoRARes3, m.LoRARes4,
			m.LoRAECU, m.LoRAMap, m.LoRAFormat, m.LoRAAnomaly,
		} {
			writeFloat32Slice(&payload, la.A.Data)
			writeFloat32Slice(&payload, la.B.Data)
		}
	}

	// 5. Semilla compacta de Replay anti-olvido (INT16 cuantizado por ejemplar, máx 32 muestras ~6 KB)
	seed := m.baseReplay
	if len(seed) == 0 && len(m.replay) > 0 {
		seed = selectCompactReplaySeed(m.replay, maxSerializedReplayPerClass)
	}
	if len(seed) > 0 {
		flags |= flagHasReplaySeed
		if len(seed) > 64 {
			seed = seed[:64]
		}
		_ = binary.Write(&payload, binary.LittleEndian, uint16(len(seed)))
		for _, s := range seed {
			writeCompactReplaySample(&payload, s)
		}
	}

	// 6. Temperaturas calibradas independientes por cabeza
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
		FeatureSchemaVersion: FeatureSchemaVersion,
		ModelVersion:         m.ModelVersion,
		QuantMode:            opts.QuantMode,
		Flags:                flags,
		InputDim:             InputDim,
		HiddenDim:            HiddenDim,
		LoRARank:             uint16(m.LoRARank),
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

// LoadBNN valida integridad SHA-256, versión anti-rollback y firma Ed25519 (si hay TrustedKeys)
// y reconstruye el modelo v3 (o migra en memoria un modelo legado FeatureSchemaVersion=1).
func LoadBNN(data []byte, opts LoadOptions) (*Model, BNNHeader, error) {
	var hdr BNNHeader
	if len(data) < bnnHeaderSize {
		return nil, hdr, errors.New("neural: archivo BNN truncado")
	}
	if string(data[:4]) != bnnMagic {
		return nil, hdr, errors.New("neural: firma mágica BNN1 inválida")
	}

	signable := data[:bnnHeaderSize-ed25519.SignatureSize]
	r := bytes.NewReader(signable[4:])
	_ = binary.Read(r, binary.LittleEndian, &hdr.FormatVersion)
	_ = binary.Read(r, binary.LittleEndian, &hdr.FeatureSchemaVersion)
	_ = binary.Read(r, binary.LittleEndian, &hdr.ModelVersion)
	_ = binary.Read(r, binary.LittleEndian, &hdr.QuantMode)
	_ = binary.Read(r, binary.LittleEndian, &hdr.Flags)
	var reserved uint16
	_ = binary.Read(r, binary.LittleEndian, &reserved)
	_ = binary.Read(r, binary.LittleEndian, &hdr.InputDim)
	_ = binary.Read(r, binary.LittleEndian, &hdr.HiddenDim)
	_ = binary.Read(r, binary.LittleEndian, &hdr.LoRARank)
	_ = binary.Read(r, binary.LittleEndian, &hdr.NumECU)
	_ = binary.Read(r, binary.LittleEndian, &hdr.NumMap)
	_ = binary.Read(r, binary.LittleEndian, &hdr.NumFormat)
	_ = binary.Read(r, binary.LittleEndian, &hdr.Temperature)
	_ = binary.Read(r, binary.LittleEndian, &hdr.OODThreshold)
	_ = binary.Read(r, binary.LittleEndian, &hdr.PayloadLen)
	_, _ = io.ReadFull(r, hdr.PayloadSHA256[:])
	copy(hdr.Signature[:], data[bnnHeaderSize-ed25519.SignatureSize:bnnHeaderSize])

	if hdr.FormatVersion != bnnFormatVersion {
		return nil, hdr, fmt.Errorf("neural: versión BNN no soportada (%d)", hdr.FormatVersion)
	}
	if hdr.FeatureSchemaVersion < MinSupportedFeatureSchema || hdr.FeatureSchemaVersion > MaxSupportedFeatureSchema {
		return nil, hdr, fmt.Errorf("neural: esquema de features incompatible (%d no está en [%d..%d])",
			hdr.FeatureSchemaVersion, MinSupportedFeatureSchema, MaxSupportedFeatureSchema)
	}
	if hdr.ModelVersion < opts.MinVersion {
		return nil, hdr, fmt.Errorf("neural: rollback bloqueado (versión %d < mínima %d)", hdr.ModelVersion, opts.MinVersion)
	}
	if hdr.QuantMode != QuantFP32 && hdr.QuantMode != QuantInt8 {
		return nil, hdr, fmt.Errorf("neural: modo de cuantización desconocido (%d)", hdr.QuantMode)
	}

	isLegacyV1 := hdr.FeatureSchemaVersion == 1
	isV4 := hdr.FeatureSchemaVersion == FeatureSchemaV4
	switch {
	case isLegacyV1:
		if hdr.InputDim != LegacyV1InputDim || hdr.HiddenDim != LegacyV1HiddenDim ||
			hdr.NumECU != NumECUClasses || hdr.NumMap != NumMapClasses || hdr.NumFormat != LegacyV1NumFormatClasses {
			return nil, hdr, errors.New("neural: dimensiones de arquitectura legada v1 incompatibles")
		}
	case isV4:
		if hdr.InputDim != V4InputDim || hdr.HiddenDim != V4HiddenDim ||
			hdr.NumECU != NumECUClasses || hdr.NumMap != NumMapClasses || hdr.NumFormat != NumFormatClasses {
			return nil, hdr, errors.New("neural: dimensiones de arquitectura v4 incompatibles")
		}
	default:
		if hdr.InputDim != InputDim || hdr.HiddenDim != HiddenDim ||
			hdr.NumECU != NumECUClasses || hdr.NumMap != NumMapClasses || hdr.NumFormat != NumFormatClasses {
			return nil, hdr, errors.New("neural: dimensiones de arquitectura v3 incompatibles")
		}
	}

	payBytes := data[bnnHeaderSize:]
	if uint32(len(payBytes)) != hdr.PayloadLen {
		return nil, hdr, fmt.Errorf("neural: tamaño de payload inválido (%d != %d)", len(payBytes), hdr.PayloadLen)
	}
	digest := sha256.Sum256(payBytes)
	if digest != hdr.PayloadSHA256 {
		return nil, hdr, errors.New("neural: checksum SHA-256 corrupto")
	}

	if len(opts.TrustedKeys) > 0 {
		if hdr.Flags&flagHasSignature == 0 {
			return nil, hdr, errors.New("neural: el archivo BNN no está firmado")
		}
		verified := false
		for _, pk := range opts.TrustedKeys {
			if len(pk) == ed25519.PublicKeySize && ed25519.Verify(pk, signable, hdr.Signature[:]) {
				verified = true
				break
			}
		}
		if !verified {
			return nil, hdr, errors.New("neural: firma Ed25519 inválida")
		}
	}

	if isLegacyV1 {
		m, err := loadLegacyV1Payload(payBytes, hdr)
		return m, hdr, err
	}
	if isV4 {
		m, err := loadBNNV4Payload(payBytes, hdr)
		return m, hdr, err
	}

	m := NewModel(72201)
	m.ModelVersion = hdr.ModelVersion
	if hdr.Temperature > 0.05 && hdr.Temperature < 20 {
		m.Temperature = hdr.Temperature
		m.TempECU = hdr.Temperature
		m.TempFormat = hdr.Temperature
	}
	if hdr.OODThreshold > 0.05 && hdr.OODThreshold < 0.99 {
		m.OODThreshold = hdr.OODThreshold
	}

	pr := bytes.NewReader(payBytes)
	if err := readFloat32Slice(pr, m.Scaler.Mean[:]); err != nil {
		return nil, hdr, err
	}
	if err := readFloat32Slice(pr, m.Scaler.Std[:]); err != nil {
		return nil, hdr, err
	}
	for _, pair := range []struct {
		lin *Linear
		rn  *RMSNorm
	}{
		{m.InProj, m.RMSNorm1},
		{m.Res1, nil},
		{m.Res2, m.RMSNorm2},
		{m.Res3, nil},
		{m.Res4, m.RMSNorm3},
		{m.HeadECU, nil},
		{m.HeadMap, nil},
		{m.HeadFormat, nil},
		{m.HeadAnomaly, nil},
	} {
		if err := readMatrix(pr, &pair.lin.W, hdr.QuantMode); err != nil {
			return nil, hdr, err
		}
		if err := readFloat32Slice(pr, pair.lin.B); err != nil {
			return nil, hdr, err
		}
		if pair.rn != nil {
			if err := readFloat32Slice(pr, pair.rn.Gamma); err != nil {
				return nil, hdr, err
			}
		}
	}

	for k := 0; k < NumMapClasses; k++ {
		if err := binary.Read(pr, binary.LittleEndian, &m.MapProtoCounts[k]); err != nil {
			return nil, hdr, err
		}
		if err := readFloat32Slice(pr, m.MapPrototypes[k][:]); err != nil {
			return nil, hdr, err
		}
	}

	if hdr.Flags&flagHasLoRA != 0 {
		if int(hdr.LoRARank) != m.LoRARank {
			return nil, hdr, fmt.Errorf("neural: rango LoRA incompatible (%d != %d)", hdr.LoRARank, m.LoRARank)
		}
		var alpha float32
		if err := binary.Read(pr, binary.LittleEndian, &alpha); err != nil {
			return nil, hdr, err
		}
		for _, la := range []*LoRAAdapter{
			m.LoRAIn, m.LoRARes1, m.LoRARes2, m.LoRARes3, m.LoRARes4,
			m.LoRAECU, m.LoRAMap, m.LoRAFormat, m.LoRAAnomaly,
		} {
			la.Alpha = alpha
			if err := readFloat32Slice(pr, la.A.Data); err != nil {
				return nil, hdr, err
			}
			if err := readFloat32Slice(pr, la.B.Data); err != nil {
				return nil, hdr, err
			}
		}
	}

	if hdr.Flags&flagHasReplaySeed != 0 {
		var count uint16
		if err := binary.Read(pr, binary.LittleEndian, &count); err != nil {
			return nil, hdr, err
		}
		if count > 256 {
			return nil, hdr, errors.New("neural: semilla de replay excesiva")
		}
		for i := 0; i < int(count); i++ {
			s, err := readCompactReplaySample(pr)
			if err != nil {
				return nil, hdr, err
			}
			m.pushReplayBalancedLocked(s)
		}
	}

	if hdr.Flags&flagHasPerHeadTemp != 0 {
		var tECU, tFmt float32
		if err := binary.Read(pr, binary.LittleEndian, &tECU); err != nil {
			return nil, hdr, err
		}
		if err := binary.Read(pr, binary.LittleEndian, &tFmt); err != nil {
			return nil, hdr, err
		}
		if tECU > 0.05 && tECU < 20 {
			m.TempECU = tECU
		}
		if tFmt > 0.05 && tFmt < 20 {
			m.TempFormat = tFmt
		}
	}

	m.snapshotBaseLocked()
	return m, hdr, nil
}

// loadLegacyV1Payload eleva matemáticamente un modelo legado BNN1 (64->64, 1 bloque, 8 formatos)
// a la estructura en memoria de Model v3 (96->128) preservando salidas idénticas bit a bit.
func loadLegacyV1Payload(payBytes []byte, hdr BNNHeader) (*Model, error) {
	m := NewModel(72201)
	m.legacySingleBlock = true
	m.ModelVersion = hdr.ModelVersion
	if hdr.Temperature > 0.05 && hdr.Temperature < 20 {
		m.Temperature = hdr.Temperature
		m.TempECU = hdr.Temperature
		m.TempFormat = hdr.Temperature
	}
	if hdr.OODThreshold > 0.05 && hdr.OODThreshold < 0.99 {
		m.OODThreshold = hdr.OODThreshold
	}

	// Inicializar pesos de proyección/bloques/cabezas a cero antes de inyectar submatrices 64x64
	m.InProj.W.Zero()
	clearFloats(m.InProj.B)
	m.Res1.W.Zero()
	clearFloats(m.Res1.B)
	m.Res2.W.Zero()
	clearFloats(m.Res2.B)
	m.Res3.W.Zero()
	clearFloats(m.Res3.B)
	m.Res4.W.Zero()
	clearFloats(m.Res4.B)
	clearFloats(m.RMSNorm1.Gamma)
	clearFloats(m.RMSNorm2.Gamma)
	m.HeadECU.W.Zero()
	clearFloats(m.HeadECU.B)
	m.HeadMap.W.Zero()
	clearFloats(m.HeadMap.B)
	m.HeadFormat.W.Zero()
	clearFloats(m.HeadFormat.B)
	for r := LegacyV1NumFormatClasses; r < NumFormatClasses; r++ {
		m.HeadFormat.B[r] = -30.0 // clases no existentes en v1 con probabilidad 0
	}
	m.HeadAnomaly.W.Zero()
	clearFloats(m.HeadAnomaly.B)

	pr := bytes.NewReader(payBytes)
	mean64 := make([]float32, LegacyV1InputDim)
	std64 := make([]float32, LegacyV1InputDim)
	if err := readFloat32Slice(pr, mean64); err != nil {
		return nil, err
	}
	if err := readFloat32Slice(pr, std64); err != nil {
		return nil, err
	}
	m.Scaler = DefaultFeatureScaler()
	copy(m.Scaler.Mean[:LegacyV1InputDim], mean64)
	copy(m.Scaler.Std[:LegacyV1InputDim], std64)

	readLegacyLinear := func(rows, cols int, dst *Linear) error {
		tmpW := NewMatrix(rows, cols)
		tmpB := make([]float32, rows)
		if err := readMatrix(pr, &tmpW, hdr.QuantMode); err != nil {
			return err
		}
		if err := readFloat32Slice(pr, tmpB); err != nil {
			return err
		}
		for r := 0; r < rows; r++ {
			copy(dst.W.Data[r*dst.W.Cols:r*dst.W.Cols+cols], tmpW.Data[r*cols:(r+1)*cols])
			dst.B[r] = tmpB[r]
		}
		return nil
	}
	invSqrt2 := float32(1.0 / math.Sqrt2) // compensa Dim=128 vs 64 cuando x[64..127]==0

	if err := readLegacyLinear(LegacyV1HiddenDim, LegacyV1InputDim, m.InProj); err != nil {
		return nil, err
	}
	rn1 := make([]float32, LegacyV1HiddenDim)
	if err := readFloat32Slice(pr, rn1); err != nil {
		return nil, err
	}
	for i := 0; i < LegacyV1HiddenDim; i++ {
		m.RMSNorm1.Gamma[i] = rn1[i] * invSqrt2
	}

	if err := readLegacyLinear(LegacyV1HiddenDim, LegacyV1HiddenDim, m.Res1); err != nil {
		return nil, err
	}
	if err := readLegacyLinear(LegacyV1HiddenDim, LegacyV1HiddenDim, m.Res2); err != nil {
		return nil, err
	}
	rn2 := make([]float32, LegacyV1HiddenDim)
	if err := readFloat32Slice(pr, rn2); err != nil {
		return nil, err
	}
	for i := 0; i < LegacyV1HiddenDim; i++ {
		m.RMSNorm2.Gamma[i] = rn2[i] * invSqrt2
	}

	if err := readLegacyLinear(NumECUClasses, LegacyV1HiddenDim, m.HeadECU); err != nil {
		return nil, err
	}
	if err := readLegacyLinear(NumMapClasses, LegacyV1HiddenDim, m.HeadMap); err != nil {
		return nil, err
	}
	if err := readLegacyLinear(LegacyV1NumFormatClasses, LegacyV1HiddenDim, m.HeadFormat); err != nil {
		return nil, err
	}
	if err := readLegacyLinear(1, LegacyV1HiddenDim, m.HeadAnomaly); err != nil {
		return nil, err
	}

	p64 := make([]float32, LegacyV1HiddenDim)
	for k := 0; k < NumMapClasses; k++ {
		if err := binary.Read(pr, binary.LittleEndian, &m.MapProtoCounts[k]); err != nil {
			return nil, err
		}
		if err := readFloat32Slice(pr, p64); err != nil {
			return nil, err
		}
		copy(m.MapPrototypes[k][:LegacyV1HiddenDim], p64)
	}

	m.snapshotBaseLocked()
	return m, nil
}

func clearFloats(s []float32) {
	for i := range s {
		s[i] = 0
	}
}

func writeCompactReplaySample(w io.Writer, s Sample) {
	_ = binary.Write(w, binary.LittleEndian, int16(s.ECUClass))
	_ = binary.Write(w, binary.LittleEndian, int16(s.MapClass))
	_ = binary.Write(w, binary.LittleEndian, int16(s.FormatClass))
	_ = binary.Write(w, binary.LittleEndian, s.AnomalyLabel)

	maxAbs := float32(0)
	for _, f := range s.Features {
		if math.IsNaN(float64(f)) || math.IsInf(float64(f), 0) {
			continue
		}
		a := float32(math.Abs(float64(f)))
		if a > maxAbs {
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

func readCompactReplaySample(r io.Reader) (Sample, error) {
	var s Sample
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
		return s, errors.New("neural: escala replay int16 inválida")
	}
	for i := 0; i < InputDim; i++ {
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

// ExportDeltaJSON serializa un LoRADelta en JSON auditable (compatible con servidor/PyTorch).
func ExportDeltaJSON(d *LoRADelta) ([]byte, error) {
	if d == nil {
		return nil, errors.New("neural: delta nulo")
	}
	return json.Marshal(d)
}

// ImportDeltaJSON deserializa y valida un LoRADelta desde JSON (soporta v3 y v4).
func ImportDeltaJSON(data []byte) (*LoRADelta, error) {
	var d LoRADelta
	if err := json.Unmarshal(data, &d); err != nil {
		return nil, err
	}
	if d.SchemaVersion != FeatureSchemaVersion && d.SchemaVersion != FeatureSchemaV4 {
		return nil, fmt.Errorf("neural: schema JSON incompatible (%d no soportado)", d.SchemaVersion)
	}
	return &d, nil
}

func encodeHeaderSignable(h BNNHeader) []byte {
	var buf bytes.Buffer
	buf.Grow(bnnHeaderSize - ed25519.SignatureSize)
	buf.WriteString(bnnMagic)
	_ = binary.Write(&buf, binary.LittleEndian, h.FormatVersion)
	_ = binary.Write(&buf, binary.LittleEndian, h.FeatureSchemaVersion)
	_ = binary.Write(&buf, binary.LittleEndian, h.ModelVersion)
	_ = binary.Write(&buf, binary.LittleEndian, h.QuantMode)
	_ = binary.Write(&buf, binary.LittleEndian, h.Flags)
	_ = binary.Write(&buf, binary.LittleEndian, uint16(0)) // reservado
	_ = binary.Write(&buf, binary.LittleEndian, h.InputDim)
	_ = binary.Write(&buf, binary.LittleEndian, h.HiddenDim)
	_ = binary.Write(&buf, binary.LittleEndian, h.LoRARank)
	_ = binary.Write(&buf, binary.LittleEndian, h.NumECU)
	_ = binary.Write(&buf, binary.LittleEndian, h.NumMap)
	_ = binary.Write(&buf, binary.LittleEndian, h.NumFormat)
	_ = binary.Write(&buf, binary.LittleEndian, h.Temperature)
	_ = binary.Write(&buf, binary.LittleEndian, h.OODThreshold)
	_ = binary.Write(&buf, binary.LittleEndian, h.PayloadLen)
	buf.Write(h.PayloadSHA256[:])
	return buf.Bytes()
}

func writeFloat32Slice(w io.Writer, v []float32) {
	for _, f := range v {
		if math.IsNaN(float64(f)) || math.IsInf(float64(f), 0) {
			f = 0
		}
		_ = binary.Write(w, binary.LittleEndian, f)
	}
}

func readFloat32Slice(r io.Reader, dst []float32) error {
	for i := range dst {
		var f float32
		if err := binary.Read(r, binary.LittleEndian, &f); err != nil {
			return err
		}
		if math.IsNaN(float64(f)) || math.IsInf(float64(f), 0) {
			return errors.New("neural: peso NaN/Inf detectado")
		}
		dst[i] = f
	}
	return nil
}

// writeMatrix escribe una matriz en FP32 o cuantizada en INT8 simétrico por fila.
func writeMatrix(w io.Writer, m Matrix, quant uint8) {
	if quant == QuantFP32 {
		writeFloat32Slice(w, m.Data)
		return
	}
	rowBuf := make([]byte, m.Cols)
	for r := 0; r < m.Rows; r++ {
		off := r * m.Cols
		maxAbs := float32(0)
		for c := 0; c < m.Cols; c++ {
			a := float32(math.Abs(float64(m.Data[off+c])))
			if a > maxAbs {
				maxAbs = a
			}
		}
		scale := maxAbs / 127.0
		if scale < 1e-8 {
			scale = 1.0
		}
		_ = binary.Write(w, binary.LittleEndian, scale)
		inv := 1.0 / scale
		for c := 0; c < m.Cols; c++ {
			q := int(math.Round(float64(m.Data[off+c] * inv)))
			if q > 127 {
				q = 127
			} else if q < -127 {
				q = -127
			}
			rowBuf[c] = byte(int8(q))
		}
		_, _ = w.Write(rowBuf)
	}
}

func readMatrix(r io.Reader, m *Matrix, quant uint8) error {
	if quant == QuantFP32 {
		return readFloat32Slice(r, m.Data)
	}
	rowBuf := make([]byte, m.Cols)
	for row := 0; row < m.Rows; row++ {
		var scale float32
		if err := binary.Read(r, binary.LittleEndian, &scale); err != nil {
			return err
		}
		if math.IsNaN(float64(scale)) || math.IsInf(float64(scale), 0) || scale <= 0 {
			return errors.New("neural: escala int8 inválida")
		}
		if _, err := io.ReadFull(r, rowBuf); err != nil {
			return err
		}
		off := row * m.Cols
		for c := 0; c < m.Cols; c++ {
			m.Data[off+c] = float32(int8(rowBuf[c])) * scale
		}
	}
	return nil
}
