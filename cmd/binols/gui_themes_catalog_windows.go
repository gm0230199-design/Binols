//go:build windows

// Complete GUI theme & appearance engine for Binols 7.2.2:
//   - 18 curated dark themes from GitHub, VS Code, Neovim, Hyprland, and Niri
//     (default: Omarchy Matte Black)
//   - Surface styles ("matte", "glass", "tonal"), corner geometry ("sharp", "standard", "pill"),
//     icon harmony ("mono" vs "color"), and 4 scientific 2D/3D heatmap palettes
//     ("classic", "viridis", "plasma", "mono")
//   - Persisted in %LOCALAPPDATA%\binols\ui_config.json (with theme.cfg fallback)
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

type guiTheme struct {
	ID         string
	Name       string
	Style      string // "matte" | "glass" | "tonal"
	Radius     int32  // radio de esquinas (0..2=sharp, 6=std, 10=pill)
	MonoIcons  bool   // armonizar iconos de toolbar con la paleta del tema
	Win11Round uint32 // DWMWA_WINDOW_CORNER_PREFERENCE: 1=DONOTROUND, 2=ROUND
	Bg         rgbColor
	Panel      rgbColor
	Surface    rgbColor
	Border     rgbColor
	Text       rgbColor
	Muted      rgbColor
	Accent     rgbColor
}

func (t guiTheme) GridLine() rgbColor { return blendRGB(t.Bg, t.Border, 0.55) }
func (t guiTheme) Success() rgbColor  { return blendRGB(rgbColor{0x22, 0xC5, 0x5E}, t.Accent, 0.14) }
func (t guiTheme) Warning() rgbColor  { return blendRGB(rgbColor{0xF5, 0x9E, 0x0B}, t.Accent, 0.14) }
func (t guiTheme) Danger() rgbColor   { return blendRGB(rgbColor{0xEF, 0x44, 0x44}, t.Accent, 0.10) }

// ViewColorConfig almacena tokens granulares de color por vista (persistibles en ui_config.json y .btheme).
type ViewColorConfig struct {
	Enabled     bool      `json:"enabled,omitempty"`
	MapBands    [5]string `json:"map_bands,omitempty"`    // 5 bandas térmicas de mapa 2D/3D
	CurveColors [8]string `json:"curve_colors,omitempty"` // 8 colores de curvas en Gráfica 2D HD
	DiffPos     string    `json:"diff_pos,omitempty"`     // Incremento (+)
	DiffNeg     string    `json:"diff_neg,omitempty"`     // Reducción (-)
	AxisText    string    `json:"axis_text,omitempty"`    // Etiquetas de ejes X/Y
	HexAddr     string    `json:"hex_addr,omitempty"`     // Direcciones Hexdump
	HexMod      string    `json:"hex_mod,omitempty"`      // Bytes modificados Hexdump
	HexSel      string    `json:"hex_sel,omitempty"`      // Selección Hexdump
}

func defaultViewColorConfig() ViewColorConfig {
	return ViewColorConfig{
		Enabled: false,
		MapBands: [5]string{
			"#172F57", "#0C5C7A", "#157347", "#C26A10", "#C42B2B",
		},
		CurveColors: [8]string{
			"#38BDF8", "#22C55E", "#F59E0B", "#A78BFA",
			"#F43F5E", "#14B8A6", "#FB923C", "#E879F9",
		},
		DiffPos:  "#22C55E",
		DiffNeg:  "#EF4444",
		AxisText: "#BAE6FD",
		HexAddr:  "#7DD3FC",
		HexMod:   "#F59E0B",
		HexSel:   "#38BDF8",
	}
}

func effectiveMapBands() [5]rgbColor {
	def := defaultViewColorConfig()
	var out [5]rgbColor
	for i := 0; i < 5; i++ {
		fb, _ := parseRGBHex(def.MapBands[i], rgbColor{0x38, 0xBD, 0xF8})
		if activeUIConfig.ViewColors.Enabled && strings.TrimSpace(activeUIConfig.ViewColors.MapBands[i]) != "" {
			c, _ := parseRGBHex(activeUIConfig.ViewColors.MapBands[i], fb)
			out[i] = c
		} else {
			out[i] = fb
		}
	}
	return out
}

func effectiveCurveColor(idx int) rgbColor {
	def := defaultViewColorConfig()
	i := idx % 8
	if i < 0 {
		i += 8
	}
	fb, _ := parseRGBHex(def.CurveColors[i], rgbColor{0x38, 0xBD, 0xF8})
	if activeUIConfig.ViewColors.Enabled && strings.TrimSpace(activeUIConfig.ViewColors.CurveColors[i]) != "" {
		c, _ := parseRGBHex(activeUIConfig.ViewColors.CurveColors[i], fb)
		return c
	}
	return fb
}

func effectiveDiffPosColor() rgbColor {
	fb := rgbColor{0x22, 0xC5, 0x5E}
	if activeUIConfig.ViewColors.Enabled && strings.TrimSpace(activeUIConfig.ViewColors.DiffPos) != "" {
		c, _ := parseRGBHex(activeUIConfig.ViewColors.DiffPos, fb)
		return c
	}
	return fb
}

func effectiveDiffNegColor() rgbColor {
	fb := rgbColor{0xEF, 0x44, 0x44}
	if activeUIConfig.ViewColors.Enabled && strings.TrimSpace(activeUIConfig.ViewColors.DiffNeg) != "" {
		c, _ := parseRGBHex(activeUIConfig.ViewColors.DiffNeg, fb)
		return c
	}
	return fb
}

func effectiveAxisTextColor(fallback rgbColor) rgbColor {
	if activeUIConfig.ViewColors.Enabled && strings.TrimSpace(activeUIConfig.ViewColors.AxisText) != "" {
		c, _ := parseRGBHex(activeUIConfig.ViewColors.AxisText, fallback)
		return c
	}
	return fallback
}

func effectiveHexAddrColor(fallback rgbColor) rgbColor {
	if activeUIConfig.ViewColors.Enabled && strings.TrimSpace(activeUIConfig.ViewColors.HexAddr) != "" {
		c, _ := parseRGBHex(activeUIConfig.ViewColors.HexAddr, fallback)
		return c
	}
	return fallback
}

func effectiveHexModColor() rgbColor {
	fb := rgbColor{0xF5, 0x9E, 0x0B}
	if activeUIConfig.ViewColors.Enabled && strings.TrimSpace(activeUIConfig.ViewColors.HexMod) != "" {
		c, _ := parseRGBHex(activeUIConfig.ViewColors.HexMod, fb)
		return c
	}
	return fb
}

func effectiveHexSelColor(fallback rgbColor) rgbColor {
	if activeUIConfig.ViewColors.Enabled && strings.TrimSpace(activeUIConfig.ViewColors.HexSel) != "" {
		c, _ := parseRGBHex(activeUIConfig.ViewColors.HexSel, fallback)
		return c
	}
	return fallback
}

type uiConfig struct {
	ThemeID        string          `json:"theme_id"`
	SurfaceStyle   string          `json:"surface_style"`              // "auto" | "matte" | "glass" | "tonal"
	CornerMode     string          `json:"corner_mode"`                // "auto" | "sharp" | "standard" | "pill"
	IconMode       string          `json:"icon_mode"`                  // "auto" | "mono" | "color"
	BackdropMode   string          `json:"backdrop_mode"`              // "off" | "blur" | "acrylic" | "mica"
	OpacityPct           int             `json:"opacity_pct"`                      // 75..100 (100 = opaco)
	TextScalePct         int             `json:"text_scale_pct,omitempty"`         // 0 = Auto (DPI) | 85..225 (%)
	AutoDetectMapsOnOpen     bool            `json:"auto_detect_maps_on_open"`         // false por defecto (opcional)
	ShowProjPropsOnImport    bool            `json:"show_proj_props_on_import"`        // K14: popup Propiedades + Catálogo al importar .bin
	ShowProjPropsOnImportSet bool            `json:"show_proj_props_on_import_set,omitempty"`
	ProjectsDir              string          `json:"projects_dir,omitempty"`           // K14: carpeta biblioteca .bproj
	HexNoPadZeros            bool            `json:"hex_no_pad_zeros,omitempty"`       // false => ceros a la izquierda ON (00515)
	HexRowDensity        int             `json:"hex_row_density,omitempty"`        // -1=Compacto, 0=Normal, 1=Amplio, 2=Grande
	HeatmapPalette       string          `json:"heatmap_palette,omitempty"`        // "classic" | "viridis" | "plasma" | "mono" | "custom"
	CustomHeatCold [3]uint8        `json:"custom_heat_cold,omitempty"` // RGB frío cuando heatmap_palette="custom"
	CustomHeatMid  [3]uint8        `json:"custom_heat_mid,omitempty"`  // RGB medio cuando heatmap_palette="custom"
	CustomHeatHot  [3]uint8        `json:"custom_heat_hot,omitempty"`  // RGB caliente cuando heatmap_palette="custom"
	WaveStyle2D     string          `json:"wave_style_2d,omitempty"`      // "line" | "area" | "points" | "bars"
	Bg2D3DMode      string          `json:"bg_2d3d_mode,omitempty"`       // "" / "workshop" | "off" | "custom"
	Bg2D3DImagePath string          `json:"bg_2d3d_image_path,omitempty"` // Ruta JPG/PNG personalizada para fondo 2D/3D
	MapCellScalePct int             `json:"map_cell_scale_pct,omitempty"` // 0 / 100 = Normal | 70..140 (%) tamaño celda Tabla 2D
	ViewColors      ViewColorConfig `json:"view_colors,omitempty"`        // Colores granulares por vista (Bloque B)
}

var supportedThemes = []guiTheme{
	{
		ID: "omarchy", Name: "Omarchy Matte Black (Hyprland)", Style: "matte", Radius: 2, MonoIcons: true, Win11Round: 1,
		Bg: rgbColor{0x12, 0x12, 0x12}, Panel: rgbColor{0x18, 0x18, 0x18}, Surface: rgbColor{0x21, 0x21, 0x21},
		Border: rgbColor{0x32, 0x32, 0x32}, Text: rgbColor{0xEA, 0xEA, 0xEA}, Muted: rgbColor{0x96, 0x96, 0x96},
		Accent: rgbColor{0xE6, 0xB4, 0x50},
	},
	{
		ID: "carbon", Name: "Binols Carbon", Style: "glass", Radius: 6, MonoIcons: false, Win11Round: 2,
		Bg: rgbColor{0x11, 0x14, 0x1B}, Panel: rgbColor{0x15, 0x18, 0x20}, Surface: rgbColor{0x1C, 0x21, 0x2C},
		Border: rgbColor{0x2B, 0x32, 0x42}, Text: rgbColor{0xE2, 0xE8, 0xF0}, Muted: rgbColor{0x8E, 0x96, 0xA6},
		Accent: rgbColor{0x38, 0xBD, 0xF8},
	},
	{
		ID: "github_dark", Name: "GitHub Dark Default", Style: "matte", Radius: 6, MonoIcons: false, Win11Round: 2,
		Bg: rgbColor{0x0D, 0x11, 0x17}, Panel: rgbColor{0x16, 0x1B, 0x22}, Surface: rgbColor{0x1F, 0x26, 0x30},
		Border: rgbColor{0x30, 0x36, 0x3D}, Text: rgbColor{0xC9, 0xD1, 0xD9}, Muted: rgbColor{0x8B, 0x94, 0x9E},
		Accent: rgbColor{0x58, 0xA6, 0xFF},
	},
	{
		ID: "vesper", Name: "Vesper", Style: "matte", Radius: 2, MonoIcons: true, Win11Round: 1,
		Bg: rgbColor{0x10, 0x10, 0x10}, Panel: rgbColor{0x16, 0x16, 0x16}, Surface: rgbColor{0x1E, 0x1E, 0x1E},
		Border: rgbColor{0x2E, 0x2E, 0x2E}, Text: rgbColor{0xF5, 0xF5, 0xF5}, Muted: rgbColor{0x9A, 0x9A, 0x9A},
		Accent: rgbColor{0xFF, 0xC7, 0x99},
	},
	{
		ID: "catppuccin", Name: "Catppuccin Mocha", Style: "tonal", Radius: 9, MonoIcons: false, Win11Round: 2,
		Bg: rgbColor{0x1E, 0x1E, 0x2E}, Panel: rgbColor{0x18, 0x18, 0x25}, Surface: rgbColor{0x26, 0x26, 0x3A},
		Border: rgbColor{0x38, 0x3A, 0x52}, Text: rgbColor{0xCD, 0xD6, 0xF4}, Muted: rgbColor{0x93, 0x99, 0xB2},
		Accent: rgbColor{0x89, 0xB4, 0xFA},
	},
	{
		ID: "tokyo_night", Name: "Tokyo Night", Style: "glass", Radius: 7, MonoIcons: false, Win11Round: 2,
		Bg: rgbColor{0x1A, 0x1B, 0x26}, Panel: rgbColor{0x16, 0x16, 0x1E}, Surface: rgbColor{0x24, 0x28, 0x3B},
		Border: rgbColor{0x34, 0x3A, 0x54}, Text: rgbColor{0xC0, 0xCA, 0xF5}, Muted: rgbColor{0x78, 0x7C, 0x99},
		Accent: rgbColor{0x7A, 0xA2, 0xF7},
	},
	{
		ID: "dracula", Name: "Dracula", Style: "glass", Radius: 7, MonoIcons: false, Win11Round: 2,
		Bg: rgbColor{0x28, 0x2A, 0x36}, Panel: rgbColor{0x21, 0x22, 0x2C}, Surface: rgbColor{0x34, 0x37, 0x46},
		Border: rgbColor{0x44, 0x47, 0x5A}, Text: rgbColor{0xF8, 0xF8, 0xF2}, Muted: rgbColor{0x8A, 0x97, 0xC2},
		Accent: rgbColor{0xBD, 0x93, 0xF9},
	},
	{
		ID: "onedark", Name: "One Dark Pro", Style: "matte", Radius: 5, MonoIcons: false, Win11Round: 2,
		Bg: rgbColor{0x1E, 0x22, 0x27}, Panel: rgbColor{0x23, 0x27, 0x2E}, Surface: rgbColor{0x28, 0x2C, 0x34},
		Border: rgbColor{0x3B, 0x40, 0x48}, Text: rgbColor{0xAB, 0xB2, 0xBF}, Muted: rgbColor{0x7F, 0x84, 0x8E},
		Accent: rgbColor{0x61, 0xAF, 0xEF},
	},
	{
		ID: "nord", Name: "Nord", Style: "tonal", Radius: 6, MonoIcons: false, Win11Round: 2,
		Bg: rgbColor{0x2E, 0x34, 0x40}, Panel: rgbColor{0x27, 0x2C, 0x36}, Surface: rgbColor{0x3B, 0x42, 0x52},
		Border: rgbColor{0x4C, 0x56, 0x6A}, Text: rgbColor{0xEC, 0xEF, 0xF4}, Muted: rgbColor{0xA5, 0xB1, 0xC2},
		Accent: rgbColor{0x88, 0xC0, 0xD0},
	},
	{
		ID: "gruvbox", Name: "Gruvbox Dark", Style: "matte", Radius: 3, MonoIcons: false, Win11Round: 1,
		Bg: rgbColor{0x1D, 0x20, 0x21}, Panel: rgbColor{0x28, 0x28, 0x28}, Surface: rgbColor{0x32, 0x30, 0x2F},
		Border: rgbColor{0x50, 0x49, 0x45}, Text: rgbColor{0xEB, 0xDB, 0xB2}, Muted: rgbColor{0xA8, 0x99, 0x84},
		Accent: rgbColor{0xFA, 0xBD, 0x2F},
	},
	{
		ID: "rose_pine", Name: "Rosé Pine", Style: "tonal", Radius: 9, MonoIcons: false, Win11Round: 2,
		Bg: rgbColor{0x19, 0x17, 0x24}, Panel: rgbColor{0x1F, 0x1D, 0x2E}, Surface: rgbColor{0x26, 0x23, 0x3A},
		Border: rgbColor{0x40, 0x3D, 0x52}, Text: rgbColor{0xE0, 0xDE, 0xF4}, Muted: rgbColor{0x90, 0x8C, 0xAA},
		Accent: rgbColor{0x9C, 0xCF, 0xD8},
	},
	{
		ID: "kanagawa", Name: "Kanagawa", Style: "tonal", Radius: 5, MonoIcons: false, Win11Round: 2,
		Bg: rgbColor{0x16, 0x16, 0x1D}, Panel: rgbColor{0x1F, 0x1F, 0x28}, Surface: rgbColor{0x2A, 0x2A, 0x37},
		Border: rgbColor{0x36, 0x36, 0x46}, Text: rgbColor{0xDC, 0xD7, 0xBA}, Muted: rgbColor{0x9E, 0x9B, 0x93},
		Accent: rgbColor{0x7E, 0x9C, 0xD8},
	},
	{
		ID: "everforest", Name: "Everforest Dark", Style: "tonal", Radius: 6, MonoIcons: false, Win11Round: 2,
		Bg: rgbColor{0x27, 0x2E, 0x33}, Panel: rgbColor{0x2D, 0x35, 0x3B}, Surface: rgbColor{0x34, 0x3F, 0x44},
		Border: rgbColor{0x47, 0x52, 0x58}, Text: rgbColor{0xD3, 0xC6, 0xAA}, Muted: rgbColor{0x9D, 0xA9, 0xA0},
		Accent: rgbColor{0xA7, 0xC0, 0x80},
	},
	{
		ID: "ayu_dark", Name: "Ayu Dark", Style: "matte", Radius: 4, MonoIcons: false, Win11Round: 2,
		Bg: rgbColor{0x0F, 0x14, 0x19}, Panel: rgbColor{0x13, 0x19, 0x20}, Surface: rgbColor{0x19, 0x21, 0x2B},
		Border: rgbColor{0x2B, 0x35, 0x42}, Text: rgbColor{0xBF, 0xCA, 0xC2}, Muted: rgbColor{0x7A, 0x86, 0x92},
		Accent: rgbColor{0xFF, 0xCC, 0x66},
	},
	{
		ID: "oxo_carbon", Name: "Oxo Carbon (HyDE)", Style: "matte", Radius: 0, MonoIcons: true, Win11Round: 1,
		Bg: rgbColor{0x16, 0x16, 0x16}, Panel: rgbColor{0x1D, 0x1D, 0x1D}, Surface: rgbColor{0x26, 0x26, 0x26},
		Border: rgbColor{0x39, 0x39, 0x39}, Text: rgbColor{0xF2, 0xF4, 0xF8}, Muted: rgbColor{0x9E, 0xA4, 0xB0},
		Accent: rgbColor{0x33, 0xB1, 0xFF},
	},
	{
		ID: "niri_noctalia", Name: "Niri Noctalia", Style: "glass", Radius: 10, MonoIcons: false, Win11Round: 2,
		Bg: rgbColor{0x11, 0x13, 0x1C}, Panel: rgbColor{0x16, 0x19, 0x26}, Surface: rgbColor{0x1E, 0x23, 0x34},
		Border: rgbColor{0x2E, 0x35, 0x4D}, Text: rgbColor{0xE4, 0xE8, 0xF7}, Muted: rgbColor{0x8F, 0x98, 0xB8},
		Accent: rgbColor{0xA7, 0x8B, 0xFA},
	},
	{
		ID: "dank_m3", Name: "DankMaterial 3 (Niri/Hypr)", Style: "tonal", Radius: 10, MonoIcons: false, Win11Round: 2,
		Bg: rgbColor{0x14, 0x12, 0x18}, Panel: rgbColor{0x1D, 0x1B, 0x20}, Surface: rgbColor{0x26, 0x23, 0x2B},
		Border: rgbColor{0x3B, 0x37, 0x45}, Text: rgbColor{0xE6, 0xE0, 0xE9}, Muted: rgbColor{0xA3, 0x9B, 0xAD},
		Accent: rgbColor{0xD0, 0xBC, 0xFF},
	},
	{
		ID: "hyde_decay", Name: "HyDE Decay Green", Style: "glass", Radius: 8, MonoIcons: false, Win11Round: 2,
		Bg: rgbColor{0x0D, 0x0F, 0x18}, Panel: rgbColor{0x13, 0x16, 0x20}, Surface: rgbColor{0x1B, 0x1F, 0x2D},
		Border: rgbColor{0x2A, 0x31, 0x44}, Text: rgbColor{0xA5, 0xB6, 0xCF}, Muted: rgbColor{0x73, 0x82, 0x99},
		Accent: rgbColor{0x90, 0xCE, 0xAA},
	},
}

var (
	activeThemeID    = "omarchy"
	customUserThemes []guiTheme
	activeUIConfig   = uiConfig{
		ThemeID:        "omarchy",
		SurfaceStyle:   "auto",
		CornerMode:     "auto",
		IconMode:       "auto",
		BackdropMode:   "off",
		OpacityPct:     100,
		HeatmapPalette: "classic",
		WaveStyle2D:    "line",
	}
)

func allAvailableThemes() []guiTheme {
	out := make([]guiTheme, 0, len(supportedThemes)+len(customUserThemes))
	out = append(out, supportedThemes...)
	out = append(out, customUserThemes...)
	return out
}

func registerOrUpdateCustomTheme(th guiTheme) {
	for i := range customUserThemes {
		if strings.EqualFold(customUserThemes[i].ID, th.ID) {
			customUserThemes[i] = th
			return
		}
	}
	customUserThemes = append(customUserThemes, th)
}

func effectiveCustomHeatStops() (rgbColor, rgbColor, rgbColor) {
	c := activeUIConfig.CustomHeatCold
	m := activeUIConfig.CustomHeatMid
	h := activeUIConfig.CustomHeatHot
	if c == [3]uint8{0, 0, 0} && m == [3]uint8{0, 0, 0} && h == [3]uint8{0, 0, 0} {
		return rgbColor{0x17, 0x2F, 0x57}, rgbColor{0x15, 0x73, 0x47}, rgbColor{0xC4, 0x2B, 0x2B}
	}
	return rgbColor{c[0], c[1], c[2]}, rgbColor{m[0], m[1], m[2]}, rgbColor{h[0], h[1], h[2]}
}

func loadUserThemesFromDisk() {
	customUserThemes = nil
	dirs := []string{userThemesDir()}
	if local := os.Getenv("LOCALAPPDATA"); local != "" {
		dirs = append(dirs, filepath.Join(local, "binols", "themes"))
	}
	seen := make(map[string]bool)
	for _, d := range dirs {
		entries, err := os.ReadDir(d)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			low := strings.ToLower(e.Name())
			if !strings.HasSuffix(low, ".btheme") && !strings.HasSuffix(low, ".rx14theme") {
				continue
			}
			raw, errR := os.ReadFile(filepath.Join(d, e.Name()))
			if errR != nil {
				continue
			}
			_, gt, errP := ParsearArchivoTemaPortable(raw)
			if errP == nil && gt.ID != "" && !seen[gt.ID] {
				seen[gt.ID] = true
				customUserThemes = append(customUserThemes, gt)
			}
		}
	}
}

func themeConfigPath() string {
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		return "theme.cfg"
	}
	return filepath.Join(base, "binols", "theme.cfg")
}

func uiConfigPath() string {
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		return "ui_config.json"
	}
	return filepath.Join(base, "binols", "ui_config.json")
}

func currentTheme() guiTheme {
	th := supportedThemes[0]
	found := false
	for _, cand := range supportedThemes {
		if cand.ID == activeThemeID {
			th = cand
			found = true
			break
		}
	}
	if !found {
		for _, cand := range customUserThemes {
			if cand.ID == activeThemeID {
				th = cand
				break
			}
		}
	}
	// Aplicar overrides de apariencia configurados por el usuario
	switch activeUIConfig.SurfaceStyle {
	case "matte", "glass", "tonal":
		th.Style = activeUIConfig.SurfaceStyle
	}
	switch activeUIConfig.CornerMode {
	case "sharp":
		th.Radius = 2
		th.Win11Round = 1
	case "standard":
		th.Radius = 6
		th.Win11Round = 2
	case "pill":
		th.Radius = 10
		th.Win11Round = 2
	}
	switch activeUIConfig.IconMode {
	case "mono":
		th.MonoIcons = true
	case "color":
		th.MonoIcons = false
	}
	return th
}

func loadActiveTheme() {
	loadUserThemesFromDisk()
	// 1. Intentar ui_config.json completo primero
	for _, p := range []string{uiConfigPath(), "ui_config.json"} {
		if b, err := os.ReadFile(p); err == nil {
			var cfg uiConfig
			if json.Unmarshal(b, &cfg) == nil {
				applyLoadedUIConfig(cfg)
				return
			}
		}
	}
	// 2. Compatibilidad hacia atrás con theme.cfg
	for _, p := range []string{themeConfigPath(), "theme.cfg"} {
		if b, err := os.ReadFile(p); err == nil {
			id := strings.ToLower(strings.TrimSpace(string(b)))
			for _, th := range supportedThemes {
				if th.ID == id {
					activeThemeID = id
					activeUIConfig.ThemeID = id
					return
				}
			}
		}
	}
}

func applyLoadedUIConfig(cfg uiConfig) {
	for _, th := range allAvailableThemes() {
		if th.ID == strings.ToLower(strings.TrimSpace(cfg.ThemeID)) || th.ID == strings.TrimSpace(cfg.ThemeID) {
			activeThemeID = th.ID
			activeUIConfig.ThemeID = th.ID
			break
		}
	}
	switch cfg.SurfaceStyle {
	case "auto", "matte", "glass", "tonal":
		activeUIConfig.SurfaceStyle = cfg.SurfaceStyle
	}
	switch cfg.CornerMode {
	case "auto", "sharp", "standard", "pill":
		activeUIConfig.CornerMode = cfg.CornerMode
	}
	switch cfg.IconMode {
	case "auto", "mono", "color":
		activeUIConfig.IconMode = cfg.IconMode
	}
	switch cfg.BackdropMode {
	case "off", "blur", "acrylic", "mica":
		activeUIConfig.BackdropMode = cfg.BackdropMode
	}
	if cfg.OpacityPct >= 70 && cfg.OpacityPct <= 100 {
		activeUIConfig.OpacityPct = cfg.OpacityPct
	} else {
		activeUIConfig.OpacityPct = 100
	}
	if activeUIConfig.BackdropMode == "mica" {
		activeUIConfig.OpacityPct = 100
	}
	activeUIConfig.TextScalePct = normalizeTextScalePct(cfg.TextScalePct)
	activeUIConfig.AutoDetectMapsOnOpen = cfg.AutoDetectMapsOnOpen
	if cfg.ShowProjPropsOnImportSet {
		activeUIConfig.ShowProjPropsOnImport = cfg.ShowProjPropsOnImport
		activeUIConfig.ShowProjPropsOnImportSet = true
	} else {
		activeUIConfig.ShowProjPropsOnImport = true
	}
	activeUIConfig.ProjectsDir = cfg.ProjectsDir
	activeUIConfig.HexNoPadZeros = cfg.HexNoPadZeros
	if cfg.HexRowDensity >= -1 && cfg.HexRowDensity <= 2 {
		activeUIConfig.HexRowDensity = cfg.HexRowDensity
	} else {
		activeUIConfig.HexRowDensity = 0
	}
	switch cfg.HeatmapPalette {
	case "classic", "viridis", "plasma", "mono", "custom":
		activeUIConfig.HeatmapPalette = cfg.HeatmapPalette
	default:
		activeUIConfig.HeatmapPalette = "classic"
	}
	activeUIConfig.CustomHeatCold = cfg.CustomHeatCold
	activeUIConfig.CustomHeatMid = cfg.CustomHeatMid
	activeUIConfig.CustomHeatHot = cfg.CustomHeatHot
	switch cfg.WaveStyle2D {
	case "line", "area", "points", "bars":
		activeUIConfig.WaveStyle2D = cfg.WaveStyle2D
	default:
		activeUIConfig.WaveStyle2D = "line"
	}
}

func saveUIConfig() {
	activeUIConfig.ThemeID = activeThemeID
	p := uiConfigPath()
	_ = os.MkdirAll(filepath.Dir(p), 0755)
	if raw, err := json.MarshalIndent(activeUIConfig, "", "  "); err == nil {
		_ = os.WriteFile(p, raw, 0644)
	}
}

func saveActiveTheme(id string) {
	for _, th := range allAvailableThemes() {
		if th.ID == id {
			activeThemeID = id
			activeUIConfig.ThemeID = id
			saveUIConfig()
			return
		}
	}
}

// aplicarConfigVisualEnVivo refresca pinceles GDI, atributos DWM Windows 11 y toda la GUI al instante.
func (g *guiAppState) aplicarConfigVisualEnVivo() {
	saveUIConfig()
	th := currentTheme()
	replaceBrush := func(h *syscall.Handle, c rgbColor) {
		if *h != 0 {
			fnDeleteObject.Call(uintptr(*h))
		}
		b, _, _ := fnCreateSolidBrush.Call(gRGB(c.r, c.g, c.b))
		*h = syscall.Handle(b)
	}
	replaceBrush(&g.brushBg, th.Bg)
	replaceBrush(&g.brushPanel, th.Panel)
	replaceBrush(&g.brushBtn, th.Surface)
	replaceBrush(&g.brushBtnDown, lightenRGB(th.Surface, 0.12))
	replaceBrush(&g.brushAccent, th.Accent)
	replaceBrush(&g.brushBorder, th.Border)
	replaceBrush(&g.brushEditor, darkenRGB(th.Bg, 0.12))
	replaceBrush(&g.brushBlack, darkenRGB(th.Bg, 0.12))

	if g.hwnd != 0 {
		corner := th.Win11Round
		if corner == 0 {
			corner = 2
		}
		fnDwmSetWindowAttribute.Call(uintptr(g.hwnd), 33, uintptr(unsafe.Pointer(&corner)), 4)
		bdCol := uint32(th.Border.r) | (uint32(th.Border.g) << 8) | (uint32(th.Border.b) << 16)
		if th.Style == "glass" {
			bdCol = uint32(th.Accent.r) | (uint32(th.Accent.g) << 8) | (uint32(th.Accent.b) << 16)
		}
		fnDwmSetWindowAttribute.Call(uintptr(g.hwnd), 34, uintptr(unsafe.Pointer(&bdCol)), 4)
		capCol := uint32(th.Panel.r) | (uint32(th.Panel.g) << 8) | (uint32(th.Panel.b) << 16)
		fnDwmSetWindowAttribute.Call(uintptr(g.hwnd), 35, uintptr(unsafe.Pointer(&capCol)), 4)
		g.aplicarEfectoVentanaEnVivo()
		fnRedrawWindow.Call(uintptr(g.hwnd), 0, 0, 0x0001|0x0004|0x0080|0x0100)
	}
	g.actualizarTituloYEstado(fmt.Sprintf("%s [%s · %s %d%%]", th.Name, th.Style, activeUIConfig.BackdropMode, g.opacidadEfectivaPct()))
}

var (
	fnSetWindowCompositionAttribute = u32.NewProc("SetWindowCompositionAttribute")
)

type winAccentPolicy struct {
	AccentState   uint32
	AccentFlags   uint32
	GradientColor uint32
	AnimationID   uint32
}

type winCompAttrData struct {
	Attribute  uint32
	Data       uintptr
	SizeOfData uint32
}

// opacidadEfectivaPct devuelve 100% en Vista 3D (siempre sólida) y en modo Mica
// (en Windows 11 Mica nativo no debe combinarse con WS_EX_LAYERED alpha < 255 porque
// produce sangrado del texto de ventanas traseras sobre la lista de mapas y gráficas).
func (g *guiAppState) opacidadEfectivaPct() int {
	if g != nil && g.tabActiva == 2 {
		return 100
	}
	if activeUIConfig.BackdropMode == "mica" {
		return 100
	}
	op := activeUIConfig.OpacityPct
	if op < 70 || op > 100 {
		return 100
	}
	return op
}

// backdropEfectivo devuelve "off" en la pestaña Vista 3D y el modo elegido en el resto de vistas.
func (g *guiAppState) backdropEfectivo() string {
	if g != nil && g.tabActiva == 2 {
		return "off"
	}
	switch activeUIConfig.BackdropMode {
	case "blur", "acrylic", "mica":
		return activeUIConfig.BackdropMode
	default:
		return "off"
	}
}

// aplicarEfectoVentanaEnVivo aplica desenfoque real (Win11 DWM Backdrop + Acrylic/Blur)
// y opacidad de ventana (WS_EX_LAYERED), desactivándolos automáticamente en Vista 3D.
func (g *guiAppState) aplicarEfectoVentanaEnVivo() {
	if g == nil || g.hwnd == 0 {
		return
	}
	th := currentTheme()
	mode := g.backdropEfectivo()
	opPct := g.opacidadEfectivaPct()

	// 1) Windows 11 DWMWA_SYSTEMBACKDROP_TYPE (attr 38): 1=None, 2=Mica, 3=Acrylic
	var dwmBackdrop uint32 = 1
	switch mode {
	case "mica":
		dwmBackdrop = 2
	case "acrylic", "blur":
		dwmBackdrop = 3
	}
	fnDwmSetWindowAttribute.Call(uintptr(g.hwnd), 38, uintptr(unsafe.Pointer(&dwmBackdrop)), 4)

	// 2) SetWindowCompositionAttribute (WCA_ACCENT_POLICY = 19) para Blur / Acrylic real con tinte del tema
	if fnSetWindowCompositionAttribute.Find() == nil {
		var pol winAccentPolicy
		switch mode {
		case "blur":
			pol.AccentState = 3 // ACCENT_ENABLE_BLURBEHIND
			pol.AccentFlags = 2
		case "acrylic":
			pol.AccentState = 4 // ACCENT_ENABLE_ACRYLICBLURBEHIND
			pol.AccentFlags = 2
			tintAlpha := uint32(opPct * 255 / 100)
			if tintAlpha > 235 {
				tintAlpha = 210
			}
			pol.GradientColor = (tintAlpha << 24) | (uint32(th.Bg.b) << 16) | (uint32(th.Bg.g) << 8) | uint32(th.Bg.r)
		default:
			pol.AccentState = 0 // ACCENT_DISABLED
		}
		cad := winCompAttrData{
			Attribute:  19,
			Data:       uintptr(unsafe.Pointer(&pol)),
			SizeOfData: uint32(unsafe.Sizeof(pol)),
		}
		fnSetWindowCompositionAttribute.Call(uintptr(g.hwnd), uintptr(unsafe.Pointer(&cad)))
	}

	// 3) Opacidad real de la ventana (WS_EX_LAYERED + SetLayeredWindowAttributes)
	const gwlExStyle = ^uintptr(19) // -20 (GWL_EXSTYLE)
	exStyle, _, _ := fnGetWindowLongPtrW.Call(uintptr(g.hwnd), gwlExStyle)
	if opPct < 100 {
		if exStyle&gWSExLayered == 0 {
			fnSetWindowLongPtrW.Call(uintptr(g.hwnd), gwlExStyle, exStyle|gWSExLayered)
		}
		alpha := byte(opPct * 255 / 100)
		fnSetLayeredWindowAttributes.Call(uintptr(g.hwnd), 0, uintptr(alpha), gLWAAlpha)
	} else {
		if exStyle&gWSExLayered != 0 {
			fnSetLayeredWindowAttributes.Call(uintptr(g.hwnd), 0, 255, gLWAAlpha)
			fnSetWindowLongPtrW.Call(uintptr(g.hwnd), gwlExStyle, exStyle&^gWSExLayered)
		}
	}
}

func (g *guiAppState) aplicarTemaEnVivo(id string) {
	saveActiveTheme(id)
	g.aplicarConfigVisualEnVivo()
}

// drawGearIcon dibuja un icono vectorial limpio de engranaje (configuración) en GDI.
func drawGearIcon(hdc syscall.Handle, cx, cy int32, col rgbColor) {
	offsets := [8][2]int32{
		{0, -6}, {4, -4}, {6, 0}, {4, 4},
		{0, 6}, {-4, 4}, {-6, 0}, {-4, -4},
	}
	for _, o := range offsets {
		fillSolidRect(hdc, cx+o[0]-1, cy+o[1]-1, cx+o[0]+2, cy+o[1]+2, col.r, col.g, col.b)
	}
	pen, _, _ := fnCreatePen.Call(gPSSolid, 2, gRGB(col.r, col.g, col.b))
	brNull, _, _ := fnGetStockObject.Call(5)
	op, _, _ := fnSelectObject.Call(uintptr(hdc), pen)
	ob, _, _ := fnSelectObject.Call(uintptr(hdc), brNull)
	fnEllipse.Call(uintptr(hdc), uintptr(cx-5), uintptr(cy-5), uintptr(cx+6), uintptr(cy+6))
	fnEllipse.Call(uintptr(hdc), uintptr(cx-2), uintptr(cy-2), uintptr(cx+3), uintptr(cy+3))
	fnSelectObject.Call(uintptr(hdc), op)
	fnSelectObject.Call(uintptr(hdc), ob)
	fnDeleteObject.Call(pen)
}
