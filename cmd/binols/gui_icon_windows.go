//go:build windows

package main

import (
	"encoding/binary"
	"syscall"
	"unsafe"

	"binols/ui"
)

var fnCreateIconFromResourceEx = u32.NewProc("CreateIconFromResourceEx")

const (
	gWMSetIcon   = 0x0080
	gIconSmall   = 0
	gIconBig     = 1
	gLRDefaultSz = 0x0000
)

// crearIconosPikachu extrae los payloads PNG de 16x16 y 48x48 (o 32x32) del
// archivo .ico embebido (ui.PikachuICO) y crea HICONs nativos Win32 sin archivos
// externos ni dependencias.
func crearIconosPikachu() (hBig, hSmall syscall.Handle) {
	ico := ui.AppIconICO
	if len(ico) < 6 {
		return 0, 0
	}
	count := int(binary.LittleEndian.Uint16(ico[4:6]))
	var smallBlob, bigBlob []byte
	for i := 0; i < count; i++ {
		off := 6 + i*16
		if off+16 > len(ico) {
			break
		}
		w := int(ico[off])
		if w == 0 {
			w = 256
		}
		sz := int(binary.LittleEndian.Uint32(ico[off+8 : off+12]))
		imgOff := int(binary.LittleEndian.Uint32(ico[off+12 : off+16]))
		if imgOff < 0 || sz <= 0 || imgOff+sz > len(ico) {
			continue
		}
		blob := ico[imgOff : imgOff+sz]
		if w == 16 && len(smallBlob) == 0 {
			smallBlob = blob
		}
		if (w == 48 || w == 32) && len(bigBlob) == 0 {
			bigBlob = blob
		}
	}
	if len(bigBlob) == 0 {
		bigBlob = smallBlob
	}
	if len(smallBlob) == 0 {
		smallBlob = bigBlob
	}
	if len(bigBlob) > 0 {
		h, _, _ := fnCreateIconFromResourceEx.Call(
			uintptr(unsafe.Pointer(&bigBlob[0])),
			uintptr(len(bigBlob)),
			1,          // fIcon = TRUE
			0x00030000, // dwVer
			48, 48,
			gLRDefaultSz,
		)
		hBig = syscall.Handle(h)
	}
	if len(smallBlob) > 0 {
		h, _, _ := fnCreateIconFromResourceEx.Call(
			uintptr(unsafe.Pointer(&smallBlob[0])),
			uintptr(len(smallBlob)),
			1,          // fIcon = TRUE
			0x00030000, // dwVer
			16, 16,
			gLRDefaultSz,
		)
		hSmall = syscall.Handle(h)
	}
	return hBig, hSmall
}

func aplicarIconoVentanaPikachu(hwnd, hBig, hSmall syscall.Handle) {
	if hBig != 0 {
		fnSendMessageW.Call(uintptr(hwnd), gWMSetIcon, gIconBig, uintptr(hBig))
	}
	if hSmall != 0 {
		fnSendMessageW.Call(uintptr(hwnd), gWMSetIcon, gIconSmall, uintptr(hSmall))
	}
}
