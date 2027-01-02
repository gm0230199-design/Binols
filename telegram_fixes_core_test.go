package binols

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestKpWinOLS5v859AndMM10JADTC verifies parsing of WinOLS 5.0 (.kp schema 859+)
// where the reserved header zero block is 72 bytes, the embedded ZIP "intern" appears
// directly without legacy 0x11883377 magic, Precision/Desc/Unit use 0xFFFFFFFF,
// and DTC Switch maps link to 16-bit HiLo EPROM AxisY code tables.
func TestKpWinOLS5v859AndMM10JADTC(t *testing.T) {
	// Build a minimal byte-faithful WinOLS 5.0 v859 .kp with a DTC Switch map + EPROM AxisY
	var intern bytes.Buffer
	wU32 := func(b *bytes.Buffer, v uint32) {
		var tmp [4]byte
		binary.LittleEndian.PutUint32(tmp[:], v)
		b.Write(tmp[:])
	}
	wF64 := func(b *bytes.Buffer, v float64) {
		var tmp [8]byte
		binary.LittleEndian.PutUint64(tmp[:], math.Float64bits(v))
		b.Write(tmp[:])
	}
	intern.WriteByte(0x00)
	wU32(&intern, 1) // 1 map
	intern.WriteByte(0x00)
	wU32(&intern, 0xFFFFFFFF)
	intern.Write(make([]byte, 21))
	title := []byte("DTC Switch OFF")
	wU32(&intern, uint32(len(title)))
	intern.Write(title)
	intern.Write(make([]byte, 12)) // 12 zero bytes (as in WinOLS 5.0 v859)
	wU32(&intern, 4)               // org = 2D
	wU32(&intern, 2)               // rwin
	wU32(&intern, 1)               // dataOrg = UByte
	wU32(&intern, 1)               // width = 1
	wU32(&intern, 10)              // radix = 10
	intern.Write(make([]byte, 120))
	// Flags + Cols=1, Rows=16, CurX=0, CurY=0, Prec=0xFFFFFFFF, Desc=0xFFFFFFFF, Unit=0xFFFFFFFF
	intern.Write([]byte{0, 0, 0, 0})
	wU32(&intern, 1)
	wU32(&intern, 16)
	wU32(&intern, 0)
	wU32(&intern, 0)
	wU32(&intern, 0xFFFFFFFF)
	wU32(&intern, 0xFFFFFFFF)
	wU32(&intern, 0xFFFFFFFF)
	wF64(&intern, 1.0)
	wF64(&intern, 0.0)
	wU32(&intern, 0x00001000) // Switch table start
	wU32(&intern, 0x00001010) // Switch table end (16 bytes)
	intern.Write(make([]byte, 32))
	// Axis X (none: src=0)
	wU32(&intern, 0xFFFFFFFF)
	wF64(&intern, 1.0)
	wF64(&intern, 0.0)
	wU32(&intern, 0) // src = none
	wU32(&intern, 0)
	wU32(&intern, 2) // HiLo
	wU32(&intern, 2)
	wU32(&intern, 10)
	intern.Write(make([]byte, 32))
	// Axis Y (EPROM: src=1, addr=0x2000, HiLo 16-bit DTC codes)
	wU32(&intern, 0xFFFFFFFF)
	wF64(&intern, 1.0)
	wF64(&intern, 0.0)
	wU32(&intern, 1)          // src = EPROM
	wU32(&intern, 0x00002000) // DTC code table addr
	wU32(&intern, 2)          // HiLo (BE)
	wU32(&intern, 2)          // width = 2
	wU32(&intern, 16)         // radix = hex
	intern.Write(make([]byte, 32))

	var zipBuf bytes.Buffer
	zw := zip.NewWriter(&zipBuf)
	fw, err := zw.Create("intern")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = fw.Write(intern.Bytes())
	_ = zw.Close()

	var kp bytes.Buffer
	wU32(&kp, uint32(len(magicKp)))
	kp.Write(magicKp)
	kp.WriteByte(0)    // NUL after "WinOLS File"
	wU32(&kp, 859)     // WinOLS 5.0 schema 859 (0x035B)
	sizePos := kp.Len()
	wU32(&kp, 0)
	kp.Write(make([]byte, 72)) // 72 zero bytes (exact WinOLS 5.0 v859 layout!)
	nameB := []byte("MM10JA_DTC.kp")
	wU32(&kp, uint32(len(nameB)))
	kp.Write(nameB)
	verB := []byte("OLS 5.0 (Windows)")
	wU32(&kp, uint32(len(verB)))
	kp.Write(verB)
	kp.Write(make([]byte, 200))
	kp.WriteByte(0x01)
	wU32(&kp, uint32(zipBuf.Len()))
	kp.Write(zipBuf.Bytes())
	kp.Write(make([]byte, 128))
	raw := kp.Bytes()
	binary.LittleEndian.PutUint32(raw[sizePos:sizePos+4], uint32(len(raw)))

	hdr, err := LeerKp(raw)
	if err != nil {
		t.Fatalf("LeerKp v859 failed: %v", err)
	}
	if hdr.Nombre != "MM10JA_DTC.kp" || hdr.Version != "OLS 5.0 (Windows)" {
		t.Fatalf("unexpected header: %+v", hdr)
	}
	ecu, ok := ParsearEcuDesdeKpBinario(raw, "MM10JA_DTC.kp")
	if !ok || ecu == nil || len(ecu.Caracteristicas) != 1 {
		t.Fatalf("ParsearEcuDesdeKpBinario v859 failed: ok=%v ecu=%+v", ok, ecu)
	}
	ch := ecu.Caracteristicas[0]
	if ch.Nombre != "DTC Switch OFF" || ch.Address == nil || *ch.Address != 0x1000 {
		t.Fatalf("unexpected map: %+v", ch)
	}
	if ch.AxisYAddr == nil || *ch.AxisYAddr != 0x2000 || ch.AxisYByteOrder != "MSB_LAST" {
		t.Fatalf("expected EPROM AxisY @ 0x2000 MSB_LAST, got addr=%v bo=%s", ch.AxisYAddr, ch.AxisYByteOrder)
	}

	// Verify Path A DTC detection links switch map @ 0x1000 with AxisY code table @ 0x2000
	rom := make([]byte, 0x4000)
	copy(rom[0x80:], []byte("MM10JAHW232_MPC5777"))
	for i := 0; i < 16; i++ {
		binary.BigEndian.PutUint16(rom[0x2000+i*2:], 0xFFFF)
	}
	realCodes := []uint16{0x0108, 0x0107, 0x0117, 0x0118, 0x0112, 0x0113, 0x0562, 0x0563, 0x0325, 0x0327}
	for i, c := range realCodes {
		binary.BigEndian.PutUint16(rom[0x2000+i*2:], c)
		rom[0x1000+i] = 0x93
	}
	orig := append([]byte(nil), rom...)
	img := DesdeBin(rom, 0)
	tbl := DetectarDTCs(img, orig, ecu)
	if tbl == nil || tbl.Source != "A2L" || len(tbl.Entries) != len(realCodes) {
		t.Fatalf("expected %d Path A DTCs from KP AxisY, got %+v", len(realCodes), tbl)
	}
	if tbl.Entries[0].Code != "P0108" || tbl.Entries[0].SwitchAddr != 0x1000 || !tbl.Entries[0].Active {
		t.Fatalf("unexpected first MM10JA DTC: %+v", tbl.Entries[0])
	}
	if changed, err := AlternarDTC(img, tbl, 0); err != nil || !changed {
		t.Fatalf("failed toggling MM10JA DTC OFF: changed=%v err=%v", changed, err)
	}
	if b, _ := img.Read(0x1000, 1); len(b) != 1 || b[0] != 0x00 {
		t.Fatalf("expected MM10JA switch byte 0x00 in MemoryImage, got %x", b)
	}
}

// TestDTCNoFalsePositiveP0002Flood reproduces the exact MD1CS003 Peugeot bug where 1021 repeated
// 0x0002 (P0002) entries crushed the real DTC table, and verifies 0 false positives + real table detection.
func TestDTCNoFalsePositiveP0002Flood(t *testing.T) {
	rom := make([]byte, 512*1024)
	copy(rom[0x100:], []byte("BOSCH_MD1CS003_TC298_10SW048912_0281035365"))

	// Plant the exact 1021-entry P0002 false-positive calibration region
	fakeOff := 0x40000
	seed := []uint16{0x130B, 0x0710, 0x0804, 0x1814, 0x171F, 0x3200, 0x3200}
	for i, w := range seed {
		binary.LittleEndian.PutUint16(rom[fakeOff+i*2:], w)
	}
	for i := len(seed); i < 1024; i++ {
		binary.LittleEndian.PutUint16(rom[fakeOff+i*2:], 0x0002)
	}

	// Plant a real Bosch MD1CS003 DTC code table (24 unique OBD-II codes) + parallel class byte table
	realOff := 0x60000
	realCodes := []uint16{
		0x0100, 0x0101, 0x0102, 0x0103, 0x0110, 0x0115, 0x0120, 0x0130,
		0x0234, 0x0299, 0x0300, 0x0335, 0x0401, 0x0402, 0x0403, 0x0420,
		0x0470, 0x0500, 0x2002, 0x20EE, 0x242F, 0x2452, 0x2463, 0x0606,
	}
	swOff := realOff + len(realCodes)*2 + 32
	for i, c := range realCodes {
		binary.LittleEndian.PutUint16(rom[realOff+i*2:], c)
		rom[swOff+i] = byte((i % 5) + 1)
	}

	orig := append([]byte(nil), rom...)
	img := DesdeBin(rom, 0)
	tbl := DetectarDTCs(img, orig, nil)
	if tbl == nil {
		t.Fatalf("expected real MD1CS003 DTC table to be detected, got nil")
	}
	if tbl.Family != "Bosch MD1/MG1" {
		t.Fatalf("expected family Bosch MD1/MG1, got %q", tbl.Family)
	}
	if tbl.CodeTableAddr != uint64(realOff) {
		t.Fatalf("picked wrong table @ 0x%X (want real @ 0x%X, NOT fake P0002 flood @ 0x%X)", tbl.CodeTableAddr, realOff, fakeOff)
	}
	for _, e := range tbl.Entries {
		if e.Code == "P0002" {
			t.Fatalf("false positive P0002 leaked into detected DTC list!")
		}
	}
	if len(tbl.Entries) != len(realCodes) {
		t.Fatalf("expected %d real DTCs, got %d", len(realCodes), len(tbl.Entries))
	}
}

// TestDTCDisblMaskInvert verifies that DFC_DisblMsk writes bit0=1 to disable and bit0=0 to re-enable.
func TestDTCDisblMaskInvert(t *testing.T) {
	rom := make([]byte, 0x2000)
	codes := []uint16{0x0401, 0x0420, 0x2002, 0x20EE}
	for i, c := range codes {
		binary.LittleEndian.PutUint16(rom[0x100+i*2:], c)
		rom[0x200+i] = 0x00 // bit0=0 -> ACTIVE in DisblMsk
	}
	orig := append([]byte(nil), rom...)
	img := DesdeBin(rom, 0)
	aC, aS := uint64(0x100), uint64(0x200)
	ecu := &Ecu{
		Caracteristicas: []Characteristic{
			{Nombre: "DFES_DTC_Tab", Address: &aC, Format: FormatUWord, ByteOrder: "MSB_FIRST", Dims: []int{4}},
			{Nombre: "DFC_DisblMsk_Tab", Address: &aS, Format: FormatUByte, ByteOrder: "MSB_FIRST", Dims: []int{4}},
		},
	}
	tbl := DetectarDTCs(img, orig, ecu)
	if tbl == nil || len(tbl.Entries) != 4 || !tbl.Entries[0].Active || !tbl.Entries[0].InvertMask {
		t.Fatalf("unexpected DisblMsk table: %+v", tbl)
	}
	if changed, err := AplicarEstadoDTC(img, tbl, 0, false); err != nil || !changed || tbl.Entries[0].Active {
		t.Fatalf("expected DisblMsk disable to succeed, got changed=%v err=%v active=%v", changed, err, tbl.Entries[0].Active)
	}
	if b, _ := img.Read(0x200, 1); len(b) != 1 || b[0] != 0x01 {
		t.Fatalf("expected DisblMsk disable to set bit0=1, got %x", b)
	}
	if nRest, err := RestaurarDTCs(img, tbl, nil); err != nil || nRest != 1 || !tbl.Entries[0].Active {
		t.Fatalf("expected DisblMsk restore to succeed, got nRest=%d err=%v active=%v", nRest, err, tbl.Entries[0].Active)
	}
	if b, _ := img.Read(0x200, 1); len(b) != 1 || b[0] != 0x00 {
		t.Fatalf("expected DisblMsk restore to reset bit0=0, got %x", b)
	}
}

// TestECUIdentificationRichFields verifies Claudio's ECU / MCU / HW / SW / Upgrade / SparePN / VIN extraction.
func TestECUIdentificationRichFields(t *testing.T) {
	// 1. Magneti Marelli MJD8F2 (Fiat/Opel/Suzuki)
	mjd := make([]byte, 4096)
	copy(mjd[0x40:], []byte("MARELLI MJD8F2 IAW_8F2 MPC5565 HW:MJ8DFHW00P SW:9445G176 SPARE:51879338 ZFA26300009123456"))
	p1 := DetectarPerfilECU(mjd)
	if !strings.Contains(p1.ModeloECU, "MJD8F2") {
		t.Errorf("expected MJD8F2 model, got %q", p1.ModeloECU)
	}
	if !strings.Contains(p1.MCU, "MPC5565") {
		t.Errorf("expected MPC5565 MCU, got %q", p1.MCU)
	}
	if p1.HWNumber != "MJ8DFHW00P" {
		t.Errorf("expected HW MJ8DFHW00P, got %q", p1.HWNumber)
	}
	if p1.SWVersion != "9445G176" {
		t.Errorf("expected SW 9445G176, got %q", p1.SWVersion)
	}
	if p1.SparePN != "51879338" {
		t.Errorf("expected SparePN 51879338, got %q", p1.SparePN)
	}
	if p1.VIN != "ZFA26300009123456" {
		t.Errorf("expected VIN ZFA26300009123456, got %q", p1.VIN)
	}

	// 2. Bosch MD1CS003 (PSA)
	md1 := make([]byte, 4096)
	copy(md1[0x80:], []byte("BOSCH MD1CS003 TC298 0281035365 10SW048912 9828345680"))
	p2 := DetectarPerfilECU(md1)
	if !strings.Contains(p2.ModeloECU, "MD1CS003") || p2.Familia != "MD1" {
		t.Errorf("expected MD1CS003 / MD1, got model=%q fam=%q", p2.ModeloECU, p2.Familia)
	}
	if !strings.Contains(p2.MCU, "TC298") || p2.HWNumber != "0281035365" || p2.SWVersion != "10SW048912" || p2.SWUpgrade != "9828345680" {
		t.Errorf("unexpected MD1CS003 IDs: mcu=%q hw=%q sw=%q upg=%q", p2.MCU, p2.HWNumber, p2.SWVersion, p2.SWUpgrade)
	}
}

// TestRawBinaryExtensionsBakMpcFls verifies .bak, .mpc, .fls, .epr load cleanly as raw binaries.
func TestRawBinaryExtensionsBakMpcFls(t *testing.T) {
	dir := t.TempDir()
	// Include leading ':' byte to prove raw-binary extensions are never misparsed as Intel HEX
	payload := []byte{':', 0x11, 0x22, 0x33, 'S', '1', 0xAA, 0xBB, 0xCC, 0xDD}
	for _, ext := range []string{".bak", ".mpc", ".fls", ".epr", ".dec", ".read"} {
		p := filepath.Join(dir, "ecu_dump"+ext)
		if err := os.WriteFile(p, payload, 0644); err != nil {
			t.Fatal(err)
		}
		img, f, err := LeerImagenConFormato(p)
		if err != nil || f != FormatoPlano || !bytes.Equal(img.ABin(), payload) {
			t.Fatalf("extension %s failed: f=%v err=%v", ext, f, err)
		}
	}
}

// TestOptionalRealSampleKPMPC runs optional real-file verification when BINOLS_TEST_KP / BINOLS_TEST_MPC env vars are provided.
func TestOptionalRealSampleKPMPC(t *testing.T) {
	kpPath := os.Getenv("BINOLS_TEST_KP")
	mpcPath := os.Getenv("BINOLS_TEST_MPC")
	if kpPath == "" || mpcPath == "" {
		t.Skip("optional real-sample check skipped without BINOLS_TEST_KP / BINOLS_TEST_MPC")
	}
	ecu, _, err := LeerArchivoPropietario(kpPath, nil)
	if err != nil || ecu == nil || len(ecu.Caracteristicas) < 4 {
		t.Fatalf("real KP failed: err=%v ecu=%+v", err, ecu)
	}
	t.Logf("Real KP loaded %d maps:", len(ecu.Caracteristicas))
	for _, c := range ecu.Caracteristicas {
		var a, ay uint64
		if c.Address != nil {
			a = *c.Address
		}
		if c.AxisYAddr != nil {
			ay = *c.AxisYAddr
		}
		t.Logf("  - %s @ 0x%X dims=%v fmt=%s bo=%s axisY=0x%X(%s)", c.Nombre, a, c.Dims, c.Format.Nombre(), c.ByteOrder, ay, c.AxisYByteOrder)
	}

	img, f, err := LeerImagenConFormato(mpcPath)
	if err != nil || f != FormatoPlano {
		t.Fatalf("real MPC failed: err=%v f=%v", err, f)
	}
	raw := img.ABin()
	prof := DetectarPerfilECU(raw)
	t.Logf("Real MPC ECU Profile: Model=%q Fam=%q MCU=%q HW=%q SW=%q Upg=%q Spare=%q VIN=%q",
		prof.ModeloECU, prof.Familia, prof.MCU, prof.HWNumber, prof.SWVersion, prof.SWUpgrade, prof.SparePN, prof.VIN)

	tblA := DetectarDTCs(img, raw, ecu)
	if tblA == nil || tblA.Source != "A2L" || len(tblA.Entries) < 50 {
		t.Fatalf("real MPC+KP Path A DTC failed: %+v", tblA)
	}
	t.Logf("Real MPC+KP Path A DTCs: %d entries (first 5: %s, %s, %s, %s, %s)",
		len(tblA.Entries), tblA.Entries[0].Code, tblA.Entries[1].Code, tblA.Entries[2].Code, tblA.Entries[3].Code, tblA.Entries[4].Code)

	tblB := DetectarDTCs(img, raw, nil)
	if tblB == nil || tblB.Source != "Structural" || len(tblB.Entries) < 50 {
		t.Fatalf("real MPC Path B structural DTC failed: %+v", tblB)
	}
	t.Logf("Real MPC Path B Structural DTCs: %d entries @ code=0x%X sw=0x%X mode=%s (first 5: %s, %s, %s, %s, %s)",
		len(tblB.Entries), tblB.CodeTableAddr, tblB.SwitchTblAddr, tblB.Entries[0].SwitchMode,
		tblB.Entries[0].Code, tblB.Entries[1].Code, tblB.Entries[2].Code, tblB.Entries[3].Code, tblB.Entries[4].Code)
}
