package binols

import (
	"math"
	"strings"
	"testing"
)

// T11b: Parser nativo Bosch DAMOS (.dam) — registros con barra (/FKT, /UMR, /STU, /FWE, /KLI, /KFW),
// diéresis Latin-1/Windows-1252, conversión lineal, ejes enlazados y carpetas.
func TestParsearDAMSlashRecordsAndLatin1(t *testing.T) {
	// Simular DAMOS clásico Bosch en Windows-1252 con diéresis (ü = 0xFC, ° = 0xB0)
	damBytes := []byte("DAMOS-Datei ME7.5\r\n" +
		"/SPZ, INTEL, LOHI\r\n" +
		"/FKT, IGN, {Z\xfcndwinkel}, {Ignition timing}\r\n" +
		"/UMR, U_DEG, {Grad KW}, {\xb0KW}, 0.75, -23.4\r\n" +
		"/UMR, U_RPM, {Drehzahl}, {1/min}, 40, 0\r\n" +
		"/STU, SNM16, {St\xfctzstellen Drehzahl}, $1306E, 16, UWORD, U_RPM\r\n" +
		"/STU, SRL11, {St\xfctzstellen Luftf\xfcllung}, $1684E, 11, UBYTE\r\n" +
		"/FWE, CDHSHE, {Codewort Heizung Sonde}, $01819F, 1, UBYTE\r\n" +
		"/KLI, KLLAM, {Lambda Wirkungsgrad}, $1157B, 10, UBYTE, SNM16\r\n" +
		"/KFW, KFZWOP, {Optimaler Z\xfcndwinkel}, $11585, 16, 11, SBYTE, U_DEG, SNM16, SRL11\r\n")

	if !PareceDAMOS(damBytes) {
		t.Fatalf("PareceDAMOS debe reconocer archivo Bosch DAMOS clásico")
	}
	ecu, err := ParsearDAM(damBytes, "ME75.dam")
	if err != nil {
		t.Fatalf("ParsearDAM falló: %v", err)
	}
	if len(ecu.Caracteristicas) != 3 {
		t.Fatalf("esperadas 3 características DAMOS, obtenidas %d", len(ecu.Caracteristicas))
	}

	// 1) Scalar /FWE 1x1 (Dims=nil, UBYTE @ 0x01819F)
	sc := ecu.Caracteristicas[0]
	if sc.Nombre != "CDHSHE" || sc.Address == nil || *sc.Address != 0x01819F || sc.Format != FormatUByte || len(sc.Dims) != 0 {
		t.Fatalf("scalar /FWE incorrecto: %+v", sc)
	}
	if sc.Folder != "Zündwinkel" {
		t.Fatalf("folder Windows-1252 mal decodificado: %q", sc.Folder)
	}

	// 2) Curva /KLI 10x1 con eje SNM16
	cur := ecu.Caracteristicas[1]
	if cur.Nombre != "KLLAM" || cur.Address == nil || *cur.Address != 0x1157B || len(cur.Dims) != 1 || cur.Dims[0] != 10 {
		t.Fatalf("curva /KLI incorrecta: %+v", cur)
	}
	if cur.AxisXAddr == nil || *cur.AxisXAddr != 0x1306E {
		t.Fatalf("AxisXAddr /KLI esperado 0x1306E, obtenido %v", cur.AxisXAddr)
	}

	// 3) Mapa 2D /KFW 11x16 con conversión U_DEG, ejes X/Y y descripción con diéresis
	mp := ecu.Caracteristicas[2]
	if mp.Nombre != "KFZWOP" || mp.Address == nil || *mp.Address != 0x11585 || len(mp.Dims) != 2 || mp.Dims[0] != 11 || mp.Dims[1] != 16 {
		t.Fatalf("mapa /KFW incorrecto: %+v", mp)
	}
	if mp.Descripcion != "Optimaler Zündwinkel" {
		t.Fatalf("descripción DAMOS esperada con ü UTF-8, obtenida %q", mp.Descripcion)
	}
	if mp.Unit != "°KW" {
		t.Fatalf("unidad DAMOS esperada '°KW', obtenida %q", mp.Unit)
	}
	cm, ok := ecu.CompuMethods[mp.Conversion]
	if !ok || !cm.TieneLinear || math.Abs(cm.CoeffsLinear[0]-0.75) > 1e-6 || math.Abs(cm.CoeffsLinear[1]-(-23.4)) > 1e-6 {
		t.Fatalf("CompuMethod /UMR incorrecto: %+v", cm)
	}
	if mp.AxisXAddr == nil || *mp.AxisXAddr != 0x1306E || mp.AxisYAddr == nil || *mp.AxisYAddr != 0x1684E {
		t.Fatalf("ejes X/Y /KFW mal enlazados: X=%v Y=%v", mp.AxisXAddr, mp.AxisYAddr)
	}
}

// T11b: Bloques de texto DAMOS/DCM (FESTWERT / KENNFELD ... END)
func TestParsearDAMKeywordBlocks(t *testing.T) {
	dcm := `FESTWERT NMAX
  LANGNAME "Drehzahlbegrenzung"
  FUNKTION Limiters
  ADRESSE 0x1F200
  TYP UWORD LOHI
  FAKTOR 0.25
  EINHEIT_W "1/min"
END

KENNFELD KFMIRL 16 12
  LANGNAME "Soll-Fuellung"
  FUNKTION Torque
  ADRESSE $12340
  TYP UWORD LOHI
  FAKTOR 0,023438
  EINHEIT_W "%"
END
`
	if !PareceDAMOS([]byte(dcm)) {
		t.Fatalf("PareceDAMOS debe detectar bloques FESTWERT/KENNFELD")
	}
	ecu, err := ParsearDAM([]byte(dcm), "block.dam")
	if err != nil {
		t.Fatalf("ParsearDAM keyword blocks falló: %v", err)
	}
	if len(ecu.Caracteristicas) != 2 {
		t.Fatalf("esperadas 2 características, obtenidas %d", len(ecu.Caracteristicas))
	}
	if ecu.Caracteristicas[1].Nombre != "KFMIRL" || len(ecu.Caracteristicas[1].Dims) != 2 ||
		ecu.Caracteristicas[1].Dims[0] != 12 || ecu.Caracteristicas[1].Dims[1] != 16 {
		t.Fatalf("KENNFELD mal parseado: %+v", ecu.Caracteristicas[1])
	}
}

// T10: Map Pack CSV estilo WinOLS con punto y coma ';', coma decimal, Size '16x11', '$addr', 'DataOrg=eLoHi' y 'FolderName'.
func TestImportarListaMapasCSVWinOLSAndClassifier(t *testing.T) {
	winolsCSV := "\uFEFFName;IdName;FolderName;StartAddr;Size;DataOrg;bSigned;Fieldvalues.Factor;Fieldvalues.Offset;Fieldvalues.Unit;AxisX.DataAddr;AxisY.DataAddr\r\n" +
		"optimaler Zündwinkel;KFZWOP;MDBAS: 8.30;$11585;16x11;eByte;1;0,75;0;°KW;$1306E;$1684E\r\n" +
		"Torque limiter;KFMIZUOF;Limiters;0x19EC6;4x1;eLoHi;0;0,023438;0;%;;\r\n" +
		"Cat code word;CDHSHE;Catalyst;1819F;1x1;8Bit;0;1;0;;;\r\n"

	if !EsCSVMapPack([]byte(winolsCSV)) {
		t.Fatalf("EsCSVMapPack debe reconocer WinOLS Map Pack CSV")
	}
	datalogCSV := "Time,RPM,Boost_mbar,AFR,IAT_C\n0.00,2000,1200,14.7,28\n0.10,2100,1250,14.5,29\n"
	if EsCSVMapPack([]byte(datalogCSV)) {
		t.Fatalf("EsCSVMapPack NO debe clasificar un datalog como Map Pack CSV")
	}

	ecu, err := ImportarListaMapasCSV(winolsCSV, "mappack.csv")
	if err != nil {
		t.Fatalf("ImportarListaMapasCSV WinOLS falló: %v", err)
	}
	if len(ecu.Caracteristicas) != 3 {
		t.Fatalf("esperados 3 mapas CSV, obtenidos %d", len(ecu.Caracteristicas))
	}

	m0 := ecu.Caracteristicas[0]
	if m0.Nombre != "KFZWOP" || m0.Descripcion != "optimaler Zündwinkel" || m0.Folder != "MDBAS: 8.30" {
		t.Fatalf("mapa 0 WinOLS CSV mal parseado: %+v", m0)
	}
	if m0.Address == nil || *m0.Address != 0x11585 || m0.Format != FormatSByte {
		t.Fatalf("dirección/formato mapa 0 incorrecto: addr=%v fmt=%v", m0.Address, m0.Format)
	}
	if len(m0.Dims) != 2 || m0.Dims[0] != 11 || m0.Dims[1] != 16 {
		t.Fatalf("dims mapa 0 esperadas [11 16], obtenidas %v", m0.Dims)
	}
	if cm, ok := ecu.CompuMethods[m0.Conversion]; !ok || math.Abs(cm.CoeffsLinear[0]-0.75) > 1e-6 {
		t.Fatalf("factor con coma decimal mal parseado: %+v", cm)
	}
	if m0.AxisXAddr == nil || *m0.AxisXAddr != 0x1306E || m0.AxisYAddr == nil || *m0.AxisYAddr != 0x1684E {
		t.Fatalf("ejes CSV mal parseados: X=%v Y=%v", m0.AxisXAddr, m0.AxisYAddr)
	}

	m1 := ecu.Caracteristicas[1]
	if m1.Format != FormatUWord || !strings.EqualFold(m1.ByteOrder, "MSB_FIRST") || len(m1.Dims) != 1 || m1.Dims[0] != 4 {
		t.Fatalf("mapa 1 4x1 eLoHi mal parseado: %+v", m1)
	}
	m2 := ecu.Caracteristicas[2]
	if m2.Address == nil || *m2.Address != 0x1819F || len(m2.Dims) != 0 || m2.Format != FormatUByte {
		t.Fatalf("mapa 2 1x1 8Bit mal parseado: %+v", m2)
	}
}
