package binols

import (
	"bytes"
	"path/filepath"
	"testing"
)

func TestPermutarLineasEPROMRoundTrip(t *testing.T) {
	orig := make([]byte, 256)
	for i := range orig {
		orig[i] = byte((i*37 + 11) & 0xFF)
	}
	addrMap, err := ParseMapaPermutacion("1,0,3,2,4,5,6,7", 8)
	if err != nil {
		t.Fatalf("ParseMapaPermutacion addr: %v", err)
	}
	dataMap, err := ParseMapaPermutacion("7,6,5,4,3,2,1,0", 8)
	if err != nil {
		t.Fatalf("ParseMapaPermutacion data: %v", err)
	}
	enc, err := PermutarLineasEPROM(orig, addrMap, dataMap, false)
	if err != nil {
		t.Fatalf("PermutarLineasEPROM encode: %v", err)
	}
	if bytes.Equal(orig, enc) {
		t.Fatalf("se esperaba transformacion no trivial")
	}
	dec, err := PermutarLineasEPROM(enc, addrMap, dataMap, true)
	if err != nil {
		t.Fatalf("PermutarLineasEPROM decode: %v", err)
	}
	if !bytes.Equal(orig, dec) {
		t.Fatalf("round-trip de permutacion de lineas fallo")
	}
}

func TestBlankEraseCompareYSesionHardware(t *testing.T) {
	img := make([]byte, 128)
	for i := range img {
		img[i] = 0xFF
	}
	res := TestBlancoImagen(img, 0xFF)
	if !res.EsBlanco || res.BytesNoBlancos != 0 {
		t.Fatalf("imagen 0xFF debe ser blanca: %+v", res)
	}
	img[42] = 0x12
	res2 := TestBlancoImagen(img, 0xFF)
	if res2.EsBlanco || res2.PrimerNoBlanco != 42 {
		t.Fatalf("esperaba primer no blanco en 42: %+v", res2)
	}
	erased, cnt := BorrarRangoImagen(img, 40, 8, 0xFF)
	if cnt != 8 || !TestBlancoImagen(erased, 0xFF).EsBlanco {
		t.Fatalf("borrado de rango fallo: cnt=%d", cnt)
	}
	cmp := CompararImagenesHW(img, erased, 16)
	if cmp.Iguales || cmp.BytesDistintos != 1 || len(cmp.Rangos) != 1 || cmp.Rangos[0].Inicio != 42 {
		t.Fatalf("comparacion HW inesperada: %+v", cmp)
	}

	dir := t.TempDir()
	sesPath := filepath.Join(dir, "hw.json")
	s := NuevaSesionHardwarePorDefecto()
	s.Fabricante = "EVC-Test"
	s.SimAccesos = []AccesoSimulador{{Direccion: 0x104, Longitud: 4, Conteo: 3}}
	if err := GuardarSesionHardware(sesPath, s); err != nil {
		t.Fatalf("GuardarSesionHardware: %v", err)
	}
	s2, err := CargarSesionHardware(sesPath)
	if err != nil || s2.Fabricante != "EVC-Test" || len(s2.SimAccesos) != 1 {
		t.Fatalf("CargarSesionHardware: %v %+v", err, s2)
	}

	a1 := uint64(0x100)
	a2 := uint64(0x500)
	ecu := &Ecu{
		Caracteristicas: []Characteristic{
			{Nombre: "KFMIRL", Address: &a1, Dims: []int{4, 4}, Format: FormatUWord},
			{Nombre: "OTRO", Address: &a2, Dims: []int{2, 2}, Format: FormatUByte},
		},
	}
	hits := CruzarAccesosConA2L(ecu, s2.SimAccesos)
	if len(hits) != 1 || hits[0].Nombre != "KFMIRL" || hits[0].Conteo != 3 {
		t.Fatalf("CruzarAccesosConA2L inesperado: %+v", hits)
	}
}
