package host

import (
	"fmt"
	"net/url"
	"path/filepath"
	"strings"

	whatwg "github.com/nlnwa/whatwg-url/url"
	"github.com/nooga/paserati/pkg/driver"
	"github.com/nooga/paserati/pkg/vm"
	"golang.org/x/net/idna"
)

// hrefSlot is the internal slot a WHATWG URL instance (whatwg_url.go)
// keeps its serialization in, so Go code can recognize URL arguments.
const hrefSlot = "[[URLHref]]"

// hrefFromURLLike reports whether v is a URL instance, returning its
// href. Shared by fs path arguments and fileURLToPath.
func hrefFromURLLike(v vm.Value) (string, bool) {
	if v.Type() != vm.TypeObject {
		return "", false
	}
	obj := v.AsPlainObject()
	if obj == nil {
		return "", false
	}
	if href, ok := obj.GetInternal(hrefSlot); ok && href.IsString() {
		return href.ToString(), true
	}
	hrefVal, ok := obj.GetOwn("href")
	if !ok || !hrefVal.IsString() {
		return "", false
	}
	if _, ok := obj.GetOwn("protocol"); !ok {
		return "", false
	}
	return hrefVal.ToString(), true
}

// fileURLStringToPath converts a file: URL string to a path, for Go
// callers (fs path arguments, the ESM resolver).
func fileURLStringToPath(fileURL string) (string, error) {
	u, err := whatwg.Parse(fileURL)
	if err != nil {
		return "", err
	}
	if u.Scheme() != "file" {
		return "", fmt.Errorf("The URL must be of scheme file")
	}
	escaped := u.Pathname()
	if strings.Contains(strings.ToLower(escaped), "%2f") {
		return "", fmt.Errorf("File URL path must not include encoded / characters")
	}
	p, err := url.PathUnescape(escaped)
	if err != nil {
		return "", err
	}
	return filepath.FromSlash(p), nil
}

// urlRecord flattens a parsed URL into the component list the JS URL
// class caches: href, origin, protocol, username, password, host,
// hostname, port, pathname, search, hash.
func urlRecord(u *whatwg.Url) vm.Value {
	parts := []string{u.Href(false), urlOrigin(u), u.Protocol(), u.Username(), u.Password(), u.Host(), u.Hostname(),
		u.Port(), u.Pathname(), u.Search(), u.Hash()}
	vals := make([]vm.Value, len(parts))
	for i, s := range parts {
		vals[i] = vm.NewString(s)
	}
	return vm.NewArrayWithArgs(vals)
}

func urlOrigin(u *whatwg.Url) string {
	switch u.Scheme() {
	case "http", "https", "ws", "wss", "ftp":
		return u.Scheme() + "://" + u.Host()
	case "blob":
		if inner, err := whatwg.Parse(u.Pathname()); err == nil && (inner.Scheme() == "http" || inner.Scheme() == "https") {
			return urlOrigin(inner)
		}
	}
	return "null"
}

func declareURL(p *driver.Paserati) {
	// The Go half of node:url and of the global URL class (both JS, in
	// url_legacy.go and whatwg_url.go). URL is not declared here as a
	// class: preloading a native module that exports a class named URL
	// replaces the global URL with it.
	p.DeclareModule("noderati-internal:url", func(m *driver.ModuleBuilder) {
		// parse(target, input, base?) parses input (against base when
		// given), stores the href in target's internal slot and returns
		// the component record, or null when the input isn't a URL.
		m.Function("parse", func(target vm.Value, input string, base vm.Value) vm.Value {
			var u *whatwg.Url
			var err error
			if base.IsUndefined() {
				u, err = whatwg.Parse(input)
			} else {
				u, err = whatwg.ParseRef(base.ToString(), input)
			}
			if err != nil {
				return vm.Null
			}
			if target.Type() == vm.TypeObject {
				target.AsPlainObject().SetInternal(hrefSlot, vm.NewString(u.Href(false)))
			}
			return urlRecord(u)
		})
		// set(target, href, component, value) applies a URL setter.
		m.Function("set", func(target vm.Value, href, component, value string) vm.Value {
			u, err := whatwg.Parse(href)
			if err != nil {
				return vm.Null
			}
			switch component {
			case "protocol":
				u.SetProtocol(value)
			case "username":
				u.SetUsername(value)
			case "password":
				u.SetPassword(value)
			case "host":
				u.SetHost(value)
			case "hostname":
				u.SetHostname(value)
			case "port":
				u.SetPort(value)
			case "pathname":
				u.SetPathname(value)
			case "search":
				u.SetSearch(value)
			case "hash":
				u.SetHash(value)
			}
			if target.Type() == vm.TypeObject {
				target.AsPlainObject().SetInternal(hrefSlot, vm.NewString(u.Href(false)))
			}
			return urlRecord(u)
		})
		m.Function("domainToASCII", func(domain string) string {
			out, err := idna.Lookup.ToASCII(domain)
			if err != nil {
				return ""
			}
			return out
		})
		m.Function("domainToUnicode", func(domain string) string {
			out, err := idna.Lookup.ToUnicode(domain)
			if err != nil {
				return ""
			}
			return out
		})
		m.Default(nil)
	})
	registerJSShim("noderati-internal:whatwg-url", whatwgURLShim)
	registerJSShim("url", urlShim)
}
