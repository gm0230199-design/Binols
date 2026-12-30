// Signed Compatibility & Neural Pack (.bpack) — TUF-lite pure-Go implementation:
//   - Self-contained ZIP bundle verified strictly in memory (Zip-Bomb & allowlist guarded)
//   - Ed25519 signature over canonical manifest (multi-key rotation supported)
//   - Monotonic PackVersion (anti-rollback) + ExpiresAtUnix (anti-freeze) + SHA-256 per artifact
//   - Strictly declarative data ONLY (model.bnn + ecu_profiles.json + checksum_rules.json +
//     map_templates.json); executables/DLLs/scripts are unconditionally rejected.
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package binols

import (
	"archive/zip"
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path"
	"sort"
	"strings"
	"time"

	"binols/neural"
)

const (
	compatPackFormatVersion = 1
	maxCompatPackBytes      = 16 * 1024 * 1024 // 16 MiB cap anti Zip-Bomb
	maxCompatPackEntries    = 16

	fileManifestJSON      = "manifest.json"
	fileModelBNN          = "model.bnn"
	fileECUProfilesJSON   = "ecu_profiles.json"
	fileChecksumRulesJSON = "checksum_rules.json"
	fileMapTemplatesJSON  = "map_templates.json"
)

var allowedPackFiles = map[string]bool{
	fileManifestJSON:      true,
	fileModelBNN:          true,
	fileECUProfilesJSON:   true,
	fileChecksumRulesJSON: true,
	fileMapTemplatesJSON:  true,
}

// ArtifactDigest describe la huella criptográfica exacta de un archivo dentro del .bpack.
type ArtifactDigest struct {
	SHA256 string `json:"sha256"`
	Size   int64  `json:"size"`
}

// CompatManifestUnsigned contiene todos los metadatos cubiertos por la firma Ed25519.
type CompatManifestUnsigned struct {
	PackFormatVersion int                       `json:"pack_format_version"`
	PackVersion       uint64                    `json:"pack_version"`
	IssuedAtUnix      int64                     `json:"issued_at_unix"`
	ExpiresAtUnix     int64                     `json:"expires_at_unix"`
	MinFeatureSchema  uint16                    `json:"min_feature_schema"`
	KeyID             string                    `json:"key_id,omitempty"`
	Notes             string                    `json:"notes,omitempty"`
	Artifacts         map[string]ArtifactDigest `json:"artifacts"`
}

// CompatManifest es el manifiesto firmado almacenado en manifest.json dentro del .bpack.
type CompatManifest struct {
	CompatManifestUnsigned
	SignatureHex string `json:"signature_hex"`
}

// ECUProfileRule define una firma declarativa adicional de familia ECU para DetectarPerfilECU.
type ECUProfileRule struct {
	ID          string   `json:"id"`
	AnyPatterns []string `json:"any_patterns,omitempty"` // coincide si aparece cualquiera (ASCII mayúsculas)
	AllPatterns []string `json:"all_patterns,omitempty"` // coincide si aparecen todos (ASCII mayúsculas)
	Fabricante  string   `json:"fabricante"`
	Familia     string   `json:"familia"`
	Combustible string   `json:"combustible,omitempty"` // "DSL", "GAS" o ""
	BigEndian   bool     `json:"big_endian"`
	Confianza   int      `json:"confianza"`
}

// MapTemplateRule describe una plantilla declarativa de mapa conocido por familia ECU.
type MapTemplateRule struct {
	ID        string  `json:"id"`
	ECUFamily string  `json:"ecu_family"`
	MapClass  int     `json:"map_class"`
	Nombre    string  `json:"nombre"`
	Rows      int     `json:"rows"`
	Cols      int     `json:"cols"`
	Format    string  `json:"format"`
	BigEndian bool    `json:"big_endian"`
	Unit      string  `json:"unit,omitempty"`
	Factor    float64 `json:"factor,omitempty"`
	Offset    float64 `json:"offset,omitempty"`
	AxisXType string  `json:"axis_x_type,omitempty"`
	AxisYType string  `json:"axis_y_type,omitempty"`
}

// CompatPackInput agrupa el contenido para construir y firmar un paquete .bpack.
type CompatPackInput struct {
	PackVersion   uint64
	IssuedAt      time.Time
	ExpiresAt     time.Time
	KeyID         string
	Notes         string
	Model         *neural.Model
	QuantMode     uint8 // neural.QuantInt8 (recomendado OTA) o neural.QuantFP32
	ECUProfiles   []ECUProfileRule
	ChecksumRules []PluginChecksumArchivo
	MapTemplates  []MapTemplateRule
}

// CompatVerifyOptions define las políticas de seguridad al verificar un .bpack.
type CompatVerifyOptions struct {
	// TrustedKeys habilita verificación criptográfica Ed25519 obligatoria (soporta rotación).
	TrustedKeys []ed25519.PublicKey
	// MinVersion bloquea ataques de rollback (rechaza PackVersion < MinVersion).
	MinVersion uint64
	// Now permite inyectar reloj en tests; si es zero usa time.Now().
	Now time.Time
	// AllowExpired solo debe usarse para auditoría offline explícita (default false).
	AllowExpired bool
}

// LoadedCompatPack representa un paquete .bpack ya verificado criptográficamente y listo en memoria.
type LoadedCompatPack struct {
	Manifest      CompatManifest
	Model         *neural.Model
	ModelHeader   neural.BNNHeader
	ECUProfiles   []ECUProfileRule
	ChecksumRules []PluginChecksumArchivo
	MapTemplates  []MapTemplateRule
}

// canonicalUnsignedBytes produce una serialización JSON determinista para firmar/verificar.
func canonicalUnsignedBytes(u CompatManifestUnsigned) ([]byte, error) {
	// En Go encoding/json ordena siempre las claves de mapas lexicográficamente.
	// Garantizamos mapa no nulo para consistencia.
	if u.Artifacts == nil {
		u.Artifacts = map[string]ArtifactDigest{}
	}
	return json.Marshal(u)
}

// BuildSignedCompatPack construye un paquete .bpack (ZIP en memoria) firmado con Ed25519.
func BuildSignedCompatPack(in CompatPackInput, signKey ed25519.PrivateKey) ([]byte, CompatManifest, error) {
	if len(signKey) != ed25519.PrivateKeySize {
		return nil, CompatManifest{}, errors.New("compat: se requiere clave privada Ed25519 válida")
	}
	if in.PackVersion == 0 {
		return nil, CompatManifest{}, errors.New("compat: PackVersion debe ser >= 1")
	}
	now := in.IssuedAt
	if now.IsZero() {
		now = time.Now().UTC()
	}
	exp := in.ExpiresAt
	if exp.IsZero() {
		exp = now.Add(90 * 24 * time.Hour)
	}
	if !exp.After(now) {
		return nil, CompatManifest{}, errors.New("compat: ExpiresAt debe ser posterior a IssuedAt")
	}

	files := make(map[string][]byte)
	artifacts := make(map[string]ArtifactDigest)

	addArtifact := func(name string, content []byte) {
		sum := sha256.Sum256(content)
		files[name] = content
		artifacts[name] = ArtifactDigest{
			SHA256: hex.EncodeToString(sum[:]),
			Size:   int64(len(content)),
		}
	}

	if in.Model != nil {
		bnnBytes, err := neural.SaveBNN(in.Model, neural.SaveOptions{
			QuantMode:   in.QuantMode,
			IncludeLoRA: false,
			SignKey:     signKey,
		})
		if err != nil {
			return nil, CompatManifest{}, fmt.Errorf("compat: error serializando model.bnn: %w", err)
		}
		addArtifact(fileModelBNN, bnnBytes)
	}
	if len(in.ECUProfiles) > 0 {
		b, err := json.MarshalIndent(in.ECUProfiles, "", "  ")
		if err != nil {
			return nil, CompatManifest{}, err
		}
		addArtifact(fileECUProfilesJSON, b)
	}
	if len(in.ChecksumRules) > 0 {
		b, err := json.MarshalIndent(in.ChecksumRules, "", "  ")
		if err != nil {
			return nil, CompatManifest{}, err
		}
		addArtifact(fileChecksumRulesJSON, b)
	}
	if len(in.MapTemplates) > 0 {
		b, err := json.MarshalIndent(in.MapTemplates, "", "  ")
		if err != nil {
			return nil, CompatManifest{}, err
		}
		addArtifact(fileMapTemplatesJSON, b)
	}

	minSchema := neural.FeatureSchemaVersion
	if in.Model != nil {
		minSchema = in.Model.SchemaVersion()
	}
	unsigned := CompatManifestUnsigned{
		PackFormatVersion: compatPackFormatVersion,
		PackVersion:       in.PackVersion,
		IssuedAtUnix:      now.Unix(),
		ExpiresAtUnix:     exp.Unix(),
		MinFeatureSchema:  minSchema,
		KeyID:             in.KeyID,
		Notes:             in.Notes,
		Artifacts:         artifacts,
	}
	canon, err := canonicalUnsignedBytes(unsigned)
	if err != nil {
		return nil, CompatManifest{}, err
	}
	sig := ed25519.Sign(signKey, canon)
	manifest := CompatManifest{
		CompatManifestUnsigned: unsigned,
		SignatureHex:           hex.EncodeToString(sig),
	}
	manifestBytes, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return nil, CompatManifest{}, err
	}
	files[fileManifestJSON] = manifestBytes

	// Escribir ZIP determinista (ordenado por nombre de archivo)
	names := make([]string, 0, len(files))
	for k := range files {
		names = append(names, k)
	}
	sort.Strings(names)

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, name := range names {
		hdr := &zip.FileHeader{
			Name:   name,
			Method: zip.Deflate,
		}
		w, err := zw.CreateHeader(hdr)
		if err != nil {
			_ = zw.Close()
			return nil, CompatManifest{}, err
		}
		if _, err := w.Write(files[name]); err != nil {
			_ = zw.Close()
			return nil, CompatManifest{}, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, CompatManifest{}, err
	}
	return buf.Bytes(), manifest, nil
}

// VerifyAndParseCompatPack valida en memoria seguridad ZIP, firma Ed25519, anti-rollback,
// expiración y SHA-256 de todos los artefactos declarativos.
func VerifyAndParseCompatPack(zipBytes []byte, opts CompatVerifyOptions) (*LoadedCompatPack, error) {
	if len(zipBytes) == 0 || len(zipBytes) > maxCompatPackBytes {
		return nil, fmt.Errorf("compat: tamaño de paquete inválido (%d bytes)", len(zipBytes))
	}
	if len(opts.TrustedKeys) == 0 {
		return nil, errors.New("compat: TrustedKeys vacío (la verificación Ed25519 es obligatoria)")
	}
	now := opts.Now
	if now.IsZero() {
		now = time.Now().UTC()
	}

	zr, err := zip.NewReader(bytes.NewReader(zipBytes), int64(len(zipBytes)))
	if err != nil {
		return nil, fmt.Errorf("compat: archivo .bpack ZIP corrupto: %w", err)
	}
	if len(zr.File) == 0 || len(zr.File) > maxCompatPackEntries {
		return nil, fmt.Errorf("compat: número de entradas inválido (%d)", len(zr.File))
	}

	rawFiles := make(map[string][]byte, len(zr.File))
	var totalUncompressed int64
	for _, zf := range zr.File {
		clean := path.Clean(strings.ReplaceAll(zf.Name, "\\", "/"))
		if clean != zf.Name || strings.Contains(clean, "/") || strings.Contains(clean, "..") {
			return nil, fmt.Errorf("compat: ruta no permitida en paquete (%q)", zf.Name)
		}
		if !allowedPackFiles[clean] {
			return nil, fmt.Errorf("compat: archivo no permitido en paquete declarativo (%q)", clean)
		}
		if _, dup := rawFiles[clean]; dup {
			return nil, fmt.Errorf("compat: entrada duplicada (%q)", clean)
		}
		rc, err := zf.Open()
		if err != nil {
			return nil, err
		}
		limited := io.LimitReader(rc, maxCompatPackBytes+1)
		content, readErr := io.ReadAll(limited)
		_ = rc.Close()
		if readErr != nil {
			return nil, readErr
		}
		totalUncompressed += int64(len(content))
		if totalUncompressed > maxCompatPackBytes {
			return nil, errors.New("compat: paquete excede límite seguro descomprimido")
		}
		rawFiles[clean] = content
	}

	manifestRaw, ok := rawFiles[fileManifestJSON]
	if !ok {
		return nil, errors.New("compat: falta manifest.json")
	}
	var manifest CompatManifest
	if err := json.Unmarshal(manifestRaw, &manifest); err != nil {
		return nil, fmt.Errorf("compat: manifest.json inválido: %w", err)
	}
	if manifest.PackFormatVersion != compatPackFormatVersion {
		return nil, fmt.Errorf("compat: formato de pack no soportado (%d)", manifest.PackFormatVersion)
	}
	if manifest.MinFeatureSchema < neural.MinSupportedFeatureSchema || manifest.MinFeatureSchema > neural.MaxSupportedFeatureSchema {
		return nil, fmt.Errorf("compat: esquema neuronal incompatible (%d fuera de [%d..%d])",
			manifest.MinFeatureSchema, neural.MinSupportedFeatureSchema, neural.MaxSupportedFeatureSchema)
	}
	if manifest.PackVersion < opts.MinVersion {
		return nil, fmt.Errorf("compat: rollback bloqueado (versión %d < mínima %d)", manifest.PackVersion, opts.MinVersion)
	}
	if !opts.AllowExpired && now.Unix() > manifest.ExpiresAtUnix {
		return nil, fmt.Errorf("compat: paquete expirado (exp=%d now=%d)", manifest.ExpiresAtUnix, now.Unix())
	}

	sigBytes, err := hex.DecodeString(manifest.SignatureHex)
	if err != nil || len(sigBytes) != ed25519.SignatureSize {
		return nil, errors.New("compat: firma Ed25519 malformada")
	}
	canon, err := canonicalUnsignedBytes(manifest.CompatManifestUnsigned)
	if err != nil {
		return nil, err
	}
	verified := false
	for _, pk := range opts.TrustedKeys {
		if len(pk) == ed25519.PublicKeySize && ed25519.Verify(pk, canon, sigBytes) {
			verified = true
			break
		}
	}
	if !verified {
		return nil, errors.New("compat: firma Ed25519 inválida")
	}

	// Asegurar que no haya archivos extras sin cubrir por el manifiesto firmado
	for name := range rawFiles {
		if name == fileManifestJSON {
			continue
		}
		if _, listed := manifest.Artifacts[name]; !listed {
			return nil, fmt.Errorf("compat: archivo %q no listado en manifest firmado", name)
		}
	}
	// Verificar SHA-256 y tamaño exacto de cada artefacto listado
	for name, expected := range manifest.Artifacts {
		content, exists := rawFiles[name]
		if !exists {
			return nil, fmt.Errorf("compat: falta artefacto declarado %q", name)
		}
		if int64(len(content)) != expected.Size {
			return nil, fmt.Errorf("compat: tamaño alterado en %q", name)
		}
		sum := sha256.Sum256(content)
		if !strings.EqualFold(hex.EncodeToString(sum[:]), expected.SHA256) {
			return nil, fmt.Errorf("compat: SHA-256 corrupto en %q", name)
		}
	}

	loaded := &LoadedCompatPack{Manifest: manifest}

	if bnnBytes, ok := rawFiles[fileModelBNN]; ok {
		m, hdr, err := neural.LoadBNN(bnnBytes, neural.LoadOptions{
			TrustedKeys: opts.TrustedKeys,
		})
		if err != nil {
			return nil, fmt.Errorf("compat: model.bnn inválido: %w", err)
		}
		loaded.Model = m
		loaded.ModelHeader = hdr
	}
	if rawECU, ok := rawFiles[fileECUProfilesJSON]; ok {
		if err := json.Unmarshal(rawECU, &loaded.ECUProfiles); err != nil {
			return nil, fmt.Errorf("compat: ecu_profiles.json inválido: %w", err)
		}
	}
	if rawCS, ok := rawFiles[fileChecksumRulesJSON]; ok {
		if err := json.Unmarshal(rawCS, &loaded.ChecksumRules); err != nil {
			return nil, fmt.Errorf("compat: checksum_rules.json inválido: %w", err)
		}
	}
	if rawT, ok := rawFiles[fileMapTemplatesJSON]; ok {
		if err := json.Unmarshal(rawT, &loaded.MapTemplates); err != nil {
			return nil, fmt.Errorf("compat: map_templates.json inválido: %w", err)
		}
	}
	return loaded, nil
}

// EvaluarReglasChecksumPack evalúa un conjunto de reglas declarativas en memoria (provenientes
// de un .bpack firmado) reutilizando exactamente la misma lógica que EvaluarPluginChecksumJSON.
func EvaluarReglasChecksumPack(plugins []PluginChecksumArchivo, img *MemoryImage) []ResultadoPluginChecksum {
	if img == nil || len(plugins) == 0 {
		return nil
	}
	raw := img.ABin()
	var out []ResultadoPluginChecksum
	for _, p := range plugins {
		nombre := p.Nombre
		if nombre == "" {
			nombre = "compat-pack"
		}
		for _, r := range p.Reglas {
			out = append(out, evaluarReglaPlugin(nombre, r, raw))
		}
	}
	return out
}
