// Optional Binols <-> Ghidra Bridge (100% pure Go, zero external dependencies).
// Generates a ready-to-run Ghidra Python sync script (Base Address + A9 register +
// My Maps labels + XREF exporter) and imports Ghidra XREF JSON reports back into
// Binols' map engine (Characteristic.GhidraXRefs / NotaOrigen).
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package binols

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// GhidraXRefEntry describe las referencias de código extraídas de Ghidra para una dirección de mapa/switch.
type GhidraXRefEntry struct {
	Address    string   `json:"address"`               // Dirección real en Ghidra (ej. "0x801EC667")
	Symbol     string   `json:"symbol,omitempty"`      // Etiqueta/nombre (ej. "_DPF_off")
	AccessType string   `json:"access_type,omitempty"` // Tipo inferido por instrucción (ej. "uint8 (ld.bu)", "uint16 (ld.hu)")
	Functions  []string `json:"functions,omitempty"`   // Funciones que referencian la dirección (ej. ["FUN_800576f4@80057734"])
	DisasmHint string   `json:"disasm_hint,omitempty"` // Instrucción representativa (ej. "ld.bu d15,[a15]#0x1")
}

// GhidraXRefReport es el formato JSON de intercambio entre Ghidra y el motor de mapas de Binols.
type GhidraXRefReport struct {
	Version    string            `json:"version"`
	BinaryName string            `json:"binary_name,omitempty"`
	Arch       string            `json:"arch,omitempty"`
	BaseAddr   string            `json:"base_addr,omitempty"`
	A9Addr     string            `json:"a9_addr,omitempty"`
	Entries    []GhidraXRefEntry `json:"entries"`
}

// FindGhidraHeadless localiza analyzeHeadless.bat si GHIDRA_INSTALL_DIR está definido en el sistema.
func FindGhidraHeadless() (string, bool) {
	dir := strings.TrimSpace(os.Getenv("GHIDRA_INSTALL_DIR"))
	if dir == "" {
		return "", false
	}
	cand := filepath.Join(dir, "support", "analyzeHeadless.bat")
	if st, err := os.Stat(cand); err == nil && !st.IsDir() {
		return cand, true
	}
	candSh := filepath.Join(dir, "support", "analyzeHeadless")
	if st, err := os.Stat(candSh); err == nil && !st.IsDir() {
		return candSh, true
	}
	return "", false
}

// ExportarScriptGhidra genera en outDir:
//  1. binols_ghidra_sync.py: script Ghidra (Jython) que aplica A9, etiqueta los mapas de Binols y exporta XREFs a JSON.
//  2. binols_ghidra_meta.json: metadatos de sesión (base_addr, a9_addr, etiquetas) para trazabilidad.
func ExportarScriptGhidra(binPath string, ecu *Ecu, pt PointerTableInfo, displayOffset uint64, outDir string) (scriptPath, metaPath string, err error) {
	if outDir == "" {
		outDir = filepath.Dir(binPath)
		if outDir == "" || outDir == "." {
			outDir = "."
		}
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return "", "", err
	}

	effBase := displayOffset
	if effBase == 0 && pt.Found && pt.BaseAddr != 0 {
		effBase = pt.BaseAddr
	}
	a9Addr := uint64(0)
	if pt.Found {
		a9Addr = pt.TableRealAddr
		if effBase != 0 && pt.BaseAddr == 0 {
			a9Addr = effBase + pt.TableFileOffset
		}
	}

	type labelSpec struct {
		Addr uint64 `json:"addr"`
		Hex  string `json:"hex"`
		Name string `json:"name"`
	}
	var labels []labelSpec
	if ecu != nil {
		for _, c := range ecu.Caracteristicas {
			if c.Address == nil {
				continue
			}
			// Incluir mapas definidos/marcados y hasta 256 potenciales principales
			if c.EsPotencial && !c.Marcado && len(labels) >= 256 {
				continue
			}
			realAddr := *c.Address
			if effBase != 0 && realAddr < effBase {
				realAddr += effBase
			}
			cleanName := sanitizarEtiquetaGhidra(c.Nombre)
			labels = append(labels, labelSpec{
				Addr: realAddr,
				Hex:  fmt.Sprintf("0x%08X", realAddr),
				Name: cleanName,
			})
		}
	}

	metaObj := map[string]any{
		"tool":           "Binols 7.2.2",
		"binary":         filepath.Base(binPath),
		"arch":           pt.Arch,
		"base_addr":      fmt.Sprintf("0x%08X", effBase),
		"a9_addr":        fmt.Sprintf("0x%08X", a9Addr),
		"pointer_count":  pt.EntryCount,
		"exported_maps":  len(labels),
		"labels":         labels,
	}
	metaBytes, err := json.MarshalIndent(metaObj, "", "  ")
	if err != nil {
		return "", "", err
	}
	metaPath = filepath.Join(outDir, "binols_ghidra_meta.json")
	if err := os.WriteFile(metaPath, metaBytes, 0o644); err != nil {
		return "", "", err
	}

	outJSON := filepath.Join(outDir, "binols_ghidra_xrefs.json")
	var sb strings.Builder
	sb.WriteString("# Binols 7.2.2 <-> Ghidra Sync Script (Jython / Ghidra Script Manager / analyzeHeadless)\n")
	sb.WriteString("#@category Binols\n")
	sb.WriteString("import json\n")
	sb.WriteString("from java.math import BigInteger\n")
	sb.WriteString("from ghidra.program.model.symbol import SourceType\n\n")
	sb.WriteString(fmt.Sprintf("BASE_ADDR = 0x%08X\n", effBase))
	sb.WriteString(fmt.Sprintf("A9_ADDR = 0x%08X\n", a9Addr))
	sb.WriteString(fmt.Sprintf("OUT_JSON = %q\n\n", filepath.ToSlash(outJSON)))
	sb.WriteString("LABELS = [\n")
	for _, lb := range labels {
		sb.WriteString(fmt.Sprintf("    (0x%08X, %q),\n", lb.Addr, lb.Name))
	}
	sb.WriteString("]\n\n")
	sb.WriteString(`def run():
    prog = currentProgram
    if prog is None:
        print("[Binols] No active program in Ghidra.")
        return
    addr_space = prog.getAddressFactory().getDefaultAddressSpace()
    if A9_ADDR != 0:
        reg = prog.getRegister("a9")
        if reg is not None:
            ctx = prog.getProgramContext()
            min_a = prog.getMinAddress()
            max_a = prog.getMaxAddress()
            ctx.setValue(reg, min_a, max_a, BigInteger.valueOf(A9_ADDR))
            print("[Binols] Applied register A9 = 0x%08X across program." % A9_ADDR)

    sym_tbl = prog.getSymbolTable()
    ref_mgr = prog.getReferenceManager()
    func_mgr = prog.getFunctionManager()
    listing = prog.getListing()
    entries = []

    for (raw_addr, name) in LABELS:
        a = addr_space.getAddress(raw_addr)
        try:
            sym_tbl.createLabel(a, name, SourceType.USER_DEFINED)
        except Exception:
            pass
        refs = ref_mgr.getReferencesTo(a)
        funcs = []
        hint = ""
        access = ""
        for r in refs:
            from_a = r.getFromAddress()
            fn = func_mgr.getFunctionContaining(from_a)
            fn_name = fn.getName() if fn is not None else "CODE"
            funcs.append("%s@%s" % (fn_name, from_a.toString()))
            if not hint:
                cu = listing.getCodeUnitAt(from_a)
                if cu is not None:
                    hint = cu.toString()
                    mnem = cu.getMnemonicString().lower()
                    if "ld.bu" in mnem:
                        access = "uint8 (ld.bu)"
                    elif "ld.b" in mnem:
                        access = "int8 (ld.b)"
                    elif "ld.hu" in mnem:
                        access = "uint16 (ld.hu)"
                    elif "ld.h" in mnem:
                        access = "int16 (ld.h)"
                    elif "ld.w" in mnem or "ld.a" in mnem:
                        access = "uint32/ptr (" + mnem + ")"
                    else:
                        access = mnem
        entries.append({
            "address": "0x%08X" % raw_addr,
            "symbol": name,
            "access_type": access,
            "functions": funcs,
            "disasm_hint": hint,
        })

    report = {
        "version": "1.0",
        "binary_name": prog.getName(),
        "base_addr": "0x%08X" % BASE_ADDR,
        "a9_addr": "0x%08X" % A9_ADDR,
        "entries": entries,
    }
    with open(OUT_JSON, "w") as f:
        json.dump(report, f, indent=2)
    print("[Binols] Exported %d map XREF entries to %s" % (len(entries), OUT_JSON))

run()
`)

	scriptPath = filepath.Join(outDir, "binols_ghidra_sync.py")
	if err := os.WriteFile(scriptPath, []byte(sb.String()), 0o644); err != nil {
		return "", metaPath, err
	}
	return scriptPath, metaPath, nil
}

// ImportarGhidraXRefsJSON importa un reporte JSON generado por binols_ghidra_sync.py
// y enriquece los mapas de ecu con sus XREFs reales, tipo de acceso y pista de ensamblador.
func ImportarGhidraXRefsJSON(jsonBytes []byte, ecu *Ecu, displayOffset uint64) (matched int, report GhidraXRefReport, err error) {
	if err := json.Unmarshal(jsonBytes, &report); err != nil {
		return 0, GhidraXRefReport{}, fmt.Errorf("invalid Ghidra XREF JSON: %w", err)
	}
	if ecu == nil {
		return 0, report, nil
	}
	repBase, _ := parseHexAddr(report.BaseAddr)
	if repBase == 0 {
		repBase = displayOffset
	}

	// Indexar características por dirección exacta y por dirección + repBase
	byAddr := make(map[uint64]int, len(ecu.Caracteristicas)*2)
	for i := range ecu.Caracteristicas {
		if ecu.Caracteristicas[i].Address == nil {
			continue
		}
		a := *ecu.Caracteristicas[i].Address
		byAddr[a] = i
		if repBase != 0 && a < repBase {
			byAddr[a+repBase] = i
		}
	}

	for _, e := range report.Entries {
		addr, ok := parseHexAddr(e.Address)
		if !ok {
			continue
		}
		idx, found := byAddr[addr]
		if !found && repBase != 0 && addr >= repBase {
			idx, found = byAddr[addr-repBase]
		}
		if !found {
			continue
		}
		c := &ecu.Caracteristicas[idx]
		c.GhidraXRefs = append([]string(nil), e.Functions...)
		var parts []string
		if len(e.Functions) > 0 {
			parts = append(parts, fmt.Sprintf("XREF[%d]: %s", len(e.Functions), e.Functions[0]))
		}
		if e.AccessType != "" {
			parts = append(parts, e.AccessType)
		}
		if e.DisasmHint != "" {
			parts = append(parts, e.DisasmHint)
		}
		if len(parts) > 0 {
			c.NotaOrigen = "[Ghidra] " + strings.Join(parts, " | ")
		}
		matched++
	}
	return matched, report, nil
}

func parseHexAddr(s string) (uint64, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, false
	}
	s = strings.TrimPrefix(strings.TrimPrefix(s, "0x"), "0X")
	v, err := strconv.ParseUint(s, 16, 64)
	if err != nil {
		return 0, false
	}
	return v, true
}

func sanitizarEtiquetaGhidra(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return "BINOLS_MAP"
	}
	var sb strings.Builder
	for i, r := range name {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' {
			if i == 0 && r >= '0' && r <= '9' {
				sb.WriteByte('_')
			}
			sb.WriteRune(r)
		} else {
			sb.WriteByte('_')
		}
	}
	out := sb.String()
	if len(out) > 64 {
		out = out[:64]
	}
	return out
}
