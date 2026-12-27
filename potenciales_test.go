package binols

import (
	"encoding/binary"
	"testing"
)

func TestDetectarMapasPotencialesYBuscarHex(t *testing.T) {
	buf := make([]byte, 2048)
	// Llenar ruido pseudo-aleatorio de código máquina en la primera parte
	for i := 0; i < 512; i++ {
		buf[i] = byte((i*137 + 43) & 0xFF)
	}
	// Insertar mapa suave 8x8 u16 LE realista en offset 512 (0x200)
	off := 512
	for r := 0; r < 8; r++ {
		for c := 0; c < 8; c++ {
			val := uint16(800 + r*180 + c*120)
			binary.LittleEndian.PutUint16(buf[off+(r*8+c)*2:], val)
		}
	}
	// Insertar secuencia firma en offset 1500
	copy(buf[1500:], []byte{0xDE, 0xAD, 0xBE, 0xEF})

	img := &MemoryImage{Segmentos: []Segmento{{Inicio: 0, Bytes: buf}}}
	ecu := DetectarMapasPotenciales(img, "dump_test.bin", 16)
	if len(ecu.Caracteristicas) == 0 {
		t.Fatalf("No se detectó ningún mapa potencial en el dump de prueba")
	}
	encontrado := false
	for _, c := range ecu.Caracteristicas {
		if c.Address != nil && *c.Address == 0x200 {
			encontrado = true
			break
		}
	}
	if !encontrado {
		t.Errorf("No se detectó el mapa en 0x200; detectados: %+v", ecu.Caracteristicas)
	}

	pos, ok := BuscarSecuenciaHex(img, []byte{0xDE, 0xAD, 0xBE, 0xEF})
	if !ok || pos != 1500 {
		t.Fatalf("BuscarSecuenciaHex esperaba 1500, got %d (ok=%v)", pos, ok)
	}
}

func TestDetectarBoschIntercalado16YCurva1D(t *testing.T) {
	raw := make([]byte, 16384)
	for i := range raw {
		raw[i] = 0xFF
	}

	// 1. Mapa Bosch EDC16 intercalado [dimX=16][axisX...][dimY=12][axisY...][data...] en 0x2000
	p := 0x2000
	dimX, dimY := 16, 12
	binary.LittleEndian.PutUint16(raw[p:], uint16(dimX))
	p += 2
	for i := 0; i < dimX; i++ {
		binary.LittleEndian.PutUint16(raw[p:], uint16(800+i*250))
		p += 2
	}
	binary.LittleEndian.PutUint16(raw[p:], uint16(dimY))
	p += 2
	for j := 0; j < dimY; j++ {
		binary.LittleEndian.PutUint16(raw[p:], uint16(500+j*400))
		p += 2
	}
	expectedDataAddr := uint64(p) // 0x2000 + 2 + 32 + 2 + 24 = 0x203C
	for r := 0; r < dimY; r++ {
		for c := 0; c < dimX; c++ {
			binary.LittleEndian.PutUint16(raw[p:], uint16(1000+r*85+c*60))
			p += 2
		}
	}

	// 2. Limitador asimétrico Bosch intercalado 3x16 (dimX=16, dimY=3) en 0x2600
	q := 0x2600
	binary.LittleEndian.PutUint16(raw[q:], 16)
	q += 2
	for i := 0; i < 16; i++ {
		binary.LittleEndian.PutUint16(raw[q:], uint16(750+i*250))
		q += 2
	}
	binary.LittleEndian.PutUint16(raw[q:], 3)
	q += 2
	for j := 0; j < 3; j++ {
		binary.LittleEndian.PutUint16(raw[q:], uint16(800+j*100))
		q += 2
	}
	expectedLimAddr := uint64(q)
	for r := 0; r < 3; r++ {
		for c := 0; c < 16; c++ {
			binary.LittleEndian.PutUint16(raw[q:], uint16(3200+r*150+c*40))
			q += 2
		}
	}

	// 3. Curva Bosch 1D [dimX=12][axisX...][data...] en 0x2A00
	k := 0x2A00
	binary.LittleEndian.PutUint16(raw[k:], 12)
	k += 2
	for i := 0; i < 12; i++ {
		binary.LittleEndian.PutUint16(raw[k:], uint16(1000+i*300))
		k += 2
	}
	expectedCurveAddr := uint64(k)
	for i := 0; i < 12; i++ {
		binary.LittleEndian.PutUint16(raw[k:], uint16(2000+i*120))
		k += 2
	}

	img := DesdeBin(raw, 0)
	ecu := DetectarMapasPotenciales(img, "bosch_edc16_interleaved.bin", 64)

	var found12x16, found3x16, found1x12 bool
	for _, c := range ecu.Caracteristicas {
		if c.Address == nil {
			continue
		}
		switch *c.Address {
		case expectedDataAddr:
			if len(c.Dims) == 2 && c.Dims[0] == 12 && c.Dims[1] == 16 && len(c.AxisX) == 16 && len(c.AxisY) == 12 {
				found12x16 = true
			}
		case expectedLimAddr:
			if len(c.Dims) == 2 && c.Dims[0] == 3 && c.Dims[1] == 16 {
				found3x16 = true
			}
		case expectedCurveAddr:
			if len(c.Dims) == 2 && c.Dims[0] == 1 && c.Dims[1] == 12 {
				found1x12 = true
			}
		}
	}
	if !found12x16 || !found3x16 || !found1x12 {
		t.Fatalf("detección Bosch intercalada incompleta: 12x16=%v (0x%X), 3x16=%v (0x%X), 1x12=%v (0x%X); total=%d",
			found12x16, expectedDataAddr, found3x16, expectedLimAddr, found1x12, expectedCurveAddr, len(ecu.Caracteristicas))
	}
}
