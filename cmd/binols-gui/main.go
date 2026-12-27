//go:build windows

// Package main implements binols-gui, a lightweight PE=2 (WINDOWS_GUI) launcher
// that starts `binols.exe ui` with CREATE_NO_WINDOW so desktop users never see
// a flashing cmd, PowerShell, or Windows Terminal window.
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
)

const createNoWindow = 0x08000000

func main() {
	exe, err := os.Executable()
	if err != nil {
		return
	}
	dir := filepath.Dir(exe)
	target := filepath.Join(dir, "binols.exe")
	args := append([]string{"ui"}, os.Args[1:]...)
	cmd := exec.Command(target, args...)
	cmd.Dir = dir
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CreationFlags: createNoWindow,
	}
	_ = cmd.Start()
}
