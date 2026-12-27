package binols

import (
	"fmt"
	"sort"
	"strings"
)

// VarianteChecksum describe una variante de checksum dentro de una familia de ECU.
type VarianteChecksum struct {
	Algoritmo       Algoritmo
	BigEndian       bool
	LongitudTipica  int
}

// PerfilEcu describe una familia de ECU equivalente a un plugin OLS2xx.
type PerfilEcu struct {
	ID        string
	Nombre    string
	Familia   string
	Variantes []VarianteChecksum
	Nota      string
}

// Algoritmos devuelve los algoritmos unicos del perfil en orden de declaracion.
func (p *PerfilEcu) Algoritmos() []Algoritmo {
	var out []Algoritmo
	for _, v := range p.Variantes {
		existe := false
		for _, a := range out {
			if a == v.Algoritmo {
				existe = true
				break
			}
		}
		if !existe {
			out = append(out, v.Algoritmo)
		}
	}
	return out
}

// Variante devuelve la variante correspondiente a un algoritmo.
func (p *PerfilEcu) Variante(alg Algoritmo) (*VarianteChecksum, bool) {
	for i := range p.Variantes {
		if p.Variantes[i].Algoritmo == alg {
			return &p.Variantes[i], true
		}
	}
	return nil, false
}

// EsDeFamilia indica si el perfil pertenece a la familia (case-insensitive).
func (p *PerfilEcu) EsDeFamilia(familia string) bool {
	return strings.EqualFold(p.Familia, familia)
}

const (
	notaWinOLS224 = "Plugin del arbol WinOLS 2.24 de EVC (nombre verificado)"
	notaWinOLS470 = "Plugin del paquete WinOLS 4.70.01 (nombre verificado)"
)

func vc(alg Algoritmo, be bool, l int) VarianteChecksum {
	return VarianteChecksum{Algoritmo: alg, BigEndian: be, LongitudTipica: l}
}

// CatalogoPerfiles contiene el catalogo exacto de perfiles ECU de perfiles.rs.
var CatalogoPerfiles = []PerfilEcu{
	{ID: "OLS223", Nombre: "Bosch ME7 BMW", Familia: "Bosch", Variantes: []VarianteChecksum{vc(AlgoCRC16CCITT, true, 4096), vc(AlgoSum16, true, 4096)}, Nota: notaWinOLS224},
	{ID: "OLS226", Nombre: "Bosch ME20", Familia: "Bosch", Variantes: []VarianteChecksum{vc(AlgoCRC16CCITT, true, 4096)}, Nota: notaWinOLS224},
	{ID: "OLS227", Nombre: "Siemens MS41", Familia: "Siemens", Variantes: []VarianteChecksum{vc(AlgoCRC16CCITT, true, 4096), vc(AlgoCRC8, false, 512)}, Nota: notaWinOLS224},
	{ID: "OLS228", Nombre: "Bosch CR2 BMW", Familia: "Bosch", Variantes: []VarianteChecksum{vc(AlgoCRC16CCITT, true, 4096)}, Nota: notaWinOLS224},
	{ID: "OLS232G", Nombre: "Bosch ME7", Familia: "Bosch", Variantes: []VarianteChecksum{vc(AlgoCRC16CCITT, true, 4096), vc(AlgoSum16, true, 4096)}, Nota: notaWinOLS224},
	{ID: "OLS233", Nombre: "Bosch V41", Familia: "Bosch", Variantes: []VarianteChecksum{vc(AlgoCRC16CCITT, true, 4096)}, Nota: notaWinOLS224},
	{ID: "OLS235", Nombre: "Bosch CR2", Familia: "Bosch", Variantes: []VarianteChecksum{vc(AlgoCRC16CCITT, true, 4096)}, Nota: notaWinOLS224},
	{ID: "OLS237", Nombre: "Siemens MSS52", Familia: "Siemens", Variantes: []VarianteChecksum{vc(AlgoCRC16CCITT, true, 4096)}, Nota: notaWinOLS224},
	{ID: "OLS238", Nombre: "SDB", Familia: "SDB", Variantes: []VarianteChecksum{vc(AlgoSum16, true, 1024), vc(AlgoCRC16CCITT, true, 1024)}, Nota: notaWinOLS224},
	{ID: "OLS242", Nombre: "Siemens SIM4LE", Familia: "Siemens", Variantes: []VarianteChecksum{vc(AlgoCRC16CCITT, true, 2048)}, Nota: notaWinOLS224},
	{ID: "OLS244", Nombre: "SB VAG", Familia: "VAG", Variantes: []VarianteChecksum{vc(AlgoSum16, true, 2048), vc(AlgoCRC16CCITT, true, 2048)}, Nota: notaWinOLS224},
	{ID: "OLS248", Nombre: "Siemens Volvo Renault", Familia: "Siemens", Variantes: []VarianteChecksum{vc(AlgoCRC16CCITT, true, 4096)}, Nota: notaWinOLS224},
	{ID: "OLS249", Nombre: "Bosch ME7 Asia", Familia: "Bosch", Variantes: []VarianteChecksum{vc(AlgoCRC16CCITT, true, 4096)}, Nota: notaWinOLS224},
	{ID: "OLS250", Nombre: "Bosch ME7 Peugeot", Familia: "Bosch", Variantes: []VarianteChecksum{vc(AlgoCRC16CCITT, true, 4096)}, Nota: notaWinOLS224},
	{ID: "OLS255", Nombre: "Bosch MS6x", Familia: "Bosch", Variantes: []VarianteChecksum{vc(AlgoCRC16CCITT, true, 4096)}, Nota: notaWinOLS224},
	{ID: "OLS259", Nombre: "Marelli", Familia: "Marelli", Variantes: []VarianteChecksum{vc(AlgoCRC16CCITT, true, 2048)}, Nota: notaWinOLS224},
	{ID: "OLS262", Nombre: "Bosch ME7 2002", Familia: "Bosch", Variantes: []VarianteChecksum{vc(AlgoCRC16CCITT, true, 4096), vc(AlgoSum16, true, 4096)}, Nota: notaWinOLS224},
	{ID: "OLS264", Nombre: "Bosch V41 2002", Familia: "Bosch", Variantes: []VarianteChecksum{vc(AlgoCRC16CCITT, true, 4096)}, Nota: notaWinOLS224},
	{ID: "OLS266", Nombre: "Bosch ME9 BMW", Familia: "Bosch", Variantes: []VarianteChecksum{vc(AlgoCRC16CCITT, true, 4096)}, Nota: notaWinOLS224},
	{ID: "OLS269", Nombre: "Ford TDCI", Familia: "Ford", Variantes: []VarianteChecksum{vc(AlgoCRC16Modbus, true, 2048)}, Nota: notaWinOLS224},
	{ID: "OLS270", Nombre: "Bosch DME / DDE", Familia: "Bosch", Variantes: []VarianteChecksum{vc(AlgoCRC16CCITT, true, 4096), vc(AlgoCRC16Modbus, true, 4096), vc(AlgoCRC16Genibus, true, 4096)}, Nota: notaWinOLS470},
	{ID: "OLS272", Nombre: "Bosch Kia", Familia: "Bosch", Variantes: []VarianteChecksum{vc(AlgoCRC16CCITT, true, 4096)}, Nota: notaWinOLS224},
	{ID: "OLS277", Nombre: "Siemens MS45", Familia: "Siemens", Variantes: []VarianteChecksum{vc(AlgoCRC16CCITT, true, 4096)}, Nota: notaWinOLS224},
	{ID: "OLS280", Nombre: "Siemens SID803", Familia: "Siemens", Variantes: []VarianteChecksum{vc(AlgoCRC8, false, 512), vc(AlgoCRC16CCITT, true, 4096), vc(AlgoCRC16Genibus, true, 4096)}, Nota: notaWinOLS470},
	{ID: "OLS283", Nombre: "Sagem", Familia: "Sagem", Variantes: []VarianteChecksum{vc(AlgoCRC16CCITT, true, 2048)}, Nota: notaWinOLS224},
	{ID: "OLS284", Nombre: "Delphi Ford", Familia: "Delphi", Variantes: []VarianteChecksum{vc(AlgoCRC16Modbus, true, 2048)}, Nota: notaWinOLS224},
	{ID: "OLS285", Nombre: "EDC16 RSA", Familia: "Bosch", Variantes: []VarianteChecksum{vc(AlgoCRC16CCITT, true, 4096)}, Nota: notaWinOLS224},
	{ID: "OLS286", Nombre: "Bosch ME9 Volvo", Familia: "Bosch", Variantes: []VarianteChecksum{vc(AlgoCRC16CCITT, true, 4096)}, Nota: notaWinOLS224},
	{ID: "OLS288", Nombre: "Bosch MED9 VAG", Familia: "Bosch", Variantes: []VarianteChecksum{vc(AlgoCRC16CCITT, true, 4096)}, Nota: notaWinOLS224},
	{ID: "OLS289", Nombre: "CASE", Familia: "CASE", Variantes: []VarianteChecksum{vc(AlgoCRC16CCITT, true, 4096), vc(AlgoSum16, true, 2048), vc(AlgoCRC16Genibus, true, 4096)}, Nota: notaWinOLS470},
	{ID: "OLS291", Nombre: "Bosch ME9 MB", Familia: "Bosch", Variantes: []VarianteChecksum{vc(AlgoCRC16CCITT, true, 4096)}, Nota: notaWinOLS224},
	{ID: "OLS294", Nombre: "Marelli MPC", Familia: "Marelli", Variantes: []VarianteChecksum{vc(AlgoCRC16CCITT, true, 2048)}, Nota: notaWinOLS224},
	{ID: "OLS296", Nombre: "Visteon MPC", Familia: "Visteon", Variantes: []VarianteChecksum{vc(AlgoCRC16CCITT, true, 2048)}, Nota: notaWinOLS224},
	{ID: "OLS298", Nombre: "Siemens Simos", Familia: "Siemens", Variantes: []VarianteChecksum{vc(AlgoCRC16CCITT, true, 4096)}, Nota: notaWinOLS224},
	{ID: "OLS550", Nombre: "Data areas", Familia: "General", Variantes: []VarianteChecksum{vc(AlgoCRC16CCITT, true, 4096), vc(AlgoCRC16Genibus, true, 4096), vc(AlgoCRC32, true, 8192)}, Nota: notaWinOLS470},
	{ID: "OLS800", Nombre: "Siemens MSV70", Familia: "Siemens", Variantes: []VarianteChecksum{vc(AlgoCRC16CCITT, true, 4096)}, Nota: notaWinOLS224},
	{ID: "OLS801", Nombre: "Bosch ME9 Opel", Familia: "Bosch", Variantes: []VarianteChecksum{vc(AlgoCRC16CCITT, true, 4096)}, Nota: notaWinOLS224},
	{ID: "OLS803", Nombre: "Denso32", Familia: "Denso", Variantes: []VarianteChecksum{vc(AlgoCRC16CCITT, true, 4096), vc(AlgoSum16, true, 2048), vc(AlgoCRC16Genibus, true, 4096)}, Nota: notaWinOLS470},
	{ID: "OLS807", Nombre: "Bosch MED17 / EDC17", Familia: "Bosch", Variantes: []VarianteChecksum{vc(AlgoCRC16CCITT, true, 4096), vc(AlgoCRC32, true, 8192), vc(AlgoAdler32, false, 8192)}, Nota: notaWinOLS470},
	{ID: "OLS809", Nombre: "Delphi DCM3", Familia: "Delphi", Variantes: []VarianteChecksum{vc(AlgoCRC16Modbus, true, 2048)}, Nota: notaWinOLS224},
	{ID: "OLS811", Nombre: "Visteon ST10", Familia: "Visteon", Variantes: []VarianteChecksum{vc(AlgoCRC16CCITT, true, 2048)}, Nota: notaWinOLS224},
	{ID: "OLS812", Nombre: "Hitachi", Familia: "Hitachi", Variantes: []VarianteChecksum{vc(AlgoCRC16CCITT, true, 2048)}, Nota: notaWinOLS224},
	{ID: "OLS818", Nombre: "Siemens Tricore", Familia: "Siemens", Variantes: []VarianteChecksum{vc(AlgoCRC16CCITT, true, 4096)}, Nota: notaWinOLS224},
	{ID: "OLS819", Nombre: "Mitsubishi", Familia: "Mitsubishi", Variantes: []VarianteChecksum{vc(AlgoCRC16CCITT, true, 2048)}, Nota: notaWinOLS224},
	{ID: "OLS820", Nombre: "Delphi Tricore", Familia: "Delphi", Variantes: []VarianteChecksum{vc(AlgoCRC16CCITT, true, 4096), vc(AlgoCRC16Modbus, true, 4096), vc(AlgoCRC16Genibus, true, 4096)}, Nota: notaWinOLS470},
	{ID: "OLS830", Nombre: "Bosch MDG1", Familia: "Bosch", Variantes: []VarianteChecksum{vc(AlgoCRC16CCITT, true, 4096), vc(AlgoCRC16Genibus, true, 4096)}, Nota: notaWinOLS470},
}

// AplicacionPerfil representa un checksum encontrado al aplicar un perfil de familia.
type AplicacionPerfil struct {
	Perfil            string
	Familia           string
	Algoritmo         Algoritmo
	DireccionChecksum uint64
	Inicio            uint64
	Fin               uint64
	Esperado          uint64
	Actual            uint64
}

// Texto formatea la aplicacion identicamente a Rust Aplicacion::texto.
func (a AplicacionPerfil) Texto() string {
	return fmt.Sprintf("%s [%s] %s en %X (rango %X..%X, esperado %X, actual %X)",
		a.Perfil, a.Familia, a.Algoritmo.Nombre(), a.DireccionChecksum, a.Inicio, a.Fin, a.Esperado, a.Actual)
}

// Estado devuelve el EstadoChecksum de la aplicacion.
func (a AplicacionPerfil) Estado() EstadoChecksum {
	return EstadoChecksum{
		Correcto: a.Esperado == a.Actual,
		Esperado: a.Esperado,
		Actual:   a.Actual,
	}
}

// APerfil construye un Perfil para corregir el hallazgo.
func (a AplicacionPerfil) APerfil() Perfil {
	return Perfil{
		Nombre:            fmt.Sprintf("%s %s", a.Perfil, a.Familia),
		Algoritmo:         a.Algoritmo,
		Inicio:            a.Inicio,
		Fin:               a.Fin,
		DireccionChecksum: a.DireccionChecksum,
		BigEndian:         a.Algoritmo.Ancho() > 1,
	}
}

// PerfilPorID busca un perfil por ID (case-insensitive).
func PerfilPorID(id string) (*PerfilEcu, bool) {
	t := strings.ToUpper(strings.TrimSpace(id))
	for i := range CatalogoPerfiles {
		if strings.ToUpper(CatalogoPerfiles[i].ID) == t {
			return &CatalogoPerfiles[i], true
		}
	}
	return nil, false
}

// PerfilesPorFamilia devuelve los perfiles de una familia.
func PerfilesPorFamilia(familia string) []*PerfilEcu {
	var out []*PerfilEcu
	for i := range CatalogoPerfiles {
		if CatalogoPerfiles[i].EsDeFamilia(familia) {
			out = append(out, &CatalogoPerfiles[i])
		}
	}
	return out
}

// FamiliasPerfiles devuelve las familias unicas ordenadas.
func FamiliasPerfiles() []string {
	vistos := make(map[string]bool)
	var out []string
	for i := range CatalogoPerfiles {
		f := CatalogoPerfiles[i].Familia
		if !vistos[f] {
			vistos[f] = true
			out = append(out, f)
		}
	}
	sort.Strings(out)
	return out
}

// BuscarPerfiles busca perfiles por ID, nombre o familia.
func BuscarPerfiles(texto string) []*PerfilEcu {
	t := strings.ToLower(strings.TrimSpace(texto))
	var out []*PerfilEcu
	for i := range CatalogoPerfiles {
		p := &CatalogoPerfiles[i]
		if t == "" ||
			strings.Contains(strings.ToLower(p.ID), t) ||
			strings.Contains(strings.ToLower(p.Nombre), t) ||
			strings.Contains(strings.ToLower(p.Familia), t) {
			out = append(out, p)
		}
	}
	return out
}

func aplicarHallazgoPerfil(p *PerfilEcu, h Hallazgo) AplicacionPerfil {
	return AplicacionPerfil{
		Perfil:            p.ID,
		Familia:           p.Familia,
		Algoritmo:         h.Algoritmo,
		DireccionChecksum: h.DireccionChecksum,
		Inicio:            h.Inicio,
		Fin:               h.Fin,
		Esperado:          h.Esperado,
		Actual:            h.Actual,
	}
}

// EscanearPerfil aplica un perfil concreto a la imagen.
func EscanearPerfil(img *MemoryImage, p *PerfilEcu, lim Limites) []AplicacionPerfil {
	algs := p.Algoritmos()
	if len(algs) == 0 {
		return nil
	}
	hs := ReconocerCon(img, lim, algs)
	out := make([]AplicacionPerfil, 0, len(hs))
	for _, h := range hs {
		out = append(out, aplicarHallazgoPerfil(p, h))
	}
	return out
}

func absDiffInt(a, b int) int {
	if a >= b {
		return a - b
	}
	return b - a
}

// EscanearTodosPerfiles escanea la imagen con todo el catalogo.
func EscanearTodosPerfiles(img *MemoryImage, lim Limites) []AplicacionPerfil {
	apps, _ := EscanearTodosPerfilesEstado(img, lim)
	return apps
}

// EscanearTodosPerfilesEstado escanea con todo el catalogo e indica si fue exhaustivo.
// En el barrido ciego de catálogo se excluyen algoritmos de 8 bits (1/256 colisiones aleatorias)
// y se exige alineación/longitud de bloque real en 16 bits para evitar falsos positivos masivos
// en binarios pequeños o sin estructura ECU conocida.
func EscanearTodosPerfilesEstado(img *MemoryImage, lim Limites) ([]AplicacionPerfil, bool) {
	var algs []Algoritmo
	vistos := make(map[Algoritmo]bool)
	for i := range CatalogoPerfiles {
		for _, a := range CatalogoPerfiles[i].Algoritmos() {
			if a.Ancho() < 2 {
				continue
			}
			if !vistos[a] {
				vistos[a] = true
				algs = append(algs, a)
			}
		}
	}
	hs, exhaustivo := ReconocerConEstado(img, lim, algs)
	var salida []AplicacionPerfil
	for _, h := range hs {
		largo := int(h.Fin - h.Inicio)
		if h.Algoritmo.Ancho() == 2 {
			// Checksums 16-bit reales en ECUs están alineados a palabra y cubren bloques regulares (>=256 B, múltiplos de 256 B).
			if h.DireccionChecksum%2 != 0 || h.Inicio%2 != 0 || h.Fin%2 != 0 || largo < 256 || largo%256 != 0 {
				continue
			}
		}
		var mejor *PerfilEcu
		mejorDiff := int(^uint(0) >> 1)
		for i := range CatalogoPerfiles {
			p := &CatalogoPerfiles[i]
			if v, ok := p.Variante(h.Algoritmo); ok {
				d := absDiffInt(v.LongitudTipica, largo)
				if d < mejorDiff {
					mejorDiff = d
					mejor = p
				}
			}
		}
		if mejor != nil {
			salida = append(salida, aplicarHallazgoPerfil(mejor, h))
		}
	}
	return salida, exhaustivo
}

// CorregirAplicacionPerfil corrige el checksum de una aplicacion en la imagen.
func CorregirAplicacionPerfil(img *MemoryImage, app AplicacionPerfil) ([]byte, bool) {
	p := app.APerfil()
	return p.Corregir(img)
}
