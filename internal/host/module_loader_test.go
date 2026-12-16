package host

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// runCJSFiles writes files into a temp dir, runs entry as the main
// CommonJS module and returns its module.exports as a string. Every
// expected value below was captured from real Node (v26) running the
// identical files; "<dir>" in an expectation stands for the temp dir.
func runCJSFiles(t *testing.T, files map[string]string, entry string) (string, string) {
	t.Helper()
	dir := t.TempDir()
	if real, err := filepath.EvalSymlinks(dir); err == nil {
		dir = real
	}
	for name, content := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	file := filepath.Join(dir, entry)
	p := New([]string{"noderati", file})
	p.SetSkipTypeCheck(true)
	val, errs := RunCJS(p, files[entry], file)
	if len(errs) > 0 {
		t.Fatalf("RunCJS: %v", errs[0])
	}
	return val.ToString(), dir
}

func TestRequireSubpathBuiltins(t *testing.T) {
	got, _ := runCJSFiles(t, map[string]string{"main.cjs": `
		module.exports = JSON.stringify([
			require("assert/strict") === require("assert").strict,
			require("node:assert/strict") === require("assert").strict,
			require("path/posix") === require("path").posix,
			require("node:path/win32") === require("path").win32,
			typeof require("dns/promises").lookup,
			typeof require("node:readline/promises").createInterface,
		]);
	`}, "main.cjs")
	if want := `[true,true,true,true,"function","function"]`; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}

func TestRequireESM(t *testing.T) {
	got, _ := runCJSFiles(t, map[string]string{
		"esm.mjs":  "export const a = 1;\nexport default function hello() { return 'hi'; }\n",
		"esm2.mjs": "const x = { v: 42 };\nexport { x as 'module.exports' };\nexport const other = 2;\n",
		"tla.mjs":  "await Promise.resolve(1);\nexport const z = 1;\n",
		"main.cjs": `
			const ns = require("./esm.mjs");
			const out = [Object.keys(ns), ns.a, typeof ns.default, ns[Symbol.toStringTag], ns.__esModule];
			out.push(require("./esm2.mjs").v);
			try { require("./tla.mjs"); } catch (e) { out.push(e.code, e.message.split("\n")[0]); }
			out.push(module.children.map((c) => require("path").basename(c.id)));
			module.exports = JSON.stringify(out);
		`,
	}, "main.cjs")
	want := `[["__esModule","a","default"],1,"function","Module",true,42,"ERR_REQUIRE_ASYNC_MODULE",` +
		`"require() cannot be used on an ESM graph with top-level await. Use import() instead. To see where the top-level await comes from, use --experimental-print-required-tla.",` +
		`["esm.mjs","esm2.mjs"]]`
	if got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

func TestCJSModuleObject(t *testing.T) {
	got, dir := runCJSFiles(t, map[string]string{
		"child.js": "exports.parentIsMain = module.parent === require.main;\nexports.loadedInside = module.loaded;\nexports.notMain = require.main !== module;\n",
		"main.cjs": `
			const c = require("./child.js");
			module.exports = JSON.stringify([
				require.main === module, module.id, module.loaded, module.parent, typeof module.require,
				module.paths[0], Object.keys(module), module.filename === __filename, module.path === __dirname,
				module.isPreloading, c.parentIsMain, c.loadedInside, c.notMain,
				require.cache[require.resolve("./child.js")].loaded, module.children.length,
				Object.keys(require), process.mainModule === module, module.constructor === require("module"),
			]);
		`,
	}, "main.cjs")
	want := `[true,".",false,null,"function","<dir>/node_modules",["id","path","exports","filename","loaded","children","paths"],` +
		`true,true,false,true,false,true,true,1,["resolve","main","extensions","cache"],true,true]`
	if got != strings.ReplaceAll(want, "<dir>", dir) {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

func TestCJSLoaderHooks(t *testing.T) {
	got, _ := runCJSFiles(t, map[string]string{
		"child.js":  "exports.notMain = require.main !== module;\n",
		"data.txt":  "hello text\n",
		"xform.js":  "module.exports = __VALUE__;\n",
		"data.json": `{"ok": "yes"}`,
		"main.cjs": `
const Module = require('module');
const path = require('path');
const out = [];
const k = require.resolve('./child.js');
const a = require('./child.js');
delete require.cache[k];
const b = require('./child.js');
out.push(a !== b, Object.keys(require.cache).map(f => path.basename(f)).sort().join('|'));
const origReq = Module.prototype.require;
Module.prototype.require = function (id) { if (id === 'virtual-x') return { virtual: true }; return origReq.apply(this, arguments); };
out.push(require('virtual-x').virtual);
Module.prototype.require = origReq;
const origResolve = Module._resolveFilename;
Module._resolveFilename = function (request, parent, isMain, options) {
  if (request === 'aliased') request = './child.js';
  return origResolve.call(this, request, parent, isMain, options);
};
out.push(require('aliased').notMain);
Module._resolveFilename = origResolve;
require.extensions['.txt'] = function (module, filename) {
  module.exports = require('fs').readFileSync(filename, 'utf8').trim().toUpperCase();
};
out.push(require('./data.txt'));
const origJs = Module._extensions['.js'];
Module._extensions['.js'] = function (module, filename) {
  if (filename.endsWith('xform.js')) {
    const src = require('fs').readFileSync(filename, 'utf8').replace('__VALUE__', '42');
    return module._compile(src, filename);
  }
  return origJs(module, filename);
};
out.push(require('./xform.js'));
Module._extensions['.js'] = origJs;
const h = Module.registerHooks({
  resolve(specifier, context, nextResolve) {
    if (specifier === 'virtual:hello') return { url: 'file:///virtual/hello.js', shortCircuit: true };
    return nextResolve(specifier, context);
  },
  load(url, context, nextLoad) {
    if (url === 'file:///virtual/hello.js') return { format: 'commonjs', source: 'module.exports = "hi from " + __filename;', shortCircuit: true };
    return nextLoad(url, context);
  },
});
out.push(require('virtual:hello'));
out.push(typeof require('fs').readFileSync);
h.deregister();
try { require('./nope'); } catch (e) { out.push(e.code, e.requireStack.length, e.message.split('\n')[0], e.message.split('\n')[1]); }
try { require('node:nope'); } catch (e) { out.push(e.code, e.message); }
try { require(''); } catch (e) { out.push(e.code, e.message); }
try { require(5); } catch (e) { out.push(e.code, e.message); }
out.push(Module.wrap('x'), Module.wrapper.length);
out.push(Module._nodeModulePaths('/a/b/node_modules/c').join(','));
out.push(Module.isBuiltin('fs'), Module.isBuiltin('node:fs'), Module.isBuiltin('test'), Module.isBuiltin('nope'));
out.push(Module._findPath('./child.js', [__dirname]) === k, Module._findPath('./zzz', [__dirname]));
out.push(require.resolve.paths('fs'), require.resolve.paths('./x')[0] === __dirname);
out.push(require.resolve('fs'), require.resolve('node:fs'));
const r2 = Module.createRequire(__filename);
out.push(r2('./child.js') === b, r2.main === module);
out.push(require('./data.json').ok);
module.exports = JSON.stringify(out);
`,
	}, "main.cjs")
	want := `[true,"child.js|main.cjs",true,true,"HELLO TEXT",42,"hi from /virtual/hello.js","function","MODULE_NOT_FOUND",1,"Cannot find module './nope'","Require stack:","ERR_UNKNOWN_BUILTIN_MODULE","No such built-in module: node:nope","ERR_INVALID_ARG_VALUE","The argument 'id' must be a non-empty string. Received ''","ERR_INVALID_ARG_TYPE","The \"id\" argument must be of type string. Received type number (5)","(function (exports, require, module, __filename, __dirname) { x\n});",2,"/a/b/node_modules/c/node_modules,/a/b/node_modules,/a/node_modules,/node_modules",true,true,false,false,true,false,null,true,"fs","node:fs",true,true,"yes"]`
	if got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

func TestPathMatchesGlobAndSelfReferences(t *testing.T) {
	got := runScriptString(t, `
		import path from "node:path";
		import posix from "node:path/posix";
		import win32 from "node:path/win32";
		const cases = [["a/b/c.js","**/*.js"],["a/b/c.js","a/*/c.js"],["a/b/c.js","a/*.js"],["a.js","*.{js,ts}"],["a.ts","*.{js,ts}"],["abc","a?c"],["abc","a[bx]c"],["abc","a[!b]c"],[".hidden","*"],["a/.b/c","a/*/c"],["a/.b/c","a/**/c"],["/x/y","/x/*"],["x","x/**"],["x/","x/**"],["a/b","a/**/b"],["foo","FOO"],["a/b/c/d","a/**"],["a","a/**"],[".a/b", ".a/*"],["a/b.min.js","**/*.min.js"],["src/x/y.ts","src/**/*.{ts,tsx}"],["a.b","*.b"],["abc","[a-c]bc"],["dbc","[a-c]bc"]];
		const out = [cases.map(([p, g]) => path.matchesGlob(p, g)).join(""), cases.map(([p, g]) => path.win32.matchesGlob(p, g)).join("")];
		out.push(path.win32.matchesGlob("a\\b\\c.js", "a/**/*.js"), path.win32.matchesGlob("a\\b\\c.js", "a\\*\\c.js"));
		try { path.matchesGlob(1, "x"); } catch (e) { out.push(e.code, e.message); }
		out.push(posix === path.posix, win32 === path.win32, path.posix.posix === path.posix, path.win32.win32 === path.win32, path.win32.posix === path.posix);
		JSON.stringify(out)
	`)
	t1 := "truetruefalsetruetruetruetruefalsefalsefalsefalsetruefalsetruetruefalsetruefalsetruetruetruetruetruefalse"
	want := `["` + t1 + `","` + t1 + `",true,true,"ERR_INVALID_ARG_TYPE","The \"path\" argument must be of type string. Received type number (1)",true,true,true,true,true]`
	if got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}
