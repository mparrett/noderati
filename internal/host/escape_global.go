package host

import (
	"strings"
	"unicode/utf16"

	"github.com/nooga/paserati/pkg/driver"
	"github.com/nooga/paserati/pkg/vm"
)

// escapeUnreserved is the set escape() leaves alone (ECMA-262 B.2.1.1):
// ASCII letters, digits and @*_+-./
func escapeUnreserved(u uint16) bool {
	return (u >= 'A' && u <= 'Z') || (u >= 'a' && u <= 'z') || (u >= '0' && u <= '9') ||
		strings.IndexByte("@*_+-./", byte(u)) >= 0 && u < 0x80
}

const upperHex = "0123456789ABCDEF"

// jsEscape is Annex B escape(string): code units below 256 become %XX,
// the rest %uXXXX.
func jsEscape(s string) string {
	units := vm.StringToUTF16(s)
	var b strings.Builder
	for _, u := range units {
		switch {
		case escapeUnreserved(u):
			b.WriteByte(byte(u))
		case u < 256:
			b.WriteByte('%')
			b.WriteByte(upperHex[u>>4])
			b.WriteByte(upperHex[u&15])
		default:
			b.WriteString("%u")
			for shift := 12; shift >= 0; shift -= 4 {
				b.WriteByte(upperHex[(u>>shift)&15])
			}
		}
	}
	return b.String()
}

func hexVal(u uint16) (uint16, bool) {
	switch {
	case u >= '0' && u <= '9':
		return u - '0', true
	case u >= 'a' && u <= 'f':
		return u - 'a' + 10, true
	case u >= 'A' && u <= 'F':
		return u - 'A' + 10, true
	}
	return 0, false
}

// jsUnescape is Annex B unescape(string): %uXXXX and %XX become the code
// unit they name; anything malformed is kept as is.
func jsUnescape(s string) string {
	units := vm.StringToUTF16(s)
	out := make([]uint16, 0, len(units))
	hexRun := func(at, n int) (uint16, bool) {
		if at+n > len(units) {
			return 0, false
		}
		var v uint16
		for i := 0; i < n; i++ {
			d, ok := hexVal(units[at+i])
			if !ok {
				return 0, false
			}
			v = v<<4 | d
		}
		return v, true
	}
	for k := 0; k < len(units); k++ {
		c := units[k]
		if c == '%' {
			if k+1 < len(units) && units[k+1] == 'u' {
				if v, ok := hexRun(k+2, 4); ok {
					out = append(out, v)
					k += 5
					continue
				}
			} else if v, ok := hexRun(k+1, 2); ok {
				out = append(out, v)
				k += 2
				continue
			}
		}
		out = append(out, c)
	}
	return utf16UnitsToString(out)
}

// utf16UnitsToString builds a JS string from code units, lone surrogates
// included (WTF-8, as paserati stores strings).
func utf16UnitsToString(units []uint16) string {
	var b strings.Builder
	for i := 0; i < len(units); i++ {
		u := units[i]
		if utf16.IsSurrogate(rune(u)) && u < 0xDC00 && i+1 < len(units) && units[i+1] >= 0xDC00 && units[i+1] < 0xE000 {
			b.WriteRune(utf16.DecodeRune(rune(u), rune(units[i+1])))
			i++
			continue
		}
		r := rune(u)
		if !utf16.IsSurrogate(r) {
			b.WriteRune(r)
			continue
		}
		// A lone surrogate is its own 3-byte WTF-8 sequence.
		b.WriteByte(byte(0xE0 | r>>12))
		b.WriteByte(byte(0x80 | (r>>6)&0x3F))
		b.WriteByte(byte(0x80 | r&0x3F))
	}
	return b.String()
}

// installEscapeGlobals adds the Annex B escape/unescape globals, which
// paserati does not provide and Node (V8) does.
func installEscapeGlobals(p *driver.Paserati) {
	vmInst := p.GetVM()
	gt, ok := vmInst.GetGlobal("globalThis")
	if !ok || gt.AsPlainObject() == nil {
		return
	}
	g := gt.AsPlainObject()
	str := func(args []vm.Value) string {
		if len(args) == 0 {
			return "undefined"
		}
		return args[0].ToString()
	}
	if _, exists := g.GetOwn("escape"); !exists {
		g.SetOwnNonEnumerable("escape", vm.NewNativeFunction(1, false, "escape", func(args []vm.Value) (vm.Value, error) {
			return vm.NewString(jsEscape(str(args))), nil
		}))
	}
	if _, exists := g.GetOwn("unescape"); !exists {
		g.SetOwnNonEnumerable("unescape", vm.NewNativeFunction(1, false, "unescape", func(args []vm.Value) (vm.Value, error) {
			return vm.NewString(jsUnescape(str(args))), nil
		}))
	}
}
