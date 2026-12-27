package binols

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
)

func TestHistorialUndoRedoRoundTrip(t *testing.T) {
	img := DesdeBin([]byte{10, 20, 30, 40, 50, 60}, 0)
	h := &HistorialEdicion{}
	antes, _ := img.Read(1, 3)
	nuevo := []byte{99, 88, 77}
	if err := img.Write(1, nuevo); err != nil {
		t.Fatal(err)
	}
	h.RegistrarCambio("pegar-bloque", 1, antes, nuevo)

	tmp := filepath.Join(t.TempDir(), "hist.json")
	if err := GuardarHistorial(tmp, h); err != nil {
		t.Fatal(err)
	}
	h2, err := CargarHistorial(tmp)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h2.AplicarUndo(img); err != nil {
		t.Fatal(err)
	}
	got, _ := img.Read(1, 3)
	if !bytes.Equal(got, []byte{20, 30, 40}) {
		t.Fatalf("undo fallo: got=%v", got)
	}
	if _, err := h2.AplicarRedo(img); err != nil {
		t.Fatal(err)
	}
	got, _ = img.Read(1, 3)
	if !bytes.Equal(got, nuevo) {
		t.Fatalf("redo fallo: got=%v", got)
	}
}

func TestFormatearCArray(t *testing.T) {
	txt, err := FormatearCArray("mapa_x", "uint8", []byte{0x01, 0xAB, 0xFF}, false)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(txt, "const uint8_t mapa_x[3]") || !strings.Contains(txt, "0xAB") {
		t.Fatalf("C-array uint8 inesperado: %s", txt)
	}
	txt16, err := FormatearCArray("m16", "uint16", []byte{0x34, 0x12, 0x78, 0x56}, false)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(txt16, "0x1234, 0x5678") {
		t.Fatalf("C-array uint16 inesperado: %s", txt16)
	}
}

func TestFirmarRangoHexDeterminista(t *testing.T) {
	img := DesdeBin([]byte{1, 2, 3, 4, 5, 6, 7, 8}, 0)
	f1, err := FirmarRangoHex(img, 2, 4)
	if err != nil {
		t.Fatal(err)
	}
	f2, _ := FirmarRangoHex(img, 2, 4)
	if f1 != f2 || f1.Bytes != 4 || f1.Fin != 5 || len(f1.SHA256) != 64 {
		t.Fatalf("firma inesperada: %+v", f1)
	}
}

func TestLimitarYRedondear(t *testing.T) {
	img := DesdeBin([]byte{5, 13, 27, 250}, 0)
	_, _, mod, err := LimitarYRedondear(img, 0, 4, FormatUByte, false, 10, 200, 5)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := img.Read(0, 4)
	want := []byte{10, 15, 25, 200}
	if !bytes.Equal(got, want) || mod != 4 {
		t.Fatalf("limitar/redondear: got=%v want=%v mod=%d", got, want, mod)
	}
}

func TestInterpolarMapaXY(t *testing.T) {
	// 3x3 ubyte: esquinas 0, 20, 40, 60
	data := []byte{
		0, 99, 20,
		99, 99, 99,
		40, 99, 60,
	}
	img := DesdeBin(data, 0)
	if _, _, err := InterpolarMapa(img, 0, 3, 3, FormatUByte, false, "xy"); err != nil {
		t.Fatal(err)
	}
	got, _ := img.Read(0, 9)
	want := []byte{0, 10, 20, 20, 30, 40, 40, 50, 60}
	if !bytes.Equal(got, want) {
		t.Fatalf("interpolacion xy: got=%v want=%v", got, want)
	}
}

func TestQuitarFilaOColumna(t *testing.T) {
	data := []byte{
		1, 2, 3,
		4, 5, 6,
		7, 8, 9,
	}
	img := DesdeBin(data, 0)
	if _, _, err := QuitarFilaOColumna(img, 0, 3, 3, FormatUByte, false, 1, -1, 0); err != nil {
		t.Fatal(err)
	}
	got, _ := img.Read(0, 9)
	want := []byte{1, 2, 3, 7, 8, 9, 0, 0, 0}
	if !bytes.Equal(got, want) {
		t.Fatalf("quitar fila: got=%v want=%v", got, want)
	}
}

func TestProyectoPropsKFCSVYTraducir(t *testing.T) {
	a1 := uint64(0x100)
	ecu := &Ecu{
		Nombre: "ECU_TEST",
		Caracteristicas: []Characteristic{
			{Nombre: "KF_Druck_Max", Address: &a1, Format: FormatUWord, Unit: "mbar"},
			{Nombre: "KF_Temp_Min", Address: &a1, Format: FormatUByte, Unit: "C"},
		},
	}
	img := DesdeBin([]byte{1, 2, 3, 4}, 0)
	props := ExtraerPropiedadesProyecto(ecu, img)
	if props.Nombre != "ECU_TEST" || props.NumCaracterist != 2 || props.BinarioBytes != 4 {
		t.Fatalf("props inesperadas: %+v", props)
	}

	csvIn := "nombre,direccion,unidad,descripcion\nKF_Druck_Max,0x100,bar,Presion\nKF_Nuevo,0x200,rpm,Nuevo\n"
	res, err := ActualizarKFDesdeCSV(ecu, csvIn)
	if err != nil {
		t.Fatal(err)
	}
	if len(res) != 2 || res[0].Estado != "actualizada" || res[1].Estado != "nueva" {
		t.Fatalf("KF CSV inesperado: %+v", res)
	}

	tr := TraducirTextosMapas(ecu, map[string]string{"Druck": "Presion", "Temp": "Temperatura"})
	if len(tr) != 2 || tr[0].Traducido != "KF_Presion_Max" || !tr[0].Cambiado {
		t.Fatalf("traduccion inesperada: %+v", tr)
	}
}
