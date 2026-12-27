package binols

import (
	"path/filepath"
	"testing"
)

func TestBuscarOcurrenciasYAtras(t *testing.T) {
	img := DesdeBin([]byte{0x11, 0xAA, 0xBB, 0x22, 0xAA, 0xBB, 0x33, 0xAA, 0xBB}, 0)
	hits, err := BuscarOcurrencias(img, []byte{0xAA, 0xBB}, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) != 3 || hits[0] != 1 || hits[1] != 4 || hits[2] != 7 {
		t.Fatalf("hits inesperados: %v", hits)
	}
	prev, ok, err := BuscarAtras(img, []byte{0xAA, 0xBB}, 6)
	if err != nil || !ok || prev != 4 {
		t.Fatalf("buscar atras fallo: prev=%d ok=%v err=%v", prev, ok, err)
	}
}

func TestBuscarMapasBackground(t *testing.T) {
	raw := make([]byte, 64)
	for i := range raw {
		raw[i] = 0xFF
	}
	// Bloque de 10 UWORD variados desde offset 16
	for k := 0; k < 10; k++ {
		raw[16+2*k] = byte(10 + k)
		raw[16+2*k+1] = byte(1)
	}
	cands := BuscarMapasBackground(DesdeBin(raw, 0), 8)
	if len(cands) != 1 || cands[0].Direccion != 16 || cands[0].Celdas != 10 {
		t.Fatalf("candidatos bg inesperados: %+v", cands)
	}
}

func TestAnotacionesCRUDYNav(t *testing.T) {
	tmp := filepath.Join(t.TempDir(), "comm.json")
	l := &ListaAnotaciones{}
	l.Set(0x200, "segundo")
	l.Set(0x100, "primero")
	l.Set(0x300, "tercero")
	if err := GuardarAnotaciones(tmp, l); err != nil {
		t.Fatal(err)
	}
	l2, err := CargarAnotaciones(tmp)
	if err != nil {
		t.Fatal(err)
	}
	prev, ok := l2.Anterior(0x200)
	if !ok || prev.Direccion != 0x100 {
		t.Fatalf("anterior inesperado: %+v ok=%v", prev, ok)
	}
	next, ok := l2.Siguiente(0x200)
	if !ok || next.Direccion != 0x300 {
		t.Fatalf("siguiente inesperado: %+v ok=%v", next, ok)
	}
	if added := l2.Toggle(0x200, "x"); added {
		t.Fatalf("esperado toggle=delete en 0x200")
	}
	if added := l2.Toggle(0x200, "nuevo"); !added {
		t.Fatalf("esperado toggle=insert en 0x200")
	}
}

func TestSeleccionInvertirYMapa(t *testing.T) {
	s := &EstadoSeleccion{Modo: "lineal", Rangos: []RangoSeleccion{{Inicio: 10, Fin: 19}}}
	if err := s.InvertirEnVentana(0, 29); err != nil {
		t.Fatal(err)
	}
	if len(s.Rangos) != 2 || s.Rangos[0].Inicio != 0 || s.Rangos[0].Fin != 9 || s.Rangos[1].Inicio != 20 || s.Rangos[1].Fin != 29 {
		t.Fatalf("inversion inesperada: %+v", s.Rangos)
	}
	img := DesdeBin(make([]byte, 64), 0)
	def, err := CrearMapaDesdeSeleccion(img, s, "KF_SEL", 2, 2, FormatUByte)
	if err != nil || def.Nombre != "KF_SEL" || def.Bytes != 4 {
		t.Fatalf("mapa desde seleccion fallo: %+v err=%v", def, err)
	}
}
