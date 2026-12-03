package xpath

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

type tokKind uint8

const (
	tEOF  tokKind = iota
	tName         // QName, prefix:*, *:local (Val holds it)
	tStar         // *
	tString
	tInteger
	tDecimal
	tDouble
	tVar // $name (Val holds name)
	tSym // operators and punctuation (Val holds it)
)

type token struct {
	kind tokKind
	val  string
	pos  int
}

func (t token) String() string {
	switch t.kind {
	case tEOF:
		return "end of expression"
	case tString:
		return fmt.Sprintf("%q", t.val)
	case tVar:
		return "$" + t.val
	}
	return fmt.Sprintf("%q", t.val)
}

func isNameStart(r rune) bool {
	return r == '_' || unicode.IsLetter(r)
}

func isNameChar(r rune) bool {
	return isNameStart(r) || r == '-' || r == '.' || unicode.IsDigit(r) || r == '·' || unicode.Is(unicode.Mn, r)
}

func lex(src string) ([]token, error) {
	var toks []token
	i := 0
	for {
		// whitespace and (: comments :)
		for i < len(src) {
			if c := src[i]; c == ' ' || c == '\t' || c == '\n' || c == '\r' {
				i++
				continue
			}
			if strings.HasPrefix(src[i:], "(:") {
				depth := 0
				for i < len(src) {
					if strings.HasPrefix(src[i:], "(:") {
						depth++
						i += 2
					} else if strings.HasPrefix(src[i:], ":)") {
						depth--
						i += 2
						if depth == 0 {
							break
						}
					} else {
						i++
					}
				}
				if depth != 0 {
					return nil, fmt.Errorf("unterminated comment")
				}
				continue
			}
			break
		}
		if i >= len(src) {
			toks = append(toks, token{kind: tEOF, pos: i})
			return toks, nil
		}
		start := i
		c := src[i]
		switch {
		case c == '\'' || c == '"':
			var b strings.Builder
			i++
			for {
				if i >= len(src) {
					return nil, fmt.Errorf("unterminated string literal at %d", start)
				}
				if src[i] == c {
					if i+1 < len(src) && src[i+1] == c {
						b.WriteByte(c)
						i += 2
						continue
					}
					i++
					break
				}
				b.WriteByte(src[i])
				i++
			}
			toks = append(toks, token{kind: tString, val: b.String(), pos: start})

		case c >= '0' && c <= '9' || (c == '.' && i+1 < len(src) && src[i+1] >= '0' && src[i+1] <= '9'):
			kind := tInteger
			for i < len(src) && src[i] >= '0' && src[i] <= '9' {
				i++
			}
			if i < len(src) && src[i] == '.' && !(i+1 < len(src) && src[i+1] == '.') {
				kind = tDecimal
				i++
				for i < len(src) && src[i] >= '0' && src[i] <= '9' {
					i++
				}
			}
			if i < len(src) && (src[i] == 'e' || src[i] == 'E') {
				j := i + 1
				if j < len(src) && (src[j] == '+' || src[j] == '-') {
					j++
				}
				if j < len(src) && src[j] >= '0' && src[j] <= '9' {
					kind = tDouble
					i = j
					for i < len(src) && src[i] >= '0' && src[i] <= '9' {
						i++
					}
				}
			}
			toks = append(toks, token{kind: kind, val: src[start:i], pos: start})

		case c == '$':
			i++
			j := scanQName(src, i)
			if j == i {
				return nil, fmt.Errorf("expected variable name after $ at %d", start)
			}
			toks = append(toks, token{kind: tVar, val: src[i:j], pos: start})
			i = j

		case c == '*':
			// *:local
			if i+2 < len(src) && src[i+1] == ':' {
				r, _ := utf8.DecodeRuneInString(src[i+2:])
				if isNameStart(r) {
					j := scanNCName(src, i+2)
					toks = append(toks, token{kind: tName, val: src[i:j], pos: start})
					i = j
					continue
				}
			}
			toks = append(toks, token{kind: tStar, val: "*", pos: start})
			i++

		default:
			r, _ := utf8.DecodeRuneInString(src[i:])
			if isNameStart(r) {
				j := scanQName(src, i)
				// prefix:*
				if j+1 < len(src) && src[j] == ':' && src[j+1] == '*' && !strings.Contains(src[i:j], ":") {
					j += 2
				}
				toks = append(toks, token{kind: tName, val: src[i:j], pos: start})
				i = j
				continue
			}
			for _, sym := range []string{"::", "//", "..", "!=", "<=", ">=", "<<", ">>", "(", ")", "[", "]", ",", "/", "@", ".", "=", "<", ">", "|", "+", "-", "?"} {
				if strings.HasPrefix(src[i:], sym) {
					toks = append(toks, token{kind: tSym, val: sym, pos: start})
					i += len(sym)
					goto next
				}
			}
			return nil, fmt.Errorf("unexpected character %q at %d", r, i)
		next:
		}
	}
}

func scanNCName(src string, i int) int {
	first := true
	for i < len(src) {
		r, w := utf8.DecodeRuneInString(src[i:])
		if first && !isNameStart(r) || !first && !isNameChar(r) {
			break
		}
		first = false
		i += w
	}
	return i
}

// scanQName scans NCName(:NCName)?
func scanQName(src string, i int) int {
	j := scanNCName(src, i)
	if j == i {
		return i
	}
	if j+1 < len(src) && src[j] == ':' {
		r, _ := utf8.DecodeRuneInString(src[j+1:])
		if isNameStart(r) {
			return scanNCName(src, j+1)
		}
	}
	return j
}
