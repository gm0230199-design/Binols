# User Manual — Binols 7.3.2

> **Binols 7.3.2** is a native ECU map editor for Windows x64 (Windows 10 / Windows 11), written in pure Go (`CGO_ENABLED=0`), with zero external dependencies, 100% offline operation, and a dark Win32 interface in **36 languages**.

---

## 1. Download, Installation & Launch

All packages are **100% self-contained (`CGO_ENABLED=0`, zero runtime dependencies)** and available from GitHub **Releases**:

| Package | OS | Usage |
|---|---|---|
| [**`Binols-7.3.2-Windows-Setup.exe`**](https://github.com/gm0230199-design/Binols/releases/latest/download/Binols-7.3.2-Windows-Setup.exe) *(Recommended)* | **Windows 10 / 11 (x64)** | All-in-one installer embedding `binols.exe`, `binols-gui.exe`, `binols-chk32.exe`, `binols-hub.exe`, fonts, Neural Engine v4-Pro (`440k` params), and manuals. Installs into `%LOCALAPPDATA%\binols` with no administrator rights required. |
| [**`binols-7.3.2-win64.zip`**](https://github.com/gm0230199-design/Binols/releases/latest/download/binols-7.3.2-win64.zip) | **Windows 10 / 11 (x64)** | Portable mode: extract anywhere and run `binols-gui.exe` (or `binols.exe ui`). |
| [**`binols-7.3.2-linux-amd64.zip`**](https://github.com/gm0230199-design/Binols/releases/latest/download/binols-7.3.2-linux-amd64.zip) | **Linux (x86_64)** | Extract and run `bash install-linux.sh` or `./binols ui`. |
| [**`binols-7.3.2-darwin-arm64.zip`**](https://github.com/gm0230199-design/Binols/releases/latest/download/binols-7.3.2-darwin-arm64.zip) | **macOS (Apple Silicon arm64)** | Extract and run `bash install-macos.sh`. |
| [**`SHA256SUMS.txt`**](https://github.com/gm0230199-design/Binols/releases/latest/download/SHA256SUMS.txt) | **All** | SHA-256 cryptographic checksums to verify every package. |

- **Windows Defender / SmartScreen note:** Because **Binols** is free/non-commercial software without a paid commercial EV Authenticode certificate, Windows 11 may display a SmartScreen warning on the `.exe` installer. You can always use the portable **`binols-7.3.2-win64.zip`** archive and verify its integrity against `SHA256SUMS.txt`.
- **CLI mode:** Run `binols.exe --help` or `binols.exe --help-474` for scripting and all **111 WinOLS-style CLI subcommands**.

---

## 2. Interface Overview & Map Selection

1. **Top menu bar (8 menus + `⚙`)**: `Project`, `Edit`, `ECU`, `View`, `Misc`, `Window`, `Language`, `?`, and visual settings **`⚙`**.
2. **Band 1 — Format bar**: `8` / `16` / `32` / `Fl.` (Float32), `LoHi` / `HiLo`, `FF` (Hex) / `255` (Dec), `+/-` (Signed), `Phys` (ON by default), `%`, `Δ`, `Orig`, **`2D Bin`** (continuous whole-ROM `CreateDIBSection` waveform), **`Prev 3D`**.
3. **Band 2 — Quick toolbar**: `Open A2L`, `Open Bin` (supports `.bin`, `.mpc`, `.fls`, `.bak`, `.epr`, `.hex`, `.s19`, `.ols`, `.frf`/`.sgo`/`.odx`), `Save` (writes `.bak.bak` safely when saving `.bak` files), **`2D ⇄ 3D`** (instant switcher between last 2D view and 3D View), `Verify`, `Checksums`, `QuickFix`, `DTC Off`, `ECU Modules`, `CSV`, `AI Assistant`, `Neural Engine`.
   - In `⚙ UI / Theme`: configure **Text Size** (`Auto`, `75%`–`200%`), **Map Cell Size** (`75%`, `88%`, `100%`, `120%`), and **2D/3D Background** (`Workshop`, `Off`, `Custom...` PNG/JPG).
   - **Hexdump**: single-click selects/edits bytes; **double-click** on highlighted map bytes opens the map in `2D Table`. Modified maps are highlighted in amber inside `Map Selection` even in `All` view and refresh automatically on project version switches.
   - **ECU Identification & Calibration ID Card**: Project Dashboard & Project Properties auto-populate ECU model, MCU, HW, SW, SW Upgrade, Spare PN, Variant, and VIN (Bosch MD1/MG1/EDC17/MED17/EDC16/ME7, Magneti Marelli MM10JA/MJD/IAW, Delphi DCM, Continental/Siemens, Denso).
4. **Left Panel — Map Selection**:
   - Quick filters (`All`, `2D/3D Maps`, `1D Curves`, `Values`, `Modified`, `Marked`) and search box (`Ctrl+F`) matching **Map Name**, **WinOLS Description**, and **Folder**.
   - **WinOLS Collapsible Folder Tree & Descriptions**: display real folders imported from `.kp`/`.ols`/`.a2l` (or category folders) and cycle between `ID`, `WinOLS Description`, `ID + Description`, and `Translated`.
   - **Right-click Context Menu** on any map: *Edit Properties (`F2`)*, *Open in Separate Window (`Pin`)*, *Jump to Hexdump*, *Duplicate*, *Mark*, *Cycle ID/Description*, *Toggle/Expand/Collapse Folders*, and *Delete Map*.
5. **Main Workspace**:
   - Inline context bar: `Ver ▾` · `+ Ver` · `Cmp ▾` · **`View Orig` (`O`)** (instant non-destructive preview of Original/Reference values) · `Go To`.
   - Edit bar: `Cell value:` + `Apply` (`Enter`, edits full multi-cell selection) + `+1%` + `-1%` + **`%`** (`Shift+5` custom percentage dialog) + `Orig`.
   - Tabs: `2D Table`, `2D Chart`, `3D View`, `Hexdump`, `Project`, `Verify`, `Checksums`, `QuickFix`.

---

## 3. Projects, Drag & Drop, Compare & Multi-Map Windows

- **Drag & Drop a second `.bin`**: dropping another binary onto an open project shows a 4-option dark popup: **Import as new version**, **Load as compare reference (Diff)**, **Open in new tab**, or **Replace current binary**.
- **Compare with another binary (Diff)**: accessible from `Project → Compare with another binary`, `Cmp ▾ → Load compare binary`, or Drag & Drop. Updates `Cmp:`, registers the version in `.bproj`, and refreshes all diff highlights across 2D Table, 2D Chart, 2D Bin HD, 3D View, and Hexdump.
- **View Original Preview (`View Orig` / `O`)**: toggles between current Modified values and Original/Reference values without overwriting any edit (unlike `Del`/`F11` which restores bytes).
- **Project Properties & Vehicle Catalog on Import**: when opening a `.bin`, Project Properties lets you set Make/Model/Engine/ECU/HW/SW (toggleable via **`On import: ON/OFF`** inside Project Properties).
- **Local Projects Manager (`.bproj`) & Auto-Detection (`Ctrl+Shift+O`)**: open from `Project → PC Projects Manager (.bproj)...` (or `Ctrl+Shift+O`) to browse, search, open, and save `.bproj` projects stored in `Documents\Binols Projects`. When importing a `.bin`, Binols automatically scans your local project database for identical (100% CRC32) or similar (SW ID / byte similarity ≥75%) projects and offers 1-click **Open existing project**, **Import maps & metadata**, or **Create new project**.
- **Multi-Map Simultaneous Viewing (`Pin`) & Auto-Saved Perspective**: right-click any map → *Open in Separate Window (Pin)* or click **`Pin`** on any detached floating view to keep 2+ independent maps side by side. Floating window geometry automatically saves and restores its perspective.
- **Automatic `.a2l` Flash Base Alignment**: loading an `.a2l` over an already open `.bin` automatically detects standard flash base offsets (`0x800000`, etc.), clears stale filters, and selects the first valid 2D map.

---

## 4. Editing in the 4 Core Views

### 1. 2D Table (Heatmap)
- **True `1x1` Scalars**: scalar values open as `1x1` tables (never expanded to `8x8`).
- **Multi-cell Selection + `Enter`**: select any rectangular block or mask and press **`Enter`** (or type in `Cell value:`) to apply absolute values, math expressions (`+10%`, `-5%`, `+50`, `*1.08`), or progressive ramps (`0%..+10%`, `=100..200`) across the entire selection at once.
- **Custom `%` Shortcut (`%` / `Shift+5`)**: opens the custom percentage dialog with quick presets (`-10%`, `-5%`, `-2%`, `+2%`, `+5%`, `+10%`) and last-% memory.
- **Stronger Diff Highlighting**: modified cells display directional borders (green increase / coral decrease + amber inner frame & corner marker).
- **Axis Swap (`Ctrl+T` / `T`)**: transposes rows and columns on the active 2D/3D map (`Ctrl+Shift+T` opens a new project tab).
- **Map Properties (`F2` / `K`)**: 3-tab editor (`Map (Z)` | `X Axis` | `Y Axis`) including **Description**, decimal **Precision (`0..6`)**, **Reciprocal (`F/X+O`)**, `SkipBytes`, and `Mirror`.

### 2. 2D Chart HD & 2D Whole-ROM Waveform (`2D Bin`)
- **2D Chart HD**: antialiased 32-bit BGRA curve with hover crosshair (`MOD`/`ORI`/`Δ`), vertical drag editing (`Alt+Drag` bell curve, `Shift+Drag` range), `F` (Focus), `C` (Spline), `V` (Values), `Ctrl+Wheel` Y-zoom.
- **2D Bin HD (Whole-ROM Waveform)**: click **`2D Bin`** in the top bar or the **`2D Wave`** pill in the Hexdump header to browse the entire binary as a continuous 8/16/32-bit curve. Drag across a waveform (or press **`E`** Snap-to-Map) and press **`K`** to define a map pre-filled with detected address, dimensions, and format.

### 3. 3D View
- **Stable Win32 `CreateDIBSection` Renderer**: persistent DIB compositor prevents intermittent blank frames when switching quickly between maps.
- **Synchronized 2D ↔ 3D Selection & Editing**: selections made in 2D Table remain highlighted on the 3D mesh in amber. Click to pick a vertex, **`Ctrl+Drag`** to box-select an area on the 3D surface (`Ctrl+Click` extends a range), press **`Enter`** to apply values/expressions to the whole selection, or use **`Shift+Drag` vertically**, `+`/`-`, `Shift+5`, and `F11` with atomic `Ctrl+Z`.
- **Navigation & Context Menu**: Left-drag rotates (`Yaw`/`Pitch`), Right-drag pans, **short Right-click** opens the 3D context menu (`F2` Properties, `View Orig`, Axis Swap, Smooth, Restore), Wheel zooms, Double-click resets camera; keys `1`–`4` cameras, `W` wireframe, `Z` vertical scale, `B` workshop background.

### 4. Hexdump Pro Controls, 2D Block Selection & `Ctrl+F` Search
- **Clean Map Outline & In-Place Selection in Hexdump**: defined maps (A2L/DAM/KP/XDF/CSV/My Maps) are drawn with a clean uniform 1px outer outline, subtle background tint, and name tags (`▸ MapName (RxC)`) right in Hexdump (toggleable via **`Maps`**). Single-clicking a cell or map tag keeps you in Hexdump for direct editing; **double-click** the tag or use the right-click menu (**`Open map in 2D Table`** / **`Pin`**) to open it in 2D. Click **`2D Wave`** to jump to the continuous 2D waveform at the current offset.
- **2D Block Selection (`Block` / `Linear` pill) & Direct Inline Editing**: drag across multiple rows × columns (or click the left address column to select full rows) and edit directly in place without focusing the top input box — type values or expressions (`+50`, `-20`, `+10%`, `*1.05`, `/2`, `=1500`), `+`/`-`, `Shift+/-`, `Alt+Wheel`, `Enter`, or `Del`/`Orig` with atomic `Ctrl+Z` / `Ctrl+Y` and full 8/16/32-bit LoHi/HiLo/Float precision.
- **Leading Zeros (`000` pill, ON by default)**: pads 8-bit (`%03d`), 16-bit (`%05d`, e.g. `00515`), and 32-bit (`%010d`) decimal cells for clean alignment; signed negatives (`+/-`) keep a clean minus sign (`-135`).
- **Row Density (`Rows` pill) & Columns (`C-`/`C+` or `M`/`W`)**, plus `Ctrl+Left`/`Right` byte-phase alignment, `Ctrl+J` relative origin, `J` pointer jump (`Alt+Left` back), `B` bargraph, and `O` 8-category minimap legend.
- **Search in Hexdump (`Ctrl+F` or `Find` pill)**: explicit mode toggle for **`Decimal (8/16/32-bit)`** (single value OR space-separated sequence such as `515 1284 3340` respecting LoHi/HiLo, Signed/Float, and `±Tol`), **`Hex Bytes`** (`FA 00 70 6E`), and **`ASCII`** (`BOSCH`). Clicking a match jumps to Hexdump and highlights the **full matched byte/character span** in both Hex and ASCII columns.
- **Optional Auto Map Detection**: disabled by default on `.bin` open; enable anytime in `ECU → Auto-detect potential maps on open` or run on demand via `ECU → Detect potential maps`.

---

## 5. Display, HiDPI & Text Size (13.3" Laptops / 4K Monitors)

Click **`⚙`** (top-right) or `View / Misc → ⚙ Themes / Appearance...` for live changes with **zero restart**:
- **`Auto` (Per-Monitor V2 DPI)**: automatically tracks Windows DPI scaling (`100%..225%`) and rescales live across monitors.
- **Manual Text Size presets**: `90%`, `100%`, `115%`, `125%`, `150%`, `175%`, `200%` — ideal for compact high-DPI laptops (e.g. Dell XPS 13.3") and 4K displays.
- **18 dark themes**, Surface (`Matte`/`Glass`/`Tonal`), Corners, Icons, Blur/Acrylic/Mica, Opacity, and granular `.btheme v2` view colors.

---

## 6. Supported Formats (Import, Export, Diff, Offsets)

| Format | Import | Export | Technical Highlights |
|---|---|---|---|
| **WinOLS Map Pack (`.kp`)** | Yes (v1xx–v8xx) | Yes (v292) | Full binary parser for `"intern"` ZIP databases (WinOLS 2/4/5) + inline v1xx. Real ROM addresses, `DataOrg` (`2=16b HiLo`, `3=16b LoHi`, `4/5=32b`, `6/7=F32`), `Signed`, `Reciprocal (F/X+O)`, `Transposed`, WinOLS Folders, and X/Y EPROM axes. |
| **WinOLS Project (`.ols` / `.olsx`)** | Yes (unencrypted) | Yes (`.ols` v800) | Extracts Original + Modified ROM versions (Auto-Diff), vehicle metadata, Kennfeld maps, and automatic classic WinOLS reciprocal scaling (e.g. Digifant `Rev. Limiter`). |
| **ASAM ASAP2 / DAMOS (`.a2l`, `.dam`)** | Yes (1.61/1.71 + `.dam`) | Yes (1.61) | Multi-line & single-line `/begin.../end`, native Bosch DAMOS `.dam` (`/FWE`, `/KLI`, `/KFW`, `/STU`, `/UMR`, `/FKT` + `FESTWERT`/`KENNLINIE`/`KENNFELD` with Windows-1252 umlauts and `.dam`-renamed-to-`.a2l` fallback), `RAT_FUNC`, auto flash-base alignment, and 1-click offline DAMOS translator (`Ctrl+Alt+T`). |
| **CSV Map Packs (`.csv`)** | Yes (WinOLS/Binols/DAMOS) | Yes | Auto-detects `;`, `,`, and `\t` delimiters, WinOLS headers (`IdName`, `FolderName`, `StartAddr`, `Size` e.g. `16x11`, `DataOrg`, `bSigned`, decimal commas), and Drag & Drop auto-detection (Map Pack vs Datalog). |
| **TunerPro (`.xdf`)** | Yes (XML + v1.11) | Yes (XML) | Supports modern XML `<XDFFORMAT>` v1.50–1.70 (`<DEFAULTS>`, `<BASEOFFSET>`, Latin-1 sanitization) and legacy text v1.11 (`%%HEADER%%`/`%%TABLE%%`/`%%CONSTANT%%`). |
| **VAG Flash (`.frf` / `.sgo` / `.odx`)** | Yes (BYO-key) | Extracted `.bin` | Clean-room ISO 22901 ODX-F XML, ZIP, XOR, AES-128-CBC, and LZSS extractor with local DPAPI key vault (zero bundled proprietary keys). |
| **Binaries & Hex (`.bin`/`.ori`/`.mod`/`.bak`/`.hex`/`.s19`-`.s37`)** | Yes | Yes (atomic + `.bak`) | Preflight OOB check, automatic `.bak` backup, 90 ECU checksum profiles (incl. Bosch ME7.1/7.5 + TriCore RSA), and bidirectional format conversion (`Ctrl+Shift+S`). |
| **Projects, Patches & Tables (`.bproj v2`, `.bpatch`, `.csv`, `.json`, `.xlsx`, `.olc`, `.pep`, `.zip`)** | Yes | Yes | SHA-256 verified delta versions, exact binary & portable physical patches, multi-sheet `.xlsx` without Excel, PKWARE ZipCrypto password support. |

### Diff, Offsets & Shifted ROMs
- `ResolverDireccion` maps virtual flash addresses (`0x800000`, `0x80000000`, etc.) to raw binary offsets across reading, editing, and **multi-cell 1D/2D Diff (`CompararValores`)**.
- For shifted software revisions, use **KP Import Pro** (dual `Offset 1` + `Offset 2` + `Auto-Offset`) or **Sync / Compare Diff Offset**.

---

## 7. ECU Offline Suite, Checksums, AI & Lua 5.4

- **90 ECU Checksum Profiles + 31 base algorithms** (Bosch EDC15/16/17/ME7/ME9/MED17/MG1/MD1, Siemens/Continental, Marelli, Delphi, Denso, TCU, EEPROM, plus BYO 32-bit `binols-chk32.exe` bridge).
- **100% Offline ECU Suite**: DTC Manager (`Ctrl+Alt+D`, A2L + SAE J2012), 17 ECU OFF Modules & 1-Click Recipes (`Ctrl+Alt+E`, including `TVSAG0`/`TVSAGO`/`SCHUBABSCHALTUNG` in Pops & Bangs), Datalog Viewer & Live Cell Tracing (`Ctrl+Alt+L`), TwinFinder & LEGION Consensus (`Ctrl+Alt+M`), 56-tool Multi-Turn AI Assistant (`Ctrl+Shift+A`), and pure-Go Lua 5.4 Sandbox (`Ctrl+Alt+U`, 108 WinOLS-compatible API functions).

---

## 8. Daily Auto-Updater, Neural Engine v3 & BinECU Hub Privacy

- **Daily Auto-Updater (Binols + Neural Engine v3)**: every **24 hours** (and manually via **`? → Check for Updates...`**), Binols checks GitHub Releases (`gm0230199-design/Binols`) and the signed Neural Engine v3 OTA pack (`gm0230199-design/BinECU`) via ETag `304`. Updates are displayed with scrollable release notes and cryptographically verified via **SHA-256** against `SHA256SUMS.txt` (anti-SSRF enforced).
- **Neural Engine v3 Anti-Bias Calibration**: reduces false `Driver Wish / Pedal` classifications on high-roughness maps lacking pedal/APP axes.
- **BinECU Hub Privacy Guarantee**: **Binols NEVER uploads raw `.bin` files, full ECU dumps, or user tunes to BinECU or any external server.** When Auto-Share is enabled, only anonymized mathematical deltas/coordinates (signed with Ed25519 + SHA-256 PoW) are shared every 24 hours. You can disable Auto-Share in 1 click inside **`Misc → Neural Engine / Compatibility Packs`** for strictly zero-network offline operation.

---

## 9. Keyboard & Mouse Shortcuts

| Shortcut | Action |
|---|---|
| `Ctrl+O` / `Ctrl+B` | Open Definition (`.a2l`/`.dam`/`.xdf`/`.kp`/`.ols`/`.csv`) / Open Binary (`.bin`/`.hex`/`.s19`) |
| `Ctrl+Shift+O` | Open Local Projects Database (`.bproj`) |
| `Ctrl+S` / `Ctrl+Shift+S` | Save Binary (`.bak` + auto-checksum) / Save As (`.bin`/`.hex`/`.s19`) |
| `Ctrl+Z` / `Ctrl+Y` | Undo / Redo |
| `Ctrl+C` / `Ctrl+V` / `Ctrl+A` | Copy / Paste (Excel/WinOLS matrices or hex bytes) / Select All |
| `Enter` | Apply value/expression to entire multi-cell selection |
| `%` (`Shift+5`) | Custom Percentage Change dialog on active selection |
| `O` / `View Orig` | Toggle non-destructive Original/Reference preview in 2D/3D |
| `Ctrl+T` / `T` | Axis Swap (`X↔Y`) in 2D/3D (`Ctrl+Shift+T` opens a new project tab) |
| `Ctrl+W` / `Ctrl+Tab` | Close tab / Next project tab |
| `Ctrl+F` | Focus Map search (or open Hexdump Decimal/Hex/ASCII Search in Hexdump) |
| `Ctrl+1` / `Ctrl+2` / `Ctrl+3` / `Ctrl+4` | 2D Table / 2D Chart / Tri-View / Hexdump |
| `F2` / `K` | Map Properties Pro (`Description`, `Precision`, Axes X/Y, Reciprocal) |
| `U` / `Ctrl+D` | Toggle Live Differences Panel / Differences overview |
| `S` / `I` / `Del` (`F11`) | Smooth / Interpolate / Restore selected cells to Original |
| `+` / `-` (`Shift` = `±1%`, `Ctrl` = `±10`) | Adjust selected cells |
| `Ctrl+K` / `Ctrl+Shift+P` | Fuzzy Command Palette |
| `Right-click` | Context menu in Map Selection, 2D Table, 2D Chart/2D Bin, 3D View, and Hexdump |

---

## 10. Built-in Help (`?`), Support & License

- Click **`?`** in the top bar to open the **Complete User Manual** (automatically opens in English when the UI is in English or non-Spanish, with an **`EN / ES`** toggle button, live search, and topic jump buttons).
- **Support Binols on Ko-fi**: **[https://ko-fi.com/vsg402036](https://ko-fi.com/vsg402036)** — *Please support the continued development of the Binols project — every little bit helps keep the effort going.*
- **License**: **PolyForm Noncommercial 1.0.0** (`Copyright (c) 2026 pucho`) — free for personal and educational use; commercial sale/use requires written permission. See [LICENSE](LICENSE).
