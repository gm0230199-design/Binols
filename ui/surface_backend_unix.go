//go:build linux || darwin

// Pure-Go CGO_ENABLED=0 Unix/Linux/macOS Surface Backend for Binols 7.2.2 (N12):
//   - Linux: connects over raw Unix domain socket to X11 (/tmp/.X11-unix/X<n>) using pure-Go
//     X11 v11.0 wire protocol + ~/.Xauthority MIT-MAGIC-COOKIE-1, CreateWindow, CreateGC,
//     MapWindow, PutImage (ZPixmap 32-bit BGRA strips) and non-blocking X11 event decoding
//     (zero libX11, zero CGO). Detects Wayland ($WAYLAND_DISPLAY) with headless fallback.
//   - macOS: pure-Go BGRA surface bridge with automatic headless fallback when no display bridge is attached.
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package ui

import (
	"encoding/binary"
	"io"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

type unixSurfaceBackend struct {
	*HeadlessSurfaceBackend
	protocol string
	conn     net.Conn
	x11Ready bool
	x11Info  X11SetupInfo
	x11WinID uint32
	x11GCID  uint32
}

// DefaultSurfaceBackend crea el backend de presentación puro Go para Linux o macOS.
func DefaultSurfaceBackend() SurfaceBackend {
	proto := "Headless-BGRA"
	if runtime.GOOS == "linux" {
		if os.Getenv("DISPLAY") != "" {
			proto = "Linux-X11-Wire-PureGo"
		} else if os.Getenv("WAYLAND_DISPLAY") != "" {
			proto = "Linux-Wayland-Socket-PureGo"
		}
	} else if runtime.GOOS == "darwin" {
		proto = "macOS-CoreSurface-PureGo"
	}
	return &unixSurfaceBackend{
		HeadlessSurfaceBackend: NewHeadlessSurfaceBackend(),
		protocol:               proto,
	}
}

func (u *unixSurfaceBackend) BackendName() string {
	return u.protocol + " (" + runtime.GOOS + "/" + runtime.GOARCH + ", CGO_ENABLED=0)"
}

func readLocalXAuthCookie(displayNum string) (string, []byte) {
	path := strings.TrimSpace(os.Getenv("XAUTHORITY"))
	if path == "" {
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			path = filepath.Join(home, ".Xauthority")
		}
	}
	if path == "" {
		return "", nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", nil
	}
	proto, data, ok := ParseXAuthority(raw, displayNum)
	if !ok {
		return "", nil
	}
	return proto, data
}

func (u *unixSurfaceBackend) Open(title string, width, height int) error {
	if err := u.HeadlessSurfaceBackend.Open(title, width, height); err != nil {
		return err
	}
	if runtime.GOOS != "linux" {
		return nil
	}
	disp := strings.TrimSpace(os.Getenv("DISPLAY"))
	if !strings.HasPrefix(disp, ":") {
		return nil
	}
	num := strings.TrimPrefix(disp, ":")
	if dot := strings.IndexByte(num, '.'); dot >= 0 {
		num = num[:dot]
	}
	sock := "/tmp/.X11-unix/X" + num
	c, err := net.DialTimeout("unix", sock, 250*time.Millisecond)
	if err != nil {
		return nil
	}
	_ = c.SetDeadline(time.Now().Add(500 * time.Millisecond))
	authProto, authData := readLocalXAuthCookie(num)
	if _, err := c.Write(BuildX11SetupPacket(authProto, authData)); err != nil {
		_ = c.Close()
		return nil
	}
	hdr := make([]byte, 8)
	if _, err := io.ReadFull(c, hdr); err != nil || hdr[0] != 1 {
		_ = c.Close()
		return nil
	}
	extraLen := int(binary.LittleEndian.Uint16(hdr[6:8])) * 4
	body := make([]byte, extraLen)
	if _, err := io.ReadFull(c, body); err != nil {
		_ = c.Close()
		return nil
	}
	info, err := ParseX11SetupReply(body)
	if err != nil {
		_ = c.Close()
		return nil
	}
	_ = c.SetDeadline(time.Time{})
	u.conn = c
	u.x11Info = info
	u.x11WinID = info.ResourceIDBase | 1
	u.x11GCID = info.ResourceIDBase | 2

	_, _ = c.Write(BuildX11CreateWindowPacket(u.x11WinID, info.RootWindow, info.RootVisual, info.RootDepth, 40, 40, uint16(width), uint16(height)))
	_, _ = c.Write(BuildX11CreateGCPacket(u.x11GCID, u.x11WinID))
	_, _ = c.Write(BuildX11ChangePropertyTitlePacket(u.x11WinID, title))
	_, _ = c.Write(BuildX11MapWindowPacket(u.x11WinID))
	u.x11Ready = true
	return nil
}

func (u *unixSurfaceBackend) PresentBGRA(width, height int, pixels []uint32) error {
	if err := u.HeadlessSurfaceBackend.PresentBGRA(width, height, pixels); err != nil {
		return err
	}
	if !u.x11Ready || u.conn == nil || width <= 0 || height <= 0 {
		return nil
	}
	maxBytes := int(u.x11Info.MaxReqLen)*4 - 64
	if maxBytes < 4096 {
		maxBytes = 32768
	}
	rowsPerStrip := maxBytes / (width * 4)
	if rowsPerStrip < 1 {
		rowsPerStrip = 1
	}
	if rowsPerStrip > 32 {
		rowsPerStrip = 32
	}
	for y := 0; y < height; y += rowsPerStrip {
		sh := rowsPerStrip
		if y+sh > height {
			sh = height - y
		}
		strip := pixels[y*width : (y+sh)*width]
		pkt := BuildX11PutImageStripPacket(u.x11WinID, u.x11GCID, u.x11Info.RootDepth, width, sh, y, strip)
		if _, err := u.conn.Write(pkt); err != nil {
			u.x11Ready = false
			break
		}
	}
	return nil
}

func (u *unixSurfaceBackend) PollEvent() (SurfaceEvent, bool) {
	if !u.x11Ready || u.conn == nil {
		return u.HeadlessSurfaceBackend.PollEvent()
	}
	_ = u.conn.SetReadDeadline(time.Now().Add(4 * time.Millisecond))
	pkt := make([]byte, 32)
	n, err := io.ReadFull(u.conn, pkt)
	_ = u.conn.SetReadDeadline(time.Time{})
	if err != nil || n < 32 {
		return SurfaceEvent{Kind: EventNone}, false
	}
	ev, ok := DecodeX11Event(pkt)
	if ok && ev.Kind == EventResize && ev.Width > 0 && ev.Height > 0 {
		u.w, u.h = ev.Width, ev.Height
	}
	return ev, ok
}

func (u *unixSurfaceBackend) Close() error {
	u.x11Ready = false
	if u.conn != nil {
		_ = u.conn.Close()
		u.conn = nil
	}
	return u.HeadlessSurfaceBackend.Close()
}
