# Changelog

All notable changes to **Binols** are documented in this file.

## [7.3.1] — 2026-12-29

### Fixed
- **Instant Opening & Non-Blocking Async Scan for `DTC Off` and `ECU Modules`**:
  - Eliminated UI-thread freezes when opening **Offline ECU DTC Manager** (`DTC Off`) and **ECU Identification & Removal Suite** (`ECU Modules`). Both dialogs now open and paint immediately (`~12–36 ms`) while running an isolated snapshot scan on a background goroutine with stale-generation guards (`PostMessageW`) and zero data races.
  - Optimized core scanners across 512 KB–4 MB ROMs (`11.6×–15.2×` faster end-to-end): replaced UTF-8 `bytes.ToUpper` in `DetectarPerfilECU` with a single-pass ASCII upper (`7.5×`), eliminated per-offset heap map allocations in `DetectarDTCsEstructurales` and `localizarTablaSwitchesDTC` (`uint32` generation table + bitmask early-exit), and shared a single binary/profile scan context across all 17 modules in `AnalizarTodosLosModulosECU` (`29×` faster on 4 MB ROMs).
  - Updated both dialog titles to use `binols.AppVersion` dynamically and added `CS_DBLCLKS` for reliable double-click toggling/inspection.
- **Full Interactive 2D Table & Hexdump Editing in Detached / Separate Windows (`Open in Separate Window`)**:
  - Detached multi-monitor windows (`BinolsFloatViewClass`) now include a dedicated **editing bar** (`Cell value`, `Apply`, `+1%`, `-1%`, `Orig`, and live `Sel:` range indicator) visible across both **2D Table** and **Hexdump** views, working independently for **Pinned (`Pin: Locked`)** maps as well as mirrored **Follow** views.
  - **2D Table**: cell click & drag multi-cell range selection, double-click **inline cell & X/Y axis editing**, full keyboard editing (`Arrows`, `Shift+Arrows`, `Enter`, direct numeric/`*`/`/` typing, `+`/`-`, `Shift+/-`, `Ctrl+/-`, `Ctrl+A`, `Ctrl+C`, `Ctrl+V`, `Ctrl+Z`, `Ctrl+Y`, `Del`/`F11`), `Wheel`/`Ctrl+Wheel`/`Alt+Wheel`, draggable 2D scrollbars, and dark right-click context menu.
  - **Hexdump**: independent per-window Hexdump state (scroll offset, 2D Block/Linear selection, columns `M`/`W`, byte phase `Ctrl+←/→`, relative origin `Ctrl+J`, pointer jump `J`/`Alt+←`, cell bargraph `B`, minimap legend `L`), direct **inline cell/block editing** (double-click, `Enter`, `Tab`/`Shift+Tab`, expressions `+50`/`+5%`/`*1.05`/`/2`/`=1200`), 8-bit direct **nibble-by-nibble** typing with auto-advance, clickable header pills (`2D Wave`, `Maps`, `Block/Linear`, `Find`, `C-`, `C+`, `Rows`, `000`, `Bargraph`, `Origin`, `Ptr`, `Legend`), address-gutter row sweep, draggable vertical minimap & scrollbar, `Alt+Wheel` / `Alt+Shift+Wheel`, dark Hexdump context menu, and live view-mode sync (`8/16/32/Fl`, `LoHi/HiLo`, `FF/255`) — all live-synchronized with the main window, undo stack, and Diff panel.
- **View Original (`O` / `● View Orig`) in Hexdump & 2D Bin + Diff Address Consistency**:
  - Fixed **`View Orig`** not showing original/reference values inside **Hexdump** (`pintarHexdumpCanvas`, ASCII column, bargraph, and `Cell value:` input) or **2D Bin HD** — toggling `View Orig` now previews reference bytes everywhere (main and detached windows) without modifying the edited binary, with a clear `HEXDUMP [ORIG]` / `[ORIG]` header badge.
  - Fixed **`O` / `o` shortcut conflict in Hexdump**: pressing **`O`** now consistently toggles **View Original** across **all views** (`2D Table`, `2D Chart`, `2D Bin`, `3D View`, `Hexdump`, and detached windows), matching the status hint; the Hexdump 8-category minimap legend shortcut moved cleanly to **`L`**.
  - Fixed **Diff Panel address display** (`gui_diff_panel_windows.go`) to use `dispAddr(e.Addr)` consistently with Hexdump when a processor `Display Offset` is active.
- **Prompt to Save New Project Version on Export**:
  - Exporting a modified binary (`Save binary as (.bin/.hex/.s19)...` / `Ctrl+Shift+S`) or WinOLS project (`Export WinOLS (.ols)...`) now prompts with a native dark Win32 dialog asking whether to **Save Version & Export** (with an editable pre-filled version name persisted to `.bproj`), **Export Only**, or **Cancel**, whenever unsaved version changes exist.

## [7.3.0] — 2026-12-29

### Added
- **Neural Engine v4-Pro (`440,488` parameters = `5.2×` v3, `FeatureSchemaV4 = 3`, pure Go `CGO_ENABLED=0`)**:
  - Dual-branch architecture combining a **2D spatial mini-CNN over `8×8` surfaces** (`Conv3×3 1→16 → SiLU → Conv3×3 16→32 → SiLU → Avg+MaxPool = 64`) with **80 clean tabular features** strictly separating raw binary stats from physical scaled stats + `ROMOffset`, fused into `Stem(144→256) + 3×Pre-RMSNorm SwiGLU(256, inner=144)` and deep 2-layer heads (`HeadMap 256→128→16`, `HeadECU 256→96→12`, `HeadFormat 256→11`, `HeadAnomaly 256→1`).
  - Trained on a real multi-OEM open calibration corpus (`50,175` raw maps / `5,252` real paired `.bin` maps, zero leaked third-party text) with 50% Modality Dropout, inverse-sqrt class weights, Dropout, Label Smoothing, and deterministic multi-core gradient accumulation.
  - **Honest real-INT8 benchmarks (`packs_src/default_v4.bpack`, `v6.0.0`, 96 canonical map templates)**: **100% blind `.bin` `MapAcc=28.24%` (`+4.13 pp` vs v3)**, `ECUAcc=99.49%`, **`FmtAcc=100.00%`**, Golden hold-out **`100.00%`**, Hard Noise Rejection **`100.00%`**, inference `~0.67 ms/map` (`46.2 µs/map` for v3 after 4× loop unrolling).
  - Seamless coexistence and full backward compatibility with v1/v2/v3 `.bpack` / `.bnn` models (`packs_src/default_v1.bpack` and `default_v3.bpack` preserved untouched).
- **Federated Learning & Local LoRA Hardening (M1 + M2)**:
  - **FFA-LoRA (Frozen-A)** across 16 v4-Pro layers (`rank=8, alpha=8`) with `||B||_2 <= 12.0` hard cap and exact effective weight-space aggregation (`ΔW = (α/r)·B·A`, eliminating FedAvg-LoRA cross-term drift).
  - **Dual Byzantine Cosine Guard (`cosDW && cosB`)**, `[V-1, V]` lagging-client version window, FP32 master checkpoint persistence (`--master-fp32`) in `binols-hub consolidate-inbox` (zero generational INT8 re-quantization loss), cross-save map deduplication (`Ctrl+S`), and `HasUnsharedLoRA`/`MarkLoRAShared` OTA cycle preventing double counting.
  - **Real Template Dimensions & Expanded 20-Case Gatekeeper**: Anonymous hub proposals now include real `Rows×Cols`, `Factor`, `Offset`, and `AxisXType`/`AxisYType`; German DAMOS keywords (`ch.Descripcion`) and `Generic ECU -> -1` improve local learning coherence; Golden Gatekeeper expanded to 20 deterministic cases (10 rich + 8 blind `.bin` + 2 noise).
  - **`binols-train -arch v4`**: Pure-Go multi-core trainer supporting `.xdf`, `.xml`, `.a2l`, `.dam`, `.kp`, and `.ols`/`.olsx` corpora with FP32 + INT8 export.

## [7.2.6] — 2026-12-29

### Added
- **2D Block Selection (`rows × columns`) & Direct Inline Editing in Hexdump and 2D Table**:
  - Hexdump defaults to **2D rectangular block selection (`Block` / `Linear` pill)** so you can select multi-row × multi-column strips (or click the address gutter for full rows) and edit directly in place by typing values/expressions (`+50`, `-20`, `+10%`, `*1.05`, `/2`, `=1500`), `+`/`-`, `Shift+/-`, `Alt+Wheel`, `Enter`, or `Del`/`Orig` without jumping to the top cell box.
  - Proper 8/16/32-bit LoHi/HiLo, Signed/Unsigned, and Float cell arithmetic with atomic `Ctrl+Z` / `Ctrl+Y` and `Tab` / `Shift+Tab` inline navigation.
  - Single-clicking a map cell or `▸ MapName` tag in Hexdump selects it inside Hexdump without leaving the view; double-clicking the tag or using the right-click menu (`Open map in 2D Table` / `Pin`) opens it in 2D Table or a floating window.
  - Direct numeric/operator typing on 2D Table preserves active multi-cell blocks without switching focus to the top input box.

### Fixed
- **Mica Window Transparency / Background Text Bleed-Through (`Map Selection` & Views)**: Fixed `Settings → Blur: Mica` lowering window opacity (`WS_EX_LAYERED`) and letting underlying windows bleed through `Map Selection`, `2D Bin`, `2D Table`, and `Hexdump`. `Mica` and `Off` now keep `100%` solid window opacity (no `WS_EX_LAYERED` bleed-through); choosing manual opacity `<100%` cleanly switches to `Acrylic`.
- **`Map Selection` HiDPI Scaling, MRU Chips & Context Menu**: Unified `uiListHdrH()`, scrollbar, and column widths across painting and left/right-click hit-testing at `125%–200%` Text Zoom; potential map MRU chips now include the hex address (`Stat@D63C0`) so similar maps stay distinguishable; removed duplicate `(F2 / K)` text next to the `F2` shortcut in the right-click menu.
- **Dialog Layout & i18n Polish (`12/12` audited windows = `0 clips / 0 overlaps / 0 overflows`)**: Fixed `±Tolerance:` and `Endian: LoHi (Little Endian)` clipping in `Value Search (Ctrl+F)` using live `GetTextExtentPoint32W` measurement; fixed `Save Perspective` / `Load Perspective` button widths and restored the top map header bar in `Detached View (Pin)`; localized `"Generic ECU"` in `Project Properties`.

## [7.2.5] — 2026-12-29

### Added
- **Native Bosch DAMOS (`.dam`) Parser (`dam.go`)**: Imports classic Bosch DAMOS slash-command files (`/FWE`, `/KLI`, `/KFW`, `/GKF`, `/STU`, `/UMR`, `/FKT`, `/GRUPPE`, `/SPZ`) with Windows-1252/Latin-1 umlaut decoding, axis links, conversion factors/offsets, and WinOLS folders, plus DCM/DAMOS keyword blocks (`FESTWERT`, `KENNLINIE`, `KENNFELD`, `GRUPPENKENNFELD`). Also auto-detects `.dam` files renamed to `.a2l`.
- **Universal WinOLS / Map Pack `.csv` Importer (`maplist_io.go`)**: Auto-detects `;`, `,`, and `\t` delimiters, WinOLS headers (`IdName`, `FolderName`, `StartAddr`/`Fieldvalues.StartAddr`, `Size` e.g. `16x11`, `DataOrg` e.g. `eLoHi`/`eHiLo`/`eByte`, `bSigned`, decimal commas `0,75`, X/Y axis addresses). Supported in `Ctrl+O`, `Import WinOLS / DAMOS / CSV`, and Drag & Drop (auto-distinguishes Map Pack `.csv` from Datalog `.csv`).
- **WinOLS-Style Project Database Auto-Detection (`Ctrl+Shift+O`)**: When importing a `.bin`, Binols scans your local `.bproj` library (`Documents\Binols Projects`) for identical (100% CRC32) or similar (SW ID / byte similarity ≥75%) projects and offers 1-click **Open existing project**, **Import maps & metadata onto this file**, or **Create new project**. Saving metadata in Project Properties automatically registers new projects in the library.
- **Hexdump Click-to-Open Maps, Clean Outline & Search Range Highlight**:
  - Replaced multi-color map shading in Hexdump with a clean uniform WinOLS-style 1px outer perimeter outline and subtle background tint.
  - Draws clickable map-name tags (`▸ MapName (RxC)`) in Hexdump; clicking a tag or double-clicking any byte inside a map opens it directly in 2D Table.
  - `Ctrl+F` (Decimal, Hex, ASCII) highlights the full matched byte span in both Hex and ASCII columns.
- **Full DAMOS Description in Map Header & Visible `Props (F2)` Pill**: Displays the full cleaned DAMOS description next to the map ID in the canvas top bar (`CDHSHE — <description> | 0x01819F | ...`), adds a 1-click `Props (F2)` pill on the header bar, and clarifies menu labels to `Map Properties (F2 / K)...`.
- **3D Area Selection & Editing (`Ctrl+Drag` + `Enter`)**: Drag with `Ctrl` on the 3D surface to box-select multiple vertices (highlighted in amber on the mesh), press `Enter` to apply values/expressions to the full selection, or use `Shift+Drag`, `+`/`-`, `Shift+5`, and `F11`.

### Fixed
- **Multi-Cell `Enter` Editing in 2D Table**: Fixed `abrirEdicionCeldaInline2D` resetting `selRowStart`/`selColStart` on `Enter` before typing — pressing `Enter` on any selected range/mask now edits all selected cells.
- **Map Selection Right-Click No Longer Switches Active Map**: Right-clicking a map in `Map Selection` targets the context menu (`Map Properties`, `Pin`, `Jump Hex`, `Duplicate`, `Mark`, `Delete`) on that map without opening or changing the active map in the workspace.
- **Detached / Floating View Real-Time Auto-Update**: Connected `notificarVistasFlotantes()` to all main edit, drag, undo/redo, selection, version-switch, comparison-reference, and jump paths.
- **100% Localized File Open/Save Dialogs**: Replaced all remaining hardcoded Spanish titles and file filters (`dialogAbrirArchivo`/`dialogGuardarArchivo`/`makeFilterUTF16`) with 36-language `tr(...)` keys.
- **Text Zoom & Resize Scaling Across Dialogs (`125%–200%`)**: Scaled `Project Properties`, `Map Properties`, `Value Search`, `Bookmarks`, `Projects Manager`, and `Detached View` controls, row heights, responsive footers, and `MinTrackSize` via `uiPx32(...)` + screen clamping, plus completed Italian (`it`) translations for `Project Properties`.

## [7.2.4] — 2026-12-29

### Added
- **Original View Preview (`View Orig` / `O`)**: Non-destructive instant toggle next to `Cmp:` to inspect Original/Reference values in 2D Table and 3D View without overwriting edits.
- **Custom Percentage Dialog (`%` / `Shift+5`)**: Quick custom percentage adjustment over multi-cell selections with presets (`-10%`, `-5%`, `-2%`, `+2%`, `+5%`, `+10%`) and last-percentage memory.
- **WinOLS Collapsible Folders & Descriptions in `Map Selection`**: Displays WinOLS `.kp`/`.ols` folder trees (`Characteristic.Folder`) and description modes (`ID`, `WinOLS Description`, `ID + Description`, `Translated`) plus a right-click context menu (`Edit Properties`, `Open in Separate Window (Pin)`, `Jump to Hexdump`, `Duplicate`, `Mark`, `Folders`, `Delete`).
- **Multi-Map Simultaneous Viewing (`Pin`) & Auto-Saved Detached Perspective**: Pin independent maps in detached floating windows side-by-side while automatically persisting/restoring window layout on move/resize/close.
- **Defined Maps Highlighted in Hexdump + `2D Wave` Pill**: Color-highlights defined maps directly inside Hexdump (`Maps` pill) and provides 1-click access to the continuous whole-ROM 2D waveform (`2D Wave` pill synced to current offset).
- **Drag & Drop Second `.bin` Dialog**: Dropping another binary onto an open project prompts with 4 actions (*Import as new version*, *Load as compare reference*, *Open in new tab*, or *Replace current binary*).
- **Local Projects Manager (`.bproj`) & Import Project Properties Toggle**: Browse/search/open local `.bproj` libraries (`Documents\Binols Projects`, `%APPDATA%\Binols`) and optionally open Project Properties / Vehicle Catalog on `.bin` import (`On import: ON/OFF`).
- **Complete English User Manual (`MANUAL_EN.md`) + `EN / ES` Toggle**: `? → Full User Manual` now automatically opens in English for English/non-Spanish UI languages with an in-dialog `EN / ES` toggle, including Windows SmartScreen and BinECU Hub privacy documentation.
- **Pops & Bangs `TVSAG0`/`TVSAGO`**: Added `TVSAG0`, `TVSAGO`, and `SCHUBABSCHALTUNG` recognition to the offline Pops & Bangs recipe.
- **36-Language Community i18n**: 52 new strings translated across all 36 languages (`gui_i18n_community_windows.go`).

### Fixed
- **3D Surface Intermittent Disappearance**: Replaced heap-pointer `StretchDIBits` with a persistent Win32 `CreateDIBSection` + `BitBlt` compositor and quantized `legReserve`, eliminating blank 3D frames when switching rapidly across maps.
- **True `1x1` Scalars & Reciprocal Scaling**: `1x1` scalar values now open as true `1x1` tables instead of `8x8`; classic WinOLS reciprocal scaling (e.g. Digifant `Rev. Limiter`) is auto-detected in `.ols`.
- **Multi-Cell `Enter` Editing & Synchronized 2D ↔ 3D Selection**: Pressing `Enter` applies edits across the full active multi-cell range/mask instead of collapsing to 1 cell; 2D selections persist in 3D View with `Ctrl+Click` range extend and `Shift+Drag` multi-cell Z editing.
- **Compare With Another Binary & Cross-Tab Command Collision**: Fixed command ID collision (`idCmpTabBase` moved `1940..1955` → `1920..1935`), synced `Cmp:`/`Ver:`/Diff panel updates, and strengthened directional 2D diff borders.
- **Hexdump `Ctrl+F` Decimal Sequences**: Fixed inverted `initFmt` (8/16-bit), added explicit `Decimal (8/16/32) | Hex Bytes | ASCII` mode selector, and added space-separated decimal sequence search (e.g. `"515 1284 3340"`).
- **Contextual `Ctrl+T` Axis Swap**: `Ctrl+T` transposes X↔Y axes when a 2D/3D map is active (`Ctrl+Shift+T` opens a new project tab).
- **`.a2l` Load Over `.bin` & Single-Line `MATRIX_DIM`**: Auto-aligns virtual flash base offsets (`0x800000`, etc.), clears stale filters, selects the first valid 2D map, and parses `MATRIX_DIM` inside single-line `/begin CHARACTERISTIC ... /end CHARACTERISTIC` blocks.
- **Map Properties (`F2`/`K`)**: Added `Description` and decimal `Precision` (`0..6`) fields, preserved `Folder` metadata and `1x1` scalar status on save.
- **Neural Engine v3 Anti-Bias**: Penalized blind `Driver Wish / Pedal` classifications on high-roughness maps without pedal/APP axes.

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
