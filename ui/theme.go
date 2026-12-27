package ui

import "image/color"

// ControlState representa los 5 estados visuales de un control interactivo.
type ControlState int

const (
	StateNormal ControlState = iota
	StateHover
	StateFocus
	StatePressed
	StateDisabled
)

// Theme concentra los tokens de color y metricas medidos directamente de las
// capturas reales de WinOLS 5.87 (ui\REFERENCIAS\5.87\principal.png y 28 RT_DIALOG).
type Theme struct {
	BgCanvas      color.RGBA
	BgChrome      color.RGBA
	BgSurface     color.RGBA
	BgHeader      color.RGBA
	BgInput       color.RGBA
	BorderSubtle  color.RGBA
	BorderStrong  color.RGBA
	AccentSelect  color.RGBA
	AccentActive  color.RGBA
	AccentHover   color.RGBA
	AccentFocus   color.RGBA
	TextPrimary   color.RGBA
	TextSecondary color.RGBA
	TextMuted     color.RGBA
	TextDisabled  color.RGBA
	SemOK         color.RGBA
	SemWarn       color.RGBA
	SemError      color.RGBA
	HeatLow       color.RGBA
	HeatMid       color.RGBA
	HeatHigh      color.RGBA

	TitleBarH  int
	MenuBarH   int
	ToolBarH   int
	TabBarH    int
	StatusBarH int
	SidebarW   int
	PadXS      int
	PadSM      int
	PadMD      int
	PadLG      int
}

func rgb(r, g, b uint8) color.RGBA {
	return color.RGBA{R: r, G: g, B: b, A: 255}
}

// DefaultTheme devuelve la paleta oscura real medida en ui\REFERENCIAS\5.87\principal.png.
func DefaultTheme() Theme {
	return Theme{
		BgCanvas:      rgb(0x2D, 0x2D, 0x30), // MDIClient y fondo principal medido (#2D2D30)
		BgChrome:      rgb(0x2D, 0x2D, 0x30), // MenuBar, Toolbars y StatusBar (#2D2D30)
		BgSurface:     rgb(0x29, 0x29, 0x2B), // Panel lateral Seleccion de mapas (#29292B)
		BgHeader:      rgb(0x36, 0x36, 0x3A), // Botones y cabeceras (#36363A)
		BgInput:       rgb(0x00, 0x00, 0x00), // SysListView32 y campos de entrada (#000000)
		BorderSubtle:  rgb(0x46, 0x46, 0x4B), // Separadores sutiles (#46464B)
		BorderStrong:  rgb(0x54, 0x54, 0x54), // Bordes de controles y barras (#545454)
		AccentSelect:  rgb(0x2D, 0x76, 0xB6), // Resaltado de menu medido (#2D76B6)
		AccentActive:  rgb(0x2D, 0x76, 0xB6),
		AccentHover:   rgb(0x3A, 0x86, 0xC8),
		AccentFocus:   rgb(0x58, 0xA6, 0xFF),
		TextPrimary:   rgb(0xF1, 0xF1, 0xF1), // Texto de menu/control medido (#F1F1F1)
		TextSecondary: rgb(0xB4, 0xB4, 0xB4), // Texto secundario medido (#B4B4B4)
		TextMuted:     rgb(0x78, 0x78, 0x78), // Etiquetas tenues (#787878)
		TextDisabled:  rgb(0x68, 0x68, 0x68), // Controles deshabilitados (#686868)
		SemOK:         rgb(0x3F, 0xB9, 0x50),
		SemWarn:       rgb(0xD2, 0x99, 0x22),
		SemError:      rgb(0xF8, 0x51, 0x49),
		HeatLow:       rgb(0x00, 0x00, 0xC8),
		HeatMid:       rgb(0x16, 0xA3, 0x4A),
		HeatHigh:      rgb(0xDC, 0x26, 0x26),

		TitleBarH:  0,
		MenuBarH:   26,
		ToolBarH:   26,
		TabBarH:    24,
		StatusBarH: 20,
		SidebarW:   246,
		PadXS:      4,
		PadSM:      8,
		PadMD:      12,
		PadLG:      16,
	}
}

// ClassicDialogTheme devuelve la paleta Win32 real medida en las 28 capturas RT_DIALOG
// de WinOLS 5.87 (ui\REFERENCIAS\5.87\*.png: fondo #F0F0F0, inputs #FFFFFF, bordes #A0A0A0).
func ClassicDialogTheme() Theme {
	return Theme{
		BgCanvas:      rgb(0xF0, 0xF0, 0xF0),
		BgChrome:      rgb(0xF0, 0xF0, 0xF0),
		BgSurface:     rgb(0xF0, 0xF0, 0xF0),
		BgHeader:      rgb(0xE8, 0xE8, 0xE8),
		BgInput:       rgb(0xFF, 0xFF, 0xFF),
		BorderSubtle:  rgb(0xD5, 0xD5, 0xD5),
		BorderStrong:  rgb(0xA0, 0xA0, 0xA0),
		AccentSelect:  rgb(0x00, 0x78, 0xD7),
		AccentActive:  rgb(0xE1, 0xE1, 0xE1),
		AccentHover:   rgb(0xE5, 0xF1, 0xFB),
		AccentFocus:   rgb(0x00, 0x78, 0xD7),
		TextPrimary:   rgb(0x00, 0x00, 0x00),
		TextSecondary: rgb(0x20, 0x20, 0x20),
		TextMuted:     rgb(0x74, 0x74, 0x74),
		TextDisabled:  rgb(0xA0, 0xA0, 0xA0),
		SemOK:         rgb(0x10, 0x7C, 0x10),
		SemWarn:       rgb(0x9D, 0x5D, 0x00),
		SemError:      rgb(0xC4, 0x2B, 0x1C),
		HeatLow:       rgb(0x00, 0x00, 0xC8),
		HeatMid:       rgb(0x16, 0xA3, 0x4A),
		HeatHigh:      rgb(0xDC, 0x26, 0x26),

		TitleBarH:  0,
		MenuBarH:   0,
		ToolBarH:   0,
		TabBarH:    0,
		StatusBarH: 0,
		SidebarW:   0,
		PadXS:      4,
		PadSM:      8,
		PadMD:      12,
		PadLG:      16,
	}
}

// Shortcut define un atajo de teclado de la interfaz.
type Shortcut struct {
	Keys   string
	Action string
	Dialog string
}

// DefaultShortcuts devuelve la tabla de atajos de binols.
func DefaultShortcuts() []Shortcut {
	return []Shortcut{
		{Keys: "F1", Action: "Ayuda y tabla de atajos", Dialog: "atajos"},
		{Keys: "F5", Action: "Verificar calibracion (round-trip y limites)", Dialog: "tecla-f5-verificar"},
		{Keys: "Ctrl+S", Action: "Guardar binario con copia .bak", Dialog: "tecla-ctrl-s-guardar"},
		{Keys: "Ctrl+F", Action: "Buscar caracteristicas full-text", Dialog: "buscar"},
		{Keys: "Ctrl+H", Action: "Volcado hexadecimal (Hexdump)", Dialog: "hexdump"},
		{Keys: "Ctrl+K", Action: "Checksum y escaneo local", Dialog: "checksum"},
		{Keys: "Shift+Q", Action: "QuickFix (correcciones propuestas)", Dialog: "quickfix"},
		{Keys: "Ctrl+2", Action: "Vista Mapa 2D (tabla + calor)", Dialog: "real-mapa2d"},
		{Keys: "Ctrl+3", Action: "Vista Mapa 3D (superficie)", Dialog: "real-mapa3d"},
		{Keys: "Ctrl+E", Action: "Motor de emisiones (DPF / EGR)", Dialog: "emisiones"},
		{Keys: "Ctrl+Shift+S", Action: "Shadow data (cambios sin mapa)", Dialog: "shadow"},
		{Keys: "Esc", Action: "Cerrar dialogo o limpiar filtro", Dialog: ""},
	}
}
