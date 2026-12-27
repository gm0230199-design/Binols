package binols

// CambioKind clasifica los cambios detectados entre calibraciones.
type CambioKind int

const (
	CambioValor CambioKind = iota
	CambioDefinicion
	CambioPresencia
)

// Cambio representa una diferencia entre dos calibraciones.
type Cambio struct {
	Kind       CambioKind
	Nombre     string
	AntesVal   Valor
	DespuesVal Valor
	Campo      string
	AntesStr   string
	DespuesStr string
	EnA        bool
}

// Diff agrupa los cambios entre dos calibraciones.
type Diff struct {
	Cambios []Cambio
}

// CambiosDeValor devuelve el numero de cambios de valor.
func (d *Diff) CambiosDeValor() int {
	n := 0
	for i := range d.Cambios {
		if d.Cambios[i].Kind == CambioValor {
			n++
		}
	}
	return n
}

// CambiosDeDefinicion devuelve el numero de cambios de definicion.
func (d *Diff) CambiosDeDefinicion() int {
	n := 0
	for i := range d.Cambios {
		if d.Cambios[i].Kind == CambioDefinicion {
			n++
		}
	}
	return n
}

// HayCambiosEstructurales indica si existe algun cambio que no sea de valor.
func (d *Diff) HayCambiosEstructurales() bool {
	for i := range d.Cambios {
		if d.Cambios[i].Kind != CambioValor {
			return true
		}
	}
	return false
}

// CompararValores compara dos imagenes usando las definiciones de ecu.
func CompararValores(ecu *Ecu, imgA, imgB *MemoryImage) *Diff {
	d := &Diff{}
	for i := range ecu.Caracteristicas {
		c := &ecu.Caracteristicas[i]
		if c.Address == nil {
			continue
		}
		dir := *c.Address
		n := c.Format.Tamano()
		antes, errA := LeerValor(imgA, dir, c.Format, c.ByteOrder, n)
		despues, errB := LeerValor(imgB, dir, c.Format, c.ByteOrder, n)
		if errA == nil && errB == nil {
			if !antes.Equal(despues) {
				d.Cambios = append(d.Cambios, Cambio{
					Kind:       CambioValor,
					Nombre:     c.Nombre,
					AntesVal:   antes,
					DespuesVal: despues,
				})
			}
		} else if (errA == nil) != (errB == nil) {
			d.Cambios = append(d.Cambios, Cambio{
				Kind:   CambioPresencia,
				Nombre: c.Nombre,
				EnA:    errA == nil,
			})
		}
	}
	return d
}

// CompararDefiniciones compara las definiciones de dos A2L.
func CompararDefiniciones(a, b *A2l) *Diff {
	d := &Diff{}
	ea := EcuDesdeA2l(a)
	eb := EcuDesdeA2l(b)

	for i := range ea.Caracteristicas {
		ca := &ea.Caracteristicas[i]
		cb := eb.Characteristic(ca.Nombre)
		if cb == nil {
			d.Cambios = append(d.Cambios, Cambio{
				Kind:   CambioPresencia,
				Nombre: ca.Nombre,
				EnA:    true,
			})
			continue
		}
		campos := [6][3]string{
			{"ADDRESS", FormatHexAddr(ca.Address), FormatHexAddr(cb.Address)},
			{"TYPE", ca.Format.Nombre(), cb.Format.Nombre()},
			{"BYTE_ORDER", ca.ByteOrder, cb.ByteOrder},
			{"DEPOSIT", ca.Deposit, cb.Deposit},
			{"UNIT", ca.Unit, cb.Unit},
			{"MATRIX_DIM", FormatIntSliceRust(ca.Dims), FormatIntSliceRust(cb.Dims)},
		}
		for _, item := range campos {
			if item[1] != item[2] {
				d.Cambios = append(d.Cambios, Cambio{
					Kind:       CambioDefinicion,
					Nombre:     ca.Nombre,
					Campo:      item[0],
					AntesStr:   item[1],
					DespuesStr: item[2],
				})
			}
		}
	}
	for i := range eb.Caracteristicas {
		cb := &eb.Caracteristicas[i]
		if ea.Characteristic(cb.Nombre) == nil {
			d.Cambios = append(d.Cambios, Cambio{
				Kind:   CambioPresencia,
				Nombre: cb.Nombre,
				EnA:    false,
			})
		}
	}
	return d
}
