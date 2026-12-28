# Changelog

All notable changes to **Binols** are documented in this file.

## [7.2.3] — 2026-12-28

### Added
- **HiDPI Per-Monitor V2 Auto-Scaling + Live Text Size (`90%–200%`)**: Automatic Windows DPI detection (`GetDpiForWindow` / `WM_DPICHANGED`) plus live Text Size presets (`Auto`, `90%`, `100%`, `115%`, `125%`, `150%`, `175%`, `200%`) in `⚙ UI / Theme` for compact 13.3" laptops (Dell XPS, Surface) and 4K monitors without restarting, persisted in `ui_config.json`.
- **Daily Auto-Updater (Binols + Neural Engine v3 Integrated)**: Checks GitHub Releases every 24h (and manually via `? → Check for Updates`) alongside the automatic Ed25519-signed Neural Engine v3 OTA `.bpack`. Displays a dark resizable **Update Available** dialog with version diff, Neural Engine status banner, scrollable release notes, and user choice (`Update Now` with SHA-256 verification against `SHA256SUMS.txt` + anti-SSRF validation, `Skip Version`, `GitHub`, or `Later`).
- **Full WinOLS `.kp` Binary Parser & Exporter (`kp_binary.go`)**: Pure-Go structural Kennfeld parser supporting ALL WinOLS generations (`v1xx` inline, `v2xx`/`v3xx`, `v5xx` WinOLS 4, `v8xx` WinOLS 5 embedded ZIP `"intern"` map databases) with real ROM addresses, WinOLS `DataOrg` endianness, `Signed`, `Reciprocal (F/X+O)`, folder hierarchy, and X/Y EPROM axes, plus `.kp` v292 round-trip export.
- **Hexdump Pro UX & `Ctrl+F` Search**: Leading-zero unsigned decimal alignment (`00515`, `000` pill ON by default), adjustable row density (`Rows` pill), `C-`/`C+` column width pills, and `Ctrl+F` in Hexdump supporting Hex byte sequences (`FA 00 70`), ASCII (`ascii:BOSCH`), and 8/16/32-bit/Float numeric search.
- **Clean Binary Workflow**: Optional Auto-Detect Potential Maps (OFF by default on `.bin` open, toggleable in `ECU` menu) and 1-click **Import file as version to compare** (`Ver ▾`, `Cmp ▾`, `Project`).
- **Interactive Full User Manual Viewer (`? → Full User Manual`)**: Dark resizable Win32 viewer with live search, dark vertical scrollbar, and topic jump buttons (HiDPI, Formats, Diff & Offsets, Hexdump & `Ctrl+F`, Auto-Update & AI).

### Fixed
- **WinOLS `.ols`/`.olsx` Format Compatibility**: Fixed inverted WinOLS `DataOrg` LoHi/HiLo endianness, preserved `Signed` (`0x80`) flags in v800 export/import, expanded dimension limit to `4096` (e.g. `MLHFM` 1×512), bounded axis scanning so neighboring maps are never skipped, and routed `.olsx` embedded `.kp` through `ParsearEcuDesdeKpBinario`.
- **TunerPro `.xdf` & ASAM `.a2l` Real-World Compatibility**: Added legacy text **XDF v1.11** (`%%HEADER%%`/`%%TABLE%%`/`%%CONSTANT%%`) parser, XML `<DEFAULTS>`/`<BASEOFFSET>`/Latin-1 sanitization, single-line `/begin ... /end ...` A2L blocks, and ASAP2 `""` escaped quotes.
- **Diff & Virtual Flash Offset Engine (`diff.go`)**: `CompararValores` now resolves virtual `MEMORY_SEGMENT` flash bases (`0x800000`, shifted ROMs) via `ResolverDireccion` and scans inner cells of 1D/2D maps. Added `.bak`, `.s37`, and `.mot` support in `carga.go`.
- **Win32 Dialog Painting & Compact Layout**: Added `WS_CLIPCHILDREN` to dark dialogs (`Settings`, `Manual Viewer`, `Update Available`), `DT_NOPREFIX` on `&` labels, and non-overlapping compact edit/context bars when the docked Diff panel is open.
- **Cross-Platform CI (`windows-latest`)**: Added `.gitattributes` enforcing LF endings for `*.sh`/`*.command` installers and disabled unused `go.sum` cache in `.github/workflows/ci.yml`.

## [7.2.2] — 2026-12-09

### Added
- **A9 / Calibration Pointer-Table Detector (`pointer_table.go`)**: Pure-Go automatic detection of 32-bit calibration pointer tables without A2L (Infineon TriCore `0x80xxxxxx`/`0xA0xxxxxx` LE and MPC5xx/PowerPC BE), integrated into `potenciales.go` (byte-exact map/1D-curve discovery + `[A9]` verification) and `waveform_map_analyzer.go` (`Snap-to-Map (E)`).
- **Processor / Display Offset (`gui_processor_ghidra_windows.go`)**: Dark modal dialog with auto-detected ECU/A9 summary, editable Flash Display Offset (`0x0`, `0x80000000`, `Auto`) applied live across Map List, Hexdump, 2D Bin HD, and `Copy Address`.
- **WinOLS 5 Ergonomics (2D & Hexdump)**: Independent 2D vertical zoom (`Y: 100%..1000%`), lateral mini-bargraph in Hexdump, `Prev/Next Diff` navigation (`F7`/`F8`), and orange diff markers on the 2D full-binary minimap.
- **Optional Binols ↔ Ghidra Bridge (`ghidra_bridge.go`)**: One-click export of `binols_ghidra_sync.py` (sets Base Address + `A9` register + map labels + XREF extractor) and JSON XREF importer enriching Binols map metadata (`GhidraXRefs`, `NotaOrigen`).
- **36-Language Live i18n**: Full UI translation across 36 languages (24 EU official + 10 Asian + `ru`/`ar`), multi-column language menu, zero missing keys, and automated Spanish-leak regression tests (`TestI18nZeroMissingKeysAndNoSpanishLeak`, `TestNoHardcodedSpanishInGUI`).
- **2D Bin HD AA & 5-Stage Waveform Map Analyzer** (`gui_bin2d_windows.go`, `waveform_map_analyzer.go`): 32-bit BGRA anti-aliased waveform renderer (zoom 32..1024, 1:1 alignment), shaded 3D preview, Shannon entropy + auto 8/16-bit LoHi/HiLo + autocorrelation + 2D Laplacian + `E` Snap-to-Map + pre-fill on `K`/`F2`.
- **ASAP2 1.61 `.a2l` Exporter** (`a2l_export.go`): Export detected/edited maps and axes back to standard `.a2l`.
- **Save Binary As...** (`Ctrl+Shift+S`): Atomic export to `.bin`, Intel `.hex`, and Motorola `.s19`.
- **90 Checksum Profiles + 31 Base Algorithms**: Expanded ECU family catalog (`docs/PLUGINS.md`), auto-checksum detection, and plugin catalog viewer.
- **18 Dark/Modern Themes + Surface Customization**: Embedded `Geist` / `Geist Mono` fonts, dark modal dialogs (`gui_dialog_windows.go`), configurable surface, corners, icons, blur, and opacity.
- **3D Surface Pro & Workshop Background (`B`)**: Pure-Go Z-buffer/Gouraud/Blinn-Phong renderer with optional OpenGL fallback, 3D click-to-pick, and Original-vs-Modified 3D Ghost Diff.
- **WinOLS Usability Layer** (`gui_usability_windows.go`): Clipboard `Ctrl+C`/`Ctrl+V`, `Copy Address`, `Ctrl+A`, `+/-`/`Shift++`/`Ctrl++`/`Del`/`F2`/`M`/`Ctrl+D`/`Ctrl+1..4`, right-click context menu.
- **ECU Profile Detector & Potential Map Finder** (`ecu_profile.go`, `potenciales.go`, `autodetect_ejes.go`): Bosch II 16-bit header detection, statistical smoothness alignment, axis/Z-unit classifier, and auto-transpose.
- **Native Graphical Installer (`binols-setup.exe`)** and complete user manual (`MANUAL_DE_USO.md`).

### Changed
- Licensed under **PolyForm Noncommercial License 1.0.0** (`Copyright (c) 2026 pucho`).
- External corpus/plugin parity tests now read `BINOLS_CORPUS_DIR`, `BINOLS_WINOS_EXE`, and `BINOLS_PLUGINS_DIR` environment variables and skip cleanly when unset, allowing offline CI execution.

### Fixed
- Statistical 16-bit potential map detector (`potenciales.go`) now rejects abrupt row boundaries and refines start-offset alignment to prevent shifted detections on raw dumps.
- Offline installer script (`instalar.bat`) aligned with `PolyForm Noncommercial 1.0.0` license metadata and includes `MANUAL_DE_USO.md`.
