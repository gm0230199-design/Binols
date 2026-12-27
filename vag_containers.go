// Clean-room pure-Go VAG Flash Container extractor (.frf / .sgo / .odx / .odx-f)
// built from open specifications (ISO 22901-1 ODX-F XML, ZIP, AES-128-CBC, LZSS).
//
// ZERO proprietary vendor keys are bundled or hardcoded in Binols:
// users supply their own XOR / AES-128 keys locally, persisted securely via Windows DPAPI.
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package binols

import (
	"archive/zip"
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

const (
	maxVAGContainerBytes = 64 * 1024 * 1024 // 64 MiB anti-bomb limit
	maxVAGBlockBytes     = 32 * 1024 * 1024 // 32 MiB max single flash block
)

var (
	ErrVAGNeedsXORKey = errors.New("archivo .frf ofuscado: requiere clave XOR BYO del usuario para des-ofuscar el contenedor ZIP")
	ErrVAGNeedsAESKey = errors.New("bloque flash cifrado: proporciona clave AES-128 (32 hex) e IV opcional (32 hex) para descifrar")
)

// VAGKeyProfile almacena claves BYO suministradas localmente por el usuario (jamás embebidas en Binols).
type VAGKeyProfile struct {
	XORKeyHex string `json:"xor_key_hex,omitempty"`
	AESKeyHex string `json:"aes_key_hex,omitempty"`
	AESIVHex  string `json:"aes_iv_hex,omitempty"`
}

// VAGFlashBlock representa un segmento de flash extraído desde ODX-F / FRF / SGO.
type VAGFlashBlock struct {
	Name             string
	StartAddr        uint64
	UncompressedSize uint64
	Encrypted        bool
	Compressed       bool
	Decrypted        bool
	Decompressed     bool
	MethodCode       string
	Data             []byte
	SHA256           string
}

// VAGExtractResult resume el resultado de extraer un contenedor VAG (.frf/.sgo/.odx).
type VAGExtractResult struct {
	Format     string // "FRF" | "SGO" | "ODX"
	SourceName string
	PartNumber string
	SWVersion  string
	EcuName    string
	Blocks     []VAGFlashBlock
	Warnings   []string
}

// EnsamblarImagenMemoria convierte los bloques flash extraídos en una MemoryImage lista para Binols.
func (r *VAGExtractResult) EnsamblarImagenMemoria() *MemoryImage {
	if r == nil || len(r.Blocks) == 0 {
		return nil
	}
	var segs []Segmento
	nextAddr := uint64(0)
	for _, blk := range r.Blocks {
		if len(blk.Data) == 0 {
			continue
		}
		addr := blk.StartAddr
		if addr == 0 && len(segs) > 0 {
			addr = nextAddr
		}
		segs = append(segs, Segmento{
			Inicio: addr,
			Bytes:  append([]byte(nil), blk.Data...),
		})
		if end := addr + uint64(len(blk.Data)); end > nextAddr {
			nextAddr = end
		}
	}
	if len(segs) == 0 {
		return nil
	}
	sort.Slice(segs, func(i, j int) bool { return segs[i].Inicio < segs[j].Inicio })
	return &MemoryImage{Segmentos: segs}
}

// --- Gestión local cifrada con DPAPI para claves BYO del usuario ---

type persistedVAGKeys struct {
	EncryptedJSONB64 string `json:"encrypted_vag_keys_dpapi,omitempty"`
}

func rutaVAGKeyStoreDefecto() string {
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		base = os.TempDir()
	}
	return filepath.Join(base, "binols", "vag_keys_dpapi.json")
}

// GuardarClavesVAGDPAPI cifra las claves BYO del usuario usando DPAPI (usuario Windows actual) y las guarda en disco.
func GuardarClavesVAGDPAPI(ruta string, prof VAGKeyProfile) error {
	if strings.TrimSpace(ruta) == "" {
		ruta = rutaVAGKeyStoreDefecto()
	}
	raw, err := json.Marshal(prof)
	if err != nil {
		return err
	}
	enc, err := ProtectSecretDPAPI(raw)
	if err != nil {
		return err
	}
	disk := persistedVAGKeys{
		EncryptedJSONB64: base64.StdEncoding.EncodeToString(enc),
	}
	out, err := json.MarshalIndent(disk, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(ruta), 0700); err != nil {
		return err
	}
	return os.WriteFile(ruta, out, 0600)
}

// CargarClavesVAGDPAPI recupera y descifra localmente las claves BYO del usuario.
func CargarClavesVAGDPAPI(ruta string) (VAGKeyProfile, error) {
	if strings.TrimSpace(ruta) == "" {
		ruta = rutaVAGKeyStoreDefecto()
	}
	b, err := os.ReadFile(ruta)
	if err != nil {
		return VAGKeyProfile{}, err
	}
	var disk persistedVAGKeys
	if err := json.Unmarshal(b, &disk); err != nil {
		return VAGKeyProfile{}, err
	}
	if disk.EncryptedJSONB64 == "" {
		return VAGKeyProfile{}, nil
	}
	enc, err := base64.StdEncoding.DecodeString(disk.EncryptedJSONB64)
	if err != nil {
		return VAGKeyProfile{}, err
	}
	plain, err := UnprotectSecretDPAPI(enc)
	if err != nil {
		return VAGKeyProfile{}, err
	}
	var prof VAGKeyProfile
	if err := json.Unmarshal(plain, &prof); err != nil {
		return VAGKeyProfile{}, err
	}
	return prof, nil
}

// --- Transformaciones criptográficas / compresión estándar (XOR, AES-128-CBC, LZSS) ---

func parseHexKeyClean(s string) ([]byte, error) {
	clean := strings.NewReplacer(" ", "", "-", "", ":", "", "\r", "", "\n", "", "\t", "").Replace(strings.TrimSpace(s))
	clean = strings.TrimPrefix(strings.TrimPrefix(clean, "0x"), "0X")
	if clean == "" {
		return nil, nil
	}
	return hex.DecodeString(clean)
}

// AplicarXORCiclico aplica una clave XOR repetida de forma segura sin modificar el slice original.
func AplicarXORCiclico(data, key []byte) []byte {
	if len(key) == 0 || len(data) == 0 {
		return append([]byte(nil), data...)
	}
	out := make([]byte, len(data))
	kn := len(key)
	for i, b := range data {
		out[i] = b ^ key[i%kn]
	}
	return out
}

// DescifrarAES128CBC descifra un bloque flash AES-128-CBC (si IV es vacío usa 16 ceros; tolera PKCS#7 o sin padding).
func DescifrarAES128CBC(ciphertext, key, iv []byte) ([]byte, error) {
	if len(key) != 16 {
		return nil, fmt.Errorf("clave AES-128 debe tener 16 bytes (obtenidos %d)", len(key))
	}
	if len(ciphertext) == 0 || len(ciphertext)%aes.BlockSize != 0 {
		return nil, fmt.Errorf("tamaño de bloque AES-CBC no es múltiplo de 16 (%d B)", len(ciphertext))
	}
	ivUse := make([]byte, aes.BlockSize)
	if len(iv) >= aes.BlockSize {
		copy(ivUse, iv[:aes.BlockSize])
	}
	blk, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	out := make([]byte, len(ciphertext))
	cipher.NewCBCDecrypter(blk, ivUse).CryptBlocks(out, ciphertext)
	return out, nil
}

// DescomprimirLZSSVAG descomprime un flujo LZSS clásico (ventana de 4096 B, 12-bit pos / 4-bit len + 3,
// byte de flags LSB-first: bit=1 literal, bit=0 referencia de 2 bytes) usado en bloques ECU flash.
func DescomprimirLZSSVAG(src []byte, expectedSize int) ([]byte, error) {
	if len(src) == 0 {
		return nil, nil
	}
	if expectedSize > maxVAGBlockBytes {
		return nil, fmt.Errorf("tamaño descomprimido excede límite seguro (%d B)", expectedSize)
	}
	const (
		winSize = 4096
		winMask = winSize - 1
		minLen  = 3
	)
	var win [winSize]byte
	winPos := 0
	capHint := expectedSize
	if capHint <= 0 || capHint > 4*1024*1024 {
		capHint = len(src) * 2
	}
	out := make([]byte, 0, capHint)

	i := 0
	for i < len(src) {
		flags := src[i]
		i++
		for bit := 0; bit < 8 && i < len(src); bit++ {
			if expectedSize > 0 && len(out) >= expectedSize {
				return out, nil
			}
			if (flags & (1 << uint(bit))) != 0 {
				b := src[i]
				i++
				out = append(out, b)
				win[winPos] = b
				winPos = (winPos + 1) & winMask
			} else {
				if i+1 >= len(src) {
					break
				}
				lo := int(src[i])
				hi := int(src[i+1])
				i += 2
				dist := ((hi & 0xF0) << 4) | lo
				length := (hi & 0x0F) + minLen
				if dist == 0 {
					dist = 1
				}
				for k := 0; k < length; k++ {
					if expectedSize > 0 && len(out) >= expectedSize {
						break
					}
					srcPos := (winPos - dist) & winMask
					b := win[srcPos]
					out = append(out, b)
					win[winPos] = b
					winPos = (winPos + 1) & winMask
					if len(out) > maxVAGBlockBytes {
						return nil, fmt.Errorf("descompresión LZSS excedió límite de seguridad")
					}
				}
			}
		}
	}
	return out, nil
}

// ComprimirLZSSVAG comprime bytes con el mismo esquema LZSS (ventana 4096 B, 12-bit dist / 4-bit len+3).
func ComprimirLZSSVAG(src []byte) []byte {
	if len(src) == 0 {
		return nil
	}
	const (
		maxDist = 4095
		minLen  = 3
		maxLen  = 18
	)
	out := make([]byte, 0, len(src))
	i := 0
	for i < len(src) {
		flagPos := len(out)
		out = append(out, 0)
		var flags byte
		for bit := 0; bit < 8 && i < len(src); bit++ {
			bestLen := 0
			bestDist := 0
			startSearch := i - maxDist
			if startSearch < 0 {
				startSearch = 0
			}
			for j := i - 1; j >= startSearch; j-- {
				if src[j] != src[i] {
					continue
				}
				l := 1
				for l < maxLen && i+l < len(src) && src[j+l] == src[i+l] {
					l++
				}
				if l >= minLen && l > bestLen {
					bestLen = l
					bestDist = i - j
					if bestLen == maxLen {
						break
					}
				}
			}
			if bestLen >= minLen {
				lo := byte(bestDist & 0xFF)
				hi := byte(((bestDist >> 4) & 0xF0) | ((bestLen - minLen) & 0x0F))
				out = append(out, lo, hi)
				i += bestLen
			} else {
				flags |= 1 << uint(bit)
				out = append(out, src[i])
				i++
			}
		}
		out[flagPos] = flags
	}
	return out
}

// --- Parser ISO 22901-1 ODX-F (.odx / .odx-f) ---

type odxXMLNode struct {
	XMLName xml.Name
	Attrs   []xml.Attr   `xml:",any,attr"`
	Text    string       `xml:",chardata"`
	Nodes   []odxXMLNode `xml:",any"`
}

func (n *odxXMLNode) attr(name string) string {
	for _, a := range n.Attrs {
		if strings.EqualFold(a.Name.Local, name) {
			return strings.TrimSpace(a.Value)
		}
	}
	return ""
}

func (n *odxXMLNode) childText(local string) string {
	for i := range n.Nodes {
		if strings.EqualFold(n.Nodes[i].XMLName.Local, local) {
			return strings.TrimSpace(n.Nodes[i].Text)
		}
	}
	return ""
}

func parseHexUint64Flex(s string) uint64 {
	s = strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(s), "0x"), "0X"))
	if s == "" {
		return 0
	}
	v, err := strconv.ParseUint(s, 16, 64)
	if err != nil {
		v, _ = strconv.ParseUint(s, 10, 64)
	}
	return v
}

func decodificarPayloadODX(txt string) ([]byte, error) {
	clean := strings.Map(func(r rune) rune {
		if r == ' ' || r == '\n' || r == '\r' || r == '\t' {
			return -1
		}
		return r
	}, txt)
	if clean == "" {
		return nil, nil
	}
	// Intentar hex primero (estándar ODX-F <DATA>)
	if len(clean)%2 == 0 {
		if b, err := hex.DecodeString(clean); err == nil {
			return b, nil
		}
	}
	// Fallback base64
	return base64.StdEncoding.DecodeString(clean)
}

func postProcesarBloqueVAG(blk *VAGFlashBlock, keys VAGKeyProfile) []string {
	var warns []string
	aesKey, _ := parseHexKeyClean(keys.AESKeyHex)
	aesIV, _ := parseHexKeyClean(keys.AESIVHex)

	if blk.Encrypted {
		if len(aesKey) == 16 {
			if dec, err := DescifrarAES128CBC(blk.Data, aesKey, aesIV); err == nil {
				blk.Data = dec
				blk.Decrypted = true
			} else {
				warns = append(warns, fmt.Sprintf("Bloque %s: error AES-128-CBC (%v)", blk.Name, err))
			}
		} else {
			warns = append(warns, fmt.Sprintf("Bloque %s cifrado (método %s): sin clave AES-128 BYO", blk.Name, blk.MethodCode))
		}
	}
	if blk.Compressed && (!blk.Encrypted || blk.Decrypted) {
		if dec, err := DescomprimirLZSSVAG(blk.Data, int(blk.UncompressedSize)); err == nil && len(dec) > 0 {
			blk.Data = dec
			blk.Decompressed = true
		} else if err != nil {
			warns = append(warns, fmt.Sprintf("Bloque %s: aviso LZSS (%v)", blk.Name, err))
		}
	}
	if blk.UncompressedSize > 0 && uint64(len(blk.Data)) > blk.UncompressedSize && (blk.Decrypted || blk.Decompressed) {
		blk.Data = blk.Data[:blk.UncompressedSize]
	}
	blk.SHA256 = sha256HexBytes(blk.Data)
	return warns
}

// ExtraerODXBytes analiza un documento XML ODX-F (ISO 22901) extrayendo bloques flash, direcciones y metadatos.
func ExtraerODXBytes(xmlData []byte, sourceName string, keys VAGKeyProfile) (*VAGExtractResult, error) {
	if len(xmlData) == 0 {
		return nil, fmt.Errorf("documento ODX vacío")
	}
	var root odxXMLNode
	if err := xml.Unmarshal(xmlData, &root); err != nil {
		return nil, fmt.Errorf("XML ODX inválido: %w", err)
	}
	res := &VAGExtractResult{
		Format:     "ODX",
		SourceName: filepath.Base(sourceName),
	}

	type segMeta struct {
		startAddr uint64
		uncompSz  uint64
		method    string
	}
	metaByRef := make(map[string]segMeta)
	type flashDataRec struct {
		id         string
		name       string
		method     string
		rawPayload []byte
	}
	var flashRecs []flashDataRec

	var walk func(n *odxXMLNode)
	walk = func(n *odxXMLNode) {
		loc := strings.ToUpper(n.XMLName.Local)
		switch loc {
		case "IDENT-VALUE":
			v := strings.TrimSpace(n.Text)
			if v != "" && res.PartNumber == "" && len(v) >= 6 && len(v) <= 24 {
				res.PartNumber = v
			}
		case "ECU-MEM":
			if sn := n.childText("SHORT-NAME"); sn != "" && res.EcuName == "" {
				res.EcuName = sn
			}
		case "SESSION":
			if sn := n.childText("SHORT-NAME"); sn != "" && res.SWVersion == "" {
				res.SWVersion = sn
			}
		case "DATABLOCK":
			var refID, method string
			var startAddr, uncompSz uint64
			for i := range n.Nodes {
				ch := &n.Nodes[i]
				cLoc := strings.ToUpper(ch.XMLName.Local)
				switch cLoc {
				case "FLASHDATA-REF":
					refID = ch.attr("ID-REF")
				case "SEGMENTS":
					for j := range ch.Nodes {
						seg := &ch.Nodes[j]
						if strings.EqualFold(seg.XMLName.Local, "SEGMENT") {
							if s := seg.childText("SOURCE-START-ADDRESS"); s != "" && startAddr == 0 {
								startAddr = parseHexUint64Flex(s)
							}
							if u := seg.childText("UNCOMPRESSED-SIZE"); u != "" {
								uncompSz += parseHexUint64Flex(u)
							}
							if m := seg.childText("ENCRYPT-COMPRESS-METHOD"); m != "" && method == "" {
								method = m
							}
						}
					}
				}
			}
			if refID != "" {
				metaByRef[refID] = segMeta{startAddr: startAddr, uncompSz: uncompSz, method: method}
			}
		case "FLASHDATA":
			id := n.attr("ID")
			name := n.childText("SHORT-NAME")
			if name == "" {
				name = id
			}
			method := n.childText("ENCRYPT-COMPRESS-METHOD")
			dataTxt := n.childText("DATA")
			if dataTxt != "" {
				if raw, err := decodificarPayloadODX(dataTxt); err == nil && len(raw) > 0 {
					flashRecs = append(flashRecs, flashDataRec{
						id:         id,
						name:       name,
						method:     method,
						rawPayload: raw,
					})
				}
			}
		}
		for i := range n.Nodes {
			walk(&n.Nodes[i])
		}
	}
	walk(&root)

	for idx, fr := range flashRecs {
		sm := metaByRef[fr.id]
		method := fr.method
		if method == "" {
			method = sm.method
		}
		mCode := parseHexUint64Flex(method)
		// Convención ISO 22901 / UDS 0x34 DataFormatIdentifier: nibble alto = compresión, nibble bajo = cifrado
		comp := ((mCode >> 4) & 0x0F) != 0
		enc := (mCode & 0x0F) != 0
		if strings.Contains(strings.ToUpper(method), "AES") {
			enc = true
		}
		if strings.Contains(strings.ToUpper(method), "LZSS") {
			comp = true
		}
		blkName := fr.name
		if blkName == "" {
			blkName = fmt.Sprintf("BLOCK_%02d", idx)
		}
		blk := VAGFlashBlock{
			Name:             blkName,
			StartAddr:        sm.startAddr,
			UncompressedSize: sm.uncompSz,
			Encrypted:        enc,
			Compressed:       comp,
			MethodCode:       method,
			Data:             fr.rawPayload,
		}
		res.Warnings = append(res.Warnings, postProcesarBloqueVAG(&blk, keys)...)
		res.Blocks = append(res.Blocks, blk)
	}
	if len(res.Blocks) == 0 {
		return nil, fmt.Errorf("no se encontraron bloques <FLASHDATA> en el archivo ODX")
	}
	return res, nil
}

// ExtraerFRFBytes procesa un contenedor .frf (ZIP directo o des-ofuscado con clave XOR BYO del usuario)
// y extrae todos los bloques flash del ODX-F embebido.
func ExtraerFRFBytes(data []byte, sourceName string, keys VAGKeyProfile) (*VAGExtractResult, error) {
	if len(data) < 32 {
		return nil, fmt.Errorf("archivo .frf demasiado pequeño (%d B)", len(data))
	}
	if len(data) > maxVAGContainerBytes {
		return nil, fmt.Errorf("archivo .frf excede límite seguro (%d MiB)", maxVAGContainerBytes/(1024*1024))
	}
	zipData := data
	isZip := len(zipData) >= 4 && zipData[0] == 'P' && zipData[1] == 'K' && (zipData[2] == 0x03 || zipData[2] == 0x05)
	if !isZip {
		xorKey, err := parseHexKeyClean(keys.XORKeyHex)
		if err != nil {
			return nil, fmt.Errorf("clave XOR hex inválida: %w", err)
		}
		if len(xorKey) == 0 {
			return nil, ErrVAGNeedsXORKey
		}
		zipData = AplicarXORCiclico(data, xorKey)
		isZip = len(zipData) >= 4 && zipData[0] == 'P' && zipData[1] == 'K' && (zipData[2] == 0x03 || zipData[2] == 0x05)
		if !isZip {
			return nil, fmt.Errorf("des-ofuscación XOR no produjo una cabecera ZIP 'PK' válida (verifica tu clave XOR BYO)")
		}
	}

	zr, err := zip.NewReader(bytes.NewReader(zipData), int64(len(zipData)))
	if err != nil {
		return nil, fmt.Errorf("contenedor ZIP interno .frf inválido: %w", err)
	}
	for _, f := range zr.File {
		low := strings.ToLower(f.Name)
		if strings.HasSuffix(low, ".odx") || strings.HasSuffix(low, ".odx-f") || strings.HasSuffix(low, ".xml") {
			rc, errO := f.Open()
			if errO != nil {
				continue
			}
			xmlBytes, errR := io.ReadAll(io.LimitReader(rc, maxVAGContainerBytes))
			_ = rc.Close()
			if errR != nil {
				continue
			}
			res, errODX := ExtraerODXBytes(xmlBytes, f.Name, keys)
			if errODX == nil {
				res.Format = "FRF"
				res.SourceName = filepath.Base(sourceName)
				return res, nil
			}
		}
	}
	return nil, fmt.Errorf("no se encontró ningún documento .odx/.odx-f válido dentro del archivo .frf")
}

// ExtraerSGOBytes analiza un archivo flash .sgo (cabecera "SGML" o tabla de bloques VAG legacy)
// aplicando opcionalmente clave XOR/AES-128 BYO y descompresión LZSS.
func ExtraerSGOBytes(data []byte, sourceName string, keys VAGKeyProfile) (*VAGExtractResult, error) {
	if len(data) < 32 {
		return nil, fmt.Errorf("archivo .sgo demasiado pequeño (%d B)", len(data))
	}
	if len(data) > maxVAGContainerBytes {
		return nil, fmt.Errorf("archivo .sgo excede límite seguro")
	}
	// Formato estructurado limpio SGO: magic "SGML" (4B) + flags(u32) + blockCount(u32) + partNo(16B) + swVer(8B)
	// seguido de blockCount descriptores [addr u32][rawLen u32][uncompLen u32][method u32][data...]
	if bytes.HasPrefix(data, []byte("SGML")) && len(data) >= 36 {
		blkCnt := int(binary.LittleEndian.Uint32(data[8:12]))
		partNo := strings.TrimRight(string(data[12:28]), "\x00 ")
		swVer := strings.TrimRight(string(data[28:36]), "\x00 ")
		if blkCnt > 0 && blkCnt <= 64 {
			pos := 36
			res := &VAGExtractResult{
				Format:     "SGO",
				SourceName: filepath.Base(sourceName),
				PartNumber: partNo,
				SWVersion:  swVer,
				EcuName:    "VAG SGO",
			}
			xorKey, _ := parseHexKeyClean(keys.XORKeyHex)
			for i := 0; i < blkCnt && pos+16 <= len(data); i++ {
				addr := uint64(binary.LittleEndian.Uint32(data[pos : pos+4]))
				rawLen := int(binary.LittleEndian.Uint32(data[pos+4 : pos+8]))
				uncompLen := uint64(binary.LittleEndian.Uint32(data[pos+8 : pos+12]))
				method := binary.LittleEndian.Uint32(data[pos+12 : pos+16])
				pos += 16
				if rawLen <= 0 || pos+rawLen > len(data) {
					break
				}
				payload := append([]byte(nil), data[pos:pos+rawLen]...)
				pos += rawLen
				if len(xorKey) > 0 && (method&0x100) != 0 {
					payload = AplicarXORCiclico(payload, xorKey)
				}
				blk := VAGFlashBlock{
					Name:             fmt.Sprintf("SGO_BLK_%02d", i),
					StartAddr:        addr,
					UncompressedSize: uncompLen,
					Encrypted:        (method & 0x0F) != 0,
					Compressed:       ((method >> 4) & 0x0F) != 0,
					MethodCode:       fmt.Sprintf("0x%02X", method&0xFF),
					Data:             payload,
				}
				res.Warnings = append(res.Warnings, postProcesarBloqueVAG(&blk, keys)...)
				res.Blocks = append(res.Blocks, blk)
			}
			if len(res.Blocks) > 0 {
				return res, nil
			}
		}
	}

	// Fallback para variantes SGO con cabecera propietaria: extraer payload tras XOR opcional del usuario
	payload := data
	if xorKey, err := parseHexKeyClean(keys.XORKeyHex); err == nil && len(xorKey) > 0 {
		payload = AplicarXORCiclico(data, xorKey)
	}
	res := &VAGExtractResult{
		Format:     "SGO",
		SourceName: filepath.Base(sourceName),
		EcuName:    "VAG SGO Raw",
		Blocks: []VAGFlashBlock{
			{
				Name:   "SGO_RAW_IMAGE",
				Data:   append([]byte(nil), payload...),
				SHA256: sha256HexBytes(payload),
			},
		},
	}
	return res, nil
}

// ExtraerContenedorVAG detecta por extensión o cabecera (.frf / .sgo / .odx / .odx-f) y extrae el contenedor flash.
func ExtraerContenedorVAG(ruta string, keys VAGKeyProfile) (*VAGExtractResult, error) {
	data, err := os.ReadFile(ruta)
	if err != nil {
		return nil, err
	}
	ext := strings.ToLower(filepath.Ext(ruta))
	switch {
	case ext == ".frf":
		return ExtraerFRFBytes(data, ruta, keys)
	case ext == ".sgo":
		return ExtraerSGOBytes(data, ruta, keys)
	case ext == ".odx" || ext == ".odx-f" || ext == ".xml" || bytes.Contains(data[:minIntOLS(len(data), 128)], []byte("<ODX")):
		return ExtraerODXBytes(data, ruta, keys)
	default:
		if len(data) >= 4 && data[0] == 'P' && data[1] == 'K' {
			return ExtraerFRFBytes(data, ruta, keys)
		}
		return ExtraerSGOBytes(data, ruta, keys)
	}
}
