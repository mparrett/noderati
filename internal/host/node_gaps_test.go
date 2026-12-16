package host

import "testing"

// Expected values captured from real Node (v26) running the same scripts.

func TestAssertEventsConstantsGaps(t *testing.T) {
	got := runCJSResult(t, `const assert = require('assert');
const out = [];
const pairs = [[{ a: 1, b: 2 }, { a: 1 }], [{ a: 1 }, { a: 1, b: 2 }], [[1, 2, 3], [1, 3]], [[1, 2, 3], [3, 1]], [[1, 1, 2], [1, 1]], [[1, 2], [1, 1]],
  [new Set([1, 2, 3]), new Set([2])], [new Map([[1, 'a'], [2, 'b']]), new Map([[1, 'a']])], [new Map([[1, 'a']]), new Map([[1, 'b']])], [0, -0], [NaN, NaN],
  [{ a: [1, 2, { x: 1, y: 2 }] }, { a: [{ x: 1 }] }], [new Error('x'), new Error('y')], [/a/g, /a/]];
for (const [a, e] of pairs) {
  try { assert.partialDeepStrictEqual(a, e); out.push(true); } catch (err) { out.push(err.code + ' ' + err.operator + ' ' + err.message.split('\n')[0]); }
}
try { assert.partialDeepStrictEqual({ a: 1 }); } catch (e) { out.push(e.code); }
out.push(assert.partialDeepStrictEqual.length, assert.strict.Assert === assert.Assert);
const A = new assert.Assert();
out.push(Object.keys(A).sort().join(), Object.getOwnPropertyNames(assert.Assert.prototype).sort().join());
try { A.equal(1, '1'); out.push('loose'); } catch (e) { out.push(e.operator); }
try { new assert.Assert({ strict: false }).equal(1, '1'); out.push('loose'); } catch (e) { out.push(e.operator); }
try { new assert.Assert({ diff: 'x' }); } catch (e) { out.push(e.code, e.message); }
const events = require('events');
out.push(String(events.kMaxEventTargetListeners), String(events.kMaxEventTargetListenersWarned));
const r = new events.EventEmitterAsyncResource({ name: 'X' });
out.push(r.asyncResource.constructor.name, r.asyncResource.eventEmitter === r, Object.getOwnPropertyNames(Object.getPrototypeOf(r.asyncResource)).join());
const c = require('constants');
out.push(c.O_CREAT === require('fs').constants.O_CREAT, c.SIGINT, c.ENOENT, c.RTLD_LAZY, c.SSL_OP_NO_TLSv1_3, c.defaultCoreCipherList.slice(0, 22), Object.keys(c).slice(0, 5).join());
globalThis.__result = JSON.stringify(out);
console.log(globalThis.__result);
`)
	want := `[true,"ERR_ASSERTION partialDeepStrictEqual Expected values to be partially and strictly deep-equal:",true,"ERR_ASSERTION partialDeepStrictEqual Expected values to be partially and strictly deep-equal:",true,"ERR_ASSERTION partialDeepStrictEqual Expected values to be partially and strictly deep-equal:",true,true,"ERR_ASSERTION partialDeepStrictEqual Expected values to be partially and strictly deep-equal:","ERR_ASSERTION partialDeepStrictEqual Expected values to be partially and strictly deep-equal:",true,true,"ERR_ASSERTION partialDeepStrictEqual Expected values to be partially and strictly deep-equal:","ERR_ASSERTION partialDeepStrictEqual Expected values to be partially and strictly deep-equal:","ERR_MISSING_ARGS",2,true,"AssertionError,deepEqual,equal,notDeepEqual,notEqual","constructor,deepEqual,deepStrictEqual,doesNotMatch,doesNotReject,doesNotThrow,equal,fail,ifError,match,notDeepEqual,notDeepStrictEqual,notEqual,notStrictEqual,ok,partialDeepStrictEqual,rejects,strictEqual,throws","strictEqual","loose","ERR_INVALID_ARG_VALUE","The property 'options.diff' must be one of: 'simple', 'full'. Received 'x'","Symbol(events.maxEventTargetListeners)","Symbol(events.maxEventTargetListenersWarned)","EventEmitterReferencingAsyncResource",true,"constructor,eventEmitter",true,2,2,1,536870912,"TLS_AES_256_GCM_SHA384","RTLD_LAZY,RTLD_NOW,RTLD_GLOBAL,RTLD_LOCAL,E2BIG"]`
	if got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

func TestQuerystringNodeParity(t *testing.T) {
	got := runCJSResult(t, `const qs = require('querystring');
const out = [];
out.push(Object.keys(qs).sort());
out.push(qs.parse('a=1&b=2&a=3&c&d=&=e&f=%zz&g=h=i&+j+=k+l'));
out.push(qs.parse('a:1;b:2', ';', ':'));
out.push(qs.parse('a=1&b=2&c=3', null, null, { maxKeys: 2 }));
out.push(qs.parse('a=%41', null, null, { decodeURIComponent: (s) => s.toLowerCase() }));
out.push(qs.parse('?x=1'), qs.parse(''), qs.parse(123), qs.parse('a=%E2%82%AC'));
out.push(qs.stringify({ a: [1, 2], b: 'x y', c: true, d: null, e: undefined, f: {}, g: NaN, h: 'é€', i: "!'()*~-_." }));
out.push(qs.stringify({ a: 1, b: 2 }, ';', ':'), qs.stringify('str'), qs.stringify({ a: 'b' }, null, null, { encodeURIComponent: (s) => s.toUpperCase() }));
out.push(qs.escape('a b&c/é'), qs.unescape('a%20b+c%zz'), qs.unescapeBuffer('a%20b+c', true).toString(), qs.unescapeBuffer('a%20b+c').toString(), Array.from(qs.unescapeBuffer('%ff%4')));
out.push(qs.decode === qs.parse, qs.encode === qs.stringify, qs.stringify({ big: 10n }), qs.escape(5));
try { qs.escape('\ud800'); } catch (e) { out.push(e.code, e.name, e.message); }
out.push(JSON.stringify(Object.getPrototypeOf(qs.parse('a=1'))));
out.push(qs.parse('a[]=1&a[]=2&a=3'), qs.parse('a=1&&b=2&'), qs.parse('a=1&b=2', '&', '=', { maxKeys: 0 }));
globalThis.__result = JSON.stringify(out); console.log(globalThis.__result);
`)
	want := `[["decode","encode","escape","parse","stringify","unescape","unescapeBuffer"],{"a":["1","3"],"b":"2","c":"","d":"","":"e","f":"%zz","g":"h=i"," j ":"k l"},{"a":"1","b":"2"},{"a":"1","b":"2"},{"a":"%41"},{"?x":"1"},{},{},{"a":"€"},"a=1&a=2&b=x%20y&c=true&d=&e=&f=&g=&h=%C3%A9%E2%82%AC&i=!'()*~-_.","a:1;b:2","","A=B","a%20b%26c%2F%C3%A9","a b+c%zz","a b c","a b+c",[255,37,52],true,true,"big=10","5","ERR_INVALID_URI","URIError","URI malformed","null",{"a[]":["1","2"],"a":"3"},{"a":"1","b":"2"},{"a":"1","b":"2"}]`
	if got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

func TestDiagnosticsChannelBoundedAndStores(t *testing.T) {
	got := runCJSResult(t, `const dc = require('diagnostics_channel');
const { AsyncLocalStorage } = require('async_hooks');
const b = dc.boundedChannel('x');
const log = [];
b.subscribe({ start: (m, n) => log.push(['start', JSON.stringify(m), n]), end: (m, n) => log.push(['end', JSON.stringify(m), n]) });
log.push(b.hasSubscribers, b.constructor.name, Object.getOwnPropertyNames(Object.getPrototypeOf(b)).sort().join());
log.push(b.run({ a: 1 }, function (x) { log.push(['run', x, this.t]); return 5; }, { t: 'T' }, 9));
{ const s = b.withScope({ b: 2 }); log.push(['scope', typeof s[Symbol.dispose], Object.keys(s)]); s[Symbol.dispose](); }
try { b.run({ c: 3 }, () => { throw new Error('e'); }); } catch (e) { log.push(['caught']); }
const ch = dc.channel('z'); const als = new AsyncLocalStorage(); ch.bindStore(als, (m) => ({ wrapped: m }));
{ const sc = ch.withStoreScope({ q: 1 }); log.push(['store', JSON.stringify(als.getStore()), sc.constructor.name]); sc[Symbol.dispose](); log.push(['after', als.getStore()]); }
log.push(ch.runStores({ r: 1 }, function () { return JSON.stringify(als.getStore()) + this.k; }, { k: '!' }));
log.push(ch.unbindStore(als), ch.unbindStore(als));
const b2 = new dc.BoundedChannel({ start: dc.channel('s1'), end: dc.channel('e1') }); log.push(b2.start.name, b2.end.name);
try { dc.boundedChannel(1); } catch (e) { log.push(e.code, e.message); }
log.push(Object.keys(dc).sort().join(), typeof Object.getPrototypeOf(dc.channel('q')).withStoreScope);
globalThis.__result = JSON.stringify(log); console.log(globalThis.__result);
`)
	want := `[true,"BoundedChannel","constructor,hasSubscribers,run,subscribe,unsubscribe,withScope",["start","{\"a\":1}","tracing:x:start"],["run",9,"T"],["end","{\"a\":1}","tracing:x:end"],5,["start","{\"b\":2}","tracing:x:start"],["scope","function",[]],["end","{\"b\":2}","tracing:x:end"],["start","{\"c\":3}","tracing:x:start"],["end","{\"c\":3}","tracing:x:end"],["caught"],["store","{\"wrapped\":{\"q\":1}}","RunStoresScope"],["after",null],"{\"wrapped\":{\"r\":1}}!",true,false,"s1","e1","ERR_INVALID_ARG_TYPE","The \"nameOrChannels\" argument must be of type string or an instance of BoundedChannel or Object. Received type number (1)","BoundedChannel,Channel,boundedChannel,channel,hasSubscribers,subscribe,tracingChannel,unsubscribe","function"]`
	if got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

func TestURLPatternParity(t *testing.T) {
	got := runCJSResult(t, `const { URLPattern } = require('url');
const out = [];
const comps = ['protocol', 'username', 'password', 'hostname', 'port', 'pathname', 'search', 'hash'];
const show = (p) => comps.map((c) => p[c]).join(' | ') + ' re=' + p.hasRegExpGroups;
const pats = [
  ['https://example.com/books/:id'], ['https://example.com'], ['https://*.example.com/*'], ['/books/:id?', 'https://example.com'],
  ['/foo/*?q=1#frag', 'https://example.com:8080/base'], ['https://example.com:443/x'], ['http{s}?://:sub.example.com/:path+'],
  ['data\\:foo*'], ['/(\\d+)/:name(\\w+)', 'https://a.com'], [{ pathname: '/books/:id' }],
  [{ hostname: '{*.}?example.com', pathname: '/x/:rest*' }], [{ pathname: '/a', baseURL: 'https://example.com/b?x#y' }], ['https://example.com/?q=:v'],
];
for (const args of pats) out.push(show(new URLPattern(...args)));
const p = new URLPattern('https://example.com/books/:id');
out.push(p.test('https://example.com/books/123'), p.test('https://example.com/books/'), p.test('https://example.com/books/1/2'));
out.push(p.exec('https://example.com/books/123?x#y'));
const q = new URLPattern({ pathname: '/x/:rest*' });
out.push(q.exec({ pathname: '/x/a/b' }).pathname, q.exec({ pathname: '/x' }).pathname);
const r = new URLPattern('/(\\d+)/:name(\\w+)', 'https://a.com');
out.push(r.exec('https://a.com/42/bob').pathname, r.test('/42/bob', 'https://a.com'), r.exec('https://a.com/x/bob'));
out.push(new URLPattern('http{s}?://:sub.example.com/:path+').exec('http://www.example.com/a/b').hostname);
const t = new URLPattern({ pathname: '/Foo' }, { ignoreCase: true });
out.push(t.test({ pathname: '/foo' }), t.test('https://x.com/FOO'));
for (const bad of [['/no-base'], ['https://ex.com/:a/:a'], ['https://ex.com/(']]) {
  try { new URLPattern(...bad); out.push('ok?'); } catch (e) { out.push(e.name + ' ' + e.code + ' ' + e.message); }
}
out.push(typeof globalThis.URLPattern, globalThis.URLPattern === URLPattern);
globalThis.__result = JSON.stringify(out);
console.log(globalThis.__result);
`)
	want := `["https | * | * | example.com |  | /books/:id | * | * re=false","https | * | * | example.com |  | * | * | * re=false","https | * | * | *.example.com |  | /* | * | * re=false","https | * | * | example.com |  | /books/:id? | * | * re=false","https | * | * | example.com | 8080 | /foo/*?q=1 |  | frag re=false","https | * | * | example.com |  | /x | * | * re=false","http{s}? | * | * | :sub.example.com |  | /:path+ | * | * re=false","data | * | * |  |  | foo* | * | * re=false","https | * | * | a.com |  | /(\\d+)/:name(\\w+) | * | * re=true","* | * | * | * | * | /books/:id | * | * re=false","* | * | * | {*.}?example.com | * | /x/:rest* | * | * re=false","https | * | * | example.com |  | /a | * | * re=false","https | * | * | example.com |  | / | q=:v | * re=false",true,false,false,{"inputs":["https://example.com/books/123?x#y"],"protocol":{"input":"https","groups":{}},"username":{"input":"","groups":{"0":""}},"password":{"input":"","groups":{"0":""}},"hostname":{"input":"example.com","groups":{}},"port":{"input":"","groups":{}},"pathname":{"input":"/books/123","groups":{"id":"123"}},"search":{"input":"x","groups":{"0":"x"}},"hash":{"input":"y","groups":{"0":"y"}}},{"input":"/x/a/b","groups":{"rest":"a/b"}},{"input":"/x","groups":{}},{"input":"/42/bob","groups":{"0":"42","name":"bob"}},true,null,{"input":"www.example.com","groups":{"sub":"www"}},true,true,"TypeError ERR_INVALID_URL_PATTERN Failed to construct URLPattern","TypeError ERR_INVALID_URL_PATTERN Failed to construct URLPattern","TypeError ERR_INVALID_URL_PATTERN Failed to construct URLPattern","function",true]`
	if got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

func TestWHATWGURLParity(t *testing.T) {
	got := runCJSResult(t, `const out = [];
try { new URL(); } catch (e) { out.push(e.name, e.code, e.message); }
try { new URL('nope'); } catch (e) { out.push(e.name, e.code, e.message, e.input, 'base' in e); }
try { new URL('nope', 'also nope'); } catch (e) { out.push(e.code, e.input, e.base); }
try { new URLSearchParams([[1]]); } catch (e) { out.push(e.name, e.code, e.message); }
try { new URLSearchParams().get(); } catch (e) { out.push(e.name, e.code, e.message); }
const u = new URL('http://a.com'); try { u.href = 'bad'; } catch (e) { out.push(e.code, e.message); }
out.push(Object.prototype.toString.call(u), Object.prototype.toString.call(u.searchParams), Object.prototype.toString.call(u.searchParams.keys()), Object.getOwnPropertyNames(URL.prototype).sort().join(), Object.getOwnPropertyNames(URLSearchParams.prototype).sort().join(), Object.getOwnPropertyNames(URL).sort().join(), Object.keys(u).length);
try { URL.prototype.href; } catch (e) { out.push(e.name, e.code, e.message); }
try { require('url').fileURLToPath('http://x'); } catch (e) { out.push(e.name, e.code, e.message); }
try { require('url').fileURLToPath('file://host/x'); } catch (e) { out.push(e.name, e.code, e.message.replace(process.platform, 'PLATFORM')); }
try { require('url').fileURLToPath('file:///a%2fb'); } catch (e) { out.push(e.name, e.code, e.message); }
try { require('url').fileURLToPath(5); } catch (e) { out.push(e.name, e.code, e.message); }
out.push(require('url').pathToFileURL('/a b/c?d#e%f\\g/').href, require('url').pathToFileURL('rel').href.startsWith('file:///'));
const b = URL.createObjectURL(new Blob(['x'])); out.push(b.slice(0, 14), URL.revokeObjectURL(b));
const v = new URL('https://user:pw@EXAMPLE.com:443/a/../b c?x=1&y=a+b#frag');
out.push(v.href, v.origin, v.host, v.port, v.pathname, v.search, v.hash, v.username, v.password, JSON.stringify(v), String(v));
v.port = '8080'; v.hostname = 'other.org'; v.protocol = 'http'; v.hash = ''; v.username = 'u s';
out.push(v.href);
const sp = v.searchParams; sp.append('z', 'é &'); sp.delete('x'); out.push(v.search, sp.get('y'), [...sp].join('|'), sp.size);
sp.sort(); v.search = '?b=2&a=1'; out.push(sp.toString(), [...sp.keys()].join());
v.search = ''; out.push(v.href, sp.size);
const p = new URLSearchParams({ a: '1', b: 'x y' }); out.push(p.toString(), new URLSearchParams('?a=1&a=2&b').getAll('a').join(), new URLSearchParams([['x', '1']]).has('x', '1'));
out.push(URL.canParse('x:'), URL.canParse('/rel', 'http://a'), URL.parse('nope'), URL.parse('/p', 'http://h').href);
out.push(new URL('file:///C:/../x').href, new URL('blob:https://a.com/uuid').origin, new URL('data:text/plain,hi').origin);
globalThis.__result = JSON.stringify(out); console.log(globalThis.__result);
`)
	want := `["TypeError","ERR_MISSING_ARGS","The \"url\" argument must be specified","TypeError","ERR_INVALID_URL","Invalid URL","nope",false,"ERR_INVALID_URL","nope","also nope","TypeError","ERR_INVALID_TUPLE","Each query pair must be an iterable [name, value] tuple","TypeError","ERR_MISSING_ARGS","The \"name\" argument must be specified","ERR_INVALID_URL","Invalid URL","[object URL]","[object URLSearchParams]","[object URLSearchParams Iterator]","constructor,hash,host,hostname,href,origin,password,pathname,port,protocol,search,searchParams,toJSON,toString,username","append,constructor,delete,entries,forEach,get,getAll,has,keys,set,size,sort,toString,values","canParse,createObjectURL,length,name,parse,prototype,revokeObjectURL",0,"TypeError",null,"Receiver must be an instance of class URL","TypeError","ERR_INVALID_URL_SCHEME","The URL must be of scheme file","TypeError","ERR_INVALID_FILE_URL_HOST","File URL host must be \"localhost\" or empty on PLATFORM","TypeError","ERR_INVALID_FILE_URL_PATH","File URL path must not include encoded / characters","TypeError","ERR_INVALID_ARG_TYPE","The \"path\" argument must be of type string or an instance of URL. Received type number (5)","file:///a%20b/c%3Fd%23e%25f%5Cg/",true,"blob:nodedata:",null,"https://user:pw@example.com/b%20c?x=1&y=a+b#frag","https://example.com","example.com","","/b%20c","?x=1&y=a+b","#frag","user","pw","\"https://user:pw@example.com/b%20c?x=1&y=a+b#frag\"","https://user:pw@example.com/b%20c?x=1&y=a+b#frag","http://u%20s:pw@other.org:8080/b%20c?x=1&y=a+b","?y=a+b&z=%C3%A9+%26","a b","y,a b|z,é &",2,"b=2&a=1","b,a","http://u%20s:pw@other.org:8080/b%20c",0,"a=1&b=x+y","1,2",true,true,true,null,"http://h/p","file:///C:/x","https://a.com","null"]`
	if got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

func TestWebGlobalsParity(t *testing.T) {
	got := runCJSResult(t, `const out = [];
out.push(navigator instanceof Navigator, Object.getOwnPropertyNames(Navigator.prototype).sort(), navigator.hardwareConcurrency > 0, typeof navigator.language, navigator.languages.length, navigator.userAgent.startsWith('Node.js/'));
try { new Navigator(); } catch (e) { out.push(e.name, e.code, e.message); }
sessionStorage.setItem('a', 1); out.push(sessionStorage.getItem('a'), sessionStorage.length, sessionStorage.key(0), Object.keys(sessionStorage));
sessionStorage.removeItem('a'); out.push(sessionStorage.length); sessionStorage.b = 'x'; out.push(sessionStorage.getItem('b')); sessionStorage.clear(); out.push(sessionStorage.length);
try { new Storage(); } catch (e) { out.push(e.name, e.code, e.message); }
out.push(Object.getOwnPropertyNames(Storage.prototype).sort());
const q = new QuotaExceededError('full', { quota: 10, requested: 20 });
out.push(q instanceof DOMException, q.name, q.message, q.code, q.quota, q.requested);
const ee = new ErrorEvent('error', { message: 'm', filename: 'f', lineno: 1, colno: 2, error: 3 });
out.push(ee instanceof Event, ee.type, ee.message, ee.filename, ee.lineno, ee.colno, ee.error);
const ce = new CloseEvent('close', { code: 1000, reason: 'r', wasClean: true });
out.push(ce instanceof Event, ce.code, ce.reason, ce.wasClean, new CloseEvent('close').code);
const bc1 = new BroadcastChannel('ch'); const bc2 = new BroadcastChannel('ch');
out.push(bc1.name, Object.getOwnPropertyNames(BroadcastChannel.prototype).sort(), bc1 instanceof EventTarget);
navigator.locks.request('L', async (lock) => { out.push('lock ' + lock.name + ' ' + lock.mode); });
bc2.onmessage = (ev) => {
  out.push('msg', ev.data, ev.constructor.name);
  bc1.close(); bc2.close();
  globalThis.__result = JSON.stringify(out);
  console.log(globalThis.__result);
};
bc1.postMessage({ hi: 1 });
`)
	want := `[true,["constructor","hardwareConcurrency","language","languages","locks","platform","userAgent"],true,"string",1,true,"TypeError","ERR_ILLEGAL_CONSTRUCTOR","Illegal constructor","1",1,"a",["a"],0,"x",0,"Error","ERR_ILLEGAL_CONSTRUCTOR","Illegal constructor",["clear","constructor","getItem","key","length","removeItem","setItem"],true,"QuotaExceededError","full",22,10,20,true,"error","m","f",1,2,3,true,1000,"r",true,0,"ch",["close","constructor","name","onmessage","onmessageerror","postMessage","ref","unref"],true,"lock L exclusive","msg",{"hi":1},"MessageEvent"]`
	if got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

// runCJSResult runs src as a CommonJS main module, drains the event loop
// and returns globalThis.__result.
func runCJSResult(t *testing.T, src string) string {
	t.Helper()
	p := New([]string{"noderati"})
	p.SetSkipTypeCheck(true)
	if _, errs := RunCJS(p, src, "/virtual/gaps.cjs"); len(errs) > 0 {
		t.Fatalf("RunCJS: %v", errs[0])
	}
	Finish(p)
	got, _ := p.GetVM().GlobalObject.GetOwn("__result")
	return got.ToString()
}
