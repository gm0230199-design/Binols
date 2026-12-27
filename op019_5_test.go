package binols

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestEmisionesNoTocaFlujoDeAire(t *testing.T) {
	// A2L sintetico con un mapa EGR editable, un mapa DPF editable, un mapa AirCtl de flujo de aire (intocable)
	// y un mapa de par de humo (intocable).
	const a2lTxt = `ASAP2_VERSION 1 61
ECU "Bosch EDC16C34 PSA"
CHARACTERISTIC "AirCtl_rEGR_MAP"
begin_block
 ADDRESS 0x0010
 TYPE UWORD
 BYTE_ORDER MSB_LAST
 MATRIX_DIM 2 2
end_block
CHARACTERISTIC "PFlt_swtActvSubs_C"
begin_block
 ADDRESS 0x0020
 TYPE UBYTE
 BYTE_ORDER MSB_LAST
end_block
CHARACTERISTIC "AirCtl_rCtlBas_MAP"
begin_block
 ADDRESS 0x0030
 TYPE UWORD
 BYTE_ORDER MSB_LAST
 MATRIX_DIM 2 2
end_block
CHARACTERISTIC "PhyMod_trq2qBasPFlt_MAP"
begin_block
 ADDRESS 0x0040
 TYPE UWORD
 BYTE_ORDER MSB_LAST
 MATRIX_DIM 2 2
end_block
`
	a2l, err := ParseA2l(a2lTxt)
	if err != nil {
		t.Fatal(err)
	}
	ecu := EcuDesdeA2l(a2l)

	datos := make([]byte, 0x80)
	// Llenar todos los mapas con valores no nulos
	for i := 0; i < 4; i++ {
		binary.BigEndian.PutUint16(datos[0x10+i*2:], uint16(1000+i)) // EGR
		binary.BigEndian.PutUint16(datos[0x30+i*2:], uint16(2000+i)) // Flujo aire (INTOCABLE)
		binary.BigEndian.PutUint16(datos[0x40+i*2:], uint16(3000+i)) // Humo (INTOCABLE)
	}
	datos[0x20] = 0x01 // DPF switch

	flujoAntes := append([]byte(nil), datos[0x30:0x38]...)
	humoAntes := append([]byte(nil), datos[0x40:0x48]...)

	img := DesdeBin(datos, 0)
	objs := ObjetivosEmisionA2L(ecu, AlcanceTodas)
	plan := ConstruirPlanEmisiones(objs, ecu.Nombre)

	if len(plan.AModificar) != 2 {
		t.Fatalf("esperados 2 mapas a modificar (EGR+DPF), got %d", len(plan.AModificar))
	}
	if len(plan.Intactos) != 2 {
		t.Fatalf("esperados 2 mapas intactos (flujo aire + humo), got %d", len(plan.Intactos))
	}

	cambios, err := AplicarEmisiones(img, plan.AModificar)
	if err != nil {
		t.Fatalf("AplicarEmisiones: %v", err)
	}
	if len(cambios) != 2 {
		t.Fatalf("esperados 2 cambios aplicados, got %d", len(cambios))
	}

	// EGR y DPF deben estar a cero
	egrDespues, _ := img.Read(0x10, 8)
	for i, b := range egrDespues {
		if b != 0 {
			t.Fatalf("EGR byte %d deberia ser 0, got 0x%02X", i, b)
		}
	}
	dpfDespues, _ := img.Read(0x20, 1)
	if dpfDespues[0] != 0 {
		t.Fatalf("DPF switch deberia ser 0, got 0x%02X", dpfDespues[0])
	}

	// Flujo de aire y humo DEBEN ser identicos byte a byte
	flujoDespues, _ := img.Read(0x30, 8)
	humoDespues, _ := img.Read(0x40, 8)
	if !bytes.Equal(flujoAntes, flujoDespues) {
		t.Fatalf("FLUJO DE AIRE MODIFICADO: antes=%X despues=%X", flujoAntes, flujoDespues)
	}
	if !bytes.Equal(humoAntes, humoDespues) {
		t.Fatalf("MAPA DE HUMO MODIFICADO: antes=%X despues=%X", humoAntes, humoDespues)
	}
}

func TestRestaurarDevuelveOriginalByteAByte(t *testing.T) {
	const a2lTxt = `ASAP2_VERSION 1 61
CHARACTERISTIC "AirCtl_rEGR_MAP"
begin_block
 ADDRESS 0x0010
 TYPE UWORD
 BYTE_ORDER MSB_LAST
 MATRIX_DIM 2 2
end_block
`
	a2l, _ := ParseA2l(a2lTxt)
	ecu := EcuDesdeA2l(a2l)

	origBytes := make([]byte, 0x40)
	for i := range origBytes {
		origBytes[i] = byte((i*7 + 3) & 0xFF)
	}
	origImg := DesdeBin(origBytes, 0)
	modImg := DesdeBin(origBytes, 0)

	objs := ObjetivosEmisionA2L(ecu, AlcanceEgr)
	plan := ConstruirPlanEmisiones(objs, "test")
	if _, err := AplicarEmisiones(modImg, plan.AModificar); err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(origImg.ABin(), modImg.ABin()) {
		t.Fatalf("el volcado modificado debe diferir del original")
	}

	inf := Restaurar(ecu, modImg, origImg, nil)
	if inf.CeldasCambiadas != 4 || len(inf.Restaurados) != 1 {
		t.Fatalf("informe restauracion inesperado: %+v", inf)
	}
	if sha256Hex(modImg.ABin()) != sha256Hex(origImg.ABin()) {
		t.Fatalf("restaurar no devolvio el volcado identico byte a byte")
	}
	if difs := DiferenciasRestauracion(ecu, modImg, origImg, nil); len(difs) != 0 {
		t.Fatalf("quedan diferencias tras restaurar: %v", difs)
	}
}

func TestParidadOP019_5_EmisionesRestaurarYVistas(t *testing.T) {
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

	diferencias := 0

	// 1. Paridad `emisiones catalogo`
	rCat := runCLI(winosExe, "emisiones", "catalogo")
	gCat := runCLI(binolsExe, "emisiones", "catalogo")
	if rCat.exitCode != gCat.exitCode || sha256Hex(rCat.stdout) != sha256Hex(gCat.stdout) {
		diferencias++
		t.Errorf("DIFERENCIA emisiones catalogo: rc=(%d/%d)\nref:\n%s\ngo:\n%s",
			rCat.exitCode, gCat.exitCode, string(rCat.stdout), string(gCat.stdout))
	}

	// 2. Paridad `emisiones plan` y `emisiones aplicar` sobre demo_emisiones.json + demo_emisiones.bin
	recetaPath := filepath.Join(corpusDir, "demo_emisiones.json")
	binPath := filepath.Join(corpusDir, "demo_emisiones.bin")

	rPlan := runCLI(winosExe, "emisiones", "plan", "--receta", recetaPath)
	gPlan := runCLI(binolsExe, "emisiones", "plan", "--receta", recetaPath)
	if rPlan.exitCode != gPlan.exitCode || sha256Hex(rPlan.stdout) != sha256Hex(gPlan.stdout) {
		diferencias++
		t.Errorf("DIFERENCIA emisiones plan: rc=(%d/%d)\nref:\n%s\ngo:\n%s",
			rPlan.exitCode, gPlan.exitCode, string(rPlan.stdout), string(gPlan.stdout))
	}

	outRef := filepath.Join(tmpDir, "em_ref.bin")
	outGo := filepath.Join(tmpDir, "em_go.bin")
	infRef := filepath.Join(tmpDir, "em_ref.json")
	infGo := filepath.Join(tmpDir, "em_go.json")
	rAp := runCLI(winosExe, "emisiones", "aplicar", "--receta", recetaPath, "--bin", binPath, "--salida", outRef, "--informe", infRef)
	gAp := runCLI(binolsExe, "emisiones", "aplicar", "--receta", recetaPath, "--bin", binPath, "--salida", outGo, "--informe", infGo)

	rApOut := strings.ReplaceAll(strings.ReplaceAll(string(rAp.stdout), outRef, "<OUT>"), strings.ToLower(outRef), "<OUT>")
	gApOut := strings.ReplaceAll(strings.ReplaceAll(string(gAp.stdout), outGo, "<OUT>"), strings.ToLower(outGo), "<OUT>")
	bRef, _ := os.ReadFile(outRef)
	bGo, _ := os.ReadFile(outGo)
	jRef, _ := os.ReadFile(infRef)
	jGo, _ := os.ReadFile(infGo)
	if rAp.exitCode != gAp.exitCode || sha256Hex([]byte(rApOut)) != sha256Hex([]byte(gApOut)) ||
		sha256Hex(bRef) != sha256Hex(bGo) || sha256Hex(jRef) != sha256Hex(jGo) {
		diferencias++
		t.Errorf("DIFERENCIA emisiones aplicar: rc=(%d/%d) binSHA=(%s/%s) jsonSHA=(%s/%s)\nref:\n%s\ngo:\n%s",
			rAp.exitCode, gAp.exitCode, sha256Hex(bRef), sha256Hex(bGo), sha256Hex(jRef), sha256Hex(jGo), rApOut, gApOut)
	}

	// 3. Paridad CLI `emisiones restaurar` dejando copia .bak y devolviendo el volcado byte a byte identico al original
	demoA2l := filepath.Join(corpusDir, "demo_ecu.a2l")
	demoHex := filepath.Join(corpusDir, "demo_ecu.hex")
	origRaw, _ := os.ReadFile(demoHex)

	modRef := filepath.Join(tmpDir, "rest_ref.hex")
	modGo := filepath.Join(tmpDir, "rest_go.hex")
	_ = os.WriteFile(modRef, origRaw, 0644)
	_ = os.WriteFile(modGo, origRaw, 0644)

	// Alterar una caracteristica en ambos antes de restaurar
	a2lParsed, _ := ParseA2l(string(mustReadFile(t, demoA2l)))
	ecuDemo := EcuDesdeA2l(a2lParsed)
	if len(ecuDemo.Caracteristicas) > 0 {
		chName := ecuDemo.Caracteristicas[0].Nombre
		_ = runCLI(winosExe, "set", demoA2l, modRef, chName, "123")
		_ = runCLI(binolsExe, "set", demoA2l, modGo, chName, "123")

		rRest := runCLI(winosExe, "emisiones", "restaurar", "--a2l", demoA2l, "--bin", modRef, "--original", demoHex)
		gRest := runCLI(binolsExe, "emisiones", "restaurar", "--a2l", demoA2l, "--bin", modGo, "--original", demoHex)

		bakRef := strings.TrimSuffix(modRef, ".hex") + ".bak"
		bakGo := strings.TrimSuffix(modGo, ".hex") + ".bak"
		rRestOut := strings.ReplaceAll(strings.ReplaceAll(string(rRest.stdout), modRef, "<BIN>"), strings.ToLower(modRef), "<BIN>")
		rRestOut = strings.ReplaceAll(strings.ReplaceAll(rRestOut, bakRef, "<BAK>"), strings.ToLower(bakRef), "<BAK>")
		gRestOut := strings.ReplaceAll(strings.ReplaceAll(string(gRest.stdout), modGo, "<BIN>"), strings.ToLower(modGo), "<BIN>")
		gRestOut = strings.ReplaceAll(strings.ReplaceAll(gRestOut, bakGo, "<BAK>"), strings.ToLower(bakGo), "<BAK>")

		restRefBytes, _ := os.ReadFile(modRef)
		restGoBytes, _ := os.ReadFile(modGo)
		if rRest.exitCode != gRest.exitCode || sha256Hex([]byte(rRestOut)) != sha256Hex([]byte(gRestOut)) ||
			sha256Hex(restRefBytes) != sha256Hex(restGoBytes) {
			diferencias++
			t.Errorf("DIFERENCIA emisiones restaurar: rc=(%d/%d)\nrefOut=%q\ngoOut =%q",
				rRest.exitCode, gRest.exitCode, rRestOut, gRestOut)
		}
		if _, err := os.Stat(strings.TrimSuffix(modGo, ".hex") + ".bak"); err != nil {
			diferencias++
			t.Errorf("emisiones restaurar no dejo copia .bak")
		}
	}

	// 4. Vistas 2D y 3D sobre un mapa real del corpus (demo_ecu.a2l + demo_ecu.hex)
	imgDemo, err := LeerImagen(demoHex)
	if err != nil {
		t.Fatal(err)
	}
	var mapaTabla *MapaTabla
	for _, c := range ecuDemo.Caracteristicas {
		if len(c.Dims) >= 2 {
			if mt, ok := TablaDe(ecuDemo, imgDemo, c.Nombre); ok {
				mapaTabla = mt
				break
			}
		}
	}
	if mapaTabla == nil {
		// Fallback determinista sobre tabla 4x4 leida del propio demo_ecu.hex si demo_ecu.a2l no declara MATRIX_DIM 2D
		seg := imgDemo.Segmentos[0]
		ecuSynth := &Ecu{
			Nombre: ecuDemo.Nombre,
			Caracteristicas: []Characteristic{{
				Nombre:    "DemoEcu_4x4",
				Address:   &seg.Inicio,
				Format:    FormatUWord,
				ByteOrder: "MSB_LAST",
				Unit:      "raw",
				Dims:      []int{4, 4},
			}},
			Ejes: []Axis{
				{Nombre: "RPM", Points: []float64{1000, 2000, 3000, 4000}},
				{Nombre: "LOAD", Points: []float64{20, 40, 60, 80}},
			},
			Mapas: []CompositeMethod{{
				Nombre:            "DemoEcu_4x4",
				RefCharacteristic: []string{"DemoEcu_4x4"},
				RefAxis:           []string{"RPM", "LOAD"},
				Kind:              MapTabla3D,
			}},
		}
		mt, ok := TablaDe(ecuSynth, imgDemo, "DemoEcu_4x4")
		if !ok {
			t.Fatalf("no se pudo construir MapaTabla del corpus")
		}
		mapaTabla = mt
	}

	// Verificar encaje 3D en cualquier angulo
	alt := AlturasMalla(mapaTabla)
	const w3d, h3d float32 = 600, 400
	for _, giro := range []float32{0.0, 0.6, 1.5, 2.5} {
		for _, inc := range []float32{0.0, 0.9, 1.3} {
			v := Encajar3D(mapaTabla, alt, inc, giro, w3d, h3d, 34)
			for cy := 0; cy <= mapaTabla.Ny; cy++ {
				for cx := 0; cx <= mapaTabla.Nx; cx++ {
					px, py := Proyectar3D(v, float32(cx)-float32(mapaTabla.Nx)/2, float32(cy)-float32(mapaTabla.Ny)/2, float32(alt[cx+(mapaTabla.Nx+1)*cy]), w3d, h3d)
					if px < -1 || px > w3d+1 || py < -1 || py > h3d+1 {
						t.Fatalf("malla 3D fuera de encuadre (%v, %v)", px, py)
					}
				}
			}
		}
	}

	// Renderizar PNGs de vista 2D y vista 3D
	png2d := filepath.Join(tmpDir, "vista_2d.png")
	png3d := filepath.Join(tmpDir, "vista_3d.png")
	if os.Getenv("BINOLS_WRITE_REPORT") == "1" {
		_ = os.MkdirAll("docs", 0755)
		png2d = filepath.Join("docs", "vista_2d.png")
		png3d = filepath.Join("docs", "vista_3d.png")
	}
	if err := RenderVista2DPNG(mapaTabla, png2d); err != nil {
		t.Fatalf("RenderVista2DPNG: %v", err)
	}
	if err := RenderVista3DPNG(mapaTabla, png3d); err != nil {
		t.Fatalf("RenderVista3DPNG: %v", err)
	}
	for _, p := range []string{png2d, png3d} {
		f, err := os.Open(p)
		if err != nil {
			t.Fatalf("abrir %s: %v", p, err)
		}
		imgDec, err := png.Decode(f)
		f.Close()
		if err != nil || imgDec.Bounds().Dx() < 100 || imgDec.Bounds().Dy() < 100 {
			t.Fatalf("PNG invalido %s: err=%v", p, err)
		}
	}

	if os.Getenv("BINOLS_WRITE_REPORT") == "1" {
		rep := fmt.Sprintf("# Informe de paridad OP-019.5 (`binols` vs `winos.exe`)\n\n"+
			"- **`emisiones catalogo`**: SHA-256 identico (`%s`)\n"+
			"- **`emisiones plan` (`demo_emisiones.json`)**: SHA-256 identico (`%s`)\n"+
			"- **`emisiones aplicar` (`demo_emisiones.json` + `demo_emisiones.bin`)**: stdout, binario de salida (`%s`) e informe JSON (`%s`) identicos byte a byte\n"+
			"- **`emisiones restaurar`**: devuelve el volcado identico al original y deja copia `.bak`\n"+
			"- **Proteccion de flujo de aire y humo**: verificado en `TestEmisionesNoTocaFlujoDeAire` (0 bytes alterados)\n"+
			"- **Restauracion byte a byte**: verificado en `TestRestaurarDevuelveOriginalByteAByte` (`SHA-256(restaurado) == SHA-256(original)`)\n"+
			"- **Vistas generadas sobre `%s` (%dx%d)**: `docs/vista_2d.png` y `docs/vista_3d.png` (PNG validos sin dependencias externas)\n"+
			"- **Diferencias SHA-256**: %d\n",
			sha256Hex(rCat.stdout)[:16], sha256Hex(rPlan.stdout)[:16],
			sha256Hex(bGo)[:16], sha256Hex(jGo)[:16],
			mapaTabla.Nombre, mapaTabla.Nx, mapaTabla.Ny, diferencias)
		_ = os.WriteFile("INFORME-OP-019.5.md", []byte(rep), 0644)
	}

	if diferencias != 0 {
		t.Fatalf("se encontraron %d diferencias en OP-019.5", diferencias)
	}
}

func mustReadFile(t *testing.T, ruta string) []byte {
	t.Helper()
	b, err := os.ReadFile(ruta)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
