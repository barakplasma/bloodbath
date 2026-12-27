package pages_test

// The comments of the PocketPress starter: readers' accounts, what each account may do with a comment, the limits, and the
// demo. The staff and the helpers are pocketpress_test.go's.

import (
	"bufio"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"pocketone.dev/ext/extkit/modetest"
)

const (
	comments   = "/api/collections/comments/records"
	stockPost  = "stockpost000001"
	introAt    = "/blog/introducing-pocketpress"
	readerPass = "reader-password-1"
)

// visitor is one browser, from an address of its own.
type visitor struct {
	*press
	ip      string
	cookies map[string]*http.Cookie
}

var lastIP atomic.Int32

// visitor is a new one. The app trusts X-Forwarded-For in these tests, as it does behind a proxy.
func (p *press) visitor() *visitor {
	n := lastIP.Add(1)
	return &visitor{press: p, ip: fmt.Sprintf("198.51.%d.%d", n/250, n%250+1), cookies: map[string]*http.Cookie{}}
}

func (p *press) trustProxy() {
	p.Helper()
	p.ok("super", "PATCH", "/api/settings", obj{"trustedProxy": obj{"headers": []string{"X-Forwarded-For"}}})
}

func (v *visitor) send(method, path string, form url.Values, headers map[string]string) pageAnswer {
	v.Helper()
	a, err := v.try(method, path, form, headers)
	if err != nil {
		v.Fatal(err)
	}
	if a.code == 500 {
		v.Fatalf("%s %s: %d %s", method, path, a.code, a.body)
	}
	return a
}

func (v *visitor) try(method, path string, form url.Values, headers map[string]string) (pageAnswer, error) {
	var body io.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	}
	req, err := http.NewRequest(method, v.s.URL+path, body)
	if err != nil {
		return pageAnswer{}, err
	}
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	req.Header.Set("X-Forwarded-For", v.ip)
	for k, h := range headers {
		req.Header.Set(k, h)
	}
	for _, c := range v.cookies {
		req.AddCookie(c)
	}
	res, err := v.pool.Do(req)
	if err != nil {
		return pageAnswer{}, err
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	for _, c := range res.Cookies() {
		if c.MaxAge < 0 || c.Value == "" {
			delete(v.cookies, c.Name)
		} else {
			v.cookies[c.Name] = c
		}
	}
	return pageAnswer{code: res.StatusCode, ctype: res.Header.Get("Content-Type"), location: res.Header.Get("Location"), body: string(b), cookies: res.Cookies()}, nil
}

func (v *visitor) get(path string) pageAnswer { v.Helper(); return v.send("GET", path, nil, nil) }
func (v *visitor) post(path string, pairs ...string) pageAnswer {
	v.Helper()
	return v.send("POST", path, values(pairs...), nil)
}

func (v *visitor) shows(what string, a pageAnswer, code int, texts ...string) {
	v.Helper()
	if a.code != code {
		v.Errorf("%s: %d, want %d: %.300s", what, a.code, code, mainOf(a.body))
	}
	for _, s := range texts {
		if !strings.Contains(a.body, s) && !strings.Contains(html.UnescapeString(a.body), s) {
			v.Errorf("%s: no %q in %.1200s", what, s, mainOf(a.body))
		}
	}
}

func mainOf(page string) string {
	if _, after, ok := strings.Cut(page, "<main"); ok {
		return after
	}
	return page
}

func (v *visitor) goes(what string, a pageAnswer, to string) {
	v.Helper()
	if a.code != 303 || a.location != to {
		v.Errorf("%s: %d to %q, want 303 to %q: %.500s", what, a.code, a.location, to, mainOf(a.body))
	}
}

// signIn signs in on the site's own page.
func (v *visitor) signIn(email, password string) *visitor {
	v.Helper()
	v.goes("signing in "+email, v.post("/account/sign-in", "email", email, "password", password), "/account")
	return v
}

// reader makes a reader as the superuser. The token is p.token[who].
func (p *press) reader(who string, more obj) string {
	p.Helper()
	email := who + "@readers.example.com"
	p.id[who] = p.add("/api/collections/users/records", with(obj{"email": email, "password": readerPass, "passwordConfirm": readerPass, "verified": true, "name": who}, more))
	code, b := p.raw("203.0.113.7", "", "POST", "/api/collections/users/auth-with-password", obj{"identity": email, "password": readerPass})
	if code != 200 {
		p.Fatalf("%s: %d %s", who, code, b)
	}
	p.token[who] = answer{code, b}.str("token")
	return p.id[who]
}

// raw is an API request from an address.
func (p *press) raw(ip, token, method, path string, body any) (int, []byte) {
	b, _ := json.Marshal(body)
	req, err := http.NewRequest(method, p.s.URL+path, strings.NewReader(string(b)))
	if err != nil {
		p.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Forwarded-For", ip)
	req.Header.Set("Authorization", token)
	res, err := p.pool.Do(req)
	if err != nil {
		return 0, []byte(err.Error())
	}
	defer res.Body.Close()
	out, _ := io.ReadAll(res.Body)
	return res.StatusCode, out
}

func (p *press) says(who, text string) answer {
	p.Helper()
	code, b := p.raw(p.visitor().ip, p.token[who], "POST", comments, obj{"post": stockPost, "body": text})
	return answer{code, b}
}

// comment makes one as the superuser.
func (p *press) comment(reader, state, text string) string {
	p.Helper()
	return p.add(comments, obj{"post": stockPost, "reader": reader, "state": state, "body": text})
}

func (p *press) count(path, filter string) int {
	p.Helper()
	return int(p.ok("super", "GET", path+"?perPage=1&filter="+url.QueryEscape(filter), nil).json()["totalItems"].(float64))
}

// clearLimits starts every count again.
func (p *press) clearLimits() {
	p.Helper()
	p.clear("/api/collections/comment_limits/records", "id != ''")
}

func commentsRun(t *testing.T, inst modetest.Inst, env []string, checks map[string]func(*press), order ...string) {
	t.Helper()
	inst.ID, inst.From = "press", createStarter(t, "pocketpress")
	modetest.Run(t, modetest.Topology{Instances: []modetest.Inst{inst}, Env: env}, []modetest.Mode{modetest.Single}, func(t *testing.T, w *modetest.World) {
		p := newPress(t, w.Instance("press"))
		p.trustProxy()
		for _, name := range order {
			t.Run(name, func(t *testing.T) {
				q := p.at(t)
				q.clearLimits()
				checks[name](q)
			})
		}
	})
}

// In dev mode the mail trap gets the mail, so accounts work with nothing set up.
func TestPocketPressComments(t *testing.T) {
	t.Parallel()
	modetest.Bin(t)
	commentsRun(t, modetest.Inst{}, nil, map[string]func(*press){
		"Account": commentAccount, "Taken": commentTakenAddress, "Rules": commentRules, "States": commentStates, "Text": commentText,
		"Closed": commentClosed, "Moderation": commentModeration, "Forms": commentForms, "Private": commentPrivate, "Limits": commentLimits,
		"Mails": commentMails, "Session": commentSession, "Moment": commentMoment, "Password": commentPassword, "Share": commentMailShare,
		"Again": commentBlockedAgain, "Names": commentNames, "Proxy": commentProxy, "Links": commentLinks,
	}, "Account", "Taken", "Rules", "States", "Text", "Closed", "Moderation", "Forms", "Private", "Limits", "Mails", "Session", "Moment",
		"Password", "Share", "Again", "Names", "Proxy", "Links")
}

var tokenLink = regexp.MustCompile(`/account/(confirm|reset)\?token=([\w.-]+)`)

// mailTo is the newest message to an address, and the page its link opens.
func (p *press) mailTo(email string) (modetest.TrapMessage, string) {
	p.Helper()
	var found modetest.TrapMessage
	modetest.WaitFor(p.T, "a message to "+email, 15*time.Second, func() (bool, string) {
		list := p.s.Trap().List()
		for _, m := range list {
			if slices.Contains(m.RcptTo, email) && m.ID > found.ID {
				found = m
			}
		}
		return found.ID != 0, fmt.Sprintf("%d messages", len(list))
	})
	m := p.s.Trap().Message(found.ID)
	return m, tokenLink.FindString(m.HTML)
}

func (p *press) mails(email string) (n int) {
	p.Helper()
	for _, m := range p.s.Trap().List() {
		if slices.Contains(m.RcptTo, email) {
			n++
		}
	}
	return n
}

// commentAccount: a visitor makes an account, comments, changes the account and deletes it.
func commentAccount(p *press) {
	v, email := p.visitor(), "rosa@readers.example.com"
	v.shows("the post", v.get(introAt), 200, "Comments", `href="/account/sign-in?next=`+introAt, `href="/account/sign-up?next=`+introAt)
	v.shows("sign up", v.get("/account/sign-up?next="+introAt), 200, `name="email"`, `content="noindex"`)
	v.shows("half an address", v.post("/account/sign-up", "email", "rosa"), 400, "whole email address")
	v.shows("signing up", v.post("/account/sign-up", "email", email), 200, "Look at your email", email)
	if v.cookies["pb_auth"] != nil {
		p.Error("signed in before the address was confirmed")
	}
	m, link := p.mailTo(email)
	if !strings.HasPrefix(link, "/account/confirm?") || !strings.Contains(m.Subject, "Confirm") {
		p.Fatalf("the mail: %s, link %q", m.Subject, link)
	}
	v.shows("the link", v.get(link), 200, email, `name="password"`)
	if n := p.count("/api/collections/users/records", `email = "`+email+`" && verified = true`); n != 0 {
		p.Error("opening the link confirmed the address: programs that check mail open links too")
	}
	v.shows("no name", v.post(link, "name", "rosa@x.org", "password", readerPass), 400, "email or web address")
	v.shows("a short password", v.post(link, "name", "Rosa", "password", "short"), 400, "at least 8")
	v.goes("finishing", v.post(link, "name", " Rosa ", "password", readerPass), introAt+"#comments")
	c := v.cookies["pb_auth"]
	if c == nil || !c.HttpOnly || c.SameSite != http.SameSiteLaxMode || c.Secure {
		p.Fatalf("the session's cookie: %+v", c)
	}
	v.shows("the link again", p.visitor().get(link), 400, "used already")

	page := v.get(introAt)
	v.shows("signed in", page, 200, "Your account is ready.", `name="body"`, "under the name Rosa", "first comment waits")
	v.goes("the first comment", v.post(introAt, "body", "Hello <b>there</b>\nsecond line"), introAt+"?comments=last#comments")
	v.shows("their own view", v.get(introAt), 200, "Hello &lt;b&gt;there&lt;/b&gt;\nsecond line", "Waiting for approval")
	if strings.Contains(p.visitor().get(introAt).body, "second line") {
		p.Error("a waiting comment is public")
	}

	v.shows("their account", v.get("/account"), 200, email, `value="Rosa"`)
	v.goes("another name", v.post("/account", "action", "name", "name", "Rosie"), "/account")
	v.shows("the wrong password", v.post("/account", "action", "password", "old", "nope", "password", "another-password"), 400, "isn't your password")
	other := p.visitor().signIn(email, readerPass)
	v.goes("another password", v.post("/account", "action", "password", "old", readerPass, "password", "another-password"), "/account")
	v.shows("after the new password", v.get("/account"), 200, "Rosie", "password is changed")
	other.goes("another browser after it", other.get("/account"), "/account/sign-in")
	v.goes("signing out", v.post("/account/sign-out"), "/account/sign-in")
	v.goes("signed out", v.get("/account"), "/account/sign-in")
	v.shows("the old password", v.post("/account/sign-in", "email", email, "password", readerPass), 400, "match an account")

	v.shows("forgot", v.post("/account/forgot", "email", email), 200, "If <strong>")
	modetest.WaitFor(p.T, "the second mail", 15*time.Second, func() (bool, string) { n := p.mails(email); return n == 2, fmt.Sprint(n) })
	_, link = p.mailTo(email)
	if !strings.HasPrefix(link, "/account/reset?") {
		p.Fatalf("the link for a new password: %q", link)
	}
	v.shows("that link", v.get(link), 200, email)
	v.goes("the new one", v.post(link, "password", readerPass), "/account")
	v.shows("that link again", v.get(link), 400, "used already")

	v.shows("deleting", v.get("/account/delete"), 200, "your comment", "can't be undone")
	v.shows("deleting with the wrong password", v.post("/account/delete", "password", "nope-nope"), 400, "isn't your password")
	v.goes("deleting it", v.post("/account/delete", "password", readerPass), "/account/sign-in")
	if n := p.count("/api/collections/users/records", `email = "`+email+`"`) + p.count(comments, `body ~ "second line"`); n != 0 {
		p.Errorf("%d records are left of a deleted account", n)
	}
}

// commentTakenAddress: nobody learns from the site or the API whether an address has an account.
func commentTakenAddress(p *press) {
	p.reader("known", nil)
	p.reader("unsure", obj{"verified": false})
	same := func(what, path string, pairs func(email string) []string) {
		p.Helper()
		var bodies []string
		for _, email := range []string{"known@readers.example.com", "unsure@readers.example.com", "nobody@readers.example.com"} {
			a := p.visitor().post(path, pairs(email)...)
			bodies = append(bodies, fmt.Sprint(a.code, strings.ReplaceAll(a.body, email, "EMAIL")))
		}
		if bodies[0] != bodies[1] || bodies[0] != bodies[2] {
			p.Errorf("%s says whether an address has an account:\n%.600s\n%.600s\n%.600s", what, mainOf(bodies[0]), mainOf(bodies[1]), mainOf(bodies[2]))
		}
	}
	same("sign-up", "/account/sign-up", func(e string) []string { return []string{"email", e} })
	same("forgot", "/account/forgot", func(e string) []string { return []string{"email", e} })
	same("sign-in", "/account/sign-in", func(e string) []string { return []string{"email", e, "password", "wrong-password"} })
	if m, _ := p.mailTo("known@readers.example.com"); !strings.Contains(m.Text+m.HTML, "You have an account already") {
		p.Errorf("the mail to someone with an account: %s", m.Text)
	}
	v := p.visitor()
	v.shows("the account as it was", v.post("/account/sign-in", "email", "known@readers.example.com", "password", readerPass), 303)

	for _, who := range []string{"guest", "member", "author", "admin"} {
		for _, email := range []string{"known@readers.example.com", "fresh@readers.example.com"} {
			a := p.do(who, "POST", "/api/collections/users/records", obj{"email": email, "password": readerPass, "passwordConfirm": readerPass, "name": "X"})
			if a.code != 400 || a.field("email") {
				p.Errorf("%s makes an account through the API: %s", who, a)
			}
		}
		for _, action := range []string{"request-verification", "request-password-reset", "request-otp", "request-email-change"} {
			for _, collection := range []string{"users", "_pb_users_auth_"} {
				p.want(who+" "+action, p.do(who, "POST", "/api/collections/"+collection+"/"+action, obj{"email": "known@readers.example.com", "newEmail": "x@example.com"}), 403)
			}
		}
	}
}

// commentRules: who may see, write, change and delete a comment through the API.
func commentRules(p *press) {
	p.reader("mia", nil)
	p.reader("max", nil)
	p.reader("unconfirmed", obj{"verified": false})
	p.reader("blocked", nil)
	p.ok("super", "PATCH", "/api/collections/users/records/"+p.id["blocked"], obj{"blocked": true})
	p.reader("nameless", obj{"name": ""})
	moderators := []string{"editor", "admin", "super"}
	everyone := append(slices.Clone(everybody), "mia", "max", "unconfirmed", "blocked", "nameless")

	staffWrite := []string{"author", "other", "free", "helper", "editor", "pager", "admin"}
	for _, who := range everyone {
		a := p.says(who, "By "+who)
		want := 400
		if who == "super" {
			continue // sets what they like
		}
		if slices.Contains(staffWrite, who) || who == "mia" || who == "max" {
			want = 200
		} else if who == "blocked" || who == "nameless" || who == "member" {
			want = 403
		}
		p.want(who+" comments", a, want)
		if want != 200 {
			continue
		}
		field, state := "reader", "waiting"
		if slices.Contains(staffWrite, who) {
			field, state = "staff", "shown"
		}
		if a.str(field) != p.id[who] || a.str("state") != state {
			p.Errorf("%s: %s", who, a)
		}
	}
	// what's sent for the author and the state counts for nothing
	forged := p.ok("max", "POST", comments, obj{"post": stockPost, "body": "Forged", "state": "shown", "reader": p.id["mia"], "staff": p.id["admin"], "created": "2020-01-01 00:00:00.000Z"})
	if forged.str("reader") != p.id["max"] || forged.str("staff") != "" || forged.str("state") != "waiting" || strings.HasPrefix(forged.str("created"), "2020") {
		p.Errorf("a forged comment: %s", forged)
	}

	for _, state := range []string{"waiting", "shown", "hidden"} {
		id := p.comment(p.id["mia"], state, "Mia's "+state)
		for _, who := range everyone {
			moderates, mine := slices.Contains(moderators, who), who == "mia"
			code := func(may bool) int {
				if may {
					return 200
				}
				return 404
			}
			p.want(who+" reads a "+state+" one", p.do(who, "GET", comments+"/"+id, nil), code(moderates || mine))
			p.want(who+" changes the state of a "+state+" one", p.do(who, "PATCH", comments+"/"+id, obj{"state": state}), code(moderates))
			for _, change := range []obj{{"body": "Other words"}, {"reader": p.id["max"]}, {"staff": p.id["author"]}, {"post": "stockpost000002"}} {
				a := p.do(who, "PATCH", comments+"/"+id, change)
				if who != "super" && a.code == 200 {
					p.Errorf("%s changes %v of someone's comment", who, change)
				}
				if who == "super" {
					p.want("super puts it back", p.do("super", "PATCH", comments+"/"+id, obj{"body": "Mia's " + state, "reader": p.id["mia"], "staff": "", "post": stockPost}), 200)
				}
			}
			if !moderates && !mine {
				p.want(who+" deletes a "+state+" one", p.do(who, "DELETE", comments+"/"+id, nil), 404)
			}
		}
	}
	for _, who := range []string{"mia", "editor", "admin"} {
		p.want(who+" deletes", p.do(who, "DELETE", comments+"/"+p.comment(p.id["mia"], "shown", "To delete by "+who), nil), 204)
	}
	// a list has only what an account may read, and a filter tells it nothing else
	for _, who := range everyone {
		items, _ := p.do(who, "GET", comments+"?perPage=200", nil).json()["items"].([]any)
		for _, i := range items {
			c := i.(obj)
			if !slices.Contains(moderators, who) && c["reader"] != p.id[who] && c["staff"] != p.id[who] {
				p.Errorf("%s's list has a comment by someone else: %v", who, c)
			}
		}
	}
	for _, who := range []string{"mia", "author", "editor", "admin", "guest"} {
		for _, q := range []string{`reader.email ~ "max"`, `reader.blocked = true`, `reader.name = "max"`} {
			a := p.do(who, "GET", comments+"?expand=reader&filter="+url.QueryEscape(q), nil)
			if strings.Contains(string(a.body), "@readers.example.com") {
				p.Errorf("%s reads an address with %s: %s", who, q, a)
			}
		}
		a := p.do(who, "GET", "/api/collections/users/records/"+p.id["max"], nil)
		p.want(who+" reads a reader", a, 404)
		p.want(who+" reads the limits", p.do(who, "GET", "/api/collections/comment_limits/records", nil), 403)
		p.want(who+" changes a reader", p.do(who, "PATCH", "/api/collections/users/records/"+p.id["mia"], obj{"name": "Else"}), 403)
		p.want(who+" deletes a reader", p.do(who, "DELETE", "/api/collections/users/records/"+p.id["mia"], nil), 403)
	}
	// a reader isn't staff, whatever they try
	if signIn(p.T, p.s, "mia@readers.example.com", readerPass) != nil {
		p.Error("a reader signs in to the dashboard")
	}
	p.want("a reader joins the staff", p.do("mia", "POST", "/api/collections/staff/records", obj{"email": "m@example.com", "password": readerPass, "passwordConfirm": readerPass, "name": "M"}), 403)
}

// commentStates: the first comment waits, and once one is on the site the next are too. A block takes them off.
func commentStates(p *press) {
	p.reader("ivy", nil)
	first := p.says("ivy", "One").str("id")
	if s := p.says("ivy", "Two").str("state"); s != "waiting" {
		p.Errorf("the second before an approval: %s", s)
	}
	p.want("the same words", p.says("ivy", "One"), 400)
	p.ok("editor", "PATCH", comments+"/"+first, obj{"state": "shown"})
	if s := p.says("ivy", "Three").str("state"); s != "shown" {
		p.Errorf("after an approval: %s", s)
	}
	for _, id := range []string{"nosuchpost00000", p.add(posts, obj{"title": "Draft", "status": "draft", "slug": "a-draft"}), p.add(posts, obj{"title": "Later", "status": "published", "slug": "later", "published_at": "2099-01-01 00:00:00.000Z"})} {
		a := p.do("ivy", "POST", comments, obj{"post": id, "body": "Psst"})
		if a.code != 400 {
			p.Errorf("a comment on a post that isn't out: %s", a)
		}
	}
}

// commentText: a comment is plain text, and stays what was typed.
func commentText(p *press) {
	p.reader("tex", nil)
	p.ok("editor", "PATCH", comments+"/"+p.says("tex", "Start").str("id"), obj{"state": "shown"})
	p.clearLimits()
	for in, want := range map[string]string{
		" one\r\ntwo\n\n\n\nthree ": "one\ntwo\n\nthree",
		"a\u202eb\u200bc\u0000d":    "abcd",
		"👩‍👩‍👧 ok":                  "👩👩👧 ok",
	} {
		if got := p.says("tex", in).str("body"); got != want {
			p.Errorf("%q is saved as %q, want %q", in, got, want)
		}
	}
	for _, in := range []string{"", " \n ", "\u200b", strings.Repeat("x", 2001)} {
		p.want(fmt.Sprintf("%.5q", in), p.says("tex", in), 400)
	}
	p.clearLimits()
	p.want("2000 characters", p.says("tex", strings.Repeat("é", 2000)), 200)
	p.want("markup", p.says("tex", `<script>alert(1)</script> [x](javascript:1) https://spam.example.com`), 200)
	page := p.visitor().get(introAt + "?comments=last").body
	if strings.Contains(page, "<script>alert") || strings.Contains(page, `href="https://spam`) || !strings.Contains(page, "&lt;script&gt;alert(1)&lt;/script&gt; [x](javascript:1) https://spam.example.com") {
		p.Errorf("markup in a comment: %.3000s", mainOf(page))
	}
	p.clear(comments, `reader = "`+p.id["tex"]+`"`)
}

// commentClosed: a post can close its comments and the site can turn them off.
func commentClosed(p *press) {
	id := p.reader("cleo", nil)
	p.comment(id, "shown", "Before it closed")
	v := p.visitor().signIn("cleo@readers.example.com", readerPass)
	closed := func(field string, path string, on bool) { p.ok("editor", "PATCH", path, obj{field: on}) }
	closed("comments_closed", posts+"/"+stockPost, true)
	v.shows("a closed post", v.get(introAt), 200, "Before it closed", "are closed")
	v.shows("a comment on it", v.post(introAt, "body", "Late"), 400, "take comments")
	p.want("through the API", p.says("cleo", "Late"), 400)
	closed("comments_closed", posts+"/"+stockPost, false)

	p.ok("admin", "PATCH", "/api/collections/site/records/pocketpresssite", obj{"comments": false})
	if page := v.get(introAt); page.code != 200 || strings.Contains(page.body, `id="comments"`) || strings.Contains(page.body, "Before it closed") {
		p.Errorf("comments are off, and the post has them: %d", page.code)
	}
	v.shows("a comment", v.post(introAt, "body", "Late"), 404)
	p.want("through the API", p.says("cleo", "Late"), 400)
	guest := p.visitor()
	guest.shows("sign-up", guest.get("/account/sign-up"), 200, "aren't open")
	guest.shows("signing up", guest.post("/account/sign-up", "email", "off@readers.example.com"), 403)
	v.shows("their account", v.get("/account"), 200, "Delete your account")
	p.ok("admin", "PATCH", "/api/collections/site/records/pocketpresssite", obj{"comments": true})
	p.want("an author turns them off", p.do("author", "PATCH", "/api/collections/site/records/pocketpresssite", obj{"comments": false}), 404)

	// a post that isn't out shows nothing, its comments included
	p.ok("super", "PATCH", posts+"/"+stockPost, obj{"status": "draft"})
	v.shows("a post taken off the site", v.get(introAt), 404)
	p.ok("super", "PATCH", posts+"/"+stockPost, obj{"status": "published"})
}

// commentModeration: the Comments tab in the dashboard.
func commentModeration(p *press) {
	id := p.reader("mona", nil)
	waiting := p.comment(id, "waiting", "Mona waits")
	open := func(who, path string) pageAnswer {
		return pageGet(p.T, p.s, path, signIn(p.T, p.s, mail(who), pressPassword))
	}
	for _, who := range []string{"author", "free", "helper", "pager", "none"} {
		for _, path := range []string{"/_/comments/", "/_/comments/" + waiting + "/delete", "/_/comments/" + waiting + "/block"} {
			c := signIn(p.T, p.s, mail(who), pressPassword)
			if a := pageGet(p.T, p.s, path, c); a.code == 200 && strings.Contains(a.body, "Mona") {
				p.Errorf("%s opens %s", who, path)
			}
			pagePost(p.T, p.s, path, values("action", "shown:"+waiting), c)
		}
	}
	if n := p.count(comments, `id = "`+waiting+`" && state = "waiting"`); n != 1 {
		p.Fatal("someone without the scope moderated a comment")
	}
	if n := p.count("/api/collections/users/records", `id = "`+id+`" && blocked = true`); n != 0 {
		p.Fatal("someone without the scope blocked a reader")
	}
	if a := open("editor", "/_/"); !strings.Contains(a.body, "to approve") {
		p.Error("an editor's home page doesn't say a comment is waiting")
	}
	c := signIn(p.T, p.s, mail("editor"), pressPassword)
	do := func(path string, pairs ...string) {
		p.Helper()
		if a := pagePost(p.T, p.s, path, values(pairs...), c); a.code != 303 {
			p.Errorf("%s %v: %d %.600s", path, pairs, a.code, mainOf(a.body))
		}
	}
	see := func(show, text string, want bool) {
		p.Helper()
		a := pageGet(p.T, p.s, "/_/comments/?show="+show, c)
		if a.code != 200 || strings.Contains(a.body, text) != want {
			p.Errorf("%s: %d, %q is there: %v, want %v\n%.1500s", show, a.code, text, !want, want, mainOf(a.body))
		}
		if strings.Contains(a.body, "@readers.example.com") {
			p.Errorf("%s shows an address", show)
		}
	}
	see("", "Mona waits", true)
	see("shown", "Mona waits", false)
	do("/_/comments/", "action", "shown:"+waiting)
	see("shown", "Mona waits", true)
	if !strings.Contains(p.visitor().get(introAt+"?comments=last").body, "Mona waits") {
		p.Error("an approved comment isn't on the site")
	}
	do("/_/comments/?show=shown", "action", "hidden:"+waiting)
	see("hidden", "Mona waits", true)
	if strings.Contains(p.visitor().get(introAt+"?comments=last").body, "Mona waits") {
		p.Error("a hidden comment is on the site")
	}
	do("/_/comments/?show=hidden", "action", "shown:"+waiting)
	v := p.visitor().signIn("mona@readers.example.com", readerPass)
	do("/_/comments/" + waiting + "/block")
	see("hidden", "Mona waits", true)
	see("blocked", "mona", true)
	v.shows("blocked", v.get(introAt), 200, "can't comment here")
	v.shows("a blocked reader writes", v.post(introAt, "body", "Still here"), 403)
	p.want("and through the API", p.says("mona", "Still here"), 403)
	do("/_/comments/?show=blocked", "action", "unblock:"+id)
	see("blocked", "mona", false)
	v.shows("unblocked", v.get(introAt), 200, `name="body"`)
	do("/_/comments/" + waiting + "/delete")
	if p.count(comments, `id = "`+waiting+`"`) != 0 {
		p.Error("a deleted comment is still there")
	}
	// the emails' links start with the app's address, which a new app has yet to be told
	if a := open("editor", "/_/comments/"); !strings.Contains(a.body, "wrong address") {
		p.Error("the dashboard doesn't say that the application URL isn't this site's")
	}
	p.ok("super", "PATCH", "/api/settings", obj{"meta": obj{"appURL": p.s.URL}})
	if a := open("editor", "/_/comments/"); strings.Contains(a.body, "wrong address") {
		p.Errorf("the dashboard warns about the right application URL %s: %.1500s", p.s.URL, mainOf(a.body))
	}
	// the switches in the forms
	admin := signIn(p.T, p.s, mail("admin"), pressPassword)
	page := pageGet(p.T, p.s, "/_/site/", admin).body
	if !regexp.MustCompile(`name="comments"[^>]*checked|checked[^>]*name="comments"`).MatchString(page) {
		p.Error("Site settings don't show that comments are on")
	}
	if !strings.Contains(pageGet(p.T, p.s, "/_/posts/"+stockPost, admin).body, `name="comments_closed"`) {
		p.Error("a post's form can't close its comments")
	}
}

// commentForms: other sites can't send the forms, and a reader reaches only what's theirs.
func commentForms(p *press) {
	p.reader("finn", nil)
	id := p.reader("fay", nil)
	theirs := p.comment(id, "shown", "Fay's own")
	v := p.visitor().signIn("finn@readers.example.com", readerPass)
	host := strings.TrimPrefix(p.s.URL, "http://")
	forms := map[string]url.Values{
		introAt: values("body", "Sent from elsewhere"), "/account": values("action", "name", "name", "Elsewhere"),
		"/account/sign-in": values("email", "fay@readers.example.com", "password", readerPass), "/account/sign-out": values(),
		"/account/sign-up": values("email", "else@readers.example.com"), "/account/forgot": values("email", "fay@readers.example.com"),
		"/account/delete": values("password", readerPass), "/account/confirm?token=x": values(), "/account/reset?token=x": values(),
	}
	for path, form := range forms {
		for _, h := range []map[string]string{
			{"Sec-Fetch-Site": "cross-site"}, {"Sec-Fetch-Site": "same-site"}, {"Origin": "https://evil.example.com"}, {"Origin": "null"},
			{"Origin": "https://evil.example.com", "Referer": p.s.URL}, {"Sec-Fetch-Site": "cross-site", "Origin": "http://" + host},
		} {
			if a := v.send("POST", path, form, h); a.code != 403 {
				p.Errorf("%s from another site (%v): %d", path, h, a.code)
			}
		}
	}
	if a := v.send("POST", introAt, values("body", "From here"), map[string]string{"Origin": p.s.URL, "Sec-Fetch-Site": "same-origin"}); a.code != 303 {
		p.Errorf("a form of this site: %d", a.code)
	}
	v.shows("deleting someone's", v.post(introAt, "delete", theirs), 403)
	if p.count(comments, `id = "`+theirs+`"`) != 1 {
		p.Error("a reader deleted someone else's comment")
	}
	mine := p.ok("super", "GET", comments+"?filter="+url.QueryEscape(`reader = "`+p.id["finn"]+`"`), nil).json()["items"].([]any)[0].(obj)["id"].(string)
	v.goes("deleting their own", v.post(introAt, "delete", mine), introAt+"#comments")
	for _, next := range []string{"https://evil.example.com", "//evil.example.com", "/_/", "/blog/../_/", "/blog/x?y"} {
		w := p.visitor()
		w.get("/account/sign-in?next=" + url.QueryEscape(next))
		w.signIn("fay@readers.example.com", readerPass)
	}
	guest := p.visitor()
	guest.goes("a guest's comment", guest.post(introAt, "body", "Hi"), "/account/sign-in?next="+introAt)
	for _, path := range []string{"/account/provider?name=github", "/account/provider?name=google", "/account/provider"} {
		guest.shows(path, guest.get(path), 404)
	}
	if strings.Contains(guest.get("/account/sign-in").body, "/account/provider") {
		p.Error("a way to sign in is shown that isn't set up")
	}
	p.want("a page at /account", p.do("admin", "POST", pressPages, obj{"title": "Account", "slug": "account", "status": "published"}), 400)
}

// commentPrivate: the public pages have names, and nothing a reader's address could be worked out from.
func commentPrivate(p *press) {
	id := p.reader("pia", nil)
	p.comment(id, "shown", "Pia was here")
	for _, path := range []string{introAt, introAt + "?comments=last", introAt + "?comments=999", introAt + "?comments=x", "/", "/blog", "/feed.xml", "/sitemap.xml", "/llms.txt"} {
		for _, who := range []*visitor{p.visitor(), p.visitor().signIn("pia@readers.example.com", readerPass)} {
			if a := who.get(path); strings.Contains(a.body, "@readers.example.com") || strings.Contains(a.body, id) || strings.Contains(a.body, "/account/confirm") {
				p.Errorf("%s has a reader's address or id", path)
			}
		}
	}
	if strings.Contains(p.visitor().get("/sitemap.xml").body, "/account") {
		p.Error("the sitemap has the account pages")
	}
}

// parallel sends n requests at once and counts the answers.
func parallel(n int, send func(i int) int) map[int]int {
	var wg sync.WaitGroup
	var mu sync.Mutex
	got := map[int]int{}
	for i := range n {
		wg.Go(func() {
			code := send(i)
			mu.Lock()
			got[code]++
			mu.Unlock()
		})
	}
	wg.Wait()
	return got
}

// commentLimits: every limit is exact, also when the requests come at once.
func commentLimits(p *press) {
	for _, who := range []string{"lea", "lou", "leo"} {
		p.ok("super", "GET", "/api/collections/users/records/"+p.reader(who, nil), nil)
		p.comment(p.id[who], "shown", "Known "+who)
	}
	ips := func(n int) (list []string) {
		for range n {
			list = append(list, p.visitor().ip)
		}
		return list
	}
	p.clearLimits()
	from := ips(20)
	if got := parallel(20, func(i int) int {
		code, _ := p.raw(from[i], p.token["lea"], "POST", comments, obj{"post": stockPost, "body": fmt.Sprint("Lea ", i)})
		return code
	}); got[200] != 5 || got[429] != 15 {
		p.Errorf("20 comments by one reader: %v, want 5 saved", got)
	}
	p.clearLimits()
	one := p.visitor()
	if got := parallel(24, func(i int) int {
		code, _ := p.raw(one.ip, p.token[[]string{"lea", "lou", "leo"}[i%3]], "POST", comments, obj{"post": stockPost, "body": fmt.Sprint("Here ", i)})
		return code
	}); got[200] != 10 || got[429] != 14 {
		p.Errorf("24 comments from one address: %v, want 10 saved", got)
	}
	p.clearLimits()
	v := p.visitor()
	if got := parallel(15, func(i int) int {
		w := &visitor{press: p, ip: v.ip, cookies: map[string]*http.Cookie{}}
		a, _ := w.try("POST", "/account/sign-up", values("email", fmt.Sprintf("many%d@readers.example.com", i)), nil)
		return a.code
	}); got[200] != 5 || got[429] != 10 {
		p.Errorf("15 sign-ups from one address: %v, want 5", got)
	}
	if n := p.count("/api/collections/users/records", `email ~ "many" && pending = true`); n != 5 {
		p.Errorf("%d accounts wait, want 5", n)
	}

	guess := func(ip, email string) int {
		code, _ := p.raw(ip, "", "POST", "/api/collections/users/auth-with-password", obj{"identity": email, "password": "wrong-password"})
		return code
	}
	p.clearLimits()
	if got := parallel(20, func(int) int { return guess(v.ip, "lea@readers.example.com") }); got[400] != 8 || got[429] != 12 {
		p.Errorf("20 guesses at one account: %v, want 8 tried", got)
	}
	// it counts for the account it tries, however the request spells it
	w := p.visitor()
	if got := parallel(20, func(i int) int {
		form := fmt.Sprintf("identity=lou@readers.example.com&identity=d%d@example.com&password=wrong-password", i)
		req, _ := http.NewRequest("POST", p.s.URL+"/api/collections/users/auth-with-password", strings.NewReader(form))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("X-Forwarded-For", w.ip)
		res, err := p.pool.Do(req)
		if err != nil {
			return 0
		}
		defer res.Body.Close()
		_, _ = io.Copy(io.Discard, res.Body)
		return res.StatusCode
	}); got[400] != 8 || got[429] != 12 {
		p.Errorf("20 guesses at one account, with a second address in each: %v, want 8 tried", got)
	}
	v.shows("on the page too", v.post("/account/sign-in", "email", "lea@readers.example.com", "password", readerPass), 429, "Too many tries")
	p.visitor().signIn("lea@readers.example.com", readerPass) // from anywhere else it still works
	p.clearLimits()
	if got := parallel(40, func(i int) int { return guess(v.ip, fmt.Sprintf("g%d@example.com", i)) }); got[400] != 20 || got[429] != 20 {
		p.Errorf("40 guesses from one address: %v, want 20 tried", got)
	}
	// IPv6: a whole /64 is one visitor
	p.clearLimits()
	if got := parallel(20, func(i int) int { return guess(fmt.Sprintf("2001:db8:1:2::%x", i+1), "lea@readers.example.com") }); got[400] != 8 {
		p.Errorf("20 guesses from one /64: %v, want 8 tried", got)
	}
	// signing in right costs nothing
	p.clearLimits()
	for range 25 {
		v.signIn("lea@readers.example.com", readerPass)
		v.post("/account/sign-out")
	}
	// a header a visitor makes up is no other address, unless the app trusts it
	p.ok("super", "PATCH", "/api/settings", obj{"trustedProxy": obj{"headers": []string{}}})
	if got := parallel(12, func(i int) int { return guess(from[i], "lou@readers.example.com") }); got[400] != 8 {
		p.Errorf("made-up addresses: %v, want 8 tried", got)
	}
	p.trustProxy()
}

// commentMails: nobody can have the app write to an address again and again.
func commentMails(p *press) {
	stranger := "stranger@elsewhere.example.com"
	parallel(12, func(i int) int {
		a, _ := p.visitor().try("POST", []string{"/account/sign-up", "/account/forgot"}[i%2], values("email", stranger), nil)
		return a.code
	})
	time.Sleep(2 * time.Second) // forgot sends after its answer
	if n := p.mails(stranger); n < 1 || n > 3 {
		p.Errorf("a stranger got %d mails, want 3 at most", n)
	}
	v := p.visitor()
	v.shows("one more", v.post("/account/sign-up", "email", strings.ToUpper(stranger)), 200, "Look at your email")
	if n := p.mails(stranger); n > 3 {
		p.Errorf("a stranger got %d mails", n)
	}
	// an address with a tag goes to the same person, and is an account of its own
	for i := range 3 {
		tagged := p.visitor()
		tagged.shows("a tag", tagged.post("/account/sign-up", "email", fmt.Sprintf("stranger+%d@elsewhere.example.com", i)), 200, "Look at your email")
	}
	if n := p.mails(stranger) + p.mails("stranger+0@elsewhere.example.com") + p.mails("stranger+1@elsewhere.example.com") + p.mails("stranger+2@elsewhere.example.com"); n > 3 {
		p.Errorf("a stranger got %d mails with tags", n)
	}
	// changing capital letters makes no second account
	if n := p.count("/api/collections/users/records", `email ~ "stranger@"`); n != 1 {
		p.Errorf("%d accounts for one address", n)
	}
}

// commentSession: the dashboard's sign-in and the site's are apart, both ways.
func commentSession(p *press) {
	v := p.visitor().signIn(mail("author"), pressPassword)
	v.shows("staff on the site", v.get("/account"), 200, "from the staff")
	v.goes("staff comment as themselves", v.post(introAt, "body", "From the author"), introAt+"?comments=last#comments")
	v.shows("with their name", p.visitor().get(introAt+"?comments=last"), 200, "From the author", "<span>Staff</span>")
	v.shows("staff change nothing here", v.post("/account", "action", "name", "name", "Else"), 403)
	if a := v.get("/_/posts/"); a.code == 200 && strings.Contains(a.body, "Write a post") {
		p.Error("the site's sign-in opens the dashboard")
	}
	p.reader("dora", nil)
	d := p.visitor().signIn("dora@readers.example.com", readerPass)
	for _, path := range []string{"/_/", "/_/posts/", "/_/comments/"} {
		if a := d.get(path); strings.Contains(a.body, "Posts</") {
			p.Errorf("a reader opens %s", path)
		}
	}
	g := p.visitor()
	g.cookies["pb_superdash"] = signIn(p.T, p.s, mail("admin"), pressPassword)
	g.goes("the dashboard's sign-in on the site", g.get("/account"), "/account/sign-in")
	// a reader's cookie with the dashboard's name
	d.cookies["pb_superdash"] = &http.Cookie{Name: "pb_superdash", Value: d.cookies["pb_auth"].Value}
	if a := d.get("/_/posts/"); a.code == 200 && strings.Contains(a.body, "Write a post") {
		p.Error("a reader's session opens the dashboard under its cookie's name")
	}
	if a := d.send("GET", "/account", nil, map[string]string{"X-Forwarded-Proto": "https"}); a.code != 200 {
		p.Errorf("over https: %d", a.code)
	}
	s := p.visitor()
	a := s.send("POST", "/account/sign-in", values("email", "dora@readers.example.com", "password", readerPass), map[string]string{"X-Forwarded-Proto": "https"})
	if c := a.cookie("pb_auth"); c == nil || !c.Secure {
		p.Errorf("the session's cookie over https isn't Secure: %+v", c)
	}
}

// commentMoment: a post closed or a reader blocked while comments arrive. None gets past it.
func commentMoment(p *press) {
	id := p.reader("quick", nil)
	c := signIn(p.T, p.s, mail("editor"), pressPassword)
	for round := range 4 {
		p.clearLimits()
		known := p.comment(id, "shown", fmt.Sprint("Known ", round))
		var ips []string
		for range 6 {
			ips = append(ips, p.visitor().ip)
		}
		got := parallel(6, func(i int) int {
			if i == 3 {
				pagePost(p.T, p.s, "/_/comments/"+known+"/block", nil, c)
				return 0
			}
			code, _ := p.raw(ips[i], p.token["quick"], "POST", comments, obj{"post": stockPost, "body": fmt.Sprintf("Round %d, %d", round, i)})
			return code
		})
		if n := p.count(comments, `reader = "`+id+`" && state = "shown"`); n != 0 {
			p.Errorf("round %d: a blocked reader has %d comments on the site (%v)", round, n, got)
		}
		p.ok("super", "PATCH", "/api/collections/users/records/"+id, obj{"blocked": false})
	}
	for _, change := range []obj{{"comments_closed": true}, {"status": "draft"}} {
		var closed string
		got := parallel(30, func(i int) int {
			if i == 10 {
				code, b := p.raw(p.visitor().ip, p.token["super"], "PATCH", posts+"/"+stockPost, change)
				closed = answer{code, b}.str("updated")
				return code + 1000
			}
			code, _ := p.raw("198.51.100.200", p.token["admin"], "POST", comments, obj{"post": stockPost, "body": fmt.Sprintf("%v %d", change, i)})
			return code
		})
		if n := p.count(comments, `body ~ "map[" && created > "`+closed+`"`); n != 0 || got[1200] != 1 || got[200]+got[400] != 29 {
			p.Errorf("%v: %d comments were saved after it (%v)", change, n, got)
		}
		p.ok("super", "PATCH", posts+"/"+stockPost, obj{"comments_closed": false, "status": "published"})
	}
}

const (
	keptBlocks = "/api/collections/comment_blocks/records"
	readersAt  = "/api/collections/users/records"
)

// connect gives a reader an API token and what an MCP client keeps to get new ones, and returns whether each is still there.
func (p *press) connect(who string) func() (token int, kept int) {
	p.Helper()
	code, b := p.raw(p.visitor().ip, p.token[who], "POST", "/api/_c/api-tokens/v1", obj{"name": "Mine"})
	secret := answer{code, b}.str("token")
	if code != 200 || secret == "" {
		p.Fatalf("a token for %s: %d %s", who, code, b)
	}
	users := p.ok("super", "GET", "/api/collections/users", nil).str("id")
	for _, kind := range []string{"refresh", "code"} {
		p.add("/api/collections/_oauth_server_codes/records", obj{"kind": kind, "hash": who + kind, "owner": p.id[who], "owner_collection": users, "expires": "2099-01-01 00:00:00.000Z"})
	}
	return func() (int, int) {
		p.Helper()
		code, _ := p.raw(p.visitor().ip, "Bearer "+secret, "GET", readersAt+"/"+p.id[who], nil)
		return code, p.count("/api/collections/_oauth_server_codes/records", `owner = "`+p.id[who]+`"`)
	}
}

// commentPassword: a new password ends the account's API tokens and connections, whichever way it's set.
func commentPassword(p *press) {
	for _, who := range []string{"paula", "patty", "petra", "bystander"} {
		p.reader(who, nil)
	}
	other := p.connect("bystander")
	for who, change := range map[string]func(email string){
		"paula": func(email string) {
			v := p.visitor().signIn(email, readerPass)
			v.goes("a new password", v.post("/account", "action", "password", "old", readerPass, "password", "another-password"), "/account")
			v.shows("still signed in here", v.get("/account"), 200, "API tokens and connected apps ended")
		},
		"patty": func(email string) {
			v := p.visitor()
			v.post("/account/forgot", "email", email)
			_, link := p.mailTo(email)
			v.shows("the link", v.get(link), 200, "API tokens and connected apps end.")
			v.goes("resetting it", v.post(link, "password", "another-password"), "/account")
		},
		"petra": func(string) {
			p.ok("super", "PATCH", readersAt+"/"+p.id["petra"], obj{"password": "another-password", "passwordConfirm": "another-password"})
		},
	} {
		state := p.connect(who)
		if code, kept := state(); code != 200 || kept != 2 {
			p.Fatalf("%s before: %d, %d kept", who, code, kept)
		}
		p.ok("super", "PATCH", readersAt+"/"+p.id[who], obj{"name": "New " + who})
		if code, kept := state(); code != 200 || kept != 2 {
			p.Errorf("a new name ended the token or connection of %s: %d, %d kept", who, code, kept)
		}
		change(who + "@readers.example.com")
		if code, kept := state(); code == 200 || kept != 0 {
			p.Errorf("after a new password for %s: the token gets %d, %d connections are kept", who, code, kept)
		}
	}
	if code, kept := other(); code != 200 || kept != 2 {
		p.Errorf("someone else's token gets %d, and %d connections are kept", code, kept)
	}
}

// commentMailShare: sign-ups can't use up the emails for new passwords, and a /48 of IPv6 doesn't count as 65,536 visitors.
func commentMailShare(p *press) {
	p.reader("maud", nil)
	p.reader("mimi", nil)
	signUp := func(ip func(i int) string, name string, n int) map[int]int {
		return parallel(n, func(i int) int {
			a, _ := (&visitor{press: p, ip: ip(i), cookies: map[string]*http.Cookie{}}).try("POST", "/account/sign-up", values("email", fmt.Sprintf("%s%d@share.example.com", name, i)), nil)
			return a.code
		})
	}
	sixes := func(i int) string { return fmt.Sprintf("2001:db8:7:%x::1", i) }
	if got := signUp(sixes, "six", 30); got[200] != 20 || got[429] != 10 {
		p.Errorf("30 sign-ups from one /48: %v, want 20", got)
	}
	if got := parallel(30, func(i int) int {
		a, _ := (&visitor{press: p, ip: sixes(i), cookies: map[string]*http.Cookie{}}).try("POST", "/account/forgot", values("email", "nobody@share.example.com"), nil)
		return a.code
	}); got[200] != 20 || got[429] != 10 {
		p.Errorf("30 requests for a new password from one /48: %v, want 20", got)
	}
	if got := signUp(func(i int) string { return fmt.Sprintf("192.0.2.%d", i%25+1) }, "four", 100); got[200] != 80 || got[503] != 20 {
		p.Errorf("100 more sign-ups from 25 addresses: %v, want 80", got)
	}
	v := p.visitor()
	for _, email := range []string{"late@share.example.com", "mimi@readers.example.com"} { // the same, account or not
		v.shows("one more sign-up", v.post("/account/sign-up", "email", email), 503, "send you an email right now")
	}
	v.shows("a new password", v.post("/account/forgot", "email", "maud@readers.example.com"), 200, "If <strong>")
	if _, link := p.mailTo("maud@readers.example.com"); !strings.HasPrefix(link, "/account/reset?") {
		p.Errorf("the link: %q", link)
	}
	if n := p.mails("mimi@readers.example.com"); n != 0 {
		p.Errorf("a sign-up used the emails for new passwords: %d", n)
	}
}

// commentBlockedAgain: a blocked reader who deletes the account and makes another is still blocked, until the staff say so.
func commentBlockedAgain(p *press) {
	email := "bram@readers.example.com"
	p.reader("bram", obj{"blocked": true})
	v := p.visitor().signIn(email, readerPass)
	v.goes("deleting it", v.post("/account/delete", "password", readerPass), "/account/sign-in")
	kept := p.ok("super", "GET", keptBlocks, nil)
	if kept.json()["totalItems"].(float64) != 1 || strings.Contains(string(kept.body), "bram") {
		p.Fatalf("what is kept: %s", kept)
	}
	p.want("a reader reads it", p.do("guest", "GET", keptBlocks, nil), 403)
	join := func(address string) *visitor {
		w := p.visitor()
		w.shows("signing up again", w.post("/account/sign-up", "email", address), 200, "Look at your email")
		_, link := p.mailTo(address)
		if n := p.count(keptBlocks, ""); n != 1 {
			p.Errorf("asking for an account changed the block: %d", n)
		}
		w.goes("finishing", w.post(link, "name", "Bram", "password", readerPass), "/account")
		return w
	}
	w := join("BRAM@readers.example.com")
	w.shows("the new account", w.post(introAt, "body", "Back again"), 403, "can't comment here")
	if n := p.count(keptBlocks, ""); n != 0 {
		p.Errorf("%d blocks are kept beside the account", n)
	}
	w.goes("deleting that one", w.post("/account/delete", "password", readerPass), "/account/sign-in")

	c := signIn(p.T, p.s, mail("editor"), pressPassword)
	page := pageGet(p.T, p.s, "/_/comments/?show=blocked", c).body
	button := regexp.MustCompile(`forget:\w+`).FindString(page)
	if button == "" || !strings.Contains(page, "Deleted their account") || strings.Contains(page, "@readers.example.com") {
		p.Fatalf("Blocked readers: %.1500s", mainOf(page))
	}
	if a := pagePost(p.T, p.s, "/_/comments/?show=blocked", values("action", button), c); a.code != 303 {
		p.Errorf("unblocking: %d", a.code)
	}
	if n := p.count(keptBlocks, ""); n != 0 {
		p.Errorf("%d blocks are kept after Unblock", n)
	}
	p.clear(readersAt, `email ~ "bram@"`)
	x := p.visitor()
	p.clearLimits()
	x.shows("after that", x.post("/account/sign-up", "email", email), 200, "Look at your email")
	_, link := p.mailTo(email)
	x.goes("finishing", x.post(link, "name", "Bram", "password", readerPass), "/account")
	x.goes("they comment", x.post(introAt, "body", "Sorry"), introAt+"?comments=last#comments")
	// an account that wasn't blocked leaves nothing
	x.goes("and leave", x.post("/account/delete", "password", readerPass), "/account/sign-in")
	if n := p.count(keptBlocks, ""); n != 0 {
		p.Errorf("%d blocks of someone who wasn't blocked", n)
	}
}

func commentNames(p *press) {
	p.reader("nora", nil)
	v := p.visitor().signIn("nora@readers.example.com", readerPass)
	for name, want := range map[string]string{
		"\u2800\u2800\u2800": "people can see", "\u200b\u200b\u200b": "2 to 40", "\u0301\u0301": "people can see",
		"example.com": "web address", "WWW.EXAMPLE.ORG": "web address", "Visit shop.example.net now": "web address", "example．com": "web address", "a@b": "web address",
	} {
		v.shows(fmt.Sprintf("the name %q", name), v.post("/account", "action", "name", "name", name), 400, want)
	}
	for _, name := range []string{"J.R.R.Tolkien", "Dr. Who", "Zoë 🌻", "李雷", "Admin"} {
		p.clearLimits()
		v.goes("the name "+name, v.post("/account", "action", "name", "name", name), "/account")
	}
}

// commentProxy: the dashboard says so when every visitor counts as one.
func commentProxy(p *press) {
	look := func(c *http.Cookie, header string) string {
		p.Helper()
		v := p.visitor()
		v.cookies["pb_superdash"] = c
		return v.send("GET", "/_/comments/", nil, map[string]string{"X-Forwarded-For": "", header: "198.51.100.7"}).body
	}
	editor, super := signIn(p.T, p.s, mail("editor"), pressPassword), &http.Cookie{Name: "pb_superdash", Value: p.s.JWT()}
	const says, link = "All visitors count as one", `href="/_/application/requests"`
	if strings.Contains(look(editor, "CF-Connecting-IP"), says) {
		p.Error("a warning with a trusted header")
	}
	p.ok("super", "PATCH", "/api/settings", obj{"trustedProxy": obj{"headers": []string{}}})
	defer p.trustProxy()
	for _, header := range []string{"X-Forwarded-For", "CF-Connecting-IP", "Fly-Client-IP", "X-Real-IP"} {
		if page := look(editor, header); !strings.Contains(page, says) || !strings.Contains(page, header) || strings.Contains(page, link) {
			p.Errorf("%s, for an editor: %.1200s", header, mainOf(page))
		}
	}
	if page := look(super, "Fly-Client-IP"); !strings.Contains(page, says) || !strings.Contains(page, link) {
		p.Errorf("for a superuser: %.1500s", mainOf(page))
	}
	if strings.Contains(look(editor, "X-Other"), says) {
		p.Error("a warning without a proxy")
	}
}

// commentLinks: the providers a reader signs in with are on their page, and never replace a password they have.
func commentLinks(p *press) {
	with := p.provider()
	links := func(who string) int {
		p.Helper()
		return p.count("/api/collections/_externalAuths/records", `recordRef = "`+p.id[who]+`"`)
	}
	button := regexp.MustCompile(`unlink:\w+`)

	// an account with a password, and a link beside it
	p.reader("lina", nil)
	v := p.visitor().signIn("lina@readers.example.com", readerPass)
	v.goes("linking", with(v, "71", "lina@readers.example.com", "Lina"), "/account")
	if n := links("lina"); n != 1 {
		p.Fatalf("%d links, want 1", n)
	}
	page := v.get("/account")
	v.shows("their account", page, 200, "Other ways to sign in", "Example", "Remove")
	v.shows("deleting without the password", v.post("/account/delete", "sure", "yes"), 400, "isn't your password")
	p.reader("lars", nil)
	x := p.visitor().signIn("lars@readers.example.com", readerPass)
	x.goes("removing someone else's", x.post("/account", "action", button.FindString(page.body)), "/account")
	if n := links("lina"); n != 1 {
		p.Errorf("someone else removed a link")
	}
	v.goes("removing it", v.post("/account", "action", button.FindString(page.body)), "/account")
	v.shows("removed", v.get("/account"), 200, "can't sign in with Example any more")
	if n := links("lina"); n != 0 {
		p.Errorf("%d links are left", n)
	}
	v.goes("linking again", with(v, "71", "lina@readers.example.com", "Lina"), "/account")
	w := p.visitor()
	w.post("/account/forgot", "email", "lina@readers.example.com")
	_, link := p.mailTo("lina@readers.example.com")
	w.shows("the link in the email", w.get(link), 200, "Signing in with Example is removed too")
	w.goes("a new password", w.post(link, "password", "another-password"), "/account")
	if n := links("lina"); n != 0 {
		p.Errorf("%d links are left after a reset", n)
	}

	// an account without one
	y := p.visitor()
	y.goes("signing up with a provider", with(y, "72", "luca@readers.example.com", "Luca"), "/account")
	p.id["luca"] = p.ok("super", "GET", readersAt+"?filter="+url.QueryEscape(`email="luca@readers.example.com"`), nil).json()["items"].([]any)[0].(obj)["id"].(string)
	page = y.get("/account")
	y.shows("their account", page, 200, "You have none", "the only way into your account")
	if button.MatchString(page.body) {
		p.Error("the last way in can be removed")
	}
	id := p.ok("super", "GET", "/api/collections/_externalAuths/records?filter="+url.QueryEscape(`recordRef="`+p.id["luca"]+`"`), nil).json()["items"].([]any)[0].(obj)["id"].(string)
	y.goes("trying all the same", y.post("/account", "action", "unlink:"+id), "/account")
	if n := links("luca"); n != 1 {
		p.Fatal("the last way in is gone")
	}
	y.shows("deleting asks for no password", y.get("/account/delete"), 200, `name="sure"`)
	y.post("/account/forgot", "email", "luca@readers.example.com")
	_, link = p.mailTo("luca@readers.example.com")
	y.goes("setting one", y.post(link, "password", readerPass), "/account")
	y.shows("deleting asks for it now", y.get("/account/delete"), 200, `name="password"`)

	// blocked, deleted, and back with a provider
	p.reader("lola", obj{"blocked": true})
	z := p.visitor().signIn("lola@readers.example.com", readerPass)
	z.goes("deleting", z.post("/account/delete", "password", readerPass), "/account/sign-in")
	with(z, "73", "lola@readers.example.com", "Lola")
	z.shows("back with a provider", z.post(introAt, "body", "Back"), 403, "can't comment here")
}

// commentRolesOff: without the roles extension readers go on, and staff can sign in on the site but not write there.
func commentRolesOff(p *press) {
	p.reader("robin", nil)
	v := p.visitor().signIn("robin@readers.example.com", readerPass)
	v.goes("a reader's comment", v.post(introAt, "body", "Roles are off"), introAt+"?comments=last#comments")
	a := p.says("robin", "Through the API")
	p.want("and through the API", a, 200)
	p.want("their own comment", p.do("robin", "GET", comments+"/"+a.str("id"), nil), 200)
	w := p.visitor()
	w.goes("staff sign in on the site", w.post("/account/sign-in", "email", mail("admin"), "password", pressPassword), "/account")
	p.want("staff comment", p.says("admin", "Hello"), 400)
	p.want("staff approve", p.do("admin", "PATCH", comments+"/"+a.str("id"), obj{"state": "shown"}), 404)
	p.want("a superuser approves", p.do("super", "PATCH", comments+"/"+a.str("id"), obj{"state": "shown"}), 200)
}

// ---- without mail ----

// smtpSink takes every message and keeps it.
func smtpSink(t *testing.T) (port int, messages func() []string) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	var mu sync.Mutex
	var got []string
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				_ = c.SetDeadline(time.Now().Add(20 * time.Second))
				r, data := bufio.NewReader(c), false
				var m strings.Builder
				fmt.Fprint(c, "220 sink\r\n")
				for {
					line, err := r.ReadString('\n')
					if err != nil {
						return
					}
					switch {
					case data && line == ".\r\n":
						data = false
						mu.Lock()
						got = append(got, m.String())
						mu.Unlock()
						fmt.Fprint(c, "250 ok\r\n")
					case data:
						m.WriteString(line)
					case strings.HasPrefix(line, "DATA"):
						data = true
						fmt.Fprint(c, "354 go\r\n")
					case strings.HasPrefix(line, "QUIT"):
						fmt.Fprint(c, "221 bye\r\n")
						return
					default:
						fmt.Fprint(c, "250 ok\r\n")
					}
				}
			}()
		}
	}()
	return l.Addr().(*net.TCPAddr).Port, func() []string { mu.Lock(); defer mu.Unlock(); return slices.Clone(got) }
}

// Outside dev mode with nothing set up, the app can't send mail: new accounts aren't open, and the dashboard says why.
func TestPocketPressCommentsNoMail(t *testing.T) {
	t.Parallel()
	modetest.Bin(t)
	commentsRun(t, modetest.Inst{Production: true}, nil, map[string]func(*press){"Provider": commentProviders, "NoMail": commentNoMail}, "NoMail", "Provider")
}

func commentNoMail(p *press) {
	v, email := p.visitor(), "rosa@readers.example.com"
	v.shows("the post", v.get(introAt), 200, "Sign in", "New accounts aren't open")
	v.shows("sign up", v.get("/account/sign-up"), 200, "aren't open")
	v.shows("signing up", v.post("/account/sign-up", "email", email), 403, "aren't open")
	v.shows("forgot", v.get("/account/forgot"), 200, "can't send email")
	v.shows("sending it", v.post("/account/forgot", "email", email), 503)
	for _, who := range []string{"editor", "admin"} {
		for _, path := range []string{"/_/", "/_/comments/"} {
			if a := pageGet(p.T, p.s, path, signIn(p.T, p.s, mail(who), pressPassword)); !strings.Contains(a.body, "send email") || !strings.Contains(a.body, "SMTP server") {
				p.Errorf("%s: %s doesn't say what to set up: %.1500s", who, path, mainOf(a.body))
			}
		}
	}
	p.reader("rob", nil) // who has an account can comment all the same
	r := p.visitor().signIn("rob@readers.example.com", readerPass)
	r.goes("a comment", r.post(introAt, "body", "No mail needed"), introAt+"?comments=last#comments")

	smtp := func(port int) {
		p.Helper()
		p.ok("super", "PATCH", "/api/settings", obj{"smtp": obj{"enabled": true, "host": "127.0.0.1", "port": port}})
	}
	smtp(1) // set up, and nobody answers
	v.shows("a mail server that doesn't answer", v.post("/account/sign-up", "email", email), 503, "no account yet")
	if n := p.count("/api/collections/users/records", `email = "`+email+`"`); n != 0 {
		p.Error("an account is left whose mail wasn't sent")
	}
	port, messages := smtpSink(p.T)
	smtp(port)
	v.shows("with a mail server", v.post("/account/sign-up", "email", email), 200, "Look at your email")
	if got := messages(); len(got) != 1 || !strings.Contains(got[0], "/account/confirm") || strings.Contains(got[0], "X-PocketPress-Probe") {
		p.Errorf("%d mails: %.300q", len(got), got)
	}
}

// provider sets up one for readers, and returns how a visitor signs in with it. The test stops it.
func (p *press) provider() func(v *visitor, sub, email, name string) pageAnswer {
	p.Helper()
	var user atomic.Value // what the provider says about who signs in
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/token" {
			fmt.Fprint(w, `{"access_token":"at","token_type":"bearer","expires_in":3600}`)
			return
		}
		b, _ := json.Marshal(user.Load())
		_, _ = w.Write(b)
	}))
	p.Cleanup(provider.Close)
	p.ok("super", "PATCH", "/api/collections/users", obj{"oauth2": obj{"enabled": true, "providers": []obj{{
		"name": "oidc", "displayName": "Example", "clientId": "id", "clientSecret": "secret",
		"authURL": provider.URL + "/auth", "tokenURL": provider.URL + "/token", "userInfoURL": provider.URL + "/userinfo",
	}}}})
	return func(v *visitor, sub, email, name string) pageAnswer {
		p.Helper()
		user.Store(obj{"sub": sub, "email": email, "email_verified": true, "name": name})
		a := v.get("/account/provider?name=oidc")
		to, err := url.Parse(a.location)
		if a.code != 302 || err != nil || !strings.HasPrefix(a.location, provider.URL+"/auth?") {
			p.Fatalf("to the provider: %d %s", a.code, a.location)
		}
		return v.get("/account/provider/done?code=c&state=" + url.QueryEscape(to.Query().Get("state")))
	}
}

// commentProviders: a provider the owner sets up in the collection appears by itself, and needs no mail.
func commentProviders(p *press) {
	p.ok("super", "PATCH", "/api/settings", obj{"smtp": obj{"enabled": false}})
	signIn := p.provider()
	v := p.visitor()
	v.shows("sign up", v.get("/account/sign-up"), 200, "Continue with Example")
	v.shows("sign in", v.get("/account/sign-in"), 200, "Sign in with Example")
	v.goes("a first sign-in", signIn(v, "1", "olga@readers.example.com", "Olga"), "/account")
	v.goes("a comment", v.post(introAt, "body", "By way of Example"), introAt+"?comments=last#comments")
	v.shows("deleting without the box", v.post("/account/delete"), 400, "Tick the box")
	v.goes("deleting", v.post("/account/delete", "sure", "yes"), "/account/sign-in")

	w := p.visitor()
	w.goes("a name that is an address", signIn(w, "2", "oona@readers.example.com", "oona@readers.example.com"), "/account")
	w.shows("they choose one", w.get("/account"), 200, "Choose a name first")
	w.shows("before that", w.post(introAt, "body", "No name"), 403, "Choose a name")
	x := p.visitor()
	x.goes("without the state", x.get("/account/provider/done?code=c&state=x"), "/account/sign-in")

	// an account in readers with the address of someone on the staff is a reader's
	y := p.visitor()
	signIn(y, "3", mail("admin"), "Not Ada")
	if a := y.get("/_/posts/"); a.code == 200 && strings.Contains(a.body, "Write a post") {
		p.Error("a provider's sign-in opens the dashboard")
	}
	// what the API is sent along counts for nothing but a name
	if n := p.count("/api/collections/users/records", `email = "`+mail("admin")+`" && verified = true && blocked = false`); n != 1 {
		p.Errorf("%d accounts", n)
	}
	v.shows("signing up by email", v.post("/account/sign-up", "email", "a@readers.example.com"), 403)
	p.ok("super", "PATCH", "/api/collections/users", obj{"oauth2": obj{"enabled": false}})
	v.shows("turned off", v.get("/account/provider?name=oidc"), 404)
}

// A provider of mail.fallback/v1 is all it takes, as on a host that sends its apps' mail.
func TestPocketPressCommentsProvider(t *testing.T) {
	t.Parallel()
	modetest.Bin(t)
	dir := t.TempDir()
	file := filepath.Join(dir, "sent")
	provider := func(send string) map[string]string {
		return map[string]string{"pb_hooks/a-mail.pb.js": `onContracts((e) => {
  e.provide('mail.fallback/v1', { send(m) { ` + send + ` } })
  e.next()
})`}
	}
	t.Run("sends", func(t *testing.T) {
		commentsRun(t, modetest.Inst{Production: true, Files: provider(
			`if (!m.to.length) throw new ContractError('invalid', 'the message has no recipients')
      $os.writeFile(` + fmt.Sprintf("%q", file) + `, JSON.stringify(m), 0o600)`)}, nil,
			map[string]func(*press){"Provider": func(p *press) {
				v := p.visitor()
				v.shows("sign up", v.get("/account/sign-up"), 200, `name="email"`)
				if _, err := os.Stat(file); err == nil {
					p.Error("asking whether the app sends mail sent one")
				}
				v.shows("signing up", v.post("/account/sign-up", "email", "rosa@readers.example.com"), 200, "Look at your email")
				if b, _ := os.ReadFile(file); !strings.Contains(string(b), "/account/confirm") {
					p.Errorf("the provider got %.300q", b)
				}
			}}, "Provider")
	})
	t.Run("off", func(t *testing.T) {
		commentsRun(t, modetest.Inst{Production: true, Files: provider(`throw new ContractError('disabled', 'sending is off')`)}, nil,
			map[string]func(*press){"Off": func(p *press) {
				v := p.visitor()
				v.shows("sign up", v.get("/account/sign-up"), 200, "aren't open")
			}}, "Off")
	})
}

// ---- the demo ----

func TestPocketPressCommentsDemo(t *testing.T) {
	t.Parallel()
	modetest.Bin(t)
	modetest.Run(t, modetest.Topology{
		Instances: []modetest.Inst{{ID: "press", From: createStarter(t, "pocketpress"), Files: map[string]string{"pb_pages/press-probe.ts": pressProbe}, Production: true}},
		Env:       []string{"POCKETPRESS_DEMO=1"},
	}, []modetest.Mode{modetest.Single}, func(t *testing.T, w *modetest.World) {
		s := w.Instance("press")
		p := &press{T: t, s: s, pool: pool(t, s), token: map[string]string{"guest": "", "super": s.JWT()}, id: map[string]string{}, role: map[string]string{}}
		p.trustProxy()
		t.Run("reader", func(t *testing.T) { demoReader(p.at(t)) })
		t.Run("refused", func(t *testing.T) { demoRefused(p.at(t)) })
		t.Run("limits", func(t *testing.T) { demoCommentLimits(p.at(t)) })
		t.Run("reset", func(t *testing.T) { demoCommentReset(p.at(t)) })
	})
}

const demoReaderEmail = "reader@example.com"

func demoReader(p *press) {
	v := p.visitor()
	page := v.get(introAt)
	v.shows("the post", page, 200, demoReaderEmail, demoPassword, "Rita", "Edie", "Can I change the theme later")
	if strings.Contains(page.body, "Does the feed have") {
		p.Error("the comment that waits is public")
	}
	v.shows("sign up", v.get("/account/sign-up"), 200, "aren't open")
	v.shows("sign in", v.get("/account/sign-in"), 200, demoReaderEmail)
	v.signIn(demoReaderEmail, demoPassword)
	v.shows("the account", v.get("/account"), 200, "stay as they are")
	v.goes("a comment", v.post(introAt, "body", "Trying the demo"), introAt+"?comments=last#comments")
	v.shows("on the site at once", p.visitor().get(introAt), 200, "Trying the demo")
	for i, email := range demoLogins[:2] {
		c := signIn(p.T, p.s, email, demoPassword)
		if a := pageGet(p.T, p.s, "/_/comments/?show="+[]string{"waiting", "hidden"}[i], c); a.code != 200 || !strings.Contains(a.body, "Does the feed have") {
			p.Errorf("%s doesn't see the comment that waits: %d", email, a.code)
		}
		if a := pagePost(p.T, p.s, "/_/comments/", values("action", "hidden:stockcomment002"), c); a.code != 303 {
			p.Errorf("%s hides a comment: %d %.500s", email, a.code, mainOf(a.body))
		}
		if a := pagePost(p.T, p.s, "/_/comments/stockcomment001/block", nil, c); a.code != 403 {
			p.Errorf("%s blocks the shared reader: %d", email, a.code)
		}
	}
	if signIn(p.T, p.s, demoReaderEmail, demoPassword) != nil {
		p.Error("the demo's reader opens the dashboard")
	}
}

func demoRefused(p *press) {
	v := p.visitor().signIn(demoReaderEmail, demoPassword)
	for path, form := range map[string]url.Values{
		"/account":         values("action", "password", "old", demoPassword, "password", "taken-over-1"),
		"/account?x":       values("action", "name", "name", "Rude"),
		"/account/sign-up": values("email", "a@example.com"), "/account/forgot": values("email", demoReaderEmail),
		"/account/delete": values("password", demoPassword), "/account/confirm": values(), "/account/reset": values(),
	} {
		v.shows(path, v.send("POST", path, form, nil), 403)
	}
	code, b := p.raw(v.ip, "", "POST", "/api/collections/users/auth-with-password", obj{"identity": demoReaderEmail, "password": demoPassword})
	if code != 200 {
		p.Fatalf("the reader's sign-in through the API: %d %s", code, b)
	}
	p.token["reader"] = answer{code, b}.str("token")
	id := answer{code, b}.json()["record"].(obj)["id"].(string)
	for _, r := range []struct{ method, path string }{
		{"PATCH", "/api/collections/users/records/" + id}, {"DELETE", "/api/collections/users/records/" + id}, {"POST", "/api/collections/users/records"},
		{"POST", "/api/collections/users/request-password-reset"}, {"POST", "/api/collections/users/request-verification"},
		{"POST", "/api/collections/users/request-email-change"}, {"POST", "/api/collections/users/request-otp"}, {"POST", "/api/collections/users/auth-with-oauth2"},
	} {
		p.want(r.method+" "+r.path, p.do("reader", r.method, r.path, obj{"name": "Rude", "email": "a@example.com", "newEmail": "a@example.com"}), 403)
	}
	// nobody can lock the reader's login out
	if got := parallel(40, func(int) int {
		code, _ := p.raw(v.ip, "", "POST", "/api/collections/users/auth-with-password", obj{"identity": demoReaderEmail, "password": "wrong-password"})
		return code
	}); got[400] != 40 {
		p.Errorf("40 wrong passwords: %v", got)
	}
	v.signIn(demoReaderEmail, demoPassword)
}

func demoCommentLimits(p *press) {
	_, b := p.raw("203.0.113.9", "", "POST", "/api/collections/users/auth-with-password", obj{"identity": demoReaderEmail, "password": demoPassword})
	token := answer{200, b}.str("token")
	from := p.visitor()
	if got := parallel(20, func(i int) int {
		code, _ := p.raw(from.ip, token, "POST", comments, obj{"post": stockPost, "body": fmt.Sprint("One visitor ", i)})
		return code
	}); got[200] != 10 || got[429] != 10 {
		p.Errorf("20 comments from one address: %v, want 10", got)
	}
	// the staff's logins are everyone's too
	editor := p.visitor()
	_, b = p.raw(editor.ip, "", "POST", "/api/collections/staff/auth-with-password", obj{"identity": demoLogins[1], "password": demoPassword})
	if got := parallel(20, func(i int) int {
		code, _ := p.raw(editor.ip, answer{200, b}.str("token"), "POST", comments, obj{"post": stockPost, "body": fmt.Sprint("One editor ", i)})
		return code
	}); got[200] != 10 || got[429] != 10 {
		p.Errorf("20 comments by the demo's editor from one address: %v, want 10", got)
	}
	// someone else with the same login still can
	if code, b := p.raw(p.visitor().ip, token, "POST", comments, obj{"post": stockPost, "body": "Another visitor"}); code != 200 {
		p.Errorf("another visitor: %d %s", code, b)
	}
	const most = 200
	for n := p.count(comments, ""); n < most-5; n++ {
		p.comment("demoreader00001", "shown", fmt.Sprint("Filling up ", n))
	}
	var ips []string
	for range 20 {
		ips = append(ips, p.visitor().ip)
	}
	if got := parallel(20, func(i int) int {
		code, _ := p.raw(ips[i], token, "POST", comments, obj{"post": stockPost, "body": fmt.Sprint("The last ones ", i)})
		return code
	}); got[200] != 5 || got[400] != 15 {
		p.Errorf("20 comments with room for 5: %v", got)
	}
	if n := p.count(comments, ""); n != most {
		p.Errorf("the demo holds %d comments, want %d", n, most)
	}
}

func demoCommentReset(p *press) {
	p.ok("super", "PATCH", "/api/collections/users/records/demoreader00001", obj{"name": "Rude", "blocked": true, "verified": false, "password": "taken-over-1", "passwordConfirm": "taken-over-1"})
	p.add("/api/collections/users/records", obj{"email": "left@example.com", "password": readerPass, "passwordConfirm": readerPass})
	left := p.add("/api/collections/users/records", obj{"email": "blocked@example.com", "password": readerPass, "passwordConfirm": readerPass, "blocked": true})
	p.want("deleting a blocked reader", p.do("super", "DELETE", "/api/collections/users/records/"+left, nil), 204)
	if n := p.count(keptBlocks, ""); n != 1 {
		p.Errorf("%d blocks are kept, want 1", n)
	}
	p.ok("super", "PATCH", "/api/collections/site/records/pocketpresssite", obj{"comments": false})
	p.ok("super", "PATCH", posts+"/"+stockPost, obj{"comments_closed": true})
	p.reset()
	if n := p.count(comments, ""); n != 4 {
		p.Errorf("%d comments after a reset, want 4", n)
	}
	if n := p.count(comments, `state = "waiting"`); n != 1 {
		p.Errorf("%d comments wait after a reset, want 1", n)
	}
	if n := p.count("/api/collections/users/records", ""); n != 2 {
		p.Errorf("%d readers after a reset, want 2", n)
	}
	if n := p.count(keptBlocks, ""); n != 0 {
		p.Errorf("%d blocks are kept after a reset", n)
	}
	v := p.visitor().signIn(demoReaderEmail, demoPassword)
	v.shows("after a reset", v.get(introAt), 200, "under the name Rita")
}
