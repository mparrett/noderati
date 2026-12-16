package host

import (
	"sort"
	"strings"
	"unicode/utf8"
)

// TypeScript type stripping for module.stripTypeScriptTypes and .ts
// loading, modelled on what Node runs: amaro 1.1.9's swc "strip-only"
// mode. The parser below skims TypeScript just far enough to know the
// span of every type-only construct, records the same edits swc's
// TsStrip visitor makes (blank a span, overwrite one byte with `;`, `(`
// or `)`), and then renders them the way amaro does: each blanked
// character becomes whitespace of the same UTF-8 length, so byte offsets,
// UTF-16 offsets and line numbers all survive.

const (
	tsErrUnsupported = "ERR_UNSUPPORTED_TYPESCRIPT_SYNTAX"
	tsErrInvalid     = "ERR_INVALID_TYPESCRIPT_SYNTAX"

	tsMsgEnum        = "TypeScript enum is not supported in strip-only mode"
	tsMsgNamespace   = "TypeScript namespace declaration is not supported in strip-only mode"
	tsMsgImportEq    = "TypeScript import equals declaration is not supported in strip-only mode"
	tsMsgExportAssig = "TypeScript export assignment is not supported in strip-only mode"
	tsMsgParamProp   = "TypeScript parameter property is not supported in strip-only mode"
	tsMsgAssertion   = "The angle-bracket syntax for type assertions, `<T>expr`, is not supported in type strip mode. Instead, use the 'as' syntax: `expr as T`."
	tsMsgModule      = "`module` keyword is not supported. Use `namespace` instead."
)

// stripTypeScriptTypes is module.stripTypeScriptTypes's strip-only mode.
// Returns the stripped source, or a Node error code and message.
func stripTypeScriptTypes(source string) (string, string, string) {
	// swc reads the source without its byte order mark.
	source = strings.TrimPrefix(source, "\uFEFF")
	s := &tsStrip{src: source, inAsync: true, modOK: true}
	if msg, ok := s.run(); !ok {
		return "", tsErrInvalid, msg
	}
	if len(s.modErrs) > 0 {
		return "", tsErrUnsupported, s.modErrs[0]
	}
	best := -1
	for i, op := range s.ops {
		if op.kind == opErr && (best < 0 || op.lo < s.ops[best].lo) {
			best = i
		}
	}
	if best >= 0 {
		return "", tsErrUnsupported, s.ops[best].msg
	}
	return s.render(), "", ""
}

const (
	opBlank = iota
	opOver
	opErr
	opPost
)

type tsOp struct {
	kind   uint8
	lo, hi int
	b      byte
	msg    string
	fn     func()
}

type tsStrip struct {
	src     string
	tok     tsToken
	prevEnd int
	toks    []tsToken // every token the parse went through, in order
	ops     []tsOp
	over    []tsOp // overwrites computed after parsing
	modErrs []string

	inAsync, inGen, noIn, noCond bool
	noArrowRet                   bool // in `a ? HERE : b`: see tryParenArrow
	modOK                        bool // `module Foo {}` is checked here
	notArrow                     map[int]bool
	errPos                       int
}

type tsState struct {
	tok                                      tsToken
	prevEnd, ntoks, nops                     int
	inAsync, inGen, noIn, noCond, noArrowRet bool
}

func (s *tsStrip) save() tsState {
	return tsState{s.tok, s.prevEnd, len(s.toks), len(s.ops), s.inAsync, s.inGen, s.noIn, s.noCond, s.noArrowRet}
}

func (s *tsStrip) restore(st tsState) {
	s.tok, s.prevEnd = st.tok, st.prevEnd
	s.toks, s.ops = s.toks[:st.ntoks], s.ops[:st.nops]
	s.toks[st.ntoks-1] = st.tok // undo any re-scan of the current token
	s.inAsync, s.inGen, s.noIn, s.noCond, s.noArrowRet = st.inAsync, st.inGen, st.noIn, st.noCond, st.noArrowRet
}

// try runs f speculatively: on a syntax error everything it did is
// undone and try reports false.
func (s *tsStrip) try(f func()) (ok bool) {
	st := s.save()
	defer func() {
		if r := recover(); r != nil {
			if _, isSyntax := r.(*tsSyntaxErr); !isSyntax {
				panic(r)
			}
			s.restore(st)
			ok = false
		}
	}()
	f()
	return true
}

func (s *tsStrip) run() (msg string, ok bool) {
	defer func() {
		if r := recover(); r != nil {
			e, isSyntax := r.(*tsSyntaxErr)
			if !isSyntax {
				panic(r)
			}
			msg, ok = e.msg, false
			s.errPos = e.pos
		}
	}()
	s.tok = s.lexAt(0)
	s.toks = append(s.toks, s.tok)
	for s.tok.kind != tkEOF {
		s.parseStatement()
	}
	for _, op := range s.ops {
		if op.kind == opPost {
			op.fn()
		}
	}
	return "", true
}

// render applies the edits like amaro: blanks first, then overwrites.
func (s *tsStrip) render() string {
	var blanks [][2]int
	for _, op := range s.ops {
		switch op.kind {
		case opBlank:
			blanks = append(blanks, [2]int{op.lo, op.hi})
		case opOver:
			s.over = append(s.over, op)
		}
	}
	if len(blanks) == 0 && len(s.over) == 0 {
		return s.src
	}
	out := []byte(s.src)
	for _, b := range blanks {
		for i := b[0]; i < b[1]; {
			r, n := utf8.DecodeRuneInString(s.src[i:])
			if !tsKeepWhenBlanking(r) {
				switch n {
				case 1:
					out[i] = ' '
				case 2:
					out[i], out[i+1] = 0xc2, 0xa0
				case 3:
					out[i], out[i+1], out[i+2] = 0xe2, 0x80, 0x82
				default:
					out[i], out[i+1], out[i+2], out[i+3] = ' ', 0xef, 0xbb, 0xbf
				}
			}
			i += n
		}
	}
	for _, o := range s.over {
		out[o.lo] = o.b
	}
	return string(out)
}

func tsKeepWhenBlanking(r rune) bool {
	switch r {
	case '\t', '\v', '\f', 0xFEFF, ' ', 0xA0, 0x1680, 0x202F, 0x205F, 0x3000,
		'\n', '\r', 0x2028, 0x2029:
		return true
	}
	return r >= 0x2000 && r <= 0x200A
}

// ---- edits ----

func (s *tsStrip) blank(lo, hi int) {
	if hi > lo {
		s.ops = append(s.ops, tsOp{kind: opBlank, lo: lo, hi: hi})
	}
}

func (s *tsStrip) overwrite(pos int, b byte) {
	s.ops = append(s.ops, tsOp{kind: opOver, lo: pos, b: b})
}

func (s *tsStrip) unsupported(lo int, msg string) {
	s.ops = append(s.ops, tsOp{kind: opErr, lo: lo, msg: msg})
}

func (s *tsStrip) post(fn func()) {
	s.ops = append(s.ops, tsOp{kind: opPost, fn: fn})
}

func (s *tsStrip) addOver(pos int, b byte) {
	s.over = append(s.over, tsOp{kind: opOver, lo: pos, b: b})
}

// eraseStmt drops whatever was recorded since mark and blanks [lo, hi),
// guarding against the next line gluing onto the previous statement
// (swc's fix_asi).
func (s *tsStrip) eraseStmt(mark, lo, hi int) {
	s.ops = s.ops[:mark]
	s.blank(lo, hi)
	s.post(func() { s.fixASI(lo, hi) })
}

// prevTokIndex is the index of the last token starting at or before pos.
func (s *tsStrip) prevTokIndex(pos int) int {
	return sort.Search(len(s.toks), func(i int) bool { return s.toks[i].start > pos }) - 1
}

func (s *tsStrip) nextAfter(hi int) (tsToken, bool) {
	j := s.prevTokIndex(hi - 1)
	if j < 0 || j+1 >= len(s.toks) || s.toks[j+1].kind == tkEOF {
		return tsToken{}, false
	}
	return s.toks[j+1], true
}

func (s *tsStrip) fixASI(lo, hi int) {
	i := s.prevTokIndex(lo)
	if i <= 0 {
		return
	}
	prev := s.toks[i-1]
	nx, ok := s.nextAfter(hi)
	if !ok || !nx.nl {
		return
	}
	if nx.kind == tkTemplate || nx.kind == tkRegex || nx.kind == tkPunct &&
		(nx.val == "(" || nx.val == "[" || nx.val == "+" || nx.val == "-") {
		if prev.kind == tkPunct && prev.val == ";" {
			s.addOver(prev.start, ';')
			return
		}
		s.addOver(lo, ';')
	}
}

func (s *tsStrip) fixASIExpr(lo, hi int) {
	nx, ok := s.nextAfter(hi)
	if ok && nx.nl && (nx.kind == tkTemplate || nx.kind == tkPunct && (nx.val == "(" || nx.val == "[")) {
		s.addOver(lo, ';')
	}
}

func tsHasNL(str string) bool {
	return strings.ContainsAny(str, "\n\r  ")
}

// ---- token helpers ----

func (s *tsStrip) next() {
	s.prevEnd = s.tok.end
	s.tok = s.lexAt(s.tok.end)
	s.toks = append(s.toks, s.tok)
}

func (s *tsStrip) replaceTok(t tsToken) {
	s.tok = t
	s.toks[len(s.toks)-1] = t
}

func (s *tsStrip) peek() tsToken { return s.lexAt(s.tok.end) }

func (s *tsStrip) peek2() tsToken { return s.lexAt(s.lexAt(s.tok.end).end) }

func (s *tsStrip) is(p string) bool { return s.tok.kind == tkPunct && s.tok.val == p }

func (s *tsStrip) isW(w string) bool { return s.tok.kind == tkIdent && !s.tok.esc && s.tok.val == w }

func tIs(t tsToken, p string) bool { return t.kind == tkPunct && t.val == p }

func tIsW(t tsToken, w string) bool { return t.kind == tkIdent && !t.esc && t.val == w }

func (s *tsStrip) eat(p string) bool {
	if s.is(p) {
		s.next()
		return true
	}
	return false
}

func (s *tsStrip) eatW(w string) bool {
	if s.isW(w) {
		s.next()
		return true
	}
	return false
}

func (s *tsStrip) fail(msg string) { panic(&tsSyntaxErr{msg, s.tok.start}) }

func (s *tsStrip) unexpected() {
	if s.tok.kind == tkEOF {
		s.fail("Unexpected eof")
	}
	s.fail("Unexpected token `" + s.src[s.tok.start:s.tok.end] + "`")
}

func (s *tsStrip) expect(p string) {
	if !s.eat(p) {
		s.unexpected()
	}
}

func (s *tsStrip) expectW(w string) {
	if !s.eatW(w) {
		s.unexpected()
	}
}

func (s *tsStrip) expectIdent() {
	if s.tok.kind != tkIdent {
		s.unexpected()
	}
	s.next()
}

func (s *tsStrip) consumeSemi() {
	if s.eat(";") || s.is("}") || s.tok.kind == tkEOF || s.tok.nl {
		return
	}
	s.unexpected()
}

// rescanGT turns a lone `>` into the longest operator it starts.
func (s *tsStrip) rescanGT() {
	if !s.is(">") {
		return
	}
	rest := s.src[s.tok.start:]
	for _, q := range []string{">>>=", ">>>", ">>=", ">>", ">="} {
		if strings.HasPrefix(rest, q) {
			t := s.tok
			t.val, t.end = q, t.start+len(q)
			s.replaceTok(t)
			return
		}
	}
}

func (s *tsStrip) rescanRegex() {
	t := s.tok
	t.kind, t.end = tkRegex, s.scanRegex(t.start)
	t.val = ""
	s.replaceTok(t)
}

// rescanTemplate re-reads a `}` as the rest of a template literal.
func (s *tsStrip) rescanTemplate() {
	if !s.is("}") {
		s.unexpected()
	}
	t := s.tok
	t.end, t.kind = s.scanTemplate(t.start+1, false)
	t.val = ""
	s.replaceTok(t)
}

var tsReserved = map[string]bool{
	"break": true, "case": true, "catch": true, "class": true, "const": true, "continue": true,
	"debugger": true, "default": true, "delete": true, "do": true, "else": true, "enum": true,
	"export": true, "extends": true, "false": true, "finally": true, "for": true, "function": true,
	"if": true, "import": true, "in": true, "instanceof": true, "new": true, "null": true,
	"return": true, "super": true, "switch": true, "this": true, "throw": true, "true": true,
	"try": true, "typeof": true, "var": true, "void": true, "while": true, "with": true,
}

func tsIsBindingIdent(t tsToken) bool {
	return t.kind == tkIdent && (t.esc || !tsReserved[t.val])
}

// tsStartsExpr is TypeScript's isStartOfExpression for one token.
func tsStartsExpr(t tsToken) bool {
	switch t.kind {
	case tkEOF:
		return false
	case tkIdent:
		if t.esc || !tsReserved[t.val] {
			return true
		}
		switch t.val {
		case "this", "super", "null", "true", "false", "function", "class", "new", "delete",
			"typeof", "void", "import":
			return true
		}
		return false
	case tkPunct:
		switch t.val {
		case "(", "[", "{", "/", "/=", "+", "-", "~", "!", "++", "--", "<", "@", "#":
			return true
		}
		return false
	}
	return true
}

func tsBinaryPrec(t tsToken, noIn bool) int {
	if t.kind == tkIdent && !t.esc {
		switch t.val {
		case "instanceof", "as", "satisfies":
			return 7
		case "in":
			if noIn {
				return 0
			}
			return 7
		}
		return 0
	}
	if t.kind != tkPunct {
		return 0
	}
	switch t.val {
	case "??", "||":
		return 1
	case "&&":
		return 2
	case "|":
		return 3
	case "^":
		return 4
	case "&":
		return 5
	case "==", "!=", "===", "!==":
		return 6
	case "<", ">", "<=", ">=":
		return 7
	case "<<", ">>", ">>>":
		return 8
	case "+", "-":
		return 9
	case "*", "/", "%":
		return 10
	case "**":
		return 11
	}
	return 0
}

func tsIsAssignOp(t tsToken) bool {
	if t.kind != tkPunct {
		return false
	}
	switch t.val {
	case "=", "+=", "-=", "*=", "/=", "%=", "**=", "<<=", ">>=", ">>>=", "&=", "|=", "^=",
		"&&=", "||=", "??=":
		return true
	}
	return false
}

// tsCanFollowModifier: the token after a class member modifier makes it
// a modifier rather than the member's name.
func tsCanFollowModifier(t tsToken) bool {
	switch t.kind {
	case tkIdent, tkString, tkNumber, tkBigInt, tkPrivate:
		return true
	case tkPunct:
		return t.val == "[" || t.val == "{" || t.val == "*" || t.val == "..." || t.val == "#"
	}
	return false
}

func tsIsPropNameStart(t tsToken) bool {
	switch t.kind {
	case tkIdent, tkString, tkNumber, tkBigInt, tkPrivate:
		return true
	}
	return tIs(t, "[")
}
