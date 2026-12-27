//go:build windows

package main

import (
	"testing"

	"binols"
)

func TestFase7I18nAll36LanguagesComplete(t *testing.T) {
	keys := []string{
		"m_lua_sandbox", "lua_dlg_title", "lua_open", "lua_sample", "lua_run_once",
		"lua_trust", "lua_stop", "lua_undo", "lua_ready_msg", "lua_untrusted",
		"lua_trusted", "lua_console_hdr", "lua_api_hdr", "lua_no_rollback", "lua_rollback_ok",
	}
	for _, lang := range supportedLangs {
		tbl, ok := i18nTable[lang.Code]
		if !ok {
			t.Fatalf("missing i18n table for %s", lang.Code)
		}
		for _, k := range keys {
			if v, ok := tbl[k]; !ok || v == "" {
				t.Fatalf("missing Fase 7 i18n key %q for language %q", k, lang.Code)
			}
		}
	}
}

func TestFase7CommandPaletteAndLuaAPICatalog(t *testing.T) {
	g := &guiAppState{}
	cmds := g.construirCatalogoPaletaComandos()
	found := false
	for _, c := range cmds {
		if c.MenuID == idMenuLuaSandbox {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("Fase 7 Lua Sandbox ID %d missing from Command Palette", idMenuLuaSandbox)
	}
	if n := len(binols.ListWinOLSLuaFunctions()); n < 104 {
		t.Fatalf("expected >= 104 Lua API functions, got %d", n)
	}
}
