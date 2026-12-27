package binols

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestBProjV2BackwardForwardCompatAndSectionHashes(t *testing.T) {
	dir := t.TempDir()
	orig := make([]byte, 4096)
	for i := range orig {
		orig[i] = byte((i * 13) & 0xFF)
	}
	addr := uint64(0x100)
	ecu := &Ecu{
		Nombre: "ME7_TEST",
		Caracteristicas: []Characteristic{
			{
				Nombre:    "LDRXN",
				Address:   &addr,
				Dims:      []int{1, 16},
				Format:    FormatUWord,
				ByteOrder: "MSB_LAST",
			},
		},
	}

	// 1) Simular un archivo .bproj v1 heredado (sin DefsSHA256 ni VersionsSHA256)
	v1Raw := map[string]any{
		"format_version": 1,
		"name":           "LegacyV1",
		"created_at":     "2026-01-01T00:00:00Z",
		"updated_at":     "2026-01-01T00:00:00Z",
		"base_addr":      0,
		"orig_sha256":    sha256HexBytes(orig),
		"orig_bytes":     orig,
		"ecu":            ecu,
		"active_version": 0,
		"versions": []ProyectoVersion{
			{ID: "v0", Name: "Original", DiffCount: 0},
		},
		// Bloque futuro desconocido (ej. Fase 7 lua_permissions) para validar forward-compatibility
		"future_lua_sandbox": map[string]any{"allow_hosts": []string{"127.0.0.1"}, "schema": 99},
	}
	v1Bytes, err := json.Marshal(v1Raw)
	if err != nil {
		t.Fatalf("marshal v1: %v", err)
	}
	v1Path := filepath.Join(dir, "legacy.bproj")
	if err := os.WriteFile(v1Path, v1Bytes, 0644); err != nil {
		t.Fatalf("write v1: %v", err)
	}

	loaded, err := CargarProyectoBProj(v1Path)
	if err != nil {
		t.Fatalf("CargarProyectoBProj(v1) falló: %v", err)
	}
	if len(loaded.UnknownBlocks) == 0 || len(loaded.UnknownBlocks["future_lua_sandbox"]) == 0 {
		t.Fatalf("se esperaba preservar UnknownBlocks['future_lua_sandbox'], obtenido: %+v", loaded.UnknownBlocks)
	}

	// 2) Crear ramas delta, guardar como v2 comprimido y verificar round-trip de UnknownBlocks + hashes SHA-256
	modA := append([]byte(nil), orig...)
	modA[0x100] = 0xAA
	modA[0x101] = 0xBB
	idxBranchA := loaded.CrearRama("Stage1_Boost", " +0.2 bar", 0, modA)
	if idxBranchA != 1 || !loaded.Versions[idxBranchA].IsBranch || loaded.Versions[idxBranchA].ParentID != "v0" {
		t.Fatalf("rama A inesperada: %+v", loaded.Versions[idxBranchA])
	}

	modB := append([]byte(nil), modA...)
	modB[0x200] = 0xCC
	modB[0x201] = 0xDD
	idxBranchB := loaded.CrearRama("Stage1_E85", "Cold start + ign", idxBranchA, modB)

	v2Path := filepath.Join(dir, "upgraded_v2.bproj")
	if err := GuardarProyectoBProj(v2Path, loaded); err != nil {
		t.Fatalf("GuardarProyectoBProj(v2): %v", err)
	}

	reloaded, err := CargarProyectoBProj(v2Path)
	if err != nil {
		t.Fatalf("CargarProyectoBProj(v2): %v", err)
	}
	if reloaded.FormatVersion != BProjFormatVersion {
		t.Errorf("FormatVersion = %d, esperado %d", reloaded.FormatVersion, BProjFormatVersion)
	}
	if reloaded.OrigSHA256 == "" || reloaded.DefsSHA256 == "" || reloaded.VersionsSHA256 == "" {
		t.Errorf("hashes de sección vacíos en v2: orig=%q defs=%q vers=%q", reloaded.OrigSHA256, reloaded.DefsSHA256, reloaded.VersionsSHA256)
	}
	if len(reloaded.UnknownBlocks["future_lua_sandbox"]) == 0 {
		t.Errorf("UnknownBlocks se perdió tras round-trip GuardarProyectoBProj -> CargarProyectoBProj")
	}

	// 3) Comparar ramas y fusionar idxBranchB sobre idxBranchA
	deltas, diffCnt, err := reloaded.CompararVersiones(idxBranchA, idxBranchB)
	if err != nil || diffCnt != 2 || len(deltas) != 1 || deltas[0].Addr != 0x200 {
		t.Fatalf("CompararVersiones inesperado: err=%v diffCnt=%d deltas=%+v", err, diffCnt, deltas)
	}
	reloaded.ActiveVersion = idxBranchA
	merged, applied, err := reloaded.FusionarRamaEnActiva(idxBranchB, modA)
	if err != nil || applied != 2 || !bytes.Equal(merged, modB) {
		t.Fatalf("FusionarRamaEnActiva falló: err=%v applied=%d equal=%v", err, applied, bytes.Equal(merged, modB))
	}

	// 4) Detectar corrupción en sección versions
	reloaded.Versions[1].DiffCount = 99999
	if err := reloaded.VerificarIntegridadSecciones(); err == nil {
		t.Fatalf("se esperaba fallo de integridad SHA-256 al alterar sección versions sin recalcular hash")
	}
}

func TestAutosaveDebouncerAndCrashRecovery(t *testing.T) {
	dir := t.TempDir()
	projPath := filepath.Join(dir, "workshop.bproj")
	orig := bytes.Repeat([]byte{0x10, 0x20, 0x30, 0x40}, 256)
	p := NuevoProyectoBinols("Workshop_ME7", "ori.bin", "ori.a2l", orig, 0, nil)

	deb := NuevoAutosaveDebouncer(40 * time.Millisecond)
	defer deb.Cancel()

	autoPath := RutaAutosaveProyecto(projPath, "")
	for step := 1; step <= 4; step++ {
		mod := append([]byte(nil), orig...)
		mod[10] = byte(step)
		p.ActualizarVersionActual(mod)
		deb.Schedule(autoPath, p.ClonarRapido())
		time.Sleep(10 * time.Millisecond)
	}
	// Esperar a que dispare el único volcado debounced final
	deadline := time.Now().Add(800 * time.Millisecond)
	for time.Now().Before(deadline) {
		cnt, _ := deb.Stats()
		if cnt >= 1 {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	cnt, err := deb.Stats()
	if err != nil || cnt != 1 {
		t.Fatalf("se esperaba exactamente 1 volcado debounced sin error, obtenido cnt=%d err=%v", cnt, err)
	}

	recInfo, ok := DetectarAutosaveRecuperable(projPath, "", dir)
	if !ok || recInfo == nil || recInfo.DiffBytes != 1 {
		t.Fatalf("DetectarAutosaveRecuperable falló: ok=%v info=%+v", ok, recInfo)
	}

	LimpiarAutosaveProyecto(projPath, "")
	if _, okAfter := DetectarAutosaveRecuperable(projPath, "", dir); okAfter {
		t.Fatalf("el autosave debería haberse eliminado tras LimpiarAutosaveProyecto")
	}
}

func TestROMLinkingMapRealignmentAndHexCompare64(t *testing.T) {
	orig := make([]byte, 32768)
	for i := range orig {
		orig[i] = byte((i*31 + i/17) & 0xFF)
	}
	// Insertar un mapa 16x16 UWord distintivo en 0x2000
	mapAddr := uint64(0x2000)
	for i := 0; i < 256; i++ {
		val := uint16(1000 + i*19 + (i%16)*7)
		binary.LittleEndian.PutUint16(orig[0x2000+i*2:], val)
	}
	ecu := &Ecu{
		Nombre: "SIMOS18",
		Caracteristicas: []Characteristic{
			{
				Nombre:    "KFMIRL",
				Address:   &mapAddr,
				Dims:      []int{16, 16},
				Format:    FormatUWord,
				ByteOrder: "MSB_LAST",
			},
		},
	}

	// Crear una revisión SW candidata donde KFMIRL se desplazó +0x120 bytes
	cand := append([]byte(nil), orig...)
	mapCopy := append([]byte(nil), orig[0x2000:0x2000+512]...)
	// Sobrescribir 0x2000 en cand con otro patrón y colocar el mapa real en 0x2120
	for i := 0; i < 512; i++ {
		cand[0x2000+i] = 0x55
	}
	copy(cand[0x2120:0x2120+512], mapCopy)

	entry := VincularROMAlProyecto(orig, 0, ecu, "SW_Update_v2.bin", "", cand)
	if entry.MapOffsets["KFMIRL"] != 0x120 {
		t.Fatalf("se esperaba realineación KFMIRL = +0x120 (288), obtenido %+v", entry.MapOffsets)
	}

	cmp := CompararFuentesHex64(orig, cand, 0, 0, ecu, 128)
	if cmp.DiffBytes == 0 || len(cmp.Spans) == 0 {
		t.Fatalf("CompararFuentesHex64 debería detectar diferencias: %+v", cmp)
	}
	hasDensity := false
	for _, dv := range cmp.Density {
		if dv > 0 {
			hasDensity = true
			break
		}
	}
	if !hasDensity {
		t.Errorf("se esperaba perfil Density > 0 en zonas modificadas")
	}
}

func TestVehicleDBAndSeparatorAgnosticFuzzySearch(t *testing.T) {
	if TotalVehiculosDB() < 500 {
		t.Fatalf("se esperaban >=500 configuraciones en VehicleDB, obtenidas %d", TotalVehiculosDB())
	}
	brands := ListarMarcasVehiculoDB()
	if len(brands) < 20 {
		t.Fatalf("se esperaban >=20 grupos de marcas, obtenidos %d", len(brands))
	}

	// Búsqueda difusa sin separadores ("simos18 golf" debe encontrar "Continental Simos 18.1" en Volkswagen Golf)
	res := BuscarVehiculosDB("", "golf simos18", 10)
	if len(res) == 0 || res[0].Brand != "Volkswagen" {
		t.Fatalf("búsqueda difusa 'golf simos18' falló: %+v", res)
	}
	// Porsche BCM 16KB
	bcm := BuscarVehiculosDB("Porsche", "bcm 16kb", 5)
	if len(bcm) == 0 {
		t.Fatalf("se esperaba entrada Porsche BCM 16KB en catálogo")
	}

	emAudi := ObtenerEmblemaMarca("Audi RS3 2.5 TFSI.bin")
	if emAudi.Shape != "rings" {
		t.Errorf("emblema Audi esperado 'rings', obtenido %+v", emAudi)
	}
}
