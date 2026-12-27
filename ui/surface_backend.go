// Cross-Platform Pure-Go 32-bit BGRA Framebuffer Presentation Surface (N12)
// for Binols 7.2.2 (CGO_ENABLED=0, GOOS=windows | linux | darwin, zero Qt6/GTK deps).
//
// Windows keeps the existing native Win32 GDI engine 100% untouched.
// Linux & macOS share the exact same 32-bit BGRA renderer behind SurfaceBackend.
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package ui

import (
	"errors"
	"runtime"
)

// SurfaceEventKind representa eventos de entrada portables entre Windows, Linux y macOS.
type SurfaceEventKind uint8

const (
	EventNone SurfaceEventKind = iota
	EventClose
	EventResize
	EventMouseMove
	EventMouseDown
	EventMouseUp
	EventKeyDown
	EventWheel
)

// SurfaceEvent encapsula un evento de ventana/ratón/teclado portable.
type SurfaceEvent struct {
	Kind   SurfaceEventKind
	X, Y   int
	Width  int
	Height int
	Button int
	Key    int
	Delta  int
}

// SurfaceBackend abstrae únicamente las 5 operaciones finales de presentación de framebuffer BGRA.
type SurfaceBackend interface {
	BackendName() string
	Open(title string, width, height int) error
	PresentBGRA(width, height int, pixels []uint32) error
	PollEvent() (SurfaceEvent, bool)
	Size() (int, int)
	Close() error
}

// HeadlessSurfaceBackend mantiene un framebuffer 32-bit BGRA en memoria (CI, pruebas y fallback sin display).
type HeadlessSurfaceBackend struct {
	title  string
	w, h   int
	pixels []uint32
	closed bool
}

func NewHeadlessSurfaceBackend() *HeadlessSurfaceBackend {
	return &HeadlessSurfaceBackend{}
}

func (b *HeadlessSurfaceBackend) BackendName() string {
	return "PureGo-BGRA-Headless (" + runtime.GOOS + "/" + runtime.GOARCH + ")"
}

func (b *HeadlessSurfaceBackend) Open(title string, width, height int) error {
	if width <= 0 || height <= 0 {
		return errors.New("invalid surface dimensions")
	}
	b.title = title
	b.w, b.h = width, height
	b.pixels = make([]uint32, width*height)
	b.closed = false
	return nil
}

func (b *HeadlessSurfaceBackend) PresentBGRA(width, height int, pixels []uint32) error {
	if b.closed {
		return errors.New("surface closed")
	}
	if width <= 0 || height <= 0 || len(pixels) < width*height {
		return errors.New("invalid BGRA framebuffer slice")
	}
	if b.w != width || b.h != height || len(b.pixels) != width*height {
		b.w, b.h = width, height
		b.pixels = make([]uint32, width*height)
	}
	copy(b.pixels, pixels[:width*height])
	return nil
}

func (b *HeadlessSurfaceBackend) PollEvent() (SurfaceEvent, bool) {
	return SurfaceEvent{Kind: EventNone}, false
}

func (b *HeadlessSurfaceBackend) Size() (int, int) {
	return b.w, b.h
}

func (b *HeadlessSurfaceBackend) Close() error {
	b.closed = true
	return nil
}

// LastFrameBGRA devuelve una copia de lectura del último cuadro BGRA presentado (útil en tests y capturas).
func (b *HeadlessSurfaceBackend) LastFrameBGRA() []uint32 {
	cp := make([]uint32, len(b.pixels))
	copy(cp, b.pixels)
	return cp
}
