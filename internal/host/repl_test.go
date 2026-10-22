package host

import "testing"

// Expected values captured from real Node (v26) running the same script.
func TestNodeREPL(t *testing.T) {
	p := New([]string{"noderati"})
	p.SetSkipTypeCheck(true)
	_, errs := RunCJS(p, `const repl = require('repl');
const { PassThrough } = require('stream');
const res = [Object.keys(repl).sort(), typeof repl.REPL_MODE_SLOPPY, String(repl.REPL_MODE_STRICT), repl.isValidSyntax('1+'), repl.isValidSyntax('let a = 1')];
const rec = new repl.Recoverable(new SyntaxError('x'));
res.push(rec instanceof SyntaxError, rec.err.message);
const input = new PassThrough();
const output = new PassThrough();
let out = '';
output.on('data', (d) => { out += d; });
const r = repl.start({ prompt: '> ', input, output, terminal: false, writer: (v) => JSON.stringify(v) === undefined ? 'undefined' : JSON.stringify(v) });
res.push(r instanceof require('readline').Interface, Object.keys(r.commands).sort(), r.getPrompt());
r.defineCommand('hello', { help: 'Say hello', action(name) { this.output.write('hello ' + name + '\n'); this.displayPrompt(); } });
r.context.foo = 41;
r.on('exit', () => { res.push(out, r.lines); globalThis.__result = JSON.stringify(res); });
for (const l of ['1 + 2', 'foo + 1', 'let x = 5', 'x * 2', 'const k = 3', 'k', 'class C { m() { return 9 } }', 'new C().m()', 'function f() {', '  return 7;', '}', 'f()', '{a: 1}', 'throw new Error("bad")', 'throw 1', '_error', '.hello world', '_', '[1, {a: 2}]', '.nope', '\x60multi', 'line\x60', 'foo(', '1)', '.break', '.exit']) input.write(l + '\n');
`, "/virtual/repl.cjs")
	if len(errs) > 0 {
		t.Fatalf("RunCJS: %v", errs[0])
	}
	Finish(p)
	got, _ := p.GetVM().GlobalObject.GetOwn("__result")
	want := `[["REPLServer","REPL_MODE_SLOPPY","REPL_MODE_STRICT","Recoverable","isValidSyntax","start","writer"],"symbol","Symbol(repl-strict)",false,true,true,"x",true,["break","clear","exit","help","load","save"],"> ","> 3\n> 42\n> undefined\n> 10\n> undefined\n> 3\n> undefined\n> 9\n> | | undefined\n> 7\n> {\"a\":1}\n> Uncaught {}\n> Uncaught 1\n> 1\n> hello world\n> 1\n> [1,{\"a\":2}]\n> Invalid REPL keyword\n> | \"multi\\nline\"\n> | Uncaught {}\n> > ",["1 + 2","foo + 1","let x = 5","x * 2","const k = 3","k","class C { m() { return 9 } }","new C().m()","function f() {","  return 7;","}","f()","{a: 1}","_error","_","[1, {a: 2}]",".nope","` + "`multi\",\"line`" + `","foo("]]`
	if got.ToString() != want {
		t.Errorf("got  %s\nwant %s", got.ToString(), want)
	}
}
