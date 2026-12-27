package binols

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// Optional external parity test paths configured via environment variables.
// When unset, corpus parity tests skip cleanly so `go test ./...` runs offline.
var (
	corpusDirDefault = os.Getenv("BINOLS_CORPUS_DIR")
	winosExeDefault  = os.Getenv("BINOLS_WINOS_EXE")
)

type cmdRes struct {
	exitCode int
	stdout   []byte
	stderr   []byte
}

func runCLI(bin string, args ...string) cmdRes {
	c := exec.Command(bin, args...)
	var outBuf, errBuf strings.Builder
	c.Stdout = &outBuf
	c.Stderr = &errBuf
	err := c.Run()
	code := 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else {
			code = -1
		}
	}
	return cmdRes{
		exitCode: code,
		stdout:   []byte(outBuf.String()),
		stderr:   []byte(errBuf.String()),
	}
}

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

type entradaInforme struct {
	relPath    string
	ext        string
	estado     string // "COMPARADO_OK", "DIFERENCIA", "NO_APLICA"
	comandos   string
	shaRef     string
	shaGo      string
	motivo     string
}

func TestParidadCorpus122(t *testing.T) {
	corpusDir := corpusDirDefault
	winosExe := winosExeDefault

	if _, err := os.Stat(corpusDir); err != nil {
		t.Skipf("corpus no encontrado en %s: %v", corpusDir, err)
	}
	if _, err := os.Stat(winosExe); err != nil {
		t.Skipf("referencia winos.exe no encontrada en %s: %v", winosExe, err)
	}

	// Compilar binols.exe temporal para pruebas limpias
	tmpDir := t.TempDir()
	binolsExe := filepath.Join(tmpDir, "binols.exe")
	build := exec.Command("go", "build", "-o", binolsExe, "./cmd/binols")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build ./cmd/binols fallo: %v\n%s", err, string(out))
	}

	// Recolectar los 122 ficheros del corpus en orden determinista
	var files []string
	err := filepath.WalkDir(corpusDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			files = append(files, path)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("error recorriendo corpus: %v", err)
	}
	sort.Strings(files)
	if len(files) != 122 {
		t.Fatalf("se esperaban 122 ficheros en el corpus, encontrados %d", len(files))
	}

	demoBin := filepath.Join(corpusDir, "demo_dpf.bin")
	var informe []entradaInforme
	comparados := 0
	noAplican := 0
	panicsRef := 0
	diferencias := 0
	motivosConteo := make(map[string]int)

	for _, full := range files {
		rel, _ := filepath.Rel(corpusDir, full)
		ext := strings.ToLower(filepath.Ext(full))

		switch ext {
		case ".a2l":
			rInfo := runCLI(winosExe, "info", full)
			gInfo := runCLI(binolsExe, "info", full)
			rList := runCLI(winosExe, "list", full)
			gList := runCLI(binolsExe, "list", full)

			refAll := append(append([]byte{}, rInfo.stdout...), rList.stdout...)
			goAll := append(append([]byte{}, gInfo.stdout...), gList.stdout...)
			shaR := sha256Hex(refAll)
			shaG := sha256Hex(goAll)

			// Si la referencia Rust hace panic (exit 101, p.ej. slice UTF-8 en src/a2l.rs:436),
			// binols debe responder con error controlado (exit 1) sin panic y con stdout identico.
			if rInfo.exitCode == 101 || rList.exitCode == 101 {
				panicsRef++
				if gInfo.exitCode != 1 || gList.exitCode != 1 || shaR != shaG {
					diferencias++
					t.Errorf("DIFERENCIA A2L (ref panic) %s: go rc=(%d/%d) sha=(%s/%s)",
						rel, gInfo.exitCode, gList.exitCode, shaR, shaG)
				}
				informe = append(informe, entradaInforme{
					relPath:  rel,
					ext:      ext,
					estado:   "PANIC_EN_REFERENCIA",
					comandos: "info + list (ref exit=101, go exit=1)",
					shaRef:   shaR,
					shaGo:    shaG,
					motivo:   "Referencia winos.exe entra en panic UTF-8 en src/a2l.rs:436; binols.exe devuelve error controlado (exit 1) sin panic; no cuenta como comparado OK",
				})
				continue
			}

			comparados++
			okRT := true
			rtMsg := ""
			if rInfo.exitCode == 0 {
				raw, err := os.ReadFile(full)
				if err != nil {
					okRT = false
					rtMsg = err.Error()
				} else if a, err := ParseA2l(string(raw)); err != nil {
					okRT = false
					rtMsg = err.Error()
				} else if sha256Hex([]byte(a.ToText())) != sha256Hex(raw) {
					okRT = false
					rtMsg = "round-trip A2L difiere en SHA-256"
				}
			}

			if rInfo.exitCode != gInfo.exitCode || rList.exitCode != gList.exitCode || shaR != shaG || !okRT {
				diferencias++
				motivo := fmt.Sprintf("exit info=(%d/%d) list=(%d/%d) rt=%v %s",
					rInfo.exitCode, gInfo.exitCode, rList.exitCode, gList.exitCode, okRT, rtMsg)
				t.Errorf("DIFERENCIA A2L %s: %s\nrefInfo:\n%s\ngoInfo:\n%s\nrefErr:%s\ngoErr:%s",
					rel, motivo, string(rInfo.stdout), string(gInfo.stdout), string(rInfo.stderr), string(gInfo.stderr))
				informe = append(informe, entradaInforme{
					relPath: rel, ext: ext, estado: "DIFERENCIA",
					comandos: "info + list + round-trip", shaRef: shaR, shaGo: shaG, motivo: motivo,
				})
			} else {
				informe = append(informe, entradaInforme{
					relPath: rel, ext: ext, estado: "COMPARADO_OK",
					comandos: fmt.Sprintf("info(rc=%d) + list(rc=%d) + round-trip", rInfo.exitCode, rList.exitCode),
					shaRef: shaR, shaGo: shaG,
				})
			}

		case ".hex", ".s19", ".s28", ".s29", ".srec":
			comparados++
			rInfo := runCLI(winosExe, "hex-info", full)
			gInfo := runCLI(binolsExe, "hex-info", full)
			rDump := runCLI(winosExe, "hex-dump", full)
			gDump := runCLI(binolsExe, "hex-dump", full)

			refAll := append(append([]byte{}, rInfo.stdout...), rDump.stdout...)
			goAll := append(append([]byte{}, gInfo.stdout...), gDump.stdout...)
			shaR := sha256Hex(refAll)
			shaG := sha256Hex(goAll)

			// Verificar que no se convierte a .bin
			okFmt := true
			if rInfo.exitCode == 0 {
				img, f, err := LeerImagenConFormato(full)
				if err != nil || f == FormatoPlano {
					okFmt = false
				} else if img2, err := DesdeIntelHex(img.AIntelHex()); err != nil || sha256Hex(img.ABin()) != sha256Hex(img2.ABin()) {
					okFmt = false
				}
			}

			if rInfo.exitCode != gInfo.exitCode || rDump.exitCode != gDump.exitCode || shaR != shaG || !okFmt {
				diferencias++
				motivo := fmt.Sprintf("exit hex-info=(%d/%d) hex-dump=(%d/%d) okFmt=%v",
					rInfo.exitCode, gInfo.exitCode, rDump.exitCode, gDump.exitCode, okFmt)
				t.Errorf("DIFERENCIA HEX %s: %s", rel, motivo)
				informe = append(informe, entradaInforme{
					relPath: rel, ext: ext, estado: "DIFERENCIA",
					comandos: "hex-info + hex-dump", shaRef: shaR, shaGo: shaG, motivo: motivo,
				})
			} else {
				informe = append(informe, entradaInforme{
					relPath: rel, ext: ext, estado: "COMPARADO_OK",
					comandos: fmt.Sprintf("hex-info(rc=%d) + hex-dump(rc=%d)", rInfo.exitCode, rDump.exitCode),
					shaRef: shaR, shaGo: shaG,
				})
			}

		case ".bin":
			comparados++
			rInfo := runCLI(winosExe, "hex-info", full)
			gInfo := runCLI(binolsExe, "hex-info", full)
			rDump := runCLI(winosExe, "hex-dump", full)
			gDump := runCLI(binolsExe, "hex-dump", full)

			refAll := append(append([]byte{}, rInfo.stdout...), rDump.stdout...)
			goAll := append(append([]byte{}, gInfo.stdout...), gDump.stdout...)
			shaR := sha256Hex(refAll)
			shaG := sha256Hex(goAll)

			// Verificar que .bin se mantiene plano byte a byte (nunca a HEX)
			raw, _ := os.ReadFile(full)
			img, f, err := LeerImagenConFormato(full)
			okPlano := err == nil && f == FormatoPlano && sha256Hex(f.Escribir(img)) == sha256Hex(raw)

			if rInfo.exitCode != gInfo.exitCode || rDump.exitCode != gDump.exitCode || shaR != shaG || !okPlano {
				diferencias++
				motivo := fmt.Sprintf("exit hex-info=(%d/%d) hex-dump=(%d/%d) okPlano=%v",
					rInfo.exitCode, gInfo.exitCode, rDump.exitCode, gDump.exitCode, okPlano)
				t.Errorf("DIFERENCIA BIN %s: %s", rel, motivo)
				informe = append(informe, entradaInforme{
					relPath: rel, ext: ext, estado: "DIFERENCIA",
					comandos: "hex-info + hex-dump + plano", shaRef: shaR, shaGo: shaG, motivo: motivo,
				})
			} else {
				informe = append(informe, entradaInforme{
					relPath: rel, ext: ext, estado: "COMPARADO_OK",
					comandos: fmt.Sprintf("hex-info(rc=%d) + hex-dump(rc=%d) + plano", rInfo.exitCode, rDump.exitCode),
					shaRef: shaR, shaGo: shaG,
				})
			}

		case ".csv", ".json":
			comparados++
			outRef := filepath.Join(tmpDir, "ref_"+filepath.Base(full)+".bin")
			outGo := filepath.Join(tmpDir, "go_"+filepath.Base(full)+".bin")

			rImp := runCLI(winosExe, "damos-import", demoBin, full, outRef)
			gImp := runCLI(binolsExe, "damos-import", demoBin, full, outGo)

			// Normalizar la ruta temporal de salida en stdout para comparar el texto exacto
			rOutNorm := strings.ReplaceAll(string(rImp.stdout), outRef, "<OUT>")
			gOutNorm := strings.ReplaceAll(string(gImp.stdout), outGo, "<OUT>")
			rErrNorm := strings.ReplaceAll(string(rImp.stderr), outRef, "<OUT>")
			gErrNorm := strings.ReplaceAll(string(gImp.stderr), outGo, "<OUT>")

			refCombined := []byte(rOutNorm + "\nERR:" + rErrNorm)
			goCombined := []byte(gOutNorm + "\nERR:" + gErrNorm)
			if rImp.exitCode == 0 {
				rb, _ := os.ReadFile(outRef)
				gb, _ := os.ReadFile(outGo)
				refCombined = append(refCombined, rb...)
				goCombined = append(goCombined, gb...)
			}
			shaR := sha256Hex(refCombined)
			shaG := sha256Hex(goCombined)

			if rImp.exitCode != gImp.exitCode || shaR != shaG {
				diferencias++
				motivo := fmt.Sprintf("exit damos-import=(%d/%d)\nrefOut=%q goOut=%q\nrefErr=%q goErr=%q",
					rImp.exitCode, gImp.exitCode, rOutNorm, gOutNorm, rErrNorm, gErrNorm)
				t.Errorf("DIFERENCIA %s %s: %s", ext, rel, motivo)
				informe = append(informe, entradaInforme{
					relPath: rel, ext: ext, estado: "DIFERENCIA",
					comandos: "damos-import", shaRef: shaR, shaGo: shaG, motivo: motivo,
				})
			} else {
				informe = append(informe, entradaInforme{
					relPath: rel, ext: ext, estado: "COMPARADO_OK",
					comandos: fmt.Sprintf("damos-import(rc=%d)", rImp.exitCode),
					shaRef: shaR, shaGo: shaG,
				})
			}

		default:
			noAplican++
			motivo := motivoNoAplica(ext)
			motivosConteo[ext]++
			informe = append(informe, entradaInforme{
				relPath: rel, ext: ext, estado: "NO_APLICA", motivo: motivo,
			})
		}
	}

	// Prueba cruzada extra: verify + export + diff sobre demo_ecu.a2l + demo_ecu.hex
	demoA2l := filepath.Join(corpusDir, "demo_ecu.a2l")
	demoHex := filepath.Join(corpusDir, "demo_ecu.hex")
	rVer := runCLI(winosExe, "verify", demoA2l, demoHex)
	gVer := runCLI(binolsExe, "verify", demoA2l, demoHex)
	if rVer.exitCode != gVer.exitCode || sha256Hex(rVer.stdout) != sha256Hex(gVer.stdout) {
		diferencias++
		t.Errorf("DIFERENCIA verify demo_ecu: rc=(%d/%d)\nref:\n%s\ngo:\n%s",
			rVer.exitCode, gVer.exitCode, string(rVer.stdout), string(gVer.stdout))
	}

	csvRef := filepath.Join(tmpDir, "export_ref.csv")
	csvGo := filepath.Join(tmpDir, "export_go.csv")
	rExp := runCLI(winosExe, "export", demoA2l, demoHex, csvRef)
	gExp := runCLI(binolsExe, "export", demoA2l, demoHex, csvGo)
	bExpRef, _ := os.ReadFile(csvRef)
	bExpGo, _ := os.ReadFile(csvGo)
	if rExp.exitCode != gExp.exitCode || sha256Hex(bExpRef) != sha256Hex(bExpGo) {
		diferencias++
		t.Errorf("DIFERENCIA export demo_ecu: rc=(%d/%d) sha=(%s/%s)",
			rExp.exitCode, gExp.exitCode, sha256Hex(bExpRef), sha256Hex(bExpGo))
	}

	t.Logf("RESUMEN CORPUS: total=%d | comparados=%d | panics_ref=%d | diferencias=%d | no_aplican=%d | detalle_no_aplican=%v",
		len(files), comparados, panicsRef, diferencias, noAplican, motivosConteo)

	// Escribir informe si se solicita via env o siempre en el repo del laboratorio
	if os.Getenv("BINOLS_WRITE_REPORT") == "1" {
		escribirInformeMarkdown(t, "INFORME-OP-019.1.md", len(files), comparados, panicsRef, diferencias, noAplican, informe,
			sha256Hex(rVer.stdout), sha256Hex(gVer.stdout), sha256Hex(bExpRef), sha256Hex(bExpGo))
	}

	if diferencias != 0 {
		t.Fatalf("se encontraron %d diferencias contra la referencia", diferencias)
	}
}

func motivoNoAplica(ext string) string {
	switch ext {
	case ".winolsskript":
		return "Script de WinOLS (corresponde a OP-019.4: lenguaje de script, no al nucleo de formatos OP-019.1)"
	case ".olc":
		return "Formato propietario de chip WinOLS .olc (corresponde a OP-019.4: formatos estructurados)"
	case ".kp":
		return "Formato propietario de proyecto WinOLS .kp (corresponde a OP-019.4: formatos estructurados)"
	case ".pep":
		return "Formato propietario Prog-Express .pep (corresponde a OP-019.4: formatos estructurados)"
	case ".mf4":
		return "Registro de medicion ASAM MDF4 (fuera de alcance del nucleo de formatos A2L/HEX/S-record/DAMOS)"
	case ".md":
		return "Documentacion del corpus (no es fichero de calibracion ni formato binario)"
	default:
		return "Extension no aplicable al nucleo de formatos OP-019.1"
	}
}

func escribirInformeMarkdown(t *testing.T, ruta string, total, comparados, panicsRef, diferencias, noAplican int,
	filas []entradaInforme, shaVerRef, shaVerGo, shaExpRef, shaExpGo string) {
	t.Helper()
	var sb strings.Builder
	sb.WriteString("# Informe de paridad OP-019.1 (`binols` vs `winos.exe`)\n\n")
	sb.WriteString("## Resumen\n\n")
	fmt.Fprintf(&sb, "- **Total ficheros en `_lab\\corpus\\`**: %d\n", total)
	fmt.Fprintf(&sb, "- **Ficheros comparados OK (formatos del nucleo: `.a2l`, `.hex`, `.bin`, `.csv`, `.json`)**: %d\n", comparados)
	fmt.Fprintf(&sb, "- **Ficheros con panic en referencia Rust (no cuentan como comparados OK)**: %d\n", panicsRef)
	fmt.Fprintf(&sb, "- **Diferencias SHA-256**: %d\n", diferencias)
	fmt.Fprintf(&sb, "- **Ficheros que no aplican al nucleo de formatos (NO cuentan como correctos)**: %d\n", noAplican)
	fmt.Fprintf(&sb, "- **Paridad cruzada `verify demo_ecu.a2l demo_ecu.hex`**: ref=`%s` vs go=`%s` (%v)\n",
		shaVerRef[:16], shaVerGo[:16], shaVerRef == shaVerGo)
	fmt.Fprintf(&sb, "- **Paridad cruzada `export demo_ecu.a2l demo_ecu.hex`**: ref=`%s` vs go=`%s` (%v)\n\n",
		shaExpRef[:16], shaExpGo[:16], shaExpRef == shaExpGo)

	fmt.Fprintf(&sb, "## Ficheros comparados (%d)\n\n", comparados)
	sb.WriteString("| Fichero | Ext | Estado | Comandos | SHA-256 (ref == go) |\n")
	sb.WriteString("|---|---|---|---|---|\n")
	for _, f := range filas {
		if f.estado == "COMPARADO_OK" || f.estado == "DIFERENCIA" {
			fmt.Fprintf(&sb, "| `%s` | `%s` | %s | %s | `%s` |\n",
				f.relPath, f.ext, f.estado, f.comandos, f.shaGo[:16])
		}
	}

	if panicsRef > 0 {
		fmt.Fprintf(&sb, "\n## Hallazgo en referencia Rust (`winos.exe`) — %d fichero(s)\n\n", panicsRef)
		for _, f := range filas {
			if f.estado == "PANIC_EN_REFERENCIA" {
				fmt.Fprintf(&sb, "- `%s`: %s (stdout SHA-256 identico: `%s`)\n", f.relPath, f.motivo, f.shaGo[:16])
			}
		}
	}

	fmt.Fprintf(&sb, "\n## Ficheros no aplicables al nucleo de formatos (%d — no cuentan como correctos)\n\n", noAplican)
	counts := map[string]int{}
	motivos := map[string]string{}
	for _, f := range filas {
		if f.estado == "NO_APLICA" {
			counts[f.ext]++
			motivos[f.ext] = f.motivo
		}
	}
	var exts []string
	for k := range counts {
		exts = append(exts, k)
	}
	sort.Strings(exts)
	sb.WriteString("| Extension | Cantidad | Motivo |\n")
	sb.WriteString("|---|---:|---|\n")
	for _, ext := range exts {
		fmt.Fprintf(&sb, "| `%s` | %d | %s |\n", ext, counts[ext], motivos[ext])
	}

	if err := os.WriteFile(ruta, []byte(sb.String()), 0644); err != nil {
		t.Errorf("no se pudo escribir %s: %v", ruta, err)
	}
}
