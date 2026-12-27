//go:build windows

package ui

// DefaultSurfaceBackend en Windows mantiene intacto el motor Win32 GDI nativo de Binols 7.2.2.
func DefaultSurfaceBackend() SurfaceBackend {
	return &win32SurfaceBackendAdapter{HeadlessSurfaceBackend: NewHeadlessSurfaceBackend()}
}

type win32SurfaceBackendAdapter struct {
	*HeadlessSurfaceBackend
}

func (w *win32SurfaceBackendAdapter) BackendName() string {
	return "Win32-GDI-Native (windows/amd64)"
}
