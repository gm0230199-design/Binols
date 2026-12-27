package binols

import (
	"fmt"
	"strconv"
	"strings"
)

// ReglaNombre representa una regla de nomenclatura estilo WinOLS 5.
type ReglaNombre struct {
	ID        string
	Nombre    string
	Patron    string
	Plantilla string
	Activa    bool
}

// NuevaReglaNombre crea una regla activa.
func NuevaReglaNombre(id, nombre, patron, plantilla string) ReglaNombre {
	return ReglaNombre{
		ID:        id,
		Nombre:    nombre,
		Patron:    patron,
		Plantilla: plantilla,
		Activa:    true,
	}
}

// AplicaA indica si el nombre cumple el patron con comodines.
func (r *ReglaNombre) AplicaA(nombre string) bool {
	return CoincideComodin(r.Patron, nombre)
}

// NombreNuevo calcula el nombre nuevo aplicando la plantilla.
func (r *ReglaNombre) NombreNuevo(actual string, indice, contador int) string {
	conContador := aplicarContadorRegla(r.Plantilla, contador)
	s := strings.ReplaceAll(conContador, "{nombre}", actual)
	return strings.ReplaceAll(s, "{i}", strconv.Itoa(indice))
}

func aplicarContadorRegla(plantilla string, contador int) string {
	var sb strings.Builder
	runes := []rune(plantilla)
	i := 0
	for i < len(runes) {
		if runes[i] == '{' {
			fin := -1
			for j := i + 1; j < len(runes); j++ {
				if runes[j] == '}' {
					fin = j
					break
				}
			}
			if fin >= 0 {
				dentro := string(runes[i+1 : fin])
				esContador := dentro == "n"
				if !esContador && strings.HasPrefix(dentro, "n:") {
					rest := dentro[2:]
					if len(rest) > 0 {
						allDigits := true
						for k := 0; k < len(rest); k++ {
							if rest[k] < '0' || rest[k] > '9' {
								allDigits = false
								break
							}
						}
						esContador = allDigits
					}
				}
				if esContador {
					ancho := ""
					if strings.HasPrefix(dentro, "n:") {
						ancho = dentro[2:]
					}
					if ancho == "" {
						sb.WriteString(strconv.Itoa(contador))
					} else if w, err := strconv.Atoi(ancho); err == nil {
						sb.WriteString(fmt.Sprintf("%0*d", w, contador))
					} else {
						sb.WriteString(strconv.Itoa(contador))
					}
					i = fin + 1
					continue
				}
			}
		}
		sb.WriteRune(runes[i])
		i++
	}
	return sb.String()
}

// CoincideComodin compara un patron (* y ?) con un texto (case-insensitive ASCII).
func CoincideComodin(patron, texto string) bool {
	p := []rune(asciiLower(patron))
	t := []rune(asciiLower(texto))
	memo := make([][]bool, len(p)+1)
	for i := range memo {
		memo[i] = make([]bool, len(t)+1)
	}
	memo[0][0] = true
	for i := 1; i <= len(p); i++ {
		if p[i-1] == '*' {
			memo[i][0] = memo[i-1][0]
		}
	}
	for i := 1; i <= len(p); i++ {
		for j := 1; j <= len(t); j++ {
			switch p[i-1] {
			case '*':
				memo[i][j] = memo[i-1][j] || memo[i][j-1]
			case '?':
				memo[i][j] = memo[i-1][j-1]
			default:
				memo[i][j] = memo[i-1][j-1] && p[i-1] == t[j-1]
			}
		}
	}
	return memo[len(p)][len(t)]
}

// CambioNombre representa un renombre propuesto por una regla.
type CambioNombre struct {
	Antes   string
	Despues string
}

// ResultadoReglas contiene el resultado de aplicar un conjunto de reglas.
type ResultadoReglas struct {
	Renombradas int
	Cambios     []CambioNombre
	Conformes   int
}

// AplicarReglas aplica las reglas a las caracteristicas (primera regla que casa gana).
func AplicarReglas(reglas []ReglaNombre, caracteristicas []Characteristic) ResultadoReglas {
	var r ResultadoReglas
	contadores := make([]int, len(reglas))
	conformes := 0
	for i := range caracteristicas {
		orig := caracteristicas[i].Nombre
		conforme := false
		for ri := range reglas {
			if !reglas[ri].Activa {
				continue
			}
			if reglas[ri].AplicaA(orig) {
				contadores[ri]++
				nuevo := reglas[ri].NombreNuevo(orig, i, contadores[ri])
				if nuevo != orig {
					r.Cambios = append(r.Cambios, CambioNombre{Antes: orig, Despues: nuevo})
					caracteristicas[i].Nombre = nuevo
					r.Renombradas++
				}
				conforme = true
				break
			}
		}
		if conforme {
			conformes++
		}
	}
	r.Conformes = conformes
	return r
}

// CalidadReglas contiene la metrica de conformidad de nombres.
type CalidadReglas struct {
	Total      int
	Conformes  int
	Porcentaje float64
}

// Texto formatea la metrica de calidad igual que Rust Calidad::texto().
func (c CalidadReglas) Texto() string {
	return fmt.Sprintf("Calidad de reglas: %.0f%% (%d/%d nombres conformes)",
		c.Porcentaje, c.Conformes, c.Total)
}

// CalcularCalidadReglas calcula la metrica de calidad sobre una lista de nombres.
func CalcularCalidadReglas(reglas []ReglaNombre, nombres []string) CalidadReglas {
	total := len(nombres)
	conformes := 0
	for _, n := range nombres {
		for i := range reglas {
			if reglas[i].Activa && reglas[i].AplicaA(n) {
				conformes++
				break
			}
		}
	}
	pct := 0.0
	if total > 0 {
		pct = float64(conformes) * 100.0 / float64(total)
	}
	return CalidadReglas{Total: total, Conformes: conformes, Porcentaje: pct}
}

// ReglasPorDefecto devuelve las 3 reglas por defecto de Winos.
func ReglasPorDefecto() []ReglaNombre {
	return []ReglaNombre{
		NuevaReglaNombre("KF", "Indices de calibracion KF", "KF*", "KF{n:02}"),
		NuevaReglaNombre("BEREICH", "Rangos", "BEREICH*", "BEREICH{n:02}"),
		NuevaReglaNombre("NWM", "Parmetros NWM", "NWM*", "{nombre}"),
	}
}
