package host

import "testing"

// Expected values captured from real Node (v26) running the same script.
func TestMiscBuiltinModules(t *testing.T) {
	p := New([]string{"noderati"})
	p.SetSkipTypeCheck(true)
	_, errs := RunCJS(p, `const out = [];
out.push(require('sys') === require('util'), require('node:sys') === require('util'));
const p = require('punycode');
out.push(Object.keys(p), p.version, p.toASCII('mañana.com'), p.toUnicode('xn--maana-pta.com'), p.encode('mañana'), p.decode('maana-pta'), p.ucs2.decode('\u{1F600}a'), p.ucs2.encode([0x1F600, 97]), p.toASCII('ü@ü.de'), p.toASCII('☃-⌘.com'), p.toUnicode('xn----dqo34k.com'));
try { p.decode('\x81') } catch (e) { out.push(e.name, e.message) }
const te = require('trace_events');
const t = te.createTracing({ categories: ['node.perf', 'v8'] });
out.push(Object.keys(te), t.enabled, t.categories, te.getEnabledCategories());
t.enable(); out.push(t.enabled, te.getEnabledCategories()); t.disable(); out.push(te.getEnabledCategories());
try { te.createTracing({}) } catch (e) { out.push(e.code, e.message) }
try { te.createTracing({ categories: [] }) } catch (e) { out.push(e.code, e.message) }
const sea = require('node:sea');
out.push(Object.keys(sea).sort(), sea.isSea());
try { sea.getAsset('x') } catch (e) { out.push(e.code, e.message) }
try { require('sea') } catch (e) { out.push(e.code) }
const c = require('cluster');
out.push(c.isPrimary, c.isMaster, c.isWorker, c.workers, c.settings, c.SCHED_NONE, c.SCHED_RR, c.schedulingPolicy, typeof c.Worker, c instanceof require('events'), typeof c.fork);
const d = require('domain');
out.push(Object.keys(d).sort(), d.active, process.domain);
const dom = d.create();
const seen = [];
dom.on('error', (er) => seen.push('dom error: ' + er.message + ' ' + (er.domain === dom) + ' ' + er.domainThrown));
dom.run(() => {
  out.push(process.domain === dom, d.active === dom);
  setTimeout(() => { throw new Error('async boom'); }, 1);
  process.nextTick(() => seen.push('tick in domain ' + (process.domain === dom)));
});
out.push(process.domain, d.active);
const ee = new (require('events'))();
dom.add(ee);
ee.emit('error', new Error('ee boom'));
const ic = dom.intercept((a) => seen.push('intercepted ' + a));
ic(null, 1); ic(new Error('ic boom'));
const bound = dom.bind(() => process.domain === dom);
out.push(bound());
setTimeout(() => { out.push(seen); globalThis.__result = JSON.stringify(out); }, 20);

const i = require("inspector"); globalThis.__insp = JSON.stringify([i.url(), Object.keys(i).sort(), (() => { try { new i.Session().connect(); } catch (e) { return e.code; } })(), (() => { try { i.open(); } catch (e) { return e.code; } })(), typeof require("inspector/promises").Session]);
`, "/virtual/misc.cjs")
	if len(errs) > 0 {
		t.Fatalf("RunCJS: %v", errs[0])
	}
	Finish(p)
	got, _ := p.GetVM().GlobalObject.GetOwn("__result")
	want := `[true,true,["version","ucs2","decode","encode","toASCII","toUnicode"],"2.1.0","xn--maana-pta.com","mañana.com","maana-pta","mañana",[128512,97],"😀a","ü@xn--tda.de","xn----dqo34k.com","☃-⌘.com","RangeError","Invalid input",["createTracing","getEnabledCategories"],false,"node.perf,v8",null,true,"node.perf,v8",null,"ERR_INVALID_ARG_TYPE","The \"options.categories\" property must be an instance of Array. Received undefined","ERR_TRACE_EVENTS_CATEGORY_REQUIRED","At least one category is required",["getAsset","getAssetAsBlob","getAssetKeys","getRawAsset","isSea"],false,"ERR_NOT_IN_SINGLE_EXECUTABLE_APPLICATION","Operation cannot be invoked when not in a single-executable application","MODULE_NOT_FOUND",true,true,false,{},{},1,2,2,"function",true,"function",["Domain","_stack","active","create","createDomain"],null,null,true,true,null,null,true,["dom error: ee boom true false","intercepted 1","dom error: ic boom true false","tick in domain true","dom error: async boom true true"]]`
	if got.ToString() != want {
		t.Errorf("got  %s\nwant %s", got.ToString(), want)
	}
	// node:inspector as Node built without the inspector behaves.
	insp, _ := p.GetVM().GlobalObject.GetOwn("__insp")
	if w := `[null,["DOMStorage","Network","NetworkResources","Session","close","console","open","url","waitForDebugger"],"ERR_INSPECTOR_NOT_AVAILABLE","ERR_INSPECTOR_NOT_AVAILABLE","function"]`; insp.ToString() != w {
		t.Errorf("inspector got %s, want %s", insp.ToString(), w)
	}
}

// Loading node:domain gives every emitter a non-enumerable domain slot,
// set to the active domain for emitters created inside one (as Node's
// lib/domain.js patches EventEmitter.init). Expected output from Node v26.
func TestDomainPatchesEmitterInit(t *testing.T) {
	got, _ := runCJSFiles(t, map[string]string{"main.cjs": `const EE = require("events"); const { Readable } = require("stream");
const before = "domain" in new EE();
const domain = require("domain");
const e = new EE(); const r = new Readable({ read() {} });
const d = domain.create(); let inD;
d.run(() => { inD = new EE(); });
const out = [before, "domain" in e, e.domain, "domain" in r, inD.domain === d, Object.keys(e).includes("domain")];
d.on("error", (er) => { out.push("caught", er.message, er.domainEmitter === inD); module.exports.v = JSON.stringify(out); });
inD.emit("error", new Error("boom"));
module.exports = module.exports.v;
`}, "main.cjs")
	if want := `[false,true,null,true,true,false,"caught","boom",true]`; got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}
