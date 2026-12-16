package host

import (
	_ "embed"
	"fmt"

	"github.com/nooga/paserati/pkg/driver"
)

// pathShim is node:path: Node's own lib/path.js (path.js), so posix and
// win32 behave exactly as Node's, edge cases included.
//
//go:embed path.js
var pathShim string

const pathFlavorShim = `import path from "node:path";
const p = path.%s;
export default p;
export const { resolve, normalize, isAbsolute, join, relative, toNamespacedPath, dirname, basename, extname, format,
  parse, matchesGlob, sep, delimiter, _makeLong, win32, posix } = p;
`

// declarePath registers node:path, node:path/posix and node:path/win32
// (the latter two are path.posix and path.win32, as in Node), and the Go
// glob matcher behind path.matchesGlob.
func declarePath(p *driver.Paserati) {
	p.DeclareModule("noderati-internal:path-native", func(m *driver.ModuleBuilder) {
		m.Function("matchesGlob", func(path, pattern string, win bool) bool {
			return matchesGlob(path, pattern, win)
		})
		m.Function("resolve", posixResolve)
		m.Function("normalize", posixNormalize)
		m.Function("join", posixJoin)
		m.Function("relative", posixRelative)
		m.Function("dirname", posixDirname)
		m.Function("basename", posixBasename)
		m.Function("extname", posixExtname)
	})
	registerJSShim("path", pathShim)
	registerJSShim("path/posix", fmt.Sprintf(pathFlavorShim, "posix"))
	registerJSShim("path/win32", fmt.Sprintf(pathFlavorShim, "win32"))
}
