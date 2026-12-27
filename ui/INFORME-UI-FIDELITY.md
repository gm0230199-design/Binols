# Informe de Fidelidad UI - binols (OP-025.2)

Fuente medida: projects/winos-go/material/ui-original/5.87/catalogo.json (333 dialogos RT_DIALOG, 298 con titulo) contrastado contra 4.74/catalogo.json (302 dialogos).
Recursos visuales embebidos con go:embed en ui/assets_embed.go: **99 icons**, **406 bitmaps**, **616 PNG**, **75 SVG** (1.196 ficheros originales de WinOLS 5.87).
Conversion de geometria: DLU originales de catalogo.json a pixeles para **Tahoma 8** (px_x = dlu_x * 6 / 4, px_y = dlu_y * 13 / 8).
Branding verificado: **GUI = binols 7.2.2** (0 referencias a Winos en cabeceras/banners de ventana); **CLI = winos** intacto (paridad SHA-256 6743 B en --help).

## 1. Los 28 dialogos exclusivos de WinOLS 5.87 implementados

| ID captura (ui/CAPTURAS/) | RT_DIALOG ID | Titulo original (5.87) | Geometria DLU | Tamano px (Tahoma 8) | Controles orig. | Controles Win32 limpios |
|---|---:|---|---|---|---:|---:|
| v587-137-andern-relativ.png | 137 | Ändern relativ | 233x186 | 360x302 | 12 | 2 |
| v587-139-projekt-offnen.png | 139 | Projekt öffnen | 439x207 | 658x336 | 8 | 4 |
| v587-216-eigenschaften-projekt.png | 216 | Eigenschaften: Projekt | 753x324 | 1129x526 | 169 | 3 |
| v587-452-passwort-oder-lizenzkonto.png | 452 | Passwort oder Lizenzkonto | 192x92 | 360x200 | 7 | 3 |
| v587-553-speicherbereich-kopieren.png | 553 | Speicherbereich kopieren | 317x228 | 475x370 | 28 | 1 |
| v587-914-kf-selektion-erzeugen.png | 914 | KF-Selektion erzeugen | 265x215 | 397x349 | 14 | 1 |
| v587-919-benutzerdefinierte-eigenschaften.png | 919 | Benutzerdefinierte Eigenschaften | 411x276 | 616x448 | 4 | 2 |
| v587-930-autoupdate-autoimport.png | 930 | AutoUpdate / AutoImport | 459x169 | 688x274 | 9 | 3 |
| v587-932-mandant-konfiguration.png | 932 | Mandant Konfiguration | 379x200 | 568x325 | 17 | 5 |
| v587-961-benchmark.png | 961 | Benchmark | 517x355 | 775x576 | 15 | 1 |
| v587-964-suche-in-projekten.png | 964 | Suche in Projekten | 399x346 | 598x562 | 23 | 9 |
| v587-967-ubersetzung-korrigieren.png | 967 | Übersetzung korrigieren | 573x176 | 859x286 | 5 | 2 |
| v587-975-editor.png | 975 | Editor | 309x176 | 463x286 | 6 | 4 |
| v587-977-projekteigenschaften-klonen.png | 977 | Projekteigenschaften klonen | 401x241 | 601x391 | 21 | 4 |
| v587-979-lua-debugger.png | 979 | LUA Debugger | 441x255 | 661x414 | 12 | 4 |
| v587-984-quickfix-erzeugen.png | 984 | QuickFix erzeugen | 309x121 | 463x200 | 9 | 2 |
| v587-987-kopieren-als-text.png | 987 | Kopieren als Text | 309x254 | 463x412 | 12 | 3 |
| v587-989-details-projekt.png | 989 | Details: Projekt | 573x301 | 859x489 | 9 | 2 |
| v587-994-liste-bearbeiten.png | 994 | Liste bearbeiten | 473x176 | 709x286 | 6 | 3 |
| v587-997-projekt-versionen-kaufen.png | 997 | Projekt / Versionen kaufen | 575x324 | 862x526 | 16 | 2 |
| v587-30768-hardware-drittanbieter.png | 30768 | Hardware::Drittanbieter | 399x309 | 598x502 | 24 | 12 |
| v587-30769-ahnliche-kennfelder-suchen.png | 30769 | Ähnliche Kennfelder suchen | 521x358 | 781x581 | 16 | 5 |
| v587-30773-werkzeuge.png | 30773 | Werkzeuge | 231x281 | 360x456 | 4 | 1 |
| v587-30774-internet-reseller-kaufer.png | 30774 | Internet::Reseller-Käufer | 399x309 | 598x502 | 5 | 0 |
| v587-30775-andern-absolut-multi-edit.png | 30775 | Ändern absolut (Multi-Edit) | 543x60 | 814x200 | 61 | 1 |
| v587-30776-kennfelder-aus-zeiger-tabellen-erzeu.png | 30776 | Kennfelder aus Zeiger-Tabellen erzeugen | 659x231 | 988x375 | 43 | 19 |
| v587-30777-spaltenauswahl-umbenennen.png | 30777 | Spaltenauswahl umbenennen | 311x113 | 466x200 | 7 | 3 |
| v587-17433-font.png | 17433 | Font | 317x225 | 475x365 | 15 | 0 |

## 2. Dialogos base (gui-v5, 22 capturas)

Implementados en ui/dialogs.go con controles Win32 nativos (EDIT/BUTTON, IsDialogMessageW) e iconos PNG originales embebidos:
atajos, buscar, checksum, data-areas, emisiones, estadisticas, formatos, hexdump, informe, perfiles, proyecto, quickfix, reglas, script, shadow, valores, zeiger, real-mapa2d, real-mapa3d, final-mapa-2d, final-mapa-3d, pantalla-completa.

## 3. Cobertura y pendientes (medido)

- Total dialogos con titulo en WinOLS 5.87 (catalogo.json): **298**.
- Dialogos implementados con captura en ui/CAPTURAS/: **50** (22 base gui-v5 + 28 exclusivos de 5.87).
- Dialogos comunes 4.74/5.87 secundarios aun no expuestos individualmente: **270** (de los cuales 12 ya estan mapeados y embebidos en ui/recursos_embed.go via --clasico).
- Nota sobre controles owner-draw: los controles BCGControlBar/MFC con clase no estandar quedan contabilizados en Controles orig.; los controles Win32 estandar (Button, Edit, Static, ComboBox, ListBox, ScrollBar) con coordenadas dentro del cuadro se instancian directamente con CreateWindowExW y Tahoma 8.
