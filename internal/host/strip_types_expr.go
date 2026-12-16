package host

// Expressions of the TypeScript type stripper.

type tsExprKind uint8

const (
	ekOther tsExprKind = iota
	ekUnary            // delete/void/typeof/+/-/~/!/await: not a `**` base
	ekArrow
)

type tsExpr struct {
	lo, end int
	kind    tsExprKind
	async   bool
	tpLo    int // arrow: start of its type parameters, or -1
	lparen  int // arrow: its `(`
}

func (s *tsStrip) expr(lo int) tsExpr {
	return tsExpr{lo: lo, end: s.prevEnd, tpLo: -1}
}

func (s *tsStrip) parseExpression() tsExpr {
	e := s.parseAssign()
	for s.is(",") {
		s.next()
		s.parseAssign()
		e = s.expr(e.lo)
	}
	return e
}

func (s *tsStrip) parseAssign() tsExpr {
	lo := s.tok.start
	if s.inGen && s.isW("yield") {
		s.next()
		if !s.tok.nl {
			s.eat("*")
			if tsStartsExpr(s.tok) && !s.is(")") {
				a := s.parseAssign()
				s.fixArrowArg(a)
			}
		}
		return s.expr(lo)
	}
	if e, ok := s.maybeArrow(); ok {
		return e
	}
	e := s.parseConditional()
	s.rescanGT()
	if tsIsAssignOp(s.tok) {
		s.next()
		s.parseAssign()
		return s.expr(lo)
	}
	return e
}

func (s *tsStrip) parseConditional() tsExpr {
	lo := s.tok.start
	e := s.parseBinary(0)
	if !s.is("?") {
		return e
	}
	s.next()
	noIn, nar := s.noIn, s.noArrowRet
	s.noIn, s.noArrowRet = false, true
	s.parseAssign()
	s.noIn, s.noArrowRet = noIn, nar
	s.expect(":")
	s.parseAssign()
	return s.expr(lo)
}

func (s *tsStrip) parseBinary(minPrec int) tsExpr {
	left := s.parseUnary()
	for {
		s.rescanGT()
		prec := tsBinaryPrec(s.tok, s.noIn)
		if prec <= minPrec && !(prec == 11 && minPrec == 11) || prec == 0 {
			return left
		}
		if s.isW("as") || s.isW("satisfies") {
			if s.tok.nl {
				return left
			}
			opLo := s.tok.start
			s.next()
			isConst := s.isW("const")
			if isConst {
				s.next()
			} else {
				s.parseTypeNoEdit()
			}
			end := s.prevEnd
			s.blank(left.end, end)
			if !isConst {
				s.post(func() { s.fixASIExpr(opLo, end) })
			}
			left = tsExpr{lo: left.lo, end: end, tpLo: -1}
			continue
		}
		op := s.tok.val
		if op == "**" && left.kind == ekUnary {
			s.fail("'**' cannot be applied to unary/await expression.")
		}
		s.next()
		if op == "**" {
			s.parseBinary(prec - 1)
		} else {
			s.parseBinary(prec)
		}
		left = tsExpr{lo: left.lo, end: s.prevEnd, tpLo: -1}
	}
}

func (s *tsStrip) parseUnary() tsExpr {
	lo := s.tok.start
	t := s.tok
	if t.kind == tkPunct {
		switch t.val {
		case "!", "~", "+", "-":
			s.next()
			s.parseUnary()
			e := s.expr(lo)
			e.kind = ekUnary
			return e
		case "++", "--":
			s.next()
			s.parseUnary()
			return s.expr(lo)
		case "<":
			// <T>expr: a type assertion (unsupported), or <const>expr.
			s.next()
			isConst := s.isW("const") && tIs(s.peek(), ">")
			s.parseTypeNoEdit()
			s.expect(">")
			s.parseUnary()
			if !isConst {
				s.unsupported(lo, tsMsgAssertion)
			}
			return s.expr(lo)
		}
	}
	if t.kind == tkIdent && !t.esc {
		switch t.val {
		case "delete", "void", "typeof":
			s.next()
			s.parseUnary()
			e := s.expr(lo)
			e.kind = ekUnary
			return e
		case "await":
			if p := s.peek(); s.inAsync && tsStartsExpr(p) && !tIs(p, ")") && !tIs(p, "]") && !tIs(p, "}") {
				s.next()
				s.parseUnary()
				e := s.expr(lo)
				e.kind = ekUnary
				return e
			}
		}
	}
	e := s.parseLHS()
	if (s.is("++") || s.is("--")) && !s.tok.nl {
		s.next()
		return s.expr(lo)
	}
	return e
}

func (s *tsStrip) parseLHS() tsExpr {
	lo := s.tok.start
	var e tsExpr
	switch {
	case s.isW("new"):
		e = s.parseNew()
	case s.isW("super"):
		s.next()
		e = s.expr(lo)
	case s.isW("import"):
		s.next()
		if s.eat(".") {
			s.expectIdent()
		} else if s.isW("defer") || s.isW("source") {
			s.next()
			s.eat(".")
		}
		e = s.expr(lo)
	default:
		e = s.parsePrimary()
	}
	return s.parseSuffixes(e, true)
}

func (s *tsStrip) parseNew() tsExpr {
	lo := s.tok.start
	s.next()
	if s.eat(".") {
		s.expectIdent()
		return s.expr(lo)
	}
	var callee tsExpr
	switch {
	case s.isW("new"):
		callee = s.parseNew()
	case s.isW("super"), s.isW("import"):
		s.next()
		callee = s.expr(s.prevEnd)
	default:
		callee = s.parsePrimary()
	}
	s.parseSuffixes(callee, false)
	if s.is("(") {
		s.parseArgs()
	}
	return s.expr(lo)
}

// parseSuffixes parses member accesses, calls, tagged templates,
// non-null assertions and type arguments after e. In a `new` callee
// (allowCall false) it stops before the argument list.
func (s *tsStrip) parseSuffixes(e tsExpr, allowCall bool) tsExpr {
	for {
		switch {
		case s.is("."):
			s.next()
			if s.tok.kind != tkIdent && s.tok.kind != tkPrivate {
				s.unexpected()
			}
			s.next()
		case s.is("?."):
			if !allowCall {
				return e
			}
			s.next()
			switch {
			case s.is("("):
				s.parseArgs()
			case s.is("["):
				s.next()
				s.parseExpressionIn()
				s.expect("]")
			case s.is("<"):
				lo := s.tok.start
				s.parseTypeArgs()
				s.blank(lo, s.prevEnd)
				s.parseArgs()
			default:
				if s.tok.kind != tkIdent && s.tok.kind != tkPrivate {
					s.unexpected()
				}
				s.next()
			}
		case s.is("["):
			s.next()
			s.parseExpressionIn()
			s.expect("]")
		case s.is("!") && !s.tok.nl:
			s.blank(s.tok.start, s.tok.end)
			s.next()
		case s.tok.kind == tkTemplate || s.tok.kind == tkTemplateHead:
			s.parseTemplate()
		case s.is("(") && allowCall:
			s.parseArgs()
		case s.is("<") || s.is("<<"):
			taLo := s.tok.start
			var taEnd int
			ok := s.try(func() {
				s.parseTypeArgs()
				taEnd = s.prevEnd
				if !s.canFollowTypeArgs() {
					s.fail("")
				}
			})
			if !ok {
				return e
			}
			switch {
			case s.is("(") && allowCall:
				s.blank(taLo, taEnd)
				s.parseArgs()
			case s.tok.kind == tkTemplate || s.tok.kind == tkTemplateHead:
				s.blank(taLo, taEnd)
				s.parseTemplate()
			case !allowCall:
				s.blank(taLo, taEnd)
				return s.expr(e.lo)
			default:
				s.blank(e.end, taEnd)
			}
		default:
			return e
		}
		e = s.expr(e.lo)
	}
}

func (s *tsStrip) canFollowTypeArgs() bool {
	t := s.tok
	switch {
	case tIs(t, "("), t.kind == tkTemplate, t.kind == tkTemplateHead:
		return true
	case tIs(t, "<"), tIs(t, ">"), tIs(t, "+"), tIs(t, "-"):
		return false
	}
	return t.nl || tsBinaryPrec(t, false) > 0 || !tsStartsExpr(t)
}

func (s *tsStrip) parseExpressionIn() {
	noIn, nar := s.noIn, s.noArrowRet
	s.noIn, s.noArrowRet = false, false
	s.parseExpression()
	s.noIn, s.noArrowRet = noIn, nar
}

func (s *tsStrip) parseArgs() {
	s.expect("(")
	noIn, nar := s.noIn, s.noArrowRet
	s.noIn, s.noArrowRet = false, false
	for !s.is(")") {
		s.eat("...")
		s.parseAssign()
		if !s.eat(",") {
			break
		}
	}
	s.expect(")")
	s.noIn, s.noArrowRet = noIn, nar
}

func (s *tsStrip) parseTemplate() {
	if s.tok.kind == tkTemplate {
		s.next()
		return
	}
	s.next()
	for {
		s.parseExpressionIn()
		s.rescanTemplate()
		k := s.tok.kind
		s.next()
		if k == tkTemplateTail {
			return
		}
	}
}

func (s *tsStrip) parsePrimary() tsExpr {
	lo := s.tok.start
	t := s.tok
	switch t.kind {
	case tkIdent:
		if !t.esc {
			switch t.val {
			case "function":
				s.parseFunction(true)
				return s.expr(lo)
			case "async":
				if p := s.peek(); tIsW(p, "function") && !p.nl {
					s.next()
					s.parseFunction(true)
					return s.expr(lo)
				}
			case "class":
				s.parseClass()
				return s.expr(lo)
			}
			if tsReserved[t.val] {
				switch t.val {
				case "this", "null", "true", "false":
				default:
					s.fail("Expression expected")
				}
			}
		}
		s.next()
	case tkString, tkNumber, tkBigInt, tkRegex, tkPrivate:
		s.next()
	case tkTemplate, tkTemplateHead:
		s.parseTemplate()
	case tkPunct:
		switch t.val {
		case "(":
			s.next()
			noIn, nar := s.noIn, s.noArrowRet
			s.noIn, s.noArrowRet = false, false
			s.parseExpression()
			s.noIn, s.noArrowRet = noIn, nar
			s.expect(")")
		case "[":
			s.next()
			noIn, nar := s.noIn, s.noArrowRet
			s.noIn, s.noArrowRet = false, false
			for !s.is("]") {
				if s.eat(",") {
					continue
				}
				s.eat("...")
				s.parseAssign()
				if !s.eat(",") {
					break
				}
			}
			s.expect("]")
			s.noIn, s.noArrowRet = noIn, nar
		case "{":
			s.parseObjectLiteral()
		case "/", "/=":
			s.rescanRegex()
			s.next()
		case "@":
			s.parseDecorators()
			s.parseClass()
		default:
			s.fail("Expression expected")
		}
	default:
		s.fail("Expression expected")
	}
	return s.expr(lo)
}

func (s *tsStrip) parseObjectLiteral() {
	s.expect("{")
	noIn, nar := s.noIn, s.noArrowRet
	s.noIn, s.noArrowRet = false, false
	for !s.is("}") {
		if s.eat("...") {
			s.parseAssign()
		} else {
			s.parseObjectMember()
		}
		if !s.eat(",") {
			break
		}
	}
	s.expect("}")
	s.noIn, s.noArrowRet = noIn, nar
}

func (s *tsStrip) parseObjectMember() {
	isAsync, isGen, accessor := false, false, ""
	if s.isW("async") {
		p := s.peek()
		if !p.nl && (tsIsPropNameStart(p) || tIs(p, "*")) {
			isAsync = true
			s.next()
		}
	}
	if s.eat("*") {
		isGen = true
	}
	if !isAsync && !isGen && (s.isW("get") || s.isW("set")) && tsIsPropNameStart(s.peek()) {
		accessor = s.tok.val
		s.next()
	}
	shorthand := s.tok.kind == tkIdent
	s.parsePropertyName()
	if s.is("(") || s.is("<") {
		if s.is("<") {
			lo := s.tok.start
			s.parseTypeParams()
			s.blank(lo, s.prevEnd)
		}
		oldA, oldG := s.inAsync, s.inGen
		s.inAsync, s.inGen = isAsync, isGen
		lp := s.tok.start
		s.parseParams(true, false)
		if accessor == "get" {
			s.blank(lp+1, s.prevEnd-1)
		}
		if s.is(":") {
			s.parseReturnTypeAnn()
		}
		s.parseFunctionBody()
		s.inAsync, s.inGen = oldA, oldG
		return
	}
	if isAsync || isGen || accessor != "" {
		s.unexpected()
	}
	if s.eat(":") {
		s.parseAssign()
		return
	}
	if !shorthand {
		s.unexpected()
	}
	if s.eat("=") {
		s.parseAssign()
	}
}

func (s *tsStrip) parsePropertyName() {
	switch s.tok.kind {
	case tkIdent, tkString, tkNumber, tkBigInt, tkPrivate:
		s.next()
	default:
		if !s.is("[") {
			s.unexpected()
		}
		s.next()
		s.parseExpressionIn()
		s.expect("]")
	}
}

// maybeArrow parses an arrow function if one starts here.
func (s *tsStrip) maybeArrow() (tsExpr, bool) {
	lo := s.tok.start
	t := s.tok
	switch {
	case tsIsBindingIdent(t) && (!tIsW(t, "async") || tIs(s.peek(), "=>")):
		if p := s.peek(); tIs(p, "=>") && !p.nl {
			s.next()
			return s.arrowBody(lo, false, -1, -1, -1, -1, -1), true
		}
	case tIsW(t, "async"):
		p := s.peek()
		if p.nl {
			break
		}
		if tsIsBindingIdent(p) {
			if p2 := s.peek2(); tIs(p2, "=>") && !p2.nl {
				s.next()
				s.next()
				return s.arrowBody(lo, true, -1, -1, -1, -1, -1), true
			}
			break
		}
		if tIs(p, "(") || tIs(p, "<") {
			st := s.save()
			s.next()
			if e, ok := s.tryParenArrow(lo, true); ok {
				return e, true
			}
			s.restore(st)
		}
	case tIs(t, "("):
		if s.parenMaybeArrow() {
			return s.tryParenArrow(lo, false)
		}
	case tIs(t, "<"):
		return s.tryParenArrow(lo, false)
	}
	return tsExpr{}, false
}

// parenMaybeArrow is TypeScript's quick look at `(`: false when the
// parenthesis certainly is not an arrow function's parameter list.
func (s *tsStrip) parenMaybeArrow() bool {
	p := s.peek()
	switch {
	case tIs(p, ")"), tIs(p, "..."), tIs(p, "["), tIs(p, "{"), tIs(p, "@"):
		return true
	case p.kind == tkIdent:
		switch p.val {
		case "public", "private", "protected", "readonly", "override":
			return true
		}
		p2 := s.lexAt(p.end)
		return tIs(p2, ":") || tIs(p2, ",") || tIs(p2, "?") || tIs(p2, "=") || tIs(p2, ")")
	}
	return false
}

func (s *tsStrip) tryParenArrow(lo int, async bool) (tsExpr, bool) {
	tpLo, tpHi, lparen, rparen, retLo, retHi := -1, -1, -1, -1, -1, -1
	// Like TypeScript, remember where an arrow head failed to parse so
	// nested parentheses don't retry it exponentially often.
	if s.notArrow[s.tok.start] {
		return tsExpr{}, false
	}
	at := s.tok.start
	whole := s.save()
	ok := s.try(func() {
		if s.is("<") {
			tpLo = s.tok.start
			s.parseTypeParams()
			tpHi = s.prevEnd
		}
		lparen = s.tok.start
		s.parseParams(false, false)
		rparen = s.prevEnd - 1
		if s.is(":") {
			retLo = s.tok.start
			s.parseReturnTypeNoEdit()
			retHi = s.prevEnd
		}
		if !s.is("=>") || s.tok.nl {
			s.fail("")
		}
	})
	if !ok {
		if s.notArrow == nil {
			s.notArrow = map[int]bool{}
		}
		s.notArrow[at] = true
		return tsExpr{}, false
	}
	arrowLo := s.tok.start
	noRet := s.noArrowRet
	e := s.arrowBody(lo, async, tpLo, tpHi, lparen, retLo, retHi)
	if noRet && retLo >= 0 && !s.is(":") {
		// TypeScript: in `x ? (a): b => c`, `(a)` is not an arrow with
		// a return type unless another `:` follows the arrow.
		s.restore(whole)
		return tsExpr{}, false
	}
	if tpLo >= 0 {
		s.blank(tpLo, tpHi)
		if async && tsHasNL(s.src[tpLo:tpHi]) {
			s.overwrite(tpLo, '(')
			s.overwrite(lparen, ' ')
		}
	}
	if retLo >= 0 {
		s.blank(retLo, retHi)
		if tsHasNL(s.src[rparen:arrowLo]) {
			s.blank(rparen, rparen+1)
			pos := retHi - 1
			for pos > 0 && s.src[pos]&0xC0 == 0x80 {
				s.overwrite(pos, ' ')
				pos--
			}
			s.overwrite(pos, ')')
		}
	}
	return e, true
}

// arrowBody parses `=> body` (the current token is `=>`).
func (s *tsStrip) arrowBody(lo int, async bool, tpLo, tpHi, lparen, retLo, retHi int) tsExpr {
	s.next()
	oldA, oldG := s.inAsync, s.inGen
	s.inAsync, s.inGen = async, false
	if s.is("{") {
		s.parseFunctionBody()
	} else {
		s.parseAssign()
	}
	s.inAsync, s.inGen = oldA, oldG
	return tsExpr{lo: lo, end: s.prevEnd, kind: ekArrow, async: async, tpLo: tpLo, lparen: lparen}
}
