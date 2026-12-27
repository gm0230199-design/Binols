# Especificacion Visual de `binols` (WinOLS 5 pulido + 4.74 funcional)

Sistema visual derivado de las capturas reales de WinOLS 5.87 (`winols5-ui\`, 23 PNG) y de los 40 dialogos de referencia (`gui-v5\`), aplicando los criterios de diseno de `impeccable` (`quieter`, `distill`, `typeset`, `layout`, `polish`), `design-taste-frontend` (decisiones deliberadas, sin decoracion gratuita), `ui-craft` (jerarquia, tokens durables, contraste y foco) y `frontend-design`.

## 1. Diagnostico medido sobre el material de referencia

| Defecto observado | Captura de origen | Correccion en `binols` |
|---|---|---|
| Banda morada chillona (`#9D7DB6`) en cabeceras de subpanel | `gui-v5\checksum.png`, `gui-v5\hexdump.png`, `gui-v5\real-mapa2d.png` | Sustituida por cabecera integrada `#2D2D30` con borde inferior `#46464B` y acento discreto `#1D6FB8` (`quieter` / `distill`). |
| Columnas truncadas (`Direcc...`, `T..`, `Fu...`) | `winols5-ui\w5-a2l-cargado.png` | Anchos minimos por columna y padding horizontal de `8 px` en cabeceras. |
| Linea ASCII partida debajo de los bytes en el volcado hex | `gui-v5\hexdump.png` | Rejilla monoespaciada fija: direccion (8 hex) + 16 bytes agrupados (8+8) + separador + 16 caracteres ASCII en la **misma** linea. |
| Placeholders y etiquetas con bajo contraste sobre `#0A0A0A` | `gui-v5\checksum.png`, `gui-v5\valores.png` | Superficie de entrada `#101114` con texto `#ECEEF1` (>13:1), secundario `#A8B0BC` (>7:1) y placeholder `#7E8794` (>4.6:1 AA). |
| Etiqueta `eje Y \ eje X` pisando la columna `0` | `gui-v5\real-mapa2d.png` | Columna de indice Y fija de `56 px` con separador vertical `#3A3A3F` y leyenda de calor con min/max alineados. |

## 2. Paleta de colores (tokens medidos)

| Token | Hex | Origen medido | Uso |
|---|---|---|---|
| `bg.canvas` | `#1B1B1B` | `gui-v5\checksum.png`, `gui-v5\pantalla-completa.png` | Fondo principal del area de trabajo y dialogos |
| `bg.chrome` | `#2D2D30` | `winols5-ui\w5-a2l-cargado.png`, `winols5-ui\w5-limpio.png` | Barra de titulo, barra de menu y barras de herramientas |
| `bg.surface` | `#242427` | Interpolacion entre `#1B1B1B` (`gui-v5\checksum.png`) y `#2D2D30` (`winols5-ui\w5-a2l-cargado.png`) | Paneles elevados, tarjetas de resumen y filas alternas |
| `bg.header` | `#36363A` | `winols5-ui\w5-a2l-cargado.png`, `winols5-ui\w5-arbol.png` | Cabeceras de tablas, botones en reposo y pestanas inactivas |
| `bg.input` | `#101114` | Refinado desde `#0C0C0C`/`#0A0A0A` (`gui-v5\checksum.png`, `gui-v5\script.png`) | Campos de texto, editor de script y fondo de lista hex |
| `border.subtle` | `#3A3A3F` | `winols5-ui\w5-full1.png` (`#3E4144`) | Divisores internos de tabla y rejilla |
| `border.strong` | `#46464B` | `winols5-ui\w5-arbol.png`, `winols5-ui\w5-limpio.png` | Contorno de paneles, inputs y botones |
| `accent.select` | `#034077` | `winols5-ui\w5-arbol.png`, `winols5-ui\w5-menu4.png` | Seleccion de fila en arbol de mapas y tablas |
| `accent.active` | `#1D6FB8` | Refinado desde `#9FC7E9` (`gui-v5\checksum.png`) | Pestana activa, boton primario y estado activo |
| `accent.focus` | `#58A6FF` | Contraste >6:1 sobre `#1B1B1B` y `#2D2D30` | Anillo de foco de teclado (`2 px`) |
| `text.primary` | `#ECEEF1` | Contraste 15.1:1 sobre `#1B1B1B` | Titulos, valores, datos de tabla y etiquetas activas |
| `text.secondary` | `#A8B0BC` | Contraste 7.6:1 sobre `#1B1B1B` | Etiquetas de formulario, metadatos y barra de estado |
| `text.muted` | `#7E8794` | Contraste 4.7:1 sobre `#1B1B1B` | Placeholders y pistas de atajo |
| `text.disabled` | `#5A606B` | `winols5-ui\w5-a2l-cargado.png` (iconos inactivos) | Controles deshabilitados |
| `sem.ok` | `#3FB950` | Estado OK (verificacion / checksum valido) | Badges y resultados validos |
| `sem.warn` | `#D29922` | Estado advertencia (QuickFix / shadow data) | Alertas no bloqueantes |
| `sem.error` | `#F85149` | Estado error (checksum invalido / fuera de rango) | Errores y divergencias |
| `heatmap.low` | `#0000C8` | `gui-v5\real-mapa2d.png`, `gui-v5\real-mapa3d.png` | Valor minimo en mapas 2D/3D |
| `heatmap.mid` | `#16A34A` | Escala perceptual verde-amarillo | Valor intermedio en mapas 2D/3D |
| `heatmap.high` | `#DC2626` | Escala perceptual rojo | Valor maximo en mapas 2D/3D |

## 3. Tipografia y escala de espaciado

- **Tipografia**:
  - Interfaz (menus, botones, arbol, etiquetas): `Segoe UI` (en renderizador determinista Go puro: glifos bitmap limpios 6x10 / 8x12 con interlineado `18 px`).
  - Datos numericos, direcciones y hexdump: monoespaciada (`Consolas` / bitmap fijo `8 px` de avance, `16 px` de fila) para alineacion exacta de columnas hexadecimales.
- **Escala de espaciado** (base `4 px`): `4`, `8`, `12`, `16`, `24`.
- **Radios**: `2 px` en botones e inputs; `4 px` en contenedores de dialogo y pestanas superiores.

## 4. Geometria medida de la ventana

| Region | Medida | Captura de origen |
|---|---|---|
| Ventana de dialogo estandar | `1032 x 524 px` | `gui-v5\checksum.png`, `gui-v5\hexdump.png`, `gui-v5\zeiger.png` (todos los dialogos `gui-v5`) |
| Ventana principal completa | `1536 x 960 px` / `1550 x 926 px` | `gui-v5\pantalla-completa.png`, `winols5-ui\w5-a2l-cargado.png` |
| Barra de titulo | `28 px` | `winols5-ui\w5-a2l-cargado.png` |
| Barra de menu | `26 px` | `winols5-ui\w5-a2l-cargado.png`, `gui-v5\checksum.png` |
| Barra de herramientas | `30 px` | `gui-v5\checksum.png` |
| Panel lateral ("Seleccion de mapas") | `250 px` | `winols5-ui\w5-a2l-cargado.png` (ajustado de `305 px` en 1550px a `250 px` en 1032px para evitar quiebre de hexdump) |
| Barra de pestanas | `28 px` | `gui-v5\checksum.png` |
| Barra de estado inferior | `24 px` | `gui-v5\pantalla-completa.png` |

## 5. Estados de control y reglas de foco

| Estado | Fondo | Borde | Texto |
|---|---|---|---|
| `Normal` | `#36363A` (primario `#1D6FB8`) | `#46464B` (`#2B82D4`) | `#ECEEF1` |
| `Hover` | `#424248` (primario `#2680D1`) | `#5A5A62` | `#FFFFFF` |
| `Foco` | Igual que normal | Anillo exterior `2 px` `#58A6FF` | `#ECEEF1` |
| `Presionado` | `#26262A` (primario `#034077`) | `#58A6FF` | `#ECEEF1` |
| `Deshabilitado` | `#242427` | `#323236` | `#5A606B` |

- **Navegacion por teclado**: `Tab` / `Shift+Tab` recorre todos los controles interactivos en orden logico (barra de herramientas -> arbol -> pestana activa -> acciones del dialogo); `Enter` ejecuta la accion enfocada; `Esc` cierra el dialogo o limpia el filtro.

## 6. Menus (4.74 funcional) y atajos de teclado

Menus principales (de `menu474\` y `gui-v5\menu-*.png`):
`Proyecto` | `Editar` | `Vista` | `Seleccion` | `Encontrar` | `Varios` | `Ventana` | `?`

| Atajo | Accion / Dialogo | Referencia |
|---|---|---|
| `F1` | Ayuda y atajos | `gui-v5\tecla-f1-ayuda.png`, `gui-v5\atajos.png` |
| `F5` | Verificar calibracion | `gui-v5\tecla-f5-verificar.png` |
| `Ctrl+S` | Guardar proyecto / binario | `gui-v5\tecla-ctrl-s-guardar.png` |
| `Ctrl+F` | Buscar caracteristicas | `gui-v5\buscar.png` |
| `Ctrl+H` | Volcado hexadecimal (`hexdump`) | `gui-v5\hexdump.png` |
| `Ctrl+K` | Checksum / escaneo | `gui-v5\checksum.png` |
| `Shift+Q` | QuickFix | `gui-v5\quickfix.png` |
| `Ctrl+2` / `Ctrl+3` | Vista Mapa 2D / 3D | `gui-v5\real-mapa2d.png`, `gui-v5\real-mapa3d.png` |
| `Ctrl+E` | Motor de emisiones | `gui-v5\emisiones.png` |
| `Ctrl+Shift+S` | Shadow data | `gui-v5\shadow.png` |
