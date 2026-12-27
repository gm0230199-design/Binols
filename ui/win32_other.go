//go:build !windows

// Pure-Go non-Windows entrypoints backed by SurfaceBackend & CrossPlatformApp
// (Linux X11 pure-Go wire protocol, Wayland detection & macOS BGRA surface).
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package ui

// OpenClassicResourceDialog presenta un diálogo BGRA mediante SurfaceBackend en Linux/macOS.
func OpenClassicResourceDialog(dialogID string, autoCloseMs int) error {
	app := NewCrossPlatformApp("Binols "+dialogID, "", "")
	app.Width, app.Height = 800, 560
	return app.RunLoop(DefaultSurfaceBackend(), autoCloseMs)
}

// OpenWindowWithProject abre el workspace BGRA 32-bit interactivo en Linux/macOS (CGO_ENABLED=0).
func OpenWindowWithProject(title string, autoCloseMs int, a2lPath, binPath string) error {
	app := NewCrossPlatformApp(title, a2lPath, binPath)
	return app.RunLoop(DefaultSurfaceBackend(), autoCloseMs)
}
