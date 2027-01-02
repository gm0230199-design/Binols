# Manual de Usuario — Binols 7.3.2

> **Binols 7.3.2** es un editor nativo de mapas ECU para Windows x64 (Windows 10 / Windows 11), escrito en Go puro, sin dependencias externas, 100 % offline y con interfaz oscura Win32 en **36 idiomas** (los 24 oficiales de la Unión Europea + 10 idiomas asiáticos + `RU` y `AR`).

---

## 1. Descarga, instalación y arranque (todas las plataformas)

Todos los paquetes son **100 % autocontenidos (`CGO_ENABLED=0`, cero dependencias externas)** y se descargan directamente desde **Releases**:

| Paquete (descarga directa) | Sistema | Cómo usarlo |
|---|---|---|
| [**`Binols-7.3.2-Windows-Setup.exe`**](https://github.com/gm0230199-design/Binols/releases/latest/download/Binols-7.3.2-Windows-Setup.exe) *(Recomendado)* | **Windows 10 / 11 (x64)** | **Instalador `.exe` todo-en-uno** con todos los binarios (`binols.exe`, `binols-gui.exe`, `binols-chk32.exe`, `binols-hub.exe`), fuentes, Motor Neuronal v4-Pro (`440k` params) y manual embebidos dentro. Haz doble clic (no requiere administrador ni Go/Python/.NET/VC++); instala en `%LOCALAPPDATA%\binols`, crea accesos directos y registra el desinstalador. |
| [**`binols-7.3.2-win64.zip`**](https://github.com/gm0230199-design/Binols/releases/latest/download/binols-7.3.2-win64.zip) | **Windows 10 / 11 (x64)** | **Modo portátil**: descomprime en cualquier carpeta y abre `binols-gui.exe` (o `binols.exe ui`). |
| [**`binols-7.3.2-linux-amd64.zip`**](https://github.com/gm0230199-design/Binols/releases/latest/download/binols-7.3.2-linux-amd64.zip) | **Linux (x86_64)** | Descomprime y ejecuta `bash install-linux.sh` (instala `binols`, `binols-hub` y acceso directo `.desktop`) o corre `./binols ui`. |
| [**`binols-7.3.2-darwin-arm64.zip`**](https://github.com/gm0230199-design/Binols/releases/latest/download/binols-7.3.2-darwin-arm64.zip) | **macOS (Apple Silicon arm64)** | Descomprime y ejecuta `bash install-macos.sh` (crea `~/Applications/Binols/Binols.command` y enlace `binols`). |
| [**`SHA256SUMS.txt`**](https://github.com/gm0230199-design/Binols/releases/latest/download/SHA256SUMS.txt) | **Todos** | Sumas criptográficas SHA-256 para comprobar la integridad de cualquier descarga. |

- **Nota sobre Windows Defender / SmartScreen:** como **Binols** es un proyecto gratuito sin certificado comercial EV de pago, Windows 11 puede mostrar una advertencia al ejecutar el instalador `.exe`. Si lo prefieres, puedes usar directamente el paquete portátil **`binols-7.3.2-win64.zip`** y verificar su huella criptográfica contra `SHA256SUMS.txt`.
- **Modo consola (CLI):** ejecuta `binols.exe --help` o `binols.exe --help-474` (`./binols` en Linux/macOS) para automatización, scripting y los **111 subcomandos** WinOLS de consola.

---

## 2. Recorrido rápido de la interfaz

La ventana principal de **Binols** se divide en 5 zonas:

1. **Barra de menú superior (8 menús + `⚙`)**: `Proyecto`, `Editar`, `ECU`, `Vista`, `Varios`, `Ventana`, `Idioma`, `?` y el botón de configuración visual **`⚙`** (esquina superior derecha).
2. **Banda 1 — Barra de formato**:
   - Tamaño de dato: `8` (8-bit), `16` (16-bit), `32` (32-bit), `Fl.` (Float32 IEEE).
   - Orden de bytes: `LoHi` (Little Endian) / `HiLo` (Big Endian).
   - Base y signo: `FF` (Hexadecimal), `255` (Decimal), `+/-` (Signed), `Phys` (activo por defecto: valores físicos `CompuMethod` vs crudos), `%`, `Δ` y `Orig` (vista previa del original).
   - Modos especiales: `2D Bin` (osciloscopio binario HD continuo `CreateDIBSection`), `Prev 3D` (vista previa 3D HD flotante sobre 2D Bin).
3. **Banda 2 — Barra de herramientas rápida**:
   `Abrir A2L` · `Abrir Bin` · `Guardar` · `2D ⇄ 3D` (alterna instantáneamente entre tu última vista 2D y Vista 3D) · `Verificar` · `Checksums` · `QuickFix` · `DTC Off` · `Módulos ECU` · `CSV` · `Asistente IA` · `Motor Neuronal`.
   - En `⚙ UI / Tema` puedes ajustar **Tamaño de texto** (`Auto`, `75%`–`200%`), **Tamaño de celda** (`75%`, `88%`, `100%`, `120%`) y **Fondo 2D/3D** (`Taller`, `Apagado`, `Personalizado...`).
   - En **Hexdump**, un clic selecciona/edita bytes y **doble clic** sobre bytes de un mapa lo abre directamente en `Tabla 2D`; en **Selección de mapas**, los mapas modificados se resaltan en ámbar incluso en el filtro `Todos` y se actualizan automáticamente al cambiar de versión.
   - En la pestaña **Proyecto**, la tarjeta **Identificación ECU y Calibración** muestra automáticamente `Modelo ECU`, `MCU`, `HW`, `SW`, `SW Upgrade`, `Spare PN`, `Variante` y `VIN` (también autorrellenados en Propiedades del Proyecto).
4. **Panel izquierdo — Selección de mapas**:
   - Botón de sesión (`Session`), filtros rápidos (`Todos`, `Mapas 2D/3D`, `Valores`, `Modificados`, `Marcados`), cuadro de búsqueda (`Ctrl+F`) con botón `Limpiar` (filtra por **Nombre**, **Descripción** y **Carpeta**) y lista oscura ordenable por **Tipo**, **Dirección**, **Nombre** y **Tamaño**.
   - **Carpetas colapsables estilo WinOLS y descripciones**: muestra jerarquía de carpetas reales (importadas de `.kp`/`.ols`/`.a2l` o agrupadas por categoría) y alterna la visualización entre `ID`, `Descripción WinOLS`, `ID + Descripción` y `Traducido`.
   - **Menú contextual con clic derecho** sobre cualquier mapa: *Editar propiedades (`F2`)*, *Abrir en ventana independiente (`Pin`)*, *Ir a Hexdump*, *Duplicar*, *Marcar*, *Cambiar modo ID/Descripción*, *Alternar/Expandir/Colapsar carpetas* y *Eliminar mapa*.
5. **Área principal — 8 pestañas y barra de edición**:
   - Barra de contexto inline: `Ver ▾` · `+ Ver` · `Cmp ▾` · **`Ver Orig` (`O`)** (alterna vista previa del binario Original/Referencia sin destruir ediciones) · `Ir a`.
   - Barra superior de edición: `Valor celda:` + `Aplicar` (`Enter`, edita toda la selección múltiple) + `+1%` + `-1%` + **`%`** (`Shift+5` porcentaje personalizado) + `Orig` + indicador de selección actual.
   - Pestañas: `Tabla 2D`, `Gráfica 2D`, `Vista 3D`, `Hexdump`, `Proyecto`, `Verificar`, `Checksums`, `QuickFix`.

---

## 3. Referencia completa de los 8 menús

### Menú `Proyecto`
| Opción | Atajo | Qué hace |
|---|---|---|
| **Abrir archivo A2L / XDF / KP...** | `Ctrl+O` | Carga definiciones `.a2l` (ASAP2/DAMOS), `.xdf` (TunerPro XML v1.50-1.70 y texto legacy v1.11), `.kp` (WinOLS Map Pack v1xx–v859+ con parser binario `"intern"` y soporte directo ZIP WinOLS 5.0), `.ols`/`.olsx`/`.olc` (WinOLS) o `.zip` (incluso protegidos con contraseña PKWARE ZipCrypto). |
| **Abrir Binario (.bin / .mpc / .fls / .bak / .hex / .s19)...** | `Ctrl+B` | Carga imagen ECU en binario plano (`.bin`/`.mpc`/`.fls`/`.ori`/`.mod`/`.bak`/`.epr`/`.dec`/`.read`), Intel HEX (`.hex`), Motorola S-Record (`.s19`/`.s28`/`.s29`/`.s37`/`.mot`), extractores flash VAG (`.frf`/`.sgo`/`.odx`), proyectos WinOLS (`.ols`/`.olsx` sin cifrar) o `.zip` (con Auto-Diff si incluye original + modificado). Al guardar un `.bak`, el respaldo se escribe como `.bak.bak` sin sobrescribir el original. |
| **Importar archivo como versión para comparar...** | — | También accesible desde los desplegables `Ver ▾` y `Cmp ▾`: importa directamente otro binario (`.bin`/`.ori`/`.mod`/`.bak`/`.hex`/`.s19`) como nueva versión del proyecto activo y activa el Diff byte a byte al instante. |
| **Abrir proyecto (.bproj)... / Guardar proyecto (.bproj)...** | — | Guarda y reabre proyectos multi-versión nativos `.bproj` (con imagen original verificada por SHA-256, deltas comprimidos, metadatos ECU y marcadores persistentes). |
| **Gestor de proyectos en PC (.bproj)...** | `Ctrl+Shift+O` | Catálogo local estilo WinOLS (`Documentos\Binols Projects`) con buscador, guardado automático al guardar metadatos y **autodetección al importar `.bin`** cuando ya existe un proyecto idéntico (100% CRC32) o similar (SW/similitud ≥75%). |
| **Arrastrar y soltar un segundo `.bin`** | Drag & Drop | Al soltar otro binario sobre un proyecto ya abierto aparece un diálogo rápido para elegir: **Importar como versión**, **Cargar como referencia de comparación (Diff)**, **Abrir en nueva pestaña** o **Reemplazar binario actual**. |
| **Nueva versión / Versiones del proyecto...** | — | Crea snapshots nombrados (`Stage v1`, `v2`, ...) y alterna entre versiones manteniendo el Original para Diff en vivo. |
| **Comparar con otro binario (Diff)...** | — | Carga un segundo binario como referencia original (también desde `Cmp ▾`), registra la versión en el proyecto y activa el resaltado Diff en Tabla 2D, Gráfica 2D, 2D Bin HD, Hexdump y Vista 3D. |
| **Importar binario similar...** | — | Analiza similitud %, `diffOffset` óptimo y zonas protegidas **IMMO / EEPROM / VIN / Boot** para importar como versión `.bproj`, abrir como Diff o transferir mapas calibrados excluyendo zonas IMMO (con `Ctrl+Z` atómico). |
| **Propiedades del Proyecto...** | — | Muestra perfil ECU autodetectado, catálogo de vehículos (Marca/Modelo/Motor/ECU), metadatos editables persistidos en `.bproj`, **Suma 8-bit (`Ori` vs `Cur`)**, **CRC32 / CVN** y conmutador **`Al importar: ON/OFF`** para mostrar u omitir automáticamente este asistente al cargar un `.bin`. |
| **Importar WinOLS (.ols / .olsx / .kp / .olc / .zip)...** | — | Acceso directo para importar proyectos y Map Packs de WinOLS (extrae binarios Original/Modificado con Auto-Diff y mapas definidos en `.ols`/`.olsx` sin cifrar; detecta bloqueo DRM EVC). |
| **Guardar binario (.bak)** | `Ctrl+S` | Ejecuta Preflight OOB, recalcula checksums (si Auto-checksum está activo), crea copia `.bak` y sobrescribe atómicamente el archivo abierto. |
| **Guardar binario como (.bin/.hex/.s19)...** | `Ctrl+Shift+S` | Guarda el binario editado con otro nombre o **convirtiendo de formato** entre `.bin`, Intel HEX (`.hex`) y Motorola S-Record (`.s19`). |
| **Exportar CSV...** | — | Exporta tabla resumen de mapas y valores en CSV estándar. |
| **Exportar Excel (.xlsx)...** | — | Genera un libro Excel multi-hoja nativo (`Resumen`, `Mapas`, `Mapa_Activo`, `Diff`) sin requerir Microsoft Excel. |
| **Exportar Map Pack (.kp)...** | — | Exporta todos los mapas definidos/etiquetados a un Map Pack binario **WinOLS `.kp`** (v292 con base ZIP `"intern"`, direcciones reales, DataOrg, factor/offset, recíproco y ejes X/Y). |
| **Exportar Map Pack (.xdf)...** | — | Exporta todos los mapas definidos/etiquetados a TunerPro `.xdf` con ecuaciones `<MATH>` (factor/offset), unidades y ejes X/Y. |
| **Exportar A2L (.a2l)...** | — | Exporta todos los mapas definidos/etiquetados a formato estándar **ASAP2 1.61 (`.a2l`)** con `CHARACTERISTIC`, `AXIS_PTS`, `COMPU_METHOD` y `RECORD_LAYOUT`, recargable en Binols y herramientas A2L/DAMOS externas. |
| **Export Diff Patch (.json)...** | — | Exporta todas las diferencias `ORI` vs `MOD` a un archivo parche `.json` portable y reproducible. |
| **Apply Diff Patch (.json)...** | — | Aplica un parche `.json` sobre el binario abierto en memoria con `Undo/Redo` atómico. |
| **Proyecto** | — | Abre la pestaña de resumen del proyecto, perfil ECU detectado y segmentos de memoria. |
| **Salir** | — | Cierra la aplicación (si hay cambios pendientes muestra diálogo modal oscuro de confirmación). |

### Menú `Editar`
- **Deshacer (`Ctrl+Z`) / Rehacer (`Ctrl+Y`)**: historial completo de ediciones (celdas, bloques, pegados, ajustes `+/-`, hexdump y arrastres 2D/3D).
- **Copy (`Ctrl+C`) / Paste (`Ctrl+V`)**: portapapeles nativo Windows — copia/pega matrices tabuladas (compatible con Excel y WinOLS) en Tabla 2D / Gráfica 2D / 3D, o secuencias de bytes hex en **Hexdump** y **2D Bin HD**.
- **Select All (`Ctrl+A`)**: selecciona el mapa completo en 2D/3D.
- **Copy Address**: copia al portapapeles la dirección hexadecimal exacta (`0x000000`) de la celda, byte o muestra activa.
- **Ir a dirección... (`Ctrl+G`)**: salto directo por dirección absoluta hex (`0x1A200`), desplazamiento relativo al cursor (`+0x100`, `-0x20`) o fin de archivo (`EOF`), con historial de retorno **`Alt+←`**.
- **Marcadores / Comentarios... (`Ctrl+F5`)**: añade, edita, lista y elimina marcadores con comentario (persistidos en `.bproj` y visibles en el minimapa); navega entre marcadores con **`F5`** / **`Shift+F5`**.
- **Aplicar (`Enter`)**: aplica el valor, expresión matemática (`+10%`, `-5%`, `+50`, `-=25`, `*1.08`, `/2`, `=2200`), rampa progresiva (`0%..+10%`, `=100..200`) o secuencia separada por espacios de `Valor celda:` a la selección activa.
- **Increment (`+1`) / Decrement (`-1`)**: ajuste rápido unitario (`+`/`-`), porcentual (`Shift + +/-`: `±1%`) o de paso grueso (`Ctrl + +/-`: `±10`).
- **Suavizar (`S`)**: diálogo interactivo con fuerza `0..100%`, ponderación por ejes X/Y y vista previa `max Δ` en vivo (con `Undo/Redo`).
- **Interpolar (`I`)**: diálogo interactivo con mezcla `0..100%`, métodos **Lineal / Cúbica / 4 esquinas**, dirección (`Izq+Der`, `Arr+Abj`, `4 lados`), ponderación por ejes y opción de extrapolación con aviso.
- **Redondear / Limitar valores y Selección condicional (`Ctrl+Alt+R`)**: redondeo (`nearest`/`floor`/`ceil`/múltiplo), recorte `Clamp Min/Max/Rango`, y selección o deselección condicional (`>`, `<`, `=`, `Modificados`).
- **Repetir última edición (`F9`)**: repite la última operación aplicada (`+`, `%`, expresión, suavizado, interpolado o redondeo) sobre la selección actual.
- **Restaurar original (`Orig` / `Del` / `F11`) / Revertir mapa completo (`Ctrl+Shift+R`)**: devuelve la selección (o todo el mapa) al valor original cargado.
- **Selección rápida**: seleccionar fila activa, columna activa, celdas modificadas, o deseleccionar sin cambios (`Ctrl+Alt+0`), positivos (`Ctrl+Alt++`) o negativos (`Ctrl+Alt+-`).
- **Panel de Diferencias en vivo (`U`)**: panel lateral dockeable con 6 columnas (`Dir.`, `Mapa`, `Ori`, `Actual`, `Δ`, `%`), filtros `Desde`/`Máx`, salto por doble clic y botones rápidos `+1`, `-1`, `Orig`, `+100`, `-100`.
- **Ver diferencias (Original vs Modificado) (`Ctrl+D`)**: lista todos los bytes modificados en el panel visual.
- **Checksums / Recalcular checksums [DIFF] / Auto-checksum al guardar [ON/OFF]**: gestión de los **90 perfiles ECU** integrados.
- **QuickFix**: abre el asistente de correcciones rápidas.

### Menú `ECU`
- **Crear / Editar Mapa (My Maps)... (`F2` / `K`)**: diálogo profesional de 3 pestañas (`Mapa (Z)` | `Eje X (Cols)` | `Eje Y (Filas)`) con campos de **Descripción** y **Precisión decimal (`0..6`)**, botón **`Desde cursor Hex`**, conversión **`Recíproco (F/X+O)`** (con detección automática en `.ols`/`.kp` y round-trip estándar A2L `RAT_FUNC` y XDF), stride intercalado **`SkipBytes` / `RowSkipBytes`**, presets físicos (`Bar`, `°C`, `RPM`, `%`, `mg/st`, `°BTDC`) y **`Espejo`** independiente en ejes X/Y. Si vienes de arrastrar una selección en **2D Bin HD**, pre-rellena automáticamente dirección, formato, dimensiones y tipo inferidos de la onda.
- **Auto-alineación al cargar `.a2l` sobre `.bin`**: detecta automáticamente el desplazamiento base de memoria flash (`0x800000`, etc.), limpia filtros vacíos que ocultaban resultados y selecciona el primer mapa 2D válido.
- **Mapas paralelos (gemelos)... (`Ctrl+Alt+P`)**: escanea el binario en busca de copias exactas o similares dentro de una tolerancia `%`, permite **sincronización en vivo (`Δ` absoluto o `%` relativo)** con `Undo` atómico en un solo paso y **clonado en 1 clic**.
- **Copiar propiedades selectivo... (`Ctrl+Alt+C`)**: transfiere selectivamente descripción/unidad, factor/offset/recíproco, tamaño/formato/stride, ejes X/Y (con espejo), intercambio `Swap X/Y`, inversión `HiLo/LoHi` y contenido de celdas (`Absoluto`, `Δ` o `%` vs Original).
- **Marcar / Desmarcar mapa candidato (`M`)**: añade o quita una bandera visual en la lista de mapas.
- **Auto-detectar mapas potenciales al abrir `.bin` [ON/OFF]**: desactivado por defecto para empezar con el espacio limpio al abrir un binario crudo; actívalo aquí si deseas escaneo automático o ejecútalo bajo demanda con **Detectar mapas potenciales (Bosch/Estadístico)**.
- **Detectar mapas potenciales (Bosch/Estadístico)**: escanea un binario sin A2L/XDF/KP y detecta tablas candidatas automáticamente con ejes Bosch II y clasificación física.
- **Exportar Map Pack (.kp)...**, **Exportar Map Pack (.xdf)...**, **Exportar A2L (.a2l)...**, **Export Diff Patch (.json / .bpatch)...** y **Apply Diff Patch (.json / .bpatch)...**.
- **Comparar con otro binario (Diff)**, **Ver diferencias (`Ctrl+D`)**, **Verificar**, **Checksums**, **Recalcular checksums**, **Auto-checksum**.
- **Plugins ECU / Checksum (90)...**: muestra en el dashboard visual el catálogo completo de perfiles/plugins de checksum integrados.
- **Evaluar plugin Checksum (.json)...**: carga y evalúa reglas personalizadas `.json` mostrando resultados `[OK]`/`[DIFF]`/`[ERR]` directamente en el panel visual.
- **QuickFix**.

### Menú `Vista`
- Cambio rápido con indicador activo a **Tabla 2D (`Ctrl+1`)**, **Gráfica 2D (`Ctrl+2`)**, **Vista 3D**, **Hexdump (`Ctrl+4`)** y **`Tri-View` (`Ctrl+3`)** (vista dividida sincronizada: Tabla 2D a la izquierda + 3D/2D arriba a la derecha + Hexdump abajo a la derecha con sincronización bidireccional celda↔byte).
- **Hexdump Pro**: **Bargraph por celda (`B`)**, **Origen relativo (`Ctrl+J`)**, **Saltar puntero 16/32-bit (`J` / `Alt+←`)** y **Leyenda de minimapa de 8 categorías (`O`)** — también accesibles desde las píldoras contextuales en la cabecera del lienzo.
- **2D Bin HD** y **Prev 3D** (abre 2D Bin HD con la tarjeta flotante de vista previa 3D sombreada).
- **Motor 3D**: alterna entre **SW Z-Buffer** (Go puro, compatible con cualquier equipo) y **OpenGL** acelerado por hardware (con respaldo automático).
- Conmutadores completos de formato: **8-bit / 16-bit / 32-bit / Float (FL)**, **LoHi / HiLo**, **Hex (FF) / Dec (255)**, **Signed (+/-)** y **Physical (Phys)**.
- **`⚙ Themes / Appearance...`**: abre el diálogo de 18 temas oscuros, superficie, esquinas, iconos, desenfoque y opacidad.

### Menús `Varios`, `Ventana`, `Idioma` y `?`
- **Varios**: detectar mapas potenciales, catálogo **Plugins ECU / Checksum (90)...**, evaluar plugin Checksum `.json`, Verificar, limpiar filtro y **`⚙ Themes / Appearance...`**.
- **Ventana**: acceso directo con indicador activo a las 8 pestañas (`Tabla 2D`, `Gráfica 2D`, `Vista 3D`, `Hexdump`, `Proyecto`, `Verificar`, `Checksums`, `QuickFix`), **Desacoplar ventana flotante** con **auto-guardado/restauración de perspectiva** y botón **`Pin` (Fijar mapa)** para mantener **2 o más mapas distintos visibles en paralelo**.
- **Idioma**: cambio en vivo sin reiniciar entre **36 idiomas** (menú desplegable multi-columna): los **24 idiomas oficiales de la UE** (`ES`, `EN`, `DE`, `FR`, `PT`, `IT`, `NL`, `PL`, `RO`, `CS`, `EL`, `HU`, `SV`, `BG`, `DA`, `FI`, `SK`, `HR`, `LT`, `SL`, `LV`, `ET`, `GA`, `MT`), **10 idiomas asiáticos** (`ZH`, `ZH-TW`, `JA`, `KO`, `VI`, `TH`, `ID`, `MS`, `HI`, `TL`) más `RU` y `AR`; la preferencia se guarda automáticamente.
- **`?`**: **Manual completo de uso** (visor oscuro interactivo que se abre automáticamente en el idioma de la interfaz — inglés por defecto fuera de `ES` — con botón **`EN / ES`**, buscador interno y accesos rápidos), **Guía rápida**, **Buscar actualizaciones...** (Binols + Motor Neuronal v3) y **Acerca de Binols 7.2.6**.

---

## 4. Cómo editar y guardar en las 4 vistas principales

Todas las modificaciones realizadas en cualquiera de las 4 vistas actualizan el binario en memoria (con `Ctrl+Z` / `Ctrl+Y`) y se escriben a disco con **`Ctrl+S`** (o **`Ctrl+Shift+S`** para guardar como otro archivo/formato). Además, **hacer clic derecho** sobre **Tabla 2D**, **Gráfica 2D / 2D Bin HD** o **Hexdump** abre un **menú contextual oscuro** con las acciones más usadas en esa vista.

### 1. Tabla 2D (Mapa de calor)
- **Escalares `1x1` reales**: los valores únicos se abren exactamente como tabla `1x1` (sin inflado artificial a `8x8`).
- **Seleccionar**: clic en una celda, **arrastre con ratón** para bloque rectangular, **Flechas / `Shift+Flechas`**, o **`Ctrl+A`** para todo el mapa.
- **Editar toda la selección**: escribe un número, expresión (`+10%`, `-5%`, `+50`, `*1.08`, `0%..+10%`) o secuencia en `Valor celda:` y pulsa **`Enter`** (edita todas las celdas seleccionadas a la vez); pulsa **`%`** (`Shift+5`) para abrir el diálogo de **cambio porcentual personalizado** con presets (`-10%`..`+10%`); o usa **`+`/`-`** (`±1`), **`Shift + +/-`** (`±1%`), **`Ctrl + +/-`** (`±10`), **`S`** (Smooth), **`I`** (Interpolate), **`Del`/`Orig`** o **`Ctrl+C`/`Ctrl+V`**.
- **Resaltado Diff reforzado y Vista Original (`O` / `Ver Orig`)**: las celdas modificadas destacan con doble marco direccional (verde incremento / coral reducción + esquina ámbar). Pulsa **`O`** o **`Ver Orig`** para previsualizar valores Originales sin sobrescribir tus cambios.
- **Intercambio de ejes (`Axis Swap`)**: pulsa **`Ctrl+T`** o **`T`** en un mapa 2D/3D para transponer filas y columnas (`Ctrl+Shift+T` abre una nueva pestaña de proyecto).

### 2. Gráfica 2D HD AA y modo Binario 2D HD (`2D Bin`)
- **Modo mapa activo (Gráfica 2D HD 32-bit BGRA con antialiasing subpíxel)**:
  - **Crosshair y tooltip en vivo (hover)**: al pasar el ratón muestra `X`, valor `MOD`, valor `ORI` y delta `Δ / %` sin hacer clic.
  - **Sombra de diferencia `ORI` vs `MOD`**: relleno degradado suave bajo la curva activa, curva fantasma original y sombreado verde (incremento) o rojo (reducción).
  - **Arrastre vertical con ratón** sobre cualquier punto: modifica el valor en tiempo real (`Alt + Arrastre` aplica campana suave sobre vecinos; `Shift + Arrastre` selecciona rango horizontal).
  - **Modos HD**: **`F`** (Focus curva activa), **`C`** (Spline Catmull-Rom), **`V`** (etiquetas de valores sobre nodos), **`Ctrl+Rueda`** (zoom vertical Y 1x..8x), **doble clic** (restablecer zoom), **rueda** (recorrer filas/cortes).
- **Modo Binario 2D HD (`2D Bin`, osciloscopio global 32-bit BGRA con antialiasing)**:
  - Se activa automáticamente al abrir un `.bin` sin A2L o pulsando `2D Bin`.
  - **Precisión 1:1 en vértices**: la onda, las líneas verdes/rojas de mapas detectados y el cursor/selección amarilla están alineados 1:1 al píxel exacto (0 px de deriva).
  - **Navegación y zoom**: **rueda del ratón** o `←`/`→`/`PgUp`/`PgDn`/`Home`/`End` para navegar; **`Ctrl+Rueda`** o **`+`/`-`** para zoom desde 1024 hasta **32 muestras** (apuntado byte a byte); **`A`** para auto-escala vertical `[AutoY]`; **`N`/`P`** para saltar al siguiente/anterior mapa; **`Shift+N`/`Shift+P`** para saltar a la siguiente/anterior diferencia `ORI vs MOD`.
  - **Reconocimiento matemático de formas de onda (pipeline de 5 etapas)**: al arrastrar una selección amarilla (o hacer clic y pulsar **`E` — Snap-to-Map** para expandir automáticamente a los bordes exactos de la onda), Binols combina **Entropía de Shannon**, **detección de formato `8-bit`/`16-bit LoHi`/`HiLo`** por entropía de bytes pares/impares, **autocorrelación de retardos (`k=4..32`)**, **Laplaciano 2D (2ª derivada)** y **perfilado de distribución + ejes cercanos**, mostrando en vivo la píldora **`Firma: Filas×Cols (Confianza%) — Tipo [Sug: formato]`**. Al pulsar **`K` / `F2`**, el diálogo **Crear Mapa** se abre ya pre-rellenado.
  - **Vista previa 3D HD (`Prev 3D`)**: muestra una tarjeta flotante en la esquina superior derecha con superficie 3D sombreada 32-bit BGRA del mapa activo.

### 3. Vista 3D
- **Motor estable con composición nativa `CreateDIBSection`**: renderizado continuo de alta estabilidad al alternar rápidamente entre múltiples mapas sin parpadeos ni desapariciones del lienzo 3D.
- **Rotar cámara**: arrastre con botón izquierdo (`Yaw` / `Pitch`). **Panning**: arrastre con botón derecho. **Clic derecho corto**: abre el menú contextual 3D (editar propiedades `F2`, `Ver Orig`, transponer, suavizar, restaurar).
- **Cámaras rápidas y modos 3D**: **`1`** (Isométrica), **`2`** (Frontal X-Z), **`3`** (Lateral Y-Z), **`4`** (Cenital X-Y), **`W`** (Sólido+Malla / Solo Sólido / Wireframe), **`Z`** (escala de relieve vertical `1.0x`/`1.45x`/`0.65x`) y **`B`** (activar/desactivar fondo Taller 3D HD embebido).
- **Zoom**: rueda del ratón. **Doble clic**: restablece cámara y panning.
- **Selección sincronizada 2D ↔ 3D y edición en bloque**: las selecciones creadas en **Tabla 2D** se resaltan en ámbar sobre la malla 3D; haz clic simple para un vértice, **`Ctrl + arrastre`** para seleccionar un área rectangular en 3D (`Ctrl+clic` extiende rango), pulsa **`Enter`** para escribir un valor/expresión sobre toda la selección o usa **`Shift + arrastre vertical`**, `+`/`-`, `Shift+5` y `F11` (con `Ctrl+Z` atómico).
- **Diff 3D**: si hay cambios o un segundo binario cargado, muestra la malla original como referencia fantasma y responde al botón **`Ver Orig` (`O`)**.

### 4. Hexdump
- **Contorno limpio de mapas y selección en bloques 2D (`filas × columnas`)**: todos los mapas definidos (A2L/DAM/KP/XDF/CSV/My Maps) se dibujan con contorno exterior limpio de 1 px, fondo sutil y etiqueta (`▸ Nombre (FxC)`) a la derecha (activable con **`Mapas`**). El clic simple selecciona la celda o el mapa dentro del propio Hexdump sin abandonarlo; haz **doble clic** en la etiqueta `▸ Nombre` o usa el menú contextual (**`Abrir mapa en Tabla 2D`** / **`Pin`**) para abrirlo en 2D. Pulsa **`Onda 2D`** para saltar a la onda continua del binario.
- **Selección en bloque 2D (`Bloque` / `Lineal`) y edición inline directa**: arrastra sobre varias filas y columnas (o haz clic en la columna de direcciones izquierda para seleccionar filas completas) y edita directamente sin ir al recuadro superior: teclea un valor o expresión (`+50`, `-20`, `+10%`, `*1.05`, `/2`, `=1500`), pulsa **`+`/`-`**, **`Shift + +/-`**, **`Alt+Rueda`**, **`Enter`** o **`Del`/`Orig`** (con `Ctrl+Z`/`Ctrl+Y` atómico y respeto estricto de 8/16/32-bit LoHi/HiLo/Float).
- **Navegar y seleccionar**: clic, arrastre multi-celda, rueda del ratón, **Flechas / `Shift+Flechas`** o clic/arrastre en el **minimapa vertical de 8 categorías** (Mapas definidos, Mapa activo, Potenciales, Diferencias, Ejes, Marcadores, Código/Datos, Vacío `00/FF`).
- **Ceros a la izquierda (`000`), densidad de filas (`Rows`) y columnas (`C-`/`C+`)**:
  - En modo decimal sin signo (`255`), la píldora **`000`** (activada por defecto) alinea todos los valores con ceros a la izquierda (`%03d` en 8-bit, `%05d` en 16-bit ej. `00515`, `%010d` en 32-bit); los valores negativos firmados (`+/-`) conservan su signo limpio (`-135`).
  - La píldora **`Rows`** alterna la densidad vertical (`Compacto` / `Normal` / `Espaciado` / `Grande`) para mostrar menos o más filas en pantalla según tu comodidad.
  - Las píldoras **`C-`** / **`C+`** (o teclas **`M`/`W`**) ajustan el ancho en columnas (`1..32`), y **`Ctrl+←`/`→`** desplaza la fase en bytes.
- **Herramientas Pro**: **`Ctrl+J`** fija el origen relativo de direcciones (`+0x...`/`-0x...`), **`J`** salta al puntero 16/32-bit bajo el cursor (**`Alt+←`** vuelve), **`B`** activa barras horizontales por celda (Bargraph) y **`O`** abre la **leyenda de 8 categorías**.
- **Edición directa por teclado (modo Hex)**: escribe directamente dígitos `0-9` / `A-F` (nibble alto y bajo) y el cursor avanza automáticamente; `Esc` cancela un nibble a medias.
- **Portapapeles y ajustes rápidos**: **`Ctrl+C`** / **`Ctrl+V`** (bytes hex), **`+`/`-`** (`±1`), **`Shift + +/-`** (`±1%`), **`Ctrl + +/-`** (`±10`), **`Del`/`Orig`**, o doble clic / `Enter` para enfocar `Valor celda:`.
- **Buscar en Hexdump (`Ctrl+F` o píldora `Find`)**: selector explícito de modo (**`Decimal 8/16/32-bit`**, **`Bytes Hex`** y **`ASCII`**). Soporta un valor decimal único, **secuencias decimales separadas por espacios** (ej. `515 1284 3340`), secuencias Hex (`FA 00 70 6E`) o texto ASCII (`BOSCH`) con tolerancia `±Tol`, **resaltando en Hexdump y ASCII el rango completo de bytes encontrados**.

---

## 5. Flujo recomendado: identificar, etiquetar y exportar mapas (sin A2L previo)

1. **Abre el binario** con `Ctrl+B` (`Proyecto → Abrir Binario`). Binols detecta automáticamente el perfil de ECU si coincide con su catálogo.
2. **Localiza los mapas**:
   - Ejecuta **ECU → Detectar mapas potenciales (Bosch/Estadístico)**, o
   - Explora la onda en **Gráfica 2D (2D Bin HD)**, haz zoom (`+` o `Ctrl+Rueda` hasta 32 muestras) y arrastra exactamente desde el vértice de inicio hasta el vértice final del mapa: verás al instante la píldora **`Firma: FxC (XX%)`** confirmando si es un mapa 2D/3D, curva 1D o eje.
3. **Crea y etiqueta el mapa (`K` o `F2`)**:
   - El diálogo **Crear / Editar Mapa** se abre pre-rellenado con la dirección exacta, dimensiones `Filas × Cols`, formato (`8/16/32/FL`, `LoHi`/`HiLo`) y tipo detectado.
   - Ajusta si lo deseas **Nombre**, **Factor**, **Offset** y **Unidad** (ej. `mbar`, `deg`, `Nm`, `%`) y guarda. Binols lo incorpora a tu lista y lo clasifica en una de las 10 categorías ECU.
4. **Exporta tus definiciones para uso futuro**:
   - **ECU / Proyecto → Exportar A2L (.a2l)...**: genera un archivo **ASAP2 1.61 estándar** recargable en Binols y herramientas A2L/DAMOS.
   - **ECU / Proyecto → Exportar Map Pack (.xdf)...**: genera un `.xdf` compatible con TunerPro conservando `<MATH>` y ejes X/Y.

---

## 6. Las 10 categorías ECU y buscador inteligente

En el buscador (`Ctrl+F`) puedes filtrar por nombre, dirección hexadecimal (`0x1A200`), patrón hex (`hex:AA BB CC`) o por categoría usando `cat:` (ej. `cat:ign`, `cat:bst`, `cat:afr`):

| Etiqueta | Categoría | Ejemplos habituales |
|---|---|---|
| `IGN` | Encendido / Avance | `KFZW`, `Spark`, `Timing`, `Dwell` |
| `AFR` | Mezcla / Lambda | `LAMFA`, `AFR`, `Target Lambda`, `Stoich` |
| `INJ` | Inyección / Combustible | `Fuel`, `Injector`, `Rail`, `SOI`, `Duration` |
| `BST` | Turbo / Boost | `LDRXN`, `Boost`, `N75`, `VGT`, `Wastegate` |
| `TRQ` | Par / Pedal | `KFMIRL`, `KFMIOP`, `Driver Wish`, `Torque` |
| `LIM` | Limitadores | `VMAX`, `RPM Limiter`, `Rev Limit`, `Torque Limiter` |
| `AIR` | Aire / Carga / MAF | `MAF`, `MAP`, `Throttle`, `Load`, `VE` |
| `EMI` | Emisiones | `EGR`, `DPF`, `SCR`, `AdBlue`, `O2`, `Cat` |
| `THM` | Térmico / Refrigeración | `Coolant`, `EGT`, `Oil Temp`, `Fan` |
| `TCU` | Transmisión | `DSG`, `Clutch`, `Shift`, `TCU`, `Gear` |

---

## 7. Checksums, verificación y plugins

- **90 perfiles ECU integrados y 31 algoritmos base de checksum** (incl. `crc32-nozero`, `crc32-salpos`, `crc32-hibrido` y detector de tablas CRC LE/BE): Bosch (EDC15/16/17, ME7/ME7.5/ME9/MED9/MED17, MG1/MD1 Aurix, MSE6/MSE8 motos), Siemens/Continental (MS41/42/43/45, MSS52/54/60, MSD80/81, Simos 8/12/18/19, PCR2.1, PPD1, SID208/305/310/803/807, EMS2204), Marelli (IAW 4MV/5NF/5SF/7GF/8GMF, MJD 6JF/6F3/8DF), Delphi (DCM3/DCM6.2, MT20/MT80), Denso SH705x/SH725x, Hitachi, Keihin, Mitsubishi, Yamaha, ACDelco/GM, Ford EEC-V, Saab Trionic 5/7/8, TCU (DSG DQ250/500/DL501, ZF 6HP/8HP), EEPROM (SAE J1850 / AUTOSAR), Transtron y Cummins.
- **Catálogo visual de plugins**: consulta todos los perfiles integrados en **`ECU / Varios → Plugins ECU / Checksum (90)...`**.
- **Auto-checksum al guardar**: activado por defecto en `Editar` / `ECU`; recalcula automáticamente los bloques modificados antes de escribir a disco.
- **Plugins externos `.json`**: carga y evalúa reglas personalizadas desde `ECU / Varios → Evaluar plugin Checksum (.json)...` (consulta [docs/PLUGINS.md](docs/PLUGINS.md)).

---

## 8. Funciones avanzadas (Multiproyecto, Docking libre, Suite ECU Offline, IA y Lua 5.4)

- **Pestañas Multiproyecto en ventana única (`Ctrl+T` / `Ctrl+W` / `Ctrl+Tab`)**: trabaja con hasta **12 proyectos aislados** en la misma ventana, con indicador `*` de cambios sin guardar, barra inline de contexto (`Ver ▾`, `+ Ver`, `Cmp ▾`, `Ir a`) y **Cross-Tab Compare** en vivo contra cualquier otra pestaña abierta.
- **Docking drag-and-drop libre tipo IDE**: arrastra la cabecera con grip `⋮⋮` del **Explorador de Mapas** (`Izquierda` ↔ `Derecha`) o del panel **Diferencias (`U`)** (`Derecha` / `Izquierda` / `Inferior` / `Desacoplar flotante`) guiado por una previsualización semitransparente de zona de acople. También puedes gestionar, guardar y restaurar layouts en `perspectives.json` desde **`Ventana → Acoplar / Guardar / Restaurar / Restablecer layout`** o la **Paleta de Comandos (`Ctrl+K`)**.
- **Importación A2L selectiva & Catálogo de 2,121 Vehículos/ECUs**: filtra A2L masivos por prefijo/grupo con validación honesta ROM/EPK antes de importar, y consulta sin conexión 2,121 perfiles ECU con emblemas vectoriales GDI.
- **Suite Automotriz 100 % Offline (sin nube ni subida de ROMs)**:
  - **Gestor DTC (`Ctrl+Alt+D`)**: escaneo dual A2L + estructural SAE J2012 con 10 píldoras de subsistema y rollback atómico.
  - **17 Módulos ECU OFF & Recetas 1-Clic (`Ctrl+Alt+E`)**: motor híbrido 3-capas (A2L + Binario + Motor Neuronal v3 con calibración anti-sesgo), incluye **`TVSAG0`/`TVSAGO`/`SCHUBABSCHALTUNG`** en Pops & Bangs, `OBD Unlock`, decodificador BCM y puente legal 32-bit `binols-chk32.exe`.
  - **Traductor Bosch DAMOS 1-Clic (`Ctrl+Alt+T`)**: traducción offline `<5 ms` en los 36 idiomas.
  - **Visor de Datalogs & Live Cell Tracing (`Ctrl+Alt+L`)**: carga `VehiCAL`/`Autotuner`/`VCDS`/`ME7Logger`/CSV, detecta pulls WOT y proyecta la traza RPM×Carga en vivo sobre Tabla 2D, Gráfica 2D y Vista 3D.
  - **TwinFinder & Consenso LEGION (`Ctrl+Alt+M`)**: búsqueda de mapas gemelos por MinHash y minería de consenso conectada al aprendizaje incremental LoRA del **Motor Neuronal v3**.
- **Asistente IA Multi-Turno (`Ctrl+Shift+A`) y Sandbox Lua 5.4 (`Ctrl+Alt+U`)**: 56 herramientas deterministas con claves DPAPI aisladas por proveedor y deshacer persistente; VM Lua 5.4 en Go puro con 108 funciones compatibles WinOLS, firma SHA-256 Zero-Trust y auto-snapshot `.bproj v2`.
- **CLI de 111 comandos (`binols.exe --help-474`) y Multiplataforma (`CGO_ENABLED=0`)**: incluye las 5 tandas completas (edición, búsqueda, vistas, MDI y los 25 comandos Hardware offline: BDM, BSL, EPROM, permutación de pines de dirección/datos `hw-lineas-permutar`, Visualizer y Simulador), además del workspace BGRA 32-bit portable para Linux (X11 puro sobre socket Unix) y macOS.

---

## 9. Resumen completo de atajos de teclado y ratón

| Atajo / Gesto | Función |
|---|---|
| `Ctrl+O` | Abrir definición / proyecto (`.a2l`, `.xdf`, `.ols`, `.olsx`, `.kp`, `.olc`, `.zip`, `.bproj`) |
| `Ctrl+B` | Abrir binario / proyecto (`.bin`, `.hex`, `.s19`, `.ori`, `.mod`, `.ols`, `.olsx`, `.zip`) |
| `Ctrl+T` / `T` (en 2D/3D) | Intercambiar ejes X↔Y (`Axis Swap`); **`Ctrl+Shift+T`** abre una nueva pestaña de proyecto |
| `Ctrl+W` / `Ctrl+Tab` | Cerrar pestaña / Siguiente pestaña de proyecto |
| `O` (en 2D/3D) / botón `Ver Orig` | Alternar vista previa del binario Original/Referencia sin modificar datos |
| `%` (`Shift+5`) | Abrir diálogo de cambio porcentual personalizado sobre la selección |
| `Ctrl+K` / `Ctrl+Shift+P` | Abrir Paleta de Comandos difusa |
| `Ctrl+Alt+B` / `Ctrl+Alt+H` | Ramas Rápidas Delta (`.bproj v2`) / Comparador Hex Universal 64-bit |
| `Ctrl+Alt+D` / `Ctrl+Alt+E` | Gestor DTC Offline / Recetas 1-Clic y 17 Módulos ECU OFF |
| `Ctrl+Alt+L` / `Ctrl+Alt+T` | Visor de Datalogs + Live Cell Tracing / Traductor DAMOS Bosch 1-Clic |
| `Ctrl+Alt+M` / `Ctrl+Alt+U` | TwinFinder + Consenso LEGION / Sandbox Lua 5.4 (108 API) |
| `Ctrl+Shift+A` | Abrir Asistente IA Multi-Turno |
| `Ctrl+Alt+S` / `Ctrl+Alt+F` | SliderEdit interactivo (`%`/`Δ`/`Abs`) / Buscador numérico físico `±Tol` |
| `Ctrl+S` / `Ctrl+Shift+S` | Guardar binario (`.bak` + auto-checksum) / Guardar como (`.bin`/`.hex`/`.s19`) |
| `Ctrl+Z` / `Ctrl+Y` | Deshacer / Rehacer |
| `Ctrl+C` / `Ctrl+V` | Copiar / Pegar selección (matriz Excel/WinOLS en 2D/3D o bytes hex en Hexdump/2D Bin) |
| `Ctrl+A` | Seleccionar todo el mapa (2D/3D) |
| `Ctrl+D` | Ver diferencias Original vs Modificado (Diff) |
| `Ctrl+F` | Enfocar buscador de mapas |
| `Ctrl+1` / `Ctrl+2` / `Ctrl+3` / `Ctrl+4` | Tabla 2D / Gráfica 2D / **Tri-View sincronizado** / Hexdump |
| `Ctrl+G` / `Alt+←` | Ir a dirección (absoluta, `+Offset`/`-Offset`, `EOF`) / Regresar del salto |
| `Ctrl+F5` / `F5` / `Shift+F5` | Abrir Marcadores / Siguiente marcador / Marcador anterior |
| `U` | Mostrar / Ocultar Panel de Diferencias en vivo (arrastrable a Derecha/Izquierda/Inferior) |
| `F2` / `K` | Crear / Editar Propiedades de Mapa Pro (3 pestañas Z/X/Y, Recíproco, Stride, Espejo) |
| `Ctrl+Alt+P` / `Ctrl+Alt+C` | Mapas paralelos (gemelos + sync en vivo) / Copiar propiedades selectivo |
| `Ctrl+Alt+R` / `Ctrl+Alt+0` | Redondear / Limitar + Selección condicional / Deseleccionar celdas sin cambios |
| `F9` / `F3` / `Shift+F3` | Repetir última edición / Siguiente bloque Diff / Bloque Diff anterior |
| `M` | Marcar / Desmarcar mapa candidato (en Hexdump: `+1` columna; `W`: `-1` columna) |
| `Ctrl+J` / `J` / `B` / `O` (Hexdump) | Origen relativo / Saltar puntero 16-32 bit / Bargraph por celda / Leyenda 8 categorías |
| `+` / `-` (Tabla 2D, Gráfica 2D, 3D, Hexdump) | Incrementar / Decrementar selección en `+1` / `-1` |
| `Shift` + `+` / `-` | Ajustar selección en `+1%` / `-1%` |
| `Ctrl` + `+` / `-` | Ajustar selección en `+10` / `-10` |
| `S` / `I` | Smooth (suavizado gaussiano) / Interpolate (2D/1D) |
| `Del` / `F11` | Restaurar selección al valor original (`Orig`) |
| `T` | Transponer filas/columnas en Tabla 2D |
| `Enter` | Aplicar valor editado (o enfocar `Valor celda:` en Hexdump) |
| `0-9` / `A-F` (Hexdump) | Edición directa nibble a nibble |
| `Clic derecho` (Tabla 2D, 2D Bin, Gráfica 2D, Hexdump) | Abrir menú contextual oscuro con acciones rápidas |
| `Arrastre vertical` (Gráfica 2D) | Editar valor del punto (o tramo) directamente en memoria |
| `Shift + Arrastre` / `Alt + Arrastre` (Gráfica 2D) | Selección de rango horizontal / Edición suave tipo campana (Bell) |
| `F` / `C` / `V` (Gráfica 2D) | Alternar Focus, Spline suave y Valores sobre nodos |
| `Ctrl+Rueda` / `Doble clic` (Gráfica 2D) | Zoom vertical en eje Y (1x..8x) / Restablecer zoom |
| `Arrastre` / `E` / `+` `-` / `A` / `N` `P` / `Shift+N` `P` (2D Bin HD) | Seleccionar rango / Snap-to-Map (auto-bordes) / Zoom (32..1024) / AutoY / Saltar Mapa / Saltar Diff |
| `1` `2` `3` `4` / `W` / `Z` / `B` (Vista 3D) | Cámaras rápidas / Modo malla / Escala Z / Fondo Taller 3D HD |
| `Arrastre` / `Clic derecho` / `Shift+Arrastre` (Vista 3D) | Rotar cámara / Panning / Editar altura Z de celda o bloque |
| `Esc` | Cerrar menú/diálogo, limpiar selección 2D Bin o cancelar nibble en Hexdump |

---

## 10. Pantalla HiDPI, Tamaño de texto y Temas (`⚙`)

Pulsa el icono **`⚙`** en la esquina superior derecha (o desde `Vista / Varios → ⚙ Themes / Appearance...`) para abrir el diálogo **Binols — UI / Theme** (y la pestaña **Colores por Vista** del editor `.btheme v2`) con cambio instantáneo en vivo **sin reiniciar** (guardado en `%LOCALAPPDATA%\binols\ui_config.json`):

- **HiDPI automático (Per-Monitor V2) + Tamaño de texto (`Text Size`)**: pensado especialmente para portátiles compactos de alta densidad (ej. **Dell XPS 13.3"** a 150–200% DPI) y monitores 4K.
  - **`Auto`**: detecta automáticamente el DPI real de la ventana (`GetDpiForWindow` / `WM_DPICHANGED`) y reescala al mover la ventana entre monitores.
  - **Presets manuales en vivo**: `90%`, `100%`, `115%`, `125%`, `150%`, `175%` y `200%` (reconstruye fuentes, barras, pestañas, listas y diálogos en tiempo real).
- **18 temas oscuros oficiales**: Omarchy Matte Black (Hyprland, por defecto), Binols Carbon, GitHub Dark Default, Vesper, Catppuccin Mocha, Tokyo Night, Dracula, One Dark Pro, Nord, Gruvbox Dark, Rosé Pine, Kanagawa, Everforest Dark, Ayu Dark, Oxo Carbon (HyDE), Niri Noctalia, DankMaterial 3 (Niri/Hypr) y HyDE Decay Green.
- **Superficie (`Surface`)**: `Auto`, `Matte`, `Glass` o `Tonal`.
- **Esquinas (`Corners`)**: `Auto`, `Sharp` (`2px`), `Std` (`6px`) o `Pill` (`10px`).
- **Iconos (`Icons`)**: `Auto`, `Mono` o `Color`.
- **Desenfoque (`Blur`) y Opacidad (`Opacity`)**: `Off` / `Blur` / `Acrylic` / `Mica` + opacidad `100%`, `94%`, `88%`, `82%` o `75%` (en **Vista 3D** la ventana se mantiene automáticamente al **100% sólida**).
- **Tabla 2D, Gráfica 2D HD y Vista 3D**: conservan siempre sus colores técnicos industriales calibrados y permiten personalización granular por banda/curva desde el editor `.btheme v2`.

---

## 10.5. Matriz completa de compatibilidad de formatos, Diffs y Offsets

Todos los formatos han sido auditados en importación, exportación, Diff y resolución de Offsets:

| Formato | Importar | Exportar | Detalles técnicos clave |
|---|---|---|---|
| **WinOLS Map Pack (`.kp`)** | Sí (v1xx–v8xx) | Sí (v292) | Parser binario estructural de la base ZIP `"intern"` (v245/v292/v329/v503/v597 WinOLS 4 y v8xx WinOLS 5) y registros inline v1xx. Extrae direcciones reales, `DataOrg` WinOLS (`1=8b`, `2=16b HiLo`, `3=16b LoHi`, `4=32b HiLo`, `5=32b LoHi`, `6=F32 HiLo`, `7=F32 LoHi`), `Signed`, `Reciprocal (F/X+O)`, `Transposed`, carpetas y ejes EPROM X/Y. |
| **WinOLS Proyecto (`.ols` / `.olsx`)** | Sí (sin cifrar) | Sí (`.ols` v800) | Extrae versiones Original/Modificado con Auto-Diff, metadatos vehículo/ECU y mapas Kennfeld (`.olsx` ZIP con `.kp` interno soportado nativamente). |
| **ASAM ASAP2 / DAMOS (`.a2l`, `.dam`)** | Sí (1.61/1.71 + `.dam`) | Sí (1.61) | Bloques `/begin ... /end ...`, parser nativo **Bosch DAMOS `.dam`** (`/FWE`, `/KLI`, `/KFW`, `/STU`, `/UMR`, `/FKT` y `FESTWERT`/`KENNLINIE`/`KENNFELD`, Windows-1252 y fallback si un `.dam` fue renombrado a `.a2l`), `RAT_FUNC`, bases virtuales (`0x800000`) y traductor DAMOS 1-clic (`Ctrl+Alt+T`). |
| **Map Packs CSV (`.csv`)** | Sí (WinOLS/Binols/DAMOS) | Sí | Autodetección de separador (`;`, `,`, `\t`), columnas WinOLS (`IdName`, `FolderName`, `StartAddr`, `Size` ej. `16x11`, `DataOrg`, `bSigned`, comas decimales) y clasificación automática en Drag & Drop (Map Pack vs Datalog). |
| **TunerPro (`.xdf`)** | Sí (XML + v1.11) | Sí (XML) | Soporta tanto **XML `<XDFFORMAT>` v1.50–1.70** (con `<DEFAULTS>`, `<BASEOFFSET>`, saneamiento Latin-1/UTF-8) como el formato de **texto legacy XDF v1.11** (`%%HEADER%%`/`%%TABLE%%`/`%%CONSTANT%%`). |
| **Extractores Flash VAG (`.frf` / `.sgo` / `.odx`)** | Sí (BYO-key) | Binario extraído | Extrae bloques flash ISO 22901 ODX-F XML, contenedores ZIP `.frf` y `.sgo` (`SGML`), XOR cíclico, AES-128-CBC y descompresión LZSS con almacenamiento local DPAPI de claves del usuario (sin claves propietarias embebidas). |
| **Binarios planos (`.bin` / `.ori` / `.mod` / `.bak`)** | Sí | Sí (atómico + `.bak`) | Preflight OOB, copia automática `.bak` y auto-checksum opcional al guardar (`Ctrl+S`). |
| **Intel HEX (`.hex`) y Motorola S-Record (`.s19`/`.s28`/`.s37`/`.mot`)** | Sí | Sí | Conversión directa bidireccional mediante `Guardar binario como...` (`Ctrl+Shift+S`), preservando direcciones base no-cero. |
| **Proyectos y Parches (`.bproj v2`, `.bpatch`, `.rxpatch`, `.json`)** | Sí | Sí | Versiones delta verificadas por SHA-256, parches binarios exactos (con detección de conflictos) y parches portables por unidades físicas (transferibles entre revisiones desplazadas). |
| **Listas, hojas y utilidades (`.csv`, `.xlsx`, `.olc`, `.pep`, `.zip`)** | Sí | `.csv` / `.xlsx` / `.olc` / `.pep` | `.xlsx` multi-hoja sin Excel, `.zip` con contraseña PKWARE ZipCrypto y Auto-Diff, descriptores `.olc`/`.pep`. |

### Flujo de Diff y Offsets
- **Comparar otra ROM como versión**: en `Proyecto → Importar archivo como versión para comparar...` (o desde `Ver ▾` / `Cmp ▾`) añade cualquier `.bin`/`.ori`/`.mod`/`.bak`/`.hex`/`.s19` como versión nueva del proyecto y activa el resaltado Diff en Tabla 2D, Gráfica 2D, 2D Bin HD, Vista 3D y Hexdump.
- **Resolución automática de direcciones virtuales y Offsets**:
  - `ResolverDireccion` mapea direcciones virtuales FLASH (`0x800000`, `0x80000000`, `0x09000000` o segmentos desplazados `Offsets[0]`) al desplazamiento real de un binario plano, tanto al leer/editar como al calcular **Diff (`CompararValores`)** en escalares, curvas 1D y mapas 2D completos.
  - Al importar Map Packs desplazados (**Importar KP / Map Pack Pro**), **Auto-Offset** detecta automáticamente bases flash estándar (`0x800000`, `0x80000`, `0x100000`, `0x40000`) y busca el desplazamiento óptimo fino (`Offset 1` + `Offset 2`).

---

## 11. Actualización diaria automática (Binols + Motor Neuronal v3), aprendizaje federado y estándares

- **Comprobación diaria integrada (Binols + Motor Neuronal v3):** cada **24 horas** (y bajo demanda en **`? → Buscar actualizaciones...`**), Binols consulta GitHub Releases (`gm0230199-design/Binols`) junto con el paquete OTA firmado del Motor Neuronal v3 (`gm0230199-design/BinECU`) usando `ETag` (`304 Not Modified`).
  - Cuando existe una versión nueva de **Binols**, aparece el diálogo **Actualización disponible** mostrando la versión instalada vs la nueva, el estado del **Motor Neuronal v3**, y un **resumen de mejoras con barra de desplazamiento oscura** para textos extensos.
  - El usuario decide libremente: **Actualizar ahora** (descarga con barra de progreso y verificación criptográfica **SHA-256** contra `SHA256SUMS.txt` + validación anti-SSRF), **Omitir esta versión**, **Ver en GitHub** o **Más tarde**.
- **Subida diaria automática (24 h, 100 % anónima — Privacidad garantizada):** **Binols NUNCA sube archivos `.bin`, ROMs completas ni calibraciones/tunes del usuario a BinECU ni a ningún servidor.** Al guardar proyectos o confirmar mapas (`K` / `F2`), el adaptador LoRA local (`%APPDATA%\Binols\packs\user_adapter.json`) aprende en tu PC y, solo si **Auto-Share** está activado, envía deltas matemáticos anónimos (firmados con **Ed25519 + Proof-of-Work SHA-256**) cada 24 h. Puedes desactivarlo en 1 clic en **`Varios → Motor Neuronal / Packs de Compatibilidad`** para operar 100 % aislado sin red.
- **Consolidación diaria en la nube y descarga OTA automática (24 h):** el Hub consolida diariamente (04:00 UTC) mediante defensa bizantina (**Trimmed Mean + clipping L2 + Quórum + Golden Gatekeeper INT8**) y publica el nuevo paquete firmado `latest.bpack` en GitHub Releases (`gm0230199-design/BinECU`), con verificación Ed25519 embebida, aplicación en caliente y rollback automático (`previous.bpack`).
- **Estándares verificados:** ASAM MCD-2 MC (ASAP2 1.61), Intel HEX (`IHEX32`) y Motorola S-Record (`S19/S28/S37`), IEEE 754 `Float32`/`Float64`, SAE J2012 DTC, CRC-32 IEEE y Bosch TriCore `0x04C11DB7` + RSA-1024, endurecimiento OWASP/CWE (anti Zip-Slip CWE-22, anti Zip-Bomb CWE-409, anti-SSRF y Open-Redirect CWE-918, sandbox Lua 5.4 Zero-Trust), 0 data races (`go test -race`) y contraste **WCAG 2.1 AA/AAA** en los 18 temas oficiales.

---

## 12. Ayuda integrada (`?`), apoyo al proyecto y licencia

- Dentro de **Binols**, pulsa el botón **`?`** en la barra superior para abrir:
  - **`Manual completo de uso`**: visor oscuro interactivo con buscador interno, scroll fluido y botones de salto directo a **HiDPI / Texto**, **Formatos (`.kp`/`.xdf`/`.ols`/`.a2l`/`.frf`)**, **Diff & Offsets**, **Hexdump & `Ctrl+F`** y **Auto-Update & Motor Neuronal**.
  - **`Guía rápida`**, **`Buscar actualizaciones...`** y **`Acerca de Binols 7.2.6`**.
- **Widget de inicio y apoyo al desarrollo (Ko-fi):** al abrir Binols, el widget de licencia/bienvenida incluye el botón **`Support on Ko-fi`** (el contador se pausa automáticamente al pasar el ratón por encima) que abre la página oficial de donaciones: **[https://ko-fi.com/vsg402036](https://ko-fi.com/vsg402036)** — *Please support the continued development of the Binols project — every little bit helps keep the effort going.*
- **Licencia**: **PolyForm Noncommercial 1.0.0** (`Copyright (c) 2026 pucho`) — código abierto visible y gratuito para uso personal o educativo; **prohibida su venta o uso comercial** sin permiso escrito. Consulta [LICENSE](LICENSE).
