//go:build windows

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"binols"
)

// TestI18nZeroMissingKeysAndNoSpanishLeak garantiza automáticamente que:
//  1. No existen idiomas duplicados (ni por código ni por nombre) en supportedLangs.
//  2. El 100% de las claves tr("clave", ...) usadas en todos los archivos gui_*_windows.go
//     tienen traducción explícita no vacía en TODOS los idiomas no-español (35 idiomas).
//  3. Todos los verbos fmt.Sprintf (%s, %d, %06X, %02X, %+.0f%%) coinciden con "en".
//  4. Ningún mensaje de estado ni etiqueta clave filtra texto español residual cuando
//     activeLang != "es".
func TestI18nZeroMissingKeysAndNoSpanishLeak(t *testing.T) {
	if len(supportedLangs) != 36 {
		t.Fatalf("se esperaban 36 idiomas (24 UE + Asia + globales), obtenidos %d", len(supportedLangs))
	}
	seenCode := map[string]bool{}
	seenName := map[string]bool{}
	for _, l := range supportedLangs {
		code := strings.ToLower(strings.TrimSpace(l.Code))
		name := strings.TrimSpace(l.Name)
		if code == "" || name == "" {
			t.Fatalf("idioma con código o nombre vacío: %+v", l)
		}
		if seenCode[code] {
			t.Errorf("código de idioma duplicado en supportedLangs: %q", code)
		}
		if seenName[name] {
			t.Errorf("nombre de idioma duplicado en supportedLangs: %q", name)
		}
		seenCode[code] = true
		seenName[name] = true
	}

	files, err := filepath.Glob("gui_*_windows.go")
	if err != nil || len(files) == 0 {
		t.Fatalf("no se encontraron archivos gui_*_windows.go: %v", err)
	}
	reKey := regexp.MustCompile(`\btr\("([^"]+)"`)
	usedKeys := map[string]bool{}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatalf("leyendo %s: %v", f, err)
		}
		for _, m := range reKey.FindAllStringSubmatch(string(b), -1) {
			usedKeys[m[1]] = true
		}
	}
	if len(usedKeys) < 100 {
		t.Fatalf("se esperaban >=100 claves tr(), encontradas %d", len(usedKeys))
	}

	reFmt := regexp.MustCompile(`%(?:[+\-# 0]*\d*(?:\.\d+)?)?[sdxXf%]`)
	extractVerbs := func(s string) string {
		matches := reFmt.FindAllString(s, -1)
		filtered := make([]string, 0, len(matches))
		for _, m := range matches {
			if m == "%%" {
				continue
			}
			filtered = append(filtered, m)
		}
		return strings.Join(filtered, ",")
	}

	enTbl := i18nTable["en"]
	for _, l := range supportedLangs {
		if l.Code == "es" {
			continue
		}
		tbl, ok := i18nTable[l.Code]
		if !ok {
			t.Fatalf("falta tabla de idioma %q (%s)", l.Code, l.Name)
		}
		for k := range usedKeys {
			val := strings.TrimSpace(tbl[k])
			if val == "" {
				t.Errorf("clave i18n %q faltante o vacía en idioma %q (%s)", k, l.Code, l.Name)
				continue
			}
			if enVal, okEn := enTbl[k]; okEn {
				if extractVerbs(val) != extractVerbs(enVal) {
					t.Errorf("verbos fmt distintos en idioma %q clave %q: got=%q want=%q (val=%q)", l.Code, k, extractVerbs(val), extractVerbs(enVal), val)
				}
			}
		}
	}

	// Verificar en los 36 idiomas los mensajes críticos de estado
	prevLang := activeLang
	defer func() { activeLang = prevLang }()

	spanishLeaks := []string{
		"restaurado al valor original",
		"en memoria (pulsa",
		"Guardado atómico",
		"Nada que deshacer",
		"Sin guardar",
		"Guía Rápida",
		"Gráfica 2D:",
		"Vista 3D:",
		"BINARIO 2D",
		"mostrando ",
		"Y: Filas",
		"binario plano",
		"Escaneando checksums",
	}

	for _, l := range supportedLangs {
		activeLang = l.Code
		samples := []string{
			fmt.Sprintf(tr("st_restored_cell", "%s [%d,%d] restaurado al valor original"), "KFZW", 12, 2),
			fmt.Sprintf(tr("st_edited_cell", "%s [%d,%d] = %d en memoria (pulsa 'Guardar' para escribir a disco)"), "KFZW", 12, 2, 29),
			fmt.Sprintf(tr("st_saved_bak", "Guardado atómico %s (copia en %s)"), "ecu.bin", "ecu.bak"),
			fmt.Sprintf(tr("st_saved_as", "Guardado como %s [%s]"), "ecu.hex", "Intel HEX"),
			fmt.Sprintf(tr("st_exp_a2l", "A2L exportado (%d mapas): %s"), 10, "out.a2l"),
			fmt.Sprintf(tr("st_drag_edited", "%s: %s [%d,%d] = %d en memoria (Ctrl+Z deshace, Ctrl+S guarda)"), tr("tab_g2d", "Gráfica 2D"), "KFZW", 1, 2, 30),
			fmt.Sprintf(tr("st_drag_edited", "%s: %s [%d,%d] = %d en memoria (Ctrl+Z deshace, Ctrl+S guarda)"), tr("tab_3d", "Vista 3D"), "KFZW", 1, 2, 30),
			fmt.Sprintf("%s (%s0..%s%d)", tr("axis_y_rows", "Eje Y"), tr("row_abbr", "F"), tr("row_abbr", "F"), 15),
			tr("st_nothing_undo", "Nada que deshacer"),
			tr("st_unsaved", "Sin guardar"),
			tr("guide_title", "Guía Rápida — Binols 7.3.2"),
			fmt.Sprintf(tr("st_bin_loaded", "Binary: %s (%d B, %s)%s"), "ecu.bin", 65536, nombreFormatoI18n(binols.FormatoPorExtension("ecu.bin")), ""),
			tr("st_cs_scanning_bg", "Scanning checksums in background..."),
			tr("view_pct_diff", "Difference % (Percent)"),
			tr("view_delta_diff", "Difference Δ (Delta)"),
		}
		if l.Code == "es" {
			if !strings.Contains(samples[0], "restaurado al valor original") {
				t.Errorf("en 'es' se esperaba texto español, obtenido: %q", samples[0])
			}
			continue
		}
		for _, s := range samples {
			if strings.TrimSpace(s) == "" {
				t.Errorf("idioma %q produjo cadena vacía", l.Code)
			}
			for _, leak := range spanishLeaks {
				if leak == "Vista 3D:" && (l.Code == "pt" || l.Code == "it") {
					continue
				}
				if strings.Contains(s, leak) {
					t.Errorf("FUGA DE ESPAÑOL en idioma %q: %q contiene %q", l.Code, s, leak)
				}
			}
		}
	}

	// Chequeo estático sobre los archivos fuente GUI (excluyendo gui_i18n_*):
	// prohíbe pasar literales españoles prohibidos fuera de tr("...", "...").
	reTrCall := regexp.MustCompile(`\btr\("[^"]+",\s*"(?:[^"\\]|\\.)*"\)`)
	reStaticLeak := regexp.MustCompile(`"[^"]*(Gráfica 2D|Vista 3D|BINARIO 2D|Y: Filas|Eje Genérico|mostrando %|restaurado al)[^"]*"`)
	for _, f := range files {
		if strings.HasPrefix(filepath.Base(f), "gui_i18n_") {
			continue
		}
		b, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		for ln, line := range strings.Split(string(b), "\n") {
			trim := strings.TrimSpace(line)
			if strings.HasPrefix(trim, "//") {
				continue
			}
			stripped := reTrCall.ReplaceAllString(line, "TR_OK")
			if m := reStaticLeak.FindString(stripped); m != "" {
				t.Errorf("LITERAL ESPAÑOL FUERA DE tr() en %s:%d -> %s", f, ln+1, m)
			}
		}
	}
}

// TestNoHardcodedSpanishInGUI evita permanentemente que se introduzcan textos visibles
// en español sin envolver en tr(...) dentro de los paneles interactivos principales
// (2D Bin HD, diálogo Crear Mapa, menús y barra de herramientas).
func TestNoHardcodedSpanishInGUI(t *testing.T) {
	checkedFiles := []string{
		"gui_bin2d_windows.go",
		"gui_mapprops_windows.go",
		"gui_menubar_windows.go",
	}
	forbiddenRaw := []string{
		`"←/→:Mover`,
		`"K:Crear"`,
		`"Esc:Limpiar"`,
		`"Crear Mapa (Map Pack)"`,
		`"Propiedades del Mapa -> My Maps"`,
		`"Dirección (hex):"`,
		`"Filas × Cols:"`,
		`"Formato / Orden:"`,
		`"Guardar Mapa"`,
		`"Cancelar"`,
		`"Firma:`,
	}
	for _, fn := range checkedFiles {
		b, err := os.ReadFile(fn)
		if err != nil {
			t.Fatalf("leyendo %s: %v", fn, err)
		}
		for lnIdx, line := range strings.Split(string(b), "\n") {
			trimmed := strings.TrimSpace(line)
			if strings.HasPrefix(trimmed, "//") || strings.Contains(trimmed, `tr("`) {
				continue
			}
			for _, pat := range forbiddenRaw {
				if strings.Contains(trimmed, pat) {
					t.Errorf("%s:%d contiene texto visible español sin tr(...): %s", fn, lnIdx+1, trimmed)
				}
			}
		}
	}

	// Verificar en vivo que formatearResumenOndaI18n en inglés ("en") no filtra palabras en español
	prev := activeLang
	defer func() { activeLang = prev }()
	activeLang = "en"
	res := formatearResumenOndaI18n(binols.WaveformMapMatch{
		Valido:          true,
		Filas:           8,
		Cols:            4,
		Confianza:       78,
		TipoMapa:        "Mapa 2D/3D",
		FormatoSugerido: "16-bit LoHi",
	}, 32)
	for _, bad := range []string{"Firma", "Mapa", "Sug:", "Zona plana", "Sin firma"} {
		if strings.Contains(res, bad) {
			t.Errorf("fuga de español en formatearResumenOndaI18n(en): %q contiene %q", res, bad)
		}
	}
	if !strings.Contains(res, "Sig:") || !strings.Contains(res, "2D/3D Map") || !strings.Contains(res, "Try: 16-bit LoHi") {
		t.Errorf("resumen en inglés inesperado: %q", res)
	}
}
