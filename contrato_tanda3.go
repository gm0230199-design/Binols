package binols

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
)

// EstadoVista persiste la configuracion de vista del editor (Ansicht).
type EstadoVista struct {
	MostrarBarras     bool    `json:"mostrar_barras"`
	MostrarEstado     bool    `json:"mostrar_estado"`
	Origen            uint64  `json:"origen"`
	Columnas          int     `json:"columnas"`
	LadoDerecho       string  `json:"lado_derecho"` // texto | ascii | diff | oculto
	Zoom              float64 `json:"zoom"`         // 1.0 = 100%
	ModoTrazo         string  `json:"modo_trazo"`   // puntos | lineas | superficie
	MarcadoresFila    bool    `json:"marcadores_fila"`
	ReferenciaVersion string  `json:"referencia_version,omitempty"`
	Acoplado          bool    `json:"acoplado"`
	GrupoAcoplado     string  `json:"grupo_acoplado,omitempty"`
}

func EstadoVistaDefecto() *EstadoVista {
	return &EstadoVista{
		MostrarBarras:  true,
		MostrarEstado:  true,
		Origen:         0,
		Columnas:       16,
		LadoDerecho:    "ascii",
		Zoom:           1.0,
		ModoTrazo:      "superficie",
		MarcadoresFila: true,
	}
}

func CargarEstadoVista(ruta string) (*EstadoVista, error) {
	b, err := os.ReadFile(ruta)
	if err != nil {
		if os.IsNotExist(err) {
			return EstadoVistaDefecto(), nil
		}
		return nil, err
	}
	v := EstadoVistaDefecto()
	if err := json.Unmarshal(b, v); err != nil {
		return nil, err
	}
	if v.Columnas <= 0 {
		v.Columnas = 16
	}
	if v.Zoom <= 0 {
		v.Zoom = 1.0
	}
	return v, nil
}

func GuardarEstadoVista(ruta string, v *EstadoVista) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(ruta, append(b, '\n'), 0644)
}

// CeldaPorcentaje representa la comparacion porcentual/diferencial de un byte.
type CeldaPorcentaje struct {
	Direccion uint64  `json:"direccion"`
	Original  byte    `json:"original"`
	Actual    byte    `json:"actual"`
	Delta     int     `json:"delta"`
	Pct       float64 `json:"pct"`
}

// CalcularVistaPorcentaje compara dos imagenes en un rango y devuelve delta y porcentaje.
func CalcularVistaPorcentaje(mod, ori *MemoryImage, dir uint64, n int) ([]CeldaPorcentaje, error) {
	if n <= 0 {
		return nil, fmt.Errorf("longitud debe ser > 0")
	}
	bm, err := mod.Read(dir, n)
	if err != nil {
		return nil, err
	}
	bo, err := ori.Read(dir, n)
	if err != nil {
		return nil, err
	}
	out := make([]CeldaPorcentaje, n)
	for i := 0; i < n; i++ {
		delta := int(bm[i]) - int(bo[i])
		pct := 0.0
		if bo[i] != 0 {
			pct = (float64(delta) / float64(bo[i])) * 100.0
		} else if bm[i] != 0 {
			pct = 100.0
		}
		out[i] = CeldaPorcentaje{
			Direccion: dir + uint64(i),
			Original:  bo[i],
			Actual:    bm[i],
			Delta:     delta,
			Pct:       math.Round(pct*100) / 100,
		}
	}
	return out, nil
}

// DireccionesDiferencia devuelve todas las direcciones donde difieren dos imagenes.
func DireccionesDiferencia(a, b *MemoryImage) []uint64 {
	ra, rb := a.ABin(), b.ABin()
	n := len(ra)
	if len(rb) < n {
		n = len(rb)
	}
	var diffs []uint64
	for i := 0; i < n; i++ {
		if ra[i] != rb[i] {
			diffs = append(diffs, uint64(i))
		}
	}
	return diffs
}

// NavegarDiferencia busca la primera, ultima, anterior o siguiente diferencia respecto a desde.
func NavegarDiferencia(a, b *MemoryImage, modo string, desde uint64) (uint64, int, bool, error) {
	diffs := DireccionesDiferencia(a, b)
	total := len(diffs)
	if total == 0 {
		return 0, 0, false, nil
	}
	switch modo {
	case "primero":
		return diffs[0], total, true, nil
	case "ultimo":
		return diffs[total-1], total, true, nil
	case "anterior":
		best := uint64(0)
		found := false
		for _, d := range diffs {
			if d < desde {
				best = d
				found = true
			} else {
				break
			}
		}
		return best, total, found, nil
	case "siguiente":
		for _, d := range diffs {
			if d > desde {
				return d, total, true, nil
			}
		}
		return 0, total, false, nil
	default:
		return 0, total, false, fmt.Errorf("modo de navegacion invalido: %s", modo)
	}
}

// RangoOptimizado describe el rango de visualizacion sugerido para un bloque numerico.
type RangoOptimizado struct {
	Min       float64 `json:"min"`
	Max       float64 `json:"max"`
	Media     float64 `json:"media"`
	SugMin    float64 `json:"sugerido_min"`
	SugMax    float64 `json:"sugerido_max"`
	Celdas    int     `json:"celdas"`
	Formato   string  `json:"formato"`
}

// OptimizarRangoValores calcula min/max/media y rango sugerido con margen 5% (Wertebereich optimieren).
func OptimizarRangoValores(img *MemoryImage, dir uint64, count int, fmtTipo ValueFormat, bigEndian bool) (RangoOptimizado, error) {
	if count <= 0 {
		return RangoOptimizado{}, fmt.Errorf("count debe ser > 0")
	}
	datos, err := img.Read(dir, count*fmtTipo.Tamano())
	if err != nil {
		return RangoOptimizado{}, err
	}
	minV := math.MaxFloat64
	maxV := -math.MaxFloat64
	sum := 0.0
	for i := 0; i < count; i++ {
		v := leerCeldaNum(datos, i, fmtTipo, bigEndian)
		if v < minV {
			minV = v
		}
		if v > maxV {
			maxV = v
		}
		sum += v
	}
	span := maxV - minV
	margen := span * 0.05
	if margen == 0 {
		margen = 1
	}
	return RangoOptimizado{
		Min:     minV,
		Max:     maxV,
		Media:   math.Round((sum/float64(count))*1000) / 1000,
		SugMin:  math.Floor(minV - margen),
		SugMax:  math.Ceil(maxV + margen),
		Celdas:  count,
		Formato: fmtTipo.Nombre(),
	}, nil
}
