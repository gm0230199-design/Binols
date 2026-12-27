package binols

import "testing"

const muestraASAP2Estandar = `ASAP2_VERSION 1 61
/begin PROJECT P1 ""
  /begin MODULE M1 ""
    /begin MOD_PAR ""
      /begin MEMORY_SEGMENT Pst9000000
        ""
        CODE FLASH INTERN 0x9000000 0x1000 -1 -1 -1 -1 -1
      /end MEMORY_SEGMENT
      /begin MEMORY_SEGMENT Dst9001000
        ""
        DATA FLASH INTERN 0x9001000 0x1000 -1 -1 -1 -1 -1
      /end MEMORY_SEGMENT
    /end MOD_PAR

    /begin RECORD_LAYOUT GkfWU16
      ALIGNMENT_WORD 2
      FNC_VALUES 1 UWORD COLUMN_DIR DIRECT
    /end RECORD_LAYOUT

    /begin COMPU_METHOD CM_HFM
      "HFM conversion"
      RAT_FUNC
      "%8.3" "kg/h"
      COEFFS 0 10 0 0 0 1
    /end COMPU_METHOD

    /begin CHARACTERISTIC AKR_dmHFMThdMin_C
      "Minimum threshold"
      VALUE
      0x9001010
      GkfWU16
      6553.5
      CM_HFM
      0 6553.5
      BYTE_ORDER MSB_FIRST
    /end CHARACTERISTIC
  /end MODULE
/end PROJECT
`

func TestASAP2PosicionalLayoutCompuYOffset(t *testing.T) {
	a2l, err := ParseA2l(muestraASAP2Estandar)
	if err != nil {
		t.Fatalf("ParseA2l fallo: %v", err)
	}
	ecu := EcuDesdeA2l(a2l)

	// OP-032.2: MEMORY_SEGMENT posicional
	if len(ecu.Segmentos) != 2 {
		t.Fatalf("esperados 2 segmentos, got %d", len(ecu.Segmentos))
	}
	s0, s1 := ecu.Segmentos[0], ecu.Segmentos[1]
	if s0.Address == nil || *s0.Address != 0x9000000 || s0.Size == nil || *s0.Size != 0x1000 || s0.PrgType != "CODE" || s0.MemoryType != "FLASH" || s0.Attribute != "INTERN" {
		t.Fatalf("segmento 0 inesperado: %+v", s0)
	}
	if s1.Address == nil || *s1.Address != 0x9001000 || !s1.TieneOffsets || s1.Offsets[0] != -1 {
		t.Fatalf("segmento 1 inesperado: %+v", s1)
	}

	// OP-032.3: RECORD_LAYOUT y COMPU_METHOD
	rl, ok := ecu.RecordLayouts["GkfWU16"]
	if !ok || rl.FncDatatype != FormatUWord {
		t.Fatalf("record layout GkfWU16 inesperado: ok=%v %+v", ok, rl)
	}
	cm, ok := ecu.CompuMethods["CM_HFM"]
	if !ok || cm.Unit != "kg/h" || !cm.TieneCoeffs {
		t.Fatalf("compu method CM_HFM inesperado: ok=%v %+v", ok, cm)
	}
	if phys := cm.AValorFisico(250); phys != 25.0 {
		t.Fatalf("AValorFisico(250) esperado 25.0, got %v", phys)
	}

	// OP-032.1: CHARACTERISTIC posicional resuelta con layout y compu
	c := ecu.Characteristic("AKR_dmHFMThdMin_C")
	if c == nil || c.Address == nil || *c.Address != 0x9001010 {
		t.Fatalf("caracteristica direccion inesperada: %+v", c)
	}
	if c.Format != FormatUWord || c.Unit != "kg/h" || c.Deposit != "GkfWU16" || c.ByteOrder != "MSB_FIRST" {
		t.Fatalf("caracteristica campos inesperados: %+v", c)
	}
	if c.Lower == nil || *c.Lower != 0 || c.Upper == nil || *c.Upper != 6553.5 {
		t.Fatalf("limites inesperados: lower=%v upper=%v", c.Lower, c.Upper)
	}

	// OP-032.4: Direccion de ECU a desplazamiento de fichero (0x2000 bytes = 0x9000000..0x9002000)
	raw := make([]byte, 0x2000)
	raw[0x1010] = 0xFA // 250 LE
	raw[0x1011] = 0x00
	img := DesdeBin(raw, 0)
	off, ok := ecu.ResolverDireccion(img, 0x9001010)
	if !ok || off != 0x1010 {
		t.Fatalf("ResolverDireccion fallo: ok=%v off=0x%X (esp 0x1010)", ok, off)
	}
	v, err := LeerValor(img, off, c.Format, c.ByteOrder, c.Format.Tamano())
	if err != nil || v.Entero != 250 {
		t.Fatalf("LeerValor en offset resuelto fallo: v=%+v err=%v", v, err)
	}
}

func TestQuickFixNoProponeSobreA2LIlegible(t *testing.T) {
	ecu := &Ecu{
		Caracteristicas: []Characteristic{
			{Nombre: "mal_nombre_sin_dir", Address: nil, Format: FormatOtro},
		},
	}
	img := DesdeBin(make([]byte, 64), 0)
	props := ProponerQuickFix(ecu, ecu.Caracteristicas, ReglasPorDefecto(), img)
	if len(props) != 0 {
		t.Fatalf("quickfix no debe proponer correcciones sobre A2L sin direcciones/tipos: got %d", len(props))
	}
}

func TestASAP2LayoutsImplicitosYEscribirValorReal(t *testing.T) {
	src := `ASAP2_VERSION 1 61
/begin PROJECT P_IMP ""
  /begin MODULE M1 ""
    /begin CHARACTERISTIC Boost_U16 "" MAP 0x100 __UWORD_S 0 NO_COMPU_METHOD 0 5000
      BYTE_ORDER MSB_FIRST
    /end CHARACTERISTIC
    /begin CHARACTERISTIC Trim_S16 "" VALUE 0x200 __SWORD_Z 0 NO_COMPU_METHOD -1000 1000
      BYTE_ORDER MSB_FIRST
    /end CHARACTERISTIC
    /begin CHARACTERISTIC Lambda_F32 "" VALUE 0x300 FLOAT32_IEEE 0 NO_COMPU_METHOD 0.5 2.0
      BYTE_ORDER MSB_FIRST
    /end CHARACTERISTIC
  /end MODULE
/end PROJECT`
	a2l, err := ParseA2l(src)
	if err != nil {
		t.Fatalf("ParseA2l: %v", err)
	}
	ecu := EcuDesdeA2l(a2l)
	if c := ecu.Characteristic("Boost_U16"); c == nil || c.Format != FormatUWord {
		t.Fatalf("esperado FormatUWord para __UWORD_S sin RECORD_LAYOUT explícito, got %+v", c)
	}
	if c := ecu.Characteristic("Trim_S16"); c == nil || c.Format != FormatSWord {
		t.Fatalf("esperado FormatSWord para __SWORD_Z, got %+v", c)
	}
	cf := ecu.Characteristic("Lambda_F32")
	if cf == nil || cf.Format != FormatFloat {
		t.Fatalf("esperado FormatFloat para FLOAT32_IEEE, got %+v", cf)
	}

	img := DesdeBin(make([]byte, 0x400), 0)
	if err := EscribirValorReal(img, 0x300, FormatFloat, "MSB_FIRST", 0.85); err != nil {
		t.Fatalf("EscribirValorReal: %v", err)
	}
	v, err := LeerValor(img, 0x300, FormatFloat, "MSB_FIRST", 4)
	if err != nil || v.Kind != ValorReal || v.Real < 0.849 || v.Real > 0.851 {
		t.Fatalf("LeerValor Float32 esperado ~0.85, obtenido %+v (err=%v)", v, err)
	}
}
