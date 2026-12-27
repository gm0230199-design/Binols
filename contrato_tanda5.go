package binols

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
)

// PerfilEPROM describe geometría estándar de memorias EPROM/Flash soportadas offline.
type PerfilEPROM struct {
	Nombre   string `json:"nombre"`
	Tamano   int    `json:"tamano"`
	BusBits  int    `json:"bus_bits"`
	VppVolt  string `json:"vpp_volt"`
	BlankVal byte   `json:"blank_val"`
}

// PerfilesEPROMConocidos contiene chips EPROM/Flash automotrices comunes.
var PerfilesEPROMConocidos = []PerfilEPROM{
	{Nombre: "27C256", Tamano: 32 * 1024, BusBits: 8, VppVolt: "12.5V", BlankVal: 0xFF},
	{Nombre: "27C512", Tamano: 64 * 1024, BusBits: 8, VppVolt: "12.5V", BlankVal: 0xFF},
	{Nombre: "27C010", Tamano: 128 * 1024, BusBits: 8, VppVolt: "12.5V", BlankVal: 0xFF},
	{Nombre: "29F200", Tamano: 256 * 1024, BusBits: 16, VppVolt: "5.0V", BlankVal: 0xFF},
	{Nombre: "29F400", Tamano: 512 * 1024, BusBits: 16, VppVolt: "5.0V", BlankVal: 0xFF},
	{Nombre: "29F800", Tamano: 1024 * 1024, BusBits: 16, VppVolt: "5.0V", BlankVal: 0xFF},
	{Nombre: "M58BW016", Tamano: 2 * 1024 * 1024, BusBits: 32, VppVolt: "3.3V", BlankVal: 0xFF},
	{Nombre: "TC1797_4M", Tamano: 4 * 1024 * 1024, BusBits: 32, VppVolt: "3.3V", BlankVal: 0xFF},
}

// BuscarPerfilEPROM busca un chip por nombre (case-insensitive) o por tamaño aproximado.
func BuscarPerfilEPROM(nombre string, tamano int) PerfilEPROM {
	n := strings.ToUpper(strings.TrimSpace(nombre))
	for _, p := range PerfilesEPROMConocidos {
		if n != "" && strings.ToUpper(p.Nombre) == n {
			return p
		}
	}
	for _, p := range PerfilesEPROMConocidos {
		if tamano > 0 && p.Tamano == tamano {
			return p
		}
	}
	if tamano <= 0 {
		tamano = 512 * 1024
	}
	return PerfilEPROM{Nombre: "GENERIC", Tamano: tamano, BusBits: 16, VppVolt: "5.0V", BlankVal: 0xFF}
}

// AccesoSimulador representa un acceso de lectura/escritura capturado en sesión de emulador.
type AccesoSimulador struct {
	Direccion uint64 `json:"direccion"`
	Longitud  int    `json:"longitud"`
	Conteo    int    `json:"conteo"`
	Etiqueta  string `json:"etiqueta,omitempty"`
}

// SesionHardware persiste configuración de interfaz, EPROM y simulador OLS offline.
type SesionHardware struct {
	Fabricante       string            `json:"fabricante"`
	Interfaz         string            `json:"interfaz"`
	ChipEPROM        string            `json:"chip_eprom"`
	BusBits          int               `json:"bus_bits"`
	VppVolt          string            `json:"vpp_volt"`
	VerificarPost    bool              `json:"verificar_post"`
	ByteSwapEPROM    bool              `json:"byte_swap_eprom"`
	ValorBlanco      byte              `json:"valor_blanco"`
	SimVersion       string            `json:"sim_version"`
	SimImagen        string            `json:"sim_imagen,omitempty"`
	SimImagenSHA256  string            `json:"sim_imagen_sha256,omitempty"`
	SimTamano        int               `json:"sim_tamano,omitempty"`
	SimOffsetBase    uint64            `json:"sim_offset_base"`
	SimRealtime      bool              `json:"sim_realtime"`
	SimAutomark      bool              `json:"sim_automark"`
	SimAccesoIdx     int               `json:"sim_acceso_idx"`
	SimAccesos       []AccesoSimulador `json:"sim_accesos,omitempty"`
}

// NuevaSesionHardwarePorDefecto crea una sesión hardware offline limpia.
func NuevaSesionHardwarePorDefecto() *SesionHardware {
	return &SesionHardware{
		Fabricante:    "EVC-Offline",
		Interfaz:      "BDM100/BSL100/OLS300-Sim",
		ChipEPROM:     "29F800",
		BusBits:       16,
		VppVolt:       "5.0V",
		VerificarPost: true,
		ValorBlanco:   0xFF,
		SimVersion:    "Binols-OLS300-Sim v7.2.2 (offline)",
		SimRealtime:   true,
	}
}

// CargarSesionHardware lee una sesión hardware JSON (o devuelve la de defecto si no existe).
func CargarSesionHardware(ruta string) (*SesionHardware, error) {
	b, err := os.ReadFile(ruta)
	if err != nil {
		if os.IsNotExist(err) {
			return NuevaSesionHardwarePorDefecto(), nil
		}
		return nil, err
	}
	s := NuevaSesionHardwarePorDefecto()
	if err := json.Unmarshal(b, s); err != nil {
		return nil, err
	}
	return s, nil
}

// GuardarSesionHardware persiste la sesión hardware en disco.
func GuardarSesionHardware(ruta string, s *SesionHardware) error {
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(ruta, append(b, '\n'), 0644)
}

// ResultadoBlankTest resume la comprobación de memoria en blanco de una imagen.
type ResultadoBlankTest struct {
	Tamano          int    `json:"tamano"`
	ValorEsperado   string `json:"valor_esperado"`
	EsBlanco        bool   `json:"es_blanco"`
	BytesNoBlancos  int    `json:"bytes_no_blancos"`
	PrimerNoBlanco  int64  `json:"primer_no_blanco"`
	PorcentajeLibre float64 `json:"porcentaje_libre"`
}

// TestBlancoImagen verifica si todos los bytes coinciden con blankVal (0xFF o 0x00).
func TestBlancoImagen(data []byte, blankVal byte) ResultadoBlankTest {
	res := ResultadoBlankTest{
		Tamano:         len(data),
		ValorEsperado:  fmt.Sprintf("0x%02X", blankVal),
		EsBlanco:       true,
		PrimerNoBlanco: -1,
	}
	if len(data) == 0 {
		res.PorcentajeLibre = 100
		return res
	}
	libres := 0
	for i, b := range data {
		if b == blankVal {
			libres++
		} else {
			res.BytesNoBlancos++
			if res.PrimerNoBlanco < 0 {
				res.PrimerNoBlanco = int64(i)
			}
		}
	}
	res.EsBlanco = res.BytesNoBlancos == 0
	res.PorcentajeLibre = float64(libres) * 100.0 / float64(len(data))
	return res
}

// BorrarRangoImagen rellena un rango [inicio, inicio+longitud) con fill (si longitud<=0 borra toda la imagen).
func BorrarRangoImagen(data []byte, inicio, longitud int, fill byte) ([]byte, int) {
	out := make([]byte, len(data))
	copy(out, data)
	if inicio < 0 {
		inicio = 0
	}
	if inicio >= len(out) {
		return out, 0
	}
	fin := len(out)
	if longitud > 0 && inicio+longitud < fin {
		fin = inicio + longitud
	}
	for i := inicio; i < fin; i++ {
		out[i] = fill
	}
	return out, fin - inicio
}

// RangoDiffHW describe un bloque contiguo de bytes distintos entre dos imágenes.
type RangoDiffHW struct {
	Inicio   uint64 `json:"inicio"`
	Fin      uint64 `json:"fin"`
	Longitud int    `json:"longitud"`
}

// ResultadoComparacionHW resume la comparación byte a byte entre dos volcados.
type ResultadoComparacionHW struct {
	Iguales          bool          `json:"iguales"`
	TamanoA          int           `json:"tamano_a"`
	TamanoB          int           `json:"tamano_b"`
	BytesDistintos   int           `json:"bytes_distintos"`
	SHA256A          string        `json:"sha256_a"`
	SHA256B          string        `json:"sha256_b"`
	Rangos           []RangoDiffHW `json:"rangos,omitempty"`
}

// CompararImagenesHW compara dos volcados binarios y agrupa rangos modificados.
func CompararImagenesHW(a, b []byte, maxRangos int) ResultadoComparacionHW {
	if maxRangos <= 0 {
		maxRangos = 64
	}
	ha := sha256.Sum256(a)
	hb := sha256.Sum256(b)
	res := ResultadoComparacionHW{
		TamanoA: len(a),
		TamanoB: len(b),
		SHA256A: hex.EncodeToString(ha[:]),
		SHA256B: hex.EncodeToString(hb[:]),
	}
	n := len(a)
	if len(b) > n {
		n = len(b)
	}
	inDiff := false
	var start uint64
	for i := 0; i < n; i++ {
		diff := i >= len(a) || i >= len(b) || a[i] != b[i]
		if diff {
			res.BytesDistintos++
			if !inDiff {
				inDiff = true
				start = uint64(i)
			}
		} else if inDiff {
			if len(res.Rangos) < maxRangos {
				res.Rangos = append(res.Rangos, RangoDiffHW{
					Inicio:   start,
					Fin:      uint64(i - 1),
					Longitud: i - int(start),
				})
			}
			inDiff = false
		}
	}
	if inDiff && len(res.Rangos) < maxRangos {
		res.Rangos = append(res.Rangos, RangoDiffHW{
			Inicio:   start,
			Fin:      uint64(n - 1),
			Longitud: n - int(start),
		})
	}
	res.Iguales = res.BytesDistintos == 0 && len(a) == len(b)
	return res
}

// ParseMapaPermutacion parsea una lista separada por comas de índices de bits (ej. "1,0,2,3,4,5,6,7").
func ParseMapaPermutacion(spec string, esperado int) ([]int, error) {
	if strings.TrimSpace(spec) == "" {
		return nil, nil
	}
	parts := strings.Split(spec, ",")
	if esperado > 0 && len(parts) != esperado {
		return nil, fmt.Errorf("se esperaban %d bits en la permutacion, recibidos %d", esperado, len(parts))
	}
	out := make([]int, len(parts))
	seen := make([]bool, len(parts))
	for i, p := range parts {
		v, err := strconv.Atoi(strings.TrimSpace(p))
		if err != nil || v < 0 || v >= len(parts) {
			return nil, fmt.Errorf("indice de bit invalido %q (rango 0..%d)", p, len(parts)-1)
		}
		if seen[v] {
			return nil, fmt.Errorf("indice de bit duplicado %d en permutacion", v)
		}
		seen[v] = true
		out[i] = v
	}
	return out, nil
}

// PermutarLineasEPROM aplica permutación de líneas de dirección (A0..An) y/o líneas de datos (D0..D7)
// sobre una imagen binaria (equivalente a WinOLS "Hardware -> Leitungen vertauschen...").
// Para direcciones: addrMap[newBit] = oldBit (o si invertir=true aplica la inversa).
// Para datos: dataMap[newBit] = oldBit.
func PermutarLineasEPROM(data []byte, addrMap []int, dataMap []int, invertir bool) ([]byte, error) {
	if len(data) == 0 {
		return nil, fmt.Errorf("imagen vacia")
	}
	if len(dataMap) > 0 && len(dataMap) != 8 {
		return nil, fmt.Errorf("permutacion de datos debe tener exactamente 8 bits (D0..D7)")
	}
	if len(addrMap) > 0 {
		n := len(data)
		if n&(n-1) != 0 {
			return nil, fmt.Errorf("permutacion de direcciones requiere tamano potencia de 2 (actual: %d B)", n)
		}
		reqBits := 0
		for (1 << reqBits) < n {
			reqBits++
		}
		if len(addrMap) > reqBits {
			return nil, fmt.Errorf("permutacion de %d bits excede los %d bits de direccion de la imagen (%d B)", len(addrMap), reqBits, n)
		}
	}

	effAddr := addrMap
	effData := dataMap
	if invertir {
		if len(addrMap) > 0 {
			effAddr = make([]int, len(addrMap))
			for dst, src := range addrMap {
				effAddr[src] = dst
			}
		}
		if len(dataMap) > 0 {
			effData = make([]int, len(dataMap))
			for dst, src := range dataMap {
				effData[src] = dst
			}
		}
	}

	out := make([]byte, len(data))
	maskLow := 0
	if len(effAddr) > 0 {
		maskLow = (1 << len(effAddr)) - 1
	}
	for dstAddr := 0; dstAddr < len(data); dstAddr++ {
		srcAddr := dstAddr
		if len(effAddr) > 0 {
			mapped := 0
			for dstBit, srcBit := range effAddr {
				if (dstAddr>>dstBit)&1 != 0 {
					mapped |= 1 << srcBit
				}
			}
			srcAddr = (dstAddr &^ maskLow) | mapped
		}
		val := data[srcAddr]
		if len(effData) == 8 {
			var nb byte
			for dstBit, srcBit := range effData {
				if (val>>srcBit)&1 != 0 {
					nb |= 1 << dstBit
				}
			}
			val = nb
		}
		out[dstAddr] = val
	}
	return out, nil
}

// ImpactoAccesoMapa vincula un acceso capturado por el simulador con una característica A2L.
type ImpactoAccesoMapa struct {
	Nombre       string `json:"nombre"`
	DireccionMap uint64 `json:"direccion_mapa"`
	DireccionAcc uint64 `json:"direccion_acceso"`
	Conteo       int    `json:"conteo"`
}

// CruzarAccesosConA2L detecta qué características de un A2L fueron tocadas por los accesos del simulador.
func CruzarAccesosConA2L(ecu *Ecu, accesos []AccesoSimulador) []ImpactoAccesoMapa {
	if ecu == nil || len(accesos) == 0 {
		return nil
	}
	var hits []ImpactoAccesoMapa
	for _, acc := range accesos {
		aStart := acc.Direccion
		aEnd := acc.Direccion + uint64(maxIntHW(acc.Longitud, 1))
		for _, ch := range ecu.Caracteristicas {
			if ch.Address == nil {
				continue
			}
			elem := formatoTamanoBytesHW(ch.Format)
			if elem <= 0 {
				elem = 2
			}
			elems := 1
			for _, d := range ch.Dims {
				if d > 0 {
					elems *= d
				}
			}
			tam := uint64(elem * elems)
			cStart := *ch.Address
			cEnd := cStart + tam
			if aStart < cEnd && aEnd > cStart {
				hits = append(hits, ImpactoAccesoMapa{
					Nombre:       ch.Nombre,
					DireccionMap: cStart,
					DireccionAcc: acc.Direccion,
					Conteo:       acc.Conteo,
				})
			}
		}
	}
	sort.Slice(hits, func(i, j int) bool {
		if hits[i].DireccionMap != hits[j].DireccionMap {
			return hits[i].DireccionMap < hits[j].DireccionMap
		}
		return hits[i].Nombre < hits[j].Nombre
	})
	return hits
}

func maxIntHW(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func formatoTamanoBytesHW(f ValueFormat) int {
	switch f {
	case FormatUByte, FormatSByte, FormatAscii:
		return 1
	case FormatUWord, FormatSWord:
		return 2
	case FormatULong, FormatSLong, FormatFloat:
		return 4
	case FormatU64, FormatS64, FormatDouble:
		return 8
	default:
		return 2
	}
}
