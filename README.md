# Binols 7.3.2 — Native ECU Calibration & Map Editor

**Co-Developer:** `pucho`  
**License:** [PolyForm Noncommercial 1.0.0](LICENSE) *(Noncommercial only — commercial use and resale prohibited)*  
**Stack:** Pure Go (`CGO_ENABLED=0`, zero external dependencies, 100% offline desktop GUI & CLI for Windows 10/11 x64 plus pure-Go BGRA cross-platform builds for Linux x64 and macOS arm64).

**Binols** is a high-performance, native ECU calibration editor and CLI toolkit designed to inspect, visualize, verify, and safely modify automotive ECU binary images (`.bin`, `.mpc`, `.fls`, `.bak`, `.hex`, `.s19`, `.ori`, `.mod`, `.epr`, `.frf`/`.sgo`/`.odx`) paired with ASAM ASAP2 (`.a2l`), TunerPro (`.xdf`), WinOLS (`.ols` / `.olsx` / `.kp` v1xx–v859+ / `.olc`), `.bproj v2` multi-version workspaces, and in-memory `.zip` containers.

---

## Download & Install (All Platforms — Zero Dependencies)

Choose the package for your operating system (all builds are self-contained `CGO_ENABLED=0` with zero external runtimes):

| Download (Direct Link) | Platform | Type & Notes |
|---|---|---|
| [**`Binols-7.3.2-Windows-Setup.exe`**](https://github.com/gm0230199-design/Binols/releases/latest/download/Binols-7.3.2-Windows-Setup.exe) *(Recommended)* | **Windows 10 / 11 (x64)** | **All-in-one self-contained `.exe` installer** (all binaries, fonts, Neural v4-Pro pack & ES/EN manuals embedded inside — double-click, no admin rights, no Go/Python/.NET/VC++ needed). |
| [**`binols-7.3.2-win64.zip`**](https://github.com/gm0230199-design/Binols/releases/latest/download/binols-7.3.2-win64.zip) | **Windows 10 / 11 (x64)** | Portable ZIP (`binols-gui.exe`, `binols.exe`, `binols-chk32.exe`, `binols-hub.exe`, `binols-setup.exe`). |
| [**`binols-7.3.2-linux-amd64.zip`**](https://github.com/gm0230199-design/Binols/releases/latest/download/binols-7.3.2-linux-amd64.zip) | **Linux (x86_64)** | Pure-Go X11 BGRA workspace + CLI + Hub + 1-step `install-linux.sh`. |
| [**`binols-7.3.2-darwin-arm64.zip`**](https://github.com/gm0230199-design/Binols/releases/latest/download/binols-7.3.2-darwin-arm64.zip) | **macOS (Apple Silicon arm64)** | Pure-Go BGRA workspace + CLI + Hub + 1-step `install-macos.sh`. |
| [**`SHA256SUMS.txt`**](https://github.com/gm0230199-design/Binols/releases/latest/download/SHA256SUMS.txt) | **All platforms** | Cryptographic SHA-256 verification checksums for every release asset. |

*All releases and source archives (`zip` / `tar.gz`) are also listed on the [Releases page](https://github.com/gm0230199-design/Binols/releases).*

---

## Key Features

### Native Win32 Dark Desktop GUI & Free IDE Docking
* **Per-Monitor V2 HiDPI Auto-Scaling + Live Text Size (`75%–200%`), Map Cell Size (`75%–120%`) & Custom 2D/3D Background**: Automatically tracks Windows Per-Monitor V2 DPI (`GetDpiForWindow`/`WM_DPICHANGED`) and provides live presets in `⚙ UI / Theme` for Text Size (`Auto`, `75%`, `85%`, `100%`, `115%`, `125%`, `150%`, `200%`), Map Cell Size (`75%`–`120%` to fit entire 16×16+ tables on screen), and 2D/3D Background (`Workshop`, `Off`, or `Custom...` PNG/JPG).
* **ECU Identification & Calibration ID Card**: Automatic HW/SW/SW-Upgrade/Spare PN/MCU/Variant/VIN detection (Bosch MD1/MG1/EDC17/MED17/EDC16/ME7, Magneti Marelli MM10JA/MJD/IAW, Delphi DCM, Continental/Siemens, Denso) displayed on the Project Dashboard and auto-populated in Project Properties.
* **Native Win32 Dark Desktop GUI & Embedded Manual (`?`)**: Native Windows 10/11 DWM Dark Title Bar, embedded `Geist` / `Geist Mono` fonts, dark modal dialogs (`gui_dialog_windows.go`), interactive searchable **Full User Manual Viewer** in `?`, **18 dark themes** + **Granular Per-View Color Editor** (`.btheme v2`), and **Daily Auto-Updater** (GitHub Releases SHA-256 verified + Neural Engine v3 OTA `.bpack` with scrollable release notes dialog).
* **Multi-Project Workspace Tabs (`Ctrl+T`/`Ctrl+W`/`Ctrl+Tab`)**: Up to 12 isolated document sessions in a single window with live **Cross-Tab Compare** from the inline project context bar (`Ver ▾`, `+ Ver`, `Cmp ▾`, `Ir a`).
* **Free Drag-and-Drop IDE Panel Docking & Multi-Monitor Views**: Drag the Map Explorer (`Left`/`Right`) or live `Differences` panel (`Right`/`Left`/`Bottom`/Floating) with a translucent theme-accented drop-zone overlay, detach synchronized multi-monitor views, and save/restore full layouts in `perspectives.json`.
* **36-Language Live UI (`i18n`)**: Instant switching across **36 languages** (24 official EU languages + 10 Asian languages + `ru`/`ar`) via multi-column menu with zero restart and automated zero-leak regression tests.
* **Left Explorer Pro & Welcome Hub**: 6 quick filter chips (`All`, `Maps 2D/3D`, `Curves 1D`, `Values`, `Modified`, `Marked`), list zoom (`-/+`), MRU strip, offline **2,121-profile Vehicle/ECU Catalog**, and an automotive-styled Welcome Hub synced to the active theme.
* **Tri-View (`Ctrl+3`), 2D Table, 2D Bin HD AA, 2D Chart HD AA, 3D Surface Pro & Hexdump Pro**:
  * Synchronized **Tri-View** (2D Table + 3D/2D + Hexdump), **Mapas Paralelos** (`Ctrl+Alt+P`), `Row Bar` sparkline, `SliderEdit` (`Ctrl+Alt+S`), `Bulk Edit`, and WinOLS math expressions (`+10%`, `0%..+10%`, `=2200`).
  * **2D Bin HD AA**: 32-bit BGRA anti-aliased waveform, panoramic horizontal minimap + zoom slider, shaded 3D preview, and 5-stage mathematical analyzer + `E` Snap-to-Map.
  * **3D Surface Engine Pro**: SDF anti-aliased Z-buffer renderer, 60 Hz inertia, picking + `Shift+Drag` Z-editing, 3D Ghost Diff, interactive **X/Y Slice Planes**, optional OpenGL (`opengl32.dll`), and workshop background (`B`).
  * **Hexdump Pro**: 2D rectangular block selection (`rows × cols` via `Block`/`Linear` pill) with direct inline value/expression editing (`+50`, `+10%`, `*1.05`, `Alt+Wheel`, `Enter`), leading-zero unsigned decimal alignment (`00515` via `000` pill), adjustable row density (`Rows` pill), `C-`/`C+` column pills (`M`/`W`), `Ctrl+F` Hex byte-sequence / ASCII / numeric value search, 8-category vertical minimap, relative origin (`Ctrl+J`), pointer jump (`J`/`Alt+←`), cell bargraph (`B`), and persistent bookmarks (`Ctrl+F5`).
  * **Clean Binary Workflow**: Optional Auto-Detect Potential Maps (OFF by default on `.bin` open, toggleable in `ECU` menu) and 1-click **Import file as version to compare** directly from `Ver ▾` / `Cmp ▾` / `Project`.

### Offline Automotive Suite, Neural v4-Pro, AI & Lua 5.4 (100% Local & Zero-Trust)
* **Neural Engine v4-Pro (`440,488` params = `5.2×` v3, `INT8`, 2D `8×8` mini-CNN + `3×SwiGLU(256)` + 80 raw/physical tabular features, FFA-LoRA + `[OOD]`)** + hardened opt-in federated learning hub (`binols-hub.exe`, exact `ΔW` aggregation, dual Byzantine cosine guard, FP32 master checkpoint, 20-case Gatekeeper, Ed25519 + PoW SHA-256 — never uploads raw ECU binaries). Full backward compatibility with v1/v2/v3 `.bpack` packs.
* **Offline DTC Manager (`Ctrl+Alt+D`)**: Dual-path A2L + structural SAE J2012 scanner with 10 subsystem pills and atomic rollback.
* **17 ECU OFF Modules & 1-Click Recipes (`Ctrl+Alt+E`)**: 3-layer hybrid scanner (A2L + binary heuristics + Neural v3), OBD Unlock, Porsche/Continental BCM decoder, and legal 32-bit BYO-DLL bridge (`binols-chk32.exe`).
* **1-Click Offline Bosch DAMOS Translator (`Ctrl+Alt+T`)**: `<5 ms` local translation across 36 languages.
* **Datalog Viewer, PullDetector & Live Cell Tracing (`Ctrl+Alt+L`)**: Pure-Go parser (`VehiCAL`, `Autotuner`, `VCDS`, `ME7Logger`, OBD CSV) with 2D/3D live RPM×Load trace overlay and Neural v3 ingestion.
* **TwinFinder (MinHash) & LEGION Consensus Miner (`Ctrl+Alt+M`)**: Cross-ROM twin search and consensus mining feeding LoRA updates.
* **Multi-Turn AI Assistant (`Ctrl+Shift+A`)**: 56 deterministic read/propose tools, isolated DPAPI provider keys (Local Ollama + Gemini, Groq, OpenRouter, OpenAI, DeepSeek, Anthropic, Custom), explicit apply confirmation, and persistent AI Undo.
* **Pure-Go Lua 5.4 Scripting Sandbox (`Ctrl+Alt+U`)**: 108 WinOLS-compatible API functions, SHA-256 script trust store, deny-all network policy, `<1 ms` cancellation, and auto-snapshot rollback.

### Formats, Containers, Checksums & Cross-Platform CLI
* **Full Format Compatibility (Import, Export, Diff & Offsets)**:
  * **WinOLS Map Packs (`.kp` v1xx–v8xx)**: Structural binary parser for WinOLS 2/4/5 embedded ZIP `"intern"` map databases (real ROM addresses, WinOLS `DataOrg` endianness, `Signed`, `Reciprocal`, folders, and EPROM X/Y axes) + `.kp` v292 round-trip export.
  * **WinOLS Projects (`.ols`/`.olsx`)**, **ASAM ASAP2 1.61/1.71 & DAMOS (`.a2l`)** (single-line blocks, `""` escaped quotes, selective import, 1-click translator), **TunerPro `.xdf`** (both XML v1.50–1.70 and legacy text v1.11 + export), **VAG `.frf`/`.sgo`/`.odx`** BYO-key flash extractor, **`.bin`/`.ori`/`.mod`/`.bak`/`.hex`/`.s19`-`.s37`**, **Portable Patches (`.bpatch`/`.rxpatch`)**, **`.bproj v2`** delta branches, **`.zip` Auto-Diff**, **Excel `.xlsx`**, **`.csv`**, **`.json`**, **`.olc`**, and **`.pep`**.
  * **Virtual Flash & Shifted-ROM Diffs/Offsets**: Full `MEMORY_SEGMENT` virtual base (`0x800000` etc.) and shifted-ROM resolution in both editor and `CompararValores` Diff engine, plus dual-offset KP Auto-Offset.
* **90 Checksum Profiles + Structural Family Engines** (Bosch ME7.1/7.5, EDC15, EDC16/MED9, Siemens, EDC17/MED17 TriCore RSA-1024) + automatic checksum update on atomic `Ctrl+S`.
* **Scriptable CLI (`111/111` extended `--help-474` commands)**: Full batch editing, diff, search, MDI session, and offline Hardware (`BDM`/`BSL`/`EPROM`, address/data pin permutation, OLS simulator & visualizer) commands.
* **Cross-Platform Pure-Go (`CGO_ENABLED=0`)**: Interactive 32-bit BGRA GUI workspace (`ui/crossplatform_gui.go`) with pure-Go X11 wire protocol over Unix sockets on Linux (`linux/amd64`) and headless/portable BGRA surface on macOS (`darwin/arm64`).

---

## Building from Source

Requires Go 1.22+ (`CGO_ENABLED=0`, no C compiler or external packages needed):

```powershell
# Static analysis & full unit/UI test suite
$env:CGO_ENABLED = "0"
go vet ./...
go test -count=1 ./...

# Reproducible Windows production binaries
go build -trimpath -ldflags="-s -w" -o binols.exe ./cmd/binols
go build -trimpath -ldflags="-s -w -H windowsgui" -o binols-gui.exe ./cmd/binols-gui
go build -trimpath -ldflags="-s -w" -o binols-hub.exe ./cmd/binols-hub
go build -trimpath -ldflags="-s -w -H windowsgui" -o binols-setup.exe ./cmd/binols-setup
$env:GOARCH = "386"; go build -trimpath -ldflags="-s -w" -o binols-chk32.exe ./cmd/binols-chk32

# Cross-platform pure-Go builds (Linux x64 & macOS arm64)
$env:GOOS = "linux";  $env:GOARCH = "amd64"; go build -trimpath -ldflags="-s -w" -o binols-linux-amd64 ./cmd/binols
$env:GOOS = "darwin"; $env:GOARCH = "arm64"; go build -trimpath -ldflags="-s -w" -o binols-darwin-arm64 ./cmd/binols
```

---

## Quick Usage

### Desktop GUI & CLI
Launch `binols-gui.exe` (or install via `binols-setup.exe`), or run directly from the terminal:

```powershell
.\binols.exe ui path\to\calibration.a2l path\to\ecu_flash.bin
.\binols.exe --help-474
```

### Key Shortcuts
* `Ctrl+O` / `Ctrl+B` — Open definition/project or binary image
* `Ctrl+T` / `Ctrl+W` / `Ctrl+Tab` — New / Close / Next workspace project tab
* `Ctrl+K` — Fuzzy Command Palette
* `Ctrl+S` / `Ctrl+Shift+S` — Atomic save / Save Binary As (`.bin`, `.hex`, `.s19`)
* `Ctrl+1..4` — 2D Table / 2D Chart / Tri-View / Hexdump
* `Ctrl+Alt+B` / `Ctrl+Alt+H` — Delta Branches / Universal 64-bit Hex Compare
* `Ctrl+Alt+D` / `Ctrl+Alt+E` — Offline DTC Manager / 1-Click ECU OFF Recipes
* `Ctrl+Alt+L` / `Ctrl+Alt+T` / `Ctrl+Alt+M` — Datalog Viewer / DAMOS Translator / LEGION Consensus
* `Ctrl+Shift+A` / `Ctrl+Alt+U` — Multi-Turn AI Assistant / Lua 5.4 Scripting Sandbox

### Documentation
* User Manual (English): [MANUAL_EN.md](MANUAL_EN.md)
* User Manual (Spanish): [MANUAL_DE_USO.md](MANUAL_DE_USO.md)
* Architecture & Extensibility: [ARCHITECTURE.md](ARCHITECTURE.md)
* Checksum & Plugin Catalog (90 profiles): [docs/PLUGINS.md](docs/PLUGINS.md)
* Contributing Guide: [CONTRIBUTING.md](CONTRIBUTING.md)
* Security Policy: [SECURITY.md](SECURITY.md)
* Changelog: [CHANGELOG.md](CHANGELOG.md)

### Daily Autonomous Neural Mesh & OTA Updates
* **24 h Federated Upload & Download:** Binols anonymously uploads Ed25519 + SHA-256 PoW signed LoRA v3 deltas (never raw ROMs) once per 24 h to the Cloudflare Workers + KV Mesh Hub (`gm0230199-design/BinECU`) and automatically checks once per 24 h for new Ed25519-signed `latest.bpack` releases via `ETag` (`304 Not Modified`) with hot-apply and atomic rollback (`previous.bpack`).
* **Verified Standards:** ASAM ASAP2 1.61, Intel HEX (`IHEX32`), Motorola S-Record (`S37`), IEEE 754 `Float32`/`Float64`, SAE J2012 DTC, CRC-32 IEEE & TriCore `0x04C11DB7` + RSA-1024, OWASP/CWE hardening (CWE-22 Zip-Slip, CWE-409 Zip-Bomb, CWE-918 Anti-SSRF/Open-Redirect, Zero-Trust Lua 5.4 sandbox), Go `-race` clean, and WCAG 2.1 AA/AAA across all 18 dark themes.

### Support the Project
Please support the continued development of the Binols project — every little bit helps keep the effort going:
* **Ko-fi:** [https://ko-fi.com/vsg402036](https://ko-fi.com/vsg402036) (also accessible directly from the startup widget's **Support on Ko-fi** button).

---

## License

Released under the **PolyForm Noncommercial License 1.0.0** (`Copyright (c) 2026 pucho`) — free for personal, educational, and noncommercial use; **commercial use and resale are strictly prohibited** without written permission. See [LICENSE](LICENSE) for full details.
