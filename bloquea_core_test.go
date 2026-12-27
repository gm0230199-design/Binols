package binols

import (
	"path/filepath"
	"testing"
)

func TestEvaluarCompatibilidadA2LHonesta(t *testing.T) {
	a2lTxt := `/begin PROJECT DEMO ""
/begin MODULE MOD1 ""
/begin CHARACTERISTIC KFMIRL_Carga "Target Load" MAP 0x1000 RL_UWORD 0 CM_ID 0 100
  MATRIX_DIM 4 4 1
/end CHARACTERISTIC
/begin CHARACTERISTIC KFZW_Avance "Ignition" MAP 0x1100 RL_UWORD 0 CM_ID 0 100
  MATRIX_DIM 4 4 1
/end CHARACTERISTIC
/begin CHARACTERISTIC LDRXN_Boost "Boost Limit" CURVE 0x1200 RL_UWORD 0 CM_ID 0 100
  NUMBER 8
/end CHARACTERISTIC
/begin CHARACTERISTIC NMAX_RPM "RPM Limit" VALUE 0x1300 RL_UWORD 0 CM_ID 0 100
/end CHARACTERISTIC
/end MODULE
/end PROJECT
`
	a2l, err := ParseA2l(a2lTxt)
	if err != nil {
		t.Fatalf("ParseA2l: %v", err)
	}
	ecu := EcuDesdeA2l(a2l)

	// 1) Sin ROM -> NO_ROM
	repNoRom := EvaluarCompatibilidadA2L(a2l, ecu, nil)
	if repNoRom.Verdict != A2LCompatNoROM || repNoRom.Total != 4 {
		t.Fatalf("esperado NO_ROM total=4, obt=%+v", repNoRom)
	}

	// 2) ROM 16 KB sin EPK pero 4/4 (100 %) en rango -> OK_NO_EPK (NUNCA 0% incompatible!)
	img := &MemoryImage{
		Segmentos: []Segmento{{Inicio: 0, Bytes: make([]byte, 0x4000)}},
	}
	repOK := EvaluarCompatibilidadA2L(a2l, ecu, img)
	if repOK.Verdict != A2LCompatOKNoEPK || repOK.ValidInROM != 4 || repOK.OutOfRange != 0 || repOK.PctInROM < 99.9 {
		t.Fatalf("falso negativo en compatibilidad A2L: %+v", repOK)
	}
	if repOK.CountMaps != 2 || repOK.CountCurves != 1 || repOK.CountValues != 1 {
		t.Fatalf("conteo de tipos incorrecto: %+v", repOK)
	}

	// 3) Agrupación por prefijo y filtrado selectivo
	groups := AgruparCaracteristicasA2L(ecu)
	if len(groups) != 4 {
		t.Fatalf("esperados 4 grupos de prefijo, obt=%d (%+v)", len(groups), groups)
	}
	sel := map[int]bool{0: true, 2: true}
	ecuF := FiltrarEcuPorSeleccion(ecu, sel)
	if len(ecuF.Caracteristicas) != 2 {
		t.Fatalf("esperadas 2 características filtradas, obt=%d", len(ecuF.Caracteristicas))
	}

	// 4) ROM diminuta (256 B) donde 0/4 caen en rango -> INCOMPATIBLE
	imgSmall := &MemoryImage{
		Segmentos: []Segmento{{Inicio: 0, Bytes: make([]byte, 0x100)}},
	}
	repBad := EvaluarCompatibilidadA2L(a2l, ecu, imgSmall)
	if repBad.Verdict != A2LCompatIncompatible || repBad.OutOfRange != 4 {
		t.Fatalf("esperado INCOMPATIBLE, obt=%+v", repBad)
	}
}

func TestProyectoMetadataCRMRoundTripYPotencia(t *testing.T) {
	if kw := HPToKW(150); kw != 110 {
		t.Fatalf("HPToKW(150)=%d, esperado 110", kw)
	}
	if hp := KWToHP(110); hp != 150 {
		t.Fatalf("KWToHP(110)=%d, esperado 150", hp)
	}

	orig := make([]byte, 256)
	p := NuevoProyectoBinols("Bora_ME75", "bora.bin", "bora.a2l", orig, 0, nil)
	p.Metadata = ProyectoMetadata{
		Vehicle:       "VW Bora 1.8T",
		Engine:        "AUQ 1.8T 20V",
		PowerHP:       180,
		PowerKW:       HPToKW(180),
		TorqueNm:      235,
		Displacement:  "1.8L",
		EmissionStd:   "Euro 4",
		ProjectStatus: "Stage 1",
		EcuType:       "Bosch ME7.5",
		EcuProdNum:    "0261206887",
		HWNumber:      "06A906032DR",
		SWNumber:      "360646",
		Author:        "Taller Pro",
		CustomerName:  "Carlos M.",
		CustomerID:    "CLI-042",
		LicensePlate:  "4521-KLM",
		VIN:           "WVWZZZ1JZ1W123456",
		UserFields:    [6]string{"Downpipe", "FMIC", "98 RON", "", "", "OK"},
		Notes:         "Prueba CRM completa",
	}

	outPath := filepath.Join(t.TempDir(), "crm_test.bproj")
	if err := GuardarProyectoBProj(outPath, p); err != nil {
		t.Fatalf("GuardarProyectoBProj: %v", err)
	}
	p2, err := CargarProyectoBProj(outPath)
	if err != nil {
		t.Fatalf("CargarProyectoBProj: %v", err)
	}
	if p2.Metadata.CustomerName != "Carlos M." || p2.Metadata.VIN != "WVWZZZ1JZ1W123456" ||
		p2.Metadata.PowerKW != 132 || p2.Metadata.TorqueNm != 235 || p2.Metadata.UserFields[2] != "98 RON" {
		t.Fatalf("round-trip CRM corrupto: %+v", p2.Metadata)
	}
}
