// Pure-Go Lua 5.4 Lexer supporting hex literals, bitwise operators, long comments/strings,
// integer division //, varargs ..., and exact line tracking.
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package lua_vm

import (
	"fmt"
	"strconv"
	"strings"
)

type TokKind int

const (
	TokEOF TokKind = iota
	TokIdent
	TokNumber
	TokString

	// Keywords
	TokAnd
	TokBreak
	TokDo
	TokElse
	TokElseif
	TokEnd
	TokFalse
	TokFor
	TokFunction
	TokIf
	TokIn
	TokLocal
	TokNil
	TokNot
	TokOr
	TokRepeat
	TokReturn
	TokThen
	TokTrue
	TokUntil
	TokWhile

	// Operators & Punctuators
	TokPlus      // +
	TokMinus     // -
	TokStar      // *
	TokSlash     // /
	TokFloorDiv  // //
	TokPercent   // %
	TokCaret     // ^
	TokHash      // #
	TokAmp       // &
	TokPipe      // |
	TokTilde     // ~
	TokLShift    // <<
	TokRShift    // >>
	TokEq        // ==
	TokNeq       // ~=
	TokLe        // <=
	TokGe        // >=
	TokLt        // <
	TokGt        // >
	TokAssign    // =
	TokLParen    // (
	TokRParen    // )
	TokLBrace    // {
	TokRBrace    // }
	TokLBracket  // [
	TokRBracket  // ]
	TokSemi      // ;
	TokColon     // :
	TokComma     // ,
	TokDot       // .
	TokConcat    // ..
	TokVararg    // ...
)

var keywords = map[string]TokKind{
	"and": TokAnd, "break": TokBreak, "do": TokDo, "else": TokElse,
	"elseif": TokElseif, "end": TokEnd, "false": TokFalse, "for": TokFor,
	"function": TokFunction, "if": TokIf, "in": TokIn, "local": TokLocal,
	"nil": TokNil, "not": TokNot, "or": TokOr, "repeat": TokRepeat,
	"return": TokReturn, "then": TokThen, "true": TokTrue, "until": TokUntil,
	"while": TokWhile,
}

type Token struct {
	Kind TokKind
	Lit  string
	Num  float64
	Line int
}

func Lex(src string) ([]Token, error) {
	var toks []Token
	n := len(src)
	i := 0
	line := 1

	// Strip UTF-8 BOM if present
	if strings.HasPrefix(src, "\xef\xbb\xbf") {
		i = 3
	}

	peek := func(off int) byte {
		if i+off >= n {
			return 0
		}
		return src[i+off]
	}

	for i < n {
		c := src[i]
		if c == ' ' || c == '\t' || c == '\r' {
			i++
			continue
		}
		if c == '\n' {
			line++
			i++
			continue
		}

		// Comments: -- or --[[ ... ]]
		if c == '-' && peek(1) == '-' {
			i += 2
			if i+1 < n && src[i] == '[' && src[i+1] == '[' {
				i += 2
				for i < n {
					if src[i] == '\n' {
						line++
					}
					if src[i] == ']' && peek(1) == ']' {
						i += 2
						break
					}
					i++
				}
			} else {
				for i < n && src[i] != '\n' {
					i++
				}
			}
			continue
		}

		// Long string [[ ... ]]
		if c == '[' && peek(1) == '[' {
			startLine := line
			i += 2
			if i < n && src[i] == '\n' {
				line++
				i++
			}
			var sb strings.Builder
			closed := false
			for i < n {
				if src[i] == ']' && peek(1) == ']' {
					i += 2
					closed = true
					break
				}
				if src[i] == '\n' {
					line++
				}
				sb.WriteByte(src[i])
				i++
			}
			if !closed {
				return nil, fmt.Errorf("line %d: unterminated long string", startLine)
			}
			toks = append(toks, Token{Kind: TokString, Lit: sb.String(), Line: startLine})
			continue
		}

		// Quoted strings
		if c == '"' || c == '\'' {
			quote := c
			startLine := line
			i++
			var sb strings.Builder
			closed := false
			for i < n {
				ch := src[i]
				if ch == quote {
					i++
					closed = true
					break
				}
				if ch == '\n' {
					return nil, fmt.Errorf("line %d: unterminated string", startLine)
				}
				if ch == '\\' && i+1 < n {
					i++
					switch src[i] {
					case 'n':
						sb.WriteByte('\n')
					case 'r':
						sb.WriteByte('\r')
					case 't':
						sb.WriteByte('\t')
					case '\\':
						sb.WriteByte('\\')
					case '"':
						sb.WriteByte('"')
					case '\'':
						sb.WriteByte('\'')
					case '0':
						sb.WriteByte(0)
					case 'x':
						if i+2 < n {
							if hv, err := strconv.ParseUint(src[i+1:i+3], 16, 8); err == nil {
								sb.WriteByte(byte(hv))
								i += 2
							}
						}
					default:
						sb.WriteByte(src[i])
					}
					i++
					continue
				}
				sb.WriteByte(ch)
				i++
			}
			if !closed {
				return nil, fmt.Errorf("line %d: unterminated string", startLine)
			}
			toks = append(toks, Token{Kind: TokString, Lit: sb.String(), Line: startLine})
			continue
		}

		// Numbers (decimal, float, scientific, 0xHEX)
		if (c >= '0' && c <= '9') || (c == '.' && peek(1) >= '0' && peek(1) <= '9') {
			start := i
			if c == '0' && (peek(1) == 'x' || peek(1) == 'X') {
				i += 2
				for i < n && isHexDigit(src[i]) {
					i++
				}
				lit := src[start:i]
				iv, err := strconv.ParseUint(lit[2:], 16, 64)
				if err != nil {
					return nil, fmt.Errorf("line %d: invalid hex number %q", line, lit)
				}
				toks = append(toks, Token{Kind: TokNumber, Lit: lit, Num: float64(iv), Line: line})
				continue
			}
			for i < n && src[i] >= '0' && src[i] <= '9' {
				i++
			}
			if i < n && src[i] == '.' && peek(1) != '.' {
				i++
				for i < n && src[i] >= '0' && src[i] <= '9' {
					i++
				}
			}
			if i < n && (src[i] == 'e' || src[i] == 'E') {
				i++
				if i < n && (src[i] == '+' || src[i] == '-') {
					i++
				}
				for i < n && src[i] >= '0' && src[i] <= '9' {
					i++
				}
			}
			lit := src[start:i]
			fv, err := strconv.ParseFloat(lit, 64)
			if err != nil {
				return nil, fmt.Errorf("line %d: invalid number %q", line, lit)
			}
			toks = append(toks, Token{Kind: TokNumber, Lit: lit, Num: fv, Line: line})
			continue
		}

		// Identifiers & keywords
		if isIdentStart(c) {
			start := i
			for i < n && isIdentCont(src[i]) {
				i++
			}
			lit := src[start:i]
			if kw, ok := keywords[lit]; ok {
				toks = append(toks, Token{Kind: kw, Lit: lit, Line: line})
			} else {
				toks = append(toks, Token{Kind: TokIdent, Lit: lit, Line: line})
			}
			continue
		}

		// Multi-char operators
		if c == '.' && peek(1) == '.' && peek(2) == '.' {
			toks = append(toks, Token{Kind: TokVararg, Lit: "...", Line: line})
			i += 3
			continue
		}
		if c == '.' && peek(1) == '.' {
			toks = append(toks, Token{Kind: TokConcat, Lit: "..", Line: line})
			i += 2
			continue
		}
		if c == '/' && peek(1) == '/' {
			toks = append(toks, Token{Kind: TokFloorDiv, Lit: "//", Line: line})
			i += 2
			continue
		}
		if c == '=' && peek(1) == '=' {
			toks = append(toks, Token{Kind: TokEq, Lit: "==", Line: line})
			i += 2
			continue
		}
		if c == '~' && peek(1) == '=' {
			toks = append(toks, Token{Kind: TokNeq, Lit: "~=", Line: line})
			i += 2
			continue
		}
		if c == '<' && peek(1) == '=' {
			toks = append(toks, Token{Kind: TokLe, Lit: "<=", Line: line})
			i += 2
			continue
		}
		if c == '>' && peek(1) == '=' {
			toks = append(toks, Token{Kind: TokGe, Lit: ">=", Line: line})
			i += 2
			continue
		}
		if c == '<' && peek(1) == '<' {
			toks = append(toks, Token{Kind: TokLShift, Lit: "<<", Line: line})
			i += 2
			continue
		}
		if c == '>' && peek(1) == '>' {
			toks = append(toks, Token{Kind: TokRShift, Lit: ">>", Line: line})
			i += 2
			continue
		}

		// Single-char operators
		single := map[byte]TokKind{
			'+': TokPlus, '-': TokMinus, '*': TokStar, '/': TokSlash,
			'%': TokPercent, '^': TokCaret, '#': TokHash, '&': TokAmp,
			'|': TokPipe, '~': TokTilde, '<': TokLt, '>': TokGt,
			'=': TokAssign, '(': TokLParen, ')': TokRParen, '{': TokLBrace,
			'}': TokRBrace, '[': TokLBracket, ']': TokRBracket, ';': TokSemi,
			':': TokColon, ',': TokComma, '.': TokDot,
		}
		if k, ok := single[c]; ok {
			toks = append(toks, Token{Kind: k, Lit: string(c), Line: line})
			i++
			continue
		}
		return nil, fmt.Errorf("line %d: unexpected character %q", line, c)
	}
	toks = append(toks, Token{Kind: TokEOF, Line: line})
	return toks, nil
}

func isIdentStart(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c == '_'
}

func isIdentCont(c byte) bool {
	return isIdentStart(c) || (c >= '0' && c <= '9')
}

func isHexDigit(c byte) bool {
	return (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
}
