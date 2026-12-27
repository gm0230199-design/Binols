package binols

import (
	"context"
	"encoding/binary"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"binols/lua_vm"
	"binols/ui"
)

func TestLua54PureGoVMAndWinOLS108API(t *testing.T) {
	// 1. Verificar 104+ funciones registradas
	fns := ListWinOLSLuaFunctions()
	if len(fns) < 104 {
		t.Fatalf("expected >= 104 WinOLS Lua API functions, got %d", len(fns))
	}

	// 2. Preparar entorno ECU + ROM + Proyecto .bproj v2 + Motor Neuronal v3
	rom := make([]byte, 0x4000)
	mapAddr := uint64(0x1000)
	for i := 0; i < 64; i++ {
		binary.LittleEndian.PutUint16(rom[0x1000+i*2:], uint16(1000+i*10))
	}
	img := &MemoryImage{Segmentos: []Segmento{{Inicio: 0, Bytes: append([]byte(nil), rom...)}}}
	origImg := &MemoryImage{Segmentos: []Segmento{{Inicio: 0, Bytes: append([]byte(nil), rom...)}}}
	ecu := &Ecu{
		Nombre: "MED17_LuaTest",
		Caracteristicas: []Characteristic{
			{Nombre: "LDRXN", TipoASAP2: "MAP", Address: &mapAddr, Format: FormatUWord, ByteOrder: "MSB_FIRST", Dims: []int{8, 8}, Unit: "%"},
		},
	}
	proj := &ProyectoBinols{
		Name:          "LuaTestProj",
		FormatVersion: BProjFormatVersion,
		OrigBytes:     append([]byte(nil), rom...),
		Versions:      []ProyectoVersion{{ID: "v0", Name: "Original"}},
	}
	ts := LoadLuaTrustStore(filepath.Join(t.TempDir(), "lua_trusted.json"))
	ne := NewBootstrappedNeuralEngine()
	dl := GenerateDemoDatalog(true)

	env := &LuaScriptEnv{
		Project:      proj,
		Ecu:          ecu,
		Img:          img,
		OrigImg:      origImg,
		Perfil:       PerfilECU{Familia: "Bosch MED17"},
		ActiveMapIdx: 0,
		Datalog:      dl,
		Neural:       ne,
		LangCode:     "es",
		TrustStore:   ts,
	}

	script := `
local sum = 0
for i = 1, 10 do
    sum = sum + i
end
assert(sum == 55, "for loop math failed")
assert(eLoHi == 3 and eZweidim == 2, "WinOLS constants missing")

projectSetProperty(ePrjPropAuthor, "pucho")
assert(projectGetProperty(ePrjPropAuthor) == "pucho")

local before = windowGetMapCell(0, 0, 0)
assert(before == 1000)
windowSetMapCell(0, 0, 0, 1250)
local after = windowGetMapCell(0, 0, 0)
assert(after == 1250)

projectAddCommentAt(0x1000, "LDRXN Boost Limit")
assert(projectGetCommentAt(0x1000) == "LDRXN Boost Limit")

local tr = damosTranslate("KFMIOP", "es")
LogInfo("Translated: " .. tr)
local pulls = datalogPullCount()
assert(pulls >= 2)
local cls, conf = neuralPredictMap(0)
LogInfo("Neural: " .. cls .. " " .. conf)
return after, tr
`
	rep := RunWinOLSLuaScript(context.Background(), script, env, DefaultLuaSandboxConfig())
	if !rep.Success {
		t.Fatalf("Lua script failed: %s", rep.ErrorMsg)
	}
	if !rep.SnapshotCreated || len(proj.Versions) < 2 {
		t.Fatalf("expected automatic pre-write .bproj v2 snapshot, got created=%v versions=%d", rep.SnapshotCreated, len(proj.Versions))
	}
	if rep.BytesWritten != 2 || len(rep.ReturnValues) < 2 || rep.ReturnValues[0] != "1250" {
		t.Fatalf("unexpected Lua exec report: %+v", rep)
	}

	// 3. Verificar Rollback atómico 1-clic
	restored := RollbackLuaExecReport(img, rep)
	if restored != 2 {
		t.Fatalf("expected 2 bytes rolled back, got %d", restored)
	}
	rawCheck, _ := img.Read(0x1000, 2)
	if binary.LittleEndian.Uint16(rawCheck) != 1000 {
		t.Fatalf("rollback did not restore original cell value 1000")
	}

	// 4. Verificar SHA-256 Trust Store (Trust + Untrust)
	if ts.IsTrusted(rep.ScriptSHA256) {
		t.Fatal("script should not be trusted before user approval")
	}
	if err := ts.Trust(rep.ScriptSHA256, "test"); err != nil || !ts.IsTrusted(rep.ScriptSHA256) {
		t.Fatalf("TrustStore failed: %v", err)
	}
	if err := ts.Untrust(rep.ScriptSHA256); err != nil || ts.IsTrusted(rep.ScriptSHA256) {
		t.Fatalf("TrustStore.Untrust failed: %v", err)
	}
	tsReload := LoadLuaTrustStore(ts.Path)
	if tsReload.IsTrusted(rep.ScriptSHA256) {
		t.Fatal("revoked SHA-256 should remain untrusted after reload")
	}

	// 4b. Verificar MapsMutated al crear/renombrar/borrar mapas desde Lua
	repMut := RunWinOLSLuaScript(context.Background(), `
local idx = windowCreateMap("LuaCustomMap", 0x1200, 4, 4)
assert(idx >= 1)
assert(windowDeleteMap(idx))
return idx
`, env, DefaultLuaSandboxConfig())
	if !repMut.Success || !repMut.MapsMutated {
		t.Fatalf("expected MapsMutated=true on create/delete map, got %+v", repMut)
	}

	// 5. Verificar Zero-Trust Sandbox: sin os/io, firewall HTTP deny-all, y corte anti-bucle infinito
	badHTTP := RunWinOLSLuaScript(context.Background(), `httpGet("https://evil.example.com")`, env, DefaultLuaSandboxConfig())
	if badHTTP.Success || !strings.Contains(badHTTP.ErrorMsg, "firewall") {
		t.Fatalf("expected HTTP firewall block, got: %+v", badHTTP)
	}
	noOS := RunWinOLSLuaScript(context.Background(), `return type(os), type(io)`, env, DefaultLuaSandboxConfig())
	if !noOS.Success || len(noOS.ReturnValues) != 2 || noOS.ReturnValues[0] != "nil" || noOS.ReturnValues[1] != "nil" {
		t.Fatalf("expected os and io to be nil in Zero-Trust sandbox, got: %+v", noOS)
	}
	cfgQuota := DefaultLuaSandboxConfig()
	cfgQuota.MaxSteps = 5000
	infLoop := RunWinOLSLuaScript(context.Background(), `while true do end`, env, cfgQuota)
	if infLoop.Success || !strings.Contains(infLoop.ErrorMsg, lua_vm.ErrStepQuota.Error()) {
		t.Fatalf("expected step quota error on infinite loop, got: %+v", infLoop)
	}

	// 5b. Verificar cancelación inmediata en <100 ms incluso durante Sleep(500)
	cCtx, cCancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(40 * time.Millisecond)
		cCancel()
	}()
	cRep := RunWinOLSLuaScript(cCtx, `while true do Sleep(500) end`, env, DefaultLuaSandboxConfig())
	if cRep.Success || cRep.DurationMs > 250 || !strings.Contains(cRep.ErrorMsg, lua_vm.ErrCancelled.Error()) {
		t.Fatalf("expected fast context cancellation during Sleep, got %+v", cRep)
	}
}

func TestCrossPlatformSurfaceBackendBGRA(t *testing.T) {
	be := ui.DefaultSurfaceBackend()
	if be == nil || be.BackendName() == "" {
		t.Fatal("DefaultSurfaceBackend returned nil/empty")
	}
	if err := be.Open("Binols Cross-Platform Test", 320, 200); err != nil {
		t.Fatalf("SurfaceBackend Open failed: %v", err)
	}
	fb := make([]uint32, 320*200)
	fb[0] = 0xFF38BDF8
	if err := be.PresentBGRA(320, 200, fb); err != nil {
		t.Fatalf("PresentBGRA failed: %v", err)
	}
	w, h := be.Size()
	if w != 320 || h != 200 {
		t.Fatalf("unexpected surface size %dx%d", w, h)
	}
	if err := be.Close(); err != nil {
		t.Fatalf("SurfaceBackend Close failed: %v", err)
	}
}
