package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// The test binary doubles as noderati: with NODERATI_AS_CLI set it runs
// main() on its arguments, so process.exit and exit statuses are real.
func init() {
	if os.Getenv("NODERATI_AS_CLI") == "1" {
		os.Args = append([]string{os.Args[0]}, os.Args[2:]...)
		main()
	}
}

func runCLI(t *testing.T, args ...string) (string, int) {
	t.Helper()
	cmd := exec.Command(os.Args[0], append([]string{"-test.run=^$"}, args...)...)
	cmd.Env = append(os.Environ(), "NODERATI_AS_CLI=1")
	out, err := cmd.Output()
	code := 0
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		code = ee.ExitCode()
	} else if err != nil {
		t.Fatalf("run: %v", err)
	}
	return string(out), code
}

// Expected stdout and status captured from real Node (v26).
func TestProcessExitEvents(t *testing.T) {
	script := filepath.Join(t.TempDir(), "exit.js")
	src := `let n = 0;
process.on('beforeExit', (code) => { console.log('beforeExit', code, n); if (n++ < 2) setTimeout(() => console.log('more work', n), 1); });
process.on('exit', (code) => console.log('exit fired', code, process.exitCode));
const mode = process.argv[2];
if (mode === 'code') process.exitCode = 7;
if (mode === 'exit') { setTimeout(() => process.exit(3), 1); }
if (mode === 'throw') { setTimeout(() => { throw new Error('boom'); }, 1); }
console.log('main done');
`
	if err := os.WriteFile(script, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		mode string
		out  string
		code int
	}{
		{"plain", "main done\nbeforeExit 0 0\nmore work 1\nbeforeExit 0 1\nmore work 2\nbeforeExit 0 2\nexit fired 0 undefined\n", 0},
		{"code", "main done\nbeforeExit 7 0\nmore work 1\nbeforeExit 7 1\nmore work 2\nbeforeExit 7 2\nexit fired 7 7\n", 7},
		{"exit", "main done\nexit fired 3 3\n", 3},
		{"throw", "main done\nexit fired 1 1\n", 1},
	}
	for _, c := range cases {
		out, code := runCLI(t, script, c.mode)
		if out != c.out || code != c.code {
			t.Errorf("%s: got %q (status %d), want %q (status %d)", c.mode, out, code, c.out, c.code)
		}
	}
}
