// Clean-room WinOLS (.ols) binary project exporter in pure Go (zero external deps).
// Serializes standard unencrypted "WinOLS File" v800 headers, embedded ROM versions
// (Original + Modified delimited with standard FADECAFE/CAFEAFFE sentinels), vehicle
// metadata, and Kennfeld map definitions with honest reporting of unsupported features.
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package binols

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
	"os"
)

// OLSExportReport informa cuántas versiones y mapas se exportaron a .ols y cualquier aviso honesto.
type OLSExportReport struct {
	VersionsExported int
	MapsExported     int
	MapsSkipped      int
	TotalBytes       int
	Warnings         []string
}

func escribirCadenaOLSv800(buf *bytes.Buffer, s string) {
	b := []byte(s)
	var l4 [4]byte
	binary.LittleEndian.PutUint32(l4[:], uint32(len(b)))
	buf.Write(l4[:])
	buf.Write(b)
}

func escribirBloqueROMOLS(buf *bytes.Buffer, base uint64, data []byte) {
	// Framing estándar: [base u32][end u32] justo antes del sentinel BE + payload ROM
	var hdr [8]byte
	binary.LittleEndian.PutUint32(hdr[0:4], uint32(base))
	binary.LittleEndian.PutUint32(hdr[4:8], uint32(base)+uint32(len(data)))
	buf.Write(hdr[:])
	buf.Write(olsSentinelBE)
	buf.Write(data)
}

// ExportarProyectoOLS serializa el proyecto actual (Original + Modificado opcional + mapas Ecu)
// a un contenedor binario .ols v800 limpio y compatible con LeerProyectoOLS / talleres WinOLS.
func ExportarProyectoOLS(proy *ProyectoBinols, imgOrig []byte, imgMod *MemoryImage, ecu *Ecu) ([]byte, OLSExportReport, error) {
	var rep OLSExportReport
	var origBytes, modBytes []byte
	var baseAddr uint64
	projName := "Binols_Project"
	projVer := "1.0"
	vehMeta := ""

	if proy != nil {
		if proy.Name != "" {
			projName = proy.Name
		}
		baseAddr = proy.BaseAddr
		origBytes = proy.OrigBytes
		if proy.Metadata.Vehicle != "" {
			vehMeta = proy.Metadata.Vehicle
		}
		if proy.Metadata.EcuType != "" {
			if vehMeta != "" {
				vehMeta += " · "
			}
			vehMeta += proy.Metadata.EcuType
		}
	}
	if len(imgOrig) > 0 {
		origBytes = imgOrig
	}
	if imgMod != nil && imgMod.TotalBytes() > 0 {
		modBytes = imgMod.ABin()
		if len(imgMod.Segmentos) > 0 && baseAddr == 0 {
			baseAddr = imgMod.Segmentos[0].Inicio
		}
	}
	if len(origBytes) == 0 && len(modBytes) > 0 {
		origBytes = modBytes
	}
	if len(origBytes) == 0 {
		return nil, rep, fmt.Errorf("no hay datos binarios ROM para exportar a .ols")
	}

	var buf bytes.Buffer
	// 1. Cabecera WinOLS File v800 (24 bytes + bloque reservado + nombre/versión)
	var u4 [4]byte
	binary.LittleEndian.PutUint32(u4[:], uint32(len(magicKp)))
	buf.Write(u4[:])
	buf.Write(magicKp)
	buf.WriteByte(0)
	binary.LittleEndian.PutUint32(u4[:], 800) // Schema v800
	buf.Write(u4[:])
	binary.LittleEndian.PutUint32(u4[:], uint32(len(origBytes)))
	buf.Write(u4[:])
	buf.Write(make([]byte, reservadoKp))

	escribirCadenaOLSv800(&buf, projName)
	escribirCadenaOLSv800(&buf, projVer)
	if vehMeta != "" {
		escribirCadenaOLSv800(&buf, vehMeta)
	}

	// 2. Versiones ROM embebidas (Original + Modificada si difiere)
	escribirCadenaOLSv800(&buf, "Original")
	escribirBloqueROMOLS(&buf, baseAddr, origBytes)
	rep.VersionsExported = 1

	if len(modBytes) > 0 && !bytes.Equal(origBytes, modBytes) {
		escribirCadenaOLSv800(&buf, "Version 1")
		escribirBloqueROMOLS(&buf, baseAddr, modBytes)
		rep.VersionsExported = 2
	}

	// 3. Definiciones de mapas en formato estructural Kennfeld v800
	if ecu != nil {
		refImg := imgMod
		if refImg == nil {
			refImg = &MemoryImage{Segmentos: []Segmento{{Inicio: baseAddr, Bytes: origBytes}}}
		}
		for i := range ecu.Caracteristicas {
			c := &ecu.Caracteristicas[i]
			if c.Address == nil {
				rep.MapsSkipped++
				rep.Warnings = append(rep.Warnings, fmt.Sprintf("Mapa '%s' omitido: sin dirección binaria", c.Nombre))
				continue
			}
			if c.Reciprocal {
				rep.Warnings = append(rep.Warnings, fmt.Sprintf("Mapa '%s': conversión recíproca (F/X) aproximada a lineal en .ols", c.Nombre))
			}
			if c.SkipBytes > 0 || c.RowSkipBytes > 0 {
				rep.Warnings = append(rep.Warnings, fmt.Sprintf("Mapa '%s': stride/skip personalizado (%d/%d B) no representable en .ols estándar", c.Nombre, c.SkipBytes, c.RowSkipBytes))
			}
			bpc := c.Format.Tamano()
			if bpc != 1 && bpc != 2 && bpc != 4 {
				rep.MapsSkipped++
				rep.Warnings = append(rep.Warnings, fmt.Sprintf("Mapa '%s' omitido: formato %v (%d B) no soportado en Kennfeld v800", c.Nombre, c.Format, bpc))
				continue
			}

			resolvedAddr := *c.Address
			if off, ok := ecu.ResolverDireccion(refImg, *c.Address); ok {
				resolvedAddr = off
			}
			relAddr := resolvedAddr
			if resolvedAddr >= baseAddr {
				relAddr = resolvedAddr - baseAddr
			}

			rows, cols := 1, 1
			if len(c.Dims) >= 2 {
				rows, cols = c.Dims[0], c.Dims[1]
			} else if len(c.Dims) == 1 {
				cols = c.Dims[0]
			}
			if rows < 1 {
				rows = 1
			}
			if cols < 1 {
				cols = 1
			}

			var dataOrg uint32
			isBig := c.ByteOrder == "MSB_LAST"
			switch bpc {
			case 1:
				if c.Format == FormatSByte {
					dataOrg = 0x80
				} else {
					dataOrg = 0
				}
			case 2:
				if isBig {
					dataOrg = 3
				} else {
					dataOrg = 2
				}
			case 4:
				if c.Format == FormatFloat {
					if isBig {
						dataOrg = 7
					} else {
						dataOrg = 6
					}
				} else {
					if isBig {
						dataOrg = 5
					} else {
						dataOrg = 4
					}
				}
			}

			factor, offset := 1.0, 0.0
			unit := c.Unit
			if cm, ok := ecu.CompuMethods[c.Conversion]; ok {
				if cm.TieneLinear {
					factor = cm.CoeffsLinear[0]
					offset = cm.CoeffsLinear[1]
				}
				if unit == "" && cm.Unit != "" {
					unit = cm.Unit
				}
			}

			// Registro Kennfeld v800 exacto compatible con LeerOLS:
			// [nombre str][kind=1][u1=0][u2=0][dataOrg][bpc][cols u32][rows u32][desc str][unit str][factor f64][offset f64][aStart u32][aEnd u32]
			escribirCadenaOLSv800(&buf, c.Nombre)
			var hdr20 [20]byte
			binary.LittleEndian.PutUint32(hdr20[0:4], 1) // kind
			binary.LittleEndian.PutUint32(hdr20[4:8], 0)
			binary.LittleEndian.PutUint32(hdr20[8:12], 0)
			binary.LittleEndian.PutUint32(hdr20[12:16], dataOrg)
			binary.LittleEndian.PutUint32(hdr20[16:20], uint32(bpc))
			buf.Write(hdr20[:])

			var dims8 [8]byte
			binary.LittleEndian.PutUint32(dims8[0:4], uint32(cols))
			binary.LittleEndian.PutUint32(dims8[4:8], uint32(rows))
			buf.Write(dims8[:])

			desc := c.Descripcion
			if desc == "" {
				desc = c.Nombre
			}
			escribirCadenaOLSv800(&buf, desc)
			escribirCadenaOLSv800(&buf, unit)

			spanBytes := uint32(rows * cols * bpc)
			var flt24 [24]byte
			binary.LittleEndian.PutUint64(flt24[0:8], math.Float64bits(factor))
			binary.LittleEndian.PutUint64(flt24[8:16], math.Float64bits(offset))
			binary.LittleEndian.PutUint32(flt24[16:20], uint32(relAddr))
			binary.LittleEndian.PutUint32(flt24[20:24], uint32(relAddr)+spanBytes)
			buf.Write(flt24[:])

			// Descriptores de ejes X / Y en formato v800/v834:
			// [name str][unit str][factor f64][offset f64][source=1 u32][axisAddr u32][org u32][axisBpc u32]
			writeAxis := func(axAddr *uint64, axName, axUnit string, axFmt ValueFormat) {
				if axAddr == nil {
					return
				}
				aOff := *axAddr
				if rA, ok := ecu.ResolverDireccion(refImg, *axAddr); ok {
					aOff = rA
				}
				if aOff >= baseAddr {
					aOff -= baseAddr
				}
				abpc := axFmt.Tamano()
				if abpc != 1 && abpc != 2 && abpc != 4 {
					abpc = 2
				}
				if axName == "" {
					axName = "axis"
				}
				escribirCadenaOLSv800(&buf, axName)
				escribirCadenaOLSv800(&buf, axUnit)
				var ax32 [32]byte
				binary.LittleEndian.PutUint64(ax32[0:8], math.Float64bits(1.0))
				binary.LittleEndian.PutUint64(ax32[8:16], math.Float64bits(0.0))
				binary.LittleEndian.PutUint32(ax32[16:20], 1) // source = EPROM
				binary.LittleEndian.PutUint32(ax32[20:24], uint32(aOff))
				binary.LittleEndian.PutUint32(ax32[24:28], 0)
				binary.LittleEndian.PutUint32(ax32[28:32], uint32(abpc))
				buf.Write(ax32[:])
			}
			writeAxis(c.AxisXAddr, c.AxisXName, c.AxisXUnit, c.AxisXFormat)
			writeAxis(c.AxisYAddr, c.AxisYName, c.AxisYUnit, c.AxisYFormat)

			rep.MapsExported++
		}
	}

	out := buf.Bytes()
	rep.TotalBytes = len(out)
	return out, rep, nil
}

// GuardarProyectoOLSArchivo escribe el proyecto exportado .ols de forma atómica en disco.
func GuardarProyectoOLSArchivo(ruta string, proy *ProyectoBinols, imgOrig []byte, imgMod *MemoryImage, ecu *Ecu) (OLSExportReport, error) {
	data, rep, err := ExportarProyectoOLS(proy, imgOrig, imgMod, ecu)
	if err != nil {
		return rep, err
	}
	tmp := ruta + ".binols.tmp"
	if err := os.WriteFile(tmp, data, 0644); err != nil {
		return rep, err
	}
	if err := os.Rename(tmp, ruta); err != nil {
		_ = os.Remove(ruta)
		if err2 := os.Rename(tmp, ruta); err2 != nil {
			_ = os.Remove(tmp)
			return rep, err2
		}
	}
	return rep, nil
}
