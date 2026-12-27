package binols

import (
	"encoding/binary"
	"math"
	"math/rand"
	"strings"
	"testing"
)

func TestAnalizarOndaSeleccion_Mapa16x16_16bit(t *testing.T) {
	buf := make([]byte, 16*16*2)
	for r := 0; r < 16; r++ {
		for c := 0; c < 16; c++ {
			v := uint16(1000 + r*120 + c*220 + int(80*math.Sin(float64(c)*0.35)))
			binary.LittleEndian.PutUint16(buf[(r*16+c)*2:], v)
		}
	}
	img := DesdeBin(buf, 0x10000)
	m := AnalizarOndaSeleccion(img, 0x10000, 0x10000+uint64(len(buf)-2), 2, false, false, false, PerfilECU{})
	if !m.Valido || m.Filas != 16 || m.Cols != 16 || m.Confianza < 80 {
		t.Fatalf("esperado 16x16 confianza>=80, obtenido: %+v", m)
	}
	if m.Laplaciano >= 0.15 {
		t.Fatalf("esperado Laplaciano bajo (<0.15) en superficie suave, obtenido %.4f", m.Laplaciano)
	}
}

func TestAnalizarOndaSeleccion_Laplaciano16x15NoCuadrado(t *testing.T) {
	// Mapa real no cuadrado 16x15: el Laplaciano 2D debe distinguir 15 columnas exactas
	buf := make([]byte, 16*15*2)
	for r := 0; r < 16; r++ {
		for c := 0; c < 15; c++ {
			v := uint16(500 + r*90 + c*180 + int(60*math.Cos(float64(c)*0.4)))
			binary.LittleEndian.PutUint16(buf[(r*15+c)*2:], v)
		}
	}
	img := DesdeBin(buf, 0x12000)
	m := AnalizarOndaSeleccion(img, 0x12000, 0x12000+uint64(len(buf)-2), 2, false, false, false, PerfilECU{})
	if !m.Valido || m.Filas != 16 || m.Cols != 15 {
		t.Fatalf("esperado 16x15 exacto, obtenido %dx%d (resumen=%s)", m.Filas, m.Cols, m.Resumen)
	}
}

func TestAnalizarOndaSeleccion_DetectarFormato16BitDesdeVista8Bit(t *testing.T) {
	// Mapa 16-bit LoHi visto erróneamente en 8-bit -> Etapa 2 debe sugerir "16-bit LoHi"
	bufLo := make([]byte, 12*12*2)
	for r := 0; r < 12; r++ {
		for c := 0; c < 12; c++ {
			v := uint16(1000 + r*17 + c*37)
			binary.LittleEndian.PutUint16(bufLo[(r*12+c)*2:], v)
		}
	}
	imgLo := DesdeBin(bufLo, 0x14000)
	mLo := AnalizarOndaSeleccion(imgLo, 0x14000, 0x14000+uint64(len(bufLo)-1), 1, false, false, false, PerfilECU{})
	if mLo.FormatoSugerido != "16-bit LoHi" {
		t.Fatalf("esperado FormatoSugerido='16-bit LoHi', obtenido %q (resumen=%s)", mLo.FormatoSugerido, mLo.Resumen)
	}

	// Mapa 16-bit HiLo visto en 8-bit -> debe sugerir "16-bit HiLo"
	bufHi := make([]byte, 12*12*2)
	for r := 0; r < 12; r++ {
		for c := 0; c < 12; c++ {
			v := uint16(1000 + r*17 + c*37)
			binary.BigEndian.PutUint16(bufHi[(r*12+c)*2:], v)
		}
	}
	imgHi := DesdeBin(bufHi, 0x15000)
	mHi := AnalizarOndaSeleccion(imgHi, 0x15000, 0x15000+uint64(len(bufHi)-1), 1, false, false, false, PerfilECU{})
	if mHi.FormatoSugerido != "16-bit HiLo" {
		t.Fatalf("esperado FormatoSugerido='16-bit HiLo', obtenido %q (resumen=%s)", mHi.FormatoSugerido, mHi.Resumen)
	}
}

func TestAnalizarOndaSeleccion_Mapa12x16_8bit(t *testing.T) {
	buf := make([]byte, 12*16)
	for r := 0; r < 12; r++ {
		for c := 0; c < 16; c++ {
			v := 20 + r*6 + c*9
			if v > 250 {
				v = 250
			}
			buf[r*16+c] = byte(v)
		}
	}
	img := DesdeBin(buf, 0x135E0)
	m := AnalizarOndaSeleccion(img, 0x135E0, 0x135E0+uint64(len(buf)-1), 1, false, false, false, PerfilECU{})
	if !m.Valido || m.Filas != 12 || m.Cols != 16 {
		t.Fatalf("esperado 12x16 válido, obtenido %+v", m)
	}
}

func TestAnalizarOndaSeleccion_EjeRPM1D(t *testing.T) {
	rpms := []uint16{800, 1000, 1250, 1500, 1750, 2000, 2500, 3000, 3500, 4000, 4500, 5000, 5500, 6000, 6500, 7000}
	buf := make([]byte, len(rpms)*2)
	for i, v := range rpms {
		binary.LittleEndian.PutUint16(buf[i*2:], v)
	}
	img := DesdeBin(buf, 0x20000)
	m := AnalizarOndaSeleccion(img, 0x20000, 0x20000+uint64(len(buf)-2), 2, false, false, false, PerfilECU{})
	if !m.Valido || !m.EsEje1D || m.Filas != 1 || m.Cols != 16 {
		t.Fatalf("esperado Eje 1x16, obtenido %+v", m)
	}
}

func TestAnalizarOndaSeleccion_Curva1DLimitador(t *testing.T) {
	curve := []uint16{1500, 1800, 2200, 2700, 3100, 3300, 3400, 3350, 3200, 2950, 2600, 2200}
	buf := make([]byte, len(curve)*2)
	for i, v := range curve {
		binary.LittleEndian.PutUint16(buf[i*2:], v)
	}
	img := DesdeBin(buf, 0x30000)
	m := AnalizarOndaSeleccion(img, 0x30000, 0x30000+uint64(len(buf)-2), 2, false, false, false, PerfilECU{})
	if !m.Valido || !m.EsCurva1D || m.Filas != 1 || m.Cols != 12 {
		t.Fatalf("esperado Curva 1x12, obtenido %+v", m)
	}
}

func TestAnalizarOndaSeleccion_RuidoRechazado(t *testing.T) {
	rng := rand.New(rand.NewSource(42))
	buf := make([]byte, 512)
	for i := range buf {
		buf[i] = byte(rng.Intn(256))
	}
	img := DesdeBin(buf, 0x40000)
	m := AnalizarOndaSeleccion(img, 0x40000, 0x40000+uint64(len(buf)-2), 2, false, false, false, PerfilECU{})
	if m.Valido || !m.EsRuido {
		t.Fatalf("ruido aleatorio no debe marcarse como mapa válido: %+v", m)
	}
	if m.Entropia < 6.5 {
		t.Fatalf("esperada entropía alta en ruido aleatorio, obtenida %.2f", m.Entropia)
	}
}

func TestExpandirOndaAMapa_SnapToMap(t *testing.T) {
	// Binario con 64 bytes de ceros + mapa 8x12 8-bit en 0x10040..0x1009F + 64 bytes de 0xFF
	buf := make([]byte, 64+96+64)
	for i := 64 + 96; i < len(buf); i++ {
		buf[i] = 0xFF
	}
	for r := 0; r < 8; r++ {
		for c := 0; c < 12; c++ {
			buf[64+r*12+c] = byte(30 + r*10 + c*8)
		}
	}
	img := DesdeBin(buf, 0x10000)
	// Semilla en medio del mapa (0x10070)
	sAddr, eAddr, m, ok := ExpandirOndaAMapa(img, 0x10070, 1, false, false, false, PerfilECU{})
	if !ok {
		t.Fatalf("ExpandirOndaAMapa falló")
	}
	if sAddr != 0x10040 || eAddr != 0x1009F {
		t.Fatalf("esperado rango exacto 0x10040..0x1009F, obtenido 0x%06X..0x%06X", sAddr, eAddr)
	}
	if !m.Valido || m.Filas != 8 || m.Cols != 12 || !strings.Contains(m.Resumen, "8x12") {
		t.Fatalf("esperado firma 8x12 tras Snap-to-Map, obtenido: %+v", m)
	}
}
