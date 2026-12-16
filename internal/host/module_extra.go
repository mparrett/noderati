package host

import (
	"reflect"
	"strings"

	"github.com/nooga/paserati/pkg/driver"
	"github.com/nooga/paserati/pkg/lexer"
	"github.com/nooga/paserati/pkg/parser"
	"github.com/nooga/paserati/pkg/vm"
)

// syncBuiltinESMExports is module.syncBuiltinESMExports(): every builtin
// already loaded through require() gets its named ESM exports refreshed
// from the current properties of its CommonJS export object, so that
// e.g. `require("fs").readFile = patched` becomes visible to
// `import { readFile } from "fs"` done afterwards.
func syncBuiltinESMExports(p *driver.Paserati) {
	l := loaderFor(p)
	vmInst := p.GetVM()
	for key, def := range l.cache {
		name := key[len("native://"):]
		if def.Type() != vm.TypeObject {
			continue
		}
		rec, err := p.LoadModule(name, ".")
		if err != nil || rec == nil {
			continue
		}
		exports := rec.GetExportValues()
		for export := range exports {
			if export == "default" {
				continue
			}
			if v, err := vmInst.GetProperty(def, export); err == nil {
				exports[export] = v
			}
		}
	}
}

// stripTypeScriptTypes is module.stripTypeScriptTypes's strip-only mode.
// Returns the stripped source, or a Node error code and message.
func stripTypeScriptTypes(source string) (string, string, string) {
	return "", "ERR_UNSUPPORTED_TYPESCRIPT_SYNTAX", "TypeScript type stripping is not supported by noderati"
}

// hasTopLevelAwait reports whether an ES module's top level (outside any
// function) awaits: what makes require() of it throw
// ERR_REQUIRE_ASYNC_MODULE.
func hasTopLevelAwait(source string) bool {
	prog, errs := parser.NewParser(lexer.NewLexer(source)).ParseProgram()
	if len(errs) > 0 || prog == nil {
		return false
	}
	nodeType := reflect.TypeOf((*parser.Node)(nil)).Elem()
	seen := map[uintptr]bool{}
	found := false
	var walkValue func(v reflect.Value)
	var walk func(n parser.Node)
	walk = func(n parser.Node) {
		if found || n == nil {
			return
		}
		rv := reflect.ValueOf(n)
		if rv.Kind() == reflect.Ptr {
			if rv.IsNil() || seen[rv.Pointer()] {
				return
			}
			seen[rv.Pointer()] = true
		}
		switch x := n.(type) {
		case *parser.AwaitExpression:
			found = true
			return
		case *parser.ForOfStatement:
			if x.IsAsync {
				found = true
				return
			}
		case *parser.LetStatement:
			if x.IsAwaitUsing {
				found = true
				return
			}
		case *parser.FunctionLiteral, *parser.ArrowFunctionLiteral, *parser.ShorthandMethod, *parser.ClassBody:
			return
		}
		if rv.Kind() == reflect.Ptr {
			rv = rv.Elem()
		}
		if rv.Kind() == reflect.Struct {
			for i := 0; i < rv.NumField(); i++ {
				if rv.Type().Field(i).IsExported() {
					walkValue(rv.Field(i))
				}
			}
		}
	}
	walkValue = func(v reflect.Value) {
		if found {
			return
		}
		switch v.Kind() {
		case reflect.Interface, reflect.Ptr:
			if v.IsNil() {
				return
			}
			if v.Type().Implements(nodeType) {
				walk(v.Interface().(parser.Node))
				return
			}
			if v.Kind() == reflect.Interface {
				walkValue(v.Elem())
			}
		case reflect.Slice:
			for i := 0; i < v.Len(); i++ {
				walkValue(v.Index(i))
			}
		}
	}
	for _, stmt := range prog.Statements {
		walk(stmt)
	}
	return found
}

// syntaxCheck parses source as a script. On failure it reports the first
// error and whether it sits at the very end of the input (so more input
// could complete it).
func syntaxCheck(source string) (msg string, recoverable bool, ok bool) {
	_, errs := parser.NewParser(lexer.NewLexer(source)).ParseProgram()
	if len(errs) == 0 {
		return "", false, true
	}
	e := errs[0]
	msg = e.Message()
	switch {
	case strings.Contains(msg, "Unterminated template"), strings.Contains(msg, "Unterminated multiline comment"):
		recoverable = true
	case strings.Contains(msg, "Unterminated string"):
		recoverable = false
	default:
		recoverable = e.Pos().StartPos >= len(strings.TrimRight(source, " \t\r\n"))
	}
	return msg, recoverable, false
}
