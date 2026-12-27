package binols

import "fmt"

// OpcionesDataAreas configura la deteccion de zonas de datos.
type OpcionesDataAreas struct {
	ByteRelleno *byte
	HuecoMax    int
	Minimo      int
}

// OpcionesDataAreasDefecto devuelve los valores por defecto (hueco=16, minimo=4).
func OpcionesDataAreasDefecto() OpcionesDataAreas {
	return OpcionesDataAreas{
		HuecoMax: 16,
		Minimo:   4,
	}
}

// AreaDatos representa una zona de datos detectada.
type AreaDatos struct {
	Inicio      uint64
	Fin         uint64
	ByteRelleno byte
}

// Tamano devuelve el tamano en bytes del area.
func (a AreaDatos) Tamano() uint64 {
	return a.Fin - a.Inicio
}

// Texto formatea el area igual que Rust AreaDatos::texto().
func (a AreaDatos) Texto() string {
	return fmt.Sprintf("%X..%X (%d bytes)", a.Inicio, a.Fin, a.Tamano())
}

// AreaCambiada representa una zona modificada entre dos imagenes.
type AreaCambiada struct {
	Inicio         uint64
	Fin            uint64
	BytesDistintos int
}

// Texto formatea el area modificada igual que Rust AreaCambiada::texto().
func (a AreaCambiada) Texto() string {
	return fmt.Sprintf("%X..%X: %d bytes distintos", a.Inicio, a.Fin, a.BytesDistintos)
}

// ByteDeRelleno detecta el byte mas frecuente de la imagen (empate al mas bajo).
func ByteDeRelleno(img *MemoryImage) byte {
	var cuenta [256]int
	for si := range img.Segmentos {
		for _, b := range img.Segmentos[si].Bytes {
			cuenta[b]++
		}
	}
	mejor := 0
	var valor byte
	for i := 0; i < 256; i++ {
		if cuenta[i] > mejor {
			mejor = cuenta[i]
			valor = byte(i)
		}
	}
	return valor
}

// DetectarAreas detecta las zonas de datos separadas por el byte de relleno.
func DetectarAreas(img *MemoryImage, opts OpcionesDataAreas) []AreaDatos {
	relleno := byte(0)
	if opts.ByteRelleno != nil {
		relleno = *opts.ByteRelleno
	} else {
		relleno = ByteDeRelleno(img)
	}
	var areas []AreaDatos
	for si := range img.Segmentos {
		s := &img.Segmentos[si]
		hasInicio := false
		var inicio, fin, hueco uint64
		for i, b := range s.Bytes {
			addr := s.Inicio + uint64(i)
			if b != relleno {
				if !hasInicio {
					hasInicio = true
					inicio = addr
					fin = addr + 1
				} else {
					if int(hueco) > opts.HuecoMax {
						areas = append(areas, AreaDatos{Inicio: inicio, Fin: fin, ByteRelleno: relleno})
						inicio = addr
						fin = addr + 1
					} else {
						fin = addr + 1
					}
					hueco = 0
				}
			} else if hasInicio {
				hueco++
			}
		}
		if hasInicio {
			areas = append(areas, AreaDatos{Inicio: inicio, Fin: fin, ByteRelleno: relleno})
		}
	}
	out := areas[:0]
	for _, a := range areas {
		if a.Tamano() >= uint64(opts.Minimo) {
			out = append(out, a)
		}
	}
	return out
}

// CompararAreas devuelve las areas de datos con bytes distintos entre imgA e imgB.
func CompararAreas(imgA, imgB *MemoryImage, opts OpcionesDataAreas) []AreaCambiada {
	areasA := DetectarAreas(imgA, opts)
	areasB := DetectarAreas(imgB, opts)
	areas := areasA
	if len(areas) == 0 {
		areas = areasB
	}
	var cambios []AreaCambiada
	for _, area := range areas {
		n := int(area.Tamano())
		a, _ := imgA.Read(area.Inicio, n)
		b, _ := imgB.Read(area.Inicio, n)
		lim := len(a)
		if len(b) < lim {
			lim = len(b)
		}
		distintos := 0
		for i := 0; i < lim; i++ {
			if a[i] != b[i] {
				distintos++
			}
		}
		if distintos > 0 {
			cambios = append(cambios, AreaCambiada{
				Inicio:         area.Inicio,
				Fin:            area.Fin,
				BytesDistintos: distintos,
			})
		}
	}
	return cambios
}

// HuecoArea representa un hueco entre dos areas consecutivas.
type HuecoArea struct {
	Inicio uint64
	Fin    uint64
}

// HuecosEntre devuelve los huecos entre areas consecutivas.
func HuecosEntre(areas []AreaDatos) []HuecoArea {
	if len(areas) < 2 {
		return nil
	}
	out := make([]HuecoArea, 0, len(areas)-1)
	for i := 1; i < len(areas); i++ {
		out = append(out, HuecoArea{Inicio: areas[i-1].Fin, Fin: areas[i].Inicio})
	}
	return out
}
