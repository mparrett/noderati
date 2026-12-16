package host

import (
	"encoding/json"
	"os"
	"testing"
)

// TestStripTypesCorpus compares against a corpus captured from Node:
// STRIP_TYPES_CORPUS names a JSON array of {src, out} or {src, code, msg}.
func TestStripTypesCorpus(t *testing.T) {
	path := os.Getenv("STRIP_TYPES_CORPUS")
	if path == "" {
		t.Skip("STRIP_TYPES_CORPUS not set")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct{ Src, Out, Code, Msg string }
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	fails := 0
	for _, c := range cases {
		out, code, msg := stripTypeScriptTypes(c.Src)
		wantMsg := c.Msg
		if c.Code == tsErrInvalid {
			wantMsg = msg // swc's parser messages are not reproduced
		}
		if out != c.Out || code != c.Code || msg != wantMsg {
			fails++
			t.Errorf("src  %q\n got  %q %s %q\n want %q %s %q", c.Src, out, code, msg, c.Out, c.Code, c.Msg)
		}
	}
	t.Logf("%d/%d match", len(cases)-fails, len(cases))
}
