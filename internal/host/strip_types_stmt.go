package host

// Statements and declarations of the TypeScript type stripper.

type tsStmt struct {
	lo, hi int
	tsDecl bool // swc's is_ts_declare: a body that needs a `;` in its place
	uninst bool // swc's is_uninstantiated: allowed inside an erased namespace
}

// tsDecl describes a declaration parsed by parseDeclaration.
type tsDeclRes struct {
	erase  bool // the whole declaration is type-only
	tsDecl bool
	uninst bool
}

func (s *tsStrip) parseStatement() tsStmt {
	check := s.modOK
	s.modOK = false
	defer func() { s.modOK = check }()
	lo := s.tok.start
	mark := len(s.ops)
	res := tsStmt{lo: lo}
	done := func() tsStmt { res.hi = s.prevEnd; return res }
	t := s.tok

	if t.kind == tkPunct {
		switch t.val {
		case "{":
			s.parseBlock()
			return done()
		case ";":
			s.next()
			return done()
		}
	}
	if t.kind == tkIdent && !t.esc {
		switch t.val {
		case "if":
			s.next()
			s.parseParenExpr()
			s.parseBodyStmt()
			if s.eatW("else") {
				s.parseBodyStmt()
			}
			return done()
		case "for":
			s.parseFor()
			return done()
		case "while":
			s.next()
			s.parseParenExpr()
			s.parseBodyStmt()
			return done()
		case "do":
			s.next()
			s.parseBodyStmt()
			s.expectW("while")
			s.parseParenExpr()
			s.eat(";")
			return done()
		case "with":
			s.next()
			s.parseParenExpr()
			s.parseBodyStmt()
			return done()
		case "return", "throw":
			s.next()
			if t.val == "throw" || !(s.is(";") || s.is("}") || s.tok.kind == tkEOF || s.tok.nl) {
				e := s.parseExpression()
				s.fixArrowArg(e)
			}
			s.consumeSemi()
			return done()
		case "break", "continue":
			s.next()
			if s.tok.kind == tkIdent && !s.tok.nl {
				s.next()
			}
			s.consumeSemi()
			return done()
		case "debugger":
			s.next()
			s.consumeSemi()
			return done()
		case "switch":
			s.next()
			s.parseParenExpr()
			s.expect("{")
			for !s.is("}") {
				if s.eatW("case") {
					s.parseExpression()
				} else {
					s.expectW("default")
				}
				s.expect(":")
				for !s.is("}") && !s.isW("case") && !s.isW("default") {
					s.parseStatement()
				}
			}
			s.next()
			return done()
		case "try":
			s.next()
			s.parseBlock()
			if s.eatW("catch") {
				if s.eat("(") {
					s.parseBindingTarget()
					if s.is(":") {
						s.parseTypeAnn()
					}
					s.expect(")")
				}
				s.parseBlock()
			}
			if s.eatW("finally") {
				s.parseBlock()
			}
			return done()
		case "import":
			if p := s.peek(); !tIs(p, "(") && !tIs(p, ".") {
				if s.parseImport(lo, mark) {
					res.tsDecl = true
				}
				return done()
			}
		case "export":
			res.uninst = s.parseExport(lo, mark, check)
			return done()
		}
	}
	if d, ok := s.parseDeclaration(check); ok {
		if d.erase {
			s.eraseStmt(mark, lo, s.prevEnd)
		}
		res.tsDecl, res.uninst = d.tsDecl, d.uninst
		return done()
	}
	// labeled statement
	if t.kind == tkIdent && tIs(s.peek(), ":") && (t.esc || !tsReserved[t.val]) {
		s.next()
		s.next()
		s.parseStatement()
		return done()
	}
	s.parseExpression()
	s.consumeSemi()
	return done()
}

// parseBodyStmt parses the body of if/for/while/do: a type-only
// declaration there is replaced by `;`.
func (s *tsStrip) parseBodyStmt() {
	b := s.parseStatement()
	if b.tsDecl {
		s.overwrite(b.lo, ';')
	}
}

func (s *tsStrip) fixArrowArg(e tsExpr) {
	if e.kind == ekArrow && !e.async && e.tpLo >= 0 && tsHasNL(s.src[e.tpLo:e.lparen]) {
		s.overwrite(e.lparen, ' ')
		s.overwrite(e.tpLo, '(')
	}
}

func (s *tsStrip) parseBlock() {
	s.expect("{")
	for !s.is("}") {
		if s.tok.kind == tkEOF {
			s.unexpected()
		}
		s.parseStatement()
	}
	s.next()
}

func (s *tsStrip) parseParenExpr() {
	s.expect("(")
	noIn, nar := s.noIn, s.noArrowRet
	s.noIn, s.noArrowRet = false, false
	s.parseExpression()
	s.noIn, s.noArrowRet = noIn, nar
	s.expect(")")
}

func (s *tsStrip) parseFor() {
	s.next()
	if s.isW("await") {
		s.next()
	}
	s.expect("(")
	oldNoIn := s.noIn
	s.noIn = true
	forInOf := false
	switch {
	case s.is(";"):
	case s.isVarStart():
		n := s.parseVarDecl()
		forInOf = n == 1 && (s.isW("of") || s.isW("in"))
	default:
		s.parseExpression()
		forInOf = s.isW("of") || s.isW("in")
	}
	s.noIn = false
	if forInOf {
		if s.eatW("in") {
			s.parseExpression()
		} else {
			s.next()
			s.parseAssign()
		}
	} else {
		s.expect(";")
		if !s.is(";") {
			s.parseExpression()
		}
		s.expect(";")
		if !s.is(")") {
			s.parseExpression()
		}
	}
	s.expect(")")
	s.noIn = oldNoIn
	s.parseBodyStmt()
}

func (s *tsStrip) isVarStart() bool {
	switch {
	case s.isW("var"), s.isW("const"):
		return true
	case s.isW("let"):
		p := s.peek()
		return p.kind == tkIdent || tIs(p, "[") || tIs(p, "{")
	case s.isW("using"):
		p := s.peek()
		return tsIsBindingIdent(p) && !p.nl && !tIsW(p, "in") && !tIsW(p, "of")
	case s.isW("await"):
		p := s.peek()
		if tIsW(p, "using") && !p.nl {
			p2 := s.peek2()
			return tsIsBindingIdent(p2) && !p2.nl
		}
	}
	return false
}

// parseVarDecl parses `var|let|const|using a: T = x, ...` without the
// terminating semicolon and returns the number of declarators.
func (s *tsStrip) parseVarDecl() int {
	if s.isW("await") {
		s.next()
	}
	s.next()
	n := 0
	for {
		n++
		isIdent := s.tok.kind == tkIdent
		s.parseBindingTarget()
		if isIdent && s.is("!") {
			s.blank(s.tok.start, s.tok.end)
			s.next()
		}
		if s.is(":") {
			s.parseTypeAnn()
		}
		if s.eat("=") {
			s.parseAssign()
		}
		if !s.eat(",") {
			return n
		}
	}
}

// parseDeclaration parses a declaration if one starts here.
func (s *tsStrip) parseDeclaration(check bool) (tsDeclRes, bool) {
	t := s.tok
	if t.kind == tkPunct && t.val == "@" {
		s.parseDecorators()
		if s.isW("export") {
			s.next()
			s.eatW("default")
		}
		if !s.isW("class") && !s.isW("abstract") {
			// swc lets decorators precede other declarations.
			return s.parseDeclaration(check)
		}
		s.parseClassDecl()
		return tsDeclRes{}, true
	}
	if t.kind != tkIdent || t.esc {
		return tsDeclRes{}, false
	}
	p := s.peek()
	sameLineIdent := p.kind == tkIdent && !p.nl
	switch t.val {
	case "var", "let", "const", "using", "await":
		if t.val == "const" && tIsW(p, "enum") {
			s.next()
			s.parseEnum(t.start)
			return tsDeclRes{}, true
		}
		if s.isVarStart() {
			s.parseVarDecl()
			s.consumeSemi()
			return tsDeclRes{}, true
		}
	case "function":
		if !s.parseFunction(false) {
			return tsDeclRes{erase: true, tsDecl: true}, true
		}
		return tsDeclRes{}, true
	case "async":
		if tIsW(p, "function") && !p.nl {
			s.next()
			if !s.parseFunction(false) {
				return tsDeclRes{erase: true, tsDecl: true}, true
			}
			return tsDeclRes{}, true
		}
	case "class":
		s.parseClassDecl()
		return tsDeclRes{}, true
	case "abstract":
		if tIsW(p, "class") && !p.nl {
			s.parseClassDecl()
			return tsDeclRes{}, true
		}
	case "interface":
		if sameLineIdent {
			s.parseInterface()
			return tsDeclRes{erase: true, tsDecl: true, uninst: true}, true
		}
	case "type":
		if sameLineIdent {
			s.parseTypeAlias()
			return tsDeclRes{erase: true, tsDecl: true, uninst: true}, true
		}
	case "enum":
		if p.kind == tkIdent {
			s.parseEnum(t.start)
			return tsDeclRes{}, true
		}
	case "namespace":
		if p.kind == tkIdent {
			return s.parseModule(false, check), true
		}
	case "module":
		if (p.kind == tkIdent || p.kind == tkString) && !p.nl {
			return s.parseModule(false, check), true
		}
	case "global":
		if tIs(p, "{") && !p.nl {
			return s.parseModule(false, check), true
		}
	case "declare":
		// swc accepts a line break after `declare`, except before `module`
		// (`declare\nmodule\n"x"` are three expression statements).
		if p.kind != tkIdent || p.nl && p.val == "module" {
			break
		}
		switch p.val {
		case "var", "let", "const", "function", "class", "enum", "namespace", "module", "global",
			"abstract", "type", "interface", "async", "using":
			s.next()
			mark := len(s.ops)
			var d tsDeclRes
			switch p.val {
			case "namespace", "module", "global":
				d = s.parseModule(true, check)
			case "type":
				s.parseTypeAlias()
				d.uninst = true
			case "interface":
				s.parseInterface()
				d.uninst = true
			default:
				var ok bool
				if d, ok = s.parseDeclaration(false); !ok {
					s.unexpected()
				}
			}
			s.ops = s.ops[:mark]
			return tsDeclRes{erase: true, tsDecl: true, uninst: d.uninst}, true
		}
	}
	return tsDeclRes{}, false
}

func (s *tsStrip) parseInterface() {
	s.next()
	s.expectIdent()
	if s.is("<") {
		s.parseTypeParams()
	}
	if s.eatW("extends") {
		for {
			s.parseTypeRef()
			if !s.eat(",") {
				break
			}
		}
	}
	s.parseObjectType()
}

func (s *tsStrip) parseTypeAlias() {
	s.next()
	s.expectIdent()
	if s.is("<") {
		s.parseTypeParams()
	}
	s.expect("=")
	s.parseType()
	s.consumeSemi()
}

func (s *tsStrip) parseEnum(lo int) {
	s.next()
	s.expectIdent()
	s.expect("{")
	for !s.is("}") {
		s.parsePropertyName()
		if s.eat("=") {
			s.parseAssign()
		}
		if !s.eat(",") {
			break
		}
	}
	s.expect("}")
	s.unsupported(lo, tsMsgEnum)
}

// parseModule parses namespace/module/global declarations; the keyword
// is the current token.
func (s *tsStrip) parseModule(declare, check bool) tsDeclRes {
	lo := s.tok.start
	kw := s.tok.val
	s.next()
	strName := false
	if kw != "global" {
		if s.tok.kind == tkString {
			strName = true
			s.next()
		} else {
			s.expectIdent()
			for s.eat(".") {
				s.expectIdent()
			}
		}
	}
	if check && kw == "module" && !strName {
		s.modErrs = append(s.modErrs, tsMsgModule)
	}
	if !s.is("{") {
		// `declare module "x";`
		s.consumeSemi()
		return tsDeclRes{erase: true, tsDecl: true}
	}
	s.next()
	uninst := true
	saved := s.modOK
	for !s.is("}") {
		if s.tok.kind == tkEOF {
			s.unexpected()
		}
		s.modOK = check
		st := s.parseStatement()
		uninst = uninst && st.uninst
	}
	s.modOK = saved
	s.next()
	ts := declare || strName || kw == "global" && declare
	if ts || uninst {
		return tsDeclRes{erase: true, tsDecl: ts, uninst: uninst}
	}
	s.unsupported(lo, tsMsgNamespace)
	return tsDeclRes{}
}

// parseImport parses an import declaration; it reports whether it was a
// type-only one (and so erased).
func (s *tsStrip) parseImport(lo, mark int) bool {
	s.next()
	if s.tok.kind == tkString {
		s.next()
		s.parseImportAttributes()
		s.consumeSemi()
		return false
	}
	if s.isW("source") || s.isW("defer") {
		p := s.peek()
		if tIs(p, "*") || p.kind == tkIdent && !(tIsW(p, "from") && s.peek2().kind == tkString) {
			s.next()
		}
	}
	typeOnly := false
	if s.isW("type") {
		p := s.peek()
		switch {
		case tIs(p, "{"), tIs(p, "*"):
			typeOnly = true
		case p.kind == tkIdent:
			if tIsW(p, "from") {
				typeOnly = s.peek2().kind != tkString
			} else {
				typeOnly = true
			}
		}
		if typeOnly {
			s.next()
		}
	}
	if s.tok.kind == tkIdent {
		s.next()
		if s.is("=") {
			s.next()
			if s.isW("require") && tIs(s.peek(), "(") {
				s.next()
				s.next()
				if s.tok.kind != tkString {
					s.unexpected()
				}
				s.next()
				s.expect(")")
			} else {
				s.expectIdent()
				for s.eat(".") {
					s.expectIdent()
				}
			}
			s.consumeSemi()
			if typeOnly {
				s.eraseStmt(mark, lo, s.prevEnd)
				return true
			}
			s.unsupported(lo, tsMsgImportEq)
			return false
		}
		s.eat(",")
	}
	if s.eat("*") {
		s.expectW("as")
		s.expectIdent()
	} else if s.is("{") {
		s.parseSpecifiers()
	}
	s.expectW("from")
	if s.tok.kind != tkString {
		s.unexpected()
	}
	s.next()
	s.parseImportAttributes()
	s.consumeSemi()
	if typeOnly {
		s.eraseStmt(mark, lo, s.prevEnd)
		return true
	}
	return false
}

func (s *tsStrip) parseImportAttributes() {
	if s.isW("with") || s.isW("assert") && !s.tok.nl {
		s.next()
		s.expect("{")
		for !s.is("}") {
			s.parsePropertyName()
			s.expect(":")
			s.parseAssign()
			if !s.eat(",") {
				break
			}
		}
		s.expect("}")
	}
}

// parseSpecifiers parses `{ a, type b as c, ... }` of an import or
// export, blanking the type-only ones along with their comma.
func (s *tsStrip) parseSpecifiers() {
	s.expect("{")
	for !s.is("}") {
		lo := s.tok.start
		typeOnly := false
		if s.isW("type") {
			p := s.peek()
			switch {
			case tIs(p, ","), tIs(p, "}"):
			case tIsW(p, "as"):
				// `type as` and `type as as x` import `as` type-only;
				// `type as x` and `type as as` rename `type`.
				p2 := s.peek2()
				typeOnly = tIs(p2, ",") || tIs(p2, "}") ||
					tIsW(p2, "as") && s.lexAt(p2.end).kind == tkIdent
			case p.kind == tkIdent || p.kind == tkString:
				typeOnly = true
			}
			if typeOnly {
				s.next()
			}
		}
		if s.tok.kind != tkIdent && s.tok.kind != tkString {
			s.unexpected()
		}
		s.next()
		if s.eatW("as") {
			if s.tok.kind != tkIdent && s.tok.kind != tkString {
				s.unexpected()
			}
			s.next()
		}
		if typeOnly {
			hi := s.prevEnd
			if s.is(",") {
				hi = s.tok.end
			}
			s.blank(lo, hi)
		}
		if !s.eat(",") {
			break
		}
	}
	s.expect("}")
}

// parseExport parses an export declaration; it reports whether it is
// uninstantiated (exports only types).
func (s *tsStrip) parseExport(lo, mark int, check bool) bool {
	s.next()
	switch {
	case s.is("="):
		s.next()
		s.parseExpression()
		s.consumeSemi()
		s.unsupported(lo, tsMsgExportAssig)
		return false
	case s.isW("as"):
		s.next()
		s.expectW("namespace")
		s.expectIdent()
		s.consumeSemi()
		return false
	case s.isW("import"):
		s.next()
		if s.isW("type") && s.peek().kind == tkIdent {
			s.next()
		}
		s.expectIdent()
		s.expect("=")
		if s.isW("require") && tIs(s.peek(), "(") {
			s.next()
			s.next()
			s.next()
			s.expect(")")
		} else {
			s.expectIdent()
			for s.eat(".") {
				s.expectIdent()
			}
		}
		s.consumeSemi()
		s.unsupported(lo, tsMsgImportEq)
		return false
	case s.isW("default"):
		s.next()
		p := s.peek()
		switch {
		case s.isW("interface") && p.kind == tkIdent:
			s.parseInterface()
			s.eraseStmt(mark, lo, s.prevEnd)
			return false
		case s.isW("function"), s.isW("async") && tIsW(p, "function") && !p.nl:
			if s.isW("async") {
				s.next()
			}
			if !s.parseFunction(false) {
				s.eraseStmt(mark, lo, s.prevEnd)
			}
			return false
		case s.isW("class"), s.isW("abstract") && tIsW(p, "class"), s.is("@"):
			s.parseDecorators()
			s.parseClassDecl()
			return false
		}
		s.parseAssign()
		s.consumeSemi()
		return false
	case s.isW("type") && (tIs(s.peek(), "{") || tIs(s.peek(), "*")):
		s.next()
		if s.eat("*") {
			if s.eatW("as") {
				s.expectIdent()
			}
		} else {
			s.parseSpecifiers()
		}
		if s.eatW("from") {
			s.next()
			s.parseImportAttributes()
		}
		s.consumeSemi()
		s.eraseStmt(mark, lo, s.prevEnd)
		return false
	case s.is("*"):
		s.next()
		if s.eatW("as") {
			if s.tok.kind != tkIdent && s.tok.kind != tkString {
				s.unexpected()
			}
			s.next()
		}
		s.expectW("from")
		s.next()
		s.parseImportAttributes()
		s.consumeSemi()
		return false
	case s.is("{"):
		s.parseSpecifiers()
		if s.eatW("from") {
			s.next()
			s.parseImportAttributes()
		}
		s.consumeSemi()
		return false
	}
	d, ok := s.parseDeclaration(check)
	if !ok {
		s.unexpected()
	}
	if d.erase {
		s.eraseStmt(mark, lo, s.prevEnd)
	}
	return d.uninst
}

// parseFunction parses `function* name<T>(params): R { body }` from the
// `function` keyword; it reports whether there was a body (an overload
// signature has none).
func (s *tsStrip) parseFunction(isExpr bool) bool {
	async := s.prevTokIs("async")
	s.next()
	gen := s.eat("*")
	if s.tok.kind == tkIdent && !s.is("(") {
		s.next()
	}
	if s.is("<") {
		lo := s.tok.start
		s.parseTypeParams()
		s.blank(lo, s.prevEnd)
	}
	oldA, oldG := s.inAsync, s.inGen
	s.inAsync, s.inGen = async, gen
	s.parseParams(true, false)
	if s.is(":") {
		s.parseReturnTypeAnn()
	}
	if s.is("{") {
		s.parseFunctionBody()
		s.inAsync, s.inGen = oldA, oldG
		return true
	}
	s.inAsync, s.inGen = oldA, oldG
	if isExpr {
		s.unexpected()
	}
	s.consumeSemi()
	return false
}

func (s *tsStrip) prevTokIs(w string) bool {
	if n := len(s.toks); n >= 2 {
		return tIsW(s.toks[n-2], w)
	}
	return false
}

func (s *tsStrip) parseFunctionBody() {
	noIn, nar := s.noIn, s.noArrowRet
	s.noIn, s.noArrowRet = false, false
	s.parseBlock()
	s.noIn, s.noArrowRet = noIn, nar
}

// parseParams parses a parenthesized parameter list. A leading `this`
// parameter (when allowed) is blanked with its comma; parameter
// properties (ctor) are reported.
func (s *tsStrip) parseParams(allowThis, ctor bool) {
	s.expect("(")
	noIn, nar := s.noIn, s.noArrowRet
	s.noIn, s.noArrowRet = false, false
	first := true
	for !s.is(")") {
		plo := s.tok.start
		if s.is("@") {
			s.parseDecorators()
		}
		paramProp := false
		for s.tok.kind == tkIdent && !s.tok.esc {
			switch s.tok.val {
			case "public", "private", "protected", "readonly", "override":
				p := s.peek()
				if p.kind == tkIdent || tIs(p, "[") || tIs(p, "{") || tIs(p, "...") {
					paramProp = true
					s.next()
					continue
				}
			}
			break
		}
		isThis := allowThis && first && s.isW("this")
		s.eat("...")
		s.parseBindingTarget()
		if s.is("?") {
			s.blank(s.tok.start, s.tok.end)
			s.next()
		}
		if s.is(":") {
			s.parseTypeAnn()
		}
		if s.eat("=") {
			s.parseAssign()
		}
		if paramProp {
			if ctor {
				s.unsupported(plo, tsMsgParamProp)
			} else {
				s.fail("A parameter property is only allowed in a constructor implementation.")
			}
		}
		if isThis {
			hi := s.prevEnd
			if s.is(",") {
				hi = s.tok.end
			}
			s.blank(plo, hi)
		}
		first = false
		if !s.eat(",") {
			break
		}
	}
	s.expect(")")
	s.noIn, s.noArrowRet = noIn, nar
}

func (s *tsStrip) parseBindingTarget() {
	noIn, nar := s.noIn, s.noArrowRet
	s.noIn, s.noArrowRet = false, false
	defer func() { s.noIn, s.noArrowRet = noIn, nar }()
	switch {
	case s.is("["):
		s.next()
		for !s.is("]") {
			if s.eat(",") {
				continue
			}
			s.eat("...")
			s.parseBindingTarget()
			if s.eat("=") {
				s.parseAssign()
			}
			if !s.eat(",") {
				break
			}
		}
		s.expect("]")
	case s.is("{"):
		s.next()
		for !s.is("}") {
			if s.eat("...") {
				s.parseBindingTarget()
			} else {
				shorthand := s.tok.kind == tkIdent
				s.parsePropertyName()
				if s.eat(":") {
					s.parseBindingTarget()
				} else if !shorthand {
					s.unexpected()
				}
				if s.eat("=") {
					s.parseAssign()
				}
			}
			if !s.eat(",") {
				break
			}
		}
		s.expect("}")
	default:
		if s.tok.kind != tkIdent {
			s.unexpected()
		}
		s.next()
	}
}

func (s *tsStrip) parseDecorators() {
	for s.eat("@") {
		if s.is("(") {
			s.parseParenExpr()
			continue
		}
		s.expectIdent()
		for {
			switch {
			case s.eat("."):
				if s.tok.kind != tkIdent && s.tok.kind != tkPrivate {
					s.unexpected()
				}
				s.next()
				continue
			case s.is("!") && !s.tok.nl:
				s.blank(s.tok.start, s.tok.end)
				s.next()
				continue
			case s.is("<"):
				taLo := s.tok.start
				if s.try(func() { s.parseTypeArgs() }) {
					s.blank(taLo, s.prevEnd)
					continue
				}
			case s.is("("):
				s.parseArgs()
				continue
			}
			break
		}
	}
}

// parseClassDecl parses `[abstract] class ...` at the current token.
func (s *tsStrip) parseClassDecl() {
	if s.isW("abstract") {
		s.blank(s.tok.start, s.tok.end)
		s.next()
	}
	s.parseClass()
}

func (s *tsStrip) parseClass() {
	s.expectW("class")
	if s.tok.kind == tkIdent && !s.isW("extends") && !s.isW("implements") {
		s.next()
	}
	if s.is("<") {
		lo := s.tok.start
		s.parseTypeParams()
		s.blank(lo, s.prevEnd)
	}
	if s.eatW("extends") {
		s.parseLHS()
		if s.is("<") {
			lo := s.tok.start
			s.parseTypeArgs()
			s.blank(lo, s.prevEnd)
		}
	}
	if s.isW("implements") {
		lo := s.tok.start
		s.next()
		for {
			s.parseTypeRef()
			if !s.eat(",") {
				break
			}
		}
		s.blank(lo, s.prevEnd)
	}
	s.expect("{")
	oldA, oldG := s.inAsync, s.inGen
	for !s.is("}") {
		if s.tok.kind == tkEOF {
			s.unexpected()
		}
		s.parseClassMember()
		s.inAsync, s.inGen = oldA, oldG
	}
	s.next()
}

func (s *tsStrip) parseClassMember() {
	lo := s.tok.start
	mark := len(s.ops)
	if s.eat(";") {
		return
	}
	hasDecor := false
	if s.is("@") {
		s.parseDecorators()
		hasDecor = true
	}
	modStart := s.tok.start
	if s.isW("static") && tIs(s.peek(), "{") {
		s.next()
		s.inAsync, s.inGen = false, false
		s.parseFunctionBody()
		return
	}
	var mods []tsToken
	var isStatic, isAbstract, isDeclare, hasAccess, isReadonly, isOverride, isAccessor bool
	for s.tok.kind == tkIdent && !s.tok.esc {
		w := s.tok.val
		switch w {
		case "static", "public", "private", "protected", "readonly", "abstract", "override",
			"declare", "accessor":
		default:
			w = ""
		}
		if w == "" {
			break
		}
		p := s.peek()
		if !tsCanFollowModifier(p) || p.nl {
			break
		}
		switch w {
		case "static":
			isStatic = true
		case "public", "private", "protected":
			hasAccess = true
		case "readonly":
			isReadonly = true
		case "abstract":
			isAbstract = true
		case "override":
			isOverride = true
		case "declare":
			isDeclare = true
		case "accessor":
			isAccessor = true
		}
		mods = append(mods, s.tok)
		s.next()
	}
	stripMods := func() {
		after := s.tokAfter(mods)
		for i, m := range mods {
			nx := after
			if i+1 < len(mods) {
				nx = mods[i+1]
			}
			if nx.nl || !tsCanFollowModifier(nx) {
				return
			}
			switch m.val {
			case "static":
				continue
			case "readonly", "public", "protected", "private", "override":
				s.blank(m.start, m.end)
			default:
				return
			}
		}
	}

	// index signature
	if s.is("[") && s.peek().kind == tkIdent && tIs(s.peek2(), ":") {
		s.next()
		s.next()
		s.parseTypeAnnNoEdit()
		s.expect("]")
		if s.is(":") {
			s.parseTypeAnnNoEdit()
		}
		s.classMemberEnd()
		s.ops = s.ops[:mark]
		s.blank(lo, s.prevEnd)
		return
	}

	isAsync, isGen, accessorKind := false, false, ""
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
		accessorKind = s.tok.val
		s.next()
	}
	keyLo := s.tok.start
	keyTok := s.tok
	computed := s.is("[")
	private := s.tok.kind == tkPrivate
	s.parsePropertyName()
	_ = keyLo
	keyName := ""
	if keyTok.kind == tkIdent && !keyTok.esc && !computed {
		keyName = keyTok.val
	}
	isCtor := !isStatic && !computed && (keyName == "constructor" ||
		keyTok.kind == tkString && s.src[keyTok.start+1:keyTok.end-1] == "constructor")
	optional := false
	if s.is("?") {
		optional = true
		s.blank(s.tok.start, s.tok.end)
		s.next()
	}
	if s.is("!") {
		s.blank(s.tok.start, s.tok.end)
		s.next()
	}
	_ = optional
	hazardKey := computed || keyName == "in" || keyName == "instanceof"

	if s.is("(") || s.is("<") {
		if s.is("<") {
			tlo := s.tok.start
			s.parseTypeParams()
			s.blank(tlo, s.prevEnd)
		}
		s.inAsync, s.inGen = isAsync, isGen
		s.parseParams(true, isCtor && accessorKind == "")
		if s.is(":") {
			s.parseReturnTypeAnn()
		}
		hasBody := s.is("{")
		if hasBody {
			s.parseFunctionBody()
		} else {
			s.classMemberEnd()
		}
		if !hasBody || isAbstract {
			s.ops = s.ops[:mark]
			s.blank(lo, s.prevEnd)
			return
		}
		stripMods()
		if !private && (isOverride || hasAccess) && !isStatic && !hasDecor && (hazardKey || isGen) {
			s.overwrite(lo, ';')
		}
		return
	}

	// property or auto-accessor
	typeLo := -1
	if s.is(":") {
		typeLo = s.tok.start
		s.parseTypeAnn()
	}
	hasValue := false
	if s.eat("=") {
		hasValue = true
		s.parseAssign()
	}
	s.classMemberEnd()
	if isDeclare || isAbstract {
		s.ops = s.ops[:mark]
		s.blank(lo, s.prevEnd)
		return
	}
	stripMods()
	if private || isAccessor {
		return
	}
	if !hasValue && typeLo >= 0 && (keyName == "get" || keyName == "set" || keyName == "static") {
		s.overwrite(typeLo, ';')
	}
	if !isStatic && (isReadonly || isOverride || hasAccess) && !hasDecor && hazardKey {
		s.overwrite(modStart, ';')
	}
}

// tokAfter is the token following the last modifier: the one at the
// start of the member's key.
func (s *tsStrip) tokAfter(mods []tsToken) tsToken {
	if len(mods) == 0 {
		return s.tok
	}
	return s.lexAt(mods[len(mods)-1].end)
}

func (s *tsStrip) classMemberEnd() {
	if s.eat(";") || s.is("}") || s.tok.nl || s.tok.kind == tkEOF {
		return
	}
	s.unexpected()
}
