package host

import "testing"

// EventEmitter's shape matches Node's: enumerable prototype methods in
// Node's order, _events/_eventsCount/_maxListeners slots, _eventsCount
// kept in step, and methods that work when mixed into a plain object by
// copying enumerable keys. Expected output from real Node v26.
func TestEventEmitterShapeMatchesNode(t *testing.T) {
	got, _ := runCJSFiles(t, map[string]string{"main.cjs": `const EE = require("events");
const e = new EE(); const ks = []; for (const k in e) ks.push(k);
const f = () => {};
const c = [e._eventsCount]; e.on("a", f); e.on("a", f); e.once("b", f); c.push(e._eventsCount); e.off("a", f); c.push(e._eventsCount); e.off("a", f); c.push(e._eventsCount); e.removeAllListeners(); c.push(e._eventsCount);
const app = function () {}; for (const k in EE.prototype) app[k] = EE.prototype[k]; app.on("x", f);
const cl = []; for (const k in require("cluster")) cl.push(k);
module.exports = JSON.stringify([ks, c, Object.keys(EE.prototype), app._eventsCount, e._maxListeners, Object.keys(EE).includes("kMaxEventTargetListeners"), cl.length]);
`}, "main.cjs")
	want := `[["_events","_eventsCount","_maxListeners","setMaxListeners","getMaxListeners","emit","addListener","on","prependListener","once","prependOnceListener","removeListener","off","removeAllListeners","listeners","rawListeners","listenerCount","eventNames"],[0,2,2,1,0],["_events","_eventsCount","_maxListeners","setMaxListeners","getMaxListeners","emit","addListener","on","prependListener","once","prependOnceListener","removeListener","off","removeAllListeners","listeners","rawListeners","listenerCount","eventNames"],1,null,false,31]`
	if got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

// MaxListenersExceededWarning, as Node: emitted once per event past the
// limit, printed through process.stderr.write in one call (Node's
// console.error), and defaultMaxListeners validated as Node does.
// Expected output captured from Node v26.3.0.
func TestEventsMaxListenersWarning(t *testing.T) {
	got := runScriptString(t, `import E from "node:events";
const out = [];
const orig = process.stderr.write;
process.stderr.write = (s) => { out.push(String(s).replace(/node:\d+/, "node:P")); return true; };
const errs = [];
for (const v of ["1", NaN, -1.5]) { try { E.defaultMaxListeners = v; } catch (e) { errs.push(e.name + " " + e.code + " " + e.message); } }
const w = [];
let e;
process.on("warning", (x) => w.push([x.name, x.type, x.count, x.emitter === e].join(" ")));
const old = E.defaultMaxListeners;
E.defaultMaxListeners = 1;
e = new E();
e.on("hello", () => {}); e.on("hello", () => {}); e.on("hello", () => {});
await new Promise((r) => setImmediate(r));
const max = e.getMaxListeners();
process.stderr.write = orig;
E.defaultMaxListeners = old;
JSON.stringify({ errs, w, out, enumerable: Object.getOwnPropertyDescriptor(E, "defaultMaxListeners").enumerable, max })`)
	want := `{"errs":["TypeError ERR_INVALID_ARG_TYPE The \"defaultMaxListeners\" argument must be of type number. Received type string ('1')","RangeError ERR_OUT_OF_RANGE The value of \"defaultMaxListeners\" is out of range. It must be >= 0. Received NaN","RangeError ERR_OUT_OF_RANGE The value of \"defaultMaxListeners\" is out of range. It must be >= 0. Received -1.5"],"w":["MaxListenersExceededWarning hello 2 true"],"out":["(node:P) MaxListenersExceededWarning: Possible EventEmitter memory leak detected. 2 hello listeners added to [EventEmitter]. MaxListeners is 1. Use emitter.setMaxListeners() to increase limit\n(Use ` + "`" + `node --trace-warnings ...` + "`" + ` to show where the warning was created)\n"],"enumerable":true,"max":1}`
	if got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}
