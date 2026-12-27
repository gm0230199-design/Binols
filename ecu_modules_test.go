package binols

import (
	"encoding/binary"
	"testing"
)

func TestECUModules3LayerHybridAndApply(t *testing.T) {
	// 1. Crear imagen binaria Bosch EDC16 sintética con:
	//    - Par de histéresis EGR (2x20 uint16) en 0x0400
	//    - Switch estructural DPF en 0x0800
	//    - Mapa Hot-Start 9x9 en 0x0A00 (filas frías altas, filas calientes a 0)
	//    - Patrón OBD Read Lock Gen2 en 0x1000
	//    - Tabla DTC SAE J2012 (EGR + DPF + TVA + SAP + EVAP + MAF + IMMO) en 0x1400
	buf := make([]byte, 0x3000)
	copy(buf[0x40:], []byte("EDC15P_EDC17C46_BOSCH_TDI"))

	// EGR hysteresis pair at 0x0400
	for k := 0; k < 20; k++ {
		v1 := uint16(8500)
		v2 := uint16(7200)
		if k >= 14 {
			v1, v2 = 0, 0
		}
		binary.LittleEndian.PutUint16(buf[0x0400+k*2:0x0402+k*2], v1)
		binary.LittleEndian.PutUint16(buf[0x0400+40+k*2:0x0402+40+k*2], v2)
	}
	// DPF structural switch pattern at 0x0800
	copy(buf[0x0800:], []byte{0x01, 0x00, 0x01, 0x00, 0x00, 0x01, 0x01, 0x00})

	// Hot-Start 9x9 header + axes + 81 cells at 0x0A00
	binary.LittleEndian.PutUint16(buf[0x0A00:0x0A02], 9)
	binary.LittleEndian.PutUint16(buf[0x0A02:0x0A04], 9)
	hsData := 0x0A00 + 4 + 36
	for k := 0; k < 81; k++ {
		v := uint16(2400) // cold cranking 24 mg/st
		if k >= 54 {
			v = 0 // warm cranking zeroed (classic VAG Hot-Start bug)
		}
		binary.LittleEndian.PutUint16(buf[hsData+k*2:hsData+k*2+2], v)
	}

	// OBD Gen2 locked sequence at 0x1000
	copy(buf[0x1000:], []byte{0xDA, 0x02, 0x82, 0x33, 0x00, 0x90, 0x02, 0x23, 0x40, 0x00})

	// DTC table at 0x1400 + parallel switch bytes
	dtcCodes := []uint16{0x0401, 0x0402, 0x2002, 0x2463, 0x2100, 0x0410, 0x0441, 0x0101, 0x1570, 0x0420, 0x2004, 0x20EE}
	for i, code := range dtcCodes {
		binary.LittleEndian.PutUint16(buf[0x1400+i*2:0x1402+i*2], code)
		buf[0x1400+len(dtcCodes)*2+16+i] = 0x02
	}
	// Capa 3: datos para mapa NN 96% en 0x2000 + switches A2L en 0x2200..0x2220
	aNN := uint64(0x2000)
	aTVA := uint64(0x2200)
	aSAP := uint64(0x2210)
	aEVAP := uint64(0x2220)
	buf[0x2200], buf[0x2210], buf[0x2220] = 1, 1, 1
	for i := 0; i < 8; i++ {
		binary.LittleEndian.PutUint16(buf[0x2000+i*2:0x2002+i*2], 4000)
	}
	orig := append([]byte(nil), buf...)
	img := DesdeBin(buf, 0)

	ecu := &Ecu{
		Caracteristicas: []Characteristic{
			{Nombre: "EGR / Air Mass (2x4) [NN 96%]", Address: &aNN, Format: FormatUWord, ByteOrder: "MSB_FIRST", Dims: []int{2, 4}},
			{Nombre: "CWTVA_SWT", Address: &aTVA, Format: FormatUByte, ByteOrder: "MSB_FIRST", Dims: []int{1}},
			{Nombre: "CDSLS_SAP", Address: &aSAP, Format: FormatUByte, ByteOrder: "MSB_FIRST", Dims: []int{1}},
			{Nombre: "CDTES_EVAP", Address: &aEVAP, Format: FormatUByte, ByteOrder: "MSB_FIRST", Dims: []int{1}},
		},
	}

	dtcTbl := DetectarDTCs(img, orig, nil)
	if dtcTbl == nil || len(dtcTbl.Entries) != len(dtcCodes) {
		t.Fatalf("expected %d DTCs, got %+v", len(dtcCodes), dtcTbl)
	}

	// Verificar filtros rápidos por subsistema DTC
	if got := len(FiltrarDTCsPorGrupo(dtcTbl, "egr", "")); got != 2 {
		t.Fatalf("expected 2 EGR DTCs, got %d", got)
	}
	if got := len(FiltrarDTCsPorGrupo(dtcTbl, "dpf", "")); got != 2 {
		t.Fatalf("expected 2 DPF DTCs, got %d", got)
	}
	if got := len(FiltrarDTCsPorGrupo(dtcTbl, "tva", "")); got != 1 {
		t.Fatalf("expected 1 TVA DTC, got %d", got)
	}
	if got := len(FiltrarDTCsPorGrupo(dtcTbl, "sap_evap", "")); got != 2 {
		t.Fatalf("expected 2 SAP/EVAP DTCs, got %d", got)
	}
	if got := len(FiltrarDTCsPorGrupo(dtcTbl, "immo", "")); got != 1 {
		t.Fatalf("expected 1 IMMO DTC, got %d", got)
	}

	// Escaneo global de los 17 módulos
	allPlans := AnalizarTodosLosModulosECU(ecu, img, dtcTbl)
	if len(allPlans) != 17 {
		t.Fatalf("expected 17 module plans, got %d", len(allPlans))
	}

	// EGR debe encontrar 1 candidato Neuronal v3 (NN 96%) + 1 par histéresis BIN
	pEgr := allPlans[RecipeEGROff]
	if len(pEgr.Candidates) < 2 {
		t.Fatalf("expected >=2 EGR candidates (NN + BIN hysteresis), got %+v", pEgr.Candidates)
	}
	mm, bc, err := AplicarRecetaTuning(pEgr, img, ecu)
	if err != nil || mm < 2 || bc < 60 {
		t.Fatalf("apply EGR hybrid failed: mm=%d bc=%d err=%v", mm, bc, err)
	}
	// Verificar que la histéresis binaria en 0x0400 quedó a 0
	if raw, _ := img.Read(0x0400, 4); binary.LittleEndian.Uint16(raw[0:2]) != 0 {
		t.Fatalf("expected EGR binary hysteresis zeroed, got %X", raw)
	}

	// DPF switch binario estructural
	pDpf := allPlans[RecipeDPFOff]
	if len(pDpf.Candidates) != 1 || pDpf.Candidates[0].Source != "BIN" {
		t.Fatalf("expected 1 BIN DPF switch candidate, got %+v", pDpf.Candidates)
	}
	if mm, bc, err := AplicarRecetaTuning(pDpf, img, ecu); err != nil || mm != 1 || bc != 1 {
		t.Fatalf("apply DPF switch failed: mm=%d bc=%d err=%v", mm, bc, err)
	}
	if b, _ := img.Read(0x0805, 1); b[0] != 0x00 {
		t.Fatalf("expected DPF switch byte 0x00, got 0x%02X", b[0])
	}

	// Hot-Start Fix estructural (eleva celdas calientes 0 -> 1500 raw = 15 mg/st)
	pHS := allPlans[RecipeHotStartFix]
	if len(pHS.Candidates) != 1 || pHS.Candidates[0].Source != "BIN" {
		t.Fatalf("expected 1 BIN Hot-Start candidate, got %+v", pHS.Candidates)
	}
	if mm, bc, err := AplicarRecetaTuning(pHS, img, ecu); err != nil || mm != 1 || bc == 0 {
		t.Fatalf("apply Hot-Start failed: mm=%d bc=%d err=%v", mm, bc, err)
	}
	if raw, _ := img.Read(uint64(hsData+54*2), 2); binary.LittleEndian.Uint16(raw) != 1500 {
		t.Fatalf("expected warm cranking IQ raised to 1500, got %d", binary.LittleEndian.Uint16(raw))
	}

	// IMMO / OBD Read Unlock estructural
	pImmo := allPlans[RecipeIMMOOBD]
	if len(pImmo.Candidates) != 1 || pImmo.Candidates[0].Action != RecipeActPatchBytes {
		t.Fatalf("expected 1 OBD Unlock candidate, got %+v", pImmo.Candidates)
	}
	if mm, bc, err := AplicarRecetaTuning(pImmo, img, ecu); err != nil || mm != 1 || bc != 1 {
		t.Fatalf("apply OBD Unlock failed: mm=%d bc=%d err=%v", mm, bc, err)
	}
	if b, _ := img.Read(0x1003, 1); b[0] != 0x00 {
		t.Fatalf("expected OBD unlock byte 0x00 at 0x1003, got 0x%02X", b[0])
	}

	// TVA / SAP / EVAP A2L switches
	for _, rid := range []RecipeID{RecipeTVAOff, RecipeSAPOff, RecipeEVAPOff} {
		pl := allPlans[rid]
		if len(pl.Candidates) != 1 {
			t.Fatalf("expected 1 candidate for %s, got %d", rid, len(pl.Candidates))
		}
		if mm, bc, err := AplicarRecetaTuning(pl, img, ecu); err != nil || mm != 1 || bc != 1 {
			t.Fatalf("apply %s failed: mm=%d bc=%d err=%v", rid, mm, bc, err)
		}
	}
}
