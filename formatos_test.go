package binols

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"
)

const ejemploA2L = "ASAP2_VERSION 1 61\n" +
	"A2ML_VERSION 1 32\n" +
	"PROJECT_NO ProjectoPrueba\n" +
	"HEADER \"comentario\"\n" +
	"ECU_ADDRESS 0x1234\n" +
	"MEMORY_SEGMENT \"Flash\"\n" +
	"begin_block\n" +
	" PRG_TYPE CALIB\n" +
	" MEMORY_TYPE FLASH\n" +
	" ADDRESS 0x8000\n" +
	" SIZE 0x100\n" +
	"end_block\n" +
	"CHARACTERISTIC \"RPM\"\n" +
	"begin_block\n" +
	" ADDRESS 0x8000\n" +
	" TYPE UWORD\n" +
	" FORMAT 0 0 65535 0 \"rpm\"\n" +
	"end_block\n"

func TestA2lRoundTripYEdicion(t *testing.T) {
	a, err := ParseA2l(ejemploA2L)
	if err != nil {
		t.Fatalf("ParseA2l fallo: %v", err)
	}
	if a.ToText() != ejemploA2L {
		t.Fatalf("round-trip no identico byte a byte")
	}
	if len(a.BlocksKeyword("MEMORY_SEGMENT")) != 1 {
		t.Fatalf("esperado 1 MEMORY_SEGMENT")
	}
	chs := a.BlocksKeyword("CHARACTERISTIC")
	if len(chs) != 1 {
		t.Fatalf("esperado 1 CHARACTERISTIC")
	}
	if !a.SetValorEnBloque(&chs[0], "ADDRESS", "0x9000") {
		t.Fatalf("SetValorEnBloque fallo")
	}
	chs2 := a.BlocksKeyword("CHARACTERISTIC")
	if v, ok := a.ValorEnBloque(&chs2[0], "ADDRESS"); !ok || v != "0x9000" {
		t.Fatalf("esperado 0x9000, obtenido %q (%v)", v, ok)
	}
	if !strings.Contains(a.ToText(), "FORMAT 0 0 65535 0 \"rpm\"") {
		t.Fatalf("se altero FORMAT")
	}
	if _, err := ParseA2l("HEADER \"x\"\nbegin_block\nADDRESS 0x1\n"); err == nil {
		t.Fatalf("esperado error por bloque sin cerrar")
	}
}

func TestHexYSRecordYNoAmpliar(t *testing.T) {
	const hexSample = ":020000020800F4\n" +
		":10000000000102030405060708090A0B0C0D0E0F78\n" +
		":00000001FF\n"

	img, err := DesdeIntelHex(hexSample)
	if err != nil {
		t.Fatalf("DesdeIntelHex: %v", err)
	}
	if img.TotalBytes() != 16 {
		t.Fatalf("esperados 16 bytes, got %d", img.TotalBytes())
	}
	if b, ok := img.Byte(0x800F); !ok || b != 0x0F {
		t.Fatalf("esperado 0x0F en 0x800F")
	}
	if _, ok := img.Byte(0x8010); ok {
		t.Fatalf("0x8010 no deberia existir")
	}
	// No ampliar nunca la imagen
	if err := img.SetByte(0x9000, 0xAA); err == nil {
		t.Fatalf("SetByte fuera de imagen debio fallar")
	}
	if err := img.SetByte(0x8000, 0xAA); err != nil {
		t.Fatalf("SetByte dentro de imagen fallo: %v", err)
	}

	// Round-trip Intel HEX
	hexOut := img.AIntelHex()
	img2, err := DesdeIntelHex(hexOut)
	if err != nil {
		t.Fatalf("reparse Intel HEX: %v", err)
	}
	if !bytes.Equal(img.ABin(), img2.ABin()) {
		t.Fatalf("round-trip Intel HEX difiere")
	}

	// Round-trip S-record y formato de especificacion
	srecOut := img.ASRecord()
	img3, err := DesdeSRecord(srecOut)
	if err != nil {
		t.Fatalf("DesdeSRecord: %v", err)
	}
	if img3.TotalBytes() != img.TotalBytes() {
		t.Fatalf("round-trip S-record tamanio distinto")
	}
	// S0 + S1 + S5 exacto
	imgSmall := NuevaMemoryImage()
	imgSmall.Segmentos = append(imgSmall.Segmentos, Segmento{Inicio: 0x8000, Bytes: []byte{0x11, 0x11, 0x11, 0x11}})
	lineas := strings.Split(strings.TrimSuffix(imgSmall.ASRecord(), "\n"), "\n")
	if len(lineas) != 3 || lineas[0] != "S0030000FC" || lineas[1] != "S10780001111111134" || lineas[2] != "S5030001FB" {
		t.Fatalf("S-record no coincide con especificacion: %v", lineas)
	}

	// Checksum malo
	if _, err := DesdeIntelHex(":10000000000102030405060708090A0B0C0D0E0F79\n"); err == nil {
		t.Fatalf("esperado error de checksum")
	}
}

func TestCargaRespetaFormato(t *testing.T) {
	dir := t.TempDir()

	// .bin nunca se convierte a HEX
	binPath := filepath.Join(dir, "volcado.bin")
	origBin := make([]byte, 64)
	origBin[3] = 0x5A
	if err := os.WriteFile(binPath, origBin, 0644); err != nil {
		t.Fatal(err)
	}
	img, f, err := LeerImagenConFormato(binPath)
	if err != nil || f != FormatoPlano {
		t.Fatalf("esperado FormatoPlano, got %v err=%v", f, err)
	}
	if err := EscribirImagen(binPath, img, f); err != nil {
		t.Fatal(err)
	}
	gotBin, _ := os.ReadFile(binPath)
	if !bytes.Equal(origBin, gotBin) {
		t.Fatalf("binario plano alterado al guardar")
	}

	// .hex nunca se convierte a .bin
	hexPath := filepath.Join(dir, "demo.hex")
	if err := os.WriteFile(hexPath, []byte(":108000000D141B222930373E454C535A61686F7658\n:00000001FF\n"), 0644); err != nil {
		t.Fatal(err)
	}
	imgH, fH, err := LeerImagenConFormato(hexPath)
	if err != nil || fH != FormatoIntelHex {
		t.Fatalf("esperado FormatoIntelHex, got %v err=%v", fH, err)
	}
	if err := EscribirImagen(hexPath, imgH, fH); err != nil {
		t.Fatal(err)
	}
	gotHex, _ := os.ReadFile(hexPath)
	if !strings.HasPrefix(string(gotHex), ":") {
		t.Fatalf("Intel HEX no se guardo como Intel HEX")
	}

	// Binario UTF-8 valido con extension desconocida sigue siendo plano
	datPath := filepath.Join(dir, "raro.dat")
	utf8Bin := make([]byte, 64)
	for i := range utf8Bin {
		if i%2 == 0 {
			utf8Bin[i] = 0x11
		} else {
			utf8Bin[i] = 0x22
		}
	}
	if !utf8.Valid(utf8Bin) {
		t.Fatal("fixture debe ser UTF-8 valido")
	}
	if err := os.WriteFile(datPath, utf8Bin, 0644); err != nil {
		t.Fatal(err)
	}
	_, fD, err := LeerImagenConFormato(datPath)
	if err != nil || fD != FormatoPlano {
		t.Fatalf("binario UTF-8 valido mal clasificado: %v %v", fD, err)
	}
}

func TestDamosYJson(t *testing.T) {
	// CSV con BOM y comillas
	csv := "\uFEFFaddress,id,value\n0x100,\"Nombre, con coma\",4660\n0x9000,Fuera,1\n"
	entradas, err := ParsearDamos(csv)
	if err != nil || len(entradas) != 2 || entradas[0].Identificador != "Nombre, con coma" {
		t.Fatalf("ParsearDamos CSV fallo: %v %+v", err, entradas)
	}
	img := NuevaMemoryImage()
	img.Segmentos = append(img.Segmentos, Segmento{Inicio: 0x100, Bytes: []byte{0, 0, 0, 0}})
	res, err := AplicarDamos(img, entradas)
	if err != nil || res.Escritas != 1 || res.Omitidas != 1 || img.TotalBytes() != 4 {
		t.Fatalf("AplicarDamos fallo: %+v err=%v", res, err)
	}
	raw, _ := img.Read(0x100, 2)
	if binary.BigEndian.Uint16(raw) != 0x1234 {
		t.Fatalf("esperado 0x1234, got 0x%X", binary.BigEndian.Uint16(raw))
	}

	// JSON orden de claves + round-trip
	j, err := ParseJson(`{"z":1,"a":[true,null,"x\ny"]}`)
	if err != nil {
		t.Fatalf("ParseJson: %v", err)
	}
	obj, ok := j.AsObject()
	if !ok || len(obj) != 2 || obj[0].Key != "z" || obj[1].Key != "a" {
		t.Fatalf("no conservo orden de claves: %+v", obj)
	}
	pretty := j.ToPretty()
	j2, err := ParseJson(pretty)
	if err != nil || j2.ToCompact() != j.ToCompact() {
		t.Fatalf("round-trip JSON fallo")
	}
}
