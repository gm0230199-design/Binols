package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime/debug"
	"strconv"
	"strings"

	"binols"
	"binols/ui"
)

const ayudaTexto = `Winos 7.2.2 — editor de mapas de ECU (A2L / Intel HEX / S-record)

USO:
  winos <comando> [opciones]

COMANDOS:
  info <archivo.a2l>                 Resumen del A2L (ECU, segmentos, mapas)
  list <archivo.a2l> [--filter txt]  Lista de caracteristicas
  get <a2l> <bin> <caracteristica>   Valor de una caracteristica
  set <a2l> <bin> <caracteristica> <valor>
                                     Escribe un valor en el binario y guarda
                                     el binario (deja copia .bak)
  export <a2l> <bin> <salida.csv>    Exporta todas las caracteristicas a CSV
  diff <a2l_a> <bin_a> <a2l_b> <bin_b>
                                     Compara dos calibraciones
  hex-info <archivo.hex|.s19>        Resumen de la imagen de memoria
  hex-dump <archivo> [dir] [bytes]   Volcado hexadecimal
  verify <a2l> <bin>                 Verificacion (round-trip, direcciones,
                                     formatos) — sale con 1 si algo falla
  checksum <bin> <algoritmo> <inicio> <fin>
                                     Calcula el checksum de un rango de la
                                     imagen. Algoritmos: crc8, crc16-ccitt,
                                     crc16-modbus, crc16-genibus, crc32,
                                     adler32, sum8, sum16, sum32, complemento
  checksum-scan <bin> [inicio] [fin]
                                     Reconoce checksums en la imagen sin
                                     plugin externo (el equivalente local del
                                     "Search checksum" de WinOLS)
  checksum-fix <bin> <algoritmo> <inicio> <fin> <dir_checksum>
                                     Calcula y escribe el checksum en
                                     <dir_checksum>; deja copia .bak
  damos-import <bin> <lista.csv|.json> [salida]
                                     Importa una lista DAMOS (CSV o JSON) y
                                     escribe los valores en el binario
  perfiles                          Catalogo de perfiles de checksum por familia
                                     de ECU (equivale a los plugins OLS2xx).
                                     --familia <f> filtra por familia;
                                     --escanea <bin> busca checksums en la
                                     imagen; --plugin <id> limita a un perfil
  data-areas <bin> [--relleno 0xFF] [--hueco N] [--compara <bin>]
                                     Detecta las zonas de datos de la imagen y
                                     el byte de relleno (equivalente a OLS550)
  stats <bin>                       Estadisticas de la imagen (histograma, byte
                                     de relleno, media, desviacion)
  shadow <a2l> <bin_a> <bin_b>      Compara dos imagenes y separa los cambios
                                     visibles de los "shadow data" (cambios que
                                     ningun mapa explica)
  proyecto <a2l> [bin] [--filtro t] [--exporta f]
                                     Arbol proyecto -> versiones -> mapas, con
                                     filtros (como "Projects, Versions & Maps")
  informe <a2l> <bin> <mapa> <filas> <cols> [--html f] [--csv f]
                                     Informe del mapa, imprimible (HTML) o CSV
  mapas <bin> <dir> <filas> <cols> <tipo>
                                     Lee un mapa con un tipo propietario:
                                     bosch8, bosch16, bosch2, bosch3, bosch4,
                                     temic, siemens, float
  script <fichero.winolsskript> [--bin <hex>] [--ejecuta]
                                     Analiza un script de WinOLS (14 verbos) y
                                     con --ejecuta lo aplica a la imagen.
                                     --chassis/--producer/--model/--softwareversion/
                                     --softwaresize rellenan el contexto del
                                     proyecto para los 'check_property'
  formatos <fichivo.olc|.kp|.pep>
                                     Lee un formato propietario de WinOLS:
                                     descripcion de chip (.olc), proyecto
                                     serializado (.kp) o configuracion de
                                     Prog-Express (.pep)
  reglas <a2l>                      Reglas de nomenclatura y metrica de
                                     calidad (WinOLS 5); muestra que nombres
                                     se renombrarian, sin escribir nada
  quickfix <a2l> <bin>              Propone las correcciones automaticas
                                     (QuickFix): valores fuera de rango,
                                     nombres no conformes, checksums erroneos
  zeiger <a2l> <bin>                Tabla de punteros (Zeiger-Tabellen): donde
                                     la flash referencia los mapas
  buscar <a2l> <consulta> [--limite N]
                                     Busqueda full-text en las caracteristicas
  tricore <bin>                      Checksums Bosch Tricore: CRC32 con
                                     semilla, ADD32, ADD16 y CVN
  comparar <bin_a> <bin_b>           Regiones que difieren entre dos binarios,
                                     sin necesidad de A2L
  receta <receta.json> <bin>         Localiza los mapas de una receta OpenDAMOS
                                     en la imagen, por la huella de sus ejes
  emisiones <catalogo|plan|aplicar>
                                     Motor de emisiones (DPF / EGR): localiza
                                     los mapas por nombre y propone la accion.
                                     --a2l/--receta fuente, --bin entrada,
                                     --salida salida, --informe informe.json,
                                     --alcance egr|dpf|todas
  help                              Esta ayuda

OPCIONES:
  --filter <texto>                  Filtra la lista de caracteristicas
  --order be|le                      Fuerza el orden de bytes de todos los
                                     valores, ignorando el BYTE_ORDER del A2L.
                                     ` + "`be`" + ` = big endian (MSB_LAST), ` + "`le`" + ` =
                                     little endian (MSB_FIRST). Util cuando el
                                     A2L no lo declara o declara lo que no es.

NOTAS:
  - El nucleo no hace red, no escribe en el registro y no toca el disco
    fuera de los ficheros que se le pidan.
  - Un valor se escribe SIEMPRE dentro del rango del binario original: si
    la direccion no existe en la imagen, la operacion falla.
  - MSB_LAST se interpreta como big endian (convencion habitual en
    calibracion de automocion) y MSB_FIRST como little endian.
`

func main() {
	os.Exit(run(os.Args[1:]))
}

func errExit(msg string) int {
	fmt.Fprintf(os.Stderr, "winos: %s\n", msg)
	return 1
}

func leerA2l(ruta string) (*binols.A2l, error) {
	b, err := os.ReadFile(ruta)
	if err != nil {
		return nil, fmt.Errorf("no se lee %s: %v", ruta, err)
	}
	a, err := binols.ParseA2l(string(b))
	if err != nil {
		return nil, fmt.Errorf("%s no es un A2L valido: %v", ruta, err)
	}
	return a, nil
}

func flagValor(args []string, nombre string) (string, bool) {
	for i := 0; i+1 < len(args); i++ {
		if args[i] == nombre {
			return strings.ToLower(args[i+1]), true
		}
	}
	return "", false
}

func aplicarOrden(ecu *binols.Ecu, over string, ok bool) {
	if !ok {
		return
	}
	nuevo := ""
	switch over {
	case "be", "big", "big-endian":
		nuevo = "MSB_LAST"
	case "le", "little", "little-endian":
		nuevo = "MSB_FIRST"
	default:
		return
	}
	for i := range ecu.Caracteristicas {
		ecu.Caracteristicas[i].ByteOrder = nuevo
	}
}

func withExtensionBak(ruta string) string {
	ext := filepath.Ext(ruta)
	if ext == "" || strings.EqualFold(ext, ".bak") {
		return ruta + ".bak"
	}
	return ruta[:len(ruta)-len(ext)] + ".bak"
}

func copyFileBestEffort(src, dst string) {
	if b, err := os.ReadFile(src); err == nil {
		_ = os.WriteFile(dst, b, 0644)
	}
}

func run(args []string) int {
	if len(args) == 0 {
		fmt.Print(ayudaTexto)
		return 0
	}
	switch args[0] {
	case "help", "--help", "-h":
		fmt.Print(ayudaTexto)
		return 0
	case "info":
		return cmdInfo(args[1:])
	case "list":
		return cmdList(args[1:])
	case "get":
		return cmdGet(args[1:])
	case "set":
		return cmdSet(args[1:])
	case "export":
		return cmdExport(args[1:])
	case "diff":
		return cmdDiff(args[1:])
	case "hex-info":
		return cmdHexInfo(args[1:])
	case "hex-dump":
		return cmdHexDump(args[1:])
	case "verify":
		return cmdVerify(args[1:])
	case "checksum":
		return cmdChecksum(args[1:])
	case "checksum-scan":
		return cmdChecksumScan(args[1:])
	case "checksum-fix":
		return cmdChecksumFix(args[1:])
	case "damos-import":
		return cmdDamosImport(args[1:])
	case "perfiles":
		return cmdPerfiles(args[1:])
	case "data-areas":
		return cmdDataAreas(args[1:])
	case "stats":
		return cmdStats(args[1:])
	case "shadow":
		return cmdShadow(args[1:])
	case "proyecto":
		return cmdProyecto(args[1:])
	case "script":
		return cmdScript(args[1:])
	case "formatos":
		return cmdFormatos(args[1:])
	case "informe":
		return cmdInforme(args[1:])
	case "mapas":
		return cmdMapas(args[1:])
	case "reglas":
		return cmdReglas(args[1:])
	case "quickfix":
		return cmdQuickfix(args[1:])
	case "zeiger":
		return cmdZeiger(args[1:])
	case "buscar":
		return cmdBuscar(args[1:])
	case "tricore":
		return cmdTricore(args[1:])
	case "comparar":
		return cmdComparar(args[1:])
	case "receta":
		return cmdReceta(args[1:])
	case "emisiones":
		return cmdEmisiones(args[1:])
	case "ui":
		return cmdUI(args[1:])
	default:
		if code, ok := runContrato474(args[0], args[1:]); ok {
			return code
		}
		return errExit(fmt.Sprintf("comando desconocido '%s'. Escribe 'winos help'.", args[0]))
	}
}

func cmdInfo(args []string) int {
	if len(args) == 0 {
		return errExit("info necesita <archivo.a2l>")
	}
	a2l, err := leerA2l(args[0])
	if err != nil {
		return errExit(err.Error())
	}
	ecu := binols.EcuDesdeA2l(a2l)
	over, ok := flagValor(args, "--order")
	aplicarOrden(ecu, over, ok)
	fmt.Printf("A2L: %s\n", args[0])
	fmt.Printf("  lineas: %d\n", a2l.Len())
	if ecu.Nombre != "" {
		fmt.Printf("  ECU: %s\n", ecu.Nombre)
	}
	fmt.Printf("  segmentos de memoria: %d\n", len(ecu.Segmentos))
	for _, s := range ecu.Segmentos {
		var addr, size uint64
		if s.Address != nil {
			addr = *s.Address
		}
		if s.Size != nil {
			size = *s.Size
		}
		fmt.Printf("    %s | dir=0x%X | tam=0x%X | %s | %s | deposit=%s\n",
			s.Nombre, addr, size, s.PrgType, s.MemoryType, s.Deposit)
	}
	fmt.Printf("  caracteristicas: %d\n", len(ecu.Caracteristicas))
	fmt.Printf("  ejes: %d\n", len(ecu.Ejes))
	fmt.Printf("  mapas (metodos compuestos): %d\n", len(ecu.Mapas))
	for _, m := range ecu.Mapas {
		fmt.Printf("    %s | %s | ejes=%s\n", m.Nombre, m.Kind.String(), binols.FormatStringSliceRust(m.RefAxis))
	}
	return 0
}

func cmdList(args []string) int {
	if len(args) == 0 {
		return errExit("list necesita <archivo.a2l>")
	}
	filtro, hasFiltro := flagValor(args, "--filter")
	a2l, err := leerA2l(args[0])
	if err != nil {
		return errExit(err.Error())
	}
	ecu := binols.EcuDesdeA2l(a2l)
	over, ok := flagValor(args, "--order")
	aplicarOrden(ecu, over, ok)
	fmt.Printf("%-40s %-10s %-12s UNIDAD\n", "NOMBRE", "TIPO", "DIRECCION")
	for _, c := range ecu.Caracteristicas {
		if hasFiltro && !strings.Contains(strings.ToLower(c.Nombre), filtro) {
			continue
		}
		fmt.Printf("%-40s %-10s %-12s %s\n",
			c.Nombre, c.Format.Nombre(), binols.FormatHexAddr(c.Address), c.Unit)
	}
	return 0
}

func cmdGet(args []string) int {
	if len(args) < 3 {
		return errExit("get necesita <a2l> <bin> <caracteristica>")
	}
	a2l, err := leerA2l(args[0])
	if err != nil {
		return errExit(err.Error())
	}
	img, err := binols.LeerImagen(args[1])
	if err != nil {
		return errExit(err.Error())
	}
	ecu := binols.EcuDesdeA2l(a2l)
	over, ok := flagValor(args, "--order")
	aplicarOrden(ecu, over, ok)
	c := ecu.Characteristic(args[2])
	if c == nil {
		return errExit(fmt.Sprintf("no existe la caracteristica '%s'", args[2]))
	}
	if c.Address == nil {
		return errExit(fmt.Sprintf("'%s' no tiene ADDRESS", c.Nombre))
	}
	dir := *c.Address
	readDir := dir
	if off, ok := ecu.ResolverDireccion(img, dir); ok {
		readDir = off
	}
	v, err := binols.LeerValor(img, readDir, c.Format, c.ByteOrder, c.Format.Tamano())
	if err != nil {
		return errExit(err.Error())
	}
	fmt.Printf("%s = %s  (tipo %s, dir 0x%X, unidad %s)\n",
		c.Nombre, v.String(), c.Format.Nombre(), dir, c.Unit)
	return 0
}

func cmdSet(args []string) int {
	if len(args) < 4 {
		return errExit("set necesita <a2l> <bin> <caracteristica> <valor>")
	}
	rutaBin := args[1]
	valor, err := strconv.ParseInt(args[3], 10, 64)
	if err != nil {
		return errExit(fmt.Sprintf("'%s' no es un numero entero", args[3]))
	}
	a2l, err := leerA2l(args[0])
	if err != nil {
		return errExit(err.Error())
	}
	img, formato, err := binols.LeerImagenConFormato(rutaBin)
	if err != nil {
		return errExit(err.Error())
	}
	ecu := binols.EcuDesdeA2l(a2l)
	over, ok := flagValor(args, "--order")
	aplicarOrden(ecu, over, ok)
	c := ecu.Characteristic(args[2])
	if c == nil {
		return errExit(fmt.Sprintf("no existe la caracteristica '%s'", args[2]))
	}
	if c.Address == nil {
		return errExit(fmt.Sprintf("'%s' no tiene ADDRESS", c.Nombre))
	}
	dir := *c.Address
	writeDir := dir
	if off, ok := ecu.ResolverDireccion(img, dir); ok {
		writeDir = off
	}
	if c.Format == binols.FormatFloat || c.Format == binols.FormatDouble {
		return errExit("este valor es de punto flotante: usa la GUI (winos-gui) para editarlo")
	}
	if err := binols.EscribirValor(img, writeDir, c.Format, c.ByteOrder, valor); err != nil {
		return errExit(fmt.Sprintf("no se puede escribir en 0x%X: %v", dir, err))
	}
	bakBin := withExtensionBak(rutaBin)
	copyFileBestEffort(rutaBin, bakBin)
	if err := binols.EscribirImagen(rutaBin, img, formato); err != nil {
		return errExit(err.Error())
	}
	fmt.Printf("%s = %d guardado en %s (copia en %s)\n", c.Nombre, valor, rutaBin, bakBin)
	return 0
}

func cmdExport(args []string) int {
	if len(args) < 3 {
		return errExit("export necesita <a2l> <bin> <salida.csv>")
	}
	prevGC := debug.SetGCPercent(-1)
	defer debug.SetGCPercent(prevGC)
	a2l, err := leerA2l(args[0])
	if err != nil {
		return errExit(err.Error())
	}
	img, err := binols.LeerImagen(args[1])
	if err != nil {
		return errExit(err.Error())
	}
	ecu := binols.EcuDesdeA2l(a2l)
	over, ok := flagValor(args, "--order")
	aplicarOrden(ecu, over, ok)
	var csv strings.Builder
	csv.WriteString("nombre,tipo,direccion,valor,unidad,limite_inf,limite_sup\n")
	n := 0
	for _, c := range ecu.Caracteristicas {
		if c.Address == nil {
			continue
		}
		dir := *c.Address
		readDir := dir
		if off, ok := ecu.ResolverDireccion(img, dir); ok {
			readDir = off
		}
		valStr := ""
		if v, err := binols.LeerValor(img, readDir, c.Format, c.ByteOrder, c.Format.Tamano()); err == nil {
			valStr = v.String()
		}
		lowStr := ""
		if c.Lower != nil {
			lowStr = binols.FormatFloatRust(*c.Lower)
		}
		upStr := ""
		if c.Upper != nil {
			upStr = binols.FormatFloatRust(*c.Upper)
		}
		fmt.Fprintf(&csv, "%s,%s,0x%X,%s,%s,%s,%s\n",
			c.Nombre, c.Format.Nombre(), dir, valStr, c.Unit, lowStr, upStr)
		n++
	}
	if err := os.WriteFile(args[2], []byte(csv.String()), 0644); err != nil {
		return errExit(fmt.Sprintf("no se escribe %s: %v", args[2], err))
	}
	fmt.Printf("exportadas %d caracteristicas a %s\n", n, args[2])
	return 0
}

func cmdDiff(args []string) int {
	if len(args) < 4 {
		return errExit("diff necesita <a2l_a> <bin_a> <a2l_b> <bin_b>")
	}
	a2lA, err := leerA2l(args[0])
	if err != nil {
		return errExit(err.Error())
	}
	a2lB, err := leerA2l(args[2])
	if err != nil {
		return errExit(err.Error())
	}
	imgA, err := binols.LeerImagen(args[1])
	if err != nil {
		return errExit(err.Error())
	}
	imgB, err := binols.LeerImagen(args[3])
	if err != nil {
		return errExit(err.Error())
	}
	ecu := binols.EcuDesdeA2l(a2lA)
	over, ok := flagValor(args, "--order")
	aplicarOrden(ecu, over, ok)
	dv := binols.CompararValores(ecu, imgA, imgB)
	dd := binols.CompararDefiniciones(a2lA, a2lB)

	fmt.Println("== cambios de VALOR ==")
	for _, c := range dv.Cambios {
		if c.Kind == binols.CambioValor {
			fmt.Printf("  %s: %s -> %s\n", c.Nombre, c.AntesVal.String(), c.DespuesVal.String())
		}
	}
	fmt.Println("== cambios de DEFINICION (deben ser 0 en una edicion) ==")
	for _, c := range dd.Cambios {
		switch c.Kind {
		case binols.CambioDefinicion:
			fmt.Printf("  %s.%s: %s -> %s\n", c.Nombre, c.Campo, c.AntesStr, c.DespuesStr)
		case binols.CambioPresencia:
			donde := "B"
			if c.EnA {
				donde = "A"
			}
			fmt.Printf("  %s: solo en %s\n", c.Nombre, donde)
		}
	}
	fmt.Printf("\nresumen: %d valores, %d definiciones\n", dv.CambiosDeValor(), dd.CambiosDeDefinicion())
	if dd.HayCambiosEstructurales() {
		return 1
	}
	return 0
}

func cmdHexInfo(args []string) int {
	if len(args) == 0 {
		return errExit("hex-info necesita <archivo>")
	}
	img, err := binols.LeerImagen(args[0])
	if err != nil {
		return errExit(err.Error())
	}
	fmt.Printf("imagen: %s\n", args[0])
	fmt.Printf("  segmentos: %d\n", img.NumSegmentos())
	fmt.Printf("  bytes: %d\n", img.TotalBytes())
	for i := range img.Segmentos {
		s := &img.Segmentos[i]
		fin := s.Fin()
		if fin > 0 {
			fin--
		}
		fmt.Printf("    0x%08X .. 0x%08X  (%d bytes)\n", s.Inicio, fin, len(s.Bytes))
	}
	return 0
}

func cmdHexDump(args []string) int {
	if len(args) == 0 {
		return errExit("hex-dump necesita <archivo> [dir] [bytes]")
	}
	img, err := binols.LeerImagen(args[0])
	if err != nil {
		return errExit(err.Error())
	}
	var dir uint64
	if len(img.Segmentos) > 0 {
		dir = img.Segmentos[0].Inicio
	}
	if len(args) > 1 {
		s := args[1]
		if strings.HasPrefix(s, "0x") || strings.HasPrefix(s, "0X") {
			if v, err := strconv.ParseUint(s[2:], 16, 64); err == nil {
				dir = v
			}
		}
	}
	n := 64
	if len(args) > 2 {
		if v, err := strconv.Atoi(args[2]); err == nil && v >= 0 {
			n = v
		}
	}
	for fila := 0; fila < n; fila += 16 {
		base := dir + uint64(fila)
		var hexBuf strings.Builder
		var asciiBuf strings.Builder
		for i := 0; i < 16; i++ {
			if fila+i >= n {
				break
			}
			if b, ok := img.Byte(base + uint64(i)); ok {
				fmt.Fprintf(&hexBuf, "%02X ", b)
				if b >= 32 && b < 127 {
					asciiBuf.WriteByte(b)
				} else {
					asciiBuf.WriteByte('.')
				}
			} else {
				hexBuf.WriteString("   ")
				asciiBuf.WriteByte(' ')
			}
		}
		fmt.Printf("%08X  %s |%s|\n", base, hexBuf.String(), asciiBuf.String())
	}
	return 0
}

func cmdVerify(args []string) int {
	if len(args) < 2 {
		return errExit("verify necesita <a2l> <bin>")
	}
	raw, err := os.ReadFile(args[0])
	if err != nil {
		return errExit(fmt.Sprintf("no se lee %s: %v", args[0], err))
	}
	texto := string(raw)
	fallos := 0
	a2l, err := binols.ParseA2l(texto)
	if err != nil {
		fmt.Printf("FALLO el A2L no se puede analizar: %v\n", err)
		return 1
	}
	if a2l.ToText() == texto {
		fmt.Println("OK   round-trip del A2L: identico byte a byte")
	} else {
		fmt.Println("FALLO round-trip del A2L: la reconstruccion NO es identica")
		fallos++
	}
	img, err := binols.LeerImagen(args[1])
	if err != nil {
		fmt.Printf("FALLO %v\n", err)
		return 1
	}
	ecu := binols.EcuDesdeA2l(a2l)
	over, ok := flagValor(args, "--order")
	aplicarOrden(ecu, over, ok)

	fuera := 0
	sinTipo := 0
	conDir := 0
	for _, c := range ecu.Caracteristicas {
		if c.Address != nil {
			conDir++
			dir := *c.Address
			if _, ok := ecu.ResolverDireccion(img, dir); !ok {
				fmt.Printf("FALLO '%s' apunta a 0x%X, fuera de la imagen\n", c.Nombre, dir)
				fuera++
			}
		} else {
			fmt.Printf("AVISO '%s' no tiene ADDRESS\n", c.Nombre)
		}
		if c.Format == binols.FormatOtro {
			fmt.Printf("AVISO '%s' tiene un TYPE no estandar: %s\n", c.Nombre, c.Format.Nombre())
			sinTipo++
		}
	}
	if len(ecu.Caracteristicas) > 0 && conDir == 0 {
		fmt.Printf("FALLO ninguna de las %d caracteristicas tiene ADDRESS valido\n", len(ecu.Caracteristicas))
		fallos++
	}
	if len(ecu.Caracteristicas) > 0 && sinTipo == len(ecu.Caracteristicas) {
		fmt.Printf("FALLO ninguna de las %d caracteristicas tiene formato/TYPE resoluble\n", len(ecu.Caracteristicas))
		fallos++
	}
	fmt.Printf("OK   %d caracteristicas comprobadas | %d fuera de la imagen | %d tipos no estandar\n",
		len(ecu.Caracteristicas), fuera, sinTipo)
	fallos += fuera
	fmt.Printf("\nverificacion: %d fallos\n", fallos)
	if fallos == 0 {
		return 0
	}
	return 1
}

func cmdChecksum(args []string) int {
	if len(args) < 4 {
		return errExit("checksum necesita <bin> <algoritmo> <inicio> <fin>")
	}
	img, err := binols.LeerImagen(args[0])
	if err != nil {
		return errExit(err.Error())
	}
	alg, ok := binols.ParseAlgoritmo(args[1])
	if !ok {
		return errExit(fmt.Sprintf("'%s' no es un algoritmo. Usa: crc8, crc16-ccitt, crc16-modbus, crc32, sum8, sum16, sum32, complemento", args[1]))
	}
	inicio, ok := binols.ParseDireccion(args[2])
	if !ok {
		return errExit(fmt.Sprintf("'%s' no es una direccion valida", args[2]))
	}
	fin, ok := binols.ParseDireccion(args[3])
	if !ok {
		return errExit(fmt.Sprintf("'%s' no es una direccion valida", args[3]))
	}
	v, ok := binols.ChecksumDeRango(img, alg, inicio, fin)
	if !ok {
		return errExit("el rango no se puede leer de la imagen")
	}
	fmt.Printf("%s sobre 0x%X..0x%X = 0x%X (%d)\n", alg.Nombre(), inicio, fin, v, v)
	return 0
}

func cmdChecksumScan(args []string) int {
	if len(args) == 0 {
		return errExit("checksum-scan necesita <bin> [inicio] [fin]")
	}
	prevGC := debug.SetGCPercent(-1)
	defer debug.SetGCPercent(prevGC)
	img, err := binols.LeerImagen(args[0])
	if err != nil {
		return errExit(err.Error())
	}
	var inicio uint64
	if len(args) > 1 {
		v, ok := binols.ParseDireccion(args[1])
		if !ok {
			return errExit(fmt.Sprintf("'%s' no es una direccion valida", args[1]))
		}
		inicio = v
	}
	var fin uint64
	if len(args) > 2 {
		v, ok := binols.ParseDireccion(args[2])
		if !ok {
			return errExit(fmt.Sprintf("'%s' no es una direccion valida", args[2]))
		}
		fin = v
	} else {
		for i := range img.Segmentos {
			if f := img.Segmentos[i].Fin(); f > fin {
				fin = f
			}
		}
	}
	if fin <= inicio {
		return errExit("el rango de busqueda esta vacio")
	}
	lim := binols.LimitesDefecto(inicio, fin)
	hallazgos := binols.Reconocer(img, lim)
	if len(hallazgos) == 0 {
		fmt.Printf("No se ha reconocido ningun checksum en 0x%X..0x%X\n", inicio, fin)
		return 0
	}
	fmt.Printf("Checksums reconocidos (%d):\n", len(hallazgos))
	for _, h := range hallazgos {
		fmt.Printf("  %s\n", h.Texto())
	}
	return 0
}

func cmdChecksumFix(args []string) int {
	if len(args) < 5 {
		return errExit("checksum-fix necesita <bin> <algoritmo> <inicio> <fin> <dir_checksum>")
	}
	rutaBin := args[0]
	img, formato, err := binols.LeerImagenConFormato(rutaBin)
	if err != nil {
		return errExit(err.Error())
	}
	alg, ok := binols.ParseAlgoritmo(args[1])
	if !ok {
		return errExit(fmt.Sprintf("'%s' no es un algoritmo", args[1]))
	}
	inicio, ok := binols.ParseDireccion(args[2])
	if !ok {
		return errExit(fmt.Sprintf("'%s' no es una direccion valida", args[2]))
	}
	fin, ok := binols.ParseDireccion(args[3])
	if !ok {
		return errExit(fmt.Sprintf("'%s' no es una direccion valida", args[3]))
	}
	dirCk, ok := binols.ParseDireccion(args[4])
	if !ok {
		return errExit(fmt.Sprintf("'%s' no es una direccion valida", args[4]))
	}
	perfil := binols.NuevoPerfil("manual", alg, inicio, fin, dirCk)
	antes, hasAntes := perfil.ValorActual(img)
	bytes, ok := perfil.Corregir(img)
	if !ok {
		return errExit("no se puede corregir el checksum en esa posicion")
	}
	bakBin := withExtensionBak(rutaBin)
	copyFileBestEffort(rutaBin, bakBin)
	if err := binols.EscribirImagen(rutaBin, img, formato); err != nil {
		return errExit(err.Error())
	}
	partes := make([]string, len(bytes))
	for i, b := range bytes {
		partes[i] = fmt.Sprintf("%02X", b)
	}
	antesStr := "n/d"
	if hasAntes {
		antesStr = fmt.Sprintf("0x%X", antes)
	}
	fmt.Printf("checksum %s escrito en 0x%X: %s (antes: %s)\n",
		alg.Nombre(), dirCk, strings.Join(partes, " "), antesStr)
	fmt.Printf("binario guardado en %s (copia en %s)\n", rutaBin, bakBin)
	return 0
}

func cmdDamosImport(args []string) int {
	if len(args) < 2 {
		return errExit("damos-import necesita <bin> <lista.csv|.json> [salida]")
	}
	rutaBin := args[0]
	img, formato, err := binols.LeerImagenConFormato(rutaBin)
	if err != nil {
		return errExit(err.Error())
	}
	rawLista, err := os.ReadFile(args[1])
	if err != nil {
		return errExit(fmt.Sprintf("no se lee %s: %v", args[1], err))
	}
	entradas, err := binols.ParsearDamos(string(rawLista))
	if err != nil {
		return errExit(fmt.Sprintf("%s: %v", args[1], err))
	}
	fmt.Printf("Lista DAMOS: %d entradas\n", len(entradas))
	resultado, err := binols.AplicarDamos(img, entradas)
	if err != nil {
		return errExit(err.Error())
	}
	destino := rutaBin
	if len(args) > 2 {
		destino = args[2]
	}
	if destino != rutaBin {
		bakBin := withExtensionBak(rutaBin)
		copyFileBestEffort(rutaBin, bakBin)
	}
	formatoDestino := formato
	if destino != rutaBin {
		formatoDestino = binols.FormatoPorExtension(destino)
	}
	if err := binols.EscribirImagen(destino, img, formatoDestino); err != nil {
		return errExit(err.Error())
	}
	fmt.Printf("Escritas: %d, omitidas (direccion inexistente): %d -> %s\n",
		resultado.Escritas, resultado.Omitidas, destino)
	return 0
}

func cmdPerfiles(args []string) int {
	if familia, ok := flagValor(args, "--familia"); ok {
		ps := binols.PerfilesPorFamilia(familia)
		if len(ps) == 0 {
			return errExit(fmt.Sprintf("sin perfiles para la familia '%s'", familia))
		}
		fmt.Printf("Perfiles de la familia %s (%d):\n", familia, len(ps))
		for _, p := range ps {
			algs := p.Algoritmos()
			nombres := make([]string, len(algs))
			for i, a := range algs {
				nombres[i] = a.Nombre()
			}
			fmt.Printf("  %-8s %-30s %s\n", p.ID, p.Nombre, strings.Join(nombres, ", "))
		}
		return 0
	}

	if bin, ok := flagValor(args, "--escanea"); ok {
		img, err := binols.LeerImagen(bin)
		if err != nil {
			return errExit(err.Error())
		}
		lim := binols.LimitesDefecto(0, uint64(img.TotalBytes()))
		var encontrados []binols.AplicacionPerfil
		if pid, hasPid := flagValor(args, "--plugin"); hasPid {
			p, ok := binols.PerfilPorID(pid)
			if !ok {
				return errExit(fmt.Sprintf("perfil de plugin desconocido: '%s'", pid))
			}
			encontrados = binols.EscanearPerfil(img, p, lim)
		} else {
			encontrados = binols.EscanearTodosPerfiles(img, lim)
		}
		if len(encontrados) == 0 {
			fmt.Printf("sin checksums reconocidos en %s\n", bin)
			return 0
		}
		for _, a := range encontrados {
			fmt.Println(a.Texto())
		}
		fmt.Printf("\n%d checksum(s) reconocido(s)\n", len(encontrados))
		return 0
	}

	fmt.Printf("Catalogo de perfiles de checksum por familia de ECU (%d perfiles):\n", len(binols.CatalogoPerfiles))
	for i := range binols.CatalogoPerfiles {
		p := &binols.CatalogoPerfiles[i]
		algs := p.Algoritmos()
		nombres := make([]string, len(algs))
		for j, a := range algs {
			nombres[j] = a.Nombre()
		}
		fmt.Printf("  %-8s %-30s %-10s %s\n", p.ID, p.Nombre, p.Familia, strings.Join(nombres, ", "))
	}
	return 0
}

func cmdScript(args []string) int {
	if len(args) == 0 {
		return errExit("falta el fichero .winolsskript")
	}
	fichero := args[0]
	raw, err := os.ReadFile(fichero)
	if err != nil {
		return errExit(fmt.Sprintf("no se lee %s: %v", fichero, err))
	}
	script, err := binols.AnalizarScript(string(raw))
	if err != nil {
		return errExit(fmt.Sprintf("%s: %v", fichero, err))
	}

	fmt.Printf("Script %s: %d sentencias\n", fichero, script.Len())
	verbos := []string{
		"requires_winols",
		"requires_hexdump",
		"requires_map",
		"replace_mode",
		"check_property",
		"search",
		"replace",
		"set_map_property",
		"begin_insert_map",
		"end_insert_map",
		"begin_requires",
		"end_requires",
		"begin_executable",
		"end_executable",
	}
	for _, v := range verbos {
		if n := script.Cuenta(v); n > 0 {
			fmt.Printf("  %-20s %d\n", v, n)
		}
	}
	for _, a := range script.Avisos {
		fmt.Printf("  aviso: %s\n", a)
	}

	if _, ok := flagValor(args, "--ejecuta"); !ok {
		fmt.Println("\n(add --ejecuta y --bin <hex> para aplicarlo a una imagen)")
		return 0
	}

	bin, ok := flagValor(args, "--bin")
	if !ok {
		return errExit("--ejecuta necesita --bin <imagen.hex>")
	}
	img, err := binols.LeerImagen(bin)
	if err != nil {
		return errExit(err.Error())
	}
	ctx := binols.NuevoContextoScript()
	for _, par := range [][2]string{
		{"--producer", "producer"},
		{"--chassis", "chassis"},
		{"--model", "model"},
		{"--softwareversion", "softwareversion"},
		{"--softwaresize", "softwaresize"},
	} {
		if v, ok := flagValor(args, par[0]); ok {
			ctx.ConPropiedad(par[1], v)
		}
	}

	inf, err := binols.EjecutarScript(script, img, ctx)
	if err != nil {
		return errExit(err.Error())
	}
	fmt.Print(inf.Texto())
	if !inf.EsCorrecto() {
		fmt.Println("\n(script con desviaciones o requisitos sin cumplir)")
		return 1
	}
	return 0
}

func cmdFormatos(args []string) int {
	if len(args) == 0 {
		return errExit("falta el fichero .olc, .kp o .pep")
	}
	fichero := args[0]
	baja := strings.ToLower(fichero)
	if strings.HasSuffix(baja, ".olc") {
		raw, err := os.ReadFile(fichero)
		if err != nil {
			return errExit(fmt.Sprintf("no se lee %s: %v", fichero, err))
		}
		olc, err := binols.LeerOlc(raw)
		if err != nil {
			return errExit(fmt.Sprintf("%s: %v", fichero, err))
		}
		fmt.Print(binols.ResumenOlc(olc))
		return 0
	}
	if strings.HasSuffix(baja, ".kp") {
		raw, err := os.ReadFile(fichero)
		if err != nil {
			return errExit(fmt.Sprintf("no se lee %s: %v", fichero, err))
		}
		kp, err := binols.LeerKp(raw)
		if err != nil {
			return errExit(fmt.Sprintf("%s: %v", fichero, err))
		}
		fmt.Print(binols.ResumenKp(kp))
		return 0
	}
	if strings.HasSuffix(baja, ".pep") {
		raw, err := os.ReadFile(fichero)
		if err != nil {
			return errExit(fmt.Sprintf("no se lee %s: %v", fichero, err))
		}
		pep, err := binols.LeerPep(string(raw))
		if err != nil {
			return errExit(fmt.Sprintf("%s: %v", fichero, err))
		}
		fmt.Print(binols.ResumenPep(pep))
		return 0
	}
	return errExit("solo se leen ficheros .olc, .kp o .pep")
}

func flagRawValor(args []string, nombre string) (string, bool) {
	for i := 0; i+1 < len(args); i++ {
		if args[i] == nombre {
			return args[i+1], true
		}
	}
	return "", false
}

func cmdEmisionesCatalogo() int {
	fmt.Print("Catalogo de emisiones (DPF / EGR)\n\n")
	for _, r := range binols.CatalogoEmisiones {
		modo := "prefijo"
		if r.Exacto {
			modo = "exacta"
		}
		fmt.Printf("  %-26s %-9s %-16s %s\n", r.Patron, modo, r.Familia.Nombre(), r.Nota)
	}
	fmt.Printf("  %-26s %-9s %-16s %s\n",
		"AirCtl_*", "prefijo", "flujo de aire",
		"el resto de los mapas AirCtl son flujo de aire: no se tocan")
	fmt.Println("\nEl alcance decide que se propone: --alcance egr | dpf | todas.")
	return 0
}

func cmdEmisiones(args []string) int {
	sub := ""
	if len(args) > 0 {
		sub = args[0]
	}
	switch sub {
	case "catalogo":
		return cmdEmisionesCatalogo()
	case "plan":
		return cmdEmisionesEjec(args, false)
	case "aplicar":
		return cmdEmisionesEjec(args, true)
	case "restaurar":
		return cmdEmisionesRestaurar(args)
	default:
		return errExit("uso: winos emisiones <catalogo|plan|aplicar|patron|parche|restaurar> [--a2l f] [--receta f] [--bin f] [--original f] [--salida f] [--informe f] [--alcance egr|dpf|todas] [--caracteristicas 'a,b'] [--regla id] [--dir 0x...] [--espera '00 01'] [--escribe 'FF FF']")
	}
}

func cmdEmisionesRestaurar(args []string) int {
	rutaA2l, ok := flagRawValor(args, "--a2l")
	if !ok {
		return errExit("emisiones restaurar necesita --a2l <fichero.a2l>")
	}
	rutaBin, ok := flagRawValor(args, "--bin")
	if !ok {
		return errExit("emisiones restaurar necesita --bin <volcado.modificado>")
	}
	rutaOrig, ok := flagRawValor(args, "--original")
	if !ok {
		return errExit("emisiones restaurar necesita --original <volcado.de.fabrica>")
	}
	a2l, err := leerA2l(rutaA2l)
	if err != nil {
		return errExit(err.Error())
	}
	ecu := binols.EcuDesdeA2l(a2l)
	img, formato, err := binols.LeerImagenConFormato(rutaBin)
	if err != nil {
		return errExit(err.Error())
	}
	original, err := binols.LeerImagen(rutaOrig)
	if err != nil {
		return errExit(err.Error())
	}
	var filtro []string
	if fStr, hasF := flagRawValor(args, "--caracteristicas"); hasF {
		for _, part := range strings.Split(fStr, ",") {
			t := strings.TrimSpace(part)
			if t != "" {
				filtro = append(filtro, t)
			}
		}
	}

	inf := binols.Restaurar(ecu, img, original, filtro)

	bak := withExtensionBak(rutaBin)
	copyFileBestEffort(rutaBin, bak)

	destino := rutaBin
	if sal, hasSal := flagRawValor(args, "--salida"); hasSal {
		destino = sal
	}
	formatoDestino := formato
	if destino != rutaBin {
		formatoDestino = binols.FormatoPorExtension(destino)
	}
	if err := binols.EscribirImagen(destino, img, formatoDestino); err != nil {
		return errExit(err.Error())
	}

	fmt.Printf("Restaurados %d mapas (%d celdas) en %s (copia en %s)\n",
		len(inf.Restaurados), inf.CeldasCambiadas, destino, bak)
	for _, c := range inf.Restaurados {
		fmt.Printf("  %s @0x%06X: %d de %d celdas distintas\n",
			c.Nombre, c.Direccion, c.CeldasCambiadas, c.Celdas)
	}
	for _, o := range inf.Omitidas {
		fmt.Printf("  OMITIDO %s: %s\n", o.Nombre, o.Motivo)
	}

	destinoLeida, err := binols.LeerImagen(destino)
	if err != nil {
		return errExit(err.Error())
	}
	difs := binols.DiferenciasRestauracion(ecu, destinoLeida, original, filtro)
	if len(difs) == 0 {
		fmt.Println("Verificacion: los mapas restaurados coinciden con el original.")
	} else {
		fmt.Printf("Verificacion: quedan %d mapas distintos del original: %s\n",
			len(difs), strings.Join(difs, ", "))
	}

	if rutaInf, hasInf := flagRawValor(args, "--informe"); hasInf {
		var sb strings.Builder
		sb.WriteString("{\n  \"restaurados\": [\n")
		for i, c := range inf.Restaurados {
			comma := ""
			if i+1 < len(inf.Restaurados) {
				comma = ","
			}
			fmt.Fprintf(&sb, "    {\"nombre\": \"%s\", \"direccion\": \"0x%06X\", \"celdas\": %d, \"celdas_cambiadas\": %d}%s\n",
				c.Nombre, c.Direccion, c.Celdas, c.CeldasCambiadas, comma)
		}
		sb.WriteString("  ],\n")
		fmt.Fprintf(&sb, "  \"celdas_cambiadas\": %d,\n  \"diferencias_restantes\": %s\n}\n",
			inf.CeldasCambiadas, binols.FormatStringSliceRust(difs))
		if err := os.WriteFile(rutaInf, []byte(sb.String()), 0644); err != nil {
			return errExit(fmt.Sprintf("no se escribe el informe %s: %v", rutaInf, err))
		}
		fmt.Printf("Informe: %s\n", rutaInf)
	}
	return 0
}

func cmdEmisionesEjec(args []string, aplicar bool) int {
	alcance := binols.AlcanceTodas
	if aStr, ok := flagValor(args, "--alcance"); ok {
		a, valid := binols.ParseAlcanceEmision(aStr)
		if !valid {
			return errExit(fmt.Sprintf("alcance desconocido '%s' (valores: egr, dpf, todas)", aStr))
		}
		alcance = a
	}

	var objetivos []binols.ObjetivoEmision
	ecuNombre := ""
	if ruta, ok := flagRawValor(args, "--a2l"); ok {
		a2l, err := leerA2l(ruta)
		if err != nil {
			return errExit(err.Error())
		}
		e := binols.EcuDesdeA2l(a2l)
		if ecuNombre == "" {
			ecuNombre = e.Nombre
		}
		objetivos = append(objetivos, binols.ObjetivosEmisionA2L(e, alcance)...)
	}
	if ruta, ok := flagRawValor(args, "--receta"); ok {
		raw, err := os.ReadFile(ruta)
		if err != nil {
			return errExit(fmt.Sprintf("no se lee %s: %v", ruta, err))
		}
		r, err := binols.LeerReceta(string(raw))
		if err != nil {
			return errExit(fmt.Sprintf("%s: %v", ruta, err))
		}
		if ecuNombre == "" {
			ecuNombre = r.Ecu
		}
		objetivos = append(objetivos, binols.ObjetivosEmisionReceta(r, alcance)...)
	}
	if len(objetivos) == 0 {
		return errExit("no se ha localizado ningun mapa de emisiones: hace falta --a2l o --receta")
	}

	plan := binols.ConstruirPlanEmisiones(objetivos, ecuNombre)
	if !aplicar {
		fmt.Print(binols.InformeEmisionesTexto(&plan, nil))
		return 0
	}

	rutaBin, ok := flagRawValor(args, "--bin")
	if !ok {
		return errExit("emisiones aplicar necesita --bin <binario>")
	}
	salida, ok := flagRawValor(args, "--salida")
	if !ok {
		return errExit("emisiones aplicar necesita --salida <fichero>")
	}
	if filepath.Clean(salida) == filepath.Clean(rutaBin) {
		return errExit("la salida no puede ser el binario de entrada: el original no se sobrescribe")
	}
	img, err := binols.LeerImagen(rutaBin)
	if err != nil {
		return errExit(err.Error())
	}
	cambios, err := binols.AplicarEmisiones(img, plan.AModificar)
	if err != nil {
		return errExit(err.Error())
	}
	if err := binols.EscribirImagen(salida, img, binols.FormatoPorExtension(salida)); err != nil {
		return errExit(err.Error())
	}
	if rutaInf, hasInf := flagRawValor(args, "--informe"); hasInf {
		if err := os.WriteFile(rutaInf, []byte(binols.InformeEmisionesJSON(&plan, cambios)), 0644); err != nil {
			return errExit(fmt.Sprintf("no se escribe %s: %v", rutaInf, err))
		}
	}
	fmt.Print(binols.InformeEmisionesTexto(&plan, cambios))
	fmt.Printf("\nSalida: %s\n", salida)
	return 0
}

func cmdStats(args []string) int {
	if len(args) == 0 {
		return errExit("uso: winos stats <bin>")
	}
	img, err := binols.LeerImagen(args[0])
	if err != nil {
		return errExit(err.Error())
	}
	s := binols.CalcularEstadisticas(img)
	fmt.Printf("Imagen: %s\n", args[0])
	fmt.Printf("Bytes: %d\n", s.Total)
	fmt.Printf("Byte mas frecuente (relleno): 0x%02X (%.2f %%)\n", s.Relleno, s.RellenoPct)
	fmt.Printf("Valores distintos: %d\n", s.Distintos)
	fmt.Printf("Minimo: 0x%02X   Maximo: 0x%02X\n", s.Min, s.Max)
	fmt.Printf("Media: %.3f   Desviacion: %.3f\n", s.Media, s.Desviacion)
	fmt.Printf("\nValores mas frecuentes:\n")
	for _, p := range s.MasFrecuentes(10) {
		fmt.Printf("  0x%02X  %8d  %6.2f %%\n", p.Valor, p.Cuenta, s.PorcentajeDe(p.Valor))
	}
	return 0
}

func cmdTricore(args []string) int {
	if len(args) == 0 {
		return errExit("uso: winos tricore <binario>")
	}
	img, err := binols.LeerImagen(args[0])
	if err != nil {
		return errExit(err.Error())
	}
	bloques := binols.DetectarBloquesTricore(img)
	fmt.Println(binols.ResumenTricore(bloques))
	if len(bloques) == 0 {
		fmt.Println("La tabla de bloques no aparece: esta imagen no es de la familia Tricore\n(EDC16/EDC17/MED17) o el dump necesita otra base de direcciones.")
		return 0
	}
	correctos := 0
	for _, b := range bloques {
		estado := binols.VerificarTricoreCRC32(b, img)
		if estado.Kind == binols.TricoreCorrecto {
			correctos++
		}
		fmt.Printf("  %s -> %s\n", b.Texto(), binols.TextoEstadoTricore(estado))
	}
	fmt.Printf("\n%d/%d bloques con CRC32 correcto\n", correctos, len(bloques))
	return 0
}

type regionDiff struct {
	inicio    uint64
	longitud  uint64
	distintos int
}

func cmdComparar(args []string) int {
	if len(args) < 2 {
		return errExit("uso: winos comparar <bin_a> <bin_b>")
	}
	a, err := binols.LeerImagen(args[0])
	if err != nil {
		return errExit(err.Error())
	}
	b, err := binols.LeerImagen(args[1])
	if err != nil {
		return errExit(err.Error())
	}
	maxBytes := a.TotalBytes()
	if b.TotalBytes() > maxBytes {
		maxBytes = b.TotalBytes()
	}
	max := uint64(maxBytes)
	var regiones []regionDiff
	var dir uint64
	for dir < max {
		xa, oka := a.Byte(dir)
		xb, okb := b.Byte(dir)
		if oka != okb || (oka && xa != xb) {
			inicio := dir
			distintos := 0
			for dir < max {
				ya, okya := a.Byte(dir)
				yb, okyb := b.Byte(dir)
				if okya == okyb && (!okya || ya == yb) {
					break
				}
				distintos++
				dir++
			}
			regiones = append(regiones, regionDiff{
				inicio:    inicio,
				longitud:  dir - inicio,
				distintos: distintos,
			})
		} else {
			dir++
		}
	}
	if len(regiones) == 0 {
		fmt.Println("Los dos binarios son identicos.")
		return 0
	}
	total := 0
	for _, r := range regiones {
		total += r.distintos
	}
	fmt.Printf("%d regiones distintas (%d bytes) entre %s y %s\n", len(regiones), total, args[0], args[1])
	lim := len(regiones)
	if lim > 200 {
		lim = 200
	}
	for i := 0; i < lim; i++ {
		r := regiones[i]
		fmt.Printf("  0x%08X  %6d bytes (%d)\n", r.inicio, r.longitud, r.distintos)
	}
	if len(regiones) > 200 {
		fmt.Printf("  ... y %d regiones mas\n", len(regiones)-200)
	}
	return 0
}

func cmdReceta(args []string) int {
	if len(args) < 2 {
		return errExit("uso: winos receta <receta.json> <binario>")
	}
	datos, err := os.ReadFile(args[0])
	if err != nil {
		return errExit(fmt.Sprintf("no se lee %s: %v", args[0], err))
	}
	receta, err := binols.LeerReceta(string(datos))
	if err != nil {
		return errExit(fmt.Sprintf("%s: %v", args[0], err))
	}
	img, err := binols.LeerImagen(args[1])
	if err != nil {
		return errExit(err.Error())
	}
	encontrados := binols.LocalizarTodosReceta(img, receta)
	fmt.Println(binols.ResumenReceta(receta, encontrados))
	for _, e := range encontrados {
		fmt.Printf("  %-40s 0x%08X\n", e.Nombre, e.Direccion)
	}
	return 0
}

func cmdInforme(args []string) int {
	if len(args) < 5 {
		return errExit("uso: winos informe <a2l> <bin> <mapa> <filas> <cols> [--html f] [--csv f]")
	}
	prevGC := debug.SetGCPercent(-1)
	defer debug.SetGCPercent(prevGC)

	a2l, err := leerA2l(args[0])
	if err != nil {
		return errExit(err.Error())
	}
	img, err := binols.LeerImagen(args[1])
	if err != nil {
		return errExit(err.Error())
	}
	ecu := binols.EcuDesdeA2l(a2l)
	over, ok := flagValor(args, "--order")
	aplicarOrden(ecu, over, ok)

	mapa := args[2]
	filas, err := strconv.Atoi(args[3])
	if err != nil || filas < 0 {
		return errExit("filas: se espera un numero")
	}
	cols, err := strconv.Atoi(args[4])
	if err != nil || cols < 0 {
		return errExit("columnas: se espera un numero")
	}
	dir, ok := ecu.DireccionDe(mapa)
	if !ok {
		dir, ok = binols.ParseDireccion(mapa)
		if !ok {
			return errExit(fmt.Sprintf("no encuentro el mapa '%s'", mapa))
		}
	}

	inf := binols.InformeDeMapa(img, ecu, mapa, dir, filas, cols)
	htmlOut, hasHTML := flagValor(args, "--html")
	if hasHTML {
		if err := os.WriteFile(htmlOut, []byte(binols.InformeAHTML(&inf)), 0644); err != nil {
			return errExit(fmt.Sprintf("no se pudo escribir %s: %v", htmlOut, err))
		}
		fmt.Printf("Informe HTML escrito en %s\n", htmlOut)
	}
	csvOut, hasCSV := flagValor(args, "--csv")
	if hasCSV {
		if err := os.WriteFile(csvOut, []byte(binols.InformeACSV(&inf)), 0644); err != nil {
			return errExit(fmt.Sprintf("no se pudo escribir %s: %v", csvOut, err))
		}
		fmt.Printf("Informe CSV escrito en %s\n", csvOut)
	}
	if !hasHTML && !hasCSV {
		fmt.Print(binols.InformeATexto(&inf))
	}
	return 0
}

func cmdZeiger(args []string) int {
	if len(args) < 2 {
		return errExit("uso: winos zeiger <a2l> <binario.hex>")
	}
	a2l, err := leerA2l(args[0])
	if err != nil {
		return errExit(err.Error())
	}
	ecu := binols.EcuDesdeA2l(a2l)
	img, err := binols.LeerImagen(args[1])
	if err != nil {
		return errExit(err.Error())
	}
	punteros := binols.TablaDePunteros(ecu, img)
	fmt.Println(binols.ResumenZeiger(punteros))
	lim := len(punteros)
	if lim > 100 {
		lim = 100
	}
	for i := 0; i < lim; i++ {
		fmt.Printf("  %s\n", punteros[i].Texto())
	}
	return 0
}

func cmdBuscar(args []string) int {
	if len(args) < 2 {
		return errExit("uso: winos buscar <a2l> <consulta> [--limite N]")
	}
	consulta := args[1]
	limite := 20
	if v, ok := flagRawValor(args, "--limite"); ok {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 {
			limite = n
		}
	}
	a2l, err := leerA2l(args[0])
	if err != nil {
		return errExit(err.Error())
	}
	ecu := binols.EcuDesdeA2l(a2l)
	resultados := binols.BuscarCaracteristicas(ecu.Caracteristicas, consulta, limite)
	if len(resultados) == 0 {
		fmt.Printf("Sin resultados para '%s'.\n", consulta)
		return 0
	}
	fmt.Printf("%d resultado(s) para '%s':\n", len(resultados), consulta)
	for _, r := range resultados {
		dirStr := "-"
		if r.Direccion != nil {
			dirStr = fmt.Sprintf("0x%X", *r.Direccion)
		}
		fmt.Printf("  %-32s %8.3f  %s\n", r.Nombre, r.Puntuacion, dirStr)
	}
	return 0
}

func cmdDataAreas(args []string) int {
	if len(args) == 0 {
		return errExit("uso: winos data-areas <bin> [--relleno 0xFF] [--hueco N] [--compara <bin>]")
	}
	img, err := binols.LeerImagen(args[0])
	if err != nil {
		return errExit(err.Error())
	}
	var rellenoPtr *byte
	if v, ok := flagRawValor(args, "--relleno"); ok {
		if d, ok2 := binols.ParseDireccion(v); ok2 {
			b := byte(d)
			rellenoPtr = &b
		}
	}
	hueco := 16
	if v, ok := flagRawValor(args, "--hueco"); ok {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 {
			hueco = n
		}
	}
	opts := binols.OpcionesDataAreas{
		ByteRelleno: rellenoPtr,
		HuecoMax:    hueco,
		Minimo:      4,
	}
	byteRelleno := binols.ByteDeRelleno(img)
	if opts.ByteRelleno != nil {
		byteRelleno = *opts.ByteRelleno
	}
	areas := binols.DetectarAreas(img, opts)
	fmt.Printf("Imagen: %s\n", args[0])
	fmt.Printf("Byte de relleno: 0x%02X\n", byteRelleno)
	fmt.Printf("Areas de datos: %d\n", len(areas))
	for _, a := range areas {
		fmt.Printf("  %s\n", a.Texto())
	}
	huecos := binols.HuecosEntre(areas)
	if len(huecos) > 0 {
		var total uint64
		for _, h := range huecos {
			total += h.Fin - h.Inicio
		}
		fmt.Printf("Huecos de relleno: %d (%d bytes)\n", len(huecos), total)
	}
	if otro, ok := flagValor(args, "--compara"); ok {
		img2, err := binols.LeerImagen(otro)
		if err != nil {
			return errExit(err.Error())
		}
		cambios := binols.CompararAreas(img, img2, opts)
		fmt.Printf("\nComparado con %s:\n", otro)
		fmt.Printf("Areas modificadas: %d\n", len(cambios))
		for _, c := range cambios {
			fmt.Printf("  %s\n", c.Texto())
		}
	}
	return 0
}

func cmdMapas(args []string) int {
	if len(args) < 5 {
		return errExit("uso: winos mapas <bin> <dir> <filas> <cols> <tipo>")
	}
	img, err := binols.LeerImagen(args[0])
	if err != nil {
		return errExit(err.Error())
	}
	dir, ok := binols.ParseDireccion(args[1])
	if !ok {
		return errExit("direccion invalida")
	}
	filas, err := strconv.Atoi(args[2])
	if err != nil || filas < 0 {
		return errExit("filas: se espera un numero")
	}
	cols, err := strconv.Atoi(args[3])
	if err != nil || cols < 0 {
		return errExit("columnas: se espera un numero")
	}
	tipo, ok := binols.ParseTipoMapa(args[4])
	if !ok {
		todos := binols.TodosTiposMapa()
		nombres := make([]string, len(todos))
		for i, t := range todos {
			nombres[i] = t.Nombre()
		}
		return errExit(fmt.Sprintf("tipo desconocido '%s'. Tipos: %s", args[4], strings.Join(nombres, ", ")))
	}
	readDir := dir
	if _, ok := img.Byte(readDir); !ok {
		if a2lPath, okA := flagRawValor(args, "--a2l"); okA && a2lPath != "" {
			if a2l, err := leerA2l(a2lPath); err == nil {
				ecu := binols.EcuDesdeA2l(a2l)
				if off, okR := ecu.ResolverDireccion(img, dir); okR {
					readDir = off
				}
			}
		} else if baseStr, okB := flagRawValor(args, "--base"); okB && baseStr != "" {
			if base, okP := binols.ParseDireccion(baseStr); okP && dir >= base {
				readDir = dir - base
			}
		}
	}
	lectura, ok := binols.LeerMapaPropietario(img, readDir, filas, cols, tipo)
	if !ok {
		return errExit("no se pudo leer el mapa en esa direccion")
	}
	fmt.Printf("Mapa %s @ %X (%dx%d, %s)\n", tipo.Etiqueta(), dir, filas, cols, tipo.Familia())
	for f := 0; f < filas; f++ {
		var linea strings.Builder
		for c := 0; c < cols; c++ {
			v, _ := lectura.Valor(f, c, cols)
			fmt.Fprintf(&linea, "%9.2f", v)
		}
		fmt.Println(strings.TrimRight(linea.String(), " \t\r\n"))
	}
	return 0
}

func cmdReglas(args []string) int {
	if len(args) == 0 {
		return errExit("falta el fichero .a2l")
	}
	a2l, err := leerA2l(args[0])
	if err != nil {
		return errExit(err.Error())
	}
	ecu := binols.EcuDesdeA2l(a2l)
	reglas := binols.ReglasPorDefecto()
	fmt.Printf("Reglas de nomenclatura (%d):\n", len(reglas))
	for _, r := range reglas {
		fmt.Printf("  %-8s %-28s %s -> %s\n", r.ID, r.Nombre, r.Patron, r.Plantilla)
	}
	nombres := make([]string, len(ecu.Caracteristicas))
	for i := range ecu.Caracteristicas {
		nombres[i] = ecu.Caracteristicas[i].Nombre
	}
	calidad := binols.CalcularCalidadReglas(reglas, nombres)
	fmt.Printf("\n%s\n", calidad.Texto())

	copia := make([]binols.Characteristic, len(ecu.Caracteristicas))
	copy(copia, ecu.Caracteristicas)
	resultado := binols.AplicarReglas(reglas, copia)
	if len(resultado.Cambios) == 0 {
		fmt.Println("Ningun nombre necesita renombrarse.")
	} else {
		fmt.Printf("\nRenombres propuestos (%d):\n", resultado.Renombradas)
		lim := len(resultado.Cambios)
		if lim > 40 {
			lim = 40
		}
		for i := 0; i < lim; i++ {
			fmt.Printf("  %s -> %s\n", resultado.Cambios[i].Antes, resultado.Cambios[i].Despues)
		}
	}
	return 0
}

func cmdShadow(args []string) int {
	if len(args) < 3 {
		return errExit("uso: winos shadow <a2l> <bin_a> <bin_b>")
	}
	a2l, err := leerA2l(args[0])
	if err != nil {
		return errExit(err.Error())
	}
	imgA, err := binols.LeerImagen(args[1])
	if err != nil {
		return errExit(err.Error())
	}
	imgB, err := binols.LeerImagen(args[2])
	if err != nil {
		return errExit(err.Error())
	}
	ecu := binols.EcuDesdeA2l(a2l)
	over, ok := flagValor(args, "--order")
	aplicarOrden(ecu, over, ok)

	cob := binols.CoberturaDeEcu(ecu)
	visibles := binols.CambiosVisibles(imgA, imgB, &cob)
	ocultos := binols.CambiosOcultos(imgA, imgB, &cob)
	total := len(visibles) + len(ocultos)

	fmt.Printf("Cobertura de los mapas: %d bytes\n", cob.BytesCubiertos())
	fmt.Printf("Cambios totales: %d\n", total)
	fmt.Printf("  visibles (explicados por un mapa): %d\n", len(visibles))
	fmt.Printf("  shadow data (sin explicar):        %d\n", len(ocultos))
	if len(ocultos) > 0 {
		fmt.Printf("\n%s\n", binols.ResumenShadow(ocultos))
		bloques := binols.AgruparCambios(ocultos)
		lim := len(bloques)
		if lim > 40 {
			lim = 40
		}
		for i := 0; i < lim; i++ {
			fmt.Printf("  %X..%X  %d byte(s)\n", bloques[i].Inicio, bloques[i].Fin, bloques[i].Cuenta)
		}
	}
	return 0
}

func cmdProyecto(args []string) int {
	if len(args) == 0 {
		return errExit("uso: winos proyecto <a2l> [bin] [--filtro texto] [--exporta salida]")
	}
	a2l, err := leerA2l(args[0])
	if err != nil {
		return errExit(err.Error())
	}
	ecu := binols.EcuDesdeA2l(a2l)
	archivo := ""
	if len(args) > 1 {
		archivo = args[1]
	}
	p := binols.ProyectoDesdeEcu(ecu.Nombre, archivo, ecu)

	filtro := binols.FiltroProyecto{Kind: binols.FiltroNinguno}
	if t, ok := flagValor(args, "--filtro"); ok && strings.TrimSpace(t) != "" {
		filtro = binols.FiltroProyecto{Kind: binols.FiltroTexto, Texto: t}
	}
	fmt.Println(binols.ProyectoArbol(&p, filtro))
	fmt.Printf("Filtro: %s\n", filtro.Descripcion())
	fmt.Printf("Total de mapas: %d\n", p.TotalMapas())

	if destino, ok := flagValor(args, "--exporta"); ok {
		var contenido string
		if strings.HasSuffix(destino, ".json") {
			j := binols.ProyectoAJson(&p)
			contenido = j.ToPretty()
		} else {
			contenido = binols.ProyectoATexto(&p)
		}
		if err := os.WriteFile(destino, []byte(contenido), 0644); err != nil {
			return errExit(fmt.Sprintf("no se pudo escribir %s: %v", destino, err))
		}
		fmt.Printf("Proyecto exportado a %s\n", destino)
	}
	return 0
}

func cmdQuickfix(args []string) int {
	if len(args) < 2 {
		return errExit("uso: winos quickfix <a2l> <binario.hex> [--aplica]")
	}
	a2l, err := leerA2l(args[0])
	if err != nil {
		return errExit(err.Error())
	}
	ecu := binols.EcuDesdeA2l(a2l)
	img, err := binols.LeerImagen(args[1])
	if err != nil {
		return errExit(err.Error())
	}
	if len(ecu.Caracteristicas) > 0 {
		resolubles := 0
		for i := range ecu.Caracteristicas {
			if ecu.Caracteristicas[i].Address != nil && ecu.Caracteristicas[i].Format != binols.FormatOtro {
				resolubles++
			}
		}
		if resolubles == 0 {
			return errExit(fmt.Sprintf("el A2L tiene %d caracteristicas pero ninguna con direccion y formato resoluble", len(ecu.Caracteristicas)))
		}
	}
	reglas := binols.ReglasPorDefecto()
	propuestas := binols.ProponerQuickFix(ecu, ecu.Caracteristicas, reglas, img)
	if len(propuestas) == 0 {
		fmt.Println("Ningun QuickFix: la calibracion esta conforme.")
		return 0
	}
	fmt.Printf("%d QuickFix(es):\n", len(propuestas))
	for i := range propuestas {
		fmt.Printf("  %s\n", propuestas[i].Texto())
	}
	return 0
}

const ayudaUITexto = `binols ui — interfaz grafica nativa Win32 (WinOLS 5.87 / binols 7.2.2)

USO:
  binols ui [opciones] [dialogo_id | ruta_proyecto]

OPCIONES:
  --help, -h             Muestra esta ayuda de la GUI
  --listar               Lista los 50 dialogos y vistas disponibles
  --capturar <dir>       Exporta las 50 capturas PNG deterministas a <dir>
  --proyecto <ruta>      Abre la GUI cargando un fichero de proyecto (.a2l, .bin, .hex, .s19, .kp, .ols)
  --clasico              Abre un dialogo exclusivo 5.87 con plantilla Win32 clasica
  --autoclose <ms>       Cierra la ventana automaticamente tras <ms> milisegundos
`

func cmdUI(args []string) int {
	for _, a := range args {
		if a == "--help" || a == "-h" || a == "help" {
			fmt.Print(ayudaUITexto)
			return 0
		}
		if a == "--listar" {
			for _, d := range ui.Catalog() {
				fmt.Printf("%-20s %dx%d  %s\n", d.ID, d.Width, d.Height, d.Title)
			}
			return 0
		}
	}
	if dir, ok := flagRawValor(args, "--capturar"); ok {
		written, err := ui.ExportAllCaptures(dir)
		if err != nil {
			return errExit(err.Error())
		}
		fmt.Printf("Capturas generadas (%d) en %s\n", len(written), dir)
		return 0
	}
	dialogID := ""
	proyectoPath := ""
	binExtraPath := ""
	autoClose := 0
	clasico := false
	for i := 0; i < len(args); i++ {
		if args[i] == "--clasico" {
			clasico = true
			continue
		}
		if args[i] == "--autoclose" && i+1 < len(args) {
			if n, err := strconv.Atoi(args[i+1]); err == nil && n > 0 {
				autoClose = n
			}
			i++
			continue
		}
		if args[i] == "--proyecto" && i+1 < len(args) {
			proyectoPath = args[i+1]
			i++
			continue
		}
		if !strings.HasPrefix(args[i], "-") {
			// Si coincide con un dialogo conocido del catalogo, es dialogID;
			// en caso contrario, si existe en disco o tiene extension de proyecto, es proyectoPath (y un segundo fichero opcional).
			if _, ok := ui.FindDialog(args[i]); ok && dialogID == "" {
				dialogID = args[i]
			} else if proyectoPath == "" {
				if _, err := os.Stat(args[i]); err == nil || strings.Contains(args[i], ".") || strings.ContainsAny(args[i], `\/`) {
					proyectoPath = args[i]
				} else if dialogID == "" {
					dialogID = args[i]
				}
			} else if binExtraPath == "" {
				if _, err := os.Stat(args[i]); err == nil {
					binExtraPath = args[i]
				}
			}
		}
	}
	projectTitle := ""
	projectStatus := ""
	if proyectoPath != "" {
		fi, err := os.Stat(proyectoPath)
		if err != nil {
			return errExit(fmt.Sprintf("no se encuentra el proyecto '%s': %v", proyectoPath, err))
		}
		base := filepath.Base(proyectoPath)
		projectTitle = fmt.Sprintf("binols 7.2.2 - %s", base)
		projectStatus = fmt.Sprintf("Proyecto: %s (%d B)", base, fi.Size())
		if strings.EqualFold(filepath.Ext(proyectoPath), ".a2l") {
			if a2l, err := leerA2l(proyectoPath); err == nil {
				ecu := binols.EcuDesdeA2l(a2l)
				projectTitle = fmt.Sprintf("binols 7.2.2 - %s [%s]", ecu.Nombre, base)
				projectStatus = fmt.Sprintf("A2L: %s | %d caracteristicas | %d mapas", ecu.Nombre, len(ecu.Caracteristicas), len(ecu.Mapas))
			}
		}
	}
	var err error
	if clasico {
		err = ui.OpenClassicResourceDialog(dialogID, autoClose)
	} else if dialogID == "" || dialogID == "pantalla-completa" {
		// GUI Win32 nativa real (botones, menus, lista, editor y dialogos nativos 100% en espanol; cero capturas pintadas).
		err = runNativeGUI(proyectoPath, binExtraPath, autoClose)
	} else {
		err = ui.OpenWindowWithProject(dialogID, autoClose, projectTitle, projectStatus)
	}
	if err != nil {
		return errExit(err.Error())
	}
	return 0
}
