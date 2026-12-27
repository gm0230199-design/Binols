package main

import (
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"

	"binols"
)

const ayuda474Tanda3 = `
TANDA 3 — Ansicht (20):
  vista-barras <estado.view.json> [--mostrar|--ocultar]
      Alterna o consulta visibilidad de barras de simbolos (Symbolleisten)
  vista-estado <estado.view.json> [--mostrar|--ocultar]
      Alterna o consulta visibilidad de barra de estado (Statusleiste)
  vista-origen-izq <estado.view.json> [--paso N]
      Desplaza el origen de la vista a la izquierda (Anfang nach links)
  vista-origen-der <estado.view.json> [--paso N]
      Desplaza el origen de la vista a la derecha (Anfang nach rechts)
  vista-mas-cols <estado.view.json> [--paso N]
      Aumenta el numero de columnas visibles (Mehr Spalten)
  vista-menos-cols <estado.view.json> [--paso N]
      Reduce el numero de columnas visibles (Weniger Spalten)
  vista-porcentaje <bin_mod> <bin_ori> <dir> <bytes> [--modo pct|diff|abs]
      Calcula comparacion porcentual/diferencial del rango (Prozent & Co.)
  vista-lado-derecho <estado.view.json> <texto|ascii|diff|oculto>
      Configura el panel derecho de la vista (Rechte Seite)
  vista-zoom <estado.view.json> [--factor F]
      Aumenta el factor de zoom (Zoom)
  vista-escala-100 <estado.view.json>
      Restablece el zoom al 100% (Masstab 100%)
  vista-unzoom <estado.view.json> [--factor F]
      Reduce el factor de zoom (Unzoom)
  vista-trazo <estado.view.json> <puntos|lineas|superficie>
      Configura modo puntos/lineas/superficie (Punkte verbinden / Flachen fullen)
  vista-marcadores-fila <estado.view.json> [--mostrar|--ocultar]
      Alterna marcadores de fila (Zeilenmarker anzeigen)
  diff-primero <bin_a> <bin_b>
      Localiza la primera diferencia entre dos binarios (Unterschiede - erster)
  diff-anterior <bin_a> <bin_b> --desde <dir>
      Localiza la diferencia anterior a <dir> (Unterschiede - vorheriger)
  diff-siguiente <bin_a> <bin_b> --desde <dir>
      Localiza la diferencia siguiente a <dir> (Unterschiede - nachster)
  diff-ultimo <bin_a> <bin_b>
      Localiza la ultima diferencia entre dos binarios (Unterschiede - letzter)
  vista-ref-version <estado.view.json> <ruta_bin_ref>
      Selecciona la version de referencia (Referenzversion wahlen)
  vista-acoplar <estado.view.json> [--activar|--desactivar] [--grupo G]
      Acopla o desacopla ventanas sincronizadas (Fenster koppeln)
  vista-optimizar-rango <bin> <dir> <count> <tipo> [--order be|le]
      Calcula el rango optimo de valores del bloque (Wertebereich optimieren)
`

func runContrato474Tanda3(cmd string, args []string) (int, bool) {
	switch cmd {
	case "vista-barras":
		return cmdVistaToggle(args, "barras"), true
	case "vista-estado":
		return cmdVistaToggle(args, "estado"), true
	case "vista-origen-izq":
		return cmdVistaOrigen(args, false), true
	case "vista-origen-der":
		return cmdVistaOrigen(args, true), true
	case "vista-mas-cols":
		return cmdVistaCols(args, true), true
	case "vista-menos-cols":
		return cmdVistaCols(args, false), true
	case "vista-porcentaje":
		return cmdVistaPorcentaje(args), true
	case "vista-lado-derecho":
		return cmdVistaLadoDerecho(args), true
	case "vista-zoom":
		return cmdVistaZoom(args, "in"), true
	case "vista-escala-100":
		return cmdVistaZoom(args, "reset"), true
	case "vista-unzoom":
		return cmdVistaZoom(args, "out"), true
	case "vista-trazo":
		return cmdVistaTrazo(args), true
	case "vista-marcadores-fila":
		return cmdVistaToggle(args, "marcadores"), true
	case "diff-primero":
		return cmdDiffNav(args, "primero"), true
	case "diff-anterior":
		return cmdDiffNav(args, "anterior"), true
	case "diff-siguiente":
		return cmdDiffNav(args, "siguiente"), true
	case "diff-ultimo":
		return cmdDiffNav(args, "ultimo"), true
	case "vista-ref-version":
		return cmdVistaRefVersion(args), true
	case "vista-acoplar":
		return cmdVistaAcoplar(args), true
	case "vista-optimizar-rango":
		return cmdVistaOptimizarRango(args), true
	default:
		return runContrato474Tanda4(cmd, args)
	}
}

func hasFlag(args []string, name string) bool {
	for _, a := range args {
		if a == name {
			return true
		}
	}
	return false
}

func cmdVistaToggle(args []string, campo string) int {
	pos := posArgsSinFlags(args, map[string]bool{})
	if len(pos) < 1 {
		return errExit("uso: vista-<barras|estado|marcadores-fila> <estado.view.json> [--mostrar|--ocultar]")
	}
	v, err := binols.CargarEstadoVista(pos[0])
	if err != nil {
		return errExit(err.Error())
	}
	setVal := func(cur bool) bool {
		if hasFlag(args, "--mostrar") {
			return true
		}
		if hasFlag(args, "--ocultar") {
			return false
		}
		return !cur
	}
	var nuevo bool
	switch campo {
	case "barras":
		v.MostrarBarras = setVal(v.MostrarBarras)
		nuevo = v.MostrarBarras
	case "estado":
		v.MostrarEstado = setVal(v.MostrarEstado)
		nuevo = v.MostrarEstado
	case "marcadores":
		v.MarcadoresFila = setVal(v.MarcadoresFila)
		nuevo = v.MarcadoresFila
	}
	if err := binols.GuardarEstadoVista(pos[0], v); err != nil {
		return errExit(err.Error())
	}
	fmt.Printf("vista.%s=%v\n", campo, nuevo)
	return 0
}

func cmdVistaOrigen(args []string, derecha bool) int {
	pos := posArgsSinFlags(args, map[string]bool{"--paso": true})
	if len(pos) < 1 {
		return errExit("uso: vista-origen-izq|der <estado.view.json> [--paso N]")
	}
	paso := uint64(1)
	if s, ok := flagRawValor(args, "--paso"); ok {
		if p, err := parseUint64Arg(s); err == nil && p > 0 {
			paso = p
		}
	}
	v, err := binols.CargarEstadoVista(pos[0])
	if err != nil {
		return errExit(err.Error())
	}
	if derecha {
		v.Origen += paso
	} else {
		if v.Origen >= paso {
			v.Origen -= paso
		} else {
			v.Origen = 0
		}
	}
	if err := binols.GuardarEstadoVista(pos[0], v); err != nil {
		return errExit(err.Error())
	}
	fmt.Printf("vista.origen=0x%X\n", v.Origen)
	return 0
}

func cmdVistaCols(args []string, mas bool) int {
	pos := posArgsSinFlags(args, map[string]bool{"--paso": true})
	if len(pos) < 1 {
		return errExit("uso: vista-mas-cols|menos-cols <estado.view.json> [--paso N]")
	}
	paso := 1
	if s, ok := flagRawValor(args, "--paso"); ok {
		if p, err := strconv.Atoi(s); err == nil && p > 0 {
			paso = p
		}
	}
	v, err := binols.CargarEstadoVista(pos[0])
	if err != nil {
		return errExit(err.Error())
	}
	if mas {
		v.Columnas += paso
		if v.Columnas > 256 {
			v.Columnas = 256
		}
	} else {
		v.Columnas -= paso
		if v.Columnas < 1 {
			v.Columnas = 1
		}
	}
	if err := binols.GuardarEstadoVista(pos[0], v); err != nil {
		return errExit(err.Error())
	}
	fmt.Printf("vista.columnas=%d\n", v.Columnas)
	return 0
}

func cmdVistaPorcentaje(args []string) int {
	pos := posArgsSinFlags(args, map[string]bool{"--modo": true})
	if len(pos) < 4 {
		return errExit("uso: vista-porcentaje <bin_mod> <bin_ori> <dir> <bytes> [--modo pct|diff|abs]")
	}
	dir, err := parseUint64Arg(pos[2])
	if err != nil {
		return errExit("direccion invalida")
	}
	n, err := strconv.Atoi(pos[3])
	if err != nil || n <= 0 {
		return errExit("bytes invalidos")
	}
	mod, err := binols.LeerImagen(pos[0])
	if err != nil {
		return errExit(err.Error())
	}
	ori, err := binols.LeerImagen(pos[1])
	if err != nil {
		return errExit(err.Error())
	}
	celdas, err := binols.CalcularVistaPorcentaje(mod, ori, dir, n)
	if err != nil {
		return errExit(err.Error())
	}
	modo, _ := flagValor(args, "--modo")
	if modo == "" {
		modo = "pct"
	}
	b, _ := json.MarshalIndent(map[string]any{"modo": modo, "celdas": celdas}, "", "  ")
	fmt.Println(string(b))
	return 0
}

func cmdVistaLadoDerecho(args []string) int {
	if len(args) < 2 {
		return errExit("uso: vista-lado-derecho <estado.view.json> <texto|ascii|diff|oculto>")
	}
	m := strings.ToLower(args[1])
	if m != "texto" && m != "ascii" && m != "diff" && m != "oculto" {
		return errExit("modo invalido (usa texto|ascii|diff|oculto)")
	}
	v, err := binols.CargarEstadoVista(args[0])
	if err != nil {
		return errExit(err.Error())
	}
	v.LadoDerecho = m
	if err := binols.GuardarEstadoVista(args[0], v); err != nil {
		return errExit(err.Error())
	}
	fmt.Printf("vista.lado_derecho=%s\n", v.LadoDerecho)
	return 0
}

func cmdVistaZoom(args []string, accion string) int {
	pos := posArgsSinFlags(args, map[string]bool{"--factor": true})
	if len(pos) < 1 {
		return errExit("uso: vista-zoom|unzoom|escala-100 <estado.view.json> [--factor F]")
	}
	factor := 1.25
	if s, ok := flagRawValor(args, "--factor"); ok {
		if f, err := strconv.ParseFloat(s, 64); err == nil && f > 1.0 {
			factor = f
		}
	}
	v, err := binols.CargarEstadoVista(pos[0])
	if err != nil {
		return errExit(err.Error())
	}
	switch accion {
	case "in":
		v.Zoom = math.Round((v.Zoom*factor)*1000) / 1000
		if v.Zoom > 16.0 {
			v.Zoom = 16.0
		}
	case "out":
		v.Zoom = math.Round((v.Zoom/factor)*1000) / 1000
		if v.Zoom < 0.1 {
			v.Zoom = 0.1
		}
	case "reset":
		v.Zoom = 1.0
	}
	if err := binols.GuardarEstadoVista(pos[0], v); err != nil {
		return errExit(err.Error())
	}
	fmt.Printf("vista.zoom=%.3f\n", v.Zoom)
	return 0
}

func cmdVistaTrazo(args []string) int {
	if len(args) < 2 {
		return errExit("uso: vista-trazo <estado.view.json> <puntos|lineas|superficie>")
	}
	m := strings.ToLower(args[1])
	if m != "puntos" && m != "lineas" && m != "superficie" {
		return errExit("modo trazo invalido (usa puntos|lineas|superficie)")
	}
	v, err := binols.CargarEstadoVista(args[0])
	if err != nil {
		return errExit(err.Error())
	}
	v.ModoTrazo = m
	if err := binols.GuardarEstadoVista(args[0], v); err != nil {
		return errExit(err.Error())
	}
	fmt.Printf("vista.modo_trazo=%s\n", v.ModoTrazo)
	return 0
}

func cmdDiffNav(args []string, modo string) int {
	pos := posArgsSinFlags(args, map[string]bool{"--desde": true})
	if len(pos) < 2 {
		return errExit("uso: diff-<primero|anterior|siguiente|ultimo> <bin_a> <bin_b> [--desde <dir>]")
	}
	var desde uint64
	if modo == "anterior" || modo == "siguiente" {
		s, ok := flagRawValor(args, "--desde")
		if !ok {
			return errExit("falta --desde <dir>")
		}
		var err error
		desde, err = parseUint64Arg(s)
		if err != nil {
			return errExit("--desde invalido")
		}
	}
	a, err := binols.LeerImagen(pos[0])
	if err != nil {
		return errExit(err.Error())
	}
	b, err := binols.LeerImagen(pos[1])
	if err != nil {
		return errExit(err.Error())
	}
	addr, total, found, err := binols.NavegarDiferencia(a, b, modo, desde)
	if err != nil {
		return errExit(err.Error())
	}
	if !found {
		fmt.Printf("sin diferencia (%s, total=%d)\n", modo, total)
		return 1
	}
	fmt.Printf("0x%X\t(total=%d)\n", addr, total)
	return 0
}

func cmdVistaRefVersion(args []string) int {
	if len(args) < 2 {
		return errExit("uso: vista-ref-version <estado.view.json> <ruta_bin_ref>")
	}
	v, err := binols.CargarEstadoVista(args[0])
	if err != nil {
		return errExit(err.Error())
	}
	v.ReferenciaVersion = args[1]
	if err := binols.GuardarEstadoVista(args[0], v); err != nil {
		return errExit(err.Error())
	}
	fmt.Printf("vista.referencia_version=%s\n", v.ReferenciaVersion)
	return 0
}

func cmdVistaAcoplar(args []string) int {
	pos := posArgsSinFlags(args, map[string]bool{"--grupo": true})
	if len(pos) < 1 {
		return errExit("uso: vista-acoplar <estado.view.json> [--activar|--desactivar] [--grupo G]")
	}
	v, err := binols.CargarEstadoVista(pos[0])
	if err != nil {
		return errExit(err.Error())
	}
	if hasFlag(args, "--activar") {
		v.Acoplado = true
	} else if hasFlag(args, "--desactivar") {
		v.Acoplado = false
	} else {
		v.Acoplado = !v.Acoplado
	}
	if g, ok := flagRawValor(args, "--grupo"); ok {
		v.GrupoAcoplado = g
	}
	if err := binols.GuardarEstadoVista(pos[0], v); err != nil {
		return errExit(err.Error())
	}
	fmt.Printf("vista.acoplado=%v grupo=%s\n", v.Acoplado, v.GrupoAcoplado)
	return 0
}

func cmdVistaOptimizarRango(args []string) int {
	pos := posArgsSinFlags(args, map[string]bool{"--order": true})
	if len(pos) < 4 {
		return errExit("uso: vista-optimizar-rango <bin> <dir> <count> <tipo> [--order be|le]")
	}
	dir, err := parseUint64Arg(pos[1])
	if err != nil {
		return errExit("direccion invalida")
	}
	count, err := strconv.Atoi(pos[2])
	if err != nil || count <= 0 {
		return errExit("count invalido")
	}
	img, err := binols.LeerImagen(pos[0])
	if err != nil {
		return errExit(err.Error())
	}
	res, err := binols.OptimizarRangoValores(img, dir, count, binols.ParseValueFormat(pos[3]), esBigEndianFlag(args))
	if err != nil {
		return errExit(err.Error())
	}
	b, _ := json.MarshalIndent(res, "", "  ")
	fmt.Println(string(b))
	return 0
}
