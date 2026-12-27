package binols

import (
	"encoding/binary"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestChecksumVectoresConocidos(t *testing.T) {
	v := []byte("123456789")
	casos := []struct {
		alg  Algoritmo
		want uint64
	}{
		{AlgoCRC8, 0xF4},
		{AlgoCRC16CCITT, 0x29B1},
		{AlgoCRC16Modbus, 0x4B37},
		{AlgoCRC16Genibus, 0x906E}, // X-25 / reflected 0x8408, init 0xFFFF, xorout 0xFFFF
		{AlgoCRC32, 0xCBF43926},
		{AlgoAdler32, 0x091E01DE},
	}
	for _, c := range casos {
		got := c.alg.Calcular(v)
		if got != c.want {
			t.Errorf("%s('123456789') = 0x%X, esperado 0x%X", c.alg.Nombre(), got, c.want)
		}
	}

	if got := AlgoSum8.Calcular([]byte{1, 2, 3, 250}); got != 0 {
		t.Errorf("sum8 = %d, esperado 0", got)
	}
	if got := AlgoSum16.Calcular([]byte{0xFF, 0xFF}); got != 0x1FE {
		t.Errorf("sum16 = 0x%X, esperado 0x1FE", got)
	}
	if got := AlgoSum32.Calcular([]byte{0xFF, 0xFF}); got != 0x1FE {
		t.Errorf("sum32 = 0x%X, esperado 0x1FE", got)
	}
	if got := AlgoComplemento.Calcular([]byte{0x01}); got != 0xFE {
		t.Errorf("complemento = 0x%X, esperado 0xFE", got)
	}

	// Parse ida y vuelta
	todos := []Algoritmo{
		AlgoCRC8, AlgoCRC16CCITT, AlgoCRC16Modbus, AlgoCRC16Genibus,
		AlgoAdler32, AlgoCRC32, AlgoSum8, AlgoSum16, AlgoSum32, AlgoComplemento,
	}
	for _, a := range todos {
		p, ok := ParseAlgoritmo(a.Nombre())
		if !ok || p != a {
			t.Errorf("ParseAlgoritmo(%q) = (%v, %v)", a.Nombre(), p, ok)
		}
	}
	if _, ok := ParseAlgoritmo("desconocido"); ok {
		t.Errorf("ParseAlgoritmo('desconocido') debio fallar")
	}
}

func TestPerfilYReconocimiento(t *testing.T) {
	// Perfil verifica y corrige
	img := DesdeBin([]byte{1, 2, 3, 4, 5, 6, 7, 8, 0xAA, 0xBB}, 0)
	p := NuevoPerfil("prueba", AlgoCRC16CCITT, 0, 8, 8)
	est, ok := p.Verificar(img)
	if !ok || est.EsCorrecto() || est.Actual != 0xAABB {
		t.Fatalf("esperado incorrecto con actual 0xAABB, got %+v (%v)", est, ok)
	}
	if _, ok := p.Corregir(img); !ok {
		t.Fatalf("Corregir fallo")
	}
	est2, ok := p.Verificar(img)
	if !ok || !est2.EsCorrecto() {
		t.Fatalf("esperado correcto tras corregir, got %+v (%v)", est2, ok)
	}

	// Reconocimiento encuentra CRC32 conocido
	datos := make([]byte, 64)
	for i := range datos {
		datos[i] = byte(i)
	}
	img2 := DesdeBin(datos, 0)
	p32 := NuevoPerfil("x", AlgoCRC32, 0, 64, 64)
	val, _ := p32.Calcular(img2)
	ck := make([]byte, 4)
	binary.BigEndian.PutUint32(ck, uint32(val))
	img2.Segmentos[0].Bytes = append(img2.Segmentos[0].Bytes, ck...)

	lim := Limites{
		Inicio:        0,
		Fin:           80,
		RangoMax:      128,
		RangoMin:      16,
		Algoritmos:    []Algoritmo{AlgoCRC32},
		MaxPosiciones: 20000,
	}
	hs := Reconocer(img2, lim)
	encontrado := false
	for _, h := range hs {
		if h.DireccionChecksum == 64 && h.Algoritmo == AlgoCRC32 {
			encontrado = true
			break
		}
	}
	if !encontrado {
		t.Fatalf("no se encontro el CRC32 en 0x40; hallazgos=%+v", hs)
	}
}

func TestParidadChecksumsCorpus(t *testing.T) {
	corpusDir := corpusDirDefault
	winosExe := winosExeDefault

	if _, err := os.Stat(corpusDir); err != nil {
		t.Skipf("corpus no encontrado: %v", err)
	}
	if _, err := os.Stat(winosExe); err != nil {
		t.Skipf("winos.exe no encontrado: %v", err)
	}

	tmpDir := t.TempDir()
	binolsExe := filepath.Join(tmpDir, "binols.exe")
	if out, err := exec.Command("go", "build", "-o", binolsExe, "./cmd/binols").CombinedOutput(); err != nil {
		t.Fatalf("go build fallo: %v\n%s", err, string(out))
	}

	imagenes := []struct {
		rel string
	}{
		{"demo_dpf.bin"},
		{"demo_emisiones.bin"},
		{"demo_ecu.hex"},
		{"demo_punteros.hex"},
	}

	algoritmos := []string{
		"crc8", "crc16-ccitt", "crc16-modbus", "crc16-genibus",
		"adler32", "crc32", "sum8", "sum16", "sum32", "complemento",
	}

	var informe strings.Builder
	informe.WriteString("# Informe de paridad OP-019.2 (`binols` vs `winos.exe` — motor de checksums)\n\n")

	totalChecks := 0
	diferencias := 0

	informe.WriteString("## 1. Subcomando `checksum` (10 algoritmos x 4 imagenes del corpus = 40 comparaciones)\n\n")
	informe.WriteString("| Imagen | Algoritmo | Rango | Exit (ref/go) | SHA-256 (ref == go) |\n")
	informe.WriteString("|---|---|---|---|---|\n")

	for _, im := range imagenes {
		full := filepath.Join(corpusDir, im.rel)
		img, err := LeerImagen(full)
		if err != nil {
			t.Fatalf("LeerImagen(%s): %v", im.rel, err)
		}
		ini := img.Segmentos[0].Inicio
		fin := img.Segmentos[0].Fin()
		if fin-ini > 64 {
			fin = ini + 64
		}
		iniHex := fmt.Sprintf("0x%X", ini)
		finHex := fmt.Sprintf("0x%X", fin)

		for _, alg := range algoritmos {
			totalChecks++
			r := runCLI(winosExe, "checksum", full, alg, iniHex, finHex)
			g := runCLI(binolsExe, "checksum", full, alg, iniHex, finHex)
			shaR := sha256Hex(r.stdout)
			shaG := sha256Hex(g.stdout)
			if r.exitCode != g.exitCode || shaR != shaG {
				diferencias++
				t.Errorf("DIFERENCIA checksum %s %s: rc=(%d/%d)\nref: %s\ngo:  %s",
					im.rel, alg, r.exitCode, g.exitCode, string(r.stdout), string(g.stdout))
			}
			fmt.Fprintf(&informe, "| `%s` | `%s` | `%s..%s` | %d/%d | `%s` |\n",
				im.rel, alg, iniHex, finHex, r.exitCode, g.exitCode, shaG[:16])
		}
	}

	informe.WriteString("\n## 2. Subcomando `checksum-scan` sobre las 4 imagenes del corpus\n\n")
	informe.WriteString("| Imagen | Exit (ref/go) | SHA-256 (ref == go) |\n")
	informe.WriteString("|---|---|---|\n")

	for _, im := range imagenes {
		totalChecks++
		full := filepath.Join(corpusDir, im.rel)
		r := runCLI(winosExe, "checksum-scan", full)
		g := runCLI(binolsExe, "checksum-scan", full)
		shaR := sha256Hex(r.stdout)
		shaG := sha256Hex(g.stdout)
		if r.exitCode != g.exitCode || shaR != shaG {
			diferencias++
			t.Errorf("DIFERENCIA checksum-scan %s: rc=(%d/%d)\nref:\n%s\ngo:\n%s",
				im.rel, r.exitCode, g.exitCode, string(r.stdout), string(g.stdout))
		}
		fmt.Fprintf(&informe, "| `%s` | %d/%d | `%s` |\n", im.rel, r.exitCode, g.exitCode, shaG[:16])
	}

	informe.WriteString("\n## 3. Subcomando `checksum-fix` (binario plano `.bin` e Intel HEX `.hex`)\n\n")
	informe.WriteString("| Imagen | Algoritmo | Exit (ref/go) | SHA-256 stdout | SHA-256 fichero salida |\n")
	informe.WriteString("|---|---|---|---|---|\n")

	fixCasos := []struct {
		rel   string
		alg   string
		ini   string
		fin   string
		dirCk string
	}{
		{"demo_dpf.bin", "crc32", "0x0", "0x40", "0x40"},
		{"demo_ecu.hex", "crc16-ccitt", "0x8000", "0x8020", "0x8020"},
	}
	for _, fc := range fixCasos {
		totalChecks++
		src := filepath.Join(corpusDir, fc.rel)
		raw, err := os.ReadFile(src)
		if err != nil {
			t.Fatal(err)
		}
		refFile := filepath.Join(tmpDir, "ref_"+fc.rel)
		goFile := filepath.Join(tmpDir, "go_"+fc.rel)
		if err := os.WriteFile(refFile, raw, 0644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(goFile, raw, 0644); err != nil {
			t.Fatal(err)
		}

		r := runCLI(winosExe, "checksum-fix", refFile, fc.alg, fc.ini, fc.fin, fc.dirCk)
		g := runCLI(binolsExe, "checksum-fix", goFile, fc.alg, fc.ini, fc.fin, fc.dirCk)

		rOut := strings.ReplaceAll(string(r.stdout), refFile, "<FILE>")
		rOut = strings.ReplaceAll(rOut, strings.TrimSuffix(refFile, filepath.Ext(refFile))+".bak", "<BAK>")
		gOut := strings.ReplaceAll(string(g.stdout), goFile, "<FILE>")
		gOut = strings.ReplaceAll(gOut, strings.TrimSuffix(goFile, filepath.Ext(goFile))+".bak", "<BAK>")

		refBytes, _ := os.ReadFile(refFile)
		goBytes, _ := os.ReadFile(goFile)
		shaOutR, shaOutG := sha256Hex([]byte(rOut)), sha256Hex([]byte(gOut))
		shaFileR, shaFileG := sha256Hex(refBytes), sha256Hex(goBytes)

		if r.exitCode != g.exitCode || shaOutR != shaOutG || shaFileR != shaFileG {
			diferencias++
			t.Errorf("DIFERENCIA checksum-fix %s: rc=(%d/%d)\nrefOut=%q\ngoOut =%q\nfileSHA=(%s/%s)",
				fc.rel, r.exitCode, g.exitCode, rOut, gOut, shaFileR, shaFileG)
		}
		fmt.Fprintf(&informe, "| `%s` | `%s` | %d/%d | `%s` | `%s` |\n",
			fc.rel, fc.alg, r.exitCode, g.exitCode, shaOutG[:16], shaFileG[:16])
	}

	fmt.Fprintf(&informe, "\n**Resumen**: %d comparaciones automaticas contra `winos.exe`, **%d diferencias SHA-256**.\n",
		totalChecks, diferencias)

	if os.Getenv("BINOLS_WRITE_REPORT") == "1" {
		if err := os.WriteFile("INFORME-OP-019.2.md", []byte(informe.String()), 0644); err != nil {
			t.Errorf("error escribiendo INFORME-OP-019.2.md: %v", err)
		}
	}

	t.Logf("RESUMEN CHECKSUMS: comparaciones=%d | diferencias=%d", totalChecks, diferencias)
	if diferencias != 0 {
		t.Fatalf("se encontraron %d diferencias en checksums", diferencias)
	}
}
