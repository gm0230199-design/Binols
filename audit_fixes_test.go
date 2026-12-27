package binols

import (
	"encoding/binary"
	"strings"
	"testing"
)

func TestExportarA2LEstandarASAP2YWinOLSInterop(t *testing.T) {
	addrLoHi := uint64(0x1000)
	addrHiLo := uint64(0x1200)
	ecu := &Ecu{
		Nombre: "Interop_WinOLS5",
		Caracteristicas: []Characteristic{
			{
				Nombre:    "LDRXN_LoHi",
				Address:   &addrLoHi,
				Format:    FormatUWord,
				ByteOrder: "MSB_FIRST", // Interno Binols = LoHi (Little-Endian)
				Dims:      []int{16},
			},
			{
				Nombre:    "Torque_HiLo",
				Address:   &addrHiLo,
				Format:    FormatUWord,
				ByteOrder: "MSB_LAST", // Interno Binols = HiLo (Big-Endian)
				Dims:      []int{8},
			},
		},
	}

	txt, err := GenerarTextoA2L(ecu)
	if err != nil {
		t.Fatalf("GenerarTextoA2L: %v", err)
	}
	// En estándar ASAM ASAP2 / WinOLS 5: LoHi debe exportarse como MSB_LAST y HiLo como MSB_FIRST
	if !strings.Contains(txt, "ASAP2_BYTE_ORDER: STANDARD") {
		t.Fatalf("falta cabecera estándar ASAP2 en exportación")
	}
	idxLoHi := strings.Index(txt, "CHARACTERISTIC LDRXN_LoHi")
	idxHiLo := strings.Index(txt, "CHARACTERISTIC Torque_HiLo")
	if idxLoHi < 0 || idxHiLo < 0 {
		t.Fatalf("faltan bloques CHARACTERISTIC en exportación")
	}
	blkLoHi := txt[idxLoHi:idxHiLo]
	blkHiLo := txt[idxHiLo:]
	if !strings.Contains(blkLoHi, "BYTE_ORDER MSB_LAST") {
		t.Fatalf("mapa LoHi debe exportarse como BYTE_ORDER MSB_LAST (estándar ASAP2/WinOLS), got:\n%s", blkLoHi)
	}
	if !strings.Contains(blkHiLo, "BYTE_ORDER MSB_FIRST") {
		t.Fatalf("mapa HiLo debe exportarse como BYTE_ORDER MSB_FIRST (estándar ASAP2/WinOLS), got:\n%s", blkHiLo)
	}

	// Round-trip en Binols debe recuperar exactamente el endianness interno original
	a2l, err := ParseA2l(txt)
	if err != nil {
		t.Fatalf("ParseA2l: %v", err)
	}
	re := EcuDesdeA2l(a2l)
	if c := re.Characteristic("LDRXN_LoHi"); c == nil || c.ByteOrder != "MSB_FIRST" {
		t.Fatalf("round-trip LDRXN_LoHi esperaba MSB_FIRST interno, got %+v", c)
	}
	if c := re.Characteristic("Torque_HiLo"); c == nil || c.ByteOrder != "MSB_LAST" {
		t.Fatalf("round-trip Torque_HiLo esperaba MSB_LAST interno, got %+v", c)
	}

	// Importar un A2L externo estándar generado por WinOLS 5 / ETAS (con CPU_TYPE / MSB_LAST=LoHi)
	winolsA2L := `ASAP2_VERSION 1 61
/begin PROJECT WinOLS_Export "Exported from WinOLS 5"
  /begin MODULE ME75 ""
    /begin MOD_COMMON ""
      CPU_TYPE "C167"
      BYTE_ORDER MSB_LAST
    /end MOD_COMMON
    /begin RECORD_LAYOUT RL_U16
      FNC_VALUES 1 UWORD COLUMN_DIR DIRECT
    /end RECORD_LAYOUT
    /begin CHARACTERISTIC LDRXN "Max load" CURVE 0x0010 RL_U16 0 NO_COMPU_METHOD 0 6000
      NUMBER 4
    /end CHARACTERISTIC
  /end MODULE
/end PROJECT`
	parsedW, err := ParseA2l(winolsA2L)
	if err != nil {
		t.Fatalf("ParseA2l WinOLS: %v", err)
	}
	ecuW := EcuDesdeA2l(parsedW)
	cw := ecuW.Characteristic("LDRXN")
	if cw == nil || cw.ByteOrder != "MSB_FIRST" {
		t.Fatalf("A2L WinOLS con MSB_LAST (LoHi) debe mapearse a MSB_FIRST interno, got %+v", cw)
	}
	raw := make([]byte, 0x40)
	binary.LittleEndian.PutUint16(raw[0x10:], 5163)
	img := DesdeBin(raw, 0)
	v, err := LeerValor(img, 0x10, cw.Format, cw.ByteOrder, 2)
	if err != nil || v.Entero != 5163 {
		t.Fatalf("lectura de A2L WinOLS LoHi esperada 5163, got %+v (err=%v)", v, err)
	}
}

func TestAutoAjustarByteOrderConBinario(t *testing.T) {
	// Simula A2L externo estándar SIN cabecera de herramienta (BYTE_ORDER MSB_LAST para ROM Little-Endian)
	raw := make([]byte, 0x200)
	// Eje RPM en 0x020: 800..6400 RPM (raw 3200..25600 / factor 0.25) en Little-Endian
	for i := 0; i < 8; i++ {
		binary.LittleEndian.PutUint16(raw[0x20+i*2:], uint16((i+1)*3200))
	}
	// Mapa en 0x080: valores 1000..4000 en Little-Endian (dentro de [0, 5000])
	for i := 0; i < 8; i++ {
		binary.LittleEndian.PutUint16(raw[0x80+i*2:], uint16(1000+i*300))
	}
	img := DesdeBin(raw, 0)
	addrMap := uint64(0x80)
	addrAx := uint64(0x20)
	lo, hi := 0.0, 5000.0
	ecu := &Ecu{
		CompuMethods: map[string]CompuMethod{
			"CM_RPM": {Nombre: "CM_RPM", ConversionType: "LINEAR", CoeffsLinear: [2]float64{0.25, 0}, TieneLinear: true},
		},
		Caracteristicas: []Characteristic{
			{
				Nombre:         "LDRXN",
				Address:        &addrMap,
				Format:         FormatUWord,
				ByteOrder:      "MSB_LAST", // Invertido respecto a ROM LE
				Dims:           []int{8},
				Lower:          &lo,
				Upper:          &hi,
				AxisXAddr:      &addrAx,
				AxisXFormat:    FormatUWord,
				AxisXByteOrder: "MSB_LAST",
				AxisXConv:      "CM_RPM",
			},
		},
	}
	changed := AutoAjustarByteOrderConBinario(ecu, img)
	if changed != 1 || ecu.Caracteristicas[0].ByteOrder != "MSB_FIRST" || ecu.Caracteristicas[0].AxisXByteOrder != "MSB_FIRST" {
		t.Fatalf("AutoAjustarByteOrderConBinario debía corregir a MSB_FIRST, changed=%d bo=%s ax=%s",
			changed, ecu.Caracteristicas[0].ByteOrder, ecu.Caracteristicas[0].AxisXByteOrder)
	}
}

func TestASAP2RowDirSinMatrixDimYColumnDir(t *testing.T) {
	src := `ASAP2_VERSION 1 61
/begin PROJECT P_DIR ""
  /begin MODULE M ""
    /begin RECORD_LAYOUT RL_ROW
      FNC_VALUES 1 UWORD ROW_DIR DIRECT
    /end RECORD_LAYOUT
    /begin RECORD_LAYOUT RL_COL
      FNC_VALUES 1 UWORD COLUMN_DIR DIRECT
    /end RECORD_LAYOUT
    /begin CHARACTERISTIC MAP_ROW "" MAP 0x100 RL_ROW 0 NO_COMPU_METHOD 0 65535
      /begin AXIS_DESCR FIX_AXIS nmot NO_COMPU_METHOD 12 0 6000
      /end AXIS_DESCR
      /begin AXIS_DESCR FIX_AXIS rl NO_COMPU_METHOD 8 0 200
      /end AXIS_DESCR
    /end CHARACTERISTIC
    /begin CHARACTERISTIC MAP_COL "" MAP 0x300 RL_COL 0 NO_COMPU_METHOD 0 65535
      /begin AXIS_DESCR FIX_AXIS nmot NO_COMPU_METHOD 12 0 6000
      /end AXIS_DESCR
      /begin AXIS_DESCR FIX_AXIS rl NO_COMPU_METHOD 8 0 200
      /end AXIS_DESCR
    /end CHARACTERISTIC
  /end MODULE
/end PROJECT`
	a2l, err := ParseA2l(src)
	if err != nil {
		t.Fatalf("ParseA2l: %v", err)
	}
	ecu := EcuDesdeA2l(a2l)
	mRow := ecu.Characteristic("MAP_ROW")
	if mRow == nil || len(mRow.Dims) != 2 || mRow.Dims[0] != 8 || mRow.Dims[1] != 12 || mRow.AxisXName != "nmot" || mRow.AxisYName != "rl" {
		t.Fatalf("MAP_ROW sin MATRIX_DIM esperaba Dims=[8,12] X=nmot Y=rl, got dims=%v X=%q Y=%q",
			mRow.Dims, mRow.AxisXName, mRow.AxisYName)
	}
	mCol := ecu.Characteristic("MAP_COL")
	if mCol == nil || len(mCol.Dims) != 2 || mCol.Dims[0] != 12 || mCol.Dims[1] != 8 || mCol.AxisYName != "nmot" || mCol.AxisXName != "rl" {
		t.Fatalf("MAP_COL sin MATRIX_DIM esperaba Dims=[12,8] Y=nmot X=rl, got dims=%v X=%q Y=%q",
			mCol.Dims, mCol.AxisXName, mCol.AxisYName)
	}
	if mRow.FncIndexMode != "ROW_DIR" || mCol.FncIndexMode != "COLUMN_DIR" {
		t.Fatalf("FncIndexMode inesperado: row=%q col=%q", mRow.FncIndexMode, mCol.FncIndexMode)
	}
}

func TestChecksumsME7DetectarYCorregir(t *testing.T) {
	// Construir ROM sintética Bosch ME7.5 de 256 KB con 16 páginas de 16 KB + tabla multipunto en 0x1FBFE + Main Checksum en 0x3FFE0
	const romSize = 0x40000
	rom := make([]byte, romSize)
	for i := range rom {
		rom[i] = byte((i*37 + 13) & 0xFF)
	}
	// Tabla de 2 regiones para Main Checksum en 0x1F700: [0x00000..0x0FFFF] + [0x20000..0x3FFFF]
	binary.LittleEndian.PutUint32(rom[0x1F700:], 0x800000)
	binary.LittleEndian.PutUint32(rom[0x1F704:], 0x80FFFF)
	binary.LittleEndian.PutUint32(rom[0x1F708:], 0x820000)
	binary.LittleEndian.PutUint32(rom[0x1F70C:], 0x83FFFF)

	// Rellenar tabla multipunto en 0x1FBFE (alineada a 2 bytes, 16 páginas x 16 bytes)
	tableOff := 0x1FBFE
	for pg := 0; pg < 16; pg++ {
		st := uint32(pg * 0x4000)
		en := st + 0x3FFF
		off := tableOff + pg*16
		binary.LittleEndian.PutUint32(rom[off:], 0x800000+st)
		binary.LittleEndian.PutUint32(rom[off+4:], 0x800000+en)
		// Poner un par provisional (0, ^0) para que la suma de la propia página 7 sea exacta
		binary.LittleEndian.PutUint32(rom[off+8:], 0)
		binary.LittleEndian.PutUint32(rom[off+12:], 0xFFFFFFFF)
	}
	// Inicializar Main Checksum en 0x3FFE0 como par (0, ^0) antes de sumar
	binary.LittleEndian.PutUint32(rom[romSize-0x20:], 0)
	binary.LittleEndian.PutUint32(rom[romSize-0x20+4:], 0xFFFFFFFF)

	pref := buildPrefixSum16LE(rom)
	for pg := 0; pg < 16; pg++ {
		st := uint64(pg * 0x4000)
		en := st + 0x3FFF
		s := sumRange16LE(pref, st, en)
		off := tableOff + pg*16
		binary.LittleEndian.PutUint32(rom[off+8:], s)
		binary.LittleEndian.PutUint32(rom[off+12:], ^s)
	}
	// Calcular Main Checksum exacto
	pref = buildPrefixSum16LE(rom)
	mainSum := sumRange16LE(pref, 0x00000, 0x0FFFF) + sumRange16LE(pref, 0x20000, 0x3FFFF)
	binary.LittleEndian.PutUint32(rom[romSize-0x20:], mainSum)
	binary.LittleEndian.PutUint32(rom[romSize-0x20+4:], ^mainSum)

	origCopy := append([]byte(nil), rom...)
	imgOri := DesdeBin(origCopy, 0)
	blksOri := DetectarChecksumsME7(imgOri)
	if len(blksOri) != 17 {
		t.Fatalf("esperados 17 bloques ME7 (16 MP + 1 MAIN), obtenidos %d", len(blksOri))
	}
	for _, b := range blksOri {
		if !b.Valido {
			t.Fatalf("bloque ME7 en ORI inválido: %+v", b)
		}
	}

	// Modificar mapa en página 5 (0x166F2), página 7 (0x1EAD2) y zona principal (0x25000)
	mod := append([]byte(nil), origCopy...)
	binary.LittleEndian.PutUint16(mod[0x166F2:], 28000)
	binary.LittleEndian.PutUint16(mod[0x1EAD2:], 5679)
	binary.LittleEndian.PutUint16(mod[0x25000:], 0x1234)
	imgMod := DesdeBin(mod, 0)

	// Sin original, DetectarChecksumsME7 debe encontrar las 3 páginas MP rotas
	blksBroken := DetectarChecksumsME7(imgMod)
	diffCnt := 0
	for _, b := range blksBroken {
		if !b.Valido {
			diffCnt++
		}
	}
	if diffCnt != 3 {
		t.Fatalf("esperados 3 bloques ME7_MP DIFF tras edición, got %d", diffCnt)
	}

	// RecalcularDesdeOriginal debe corregir los 3 MP + 1 MAIN = 4 bloques en <20ms
	fixed, _ := RecalcularDesdeOriginal(origCopy, imgMod)
	if fixed != 4 {
		t.Fatalf("RecalcularDesdeOriginal ME7 esperaba 4 bloques corregidos (3 MP + 1 MAIN), got %d", fixed)
	}
	blksFixed := DetectarChecksumsME7(imgMod)
	if len(blksFixed) != 17 {
		t.Fatalf("tras corregir, esperados 17 bloques ME7 íntegros, got %d", len(blksFixed))
	}
	for _, b := range blksFixed {
		if !b.Valido {
			t.Fatalf("bloque ME7 aún inválido tras corrección: %+v", b)
		}
	}
}

func TestCoberturaDeEcuDimensionesCompletas(t *testing.T) {
	aLDRXN := uint64(0x1EAD2)
	aNMAX := uint64(0x166F2)
	aKFMIRL := uint64(0x150B6)
	ecu := &Ecu{
		Caracteristicas: []Characteristic{
			{Nombre: "LDRXN", Address: &aLDRXN, Format: FormatUWord, Dims: []int{16}},      // 32 B
			{Nombre: "NMAX", Address: &aNMAX, Format: FormatUWord, Dims: nil},              // 2 B
			{Nombre: "KFMIRL", Address: &aKFMIRL, Format: FormatUWord, Dims: []int{16, 16}}, // 512 B
		},
	}
	cob := CoberturaDeEcu(ecu)
	if got := cob.BytesCubiertos(); got != 32+2+512 {
		t.Fatalf("BytesCubiertos esperado %d, obtenido %d", 32+2+512, got)
	}
	if !cob.Cubre(0x1EAD2) || !cob.Cubre(0x1EAF1) || cob.Cubre(0x1EAF2) {
		t.Fatalf("cobertura de LDRXN (0x1EAD2..0x1EAF2) incorrecta")
	}
	// Editar LDRXN completo y NMAX debe dar 0 bytes ocultos (shadow)
	ori := make([]byte, 0x20000)
	mod := make([]byte, 0x20000)
	for i := 0; i < 32; i++ {
		mod[0x1EAD2+i] = 0x55
	}
	mod[0x166F2] = 0x60
	mod[0x166F3] = 0x6D
	ocultos := CambiosOcultos(DesdeBin(ori, 0), DesdeBin(mod, 0), &cob)
	if len(ocultos) != 0 {
		t.Fatalf("esperados 0 bytes shadow al editar LDRXN y NMAX, got %d", len(ocultos))
	}
}
