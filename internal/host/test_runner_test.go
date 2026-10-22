package host

import (
	"regexp"
	"strings"
	"testing"
)

// The spec reporter output for a file exercising most of node:test,
// durations normalized; expected text captured from real Node (v26).
func TestNodeTestRunnerSpecOutput(t *testing.T) {
	p := New([]string{"noderati"})
	p.SetSkipTypeCheck(true)
	_, errs := RunCJS(p, "globalThis.__out = []; process.stdout.write = (s) => { globalThis.__out.push(String(s)); return true; };\n"+`const test = require('node:test');
const assert = require('node:assert');
const { describe, it, before, after, beforeEach, afterEach, mock } = test;

test('sync pass', () => {
  assert.strictEqual(1, 1);
});

test('async pass', async () => {
  await new Promise((r) => setTimeout(r, 5));
});

test('fails', () => {
  assert.strictEqual(1, 2);
});

test('with subtests', async (t) => {
  await t.test('sub a', () => {});
  await t.test('sub b', (t) => { t.diagnostic('hello diag'); });
});

test.skip('skipped one', () => {});
test('todo one', { todo: true }, () => {});
test('runtime skip', (t) => { t.skip('nope'); });

describe('suite', () => {
  const log = [];
  before(() => log.push('before'));
  beforeEach(() => log.push('beforeEach'));
  afterEach(() => log.push('afterEach'));
  after(() => log.push('after'));
  it('first', () => { log.push('first'); });
  it('second', () => { log.push('second'); assert.deepStrictEqual(log, ['before', 'beforeEach', 'first', 'afterEach', 'beforeEach', 'second']); });
  describe('nested', () => {
    it('inner', () => {});
  });
});

test('mocks', () => {
  const fn = mock.fn((a, b) => a + b);
  assert.strictEqual(fn(1, 2), 3);
  assert.strictEqual(fn.mock.callCount(), 1);
  assert.deepStrictEqual(fn.mock.calls[0].arguments, [1, 2]);
  assert.strictEqual(fn.mock.calls[0].result, 3);
  const obj = { m(x) { return x * 2; } };
  const spy = mock.method(obj, 'm');
  assert.strictEqual(obj.m(4), 8);
  assert.strictEqual(spy.mock.callCount(), 1);
  spy.mock.mockImplementation(() => 99);
  assert.strictEqual(obj.m(1), 99);
  spy.mock.restore();
  assert.strictEqual(obj.m(1), 2);
});
`, "/virtual/tt.cjs")
	if len(errs) > 0 {
		t.Fatalf("RunCJS: %v", errs[0])
	}
	code := Finish(p)
	outVal, _ := p.GetVM().GlobalObject.GetOwn("__out")
	arr := outVal.AsArray()
	var b strings.Builder
	for i := 0; i < arr.Length(); i++ {
		b.WriteString(arr.Get(i).ToString())
	}
	got := regexp.MustCompile(` \([0-9.e-]+ms\)`).ReplaceAllString(b.String(), "")
	got = regexp.MustCompile(`duration_ms [0-9.e-]+`).ReplaceAllString(got, "duration_ms X")
	if i := strings.Index(got, "failing tests:"); i >= 0 {
		got = got[:i+len("failing tests:")] + "\n"
	}
	want := `✔ sync pass
✔ async pass
✖ fails
▶ with subtests
  ✔ sub a
  ✔ sub b
  ℹ hello diag
✔ with subtests
﹣ skipped one # SKIP
✔ todo one # TODO
﹣ runtime skip # nope
▶ suite
  ✔ first
  ✔ second
  ▶ nested
    ✔ inner
  ✔ nested
✔ suite
✔ mocks
ℹ tests 13
ℹ suites 2
ℹ pass 9
ℹ fail 1
ℹ cancelled 0
ℹ skipped 2
ℹ todo 1
ℹ duration_ms X

✖ failing tests:
`
	if code != 1 || got != want {
		t.Errorf("exit %d\ngot:\n%s\nwant:\n%s", code, got, want)
	}
}

func TestNodeTestIsSchemeOnly(t *testing.T) {
	got := runScriptString(t, `
		import { isBuiltin, builtinModules } from "node:module";
		import test from "node:test";
		import * as reporters from "node:test/reporters";
		JSON.stringify([isBuiltin("node:test"), isBuiltin("test"), builtinModules.includes("node:test"),
			builtinModules.includes("test"), typeof test, typeof test.describe, Object.keys(reporters).sort()])
	`)
	if want := `[true,false,true,false,"function","function",["default","dot","junit","lcov","spec","tap"]]`; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}
