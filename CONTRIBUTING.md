# Contributing to Binols

Thank you for your interest in contributing to **Binols** (Co-Developer: `pucho`, PolyForm Noncommercial License 1.0.0).

## Core Engineering Standards

1. **Zero external dependencies & pure Go (`CGO_ENABLED=0`)**:
   - Do not add third-party Go modules or C/C++ libraries. Everything must build with the Go standard library + Windows system DLLs.
2. **Offline-first & safe by default**:
   - No telemetry, no network calls at runtime, and always preserve atomic file saving (`.bak` + `.tmp` rename).
3. **Preserve CLI, i18n & PE invariants**:
   - `binols.exe` must remain `PE=3 (CONSOLE)` so scripts and CI pipelines work reliably.
   - `binols-gui.exe` and `binols-setup.exe` must remain `PE=2 (WINDOWS_GUI)` for zero-console desktop UX.
   - Every visible GUI string must go through `tr(...)` across all 36 languages (`TestI18nZeroMissingKeysAndNoSpanishLeak` and `TestNoHardcodedSpanishInGUI` must pass).
   - Never break existing `--help` or `--help-474` contracts without an explicit versioned update.
4. **English code documentation**:
   - Write clear Godoc comments in English for all exported types, functions, and new modules.

## Local Verification Checklist (Required Before PR)

```powershell
go vet ./...
go test -count=1 ./...
go build -trimpath -ldflags="-s -w" -o binols.exe ./cmd/binols
go build -trimpath -ldflags="-s -w -H windowsgui" -o binols-gui.exe ./cmd/binols-gui
go build -trimpath -ldflags="-s -w -H windowsgui" -o binols-setup.exe ./cmd/binols-setup
```

Optional external parity tests (corpus/plugins) are skipped automatically unless `BINOLS_CORPUS_DIR`, `BINOLS_WINOS_EXE`, and `BINOLS_PLUGINS_DIR` are set in the environment.

## Good First Contribution Areas

* Additional checksum algorithms in `perfiles.go` (auto-discovered by both CLI and GUI).
* Extended TunerPro `.xdf` equation/scaling support in `xdf.go`.
* Additional ECU profile heuristics in `ecu_profile.go` and `autodetect_ejes.go`.
* Multi-window side-by-side binary comparison leveraging `GWLP_USERDATA` in `cmd/binols/gui_prod_windows.go`.
