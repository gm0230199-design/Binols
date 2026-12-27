// Embedded offline Vehicle / Engine / ECU / Gearbox catalog + clean-room geometric
// vector brand emblem specifications for Binols 7.2.2 (zero network calls, zero external files).
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package binols

import (
	"math"
	"sort"
	"strings"
	"sync"
)

// VehicleDBEntry representa una configuración técnica verificada de Marca → Modelo → Motor → ECU → Caja.
type VehicleDBEntry struct {
	Brand      string
	Model      string
	Generation string
	Engine     string
	Fuel       string // "Gasoline" | "Diesel" | "Hybrid"
	PowerHP    int
	PowerKW    int
	EcuFamily  string
	Gearbox    string
}

// EtiquetaCompleta devuelve un resumen legible en una sola línea ("Volkswagen Golf Mk7 2.0 TSI 220 HP — Bosch Simos 18.1").
func (v VehicleDBEntry) EtiquetaCompleta() string {
	var parts []string
	if v.Brand != "" {
		parts = append(parts, v.Brand)
	}
	if v.Model != "" {
		parts = append(parts, v.Model)
	}
	if v.Generation != "" {
		parts = append(parts, v.Generation)
	}
	veh := strings.Join(parts, " ")
	if v.Engine != "" {
		veh += " · " + v.Engine
	}
	if v.PowerHP > 0 {
		veh += " (" + itoaFast(v.PowerHP) + " HP)"
	}
	if v.EcuFamily != "" {
		veh += " — " + v.EcuFamily
	}
	return veh
}

// BrandEmblemSpec define la geometría vectorial limpia (clean-room, sin bitmaps con marca registrada)
// para dibujar escudos/emblemas de marca nítidos a cualquier DPI en el Dashboard y selectores.
type BrandEmblemSpec struct {
	Brand    string
	Monogram string // 1..3 caracteres (ej. "VW", "BMW", "MB", "POR", "AUD")
	Shape    string // "rings" | "roundel" | "shield" | "star" | "diamond" | "oval" | "hex"
	PrimaryR uint8
	PrimaryG uint8
	PrimaryB uint8
	AccentR  uint8
	AccentG  uint8
	AccentB  uint8
}

func itoaFast(v int) string {
	if v == 0 {
		return "0"
	}
	neg := v < 0
	if neg {
		v = -v
	}
	var buf [16]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}

type brandFamilySeed struct {
	brand   string
	emblem  BrandEmblemSpec
	models  [][2]string // {Model, Generation}
	engines []struct {
		name    string
		fuel    string
		hp      int
		ecu     string
		gearbox string
	}
}

var (
	vehDBOnce    sync.Once
	vehDBCatalog []VehicleDBEntry
	vehDBBrands  []string
	vehDBEmblems map[string]BrandEmblemSpec
)

func initVehicleDB() {
	vehDBOnce.Do(func() {
		vehDBEmblems = make(map[string]BrandEmblemSpec, 40)
		seeds := []brandFamilySeed{
			{
				brand:  "Volkswagen",
				emblem: BrandEmblemSpec{"Volkswagen", "VW", "roundel", 0x1D, 0x4E, 0xD8, 0x93, 0xC5, 0xFD},
				models: [][2]string{
					{"Golf", "Mk4"}, {"Golf", "Mk5"}, {"Golf", "Mk6"}, {"Golf", "Mk7 / Mk7.5"}, {"Golf", "Mk8"},
					{"Passat", "B6 / B7"}, {"Passat", "B8"}, {"Polo", "6R / 6C"}, {"Polo", "AW"},
					{"Tiguan", "5N / AD1"}, {"Scirocco", "Mk3"}, {"Bora / Jetta", "Mk4 / Mk6"},
					{"Touareg", "7P / CR"}, {"Transporter", "T5 / T6"}, {"Amarok", "2H"},
				},
				engines: []struct {
					name, fuel string
					hp         int
					ecu, gearbox string
				}{
					{"1.8T 20V", "Gasoline", 150, "Bosch ME7.5", "5MT / 6MT"},
					{"1.8T 20V AUQ", "Gasoline", 180, "Bosch ME7.5", "6MT"},
					{"2.0 TFSI EA113", "Gasoline", 200, "Bosch MED9.1", "6MT / DSG DQ250"},
					{"2.0 TSI EA888 Gen2", "Gasoline", 211, "Bosch MED17.5", "6MT / DSG DQ250"},
					{"2.0 TSI EA888 Gen3", "Gasoline", 220, "Continental Simos 18.1", "6MT / DSG DQ250"},
					{"2.0 TSI R EA888 Gen3", "Gasoline", 300, "Continental Simos 18.1", "DSG DQ250 / DQ381"},
					{"2.0 TSI EA888 Evo4", "Gasoline", 245, "Continental Simos 19.6", "DSG DQ381"},
					{"1.4 TSI Twincharger / ACT", "Gasoline", 150, "Bosch MED17.5.5 / MED17.5.25", "6MT / DSG DQ200"},
					{"1.9 TDI PD", "Diesel", 130, "Bosch EDC15P+", "6MT"},
					{"1.9 TDI", "Diesel", 105, "Bosch EDC16U34", "5MT / DSG DQ250"},
					{"1.6 TDI CR", "Diesel", 105, "Continental PCR2.1", "5MT / DSG DQ200"},
					{"2.0 TDI CR", "Diesel", 140, "Bosch EDC17CP14 / EDC17C46", "6MT / DSG DQ250"},
					{"2.0 TDI EA288", "Diesel", 150, "Bosch EDC17C64 / EDC17C74", "6MT / DSG DQ250 / DQ381"},
					{"2.0 TDI Evo", "Diesel", 200, "Bosch MD1CS004", "DSG DQ381"},
					{"3.0 V6 TDI", "Diesel", 245, "Bosch EDC17CP44 / MD1CP004", "Aisin 8AT / ZF 8HP"},
				},
			},
			{
				brand:  "Audi",
				emblem: BrandEmblemSpec{"Audi", "OOOO", "rings", 0xDC, 0x26, 0x26, 0xE2, 0xE8, 0xF0},
				models: [][2]string{
					{"A3 / S3 / RS3", "8L / 8P"}, {"A3 / S3 / RS3", "8V / 8Y"},
					{"A4 / S4 / RS4", "B7 / B8"}, {"A4 / S4 / RS4", "B9"},
					{"A5 / S5 / RS5", "8T / F5"}, {"A6 / S6 / RS6", "C6 / C7 / C8"},
					{"Q3 / RSQ3", "8U / F3"}, {"Q5 / SQ5", "8R / FY"}, {"Q7 / SQ7", "4L / 4M"}, {"TT / TTS / TTRS", "8J / 8S"},
				},
				engines: []struct {
					name, fuel string
					hp         int
					ecu, gearbox string
				}{
					{"1.8T 20V BAM", "Gasoline", 225, "Bosch ME7.5", "6MT"},
					{"2.0 TFSI", "Gasoline", 211, "Bosch MED17.1", "S-Tronic DL501 / 6MT"},
					{"2.0 TFSI Gen3", "Gasoline", 252, "Continental Simos 18.1 / Bosch MG1CS002", "S-Tronic DL382"},
					{"2.5 TFSI 5-Cyl DAZA/DNWA", "Gasoline", 400, "Bosch MED17.1.62 / MG1CS163", "S-Tronic DQ500"},
					{"3.0 TFSI V6 Supercharged", "Gasoline", 333, "Continental Simos 8.5 / 16", "S-Tronic DL501"},
					{"2.9 / 3.0 TFSI V6 Turbo", "Gasoline", 354, "Bosch MG1CS002", "ZF 8HP55"},
					{"4.0 TFSI V8 Biturbo", "Gasoline", 600, "Bosch MED17.1.1 / MG1CS008", "ZF 8HP90"},
					{"2.0 TDI Ultra", "Diesel", 190, "Bosch EDC17C74 / MD1CS004", "S-Tronic DL382"},
					{"3.0 V6 TDI Biturbo", "Diesel", 313, "Bosch EDC17CP44 / MD1CP004", "ZF 8HP"},
				},
			},
			{
				brand:  "BMW",
				emblem: BrandEmblemSpec{"BMW", "BMW", "roundel", 0x02, 0x84, 0xC7, 0xF8, 0xFA, 0xFC},
				models: [][2]string{
					{"1 Series", "E87 / F20 / F40"}, {"2 Series / M2", "F22 / F87 / G87"},
					{"3 Series / M3", "E46 / E90"}, {"3 Series / M3", "F30 / F80"}, {"3 Series / M3", "G20 / G80"},
					{"4 Series / M4", "F32 / F82 / G82"}, {"5 Series / M5", "E60 / F10 / G30"},
					{"X3 / X4", "F25 / G01"}, {"X5 / X6", "E70 / F15 / G05"},
				},
				engines: []struct {
					name, fuel string
					hp         int
					ecu, gearbox string
				}{
					{"N54B30 3.0 Twin-Turbo", "Gasoline", 306, "Continental MSD80 / MSD81", "6MT / ZF 6HP"},
					{"N55B30 3.0 TwinPower", "Gasoline", 306, "Bosch MEVD17.2 / MEVD17.2.G", "ZF 8HP45"},
					{"S55B30 3.0 M Twin-Turbo", "Gasoline", 431, "Bosch MEVD17.2.G", "Getrag M-DCT 7"},
					{"B48B20 2.0 TwinPower", "Gasoline", 258, "Bosch MG1CS003 / MG1CS201", "ZF 8HP50"},
					{"B58B30 3.0 TwinPower", "Gasoline", 340, "Bosch MG1CS003 / MG1CS024", "ZF 8HP50 / 8HP51"},
					{"S58B30 3.0 M Twin-Turbo", "Gasoline", 510, "Bosch MG1CS024", "ZF 8HP76"},
					{"S63B44 4.4 V8 Biturbo", "Gasoline", 600, "Bosch MEVD17.2.H / MG1CS003", "ZF 8HP75"},
					{"M57D30 3.0d", "Diesel", 231, "Bosch EDC16C35 / EDC16CP35", "ZF 6HP26"},
					{"N47D20 2.0d", "Diesel", 184, "Bosch EDC17C06 / EDC17C50", "6MT / ZF 8HP45"},
					{"N57D30 3.0d", "Diesel", 258, "Bosch EDC17CP09 / EDC17C56", "ZF 8HP70"},
					{"B47D20 / B57D30", "Diesel", 265, "Bosch MD1CP002 / MD1CS001", "ZF 8HP50 / 8HP70"},
				},
			},
			{
				brand:  "Mercedes-Benz",
				emblem: BrandEmblemSpec{"Mercedes-Benz", "MB", "star", 0x33, 0x41, 0x55, 0xE2, 0xE8, 0xF0},
				models: [][2]string{
					{"A-Class / AMG A45", "W176 / W177"}, {"C-Class / C63", "W204 / W205 / W206"},
					{"E-Class / E63", "W212 / W213"}, {"S-Class", "W221 / W222 / W223"},
					{"GLC / GLE", "X253 / W166 / V167"}, {"Sprinter / Vito", "W906 / W907 / W447"},
				},
				engines: []struct {
					name, fuel string
					hp         int
					ecu, gearbox string
				}{
					{"M270 / M274 2.0 Turbo", "Gasoline", 211, "Bosch MED17.7.2", "7G-Tronic / 9G-Tronic"},
					{"M133 / M139 2.0 AMG", "Gasoline", 381, "Bosch MED17.7.2 / MG1CP002", "AMG Speedshift DCT"},
					{"M276 3.0 V6 Biturbo", "Gasoline", 367, "Bosch MED17.7.3.1", "9G-Tronic"},
					{"M177 / M178 4.0 V8 Biturbo", "Gasoline", 510, "Bosch MED17.7.5 / CPC_NG", "AMG Speedshift MCT 9G"},
					{"OM646 2.2 CDI", "Diesel", 150, "Bosch EDC16C31 / Delphi DCM3.2", "5G-Tronic / 6MT"},
					{"OM651 2.1 CDI", "Diesel", 170, "Delphi CRD2 / CRD3 / Bosch EDC17CP57", "7G-Tronic"},
					{"OM642 3.0 V6 CDI", "Diesel", 258, "Bosch EDC17CP10 / EDC17CP46", "7G-Tronic / 9G-Tronic"},
					{"OM654 2.0d / OM656 3.0d", "Diesel", 194, "Bosch MD1CP001 / MD1CS006", "9G-Tronic"},
				},
			},
			{
				brand:  "Porsche",
				emblem: BrandEmblemSpec{"Porsche", "POR", "shield", 0xB4, 0x53, 0x09, 0xFB, 0xBF, 0x24},
				models: [][2]string{
					{"911 Carrera / Turbo", "997 / 991"}, {"911 Carrera / Turbo", "992"},
					{"718 Cayman / Boxster", "981 / 982"}, {"Cayenne", "958 / 9YA"},
					{"Macan", "95B"}, {"Panamera", "970 / 971"},
				},
				engines: []struct {
					name, fuel string
					hp         int
					ecu, gearbox string
				}{
					{"3.0 Flat-6 Twin-Turbo", "Gasoline", 450, "Continental SDI21.x / Bosch MG1CP007", "PDK 8DT"},
					{"3.8 Flat-6 Turbo S", "Gasoline", 580, "Continental SDI9 / SDI21", "PDK 7DT75"},
					{"2.0 / 2.5 Flat-4 Turbo", "Gasoline", 350, "Continental SDI21.2", "PDK / 6MT"},
					{"2.9 / 4.0 V6/V8 Biturbo", "Gasoline", 550, "Bosch MG1CS002 / MG1CS008", "PDK 8DT / ZF 8HP"},
					{"3.0 V6 TDI", "Diesel", 262, "Bosch EDC17CP44", "Aisin 8AT"},
					{"Continental BCM Body Module", "Gasoline", 0, "Continental Porsche BCM DFlash 16KB", "Body / Immobilizer"},
				},
			},
			{
				brand:  "SEAT / Cupra",
				emblem: BrandEmblemSpec{"SEAT / Cupra", "CUP", "diamond", 0xB4, 0x53, 0x09, 0xF5, 0x9E, 0x0B},
				models: [][2]string{
					{"Leon / Leon Cupra", "1M / 1P / 5F / KL"}, {"Ibiza", "6L / 6J / KJ"},
					{"Formentor", "KM"}, {"Ateca", "KH"},
				},
				engines: []struct {
					name, fuel string
					hp         int
					ecu, gearbox string
				}{
					{"1.8T 20V Cupra R", "Gasoline", 225, "Bosch ME7.5", "6MT"},
					{"2.0 TSI Cupra 290/300", "Gasoline", 300, "Continental Simos 18.1", "DSG DQ250 / DQ381"},
					{"2.0 TSI Evo4 VZ", "Gasoline", 310, "Continental Simos 19.6", "DSG DQ381"},
					{"1.9 TDI Cupra", "Diesel", 160, "Bosch EDC15P+", "6MT"},
					{"2.0 TDI CR", "Diesel", 184, "Bosch EDC17C64 / EDC17C74", "6MT / DSG DQ250"},
				},
			},
			{
				brand:  "Skoda",
				emblem: BrandEmblemSpec{"Skoda", "SKO", "roundel", 0x15, 0x80, 0x3D, 0x86, 0xEF, 0xAC},
				models: [][2]string{
					{"Octavia / Octavia RS", "1U / 1Z / 5E / NX"}, {"Superb", "3T / 3V"},
					{"Fabia", "6Y / NJ"}, {"Kodiaq", "NS"},
				},
				engines: []struct {
					name, fuel string
					hp         int
					ecu, gearbox string
				}{
					{"1.8T 20V RS", "Gasoline", 180, "Bosch ME7.5", "5MT"},
					{"2.0 TSI RS", "Gasoline", 245, "Continental Simos 18.1 / 19.3", "6MT / DSG DQ381"},
					{"1.6 TDI CR", "Diesel", 105, "Continental PCR2.1", "5MT / DSG DQ200"},
					{"2.0 TDI RS", "Diesel", 184, "Bosch EDC17C64 / MD1CS004", "DSG DQ250 / DQ381"},
				},
			},
			{
				brand:  "Ford",
				emblem: BrandEmblemSpec{"Ford", "FRD", "oval", 0x1E, 0x40, 0xAF, 0xBF, 0xDB, 0xFE},
				models: [][2]string{
					{"Focus ST / RS", "Mk2 / Mk3 / Mk4"}, {"Fiesta ST", "Mk7 / Mk8"},
					{"Mustang GT / EcoBoost", "S550 / S650"}, {"Ranger / Transit", "T6 / V363"},
				},
				engines: []struct {
					name, fuel string
					hp         int
					ecu, gearbox string
				}{
					{"1.6 / 1.5 EcoBoost ST", "Gasoline", 182, "Bosch MED17.0.1 / MG1CS016", "6MT"},
					{"2.0 / 2.3 EcoBoost ST/RS", "Gasoline", 350, "Bosch MED17.0 / MG1CS017", "6MT / 8AT"},
					{"5.0 V8 Coyote", "Gasoline", 460, "Bosch MEDG17.0 / MG1CS019", "6MT / 10R80"},
					{"2.0 / 2.2 / 3.2 TDCi", "Diesel", 200, "Continental SID208 / SID209 / Bosch MD1CS005", "6MT / 10R80"},
				},
			},
			{
				brand:  "Renault / Alpine",
				emblem: BrandEmblemSpec{"Renault / Alpine", "REN", "diamond", 0xCA, 0x8A, 0x04, 0xFE, 0xF0, 0x8A},
				models: [][2]string{
					{"Megane RS", "Mk3 / Mk4"}, {"Clio RS / dCi", "Mk3 / Mk4 / Mk5"},
					{"Alpine A110", "1.8T"}, {"Master / Trafic", "X62 / X82"},
				},
				engines: []struct {
					name, fuel string
					hp         int
					ecu, gearbox string
				}{
					{"2.0T F4Rt RS", "Gasoline", 275, "Continental EMS3110", "6MT"},
					{"1.8T M5Pt RS / A110", "Gasoline", 300, "Hitachi BED501 / Continental EMS3160", "EDC 6/7"},
					{"1.5 dCi K9K", "Diesel", 110, "Continental SID305 / SID307 / SID310", "6MT / EDC"},
					{"2.0 / 2.3 dCi M9T", "Diesel", 170, "Bosch EDC17C42 / EDC17C84 / MD1CS006", "6MT"},
				},
			},
			{
				brand:  "Peugeot / Citroën / DS",
				emblem: BrandEmblemSpec{"Peugeot / Citroën / DS", "PSA", "shield", 0x1E, 0x3A, 0x8A, 0x93, 0xC5, 0xFD},
				models: [][2]string{
					{"208 / 308 GTi & BlueHDi", "T9 / P21"}, {"3008 / 5008", "P84"},
					{"Partner / Berlingo / Boxer", "B9 / K9"},
				},
				engines: []struct {
					name, fuel string
					hp         int
					ecu, gearbox string
				}{
					{"1.6 THP EP6", "Gasoline", 270, "Bosch MED17.4.2 / MED17.4.4", "6MT / EAT8"},
					{"1.2 PureTech EB2", "Gasoline", 130, "Valeo VD46 / VD56 / Bosch MG1CS042", "6MT / EAT8"},
					{"1.6 HDi / BlueHDi", "Diesel", 120, "Bosch EDC16C34 / EDC17C10 / EDC17C60", "5MT / 6MT"},
					{"1.5 BlueHDi DV5", "Diesel", 130, "Bosch MD1CS003", "6MT / EAT8"},
					{"2.0 BlueHDi DW10", "Diesel", 180, "Delphi DCM6.2A / DCM7.1A", "EAT8"},
				},
			},
			{
				brand:  "Fiat / Alfa Romeo / Abarth",
				emblem: BrandEmblemSpec{"Fiat / Alfa Romeo / Abarth", "ALF", "shield", 0x99, 0x1B, 0x1B, 0xFC, 0xA5, 0xA5},
				models: [][2]string{
					{"Giulia / Stelvio", "952 / 949"}, {"Abarth 500 / 595", "312"},
					{"Giulietta / 159", "940 / 939"}, {"Ducato", "X250 / X290"},
				},
				engines: []struct {
					name, fuel string
					hp         int
					ecu, gearbox string
				}{
					{"1.4 T-Jet / MultiAir", "Gasoline", 180, "Bosch ME7.9.10 / Marelli 8GMF / 8GMK", "5MT / MTA"},
					{"2.0 Turbo GME", "Gasoline", 280, "Marelli MM10JA", "ZF 8HP50"},
					{"2.9 V6 Biturbo Quadrifoglio", "Gasoline", 510, "Bosch MED17.3.5", "ZF 8HP75"},
					{"1.3 / 1.6 / 2.2 / 2.3 MultiJet", "Diesel", 180, "Marelli MJD 6F3 / 8F3 / 9DF / Bosch EDC17C69", "6MT / ZF 8HP / 9AT"},
				},
			},
			{
				brand:  "Toyota / Lexus",
				emblem: BrandEmblemSpec{"Toyota / Lexus", "TOY", "oval", 0xB9, 0x1C, 0x1C, 0xF8, 0xFA, 0xFC},
				models: [][2]string{
					{"GR Yaris / GR Corolla", "GXPA16"}, {"GR Supra", "A90"},
					{"Hilux / Land Cruiser", "GUN125 / J150 / J300"},
				},
				engines: []struct {
					name, fuel string
					hp         int
					ecu, gearbox string
				}{
					{"1.6T G16E-GTS", "Gasoline", 261, "Denso Gen3 R7F701202", "6MT / 8AT"},
					{"3.0T B58 Supra", "Gasoline", 387, "Bosch MG1CS024", "ZF 8HP51"},
					{"2.8 D-4D 1GD-FTV", "Diesel", 204, "Denso R7F701202 / Gen2", "6MT / 6AT"},
				},
			},
			{
				brand:  "Hyundai / Kia",
				emblem: BrandEmblemSpec{"Hyundai / Kia", "H-K", "oval", 0x03, 0x69, 0xA1, 0x7D, 0xD3, 0xFC},
				models: [][2]string{
					{"i30 N / i20 N", "PD / BC3"}, {"Tucson / Sportage", "TL / NX4"},
					{"Stinger GT", "CK"},
				},
				engines: []struct {
					name, fuel string
					hp         int
					ecu, gearbox string
				}{
					{"2.0 T-GDI N", "Gasoline", 280, "Continental SIM2K-250 / SIM2K-260", "6MT / 8DCT"},
					{"3.3 V6 T-GDI", "Gasoline", 370, "Continental SIM2K-260", "8AT"},
					{"1.6 / 2.0 / 2.2 CRDi", "Diesel", 200, "Bosch EDC17C57 / MD1CS012", "6MT / 8DCT"},
				},
			},
			{
				brand:  "Honda",
				emblem: BrandEmblemSpec{"Honda", "H", "hex", 0xB9, 0x1C, 0x1C, 0xE2, 0xE8, 0xF0},
				models: [][2]string{{"Civic Type R", "FK2 / FK8 / FL5"}, {"Civic 1.5T / Accord", "FC / CV"}},
				engines: []struct {
					name, fuel string
					hp         int
					ecu, gearbox string
				}{
					{"2.0 VTEC Turbo K20C1", "Gasoline", 320, "Bosch MED17.9.3 / MG1CS015", "6MT"},
					{"1.5 VTEC Turbo L15B7", "Gasoline", 182, "Keihin / Bosch MED17.9.3", "6MT / CVT"},
				},
			},
			{
				brand:  "Nissan",
				emblem: BrandEmblemSpec{"Nissan", "NIS", "roundel", 0x47, 0x55, 0x69, 0xF8, 0x71, 0x71},
				models: [][2]string{{"GT-R", "R35"}, {"370Z / 400Z", "Z34 / RZ34"}, {"Navara / Qashqai", "D23 / J11"}},
				engines: []struct {
					name, fuel string
					hp         int
					ecu, gearbox string
				}{
					{"3.8 V6 Twin-Turbo VR38DETT", "Gasoline", 570, "Hitachi SH7058 / SH7059", "BorgWarner GR6 DCT"},
					{"3.0 V6 Twin-Turbo VR30DDTT", "Gasoline", 400, "Hitachi BED43x", "6MT / 9AT"},
					{"2.3 dCi YS23", "Diesel", 190, "Continental SID309 / SID310", "6MT / 7AT"},
				},
			},
			{
				brand:  "Subaru",
				emblem: BrandEmblemSpec{"Subaru", "SUB", "oval", 0x1D, 0x4E, 0xD8, 0xFA, 0xCC, 0x15},
				models: [][2]string{{"WRX / WRX STI", "GD / GR / VA / VB"}, {"BRZ", "ZC6 / ZD8"}},
				engines: []struct {
					name, fuel string
					hp         int
					ecu, gearbox string
				}{
					{"2.5T Boxer EJ257", "Gasoline", 305, "Denso SH7058", "6MT"},
					{"2.0T / 2.4T FA20F / FA24F", "Gasoline", 275, "Hitachi / Denso Direct Injection", "6MT / SPT"},
				},
			},
			{
				brand:  "Mitsubishi",
				emblem: BrandEmblemSpec{"Mitsubishi", "MIT", "diamond", 0xDC, 0x26, 0x26, 0xF8, 0xFA, 0xFC},
				models: [][2]string{{"Lancer Evolution", "Evo IX / Evo X"}, {"L200 / Triton", "KJ / KK"}},
				engines: []struct {
					name, fuel string
					hp         int
					ecu, gearbox string
				}{
					{"2.0T 4B11T", "Gasoline", 295, "Melco MH8106F", "5MT / Twin-Clutch SST"},
					{"2.4 DI-D 4N15", "Diesel", 181, "Denso 4N15", "6MT / 6AT"},
				},
			},
			{
				brand:  "Mazda",
				emblem: BrandEmblemSpec{"Mazda", "MAZ", "oval", 0x7F, 0x1D, 0x1D, 0xE2, 0xE8, 0xF0},
				models: [][2]string{{"MX-5", "NC / ND"}, {"Mazda3 / CX-5", "BM / BP / KF"}},
				engines: []struct {
					name, fuel string
					hp         int
					ecu, gearbox string
				}{
					{"2.0 Skyactiv-G", "Gasoline", 184, "Denso / Mitsubishi Skyactiv", "6MT / 6AT"},
					{"2.2 Skyactiv-D", "Diesel", 175, "Denso SH1", "6MT / 6AT"},
				},
			},
			{
				brand:  "Volvo",
				emblem: BrandEmblemSpec{"Volvo", "VOL", "roundel", 0x1E, 0x3A, 0x8A, 0xCBD5 >> 8, 0xE1, 0xF8},
				models: [][2]string{{"S60 / V60 / XC60", "SPA"}, {"XC90", "SPA"}},
				engines: []struct {
					name, fuel string
					hp         int
					ecu, gearbox string
				}{
					{"2.0 T5 / T6 / T8 Drive-E", "Gasoline", 310, "Denso VEA / Bosch MG1CS080", "Aisin TG-81SC 8AT"},
					{"2.0 D4 / D5 Drive-E", "Diesel", 235, "Denso VEA Diesel", "Aisin 8AT"},
				},
			},
			{
				brand:  "Jaguar / Land Rover",
				emblem: BrandEmblemSpec{"Jaguar / Land Rover", "JLR", "oval", 0x06, 0x5F, 0x46, 0xA7, 0xF3, 0xD0},
				models: [][2]string{{"Range Rover / Sport", "L405 / L494 / L460"}, {"Defender", "L663"}, {"F-Type", "X152"}},
				engines: []struct {
					name, fuel string
					hp         int
					ecu, gearbox string
				}{
					{"5.0 V8 Supercharged AJ133", "Gasoline", 575, "Bosch MED17.8.31 / MED17.8.32", "ZF 8HP70"},
					{"3.0 SDV6 / Ingenium D300", "Diesel", 300, "Bosch EDC17CP55 / MEDC17.9 / MD1CP007", "ZF 8HP70"},
				},
			},
			{
				brand:  "Opel / Vauxhall",
				emblem: BrandEmblemSpec{"Opel / Vauxhall", "OPL", "roundel", 0xCA, 0x8A, 0x04, 0xF8, 0xFA, 0xFC},
				models: [][2]string{{"Astra / OPC", "H / J / K"}, {"Insignia", "A / B"}},
				engines: []struct {
					name, fuel string
					hp         int
					ecu, gearbox string
				}{
					{"2.0T OPC", "Gasoline", 280, "ACDelco E39 / Bosch ME7.6.2", "6MT"},
					{"2.0 CDTI", "Diesel", 170, "Bosch EDC17C59 / Delco E98", "6MT / 8AT"},
				},
			},
			{
				brand:  "Chevrolet / GM",
				emblem: BrandEmblemSpec{"Chevrolet / GM", "GM", "hex", 0xB4, 0x53, 0x09, 0xFD, 0xE0, 0x47},
				models: [][2]string{{"Corvette / Camaro", "C7 / Gen6"}, {"Silverado Duramax", "GMT"}},
				engines: []struct {
					name, fuel string
					hp         int
					ecu, gearbox string
				}{
					{"6.2 V8 LT1 / LT4", "Gasoline", 650, "ACDelco E92", "Tremec TR-6070 / 10L90"},
					{"6.6 V8 Duramax L5P", "Diesel", 445, "ACDelco E41", "Allison 10AT"},
				},
			},
			{
				brand:  "Dodge / Jeep / RAM",
				emblem: BrandEmblemSpec{"Dodge / Jeep / RAM", "SRT", "shield", 0x99, 0x1B, 0x1B, 0xF8, 0xFA, 0xFC},
				models: [][2]string{{"Challenger / Charger", "LA / LD"}, {"Grand Cherokee / RAM 1500", "WK2 / DT"}},
				engines: []struct {
					name, fuel string
					hp         int
					ecu, gearbox string
				}{
					{"6.4 / 6.2 V8 HEMI Hellcat", "Gasoline", 717, "Continental GPEC2A / GPEC5", "TorqueFlite 8HP90"},
					{"3.0 V6 EcoDiesel", "Diesel", 260, "Bosch EDC17C79", "ZF 8HP70"},
				},
			},
			{
				brand:  "Ferrari / Maserati / Lamborghini",
				emblem: BrandEmblemSpec{"Ferrari / Maserati / Lamborghini", "ITA", "shield", 0xDC, 0x26, 0x26, 0xFA, 0xCC, 0x15},
				models: [][2]string{{"488 / F8", "3.9 V8"}, {"Huracán / R8", "5.2 V10"}, {"Urus", "4.0 V8"}},
				engines: []struct {
					name, fuel string
					hp         int
					ecu, gearbox string
				}{
					{"3.9 V8 Twin-Turbo F154", "Gasoline", 720, "Bosch MED17.3.5", "Getrag 7DCL750"},
					{"5.2 V10 Naturally Aspirated", "Gasoline", 640, "Bosch MED17.1.1 (Dual Master/Slave)", "LDF 7-DCT"},
					{"4.0 V8 Biturbo Urus", "Gasoline", 650, "Bosch MG1CS008", "ZF 8HP90"},
				},
			},
			{
				brand:  "McLaren / Aston Martin",
				emblem: BrandEmblemSpec{"McLaren / Aston Martin", "MCL", "hex", 0xEA, 0x58, 0x0C, 0xFD, 0xBA, 0x74},
				models: [][2]string{{"570S / 720S", "M838T / M840T"}, {"Vantage / DB11", "4.0 V8"}},
				engines: []struct {
					name, fuel string
					hp         int
					ecu, gearbox string
				}{
					{"3.8 / 4.0 V8 Twin-Turbo", "Gasoline", 720, "Bosch ME17.8.3 / MED17.7.5", "Graziano 7-SSG / ZF 8HP"},
				},
			},
			{
				brand:  "Scania / MAN / Iveco / DAF",
				emblem: BrandEmblemSpec{"Scania / MAN / Iveco / DAF", "HDV", "hex", 0x0F, 0x76, 0x6E, 0x99, 0xF6, 0xE4},
				models: [][2]string{{"R / S Series", "Euro 6"}, {"TGX", "D26 / D38"}, {"Stralis / Daily", "F1C / Cursor"}, {"XF", "MX-13"}},
				engines: []struct {
					name, fuel string
					hp         int
					ecu, gearbox string
				}{
					{"13L / 16L Heavy Duty Euro 6", "Diesel", 500, "Continental EMS S8 / Bosch EDC17CV41 / MD1CE100", "Opticruise / ZF TraXon"},
					{"3.0 F1C Daily", "Diesel", 180, "Bosch EDC17CP52 / MD1CS069", "6MT / Hi-Matic 8AT"},
				},
			},
		}

		seeds = append(seeds, extendedVehicleSeeds()...)

		brandSeen := make(map[string]bool, 48)
		for _, s := range seeds {
			bLow := strings.ToLower(s.brand)
			if !brandSeen[bLow] {
				brandSeen[bLow] = true
				vehDBBrands = append(vehDBBrands, s.brand)
			}
			vehDBEmblems[bLow] = s.emblem
			for _, m := range s.models {
				for _, e := range s.engines {
					kw := int(math.Round(float64(e.hp) * 0.7355))
					vehDBCatalog = append(vehDBCatalog, VehicleDBEntry{
						Brand:      s.brand,
						Model:      m[0],
						Generation: m[1],
						Engine:     e.name,
						Fuel:       e.fuel,
						PowerHP:    e.hp,
						PowerKW:    kw,
						EcuFamily:  e.ecu,
						Gearbox:    e.gearbox,
					})
				}
			}
		}
		sort.Strings(vehDBBrands)
	})
}

// TotalVehiculosDB devuelve el número total de combinaciones verificadas en el catálogo embebido.
func TotalVehiculosDB() int {
	initVehicleDB()
	return len(vehDBCatalog)
}

// ListarMarcasVehiculoDB devuelve todas las marcas disponibles ordenadas alfabéticamente.
func ListarMarcasVehiculoDB() []string {
	initVehicleDB()
	out := make([]string, len(vehDBBrands))
	copy(out, vehDBBrands)
	return out
}

// ListarModelosVehiculoDB devuelve los modelos/generaciones únicos de una marca.
func ListarModelosVehiculoDB(brand string) []string {
	initVehicleDB()
	bLow := strings.ToLower(strings.TrimSpace(brand))
	seen := make(map[string]bool)
	var out []string
	for _, e := range vehDBCatalog {
		if bLow != "" && strings.ToLower(e.Brand) != bLow {
			continue
		}
		lbl := e.Model
		if e.Generation != "" {
			lbl += " (" + e.Generation + ")"
		}
		if !seen[lbl] {
			seen[lbl] = true
			out = append(out, lbl)
		}
	}
	return out
}

// NormalizarFiltroDifuso elimina separadores ('_', '-', '.', '/', espacios) y pasa a minúsculas
// para búsqueda difusa instantánea en la Paleta de Comandos y en el Catálogo de Vehículos.
func NormalizarFiltroDifuso(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range strings.ToLower(s) {
		switch r {
		case ' ', '\t', '_', '-', '.', '/', '·', '(', ')', '[', ']', ':':
			continue
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// PuntajeCoincidenciaDifusa evalúa coincidencia difusa sin separadores entre query y target.
// Devuelve >0 si coincide (mayor = mejor coincidencia: prefijo > subcadena > subsecuencia) o 0 si no coincide.
func PuntajeCoincidenciaDifusa(query, target string) int {
	q := NormalizarFiltroDifuso(query)
	if q == "" {
		return 1
	}
	t := NormalizarFiltroDifuso(target)
	if t == "" {
		return 0
	}
	if t == q {
		return 1000
	}
	if strings.HasPrefix(t, q) {
		return 850 - minIntFast(200, len(t)-len(q))
	}
	if idx := strings.Index(t, q); idx >= 0 {
		return 650 - minIntFast(250, idx*4)
	}
	// Subsecuencia ordenada de runas
	qr := []rune(q)
	tr := []rune(t)
	qi := 0
	gaps := 0
	lastMatch := -1
	for ti := 0; ti < len(tr) && qi < len(qr); ti++ {
		if tr[ti] == qr[qi] {
			if lastMatch >= 0 {
				gaps += ti - lastMatch - 1
			}
			lastMatch = ti
			qi++
		}
	}
	if qi < len(qr) {
		return 0
	}
	score := 350 - minIntFast(280, gaps*5)
	if score < 10 {
		score = 10
	}
	return score
}

func minIntFast(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// BuscarVehiculosDB filtra el catálogo embebido por marca opcional y consulta libre difusa.
func BuscarVehiculosDB(brandFilter, query string, limit int) []VehicleDBEntry {
	initVehicleDB()
	if limit <= 0 {
		limit = 80
	}
	bLow := strings.ToLower(strings.TrimSpace(brandFilter))
	tokens := strings.Fields(strings.TrimSpace(query))

	type scored struct {
		entry VehicleDBEntry
		score int
	}
	var matches []scored
	for _, e := range vehDBCatalog {
		if bLow != "" && strings.ToLower(e.Brand) != bLow {
			continue
		}
		if len(tokens) == 0 {
			matches = append(matches, scored{entry: e, score: 1})
			if len(matches) >= limit {
				break
			}
			continue
		}
		haystack := e.Brand + " " + e.Model + " " + e.Generation + " " + e.Engine + " " + e.EcuFamily + " " + e.Gearbox + " " + itoaFast(e.PowerHP) + "hp"
		totalSc := 0
		okAll := true
		for _, tk := range tokens {
			sc := PuntajeCoincidenciaDifusa(tk, haystack)
			if sc <= 0 {
				okAll = false
				break
			}
			totalSc += sc
		}
		if okAll {
			matches = append(matches, scored{entry: e, score: totalSc})
		}
	}
	if len(tokens) > 0 {
		sort.SliceStable(matches, func(i, j int) bool {
			return matches[i].score > matches[j].score
		})
	}
	if len(matches) > limit {
		matches = matches[:limit]
	}
	out := make([]VehicleDBEntry, len(matches))
	for i, m := range matches {
		out[i] = m.entry
	}
	return out
}

// ObtenerEmblemaMarca devuelve la especificación geométrica vectorial para una marca o texto de vehículo.
func ObtenerEmblemaMarca(brandOrVehicle string) BrandEmblemSpec {
	initVehicleDB()
	s := strings.ToLower(strings.TrimSpace(brandOrVehicle))
	if s != "" {
		if em, ok := vehDBEmblems[s]; ok {
			return em
		}
		for k, em := range vehDBEmblems {
			if strings.Contains(s, k) || strings.Contains(k, s) {
				return em
			}
		}
		// Alias rápidos por prefijo/modelo común en nombres de archivo (.bin/.bproj)
		aliasMap := [][2]string{
			{"vw", "volkswagen"}, {"golf", "volkswagen"}, {"passat", "volkswagen"}, {"bora", "volkswagen"}, {"jetta", "volkswagen"}, {"tiguan", "volkswagen"}, {"polo", "volkswagen"},
			{"audi", "audi"}, {"rs3", "audi"}, {"rs4", "audi"}, {"rs6", "audi"}, {"tfsi", "audi"},
			{"bmw", "bmw"}, {"mevd17", "bmw"}, {"msd8", "bmw"}, {"b58", "bmw"}, {"n55", "bmw"},
			{"mercedes", "mercedes-benz"}, {"amg", "mercedes-benz"}, {"cdi", "mercedes-benz"},
			{"porsche", "porsche"}, {"cayenne", "porsche"}, {"911", "porsche"}, {"macan", "porsche"},
			{"seat", "seat / cupra"}, {"cupra", "seat / cupra"}, {"leon", "seat / cupra"},
			{"skoda", "skoda"}, {"octavia", "skoda"},
			{"ford", "ford"}, {"focus", "ford"}, {"mustang", "ford"},
			{"renault", "renault / alpine"}, {"megane", "renault / alpine"}, {"clio", "renault / alpine"},
			{"peugeot", "peugeot / citroën / ds"}, {"citroen", "peugeot / citroën / ds"}, {"hdi", "peugeot / citroën / ds"},
			{"alfa", "fiat / alfa romeo / abarth"}, {"fiat", "fiat / alfa romeo / abarth"}, {"abarth", "fiat / alfa romeo / abarth"},
			{"toyota", "toyota / lexus"}, {"lexus", "toyota / lexus"}, {"supra", "toyota / lexus"}, {"yaris", "toyota / lexus"},
			{"hyundai", "hyundai / kia"}, {"kia", "hyundai / kia"},
			{"honda", "honda"}, {"civic", "honda"},
			{"nissan", "nissan"}, {"gtr", "nissan"},
			{"subaru", "subaru"}, {"wrx", "subaru"},
			{"mitsubishi", "mitsubishi"}, {"evo", "mitsubishi"},
			{"mazda", "mazda"}, {"volvo", "volvo"},
			{"land rover", "jaguar / land rover"}, {"jaguar", "jaguar / land rover"},
			{"opel", "opel / vauxhall"}, {"chevrolet", "chevrolet / gm"}, {"corvette", "chevrolet / gm"},
			{"dodge", "dodge / jeep / ram"}, {"jeep", "dodge / jeep / ram"},
			{"ferrari", "ferrari / maserati / lamborghini"}, {"lamborghini", "ferrari / maserati / lamborghini"},
			{"mclaren", "mclaren / aston martin"}, {"scania", "scania / man / iveco / daf"}, {"man ", "scania / man / iveco / daf"}, {"iveco", "scania / man / iveco / daf"},
			{"mini", "mini"}, {"cooper", "mini"}, {"jcw", "mini"},
			{"dacia", "dacia"}, {"duster", "dacia"}, {"sandero", "dacia"},
			{"suzuki", "suzuki"}, {"swift", "suzuki"}, {"vitara", "suzuki"},
			{"isuzu", "isuzu"}, {"d-max", "isuzu"}, {"dmax", "isuzu"}, {"transtron", "isuzu"},
			{"ducati", "ducati / bmw motorrad / moto"}, {"panigale", "ducati / bmw motorrad / moto"}, {"s1000rr", "ducati / bmw motorrad / moto"},
			{"john deere", "scania / man / iveco / daf"}, {"cummins", "dodge / jeep / ram"},
		}
		for _, al := range aliasMap {
			if strings.Contains(s, al[0]) {
				if em, ok := vehDBEmblems[al[1]]; ok {
					return em
				}
			}
		}
	}
	return BrandEmblemSpec{
		Brand:    "ECU",
		Monogram: "ECU",
		Shape:    "hex",
		PrimaryR: 0x1E, PrimaryG: 0x29, PrimaryB: 0x3B,
		AccentR: 0x38, AccentG: 0xBD, AccentB: 0xF8,
	}
}
