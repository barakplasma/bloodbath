package mcp

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	mcpv1 "pocketone.dev/ext/contracts/mcp/v1"
	scopesv1 "pocketone.dev/ext/contracts/scopes/v1"
	"pocketone.dev/ext/extkit/js"
)

const blogSkill = "---\nname: blog\ndescription: Post to the blog.\nlicense: MIT\n---\n\n# Blog\n\nSee references/fields.md.\n"

// writeSkill makes a skill's folder and returns its path.
func writeSkill(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for p, text := range files {
		f := filepath.Join(dir, filepath.FromSlash(p))
		_ = os.MkdirAll(filepath.Dir(f), 0o755)
		if err := os.WriteFile(f, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// skillsApp has a skill for everyone (a folder) and one for superusers (a body).
func skillsApp(t *testing.T) *harness {
	return newHarness(t, Config{Name: "acme", Version: "1"}, func(s *Server) {
		for _, sk := range []mcpv1.Skill{
			{Path: writeSkill(t, map[string]string{"SKILL.md": blogSkill, "references/fields.md": "# Fields\n",
				"references/deep/more.md": "More.\n", "logo.png": "\x89PNG\xff", ".env": "KEY=1"})},
			{Name: "back-office", Description: "Close the\nmonth.", Body: "# Secret steps\n", Roles: []string{"_superusers"}},
		} {
			if err := mcpv1.AddSkill(s.App(), sk); err != nil {
				t.Fatal(err)
			}
		}
	})
}

// modern posts a request the way a 2026-07-28 client does. headers override what it sends ("" drops one).
func (h *harness) modern(token, method string, params, caps map[string]any, headers ...string) resp {
	h.t.Helper()
	if params == nil {
		params = map[string]any{}
	}
	if caps == nil {
		caps = map[string]any{}
	}
	params["_meta"] = map[string]any{metaVersion: VersionStateless, metaCapabilities: caps}
	b, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": method, "params": params})
	all := []string{"MCP-Protocol-Version", VersionStateless, "Mcp-Method", method}
	if method == "tools/call" {
		all = append(all, "Mcp-Name", params["name"].(string))
	}
	if method == "resources/read" {
		all = append(all, "Mcp-Name", params["uri"].(string))
	}
	return h.do(http.MethodPost, "/mcp", token, string(b), append(all, headers...)...)
}

var withSkills = map[string]any{"extensions": map[string]any{mcpv1.SkillsExtension: map[string]any{}}}

func result(t *testing.T, r resp) map[string]any {
	t.Helper()
	res, ok := r.body["result"].(map[string]any)
	if !ok || r.code != http.StatusOK {
		t.Fatalf("no result: %d %s", r.code, r.raw)
	}
	return res
}

func wantError(t *testing.T, r resp, status, code int) {
	t.Helper()
	e, _ := r.body["error"].(map[string]any)
	if r.code != status || e["code"] != float64(code) || r.body["id"] != float64(1) {
		t.Errorf("want HTTP %d and error %d, got %d %s", status, code, r.code, r.raw)
	}
}

// uris are the uri of each item of a list.
func uris(list any) string {
	var out []string
	for _, v := range list.([]any) {
		out = append(out, v.(map[string]any)["uri"].(string))
	}
	return strings.Join(out, " ")
}

func TestStatelessProtocol(t *testing.T) {
	h := newHarness(t, Config{Name: "acme", Version: "1"}, notesApp)
	tok := h.superuser()

	res := result(t, h.modern(tok, "server/discover", nil, nil))
	versions, _ := res["supportedVersions"].([]any)
	if len(versions) != len(SupportedVersions) || versions[0] != VersionStateless || res["resultType"] != "complete" ||
		res["cacheScope"] != "private" || res["ttlMs"] == nil || res["instructions"] == "" {
		t.Fatalf("discover: %v", res)
	}
	if info, _ := res["_meta"].(map[string]any)[metaServerInfo].(map[string]any); info["name"] != "acme" {
		t.Fatalf("serverInfo: %v", res["_meta"])
	}
	caps := res["capabilities"].(map[string]any)
	if caps["tools"] == nil || caps["resources"] != nil || caps["extensions"] != nil {
		t.Fatalf("an app without skills: %v", caps)
	}

	res = result(t, h.modern(tok, "tools/list", nil, nil))
	if res["resultType"] != "complete" || res["ttlMs"] == nil || len(res["tools"].([]any)) == 0 {
		t.Fatalf("tools/list: %v", res)
	}
	res = result(t, h.modern(tok, "tools/call", map[string]any{"name": "notes_archive_note", "arguments": map[string]any{"id": "a"}}, nil))
	if res["resultType"] != "complete" || res["ttlMs"] != nil || res["structuredContent"].(map[string]any)["archived"] != "a" {
		t.Fatalf("tools/call: %v", res)
	}
	encoded := "=?base64?" + base64.StdEncoding.EncodeToString([]byte("pb_check_health")) + "?="
	result(t, h.modern(tok, "tools/call", map[string]any{"name": "pb_check_health"}, nil, "Mcp-Name", encoded))

	// methods this version doesn't have, and an unknown one
	for _, m := range []string{"initialize", "ping", "subscriptions/listen", "nope"} {
		wantError(t, h.modern(tok, m, nil, nil), http.StatusNotFound, codeMethodNotFound)
	}
	// headers that don't say what the body says
	call := map[string]any{"name": "pb_check_health"}
	for _, hdr := range [][]string{
		{"Mcp-Method", "tools/list"}, {"Mcp-Method", ""}, {"Mcp-Name", "pb_run_sql"}, {"Mcp-Name", ""},
		{"Mcp-Name", "=?base64?%?="}, {"MCP-Protocol-Version", "2025-11-25"}, {"MCP-Protocol-Version", ""},
	} {
		wantError(t, h.modern(tok, "tools/call", call, nil, hdr...), http.StatusBadRequest, codeHeaderMismatch)
	}
	// a version nobody speaks
	r := h.modern(tok, "tools/list", nil, nil, "MCP-Protocol-Version", "2099-01-01")
	wantError(t, r, http.StatusBadRequest, codeUnsupportedVersion)
	data, _ := r.body["error"].(map[string]any)["data"].(map[string]any)
	if data["requested"] != "2099-01-01" || len(data["supported"].([]any)) != len(SupportedVersions) {
		t.Fatalf("unsupported version: %s", r.raw)
	}
	// _meta without its required fields
	for _, params := range []string{`{}`, `{"_meta":{"` + metaVersion + `":"2026-07-28"}}`,
		`{"_meta":{"` + metaVersion + `":"2026-07-28","` + metaCapabilities + `":null}}`} {
		r := h.do(http.MethodPost, "/mcp", tok, `{"jsonrpc":"2.0","id":1,"method":"tools/list","params":`+params+`}`,
			"MCP-Protocol-Version", VersionStateless, "Mcp-Method", "tools/list")
		wantError(t, r, http.StatusBadRequest, codeInvalidParams)
	}

	// a client that opens with initialize gets a version that has it
	res = result(t, h.rpc(tok, "initialize", map[string]any{"protocolVersion": VersionStateless}))
	if res["protocolVersion"] != "2025-11-25" || res["resultType"] != nil {
		t.Fatalf("initialize: %v", res)
	}
	if r := h.rpc(tok, "server/discover", nil); r.code != http.StatusOK || r.body["error"] == nil {
		t.Fatalf("server/discover before 2026-07-28: %s", r.raw)
	}
}

// A header sent twice is refused, whichever of the two says what the body says.
func TestRepeatedHeaders(t *testing.T) {
	h := newHarness(t, Config{}, func(s *Server) {
		s.MustAddEndpoint(Endpoint{Name: "app_get_thing", Description: "x", Method: "GET", Path: "/api/health", InputSchema: map[string]any{
			"type": "object", "properties": map[string]any{"region": map[string]any{"type": "string", "x-mcp-header": "Region"}}}})
	})
	tok := h.superuser()
	post := func(body string, headers http.Header) resp {
		req := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(body))
		req.Header = headers.Clone()
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+tok)
		rec := httptest.NewRecorder()
		h.handler.ServeHTTP(rec, req)
		r := resp{code: rec.Code, raw: rec.Body.String()}
		_ = json.Unmarshal(rec.Body.Bytes(), &r.body)
		return r
	}
	body := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"app_get_thing","arguments":{"region":"eu"},"_meta":{"` +
		metaVersion + `":"2026-07-28","` + metaCapabilities + `":{}}}}`
	good := http.Header{}
	for k, v := range map[string]string{"MCP-Protocol-Version": VersionStateless, "Mcp-Method": "tools/call", "Mcp-Name": "app_get_thing", "Mcp-Param-Region": "eu"} {
		good.Set(k, v)
	}
	result(t, post(body, good))
	for name, other := range map[string]string{"MCP-Protocol-Version": "2025-11-25", "Mcp-Method": "tools/list", "Mcp-Name": "pb_run_sql", "Mcp-Param-Region": "us"} {
		for _, second := range []string{other, good.Get(name)} {
			twice := good.Clone()
			twice.Add(name, second)
			wantError(t, post(body, twice), http.StatusBadRequest, codeHeaderMismatch)
		}
	}
	// the version header on a request that begins with initialize
	old := http.Header{}
	old.Set("MCP-Protocol-Version", "2025-11-25")
	old.Add("MCP-Protocol-Version", "2025-06-18")
	wantError(t, post(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`, old), http.StatusBadRequest, codeHeaderMismatch)
}

func TestParamHeaders(t *testing.T) {
	prop := func(typ, header string) map[string]any { return map[string]any{"type": typ, "x-mcp-header": header} }
	h := newHarness(t, Config{}, func(s *Server) {
		s.MustAddEndpoint(Endpoint{Name: "app_get_thing", Description: "x", Method: "GET", Path: "/api/health",
			InputSchema: map[string]any{"type": "object", "properties": map[string]any{"region": prop("string", "Region"),
				"in": map[string]any{"type": "object", "properties": map[string]any{"n": prop("integer", "N"), "ok": prop("boolean", "Ok")}}}}})
	})
	tok := h.superuser()
	call := func(args map[string]any, headers ...string) resp {
		return h.modern(tok, "tools/call", map[string]any{"name": "app_get_thing", "arguments": args}, nil, headers...)
	}
	args := map[string]any{"region": "köln", "in": map[string]any{"n": 42, "ok": true}}
	region := "=?base64?" + base64.StdEncoding.EncodeToString([]byte("köln")) + "?="
	result(t, call(args, "Mcp-Param-Region", region, "Mcp-Param-N", "42.0", "Mcp-Param-Ok", "true"))
	result(t, call(map[string]any{}))
	wantError(t, call(args, "Mcp-Param-Region", "bonn", "Mcp-Param-N", "42", "Mcp-Param-Ok", "true"), 400, codeHeaderMismatch)
	wantError(t, call(args, "Mcp-Param-Region", region, "Mcp-Param-N", "42"), 400, codeHeaderMismatch)
	wantError(t, call(map[string]any{}, "Mcp-Param-Region", "bonn"), 400, codeHeaderMismatch)
	wantError(t, call(map[string]any{}, "Mcp-Param-N", "1"), 400, codeHeaderMismatch)
}

// The Skills extension's own messages.
func TestSkillsExtension(t *testing.T) {
	h := skillsApp(t)
	user := h.token("users", "test@example.com")

	caps := result(t, h.modern(user, "server/discover", nil, withSkills))["capabilities"].(map[string]any)
	ext, _ := caps["extensions"].(map[string]any)[mcpv1.SkillsExtension].(map[string]any)
	if caps["resources"] == nil || ext["directoryRead"] != true {
		t.Fatalf("capabilities: %v", caps)
	}

	res := result(t, h.modern(user, "skills/list", nil, withSkills))
	if uris(res["skills"]) != "skill://blog/SKILL.md" || res["resultType"] != "complete" || res["ttlMs"] == nil || res["cacheScope"] != "private" {
		t.Fatalf("skills/list: %v", res)
	}
	entry := res["skills"].([]any)[0].(map[string]any)
	fm := entry["frontmatter"].(map[string]any)
	if fm["name"] != "blog" || fm["description"] != "Post to the blog." || fm["license"] != "MIT" || len(fm) != 3 {
		t.Fatalf("frontmatter: %v", fm)
	}
	if got := uris(entry["resources"]); got != "skill://blog/SKILL.md skill://blog/logo.png skill://blog/references/deep/more.md skill://blog/references/fields.md" {
		t.Fatalf("resources: %s", got)
	}
	// every file reads back as the manifest says
	for _, v := range entry["resources"].([]any) {
		f := v.(map[string]any)
		res := result(t, h.modern(user, "resources/read", map[string]any{"uri": f["uri"]}, withSkills))
		c := res["contents"].([]any)[0].(map[string]any)
		text, _ := c["text"].(string)
		data := []byte(text)
		if blob, ok := c["blob"].(string); ok {
			data, _ = base64.StdEncoding.DecodeString(blob)
		}
		sum := sha256.Sum256(data)
		if c["uri"] != f["uri"] || f["digest"] != "sha256:"+hex.EncodeToString(sum[:]) || f["size"] != float64(len(data)) ||
			res["ttlMs"] != float64(0) || res["cacheScope"] != "private" {
			t.Errorf("read %v: %v", f["uri"], res)
		}
	}

	got := result(t, h.modern(user, "skills/get", map[string]any{"uri": "skill://blog/SKILL.md"}, withSkills))
	a, _ := json.Marshal(entry)
	if b, _ := json.Marshal(got["skill"]); string(a) != string(b) || got["ttlMs"] == nil {
		t.Fatalf("skills/get differs from the listing: %s", b)
	}

	dir := func(uri string) map[string]any {
		return result(t, h.modern(user, "resources/directory/read", map[string]any{"uri": uri}, withSkills))
	}
	if got := uris(dir("skill://blog")["resources"]); got != "skill://blog/SKILL.md skill://blog/logo.png skill://blog/references" {
		t.Fatalf("root folder: %s", got)
	}
	list := dir("skill://blog/references")["resources"].([]any)
	if uris(list) != "skill://blog/references/deep skill://blog/references/fields.md" || list[0].(map[string]any)["mimeType"] != dirType {
		t.Fatalf("folder: %v", list)
	}

	for _, bad := range [][2]string{
		{"skills/get", "skill://nope/SKILL.md"}, {"skills/get", "skill://blog"}, {"skills/get", "skill://blog/references/fields.md"}, {"skills/get", ""},
		{"resources/directory/read", "skill://blog/SKILL.md"}, {"resources/directory/read", "skill://blog/"},
		{"resources/directory/read", "skill://blog/refer"}, {"resources/directory/read", "skill://blog/.."}, {"resources/directory/read", "/"},
	} {
		wantError(t, h.modern(user, bad[0], map[string]any{"uri": bad[1]}, withSkills), 200, codeInvalidParams)
	}
	wantError(t, h.modern(user, "skills/list", map[string]any{"cursor": "x"}, withSkills), 200, codeInvalidParams)
}

// Neither a file outside the folder nor a hidden one can be read, by any method.
func TestSkillTraversal(t *testing.T) {
	h := skillsApp(t)
	user := h.token("users", "test@example.com")
	for _, file := range []string{"../../../../../../etc/hosts", "%2e%2e/%2e%2e/%2e%2e/etc/hosts", "..%2F..%2Fetc%2Fhosts", "/etc/hosts",
		"references/../../../etc/hosts", ".env", "%2Eenv", "references/../.env", "..", "", "references"} {
		uri := "skill://blog/" + file
		wantError(t, h.modern(user, "resources/read", map[string]any{"uri": uri}, nil), 200, codeInvalidParams)
		wantError(t, h.rpc(user, "resources/read", map[string]any{"uri": uri}), 200, codeResourceNotFound)
		if file != "" {
			if res := h.call(user, ReadSkillTool, map[string]any{"skill": "blog", "file": file}); res["isError"] != true {
				t.Errorf("%s read %q: %v", ReadSkillTool, file, res)
			}
		}
	}
	for _, uri := range []string{"file:///etc/hosts", "/etc/hosts", "skill://../etc/hosts", "skill://./SKILL.md", "SKILL.md"} {
		wantError(t, h.modern(user, "resources/read", map[string]any{"uri": uri}, nil), 200, codeInvalidParams)
	}
}

// A client that didn't declare the extension is told about the skills on connect and gets the tool.
func TestSkillsWithoutExtension(t *testing.T) {
	h := skillsApp(t)
	user := h.token("users", "test@example.com")
	const line = "\n- blog: Post to the blog."

	res := result(t, h.rpc(user, "initialize", map[string]any{"protocolVersion": "2025-06-18"}))
	if text := res["instructions"].(string); !strings.Contains(text, line) || !strings.Contains(text, ReadSkillTool) {
		t.Fatalf("instructions: %s", text)
	}
	caps := res["capabilities"].(map[string]any)
	if caps["resources"] == nil || caps["extensions"] != nil {
		t.Fatalf("capabilities: %v", caps)
	}
	if got := uris(result(t, h.rpc(user, "resources/list", nil))["resources"]); !strings.HasPrefix(got, "skill://blog/SKILL.md ") {
		t.Fatalf("resources/list: %s", got)
	}
	if list := result(t, h.rpc(user, "resources/templates/list", nil))["resourceTemplates"].([]any); len(list) != 0 {
		t.Fatalf("templates: %v", list)
	}
	read := result(t, h.rpc(user, "resources/read", map[string]any{"uri": "skill://blog/SKILL.md"}))
	if read["contents"].([]any)[0].(map[string]any)["text"] != blogSkill || read["resultType"] != nil || read["ttlMs"] != nil {
		t.Fatalf("resources/read: %v", read)
	}
	if r := h.rpc(user, "skills/list", nil); r.body["error"].(map[string]any)["code"] != float64(codeMethodNotFound) {
		t.Fatalf("skills/list before 2026-07-28: %s", r.raw)
	}

	// the tool: always for older versions, else unless the client declared the extension
	if names := toolNames(h.rpc(user, "tools/list", nil)); names[0] != ReadSkillTool {
		t.Fatalf("older client: %v", names)
	}
	if names := toolNames(h.modern(user, "tools/list", nil, nil)); names[0] != ReadSkillTool {
		t.Fatalf("newer client without the extension: %v", names)
	}
	if names := toolNames(h.modern(user, "tools/list", nil, withSkills)); contains(names, ReadSkillTool) {
		t.Fatal("the tool is offered to a client with the extension")
	}
	if text := result(t, h.modern(user, "server/discover", nil, nil))["instructions"].(string); !strings.Contains(text, line) {
		t.Fatalf("newer client without the extension: %s", text)
	}
	if text := result(t, h.modern(user, "server/discover", nil, withSkills))["instructions"].(string); strings.Contains(text, line) {
		t.Fatalf("a client with the extension is told twice: %s", text)
	}

	if got := textOf(h.call(user, ReadSkillTool, nil)); !strings.Contains(got, line) || strings.Contains(got, "back-office") {
		t.Fatalf("list: %s", got)
	}
	got := textOf(h.call(user, ReadSkillTool, map[string]any{"skill": "blog"}))
	if !strings.HasPrefix(got, blogSkill) || !strings.Contains(got, "- references/fields.md") {
		t.Fatalf("SKILL.md: %s", got)
	}
	if got := textOf(h.call(user, ReadSkillTool, map[string]any{"skill": "blog", "file": "./references/fields.md"})); got != "# Fields\n" {
		t.Fatalf("file: %q", got)
	}
	img := h.call(user, ReadSkillTool, map[string]any{"skill": "blog", "file": "logo.png"})["content"].([]any)[0].(map[string]any)
	if img["type"] != "image" || img["mimeType"] != "image/png" {
		t.Fatalf("image: %v", img)
	}
}

// A skill for a role doesn't exist for anyone else, whichever way they ask.
func TestSkillRoles(t *testing.T) {
	h := skillsApp(t)
	su, user := h.superuser(), h.token("users", "test@example.com")
	const uri = "skill://back-office/SKILL.md"

	if got := uris(result(t, h.modern(su, "skills/list", nil, withSkills))["skills"]); got != uri+" skill://blog/SKILL.md" {
		t.Fatalf("superuser: %s", got)
	}
	init := result(t, h.rpc(su, "initialize", nil))["instructions"].(string)
	if !strings.Contains(init, "\n- back-office: Close the month.\n") || !strings.Contains(init, skillsPointer) {
		t.Fatalf("superuser's instructions: %s", init)
	}
	if got := textOf(h.call(su, ReadSkillTool, map[string]any{"skill": "back-office"})); !strings.Contains(got, "# Secret steps") {
		t.Fatalf("superuser reads: %s", got)
	}

	// the parsed answer as text: keys come in any order on the wire
	answer := func(r resp) string {
		b, _ := json.Marshal(r.body)
		return strings.ReplaceAll(string(b), "back-office", "nope")
	}
	unknown := answer(h.modern(user, "skills/get", map[string]any{"uri": "skill://nope/SKILL.md"}, withSkills))
	for _, r := range []resp{
		h.rpc(user, "initialize", nil), h.modern(user, "server/discover", nil, nil), h.modern(user, "server/discover", nil, withSkills),
		h.rpc(user, "tools/list", nil), h.modern(user, "tools/list", nil, nil),
		h.rpc(user, "resources/list", nil), h.modern(user, "resources/list", nil, nil), h.modern(user, "skills/list", nil, withSkills),
		h.rpc(user, "tools/call", map[string]any{"name": ReadSkillTool}),
	} {
		if strings.Contains(r.raw, "back-office") || strings.Contains(r.raw, "Secret") || r.code != 200 {
			t.Errorf("a user is told of it: %d %s", r.code, r.raw)
		}
	}
	for _, m := range []string{"skills/get", "resources/read"} {
		r := h.modern(user, m, map[string]any{"uri": uri}, withSkills)
		wantError(t, r, 200, codeInvalidParams)
		if m == "skills/get" && answer(r) != unknown {
			t.Errorf("the answer differs from an unknown skill's: %s", r.raw)
		}
	}
	wantError(t, h.modern(user, "resources/directory/read", map[string]any{"uri": "skill://back-office"}, withSkills), 200, codeInvalidParams)
	wantError(t, h.rpc(user, "resources/read", map[string]any{"uri": uri}), 200, codeResourceNotFound)
	if res := h.call(user, ReadSkillTool, map[string]any{"skill": "back-office"}); res["isError"] != true || strings.Contains(textOf(res), "Secret") {
		t.Errorf("a user reads it: %v", res)
	}
	if r := h.rpc("", "resources/read", map[string]any{"uri": "skill://blog/SKILL.md"}); r.code != http.StatusUnauthorized {
		t.Errorf("without sign-in: %d", r.code)
	}

	// with only the superusers' skill, a user has no skills at all
	h = newHarness(t, Config{}, func(s *Server) {
		if err := mcpv1.AddSkill(s.App(), mcpv1.Skill{Name: "back-office", Description: "x", Body: "x", Roles: []string{"_superusers"}}); err != nil {
			t.Fatal(err)
		}
	})
	user = h.token("users", "test@example.com")
	if caps := result(t, h.rpc(user, "initialize", nil))["capabilities"].(map[string]any); caps["resources"] != nil {
		t.Errorf("capabilities: %v", caps)
	}
	if contains(toolNames(h.rpc(user, "tools/list", nil)), ReadSkillTool) {
		t.Error("the tool is offered without skills")
	}
	wantError(t, h.rpc(user, "tools/call", map[string]any{"name": ReadSkillTool}), 200, codeInvalidParams)
	if text := section(t, h, "https"); strings.Contains(text, "back-office") || strings.Contains(text, "Skills,") {
		t.Errorf("/llms.txt: %s", text)
	}
}

// A connection limited to scopes gets the skills its account gets.
func TestSkillsOnScopedConnection(t *testing.T) {
	o := newOAuthEnv(t)
	declare(t, o.app, scopesv1.Scope{Name: "notes:read", Description: "Read notes", Paths: []string{"/api/collections/notes/records"}, Methods: []string{"GET"}})
	for _, sk := range []mcpv1.Skill{{Body: blogSkill}, {Name: "mine", Description: "x", Body: "x", Roles: []string{"users"}}} {
		if err := mcpv1.AddSkill(o.app, sk); err != nil {
			t.Fatal(err)
		}
	}
	access := o.connect("notes:read offline_access")["access_token"].(string)
	_, list := o.mcp(access, "tools/list", nil)
	if names := toolsOf(list); !contains(names, ReadSkillTool) || contains(names, "pb_list_collections") {
		t.Fatalf("tools: %v", names)
	}
	_, m := o.mcp(access, "tools/call", map[string]any{"name": ReadSkillTool, "arguments": map[string]any{}})
	if text := textOf(m["result"].(map[string]any)); !strings.Contains(text, "- blog:") || strings.Contains(text, "mine") {
		t.Fatalf("skills: %s", text)
	}
}

func TestSkillsInLLMsTxt(t *testing.T) {
	text := section(t, skillsApp(t), "https")
	if !strings.Contains(text, "\n  - blog: Post to the blog.\n") || strings.Contains(text, "back-office") {
		t.Fatalf("section: %s", text)
	}
}

func TestAddSkillFromJS(t *testing.T) {
	h := newHarness(t, Config{})
	dir := writeSkill(t, map[string]string{"SKILL.md": blogSkill, "a.md": "one"})
	vm := jsVM(t, func(rt js.Runtime) {
		BindJS(h.app, rt)
		_ = rt.Set("__hooks", filepath.Dir(dir))
	})
	run := func(code string) error { _, err := vm.RunString(code); return err }
	if err := run("$mcp.addSkill({ path: `${__hooks}/" + filepath.Base(dir) + "` });" +
		`$mcp.addSkill({ name: 'office', description: 'For staff.', body: '# Office', roles: ['_superusers'], path: undefined })`); err != nil {
		t.Fatal(err)
	}
	user := h.token("users", "test@example.com")
	read := func() string {
		return textOf(h.call(user, ReadSkillTool, map[string]any{"skill": "blog", "file": "a.md"}))
	}
	if got := read(); got != "one" {
		t.Fatalf("a.md: %q", got)
	}
	if err := os.WriteFile(filepath.Join(dir, "a.md"), []byte("two!"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := read(); got != "two!" {
		t.Fatalf("a.md after a change: %q", got)
	}
	// the hooks run again: the same name replaces the skill
	if err := run(`$mcp.addSkill({ name: 'blog', description: 'Post.', body: 'New.' })`); err != nil {
		t.Fatal(err)
	}
	if got := textOf(h.call(user, ReadSkillTool, map[string]any{"skill": "blog"})); !strings.HasSuffix(got, "---\nNew.") {
		t.Fatalf("replaced: %q", got)
	}

	for code, want := range map[string]string{
		`$mcp.addSkill()`: "must be an object",
		`$mcp.addSkill({ name: 'x', description: 'x', body: 'x', role: ['staff'] })`:  `unknown option "role"`,
		`$mcp.addSkill({ name: 'x', description: 'x', body: 'x', roles: 'staff' })`:   "roles: must be a list of strings",
		`$mcp.addSkill({ name: 'x', description: 'x', body: 'x', roles: undefined })`: "roles: it's empty",
		`$mcp.addSkill({ name: 'x', description: 'x', body: 'x', roles: null })`:      "roles: it's empty",
		`$mcp.addSkill({ name: 'x', description: 'x', body: 'x', roles: [] })`:        "roles: it's empty",
		`$mcp.addSkill({ name: 'x', description: 'x', body: 5 })`:                     "body must be a string",
		`$mcp.addSkill({ name: 'x', description: 'x', path: 'pb_hooks/x' })`:          "isn't absolute",
		`$mcp.addSkill({ name: 'x', description: 'x', path: '/no/such/folder' })`:     "no such file",
	} {
		if err := run(code); err == nil || !strings.Contains(err.Error(), want) || !strings.Contains(err.Error(), "$mcp.addSkill: ") {
			t.Errorf("%s: want %q, got %v", code, want, err)
		}
	}
	for _, roles := range []string{"undefined", "null", "[]"} {
		err := run(`$mcp.addEndpoint({ name: 'x_get', method: 'GET', path: '/x', roles: ` + roles + ` })`)
		if err == nil || !strings.Contains(err.Error(), "roles: it's empty") {
			t.Errorf("addEndpoint with roles %s: %v", roles, err)
		}
	}
	if text := section(t, h, "https"); strings.Contains(text, "- x:") {
		t.Errorf("a refused skill is public: %s", text)
	}
	if err := For(h.app).AddEndpoint(Endpoint{Name: "x_get", Method: "GET", Path: "/x", Roles: []string{}}); err == nil {
		t.Error("AddEndpoint takes an empty Roles")
	}
	if s := For(h.app); s.AddEndpoint(Endpoint{Name: ReadSkillTool, Method: "GET", Path: "/x"}) == nil {
		t.Error("the skill tool's name can be taken")
	}
}
