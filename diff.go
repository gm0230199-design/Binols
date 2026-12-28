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
// Resuelve direcciones virtuales FLASH/A2L (vía ResolverDireccion) e inspecciona
// tanto escalares como cualquier celda modificada dentro de curvas 1D o mapas 2D.
func CompararValores(ecu *Ecu, imgA, imgB *MemoryImage) *Diff {
	d := &Diff{}
	if ecu == nil {
		return d
	}
	for i := range ecu.Caracteristicas {
		c := &ecu.Caracteristicas[i]
		if c.Address == nil {
			continue
		}
		rawDir := *c.Address
		dirA := rawDir
		if rA, ok := ecu.ResolverDireccion(imgA, rawDir); ok {
			dirA = rA
		}
		dirB := rawDir
		if rB, ok := ecu.ResolverDireccion(imgB, rawDir); ok {
			dirB = rB
		}
		n := c.Format.Tamano()
		if n <= 0 {
			n = 1
		}
		antes, errA := LeerValor(imgA, dirA, c.Format, c.ByteOrder, n)
		despues, errB := LeerValor(imgB, dirB, c.Format, c.ByteOrder, n)
		if errA == nil && errB == nil {
			if !antes.Equal(despues) {
				d.Cambios = append(d.Cambios, Cambio{
					Kind:       CambioValor,
					Nombre:     c.Nombre,
					AntesVal:   antes,
					DespuesVal: despues,
				})
				continue
			}
			// Para curvas 1D y mapas 2D, comprobar también celdas internas si la celda (0,0) no cambió
			rows, cols := 1, 1
			if len(c.Dims) == 1 && c.Dims[0] > 1 {
				cols = c.Dims[0]
			} else if len(c.Dims) >= 2 {
				if c.Dims[0] > 0 {
					rows = c.Dims[0]
				}
				if c.Dims[1] > 0 {
					cols = c.Dims[1]
				}
			}
			total := rows * cols
			if total > 1 && total <= 65536 {
				foundDiff := false
				for r := 0; r < rows && !foundDiff; r++ {
					for col := 0; col < cols; col++ {
						if r == 0 && col == 0 {
							continue
						}
						offA := CellByteOffset(dirA, r, col, rows, cols, n, c.SkipBytes, c.RowSkipBytes, false, false)
						offB := CellByteOffset(dirB, r, col, rows, cols, n, c.SkipBytes, c.RowSkipBytes, false, false)
						vA, eA := LeerValor(imgA, offA, c.Format, c.ByteOrder, n)
						vB, eB := LeerValor(imgB, offB, c.Format, c.ByteOrder, n)
						if eA == nil && eB == nil && !vA.Equal(vB) {
							d.Cambios = append(d.Cambios, Cambio{
								Kind:       CambioValor,
								Nombre:     c.Nombre,
								AntesVal:   vA,
								DespuesVal: vB,
							})
							foundDiff = true
							break
						}
					}
				}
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
