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
