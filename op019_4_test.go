package binols

import (
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

func TestParidadOP019_4_ScriptsPerfilesPropietarios(t *testing.T) {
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

	var scripts, olcs, kps, peps []string
	err := filepath.WalkDir(corpusDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		switch strings.ToLower(filepath.Ext(path)) {
		case ".winolsskript":
			scripts = append(scripts, path)
		case ".olc":
			olcs = append(olcs, path)
		case ".kp":
			kps = append(kps, path)
		case ".pep":
			peps = append(peps, path)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("WalkDir: %v", err)
	}
	sort.Strings(scripts)
	sort.Strings(olcs)
	sort.Strings(kps)
	sort.Strings(peps)

	if len(scripts) != 55 || len(olcs) != 20 || len(kps) != 3 || len(peps) != 2 {
		t.Fatalf("conteos inesperados: scripts=%d olc=%d kp=%d pep=%d",
			len(scripts), len(olcs), len(kps), len(peps))
	}

	diferencias := 0
	comparados := 0

	// 1. 55 .winolsskript
	for _, f := range scripts {
		comparados++
		r := runCLI(winosExe, "script", f)
		g := runCLI(binolsExe, "script", f)
		if r.exitCode != g.exitCode || sha256Hex(r.stdout) != sha256Hex(g.stdout) || sha256Hex(r.stderr) != sha256Hex(g.stderr) {
			diferencias++
			rel, _ := filepath.Rel(corpusDir, f)
			t.Errorf("DIFERENCIA script %s: rc=(%d/%d)\nrefOut=%q\ngoOut =%q\nrefErr=%q\ngoErr =%q",
				rel, r.exitCode, g.exitCode, string(r.stdout), string(g.stdout), string(r.stderr), string(g.stderr))
		}
	}

	// 2. 20 .olc + round-trip
	for _, f := range olcs {
		comparados++
		r := runCLI(winosExe, "formatos", f)
		g := runCLI(binolsExe, "formatos", f)
		if r.exitCode != g.exitCode || sha256Hex(r.stdout) != sha256Hex(g.stdout) || sha256Hex(r.stderr) != sha256Hex(g.stderr) {
			diferencias++
			rel, _ := filepath.Rel(corpusDir, f)
			t.Errorf("DIFERENCIA olc %s: rc=(%d/%d)\nrefOut=%q\ngoOut =%q", rel, r.exitCode, g.exitCode, string(r.stdout), string(g.stdout))
		}
		if r.exitCode == 0 {
			raw, _ := os.ReadFile(f)
			olc, err := LeerOlc(raw)
			if err != nil {
				diferencias++
				t.Errorf("LeerOlc fallo para %s: %v", filepath.Base(f), err)
			} else if olc2, err := LeerOlc(EscribirOlc(olc)); err != nil || olc2.Descripcion != olc.Descripcion || olc2.Familia != olc.Familia || olc2.Flags != olc.Flags || sha256Hex(olc2.Payload) != sha256Hex(olc.Payload) {
				diferencias++
				t.Errorf("round-trip .olc difiere para %s", filepath.Base(f))
			}
		}
	}

	// 3. 3 .kp
	for _, f := range kps {
		comparados++
		r := runCLI(winosExe, "formatos", f)
		g := runCLI(binolsExe, "formatos", f)
		if r.exitCode != g.exitCode || sha256Hex(r.stdout) != sha256Hex(g.stdout) || sha256Hex(r.stderr) != sha256Hex(g.stderr) {
			diferencias++
			rel, _ := filepath.Rel(corpusDir, f)
			t.Errorf("DIFERENCIA kp %s: rc=(%d/%d)\nrefOut=%q\ngoOut =%q", rel, r.exitCode, g.exitCode, string(r.stdout), string(g.stdout))
		}
	}

	// 4. 2 .pep
	for _, f := range peps {
		comparados++
		r := runCLI(winosExe, "formatos", f)
		g := runCLI(binolsExe, "formatos", f)
		if r.exitCode != g.exitCode || sha256Hex(r.stdout) != sha256Hex(g.stdout) || sha256Hex(r.stderr) != sha256Hex(g.stderr) {
			diferencias++
			rel, _ := filepath.Rel(corpusDir, f)
			t.Errorf("DIFERENCIA pep %s: rc=(%d/%d)\nrefOut=%q\ngoOut =%q", rel, r.exitCode, g.exitCode, string(r.stdout), string(g.stdout))
		}
	}

	// 5. perfiles (catalogo completo + --familia Bosch + --familia Siemens)
	for _, args := range [][]string{
		{"perfiles"},
		{"perfiles", "--familia", "Bosch"},
		{"perfiles", "--familia", "Siemens"},
	} {
		comparados++
		r := runCLI(winosExe, args...)
		g := runCLI(binolsExe, args...)
		if r.exitCode != g.exitCode || sha256Hex(r.stdout) != sha256Hex(g.stdout) {
			diferencias++
			t.Errorf("DIFERENCIA %v: rc=(%d/%d)\nref:\n%s\ngo:\n%s", args, r.exitCode, g.exitCode, string(r.stdout), string(g.stdout))
		}
	}

	t.Logf("RESUMEN OP-019.4: scripts=%d olc=%d kp=%d pep=%d perfiles=3 | comparados=%d | diferencias=%d",
		len(scripts), len(olcs), len(kps), len(peps), comparados, diferencias)

	if os.Getenv("BINOLS_WRITE_REPORT") == "1" {
		rep := fmt.Sprintf("# Informe de paridad OP-019.4 (`binols` vs `winos.exe`)\n\n"+
			"- **`.winolsskript` comparados**: %d\n"+
			"- **`.olc` comparados (+ round-trip byte a byte)**: %d\n"+
			"- **`.kp` comparados**: %d\n"+
			"- **`.pep` comparados**: %d\n"+
			"- **`perfiles` comparados** (catalogo + `--familia Bosch` + `--familia Siemens`): 3\n"+
			"- **Total comparaciones**: %d\n"+
			"- **Diferencias SHA-256**: %d\n",
			len(scripts), len(olcs), len(kps), len(peps), comparados, diferencias)
		_ = os.WriteFile("INFORME-OP-019.4.md", []byte(rep), 0644)
	}

	if diferencias != 0 {
		t.Fatalf("se encontraron %d diferencias en OP-019.4", diferencias)
	}
}
