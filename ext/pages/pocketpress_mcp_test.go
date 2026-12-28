package pages_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"pocketone.dev/ext/extkit/modetest"
)

// PocketPress without its dashboard: the tools at /mcp, texts as Markdown, and what anyone can read as JSON.

// pressMCP is a running PocketPress asked over /mcp, on connections that are used again.
type pressMCP struct {
	*press
	client *http.Client
}

func newPressMCP(p *press) *pressMCP {
	tr := p.s.Client().Transport.(*http.Transport).Clone()
	tr.DisableKeepAlives = false
	jar, _ := cookiejar.New(nil)
	p.T.Cleanup(tr.CloseIdleConnections)
	return &pressMCP{p, &http.Client{Transport: tr, Jar: jar, Timeout: 60 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

func (m *pressMCP) at(t *testing.T) *pressMCP { return &pressMCP{m.press.at(t), m.client} }

func (m *pressMCP) send(method, path, token, contentType string, body []byte) (answer, http.Header) {
	m.Helper()
	req, err := http.NewRequest(method, m.s.URL+path, bytes.NewReader(body))
	if err != nil {
		m.Fatal(err)
	}
	req.Header.Set("Content-Type", contentType)
	if token != "" {
		req.Header.Set("Authorization", token)
	}
	if m.ip != "" {
		req.Header.Set("X-Forwarded-For", m.ip)
	}
	res, err := m.client.Do(req)
	if err != nil {
		m.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return answer{res.StatusCode, b}, res.Header
}

func (m *pressMCP) rpc(who, method string, params any) answer {
	m.Helper()
	b, _ := json.Marshal(obj{"jsonrpc": "2.0", "id": 1, "method": method, "params": params})
	a, _ := m.send("POST", "/mcp", m.token[who], "application/json", b)
	return a
}

// tool calls a tool. It returns the text of the answer, and whether it's a refusal.
func (m *pressMCP) tool(who, name string, args obj) (string, bool) {
	m.Helper()
	a := m.rpc(who, "tools/call", obj{"name": name, "arguments": args})
	var r struct {
		Result struct {
			Content []struct{ Text string }
			IsError bool
		}
	}
	if err := json.Unmarshal(a.body, &r); err != nil || a.code != 200 || len(r.Result.Content) == 0 {
		return a.String(), true
	}
	return r.Result.Content[0].Text, r.Result.IsError
}

// did calls a tool that must work.
func (m *pressMCP) did(who, name string, args obj) obj {
	m.Helper()
	text, refused := m.tool(who, name, args)
	if refused {
		m.Fatalf("%s: %s %v: %s", who, name, args, text)
	}
	out := obj{}
	_ = json.Unmarshal([]byte(text), &out)
	return out
}

// refused calls a tool that must say no, with these words.
func (m *pressMCP) refused(who, name string, args obj, words string) {
	m.Helper()
	if text, no := m.tool(who, name, args); !no || !strings.Contains(text, words) {
		m.Errorf("%s: %s %v: refused %v, %q, want %q", who, name, args, no, text, words)
	}
}

func (m *pressMCP) tools(who string) (names []string) {
	m.Helper()
	var r struct {
		Result struct{ Tools []struct{ Name string } }
	}
	_ = json.Unmarshal(m.rpc(who, "tools/list", obj{}).body, &r)
	for _, t := range r.Result.Tools {
		names = append(names, t.Name)
	}
	return names
}

var pressTools = []string{
	"press_add_picture", "press_create_page", "press_create_post", "press_delete_content", "press_delete_picture",
	"press_describe_picture", "press_get_content", "press_get_site", "press_list_content", "press_list_pictures",
	"press_publish_content", "press_send_for_review", "press_set_menu", "press_unpublish_content", "press_update_page",
	"press_update_post", "press_update_site",
}

func picked(names []string, prefix string) (out []string) {
	for _, n := range names {
		if strings.HasPrefix(n, prefix) {
			out = append(out, n)
		}
	}
	return out
}

func TestPocketPressMCP(t *testing.T) {
	t.Parallel()
	modetest.Run(t, modetest.Topology{
		Instances: []modetest.Inst{{ID: "press", From: createStarter(t, "pocketpress"), Files: map[string]string{"pb_pages/press-probe.ts": pressProbe}, Production: true}},
	}, []modetest.Mode{modetest.Single}, func(t *testing.T, w *modetest.World) {
		m := newPressMCP(newPress(t, w.Instance("press")))
		t.Run("listed", func(t *testing.T) { mcpListed(m.at(t)) })
		t.Run("who", func(t *testing.T) { mcpWho(m.at(t)) })
		t.Run("refusals", func(t *testing.T) { mcpRefusals(m.at(t)) })
		t.Run("pictures", func(t *testing.T) { mcpPictures(m.at(t)) })
		t.Run("menu", func(t *testing.T) { mcpMenu(m.at(t)) })
		t.Run("markdown", func(t *testing.T) { pressMarkdown(m.at(t)) })
		t.Run("texts", func(t *testing.T) { mcpTexts(m.at(t)) })
		t.Run("headless", func(t *testing.T) { pressHeadless(m.at(t)) })
		t.Run("as read", func(t *testing.T) { mcpAsRead(m.at(t)) })
		t.Run("ids", func(t *testing.T) { mcpIDs(m.at(t)) })
		t.Run("back relations", func(t *testing.T) { pressBackRelations(m.at(t)) })
		t.Run("time", func(t *testing.T) { pressTime(m.at(t)) })
	})
}

// mcpListed: the staff and superusers see the tools and the skill, others see neither, and nobody signed out gets in.
func mcpListed(m *pressMCP) {
	for _, who := range []string{"author", "editor", "admin", "none", "super"} {
		names := m.tools(who)
		if got := picked(names, "press_"); !slices.Equal(got, pressTools) {
			m.Errorf("%s sees %v", who, got)
		}
		text, no := m.tool(who, "mcp_read_skill", obj{"skill": "pocketpress"})
		if no || !strings.Contains(text, "press_get_site") {
			m.Errorf("%s reads the skill: %.200s", who, text)
		}
		if text, no := m.tool(who, "mcp_read_skill", obj{"skill": "pocketpress", "file": "references/markdown.md"}); no || !strings.Contains(text, ":::section") {
			m.Errorf("%s reads the skill's Markdown page: %.200s", who, text)
		}
		if a := m.rpc(who, "initialize", obj{"protocolVersion": "2025-06-18", "capabilities": obj{}, "clientInfo": obj{"name": "t", "version": "1"}}); !strings.Contains(string(a.body), "press_get_site first") {
			m.Errorf("%s: initialize: %s", who, a)
		}
	}
	if got := m.tools("member"); len(picked(got, "press_"))+len(picked(got, "mcp_")) != 0 {
		m.Errorf("a member sees %v", got)
	}
	m.want("signed out", m.rpc("guest", "tools/list", obj{}), 401)
	// what the skill names is there
	skill, err := os.ReadFile(filepath.Join(pressDir, "pb_hooks/pocketpress/skill/SKILL.md"))
	if err != nil {
		m.Fatal(err)
	}
	for _, name := range regexp.MustCompile("press_[a-z]+[a-z_]*[a-z]").FindAllString(string(skill), -1) {
		if !slices.Contains(pressTools, name) {
			m.Errorf("the skill names %s", name)
		}
	}
}

// mcpWho calls every tool as every kind of account. Each gets what the dashboard would let it do.
// asRead is what the tools that publish, unpublish or send for review ask for: a record as someone read it.
func asRead(kind string, r obj) obj {
	if kind == "" {
		return obj{"id": r["id"], "updated": r["updated"]}
	}
	return obj{"type": kind, "id": r["id"], "updated": r["updated"]}
}

func mcpWho(m *pressMCP) {
	who := []string{"guest", "member", "none", "author", "helper", "free", "editor", "pager", "admin", "super"}
	n := 0
	post := func(author, status string) obj {
		n++
		id := m.add(posts, obj{"title": fmt.Sprint("Who ", n), "status": status, "author": m.id[author], "body": doc(para("x"))})
		return m.ok("super", "GET", posts+"/"+id, nil).json()
	}
	page := func(status string) obj {
		n++
		id := m.add(pressPages, obj{"title": fmt.Sprint("Who page ", n), "status": status, "body": doc(para("x"))})
		return m.ok("super", "GET", pressPages+"/"+id, nil).json()
	}
	// theirs is the account's own record where it can have one
	owner := func(who string) string {
		if m.id[who] == "" || who == "member" {
			return "other"
		}
		return who
	}
	file := obj{"name": "dot.png", "base64": base64.StdEncoding.EncodeToString(dot)}
	for _, c := range []struct {
		what, tool, may string
		args            func(who string) obj
	}{
		{"the site", "press_get_site", "member none author helper free editor pager admin super", func(string) obj { return obj{} }},
		{"list posts", "press_list_content", "member none author helper free editor pager admin super", func(string) obj { return obj{"type": "post"} }},
		{"list pictures", "press_list_pictures", "member none author helper free editor pager admin super", func(string) obj { return obj{} }},
		{"read a published post", "press_get_content", "member none author helper free editor pager admin super", func(string) obj { return obj{"type": "post", "id": "stockpost000001"} }},
		{"read another's draft", "press_get_content", "helper editor admin super", func(string) obj { return obj{"type": "post", "id": post("other", "draft")["id"]} }},
		{"read a draft page", "press_get_content", "pager admin super", func(string) obj { return obj{"type": "page", "id": page("draft")["id"]} }},
		{"write a post", "press_create_post", "author helper free editor admin super", func(string) obj { return obj{"title": "New", "markdown": "x"} }},
		{"write a page", "press_create_page", "pager admin super", func(string) obj { return obj{"title": "New", "markdown": "x"} }},
		{"change their draft", "press_update_post", "author helper free editor admin super", func(who string) obj {
			r := post(owner(who), "draft")
			return obj{"id": r["id"], "updated": r["updated"], "title": "Changed"}
		}},
		{"change another's draft", "press_update_post", "helper editor admin super", func(string) obj {
			r := post("other", "draft")
			return obj{"id": r["id"], "updated": r["updated"], "title": "Changed"}
		}},
		{"change their published post", "press_update_post", "free editor admin super", func(who string) obj {
			r := post(owner(who), "published")
			return obj{"id": r["id"], "updated": r["updated"], "title": "Changed"}
		}},
		{"change a page", "press_update_page", "pager admin super", func(string) obj {
			r := page("draft")
			return obj{"id": r["id"], "updated": r["updated"], "title": "Changed"}
		}},
		{"send theirs for review", "press_send_for_review", "author helper free editor admin super", func(who string) obj { return asRead("", post(owner(who), "draft")) }},
		{"publish theirs", "press_publish_content", "free editor admin super", func(who string) obj { return asRead("post", post(owner(who), "draft")) }},
		{"publish another's", "press_publish_content", "editor admin super", func(string) obj { return asRead("post", post("other", "review")) }},
		{"publish a page", "press_publish_content", "pager admin super", func(string) obj { return asRead("page", page("draft")) }},
		{"unpublish theirs", "press_unpublish_content", "free editor admin super", func(who string) obj { return asRead("post", post(owner(who), "published")) }},
		{"unpublish a page", "press_unpublish_content", "pager admin super", func(string) obj { return asRead("page", page("published")) }},
		{"delete their draft", "press_delete_content", "author helper free editor admin super", func(who string) obj {
			r := post(owner(who), "draft")
			return obj{"type": "post", "id": r["id"], "updated": r["updated"], "title": r["title"]}
		}},
		{"delete their published post", "press_delete_content", "free editor admin super", func(who string) obj {
			r := post(owner(who), "published")
			return obj{"type": "post", "id": r["id"], "updated": r["updated"], "title": r["title"]}
		}},
		{"delete a page", "press_delete_content", "pager admin super", func(string) obj {
			r := page("draft")
			return obj{"type": "page", "id": r["id"], "updated": r["updated"], "title": r["title"]}
		}},
		{"add a picture", "press_add_picture", "author helper free editor pager admin super", func(string) obj { return obj{"file": file, "alt": "A dot"} }},
		{"describe another's picture", "press_describe_picture", "helper editor pager admin super", func(string) obj { return obj{"id": m.picture(m.id["other"]), "alt": "Dot"} }},
		{"delete another's picture", "press_delete_picture", "helper editor pager admin super", func(string) obj { return obj{"id": m.picture(m.id["other"])} }},
		{"change the settings", "press_update_site", "pager admin super", func(string) obj { return obj{"tagline": "Changed"} }},
		{"set the menu", "press_set_menu", "pager admin super", func(string) obj { return obj{"items": []any{obj{"page": "blog"}}} }},
	} {
		for _, w := range who {
			text, no := m.tool(w, c.tool, c.args(w))
			if may := slices.Contains(strings.Fields(c.may), w); may == no {
				m.Errorf("%s: %s: %.300s", w, c.what, text)
			}
			if w == "guest" && !strings.HasPrefix(text, "401") {
				m.Errorf("signed out: %s: %.300s", c.what, text)
			}
		}
	}

	// a new post is the writer's own, and a draft whatever is asked for
	id := m.did("editor", "press_create_post", obj{"title": "Mine", "markdown": "x"})["id"].(string)
	if r := m.ok("super", "GET", posts+"/"+id, nil).json(); r["author"] != m.id["editor"] || r["status"] != "draft" {
		m.Errorf("a new post: %v", r)
	}
	m.refused("editor", "press_create_post", obj{"title": "Mine", "markdown": "x", "status": "published"}, "status")
	m.refused("author", "press_create_post", obj{"title": "Mine", "markdown": "x", "author": m.id["other"]}, "author")
}

func mcpRefusals(m *pressMCP) {
	r := m.did("author", "press_create_post", obj{"title": "Refusals", "markdown": "one"})
	id := r["id"].(string)
	second := m.did("author", "press_update_post", obj{"id": id, "updated": r["updated"], "markdown": "two"})
	m.refused("author", "press_update_post", obj{"id": id, "updated": r["updated"], "markdown": "three"}, "Someone changed this")
	m.refused("author", "press_update_post", obj{"id": id, "markdown": "three"}, "updated")
	for text, words := range map[string]string{
		"<b>x</b>":                        "Line 1: HTML",
		"x\n\n<script>alert(1)</script>":  "Line 3: HTML",
		"# Title":                         "Line 1: Headings start at ##",
		"a|b\n-|-\n1|2":                   "table",
		"![x](https://example.com/a.png)": "Upload pictures",
		"[x](javascript:alert(1))":        "address that isn't allowed",
		":::nope\n:::":                    "no :::nope",
		":::tip\nx":                       "no ::: line that closes it",
		"```\nx":                          "no line that ends it",
		"::block {\"type\":\"script\"}":   "can't be there",
		"::block {":                       "isn't whole",
		strings.Repeat("x", 300001):       "longer than",
	} {
		m.refused("author", "press_update_post", obj{"id": id, "updated": second["updated"], "markdown": text}, words)
	}
	got := m.did("author", "press_get_content", obj{"type": "post", "id": id})
	if got["markdown"] != "two" || got["excerpt"] != "two" || got["updated"] != second["updated"] {
		m.Errorf("after the refusals: %v", got)
	}

	for _, at := range []string{"tomorrow", "2099-01-01", "2099-13-01T00:00:00Z", "2099-01-01T00:00:00"} {
		m.refused("editor", "press_publish_content", obj{"type": "post", "id": id, "updated": got["updated"], "at": at}, "time zone")
	}
	m.refused("admin", "press_publish_content", obj{"type": "page", "id": "stockpage000003", "updated": "x", "at": "2099-01-01T00:00:00Z"}, "Only a post")
	r = m.did("editor", "press_publish_content", obj{"type": "post", "id": id, "updated": got["updated"], "at": "2099-01-01T09:00:00-08:00"})
	if r["state"] != "scheduled" || r["publish_date"] != "2099-01-01 17:00:00.000Z" {
		m.Errorf("scheduled: %v", r)
	}
	if r := m.did("editor", "press_list_content", obj{"type": "post", "state": "scheduled"}); r["total"] != 1.0 {
		m.Errorf("the scheduled posts: %v", r)
	}
	if a := m.do("guest", "GET", posts+"/"+id, nil); a.code != 404 {
		m.Errorf("a visitor reads a scheduled post: %s", a)
	}
	m.refused("editor", "press_send_for_review", asRead("", r), "already published")
	m.refused("editor", "press_delete_content", obj{"type": "post", "id": id, "updated": r["updated"], "title": "Another"}, "another title")
	m.refused("editor", "press_delete_content", asRead("post", r), "title")
	m.refused("editor", "press_get_content", obj{"type": "post", "id": "x' || id != '"}, "no such post")
	m.refused("editor", "press_get_content", obj{"type": "posts", "id": id}, "type")
	m.refused("editor", "press_publish_content", obj{"type": "post", "id": "../../staff/records/x", "updated": "x"}, "")

	m.refused("admin", "press_unpublish_content", obj{"type": "page", "id": "stockpage000001", "updated": "x"}, "home page")
	m.refused("admin", "press_delete_content", obj{"type": "page", "id": "stockpage000001", "updated": "x", "title": "Home"}, "home page")
	draft := m.did("admin", "press_create_page", obj{"title": "Draft page", "markdown": "x"})["id"]
	m.refused("admin", "press_update_site", obj{"home": draft}, "published page")
	m.did("admin", "press_update_site", obj{"home": "stockpage000003"})
	if r := m.did("admin", "press_update_site", obj{"home": "blog"}); r["home"] != "blog" {
		m.Errorf("the blog as the home page: %v", r)
	}
	m.did("admin", "press_update_site", obj{"home": "stockpage000001"})

	// the same through the API: markdown or body, not both, and the change is checked as any other
	mine := m.did("author", "press_create_post", obj{"title": "By hand", "markdown": "x"})["id"].(string)
	for _, body := range []obj{{"markdown": "x", "body": doc(para("y"))}, {"markdown": 1}, {"markdown": obj{}}, {"markdown": "<i>"}} {
		if a := m.do("author", "PATCH", posts+"/"+mine, body); a.code != 400 || !a.field("markdown") {
			m.Errorf("%v: %s", body, a)
		}
	}
	m.want("an old copy", m.do("author", "PATCH", posts+"/"+mine, obj{"title": "x", "if_updated": "2020-01-01"}), 409)
	m.want("the wrong title", m.do("author", "DELETE", posts+"/"+mine+"?if_title=x", nil), 409)
	m.want("somebody else's title", m.do("other", "DELETE", posts+"/"+mine+"?if_title=x", nil), 404)
}

func mcpPictures(m *pressMCP) {
	file := obj{"name": "dot.png", "base64": base64.StdEncoding.EncodeToString(dot)}
	r := m.did("author", "press_add_picture", obj{"file": file, "alt": "A dot"})
	src := r["address"].(string)
	if a := m.do("guest", "GET", src, nil); a.code != 200 || !bytes.Equal(a.body, dot) {
		m.Errorf("the picture: %s", a)
	}
	for words, args := range map[string]obj{
		"alt":              {"file": file},
		"what the picture": {"file": file, "alt": " "},
		"base64":           {"file": obj{"name": "a.png", "base64": "https://example.com/a.png"}, "alt": "x"},
		"file":             {"file": "https://example.com/a.png", "alt": "x"},
		"mime type":        {"file": obj{"name": "a.png", "base64": base64.StdEncoding.EncodeToString([]byte("<svg/>"))}, "alt": "x"},
		"uploaded_by":      {"file": file, "alt": "x", "uploaded_by": m.id["other"]},
	} {
		m.refused("author", "press_add_picture", args, words)
	}
	post := m.did("author", "press_create_post", obj{"title": "With a picture", "markdown": "![A dot](" + src + ")"})
	m.refused("author", "press_delete_picture", obj{"id": r["id"]}, "uses this picture")
	post = m.did("author", "press_update_post", obj{"id": post["id"], "updated": post["updated"], "markdown": "x", "cover": src})
	m.refused("editor", "press_delete_picture", obj{"id": r["id"]}, "uses this picture")
	m.did("author", "press_update_post", obj{"id": post["id"], "updated": post["updated"], "cover": ""})
	m.did("author", "press_delete_picture", obj{"id": r["id"]})
	if n := m.did("author", "press_list_pictures", obj{"query": "' || id != '"})["total"]; n != 0.0 {
		m.Errorf("a query for a quote finds %v pictures", n)
	}
}

func mcpMenu(m *pressMCP) {
	was := m.did("admin", "press_get_site", obj{})["menu"].([]any)
	set := func(items ...any) string {
		menu := m.did("admin", "press_set_menu", obj{"items": items})["menu"].([]any)
		var labels []string
		for _, i := range menu {
			labels = append(labels, i.(obj)["label"].(string)+" "+i.(obj)["address"].(string))
		}
		return strings.Join(labels, ", ")
	}
	if got := set(obj{"page": "stockpage000003", "label": "Who we are"}, obj{"page": "blog", "label": "News"}, obj{"page": "stockpage000001"}); got != "Who we are /about, News /blog, Home /" {
		m.Errorf("the menu: %s", got)
	}
	if home := pageGet(m.T, m.s, "/", nil).body; !strings.Contains(home, "Who we are") || strings.Contains(home, ">Blocks</a>") {
		m.Errorf("the home page has another menu")
	}
	if got := set(obj{"page": "stockpage000003", "label": ""}); got != "About /about" {
		m.Errorf("one page: %s", got)
	}
	draft := m.add(pressPages, obj{"title": "Not yet", "status": "draft", "body": doc(para("x"))})
	for words, items := range map[string]any{
		"twice": []any{obj{"page": "blog"}, obj{"page": "blog"}}, "published page": []any{obj{"page": "blog"}, obj{"page": draft}},
		"40 letters": []any{obj{"page": "blog", "label": strings.Repeat("x", 41)}}, "needs a label": []any{obj{"page": "blog", "label": " "}},
		"{ page, label }": []any{"blog"}, "up to 50": make([]any, 51),
	} {
		m.refused("admin", "press_set_menu", obj{"items": items}, words)
	}
	if got := set(obj{"page": "stockpage000003"}); got != "About /about" {
		m.Errorf("after the refusals: %s", got)
	}
	var back []any
	for _, i := range was {
		back = append(back, obj{"page": i.(obj)["page"], "label": i.(obj)["label"]})
	}
	set(back...)
	m.want("signed out", m.do("guest", "PUT", "/api/pocketpress/menu", obj{"items": []any{}}), 401)
}

// pressMarkdown: Markdown stands for the blocks it should, and every body comes back as it was.
func pressMarkdown(m *pressMCP) {
	marked := func(s string, marks ...string) obj {
		list := []any{}
		for _, name := range marks {
			list = append(list, obj{"type": name})
		}
		return obj{"type": "text", "text": s, "marks": list}
	}
	p := func(content ...any) obj { return obj{"type": "paragraph", "content": content} }
	block := func(kind string, attrs obj, content ...any) obj {
		b := obj{"type": kind}
		if attrs != nil {
			b["attrs"] = attrs
		}
		if len(content) > 0 {
			b["content"] = content
		}
		return b
	}
	item := func(content ...any) obj { return block("listItem", nil, content...) }
	picture := "/api/files/media/stockmedia00001/press.webp"
	for _, c := range []struct {
		markdown string
		body     obj
	}{
		{"Hello **world**, *you* and ~~them~~ in `code`", doc(p(text("Hello "), marked("world", "bold"), text(", "), marked("you", "italic"), text(" and "), marked("them", "strike"), text(" in "), marked("code", "code")))},
		{"***both***", doc(p(marked("both", "bold", "italic")))},
		{"one\\\ntwo", doc(p(text("one"), obj{"type": "hardBreak"}, text("two")))},
		{"[here](/about)", doc(link("/about"))},
		{"1 < 2, snake_case, \\*not italic\\* and \\<b>", doc(para("1 < 2, snake_case, *not italic* and <b>"))},
		{"## Two {align=center}\n\n### Three\n\n#### Four", doc(block("heading", obj{"level": 2, "align": "center"}, text("Two")), block("heading", obj{"level": 3}, text("Three")), block("heading", obj{"level": 4}, text("Four")))},
		{"To the right {align=right}", doc(block("paragraph", obj{"align": "right"}, text("To the right")))},
		{"- one\n- two\n\n  more\n  - three", doc(block("bulletList", nil, item(para("one")), item(para("two"), para("more"), block("bulletList", nil, item(para("three"))))))},
		{"3. three\n4. four", doc(block("orderedList", obj{"start": 3, "type": nil}, item(para("three")), item(para("four"))))},
		{"- one\n\n* another list", doc(block("bulletList", nil, item(para("one"))), block("bulletList", nil, item(para("another list"))))},
		{"> a quote\n>\n> - with a list", doc(block("blockquote", nil, para("a quote"), block("bulletList", nil, item(para("with a list")))))},
		{"```go\nfunc main() {}\n\n// <b>\n```", doc(block("codeBlock", obj{"language": "go"}, text("func main() {}\n\n// <b>")))},
		{"````\n```\n````", doc(block("codeBlock", obj{"language": ""}, text("```")))},
		{"---", doc(block("horizontalRule", nil))},
		{"![A \\[press\\]](" + picture + " \"The \\\"press\\\"\"){size=wide}", doc(block("image", obj{"src": picture, "alt": "A [press]", "caption": `The "press"`, "size": "wide"}))},
		{"[Go](/a){button}\n\n[Or not](/b){button look=secondary align=center}", doc(button("/a"), block("button", obj{"label": "Or not", "href": "/b", "look": "secondary", "align": "center"}))},
		{":::info\na\n:::\n\n:::tip\nb\n:::\n\n:::warning\nc\n:::", doc(block("callout", obj{"tone": "info"}, para("a")), block("callout", obj{"tone": "tip"}, para("b")), block("callout", obj{"tone": "warning"}, para("c")))},
		{":::section{background=dark width=wide}\n:::columns\n:::column\nleft\n:::\n\n:::column\nright\n:::\n:::\n:::", doc(block("section", obj{"background": "dark", "width": "wide"}, block("columns", nil, block("column", nil, para("left")), block("column", nil, para("right")))))},
		{"::latest-posts{count=5}", doc(block("latestPosts", obj{"count": 5}))},
	} {
		if got := m.probe("markdown", "toMarkdown", c.body); got != c.markdown {
			m.Errorf("written as\n%v\nwant\n%s", got, c.markdown)
		}
		read, _ := m.probe("markdown", "fromMarkdown", c.markdown).(obj)
		if m.probe("markdown", "sameBody", read["body"], c.body) != true {
			m.Errorf("%s\nis read as %v", c.markdown, read)
		}
		if wrong := m.probe("document", "problem", read["body"]); wrong != nil && wrong != "" {
			m.Errorf("%s\nisn't a body: %v", c.markdown, wrong)
		}
	}
	// what Markdown has no form for is kept as it is
	for _, body := range []obj{
		doc(p(marked("one", "bold"), text("two"), marked("“three”", "italic"), text("four"))),
		doc(block("image", obj{"src": picture, "alt": "two\nlines"})),
		doc(p(text("two  spaces, a \u00a0 and a \t tab"))),
		doc(block("bulletList", nil, item(block("heading", obj{"level": 2}, text("- # 1. >")), para("+ a")))),
		doc(para("::block {}"), para(":::"), para("1. x"), para("# x"), para("![a](b)"), para("[a](/b){button}"), para("x {align=center}"), para("---"), para("a\\"), para("&lt;b&gt;")),
	} {
		text, _ := m.probe("markdown", "toMarkdown", body).(string)
		read, _ := m.probe("markdown", "fromMarkdown", text).(obj)
		if m.probe("markdown", "sameBody", read["body"], body) != true {
			m.Errorf("%v\nis written as\n%s\nand read as %v", body, text, read)
		}
	}
	if m.probe("markdown", "sameBody", doc(para("a")), doc(para("b"))) != false {
		m.Errorf("a and b are the same")
	}
}

// mcpTexts: reading a text and sending it back changes nothing, for every stock post and page, and formatting that an
// edit doesn't touch stays.
func mcpTexts(m *pressMCP) {
	for kind, path := range map[string]string{"post": posts, "page": pressPages} {
		items, _ := m.ok("super", "GET", path+"?perPage=200&filter="+url.QueryEscape("id ~ 'stock'"), nil).json()["items"].([]any)
		if len(items) < 3 {
			m.Fatalf("%d stock %ss", len(items), kind)
		}
		for _, r := range items {
			r := r.(obj)
			got := m.did("admin", "press_get_content", obj{"type": kind, "id": r["slug"]})
			if strings.Contains(got["markdown"].(string), "::block") {
				m.Errorf("%s has a part with no Markdown form:\n%s", r["title"], got["markdown"])
			}
			m.did("admin", "press_update_"+kind, obj{"id": r["id"], "updated": got["updated"], "markdown": got["markdown"]})
			now := m.ok("super", "GET", path+"/"+r["id"].(string), nil).json()
			a, _ := json.Marshal(r["body"])
			b, _ := json.Marshal(now["body"])
			if !bytes.Equal(a, b) || now["excerpt"] != r["excerpt"] {
				m.Errorf("%s changed:\n%s\n%s", r["title"], a, b)
			}
		}
	}
	odd := obj{"type": "paragraph", "content": []any{obj{"type": "text", "text": `"a"`, "marks": []any{obj{"type": "bold"}}}, text("b")}}
	id := m.add(posts, obj{"title": "Odd", "status": "draft", "body": doc(odd, para("end"))})
	got := m.did("admin", "press_get_content", obj{"type": "post", "id": id})
	if !strings.Contains(got["markdown"].(string), "::block ") {
		m.Fatalf("an odd text: %s", got["markdown"])
	}
	m.did("admin", "press_update_post", obj{"id": id, "updated": got["updated"], "markdown": got["markdown"].(string) + "\n\nmore"})
	a, _ := json.Marshal(m.ok("super", "GET", posts+"/"+id, nil).json()["body"])
	b, _ := json.Marshal(doc(odd, para("end"), para("more")))
	if !bytes.Equal(a, b) {
		m.Errorf("an edit of an odd text:\n%s\nwant\n%s", a, b)
	}

	// an excerpt of one's own stays, and one made from the text follows it
	r := m.did("admin", "press_create_post", obj{"title": "Excerpts", "markdown": "first"})
	r = m.did("admin", "press_update_post", obj{"id": r["id"], "updated": r["updated"], "markdown": "second", "excerpt": "Mine"})
	m.did("admin", "press_update_post", obj{"id": r["id"], "updated": r["updated"], "markdown": "third"})
	if got := m.did("admin", "press_get_content", obj{"type": "post", "id": r["id"]}); got["excerpt"] != "Mine" {
		m.Errorf("the excerpt: %v", got)
	}
}

// pressHeadless: anyone can read what's published as JSON, with Markdown and HTML, and nothing else.
func pressHeadless(m *pressMCP) {
	const all = "?perPage=20&with=markdown,html,author,preview"
	draft := m.add(posts, obj{"title": "Hidden", "status": "draft", "author": m.id["other"], "body": doc(para(draftSecret))})
	later := m.add(posts, obj{"title": "Later", "status": "published", "published_at": "2099-01-01 00:00:00.000Z", "author": m.id["other"], "body": doc(para(draftSecret))})
	page := m.add(pressPages, obj{"title": "Hidden page", "status": "draft", "body": doc(para(pageSecret))})
	out := m.add(posts, obj{"title": "Out", "status": "published", "author": m.id["other"], "body": doc(para("Tom & <b>"))})
	for _, who := range []string{"guest", "member", "none"} {
		got := m.ok(who, "GET", posts+"/"+out+all, nil).json()
		if got["markdown"] != `Tom & \<b>` || got["html"] != "<p>Tom &amp; &lt;b&gt;</p>" || got["author_name"] != "Olu" || got["preview"] != nil {
			m.Errorf("%s: %v", who, got)
		}
		for _, path := range []string{posts + all, posts + all + "&expand=author", posts + "/" + out + all + "&expand=author", pressPages + all, "/api/pocketpress/site"} {
			if a := m.ok(who, "GET", path, nil); strings.Contains(string(a.body), draftSecret) || strings.Contains(string(a.body), pageSecret) || strings.Contains(string(a.body), mailSecret) {
				m.Errorf("%s at %s: %s", who, path, a)
			}
		}
		for _, path := range []string{posts + "/" + draft, posts + "/" + later, pressPages + "/" + page} {
			m.want(who, m.do(who, "GET", path+all, nil), 404)
		}
		m.want("a long list of titles", m.do(who, "GET", posts+"?perPage=500&with=author", nil), 200)
	}
	if n := m.ok("guest", "GET", pressPages+all, nil).json()["items"].([]any); len(n) == 0 || n[0].(obj)["html"] == nil {
		m.Errorf("the pages have no html")
	}
	if got := m.ok("guest", "GET", posts+"/"+out, nil).json(); got["html"] != nil || got["author_name"] != nil {
		m.Errorf("without being asked: %v", got)
	}
	site := m.ok("guest", "GET", "/api/pocketpress/site", nil).json()
	if site["name"] != "PocketPress" || site["you"] != nil || len(site["menu"].([]any)) == 0 {
		m.Errorf("the site: %v", site)
	}
	for i := range 21 {
		m.add(posts, obj{"title": fmt.Sprint("One of many ", i), "status": "published", "body": doc(para("x"))})
	}
	m.want("too many texts", m.do("guest", "GET", posts+"?perPage=21&with=html", nil), 400)
	m.want("fewer", m.do("guest", "GET", posts+"?perPage=20&with=html", nil), 200)

	// a preview is for who may edit it
	link, _ := m.ok("editor", "GET", posts+"/"+draft+all, nil).json()["preview"].(string)
	if a := m.do("guest", "GET", link, nil); a.code != 200 || !strings.Contains(string(a.body), draftSecret) {
		m.Errorf("the preview at %q: %s", link, a)
	}
	if got := m.ok("author", "GET", posts+"/"+out+all, nil).json(); got["preview"] != nil {
		m.Errorf("an author gets a preview of another's post")
	}
}

// mcpAsRead: what is published, taken down, deleted or sent for review is what was read.
func mcpAsRead(m *pressMCP) {
	const words = "Someone changed this"
	made := m.did("author", "press_create_post", obj{"title": "As read", "markdown": "one"})
	id := made["id"].(string)
	read := m.did("editor", "press_get_content", obj{"type": "post", "id": id})
	m.did("author", "press_update_post", obj{"id": id, "updated": made["updated"], "markdown": "two"})
	m.refused("editor", "press_publish_content", asRead("post", read), words)
	m.refused("editor", "press_send_for_review", asRead("", read), words)
	m.refused("editor", "press_delete_content", obj{"type": "post", "id": id, "updated": read["updated"], "title": "As read"}, words)
	for _, tool := range []string{"press_publish_content", "press_unpublish_content", "press_delete_content"} {
		m.refused("editor", tool, obj{"type": "post", "id": id, "title": "As read"}, "updated")
	}
	m.refused("editor", "press_send_for_review", obj{"id": id}, "updated")
	if r := m.ok("super", "GET", posts+"/"+id, nil).json(); r["status"] != "draft" {
		m.Errorf("after the refusals: %v", r)
	}
	out := m.did("editor", "press_publish_content", asRead("post", m.did("editor", "press_get_content", obj{"type": "post", "id": id})))
	m.did("editor", "press_update_post", obj{"id": id, "updated": out["updated"], "markdown": "three"})
	m.refused("editor", "press_unpublish_content", asRead("post", out), words)
	again := m.did("editor", "press_get_content", obj{"type": "post", "id": id})
	m.did("editor", "press_delete_content", obj{"type": "post", "id": id, "updated": again["updated"], "title": "As read"})
}

// mcpIDs: an address that looks like another record's id doesn't stand in for it.
func mcpIDs(m *pressMCP) {
	victim := m.did("other", "press_create_post", obj{"title": "Victim", "markdown": "theirs"})["id"].(string)
	m.refused("author", "press_create_post", obj{"title": "Decoy", "markdown": "mine", "slug": victim}, "another address")
	// one that was there before
	decoy := m.did("author", "press_create_post", obj{"title": "Decoy", "markdown": "mine"})["id"].(string)
	m.ok("super", "POST", "/api/sql", obj{"query": fmt.Sprintf("UPDATE posts SET slug = '%s' WHERE id = '%s'", victim, decoy)})
	if r := m.did("editor", "press_get_content", obj{"type": "post", "id": victim}); r["id"] != victim || r["markdown"] != "theirs" {
		m.Errorf("the id gives %v", r)
	}
	m.did("author", "press_update_post", obj{"id": decoy, "updated": m.did("author", "press_get_content", obj{"type": "post", "id": decoy})["updated"], "slug": "decoy"})
	// the other way round: a new record whose id is an address
	m.did("other", "press_create_post", obj{"title": "abcdefghijklmno", "markdown": "x"})
	if a := m.do("author", "POST", posts, obj{"id": "abcdefghijklmno", "title": "Decoy", "status": "draft", "author": m.id["author"]}); a.code != 400 || !a.field("id") {
		m.Errorf("a post with another's address as its id: %s", a)
	}
	if r := m.did("editor", "press_get_content", obj{"type": "post", "id": "abcdefghijklmno"}); r["title"] != "abcdefghijklmno" {
		m.Errorf("the address gives %v", r)
	}
}

// pressBackRelations: ?with= adds what it names, and not the ids an expand leaves on the record.
func pressBackRelations(m *pressMCP) {
	hidden := m.add("/api/collections/comments/records", obj{"post": "stockpost000001", "reader": m.id["member"], "body": "waiting", "state": "waiting"})
	for _, expand := range []string{"comments_via_post", "comments(post)", "author,comments_via_post.reader", "%20comments_via_post"} {
		for _, path := range []string{posts + "/stockpost000001?", posts + "?perPage=20&"} {
			a := m.ok("guest", "GET", path+"with=author,html&expand="+expand, nil)
			if strings.Contains(string(a.body), hidden) || !strings.Contains(string(a.body), "author_name") {
				m.Errorf("a visitor with expand=%s: %.600s", expand, a)
			}
		}
	}
	// a home page that isn't published
	home := m.add(pressPages, obj{"title": "Next home", "status": "draft", "body": doc(para("x"))})
	m.ok("admin", "PATCH", pressSite, obj{"home": home})
	defer m.ok("admin", "PATCH", pressSite, obj{"home": "stockpage000001"})
	if got := m.ok("guest", "GET", pressSite, nil).str("home"); got != "" {
		m.Errorf("a visitor sees the draft home page %q", got)
	}
	if got := m.ok("admin", "GET", pressSite, nil).str("home"); got != home {
		m.Errorf("an admin sees the home page %q, want %q", got, home)
	}
}

// pressTime: reading and writing a text takes time that grows with its length, whatever is in it. Four times the text may
// take nine times as long, where a square would take sixteen.
func pressTime(m *pressMCP) {
	took := func(call string, arg any) time.Duration {
		best := time.Hour
		for range 2 {
			start := time.Now()
			m.probe("markdown", call, arg)
			best = min(best, time.Since(start))
		}
		return best
	}
	check := func(what, call string, arg func(n int) any) {
		small, large := took(call, arg(3000)), took(call, arg(12000))
		if large > 9*small+500*time.Millisecond {
			m.Errorf("%s: %v for 3000 signs and %v for 12000", what, small, large)
		}
	}
	for _, sign := range []string{" ", "\n", "\t", "*", "_", "~", "`", "[", "]", "(", ")", "<", "\\", ":", "{", "}", "#", ">", "-", "1", "a* ", "[](", "*a_b", "a\n", "> ", "- ", "- a\n"} {
		text := func(n int) string { return "a" + strings.Repeat(sign, n/len(sign)) + "b" }
		check(fmt.Sprintf("reading %q", sign), "fromMarkdown", func(n int) any { return text(n) })
		check(fmt.Sprintf("writing %q", sign), "toMarkdown", func(n int) any { return doc(para(text(n))) })
	}
	check("writing pieces of spaces", "toMarkdown", func(n int) any {
		nodes := []any{obj{"type": "text", "text": "a"}}
		for range n / 3 {
			nodes = append(nodes, obj{"type": "text", "text": " "})
		}
		return doc(obj{"type": "paragraph", "content": append(nodes, obj{"type": "text", "text": "b"})})
	})

	// what a visitor can ask for
	long := func(title string) string {
		return m.add(posts, obj{"title": title, "status": "published", "author": m.id["editor"], "body": doc(para("a" + strings.Repeat(" ", 280000) + "b"))})
	}
	id := long("Long 1")
	start := time.Now()
	m.ok("guest", "GET", posts+"/"+id+"?with=markdown,html", nil)
	if d := time.Since(start); d > 20*time.Second {
		m.Errorf("a visitor's request took %v", d)
	}
	long("Long 2")
	long("Long 3")
	filter := "&filter=" + url.QueryEscape("title~'Long '")
	m.want("three long texts", m.do("guest", "GET", posts+"?perPage=3&with=markdown"+filter, nil), 400)
	m.want("one of them", m.do("guest", "GET", posts+"?perPage=1&with=markdown"+filter, nil), 200)
	m.want("their titles", m.do("guest", "GET", posts+"?perPage=3&with=author"+filter, nil), 200)
}

// ---- a public demo ----

// connect signs in as an MCP client does: it registers, someone signs in in a browser and allows it, and it gets a token.
func (m *pressMCP) connect(email string) (answer, obj) { return m.connectAs("staff", email) }

func (m *pressMCP) connectAs(collection, email string) (answer, obj) {
	m.Helper()
	form := func(v url.Values) (answer, http.Header) {
		return m.send("POST", "/api/_c/oauth/v1/authorize", "", "application/x-www-form-urlencoded", []byte(v.Encode()))
	}
	hidden := func(a answer) url.Values {
		v := url.Values{}
		for _, f := range hiddenInput.FindAllStringSubmatch(string(a.body), -1) {
			v.Set(f[1], html.UnescapeString(f[2]))
		}
		return v
	}
	jar, _ := cookiejar.New(nil) // another browser
	m.client.Jar = jar
	reg, _ := m.send("POST", "/api/_c/oauth/v1/register", "", "application/json", []byte(`{"client_name":"Test","redirect_uris":["http://127.0.0.1/cb"],"token_endpoint_auth_method":"none"}`))
	if reg.code != 201 {
		return reg, nil
	}
	verifier := strings.Repeat("v", 50)
	sum := sha256.Sum256([]byte(verifier))
	q := url.Values{"response_type": {"code"}, "client_id": {reg.str("client_id")}, "redirect_uri": {"http://127.0.0.1:5/cb"}, "state": {"s"},
		"code_challenge": {base64.RawURLEncoding.EncodeToString(sum[:])}, "code_challenge_method": {"S256"}, "resource": {m.s.URL + "/mcp"}}
	page, _ := m.send("GET", "/api/_c/oauth/v1/authorize?"+q.Encode(), "", "", nil)
	v := hidden(page)
	v.Set("collection", collection)
	v.Set("email", email)
	v.Set("password", demoPassword)
	v.Set("step", "password")
	page, h := form(v)
	if at := h.Get("Location"); at != "" {
		page, _ = m.send("GET", strings.TrimPrefix(at, m.s.URL), "", "", nil)
	}
	v = hidden(page)
	v.Set("access", "full")
	v.Set("step", "allow")
	page, h = form(v)
	to, _ := url.Parse(h.Get("Location"))
	if to == nil || to.Query().Get("code") == "" {
		return page, nil
	}
	a, _ := m.send("POST", "/api/_c/oauth/v1/token", "", "application/x-www-form-urlencoded", []byte(url.Values{"grant_type": {"authorization_code"},
		"code": {to.Query().Get("code")}, "redirect_uri": q["redirect_uri"], "client_id": q["client_id"], "code_verifier": {verifier}, "resource": q["resource"]}.Encode()))
	return a, a.json()
}

func TestPocketPressMCPDemo(t *testing.T) {
	t.Parallel()
	modetest.Run(t, modetest.Topology{
		Instances: []modetest.Inst{{ID: "press", From: createStarter(t, "pocketpress"), Files: map[string]string{"pb_pages/press-probe.ts": pressProbe}, Production: true}},
		Env:       []string{"POCKETPRESS_DEMO=1"},
	}, []modetest.Mode{modetest.Single}, func(t *testing.T, w *modetest.World) {
		s := w.Instance("press")
		p := &press{T: t, s: s, pool: pool(t, s), token: map[string]string{"guest": "", "super": s.JWT()}, id: map[string]string{}}
		for who, email := range map[string]string{"admin": demoLogins[0], "editor": demoLogins[1], "author": demoLogins[2]} {
			a := p.ok("guest", "POST", "/api/collections/staff/auth-with-password", obj{"identity": email, "password": demoPassword})
			p.token[who], p.id[who] = a.str("token"), a.json()["record"].(obj)["id"].(string)
		}
		m := newPressMCP(p)
		p.reset()
		demoTools(m)
		demoConnections(m)
		demoRevoked(m)
		demoMCPLimits(m)
		demoMCPShares(m)
	})
}

// demoTools: a demo's logins can use the kit's tools and the skill over /mcp, and nothing that isn't within its limits.
func demoTools(m *pressMCP) {
	if r := m.did("admin", "press_get_site", obj{}); r["demo"] == nil {
		m.Errorf("the site doesn't say it's a demo: %v", r)
	}
	if text, no := m.tool("editor", "mcp_read_skill", obj{"skill": "pocketpress"}); no {
		m.Errorf("the skill: %s", text)
	}
	m.did("admin", "press_set_menu", obj{"items": []any{obj{"page": "blog"}}})
	m.did("editor", "press_publish_content", asRead("post", m.did("author", "press_create_post", obj{"title": "Mine", "markdown": "x"})))
	m.refused("editor", "press_create_post", obj{"title": "Long", "markdown": strings.Repeat("x", 50001)}, "50000")
	large := obj{"name": "a.png", "base64": base64.StdEncoding.EncodeToString(append(slices.Clone(dot), make([]byte, 2<<20)...))}
	m.refused("editor", "press_add_picture", obj{"file": large, "alt": "x"}, "2 MB")

	// the tools that aren't requests to the API
	for _, name := range m.tools("editor") {
		if strings.HasPrefix(name, "press_") || strings.HasPrefix(name, "pb_") || name == "mcp_read_skill" {
			continue
		}
		m.want(name, m.rpc("editor", "tools/call", obj{"name": name, "arguments": obj{}}), 403)
	}
	for _, body := range []string{
		`{"jsonrpc":"2.0","id":1,"method":"ping","Method":"tools/call","params":{"name":"remote_whoami"}}`,
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"press_get_site","NAME":"remote_whoami"}}`,
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"press_get_site"},"Params":{"name":"remote_whoami"}}`,
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"press_get_site"},"params":{"name":"remote_whoami"}}`,
		`[{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"remote_whoami"}}]`,
	} {
		if a, _ := m.send("POST", "/mcp", m.token["editor"], "application/json", []byte(body)); a.code < 400 {
			m.Errorf("%s: %s", body, a)
		}
	}
	for _, kind := range []string{"text/plain", "application/x-www-form-urlencoded", ""} {
		a, _ := m.send("POST", "/mcp", m.token["editor"], kind, []byte(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"remote_whoami"}}`))
		m.want("sent as "+kind, a, 403)
	}
	// PocketBase's own tools are requests, which the demo refuses as from anywhere else
	for name, args := range map[string]obj{
		"pb_update_record":          {"collection": "staff", "id": m.id["editor"], "data": obj{"name": "Mole"}},
		"pb_create_record":          {"collection": "users", "data": obj{"email": "a@example.com", "password": "12345678", "passwordConfirm": "12345678"}},
		"pb_request_password_reset": {"collection": "staff", "email": demoLogins[1]},
		"pb_run_batch":              {"requests": []any{obj{"method": "POST", "url": posts, "body": obj{"title": "x", "status": "draft"}}}},
	} {
		m.refused("editor", name, args, "demo")
	}
	m.want("signed out", m.rpc("guest", "tools/list", obj{}), 401)
}

// demoConnections: an MCP client signs in as a login until the next reset. No other token is given out.
func demoConnections(m *pressMCP) {
	const tokens, codes, clients = "/api/collections/_api_tokens_tokens/records", "/api/collections/_oauth_server_codes/records", "/api/collections/_oauth_server_clients/records"
	total := func(path string) float64 { return m.ok("super", "GET", path, nil).json()["totalItems"].(float64) }
	a, t := m.connect(demoLogins[1])
	if a.code != 200 || t["access_token"] == nil {
		m.Fatalf("connect: %s", a)
	}
	if n, _ := t["expires_in"].(float64); n <= 0 || n > 3601 {
		m.Errorf("the token lasts %v seconds", t["expires_in"])
	}
	m.token["client"] = "Bearer " + t["access_token"].(string)
	m.did("client", "press_create_post", obj{"title": "From a client", "markdown": "x"})
	if a := m.do("client", "GET", posts, nil); a.code < 400 {
		m.Errorf("the token works outside /mcp: %s", a)
	}
	client := m.ok("super", "GET", clients+"?sort=-created", nil).json()["items"].([]any)[0].(obj)["client_id"].(string)
	refresh := func(token any) answer {
		a, _ := m.send("POST", "/api/_c/oauth/v1/token", "", "application/x-www-form-urlencoded", []byte(url.Values{"grant_type": {"refresh_token"},
			"refresh_token": {token.(string)}, "client_id": {client}}.Encode()))
		return a
	}
	again := refresh(t["refresh_token"])
	m.want("a refresh", again, 200)
	if n, _ := again.json()["expires_in"].(float64); n <= 0 || n > 3601 {
		m.Errorf("a refreshed token lasts %v seconds", n)
	}

	for _, who := range []string{"author", "editor", "admin", "guest"} {
		if a := m.do(who, "POST", "/api/_c/api-tokens/v1", obj{"name": "x"}); a.code < 400 {
			m.Errorf("%s makes an API token: %s", who, a)
		}
	}
	if a, t := m.connectAs("users", "reader@example.com"); t != nil || !strings.Contains(string(a.body), "only connects MCP clients") {
		m.Errorf("the reader connects a client: %s", a)
	}
	m.ok("super", "POST", "/api/_c/api-tokens/v1", obj{"name": "mine"})
	// a sign-in with a code that nobody answers
	if a, _ := m.send("POST", "/api/_c/oauth/v1/device", "", "application/x-www-form-urlencoded", []byte(url.Values{"client_id": {client}}.Encode())); a.code != 200 {
		m.Errorf("a device sign-in: %s", a)
	}
	m.reset()
	m.want("the client after a reset", m.rpc("client", "ping", obj{}), 401)
	for _, token := range []any{t["refresh_token"], again.json()["refresh_token"]} {
		if a := refresh(token); a.code < 400 {
			m.Errorf("a refresh token outlives the reset: %s", a)
		}
	}
	if a, b, c := total(tokens), total(codes), total(clients); a != 1 || b != 0 || c != 0 {
		m.Errorf("after a reset: %v tokens, %v codes and %v clients, want the superuser's token", a, b, c)
	}
}

// demoRevoked: a token counts until the reset, also when it's signed out again.
func demoRevoked(m *pressMCP) {
	m.reset()
	_, t := m.connect(demoLogins[2])
	client := m.ok("super", "GET", "/api/collections/_oauth_server_clients/records?sort=-created", nil).json()["items"].([]any)[0].(obj)["client_id"].(string)
	form := func(path string, v url.Values) answer {
		v.Set("client_id", client)
		a, _ := m.send("POST", "/api/_c/oauth/v1/"+path, "", "application/x-www-form-urlencoded", []byte(v.Encode()))
		return a
	}
	n := 1
	for ; n < 60; n++ {
		a := form("token", url.Values{"grant_type": {"refresh_token"}, "refresh_token": {t["refresh_token"].(string)}})
		if a.code != 200 {
			break
		}
		m.want("signing out", form("revoke", url.Values{"token": {a.str("access_token")}}), 200)
	}
	if n != 40 {
		m.Errorf("one login got %d tokens, each signed out again, want 40", n)
	}
	if _, t := m.connect(demoLogins[1]); t["access_token"] == nil {
		m.Error("another login can't connect after that")
	}
	m.reset()
	if _, t := m.connect(demoLogins[2]); t["access_token"] == nil {
		m.Error("the login can't connect after a reset")
	}
}

// demoMCPLimits: posts, clients and sign-ins have an end.
func demoMCPLimits(m *pressMCP) {
	m.ok("super", "PATCH", "/api/settings", obj{"trustedProxy": obj{"headers": []string{"X-Forwarded-For"}}})
	defer m.ok("super", "PATCH", "/api/settings", obj{"trustedProxy": obj{"headers": []string{}}})
	m.reset()
	total, _ := m.ok("super", "GET", posts+"?perPage=1", nil).json()["totalItems"].(float64)
	full := 0
	for i := range 105 {
		if text, no := m.tool("editor", "press_create_post", obj{"title": fmt.Sprint("Many ", i), "markdown": "x"}); no {
			if !strings.Contains(text, "keeps up to 100 posts") {
				m.Fatalf("post %d: %s", i, text)
			}
			full++
		}
	}
	if want := 5 + int(total); full != want {
		m.Errorf("%d of 105 posts were refused, want %d", full, want)
	}
	var last answer
	n := 0
	for ; n < 120; n++ {
		m.ip = fmt.Sprint("203.0.113.", 200+n/10) // one visitor may register 10
		last, _ = m.send("POST", "/api/_c/oauth/v1/register", "", "application/json", []byte(`{"client_name":"Test","redirect_uris":["http://127.0.0.1/cb"],"token_endpoint_auth_method":"none"}`))
		if last.code != 201 {
			break
		}
	}
	if n != 100 || last.code >= 500 {
		m.Errorf("%d clients registered, then %s", n, last)
	}
	m.ip = ""
	m.reset()
	if a, t := m.connect(demoLogins[2]); a.code != 200 || t["access_token"] == nil {
		m.Errorf("a client after a reset: %s", a)
	}
}

// demoMCPShares: what one visitor's MCP clients leave has an end, and so has what everyone's do with one login. The next
// reset removes all of it.
func demoMCPShares(m *pressMCP) {
	const tokens, codes, clients = "/api/collections/_api_tokens_tokens/records", "/api/collections/_oauth_server_codes/records", "/api/collections/_oauth_server_clients/records"
	m.ok("super", "PATCH", "/api/settings", obj{"trustedProxy": obj{"headers": []string{"X-Forwarded-For"}}})
	defer m.ok("super", "PATCH", "/api/settings", obj{"trustedProxy": obj{"headers": []string{}}})
	m.reset()
	staff := m.ok("super", "GET", "/api/collections/staff", nil).str("id")
	rows := func() (n [3]float64) {
		for i, path := range []string{tokens + "?filter=" + url.QueryEscape(`owner_collection="`+staff+`"`), codes + "?filter=" + url.QueryEscape(`owner_collection="`+staff+`"`), clients} {
			n[i], _ = m.ok("super", "GET", path, nil).json()["totalItems"].(float64)
		}
		return n
	}
	visit := func(ip, email string, times int) (connected int, last answer) {
		m.ip = ip
		defer func() { m.ip = "" }()
		for range times {
			a, t := m.connect(email)
			if a.code == 200 && t["access_token"] != nil {
				connected++
			}
			last = a
		}
		return connected, last
	}
	editor, author := demoLogins[1], demoLogins[2]
	if n, last := visit("203.0.113.20", editor, 12); n != 10 || last.code != 429 {
		m.Errorf("one visitor connects 12 clients: %d, then %s", n, last)
	}
	if n, _ := visit("203.0.113.21", editor, 1); n != 1 {
		m.Error("another visitor can't connect after the first one used its share")
	}
	for i := range 4 {
		visit(fmt.Sprintf("203.0.113.%d", 30+i), editor, 10)
	}
	if n := rows(); n[0] != 40 || n[1] > 60 || n[2] > 100 {
		m.Errorf("one login's clients leave %v tokens, codes and clients, want 40 tokens", n)
	}
	if n, _ := visit("203.0.113.40", author, 1); n != 1 {
		m.Error("the other logins can't connect when one is full")
	}

	// a refresh is a new token, so it counts as one
	a, t := m.connect(author)
	if a.code != 200 {
		m.Fatalf("connect: %s", a)
	}
	client := m.ok("super", "GET", clients+"?sort=-created", nil).json()["items"].([]any)[0].(obj)["client_id"].(string)
	m.ip = "203.0.113.41"
	refreshed := 0
	for range 15 {
		a, _ := m.send("POST", "/api/_c/oauth/v1/token", "", "application/x-www-form-urlencoded", []byte(url.Values{"grant_type": {"refresh_token"},
			"refresh_token": {t["refresh_token"].(string)}, "client_id": {client}}.Encode()))
		if a.code == 200 {
			refreshed++
		} else if a.code != 429 {
			m.Errorf("a refresh too many: %s", a)
		}
	}
	if refreshed != 10 {
		m.Errorf("one visitor refreshed %d times, want 10", refreshed)
	}

	// what a tool saves counts against the visitor who calls it
	long, saved, last := strings.Repeat("x ", 24000), 0, ""
	for range 320 {
		text, no := m.tool("admin", "press_update_page", obj{"id": "stockpage000003", "updated": m.did("admin", "press_get_content", obj{"type": "page", "id": "stockpage000003"})["updated"], "markdown": long})
		if last = text; no {
			break
		}
		saved++
	}
	if saved < 50 || saved > 300 || !strings.Contains(last, "share") {
		m.Errorf("one visitor's client saved a long page %d times, then: %.200s", saved, last)
	}
	m.ip = ""

	m.reset()
	if n := rows(); n != [3]float64{} {
		m.Errorf("after a reset: %v tokens, codes and clients of the logins are left", n)
	}
	if n, last := visit("203.0.113.20", editor, 1); n != 1 {
		m.Errorf("the first visitor after a reset: %s", last)
	}
}
