// Pure-Go X11 Wire Protocol (v11.0) & ~/.Xauthority parser for Binols 7.2.2 (CGO_ENABLED=0).
// Platform-independent packet builders and decoders so X11 wire logic is unit-tested on every OS.
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package ui

import (
	"encoding/binary"
	"errors"
	"strings"
)

// X11SetupInfo guarda los identificadores esenciales negociados con el servidor X11.
type X11SetupInfo struct {
	ResourceIDBase uint32
	ResourceIDMask uint32
	RootWindow     uint32
	RootVisual     uint32
	RootDepth      uint8
	MaxReqLen      uint16
}

// ParseXAuthority busca una cookie MIT-MAGIC-COOKIE-1 en el formato binario estándar de ~/.Xauthority.
func ParseXAuthority(raw []byte, displayNum string) (proto string, data []byte, ok bool) {
	pos := 0
	readStr := func() (string, bool) {
		if pos+2 > len(raw) {
			return "", false
		}
		n := int(binary.BigEndian.Uint16(raw[pos : pos+2]))
		pos += 2
		if pos+n > len(raw) {
			return "", false
		}
		s := string(raw[pos : pos+n])
		pos += n
		return s, true
	}
	var fallbackProto string
	var fallbackData []byte
	for pos+2 <= len(raw) {
		_ = binary.BigEndian.Uint16(raw[pos : pos+2]) // family
		pos += 2
		_, ok1 := readStr() // address
		disp, ok2 := readStr()
		name, ok3 := readStr()
		val, ok4 := readStr()
		if !ok1 || !ok2 || !ok3 || !ok4 {
			break
		}
		if name == "MIT-MAGIC-COOKIE-1" {
			if disp == displayNum || disp == "" {
				return name, []byte(val), true
			}
			if fallbackProto == "" {
				fallbackProto = name
				fallbackData = []byte(val)
			}
		}
	}
	if fallbackProto != "" {
		return fallbackProto, fallbackData, true
	}
	return "", nil, false
}

func x11Pad4(n int) int {
	return (4 - (n % 4)) % 4
}

// BuildX11SetupPacket construye la petición inicial X11 LSBFirst v11.0 con auth opcional.
func BuildX11SetupPacket(authProto string, authData []byte) []byte {
	pPad := x11Pad4(len(authProto))
	dPad := x11Pad4(len(authData))
	buf := make([]byte, 12+len(authProto)+pPad+len(authData)+dPad)
	buf[0] = 'l' // LSBFirst
	binary.LittleEndian.PutUint16(buf[2:4], 11)
	binary.LittleEndian.PutUint16(buf[4:6], 0)
	binary.LittleEndian.PutUint16(buf[6:8], uint16(len(authProto)))
	binary.LittleEndian.PutUint16(buf[8:10], uint16(len(authData)))
	off := 12
	copy(buf[off:], authProto)
	off += len(authProto) + pPad
	copy(buf[off:], authData)
	return buf
}

// ParseX11SetupReply decodifica el cuerpo adicional de la respuesta X11 (tras la cabecera de 8 bytes).
func ParseX11SetupReply(body []byte) (X11SetupInfo, error) {
	if len(body) < 32 {
		return X11SetupInfo{}, errors.New("x11 setup reply too short")
	}
	info := X11SetupInfo{
		ResourceIDBase: binary.LittleEndian.Uint32(body[4:8]),
		ResourceIDMask: binary.LittleEndian.Uint32(body[8:12]),
		MaxReqLen:      binary.LittleEndian.Uint16(body[18:20]),
	}
	vendorLen := int(binary.LittleEndian.Uint16(body[16:18]))
	numFormats := int(body[21])
	screenOff := 32 + vendorLen + x11Pad4(vendorLen) + numFormats*8
	if screenOff+40 > len(body) {
		return X11SetupInfo{}, errors.New("x11 setup reply missing screen block")
	}
	info.RootWindow = binary.LittleEndian.Uint32(body[screenOff : screenOff+4])
	info.RootVisual = binary.LittleEndian.Uint32(body[screenOff+32 : screenOff+36])
	info.RootDepth = body[screenOff+38]
	return info, nil
}

// BuildX11CreateWindowPacket genera Opcode 1 (CreateWindow) solicitando eventos de ratón/teclado/redimensionado.
func BuildX11CreateWindowPacket(winID, parentID, visualID uint32, depth uint8, x, y int16, w, h uint16) []byte {
	// Mask: BackPixel (0x0002) | EventMask (0x0800) => 2 valores (8 bytes), total = 32 + 8 = 40 bytes = 10 dwords
	const (
		cwBackPixel = 0x00000002
		cwEventMask = 0x00000800
		evMask      = 0x00000001 | // KeyPress
			0x00000004 | // ButtonPress
			0x00000008 | // ButtonRelease
			0x00000040 | // PointerMotion
			0x00008000 | // Exposure
			0x00020000   // StructureNotify
	)
	buf := make([]byte, 40)
	buf[0] = 1 // CreateWindow
	buf[1] = depth
	binary.LittleEndian.PutUint16(buf[2:4], 10)
	binary.LittleEndian.PutUint32(buf[4:8], winID)
	binary.LittleEndian.PutUint32(buf[8:12], parentID)
	binary.LittleEndian.PutUint16(buf[12:14], uint16(x))
	binary.LittleEndian.PutUint16(buf[14:16], uint16(y))
	binary.LittleEndian.PutUint16(buf[16:18], w)
	binary.LittleEndian.PutUint16(buf[18:20], h)
	binary.LittleEndian.PutUint16(buf[20:22], 0) // border width
	binary.LittleEndian.PutUint16(buf[22:24], 1) // InputOutput
	binary.LittleEndian.PutUint32(buf[24:28], visualID)
	binary.LittleEndian.PutUint32(buf[28:32], cwBackPixel|cwEventMask)
	binary.LittleEndian.PutUint32(buf[32:36], 0x0014171C) // dark background
	binary.LittleEndian.PutUint32(buf[36:40], evMask)
	return buf
}

// BuildX11CreateGCPacket genera Opcode 55 (CreateGC).
func BuildX11CreateGCPacket(gcID, drawableID uint32) []byte {
	buf := make([]byte, 16)
	buf[0] = 55 // CreateGC
	binary.LittleEndian.PutUint16(buf[2:4], 4)
	binary.LittleEndian.PutUint32(buf[4:8], gcID)
	binary.LittleEndian.PutUint32(buf[8:12], drawableID)
	binary.LittleEndian.PutUint32(buf[12:16], 0)
	return buf
}

// BuildX11ChangePropertyTitlePacket asigna WM_NAME (Atom 39, STRING Atom 31) mediante Opcode 18.
func BuildX11ChangePropertyTitlePacket(winID uint32, title string) []byte {
	raw := []byte(strings.TrimSpace(title))
	if len(raw) == 0 {
		raw = []byte("Binols 7.2.2")
	}
	pad := x11Pad4(len(raw))
	total := 24 + len(raw) + pad
	buf := make([]byte, total)
	buf[0] = 18 // ChangeProperty
	buf[1] = 0  // Replace
	binary.LittleEndian.PutUint16(buf[2:4], uint16(total/4))
	binary.LittleEndian.PutUint32(buf[4:8], winID)
	binary.LittleEndian.PutUint32(buf[8:12], 39) // XA_WM_NAME
	binary.LittleEndian.PutUint32(buf[12:16], 31) // XA_STRING
	buf[16] = 8
	binary.LittleEndian.PutUint32(buf[20:24], uint32(len(raw)))
	copy(buf[24:], raw)
	return buf
}

// BuildX11MapWindowPacket genera Opcode 8 (MapWindow).
func BuildX11MapWindowPacket(winID uint32) []byte {
	buf := make([]byte, 8)
	buf[0] = 8 // MapWindow
	binary.LittleEndian.PutUint16(buf[2:4], 2)
	binary.LittleEndian.PutUint32(buf[4:8], winID)
	return buf
}

// BuildX11PutImageStripPacket genera Opcode 72 (PutImage ZPixmap) para una franja de filas BGRA 32-bit.
func BuildX11PutImageStripPacket(drawableID, gcID uint32, depth uint8, width, stripH, dstY int, bgraStrip []uint32) []byte {
	pixelBytes := width * stripH * 4
	total := 24 + pixelBytes
	buf := make([]byte, total)
	buf[0] = 72 // PutImage
	buf[1] = 2  // ZPixmap
	binary.LittleEndian.PutUint16(buf[2:4], uint16(total/4))
	binary.LittleEndian.PutUint32(buf[4:8], drawableID)
	binary.LittleEndian.PutUint32(buf[8:12], gcID)
	binary.LittleEndian.PutUint16(buf[12:14], uint16(width))
	binary.LittleEndian.PutUint16(buf[14:16], uint16(stripH))
	binary.LittleEndian.PutUint16(buf[16:18], 0)
	binary.LittleEndian.PutUint16(buf[18:20], uint16(dstY))
	buf[20] = 0 // left-pad
	if depth == 0 {
		depth = 24
	}
	buf[21] = depth
	off := 24
	limit := width * stripH
	if limit > len(bgraStrip) {
		limit = len(bgraStrip)
	}
	for i := 0; i < limit; i++ {
		binary.LittleEndian.PutUint32(buf[off:off+4], bgraStrip[i])
		off += 4
	}
	return buf
}

// DecodeX11Event traduce un paquete de evento X11 estándar (32 bytes) a SurfaceEvent portable.
func DecodeX11Event(pkt []byte) (SurfaceEvent, bool) {
	if len(pkt) < 32 {
		return SurfaceEvent{}, false
	}
	code := pkt[0] & 0x7F
	switch code {
	case 2: // KeyPress
		return SurfaceEvent{
			Kind: EventKeyDown,
			Key:  int(pkt[1]), // X11 keycode
			X:    int(int16(binary.LittleEndian.Uint16(pkt[24:26]))),
			Y:    int(int16(binary.LittleEndian.Uint16(pkt[26:28]))),
		}, true
	case 4: // ButtonPress
		btn := int(pkt[1])
		x := int(int16(binary.LittleEndian.Uint16(pkt[24:26])))
		y := int(int16(binary.LittleEndian.Uint16(pkt[26:28])))
		if btn == 4 {
			return SurfaceEvent{Kind: EventWheel, X: x, Y: y, Delta: 120}, true
		}
		if btn == 5 {
			return SurfaceEvent{Kind: EventWheel, X: x, Y: y, Delta: -120}, true
		}
		return SurfaceEvent{Kind: EventMouseDown, Button: btn, X: x, Y: y}, true
	case 5: // ButtonRelease
		return SurfaceEvent{
			Kind:   EventMouseUp,
			Button: int(pkt[1]),
			X:      int(int16(binary.LittleEndian.Uint16(pkt[24:26]))),
			Y:      int(int16(binary.LittleEndian.Uint16(pkt[26:28]))),
		}, true
	case 6: // MotionNotify
		return SurfaceEvent{
			Kind: EventMouseMove,
			X:    int(int16(binary.LittleEndian.Uint16(pkt[24:26]))),
			Y:    int(int16(binary.LittleEndian.Uint16(pkt[26:28]))),
		}, true
	case 22: // ConfigureNotify
		w := int(binary.LittleEndian.Uint16(pkt[20:22]))
		h := int(binary.LittleEndian.Uint16(pkt[22:24]))
		return SurfaceEvent{Kind: EventResize, Width: w, Height: h}, true
	case 33: // ClientMessage (WM_DELETE_WINDOW)
		return SurfaceEvent{Kind: EventClose}, true
	default:
		return SurfaceEvent{Kind: EventNone}, false
	}
}
