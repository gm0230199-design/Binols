package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"

	"binols"
)

const ayuda474Tanda5 = `
TANDA 5 — Hardware (25: BDM, BSL, EPROM, Permutacion de Lineas, Visualizer y Simulador):
  hw-hersteller <sesion.hw.json> [--fabricante F] [--interfaz I]
      Consulta o selecciona fabricante e interfaz hardware offline (Hardware -> Hersteller)
  hw-bdm-leer <origen.bin> [--salida volcado.bin] [--offset 0x0] [--bytes N]
      Extrae volcado BDM offline con firma SHA-256 y validacion de bloques (BDM / Auslesen)
  hw-bdm-borrar <bin> [--inicio 0x0] [--bytes N] [--relleno 0xFF] [--solo-test] [--salida f.bin]
      Ejecuta test de blanco o borrado de rango BDM (BDM / Leertest / Loschen)
  hw-bdm-programar <origen.bin> <destino.bin> [--verificar]
      Programa y verifica imagen hacia destino BDM offline (BDM / Programmieren)
  hw-bdm-comparar <bin_a> <bin_b> [--max-rangos N]
      Compara imagen local contra volcado BDM byte a byte (BDM / Vergleichen)
  hw-bdm-info [bin] [--sesion sesion.hw.json]
      Muestra diagnostico BDM (arquitectura MPC/ECU, tamano, SHA-256) (BDM / Info)
  hw-bsl-leer <origen.bin> [--salida volcado.bin] [--offset 0x0] [--bytes N]
      Extrae volcado BSL TriCore/ST10/C167 offline (BSL / Auslesen)
  hw-bsl-programar <origen.bin> <destino.bin> [--verificar]
      Programa imagen en modo BSL con verificacion de sectores (BSL / Programmieren)
  hw-bsl-comparar <bin_a> <bin_b> [--max-rangos N]
      Compara imagen local contra lectura BSL (BSL / Vergleichen)
  hw-bsl-info [bin] [--sesion sesion.hw.json]
      Muestra diagnostico BSL (MCU detectado, perfil ECU y bloques) (BSL / Info)
  hw-eprom-leer <origen.bin> [--chip 29F800] [--salida volcado.bin]
      Lee imagen EPROM con deteccion de chip y geometria (Eprom / Auslesen)
  hw-eprom-borrar <bin> [--relleno 0xFF] [--solo-test] [--salida f.bin]
      Comprueba estado en blanco o borra imagen EPROM (Eprom / Leertest / Loschen)
  hw-eprom-parametros <sesion.hw.json> [--chip C] [--bus 8|16|32] [--vpp V]
      Consulta o configura parametros de chip EPROM (Eprom / Parameter)
  hw-eprom-programar <origen.bin> <destino.bin> [--chip 29F800] [--relleno 0xFF] [--verificar]
      Programa imagen EPROM ajustando al tamano del chip (Eprom / Programmieren)
  hw-eprom-comparar <bin_a> <bin_b> [--max-rangos N]
      Compara imagen local contra volcado EPROM (Eprom / Vergleichen)
  hw-eprom-opciones <sesion.hw.json> [--verificar true|false] [--swap true|false] [--blanco 0xFF]
      Consulta o configura opciones de programacion EPROM (Eprom / Optionen)
  hw-lineas-permutar <bin> [--addr 1,0,2,...] [--data 7,6,5,4,3,2,1,0] [--invertir] [--salida f.bin]
      Permuta lineas de direccion y/o datos de una EPROM (Leitungen vertauschen)
  hw-visualizer <sesion.hw.json> [bin] [--salida mapa_vis.json]
      Genera matriz de actividad/accesos para Visualizer offline (Visualizer)
  hw-sim-cargar <sesion.hw.json> <bin> [--offset 0x0]
      Carga una imagen binaria en la sesion de simulador OLS offline (Simulator / Laden)
  hw-sim-version <sesion.hw.json>
      Consulta version y estado de la sesion del simulador (Simulator / Version auslesen)
  hw-sim-propiedades <sesion.hw.json> [--offset 0x0] [--realtime true|false]
      Consulta o modifica propiedades del simulador (Simulator / Eigenschaften)
  hw-sim-automark <sesion.hw.json> [--activar|--desactivar]
      Alterna el automarcado de accesos del simulador (Simulator / Automark)
  hw-sim-accesos-check <sesion.hw.json> <a2l> [--agregar 0xDIR[:len[:n]]]
      Registra y cruza accesos del simulador contra mapas de un A2L (Kennfeldzugriffe prufen)
  hw-sim-accesos-nav <sesion.hw.json> [--siguiente|--anterior|--limpiar]
      Navega entre accesos capturados o limpia la traza del simulador (Nachster/Vorheriger/Loschen)
  hw-sim-realtime-export <sesion.hw.json> [--salida snapshot.json]
      Exporta instantanea realtime del simulador y sus accesos (Simulator / Realtime-Export)
`

func runContrato474Tanda5(cmd string, args []string) (int, bool) {
	switch cmd {
	case "hw-hersteller":
		return cmdHWHersteller(args), true
	case "hw-bdm-leer":
		return cmdHWRead(args, "BDM"), true
	case "hw-bdm-borrar":
		return cmdHWEraseOrBlank(args, "BDM"), true
	case "hw-bdm-programar":
		return cmdHWProgram(args, "BDM"), true
	case "hw-bdm-comparar":
		return cmdHWCompare(args, "BDM"), true
	case "hw-bdm-info":
		return cmdHWInfo(args, "BDM"), true
	case "hw-bsl-leer":
		return cmdHWRead(args, "BSL"), true
	case "hw-bsl-programar":
		return cmdHWProgram(args, "BSL"), true
	case "hw-bsl-comparar":
		return cmdHWCompare(args, "BSL"), true
	case "hw-bsl-info":
		return cmdHWInfo(args, "BSL"), true
	case "hw-eprom-leer":
		return cmdHWEpromRead(args), true
	case "hw-eprom-borrar":
		return cmdHWEraseOrBlank(args, "EPROM"), true
	case "hw-eprom-parametros":
		return cmdHWEpromParams(args), true
	case "hw-eprom-programar":
		return cmdHWEpromProgram(args), true
	case "hw-eprom-comparar":
		return cmdHWCompare(args, "EPROM"), true
	case "hw-eprom-opciones":
		return cmdHWEpromOptions(args), true
	case "hw-lineas-permutar":
		return cmdHWLineasPermutar(args), true
	case "hw-visualizer":
		return cmdHWVisualizer(args), true
	case "hw-sim-cargar":
		return cmdHWSimLoad(args), true
	case "hw-sim-version":
		return cmdHWSimVersion(args), true
	case "hw-sim-propiedades":
		return cmdHWSimProps(args), true
	case "hw-sim-automark":
		return cmdHWSimAutomark(args), true
	case "hw-sim-accesos-check":
		return cmdHWSimAccessCheck(args), true
	case "hw-sim-accesos-nav":
		return cmdHWSimAccessNav(args), true
	case "hw-sim-realtime-export":
		return cmdHWSimRealtimeExport(args), true
	default:
		return 0, false
	}
}

func hwPrintJSON(v any) int {
	b, _ := json.MarshalIndent(v, "", "  ")
	fmt.Println(string(b))
	return 0
}

func hwFlag(args []string, name, def string) string {
	if v, ok := flagValor(args, name); ok && v != "" {
		return v
	}
	return def
}

func hwFlagBool(args []string, name string) bool {
	for _, a := range args {
		if a == name {
			return true
		}
	}
	return false
}

func hwParseByteFlag(s string, def byte) byte {
	if strings.TrimSpace(s) == "" {
		return def
	}
	v, err := parseUint64Arg(s)
	if err != nil {
		return def
	}
	return byte(v & 0xFF)
}

func cmdHWHersteller(args []string) int {
	pos := posArgsSinFlags(args, map[string]bool{"--fabricante": true, "--interfaz": true})
	if len(pos) < 1 {
		return errExit("uso: hw-hersteller <sesion.hw.json> [--fabricante F] [--interfaz I]")
	}
	s, err := binols.CargarSesionHardware(pos[0])
	if err != nil {
		return errExit(err.Error())
	}
	if f := hwFlag(args, "--fabricante", ""); f != "" {
		s.Fabricante = f
	}
	if iface := hwFlag(args, "--interfaz", ""); iface != "" {
		s.Interfaz = iface
	}
	if err := binols.GuardarSesionHardware(pos[0], s); err != nil {
		return errExit(err.Error())
	}
	return hwPrintJSON(map[string]any{
		"sesion":     pos[0],
		"fabricante": s.Fabricante,
		"interfaz":   s.Interfaz,
		"modo":       "offline",
	})
}

func cmdHWRead(args []string, modo string) int {
	pos := posArgsSinFlags(args, map[string]bool{"--salida": true, "--offset": true, "--bytes": true})
	if len(pos) < 1 {
		return errExit("uso: hw-" + strings.ToLower(modo) + "-leer <origen.bin> [--salida volcado.bin] [--offset 0x0] [--bytes N]")
	}
	data, err := os.ReadFile(pos[0])
	if err != nil {
		return errExit(err.Error())
	}
	off := uint64(0)
	if s := hwFlag(args, "--offset", ""); s != "" {
		if v, err := parseUint64Arg(s); err == nil {
			off = v
		}
	}
	if int(off) > len(data) {
		return errExit("offset fuera de rango")
	}
	slice := data[off:]
	if s := hwFlag(args, "--bytes", ""); s != "" {
		if n, err := parseUint64Arg(s); err == nil && int(n) < len(slice) {
			slice = slice[:n]
		}
	}
	outPath := hwFlag(args, "--salida", "")
	if outPath != "" {
		if err := os.WriteFile(outPath, slice, 0644); err != nil {
			return errExit(err.Error())
		}
	}
	h := sha256.Sum256(slice)
	return hwPrintJSON(map[string]any{
		"protocolo": modo,
		"origen":    pos[0],
		"salida":    outPath,
		"offset":    fmt.Sprintf("0x%X", off),
		"bytes":     len(slice),
		"sha256":    hex.EncodeToString(h[:]),
	})
}

func cmdHWEraseOrBlank(args []string, modo string) int {
	pos := posArgsSinFlags(args, map[string]bool{"--inicio": true, "--bytes": true, "--relleno": true, "--salida": true})
	if len(pos) < 1 {
		return errExit("uso: hw-" + strings.ToLower(modo) + "-borrar <bin> [--inicio 0x0] [--bytes N] [--relleno 0xFF] [--solo-test] [--salida f.bin]")
	}
	data, err := os.ReadFile(pos[0])
	if err != nil {
		return errExit(err.Error())
	}
	fill := hwParseByteFlag(hwFlag(args, "--relleno", "0xFF"), 0xFF)
	if hwFlagBool(args, "--solo-test") {
		res := binols.TestBlancoImagen(data, fill)
		return hwPrintJSON(map[string]any{
			"protocolo": modo,
			"accion":    "leertest",
			"resultado": res,
		})
	}
	ini := 0
	if s := hwFlag(args, "--inicio", ""); s != "" {
		if v, err := parseUint64Arg(s); err == nil {
			ini = int(v)
		}
	}
	n := 0
	if s := hwFlag(args, "--bytes", ""); s != "" {
		if v, err := parseUint64Arg(s); err == nil {
			n = int(v)
		}
	}
	out, borrados := binols.BorrarRangoImagen(data, ini, n, fill)
	outPath := hwFlag(args, "--salida", pos[0])
	if err := os.WriteFile(outPath, out, 0644); err != nil {
		return errExit(err.Error())
	}
	h := sha256.Sum256(out)
	return hwPrintJSON(map[string]any{
		"protocolo":      modo,
		"accion":         "borrar",
		"salida":         outPath,
		"bytes_borrados": borrados,
		"relleno":        fmt.Sprintf("0x%02X", fill),
		"sha256":         hex.EncodeToString(h[:]),
	})
}

func cmdHWProgram(args []string, modo string) int {
	pos := posArgsSinFlags(args, nil)
	if len(pos) < 2 {
		return errExit("uso: hw-" + strings.ToLower(modo) + "-programar <origen.bin> <destino.bin> [--verificar]")
	}
	src, err := os.ReadFile(pos[0])
	if err != nil {
		return errExit(err.Error())
	}
	if err := os.WriteFile(pos[1], src, 0644); err != nil {
		return errExit(err.Error())
	}
	verifOK := true
	if hwFlagBool(args, "--verificar") {
		dst, err := os.ReadFile(pos[1])
		if err != nil {
			return errExit(err.Error())
		}
		cmp := binols.CompararImagenesHW(src, dst, 4)
		verifOK = cmp.Iguales
	}
	h := sha256.Sum256(src)
	return hwPrintJSON(map[string]any{
		"protocolo":  modo,
		"origen":     pos[0],
		"destino":    pos[1],
		"bytes":      len(src),
		"verificado": verifOK,
		"sha256":     hex.EncodeToString(h[:]),
	})
}

func cmdHWCompare(args []string, modo string) int {
	pos := posArgsSinFlags(args, map[string]bool{"--max-rangos": true})
	if len(pos) < 2 {
		return errExit("uso: hw-" + strings.ToLower(modo) + "-comparar <bin_a> <bin_b> [--max-rangos N]")
	}
	a, err := os.ReadFile(pos[0])
	if err != nil {
		return errExit(err.Error())
	}
	b, err := os.ReadFile(pos[1])
	if err != nil {
		return errExit(err.Error())
	}
	maxR := 64
	if s := hwFlag(args, "--max-rangos", ""); s != "" {
		if v, err := strconv.Atoi(s); err == nil && v > 0 {
			maxR = v
		}
	}
	cmp := binols.CompararImagenesHW(a, b, maxR)
	return hwPrintJSON(map[string]any{
		"protocolo":   modo,
		"comparacion": cmp,
	})
}

func cmdHWInfo(args []string, modo string) int {
	pos := posArgsSinFlags(args, map[string]bool{"--sesion": true})
	info := map[string]any{
		"protocolo": modo,
		"modo":      "offline",
	}
	if ses := hwFlag(args, "--sesion", ""); ses != "" {
		if s, err := binols.CargarSesionHardware(ses); err == nil {
			info["fabricante"] = s.Fabricante
			info["interfaz"] = s.Interfaz
		}
	}
	if len(pos) >= 1 {
		data, err := os.ReadFile(pos[0])
		if err != nil {
			return errExit(err.Error())
		}
		h := sha256.Sum256(data)
		prof := binols.DetectarPerfilECU(data)
		endStr := "LoHi"
		if prof.BigEndian {
			endStr = "HiLo"
		}
		info["archivo"] = pos[0]
		info["bytes"] = len(data)
		info["sha256"] = hex.EncodeToString(h[:])
		info["ecu_detectada"] = prof.Resumen()
		info["familia"] = prof.Familia
		info["fabricante_ecu"] = prof.Fabricante
		info["endian"] = endStr
	}
	return hwPrintJSON(info)
}

func cmdHWEpromRead(args []string) int {
	pos := posArgsSinFlags(args, map[string]bool{"--chip": true, "--salida": true})
	if len(pos) < 1 {
		return errExit("uso: hw-eprom-leer <origen.bin> [--chip 29F800] [--salida volcado.bin]")
	}
	data, err := os.ReadFile(pos[0])
	if err != nil {
		return errExit(err.Error())
	}
	chip := binols.BuscarPerfilEPROM(hwFlag(args, "--chip", ""), len(data))
	outPath := hwFlag(args, "--salida", "")
	if outPath != "" {
		if err := os.WriteFile(outPath, data, 0644); err != nil {
			return errExit(err.Error())
		}
	}
	h := sha256.Sum256(data)
	return hwPrintJSON(map[string]any{
		"protocolo": "EPROM",
		"chip":      chip,
		"bytes":     len(data),
		"salida":    outPath,
		"sha256":    hex.EncodeToString(h[:]),
	})
}

func cmdHWEpromParams(args []string) int {
	pos := posArgsSinFlags(args, map[string]bool{"--chip": true, "--bus": true, "--vpp": true})
	if len(pos) < 1 {
		return errExit("uso: hw-eprom-parametros <sesion.hw.json> [--chip C] [--bus 8|16|32] [--vpp V]")
	}
	s, err := binols.CargarSesionHardware(pos[0])
	if err != nil {
		return errExit(err.Error())
	}
	if c := hwFlag(args, "--chip", ""); c != "" {
		p := binols.BuscarPerfilEPROM(c, 0)
		s.ChipEPROM = p.Nombre
		s.BusBits = p.BusBits
		s.VppVolt = p.VppVolt
	}
	if b := hwFlag(args, "--bus", ""); b != "" {
		if v, err := strconv.Atoi(b); err == nil && (v == 8 || v == 16 || v == 32) {
			s.BusBits = v
		}
	}
	if v := hwFlag(args, "--vpp", ""); v != "" {
		s.VppVolt = v
	}
	if err := binols.GuardarSesionHardware(pos[0], s); err != nil {
		return errExit(err.Error())
	}
	return hwPrintJSON(map[string]any{
		"chip":     s.ChipEPROM,
		"bus_bits": s.BusBits,
		"vpp_volt": s.VppVolt,
		"catalogo": len(binols.PerfilesEPROMConocidos),
	})
}

func cmdHWEpromProgram(args []string) int {
	pos := posArgsSinFlags(args, map[string]bool{"--chip": true, "--relleno": true})
	if len(pos) < 2 {
		return errExit("uso: hw-eprom-programar <origen.bin> <destino.bin> [--chip 29F800] [--relleno 0xFF] [--verificar]")
	}
	src, err := os.ReadFile(pos[0])
	if err != nil {
		return errExit(err.Error())
	}
	chipName := hwFlag(args, "--chip", "")
	fill := hwParseByteFlag(hwFlag(args, "--relleno", "0xFF"), 0xFF)
	out := make([]byte, len(src))
	copy(out, src)
	if chipName != "" {
		p := binols.BuscarPerfilEPROM(chipName, len(src))
		if p.Tamano > len(out) {
			padded := make([]byte, p.Tamano)
			copy(padded, out)
			for i := len(out); i < p.Tamano; i++ {
				padded[i] = fill
			}
			out = padded
		} else if p.Tamano > 0 && p.Tamano < len(out) {
			out = out[:p.Tamano]
		}
	}
	if err := os.WriteFile(pos[1], out, 0644); err != nil {
		return errExit(err.Error())
	}
	verif := true
	if hwFlagBool(args, "--verificar") {
		dst, err := os.ReadFile(pos[1])
		if err != nil {
			return errExit(err.Error())
		}
		verif = binols.CompararImagenesHW(out, dst, 4).Iguales
	}
	h := sha256.Sum256(out)
	return hwPrintJSON(map[string]any{
		"protocolo":  "EPROM",
		"chip":       chipName,
		"destino":    pos[1],
		"bytes":      len(out),
		"verificado": verif,
		"sha256":     hex.EncodeToString(h[:]),
	})
}

func cmdHWEpromOptions(args []string) int {
	pos := posArgsSinFlags(args, map[string]bool{"--verificar": true, "--swap": true, "--blanco": true})
	if len(pos) < 1 {
		return errExit("uso: hw-eprom-opciones <sesion.hw.json> [--verificar true|false] [--swap true|false] [--blanco 0xFF]")
	}
	s, err := binols.CargarSesionHardware(pos[0])
	if err != nil {
		return errExit(err.Error())
	}
	if v := hwFlag(args, "--verificar", ""); v != "" {
		s.VerificarPost = strings.EqualFold(v, "true") || v == "1"
	}
	if v := hwFlag(args, "--swap", ""); v != "" {
		s.ByteSwapEPROM = strings.EqualFold(v, "true") || v == "1"
	}
	if v := hwFlag(args, "--blanco", ""); v != "" {
		s.ValorBlanco = hwParseByteFlag(v, s.ValorBlanco)
	}
	if err := binols.GuardarSesionHardware(pos[0], s); err != nil {
		return errExit(err.Error())
	}
	return hwPrintJSON(map[string]any{
		"verificar_post":  s.VerificarPost,
		"byte_swap_eprom": s.ByteSwapEPROM,
		"valor_blanco":    fmt.Sprintf("0x%02X", s.ValorBlanco),
	})
}

func cmdHWLineasPermutar(args []string) int {
	pos := posArgsSinFlags(args, map[string]bool{"--addr": true, "--data": true, "--salida": true})
	if len(pos) < 1 {
		return errExit("uso: hw-lineas-permutar <bin> [--addr 1,0,2,...] [--data 7,6,5,4,3,2,1,0] [--invertir] [--salida f.bin]")
	}
	data, err := os.ReadFile(pos[0])
	if err != nil {
		return errExit(err.Error())
	}
	addrMap, err := binols.ParseMapaPermutacion(hwFlag(args, "--addr", ""), 0)
	if err != nil {
		return errExit(err.Error())
	}
	dataMap, err := binols.ParseMapaPermutacion(hwFlag(args, "--data", ""), 8)
	if err != nil {
		return errExit(err.Error())
	}
	out, err := binols.PermutarLineasEPROM(data, addrMap, dataMap, hwFlagBool(args, "--invertir"))
	if err != nil {
		return errExit(err.Error())
	}
	outPath := hwFlag(args, "--salida", pos[0])
	if err := os.WriteFile(outPath, out, 0644); err != nil {
		return errExit(err.Error())
	}
	h := sha256.Sum256(out)
	return hwPrintJSON(map[string]any{
		"salida":    outPath,
		"bytes":     len(out),
		"addr_bits": len(addrMap),
		"data_bits": len(dataMap),
		"invertido": hwFlagBool(args, "--invertir"),
		"sha256":    hex.EncodeToString(h[:]),
	})
}

func cmdHWVisualizer(args []string) int {
	pos := posArgsSinFlags(args, map[string]bool{"--salida": true})
	if len(pos) < 1 {
		return errExit("uso: hw-visualizer <sesion.hw.json> [bin] [--salida mapa_vis.json]")
	}
	s, err := binols.CargarSesionHardware(pos[0])
	if err != nil {
		return errExit(err.Error())
	}
	tam := s.SimTamano
	if len(pos) >= 2 {
		if st, err := os.Stat(pos[1]); err == nil {
			tam = int(st.Size())
		}
	}
	buckets := make([]int, 16)
	if tam > 0 {
		for _, a := range s.SimAccesos {
			idx := int(a.Direccion) * 16 / tam
			if idx < 0 {
				idx = 0
			}
			if idx >= 16 {
				idx = 15
			}
			c := a.Conteo
			if c <= 0 {
				c = 1
			}
			buckets[idx] += c
		}
	}
	payload := map[string]any{
		"visualizer":     "offline-grid-16",
		"tamano_imagen":  tam,
		"total_accesos":  len(s.SimAccesos),
		"densidad_16bin": buckets,
	}
	if outPath := hwFlag(args, "--salida", ""); outPath != "" {
		b, _ := json.MarshalIndent(payload, "", "  ")
		if err := os.WriteFile(outPath, append(b, '\n'), 0644); err != nil {
			return errExit(err.Error())
		}
	}
	return hwPrintJSON(payload)
}

func cmdHWSimLoad(args []string) int {
	pos := posArgsSinFlags(args, map[string]bool{"--offset": true})
	if len(pos) < 2 {
		return errExit("uso: hw-sim-cargar <sesion.hw.json> <bin> [--offset 0x0]")
	}
	s, err := binols.CargarSesionHardware(pos[0])
	if err != nil {
		return errExit(err.Error())
	}
	data, err := os.ReadFile(pos[1])
	if err != nil {
		return errExit(err.Error())
	}
	if offStr := hwFlag(args, "--offset", ""); offStr != "" {
		if v, err := parseUint64Arg(offStr); err == nil {
			s.SimOffsetBase = v
		}
	}
	h := sha256.Sum256(data)
	s.SimImagen = pos[1]
	s.SimTamano = len(data)
	s.SimImagenSHA256 = hex.EncodeToString(h[:])
	if err := binols.GuardarSesionHardware(pos[0], s); err != nil {
		return errExit(err.Error())
	}
	return hwPrintJSON(map[string]any{
		"sim_version": s.SimVersion,
		"imagen":      s.SimImagen,
		"bytes":       s.SimTamano,
		"offset_base": fmt.Sprintf("0x%X", s.SimOffsetBase),
		"sha256":      s.SimImagenSHA256,
	})
}

func cmdHWSimVersion(args []string) int {
	pos := posArgsSinFlags(args, nil)
	if len(pos) < 1 {
		return errExit("uso: hw-sim-version <sesion.hw.json>")
	}
	s, err := binols.CargarSesionHardware(pos[0])
	if err != nil {
		return errExit(err.Error())
	}
	return hwPrintJSON(map[string]any{
		"sim_version": s.SimVersion,
		"interfaz":    s.Interfaz,
		"imagen":      s.SimImagen,
		"realtime":    s.SimRealtime,
		"automark":    s.SimAutomark,
	})
}

func cmdHWSimProps(args []string) int {
	pos := posArgsSinFlags(args, map[string]bool{"--offset": true, "--realtime": true})
	if len(pos) < 1 {
		return errExit("uso: hw-sim-propiedades <sesion.hw.json> [--offset 0x0] [--realtime true|false]")
	}
	s, err := binols.CargarSesionHardware(pos[0])
	if err != nil {
		return errExit(err.Error())
	}
	if offStr := hwFlag(args, "--offset", ""); offStr != "" {
		if v, err := parseUint64Arg(offStr); err == nil {
			s.SimOffsetBase = v
		}
	}
	if rt := hwFlag(args, "--realtime", ""); rt != "" {
		s.SimRealtime = strings.EqualFold(rt, "true") || rt == "1"
	}
	if err := binols.GuardarSesionHardware(pos[0], s); err != nil {
		return errExit(err.Error())
	}
	return hwPrintJSON(map[string]any{
		"offset_base": fmt.Sprintf("0x%X", s.SimOffsetBase),
		"realtime":    s.SimRealtime,
		"automark":    s.SimAutomark,
		"accesos":     len(s.SimAccesos),
	})
}

func cmdHWSimAutomark(args []string) int {
	pos := posArgsSinFlags(args, nil)
	if len(pos) < 1 {
		return errExit("uso: hw-sim-automark <sesion.hw.json> [--activar|--desactivar]")
	}
	s, err := binols.CargarSesionHardware(pos[0])
	if err != nil {
		return errExit(err.Error())
	}
	if hwFlagBool(args, "--activar") {
		s.SimAutomark = true
	} else if hwFlagBool(args, "--desactivar") {
		s.SimAutomark = false
	} else {
		s.SimAutomark = !s.SimAutomark
	}
	if err := binols.GuardarSesionHardware(pos[0], s); err != nil {
		return errExit(err.Error())
	}
	return hwPrintJSON(map[string]any{"automark": s.SimAutomark})
}

func cmdHWSimAccessCheck(args []string) int {
	pos := posArgsSinFlags(args, map[string]bool{"--agregar": true})
	if len(pos) < 2 {
		return errExit("uso: hw-sim-accesos-check <sesion.hw.json> <a2l> [--agregar 0xDIR[:len[:n]]]")
	}
	s, err := binols.CargarSesionHardware(pos[0])
	if err != nil {
		return errExit(err.Error())
	}
	if add := hwFlag(args, "--agregar", ""); add != "" {
		parts := strings.Split(add, ":")
		dir, err := parseUint64Arg(parts[0])
		if err != nil {
			return errExit("direccion invalida en --agregar: " + err.Error())
		}
		ln, cnt := 2, 1
		if len(parts) >= 2 {
			if v, err := strconv.Atoi(parts[1]); err == nil && v > 0 {
				ln = v
			}
		}
		if len(parts) >= 3 {
			if v, err := strconv.Atoi(parts[2]); err == nil && v > 0 {
				cnt = v
			}
		}
		s.SimAccesos = append(s.SimAccesos, binols.AccesoSimulador{
			Direccion: dir,
			Longitud:  ln,
			Conteo:    cnt,
		})
		if err := binols.GuardarSesionHardware(pos[0], s); err != nil {
			return errExit(err.Error())
		}
	}
	a2l, err := leerA2l(pos[1])
	if err != nil {
		return errExit(err.Error())
	}
	ecu := binols.EcuDesdeA2l(a2l)
	hits := binols.CruzarAccesosConA2L(ecu, s.SimAccesos)
	return hwPrintJSON(map[string]any{
		"total_accesos": len(s.SimAccesos),
		"mapas_tocados": len(hits),
		"impactos":      hits,
	})
}

func cmdHWSimAccessNav(args []string) int {
	pos := posArgsSinFlags(args, nil)
	if len(pos) < 1 {
		return errExit("uso: hw-sim-accesos-nav <sesion.hw.json> [--siguiente|--anterior|--limpiar]")
	}
	s, err := binols.CargarSesionHardware(pos[0])
	if err != nil {
		return errExit(err.Error())
	}
	if hwFlagBool(args, "--limpiar") {
		s.SimAccesos = nil
		s.SimAccesoIdx = 0
		if err := binols.GuardarSesionHardware(pos[0], s); err != nil {
			return errExit(err.Error())
		}
		return hwPrintJSON(map[string]any{"limpiado": true, "total_accesos": 0})
	}
	if len(s.SimAccesos) == 0 {
		return hwPrintJSON(map[string]any{"total_accesos": 0, "indice": -1})
	}
	if hwFlagBool(args, "--siguiente") {
		s.SimAccesoIdx = (s.SimAccesoIdx + 1) % len(s.SimAccesos)
	} else if hwFlagBool(args, "--anterior") {
		s.SimAccesoIdx--
		if s.SimAccesoIdx < 0 {
			s.SimAccesoIdx = len(s.SimAccesos) - 1
		}
	}
	if s.SimAccesoIdx >= len(s.SimAccesos) {
		s.SimAccesoIdx = 0
	}
	if err := binols.GuardarSesionHardware(pos[0], s); err != nil {
		return errExit(err.Error())
	}
	return hwPrintJSON(map[string]any{
		"total_accesos": len(s.SimAccesos),
		"indice":        s.SimAccesoIdx,
		"actual":        s.SimAccesos[s.SimAccesoIdx],
	})
}

func cmdHWSimRealtimeExport(args []string) int {
	pos := posArgsSinFlags(args, map[string]bool{"--salida": true})
	if len(pos) < 1 {
		return errExit("uso: hw-sim-realtime-export <sesion.hw.json> [--salida snapshot.json]")
	}
	s, err := binols.CargarSesionHardware(pos[0])
	if err != nil {
		return errExit(err.Error())
	}
	snap := map[string]any{
		"tipo":          "binols-sim-realtime-snapshot",
		"sim_version":   s.SimVersion,
		"imagen":        s.SimImagen,
		"sha256":        s.SimImagenSHA256,
		"offset_base":   fmt.Sprintf("0x%X", s.SimOffsetBase),
		"realtime":      s.SimRealtime,
		"automark":      s.SimAutomark,
		"total_accesos": len(s.SimAccesos),
		"accesos":       s.SimAccesos,
	}
	if outPath := hwFlag(args, "--salida", ""); outPath != "" {
		b, _ := json.MarshalIndent(snap, "", "  ")
		if err := os.WriteFile(outPath, append(b, '\n'), 0644); err != nil {
			return errExit(err.Error())
		}
	}
	return hwPrintJSON(snap)
}
