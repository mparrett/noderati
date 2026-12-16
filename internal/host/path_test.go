package host

import (
	"os"
	"runtime"
	"strings"
	"testing"
)

// node:path is Node's lib/path.js. testdata/path/table.cjs runs every
// posix and win32 function over awkward inputs (drive letters, UNC and
// device paths, repeated and trailing separators, dot segments);
// table.node.txt is real Node v26's output.
func TestPathMatchesNodeTable(t *testing.T) {
	src, err := os.ReadFile("testdata/path/table.cjs")
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile("testdata/path/table.node.txt")
	if err != nil {
		t.Fatal(err)
	}
	got, _ := runCJSFiles(t, map[string]string{"main.cjs": string(src)}, "main.cjs")
	gotLines := strings.Split(got, "\n")
	wantLines := strings.Split(strings.TrimRight(string(want), "\n"), "\n")
	if len(gotLines) != len(wantLines) {
		t.Fatalf("got %d lines, want %d", len(gotLines), len(wantLines))
	}
	for i := range wantLines {
		if gotLines[i] != wantLines[i] {
			t.Errorf("line %d:\ngot  %s\nwant %s", i+1, gotLines[i], wantLines[i])
		}
	}
}

// path/posix and path/win32 are path.posix and path.win32 for require and
// import alike; matchesGlob follows Node's minimatch options (case-
// insensitive on macOS); validation errors match. glob.node.txt is real
// Node v26's output (on macOS).
func TestPathModulesAndGlobMatchNode(t *testing.T) {
	src, err := os.ReadFile("testdata/path/glob.mjs")
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile("testdata/path/glob.node.txt")
	if err != nil {
		t.Fatal(err)
	}
	script := strings.Replace(string(src), "console.log(JSON.stringify(out, null, 0));", "JSON.stringify(out, null, 0)", 1)
	script = strings.Replace(script, "import.meta.url", `"file:///x.mjs"`, 1)
	got := runScriptString(t, script)
	w := strings.TrimSpace(string(want))
	if runtimeGOOS() != "darwin" {
		t.Skip("expected output captured on macOS (case-insensitive globs)")
	}
	if got != w {
		t.Errorf("got  %s\nwant %s", got, w)
	}
}

func runtimeGOOS() string { return runtime.GOOS }
