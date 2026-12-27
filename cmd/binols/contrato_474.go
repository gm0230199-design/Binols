package main

import (
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"

	"binols"
)

const ayuda474Texto = `binols 7.2.2 — comandos extendidos del contrato WinOLS 4.74 (--help-474)
Nota: 'binols --help' se mantiene byte a byte identico al oraculo winos.

TANDA 1 — Bearbeiten (copia, edicion, historial, firma) y Projekt (I/O):
  copiar-dir <a2l> <caracteristica>
      Copia la direccion hex de la caracteristica (- Adresse kopieren)
  copiar-mapa <a2l> <bin> <caracteristica> [--salida f]
      Copia el mapa/valor en JSON (- Kennfeld kopieren)
  copiar-prop <a2l> <caracteristica>
      Copia las propiedades de la caracteristica (- Kennfeldeigenschaften kopieren)
  copiar-ejes <a2l> <mapa_o_eje>
      Copia ambos ejes en JSON (- Beide Achsen kopieren)
  copiar-ejes-texto <a2l> <mapa_o_eje>
      Copia ambos ejes como texto tabulado (- Beide Achsen kopieren (Nur Text))
  copiar-eje-x <a2l> <mapa_o_eje>
      Copia el eje X en JSON (- X-Achse kopieren)
  copiar-eje-x-texto <a2l> <mapa_o_eje>
      Copia el eje X como texto (- X-Achse kopieren -(Nur Text))
  copiar-eje-y <a2l> <mapa_o_eje>
      Copia el eje Y en JSON (- Y-Achse kopieren)
  copiar-eje-y-texto <a2l> <mapa_o_eje>
      Copia el eje Y como texto (- Y-Achse kopieren (Nur Tex))
  copiar-c-array <bin> <dir> <bytes> [--nombre sym] [--tipo uint8|uint16|int16] [--order be|le]
      Genera un array C del rango (- Als C-Array kopieren)
  copiar-bloque <bin> <dir> <bytes> [--salida f]
      Copia un bloque de bytes en hex o a fichero (- Block kopieren)
  deshacer <bin> [--historial f] [--salida f]
      Deshace la ultima edicion registrada (Ruckgangig / Undo)
  rehacer <bin> [--historial f] [--salida f]
      Rehace la ultima edicion deshecha (Wiederherstellen / Redo)
  cortar-bloque <bin> <dir> <bytes> [--relleno 0xFF] [--portapapeles f] [--historial f] [--salida f]
      Corta un bloque y rellena el rango en la imagen (Ausschneiden / Cut)
  pegar-bloque <bin> <dir> <hex_o_fichero> [--historial f] [--salida f]
      Pega un bloque de bytes en la direccion indicada (Einfugen / Paste)
  firmar-hexdump <bin> [inicio] [bytes]
      Calcula firma determinista CRC32 + SHA-256 del rango (Hexdump signieren)
  limitar-valores <bin> <dir> <count> <tipo> --min V --max V [--paso S] [--order be|le] [--historial f] [--salida f]
      Redondea y/o acota valores en [min, max] (Werte runden/begrenzen)
  valor-original <bin_mod> <bin_ori> <dir> <bytes> [--historial f] [--salida f]
      Restaura los bytes originales desde bin_ori (Wert Original)
  interpolar <bin> <dir> <filas> <cols> <tipo> [--eje x|y|xy] [--order be|le] [--historial f] [--salida f]
      Interpola lineal o bilinealmente un mapa (Interpolieren)
  quitar-linea <bin> <dir> <filas> <cols> <tipo> (--fila N | --col N) [--relleno 0] [--order be|le] [--historial f] [--salida f]
      Elimina una fila o columna desplazando el mapa (Zeile / Spalte entfernen)
  export-prop-proyecto <a2l> [bin] [--salida f.json]
      Exporta propiedades del proyecto en JSON (Export Projekteigenschaften)
  import-prop-proyecto <prop.json> [--salida f.json]
      Valida e importa propiedades de proyecto JSON (Import Projekteigenschaften)
  actualizar-kf-csv <a2l> <lista.csv> [--salida f.json]
      Cruza y actualiza la lista de mapas desde CSV (KF-Liste anhand von CSV-Datei aktualisieren)
  import-paquete <paquete.kp|.json> [--salida f.json]
      Importa un paquete de mapas .kp o .json (Import Kennfeldpaket)
  traducir-mapas <a2l> <diccionario.csv|.json> [--salida f.json]
      Traduce nombres de mapas con diccionario determinista (Kennfeldtexte ubersetzen)
`

func runContrato474(cmd string, args []string) (int, bool) {
	switch cmd {
	case "--help-474", "help-474":
		fmt.Print(ayuda474Texto + ayuda474Tanda2 + ayuda474Tanda3 + ayuda474Tanda4 + ayuda474Tanda5)
		return 0, true
	case "copiar-dir":
		return cmdCopiarDir(args), true
	case "copiar-mapa":
		return cmdCopiarMapa(args), true
	case "copiar-prop":
		return cmdCopiarProp(args), true
	case "copiar-ejes":
		return cmdCopiarEjes(args, "ambos", false), true
	case "copiar-ejes-texto":
		return cmdCopiarEjes(args, "ambos", true), true
	case "copiar-eje-x":
		return cmdCopiarEjes(args, "x", false), true
	case "copiar-eje-x-texto":
		return cmdCopiarEjes(args, "x", true), true
	case "copiar-eje-y":
		return cmdCopiarEjes(args, "y", false), true
	case "copiar-eje-y-texto":
		return cmdCopiarEjes(args, "y", true), true
	case "copiar-c-array":
		return cmdCopiarCArray(args), true
	case "copiar-bloque":
		return cmdCopiarBloque(args), true
	case "deshacer":
		return cmdDeshacer(args), true
	case "rehacer":
		return cmdRehacer(args), true
	case "cortar-bloque":
		return cmdCortarBloque(args), true
	case "pegar-bloque":
		return cmdPegarBloque(args), true
	case "firmar-hexdump":
		return cmdFirmarHexdump(args), true
	case "limitar-valores":
		return cmdLimitarValores(args), true
	case "valor-original":
		return cmdValorOriginal(args), true
	case "interpolar":
		return cmdInterpolar(args), true
	case "quitar-linea":
		return cmdQuitarLinea(args), true
	case "export-prop-proyecto":
		return cmdExportPropProyecto(args), true
	case "import-prop-proyecto":
		return cmdImportPropProyecto(args), true
	case "actualizar-kf-csv":
		return cmdActualizarKFCSV(args), true
	case "import-paquete":
		return cmdImportPaquete(args), true
	case "traducir-mapas":
		return cmdTraducirMapas(args), true
	default:
		return runContrato474Tanda2(cmd, args)
	}
}

func posArgsSinFlags(args []string, flagsConValor map[string]bool) []string {
	var pos []string
	for i := 0; i < len(args); i++ {
		if flagsConValor[args[i]] {
			i++
			continue
		}
		if strings.HasPrefix(args[i], "--") {
			continue
		}
		pos = append(pos, args[i])
	}
	return pos
}

func parseUint64Arg(s string) (uint64, error) {
	t := strings.TrimSpace(s)
	if strings.HasPrefix(t, "0x") || strings.HasPrefix(t, "0X") {
		return strconv.ParseUint(t[2:], 16, 64)
	}
	return strconv.ParseUint(t, 10, 64)
}

func esBigEndianFlag(args []string) bool {
	if ord, ok := flagValor(args, "--order"); ok {
		return ord == "be" || ord == "big" || ord == "big-endian"
	}
	return false
}

func rutaHistorialDefecto(binPath string, args []string) string {
	if r, ok := flagRawValor(args, "--historial"); ok && r != "" {
		return r
	}
	return binPath + ".hist.json"
}

func escribirSalidaOTexto(args []string, texto string) int {
	if dst, ok := flagRawValor(args, "--salida"); ok && dst != "" {
		if err := os.WriteFile(dst, []byte(texto), 0644); err != nil {
			return errExit(fmt.Sprintf("no se escribe %s: %v", dst, err))
		}
		fmt.Printf("Escrito: %s (%d bytes)\n", dst, len(texto))
		return 0
	}
	fmt.Print(texto)
	return 0
}

func guardarImagenDestino(binPath string, img *binols.MemoryImage, fmtImg binols.Formato, args []string) (string, error) {
	dst := binPath
	if out, ok := flagRawValor(args, "--salida"); ok && out != "" {
		dst = out
	} else {
		copyFileBestEffort(binPath, withExtensionBak(binPath))
	}
	return dst, os.WriteFile(dst, fmtImg.Escribir(img), 0644)
}

func cmdCopiarDir(args []string) int {
	if len(args) < 2 {
		return errExit("uso: copiar-dir <a2l> <caracteristica>")
	}
	a2l, err := leerA2l(args[0])
	if err != nil {
		return errExit(err.Error())
	}
	ecu := binols.EcuDesdeA2l(a2l)
	addr, ok := ecu.DireccionDe(args[1])
	if !ok {
		return errExit(fmt.Sprintf("caracteristica '%s' sin direccion en %s", args[1], args[0]))
	}
	fmt.Printf("0x%X\n", addr)
	return 0
}

func cmdCopiarProp(args []string) int {
	if len(args) < 2 {
		return errExit("uso: copiar-prop <a2l> <caracteristica>")
	}
	a2l, err := leerA2l(args[0])
	if err != nil {
		return errExit(err.Error())
	}
	ecu := binols.EcuDesdeA2l(a2l)
	c := ecu.Characteristic(args[1])
	if c == nil {
		return errExit(fmt.Sprintf("caracteristica '%s' no encontrada", args[1]))
	}
	addrStr := ""
	if c.Address != nil {
		addrStr = fmt.Sprintf("0x%X", *c.Address)
	}
	obj := map[string]any{
		"nombre":     c.Nombre,
		"direccion":  addrStr,
		"formato":    c.Format.Nombre(),
		"byte_order": c.ByteOrder,
		"unidad":     c.Unit,
		"dims":       c.Dims,
		"lower":      c.Lower,
		"upper":      c.Upper,
		"conversion": c.Conversion,
		"deposit":    c.Deposit,
	}
	b, _ := json.MarshalIndent(obj, "", "  ")
	fmt.Println(string(b))
	return 0
}

func cmdCopiarMapa(args []string) int {
	pos := posArgsSinFlags(args, map[string]bool{"--salida": true, "--order": true})
	if len(pos) < 3 {
		return errExit("uso: copiar-mapa <a2l> <bin> <caracteristica> [--salida f]")
	}
	a2l, err := leerA2l(pos[0])
	if err != nil {
		return errExit(err.Error())
	}
	ecu := binols.EcuDesdeA2l(a2l)
	if ord, ok := flagValor(args, "--order"); ok {
		aplicarOrden(ecu, ord, true)
	}
	c := ecu.Characteristic(pos[2])
	if c == nil || c.Address == nil {
		return errExit(fmt.Sprintf("caracteristica '%s' no encontrada o sin direccion", pos[2]))
	}
	img, err := binols.LeerImagen(pos[1])
	if err != nil {
		return errExit(err.Error())
	}
	count := 1
	for _, d := range c.Dims {
		if d > 0 {
			count *= d
		}
	}
	sz := c.Format.Tamano()
	raw, err := img.Read(*c.Address, count*sz)
	if err != nil {
		return errExit(err.Error())
	}
	vals := make([]string, 0, count)
	for i := 0; i < count; i++ {
		v, err := binols.LeerValor(img, *c.Address+uint64(i*sz), c.Format, c.ByteOrder, sz)
		if err != nil {
			return errExit(err.Error())
		}
		vals = append(vals, v.String())
	}
	obj := map[string]any{
		"nombre":    c.Nombre,
		"direccion": fmt.Sprintf("0x%X", *c.Address),
		"formato":   c.Format.Nombre(),
		"dims":      c.Dims,
		"valores":   vals,
		"raw_hex":   hex.EncodeToString(raw),
	}
	b, _ := json.MarshalIndent(obj, "", "  ")
	return escribirSalidaOTexto(args, string(b)+"\n")
}

func cmdCopiarEjes(args []string, cual string, soloTexto bool) int {
	if len(args) < 2 {
		return errExit("uso: copiar-ejes* <a2l> <mapa_o_eje>")
	}
	a2l, err := leerA2l(args[0])
	if err != nil {
		return errExit(err.Error())
	}
	ecu := binols.EcuDesdeA2l(a2l)
	target := args[1]

	var xAxis, yAxis *binols.Axis
	buscarEje := func(nombre string) *binols.Axis {
		for i := range ecu.Ejes {
			if strings.EqualFold(ecu.Ejes[i].Nombre, nombre) {
				return &ecu.Ejes[i]
			}
		}
		return nil
	}
	for _, m := range ecu.Mapas {
		if strings.EqualFold(m.Nombre, target) {
			if len(m.RefAxis) > 0 {
				xAxis = buscarEje(m.RefAxis[0])
			}
			if len(m.RefAxis) > 1 {
				yAxis = buscarEje(m.RefAxis[1])
			}
			break
		}
	}
	if xAxis == nil && yAxis == nil {
		if ax := buscarEje(target); ax != nil {
			xAxis = ax
			yAxis = ax
		}
	}
	if xAxis == nil && yAxis == nil {
		return errExit(fmt.Sprintf("no se encontro mapa ni eje '%s'", target))
	}

	fmtPts := func(ax *binols.Axis) string {
		if ax == nil {
			return ""
		}
		parts := make([]string, len(ax.Points))
		for i, p := range ax.Points {
			parts[i] = strconv.FormatFloat(p, 'f', -1, 64)
		}
		return strings.Join(parts, "\t")
	}

	if soloTexto {
		switch cual {
		case "x":
			fmt.Println(fmtPts(xAxis))
		case "y":
			fmt.Println(fmtPts(yAxis))
		default:
			if xAxis != nil {
				fmt.Printf("X\t%s\n", fmtPts(xAxis))
			}
			if yAxis != nil {
				fmt.Printf("Y\t%s\n", fmtPts(yAxis))
			}
		}
		return 0
	}

	out := map[string]any{"objetivo": target}
	if (cual == "x" || cual == "ambos") && xAxis != nil {
		out["x"] = xAxis
	}
	if (cual == "y" || cual == "ambos") && yAxis != nil {
		out["y"] = yAxis
	}
	b, _ := json.MarshalIndent(out, "", "  ")
	fmt.Println(string(b))
	return 0
}

func cmdCopiarCArray(args []string) int {
	pos := posArgsSinFlags(args, map[string]bool{"--nombre": true, "--tipo": true, "--order": true, "--salida": true})
	if len(pos) < 3 {
		return errExit("uso: copiar-c-array <bin> <dir> <bytes> [--nombre sym] [--tipo uint8|uint16|int16]")
	}
	dir, err := parseUint64Arg(pos[1])
	if err != nil {
		return errExit("direccion invalida: " + pos[1])
	}
	n, err := strconv.Atoi(pos[2])
	if err != nil || n <= 0 {
		return errExit("longitud invalida: " + pos[2])
	}
	img, err := binols.LeerImagen(pos[0])
	if err != nil {
		return errExit(err.Error())
	}
	datos, err := img.Read(dir, n)
	if err != nil {
		return errExit(err.Error())
	}
	nombre, _ := flagRawValor(args, "--nombre")
	tipo, _ := flagRawValor(args, "--tipo")
	txt, err := binols.FormatearCArray(nombre, tipo, datos, esBigEndianFlag(args))
	if err != nil {
		return errExit(err.Error())
	}
	return escribirSalidaOTexto(args, txt)
}

func cmdCopiarBloque(args []string) int {
	pos := posArgsSinFlags(args, map[string]bool{"--salida": true})
	if len(pos) < 3 {
		return errExit("uso: copiar-bloque <bin> <dir> <bytes> [--salida f]")
	}
	dir, err := parseUint64Arg(pos[1])
	if err != nil {
		return errExit("direccion invalida")
	}
	n, err := strconv.Atoi(pos[2])
	if err != nil || n <= 0 {
		return errExit("longitud invalida")
	}
	img, err := binols.LeerImagen(pos[0])
	if err != nil {
		return errExit(err.Error())
	}
	datos, err := img.Read(dir, n)
	if err != nil {
		return errExit(err.Error())
	}
	if dst, ok := flagRawValor(args, "--salida"); ok && dst != "" {
		if err := os.WriteFile(dst, datos, 0644); err != nil {
			return errExit(err.Error())
		}
		fmt.Printf("Bloque copiado (%d bytes) a %s\n", len(datos), dst)
		return 0
	}
	fmt.Println(hex.EncodeToString(datos))
	return 0
}

func cmdDeshacer(args []string) int {
	pos := posArgsSinFlags(args, map[string]bool{"--historial": true, "--salida": true})
	if len(pos) < 1 {
		return errExit("uso: deshacer <bin> [--historial f] [--salida f]")
	}
	img, fmtImg, err := binols.LeerImagenConFormato(pos[0])
	if err != nil {
		return errExit(err.Error())
	}
	hPath := rutaHistorialDefecto(pos[0], args)
	h, err := binols.CargarHistorial(hPath)
	if err != nil {
		return errExit(err.Error())
	}
	ent, err := h.AplicarUndo(img)
	if err != nil {
		return errExit(err.Error())
	}
	dst, err := guardarImagenDestino(pos[0], img, fmtImg, args)
	if err != nil {
		return errExit(err.Error())
	}
	if err := binols.GuardarHistorial(hPath, h); err != nil {
		return errExit(err.Error())
	}
	fmt.Printf("Undo aplicado (%s @ 0x%X) -> %s\n", ent.Operacion, ent.Direccion, dst)
	return 0
}

func cmdRehacer(args []string) int {
	pos := posArgsSinFlags(args, map[string]bool{"--historial": true, "--salida": true})
	if len(pos) < 1 {
		return errExit("uso: rehacer <bin> [--historial f] [--salida f]")
	}
	img, fmtImg, err := binols.LeerImagenConFormato(pos[0])
	if err != nil {
		return errExit(err.Error())
	}
	hPath := rutaHistorialDefecto(pos[0], args)
	h, err := binols.CargarHistorial(hPath)
	if err != nil {
		return errExit(err.Error())
	}
	ent, err := h.AplicarRedo(img)
	if err != nil {
		return errExit(err.Error())
	}
	dst, err := guardarImagenDestino(pos[0], img, fmtImg, args)
	if err != nil {
		return errExit(err.Error())
	}
	if err := binols.GuardarHistorial(hPath, h); err != nil {
		return errExit(err.Error())
	}
	fmt.Printf("Redo aplicado (%s @ 0x%X) -> %s\n", ent.Operacion, ent.Direccion, dst)
	return 0
}

func cmdCortarBloque(args []string) int {
	pos := posArgsSinFlags(args, map[string]bool{"--relleno": true, "--portapapeles": true, "--historial": true, "--salida": true})
	if len(pos) < 3 {
		return errExit("uso: cortar-bloque <bin> <dir> <bytes> [--relleno 0xFF] [--portapapeles f] [--salida f]")
	}
	dir, err := parseUint64Arg(pos[1])
	if err != nil {
		return errExit("direccion invalida")
	}
	n, err := strconv.Atoi(pos[2])
	if err != nil || n <= 0 {
		return errExit("longitud invalida")
	}
	fillByte := byte(0xFF)
	if rStr, ok := flagRawValor(args, "--relleno"); ok && rStr != "" {
		v, err := parseUint64Arg(rStr)
		if err != nil || v > 255 {
			return errExit("relleno invalido (0..255)")
		}
		fillByte = byte(v)
	}
	img, fmtImg, err := binols.LeerImagenConFormato(pos[0])
	if err != nil {
		return errExit(err.Error())
	}
	antes, err := img.Read(dir, n)
	if err != nil {
		return errExit(err.Error())
	}
	despues := make([]byte, n)
	for i := range despues {
		despues[i] = fillByte
	}
	if err := img.Write(dir, despues); err != nil {
		return errExit(err.Error())
	}
	if clip, ok := flagRawValor(args, "--portapapeles"); ok && clip != "" {
		if err := os.WriteFile(clip, antes, 0644); err != nil {
			return errExit(err.Error())
		}
	}
	dst, err := guardarImagenDestino(pos[0], img, fmtImg, args)
	if err != nil {
		return errExit(err.Error())
	}
	hPath := rutaHistorialDefecto(pos[0], args)
	if h, err := binols.CargarHistorial(hPath); err == nil {
		h.RegistrarCambio("cortar-bloque", dir, antes, despues)
		_ = binols.GuardarHistorial(hPath, h)
	}
	fmt.Printf("Cortados %d bytes @ 0x%X (relleno 0x%02X) -> %s\n", n, dir, fillByte, dst)
	return 0
}

func cmdPegarBloque(args []string) int {
	pos := posArgsSinFlags(args, map[string]bool{"--historial": true, "--salida": true})
	if len(pos) < 3 {
		return errExit("uso: pegar-bloque <bin> <dir> <hex_o_fichero> [--historial f] [--salida f]")
	}
	dir, err := parseUint64Arg(pos[1])
	if err != nil {
		return errExit("direccion invalida")
	}
	var payload []byte
	if b, err := os.ReadFile(pos[2]); err == nil {
		payload = b
	} else {
		clean := strings.ReplaceAll(strings.TrimSpace(pos[2]), " ", "")
		payload, err = hex.DecodeString(clean)
		if err != nil {
			return errExit("origen no es ni fichero ni hex valido: " + pos[2])
		}
	}
	img, fmtImg, err := binols.LeerImagenConFormato(pos[0])
	if err != nil {
		return errExit(err.Error())
	}
	antes, err := img.Read(dir, len(payload))
	if err != nil {
		return errExit(err.Error())
	}
	if err := img.Write(dir, payload); err != nil {
		return errExit(err.Error())
	}
	dst, err := guardarImagenDestino(pos[0], img, fmtImg, args)
	if err != nil {
		return errExit(err.Error())
	}
	hPath := rutaHistorialDefecto(pos[0], args)
	if h, err := binols.CargarHistorial(hPath); err == nil {
		h.RegistrarCambio("pegar-bloque", dir, antes, payload)
		_ = binols.GuardarHistorial(hPath, h)
	}
	fmt.Printf("Pegados %d bytes @ 0x%X -> %s\n", len(payload), dir, dst)
	return 0
}

func cmdFirmarHexdump(args []string) int {
	if len(args) < 1 {
		return errExit("uso: firmar-hexdump <bin> [inicio] [bytes]")
	}
	img, err := binols.LeerImagen(args[0])
	if err != nil {
		return errExit(err.Error())
	}
	inicio := uint64(0)
	longitud := img.TotalBytes()
	if len(args) >= 2 {
		inicio, err = parseUint64Arg(args[1])
		if err != nil {
			return errExit("inicio invalido")
		}
	}
	if len(args) >= 3 {
		longitud, err = strconv.Atoi(args[2])
		if err != nil || longitud <= 0 {
			return errExit("longitud invalida")
		}
	} else if int(inicio) < longitud {
		longitud -= int(inicio)
	}
	firma, err := binols.FirmarRangoHex(img, inicio, longitud)
	if err != nil {
		return errExit(err.Error())
	}
	b, _ := json.MarshalIndent(firma, "", "  ")
	fmt.Println(string(b))
	return 0
}

func cmdLimitarValores(args []string) int {
	pos := posArgsSinFlags(args, map[string]bool{"--min": true, "--max": true, "--paso": true, "--order": true, "--historial": true, "--salida": true})
	if len(pos) < 4 {
		return errExit("uso: limitar-valores <bin> <dir> <count> <tipo> --min V --max V [--paso S]")
	}
	dir, err := parseUint64Arg(pos[1])
	if err != nil {
		return errExit("direccion invalida")
	}
	count, err := strconv.Atoi(pos[2])
	if err != nil || count <= 0 {
		return errExit("count invalido")
	}
	fmtTipo, err := binols.ParseTipoNumericoCLI(pos[3])
	if err != nil {
		return errExit(err.Error())
	}
	minV := -math.MaxFloat64
	maxV := math.MaxFloat64
	paso := 0.0
	if s, ok := flagRawValor(args, "--min"); ok {
		if v, err := strconv.ParseFloat(s, 64); err == nil {
			minV = v
		}
	}
	if s, ok := flagRawValor(args, "--max"); ok {
		if v, err := strconv.ParseFloat(s, 64); err == nil {
			maxV = v
		}
	}
	if s, ok := flagRawValor(args, "--paso"); ok {
		if v, err := strconv.ParseFloat(s, 64); err == nil {
			paso = v
		}
	}
	img, fmtImg, err := binols.LeerImagenConFormato(pos[0])
	if err != nil {
		return errExit(err.Error())
	}
	antes, despues, mod, err := binols.LimitarYRedondear(img, dir, count, fmtTipo, esBigEndianFlag(args), minV, maxV, paso)
	if err != nil {
		return errExit(err.Error())
	}
	dst, err := guardarImagenDestino(pos[0], img, fmtImg, args)
	if err != nil {
		return errExit(err.Error())
	}
	hPath := rutaHistorialDefecto(pos[0], args)
	if h, err := binols.CargarHistorial(hPath); err == nil {
		h.RegistrarCambio("limitar-valores", dir, antes, despues)
		_ = binols.GuardarHistorial(hPath, h)
	}
	fmt.Printf("Limitados/redondeados %d/%d valores @ 0x%X -> %s\n", mod, count, dir, dst)
	return 0
}

func cmdValorOriginal(args []string) int {
	pos := posArgsSinFlags(args, map[string]bool{"--historial": true, "--salida": true})
	if len(pos) < 4 {
		return errExit("uso: valor-original <bin_mod> <bin_ori> <dir> <bytes> [--salida f]")
	}
	dir, err := parseUint64Arg(pos[2])
	if err != nil {
		return errExit("direccion invalida")
	}
	n, err := strconv.Atoi(pos[3])
	if err != nil || n <= 0 {
		return errExit("longitud invalida")
	}
	imgMod, fmtImg, err := binols.LeerImagenConFormato(pos[0])
	if err != nil {
		return errExit(err.Error())
	}
	imgOri, err := binols.LeerImagen(pos[1])
	if err != nil {
		return errExit(err.Error())
	}
	antes, err := imgMod.Read(dir, n)
	if err != nil {
		return errExit(err.Error())
	}
	oriBytes, err := imgOri.Read(dir, n)
	if err != nil {
		return errExit(err.Error())
	}
	if err := imgMod.Write(dir, oriBytes); err != nil {
		return errExit(err.Error())
	}
	dst, err := guardarImagenDestino(pos[0], imgMod, fmtImg, args)
	if err != nil {
		return errExit(err.Error())
	}
	hPath := rutaHistorialDefecto(pos[0], args)
	if h, err := binols.CargarHistorial(hPath); err == nil {
		h.RegistrarCambio("valor-original", dir, antes, oriBytes)
		_ = binols.GuardarHistorial(hPath, h)
	}
	fmt.Printf("Restaurados %d bytes originales @ 0x%X -> %s\n", n, dir, dst)
	return 0
}

func cmdInterpolar(args []string) int {
	pos := posArgsSinFlags(args, map[string]bool{"--eje": true, "--order": true, "--historial": true, "--salida": true})
	if len(pos) < 5 {
		return errExit("uso: interpolar <bin> <dir> <filas> <cols> <tipo> [--eje x|y|xy]")
	}
	dir, err := parseUint64Arg(pos[1])
	if err != nil {
		return errExit("direccion invalida")
	}
	filas, err := strconv.Atoi(pos[2])
	if err != nil || filas <= 0 {
		return errExit("filas invalidas")
	}
	cols, err := strconv.Atoi(pos[3])
	if err != nil || cols <= 0 {
		return errExit("cols invalidas")
	}
	fmtTipo, err := binols.ParseTipoNumericoCLI(pos[4])
	if err != nil {
		return errExit(err.Error())
	}
	eje, _ := flagValor(args, "--eje")
	img, fmtImg, err := binols.LeerImagenConFormato(pos[0])
	if err != nil {
		return errExit(err.Error())
	}
	antes, despues, err := binols.InterpolarMapa(img, dir, filas, cols, fmtTipo, esBigEndianFlag(args), eje)
	if err != nil {
		return errExit(err.Error())
	}
	dst, err := guardarImagenDestino(pos[0], img, fmtImg, args)
	if err != nil {
		return errExit(err.Error())
	}
	hPath := rutaHistorialDefecto(pos[0], args)
	if h, err := binols.CargarHistorial(hPath); err == nil {
		h.RegistrarCambio("interpolar", dir, antes, despues)
		_ = binols.GuardarHistorial(hPath, h)
	}
	fmt.Printf("Interpolado %dx%d (%s) @ 0x%X -> %s\n", filas, cols, fmtTipo.Nombre(), dir, dst)
	return 0
}

func cmdQuitarLinea(args []string) int {
	pos := posArgsSinFlags(args, map[string]bool{"--fila": true, "--col": true, "--relleno": true, "--order": true, "--historial": true, "--salida": true})
	if len(pos) < 5 {
		return errExit("uso: quitar-linea <bin> <dir> <filas> <cols> <tipo> (--fila N | --col N) [--relleno 0]")
	}
	dir, err := parseUint64Arg(pos[1])
	if err != nil {
		return errExit("direccion invalida")
	}
	filas, err := strconv.Atoi(pos[2])
	if err != nil || filas <= 0 {
		return errExit("filas invalidas")
	}
	cols, err := strconv.Atoi(pos[3])
	if err != nil || cols <= 0 {
		return errExit("cols invalidas")
	}
	fmtTipo, err := binols.ParseTipoNumericoCLI(pos[4])
	if err != nil {
		return errExit(err.Error())
	}
	fila, col := -1, -1
	if s, ok := flagRawValor(args, "--fila"); ok {
		if v, err := strconv.Atoi(s); err == nil {
			fila = v
		}
	}
	if s, ok := flagRawValor(args, "--col"); ok {
		if v, err := strconv.Atoi(s); err == nil {
			col = v
		}
	}
	relleno := 0.0
	if s, ok := flagRawValor(args, "--relleno"); ok {
		if v, err := strconv.ParseFloat(s, 64); err == nil {
			relleno = v
		}
	}
	img, fmtImg, err := binols.LeerImagenConFormato(pos[0])
	if err != nil {
		return errExit(err.Error())
	}
	antes, despues, err := binols.QuitarFilaOColumna(img, dir, filas, cols, fmtTipo, esBigEndianFlag(args), fila, col, relleno)
	if err != nil {
		return errExit(err.Error())
	}
	dst, err := guardarImagenDestino(pos[0], img, fmtImg, args)
	if err != nil {
		return errExit(err.Error())
	}
	hPath := rutaHistorialDefecto(pos[0], args)
	if h, err := binols.CargarHistorial(hPath); err == nil {
		h.RegistrarCambio("quitar-linea", dir, antes, despues)
		_ = binols.GuardarHistorial(hPath, h)
	}
	fmt.Printf("Linea eliminada (fila=%d col=%d) @ 0x%X -> %s\n", fila, col, dir, dst)
	return 0
}

func cmdExportPropProyecto(args []string) int {
	pos := posArgsSinFlags(args, map[string]bool{"--salida": true})
	if len(pos) < 1 {
		return errExit("uso: export-prop-proyecto <a2l> [bin] [--salida f.json]")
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
	b, _ := json.MarshalIndent(props, "", "  ")
	return escribirSalidaOTexto(args, string(b)+"\n")
}

func cmdImportPropProyecto(args []string) int {
	pos := posArgsSinFlags(args, map[string]bool{"--salida": true})
	if len(pos) < 1 {
		return errExit("uso: import-prop-proyecto <prop.json> [--salida f.json]")
	}
	raw, err := os.ReadFile(pos[0])
	if err != nil {
		return errExit(err.Error())
	}
	var props binols.PropiedadesProyecto
	if err := json.Unmarshal(raw, &props); err != nil {
		return errExit("JSON de propiedades invalido: " + err.Error())
	}
	if strings.TrimSpace(props.Nombre) == "" {
		return errExit("propiedades sin campo 'nombre'")
	}
	b, _ := json.MarshalIndent(props, "", "  ")
	return escribirSalidaOTexto(args, string(b)+"\n")
}

func cmdActualizarKFCSV(args []string) int {
	pos := posArgsSinFlags(args, map[string]bool{"--salida": true})
	if len(pos) < 2 {
		return errExit("uso: actualizar-kf-csv <a2l> <lista.csv> [--salida f.json]")
	}
	a2l, err := leerA2l(pos[0])
	if err != nil {
		return errExit(err.Error())
	}
	ecu := binols.EcuDesdeA2l(a2l)
	csvBytes, err := os.ReadFile(pos[1])
	if err != nil {
		return errExit(err.Error())
	}
	res, err := binols.ActualizarKFDesdeCSV(ecu, string(csvBytes))
	if err != nil {
		return errExit(err.Error())
	}
	b, _ := json.MarshalIndent(res, "", "  ")
	return escribirSalidaOTexto(args, string(b)+"\n")
}

func cmdImportPaquete(args []string) int {
	pos := posArgsSinFlags(args, map[string]bool{"--salida": true})
	if len(pos) < 1 {
		return errExit("uso: import-paquete <paquete.kp|.json> [--salida f.json]")
	}
	raw, err := os.ReadFile(pos[0])
	if err != nil {
		return errExit(err.Error())
	}
	if strings.HasSuffix(strings.ToLower(pos[0]), ".json") {
		var anyObj any
		if err := json.Unmarshal(raw, &anyObj); err != nil {
			return errExit("paquete JSON invalido: " + err.Error())
		}
		b, _ := json.MarshalIndent(anyObj, "", "  ")
		return escribirSalidaOTexto(args, string(b)+"\n")
	}
	kp, err := binols.LeerKp(raw)
	if err != nil {
		return errExit(err.Error())
	}
	b, _ := json.MarshalIndent(kp, "", "  ")
	return escribirSalidaOTexto(args, string(b)+"\n")
}

func cmdTraducirMapas(args []string) int {
	pos := posArgsSinFlags(args, map[string]bool{"--salida": true})
	if len(pos) < 2 {
		return errExit("uso: traducir-mapas <a2l> <diccionario.csv|.json> [--salida f.json]")
	}
	a2l, err := leerA2l(pos[0])
	if err != nil {
		return errExit(err.Error())
	}
	ecu := binols.EcuDesdeA2l(a2l)
	raw, err := os.ReadFile(pos[1])
	if err != nil {
		return errExit(err.Error())
	}
	dic := map[string]string{}
	if strings.HasSuffix(strings.ToLower(pos[1]), ".json") {
		if err := json.Unmarshal(raw, &dic); err != nil {
			return errExit("diccionario JSON invalido: " + err.Error())
		}
	} else {
		r := csv.NewReader(strings.NewReader(string(raw)))
		r.FieldsPerRecord = -1
		rows, err := r.ReadAll()
		if err != nil {
			return errExit("diccionario CSV invalido: " + err.Error())
		}
		for _, row := range rows {
			if len(row) >= 2 && strings.TrimSpace(row[0]) != "" {
				dic[strings.TrimSpace(row[0])] = strings.TrimSpace(row[1])
			}
		}
	}
	res := binols.TraducirTextosMapas(ecu, dic)
	b, _ := json.MarshalIndent(res, "", "  ")
	return escribirSalidaOTexto(args, string(b)+"\n")
}
