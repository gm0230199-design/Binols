package binols

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"sort"
)

// BuscarOcurrencias devuelve todas las direcciones donde aparece patron en [inicio, fin].
func BuscarOcurrencias(img *MemoryImage, patron []byte, inicio, fin uint64) ([]uint64, error) {
	if len(patron) == 0 {
		return nil, fmt.Errorf("patron vacio")
	}
	raw := img.ABin()
	if len(raw) == 0 || inicio >= uint64(len(raw)) {
		return nil, nil
	}
	if fin == 0 || fin >= uint64(len(raw)) {
		fin = uint64(len(raw) - 1)
	}
	if fin < inicio {
		return nil, fmt.Errorf("rango invalido: inicio 0x%X > fin 0x%X", inicio, fin)
	}
	sub := raw[inicio : fin+1]
	var hits []uint64
	off := 0
	for off+len(patron) <= len(sub) {
		idx := bytes.Index(sub[off:], patron)
		if idx < 0 {
			break
		}
		hits = append(hits, inicio+uint64(off+idx))
		off += idx + 1
	}
	return hits, nil
}

// BuscarAtras busca la ocurrencia mas cercana de patron estrictamente anterior a desde.
func BuscarAtras(img *MemoryImage, patron []byte, desde uint64) (uint64, bool, error) {
	if len(patron) == 0 {
		return 0, false, fmt.Errorf("patron vacio")
	}
	raw := img.ABin()
	if len(raw) == 0 || desde == 0 {
		return 0, false, nil
	}
	limite := int(desde)
	if limite > len(raw) {
		limite = len(raw)
	}
	idx := bytes.LastIndex(raw[:limite], patron)
	if idx < 0 {
		return 0, false, nil
	}
	return uint64(idx), true, nil
}

// CandidatoMapaBG representa una region candidata detectada por busqueda en segundo plano.
type CandidatoMapaBG struct {
	Direccion uint64 `json:"direccion"`
	Celdas    int    `json:"celdas"`
	Bytes     int    `json:"bytes"`
	Tipo      string `json:"tipo"`
}

// BuscarMapasBackground escanea la imagen buscando secuencias no-relleno de valores 16-bit crecientes/variados.
func BuscarMapasBackground(img *MemoryImage, minCeldas int) []CandidatoMapaBG {
	if minCeldas <= 0 {
		minCeldas = 8
	}
	raw := img.ABin()
	var out []CandidatoMapaBG
	i := 0
	for i+2 <= len(raw) {
		// Saltar relleno 0xFF o 0x00
		if (raw[i] == 0xFF && raw[i+1] == 0xFF) || (raw[i] == 0x00 && raw[i+1] == 0x00) {
			i += 2
			continue
		}
		start := i
		distintos := map[uint16]bool{}
		for i+2 <= len(raw) {
			if (raw[i] == 0xFF && raw[i+1] == 0xFF) || (raw[i] == 0x00 && raw[i+1] == 0x00) {
				break
			}
			v := binary.LittleEndian.Uint16(raw[i : i+2])
			distintos[v] = true
			i += 2
		}
		celdas := (i - start) / 2
		if celdas >= minCeldas && len(distintos) >= 3 {
			out = append(out, CandidatoMapaBG{
				Direccion: uint64(start),
				Celdas:    celdas,
				Bytes:     i - start,
				Tipo:      "UWORD",
			})
		}
	}
	return out
}

// AnotacionAddr representa un comentario o marcador asociado a una direccion.
type AnotacionAddr struct {
	Direccion uint64 `json:"direccion"`
	Texto     string `json:"texto"`
}

// ListaAnotaciones almacena comentarios o marcadores ordenados por direccion.
type ListaAnotaciones struct {
	Items []AnotacionAddr `json:"items"`
}

func CargarAnotaciones(ruta string) (*ListaAnotaciones, error) {
	b, err := os.ReadFile(ruta)
	if err != nil {
		if os.IsNotExist(err) {
			return &ListaAnotaciones{}, nil
		}
		return nil, err
	}
	var l ListaAnotaciones
	if err := json.Unmarshal(b, &l); err != nil {
		return nil, err
	}
	l.ordenar()
	return &l, nil
}

func GuardarAnotaciones(ruta string, l *ListaAnotaciones) error {
	l.ordenar()
	b, err := json.MarshalIndent(l, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(ruta, append(b, '\n'), 0644)
}

func (l *ListaAnotaciones) ordenar() {
	sort.Slice(l.Items, func(i, j int) bool { return l.Items[i].Direccion < l.Items[j].Direccion })
}

func (l *ListaAnotaciones) Set(dir uint64, texto string) {
	for i := range l.Items {
		if l.Items[i].Direccion == dir {
			l.Items[i].Texto = texto
			return
		}
	}
	l.Items = append(l.Items, AnotacionAddr{Direccion: dir, Texto: texto})
	l.ordenar()
}

func (l *ListaAnotaciones) Delete(dir uint64) bool {
	for i := range l.Items {
		if l.Items[i].Direccion == dir {
			l.Items = append(l.Items[:i], l.Items[i+1:]...)
			return true
		}
	}
	return false
}

func (l *ListaAnotaciones) Toggle(dir uint64, etiqueta string) bool {
	if l.Delete(dir) {
		return false // eliminado
	}
	l.Set(dir, etiqueta)
	return true // insertado
}

func (l *ListaAnotaciones) Anterior(desde uint64) (AnotacionAddr, bool) {
	l.ordenar()
	var best AnotacionAddr
	found := false
	for _, it := range l.Items {
		if it.Direccion < desde {
			best = it
			found = true
		}
	}
	return best, found
}

func (l *ListaAnotaciones) Siguiente(desde uint64) (AnotacionAddr, bool) {
	l.ordenar()
	for _, it := range l.Items {
		if it.Direccion > desde {
			return it, true
		}
	}
	return AnotacionAddr{}, false
}

// RangoSeleccion representa un intervalo inclusivo [Inicio, Fin].
type RangoSeleccion struct {
	Inicio uint64 `json:"inicio"`
	Fin    uint64 `json:"fin"`
}

// EstadoSeleccion almacena la seleccion activa, su modo y la seleccion anterior (restaurable).
type EstadoSeleccion struct {
	Modo     string           `json:"modo"` // lineal | bloque | columnas
	Rangos   []RangoSeleccion `json:"rangos"`
	Anterior []RangoSeleccion `json:"anterior,omitempty"`
}

func CargarSeleccion(ruta string) (*EstadoSeleccion, error) {
	b, err := os.ReadFile(ruta)
	if err != nil {
		if os.IsNotExist(err) {
			return &EstadoSeleccion{Modo: "lineal"}, nil
		}
		return nil, err
	}
	var s EstadoSeleccion
	if err := json.Unmarshal(b, &s); err != nil {
		return nil, err
	}
	if s.Modo == "" {
		s.Modo = "lineal"
	}
	return &s, nil
}

func GuardarSeleccion(ruta string, s *EstadoSeleccion) error {
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(ruta, append(b, '\n'), 0644)
}

func (s *EstadoSeleccion) GuardarComoAnterior() {
	s.Anterior = append([]RangoSeleccion(nil), s.Rangos...)
}

// InvertirEnVentana invierte los rangos seleccionados dentro de [winIni, winFin].
func (s *EstadoSeleccion) InvertirEnVentana(winIni, winFin uint64) error {
	if winFin < winIni {
		return fmt.Errorf("ventana invalida: 0x%X > 0x%X", winIni, winFin)
	}
	s.GuardarComoAnterior()
	// Recortar y ordenar rangos actuales en la ventana
	var clipped []RangoSeleccion
	for _, r := range s.Rangos {
		if r.Fin < winIni || r.Inicio > winFin {
			continue
		}
		a, b := r.Inicio, r.Fin
		if a < winIni {
			a = winIni
		}
		if b > winFin {
			b = winFin
		}
		clipped = append(clipped, RangoSeleccion{Inicio: a, Fin: b})
	}
	sort.Slice(clipped, func(i, j int) bool { return clipped[i].Inicio < clipped[j].Inicio })
	// Fusionar solapados
	var merged []RangoSeleccion
	for _, r := range clipped {
		if len(merged) == 0 || r.Inicio > merged[len(merged)-1].Fin+1 {
			merged = append(merged, r)
		} else if r.Fin > merged[len(merged)-1].Fin {
			merged[len(merged)-1].Fin = r.Fin
		}
	}
	// Complemento dentro de [winIni, winFin]
	var inv []RangoSeleccion
	cur := winIni
	for _, r := range merged {
		if cur < r.Inicio {
			inv = append(inv, RangoSeleccion{Inicio: cur, Fin: r.Inicio - 1})
		}
		if r.Fin == ^uint64(0) {
			cur = r.Fin
			break
		}
		cur = r.Fin + 1
	}
	if cur <= winFin && (len(merged) == 0 || merged[len(merged)-1].Fin < winFin) {
		inv = append(inv, RangoSeleccion{Inicio: cur, Fin: winFin})
	}
	s.Rangos = inv
	return nil
}

// DefinicionMapaDesdeSeleccion describe un mapa creado desde una seleccion (Selektion -> Kennfeld).
type DefinicionMapaDesdeSeleccion struct {
	Nombre    string `json:"nombre"`
	Direccion string `json:"direccion"`
	Filas     int    `json:"filas"`
	Cols      int    `json:"cols"`
	Formato   string `json:"formato"`
	Bytes     int    `json:"bytes"`
	RawHex    string `json:"raw_hex"`
}

func CrearMapaDesdeSeleccion(img *MemoryImage, s *EstadoSeleccion, nombre string, filas, cols int, fmtTipo ValueFormat) (DefinicionMapaDesdeSeleccion, error) {
	if len(s.Rangos) == 0 {
		return DefinicionMapaDesdeSeleccion{}, fmt.Errorf("seleccion vacia")
	}
	if filas <= 0 || cols <= 0 {
		return DefinicionMapaDesdeSeleccion{}, fmt.Errorf("filas y cols deben ser > 0")
	}
	dir := s.Rangos[0].Inicio
	nbytes := filas * cols * fmtTipo.Tamano()
	raw, err := img.Read(dir, nbytes)
	if err != nil {
		return DefinicionMapaDesdeSeleccion{}, err
	}
	if nombre == "" {
		nombre = fmt.Sprintf("KF_%X", dir)
	}
	return DefinicionMapaDesdeSeleccion{
		Nombre:    nombre,
		Direccion: fmt.Sprintf("0x%X", dir),
		Filas:     filas,
		Cols:      cols,
		Formato:   fmtTipo.Nombre(),
		Bytes:     nbytes,
		RawHex:    hex.EncodeToString(raw),
	}, nil
}
