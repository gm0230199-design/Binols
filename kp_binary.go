// Clean-room pure-Go binary WinOLS Map Pack (.kp) parser supporting ALL WinOLS generations:
//   - Series 1xx (v113, v116, v131): inline uncompressed Kennfeld records after 0x11883377
//   - Series 2xx/3xx (v245 hybrid, v292, v329 / WinOLS 2.24): embedded ZIP "intern" map database
//   - Series 5xx (v503, v597 / WinOLS 4): embedded ZIP "intern" with extended map/axis headers
//   - Series 8xx (v839, v855, v859+ / WinOLS 5.8x-5.94+): embedded ZIP "intern" + OLS5 folder tables
//
// Extracts real ROM addresses, dimensions (1x1 scalars, 1D curves, 2D maps, 2D inverse/transposed),
// WinOLS DataOrg (8/16/32/Float32, LoHi/HiLo, Signed), Reciprocal (F/X+O), Factor/Offset, Units,
// X/Y EPROM axis descriptors, Map IDs, and Folder hierarchy — zero external dependencies.
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package binols

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"path/filepath"
	"strconv"
	"strings"
)

var (
	kpMapSectionMagic    = []byte{0x77, 0x33, 0x88, 0x11} // 0x11883377
	kpFolderSectionMagic = []byte{0x11, 0x88, 0x63, 0x98} // 0x98638811
	kpEndSentinel        = []byte{0x33, 0x88, 0x72, 0x98} // 0x98728833
)

const maxKpInternBytes = 64 * 1024 * 1024 // 64 MiB anti-zip-bomb limit

// winolsDataOrgToFormat convierte el enum WinOLS DataOrg + flag Signed al ValueFormat y ByteOrder internos.
// En Binols (model.go): "MSB_FIRST" = Little-Endian (LoHi / Intel), "MSB_LAST" = Big-Endian (HiLo / Motorola).
// En WinOLS (.kp/.ols):
//   1 = eByte (8-bit)
//   2 = eHiLo (16-bit Big-Endian)
//   3 = eLoHi (16-bit Little-Endian)
//   4 = eHiLoHiLo (32-bit Big-Endian)
//   5 = eLoHiLoHi (32-bit Little-Endian)
//   6 = eFloatHiLo (Float32 Big-Endian)
//   7 = eFloatLoHi (Float32 Little-Endian)
func winolsDataOrgToFormat(dataOrg uint32, bpc int, signed bool) (ValueFormat, string) {
	switch dataOrg {
	case 0, 1:
		if signed {
			return FormatSByte, "MSB_FIRST"
		}
		return FormatUByte, "MSB_FIRST"
	case 2:
		if signed {
			return FormatSWord, "MSB_LAST"
		}
		return FormatUWord, "MSB_LAST"
	case 3:
		if signed {
			return FormatSWord, "MSB_FIRST"
		}
		return FormatUWord, "MSB_FIRST"
	case 4:
		if signed {
			return FormatSLong, "MSB_LAST"
		}
		return FormatULong, "MSB_LAST"
	case 5:
		if signed {
			return FormatSLong, "MSB_FIRST"
		}
		return FormatULong, "MSB_FIRST"
	case 6:
		return FormatFloat, "MSB_LAST"
	case 7:
		return FormatFloat, "MSB_FIRST"
	default:
		switch bpc {
		case 1:
			if signed {
				return FormatSByte, "MSB_FIRST"
			}
			return FormatUByte, "MSB_FIRST"
		case 4:
			if signed {
				return FormatSLong, "MSB_FIRST"
			}
			return FormatULong, "MSB_FIRST"
		default:
			if signed {
				return FormatSWord, "MSB_FIRST"
			}
			return FormatUWord, "MSB_FIRST"
		}
	}
}

func winolsDataOrgExpectedWidth(dataOrg uint32) int {
	switch dataOrg {
	case 1:
		return 1
	case 2, 3:
		return 2
	case 4, 5, 6, 7:
		return 4
	default:
		return 0
	}
}

// formatToWinolsDataOrg convierte el ValueFormat y ByteOrder internos al enum oficial WinOLS DataOrg.
func formatToWinolsDataOrg(f ValueFormat, byteOrder string) uint32 {
	isBig := strings.EqualFold(byteOrder, "MSB_LAST")
	switch f.Tamano() {
	case 1:
		return 1
	case 2:
		if isBig {
			return 2
		}
		return 3
	case 4:
		if f == FormatFloat {
			if isBig {
				return 6
			}
			return 7
		}
		if isBig {
			return 4
		}
		return 5
	default:
		return 3
	}
}

// leerCadenaKpBin lee [len u32 LE][bytes][0x00 si len>0] y decodifica ISO-8859-1 / Windows-1252 / CJK / UTF-8.
// En WinOLS 4/5 (5xx/8xx), un campo de cadena ausente también puede codificarse como 0xFFFFFFFF (-1).
func leerCadenaKpBin(data []byte, pos int, maxLen int) (string, int, bool) {
	if pos < 0 || pos+4 > len(data) {
		return "", pos, false
	}
	rawLen := binary.LittleEndian.Uint32(data[pos : pos+4])
	if rawLen == 0 || rawLen == 0xFFFFFFFF {
		return "", pos + 4, true
	}
	l := int(rawLen)
	if l < 0 || l > maxLen || pos+4+l >= len(data) {
		return "", pos, false
	}
	if data[pos+4+l] != 0 {
		return "", pos, false
	}
	raw := data[pos+4 : pos+4+l]
	for _, b := range raw {
		if b == 0 || (b < 0x20 && b != '\t' && b != '\n' && b != '\r') || b == 0x7F {
			return "", pos, false
		}
	}
	return DecodificarTextoWinOLS(raw), pos + 4 + l + 1, true
}

// leerCadenaKpBinSinNulOblig lee [len u32 LE][bytes] aceptando con o sin NUL final (OLS5 v8xx/v800).
func leerCadenaKpBinFlexible(data []byte, pos int, maxLen int) (string, int, bool) {
	if s, nxt, ok := leerCadenaKpBin(data, pos, maxLen); ok {
		return s, nxt, true
	}
	if pos < 0 || pos+4 > len(data) {
		return "", pos, false
	}
	l := int(binary.LittleEndian.Uint32(data[pos : pos+4]))
	if l <= 0 || l > maxLen || pos+4+l > len(data) {
		return "", pos, false
	}
	raw := data[pos+4 : pos+4+l]
	for _, b := range raw {
		if b == 0 || (b < 0x20 && b != '\t' && b != '\n' && b != '\r') || b == 0x7F {
			return "", pos, false
		}
	}
	nxt := pos + 4 + l
	if nxt < len(data) && data[nxt] == 0 {
		nxt++
	}
	return DecodificarTextoWinOLS(raw), nxt, true
}

// extraerInternStreamDesdeKP localiza el flujo de mapas de un .kp:
//   - Si tras 0x11883377 hay un ZIP embebido con entrada "intern", lo descomprime.
//   - Si no hay ZIP embebido (v1xx sin compresión), devuelve el slice tras 0x11883377 hasta 0x98638811.
func extraerInternStreamDesdeKP(raw []byte) (mapStream []byte, folderTail []byte, schema uint32, compressed bool) {
	if len(raw) >= 20 {
		magicPos := bytes.Index(raw[:minIntOLS(len(raw), 64)], magicKp)
		if magicPos >= 0 {
			after := magicPos + len(magicKp)
			if after < len(raw) && raw[after] == 0 {
				after++
			}
			if after+4 <= len(raw) {
				schema = binary.LittleEndian.Uint32(raw[after : after+4])
			}
		}
	}

	secPos := bytes.Index(raw, kpMapSectionMagic)
	// Helper para abrir un ZIP embebido en pkPos (usando zipLen en pkPos-4 o EOCD PK\x05\x06)
	tryExtractZipAt := func(pkPos int) ([]byte, []byte, bool) {
		if pkPos < 0 || pkPos+22 > len(raw) {
			return nil, nil, false
		}
		var candSlices [][]byte
		var candTails [][]byte
		if pkPos >= 4 {
			declLen := int(binary.LittleEndian.Uint32(raw[pkPos-4 : pkPos]))
			if declLen > 22 && pkPos+declLen <= len(raw) {
				candSlices = append(candSlices, raw[pkPos:pkPos+declLen])
				candTails = append(candTails, raw[pkPos+declLen:])
			}
		}
		if eocdRel := bytes.Index(raw[pkPos:], olsZipEmpty); eocdRel > 0 {
			endZ := pkPos + eocdRel + 22
			if endZ <= len(raw) {
				if commentLen := int(binary.LittleEndian.Uint16(raw[endZ-2 : endZ])); endZ+commentLen <= len(raw) {
					endZ += commentLen
				}
				candSlices = append(candSlices, raw[pkPos:endZ])
				candTails = append(candTails, raw[endZ:])
			}
		}
		candSlices = append(candSlices, raw[pkPos:])
		candTails = append(candTails, nil)

		for idx, zipBytes := range candSlices {
			zr, err := zip.NewReader(bytes.NewReader(zipBytes), int64(len(zipBytes)))
			if err != nil {
				continue
			}
			for _, f := range zr.File {
				rc, errO := f.Open()
				if errO != nil {
					continue
				}
				b, errR := io.ReadAll(io.LimitReader(rc, maxKpInternBytes+1))
				rc.Close()
				if errR == nil && len(b) > 0 && len(b) <= maxKpInternBytes {
					tail := candTails[idx]
					if tail == nil {
						if fp := bytes.LastIndex(raw, kpFolderSectionMagic); fp > pkPos {
							tail = raw[fp:]
						}
					}
					return b, tail, true
				}
			}
		}
		return nil, nil, false
	}

	if secPos < 0 {
		// WinOLS 5.0 (v859+, p.ej. MM10JA_DTC.kp): el ZIP "intern" aparece directamente en cabecera
		// sin la firma legacy 0x11883377, precedido por [01][zipLen u32][PK\x03\x04...].
		searchLimit := minIntOLS(len(raw), 16384)
		for scanFrom := 0; scanFrom < searchLimit; {
			pkRel := bytes.Index(raw[scanFrom:searchLimit], olsZipMagic)
			if pkRel < 0 {
				break
			}
			pkPos := scanFrom + pkRel
			if b, tail, ok := tryExtractZipAt(pkPos); ok {
				return b, tail, schema, true
			}
			scanFrom = pkPos + 4
		}
		return nil, nil, schema, false
	}
	afterMagic := secPos + 4

	// Caso 1: ZIP embebido ("intern") tras 0x11883377 [01] [zipLen u32] [PK\x03\x04...]
	searchEnd := minIntOLS(len(raw), afterMagic+64)
	if pkRel := bytes.Index(raw[afterMagic:searchEnd], olsZipMagic); pkRel >= 0 {
		if b, tail, ok := tryExtractZipAt(afterMagic + pkRel); ok {
			return b, tail, schema, true
		}
	}

	// Caso 2: Flujo de mapas sin comprimir (series 1xx: v113, v116, v131)
	endPos := len(raw)
	if fp := bytes.Index(raw[afterMagic:], kpFolderSectionMagic); fp > 0 {
		endPos = afterMagic + fp
		folderTail = raw[endPos:]
	} else if ep := bytes.LastIndex(raw[afterMagic:], kpEndSentinel); ep > 0 {
		endPos = afterMagic + ep
	}
	return raw[afterMagic:endPos], folderTail, schema, false
}

// extraerCarpetasKP extrae el mapa folderID -> nombre desde la tabla tras 0x98638811.
func extraerCarpetasKP(folderTail []byte) map[int32]string {
	folders := make(map[int32]string)
	if len(folderTail) < 16 {
		return folders
	}
	start := bytes.LastIndex(folderTail, kpFolderSectionMagic)
	if start < 0 {
		start = 0
	} else {
		start += 4
	}
	if start+8 > len(folderTail) {
		return folders
	}
	count := int(binary.LittleEndian.Uint32(folderTail[start : start+4]))
	if count <= 0 || count > 4096 {
		return folders
	}
	// En el bloque de carpetas cada entrada lleva [folderID u32][0 u32 opcional][len u32][name][0]
	for p := start + 4; p+12 <= len(folderTail) && len(folders) < count+8; p++ {
		name, nxt, ok := leerCadenaKpBin(folderTail, p, 128)
		if !ok || strings.TrimSpace(name) == "" {
			continue
		}
		// El ID de carpeta precede a la cadena (en p-4 o en p-8 si hay 0x00000000 en p-4)
		fid := int32(-1)
		if p >= 4 {
			cand := int32(binary.LittleEndian.Uint32(folderTail[p-4 : p]))
			if cand > 0 && cand < 100000 {
				fid = cand
			} else if cand == 0 && p >= 8 {
				cand2 := int32(binary.LittleEndian.Uint32(folderTail[p-8 : p-4]))
				if cand2 > 0 && cand2 < 100000 {
					fid = cand2
				}
			}
		}
		if fid >= 0 {
			if _, exists := folders[fid]; !exists {
				folders[fid] = strings.TrimSpace(name)
			}
		}
		p = nxt - 1
	}
	return folders
}

type kpParsedAxis struct {
	defined   bool
	unit      string
	factor    float64
	offset    float64
	source    uint32 // 1 = EPROM (dirección real en ROM)
	addr      uint64
	dataOrg   uint32
	bpc       int
	signed    bool
	backwards bool
	endPos    int
}

func parseKpAxisAt(data []byte, start, end int) (kpParsedAxis, bool) {
	var ax kpParsedAxis
	if end > len(data) {
		end = len(data)
	}
	for q := start; q+36 <= end; q++ {
		f64 := math.Float64frombits(binary.LittleEndian.Uint64(data[q : q+8]))
		o64 := math.Float64frombits(binary.LittleEndian.Uint64(data[q+8 : q+16]))
		if math.IsNaN(f64) || math.IsInf(f64, 0) || math.IsNaN(o64) || math.IsInf(o64, 0) {
			continue
		}
		if math.Abs(f64) < 1e-10 || math.Abs(f64) > 1e9 {
			continue
		}
		if o64 != 0 && (math.Abs(o64) < 1e-10 || math.Abs(o64) > 1e9) {
			continue
		}
		src := binary.LittleEndian.Uint32(data[q+16 : q+20])
		aAddr := binary.LittleEndian.Uint32(data[q+20 : q+24])
		aOrg := binary.LittleEndian.Uint32(data[q+24 : q+28])
		aWidth := int(binary.LittleEndian.Uint32(data[q+28 : q+32]))
		aRadix := binary.LittleEndian.Uint32(data[q+32 : q+36])

		if src > 10 || aOrg > 7 || (aWidth != 1 && aWidth != 2 && aWidth != 4) {
			continue
		}
		if expW := winolsDataOrgExpectedWidth(aOrg); expW != 0 && expW != aWidth {
			continue
		}
		if aRadix != 2 && aRadix != 10 && aRadix != 16 {
			continue
		}
		if src == 1 && aAddr > 0x08000000 {
			continue
		}

		// Recuperar unidad del eje justo antes de q
		aUnit := ""
		lb := q - 96
		if lb < start {
			lb = start
		}
		for sp := lb; sp+4 <= q; sp++ {
			uCand, sNext, okU := leerCadenaKpBin(data, sp, 48)
			if okU && sNext == q {
				uCand = strings.TrimSpace(uCand)
				if uCand != "-" {
					aUnit = uCand
				}
				break
			}
		}

		// Flags posteriores al radix en el descriptor de eje:
		// [radix u32][backwards u32? / signed byte? ...]
		signed := false
		backwards := false
		if q+48 <= end {
			// En WinOLS .kp: tras radix(4), precision(4), reciprocal(1), signed(1) o similar
			if data[q+41] == 1 {
				signed = true
			}
			// En v2/v5: backwards (mirror) suele estar como byte/dword = 1 antes del cierre FF FF FF FF
			if binary.LittleEndian.Uint32(data[q+36:q+40]) == 1 && aRadix == 10 {
				// precision=1 es muy común; no confundir precision con backwards
				backwards = false
			}
		}

		ax = kpParsedAxis{
			defined:   true,
			unit:      aUnit,
			factor:    f64,
			offset:    o64,
			source:    src,
			addr:      uint64(aAddr),
			dataOrg:   aOrg,
			bpc:       aWidth,
			signed:    signed,
			backwards: backwards,
			endPos:    q + 36,
		}
		return ax, true
	}
	return ax, false
}

// ParsearEcuDesdeKpBinario analiza de forma estructural un Map Pack WinOLS (.kp) completo
// de cualquier versión (v1xx, v2xx/3xx, v5xx WinOLS 4 y v8xx WinOLS 5), devolviendo un *Ecu
// con direcciones reales, dimensiones exactas, formato/endianness WinOLS, escalas y ejes X/Y.
func ParsearEcuDesdeKpBinario(raw []byte, nombreArchivo string) (*Ecu, bool) {
	mapStream, folderTail, schema, _ := extraerInternStreamDesdeKP(raw)
	if len(mapStream) < 48 {
		return nil, false
	}

	folders := extraerCarpetasKP(folderTail)
	baseName := strings.TrimSuffix(filepath.Base(nombreArchivo), filepath.Ext(nombreArchivo))
	if kpHdr, err := LeerKp(raw); err == nil && strings.TrimSpace(kpHdr.Nombre) != "" {
		baseName = strings.TrimSpace(kpHdr.Nombre)
	}

	ecu := &Ecu{
		Nombre:        baseName + " (WinOLS .kp)",
		CompuMethods:  map[string]CompuMethod{},
		RecordLayouts: map[string]RecordLayout{},
	}
	seenName := map[string]int{}
	seenKey := map[string]bool{}

	// Recorrer todos los registros Kennfeld verificando el patrón invariante:
	//   [Name str] (+0..16 pad en 5xx/8xx) -> [Org 1..6][RWin 0..7][DataOrg 1..7][Width 1/2/4][Radix 2/10/16]
	//   -> [FolderID][ID str] ... [Flags: Recip,Signed,Diff,Pct][Cols][Rows] ... [Unit][Factor f64][Offset f64][Start u32][End u32]
	//   con invariante exacto: End - Start == Cols * Rows * Width.
	for p := 0; p+64 <= len(mapStream); p++ {
		// Filtro rápido por tupla [Org, RWin, DataOrg, Width, Radix] en p (oName precede a p)
		org := binary.LittleEndian.Uint32(mapStream[p : p+4])
		if org < 1 || org > 6 {
			continue
		}
		rwin := binary.LittleEndian.Uint32(mapStream[p+4 : p+8])
		if rwin > 7 {
			continue
		}
		dataOrg := binary.LittleEndian.Uint32(mapStream[p+8 : p+12])
		if dataOrg < 1 || dataOrg > 7 {
			continue
		}
		width := int(binary.LittleEndian.Uint32(mapStream[p+12 : p+16]))
		if width != 1 && width != 2 && width != 4 {
			continue
		}
		if expW := winolsDataOrgExpectedWidth(dataOrg); expW != 0 && expW != width {
			continue
		}
		radix := binary.LittleEndian.Uint32(mapStream[p+16 : p+20])
		if radix != 2 && radix != 10 && radix != 16 {
			continue
		}

		// Localizar la cadena Name que termina en p (o en p-4..p-16 con padding de ceros en WinOLS 4/5 5xx/8xx).
		// Importante: no detenerse en un uint32==0 del propio padding cuando hay un nombre real justo antes.
		mapTitle := ""
		nameFound := false
		minNameStart := p - 260
		if minNameStart < 0 {
			minNameStart = 0
		}
		for ns := p - 4; ns >= minNameStart; ns-- {
			cand, nxt, ok := leerCadenaKpBinFlexible(mapStream, ns, 240)
			if !ok {
				continue
			}
			gap := p - nxt
			if gap == 0 || (gap > 0 && gap <= 16 && allZeroBytes(mapStream[nxt:p])) {
				trimmed := strings.TrimSpace(cand)
				if trimmed != "" {
					mapTitle = trimmed
					nameFound = true
					break
				}
				// Guardar candidato vacío solo como fallback y seguir buscando nombre real antes de los ceros
				if !nameFound {
					nameFound = true
				}
			}
		}
		if !nameFound {
			continue
		}

		// Extraer FolderID e ID de mapa (ej. "KFLDRQ2", "KFZW", "A0") justo tras Radix (p+20)
		folderID := int32(-1)
		mapID := ""
		idEnd := p + 20
		if p+28 <= len(mapStream) {
			// En v1xx/v2xx/v3xx: [FolderID int32 @ p+20][ID str @ p+24]
			// En v5xx/v8xx: puede haber 4 bytes extra antes de FolderID o ID
			for off := 0; off <= 8 && p+20+off+4 <= len(mapStream); off += 4 {
				idStr, nxtID, okID := leerCadenaKpBinFlexible(mapStream, p+20+off+4, 128)
				if okID {
					folderID = int32(binary.LittleEndian.Uint32(mapStream[p+20+off : p+20+off+4]))
					mapID = strings.TrimSpace(idStr)
					idEnd = nxtID
					break
				}
			}
		}

		// Ventana de búsqueda para el bloque Z (Cols, Rows, Factor, Offset, Start, End)
		winStart := idEnd
		winEnd := minIntOLS(len(mapStream), p+520)

		var (
			foundZ     bool
			cols, rows int
			factor     = 1.0
			offset     = 0.0
			unit       string
			addrStart  uint64
			addrEnd    uint64
			signed     bool
			reciprocal bool
			precision  int
			zBlockEnd  int
		)

		for q := winStart + 12; q+24 <= winEnd; q++ {
			f64 := math.Float64frombits(binary.LittleEndian.Uint64(mapStream[q : q+8]))
			o64 := math.Float64frombits(binary.LittleEndian.Uint64(mapStream[q+8 : q+16]))
			aStart := binary.LittleEndian.Uint32(mapStream[q+16 : q+20])
			aEnd := binary.LittleEndian.Uint32(mapStream[q+20 : q+24])

			if math.IsNaN(f64) || math.IsInf(f64, 0) || math.IsNaN(o64) || math.IsInf(o64, 0) {
				continue
			}
			if math.Abs(f64) < 1e-10 || math.Abs(f64) > 1e9 {
				continue
			}
			if o64 != 0 && (math.Abs(o64) < 1e-10 || math.Abs(o64) > 1e9) {
				continue
			}
			if aEnd < aStart || aStart > 0x08000000 {
				continue
			}
			span := int(aEnd - aStart)
			if span > 524288 {
				continue
			}

			// En WinOLS .kp el bloque es determinista:
			// [Recip,Signed,Diff,Pct (4B)][Cols u32][Rows u32][CursorX u32][CursorY u32][Precision u32][Desc str]([0xFFFFFFFF en 5xx/8xx])[Unit str][Factor f64 @ q]
			dLo := q - 180
			if dLo < winStart {
				dLo = winStart
			}
			matchC, matchR := 0, 0
			matchDPos := -1
			matchUnit := ""
			bestRank := 0 // 3=exacto (span==expectedBytes), 2=Addr2 exacto, 1=inclusivo/skip
			for dPos := q - 28; dPos >= dLo; dPos-- {
				cCand := int(binary.LittleEndian.Uint32(mapStream[dPos : dPos+4]))
				rCand := int(binary.LittleEndian.Uint32(mapStream[dPos+4 : dPos+8]))
				if cCand < 1 || cCand > 4096 || rCand < 1 || rCand > 4096 {
					continue
				}
				curX := binary.LittleEndian.Uint32(mapStream[dPos+8 : dPos+12])
				curY := binary.LittleEndian.Uint32(mapStream[dPos+12 : dPos+16])
				precCand := binary.LittleEndian.Uint32(mapStream[dPos+16 : dPos+20])
				if curX > 4096 || curY > 4096 || (precCand > 12 && precCand != 0xFFFFFFFF) {
					continue
				}
				// Validar framing exacto [Desc str]([4B pad/0xFFFFFFFF opcional en 5xx/8xx])[Unit str] desde dPos+20 terminando en q.
				// En WinOLS 2/3 (v2xx/v3xx) las cadenas llevan NUL final; en WinOLS 4/5 (v597/v8xx) pueden no llevar NUL final.
				uStrFound := ""
				framedOK := false
				tryDescEnds := make([]int, 0, 2)
				if _, p1, ok1 := leerCadenaKpBin(mapStream, dPos+20, 128); ok1 && p1 <= q {
					tryDescEnds = append(tryDescEnds, p1)
				}
				// Variante sin NUL final (WinOLS 4 v597 / WinOLS 5)
				if dPos+24 <= q {
					dl := int(binary.LittleEndian.Uint32(mapStream[dPos+20 : dPos+24]))
					if dl > 0 && dl <= 128 && dPos+24+dl <= q {
						p1NoNul := dPos + 24 + dl
						if len(tryDescEnds) == 0 || tryDescEnds[0] != p1NoNul {
							validAsc := true
							for _, b := range mapStream[dPos+24 : p1NoNul] {
								if b == 0 || (b < 0x20 && b != '\t' && b != '\n' && b != '\r') || b == 0x7F {
									validAsc = false
									break
								}
							}
							if validAsc {
								tryDescEnds = append(tryDescEnds, p1NoNul)
							}
						}
					}
				}
				for _, p1 := range tryDescEnds {
					for _, gap := range []int{0, 4, 8} {
						if p1+gap <= q {
							if uCand, p2, ok2 := leerCadenaKpBin(mapStream, p1+gap, 64); ok2 && p2 == q {
								uStrFound = strings.TrimSpace(uCand)
								if uStrFound == "-" {
									uStrFound = ""
								}
								framedOK = true
								break
							}
							// Variante Unit sin NUL final
							if p1+gap+4 <= q {
								ul := int(binary.LittleEndian.Uint32(mapStream[p1+gap : p1+gap+4]))
								if ul > 0 && ul <= 64 && p1+gap+4+ul == q {
									rawU := mapStream[p1+gap+4 : q]
									okAsc := true
									for _, b := range rawU {
										if b == 0 || (b < 0x20 && b != '\t') || b == 0x7F {
											okAsc = false
											break
										}
									}
									if okAsc {
										uStrFound = strings.TrimSpace(DecodificarTextoWinOLS(rawU))
										if uStrFound == "-" {
											uStrFound = ""
										}
										framedOK = true
										break
									}
								}
							}
						}
					}
					if framedOK {
						break
					}
				}
				if !framedOK {
					continue
				}
				cells := cCand * rCand
				expectedBytes := cells * width
				rank := 0
				if span == expectedBytes {
					rank = 3
				} else if q+40 <= len(mapStream) {
					for _, a2Off := range []int{28, 36, 40} {
						if q+a2Off+4 <= len(mapStream) {
							a2 := binary.LittleEndian.Uint32(mapStream[q+a2Off : q+a2Off+4])
							if aEnd > a2 && int(aEnd-a2) == expectedBytes {
								rank = 2
								break
							}
						}
					}
				}
				if rank == 0 && ((span > 0 && (span == expectedBytes-width || span == expectedBytes+width)) ||
					(span >= expectedBytes && span <= expectedBytes+4096) ||
					(span == 0 && cells == 1)) {
					rank = 1
				}
				if rank > bestRank {
					bestRank = rank
					matchC, matchR = cCand, rCand
					matchDPos = dPos
					matchUnit = uStrFound
					if bestRank == 3 {
						break
					}
				}
			}
			if matchDPos < 0 {
				continue
			}

			// Extraer flags [Reciprocal, Signed, Difference, Percent] justo antes de [Cols, Rows]
			if matchDPos >= 4 {
				recB := mapStream[matchDPos-4]
				sigB := mapStream[matchDPos-3]
				difB := mapStream[matchDPos-2]
				pctB := mapStream[matchDPos-1]
				if recB <= 1 && sigB <= 1 && difB <= 1 && pctB <= 1 {
					reciprocal = recB == 1
					signed = sigB == 1
				}
			}
			// Extraer Precision tras [Cols, Rows, CursorX, CursorY]
			if matchDPos+20 <= q {
				pr := binary.LittleEndian.Uint32(mapStream[matchDPos+16 : matchDPos+20])
				if pr <= 6 {
					precision = int(pr)
				}
			}

			foundZ = true
			cols, rows = matchC, matchR
			factor = f64
			offset = o64
			unit = matchUnit
			addrStart = uint64(aStart)
			addrEnd = uint64(aEnd)
			zBlockEnd = q + 24
			break
		}

		if !foundZ {
			continue
		}

		// Evitar duplicados accidentales en el mismo registro exacto
		dedupKey := fmt.Sprintf("%X:%dx%d:%d:%s:%s", addrStart, rows, cols, width, mapID, mapTitle)
		if seenKey[dedupKey] {
			continue
		}
		seenKey[dedupKey] = true

		// Parsear descriptores de Eje X y Eje Y tras zBlockEnd (solo cuando hay >1 celda o dimensiones 1D/2D)
		var axX, axY kpParsedAxis
		axSearchEnd := minIntOLS(len(mapStream), zBlockEnd+360)
		// Acotar antes de la siguiente cabecera de mapa si aparece antes
		if cols > 1 || rows > 1 {
			if a1, ok1 := parseKpAxisAt(mapStream, zBlockEnd+12, axSearchEnd); ok1 {
				axX = a1
				if a2, ok2 := parseKpAxisAt(mapStream, a1.endPos+8, minIntOLS(len(mapStream), a1.endPos+240)); ok2 {
					axY = a2
				}
			}
		}

		vf, bo := winolsDataOrgToFormat(dataOrg, width, signed)
		transposed := org == 5 // OrgTwoDInv: almacenamiento columna-mayor / transpuesto

		// Nombre claro para el explorador: priorizar ID técnico (ej. KFLDRQ2) y conservar título + carpeta en Descripción
		displayName := mapTitle
		descParts := []string{}
		if mapID != "" {
			// Limpiar sufijos de dirección tipo "KFLDRQ2 (AR 27C02)" manteniendo el símbolo limpio primero
			displayName = mapID
			if mapTitle != "" && !strings.EqualFold(mapTitle, mapID) {
				descParts = append(descParts, mapTitle)
			}
		}
		if displayName == "" {
			displayName = fmt.Sprintf("Map_%06X", addrStart)
		}
		if fn, okF := folders[folderID]; okF && fn != "" {
			descParts = append(descParts, "["+fn+"]")
		}
		desc := strings.Join(descParts, " ")

		uniqName := displayName
		seenName[displayName]++
		if seenName[displayName] > 1 {
			uniqName = fmt.Sprintf("%s_%d", displayName, seenName[displayName])
		}

		var dims []int
		if rows > 1 && cols > 1 {
			dims = []int{rows, cols}
		} else if cols > 1 {
			dims = []int{cols}
		} else if rows > 1 {
			dims = []int{rows}
		}

		convName := ""
		if reciprocal || math.Abs(factor-1.0) > 1e-12 || math.Abs(offset) > 1e-12 || unit != "" {
			convName = fmt.Sprintf("CM_KP_%d", len(ecu.Caracteristicas)+1)
			convType := "LINEAR"
			if reciprocal {
				convType = "RECIPROCAL"
			}
			fmtStr := ""
			if precision > 0 && precision <= 6 {
				fmtStr = fmt.Sprintf("%%.%d", precision)
			}
			ecu.CompuMethods[convName] = CompuMethod{
				Nombre:         convName,
				ConversionType: convType,
				Format:         fmtStr,
				Unit:           unit,
				CoeffsLinear:   [2]float64{factor, offset},
				TieneLinear:    true,
				Reciprocal:     reciprocal,
			}
		}

		addrCopy := addrStart
		ch := Characteristic{
			Nombre:      uniqName,
			Descripcion: desc,
			Folder:      strings.TrimSpace(folders[folderID]),
			Address:     &addrCopy,
			Format:      vf,
			ByteOrder:   bo,
			Dims:        dims,
			Unit:        unit,
			Conversion:  convName,
			Transposed:  transposed,
			Reciprocal:  reciprocal,
			Deposit:     fmt.Sprintf("KP_v%d_%s", schema, vf.Nombre()),
		}

		// Asignar Eje X si viene en EPROM (source == 1)
		if axX.defined && axX.source == 1 && axX.addr > 0 && axX.addr != addrStart && cols > 1 {
			xa := axX.addr
			ch.AxisXAddr = &xa
			ch.AxisXUnit = axX.unit
			ch.AxisXFormat, ch.AxisXByteOrder = winolsDataOrgToFormat(axX.dataOrg, axX.bpc, axX.signed)
			ch.AxisXMirror = axX.backwards
			if math.Abs(axX.factor-1.0) > 1e-12 || math.Abs(axX.offset) > 1e-12 || axX.unit != "" {
				cmX := fmt.Sprintf("CM_KP_%d_X", len(ecu.Caracteristicas)+1)
				ecu.CompuMethods[cmX] = CompuMethod{
					Nombre:         cmX,
					ConversionType: "LINEAR",
					Unit:           axX.unit,
					CoeffsLinear:   [2]float64{axX.factor, axX.offset},
					TieneLinear:    true,
				}
				ch.AxisXConv = cmX
			}
		}
		// Asignar Eje Y si viene en EPROM (source == 1)
		if axY.defined && axY.source == 1 && axY.addr > 0 && axY.addr != addrStart && rows > 1 {
			ya := axY.addr
			ch.AxisYAddr = &ya
			ch.AxisYUnit = axY.unit
			ch.AxisYFormat, ch.AxisYByteOrder = winolsDataOrgToFormat(axY.dataOrg, axY.bpc, axY.signed)
			ch.AxisYMirror = axY.backwards
			if math.Abs(axY.factor-1.0) > 1e-12 || math.Abs(axY.offset) > 1e-12 || axY.unit != "" {
				cmY := fmt.Sprintf("CM_KP_%d_Y", len(ecu.Caracteristicas)+1)
				ecu.CompuMethods[cmY] = CompuMethod{
					Nombre:         cmY,
					ConversionType: "LINEAR",
					Unit:           axY.unit,
					CoeffsLinear:   [2]float64{axY.factor, axY.offset},
					TieneLinear:    true,
				}
				ch.AxisYConv = cmY
			}
		}

		// Nota: si el mapa es 1D (rows == 1 && cols > 1) pero el único eje EPROM quedó en axY, promoverlo a AxisX
		if rows == 1 && cols > 1 && ch.AxisXAddr == nil && axY.defined && axY.source == 1 && axY.addr > 0 && axY.addr != addrStart {
			xa := axY.addr
			ch.AxisXAddr = &xa
			ch.AxisXUnit = axY.unit
			ch.AxisXFormat, ch.AxisXByteOrder = winolsDataOrgToFormat(axY.dataOrg, axY.bpc, axY.signed)
			if math.Abs(axY.factor-1.0) > 1e-12 || math.Abs(axY.offset) > 1e-12 || axY.unit != "" {
				cmX := fmt.Sprintf("CM_KP_%d_X", len(ecu.Caracteristicas)+1)
				ecu.CompuMethods[cmX] = CompuMethod{
					Nombre:         cmX,
					ConversionType: "LINEAR",
					Unit:           axY.unit,
					CoeffsLinear:   [2]float64{axY.factor, axY.offset},
					TieneLinear:    true,
				}
				ch.AxisXConv = cmX
			}
		}

		_ = addrEnd
		ecu.Caracteristicas = append(ecu.Caracteristicas, ch)

		// Avanzar el cursor pasado el registro actual para velocidad lineal O(N)
		advanceTo := zBlockEnd
		if axY.defined && axY.endPos > advanceTo {
			advanceTo = axY.endPos
		} else if axX.defined && axX.endPos > advanceTo {
			advanceTo = axX.endPos
		}
		if advanceTo > p {
			p = advanceTo
		}
	}

	if len(ecu.Caracteristicas) == 0 {
		return nil, false
	}
	return ecu, true
}

func allZeroBytes(b []byte) bool {
	for _, x := range b {
		if x != 0 {
			return false
		}
	}
	return true
}

// ExportarEcuAKp serializa un *Ecu completo a un archivo WinOLS .kp v292 con entrada ZIP "intern"
// compatible tanto con WinOLS 2/4/5 como con ParsearEcuDesdeKpBinario (round-trip 100% fiel).
func ExportarEcuAKp(ecu *Ecu, romSize uint64) ([]byte, error) {
	if ecu == nil || len(ecu.Caracteristicas) == 0 {
		return nil, fmt.Errorf("no hay mapas definidos para exportar a .kp")
	}
	if romSize == 0 {
		romSize = 0x100000
	}

	var intern bytes.Buffer
	intern.WriteByte(0x00)
	var valid []*Characteristic
	for i := range ecu.Caracteristicas {
		if ecu.Caracteristicas[i].Address != nil {
			valid = append(valid, &ecu.Caracteristicas[i])
		}
	}
	if len(valid) == 0 {
		return nil, fmt.Errorf("ningún mapa tiene dirección binaria para exportar a .kp")
	}

	writeU32 := func(b *bytes.Buffer, v uint32) {
		var tmp [4]byte
		binary.LittleEndian.PutUint32(tmp[:], v)
		b.Write(tmp[:])
	}
	writeF64 := func(b *bytes.Buffer, v float64) {
		var tmp [8]byte
		binary.LittleEndian.PutUint64(tmp[:], math.Float64bits(v))
		b.Write(tmp[:])
	}
	writeStr := func(b *bytes.Buffer, s string) {
		if s == "" {
			writeU32(b, 0)
			return
		}
		raw := []byte(s)
		writeU32(b, uint32(len(raw)))
		b.Write(raw)
		b.WriteByte(0)
	}

	writeU32(&intern, uint32(len(valid)))
	for _, c := range valid {
		rows, cols := 1, 1
		if len(c.Dims) >= 2 {
			rows, cols = c.Dims[0], c.Dims[1]
		} else if len(c.Dims) == 1 {
			cols = c.Dims[0]
		}
		if rows < 1 {
			rows = 1
		}
		if cols < 1 {
			cols = 1
		}
		bpc := c.Format.Tamano()
		if bpc != 1 && bpc != 2 && bpc != 4 {
			bpc = 2
		}
		org := uint32(2) // scalar
		if rows > 1 && cols > 1 {
			if c.Transposed {
				org = 5
			} else {
				org = 4
			}
		} else if rows > 1 || cols > 1 {
			org = 3
		}
		dataOrg := formatToWinolsDataOrg(c.Format, c.ByteOrder)
		signed := c.Format == FormatSByte || c.Format == FormatSWord || c.Format == FormatSLong

		factor, offset := 1.0, 0.0
		recip := c.Reciprocal
		unit := c.Unit
		prec := uint32(2)
		if cm, ok := ecu.CompuMethods[c.Conversion]; ok {
			if f, o, isR := cm.EsReciproco(); isR {
				factor, offset, recip = f, o, true
			} else if cm.TieneLinear {
				factor, offset = cm.CoeffsLinear[0], cm.CoeffsLinear[1]
			}
			if unit == "" {
				unit = cm.Unit
			}
			if d := cm.Decimales(); d >= 0 && d <= 6 {
				prec = uint32(d)
			}
		}
		if factor == 0 {
			factor = 1.0
		}

		// Record header
		intern.WriteByte(0x00)          // marked
		writeU32(&intern, 0xFFFFFFFF)   // linked map = -1
		writeU32(&intern, 0)            // comment len = 0
		intern.WriteByte(0x00)          // commentFlag
		title := c.Descripcion
		if title == "" {
			title = c.Nombre
		}
		writeStr(&intern, title)
		writeU32(&intern, org)
		writeU32(&intern, 2) // RWin
		writeU32(&intern, dataOrg)
		writeU32(&intern, uint32(bpc))
		writeU32(&intern, 10)          // Radix = decimal
		writeU32(&intern, 0x2328)      // FolderID ("My maps")
		writeStr(&intern, c.Nombre)    // Map ID
		intern.Write(make([]byte, 64)) // IDPad + Range

		// Flags + Cols + Rows + Cursor + Precision
		if recip {
			intern.WriteByte(1)
		} else {
			intern.WriteByte(0)
		}
		if signed {
			intern.WriteByte(1)
		} else {
			intern.WriteByte(0)
		}
		intern.WriteByte(0) // diff
		intern.WriteByte(0) // pct
		writeU32(&intern, uint32(cols))
		writeU32(&intern, uint32(rows))
		writeU32(&intern, 0) // cursorX
		writeU32(&intern, 0) // cursorY
		writeU32(&intern, prec)
		writeStr(&intern, "-")
		if unit == "" {
			writeStr(&intern, "-")
		} else {
			writeStr(&intern, unit)
		}
		writeF64(&intern, factor)
		writeF64(&intern, offset)
		startA := uint32(*c.Address)
		endA := startA + uint32(rows*cols*bpc)
		writeU32(&intern, startA)
		writeU32(&intern, endA)
		writeU32(&intern, uint32(romSize))
		writeU32(&intern, 0)
		writeU32(&intern, 0)
		writeU32(&intern, startA)
		writeU32(&intern, 0)
		writeU32(&intern, 0)
		writeU32(&intern, uint32(romSize))
		writeU32(&intern, 0)

		writeAxis := func(addr *uint64, axFmt ValueFormat, axBO, axUnit, axConv string) {
			af, ao := 1.0, 0.0
			au := axUnit
			if cm, ok := ecu.CompuMethods[axConv]; ok {
				if cm.TieneLinear {
					af, ao = cm.CoeffsLinear[0], cm.CoeffsLinear[1]
				}
				if au == "" {
					au = cm.Unit
				}
			}
			if af == 0 {
				af = 1.0
			}
			writeStr(&intern, "-")
			if au == "" {
				writeStr(&intern, "-")
			} else {
				writeStr(&intern, au)
			}
			writeF64(&intern, af)
			writeF64(&intern, ao)
			if addr != nil {
				abpc := axFmt.Tamano()
				if abpc != 1 && abpc != 2 && abpc != 4 {
					abpc = 2
				}
				aOrg := formatToWinolsDataOrg(axFmt, axBO)
				writeU32(&intern, 1) // EPROM
				writeU32(&intern, uint32(*addr))
				writeU32(&intern, aOrg)
				writeU32(&intern, uint32(abpc))
				writeU32(&intern, 10)
			} else {
				writeU32(&intern, 0) // none
				writeU32(&intern, 0)
				writeU32(&intern, 1)
				writeU32(&intern, 1)
				writeU32(&intern, 10)
			}
			intern.Write(make([]byte, 24))
			writeU32(&intern, 0xFFFFFFFF)
		}

		writeAxis(c.AxisXAddr, c.AxisXFormat, c.AxisXByteOrder, c.AxisXUnit, c.AxisXConv)
		writeAxis(c.AxisYAddr, c.AxisYFormat, c.AxisYByteOrder, c.AxisYUnit, c.AxisYConv)

		intern.Write(make([]byte, 6))
		if c.Transposed {
			writeU32(&intern, uint32(rows))
			writeU32(&intern, uint32(cols))
		} else {
			writeU32(&intern, uint32(cols))
			writeU32(&intern, uint32(rows))
		}
		writeU32(&intern, 1) // viewMode
		intern.Write([]byte{1, 1})
		writeF64(&intern, 1.0)
		writeF64(&intern, 1.0)
		writeU32(&intern, 0xFFFFFFFF)
		intern.WriteByte(1)
		writeF64(&intern, 300.0)
		writeF64(&intern, 1.0)
		writeF64(&intern, 0.0)
		writeU32(&intern, 0xFFFFFFFF)
		writeF64(&intern, 0.0)
		intern.Write([]byte{0x01, 0x01, 0x01}) // Term2
	}

	// Empaquetar "intern" en ZIP estándar
	var zipBuf bytes.Buffer
	zw := zip.NewWriter(&zipBuf)
	fw, err := zw.Create("intern")
	if err != nil {
		return nil, err
	}
	if _, err := fw.Write(intern.Bytes()); err != nil {
		return nil, err
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}

	// Ensamblar contenedor .kp v292 completo
	var out bytes.Buffer
	writeU32(&out, uint32(len(magicKp)))
	out.Write(magicKp)
	out.WriteByte(0)
	writeU32(&out, 292)        // schema v292 (compatible WinOLS 2.24 / 4 / 5)
	sizePlaceholder := out.Len()
	writeU32(&out, 0)          // file size placeholder
	out.Write(make([]byte, reservadoKp))
	projName := ecu.Nombre
	if projName == "" {
		projName = "Binols_MapPack"
	}
	writeStr(&out, projName+".kp")
	writeStr(&out, "OLS 5.0 (Windows)")
	out.Write(make([]byte, 32))
	out.Write(kpMapSectionMagic)
	out.WriteByte(0x01) // compressed = true
	writeU32(&out, uint32(zipBuf.Len()))
	out.Write(zipBuf.Bytes())

	// Tabla de carpetas (2 carpetas estándar: Hexdump + My maps)
	out.Write(kpFolderSectionMagic)
	writeU32(&out, 2)
	writeU32(&out, 1)
	writeU32(&out, 0x2329)
	writeStr(&out, "Hexdump")
	out.Write(make([]byte, 14))
	writeU32(&out, 0x2328)
	writeStr(&out, "My maps")
	out.Write(make([]byte, 14))
	out.Write(kpEndSentinel)

	res := out.Bytes()
	binary.LittleEndian.PutUint32(res[sizePlaceholder:sizePlaceholder+4], uint32(len(res)))
	return res, nil
}

// Unused helper guard if strconv not needed elsewhere
var _ = strconv.Atoi
