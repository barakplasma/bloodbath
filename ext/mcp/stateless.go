package mcp

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	mcpv1 "pocketone.dev/ext/contracts/mcp/v1"
)

// From protocol version 2026-07-28 MCP has no handshake: each request says its version and the client's capabilities
// in params._meta, repeats some of itself in HTTP headers, and asks server/discover for what initialize used to
// answer. A request in that form is served by those rules; any other one as before
// (https://modelcontextprotocol.io/specification/2026-07-28/basic/versioning).

// VersionStateless is the first protocol version without the initialize handshake.
const VersionStateless = "2026-07-28"

// Error codes 2026-07-28 defines.
const (
	codeHeaderMismatch     = -32020
	codeUnsupportedVersion = -32022
)

const (
	metaVersion      = "io.modelcontextprotocol/protocolVersion"
	metaCapabilities = "io.modelcontextprotocol/clientCapabilities"
	metaServerInfo   = "io.modelcontextprotocol/serverInfo"
)

// listTTL is how long a client may keep a list, in milliseconds: a change in the app reaches agents within a minute.
const listTTL = 60_000

// protocol is how one request is served.
type protocol struct {
	stateless bool
	// skills: the client declared the Skills extension. Only known when stateless.
	skills bool
}

// refusal is a request that can't be served in the protocol version it names.
type refusal struct {
	code    int
	message string
	data    any
}

// handshakeVersions are the supported versions that begin with initialize, newest first.
func handshakeVersions() []string {
	return slices.DeleteFunc(slices.Clone(SupportedVersions), func(v string) bool { return v >= VersionStateless })
}

// protocolOf reads which protocol version a request is in and checks what that version requires of every request.
func protocolOf(h http.Header, msg *rpcRequest) (protocol, *refusal) {
	var params struct {
		Meta map[string]json.RawMessage `json:"_meta"`
		Name string                     `json:"name"`
		URI  string                     `json:"uri"`
	}
	_ = json.Unmarshal(msg.Params, &params) // the method checks its own params
	var inBody string
	_ = json.Unmarshal(params.Meta[metaVersion], &inBody)
	mismatch := func(format string, args ...any) (protocol, *refusal) {
		return protocol{}, &refusal{codeHeaderMismatch, "Header mismatch: " + fmt.Sprintf(format, args...), nil}
	}
	// a header sent twice: whatever reads the other one would see another request than the one served here
	for _, name := range []string{"MCP-Protocol-Version", "Mcp-Method", "Mcp-Name"} {
		if len(h.Values(name)) > 1 {
			return mismatch("%s is there more than once", name)
		}
	}
	inHeader := h.Get("MCP-Protocol-Version")

	version := inHeader
	if version == "" {
		version = inBody
	}
	if version != "" && !slices.Contains(SupportedVersions, version) {
		return protocol{}, &refusal{codeUnsupportedVersion, "Unsupported protocol version " + version + "; supported: " +
			strings.Join(SupportedVersions, ", "), map[string]any{"supported": SupportedVersions, "requested": version}}
	}
	if inHeader != "" && inBody != "" && inHeader != inBody {
		return mismatch("MCP-Protocol-Version is %q, the body says %q", inHeader, inBody)
	}
	if version < VersionStateless || msg.Method == "initialize" && inBody == "" {
		return protocol{}, nil
	}

	if inBody == "" {
		return protocol{}, &refusal{codeInvalidParams, "Invalid params: _meta needs " + metaVersion, nil}
	}
	var caps struct {
		Extensions map[string]json.RawMessage `json:"extensions"`
	}
	if raw := params.Meta[metaCapabilities]; len(raw) == 0 || raw[0] != '{' || json.Unmarshal(raw, &caps) != nil {
		return protocol{}, &refusal{codeInvalidParams, "Invalid params: _meta needs " + metaCapabilities, nil}
	}
	if inHeader == "" {
		return mismatch("MCP-Protocol-Version is missing")
	}
	if got := h.Get("Mcp-Method"); got != msg.Method {
		return mismatch("Mcp-Method is %q, the body says %q", got, msg.Method)
	}
	named := map[string]string{"tools/call": params.Name, "resources/read": params.URI}
	if want, ok := named[msg.Method]; ok {
		if got, ok := headerValue(h.Get("Mcp-Name")); !ok || got != want {
			return mismatch("Mcp-Name is %q, the body says %q", h.Get("Mcp-Name"), want)
		}
	}
	_, skills := caps.Extensions[mcpv1.SkillsExtension]
	return protocol{stateless: true, skills: skills}, nil
}

// headerValue decodes a mirrored header: `=?base64?…?=` holds what plain ASCII can't.
func headerValue(v string) (string, bool) {
	enc, ok := strings.CutPrefix(v, "=?base64?")
	if !ok {
		return v, true
	}
	if enc, ok = strings.CutSuffix(enc, "?="); !ok {
		return v, true
	}
	b, err := base64.StdEncoding.DecodeString(enc)
	return string(b), err == nil
}

// checkParamHeaders: a tool's schema can name arguments that clients repeat in Mcp-Param-* headers (x-mcp-header);
// each must say the same as the argument.
func checkParamHeaders(h http.Header, schema, args map[string]any) *refusal {
	properties, _ := schema["properties"].(map[string]any)
	for key, p := range properties {
		prop, _ := p.(map[string]any)
		if name, _ := prop["x-mcp-header"].(string); name != "" {
			values := h.Values("Mcp-Param-" + name)
			sent := len(values) > 0
			got, ok := headerValue(h.Get("Mcp-Param-" + name))
			if want := args[key]; len(values) > 1 || sent != (want != nil) || !ok || sent && !sameParam(got, want) {
				return &refusal{codeHeaderMismatch, fmt.Sprintf("Header mismatch: Mcp-Param-%s doesn't match the argument %q", name, key), nil}
			}
		}
		if sub, _ := args[key].(map[string]any); sub != nil || prop["properties"] != nil {
			if r := checkParamHeaders(h, prop, sub); r != nil {
				return r
			}
		}
	}
	return nil
}

func sameParam(header string, arg any) bool {
	switch v := arg.(type) {
	case string:
		return header == v
	case bool:
		return header == strconv.FormatBool(v)
	case float64:
		n, err := strconv.ParseFloat(header, 64)
		return err == nil && n == v
	}
	return false
}

// complete adds what 2026-07-28 wants on every result.
func (s *Server) complete(e *core.RequestEvent, p protocol, res map[string]any) map[string]any {
	if !p.stateless {
		return res
	}
	out := map[string]any{}
	for k, v := range res {
		out[k] = v
	}
	meta := map[string]any{metaServerInfo: s.serverInfo(e)}
	if own, ok := res["_meta"].(map[string]any); ok {
		for k, v := range own {
			meta[k] = v
		}
	}
	out["resultType"], out["_meta"] = "complete", meta
	return out
}

// cacheable is complete for a result clients may keep for ttlMs. It's always private: what a caller gets depends on
// its account.
func (s *Server) cacheable(e *core.RequestEvent, p protocol, res map[string]any, ttlMs int) map[string]any {
	res = s.complete(e, p, res)
	if p.stateless {
		res["ttlMs"], res["cacheScope"] = ttlMs, "private"
	}
	return res
}

// capabilities are what the server offers this caller: resources and skills when it has a skill for them.
func (s *Server) capabilities(p protocol, skills []*mcpv1.ServedSkill) map[string]any {
	caps := map[string]any{"tools": map[string]any{"listChanged": false}}
	if len(skills) > 0 {
		caps["resources"] = map[string]any{}
		if p.stateless {
			caps["extensions"] = map[string]any{mcpv1.SkillsExtension: map[string]any{"directoryRead": true}}
		}
	}
	return caps
}
