package ui

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

func TestCrossPlatformAppRenderAllViewsAndEvents(t *testing.T) {
	dir := t.TempDir()
	binPath := filepath.Join(dir, "ecu.bin")
	a2lPath := filepath.Join(dir, "ecu.a2l")

	raw := make([]byte, 512)
	for i := 0; i < 256; i++ {
		binary.LittleEndian.PutUint16(raw[i*2:i*2+2], uint16(1000+i*13))
	}
	if err := os.WriteFile(binPath, raw, 0644); err != nil {
		t.Fatal(err)
	}
	a2l := `/begin PROJECT P ""
/begin MODULE M ""
/begin CHARACTERISTIC KFMIRL "Torque" MAP 0x0010 __UWORD_S 0 NO_COMPU_METHOD 0 65535
  MATRIX_DIM 4 4 1
/end CHARACTERISTIC
/begin CHARACTERISTIC LDRXN "Boost" CURVE 0x0080 __UWORD_S 0 NO_COMPU_METHOD 0 65535
  MATRIX_DIM 8 1 1
/end CHARACTERISTIC
/end MODULE
/end PROJECT
`
	if err := os.WriteFile(a2lPath, []byte(a2l), 0644); err != nil {
		t.Fatal(err)
	}

	app := NewCrossPlatformApp("Binols Test", a2lPath, binPath)
	if len(app.Maps) != 2 || app.Maps[0].Name != "KFMIRL" || app.Maps[0].Rows != 4 || app.Maps[0].Cols != 4 {
		t.Fatalf("parseQuickA2LMaps inesperado: %+v", app.Maps)
	}

	be := NewHeadlessSurfaceBackend()
	if err := app.RunLoop(be, 30); err != nil {
		t.Fatalf("RunLoop headless: %v", err)
	}
	f0 := be.LastFrameBGRA()
	if len(f0) != 1280*800 {
		t.Fatalf("framebuffer BGRA inesperado: %d", len(f0))
	}

	// Verificar que cada pestaña (0..3) produce un framebuffer visual distinto y no vacío
	hashes := map[uint64]bool{}
	for tab := 0; tab < 4; tab++ {
		app.ActiveTab = tab
		fb := app.RenderBGRA()
		var sum uint64
		for i := 0; i < len(fb); i += 17 {
			sum = sum*31 + uint64(fb[i])
		}
		if sum == 0 {
			t.Fatalf("tab %d produjo frame vacio", tab)
		}
		hashes[sum] = true
	}
	if len(hashes) != 4 {
		t.Fatalf("las 4 vistas deben renderizar distinto, unicas=%d", len(hashes))
	}

	// Eventos: edición '+', resize, rueda y cierre
	before := app.readCell(app.Maps[0], 0, 0)
	app.HandleEvent(SurfaceEvent{Kind: EventKeyDown, Key: '+'})
	if after := app.readCell(app.Maps[0], 0, 0); after != before+1 {
		t.Fatalf("esperaba celda +1 (%v -> %v)", before, after)
	}
	app.HandleEvent(SurfaceEvent{Kind: EventResize, Width: 960, Height: 600})
	if app.Width != 960 || app.Height != 600 {
		t.Fatalf("resize no aplicado: %dx%d", app.Width, app.Height)
	}
	app.HandleEvent(SurfaceEvent{Kind: EventClose})
	if !app.Closed {
		t.Fatalf("EventClose no marco Closed=true")
	}
}

func TestX11WireProtocolPacketsAndXAuthority(t *testing.T) {
	// Construir entrada ~/.Xauthority sintética con MIT-MAGIC-COOKIE-1
	writeStr := func(dst []byte, s string) []byte {
		var b [2]byte
		binary.BigEndian.PutUint16(b[:], uint16(len(s)))
		dst = append(dst, b[:]...)
		return append(dst, s...)
	}
	var xauth []byte
	xauth = append(xauth, 0x01, 0x00) // family Local
	xauth = writeStr(xauth, "linux-box")
	xauth = writeStr(xauth, "0")
	xauth = writeStr(xauth, "MIT-MAGIC-COOKIE-1")
	cookie := []byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16}
	xauth = writeStr(xauth, string(cookie))

	proto, data, ok := ParseXAuthority(xauth, "0")
	if !ok || proto != "MIT-MAGIC-COOKIE-1" || len(data) != 16 {
		t.Fatalf("ParseXAuthority fallo: ok=%v proto=%q len=%d", ok, proto, len(data))
	}

	setup := BuildX11SetupPacket(proto, data)
	if setup[0] != 'l' || len(setup)%4 != 0 {
		t.Fatalf("BuildX11SetupPacket invalido: len=%d", len(setup))
	}
	cw := BuildX11CreateWindowPacket(0x01000001, 0x20, 0x21, 24, 0, 0, 1280, 800)
	if cw[0] != 1 || len(cw) != 40 {
		t.Fatalf("CreateWindow invalido: %d", len(cw))
	}
	gc := BuildX11CreateGCPacket(0x01000002, 0x01000001)
	if gc[0] != 55 || len(gc) != 16 {
		t.Fatalf("CreateGC invalido: %d", len(gc))
	}
	prop := BuildX11ChangePropertyTitlePacket(0x01000001, "Binols 7.2.2")
	if prop[0] != 18 || len(prop)%4 != 0 {
		t.Fatalf("ChangeProperty invalido: len=%d", len(prop))
	}
	mp := BuildX11MapWindowPacket(0x01000001)
	if mp[0] != 8 || len(mp) != 8 {
		t.Fatalf("MapWindow invalido: %d", len(mp))
	}
	strip := make([]uint32, 32*4)
	pi := BuildX11PutImageStripPacket(0x01000001, 0x01000002, 24, 32, 4, 0, strip)
	if pi[0] != 72 || len(pi) != 24+32*4*4 {
		t.Fatalf("PutImage invalido: %d", len(pi))
	}

	// Decodificación de eventos X11 (ConfigureNotify y ButtonPress rueda)
	evPkt := make([]byte, 32)
	evPkt[0] = 22 // ConfigureNotify
	binary.LittleEndian.PutUint16(evPkt[20:22], 1024)
	binary.LittleEndian.PutUint16(evPkt[22:24], 768)
	ev, ok := DecodeX11Event(evPkt)
	if !ok || ev.Kind != EventResize || ev.Width != 1024 || ev.Height != 768 {
		t.Fatalf("DecodeX11Event ConfigureNotify fallo: %+v", ev)
	}
}
