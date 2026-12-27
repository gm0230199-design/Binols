package main

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"

	"binols"
)

const ayuda474Tanda4 = `
TANDA 4 — Sonstiges (3), Fenster (6), Hilfe (4), Bearbeiten rest. (4), Projekt rest. (5):
  actualizaciones-info [--config f.json]
      Muestra estado de version, modulos y modo offline (Updates+Freischaltungen)
  configuracion <ruta.cfg.json> [--set k=v] [--get k] [--listar]
      Lee o actualiza parametros de configuracion local (Konfiguration...)
  calculadora <expresion> [--base dec|hex|bin]
      Evalua expresiones aritmeticas/hex para calibracion (Taschenrechner)
  ventanas-flotantes <sesion.mdi.json> [--mostrar|--ocultar]
      Alterna visibilidad de ventanas flotantes (Fliegende Fenster anzeigen/verstecken)
  ventana-nueva <sesion.mdi.json> <titulo> [--tipo hexdump|2d|3d|texto] [--dir 0x0]
      Abre una nueva ventana en la sesion MDI (Neues Fenster)
  ventanas-cascada <sesion.mdi.json> [--ancho W] [--alto H]
      Organiza las ventanas abiertas en cascada (Uberlappend / Cascade)
  ventanas-mosaico-h <sesion.mdi.json> [--ancho W] [--alto H]
      Organiza las ventanas en mosaico horizontal (Nebeneinander)
  ventanas-mosaico-v <sesion.mdi.json> [--ancho W] [--alto H]
      Organiza las ventanas en mosaico vertical (Ubereinander)
  ventana-activar <sesion.mdi.json> <indice_o_id>
      Activa y enfoca la ventana N (Fenster 1, 2, ...)
  ayuda-tip [--indice N]
      Muestra un consejo practico de calibracion (Ein kleiner Tipp)
  tip-del-dia [--dia N]
      Muestra el consejo del dia (Tipp des Tages)
  info-evc
      Muestra informacion local offline de referencia EVC/binols (Homepage EVC)
  info-plugins [--familia F]
      Lista los perfiles/plugins de checksum embebidos (Info uber Plug-Ins)
  ventana-borrar <sesion.mdi.json> <indice_o_id>
      Elimina una ventana de la sesion MDI (- Fenster loschen)
  editar-ajuste <bin> <dir> <count> <tipo> [--suma V] [--mult F] [--pct P] [--order be|le] [--historial f] [--salida f]
      Edicion parametrica de rango: suma, factor o porcentaje (Andern einstellen)
  repetir-cambio <bin> [--historial f] [--salida f]
      Reaplica la ultima edicion del historial (Andern wiederholen / Again)
  ventana-propiedades <sesion.mdi.json> <indice_o_id> [--titulo T] [--tipo K] [--dir D]
      Consulta o edita propiedades de una ventana (Eigenschaften: Fenster)
  proyecto-eximport <a2l> <bin> [--formato json|csv|hex|srec] [--salida f]
      Exportacion/conversion unificada del proyecto (Ex- & Import)
  config-impresion <ruta.print.json> [--papel A4|Letter] [--orientacion vertical|horizontal] [--margen N]
      Configura parametros de impresion de informes (Druckereinrichtung)
  proyecto-cerrar-sesion <sesion.mdi.json>
      Cierra ordenadamente la sesion de proyecto y ventanas (Beenden)
  proyecto-paquete-mail <a2l> [bin] [--salida paquete.json]
      Empaqueta resumen portable del proyecto con SHA-256 sin red (Projekt als Mail versenden)
  importar-directorio <carpeta> [--salida f.json]
      Escanea e indexa ficheros ECU de un directorio local (Verzeichnis importieren)
`

func runContrato474Tanda4(cmd string, args []string) (int, bool) {
	switch cmd {
	case "actualizaciones-info":
		return cmdActualizacionesInfo(args), true
	case "configuracion":
		return cmdConfiguracion(args), true
	case "calculadora":
		return cmdCalculadora(args), true
	case "ventanas-flotantes":
		return cmdVentanasFlotantes(args), true
	case "ventana-nueva":
		return cmdVentanaNueva(args), true
	case "ventanas-cascada":
		return cmdVentanasLayout(args, "cascada"), true
	case "ventanas-mosaico-h":
		return cmdVentanasLayout(args, "mosaico-h"), true
	case "ventanas-mosaico-v":
		return cmdVentanasLayout(args, "mosaico-v"), true
	case "ventana-activar":
		return cmdVentanaActivar(args), true
	case "ayuda-tip":
		return cmdAyudaTip(args, false), true
	case "tip-del-dia":
		return cmdAyudaTip(args, true), true
	case "info-evc":
		return cmdInfoEVC(), true
	case "info-plugins":
		return cmdInfoPlugins(args), true
	case "ventana-borrar":
		return cmdVentanaBorrar(args), true
	case "editar-ajuste":
		return cmdEditarAjuste(args), true
	case "repetir-cambio":
		return cmdRepetirCambio(args), true
	case "ventana-propiedades":
		return cmdVentanaPropiedades(args), true
	case "proyecto-eximport":
		return cmdProyectoExImport(args), true
	case "config-impresion":
		return cmdConfigImpresion(args), true
	case "proyecto-cerrar-sesion":
		return cmdProyectoCerrarSesion(args), true
	case "proyecto-paquete-mail":
		return cmdProyectoPaqueteMail(args), true
	case "importar-directorio":
		return cmdImportarDirectorio(args), true
	default:
		return runContrato474Tanda5(cmd, args)
	}
}

func cmdActualizacionesInfo(args []string) int {
	obj := map[string]any{
		"producto": "binols",
		"version":  "7.2.2",
		"modo":     "offline (sin red)",
		"modulos":  []string{"core-a2l-asap2", "checksums-local", "gui-win32-587", "contrato-474"},
		"licencia": "local",
	}
	b, _ := json.MarshalIndent(obj, "", "  ")
	fmt.Println(string(b))
	return 0
}

func cmdConfiguracion(args []string) int {
	pos := posArgsSinFlags(args, map[string]bool{"--set": true, "--get": true})
	if len(pos) < 1 {
		return errExit("uso: configuracion <ruta.cfg.json> [--set k=v] [--get k] [--listar]")
	}
	cfg := map[string]string{}
	if raw, err := os.ReadFile(pos[0]); err == nil {
		_ = json.Unmarshal(raw, &cfg)
	}
	if kv, ok := flagRawValor(args, "--set"); ok {
		parts := strings.SplitN(kv, "=", 2)
		if len(parts) != 2 || strings.TrimSpace(parts[0]) == "" {
			return errExit("--set requiere clave=valor")
		}
		cfg[strings.TrimSpace(parts[0])] = parts[1]
		b, _ := json.MarshalIndent(cfg, "", "  ")
		if err := os.WriteFile(pos[0], append(b, '\n'), 0644); err != nil {
			return errExit(err.Error())
		}
		fmt.Printf("%s=%s\n", strings.TrimSpace(parts[0]), parts[1])
		return 0
	}
	if k, ok := flagRawValor(args, "--get"); ok {
		v, exists := cfg[k]
		if !exists {
			return errExit("clave no encontrada: " + k)
		}
		fmt.Println(v)
		return 0
	}
	b, _ := json.MarshalIndent(cfg, "", "  ")
	fmt.Println(string(b))
	return 0
}

func cmdCalculadora(args []string) int {
	pos := posArgsSinFlags(args, map[string]bool{"--base": true})
	if len(pos) < 1 {
		return errExit("uso: calculadora <expresion> [--base dec|hex|bin]")
	}
	expr := strings.Join(pos, " ")
	val, err := binols.EvaluarExpresionCalc(expr)
	if err != nil {
		return errExit(err.Error())
	}
	base, _ := flagValor(args, "--base")
	switch base {
	case "hex":
		fmt.Printf("0x%X\n", int64(math.Round(val)))
	case "bin":
		fmt.Printf("0b%b\n", int64(math.Round(val)))
	default:
		if val == math.Trunc(val) {
			fmt.Printf("%.0f\n", val)
		} else {
			fmt.Printf("%g\n", val)
		}
	}
	return 0
}

func cmdVentanasFlotantes(args []string) int {
	pos := posArgsSinFlags(args, map[string]bool{})
	if len(pos) < 1 {
		return errExit("uso: ventanas-flotantes <sesion.mdi.json> [--mostrar|--ocultar]")
	}
	s, err := binols.CargarSesionMDI(pos[0])
	if err != nil {
		return errExit(err.Error())
	}
	if hasFlag(args, "--mostrar") {
		s.FlotantesVisibles = true
	} else if hasFlag(args, "--ocultar") {
		s.FlotantesVisibles = false
	} else {
		s.FlotantesVisibles = !s.FlotantesVisibles
	}
	if err := binols.GuardarSesionMDI(pos[0], s); err != nil {
		return errExit(err.Error())
	}
	fmt.Printf("ventanas.flotantes=%v\n", s.FlotantesVisibles)
	return 0
}

func cmdVentanaNueva(args []string) int {
	pos := posArgsSinFlags(args, map[string]bool{"--tipo": true, "--dir": true})
	if len(pos) < 2 {
		return errExit("uso: ventana-nueva <sesion.mdi.json> <titulo> [--tipo hexdump|2d|3d|texto] [--dir 0x0]")
	}
	s, err := binols.CargarSesionMDI(pos[0])
	if err != nil {
		return errExit(err.Error())
	}
	tipo, _ := flagValor(args, "--tipo")
	var dir uint64
	if ds, ok := flagRawValor(args, "--dir"); ok {
		dir, _ = parseUint64Arg(ds)
	}
	v := s.NuevaVentana(pos[1], tipo, dir)
	if err := binols.GuardarSesionMDI(pos[0], s); err != nil {
		return errExit(err.Error())
	}
	fmt.Printf("Ventana #%d creada: %s (%s @ 0x%X)\n", v.ID, v.Titulo, v.Tipo, v.Dir)
	return 0
}

func cmdVentanasLayout(args []string, modo string) int {
	pos := posArgsSinFlags(args, map[string]bool{"--ancho": true, "--alto": true})
	if len(pos) < 1 {
		return errExit("uso: ventanas-<cascada|mosaico-h|mosaico-v> <sesion.mdi.json> [--ancho W] [--alto H]")
	}
	ancho, alto := 1024, 640
	if a, ok := flagRawValor(args, "--ancho"); ok {
		if n, err := strconv.Atoi(a); err == nil && n > 0 {
			ancho = n
		}
	}
	if h, ok := flagRawValor(args, "--alto"); ok {
		if n, err := strconv.Atoi(h); err == nil && n > 0 {
			alto = n
		}
	}
	s, err := binols.CargarSesionMDI(pos[0])
	if err != nil {
		return errExit(err.Error())
	}
	switch modo {
	case "cascada":
		s.OrganizarCascada(ancho, alto)
	case "mosaico-h":
		s.OrganizarMosaico(ancho, alto, true)
	case "mosaico-v":
		s.OrganizarMosaico(ancho, alto, false)
	}
	if err := binols.GuardarSesionMDI(pos[0], s); err != nil {
		return errExit(err.Error())
	}
	fmt.Printf("Layout %s aplicado a %d ventana(s) (%dx%d)\n", modo, len(s.Ventanas), ancho, alto)
	return 0
}

func cmdVentanaActivar(args []string) int {
	if len(args) < 2 {
		return errExit("uso: ventana-activar <sesion.mdi.json> <indice_o_id>")
	}
	id, err := strconv.Atoi(args[1])
	if err != nil {
		return errExit("indice invalido")
	}
	s, err := binols.CargarSesionMDI(args[0])
	if err != nil {
		return errExit(err.Error())
	}
	idx := s.BuscarVentanaIdx(id)
	if idx < 0 {
		return errExit(fmt.Sprintf("ventana %d no encontrada", id))
	}
	s.ActivaID = s.Ventanas[idx].ID
	if err := binols.GuardarSesionMDI(args[0], s); err != nil {
		return errExit(err.Error())
	}
	fmt.Printf("Ventana activa: #%d (%s)\n", s.Ventanas[idx].ID, s.Ventanas[idx].Titulo)
	return 0
}

func cmdAyudaTip(args []string, delDia bool) int {
	idx := 0
	flagName := "--indice"
	if delDia {
		flagName = "--dia"
	}
	if s, ok := flagRawValor(args, flagName); ok {
		if n, err := strconv.Atoi(s); err == nil && n >= 0 {
			idx = n % len(binols.TipsCalibracion)
		}
	}
	fmt.Printf("[Tip %d/%d] %s\n", idx+1, len(binols.TipsCalibracion), binols.TipsCalibracion[idx])
	return 0
}

func cmdInfoEVC() int {
	fmt.Println("binols 7.2.2 — compatible con WinOLS 4.74 / 5.87 (referencia local offline, sin acceso a red)")
	return 0
}

func cmdInfoPlugins(args []string) int {
	fam, _ := flagValor(args, "--familia")
	perfiles := binols.CatalogoPerfiles
	type item struct {
		ID      string `json:"id"`
		Familia string `json:"familia"`
		Nombre  string `json:"nombre"`
	}
	var out []item
	for _, p := range perfiles {
		if fam != "" && !strings.Contains(strings.ToLower(p.Familia), fam) {
			continue
		}
		out = append(out, item{ID: p.ID, Familia: p.Familia, Nombre: p.Nombre})
	}
	b, _ := json.MarshalIndent(map[string]any{"total": len(out), "plugins": out}, "", "  ")
	fmt.Println(string(b))
	return 0
}

func cmdVentanaBorrar(args []string) int {
	if len(args) < 2 {
		return errExit("uso: ventana-borrar <sesion.mdi.json> <indice_o_id>")
	}
	id, err := strconv.Atoi(args[1])
	if err != nil {
		return errExit("indice invalido")
	}
	s, err := binols.CargarSesionMDI(args[0])
	if err != nil {
		return errExit(err.Error())
	}
	idx := s.BuscarVentanaIdx(id)
	if idx < 0 {
		return errExit(fmt.Sprintf("ventana %d no encontrada", id))
	}
	borrada := s.Ventanas[idx]
	s.Ventanas = append(s.Ventanas[:idx], s.Ventanas[idx+1:]...)
	if s.ActivaID == borrada.ID {
		if len(s.Ventanas) > 0 {
			s.ActivaID = s.Ventanas[0].ID
		} else {
			s.ActivaID = 0
		}
	}
	if err := binols.GuardarSesionMDI(args[0], s); err != nil {
		return errExit(err.Error())
	}
	fmt.Printf("Ventana #%d eliminada (%d restantes)\n", borrada.ID, len(s.Ventanas))
	return 0
}

func cmdEditarAjuste(args []string) int {
	pos := posArgsSinFlags(args, map[string]bool{"--suma": true, "--mult": true, "--pct": true, "--order": true, "--historial": true, "--salida": true})
	if len(pos) < 4 {
		return errExit("uso: editar-ajuste <bin> <dir> <count> <tipo> [--suma V] [--mult F] [--pct P]")
	}
	dir, err := parseUint64Arg(pos[1])
	if err != nil {
		return errExit("direccion invalida")
	}
	count, err := strconv.Atoi(pos[2])
	if err != nil || count <= 0 {
		return errExit("count invalido")
	}
	suma, mult, pct := 0.0, 1.0, 0.0
	if s, ok := flagRawValor(args, "--suma"); ok {
		suma, _ = strconv.ParseFloat(s, 64)
	}
	if s, ok := flagRawValor(args, "--mult"); ok {
		mult, _ = strconv.ParseFloat(s, 64)
	}
	if s, ok := flagRawValor(args, "--pct"); ok {
		pct, _ = strconv.ParseFloat(s, 64)
	}
	fmtTipo, err := binols.ParseTipoNumericoCLI(pos[3])
	if err != nil {
		return errExit(err.Error())
	}
	img, fmtImg, err := binols.LeerImagenConFormato(pos[0])
	if err != nil {
		return errExit(err.Error())
	}
	antes, despues, err := binols.AplicarEdicionAjuste(img, dir, count, fmtTipo, esBigEndianFlag(args), suma, mult, pct)
	if err != nil {
		return errExit(err.Error())
	}
	dst, err := guardarImagenDestino(pos[0], img, fmtImg, args)
	if err != nil {
		return errExit(err.Error())
	}
	hPath := rutaHistorialDefecto(pos[0], args)
	if h, err := binols.CargarHistorial(hPath); err == nil {
		h.RegistrarCambio("editar-ajuste", dir, antes, despues)
		_ = binols.GuardarHistorial(hPath, h)
	}
	fmt.Printf("Ajuste aplicado a %d celdas @ 0x%X -> %s\n", count, dir, dst)
	return 0
}

func cmdRepetirCambio(args []string) int {
	pos := posArgsSinFlags(args, map[string]bool{"--historial": true, "--salida": true})
	if len(pos) < 1 {
		return errExit("uso: repetir-cambio <bin> [--historial f] [--salida f]")
	}
	hPath := rutaHistorialDefecto(pos[0], args)
	h, err := binols.CargarHistorial(hPath)
	if err != nil {
		return errExit(err.Error())
	}
	if len(h.Undo) == 0 {
		return errExit("no hay edicion previa para repetir")
	}
	last := h.Undo[len(h.Undo)-1]
	payload, err := hex.DecodeString(last.DespuesHex)
	if err != nil {
		return errExit(err.Error())
	}
	img, fmtImg, err := binols.LeerImagenConFormato(pos[0])
	if err != nil {
		return errExit(err.Error())
	}
	antes, err := img.Read(last.Direccion, len(payload))
	if err != nil {
		return errExit(err.Error())
	}
	if err := img.Write(last.Direccion, payload); err != nil {
		return errExit(err.Error())
	}
	dst, err := guardarImagenDestino(pos[0], img, fmtImg, args)
	if err != nil {
		return errExit(err.Error())
	}
	h.RegistrarCambio("repetir:"+last.Operacion, last.Direccion, antes, payload)
	_ = binols.GuardarHistorial(hPath, h)
	fmt.Printf("Repetido '%s' @ 0x%X (%d bytes) -> %s\n", last.Operacion, last.Direccion, len(payload), dst)
	return 0
}

func cmdVentanaPropiedades(args []string) int {
	pos := posArgsSinFlags(args, map[string]bool{"--titulo": true, "--tipo": true, "--dir": true})
	if len(pos) < 2 {
		return errExit("uso: ventana-propiedades <sesion.mdi.json> <indice_o_id> [--titulo T] [--tipo K] [--dir D]")
	}
	id, err := strconv.Atoi(pos[1])
	if err != nil {
		return errExit("indice invalido")
	}
	s, err := binols.CargarSesionMDI(pos[0])
	if err != nil {
		return errExit(err.Error())
	}
	idx := s.BuscarVentanaIdx(id)
	if idx < 0 {
		return errExit(fmt.Sprintf("ventana %d no encontrada", id))
	}
	mod := false
	if t, ok := flagRawValor(args, "--titulo"); ok {
		s.Ventanas[idx].Titulo = t
		mod = true
	}
	if k, ok := flagValor(args, "--tipo"); ok {
		s.Ventanas[idx].Tipo = k
		mod = true
	}
	if d, ok := flagRawValor(args, "--dir"); ok {
		if u, err := parseUint64Arg(d); err == nil {
			s.Ventanas[idx].Dir = u
			mod = true
		}
	}
	if mod {
		if err := binols.GuardarSesionMDI(pos[0], s); err != nil {
			return errExit(err.Error())
		}
	}
	b, _ := json.MarshalIndent(s.Ventanas[idx], "", "  ")
	fmt.Println(string(b))
	return 0
}

func cmdProyectoExImport(args []string) int {
	pos := posArgsSinFlags(args, map[string]bool{"--formato": true, "--salida": true})
	if len(pos) < 2 {
		return errExit("uso: proyecto-eximport <a2l> <bin> [--formato json|csv|hex|srec] [--salida f]")
	}
	a2l, err := leerA2l(pos[0])
	if err != nil {
		return errExit(err.Error())
	}
	ecu := binols.EcuDesdeA2l(a2l)
	img, err := binols.LeerImagen(pos[1])
	if err != nil {
		return errExit(err.Error())
	}
	fmtOut, _ := flagValor(args, "--formato")
	var texto string
	switch fmtOut {
	case "hex":
		texto = img.AIntelHex()
	case "srec":
		texto = img.ASRecord()
	case "csv":
		var sb strings.Builder
		sb.WriteString("nombre,tipo,direccion,unidad\n")
		for _, c := range ecu.Caracteristicas {
			dir := "-"
			if c.Address != nil {
				dir = fmt.Sprintf("0x%X", *c.Address)
			}
			fmt.Fprintf(&sb, "%s,%s,%s,%s\n", c.Nombre, c.Format.Nombre(), dir, c.Unit)
		}
		texto = sb.String()
	default:
		props := binols.ExtraerPropiedadesProyecto(ecu, img)
		b, _ := json.MarshalIndent(props, "", "  ")
		texto = string(b) + "\n"
	}
	return escribirSalidaOTexto(args, texto)
}

func cmdConfigImpresion(args []string) int {
	pos := posArgsSinFlags(args, map[string]bool{"--papel": true, "--orientacion": true, "--margen": true})
	if len(pos) < 1 {
		return errExit("uso: config-impresion <ruta.print.json> [--papel A4|Letter] [--orientacion vertical|horizontal] [--margen N]")
	}
	cfg := binols.ConfigImpresion{Papel: "A4", Orientacion: "vertical", MargenMm: 15}
	if raw, err := os.ReadFile(pos[0]); err == nil {
		_ = json.Unmarshal(raw, &cfg)
	}
	if p, ok := flagRawValor(args, "--papel"); ok {
		cfg.Papel = p
	}
	if o, ok := flagValor(args, "--orientacion"); ok {
		cfg.Orientacion = o
	}
	if m, ok := flagRawValor(args, "--margen"); ok {
		if n, err := strconv.Atoi(m); err == nil && n >= 0 {
			cfg.MargenMm = n
		}
	}
	b, _ := json.MarshalIndent(cfg, "", "  ")
	if err := os.WriteFile(pos[0], append(b, '\n'), 0644); err != nil {
		return errExit(err.Error())
	}
	fmt.Println(string(b))
	return 0
}

func cmdProyectoCerrarSesion(args []string) int {
	if len(args) < 1 {
		return errExit("uso: proyecto-cerrar-sesion <sesion.mdi.json>")
	}
	s, err := binols.CargarSesionMDI(args[0])
	if err != nil {
		return errExit(err.Error())
	}
	n := len(s.Ventanas)
	s.Ventanas = nil
	s.ActivaID = 0
	s.Cerrada = true
	if err := binols.GuardarSesionMDI(args[0], s); err != nil {
		return errExit(err.Error())
	}
	fmt.Printf("Sesion cerrada (%d ventanas cerradas) -> %s\n", n, args[0])
	return 0
}

func cmdProyectoPaqueteMail(args []string) int {
	pos := posArgsSinFlags(args, map[string]bool{"--salida": true})
	if len(pos) < 1 {
		return errExit("uso: proyecto-paquete-mail <a2l> [bin] [--salida paquete.json]")
	}
	a2l, err := leerA2l(pos[0])
	if err != nil {
		return errExit(err.Error())
	}
	ecu := binols.EcuDesdeA2l(a2l)
	var img *binols.MemoryImage
	if len(pos) >= 2 {
		img, err = binols.LeerImagen(pos[1])
		if err != nil {
			return errExit(err.Error())
		}
	}
	props := binols.ExtraerPropiedadesProyecto(ecu, img)
	paquete := map[string]any{
		"formato":  "binols-mail-pack/1",
		"transporte": "offline (sin red)",
		"proyecto": props,
	}
	b, _ := json.MarshalIndent(paquete, "", "  ")
	return escribirSalidaOTexto(args, string(b)+"\n")
}

func cmdImportarDirectorio(args []string) int {
	pos := posArgsSinFlags(args, map[string]bool{"--salida": true})
	if len(pos) < 1 {
		return errExit("uso: importar-directorio <carpeta> [--salida f.json]")
	}
	entries, err := binols.EscanearDirectorioProyecto(pos[0])
	if err != nil {
		return errExit(err.Error())
	}
	b, _ := json.MarshalIndent(map[string]any{"carpeta": pos[0], "total": len(entries), "ficheros": entries}, "", "  ")
	return escribirSalidaOTexto(args, string(b)+"\n")
}
