package host

import (
	"regexp"
	"strings"
	"sync"

	"github.com/nooga/paserati/pkg/driver"
	"github.com/nooga/paserati/pkg/vm"
)

// installPathExtras wires the path modules together the way Node's are
// (path.posix === require("path/posix"), path.posix.win32 ===
// path.win32, ...) and adds path.matchesGlob to all three.
func installPathExtras(p *driver.Paserati) {
	vmInst := p.GetVM()
	defaults := map[string]*vm.PlainObject{}
	records := map[string]map[string]vm.Value{}
	for _, name := range []string{"path", "path/posix", "path/win32"} {
		rec, err := p.LoadModule(name, ".")
		if err != nil {
			return
		}
		exports := rec.GetExportValues()
		def, ok := exports["default"]
		if !ok || def.AsPlainObject() == nil {
			return
		}
		defaults[name] = def.AsPlainObject()
		records[name] = exports
	}
	posix := vm.NewValueFromPlainObject(defaults["path/posix"])
	win32 := vm.NewValueFromPlainObject(defaults["path/win32"])
	set := func(module, key string, v vm.Value) {
		defaults[module].SetOwn(key, v)
		records[module][key] = v
	}
	for _, module := range []string{"path", "path/posix", "path/win32"} {
		set(module, "posix", posix)
		set(module, "win32", win32)
	}
	glob := func(win bool) vm.Value {
		name := "matchesGlob"
		return vm.NewNativeFunction(2, false, name, func(args []vm.Value) (vm.Value, error) {
			pathArg, patternArg := argAt(args, 0), argAt(args, 1)
			if !pathArg.IsString() {
				return vm.Undefined, newNodeTypeError(vmInst, "ERR_INVALID_ARG_TYPE",
					`The "path" argument must be of type string.`+receivedSuffix(vmInst, pathArg))
			}
			if !patternArg.IsString() {
				return vm.Undefined, newNodeTypeError(vmInst, "ERR_INVALID_ARG_TYPE",
					`The "pattern" argument must be of type string.`+receivedSuffix(vmInst, patternArg))
			}
			return vm.BooleanValue(matchesGlob(pathArg.ToString(), patternArg.ToString(), win)), nil
		})
	}
	posixGlob, win32Glob := glob(false), glob(true)
	set("path/posix", "matchesGlob", posixGlob)
	set("path/win32", "matchesGlob", win32Glob)
	set("path", "matchesGlob", posixGlob)
}

// matchesGlob is path.matchesGlob: minimatch semantics as Node configures
// them (no negation, no comments, dotfiles only matched explicitly, `**`
// never entering dot directories; on win32 a backslash separates path
// segments rather than escaping).
func matchesGlob(path, pattern string, win bool) bool {
	split := func(s string) []string {
		if win {
			s = strings.ReplaceAll(s, `\`, "/")
		}
		return strings.Split(s, "/")
	}
	pathSegs := split(path)
	for _, expanded := range expandBraces(pattern) {
		if globMatchSegments(split(expanded), pathSegs, win) {
			return true
		}
	}
	return false
}

func globMatchSegments(pattern, path []string, win bool) bool {
	if len(pattern) == 0 {
		return len(path) == 0
	}
	if pattern[0] == "**" {
		rest := pattern[1:]
		if len(rest) == 0 {
			// A trailing ** needs at least one (possibly empty) segment.
			if len(path) == 0 {
				return false
			}
			for _, seg := range path {
				if strings.HasPrefix(seg, ".") {
					return false
				}
			}
			return true
		}
		for i := 0; i <= len(path); i++ {
			if globMatchSegments(rest, path[i:], win) {
				return true
			}
			if i < len(path) && strings.HasPrefix(path[i], ".") {
				return false
			}
		}
		return false
	}
	if len(path) == 0 {
		return false
	}
	if !globMatchSegment(pattern[0], path[0], win) {
		return false
	}
	return globMatchSegments(pattern[1:], path[1:], win)
}

var globSegmentCache sync.Map // pattern -> *regexp.Regexp

func globMatchSegment(pattern, seg string, win bool) bool {
	if strings.HasPrefix(seg, ".") && !strings.HasPrefix(pattern, ".") {
		return false
	}
	key := pattern
	if win {
		key = "w\x00" + pattern
	}
	cached, ok := globSegmentCache.Load(key)
	if !ok {
		cached, _ = globSegmentCache.LoadOrStore(key, regexp.MustCompile("^"+pathGlobSegmentRegexp(pattern, win)+"$"))
	}
	return cached.(*regexp.Regexp).MatchString(seg)
}

func pathGlobSegmentRegexp(pattern string, win bool) string {
	var b strings.Builder
	runes := []rune(pattern)
	for i := 0; i < len(runes); i++ {
		c := runes[i]
		switch c {
		case '*':
			for i+1 < len(runes) && runes[i+1] == '*' {
				i++
			}
			b.WriteString(".*")
		case '?':
			b.WriteString(".")
		case '[':
			end := -1
			for j := i + 1; j < len(runes); j++ {
				if runes[j] == ']' && j > i+1 && !(j == i+2 && (runes[i+1] == '!' || runes[i+1] == '^')) {
					end = j
					break
				}
			}
			if end == -1 {
				b.WriteString(regexp.QuoteMeta("["))
				continue
			}
			class := runes[i+1 : end]
			b.WriteByte('[')
			if len(class) > 0 && (class[0] == '!' || class[0] == '^') {
				b.WriteByte('^')
				class = class[1:]
			}
			for _, r := range class {
				if r == '\\' || r == ']' || r == '[' || r == '^' {
					b.WriteByte('\\')
				}
				b.WriteRune(r)
			}
			b.WriteByte(']')
			i = end
		case '\\':
			if !win && i+1 < len(runes) {
				i++
				b.WriteString(regexp.QuoteMeta(string(runes[i])))
			} else {
				b.WriteString(regexp.QuoteMeta(string(c)))
			}
		default:
			b.WriteString(regexp.QuoteMeta(string(c)))
		}
	}
	return b.String()
}

// expandBraces expands {a,b} alternatives (nested too) into every
// pattern they stand for.
func expandBraces(pattern string) []string {
	depth, start := 0, -1
	for i := 0; i < len(pattern); i++ {
		switch pattern[i] {
		case '\\':
			i++
		case '{':
			if depth == 0 {
				start = i
			}
			depth++
		case '}':
			if depth == 0 {
				continue
			}
			depth--
			if depth == 0 {
				body := pattern[start+1 : i]
				parts := splitTopLevelCommas(body)
				if len(parts) < 2 {
					continue
				}
				var out []string
				for _, part := range parts {
					out = append(out, expandBraces(pattern[:start]+part+pattern[i+1:])...)
				}
				return out
			}
		}
	}
	return []string{pattern}
}

func splitTopLevelCommas(s string) []string {
	var parts []string
	depth, last := 0, 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\\':
			i++
		case '{':
			depth++
		case '}':
			depth--
		case ',':
			if depth == 0 {
				parts = append(parts, s[last:i])
				last = i + 1
			}
		}
	}
	return append(parts, s[last:])
}
