package binols

import (
	"archive/zip"
	"bytes"
	"compress/flate"
	"errors"
	"hash/crc32"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAbrirDesdeZIP(t *testing.T) {
	tmp := t.TempDir()
	zpath := filepath.Join(tmp, "paquete_ecu.zip")

	f, err := os.Create(zpath)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	add := func(name string, body []byte) {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(body); err != nil {
			t.Fatal(err)
		}
	}
	add("__MACOSX/._ignorar.bin", []byte{0xFF})
	add("ECU/mapa_demo.xdf", []byte(`<XDFFORMAT><XDFHEADER><deftitle>DemoZIP</deftitle></XDFHEADER></XDFFORMAT>`))
	add("ECU/dump_orig.bin", []byte{0x01, 0x02, 0x03, 0x04})
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	f.Close()

	cont, err := AbrirDesdeZIP(zpath)
	if err != nil {
		t.Fatalf("AbrirDesdeZIP falló: %v", err)
	}
	if cont.DefNombre != "mapa_demo.xdf" || cont.DefExt != ".xdf" {
		t.Errorf("Def inesperada: %s (%s)", cont.DefNombre, cont.DefExt)
	}
	if cont.BinNombre != "dump_orig.bin" || len(cont.BinBytes) != 4 {
		t.Errorf("Bin inesperado: %s (%d B)", cont.BinNombre, len(cont.BinBytes))
	}

	// Probar Auto-Diff con par mod + ori en orden inverso
	zdiff := filepath.Join(tmp, "par_diff.zip")
	fd, err := os.Create(zdiff)
	if err != nil {
		t.Fatal(err)
	}
	zwd := zip.NewWriter(fd)
	w1, _ := zwd.Create("stage1.mod")
	_, _ = w1.Write([]byte{0x10, 0x20})
	w2, _ := zwd.Create("ecu_orig.ori")
	_, _ = w2.Write([]byte{0x10, 0x11})
	_ = zwd.Close()
	fd.Close()

	cd, err := AbrirDesdeZIP(zdiff)
	if err != nil {
		t.Fatalf("AbrirDesdeZIP Auto-Diff falló: %v", err)
	}
	if cd.OrigNombre != "ecu_orig.ori" || cd.BinNombre != "stage1.mod" {
		t.Errorf("Auto-Diff esperaba Orig=ecu_orig.ori y Bin=stage1.mod, got Orig=%s Bin=%s", cd.OrigNombre, cd.BinNombre)
	}
}

func TestLeerArchivoPropietarioOlcYKp(t *testing.T) {
	// 1. Round-trip .olc
	olcOrig := &Olc{
		Descripcion: "Bosch EDC17CP14 TriCore",
		Flags:       [4]uint16{1, 2, 3, 4},
		Meta:        map[byte]string{'A': "TC1796"},
		Payload:     []byte{0xAA, 0xBB},
	}
	olcBytes := EscribirOlc(olcOrig)
	ecuOlc, resOlc, err := LeerArchivoPropietario("chip_demo.olc", olcBytes)
	if err != nil {
		t.Fatalf("LeerArchivoPropietario(.olc) falló: %v", err)
	}
	if ecuOlc != nil {
		t.Errorf("Esperado ecu=nil para .olc")
	}
	if !strings.Contains(resOlc, "EDC17CP14") {
		t.Errorf("Resumen .olc inesperado: %s", resOlc)
	}

	// 2. Round-trip .kp con formato de cadena WinOLS real (uint32 LE len + ASCII + NUL) y metadatos cercanos
	mkKpStr := func(s string) []byte {
		b := make([]byte, 4+len(s)+1)
		b[0] = byte(len(s))
		b[1] = byte(len(s) >> 8)
		copy(b[4:], s)
		return b
	}
	var cuerpo []byte
	cuerpo = append(cuerpo, mkKpStr("Drivers wish 0x1A200 16x12 mbar")...)
	cuerpo = append(cuerpo, mkKpStr("Torque limiter")...)
	kpOrig := &Kp{
		Flags:   1,
		Nombre:  "DemoMapPack",
		Version: "4.70",
		Cuerpo:  cuerpo,
	}
	kpBytes := EscribirKp(kpOrig)
	ecuKp, resKp, err := LeerArchivoPropietario("demo.kp", kpBytes)
	if err != nil {
		t.Fatalf("LeerArchivoPropietario(.kp) falló: %v", err)
	}
	if ecuKp == nil || !strings.Contains(ecuKp.Nombre, "DemoMapPack") {
		t.Fatalf("EcuDesdeKp inválido: %+v", ecuKp)
	}
	if len(ecuKp.Caracteristicas) == 0 || ecuKp.Caracteristicas[0].Address == nil || *ecuKp.Caracteristicas[0].Address != 0x1A200 {
		t.Fatalf("EcuDesdeKp no extrajo dirección 0x1A200: %+v", ecuKp.Caracteristicas)
	}
	if len(ecuKp.Caracteristicas[0].Dims) != 2 || ecuKp.Caracteristicas[0].Dims[0] != 16 || ecuKp.Caracteristicas[0].Dims[1] != 12 {
		t.Errorf("EcuDesdeKp no extrajo dims 16x12: %+v", ecuKp.Caracteristicas[0].Dims)
	}
	if ecuKp.Caracteristicas[0].Unit != "mbar" {
		t.Errorf("EcuDesdeKp no extrajo unidad mbar: %q", ecuKp.Caracteristicas[0].Unit)
	}
	if !strings.Contains(resKp, "DemoMapPack") {
		t.Errorf("Resumen .kp inesperado: %s", resKp)
	}
}

func TestAbrirDesdeZIPConClave(t *testing.T) {
	tmp := t.TempDir()
	zpath := filepath.Join(tmp, "protegido_ecu.zip")
	password := "Binols#2026"

	addEncrypted := func(zw *zip.Writer, name string, method uint16, plain []byte) {
		t.Helper()
		crc := crc32.ChecksumIEEE(plain)
		var payload []byte
		if method == zip.Store {
			payload = plain
		} else {
			var cb bytes.Buffer
			fw, err := flate.NewWriter(&cb, flate.DefaultCompression)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := fw.Write(plain); err != nil {
				t.Fatal(err)
			}
			if err := fw.Close(); err != nil {
				t.Fatal(err)
			}
			payload = cb.Bytes()
		}

		// Cabecera PKWARE de 12 bytes (último byte = CRC32 >> 24)
		hdrPlain := []byte{0x11, 0x22, 0x33, 0x44, 0x55, 0x66, 0x77, 0x88, 0x99, 0xAA, 0xBB, byte(crc >> 24)}
		zc := nuevoZipCrypto(password)
		enc := make([]byte, 12+len(payload))
		zc.encryptBytes(enc[:12], hdrPlain)
		zc.encryptBytes(enc[12:], payload)

		fh := &zip.FileHeader{
			Name:               name,
			Flags:              0x1, // cifrado tradicional PKWARE
			Method:             method,
			CRC32:              crc,
			CompressedSize64:   uint64(len(enc)),
			UncompressedSize64: uint64(len(plain)),
		}
		w, err := zw.CreateRaw(fh)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(enc); err != nil {
			t.Fatal(err)
		}
	}

	f, err := os.Create(zpath)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	xdfPlain := []byte(`<XDFFORMAT><XDFHEADER><deftitle>ZipCryptoDemo</deftitle></XDFHEADER></XDFFORMAT>`)
	oriPlain := bytes.Repeat([]byte{0x10, 0x20, 0x30, 0x40}, 64)
	modPlain := bytes.Repeat([]byte{0x10, 0x25, 0x30, 0x40}, 64)
	addEncrypted(zw, "mapa.xdf", zip.Deflate, xdfPlain)
	addEncrypted(zw, "ecu_orig.ori", zip.Store, oriPlain)
	addEncrypted(zw, "stage1.mod", zip.Deflate, modPlain)
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	f.Close()

	// 1. Sin contraseña -> ErrZIPProtegido
	if _, err := AbrirDesdeZIP(zpath); !errors.Is(err, ErrZIPProtegido) {
		t.Fatalf("esperado ErrZIPProtegido sin clave, obtenido: %v", err)
	}

	// 2. Contraseña incorrecta -> ErrZIPClaveIncorrecta
	if _, err := AbrirDesdeZIPConClave(zpath, "clave-mala"); !errors.Is(err, ErrZIPClaveIncorrecta) {
		t.Fatalf("esperado ErrZIPClaveIncorrecta con clave errónea, obtenido: %v", err)
	}

	// 3. Contraseña correcta -> recupera XDF + Auto-Diff ORI/MOD exactos
	cont, err := AbrirDesdeZIPConClave(zpath, password)
	if err != nil {
		t.Fatalf("AbrirDesdeZIPConClave falló: %v", err)
	}
	if cont.DefNombre != "mapa.xdf" || !bytes.Equal(cont.DefBytes, xdfPlain) {
		t.Errorf("XDF descifrado no coincide: %s (%d B)", cont.DefNombre, len(cont.DefBytes))
	}
	if cont.OrigNombre != "ecu_orig.ori" || !bytes.Equal(cont.OrigBytes, oriPlain) {
		t.Errorf("ORI descifrado no coincide: %s (%d B)", cont.OrigNombre, len(cont.OrigBytes))
	}
	if cont.BinNombre != "stage1.mod" || !bytes.Equal(cont.BinBytes, modPlain) {
		t.Errorf("MOD descifrado no coincide: %s (%d B)", cont.BinNombre, len(cont.BinBytes))
	}
}
