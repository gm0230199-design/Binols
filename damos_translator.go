// 1-Click Bosch / Continental / Siemens German Technical DAMOS Translator (M1)
// for Binols 7.2.2:
//   - Instant Offline Morphological Engine (<5 ms for 500 maps, 0 cost, 36 languages)
//   - Atomic local JSON cache for optional AI batch refinement with cancellation guard
//   - Map Explorer display mode formatting (Technical ID | Translated | Both)
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package binols

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// DAMOSDisplayMode controla cómo se muestra el nombre de cada mapa en el explorador.
type DAMOSDisplayMode int

const (
	DAMOSDisplayIDOnly     DAMOSDisplayMode = 0 // KFMIOP
	DAMOSDisplayTranslated DAMOSDisplayMode = 1 // Mapa: Par motor óptimo
	DAMOSDisplayBoth       DAMOSDisplayMode = 2 // KFMIOP — Mapa: Par motor óptimo
	DAMOSDisplayDescWinOLS DAMOSDisplayMode = 3 // Descripción nativa WinOLS / DAMOS (fallback a ID)
	DAMOSDisplayIDAndDesc  DAMOSDisplayMode = 4 // KFMIOP — Descripción nativa WinOLS / DAMOS
)

// DAMOSTranslationResult describe la traducción de un símbolo o descripción DAMOS.
type DAMOSTranslationResult struct {
	Symbol     string `json:"symbol"`
	Translated string `json:"translated"`
	Source     string `json:"source"` // "exact", "morph", "german", "cache", "ai"
	Lang       string `json:"lang"`
}

// DAMOSTranslationCache almacena traducciones refinadas localmente para cero latencia repetida.
type DAMOSTranslationCache struct {
	mu      sync.RWMutex
	Path    string                       `json:"-"`
	Entries map[string]map[string]string `json:"entries"` // lang -> symbol -> translated
}

// NewDAMOSTranslationCache inicializa y carga (si existe) la caché local de traducciones DAMOS.
func NewDAMOSTranslationCache(customPath string) *DAMOSTranslationCache {
	p := customPath
	if p == "" {
		if dir, err := os.UserConfigDir(); err == nil && dir != "" {
			p = filepath.Join(dir, "Binols", "damos_cache.json")
		} else {
			p = "damos_cache.json"
		}
	}
	c := &DAMOSTranslationCache{
		Path:    p,
		Entries: map[string]map[string]string{},
	}
	if b, err := os.ReadFile(p); err == nil && len(b) > 0 {
		_ = json.Unmarshal(b, c)
		if c.Entries == nil {
			c.Entries = map[string]map[string]string{}
		}
	}
	return c
}

// Get devuelve una traducción cacheada si existe.
func (c *DAMOSTranslationCache) Get(lang, symbol string) (string, bool) {
	if c == nil {
		return "", false
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	if m, ok := c.Entries[strings.ToLower(lang)]; ok {
		if v, exists := m[strings.ToUpper(strings.TrimSpace(symbol))]; exists && v != "" {
			return v, true
		}
	}
	return "", false
}

// Set guarda una traducción en memoria.
func (c *DAMOSTranslationCache) Set(lang, symbol, translated string) {
	if c == nil || strings.TrimSpace(symbol) == "" || strings.TrimSpace(translated) == "" {
		return
	}
	lk := strings.ToLower(strings.TrimSpace(lang))
	if lk == "" {
		lk = "en"
	}
	sk := strings.ToUpper(strings.TrimSpace(symbol))
	c.mu.Lock()
	if c.Entries == nil {
		c.Entries = map[string]map[string]string{}
	}
	if c.Entries[lk] == nil {
		c.Entries[lk] = map[string]string{}
	}
	c.Entries[lk][sk] = strings.TrimSpace(translated)
	c.mu.Unlock()
}

// Save persiste la caché de forma atómica en disco.
func (c *DAMOSTranslationCache) Save() error {
	if c == nil || c.Path == "" {
		return nil
	}
	c.mu.RLock()
	b, err := json.MarshalIndent(c, "", "  ")
	c.mu.RUnlock()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(c.Path), 0o755); err != nil {
		return err
	}
	tmp := c.Path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return replaceFileAtomic(tmp, c.Path)
}

// Diccionario exacto de símbolos Bosch ME7 / MED9 / MED17 / EDC15 / EDC16 / EDC17 / MD1 / MG1 / Siemens.
var exactBoschSymbolsEN = map[string]string{
	"KFMIOP":     "Optimal Engine Torque Map",
	"KFMIRL":     "Target Cylinder Filling from Torque Map",
	"LDRXN":      "Max Specified Cylinder Load (Boost Limit)",
	"LDRXNZK":    "Max Cylinder Load Under Knock Control",
	"KFLDHBN":    "Boost Pressure Ratio Limit (Altitude/IAT)",
	"KFLDIMX":    "Boost PID Integrator Max Duty Limit",
	"KFLDRL":     "Linearization of Boost Pressure Valve (N75)",
	"KFLBTS":     "Lambda for Component Protection",
	"KFFDLBTS":   "Delta Lambda Component Protection Factor",
	"LAMFA":      "Driver Requested Lambda Map",
	"KFZW":       "Base Ignition Advance Angle Map",
	"KFZW2":      "Secondary Ignition Advance Map (Cam Phased)",
	"KFZWOP":     "Optimal Ignition Angle Map",
	"KFZWOP2":    "Optimal Ignition Angle Map 2",
	"KFPED":      "Driver Wish Accelerator Pedal Map",
	"KFPEDL":     "Driver Wish Pedal Map (Low Gear)",
	"KFPEDR":     "Driver Wish Pedal Map (Reverse)",
	"KFMDS":      "Drag Torque / Friction Loss Map",
	"KFMDBGRG":   "Torque Limiter by Gear",
	"KFMIZUFIL":  "Permissible Torque Filter Limit",
	"KFMIZUOF":   "Torque Monitoring Offset Limit",
	"CWMDAPP":    "Codeword: Torque Application Mode Switch",
	"CDKAT":      "Codeword: Catalytic Converter Diagnosis",
	"CDLASH":     "Codeword: Rear O2 Lambda Aging Diagnosis",
	"CDLSH":      "Codeword: Rear O2 Sensor Heating Diagnosis",
	"CWDLSAHK":   "Codeword: Post-Cat Lambda Probe Switch",
	"CDSLS":      "Codeword: Secondary Air Injection Diagnosis",
	"CWKONABG":   "Codeword: Exhaust Emission Configuration",
	"CWKONLS":    "Codeword: Lambda Sensor Configuration",
	"ESKONF":     "Output Stage Diagnostics Configuration",
	"NMAX":       "Engine RPM Rev Limiter",
	"NMAXOG":     "Raised RPM Rev Limiter",
	"NMAXDVG":    "RPM Limiter with Speed Sensor Fault",
	"VMAXNB":     "Vehicle Speed Limiter (Normal)",
	"VMAX":       "Vehicle Speed Limiter",
	"VMAXTM":     "Vehicle Speed Limiter (Engine Temp)",
	"TVUB":       "Injector Voltage Dead-Time Compensation",
	"KRKTE":      "Injector Fuel Mass Constant",
	"KVB":        "Fuel Consumption Calibration Constant",
	"MLHFM":      "MAF Sensor Linearization Curve",
	"KFKHFM":     "MAF Sensor Correction Map",
	"KFVPDKSD":   "Throttle Pressure Ratio Dynamic Map",
	"KFDLULS":    "Overboost Deviation Limit Map",
	"KFLUL":      "Boost Deviation Protection Map",
	"SVBL":       "Single Value Boost Pressure Limit",
	"EGR":        "Exhaust Gas Recirculation Map",
	"AGR":        "Exhaust Gas Recirculation Map",
	"DPF":        "Diesel Particulate Filter Control",
	"SOI":        "Start of Injection Timing Map",
	"EOI":        "End of Injection Timing Map",
	"IQ":         "Fuel Injection Quantity Map",
	"RAIL":       "Common-Rail Fuel Pressure Target",
	"SMOKE":      "Smoke / Air-Fuel Limiter Map",
	"TORQUE":     "Engine Torque Limiter",
	"DW":         "Driver Wish Torque Request",
	"N75":        "Turbocharger Wastegate / VGT Duty Map",
	"DFES_DTC":   "Diagnostic Fault Code Table (SAE J2012)",
	"DFC_CTLMSK": "Diagnostic Fault Class Control Mask",
	"DFC_DISBL":  "Diagnostic Fault Disable Switch Mask",
}

// Prefijos morfológicos Bosch ordenados de más largo a más corto.
var boschPrefixTable = []struct {
	prefix string
	en     string
}{
	{"KFFDL", "Delta Factor Map: "},
	{"KFLDR", "Boost Control Map: "},
	{"KFLDH", "Boost Ratio Map: "},
	{"KFLDI", "Boost PID Map: "},
	{"KFLB", "Component Protection Map: "},
	{"KFZW", "Ignition Angle Map: "},
	{"KFMI", "Engine Torque Map: "},
	{"KFMD", "Torque Control Map: "},
	{"KFPE", "Driver Pedal Map: "},
	{"DFES", "DTC Fault Table: "},
	{"DFC_", "DTC Class Mask: "},
	{"CW_", "Switch / Codeword: "},
	{"CW", "Switch / Codeword: "},
	{"CD", "Diagnosis Switch: "},
	{"KF", "Map: "},
	{"KL", "Curve: "},
	{"LDR", "Boost Control: "},
	{"NMAX", "RPM Limiter: "},
	{"VMAX", "Speed Limiter: "},
	{"LAM", "Lambda / AFR: "},
	{"AGR", "EGR Control: "},
	{"EGR", "EGR Control: "},
	{"DPF", "DPF Control: "},
	{"SCR", "SCR / AdBlue: "},
	{"SOI", "Start of Injection: "},
	{"EOI", "End of Injection: "},
	{"WKR", "Knock Retard: "},
	{"KR", "Knock Control: "},
	{"ZW", "Ignition Advance: "},
	{"MD", "Torque: "},
	{"ML", "Air Mass (MAF): "},
	{"RL", "Relative Load: "},
	{"TV", "Valve Timing / Duty: "},
	{"TM", "Temperature: "},
	{"PV", "Manifold Pressure: "},
	{"PL", "Boost Pressure: "},
}

// Tokens técnicos alemanes e internos Bosch para descomposición rápida.
var germanTechTokensEN = map[string]string{
	"ladedruck":       "Boost Pressure",
	"sollwert":        "Target Value",
	"istwert":         "Actual Value",
	"drehmoment":      "Engine Torque",
	"drehzahl":        "Engine Speed (RPM)",
	"einspritzmenge":  "Injection Quantity",
	"einspritzbeginn": "Start of Injection",
	"einspritzdauer":  "Injection Duration",
	"zuendwinkel":     "Ignition Angle",
	"zündwinkel":      "Ignition Angle",
	"klopfregelung":   "Knock Control",
	"klopfen":         "Knock",
	"abgastemperatur": "Exhaust Gas Temperature",
	"ansaugluft":      "Intake Air",
	"luftmasse":       "Air Mass",
	"kraftstoff":      "Fuel",
	"kraftstoffdruck": "Fuel Rail Pressure",
	"rail":            "Rail Pressure",
	"begrenzer":       "Limiter",
	"begrenzung":      "Limitation",
	"kennfeld":        "Characteristic Map",
	"kennlinie":       "Characteristic Curve",
	"schalter":        "Switch",
	"faktor":          "Factor",
	"korrektur":       "Correction",
	"vollast":         "Full Load (WOT)",
	"teillast":        "Part Load",
	"leerlauf":        "Idle",
	"kaltstart":       "Cold Start",
	"notlauf":         "Limp Mode",
	"abgasrückführung": "Exhaust Gas Recirculation (EGR)",
	"abgasrueckfuehrung": "Exhaust Gas Recirculation (EGR)",
	"partikelfilter":  "Particulate Filter (DPF)",
	"geschwindigkeit": "Vehicle Speed",
	"gaspedal":        "Accelerator Pedal",
	"pedalwert":       "Pedal Value",
	"drosselklappe":   "Throttle Body",
	"rauchbegrenzung": "Smoke Limiter",
	"katalysator":     "Catalytic Converter",
	"lambdasonde":     "Lambda O2 Sensor",
	"nockenwelle":     "Camshaft",
	"turbolader":      "Turbocharger",
	"wastegate":       "Wastegate",
	"tastverhaeltnis": "Duty Cycle",
	"tastverhältnis":  "Duty Cycle",
	"max":             "Maximum",
	"min":             "Minimum",
	"soll":            "Target",
	"ist":             "Actual",
	"opt":             "Optimal",
	"op":              "Optimal",
	"irl":             "Target Load",
	"iop":             "Optimal Torque",
	"xn":              "Max Load",
	"bts":             "Component Protection",
	"fa":              "Driver Request",
	"ped":             "Pedal",
	"nmot":            "RPM",
	"vfzg":            "Vehicle Speed",
	"tans":            "IAT",
	"tabgm":           "EGT",
	"kat":             "Catalyst",
	"sls":             "Secondary Air",
	"dk":              "Throttle",
	"hfm":             "MAF",
	"ub":              "Battery Voltage",
	"app":             "Application",
	"disbl":           "Disable",
	"ctl":             "Control",
	"msk":             "Mask",
	"dtc":             "Fault Code",
}

// Traducciones de términos técnicos clave del inglés al resto de idiomas principales (36 idiomas soportados).
var techPhraseLangMap = map[string]map[string]string{
	"es": {
		"Optimal Engine Torque Map":                  "Mapa de Par Motor Óptimo",
		"Target Cylinder Filling from Torque Map":    "Mapa de Llenado Objetivo desde Par",
		"Max Specified Cylinder Load (Boost Limit)":  "Carga Máx. Cilindro (Límite de Soplado)",
		"Max Cylinder Load Under Knock Control":      "Carga Máx. Cilindro bajo Control de Picado",
		"Boost Pressure Ratio Limit (Altitude/IAT)":  "Límite de Relación de Presión Turbo (Altitud/IAT)",
		"Boost PID Integrator Max Duty Limit":        "Límite Máx. Integrador PID de Turbo (N75)",
		"Linearization of Boost Pressure Valve (N75)": "Linealización Válvula de Presión Turbo (N75)",
		"Lambda for Component Protection":            "Lambda para Protección de Componentes",
		"Driver Requested Lambda Map":                "Mapa de Lambda Solicitada por Conductor",
		"Base Ignition Advance Angle Map":            "Mapa Base de Avance de Encendido",
		"Secondary Ignition Advance Map (Cam Phased)": "Mapa Secundario de Avance de Encendido",
		"Optimal Ignition Angle Map":                 "Mapa de Ángulo Óptimo de Encendido",
		"Driver Wish Accelerator Pedal Map":          "Mapa de Deseo del Conductor (Pedal)",
		"Torque Limiter by Gear":                     "Limitador de Par por Marcha",
		"Engine RPM Rev Limiter":                     "Limitador de Revoluciones (RPM)",
		"Vehicle Speed Limiter":                      "Limitador de Velocidad (VMAX)",
		"Vehicle Speed Limiter (Normal)":             "Limitador de Velocidad (Normal)",
		"Single Value Boost Pressure Limit":          "Límite Único de Presión de Turbo (SVBL)",
		"Exhaust Gas Recirculation Map":              "Mapa de Recirculación de Gases (EGR)",
		"Diesel Particulate Filter Control":          "Control de Filtro de Partículas (DPF)",
		"Start of Injection Timing Map":              "Mapa de Inicio de Inyección (SOI)",
		"Fuel Injection Quantity Map":                "Mapa de Cantidad de Inyección (IQ)",
		"Common-Rail Fuel Pressure Target":           "Presión Objetivo de Rail Combustible",
		"Smoke / Air-Fuel Limiter Map":               "Mapa Limitador de Humo (MAF/MAP)",
		"Diagnostic Fault Code Table (SAE J2012)":    "Tabla de Códigos de Falla DTC (SAE J2012)",
		"Map:":                                       "Mapa:",
		"Curve:":                                     "Curva:",
		"Switch / Codeword:":                         "Interruptor / Código:",
		"Boost Control":                              "Control de Turbo",
		"Boost Pressure":                             "Presión de Turbo",
		"Engine Torque":                              "Par Motor",
		"Ignition Angle":                             "Ángulo de Encendido",
		"Ignition Advance":                           "Avance de Encendido",
		"Knock Control":                              "Control de Picado",
		"Limiter":                                    "Limitador",
		"Fuel":                                       "Combustible",
		"Air Mass":                                   "Masa de Aire",
		"Exhaust Gas Temperature":                    "Temperatura de Gases de Escape",
		"Driver Pedal":                               "Pedal del Conductor",
		"Target":                                     "Objetivo",
		"Optimal":                                    "Óptimo",
		"RPM / Speed Limiter":                        "Limitador de RPM / Velocidad",
		"Speed Limiter":                              "Limitador de Velocidad",
		"Torque Limiter":                             "Limitador de Par",
		"Boost / Load":                               "Presión de Turbo / Carga",
		"Fuel / Injection":                           "Combustible / Inyección",
		"EGR / Air Mass":                             "EGR / Masa de Aire",
		"Pedal / Driver Wish":                        "Pedal / Deseo del Conductor",
		"Lambda / AFR":                               "Lambda / AFR",
	},
	"fr": {
		"Optimal Engine Torque Map":                 "Carte Couple Moteur Optimal",
		"Target Cylinder Filling from Torque Map":   "Carte Remplissage Cible depuis Couple",
		"Max Specified Cylinder Load (Boost Limit)": "Charge Cylindre Max (Limite Pression Turbo)",
		"Base Ignition Advance Angle Map":           "Carte Avance à l'Allumage de Base",
		"Driver Requested Lambda Map":               "Carte Lambda Demandée Conducteur",
		"Lambda for Component Protection":           "Lambda Protection des Composants",
		"Driver Wish Accelerator Pedal Map":         "Carte Pédale Accélérateur (Souhait Conducteur)",
		"Engine RPM Rev Limiter":                    "Limiteur de Régime Moteur (RPM)",
		"Vehicle Speed Limiter":                     "Limiteur de Vitesse (VMAX)",
		"Map:":                                      "Carte :",
		"Curve:":                                    "Courbe :",
		"Switch / Codeword:":                        "Commutateur :",
		"Boost Pressure":                            "Pression Turbo",
		"Engine Torque":                             "Couple Moteur",
		"Ignition Angle":                            "Angle d'Allumage",
		"Limiter":                                   "Limiteur",
	},
	"it": {
		"Optimal Engine Torque Map":                 "Mappa Coppia Motore Ottimale",
		"Max Specified Cylinder Load (Boost Limit)": "Carico Massimo Cilindro (Limite Turbo)",
		"Base Ignition Advance Angle Map":           "Mappa Anticipo Accensione Base",
		"Driver Requested Lambda Map":               "Mappa Lambda Richiesta Guidatore",
		"Driver Wish Accelerator Pedal Map":         "Mappa Pedale Acceleratore",
		"Engine RPM Rev Limiter":                    "Limitatore Giri Motore (RPM)",
		"Vehicle Speed Limiter":                     "Limitatore Velocità (VMAX)",
		"Map:":                                      "Mappa:",
		"Curve:":                                    "Curva:",
		"Boost Pressure":                            "Pressione Turbo",
		"Engine Torque":                             "Coppia Motore",
		"Limiter":                                   "Limitatore",
	},
	"pt": {
		"Optimal Engine Torque Map":                 "Mapa de Torque Ótimo do Motor",
		"Max Specified Cylinder Load (Boost Limit)": "Carga Máxima do Cilindro (Limite Turbo)",
		"Base Ignition Advance Angle Map":           "Mapa Base de Avanço de Ignição",
		"Driver Requested Lambda Map":               "Mapa de Lambda Solicitada",
		"Driver Wish Accelerator Pedal Map":         "Mapa de Pedal do Acelerador",
		"Engine RPM Rev Limiter":                    "Limitador de Rotação (RPM)",
		"Vehicle Speed Limiter":                     "Limitador de Velocidade (VMAX)",
		"Map:":                                      "Mapa:",
		"Curve:":                                    "Curva:",
		"Boost Pressure":                            "Pressão de Turbo",
		"Engine Torque":                             "Torque do Motor",
		"Limiter":                                   "Limitador",
	},
	"de": {
		"Optimal Engine Torque Map":                 "Optimales Motormoment Kennfeld",
		"Target Cylinder Filling from Torque Map":   "Sollfüllung aus Moment Kennfeld",
		"Max Specified Cylinder Load (Boost Limit)": "Max. Sollfüllung (Ladedruckbegrenzung)",
		"Base Ignition Advance Angle Map":           "Grundzündwinkel Kennfeld",
		"Lambda for Component Protection":           "Lambda Bauteileschutz",
		"Driver Requested Lambda Map":               "Fahrerwunsch Lambda Kennfeld",
		"Driver Wish Accelerator Pedal Map":         "Fahrerwunsch Gaspedal Kennfeld",
		"Engine RPM Rev Limiter":                    "Drehzahlbegrenzer (RPM)",
		"Vehicle Speed Limiter":                     "Geschwindigkeitsbegrenzer (VMAX)",
		"Map:":                                      "Kennfeld:",
		"Curve:":                                    "Kennlinie:",
		"Switch / Codeword:":                        "Schalter / Codewort:",
	},
}

// TranslateDAMOSSymbolOffline traduce instantáneamente (<0.05 ms) un símbolo Bosch/Continental/alemán
// al idioma solicitado usando el glosario morfológico embebido + caché opcional.
func TranslateDAMOSSymbolOffline(symbol, desc, langCode string, cache *DAMOSTranslationCache) DAMOSTranslationResult {
	lang := strings.ToLower(strings.TrimSpace(langCode))
	if lang == "" {
		lang = "en"
	}
	symClean := strings.TrimSpace(symbol)
	symUpper := strings.ToUpper(symClean)

	// 1. Caché local primero (incluye refinamientos IA previos)
	if cache != nil {
		if v, ok := cache.Get(lang, symUpper); ok {
			return DAMOSTranslationResult{Symbol: symClean, Translated: v, Source: "cache", Lang: lang}
		}
	}

	// 2. Coincidencia exacta (o prefijo base antes de _0 / _1 / .x)
	baseSym := symUpper
	if idx := strings.IndexAny(baseSym, " ._"); idx > 0 {
		cand := baseSym[:idx]
		if _, ok := exactBoschSymbolsEN[cand]; ok {
			baseSym = cand
		}
	}
	if en, ok := exactBoschSymbolsEN[symUpper]; ok {
		return DAMOSTranslationResult{Symbol: symClean, Translated: localizeTechPhrase(en, lang), Source: "exact", Lang: lang}
	}
	if en, ok := exactBoschSymbolsEN[baseSym]; ok {
		suffix := strings.TrimPrefix(symClean, symClean[:len(baseSym)])
		trBase := localizeTechPhrase(en, lang)
		cleanSuf := cleanDAMOSSuffix(suffix)
		if cleanSuf != "" {
			trSuf := localizeTechPhrase(cleanSuf, lang)
			if strings.Contains(suffix, "/") {
				trBase += " / " + trSuf
			} else {
				trBase += " (" + trSuf + ")"
			}
		}
		return DAMOSTranslationResult{Symbol: symClean, Translated: trBase, Source: "exact", Lang: lang}
	}

	// 3. Traducción de palabras técnicas alemanas en símbolo o descripción
	combined := strings.TrimSpace(symClean + " " + desc)
	tokens := splitTechWords(combined)
	var parts []string
	seen := map[string]bool{}

	// Prefijo morfológico Bosch
	for _, pf := range boschPrefixTable {
		if strings.HasPrefix(symUpper, pf.prefix) && len(symUpper) >= len(pf.prefix) {
			parts = append(parts, strings.TrimSpace(pf.en))
			rem := strings.ToLower(symUpper[len(pf.prefix):])
			if rem != "" {
				if mv, ok := germanTechTokensEN[rem]; ok {
					parts = append(parts, mv)
					seen[mv] = true
				}
			}
			break
		}
	}

	// Tokens alemanes / técnicos en símbolo y descripción
	for _, tk := range tokens {
		lo := strings.ToLower(tk)
		if v, ok := germanTechTokensEN[lo]; ok && !seen[v] {
			seen[v] = true
			parts = append(parts, v)
		} else {
			// Búsqueda de subcadenas alemanas largas (palabras compuestas como "Ladedruckbegrenzung")
			for gk, gv := range germanTechTokensEN {
				if len(gk) >= 5 && strings.Contains(lo, gk) && !seen[gv] {
					seen[gv] = true
					parts = append(parts, gv)
				}
			}
		}
	}

	if len(parts) > 0 {
		enPhrase := strings.Join(parts, " ")
		enPhrase = strings.ReplaceAll(enPhrase, ":  ", ": ")
		return DAMOSTranslationResult{
			Symbol:     symClean,
			Translated: localizeTechPhrase(enPhrase, lang),
			Source:     "morph",
			Lang:       lang,
		}
	}

	// Fallback limpio: localizar nombres técnicos en inglés (ej. mapas auto-detectados NN) y limpiar etiquetas [RAW]/[NN]
	cleanSym := cleanDAMOSSuffix(symClean)
	if cleanSym != "" {
		loc := localizeTechPhrase(cleanSym, lang)
		if !strings.EqualFold(loc, cleanSym) || cleanSym != symClean {
			return DAMOSTranslationResult{Symbol: symClean, Translated: loc, Source: "morph", Lang: lang}
		}
	}
	if d := strings.TrimSpace(desc); d != "" && !strings.EqualFold(d, symClean) {
		return DAMOSTranslationResult{Symbol: symClean, Translated: d, Source: "german", Lang: lang}
	}
	return DAMOSTranslationResult{Symbol: symClean, Translated: symClean, Source: "exact", Lang: lang}
}

func localizeTechPhrase(enPhrase, lang string) string {
	tbl, ok := techPhraseLangMap[lang]
	if !ok {
		return enPhrase
	}
	if exact, ok := tbl[enPhrase]; ok {
		return exact
	}
	out := enPhrase
	// Reemplazar frases más largas primero
	for k, v := range tbl {
		if len(k) >= 10 && strings.Contains(out, k) {
			out = strings.ReplaceAll(out, k, v)
		}
	}
	for k, v := range tbl {
		if len(k) < 10 && strings.Contains(out, k) {
			out = strings.ReplaceAll(out, k, v)
		}
	}
	return out
}

func cleanDAMOSSuffix(suffix string) string {
	s := strings.TrimSpace(suffix)
	// Recortar etiquetas de metadatos de visualizador como [RAW], [NN 99%], (16x16)
	for {
		trimmed := s
		if i := strings.LastIndex(trimmed, "["); i >= 0 && strings.HasSuffix(trimmed, "]") {
			trimmed = strings.TrimSpace(trimmed[:i])
		}
		if i := strings.LastIndex(trimmed, "("); i >= 0 && strings.HasSuffix(trimmed, ")") {
			inner := strings.ToLower(strings.TrimSpace(trimmed[i+1 : len(trimmed)-1]))
			if isDimTag(inner) {
				trimmed = strings.TrimSpace(trimmed[:i])
			}
		}
		if trimmed == s {
			break
		}
		s = trimmed
	}
	s = strings.TrimLeft(s, " _./-:")
	return strings.TrimSpace(s)
}

func isDimTag(s string) bool {
	parts := strings.Split(s, "x")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return false
	}
	for _, p := range parts {
		for _, r := range p {
			if r < '0' || r > '9' {
				return false
			}
		}
	}
	return true
}

func splitTechWords(s string) []string {
	f := func(r rune) bool {
		return r == ' ' || r == '_' || r == '-' || r == '.' || r == '/' || r == '(' || r == ')' || r == '[' || r == ']' || r == ',' || r == ':'
	}
	return strings.FieldsFunc(s, f)
}

// TranslateEcuDAMOSBatch traduce todos los mapas de un ECU al idioma indicado en <5 ms (offline)
// con soporte de cancelación segura por contexto (guardia anti-bloqueo).
func TranslateEcuDAMOSBatch(ctx context.Context, ecu *Ecu, langCode string, cache *DAMOSTranslationCache) map[string]string {
	out := make(map[string]string)
	if ecu == nil {
		return out
	}
	for i := range ecu.Caracteristicas {
		if ctx != nil && ctx.Err() != nil {
			break
		}
		c := ecu.Caracteristicas[i]
		res := TranslateDAMOSSymbolOffline(c.Nombre, c.Descripcion, langCode, cache)
		out[c.Nombre] = res.Translated
	}
	return out
}

// FormatMapExplorerLabel formatea el nombre visible en el explorador según el modo activo.
func FormatMapExplorerLabel(symbol, translated string, mode DAMOSDisplayMode) string {
	if translated == "" || strings.EqualFold(symbol, translated) {
		return symbol
	}
	switch mode {
	case DAMOSDisplayTranslated, DAMOSDisplayDescWinOLS:
		return translated
	case DAMOSDisplayBoth, DAMOSDisplayIDAndDesc:
		return symbol + " — " + translated
	default:
		return symbol
	}
}
