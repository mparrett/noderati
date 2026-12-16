package host

import "testing"

// Expected output captured from real Node v26 running the same script.
func TestEscapeUnescapeGlobals(t *testing.T) {
	got := runScriptString(t, `
const cases = ["abc", "a b+c@*_-./", "é€😀", "ÿĀ", "%41%u0042%zz%u12%", "%uD83D", "%uD83D%uDE00", "", "ÿ"];
const out = cases.map(c => [escape(c), unescape(c), unescape(escape(c)) === c]);
out.push(escape.length, unescape.length, Object.getOwnPropertyDescriptor(globalThis, "escape").enumerable, escape(), unescape(undefined));
JSON.stringify(out)
`)
	want := `[["abc","abc",true],["a%20b+c@*_-./","a b+c@*_-./",true],["%E9%u20AC%uD83D%uDE00","é€😀",true],["%FF%u0100","ÿĀ",true],["%2541%25u0042%25zz%25u12%25","AB%zz%u12%",true],["%25uD83D","\ud83d",true],["%25uD83D%25uDE00","😀",true],["","",true],["%FF","ÿ",true],1,1,false,"undefined","undefined"]`
	if got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

// A JSDoc @import tag in a required CommonJS file is only a comment
// (paserati#736 made it a SyntaxError).
func TestRequireFileWithJSDocImport(t *testing.T) {
	got, _ := runCJSFiles(t, map[string]string{
		"main.cjs": `module.exports = require("./dep.js").v;`,
		"dep.js":   "\"use strict\";\n/** @import { A } from \"./nope\" */\n/**\n * @import { B } from \"@x/y\"\n */\nconst s = \"/** @import keep */\";\nexports.v = s;\n",
	}, "main.cjs")
	if got != "/** @import keep */" {
		t.Errorf("got %q", got)
	}
}
