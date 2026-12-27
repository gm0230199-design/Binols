// Multi-version persistent project format (.bproj v2, backward-compatible with v1) for Binols 7.2.2:
// Stores full ECU map definitions (including persistent Transposed orientation,
// FncIndexMode, CompuMethods, RecordLayouts, and Axes), original base ROM with
// per-section SHA-256 verification (OrigSHA256, DefsSHA256, VersionsSHA256),
// forward-compatible UnknownBlocks preservation, linked ROM references, dyno logs,
// persistent AI chat history, unlimited named calibration versions / delta branches,
// and asynchronous 1.5 s debounced crash-recovery autosave.
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package binols

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	BProjFormatVersionV1  = 1
	BProjFormatVersion    = 2
	maxBProjBytes         = 64 * 1024 * 1024 // 64 MiB anti-bomb limit
	DefaultAutosaveDelay  = 1500 * time.Millisecond
)

// ByteRunDelta representa un bloque contiguo de bytes modificados respecto al binario original.
type ByteRunDelta struct {
	Addr uint64 `json:"addr"`
	Data []byte `json:"data"`
}

// ProyectoVersion representa una versión nombrada o rama delta (Original, Stage 1, E85 test...) dentro de un .bproj.
type ProyectoVersion struct {
	ID        string         `json:"id"`
	Name      string         `json:"name"`
	ParentID  string         `json:"parent_id,omitempty"`
	IsBranch  bool           `json:"is_branch,omitempty"`
	CreatedAt string         `json:"created_at"`
	Notes     string         `json:"notes,omitempty"`
	DiffCount int            `json:"diff_count"`
	Deltas    []ByteRunDelta `json:"deltas,omitempty"`
}

// ProyectoBookmark representa un marcador/comentario persistente asociado a una dirección del binario.
type ProyectoBookmark struct {
	Addr      uint64 `json:"addr"`
	Label     string `json:"label"`
	Note      string `json:"note,omitempty"`
	CreatedAt string `json:"created_at,omitempty"`
}

// ProyectoMetadata guarda los metadatos editables del vehículo/ECU/CRM taller en el proyecto .bproj.
// Todos los campos CRM son omitempty para preservar 100 % compatibilidad con .bproj v1/v2 previos.
type ProyectoMetadata struct {
	Vehicle    string `json:"vehicle,omitempty"`
	Brand      string `json:"brand,omitempty"`
	Model      string `json:"model,omitempty"`
	Generation string `json:"generation,omitempty"`
	Engine     string `json:"engine,omitempty"`
	FuelType   string `json:"fuel_type,omitempty"`
	PowerHP    int    `json:"power_hp,omitempty"`
	PowerKW    int    `json:"power_kw,omitempty"`
	TorqueNm   int    `json:"torque_nm,omitempty"`
	Displacement string `json:"displacement,omitempty"`
	EmissionStd  string `json:"emission_std,omitempty"`
	Gearbox    string `json:"gearbox,omitempty"`
	EcuType    string `json:"ecu_type,omitempty"`
	EcuProdNum string `json:"ecu_prod_num,omitempty"`
	HWNumber   string `json:"hw_number,omitempty"`
	SWNumber   string `json:"sw_number,omitempty"`
	Author     string `json:"author,omitempty"`
	Notes      string `json:"notes,omitempty"`

	// Campos CRM de taller (Bloque A)
	CustomerName  string    `json:"customer_name,omitempty"`
	CustomerID    string    `json:"customer_id,omitempty"`
	LicensePlate  string    `json:"license_plate,omitempty"`
	VIN           string    `json:"vin,omitempty"`
	ProjectStatus string    `json:"project_status,omitempty"`
	UserFields    [6]string `json:"user_fields,omitempty"`
}

// HPToKW convierte caballos (PS/HP) a kilovatios redondeando al entero más cercano.
func HPToKW(hp int) int {
	if hp <= 0 {
		return 0
	}
	return int(float64(hp)/1.35962 + 0.5)
}

// KWToHP convierte kilovatios a caballos (PS/HP) redondeando al entero más cercano.
func KWToHP(kw int) int {
	if kw <= 0 {
		return 0
	}
	return int(float64(kw)*1.35962 + 0.5)
}

// DynoLogEntry almacena un registro de banco de potencia vinculado a una versión/rama del proyecto (.bproj v2).
type DynoLogEntry struct {
	ID        string  `json:"id"`
	VersionID string  `json:"version_id,omitempty"`
	Date      string  `json:"date"`
	PeakHP    float64 `json:"peak_hp,omitempty"`
	PeakNm    float64 `json:"peak_nm,omitempty"`
	PeakBoost float64 `json:"peak_boost_bar,omitempty"`
	AFRAtPeak float64 `json:"afr_at_peak,omitempty"`
	Notes     string  `json:"notes,omitempty"`
}

// AIChatTurn almacena un turno persistente de conversación con el asistente IA dentro del proyecto (.bproj v2).
type AIChatTurn struct {
	Role       string `json:"role"` // "user" | "assistant" | "tool"
	Content    string `json:"content"`
	Timestamp  string `json:"timestamp,omitempty"`
	Provider   string `json:"provider,omitempty"`
	Model      string `json:"model,omitempty"`
	TokensUsed int    `json:"tokens_used,omitempty"`
}

// ProyectoBinols es el contenedor persistente multi-versión nativo de Binols (.bproj v1/v2).
type ProyectoBinols struct {
	FormatVersion  int                        `json:"format_version"`
	Name           string                     `json:"name"`
	CreatedAt      string                     `json:"created_at"`
	UpdatedAt      string                     `json:"updated_at"`
	SourceBinName  string                     `json:"source_bin_name,omitempty"`
	SourceDefName  string                     `json:"source_def_name,omitempty"`
	BaseAddr       uint64                     `json:"base_addr"`
	OrigSHA256     string                     `json:"orig_sha256"`
	DefsSHA256     string                     `json:"defs_sha256,omitempty"`
	VersionsSHA256 string                     `json:"versions_sha256,omitempty"`
	OrigBytes      []byte                     `json:"orig_bytes"`
	Ecu            *Ecu                       `json:"ecu,omitempty"`
	Metadata       ProyectoMetadata           `json:"metadata,omitempty"`
	Bookmarks      []ProyectoBookmark         `json:"bookmarks,omitempty"`
	LinkedROMs     []LinkedROMEntry           `json:"linked_roms,omitempty"`
	DynoLogs       []DynoLogEntry             `json:"dyno_logs,omitempty"`
	AIChatHistory  []AIChatTurn               `json:"ai_chat_history,omitempty"`
	ActiveVersion  int                        `json:"active_version"`
	Versions       []ProyectoVersion          `json:"versions"`
	UnknownBlocks  map[string]json.RawMessage `json:"-"`
}

type proyectoBinolsAlias ProyectoBinols

var knownBProjJSONKeys = map[string]bool{
	"format_version":  true,
	"name":            true,
	"created_at":      true,
	"updated_at":      true,
	"source_bin_name": true,
	"source_def_name": true,
	"base_addr":       true,
	"orig_sha256":     true,
	"defs_sha256":     true,
	"versions_sha256": true,
	"orig_bytes":      true,
	"ecu":             true,
	"metadata":        true,
	"bookmarks":       true,
	"linked_roms":     true,
	"dyno_logs":       true,
	"ai_chat_history": true,
	"active_version":  true,
	"versions":        true,
}

// MarshalJSON serializa los campos conocidos de ProyectoBinols preservando intactos los UnknownBlocks
// para compatibilidad hacia adelante (forward-compatibility) con futuras versiones de Binols.
func (p ProyectoBinols) MarshalJSON() ([]byte, error) {
	baseBytes, err := json.Marshal(proyectoBinolsAlias(p))
	if err != nil {
		return nil, err
	}
	if len(p.UnknownBlocks) == 0 {
		return baseBytes, nil
	}
	var merged map[string]json.RawMessage
	if err := json.Unmarshal(baseBytes, &merged); err != nil {
		return nil, err
	}
	keys := make([]string, 0, len(p.UnknownBlocks))
	for k := range p.UnknownBlocks {
		if !knownBProjJSONKeys[k] {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	for _, k := range keys {
		raw := p.UnknownBlocks[k]
		if len(raw) > 0 && json.Valid(raw) {
			merged[k] = raw
		}
	}
	return json.Marshal(merged)
}

// UnmarshalJSON deserializa ProyectoBinols capturando cualquier bloque desconocido en UnknownBlocks.
func (p *ProyectoBinols) UnmarshalJSON(data []byte) error {
	var alias proyectoBinolsAlias
	if err := json.Unmarshal(data, &alias); err != nil {
		return err
	}
	*p = ProyectoBinols(alias)
	var rawMap map[string]json.RawMessage
	if err := json.Unmarshal(data, &rawMap); err == nil {
		for k, v := range rawMap {
			if !knownBProjJSONKeys[k] {
				if p.UnknownBlocks == nil {
					p.UnknownBlocks = make(map[string]json.RawMessage)
				}
				p.UnknownBlocks[k] = append(json.RawMessage(nil), v...)
			}
		}
	}
	return nil
}

func sha256HexBytes(data []byte) string {
	h := sha256.Sum256(data)
	return hex.EncodeToString(h[:])
}

func sha256CanonicalJSON(v any) (string, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	return sha256HexBytes(raw), nil
}

// RecalcularHashesSeccion recalcula los hashes SHA-256 por sección (OrigSHA256, DefsSHA256, VersionsSHA256).
func (p *ProyectoBinols) RecalcularHashesSeccion() error {
	if p == nil {
		return fmt.Errorf("proyecto nulo")
	}
	if len(p.OrigBytes) > 0 {
		p.OrigSHA256 = sha256HexBytes(p.OrigBytes)
	}
	if p.Ecu != nil {
		h, err := sha256CanonicalJSON(p.Ecu)
		if err != nil {
			return err
		}
		p.DefsSHA256 = h
	} else {
		p.DefsSHA256 = ""
	}
	hVer, err := sha256CanonicalJSON(p.Versions)
	if err != nil {
		return err
	}
	p.VersionsSHA256 = hVer
	return nil
}

// VerificarIntegridadSecciones comprueba OrigSHA256, DefsSHA256 y VersionsSHA256 cuando están presentes.
func (p *ProyectoBinols) VerificarIntegridadSecciones() error {
	if p == nil {
		return fmt.Errorf("proyecto nulo")
	}
	if p.OrigSHA256 != "" && len(p.OrigBytes) > 0 {
		actual := sha256HexBytes(p.OrigBytes)
		if !strings.EqualFold(actual, p.OrigSHA256) {
			return fmt.Errorf("integridad SHA-256 fallida en sección orig_bytes (esperado %s, actual %s)", p.OrigSHA256, actual)
		}
	}
	if p.DefsSHA256 != "" && p.Ecu != nil {
		actualDefs, err := sha256CanonicalJSON(p.Ecu)
		if err != nil {
			return err
		}
		if !strings.EqualFold(actualDefs, p.DefsSHA256) {
			return fmt.Errorf("integridad SHA-256 fallida en sección ecu (esperado %s, actual %s)", p.DefsSHA256, actualDefs)
		}
	}
	if p.VersionsSHA256 != "" && len(p.Versions) > 0 {
		actualVers, err := sha256CanonicalJSON(p.Versions)
		if err != nil {
			return err
		}
		if !strings.EqualFold(actualVers, p.VersionsSHA256) {
			return fmt.Errorf("integridad SHA-256 fallida en sección versions (esperado %s, actual %s)", p.VersionsSHA256, actualVers)
		}
	}
	return nil
}

// CalcularByteRunDeltas calcula los bloques contiguos donde mod difiere de orig.
func CalcularByteRunDeltas(orig, mod []byte, base uint64) ([]ByteRunDelta, int) {
	n := len(orig)
	if len(mod) < n {
		n = len(mod)
	}
	var deltas []ByteRunDelta
	totalDiff := 0
	i := 0
	for i < n {
		if orig[i] == mod[i] {
			i++
			continue
		}
		start := i
		for i < n && orig[i] != mod[i] {
			i++
		}
		run := append([]byte(nil), mod[start:i]...)
		deltas = append(deltas, ByteRunDelta{
			Addr: base + uint64(start),
			Data: run,
		})
		totalDiff += len(run)
	}
	return deltas, totalDiff
}

// AplicarByteRunDeltas reconstruye una imagen completa aplicando deltas sobre orig.
func AplicarByteRunDeltas(orig []byte, base uint64, deltas []ByteRunDelta) []byte {
	out := append([]byte(nil), orig...)
	for _, d := range deltas {
		if d.Addr < base || len(d.Data) == 0 {
			continue
		}
		rel := int(d.Addr - base)
		if rel < 0 || rel >= len(out) {
			continue
		}
		end := rel + len(d.Data)
		if end > len(out) {
			end = len(out)
		}
		copy(out[rel:end], d.Data[:end-rel])
	}
	return out
}

// NuevoProyectoBinols crea un proyecto .bproj v2 con versión 0 ("Original").
func NuevoProyectoBinols(name, binName, defName string, orig []byte, base uint64, ecu *Ecu) *ProyectoBinols {
	now := time.Now().UTC().Format(time.RFC3339)
	if strings.TrimSpace(name) == "" {
		name = "Binols Project"
	}
	origCopy := append([]byte(nil), orig...)
	p := &ProyectoBinols{
		FormatVersion: BProjFormatVersion,
		Name:          name,
		CreatedAt:     now,
		UpdatedAt:     now,
		SourceBinName: binName,
		SourceDefName: defName,
		BaseAddr:      base,
		OrigSHA256:    sha256HexBytes(origCopy),
		OrigBytes:     origCopy,
		Ecu:           ecu,
		ActiveVersion: 0,
		Versions: []ProyectoVersion{
			{
				ID:        "v0",
				Name:      "Original",
				CreatedAt: now,
				DiffCount: 0,
			},
		},
	}
	_ = p.RecalcularHashesSeccion()
	return p
}

func (p *ProyectoBinols) nextVersionID() string {
	maxN := len(p.Versions)
	for _, v := range p.Versions {
		var n int
		if _, err := fmt.Sscanf(v.ID, "v%d", &n); err == nil && n >= maxN {
			maxN = n + 1
		}
	}
	return fmt.Sprintf("v%d", maxN)
}

// AgregarVersion registra una nueva versión calculando automáticamente sus deltas respecto al Original.
func (p *ProyectoBinols) AgregarVersion(name, notes string, mod []byte) int {
	if p == nil {
		return -1
	}
	parentID := ""
	if p.ActiveVersion >= 0 && p.ActiveVersion < len(p.Versions) {
		parentID = p.Versions[p.ActiveVersion].ID
	}
	return p.agregarVersionInterna(name, notes, parentID, false, mod)
}

// CrearRama crea una nueva rama rápida por deltas derivada de parentIdx (o de la versión activa).
func (p *ProyectoBinols) CrearRama(name, notes string, parentIdx int, mod []byte) int {
	if p == nil {
		return -1
	}
	parentID := "v0"
	if parentIdx >= 0 && parentIdx < len(p.Versions) {
		parentID = p.Versions[parentIdx].ID
	} else if p.ActiveVersion >= 0 && p.ActiveVersion < len(p.Versions) {
		parentID = p.Versions[p.ActiveVersion].ID
	}
	if strings.TrimSpace(name) == "" {
		name = fmt.Sprintf("Branch %d", len(p.Versions))
	}
	return p.agregarVersionInterna(name, notes, parentID, true, mod)
}

func (p *ProyectoBinols) agregarVersionInterna(name, notes, parentID string, isBranch bool, mod []byte) int {
	now := time.Now().UTC().Format(time.RFC3339)
	idx := len(p.Versions)
	if strings.TrimSpace(name) == "" {
		name = fmt.Sprintf("Stage v%d", idx)
	}
	deltas, diffCnt := CalcularByteRunDeltas(p.OrigBytes, mod, p.BaseAddr)
	p.Versions = append(p.Versions, ProyectoVersion{
		ID:        p.nextVersionID(),
		Name:      name,
		ParentID:  parentID,
		IsBranch:  isBranch,
		CreatedAt: now,
		Notes:     notes,
		DiffCount: diffCnt,
		Deltas:    deltas,
	})
	p.ActiveVersion = idx
	p.UpdatedAt = now
	return idx
}

// RenombrarVersion actualiza el nombre y notas de una versión o rama existente (excepto Original v0 si nombre vacío).
func (p *ProyectoBinols) RenombrarVersion(idx int, newName, newNotes string) bool {
	if p == nil || idx < 0 || idx >= len(p.Versions) {
		return false
	}
	newName = strings.TrimSpace(newName)
	if newName == "" {
		return false
	}
	if idx == 0 {
		p.Versions[0].Notes = newNotes
		return true
	}
	p.Versions[idx].Name = newName
	p.Versions[idx].Notes = newNotes
	p.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	return true
}

// EliminarVersion elimina una rama/versión por índice (protegiendo siempre la versión 0 Original).
func (p *ProyectoBinols) EliminarVersion(idx int) error {
	if p == nil {
		return fmt.Errorf("proyecto nulo")
	}
	if idx <= 0 || idx >= len(p.Versions) {
		return fmt.Errorf("no se puede eliminar la versión base Original o índice fuera de rango (%d)", idx)
	}
	p.Versions = append(p.Versions[:idx], p.Versions[idx+1:]...)
	if p.ActiveVersion == idx {
		p.ActiveVersion = idx - 1
	} else if p.ActiveVersion > idx {
		p.ActiveVersion--
	}
	if p.ActiveVersion < 0 {
		p.ActiveVersion = 0
	}
	p.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	return nil
}

// CompararVersiones devuelve los bloques ByteRunDelta donde la versión idxB difiere de idxA.
func (p *ProyectoBinols) CompararVersiones(idxA, idxB int) ([]ByteRunDelta, int, error) {
	imgA, err := p.ReconstruirVersion(idxA)
	if err != nil {
		return nil, 0, err
	}
	imgB, err := p.ReconstruirVersion(idxB)
	if err != nil {
		return nil, 0, err
	}
	deltas, diffCnt := CalcularByteRunDeltas(imgA, imgB, p.BaseAddr)
	return deltas, diffCnt, nil
}

// FusionarRamaEnActiva aplica los cambios de la rama srcIdx (respecto a su padre o al Original)
// sobre la imagen actual de la versión activa, devolviendo la nueva imagen fusionada y el nº de bytes aplicados.
func (p *ProyectoBinols) FusionarRamaEnActiva(srcIdx int, currentActiveBytes []byte) ([]byte, int, error) {
	if p == nil {
		return nil, 0, fmt.Errorf("proyecto nulo")
	}
	srcImg, err := p.ReconstruirVersion(srcIdx)
	if err != nil {
		return nil, 0, err
	}
	baseRef := p.OrigBytes
	parentID := p.Versions[srcIdx].ParentID
	if parentID != "" {
		for i, v := range p.Versions {
			if v.ID == parentID {
				if pImg, errP := p.ReconstruirVersion(i); errP == nil {
					baseRef = pImg
				}
				break
			}
		}
	}
	dst := append([]byte(nil), currentActiveBytes...)
	if len(dst) == 0 {
		cur, errC := p.ReconstruirVersion(p.ActiveVersion)
		if errC != nil {
			return nil, 0, errC
		}
		dst = cur
	}
	n := len(dst)
	if len(srcImg) < n {
		n = len(srcImg)
	}
	if len(baseRef) < n {
		n = len(baseRef)
	}
	applied := 0
	for i := 0; i < n; i++ {
		if srcImg[i] != baseRef[i] && dst[i] != srcImg[i] {
			dst[i] = srcImg[i]
			applied++
		}
	}
	return dst, applied, nil
}

// ActualizarVersionActual sincroniza los deltas de la versión activa con mod
// (si la versión activa es 0 "Original" y hay cambios, crea una nueva versión v1).
func (p *ProyectoBinols) ActualizarVersionActual(mod []byte) int {
	if p == nil {
		return -1
	}
	deltas, diffCnt := CalcularByteRunDeltas(p.OrigBytes, mod, p.BaseAddr)
	if p.ActiveVersion <= 0 {
		if diffCnt == 0 {
			return 0
		}
		return p.AgregarVersion("Modified v1", "", mod)
	}
	if p.ActiveVersion >= len(p.Versions) {
		p.ActiveVersion = len(p.Versions) - 1
	}
	p.Versions[p.ActiveVersion].Deltas = deltas
	p.Versions[p.ActiveVersion].DiffCount = diffCnt
	p.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	return p.ActiveVersion
}

// ReconstruirVersion devuelve los bytes completos de la versión idx.
func (p *ProyectoBinols) ReconstruirVersion(idx int) ([]byte, error) {
	if p == nil || len(p.OrigBytes) == 0 {
		return nil, fmt.Errorf("proyecto sin imagen original")
	}
	if idx < 0 || idx >= len(p.Versions) {
		return nil, fmt.Errorf("índice de versión inválido: %d", idx)
	}
	if idx == 0 || len(p.Versions[idx].Deltas) == 0 {
		return append([]byte(nil), p.OrigBytes...), nil
	}
	return AplicarByteRunDeltas(p.OrigBytes, p.BaseAddr, p.Versions[idx].Deltas), nil
}

// ClonarRapido crea una copia independiente de ProyectoBinols apta para serializar en goroutine de autosave.
func (p *ProyectoBinols) ClonarRapido() *ProyectoBinols {
	if p == nil {
		return nil
	}
	raw, err := json.Marshal(p)
	if err != nil {
		return nil
	}
	var cp ProyectoBinols
	if err := json.Unmarshal(raw, &cp); err != nil {
		return nil
	}
	return &cp
}

// GuardarProyectoBProj serializa el proyecto en JSON v2 comprimido con gzip de forma atómica.
func GuardarProyectoBProj(ruta string, p *ProyectoBinols) error {
	if p == nil {
		return fmt.Errorf("proyecto nulo")
	}
	if p.FormatVersion < BProjFormatVersion {
		p.FormatVersion = BProjFormatVersion
	}
	p.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	if err := p.RecalcularHashesSeccion(); err != nil {
		return fmt.Errorf("error calculando hashes de sección: %w", err)
	}
	rawJSON, err := json.Marshal(p)
	if err != nil {
		return fmt.Errorf("error serializando proyecto: %w", err)
	}
	var buf bytes.Buffer
	gz, err := gzip.NewWriterLevel(&buf, gzip.DefaultCompression)
	if err != nil {
		return err
	}
	if _, err := gz.Write(rawJSON); err != nil {
		_ = gz.Close()
		return err
	}
	if err := gz.Close(); err != nil {
		return err
	}
	if dir := filepath.Dir(ruta); dir != "" && dir != "." {
		_ = os.MkdirAll(dir, 0755)
	}
	tmp := ruta + ".binols.tmp"
	if err := os.WriteFile(tmp, buf.Bytes(), 0644); err != nil {
		return err
	}
	if err := os.Rename(tmp, ruta); err != nil {
		_ = os.Remove(ruta)
		if err2 := os.Rename(tmp, ruta); err2 != nil {
			_ = os.Remove(tmp)
			return err2
		}
	}
	return nil
}

// CargarProyectoBProj lee un proyecto .bproj v1 o v2 (gzip o JSON plano) con límite anti-bomba,
// preservación de UnknownBlocks y verificación SHA-256 por sección.
func CargarProyectoBProj(ruta string) (*ProyectoBinols, error) {
	data, err := os.ReadFile(ruta)
	if err != nil {
		return nil, err
	}
	if len(data) == 0 {
		return nil, fmt.Errorf("archivo .bproj vacío")
	}
	var rawJSON []byte
	if len(data) >= 2 && data[0] == 0x1F && data[1] == 0x8B {
		gr, err := gzip.NewReader(bytes.NewReader(data))
		if err != nil {
			return nil, fmt.Errorf("error descomprimiendo .bproj: %w", err)
		}
		defer gr.Close()
		lr := io.LimitReader(gr, maxBProjBytes+1)
		rawJSON, err = io.ReadAll(lr)
		if err != nil {
			return nil, fmt.Errorf("error leyendo .bproj comprimido: %w", err)
		}
		if len(rawJSON) > maxBProjBytes {
			return nil, fmt.Errorf("archivo .bproj excede límite de seguridad (%d MiB)", maxBProjBytes/(1024*1024))
		}
	} else {
		if len(data) > maxBProjBytes {
			return nil, fmt.Errorf("archivo .bproj excede límite de seguridad")
		}
		rawJSON = data
	}
	var p ProyectoBinols
	if err := json.Unmarshal(rawJSON, &p); err != nil {
		return nil, fmt.Errorf("formato .bproj inválido: %w", err)
	}
	if p.FormatVersion <= 0 {
		p.FormatVersion = BProjFormatVersionV1
	}
	if err := p.VerificarIntegridadSecciones(); err != nil {
		return nil, err
	}
	if len(p.Versions) == 0 {
		p.Versions = []ProyectoVersion{{ID: "v0", Name: "Original", CreatedAt: p.CreatedAt}}
	}
	if p.ActiveVersion < 0 || p.ActiveVersion >= len(p.Versions) {
		p.ActiveVersion = 0
	}
	return &p, nil
}

// --- Autosave asíncrono con debounce de 1.5 s y recuperación ante cierre abrupto ---

// AutosaveRecoveryInfo describe un archivo .bproj.autosave recuperable detectado al abrir o iniciar.
type AutosaveRecoveryInfo struct {
	AutosavePath string
	TargetPath   string
	ProjectName  string
	ActiveBranch string
	UpdatedAt    string
	DiffBytes    int
	ModTime      time.Time
}

// DirectorioAutosaveDefecto devuelve la carpeta local donde se guardan los autosaves de binarios aún sin .bproj.
func DirectorioAutosaveDefecto() string {
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		base = os.TempDir()
	}
	return filepath.Join(base, "binols", "autosave")
}

// RutaAutosaveProyecto calcula la ruta determinista del sidecar .autosave para un .bproj o sesión .bin.
func RutaAutosaveProyecto(projPath, binPath string) string {
	if strings.TrimSpace(projPath) != "" {
		if strings.HasSuffix(strings.ToLower(projPath), ".autosave") {
			return projPath
		}
		return projPath + ".autosave"
	}
	key := strings.TrimSpace(binPath)
	if key == "" {
		key = "unsaved_session"
	}
	base := filepath.Base(key)
	var clean strings.Builder
	for _, r := range base {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-' {
			clean.WriteRune(r)
		} else {
			clean.WriteByte('_')
		}
	}
	prefix := clean.String()
	if len(prefix) > 32 {
		prefix = prefix[:32]
	}
	h := sha256HexBytes([]byte(strings.ToLower(key)))[:10]
	return filepath.Join(DirectorioAutosaveDefecto(), fmt.Sprintf("%s_%s.bproj.autosave", prefix, h))
}

// LimpiarAutosaveProyecto elimina el archivo .bproj.autosave asociado tras un guardado explícito o cierre limpio.
func LimpiarAutosaveProyecto(projPath, binPath string) {
	p := RutaAutosaveProyecto(projPath, binPath)
	if p != "" {
		_ = os.Remove(p)
	}
}

// LimpiarAutosaveRutaDirecta elimina directamente un archivo .bproj.autosave descartado por el usuario.
func LimpiarAutosaveRutaDirecta(autosavePath string) error {
	if strings.TrimSpace(autosavePath) == "" {
		return nil
	}
	return os.Remove(autosavePath)
}

// DetectarAutosaveRecuperable verifica si existe un .autosave válido y más reciente que projPath (o huérfano en autosaveDir).
func DetectarAutosaveRecuperable(projPath, binPath, autosaveDir string) (*AutosaveRecoveryInfo, bool) {
	var candidates []string
	if strings.TrimSpace(projPath) != "" || strings.TrimSpace(binPath) != "" {
		candidates = append(candidates, RutaAutosaveProyecto(projPath, binPath))
	}
	if autosaveDir == "" {
		autosaveDir = DirectorioAutosaveDefecto()
	}
	if entries, err := os.ReadDir(autosaveDir); err == nil {
		type fiEntry struct {
			path string
			mod  time.Time
		}
		var list []fiEntry
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(strings.ToLower(e.Name()), ".bproj.autosave") {
				continue
			}
			if info, errI := e.Info(); errI == nil {
				list = append(list, fiEntry{path: filepath.Join(autosaveDir, e.Name()), mod: info.ModTime()})
			}
		}
		sort.Slice(list, func(i, j int) bool { return list[i].mod.After(list[j].mod) })
		for _, it := range list {
			candidates = append(candidates, it.path)
		}
	}

	for _, cand := range candidates {
		st, err := os.Stat(cand)
		if err != nil || st.IsDir() || st.Size() == 0 {
			continue
		}
		target := strings.TrimSuffix(cand, ".autosave")
		if strings.TrimSpace(projPath) != "" && strings.EqualFold(cand, projPath+".autosave") {
			if pst, errP := os.Stat(projPath); errP == nil && !st.ModTime().After(pst.ModTime()) {
				continue
			}
			target = projPath
		}
		proy, err := CargarProyectoBProj(cand)
		if err != nil {
			continue
		}
		branchName := "Original"
		diffBytes := 0
		if proy.ActiveVersion >= 0 && proy.ActiveVersion < len(proy.Versions) {
			branchName = proy.Versions[proy.ActiveVersion].Name
			diffBytes = proy.Versions[proy.ActiveVersion].DiffCount
		}
		return &AutosaveRecoveryInfo{
			AutosavePath: cand,
			TargetPath:   target,
			ProjectName:  proy.Name,
			ActiveBranch: branchName,
			UpdatedAt:    proy.UpdatedAt,
			DiffBytes:    diffBytes,
			ModTime:      st.ModTime(),
		}, true
	}
	return nil, false
}

// AutosaveDebouncer gestiona el volcado asíncrono con debounce (1.5 s por defecto) sin bloquear la UI.
type AutosaveDebouncer struct {
	mu       sync.Mutex
	delay    time.Duration
	gen      uint64
	timer    *time.Timer
	pending  *ProyectoBinols
	destPath string
	lastErr  error
	savedCnt uint64
}

// NuevoAutosaveDebouncer crea un gestor de autosave con el retardo indicado (si <=0 usa 1.5 s).
func NuevoAutosaveDebouncer(delay time.Duration) *AutosaveDebouncer {
	if delay <= 0 {
		delay = DefaultAutosaveDelay
	}
	return &AutosaveDebouncer{delay: delay}
}

// Schedule encola un snapshot para guardarse tras el período de inactividad (debounce).
func (a *AutosaveDebouncer) Schedule(destPath string, snapshot *ProyectoBinols) {
	if a == nil || snapshot == nil || strings.TrimSpace(destPath) == "" {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.gen++
	curGen := a.gen
	a.pending = snapshot
	a.destPath = destPath
	if a.timer != nil {
		a.timer.Stop()
	}
	a.timer = time.AfterFunc(a.delay, func() {
		a.flushGen(curGen)
	})
}

func (a *AutosaveDebouncer) flushGen(expectedGen uint64) {
	a.mu.Lock()
	if a.gen != expectedGen || a.pending == nil || a.destPath == "" {
		a.mu.Unlock()
		return
	}
	snap := a.pending
	dst := a.destPath
	a.pending = nil
	a.mu.Unlock()

	err := GuardarProyectoBProj(dst, snap)

	a.mu.Lock()
	a.lastErr = err
	if err == nil {
		a.savedCnt++
	}
	a.mu.Unlock()
}

// Cancel detiene cualquier autosave pendiente sin escribir a disco.
func (a *AutosaveDebouncer) Cancel() {
	if a == nil {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.gen++
	a.pending = nil
	if a.timer != nil {
		a.timer.Stop()
		a.timer = nil
	}
}

// Stats devuelve el número de autosaves completados y el último error registrado.
func (a *AutosaveDebouncer) Stats() (uint64, error) {
	if a == nil {
		return 0, nil
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.savedCnt, a.lastErr
}
