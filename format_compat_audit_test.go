package binols

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestAuditRealWorldKPAndAllFormats audita los archivos reales descargados y del corpus local
// (scratch/format_audit y ../corpus): 11 archivos .kp (v116, v131, v245, v292 ME7.1/ME7.5, v503, v597),
// 3 .xdf (XML v1.50 + Legacy v1.11 texto), 3 .a2l y 2 .bin reales con validación cruzada exacta.
func TestAuditRealWorldKPAndAllFormats(t *testing.T) {
	auditDir := filepath.Join("scratch", "format_audit")
	if _, err := os.Stat(auditDir); err != nil {
		t.Skip("scratch/format_audit not present (CI runs deterministic TestAllFormatsTwoSamplesEach)")
	}

	kpFiles, _ := filepath.Glob(filepath.Join(auditDir, "*.kp"))
	for _, extra := range []string{
		filepath.Join("..", "corpus", "Audi_A6_393546_Importierted Version.pwr.kp"),
		filepath.Join("..", "corpus", "Ford Tourneo (Original).kp"),
		filepath.Join("..", "corpus", "MB_Sprinter_315_386796_TUNed Version.kp"),
	} {
		if _, err := os.Stat(extra); err == nil {
			kpFiles = append(kpFiles, extra)
		}
	}
	if len(kpFiles) < 2 {
		t.Fatalf("se esperaban >=2 archivos .kp reales, encontrados %d", len(kpFiles))
	}
	for _, p := range kpFiles {
		raw, err := os.ReadFile(p)
		if err != nil {
			t.Fatalf("leyendo %s: %v", p, err)
		}
		ecu, resumen, err := LeerArchivoPropietario(p, raw)
		if err != nil {
			t.Errorf("KP %s falló: %v", filepath.Base(p), err)
			continue
		}
		if ecu == nil || len(ecu.Caracteristicas) == 0 {
			t.Errorf("KP %s devolvió 0 mapas", filepath.Base(p))
			continue
		}
		withAddr, withAxes, with2D := 0, 0, 0
		for _, c := range ecu.Caracteristicas {
			if c.Address != nil {
				withAddr++
			}
			if c.AxisXAddr != nil || c.AxisYAddr != nil {
				withAxes++
			}
			if len(c.Dims) >= 2 {
				with2D++
			}
		}
		t.Logf("KP %-44s -> total=%4d withAddr=%4d 2D=%4d withAxes=%4d | %s",
			filepath.Base(p), len(ecu.Caracteristicas), withAddr, with2D, withAxes, resumen)
		if withAddr != len(ecu.Caracteristicas) {
			t.Errorf("KP %s tiene mapas SIN dirección (--------): withAddr=%d total=%d",
				filepath.Base(p), withAddr, len(ecu.Caracteristicas))
		}
		// Verificar round-trip ExportarEcuAKp -> re-importar
		expBytes, errE := ExportarEcuAKp(ecu, 0x200000)
		if errE != nil {
			t.Errorf("ExportarEcuAKp(%s) error: %v", filepath.Base(p), errE)
			continue
		}
		ecuRT, okRT := ParsearEcuDesdeKpBinario(expBytes, "rt_"+filepath.Base(p))
		if !okRT || len(ecuRT.Caracteristicas) != len(ecu.Caracteristicas) {
			t.Errorf("KP round-trip %s: got=%d want=%d", filepath.Base(p), len(ecuRT.Caracteristicas), len(ecu.Caracteristicas))
		}
	}

	// Validación cruzada EXACTA: kp_8D0907551M_me71.kp + xdf_8D0907551M_me71.xdf + bin_8D0907551M_me71.bin
	kpME7Path := filepath.Join(auditDir, "kp_8D0907551M_me71.kp")
	xdfME7Path := filepath.Join(auditDir, "xdf_8D0907551M_me71.xdf")
	binME7Path := filepath.Join(auditDir, "bin_8D0907551M_me71.bin")
	if _, err := os.Stat(binME7Path); err == nil {
		rawKP, _ := os.ReadFile(kpME7Path)
		ecuKP, _, err := LeerArchivoPropietario(kpME7Path, rawKP)
		if err != nil {
			t.Fatalf("LeerArchivoPropietario(kpME7): %v", err)
		}
		ecuXDF, err := LeerXDF(xdfME7Path)
		if err != nil {
			t.Fatalf("LeerXDF(xdfME7): %v", err)
		}
		img, _, err := LeerImagenConFormato(binME7Path)
		if err != nil {
			t.Fatalf("LeerImagenConFormato(binME7): %v", err)
		}
		var kfKP *Characteristic
		for i := range ecuKP.Caracteristicas {
			if strings.Contains(ecuKP.Caracteristicas[i].Nombre, "KFLDRQ2") {
				kfKP = &ecuKP.Caracteristicas[i]
				break
			}
		}
		if kfKP == nil {
			t.Fatalf("no se encontró KFLDRQ2 en kp_8D0907551M_me71.kp (total=%d)", len(ecuKP.Caracteristicas))
		}
		if kfKP.Address == nil || *kfKP.Address != 0x1D8EE {
			t.Fatalf("KFLDRQ2 dirección incorrecta: got=%v want=0x1D8EE", kfKP.Address)
		}
		if kfKP.ByteOrder != "MSB_FIRST" || (kfKP.Format != FormatSWord && kfKP.Format != FormatUWord) {
			t.Fatalf("KFLDRQ2 formato/endian incorrecto: fmt=%v bo=%s", kfKP.Format, kfKP.ByteOrder)
		}
		if kfKP.AxisXAddr == nil || *kfKP.AxisXAddr != 0x10070 {
			t.Fatalf("KFLDRQ2 AxisXAddr incorrecto: got=%v want=0x10070", kfKP.AxisXAddr)
		}
		if kfKP.AxisYAddr == nil || *kfKP.AxisYAddr != 0x10085 {
			t.Fatalf("KFLDRQ2 AxisYAddr incorrecto: got=%v want=0x10085", kfKP.AxisYAddr)
		}
		rawCell, err := img.Read(0x1D8F6, 2)
		if err != nil {
			t.Fatalf("img.Read(0x1D8F6): %v", err)
		}
		rawVal := binary.LittleEndian.Uint16(rawCell)
		cm := ecuKP.CompuMethods[kfKP.Conversion]
		phys := cm.AValorFisico(float64(rawVal))
		if math.Abs(phys-5.0) > 1e-6 {
			t.Fatalf("KFLDRQ2 phys@0x1D8F6: raw=%d phys=%f want=5.00", rawVal, phys)
		}
		t.Logf("CROSS-CHECK OK: KP KFLDRQ2 @ 0x%X (%v %s) raw=%d -> phys=%.2f %s | AxisX@0x%X AxisY@0x%X | XDF total=%d",
			*kfKP.Address, kfKP.Dims, kfKP.ByteOrder, rawVal, phys, kfKP.Unit, *kfKP.AxisXAddr, *kfKP.AxisYAddr, len(ecuXDF.Caracteristicas))
	}

	xdfFiles, _ := filepath.Glob(filepath.Join(auditDir, "*.xdf"))
	for _, p := range xdfFiles {
		ecu, err := LeerXDF(p)
		if err != nil {
			t.Errorf("XDF %s falló: %v", filepath.Base(p), err)
			continue
		}
		t.Logf("XDF %-34s -> %4d mapas/constantes (1ro: %s @ 0x%X %v %s)",
			filepath.Base(p), len(ecu.Caracteristicas),
			ecu.Caracteristicas[0].Nombre, *ecu.Caracteristicas[0].Address,
			ecu.Caracteristicas[0].Dims, ecu.Caracteristicas[0].ByteOrder)
	}

	a2lFiles, _ := filepath.Glob(filepath.Join(auditDir, "*.a2l"))
	for _, p := range a2lFiles {
		raw, _ := os.ReadFile(p)
		a2l, err := ParseA2l(string(raw))
		if err != nil {
			t.Errorf("A2L %s falló: %v", filepath.Base(p), err)
			continue
		}
		ecu := EcuDesdeA2l(a2l)
		t.Logf("A2L %-34s -> %4d características, %d CompuMethods",
			filepath.Base(p), len(ecu.Caracteristicas), len(ecu.CompuMethods))
	}
}

// TestAllFormatsTwoSamplesEach verifica de forma determinista 2 muestras independientes
// para CADA formato de importación y exportación de Binols (con edición, diff, offset y round-trip).
func TestAllFormatsTwoSamplesEach(t *testing.T) {
	tmp := t.TempDir()

	makeSampleEcu := func(name string, bo string, base uint64) (*Ecu, []byte) {
		rom := make([]byte, 64*1024)
		for i := range rom {
			rom[i] = byte((i*37 + 13) & 0xFF)
		}
		a1 := base + 0x1000
		a2 := base + 0x2000
		ax1 := base + 0x0FC0
		ay1 := base + 0x0FE0
		ecu := &Ecu{
			Nombre: name,
			CompuMethods: map[string]CompuMethod{
				"CM_LOAD": {Nombre: "CM_LOAD", ConversionType: "LINEAR", Unit: "%", CoeffsLinear: [2]float64{0.0234375, 0}, TieneLinear: true},
				"CM_RPM":  {Nombre: "CM_RPM", ConversionType: "LINEAR", Unit: "rpm", CoeffsLinear: [2]float64{40.0, 0}, TieneLinear: true},
			},
			RecordLayouts: map[string]RecordLayout{},
			Caracteristicas: []Characteristic{
				{
					Nombre: "KFMIRL", Descripcion: "Target Engine Load", Address: &a1,
					Format: FormatUWord, ByteOrder: bo, Dims: []int{4, 4}, Unit: "%", Conversion: "CM_LOAD",
					AxisXAddr: &ax1, AxisXFormat: FormatUWord, AxisXByteOrder: bo, AxisXUnit: "rpm", AxisXConv: "CM_RPM",
					AxisYAddr: &ay1, AxisYFormat: FormatUWord, AxisYByteOrder: bo, AxisYUnit: "%",
				},
				{
					Nombre: "LDRXN", Descripcion: "Max Load Limit", Address: &a2,
					Format: FormatUWord, ByteOrder: bo, Dims: []int{8}, Unit: "%", Conversion: "CM_LOAD",
				},
			},
		}
		return ecu, rom
	}

	ecu1, rom1 := makeSampleEcu("ME75_18T_LoHi", "MSB_FIRST", 0)
	ecu2, rom2 := makeSampleEcu("EDC16_TDI_HiLo", "MSB_LAST", 0)

	// 1) .kp (2 muestras: LoHi + HiLo -> exportar -> re-importar -> verificar direcciones/endian/ejes)
	for idx, pair := range []struct {
		ecu *Ecu
		rom []byte
	}{{ecu1, rom1}, {ecu2, rom2}} {
		kpRaw, err := ExportarEcuAKp(pair.ecu, uint64(len(pair.rom)))
		if err != nil {
			t.Fatalf("KP[%d] ExportarEcuAKp: %v", idx, err)
		}
		ecuOut, ok := ParsearEcuDesdeKpBinario(kpRaw, fmt.Sprintf("sample_%d.kp", idx))
		if !ok || len(ecuOut.Caracteristicas) != 2 {
			t.Fatalf("KP[%d] ParsearEcuDesdeKpBinario: ok=%v got=%d want=2", idx, ok, len(ecuOut.Caracteristicas))
		}
		c0 := ecuOut.Caracteristicas[0]
		if c0.Address == nil || *c0.Address != 0x1000 {
			t.Fatalf("KP[%d] addr mismatch: %v", idx, c0.Address)
		}
		if c0.ByteOrder != pair.ecu.Caracteristicas[0].ByteOrder {
			t.Fatalf("KP[%d] ByteOrder mismatch: got=%s want=%s", idx, c0.ByteOrder, pair.ecu.Caracteristicas[0].ByteOrder)
		}
		if c0.AxisXAddr == nil || *c0.AxisXAddr != 0x0FC0 || c0.AxisYAddr == nil || *c0.AxisYAddr != 0x0FE0 {
			t.Fatalf("KP[%d] axes mismatch: X=%v Y=%v", idx, c0.AxisXAddr, c0.AxisYAddr)
		}
	}

	// 2) .ols (2 muestras: con Original + Modificada -> Diff exacto + endianness)
	for idx, pair := range []struct {
		ecu *Ecu
		rom []byte
	}{{ecu1, rom1}, {ecu2, rom2}} {
		mod := append([]byte(nil), pair.rom...)
		mod[0x1000] ^= 0x55
		mod[0x1001] ^= 0x22
		imgMod := &MemoryImage{Segmentos: []Segmento{{Inicio: 0, Bytes: mod}}}
		olsBytes, rep, err := ExportarProyectoOLS(nil, pair.rom, imgMod, pair.ecu)
		if err != nil || rep.VersionsExported != 2 || rep.MapsExported != 2 {
			t.Fatalf("OLS[%d] export failed: rep=%+v err=%v", idx, rep, err)
		}
		proy, err := LeerProyectoOLS(olsBytes, fmt.Sprintf("sample_%d.ols", idx), "")
		if err != nil {
			t.Fatalf("OLS[%d] LeerProyectoOLS: %v", idx, err)
		}
		if len(proy.Versiones) != 2 || !bytes.Equal(proy.Versiones[0].Data, pair.rom) || !bytes.Equal(proy.Versiones[1].Data, mod) {
			t.Fatalf("OLS[%d] versions mismatch: n=%d", idx, len(proy.Versiones))
		}
		if proy.Ecu == nil || len(proy.Ecu.Caracteristicas) != 2 {
			t.Fatalf("OLS[%d] maps mismatch: ecu=%v", idx, proy.Ecu)
		}
		if proy.Ecu.Caracteristicas[0].ByteOrder != pair.ecu.Caracteristicas[0].ByteOrder {
			t.Fatalf("OLS[%d] ByteOrder mismatch: got=%s want=%s", idx, proy.Ecu.Caracteristicas[0].ByteOrder, pair.ecu.Caracteristicas[0].ByteOrder)
		}
	}

	// 3) .a2l / DAMOS (2 muestras -> ExportarA2L -> ParseA2l -> EcuDesdeA2l)
	for idx, pair := range []struct {
		ecu *Ecu
		rom []byte
	}{{ecu1, rom1}, {ecu2, rom2}} {
		pA2L := filepath.Join(tmp, fmt.Sprintf("sample_%d.a2l", idx))
		if err := ExportarA2L(pA2L, pair.ecu); err != nil {
			t.Fatalf("A2L[%d] ExportarA2L: %v", idx, err)
		}
		rawA2L, _ := os.ReadFile(pA2L)
		parsed, err := ParseA2l(string(rawA2L))
		if err != nil {
			t.Fatalf("A2L[%d] ParseA2l: %v", idx, err)
		}
		ecuRT := EcuDesdeA2l(parsed)
		if len(ecuRT.Caracteristicas) != 2 {
			t.Fatalf("A2L[%d] round-trip maps=%d want=2", idx, len(ecuRT.Caracteristicas))
		}
	}

	// 4) .xdf (2 muestras: XML v1.60 + Legacy v1.11 texto con BaseOffset)
	pXDF1 := filepath.Join(tmp, "sample_xml.xdf")
	if err := ExportarXDF(pXDF1, ecu1); err != nil {
		t.Fatalf("XDF[0] ExportarXDF: %v", err)
	}
	ecuX1, err := LeerXDF(pXDF1)
	if err != nil || len(ecuX1.Caracteristicas) != 2 {
		t.Fatalf("XDF[0] LeerXDF: err=%v n=%d", err, len(ecuX1.Caracteristicas))
	}
	xdfV111 := "XDF\n1.110000\n%%HEADER%%\n\t001005 DefTitle =\"ME75_V111\"\n\t001035 BaseOffset =0x100\n%%END%%\n" +
		"%%TABLE%%\n\t040005 Title =\"KFMIRL\"\n\t040050 SizeInBits =0x10\n\t040100 Address =0x1000\n\t040150 Flags =0x02\n" +
		"\t040200 ZEq =0.023438 * X,TH|0|0|0|0|\n\t040300 Rows =0x4\n\t040305 Cols =0x4\n\t040600 XAddress =0x0FC0\n\t040700 YAddress =0x0FE0\n%%END%%\n"
	ecuX2, err := LeerXDFBytes([]byte(xdfV111), "legacy.xdf")
	if err != nil || len(ecuX2.Caracteristicas) != 1 || *ecuX2.Caracteristicas[0].Address != 0x1100 {
		t.Fatalf("XDF[1] v1.11 failed: err=%v ecu=%+v", err, ecuX2)
	}

	// 5) .bin / .bak / .hex (Intel HEX) / .s19 (S-Record): 2 muestras c/u + round-trip byte-exacto
	for idx, rom := range [][]byte{rom1[:4096], rom2[:4096]} {
		base := uint64(idx) * 0x10000
		img := &MemoryImage{Segmentos: []Segmento{{Inicio: base, Bytes: rom}}}

		pBin := filepath.Join(tmp, fmt.Sprintf("rom_%d.bin", idx))
		if err := os.WriteFile(pBin, rom, 0644); err != nil {
			t.Fatal(err)
		}
		pBak := pBin + ".bak"
		if err := os.WriteFile(pBak, rom, 0644); err != nil {
			t.Fatal(err)
		}
		imgB, fB, err := LeerImagenConFormato(pBin)
		if err != nil || fB != FormatoPlano || !bytes.Equal(imgB.ABin(), rom) {
			t.Fatalf("BIN[%d] mismatch: err=%v fmt=%v", idx, err, fB)
		}
		imgBak, fBak, err := LeerImagenConFormato(pBak)
		if err != nil || fBak != FormatoPlano || !bytes.Equal(imgBak.ABin(), rom) {
			t.Fatalf("BAK[%d] mismatch: err=%v fmt=%v", idx, err, fBak)
		}

		hexTxt := img.AIntelHex()
		pHex := filepath.Join(tmp, fmt.Sprintf("rom_%d.hex", idx))
		_ = os.WriteFile(pHex, []byte(hexTxt), 0644)
		imgH, fH, err := LeerImagenConFormato(pHex)
		if err != nil || fH != FormatoIntelHex || !bytes.Equal(imgH.ABin(), rom) {
			t.Fatalf("HEX[%d] round-trip failed: err=%v fmt=%v", idx, err, fH)
		}

		srecTxt := img.ASRecord()
		pS19 := filepath.Join(tmp, fmt.Sprintf("rom_%d.s19", idx))
		_ = os.WriteFile(pS19, []byte(srecTxt), 0644)
		imgS, fS, err := LeerImagenConFormato(pS19)
		if err != nil || fS != FormatoSRecord || !bytes.Equal(imgS.ABin(), rom) {
			t.Fatalf("S19[%d] round-trip failed: err=%v fmt=%v", idx, err, fS)
		}
	}

	// 6) .bproj v2 + .csv + .json + .odx + .olc + .pep (2 muestras c/u)
	for idx, pair := range []struct {
		ecu *Ecu
		rom []byte
	}{{ecu1, rom1[:8192]}, {ecu2, rom2[:8192]}} {
		pr := NuevoProyectoBinols(pair.ecu.Nombre, "rom.bin", "def.a2l", pair.rom, 0, pair.ecu)
		mod := append([]byte(nil), pair.rom...)
		mod[0x1000] ^= 0xAA
		pr.AgregarVersion("Stage 1", "Audit test", mod)
		pProj := filepath.Join(tmp, fmt.Sprintf("proj_%d.bproj", idx))
		if err := GuardarProyectoBProj(pProj, pr); err != nil {
			t.Fatalf("BPROJ[%d] save: %v", idx, err)
		}
		pr2, err := CargarProyectoBProj(pProj)
		if err != nil || len(pr2.Versions) != 2 {
			t.Fatalf("BPROJ[%d] load: err=%v vers=%d", idx, err, len(pr2.Versions))
		}
		csvTxt := ExportarListaMapasCSV(pair.ecu, nil)
		impCSV, err := ImportarListaMapasCSV(csvTxt, "list.csv")
		if err != nil || len(impCSV.Caracteristicas) != 2 {
			t.Fatalf("CSV[%d] round-trip: err=%v n=%d", idx, err, len(impCSV.Caracteristicas))
		}
		jsonBytes, err := ExportarListaMapasJSON(pair.ecu, nil)
		if err != nil {
			t.Fatalf("JSON[%d] export: %v", idx, err)
		}
		var checkJSON map[string]any
		if err := json.Unmarshal(jsonBytes, &checkJSON); err != nil {
			t.Fatalf("JSON[%d] invalid: %v", idx, err)
		}
		impJSON, err := ImportarListaMapasJSON(jsonBytes)
		if err != nil || len(impJSON.Caracteristicas) != 2 {
			t.Fatalf("JSON[%d] round-trip: err=%v n=%d", idx, err, len(impJSON.Caracteristicas))
		}
		odxXML := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<ODX><FLASH><ECU-MEMS><ECU-MEM>
<MEM><SESSIONS><SESSION><SHORT-NAME>FL_%d</SHORT-NAME><DATABLOCKS><DATABLOCK>
<SHORT-NAME>CAL_%d</SHORT-NAME><SEGMENTS><SEGMENT>
<SOURCE-START-ADDRESS>00010000</SOURCE-START-ADDRESS>
<UNCOMPRESSED-SIZE>16</UNCOMPRESSED-SIZE>
</SEGMENT></SEGMENTS><FLASHDATA-REF ID-REF="FD_%d"/></DATABLOCK></DATABLOCKS></SESSION></SESSIONS>
<FLASHDATAS><FLASHDATA ID="FD_%d"><DATA>00112233445566778899AABBCCDDEEFF</DATA></FLASHDATA></FLASHDATAS>
</MEM></ECU-MEM></ECU-MEMS></FLASH></ODX>`, idx, idx, idx, idx)
		pODX := filepath.Join(tmp, fmt.Sprintf("flash_%d.odx", idx))
		_ = os.WriteFile(pODX, []byte(odxXML), 0644)
		vagRes, err := ExtraerContenedorVAG(pODX, VAGKeyProfile{})
		if err != nil || len(vagRes.Blocks) != 1 || len(vagRes.Blocks[0].Data) != 16 {
			t.Fatalf("ODX[%d] extract failed: err=%v res=%+v", idx, err, vagRes)
		}

		// .frf (ZIP + XOR BYO key, 2 muestras)
		xorKey := []byte{0x5A, 0xA5, 0x3C, byte(0xC0 + idx)}
		var frfZip bytes.Buffer
		zw := zip.NewWriter(&frfZip)
		fw, _ := zw.Create(fmt.Sprintf("flash_%d.odx", idx))
		_, _ = fw.Write([]byte(odxXML))
		_ = zw.Close()
		frfObf := AplicarXORCiclico(frfZip.Bytes(), xorKey)
		pFRF := filepath.Join(tmp, fmt.Sprintf("flash_%d.frf", idx))
		_ = os.WriteFile(pFRF, frfObf, 0644)
		frfRes, err := ExtraerContenedorVAG(pFRF, VAGKeyProfile{XORKeyHex: hex.EncodeToString(xorKey)})
		if err != nil || len(frfRes.Blocks) != 1 || len(frfRes.Blocks[0].Data) != 16 {
			t.Fatalf("FRF[%d] extract failed: err=%v res=%+v", idx, err, frfRes)
		}

		// .sgo (SGML estructurado + payload XOR BYO, 2 muestras)
		var sgoBuf bytes.Buffer
		sgoBuf.WriteString("SGML")
		var u32b [4]byte
		binary.LittleEndian.PutUint32(u32b[:], 0)
		sgoBuf.Write(u32b[:]) // flags
		binary.LittleEndian.PutUint32(u32b[:], 1)
		sgoBuf.Write(u32b[:]) // blockCount=1
		partPadded := make([]byte, 16)
		copy(partPadded, fmt.Sprintf("06A906032HS_%d", idx))
		sgoBuf.Write(partPadded)
		swPadded := make([]byte, 8)
		copy(swPadded, fmt.Sprintf("000%d", idx+1))
		sgoBuf.Write(swPadded)
		sgoPlain := []byte{0xDE, 0xAD, 0xBE, 0xEF, 0x11, 0x22, 0x33, 0x44, 0x55, 0x66, 0x77, 0x88, 0x99, 0xAA, 0xBB, byte(idx)}
		sgoEnc := AplicarXORCiclico(sgoPlain, xorKey)
		binary.LittleEndian.PutUint32(u32b[:], 0x10000)
		sgoBuf.Write(u32b[:]) // startAddr
		binary.LittleEndian.PutUint32(u32b[:], uint32(len(sgoEnc)))
		sgoBuf.Write(u32b[:]) // rawLen
		binary.LittleEndian.PutUint32(u32b[:], uint32(len(sgoPlain)))
		sgoBuf.Write(u32b[:]) // uncompLen
		binary.LittleEndian.PutUint32(u32b[:], 0x100) // XOR flag
		sgoBuf.Write(u32b[:])
		sgoBuf.Write(sgoEnc)
		pSGO := filepath.Join(tmp, fmt.Sprintf("flash_%d.sgo", idx))
		_ = os.WriteFile(pSGO, sgoBuf.Bytes(), 0644)
		sgoRes, err := ExtraerContenedorVAG(pSGO, VAGKeyProfile{XORKeyHex: hex.EncodeToString(xorKey)})
		if err != nil || len(sgoRes.Blocks) != 1 || !bytes.Equal(sgoRes.Blocks[0].Data, sgoPlain) {
			t.Fatalf("SGO[%d] extract failed: err=%v res=%+v", idx, err, sgoRes)
		}

		// .xlsx (exportación Excel nativa ZIP+XML con 2 muestras)
		xlsxBytes, err := GenerarXLSXBytes(pair.ecu, DesdeBin(mod, 0), pair.rom, 0, fmt.Sprintf("ecu_%d.kp", idx), fmt.Sprintf("rom_%d.bin", idx))
		if err != nil || len(xlsxBytes) < 256 {
			t.Fatalf("XLSX[%d] generate failed: err=%v len=%d", idx, err, len(xlsxBytes))
		}
		zrX, err := zip.NewReader(bytes.NewReader(xlsxBytes), int64(len(xlsxBytes)))
		if err != nil || len(zrX.File) < 4 {
			t.Fatalf("XLSX[%d] invalid ZIP: err=%v files=%d", idx, err, len(zrX.File))
		}

		// .olsx (ZIP con Original + Modificado + .kp interno, 2 muestras)
		var olsxZip bytes.Buffer
		zwO := zip.NewWriter(&olsxZip)
		w1, _ := zwO.Create("original.bin")
		_, _ = w1.Write(pair.rom)
		w2, _ := zwO.Create("stage1_mod.bin")
		_, _ = w2.Write(mod)
		kpInner, _ := ExportarEcuAKp(pair.ecu, uint64(len(pair.rom)))
		w3, _ := zwO.Create("maps.kp")
		_, _ = w3.Write(kpInner)
		_ = zwO.Close()
		olsxProy, err := LeerProyectoOLS(olsxZip.Bytes(), fmt.Sprintf("proj_%d.olsx", idx), "")
		if err != nil || len(olsxProy.Versiones) != 2 || olsxProy.Ecu == nil || len(olsxProy.Ecu.Caracteristicas) != 2 {
			t.Fatalf("OLSX[%d] failed: err=%v proy=%+v", idx, err, olsxProy)
		}

		// .bpatch (parche binario exacto + parche portable por unidades físicas, 2 muestras cada uno)
		patchBin := GenerarParcheDesdeDiff(pair.rom, mod, 0, pair.ecu, "binary", fmt.Sprintf("PatchBin_%d", idx), "audit", "test", "VAG", "ME7.5")
		patchBinRaw, err := json.Marshal(patchBin)
		if err != nil {
			t.Fatalf("BPATCH-BIN[%d] marshal: %v", idx, err)
		}
		patchesBinParsed, err := ParsearParchesPortables(patchBinRaw)
		if err != nil || len(patchesBinParsed) != 1 {
			t.Fatalf("BPATCH-BIN[%d] parse: err=%v n=%d", idx, err, len(patchesBinParsed))
		}
		imgTargetBin := DesdeBin(append([]byte(nil), pair.rom...), 0)
		_, bytesChangedBin, err := AplicarParcheEnImagen(patchesBinParsed[0], imgTargetBin, pair.ecu)
		if err != nil || bytesChangedBin == 0 || !bytes.Equal(imgTargetBin.ABin(), mod) {
			t.Fatalf("BPATCH-BIN[%d] apply mismatch: bytesChanged=%d err=%v", idx, bytesChangedBin, err)
		}

		patchPort := GenerarParcheDesdeDiff(pair.rom, mod, 0, pair.ecu, "portable", fmt.Sprintf("PatchPort_%d", idx), "audit", "test", "VAG", "ME7.5")
		patchPortRaw, err := json.Marshal(patchPort)
		if err != nil {
			t.Fatalf("BPATCH-PORT[%d] marshal: %v", idx, err)
		}
		patchesPortParsed, err := ParsearParchesPortables(patchPortRaw)
		if err != nil || len(patchesPortParsed) != 1 {
			t.Fatalf("BPATCH-PORT[%d] parse: err=%v n=%d", idx, err, len(patchesPortParsed))
		}
		imgTargetPort := DesdeBin(append([]byte(nil), pair.rom...), 0)
		mapsAppliedPort, bytesChangedPort, err := AplicarParcheEnImagen(patchesPortParsed[0], imgTargetPort, pair.ecu)
		if err != nil || mapsAppliedPort == 0 || bytesChangedPort == 0 || !bytes.Equal(imgTargetPort.ABin(), mod) {
			t.Fatalf("BPATCH-PORT[%d] apply mismatch: maps=%d bytes=%d err=%v", idx, mapsAppliedPort, bytesChangedPort, err)
		}

		// Diff + Offsets (segmento virtual FLASH 0x800000 -> binario plano 0x0 y ROM desplazada +0x4000, 2 muestras)
		flashBase := uint64(0x800000)
		segAddr := flashBase
		segSize := uint64(len(pair.rom))
		ecuFlash := *pair.ecu
		ecuFlash.Caracteristicas = make([]Characteristic, len(pair.ecu.Caracteristicas))
		for i, c := range pair.ecu.Caracteristicas {
			if c.Address != nil {
				va := *c.Address + flashBase
				c.Address = &va
			}
			ecuFlash.Caracteristicas[i] = c
		}
		ecuFlash.Segmentos = []MemorySegment{{
			Nombre:       "FLASH_CAL",
			PrgType:      "DATA",
			MemoryType:   "FLASH",
			Address:      &segAddr,
			Size:         &segSize,
			Offsets:      [5]int64{0, 0, 0, 0, 0},
			TieneOffsets: true,
		}}
		diffFlash := CompararValores(&ecuFlash, DesdeBin(pair.rom, 0), DesdeBin(mod, 0))
		if diffFlash == nil || diffFlash.CambiosDeValor() == 0 {
			t.Fatalf("DIFF-FLASHBASE[%d] expected value changes resolving 0x%X->0x0", idx, flashBase)
		}

		// ROM desplazada +shiftDelta con MemorySegment Offsets[0]=shiftDelta
		shiftDelta := uint64(0x4000 * (idx + 1))
		shiftedOri := make([]byte, int(shiftDelta)+len(pair.rom))
		copy(shiftedOri[shiftDelta:], pair.rom)
		shiftedMod := make([]byte, int(shiftDelta)+len(mod))
		copy(shiftedMod[shiftDelta:], mod)
		ecuShifted := ecuFlash
		ecuShifted.Segmentos = []MemorySegment{{
			Nombre:       "FLASH_SHIFTED",
			PrgType:      "DATA",
			MemoryType:   "FLASH",
			Address:      &segAddr,
			Size:         &segSize,
			Offsets:      [5]int64{int64(shiftDelta), 0, 0, 0, 0},
			TieneOffsets: true,
		}}
		diffShift := CompararValores(&ecuShifted, DesdeBin(shiftedOri, 0), DesdeBin(shiftedMod, 0))
		if diffShift == nil || diffShift.CambiosDeValor() == 0 {
			t.Fatalf("DIFF-OFFSET[%d] expected value changes with shift=+0x%X", idx, shiftDelta)
		}
		runs, totalDiffBytes := CalcularByteRunDeltas(shiftedOri, shiftedMod, 0)
		if len(runs) == 0 || totalDiffBytes == 0 || runs[0].Addr < shiftDelta {
			t.Fatalf("DIFF-RUNS[%d] unexpected byte runs: runs=%+v total=%d", idx, runs, totalDiffBytes)
		}

		// .olc y .pep (2 muestras round-trip)
		olcObj := &Olc{
			Descripcion: fmt.Sprintf("16 bit standard: TestChip_%d", idx),
			Familia:     FamiliaFlashSiemens10_16,
			Flags:       [4]uint16{1, 2, 3, 4},
			Meta:        map[byte]string{'a': "Bosch", 'b': fmt.Sprintf("v%d", idx)},
			Payload:     []byte{0x10, 0x20, 0x30, byte(idx)},
		}
		olcOut, err := LeerOlc(EscribirOlc(olcObj))
		if err != nil || olcOut.Descripcion != olcObj.Descripcion {
			t.Fatalf("OLC[%d] round-trip failed: err=%v", idx, err)
		}
		pepObj := &Pep{
			Version: "1.0",
			Modo:    fmt.Sprintf("Mode_%d", idx),
			Secciones: []SeccionPep{
				{Modo: fmt.Sprintf("Mode_%d", idx), Claves: [][2]string{{"Chip", "29F800"}, {"Bus", "16"}}},
			},
		}
		pepOut, err := LeerPep(EscribirPep(pepObj))
		if err != nil || len(pepOut.Secciones) != 1 {
			t.Fatalf("PEP[%d] round-trip failed: err=%v", idx, err)
		}
	}

	// Bonus: verificar 2 archivos .olc reales de WinOLS 4 si está instalado localmente
	realOlcs := []string{
		`C:\Program Files (x86)\EVC\WinOLS\olc\sim27040.olc`,
		`C:\Program Files (x86)\EVC\WinOLS\olc\sim29BLx.olc`,
	}
	for _, p := range realOlcs {
		if raw, err := os.ReadFile(p); err == nil {
			olc, errO := LeerOlc(raw)
			if errO != nil || olc.Descripcion == "" {
				t.Errorf("WinOLS 4 real OLC %s failed: %v", filepath.Base(p), errO)
			}
		}
	}
}
