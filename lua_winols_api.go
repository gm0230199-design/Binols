// Pure-Go WinOLS-Compatible Lua 5.4 Scripting API (108+ functions) & Zero-Trust Sandbox (N6)
// for Binols 7.2.2:
//   - Full WinOLS constants (ePrjProp*, eByte/eLoHi/eHiLo/eFloat*, eZweidim/eEindim, eMapProp*)
//   - 108 registered WinOLS + Binols ECU/Neural/DTC/Datalog/Consensus functions
//   - SHA-256 script fingerprinting & persistent trust store (%APPDATA%\Binols\lua_trusted.json)
//   - Zero OS/file/exec escape surface + strict host-allowlist HTTP firewall (default deny-all)
//   - Automatic .bproj v2 snapshot + atomic byte backup before first write (1-click Undo)
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package binols

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"hash/crc32"
	"io"
	"math"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"binols/lua_vm"
)

// LuaSandboxConfig controla los guardarraíles Zero-Trust de ejecución de un script Lua.
type LuaSandboxConfig struct {
	MaxSteps         int
	Timeout          time.Duration
	AllowWrites      bool
	AutoSnapshot     bool
	AllowedHTTPHosts []string // vacío = bloqueo total de red (default seguro)
	OnMessageBox     func(title, body string)
	OnLog            func(level, msg string)
	OnProgress       func(pct int, msg string)
}

// DefaultLuaSandboxConfig devuelve la configuración Zero-Trust recomendada.
func DefaultLuaSandboxConfig() LuaSandboxConfig {
	return LuaSandboxConfig{
		MaxSteps:     2_000_000,
		Timeout:      15 * time.Second,
		AllowWrites:  true,
		AutoSnapshot: true,
	}
}

// LuaScriptEnv conecta el sandbox Lua al estado vivo de Binols 7.2.2.
type LuaScriptEnv struct {
	Project      *ProyectoBinols
	Ecu          *Ecu
	Img          *MemoryImage
	OrigImg      *MemoryImage
	Perfil       PerfilECU
	ActiveMapIdx int
	Datalog      *Datalog
	Neural       *NeuralEngine
	Consensus    *ConsensusMineReport
	LangCode     string
	DAMOSCache   *DAMOSTranslationCache
	TrustStore   *LuaTrustStore
}

// LuaExecReport resume la ejecución sandboxed y permite rollback atómico de cada byte escrito.
type LuaExecReport struct {
	ScriptSHA256    string         `json:"script_sha256"`
	Success         bool           `json:"success"`
	ErrorMsg        string         `json:"error_msg,omitempty"`
	StepsExecuted   int            `json:"steps_executed"`
	DurationMs      int64          `json:"duration_ms"`
	BytesWritten    int            `json:"bytes_written"`
	SnapshotCreated bool           `json:"snapshot_created"`
	SnapshotName    string         `json:"snapshot_name,omitempty"`
	Logs            []string       `json:"logs,omitempty"`
	Messages        []string       `json:"messages,omitempty"`
	ReturnValues    []string       `json:"return_values,omitempty"`
	MapsMutated     bool           `json:"maps_mutated,omitempty"`
	ByteBackups     []AIByteBackup `json:"-"`
}

// LuaTrustStore persiste las huellas SHA-256 de scripts en los que el usuario confió explícitamente.
type LuaTrustStore struct {
	Path    string            `json:"-"`
	Trusted map[string]string `json:"trusted"` // sha256 -> timestamp/label
}

// ComputeScriptSHA256 devuelve la huella SHA-256 hexadecimal normalizada de un script Lua.
func ComputeScriptSHA256(src string) string {
	norm := strings.ReplaceAll(src, "\r\n", "\n")
	sum := sha256.Sum256([]byte(norm))
	return hex.EncodeToString(sum[:])
}

// LoadLuaTrustStore carga la lista de scripts confiados desde disco.
func LoadLuaTrustStore(customPath string) *LuaTrustStore {
	p := customPath
	if p == "" {
		if dir, err := os.UserConfigDir(); err == nil && dir != "" {
			p = filepath.Join(dir, "Binols", "lua_trusted.json")
		} else {
			p = "lua_trusted.json"
		}
	}
	st := &LuaTrustStore{Path: p, Trusted: map[string]string{}}
	if b, err := os.ReadFile(p); err == nil && len(b) > 0 {
		_ = json.Unmarshal(b, st)
		if st.Trusted == nil {
			st.Trusted = map[string]string{}
		}
	}
	return st
}

// IsTrusted comprueba si una huella SHA-256 ya fue aprobada permanentemente por el usuario.
func (ts *LuaTrustStore) IsTrusted(sha string) bool {
	if ts == nil || sha == "" {
		return false
	}
	_, ok := ts.Trusted[strings.ToLower(sha)]
	return ok
}

// Trust guarda una huella SHA-256 de forma atómica.
func (ts *LuaTrustStore) Trust(sha, label string) error {
	if ts == nil || sha == "" {
		return nil
	}
	ts.Trusted[strings.ToLower(sha)] = time.Now().UTC().Format(time.RFC3339) + " " + label
	if ts.Path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(ts.Path), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(ts, "", "  ")
	if err != nil {
		return err
	}
	tmp := ts.Path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return replaceFileAtomic(tmp, ts.Path)
}

// Untrust revoca una huella SHA-256 previamente confiada y persiste el cambio en disco.
func (ts *LuaTrustStore) Untrust(sha string) error {
	if ts == nil || sha == "" {
		return nil
	}
	delete(ts.Trusted, strings.ToLower(sha))
	if ts.Path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(ts.Path), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(ts, "", "  ")
	if err != nil {
		return err
	}
	tmp := ts.Path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return replaceFileAtomic(tmp, ts.Path)
}

// ListWinOLSLuaFunctions devuelve los nombres ordenados de las 108 funciones registradas en la API Lua.
func ListWinOLSLuaFunctions() []string {
	env := &LuaScriptEnv{}
	vm := lua_vm.NewVM(context.Background())
	rep := &LuaExecReport{}
	names := registerWinOLSAPI(vm, env, DefaultLuaSandboxConfig(), rep)
	sort.Strings(names)
	return names
}

// RunWinOLSLuaScript ejecuta un script Lua 5.4 dentro del sandbox Zero-Trust con 108 funciones WinOLS.
func RunWinOLSLuaScript(ctx context.Context, src string, env *LuaScriptEnv, cfg LuaSandboxConfig) LuaExecReport {
	t0 := time.Now()
	sha := ComputeScriptSHA256(src)
	rep := LuaExecReport{ScriptSHA256: sha}
	if env == nil {
		env = &LuaScriptEnv{}
	}
	if cfg.MaxSteps <= 0 {
		cfg.MaxSteps = lua_vm.DefaultMaxSteps
	}
	if cfg.Timeout <= 0 {
		cfg.Timeout = 15 * time.Second
	}
	if ctx == nil {
		ctx = context.Background()
	}
	runCtx, cancel := context.WithTimeout(ctx, cfg.Timeout)
	defer cancel()

	vm := lua_vm.NewVM(runCtx)
	vm.MaxSteps = cfg.MaxSteps
	vm.OnPrint = func(line string) {
		rep.Logs = append(rep.Logs, line)
		if cfg.OnLog != nil {
			cfg.OnLog("INFO", line)
		}
	}

	registerWinOLSConstants(vm)
	registerWinOLSAPI(vm, env, cfg, &rep)

	vals, err := vm.RunString(src)
	rep.StepsExecuted = vm.Steps
	rep.DurationMs = time.Since(t0).Milliseconds()
	if err != nil {
		rep.Success = false
		rep.ErrorMsg = err.Error()
		return rep
	}
	rep.Success = true
	for _, v := range vals {
		rep.ReturnValues = append(rep.ReturnValues, v.String())
	}
	return rep
}

// RollbackLuaExecReport revierte al 100 % todos los bytes escritos por una ejecución de script Lua.
func RollbackLuaExecReport(img *MemoryImage, rep LuaExecReport) int {
	if img == nil || len(rep.ByteBackups) == 0 {
		return 0
	}
	restored := 0
	for i := len(rep.ByteBackups) - 1; i >= 0; i-- {
		bk := rep.ByteBackups[i]
		if err := img.Write(bk.Addr, bk.OldBytes); err == nil {
			restored += len(bk.OldBytes)
		}
	}
	return restored
}

func registerWinOLSConstants(vm *lua_vm.VM) {
	consts := map[string]int64{
		// Project properties (ePrjProp*)
		"ePrjPropName":    1,
		"ePrjPropVehicle": 2,
		"ePrjPropMake":    3,
		"ePrjPropModel":   4,
		"ePrjPropEngine":  5,
		"ePrjPropECU":     6,
		"ePrjPropHW":      7,
		"ePrjPropSW":      8,
		"ePrjPropAuthor":  9,
		"ePrjPropNotes":   10,
		// Data formats (WinOLS standard)
		"eByte":       1,
		"eSByte":      2,
		"eLoHi":       3,
		"eHiLo":       4,
		"eSLoHi":      5,
		"eSHiLo":      6,
		"eLoHiLoHi":   7,
		"eHiLoHiLo":   8,
		"eFloatLoHi":  9,
		"eFloatHiLo":  10,
		// Map dimensions
		"eEindim":     1,
		"eZweidim":    2,
		// Map property keys
		"eMapPropName":   1,
		"eMapPropUnit":   2,
		"eMapPropRows":   3,
		"eMapPropCols":   4,
		"eMapPropAddr":   5,
		"eMapPropFactor": 6,
		"eMapPropOffset": 7,
		"eMapPropFormat": 8,
		"eMapPropSigned": 9,
		"eMapPropAxisX":  10,
		"eMapPropAxisY":  11,
	}
	for k, v := range consts {
		vm.SetGlobal(k, lua_vm.IntVal(v))
	}
}

func registerWinOLSAPI(vm *lua_vm.VM, env *LuaScriptEnv, cfg LuaSandboxConfig, rep *LuaExecReport) []string {
	var names []string
	reg := func(name string, fn lua_vm.GoFunc) {
		names = append(names, name)
		vm.RegisterFunc(name, fn)
	}

	ensureWriteAllowed := func() error {
		if !cfg.AllowWrites {
			return fmt.Errorf("sandbox: write operations are disabled in read-only mode")
		}
		if env.Img == nil {
			return fmt.Errorf("no binary image loaded")
		}
		// Auto-snapshot en .bproj v2 antes de la primera escritura del script
		if cfg.AutoSnapshot && !rep.SnapshotCreated && env.Project != nil && len(env.Img.Segmentos) > 0 {
			snapName := fmt.Sprintf("Pre-Lua_%s_%s", rep.ScriptSHA256[:8], time.Now().Format("150405"))
			env.Project.AgregarVersion(snapName, "Automatic pre-Lua script snapshot", env.Img.Segmentos[0].Bytes)
			rep.SnapshotCreated = true
			rep.SnapshotName = snapName
		}
		return nil
	}

	writeTracked := func(addr uint64, data []byte) error {
		if err := ensureWriteAllowed(); err != nil {
			return err
		}
		old, err := env.Img.Read(addr, len(data))
		if err != nil {
			return err
		}
		rep.ByteBackups = append(rep.ByteBackups, AIByteBackup{Addr: addr, OldBytes: append([]byte(nil), old...)})
		if err := env.Img.Write(addr, data); err != nil {
			return err
		}
		rep.BytesWritten += len(data)
		return nil
	}

	resolveMapIdx := func(args []lua_vm.Value, pos int) (*Characteristic, int) {
		if env.Ecu == nil || len(env.Ecu.Caracteristicas) == 0 {
			return nil, -1
		}
		if pos < len(args) {
			if args[pos].Kind == lua_vm.KindString {
				q := strings.TrimSpace(args[pos].Str)
				for i := range env.Ecu.Caracteristicas {
					if strings.EqualFold(env.Ecu.Caracteristicas[i].Nombre, q) {
						return &env.Ecu.Caracteristicas[i], i
					}
				}
			} else if args[pos].Kind == lua_vm.KindNumber {
				idx := int(args[pos].AsInt64())
				if idx >= 0 && idx < len(env.Ecu.Caracteristicas) {
					return &env.Ecu.Caracteristicas[idx], idx
				}
			}
		}
		if env.ActiveMapIdx >= 0 && env.ActiveMapIdx < len(env.Ecu.Caracteristicas) {
			return &env.Ecu.Caracteristicas[env.ActiveMapIdx], env.ActiveMapIdx
		}
		return &env.Ecu.Caracteristicas[0], 0
	}

	// ==================== 1. PROYECTO / MEMORIA (24) ====================
	reg("projectGetAt", func(_ *lua_vm.VM, a []lua_vm.Value) ([]lua_vm.Value, error) {
		if env.Img == nil || len(a) < 1 {
			return []lua_vm.Value{lua_vm.IntVal(0)}, nil
		}
		b, err := env.Img.Read(uint64(a[0].AsInt64()), 1)
		if err != nil || len(b) == 0 {
			return []lua_vm.Value{lua_vm.IntVal(0)}, nil
		}
		return []lua_vm.Value{lua_vm.IntVal(int64(b[0]))}, nil
	})
	reg("projectSetAt", func(_ *lua_vm.VM, a []lua_vm.Value) ([]lua_vm.Value, error) {
		if len(a) < 2 {
			return []lua_vm.Value{lua_vm.BoolVal(false)}, nil
		}
		err := writeTracked(uint64(a[0].AsInt64()), []byte{byte(a[1].AsInt64() & 0xFF)})
		return []lua_vm.Value{lua_vm.BoolVal(err == nil)}, err
	})
	reg("projectGetWordAt", func(_ *lua_vm.VM, a []lua_vm.Value) ([]lua_vm.Value, error) {
		if env.Img == nil || len(a) < 1 {
			return []lua_vm.Value{lua_vm.IntVal(0)}, nil
		}
		be := len(a) >= 2 && a[1].Truthy()
		b, err := env.Img.Read(uint64(a[0].AsInt64()), 2)
		if err != nil || len(b) < 2 {
			return []lua_vm.Value{lua_vm.IntVal(0)}, nil
		}
		if be {
			return []lua_vm.Value{lua_vm.IntVal(int64(binary.BigEndian.Uint16(b)))}, nil
		}
		return []lua_vm.Value{lua_vm.IntVal(int64(binary.LittleEndian.Uint16(b)))}, nil
	})
	reg("projectSetWordAt", func(_ *lua_vm.VM, a []lua_vm.Value) ([]lua_vm.Value, error) {
		if len(a) < 2 {
			return []lua_vm.Value{lua_vm.BoolVal(false)}, nil
		}
		be := len(a) >= 3 && a[2].Truthy()
		buf := make([]byte, 2)
		if be {
			binary.BigEndian.PutUint16(buf, uint16(a[1].AsInt64()))
		} else {
			binary.LittleEndian.PutUint16(buf, uint16(a[1].AsInt64()))
		}
		err := writeTracked(uint64(a[0].AsInt64()), buf)
		return []lua_vm.Value{lua_vm.BoolVal(err == nil)}, err
	})
	reg("projectGetDwordAt", func(_ *lua_vm.VM, a []lua_vm.Value) ([]lua_vm.Value, error) {
		if env.Img == nil || len(a) < 1 {
			return []lua_vm.Value{lua_vm.IntVal(0)}, nil
		}
		be := len(a) >= 2 && a[1].Truthy()
		b, err := env.Img.Read(uint64(a[0].AsInt64()), 4)
		if err != nil || len(b) < 4 {
			return []lua_vm.Value{lua_vm.IntVal(0)}, nil
		}
		if be {
			return []lua_vm.Value{lua_vm.IntVal(int64(binary.BigEndian.Uint32(b)))}, nil
		}
		return []lua_vm.Value{lua_vm.IntVal(int64(binary.LittleEndian.Uint32(b)))}, nil
	})
	reg("projectSetDwordAt", func(_ *lua_vm.VM, a []lua_vm.Value) ([]lua_vm.Value, error) {
		if len(a) < 2 {
			return []lua_vm.Value{lua_vm.BoolVal(false)}, nil
		}
		be := len(a) >= 3 && a[2].Truthy()
		buf := make([]byte, 4)
		if be {
			binary.BigEndian.PutUint32(buf, uint32(a[1].AsInt64()))
		} else {
			binary.LittleEndian.PutUint32(buf, uint32(a[1].AsInt64()))
		}
		err := writeTracked(uint64(a[0].AsInt64()), buf)
		return []lua_vm.Value{lua_vm.BoolVal(err == nil)}, err
	})
	reg("projectGetFloatAt", func(_ *lua_vm.VM, a []lua_vm.Value) ([]lua_vm.Value, error) {
		if env.Img == nil || len(a) < 1 {
			return []lua_vm.Value{lua_vm.NumVal(0)}, nil
		}
		be := len(a) >= 2 && a[1].Truthy()
		b, err := env.Img.Read(uint64(a[0].AsInt64()), 4)
		if err != nil || len(b) < 4 {
			return []lua_vm.Value{lua_vm.NumVal(0)}, nil
		}
		var u uint32
		if be {
			u = binary.BigEndian.Uint32(b)
		} else {
			u = binary.LittleEndian.Uint32(b)
		}
		return []lua_vm.Value{lua_vm.NumVal(float64(math.Float32frombits(u)))}, nil
	})
	reg("projectSetFloatAt", func(_ *lua_vm.VM, a []lua_vm.Value) ([]lua_vm.Value, error) {
		if len(a) < 2 {
			return []lua_vm.Value{lua_vm.BoolVal(false)}, nil
		}
		fv, _ := a[1].AsNumber()
		be := len(a) >= 3 && a[2].Truthy()
		buf := make([]byte, 4)
		u := math.Float32bits(float32(fv))
		if be {
			binary.BigEndian.PutUint32(buf, u)
		} else {
			binary.LittleEndian.PutUint32(buf, u)
		}
		err := writeTracked(uint64(a[0].AsInt64()), buf)
		return []lua_vm.Value{lua_vm.BoolVal(err == nil)}, err
	})
	reg("projectGetOrgAt", func(_ *lua_vm.VM, a []lua_vm.Value) ([]lua_vm.Value, error) {
		if env.OrigImg == nil || len(a) < 1 {
			return []lua_vm.Value{lua_vm.IntVal(0)}, nil
		}
		b, err := env.OrigImg.Read(uint64(a[0].AsInt64()), 1)
		if err != nil || len(b) == 0 {
			return []lua_vm.Value{lua_vm.IntVal(0)}, nil
		}
		return []lua_vm.Value{lua_vm.IntVal(int64(b[0]))}, nil
	})
	reg("projectGetOrgWordAt", func(_ *lua_vm.VM, a []lua_vm.Value) ([]lua_vm.Value, error) {
		if env.OrigImg == nil || len(a) < 1 {
			return []lua_vm.Value{lua_vm.IntVal(0)}, nil
		}
		be := len(a) >= 2 && a[1].Truthy()
		b, err := env.OrigImg.Read(uint64(a[0].AsInt64()), 2)
		if err != nil || len(b) < 2 {
			return []lua_vm.Value{lua_vm.IntVal(0)}, nil
		}
		if be {
			return []lua_vm.Value{lua_vm.IntVal(int64(binary.BigEndian.Uint16(b)))}, nil
		}
		return []lua_vm.Value{lua_vm.IntVal(int64(binary.LittleEndian.Uint16(b)))}, nil
	})
	reg("projectGetSize", func(_ *lua_vm.VM, _ []lua_vm.Value) ([]lua_vm.Value, error) {
		return []lua_vm.Value{lua_vm.IntVal(int64(romTotalLen(env.Img)))}, nil
	})
	reg("projectGetBaseAddr", func(_ *lua_vm.VM, _ []lua_vm.Value) ([]lua_vm.Value, error) {
		if env.Img != nil && len(env.Img.Segmentos) > 0 {
			return []lua_vm.Value{lua_vm.IntVal(int64(env.Img.Segmentos[0].Inicio))}, nil
		}
		return []lua_vm.Value{lua_vm.IntVal(0)}, nil
	})
	reg("projectGetProperty", func(_ *lua_vm.VM, a []lua_vm.Value) ([]lua_vm.Value, error) {
		if env.Project == nil || len(a) < 1 {
			return []lua_vm.Value{lua_vm.StrVal("")}, nil
		}
		switch a[0].AsInt64() {
		case 1:
			return []lua_vm.Value{lua_vm.StrVal(env.Project.Name)}, nil
		case 2:
			return []lua_vm.Value{lua_vm.StrVal(env.Project.Metadata.Vehicle)}, nil
		case 3:
			return []lua_vm.Value{lua_vm.StrVal(env.Project.Metadata.Brand)}, nil
		case 4:
			return []lua_vm.Value{lua_vm.StrVal(env.Project.Metadata.Model)}, nil
		case 5:
			return []lua_vm.Value{lua_vm.StrVal(env.Project.Metadata.Engine)}, nil
		case 6:
			return []lua_vm.Value{lua_vm.StrVal(env.Project.Metadata.EcuType)}, nil
		case 7:
			return []lua_vm.Value{lua_vm.StrVal(env.Project.Metadata.HWNumber)}, nil
		case 8:
			return []lua_vm.Value{lua_vm.StrVal(env.Project.Metadata.SWNumber)}, nil
		case 9:
			return []lua_vm.Value{lua_vm.StrVal(env.Project.Metadata.Author)}, nil
		case 10:
			return []lua_vm.Value{lua_vm.StrVal(env.Project.Metadata.Notes)}, nil
		}
		return []lua_vm.Value{lua_vm.StrVal("")}, nil
	})
	reg("projectSetProperty", func(_ *lua_vm.VM, a []lua_vm.Value) ([]lua_vm.Value, error) {
		if env.Project == nil || len(a) < 2 {
			return []lua_vm.Value{lua_vm.BoolVal(false)}, nil
		}
		val := a[1].String()
		switch a[0].AsInt64() {
		case 1:
			env.Project.Name = val
		case 2:
			env.Project.Metadata.Vehicle = val
		case 3:
			env.Project.Metadata.Brand = val
		case 4:
			env.Project.Metadata.Model = val
		case 5:
			env.Project.Metadata.Engine = val
		case 6:
			env.Project.Metadata.EcuType = val
		case 7:
			env.Project.Metadata.HWNumber = val
		case 8:
			env.Project.Metadata.SWNumber = val
		case 9:
			env.Project.Metadata.Author = val
		case 10:
			env.Project.Metadata.Notes = val
		}
		return []lua_vm.Value{lua_vm.BoolVal(true)}, nil
	})
	reg("projectGetName", func(_ *lua_vm.VM, _ []lua_vm.Value) ([]lua_vm.Value, error) {
		if env.Project != nil {
			return []lua_vm.Value{lua_vm.StrVal(env.Project.Name)}, nil
		}
		if env.Ecu != nil {
			return []lua_vm.Value{lua_vm.StrVal(env.Ecu.Nombre)}, nil
		}
		return []lua_vm.Value{lua_vm.StrVal("")}, nil
	})
	reg("projectGetSHA256", func(_ *lua_vm.VM, _ []lua_vm.Value) ([]lua_vm.Value, error) {
		if env.Img == nil || len(env.Img.Segmentos) == 0 {
			return []lua_vm.Value{lua_vm.StrVal("")}, nil
		}
		sum := sha256.Sum256(env.Img.Segmentos[0].Bytes)
		return []lua_vm.Value{lua_vm.StrVal(hex.EncodeToString(sum[:]))}, nil
	})
	reg("projectIsModified", func(_ *lua_vm.VM, _ []lua_vm.Value) ([]lua_vm.Value, error) {
		return []lua_vm.Value{lua_vm.BoolVal(countImgDiffs(env.OrigImg, env.Img) > 0)}, nil
	})
	reg("projectDiffCount", func(_ *lua_vm.VM, _ []lua_vm.Value) ([]lua_vm.Value, error) {
		return []lua_vm.Value{lua_vm.IntVal(int64(countImgDiffs(env.OrigImg, env.Img)))}, nil
	})
	reg("projectCreateSnapshot", func(_ *lua_vm.VM, a []lua_vm.Value) ([]lua_vm.Value, error) {
		if env.Project == nil || env.Img == nil || len(env.Img.Segmentos) == 0 {
			return []lua_vm.Value{lua_vm.BoolVal(false)}, nil
		}
		name := "LuaSnapshot"
		if len(a) > 0 && a[0].String() != "" {
			name = a[0].String()
		}
		env.Project.AgregarVersion(name, "Created by Lua script", env.Img.Segmentos[0].Bytes)
		rep.SnapshotCreated = true
		rep.SnapshotName = name
		return []lua_vm.Value{lua_vm.BoolVal(true)}, nil
	})
	reg("projectGetVersionCount", func(_ *lua_vm.VM, _ []lua_vm.Value) ([]lua_vm.Value, error) {
		if env.Project == nil {
			return []lua_vm.Value{lua_vm.IntVal(0)}, nil
		}
		return []lua_vm.Value{lua_vm.IntVal(int64(len(env.Project.Versions)))}, nil
	})
	reg("projectGetActiveVersion", func(_ *lua_vm.VM, _ []lua_vm.Value) ([]lua_vm.Value, error) {
		if env.Project == nil {
			return []lua_vm.Value{lua_vm.IntVal(0)}, nil
		}
		return []lua_vm.Value{lua_vm.IntVal(int64(env.Project.ActiveVersion))}, nil
	})
	reg("projectRestoreAt", func(_ *lua_vm.VM, a []lua_vm.Value) ([]lua_vm.Value, error) {
		if env.OrigImg == nil || len(a) < 1 {
			return []lua_vm.Value{lua_vm.BoolVal(false)}, nil
		}
		addr := uint64(a[0].AsInt64())
		b, err := env.OrigImg.Read(addr, 1)
		if err != nil {
			return []lua_vm.Value{lua_vm.BoolVal(false)}, nil
		}
		err = writeTracked(addr, b)
		return []lua_vm.Value{lua_vm.BoolVal(err == nil)}, err
	})
	reg("projectRestoreRange", func(_ *lua_vm.VM, a []lua_vm.Value) ([]lua_vm.Value, error) {
		if env.OrigImg == nil || len(a) < 2 {
			return []lua_vm.Value{lua_vm.BoolVal(false)}, nil
		}
		addr := uint64(a[0].AsInt64())
		n := int(a[1].AsInt64())
		if n <= 0 || n > 1024*1024 {
			return []lua_vm.Value{lua_vm.BoolVal(false)}, nil
		}
		b, err := env.OrigImg.Read(addr, n)
		if err != nil {
			return []lua_vm.Value{lua_vm.BoolVal(false)}, nil
		}
		err = writeTracked(addr, b)
		return []lua_vm.Value{lua_vm.BoolVal(err == nil)}, err
	})
	reg("projectFillRange", func(_ *lua_vm.VM, a []lua_vm.Value) ([]lua_vm.Value, error) {
		if len(a) < 3 {
			return []lua_vm.Value{lua_vm.BoolVal(false)}, nil
		}
		addr := uint64(a[0].AsInt64())
		n := int(a[1].AsInt64())
		val := byte(a[2].AsInt64() & 0xFF)
		if n <= 0 || n > 256*1024 {
			return []lua_vm.Value{lua_vm.BoolVal(false)}, nil
		}
		buf := bytes.Repeat([]byte{val}, n)
		err := writeTracked(addr, buf)
		return []lua_vm.Value{lua_vm.BoolVal(err == nil)}, err
	})

	// ==================== 2. BÚSQUEDA Y PATRONES (10) ====================
	reg("projectFindBytes", func(_ *lua_vm.VM, a []lua_vm.Value) ([]lua_vm.Value, error) {
		if env.Img == nil || len(env.Img.Segmentos) == 0 || len(a) < 1 {
			return []lua_vm.Value{lua_vm.IntVal(-1)}, nil
		}
		var needle []byte
		if a[0].Kind == lua_vm.KindTable && a[0].Tbl != nil {
			for _, v := range lua_vm.TableToGoSlice(a[0].Tbl) {
				needle = append(needle, byte(v.AsInt64()&0xFF))
			}
		} else {
			needle = parseHexStrBytes(a[0].String())
		}
		start := 0
		if len(a) >= 2 {
			start = int(a[1].AsInt64())
		}
		seg := env.Img.Segmentos[0]
		if len(needle) == 0 || start < 0 || start >= len(seg.Bytes) {
			return []lua_vm.Value{lua_vm.IntVal(-1)}, nil
		}
		idx := bytes.Index(seg.Bytes[start:], needle)
		if idx < 0 {
			return []lua_vm.Value{lua_vm.IntVal(-1)}, nil
		}
		return []lua_vm.Value{lua_vm.IntVal(int64(seg.Inicio) + int64(start+idx))}, nil
	})
	reg("projectFindHex", func(vm *lua_vm.VM, a []lua_vm.Value) ([]lua_vm.Value, error) {
		if env.Img == nil || len(env.Img.Segmentos) == 0 || len(a) < 1 {
			return []lua_vm.Value{lua_vm.IntVal(-1)}, nil
		}
		needle := parseHexStrBytes(a[0].String())
		start := 0
		if len(a) >= 2 {
			start = int(a[1].AsInt64())
		}
		seg := env.Img.Segmentos[0]
		if len(needle) == 0 || start < 0 || start >= len(seg.Bytes) {
			return []lua_vm.Value{lua_vm.IntVal(-1)}, nil
		}
		idx := bytes.Index(seg.Bytes[start:], needle)
		if idx < 0 {
			return []lua_vm.Value{lua_vm.IntVal(-1)}, nil
		}
		return []lua_vm.Value{lua_vm.IntVal(int64(seg.Inicio) + int64(start+idx))}, nil
	})
	reg("projectFindMask", func(_ *lua_vm.VM, a []lua_vm.Value) ([]lua_vm.Value, error) {
		// Patrón con comodines ??, ej. "12 ?? 34 56"
		if env.Img == nil || len(env.Img.Segmentos) == 0 || len(a) < 1 {
			return []lua_vm.Value{lua_vm.IntVal(-1)}, nil
		}
		toks := strings.Fields(a[0].String())
		pat := make([]byte, len(toks))
		mask := make([]byte, len(toks))
		for i, tk := range toks {
			if tk == "??" || tk == "?" {
				mask[i] = 0x00
			} else {
				v, _ := strconv.ParseUint(tk, 16, 8)
				pat[i] = byte(v)
				mask[i] = 0xFF
			}
		}
		start := 0
		if len(a) >= 2 {
			start = int(a[1].AsInt64())
		}
		seg := env.Img.Segmentos[0]
		for off := start; off+len(pat) <= len(seg.Bytes); off++ {
			if matchMaskedPattern(seg.Bytes, off, pat, mask) {
				return []lua_vm.Value{lua_vm.IntVal(int64(seg.Inicio) + int64(off))}, nil
			}
		}
		return []lua_vm.Value{lua_vm.IntVal(-1)}, nil
	})
	reg("projectFindString", func(_ *lua_vm.VM, a []lua_vm.Value) ([]lua_vm.Value, error) {
		if env.Img == nil || len(env.Img.Segmentos) == 0 || len(a) < 1 {
			return []lua_vm.Value{lua_vm.IntVal(-1)}, nil
		}
		seg := env.Img.Segmentos[0]
		idx := bytes.Index(seg.Bytes, []byte(a[0].String()))
		if idx < 0 {
			return []lua_vm.Value{lua_vm.IntVal(-1)}, nil
		}
		return []lua_vm.Value{lua_vm.IntVal(int64(seg.Inicio) + int64(idx))}, nil
	})
	reg("projectFindValue", func(_ *lua_vm.VM, a []lua_vm.Value) ([]lua_vm.Value, error) {
		if env.Img == nil || len(a) < 1 {
			return []lua_vm.Value{lua_vm.TableVal(lua_vm.NewTable())}, nil
		}
		target, _ := a[0].AsNumber()
		tol := 0.5
		if len(a) >= 2 {
			tol, _ = a[1].AsNumber()
		}
		hits := BuscarValoresNumericos(env.Img, env.Ecu, ValueSearchSpec{
			Format: FormatUWord, TargetPhys: target, Tolerance: tol, Factor: 1.0, MaxResults: 50,
		})
		t := lua_vm.NewTable()
		for i, h := range hits {
			t.Set(lua_vm.IntVal(int64(i+1)), lua_vm.IntVal(int64(h.Addr)))
		}
		return []lua_vm.Value{lua_vm.TableVal(t)}, nil
	})
	reg("projectCountBytes", func(_ *lua_vm.VM, a []lua_vm.Value) ([]lua_vm.Value, error) {
		if env.Img == nil || len(env.Img.Segmentos) == 0 || len(a) < 1 {
			return []lua_vm.Value{lua_vm.IntVal(0)}, nil
		}
		b := byte(a[0].AsInt64() & 0xFF)
		cnt := bytes.Count(env.Img.Segmentos[0].Bytes, []byte{b})
		return []lua_vm.Value{lua_vm.IntVal(int64(cnt))}, nil
	})
	reg("projectCompareRange", func(_ *lua_vm.VM, a []lua_vm.Value) ([]lua_vm.Value, error) {
		if env.Img == nil || env.OrigImg == nil || len(a) < 2 {
			return []lua_vm.Value{lua_vm.IntVal(0)}, nil
		}
		addr := uint64(a[0].AsInt64())
		n := int(a[1].AsInt64())
		b1, e1 := env.Img.Read(addr, n)
		b2, e2 := env.OrigImg.Read(addr, n)
		if e1 != nil || e2 != nil {
			return []lua_vm.Value{lua_vm.IntVal(0)}, nil
		}
		diffs := 0
		for i := 0; i < len(b1) && i < len(b2); i++ {
			if b1[i] != b2[i] {
				diffs++
			}
		}
		return []lua_vm.Value{lua_vm.IntVal(int64(diffs))}, nil
	})
	reg("projectCRC32", func(_ *lua_vm.VM, a []lua_vm.Value) ([]lua_vm.Value, error) {
		if env.Img == nil || len(env.Img.Segmentos) == 0 {
			return []lua_vm.Value{lua_vm.IntVal(0)}, nil
		}
		buf := env.Img.Segmentos[0].Bytes
		if len(a) >= 2 {
			b, err := env.Img.Read(uint64(a[0].AsInt64()), int(a[1].AsInt64()))
			if err == nil {
				buf = b
			}
		}
		return []lua_vm.Value{lua_vm.IntVal(int64(crc32.ChecksumIEEE(buf)))}, nil
	})
	reg("projectChecksum8", func(_ *lua_vm.VM, a []lua_vm.Value) ([]lua_vm.Value, error) {
		if env.Img == nil || len(env.Img.Segmentos) == 0 {
			return []lua_vm.Value{lua_vm.IntVal(0)}, nil
		}
		buf := env.Img.Segmentos[0].Bytes
		if len(a) >= 2 {
			if b, err := env.Img.Read(uint64(a[0].AsInt64()), int(a[1].AsInt64())); err == nil {
				buf = b
			}
		}
		var s uint32
		for _, x := range buf {
			s += uint32(x)
		}
		return []lua_vm.Value{lua_vm.IntVal(int64(s))}, nil
	})
	reg("projectChecksum16", func(_ *lua_vm.VM, a []lua_vm.Value) ([]lua_vm.Value, error) {
		if env.Img == nil || len(env.Img.Segmentos) == 0 {
			return []lua_vm.Value{lua_vm.IntVal(0)}, nil
		}
		buf := env.Img.Segmentos[0].Bytes
		if len(a) >= 2 {
			if b, err := env.Img.Read(uint64(a[0].AsInt64()), int(a[1].AsInt64())); err == nil {
				buf = b
			}
		}
		var s uint32
		for i := 0; i+1 < len(buf); i += 2 {
			s += uint32(binary.LittleEndian.Uint16(buf[i : i+2]))
		}
		return []lua_vm.Value{lua_vm.IntVal(int64(s))}, nil
	})

	// ==================== 3. MAPAS & PROPIEDADES (24) ====================
	reg("windowGetMapCount", func(_ *lua_vm.VM, _ []lua_vm.Value) ([]lua_vm.Value, error) {
		if env.Ecu == nil {
			return []lua_vm.Value{lua_vm.IntVal(0)}, nil
		}
		return []lua_vm.Value{lua_vm.IntVal(int64(len(env.Ecu.Caracteristicas)))}, nil
	})
	reg("windowGetActiveMap", func(_ *lua_vm.VM, _ []lua_vm.Value) ([]lua_vm.Value, error) {
		return []lua_vm.Value{lua_vm.IntVal(int64(env.ActiveMapIdx))}, nil
	})
	reg("windowSelectMap", func(_ *lua_vm.VM, a []lua_vm.Value) ([]lua_vm.Value, error) {
		_, idx := resolveMapIdx(a, 0)
		if idx < 0 {
			return []lua_vm.Value{lua_vm.BoolVal(false)}, nil
		}
		env.ActiveMapIdx = idx
		return []lua_vm.Value{lua_vm.BoolVal(true)}, nil
	})
	reg("windowFindMap", func(_ *lua_vm.VM, a []lua_vm.Value) ([]lua_vm.Value, error) {
		if env.Ecu == nil || len(a) < 1 {
			return []lua_vm.Value{lua_vm.IntVal(-1)}, nil
		}
		q := strings.ToLower(a[0].String())
		for i, c := range env.Ecu.Caracteristicas {
			if strings.Contains(strings.ToLower(c.Nombre), q) {
				return []lua_vm.Value{lua_vm.IntVal(int64(i))}, nil
			}
		}
		return []lua_vm.Value{lua_vm.IntVal(-1)}, nil
	})
	reg("windowGetMapName", func(_ *lua_vm.VM, a []lua_vm.Value) ([]lua_vm.Value, error) {
		ch, _ := resolveMapIdx(a, 0)
		if ch == nil {
			return []lua_vm.Value{lua_vm.StrVal("")}, nil
		}
		return []lua_vm.Value{lua_vm.StrVal(ch.Nombre)}, nil
	})
	reg("windowGetMapAddr", func(_ *lua_vm.VM, a []lua_vm.Value) ([]lua_vm.Value, error) {
		ch, _ := resolveMapIdx(a, 0)
		if ch == nil || ch.Address == nil {
			return []lua_vm.Value{lua_vm.IntVal(0)}, nil
		}
		return []lua_vm.Value{lua_vm.IntVal(int64(*ch.Address))}, nil
	})
	reg("windowGetMapRows", func(_ *lua_vm.VM, a []lua_vm.Value) ([]lua_vm.Value, error) {
		ch, _ := resolveMapIdx(a, 0)
		if ch == nil {
			return []lua_vm.Value{lua_vm.IntVal(0)}, nil
		}
		r, _ := mapDimsForTelemetry(*ch)
		return []lua_vm.Value{lua_vm.IntVal(int64(r))}, nil
	})
	reg("windowGetMapCols", func(_ *lua_vm.VM, a []lua_vm.Value) ([]lua_vm.Value, error) {
		ch, _ := resolveMapIdx(a, 0)
		if ch == nil {
			return []lua_vm.Value{lua_vm.IntVal(0)}, nil
		}
		_, c := mapDimsForTelemetry(*ch)
		return []lua_vm.Value{lua_vm.IntVal(int64(c))}, nil
	})
	reg("windowGetMapProperties", func(_ *lua_vm.VM, a []lua_vm.Value) ([]lua_vm.Value, error) {
		ch, _ := resolveMapIdx(a, 0)
		t := lua_vm.NewTable()
		if ch != nil {
			r, c := mapDimsForTelemetry(*ch)
			addr := uint64(0)
			if ch.Address != nil {
				addr = *ch.Address
			}
			t.Set(lua_vm.StrVal("name"), lua_vm.StrVal(ch.Nombre))
			t.Set(lua_vm.StrVal("unit"), lua_vm.StrVal(ch.Unit))
			t.Set(lua_vm.StrVal("rows"), lua_vm.IntVal(int64(r)))
			t.Set(lua_vm.StrVal("cols"), lua_vm.IntVal(int64(c)))
			t.Set(lua_vm.StrVal("addr"), lua_vm.IntVal(int64(addr)))
			t.Set(lua_vm.StrVal("axis_x"), lua_vm.StrVal(ch.AxisXName))
			t.Set(lua_vm.StrVal("axis_y"), lua_vm.StrVal(ch.AxisYName))
		}
		return []lua_vm.Value{lua_vm.TableVal(t)}, nil
	})
	reg("windowSetMapProperties", func(_ *lua_vm.VM, a []lua_vm.Value) ([]lua_vm.Value, error) {
		ch, _ := resolveMapIdx(a, 0)
		if ch == nil || len(a) < 2 || a[1].Kind != lua_vm.KindTable {
			return []lua_vm.Value{lua_vm.BoolVal(false)}, nil
		}
		t := a[1].Tbl
		if v := t.Get(lua_vm.StrVal("name")); v.Kind == lua_vm.KindString && v.Str != "" {
			ch.Nombre = v.Str
		}
		if v := t.Get(lua_vm.StrVal("unit")); v.Kind == lua_vm.KindString {
			ch.Unit = v.Str
		}
		if v := t.Get(lua_vm.StrVal("axis_x")); v.Kind == lua_vm.KindString {
			ch.AxisXName = v.Str
		}
		if v := t.Get(lua_vm.StrVal("axis_y")); v.Kind == lua_vm.KindString {
			ch.AxisYName = v.Str
		}
		rep.MapsMutated = true
		return []lua_vm.Value{lua_vm.BoolVal(true)}, nil
	})
	reg("windowGetMapCell", func(_ *lua_vm.VM, a []lua_vm.Value) ([]lua_vm.Value, error) {
		ch, _ := resolveMapIdx(a, 0)
		if ch == nil || ch.Address == nil || env.Img == nil || len(a) < 3 {
			return []lua_vm.Value{lua_vm.NumVal(0)}, nil
		}
		row, col := int(a[1].AsInt64()), int(a[2].AsInt64())
		_, cols := mapDimsForTelemetry(*ch)
		nb := ch.Format.Tamano()
		if nb <= 0 {
			nb = 2
		}
		be := !strings.EqualFold(ch.ByteOrder, "MSB_FIRST") && ch.ByteOrder != ""
		raw, err := env.Img.Read(*ch.Address+uint64((row*cols+col)*nb), nb)
		if err != nil {
			return []lua_vm.Value{lua_vm.NumVal(0)}, nil
		}
		return []lua_vm.Value{lua_vm.NumVal(leerCeldaRapida(raw, ch.Format, be))}, nil
	})
	reg("windowSetMapCell", func(_ *lua_vm.VM, a []lua_vm.Value) ([]lua_vm.Value, error) {
		ch, _ := resolveMapIdx(a, 0)
		if ch == nil || ch.Address == nil || len(a) < 4 {
			return []lua_vm.Value{lua_vm.BoolVal(false)}, nil
		}
		row, col := int(a[1].AsInt64()), int(a[2].AsInt64())
		val, _ := a[3].AsNumber()
		_, cols := mapDimsForTelemetry(*ch)
		nb := ch.Format.Tamano()
		if nb <= 0 {
			nb = 2
		}
		be := !strings.EqualFold(ch.ByteOrder, "MSB_FIRST") && ch.ByteOrder != ""
		addr := *ch.Address + uint64((row*cols+col)*nb)
		err := writeTracked(addr, encodeCellQuick(val, ch.Format, be))
		return []lua_vm.Value{lua_vm.BoolVal(err == nil)}, err
	})
	reg("windowGetMapCellPhys", func(_ *lua_vm.VM, a []lua_vm.Value) ([]lua_vm.Value, error) {
		ch, _ := resolveMapIdx(a, 0)
		if ch == nil || ch.Address == nil || env.Img == nil || len(a) < 3 {
			return []lua_vm.Value{lua_vm.NumVal(0)}, nil
		}
		row, col := int(a[1].AsInt64()), int(a[2].AsInt64())
		_, cols := mapDimsForTelemetry(*ch)
		nb := ch.Format.Tamano()
		if nb <= 0 {
			nb = 2
		}
		be := !strings.EqualFold(ch.ByteOrder, "MSB_FIRST") && ch.ByteOrder != ""
		raw, err := env.Img.Read(*ch.Address+uint64((row*cols+col)*nb), nb)
		if err != nil {
			return []lua_vm.Value{lua_vm.NumVal(0)}, nil
		}
		v := leerCeldaRapida(raw, ch.Format, be)
		if env.Ecu != nil && ch.Conversion != "" {
			if cm, ok := env.Ecu.CompuMethods[ch.Conversion]; ok && cm.TieneLinear {
				v = v*cm.CoeffsLinear[0] + cm.CoeffsLinear[1]
			}
		}
		return []lua_vm.Value{lua_vm.NumVal(v)}, nil
	})
	reg("windowSetMapCellPhys", func(_ *lua_vm.VM, a []lua_vm.Value) ([]lua_vm.Value, error) {
		ch, _ := resolveMapIdx(a, 0)
		if ch == nil || ch.Address == nil || len(a) < 4 {
			return []lua_vm.Value{lua_vm.BoolVal(false)}, nil
		}
		row, col := int(a[1].AsInt64()), int(a[2].AsInt64())
		val, _ := a[3].AsNumber()
		if env.Ecu != nil && ch.Conversion != "" {
			if cm, ok := env.Ecu.CompuMethods[ch.Conversion]; ok && cm.TieneLinear && math.Abs(cm.CoeffsLinear[0]) > 1e-12 {
				val = (val - cm.CoeffsLinear[1]) / cm.CoeffsLinear[0]
			}
		}
		_, cols := mapDimsForTelemetry(*ch)
		nb := ch.Format.Tamano()
		if nb <= 0 {
			nb = 2
		}
		be := !strings.EqualFold(ch.ByteOrder, "MSB_FIRST") && ch.ByteOrder != ""
		addr := *ch.Address + uint64((row*cols+col)*nb)
		err := writeTracked(addr, encodeCellQuick(val, ch.Format, be))
		return []lua_vm.Value{lua_vm.BoolVal(err == nil)}, err
	})
	reg("windowGetMapOrgCell", func(_ *lua_vm.VM, a []lua_vm.Value) ([]lua_vm.Value, error) {
		ch, _ := resolveMapIdx(a, 0)
		if ch == nil || ch.Address == nil || env.OrigImg == nil || len(a) < 3 {
			return []lua_vm.Value{lua_vm.NumVal(0)}, nil
		}
		row, col := int(a[1].AsInt64()), int(a[2].AsInt64())
		_, cols := mapDimsForTelemetry(*ch)
		nb := ch.Format.Tamano()
		if nb <= 0 {
			nb = 2
		}
		be := !strings.EqualFold(ch.ByteOrder, "MSB_FIRST") && ch.ByteOrder != ""
		raw, err := env.OrigImg.Read(*ch.Address+uint64((row*cols+col)*nb), nb)
		if err != nil {
			return []lua_vm.Value{lua_vm.NumVal(0)}, nil
		}
		return []lua_vm.Value{lua_vm.NumVal(leerCeldaRapida(raw, ch.Format, be))}, nil
	})
	reg("windowScaleMapPct", func(_ *lua_vm.VM, a []lua_vm.Value) ([]lua_vm.Value, error) {
		ch, _ := resolveMapIdx(a, 0)
		if ch == nil || ch.Address == nil || len(a) < 2 {
			return []lua_vm.Value{lua_vm.IntVal(0)}, nil
		}
		pct, _ := a[1].AsNumber()
		rows, cols := mapDimsForTelemetry(*ch)
		nb := ch.Format.Tamano()
		if nb <= 0 {
			nb = 2
		}
		be := !strings.EqualFold(ch.ByteOrder, "MSB_FIRST") && ch.ByteOrder != ""
		mod := 0
		for i := 0; i < rows*cols; i++ {
			addr := *ch.Address + uint64(i*nb)
			raw, err := env.Img.Read(addr, nb)
			if err != nil {
				continue
			}
			nv := leerCeldaRapida(raw, ch.Format, be) * (1.0 + pct/100.0)
			if err := writeTracked(addr, encodeCellQuick(nv, ch.Format, be)); err != nil {
				return []lua_vm.Value{lua_vm.IntVal(int64(mod))}, err
			}
			mod++
		}
		return []lua_vm.Value{lua_vm.IntVal(int64(mod))}, nil
	})
	reg("windowAddMapOffset", func(_ *lua_vm.VM, a []lua_vm.Value) ([]lua_vm.Value, error) {
		ch, _ := resolveMapIdx(a, 0)
		if ch == nil || ch.Address == nil || len(a) < 2 {
			return []lua_vm.Value{lua_vm.IntVal(0)}, nil
		}
		delta, _ := a[1].AsNumber()
		rows, cols := mapDimsForTelemetry(*ch)
		nb := ch.Format.Tamano()
		if nb <= 0 {
			nb = 2
		}
		be := !strings.EqualFold(ch.ByteOrder, "MSB_FIRST") && ch.ByteOrder != ""
		mod := 0
		for i := 0; i < rows*cols; i++ {
			addr := *ch.Address + uint64(i*nb)
			raw, err := env.Img.Read(addr, nb)
			if err != nil {
				continue
			}
			nv := leerCeldaRapida(raw, ch.Format, be) + delta
			if err := writeTracked(addr, encodeCellQuick(nv, ch.Format, be)); err != nil {
				return []lua_vm.Value{lua_vm.IntVal(int64(mod))}, err
			}
			mod++
		}
		return []lua_vm.Value{lua_vm.IntVal(int64(mod))}, nil
	})
	reg("windowClampMap", func(_ *lua_vm.VM, a []lua_vm.Value) ([]lua_vm.Value, error) {
		ch, _ := resolveMapIdx(a, 0)
		if ch == nil || ch.Address == nil || len(a) < 3 {
			return []lua_vm.Value{lua_vm.IntVal(0)}, nil
		}
		lo, _ := a[1].AsNumber()
		hi, _ := a[2].AsNumber()
		rows, cols := mapDimsForTelemetry(*ch)
		nb := ch.Format.Tamano()
		if nb <= 0 {
			nb = 2
		}
		be := !strings.EqualFold(ch.ByteOrder, "MSB_FIRST") && ch.ByteOrder != ""
		mod := 0
		for i := 0; i < rows*cols; i++ {
			addr := *ch.Address + uint64(i*nb)
			raw, err := env.Img.Read(addr, nb)
			if err != nil {
				continue
			}
			v := leerCeldaRapida(raw, ch.Format, be)
			if v < lo {
				v = lo
			} else if v > hi {
				v = hi
			} else {
				continue
			}
			if err := writeTracked(addr, encodeCellQuick(v, ch.Format, be)); err != nil {
				return []lua_vm.Value{lua_vm.IntVal(int64(mod))}, err
			}
			mod++
		}
		return []lua_vm.Value{lua_vm.IntVal(int64(mod))}, nil
	})
	reg("windowSmoothMap", func(_ *lua_vm.VM, a []lua_vm.Value) ([]lua_vm.Value, error) {
		ch, _ := resolveMapIdx(a, 0)
		if ch == nil || ch.Address == nil || env.Img == nil {
			return []lua_vm.Value{lua_vm.IntVal(0)}, nil
		}
		rows, cols := mapDimsForTelemetry(*ch)
		if rows < 3 || cols < 3 {
			return []lua_vm.Value{lua_vm.IntVal(0)}, nil
		}
		mat, _, _, ok := readMapMatrixAndAxesForTelemetry(env.Img, nil, *ch, rows, cols)
		if !ok {
			return []lua_vm.Value{lua_vm.IntVal(0)}, nil
		}
		nb := ch.Format.Tamano()
		be := !strings.EqualFold(ch.ByteOrder, "MSB_FIRST") && ch.ByteOrder != ""
		mod := 0
		for r := 1; r < rows-1; r++ {
			for c := 1; c < cols-1; c++ {
				avg := (mat[r][c]*4 + mat[r-1][c] + mat[r+1][c] + mat[r][c-1] + mat[r][c+1]) / 8.0
				addr := *ch.Address + uint64((r*cols+c)*nb)
				if err := writeTracked(addr, encodeCellQuick(avg, ch.Format, be)); err != nil {
					return []lua_vm.Value{lua_vm.IntVal(int64(mod))}, err
				}
				mod++
			}
		}
		return []lua_vm.Value{lua_vm.IntVal(int64(mod))}, nil
	})
	reg("windowRevertMap", func(_ *lua_vm.VM, a []lua_vm.Value) ([]lua_vm.Value, error) {
		ch, _ := resolveMapIdx(a, 0)
		if ch == nil || ch.Address == nil || env.OrigImg == nil {
			return []lua_vm.Value{lua_vm.BoolVal(false)}, nil
		}
		rows, cols := mapDimsForTelemetry(*ch)
		nb := ch.Format.Tamano()
		if nb <= 0 {
			nb = 2
		}
		origB, err := env.OrigImg.Read(*ch.Address, rows*cols*nb)
		if err != nil {
			return []lua_vm.Value{lua_vm.BoolVal(false)}, nil
		}
		err = writeTracked(*ch.Address, origB)
		return []lua_vm.Value{lua_vm.BoolVal(err == nil)}, err
	})
	reg("windowCreateMap", func(_ *lua_vm.VM, a []lua_vm.Value) ([]lua_vm.Value, error) {
		if env.Ecu == nil || len(a) < 4 {
			return []lua_vm.Value{lua_vm.IntVal(-1)}, nil
		}
		name := a[0].String()
		addr := uint64(a[1].AsInt64())
		rows := int(a[2].AsInt64())
		cols := int(a[3].AsInt64())
		env.Ecu.Caracteristicas = append(env.Ecu.Caracteristicas, Characteristic{
			Nombre:    name,
			TipoASAP2: "MAP",
			Address:   &addr,
			Format:    FormatUWord,
			ByteOrder: "MSB_FIRST",
			Dims:      []int{rows, cols},
		})
		rep.MapsMutated = true
		return []lua_vm.Value{lua_vm.IntVal(int64(len(env.Ecu.Caracteristicas) - 1))}, nil
	})
	reg("windowDeleteMap", func(_ *lua_vm.VM, a []lua_vm.Value) ([]lua_vm.Value, error) {
		_, idx := resolveMapIdx(a, 0)
		if idx < 0 || env.Ecu == nil {
			return []lua_vm.Value{lua_vm.BoolVal(false)}, nil
		}
		env.Ecu.Caracteristicas = append(env.Ecu.Caracteristicas[:idx], env.Ecu.Caracteristicas[idx+1:]...)
		rep.MapsMutated = true
		return []lua_vm.Value{lua_vm.BoolVal(true)}, nil
	})
	reg("windowGetAxisX", func(_ *lua_vm.VM, a []lua_vm.Value) ([]lua_vm.Value, error) {
		ch, _ := resolveMapIdx(a, 0)
		t := lua_vm.NewTable()
		if ch != nil {
			for i, v := range ch.AxisX {
				t.Set(lua_vm.IntVal(int64(i+1)), lua_vm.NumVal(v))
			}
		}
		return []lua_vm.Value{lua_vm.TableVal(t)}, nil
	})
	reg("windowGetAxisY", func(_ *lua_vm.VM, a []lua_vm.Value) ([]lua_vm.Value, error) {
		ch, _ := resolveMapIdx(a, 0)
		t := lua_vm.NewTable()
		if ch != nil {
			for i, v := range ch.AxisY {
				t.Set(lua_vm.IntVal(int64(i+1)), lua_vm.NumVal(v))
			}
		}
		return []lua_vm.Value{lua_vm.TableVal(t)}, nil
	})

	// ==================== 4. COMENTARIOS / UI / LOG (14) ====================
	reg("projectAddCommentAt", func(_ *lua_vm.VM, a []lua_vm.Value) ([]lua_vm.Value, error) {
		if env.Project == nil || len(a) < 2 {
			return []lua_vm.Value{lua_vm.BoolVal(false)}, nil
		}
		addr := uint64(a[0].AsInt64())
		txt := a[1].String()
		env.Project.Bookmarks = append(env.Project.Bookmarks, ProyectoBookmark{
			Addr:      addr,
			Label:     txt,
			Note:      "Added by Lua script",
			CreatedAt: time.Now().UTC().Format(time.RFC3339),
		})
		return []lua_vm.Value{lua_vm.BoolVal(true)}, nil
	})
	reg("projectGetCommentAt", func(_ *lua_vm.VM, a []lua_vm.Value) ([]lua_vm.Value, error) {
		if env.Project == nil || len(a) < 1 {
			return []lua_vm.Value{lua_vm.StrVal("")}, nil
		}
		addr := uint64(a[0].AsInt64())
		for _, bm := range env.Project.Bookmarks {
			if bm.Addr == addr {
				return []lua_vm.Value{lua_vm.StrVal(bm.Label)}, nil
			}
		}
		return []lua_vm.Value{lua_vm.StrVal("")}, nil
	})
	reg("projectGetCommentCount", func(_ *lua_vm.VM, _ []lua_vm.Value) ([]lua_vm.Value, error) {
		if env.Project == nil {
			return []lua_vm.Value{lua_vm.IntVal(0)}, nil
		}
		return []lua_vm.Value{lua_vm.IntVal(int64(len(env.Project.Bookmarks)))}, nil
	})
	reg("projectDeleteCommentAt", func(_ *lua_vm.VM, a []lua_vm.Value) ([]lua_vm.Value, error) {
		if env.Project == nil || len(a) < 1 {
			return []lua_vm.Value{lua_vm.BoolVal(false)}, nil
		}
		addr := uint64(a[0].AsInt64())
		for i, bm := range env.Project.Bookmarks {
			if bm.Addr == addr {
				env.Project.Bookmarks = append(env.Project.Bookmarks[:i], env.Project.Bookmarks[i+1:]...)
				return []lua_vm.Value{lua_vm.BoolVal(true)}, nil
			}
		}
		return []lua_vm.Value{lua_vm.BoolVal(false)}, nil
	})
	reg("MessageBox", func(_ *lua_vm.VM, a []lua_vm.Value) ([]lua_vm.Value, error) {
		msg := ""
		title := "Binols Lua"
		if len(a) >= 1 {
			msg = a[0].String()
		}
		if len(a) >= 2 {
			title = a[1].String()
		}
		rep.Messages = append(rep.Messages, fmt.Sprintf("[%s] %s", title, msg))
		if cfg.OnMessageBox != nil {
			cfg.OnMessageBox(title, msg)
		}
		return []lua_vm.Value{lua_vm.IntVal(1)}, nil
	})
	addLog := func(lvl string) lua_vm.GoFunc {
		return func(_ *lua_vm.VM, a []lua_vm.Value) ([]lua_vm.Value, error) {
			parts := make([]string, len(a))
			for i, v := range a {
				parts[i] = v.String()
			}
			line := fmt.Sprintf("[%s] %s", lvl, strings.Join(parts, " "))
			rep.Logs = append(rep.Logs, line)
			if cfg.OnLog != nil {
				cfg.OnLog(lvl, strings.Join(parts, " "))
			}
			return nil, nil
		}
	}
	reg("Log", addLog("LOG"))
	reg("LogInfo", addLog("INFO"))
	reg("LogWarn", addLog("WARN"))
	reg("LogError", addLog("ERROR"))
	reg("Progress", func(_ *lua_vm.VM, a []lua_vm.Value) ([]lua_vm.Value, error) {
		pct := 0
		msg := ""
		if len(a) >= 1 {
			pct = int(a[0].AsInt64())
		}
		if len(a) >= 2 {
			msg = a[1].String()
		}
		if cfg.OnProgress != nil {
			cfg.OnProgress(pct, msg)
		}
		return nil, nil
	})
	reg("Sleep", func(vm *lua_vm.VM, a []lua_vm.Value) ([]lua_vm.Value, error) {
		ms := 10
		if len(a) >= 1 {
			ms = int(a[0].AsInt64())
		}
		if ms > 500 {
			ms = 500 // límite de seguridad en sandbox
		}
		if ms > 0 {
			timer := time.NewTimer(time.Duration(ms) * time.Millisecond)
			defer timer.Stop()
			select {
			case <-vm.Ctx().Done():
				return nil, lua_vm.ErrCancelled
			case <-timer.C:
			}
		}
		return nil, nil
	})
	reg("FormatHex", func(_ *lua_vm.VM, a []lua_vm.Value) ([]lua_vm.Value, error) {
		if len(a) < 1 {
			return []lua_vm.Value{lua_vm.StrVal("0x0")}, nil
		}
		return []lua_vm.Value{lua_vm.StrVal(fmt.Sprintf("0x%X", uint64(a[0].AsInt64())))}, nil
	})
	reg("HexToInt", func(_ *lua_vm.VM, a []lua_vm.Value) ([]lua_vm.Value, error) {
		if len(a) < 1 {
			return []lua_vm.Value{lua_vm.IntVal(0)}, nil
		}
		s := strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(a[0].String()), "0x"), "0X")
		v, _ := strconv.ParseInt(s, 16, 64)
		return []lua_vm.Value{lua_vm.IntVal(v)}, nil
	})
	reg("BytesToHex", func(_ *lua_vm.VM, a []lua_vm.Value) ([]lua_vm.Value, error) {
		if env.Img == nil || len(a) < 2 {
			return []lua_vm.Value{lua_vm.StrVal("")}, nil
		}
		n := int(a[1].AsInt64())
		if n > 256 {
			n = 256
		}
		b, err := env.Img.Read(uint64(a[0].AsInt64()), n)
		if err != nil {
			return []lua_vm.Value{lua_vm.StrVal("")}, nil
		}
		return []lua_vm.Value{lua_vm.StrVal(strings.ToUpper(hex.EncodeToString(b)))}, nil
	})

	// ==================== 5. CHECKSUMS, DTCS & RECETAS (12) ====================
	reg("checksumDetect", func(_ *lua_vm.VM, _ []lua_vm.Value) ([]lua_vm.Value, error) {
		if env.Img == nil {
			return []lua_vm.Value{lua_vm.IntVal(0)}, nil
		}
		r := DetectarChecksumsEstructurales(env.Img)
		return []lua_vm.Value{lua_vm.IntVal(int64(len(r.Bloques))), lua_vm.StrVal(r.Familia)}, nil
	})
	reg("checksumVerify", func(_ *lua_vm.VM, _ []lua_vm.Value) ([]lua_vm.Value, error) {
		if env.Img == nil {
			return []lua_vm.Value{lua_vm.BoolVal(false)}, nil
		}
		r := DetectarChecksumsEstructurales(env.Img)
		ok := len(r.Bloques) > 0
		for _, b := range r.Bloques {
			if !b.Valido {
				ok = false
				break
			}
		}
		return []lua_vm.Value{lua_vm.BoolVal(ok)}, nil
	})
	recordImgDiffs := func(before [][]byte) {
		if env.Img == nil {
			return
		}
		for sIdx, seg := range env.Img.Segmentos {
			if sIdx >= len(before) {
				break
			}
			prev := before[sIdx]
			n := len(seg.Bytes)
			if len(prev) < n {
				n = len(prev)
			}
			i := 0
			for i < n {
				if seg.Bytes[i] == prev[i] {
					i++
					continue
				}
				j := i + 1
				for j < n && seg.Bytes[j] != prev[j] {
					j++
				}
				oldRun := append([]byte(nil), prev[i:j]...)
				rep.ByteBackups = append(rep.ByteBackups, AIByteBackup{
					Addr:     seg.Inicio + uint64(i),
					OldBytes: oldRun,
				})
				rep.BytesWritten += len(oldRun)
				i = j
			}
		}
	}
	snapshotSegs := func() [][]byte {
		if env.Img == nil {
			return nil
		}
		out := make([][]byte, len(env.Img.Segmentos))
		for i, seg := range env.Img.Segmentos {
			out[i] = append([]byte(nil), seg.Bytes...)
		}
		return out
	}

	reg("checksumFixAll", func(_ *lua_vm.VM, _ []lua_vm.Value) ([]lua_vm.Value, error) {
		if err := ensureWriteAllowed(); err != nil {
			return []lua_vm.Value{lua_vm.IntVal(0)}, err
		}
		before := snapshotSegs()
		fixed, _ := CorregirChecksumsEstructurales(env.Img)
		recordImgDiffs(before)
		return []lua_vm.Value{lua_vm.IntVal(int64(fixed))}, nil
	})
	reg("checksumTriCoreInfo", func(_ *lua_vm.VM, _ []lua_vm.Value) ([]lua_vm.Value, error) {
		if env.Img == nil || len(env.Img.Segmentos) == 0 {
			return []lua_vm.Value{lua_vm.IntVal(0), lua_vm.BoolVal(false)}, nil
		}
		seg := env.Img.Segmentos[0]
		blks := EscanearTriCoreDescriptores(seg.Bytes, seg.Inicio)
		_, rsa := DetectarFirmaTriCoreRSA(seg.Bytes)
		return []lua_vm.Value{lua_vm.IntVal(int64(len(blks))), lua_vm.BoolVal(rsa)}, nil
	})
	reg("dtcScanAll", func(_ *lua_vm.VM, _ []lua_vm.Value) ([]lua_vm.Value, error) {
		if env.Img == nil {
			return []lua_vm.Value{lua_vm.IntVal(0)}, nil
		}
		tbl := DetectarDTCs(env.Img, firstSegBytes(env.OrigImg), env.Ecu)
		if tbl == nil {
			return []lua_vm.Value{lua_vm.IntVal(0)}, nil
		}
		return []lua_vm.Value{lua_vm.IntVal(int64(len(tbl.Entries)))}, nil
	})
	reg("dtcCount", func(_ *lua_vm.VM, _ []lua_vm.Value) ([]lua_vm.Value, error) {
		if env.Img == nil {
			return []lua_vm.Value{lua_vm.IntVal(0)}, nil
		}
		tbl := DetectarDTCs(env.Img, firstSegBytes(env.OrigImg), env.Ecu)
		if tbl == nil {
			return []lua_vm.Value{lua_vm.IntVal(0)}, nil
		}
		return []lua_vm.Value{lua_vm.IntVal(int64(len(tbl.Entries)))}, nil
	})
	reg("dtcGetCode", func(_ *lua_vm.VM, a []lua_vm.Value) ([]lua_vm.Value, error) {
		if env.Img == nil || len(a) < 1 {
			return []lua_vm.Value{lua_vm.StrVal("")}, nil
		}
		tbl := DetectarDTCs(env.Img, firstSegBytes(env.OrigImg), env.Ecu)
		idx := int(a[0].AsInt64())
		if tbl == nil || idx < 0 || idx >= len(tbl.Entries) {
			return []lua_vm.Value{lua_vm.StrVal("")}, nil
		}
		return []lua_vm.Value{lua_vm.StrVal(tbl.Entries[idx].Code)}, nil
	})
	reg("dtcIsActive", func(_ *lua_vm.VM, a []lua_vm.Value) ([]lua_vm.Value, error) {
		if env.Img == nil || len(a) < 1 {
			return []lua_vm.Value{lua_vm.BoolVal(false)}, nil
		}
		code := strings.ToUpper(a[0].String())
		tbl := DetectarDTCs(env.Img, firstSegBytes(env.OrigImg), env.Ecu)
		if tbl != nil {
			for _, e := range tbl.Entries {
				if strings.EqualFold(e.Code, code) {
					return []lua_vm.Value{lua_vm.BoolVal(e.Active)}, nil
				}
			}
		}
		return []lua_vm.Value{lua_vm.BoolVal(false)}, nil
	})
	reg("dtcDisableCode", func(_ *lua_vm.VM, a []lua_vm.Value) ([]lua_vm.Value, error) {
		if err := ensureWriteAllowed(); err != nil || len(a) < 1 {
			return []lua_vm.Value{lua_vm.BoolVal(false)}, err
		}
		code := strings.ToUpper(a[0].String())
		tbl := DetectarDTCs(env.Img, firstSegBytes(env.OrigImg), env.Ecu)
		if tbl != nil {
			for i, e := range tbl.Entries {
				if strings.EqualFold(e.Code, code) {
					before := snapshotSegs()
					ok, err := AplicarEstadoDTC(env.Img, tbl, i, false)
					recordImgDiffs(before)
					return []lua_vm.Value{lua_vm.BoolVal(ok)}, err
				}
			}
		}
		return []lua_vm.Value{lua_vm.BoolVal(false)}, nil
	})
	reg("dtcEnableCode", func(_ *lua_vm.VM, a []lua_vm.Value) ([]lua_vm.Value, error) {
		if err := ensureWriteAllowed(); err != nil || len(a) < 1 {
			return []lua_vm.Value{lua_vm.BoolVal(false)}, err
		}
		code := strings.ToUpper(a[0].String())
		tbl := DetectarDTCs(env.Img, firstSegBytes(env.OrigImg), env.Ecu)
		if tbl != nil {
			for i, e := range tbl.Entries {
				if strings.EqualFold(e.Code, code) {
					before := snapshotSegs()
					ok, err := AplicarEstadoDTC(env.Img, tbl, i, true)
					recordImgDiffs(before)
					return []lua_vm.Value{lua_vm.BoolVal(ok)}, err
				}
			}
		}
		return []lua_vm.Value{lua_vm.BoolVal(false)}, nil
	})
	reg("recipeList", func(_ *lua_vm.VM, _ []lua_vm.Value) ([]lua_vm.Value, error) {
		t := lua_vm.NewTable()
		for i, c := range CatalogoRecetasTuning() {
			t.Set(lua_vm.IntVal(int64(i+1)), lua_vm.StrVal(string(c.ID)))
		}
		return []lua_vm.Value{lua_vm.TableVal(t)}, nil
	})
	reg("ecuDetectProfile", func(_ *lua_vm.VM, _ []lua_vm.Value) ([]lua_vm.Value, error) {
		if env.Img == nil || len(env.Img.Segmentos) == 0 {
			return []lua_vm.Value{lua_vm.StrVal("")}, nil
		}
		return []lua_vm.Value{lua_vm.StrVal(DetectarPerfilECU(env.Img.Segmentos[0].Bytes).Resumen())}, nil
	})

	// ==================== 6. DAMOS, DATALOGS, CONSENSO & MOTOR NEURONAL v3 (14) ====================
	reg("damosTranslate", func(_ *lua_vm.VM, a []lua_vm.Value) ([]lua_vm.Value, error) {
		if len(a) < 1 {
			return []lua_vm.Value{lua_vm.StrVal("")}, nil
		}
		lang := env.LangCode
		if len(a) >= 2 && a[1].String() != "" {
			lang = a[1].String()
		}
		r := TranslateDAMOSSymbolOffline(a[0].String(), "", lang, env.DAMOSCache)
		return []lua_vm.Value{lua_vm.StrVal(r.Translated)}, nil
	})
	reg("damosTranslateAll", func(_ *lua_vm.VM, a []lua_vm.Value) ([]lua_vm.Value, error) {
		lang := env.LangCode
		if len(a) >= 1 && a[0].String() != "" {
			lang = a[0].String()
		}
		m := TranslateEcuDAMOSBatch(context.Background(), env.Ecu, lang, env.DAMOSCache)
		return []lua_vm.Value{lua_vm.IntVal(int64(len(m)))}, nil
	})
	reg("datalogLoaded", func(_ *lua_vm.VM, _ []lua_vm.Value) ([]lua_vm.Value, error) {
		return []lua_vm.Value{lua_vm.BoolVal(env.Datalog != nil)}, nil
	})
	reg("datalogPullCount", func(_ *lua_vm.VM, _ []lua_vm.Value) ([]lua_vm.Value, error) {
		if env.Datalog == nil {
			return []lua_vm.Value{lua_vm.IntVal(0)}, nil
		}
		return []lua_vm.Value{lua_vm.IntVal(int64(len(env.Datalog.Pulls)))}, nil
	})
	reg("datalogGetPullBoost", func(_ *lua_vm.VM, a []lua_vm.Value) ([]lua_vm.Value, error) {
		if env.Datalog == nil || len(env.Datalog.Pulls) == 0 {
			return []lua_vm.Value{lua_vm.NumVal(0)}, nil
		}
		idx := 0
		if len(a) >= 1 {
			idx = int(a[0].AsInt64())
		}
		if idx < 0 || idx >= len(env.Datalog.Pulls) {
			return []lua_vm.Value{lua_vm.NumVal(0)}, nil
		}
		return []lua_vm.Value{lua_vm.NumVal(env.Datalog.Pulls[idx].PeakBoostBar)}, nil
	})
	reg("datalogGetPullTorque", func(_ *lua_vm.VM, a []lua_vm.Value) ([]lua_vm.Value, error) {
		if env.Datalog == nil || len(env.Datalog.Pulls) == 0 {
			return []lua_vm.Value{lua_vm.NumVal(0)}, nil
		}
		idx := 0
		if len(a) >= 1 {
			idx = int(a[0].AsInt64())
		}
		if idx < 0 || idx >= len(env.Datalog.Pulls) {
			return []lua_vm.Value{lua_vm.NumVal(0)}, nil
		}
		return []lua_vm.Value{lua_vm.NumVal(env.Datalog.Pulls[idx].PeakTorqueNm)}, nil
	})
	reg("datalogGetPullKnock", func(_ *lua_vm.VM, a []lua_vm.Value) ([]lua_vm.Value, error) {
		if env.Datalog == nil || len(env.Datalog.Pulls) == 0 {
			return []lua_vm.Value{lua_vm.NumVal(0)}, nil
		}
		idx := 0
		if len(a) >= 1 {
			idx = int(a[0].AsInt64())
		}
		if idx < 0 || idx >= len(env.Datalog.Pulls) {
			return []lua_vm.Value{lua_vm.NumVal(0)}, nil
		}
		return []lua_vm.Value{lua_vm.NumVal(env.Datalog.Pulls[idx].KnockSumDeg)}, nil
	})
	reg("datalogAbsorbNeural", func(_ *lua_vm.VM, _ []lua_vm.Value) ([]lua_vm.Value, error) {
		if env.Datalog == nil || env.Neural == nil {
			return []lua_vm.Value{lua_vm.IntVal(0)}, nil
		}
		r := IngestDatalogIntoNeuralEngine(env.Neural, env.Datalog, env.Img, env.Ecu, env.Perfil, 16)
		return []lua_vm.Value{lua_vm.IntVal(int64(r.SamplesAbsorbed))}, nil
	})
	reg("neuralModelVersion", func(_ *lua_vm.VM, _ []lua_vm.Value) ([]lua_vm.Value, error) {
		if env.Neural == nil {
			return []lua_vm.Value{lua_vm.IntVal(0)}, nil
		}
		return []lua_vm.Value{lua_vm.IntVal(int64(env.Neural.ModelVersion()))}, nil
	})
	reg("neuralLoRASamples", func(_ *lua_vm.VM, _ []lua_vm.Value) ([]lua_vm.Value, error) {
		if env.Neural == nil || env.Neural.Model == nil {
			return []lua_vm.Value{lua_vm.IntVal(0)}, nil
		}
		return []lua_vm.Value{lua_vm.IntVal(int64(env.Neural.Model.LocalSamplesCount()))}, nil
	})
	reg("neuralPendingFindings", func(_ *lua_vm.VM, _ []lua_vm.Value) ([]lua_vm.Value, error) {
		if env.Neural == nil {
			return []lua_vm.Value{lua_vm.IntVal(0)}, nil
		}
		return []lua_vm.Value{lua_vm.IntVal(int64(len(env.Neural.PendingFindings())))}, nil
	})
	reg("neuralPredictMap", func(_ *lua_vm.VM, a []lua_vm.Value) ([]lua_vm.Value, error) {
		ch, _ := resolveMapIdx(a, 0)
		if ch == nil || env.Img == nil || env.Neural == nil {
			return []lua_vm.Value{lua_vm.StrVal("Unknown"), lua_vm.IntVal(0)}, nil
		}
		r, c := mapDimsForTelemetry(*ch)
		mat, _, _, ok := readMapMatrixAndAxesForTelemetry(env.Img, env.Ecu, *ch, r, c)
		if !ok {
			return []lua_vm.Value{lua_vm.StrVal("Unknown"), lua_vm.IntVal(0)}, nil
		}
		wm := buildWaveformMatchFromMatrix(*ch, mat, r, c)
		er := env.Neural.EvaluateWithEnsemble(wm, ch, env.Perfil, nil, romTotalLen(env.Img))
		return []lua_vm.Value{lua_vm.StrVal(er.FinalMapType), lua_vm.IntVal(int64(er.FinalConf))}, nil
	})
	reg("consensusClusterCount", func(_ *lua_vm.VM, _ []lua_vm.Value) ([]lua_vm.Value, error) {
		if env.Consensus == nil {
			return []lua_vm.Value{lua_vm.IntVal(0)}, nil
		}
		return []lua_vm.Value{lua_vm.IntVal(int64(len(env.Consensus.Clusters)))}, nil
	})
	reg("consensusMapCount", func(_ *lua_vm.VM, _ []lua_vm.Value) ([]lua_vm.Value, error) {
		if env.Consensus == nil {
			return []lua_vm.Value{lua_vm.IntVal(0)}, nil
		}
		return []lua_vm.Value{lua_vm.IntVal(int64(len(env.Consensus.AllMaps)))}, nil
	})

	// ==================== 7. RED FIREWALL ZERO-TRUST & UTILIDADES (10) ====================
	isHostAllowed := func(rawURL string) bool {
		u, err := url.Parse(rawURL)
		if err != nil || (u.Scheme != "https" && u.Scheme != "http") {
			return false
		}
		host := strings.ToLower(u.Hostname())
		for _, allowed := range cfg.AllowedHTTPHosts {
			if strings.EqualFold(strings.TrimSpace(allowed), host) {
				return true
			}
		}
		return false
	}
	reg("httpHostAllowed", func(_ *lua_vm.VM, a []lua_vm.Value) ([]lua_vm.Value, error) {
		if len(a) < 1 {
			return []lua_vm.Value{lua_vm.BoolVal(false)}, nil
		}
		return []lua_vm.Value{lua_vm.BoolVal(isHostAllowed(a[0].String()))}, nil
	})
	reg("httpGet", func(_ *lua_vm.VM, a []lua_vm.Value) ([]lua_vm.Value, error) {
		if len(a) < 1 {
			return nil, fmt.Errorf("httpGet: missing URL")
		}
		rawURL := a[0].String()
		if !isHostAllowed(rawURL) {
			return nil, fmt.Errorf("lua firewall: host blocked by Zero-Trust policy (%s)", rawURL)
		}
		client := &http.Client{
			Timeout: 5 * time.Second,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				if len(via) >= 5 {
					return fmt.Errorf("lua firewall: too many redirects")
				}
				if !isHostAllowed(req.URL.String()) {
					return fmt.Errorf("lua firewall: redirect host blocked by Zero-Trust policy (%s)", req.URL.String())
				}
				return nil
			},
		}
		resp, err := client.Get(rawURL)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 256*1024))
		return []lua_vm.Value{lua_vm.IntVal(int64(resp.StatusCode)), lua_vm.StrVal(string(body))}, nil
	})
	reg("scriptSHA256", func(_ *lua_vm.VM, _ []lua_vm.Value) ([]lua_vm.Value, error) {
		return []lua_vm.Value{lua_vm.StrVal(rep.ScriptSHA256)}, nil
	})
	reg("scriptIsTrusted", func(_ *lua_vm.VM, _ []lua_vm.Value) ([]lua_vm.Value, error) {
		return []lua_vm.Value{lua_vm.BoolVal(env.TrustStore != nil && env.TrustStore.IsTrusted(rep.ScriptSHA256))}, nil
	})
	reg("jsonEncode", func(_ *lua_vm.VM, a []lua_vm.Value) ([]lua_vm.Value, error) {
		if len(a) < 1 {
			return []lua_vm.Value{lua_vm.StrVal("null")}, nil
		}
		b, _ := json.Marshal(luaValToGoAny(a[0]))
		return []lua_vm.Value{lua_vm.StrVal(string(b))}, nil
	})
	reg("jsonDecode", func(_ *lua_vm.VM, a []lua_vm.Value) ([]lua_vm.Value, error) {
		if len(a) < 1 {
			return []lua_vm.Value{lua_vm.NilVal()}, nil
		}
		var out any
		if err := json.Unmarshal([]byte(a[0].String()), &out); err != nil {
			return []lua_vm.Value{lua_vm.NilVal()}, nil
		}
		return []lua_vm.Value{goAnyToLuaVal(out)}, nil
	})
	reg("clamp", func(_ *lua_vm.VM, a []lua_vm.Value) ([]lua_vm.Value, error) {
		if len(a) < 3 {
			return []lua_vm.Value{lua_vm.NumVal(0)}, nil
		}
		v, _ := a[0].AsNumber()
		lo, _ := a[1].AsNumber()
		hi, _ := a[2].AsNumber()
		if v < lo {
			v = lo
		} else if v > hi {
			v = hi
		}
		return []lua_vm.Value{lua_vm.NumVal(v)}, nil
	})
	reg("lerp", func(_ *lua_vm.VM, a []lua_vm.Value) ([]lua_vm.Value, error) {
		if len(a) < 3 {
			return []lua_vm.Value{lua_vm.NumVal(0)}, nil
		}
		x0, _ := a[0].AsNumber()
		x1, _ := a[1].AsNumber()
		t, _ := a[2].AsNumber()
		return []lua_vm.Value{lua_vm.NumVal(x0 + (x1-x0)*t)}, nil
	})
	reg("avg", func(_ *lua_vm.VM, a []lua_vm.Value) ([]lua_vm.Value, error) {
		if len(a) == 0 {
			return []lua_vm.Value{lua_vm.NumVal(0)}, nil
		}
		s := 0.0
		for _, v := range a {
			f, _ := v.AsNumber()
			s += f
		}
		return []lua_vm.Value{lua_vm.NumVal(s / float64(len(a)))}, nil
	})
	reg("sum", func(_ *lua_vm.VM, a []lua_vm.Value) ([]lua_vm.Value, error) {
		s := 0.0
		for _, v := range a {
			f, _ := v.AsNumber()
			s += f
		}
		return []lua_vm.Value{lua_vm.NumVal(s)}, nil
	})

	return names
}

func parseHexStrBytes(s string) []byte {
	clean := strings.ReplaceAll(strings.ReplaceAll(strings.TrimSpace(s), " ", ""), "0x", "")
	if len(clean)%2 != 0 {
		return nil
	}
	b, err := hex.DecodeString(clean)
	if err != nil {
		return nil
	}
	return b
}

func luaValToGoAny(v lua_vm.Value) any {
	switch v.Kind {
	case lua_vm.KindBool:
		return v.Bool
	case lua_vm.KindNumber:
		return v.Num
	case lua_vm.KindString:
		return v.Str
	case lua_vm.KindTable:
		if v.Tbl == nil {
			return map[string]any{}
		}
		m := map[string]any{}
		for _, k := range v.Tbl.KeysSorted() {
			m[k.String()] = luaValToGoAny(v.Tbl.Get(k))
		}
		return m
	default:
		return nil
	}
}

func goAnyToLuaVal(x any) lua_vm.Value {
	switch v := x.(type) {
	case bool:
		return lua_vm.BoolVal(v)
	case float64:
		return lua_vm.NumVal(v)
	case string:
		return lua_vm.StrVal(v)
	case []any:
		t := lua_vm.NewTable()
		for i, item := range v {
			t.Set(lua_vm.IntVal(int64(i+1)), goAnyToLuaVal(item))
		}
		return lua_vm.TableVal(t)
	case map[string]any:
		t := lua_vm.NewTable()
		for k, item := range v {
			t.Set(lua_vm.StrVal(k), goAnyToLuaVal(item))
		}
		return lua_vm.TableVal(t)
	default:
		return lua_vm.NilVal()
	}
}
