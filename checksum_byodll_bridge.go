// Optional Legal BYO 32-bit Checksum Plugin Bridge Client (binols-chk32.exe IPC).
// ZERO proprietary WinOLS DLLs are bundled or redistributed in Binols.
// Users who own a licensed local folder of 32-bit OLSxxx.dll / DEVxxx.dll plugins
// may configure that folder in Preferences to invoke DefDLLProc(102/103) via
// an isolated 32-bit subprocess with strict timeouts.
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package binols

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// BYODLLConfig guarda únicamente la ruta local elegida por el usuario (sin secretos).
type BYODLLConfig struct {
	PluginDir   string `json:"plugin_dir"`
	BridgePath  string `json:"bridge_path,omitempty"`
	Enabled     bool   `json:"enabled"`
}

// BYODLLPluginInfo describe un plugin 32-bit encontrado en la carpeta licenciada del usuario.
type BYODLLPluginInfo struct {
	Name      string `json:"name"`
	FullPath  string `json:"full_path"`
	SizeBytes int64  `json:"size_bytes"`
	IsPE32    bool   `json:"is_pe32"`
	Machine   string `json:"machine"`
}

// Chk32Request es el mensaje JSON enviado por stdin a binols-chk32.exe.
type Chk32Request struct {
	Action     string `json:"action"` // "ping" | "list" | "probe" | "check" | "correct"
	PluginDir  string `json:"plugin_dir,omitempty"`
	PluginDLL  string `json:"plugin_dll,omitempty"`
	BinPath    string `json:"bin_path,omitempty"`
	OrigPath   string `json:"orig_path,omitempty"`
	OutBinPath string `json:"out_bin_path,omitempty"`
}

// Chk32Response es la respuesta JSON devuelta por stdout desde binols-chk32.exe.
type Chk32Response struct {
	OK          bool               `json:"ok"`
	BridgeArch  string             `json:"bridge_arch"`
	HasExport   bool               `json:"has_export,omitempty"`
	ReturnCode  int                `json:"return_code,omitempty"`
	Modified    bool               `json:"modified,omitempty"`
	Plugins     []BYODLLPluginInfo `json:"plugins,omitempty"`
	Message     string             `json:"message,omitempty"`
	Error       string             `json:"error,omitempty"`
}

// RutaConfigBYODLL devuelve la ruta de configuración local del puente BYO-DLL.
func RutaConfigBYODLL() string {
	dir, err := os.UserConfigDir()
	if err != nil || strings.TrimSpace(dir) == "" {
		dir = "."
	}
	return filepath.Join(dir, "Binols", "byo_dll_plugins.json")
}

// GuardarConfigBYODLL persiste la carpeta de plugins elegida por el usuario.
func GuardarConfigBYODLL(path string, cfg BYODLLConfig) error {
	if strings.TrimSpace(path) == "" {
		path = RutaConfigBYODLL()
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, raw, 0600)
}

// CargarConfigBYODLL carga la configuración local del puente BYO-DLL.
func CargarConfigBYODLL(path string) BYODLLConfig {
	if strings.TrimSpace(path) == "" {
		path = RutaConfigBYODLL()
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return BYODLLConfig{}
	}
	var cfg BYODLLConfig
	_ = json.Unmarshal(raw, &cfg)
	return cfg
}

// InspeccionarCabeceraPEDLL valida en Go puro si un archivo .dll es un binario PE32 (x86 32-bit).
func InspeccionarCabeceraPEDLL(path string) (isPE32 bool, machine string) {
	f, err := os.Open(path)
	if err != nil {
		return false, "unreadable"
	}
	defer f.Close()
	hdr := make([]byte, 512)
	n, _ := f.Read(hdr)
	if n < 0x40 || hdr[0] != 'M' || hdr[1] != 'Z' {
		return false, "not-pe"
	}
	peOff := int(binary.LittleEndian.Uint32(hdr[0x3C:0x40]))
	if peOff < 0x40 || peOff+24 > n {
		// Leer desde peOff si excede 512 bytes
		buf := make([]byte, 24)
		if _, err := f.ReadAt(buf, int64(peOff)); err != nil {
			return false, "invalid-pe"
		}
		if !bytes.Equal(buf[0:4], []byte{'P', 'E', 0, 0}) {
			return false, "invalid-pe"
		}
		m := binary.LittleEndian.Uint16(buf[4:6])
		return m == 0x014C, nombreMaquinaPE(m)
	}
	if !bytes.Equal(hdr[peOff:peOff+4], []byte{'P', 'E', 0, 0}) {
		return false, "invalid-pe"
	}
	m := binary.LittleEndian.Uint16(hdr[peOff+4 : peOff+6])
	return m == 0x014C, nombreMaquinaPE(m)
}

func nombreMaquinaPE(m uint16) string {
	switch m {
	case 0x014C:
		return "x86 (32-bit)"
	case 0x8664:
		return "x64 (64-bit)"
	case 0xAA64:
		return "ARM64"
	default:
		return fmt.Sprintf("0x%04X", m)
	}
}

// ListarPluginsBYODLL escanea una carpeta local del usuario buscando archivos OLS*.dll / DEV*.dll
// sin cargar ninguna DLL en memoria (inspección pasiva de cabecera PE en Go puro).
func ListarPluginsBYODLL(dir string) ([]BYODLLPluginInfo, error) {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		return nil, fmt.Errorf("plugin directory is empty")
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var out []BYODLLPluginInfo
	for _, de := range entries {
		if de.IsDir() {
			continue
		}
		name := de.Name()
		up := strings.ToUpper(name)
		if !strings.HasSuffix(up, ".DLL") {
			continue
		}
		if !(strings.HasPrefix(up, "OLS") || strings.HasPrefix(up, "DEV") || strings.HasPrefix(up, "CHK")) {
			continue
		}
		full := filepath.Join(dir, name)
		fi, err := de.Info()
		if err != nil {
			continue
		}
		is32, mach := InspeccionarCabeceraPEDLL(full)
		out = append(out, BYODLLPluginInfo{
			Name:      name,
			FullPath:  full,
			SizeBytes: fi.Size(),
			IsPE32:    is32,
			Machine:   mach,
		})
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out, nil
}

// LocalizarPuenteChk32 busca binols-chk32.exe junto al ejecutable actual o en ruta explícita.
func LocalizarPuenteChk32(explicitPath string) string {
	if explicitPath != "" {
		if st, err := os.Stat(explicitPath); err == nil && !st.IsDir() {
			return explicitPath
		}
	}
	if exe, err := os.Executable(); err == nil {
		cand := filepath.Join(filepath.Dir(exe), "binols-chk32.exe")
		if st, err := os.Stat(cand); err == nil && !st.IsDir() {
			return cand
		}
	}
	if st, err := os.Stat("binols-chk32.exe"); err == nil && !st.IsDir() {
		return "binols-chk32.exe"
	}
	return ""
}

// EjecutarPuenteChk32 invoca binols-chk32.exe en un proceso aislado con timeout estricto
// usando stdin/stdout JSON UTF-8 sin BOM.
func EjecutarPuenteChk32(bridgeExe string, req Chk32Request, timeout time.Duration) (*Chk32Response, error) {
	exe := LocalizarPuenteChk32(bridgeExe)
	if exe == "" {
		return nil, fmt.Errorf("binols-chk32.exe bridge not found alongside Binols")
	}
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	payload, err := json.Marshal(req)
	if err != nil {
		return nil, err
	}
	cmd := exec.CommandContext(ctx, exe)
	cmd.Stdin = bytes.NewReader(payload)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			return nil, fmt.Errorf("binols-chk32 timed out after %v", timeout)
		}
		if stdout.Len() == 0 {
			return nil, fmt.Errorf("binols-chk32 failed: %v (%s)", err, strings.TrimSpace(stderr.String()))
		}
	}
	var resp Chk32Response
	if err := json.Unmarshal(bytes.TrimSpace(stdout.Bytes()), &resp); err != nil {
		return nil, fmt.Errorf("invalid JSON from binols-chk32: %v", err)
	}
	return &resp, nil
}
