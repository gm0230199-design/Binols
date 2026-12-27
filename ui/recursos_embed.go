package ui

// RecursoControl representa un control extraido de RT_DIALOG de WinOLS 5.87 / 4.74.
type RecursoControl struct {
	ID     int
	Clase  string
	Texto  string
	X, Y   int // DLU
	CX, CY int // DLU
	Style  uint32
}

// RecursoDialogo representa una plantilla RT_DIALOG original embebida (Tahoma 8).
type RecursoDialogo struct {
	DialogID   string
	ResID      int
	TituloDE   string
	TituloEN   string
	WidthDLU   int
	HeightDLU  int
	Fuente     string
	FuentePt   int
	Estilo     uint32
	ExEstilo   uint32
	TotalOrig  int
	Controles  []RecursoControl
}

// RecursosOriginales contiene los RT_DIALOG reales embebidos desde WinOLS 5.87 + 4.74 EN.
var RecursosOriginales = map[string]RecursoDialogo{
	"checksum": {
		DialogID: "checksum", ResID: 160,
		TituloDE: "Checksummen", TituloEN: "Checksummen",
		WidthDLU: 333, HeightDLU: 255, Fuente: "Tahoma", FuentePt: 8,
		Estilo: 0x80CD0040, ExEstilo: 0x00000400, TotalOrig: 32,
		Controles: []RecursoControl{
			{ID: 1005, Clase: "Button", Texto: "&OK", X: 7, Y: 235, CX: 61, CY: 14, Style: 0x50010001},
			{ID: 1010, Clase: "Button", Texto: "&Anwenden", X: 264, Y: 118, CX: 61, CY: 14, Style: 0x50010000},
		},
	},
	"hexdump": {
		DialogID: "hexdump", ResID: 209,
		TituloDE: "Ansicht::Hexdump", TituloEN: "Ansicht::Hexdump",
		WidthDLU: 399, HeightDLU: 309, Fuente: "Tahoma", FuentePt: 8,
		Estilo: 0x80C800C0, ExEstilo: 0x00000000, TotalOrig: 55,
		Controles: []RecursoControl{
			{ID: 1026, Clase: "ComboBox", Texto: "", X: 152, Y: 31, CX: 49, CY: 49, Style: 0x50210003},
			{ID: 1029, Clase: "ComboBox", Texto: "", X: 205, Y: 31, CX: 41, CY: 49, Style: 0x50210003},
			{ID: 1027, Clase: "ComboBox", Texto: "", X: 250, Y: 31, CX: 52, CY: 49, Style: 0x50210003},
			{ID: 1013, Clase: "ComboBox", Texto: "", X: 152, Y: 63, CX: 49, CY: 49, Style: 0x50210003},
			{ID: 1028, Clase: "ComboBox", Texto: "", X: 205, Y: 63, CX: 41, CY: 49, Style: 0x50210003},
			{ID: 1018, Clase: "ComboBox", Texto: "", X: 250, Y: 63, CX: 52, CY: 49, Style: 0x50210003},
			{ID: 65535, Clase: "Static", Texto: "Kennfelder Einzelwerte:", X: 14, Y: 66, CX: 126, CY: 8, Style: 0x50020000},
			{ID: 65535, Clase: "Static", Texto: "Rechts:", X: 250, Y: 21, CX: 49, CY: 8, Style: 0x50020000},
		},
	},
	"proyecto": {
		DialogID: "proyecto", ResID: 216,
		TituloDE: "Eigenschaften: Projekt", TituloEN: "Eigenschaften: Projekt",
		WidthDLU: 753, HeightDLU: 324, Fuente: "Tahoma", FuentePt: 8,
		Estilo: 0x80C800C0, ExEstilo: 0x00000410, TotalOrig: 169,
		Controles: []RecursoControl{
			{ID: 65535, Clase: "Static", Texto: "&Name:", X: 22, Y: 12, CX: 22, CY: 8, Style: 0x50020000},
			{ID: 1065, Clase: "Edit", Texto: "", X: 74, Y: 9, CX: 76, CY: 12, Style: 0x50810080},
			{ID: 1167, Clase: "Button", Texto: "...", X: 58, Y: 9, CX: 16, CY: 12, Style: 0x50010000},
		},
	},
	"buscar": {
		DialogID: "buscar", ResID: 154,
		TituloDE: "Suche Kennfeld", TituloEN: "Suche Kennfeld",
		WidthDLU: 137, HeightDLU: 145, Fuente: "Tahoma", FuentePt: 8,
		Estilo: 0x80C800C0, ExEstilo: 0x00000400, TotalOrig: 14,
		Controles: []RecursoControl{
			{ID: 1008, Clase: "Edit", Texto: "", X: 79, Y: 7, CX: 51, CY: 14, Style: 0x50810080},
			{ID: 1009, Clase: "Edit", Texto: "", X: 79, Y: 23, CX: 51, CY: 14, Style: 0x50810080},
			{ID: 1010, Clase: "Edit", Texto: "", X: 79, Y: 39, CX: 51, CY: 14, Style: 0x50810080},
			{ID: 1011, Clase: "Edit", Texto: "", X: 79, Y: 55, CX: 51, CY: 14, Style: 0x50810080},
			{ID: 1012, Clase: "Edit", Texto: "", X: 79, Y: 71, CX: 51, CY: 14, Style: 0x50810080},
			{ID: 1014, Clase: "Button", Texto: "A&ufsteigender Verlauf", X: 7, Y: 94, CX: 83, CY: 10, Style: 0x50010003},
			{ID: 1015, Clase: "Button", Texto: "A&bsteigender Verlauf", X: 7, Y: 108, CX: 81, CY: 10, Style: 0x50010003},
			{ID: 65535, Clase: "Static", Texto: "min Differenz: (hex)", X: 7, Y: 58, CX: 62, CY: 8, Style: 0x50020000},
			{ID: 65535, Clase: "Static", Texto: "max Differenz: (hex)", X: 7, Y: 73, CX: 64, CY: 8, Style: 0x50020000},
		},
	},
	"perfiles": {
		DialogID: "perfiles", ResID: 346,
		TituloDE: "St\u00fctzstellenprofile", TituloEN: "St\u00fctzstellenprofile",
		WidthDLU: 437, HeightDLU: 325, Fuente: "Tahoma", FuentePt: 8,
		Estilo: 0x80CD0040, ExEstilo: 0x00000000, TotalOrig: 7,
		Controles: []RecursoControl{
			{ID: 1007, Clase: "Button", Texto: "A&lle", X: 371, Y: 284, CX: 29, CY: 14, Style: 0x50010000},
		},
	},
	"script": {
		DialogID: "script", ResID: 299,
		TituloDE: "WinOLS Skript erzeugen", TituloEN: "WinOLS Skript erzeugen",
		WidthDLU: 443, HeightDLU: 350, Fuente: "Tahoma", FuentePt: 8,
		Estilo: 0x80CD2040, ExEstilo: 0x00000000, TotalOrig: 42,
		Controles: []RecursoControl{
			{ID: 1085, Clase: "Button", Texto: "", X: 7, Y: 68, CX: 211, CY: 110, Style: 0x50000007},
			{ID: 1014, Clase: "Button", Texto: "&Ge\u00e4nderte Kennfelder:", X: 96, Y: 67, CX: 89, CY: 10, Style: 0x50010003},
			{ID: 1, Clase: "Button", Texto: "&OK", X: 7, Y: 329, CX: 50, CY: 14, Style: 0x58010001},
			{ID: 65535, Clase: "Static", Texto: "Welche \u00c4nderungen m\u00f6chten Sie exportieren?", X: 7, Y: 32, CX: 429, CY: 8, Style: 0x50020000},
		},
	},
	"quickfix": {
		DialogID: "quickfix", ResID: 984,
		TituloDE: "QuickFix erzeugen", TituloEN: "QuickFix erzeugen",
		WidthDLU: 309, HeightDLU: 121, Fuente: "Tahoma", FuentePt: 8,
		Estilo: 0x80C800C8, ExEstilo: 0x00000400, TotalOrig: 9,
		Controles: []RecursoControl{
			{ID: 1010, Clase: "Edit", Texto: "", X: 41, Y: 76, CX: 45, CY: 14, Style: 0x50810080},
			{ID: 1, Clase: "Button", Texto: "&OK", X: 7, Y: 100, CX: 50, CY: 14, Style: 0x50010001},
		},
	},
	"reglas": {
		DialogID: "reglas", ResID: 30763,
		TituloDE: "Regelgruppe", TituloEN: "Regelgruppe",
		WidthDLU: 475, HeightDLU: 166, Fuente: "Tahoma", FuentePt: 8,
		Estilo: 0x90C800C8, ExEstilo: 0x00000000, TotalOrig: 42,
		Controles: []RecursoControl{
			{ID: 1065, Clase: "Edit", Texto: "", X: 72, Y: 7, CX: 141, CY: 12, Style: 0x50810080},
			{ID: 1077, Clase: "Static", Texto: "Algorithmus:", X: 7, Y: 23, CX: 58, CY: 8, Style: 0x50020000},
			{ID: 1012, Clase: "ComboBox", Texto: "", X: 72, Y: 20, CX: 141, CY: 30, Style: 0x50210003},
			{ID: 1078, Clase: "Static", Texto: "Sub-Algorithmus:", X: 7, Y: 38, CX: 64, CY: 8, Style: 0x50020000},
			{ID: 1013, Clase: "ComboBox", Texto: "", X: 72, Y: 35, CX: 141, CY: 30, Style: 0x50210003},
			{ID: 1079, Clase: "Static", Texto: "Bitbreite:", X: 7, Y: 54, CX: 57, CY: 8, Style: 0x50020000},
			{ID: 1015, Clase: "ComboBox", Texto: "", X: 72, Y: 50, CX: 141, CY: 30, Style: 0x50210003},
			{ID: 1021, Clase: "Button", Texto: "Float", X: 7, Y: 66, CX: 32, CY: 10, Style: 0x50010006},
			{ID: 65535, Clase: "Static", Texto: "Alle Textfelder:Wort1, Wort2, Mehr*, *Teil*", X: 7, Y: 122, CX: 206, CY: 20, Style: 0x50020000},
			{ID: 1082, Clase: "Edit", Texto: "", X: 273, Y: 15, CX: 175, CY: 12, Style: 0x50810080},
			{ID: 1008, Clase: "Button", Texto: "...", X: 450, Y: 15, CX: 18, CY: 12, Style: 0x50010040},
			{ID: 1023, Clase: "Edit", Texto: "", X: 273, Y: 56, CX: 175, CY: 12, Style: 0x50810080},
			{ID: 1011, Clase: "Button", Texto: "...", X: 450, Y: 56, CX: 18, CY: 12, Style: 0x50010040},
			{ID: 1071, Clase: "Edit", Texto: "", X: 273, Y: 119, CX: 175, CY: 12, Style: 0x50810080},
			{ID: 1018, Clase: "Button", Texto: "...", X: 450, Y: 119, CX: 18, CY: 12, Style: 0x50010040},
			{ID: 65535, Clase: "Static", Texto: "He&rsteller:", X: 221, Y: 19, CX: 47, CY: 8, Style: 0x50020000},
			{ID: 65535, Clase: "Static", Texto: "&Baureihe:", X: 221, Y: 33, CX: 52, CY: 8, Style: 0x50020000},
			{ID: 1130, Clase: "Static", Texto: "S&tgnr.Her.:", X: 221, Y: 45, CX: 45, CY: 8, Style: 0x50020100},
			{ID: 1145, Clase: "Static", Texto: "St&gnr.Stg.:", X: 221, Y: 58, CX: 45, CY: 8, Style: 0x50020100},
			{ID: 65535, Clase: "Static", Texto: "Hersteller:", X: 221, Y: 94, CX: 44, CY: 8, Style: 0x50020000},
			{ID: 65535, Clase: "Static", Texto: "Abgasnorm:", X: 221, Y: 136, CX: 42, CY: 8, Style: 0x50020000},
			{ID: 65535, Clase: "Static", Texto: "Getriebe:", X: 221, Y: 149, CX: 45, CY: 8, Style: 0x50020000},
			{ID: 65535, Clase: "Static", Texto: "Motor:", X: 221, Y: 82, CX: 65, CY: 8, Style: 0x50020000},
			{ID: 1, Clase: "Button", Texto: "&OK", X: 7, Y: 145, CX: 50, CY: 14, Style: 0x50010001},
		},
	},
	"zeiger": {
		DialogID: "zeiger", ResID: 30776,
		TituloDE: "Kennfelder aus Zeiger-Tabellen erzeugen", TituloEN: "Kennfelder aus Zeiger-Tabellen erzeugen",
		WidthDLU: 659, HeightDLU: 231, Fuente: "Tahoma", FuentePt: 8,
		Estilo: 0x80C800C8, ExEstilo: 0x00000400, TotalOrig: 43,
		Controles: []RecursoControl{
			{ID: 1013, Clase: "ComboBox", Texto: "", X: 92, Y: 7, CX: 228, CY: 30, Style: 0x50210003},
			{ID: 65535, Clase: "Static", Texto: "Anzahl:", X: 7, Y: 40, CX: 25, CY: 8, Style: 0x50020000},
			{ID: 1014, Clase: "ComboBox", Texto: "", X: 92, Y: 117, CX: 79, CY: 30, Style: 0x50210003},
			{ID: 1009, Clase: "Edit", Texto: "", X: 174, Y: 117, CX: 44, CY: 14, Style: 0x50810080},
			{ID: 1010, Clase: "Edit", Texto: "", X: 223, Y: 117, CX: 44, CY: 14, Style: 0x50810080},
			{ID: 65535, Clase: "Button", Texto: "Datenquellen:", X: 7, Y: 99, CX: 313, CY: 105, Style: 0x50000007},
			{ID: 65535, Clase: "Static", Texto: "Ab Adresse", X: 174, Y: 107, CX: 38, CY: 8, Style: 0x50020000},
			{ID: 65535, Clase: "Static", Texto: "-Offset", X: 223, Y: 107, CX: 38, CY: 8, Style: 0x50020000},
			{ID: 1109, Clase: "ComboBox", Texto: "", X: 92, Y: 164, CX: 79, CY: 30, Style: 0x50210003},
			{ID: 1025, Clase: "Edit", Texto: "", X: 174, Y: 164, CX: 44, CY: 14, Style: 0x50810080},
			{ID: 1026, Clase: "Edit", Texto: "", X: 223, Y: 164, CX: 44, CY: 14, Style: 0x50810080},
			{ID: 1027, Clase: "Edit", Texto: "", X: 271, Y: 164, CX: 44, CY: 14, Style: 0x50810080},
			{ID: 65535, Clase: "Static", Texto: "Adressen Y-Achsen:", X: 18, Y: 184, CX: 70, CY: 8, Style: 0x50020000},
			{ID: 1110, Clase: "ComboBox", Texto: "", X: 92, Y: 181, CX: 79, CY: 30, Style: 0x50210003},
			{ID: 1029, Clase: "Edit", Texto: "", X: 174, Y: 181, CX: 44, CY: 14, Style: 0x50810080},
			{ID: 1030, Clase: "Edit", Texto: "", X: 223, Y: 181, CX: 44, CY: 14, Style: 0x50810080},
			{ID: 1031, Clase: "Edit", Texto: "", X: 271, Y: 181, CX: 44, CY: 14, Style: 0x50810080},
			{ID: 65535, Clase: "Static", Texto: "Preview:", X: 332, Y: 7, CX: 29, CY: 8, Style: 0x50020000},
			{ID: 65535, Clase: "Static", Texto: "Zielordner:", X: 7, Y: 24, CX: 36, CY: 8, Style: 0x50020000},
		},
	},
	"real-mapa2d": {
		DialogID: "real-mapa2d", ResID: 1014,
		TituloDE: "Ansicht::2d", TituloEN: "Ansicht::2d",
		WidthDLU: 399, HeightDLU: 258, Fuente: "Tahoma", FuentePt: 8,
		Estilo: 0x80C800C0, ExEstilo: 0x00000000, TotalOrig: 18,
		Controles: []RecursoControl{
			{ID: 1021, Clase: "Button", Texto: "&Schnelle Tooltipps", X: 225, Y: 18, CX: 74, CY: 10, Style: 0x50010003},
			{ID: 1031, Clase: "Button", Texto: "&Punkte bei Zeilenumbruch nicht verbinden [Alt+.]", X: 14, Y: 71, CX: 344, CY: 10, Style: 0x50010003},
			{ID: 1017, Clase: "Button", Texto: "&Zeilenmarker anzeigen", X: 14, Y: 215, CX: 211, CY: 10, Style: 0x50010003},
			{ID: 1024, Clase: "Button", Texto: "Durch Klicken+Ziehen bearbeiten", X: 14, Y: 89, CX: 199, CY: 10, Style: 0x50010003},
		},
	},
	"real-mapa3d": {
		DialogID: "real-mapa3d", ResID: 1015,
		TituloDE: "Ansicht::3d", TituloEN: "Ansicht::3d",
		WidthDLU: 399, HeightDLU: 258, Fuente: "Tahoma", FuentePt: 8,
		Estilo: 0x80C800C0, ExEstilo: 0x00000000, TotalOrig: 18,
		Controles: []RecursoControl{
		},
	},
	"valores": {
		DialogID: "valores", ResID: 132,
		TituloDE: "Kennfeld", TituloEN: "Kennfeld",
		WidthDLU: 231, HeightDLU: 281, Fuente: "Tahoma", FuentePt: 8,
		Estilo: 0x80C800C0, ExEstilo: 0x00000000, TotalOrig: 71,
		Controles: []RecursoControl{
			{ID: 65535, Clase: "Static", Texto: "Name:", X: 7, Y: 9, CX: 45, CY: 9, Style: 0x50020000},
			{ID: 1008, Clase: "Edit", Texto: "", X: 76, Y: 22, CX: 135, CY: 12, Style: 0x50810080},
			{ID: 65535, Clase: "Static", Texto: "Einheit:", X: 7, Y: 40, CX: 45, CY: 9, Style: 0x50020000},
			{ID: 1045, Clase: "Edit", Texto: "", X: 76, Y: 37, CX: 38, CY: 12, Style: 0x50810080},
			{ID: 1059, Clase: "Button", Texto: ">", X: 114, Y: 37, CX: 13, CY: 12, Style: 0x50008000},
		},
	},
}
