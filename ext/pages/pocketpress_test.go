package pages_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"maps"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"pocketone.dev/ext/extkit/modetest"
)

// PocketPress (starters/pocketpress), run as a real app and asked over HTTP, mostly straight at the API: who may do what
// is in its API rules and hooks, and the dashboard's screens only save through them.

const pressDir = "starters/pocketpress"

// pressMerged is whether every part of the kit is in this branch. Until then a check of a part that isn't here yet is
// skipped, by name. TestPocketPressParts fails when everything is here and this still says false; from then on a missing
// part is a failure.
const pressMerged = true

var pressParts = []string{
	"pb_hooks/pocketpress/render.ts",
	"pb_hooks/pocketpress/site.ts",
	"pb_hooks/pocketpress/preview.ts",
	"pb_hooks/pocketpress/seed.ts",
	"pb_pages/blog",
	"pb_pages/_superdash/media",
}

func havePart(part string) bool {
	_, err := os.Stat(filepath.Join(pressDir, part))
	return err == nil
}

// needs skips a check of parts that aren't written yet.
func needs(t *testing.T, parts ...string) {
	t.Helper()
	for _, part := range parts {
		if !slices.Contains(pressParts, part) {
			t.Fatalf("%s isn't in pressParts", part)
		}
		if havePart(part) {
			continue
		}
		if pressMerged {
			t.Fatalf("the kit has no %s", part)
		}
		t.Skipf("PENDING: needs %s", part)
	}
}

func TestPocketPressParts(t *testing.T) {
	var missing []string
	for _, part := range pressParts {
		if !havePart(part) {
			missing = append(missing, part)
		}
	}
	if len(missing) == 0 && !pressMerged {
		t.Fatal("every part of PocketPress is here: set pressMerged to true, so none of its checks can be skipped")
	}
	if pressMerged && len(missing) > 0 {
		t.Fatalf("the kit has no %s", strings.Join(missing, ", "))
	}
}

// pressProbe is a page only these tests add: it hands what's posted to the kit's shared modules.
const pressProbe = `export const get = (ctx) => ctx.res.json({ result: require(__hooks + '/pocketpress/demo').demoMode() })
export function post(ctx) {
  const { module, call, args } = ctx.req.body()
  const m = module === 'kv' ? null : require(__hooks + '/pocketpress/' + module)
  const app = ctx.app
  const result = module === 'render' ? m.renderBody(args[0], { app, demo: !!args[1] })
    : module === 'preview' ? m[call](app, ...args)
    : module === 'demo' && call === 'reset' ? (m.reset(app), 'reset')
    : module === 'kv' ? $kv[call](...args) ?? null
    : m[call](...args)
  ctx.res.json({ result })
}
`

// pressSlow is a hook only these tests add, which runs before the kit's: a request that changes a post called Slow waits
// between loading the post and saving it.
const pressSlow = `const slow = (e) => {
  if (e.record.original().getString('title') === 'Slow' && !e.hasSuperuserAuth() && e.request.header.get('X-Forwarded-For')) sleep(700)
  return e.next()
}
onRecordUpdateRequest(slow, 'posts')
onRecordDeleteRequest(slow, 'posts')
`

const (
	pressPassword = "press-password-1"
	pressSite     = "/api/collections/site/records/pocketpresssite"
	posts         = "/api/collections/posts/records"
	pressPages    = "/api/collections/pages/records"
	media         = "/api/collections/media/records"
	staff         = "/api/collections/staff/records"
	roles         = "/api/collections/_roles_roles/records"

	draftSecret = "zqdraftsecret" // only in another author's draft
	pageSecret  = "zqpagesecret"  // only in a draft page
	mailSecret  = "zqmail"        // in the addresses of the other staff
)

// press is a running PocketPress with an account of each kind: guest (nobody), member (an account in users, which anyone
// can make), super, and staff: author, other (a second author), editor and admin with the kit's roles, one with no role
// (none), and three with roles a superuser made: pager has only pages, free publishes their own posts, and helper edits
// everyone's posts and publishes none.
type press struct {
	*testing.T
	s     *modetest.Site
	token map[string]string
	id    map[string]string
	role  map[string]string // the ids of the roles, by name
	pool  *http.Client      // a few connections, used again
	ip    string            // the X-Forwarded-For header, when there is one
}

// pool is a site's client that keeps up to 8 connections open.
func pool(t *testing.T, s *modetest.Site) *http.Client {
	c := *s.Client()
	transport := c.Transport.(*http.Transport).Clone()
	transport.DisableKeepAlives, transport.MaxConnsPerHost, transport.MaxIdleConnsPerHost = false, 8, 8
	c.Transport = transport
	t.Cleanup(transport.CloseIdleConnections)
	return &c
}

// from is the same app asked by a visitor at another address.
func (p *press) from(ip string) *press { q := *p; q.ip = ip; return &q }

// send sends a request over the pool.
func (p *press) send(who, method, path, ctype string, body io.Reader) answer {
	p.Helper()
	req, err := http.NewRequest(method, p.s.URL+path, body)
	if err != nil {
		p.Fatal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", ctype)
	}
	if p.token[who] != "" {
		req.Header.Set("Authorization", p.token[who])
	}
	if p.ip != "" {
		req.Header.Set("X-Forwarded-For", p.ip)
	}
	res, err := p.pool.Do(req)
	if err != nil {
		p.Fatal(err)
	}
	defer res.Body.Close()
	out, _ := io.ReadAll(res.Body)
	if res.StatusCode >= 500 {
		p.Fatalf("%s: %s %s: %d %.400s", who, method, path, res.StatusCode, out)
	}
	return answer{res.StatusCode, out}
}

// The staff, each with one role or none.
var pressStaff = []struct{ who, name, role, email string }{
	{"author", "Ann", "author", "author@press.example.com"},
	{"other", "Olu", "author", mailSecret + "-a@press.example.com"},
	{"editor", "Eve", "editor", mailSecret + "-b@press.example.com"},
	{"admin", "Abe", "admin", mailSecret + "-c@press.example.com"},
	{"pager", "Pat", "pager", mailSecret + "-d@press.example.com"},
	{"free", "Flo", "free", mailSecret + "-e@press.example.com"},
	{"helper", "Hal", "helper", mailSecret + "-f@press.example.com"},
	{"none", "Nia", "", mailSecret + "-g@press.example.com"},
}

// mail is the address of one of the staff.
func mail(who string) string {
	for _, a := range pressStaff {
		if a.who == who {
			return a.email
		}
	}
	panic("nobody is called " + who)
}

func newPress(t *testing.T, s *modetest.Site) *press {
	t.Helper()
	p := &press{T: t, s: s, pool: pool(t, s), token: map[string]string{"guest": "", "super": s.JWT()}, id: map[string]string{}, role: map[string]string{}}
	for name, has := range map[string][]string{"pager": {"pages"}, "free": {"posts:own", "posts:publish"}, "helper": {"posts:all"}} {
		p.add(roles, map[string]any{"name": name, "label": name, "scopes": has})
	}
	items, _ := p.ok("super", "GET", roles+"?perPage=200", nil).json()["items"].([]any)
	for _, r := range items {
		p.role[r.(map[string]any)["name"].(string)] = r.(map[string]any)["id"].(string)
	}
	add := func(collection, who, email string, more map[string]any) {
		body := map[string]any{"email": email, "password": pressPassword, "passwordConfirm": pressPassword, "verified": true}
		maps.Copy(body, more)
		p.id[who] = p.ok("super", "POST", "/api/collections/"+collection+"/records", body).str("id")
		p.token[who] = p.ok("guest", "POST", "/api/collections/"+collection+"/auth-with-password",
			map[string]any{"identity": email, "password": pressPassword}).str("token")
	}
	for _, a := range pressStaff {
		add("staff", a.who, a.email, map[string]any{"name": a.name, "roles": p.has(a.role)})
	}
	add("users", "member", "member@press.example.com", nil)
	return p
}

// has is the value of an account's roles: the one role, or none.
func (p *press) has(role string) []string {
	if role == "" {
		return []string{}
	}
	if p.role[role] == "" {
		p.Fatalf("no role is called %q", role)
	}
	return []string{p.role[role]}
}

// at is the same app for a subtest.
func (p *press) at(t *testing.T) *press { q := *p; q.T = t; return &q }

type answer struct {
	code int
	body []byte
}

func (a answer) json() map[string]any {
	m := map[string]any{}
	_ = json.Unmarshal(a.body, &m)
	return m
}
func (a answer) str(field string) string { v, _ := a.json()[field].(string); return v }

// field is whether an answer says what's wrong with one field.
func (a answer) field(name string) bool {
	data, _ := a.json()["data"].(map[string]any)
	return data[name] != nil
}

func (a answer) String() string { return fmt.Sprintf("%d %.400s", a.code, a.body) }

func (p *press) do(who, method, path string, body any) answer {
	p.Helper()
	if _, ok := p.token[who]; !ok {
		p.Fatalf("nobody is called %q", who)
	}
	switch b := body.(type) {
	case nil:
		return p.send(who, method, path, "", nil)
	case string:
		return p.send(who, method, path, "application/json", strings.NewReader(b))
	default:
		sent, err := json.Marshal(b)
		if err != nil {
			p.Fatal(err)
		}
		return p.send(who, method, path, "application/json", bytes.NewReader(sent))
	}
}

func (p *press) ok(who, method, path string, body any) answer {
	p.Helper()
	a := p.do(who, method, path, body)
	if a.code != 200 {
		p.Fatalf("%s: %s %s: %s", who, method, path, a)
	}
	return a
}

func (p *press) want(what string, a answer, code int) {
	p.Helper()
	if a.code != code {
		p.Errorf("%s: %s, want %d", what, a, code)
	}
}

// form sends multipart/form-data. A file goes in the input "file".
func (p *press) form(who, method, path string, fields map[string]string, name string, file []byte) answer {
	p.Helper()
	var b bytes.Buffer
	w := multipart.NewWriter(&b)
	for k, v := range fields {
		_ = w.WriteField(k, v)
	}
	if name != "" {
		part, _ := w.CreateFormFile("file", name)
		_, _ = part.Write(file)
	}
	w.Close()
	return p.send(who, method, path, w.FormDataContentType(), &b)
}

func (p *press) batch(who string, requests ...map[string]any) answer {
	p.Helper()
	return p.do(who, "POST", "/api/batch", map[string]any{"requests": requests})
}

func call(method, url string, body map[string]any) map[string]any {
	return map[string]any{"method": method, "url": url, "body": body}
}

// add makes a record as the superuser and returns its id.
func (p *press) add(path string, body map[string]any) string {
	p.Helper()
	return p.ok("super", "POST", path, body).str("id")
}

func (p *press) picture(uploadedBy string) string {
	p.Helper()
	a := p.form("super", "POST", media, map[string]string{"uploaded_by": uploadedBy, "alt": "A dot"}, "dot.png", dot)
	if a.code != 200 {
		p.Fatalf("upload: %s", a)
	}
	return a.str("id")
}

var dot, _ = base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==")

func with(base map[string]any, more map[string]any) map[string]any {
	m := maps.Clone(base)
	maps.Copy(m, more)
	return m
}

// The blocks of a body, short enough to read in a table.
type obj = map[string]any

func doc(blocks ...any) obj { return obj{"type": "doc", "content": blocks} }
func text(s string) obj     { return obj{"type": "text", "text": s} }
func para(s string) obj     { return obj{"type": "paragraph", "content": []any{text(s)}} }
func link(href any) obj {
	return obj{"type": "paragraph", "content": []any{obj{"type": "text", "text": "here", "marks": []any{obj{"type": "link", "attrs": obj{"href": href}}}}}}
}
func button(href any) obj { return obj{"type": "button", "attrs": obj{"label": "Go", "href": href}} }
func image(src any) obj   { return obj{"type": "image", "attrs": obj{"src": src}} }

// quotes is n blockquotes inside each other.
func quotes(n int) any {
	var b any = para("deep")
	for range n {
		b = obj{"type": "blockquote", "content": []any{b}}
	}
	return b
}

func TestPocketPress(t *testing.T) {
	t.Parallel()
	modetest.Bin(t)
	// Production, as visitors get it: a dev app tells every crawler to stay away, as a demo does.
	modetest.Run(t, modetest.Topology{Instances: []modetest.Inst{
		{ID: "press", From: createStarter(t, "pocketpress"), Files: map[string]string{"pb_pages/press-probe.ts": pressProbe, "pb_hooks/aa-slow.pb.ts": pressSlow}, Production: true},
	}}, []modetest.Mode{modetest.Single}, func(t *testing.T, w *modetest.World) {
		p := newPress(t, w.Instance("press"))
		p.ok("super", "PATCH", "/api/settings", map[string]any{"batch": map[string]any{"enabled": true, "maxRequests": 50, "timeout": 5}})
		for _, c := range []struct {
			name string
			run  func(*press)
		}{
			{"Roles", pressRoles},
			{"Scopes", pressScopes},
			{"Publish", pressPublish},
			{"Races", pressRaces},
			{"Accounts", pressAccounts},
			{"Leaks", pressLeaks},
			{"Bodies", pressBodies},
			{"Pictures", pressPictures},
			{"Hooks", pressHooks},
			{"Superdash", pressSuperdash},
			{"Classic", pressClassic},
			{"PostsForm", pressPostsForm},
			{"Combinations", pressCombinations},
			{"SiteScreens", pressSiteScreens},
			{"Site", pressPublicSite},
			{"Render", pressRender},
			{"Preview", pressPreview},
			{"DemoOff", pressDemoOff},
		} {
			t.Run(c.name, func(t *testing.T) { c.run(p.at(t)) })
		}
		t.Run("RolesOff", func(t *testing.T) {
			p := p.at(t)
			draft := p.add(posts, map[string]any{"title": "Kept", "status": "draft", "author": p.id["author"]})
			w.Update("press", func(in *modetest.Inst) {
				in.Extensions = map[string]any{"roles": map[string]any{"enabled": false}}
			})
			pressRolesOff(p, draft)
			commentRolesOff(p)
			// without the scopes extension the rules have nobody's scopes to read
			w.Update("press", func(in *modetest.Inst) {
				in.Extensions = map[string]any{"scopes": map[string]any{"enabled": false}, "roles": map[string]any{"enabled": false}}
			})
			pressRolesOff(p, draft)
		})
	})
}

// TestPocketPressNeedsRoles: a first start without the roles extension stops, and says why.
func TestPocketPressNeedsRoles(t *testing.T) {
	t.Parallel()
	app := createStarter(t, "pocketpress")
	modetest.WriteFile(t, filepath.Join(app, "pocketone.yaml"), "roles: {enabled: false}\n")
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	run := func(args ...string) (string, error) {
		out, err := modetest.Command(ctx, t, app, modetest.Env(t), append(args, "--dir", "./pb_data")...).CombinedOutput()
		return string(out), err
	}
	first, _ := run("superuser", "upsert", modetest.SuperuserEmail, modetest.SuperuserPassword)
	out, err := run("serve", "--http", "127.0.0.1:0")
	if err == nil || ctx.Err() != nil || !strings.Contains(out, "PocketPress needs the roles and scopes extensions") {
		t.Errorf("a first start without roles: %v\n%s\n%s", err, first, out)
	}
}

// pressRolesOff: the app started with roles, and runs without them now. Superusers go on, and nobody else can do a thing.
func pressRolesOff(p *press, draft string) {
	root := signIn(p.T, p.s, modetest.SuperuserEmail, modetest.SuperuserPassword)
	page := func(path string, c *http.Cookie) (int, string) {
		req, _ := http.NewRequest("GET", p.s.URL+path, nil)
		req.AddCookie(c)
		res, err := p.pool.Do(req)
		if err != nil {
			p.Fatal(err)
		}
		defer res.Body.Close()
		out, _ := io.ReadAll(res.Body)
		return res.StatusCode, string(out)
	}
	screens := []string{"/_/posts/", "/_/posts/" + draft + "/", "/_/pages/", "/_/media/", "/_/site/"}
	for _, path := range screens {
		if code, out := page(path, root); code != 200 {
			p.Errorf("a superuser opens %s: %d %.300s", path, code, out)
		}
	}
	p.ok("super", "PATCH", posts+"/"+draft, map[string]any{"title": "Saved without roles"})
	made := p.ok("super", "POST", posts, map[string]any{"title": "Made without roles", "status": "published"}).str("id")
	p.ok("super", "PATCH", posts+"/"+made, map[string]any{"excerpt": "Changed"})
	p.want("a superuser deletes", p.do("super", "DELETE", posts+"/"+made, nil), 204)
	picture := p.form("super", "POST", media, nil, "dot.png", dot)
	p.want("a superuser uploads", picture, 200)
	p.ok("super", "PATCH", media+"/"+picture.str("id"), map[string]any{"alt": "A dot"})
	pageID := p.ok("super", "POST", pressPages, map[string]any{"title": "Without roles", "status": "draft"}).str("id")

	for _, a := range pressStaff {
		if c := signIn(p.T, p.s, a.email, pressPassword); c != nil {
			for _, path := range screens {
				if code, _ := page(path, c); code == 200 {
					p.Errorf("%s opens %s", a.who, path)
				}
			}
			if got := p.dashboardUpload("/_/media/upload", c, "dot.png", dot); got.code < 400 {
				p.Errorf("%s uploads in the dashboard: %s", a.who, got)
			}
		}
		for what, got := range map[string]answer{
			"reads a draft":        p.do(a.who, "GET", posts+"/"+draft, nil),
			"writes a post":        p.do(a.who, "POST", posts, map[string]any{"title": "No", "status": "draft", "author": p.id[a.who]}),
			"changes a post":       p.do(a.who, "PATCH", posts+"/"+draft, map[string]any{"title": "No"}),
			"deletes a post":       p.do(a.who, "DELETE", posts+"/"+draft, nil),
			"uploads":              p.form(a.who, "POST", media, map[string]string{"uploaded_by": p.id[a.who]}, "dot.png", dot),
			"changes a picture":    p.do(a.who, "PATCH", media+"/"+picture.str("id"), map[string]any{"alt": "No"}),
			"deletes a picture":    p.do(a.who, "DELETE", media+"/"+picture.str("id"), nil),
			"writes a page":        p.do(a.who, "POST", pressPages, map[string]any{"title": "No", "status": "draft"}),
			"deletes a page":       p.do(a.who, "DELETE", pressPages+"/"+pageID, nil),
			"changes the settings": p.do(a.who, "PATCH", "/api/collections/site/records/pocketpresssite", map[string]any{"name": "No"}),
			"writes in a batch": p.do(a.who, "POST", "/api/batch", map[string]any{"requests": []any{
				map[string]any{"method": "PATCH", "url": posts + "/" + draft, "body": map[string]any{"title": "No"}},
			}}),
		} {
			if got.code < 400 {
				p.Errorf("%s %s: %s", a.who, what, got)
			}
		}
		if got := p.do(a.who, "GET", staff, nil); !strings.Contains(string(got.body), `"totalItems":0`) {
			p.Errorf("%s lists the accounts: %s", a.who, got)
		}
	}
	if got := p.ok("super", "GET", posts+"/"+draft, nil).str("title"); got != "Saved without roles" {
		p.Errorf("the draft is called %q", got)
	}
	p.want("a visitor reads the blog", p.do("guest", "GET", "/blog", nil), 200)
}

// everybody is every kind of account.
var everybody = []string{"guest", "member", "none", "author", "other", "free", "helper", "editor", "pager", "admin", "super"}

// pressRoles is who may see, change and delete what, and who may add it.
func pressRoles(p *press) {
	// the statuses of view, update and delete; the last two are for who may do it but can't publish
	const no, see, all, closed = "404 404 404", "200 404 404", "200 200 204", "200 400 403"
	post := func(status, author string, more map[string]any) map[string]any {
		return with(map[string]any{"status": status, "author": p.id[author]}, more)
	}
	later := map[string]any{"published_at": "2099-01-01 00:00:00.000Z"}
	for _, k := range []struct {
		path, name string
		data       map[string]any
		rest       string            // for everyone who isn't named
		want       map[string]string // by who
	}{
		{posts, "draft", post("draft", "author", nil), no, map[string]string{"author": all, "helper": all}},
		{posts, "in review", post("review", "author", nil), no, map[string]string{"author": all, "helper": all}},
		{posts, "published", post("published", "author", nil), see, map[string]string{"author": closed, "helper": closed}},
		{posts, "scheduled", post("published", "author", later), no, map[string]string{"author": closed, "helper": closed}},
		{posts, "nobody's draft", post("draft", "", nil), no, map[string]string{"helper": all}},
		{posts, "free's draft", post("draft", "free", nil), no, map[string]string{"free": all, "helper": all}},
		{posts, "free's published", post("published", "free", nil), see, map[string]string{"free": all, "helper": closed}},
		{pressPages, "draft", map[string]any{"status": "draft"}, no, nil},
		{pressPages, "published", map[string]any{"status": "published"}, see, nil},
	} {
		change := map[string]any{"title": "Changed"}
		for _, who := range everybody {
			want, named := k.want[who]
			if !named {
				want = k.rest
			}
			if who == "super" || who == "admin" || (who == "editor" && k.path == posts) || (who == "pager" && k.path == pressPages) {
				want = all
			}
			id := p.add(k.path, with(k.data, map[string]any{"title": "Matrix " + k.name}))
			p.record(k.path, k.name, who, id, change, want)
			if left := p.do("super", "GET", k.path+"/"+id, nil).code == 200; left {
				p.do("super", "DELETE", k.path+"/"+id, nil)
			}
		}
	}
	for _, who := range everybody {
		want := map[string]string{"guest": no, "member": no, "none": no, "other": see, "free": see}[who]
		if want == "" {
			want = all
		}
		p.record(media, "a picture", who, p.picture(p.id["author"]), map[string]any{"alt": "Changed"}, want)
	}
	for _, who := range everybody {
		want := map[string]string{"guest": "404 403 403", "member": "404 403 403", "none": "404 403 403", "super": all}[who]
		if want == "" {
			want = "200 403 403"
		}
		id := p.add(staff, map[string]any{"email": who + "-sees@press.example.com", "password": pressPassword, "passwordConfirm": pressPassword, "name": "Someone", "roles": p.has("author")})
		p.record(staff, "an account", who, id, map[string]any{"name": "Changed"}, want)
		if who != "super" {
			p.do("super", "DELETE", staff+"/"+id, nil)
		}
	}
	for _, who := range []string{"author", "editor", "admin"} { // their own account too
		p.record(staff, "their own account", who, p.id[who], map[string]any{"name": "Changed"}, "200 403 403")
	}
	// the site's settings are for everyone to read; there's always the one record
	for _, who := range everybody {
		update := 404
		if who == "admin" || who == "pager" || who == "super" {
			update = 200
		}
		p.want(who+" reads the site", p.do(who, "GET", pressSite, nil), 200)
		p.want(who+" changes the site", p.do(who, "PATCH", pressSite, map[string]any{"tagline": "By " + who}), update)
		if who != "super" {
			p.want(who+" deletes the site", p.do(who, "DELETE", pressSite, nil), 403)
			p.want(who+" adds a site", p.do(who, "POST", "/api/collections/site/records", map[string]any{"name": "Two", "theme": "ink", "blog_label": "Blog"}), 403)
		}
	}

	// adding
	create := func(what, path, who string, body map[string]any, want int) {
		p.Helper()
		p.want(who+" adds "+what, p.do(who, "POST", path, with(map[string]any{"title": "Added"}, body)), want)
	}
	for _, who := range []string{"guest", "member", "none"} {
		create("a draft", posts, who, map[string]any{"status": "draft"}, 400)
		create("a draft in an author's name", posts, who, post("draft", "author", nil), 400)
		create("a published post", posts, who, post("published", "author", nil), 400)
		create("a page", pressPages, who, map[string]any{"status": "draft"}, 400)
	}
	create("a draft", posts, "author", post("draft", "author", nil), 200)
	create("a post in review", posts, "author", post("review", "author", nil), 200)
	create("a published post", posts, "author", post("published", "author", nil), 400)
	create("a draft in another's name", posts, "author", post("draft", "other", nil), 400)
	create("a draft in nobody's name", posts, "author", map[string]any{"status": "draft"}, 400)
	for _, who := range []string{"author", "free", "helper", "editor"} {
		create("a page", pressPages, who, map[string]any{"status": "draft"}, 400)
	}
	create("a published post", posts, "free", post("published", "free", nil), 200)
	create("a published post in another's name", posts, "free", post("published", "author", nil), 400)
	create("a draft in another's name", posts, "helper", post("draft", "other", nil), 200)
	create("a published post", posts, "helper", post("published", "helper", nil), 400)
	create("a draft", posts, "pager", post("draft", "pager", nil), 400)
	for _, who := range []string{"editor", "admin", "super"} {
		create("a draft in another's name", posts, who, post("draft", "other", nil), 200)
		create("a published post", posts, who, post("published", "author", nil), 200)
	}
	for _, who := range []string{"pager", "admin", "super"} {
		create("a draft page", pressPages, who, map[string]any{"status": "draft"}, 200)
		create("a published page", pressPages, who, map[string]any{"status": "published"}, 200)
	}
	for _, c := range []struct {
		who, name string
		want      int
	}{{"guest", "author", 400}, {"member", "author", 400}, {"author", "author", 200}, {"author", "other", 400}, {"author", "", 400}, {"editor", "editor", 200}, {"editor", "author", 400}, {"pager", "pager", 200}, {"none", "none", 400}, {"super", "author", 200}} {
		p.want(c.who+" uploads as "+c.name, p.form(c.who, "POST", media, map[string]string{"uploaded_by": p.id[c.name]}, "dot.png", dot), c.want)
	}
}

// record checks one record for one person: whether a list has it, and the statuses of view, update and delete.
func (p *press) record(path, kind, who, id string, change map[string]any, want string) {
	p.Helper()
	what := fmt.Sprintf("%s: %s (%s)", who, kind, strings.Split(path, "/")[3])
	var view, update, remove int
	if _, err := fmt.Sscan(want, &view, &update, &remove); err != nil {
		p.Fatal(err)
	}
	list := p.do(who, "GET", path+"?filter="+url.QueryEscape(`id="`+id+`"`), nil)
	if n, _ := list.json()["totalItems"].(float64); list.code != 200 || (n == 1) != (view == 200) {
		p.Errorf("%s: the list says %s, a view should be %d", what, list, view)
	}
	p.want(what+": view", p.do(who, "GET", path+"/"+id, nil), view)
	p.want(what+": update", p.do(who, "PATCH", path+"/"+id, change), update)
	p.want(what+": delete", p.do(who, "DELETE", path+"/"+id, nil), remove)
}

// pressScopes: what a role may do can change, and so can who has it. Both count from the next request, also for
// someone who is signed in.
func pressScopes(p *press) {
	t, s := p.T, p.s
	set := func(who string, names ...string) {
		t.Helper()
		ids := []string{}
		for _, name := range names {
			ids = append(ids, p.has(name)...)
		}
		p.ok("super", "PATCH", staff+"/"+p.id[who], map[string]any{"roles": ids})
	}
	session := signIn(t, s, mail("editor"), pressPassword)
	id := p.add(posts, map[string]any{"title": "Whose", "status": "draft", "author": p.id["other"]})
	// what the editor's account gets now, over the API and in the dashboard
	now := func(what string, api, screen, pages int) {
		t.Helper()
		p.want(what+": the API", p.do("editor", "PATCH", posts+"/"+id, map[string]any{"title": "Whose"}), api)
		p.want(what+": the site over the API", p.do("editor", "PATCH", pressSite, map[string]any{"tagline": "x"}), pages)
		if a := pageGet(t, s, "/_/posts/"+id, session); a.code != screen {
			t.Errorf("%s: the screen: %d, want %d", what, a.code, screen)
		}
		if a := pageGet(t, s, "/_/pages/", session); a.code != pages {
			t.Errorf("%s: Pages: %d, want %d", what, a.code, pages)
		}
	}
	now("an editor", 200, 200, 404)
	set("editor")
	now("with no role", 404, 404, 404)
	set("editor", "author")
	now("as an author", 404, 404, 404)
	set("editor", "author", "pager")
	now("with two roles", 404, 404, 200)
	set("editor", "helper", "free") // together, what the editor's role has
	now("with an editor's scopes from two roles", 200, 200, 404)
	p.want("publishing with a scope from each", p.do("editor", "PATCH", posts+"/"+id, map[string]any{"status": "published"}), 200)
	set("editor", "editor")
	now("an editor again", 200, 200, 404)

	// the role itself: authors who publish their own work, and no one else's
	role := roles + "/" + p.role["author"]
	was := p.ok("super", "GET", role, nil).json()["scopes"]
	mine := p.add(posts, map[string]any{"title": "Mine", "status": "draft", "author": p.id["author"]})
	theirs := p.add(posts, map[string]any{"title": "Theirs", "status": "draft", "author": p.id["other"]})
	publish := map[string]any{"status": "published"}
	p.want("an author publishes", p.do("author", "PATCH", posts+"/"+mine, publish), 400)
	p.ok("super", "PATCH", role, map[string]any{"scopes": []string{"posts:own", "posts:publish"}})
	p.want("an author with posts:publish publishes", p.do("author", "PATCH", posts+"/"+mine, publish), 200)
	p.want("and changes it", p.do("author", "PATCH", posts+"/"+mine, map[string]any{"title": "Mine still"}), 200)
	p.want("but not another's", p.do("author", "PATCH", posts+"/"+theirs, publish), 404)
	p.ok("super", "PATCH", role, map[string]any{"scopes": was})
	p.want("and without it again", p.do("author", "PATCH", posts+"/"+mine, map[string]any{"status": "draft"}), 400)
	p.want("nor deletes it", p.do("author", "DELETE", posts+"/"+mine, nil), 403)
}

// pressPublish is every way an author might publish a post, or make one somebody else's or their own.
func pressPublish(p *press) {
	me, them := p.id["author"], p.id["editor"]
	mine := map[string]any{"title": "Mine", "status": "draft", "author": me}
	theirs := p.add(posts, map[string]any{"title": "Theirs", "status": "draft", "author": p.id["other"]})

	changes := []map[string]any{
		{"status": "published"},
		{"status+": "published"},
		{"+status": "published"},
		{"status-": "draft", "status+": "published"},
		{"status": "draft", "status+": "published"},
		{"status": []any{"draft", "published"}},
		{"status": "published", "author": me},
		{"status": "published", "published_at": "2020-01-01 00:00:00.000Z"},
		{"status": "published", "collectionName": "pages", "@request.auth.roles": p.role["editor"]},
		{"author": them},
		{"author+": them},
		{"+author": them},
		{"author-": me},
		{"author-": me, "author+": them},
		{"author": []any{me, them}},
		{"author": ""},
		{"author": nil},
		{"author": them, "status": "published"},
	}
	unchanged := func(how string, change map[string]any, id string, a answer) {
		p.Helper()
		now := p.ok("super", "GET", posts+"/"+id, nil)
		if now.str("status") != "draft" || now.str("author") != me {
			p.Errorf("%s %v: the post is now %q by %q (the answer: %s)", how, change, now.str("status"), now.str("author"), a)
		}
	}
	for _, change := range changes {
		id := p.add(posts, mine)
		at := posts + "/" + id
		unchanged("PATCH", change, id, p.do("author", "PATCH", at, change))
		unchanged("batch update", change, id, p.batch("author", call("PATCH", at, change)))
		unchanged("batch upsert", change, id, p.batch("author", call("PUT", posts, with(change, map[string]any{"id": id}))))

		fields, plain := map[string]string{}, true
		for k, v := range change {
			switch v := v.(type) {
			case string:
				fields[k] = v
			case nil:
				fields[k] = ""
			default:
				plain = false
			}
		}
		if plain {
			unchanged("multipart", change, id, p.form("author", "PATCH", at, fields, "", nil))
		}
		payload, _ := json.Marshal(change)
		unchanged("multipart JSON", change, id, p.form("author", "PATCH", at, map[string]string{"@jsonPayload": string(payload)}, "", nil))

		// the same in a new post, which no answer may have made
		for how, send := range map[string]func(body map[string]any) answer{
			"POST":         func(b map[string]any) answer { return p.do("author", "POST", posts, b) },
			"batch create": func(b map[string]any) answer { return p.batch("author", call("POST", posts, b)) },
			"batch upsert of a new post": func(b map[string]any) answer {
				return p.batch("author", call("PUT", posts, with(b, map[string]any{"id": "newpost" + id[:8]})))
			},
		} {
			a := send(with(with(mine, map[string]any{"title": "Sneaked in"}), change))
			found := p.ok("super", "GET", posts+"?filter="+url.QueryEscape(`title="Sneaked in" && (status="published" || author!="`+me+`")`), nil)
			if n := found.json()["totalItems"]; n != 0.0 {
				p.Errorf("%s %v made a post it shouldn't (the answer: %s): %s", how, change, a, found)
			}
			p.clear(posts, `title="Sneaked in"`)
		}
	}

	// two steps in one transaction
	const fresh = "pressbatchpost1"
	a := p.batch("author", call("POST", posts, with(mine, map[string]any{"id": fresh})), call("PATCH", posts+"/"+fresh, map[string]any{"status": "published"}))
	p.want("draft and publish in one batch", a, 400)
	p.want("the batch's draft", p.do("super", "GET", posts+"/"+fresh, nil), 404)

	// somebody else's draft
	for how, a := range map[string]answer{
		"PATCH":        p.do("author", "PATCH", posts+"/"+theirs, map[string]any{"title": "Taken", "author": me}),
		"batch update": p.batch("author", call("PATCH", posts+"/"+theirs, map[string]any{"author": me})),
		"batch upsert": p.batch("author", call("PUT", posts, with(mine, map[string]any{"id": theirs}))),
		"create":       p.do("author", "POST", posts, with(mine, map[string]any{"id": theirs})),
		"multipart":    p.form("author", "PATCH", posts+"/"+theirs, map[string]string{"author": me}, "", nil),
	} {
		now := p.ok("super", "GET", posts+"/"+theirs, nil)
		if a.code < 400 || now.str("title") != "Theirs" || now.str("author") != p.id["other"] {
			p.Errorf("%s of another's draft: %s; it's now %s", how, a, now)
		}
	}
	if a := p.do("author", "PATCH", posts+"/"+p.add(posts, mine), map[string]any{"id": "someotherpost01"}); a.code == 200 && a.str("id") == "someotherpost01" {
		p.Errorf("a post's id changed: %s", a)
	}

	// what an author is told, and what they may do
	id := p.add(posts, mine)
	if a := p.do("author", "PATCH", posts+"/"+id, map[string]any{"status": "published"}); a.code != 400 || !a.field("status") {
		p.Errorf("an author publishes: %s, want 400 about status", a)
	}
	if a := p.do("author", "PATCH", posts+"/"+id, map[string]any{"author": them}); a.code != 400 || !a.field("author") {
		p.Errorf("an author reassigns: %s, want 400 about author", a)
	}
	p.want("send for review", p.do("author", "PATCH", posts+"/"+id, map[string]any{"status": "review"}), 200)
	p.want("the editor publishes", p.do("editor", "PATCH", posts+"/"+id, map[string]any{"status": "published"}), 200)
	for _, change := range []map[string]any{{"status": "draft"}, {"status": "review"}, {"status": "published"}, {"title": "Late"}, {"published_at": "2099-01-01 00:00:00.000Z"}} { // then it isn't theirs to change
		p.want(fmt.Sprintf("an author changes it with %v", change), p.do("author", "PATCH", posts+"/"+id, change), 400)
		p.want(fmt.Sprintf("a helper changes it with %v", change), p.do("helper", "PATCH", posts+"/"+id, change), 400)
		p.want("a batch does", p.batch("author", call("PUT", posts, with(change, map[string]any{"id": id}))), 400)
	}
	p.want("a batch deletes it", p.batch("author", map[string]any{"method": "DELETE", "url": posts + "/" + id}), 400)
	if now := p.ok("guest", "GET", posts+"/"+id, nil); now.str("title") != "Mine" {
		p.Errorf("a published post is now %s", now)
	}
}

// pressRaces: what an account may do to a post is decided by what the post is when it's saved, not when the request came.
func pressRaces(p *press) {
	slow := p.from("203.0.113.1") // the header is what makes the hook wait
	for name, c := range map[string]struct {
		who    string
		method string
		body   map[string]any
		change map[string]any // meanwhile, by a superuser
		want   int
	}{
		"an author's change and a publish":           {"author", "PATCH", map[string]any{"status": "review", "excerpt": "Unread"}, map[string]any{"status": "published"}, 400},
		"an author's text and a publish":             {"author", "PATCH", map[string]any{"excerpt": "Unread"}, map[string]any{"status": "published"}, 400},
		"a helper's change and a publish":            {"helper", "PATCH", map[string]any{"excerpt": "Unread"}, map[string]any{"status": "published"}, 400},
		"an author's delete and a publish":           {"author", "DELETE", nil, map[string]any{"status": "published"}, 403},
		"an author's change and another author":      {"author", "PATCH", map[string]any{"excerpt": "Unread"}, map[string]any{"author": p.id["other"]}, 404},
		"an author's change and nothing":             {"author", "PATCH", map[string]any{"excerpt": "Read"}, nil, 200},
		"an editor's change and a publish by others": {"editor", "PATCH", map[string]any{"excerpt": "Read"}, map[string]any{"status": "published"}, 200},
		"an author's delete and nothing":             {"author", "DELETE", nil, nil, 204},
	} {
		p.Run(name, func(t *testing.T) {
			p, slow := p.at(t), slow.at(t)
			at := posts + "/" + p.add(posts, map[string]any{"title": "Slow", "status": "review", "author": p.id["author"], "excerpt": "First"})
			done := make(chan answer, 1)
			go func() {
				var body any
				if c.body != nil {
					body = c.body
				}
				done <- slow.do(c.who, c.method, at, body)
			}()
			time.Sleep(250 * time.Millisecond)
			if c.change != nil {
				p.ok("super", "PATCH", at, c.change)
			}
			p.want(name, <-done, c.want)
			if c.want >= 400 {
				now := p.ok("super", "GET", at, nil)
				for field, value := range c.change {
					if now.str(field) != value {
						t.Errorf("%s is %q, want %q", field, now.str(field), value)
					}
				}
				if now.str("excerpt") != "First" {
					t.Errorf("the text that was refused is saved: %s", now)
				}
			}
		})
	}
	// and as they come: once the editor is told it's published, it is, and nobody's text got in after that
	for range 24 {
		id := p.add(posts, map[string]any{"title": "Race", "status": "review", "author": p.id["author"]})
		both := make(chan answer, 2)
		go func() { both <- p.do("author", "PATCH", posts+"/"+id, map[string]any{"status": "draft"}) }()
		go func() { both <- p.do("editor", "PATCH", posts+"/"+id, map[string]any{"status": "published"}) }()
		a, b := <-both, <-both
		if now := p.ok("super", "GET", posts+"/"+id, nil).str("status"); now != "published" {
			p.Errorf("it's %s after %d and %d", now, a.code, b.code)
		}
	}
	p.clear(posts, `title="Race" || title="Slow"`)
}

// clear deletes the records a filter finds.
func (p *press) clear(path, filter string) {
	p.Helper()
	items, _ := p.ok("super", "GET", path+"?perPage=200&filter="+url.QueryEscape(filter), nil).json()["items"].([]any)
	for _, r := range items {
		p.want("clean up", p.do("super", "DELETE", path+"/"+r.(map[string]any)["id"].(string), nil), 204)
	}
}

// pressAccounts: only a superuser makes staff accounts, gives them roles, or changes what a role may do.
func pressAccounts(p *press) {
	account := func(email string) map[string]any {
		return map[string]any{"email": email, "password": pressPassword, "passwordConfirm": pressPassword, "name": "Mole", "roles": p.has("admin"), "verified": true}
	}
	for _, who := range []string{"guest", "member", "none", "author", "editor", "admin"} {
		for _, target := range []string{"author", "editor", "admin"} {
			at := staff + "/" + p.id[target]
			for _, change := range []map[string]any{
				{"roles": p.role["admin"]}, {"roles": p.has("author")}, {"roles+": p.role["admin"]}, {"+roles": p.role["editor"]}, {"roles-": p.role[target]}, {"roles": ""}, {"name": "Mole"},
				{"password": "another-password", "passwordConfirm": "another-password", "oldPassword": pressPassword},
				{"email": "mole@press.example.com"}, {"emailVisibility": true}, {"tokenKey": strings.Repeat("a", 40)},
			} {
				form := map[string]string{}
				for k, v := range change {
					form[k] = fmt.Sprint(v)
				}
				for how, a := range map[string]answer{
					"PATCH":        p.do(who, "PATCH", at, change),
					"multipart":    p.form(who, "PATCH", at, form, "", nil),
					"batch update": p.batch(who, call("PATCH", at, change)),
					"batch upsert": p.batch(who, call("PUT", staff, with(change, map[string]any{"id": p.id[target]}))),
				} {
					if a.code < 400 {
						p.Errorf("%s: %s of the %s's account with %v: %s", who, how, target, change, a)
					}
				}
			}
			if now := p.ok("super", "GET", at, nil).json()["roles"]; fmt.Sprint(now) != fmt.Sprint(p.has(target)) {
				p.Fatalf("%s: the %s's roles are now %v", who, target, now)
			}
		}
		email := who + "-mole@press.example.com"
		for how, a := range map[string]answer{
			"POST":              p.do(who, "POST", staff, account(email)),
			"multipart":         p.form(who, "POST", staff, map[string]string{"email": email, "password": pressPassword, "passwordConfirm": pressPassword, "name": "Mole", "roles": p.role["admin"]}, "", nil),
			"batch create":      p.batch(who, call("POST", staff, account(email))),
			"batch upsert":      p.batch(who, call("PUT", staff, with(account(email), map[string]any{"id": "molemolemole123"}))),
			"superuser":         p.do(who, "POST", "/api/collections/_superusers/records", account(email)),
			"impersonate":       p.do(who, "POST", "/api/collections/staff/impersonate/"+p.id["editor"], map[string]any{"duration": 60}),
			"one-time password": p.do(who, "POST", "/api/collections/staff/request-otp", map[string]any{"email": email}),
			"rules":             p.do(who, "PATCH", "/api/collections/staff", map[string]any{"createRule": ""}),
			"settings":          p.do(who, "GET", "/api/settings", nil),
			"a new role":        p.do(who, "POST", roles, map[string]any{"name": "mole", "label": "Mole", "scopes": []string{"pages"}}),
			"their role":        p.do(who, "PATCH", roles+"/"+p.role["author"], map[string]any{"scopes": []string{"pages"}}),
			"a role less":       p.do(who, "DELETE", roles+"/"+p.role["author"], nil),
		} {
			if a.code < 400 {
				p.Errorf("%s: %s: %s", who, how, a)
			}
		}
	}
	// roles aren't shown to the people who have them
	for _, who := range []string{"author", "admin"} {
		if a := p.ok(who, "GET", staff+"/"+p.id[who]+"?expand=roles", nil); strings.Contains(string(a.body), `"roles"`) {
			p.Errorf("%s sees roles: %s", who, a)
		}
	}
	if n := p.ok("super", "GET", staff+"?filter="+url.QueryEscape(`name="Mole"`), nil).json()["totalItems"]; n != 0.0 {
		p.Errorf("%v staff accounts were made", n)
	}
	id := p.add(staff, account("made-by-super@press.example.com")) // so the body above is one that works
	p.want("a superuser changes a role", p.do("super", "PATCH", staff+"/"+id, map[string]any{"roles": p.has("author")}), 200)
	p.want("clean up", p.do("super", "DELETE", staff+"/"+id, nil), 204)
}

// pressLeaks: filters, sorts and expand tell nobody what's in a record they can't open. A filter that finds something says
// so by what it returns, so each is asked twice, with what's in the record and with something that isn't. Those who may
// not know get the same answer both times; the superuser doesn't, which is how the filter itself is checked.
func pressLeaks(p *press) {
	const never = "zqnosuchthing"
	p.add(posts, map[string]any{"title": "Draft " + draftSecret, "slug": draftSecret, "excerpt": draftSecret, "status": "draft", "author": p.id["other"], "body": doc(para(draftSecret))})
	p.add(posts, map[string]any{"title": "Out by other", "status": "published", "author": p.id["other"]})
	p.add(posts, map[string]any{"title": "Out by editor", "status": "published", "author": p.id["editor"]})
	page := p.add(pressPages, map[string]any{"title": "Page " + pageSecret, "slug": pageSecret, "status": "draft", "body": doc(para(pageSecret))})
	was := p.ok("super", "GET", pressSite, nil).str("home")
	p.ok("super", "PATCH", pressSite, map[string]any{"home": page})
	defer p.do("super", "PATCH", pressSite, map[string]any{"home": was})
	p.picture(p.id["other"])
	site := "/api/collections/site/records"

	outside, everyone := []string{"guest", "member", "none"}, []string{"guest", "member", "none", "author"}
	// PocketBase answers a filter that finds nothing up to half a second late, so they are asked side by side
	p.Run("filters", func(t *testing.T) {
		for _, f := range []struct {
			path, filter, secret string
			who                  []string
		}{
			{posts, `title ~ "%s"`, draftSecret, everyone},
			{posts, `slug ~ "%s"`, draftSecret, everyone},
			{posts, `excerpt ~ "%s"`, draftSecret, everyone},
			{posts, `body ~ "%s"`, draftSecret, everyone},
			{posts, `status = "draft" && title ~ "%s"`, draftSecret, everyone},
			{posts, `id != "" || title ~ "%s"`, draftSecret, everyone},
			{posts, `author.posts_via_author.title ?~ "%s"`, draftSecret, everyone},
			{posts, `author.posts_via_author.body ?~ "%s"`, draftSecret, everyone},
			{posts, `@collection.posts.title ?~ "%s"`, draftSecret, everyone},
			{staff, `posts_via_author.title ?~ "%s"`, draftSecret, everyone},
			{staff, `posts_via_author.slug ?~ "%s"`, draftSecret, everyone},
			{media, `uploaded_by.posts_via_author.title ?~ "%s"`, draftSecret, everyone},
			{pressPages, `title ~ "%s"`, pageSecret, everyone},
			{pressPages, `body ~ "%s"`, pageSecret, everyone},
			{site, `home.title ~ "%s"`, pageSecret, everyone},
			{site, `home.body ~ "%s"`, pageSecret, everyone},
			{posts, `author.email ~ "%s"`, mailSecret, append(everyone, "editor")},
			{staff, `email ~ "%s-a"`, mailSecret, append(everyone, "editor")},
			{media, `uploaded_by.email ~ "%s"`, mailSecret, append(everyone, "editor")},
			{posts, `author.name ~ "%s"`, "Olu", outside},
			{posts, `author.roles.name ?= "%s"`, "editor", append(everyone, "editor")},
			{staff, `roles.scopes ~ "%s"`, "pages", append(everyone, "editor", "admin")},
		} {
			ask := func(p *press, who, needle string) answer {
				return p.do(who, "GET", f.path+"?filter="+url.QueryEscape(fmt.Sprintf(f.filter, needle)), nil)
			}
			if !strings.HasPrefix(f.filter, "id != ") {
				if yes, no := ask(p, "super", f.secret), ask(p, "super", never); yes.code != 200 || no.code != 200 || bytes.Equal(yes.body, no.body) {
					p.Errorf("the filter %s finds nothing even for a superuser: %s / %s", f.filter, yes, no)
				}
			}
			for _, who := range f.who {
				t.Run(who+" "+f.path+" "+f.filter, func(t *testing.T) {
					t.Parallel()
					p := p.at(t)
					if yes, no := ask(p, who, f.secret), ask(p, who, never); yes.code != no.code || (yes.code == 200 && !bytes.Equal(yes.body, no.body)) {
						p.Errorf("it tells:\n%s\nand with something that isn't there\n%s", yes, no)
					}
				})
			}
		}
	})

	// Sorting by what somebody can't see mustn't order what they can. Una and Uma each have one post, a draft.
	for name, title := range map[string]string{"Una": "a hidden draft", "Uma": "z hidden draft"} {
		id := p.add(staff, map[string]any{"email": strings.ToLower(name) + "@press.example.com", "password": pressPassword, "passwordConfirm": pressPassword, "name": name, "roles": p.has("author")})
		p.add(posts, map[string]any{"title": title, "status": "draft", "author": id})
		p.form("super", "POST", media, map[string]string{"uploaded_by": id, "alt": "Theirs"}, "dot.png", dot)
	}
	order := func(who, path, sort string) (ids []string) {
		items, _ := p.do(who, "GET", path+"&sort="+url.QueryEscape(sort), nil).json()["items"].([]any)
		for _, r := range items {
			ids = append(ids, r.(map[string]any)["id"].(string))
		}
		return ids
	}
	for _, s := range []struct {
		path, field string
		who         []string
	}{
		{posts + "?filter=" + url.QueryEscape(`title ~ "Out by"`), "author.name", outside},
		{posts + "?filter=" + url.QueryEscape(`title ~ "Out by"`), "author.roles.name", append(outside, "author")},
		{staff + "?filter=" + url.QueryEscape(`name = "Una" || name = "Uma"`), "posts_via_author.title", []string{"author"}},
		{media + "?filter=" + url.QueryEscape(`alt = "Theirs"`), "uploaded_by.posts_via_author.title", []string{"author"}},
	} {
		if up, down := order("super", s.path, s.field), order("super", s.path, "-"+s.field); len(up) != 2 || slices.Equal(up, down) {
			p.Errorf("sorting %s by %s orders nothing even for a superuser: %v, %v", s.path, s.field, up, down)
		}
		for _, who := range s.who {
			if up, down := order(who, s.path, s.field), order(who, s.path, "-"+s.field); len(up) > 1 && !slices.Equal(up, down) {
				p.Errorf("%s learns from sorting %s by %s: %v, and the other way %v", who, s.path, s.field, up, down)
			}
		}
	}

	// expand, and everything in a plain list
	for _, who := range []string{"guest", "member", "none", "author", "editor"} {
		for _, path := range []string{
			posts + "?perPage=200&expand=author,author.roles,author.posts_via_author,author.media_via_uploaded_by.uploaded_by",
			pressPages + "?perPage=200&expand=site_via_home",
			media + "?perPage=200&expand=uploaded_by,uploaded_by.posts_via_author",
			staff + "?perPage=200&expand=posts_via_author,media_via_uploaded_by",
			staff + "?perPage=200&fields=" + url.QueryEscape("*,email,tokenKey,password,expand.*") + "&expand=posts_via_author.author",
			site + "?expand=home",
		} {
			a := p.do(who, "GET", path, nil)
			secrets := []string{mailSecret, "tokenKey", "passwordHash"}
			if who != "editor" {
				secrets = append(secrets, draftSecret)
			}
			secrets = append(secrets, pageSecret, `"roles"`)
			if slices.Contains(outside, who) {
				secrets = append(secrets, "Olu", "author@press.example.com")
			}
			if who != "guest" && who != "member" { // who see their own address
				a.body = bytes.ReplaceAll(a.body, []byte(mail(who)), nil)
			}
			for _, secret := range secrets {
				if bytes.Contains(a.body, []byte(secret)) {
					p.Errorf("%s sees %q in %s", who, secret, path)
				}
			}
		}
	}
}

// pressBodies: a body has only the blocks and attributes in pb_hooks/pocketpress/document.ts, straight to the API too.
func pressBodies(p *press) {
	pic := "/api/files/media/abcdefghij12345/dot_a1b2c3.png"
	good := map[string]any{
		"nothing":   nil,
		"empty":     doc(),
		"every one": doc(para("Hi"), obj{"type": "heading", "attrs": obj{"level": 2, "align": "center"}, "content": []any{text("Head")}}, obj{"type": "bulletList", "content": []any{obj{"type": "listItem", "content": []any{para("one")}}}}, obj{"type": "orderedList", "attrs": obj{"start": 3, "type": nil}, "content": []any{obj{"type": "listItem", "content": []any{para("three")}}}}, obj{"type": "codeBlock", "attrs": obj{"language": "js"}, "content": []any{text("<script>")}}, obj{"type": "horizontalRule"}, image(pic), obj{"type": "callout", "attrs": obj{"tone": "tip"}, "content": []any{para("Tip")}}, obj{"type": "section", "attrs": obj{"background": "dark", "width": "wide"}, "content": []any{obj{"type": "columns", "content": []any{obj{"type": "column", "content": []any{para("a")}}, obj{"type": "column", "content": []any{button("/about")}}}}}}, obj{"type": "latestPosts", "attrs": obj{"count": 3}}),
		"a line":    doc(obj{"type": "paragraph", "content": []any{text("a"), obj{"type": "hardBreak"}, obj{"type": "text", "text": "b", "marks": []any{obj{"type": "bold"}, obj{"type": "italic"}, obj{"type": "strike"}}}, obj{"type": "text", "text": "c", "marks": []any{obj{"type": "code"}}}}}),
		"deep":      doc(quotes(11)),
		"long":      doc(slices.Repeat([]any{obj{"type": "horizontalRule"}}, 5000)...),
		"a picture": doc(image("/assets/hero/one.jpg")),
	}
	for _, href := range []string{"https://example.com/a?b=c#d", "http://example.com", "mailto:a@example.com", "tel:+15551234", "/about", "/", "#top", "HTTPS://EXAMPLE.COM"} {
		good["a link to "+href] = doc(link(href), button(href))
	}
	for name, body := range good {
		a := p.do("author", "POST", posts, map[string]any{"title": "Good", "status": "draft", "author": p.id["author"], "body": body})
		if a.code != 200 {
			p.Errorf("%s: %s", name, a)
			continue
		}
		want, _ := json.Marshal(body)
		if got, _ := json.Marshal(a.json()["body"]); string(got) != string(want) {
			p.Errorf("%s: saved as %.300s, sent %.300s", name, got, want)
		}
	}

	bad := map[string]any{
		"HTML":                       "<script>alert(1)</script>",
		"a number":                   5,
		"a list":                     []any{para("x")},
		"true":                       true,
		"no type":                    obj{"content": []any{}},
		"another top":                para("x"),
		"content isn't a list":       obj{"type": "doc", "content": "x"},
		"content is an object":       obj{"type": "doc", "content": obj{"0": para("x")}},
		"null among the blocks":      doc(nil),
		"text among the blocks":      doc("x"),
		"a list among the blocks":    doc([]any{para("x")}),
		"loose text":                 doc(text("x")),
		"a script":                   doc(obj{"type": "script", "content": []any{text("alert(1)")}}),
		"html":                       doc(obj{"type": "html", "attrs": obj{"html": "<b>"}}),
		"an iframe":                  doc(obj{"type": "iframe", "attrs": obj{"src": "https://example.com"}}),
		"doc in doc":                 doc(doc(para("x"))),
		"a list's item alone":        doc(obj{"type": "listItem", "content": []any{para("x")}}),
		"a column alone":             doc(obj{"type": "column", "content": []any{para("x")}}),
		"a paragraph in a list":      doc(obj{"type": "bulletList", "content": []any{para("x")}}),
		"one column":                 doc(obj{"type": "columns", "content": []any{obj{"type": "column", "content": []any{para("x")}}}}),
		"five columns":               doc(obj{"type": "columns", "content": slices.Repeat([]any{obj{"type": "column", "content": []any{para("x")}}}, 5)}),
		"an image in a line":         doc(obj{"type": "paragraph", "content": []any{image(pic)}}),
		"a paragraph's content":      doc(obj{"type": "paragraph", "content": 5}),
		"a paragraph with an object": doc(obj{"type": "paragraph", "content": obj{"a": 1}}),
		"text that's a number":       doc(obj{"type": "paragraph", "content": []any{obj{"type": "text", "text": 5}}}),
		"text that's an object":      doc(obj{"type": "paragraph", "content": []any{obj{"type": "text", "text": obj{"toString": "x"}}}}),
		"a type in a list":           doc(obj{"type": []any{"paragraph"}, "content": []any{text("x")}}),
		"a hidden list's item":       doc(obj{"type": []any{"listItem"}, "content": []any{para("x")}}),
		"a hidden single column":     doc(obj{"type": []any{"columns"}, "content": []any{}}),
		"a language in a list":       doc(obj{"type": "codeBlock", "attrs": obj{"language": []any{"js"}}}),
		"a language with a quote":    doc(obj{"type": "codeBlock", "attrs": obj{"language": `js" onclick="x`}}),
		"an unknown attribute":       doc(obj{"type": "paragraph", "attrs": obj{"onclick": "alert(1)"}, "content": []any{text("x")}}),
		"a style":                    doc(obj{"type": "paragraph", "attrs": obj{"style": "position:fixed"}, "content": []any{text("x")}}),
		"an attribute named proto":   doc(obj{"type": "paragraph", "attrs": obj{"constructor": "x"}, "content": []any{text("x")}}),
		"attributes that are text":   doc(obj{"type": "paragraph", "attrs": "align", "content": []any{text("x")}}),
		"an image's srcset":          doc(obj{"type": "image", "attrs": obj{"src": pic, "srcset": "https://example.com/x.png"}}),
		"an image's onerror":         doc(obj{"type": "image", "attrs": obj{"src": pic, "onerror": "alert(1)"}}),
		"an alt that's a list":       doc(obj{"type": "image", "attrs": obj{"src": pic, "alt": []any{"x"}}}),
		"an alt that's too long":     doc(obj{"type": "image", "attrs": obj{"src": pic, "alt": strings.Repeat("x", 301)}}),
		"no image":                   doc(obj{"type": "image"}),
		"an unknown alignment":       doc(obj{"type": "paragraph", "attrs": obj{"align": "center;color:red"}, "content": []any{text("x")}}),
		"heading 1":                  doc(obj{"type": "heading", "attrs": obj{"level": 1}, "content": []any{text("x")}}),
		"a heading's level in text":  doc(obj{"type": "heading", "attrs": obj{"level": "2"}, "content": []any{text("x")}}),
		"no level":                   doc(obj{"type": "heading", "content": []any{text("x")}}),
		"a start in text":            doc(obj{"type": "orderedList", "attrs": obj{"start": "1"}, "content": []any{obj{"type": "listItem", "content": []any{para("x")}}}}),
		"a hundred posts":            doc(obj{"type": "latestPosts", "attrs": obj{"count": 100}}),
		"minus one posts":            doc(obj{"type": "latestPosts", "attrs": obj{"count": -1}}),
		"unknown formatting":         doc(obj{"type": "paragraph", "content": []any{obj{"type": "text", "text": "x", "marks": []any{obj{"type": "textStyle", "attrs": obj{"color": "red"}}}}}}),
		"formatting named proto":     doc(obj{"type": "paragraph", "content": []any{obj{"type": "text", "text": "x", "marks": []any{obj{"type": "constructor"}}}}}),
		"formatting that's null":     doc(obj{"type": "paragraph", "content": []any{obj{"type": "text", "text": "x", "marks": []any{nil}}}}),
		"formatting that's text":     doc(obj{"type": "paragraph", "content": []any{obj{"type": "text", "text": "x", "marks": "bold"}}}),
		"bold code":                  doc(obj{"type": "codeBlock", "content": []any{obj{"type": "text", "text": "x", "marks": []any{obj{"type": "bold"}}}}}),
		"something in a rule":        doc(obj{"type": "horizontalRule", "content": []any{para("x")}}),
		"too deep":                   doc(quotes(12)),
		"very deep":                  doc(quotes(3000)),
		"too many blocks":            doc(slices.Repeat([]any{obj{"type": "horizontalRule"}}, 5001)...),
		"too many words":             doc(obj{"type": "paragraph", "content": slices.Repeat([]any{text("x")}, 5001)}),
		"too large":                  doc(para(strings.Repeat("x", 300001))),
	}
	for _, name := range []string{"__proto__", "constructor", "prototype", "toString", "hasOwnProperty", "valueOf", "__defineGetter__", ""} {
		bad["a block named "+name] = doc(obj{"type": name, "content": []any{para("x")}})
	}
	for _, href := range []any{
		"javascript:alert(1)", "JaVaScRiPt:alert(1)", " javascript:alert(1)", "java\nscript:alert(1)", "\u0001javascript:alert(1)", "javascript&colon;alert(1)",
		"data:text/html,<script>alert(1)</script>", "vbscript:msgbox(1)", "file:///etc/passwd", "blob:https://example.com/x", "//example.com", `/\example.com`, `\\example.com`,
		"/\t/example.com", "https:///example.com", "https:", "example.com", "ftp://example.com", "", "https://example.com/a b", "https://example.com/" + strings.Repeat("a", 2000),
		nil, 5, true, []any{"https://example.com"}, []any{"javascript:alert(1)"}, obj{"toString": "x"},
	} {
		bad[fmt.Sprintf("a link to %.60q", fmt.Sprint(href))+fmt.Sprintf(" %T", href)] = doc(link(href))
		bad[fmt.Sprintf("a button to %.60q", fmt.Sprint(href))+fmt.Sprintf(" %T", href)] = doc(button(href))
	}
	for _, src := range []any{
		"https://example.com/x.png", "http://example.com/x.png", "//example.com/x.png", "data:image/png;base64,AAAA", "data:image/svg+xml,<svg onload=alert(1)>", "javascript:alert(1)",
		"/api/files/staff/abcdefghij12345/x.png", "/api/files/media/short/x.png", "/api/files/media/abcdefghij12345/../../../x", "/api/files/media/abcdefghij12345/..",
		pic + "?token=x", pic + "#x", pic + `" onerror="alert(1)`, "/assets/../api/settings", "/assets/..", "/other/x.png", "x.png", pic + "\n", "", nil, 5, []any{pic},
	} {
		bad[fmt.Sprintf("a picture at %.60q", fmt.Sprint(src))+fmt.Sprintf(" %T", src)] = doc(image(src))
	}
	for name, body := range bad {
		a := p.do("author", "POST", posts, map[string]any{"title": "Bad", "status": "draft", "author": p.id["author"], "body": body})
		if a.code != 400 || !a.field("body") {
			p.Errorf("%s: %s, want 400 about the body", name, a)
		}
	}
	// JSON a Go map can't have, and JSON inside text, which PocketBase also reads as JSON
	raw := func(body string) string {
		return fmt.Sprintf(`{"title":"Bad","status":"draft","author":%q,"body":%s}`, p.id["author"], body)
	}
	script, _ := json.Marshal(doc(link("javascript:alert(1)")))
	quoted, _ := json.Marshal(string(script))
	for name, body := range map[string]string{
		"a __proto__ key":    `{"type":"doc","content":[{"type":"paragraph","attrs":{"__proto__":{"align":"left"}},"content":[]}]}`,
		"a type given twice": `{"type":"doc","content":[{"type":"paragraph","type":"script"}]}`,
		"JSON in text":       string(quoted),
		"brackets":           strings.Repeat("[", 9000) + strings.Repeat("]", 9000),
		"many brackets":      `{"type":"doc","content":` + strings.Repeat("[", 200000) + strings.Repeat("]", 200000) + `}`,
	} {
		if a := p.do("author", "POST", posts, raw(body)); a.code != 400 {
			p.Errorf("%s: %s, want 400", name, a)
		}
	}
	if n := p.ok("super", "GET", posts+"?filter="+url.QueryEscape(`title="Bad"`), nil).json()["totalItems"]; n != 0.0 {
		p.Errorf("%v bad bodies were saved", n)
	}
	p.clear(posts, `title="Good"`)

	// the same check for an update, an upload, a batch, a page, and whoever sends it
	evil := doc(button("javascript:alert(1)"))
	id := p.add(posts, map[string]any{"title": "Fine", "status": "draft", "author": p.id["author"], "body": doc(para("fine"))})
	page := p.add(pressPages, map[string]any{"title": "Fine", "status": "draft", "body": doc(para("fine"))})
	evilText, _ := json.Marshal(evil)
	for how, a := range map[string]answer{
		"author's update":    p.do("author", "PATCH", posts+"/"+id, map[string]any{"body": evil}),
		"author's multipart": p.form("author", "PATCH", posts+"/"+id, map[string]string{"body": string(evilText)}, "", nil),
		"author's batch":     p.batch("author", call("PATCH", posts+"/"+id, map[string]any{"body": evil})),
		"author's upsert":    p.batch("author", call("PUT", posts, map[string]any{"id": id, "body": evil})),
		"editor's update":    p.do("editor", "PATCH", posts+"/"+id, map[string]any{"body": evil}),
		"superuser's update": p.do("super", "PATCH", posts+"/"+id, map[string]any{"body": evil}),
		"page update":        p.do("admin", "PATCH", pressPages+"/"+page, map[string]any{"body": evil}),
		"page create":        p.do("admin", "POST", pressPages, map[string]any{"title": "Evil", "status": "draft", "body": evil}),
		"superuser's page":   p.do("super", "PATCH", pressPages+"/"+page, map[string]any{"body": evil}),
	} {
		p.want(how+" with a script link", a, 400)
	}
	for _, at := range []string{posts + "/" + id, pressPages + "/" + page} {
		if a := p.ok("super", "GET", at, nil); strings.Contains(string(a.body), "javascript") {
			p.Errorf("a script link was saved: %s", a)
		}
	}
}

// pressPictures: Media takes pictures only, under the uploader's name, and a cover is one of them.
func pressPictures(p *press) {
	me := p.id["author"]
	upload := func(name string, content []byte) answer {
		return p.form("author", "POST", media, map[string]string{"uploaded_by": me}, name, content)
	}
	for name, content := range map[string]string{
		"x.svg":  `<svg xmlns="http://www.w3.org/2000/svg" onload="alert(1)"/>`,
		"x.html": "<!doctype html><script>alert(1)</script>",
		"x.png":  "<!doctype html><script>alert(1)</script>",
		"y.png":  `<svg xmlns="http://www.w3.org/2000/svg" onload="alert(1)"/>`,
		"x.js":   "alert(1)",
	} {
		p.want("upload "+name, upload(name, []byte(content)), 400)
	}
	p.want("upload 5 MB", upload("big.png", append(slices.Clone(dot), make([]byte, 5<<20)...)), 400)
	p.want("upload nothing", p.do("author", "POST", media, map[string]any{"uploaded_by": me}), 400)

	a := upload("dot.png", dot)
	if a.code != 200 {
		p.Fatalf("upload: %s", a)
	}
	id := a.str("id")
	src := "/api/files/media/" + id + "/" + a.str("file")
	p.want("a guest gets the picture", p.do("guest", "GET", src, nil), 200)

	// a picture's name ends in what the file is, whatever it was called, so it's served as that
	gif := []byte("GIF89a\x01\x00\x01\x00\x80\x00\x00\x00\x00\x00\xff\xff\xff!\xf9\x04\x01\x00\x00\x00\x00,\x00\x00\x00\x00\x01\x00\x01\x00\x00\x02\x02D\x01\x00;")
	author := signIn(p.T, p.s, "author@press.example.com", pressPassword)
	for name, content := range map[string][]byte{"junk.png": {0, 1, 2, 3, 0xfe, 0xff}, "page.png": []byte("<!doctype html><p>Hello"), "empty.png": {}} {
		p.want(name, p.form("author", "POST", media, map[string]string{"uploaded_by": p.id["author"]}, name, content), 400)
	}
	for name, c := range map[string]struct {
		content   []byte
		end, kind string
	}{
		"g.js": {gif, ".gif", "image/gif"}, "x.svg": {dot, ".png", "image/png"}, "page.html": {dot, ".png", "image/png"}, "none": {gif, ".gif", "image/gif"}, "two.png.js": {dot, ".png", "image/png"},
		"wrong.jpg": {dot, ".png", "image/png"}, "UPPER.PNG": {dot, ".png", "image/png"}, "right.png": {dot, ".png", "image/png"},
	} {
		served := func(how, src string) {
			p.Helper()
			res, err := p.pool.Get(p.s.URL + src)
			if err != nil {
				p.Fatal(err)
			}
			res.Body.Close()
			if got := res.Header.Get("Content-Type"); res.StatusCode != 200 || got != c.kind || !strings.HasSuffix(src, c.end) {
				p.Errorf("%s, %s: %d at %s as %q, want %s", name, how, res.StatusCode, src, got, c.kind)
			}
		}
		a := upload(name, c.content)
		served("the API", "/api/files/media/"+a.str("id")+"/"+a.str("file"))
		served("the editor", p.dashboardUpload("/_/media/upload", author, name, c.content).str("src"))
		if a := p.dashboardUpload("/_/media/", author, name, c.content); a.code != 303 {
			p.Errorf("%s, the Media screen: %s", name, a)
		}
		last := p.ok("super", "GET", media+"?perPage=1&sort=-created,-@rowid", nil).json()["items"].([]any)[0].(map[string]any)
		served("the Media screen", "/api/files/media/"+last["id"].(string)+"/"+last["file"].(string))
	}

	// a picture stays under the name of whoever uploaded it, as a new one has to be
	for _, change := range []map[string]any{{"uploaded_by": p.id["editor"]}, {"uploaded_by+": p.id["editor"]}, {"uploaded_by": ""}} {
		p.do("author", "PATCH", media+"/"+id, change)
		if by := p.ok("super", "GET", media+"/"+id, nil).str("uploaded_by"); by != me {
			p.Errorf("an author changed a picture with %v: it's now %q's", change, by)
			p.ok("super", "PATCH", media+"/"+id, map[string]any{"uploaded_by": me})
		}
	}

	post := func(cover any) answer {
		return p.do("author", "POST", posts, map[string]any{"title": "Cover", "status": "draft", "author": me, "cover": cover})
	}
	p.want("a cover from Media", post(src), 200)
	p.want("a cover from the kit", post("/assets/hero.jpg"), 200)
	p.want("a cover at a picture's address", post("/api/files/media/abcdefghij12345/dot_a1b2c3.png"), 200)
	p.want("no cover", post(""), 200)
	for _, cover := range []string{"https://example.com/x.png", "//example.com/x.png", "javascript:alert(1)", "data:image/svg+xml,<svg>", `/assets/x.png" onerror="alert(1)`, "/assets/../api/settings", "x"} {
		if a := post(cover); a.code != 400 || !a.field("cover") {
			p.Errorf("a cover at %q: %s, want 400 about the cover", cover, a)
		}
	}
}

// dashboardUpload sends a picture as the dashboard's own pages do.
func (p *press) dashboardUpload(path string, c *http.Cookie, name string, file []byte) answer {
	p.Helper()
	var b bytes.Buffer
	w := multipart.NewWriter(&b)
	part, _ := w.CreateFormFile("file", name)
	_, _ = part.Write(file)
	w.Close()
	req, err := http.NewRequest("POST", p.s.URL+path, &b)
	if err != nil {
		p.Fatal(err)
	}
	req.Header.Set("Content-Type", w.FormDataContentType())
	req.Header.Set("Origin", p.s.URL)
	req.AddCookie(c)
	res, err := p.pool.Do(req)
	if err != nil {
		p.Fatal(err)
	}
	defer res.Body.Close()
	out, _ := io.ReadAll(res.Body)
	return answer{res.StatusCode, out}
}

// pressHooks: what the hooks fill in, and the addresses they keep free.
func pressHooks(p *press) {
	me := p.id["author"]
	post := func(who string, more map[string]any) answer {
		return p.do(who, "POST", posts, with(map[string]any{"title": "Ça va? Très bien!", "status": "draft", "author": me}, more))
	}
	one, two := post("author", map[string]any{"body": doc(para(strings.Repeat("word ", 60)))}), post("author", nil)
	if one.str("slug") != "ca-va-tres-bien" || !strings.HasPrefix(two.str("slug"), "ca-va-tres-bien-") {
		p.Errorf("addresses made from a title: %q and %q", one.str("slug"), two.str("slug"))
	}
	if ex := one.str("excerpt"); !strings.HasPrefix(ex, "word word") || !strings.HasSuffix(ex, "…") || len(ex) > 190 {
		p.Errorf("the excerpt made from the body: %q", ex)
	}
	if a := post("author", map[string]any{"title": "日本語", "slug": ""}); a.code != 200 || a.str("slug") == "" {
		p.Errorf("a title with no Latin letters: %s", a)
	}
	for _, slug := range []string{"api", "blog", "assets", "feed", "preview"} {
		if a := post("author", map[string]any{"slug": slug}); a.code != 400 || !a.field("slug") {
			p.Errorf("a post at %q: %s", slug, a)
		}
		if a := p.do("admin", "POST", pressPages, map[string]any{"title": "x", "status": "draft", "slug": slug}); a.code != 400 || !a.field("slug") {
			p.Errorf("a page at %q: %s", slug, a)
		}
	}
	if a := p.do("admin", "POST", pressPages, map[string]any{"title": "Blog", "status": "draft"}); a.code != 200 || a.str("slug") == "blog" {
		p.Errorf("a page titled Blog: %s", a)
	}
	for _, slug := range []string{"Upper", "a b", "../x", "a/b", "-a", "a--b", "<x>", "ca-va-tres-bien"} {
		p.want(fmt.Sprintf("a post at %q", slug), post("author", map[string]any{"slug": slug}), 400)
	}
	if a := post("editor", map[string]any{"status": "published"}); a.code != 200 || a.str("published_at") == "" {
		p.Errorf("a published post has no date: %s", a)
	}
}

// signIn is a browser's sign-in at /_/login: its session cookie, or nil when it was refused.
func signIn(t *testing.T, s *modetest.Site, email, password string) *http.Cookie {
	t.Helper()
	a := pagePost(t, s, "/_/login", url.Values{"identity": {email}, "password": {password}}, nil)
	c := a.cookie("pb_superdash")
	if (a.code == 303) != (c != nil) {
		t.Fatalf("sign in as %s: %d, cookie %v", email, a.code, c)
	}
	return c
}

// The dashboard's own screens, which are the superusers'.
var superScreens = []string{"collections", "collections/posts", "collections/staff", "schema/diagram", "sql", "logs", "backups", "crons", "mail", "storage", "superusers", "application", "api-preview"}

func pressSuperdash(p *press) {
	t, s := p.T, p.s
	session := map[string]*http.Cookie{"super": signIn(t, s, modetest.SuperuserEmail, modetest.SuperuserPassword)}
	for _, a := range pressStaff {
		session[a.who] = signIn(t, s, a.email, pressPassword)
	}
	open := func(who, path string) pageAnswer { t.Helper(); return pageGet(t, s, path, session[who]) }
	for who, c := range session {
		if c == nil {
			t.Fatalf("the %s can't sign in", who)
		}
		if a := open(who, "/_/"); a.code != 200 || strings.Contains(a.body, `name="identity"`) {
			t.Errorf("%s: the home page: %d", who, a.code)
		}
		want := 200
		if who == "none" || who == "pager" {
			want = 404
		}
		if a := open(who, "/_/posts/"); a.code != want {
			t.Errorf("%s: posts: %d, want %d\n%.500s", who, a.code, want, a.body)
		}
	}
	for _, screen := range superScreens {
		path := "/_/" + screen + "/"
		if a := open("super", path); a.code >= 400 {
			t.Errorf("a superuser at %s: %d", path, a.code)
		}
		for _, who := range []string{"none", "author", "editor", "admin"} {
			if a := open(who, path); a.code != 404 {
				t.Errorf("%s at %s: %d, want 404", who, path, a.code)
			}
			if a := pagePost(t, s, path, url.Values{"x": {"1"}}, session[who]); a.code != 404 {
				t.Errorf("%s posts to %s: %d, want 404", who, path, a.code)
			}
		}
	}

	// nobody else gets in: not with a users account's password, nor with its token as the cookie
	if c := signIn(t, s, "member@press.example.com", pressPassword); c != nil {
		t.Error("an account in users signed in")
	}
	if c := signIn(t, s, "author@press.example.com", "wrong-password"); c != nil {
		t.Error("a wrong password signed in")
	}
	for name, c := range map[string]*http.Cookie{"signed out": nil, "a users token": {Name: "pb_superdash", Value: p.token["member"]}} {
		for _, path := range []string{"/_/posts/", "/_/collections/"} {
			if a := pageGet(t, s, path, c); a.code != 401 {
				t.Errorf("%s at %s: %d, want 401", name, path, a.code)
			}
		}
	}

	// the sidebar and the tabs, from what a role may do
	for who, want := range map[string]struct {
		items []string // in the sidebar, Home aside
		at    string   // where the tabs are read
		tabs  []string
	}{
		"admin":  {[]string{"Posts", "Pages"}, "/_/pages/", []string{"Pages", "Menu", "Site"}},
		"pager":  {[]string{"Pages"}, "/_/pages/", []string{"Pages", "Menu", "Site", "Media"}},
		"editor": {[]string{"Posts"}, "/_/posts/", []string{"Posts", "Comments", "Media"}},
		"author": {[]string{"Posts"}, "/_/posts/", []string{"Posts", "Media"}},
		"free":   {[]string{"Posts"}, "/_/posts/", []string{"Posts", "Media"}},
		"helper": {[]string{"Posts"}, "/_/posts/", []string{"Posts", "Media"}},
		"none":   {nil, "", nil},
	} {
		if got := sidebar(open(who, "/_/").body); !slices.Equal(got, append([]string{"Home"}, want.items...)) {
			t.Errorf("%s: the sidebar has %q, want Home and %q", who, got, want.items)
		}
		if want.at != "" {
			if got := areaTabs(open(who, want.at).body); !slices.Equal(got, want.tabs) {
				t.Errorf("%s: %s has the tabs %q, want %q", who, want.at, got, want.tabs)
			}
		}
	}
	if got := areaTabs(open("admin", "/_/posts/").body); !slices.Equal(got, []string{"Posts", "Comments", "Media"}) {
		t.Errorf("an admin's Posts has the tabs %q", got)
	}

	for _, path := range []string{"/_/pages/", "/_/pages/new", "/_/pages/" + p.id["author"], "/_/site/", "/_/site/menu"} {
		for _, who := range []string{"none", "author", "free", "helper", "editor"} {
			if a := open(who, path); a.code != 404 {
				t.Errorf("%s at %s: %d, want 404", who, path, a.code)
			}
			if a := pagePost(t, s, path, url.Values{"title": {"x"}}, session[who]); a.code != 404 {
				t.Errorf("%s posts to %s: %d, want 404", who, path, a.code)
			}
		}
		for _, who := range []string{"pager", "admin", "super"} {
			if a := open(who, path); a.code != 200 && !strings.HasSuffix(path, p.id["author"]) {
				t.Errorf("%s at %s: %d\n%.500s", who, path, a.code, a.body)
			}
		}
	}

	for who := range session {
		want := 200
		if who == "none" {
			want = 404
		}
		for _, path := range []string{"/_/media/", "/_/media/list"} {
			if a := open(who, path); a.code != want || (want == 200 && path == "/_/media/list" && !strings.Contains(a.body, `"items"`)) {
				t.Errorf("%s at %s: %d, want %d\n%.500s", who, path, a.code, want, a.body)
			}
		}
	}
	for _, path := range []string{"/_/media/", "/_/media/list"} {
		if a := pageGet(t, s, path, nil); a.code != 401 {
			t.Errorf("%s signed out: %d", path, a.code)
		}
	}
}

// pressClassic: PocketBase's dashboard has the kit's screens, tells each account which it may open, and gives the names of
// readers only to those who moderate comments.
func pressClassic(p *press) {
	if script := pageGet(p.T, p.s, "/_/extensions.js", nil).body; !strings.Contains(script, "'#/posts/{id}'") {
		p.Error("PocketBase's dashboard hasn't got the kit's screens")
	}
	for _, file := range []string{"editor.js", "editor.css", "classic.css"} {
		if a := pageGet(p.T, p.s, "/_/extensions/pocketpress/"+file, nil); a.code != 200 || len(a.body) < 1000 {
			p.Errorf("%s: %d, %d bytes", file, a.code, len(a.body))
		}
	}
	// its links and tabs are Superdash's, for every kind of account
	for _, who := range []string{"author", "free", "pager", "none", "editor", "admin"} {
		said := p.send(who, "POST", "/_/switch", "application/x-www-form-urlencoded", strings.NewReader("to=stock"))
		items, ok := said.json()["menu"].([]any)
		if !ok {
			p.Errorf("%s: the dashboard isn't told the menu: %s", who, said)
		}
		session := &http.Cookie{Name: "pb_superdash", Value: p.token[who]}
		got := []string{"Home"}
		for _, item := range items {
			item := item.(map[string]any)
			got = append(got, item["label"].(string))
			tabs := []string{}
			for _, tab := range item["tabs"].([]any) {
				tabs = append(tabs, tab.(map[string]any)["label"].(string))
			}
			first := item["tabs"].([]any)[0].(map[string]any)["href"].(string)
			if want := areaTabs(pageGet(p.T, p.s, first, session).body); !slices.Equal(tabs, want) {
				p.Errorf("%s: %v has the tabs %q, and %q in Superdash", who, item["label"], tabs, want)
			}
		}
		p.want(who+" chooses Superdash", p.send(who, "POST", "/_/switch", "application/x-www-form-urlencoded", strings.NewReader("to=superdash")), 200)
		if want := sidebar(pageGet(p.T, p.s, "/_/", session).body); !slices.Equal(got, want) {
			p.Errorf("%s: the menu is %q, and %q in Superdash", who, got, want)
		}
	}

	const readers = "/api/pocketpress/readers"
	id := p.reader("rita", nil)
	waiting := p.comment(id, "waiting", "Rita waits")
	for who, want := range map[string]int{"guest": 401, "member": 403, "none": 403, "author": 403, "pager": 403, "editor": 200, "admin": 200, "super": 200} {
		p.want(who+" reads the readers", p.do(who, "GET", readers+"?ids="+id, nil), want)
		if want != 200 {
			p.want(who+" blocks a reader", p.do(who, "POST", readers, obj{"action": "block", "id": id}), want)
		}
	}
	read := p.ok("editor", "GET", readers+"?ids="+id, nil)
	if !strings.Contains(string(read.body), "rita") || strings.Contains(string(read.body), "@readers.example.com") {
		p.Errorf("the readers: %s", read)
	}
	p.want("block", p.do("editor", "POST", readers, obj{"action": "block", "id": id}), 204)
	if n := p.count(comments, `id = "`+waiting+`" && state = "hidden"`); n != 1 {
		p.Error("a blocked reader's comment isn't hidden")
	}
	if a := p.ok("editor", "GET", readers, nil); !strings.Contains(string(a.body), id) {
		p.Errorf("the blocked readers don't have the one just blocked: %s", a)
	}
	p.want("unblock", p.do("editor", "POST", readers, obj{"action": "unblock", "id": id}), 204)
	p.want("an unknown reader", p.do("editor", "POST", readers, obj{"action": "block", "id": "nobody"}), 404)
	p.want("an unknown action", p.do("editor", "POST", readers, obj{"action": "erase", "id": id}), 400)
}

var wasInput = regexp.MustCompile(`name="was" value="([^"]*)"`)

var (
	navItem  = regexp.MustCompile(`(?s)<nav aria-label="Dashboard">.*?</nav>`)
	tabRow   = regexp.MustCompile(`(?s)<nav class="tabs"[^>]*>.*?</nav>`)
	itemText = regexp.MustCompile(`(?s)<a [^>]*>(.*?)</a>`)
	markup   = regexp.MustCompile(`(?s)<svg.*?</svg>|<[^>]+>`)
)

func linkTexts(part string) (texts []string) {
	for _, m := range itemText.FindAllStringSubmatch(part, -1) {
		texts = append(texts, strings.TrimSpace(html.UnescapeString(markup.ReplaceAllString(m[1], ""))))
	}
	return texts
}

// sidebar and areaTabs are what a dashboard page has in its sidebar and in the row of tabs under its title.
func sidebar(page string) []string  { return linkTexts(navItem.FindString(page)) }
func areaTabs(page string) []string { return linkTexts(tabRow.FindString(page)) }

// was is the hidden input of a form that says what was there when it was opened. Without it nothing is saved.
func (p *press) was(path string, c *http.Cookie) string {
	p.Helper()
	page := pageGet(p.T, p.s, path, c)
	m := wasInput.FindStringSubmatch(page.body)
	if page.code != 200 || m == nil {
		p.Fatalf("no form at %s: %d\n%.500s", path, page.code, page.body)
	}
	return html.UnescapeString(m[1])
}

func values(pairs ...string) url.Values {
	v := url.Values{}
	for i := 0; i < len(pairs); i += 2 {
		v.Set(pairs[i], pairs[i+1])
	}
	return v
}

func bodyJSON(body any) string { b, _ := json.Marshal(body); return string(b) }

// pressPostsForm: what the API refuses an author, the Posts screens refuse too, also when the form is forged.
func pressPostsForm(p *press) {
	t, s, me := p.T, p.s, p.id["author"]
	author, editor := signIn(t, s, "author@press.example.com", pressPassword), signIn(t, s, mail("editor"), pressPassword)
	form := func(pairs ...string) url.Values {
		v := values("title", "Formed", "slug", "", "excerpt", "", "cover", "", "cover_alt", "", "author", me, "body", bodyJSON(doc(para("typed"))), "action", "draft")
		maps.Copy(v, values(pairs...))
		return v
	}
	const publish = `value="publish"`
	if a := pageGet(t, s, "/_/posts/new", author); a.code != 200 || strings.Contains(a.body, publish) {
		t.Errorf("an author's form: %d, or it has a Publish button", a.code)
	}
	if a := pageGet(t, s, "/_/posts/new", editor); a.code != 200 || !strings.Contains(a.body, publish) {
		t.Errorf("an editor's form: %d, or it has no Publish button", a.code)
	}
	made := pagePost(t, s, "/_/posts/new", form(), author)
	at, _, _ := strings.Cut(made.location, "?")
	id := at[strings.LastIndex(at, "/")+1:]
	if made.code != 303 || len(id) != 15 {
		t.Fatalf("an author saves a draft: %d to %q\n%.500s", made.code, made.location, made.body)
	}
	same := func(what string) {
		t.Helper()
		if now := p.ok("super", "GET", posts+"/"+id, nil); now.str("status") != "draft" || now.str("author") != me || now.str("title") != "Formed" || now.str("cover") != "" || !strings.Contains(string(now.body), "typed") {
			t.Errorf("%s: the post is now %s", what, now)
		}
	}
	same("saved")

	for name, c := range map[string]struct {
		change []string
		why    string
	}{
		"publish":            {[]string{"action", "publish"}, "You can't publish posts"},
		"another's name":     {[]string{"author", p.id["editor"]}, "under your own name"},
		"nobody's name":      {[]string{"author", ""}, "under your own name"},
		"both":               {[]string{"action", "publish", "author", p.id["other"]}, "You can't publish posts"},
		"a far cover":        {[]string{"cover", "https://example.com/x.png"}, "from Media"},
		"a script cover":     {[]string{"cover", "javascript:alert(1)"}, "from Media"},
		"a script link":      {[]string{"body", bodyJSON(doc(button("javascript:alert(1)")))}, "allowed"},
		"a body not JSON":    {[]string{"body", "{oops"}, "as the editor writes it"},
		"the site's address": {[]string{"slug", "blog"}, "uses this address itself"},
	} {
		// a title of its own, so a post it makes is found
		for _, path := range []string{at, "/_/posts/new"} {
			v := form(append(c.change, "title", "Forged")...)
			if path == at {
				v.Set("was", p.was(at, author))
			}
			if a := pagePost(t, s, path, v, author); a.code != 400 || !strings.Contains(html.UnescapeString(a.body), c.why) {
				t.Errorf("%s at %s: %d, want 400 with %q\n%.300s", name, path, a.code, c.why, a.body)
			}
		}
		same(name)
	}
	// a status or date the form doesn't have changes nothing
	v := form("status", "published", "published_at", "2020-01-01T00:00", "id", "forgedforged123")
	v.Set("was", p.was(at, author))
	pagePost(t, s, at, v, author)
	same("a status in the form")
	if n := p.ok("super", "GET", posts+"?filter="+url.QueryEscape(`title="Forged"`), nil).json()["totalItems"]; n != 0.0 {
		t.Errorf("%v forged posts were made", n)
	}

	// another author's draft
	theirs := p.add(posts, map[string]any{"title": "Zqtheirs", "status": "draft", "author": p.id["other"], "body": doc(para("private"))})
	for _, path := range []string{"", "/delete", "/preview"} {
		if a := pageGet(t, s, "/_/posts/"+theirs+path, author); a.code != 404 || strings.Contains(a.body, "Zqtheirs") {
			t.Errorf("another's draft%s: %d, want 404", path, a.code)
		}
	}
	for _, path := range []string{"", "/delete"} { // these answer as they do for a post that's gone
		if a := pagePost(t, s, "/_/posts/"+theirs+path, form("title", "Stolen"), author); strings.Contains(a.body, "Zqtheirs") || strings.Contains(a.body, "private") {
			t.Errorf("posting to another's draft%s shows it: %d", path, a.code)
		}
	}
	if now := p.ok("super", "GET", posts+"/"+theirs, nil); now.str("title") != "Zqtheirs" || now.str("author") != p.id["other"] {
		t.Errorf("another's draft is now %s", now)
	}
	for _, path := range []string{"/_/posts/?show=all", "/_/posts/?q=Zqtheirs&show=all&status=draft", "/_/"} {
		if a := pageGet(t, s, path, author); a.code != 200 || strings.Contains(a.body, ">Zqtheirs") || strings.Contains(a.body, theirs) {
			t.Errorf("%s: %d, or it shows another's draft", path, a.code)
		}
	}

	// once an editor publishes it, it isn't the author's to change
	old := form("title", "Late edit", "was", p.was(at, author))
	if a := pagePost(t, s, at, form("action", "publish", "was", p.was(at, editor)), editor); a.code != 303 {
		t.Fatalf("an editor publishes: %d\n%.500s", a.code, a.body)
	}
	if now := p.ok("guest", "GET", posts+"/"+id, nil); now.str("author") != me {
		t.Errorf("published as %s", now)
	}
	if a := pagePost(t, s, at, old, author); a.code != 400 || !strings.Contains(a.body, "Late edit") {
		t.Errorf("an author's late edit: %d, want 400 with what was typed", a.code)
	}
	for _, send := range []func() pageAnswer{
		func() pageAnswer { return pageGet(t, s, at+"/delete", author) },
		func() pageAnswer { return pagePost(t, s, at+"/delete", url.Values{}, author) },
	} {
		if a := send(); a.code != 404 {
			t.Errorf("an author deletes a published post: %d, want 404", a.code)
		}
	}
	if now := p.ok("super", "GET", posts+"/"+id, nil); now.str("title") != "Formed" {
		t.Errorf("a published post is now %s", now)
	}
	if a := pagePost(t, s, "/_/posts/new", form(), nil); a.code != 401 {
		t.Errorf("signed out: %d, want 401", a.code)
	}
}

// pressCombinations: the screens for roles a superuser made.
func pressCombinations(p *press) {
	t, s := p.T, p.s
	session := map[string]*http.Cookie{}
	for _, who := range []string{"free", "helper", "pager", "author"} {
		session[who] = signIn(t, s, mail(who), pressPassword)
	}
	const publish, back, date, name = `value="publish"`, `value="draft"`, `name="published_at"`, `>No author<` // the last is in the choice of author
	has := func(who, path string, want, not []string) {
		t.Helper()
		a := pageGet(t, s, path, session[who])
		if a.code != 200 {
			t.Errorf("%s at %s: %d\n%.500s", who, path, a.code, a.body)
		}
		for _, text := range want {
			if !strings.Contains(html.UnescapeString(a.body), text) {
				t.Errorf("%s at %s lacks %q", who, path, text)
			}
		}
		for _, text := range not {
			if strings.Contains(html.UnescapeString(a.body), text) {
				t.Errorf("%s at %s has %q", who, path, text)
			}
		}
	}
	form := func(who, author, at, action string) url.Values {
		v := values("title", "Combined", "slug", "", "excerpt", "", "cover", "", "cover_alt", "", "author", p.id[author], "body", bodyJSON(doc(para("typed"))), "published_at", "", "action", action)
		if at != "/_/posts/new" {
			v.Set("was", p.was(at, session[who]))
		}
		return v
	}
	status := func(id string) string { return p.ok("super", "GET", posts+"/"+id, nil).str("status") }
	post := func(author, status string) (string, string) {
		id := p.add(posts, map[string]any{"title": "Of " + author, "status": status, "author": p.id[author]})
		return id, "/_/posts/" + id
	}

	// free: publishes their own, and has no choice of author
	has("free", "/_/posts/new", []string{publish, date}, []string{name})
	made := pagePost(t, s, "/_/posts/new", form("free", "free", "/_/posts/new", "publish"), session["free"])
	at, _, _ := strings.Cut(made.location, "?")
	if made.code != 303 || status(at[strings.LastIndex(at, "/")+1:]) != "published" {
		t.Fatalf("free publishes: %d to %q\n%.500s", made.code, made.location, made.body)
	}
	has("free", at, []string{back, ">Update<", date}, []string{name})
	if a := pagePost(t, s, at, form("free", "free", at, "draft"), session["free"]); a.code != 303 || status(at[strings.LastIndex(at, "/")+1:]) != "draft" {
		t.Errorf("free takes it back: %d\n%.500s", a.code, a.body)
	}
	if a := pagePost(t, s, "/_/posts/new", form("free", "author", "/_/posts/new", "publish"), session["free"]); a.code != 400 || !strings.Contains(a.body, "under your own name") {
		t.Errorf("free publishes in another's name: %d", a.code)
	}
	_, theirDraft := post("author", "draft")
	if a := pageGet(t, s, theirDraft, session["free"]); a.code != 404 {
		t.Errorf("free at another's draft: %d, want 404", a.code)
	}
	_, theirs := post("author", "published")
	has("free", theirs, []string{"Ann's post"}, []string{"<form method=\"post\" action=\"" + theirs, publish})

	// helper: everyone's drafts, and nothing that's published
	has("helper", "/_/posts/new", []string{name, `value="review"`}, []string{publish, date})
	id, draft := post("author", "draft")
	has("helper", draft, []string{name}, []string{publish, date})
	if a := pagePost(t, s, draft, form("helper", "other", draft, "review"), session["helper"]); a.code != 303 || status(id) != "review" {
		t.Errorf("helper sends another's draft for review: %d\n%.500s", a.code, a.body)
	}
	if a := pagePost(t, s, draft, form("helper", "other", draft, "publish"), session["helper"]); a.code != 400 || status(id) != "review" || !strings.Contains(html.UnescapeString(a.body), "You can't publish posts") {
		t.Errorf("helper publishes: %d", a.code)
	}
	has("helper", theirs, []string{"You can't change posts once they're published"}, []string{publish, name})
	if a := pagePost(t, s, theirs, values("title", "Late", "action", "draft"), session["helper"]); a.code != 400 {
		t.Errorf("helper forges a change to a published post: %d", a.code)
	}
	for _, who := range []string{"helper", "author", "free"} {
		if a := pageGet(t, s, theirs+"/delete", session[who]); a.code != 404 {
			t.Errorf("%s at a published post's delete page: %d, want 404", who, a.code)
		}
	}

	// a picture's delete page lists what uses it, with links to what the account can open
	picture := p.ok("super", "GET", media+"/"+p.picture(p.id["pager"]), nil)
	src := "/api/files/media/" + picture.str("id") + "/" + picture.str("file")
	post1 := p.add(posts, map[string]any{"title": "Uses it", "status": "published", "author": p.id["author"], "cover": src})
	page1 := p.add(pressPages, map[string]any{"title": "Page uses it", "status": "published", "body": doc(image(src))})
	toPost, toPage := `href="/_/posts/`+post1+`"`, `href="/_/pages/`+page1+`"`
	remove := "/_/media/" + picture.str("id") + "/delete"
	has("pager", remove, []string{"Uses it", toPage}, []string{toPost})
	has("helper", remove, []string{"Page uses it", toPost}, []string{toPage})
	if a := pagePost(t, s, remove, url.Values{}, session["author"]); a.code != 404 {
		t.Errorf("an author deletes another's picture: %d, want 404", a.code)
	}
}

// pressSiteScreens: an admin's Pages, Menu and Site save, and an editor's forged ones don't.
func pressSiteScreens(p *press) {
	t, s := p.T, p.s
	editor, admin := signIn(t, s, mail("editor"), pressPassword), signIn(t, s, mail("admin"), pressPassword)
	before := p.ok("super", "GET", pressSite, nil)
	defer func() {
		was := before.json()
		delete(was, "updated")
		p.ok("super", "PATCH", pressSite, was)
	}()

	page := values("title", "Formed page", "slug", "", "description", "", "body", bodyJSON(doc(para("typed"))), "nav_order", "50", "nav_label", "", "action", "publish")
	made := pagePost(t, s, "/_/pages/new", page, admin)
	at, _, _ := strings.Cut(made.location, "?")
	id := at[strings.LastIndex(at, "/")+1:]
	if made.code != 303 || p.ok("guest", "GET", pressPages+"/"+id, nil).str("title") != "Formed page" {
		t.Fatalf("an admin publishes a page: %d to %q\n%.500s", made.code, made.location, made.body)
	}
	draft := p.add(pressPages, map[string]any{"title": "Not yet", "status": "draft"})
	look := func(pairs ...string) url.Values {
		v := values("name", "Our press", "tagline", "", "footer", "", "theme", "ink", "home", id, "was", p.was("/_/site/", admin))
		maps.Copy(v, values(pairs...))
		return v
	}
	menu := values("was", p.was("/_/site/menu", admin), "has.blog", "1", "label.blog", "Taken", "action", "save")

	for path, v := range map[string]url.Values{"/_/pages/new": page, at: page, at + "/delete": {}, "/_/site/": look(), "/_/site/menu": menu} {
		if a := pagePost(t, s, path, v, editor); a.code != 404 {
			t.Errorf("an editor posts to %s: %d, want 404", path, a.code)
		}
		if a := pageGet(t, s, path, editor); a.code != 404 {
			t.Errorf("an editor at %s: %d, want 404", path, a.code)
		}
	}
	if now := p.ok("super", "GET", pressSite, nil); !bytes.Equal(now.body, before.body) {
		t.Errorf("an editor changed the site: %s", now)
	}
	p.want("the page an editor tried to delete", p.do("super", "GET", pressPages+"/"+id, nil), 200)

	for name, v := range map[string]url.Values{
		"no name": look("name", ""), "an unknown theme": look("theme", "hack"), "a draft as the home page": look("home", draft), "a page that isn't there": look("home", "aaaaaaaaaaaaaaa"),
	} {
		if a := pagePost(t, s, "/_/site/", v, admin); a.code != 400 {
			t.Errorf("%s: %d, want 400", name, a.code)
		}
	}
	if a := pagePost(t, s, "/_/site/", look(), admin); a.code != 303 {
		t.Errorf("an admin saves the site: %d\n%.500s", a.code, a.body)
	}
	if now := p.ok("guest", "GET", pressSite, nil); now.str("name") != "Our press" || now.str("theme") != "ink" || now.str("home") != id {
		t.Errorf("the site is now %s", now)
	}

	// Menu: a move says so and keeps what was typed
	const M = "/_/site/menu"
	second := p.add(pressPages, map[string]any{"title": "Second", "status": "published", "in_nav": true, "nav_order": 70})
	first := p.add(pressPages, map[string]any{"title": "First", "status": "published", "in_nav": true, "nav_order": 60})
	order := func() (ids []string) {
		for _, m := range regexp.MustCompile(`name="has\.([a-z0-9]+)"`).FindAllStringSubmatch(pageGet(t, s, M, admin).body, -1) {
			if m[1] == first || m[1] == second {
				ids = append(ids, m[1])
			}
		}
		return ids
	}
	if got := order(); !slices.Equal(got, []string{first, second}) {
		t.Fatalf("the menu's order: %v", got)
	}
	if a := pagePost(t, s, M, values("was", p.was(M, admin), "has."+first, "1", "shown."+first, "on", "has."+second, "1", "shown."+second, "on", "label."+second, "Say hi", "action", "up:"+second), admin); a.code != 303 {
		t.Errorf("move up: %d\n%.500s", a.code, a.body)
	}
	if got := order(); !slices.Equal(got, []string{second, first}) {
		t.Errorf("after moving Second up: %v", got)
	}
	if now := p.ok("guest", "GET", pressPages+"/"+second, nil); now.str("nav_label") != "Say hi" {
		t.Errorf("the label typed before the move: %s", now)
	}
	p.do("super", "DELETE", pressPages+"/"+first, nil)
	p.do("super", "DELETE", pressPages+"/"+second, nil)
}

// pressPublicSite: visitors see what's published and nothing else.
func pressPublicSite(p *press) {
	needs(p.T, "pb_pages/blog", "pb_hooks/pocketpress/site.ts", "pb_hooks/pocketpress/render.ts")
	const xss = `<img src=x onerror=alert(1)>`
	add := func(path, slug, status string, more map[string]any) {
		p.Helper()
		body := map[string]any{"title": "T " + xss, "slug": slug, "status": status, "body": doc(para("Words of " + slug + " " + xss))}
		p.add(path, with(body, more))
	}
	add(posts, "press-out", "published", map[string]any{"excerpt": "E " + xss, "author": p.id["author"]})
	add(posts, "press-draft", "draft", nil)
	add(posts, "press-review", "review", nil)
	add(posts, "press-later", "published", map[string]any{"published_at": "2099-01-01 00:00:00.000Z"})
	add(pressPages, "press-page", "published", map[string]any{"in_nav": true, "nav_label": "N " + xss})
	add(pressPages, "press-hidden", "draft", map[string]any{"in_nav": true})
	for path, want := range map[string]int{
		"/": 200, "/blog": 200, "/blog?page=1": 200, "/feed.xml": 200, "/blog/press-out": 200, "/press-page": 200,
		"/blog/press-draft": 404, "/blog/press-review": 404, "/blog/press-later": 404, "/press-hidden": 404, "/blog/press-page": 404, "/press-out": 404, "/no-such-page": 404, "/blog/no-such-post": 404,
	} {
		a := pageGet(p.T, p.s, path, nil)
		if a.code != want {
			p.Errorf("%s: %d, want %d\n%.500s", path, a.code, want, a.body)
		}
		if strings.Contains(a.body, "<img src=x") {
			p.Errorf("%s: a title or text became a tag", path)
		}
		for _, hidden := range []string{"press-draft", "press-review", "press-later", "press-hidden", mailSecret, "author@press.example.com"} {
			if want == 200 && strings.Contains(a.body, hidden) {
				p.Errorf("%s shows %s", path, hidden)
			}
		}
	}
	for path, text := range map[string]string{"/blog/press-out": "Words of press-out", "/press-page": "Words of press-page", "/blog": "/blog/press-out", "/feed.xml": "/blog/press-out"} {
		if a := pageGet(p.T, p.s, path, nil); !strings.Contains(a.body, text) {
			p.Errorf("%s lacks %q", path, text)
		}
	}
	for _, page := range []string{"0", "-1", "99999", "x", "1e9", "1;drop"} {
		if a := pageGet(p.T, p.s, "/blog?page="+url.QueryEscape(page), nil); a.code >= 500 {
			p.Errorf("/blog?page=%s: %d", page, a.code)
		}
	}
}

// probe calls one of the kit's shared modules (pressProbe).
func (p *press) probe(module, fn string, args ...any) any {
	p.Helper()
	return p.ok("guest", "POST", "/press-probe", map[string]any{"module": module, "call": fn, "args": append([]any{}, args...)}).json()["result"]
}

// pressRender: render.ts is safe by itself, also with a body the hooks would have refused.
func pressRender(p *press) {
	needs(p.T, "pb_hooks/pocketpress/render.ts")
	render := func(body any) string { s, _ := p.probe("render", "renderBody", body, false).(string); return s }
	if got := render(doc(para("Hello"), link("https://example.com/"), image("/assets/a.png"))); !strings.Contains(got, "Hello") || !strings.Contains(got, `href="https://example.com/"`) || !strings.Contains(got, `/assets/a.png`) {
		p.Errorf("a plain body: %q", got)
	}
	// what the editor leaves out or empty
	nothing := []any{}
	for name, c := range map[string]struct {
		block obj
		want  string
	}{
		"an empty section":     {obj{"type": "section", "content": nothing}, `<section`},
		"empty columns":        {obj{"type": "columns", "content": []any{obj{"type": "column", "content": nothing}, obj{"type": "column", "content": nothing}}}, `columns-2`},
		"an image's src alone": {image("/assets/a.png"), `alt=""`},
		"a button's address":   {obj{"type": "button", "attrs": obj{"label": "Go", "href": "/about"}}, `href="/about"`},
		"a callout":            {obj{"type": "callout", "content": []any{para("Tip")}}, `Tip`},
	} {
		if got := render(doc(c.block, para("After"))); !strings.Contains(got, c.want) || !strings.Contains(got, "After") || strings.Contains(got, "undefined") || strings.Contains(got, "null") {
			p.Errorf("%s: %q, want %q in it", name, got, c.want)
		}
		if a := p.do("editor", "POST", posts, map[string]any{"title": "Left out", "status": "draft", "author": p.id["editor"], "body": doc(c.block)}); a.code != 200 {
			p.Errorf("%s isn't saved: %s", name, a)
		}
	}
	p.clear(posts, `title="Left out"`)
	evil := `"><script>alert(1)</script>`
	for name, body := range map[string]any{
		"text":        doc(para(evil)),
		"code":        doc(obj{"type": "codeBlock", "attrs": obj{"language": evil}, "content": []any{text(evil)}}),
		"align":       doc(obj{"type": "paragraph", "attrs": obj{"align": evil}, "content": []any{text("x")}}),
		"level":       doc(obj{"type": "heading", "attrs": obj{"level": evil}, "content": []any{text("x")}}),
		"alt":         doc(obj{"type": "image", "attrs": obj{"src": "/assets/a.png", "alt": evil, "caption": evil, "size": evil}}),
		"button":      doc(obj{"type": "button", "attrs": obj{"label": evil, "href": "/", "look": evil, "align": evil}}),
		"section":     doc(obj{"type": "section", "attrs": obj{"background": evil, "width": evil}, "content": []any{para(evil)}}),
		"callout":     doc(obj{"type": "callout", "attrs": obj{"tone": evil}, "content": []any{para(evil)}}),
		"start":       doc(obj{"type": "orderedList", "attrs": obj{"start": evil}, "content": []any{obj{"type": "listItem", "content": []any{para("x")}}}}),
		"type":        doc(obj{"type": evil, "content": []any{para("x")}}),
		"mark":        doc(obj{"type": "paragraph", "content": []any{obj{"type": "text", "text": "x", "marks": []any{obj{"type": evil}}}}}),
		"proto":       doc(obj{"type": "__proto__"}, obj{"type": "constructor", "attrs": obj{"x": evil}}),
		"script link": doc(link("javascript:alert(1)"), button("javascript:alert(1)"), link("data:text/html,x"), link([]any{"javascript:alert(1)"})),
		"far picture": doc(image("https://example.org/x.png"), image("//example.org/x.png"), image("data:image/svg+xml,x"), image("/assets/a.png\" onerror=\"alert(1)")),
	} {
		got := render(body)
		for _, bad := range []string{"<script", "javascript:", "data:text", "data:image", `src="https://example.org`, `src="//example.org`, `" onerror`} {
			if strings.Contains(strings.ToLower(got), bad) {
				p.Errorf("%s has %s: %q", name, bad, got)
			}
		}
	}
}

// pressPreview: a preview link opens the one draft it's for, for an hour.
func pressPreview(p *press) {
	needs(p.T, "pb_hooks/pocketpress/preview.ts")
	draft := p.add(posts, map[string]any{"title": "Peek", "status": "draft", "author": p.id["author"], "body": doc(para("peekaboo"))})
	other := p.add(posts, map[string]any{"title": "Other", "status": "draft", "author": p.id["other"], "body": doc(para("notthisone"))})
	page := p.add(pressPages, map[string]any{"title": "Page", "status": "draft", "body": doc(para("peekpage"))})
	// the dashboard's Preview, for a post its author may open
	author := signIn(p.T, p.s, "author@press.example.com", pressPassword)
	if a := pageGet(p.T, p.s, "/_/posts/"+draft+"/preview", author); a.code != 303 || !strings.Contains(a.location, "/preview/posts/"+draft+"?") {
		p.Errorf("the dashboard's preview: %d to %q", a.code, a.location)
	}
	for _, c := range []struct{ kind, id, text string }{{"posts", draft, "peekaboo"}, {"pages", page, "peekpage"}} {
		u, _ := url.Parse(p.probe("preview", "previewLink", c.kind, c.id).(string))
		open := func(path string, q url.Values) pageAnswer { return pageGet(p.T, p.s, path+"?"+q.Encode(), nil) }
		if a := open(u.Path, u.Query()); a.code != 200 || !strings.Contains(a.body, c.text) {
			p.Errorf("a preview of %s: %d\n%.500s", c.kind, a.code, a.body)
		}
		change := func(name, value string) url.Values { q := u.Query(); q.Set(name, value); return q }
		for name, a := range map[string]pageAnswer{
			"another post":        open("/preview/posts/"+other, u.Query()),
			"the other kind":      open(map[string]string{"posts": "/preview/pages/", "pages": "/preview/posts/"}[c.kind]+c.id, u.Query()),
			"another collection":  open("/preview/staff/"+p.id["author"], u.Query()),
			"a later end":         open(u.Path, change("until", "4102444800")),
			"an end that passed":  open(u.Path, change("until", "1")),
			"an end that's text":  open(u.Path, change("until", "x")),
			"no key":              open(u.Path, change("key", "")),
			"another key":         open(u.Path, change("key", strings.Repeat("0", len(u.Query().Get("key"))))),
			"nothing in the link": open(u.Path, url.Values{}),
		} {
			if a.code < 400 || a.code >= 500 || strings.Contains(a.body, c.text) || strings.Contains(a.body, "notthisone") {
				p.Errorf("%s with %s: %d", c.kind, name, a.code)
			}
		}
	}
}

// pressDemoOff: an app is a demo only when its environment says so.
func pressDemoOff(p *press) {
	if on := p.ok("guest", "GET", "/press-probe", nil).json()["result"]; on != false {
		p.Errorf("demoMode() is %v", on)
	}
	for _, email := range demoLogins {
		if a := p.do("guest", "POST", "/api/collections/staff/auth-with-password", map[string]any{"identity": email, "password": demoPassword}); a.code != 400 {
			p.Errorf("the demo's login %s: %s", email, a)
		}
	}
	res, err := p.s.Client().Get(p.s.URL + "/")
	if err != nil {
		p.Fatal(err)
	}
	defer res.Body.Close()
	home, _ := io.ReadAll(res.Body)
	if got := res.Header.Get("X-Robots-Tag"); got != "" || strings.Contains(string(home), "noindex") || strings.Contains(string(home), demoLogins[0]) {
		p.Errorf("the home page is a demo's: X-Robots-Tag %q\n%.800s", got, home)
	}
}

const demoPassword = "pocketpress"

var demoLogins = []string{"ada@example.com", "edie@example.com", "arthur@example.com"}

// The same checks of a demo find one, so pressDemoOff looks at the right things.
func TestPocketPressDemo(t *testing.T) {
	t.Parallel()
	modetest.Run(t, modetest.Topology{
		Instances: []modetest.Inst{{ID: "press", From: createStarter(t, "pocketpress"), Files: map[string]string{"pb_pages/press-probe.ts": pressProbe}, Production: true}},
		Env:       []string{"POCKETPRESS_DEMO=1"},
	}, []modetest.Mode{modetest.Single}, func(t *testing.T, w *modetest.World) {
		s := w.Instance("press")
		p := &press{T: t, s: s, pool: pool(t, s), token: map[string]string{"guest": ""}}
		if on := p.ok("guest", "GET", "/press-probe", nil).json()["result"]; on != true {
			t.Errorf("demoMode() is %v", on)
		}
		t.Run("logins", func(t *testing.T) {
			needs(t, "pb_hooks/pocketpress/seed.ts")
			for _, email := range demoLogins {
				if signIn(t, s, email, demoPassword) == nil {
					t.Errorf("%s can't sign in to a demo", email)
				}
			}
			res, err := s.Client().Get(s.URL + "/")
			if err != nil {
				t.Fatal(err)
			}
			res.Body.Close()
			if !strings.Contains(res.Header.Get("X-Robots-Tag"), "noindex") {
				t.Errorf("a demo's X-Robots-Tag: %q", res.Header.Get("X-Robots-Tag"))
			}
		})
		t.Run("roles", func(t *testing.T) { demoRoles(p.at(t)) })
		t.Run("limits", func(t *testing.T) { demoLimits(p.at(t)) })
		t.Run("shares", func(t *testing.T) { demoShares(p.at(t)) })
		t.Run("sign-in for a program", func(t *testing.T) { demoAuthorize(p.at(t)) })
	})
}

// demoRoles: the three logins have their roles, can't change them, and get them back at a reset.
func demoRoles(p *press) {
	p.token["super"] = p.s.JWT()
	home := pageGet(p.T, p.s, "/", nil).body
	ids := map[string]string{} // by address
	look := func() map[string]string {
		p.Helper()
		found := map[string]string{}
		items, _ := p.ok("super", "GET", staff+"?expand=roles", nil).json()["items"].([]any)
		for _, r := range items {
			r := r.(map[string]any)
			names := []string{}
			expand, _ := r["expand"].(map[string]any)
			has, _ := expand["roles"].([]any)
			for _, role := range has {
				names = append(names, role.(map[string]any)["name"].(string))
			}
			email := r["email"].(string)
			ids[email] = r["id"].(string)
			found[email] = strings.Join(names, " ")
		}
		return found
	}
	want := map[string]string{"ada@example.com": "admin", "edie@example.com": "editor", "arthur@example.com": "author"}
	if got := look(); !maps.Equal(got, want) {
		p.Fatalf("the demo's logins: %v, want %v", got, want)
	}
	role := map[string]string{}
	items, _ := p.ok("super", "GET", roles, nil).json()["items"].([]any)
	for _, r := range items {
		role[r.(map[string]any)["name"].(string)] = r.(map[string]any)["id"].(string)
	}
	for _, email := range demoLogins {
		if !strings.Contains(home, email) {
			p.Errorf("the home page doesn't show %s", email)
		}
		p.token[email] = p.ok("guest", "POST", "/api/collections/staff/auth-with-password", map[string]any{"identity": email, "password": demoPassword}).str("token")
		c := signIn(p.T, p.s, email, demoPassword)
		for _, target := range demoLogins {
			at := staff + "/" + ids[target]
			for _, change := range []map[string]any{{"roles": []string{role["admin"]}}, {"roles+": role["admin"]}, {"roles-": role[want[target]]}, {"roles": ""}, {"name": "Mole"}} {
				if a := p.do(email, "PATCH", at, change); a.code < 400 {
					p.Errorf("%s changes %s with %v: %s", email, target, change, a)
				}
			}
		}
		if a := p.do(email, "PATCH", roles+"/"+role["author"], map[string]any{"scopes": []string{}}); a.code < 400 {
			p.Errorf("%s changes a role: %s", email, a)
		}
		for _, path := range []string{"/_/roles/", "/_/collections/staff"} {
			if a := pageGet(p.T, p.s, path, c); a.code != 404 {
				p.Errorf("%s at %s: %d, want 404", email, path, a.code)
			}
		}
	}
	if got := look(); !maps.Equal(got, want) {
		p.Fatalf("a demo login changed the roles: %v", got)
	}

	// a superuser's changes to the logins last until the reset
	p.ok("super", "PATCH", staff+"/"+ids["ada@example.com"], map[string]any{"roles": []string{}})
	p.ok("super", "PATCH", staff+"/"+ids["arthur@example.com"], map[string]any{"roles": []string{role["admin"], role["author"]}, "name": "Mole"})
	p.want("the editor's account goes", p.do("super", "DELETE", staff+"/"+ids["edie@example.com"], nil), 204)
	p.want("without a role", p.do("ada@example.com", "PATCH", pressSite, map[string]any{"tagline": "x"}), 404)
	kv := func(call string, args ...any) any {
		return p.ok("super", "POST", "/press-probe", map[string]any{"module": "kv", "call": call, "args": args}).json()["result"]
	}
	choices := "_superdash/prefs/" + p.ok("super", "GET", "/api/collections/staff", nil).str("id") + "/"
	kv("set", choices+ids["ada@example.com"], map[string]any{"dashboard": "superdash"})
	if n := len(kv("list", choices).([]any)); n == 0 {
		p.Error("the admin's choice of dashboard wasn't kept")
	}
	p.reset()
	if left := kv("list", choices).([]any); len(left) != 0 {
		p.Errorf("after a reset the logins still have a choice of dashboard: %v", left)
	}
	if got := look(); !maps.Equal(got, want) {
		p.Errorf("after a reset: %v, want %v", got, want)
	}
	if name := p.ok("super", "GET", staff+"/"+ids["arthur@example.com"], nil).str("name"); name != "Arthur" {
		p.Errorf("after a reset the author is called %q", name)
	}
	p.want("the admin after a reset, still signed in", p.do("ada@example.com", "PATCH", pressSite, map[string]any{"tagline": "x"}), 200)
}

// reset is the demo's hourly reset, now.
func (p *press) reset() {
	p.Helper()
	p.ok("super", "POST", "/press-probe", map[string]any{"module": "demo", "call": "reset", "args": []any{}})
}

// demoLimits: what a visitor can add between two resets has an end, also with many requests at once, and a reset leaves
// only the stock files.
func demoLimits(p *press) {
	p.token["super"] = p.s.JWT()
	p.reset()
	p.token["editor"] = p.ok("guest", "POST", "/api/collections/staff/auth-with-password", map[string]any{"identity": "edie@example.com", "password": demoPassword}).str("token")
	p.token["admin"] = p.ok("guest", "POST", "/api/collections/staff/auth-with-password", map[string]any{"identity": "ada@example.com", "password": demoPassword}).str("token")
	me := p.ok("editor", "GET", staff+"?filter="+url.QueryEscape(`name="Edie"`), nil).json()["items"].([]any)[0].(map[string]any)["id"].(string)
	folder := filepath.Join(p.s.Dir, "pb_data", "storage", p.ok("super", "GET", "/api/collections/media", nil).str("id"))
	files := func() (names []string) {
		_ = filepath.WalkDir(folder, func(path string, d os.DirEntry, err error) error {
			if err == nil && !d.IsDir() && !strings.HasSuffix(path, ".attrs") {
				name, _ := filepath.Rel(folder, path)
				names = append(names, name)
			}
			return nil
		})
		return names
	}
	stock := files()
	if len(stock) != 4 {
		p.Fatalf("the stock files: %v", stock)
	}
	// parallel sends n requests, 16 at a time, and counts the statuses.
	parallel := func(n int, send func(i int) answer) map[int]int {
		var mu sync.Mutex
		var wg sync.WaitGroup
		codes, next := map[int]int{}, make(chan int)
		for range 16 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for i := range next {
					a := send(i)
					mu.Lock()
					codes[a.code]++
					mu.Unlock()
				}
			}()
		}
		for i := range n {
			next <- i
		}
		close(next)
		wg.Wait()
		return codes
	}
	total := func(path string) float64 {
		n, _ := p.ok("super", "GET", path+"?perPage=1", nil).json()["totalItems"].(float64)
		return n
	}
	upload := func(int) answer {
		return p.form("editor", "POST", media, map[string]string{"uploaded_by": me}, "dot.png", dot)
	}

	if got := parallel(40, func(int) answer {
		return p.form("editor", "PATCH", media+"/stockmedia00001", nil, "dot.png", dot)
	}); got[400] != 40 || !slices.Equal(files(), stock) {
		p.Errorf("new files for a stock picture: %v, and the files are %v", got, files())
	}
	parallel(120, func(i int) answer {
		return p.do("editor", "POST", posts, map[string]any{"title": fmt.Sprint("Many ", i), "status": "draft", "author": me})
	})
	parallel(60, func(i int) answer {
		return p.do("admin", "POST", pressPages, map[string]any{"title": fmt.Sprint("Many ", i), "status": "draft"})
	})
	parallel(80, upload)
	if a, b, c := total(posts), total(pressPages), total(media); a != 100 || b != 30 || c != 60 {
		p.Errorf("the demo holds %v posts, %v pages and %v pictures, want 100, 30 and 60", a, b, c)
	}

	// uploads count after the picture is deleted too
	for _, r := range p.ok("super", "GET", media+"?perPage=200", nil).json()["items"].([]any) {
		if id := r.(map[string]any)["id"].(string); !strings.HasPrefix(id, "stockmedia") {
			p.do("editor", "DELETE", media+"/"+id, nil)
		}
	}
	got := parallel(260, func(i int) answer {
		a := upload(i)
		if a.code == 200 {
			p.do("editor", "DELETE", media+"/"+a.str("id"), nil)
		}
		return a
	})
	if got[200] > 200-56 || got[200] == 0 || got[429] == 0 {
		p.Errorf("uploads after the first 56: %v, want at most 144 to succeed", got)
	}

	// a smaller copy of a picture is never made
	stockFile := p.ok("editor", "GET", media+"/stockmedia00001", nil).str("file")
	for _, size := range []string{"320x240", "100x100"} {
		p.want("a picture with ?thumb="+size, p.do("guest", "GET", "/api/files/media/stockmedia00001/"+stockFile+"?thumb="+size, nil), 200)
	}
	for _, name := range files() {
		if strings.Contains(name, "thumbs_") {
			p.Errorf("the demo made a smaller copy: %s", name)
		}
	}

	// MCP clients: only on the visitor's computer, or a known one
	for address, code := range map[string]int{
		"http://127.0.0.1:5555/cb": 201, "http://localhost/cb": 201, "https://claude.ai/api/mcp/auth_callback": 201,
		"https://example.com/cb": 400, "https://claude.ai.example.com/cb": 400, "https://claude.ai@example.com/cb": 400, "http://127.0.0.1.example.com/cb": 400,
	} {
		a := p.do("guest", "POST", "/api/_c/oauth/v1/register", map[string]any{"client_name": "Test", "redirect_uris": []string{address}, "token_endpoint_auth_method": "none"})
		p.want("a client at "+address, a, code)
	}

	// a picture's own folder, and one no record has
	for _, dir := range []string{"stockmedia00001", "zzzzzzzzzzzzzzz"} {
		if err := os.MkdirAll(filepath.Join(folder, dir), 0o755); err != nil {
			p.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(folder, dir, "left.png"), dot, 0o644); err != nil {
			p.Fatal(err)
		}
	}
	p.reset()
	if now := files(); !slices.Equal(now, stock) {
		p.Errorf("a reset leaves the files %v, want %v", now, stock)
	}
	if a, b, c := total(posts), total(pressPages), total(media); a >= 100 || b >= 30 || c != 4 {
		p.Errorf("after a reset: %v posts, %v pages, %v pictures", a, b, c)
	}
	p.want("an upload after a reset", upload(0), 200)

	// saving the same post again and again: long texts reach the limit first
	id := p.ok("editor", "POST", posts, map[string]any{"title": "Again", "status": "draft", "author": me}).str("id")
	long := doc(para(strings.Repeat("x", 290000)))
	save := func(int) answer { return p.do("editor", "PATCH", posts+"/"+id, map[string]any{"body": long}) }
	if got := parallel(260, save); got[200] == 0 || got[200] > 64*1024*1024/290000 || got[429] == 0 {
		p.Errorf("saving a long post 260 times: %v", got)
	}
	p.want("a superuser saves after that", p.do("super", "PATCH", posts+"/"+id, map[string]any{"title": "By super"}), 200)
	p.reset()
	p.want("a save after a reset", p.do("editor", "PATCH", posts+"/stockpost000004", map[string]any{"excerpt": "x"}), 200)

	// sign-ins with a code that wait
	waiting := func(p *press) answer {
		return p.send("guest", "POST", "/api/_c/oauth/v1/device", "application/x-www-form-urlencoded", strings.NewReader("client_id=pocketone-cli"))
	}
	device := func(int) answer { return waiting(p) }
	p.want("the first sign-in with a code", device(0), 200)
	if got := parallel(100, device); got[200] != 19 || got[429] != 81 {
		p.Errorf("a hundred more: %v, want 19 to succeed", got)
	}
	if n, _ := p.ok("super", "GET", "/api/logs?perPage=1", nil).json()["totalItems"].(float64); n > 0 {
		p.Errorf("%v rows in the logs", n)
	}
}

// demoShares: one visitor can't use up what a demo takes for everyone.
func demoShares(p *press) {
	p.token["super"] = p.s.JWT()
	p.ok("super", "PATCH", "/api/settings", map[string]any{"trustedProxy": map[string]any{"headers": []string{"X-Forwarded-For"}}})
	defer p.ok("super", "PATCH", "/api/settings", map[string]any{"trustedProxy": map[string]any{"headers": []string{}}})
	p.reset()
	p.token["editor"] = p.ok("guest", "POST", "/api/collections/staff/auth-with-password", map[string]any{"identity": "edie@example.com", "password": demoPassword}).str("token")
	for _, r := range p.ok("super", "GET", "/api/collections/_oauth_server_codes/records", nil).json()["items"].([]any) {
		p.want("clear a sign-in", p.do("super", "DELETE", "/api/collections/_oauth_server_codes/records/"+r.(map[string]any)["id"].(string), nil), 204)
	}
	const one, two = "203.0.113.7", "203.0.113.8"
	times := func(n int, send func(i int) answer) map[int]int {
		codes := map[int]int{}
		for i := range n {
			codes[send(i).code]++
		}
		return codes
	}

	save := func(p *press) answer {
		return p.do("editor", "PATCH", posts+"/stockpost000004", map[string]any{"body": doc(para(strings.Repeat("x", 290000)))})
	}
	if got := times(80, func(int) answer { return save(p.from(one)) }); got[200] < 40 || got[429] == 0 {
		p.Errorf("one visitor saves a long post 80 times: %v", got)
	}
	p.want("another visitor saves", save(p.from(two)), 200)

	device := func(p *press) answer {
		return p.send("guest", "POST", "/api/_c/oauth/v1/device", "application/x-www-form-urlencoded", strings.NewReader("client_id=pocketone-cli"))
	}
	// the addresses of one IPv6 network are one visitor's
	if got := times(30, func(i int) answer { return device(p.from(fmt.Sprintf("2001:db8:0:1::%x", i+1))) }); got[200] != 10 || got[429] != 20 {
		p.Errorf("30 device sign-ins from one network: %v, want 10 to succeed", got)
	}
	p.want("a device sign-in from another network", device(p.from("2001:db8:0:2::1")), 200)

	upload := func(p *press) answer {
		a := p.form("editor", "POST", media, map[string]string{"uploaded_by": "demoeditor00001"}, "dot.png", dot)
		if a.code == 200 {
			p.do("editor", "DELETE", media+"/"+a.str("id"), nil)
		}
		return a
	}
	if got := times(60, func(int) answer { return upload(p.from("203.0.113.9")) }); got[200] != 50 || got[429] != 10 {
		p.Errorf("60 uploads by one visitor: %v, want 50 to succeed", got)
	}
	p.want("another visitor's upload", upload(p.from(two)), 200)
	p.reset()
	p.want("the first visitor saves after a reset", save(p.from(one)), 200)
}

var hiddenInput = regexp.MustCompile(`<input type="hidden" name="([^"]+)" value="([^"]*)">`)

// demoAuthorize: a demo login can't connect a program, which would leave a row each time. A superuser still can.
func demoAuthorize(p *press) {
	p.token["super"] = p.s.JWT()
	p.reset()
	const verifier, back = "a-verifier-that-is-long-enough-for-the-standard-0123456789", "http://127.0.0.1:9/callback"
	sum := sha256.Sum256([]byte(verifier))
	address := "/api/_c/oauth/v1/authorize?" + url.Values{
		"response_type": {"code"}, "client_id": {"pocketone-cli"}, "redirect_uri": {back}, "state": {"s"},
		"code_challenge": {base64.RawURLEncoding.EncodeToString(sum[:])}, "code_challenge_method": {"S256"},
	}.Encode()
	codes := func() float64 {
		n, _ := p.ok("super", "GET", "/api/collections/_oauth_server_codes/records?filter="+url.QueryEscape(`kind="code"`), nil).json()["totalItems"].(float64)
		return n
	}
	// browser signs in on the authorization page and returns a function that presses Allow.
	browser := func(collection, email, password string) func() (int, string, string) {
		cookies := map[string]string{}
		ask := func(form url.Values) (int, string, string) {
			method, body := "GET", io.Reader(nil)
			if form != nil {
				method, body = "POST", strings.NewReader(form.Encode())
			}
			req, _ := http.NewRequest(method, p.s.URL+address, body)
			if form != nil {
				req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
				req.Header.Set("Origin", p.s.URL)
			}
			for name, value := range cookies {
				req.AddCookie(&http.Cookie{Name: name, Value: value})
			}
			res, err := p.pool.Do(req)
			if err != nil {
				p.Fatal(err)
			}
			defer res.Body.Close()
			for _, c := range res.Cookies() {
				cookies[c.Name] = c.Value
			}
			out, _ := io.ReadAll(res.Body)
			return res.StatusCode, res.Header.Get("Location"), string(out)
		}
		with := func(page string, pairs ...string) url.Values {
			v := url.Values{}
			for _, m := range hiddenInput.FindAllStringSubmatch(page, -1) {
				v.Set(m[1], html.UnescapeString(m[2]))
			}
			maps.Copy(v, values(pairs...))
			return v
		}
		_, _, page := ask(nil)
		_, _, page = ask(with(page, "step", "use:"+collection))
		_, _, page = ask(with(page, "collection", collection, "email", email, "password", password, "step", "password"))
		if !strings.Contains(page, `value="allow"`) {
			_, _, page = ask(nil)
		}
		if !strings.Contains(page, `value="allow"`) {
			p.Fatalf("%s doesn't get to the question: %.1500s", email, page)
		}
		return func() (int, string, string) { return ask(with(page, "access", "full", "step", "allow")) }
	}
	for _, email := range demoLogins {
		allow := browser("staff", email, demoPassword)
		for range 25 {
			if code, to, _ := allow(); code < 400 || code >= 500 {
				p.Errorf("%s connects a program: %d to %q", email, code, to)
			}
		}
	}
	if n := codes(); n != 0 {
		p.Errorf("the demo logins left %v codes", n)
	}
	allow := browser("_superusers", modetest.SuperuserEmail, modetest.SuperuserPassword)
	_, to, _ := allow()
	u, _ := url.Parse(to)
	if u.Query().Get("code") == "" {
		p.Fatalf("a superuser gets no code: %q", to)
	}
	a := p.send("guest", "POST", "/api/_c/oauth/v1/token", "application/x-www-form-urlencoded", strings.NewReader(url.Values{
		"grant_type": {"authorization_code"}, "client_id": {"pocketone-cli"}, "code": {u.Query().Get("code")}, "redirect_uri": {back}, "code_verifier": {verifier},
	}.Encode()))
	if a.code != 200 || a.str("access_token") == "" {
		p.Errorf("a superuser's sign-in for a program: %s", a)
	}
	for range 25 {
		allow()
	}
	if n := codes(); n != 20 {
		p.Errorf("%v codes of a superuser wait, want 20", n)
	}
}

// pressFlow is TestModesStarters' closer look: a post is published and read, and staff sign in to the dashboard, as a
// single app and on a host.
func pressFlow(t *testing.T, s *modetest.Site) {
	t.Helper()
	p := newPress(t, s)
	p.ok("editor", "POST", posts, map[string]any{"title": "Hello", "slug": "press-hello", "status": "published", "author": p.id["editor"], "body": doc(para("Hello from the press"))})
	if a := p.ok("guest", "GET", posts+"?filter="+url.QueryEscape(`slug="press-hello"`), nil); !strings.Contains(string(a.body), "Hello from the press") {
		t.Errorf("a visitor can't read the post: %s", a)
	}
	p.want("an author publishes", p.do("author", "POST", posts, map[string]any{"title": "No", "status": "published", "author": p.id["author"]}), 400)
	for who, email := range map[string]string{"author": "author@press.example.com", "editor": mailSecret + "-b@press.example.com"} {
		c := signIn(t, s, email, pressPassword)
		if c == nil {
			t.Fatalf("the %s can't sign in", who)
		}
		if a := pageGet(t, s, "/_/posts/", c); a.code != 200 {
			t.Errorf("%s: posts: %d\n%.500s", who, a.code, a.body)
		}
		if a := pageGet(t, s, "/_/collections/", c); a.code != 404 {
			t.Errorf("%s: collections: %d, want 404", who, a.code)
		}
	}
	if signIn(t, s, "member@press.example.com", pressPassword) != nil {
		t.Error("an account in users signed in to the dashboard")
	}
	t.Run("post", func(t *testing.T) {
		needs(t, "pb_pages/blog")
		if a := pageGet(t, s, "/blog/press-hello", nil); a.code != 200 || !strings.Contains(a.body, "Hello from the press") {
			t.Errorf("the post's page: %d\n%.500s", a.code, a.body)
		}
	})
}
