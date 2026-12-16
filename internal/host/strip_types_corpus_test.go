package host

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"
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
	var cases []struct{ File, Src, Out, Code, Msg string }
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	fails := 0
	for _, c := range cases {
		if os.Getenv("STRIP_TYPES_TRACE") != "" {
			t.Logf("file %s", c.File)
		}
		start := time.Now()
		out, code, msg := stripTypeScriptTypes(c.Src)
		if d := time.Since(start); d > time.Second {
			t.Errorf("%s took %v", c.File, d)
		}
		wantMsg := c.Msg
		if c.Code == tsErrInvalid {
			wantMsg = msg // swc's parser messages are not reproduced
		}
		if out != c.Out || code != c.Code || msg != wantMsg {
			fails++
			if code == tsErrInvalid && c.Code != tsErrInvalid {
				s := &tsStrip{src: strings.TrimPrefix(c.Src, "\uFEFF"), inAsync: true, modOK: true}
				s.run()
				lo := max(0, s.errPos-80)
				t.Errorf("%s: %s at %d: %q", c.File, msg, s.errPos, s.src[lo:min(len(s.src), s.errPos+40)])
				continue
			}
			if len(c.Src) > 300 {
				i := 0
				for i < len(out) && i < len(c.Out) && out[i] == c.Out[i] {
					i++
				}
				lo, hi := max(0, i-120), min(len(c.Src), i+120)
				t.Errorf("%s @%d: src %q\n got  %q %s %q\n want %q", c.File, i, c.Src[lo:hi], out[min(lo, len(out)):min(hi, len(out))], code, msg, c.Out[min(lo, len(c.Out)):min(hi, len(c.Out))]+" "+c.Code+" "+c.Msg)
				continue
			}
			t.Errorf("src  %q\n got  %q %s %q\n want %q %s %q", c.Src, out, code, msg, c.Out, c.Code, c.Msg)
		}
	}
	t.Logf("%d/%d match", len(cases)-fails, len(cases))
}
