package main

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"

	"binols"
)

const ayuda474Tanda2 = `
TANDA 2 — Suchen (10) y Selektion (9):
  buscar-seleccion <bin> <dir> <bytes> [--inicio A] [--fin B] [--limite N]
      Busca ocurrencias exactas del bloque seleccionado (Suchen -> Selektion)
  buscar-atras <bin> <patron_hex_o_txt> --desde <dir> [--texto]
      Busca la ocurrencia anterior hacia atras (Zuruck suchen)
  buscar-mapas-bg <bin> [--min-celdas N] [--limite N] [--salida f.json]
      Reinicia busqueda heuristica de mapas en segundo plano (Hintergrund-Kennfeldsuche)
  comentario-anterior <ruta.comm.json> --desde <dir>
      Muestra el comentario anterior a <dir> (Vorheriger Kommentar)
  comentario-siguiente <ruta.comm.json> --desde <dir>
      Muestra el comentario siguiente a <dir> (Nachster Kommentar)
  comentario-set <ruta.comm.json> <dir> <texto>
      Inserta o edita un comentario en <dir> (Kommentar einfugen / bearbeiten)
  comentario-del <ruta.comm.json> <dir>
      Elimina el comentario en <dir> (Kommentar loschen)
  marcador-anterior <ruta.mark.json> --desde <dir>
      Muestra el marcador anterior a <dir> (Vorheriger Marker)
  marcador-siguiente <ruta.mark.json> --desde <dir>
      Muestra el marcador siguiente a <dir> (Nachster Marker)
  marcador-toggle <ruta.mark.json> <dir> [etiqueta]
      Inserta o elimina un marcador en <dir> (Marker Einfugen/Loschen)
  seleccion-invertir <ruta.sel.json> <pantalla_ini> <pantalla_fin>
      Invierte la seleccion en la ventana de pantalla (Bildschirmselektion umkehren)
  seleccion-crear <ruta.sel.json> <inicio> <fin> [--modo lineal|bloque|columnas]
      Crea una nueva seleccion (Selektion erzeugen)
  seleccion-restaurar <ruta.sel.json>
      Restaura la ultima seleccion guardada (Letzte Selektion wiederherstellen)
  seleccion-original <bin_mod> <bin_ori> <ruta.sel.json> [--historial f] [--salida f]
      Restaura los bytes originales en los rangos seleccionados (Selektion -> Original)
  seleccion-a-mapa <bin> <ruta.sel.json> <filas> <cols> <tipo> [--nombre N] [--salida f.json]
      Crea una definicion de mapa desde la seleccion (Selektion -> Kennfeld)
  seleccion-guardar <ruta.sel.json> <destino.json>
      Guarda/exporta el estado de seleccion (Selektion -> Speichern)
  seleccion-modo <ruta.sel.json> <lineal|bloque|columnas>
      Cambia el modo de seleccion (Selektionsmodus)
  seleccion-inicio <ruta.sel.json> <dir>
      Fija la direccion inicial de la seleccion (Selektion Anfang)
  seleccion-fin <ruta.sel.json> <dir>
      Fija la direccion final de la seleccion (Selektion Ende)
`

func runContrato474Tanda2(cmd string, args []string) (int, bool) {
	switch cmd {
	case "buscar-seleccion":
		return cmdBuscarSeleccion(args), true
	case "buscar-atras":
		return cmdBuscarAtras(args), true
	case "buscar-mapas-bg":
		return cmdBuscarMapasBG(args), true
	case "comentario-anterior":
		return cmdAnotacionNav(args, false, "comentario"), true
	case "comentario-siguiente":
		return cmdAnotacionNav(args, true, "comentario"), true
	case "comentario-set":
		return cmdComentarioSet(args), true
	case "comentario-del":
		return cmdComentarioDel(args), true
	case "marcador-anterior":
		return cmdAnotacionNav(args, false, "marcador"), true
	case "marcador-siguiente":
		return cmdAnotacionNav(args, true, "marcador"), true
	case "marcador-toggle":
		return cmdMarcadorToggle(args), true
	case "seleccion-invertir":
		return cmdSeleccionInvertir(args), true
	case "seleccion-crear":
		return cmdSeleccionCrear(args), true
	case "seleccion-restaurar":
		return cmdSeleccionRestaurar(args), true
	case "seleccion-original":
		return cmdSeleccionOriginal(args), true
	case "seleccion-a-mapa":
		return cmdSeleccionAMapa(args), true
	case "seleccion-guardar":
		return cmdSeleccionGuardar(args), true
	case "seleccion-modo":
		return cmdSeleccionModo(args), true
	case "seleccion-inicio":
		return cmdSeleccionExtremo(args, true), true
	case "seleccion-fin":
		return cmdSeleccionExtremo(args, false), true
	default:
		return runContrato474Tanda3(cmd, args)
	}
}

func cmdBuscarSeleccion(args []string) int {
	pos := posArgsSinFlags(args, map[string]bool{"--inicio": true, "--fin": true, "--limite": true})
	if len(pos) < 3 {
		return errExit("uso: buscar-seleccion <bin> <dir> <bytes> [--inicio A] [--fin B] [--limite N]")
	}
	dir, err := parseUint64Arg(pos[1])
	if err != nil {
		return errExit("direccion invalida")
	}
	n, err := strconv.Atoi(pos[2])
	if err != nil || n <= 0 {
		return errExit("bytes invalidos")
	}
	img, err := binols.LeerImagen(pos[0])
	if err != nil {
		return errExit(err.Error())
	}
	patron, err := img.Read(dir, n)
	if err != nil {
		return errExit(err.Error())
	}
	var ini, fin uint64
	if s, ok := flagRawValor(args, "--inicio"); ok {
		ini, _ = parseUint64Arg(s)
	}
	if s, ok := flagRawValor(args, "--fin"); ok {
		fin, _ = parseUint64Arg(s)
	}
	limite := 200
	if s, ok := flagRawValor(args, "--limite"); ok {
		if v, err := strconv.Atoi(s); err == nil && v >= 0 {
			limite = v
		}
	}
	hits, err := binols.BuscarOcurrencias(img, patron, ini, fin)
	if err != nil {
		return errExit(err.Error())
	}
	total := len(hits)
	truncado := false
	if limite > 0 && len(hits) > limite {
		hits = hits[:limite]
		truncado = true
	}
	hexHits := make([]string, len(hits))
	for i, h := range hits {
		hexHits[i] = fmt.Sprintf("0x%X", h)
	}
	b, _ := json.MarshalIndent(map[string]any{
		"patron_hex":  hex.EncodeToString(patron),
		"total":       total,
		"mostrados":   len(hexHits),
		"truncado":    truncado,
		"direcciones": hexHits,
	}, "", "  ")
	fmt.Println(string(b))
	return 0
}

func cmdBuscarAtras(args []string) int {
	pos := posArgsSinFlags(args, map[string]bool{"--desde": true})
	if len(pos) < 2 {
		return errExit("uso: buscar-atras <bin> <patron_hex_o_txt> --desde <dir> [--texto]")
	}
	desdeStr, ok := flagRawValor(args, "--desde")
	if !ok {
		return errExit("falta --desde <dir>")
	}
	desde, err := parseUint64Arg(desdeStr)
	if err != nil {
		return errExit("--desde invalido")
	}
	esTexto := false
	for _, a := range args {
		if a == "--texto" {
			esTexto = true
		}
	}
	var patron []byte
	if esTexto {
		patron = []byte(pos[1])
	} else {
		clean := strings.ReplaceAll(strings.TrimSpace(pos[1]), " ", "")
		patron, err = hex.DecodeString(clean)
		if err != nil {
			patron = []byte(pos[1])
		}
	}
	img, err := binols.LeerImagen(pos[0])
	if err != nil {
		return errExit(err.Error())
	}
	addr, found, err := binols.BuscarAtras(img, patron, desde)
	if err != nil {
		return errExit(err.Error())
	}
	if !found {
		fmt.Println("sin coincidencias anteriores")
		return 1
	}
	fmt.Printf("0x%X\n", addr)
	return 0
}

func cmdBuscarMapasBG(args []string) int {
	pos := posArgsSinFlags(args, map[string]bool{"--min-celdas": true, "--limite": true, "--salida": true})
	if len(pos) < 1 {
		return errExit("uso: buscar-mapas-bg <bin> [--min-celdas N] [--limite N] [--salida f.json]")
	}
	minC := 8
	if s, ok := flagRawValor(args, "--min-celdas"); ok {
		if v, err := strconv.Atoi(s); err == nil && v > 0 {
			minC = v
		}
	}
	limite := 200
	if s, ok := flagRawValor(args, "--limite"); ok {
		if v, err := strconv.Atoi(s); err == nil && v >= 0 {
			limite = v
		}
	}
	img, err := binols.LeerImagen(pos[0])
	if err != nil {
		return errExit(err.Error())
	}
	cands := binols.BuscarMapasBackground(img, minC)
	total := len(cands)
	truncado := false
	if limite > 0 && len(cands) > limite {
		cands = cands[:limite]
		truncado = true
	}
	b, _ := json.MarshalIndent(map[string]any{
		"total":      total,
		"mostrados":  len(cands),
		"truncado":   truncado,
		"candidatos": cands,
	}, "", "  ")
	return escribirSalidaOTexto(args, string(b)+"\n")
}

func cmdAnotacionNav(args []string, siguiente bool, tipo string) int {
	pos := posArgsSinFlags(args, map[string]bool{"--desde": true})
	if len(pos) < 1 {
		return errExit(fmt.Sprintf("uso: %s-anterior|siguiente <ruta.json> --desde <dir>", tipo))
	}
	desdeStr, ok := flagRawValor(args, "--desde")
	if !ok {
		return errExit("falta --desde <dir>")
	}
	desde, err := parseUint64Arg(desdeStr)
	if err != nil {
		return errExit("--desde invalido")
	}
	l, err := binols.CargarAnotaciones(pos[0])
	if err != nil {
		return errExit(err.Error())
	}
	var item binols.AnotacionAddr
	var found bool
	if siguiente {
		item, found = l.Siguiente(desde)
	} else {
		item, found = l.Anterior(desde)
	}
	if !found {
		fmt.Printf("sin %s en esa direccion\n", tipo)
		return 1
	}
	fmt.Printf("0x%X\t%s\n", item.Direccion, item.Texto)
	return 0
}

func cmdComentarioSet(args []string) int {
	if len(args) < 3 {
		return errExit("uso: comentario-set <ruta.comm.json> <dir> <texto>")
	}
	dir, err := parseUint64Arg(args[1])
	if err != nil {
		return errExit("direccion invalida")
	}
	l, err := binols.CargarAnotaciones(args[0])
	if err != nil {
		return errExit(err.Error())
	}
	l.Set(dir, strings.Join(args[2:], " "))
	if err := binols.GuardarAnotaciones(args[0], l); err != nil {
		return errExit(err.Error())
	}
	fmt.Printf("Comentario guardado @ 0x%X (%d total)\n", dir, len(l.Items))
	return 0
}

func cmdComentarioDel(args []string) int {
	if len(args) < 2 {
		return errExit("uso: comentario-del <ruta.comm.json> <dir>")
	}
	dir, err := parseUint64Arg(args[1])
	if err != nil {
		return errExit("direccion invalida")
	}
	l, err := binols.CargarAnotaciones(args[0])
	if err != nil {
		return errExit(err.Error())
	}
	ok := l.Delete(dir)
	if err := binols.GuardarAnotaciones(args[0], l); err != nil {
		return errExit(err.Error())
	}
	if !ok {
		fmt.Printf("Sin comentario @ 0x%X\n", dir)
		return 1
	}
	fmt.Printf("Comentario eliminado @ 0x%X (%d restantes)\n", dir, len(l.Items))
	return 0
}

func cmdMarcadorToggle(args []string) int {
	if len(args) < 2 {
		return errExit("uso: marcador-toggle <ruta.mark.json> <dir> [etiqueta]")
	}
	dir, err := parseUint64Arg(args[1])
	if err != nil {
		return errExit("direccion invalida")
	}
	etq := ""
	if len(args) >= 3 {
		etq = strings.Join(args[2:], " ")
	}
	l, err := binols.CargarAnotaciones(args[0])
	if err != nil {
		return errExit(err.Error())
	}
	added := l.Toggle(dir, etq)
	if err := binols.GuardarAnotaciones(args[0], l); err != nil {
		return errExit(err.Error())
	}
	if added {
		fmt.Printf("Marcador insertado @ 0x%X (%d total)\n", dir, len(l.Items))
	} else {
		fmt.Printf("Marcador eliminado @ 0x%X (%d total)\n", dir, len(l.Items))
	}
	return 0
}

func cmdSeleccionCrear(args []string) int {
	pos := posArgsSinFlags(args, map[string]bool{"--modo": true})
	if len(pos) < 3 {
		return errExit("uso: seleccion-crear <ruta.sel.json> <inicio> <fin> [--modo lineal|bloque|columnas]")
	}
	ini, err := parseUint64Arg(pos[1])
	if err != nil {
		return errExit("inicio invalido")
	}
	fin, err := parseUint64Arg(pos[2])
	if err != nil || fin < ini {
		return errExit("fin invalido")
	}
	s, err := binols.CargarSeleccion(pos[0])
	if err != nil {
		return errExit(err.Error())
	}
	s.GuardarComoAnterior()
	if m, ok := flagValor(args, "--modo"); ok {
		s.Modo = m
	}
	s.Rangos = []binols.RangoSeleccion{{Inicio: ini, Fin: fin}}
	if err := binols.GuardarSeleccion(pos[0], s); err != nil {
		return errExit(err.Error())
	}
	fmt.Printf("Seleccion creada [0x%X..0x%X] modo=%s\n", ini, fin, s.Modo)
	return 0
}

func cmdSeleccionInvertir(args []string) int {
	if len(args) < 3 {
		return errExit("uso: seleccion-invertir <ruta.sel.json> <pantalla_ini> <pantalla_fin>")
	}
	wIni, err := parseUint64Arg(args[1])
	if err != nil {
		return errExit("pantalla_ini invalido")
	}
	wFin, err := parseUint64Arg(args[2])
	if err != nil {
		return errExit("pantalla_fin invalido")
	}
	s, err := binols.CargarSeleccion(args[0])
	if err != nil {
		return errExit(err.Error())
	}
	if err := s.InvertirEnVentana(wIni, wFin); err != nil {
		return errExit(err.Error())
	}
	if err := binols.GuardarSeleccion(args[0], s); err != nil {
		return errExit(err.Error())
	}
	fmt.Printf("Seleccion invertida en [0x%X..0x%X]: %d rango(s)\n", wIni, wFin, len(s.Rangos))
	return 0
}

func cmdSeleccionRestaurar(args []string) int {
	if len(args) < 1 {
		return errExit("uso: seleccion-restaurar <ruta.sel.json>")
	}
	s, err := binols.CargarSeleccion(args[0])
	if err != nil {
		return errExit(err.Error())
	}
	if len(s.Anterior) == 0 {
		return errExit("no hay seleccion anterior para restaurar")
	}
	prev := append([]binols.RangoSeleccion(nil), s.Rangos...)
	s.Rangos = append([]binols.RangoSeleccion(nil), s.Anterior...)
	s.Anterior = prev
	if err := binols.GuardarSeleccion(args[0], s); err != nil {
		return errExit(err.Error())
	}
	fmt.Printf("Seleccion restaurada: %d rango(s)\n", len(s.Rangos))
	return 0
}

func cmdSeleccionOriginal(args []string) int {
	pos := posArgsSinFlags(args, map[string]bool{"--historial": true, "--salida": true})
	if len(pos) < 3 {
		return errExit("uso: seleccion-original <bin_mod> <bin_ori> <ruta.sel.json> [--salida f]")
	}
	s, err := binols.CargarSeleccion(pos[2])
	if err != nil {
		return errExit(err.Error())
	}
	if len(s.Rangos) == 0 {
		return errExit("seleccion vacia")
	}
	imgMod, fmtImg, err := binols.LeerImagenConFormato(pos[0])
	if err != nil {
		return errExit(err.Error())
	}
	imgOri, err := binols.LeerImagen(pos[1])
	if err != nil {
		return errExit(err.Error())
	}
	hPath := rutaHistorialDefecto(pos[0], args)
	h, _ := binols.CargarHistorial(hPath)
	total := 0
	for _, r := range s.Rangos {
		n := int(r.Fin - r.Inicio + 1)
		antes, err := imgMod.Read(r.Inicio, n)
		if err != nil {
			return errExit(err.Error())
		}
		ori, err := imgOri.Read(r.Inicio, n)
		if err != nil {
			return errExit(err.Error())
		}
		if err := imgMod.Write(r.Inicio, ori); err != nil {
			return errExit(err.Error())
		}
		if h != nil {
			h.RegistrarCambio("seleccion-original", r.Inicio, antes, ori)
		}
		total += n
	}
	dst, err := guardarImagenDestino(pos[0], imgMod, fmtImg, args)
	if err != nil {
		return errExit(err.Error())
	}
	if h != nil {
		_ = binols.GuardarHistorial(hPath, h)
	}
	fmt.Printf("Restaurados %d bytes de %d rango(s) -> %s\n", total, len(s.Rangos), dst)
	return 0
}

func cmdSeleccionAMapa(args []string) int {
	pos := posArgsSinFlags(args, map[string]bool{"--nombre": true, "--salida": true})
	if len(pos) < 5 {
		return errExit("uso: seleccion-a-mapa <bin> <ruta.sel.json> <filas> <cols> <tipo> [--nombre N] [--salida f.json]")
	}
	img, err := binols.LeerImagen(pos[0])
	if err != nil {
		return errExit(err.Error())
	}
	s, err := binols.CargarSeleccion(pos[1])
	if err != nil {
		return errExit(err.Error())
	}
	filas, err := strconv.Atoi(pos[2])
	if err != nil || filas <= 0 {
		return errExit("filas invalidas")
	}
	cols, err := strconv.Atoi(pos[3])
	if err != nil || cols <= 0 {
		return errExit("cols invalidas")
	}
	nombre, _ := flagRawValor(args, "--nombre")
	def, err := binols.CrearMapaDesdeSeleccion(img, s, nombre, filas, cols, binols.ParseValueFormat(pos[4]))
	if err != nil {
		return errExit(err.Error())
	}
	b, _ := json.MarshalIndent(def, "", "  ")
	return escribirSalidaOTexto(args, string(b)+"\n")
}

func cmdSeleccionGuardar(args []string) int {
	if len(args) < 2 {
		return errExit("uso: seleccion-guardar <ruta.sel.json> <destino.json>")
	}
	s, err := binols.CargarSeleccion(args[0])
	if err != nil {
		return errExit(err.Error())
	}
	if err := binols.GuardarSeleccion(args[1], s); err != nil {
		return errExit(err.Error())
	}
	fmt.Printf("Seleccion guardada en %s (%d rango(s))\n", args[1], len(s.Rangos))
	return 0
}

func cmdSeleccionModo(args []string) int {
	if len(args) < 2 {
		return errExit("uso: seleccion-modo <ruta.sel.json> <lineal|bloque|columnas>")
	}
	modo := strings.ToLower(args[1])
	if modo != "lineal" && modo != "bloque" && modo != "columnas" {
		return errExit("modo invalido (usa lineal|bloque|columnas)")
	}
	s, err := binols.CargarSeleccion(args[0])
	if err != nil {
		return errExit(err.Error())
	}
	s.Modo = modo
	if err := binols.GuardarSeleccion(args[0], s); err != nil {
		return errExit(err.Error())
	}
	fmt.Printf("Modo de seleccion: %s\n", s.Modo)
	return 0
}

func cmdSeleccionExtremo(args []string, esInicio bool) int {
	if len(args) < 2 {
		return errExit("uso: seleccion-inicio|fin <ruta.sel.json> <dir>")
	}
	dir, err := parseUint64Arg(args[1])
	if err != nil {
		return errExit("direccion invalida")
	}
	s, err := binols.CargarSeleccion(args[0])
	if err != nil {
		return errExit(err.Error())
	}
	s.GuardarComoAnterior()
	if len(s.Rangos) == 0 {
		s.Rangos = []binols.RangoSeleccion{{Inicio: dir, Fin: dir}}
	} else if esInicio {
		s.Rangos[0].Inicio = dir
		if s.Rangos[0].Fin < dir {
			s.Rangos[0].Fin = dir
		}
	} else {
		s.Rangos[0].Fin = dir
		if s.Rangos[0].Inicio > dir {
			s.Rangos[0].Inicio = dir
		}
	}
	if err := binols.GuardarSeleccion(args[0], s); err != nil {
		return errExit(err.Error())
	}
	fmt.Printf("Seleccion [0x%X..0x%X]\n", s.Rangos[0].Inicio, s.Rangos[0].Fin)
	return 0
}

var _ = os.WriteFile
