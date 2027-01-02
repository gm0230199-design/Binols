//go:build !windows

package main

import (
	"fmt"

	"binols/ui"
)

// runNativeGUI arranca la superficie BGRA 32-bit multiplataforma en Linux/macOS (CGO_ENABLED=0).
func runNativeGUI(defPath, binPath string, autoCloseMs int) error {
	be := ui.DefaultSurfaceBackend()
	fmt.Printf("Binols 7.2.2 Cross-Platform Surface: %s\n", be.BackendName())
	return ui.OpenWindowWithProject("Binols 7.3.2", autoCloseMs, defPath, binPath)
}
