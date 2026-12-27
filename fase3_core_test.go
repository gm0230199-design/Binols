package binols

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

func TestDTCEnginePathAAndPathBAndMutations(t *testing.T) {
	// 1. Path B: Raw binary with SAE J2012 code table + parallel switch vector
	buf := make([]byte, 0x4000)
	copy(buf[0x100:], []byte("EDC17C46_TC1767"))
	codes := []uint16{0x0401, 0x0402, 0x0420, 0x0430, 0x2002, 0x20EE, 0x0101, 0x0102, 0x0234, 0x0299, 0x0300, 0x0301}
	codeOff := 0x1000
	swOff := codeOff + len(codes)*2 + 16
	for i, c := range codes {
		binary.LittleEndian.PutUint16(buf[codeOff+i*2:codeOff+i*2+2], c)
		buf[swOff+i] = byte((i % 4) + 1)
	}
	orig := append([]byte(nil), buf...)
	img := DesdeBin(buf, 0)

	tbl := DetectarDTCs(img, orig, nil)
	if tbl == nil || tbl.Source != "Structural" || len(tbl.Entries) != len(codes) {
		t.Fatalf("expected %d structural DTCs, got %+v", len(codes), tbl)
	}
	if tbl.Entries[0].Code != "P0401" || !tbl.Entries[0].Active {
		t.Fatalf("unexpected first DTC: %+v", tbl.Entries[0])
	}
	if tbl.Entries[0].SwitchMode != DTCSwitchClassByte {
		t.Fatalf("expected ClassByte switch mode, got %s", tbl.Entries[0].SwitchMode)
	}

	// Toggle single DTC OFF -> check byte zeroed
	changed, err := AlternarDTC(img, tbl, 0)
	if err != nil || !changed || tbl.Entries[0].Active || !tbl.Entries[0].Modified {
		t.Fatalf("toggle failed: changed=%v err=%v entry=%+v", changed, err, tbl.Entries[0])
	}
	if b, _ := img.Read(tbl.Entries[0].SwitchAddr, 1); b[0] != 0 {
		t.Fatalf("expected switch byte 0, got 0x%02X", b[0])
	}

	// Filter + Batch disable + Summary + Restore
	flt := FiltrarDTCs(tbl, "P04")
	if len(flt) != 4 {
		t.Fatalf("expected 4 P04xx DTCs, got %d", len(flt))
	}
	nOff, err := DesactivarDTCs(img, tbl, flt)
	if err != nil || nOff != 3 { // 1 already OFF + 3 newly OFF
		t.Fatalf("expected 3 newly disabled, got %d (err=%v)", nOff, err)
	}
	sum := ContarResumenDTC(tbl)
	if sum.Total != 12 || sum.Disabled != 4 || sum.Active != 8 || sum.Modified != 4 {
		t.Fatalf("unexpected summary: %+v", sum)
	}
	nRest, err := RestaurarDTCs(img, tbl, nil)
	if err != nil || nRest != 4 {
		t.Fatalf("restore failed: nRest=%d err=%v", nRest, err)
	}
	sum2 := ContarResumenDTC(tbl)
	if sum2.Disabled != 0 || sum2.Modified != 0 {
		t.Fatalf("expected clean factory state after restore: %+v", sum2)
	}

	// 2. Path A: A2L DFES_DTC + DFC_CtlMsk linkage
	addrCodes := uint64(codeOff)
	addrSw := uint64(swOff)
	ecu := &Ecu{
		Caracteristicas: []Characteristic{
			{Nombre: "DFES_DTC_Table", Address: &addrCodes, Format: FormatUWord, ByteOrder: "MSB_FIRST", Dims: []int{len(codes)}},
			{Nombre: "DFC_CtlMsk_Table", Address: &addrSw, Format: FormatUByte, ByteOrder: "MSB_FIRST", Dims: []int{len(codes)}},
		},
	}
	tblA2L := DetectarDTCs(img, orig, ecu)
	if tblA2L == nil || tblA2L.Source != "A2L" || len(tblA2L.Entries) != len(codes) {
		t.Fatalf("expected Path A A2L DTC table with %d entries, got %+v", len(codes), tblA2L)
	}
}

func TestTuningRecipesCatalogAnalyzeAndApply(t *testing.T) {
	cards := CatalogoRecetasTuning()
	if len(cards) != 17 {
		t.Fatalf("expected 17 ECU module cards, got %d", len(cards))
	}
	buf := make([]byte, 0x2000)
	// EGR map 4 cells = 500, VMAX scalar = 2500 (factor 0.1 -> 250 km/h), Decat switch = 1
	for i := 0; i < 4; i++ {
		binary.LittleEndian.PutUint16(buf[0x200+i*2:0x200+i*2+2], 500)
	}
	binary.LittleEndian.PutUint16(buf[0x300:0x302], 2500)
	buf[0x320] = 1
	img := DesdeBin(buf, 0)

	aEgr, aVmax, aCat := uint64(0x200), uint64(0x300), uint64(0x320)
	cmVmax := "CM_VMAX"
	ecu := &Ecu{
		CompuMethods: map[string]CompuMethod{
			cmVmax: {Nombre: cmVmax, TieneLinear: true, CoeffsLinear: [2]float64{0.1, 0}},
		},
		Caracteristicas: []Characteristic{
			{Nombre: "AirCtl_rEGR_MAP", Address: &aEgr, Format: FormatUWord, ByteOrder: "MSB_FIRST", Dims: []int{2, 2}},
			{Nombre: "VehV_vMax_C", Address: &aVmax, Format: FormatUWord, ByteOrder: "MSB_FIRST", Dims: []int{1}, Conversion: cmVmax, Unit: "km/h"},
			{Nombre: "CDKAT", Address: &aCat, Format: FormatUByte, ByteOrder: "MSB_FIRST", Dims: []int{1}},
		},
	}

	// EGR Off
	pEgr := AnalizarRecetaTuning(RecipeEGROff, ecu, img, nil, 0)
	if len(pEgr.Candidates) != 1 {
		t.Fatalf("expected 1 EGR candidate, got %d", len(pEgr.Candidates))
	}
	mm, bc, err := AplicarRecetaTuning(pEgr, img, ecu)
	if err != nil || mm != 1 || bc == 0 {
		t.Fatalf("apply EGR failed: mm=%d bc=%d err=%v", mm, bc, err)
	}
	if raw, _ := img.Read(0x200, 8); binary.LittleEndian.Uint16(raw[0:2]) != 0 || binary.LittleEndian.Uint16(raw[6:8]) != 0 {
		t.Fatalf("expected EGR cells zeroed, got %X", raw)
	}

	// VMAX -> 300 km/h (raw 3000)
	pVmax := AnalizarRecetaTuning(RecipeVMAX, ecu, img, nil, 300)
	if len(pVmax.Candidates) != 1 {
		t.Fatalf("expected 1 VMAX candidate, got %d", len(pVmax.Candidates))
	}
	mm, bc, err = AplicarRecetaTuning(pVmax, img, ecu)
	if err != nil || mm != 1 || bc == 0 {
		t.Fatalf("apply VMAX failed: mm=%d bc=%d err=%v", mm, bc, err)
	}
	if raw, _ := img.Read(0x300, 2); binary.LittleEndian.Uint16(raw) != 3000 {
		t.Fatalf("expected VMAX raw 3000, got %d", binary.LittleEndian.Uint16(raw))
	}

	// Decat -> 0
	pCat := AnalizarRecetaTuning(RecipeDecatOff, ecu, img, nil, 0)
	if len(pCat.Candidates) != 1 {
		t.Fatalf("expected 1 Decat candidate, got %d", len(pCat.Candidates))
	}
	_, _, err = AplicarRecetaTuning(pCat, img, ecu)
	if err != nil {
		t.Fatalf("apply Decat failed: %v", err)
	}
	if raw, _ := img.Read(0x320, 1); raw[0] != 0 {
		t.Fatalf("expected CDKAT=0, got %d", raw[0])
	}
}

func TestTriCoreFADECAFEAndRSA1024AndExtendedFamilies(t *testing.T) {
	// 1. TriCore FADECAFE descriptor + non-reflected CRC32 0x04C11DB7
	buf := make([]byte, 0x20000)
	copy(buf[0x100:], []byte("MED17.5.25_TC1782"))
	for i := 0x1000; i < 0x2000; i++ {
		buf[i] = byte((i * 13) & 0xFF)
	}
	crcOrig := CRC32TriCore04C11DB7(buf[0x1000:0x2000])
	descOff := 0x400
	binary.LittleEndian.PutUint32(buf[descOff:descOff+4], TriCoreMagicFadecafe)
	binary.LittleEndian.PutUint32(buf[descOff+4:descOff+8], 0x80001000)
	binary.LittleEndian.PutUint32(buf[descOff+8:descOff+12], 0x80002000)
	binary.LittleEndian.PutUint32(buf[descOff+12:descOff+16], crcOrig)

	img := DesdeBin(buf, 0)
	res := DetectarChecksumsEstructurales(img)
	if len(res.Bloques) != 1 || !res.Bloques[0].Valido {
		t.Fatalf("expected 1 valid TriCore FADECAFE block, got %+v", res)
	}
	// Mutate payload and verify automatic structural recalculation
	_ = img.Write(0x1500, []byte{0xAA, 0x55})
	fixed, res2 := CorregirChecksumsEstructurales(img)
	if fixed != 1 || len(res2.Bloques) != 1 {
		t.Fatalf("expected 1 fixed TriCore block, got fixed=%d res=%+v", fixed, res2)
	}
	res3 := DetectarChecksumsEstructurales(img)
	if !res3.Bloques[0].Valido {
		t.Fatalf("expected TriCore block valid after fix: %+v", res3.Bloques[0])
	}

	// 2. RSA-1024 clean-room sign + verify using pure Go math/big
	priv, err := rsa.GenerateKey(rand.Reader, 1024)
	if err != nil {
		t.Fatalf("rsa generate: %v", err)
	}
	payload := []byte("TriCore-Customer-Block-Calibration-Test")
	sig, err := FirmarBloqueRSATriCore(payload, priv.D.Bytes(), priv.N.Bytes())
	if err != nil {
		t.Fatalf("FirmarBloqueRSATriCore failed: %v", err)
	}
	vr := VerificarFirmaRSATriCore(payload, sig, priv.N.Bytes(), uint64(priv.E))
	if !vr.Valid || vr.KeyBits != 1024 {
		t.Fatalf("expected valid RSA-1024 verification, got %+v", vr)
	}
	vrBad := VerificarFirmaRSATriCore([]byte("tampered"), sig, priv.N.Bytes(), uint64(priv.E))
	if vrBad.Valid {
		t.Fatalf("tampered payload should not verify")
	}

	// 3. Extended Family structural detection & correction (e.g. Bosch MG1/MD1 CRC32C)
	mg1 := make([]byte, 0x20000)
	copy(mg1[0x80:], []byte("MG1CS003_TC298"))
	for s := 0; s < 2; s++ {
		sec := s * 0x10000
		for i := sec + 0x200; i < sec+0x400; i++ {
			mg1[i] = byte((i + s*7) & 0xFF)
		}
		c := calcAlg32Ext(AlgoCRC32C, mg1[sec:sec+0x10000-4])
		binary.LittleEndian.PutUint32(mg1[sec+0x10000-4:sec+0x10000], c)
	}
	imgMG1 := DesdeBin(mg1, 0)
	origMG1 := append([]byte(nil), mg1...)
	_ = imgMG1.Write(0x250, []byte{0x77, 0x88})
	nFix, fam := RecalcularChecksumsEstructuralesDesdeOriginal(origMG1, imgMG1)
	if nFix != 1 || fam != "Bosch BMS/MG1/MD1" {
		t.Fatalf("expected MG1 CRC32C fix=1, got fix=%d fam=%q", nFix, fam)
	}
}

func TestOBDUnlockAndPorscheBCM16KBAndBYODLLScanner(t *testing.T) {
	// 1. OBD Unlock Gen2 + MEVD17.2.G
	rom := make([]byte, 0x2000)
	copy(rom[0x100:], []byte("MEVD17.2.G_BMW_N55"))
	copy(rom[0x500:], []byte{0x91, 0x12, 0x34, 0x23, 0x82, 0x33, 0x3C, 0x02, 0x00, 0x90})
	img := DesdeBin(rom, 0)
	fnds := DetectarOBDUnlock(img)
	if len(fnds) != 1 || fnds[0].Variant != OBDMEVD172G || fnds[0].Status != "Locked" || fnds[0].Confidence < 90 {
		t.Fatalf("expected 1 locked MEVD17.2.G finding, got %+v", fnds)
	}
	chg, err := AplicarOBDUnlock(img, fnds[0])
	if err != nil || chg != 1 {
		t.Fatalf("AplicarOBDUnlock failed: chg=%d err=%v", chg, err)
	}
	fndsAfter := DetectarOBDUnlock(img)
	if len(fndsAfter) != 1 || fndsAfter[0].Status != "Unlocked" {
		t.Fatalf("expected Unlocked status after patch, got %+v", fndsAfter)
	}

	// 2. Porsche / Continental BCM DFlash 16 KB
	bcm := make([]byte, 0x4000)
	for i := range bcm {
		bcm[i] = 0xFF
	}
	copy(bcm[0x020:], []byte("PORSCHE CONTINENTAL BCM"))
	copy(bcm[0x060:], []byte("7PP.907.064.FK"))
	copy(bcm[0x080:], []byte("HW:H12"))
	copy(bcm[0x090:], []byte("SW:S0421"))
	// Compute valid CRC16-CCITT at end of block 0 (0x000..0x3FE -> 0x3FE..0x400)
	crc0 := crc16CCITTBCM(bcm[0 : 0x400-2])
	binary.BigEndian.PutUint16(bcm[0x400-2:0x400], crc0)
	// Block 1: Valid ISO 3779 Porsche VIN
	copy(bcm[0x420:], []byte("WP0ZZZ99ZHS102345"))
	crc1 := crc16CCITTBCM(bcm[0x400 : 0x800-2])
	binary.BigEndian.PutUint16(bcm[0x800-2:0x800], crc1)

	res := DecodificarBCM(bcm)
	if !res.Detected || res.ProfileID != "PORSCHE_CONTINENTAL_BCM_DFLASH" {
		t.Fatalf("expected Porsche BCM profile, got %+v", res)
	}
	if res.PartNumber != "7PP.907.064.FK" || res.VIN != "WP0ZZZ99ZHS102345" || res.ValidBlocks != 2 {
		t.Fatalf("unexpected BCM metadata: PN=%q VIN=%q validBlocks=%d", res.PartNumber, res.VIN, res.ValidBlocks)
	}

	// 3. BYO-DLL passive PE32 header inspector (zero real DLLs needed)
	tmp := t.TempDir()
	fake32 := make([]byte, 0x100)
	fake32[0], fake32[1] = 'M', 'Z'
	binary.LittleEndian.PutUint32(fake32[0x3C:0x40], 0x80)
	copy(fake32[0x80:0x84], []byte{'P', 'E', 0, 0})
	binary.LittleEndian.PutUint16(fake32[0x84:0x86], 0x014C) // x86 32-bit
	dllPath := filepath.Join(tmp, "OLS999_test.dll")
	if err := os.WriteFile(dllPath, fake32, 0600); err != nil {
		t.Fatal(err)
	}
	list, err := ListarPluginsBYODLL(tmp)
	if err != nil || len(list) != 1 || !list[0].IsPE32 {
		t.Fatalf("expected 1 PE32 plugin, got %+v (err=%v)", list, err)
	}
}
