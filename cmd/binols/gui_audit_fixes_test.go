//go:build windows

package main

import (
	"encoding/binary"
	"strings"
	"testing"

	"binols"
)

func TestEmbeddedPackAutoConnectAndPluginsEnglishI18n(t *testing.T) {
	// 1. Pack oficial v3 embebido + clave Ed25519 de fábrica (cero configuración manual)
	eng := binols.NewBootstrappedNeuralEngine()
	tmpDir := t.TempDir()
	store, pack, err := binols.InitDefaultCompatStoreAndPack(tmpDir, eng)
	if err != nil {
		t.Fatalf("InitDefaultCompatStoreAndPack falló: %v", err)
	}
	if store == nil || pack == nil || pack.Manifest.PackVersion < 3 {
		t.Fatalf("se esperaba pack embebido v3 activo, obtenido pack=%+v", pack)
	}
	if eng.ModelVersion() < 3 {
		t.Fatalf("se esperaba modelo neuronal v3 cargado en caliente, obtenido v%d", eng.ModelVersion())
	}
	if len(pack.MapTemplates) < 60 {
		t.Fatalf("se esperaban >=60 plantillas canónicas en pack v3, obtenidas %d", len(pack.MapTemplates))
	}

	// 1a. Segundo arranque debe cargar vía LoadActive sin pisar previous.bpack ni perder LoRA
	eng2 := binols.NewBootstrappedNeuralEngine()
	_, pack2, err := binols.InitDefaultCompatStoreAndPack(tmpDir, eng2)
	if err != nil || pack2 == nil || pack2.Manifest.PackVersion != pack.Manifest.PackVersion {
		t.Fatalf("recarga LoadActive falló: pack=%+v err=%v", pack2, err)
	}

	// 1b. Auto-upgrade de una instalación previa v1 -> v3
	migDir := t.TempDir()
	keys, err := binols.DefaultTrustedPublicKeys()
	if err != nil {
		t.Fatalf("DefaultTrustedPublicKeys error: %v", err)
	}
	oldStore, err := binols.NewCompatStore(migDir, keys)
	if err != nil {
		t.Fatalf("NewCompatStore error: %v", err)
	}
	pOld, err := oldStore.InstallPackBytes(binols.EmbeddedDefaultPackV1)
	if err != nil || pOld.Manifest.PackVersion != 1 {
		t.Fatalf("instalación v1 previa falló: pack=%+v err=%v", pOld, err)
	}
	engMig := binols.NewBootstrappedNeuralEngine()
	_, pUp, err := binols.InitDefaultCompatStoreAndPack(migDir, engMig)
	if err != nil || pUp == nil || pUp.Manifest.PackVersion < 3 {
		t.Fatalf("auto-upgrade v1->v3 falló: pack=%+v err=%v", pUp, err)
	}
	if engMig.ModelVersion() < 3 {
		t.Fatalf("tras auto-upgrade v1->v3 se esperaba ModelVersion>=3, obtenido %d", engMig.ModelVersion())
	}

	// 2. Cero fugas de español en Plugins ECU / Checksum y Verificación cuando activeLang == "en"
	prev := activeLang
	defer func() { activeLang = prev }()
	activeLang = "en"

	raw := make([]byte, 256)
	img := &binols.MemoryImage{Segmentos: []binols.Segmento{{Inicio: 0, Bytes: raw}}}
	addr := uint64(0x10)
	ecu := &binols.Ecu{
		Nombre: "TestECU",
		Caracteristicas: []binols.Characteristic{
			{Nombre: "Boost", Address: &addr, Dims: []int{4, 4}, Format: binols.FormatUWord},
		},
	}
	g := &guiAppState{ecu: ecu, img: img, imgOrig: raw}

	g.mostrarInfoPluginsGUI()
	joined := g.dash.infoTitulo + "\n" + strings.Join(g.dash.infoLineas, "\n") + "\n" + g.statusMsg
	for _, leak := range []string{"perfiles integrados", "Familia", "Descripción", "Soporta además", "Catálogo de plugins"} {
		if strings.Contains(joined, leak) {
			t.Fatalf("fuga de español en mostrarInfoPluginsGUI(en): contiene %q en:\n%s", leak, joined)
		}
	}

	g.ejecutarVerificacion()
	for _, leak := range []string{"comprobadas", "sin tipo", "Verificación:"} {
		if strings.Contains(g.statusMsg, leak) {
			t.Fatalf("fuga de español en ejecutarVerificacion(en): %q", g.statusMsg)
		}
	}

	// 3. Hexdump recorre desde base 0x0 aunque haya mapa seleccionado, y la scrollbar mueve hexScrollOff
	g.selCharIdx = 0
	if got := g.hexOriginAddr(); got != 0 {
		t.Fatalf("hexOriginAddr esperado 0x0 para permitir scroll completo, obtenido 0x%X", got)
	}
	g.tabActiva = 3
	g.vSBTotal = 100
	g.vSBVis = 20
	g.aplicarPosScrollbarVertical(50)
	if g.hexScrollOff != 50*16 {
		t.Fatalf("hexScrollOff esperado %d, obtenido %d", 50*16, g.hexScrollOff)
	}
}

func TestAutoNeuralMapRecognitionAndLoRALearning(t *testing.T) {
	// Construir una imagen binaria EDC17 realista con mapa Bosch II 16-bit Boost (RPM x IQ -> mbar)
	raw := make([]byte, 8192)
	copy(raw[0x20:], []byte("EDC17C46_BOSCH_DIESEL_TEST"))

	// Mapa Bosch II contiguo en 0x200: dimX=8 (RPM), dimY=8 (IQ), axisX[8], axisY[8], data[8x8] (mbar 1000..2450)
	off := 0x200
	binary.LittleEndian.PutUint16(raw[off:], 8)
	off += 2
	binary.LittleEndian.PutUint16(raw[off:], 8)
	off += 2
	rpms := []uint16{800, 1200, 1600, 2000, 2500, 3000, 3800, 4500}
	for _, v := range rpms {
		binary.LittleEndian.PutUint16(raw[off:], v)
		off += 2
	}
	iqs := []uint16{500, 1000, 2000, 3000, 4000, 5000, 6000, 7000} // 5..70 mg/str * 100
	for _, v := range iqs {
		binary.LittleEndian.PutUint16(raw[off:], v)
		off += 2
	}
	dataStart := uint64(off)
	for r := 0; r < 8; r++ {
		for c := 0; c < 8; c++ {
			mbar := uint16(1020 + r*120 + c*75)
			binary.LittleEndian.PutUint16(raw[off:], mbar)
			off += 2
		}
	}

	img := &binols.MemoryImage{Segmentos: []binols.Segmento{{Inicio: 0, Bytes: raw}}}
	eng := binols.NewBootstrappedNeuralEngine()
	if _, _, err := binols.InitDefaultCompatStoreAndPack(t.TempDir(), eng); err != nil {
		t.Fatalf("InitDefaultCompatStoreAndPack (v2) falló: %v", err)
	}

	// 1. Detección automática con Motor Neuronal
	ecu := binols.DetectarMapasPotencialesConMotor(img, "edc17_test.bin", 64, eng)
	if ecu == nil || len(ecu.Caracteristicas) == 0 {
		t.Fatalf("se esperaban mapas potenciales detectados con Motor Neuronal")
	}
	nnTagged := 0
	for _, c := range ecu.Caracteristicas {
		if strings.Contains(c.NotaOrigen, "[NN ") {
			nnTagged++
			ci := binols.ClasificarMapa(c)
			if ci.Cat == binols.CatGeneral {
				t.Errorf("mapa etiquetado por NN %q debería tener badge semántico != CatGeneral, obtenido %+v", c.Nombre, ci)
			}
		}
	}
	if nnTagged == 0 {
		t.Fatalf("ningún mapa potencial fue clasificado por el Motor Neuronal; mapas=%+v", ecu.Caracteristicas)
	}

	// 2. Categoría SOI/Injection no debe caer en Ignition
	if ci := binols.ClasificarMapa(binols.Characteristic{Nombre: "Injection SOI / Timing (16x16) [NN 82%]", Dims: []int{16, 16}}); ci.Cat != binols.CatInyeccion || ci.Tag != "INJ" {
		t.Fatalf("Injection SOI clasificado mal: %+v", ci)
	}

	// 3. Confirmación de mapa (F2/K) debe extraer clases supervisadas reales (!= -1) y entrenar LoRA
	perfil := binols.DetectarPerfilECU(raw)
	addr := dataStart
	ch := binols.Characteristic{
		Nombre:    "Boost Target 8x8",
		Address:   &addr,
		Format:    binols.FormatUWord,
		ByteOrder: "MSB_FIRST",
		Dims:      []int{8, 8},
		Unit:      "mbar",
	}
	ecuCls, mapCls, fmtCls := binols.InferirClasesParaAprendizaje(ch, perfil)
	if ecuCls <= 0 || mapCls != 3 || fmtCls != 1 {
		t.Fatalf("clases supervisadas inesperadas: ecu=%d map=%d fmt=%d", ecuCls, mapCls, fmtCls)
	}
	before := len(eng.PendingFindings())
	if ok := binols.AprenderMapaConfirmadoConImagen(img, ch, perfil, eng); !ok {
		t.Fatalf("AprenderMapaConfirmadoConImagen devolvió false")
	}
	after := len(eng.PendingFindings())
	if after != before+1 {
		t.Fatalf("se esperaba +1 FindingRecord en cola LoRA, antes=%d despues=%d", before, after)
	}
	rec := eng.PendingFindings()[after-1]
	if rec.MapClass != 3 || rec.FormatClass != 1 || rec.Features[0] == 0 {
		t.Fatalf("FindingRecord con características/clases incompletas: %+v", rec)
	}
}
