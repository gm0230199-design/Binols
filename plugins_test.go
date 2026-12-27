package binols

import (
	"os"
	"path/filepath"
	"sort"
	"testing"
)

// Optional external plugin DLL directory configured via BINOLS_PLUGINS_DIR.
var pluginsDirDefault = os.Getenv("BINOLS_PLUGINS_DIR")

func TestTablasCRCEquivalentesABitABit(t *testing.T) {
	vectores := [][]byte{
		[]byte("123456789"),
		{},
		{0x00, 0xFF, 0x55, 0xAA, 0x12, 0x34, 0x56, 0x78},
		[]byte("OLS223_Bosch_ME7_BMW.dll"),
	}
	for _, v := range vectores {
		if got, want := uint64(CRC16GenibusTabla(v)), AlgoCRC16Genibus.Calcular(v); got != want {
			t.Errorf("CRC16GenibusTabla(%q)=0x%X != bit-a-bit 0x%X", v, got, want)
		}
		if got, want := uint64(CRC16ModbusTabla(v)), AlgoCRC16Modbus.Calcular(v); got != want {
			t.Errorf("CRC16ModbusTabla(%q)=0x%X != bit-a-bit 0x%X", v, got, want)
		}
		if got, want := uint64(CRC16CCITTTabla(v)), AlgoCRC16CCITT.Calcular(v); got != want {
			t.Errorf("CRC16CCITTTabla(%q)=0x%X != bit-a-bit 0x%X", v, got, want)
		}
		if got, want := uint64(CRC32IEEETabla(v)), AlgoCRC32.Calcular(v); got != want {
			t.Errorf("CRC32IEEETabla(%q)=0x%X != bit-a-bit 0x%X", v, got, want)
		}
	}

	// Vectores estandar "123456789"
	v := []byte("123456789")
	if CRC16GenibusTabla(v) != 0x906E {
		t.Fatalf("CRC16GenibusTabla('123456789') esperado 0x906E, got 0x%X", CRC16GenibusTabla(v))
	}
	if CRC16ModbusTabla(v) != 0x4B37 {
		t.Fatalf("CRC16ModbusTabla('123456789') esperado 0x4B37, got 0x%X", CRC16ModbusTabla(v))
	}
	if CRC16CCITTTabla(v) != 0x29B1 {
		t.Fatalf("CRC16CCITTTabla('123456789') esperado 0x29B1, got 0x%X", CRC16CCITTTabla(v))
	}
	if CRC32IEEETabla(v) != 0xCBF43926 {
		t.Fatalf("CRC32IEEETabla('123456789') esperado 0xCBF43926, got 0x%X", CRC32IEEETabla(v))
	}
}

func TestVerificarTablasEn34PluginsDLL(t *testing.T) {
	entries, err := os.ReadDir(pluginsDirDefault)
	if err != nil {
		t.Skipf("directorio de plugins no disponible: %v", err)
	}
	var dlls []string
	for _, e := range entries {
		if !e.IsDir() && filepath.Ext(e.Name()) == ".dll" {
			dlls = append(dlls, filepath.Join(pluginsDirDefault, e.Name()))
		}
	}
	sort.Strings(dlls)
	if len(dlls) != 34 {
		t.Fatalf("se esperaban 34 DLLs en %s, encontradas %d", pluginsDirDefault, len(dlls))
	}

	conCCITT := 0
	for _, ruta := range dlls {
		ins, err := InspeccionarPluginDLL(ruta)
		if err != nil {
			t.Fatalf("InspeccionarPluginDLL(%s): %v", filepath.Base(ruta), err)
		}
		if ins.TextRawSize != 0 {
			t.Errorf("%s: esperado .text RawSize=0, got %d", filepath.Base(ruta), ins.TextRawSize)
		}
		if ins.PdataEntropy < 7.9 {
			t.Errorf("%s: entropia .pdata inesperadamente baja: %.3f", filepath.Base(ruta), ins.PdataEntropy)
		}
		if !ins.TieneGenibus || !ins.TieneModbus || !ins.TieneCRC32 || !ins.TieneDllInitSym {
			t.Errorf("%s: faltan tablas o DllInit: %+v", filepath.Base(ruta), ins)
		}
		if ins.TieneCCITT {
			conCCITT++
		}
	}
	if conCCITT != 24 {
		t.Errorf("esperadas 24 DLLs con tabla CRC16-CCITT en .rdata, encontradas %d", conCCITT)
	}
	t.Logf("34/34 DLLs verificadas: 34/34 Genibus+Modbus+CRC32+DllInit, %d/34 CCITT, 34/34 .text RawSize=0 + .pdata H>=7.95", conCCITT)
}
