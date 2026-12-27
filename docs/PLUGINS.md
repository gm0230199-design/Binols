# Analisis de plugins de checksum (`chklib01.dll` .. `chklib34.dll`)

## Resumen ejecutivo

- **Total DLLs analizadas**: 34 (`_lab\plugins\chklib01.dll` .. `chklib34.dll`)
- **Arquitectura**: PE32 (x86), `ImageBase = 0x10000000`, 10 secciones en las 34 DLLs.
- **Empaquetado / proteccion**: las 34 DLLs presentan el layout caracteristico de **Armadillo / SoftwarePassport**:
  - `.text`, `.data` y `.reloc` tienen `RawSize = 0` en disco (codigo original reubicado y desempaquetado en memoria).
  - `.text1` (`H ~ 6.37`) contiene el cargador/stub donde apunta `AddressOfEntryPoint`.
  - `.pdata` (`H = 7.955 .. 7.998`) contiene el codigo `.text` y datos originales comprimidos/cifrados.
  - `.rdata` (`RawSize > 0`, texto plano) conserva metadatos del plugin, tablas de lookup CRC y firma de export.
- **Protocolo de export comun (34/34 DLLs)**: un unico export en ordinal `1`:
  - Simbolo C++ mangled: `?DllInit@@YA_NPAVCChecksumInterface@@K@Z`
  - Firma demangled: `bool __cdecl DllInit(class CChecksumInterface *iface, unsigned long version)`

## Algoritmos puros portables a Go (verificados byte a byte en `.rdata`)

Las tablas de lookup de 256 entradas estan en claro en `.rdata` (verificadas por `TestVerificarTablasEn34PluginsDLL` en `plugins_test.go`):

1. **CRC-16/GENIBUS (X-25 / KERMIT)** — polinomio reflejado `0x8408` (tabla 256x`uint16` LE, 512 B), `init = 0xFFFF`, `xorout = 0xFFFF`. Presente en **34/34 DLLs**.
2. **CRC-16/MODBUS** — polinomio reflejado `0xA001` (tabla 256x`uint16` LE, 512 B), `init = 0xFFFF`, `xorout = 0x0000`. Presente en **34/34 DLLs**.
3. **CRC-16/CCITT-FALSE** — polinomio normal `0x1021` (tabla 256x`uint16` LE, 512 B), `init = 0xFFFF`, `xorout = 0x0000`. Presente en **24/34 DLLs** (`chklib03, 04, 06, 08, 09, 11-16, 20, 21, 24-34`).
4. **CRC-32/IEEE** — polinomio reflejado `0xEDB88320` (tabla 256x`uint32` LE, 1024 B), `init = 0xFFFFFFFF`, `xorout = 0xFFFFFFFF`. Presente en `.text1` en **34/34 DLLs** (runtime Armadillo/zlib).

## Componentes NO portables estaticamente y motivo

- **Geometria de bloques, tablas de direcciones y scrambling especifico de cada familia de ECU (34/34 DLLs)**: residen en la seccion `.text` original (`RawSize = 0` en disco), cifrada/comprimida dentro de `.pdata` (`H = 7.955 .. 7.998`) bajo Armadillo/SoftwarePassport, y dependen de callbacks del host `CChecksumInterface*` (WinOLS).
- **Firma criptografica RSA (`chklib27.dll` / `OLS285_EDC16_RSA.dll`)**: ademas del empaquetado `.pdata` (`H = 7.998`), involucra verificacion/firma RSA propia de EDC16 que no es un checksum puro sin clave/estructura de bloque.

## Tabla resumen de las 34 DLLs

| Alias | DLL original (`.rdata`) | Tamano | SHA-256 (16) | EntryPoint VA | Export `DllInit` VA | `.pdata` H | Tablas CRC en `.rdata` |
|---|---|---:|---|---|---|---|---|
| `chklib01.dll` | `OLS223_Bosch_ME7_BMW.dll` | 536668 | `5bd57ee2d5a70229` | `0x10092DF7` | `0x10011F2B` | 7.972 | CRC-16/GENIBUS-X25 (0x8408), CRC-16/MODBUS (0xA001) |
| `chklib02.dll` | `OLS226_Bosch_ME20.dll` | 532572 | `8306dfda875d358f` | `0x10091DF7` | `0x10010F88` | 7.993 | CRC-16/GENIBUS-X25 (0x8408), CRC-16/MODBUS (0xA001) |
| `chklib03.dll` | `OLS227_Siemens_MS41.dll` | 540764 | `4668e570c9bfc1c3` | `0x10093DF7` | `0x1001226A` | 7.975 | CRC-16/CCITT (0x1021), CRC-16/GENIBUS-X25 (0x8408), CRC-16/MODBUS (0xA001) |
| `chklib04.dll` | `OLS228_Bosch_CR2_BMW.dll` | 540764 | `cfa9ff7614b030c4` | `0x10093DF7` | `0x1001214B` | 7.976 | CRC-16/CCITT (0x1021), CRC-16/GENIBUS-X25 (0x8408), CRC-16/MODBUS (0xA001) |
| `chklib05.dll` | `OLS232G_Bosch_ME7.dll` | 540764 | `a066fb3008243cbc` | `0x10095DF7` | `0x10013148` | 7.994 | CRC-16/GENIBUS-X25 (0x8408), CRC-16/MODBUS (0xA001) |
| `chklib06.dll` | `OLS233_Bosch_V41.dll` | 540764 | `3f69469a4e124eba` | `0x10094DF7` | `0x10012407` | 7.989 | CRC-16/CCITT (0x1021), CRC-16/GENIBUS-X25 (0x8408), CRC-16/MODBUS (0xA001) |
| `chklib07.dll` | `OLS235_Bosch_CR2.dll` | 540764 | `e1ee531503212e6b` | `0x10094DF7` | `0x10012157` | 7.982 | CRC-16/GENIBUS-X25 (0x8408), CRC-16/MODBUS (0xA001) |
| `chklib08.dll` | `OLS237_Siemens_MSS52.dll` | 540764 | `557d54cae3d2f040` | `0x10093DF7` | `0x1001220B` | 7.985 | CRC-16/CCITT (0x1021), CRC-16/GENIBUS-X25 (0x8408), CRC-16/MODBUS (0xA001) |
| `chklib09.dll` | `OLS238_SDB.dll` | 548956 | `32eeda9f172edf73` | `0x1009BDF7` | `0x1001A891` | 7.998 | CRC-16/CCITT (0x1021), CRC-16/GENIBUS-X25 (0x8408), CRC-16/MODBUS (0xA001) |
| `chklib10.dll` | `OLS242_Siemens_SIM4LE.dll` | 540764 | `2dc326c02d3ee925` | `0x10094DF7` | `0x100130AC` | 7.983 | CRC-16/GENIBUS-X25 (0x8408), CRC-16/MODBUS (0xA001) |
| `chklib11.dll` | `OLS244_SB_VAG.dll` | 544860 | `1c85dc91cabfbbe7` | `0x10096DF7` | `0x100157E4` | 7.984 | CRC-16/CCITT (0x1021), CRC-16/GENIBUS-X25 (0x8408), CRC-16/MODBUS (0xA001) |
| `chklib12.dll` | `OLS248_Siemens_Volvo_Renault.dll` | 544860 | `7abd1257da969df0` | `0x10095DF7` | `0x10014573` | 7.971 | CRC-16/CCITT (0x1021), CRC-16/GENIBUS-X25 (0x8408), CRC-16/MODBUS (0xA001) |
| `chklib13.dll` | `OLS249_Bosch_ME7_Asia.dll` | 540764 | `b06047963c5bd982` | `0x10094DF7` | `0x100133DC` | 7.982 | CRC-16/CCITT (0x1021), CRC-16/GENIBUS-X25 (0x8408), CRC-16/MODBUS (0xA001) |
| `chklib14.dll` | `OLS250_Bosch_ME7_Peugeot.dll` | 544860 | `42b009b1efccdf6a` | `0x10097DF7` | `0x1001666F` | 7.99 | CRC-16/CCITT (0x1021), CRC-16/GENIBUS-X25 (0x8408), CRC-16/MODBUS (0xA001) |
| `chklib15.dll` | `OLS255_Bosch_MS6x.dll` | 544860 | `f7d5447f89547307` | `0x10095DF7` | `0x100134A8` | 7.961 | CRC-16/CCITT (0x1021), CRC-16/GENIBUS-X25 (0x8408), CRC-16/MODBUS (0xA001) |
| `chklib16.dll` | `OLS259_Marelli.dll` | 544860 | `9698629a03139209` | `0x10097DF7` | `0x10015515` | 7.99 | CRC-16/CCITT (0x1021), CRC-16/GENIBUS-X25 (0x8408), CRC-16/MODBUS (0xA001) |
| `chklib17.dll` | `OLS262_Bosch_ME7_2002.dll` | 544860 | `c7f27e467fa01a2a` | `0x10096DF7` | `0x1001543C` | 7.989 | CRC-16/GENIBUS-X25 (0x8408), CRC-16/MODBUS (0xA001) |
| `chklib18.dll` | `OLS264_Bosch_V41_2002.dll` | 536668 | `1817fb73d09dc9fb` | `0x10092DF7` | `0x10011F2C` | 7.972 | CRC-16/GENIBUS-X25 (0x8408), CRC-16/MODBUS (0xA001) |
| `chklib19.dll` | `OLS266_Bosch_ME9_BMW.dll` | 540764 | `5a6a6c63400ee561` | `0x10094DF7` | `0x1001319B` | 7.99 | CRC-16/GENIBUS-X25 (0x8408), CRC-16/MODBUS (0xA001) |
| `chklib20.dll` | `OLS269_Ford_TDCI.dll` | 630876 | `6629b96808da0501` | `0x100F9DF7` | `0x100311E7` | 7.993 | CRC-16/CCITT (0x1021), CRC-16/GENIBUS-X25 (0x8408), CRC-16/MODBUS (0xA001) |
| `chklib21.dll` | `OLS270_Bosch_DME_DDE.dll` | 532572 | `21e9da223545c286` | `0x100D0DF7` | `0x100124CB` | 7.955 | CRC-16/CCITT (0x1021), CRC-16/GENIBUS-X25 (0x8408), CRC-16/MODBUS (0xA001) |
| `chklib22.dll` | `OLS272_Bosch_Kia.dll` | 532572 | `dc07b1121b74fad7` | `0x10091DF7` | `0x10010E07` | 7.991 | CRC-16/GENIBUS-X25 (0x8408), CRC-16/MODBUS (0xA001) |
| `chklib23.dll` | `OLS277_Siemens_MS45.dll` | 536668 | `801f13846ac8387c` | `0x10092DF7` | `0x10011FCA` | 7.981 | CRC-16/GENIBUS-X25 (0x8408), CRC-16/MODBUS (0xA001) |
| `chklib24.dll` | `OLS280_Siemens_SID803.dll` | 532572 | `452751d0aa076034` | `0x100D1DF7` | `0x1001360C` | 7.961 | CRC-16/CCITT (0x1021), CRC-16/GENIBUS-X25 (0x8408), CRC-16/MODBUS (0xA001) |
| `chklib25.dll` | `OLS283_Sagem.dll` | 540764 | `08c75cc605828590` | `0x10094DF7` | `0x10013243` | 7.99 | CRC-16/CCITT (0x1021), CRC-16/GENIBUS-X25 (0x8408), CRC-16/MODBUS (0xA001) |
| `chklib26.dll` | `OLS284_Delphi_Ford.dll` | 626780 | `236dc49507851f35` | `0x100B7DF7` | `0x1002F6B9` | 7.976 | CRC-16/CCITT (0x1021), CRC-16/GENIBUS-X25 (0x8408), CRC-16/MODBUS (0xA001) |
| `chklib27.dll` | `OLS285_EDC16_RSA.dll` | 622684 | `9625ce3edb1b13a5` | `0x100B5DF7` | `0x1002D2A7` | 7.998 | CRC-16/CCITT (0x1021), CRC-16/GENIBUS-X25 (0x8408), CRC-16/MODBUS (0xA001) |
| `chklib28.dll` | `OLS286_Bosch_ME9_Volvo.dll` | 548956 | `f2e64f72f08d7560` | `0x100D7DF7` | `0x1001594D` | 7.962 | CRC-16/CCITT (0x1021), CRC-16/GENIBUS-X25 (0x8408), CRC-16/MODBUS (0xA001) |
| `chklib29.dll` | `OLS288_Bosch_MED9_VAG.dll` | 548956 | `74598cca4de381b9` | `0x10097DF7` | `0x10016B8C` | 7.982 | CRC-16/CCITT (0x1021), CRC-16/GENIBUS-X25 (0x8408), CRC-16/MODBUS (0xA001) |
| `chklib30.dll` | `OLS289_CASE.dll` | 540764 | `91fa8a8157bf4f77` | `0x100D5DF7` | `0x10016A92` | 7.964 | CRC-16/CCITT (0x1021), CRC-16/GENIBUS-X25 (0x8408), CRC-16/MODBUS (0xA001) |
| `chklib31.dll` | `OLS291_Bosch_ME9_MB.dll` | 540764 | `2cc05f1459f9d6ea` | `0x10093DF7` | `0x1001231A` | 7.984 | CRC-16/CCITT (0x1021), CRC-16/GENIBUS-X25 (0x8408), CRC-16/MODBUS (0xA001) |
| `chklib32.dll` | `OLS294_Marelli_MPC.dll` | 544860 | `2d3c9e08bcbbd473` | `0x10096DF7` | `0x10015389` | 7.963 | CRC-16/CCITT (0x1021), CRC-16/GENIBUS-X25 (0x8408), CRC-16/MODBUS (0xA001) |
| `chklib33.dll` | `OLS296_Visteon_MPC.dll` | 540764 | `76d592c47af0de9e` | `0x10093DF7` | `0x100121D9` | 7.983 | CRC-16/CCITT (0x1021), CRC-16/GENIBUS-X25 (0x8408), CRC-16/MODBUS (0xA001) |
| `chklib34.dll` | `OLS298_Siemens_Simos.dll` | 540764 | `ef355bd21ae74851` | `0x10095DF7` | `0x100142DB` | 7.996 | CRC-16/CCITT (0x1021), CRC-16/GENIBUS-X25 (0x8408), CRC-16/MODBUS (0xA001) |

## Fichas individuales (34/34)

### `chklib01.dll` — `OLS223_Bosch_ME7_BMW.dll`

- **SHA-256 (prefijo 16)**: `5bd57ee2d5a70229` | **Tamano**: 536668 bytes | **WinOLS min.**: `1.700`
- **Punto de entrada (`AddressOfEntryPoint`)**: `0x10092DF7` (en `.text1`, stub Armadillo, `H = 6.382`)
- **Tabla de exports**: ordinal `1` -> `?DllInit@@YA_NPAVCChecksumInterface@@K@Z` @ `0x10011F2B` (`export_count = 1`)
- **Estado del codigo**: `.text` `RawSize = 0`, payload cifrado en `.pdata` (`H = 7.972`)
- **Tablas CRC verificadas en `.rdata`**:
  - `CRC-16/GENIBUS-X25 (0x8408)@0x1000F220(.rdata)`
  - `CRC-16/MODBUS (0xA001)@0x1000F420(.rdata)`
  - `CRC-32/IEEE (0xEDB88320)@0x100AB554(.data1)` (runtime)
- **Portable a Go**: algoritmos CRC puros de las tablas anteriores (`plugins.go` / `checksum.go`).
- **No portable estaticamente**: geometria de bloques/scrambling especifico de `OLS223_Bosch_ME7_BMW.dll` (`.text` `RawSize=0`, cifrado en `.pdata` `H=7.972`, acoplado a `CChecksumInterface*`).

### `chklib02.dll` — `OLS226_Bosch_ME20.dll`

- **SHA-256 (prefijo 16)**: `8306dfda875d358f` | **Tamano**: 532572 bytes | **WinOLS min.**: `1.700`
- **Punto de entrada (`AddressOfEntryPoint`)**: `0x10091DF7` (en `.text1`, stub Armadillo, `H = 6.366`)
- **Tabla de exports**: ordinal `1` -> `?DllInit@@YA_NPAVCChecksumInterface@@K@Z` @ `0x10010F88` (`export_count = 1`)
- **Estado del codigo**: `.text` `RawSize = 0`, payload cifrado en `.pdata` (`H = 7.993`)
- **Tablas CRC verificadas en `.rdata`**:
  - `CRC-16/GENIBUS-X25 (0x8408)@0x1000E248(.rdata)`
  - `CRC-16/MODBUS (0xA001)@0x1000E448(.rdata)`
  - `CRC-32/IEEE (0xEDB88320)@0x100AA554(.data1)` (runtime)
- **Portable a Go**: algoritmos CRC puros de las tablas anteriores (`plugins.go` / `checksum.go`).
- **No portable estaticamente**: geometria de bloques/scrambling especifico de `OLS226_Bosch_ME20.dll` (`.text` `RawSize=0`, cifrado en `.pdata` `H=7.993`, acoplado a `CChecksumInterface*`).

### `chklib03.dll` — `OLS227_Siemens_MS41.dll`

- **SHA-256 (prefijo 16)**: `4668e570c9bfc1c3` | **Tamano**: 540764 bytes | **WinOLS min.**: `1.700`
- **Punto de entrada (`AddressOfEntryPoint`)**: `0x10093DF7` (en `.text1`, stub Armadillo, `H = 6.378`)
- **Tabla de exports**: ordinal `1` -> `?DllInit@@YA_NPAVCChecksumInterface@@K@Z` @ `0x1001226A` (`export_count = 1`)
- **Estado del codigo**: `.text` `RawSize = 0`, payload cifrado en `.pdata` (`H = 7.975`)
- **Tablas CRC verificadas en `.rdata`**:
  - `CRC-16/CCITT (0x1021)@0x1000F680(.rdata)`
  - `CRC-16/GENIBUS-X25 (0x8408)@0x1000F280(.rdata)`
  - `CRC-16/MODBUS (0xA001)@0x1000F480(.rdata)`
  - `CRC-32/IEEE (0xEDB88320)@0x100AC554(.data1)` (runtime)
- **Portable a Go**: algoritmos CRC puros de las tablas anteriores (`plugins.go` / `checksum.go`).
- **No portable estaticamente**: geometria de bloques/scrambling especifico de `OLS227_Siemens_MS41.dll` (`.text` `RawSize=0`, cifrado en `.pdata` `H=7.975`, acoplado a `CChecksumInterface*`).

### `chklib04.dll` — `OLS228_Bosch_CR2_BMW.dll`

- **SHA-256 (prefijo 16)**: `cfa9ff7614b030c4` | **Tamano**: 540764 bytes | **WinOLS min.**: `1.700`
- **Punto de entrada (`AddressOfEntryPoint`)**: `0x10093DF7` (en `.text1`, stub Armadillo, `H = 6.378`)
- **Tabla de exports**: ordinal `1` -> `?DllInit@@YA_NPAVCChecksumInterface@@K@Z` @ `0x1001214B` (`export_count = 1`)
- **Estado del codigo**: `.text` `RawSize = 0`, payload cifrado en `.pdata` (`H = 7.976`)
- **Tablas CRC verificadas en `.rdata`**:
  - `CRC-16/CCITT (0x1021)@0x1000F628(.rdata)`
  - `CRC-16/GENIBUS-X25 (0x8408)@0x1000F228(.rdata)`
  - `CRC-16/MODBUS (0xA001)@0x1000F428(.rdata)`
  - `CRC-32/IEEE (0xEDB88320)@0x100AC554(.data1)` (runtime)
- **Portable a Go**: algoritmos CRC puros de las tablas anteriores (`plugins.go` / `checksum.go`).
- **No portable estaticamente**: geometria de bloques/scrambling especifico de `OLS228_Bosch_CR2_BMW.dll` (`.text` `RawSize=0`, cifrado en `.pdata` `H=7.976`, acoplado a `CChecksumInterface*`).

### `chklib05.dll` — `OLS232G_Bosch_ME7.dll`

- **SHA-256 (prefijo 16)**: `a066fb3008243cbc` | **Tamano**: 540764 bytes | **WinOLS min.**: `1.700`
- **Punto de entrada (`AddressOfEntryPoint`)**: `0x10095DF7` (en `.text1`, stub Armadillo, `H = 6.36`)
- **Tabla de exports**: ordinal `1` -> `?DllInit@@YA_NPAVCChecksumInterface@@K@Z` @ `0x10013148` (`export_count = 1`)
- **Estado del codigo**: `.text` `RawSize = 0`, payload cifrado en `.pdata` (`H = 7.994`)
- **Tablas CRC verificadas en `.rdata`**:
  - `CRC-16/GENIBUS-X25 (0x8408)@0x10010370(.rdata)`
  - `CRC-16/MODBUS (0xA001)@0x10010570(.rdata)`
  - `CRC-32/IEEE (0xEDB88320)@0x100AE554(.data1)` (runtime)
- **Portable a Go**: algoritmos CRC puros de las tablas anteriores (`plugins.go` / `checksum.go`).
- **No portable estaticamente**: geometria de bloques/scrambling especifico de `OLS232G_Bosch_ME7.dll` (`.text` `RawSize=0`, cifrado en `.pdata` `H=7.994`, acoplado a `CChecksumInterface*`).

### `chklib06.dll` — `OLS233_Bosch_V41.dll`

- **SHA-256 (prefijo 16)**: `3f69469a4e124eba` | **Tamano**: 540764 bytes | **WinOLS min.**: `1.700`
- **Punto de entrada (`AddressOfEntryPoint`)**: `0x10094DF7` (en `.text1`, stub Armadillo, `H = 6.376`)
- **Tabla de exports**: ordinal `1` -> `?DllInit@@YA_NPAVCChecksumInterface@@K@Z` @ `0x10012407` (`export_count = 1`)
- **Estado del codigo**: `.text` `RawSize = 0`, payload cifrado en `.pdata` (`H = 7.989`)
- **Tablas CRC verificadas en `.rdata`**:
  - `CRC-16/CCITT (0x1021)@0x1000F848(.rdata)`
  - `CRC-16/GENIBUS-X25 (0x8408)@0x1000F448(.rdata)`
  - `CRC-16/MODBUS (0xA001)@0x1000F648(.rdata)`
  - `CRC-32/IEEE (0xEDB88320)@0x100AD554(.data1)` (runtime)
- **Portable a Go**: algoritmos CRC puros de las tablas anteriores (`plugins.go` / `checksum.go`).
- **No portable estaticamente**: geometria de bloques/scrambling especifico de `OLS233_Bosch_V41.dll` (`.text` `RawSize=0`, cifrado en `.pdata` `H=7.989`, acoplado a `CChecksumInterface*`).

### `chklib07.dll` — `OLS235_Bosch_CR2.dll`

- **SHA-256 (prefijo 16)**: `e1ee531503212e6b` | **Tamano**: 540764 bytes | **WinOLS min.**: `1.700`
- **Punto de entrada (`AddressOfEntryPoint`)**: `0x10094DF7` (en `.text1`, stub Armadillo, `H = 6.376`)
- **Tabla de exports**: ordinal `1` -> `?DllInit@@YA_NPAVCChecksumInterface@@K@Z` @ `0x10012157` (`export_count = 1`)
- **Estado del codigo**: `.text` `RawSize = 0`, payload cifrado en `.pdata` (`H = 7.982`)
- **Tablas CRC verificadas en `.rdata`**:
  - `CRC-16/GENIBUS-X25 (0x8408)@0x1000F448(.rdata)`
  - `CRC-16/MODBUS (0xA001)@0x1000F648(.rdata)`
  - `CRC-32/IEEE (0xEDB88320)@0x100AD554(.data1)` (runtime)
- **Portable a Go**: algoritmos CRC puros de las tablas anteriores (`plugins.go` / `checksum.go`).
- **No portable estaticamente**: geometria de bloques/scrambling especifico de `OLS235_Bosch_CR2.dll` (`.text` `RawSize=0`, cifrado en `.pdata` `H=7.982`, acoplado a `CChecksumInterface*`).

### `chklib08.dll` — `OLS237_Siemens_MSS52.dll`

- **SHA-256 (prefijo 16)**: `557d54cae3d2f040` | **Tamano**: 540764 bytes | **WinOLS min.**: `1.700`
- **Punto de entrada (`AddressOfEntryPoint`)**: `0x10093DF7` (en `.text1`, stub Armadillo, `H = 6.378`)
- **Tabla de exports**: ordinal `1` -> `?DllInit@@YA_NPAVCChecksumInterface@@K@Z` @ `0x1001220B` (`export_count = 1`)
- **Estado del codigo**: `.text` `RawSize = 0`, payload cifrado en `.pdata` (`H = 7.985`)
- **Tablas CRC verificadas en `.rdata`**:
  - `CRC-16/CCITT (0x1021)@0x1000F6E8(.rdata)`
  - `CRC-16/GENIBUS-X25 (0x8408)@0x1000F2E8(.rdata)`
  - `CRC-16/MODBUS (0xA001)@0x1000F4E8(.rdata)`
  - `CRC-32/IEEE (0xEDB88320)@0x100AC554(.data1)` (runtime)
- **Portable a Go**: algoritmos CRC puros de las tablas anteriores (`plugins.go` / `checksum.go`).
- **No portable estaticamente**: geometria de bloques/scrambling especifico de `OLS237_Siemens_MSS52.dll` (`.text` `RawSize=0`, cifrado en `.pdata` `H=7.985`, acoplado a `CChecksumInterface*`).

### `chklib09.dll` — `OLS238_SDB.dll`

- **SHA-256 (prefijo 16)**: `32eeda9f172edf73` | **Tamano**: 548956 bytes | **WinOLS min.**: `1.700`
- **Punto de entrada (`AddressOfEntryPoint`)**: `0x1009BDF7` (en `.text1`, stub Armadillo, `H = 6.369`)
- **Tabla de exports**: ordinal `1` -> `?DllInit@@YA_NPAVCChecksumInterface@@K@Z` @ `0x1001A891` (`export_count = 1`)
- **Estado del codigo**: `.text` `RawSize = 0`, payload cifrado en `.pdata` (`H = 7.998`)
- **Tablas CRC verificadas en `.rdata`**:
  - `CRC-16/CCITT (0x1021)@0x10017B18(.rdata)`
  - `CRC-16/GENIBUS-X25 (0x8408)@0x10017718(.rdata)`
  - `CRC-16/MODBUS (0xA001)@0x10017918(.rdata)`
  - `CRC-32/IEEE (0xEDB88320)@0x100B4554(.data1)` (runtime)
- **Portable a Go**: algoritmos CRC puros de las tablas anteriores (`plugins.go` / `checksum.go`).
- **No portable estaticamente**: geometria de bloques/scrambling especifico de `OLS238_SDB.dll` (`.text` `RawSize=0`, cifrado en `.pdata` `H=7.998`, acoplado a `CChecksumInterface*`).

### `chklib10.dll` — `OLS242_Siemens_SIM4LE.dll`

- **SHA-256 (prefijo 16)**: `2dc326c02d3ee925` | **Tamano**: 540764 bytes | **WinOLS min.**: `1.700`
- **Punto de entrada (`AddressOfEntryPoint`)**: `0x10094DF7` (en `.text1`, stub Armadillo, `H = 6.376`)
- **Tabla de exports**: ordinal `1` -> `?DllInit@@YA_NPAVCChecksumInterface@@K@Z` @ `0x100130AC` (`export_count = 1`)
- **Estado del codigo**: `.text` `RawSize = 0`, payload cifrado en `.pdata` (`H = 7.983`)
- **Tablas CRC verificadas en `.rdata`**:
  - `CRC-16/GENIBUS-X25 (0x8408)@0x10010398(.rdata)`
  - `CRC-16/MODBUS (0xA001)@0x10010598(.rdata)`
  - `CRC-32/IEEE (0xEDB88320)@0x100AD554(.data1)` (runtime)
- **Portable a Go**: algoritmos CRC puros de las tablas anteriores (`plugins.go` / `checksum.go`).
- **No portable estaticamente**: geometria de bloques/scrambling especifico de `OLS242_Siemens_SIM4LE.dll` (`.text` `RawSize=0`, cifrado en `.pdata` `H=7.983`, acoplado a `CChecksumInterface*`).

### `chklib11.dll` — `OLS244_SB_VAG.dll`

- **SHA-256 (prefijo 16)**: `1c85dc91cabfbbe7` | **Tamano**: 544860 bytes | **WinOLS min.**: `1.700`
- **Punto de entrada (`AddressOfEntryPoint`)**: `0x10096DF7` (en `.text1`, stub Armadillo, `H = 6.376`)
- **Tabla de exports**: ordinal `1` -> `?DllInit@@YA_NPAVCChecksumInterface@@K@Z` @ `0x100157E4` (`export_count = 1`)
- **Estado del codigo**: `.text` `RawSize = 0`, payload cifrado en `.pdata` (`H = 7.984`)
- **Tablas CRC verificadas en `.rdata`**:
  - `CRC-16/CCITT (0x1021)@0x10012A68(.rdata)`
  - `CRC-16/GENIBUS-X25 (0x8408)@0x10012668(.rdata)`
  - `CRC-16/MODBUS (0xA001)@0x10012868(.rdata)`
  - `CRC-32/IEEE (0xEDB88320)@0x100AF554(.data1)` (runtime)
- **Portable a Go**: algoritmos CRC puros de las tablas anteriores (`plugins.go` / `checksum.go`).
- **No portable estaticamente**: geometria de bloques/scrambling especifico de `OLS244_SB_VAG.dll` (`.text` `RawSize=0`, cifrado en `.pdata` `H=7.984`, acoplado a `CChecksumInterface*`).

### `chklib12.dll` — `OLS248_Siemens_Volvo_Renault.dll`

- **SHA-256 (prefijo 16)**: `7abd1257da969df0` | **Tamano**: 544860 bytes | **WinOLS min.**: `1.700`
- **Punto de entrada (`AddressOfEntryPoint`)**: `0x10095DF7` (en `.text1`, stub Armadillo, `H = 6.36`)
- **Tabla de exports**: ordinal `1` -> `?DllInit@@YA_NPAVCChecksumInterface@@K@Z` @ `0x10014573` (`export_count = 1`)
- **Estado del codigo**: `.text` `RawSize = 0`, payload cifrado en `.pdata` (`H = 7.971`)
- **Tablas CRC verificadas en `.rdata`**:
  - `CRC-16/CCITT (0x1021)@0x10011A40(.rdata)`
  - `CRC-16/GENIBUS-X25 (0x8408)@0x10011640(.rdata)`
  - `CRC-16/MODBUS (0xA001)@0x10011840(.rdata)`
  - `CRC-32/IEEE (0xEDB88320)@0x100AE554(.data1)` (runtime)
- **Portable a Go**: algoritmos CRC puros de las tablas anteriores (`plugins.go` / `checksum.go`).
- **No portable estaticamente**: geometria de bloques/scrambling especifico de `OLS248_Siemens_Volvo_Renault.dll` (`.text` `RawSize=0`, cifrado en `.pdata` `H=7.971`, acoplado a `CChecksumInterface*`).

### `chklib13.dll` — `OLS249_Bosch_ME7_Asia.dll`

- **SHA-256 (prefijo 16)**: `b06047963c5bd982` | **Tamano**: 540764 bytes | **WinOLS min.**: `1.700`
- **Punto de entrada (`AddressOfEntryPoint`)**: `0x10094DF7` (en `.text1`, stub Armadillo, `H = 6.376`)
- **Tabla de exports**: ordinal `1` -> `?DllInit@@YA_NPAVCChecksumInterface@@K@Z` @ `0x100133DC` (`export_count = 1`)
- **Estado del codigo**: `.text` `RawSize = 0`, payload cifrado en `.pdata` (`H = 7.982`)
- **Tablas CRC verificadas en `.rdata`**:
  - `CRC-16/CCITT (0x1021)@0x100106C8(.rdata)`
  - `CRC-16/GENIBUS-X25 (0x8408)@0x100102C8(.rdata)`
  - `CRC-16/MODBUS (0xA001)@0x100104C8(.rdata)`
  - `CRC-32/IEEE (0xEDB88320)@0x100AD554(.data1)` (runtime)
- **Portable a Go**: algoritmos CRC puros de las tablas anteriores (`plugins.go` / `checksum.go`).
- **No portable estaticamente**: geometria de bloques/scrambling especifico de `OLS249_Bosch_ME7_Asia.dll` (`.text` `RawSize=0`, cifrado en `.pdata` `H=7.982`, acoplado a `CChecksumInterface*`).

### `chklib14.dll` — `OLS250_Bosch_ME7_Peugeot.dll`

- **SHA-256 (prefijo 16)**: `42b009b1efccdf6a` | **Tamano**: 544860 bytes | **WinOLS min.**: `1.700`
- **Punto de entrada (`AddressOfEntryPoint`)**: `0x10097DF7` (en `.text1`, stub Armadillo, `H = 6.38`)
- **Tabla de exports**: ordinal `1` -> `?DllInit@@YA_NPAVCChecksumInterface@@K@Z` @ `0x1001666F` (`export_count = 1`)
- **Estado del codigo**: `.text` `RawSize = 0`, payload cifrado en `.pdata` (`H = 7.99`)
- **Tablas CRC verificadas en `.rdata`**:
  - `CRC-16/CCITT (0x1021)@0x100138E8(.rdata)`
  - `CRC-16/GENIBUS-X25 (0x8408)@0x100134E8(.rdata)`
  - `CRC-16/MODBUS (0xA001)@0x100136E8(.rdata)`
  - `CRC-32/IEEE (0xEDB88320)@0x100B0554(.data1)` (runtime)
- **Portable a Go**: algoritmos CRC puros de las tablas anteriores (`plugins.go` / `checksum.go`).
- **No portable estaticamente**: geometria de bloques/scrambling especifico de `OLS250_Bosch_ME7_Peugeot.dll` (`.text` `RawSize=0`, cifrado en `.pdata` `H=7.99`, acoplado a `CChecksumInterface*`).

### `chklib15.dll` — `OLS255_Bosch_MS6x.dll`

- **SHA-256 (prefijo 16)**: `f7d5447f89547307` | **Tamano**: 544860 bytes | **WinOLS min.**: `1.700`
- **Punto de entrada (`AddressOfEntryPoint`)**: `0x10095DF7` (en `.text1`, stub Armadillo, `H = 6.36`)
- **Tabla de exports**: ordinal `1` -> `?DllInit@@YA_NPAVCChecksumInterface@@K@Z` @ `0x100134A8` (`export_count = 1`)
- **Estado del codigo**: `.text` `RawSize = 0`, payload cifrado en `.pdata` (`H = 7.961`)
- **Tablas CRC verificadas en `.rdata`**:
  - `CRC-16/CCITT (0x1021)@0x10010728(.rdata)`
  - `CRC-16/GENIBUS-X25 (0x8408)@0x10010328(.rdata)`
  - `CRC-16/MODBUS (0xA001)@0x10010528(.rdata)`
  - `CRC-32/IEEE (0xEDB88320)@0x100AE554(.data1)` (runtime)
- **Portable a Go**: algoritmos CRC puros de las tablas anteriores (`plugins.go` / `checksum.go`).
- **No portable estaticamente**: geometria de bloques/scrambling especifico de `OLS255_Bosch_MS6x.dll` (`.text` `RawSize=0`, cifrado en `.pdata` `H=7.961`, acoplado a `CChecksumInterface*`).

### `chklib16.dll` — `OLS259_Marelli.dll`

- **SHA-256 (prefijo 16)**: `9698629a03139209` | **Tamano**: 544860 bytes | **WinOLS min.**: `1.700`
- **Punto de entrada (`AddressOfEntryPoint`)**: `0x10097DF7` (en `.text1`, stub Armadillo, `H = 6.38`)
- **Tabla de exports**: ordinal `1` -> `?DllInit@@YA_NPAVCChecksumInterface@@K@Z` @ `0x10015515` (`export_count = 1`)
- **Estado del codigo**: `.text` `RawSize = 0`, payload cifrado en `.pdata` (`H = 7.99`)
- **Tablas CRC verificadas en `.rdata`**:
  - `CRC-16/CCITT (0x1021)@0x100129F8(.rdata)`
  - `CRC-16/GENIBUS-X25 (0x8408)@0x100125F8(.rdata)`
  - `CRC-16/MODBUS (0xA001)@0x100127F8(.rdata)`
  - `CRC-32/IEEE (0xEDB88320)@0x100B0554(.data1)` (runtime)
- **Portable a Go**: algoritmos CRC puros de las tablas anteriores (`plugins.go` / `checksum.go`).
- **No portable estaticamente**: geometria de bloques/scrambling especifico de `OLS259_Marelli.dll` (`.text` `RawSize=0`, cifrado en `.pdata` `H=7.99`, acoplado a `CChecksumInterface*`).

### `chklib17.dll` — `OLS262_Bosch_ME7_2002.dll`

- **SHA-256 (prefijo 16)**: `c7f27e467fa01a2a` | **Tamano**: 544860 bytes | **WinOLS min.**: `1.700`
- **Punto de entrada (`AddressOfEntryPoint`)**: `0x10096DF7` (en `.text1`, stub Armadillo, `H = 6.376`)
- **Tabla de exports**: ordinal `1` -> `?DllInit@@YA_NPAVCChecksumInterface@@K@Z` @ `0x1001543C` (`export_count = 1`)
- **Estado del codigo**: `.text` `RawSize = 0`, payload cifrado en `.pdata` (`H = 7.989`)
- **Tablas CRC verificadas en `.rdata`**:
  - `CRC-16/GENIBUS-X25 (0x8408)@0x10012520(.rdata)`
  - `CRC-16/MODBUS (0xA001)@0x10012720(.rdata)`
  - `CRC-32/IEEE (0xEDB88320)@0x100AF554(.data1)` (runtime)
- **Portable a Go**: algoritmos CRC puros de las tablas anteriores (`plugins.go` / `checksum.go`).
- **No portable estaticamente**: geometria de bloques/scrambling especifico de `OLS262_Bosch_ME7_2002.dll` (`.text` `RawSize=0`, cifrado en `.pdata` `H=7.989`, acoplado a `CChecksumInterface*`).

### `chklib18.dll` — `OLS264_Bosch_V41_2002.dll`

- **SHA-256 (prefijo 16)**: `1817fb73d09dc9fb` | **Tamano**: 536668 bytes | **WinOLS min.**: `1.700`
- **Punto de entrada (`AddressOfEntryPoint`)**: `0x10092DF7` (en `.text1`, stub Armadillo, `H = 6.382`)
- **Tabla de exports**: ordinal `1` -> `?DllInit@@YA_NPAVCChecksumInterface@@K@Z` @ `0x10011F2C` (`export_count = 1`)
- **Estado del codigo**: `.text` `RawSize = 0`, payload cifrado en `.pdata` (`H = 7.972`)
- **Tablas CRC verificadas en `.rdata`**:
  - `CRC-16/GENIBUS-X25 (0x8408)@0x1000F220(.rdata)`
  - `CRC-16/MODBUS (0xA001)@0x1000F420(.rdata)`
  - `CRC-32/IEEE (0xEDB88320)@0x100AB554(.data1)` (runtime)
- **Portable a Go**: algoritmos CRC puros de las tablas anteriores (`plugins.go` / `checksum.go`).
- **No portable estaticamente**: geometria de bloques/scrambling especifico de `OLS264_Bosch_V41_2002.dll` (`.text` `RawSize=0`, cifrado en `.pdata` `H=7.972`, acoplado a `CChecksumInterface*`).

### `chklib19.dll` — `OLS266_Bosch_ME9_BMW.dll`

- **SHA-256 (prefijo 16)**: `5a6a6c63400ee561` | **Tamano**: 540764 bytes | **WinOLS min.**: `1.700`
- **Punto de entrada (`AddressOfEntryPoint`)**: `0x10094DF7` (en `.text1`, stub Armadillo, `H = 6.376`)
- **Tabla de exports**: ordinal `1` -> `?DllInit@@YA_NPAVCChecksumInterface@@K@Z` @ `0x1001319B` (`export_count = 1`)
- **Estado del codigo**: `.text` `RawSize = 0`, payload cifrado en `.pdata` (`H = 7.99`)
- **Tablas CRC verificadas en `.rdata`**:
  - `CRC-16/GENIBUS-X25 (0x8408)@0x10010228(.rdata)`
  - `CRC-16/MODBUS (0xA001)@0x10010428(.rdata)`
  - `CRC-32/IEEE (0xEDB88320)@0x100AD554(.data1)` (runtime)
- **Portable a Go**: algoritmos CRC puros de las tablas anteriores (`plugins.go` / `checksum.go`).
- **No portable estaticamente**: geometria de bloques/scrambling especifico de `OLS266_Bosch_ME9_BMW.dll` (`.text` `RawSize=0`, cifrado en `.pdata` `H=7.99`, acoplado a `CChecksumInterface*`).

### `chklib20.dll` — `OLS269_Ford_TDCI.dll`

- **SHA-256 (prefijo 16)**: `6629b96808da0501` | **Tamano**: 630876 bytes | **WinOLS min.**: `1.700`
- **Punto de entrada (`AddressOfEntryPoint`)**: `0x100F9DF7` (en `.text1`, stub Armadillo, `H = 6.356`)
- **Tabla de exports**: ordinal `1` -> `?DllInit@@YA_NPAVCChecksumInterface@@K@Z` @ `0x100311E7` (`export_count = 1`)
- **Estado del codigo**: `.text` `RawSize = 0`, payload cifrado en `.pdata` (`H = 7.993`)
- **Tablas CRC verificadas en `.rdata`**:
  - `CRC-16/CCITT (0x1021)@0x100298F8(.rdata)`
  - `CRC-16/GENIBUS-X25 (0x8408)@0x100294F8(.rdata)`
  - `CRC-16/MODBUS (0xA001)@0x100296F8(.rdata)`
  - `CRC-32/IEEE (0xEDB88320)@0x10112554(.data1)` (runtime)
- **Portable a Go**: algoritmos CRC puros de las tablas anteriores (`plugins.go` / `checksum.go`).
- **No portable estaticamente**: geometria de bloques/scrambling especifico de `OLS269_Ford_TDCI.dll` (`.text` `RawSize=0`, cifrado en `.pdata` `H=7.993`, acoplado a `CChecksumInterface*`).

### `chklib21.dll` — `OLS270_Bosch_DME_DDE.dll`

- **SHA-256 (prefijo 16)**: `21e9da223545c286` | **Tamano**: 532572 bytes | **WinOLS min.**: `1.700`
- **Punto de entrada (`AddressOfEntryPoint`)**: `0x100D0DF7` (en `.text1`, stub Armadillo, `H = 6.382`)
- **Tabla de exports**: ordinal `1` -> `?DllInit@@YA_NPAVCChecksumInterface@@K@Z` @ `0x100124CB` (`export_count = 1`)
- **Estado del codigo**: `.text` `RawSize = 0`, payload cifrado en `.pdata` (`H = 7.955`)
- **Tablas CRC verificadas en `.rdata`**:
  - `CRC-16/CCITT (0x1021)@0x100107D8(.rdata)`
  - `CRC-16/GENIBUS-X25 (0x8408)@0x100103D8(.rdata)`
  - `CRC-16/MODBUS (0xA001)@0x100105D8(.rdata)`
  - `CRC-32/IEEE (0xEDB88320)@0x100E9554(.data1)` (runtime)
- **Portable a Go**: algoritmos CRC puros de las tablas anteriores (`plugins.go` / `checksum.go`).
- **No portable estaticamente**: geometria de bloques/scrambling especifico de `OLS270_Bosch_DME_DDE.dll` (`.text` `RawSize=0`, cifrado en `.pdata` `H=7.955`, acoplado a `CChecksumInterface*`).

### `chklib22.dll` — `OLS272_Bosch_Kia.dll`

- **SHA-256 (prefijo 16)**: `dc07b1121b74fad7` | **Tamano**: 532572 bytes | **WinOLS min.**: `1.700`
- **Punto de entrada (`AddressOfEntryPoint`)**: `0x10091DF7` (en `.text1`, stub Armadillo, `H = 6.366`)
- **Tabla de exports**: ordinal `1` -> `?DllInit@@YA_NPAVCChecksumInterface@@K@Z` @ `0x10010E07` (`export_count = 1`)
- **Estado del codigo**: `.text` `RawSize = 0`, payload cifrado en `.pdata` (`H = 7.991`)
- **Tablas CRC verificadas en `.rdata`**:
  - `CRC-16/GENIBUS-X25 (0x8408)@0x1000E220(.rdata)`
  - `CRC-16/MODBUS (0xA001)@0x1000E420(.rdata)`
  - `CRC-32/IEEE (0xEDB88320)@0x100AA554(.data1)` (runtime)
- **Portable a Go**: algoritmos CRC puros de las tablas anteriores (`plugins.go` / `checksum.go`).
- **No portable estaticamente**: geometria de bloques/scrambling especifico de `OLS272_Bosch_Kia.dll` (`.text` `RawSize=0`, cifrado en `.pdata` `H=7.991`, acoplado a `CChecksumInterface*`).

### `chklib23.dll` — `OLS277_Siemens_MS45.dll`

- **SHA-256 (prefijo 16)**: `801f13846ac8387c` | **Tamano**: 536668 bytes | **WinOLS min.**: `1.700`
- **Punto de entrada (`AddressOfEntryPoint`)**: `0x10092DF7` (en `.text1`, stub Armadillo, `H = 6.382`)
- **Tabla de exports**: ordinal `1` -> `?DllInit@@YA_NPAVCChecksumInterface@@K@Z` @ `0x10011FCA` (`export_count = 1`)
- **Estado del codigo**: `.text` `RawSize = 0`, payload cifrado en `.pdata` (`H = 7.981`)
- **Tablas CRC verificadas en `.rdata`**:
  - `CRC-16/GENIBUS-X25 (0x8408)@0x1000F208(.rdata)`
  - `CRC-16/MODBUS (0xA001)@0x1000F408(.rdata)`
  - `CRC-32/IEEE (0xEDB88320)@0x100AB554(.data1)` (runtime)
- **Portable a Go**: algoritmos CRC puros de las tablas anteriores (`plugins.go` / `checksum.go`).
- **No portable estaticamente**: geometria de bloques/scrambling especifico de `OLS277_Siemens_MS45.dll` (`.text` `RawSize=0`, cifrado en `.pdata` `H=7.981`, acoplado a `CChecksumInterface*`).

### `chklib24.dll` — `OLS280_Siemens_SID803.dll`

- **SHA-256 (prefijo 16)**: `452751d0aa076034` | **Tamano**: 532572 bytes | **WinOLS min.**: `1.700`
- **Punto de entrada (`AddressOfEntryPoint`)**: `0x100D1DF7` (en `.text1`, stub Armadillo, `H = 6.366`)
- **Tabla de exports**: ordinal `1` -> `?DllInit@@YA_NPAVCChecksumInterface@@K@Z` @ `0x1001360C` (`export_count = 1`)
- **Estado del codigo**: `.text` `RawSize = 0`, payload cifrado en `.pdata` (`H = 7.961`)
- **Tablas CRC verificadas en `.rdata`**:
  - `CRC-16/CCITT (0x1021)@0x10011920(.rdata)`
  - `CRC-16/GENIBUS-X25 (0x8408)@0x10011520(.rdata)`
  - `CRC-16/MODBUS (0xA001)@0x10011720(.rdata)`
  - `CRC-32/IEEE (0xEDB88320)@0x100EA554(.data1)` (runtime)
- **Portable a Go**: algoritmos CRC puros de las tablas anteriores (`plugins.go` / `checksum.go`).
- **No portable estaticamente**: geometria de bloques/scrambling especifico de `OLS280_Siemens_SID803.dll` (`.text` `RawSize=0`, cifrado en `.pdata` `H=7.961`, acoplado a `CChecksumInterface*`).

### `chklib25.dll` — `OLS283_Sagem.dll`

- **SHA-256 (prefijo 16)**: `08c75cc605828590` | **Tamano**: 540764 bytes | **WinOLS min.**: `1.700`
- **Punto de entrada (`AddressOfEntryPoint`)**: `0x10094DF7` (en `.text1`, stub Armadillo, `H = 6.376`)
- **Tabla de exports**: ordinal `1` -> `?DllInit@@YA_NPAVCChecksumInterface@@K@Z` @ `0x10013243` (`export_count = 1`)
- **Estado del codigo**: `.text` `RawSize = 0`, payload cifrado en `.pdata` (`H = 7.99`)
- **Tablas CRC verificadas en `.rdata`**:
  - `CRC-16/CCITT (0x1021)@0x10010728(.rdata)`
  - `CRC-16/GENIBUS-X25 (0x8408)@0x10010328(.rdata)`
  - `CRC-16/MODBUS (0xA001)@0x10010528(.rdata)`
  - `CRC-32/IEEE (0xEDB88320)@0x100AD554(.data1)` (runtime)
- **Portable a Go**: algoritmos CRC puros de las tablas anteriores (`plugins.go` / `checksum.go`).
- **No portable estaticamente**: geometria de bloques/scrambling especifico de `OLS283_Sagem.dll` (`.text` `RawSize=0`, cifrado en `.pdata` `H=7.99`, acoplado a `CChecksumInterface*`).

### `chklib26.dll` — `OLS284_Delphi_Ford.dll`

- **SHA-256 (prefijo 16)**: `236dc49507851f35` | **Tamano**: 626780 bytes | **WinOLS min.**: `1.700`
- **Punto de entrada (`AddressOfEntryPoint`)**: `0x100B7DF7` (en `.text1`, stub Armadillo, `H = 6.352`)
- **Tabla de exports**: ordinal `1` -> `?DllInit@@YA_NPAVCChecksumInterface@@K@Z` @ `0x1002F6B9` (`export_count = 1`)
- **Estado del codigo**: `.text` `RawSize = 0`, payload cifrado en `.pdata` (`H = 7.976`)
- **Tablas CRC verificadas en `.rdata`**:
  - `CRC-16/CCITT (0x1021)@0x10027CF8(.rdata)`
  - `CRC-16/GENIBUS-X25 (0x8408)@0x100278F8(.rdata)`
  - `CRC-16/MODBUS (0xA001)@0x10027AF8(.rdata)`
  - `CRC-32/IEEE (0xEDB88320)@0x100D0554(.data1)` (runtime)
- **Portable a Go**: algoritmos CRC puros de las tablas anteriores (`plugins.go` / `checksum.go`).
- **No portable estaticamente**: geometria de bloques/scrambling especifico de `OLS284_Delphi_Ford.dll` (`.text` `RawSize=0`, cifrado en `.pdata` `H=7.976`, acoplado a `CChecksumInterface*`).

### `chklib27.dll` — `OLS285_EDC16_RSA.dll`

- **SHA-256 (prefijo 16)**: `9625ce3edb1b13a5` | **Tamano**: 622684 bytes | **WinOLS min.**: `1.721`
- **Punto de entrada (`AddressOfEntryPoint`)**: `0x100B5DF7` (en `.text1`, stub Armadillo, `H = 6.331`)
- **Tabla de exports**: ordinal `1` -> `?DllInit@@YA_NPAVCChecksumInterface@@K@Z` @ `0x1002D2A7` (`export_count = 1`)
- **Estado del codigo**: `.text` `RawSize = 0`, payload cifrado en `.pdata` (`H = 7.998`)
- **Tablas CRC verificadas en `.rdata`**:
  - `CRC-16/CCITT (0x1021)@0x100265E0(.rdata)`
  - `CRC-16/GENIBUS-X25 (0x8408)@0x100261E0(.rdata)`
  - `CRC-16/MODBUS (0xA001)@0x100263E0(.rdata)`
  - `CRC-32/IEEE (0xEDB88320)@0x100CE554(.data1)` (runtime)
- **Portable a Go**: algoritmos CRC puros de las tablas anteriores (`plugins.go` / `checksum.go`).
- **No portable estaticamente**: geometria de bloques/scrambling especifico de `OLS285_EDC16_RSA.dll` (`.text` `RawSize=0`, cifrado en `.pdata` `H=7.998`, acoplado a `CChecksumInterface*`) + firma/verificacion RSA EDC16.

### `chklib28.dll` — `OLS286_Bosch_ME9_Volvo.dll`

- **SHA-256 (prefijo 16)**: `f2e64f72f08d7560` | **Tamano**: 548956 bytes | **WinOLS min.**: `1.700`
- **Punto de entrada (`AddressOfEntryPoint`)**: `0x100D7DF7` (en `.text1`, stub Armadillo, `H = 6.366`)
- **Tabla de exports**: ordinal `1` -> `?DllInit@@YA_NPAVCChecksumInterface@@K@Z` @ `0x1001594D` (`export_count = 1`)
- **Estado del codigo**: `.text` `RawSize = 0`, payload cifrado en `.pdata` (`H = 7.962`)
- **Tablas CRC verificadas en `.rdata`**:
  - `CRC-16/CCITT (0x1021)@0x10012B38(.rdata)`
  - `CRC-16/GENIBUS-X25 (0x8408)@0x10012738(.rdata)`
  - `CRC-16/MODBUS (0xA001)@0x10012938(.rdata)`
  - `CRC-32/IEEE (0xEDB88320)@0x100F0554(.data1)` (runtime)
- **Portable a Go**: algoritmos CRC puros de las tablas anteriores (`plugins.go` / `checksum.go`).
- **No portable estaticamente**: geometria de bloques/scrambling especifico de `OLS286_Bosch_ME9_Volvo.dll` (`.text` `RawSize=0`, cifrado en `.pdata` `H=7.962`, acoplado a `CChecksumInterface*`).

### `chklib29.dll` — `OLS288_Bosch_MED9_VAG.dll`

- **SHA-256 (prefijo 16)**: `74598cca4de381b9` | **Tamano**: 548956 bytes | **WinOLS min.**: `1.700`
- **Punto de entrada (`AddressOfEntryPoint`)**: `0x10097DF7` (en `.text1`, stub Armadillo, `H = 6.38`)
- **Tabla de exports**: ordinal `1` -> `?DllInit@@YA_NPAVCChecksumInterface@@K@Z` @ `0x10016B8C` (`export_count = 1`)
- **Estado del codigo**: `.text` `RawSize = 0`, payload cifrado en `.pdata` (`H = 7.982`)
- **Tablas CRC verificadas en `.rdata`**:
  - `CRC-16/CCITT (0x1021)@0x10013DB8(.rdata)`
  - `CRC-16/GENIBUS-X25 (0x8408)@0x100139B8(.rdata)`
  - `CRC-16/MODBUS (0xA001)@0x10013BB8(.rdata)`
  - `CRC-32/IEEE (0xEDB88320)@0x100B0554(.data1)` (runtime)
- **Portable a Go**: algoritmos CRC puros de las tablas anteriores (`plugins.go` / `checksum.go`).
- **No portable estaticamente**: geometria de bloques/scrambling especifico de `OLS288_Bosch_MED9_VAG.dll` (`.text` `RawSize=0`, cifrado en `.pdata` `H=7.982`, acoplado a `CChecksumInterface*`).

### `chklib30.dll` — `OLS289_CASE.dll`

- **SHA-256 (prefijo 16)**: `91fa8a8157bf4f77` | **Tamano**: 540764 bytes | **WinOLS min.**: `1.700`
- **Punto de entrada (`AddressOfEntryPoint`)**: `0x100D5DF7` (en `.text1`, stub Armadillo, `H = 6.357`)
- **Tabla de exports**: ordinal `1` -> `?DllInit@@YA_NPAVCChecksumInterface@@K@Z` @ `0x10016A92` (`export_count = 1`)
- **Estado del codigo**: `.text` `RawSize = 0`, payload cifrado en `.pdata` (`H = 7.964`)
- **Tablas CRC verificadas en `.rdata`**:
  - `CRC-16/CCITT (0x1021)@0x10014DE8(.rdata)`
  - `CRC-16/GENIBUS-X25 (0x8408)@0x100149E8(.rdata)`
  - `CRC-16/MODBUS (0xA001)@0x10014BE8(.rdata)`
  - `CRC-32/IEEE (0xEDB88320)@0x100EE554(.data1)` (runtime)
- **Portable a Go**: algoritmos CRC puros de las tablas anteriores (`plugins.go` / `checksum.go`).
- **No portable estaticamente**: geometria de bloques/scrambling especifico de `OLS289_CASE.dll` (`.text` `RawSize=0`, cifrado en `.pdata` `H=7.964`, acoplado a `CChecksumInterface*`).

### `chklib31.dll` — `OLS291_Bosch_ME9_MB.dll`

- **SHA-256 (prefijo 16)**: `2cc05f1459f9d6ea` | **Tamano**: 540764 bytes | **WinOLS min.**: `1.700`
- **Punto de entrada (`AddressOfEntryPoint`)**: `0x10093DF7` (en `.text1`, stub Armadillo, `H = 6.378`)
- **Tabla de exports**: ordinal `1` -> `?DllInit@@YA_NPAVCChecksumInterface@@K@Z` @ `0x1001231A` (`export_count = 1`)
- **Estado del codigo**: `.text` `RawSize = 0`, payload cifrado en `.pdata` (`H = 7.984`)
- **Tablas CRC verificadas en `.rdata`**:
  - `CRC-16/CCITT (0x1021)@0x1000F608(.rdata)`
  - `CRC-16/GENIBUS-X25 (0x8408)@0x1000F208(.rdata)`
  - `CRC-16/MODBUS (0xA001)@0x1000F408(.rdata)`
  - `CRC-32/IEEE (0xEDB88320)@0x100AC554(.data1)` (runtime)
- **Portable a Go**: algoritmos CRC puros de las tablas anteriores (`plugins.go` / `checksum.go`).
- **No portable estaticamente**: geometria de bloques/scrambling especifico de `OLS291_Bosch_ME9_MB.dll` (`.text` `RawSize=0`, cifrado en `.pdata` `H=7.984`, acoplado a `CChecksumInterface*`).

### `chklib32.dll` — `OLS294_Marelli_MPC.dll`

- **SHA-256 (prefijo 16)**: `2d3c9e08bcbbd473` | **Tamano**: 544860 bytes | **WinOLS min.**: `1.700`
- **Punto de entrada (`AddressOfEntryPoint`)**: `0x10096DF7` (en `.text1`, stub Armadillo, `H = 6.376`)
- **Tabla de exports**: ordinal `1` -> `?DllInit@@YA_NPAVCChecksumInterface@@K@Z` @ `0x10015389` (`export_count = 1`)
- **Estado del codigo**: `.text` `RawSize = 0`, payload cifrado en `.pdata` (`H = 7.963`)
- **Tablas CRC verificadas en `.rdata`**:
  - `CRC-16/CCITT (0x1021)@0x10012798(.rdata)`
  - `CRC-16/GENIBUS-X25 (0x8408)@0x10012398(.rdata)`
  - `CRC-16/MODBUS (0xA001)@0x10012598(.rdata)`
  - `CRC-32/IEEE (0xEDB88320)@0x100AF554(.data1)` (runtime)
- **Portable a Go**: algoritmos CRC puros de las tablas anteriores (`plugins.go` / `checksum.go`).
- **No portable estaticamente**: geometria de bloques/scrambling especifico de `OLS294_Marelli_MPC.dll` (`.text` `RawSize=0`, cifrado en `.pdata` `H=7.963`, acoplado a `CChecksumInterface*`).

### `chklib33.dll` — `OLS296_Visteon_MPC.dll`

- **SHA-256 (prefijo 16)**: `76d592c47af0de9e` | **Tamano**: 540764 bytes | **WinOLS min.**: `1.700`
- **Punto de entrada (`AddressOfEntryPoint`)**: `0x10093DF7` (en `.text1`, stub Armadillo, `H = 6.378`)
- **Tabla de exports**: ordinal `1` -> `?DllInit@@YA_NPAVCChecksumInterface@@K@Z` @ `0x100121D9` (`export_count = 1`)
- **Estado del codigo**: `.text` `RawSize = 0`, payload cifrado en `.pdata` (`H = 7.983`)
- **Tablas CRC verificadas en `.rdata`**:
  - `CRC-16/CCITT (0x1021)@0x1000F6B8(.rdata)`
  - `CRC-16/GENIBUS-X25 (0x8408)@0x1000F2B8(.rdata)`
  - `CRC-16/MODBUS (0xA001)@0x1000F4B8(.rdata)`
  - `CRC-32/IEEE (0xEDB88320)@0x100AC554(.data1)` (runtime)
- **Portable a Go**: algoritmos CRC puros de las tablas anteriores (`plugins.go` / `checksum.go`).
- **No portable estaticamente**: geometria de bloques/scrambling especifico de `OLS296_Visteon_MPC.dll` (`.text` `RawSize=0`, cifrado en `.pdata` `H=7.983`, acoplado a `CChecksumInterface*`).

### `chklib34.dll` — `OLS298_Siemens_Simos.dll`

- **SHA-256 (prefijo 16)**: `ef355bd21ae74851` | **Tamano**: 540764 bytes | **WinOLS min.**: `1.700`
- **Punto de entrada (`AddressOfEntryPoint`)**: `0x10095DF7` (en `.text1`, stub Armadillo, `H = 6.36`)
- **Tabla de exports**: ordinal `1` -> `?DllInit@@YA_NPAVCChecksumInterface@@K@Z` @ `0x100142DB` (`export_count = 1`)
- **Estado del codigo**: `.text` `RawSize = 0`, payload cifrado en `.pdata` (`H = 7.996`)
- **Tablas CRC verificadas en `.rdata`**:
  - `CRC-16/CCITT (0x1021)@0x10011700(.rdata)`
  - `CRC-16/GENIBUS-X25 (0x8408)@0x10011300(.rdata)`
  - `CRC-16/MODBUS (0xA001)@0x10011500(.rdata)`
  - `CRC-32/IEEE (0xEDB88320)@0x100AE554(.data1)` (runtime)
- **Portable a Go**: algoritmos CRC puros de las tablas anteriores (`plugins.go` / `checksum.go`).
- **No portable estaticamente**: geometria de bloques/scrambling especifico de `OLS298_Siemens_Simos.dll` (`.text` `RawSize=0`, cifrado en `.pdata` `H=7.996`, acoplado a `CChecksumInterface*`).
