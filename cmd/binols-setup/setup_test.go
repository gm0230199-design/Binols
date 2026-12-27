//go:build windows

package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func buildTestZip(t *testing.T, entries map[string][]byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, data := range entries {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestExtractEmbeddedPayload_RoundTrip(t *testing.T) {
	want := map[string][]byte{
		"binols.exe":      []byte("MZ_BINOLS_TEST_PAYLOAD"),
		"binols-gui.exe":  []byte("MZ_GUI_TEST_PAYLOAD"),
		"binols-chk32.exe": []byte("MZ_CHK32_TEST_PAYLOAD"),
		"binols-hub.exe":  []byte("MZ_HUB_TEST_PAYLOAD"),
		"MANUAL_DE_USO.md": []byte("# Binols 7.2.2 Manual"),
	}
	z := buildTestZip(t, want)
	dst := t.TempDir()

	n, err := extractEmbeddedPayload(z, dst)
	if err != nil {
		t.Fatalf("extractEmbeddedPayload failed: %v", err)
	}
	if n != len(want) {
		t.Fatalf("extracted=%d, want %d", n, len(want))
	}
	for name, exp := range want {
		got, err := os.ReadFile(filepath.Join(dst, name))
		if err != nil {
			t.Fatalf("missing extracted file %s: %v", name, err)
		}
		if !bytes.Equal(got, exp) {
			t.Fatalf("content mismatch for %s", name)
		}
	}
}

func TestExtractEmbeddedPayload_RejectsZipSlip(t *testing.T) {
	cases := []map[string][]byte{
		{"../../evil.exe": []byte("BAD")},
		{`C:\Windows\evil.exe`: []byte("BAD")},
		{"/etc/evil": []byte("BAD")},
	}
	for i, entries := range cases {
		z := buildTestZip(t, entries)
		if _, err := extractEmbeddedPayload(z, t.TempDir()); err == nil {
			t.Errorf("case %d: expected Zip-Slip rejection, got nil", i)
		}
	}
}

func TestInstallBinolsFiles_FallbackFromDir(t *testing.T) {
	if len(embeddedPayloadZip) > 0 {
		t.Skip("running with -tags standalone; covered by TestStandaloneEmbeddedPayload_RealInstallAndOracle")
	}
	src := t.TempDir()
	dst := t.TempDir()
	for _, fn := range []string{"binols.exe", "binols-gui.exe", "binols-chk32.exe", "LICENSE"} {
		if err := os.WriteFile(filepath.Join(src, fn), []byte("DATA_"+fn), 0644); err != nil {
			t.Fatal(err)
		}
	}
	n, err := installBinolsFiles(src, dst)
	if err != nil || n != 4 {
		t.Fatalf("installBinolsFiles fallback: n=%d err=%v, want n=4 nil", n, err)
	}
}

func TestStandaloneEmbeddedPayload_RealInstallAndOracle(t *testing.T) {
	if len(embeddedPayloadZip) == 0 {
		t.Skip("standalone payload not embedded (run with -tags standalone)")
	}
	dst := t.TempDir()
	n, err := installBinolsFiles("", dst)
	if err != nil {
		t.Fatalf("standalone installBinolsFiles failed: %v", err)
	}
	if n < 7 {
		t.Fatalf("expected >=7 embedded files extracted, got %d", n)
	}
	for _, req := range []string{"binols.exe", "binols-gui.exe", "binols-chk32.exe", "binols-hub.exe", "LICENSE", "MANUAL_DE_USO.md", "README.md"} {
		fi, err := os.Stat(filepath.Join(dst, req))
		if err != nil || fi.Size() == 0 {
			t.Fatalf("standalone missing or empty %s: err=%v", req, err)
		}
	}
	// Verificar que el binols.exe extraído de forma aislada responde al oráculo exacto sin dependencias
	out, err := exec.Command(filepath.Join(dst, "binols.exe"), "--help").Output()
	if err != nil {
		t.Fatalf("extracted binols.exe --help failed: %v", err)
	}
	sum := sha256.Sum256(out)
	sha16 := hex.EncodeToString(sum[:])[:16]
	if len(out) != 6743 || sha16 != "7ddaf015cea3e165" {
		t.Fatalf("extracted binols.exe oracle mismatch: len=%d sha16=%s", len(out), sha16)
	}
}

func TestCrossPlatformInstallScripts_ValidAndLF(t *testing.T) {
	scripts := []string{
		filepath.Join("..", "..", "deploy", "installers", "install-linux.sh"),
		filepath.Join("..", "..", "deploy", "installers", "install-macos.sh"),
	}
	for _, p := range scripts {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatalf("missing installer script %s: %v", p, err)
		}
		if bytes.Contains(b, []byte("\r\n")) {
			t.Errorf("installer script %s contains CRLF (must be LF for Linux/macOS)", p)
		}
		if !bytes.HasPrefix(b, []byte("#!/usr/bin/env bash\n")) {
			t.Errorf("installer script %s missing bash shebang", p)
		}
		if !bytes.Contains(b, []byte("set -euo pipefail")) || !bytes.Contains(b, []byte("binols")) {
			t.Errorf("installer script %s missing strict mode or binols install steps", p)
		}
	}
}
