package host

import "strings"

// Go ports of the hot posix functions of Node's lib/path.js (path.js),
// line for line, so path.posix stays exact while running at native speed;
// path.js validates arguments and reads process.cwd() before calling
// these. Byte indexing is equivalent to Node's UTF-16 indexing here: the
// only characters examined are ASCII '/' and '.', which never occur inside
// a multi-byte UTF-8 sequence.

// posixNormalizeString is normalizeString(path, allowAboveRoot, '/').
func posixNormalizeString(path string, allowAboveRoot bool) string {
	var res strings.Builder
	resLen := 0
	resStr := func() string { return res.String() }
	lastSegmentLength := 0
	lastSlash := -1
	dots := 0
	var code byte
	for i := 0; i <= len(path); i++ {
		if i < len(path) {
			code = path[i]
		} else if code == '/' {
			break
		} else {
			code = '/'
		}
		if code == '/' {
			if lastSlash == i-1 || dots == 1 {
				// NOOP
			} else if dots == 2 {
				s := resStr()
				if resLen < 2 || lastSegmentLength != 2 || s[resLen-1] != '.' || s[resLen-2] != '.' {
					if resLen > 2 {
						lastSlashIndex := resLen - lastSegmentLength - 1
						res.Reset()
						if lastSlashIndex == -1 {
							resLen = 0
							lastSegmentLength = 0
						} else {
							s = s[:lastSlashIndex]
							res.WriteString(s)
							resLen = len(s)
							lastSegmentLength = resLen - 1 - strings.LastIndexByte(s, '/')
						}
						lastSlash = i
						dots = 0
						continue
					} else if resLen != 0 {
						res.Reset()
						resLen = 0
						lastSegmentLength = 0
						lastSlash = i
						dots = 0
						continue
					}
				}
				if allowAboveRoot {
					if resLen > 0 {
						res.WriteString("/..")
						resLen += 3
					} else {
						res.WriteString("..")
						resLen += 2
					}
					lastSegmentLength = 2
				}
			} else {
				seg := path[lastSlash+1 : i]
				if resLen > 0 {
					res.WriteByte('/')
					res.WriteString(seg)
					resLen += 1 + len(seg)
				} else {
					res.WriteString(seg)
					resLen = len(seg)
				}
				lastSegmentLength = i - lastSlash - 1
			}
			lastSlash = i
			dots = 0
		} else if code == '.' && dots != -1 {
			dots++
		} else {
			dots = -1
		}
	}
	return res.String()
}

// posixResolve is posix.resolve for validated paths; cwd is
// process.cwd(), read by the caller only when the paths are not absolute.
func posixResolve(paths []string, cwd string) string {
	if len(paths) == 0 || (len(paths) == 1 && (paths[0] == "" || paths[0] == ".")) {
		if strings.HasPrefix(cwd, "/") {
			return cwd
		}
	}
	resolvedPath := ""
	resolvedAbsolute := false
	for i := len(paths) - 1; i >= 0 && !resolvedAbsolute; i-- {
		p := paths[i]
		if p == "" {
			continue
		}
		resolvedPath = p + "/" + resolvedPath
		resolvedAbsolute = p[0] == '/'
	}
	if !resolvedAbsolute {
		resolvedPath = cwd + "/" + resolvedPath
		resolvedAbsolute = strings.HasPrefix(cwd, "/")
	}
	resolvedPath = posixNormalizeString(resolvedPath, !resolvedAbsolute)
	if resolvedAbsolute {
		return "/" + resolvedPath
	}
	if resolvedPath == "" {
		return "."
	}
	return resolvedPath
}

// posixNormalize is posix.normalize.
func posixNormalize(path string) string {
	if path == "" {
		return "."
	}
	isAbsolute := path[0] == '/'
	trailingSeparator := path[len(path)-1] == '/'
	path = posixNormalizeString(path, !isAbsolute)
	if path == "" {
		if isAbsolute {
			return "/"
		}
		if trailingSeparator {
			return "./"
		}
		return "."
	}
	if trailingSeparator {
		path += "/"
	}
	if isAbsolute {
		return "/" + path
	}
	return path
}

// posixJoin is posix.join for validated, non-empty parts.
func posixJoin(parts []string) string {
	if len(parts) == 0 {
		return "."
	}
	return posixNormalize(strings.Join(parts, "/"))
}

// posixRelative is posix.relative after both sides were resolved.
func posixRelative(from, to string) string {
	if from == to {
		return ""
	}
	const fromStart, toStart = 1, 1
	fromEnd := len(from)
	fromLen := fromEnd - fromStart
	toLen := len(to) - toStart
	length := toLen
	if fromLen < toLen {
		length = fromLen
	}
	lastCommonSep := -1
	i := 0
	for ; i < length; i++ {
		fromCode := from[fromStart+i]
		if fromCode != to[toStart+i] {
			break
		} else if fromCode == '/' {
			lastCommonSep = i
		}
	}
	if i == length {
		if toLen > length {
			if to[toStart+i] == '/' {
				return to[toStart+i+1:]
			}
			if i == 0 {
				return to[toStart+i:]
			}
		} else if fromLen > length {
			if from[fromStart+i] == '/' {
				lastCommonSep = i
			} else if i == 0 {
				lastCommonSep = 0
			}
		}
	}
	var out strings.Builder
	for i = fromStart + lastCommonSep + 1; i <= fromEnd; i++ {
		if i == fromEnd || from[i] == '/' {
			if out.Len() == 0 {
				out.WriteString("..")
			} else {
				out.WriteString("/..")
			}
		}
	}
	return out.String() + to[toStart+lastCommonSep:]
}

// posixDirname is posix.dirname.
func posixDirname(path string) string {
	if path == "" {
		return "."
	}
	hasRoot := path[0] == '/'
	end := -1
	matchedSlash := true
	for i := len(path) - 1; i >= 1; i-- {
		if path[i] == '/' {
			if !matchedSlash {
				end = i
				break
			}
		} else {
			matchedSlash = false
		}
	}
	if end == -1 {
		if hasRoot {
			return "/"
		}
		return "."
	}
	if hasRoot && end == 1 {
		return "//"
	}
	return path[:end]
}

// posixBasename is posix.basename; hasSuffix tells an undefined suffix
// apart from an empty one.
func posixBasename(path, suffix string, hasSuffix bool) string {
	start := 0
	end := -1
	matchedSlash := true
	if hasSuffix && len(suffix) > 0 && len(suffix) <= len(path) {
		if suffix == path {
			return ""
		}
		extIdx := len(suffix) - 1
		firstNonSlashEnd := -1
		for i := len(path) - 1; i >= 0; i-- {
			code := path[i]
			if code == '/' {
				if !matchedSlash {
					start = i + 1
					break
				}
			} else {
				if firstNonSlashEnd == -1 {
					matchedSlash = false
					firstNonSlashEnd = i + 1
				}
				if extIdx >= 0 {
					if code == suffix[extIdx] {
						extIdx--
						if extIdx == -1 {
							end = i
						}
					} else {
						extIdx = -1
						end = firstNonSlashEnd
					}
				}
			}
		}
		if start == end {
			end = firstNonSlashEnd
		} else if end == -1 {
			end = len(path)
		}
		return path[start:end]
	}
	for i := len(path) - 1; i >= 0; i-- {
		if path[i] == '/' {
			if !matchedSlash {
				start = i + 1
				break
			}
		} else if end == -1 {
			matchedSlash = false
			end = i + 1
		}
	}
	if end == -1 {
		return ""
	}
	return path[start:end]
}

// posixExtname is posix.extname.
func posixExtname(path string) string {
	startDot := -1
	startPart := 0
	end := -1
	matchedSlash := true
	preDotState := 0
	for i := len(path) - 1; i >= 0; i-- {
		c := path[i]
		if c == '/' {
			if !matchedSlash {
				startPart = i + 1
				break
			}
			continue
		}
		if end == -1 {
			matchedSlash = false
			end = i + 1
		}
		if c == '.' {
			if startDot == -1 {
				startDot = i
			} else if preDotState != 1 {
				preDotState = 1
			}
		} else if startDot != -1 {
			preDotState = -1
		}
	}
	if startDot == -1 || end == -1 || preDotState == 0 ||
		(preDotState == 1 && startDot == end-1 && startDot == startPart+1) {
		return ""
	}
	return path[startDot:end]
}
