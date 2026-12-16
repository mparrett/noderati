package host

import (
	"unicode"
	"unicode/utf8"
)

// Lexer for the TypeScript type stripper (strip_types.go). It scans one
// token at a time from a byte offset, so the parser can re-scan a token
// in another goal (`/` as a regex, `}` as a template continuation, `>`
// as `>>=`) and backtrack by just resetting the offset.

type tsKind uint8

const (
	tkEOF tsKind = iota
	tkIdent
	tkPunct
	tkString
	tkNumber
	tkBigInt
	tkRegex
	tkTemplate       // `...` without substitutions
	tkTemplateHead   // `...${
	tkTemplateMiddle // }...${
	tkTemplateTail   // }...`
	tkPrivate        // #name
)

type tsToken struct {
	kind       tsKind
	val        string // identifier name or punctuator
	start, end int
	nl         bool // a line terminator precedes the token
	esc        bool // identifier spelled with escapes (never a keyword)
}

type tsSyntaxErr struct {
	msg string
	pos int
}

// tsPuncts lists punctuators longest first. `>` is always scanned alone;
// the expression parser glues `>>`, `>=`, `>>>=` and friends back
// together (rescanGT), so that `A<B<C>>` closes two type lists.
var tsPuncts = []string{
	"...", "===", "!==", "**=", "<<=", "&&=", "||=", "??=",
	"=>", "==", "!=", "<=", "+=", "-=", "*=", "/=", "%=", "&=", "|=", "^=",
	"**", "++", "--", "<<", "&&", "||", "??", "?.",
	"{", "}", "(", ")", "[", "]", ";", ",", "<", ">", "+", "-", "*", "/", "%",
	"&", "|", "^", "!", "~", "?", ":", "=", ".", "@", "#",
}

func tsIsLineTerm(r rune) bool {
	return r == '\n' || r == '\r' || r == 0x2028 || r == 0x2029
}

func tsIsSpace(r rune) bool {
	switch r {
	case ' ', '\t', '\v', '\f', 0xA0, 0xFEFF, 0x85:
		return true
	}
	return r > 0x7f && unicode.Is(unicode.Zs, r)
}

func tsIsIDStart(r rune) bool {
	if r < 0x80 {
		return r == '$' || r == '_' || ('a' <= r && r <= 'z') || ('A' <= r && r <= 'Z')
	}
	return unicode.IsLetter(r) || unicode.Is(unicode.Nl, r) || unicode.Is(unicode.Other_ID_Start, r)
}

func tsIsIDPart(r rune) bool {
	if r < 0x80 {
		return tsIsIDStart(r) || ('0' <= r && r <= '9')
	}
	return tsIsIDStart(r) || unicode.In(r, unicode.Mn, unicode.Mc, unicode.Nd, unicode.Pc) ||
		r == 0x200C || r == 0x200D
}

func (s *tsStrip) lexFail(msg string) {
	panic(&tsSyntaxErr{msg, -1})
}

// skipTrivia skips whitespace and comments from pos, reporting whether a
// line terminator was crossed.
func (s *tsStrip) skipTrivia(pos int) (int, bool) {
	src := s.src
	nl := false
	if pos == 0 && len(src) >= 2 && src[0] == '#' && src[1] == '!' {
		for pos < len(src) {
			r, n := utf8.DecodeRuneInString(src[pos:])
			if tsIsLineTerm(r) {
				break
			}
			pos += n
		}
	}
	for pos < len(src) {
		c := src[pos]
		switch {
		case c == ' ' || c == '\t' || c == '\v' || c == '\f':
			pos++
		case c == '\n' || c == '\r':
			nl = true
			pos++
		case c == '/' && pos+1 < len(src) && src[pos+1] == '/':
			pos += 2
			for pos < len(src) {
				r, n := utf8.DecodeRuneInString(src[pos:])
				if tsIsLineTerm(r) {
					break
				}
				pos += n
			}
		case c == '/' && pos+1 < len(src) && src[pos+1] == '*':
			end := -1
			for i := pos + 2; i+1 < len(src); i++ {
				if src[i] == '*' && src[i+1] == '/' {
					end = i + 2
					break
				}
			}
			if end < 0 {
				s.lexFail("Unterminated block comment")
			}
			for _, r := range src[pos:end] {
				if tsIsLineTerm(r) {
					nl = true
					break
				}
			}
			pos = end
		case c >= 0x80:
			r, n := utf8.DecodeRuneInString(src[pos:])
			if tsIsLineTerm(r) {
				nl = true
			} else if !tsIsSpace(r) {
				return pos, nl
			}
			pos += n
		default:
			return pos, nl
		}
	}
	return pos, nl
}

// lexAt scans the token after pos in the default goal: `/` is a
// punctuator and `}` is a brace.
func (s *tsStrip) lexAt(pos int) tsToken {
	p, nl := s.skipTrivia(pos)
	t := tsToken{start: p, end: p, nl: nl}
	src := s.src
	if p >= len(src) {
		return t
	}
	c := src[p]
	r, n := rune(c), 1
	if c >= 0x80 {
		r, n = utf8.DecodeRuneInString(src[p:])
	}
	switch {
	case tsIsIDStart(r) || c == '\\':
		t.kind = tkIdent
		t.end, t.esc = s.scanIdent(p)
		t.val = src[p:t.end]
	case c >= '0' && c <= '9' || c == '.' && p+1 < len(src) && src[p+1] >= '0' && src[p+1] <= '9':
		t.end, t.kind = s.scanNumber(p)
	case c == '"' || c == '\'':
		t.kind = tkString
		t.end = s.scanString(p)
	case c == '`':
		t.end, t.kind = s.scanTemplate(p+1, true)
	case c == '#' && p+1 < len(src):
		r2, _ := utf8.DecodeRuneInString(src[p+1:])
		if tsIsIDStart(r2) || src[p+1] == '\\' {
			t.kind = tkPrivate
			t.end, t.esc = s.scanIdent(p + 1)
			t.val = src[p:t.end]
			return t
		}
		t.kind, t.val, t.end = tkPunct, "#", p+1
	default:
		for _, q := range tsPuncts {
			if len(src)-p >= len(q) && src[p:p+len(q)] == q {
				if q == "?." && p+2 < len(src) && src[p+2] >= '0' && src[p+2] <= '9' {
					continue
				}
				t.kind, t.val, t.end = tkPunct, q, p+len(q)
				return t
			}
		}
		_ = n
		s.lexFail("Unexpected character")
	}
	return t
}

func (s *tsStrip) scanIdent(p int) (int, bool) {
	src := s.src
	esc := false
	for p < len(src) {
		if src[p] == '\\' {
			esc = true
			if p+1 >= len(src) || src[p+1] != 'u' {
				s.lexFail("Invalid escape in identifier")
			}
			p += 2
			if p < len(src) && src[p] == '{' {
				for p < len(src) && src[p] != '}' {
					p++
				}
				p++
			} else {
				p += 4
			}
			continue
		}
		r, n := utf8.DecodeRuneInString(src[p:])
		if !tsIsIDPart(r) {
			break
		}
		p += n
	}
	if p > len(src) {
		p = len(src)
	}
	return p, esc
}

func (s *tsStrip) scanNumber(p int) (int, tsKind) {
	src := s.src
	isDigit := func(c byte) bool { return c >= '0' && c <= '9' || c == '_' }
	if src[p] == '0' && p+1 < len(src) && (src[p+1]|0x20 == 'x' || src[p+1]|0x20 == 'o' || src[p+1]|0x20 == 'b') {
		p += 2
		for p < len(src) && (isDigit(src[p]) || src[p]|0x20 >= 'a' && src[p]|0x20 <= 'f') {
			p++
		}
	} else {
		for p < len(src) && isDigit(src[p]) {
			p++
		}
		if p < len(src) && src[p] == '.' {
			p++
			for p < len(src) && isDigit(src[p]) {
				p++
			}
		}
		if p < len(src) && src[p]|0x20 == 'e' {
			q := p + 1
			if q < len(src) && (src[q] == '+' || src[q] == '-') {
				q++
			}
			if q < len(src) && src[q] >= '0' && src[q] <= '9' {
				p = q
				for p < len(src) && isDigit(src[p]) {
					p++
				}
			}
		}
	}
	if p < len(src) && src[p] == 'n' {
		return p + 1, tkBigInt
	}
	return p, tkNumber
}

func (s *tsStrip) scanString(p int) int {
	src := s.src
	q := src[p]
	p++
	for p < len(src) {
		c := src[p]
		switch {
		case c == q:
			return p + 1
		case c == '\\':
			p += 2
			if p <= len(src) && src[p-1] == '\r' && p < len(src) && src[p] == '\n' {
				p++
			}
		case c == '\n' || c == '\r':
			s.lexFail("Unterminated string constant")
		default:
			p++
		}
	}
	s.lexFail("Unterminated string constant")
	return p
}

// scanTemplate scans template characters from p (just past "`" or "}")
// to the closing "`" or the next "${".
func (s *tsStrip) scanTemplate(p int, first bool) (int, tsKind) {
	src := s.src
	for p < len(src) {
		switch src[p] {
		case '`':
			if first {
				return p + 1, tkTemplate
			}
			return p + 1, tkTemplateTail
		case '\\':
			p += 2
		case '$':
			if p+1 < len(src) && src[p+1] == '{' {
				if first {
					return p + 2, tkTemplateHead
				}
				return p + 2, tkTemplateMiddle
			}
			p++
		default:
			p++
		}
	}
	s.lexFail("Unterminated template")
	return p, tkEOF
}

func (s *tsStrip) scanRegex(p int) int {
	src := s.src
	p++
	inClass := false
	for {
		if p >= len(src) {
			s.lexFail("Unterminated regexp literal")
		}
		r, n := utf8.DecodeRuneInString(src[p:])
		switch {
		case tsIsLineTerm(r):
			s.lexFail("Unterminated regexp literal")
		case r == '\\':
			p++
			r2, n2 := utf8.DecodeRuneInString(src[p:])
			if p >= len(src) || tsIsLineTerm(r2) {
				s.lexFail("Unterminated regexp literal")
			}
			n = n2
		case r == '[':
			inClass = true
		case r == ']':
			inClass = false
		case r == '/' && !inClass:
			p++
			for p < len(src) {
				r, n := utf8.DecodeRuneInString(src[p:])
				if !tsIsIDPart(r) {
					break
				}
				p += n
			}
			return p
		}
		p += n
	}
}
