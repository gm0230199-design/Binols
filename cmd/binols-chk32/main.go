//go:build windows

// Optional Isolated 32-bit Checksum Plugin IPC Bridge (binols-chk32.exe).
// Compile with: GOARCH=386 CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o binols-chk32.exe ./cmd/binols-chk32
// ZERO proprietary WinOLS DLLs are bundled or redistributed; this clean-room IPC host
// only loads user-supplied local 32-bit plugins (OLS*.dll / DEV*.dll) when explicitly invoked.
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"unsafe"
)

type chk32Req struct {
	Action     string `json:"action"`
	PluginDir  string `json:"plugin_dir,omitempty"`
	PluginDLL  string `json:"plugin_dll,omitempty"`
	BinPath    string `json:"bin_path,omitempty"`
	OrigPath   string `json:"orig_path,omitempty"`
	OutBinPath string `json:"out_bin_path,omitempty"`
}

type chk32Plugin struct {
	Name      string `json:"name"`
	FullPath  string `json:"full_path"`
	SizeBytes int64  `json:"size_bytes"`
	IsPE32    bool   `json:"is_pe32"`
	Machine   string `json:"machine"`
}

type chk32Resp struct {
	OK         bool          `json:"ok"`
	BridgeArch string        `json:"bridge_arch"`
	HasExport  bool          `json:"has_export,omitempty"`
	ReturnCode int           `json:"return_code,omitempty"`
	Modified   bool          `json:"modified,omitempty"`
	Plugins    []chk32Plugin `json:"plugins,omitempty"`
	Message    string        `json:"message,omitempty"`
	Error      string        `json:"error,omitempty"`
}

func emit(r chk32Resp) {
	r.BridgeArch = runtime.GOARCH
	enc := json.NewEncoder(os.Stdout)
	_ = enc.Encode(r)
}

func main() {
	raw, err := io.ReadAll(io.LimitReader(os.Stdin, 1<<20))
	if err != nil {
		emit(chk32Resp{OK: false, Error: err.Error()})
		return
	}
	raw = bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})
	if len(strings.TrimSpace(string(raw))) == 0 {
		emit(chk32Resp{OK: true, Message: "binols-chk32 IPC bridge ready (send JSON request on stdin)"})
		return
	}
	var req chk32Req
	if err := json.Unmarshal(raw, &req); err != nil {
		emit(chk32Resp{OK: false, Error: "invalid JSON request: " + err.Error()})
		return
	}

	switch strings.ToLower(strings.TrimSpace(req.Action)) {
	case "ping":
		emit(chk32Resp{OK: true, Message: fmt.Sprintf("binols-chk32 ready (%s)", runtime.GOARCH)})
	case "probe":
		handleProbe(req.PluginDLL)
	case "check", "correct":
		handleInvoke(req)
	default:
		emit(chk32Resp{OK: false, Error: "unsupported action: " + req.Action})
	}
}

func handleProbe(dllPath string) {
	if strings.TrimSpace(dllPath) == "" {
		emit(chk32Resp{OK: false, Error: "plugin_dll is required"})
		return
	}
	dll, err := syscall.LoadDLL(dllPath)
	if err != nil {
		emit(chk32Resp{OK: false, Error: fmt.Sprintf("LoadDLL failed (%s): %v", runtime.GOARCH, err)})
		return
	}
	defer dll.Release()
	_, errProc := dll.FindProc("DefDLLProc")
	emit(chk32Resp{
		OK:        errProc == nil,
		HasExport: errProc == nil,
		Message:   fmt.Sprintf("Loaded %s (DefDLLProc=%v)", filepath.Base(dllPath), errProc == nil),
	})
}

func handleInvoke(req chk32Req) {
	if runtime.GOARCH != "386" {
		emit(chk32Resp{OK: false, Error: "binols-chk32 must be built with GOARCH=386 to host 32-bit WinOLS plugins"})
		return
	}
	if strings.TrimSpace(req.PluginDLL) == "" || strings.TrimSpace(req.BinPath) == "" {
		emit(chk32Resp{OK: false, Error: "plugin_dll and bin_path are required"})
		return
	}
	data, err := os.ReadFile(req.BinPath)
	if err != nil {
		emit(chk32Resp{OK: false, Error: "read bin_path: " + err.Error()})
		return
	}
	if len(data) == 0 {
		emit(chk32Resp{OK: false, Error: "empty binary file"})
		return
	}
	before := append([]byte(nil), data...)

	dll, err := syscall.LoadDLL(req.PluginDLL)
	if err != nil {
		emit(chk32Resp{OK: false, Error: "LoadDLL: " + err.Error()})
		return
	}
	defer dll.Release()
	proc, err := dll.FindProc("DefDLLProc")
	if err != nil {
		emit(chk32Resp{OK: false, Error: "DefDLLProc export not found: " + err.Error()})
		return
	}

	// DefDLLProc(msg uint32, wParam uintptr, lParam uintptr):
	// 102 = check buffer, 103 = correct buffer (standard WinOLS 32-bit checksum plugin ABI)
	msgCode := uintptr(102)
	if strings.EqualFold(req.Action, "correct") {
		msgCode = 103
	}
	r1, _, _ := proc.Call(msgCode, uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)))
	changed := false
	for i := range data {
		if data[i] != before[i] {
			changed = true
			break
		}
	}
	if changed && req.OutBinPath != "" {
		if err := os.WriteFile(req.OutBinPath, data, 0600); err != nil {
			emit(chk32Resp{OK: false, Error: "write out_bin_path: " + err.Error()})
			return
		}
	}
	emit(chk32Resp{
		OK:         true,
		HasExport:  true,
		ReturnCode: int(r1),
		Modified:   changed,
		Message:    fmt.Sprintf("DefDLLProc(%d) returned %d (modified=%v)", msgCode, int(r1), changed),
	})
}
