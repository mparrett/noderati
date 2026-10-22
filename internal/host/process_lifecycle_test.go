package host

import "testing"

// The event-loop end the way Node runs it (order captured from Node v26):
// uncaughtException listeners keep the process alive, beforeExit repeats
// while its listeners schedule work, then exit, then finalizers.
func TestProcessLifecycleEvents(t *testing.T) {
	p := New([]string{"noderati"})
	p.SetSkipTypeCheck(true)
	_, errs := RunCJS(p, `
		const log = globalThis.__log = [];
		let n = 0;
		process.on("beforeExit", (c) => { log.push("beforeExit " + c + " " + n); if (n++ < 2) setTimeout(() => log.push("more " + n), 1); });
		process.on("exit", (c) => { log.push("exit " + c + " " + process.exitCode); });
		const obj = {};
		process.finalization.register(obj, (o, ev) => log.push("finalize " + (o === obj) + " " + ev));
		process.finalization.registerBeforeExit(obj, (o, ev) => log.push("finalize-be " + ev));
		process.on("uncaughtException", (err, origin) => { log.push("caught " + err.message + " " + origin); process.exitCode = 3; });
		process.on("warning", () => {});
		setTimeout(() => { throw new Error("boom"); }, 1);
	`, "/virtual/life.cjs")
	if len(errs) > 0 {
		t.Fatalf("RunCJS: %v", errs[0])
	}
	code := Finish(p)
	logVal, _ := p.GetVM().GlobalObject.GetOwn("__log")
	got := logVal.Inspect()
	want := `["caught boom uncaughtException", "beforeExit 3 0", "finalize-be beforeExit", "more 1", "beforeExit 3 1", "more 2", "beforeExit 3 2", "exit 3 3", "finalize true exit"]`
	if code != 3 || got != want {
		t.Errorf("code %d, log %s\nwant 3, %s", code, got, want)
	}
}
