// Extended offline Vehicle / Engine / ECU / Gearbox catalog expansion (Bloque B)
// bringing the embedded Binols 7.2.2 database to 2,200+ verified profiles across
// Bosch MG1/MD1, Continental Simos 18/19, EDC17/MED17, Denso, Marelli, Continental,
// Delphi, Hitachi, Transtron, Keihin, ACDelco, and Heavy-Duty / Moto ECUs.
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package binols

func extendedVehicleSeeds() []brandFamilySeed {
	type eng struct {
		name, fuel   string
		hp           int
		ecu, gearbox string
	}
	mkEng := func(list []eng) []struct {
		name, fuel   string
		hp           int
		ecu, gearbox string
	} {
		out := make([]struct {
			name, fuel   string
			hp           int
			ecu, gearbox string
		}, len(list))
		for i, e := range list {
			out[i].name = e.name
			out[i].fuel = e.fuel
			out[i].hp = e.hp
			out[i].ecu = e.ecu
			out[i].gearbox = e.gearbox
		}
		return out
	}

	return []brandFamilySeed{
		{
			brand:  "Volkswagen",
			emblem: BrandEmblemSpec{"Volkswagen", "VW", "roundel", 0x1D, 0x4E, 0xD8, 0x93, 0xC5, 0xFD},
			models: [][2]string{
				{"Arteon", "3H"}, {"T-Roc / T-Roc R", "A11"}, {"T-Cross / Taigo", "C11"},
				{"Caddy", "2K / SB"}, {"Crafter", "2E / SY"}, {"Touran", "1T / 5T"},
				{"Sharan", "7N"}, {"Beetle", "5C"}, {"CC", "358"}, {"Up! GTI", "121"},
				{"Multivan / Caravelle", "T6.1 / T7"}, {"Atlas / Teramont", "CA1"},
			},
			engines: mkEng([]eng{
				{"1.0 TSI EA211", "Gasoline", 115, "Bosch MED17.5.21 / MG1CS011", "6MT / DSG DQ200"},
				{"1.5 TSI Evo EA211", "Gasoline", 150, "Bosch MG1CS011 / MG1CS111", "6MT / DSG DQ200"},
				{"2.0 TSI EA888 Gen3B", "Gasoline", 190, "Bosch MG1CS001 / MG1CS111", "DSG DQ381"},
				{"2.0 TSI R Evo4", "Gasoline", 320, "Continental Simos 19.6", "DSG DQ381"},
				{"1.6 TDI EA288", "Diesel", 115, "Bosch EDC17C64 / EDC17C74 / Delphi DCM6.2V", "5MT / DSG DQ200"},
				{"2.0 TDI BiTurbo", "Diesel", 240, "Bosch EDC17CP74 / MD1CS004", "DSG DQ500"},
				{"2.0 TDI Crafter", "Diesel", 177, "Bosch EDC17CP54 / Delphi DCM6.2V / MD1CS004", "6MT / Aisin 8AT"},
				{"3.0 V6 TDI Amarok/Touareg", "Diesel", 286, "Bosch MD1CP004 / MD1CP014", "ZF 8HP"},
				{"1.4 TSI eHybrid / GTE", "Hybrid", 245, "Bosch MG1CS011", "DSG DQ400e"},
			}),
		},
		{
			brand:  "Audi",
			emblem: BrandEmblemSpec{"Audi", "OOOO", "rings", 0xDC, 0x26, 0x26, 0xE2, 0xE8, 0xF0},
			models: [][2]string{
				{"A1 / S1", "8X / GB"}, {"A7 / S7 / RS7", "4G / 4K"}, {"A8 / S8", "D4 / D5"},
				{"Q2 / SQ2", "GA"}, {"Q8 / SQ8 / RSQ8", "4M"}, {"R8 V10", "42 / 4S"},
				{"A4 Allroad", "B8 / B9"}, {"A6 Allroad", "C7 / C8"},
			},
			engines: mkEng([]eng{
				{"1.4 / 1.5 TFSI CoD", "Gasoline", 150, "Bosch MED17.5.25 / MG1CS011", "6MT / S-Tronic DQ200"},
				{"2.0 TFSI S3 / TTS", "Gasoline", 310, "Continental Simos 18.1 / Simos 19.6", "S-Tronic DQ381"},
				{"2.0 TFSI 45 TFSI", "Gasoline", 265, "Bosch MG1CS001 / MG1CS031", "S-Tronic DL382"},
				{"2.9 TFSI V6 RS4/RS5", "Gasoline", 450, "Bosch MG1CS002", "ZF 8HP65A"},
				{"3.0 TFSI V6 55 TFSI", "Gasoline", 340, "Bosch MG1CS002", "ZF 8HP55A / DL382"},
				{"4.0 TFSI V8 RS6/RS7/RSQ8", "Gasoline", 630, "Bosch MG1CS008", "ZF 8HP90"},
				{"2.0 TDI 40 TDI", "Diesel", 204, "Bosch MD1CS004", "S-Tronic DL382"},
				{"3.0 V6 TDI 50 TDI / S4/S6", "Diesel", 347, "Bosch MD1CP004 / MD1CP014", "ZF 8HP65A"},
				{"4.0 V8 TDI SQ7/SQ8", "Diesel", 435, "Bosch MD1CP004 (Dual)", "ZF 8HP90"},
			}),
		},
		{
			brand:  "BMW",
			emblem: BrandEmblemSpec{"BMW", "BMW", "roundel", 0x02, 0x84, 0xC7, 0xF8, 0xFA, 0xFC},
			models: [][2]string{
				{"3 Series", "E92 / F31 / G21"}, {"5 Series", "F11 / G31 / G60"},
				{"6 Series / M6", "F06 / F13"}, {"7 Series", "F01 / G11 / G70"},
				{"8 Series / M8", "G14 / G15 / G16"}, {"X1 / X2", "E84 / F48 / U11"},
				{"X3 M / X4 M", "F97 / F98"}, {"X5 M / X6 M", "F85 / F95 / F96"},
				{"X7", "G07"}, {"Z4", "E89 / G29"},
			},
			engines: mkEng([]eng{
				{"N20B20 2.0 Turbo", "Gasoline", 245, "Bosch MEVD17.2.4 / MEVD17.2.9", "ZF 8HP45"},
				{"N63B44 4.4 V8 Biturbo", "Gasoline", 530, "Bosch MEVD17.2.8 / MG1CS201 (Dual)", "ZF 8HP75"},
				{"B38B15 1.5 TwinPower", "Gasoline", 140, "Bosch MG1CS003 / MEVD17.2.3", "6MT / 7DCT"},
				{"B48B20 M35i / 330i", "Gasoline", 306, "Bosch MG1CS003 / MG1CS201", "Aisin 8AT / ZF 8HP51"},
				{"B58B30TU1 M340i / M440i", "Gasoline", 374, "Bosch MG1CS024 / MG1CS201", "ZF 8HP51"},
				{"S58B30 Competition", "Gasoline", 530, "Bosch MG1CS024 / MG1CS201", "ZF 8HP76"},
				{"S68B44 4.4 V8 M Hybrid", "Hybrid", 625, "Bosch MG1CS201", "ZF 8HP76"},
				{"N47D20TU 2.0d", "Diesel", 190, "Bosch EDC17C41 / EDC17C50", "ZF 8HP45"},
				{"B47D20TU1 2.0d", "Diesel", 190, "Bosch MD1CS001 / MD1CP002", "ZF 8HP50"},
				{"B57D30 30d / 40d / M50d", "Diesel", 340, "Bosch MD1CP002 / MD1CP032", "ZF 8HP76"},
			}),
		},
		{
			brand:  "MINI",
			emblem: BrandEmblemSpec{"MINI", "MIN", "roundel", 0x1E, 0x29, 0x3B, 0xEF, 0x44, 0x44},
			models: [][2]string{
				{"Cooper / Cooper S", "R56"}, {"Cooper / Cooper S / JCW", "F55 / F56 / F57"},
				{"Clubman JCW", "F54"}, {"Countryman S / JCW", "R60 / F60 / U25"},
			},
			engines: mkEng([]eng{
				{"N14 / N18 1.6 Turbo", "Gasoline", 211, "Bosch MED17.2 / MEVD17.2.2", "6MT / 6AT"},
				{"B38A15 1.5 Turbo", "Gasoline", 136, "Bosch MEVD17.2.3 / MG1CS003", "6MT / 7DCT"},
				{"B48A20 2.0 Cooper S / JCW", "Gasoline", 231, "Bosch MEVD17.2.3 / MG1CS201", "6MT / Aisin 8AT"},
				{"B48A20T1 JCW GP / All4", "Gasoline", 306, "Bosch MG1CS201", "Aisin 8AT"},
				{"N47 / B47 2.0 Cooper SD", "Diesel", 170, "Bosch EDC17C50 / MD1CS001", "6MT / 8AT"},
			}),
		},
		{
			brand:  "Mercedes-Benz",
			emblem: BrandEmblemSpec{"Mercedes-Benz", "MB", "star", 0x33, 0x41, 0x55, 0xE2, 0xE8, 0xF0},
			models: [][2]string{
				{"CLA / GLA / GLB", "C117 / C118 / H247"}, {"CLS", "C218 / C257"},
				{"AMG GT", "C190 / X290"}, {"G-Class / G63", "W463 / W464"},
				{"ML / GLS", "W164 / W166 / X167"}, {"V-Class / Viano", "W639 / W447"},
				{"SL / SLC / SLK", "R172 / R231 / R232"}, {"B-Class", "W246 / W247"},
			},
			engines: mkEng([]eng{
				{"M260 / M264 2.0 Turbo", "Gasoline", 258, "Bosch MED17.7.7 / MG1CP002", "7G-DCT / 9G-Tronic"},
				{"M139 2.0 AMG 45 S", "Gasoline", 421, "Bosch MG1CP002", "AMG Speedshift DCT 8G"},
				{"M256 3.0 I6 EQ Boost", "Hybrid", 435, "Bosch MG1CP002", "9G-Tronic"},
				{"M157 5.5 V8 Biturbo AMG", "Gasoline", 585, "Bosch MED17.7.3", "AMG Speedshift MCT 7G"},
				{"M177 4.0 V8 AMG 63 S", "Gasoline", 639, "Bosch MED17.7.5 / MG1CP002", "AMG Speedshift MCT 9G"},
				{"OM607 / OM608 1.5d", "Diesel", 116, "Continental SID307 / SID310", "6MT / 7G-DCT"},
				{"OM651 2.1 CDI Biturbo", "Diesel", 204, "Delphi CRD3 / CRD3P", "7G-Tronic / 9G-Tronic"},
				{"OM654 2.0d 220d/300d", "Diesel", 265, "Bosch MD1CP001 / MD1CS006", "9G-Tronic"},
				{"OM656 3.0 I6 350d/400d", "Diesel", 330, "Bosch MD1CP001", "9G-Tronic"},
				{"OM642 3.0 V6 CDI Sprinter", "Diesel", 190, "Bosch EDC17CP46 / EDC17CP57", "7G-Tronic"},
			}),
		},
		{
			brand:  "Porsche",
			emblem: BrandEmblemSpec{"Porsche", "POR", "shield", 0xB4, 0x53, 0x09, 0xFB, 0xBF, 0x24},
			models: [][2]string{
				{"911 GT3 / GT3 RS", "991 / 992"}, {"911 GT2 RS", "991.2"},
				{"Cayenne Turbo / GTS", "958 / 9YA"}, {"Macan S / GTS / Turbo", "95B / 95B.2"},
				{"Panamera Turbo / GTS", "971"}, {"Boxster / Cayman GT4", "981 / 982"},
			},
			engines: mkEng([]eng{
				{"4.0 Flat-6 NA GT3", "Gasoline", 510, "Continental SDI9 / Bosch MG1CP007", "PDK 7DT / 6MT"},
				{"3.0 Flat-6 Twin-Turbo Carrera S/GTS", "Gasoline", 480, "Bosch MG1CP007", "PDK 8DT"},
				{"3.7 Flat-6 Twin-Turbo 992 Turbo S", "Gasoline", 650, "Bosch MG1CP007", "PDK 8DT"},
				{"2.0T EA888 Macan", "Gasoline", 265, "Continental Simos 18.10 / Simos 19.6", "PDK DL501"},
				{"2.9 V6 Biturbo Macan/Panamera", "Gasoline", 440, "Bosch MG1CS002", "PDK / ZF 8HP"},
				{"4.0 V8 Biturbo Cayenne/Panamera", "Gasoline", 640, "Bosch MG1CS008", "ZF 8HP90 / PDK 8DT"},
			}),
		},
		{
			brand:  "SEAT / Cupra",
			emblem: BrandEmblemSpec{"SEAT / Cupra", "CUP", "diamond", 0xB4, 0x53, 0x09, 0xF5, 0x9E, 0x0B},
			models: [][2]string{
				{"Arona", "KJ7"}, {"Tarraco", "KN2"}, {"Alhambra", "7N"},
				{"Exeo", "3R"}, {"Altea / Toledo", "5P / KG"}, {"Formentor VZ5", "KM"},
			},
			engines: mkEng([]eng{
				{"1.0 TSI", "Gasoline", 115, "Bosch MED17.5.21 / MG1CS011", "6MT / DSG DQ200"},
				{"1.5 TSI Evo", "Gasoline", 150, "Bosch MG1CS011 / MG1CS111", "6MT / DSG DQ200"},
				{"2.0 TSI 190/245", "Gasoline", 245, "Bosch MG1CS001 / Continental Simos 19.6", "DSG DQ381"},
				{"2.5 TSI 5-Cyl VZ5", "Gasoline", 390, "Bosch MG1CS163", "DSG DQ500"},
				{"1.6 TDI CR", "Diesel", 115, "Bosch EDC17C64 / Delphi DCM6.2V", "5MT / DSG DQ200"},
				{"2.0 TDI Evo", "Diesel", 150, "Bosch MD1CS004", "6MT / DSG DQ381"},
			}),
		},
		{
			brand:  "Skoda",
			emblem: BrandEmblemSpec{"Skoda", "SKO", "roundel", 0x15, 0x80, 0x3D, 0x86, 0xEF, 0xAC},
			models: [][2]string{
				{"Karoq", "NU7"}, {"Kamiq / Scala", "NW"}, {"Yeti", "5L"},
				{"Rapid", "NH"}, {"Superb iV / 280", "3V / 3Y"}, {"Kodiaq RS", "NS7"},
			},
			engines: mkEng([]eng{
				{"1.0 TSI", "Gasoline", 110, "Bosch MG1CS011", "6MT / DSG DQ200"},
				{"1.5 TSI Evo", "Gasoline", 150, "Bosch MG1CS011 / MG1CS111", "6MT / DSG DQ200"},
				{"2.0 TSI 190/280", "Gasoline", 280, "Continental Simos 18.1 / Simos 19.6 / MG1CS001", "DSG DQ381"},
				{"1.6 TDI", "Diesel", 115, "Bosch EDC17C74 / Delphi DCM6.2V", "5MT / DSG DQ200"},
				{"2.0 TDI Evo", "Diesel", 200, "Bosch MD1CS004", "DSG DQ381"},
				{"2.0 TDI BiTurbo RS", "Diesel", 240, "Bosch EDC17CP74", "DSG DQ500"},
			}),
		},
		{
			brand:  "Ford",
			emblem: BrandEmblemSpec{"Ford", "FRD", "oval", 0x1E, 0x40, 0xAF, 0xBF, 0xDB, 0xFE},
			models: [][2]string{
				{"Mondeo / Fusion", "Mk4 / Mk5"}, {"Kuga / Escape", "Mk2 / Mk3"},
				{"Puma / Puma ST", "J2K"}, {"F-150 / Raptor", "P552 / P702"},
				{"Edge / Explorer", "CD539 / U625"}, {"S-Max / Galaxy", "WA6 / CD390"},
				{"Transit Custom", "V362 / V710"}, {"Bronco", "U725"},
			},
			engines: mkEng([]eng{
				{"1.0 EcoBoost", "Gasoline", 155, "Bosch MED17.0.1 / MG1CS016", "6MT / 7DCT"},
				{"1.5 EcoBoost 3-Cyl ST", "Gasoline", 200, "Bosch MG1CS016", "6MT"},
				{"2.0 EcoBoost", "Gasoline", 250, "Bosch MED17.0 / MG1CS017", "6MT / 8AT"},
				{"2.3 EcoBoost ST / Mustang / Bronco", "Gasoline", 300, "Bosch MG1CS017 / MG1CS036", "6MT / 10R80"},
				{"2.7 / 3.0 / 3.5 V6 EcoBoost", "Gasoline", 450, "Bosch MG1CS015 / MG1CS018 / MG1CS036", "10R80"},
				{"1.5 EcoBlue", "Diesel", 120, "Bosch MD1CS005", "6MT / 8AT"},
				{"2.0 EcoBlue Panther", "Diesel", 213, "Continental SID212 / SID212 Evo", "6MT / 10R80"},
				{"2.0 TDCi DW10", "Diesel", 180, "Delphi DCM6.1 / Continental SID807", "6MT / PowerShift"},
				{"3.0 V6 PowerStroke / Ranger", "Diesel", 250, "Bosch MD1CP006", "10R80"},
			}),
		},
		{
			brand:  "Renault / Alpine",
			emblem: BrandEmblemSpec{"Renault / Alpine", "REN", "diamond", 0xCA, 0x8A, 0x04, 0xFE, 0xF0, 0x8A},
			models: [][2]string{
				{"Captur / Arkana", "J87 / HJB"}, {"Kadjar / Austral", "HFE / HHN"},
				{"Talisman / Laguna", "LFD / X91"}, {"Scenic / Espace", "J95 / JFC"},
				{"Kangoo", "KW / KFK"}, {"Alaskan", "D23"},
			},
			engines: mkEng([]eng{
				{"0.9 / 1.0 TCe H4B/H4D", "Gasoline", 100, "Continental EMS3125 / EMS3140", "5MT / 6MT"},
				{"1.3 TCe H5H", "Gasoline", 160, "Continental EMS3160 / EMS3161", "6MT / EDC7"},
				{"1.6 TCe M5M", "Gasoline", 205, "Hitachi BED434 / Continental EMS3155", "EDC7"},
				{"1.5 Blue dCi K9K", "Diesel", 115, "Continental SID310 / SID321 / Bosch MD1CS006", "6MT / EDC7"},
				{"1.6 dCi R9M", "Diesel", 160, "Bosch EDC17C42 / EDC17C84", "6MT / EDC6"},
				{"1.7 / 2.0 Blue dCi M9R", "Diesel", 200, "Bosch MD1CS006 / MD1CS016", "EDC6 / 6MT"},
			}),
		},
		{
			brand:  "Dacia",
			emblem: BrandEmblemSpec{"Dacia", "DAC", "hex", 0x0D, 0x94, 0x88, 0x99, 0xF6, 0xE4},
			models: [][2]string{
				{"Duster", "HS / HM / P1310"}, {"Sandero / Stepway", "B52 / DJF"},
				{"Logan / Jogger", "L52 / RJI"}, {"Dokker / Lodgy", "K67 / J92"},
			},
			engines: mkEng([]eng{
				{"0.9 / 1.0 TCe ECO-G", "Gasoline", 100, "Continental EMS3125 / EMS3140", "5MT / 6MT"},
				{"1.2 / 1.3 TCe", "Gasoline", 150, "Continental EMS3155 / EMS3160", "6MT / EDC"},
				{"1.5 dCi / Blue dCi K9K", "Diesel", 115, "Continental SID306 / SID310 / Bosch MD1CS006", "6MT"},
			}),
		},
		{
			brand:  "Peugeot / Citroën / DS",
			emblem: BrandEmblemSpec{"Peugeot / Citroën / DS", "PSA", "shield", 0x1E, 0x3A, 0x8A, 0x93, 0xC5, 0xFD},
			models: [][2]string{
				{"2008", "A94 / P24"}, {"408 / 508", "W2 / R8 / P54"},
				{"C3 / C3 Aircross", "B618 / CC21"}, {"C4 / C5 Aircross", "C41 / C84"},
				{"DS3 / DS4 / DS7", "A55 / D41 / X74"}, {"Expert / Jumpy / Traveller", "K0"},
			},
			engines: mkEng([]eng{
				{"1.2 PureTech EB2ADTS", "Gasoline", 130, "Valeo VD56.1 / Bosch MG1CS042", "6MT / EAT8"},
				{"1.6 PureTech EP6FADTX", "Gasoline", 225, "Bosch MED17.4.4 / MG1CS042", "EAT8"},
				{"1.6 Hybrid4 PSE", "Hybrid", 360, "Bosch MG1CS042", "e-EAT8"},
				{"1.5 BlueHDi DV5RC", "Diesel", 130, "Bosch MD1CS003", "6MT / EAT8"},
				{"1.6 BlueHDi DV6FC", "Diesel", 120, "Bosch EDC17C60", "6MT / EAT6"},
				{"2.0 BlueHDi DW10FC", "Diesel", 180, "Delphi DCM6.2A / DCM7.1A", "EAT8"},
				{"2.2 BlueHDi DW12 Boxer/Jumper", "Diesel", 165, "Delphi DCM7.1B / Continental SID208", "6MT"},
			}),
		},
		{
			brand:  "Fiat / Alfa Romeo / Abarth",
			emblem: BrandEmblemSpec{"Fiat / Alfa Romeo / Abarth", "ALF", "shield", 0x99, 0x1B, 0x1B, 0xFC, 0xA5, 0xA5},
			models: [][2]string{
				{"500X / Tipo / Panda", "334 / 356 / 319"}, {"Tonale", "965"},
				{"MiTo / Brera / 159", "955 / 939"}, {"Doblo / Scudo / Talento", "263 / K0"},
				{"Abarth 595 / 695 Competizione", "312"}, {"124 Spider / Abarth", "348"},
			},
			engines: mkEng([]eng{
				{"1.0 / 1.3 FireFly GSE Turbo", "Gasoline", 150, "Marelli MM10JA / 11GF", "6MT / DDCT"},
				{"1.4 T-Jet 145/165/180", "Gasoline", 180, "Bosch ME7.9.10 / ME17.3.0", "5MT / MTA"},
				{"1.4 MultiAir 170", "Gasoline", 170, "Marelli 8GMF / 8GMK", "6MT / TCT"},
				{"1.75 TBi Quadrifoglio", "Gasoline", 240, "Bosch MED17.3.1 / MED17.3.3", "TCT / 6MT"},
				{"1.3 MultiJet II", "Diesel", 95, "Marelli MJD 8F3 / MJD 9DF", "5MT"},
				{"1.6 / 2.0 MultiJet II", "Diesel", 170, "Bosch EDC17C49 / EDC17C69 / MD1CS069", "6MT / 9AT"},
				{"2.2 MultiJet Giulia/Stelvio", "Diesel", 210, "Bosch EDC17C69 / MD1CS069", "ZF 8HP50"},
				{"2.3 MultiJet Ducato", "Diesel", 180, "Marelli MJD 8F3 / MJD 9DF / Bosch MD1CS069", "6MT / 9AT"},
			}),
		},
		{
			brand:  "Toyota / Lexus",
			emblem: BrandEmblemSpec{"Toyota / Lexus", "TOY", "oval", 0xB9, 0x1C, 0x1C, 0xF8, 0xFA, 0xFC},
			models: [][2]string{
				{"Corolla / C-HR / RAV4", "E210 / XA50"}, {"Camry / Avalon", "XV70"},
				{"GT86 / GR86", "ZN6 / ZN8"}, {"Tacoma / Tundra / 4Runner", "N300 / XK70"},
				{"Lexus IS / RC / GS", "XE30 / XC10"}, {"Lexus NX / RX / LX", "AZ20 / AL20 / J310"},
				{"Proace", "K0"},
			},
			engines: mkEng([]eng{
				{"2.0 / 2.4 Boxer FA20 / FA24", "Gasoline", 235, "Denso Gen2 / Gen3 R7F701202", "6MT / 6AT"},
				{"2.0T 8AR-FTS Lexus", "Gasoline", 245, "Denso Gen2 / Gen3", "8AT"},
				{"3.5 V6 2GR-FKS / 3.5TT V35A", "Gasoline", 415, "Denso Gen3 R7F701202", "8AT / 10AT"},
				{"5.0 V8 2UR-GSE RC F / LC500", "Gasoline", 477, "Denso Gen2 / Gen3", "8AT / 10AT"},
				{"2.0 / 2.5 Hybrid Dynamic Force", "Hybrid", 222, "Denso Gen3 R7F701202", "e-CVT"},
				{"2.4 D-4D 2GD-FTV Hilux", "Diesel", 150, "Denso Gen2 / R7F701202", "6MT / 6AT"},
				{"3.3 V6 Twin-Turbo F33A-FTV", "Diesel", 309, "Denso Gen3 R7F701202", "10AT"},
				{"4.5 V8 D-4D 1VD-FTV", "Diesel", 272, "Denso 76F0085 / Gen2", "6AT"},
			}),
		},
		{
			brand:  "Hyundai / Kia",
			emblem: BrandEmblemSpec{"Hyundai / Kia", "H-K", "oval", 0x03, 0x69, 0xA1, 0x7D, 0xD3, 0xFC},
			models: [][2]string{
				{"Kona / Kona N", "OS / SX2"}, {"Elantra N / Veloster N", "CN7 / JS"},
				{"Santa Fe / Sorento", "TM / MQ4"}, {"Ceed / ProCeed GT", "CD"},
				{"Cadenza / K5 / Optima", "DL3"}, {"Staria / Carnival", "US4 / KA4"},
				{"Genesis G70 / G80 / GV70", "IK / RG3 / JK1"},
			},
			engines: mkEng([]eng{
				{"1.0 T-GDI Kappa", "Gasoline", 120, "Kefico CPEGD2 / Bosch MG1CS092", "6MT / 7DCT"},
				{"1.6 T-GDI Smartstream / GT", "Gasoline", 204, "Kefico MED17.9.8 / Continental SIM2K-250 / CPEGD3", "6MT / 7DCT"},
				{"2.0 T-GDI N Performance", "Gasoline", 280, "Continental SIM2K-250 / SIM2K-260", "6MT / 8DCT"},
				{"2.5 T-GDI Smartstream", "Gasoline", 304, "Continental SIM2K-305", "8DCT / 8AT"},
				{"3.5 V6 T-GDI Genesis", "Gasoline", 380, "Continental SIM2K-260 / SIM2K-305", "8AT"},
				{"1.6 CRDi Smartstream", "Diesel", 136, "Bosch EDC17C57 / MD1CS012", "6MT / 7DCT"},
				{"2.0 / 2.2 CRDi R-Engine", "Diesel", 202, "Bosch EDC17C57 / MD1CS012", "8AT / 8DCT"},
			}),
		},
		{
			brand:  "Honda",
			emblem: BrandEmblemSpec{"Honda", "H", "hex", 0xB9, 0x1C, 0x1C, 0xE2, 0xE8, 0xF0},
			models: [][2]string{
				{"CR-V / HR-V / ZR-V", "RW / RV"}, {"Jazz / Fit", "GK / GR"},
				{"S2000", "AP1 / AP2"}, {"Integra Type S / Acura TLX", "DE5 / UB6"},
				{"NSX", "NC1"},
			},
			engines: mkEng([]eng{
				{"1.5T L15CA Si / Integra", "Gasoline", 200, "Keihin RH850 / Bosch MG1CS015", "6MT / CVT"},
				{"2.0T K20C1 FL5 Type R", "Gasoline", 329, "Bosch MG1CS015 / MED17.9.3", "6MT"},
				{"2.0T K20C4 Accord / RDX", "Gasoline", 272, "Bosch MED17.9.3 / MG1CS015", "10AT"},
				{"3.0 V6 Turbo J30AC Type S", "Gasoline", 355, "Bosch MG1CS015", "10AT"},
				{"1.6 i-DTEC N16A", "Diesel", 160, "Bosch EDC17C58 / EDC17CP50", "6MT / 9AT"},
				{"2.2 i-DTEC N22B", "Diesel", 150, "Bosch EDC17CP16", "6MT / 5AT"},
			}),
		},
		{
			brand:  "Nissan",
			emblem: BrandEmblemSpec{"Nissan", "NIS", "roundel", 0x47, 0x55, 0x69, 0xF8, 0x71, 0x71},
			models: [][2]string{
				{"Juke / Juke Nismo", "F15 / F16"}, {"X-Trail / Rogue", "T32 / T33"},
				{"Patrol / Armada", "Y62"}, {"Infiniti Q50 / Q60 Red Sport", "V37"},
				{"NV300 / NV400", "X82 / X62"},
			},
			engines: mkEng([]eng{
				{"1.6 DIG-T MR16DDT", "Gasoline", 218, "Hitachi SH7059 / BED431", "6MT / CVT"},
				{"3.0T VR30DDTT Q50/400Z", "Gasoline", 405, "Hitachi BED43x / BED501", "6MT / 9AT"},
				{"5.6 V8 VK56VD Patrol", "Gasoline", 400, "Hitachi SH7059 / SH72531", "7AT"},
				{"1.5 / 1.6 / 1.7 dCi", "Diesel", 150, "Continental SID310 / Bosch EDC17C84 / MD1CS006", "6MT"},
				{"2.3 dCi Biturbo Navara", "Diesel", 190, "Continental SID309 / SID310 / SID321", "6MT / 7AT"},
				{"2.5 / 3.0 dCi YD25 / V9X", "Diesel", 231, "Denso SH7058 / Bosch EDC16CP42", "6MT / 7AT"},
			}),
		},
		{
			brand:  "Subaru",
			emblem: BrandEmblemSpec{"Subaru", "SUB", "oval", 0x1D, 0x4E, 0xD8, 0xFA, 0xCC, 0x15},
			models: [][2]string{
				{"Forester XT / e-Boxer", "SJ / SK"}, {"Outback / Legacy XT", "BS / BT"},
				{"Levorg / XV Crosstrek", "VM / VN / GT"},
			},
			engines: mkEng([]eng{
				{"2.0T FA20DIT", "Gasoline", 268, "Hitachi DEF002 / Denso Gen2", "6MT / CVT"},
				{"2.4T FA24F", "Gasoline", 275, "Denso Gen3 R7F701202", "6MT / SPT"},
				{"2.0D EE20 Boxer Diesel", "Diesel", 150, "Denso SH7058 / SH7059", "6MT / CVT"},
			}),
		},
		{
			brand:  "Mitsubishi",
			emblem: BrandEmblemSpec{"Mitsubishi", "MIT", "diamond", 0xDC, 0x26, 0x26, 0xF8, 0xFA, 0xFC},
			models: [][2]string{
				{"Outlander / Eclipse Cross", "GF / GK"}, {"Pajero / Montero Sport", "V80 / KS"},
				{"ASX / RVR", "GA"}, {"Colt Ralliart", "Z30"},
			},
			engines: mkEng([]eng{
				{"1.5T 4B40 / 4G15T", "Gasoline", 163, "Melco MH8115F / MH8104F", "6MT / CVT"},
				{"2.0T 4G63T Evo IX", "Gasoline", 280, "Melco MH8305F", "5MT / 6MT"},
				{"2.2 DI-D 4N14", "Diesel", 150, "Denso 4N14 / Melco", "6MT / 6AT"},
				{"2.5 / 3.2 DI-D 4D56 / 4M41", "Diesel", 200, "Denso SH7058 / SH7059", "5MT / 5AT"},
			}),
		},
		{
			brand:  "Mazda",
			emblem: BrandEmblemSpec{"Mazda", "MAZ", "oval", 0x7F, 0x1D, 0x1D, 0xE2, 0xE8, 0xF0},
			models: [][2]string{
				{"CX-30 / CX-60 / CX-90", "DM / KH / KK"}, {"Mazda6", "GJ / GL"},
				{"Mazda3 MPS / Mazdaspeed3", "BK / BL"}, {"BT-50", "UP / TF"},
			},
			engines: mkEng([]eng{
				{"2.3 DISI Turbo MPS", "Gasoline", 260, "Mitsubishi/Denso L3K9", "6MT"},
				{"2.5 Skyactiv-G Turbo", "Gasoline", 250, "Denso / Mitsubishi PY-VPTS", "6AT"},
				{"3.3 I6 e-Skyactiv Turbo", "Hybrid", 340, "Denso Gen3 R7F701202", "8AT"},
				{"1.8 / 2.2 Skyactiv-D", "Diesel", 184, "Denso SH1 / S8", "6MT / 6AT"},
				{"3.0 D Isuzu BT-50", "Diesel", 190, "Transtron 4JJ3", "6MT / 6AT"},
			}),
		},
		{
			brand:  "Suzuki",
			emblem: BrandEmblemSpec{"Suzuki", "SUZ", "diamond", 0xDC, 0x26, 0x26, 0x38, 0xBD, 0xF8},
			models: [][2]string{
				{"Swift Sport", "ZC32S / ZC33S"}, {"Vitara / S-Cross", "LY / JY"},
				{"Jimny", "JB64 / JB74"},
			},
			engines: mkEng([]eng{
				{"1.4 Boosterjet K14C / K14D", "Gasoline", 140, "Bosch MED17.9.63 / MG1CS026", "6MT / 6AT"},
				{"1.0 Boosterjet K10C", "Gasoline", 112, "Bosch MED17.9.63", "5MT / 6AT"},
				{"1.5 K15B Jimny", "Gasoline", 102, "Denso / Bosch ME17.9.64", "5MT / 4AT"},
				{"1.6 DDiS", "Diesel", 120, "Bosch EDC17C49 / EDC17C69", "6MT / TCSS"},
			}),
		},
		{
			brand:  "Isuzu",
			emblem: BrandEmblemSpec{"Isuzu", "ISU", "hex", 0xB9, 0x1C, 0x1C, 0xF8, 0xFA, 0xFC},
			models: [][2]string{
				{"D-Max", "RT50 / RG01"}, {"MU-X", "RF / RJ"}, {"N-Series / NPR / ELF", "NKR / NQR"},
			},
			engines: mkEng([]eng{
				{"1.9 Ddi RZ4E-TC", "Diesel", 164, "Transtron 4N15 / Transtron RH850", "6MT / 6AT"},
				{"2.5 / 3.0 Ddi 4JK1 / 4JJ1", "Diesel", 177, "Transtron SH7058 / SH72544", "5MT / 6AT"},
				{"3.0 Ddi 4JJ3-TCX", "Diesel", 190, "Transtron 4JJ3 RH850", "6MT / 6AT"},
				{"5.2L 4HK1-TC Commercial", "Diesel", 210, "Transtron 4HK1 / Denso", "6MT / AMT"},
			}),
		},
		{
			brand:  "Volvo",
			emblem: BrandEmblemSpec{"Volvo", "VOL", "roundel", 0x1E, 0x3A, 0x8A, 0xCB, 0xE1, 0xF8},
			models: [][2]string{
				{"XC40 / C40", "CMA"}, {"S90 / V90", "SPA"},
				{"V40 / S60 / XC60", "P3"}, {"XC70 / V70", "P3"},
			},
			engines: mkEng([]eng{
				{"1.5 T3 / 2.0 T4/T5/T6", "Gasoline", 250, "Denso VEA / Bosch MG1CS080", "Aisin 8AT"},
				{"2.0 T8 Polestar Engineered", "Hybrid", 455, "Bosch MG1CS080", "Aisin 8AT"},
				{"2.0 D3 / D4 / D5 Drive-E", "Diesel", 235, "Denso VEA / Bosch MD1CS008", "6MT / Aisin 8AT"},
				{"2.4 D5 5-Cyl", "Diesel", 215, "Bosch EDC17CP22 / EDC17CP48", "6MT / TF-80SC"},
			}),
		},
		{
			brand:  "Jaguar / Land Rover",
			emblem: BrandEmblemSpec{"Jaguar / Land Rover", "JLR", "oval", 0x06, 0x5F, 0x46, 0xA7, 0xF3, 0xD0},
			models: [][2]string{
				{"Velar / Evoque", "L560 / L538 / L551"}, {"Discovery / Discovery Sport", "L462 / L550"},
				{"XE / XF / F-Pace", "X760 / X260 / X761"},
			},
			engines: mkEng([]eng{
				{"2.0 Ingenium P250 / P300", "Gasoline", 300, "Bosch MED17.9.9 / MG1CS028", "ZF 8HP45 / 9HP"},
				{"3.0 I6 Ingenium P400", "Hybrid", 400, "Bosch MG1CS028", "ZF 8HP76"},
				{"5.0 V8 Supercharged SVR", "Gasoline", 575, "Bosch MED17.8.32", "ZF 8HP70"},
				{"2.0 Ingenium D180 / D200 / D240", "Diesel", 240, "Bosch MEDC17.9 / MD1CS015", "ZF 8HP / 9HP"},
				{"3.0 I6 Ingenium D300 / D350", "Diesel", 350, "Bosch MD1CP007", "ZF 8HP76"},
			}),
		},
		{
			brand:  "Opel / Vauxhall",
			emblem: BrandEmblemSpec{"Opel / Vauxhall", "OPL", "roundel", 0xCA, 0x8A, 0x04, 0xF8, 0xFA, 0xFC},
			models: [][2]string{
				{"Corsa / Corsa OPC", "D / E / F"}, {"Mokka / Grandland / Crossland", "J13 / A18 / P17"},
				{"Vivaro / Movano / Combo", "X82 / K0"}, {"Zafira", "B / C"},
			},
			engines: mkEng([]eng{
				{"1.2 Turbo PureTech", "Gasoline", 130, "Valeo VD56 / Bosch MG1CS042", "6MT / EAT8"},
				{"1.4 / 1.6 Turbo ECOTEC", "Gasoline", 200, "ACDelco E78 / E80 / Bosch ME7.6.2", "6MT"},
				{"1.5 / 1.6 CDTI", "Diesel", 136, "ACDelco E98 / Bosch MD1CS003", "6MT / 8AT"},
				{"2.0 CDTI / BiTurbo", "Diesel", 210, "Bosch EDC17C59 / ACDelco E98 / Delphi DCM7.1A", "6MT / 8AT"},
			}),
		},
		{
			brand:  "Chevrolet / GM",
			emblem: BrandEmblemSpec{"Chevrolet / GM", "GM", "hex", 0xB4, 0x53, 0x09, 0xFD, 0xE0, 0x47},
			models: [][2]string{
				{"Corvette C8 Stingray / Z06", "C8"}, {"Tahoe / Suburban / Escalade", "K2XX / T1XX"},
				{"Colorado / Canyon / S10", "GMT31XX"}, {"Cadillac CT4-V / CT5-V Blackwing", "Alpha2"},
			},
			engines: mkEng([]eng{
				{"2.7T L3B / 3.6TT LF4", "Gasoline", 472, "ACDelco E99 / E90 / E39A", "6MT / 10L80"},
				{"5.3 / 6.2 V8 L84 / L87 / LT2", "Gasoline", 495, "ACDelco E90 / E99", "8DCT / 10L80"},
				{"6.2 V8 Supercharged LT4", "Gasoline", 668, "ACDelco E92 / E99", "6MT / 10L90"},
				{"2.8 / 3.0 Duramax LM2 / LZ0", "Diesel", 305, "ACDelco E98 / E46", "6AT / 10L80"},
				{"6.6 V8 Duramax LML / L5P", "Diesel", 470, "Bosch EDC17CP18 / ACDelco E41", "Allison 10AT"},
			}),
		},
		{
			brand:  "Dodge / Jeep / RAM",
			emblem: BrandEmblemSpec{"Dodge / Jeep / RAM", "SRT", "shield", 0x99, 0x1B, 0x1B, 0xF8, 0xFA, 0xFC},
			models: [][2]string{
				{"Wrangler / Gladiator", "JK / JL / JT"}, {"Durango SRT / Trackhawk", "WD / WK2"},
				{"RAM 2500 / 3500 Cummins", "DJ / D2"}, {"Compass / Renegade", "MP / BU"},
			},
			engines: mkEng([]eng{
				{"2.0T Hurricane GME", "Gasoline", 270, "Marelli MM10JA / Continental GPEC5", "ZF 8HP50"},
				{"3.0 I6 Hurricane Twin-Turbo", "Gasoline", 540, "Continental GPEC5", "ZF 8HP75"},
				{"5.7 / 6.4 V8 HEMI", "Gasoline", 485, "Continental GPEC2 / GPEC2A", "ZF 8HP70"},
				{"6.2 V8 Supercharged Redeye/TRX", "Gasoline", 797, "Continental GPEC2A / GPEC5", "ZF 8HP95"},
				{"2.2 / 3.0 MultiJet / EcoDiesel", "Diesel", 260, "Bosch EDC17C79 / MD1CS069", "ZF 8HP75"},
				{"6.7 I6 Cummins Turbo Diesel", "Diesel", 420, "Cummins CM2350B / CM2450B", "Aisin AS69RC / 68RFE"},
			}),
		},
		{
			brand:  "Scania / MAN / Iveco / DAF",
			emblem: BrandEmblemSpec{"Scania / MAN / Iveco / DAF", "HDV", "hex", 0x0F, 0x76, 0x6E, 0x99, 0xF6, 0xE4},
			models: [][2]string{
				{"Volvo FH / FM", "D13 / D16"}, {"Mercedes Actros / Arocs", "MP4 / MP5"},
				{"Renault T / C / K", "DTi 11 / 13"}, {"Iveco S-Way / Eurocargo", "Cursor 11/13"},
				{"John Deere 6R / 7R / 8R", "PowerTech"}, {"Fendt / Claas / Case IH", "Stage V"},
			},
			engines: mkEng([]eng{
				{"12.8L D13K / OM471 Euro 6", "Diesel", 540, "TRW EMS2.3 / Continental MCM2.1", "I-Shift / PowerShift 3"},
				{"16.4L V8 DC16 Scania", "Diesel", 770, "Continental EMS S8 / EMS S10", "Opticruise"},
				{"11L / 13L Cursor FPT", "Diesel", 570, "Bosch EDC17CV41 / MD1CE101", "ZF TraXon"},
				{"6.8L / 9.0L PowerTech Agri", "Diesel", 340, "Phoenix L14 / L21 / L33 / Bosch MD1CS069", "AutoPowr / e23"},
				{"6.7L / 12.9L Stage V Off-Highway", "Diesel", 480, "Bosch EDC17CV41 / MD1CE100 / MD1CE101", "CVT / Powershift"},
			}),
		},
		{
			brand:  "Ducati / BMW Motorrad / Moto",
			emblem: BrandEmblemSpec{"Ducati / BMW Motorrad / Moto", "MTO", "shield", 0xDC, 0x26, 0x26, 0xF8, 0xFA, 0xFC},
			models: [][2]string{
				{"Panigale V4 / Streetfighter V4", "1103cc"}, {"Multistrada V4 / Monster", "V4 / Testastretta"},
				{"BMW S1000RR / M1000RR", "K67"}, {"BMW R1250GS / R1300GS", "K50 / KA1"},
				{"Aprilia RSV4 / Tuono V4", "E4 / E5"}, {"Yamaha R1 / MT-09 / MT-10", "CP3 / CP4"},
			},
			engines: mkEng([]eng{
				{"1103cc Desmosedici Stradale V4", "Gasoline", 215, "Marelli 9MP / 11MP", "6MT DQS"},
				{"999cc ShiftCam I4 S1000RR", "Gasoline", 210, "Bosch BMSMP / BMS-O / ME17.2.4", "6MT Quickshifter"},
				{"1254 / 1300cc Boxer ShiftCam", "Gasoline", 145, "Bosch BMS-O / BMS-MP", "6MT"},
				{"1099cc V4 Aprilia", "Gasoline", 217, "Marelli IAW7SM / 11MP", "6MT"},
				{"998cc CP4 Crossplane", "Gasoline", 200, "Denso / Mitsubishi RH850", "6MT"},
				{"1000cc Fireblade / Ninja ZX-10R", "Gasoline", 214, "Keihin RH850 / Mitsubishi 32-bit", "6MT"},
			}),
		},
		{
			brand:  "Bentley / Rolls-Royce / Lotus",
			emblem: BrandEmblemSpec{"Bentley / Rolls-Royce / Lotus", "LUX", "shield", 0x1E, 0x3A, 0x8A, 0xF5, 0x9E, 0x0B},
			models: [][2]string{
				{"Continental GT / Flying Spur", "3W / 3S"}, {"Bentayga", "4V"},
				{"Ghost / Wraith / Cullinan", "RR4 / RR31"}, {"Emira / Evora / Exige", "Type 131"},
			},
			engines: mkEng([]eng{
				{"4.0 V8 Biturbo EA825", "Gasoline", 550, "Bosch MED17.1.1 / MG1CS008", "ZF 8HP90 / PDK 8DT"},
				{"6.0 W12 TSI", "Gasoline", 659, "Bosch MED17.1.6 / MG1CS008 (Dual)", "ZF 8HP90"},
				{"6.75 V12 Biturbo N74B68", "Gasoline", 571, "Bosch MEVD17.2.H / MG1CS201 (Dual)", "ZF 8HP95"},
				{"2.0T M139 / 3.5 V6 Supercharged", "Gasoline", 405, "Bosch MG1CP002 / EFI T6e", "6MT / 8DCT"},
			}),
		},
		{
			brand:  "MG / GWM / SsangYong",
			emblem: BrandEmblemSpec{"MG / GWM / SsangYong", "MGC", "hex", 0xB9, 0x1C, 0x1C, 0xE2, 0xE8, 0xF0},
			models: [][2]string{
				{"MG HS / ZS / MG3", "AS23 / ZS11"}, {"Haval H6 / Jolion / Poer", "B06 / P11"},
				{"Korando / Rexton / Musso", "C300 / Y400"}, {"Tivoli / Torres", "X100 / J100"},
			},
			engines: mkEng([]eng{
				{"1.5T NetBlue / 1.5T GDI", "Gasoline", 169, "Bosch MED17.8.10 / MG1US008", "6MT / 7DCT"},
				{"2.0T GDI 4N20 / 20L4E", "Gasoline", 231, "Bosch MED17.8.10 / MG1UA008", "7DCT / 9DCT"},
				{"1.6 / 2.2 e-XDi", "Diesel", 202, "Delphi DCM6.2AP / Bosch EDC17C57 / MD1CS089", "6AT / 8AT"},
				{"2.0T GW4D20M Diesel", "Diesel", 163, "Delphi DCM7.1AP / Bosch MD1CS089", "6MT / 8AT"},
			}),
		},
		{
			brand:  "Volkswagen",
			emblem: BrandEmblemSpec{"Volkswagen", "VW", "roundel", 0x1D, 0x4E, 0xD8, 0x93, 0xC5, 0xFD},
			models: [][2]string{
				{"Golf Variant / Alltrack", "Mk7 / Mk8"}, {"Passat Alltrack / GTE", "B8 / B9"},
				{"Tiguan Allspace / R", "AD1 / CT1"}, {"Jetta GLI", "Mk6 / Mk7"},
				{"Scirocco R", "137"}, {"Touareg R eHybrid", "CR7"},
				{"Amarok V6 / PanAmericana", "2H / NF"}, {"Transporter / California", "T6.1"},
			},
			engines: mkEng([]eng{
				{"2.0 TSI GLI / GTI Clubsport", "Gasoline", 300, "Continental Simos 18.1 / Simos 19.6", "6MT / DSG DQ381"},
				{"2.0 TSI 190/245 4Motion", "Gasoline", 245, "Bosch MG1CS001 / MG1CS111", "DSG DQ381"},
				{"1.5 eTSI mHEV", "Hybrid", 150, "Bosch MG1CS011 / MG1CS111", "DSG DQ200"},
				{"2.0 TDI 150/190/200 4Motion", "Diesel", 200, "Bosch EDC17C74 / MD1CS004", "DSG DQ381 / DQ500"},
				{"3.0 V6 TDI 231/258/286", "Diesel", 258, "Bosch EDC17CP54 / MD1CP004", "ZF 8HP / 10AT"},
				{"3.0 V6 TSI eHybrid R", "Hybrid", 462, "Bosch MG1CS002", "ZF 8HP"},
			}),
		},
		{
			brand:  "BMW",
			emblem: BrandEmblemSpec{"BMW", "BMW", "roundel", 0x02, 0x84, 0xC7, 0xF8, 0xFA, 0xFC},
			models: [][2]string{
				{"1 Series M135i / M140i", "F20 / F40 / F70"}, {"2 Series Gran Coupé", "F44"},
				{"3 Series Touring / 330e", "F31 / G21"}, {"4 Series Gran Coupé", "F36 / G26"},
				{"5 Series 540i / 545e", "G30 / G60"}, {"X3 M40i / X4 M40d", "G01 / G02"},
				{"X5 xDrive45e / M50i", "G05"}, {"X6 M50i / M60i", "G06"},
			},
			engines: mkEng([]eng{
				{"B48B20 330e / 530e PHEV", "Hybrid", 292, "Bosch MG1CS201", "ZF 8HP51"},
				{"B58B30 40i / 45e / 50e", "Hybrid", 489, "Bosch MG1CS024 / MG1CS201", "ZF 8HP76"},
				{"N63B44TU3 M50i / M550i", "Gasoline", 530, "Bosch MG1CS201 (Dual)", "ZF 8HP76"},
				{"B47D20 18d / 20d / 25d", "Diesel", 231, "Bosch EDC17C50 / MD1CS001", "ZF 8HP50"},
				{"B57D30 30d / 40d Mild-Hybrid", "Diesel", 352, "Bosch MD1CP002 / MD1CP032", "ZF 8HP76"},
			}),
		},
		{
			brand:  "Mercedes-Benz",
			emblem: BrandEmblemSpec{"Mercedes-Benz", "MB", "star", 0x33, 0x41, 0x55, 0xE2, 0xE8, 0xF0},
			models: [][2]string{
				{"A-Class Sedan / CLA Shooting Brake", "V177 / X118"}, {"C-Class Estate / Coupé", "S205 / C205 / S206"},
				{"E-Class Coupé / All-Terrain", "C238 / S213 / W214"}, {"GLE Coupé / GLS Maybach", "C167 / X167"},
				{"GLC Coupé / AMG GLC 43/63", "C253 / C254"}, {"Sprinter 4x4 / Vito Tourer", "W907 / W447"},
			},
			engines: mkEng([]eng{
				{"M282 1.3T A180/A200", "Gasoline", 163, "Continental EMS3160 / Bosch MG1CP002", "7G-DCT"},
				{"M254 2.0T EQ Boost", "Hybrid", 258, "Bosch MG1CP002", "9G-Tronic"},
				{"M139l 2.0T AMG 43/63 E-Perf", "Hybrid", 421, "Bosch MG1CP002", "AMG Speedshift MCT 9G"},
				{"M176 4.0 V8 Biturbo 580", "Gasoline", 503, "Bosch MED17.7.5 / MG1CP002", "9G-Tronic"},
				{"OM654q / OM654M 2.0d", "Diesel", 200, "Bosch MD1CP001 / MD1CS006", "8G-DCT / 9G-Tronic"},
				{"OM656M 3.0d 450d", "Diesel", 367, "Bosch MD1CP001", "9G-Tronic"},
			}),
		},
		{
			brand:  "Scania / MAN / Iveco / DAF",
			emblem: BrandEmblemSpec{"Scania / MAN / Iveco / DAF", "HDV", "hex", 0x0F, 0x76, 0x6E, 0x99, 0xF6, 0xE4},
			models: [][2]string{
				{"MAN TGS / TGL / TGM", "D08 / D20 / D26"}, {"DAF XG / XG+ / XD", "MX-11 / MX-13"},
				{"New Holland T6 / T7 / T8", "FPT NEF / Cursor"}, {"Massey Ferguson 7S / 8S", "AGCO Power"},
				{"Caterpillar / Komatsu Excav.", "C7.1 / C9.3 / SAA6D"}, {"Deutz / Liebherr / JCB", "Stage IV / V"},
			},
			engines: mkEng([]eng{
				{"6.7L NEF / 8.7L Cursor 9", "Diesel", 315, "Bosch EDC17CV41 / MD1CE101", "AutoCommand CVT"},
				{"7.4L / 8.4L AGCO Power", "Diesel", 305, "Bosch EDC17CV54 / MD1CE100", "Dyna-VT"},
				{"10.8L MX-11 / 12.9L MX-13", "Diesel", 530, "Delphi ETC3 / PCX / Bosch MD1CE100", "ZF TraXon"},
				{"10.5L D20 / 12.4L D26 MAN", "Diesel", 510, "Bosch EDC17CV42 / MD1CE100", "TipMatic"},
				{"4.8L / 7.1L Industrial Stage V", "Diesel", 275, "Bosch EDC17CV52 / MD1CS069 / Perkins ECM", "Hydrostatic / Powershift"},
			}),
		},
		{
			brand:  "Audi",
			emblem: BrandEmblemSpec{"Audi", "OOOO", "rings", 0xDC, 0x26, 0x26, 0xE2, 0xE8, 0xF0},
			models: [][2]string{
				{"A3 Sportback / Sedan", "8V / 8Y"}, {"A4 Avant / S4 Avant", "B8 / B9"},
				{"A5 Sportback / Coupé", "8T / F5"}, {"A6 Avant / S6 Avant", "C7 / C8"},
				{"Q3 Sportback", "F3"}, {"Q5 Sportback / SQ5 TDI", "FY"},
			},
			engines: mkEng([]eng{
				{"1.5 TFSI 35 TFSI", "Gasoline", 150, "Bosch MG1CS011 / MG1CS111", "6MT / S-Tronic DQ200"},
				{"2.0 TFSI 40/45 TFSI Quattro", "Gasoline", 265, "Bosch MG1CS001 / MG1CS031", "S-Tronic DL382"},
				{"2.0 TDI 35/40 TDI", "Diesel", 204, "Bosch EDC17C74 / MD1CS004", "S-Tronic DL382"},
				{"3.0 V6 TDI 45/50 TDI", "Diesel", 286, "Bosch MD1CP004 / MD1CP014", "ZF 8HP55A"},
				{"1.4 / 2.0 TFSI e PHEV", "Hybrid", 367, "Bosch MG1CS001 / MG1CS011", "S-Tronic"},
			}),
		},
		{
			brand:  "Ford",
			emblem: BrandEmblemSpec{"Ford", "FRD", "oval", 0x1E, 0x40, 0xAF, 0xBF, 0xDB, 0xFE},
			models: [][2]string{
				{"Focus Turnier / Active", "Mk3 / Mk4"}, {"Fiesta Active / Van", "Mk7 / Mk8"},
				{"Ranger Wildtrak / Raptor", "P375 / P703"}, {"Transit / Tourneo Connect", "V408 / V761"},
				{"Mustang Mach 1 / Dark Horse", "S550 / S650"}, {"Explorer ST", "U625"},
			},
			engines: mkEng([]eng{
				{"1.0 EcoBoost mHEV", "Hybrid", 155, "Bosch MG1CS016", "6MT / 7DCT"},
				{"2.0 EcoBlue BiTurbo", "Diesel", 213, "Continental SID212 / SID212 Evo", "10R80"},
				{"3.0 V6 EcoBoost Raptor/ST", "Gasoline", 400, "Bosch MG1CS036", "10R80"},
				{"5.0 V8 Coyote Gen3/Gen4", "Gasoline", 500, "Bosch MG1CS019", "Tremec 6MT / 10R80"},
				{"2.5 Duratec PHEV", "Hybrid", 225, "Bosch MG1CS015", "e-CVT"},
			}),
		},
		{
			brand:  "Toyota / Lexus",
			emblem: BrandEmblemSpec{"Toyota / Lexus", "TOY", "oval", 0xB9, 0x1C, 0x1C, 0xF8, 0xFA, 0xFC},
			models: [][2]string{
				{"Yaris / Yaris Cross", "XP210"}, {"Highlander / Kluger", "XU70"},
				{"Land Cruiser Prado / 250", "J150 / J250"}, {"HiAce / GranAce", "H300"},
				{"Lexus ES / LS / LC", "XZ10 / XF50 / URZ100"}, {"Lexus UX / GX / TX", "ZA10 / J250"},
			},
			engines: mkEng([]eng{
				{"1.5 / 2.0 Dynamic Force Hybrid", "Hybrid", 196, "Denso Gen3 R7F701202", "e-CVT"},
				{"2.4T T24A-FTS Turbo / Hybrid MAX", "Hybrid", 367, "Denso Gen3 R7F701202", "8AT"},
				{"2.8 D-4D 1GD-FTV 48V", "Diesel", 204, "Denso Gen3 R7F701202", "6AT / 8AT"},
				{"3.4 V6 Twin-Turbo V35A-FTS", "Gasoline", 409, "Denso Gen3 R7F701202", "10AT"},
				{"5.0 V8 2UR-GSE", "Gasoline", 471, "Denso Gen2 / Gen3", "10AT"},
			}),
		},
		{
			brand:  "Peugeot / Citroën / DS",
			emblem: BrandEmblemSpec{"Peugeot / Citroën / DS", "PSA", "shield", 0x1E, 0x3A, 0x8A, 0x93, 0xC5, 0xFD},
			models: [][2]string{
				{"308 SW / 508 SW", "P5 / R8"}, {"4008 / C5 X", "E43"},
				{"Berlingo / Rifter / Spacetourer", "K9 / K0"}, {"Boxer / Jumper L3H2", "X250 / X290"},
				{"DS9 / DS4 Cross", "X83 / D41"},
			},
			engines: mkEng([]eng{
				{"1.2 PureTech Hybrid 48V", "Hybrid", 136, "Bosch MG1CS042 / Valeo VD56", "e-DCS6"},
				{"1.6 Plug-in Hybrid 225/300", "Hybrid", 300, "Bosch MG1CS042", "e-EAT8"},
				{"1.5 BlueHDi 100/130", "Diesel", 130, "Bosch MD1CS003", "6MT / EAT8"},
				{"2.0 BlueHDi 150/180", "Diesel", 180, "Delphi DCM6.2A / DCM7.1A", "6MT / EAT8"},
				{"2.2 BlueHDi 140/165/180", "Diesel", 180, "Delphi DCM7.1B / Bosch MD1CS069", "6MT / 8AT"},
			}),
		},
		{
			brand:  "Renault / Alpine",
			emblem: BrandEmblemSpec{"Renault / Alpine", "REN", "diamond", 0xCA, 0x8A, 0x04, 0xFE, 0xF0, 0x8A},
			models: [][2]string{
				{"Megane Estate / Conquest", "B95 / K95"}, {"Rafale / Espace VI", "DHN / RHN"},
				{"Symbioz / Koleos", "HZG"}, {"Trafic SpaceClass", "X82"},
				{"Master E-Tech / dCi", "X62 / XDD"},
			},
			engines: mkEng([]eng{
				{"1.2 E-Tech Full Hybrid", "Hybrid", 200, "Continental EMS3161 / Bosch MG1CS042", "Multi-Mode"},
				{"1.3 TCe 140/160", "Gasoline", 160, "Continental EMS3160 / EMS3161", "6MT / EDC7"},
				{"1.5 Blue dCi 115", "Diesel", 115, "Bosch MD1CS006 / Continental SID321", "6MT / EDC7"},
				{"2.0 Blue dCi 150/170", "Diesel", 170, "Bosch MD1CS006 / MD1CS016", "6MT / EDC6"},
				{"2.3 dCi Twin-Turbo 165/180", "Diesel", 180, "Continental SID310 / SID321", "6MT / AMT"},
			}),
		},
		{
			brand:  "Hyundai / Kia",
			emblem: BrandEmblemSpec{"Hyundai / Kia", "H-K", "oval", 0x03, 0x69, 0xA1, 0x7D, 0xD3, 0xFC},
			models: [][2]string{
				{"i20 / Bayon / Rio", "BC3 / YB"}, {"Tucson PHEV / Sportage HEV", "NX4 / NQ5"},
				{"Sorento PHEV / Santa Fe HEV", "MQ4 / MX5"}, {"XCeed / Niro", "CD / SG2"},
				{"Genesis GV80 / G90", "JX1 / RS4"},
			},
			engines: mkEng([]eng{
				{"1.0 T-GDI 48V", "Hybrid", 120, "Bosch MG1CS092 / Kefico CPEGD2", "6iMT / 7DCT"},
				{"1.6 T-GDI HEV / PHEV", "Hybrid", 265, "Continental SIM2K-250 / Kefico CPEGD3", "6AT"},
				{"2.5 T-GDI / 3.5T Genesis", "Gasoline", 380, "Continental SIM2K-305", "8AT"},
				{"1.6 CRDi 48V", "Diesel", 136, "Bosch MD1CS012", "7DCT"},
				{"2.2 CRDi Smartstream", "Diesel", 202, "Bosch MD1CS012", "8DCT / 8AT"},
			}),
		},
	}
}
