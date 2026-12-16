package host

import (
	"testing"

	"github.com/nooga/paserati/pkg/driver"
)

const tickOrderScript = `
const o = [];
Promise.resolve().then(() => { o.push("p1"); process.nextTick(() => { o.push("t1"); Promise.resolve().then(() => o.push("pt")); process.nextTick(() => o.push("t2")); }); }).then(() => o.push("p2")).then(() => o.push("p4"));
Promise.resolve().then(() => o.push("p3"));
process.nextTick(() => o.push("t0"));
queueMicrotask(() => o.push("q"));
setImmediate(() => { Promise.resolve().then(() => o.push("ip")); process.nextTick(() => o.push("it")); o.push("i"); });
(async () => { await null; o.push("a1"); process.nextTick(() => o.push("ta")); await null; o.push("a2"); })();
`

// A nextTick queued inside a promise callback runs only once the whole
// microtask queue has drained; in an ES module entry even a top-level
// tick waits for the module's microtasks. Expected orders captured from
// real Node v26 running the same code as .cjs and as .mjs.
func TestNextTickAfterMicrotasksDrain(t *testing.T) {
	run := func(esm bool) string {
		p := New([]string{"noderati"})
		p.SetSkipTypeCheck(true)
		if esm {
			PrepareESMEntry(p)
		}
		globalThisSet := `globalThis.__order = o;`
		if _, errs := p.RunCode(tickOrderScript+globalThisSet, driver.RunOptions{}); len(errs) > 0 {
			t.Fatalf("RunCode: %v", errs[0])
		}
		val, errs := p.RunCode(`await new Promise(r => setTimeout(r, 5)); globalThis.__order.join(",")`, driver.RunOptions{})
		if len(errs) > 0 {
			t.Fatalf("RunCode: %v", errs[0])
		}
		return val.ToString()
	}
	if got, want := run(true), "p1,p3,q,a1,p2,a2,p4,t0,t1,ta,t2,pt,i,it,ip"; got != want {
		t.Errorf("esm: got  %s\nwant %s", got, want)
	}
}
