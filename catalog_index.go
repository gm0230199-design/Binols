// Local Library / WinOLS Folder Indexer & One-Permutation MinHash TwinFinder (M2)
// for Binols 7.2.2:
//   - Background-safe pure-Go scanner for .bproj, .ols/.olsx, .bin/.hex/.s19 libraries
//   - Compact 128-signature One-Permutation MinHash (~512 B/file) for millisecond Jaccard twin lookup
//   - Incremental JSON index persistence (%APPDATA%\Binols\catalog_index.json)
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package binols

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"hash/fnv"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const (
	MinHashNumBins = 128 // 128 x uint32 = 512 bytes por archivo (~1.5 KB con metadatos)
	maxIndexFileSz = 32 * 1024 * 1024
)

// CatalogProjectEntry almacena la ficha compacta y huella MinHash de un proyecto/binario local.
type CatalogProjectEntry struct {
	Path          string                 `json:"path"`
	Name          string                 `json:"name"`
	Kind          string                 `json:"kind"` // "bproj" | "ols" | "bin"
	SizeBytes     int64                  `json:"size_bytes"`
	ModTimeUnix   int64                  `json:"mod_time_unix"`
	SHA256Short   string                 `json:"sha256_short"`
	ECUFamily     string                 `json:"ecu_family,omitempty"`
	VersionCount  int                    `json:"version_count,omitempty"`
	HasModDeltas  bool                   `json:"has_mod_deltas,omitempty"`
	MinHash       [MinHashNumBins]uint32 `json:"minhash"`
}

// TwinProjectMatch describe un proyecto gemelo hallado en la biblioteca local.
type TwinProjectMatch struct {
	Entry         CatalogProjectEntry `json:"entry"`
	JaccardPct    float64             `json:"jaccard_pct"`
	SameSize      bool                `json:"same_size"`
	SameECUFamily bool                `json:"same_ecu_family"`
}

// LocalCatalogIndex mantiene el índice local persistente de proyectos del taller.
type LocalCatalogIndex struct {
	SchemaVersion int                   `json:"schema_version"`
	UpdatedAt     string                `json:"updated_at"`
	RootDirs      []string              `json:"root_dirs,omitempty"`
	Entries       []CatalogProjectEntry `json:"entries"`
}

// ComputeROMMinHash calcula un sketch One-Permutation MinHash de 128 bins sobre shingles de 16 bytes
// del binario ECU (O(N), ~2 ms para 2 MB, invariante a ediciones locales en mapas).
func ComputeROMMinHash(data []byte) [MinHashNumBins]uint32 {
	var sig [MinHashNumBins]uint32
	for i := range sig {
		sig[i] = math.MaxUint32
	}
	n := len(data)
	if n < 16 {
		if n > 0 {
			h := fnv32aBytes(data)
			for i := range sig {
				sig[i] = h ^ uint32(i*2654435761)
			}
		}
		return sig
	}

	// Paso adaptativo para mantener tiempo <5 ms incluso en ROMs de 8-16 MB
	step := 16
	if n > 2*1024*1024 {
		step = 64
	} else if n > 512*1024 {
		step = 32
	}

	var emptyBins [MinHashNumBins]bool
	for i := range emptyBins {
		emptyBins[i] = true
	}

	for off := 0; off+16 <= n; off += step {
		chunk := data[off : off+16]
		// Ignorar bloques constantes de relleno (0x00 o 0xFF) para que la huella capture código/mapas reales
		if isConstantFill16(chunk) {
			continue
		}
		h := fnv32aBytes(chunk)
		bin := int(h & (MinHashNumBins - 1))
		// Mezcla rápida Murmur3 finalizer para distribuir uniformemente en el bin
		val := mix32(h ^ uint32(off/step))
		if emptyBins[bin] || val < sig[bin] {
			sig[bin] = val
			emptyBins[bin] = false
		}
	}

	// Densificación One-Permutation (Shrivastava 2014): rellenar bins vacíos rotando desde vecino más cercano
	for i := 0; i < MinHashNumBins; i++ {
		if !emptyBins[i] {
			continue
		}
		for d := 1; d < MinHashNumBins; d++ {
			j := (i + d) & (MinHashNumBins - 1)
			if !emptyBins[j] {
				sig[i] = mix32(sig[j] ^ uint32(d*0x9E3779B9))
				break
			}
		}
	}
	return sig
}

// MinHashSimilarityPct estima la similitud Jaccard [0..100%] entre dos sketches MinHash.
func MinHashSimilarityPct(a, b [MinHashNumBins]uint32) float64 {
	matches := 0
	for i := 0; i < MinHashNumBins; i++ {
		if a[i] == b[i] {
			matches++
		}
	}
	return float64(matches) * 100.0 / float64(MinHashNumBins)
}

func isConstantFill16(b []byte) bool {
	first := b[0]
	if first != 0x00 && first != 0xFF {
		return false
	}
	for i := 1; i < len(b); i++ {
		if b[i] != first {
			return false
		}
	}
	return true
}

func fnv32aBytes(b []byte) uint32 {
	h := fnv.New32a()
	_, _ = h.Write(b)
	return h.Sum32()
}

func mix32(x uint32) uint32 {
	x ^= x >> 16
	x *= 0x85EBCA6B
	x ^= x >> 13
	x *= 0xC2B2AE35
	x ^= x >> 16
	return x
}

// DefaultCatalogIndexPath devuelve la ruta persistente del índice de biblioteca local.
func DefaultCatalogIndexPath() string {
	if dir, err := os.UserConfigDir(); err == nil && dir != "" {
		return filepath.Join(dir, "Binols", "catalog_index.json")
	}
	return "catalog_index.json"
}

// LoadCatalogIndex carga el índice desde disco (o devuelve uno vacío si no existe).
func LoadCatalogIndex(path string) *LocalCatalogIndex {
	if path == "" {
		path = DefaultCatalogIndexPath()
	}
	idx := &LocalCatalogIndex{SchemaVersion: 1}
	if b, err := os.ReadFile(path); err == nil && len(b) > 0 {
		_ = json.Unmarshal(b, idx)
	}
	return idx
}

// Save persiste el índice de biblioteca atómicamente.
func (idx *LocalCatalogIndex) Save(path string) error {
	if idx == nil {
		return nil
	}
	if path == "" {
		path = DefaultCatalogIndexPath()
	}
	idx.SchemaVersion = 1
	idx.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	b, err := json.MarshalIndent(idx, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return replaceFileAtomic(tmp, path)
}

// ScanLocalDirectory escanea una carpeta de taller o instalación local de WinOLS (.bproj, .ols, .bin)
// generando/actualizando sus sketches MinHash en Go puro de solo lectura.
func (idx *LocalCatalogIndex) ScanLocalDirectory(ctx context.Context, rootDir string, maxFiles int) (added int, updated int, err error) {
	if idx == nil {
		return 0, 0, nil
	}
	if maxFiles <= 0 {
		maxFiles = 500
	}
	existing := make(map[string]int, len(idx.Entries))
	for i, e := range idx.Entries {
		existing[strings.ToLower(e.Path)] = i
	}

	processed := 0
	walkErr := filepath.WalkDir(rootDir, func(p string, d os.DirEntry, wErr error) error {
		if wErr != nil {
			return nil
		}
		if ctx != nil && ctx.Err() != nil {
			return ctx.Err()
		}
		if d.IsDir() {
			return nil
		}
		if processed >= maxFiles {
			return filepath.SkipAll
		}
		ext := strings.ToLower(filepath.Ext(d.Name()))
		if ext != ".bproj" && ext != ".ols" && ext != ".olsx" && ext != ".bin" {
			return nil
		}
		info, statErr := d.Info()
		if statErr != nil || info.Size() < 1024 || info.Size() > maxIndexFileSz {
			return nil
		}

		key := strings.ToLower(p)
		if oldIdx, ok := existing[key]; ok {
			old := idx.Entries[oldIdx]
			if old.SizeBytes == info.Size() && old.ModTimeUnix == info.ModTime().Unix() {
				processed++
				return nil // sin cambios
			}
		}

		entry, ok := indexSingleProjectFile(p, ext, info)
		if !ok {
			return nil
		}
		if oldIdx, exists := existing[key]; exists {
			idx.Entries[oldIdx] = entry
			updated++
		} else {
			existing[key] = len(idx.Entries)
			idx.Entries = append(idx.Entries, entry)
			added++
		}
		processed++
		return nil
	})
	if walkErr != nil && walkErr != filepath.SkipAll {
		return added, updated, walkErr
	}
	// Registrar rootDir si no estaba
	hasRoot := false
	for _, r := range idx.RootDirs {
		if strings.EqualFold(r, rootDir) {
			hasRoot = true
			break
		}
	}
	if !hasRoot {
		idx.RootDirs = append(idx.RootDirs, rootDir)
	}
	return added, updated, nil
}

func indexSingleProjectFile(path, ext string, info os.FileInfo) (CatalogProjectEntry, bool) {
	entry := CatalogProjectEntry{
		Path:        path,
		Name:        filepath.Base(path),
		SizeBytes:   info.Size(),
		ModTimeUnix: info.ModTime().Unix(),
	}

	var romBytes []byte
	switch ext {
	case ".bproj":
		entry.Kind = "bproj"
		proj, err := CargarProyectoBProj(path)
		if err != nil || proj == nil || len(proj.OrigBytes) == 0 {
			return entry, false
		}
		romBytes = proj.OrigBytes
		entry.ECUFamily = proj.Metadata.EcuType
		entry.VersionCount = len(proj.Versions)
		for _, v := range proj.Versions {
			if len(v.Deltas) > 0 {
				entry.HasModDeltas = true
				break
			}
		}
	case ".ols", ".olsx":
		entry.Kind = "ols"
		raw, err := os.ReadFile(path)
		if err != nil || len(raw) < 1024 {
			return entry, false
		}
		romBytes = raw
	default:
		entry.Kind = "bin"
		raw, err := os.ReadFile(path)
		if err != nil || len(raw) < 1024 {
			return entry, false
		}
		romBytes = raw
	}

	sum := sha256.Sum256(romBytes)
	entry.SHA256Short = hex.EncodeToString(sum[:8])
	if entry.ECUFamily == "" {
		perfil := DetectarPerfilECU(romBytes)
		entry.ECUFamily = perfil.Resumen()
	}
	entry.MinHash = ComputeROMMinHash(romBytes)
	return entry, true
}

// FindTwinProjects encuentra los proyectos gemelos más cercanos a una ROM dada en milisegundos.
func (idx *LocalCatalogIndex) FindTwinProjects(queryROM []byte, queryECUFamily string, minSimPct float64, maxResults int) []TwinProjectMatch {
	if idx == nil || len(idx.Entries) == 0 || len(queryROM) == 0 {
		return nil
	}
	if minSimPct <= 0 {
		minSimPct = 20.0
	}
	if maxResults <= 0 {
		maxResults = 50
	}
	qSig := ComputeROMMinHash(queryROM)
	qSize := int64(len(queryROM))
	qFam := strings.ToLower(strings.TrimSpace(queryECUFamily))

	var out []TwinProjectMatch
	for _, e := range idx.Entries {
		sim := MinHashSimilarityPct(qSig, e.MinHash)
		if sim < minSimPct {
			continue
		}
		sameFam := qFam != "" && strings.EqualFold(strings.TrimSpace(e.ECUFamily), qFam)
		out = append(out, TwinProjectMatch{
			Entry:         e,
			JaccardPct:    math.Round(sim*10) / 10,
			SameSize:      e.SizeBytes == qSize || (e.Kind == "bproj"),
			SameECUFamily: sameFam,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if math.Abs(out[i].JaccardPct-out[j].JaccardPct) > 0.05 {
			return out[i].JaccardPct > out[j].JaccardPct
		}
		return out[i].Entry.Name < out[j].Entry.Name
	})
	if len(out) > maxResults {
		out = out[:maxResults]
	}
	return out
}
