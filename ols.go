// Native WinOLS (.ols / .olsx) project parser in pure Go (zero external dependencies).
// Extracts embedded ECU binary versions (Original + Modified for Auto-Diff),
// project metadata, and unencrypted map definitions (Kennfelder / XML).
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package binols

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"encoding/xml"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"
)

var (
	// ErrOLSEncrypted se devuelve cuando un archivo .ols/.olsx está cifrado o bloqueado
	// por EVC Customer ID / contraseña propietaria de WinOLS.
	ErrOLSEncrypted = errors.New("archivo WinOLS cifrado o protegido por Customer ID / DRM de EVC (exporta como .bin + .kp/.a2l/.xdf desde WinOLS)")
	// ErrOLSInvalid se devuelve cuando el archivo no tiene una estructura .ols/.olsx reconocible.
	ErrOLSInvalid = errors.New("archivo WinOLS (.ols/.olsx) inválido o no reconocido")
)

// OLSVersionBin representa una imagen binaria ECU extraída de un proyecto .ols/.olsx.
type OLSVersionBin struct {
	Nombre   string
	BaseAddr uint64
	Data     []byte
}

// OLSProyecto contiene los datos extraídos de un proyecto WinOLS (.ols o .olsx).
type OLSProyecto struct {
	Formato        string // "OLS" o "OLSX"
	VersionEsquema uint32
	Nombre         string
	Version        string
	Vehiculo       string
	Versiones      []OLSVersionBin
	Ecu            *Ecu
	Resumen        string
}

var (
	olsSentinelBE = []byte{0xFA, 0xDE, 0xCA, 0xFE, 0xCA, 0xFE, 0xAF, 0xFE}
	olsSentinelLE = []byte{0xFE, 0xCA, 0xDE, 0xFA, 0xFE, 0xAF, 0xFE, 0xCA}
	olsZipMagic   = []byte{0x50, 0x4B, 0x03, 0x04}
	olsZipEmpty   = []byte{0x50, 0x4B, 0x05, 0x06}
)

const (
	maxOLSSegmentSize = 32 * 1024 * 1024 // 32 MiB por segmento ROM
	minOLSROMSize     = 4 * 1024         // 4 KiB mínimo para bloque ROM heurístico
)

// LeerProyectoOLSArchivo lee un archivo .ols o .olsx desde disco.
func LeerProyectoOLSArchivo(ruta, password string) (*OLSProyecto, error) {
	data, err := os.ReadFile(ruta)
	if err != nil {
		return nil, err
	}
	return LeerProyectoOLS(data, ruta, password)
}

// LeerProyectoOLS detecta automáticamente si los bytes corresponden a .olsx (ZIP)
// o .ols (MFC CArchive "WinOLS File") y los analiza en memoria.
func LeerProyectoOLS(data []byte, nombreArchivo, password string) (*OLSProyecto, error) {
	if len(data) == 0 {
		return nil, fmt.Errorf("%w: archivo vacío", ErrOLSInvalid)
	}
	if bytes.HasPrefix(data, olsZipMagic) || bytes.HasPrefix(data, olsZipEmpty) {
		return LeerOLSX(data, nombreArchivo, password)
	}
	ext := strings.ToLower(filepath.Ext(nombreArchivo))
	if bytes.Contains(data[:minIntOLS(len(data), 64)], magicKp) {
		return LeerOLS(data, nombreArchivo)
	}
	// Cabecera propietaria OLSX cifrada por EVC o bloque binario de alta entropía
	if ext == ".olsx" || bytes.HasPrefix(data, []byte("OLSX")) || entropiaAltaOLS(data) {
		return nil, ErrOLSEncrypted
	}
	return nil, fmt.Errorf("%w: cabecera no reconocida", ErrOLSInvalid)
}

func minIntOLS(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// entropiaAltaOLS estima la entropía de Shannon en los primeros 4 KiB para detectar
// contenedores cifrados con DRM de EVC.
func entropiaAltaOLS(data []byte) bool {
	if len(data) < 256 {
		return false
	}
	n := minIntOLS(len(data), 4096)
	var freq [256]int
	for _, b := range data[:n] {
		freq[b]++
	}
	ent := 0.0
	fn := float64(n)
	for _, c := range freq {
		if c == 0 {
			continue
		}
		p := float64(c) / fn
		ent -= p * math.Log2(p)
	}
	return ent > 7.6
}

// LeerOLS analiza un archivo de proyecto WinOLS binario (.ols).
func LeerOLS(data []byte, nombreArchivo string) (*OLSProyecto, error) {
	if len(data) < 20 {
		return nil, fmt.Errorf("%w: archivo demasiado pequeño (%d bytes)", ErrOLSInvalid, len(data))
	}
	hdrLimit := minIntOLS(len(data), 64)
	magicPos := bytes.Index(data[:hdrLimit], magicKp)
	if magicPos < 0 {
		if entropiaAltaOLS(data) {
			return nil, ErrOLSEncrypted
		}
		return nil, fmt.Errorf("%w: falta la firma 'WinOLS File'", ErrOLSInvalid)
	}

	proy := &OLSProyecto{
		Formato: "OLS",
		Nombre:  strings.TrimSuffix(filepath.Base(nombreArchivo), filepath.Ext(nombreArchivo)),
	}

	// Cabecera estándar de 24 bytes:
	// [0..3] len(magic), [4..15] "WinOLS File\0", [16..19] schema version, [20..23] declared size
	afterMagic := magicPos + len(magicKp)
	if afterMagic < len(data) && data[afterMagic] == 0 {
		afterMagic++
	}
	if afterMagic+4 <= len(data) {
		proy.VersionEsquema = binary.LittleEndian.Uint32(data[afterMagic : afterMagic+4])
	}

	// Intentar leer nombre/versión de cabecera si comparte layout .kp
	if kp, err := LeerKp(data); err == nil {
		if strings.TrimSpace(kp.Nombre) != "" {
			proy.Nombre = strings.TrimSpace(kp.Nombre)
		}
		proy.Version = strings.TrimSpace(kp.Version)
	}

	// 1. Extraer metadatos del vehículo (cabecera antes de "Original"/"Hexdump")
	proy.Vehiculo = extraerMetadatosOLS(data)

	// 2. Extraer segmentos ROM embebidos (primero sentinels FADECAFE/CAFEAFFE, luego fallback)
	proy.Versiones = extraerVersionesROMDesdeOLS(data, proy.VersionEsquema)

	// 3. Extraer definiciones de mapas reales (Kennfelder v800+ / v200..799) o fallback MFC
	var romSize uint64
	if len(proy.Versiones) > 0 {
		romSize = uint64(len(proy.Versiones[0].Data))
	}
	ecu := extraerEcuDesdeOLSConEsquema(data, proy.Nombre, romSize, proy.VersionEsquema)
	if ecu != nil && len(ecu.Caracteristicas) > 0 {
		proy.Ecu = ecu
	}

	proy.Resumen = ResumenOLS(proy)
	return proy, nil
}

type olsRomSeg struct {
	base uint64
	end  uint64
	data []byte
}

func extraerVersionesROMDesdeOLS(data []byte, schema uint32) []OLSVersionBin {
	segs := extraerSegmentosPorSentinel(data)
	if len(segs) > 0 {
		return agruparSegmentosEnVersiones(segs)
	}
	// En WinOLS 5.8x (v820+) los bloques ROM sin sentinel están cifrados por contenedor EVC;
	// no extraer cabeceras ni payloads cifrados como ROM falsa.
	if schema >= 820 {
		return nil
	}
	// Fallback para .ols legacy (< v200) sin sentinels FADECAFE/CAFEAFFE
	return extraerBinariosLegacyOLS(data)
}

func extraerSegmentosPorSentinel(data []byte) []olsRomSeg {
	var positions []struct {
		pos int
		le  bool
	}
	for i := 0; i+8 <= len(data); {
		if bytes.Equal(data[i:i+8], olsSentinelBE) {
			positions = append(positions, struct {
				pos int
				le  bool
			}{pos: i, le: false})
			i += 8
			continue
		}
		if bytes.Equal(data[i:i+8], olsSentinelLE) {
			positions = append(positions, struct {
				pos int
				le  bool
			}{pos: i, le: true})
			i += 8
			continue
		}
		i++
	}
	if len(positions) == 0 {
		return nil
	}

	var segs []olsRomSeg
	for idx, item := range positions {
		payloadStart := item.pos + 8
		if payloadStart >= len(data) {
			continue
		}
		// El descriptor de 32 bytes precede al sentinel y termina en el sentinel (los 8 bytes
		// anteriores al sentinel suelen contener flash_base y flash_end, con bit 0x80000000 opcional).
		var baseAddr, endAddr uint64
		var declaredLen int
		if item.pos >= 16 {
			// Probar layout [base u32, end u32] justo antes del sentinel
			var b32, e32 uint32
			if item.le {
				b32 = binary.LittleEndian.Uint32(data[item.pos-8 : item.pos-4])
				e32 = binary.LittleEndian.Uint32(data[item.pos-4 : item.pos])
			} else {
				b32 = binary.LittleEndian.Uint32(data[item.pos-8 : item.pos-4])
				e32 = binary.LittleEndian.Uint32(data[item.pos-4 : item.pos])
			}
			bNorm := uint64(b32 & 0x7FFFFFFF)
			eNorm := uint64(e32 & 0x7FFFFFFF)
			if eNorm > bNorm && (eNorm-bNorm) <= maxOLSSegmentSize {
				baseAddr = bNorm
				endAddr = eNorm
				declaredLen = int(eNorm - bNorm)
				// Algunos descriptores son inclusivos (end = base + size - 1)
				if declaredLen%2 == 1 && payloadStart+declaredLen+1 <= len(data) {
					declaredLen++
					endAddr++
				}
			}
		}

		// Límite superior hasta el siguiente sentinel (restando su cabecera de framing si aplica)
		nextLimit := len(data)
		if idx+1 < len(positions) {
			nextLimit = positions[idx+1].pos
			if nextLimit > 68 && nextLimit-68 > payloadStart {
				nextLimit -= 68
			}
		}

		segLen := declaredLen
		if segLen <= 0 || payloadStart+segLen > len(data) {
			avail := nextLimit - payloadStart
			if avail > maxOLSSegmentSize {
				avail = maxOLSSegmentSize
			}
			segLen = avail
		}
		if segLen <= 0 || payloadStart+segLen > len(data) {
			continue
		}
		buf := make([]byte, segLen)
		copy(buf, data[payloadStart:payloadStart+segLen])
		segs = append(segs, olsRomSeg{
			base: baseAddr,
			end:  endAddr,
			data: buf,
		})
	}
	return segs
}

func agruparSegmentosEnVersiones(segs []olsRomSeg) []OLSVersionBin {
	type grp struct {
		base uint64
		buf  []byte
	}
	var grupos []grp
	var prevBase uint64
	for i, s := range segs {
		if i == 0 || (len(grupos) > 0 && s.base <= prevBase) {
			grupos = append(grupos, grp{base: s.base, buf: append([]byte(nil), s.data...)})
		} else {
			last := &grupos[len(grupos)-1]
			last.buf = append(last.buf, s.data...)
		}
		prevBase = s.base
	}

	out := make([]OLSVersionBin, 0, len(grupos))
	for i, g := range grupos {
		nombre := "Original"
		if i > 0 {
			nombre = fmt.Sprintf("Version %d", i)
		}
		out = append(out, OLSVersionBin{
			Nombre:   nombre,
			BaseAddr: g.base,
			Data:     g.buf,
		})
	}
	return out
}

func esTamanoECUValido(n uint32) bool {
	if n < minOLSROMSize || n > maxOLSSegmentSize {
		return false
	}
	// Potencias de 2 típicas (32KB..8MB) o múltiplos exactos de 64KB
	return (n&(n-1)) == 0 || (n >= 64*1024 && n%(64*1024) == 0)
}

func extraerBinariosLegacyOLS(data []byte) []OLSVersionBin {
	// Busca bloques precedidos por un marcador uint32 LE con tamaño ECU estándar
	// y contenido binario coherente (no todo ceros ni payload cifrado de alta entropía).
	var out []OLSVersionBin
	for i := 64; i+4+minOLSROMSize <= len(data) && len(out) < 4; i++ {
		sz := binary.LittleEndian.Uint32(data[i : i+4])
		if !esTamanoECUValido(sz) {
			continue
		}
		// Todas las versiones de una misma ECU comparten el mismo tamaño de flash que Original.
		if len(out) > 0 && int(sz) != len(out[0].Data) {
			continue
		}
		start := i + 4
		end := start + int(sz)
		if end > len(data) {
			continue
		}
		// Rechazar bloques cifrados (entropía > 7.75 bits/byte) o que contengan cabeceras WinOLS
		if bytes.Contains(data[start:start+minIntOLS(int(sz), 256)], magicKp) || entropiaAltaBloqueOLS(data[start:end], 7.75) {
			continue
		}
		// Evitar falsos positivos: el bloque no debe ser todo 0x00 ni ASCII puro
		nonZero := 0
		sample := minIntOLS(int(sz), 1024)
		for j := 0; j < sample; j++ {
			if data[start+j] != 0 {
				nonZero++
			}
		}
		if nonZero < 16 {
			continue
		}
		nombre := "Original"
		if len(out) > 0 {
			nombre = fmt.Sprintf("Version %d", len(out))
		}
		buf := make([]byte, sz)
		copy(buf, data[start:end])
		out = append(out, OLSVersionBin{
			Nombre: nombre,
			Data:   buf,
		})
		i = end - 1
	}
	return out
}

func entropiaAltaBloqueOLS(data []byte, umbral float64) bool {
	if len(data) < 512 {
		return false
	}
	n := minIntOLS(len(data), 8192)
	var freq [256]int
	for _, b := range data[:n] {
		freq[b]++
	}
	ent := 0.0
	fn := float64(n)
	for _, c := range freq {
		if c == 0 {
			continue
		}
		p := float64(c) / fn
		ent -= p * math.Log2(p)
	}
	return ent > umbral
}

var kennfeldHeaderMagic = []byte{0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x01, 0x01, 0x01, 0x00}

func leerCadenaMFC(data []byte, pos int) (string, int, bool) {
	if pos+4 > len(data) {
		return "", pos, false
	}
	l := int(binary.LittleEndian.Uint32(data[pos : pos+4]))
	if l == 0 {
		return "", pos + 4, true
	}
	if l < 0 || l > 512 || pos+4+l >= len(data) {
		return "", pos, false
	}
	if data[pos+4+l] != 0 {
		return "", pos, false
	}
	for j := 0; j < l; j++ {
		if !isASCIIGraphicOrSpace(data[pos+4+j]) {
			return "", pos, false
		}
	}
	return string(data[pos+4 : pos+4+l]), pos + 4 + l + 1, true
}

// extraerMetadatosOLS extrae cadenas descriptivas del vehículo/ECU presentes en la cabecera
// del proyecto (antes del marcador "Original" / "Hexdump") para mostrarlas en Proyecto.
func extraerMetadatosOLS(data []byte) string {
	limit := minIntOLS(len(data), 0x400)
	if idx := bytes.Index(data[:limit], []byte("Original\x00")); idx > 0 {
		limit = idx
	} else if idx := bytes.Index(data[:limit], []byte("Hexdump\x00")); idx > 0 {
		limit = idx
	}
	if limit <= 20 {
		return ""
	}
	cadenas := extraerCadenasKp(data[16:limit])
	var parts []string
	vistos := map[string]bool{}
	for _, c := range cadenas {
		t := strings.TrimSpace(c)
		if t == "" || t == "noone" || t == "<All elements>" || strings.HasPrefix(t, "Imported from") || strings.HasPrefix(t, "OLS ") {
			continue
		}
		if vistos[t] {
			continue
		}
		vistos[t] = true
		parts = append(parts, t)
		if len(parts) >= 8 {
			break
		}
	}
	return strings.Join(parts, " · ")
}

// extraerMapasKennfeldOLS parsea bloques reales de mapa (Kennfeld) en proyectos .ols,
// extrayendo nombre, dirección ROM exacta, dimensiones, formato, unidad, factor y offset.
func extraerMapasKennfeldOLS(data []byte, nombreProyecto string, romSize uint64) *Ecu {
	ecu := &Ecu{
		Nombre:        nombreProyecto + " (WinOLS .ols)",
		CompuMethods:  map[string]CompuMethod{},
		RecordLayouts: map[string]RecordLayout{},
	}
	seenName := map[string]int{}

	for pos := 0; pos+len(kennfeldHeaderMagic)+16 < len(data); {
		rel := bytes.Index(data[pos:], kennfeldHeaderMagic)
		if rel < 0 {
			break
		}
		recStart := pos + rel
		p := recStart + len(kennfeldHeaderMagic)

		nombre, nextP, ok := leerCadenaMFC(data, p)
		if !ok || strings.TrimSpace(nombre) == "" {
			pos = recStart + 1
			continue
		}
		nombre = strings.TrimSpace(nombre)

		// En registros Kennfeld: tras el nombre siguen [kind u32][? u32][bytesPerCell u32]...
		var format ValueFormat = FormatUByte
		if nextP+12 <= len(data) {
			bpc := binary.LittleEndian.Uint32(data[nextP+8 : nextP+12])
			switch bpc {
			case 1:
				format = FormatUByte
			case 2:
				format = FormatUWord
			case 4:
				format = FormatULong
			}
		}

		// Acotar ventana del registro actual hasta el siguiente Kennfeld (o +1024 bytes)
		winEnd := minIntOLS(len(data), nextP+1024)
		if nextRel := bytes.Index(data[nextP:], kennfeldHeaderMagic); nextRel > 0 && nextP+nextRel < winEnd {
			winEnd = nextP + nextRel
		}

		// Buscar dims (cols, rows) y cadena Z + unidad + factor(f64) + offset(f64) + addrStart(u32) + addrEnd(u32)
		var (
			cols, rows int
			unit       string
			factor     = 1.0
			offset     = 0.0
			addr       *uint64
		)

		// Avanzar tras el bloque de cabecera del mapa (después de los 6 uint32 + posible tag corto como "zz")
		scanStart := nextP + 24
		if scanStart < winEnd {
			if _, afterTag, okTag := leerCadenaMFC(data, scanStart); okTag {
				scanStart = afterTag
			}
		}

		// Localizar la cadena de descripción Z (ej. "Ignition" o "" antes de unidad) + unidad + floats + dirección
		for q := scanStart; q+36 <= winEnd; q++ {
			// Probar patrón: [lenDesc u32][desc][0] [lenUnit u32][unit][0] [factor f64] [offset f64] [addrStart u32] [addrEnd u32]
			desc, q1, ok1 := leerCadenaMFC(data, q)
			if !ok1 {
				continue
			}
			uStr, q2, ok2 := leerCadenaMFC(data, q1)
			if !ok2 || q2+24 > winEnd {
				continue
			}
			// Filtrar para asegurarnos de que desc/unit son plausibles (evitar coincidencia en ceros)
			if desc == "" && uStr == "" && q > scanStart+120 {
				continue
			}
			f64 := math.Float64frombits(binary.LittleEndian.Uint64(data[q2 : q2+8]))
			o64 := math.Float64frombits(binary.LittleEndian.Uint64(data[q2+8 : q2+16]))
			aStart := binary.LittleEndian.Uint32(data[q2+16 : q2+20])
			aEnd := binary.LittleEndian.Uint32(data[q2+20 : q2+24])

			if math.IsNaN(f64) || math.IsInf(f64, 0) || math.IsNaN(o64) || math.IsInf(o64, 0) {
				continue
			}
			// Rechazar subnormales/ruido (ej. 3e-319) y factores fuera de rango físico
			if math.Abs(f64) < 1e-6 || math.Abs(f64) > 1e9 || (o64 != 0 && math.Abs(o64) < 1e-9) || math.Abs(o64) > 1e9 {
				continue
			}
			// Dirección ROM válida y acotada al tamaño de la flash si se conoce
			if aStart > 0x04000000 || aEnd < aStart || (aEnd-aStart) > 0x100000 {
				continue
			}
			if romSize > 0 && (uint64(aStart) >= romSize || uint64(aEnd) > romSize) {
				continue
			}
			if desc == "" && uStr == "" {
				continue
			}

			// Buscar cols y rows justo antes de desc (típico: q-28..q-8 contienen cols u32, rows u32)
			dStart := q - 28
			if dStart < scanStart {
				dStart = scanStart
			}
			for dPos := dStart; dPos+8 <= q; dPos++ {
				cCand := int(binary.LittleEndian.Uint32(data[dPos : dPos+4]))
				rCand := int(binary.LittleEndian.Uint32(data[dPos+4 : dPos+8]))
				if cCand >= 1 && cCand <= 256 && rCand >= 1 && rCand <= 256 {
					span := int(aEnd - aStart)
					bpc := 1
					if format == FormatUWord {
						bpc = 2
					} else if format == FormatULong {
						bpc = 4
					}
					expected := cCand * rCand * bpc
					if expected == span || (span > 0 && (span == expected-bpc || span == expected+bpc)) {
						cols, rows = cCand, rCand
						break
					}
				}
			}

			u64 := uint64(aStart)
			addr = &u64
			unit = strings.TrimSpace(uStr)
			factor = f64
			offset = o64
			break
		}

		// Si no se dedujo dims por span pero el nombre dice "Map 4x16", extraerlo del nombre
		if cols == 0 && rows == 0 {
			if m := reKpDims.FindStringSubmatch(nombre); len(m) == 3 {
				r, err1 := strconv.Atoi(m[1])
				c, err2 := strconv.Atoi(m[2])
				if err1 == nil && err2 == nil && r > 0 && c > 0 {
					rows, cols = r, c
				}
			}
		}

		if addr != nil {
			uniqName := nombre
			seenName[nombre]++
			if seenName[nombre] > 1 {
				uniqName = fmt.Sprintf("%s_%d", nombre, seenName[nombre])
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
			if math.Abs(factor-1.0) > 1e-9 || math.Abs(offset) > 1e-9 || unit != "" {
				convName = fmt.Sprintf("CM_OLS_%d", len(ecu.Caracteristicas)+1)
				// Detectar fórmulas recíprocas clásicas en proyectos WinOLS (ej. Digifant/Motronic Rev. Limiter 30000000 / X rpm)
				lowUnit := strings.ToLower(strings.TrimSpace(unit))
				isRecip := factor >= 100000.0 && math.Abs(offset) < 1e-6 &&
					(lowUnit == "rpm" || lowUnit == "1/min" || lowUnit == "u/min" || lowUnit == "ms" || lowUnit == "us" || lowUnit == "km/h")
				convType := "LINEAR"
				if isRecip {
					convType = "RECIPROCAL"
				}
				ecu.CompuMethods[convName] = CompuMethod{
					Nombre:         convName,
					ConversionType: convType,
					Unit:           unit,
					CoeffsLinear:   [2]float64{factor, offset},
					TieneLinear:    true,
					Reciprocal:     isRecip,
				}
			}
			ecu.Caracteristicas = append(ecu.Caracteristicas, Characteristic{
				Nombre:     uniqName,
				Address:    addr,
				Format:     format,
				ByteOrder:  "MSB_FIRST",
				Dims:       dims,
				Unit:       unit,
				Conversion: convName,
			})
		}

		pos = recStart + len(kennfeldHeaderMagic)
	}
	if len(ecu.Caracteristicas) == 0 {
		return nil
	}
	return ecu
}

// leerCadenaOLSv800 lee una cadena serializada en proyectos WinOLS 5 (esquema v800+, ej. v834):
// [len u32 LE][UTF-8 bytes] sin byte NUL de cierre obligatorio.
func leerCadenaOLSv800(data []byte, pos int) (string, int, bool) {
	if pos < 0 || pos+4 > len(data) {
		return "", pos, false
	}
	l := int(binary.LittleEndian.Uint32(data[pos : pos+4]))
	if l == 0 {
		return "", pos + 4, true
	}
	if l < 0 || l > 256 || pos+4+l > len(data) {
		return "", pos, false
	}
	raw := data[pos+4 : pos+4+l]
	var decoded string
	if utf8.Valid(raw) {
		decoded = string(raw)
	} else {
		// Permitir nombres CJK (GBK/Shift_JIS/EUC-KR) o Windows-1252 si no contienen bytes de control
		for _, b := range raw {
			if b < 0x20 || b == 0x7F {
				return "", pos, false
			}
		}
		decoded = DecodificarTextoWinOLS(raw)
	}
	for _, r := range decoded {
		if r < 0x20 || r == 0x7F || r == '\uFFFD' {
			return "", pos, false
		}
	}
	return decoded, pos + 4 + l, true
}

func esEtiquetaUIWinOLS(s string) bool {
	t := strings.TrimSpace(s)
	if len(t) < 2 {
		return true
	}
	if strings.HasPrefix(t, "*#") || strings.Contains(t, ":\\") || strings.Contains(t, ":/") {
		return true
	}
	low := strings.ToLower(t)
	switch low {
	case "winols file", "original", "hexdump", "noone", "<all elements>",
		"mis mapas", "my maps", "meine kennfelder", "mapas potenciales", "potential maps",
		"potenzielle kennfelder", "tablas", "tables", "2d", "3d", "demo", "evc", "zz":
		return true
	}
	if strings.HasPrefix(low, "imported from") || strings.HasPrefix(low, "ols ") || strings.HasPrefix(low, "5.") || strings.HasPrefix(low, "4.") {
		return true
	}
	return false
}

var olsV800EncryptedTailMarker = []byte{0x98, 0x72, 0x88, 0x33} // uint32 LE 0x33887298

// extraerMapasKennfeldOLSv800 extrae registros Kennfeld reales en proyectos WinOLS 5 (v800+ / v834),
// incluyendo nombre UTF-8, organización de datos (8/16/32-bit, LoHi/HiLo, signed/float),
// dimensiones (Filas x Cols), factor/offset IEEE-754, dirección ROM y ejes X/Y adjuntos.
func extraerMapasKennfeldOLSv800(data []byte, nombreProyecto string, romSize uint64) *Ecu {
	scanEnd := len(data)
	if idx := bytes.Index(data, olsV800EncryptedTailMarker); idx > 32 {
		scanEnd = idx
	}
	ecu := &Ecu{
		Nombre:        nombreProyecto + " (WinOLS 5 .ols)",
		CompuMethods:  map[string]CompuMethod{},
		RecordLayouts: map[string]RecordLayout{},
	}
	seenName := map[string]int{}

	for p := 24; p+64 <= scanEnd; p++ {
		nombre, afterName, ok := leerCadenaOLSv800(data, p)
		if !ok || afterName+44 > scanEnd {
			continue
		}
		nombre = strings.TrimSpace(nombre)
		if esEtiquetaUIWinOLS(nombre) {
			continue
		}
		// Tras el nombre en v800+: [kind u32][u1 u32][u2 u32][dataOrg u32][bpc u32]
		kind := binary.LittleEndian.Uint32(data[afterName : afterName+4])
		u1 := binary.LittleEndian.Uint32(data[afterName+4 : afterName+8])
		u2 := binary.LittleEndian.Uint32(data[afterName+8 : afterName+12])
		dataOrg := binary.LittleEndian.Uint32(data[afterName+12 : afterName+16])
		bpc := int(binary.LittleEndian.Uint32(data[afterName+16 : afterName+20]))
		baseOrg := dataOrg & 0x7F
		if kind == 0 || kind > 32 || u1 > 64 || u2 > 64 || (dataOrg > 64 && (dataOrg&^uint32(0x80)) > 64) || (bpc != 1 && bpc != 2 && bpc != 4) {
			continue
		}

		format, byteOrder := winolsDataOrgToFormat(baseOrg, bpc, (dataOrg&0x80) != 0)
		if strings.Contains(strings.ToLower(nombre), "hilo") && bpc >= 2 {
			byteOrder = "MSB_LAST"
		}

		winStart := afterName + 20
		winEnd := minIntOLS(scanEnd, afterName+520)
		var (
			found      bool
			cols, rows int
			factor     = 1.0
			offset     = 0.0
			unit       string
			addrStart  uint64
			afterZPos  int
		)

		for q := winStart + 8; q+24 <= winEnd; q++ {
			f64 := math.Float64frombits(binary.LittleEndian.Uint64(data[q : q+8]))
			o64 := math.Float64frombits(binary.LittleEndian.Uint64(data[q+8 : q+16]))
			aStart := binary.LittleEndian.Uint32(data[q+16 : q+20])
			aEnd := binary.LittleEndian.Uint32(data[q+20 : q+24])

			if math.IsNaN(f64) || math.IsInf(f64, 0) || math.IsNaN(o64) || math.IsInf(o64, 0) {
				continue
			}
			if math.Abs(f64) < 1e-10 || math.Abs(f64) > 1e9 || (o64 != 0 && (math.Abs(o64) < 1e-10 || math.Abs(o64) > 1e9)) {
				continue
			}
			if aEnd <= aStart || aStart > 0x08000000 {
				continue
			}
			span := int(aEnd - aStart)
			if span < bpc || span > 524288 || span%bpc != 0 {
				continue
			}
			if romSize > 0 && (uint64(aStart) >= romSize || uint64(aEnd) > romSize) {
				continue
			}
			cells := span / bpc

			// Buscar par [cols u32][rows u32] en [winStart .. q-8] cuyo producto coincida exactamente con cells
			matchC, matchR := 0, 0
			for dPos := winStart; dPos+8 <= q; dPos++ {
				cCand := int(binary.LittleEndian.Uint32(data[dPos : dPos+4]))
				rCand := int(binary.LittleEndian.Uint32(data[dPos+4 : dPos+8]))
				if cCand >= 1 && cCand <= 4096 && rCand >= 1 && rCand <= 4096 && cCand*rCand == cells {
					// Evitar falso match 1x1 si hay dimensiones mayores o si cells == 1 sin cadena previa válida
					matchC, matchR = cCand, rCand
					if cCand > 1 || rCand > 1 {
						break
					}
				}
			}
			if matchC == 0 || matchR == 0 {
				continue
			}

			// Intentar recuperar cadena de unidad justo antes de q: [desc v800][unit v800] terminando en q
			uFound := ""
			hasStrFraming := false
			strLookBack := q - 300
			if strLookBack < winStart+8 {
				strLookBack = winStart + 8
			}
			for sPos := strLookBack; sPos+8 <= q; sPos++ {
				_, s1, ok1 := leerCadenaOLSv800(data, sPos)
				if !ok1 || s1 > q {
					continue
				}
				uCand, s2, ok2 := leerCadenaOLSv800(data, s1)
				if ok2 && s2 == q {
					uFound = strings.TrimSpace(uCand)
					hasStrFraming = true
					break
				}
			}
			if cells == 1 && !hasStrFraming {
				continue
			}

			found = true
			cols, rows = matchC, matchR
			factor = f64
			offset = o64
			unit = uFound
			addrStart = uint64(aStart)
			afterZPos = q + 24
			break
		}

		if !found {
			continue
		}

		// Extraer descriptores opcionales de Eje X y Eje Y inmediatamente posteriores al bloque Z:
		// En v834 cada eje contiene [factor f64][offset f64][source u32 == 1 (EPROM)][axisAddr u32][org u32][axisBpc u32]
		// Acotar la búsqueda antes del inicio del siguiente mapa Kennfeld para no invadir registros vecinos.
		var axXAddr, axYAddr *uint64
		axXUnit, axYUnit := "", ""
		axXFmt, axYFmt := format, format
		type axisHit struct {
			addr uint64
			unit string
			fmt  ValueFormat
			end  int
		}
		var axesFound []axisHit
		if cols > 1 || rows > 1 {
			axSearchEnd := minIntOLS(scanEnd, afterZPos+260)
			for probe := afterZPos; probe+24 <= axSearchEnd; probe++ {
				if pName, pAfter, okP := leerCadenaOLSv800(data, probe); okP && strings.TrimSpace(pName) != "" && pAfter+20 <= scanEnd {
					pKind := binary.LittleEndian.Uint32(data[pAfter : pAfter+4])
					pU1 := binary.LittleEndian.Uint32(data[pAfter+4 : pAfter+8])
					pU2 := binary.LittleEndian.Uint32(data[pAfter+8 : pAfter+12])
					pOrg := binary.LittleEndian.Uint32(data[pAfter+12 : pAfter+16])
					pBpc := int(binary.LittleEndian.Uint32(data[pAfter+16 : pAfter+20]))
					if pKind >= 1 && pKind <= 32 && pU1 <= 64 && pU2 <= 64 && (pOrg&^uint32(0x80)) <= 64 && (pBpc == 1 || pBpc == 2 || pBpc == 4) {
						axSearchEnd = probe
						break
					}
				}
			}
			for aq := afterZPos; aq+28 <= axSearchEnd && len(axesFound) < 2; aq++ {
				af := math.Float64frombits(binary.LittleEndian.Uint64(data[aq : aq+8]))
				ao := math.Float64frombits(binary.LittleEndian.Uint64(data[aq+8 : aq+16]))
				if math.IsNaN(af) || math.IsInf(af, 0) || math.IsNaN(ao) || math.IsInf(ao, 0) {
					continue
				}
				if math.Abs(af) < 1e-10 || math.Abs(af) > 1e9 || (ao != 0 && (math.Abs(ao) < 1e-10 || math.Abs(ao) > 1e9)) {
					continue
				}
				src := binary.LittleEndian.Uint32(data[aq+16 : aq+20])
				aAddr := binary.LittleEndian.Uint32(data[aq+20 : aq+24])
				aBpc := binary.LittleEndian.Uint32(data[aq+28-4 : aq+28])
				if aq+32 <= axSearchEnd {
					aBpc = binary.LittleEndian.Uint32(data[aq+28 : aq+32])
				}
				if src != 1 || aAddr == 0 || aAddr > 0x08000000 || uint64(aAddr) == addrStart {
					continue
				}
				if romSize > 0 && uint64(aAddr) >= romSize {
					continue
				}
				if aBpc != 1 && aBpc != 2 && aBpc != 4 {
					continue
				}
				aFmt := format
				switch aBpc {
				case 1:
					aFmt = FormatUByte
				case 2:
					aFmt = FormatUWord
				case 4:
					aFmt = FormatULong
				}
				aUnit := ""
				for sPos := maxIntOLS(afterZPos, aq-64); sPos+8 <= aq; sPos++ {
					_, s1, ok1 := leerCadenaOLSv800(data, sPos)
					if !ok1 || s1 > aq {
						continue
					}
					uCand, s2, ok2 := leerCadenaOLSv800(data, s1)
					if ok2 && s2 == aq {
						aUnit = strings.TrimSpace(uCand)
						break
					}
				}
				axEndPos := aq + 28
				if aq+32 <= axSearchEnd {
					axEndPos = aq + 32
				}
				axesFound = append(axesFound, axisHit{
					addr: uint64(aAddr),
					unit: aUnit,
					fmt:  aFmt,
					end:  axEndPos,
				})
				aq = axEndPos - 1
			}
		}
		if len(axesFound) >= 1 && cols > 1 {
			v := axesFound[0].addr
			axXAddr = &v
			axXUnit = axesFound[0].unit
			axXFmt = axesFound[0].fmt
		}
		if len(axesFound) >= 2 && rows > 1 {
			v := axesFound[1].addr
			axYAddr = &v
			axYUnit = axesFound[1].unit
			axYFmt = axesFound[1].fmt
		}

		uniqName := nombre
		seenName[nombre]++
		if seenName[nombre] > 1 {
			uniqName = fmt.Sprintf("%s_%d", nombre, seenName[nombre])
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
		if math.Abs(factor-1.0) > 1e-9 || math.Abs(offset) > 1e-9 || unit != "" {
			convName = fmt.Sprintf("CM_OLS5_%d", len(ecu.Caracteristicas)+1)
			ecu.CompuMethods[convName] = CompuMethod{
				Nombre:         convName,
				ConversionType: "LINEAR",
				Unit:           unit,
				CoeffsLinear:   [2]float64{factor, offset},
				TieneLinear:    true,
			}
		}
		addrCopy := addrStart
		ecu.Caracteristicas = append(ecu.Caracteristicas, Characteristic{
			Nombre:      uniqName,
			Address:     &addrCopy,
			Format:      format,
			ByteOrder:   byteOrder,
			Dims:        dims,
			Unit:        unit,
			Conversion:  convName,
			AxisXAddr:      axXAddr,
			AxisXUnit:      axXUnit,
			AxisXFormat:    axXFmt,
			AxisXByteOrder: byteOrder,
			AxisYAddr:      axYAddr,
			AxisYUnit:      axYUnit,
			AxisYFormat:    axYFmt,
			AxisYByteOrder: byteOrder,
		})

		if len(axesFound) > 0 {
			p = axesFound[len(axesFound)-1].end - 1
		} else {
			p = afterZPos - 1
		}
	}
	if len(ecu.Caracteristicas) == 0 {
		return nil
	}
	return ecu
}

func maxIntOLS(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func extraerEcuDesdeOLS(data []byte, nombreProyecto string, romSize uint64) *Ecu {
	return extraerEcuDesdeOLSConEsquema(data, nombreProyecto, romSize, 0)
}

func extraerEcuDesdeOLSConEsquema(data []byte, nombreProyecto string, romSize uint64, schema uint32) *Ecu {
	if ecuV8 := extraerMapasKennfeldOLSv800(data, nombreProyecto, romSize); ecuV8 != nil {
		return ecuV8
	}
	if ecuKF := extraerMapasKennfeldOLS(data, nombreProyecto, romSize); ecuKF != nil {
		return ecuKF
	}
	cuerpo := data
	if len(data) > 24 {
		cuerpo = data[24:]
	}
	if idx := bytes.Index(cuerpo, olsV800EncryptedTailMarker); idx > 0 {
		cuerpo = cuerpo[:idx]
	}
	// Si existe el marcador "Hexdump\0", analizar cadenas a partir de ahí para evitar metadatos de cabecera
	if idx := bytes.Index(cuerpo, []byte("Hexdump\x00")); idx > 0 {
		cuerpo = cuerpo[idx+len("Hexdump\x00"):]
	}
	cadenas := extraerCadenasKp(cuerpo)
	mapas := mapasDeNegocio(cadenas)
	if len(mapas) == 0 {
		return nil
	}
	ecu := &Ecu{
		Nombre: nombreProyecto + " (WinOLS .ols)",
	}
	for _, m := range mapas {
		if esEtiquetaUIWinOLS(m) {
			continue
		}
		addr, dims, unit := extraerMetaMapaKp(cuerpo, m)
		// En esquemas v820+ no aceptar cadenas sueltas sin dirección real como mapas 1x1 fantasma
		if schema >= 820 && addr == nil {
			continue
		}
		if unit == "kp" {
			unit = "ols"
		}
		ecu.Caracteristicas = append(ecu.Caracteristicas, Characteristic{
			Nombre:    m,
			Address:   addr,
			Format:    FormatUWord,
			ByteOrder: "MSB_FIRST",
			Dims:      dims,
			Unit:      unit,
		})
	}
	if len(ecu.Caracteristicas) == 0 {
		return nil
	}
	return ecu
}

// LeerOLSX analiza un contenedor moderno WinOLS 5 (.olsx, basado en ZIP) en memoria.
func LeerOLSX(data []byte, nombreArchivo, password string) (*OLSProyecto, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		if entropiaAltaOLS(data) {
			return nil, ErrOLSEncrypted
		}
		return nil, fmt.Errorf("%w: no es un contenedor ZIP/OLSX válido (%v)", ErrOLSInvalid, err)
	}
	if len(zr.File) > maxZipEntries {
		return nil, fmt.Errorf("%w: excede el límite seguro de %d entradas", ErrOLSInvalid, maxZipEntries)
	}

	proy := &OLSProyecto{
		Formato: "OLSX",
		Nombre:  strings.TrimSuffix(filepath.Base(nombreArchivo), filepath.Ext(nombreArchivo)),
	}

	type binCand struct {
		name string
		ext  string
		data []byte
	}
	var bins []binCand
	var ecu *Ecu

	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		base := filepath.Base(f.Name)
		if strings.HasPrefix(base, ".") || strings.Contains(f.Name, "__MACOSX/") {
			continue
		}
		ext := strings.ToLower(filepath.Ext(base))

		// Detectar cifrado AES / propietario EVC antes de leer
		if (f.Flags&0x1) != 0 && f.Method == 99 {
			return nil, ErrOLSEncrypted
		}

		readEntry := func() ([]byte, error) {
			return leerEntradaZIPConClave(f, password)
		}

		switch ext {
		case ".ols":
			b, err := readEntry()
			if err != nil {
				return nil, err
			}
			inner, err := LeerOLS(b, base)
			if err != nil {
				return nil, err
			}
			if inner.Nombre != "" {
				proy.Nombre = inner.Nombre
			}
			proy.Version = inner.Version
			proy.VersionEsquema = inner.VersionEsquema
			if len(inner.Versiones) > 0 {
				proy.Versiones = append(proy.Versiones, inner.Versiones...)
			}
			if inner.Ecu != nil && ecu == nil {
				ecu = inner.Ecu
			}
		case ".a2l":
			if ecu == nil {
				b, err := readEntry()
				if err != nil {
					return nil, err
				}
				if a2l, errA := ParseA2l(string(b)); errA == nil {
					ecu = EcuDesdeA2l(a2l)
				}
			}
		case ".xdf":
			if ecu == nil {
				b, err := readEntry()
				if err != nil {
					return nil, err
				}
				if e, errX := LeerXDFBytes(b, base); errX == nil {
					ecu = e
				}
			}
		case ".kp":
			if ecu == nil {
				b, err := readEntry()
				if err != nil {
					return nil, err
				}
				if eBin, okB := ParsearEcuDesdeKpBinario(b, base); okB && len(eBin.Caracteristicas) > 0 {
					ecu = eBin
				} else if kp, errK := LeerKp(b); errK == nil {
					ecu = EcuDesdeKp(kp, base)
				}
			}
		case ".xml":
			b, err := readEntry()
			if err != nil {
				return nil, err
			}
			if xmlEcu, metaName := parsearXMLMapasOLSX(b, proy.Nombre); xmlEcu != nil {
				if metaName != "" {
					proy.Nombre = metaName
				}
				if ecu == nil {
					ecu = xmlEcu
				}
			}
		case ".bin", ".ori", ".mod", ".hex", ".s19", ".s28", ".s29":
			if len(bins) < 4 {
				b, err := readEntry()
				if err != nil {
					return nil, err
				}
				bins = append(bins, binCand{name: base, ext: ext, data: b})
			}
		}
	}

	// Ordenar binarios sueltos del .olsx: Original primero, Modificado al final
	if len(bins) == 1 {
		proy.Versiones = append(proy.Versiones, OLSVersionBin{
			Nombre: bins[0].name,
			Data:   bins[0].data,
		})
	} else if len(bins) >= 2 {
		b0, b1 := bins[0], bins[1]
		if esNombreOriginal(b1.name) && !esNombreOriginal(b0.name) {
			b0, b1 = b1, b0
		} else if esNombreModificado(b0.name) && !esNombreModificado(b1.name) {
			b0, b1 = b1, b0
		}
		proy.Versiones = append(proy.Versiones,
			OLSVersionBin{Nombre: b0.name, Data: b0.data},
			OLSVersionBin{Nombre: b1.name, Data: b1.data},
		)
	}

	if ecu != nil {
		proy.Ecu = ecu
	}

	if len(proy.Versiones) == 0 && (proy.Ecu == nil || len(proy.Ecu.Caracteristicas) == 0) {
		return nil, fmt.Errorf("%w: el contenedor .olsx no contiene binarios ni definiciones de mapas legibles (puede usar cifrado propietario de EVC)", ErrOLSEncrypted)
	}

	proy.Resumen = ResumenOLS(proy)
	return proy, nil
}

// parsearXMLMapasOLSX extrae metadatos y definiciones de mapas desde XMLs internos de .olsx.
func parsearXMLMapasOLSX(data []byte, defaultName string) (*Ecu, string) {
	dec := xml.NewDecoder(bytes.NewReader(data))
	ecu := &Ecu{Nombre: defaultName + " (WinOLS .olsx)"}
	projName := ""

	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		se, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		tag := strings.ToLower(se.Name.Local)
		if tag == "project" || tag == "olsproject" {
			for _, a := range se.Attr {
				if strings.EqualFold(a.Name.Local, "name") && strings.TrimSpace(a.Value) != "" {
					projName = strings.TrimSpace(a.Value)
					ecu.Nombre = projName + " (WinOLS .olsx)"
				}
			}
			continue
		}
		if tag != "map" && tag != "kennfeld" && tag != "characteristic" {
			continue
		}
		var (
			name   string
			addr   *uint64
			rows   int
			cols   int
			unit   string
			format ValueFormat = FormatUWord
			order  string      = "MSB_FIRST"
		)
		for _, a := range se.Attr {
			k := strings.ToLower(a.Name.Local)
			v := strings.TrimSpace(a.Value)
			switch k {
			case "name", "id", "title":
				name = v
			case "address", "addr", "offset":
				if u, err := parsearHexODecOLS(v); err == nil {
					addr = &u
				}
			case "rows", "y", "height":
				if n, err := strconv.Atoi(v); err == nil && n > 0 {
					rows = n
				}
			case "cols", "columns", "x", "width":
				if n, err := strconv.Atoi(v); err == nil && n > 0 {
					cols = n
				}
			case "unit", "units":
				unit = v
			case "type", "datatype", "format":
				format = formatoDesdeTextoOLS(v)
			case "byteorder", "endian":
				if strings.Contains(strings.ToLower(v), "big") || strings.Contains(strings.ToLower(v), "hilo") || strings.Contains(strings.ToLower(v), "msb_last") {
					order = "MSB_LAST"
				}
			}
		}
		if name != "" {
			var dims []int
			if rows > 0 && cols > 0 {
				dims = []int{rows, cols}
			} else if cols > 0 {
				dims = []int{cols}
			} else if rows > 0 {
				dims = []int{rows}
			}
			ecu.Caracteristicas = append(ecu.Caracteristicas, Characteristic{
				Nombre:    name,
				Address:   addr,
				Format:    format,
				ByteOrder: order,
				Dims:      dims,
				Unit:      unit,
			})
		}
	}
	if len(ecu.Caracteristicas) == 0 {
		return nil, projName
	}
	return ecu, projName
}

func parsearHexODecOLS(s string) (uint64, error) {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "0x") || strings.HasPrefix(s, "0X") {
		return strconv.ParseUint(s[2:], 16, 64)
	}
	if strings.HasPrefix(s, "$") {
		return strconv.ParseUint(s[1:], 16, 64)
	}
	if u, err := strconv.ParseUint(s, 10, 64); err == nil {
		return u, nil
	}
	return strconv.ParseUint(s, 16, 64)
}

func formatoDesdeTextoOLS(s string) ValueFormat {
	lo := strings.ToLower(strings.TrimSpace(s))
	switch {
	case strings.Contains(lo, "sbyte") || lo == "i8" || lo == "int8" || lo == "s8":
		return FormatSByte
	case strings.Contains(lo, "ubyte") || lo == "u8" || lo == "uint8" || lo == "8bit" || lo == "8":
		return FormatUByte
	case strings.Contains(lo, "sword") || lo == "i16" || lo == "int16" || lo == "s16":
		return FormatSWord
	case strings.Contains(lo, "slong") || lo == "i32" || lo == "int32" || lo == "s32":
		return FormatSLong
	case strings.Contains(lo, "ulong") || lo == "u32" || lo == "uint32" || lo == "32bit" || lo == "32":
		return FormatULong
	case strings.Contains(lo, "float") || lo == "f32":
		return FormatFloat
	default:
		return FormatUWord
	}
}

// ResumenOLS genera un resumen legible del proyecto WinOLS (.ols/.olsx).
func ResumenOLS(p *OLSProyecto) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "Proyecto WinOLS (%s): %s\n", p.Formato, p.Nombre)
	if p.VersionEsquema > 0 {
		fmt.Fprintf(&sb, "Esquema: v%d\n", p.VersionEsquema)
	}
	if p.Vehiculo != "" {
		fmt.Fprintf(&sb, "Vehículo/ECU: %s\n", p.Vehiculo)
	}
	if p.Version != "" {
		fmt.Fprintf(&sb, "Versión: %s\n", p.Version)
	}
	fmt.Fprintf(&sb, "Versiones binarias: %d\n", len(p.Versiones))
	for i, v := range p.Versiones {
		fmt.Fprintf(&sb, "  [%d] %s — %d bytes (base 0x%X)\n", i+1, v.Nombre, len(v.Data), v.BaseAddr)
	}
	nMapas := 0
	if p.Ecu != nil {
		nMapas = len(p.Ecu.Caracteristicas)
	}
	fmt.Fprintf(&sb, "Mapas detectados: %d\n", nMapas)
	if p.Ecu != nil {
		limit := minIntOLS(len(p.Ecu.Caracteristicas), 20)
		for i := 0; i < limit; i++ {
			c := p.Ecu.Caracteristicas[i]
			if c.Address != nil {
				fmt.Fprintf(&sb, "  - %s @ 0x%X\n", c.Nombre, *c.Address)
			} else {
				fmt.Fprintf(&sb, "  - %s\n", c.Nombre)
			}
		}
		if len(p.Ecu.Caracteristicas) > limit {
			fmt.Fprintf(&sb, "  ... (+%d más)\n", len(p.Ecu.Caracteristicas)-limit)
		}
	}
	return sb.String()
}
