// Clean-room pure-Go CJK (GBK/GB18030, Shift_JIS, EUC-KR) + Windows-1252 decoder
// for legacy WinOLS (.ols / .kp) map names and descriptions (zero external deps).
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package binols

import (
	"strings"
	"unicode/utf8"
)

// win1252Extra mapea 0x80..0x9F de Windows-1252 a sus puntos de código Unicode exactos.
var win1252Extra = [32]rune{
	0x20AC, 0x0081, 0x201A, 0x0192, 0x201E, 0x2026, 0x2020, 0x2021,
	0x02C6, 0x2030, 0x0160, 0x2039, 0x0152, 0x008D, 0x017D, 0x008F,
	0x0090, 0x2018, 0x2019, 0x201C, 0x201D, 0x2022, 0x2013, 0x2014,
	0x02DC, 0x2122, 0x0161, 0x203A, 0x0153, 0x009D, 0x017E, 0x0178,
}

// gbkAutoTable cubre símbolos y caracteres automotrices/técnicos GBK muy frecuentes en mapas ECU chinos.
var gbkAutoTable = map[uint16]rune{
	0xA1A1: '　', 0xA1A2: '、', 0xA1A3: '。', 0xA3A8: '（', 0xA3A9: '）', 0xA3AC: '，', 0xA3BA: '：',
	0xC5E7: '喷', 0xD3CD: '油', 0xC1BF: '量', 0xB5E3: '点', 0xBBF0: '火', 0xBDC7: '角',
	0xD4F6: '增', 0xD1B9: '压', 0xC1A6: '力', 0xC5A4: '扭', 0xBED8: '矩', 0xD7AA: '转',
	0xCBD9: '速', 0xB8BA: '负', 0xBAC9: '荷', 0xBDDA: '节', 0xC6F8: '气', 0xC3C5: '门',
	0xBDF8: '进', 0xC5C5: '排', 0xCBAE: '水', 0xCEC2: '温', 0xB6C8: '度', 0xCFDE: '限',
	0xD6C6: '制', 0xB1A3: '保', 0xBBA4: '护', 0xD5EF: '诊', 0xB6CF: '断', 0xBFD5: '空',
	0xC1F7: '流', 0xD0DE: '修', 0xD5FD: '正', 0xC4BF: '目', 0xB1EA: '标', 0xBBF9: '基',
	0xD7BC: '准', 0xD7EE: '最', 0xB4F3: '大', 0xD0A1: '小', 0xCFB5: '系', 0xCAFD: '数',
	0xBFAA: '开', 0xB9D8: '关', 0xB7A2: '发', 0xB6AF: '动', 0xBBFA: '机', 0xB9A6: '功',
	0xC2CA: '率', 0xB5A1: '档', 0xCEBB: '位', 0xB3B5: '车', 0xC8BC: '燃', 0xC1CF: '料',
	0xD4A4: '预', 0xBFE3: '控', 0xB1C8: '比', 0xD1F5: '氧', 0xB4AB: '传', 0xB8D0: '感',
	0xC6F7: '器', 0xC3B9: '媒', 0xC2F6: '脉', 0xBFED: '宽', 0xD5BC: '占', 0xB5CD: '低',
	0xB8DF: '高', 0xD6D0: '中', 0xC0E4: '冷', 0xC6F4: '启', 0xB5A2: '当',
	0xB1AC: '爆', 0xD5F0: '震', 0xCDE3: '退', 0xB3D9: '迟',
	0xCCA8: '台', 0xBCEB: '检', 0xB2E2: '测', 0xB5F7: '调', 0xB5C4: '的', 0xB2CE: '参',
	0xD6B5: '值', 0xB1ED: '表', 0xCDFC: '弯', 0xC7FA: '曲', 0xCFDF: '线',
}

// sjisAutoKanji cubre kanjis técnicos frecuentes en mapas ECU japoneses (Denso/Hitachi/Toyota/Nissan/Subaru).
var sjisAutoKanji = map[uint16]rune{
	0x9452: '燃', 0x97BF: '料', 0x95AC: '噴', 0x8ECB: '射', 0x97CA: '量', 0x935F: '点',
	0x89CE: '火', 0x8E9E: '時', 0x8AFA: '期', 0x89F1: '回', 0x935D: '転', 0x9094: '数',
	0x9589: '負', 0x89D7: '荷', 0x88B3: '圧', 0x97CD: '力', 0x89B7: '温', 0x9378: '度',
	0x9085: '水', 0x8B7A: '吸', 0x8B43: '気', 0x9472: '排', 0x90A7: '制', 0x8CE4: '御',
	0x95E2: '補', 0x90B3: '正', 0x96DA: '目', 0x9557: '標', 0x8AEE: '基', 0x8F80: '準',
	0x8DC5: '最', 0x91E5: '大', 0x8FAC: '小', 0x8CE0: '限', 0x91AC: '速',
	0x8ED4: '車', 0x8A4A: '開', 0x8260: 'Ａ', 0x8140: '　',
}

// eucKrAutoTable cubre sílabas Hangul y términos frecuentes en mapas ECU coreanos (Hyundai/Kia Kefico/SIM2K).
var eucKrAutoTable = map[uint16]rune{
	0xBFE2: '연', 0xB7E1: '료', 0xBAFC: '분', 0xBBE7: '사', 0xB7AE: '량', 0xC1A1: '점',
	0xC8AD: '화', 0xBDC3: '시', 0xB1E2: '기', 0xBACF: '부', 0xBECA: '압', 0xB7C2: '력',
	0xBFC2: '온', 0xB5B5: '도', 0xC5E4: '토', 0xC5A9: '크', 0xB8F0: '목', 0xC7A5: '표',
	0xC1A6: '제', 0xBEEE: '어', 0xC3D6: '최', 0xB4EB: '대', 0xB8CA: '소', 0xBCAD: '속',
	0xB0A2: '각', 0xB9E4: '맵', 0xC3E2: '출',
}

// decodeShiftJIS intenta decodificar una secuencia Shift_JIS (ASCII + half-width katakana + hiragana/katakana + kanji).
// Devuelve (texto, confianza 0..100). Rechaza cualquier secuencia con bytes inválidos (p. ej. 0xFC de Win1252).
func decodeShiftJIS(b []byte) (string, int) {
	var sb strings.Builder
	sb.Grow(len(b))
	matched2Byte := 0
	matchedHalfKana := 0
	for i := 0; i < len(b); {
		c := b[i]
		if c < 0x80 {
			sb.WriteByte(c)
			i++
			continue
		}
		// Lead byte de 2 bytes Shift_JIS: 0x81..0x9F o 0xE0..0xEF
		if ((c >= 0x81 && c <= 0x9F) || (c >= 0xE0 && c <= 0xEF)) && i+1 < len(b) {
			c2 := b[i+1]
			if (c2 >= 0x40 && c2 <= 0x7E) || (c2 >= 0x80 && c2 <= 0xFC) {
				code := uint16(c)<<8 | uint16(c2)
				// Hiragana: 0x829F..0x82F1 -> U+3041..U+3093
				if code >= 0x829F && code <= 0x82F1 {
					sb.WriteRune(rune(0x3041 + int(code-0x829F)))
					matched2Byte++
					i += 2
					continue
				}
				// Full-width Katakana: 0x8340..0x8396 (salta 0x837F) -> U+30A1..U+30F6
				if code >= 0x8340 && code <= 0x8396 && c2 != 0x7F {
					off := int(c2 - 0x40)
					if c2 > 0x7F {
						off--
					}
					sb.WriteRune(rune(0x30A1 + off))
					matched2Byte++
					i += 2
					continue
				}
				if r, ok := sjisAutoKanji[code]; ok {
					sb.WriteRune(r)
					matched2Byte++
					i += 2
					continue
				}
				return "", 0
			}
			return "", 0
		}
		// Half-width katakana 0xA1..0xDF -> U+FF61..U+FF9F
		if c >= 0xA1 && c <= 0xDF {
			sb.WriteRune(rune(0xFF61 + int(c-0xA1)))
			matchedHalfKana++
			i++
			continue
		}
		return "", 0
	}
	if matched2Byte == 0 && matchedHalfKana < 3 {
		return "", 0
	}
	score := matched2Byte*40 + matchedHalfKana*8
	if score > 100 {
		score = 100
	}
	return sb.String(), score
}

// decodeGBK intenta decodificar texto GBK/GB18030 usando la tabla automotriz + puntuación CJK.
func decodeGBK(b []byte) (string, int) {
	var sb strings.Builder
	sb.Grow(len(b))
	matched := 0
	unknownPairs := 0
	invalid := 0
	for i := 0; i < len(b); {
		c := b[i]
		if c < 0x80 {
			sb.WriteByte(c)
			i++
			continue
		}
		if c >= 0x81 && c <= 0xFE && i+1 < len(b) {
			c2 := b[i+1]
			if c2 >= 0x40 && c2 <= 0xFE && c2 != 0x7F {
				code := uint16(c)<<8 | uint16(c2)
				if r, ok := gbkAutoTable[code]; ok {
					sb.WriteRune(r)
					matched += 2
					i += 2
					continue
				}
				// Puntuación / fullwidth ASCII 0xA3A1..0xA3FE -> U+FF01..U+FF5E
				if c == 0xA3 && c2 >= 0xA1 && c2 <= 0xFE {
					sb.WriteRune(rune(0xFF01 + int(c2-0xA1)))
					matched++
					i += 2
					continue
				}
				unknownPairs++
				sb.WriteRune('?')
				i += 2
				continue
			}
		}
		invalid++
		i++
	}
	if matched == 0 || invalid > 0 || unknownPairs > matched {
		return "", 0
	}
	score := matched*30 - unknownPairs*10
	if score < 0 {
		score = 0
	}
	if score > 100 {
		score = 100
	}
	return sb.String(), score
}

// decodeEUCKR intenta decodificar cadenas EUC-KR automotrices.
func decodeEUCKR(b []byte) (string, int) {
	var sb strings.Builder
	sb.Grow(len(b))
	matched := 0
	unknownPairs := 0
	invalid := 0
	for i := 0; i < len(b); {
		c := b[i]
		if c < 0x80 {
			sb.WriteByte(c)
			i++
			continue
		}
		if c >= 0xA1 && c <= 0xFE && i+1 < len(b) {
			c2 := b[i+1]
			if c2 >= 0xA1 && c2 <= 0xFE {
				code := uint16(c)<<8 | uint16(c2)
				if r, ok := eucKrAutoTable[code]; ok {
					sb.WriteRune(r)
					matched += 2
					i += 2
					continue
				}
				unknownPairs++
				sb.WriteRune('?')
				i += 2
				continue
			}
		}
		invalid++
		i++
	}
	if matched == 0 || invalid > 0 || unknownPairs > matched {
		return "", 0
	}
	score := matched*30 - unknownPairs*10
	if score < 0 {
		score = 0
	}
	if score > 100 {
		score = 100
	}
	return sb.String(), score
}

// decodeWin1252 convierte bytes de una cadena heredada europea (alemán äöüß, °, µ, €) a UTF-8 limpio.
func decodeWin1252(b []byte) string {
	var sb strings.Builder
	sb.Grow(len(b) * 2)
	for _, c := range b {
		if c < 0x80 {
			sb.WriteByte(c)
		} else if c < 0xA0 {
			sb.WriteRune(win1252Extra[c-0x80])
		} else {
			sb.WriteRune(rune(c))
		}
	}
	return sb.String()
}

// DecodificarTextoWinOLS decodifica cadenas de archivos .ols / .kp probando primero UTF-8 válido,
// después detección automática CJK (Shift_JIS, GBK/GB18030, EUC-KR) y finalmente Windows-1252.
func DecodificarTextoWinOLS(b []byte) string {
	if len(b) == 0 {
		return ""
	}
	// Quitar NUL finales
	fin := len(b)
	for fin > 0 && b[fin-1] == 0 {
		fin--
	}
	b = b[:fin]
	if len(b) == 0 {
		return ""
	}
	hasHigh := false
	for _, c := range b {
		if c >= 0x80 {
			hasHigh = true
			break
		}
	}
	if !hasHigh {
		return string(b)
	}
	if utf8.Valid(b) {
		return string(b)
	}

	bestTxt := ""
	bestScore := 0
	if s, sc := decodeShiftJIS(b); sc > bestScore {
		bestTxt, bestScore = s, sc
	}
	if s, sc := decodeGBK(b); sc > bestScore {
		bestTxt, bestScore = s, sc
	}
	if s, sc := decodeEUCKR(b); sc > bestScore {
		bestTxt, bestScore = s, sc
	}
	if bestScore >= 25 && bestTxt != "" {
		return bestTxt
	}
	return decodeWin1252(b)
}
