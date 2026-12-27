package binols

import (
	"encoding/binary"
	"testing"
)

func TestClasificarVectorEjeHuellas(t *testing.T) {
	// RPM directo (600..7000 RPM, factor 1.0)
	rpmRaw := []float64{600, 1000, 1500, 2000, 3000, 4500, 6000, 7000}
	tipo, unit, esc := ClasificarVectorEje(rpmRaw)
	if tipo != "RPM" || unit != "RPM" || esc[0] != 600 || esc[7] != 7000 {
		t.Fatalf("huella RPM falló: tipo=%q unit=%q esc=%v", tipo, unit, esc)
	}

	// RPM Bosch 16-bit con factor 0.25 (2400..24000 -> 600..6000 RPM)
	rpmQ := []float64{2400, 4000, 8000, 12000, 16000, 20000, 24000}
	tipo, unit, esc = ClasificarVectorEje(rpmQ)
	if tipo != "RPM" || unit != "RPM" || esc[0] != 600 || esc[len(esc)-1] != 6000 {
		t.Fatalf("huella RPM 0.25 falló: tipo=%q unit=%q esc=%v", tipo, unit, esc)
	}

	// MAP (20..250 kPa)
	mapRaw := []float64{20, 45, 70, 100, 140, 190, 250}
	tipo, unit, _ = ClasificarVectorEje(mapRaw)
	if tipo != "MAP (Pressure)" || unit != "kPa" {
		t.Fatalf("huella MAP falló: tipo=%q unit=%q", tipo, unit)
	}

	// TPS/APP 0..100%
	tpsRaw := []float64{0, 10, 25, 50, 75, 100}
	tipo, unit, _ = ClasificarVectorEje(tpsRaw)
	if tipo != "TPS / APP" || unit != "%" {
		t.Fatalf("huella TPS/APP falló: tipo=%q unit=%q", tipo, unit)
	}

	// IQ Diésel 0..80 mg/str
	iqRaw := []float64{0, 10, 20, 35, 50, 65, 80}
	tipo, unit, _ = ClasificarVectorEje(iqRaw)
	if tipo != "IQ (Fuel)" || unit != "mg/str" {
		t.Fatalf("huella IQ falló: tipo=%q unit=%q", tipo, unit)
	}

	// Eje genérico sin huella conocida -> siempre en inglés técnico
	genRaw := []float64{34980, 34981, 34982, 34983, 34984, 34985}
	tipo, unit, _ = ClasificarVectorEje(genRaw)
	if tipo != "Generic Axis" || unit != "raw" {
		t.Fatalf("huella Generic Axis falló: tipo=%q unit=%q", tipo, unit)
	}
}

func TestBuscarEjesCercanosSinSolape(t *testing.T) {
	bin := make([]byte, 512)
	// Eje Y (8x u16 LE) en 0x100: 1000..4500
	for i := 0; i < 8; i++ {
		binary.LittleEndian.PutUint16(bin[0x100+i*2:], uint16(1000+i*500))
	}
	// Eje X (8x u16 LE) en 0x110: 0..70
	for i := 0; i < 8; i++ {
		binary.LittleEndian.PutUint16(bin[0x110+i*2:], uint16(i*10))
	}
	// Mapa 8x8 empieza en 0x120
	ejeY, ejeX := BuscarEjesCercanos(bin, 0x120, 8, 8, true, false)
	if len(ejeX) != 8 || ejeX[0] != 0 || ejeX[7] != 70 {
		t.Fatalf("ejeX inesperado: %v", ejeX)
	}
	if len(ejeY) != 8 || ejeY[0] != 1000 || ejeY[7] != 4500 {
		t.Fatalf("ejeY inesperado (posible solape en mapa cuadrado): %v", ejeY)
	}
}

func TestDebeTransponerOrientacion(t *testing.T) {
	// Matriz con valores constantes por columna pero grandes saltos entre columnas -> debe transponer
	m := [][]float64{
		{10, 100, 200, 300},
		{11, 101, 201, 301},
		{12, 102, 202, 302},
		{13, 103, 203, 303},
	}
	if !DebeTransponer(m) {
		t.Fatalf("esperado DebeTransponer=true para matriz orientada verticalmente")
	}

	// Matriz suave por filas -> NO debe transponer
	mOK := [][]float64{
		{10, 11, 12, 13},
		{100, 101, 102, 103},
		{200, 201, 202, 203},
		{300, 301, 302, 303},
	}
	if DebeTransponer(mOK) {
		t.Fatalf("esperado DebeTransponer=false para matriz suave horizontalmente")
	}
}

func TestClasificarConPerfilECUYMapeoZ(t *testing.T) {
	edc17 := DetectarPerfilECU([]byte("BOSCH EDC17CP14 0281015123"))
	// Eje temperatura en Kelvin*0.1 (2631..3931 -> -10°C..120°C)
	tp, un, esc := ClasificarVectorEjeConPerfil([]float64{2631, 2931, 3331, 3731, 3931}, edc17)
	if tp != "Temp" || un != "°C" || esc[0] > 0 || esc[len(esc)-1] < 100 {
		t.Fatalf("Temp Kelvin mal clasificada: %s (%s) %v", tp, un, esc)
	}
	// Eje Rail Pressure (2500..18000 * 0.1 -> 250..1800 bar)
	tp, un, _ = ClasificarVectorEjeConPerfil([]float64{2500, 6000, 10000, 14000, 18000}, edc17)
	if tp != "Rail Pressure" || un != "bar" {
		t.Fatalf("Rail Pressure mal clasificado: %s (%s)", tp, un)
	}
	// Matriz Z de Boost Target en Diésel (1000..2450 mbar)
	matBoost := [][]float64{{1000, 1400, 1900}, {1100, 1800, 2450}}
	tz, uz, fz, _ := ClasificarMapaZ(matBoost, "RPM", "IQ (Fuel)", edc17)
	if tz != "Boost Target" || uz != "mbar" || fz != 1.0 {
		t.Fatalf("Boost Target Z mal clasificado: %s (%s) f=%v", tz, uz, fz)
	}
	// Matriz Z de Avance en Bosch ME7 Gasolina (6..56 * 0.75°)
	me7 := DetectarPerfilECU([]byte("ME7.5 0261207123"))
	matIgn := [][]float64{{8, 24, 42}, {6, 18, 36}}
	tz, uz, fz, _ = ClasificarMapaZ(matIgn, "RPM", "Engine Load", me7)
	if tz != "Timing" || uz != "°" || fz != 0.75 {
		t.Fatalf("Timing Z mal clasificado: %s (%s) f=%v", tz, uz, fz)
	}
}
