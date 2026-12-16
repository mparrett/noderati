package host

import (
	"encoding/json"
	"sort"
	"strings"
	"testing"
)

// nodeEnumerableGlobalsV26 is `for (const k in globalThis)` in Node v26.3.0,
// both at startup and after requiring every builtin below: requiring a
// builtin adds no enumerable global.
var nodeEnumerableGlobalsV26 = []string{
	"global", "clearImmediate", "setImmediate", "clearInterval",
	"clearTimeout", "setInterval", "setTimeout", "queueMicrotask",
	"structuredClone", "atob", "btoa", "performance", "fetch", "crypto",
	"navigator", "sessionStorage",
}

// paseratiHiddenGlobals are Node-enumerable globals that noderati keeps
// non-enumerable: paserati's engine builtins, and sessionStorage, which
// Node has only in a build with SQLite (noderati has no node:sqlite).
var paseratiHiddenGlobals = map[string]bool{
	"sessionStorage": true,
	"global":         true, "clearTimeout": true, "setTimeout": true,
	"queueMicrotask": true, "structuredClone": true, "atob": true,
	"btoa": true, "performance": true, "fetch": true,
}

// Builtin module exports must not become globals: paserati copies a native
// module's exports into the global scope (nooga/paserati#747), which made
// `typeof fchown` "function" and failed Node's leaked-globals check in
// test/common on every test once process 'exit' fired.
func TestBuiltinExportsDoNotLeakIntoGlobals(t *testing.T) {
	got, _ := runCJSFiles(t, map[string]string{"main.cjs": `
		const names = () => { const a = []; for (const k in globalThis) a.push(k); return a.sort(); };
		const bare = () => [typeof fchown, typeof dirname, typeof WriteStream, typeof cpus, typeof Script, typeof realpathSync];
		const before = names(), bareBefore = bare();
		for (const m of ["fs", "fs/promises", "path", "os", "util", "vm", "stream", "child_process",
			"http", "https", "net", "dns", "dgram", "tls", "worker_threads", "url", "crypto", "zlib",
			"events", "buffer", "module", "string_decoder", "tty", "v8", "assert", "readline", "timers",
			"querystring", "perf_hooks", "async_hooks"]) require(m);
		module.exports = JSON.stringify({ before, after: names(), bareBefore, bareAfter: bare(),
			own: Object.getOwnPropertyDescriptor(globalThis, "fchown") === undefined && "fchown" in globalThis === false });
	`}, "main.cjs")
	var res struct {
		Before, After         []string
		BareBefore, BareAfter []string
		Own                   bool
	}
	if err := json.Unmarshal([]byte(got), &res); err != nil {
		t.Fatalf("%v: %s", err, got)
	}
	var want []string
	for _, n := range nodeEnumerableGlobalsV26 {
		if !paseratiHiddenGlobals[n] {
			want = append(want, n)
		}
	}
	sort.Strings(want)
	for _, phase := range []struct {
		name string
		got  []string
	}{{"before", res.Before}, {"after require", res.After}} {
		if strings.Join(phase.got, ",") != strings.Join(want, ",") {
			t.Errorf("for-in globalThis %s:\n got  %v\n want %v", phase.name, phase.got, want)
		}
	}
	for i, ty := range append(res.BareBefore, res.BareAfter...) {
		if ty != "undefined" {
			t.Errorf("bare builtin export #%d is %q, want undefined", i%6, ty)
		}
	}
	if !res.Own {
		t.Errorf("fchown is reachable through globalThis")
	}
}

// A program's own globals are untouched: one that happens to share a
// builtin export's name, and an ordinary enumerable property.
func TestProgramGlobalsSurviveExportSweep(t *testing.T) {
	got, _ := runCJSFiles(t, map[string]string{"main.cjs": `
		require("vm").runInThisContext("var dirname = 'mine'");
		globalThis.fchown = 7;
		require("path"); require("stream");
		module.exports = JSON.stringify([dirname, fchown, Object.keys(globalThis).includes("fchown"),
			require("path").dirname("/a/b")]);
	`}, "main.cjs")
	if want := `["mine",7,true,"/a"]`; got != want {
		t.Fatalf("got %s want %s", got, want)
	}
}
