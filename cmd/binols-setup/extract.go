//go:build windows

package main

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const (
	maxSetupZipEntries   = 64
	maxSetupZipEntrySize = 128 * 1024 * 1024 // 128 MiB cap anti Zip-Bomb
)

var setupPayloadFiles = []string{
	"binols.exe",
	"binols-gui.exe",
	"binols-chk32.exe",
	"binols-hub.exe",
	"binols.ico",
	"LICENSE",
	"README.md",
	"MANUAL_DE_USO.md",
	"MANUAL_EN.md",
	"ARCHITECTURE.md",
}

func isUnsafeZipEntryName(name string) bool {
	if name == "" || strings.ContainsRune(name, 0) {
		return true
	}
	norm := strings.ReplaceAll(name, "\\", "/")
	if strings.HasPrefix(norm, "/") {
		return true
	}
	if len(norm) >= 2 && norm[1] == ':' {
		return true
	}
	for _, seg := range strings.Split(norm, "/") {
		if seg == ".." {
			return true
		}
	}
	return false
}

// extractEmbeddedPayload extrae de forma segura (anti Zip-Slip y anti Zip-Bomb)
// el payload ZIP embebido dentro de Binols-7.3.2-Windows-Setup.exe en dstDir.
func extractEmbeddedPayload(zipBytes []byte, dstDir string) (int, error) {
	if len(zipBytes) == 0 {
		return 0, fmt.Errorf("embedded payload empty")
	}
	zr, err := zip.NewReader(bytes.NewReader(zipBytes), int64(len(zipBytes)))
	if err != nil {
		return 0, fmt.Errorf("invalid embedded payload zip: %w", err)
	}
	if len(zr.File) == 0 || len(zr.File) > maxSetupZipEntries {
		return 0, fmt.Errorf("invalid embedded payload entry count: %d", len(zr.File))
	}
	if err := os.MkdirAll(dstDir, 0755); err != nil {
		return 0, err
	}
	absDst, err := filepath.Abs(dstDir)
	if err != nil {
		return 0, err
	}
	extracted := 0
	for _, f := range zr.File {
		if isUnsafeZipEntryName(f.Name) {
			return extracted, fmt.Errorf("unsafe zip entry path rejected (CWE-22): %q", f.Name)
		}
		if f.FileInfo().IsDir() {
			continue
		}
		cleanRel := filepath.FromSlash(strings.ReplaceAll(f.Name, "\\", "/"))
		target := filepath.Join(absDst, cleanRel)
		absTarget, err := filepath.Abs(target)
		if err != nil {
			return extracted, err
		}
		if !strings.HasPrefix(strings.ToLower(absTarget), strings.ToLower(absDst+string(os.PathSeparator))) {
			return extracted, fmt.Errorf("path escapes destination directory: %q", f.Name)
		}
		if err := os.MkdirAll(filepath.Dir(absTarget), 0755); err != nil {
			return extracted, err
		}
		rc, err := f.Open()
		if err != nil {
			return extracted, err
		}
		data, rErr := io.ReadAll(io.LimitReader(rc, maxSetupZipEntrySize+1))
		_ = rc.Close()
		if rErr != nil {
			return extracted, rErr
		}
		if len(data) > maxSetupZipEntrySize {
			return extracted, fmt.Errorf("entry %q exceeds max safe size", f.Name)
		}
		tmp := absTarget + ".tmp"
		if err := os.WriteFile(tmp, data, 0755); err != nil {
			return extracted, err
		}
		_ = os.Remove(absTarget)
		if err := os.Rename(tmp, absTarget); err != nil {
			_ = os.Remove(tmp)
			return extracted, err
		}
		extracted++
	}
	return extracted, nil
}

// installBinolsFiles instala los archivos desde el payload embebido (standalone .exe)
// o, si el instalador se ejecuta desde un ZIP descomprimido, copiándolos desde srcDir.
func installBinolsFiles(srcDir, dstDir string) (int, error) {
	if err := os.MkdirAll(dstDir, 0755); err != nil {
		return 0, err
	}
	if len(embeddedPayloadZip) > 0 {
		return extractEmbeddedPayload(embeddedPayloadZip, dstDir)
	}
	copied := 0
	for _, fn := range setupPayloadFiles {
		src := filepath.Join(srcDir, fn)
		if _, err := os.Stat(src); err == nil {
			if err := copyFile(src, filepath.Join(dstDir, fn)); err != nil {
				return copied, err
			}
			copied++
		}
	}
	if copied == 0 {
		return 0, fmt.Errorf("no Binols files found in %s", srcDir)
	}
	return copied, nil
}
