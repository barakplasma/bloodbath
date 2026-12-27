package mcp

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	apitokensv1 "pocketone.dev/ext/contracts/api-tokens/v1"
	mcpv1 "pocketone.dev/ext/contracts/mcp/v1"
	"pocketone.dev/ext/contracts/types/grant/v1"
	"pocketone.dev/ext/extkit"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// JSON-RPC error codes.
const (
	codeParse          = -32700
	codeInvalidRequest = -32600
	codeMethodNotFound = -32601
	codeInvalidParams  = -32602
	codeInternal       = -32603
)

// maxBody fits a 10 MB file as base64 plus its JSON-RPC envelope.
const maxBody = 16 << 20

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

func rawID(id any) json.RawMessage {
	switch v := id.(type) {
	case json.RawMessage:
		if len(v) > 0 {
			return v
		}
	case nil:
	default:
		if b, err := json.Marshal(v); err == nil {
			return b
		}
	}
	return json.RawMessage("null")
}

func rpcError(id any, code int, message string) map[string]any {
	return map[string]any{"jsonrpc": "2.0", "id": rawID(id), "error": map[string]any{"code": code, "message": message}}
}

func rpcResult(id any, result any) map[string]any {
	return map[string]any{"jsonrpc": "2.0", "id": rawID(id), "result": result}
}

func (s *Server) originAllowed(e *core.RequestEvent) bool {
	origin := e.Request.Header.Get("Origin")
	if origin == "" {
		return true // not a browser
	}
	if slices.Contains(s.cfg.AllowedOrigins, strings.TrimRight(origin, "/")) {
		return true
	}
	u, err := url.Parse(origin)
	if err != nil {
		return false
	}
	if strings.EqualFold(u.Host, e.Request.Host) {
		return true
	}
	if pub, err := url.Parse(s.publicOrigin(e)); err == nil && strings.EqualFold(u.Host, pub.Host) {
		return true
	}
	return false
}

func (s *Server) handlePost(e *core.RequestEvent) error {
	if !s.originAllowed(e) {
		return e.JSON(http.StatusForbidden, rpcError(nil, codeInvalidRequest, "Origin not allowed."))
	}

	grant, err := s.cfg.Auth.Authenticate(e, s.ResourceURL(e))
	if err != nil || grant == nil {
		return s.challenge(e, err)
	}

	body, err := io.ReadAll(http.MaxBytesReader(e.Response, e.Request.Body, maxBody))
	if err != nil {
		return e.JSON(http.StatusRequestEntityTooLarge, rpcError(nil, codeInvalidRequest, "Request too large."))
	}
	body = bytes.TrimSpace(body)
	if len(body) > 0 && body[0] == '[' {
		return e.JSON(http.StatusBadRequest, rpcError(nil, codeInvalidRequest, "JSON-RPC batches are not supported."))
	}
	var msg rpcRequest
	if err := json.Unmarshal(body, &msg); err != nil {
		return e.JSON(http.StatusBadRequest, rpcError(nil, codeParse, "Parse error: "+err.Error()))
	}
	if msg.JSONRPC != "2.0" {
		return e.JSON(http.StatusBadRequest, rpcError(msg.ID, codeInvalidRequest, "Invalid Request: expected a single JSON-RPC 2.0 message."))
	}
	p, bad := protocolOf(e.Request.Header, &msg)
	if bad != nil {
		return refuse(e, msg.ID, bad)
	}
	// Notifications (no id) and the client's responses (no method) need no answer.
	if msg.Method == "" || len(msg.ID) == 0 || string(msg.ID) == "null" {
		return e.NoContent(http.StatusAccepted)
	}

	return s.dispatch(e, grant, p, &msg)
}

func refuse(e *core.RequestEvent, id json.RawMessage, r *refusal) error {
	res := rpcError(id, r.code, r.message)
	if r.data != nil {
		res["error"].(map[string]any)["data"] = r.data
	}
	return e.JSON(http.StatusBadRequest, res)
}

func (s *Server) dispatch(e *core.RequestEvent, grant *Grant, p protocol, msg *rpcRequest) error {
	id := msg.ID
	unknown := func() error {
		status := http.StatusOK
		if p.stateless {
			status = http.StatusNotFound
		}
		return e.JSON(status, rpcError(id, codeMethodNotFound, "Method not found: "+msg.Method))
	}
	if ok, err := s.skillMethod(e, grant, p, msg); ok {
		return err
	}
	if handshake := msg.Method == "initialize" || msg.Method == "ping"; handshake && p.stateless ||
		msg.Method == "server/discover" && !p.stateless {
		return unknown()
	}
	switch msg.Method {
	case "server/discover":
		skills := s.skillsFor(grant)
		return e.JSON(http.StatusOK, rpcResult(id, s.cacheable(e, p, map[string]any{
			"supportedVersions": SupportedVersions,
			"capabilities":      s.capabilities(p, skills),
			"instructions":      s.instructionsFor(grant, p, skills),
		}, listTTL)))

	case "initialize":
		var in struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		_ = json.Unmarshal(msg.Params, &in)
		versions := handshakeVersions()
		version := versions[0]
		if slices.Contains(versions, in.ProtocolVersion) {
			version = in.ProtocolVersion
		}
		skills := s.skillsFor(grant)
		return e.JSON(http.StatusOK, rpcResult(id, map[string]any{
			"protocolVersion": version,
			"capabilities":    s.capabilities(p, skills),
			"serverInfo":      s.serverInfo(e),
			"instructions":    s.instructionsFor(grant, p, skills),
		}))

	case "ping":
		return e.JSON(http.StatusOK, rpcResult(id, map[string]any{}))

	case "tools/list":
		list := []map[string]any{}
		for _, t := range s.Tools() {
			if !roleSees(grant, t.SuperuserOnly, t.Roles) {
				continue
			}
			if !s.reaches(grant, t) {
				continue
			}
			list = append(list, toolDef(t))
		}
		held, err := extkit.GrantsOf(e.Request.Context(), s.app, grantAuth(grant))
		if err != nil {
			return e.JSON(http.StatusOK, rpcError(id, codeInternal, err.Error()))
		}
		for _, t := range s.contractTools() {
			if !lists(grant, held, t) {
				continue
			}
			list = append(list, contractToolDef(t))
		}
		if skills := s.skillsFor(grant); len(skills) > 0 && !p.skills {
			list = append([]map[string]any{readSkillTool(skills)}, list...)
		}
		return e.JSON(http.StatusOK, rpcResult(id, s.cacheable(e, p, map[string]any{"tools": list}, listTTL)))

	case "tools/call":
		var in struct {
			Name      string         `json:"name"`
			Arguments map[string]any `json:"arguments"`
		}
		if err := json.Unmarshal(msg.Params, &in); err != nil {
			return e.JSON(http.StatusOK, rpcError(id, codeInvalidParams, "Invalid params: "+err.Error()))
		}
		if in.Arguments == nil {
			in.Arguments = map[string]any{}
		}
		// call answers with run's result, once the headers say the same as the arguments
		call := func(schema map[string]any, run func() map[string]any) error {
			if p.stateless {
				if bad := checkParamHeaders(e.Request.Header, schema, in.Arguments); bad != nil {
					return refuse(e, id, bad)
				}
			}
			return e.JSON(http.StatusOK, rpcResult(id, s.complete(e, p, run())))
		}
		if in.Name == ReadSkillTool {
			if skills := s.skillsFor(grant); len(skills) > 0 {
				return call(nil, func() map[string]any { return s.runReadSkill(skills, in.Arguments) })
			}
		}
		if t := s.tool(in.Name); t != nil {
			c := &Call{App: s.app, Event: e, Grant: grant, Tool: t, Args: in.Arguments, s: s}
			return call(t.InputSchema, func() map[string]any { return s.run(c) })
		}
		if t, ok := s.contractTool(in.Name); ok {
			return call(t.InputSchema, func() map[string]any { return s.runContractTool(e, grant, t, in.Arguments) })
		}
		return e.JSON(http.StatusOK, rpcError(id, codeInvalidParams, "Unknown tool: "+in.Name))

	default:
		return unknown()
	}
}

func (s *Server) serverInfo(e *core.RequestEvent) map[string]any {
	meta := s.app.Settings().Meta
	title := meta.AppName
	if title == "" {
		title = "PocketBase"
	}
	name := s.cfg.Name
	if name == "" {
		name = slug(meta.AppName)
	}
	info := map[string]any{"name": name, "title": title, "version": s.cfg.Version, "websiteUrl": s.publicOrigin(e)}
	if s.cfg.Description != "" {
		info["description"] = s.cfg.Description
	}
	if len(s.cfg.Icons) > 0 {
		info["icons"] = s.cfg.Icons
	}
	return info
}

func slug(v string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(v) {
		switch {
		case r >= 'a' && r <= 'z' || r >= '0' && r <= '9':
			b.WriteRune(r)
			dash = false
		case !dash && b.Len() > 0:
			b.WriteByte('-')
			dash = true
		}
	}
	if out := strings.Trim(b.String(), "-"); out != "" {
		return out
	}
	return "pocketbase"
}

var noArgs = map[string]any{"type": "object", "properties": map[string]any{}, "additionalProperties": false}

func toolDef(t *Endpoint) map[string]any {
	def := map[string]any{"name": t.Name, "description": t.Description}
	if t.InputSchema != nil {
		def["inputSchema"] = t.InputSchema
	} else {
		def["inputSchema"] = noArgs
	}
	if t.Title != "" {
		def["title"] = t.Title
	}
	if t.OutputSchema != nil {
		def["outputSchema"] = t.OutputSchema
	}
	if t.Annotations != nil {
		def["annotations"] = t.Annotations
	}
	return def
}

// contractToolDef is an mcp/v1 tool as tools/list describes it.
func contractToolDef(t mcpv1.Tool) map[string]any {
	def := map[string]any{"name": t.Name, "description": t.Description, "inputSchema": noArgs}
	if t.InputSchema != nil {
		def["inputSchema"] = t.InputSchema
	}
	if t.Title != "" {
		def["title"] = t.Title
	}
	switch {
	case t.ReadOnly:
		def["annotations"] = Read
	case t.Destructive:
		def["annotations"] = Destroy
	default:
		def["annotations"] = Write
	}
	return def
}

// lists: tools/list shows an mcp/v1 tool. A contract operation's tool when it's public or the caller's grants (the
// app's policy, narrowed by the connection's scopes) hold its scope; an extension's tool by its roles and scope.
func lists(g *Grant, held extkit.Grants, t mcpv1.Tool) bool {
	if t.Contract == "" {
		return roleSees(g, t.SuperuserOnly, t.Roles) && scopeAllows(g, t.Scope, t.ReadOnly)
	}
	if t.Public {
		return true
	}
	ok, _ := held.Allows(t.Scope, t.ReadOnly)
	return ok
}

// scopeAllows: a connection limited to scopes sees an extension's tool only when it holds the tool's scope, or for a
// read-only tool the scope's read half.
func scopeAllows(g *Grant, scope string, readOnly bool) bool {
	if g == nil || len(g.Scopes) == 0 || scope == "" {
		return true
	}
	return granttypesv1.HoldsScope(g.Scopes, scope) || readOnly && granttypesv1.HoldsScope(g.Scopes, scope+extkit.ReadSuffix)
}

// grantAuth is who an MCP connection acts as, the way contracts see a caller.
func grantAuth(g *Grant) extkit.Auth {
	a := extkit.Auth{Via: "mcp"}
	if g == nil || g.Auth == nil {
		return a
	}
	a.Kind, a.ID = "record", g.Auth.Id
	a.Collection, a.RecordID, a.Email = g.Auth.Collection().Name, g.Auth.Id, g.Auth.Email()
	if g.Auth.IsSuperuser() {
		a.Kind = "superuser"
	}
	if len(g.Scopes) > 0 {
		a.Scopes = g.Scopes
	}
	return a
}

// runContractTool calls an mcp/v1 tool: a contract operation (scope check and hooks included) or an extension's tool.
func (s *Server) runContractTool(e *core.RequestEvent, g *Grant, t mcpv1.Tool, args map[string]any) (result map[string]any) {
	defer func() {
		if r := recover(); r != nil {
			result = errorResult(fmt.Errorf("%v", r))
		}
	}()
	if err := checkArgs(t.InputSchema, args); err != nil {
		return errorResult(err)
	}
	raw, err := json.Marshal(args)
	if err != nil {
		return errorResult(err)
	}
	v, err := t.Call(e.Request.Context(), grantAuth(g), raw)
	if err != nil {
		return errorResult(err)
	}
	return toolResult(v)
}

// reaches: the tool can work on this connection. A scoped connection doesn't list tools none of its scopes reaches
// (method + path, "{name}" segments matching anything); the check on each real request is what enforces.
func (s *Server) reaches(g *Grant, t *Endpoint) bool {
	if g == nil || len(g.Scopes) == 0 || t.Path == "" {
		return true
	}
	tk, ok := apitokensv1.Contract.Of(s.app)
	if !ok {
		return true
	}
	method := t.Method
	if method == "" {
		method = http.MethodGet
	}
	return tk.Reaches(g.Scopes, method, t.Path)
}

// role is the caller's role: every auth collection is a role of the same name ("" for no record).
func role(g *Grant) string {
	if g == nil || g.Auth == nil {
		return ""
	}
	return g.Auth.Collection().Name
}

// roleSees: tools/list shows a tool marked SuperuserOnly or with Roles only to callers holding one of those roles.
func roleSees(g *Grant, superuserOnly bool, roles []string) bool {
	r := role(g)
	if superuserOnly && r != core.CollectionNameSuperusers {
		return false
	}
	return len(roles) == 0 || (r != "" && slices.Contains(roles, r))
}

// skillsPointer tells a superuser's agent where the Agent Skills for writing PocketOne code are: the tools here work on a
// running app, and don't teach that.
const skillsPointer = "To write this app's code (pb_hooks, pb_pages, pb_migrations, pocketone.yaml), use the PocketOne " +
	"Agent Skills. If you don't have them, tell the user how to install them: https://pocketone.dev/docs/agents"

// instructionsFor adds where the Agent Skills are for a superuser (not when Config.Instructions says what the server is
// for), the caller's skills when the client didn't declare the Skills extension, which role the caller has when tools
// for other roles aren't listed, and, for a scoped connection, which scopes it's limited to.
func (s *Server) instructionsFor(g *Grant, p protocol, skills []*mcpv1.ServedSkill) string {
	text := s.instructionsText()
	if len(skills) > 0 && !p.skills {
		text += "\n\n" + skillsText(skills)
	}
	if role(g) == core.CollectionNameSuperusers && strings.TrimSpace(s.cfg.Instructions) == "" {
		text += "\n\n" + skillsPointer
	}
	if r := role(g); r != "" && s.hidesByRole(g) {
		text += "\n\nYou're signed in with a " + r + " account. Tools for other kinds of account aren't listed."
	}
	if g == nil || len(g.Scopes) == 0 {
		return text
	}
	return text + "\n\nThis connection is limited to these scopes: " + strings.Join(g.Scopes, ", ") + ". Tools " +
		"outside them aren't listed, and requests they don't allow are refused; the user can reconnect with more access."
}

// hidesByRole: some tool isn't listed for g because of its role.
func (s *Server) hidesByRole(g *Grant) bool {
	for _, t := range s.Tools() {
		if !roleSees(g, t.SuperuserOnly, t.Roles) {
			return true
		}
	}
	for _, t := range s.contractTools() {
		if t.Contract == "" && !roleSees(g, t.SuperuserOnly, t.Roles) {
			return true
		}
	}
	return false
}
