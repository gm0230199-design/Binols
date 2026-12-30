//go:build windows

package main

import (
	"path/filepath"
	"strings"
	"testing"

	"binols"
)

// T1: Pulsar Enter sobre una selección múltiple en Tabla 2D debe conservar el rango completo
// al abrir el editor inline y editar TODAS las celdas seleccionadas.
func TestV725_T1_EnterPreservesMultiCellSelection(t *testing.T) {
	raw := make([]byte, 256)
	for i := 0; i < 16; i++ {
		raw[0x20+i] = 100
	}
	addr := uint64(0x20)
	ecu := &binols.Ecu{
		Nombre: "T1",
		Caracteristicas: []binols.Characteristic{{
			Nombre:    "MAP4x4",
			Address:   &addr,
			Format:    binols.FormatUByte,
			ByteOrder: "MSB_FIRST",
			Dims:      []int{4, 4},
		}},
		CompuMethods: map[string]binols.CompuMethod{},
	}
	g := &guiAppState{
		img:         &binols.MemoryImage{Segmentos: []binols.Segmento{{Inicio: 0, Bytes: raw}}},
		imgOrig:     append([]byte(nil), raw...),
		ecu:         ecu,
		selCharIdx:  0,
		gridTotalR:  4,
		gridTotalC:  4,
		gridRows:    4,
		gridCols:    4,
		gridCellW:   48,
		gridCellH:   24,
		selRowStart: 0,
		selColStart: 0,
		selRow:      1,
		selCol:      2,
	}
	// Simular comprobación de preservación (sin HWND físico): el rango seleccionado [0,0..1,2] son 6 celdas
	r0, c0, r1, c1 := g.rango2DSeleccionado()
	if r0 != 0 || c0 != 0 || r1 != 1 || c1 != 2 {
		t.Fatalf("rango inicial inesperado: %d,%d..%d,%d", r0, c0, r1, c1)
	}
	// Aplicar expresión "+10" como al confirmar Enter inline
	g.aplicarValorEditadoTexto("+10")
	// Verificar que TODAS las 6 celdas cambiaron de 100 a 110 y las demás siguen en 100
	for r := 0; r < 4; r++ {
		for c := 0; c < 4; c++ {
			got := g.img.Segmentos[0].Bytes[0x20+r*4+c]
			want := byte(100)
			if r <= 1 && c <= 2 {
				want = 110
			}
			if got != want {
				t.Fatalf("celda [%d,%d]: esperado %d, obtenido %d", r, c, want, got)
			}
		}
	}
}

// T2: hitByteLen calcula la longitud exacta del hallazgo (ASCII, Hex y Decimal) para resaltar todo el rango en Hexdump.
func TestV725_T2_ValueSearchHitByteLenAndRange(t *testing.T) {
	dlg := &valueSearchDialogState{fmtIdx: 0}
	if n := dlg.hitByteLen(binols.ValueSearchHit{HexBytes: "42 4F 53 43 48"}); n != 5 {
		t.Fatalf("longitud esperada para 'BOSCH' (5 B), obtenida %d", n)
	}
	if n := dlg.hitByteLen(binols.ValueSearchHit{HexBytes: "03 02 04 05 0C 0D"}); n != 6 {
		t.Fatalf("longitud esperada para 3x16-bit (6 B), obtenida %d", n)
	}
	g := &guiAppState{
		img: &binols.MemoryImage{Segmentos: []binols.Segmento{{Inicio: 0, Bytes: make([]byte, 512)}}},
	}
	if !g.irADireccionConRangoGUI(0x40, 0x44, true) {
		t.Fatalf("irADireccionConRangoGUI debe tener éxito")
	}
	if !g.hexSearchHlValid || g.hexSearchHlStart != 0x40 || g.hexSearchHlEnd != 0x44 {
		t.Fatalf("resaltado de búsqueda en Hexdump incorrecto: valid=%v [0x%X..0x%X]", g.hexSearchHlValid, g.hexSearchHlStart, g.hexSearchHlEnd)
	}
}

// T3: buscarMapaEnDireccionHex localiza el mapa propietario de una dirección en Hexdump para abrirlo en 1 clic/doble clic.
func TestV725_T3_HexMapLookup(t *testing.T) {
	a0, a1 := uint64(0x100), uint64(0x200)
	g := &guiAppState{
		img: &binols.MemoryImage{Segmentos: []binols.Segmento{{Inicio: 0, Bytes: make([]byte, 1024)}}},
		ecu: &binols.Ecu{
			Caracteristicas: []binols.Characteristic{
				{Nombre: "M0", Address: &a0, Format: binols.FormatUByte, Dims: []int{4, 4}},
				{Nombre: "M1", Address: &a1, Format: binols.FormatUWord, Dims: []int{2, 4}},
			},
		},
	}
	if idx := g.buscarMapaEnDireccionHex(0x105); idx != 0 {
		t.Fatalf("esperado índice 0 para 0x105, obtenido %d", idx)
	}
	if idx := g.buscarMapaEnDireccionHex(0x20E); idx != 1 {
		t.Fatalf("esperado índice 1 para 0x20E, obtenido %d", idx)
	}
	if idx := g.buscarMapaEnDireccionHex(0x050); idx != -1 {
		t.Fatalf("esperado -1 fuera de mapas, obtenido %d", idx)
	}
}

// T5: limpiarDescripcionHeaderMapa prepara la descripción DAMOS completa para la barra superior sin duplicar el ID ni [Carpeta].
func TestV725_T5_CleanHeaderDAMOSDescription(t *testing.T) {
	got := limpiarDescripcionHeaderMapa("CDHSHE", "Codewort Heizung Sonde hinter Kat [Catalyst]")
	if got != "Codewort Heizung Sonde hinter Kat" {
		t.Fatalf("descripción limpia inesperada: %q", got)
	}
	if dup := limpiarDescripcionHeaderMapa("KFZW", "KFZW"); dup != "" {
		t.Fatalf("no debe duplicar nombre idéntico, obtenido %q", dup)
	}
}

// T8: Autodetección de proyecto existente/similar en biblioteca local (.bproj) por CRC32 exacto y por similitud de bytes/SW.
func TestV725_T8_AutoDetectSimilarLocalProject(t *testing.T) {
	dir := t.TempDir()
	orig := make([]byte, 4096)
	for i := range orig {
		orig[i] = byte((i*37 + 11) & 0xFF)
	}
	a0 := uint64(0x100)
	prj := binols.NuevoProyectoBinols("Audi_A4_ME75", "a4.bin", "a4.a2l", orig, 0, &binols.Ecu{
		Nombre: "ME7.5",
		Caracteristicas: []binols.Characteristic{
			{Nombre: "KFZWOP", Address: &a0, Format: binols.FormatUByte, Dims: []int{8, 8}},
		},
	})
	prj.Metadata.Vehicle = "Audi A4 1.8T"
	prj.Metadata.SWNumber = "06A906032MJ"
	pPath := filepath.Join(dir, "Audi_A4_ME75.bproj")
	if err := binols.GuardarProyectoBProj(pPath, prj); err != nil {
		t.Fatalf("error guardando proyecto de prueba: %v", err)
	}

	// Caso 1: Binario idéntico -> ExactMatch 100%
	mExact := buscarProyectoSimilarEnBiblioteca(orig, "06A906032MJ", "ME7.5", dir)
	if mExact == nil || !mExact.ExactMatch || mExact.Score != 100 || mExact.MapCount != 1 {
		t.Fatalf("se esperaba coincidencia exacta 100%%, obtenido: %+v", mExact)
	}

	// Caso 2: Binario modificado ligeramente (99% idéntico) -> similar detectado (>=75%)
	mod := append([]byte(nil), orig...)
	mod[0x120] ^= 0x55
	mod[0x121] ^= 0xAA
	mSim := buscarProyectoSimilarEnBiblioteca(mod, "06A906032MJ", "ME7.5", dir)
	if mSim == nil || mSim.ExactMatch || mSim.Score < 90 {
		t.Fatalf("se esperaba coincidencia similar >=90%%, obtenido: %+v", mSim)
	}
}

// T9: resolverObjetivoContextoLista usa el mapa del clic derecho sin modificar g.selCharIdx.
func TestV725_T9_RightClickContextTargetDoesNotSwitchActiveMap(t *testing.T) {
	g := &guiAppState{
		ecu: &binols.Ecu{
			Caracteristicas: []binols.Characteristic{
				{Nombre: "ActiveMap"},
				{Nombre: "RightClickedMap"},
			},
		},
		selCharIdx:         0,
		listContextCharIdx: 1,
	}
	target := g.resolverObjetivoContextoLista()
	if target != 1 {
		t.Fatalf("esperado objetivo 1 (clic derecho), obtenido %d", target)
	}
	if g.selCharIdx != 0 {
		t.Fatalf("selCharIdx NO debe cambiar tras clic derecho, obtenido %d", g.selCharIdx)
	}
	if g.listContextCharIdx != -1 {
		t.Fatalf("listContextCharIdx debe limpiarse tras consumirse, obtenido %d", g.listContextCharIdx)
	}
}

// T11a + T12: Diálogos de archivo en inglés sin fugas de español + traducciones italianas completas en Project Properties.
func TestV725_T11a_T12_FileDialogsEnglishAndItalianProjProps(t *testing.T) {
	prevLang := activeLang
	defer func() { activeLang = prevLang }()

	activeLang = "en"
	for _, k := range []string{"dlg_open_def", "dlg_open_bin", "dlg_save_bin_as", "flt_ecu_defs", "flt_ecu_imgs", "flt_all"} {
		v := tr(k, "")
		if v == "" || strings.Contains(strings.ToLower(v), "todos") || strings.Contains(strings.ToLower(v), "abrir") || strings.Contains(strings.ToLower(v), "guardar") {
			t.Fatalf("clave de diálogo '%s' en EN contiene español o está vacía: %q", k, v)
		}
	}

	activeLang = "it"
	for _, k := range []string{"pp_tab_veh", "pp_tab_crm", "pp_tab_notes", "pp_cust_name", "pp_btn_save", "pp_on_import_on", "ecu_generic"} {
		v := tr(k, "")
		if v == "" || v == i18nTable["en"][k] {
			t.Fatalf("clave italiana '%s' no traducida (sigue en inglés): %q", k, v)
		}
	}
}

func TestV725_RecentChipDistinguishesPotentialMaps(t *testing.T) {
	a1 := uint64(0x0D63C0)
	a2 := uint64(0x0255E0)
	c1 := binols.Characteristic{Nombre: "Statistical 16 (16x16) @ 0xD63C0", Address: &a1, EsPotencial: true}
	c2 := binols.Characteristic{Nombre: "Statistical 16 (16x16) @ 0x255E0", Address: &a2, EsPotencial: true}
	l1 := formatRecentChipLabel(&c1, a1, true)
	l2 := formatRecentChipLabel(&c2, a2, true)
	if l1 == l2 {
		t.Fatalf("los chips MRU de mapas potenciales deben distinguirse por dirección, ambos dieron %q", l1)
	}
	if !strings.Contains(l1, "D63C0") || !strings.Contains(l2, "255E0") {
		t.Fatalf("chips MRU inesperados: %q vs %q", l1, l2)
	}
}
