package binols

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
	"strings"
)

// FamiliaEmision clasifica un mapa dentro del sistema de emisiones (EGR/DPF).
type FamiliaEmision int

const (
	FamEgrConsigna FamiliaEmision = iota
	FamEgrCorriente
	FamDpfInterruptor
	FamDpfEstrategia
	FamPostInyeccion
	FamHumo
	FamFlujoAire
	FamScrInterruptor
	FamScrDosificacion
	FamScrNox
)

func (f FamiliaEmision) Nombre() string {
	switch f {
	case FamEgrConsigna:
		return "EGR consigna"
	case FamEgrCorriente:
		return "EGR corriente"
	case FamDpfInterruptor:
		return "DPF interruptor"
	case FamDpfEstrategia:
		return "DPF estrategia"
	case FamPostInyeccion:
		return "post-inyeccion"
	case FamHumo:
		return "humo"
	case FamScrInterruptor:
		return "SCR/AdBlue interruptor"
	case FamScrDosificacion:
		return "SCR/AdBlue dosificacion"
	case FamScrNox:
		return "SCR/AdBlue NOx"
	default:
		return "flujo de aire"
	}
}

func (f FamiliaEmision) EsEditable() bool {
	return f != FamHumo && f != FamFlujoAire
}

// AccionEmisionKind indica la accion propuesta sobre un mapa.
type AccionEmisionKind int

const (
	AccionCero AccionEmisionKind = iota
	AccionEscalar
	AccionIntacto
)

type AccionEmision struct {
	Kind   AccionEmisionKind
	Factor float64
}

func (a AccionEmision) Nombre() string {
	switch a.Kind {
	case AccionCero:
		return "a cero"
	case AccionEscalar:
		return fmt.Sprintf("x%.3f", a.Factor)
	default:
		return "intacto"
	}
}

// ReglaEmision asocia un patron de nombre con una familia y accion.
type ReglaEmision struct {
	Patron  string
	Exacto  bool
	Familia FamiliaEmision
	Accion  AccionEmision
	Nota    string
}

// CatalogoEmisiones contiene las reglas exactas de emisiones.rs.
var CatalogoEmisiones = []ReglaEmision{
	{Patron: "AirCtl_rEGR_MAP", Exacto: true, Familia: FamEgrConsigna, Accion: AccionEmision{Kind: AccionCero}, Nota: "Tasa de EGR solicitada. A cero = EGR off por consigna (via validada)."},
	{Patron: "EGRVlv_rPreCtlStat_MAP", Exacto: true, Familia: FamEgrConsigna, Accion: AccionEmision{Kind: AccionCero}, Nota: "Preconsigna de posicion de la valvula EGR. A cero."},
	{Patron: "EGRVlv_rPreCtlDyn_MAP", Exacto: true, Familia: FamEgrConsigna, Accion: AccionEmision{Kind: AccionCero}, Nota: "Preconsigna dinamica de la valvula EGR. A cero (suele estarlo ya)."},
	{Patron: "AirCtl_qCurrLoCld", Exacto: false, Familia: FamEgrCorriente, Accion: AccionEmision{Kind: AccionCero}, Nota: "Corriente de la valvula EGR (familia VAG). A cero."},
	{Patron: "PFlt_swtActv", Exacto: false, Familia: FamDpfInterruptor, Accion: AccionEmision{Kind: AccionCero}, Nota: "Interruptor de activacion del DPF. A cero, el filtro no se activa."},
	{Patron: "PFltRgn_numEngPOp", Exacto: false, Familia: FamDpfEstrategia, Accion: AccionEmision{Kind: AccionCero}, Nota: "Estrategia de regeneracion (oportunidades de quemado). A cero."},
	{Patron: "PhyMod_trq2qBasPFlt", Exacto: false, Familia: FamHumo, Accion: AccionEmision{Kind: AccionIntacto}, Nota: "Par de humo del DPF: no se toca (rompe la estimacion de humo)."},
}

var reglaFlujoAire = ReglaEmision{
	Patron:  "AIRCTL_",
	Exacto:  false,
	Familia: FamFlujoAire,
	Accion:  AccionEmision{Kind: AccionIntacto},
	Nota:    "Flujo de aire: no se toca (rompe la cadena MAF).",
}

// CatalogoEmisionesSCR contiene las reglas para AdBlue / SCR (extension sobre EGR/DPF).
var CatalogoEmisionesSCR = []ReglaEmision{
	{Patron: "SCR_swtActv", Exacto: false, Familia: FamScrInterruptor, Accion: AccionEmision{Kind: AccionCero}, Nota: "Interruptor maestro SCR/AdBlue (Bosch EDC17/MD1). A cero."},
	{Patron: "Urea_swtActv", Exacto: false, Familia: FamScrInterruptor, Accion: AccionEmision{Kind: AccionCero}, Nota: "Interruptor de activacion de inyeccion de urea/AdBlue. A cero."},
	{Patron: "AdBlue_swt", Exacto: false, Familia: FamScrInterruptor, Accion: AccionEmision{Kind: AccionCero}, Nota: "Interruptor de sistema AdBlue. A cero."},
	{Patron: "SCR_mDos", Exacto: false, Familia: FamScrDosificacion, Accion: AccionEmision{Kind: AccionCero}, Nota: "Mapa de dosificacion masica de urea/AdBlue. A cero."},
	{Patron: "SCRDos_", Exacto: false, Familia: FamScrDosificacion, Accion: AccionEmision{Kind: AccionCero}, Nota: "Estrategia de dosificacion SCR. A cero."},
	{Patron: "UreaDos_", Exacto: false, Familia: FamScrDosificacion, Accion: AccionEmision{Kind: AccionCero}, Nota: "Dosificacion de urea. A cero."},
	{Patron: "NOxCtl_", Exacto: false, Familia: FamScrNox, Accion: AccionEmision{Kind: AccionCero}, Nota: "Control de NOx/SCR. A cero."},
	{Patron: "SCRMon_", Exacto: false, Familia: FamScrNox, Accion: AccionEmision{Kind: AccionCero}, Nota: "Monitorizacion de eficiencia SCR / NOx. A cero."},
}

// ClasificarEmision clasifica un nombre de mapa segun el catalogo (case-insensitive).
func ClasificarEmision(nombre string) (*ReglaEmision, bool) {
	n := strings.ToUpper(strings.TrimSpace(nombre))
	if n == "" {
		return nil, false
	}
	for i := range CatalogoEmisiones {
		r := &CatalogoEmisiones[i]
		if r.Exacto && strings.EqualFold(r.Patron, n) {
			return r, true
		}
	}
	for i := range CatalogoEmisiones {
		r := &CatalogoEmisiones[i]
		if !r.Exacto && strings.HasPrefix(n, strings.ToUpper(r.Patron)) {
			return r, true
		}
	}
	for i := range CatalogoEmisionesSCR {
		r := &CatalogoEmisionesSCR[i]
		if strings.HasPrefix(n, strings.ToUpper(r.Patron)) {
			return r, true
		}
	}
	if strings.HasPrefix(n, reglaFlujoAire.Patron) {
		return &reglaFlujoAire, true
	}
	return nil, false
}

// AlcanceEmision limita el alcance de la propuesta (egr, dpf, scr, todas).
type AlcanceEmision int

const (
	AlcanceEgr AlcanceEmision = iota
	AlcanceDpf
	AlcanceTodas
	AlcanceScr
)

func ParseAlcanceEmision(s string) (AlcanceEmision, bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "egr":
		return AlcanceEgr, true
	case "dpf":
		return AlcanceDpf, true
	case "scr", "adblue", "scr-adblue":
		return AlcanceScr, true
	case "todas", "todo", "all":
		return AlcanceTodas, true
	default:
		return 0, false
	}
}

func (a AlcanceEmision) Incluye(f FamiliaEmision) bool {
	switch a {
	case AlcanceTodas:
		return f.EsEditable()
	case AlcanceEgr:
		return f == FamEgrConsigna || f == FamEgrCorriente
	case AlcanceDpf:
		return f == FamDpfInterruptor || f == FamDpfEstrategia
	case AlcanceScr:
		return f == FamScrInterruptor || f == FamScrDosificacion || f == FamScrNox
	default:
		return false
	}
}

// FuenteEmision indica de donde procede la localizacion del mapa.
type FuenteEmision int

const (
	FuenteA2L FuenteEmision = iota
	FuenteReceta
)

func (f FuenteEmision) Nombre() string {
	if f == FuenteReceta {
		return "receta OpenDAMOS"
	}
	return "A2L"
}

// ObjetivoEmision describe un mapa de emisiones localizado.
type ObjetivoEmision struct {
	Nombre     string
	Direccion  uint64
	Bytes      int
	Nx         int
	Ny         int
	Familia    FamiliaEmision
	Accion     AccionEmision
	Fuente     FuenteEmision
	Endianness OrdenReceta
	Tipo       TipoDatoReceta
	Factor     float64
	Offset     float64
	Coherente  bool
	Nota       string
}

func (o *ObjetivoEmision) Linea() string {
	return fmt.Sprintf("%-28s @0x%06X  %3dx%-3d %5d B  %-16s -> %s",
		o.Nombre, o.Direccion, o.Nx, o.Ny, o.Bytes, o.Familia.Nombre(), o.Accion.Nombre())
}

func tipoDeFormatoA2L(f ValueFormat) (TipoDatoReceta, bool) {
	switch f {
	case FormatUByte:
		return TipoU8, true
	case FormatSByte:
		return TipoS8, true
	case FormatUWord:
		return TipoU16, true
	case FormatSWord:
		return TipoS16, true
	case FormatULong:
		return TipoU32, true
	case FormatSLong:
		return TipoS32, true
	default:
		return 0, false
	}
}

// ObjetivosEmisionA2L localiza los mapas de emisiones en un A2L.
func ObjetivosEmisionA2L(ecu *Ecu, alcance AlcanceEmision) []ObjetivoEmision {
	var out []ObjetivoEmision
	for i := range ecu.Caracteristicas {
		c := &ecu.Caracteristicas[i]
		regla, ok := ClasificarEmision(c.Nombre)
		if !ok || c.Address == nil {
			continue
		}
		tipo, ok := tipoDeFormatoA2L(c.Format)
		if !ok {
			continue
		}
		ancho := tipo.Tamano()
		nx, ny := 1, 1
		if len(c.Dims) == 1 {
			nx, ny = c.Dims[0], 1
		} else if len(c.Dims) >= 2 {
			nx, ny = c.Dims[1], c.Dims[0]
		}
		prod := 1
		for _, d := range c.Dims {
			prod *= d
		}
		celdas := prod
		if nx*ny > celdas {
			celdas = nx * ny
		}
		accion := AccionEmision{Kind: AccionIntacto}
		if alcance.Incluye(regla.Familia) {
			accion = regla.Accion
		}
		orden := OrdenLE
		if strings.EqualFold(c.ByteOrder, "MSB_LAST") {
			orden = OrdenBE
		}
		out = append(out, ObjetivoEmision{
			Nombre:     c.Nombre,
			Direccion:  *c.Address,
			Bytes:      celdas * ancho,
			Nx:         nx,
			Ny:         ny,
			Familia:    regla.Familia,
			Accion:     accion,
			Fuente:     FuenteA2L,
			Endianness: orden,
			Tipo:       tipo,
			Factor:     1.0,
			Offset:     0.0,
			Coherente:  true,
			Nota:       regla.Nota,
		})
	}
	return out
}

// ObjetivosEmisionReceta localiza los mapas de emisiones en una receta OpenDAMOS.
func ObjetivosEmisionReceta(receta *Receta, alcance AlcanceEmision) []ObjetivoEmision {
	var out []ObjetivoEmision
	for i := range receta.Mapas {
		m := &receta.Mapas[i]
		regla, ok := ClasificarEmision(m.Nombre)
		if !ok {
			continue
		}
		dir, ok := m.DireccionDatos()
		if !ok {
			continue
		}
		accion := AccionEmision{Kind: AccionIntacto}
		if alcance.Incluye(regla.Familia) {
			accion = regla.Accion
		}
		out = append(out, ObjetivoEmision{
			Nombre:     m.Nombre,
			Direccion:  dir,
			Bytes:      m.Celdas() * m.Tipo.Tamano(),
			Nx:         m.Nx,
			Ny:         m.Ny,
			Familia:    regla.Familia,
			Accion:     accion,
			Fuente:     FuenteReceta,
			Endianness: receta.Orden,
			Tipo:       m.Tipo,
			Factor:     m.Factor,
			Offset:     m.Offset,
			Coherente:  m.GeometriaCoherente(),
			Nota:       regla.Nota,
		})
	}
	return out
}

func rangoTipoDato(t TipoDatoReceta) (float64, float64) {
	switch t {
	case TipoU8:
		return 0, 255
	case TipoS8:
		return -128, 127
	case TipoU16:
		return 0, 65535
	case TipoS16:
		return -32768, 32767
	case TipoU32:
		return 0, 4294967295
	default:
		return -2147483648, 2147483647
	}
}

func escribirValorReceta(t TipoDatoReceta, orden OrdenReceta, v float64) []byte {
	switch t {
	case TipoU8, TipoS8:
		return []byte{byte(int64(v) & 0xFF)}
	case TipoU16:
		b := make([]byte, 2)
		if orden == OrdenBE {
			binary.BigEndian.PutUint16(b, uint16(v))
		} else {
			binary.LittleEndian.PutUint16(b, uint16(v))
		}
		return b
	case TipoS16:
		b := make([]byte, 2)
		if orden == OrdenBE {
			binary.BigEndian.PutUint16(b, uint16(int16(v)))
		} else {
			binary.LittleEndian.PutUint16(b, uint16(int16(v)))
		}
		return b
	case TipoU32:
		b := make([]byte, 4)
		if orden == OrdenBE {
			binary.BigEndian.PutUint32(b, uint32(v))
		} else {
			binary.LittleEndian.PutUint32(b, uint32(v))
		}
		return b
	default:
		b := make([]byte, 4)
		if orden == OrdenBE {
			binary.BigEndian.PutUint32(b, uint32(int32(v)))
		} else {
			binary.LittleEndian.PutUint32(b, uint32(int32(v)))
		}
		return b
	}
}

// CambioEmision resume el cambio aplicado a un mapa.
type CambioEmision struct {
	Nombre         string
	Direccion      uint64
	Bytes          int
	BytesCambiados int
	Accion         AccionEmision
	MinAntes       float64
	MaxAntes       float64
	MinDespues     float64
	MaxDespues     float64
	MuestraAntes   []float64
	MuestraDespues []float64
}

// AplicarEmisiones aplica los objetivos editables y coherentes sobre img, verificando cada escritura.
func AplicarEmisiones(img *MemoryImage, objetivos []ObjetivoEmision) ([]CambioEmision, error) {
	total := uint64(img.TotalBytes())
	var cambios []CambioEmision
	for i := range objetivos {
		o := &objetivos[i]
		if o.Accion.Kind == AccionIntacto || !o.Coherente {
			continue
		}
		fin := o.Direccion + uint64(o.Bytes)
		if fin > total {
			return nil, fmt.Errorf("%s: el mapa se sale de la imagen (0x%X..0x%X, imagen de 0x%X bytes)",
				o.Nombre, o.Direccion, fin, total)
		}
		antes, err := img.Read(o.Direccion, o.Bytes)
		if err != nil {
			return nil, fmt.Errorf("%s: no se lee: %v", o.Nombre, err)
		}
		ancho := o.Tipo.Tamano()
		if ancho < 1 {
			ancho = 1
		}
		celdas := o.Bytes / ancho
		despues := make([]byte, len(antes))
		copy(despues, antes)
		valsAntes := make([]float64, 0, celdas)
		valsDespues := make([]float64, 0, celdas)
		for idx := 0; idx < celdas; idx++ {
			off := idx * ancho
			crudo := o.Tipo.ValorConOrden(antes[off:off+ancho], o.Endianness)
			fisico := crudo*o.Factor + o.Offset
			var nuevo float64
			var nuevoCrudo float64
			if o.Accion.Kind == AccionEscalar {
				lo, hi := rangoTipoDato(o.Tipo)
				nuevo = clampF64(fisico*o.Accion.Factor, lo, hi)
				if o.Factor != 0 {
					nuevoCrudo = math.Round((nuevo - o.Offset) / o.Factor)
				} else {
					nuevoCrudo = nuevo
				}
			}
			b := escribirValorReceta(o.Tipo, o.Endianness, nuevoCrudo)
			copy(despues[off:off+ancho], b)
			valsAntes = append(valsAntes, fisico)
			valsDespues = append(valsDespues, nuevo)
		}
		distintos := 0
		for j := range antes {
			if antes[j] != despues[j] {
				distintos++
			}
		}
		if err := img.Write(o.Direccion, despues); err != nil {
			return nil, fmt.Errorf("%s: no se escribe: %v", o.Nombre, err)
		}
		leido, err := img.Read(o.Direccion, o.Bytes)
		if err != nil {
			return nil, fmt.Errorf("%s: no se relee: %v", o.Nombre, err)
		}
		if !bytes.Equal(leido, despues) {
			return nil, fmt.Errorf("%s: la escritura no coincide con lo pedido (verificacion fallida)", o.Nombre)
		}
		minA, maxA := math.Inf(1), math.Inf(-1)
		minD, maxD := math.Inf(1), math.Inf(-1)
		for _, v := range valsAntes {
			if v < minA {
				minA = v
			}
			if v > maxA {
				maxA = v
			}
		}
		for _, v := range valsDespues {
			if v < minD {
				minD = v
			}
			if v > maxD {
				maxD = v
			}
		}
		mA := valsAntes
		if len(mA) > 16 {
			mA = mA[:16]
		}
		mD := valsDespues
		if len(mD) > 16 {
			mD = mD[:16]
		}
		cambios = append(cambios, CambioEmision{
			Nombre:         o.Nombre,
			Direccion:      o.Direccion,
			Bytes:          o.Bytes,
			BytesCambiados: distintos,
			Accion:         o.Accion,
			MinAntes:       minA,
			MaxAntes:       maxA,
			MinDespues:     minD,
			MaxDespues:     maxD,
			MuestraAntes:   mA,
			MuestraDespues: mD,
		})
	}
	return cambios, nil
}

// PlanEmisiones separa mapas a modificar, intactos y avisos.
type PlanEmisiones struct {
	AModificar []ObjetivoEmision
	Intactos   [][2]string
	Avisos     []string
}

// ConstruirPlanEmisiones construye el plan de emisiones.
func ConstruirPlanEmisiones(objetivos []ObjetivoEmision, ecu string) PlanEmisiones {
	var p PlanEmisiones
	for _, o := range objetivos {
		if o.Accion.Kind == AccionIntacto {
			p.Intactos = append(p.Intactos, [2]string{o.Nombre, o.Nota})
			continue
		}
		if !o.Coherente {
			p.Intactos = append(p.Intactos, [2]string{
				o.Nombre,
				"geometria incoherente: los ejes no encajan con las dimensiones",
			})
			p.Avisos = append(p.Avisos, fmt.Sprintf("%s: no se escribe porque la direccion deducida no es de fiar.", o.Nombre))
			continue
		}
		p.AModificar = append(p.AModificar, o)
	}
	low := strings.ToLower(ecu)
	if strings.Contains(low, "edc16c34") || (strings.Contains(low, "psa") && strings.Contains(low, "edc16")) {
		p.Avisos = append(p.Avisos,
			"Checksum de la ECU (Bosch EDC16C34 (PSA / Citroen, Peugeot)) NO recalculado: firma RSA-1024 sobre el bloque + sumas aditivas de 32 bits. Winos no tiene la clave privada. El calculo en el bloque de control lo hace la herramienta del fabricante (MPPS). El resultado no es flasheable sin la herramienta del fabricante.")
	}
	return p
}

// InformeEmisionesTexto formatea el plan y los cambios identicamente a emisiones.rs::informe_texto.
func InformeEmisionesTexto(p *PlanEmisiones, cambios []CambioEmision) string {
	var sb strings.Builder
	sb.WriteString("Emisiones — plan\n")
	sb.WriteString("=================\n\n")
	if len(p.AModificar) == 0 {
		sb.WriteString("  No hay ningun mapa de emisiones localizado.\n")
	} else {
		sb.WriteString("  A modificar:\n")
		for i := range p.AModificar {
			o := &p.AModificar[i]
			fmt.Fprintf(&sb, "    %s\n", o.Linea())
			fmt.Fprintf(&sb, "      %s\n", o.Nota)
		}
	}
	if len(p.Intactos) > 0 {
		sb.WriteString("\n  No se tocan:\n")
		for _, nm := range p.Intactos {
			fmt.Fprintf(&sb, "    %-28s %s\n", nm[0], nm[1])
		}
	}
	if len(cambios) > 0 {
		sb.WriteString("\n  Cambios aplicados:\n")
		for _, c := range cambios {
			fmt.Fprintf(&sb, "    %-28s @0x%06X  %d B  %d bytes distintos  antes [%.3f .. %.3f]  despues [%.3f .. %.3f]\n",
				c.Nombre, c.Direccion, c.Bytes, c.BytesCambiados,
				c.MinAntes, c.MaxAntes, c.MinDespues, c.MaxDespues)
		}
	}
	if len(p.Avisos) > 0 {
		sb.WriteString("\n  Avisos:\n")
		for _, a := range p.Avisos {
			fmt.Fprintf(&sb, "    - %s\n", a)
		}
	}
	return sb.String()
}

// InformeEmisionesJSON genera el informe JSON identico a emisiones.rs::informe_json.
func InformeEmisionesJSON(p *PlanEmisiones, cambios []CambioEmision) string {
	mods := make([]Json, 0, len(p.AModificar))
	for i := range p.AModificar {
		o := &p.AModificar[i]
		mods = append(mods, NewJsonObj([]JsonPair{
			{Key: "nombre", Value: NewJsonStr(o.Nombre)},
			{Key: "direccion", Value: NewJsonFloat(float64(o.Direccion))},
			{Key: "bytes", Value: NewJsonInt(int64(o.Bytes))},
			{Key: "nx", Value: NewJsonInt(int64(o.Nx))},
			{Key: "ny", Value: NewJsonInt(int64(o.Ny))},
			{Key: "familia", Value: NewJsonStr(o.Familia.Nombre())},
			{Key: "accion", Value: NewJsonStr(o.Accion.Nombre())},
			{Key: "fuente", Value: NewJsonStr(o.Fuente.Nombre())},
			{Key: "nota", Value: NewJsonStr(o.Nota)},
		}))
	}
	camb := make([]Json, 0, len(cambios))
	for i := range cambios {
		c := &cambios[i]
		camb = append(camb, NewJsonObj([]JsonPair{
			{Key: "nombre", Value: NewJsonStr(c.Nombre)},
			{Key: "direccion", Value: NewJsonFloat(float64(c.Direccion))},
			{Key: "bytes", Value: NewJsonInt(int64(c.Bytes))},
			{Key: "bytes_cambiados", Value: NewJsonInt(int64(c.BytesCambiados))},
			{Key: "accion", Value: NewJsonStr(c.Accion.Nombre())},
			{Key: "min_antes", Value: NewJsonFloat(c.MinAntes)},
			{Key: "max_antes", Value: NewJsonFloat(c.MaxAntes)},
			{Key: "min_despues", Value: NewJsonFloat(c.MinDespues)},
			{Key: "max_despues", Value: NewJsonFloat(c.MaxDespues)},
		}))
	}
	intactos := make([]Json, 0, len(p.Intactos))
	for _, nm := range p.Intactos {
		intactos = append(intactos, NewJsonObj([]JsonPair{
			{Key: "nombre", Value: NewJsonStr(nm[0])},
			{Key: "motivo", Value: NewJsonStr(nm[1])},
		}))
	}
	avisos := make([]Json, 0, len(p.Avisos))
	for _, a := range p.Avisos {
		avisos = append(avisos, NewJsonStr(a))
	}
	root := NewJsonObj([]JsonPair{
		{Key: "a_modificar", Value: Json{Kind: JsonArr, Arr: mods}},
		{Key: "intactos", Value: Json{Kind: JsonArr, Arr: intactos}},
		{Key: "cambios", Value: Json{Kind: JsonArr, Arr: camb}},
		{Key: "avisos", Value: Json{Kind: JsonArr, Arr: avisos}},
	})
	return root.ToPretty()
}
