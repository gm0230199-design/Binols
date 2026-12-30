//go:build windows

package main

import "testing"

func TestThemesCatalog18UniqueAndLiveSwitch(t *testing.T) {
	if len(supportedThemes) != 18 {
		t.Fatalf("esperados 18 temas oficiales, obtenidos %d", len(supportedThemes))
	}
	seenID := map[string]bool{}
	seenName := map[string]bool{}
	for _, th := range supportedThemes {
		if th.ID == "" || th.Name == "" {
			t.Fatalf("tema inválido sin ID o Name: %+v", th)
		}
		if seenID[th.ID] {
			t.Errorf("ID de tema duplicado: %q", th.ID)
		}
		if seenName[th.Name] {
			t.Errorf("nombre de tema duplicado: %q", th.Name)
		}
		seenID[th.ID] = true
		seenName[th.Name] = true
	}
	if currentTheme().ID != "omarchy" {
		t.Fatalf("tema por defecto esperado 'omarchy', obtenido %q", currentTheme().ID)
	}
	prev := activeThemeID
	prevCfg := activeUIConfig
	defer func() {
		activeThemeID = prev
		activeUIConfig = prevCfg
	}()
	for _, th := range supportedThemes {
		activeThemeID = th.ID
		activeUIConfig = uiConfig{ThemeID: th.ID, SurfaceStyle: "auto", CornerMode: "auto", IconMode: "auto"}
		got := currentTheme()
		if got.ID != th.ID {
			t.Errorf("fallo cambiando al tema %q", th.ID)
		}
		if got.Style != "matte" && got.Style != "glass" && got.Style != "tonal" {
			t.Errorf("tema %q tiene estilo inválido %q", th.ID, got.Style)
		}
	}

	// Probar overrides de apariencia (SurfaceStyle, CornerMode, IconMode)
	activeThemeID = "omarchy"
	applyLoadedUIConfig(uiConfig{
		ThemeID:      "niri_noctalia",
		SurfaceStyle: "matte",
		CornerMode:   "sharp",
		IconMode:     "mono",
	})
	th := currentTheme()
	if th.ID != "niri_noctalia" || th.Style != "matte" || th.Radius != 2 || !th.MonoIcons || th.Win11Round != 1 {
		t.Fatalf("overrides de uiConfig no aplicados correctamente: %+v", th)
	}

	// Verificar que la paleta térmica técnica 2D/3D es fija e independiente del tema
	r0, g0, b0 := colorMapaCalor(0.0)
	r1, g1, b1 := colorMapaCalor(1.0)
	if r0 != 0x17 || g0 != 0x2F || b0 != 0x57 || r1 != 0xC4 || g1 != 0x2B || b1 != 0x2B {
		t.Fatalf("paleta térmica técnica alterada: min=(%X,%X,%X) max=(%X,%X,%X)", r0, g0, b0, r1, g1, b1)
	}

	// Verificar transparencia y desenfoque activos en vistas normales y 100% sólido en Vista 3D (tabActiva==2)
	applyLoadedUIConfig(uiConfig{
		ThemeID:      "omarchy",
		BackdropMode: "acrylic",
		OpacityPct:   82,
	})
	app2D := &guiAppState{tabActiva: 0}
	if app2D.opacidadEfectivaPct() != 82 || app2D.backdropEfectivo() != "acrylic" {
		t.Fatalf("esperado 82%%/acrylic en Tabla 2D, obtenido %d%%/%s", app2D.opacidadEfectivaPct(), app2D.backdropEfectivo())
	}
	app3D := &guiAppState{tabActiva: 2}
	if app3D.opacidadEfectivaPct() != 100 || app3D.backdropEfectivo() != "off" {
		t.Fatalf("Vista 3D debe ser siempre 100%%/off, obtenido %d%%/%s", app3D.opacidadEfectivaPct(), app3D.backdropEfectivo())
	}

	// En modo Mica, la ventana principal debe permanecer 100% opaca (sin WS_EX_LAYERED fantasma que sangre ventanas traseras)
	applyLoadedUIConfig(uiConfig{
		ThemeID:      "rose_pine",
		BackdropMode: "mica",
		OpacityPct:   94,
	})
	if app2D.opacidadEfectivaPct() != 100 || app2D.backdropEfectivo() != "mica" {
		t.Fatalf("Mica debe devolver 100%%/mica sin bleed-through, obtenido %d%%/%s", app2D.opacidadEfectivaPct(), app2D.backdropEfectivo())
	}
}
