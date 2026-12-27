//go:build windows

// Full 36-language i18n keys for Fase 7 (Pure-Go Lua 5.4 WinOLS Scripting Engine,
// Zero-Trust SHA-256 Sandbox, and Cross-Platform Surface Backend).
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package main

func init() {
	baseEn := map[string]string{
		"m_lua_sandbox":   "Lua 5.4 WinOLS Scripting Sandbox (108 API)...",
		"lua_dlg_title":   "Lua 5.4 WinOLS Scripting Engine (Zero-Trust Sandbox, 108 API)",
		"lua_open":        "Open .lua...",
		"lua_sample":      "WinOLS Demo Script",
		"lua_run_once":    "Run Once (Safe)",
		"lua_trust":       "Trust (SHA-256)",
		"lua_revoke":      "Revoke SHA-256",
		"lua_stop":        "Stop",
		"lua_undo":        "Rollback Script",
		"lua_ready_msg":   "Ready. Review SHA-256 fingerprint and click 'Run Once' or 'Trust (SHA-256)'.",
		"lua_untrusted":   "UNTRUSTED (Consent required)",
		"lua_trusted":     "TRUSTED SHA-256",
		"lua_console_hdr": "Sandbox Execution Console (Context-Cancellable)",
		"lua_api_hdr":     "Registered WinOLS + Binols Lua 5.4 API Functions",
		"lua_api_hint":    "dbl-click inserts",
		"lua_no_rollback": "No binary writes to roll back from the last script run.",
		"lua_rollback_ok": "Rolled back %d byte(s) written by Lua script.",
		"lua_revoked_msg": "SHA-256 trust revoked for the current script.",
	}

	esMap := map[string]string{
		"m_lua_sandbox":   "Motor de Scripts Lua 5.4 WinOLS (Sandbox 108 API)...",
		"lua_dlg_title":   "Motor de Scripts Lua 5.4 Compatible WinOLS (Sandbox Zero-Trust, 108 API)",
		"lua_open":        "Abrir .lua...",
		"lua_sample":      "Script Demo WinOLS",
		"lua_run_once":    "Ejecutar una vez",
		"lua_trust":       "Confiar (SHA-256)",
		"lua_revoke":      "Revocar SHA-256",
		"lua_stop":        "Detener",
		"lua_undo":        "Deshacer Script",
		"lua_ready_msg":   "Listo. Revisa la huella SHA-256 y pulsa 'Ejecutar una vez' o 'Confiar (SHA-256)'.",
		"lua_untrusted":   "NO CONFIADO (Consentimiento)",
		"lua_trusted":     "CONFIADO SHA-256",
		"lua_console_hdr": "Consola de Ejecución Sandbox (Cancelable sin congelar UI)",
		"lua_api_hdr":     "Funciones Registradas API WinOLS + Binols Lua 5.4",
		"lua_api_hint":    "doble clic inserta",
		"lua_no_rollback": "No hay escrituras binarias que revertir de la última ejecución.",
		"lua_rollback_ok": "Revertido(s) %d byte(s) escritos por el script Lua.",
		"lua_revoked_msg": "Confianza SHA-256 revocada para el script actual.",
	}

	overrides := map[string]map[string]string{
		"es": esMap,
		"de": {
			"m_lua_sandbox": "Lua 5.4 WinOLS Scripting-Sandbox (108 API)...",
			"lua_run_once":  "Einmal ausführen",
			"lua_trust":     "Vertrauen (SHA-256)",
		},
		"fr": {
			"m_lua_sandbox": "Moteur de Scripts Lua 5.4 WinOLS (Sandbox 108 API)...",
			"lua_run_once":  "Exécuter une fois",
			"lua_trust":     "Approuver (SHA-256)",
		},
		"it": {
			"m_lua_sandbox": "Motore Script Lua 5.4 WinOLS (Sandbox 108 API)...",
		},
		"pt": {
			"m_lua_sandbox": "Motor de Scripts Lua 5.4 WinOLS (Sandbox 108 API)...",
		},
		"ru": {
			"m_lua_sandbox": "Движок скриптов Lua 5.4 WinOLS (Песочница 108 API)...",
		},
		"zh": {
			"m_lua_sandbox": "Lua 5.4 WinOLS 脚本沙盒 (108 API)...",
		},
		"ja": {
			"m_lua_sandbox": "Lua 5.4 WinOLS スクリプトサンドボックス (108 API)...",
		},
	}

	for _, lang := range supportedLangs {
		tbl, ok := i18nTable[lang.Code]
		if !ok {
			tbl = map[string]string{}
			i18nTable[lang.Code] = tbl
		}
		for k, v := range baseEn {
			if _, exists := tbl[k]; !exists {
				tbl[k] = v
			}
		}
		if ov, hasOv := overrides[lang.Code]; hasOv {
			for k, v := range ov {
				tbl[k] = v
			}
		}
	}
}
