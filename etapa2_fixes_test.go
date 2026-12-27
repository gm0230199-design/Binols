package binols

import (
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEtapa2A2LRoundTripPreservaMetadatosYFixAxisBloque(t *testing.T) {
	srcA2L := `ASAP2_VERSION 1 61
/begin PROJECT Bosch_EDC17_Audit "E2E Audit"
  /begin MODULE EDC17CP14 ""
    /begin MOD_PAR ""
      /begin MEMORY_SEGMENT FLASH "" CODE FLASH INTERN 0x0 0x4000 -1 -1 -1 -1 -1
      /end MEMORY_SEGMENT
    /end MOD_PAR
    /begin COMPU_METHOD CM_MBAR "Boost mbar" LINEAR "%6.1" "mbar"
      COEFFS_LINEAR 0.1 0.0
    /end COMPU_METHOD
    /begin CHARACTERISTIC Boost_Target_12x16 "Boost target" MAP 0x100 __UWORD_S 0 CM_MBAR 0 3500
      MATRIX_DIM 12 16 1
      BYTE_ORDER MSB_FIRST
    /end CHARACTERISTIC
    /begin CHARACTERISTIC Torque_Lim_1x16 "Torque limit" CURVE 0x400 __UWORD_S 0 NO_COMPU_METHOD 0 6000
      MATRIX_DIM 16 1 1
      BYTE_ORDER MSB_FIRST
    /end CHARACTERISTIC
  /end MODULE
/end PROJECT
`
	a2l, err := ParseA2l(srcA2L)
	if err != nil {
		t.Fatalf("ParseA2l: %v", err)
	}
	ecu := EcuDesdeA2l(a2l)
	if ecu.Nombre != "Bosch_EDC17_Audit" || ecu.ModuleNombre != "EDC17CP14" {
		t.Fatalf("PROJECT/MODULE no preservados: nombre=%q mod=%q", ecu.Nombre, ecu.ModuleNombre)
	}
	if len(ecu.Caracteristicas) != 2 {
		t.Fatalf("esperadas 2 características, got %d", len(ecu.Caracteristicas))
	}

	// Simular edición de Eje X manual en Boost_Target_12x16 (como en Etapa 1)
	pts := make([]float64, 16)
	for i := 0; i < 16; i++ {
		pts[i] = math.Round((float64(i)*100.0/15.0)*10.0) / 10.0
	}
	ecu.Caracteristicas[0].AxisXName = "Engine Speed"
	ecu.Caracteristicas[0].AxisXUnit = "rpm"
	ecu.Caracteristicas[0].AxisX = pts

	txt, err := GenerarTextoA2L(ecu)
	if err != nil {
		t.Fatalf("GenerarTextoA2L: %v", err)
	}

	// H2: /begin FIX_AXIS_PAR_LIST ... /end FIX_AXIS_PAR_LIST y 2 AXIS_DESCR en MAP 2D
	if !strings.Contains(txt, "/begin FIX_AXIS_PAR_LIST") || !strings.Contains(txt, "/end FIX_AXIS_PAR_LIST") {
		t.Fatalf("falta bloque estándar /begin FIX_AXIS_PAR_LIST ... /end FIX_AXIS_PAR_LIST:\n%s", txt)
	}
	// H3: PROJECT/MODULE, descripciones, UpperLimit 3500, CM_MBAR, CURVE preservado
	if !strings.Contains(txt, "/begin PROJECT Bosch_EDC17_Audit") || !strings.Contains(txt, "/begin MODULE EDC17CP14") {
		t.Fatalf("PROJECT/MODULE perdidos en export:\n%s", txt)
	}
	if !strings.Contains(txt, `CHARACTERISTIC Boost_Target_12x16 "Boost target"`) {
		t.Fatalf("descripción Boost target perdida:\n%s", txt)
	}
	if !strings.Contains(txt, "CM_MBAR 0 3500") {
		t.Fatalf("CM_MBAR o UpperLimit 3500 perdido:\n%s", txt)
	}
	if !strings.Contains(txt, `CHARACTERISTIC Torque_Lim_1x16 "Torque limit"`) {
		t.Fatalf("descripción Torque limit perdida:\n%s", txt)
	}
	idxT := strings.Index(txt, "CHARACTERISTIC Torque_Lim_1x16")
	if idxT < 0 || !strings.Contains(txt[idxT:], "CURVE 0x400") {
		t.Fatalf("Torque_Lim_1x16 degradado de CURVE a MAP:\n%s", txt[idxT:])
	}
	// H10: CM_UNIT_rpm debe inferir %6.1 por puntos 6.7 / 13.3
	if !strings.Contains(txt, "COMPU_METHOD CM_UNIT_rpm") || !strings.Contains(txt, `LINEAR "%6.1" "rpm"`) {
		t.Fatalf("CM_UNIT_rpm no infirió %%6.1 para decimales:\n%s", txt)
	}

	// Round-trip completo en Binols
	a2lRe, err := ParseA2l(txt)
	if err != nil {
		t.Fatalf("ParseA2l round-trip: %v", err)
	}
	re := EcuDesdeA2l(a2lRe)
	c0 := re.Characteristic("Boost_Target_12x16")
	if c0 == nil {
		t.Fatalf("Boost_Target_12x16 perdido en round-trip")
	}
	if c0.Descripcion != "Boost target" {
		t.Fatalf("Descripcion c0 esperada 'Boost target', got %q", c0.Descripcion)
	}
	if c0.Upper == nil || math.Abs(*c0.Upper-3500) > 1e-6 {
		t.Fatalf("Upper c0 esperado 3500, got %v", c0.Upper)
	}
	if len(c0.AxisX) != 16 || math.Abs(c0.AxisX[1]-6.7) > 1e-6 || math.Abs(c0.AxisX[15]-100.0) > 1e-6 {
		t.Fatalf("AxisX /begin FIX_AXIS_PAR_LIST no recargó bien: %v", c0.AxisX)
	}
	if len(c0.AxisY) != 12 {
		t.Fatalf("MAP 2D debe tener también 2º AXIS_DESCR (12 puntos Y), got %d", len(c0.AxisY))
	}
	c1 := re.Characteristic("Torque_Lim_1x16")
	if c1 == nil || c1.TipoASAP2 != "CURVE" || c1.Descripcion != "Torque limit" {
		t.Fatalf("Torque_Lim_1x16 round-trip falló: %+v", c1)
	}
}

func TestEtapa2ChecksumsSinFalsosPositivosEnDemo16KB(t *testing.T) {
	demoBin := filepath.Join("ui", "REFERENCIAS", "capturas_audit_e2e", "bosch_edc17_demo.bin")
	raw, err := os.ReadFile(demoBin)
	if err != nil {
		t.Skipf("binario demo no disponible: %v", err)
	}
	img := DesdeBin(raw, 0)
	lim := LimitesDefecto(0, uint64(len(raw)))
	apps, _ := EscanearTodosPerfilesEstado(img, lim)
	if len(apps) != 0 {
		t.Fatalf("esperados 0 falsos positivos en demo sintético 16KB, obtenidos %d (ej: %+v)", len(apps), apps[0])
	}

	// Verificar que un bloque CRC16-CCITT real alineado de 512 B sigue detectándose
	buf := make([]byte, 1024)
	for i := 0; i < 512; i++ {
		buf[i] = byte((i*37 + 13) & 0xFF)
	}
	crc := AlgoCRC16CCITT.Calcular(buf[:512])
	binary.BigEndian.PutUint16(buf[512:514], uint16(crc))
	imgReal := DesdeBin(buf, 0)
	appsReal, _ := EscanearTodosPerfilesEstado(imgReal, LimitesDefecto(0, uint64(len(buf))))
	found := false
	for _, a := range appsReal {
		if a.DireccionChecksum == 512 && a.Inicio == 0 && a.Fin == 512 && a.Algoritmo == AlgoCRC16CCITT {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("bloque CRC16-CCITT real alineado de 512 B dejó de detectarse; hallazgos=%d", len(appsReal))
	}
}
