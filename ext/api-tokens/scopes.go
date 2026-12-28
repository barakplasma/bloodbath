package apitokens

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	scopesv1 "pocketone.dev/ext/contracts/scopes/v1"
	"pocketone.dev/ext/contracts/types/grant/v1"
)

// What a token can be limited to is the app's scopes (scopes/v1), which the code that checks them declares. A limited
// token authenticates on the requests that its scopes match (their Paths and Methods, or Match), and on a records API
// request whose API rule asks for one of them.

// AnyTokenPaths authenticate every token, whatever its scopes: discovery routes that only tell the caller who it is
// (remote/v1's whoami). They match exactly, never their sub-paths.
var AnyTokenPaths = []string{"/api/_c/remote/v1"}

func anyTokenPath(path string) bool {
	return slices.Contains(AnyTokenPaths, strings.TrimSuffix(path, "/"))
}

// allowsPath reports whether one of the scopes lets a token limited to them authenticate on this request by its address.
func (t *Tokens) allowsPath(scopes []string, e *core.RequestEvent) bool {
	return anyTokenPath(e.Request.URL.Path) || slices.ContainsFunc(t.named(scopes), func(s scopesv1.Scope) bool { return matches(s, e) })
}

// named is the app's scopes that a token's list names.
func (t *Tokens) named(scopes []string) (out []scopesv1.Scope) {
	if len(scopes) == 0 {
		return nil
	}
	for _, s := range scopesv1.List(t.app) {
		if slices.ContainsFunc(scopes, func(held string) bool { n, _ := granttypesv1.SplitScope(held); return n == s.Name }) {
			out = append(out, s)
		}
	}
	return out
}

// matches: the request is under one of the scope's paths with an allowed method, or its Match guard says yes.
func matches(s scopesv1.Scope, e *core.RequestEvent) bool {
	if methodAllowed(s, e.Request.Method) {
		for _, p := range s.Paths {
			if pathUnder(e.Request.URL.Path, p) {
				return true
			}
		}
	}
	return s.Match != nil && s.Match(e)
}

func methodAllowed(s scopesv1.Scope, m string) bool {
	if len(s.Methods) == 0 {
		return true
	}
	m = strings.ToUpper(m)
	return slices.Contains(s.Methods, m) || (m == http.MethodHead && slices.Contains(s.Methods, http.MethodGet))
}

func pathUnder(path, prefix string) bool {
	if prefix == "" {
		return false
	}
	if strings.HasSuffix(prefix, "/") {
		return strings.HasPrefix(path, prefix) || path == strings.TrimSuffix(prefix, "/")
	}
	return path == prefix || strings.HasPrefix(path, prefix+"/")
}

// Reaches reports whether a request limited to scopes could get through on method + path pattern, where a "{name}"
// segment stands for any one segment (e.g. "/api/collections/{collection}/records"). A scope's Match guard is asked
// about a stand-in request: method on the pattern with each "{name}" segment filled in, no query, body or headers.
// It's for listing (ext/mcp hides tools a connection can't use); the middleware's check on the real request is what
// enforces.
func (t *Tokens) Reaches(scopes []string, method, pattern string) bool {
	if anyTokenPath(pattern) {
		return true
	}
	for _, s := range t.named(scopes) {
		if s.Match != nil && s.Match(standIn(method, pattern)) {
			return true
		}
		if !methodAllowed(s, method) {
			continue
		}
		for _, p := range s.Paths {
			if patternUnder(pattern, p) {
				return true
			}
		}
	}
	return t.reachesByRule(scopes, method, pattern)
}

// standIn is the request Reaches asks Match guards about: method on pattern, each "{name}" segment filled with "x".
func standIn(method, pattern string) *core.RequestEvent {
	segs := strings.Split(pattern, "/")
	for i, seg := range segs {
		if strings.HasPrefix(seg, "{") && strings.HasSuffix(seg, "}") {
			segs[i] = "x"
		}
	}
	e := &core.RequestEvent{}
	e.Request = httptest.NewRequest(method, strings.Join(segs, "/"), nil)
	return e
}

// patternUnder is pathUnder for a pattern whose "{name}" segments match any segment of prefix.
func patternUnder(pattern, prefix string) bool {
	if prefix == "" {
		return false
	}
	ps := strings.Split(strings.Trim(pattern, "/"), "/")
	full := strings.Split(strings.Trim(prefix, "/"), "/")
	if len(ps) < len(full) {
		return false
	}
	for i, seg := range full {
		if ps[i] != seg && !(strings.HasPrefix(ps[i], "{") && strings.HasSuffix(ps[i], "}")) {
			return false
		}
	}
	return true
}
