// Portable Differential Patch & Patch Pack engine (.bpatch + clean-room .rxpatch/.rxpack)
// for Binols 7.2.2:
//   - Binary-Exact mode: contiguous ByteRunDelta entries with pre-image conflict verification.
//   - Portable Map mode: physical-unit per-cell deltas + content fingerprint so tunes transfer
//     cleanly across shifted software revisions of the same ECU family.
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package binols

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"
)

const BPatchFormatVersion = 1

// PatchBinaryChunk representa un bloque binario exacto (antes -> después) en una dirección.
type PatchBinaryChunk struct {
	Addr      uint64 `json:"addr"`
	BeforeHex string `json:"before_hex,omitempty"`
	AfterHex  string `json:"after_hex"`
}

// PatchMapDelta representa la calibración portable de un mapa en unidades físicas.
type PatchMapDelta struct {
	MapName       string    `json:"map_name"`
	AddrHint      uint64    `json:"addr_hint,omitempty"`
	Rows          int       `json:"rows"`
	Cols          int       `json:"cols"`
	Unit          string    `json:"unit,omitempty"`
	Mode          string    `json:"mode"` // "delta_phys" | "abs_phys"
	DeltaPhys     []float64 `json:"delta_phys,omitempty"`
	TargetPhys    []float64 `json:"target_phys,omitempty"`
	ModifiedCells int       `json:"modified_cells"`
	MaxAbsDelta   float64   `json:"max_abs_delta,omitempty"`
}

// BinolsPatch es el contenedor JSON portable (.bpatch) compatible con paquetes multiparche.
type BinolsPatch struct {
	FormatVersion int                `json:"format_version"`
	Type          string             `json:"type"` // "bpatch"
	Mode          string             `json:"mode"` // "portable" | "binary" | "hybrid"
	Name          string             `json:"name"`
	Description   string             `json:"description,omitempty"`
	Author        string             `json:"author,omitempty"`
	Vehicle       string             `json:"vehicle,omitempty"`
	EcuType       string             `json:"ecu_type,omitempty"`
	OrigSHA256    string             `json:"orig_sha256,omitempty"`
	CreatedAt     string             `json:"created_at"`
	MapDeltas     []PatchMapDelta    `json:"map_deltas,omitempty"`
	BinaryChunks  []PatchBinaryChunk `json:"binary_chunks,omitempty"`
}

// BinolsPatchPack agrupa múltiples parches portables en un solo archivo (.bpack.json / .rxpack).
type BinolsPatchPack struct {
	FormatVersion int           `json:"format_version"`
	Name          string        `json:"name"`
	Description   string        `json:"description,omitempty"`
	Author        string        `json:"author,omitempty"`
	Patches       []BinolsPatch `json:"patches"`
}

// PatchPreviewRow resume cada mapa o bloque binario que se alterará al aplicar un parche.
type PatchPreviewRow struct {
	Item     string
	Addr     uint64
	Before   string
	After    string
	Delta    string
	Conflict bool
}

// PatchPreview resume el impacto real antes de confirmar con RiskyChangeDialog.
type PatchPreview struct {
	PatchName   string
	Mode        string
	MapsMatched int
	MapsMissing int
	BytesChange int
	Conflicts   int
	Rows        []PatchPreviewRow
}

func leerValorFisicoCelda(img *MemoryImage, ecu *Ecu, c *Characteristic, addr uint64) (float64, bool) {
	sz := c.Format.Tamano()
	if sz <= 0 {
		sz = 1
	}
	v, err := LeerValor(img, addr, c.Format, c.ByteOrder, sz)
	if err != nil {
		return 0, false
	}
	var raw float64
	if v.Kind == ValorReal {
		raw = v.Real
	} else {
		raw = float64(v.Entero)
	}
	if ecu != nil {
		if cm, ok := ecu.CompuMethods[c.Conversion]; ok {
			if c.Reciprocal && math.Abs(raw) > 1e-12 && cm.TieneLinear {
				return cm.CoeffsLinear[0]/raw + cm.CoeffsLinear[1], true
			}
			if cm.TieneLinear {
				return raw*cm.CoeffsLinear[0] + cm.CoeffsLinear[1], true
			}
		}
	}
	if phys, ok := ValorFisico(raw, c.Conversion); ok {
		return phys, true
	}
	return raw, true
}

func escribirValorFisicoCelda(img *MemoryImage, ecu *Ecu, c *Characteristic, addr uint64, phys float64) error {
	raw := phys
	if ecu != nil {
		if cm, ok := ecu.CompuMethods[c.Conversion]; ok {
			if c.Reciprocal && cm.TieneLinear {
				den := phys - cm.CoeffsLinear[1]
				if math.Abs(den) > 1e-12 {
					raw = cm.CoeffsLinear[0] / den
				}
			} else if cm.TieneLinear && math.Abs(cm.CoeffsLinear[0]) > 1e-12 {
				raw = (phys - cm.CoeffsLinear[1]) / cm.CoeffsLinear[0]
			}
		}
	}
	return EscribirValorReal(img, addr, c.Format, c.ByteOrder, raw)
}

func dimsDeMapa(c *Characteristic) (int, int) {
	if c == nil || len(c.Dims) == 0 {
		return 1, 1
	}
	if len(c.Dims) == 1 {
		if c.Dims[0] > 0 {
			return 1, c.Dims[0]
		}
		return 1, 1
	}
	r, col := c.Dims[0], c.Dims[1]
	if r < 1 {
		r = 1
	}
	if col < 1 {
		col = 1
	}
	return r, col
}

func addrCeldaEnMapa(base uint64, c *Characteristic, r, col, cols int) uint64 {
	sz := c.Format.Tamano()
	if sz <= 0 {
		sz = 1
	}
	stride := sz + c.SkipBytes
	rowStride := cols*stride + c.RowSkipBytes
	return base + uint64(r*rowStride+col*stride)
}

// GenerarParcheDesdeDiff construye un parche .bpatch en modo "portable", "binary" o "hybrid".
func GenerarParcheDesdeDiff(orig, mod []byte, base uint64, ecu *Ecu, mode, name, desc, author, vehicle, ecuType string) *BinolsPatch {
	mode = strings.ToLower(strings.TrimSpace(mode))
	if mode != "portable" && mode != "binary" && mode != "hybrid" {
		if ecu != nil && len(ecu.Caracteristicas) > 0 {
			mode = "portable"
		} else {
			mode = "binary"
		}
	}
	if strings.TrimSpace(name) == "" {
		name = "Binols Patch"
	}
	patch := &BinolsPatch{
		FormatVersion: BPatchFormatVersion,
		Type:          "bpatch",
		Mode:          mode,
		Name:          name,
		Description:   desc,
		Author:        author,
		Vehicle:       vehicle,
		EcuType:       ecuType,
		OrigSHA256:    sha256HexBytes(orig),
		CreatedAt:     time.Now().UTC().Format(time.RFC3339),
	}

	// 1. Deltas portables por mapa (en unidades físicas)
	if (mode == "portable" || mode == "hybrid") && ecu != nil && len(orig) > 0 && len(mod) > 0 {
		imgOrig := &MemoryImage{Segmentos: []Segmento{{Inicio: base, Bytes: orig}}}
		imgMod := &MemoryImage{Segmentos: []Segmento{{Inicio: base, Bytes: mod}}}
		for i := range ecu.Caracteristicas {
			c := &ecu.Caracteristicas[i]
			if c.Address == nil || c.Nombre == "" {
				continue
			}
			off, ok := ecu.ResolverDireccion(imgOrig, *c.Address)
			if !ok {
				continue
			}
			rows, cols := dimsDeMapa(c)
			total := rows * cols
			if total <= 0 || total > 65536 {
				continue
			}
			deltas := make([]float64, total)
			modCnt := 0
			maxAbs := 0.0
			for r := 0; r < rows; r++ {
				for col := 0; col < cols; col++ {
					a := addrCeldaEnMapa(off, c, r, col, cols)
					vO, okO := leerValorFisicoCelda(imgOrig, ecu, c, a)
					vM, okM := leerValorFisicoCelda(imgMod, ecu, c, a)
					if !okO || !okM {
						continue
					}
					d := vM - vO
					if math.Abs(d) > 1e-6 {
						deltas[r*cols+col] = d
						modCnt++
						if math.Abs(d) > maxAbs {
							maxAbs = math.Abs(d)
						}
					}
				}
			}
			if modCnt > 0 {
				patch.MapDeltas = append(patch.MapDeltas, PatchMapDelta{
					MapName:       c.Nombre,
					AddrHint:      off,
					Rows:          rows,
					Cols:          cols,
					Unit:          c.Unit,
					Mode:          "delta_phys",
					DeltaPhys:     deltas,
					ModifiedCells: modCnt,
					MaxAbsDelta:   maxAbs,
				})
			}
		}
	}

	// 2. Chunks binarios exactos (si modo binary, hybrid, o si portable no capturó mapas definidos)
	if mode == "binary" || mode == "hybrid" || len(patch.MapDeltas) == 0 {
		runs, _ := CalcularByteRunDeltas(orig, mod, base)
		for _, r := range runs {
			rel := int(r.Addr - base)
			var bef []byte
			if rel >= 0 && rel+len(r.Data) <= len(orig) {
				bef = orig[rel : rel+len(r.Data)]
			}
			patch.BinaryChunks = append(patch.BinaryChunks, PatchBinaryChunk{
				Addr:      r.Addr,
				BeforeHex: strings.ToUpper(hex.EncodeToString(bef)),
				AfterHex:  strings.ToUpper(hex.EncodeToString(r.Data)),
			})
		}
	}
	return patch
}

// ParsearParchesPortables lee archivos .bpatch, paquetes .rxpack, parches estilo .rxpatch
// y el formato legacy binols_patch JSON en una lista uniforme de parches.
func ParsearParchesPortables(raw []byte) ([]*BinolsPatch, error) {
	if len(raw) == 0 {
		return nil, fmt.Errorf("archivo de parche vacío")
	}
	// 1) Intentar paquete multiparche (.rxpack / BinolsPatchPack)
	var pack BinolsPatchPack
	if err := json.Unmarshal(raw, &pack); err == nil && len(pack.Patches) > 0 {
		out := make([]*BinolsPatch, 0, len(pack.Patches))
		for i := range pack.Patches {
			cp := pack.Patches[i]
			if cp.Mode == "" {
				if len(cp.MapDeltas) > 0 {
					cp.Mode = "portable"
				} else {
					cp.Mode = "binary"
				}
			}
			out = append(out, &cp)
		}
		return out, nil
	}

	// 2) Intentar BinolsPatch directo (.bpatch)
	var bp BinolsPatch
	if err := json.Unmarshal(raw, &bp); err == nil && (len(bp.MapDeltas) > 0 || len(bp.BinaryChunks) > 0) {
		if bp.Mode == "" {
			if len(bp.MapDeltas) > 0 {
				bp.Mode = "portable"
			} else {
				bp.Mode = "binary"
			}
		}
		return []*BinolsPatch{&bp}, nil
	}

	// 3) Compatibilidad clean-room con JSON de parches binarios/mapas externos (.rxpatch / legacy binols_patch)
	var generic map[string]any
	if err := json.Unmarshal(raw, &generic); err != nil {
		return nil, fmt.Errorf("JSON de parche inválido: %w", err)
	}
	out := &BinolsPatch{
		FormatVersion: BPatchFormatVersion,
		Type:          "bpatch",
		Mode:          "binary",
		Name:          "Imported Patch",
		CreatedAt:     time.Now().UTC().Format(time.RFC3339),
	}
	if s, ok := generic["name"].(string); ok && s != "" {
		out.Name = s
	} else if s, ok := generic["title"].(string); ok && s != "" {
		out.Name = s
	}
	if s, ok := generic["description"].(string); ok {
		out.Description = s
	}
	if s, ok := generic["author"].(string); ok {
		out.Author = s
	}
	// Soportar arrays "changes", "diffs", "hunks", "blocks"
	for _, key := range []string{"changes", "diffs", "hunks", "blocks", "patches"} {
		arr, ok := generic[key].([]any)
		if !ok {
			continue
		}
		for _, el := range arr {
			m, okM := el.(map[string]any)
			if !okM {
				continue
			}
			var addr uint64
			if v, okA := m["addr"].(float64); okA {
				addr = uint64(v)
			} else if v, okA := m["address"].(float64); okA {
				addr = uint64(v)
			} else if s, okA := m["addr"].(string); okA {
				addr = parseHexUint64Flex(s)
			} else if s, okA := m["address"].(string); okA {
				addr = parseHexUint64Flex(s)
			}
			afterHex := ""
			for _, ak := range []string{"after_hex", "after", "mod", "new", "data", "bytes"} {
				if s, okS := m[ak].(string); okS && s != "" {
					afterHex = s
					break
				}
			}
			beforeHex := ""
			for _, bk := range []string{"before_hex", "before", "orig", "old"} {
				if s, okS := m[bk].(string); okS && s != "" {
					beforeHex = s
					break
				}
			}
			if afterHex != "" {
				out.BinaryChunks = append(out.BinaryChunks, PatchBinaryChunk{
					Addr:      addr,
					BeforeHex: beforeHex,
					AfterHex:  afterHex,
				})
			}
		}
	}
	if len(out.BinaryChunks) == 0 && len(out.MapDeltas) == 0 {
		return nil, fmt.Errorf("no se encontraron cambios de mapa ni bloques binarios en el parche")
	}
	return []*BinolsPatch{out}, nil
}

func buscarMapaEnEcuPorNombre(ecu *Ecu, name string) *Characteristic {
	if ecu == nil {
		return nil
	}
	for i := range ecu.Caracteristicas {
		if strings.EqualFold(ecu.Caracteristicas[i].Nombre, name) {
			return &ecu.Caracteristicas[i]
		}
	}
	normTarget := NormalizarFiltroDifuso(name)
	for i := range ecu.Caracteristicas {
		if NormalizarFiltroDifuso(ecu.Caracteristicas[i].Nombre) == normTarget {
			return &ecu.Caracteristicas[i]
		}
	}
	return nil
}

// PrevisualizarParche calcula el resumen de impacto (mapas, bytes, conflictos) antes de aplicar el parche.
func PrevisualizarParche(patch *BinolsPatch, img *MemoryImage, ecu *Ecu) PatchPreview {
	prev := PatchPreview{
		PatchName: patch.Name,
		Mode:      patch.Mode,
	}
	if patch == nil || img == nil {
		return prev
	}
	if len(patch.MapDeltas) > 0 && ecu != nil {
		for _, md := range patch.MapDeltas {
			c := buscarMapaEnEcuPorNombre(ecu, md.MapName)
			if c == nil || c.Address == nil {
				prev.MapsMissing++
				prev.Rows = append(prev.Rows, PatchPreviewRow{
					Item:     md.MapName + " [MISSING]",
					Addr:     md.AddrHint,
					Before:   "—",
					After:    "—",
					Delta:    fmt.Sprintf("%d cells", md.ModifiedCells),
					Conflict: true,
				})
				continue
			}
			off, ok := ecu.ResolverDireccion(img, *c.Address)
			if !ok {
				prev.MapsMissing++
				continue
			}
			r, col := dimsDeMapa(c)
			if r != md.Rows || col != md.Cols {
				prev.Conflicts++
				prev.Rows = append(prev.Rows, PatchPreviewRow{
					Item:     md.MapName + " [DIM!]",
					Addr:     off,
					Before:   fmt.Sprintf("%dx%d", r, col),
					After:    fmt.Sprintf("%dx%d", md.Rows, md.Cols),
					Delta:    "mismatch",
					Conflict: true,
				})
				continue
			}
			sz := c.Format.Tamano()
			if sz <= 0 {
				sz = 1
			}
			prev.MapsMatched++
			prev.BytesChange += md.ModifiedCells * sz
			prev.Rows = append(prev.Rows, PatchPreviewRow{
				Item:   md.MapName,
				Addr:   off,
				Before: fmt.Sprintf("%dx%d", r, col),
				After:  fmt.Sprintf("%d cells", md.ModifiedCells),
				Delta:  fmt.Sprintf("max %+.2f %s", md.MaxAbsDelta, md.Unit),
			})
		}
		if prev.MapsMatched > 0 || len(patch.BinaryChunks) == 0 {
			return prev
		}
	}

	for _, ch := range patch.BinaryChunks {
		afterB, errA := parseHexKeyClean(ch.AfterHex)
		if errA != nil || len(afterB) == 0 {
			continue
		}
		curB, errR := img.Read(ch.Addr, len(afterB))
		conflict := false
		if errR == nil && ch.BeforeHex != "" {
			if befB, errB := parseHexKeyClean(ch.BeforeHex); errB == nil && len(befB) == len(curB) {
				for i := range curB {
					if curB[i] != befB[i] {
						conflict = true
						break
					}
				}
			}
		}
		if conflict {
			prev.Conflicts++
		}
		prev.BytesChange += len(afterB)
		prev.Rows = append(prev.Rows, PatchPreviewRow{
			Item:     fmt.Sprintf("Hex (%d B)", len(afterB)),
			Addr:     ch.Addr,
			Before:   FormatearMuestraHex(curB, 4),
			After:    FormatearMuestraHex(afterB, 4),
			Delta:    fmt.Sprintf("%d B", len(afterB)),
			Conflict: conflict,
		})
	}
	return prev
}

// AplicarParcheEnImagen aplica un parche portable (.bpatch/.rxpatch) sobre img y devuelve (mapasAplicados, bytesCambiados, err).
func AplicarParcheEnImagen(patch *BinolsPatch, img *MemoryImage, ecu *Ecu) (int, int, error) {
	if patch == nil || img == nil {
		return 0, 0, fmt.Errorf("parche o imagen binaria nulos")
	}
	mapsApplied := 0
	bytesChanged := 0

	// Preferir aplicación portable por mapa cuando hay MapDeltas y ECU cargado
	if len(patch.MapDeltas) > 0 && ecu != nil {
		for _, md := range patch.MapDeltas {
			c := buscarMapaEnEcuPorNombre(ecu, md.MapName)
			if c == nil || c.Address == nil {
				continue
			}
			off, ok := ecu.ResolverDireccion(img, *c.Address)
			if !ok {
				continue
			}
			rows, cols := dimsDeMapa(c)
			if rows != md.Rows || cols != md.Cols {
				continue
			}
			sz := c.Format.Tamano()
			if sz <= 0 {
				sz = 1
			}
			touched := false
			for r := 0; r < rows; r++ {
				for col := 0; col < cols; col++ {
					idx := r*cols + col
					addr := addrCeldaEnMapa(off, c, r, col, cols)
					if md.Mode == "abs_phys" && idx < len(md.TargetPhys) {
						if err := escribirValorFisicoCelda(img, ecu, c, addr, md.TargetPhys[idx]); err == nil {
							bytesChanged += sz
							touched = true
						}
					} else if idx < len(md.DeltaPhys) && math.Abs(md.DeltaPhys[idx]) > 1e-9 {
						curV, okC := leerValorFisicoCelda(img, ecu, c, addr)
						if !okC {
							continue
						}
						if err := escribirValorFisicoCelda(img, ecu, c, addr, curV+md.DeltaPhys[idx]); err == nil {
							bytesChanged += sz
							touched = true
						}
					}
				}
			}
			if touched {
				mapsApplied++
			}
		}
		if mapsApplied > 0 {
			return mapsApplied, bytesChanged, nil
		}
	}

	// Fallback / modo binario exacto
	for _, ch := range patch.BinaryChunks {
		afterB, err := parseHexKeyClean(ch.AfterHex)
		if err != nil || len(afterB) == 0 {
			continue
		}
		if err := img.Write(ch.Addr, afterB); err != nil {
			return mapsApplied, bytesChanged, fmt.Errorf("error escribiendo parche en 0x%X: %w", ch.Addr, err)
		}
		bytesChanged += len(afterB)
	}
	if bytesChanged == 0 && mapsApplied == 0 {
		return 0, 0, fmt.Errorf("el parche no produjo cambios aplicables sobre esta ROM/ECU")
	}
	return mapsApplied, bytesChanged, nil
}
