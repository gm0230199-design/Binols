// Safe in-memory ZIP container loader (with Auto-Diff for ori+mod pairs)
// & WinOLS (.kp / .olc) GUI bridge.
// Pure Go standard library (archive/zip, zero external dependencies).
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package binols

import (
	"archive/zip"
	"bytes"
	"compress/flate"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

var (
	// ErrZIPProtegido se devuelve cuando una entrada compatible del ZIP requiere contraseña.
	ErrZIPProtegido = errors.New("archivo ZIP protegido por contraseña")
	// ErrZIPClaveIncorrecta se devuelve cuando la contraseña proporcionada no descifra la entrada ZIP.
	ErrZIPClaveIncorrecta = errors.New("contraseña incorrecta para entrada ZIP")
)

const (
	maxZipEntries   = 512
	maxZipEntrySize = 64 * 1024 * 1024 // 64 MiB por entrada (protección Zip Bomb)
)

// ContenidoZIP almacena los archivos ECU detectados dentro de un .zip en memoria.
// Si el .zip contiene un par original + modificado (ej. *.ori + *.mod o orig + stage1),
// OrigNombre/OrigBytes guarda el original y BinNombre/BinBytes guarda el modificado
// para activar el comparador Diff automáticamente.
type ContenidoZIP struct {
	DefNombre string
	DefExt    string
	DefBytes  []byte

	OrigNombre string
	OrigExt    string
	OrigBytes  []byte

	BinNombre string
	BinExt    string
	BinBytes  []byte
}

func esNombreOriginal(base string) bool {
	lo := strings.ToLower(base)
	ext := filepath.Ext(lo)
	if ext == ".ori" {
		return true
	}
	stem := strings.TrimSuffix(lo, ext)
	return strings.Contains(stem, "orig") || strings.Contains(stem, "stock") || strings.Contains(stem, "ori_") || strings.HasSuffix(stem, "_ori") || stem == "ori"
}

func esNombreModificado(base string) bool {
	lo := strings.ToLower(base)
	ext := filepath.Ext(lo)
	if ext == ".mod" {
		return true
	}
	stem := strings.TrimSuffix(lo, ext)
	return strings.Contains(stem, "mod") || strings.Contains(stem, "stage") || strings.Contains(stem, "tun") || strings.Contains(stem, "remap")
}

// zipCryptoState implementa el cifrado tradicional PKWARE (ZipCrypto) en Go puro.
type zipCryptoState struct {
	k0, k1, k2 uint32
}

func nuevoZipCrypto(password string) *zipCryptoState {
	z := &zipCryptoState{
		k0: 0x12345678,
		k1: 0x23456789,
		k2: 0x34567890,
	}
	for i := 0; i < len(password); i++ {
		z.update(password[i])
	}
	return z
}

func (z *zipCryptoState) update(c byte) {
	z.k0 = (z.k0 >> 8) ^ crc32.IEEETable[(z.k0^uint32(c))&0xFF]
	z.k1 = (z.k1 + (z.k0 & 0xFF)) * 134775813 + 1
	z.k2 = (z.k2 >> 8) ^ crc32.IEEETable[(z.k2^uint32(z.k1>>24))&0xFF]
}

func (z *zipCryptoState) streamByte() byte {
	t := uint16(z.k2) | 2
	return byte((uint32(t) * uint32(t^1)) >> 8)
}

func (z *zipCryptoState) decryptBytes(dst, src []byte) {
	for i, b := range src {
		p := b ^ z.streamByte()
		z.update(p)
		dst[i] = p
	}
}

func (z *zipCryptoState) encryptBytes(dst, src []byte) {
	for i, p := range src {
		c := p ^ z.streamByte()
		z.update(p)
		dst[i] = c
	}
}

// leerEntradaZIPConClave lee una entrada ZIP soportando tanto entradas sin cifrar
// como entradas protegidas con PKWARE ZipCrypto (Store y Deflate), aplicando límites anti Zip-Bomb.
func leerEntradaZIPConClave(f *zip.File, password string) ([]byte, error) {
	if f.UncompressedSize64 > maxZipEntrySize {
		return nil, fmt.Errorf("entrada %s excede el límite seguro de %d MB", f.Name, maxZipEntrySize/(1024*1024))
	}
	encrypted := (f.Flags & 0x1) != 0
	if !encrypted {
		rc, err := f.Open()
		if err != nil {
			return nil, err
		}
		defer rc.Close()
		b, err := io.ReadAll(io.LimitReader(rc, maxZipEntrySize+1))
		if err != nil {
			return nil, err
		}
		if len(b) > maxZipEntrySize {
			return nil, fmt.Errorf("entrada %s excede el límite seguro al descomprimir", f.Name)
		}
		return b, nil
	}

	if password == "" {
		return nil, fmt.Errorf("%w: %s", ErrZIPProtegido, filepath.Base(f.Name))
	}
	if f.Method == 99 {
		return nil, fmt.Errorf("entrada %s usa cifrado WinZip AES (no soportado en modo sin dependencias; descomprime con 7-Zip)", filepath.Base(f.Name))
	}
	if f.Method != zip.Store && f.Method != zip.Deflate {
		return nil, fmt.Errorf("entrada cifrada %s usa método de compresión no soportado (%d)", filepath.Base(f.Name), f.Method)
	}

	rawR, err := f.OpenRaw()
	if err != nil {
		return nil, fmt.Errorf("error leyendo entrada cifrada %s: %w", filepath.Base(f.Name), err)
	}
	// 12 bytes de cabecera de cifrado + payload comprimido (acotado contra Zip Bomb)
	raw, err := io.ReadAll(io.LimitReader(rawR, maxZipEntrySize+12+1))
	if err != nil {
		return nil, fmt.Errorf("error leyendo datos cifrados %s: %w", filepath.Base(f.Name), err)
	}
	if len(raw) < 12 {
		return nil, fmt.Errorf("entrada cifrada %s truncada", filepath.Base(f.Name))
	}
	if len(raw) > maxZipEntrySize+12 {
		return nil, fmt.Errorf("entrada cifrada %s excede el límite seguro", filepath.Base(f.Name))
	}

	zc := nuevoZipCrypto(password)
	hdr := make([]byte, 12)
	zc.decryptBytes(hdr, raw[:12])

	// Validación rápida del check byte según especificación APPNOTE PKWARE
	var expectedCheck byte
	if (f.Flags & 0x8) != 0 {
		expectedCheck = byte(f.ModifiedTime >> 8)
	} else {
		expectedCheck = byte(f.CRC32 >> 24)
	}
	if hdr[11] != expectedCheck {
		return nil, fmt.Errorf("%w: %s", ErrZIPClaveIncorrecta, filepath.Base(f.Name))
	}

	payload := make([]byte, len(raw)-12)
	zc.decryptBytes(payload, raw[12:])

	var plain []byte
	if f.Method == zip.Store {
		plain = payload
	} else {
		fr := flate.NewReader(bytes.NewReader(payload))
		plain, err = io.ReadAll(io.LimitReader(fr, maxZipEntrySize+1))
		_ = fr.Close()
		if err != nil {
			return nil, fmt.Errorf("%w (%v)", ErrZIPClaveIncorrecta, err)
		}
		if len(plain) > maxZipEntrySize {
			return nil, fmt.Errorf("entrada %s excede el límite seguro al descomprimir", f.Name)
		}
	}

	if crc32.ChecksumIEEE(plain) != f.CRC32 {
		return nil, fmt.Errorf("%w: CRC-32 no coincide en %s", ErrZIPClaveIncorrecta, filepath.Base(f.Name))
	}
	return plain, nil
}

// AbrirDesdeZIP inspecciona un archivo .zip en memoria (sin extraer a disco)
// y selecciona la definición ECU (.a2l/.xdf/.kp/.olc) y hasta dos imágenes binarias
// (original + modificado para Auto-Diff).
func AbrirDesdeZIP(rutaZip string) (*ContenidoZIP, error) {
	return AbrirDesdeZIPConClave(rutaZip, "")
}

// esRutaZIPIllegal detecta entradas ZIP con path traversal (CWE-22 Zip-Slip),
// rutas absolutas (POSIX/Windows), letras de unidad o bytes nulos.
func esRutaZIPIllegal(name string) bool {
	if name == "" || strings.ContainsRune(name, 0) {
		return true
	}
	norm := strings.ReplaceAll(name, "\\", "/")
	if strings.HasPrefix(norm, "/") {
		return true
	}
	// Letra de unidad Windows (ej. "C:/..." o "C:foo") o prefijo UNC ("//...")
	if len(norm) >= 2 && norm[1] == ':' {
		return true
	}
	for _, seg := range strings.Split(norm, "/") {
		if seg == ".." {
			return true
		}
	}
	return false
}

// AbrirDesdeZIPConClave inspecciona un archivo .zip en memoria soportando entradas
// protegidas con contraseña (PKWARE ZipCrypto, Store y Deflate).
func AbrirDesdeZIPConClave(rutaZip, password string) (*ContenidoZIP, error) {
	zr, err := zip.OpenReader(rutaZip)
	if err != nil {
		return nil, fmt.Errorf("error abriendo ZIP %s: %w", filepath.Base(rutaZip), err)
	}
	defer zr.Close()

	if len(zr.File) > maxZipEntries {
		return nil, fmt.Errorf("archivo ZIP excede el límite seguro de %d entradas", maxZipEntries)
	}

	res := &ContenidoZIP{}
	type binItem struct {
		name string
		ext  string
		data []byte
	}
	var bins []binItem

	readEntry := func(f *zip.File) ([]byte, error) {
		return leerEntradaZIPConClave(f, password)
	}

	for _, f := range zr.File {
		if esRutaZIPIllegal(f.Name) {
			return nil, fmt.Errorf("entrada ZIP rechazada por ruta insegura (Zip-Slip): %q", f.Name)
		}
		if f.FileInfo().IsDir() {
			continue
		}
		base := filepath.Base(f.Name)
		if strings.HasPrefix(base, ".") || strings.Contains(f.Name, "__MACOSX/") {
			continue
		}
		ext := strings.ToLower(filepath.Ext(base))
		switch ext {
		case ".a2l", ".xdf", ".kp", ".olc", ".ols", ".olsx":
			if len(res.DefBytes) == 0 {
				b, err := readEntry(f)
				if err != nil {
					return nil, err
				}
				res.DefNombre = base
				res.DefExt = ext
				res.DefBytes = b
			}
		case ".bin", ".ori", ".mod", ".hex", ".s19", ".s28", ".s29":
			if len(bins) < 2 {
				b, err := readEntry(f)
				if err != nil {
					return nil, err
				}
				bins = append(bins, binItem{name: base, ext: ext, data: b})
			}
		}
	}

	if len(bins) == 1 {
		res.BinNombre, res.BinExt, res.BinBytes = bins[0].name, bins[0].ext, bins[0].data
	} else if len(bins) >= 2 {
		b0, b1 := bins[0], bins[1]
		if esNombreOriginal(b1.name) && !esNombreOriginal(b0.name) {
			b0, b1 = b1, b0
		} else if esNombreModificado(b0.name) && !esNombreModificado(b1.name) {
			b0, b1 = b1, b0
		}
		res.OrigNombre, res.OrigExt, res.OrigBytes = b0.name, b0.ext, b0.data
		res.BinNombre, res.BinExt, res.BinBytes = b1.name, b1.ext, b1.data
	}

	if len(res.DefBytes) == 0 && len(res.BinBytes) == 0 {
		return nil, fmt.Errorf("el ZIP no contiene archivos ECU compatibles (.a2l, .xdf, .ols, .olsx, .kp, .olc, .bin, .ori, .mod, .hex, .s19)")
	}
	return res, nil
}

var (
	reKpAddr = regexp.MustCompile(`(?i)\b0x([0-9a-f]{4,8})\b`)
	reKpDims = regexp.MustCompile(`\b(\d{1,2})\s*[xX]\s*(\d{1,2})\b`)
	reKpUnit = regexp.MustCompile(`\b(rpm|RPM|mbar|bar|mg/str|mg/Hub|Nm|mm3|ms|deg|°|%|km/h|kPa|V|A)\b`)
)

// extraerMetaMapaKp busca metadatos cercanos (dirección 0x..., dimensiones RxC, unidad)
// alrededor de la aparición del nombre de mapa dentro de kp.Cuerpo (para .kp sin cifrar).
func extraerMetaMapaKp(cuerpo []byte, nombre string) (addr *uint64, dims []int, unit string) {
	unit = "kp"
	if len(cuerpo) == 0 || nombre == "" {
		return nil, nil, unit
	}
	idx := bytes.Index(cuerpo, []byte(nombre))
	if idx < 0 {
		return nil, nil, unit
	}
	start := idx
	end := idx + len(nombre) + 128
	if end > len(cuerpo) {
		end = len(cuerpo)
	}
	ventana := string(cuerpo[start:end])

	if m := reKpAddr.FindStringSubmatch(ventana); len(m) == 2 {
		if v, err := strconv.ParseUint(m[1], 16, 64); err == nil {
			addr = &v
		}
	}
	if m := reKpDims.FindStringSubmatch(ventana); len(m) == 3 {
		r, err1 := strconv.Atoi(m[1])
		c, err2 := strconv.Atoi(m[2])
		if err1 == nil && err2 == nil && r > 0 && c > 0 && r <= 64 && c <= 64 {
			dims = []int{r, c}
		}
	}
	if m := reKpUnit.FindStringSubmatch(ventana); len(m) == 2 {
		unit = m[1]
	}
	return addr, dims, unit
}

// EcuDesdeKp convierte un Map Pack WinOLS (.kp) analizado por LeerKp en un
// modelo Ecu navegable dentro de la interfaz de binols. Prioriza el parser binario
// estructural (ParsearEcuDesdeKpBinario: v1xx inline, v2xx/3xx/5xx/8xx ZIP "intern")
// y solo usa el fallback textual para archivos sintéticos antiguos sin bloques Kennfeld.
func EcuDesdeKp(kp *Kp, nombreArchivo string) *Ecu {
	if kp != nil && len(kp.Cuerpo) > 0 {
		// Reconstruir slice completo si kp.Raw está presente o buscar 0x11883377 en Cuerpo
		src := kp.Raw
		if len(src) == 0 {
			src = kp.Cuerpo
		}
		if ecuBin, ok := ParsearEcuDesdeKpBinario(src, nombreArchivo); ok && len(ecuBin.Caracteristicas) > 0 {
			return ecuBin
		}
	}
	nombre := strings.TrimSpace(kp.Nombre)
	if nombre == "" {
		nombre = strings.TrimSuffix(filepath.Base(nombreArchivo), filepath.Ext(nombreArchivo))
	}
	ecu := &Ecu{
		Nombre: nombre + " (WinOLS .kp)",
	}
	for _, m := range kp.Mapas {
		addr, dims, unit := extraerMetaMapaKp(kp.Cuerpo, m)
		ecu.Caracteristicas = append(ecu.Caracteristicas, Characteristic{
			Nombre:    m,
			Address:   addr,
			Format:    FormatUWord,
			ByteOrder: "MSB_FIRST",
			Dims:      dims,
			Unit:      unit,
		})
	}
	return ecu
}

// LeerArchivoPropietario carga un archivo WinOLS .kp o .olc desde disco (o bytes)
// devolviendo un modelo Ecu opcional (para .kp) y un resumen textual completo.
func LeerArchivoPropietario(ruta string, dataOpt []byte) (ecu *Ecu, resumen string, err error) {
	data := dataOpt
	if len(data) == 0 {
		data, err = os.ReadFile(ruta)
		if err != nil {
			return nil, "", err
		}
	}
	ext := strings.ToLower(filepath.Ext(ruta))
	switch ext {
	case ".olc":
		olc, err := LeerOlc(data)
		if err != nil {
			return nil, "", err
		}
		return nil, ResumenOlc(olc), nil
	case ".kp":
		if ecuBin, ok := ParsearEcuDesdeKpBinario(data, ruta); ok {
			res := fmt.Sprintf("Map Pack WinOLS (.kp): %s — %d mapas binarios extraídos", ecuBin.Nombre, len(ecuBin.Caracteristicas))
			if kp, errK := LeerKp(data); errK == nil {
				res = fmt.Sprintf("Proyecto WinOLS (.kp): %s (v%s) — %d mapas con dirección real", kp.Nombre, kp.Version, len(ecuBin.Caracteristicas))
			}
			return ecuBin, res, nil
		}
		kp, err := LeerKp(data)
		if err != nil {
			return nil, "", err
		}
		return EcuDesdeKp(kp, ruta), ResumenKp(kp), nil
	case ".ols", ".olsx":
		proy, err := LeerProyectoOLS(data, ruta, "")
		if err != nil {
			return nil, "", err
		}
		return proy.Ecu, proy.Resumen, nil
	default:
		return nil, "", fmt.Errorf("extensión propietaria no soportada: %s", ext)
	}
}
