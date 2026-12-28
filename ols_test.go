package binols

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"errors"
	"math"
	"testing"
)

func construirOLSSintetico(t *testing.T, orig, mod []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	var u32 [4]byte

	// Cabecera WinOLS File (24 bytes: len=11 + "WinOLS File\0" + version=804 + size)
	binary.LittleEndian.PutUint32(u32[:], uint32(len(magicKp)))
	buf.Write(u32[:])
	buf.Write(magicKp)
	buf.WriteByte(0)
	binary.LittleEndian.PutUint32(u32[:], 804)
	buf.Write(u32[:])
	binary.LittleEndian.PutUint32(u32[:], 0)
	buf.Write(u32[:])

	// Metadatos de mapas estilo MFC CArchive (len u32 + ASCII + NUL)
	escribirCadena := func(s string) {
		binary.LittleEndian.PutUint32(u32[:], uint32(len(s)))
		buf.Write(u32[:])
		buf.WriteString(s)
		buf.WriteByte(0)
	}
	escribirCadena("Driver Wish 0x1000 16x16 Nm")
	escribirCadena("Boost Target 0x2000 10x12 mbar")

	// Versión 0 (Original): descriptor con base=0x80000000, end=0x80000000+len + sentinel BE
	escribirSeg := func(base uint32, payload []byte) {
		buf.Write(make([]byte, 24)) // padding previo del descriptor
		binary.LittleEndian.PutUint32(u32[:], 0x80000000|base)
		buf.Write(u32[:])
		binary.LittleEndian.PutUint32(u32[:], 0x80000000|(base+uint32(len(payload))))
		buf.Write(u32[:])
		buf.Write(olsSentinelBE)
		buf.Write(payload)
	}
	escribirSeg(0x0000, orig)
	if len(mod) > 0 {
		escribirSeg(0x0000, mod)
	}
	return buf.Bytes()
}

func TestLeerOLSModernoConSentinelsYMapas(t *testing.T) {
	orig := bytes.Repeat([]byte{0x11, 0x22, 0x33, 0x44}, 1024) // 4 KiB
	mod := append([]byte(nil), orig...)
	mod[0x10] = 0x99
	mod[0x20] = 0xAA

	raw := construirOLSSintetico(t, orig, mod)
	proy, err := LeerProyectoOLS(raw, "bmw_ms43.ols", "")
	if err != nil {
		t.Fatalf("LeerProyectoOLS falló: %v", err)
	}
	if proy.Formato != "OLS" {
		t.Fatalf("formato esperado OLS, obtenido %q", proy.Formato)
	}
	if proy.VersionEsquema != 804 {
		t.Fatalf("versión esquema esperada 804, obtenida %d", proy.VersionEsquema)
	}
	if len(proy.Versiones) != 2 {
		t.Fatalf("se esperaban 2 versiones binarias, obtenidas %d", len(proy.Versiones))
	}
	if !bytes.Equal(proy.Versiones[0].Data, orig) {
		t.Fatalf("binario Original no coincide (len=%d)", len(proy.Versiones[0].Data))
	}
	if !bytes.Equal(proy.Versiones[1].Data, mod) {
		t.Fatalf("binario Modificado no coincide (len=%d)", len(proy.Versiones[1].Data))
	}
	if proy.Ecu == nil || len(proy.Ecu.Caracteristicas) < 2 {
		t.Fatalf("se esperaban al menos 2 mapas en Ecu, obtenidos %v", proy.Ecu)
	}
	c0 := proy.Ecu.Caracteristicas[0]
	if c0.Address == nil || *c0.Address != 0x1000 {
		t.Fatalf("dirección esperada 0x1000 en mapa 0, obtenida %v", c0.Address)
	}
	if len(c0.Dims) != 2 || c0.Dims[0] != 16 || c0.Dims[1] != 16 {
		t.Fatalf("dimensiones esperadas 16x16, obtenidas %v", c0.Dims)
	}
}

func TestLeerOLSXContenedorZIPConXMLYAutoDiff(t *testing.T) {
	var zbuf bytes.Buffer
	zw := zip.NewWriter(&zbuf)

	orig := bytes.Repeat([]byte{0x55, 0x66}, 2048)
	mod := append([]byte(nil), orig...)
	mod[100] = 0xEE

	addEntry := func(name string, data []byte) {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatalf("Create %s: %v", name, err)
		}
		if _, err := w.Write(data); err != nil {
			t.Fatalf("Write %s: %v", name, err)
		}
	}

	addEntry("ECU_original.ori", orig)
	addEntry("ECU_stage1.mod", mod)
	addEntry("maps.xml", []byte(`<?xml version="1.0" encoding="UTF-8"?>
<project name="VW_MED17">
  <map name="KFZW" address="0x1200" rows="12" cols="16" type="s16" unit="deg"/>
  <map name="LDRXN" address="0x1800" cols="16" type="u16" unit="%"/>
</project>`))
	if err := zw.Close(); err != nil {
		t.Fatalf("Close zip: %v", err)
	}

	proy, err := LeerProyectoOLS(zbuf.Bytes(), "med17.olsx", "")
	if err != nil {
		t.Fatalf("LeerProyectoOLS (.olsx) falló: %v", err)
	}
	if proy.Formato != "OLSX" {
		t.Fatalf("formato esperado OLSX, obtenido %q", proy.Formato)
	}
	if proy.Nombre != "VW_MED17" {
		t.Fatalf("nombre esperado VW_MED17, obtenido %q", proy.Nombre)
	}
	if len(proy.Versiones) != 2 {
		t.Fatalf("esperadas 2 versiones (ori+mod), obtenidas %d", len(proy.Versiones))
	}
	if !bytes.Equal(proy.Versiones[0].Data, orig) || !bytes.Equal(proy.Versiones[1].Data, mod) {
		t.Fatalf("orden ori/mod incorrecto en .olsx")
	}
	if proy.Ecu == nil || len(proy.Ecu.Caracteristicas) != 2 {
		t.Fatalf("esperados 2 mapas XML, obtenidos %v", proy.Ecu)
	}
	if proy.Ecu.Caracteristicas[0].Format != FormatSWord {
		t.Fatalf("formato esperado FormatSWord, obtenido %v", proy.Ecu.Caracteristicas[0].Format)
	}
}

func TestLeerOLSXCifradoEVCDevuelveErrOLSEncrypted(t *testing.T) {
	// Cabecera propietaria OLSX no-ZIP (cifrada EVC)
	raw := append([]byte("OLSX\x00\x01\x02\x03"), bytes.Repeat([]byte{0xA5, 0x5A, 0x3C, 0xC3}, 128)...)
	_, err := LeerProyectoOLS(raw, "locked.olsx", "")
	if !errors.Is(err, ErrOLSEncrypted) {
		t.Fatalf("esperado ErrOLSEncrypted, obtenido %v", err)
	}
}

func TestLeerOLSv834WinOLS5KennfeldYEjes(t *testing.T) {
	var buf bytes.Buffer
	var u32 [4]byte
	var u64 [8]byte

	writeU32 := func(v uint32) {
		binary.LittleEndian.PutUint32(u32[:], v)
		buf.Write(u32[:])
	}
	writeF64 := func(v float64) {
		binary.LittleEndian.PutUint64(u64[:], math.Float64bits(v))
		buf.Write(u64[:])
	}
	writeStrV800 := func(s string) {
		writeU32(uint32(len(s)))
		buf.WriteString(s)
	}

	// Cabecera WinOLS 5.87 (esquema v834, tamaño declarado 65536)
	writeU32(uint32(len(magicKp)))
	buf.Write(magicKp)
	buf.WriteByte(0)
	writeU32(834)
	writeU32(65536)

	// Etiquetas UI de carpetas de WinOLS 5 que NO deben convertirse en mapas fantasma 1x1
	writeStrV800("Mis mapas")
	buf.Write(make([]byte, 16))
	writeStrV800("Mapas potenciales")
	buf.Write(make([]byte, 16))

	// Registro Kennfeld real WinOLS 5 v834: Mapa "Bosch IV 16" (12 filas x 16 cols, 16-bit LoHi @ 0x203C..0x21BC)
	writeStrV800(`Mapa "Bosch IV 16"`)
	writeU32(4) // kind
	writeU32(0) // u1
	writeU32(0) // u2
	writeU32(3) // dataOrg = 16-bit LoHi (eLoHi en WinOLS)
	writeU32(2) // bpc = 2 bytes/celda
	writeU32(0)
	writeU32(16) // cols = 16
	writeU32(12) // rows = 12
	writeStrV800("Boost Target")
	writeStrV800("mbar")
	writeF64(1.0)
	writeF64(0.0)
	writeU32(0x203C)
	writeU32(0x21BC) // 0x21BC - 0x203C = 384 = 16*12*2

	// Descriptor Eje X @ 0x2002
	writeStrV800("Engine speed")
	writeStrV800("rpm")
	writeF64(1.0)
	writeF64(0.0)
	writeU32(1)      // source = EPROM
	writeU32(0x2002) // axisXAddr
	writeU32(2)      // org
	writeU32(2)      // axisBpc

	// Descriptor Eje Y @ 0x2024
	writeStrV800("IQ")
	writeStrV800("mg/str")
	writeF64(0.01)
	writeF64(0.0)
	writeU32(1)      // source = EPROM
	writeU32(0x2024) // axisYAddr
	writeU32(2)      // org
	writeU32(2)      // axisBpc

	// Cola ROM cifrada estilo WinOLS 5.87 Demo (marcador 0x33887298 + ruido de alta entropía)
	buf.Write(olsV800EncryptedTailMarker)
	for i := 0; i < 8192; i++ {
		buf.WriteByte(byte((i*73 + i>>3 + 0x5D) & 0xFF))
	}

	proy, err := LeerProyectoOLS(buf.Bytes(), "edc16_winols5.ols", "")
	if err != nil {
		t.Fatalf("LeerProyectoOLS v834 falló: %v", err)
	}
	if proy.VersionEsquema != 834 {
		t.Fatalf("VersionEsquema esperada 834, obtenida %d", proy.VersionEsquema)
	}
	if len(proy.Versiones) != 0 {
		t.Fatalf("no debe extraer cola cifrada ni cabecera como ROM falsa en v834, obtuvo %d versiones", len(proy.Versiones))
	}
	if proy.Ecu == nil || len(proy.Ecu.Caracteristicas) != 1 {
		t.Fatalf("esperado exactamente 1 mapa Kennfeld real (sin carpetas UI), obtenido: %+v", proy.Ecu)
	}
	c := proy.Ecu.Caracteristicas[0]
	if c.Nombre != `Mapa "Bosch IV 16"` || c.Address == nil || *c.Address != 0x203C {
		t.Fatalf("nombre/dirección inesperados: %+v", c)
	}
	if c.Format != FormatUWord || c.ByteOrder != "MSB_FIRST" || c.Unit != "mbar" {
		t.Fatalf("formato/orden/unidad inesperados: %+v", c)
	}
	if len(c.Dims) != 2 || c.Dims[0] != 12 || c.Dims[1] != 16 {
		t.Fatalf("dimensiones esperadas [12 16], obtenidas %v", c.Dims)
	}
	if c.AxisXAddr == nil || *c.AxisXAddr != 0x2002 || c.AxisYAddr == nil || *c.AxisYAddr != 0x2024 {
		t.Fatalf("ejes X/Y esperados 0x2002 y 0x2024, obtenidos X=%v Y=%v", c.AxisXAddr, c.AxisYAddr)
	}
}
