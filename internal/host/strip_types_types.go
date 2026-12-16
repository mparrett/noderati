package host

// Types of the TypeScript type stripper. A type never needs edits of its
// own (the enclosing annotation is blanked as a whole), so everything
// here only has to find where a type ends.

// parseTypeAnn blanks `: Type` at the current `:`.
func (s *tsStrip) parseTypeAnn() {
	lo := s.tok.start
	s.next()
	s.parseTypeNoEdit()
	s.blank(lo, s.prevEnd)
}

// parseReturnTypeAnn blanks `: Type` where a type predicate may appear.
func (s *tsStrip) parseReturnTypeAnn() {
	lo := s.tok.start
	s.parseReturnTypeNoEdit()
	s.blank(lo, s.prevEnd)
}

// parseTypeAnnNoEdit skips `: Type` without blanking.
func (s *tsStrip) parseTypeAnnNoEdit() {
	s.expect(":")
	s.parseTypeNoEdit()
}

func (s *tsStrip) parseTypeNoEdit() {
	mark := len(s.ops)
	s.parseType()
	s.ops = s.ops[:mark]
}

// parseReturnTypeNoEdit skips `: Type`, `: x is T`, `: asserts x [is T]`.
func (s *tsStrip) parseReturnTypeNoEdit() {
	mark := len(s.ops)
	s.expect(":")
	s.parseReturnType()
	s.ops = s.ops[:mark]
}

func (s *tsStrip) parseReturnType() {
	if s.isW("asserts") {
		p := s.peek()
		if (p.kind == tkIdent) && !p.nl {
			s.next()
			s.next()
			if s.isW("is") && !s.tok.nl {
				s.next()
				s.parseType()
			}
			return
		}
	}
	if s.tok.kind == tkIdent {
		if p := s.peek(); tIsW(p, "is") && !p.nl {
			s.next()
			s.next()
			s.parseType()
			return
		}
	}
	s.parseType()
}

// isLT: the token opens a type list (possibly glued to a generic
// function type's `<`).
func (s *tsStrip) isLT() bool {
	return s.is("<") || s.is("<<")
}

// splitLT turns a `<<` or `<=` token into a lone `<`, as a type list
// opening may be followed by a generic function type.
func (s *tsStrip) splitLT() {
	if s.tok.kind == tkPunct && len(s.tok.val) > 1 && s.tok.val[0] == '<' {
		t := s.tok
		t.val, t.end = "<", t.start+1
		s.replaceTok(t)
	}
}

func (s *tsStrip) parseType() {
	noCond := s.noCond
	s.noCond = false
	defer func() { s.noCond = noCond }()
	s.splitLT()
	if s.parseFunctionTypeMaybe() {
		return
	}
	s.parseUnionType()
	if s.isW("extends") && !s.tok.nl {
		s.next()
		s.noCond = true
		s.parseTypeInner()
		s.noCond = false
		s.expect("?")
		s.parseType()
		s.expect(":")
		s.parseType()
	}
}

// parseTypeInner parses a type keeping the disallow-conditional flag.
func (s *tsStrip) parseTypeInner() {
	if s.parseFunctionTypeMaybe() {
		return
	}
	s.parseUnionType()
}

func (s *tsStrip) parseFunctionTypeMaybe() bool {
	switch {
	case s.is("<"):
		s.parseTypeParams()
		s.parseParams(true, false)
		s.expect("=>")
		s.parseReturnType()
		return true
	case s.isW("new"), s.isW("abstract") && tIsW(s.peek(), "new"):
		if s.isW("abstract") {
			s.next()
		}
		s.next()
		if s.is("<") {
			s.parseTypeParams()
		}
		s.parseParams(true, false)
		s.expect("=>")
		s.parseReturnType()
		return true
	case s.is("("):
		ok := s.try(func() {
			s.parseParams(true, false)
			if !s.is("=>") {
				s.fail("")
			}
		})
		if ok {
			s.next()
			s.parseReturnType()
			return true
		}
	}
	return false
}

func (s *tsStrip) parseUnionType() {
	lead := s.eat("|")
	s.parseIntersectionType(lead)
	for s.eat("|") {
		s.parseIntersectionType(true)
	}
}

// parseIntersectionType parses `A & B`; after a `|` or `&` an operand may
// be an unparenthesized function type, which swc accepts.
func (s *tsStrip) parseIntersectionType(afterOp bool) {
	if s.eat("&") {
		afterOp = true
	}
	if !(afterOp && s.parseFunctionTypeMaybe()) {
		s.parseTypeOperator()
	}
	for s.eat("&") {
		if !s.parseFunctionTypeMaybe() {
			s.parseTypeOperator()
		}
	}
}

func (s *tsStrip) parseTypeOperator() {
	if s.tok.kind == tkIdent && !s.tok.esc {
		switch s.tok.val {
		case "keyof", "unique", "readonly":
			p := s.peek()
			if !(tIs(p, ")") || tIs(p, ",") || tIs(p, "]") || tIs(p, ">") || tIs(p, "=") ||
				tIs(p, ";") || tIs(p, "|") || tIs(p, "&") || tIs(p, "}") || p.kind == tkEOF) {
				s.next()
				s.parseTypeOperator()
				return
			}
		case "infer":
			if p := s.peek(); p.kind == tkIdent {
				s.next()
				s.next()
				if s.isW("extends") {
					st := s.save()
					s.next()
					noCond := s.noCond
					s.noCond = true
					s.parseTypeInner()
					s.noCond = noCond
					if !noCond && s.is("?") {
						s.restore(st)
					}
				}
				return
			}
		}
	}
	s.parsePostfixType()
}

func (s *tsStrip) parsePostfixType() {
	s.parsePrimaryType()
	for s.is("[") && !s.tok.nl {
		s.next()
		if !s.eat("]") {
			s.parseType()
			s.expect("]")
		}
	}
}

func (s *tsStrip) parsePrimaryType() {
	t := s.tok
	switch t.kind {
	case tkString, tkNumber, tkBigInt, tkTemplate:
		s.next()
		return
	case tkTemplateHead:
		s.next()
		for {
			s.parseType()
			s.rescanTemplate()
			k := s.tok.kind
			s.next()
			if k == tkTemplateTail {
				return
			}
		}
	case tkPunct:
		switch t.val {
		case "-":
			s.next()
			if s.tok.kind != tkNumber && s.tok.kind != tkBigInt {
				s.unexpected()
			}
			s.next()
			return
		case "(":
			s.next()
			s.parseType()
			s.expect(")")
			return
		case "[":
			s.parseTupleType()
			return
		case "{":
			if s.isMappedType() {
				s.parseMappedType()
			} else {
				s.parseObjectType()
			}
			return
		}
		s.fail("Type expected")
	case tkIdent:
		if !t.esc {
			switch t.val {
			case "typeof":
				s.next()
				if s.isW("import") {
					s.parseImportType()
					return
				}
				s.parseEntityName()
				if s.isLT() && !s.tok.nl {
					s.parseTypeArgs()
				}
				return
			case "import":
				s.parseImportType()
				return
			case "asserts":
				if p := s.peek(); p.kind == tkIdent && !p.nl {
					s.parseReturnType()
					return
				}
			case "any", "unknown", "number", "bigint", "boolean", "string", "symbol", "void",
				"undefined", "null", "never", "object":
				// Keyword types take no type arguments: `a as number < b`.
				if !tIs(s.peek(), ".") {
					s.next()
					return
				}
			case "this":
				s.next()
				if s.isW("is") && !s.tok.nl {
					s.next()
					s.parseType()
				}
				return
			}
		}
		s.parseTypeRef()
		return
	}
	s.fail("Type expected")
}

func (s *tsStrip) parseEntityName() {
	s.expectIdent()
	for s.is(".") {
		s.next()
		if s.tok.kind != tkIdent && s.tok.kind != tkPrivate {
			s.unexpected()
		}
		s.next()
	}
}

// parseTypeRef parses `A.B.C<T, U>`.
func (s *tsStrip) parseTypeRef() {
	s.parseEntityName()
	if s.isLT() && !s.tok.nl {
		s.parseTypeArgs()
	}
}

func (s *tsStrip) parseImportType() {
	s.next()
	s.expect("(")
	s.parseType()
	if s.eat(",") && !s.is(")") {
		s.parseObjectLiteral()
		s.eat(",")
	}
	s.expect(")")
	for s.eat(".") {
		s.expectIdent()
	}
	if s.isLT() && !s.tok.nl {
		s.parseTypeArgs()
	}
}

func (s *tsStrip) parseTypeArgs() {
	s.splitLT()
	s.expect("<")
	for {
		s.parseType()
		if !s.eat(",") || s.is(">") {
			break
		}
	}
	s.expect(">")
}

func (s *tsStrip) parseTypeParams() {
	mark := len(s.ops)
	s.expect("<")
	for !s.is(">") {
		for (s.isW("const") || s.isW("in") || s.isW("out")) && s.peek().kind == tkIdent {
			s.next()
		}
		s.expectIdent()
		if s.eatW("extends") {
			s.parseType()
		}
		if s.eat("=") {
			s.parseType()
		}
		if !s.eat(",") {
			break
		}
	}
	s.expect(">")
	s.ops = s.ops[:mark]
}

func (s *tsStrip) parseTupleType() {
	s.expect("[")
	for !s.is("]") {
		s.eat("...")
		if s.tok.kind == tkIdent {
			p := s.peek()
			if tIs(p, ":") || tIs(p, "?") && tIs(s.peek2(), ":") {
				s.next()
				s.eat("?")
				s.next()
			}
		}
		s.parseType()
		s.eat("?")
		if !s.eat(",") {
			break
		}
	}
	s.expect("]")
}

func (s *tsStrip) isMappedType() bool {
	st := s.save()
	defer s.restore(st)
	s.next()
	if s.is("+") || s.is("-") {
		s.next()
		if !s.isW("readonly") {
			return false
		}
	}
	if s.isW("readonly") {
		s.next()
	}
	if !s.is("[") {
		return false
	}
	s.next()
	if s.tok.kind != tkIdent {
		return false
	}
	return tIsW(s.peek(), "in")
}

func (s *tsStrip) parseMappedType() {
	s.expect("{")
	if s.is("+") || s.is("-") {
		s.next()
	}
	s.eatW("readonly")
	s.expect("[")
	s.expectIdent()
	s.expectW("in")
	s.parseType()
	if s.eatW("as") {
		s.parseType()
	}
	s.expect("]")
	if s.is("+") || s.is("-") {
		s.next()
	}
	s.eat("?")
	if s.eat(":") {
		s.parseType()
	}
	s.eat(";")
	s.eat(",")
	s.expect("}")
}

// parseObjectType parses an object type literal or interface body.
func (s *tsStrip) parseObjectType() {
	s.expect("{")
	for !s.is("}") {
		if s.tok.kind == tkEOF {
			s.unexpected()
		}
		s.parseTypeMember()
		if !s.eat(";") && !s.eat(",") && !s.is("}") && !s.tok.nl {
			s.unexpected()
		}
	}
	s.next()
}

func (s *tsStrip) parseTypeMember() {
	if s.is("(") || s.is("<") {
		s.parseSignatureRest()
		return
	}
	if s.isW("new") && (tIs(s.peek(), "(") || tIs(s.peek(), "<")) {
		s.next()
		s.parseSignatureRest()
		return
	}
	for (s.isW("readonly") || s.isW("get") || s.isW("set")) && !s.peek().nl && tsIsPropNameStart(s.peek()) {
		s.next()
	}
	if s.is("[") && s.peek().kind == tkIdent && tIs(s.peek2(), ":") {
		s.next()
		s.next()
		s.parseTypeAnnNoEdit()
		s.expect("]")
		if s.is(":") {
			s.parseTypeAnnNoEdit()
		}
		return
	}
	s.parsePropertyName()
	s.eat("?")
	if s.is("(") || s.is("<") {
		s.parseSignatureRest()
		return
	}
	if s.is(":") {
		s.parseTypeAnnNoEdit()
	}
}

func (s *tsStrip) parseSignatureRest() {
	if s.is("<") {
		s.parseTypeParams()
	}
	s.parseParams(true, false)
	if s.is(":") {
		s.next()
		s.parseReturnType()
	}
}
