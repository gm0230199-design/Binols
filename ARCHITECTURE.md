# Architecture & Extensibility Guide — Binols 7.2.2

**Co-Developer:** `pucho` | **License:** PolyForm Noncommercial 1.0.0

This document describes the modular structure of **Binols** so contributors can safely extend the core calibration engine, CLI commands, and native Win32 GUI.

---

## 1. High-Level Module Map

```text
ecumap-editor-go/
├── *.go                            # Core `binols` package (zero external deps, pure Go)
│   ├── asap2.go / a2l_export.go    # ASAM ASAP2 (.a2l) parser & ASAP2 1.61 exporter
│   ├── xdf.go                      # Native TunerPro (.xdf) XML parser
│   ├── ols.go                      # Native WinOLS (.ols / .olsx) project & ROM segment parser
│   ├── propietarios.go             # WinOLS proprietary parsers (.olc, .kp, .pep)
│   ├── zip_bridge.go               # Safe in-memory .zip loader (Auto-Diff ori+mod, ZipCrypto)
│   ├── xlsx.go                     # Pure-Go OOXML (.xlsx) multi-sheet exporter
│   ├── model.go                    # ECU domain model (Characteristic, CompuMethod, Segment)
│   ├── hexfile.go                  # MemoryImage abstraction (.bin, Intel .hex, Motorola .s19)
│   ├── ecu_profile.go              # Automatic ECU architecture / endianness profile detector
│   ├── potenciales.go              # Bosch II 16-bit & statistical potential map detector
│   ├── autodetect_ejes.go          # Axis / Z-unit classifier & auto-transpose heuristics
│   ├── waveform_map_analyzer.go    # 5-stage mathematical waveform map analyzer (Shannon, autocorr, 2D Laplacian)
│   ├── perfiles.go / checksum*.go  # 90 checksum profiles + 31 base algorithms + scanner
│   ├── quickfix.go                 # Automated calibration validation & QuickFix rule engine
│   └── contrato_tanda*.go          # Calibration CLI operations (86+ commands)
├── ui/                             # Embedded Win32 icons, Geist fonts, assets & UI unit tests
├── cmd/
│   ├── binols/                     # Main CLI + Native Win32 GUI binary (PE=3 CONSOLE)
│   │   ├── main.go                 # CLI command router & `ui` entry point
│   │   ├── gui_nativa_windows.go   # Main window lifecycle, layout, menus & event dispatch
│   │   ├── gui_menubar_windows.go  # Custom dark top menu bar & multi-column i18n menus
│   │   ├── gui_i18n_windows.go     # 36-language live translation catalog + zero-leak tests
│   │   ├── gui_theme_windows.go    # 18 themes, DWM dark title bar, surface/corners/blur/opacity
│   │   ├── gui_dialog_windows.go   # Native dark modal dialogs (no white MessageBoxW)
│   │   ├── gui_usability_windows.go# WinOLS shortcuts, clipboard, right-click context menu, plugin catalog
│   │   ├── gui_list_windows.go     # Custom double-buffered map explorer (`BinolsListClass`)
│   │   ├── gui_canvas_windows.go   # 2D Heatmap, Color Hexdump & mouse/wheel dispatch
│   │   ├── gui_bin2d_windows.go    # 2D Bin HD AA 32-bit BGRA waveform view + 3D preview
│   │   ├── gui_2d_hd_windows.go    # Anti-aliased 2D Profile Chart
│   │   ├── gui_3d_windows.go       # Dedicated 3D engine (Z-buffer, Gouraud, Picking, Diff3D, OpenGL)
│   │   ├── gui_3d_bg_windows.go    # Embedded workshop background renderer (`B`)
│   │   ├── gui_dashboard_windows.go# Visual KPI dashboards (Proyecto, Verificar, Checksums, QuickFix)
│   │   └── gui_prod_windows.go     # PerMonitorV2 DPI, Undo/Redo stack, safe lParam helpers
│   ├── binols-gui/                 # Zero-console GUI launcher (PE=2 WINDOWS_GUI)
│   └── binols-setup/               # Native dark graphical installer (PE=2 WINDOWS_GUI)
├── docs/                           # Plugin catalog & documentation images
├── LICENSE                         # PolyForm Noncommercial License 1.0.0
├── README.md                       # Project overview
├── MANUAL_DE_USO.md                # Full user manual (Spanish)
├── CHANGELOG.md                    # Release history
├── SECURITY.md                     # Security policy
└── ARCHITECTURE.md                 # This document
```

---

## 2. Core Design Principles

1. **Pure Go & Zero Dependencies**: Every parser, checksum algorithm, and Win32 GDI renderer relies solely on the Go standard library and Windows system DLLs (`user32`, `gdi32`, `dwmapi`, `comdlg32`, `comctl32`, optional `opengl32`).
2. **UI/Core Separation**: Binary parsing, address resolution, value encoding/decoding, waveform analysis, checksum scanning, and QuickFix evaluation live in the root `binols` package and are shared by CLI and GUI.
3. **Non-Blocking UI Thread**: Heavy operations (multi-profile checksum scans on 1–4 MB flash images) snapshot `MemoryImage` segments and execute in background goroutines, posting `WM_APP` completion messages back to the Win32 message loop.
4. **Data Integrity First**:
   * Every cell edit records a reversible `editOp` onto `undoStack`.
   * Percentage adjustments saturate cleanly to the target `ValueFormat` range (`UBYTE`, `SBYTE`, `UWORD`, `SWORD`, `ULONG`, `SLONG`).
   * Saving writes to `.binols.tmp` and atomically renames over the destination after writing a `.bak` backup.
   * **Byte-Order Contract**: `LeerValor` / `EscribirValor` in `model.go` treat `"MSB_FIRST"` as Little Endian and `"MSB_LAST"` as Big Endian to preserve CLI parity; external importers (`xdf.go`, `a2l_export.go`) map endianness accordingly.
   * **Safe Container & Export Handling**: `AbrirDesdeZIP` (`zip_bridge.go`) enforces Zip-Bomb caps (64 MiB/entry, 512 entries), ignores `__MACOSX/`, and automatically pairs `ori`+`mod` dumps for instant Diff. `ExportarXLSX` (`xlsx.go`) sanitizes XML 1.0 control characters and writes atomically via `.tmp` rename.

---

## 3. How to Extend Binols

### Adding a New Checksum Profile
1. Implement the algorithm in the root `binols` package (`perfiles.go` / `checksum*.go`).
2. Register the profile in `CatalogoPerfiles`.
3. Both the CLI and the asynchronous GUI `Checksums` dashboard automatically discover, group, and display the new profile without UI changes.

### Adding a New QuickFix Rule
1. Define the rule function and append it to `ReglasPorDefecto()` in `quickfix.go`.
2. Both CLI and the GUI `QuickFix` dashboard will automatically surface proposals.

### Adding a New GUI Translation Key
1. Add the key to all 36 language maps in `cmd/binols/gui_i18n_windows.go`.
2. Run `go test -count=1 ./cmd/binols` to verify `TestI18nZeroMissingKeysAndNoSpanishLeak` and `TestNoHardcodedSpanishInGUI` pass with zero leaks.

### Adding a New CLI Subcommand
1. Implement pure domain logic in the root `binols` package with unit tests (`*_test.go`).
2. Register the command handler in `cmd/binols/main.go` without breaking the stable `--help` contract unless intentionally bumping the CLI spec.
