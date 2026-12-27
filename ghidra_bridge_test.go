package binols

import (
	"os"
	"strings"
	"testing"
)

func TestGhidraBridgeExportAndImport(t *testing.T) {
	raw := buildSyntheticTriCoreBin()
	pt := DetectarTablaPunteros(raw)
	addr := uint64(0x1EC667)
	ecu := &Ecu{
		Nombre: "EDC17CP14",
		Caracteristicas: []Characteristic{
			{
				Nombre:  "_DPF_off",
				Address: &addr,
				Format:  FormatUByte,
				Dims:    []int{1, 2},
			},
		},
	}

	tmpDir := t.TempDir()
	scriptPath, metaPath, err := ExportarScriptGhidra("EDC17CP14.bin", ecu, pt, 0x80000000, tmpDir)
	if err != nil {
		t.Fatalf("ExportarScriptGhidra failed: %v", err)
	}
	scriptBytes, err := os.ReadFile(scriptPath)
	if err != nil {
		t.Fatalf("reading generated script: %v", err)
	}
	script := string(scriptBytes)
	if !strings.Contains(script, "BASE_ADDR = 0x80000000") || !strings.Contains(script, "A9_ADDR = 0x80008000") || !strings.Contains(script, "0x801EC667") {
		t.Fatalf("generated Ghidra script missing expected Base/A9/label:\n%s", script)
	}
	if _, err := os.Stat(metaPath); err != nil {
		t.Fatalf("meta json not created: %v", err)
	}

	// Simulate Ghidra XREF JSON report returned from Ghidra
	sampleJSON := []byte(`{
		"version": "1.0",
		"binary_name": "EDC17CP14.bin",
		"base_addr": "0x80000000",
		"a9_addr": "0x80008000",
		"entries": [
			{
				"address": "0x801EC667",
				"symbol": "_DPF_off",
				"access_type": "uint8 (ld.bu)",
				"functions": ["FUN_800576f4@80057734"],
				"disasm_hint": "ld.bu d15,[a15]#0x1"
			}
		]
	}`)
	matched, rep, err := ImportarGhidraXRefsJSON(sampleJSON, ecu, 0x80000000)
	if err != nil {
		t.Fatalf("ImportarGhidraXRefsJSON failed: %v", err)
	}
	if matched != 1 || len(rep.Entries) != 1 {
		t.Fatalf("expected 1 matched entry, got matched=%d len=%d", matched, len(rep.Entries))
	}
	c := ecu.Caracteristicas[0]
	if len(c.GhidraXRefs) != 1 || c.GhidraXRefs[0] != "FUN_800576f4@80057734" {
		t.Fatalf("unexpected GhidraXRefs: %+v", c.GhidraXRefs)
	}
	if !strings.Contains(c.NotaOrigen, "[Ghidra]") || !strings.Contains(c.NotaOrigen, "uint8 (ld.bu)") {
		t.Fatalf("unexpected NotaOrigen: %q", c.NotaOrigen)
	}
}
