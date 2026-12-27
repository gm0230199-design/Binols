package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestContrato474Tanda5Completo111Comandos(t *testing.T) {
	allHelp := ayuda474Texto + ayuda474Tanda2 + ayuda474Tanda3 + ayuda474Tanda4 + ayuda474Tanda5
	seen := map[string]bool{}
	for _, line := range strings.Split(allHelp, "\n") {
		if strings.HasPrefix(line, "  ") && !strings.HasPrefix(line, "    ") {
			fields := strings.Fields(line)
			if len(fields) > 0 {
				seen[fields[0]] = true
			}
		}
	}
	if len(seen) != 111 {
		t.Fatalf("esperaba 111 comandos en --help-474, encontrados %d", len(seen))
	}

	dir := t.TempDir()
	binA := filepath.Join(dir, "a.bin")
	binB := filepath.Join(dir, "b.bin")
	binOut := filepath.Join(dir, "out.bin")
	ses := filepath.Join(dir, "hw.json")
	a2l := filepath.Join(dir, "m.a2l")
	vis := filepath.Join(dir, "vis.json")
	snap := filepath.Join(dir, "snap.json")

	raw := make([]byte, 256)
	for i := range raw {
		raw[i] = byte(i)
	}
	if err := os.WriteFile(binA, raw, 0644); err != nil {
		t.Fatal(err)
	}
	a2lSrc := `/begin PROJECT P ""
/begin MODULE M ""
/begin CHARACTERISTIC MAP1 "M1" VALUE 0x20 __UWORD_S 0 NO_COMPU_METHOD 0 65535
/end CHARACTERISTIC
/end MODULE
/end PROJECT
`
	if err := os.WriteFile(a2l, []byte(a2lSrc), 0644); err != nil {
		t.Fatal(err)
	}

	casos := [][]string{
		{"hw-hersteller", ses, "--fabricante", "EVC", "--interfaz", "OLS300"},
		{"hw-bdm-leer", binA, "--salida", binB, "--offset", "0x0", "--bytes", "256"},
		{"hw-bdm-comparar", binA, binB},
		{"hw-bdm-borrar", binB, "--inicio", "0x10", "--bytes", "16", "--relleno", "0xFF", "--salida", binOut},
		{"hw-bdm-borrar", binOut, "--solo-test"},
		{"hw-bdm-programar", binA, binB, "--verificar"},
		{"hw-bdm-info", binA, "--sesion", ses},
		{"hw-bsl-leer", binA, "--salida", binOut},
		{"hw-bsl-programar", binA, binB, "--verificar"},
		{"hw-bsl-comparar", binA, binB},
		{"hw-bsl-info", binA, "--sesion", ses},
		{"hw-eprom-leer", binA, "--chip", "27C256", "--salida", binOut},
		{"hw-eprom-parametros", ses, "--chip", "29F800", "--bus", "16", "--vpp", "5.0V"},
		{"hw-eprom-programar", binA, binOut, "--verificar"},
		{"hw-eprom-comparar", binA, binOut},
		{"hw-eprom-opciones", ses, "--verificar", "true", "--swap", "false", "--blanco", "0xFF"},
		{"hw-eprom-borrar", binOut, "--solo-test"},
		{"hw-lineas-permutar", binA, "--addr", "1,0,2,3,4,5,6,7", "--data", "7,6,5,4,3,2,1,0", "--salida", binOut},
		{"hw-sim-cargar", ses, binA, "--offset", "0x0"},
		{"hw-sim-version", ses},
		{"hw-sim-propiedades", ses, "--offset", "0x0", "--realtime", "true"},
		{"hw-sim-automark", ses, "--activar"},
		{"hw-sim-accesos-check", ses, a2l, "--agregar", "0x20:2:5"},
		{"hw-sim-accesos-nav", ses, "--siguiente"},
		{"hw-visualizer", ses, binA, "--salida", vis},
		{"hw-sim-realtime-export", ses, "--salida", snap},
		{"hw-sim-accesos-nav", ses, "--limpiar"},
	}
	for _, c := range casos {
		code, ok := runContrato474(c[0], c[1:])
		if !ok || code != 0 {
			t.Fatalf("comando %v fallo: ok=%v code=%d", c, ok, code)
		}
	}
}
