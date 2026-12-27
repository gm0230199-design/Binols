package ui

// DialogKind determina la disposicion especializada del cuerpo del dialogo.
type DialogKind int

const (
	KindTable DialogKind = iota
	KindForm
	KindHexdump
	KindStats
	KindMap2D
	KindMap3D
	KindScript
	KindMenu
	KindClassic587
)

// FieldSpec describe un campo de formulario con estado y foco.
type FieldSpec struct {
	Label       string
	Value       string
	Placeholder string
	State       ControlState
}

// ButtonSpec describe un boton de accion.
type ButtonSpec struct {
	Label   string
	Primary bool
	State   ControlState
}

// DialogSpec describe un dialogo o vista de binols con paridad de nombre en gui-v5.
type DialogSpec struct {
	ID         string // nombre exacto del PNG en gui-v5 (sin .png)
	Title      string
	TabLabel   string
	Subtitle   string
	Width      int
	Height     int
	Kind       DialogKind
	ActiveMenu string
	StatusText string
	Headers    []string
	ColWidths  []int
	Rows       [][]string
	Fields     []FieldSpec
	Buttons    []ButtonSpec
	Lines      []string
}

// Catalog devuelve los 22 dialogos base (gui-v5) + los 28 exclusivos de WinOLS 5.87 (50 en total).
func Catalog() []DialogSpec {
	base := []DialogSpec{
		{
			ID:         "atajos",
			Title:      "Atajos de teclado",
			TabLabel:   "Atajos",
			Subtitle:   "Navegacion por teclado y comandos rapidos (WinOLS 4.74 + 5.87)",
			Width:      1032,
			Height:     524,
			Kind:       KindTable,
			ActiveMenu: "Hilfe",
			StatusText: "F1: Ayuda | Tab: Siguiente control | Esc: Cerrar dialogo",
			Headers:    []string{"Atajo", "Accion", "Dialogo"},
			ColWidths:  []int{140, 410, 170},
			Rows: [][]string{
				{"F1", "Ayuda y tabla de atajos", "atajos"},
				{"F5", "Verificar calibracion (round-trip y limites)", "verify"},
				{"Ctrl+S", "Guardar binario con copia .bak", "set / save"},
				{"Ctrl+F", "Buscar caracteristicas full-text", "buscar"},
				{"Ctrl+H", "Volcado hexadecimal (Hexdump)", "hexdump"},
				{"Ctrl+K", "Checksum y escaneo local", "checksum"},
				{"Shift+Q", "QuickFix (correcciones propuestas)", "quickfix"},
				{"Ctrl+2 / Ctrl+3", "Vista Mapa 2D / 3D", "mapas"},
				{"Ctrl+E", "Motor de emisiones (DPF / EGR)", "emisiones"},
				{"Ctrl+Shift+S", "Shadow data (cambios sin mapa)", "shadow"},
			},
			Buttons: []ButtonSpec{{Label: "Cerrar (Esc)", Primary: true, State: StateFocus}},
		},
		{
			ID:         "buscar",
			Title:      "Buscar caracteristicas",
			TabLabel:   "Buscar",
			Subtitle:   "Busqueda full-text en A2L (nombre, unidad, deposito y conversion)",
			Width:      1032,
			Height:     524,
			Kind:       KindForm,
			ActiveMenu: "Suchen",
			StatusText: "3 resultados para 'dpf' | Enter: Buscar | Esc: Limpiar",
			Fields: []FieldSpec{
				{Label: "Consulta:", Value: "dpf", Placeholder: "terminos AND...", State: StateFocus},
				{Label: "Limite:", Value: "20", Placeholder: "20", State: StateNormal},
			},
			Headers:   []string{"Caracteristica", "Puntuacion", "Direccion"},
			ColWidths: []int{340, 140, 180},
			Rows: [][]string{
				{"DPF_Switch_C", "3.500", "0x1000"},
				{"DPF_Regen_Map", "3.423", "0x1040"},
				{"DPF_Temp_Lim", "3.500", "0x1080"},
			},
			Buttons: []ButtonSpec{
				{Label: "Buscar", Primary: true, State: StateNormal},
				{Label: "Ir al mapa", Primary: false, State: StateNormal},
			},
		},
		{
			ID:         "checksum",
			Title:      "Checksum",
			TabLabel:   "Checksum",
			Subtitle:   "Motor local de checksums (10 base + 5 extensiones CRC explicitas)",
			Width:      1032,
			Height:     524,
			Kind:       KindForm,
			ActiveMenu: "Sonstiges",
			StatusText: "crc16-ccitt sobre 0x0400..0x0800 = 0x29B1 | OK",
			Fields: []FieldSpec{
				{Label: "Algoritmo:", Value: "crc16-ccitt", Placeholder: "crc8 | crc16-ccitt | crc32...", State: StateFocus},
				{Label: "Rango inicio:", Value: "0x0400", Placeholder: "inicio 0x", State: StateNormal},
				{Label: "Rango fin:", Value: "0x0800", Placeholder: "fin 0x", State: StateNormal},
				{Label: "Checksum en:", Value: "0x1200", Placeholder: "dir 0x", State: StateNormal},
			},
			Headers:   []string{"Algoritmo", "Direccion", "Rango", "Estado"},
			ColWidths: []int{150, 120, 210, 220},
			Rows: [][]string{
				{"crc16-ccitt", "0x1200", "0x0400..0x0800", "OK (0x29B1)"},
				{"crc32", "0x7FFC", "0x0000..0x7FFC", "OK (0xCBF43926)"},
			},
			Buttons: []ButtonSpec{
				{Label: "Calcular", Primary: true, State: StateNormal},
				{Label: "Corregir", Primary: false, State: StateNormal},
				{Label: "Escanear todo", Primary: false, State: StateNormal},
			},
		},
		{
			ID:         "data-areas",
			Title:      "Data areas (OLS550)",
			TabLabel:   "Data areas",
			Subtitle:   "Deteccion de zonas de datos, byte de relleno y areas modificadas",
			Width:      1032,
			Height:     524,
			Kind:       KindTable,
			ActiveMenu: "Sonstiges",
			StatusText: "Byte de relleno: 0x00 | 1 area de datos detectada | Hueco max: 16",
			Headers:    []string{"Inicio", "Fin", "Tamano", "Relleno", "Estado"},
			ColWidths:  []int{120, 120, 140, 110, 220},
			Rows: [][]string{
				{"0x00001000", "0x00001008", "8 bytes", "0x00", "Datos activos"},
				{"0x00008000", "0x00009820", "6176 bytes", "0xFF", "Calibracion"},
			},
			Buttons: []ButtonSpec{
				{Label: "Detectar", Primary: true, State: StateFocus},
				{Label: "Comparar con...", Primary: false, State: StateNormal},
			},
		},
		{
			ID:         "emisiones",
			Title:      "Motor de emisiones (DPF / EGR / AdBlue-SCR)",
			TabLabel:   "Emisiones",
			Subtitle:   "Catalogo, plan y aplicacion segura para DPF, EGR y AdBlue/SCR (sin sobrescribir original)",
			Width:      1032,
			Height:     524,
			Kind:       KindTable,
			ActiveMenu: "Sonstiges",
			StatusText: "Alcance: EGR + DPF + AdBlue/SCR | Original protegido (solo salida nueva)",
			Headers:    []string{"Sistema", "Mapa", "Direccion", "Accion propuesta"},
			ColWidths:  []int{110, 230, 130, 250},
			Rows: [][]string{
				{"DPF", "PFlt_swtActv_C", "0x00001000", "A cero (interruptor DPF)"},
				{"EGR", "AirCtl_rEGR_MAP", "0x00001040", "A cero (consigna EGR)"},
				{"SCR/AdBlue", "SCR_swtActv_C", "0x00001080", "A cero (interruptor SCR)"},
				{"SCR/AdBlue", "SCR_mDosBas_MAP", "0x000010C0", "A cero (dosificacion urea)"},
			},
			Buttons: []ButtonSpec{
				{Label: "Generar plan", Primary: true, State: StateFocus},
				{Label: "Aplicar a copia...", Primary: false, State: StateNormal},
			},
		},
		{
			ID:         "estadisticas",
			Title:      "Estadisticas de imagen",
			TabLabel:   "Estadisticas",
			Subtitle:   "Distribucion de bytes, relleno, media y desviacion poblacional",
			Width:      1032,
			Height:     524,
			Kind:       KindStats,
			ActiveMenu: "Ansicht",
			StatusText: "demo_dpf.bin | 32768 bytes | Relleno: 0x00 (99.97 %) | 4 valores distintos",
			Headers:    []string{"Byte", "Cuenta", "Porcentaje", "Barra"},
			ColWidths:  []int{100, 120, 130, 350},
			Rows: [][]string{
				{"0x00", "32759", "99.97 %", "99.97"},
				{"0x01", "5", "0.02 %", "0.02"},
				{"0x0F", "2", "0.01 %", "0.01"},
				{"0xA0", "2", "0.01 %", "0.01"},
			},
			Lines: []string{
				"Imagen: demo_dpf.bin",
				"Bytes: 32768   |   Valores distintos: 4",
				"Relleno: 0x00 (99.97 %)   |   Min: 0x00   Max: 0xA0",
				"Media: 0.011   |   Desviacion: 1.255",
			},
		},
		{
			ID:         "formatos",
			Title:      "Formatos propietarios (.olc / .kp / .pep)",
			TabLabel:   "Formatos",
			Subtitle:   "Lector de descriptores de chip OLC, proyectos KP y configuracion Prog-Express",
			Width:      1032,
			Height:     524,
			Kind:       KindTable,
			ActiveMenu: "Projekt",
			StatusText: "Formatos soportados: .olc, .kp, .pep | Modo solo lectura",
			Headers:    []string{"Campo", "Valor"},
			ColWidths:  []int{220, 500},
			Rows: [][]string{
				{"Formato", "OLC (Descripcion de chip WinOLS)"},
				{"Familia", "Bosch EDC17 / TriCore"},
				{"Marcas", "0x0001 0x0002 0x0000 0x0000"},
				{"Payload", "4096 bytes (codificacion propietaria)"},
			},
			Buttons: []ButtonSpec{{Label: "Abrir fichero...", Primary: true, State: StateFocus}},
		},
		{
			ID:         "hexdump",
			Title:      "Hexdump",
			TabLabel:   "Hexdump",
			Subtitle:   "demo_ecu.hex — 6176 bytes, 1 segmento (ASCII alineado en la misma fila)",
			Width:      1032,
			Height:     524,
			Kind:       KindHexdump,
			ActiveMenu: "Ansicht",
			StatusText: "Direccion: 0x8000 | 16 bytes/fila | hex + ASCII sin quiebre de linea",
			Fields: []FieldSpec{
				{Label: "Direccion:", Value: "0x8000", Placeholder: "0x0000", State: StateFocus},
			},
		},
		{
			ID:         "informe",
			Title:      "Informe de mapa",
			TabLabel:   "Informe",
			Subtitle:   "Salida imprimible HTML, CSV y texto plano con valores brutos y fisicos",
			Width:      1032,
			Height:     524,
			Kind:       KindTable,
			ActiveMenu: "Projekt",
			StatusText: "ECU1 | Mapa @ 0x8000 (4x4 celdas) | Exportacion HTML/CSV lista",
			Headers:    []string{"Fila", "Col", "Dir", "Bruto", "Fisico"},
			ColWidths:  []int{80, 80, 140, 140, 260},
			Rows: [][]string{
				{"0", "0", "8000", "19", "19.0000"},
				{"0", "1", "8001", "32", "32.0000"},
				{"0", "2", "8002", "39", "39.0000"},
				{"0", "3", "8003", "52", "52.0000"},
				{"1", "0", "8004", "65", "65.0000"},
				{"1", "1", "8005", "72", "72.0000"},
			},
			Buttons: []ButtonSpec{
				{Label: "Exportar HTML", Primary: true, State: StateFocus},
				{Label: "Exportar CSV", Primary: false, State: StateNormal},
			},
		},
		{
			ID:         "perfiles",
			Title:      "Perfiles de checksum (OLS2xx)",
			TabLabel:   "Perfiles",
			Subtitle:   "Catalogo de perfiles por familia de ECU sin plugins externos",
			Width:      1032,
			Height:     524,
			Kind:       KindTable,
			ActiveMenu: "Sonstiges",
			StatusText: "Catalogo local activo | Filtrable por --familia y --plugin",
			Headers:    []string{"ID", "Familia", "Algoritmos", "Descripcion"},
			ColWidths:  []int{90, 130, 200, 300},
			Rows: [][]string{
				{"OLS220", "Bosch", "crc32, sum32", "Bosch ME7 / EDC15 bloque flash"},
				{"OLS262", "Bosch", "crc32, sum16", "Bosch EDC16 / MPC5xx"},
				{"OLS285", "Bosch", "crc32", "Bosch EDC17 / MED17 TriCore"},
				{"OLS290", "Siemens", "crc16-ccitt", "Siemens SID / PCR2.1"},
				{"OLS299", "Delphi", "crc16-modbus", "Delphi DCM3.x / DCM6.x"},
			},
			Buttons: []ButtonSpec{{Label: "Escanear imagen", Primary: true, State: StateFocus}},
		},
		{
			ID:         "proyecto",
			Title:      "Proyecto, versiones y mapas",
			TabLabel:   "Proyecto",
			Subtitle:   "Arbol Proyecto -> Versiones -> Mapas con filtro e intercambio .winosproj/JSON",
			Width:      1032,
			Height:     524,
			Kind:       KindTable,
			ActiveMenu: "Projekt",
			StatusText: "Proyecto: ECU1 | Version: Original | Filtro: sin filtro",
			Headers:    []string{"Direccion", "Mapa", "Tamano", "Tipo"},
			ColWidths:  []int{140, 320, 120, 120},
			Rows: [][]string{
				{"0x8000", "KFZWOP_IgnAngle", "256 B", "3D"},
				{"0x8200", "AirCtl_rEGR_MAP", "128 B", "2D"},
				{"0x8400", "LDRXN_MaxLoad", "64 B", "2D"},
				{"0x8600", "DPF_Regen_Lim", "32 B", "2D"},
			},
			Buttons: []ButtonSpec{
				{Label: "Exportar JSON", Primary: true, State: StateFocus},
				{Label: "Exportar .winosproj", Primary: false, State: StateNormal},
			},
		},
		{
			ID:         "quickfix",
			Title:      "QuickFix",
			TabLabel:   "QuickFix",
			Subtitle:   "Correcciones automaticas propuestas (valores fuera de rango, nombres, checksums)",
			Width:      1032,
			Height:     524,
			Kind:       KindTable,
			ActiveMenu: "Sonstiges",
			StatusText: "QuickFix propone sin modificar hasta confirmacion | Shift+Q",
			Headers:    []string{"Tipo", "Objetivo", "Propuesta", "Motivo"},
			ColWidths:  []int{100, 170, 140, 310},
			Rows: [][]string{
				{"rango", "NWM_Thr_1", "-> 100", "por debajo del limite inferior 100"},
				{"nombre", "KF_Torque", "-> KF01", "la regla 'Indices KF' lo renombraria"},
			},
			Buttons: []ButtonSpec{
				{Label: "Revisar seleccion", Primary: true, State: StateFocus},
				{Label: "Aplicar", Primary: false, State: StateDisabled},
			},
		},
		{
			ID:         "reglas",
			Title:      "Reglas de nomenclatura",
			TabLabel:   "Reglas",
			Subtitle:   "Metrica de calidad y renombres propuestos sin modificar el A2L",
			Width:      1032,
			Height:     524,
			Kind:       KindTable,
			ActiveMenu: "Sonstiges",
			StatusText: "Calidad de reglas: 67% (2/3 nombres conformes)",
			Headers:    []string{"ID", "Nombre", "Patron", "Plantilla"},
			ColWidths:  []int{100, 260, 160, 180},
			Rows: [][]string{
				{"KF", "Indices de calibracion KF", "KF*", "KF{n:02}"},
				{"BEREICH", "Rangos", "BEREICH*", "BEREICH{n:02}"},
				{"NWM", "Parmetros NWM", "NWM*", "{nombre}"},
			},
			Buttons: []ButtonSpec{{Label: "Simular renombres", Primary: true, State: StateFocus}},
		},
		{
			ID:         "script",
			Title:      "Motor de scripts (.winolsskript)",
			TabLabel:   "Script",
			Subtitle:   "Analisis de 14 verbos WinOLS y ejecucion controlada sobre copia",
			Width:      1032,
			Height:     524,
			Kind:       KindScript,
			ActiveMenu: "Sonstiges",
			StatusText: "14 verbos soportados | Verificacion previa sin escritura",
			Lines: []string{
				"check_property \"producer\" \"VW\"",
				"check_property \"model\" \"T5 2.5 TDI\"",
				"search \"00 01 02 03 ?? 05\" 0x0000 0x8000",
				"replace \"00 01 02 03 04 05\" -> \"00 01 02 03 FF 05\"",
				"checksum \"crc32\" 0x0000 0x7FFC 0x7FFC",
			},
			Buttons: []ButtonSpec{
				{Label: "Analizar", Primary: true, State: StateFocus},
				{Label: "Ejecutar (--ejecuta)", Primary: false, State: StateNormal},
			},
		},
		{
			ID:         "shadow",
			Title:      "Shadow data",
			TabLabel:   "Shadow",
			Subtitle:   "Separacion entre cambios explicados por mapas y cambios ocultos",
			Width:      1032,
			Height:     524,
			Kind:       KindTable,
			ActiveMenu: "Selektion",
			StatusText: "Cobertura: 128 bytes | Visibles: 4 | Shadow data: 2 bytes en 1 bloque",
			Headers:    []string{"Bloque", "Bytes", "Clasificacion", "Detalle"},
			ColWidths:  []int{180, 100, 160, 280},
			Rows: [][]string{
				{"1000..1004", "4", "Visible", "Cubierto por DPF_Switch_C"},
				{"7FFE..8000", "2", "Shadow data", "Fuera de cobertura A2L"},
			},
			Buttons: []ButtonSpec{{Label: "Comparar imagenes", Primary: true, State: StateFocus}},
		},
		{
			ID:         "valores",
			Title:      "Valores de caracteristicas",
			TabLabel:   "Valores",
			Subtitle:   "Lectura y edicion segura dentro del rango del binario original",
			Width:      1032,
			Height:     524,
			Kind:       KindTable,
			ActiveMenu: "Bearbeiten",
			StatusText: "Orden: MSB_LAST (be) | Edicion con copia .bak automatica",
			Headers:    []string{"Caracteristica", "Direccion", "Tipo", "Valor", "Unidad"},
			ColWidths:  []int{220, 120, 110, 140, 120},
			Rows: [][]string{
				{"NWM_Thr_1", "0x8010", "UWORD", "1250", "rpm"},
				{"KF00_Torque", "0x8020", "SWORD", "320", "Nm"},
				{"DPF_Switch_C", "0x1000", "UBYTE", "1", "-"},
			},
			Buttons: []ButtonSpec{
				{Label: "Leer", Primary: false, State: StateNormal},
				{Label: "Guardar valor", Primary: true, State: StateFocus},
			},
		},
		{
			ID:         "zeiger",
			Title:      "Zeiger-Tabellen (Tabla de punteros)",
			TabLabel:   "Zeiger",
			Subtitle:   "Referencias de 16 y 32 bits (BE/LE) hacia direcciones del A2L",
			Width:      1032,
			Height:     524,
			Kind:       KindTable,
			ActiveMenu: "Suchen",
			StatusText: "2 punteros (1 de 16 bits, 1 de 32 bits) sobre 2 caracteristicas",
			Headers:    []string{"Direccion", "Objetivo", "Ancho", "Destino"},
			ColWidths:  []int{140, 140, 120, 320},
			Rows: [][]string{
				{"0x00000100", "0x00008010", "32 bits", "NWM_Thr_1"},
				{"0x00000120", "0x00008020", "16 bits", "KF00_Torque"},
			},
			Buttons: []ButtonSpec{{Label: "Buscar punteros", Primary: true, State: StateFocus}},
		},
		// Vistas 2D, 3D y pantalla completa presentes en gui-v5
		{
			ID:         "real-mapa2d",
			Title:      "Mapa 2D — AirCtl_rEGR_MAP",
			TabLabel:   "Mapa 2D",
			Subtitle:   "AirCtl_rEGR_MAP | 8 x 16 celdas | % | Escala perceptual sin pisar eje Y",
			Width:      1032,
			Height:     524,
			Kind:       KindMap2D,
			ActiveMenu: "Ansicht",
			StatusText: "Mapa 2D | Min: 0.00 % | Max: 100.00 % | Ctrl+3: Vista 3D",
		},
		{
			ID:         "real-mapa3d",
			Title:      "Mapa 3D — AirCtl_rEGR_MAP",
			TabLabel:   "Mapa 3D",
			Subtitle:   "Superficie 3D isometrica | Rotacion determinista | Sin dependencias externas",
			Width:      1032,
			Height:     524,
			Kind:       KindMap3D,
			ActiveMenu: "Ansicht",
			StatusText: "Mapa 3D | Azimut: 35 deg | Elevacion: 28 deg | Ctrl+2: Vista 2D",
		},
		{
			ID:         "final-mapa-2d",
			Title:      "Mapa 2D — Vista ampliada",
			TabLabel:   "Mapa 2D",
			Subtitle:   "AirCtl_rEGR_MAP | 8 x 16 celdas | %",
			Width:      1550,
			Height:     926,
			Kind:       KindMap2D,
			ActiveMenu: "Ansicht",
			StatusText: "Vista ampliada 2D (1550x926) | Escala de calor calibrada",
		},
		{
			ID:         "final-mapa-3d",
			Title:      "Mapa 3D — Vista ampliada",
			TabLabel:   "Mapa 3D",
			Subtitle:   "AirCtl_rEGR_MAP | Superficie 3D",
			Width:      1550,
			Height:     926,
			Kind:       KindMap3D,
			ActiveMenu: "Ansicht",
			StatusText: "Vista ampliada 3D (1550x926) | Render determinista Go puro",
		},
		{
			ID:         "pantalla-completa",
			Title:      "WinOLS5 Demo 5.87.00",
			TabLabel:   "Principal",
			Subtitle:   "",
			Width:      1152,
			Height:     664,
			Kind:       KindHexdump,
			ActiveMenu: "Proyecto",
			StatusText: "",
		},
	}
	return append(base, Dialogos587Specs()...)
}

// FindDialog busca un dialogo por su ID exacto (o devuelve pantalla-completa si id esta vacio).
func FindDialog(id string) (DialogSpec, bool) {
	if id == "" {
		id = "pantalla-completa"
	}
	for _, d := range Catalog() {
		if d.ID == id {
			return d, true
		}
	}
	return DialogSpec{}, false
}
