package binols

import (
	"archive/zip"
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

func TestCJKAndWin1252Decoding(t *testing.T) {
	// 1) Shift_JIS (Toyota/Denso): "燃料噴射量" = 94 52 97 BF 95 AC 8E CB 97 CA
	sjis := []byte{0x94, 0x52, 0x97, 0xBF, 0x95, 0xAC, 0x8E, 0xCB, 0x97, 0xCA}
	if got := DecodificarTextoWinOLS(sjis); got != "燃料噴射量" {
		t.Errorf("Shift_JIS decode = %q, want '燃料噴射量'", got)
	}
	// 2) GBK: "喷油量" = C5 E7 D3 CD C1 BF
	gbk := []byte{0xC5, 0xE7, 0xD3, 0xCD, 0xC1, 0xBF}
	if got := DecodificarTextoWinOLS(gbk); got != "喷油量" {
		t.Errorf("GBK decode = %q, want '喷油量'", got)
	}
	// 3) EUC-KR: "연료분사량" = BF E2 B7 E1 BA FC BB E7 B7 AE
	euckr := []byte{0xBF, 0xE2, 0xB7, 0xE1, 0xBA, 0xFC, 0xBB, 0xE7, 0xB7, 0xAE}
	if got := DecodificarTextoWinOLS(euckr); got != "연료분사량" {
		t.Errorf("EUC-KR decode = %q, want '연료분사량'", got)
	}
	// 4) Windows-1252 alemán DAMOS: "Zündwinkel °KW" (ü = 0xFC, ° = 0xB0)
	w1252 := []byte{'Z', 0xFC, 'n', 'd', 'w', 'i', 'n', 'k', 'e', 'l', ' ', 0xB0, 'K', 'W'}
	if got := DecodificarTextoWinOLS(w1252); got != "Zündwinkel °KW" {
		t.Errorf("Win1252 decode = %q, want 'Zündwinkel °KW'", got)
	}
}

func TestVAGFRFAndODXPipelineXOR_ZIP_AES_LZSS_AndDPAPI(t *testing.T) {
	// 1) Round-trip LZSS puro
	plainROM := bytes.Repeat([]byte{0x11, 0x22, 0x33, 0x44, 0x55, 0x66, 0x77, 0x88}, 512) // 4096 B
	comp := ComprimirLZSSVAG(plainROM)
	if len(comp) >= len(plainROM) {
		t.Fatalf("LZSS debería comprimir patrón repetitivo: comp=%d orig=%d", len(comp), len(plainROM))
	}
	decomp, err := DescomprimirLZSSVAG(comp, len(plainROM))
	if err != nil || !bytes.Equal(decomp, plainROM) {
		t.Fatalf("LZSS round-trip falló: err=%v len=%d", err, len(decomp))
	}

	// 2) Cifrar bloque comprimido con AES-128-CBC (clave BYO de prueba) y empaquetar en ODX-F -> ZIP -> XOR (.frf)
	aesKey := []byte{0x01, 0x23, 0x45, 0x67, 0x89, 0xAB, 0xCD, 0xEF, 0x10, 0x32, 0x54, 0x76, 0x98, 0xBA, 0xDC, 0xFE}
	aesIV := []byte{0xAA, 0xBB, 0xCC, 0xDD, 0x00, 0x11, 0x22, 0x33, 0x44, 0x55, 0x66, 0x77, 0x88, 0x99, 0xEE, 0xFF}
	padded := append([]byte(nil), comp...)
	for len(padded)%16 != 0 {
		padded = append(padded, 0x00)
	}
	blk, _ := aes.NewCipher(aesKey)
	ct := make([]byte, len(padded))
	cipher.NewCBCEncrypter(blk, aesIV).CryptBlocks(ct, padded)

	odxXML := `<ODX><FLASH><ECU-MEMS><ECU-MEM><SHORT-NAME>MED17_5_TEST</SHORT-NAME><MEM>
	<SESSIONS><SESSION><SHORT-NAME>FL_06J906026AB_9970</SHORT-NAME><EXPECTED-IDENTS><EXPECTED-IDENT><IDENT-VALUES><IDENT-VALUE>06J906026AB</IDENT-VALUE></IDENT-VALUES></EXPECTED-IDENT></EXPECTED-IDENTS></SESSION></SESSIONS>
	<DATABLOCKS><DATABLOCK><SHORT-NAME>FD_CAL</SHORT-NAME><FLASHDATA-REF ID-REF="FD_01"/><SEGMENTS><SEGMENT><SOURCE-START-ADDRESS>00080000</SOURCE-START-ADDRESS><UNCOMPRESSED-SIZE>1000</UNCOMPRESSED-SIZE><ENCRYPT-COMPRESS-METHOD>11</ENCRYPT-COMPRESS-METHOD></SEGMENT></SEGMENTS></DATABLOCK></DATABLOCKS>
	<FLASHDATAS><FLASHDATA ID="FD_01"><SHORT-NAME>CAL_MAIN</SHORT-NAME><ENCRYPT-COMPRESS-METHOD>11</ENCRYPT-COMPRESS-METHOD><DATA>` + strings.ToUpper(hex.EncodeToString(ct)) + `</DATA></FLASHDATA></FLASHDATAS>
	</MEM></ECU-MEM></ECU-MEMS></FLASH></ODX>`

	var zipBuf bytes.Buffer
	zw := zip.NewWriter(&zipBuf)
	fw, _ := zw.Create("FL_06J906026AB.odx")
	_, _ = fw.Write([]byte(odxXML))
	_ = zw.Close()

	xorKey := []byte{0x5A, 0xA5, 0x3C, 0xC3}
	frfObf := AplicarXORCiclico(zipBuf.Bytes(), xorKey)

	// Sin clave XOR debe rechazar limpiamente con ErrVAGNeedsXORKey
	if _, errNoKey := ExtraerFRFBytes(frfObf, "test.frf", VAGKeyProfile{}); errNoKey == nil {
		t.Fatalf("se esperaba ErrVAGNeedsXORKey sin clave BYO")
	}

	// Con claves BYO guardadas/cargadas vía Windows DPAPI
	ksPath := filepath.Join(t.TempDir(), "vag_keys.json")
	prof := VAGKeyProfile{
		XORKeyHex: hex.EncodeToString(xorKey),
		AESKeyHex: hex.EncodeToString(aesKey),
		AESIVHex:  hex.EncodeToString(aesIV),
	}
	if err := GuardarClavesVAGDPAPI(ksPath, prof); err != nil {
		t.Fatalf("GuardarClavesVAGDPAPI falló: %v", err)
	}
	loadedProf, err := CargarClavesVAGDPAPI(ksPath)
	if err != nil || loadedProf.AESKeyHex != prof.AESKeyHex {
		t.Fatalf("CargarClavesVAGDPAPI falló: err=%v prof=%+v", err, loadedProf)
	}

	res, err := ExtraerFRFBytes(frfObf, "FL_06J906026AB.frf", loadedProf)
	if err != nil {
		t.Fatalf("ExtraerFRFBytes falló: %v", err)
	}
	if res.Format != "FRF" || len(res.Blocks) != 1 || !res.Blocks[0].Decrypted || !res.Blocks[0].Decompressed {
		t.Fatalf("resultado FRF inesperado: %+v", res)
	}
	if !bytes.Equal(res.Blocks[0].Data, plainROM) {
		t.Fatalf("payload extraído no coincide con plainROM (len=%d vs %d)", len(res.Blocks[0].Data), len(plainROM))
	}
	img := res.EnsamblarImagenMemoria()
	if img == nil || img.Segmentos[0].Inicio != 0x80000 {
		t.Fatalf("EnsamblarImagenMemoria dirección inesperada: %+v", img)
	}
}

func TestOLSExportRoundTripAndHonestWarnings(t *testing.T) {
	orig := make([]byte, 8192)
	for i := range orig {
		orig[i] = byte((i * 7) & 0xFF)
	}
	mod := append([]byte(nil), orig...)
	binary.LittleEndian.PutUint16(mod[0x400:], 2500)

	addr := uint64(0x400)
	axX := uint64(0x300)
	ecu := &Ecu{
		Nombre: "ME7_EXPORT",
		CompuMethods: map[string]CompuMethod{
			"CM_BOOST": {Nombre: "CM_BOOST", ConversionType: "LINEAR", Unit: "mbar", CoeffsLinear: [2]float64{0.1, 0}, TieneLinear: true},
		},
		Caracteristicas: []Characteristic{
			{
				Nombre:      "LDRXN_Boost",
				Descripcion: "Target Boost",
				Address:     &addr,
				Dims:        []int{4, 4},
				Format:      FormatUWord,
				ByteOrder:   "MSB_FIRST",
				Unit:        "mbar",
				Conversion:  "CM_BOOST",
				AxisXAddr:   &axX,
				AxisXUnit:   "rpm",
				AxisXFormat: FormatUWord,
			},
			{
				Nombre:  "NO_ADDR_MAP",
				Address: nil, // debe reportarse honestamente como omitido
				Format:  FormatUWord,
			},
		},
	}
	imgMod := &MemoryImage{Segmentos: []Segmento{{Inicio: 0, Bytes: mod}}}
	olsBytes, rep, err := ExportarProyectoOLS(nil, orig, imgMod, ecu)
	if err != nil {
		t.Fatalf("ExportarProyectoOLS falló: %v", err)
	}
	if rep.VersionsExported != 2 || rep.MapsExported != 1 || rep.MapsSkipped != 1 || len(rep.Warnings) == 0 {
		t.Fatalf("reporte OLS inesperado: %+v", rep)
	}

	parsed, err := LeerProyectoOLS(olsBytes, "exported.ols", "")
	if err != nil {
		t.Fatalf("LeerProyectoOLS sobre .ols exportado falló: %v", err)
	}
	if len(parsed.Versiones) != 2 || !bytes.Equal(parsed.Versiones[0].Data, orig) || !bytes.Equal(parsed.Versiones[1].Data, mod) {
		t.Fatalf("round-trip versiones ROM en .ols falló: len=%d", len(parsed.Versiones))
	}
	if parsed.Ecu == nil || len(parsed.Ecu.Caracteristicas) != 1 || parsed.Ecu.Caracteristicas[0].Nombre != "LDRXN_Boost" {
		t.Fatalf("round-trip mapas en .ols falló: %+v", parsed.Ecu)
	}
}

func TestPortableBPatchAndMapListCSVJSONAndTuneReportHTML(t *testing.T) {
	orig := make([]byte, 4096)
	for i := 0; i < 16; i++ {
		binary.LittleEndian.PutUint16(orig[0x200+i*2:], uint16(1000+i*10))
	}
	mod := append([]byte(nil), orig...)
	for i := 0; i < 16; i++ {
		binary.LittleEndian.PutUint16(mod[0x200+i*2:], uint16(1200+i*10)) // +200 raw (+20.0 Nm)
	}
	addr := uint64(0x200)
	ecu := &Ecu{
		Nombre: "SIMOS18_DEMO",
		CompuMethods: map[string]CompuMethod{
			"CM_NM": {Nombre: "CM_NM", ConversionType: "LINEAR", Unit: "Nm", CoeffsLinear: [2]float64{0.1, 0}, TieneLinear: true},
		},
		Caracteristicas: []Characteristic{
			{Nombre: "KF_TORQ_LIM", Descripcion: "Torque Limit", Address: &addr, Dims: []int{4, 4}, Format: FormatUWord, ByteOrder: "MSB_FIRST", Unit: "Nm", Conversion: "CM_NM"},
		},
	}

	// 1) Parche portable por mapa (.bpatch) aplicado sobre otra revisión SW donde KF_TORQ_LIM está en 0x600
	patch := GenerarParcheDesdeDiff(orig, mod, 0, ecu, "portable", "Stage1_Torq", "Safe torque bump", "pucho", "VW Golf GTI", "Simos 18.1")
	rawJSON, _ := json.Marshal(patch)
	parsedList, err := ParsearParchesPortables(rawJSON)
	if err != nil || len(parsedList) != 1 || len(parsedList[0].MapDeltas) != 1 {
		t.Fatalf("ParsearParchesPortables falló: err=%v list=%+v", err, parsedList)
	}

	// Simular otra ROM con el mapa desplazado a 0x600
	otherROM := make([]byte, 4096)
	copy(otherROM[0x600:0x620], orig[0x200:0x220])
	shiftedAddr := uint64(0x600)
	otherEcu := &Ecu{
		Nombre:       "SIMOS18_SW2",
		CompuMethods: ecu.CompuMethods,
		Caracteristicas: []Characteristic{
			{Nombre: "KF_TORQ_LIM", Address: &shiftedAddr, Dims: []int{4, 4}, Format: FormatUWord, ByteOrder: "MSB_FIRST", Unit: "Nm", Conversion: "CM_NM"},
		},
	}
	otherImg := &MemoryImage{Segmentos: []Segmento{{Inicio: 0, Bytes: otherROM}}}
	mCnt, bCnt, err := AplicarParcheEnImagen(parsedList[0], otherImg, otherEcu)
	if err != nil || mCnt != 1 || bCnt != 32 {
		t.Fatalf("AplicarParcheEnImagen portable falló: err=%v mCnt=%d bCnt=%d", err, mCnt, bCnt)
	}
	gotVal := binary.LittleEndian.Uint16(otherImg.ABin()[0x600:0x602])
	if gotVal != 1200 {
		t.Fatalf("valor físico transferido a 0x600 = %d, esperado 1200", gotVal)
	}

	// 2) Export/Import lista de mapas CSV y JSON
	csvTxt := ExportarListaMapasCSV(ecu, otherImg)
	ecuFromCSV, err := ImportarListaMapasCSV(csvTxt, "CSV_Test")
	if err != nil || len(ecuFromCSV.Caracteristicas) != 1 || ecuFromCSV.Caracteristicas[0].Nombre != "KF_TORQ_LIM" {
		t.Fatalf("round-trip lista mapas CSV falló: err=%v ecu=%+v", err, ecuFromCSV)
	}
	jsonList, err := ExportarListaMapasJSON(ecu, otherImg)
	if err != nil {
		t.Fatalf("ExportarListaMapasJSON falló: %v", err)
	}
	ecuFromJSON, err := ImportarListaMapasJSON(jsonList)
	if err != nil || len(ecuFromJSON.Caracteristicas) != 1 {
		t.Fatalf("ImportarListaMapasJSON falló: err=%v", err)
	}

	// 3) TuneReport HTML ejecutivo global
	proy := NuevoProyectoBinols("Golf_GTI_Stage1", "ori.bin", "ori.a2l", orig, 0, ecu)
	proy.Metadata.Vehicle = "Volkswagen Golf Mk7"
	proy.Metadata.EcuType = "Continental Simos 18.1"
	repData := ConstruirTuneReportData(proy, orig, mod, 0, ecu)
	if len(repData.ModifiedMaps) != 1 || repData.ModifiedMaps[0].TouchedCells != 16 {
		t.Fatalf("ConstruirTuneReportData inesperado: %+v", repData)
	}
	html := GenerarInformeEjecutivoHTML(repData)
	for _, must := range []string{"<!DOCTYPE html>", "@media print", "KF_TORQ_LIM", "Volkswagen Golf Mk7", "CVN / CRC32"} {
		if !strings.Contains(html, must) {
			t.Errorf("TuneReport HTML no contiene %q", must)
		}
	}
}
