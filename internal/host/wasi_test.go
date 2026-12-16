package host

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// wasiHelloWasm is t.wat assembled with wat2wasm: _start writes
// "hi from wasm\n" to fd 1, then proc_exit(40 + argc).
var wasiHelloWasm = []byte{0, 97, 115, 109, 1, 0, 0, 0, 1, 22, 4, 96, 4, 127, 127, 127, 127, 1, 127, 96, 2, 127, 127, 1, 127, 96, 1, 127, 0, 96, 0, 0, 2, 110, 3, 22, 119, 97, 115, 105, 95, 115, 110, 97, 112, 115, 104, 111, 116, 95, 112, 114, 101, 118, 105, 101, 119, 49, 8, 102, 100, 95, 119, 114, 105, 116, 101, 0, 0, 22, 119, 97, 115, 105, 95, 115, 110, 97, 112, 115, 104, 111, 116, 95, 112, 114, 101, 118, 105, 101, 119, 49, 14, 97, 114, 103, 115, 95, 115, 105, 122, 101, 115, 95, 103, 101, 116, 0, 1, 22, 119, 97, 115, 105, 95, 115, 110, 97, 112, 115, 104, 111, 116, 95, 112, 114, 101, 118, 105, 101, 119, 49, 9, 112, 114, 111, 99, 95, 101, 120, 105, 116, 0, 2, 3, 2, 1, 3, 5, 3, 1, 0, 1, 7, 19, 2, 6, 109, 101, 109, 111, 114, 121, 2, 0, 6, 95, 115, 116, 97, 114, 116, 0, 3, 10, 46, 1, 44, 0, 65, 0, 65, 16, 54, 2, 0, 65, 4, 65, 13, 54, 2, 0, 65, 1, 65, 0, 65, 1, 65, 8, 16, 0, 26, 65, 32, 65, 36, 16, 1, 26, 65, 40, 65, 32, 40, 2, 0, 106, 16, 2, 11, 11, 19, 1, 0, 65, 16, 11, 13, 104, 105, 32, 102, 114, 111, 109, 32, 119, 97, 115, 109, 10}

// Expected values captured from real Node (v26) running the same script.
func TestNodeWASI(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "out.txt")
	ints := make([]int, len(wasiHelloWasm))
	for i, b := range wasiHelloWasm {
		ints[i] = int(b)
	}
	bytesJSON, _ := json.Marshal(ints)
	outJSON, _ := json.Marshal(out)
	p := New([]string{"noderati"})
	p.SetSkipTypeCheck(true)
	_, errs := RunCJS(p, `const { WASI } = require('wasi');
const fs = require('fs');
const res = [];
const fd = fs.openSync(`+string(outJSON)+`, 'w');
const w = new WASI({ version: 'preview1', args: ['a', 'b'], stdout: fd });
res.push(Object.keys(w), Object.keys(w.getImportObject()), Object.keys(w.wasiImport).length, w.wasiImport.path_open.length);
const inst = new WebAssembly.Instance(new WebAssembly.Module(new Uint8Array(`+string(bytesJSON)+`)), w.getImportObject());
res.push(w.start(inst));
fs.closeSync(fd);
for (const f of [() => w.start(inst), () => new WASI(), () => new WASI({ version: 'x' }), () => new WASI({ version: 'preview1' }).start({ exports: {} }), () => new WASI({ version: 'preview1', env: 1 })]) {
  try { f(); } catch (e) { res.push(e.code + ': ' + e.message); }
}
res.push(Object.keys(new WASI({ version: 'unstable' }).getImportObject()));
globalThis.__result = JSON.stringify(res);
`, filepath.Join(dir, "wasi.cjs"))
	if len(errs) > 0 {
		t.Fatalf("RunCJS: %v", errs[0])
	}
	got, _ := p.GetVM().GlobalObject.GetOwn("__result")
	want := `[["wasiImport"],["wasi_snapshot_preview1"],46,9,42,"ERR_WASI_ALREADY_STARTED: WASI instance has already started","ERR_INVALID_ARG_TYPE: The \"options.version\" property must be of type string. Received undefined","ERR_INVALID_ARG_VALUE: The property 'options.version' unsupported WASI version. Received 'x'","ERR_INVALID_ARG_TYPE: \"instance.exports.memory\" property must be a WebAssembly.Memory object","ERR_INVALID_ARG_TYPE: The \"options.env\" property must be of type object. Received type number (1)",["wasi_unstable"]]`
	if got.ToString() != want {
		t.Errorf("got  %s\nwant %s", got.ToString(), want)
	}
	if b, _ := os.ReadFile(out); string(b) != "hi from wasm\n" {
		t.Errorf("stdout file = %q", b)
	}
}
