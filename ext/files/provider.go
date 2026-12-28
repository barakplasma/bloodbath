package files

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/netip"
	"os"
	"path"
	"sync"
	"time"
	"unicode/utf8"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/security"

	filesv1 "pocketone.dev/ext/contracts/files/v1"
	"pocketone.dev/ext/extkit"
)

const (
	defaultList = 200
	maxList     = 1000

	defaultText = 64 << 10
	maxText     = 1 << 20

	linkLife = 5 * time.Minute
	maxLinks = 100      // waiting to be used
	maxZIPs  = 2        // being sent at once
	slowest  = 50 << 10 // bytes a second a ZIP is taken at, give or take ten minutes
)

// provider is files/v1 for an app.
type provider struct {
	app  core.App
	zips chan struct{}
	look chan struct{} // walks to see what was picked, one at a time

	mu    sync.Mutex
	links map[string]link
}

type link struct {
	selection
	superuser string // the record's id; "" when code in the app made the link
	token     string // the record's token key: a new password makes a new one
	until     time.Time
}

var _ filesv1.Files = (*provider)(nil)

func newProvider(app core.App) *provider {
	return &provider{app: app, zips: make(chan struct{}, maxZIPs), look: make(chan struct{}, 1), links: map[string]link{}}
}

// allow lets superusers in, and API tokens they own; the scope was checked before.
func (p *provider) allow(a extkit.Auth) (tree, error) {
	if !a.Superuser() {
		return tree{}, extkit.ErrNotSuperuser
	}
	return treeOf(p.app)
}

func (p *provider) List(_ context.Context, a extkit.Auth, in filesv1.ListInput) (filesv1.List, error) {
	t, err := p.allow(a)
	if err != nil {
		return filesv1.List{}, err
	}
	if in.Limit == 0 {
		in.Limit = defaultList
	}
	if in.Limit < 1 || in.Limit > maxList {
		return filesv1.List{}, refuse(http.StatusBadRequest, "bad_limit", "limit is from 1 to %d.", maxList)
	}
	return t.list(in.Path, in.After, in.Limit)
}

func (p *provider) Read(_ context.Context, a extkit.Auth, in filesv1.ReadInput) (filesv1.Text, error) {
	t, err := p.allow(a)
	if err != nil {
		return filesv1.Text{}, err
	}
	if in.Limit == 0 {
		in.Limit = defaultText
	}
	if in.Limit < utf8.UTFMax || in.Limit > maxText {
		return filesv1.Text{}, refuse(http.StatusBadRequest, "bad_limit", "limit is from %d to %d.", utf8.UTFMax, maxText)
	}
	f, info, err := t.openFile(in.Path)
	if err != nil {
		return filesv1.Text{}, err
	}
	defer f.Close()
	out := filesv1.Text{Path: in.Path, Size: info.Size(), Modified: info.ModTime().UTC().Truncate(time.Millisecond)}
	if out.Offset = in.Offset; in.Offset < 0 {
		out.Offset = max(out.Size+in.Offset, 0)
	}
	out.Offset = min(out.Offset, out.Size)
	b, err := io.ReadAll(io.NewSectionReader(f, out.Offset, min(int64(in.Limit), out.Size-out.Offset)))
	if err != nil {
		return filesv1.Text{}, err
	}
	end := out.Offset + int64(len(b))

	// whole characters, and from the end whole lines
	if out.Offset > 0 {
		n := 0
		for n < len(b) && n < utf8.UTFMax-1 && !utf8.RuneStart(b[n]) {
			n++
		}
		if i := bytes.IndexByte(b, '\n'); in.Offset < 0 && i >= 0 && i < len(b)-1 {
			n = i + 1
		}
		b, out.Offset = b[n:], out.Offset+int64(n)
	}
	if end < out.Size {
		for n := 1; n < utf8.UTFMax && n <= len(b); n++ {
			if tail := b[len(b)-n:]; utf8.RuneStart(tail[0]) {
				if !utf8.FullRune(tail) {
					b, end = b[:len(b)-n], end-int64(n)
				}
				break
			}
		}
		out.Next = end
	}
	if !utf8.Valid(b) || bytes.IndexByte(b, 0) >= 0 {
		return filesv1.Text{}, as(filesv1.ErrNotText, "%q isn't a text file. You can download it.", path.Base(in.Path))
	}
	out.Text = string(b)
	return out, nil
}

func (p *provider) Download(ctx context.Context, a extkit.Auth, in filesv1.DownloadInput) (extkit.RawOut, error) {
	t, err := p.allow(a)
	if err != nil {
		return extkit.RawOut{}, err
	}
	s, err := p.choose(ctx, t, in.Paths)
	if err != nil {
		return extkit.RawOut{}, err
	}
	return p.send(ctx, t, s)
}

// choose looks at what was picked.
func (p *provider) choose(ctx context.Context, t tree, paths []string) (selection, error) {
	select {
	case p.look <- struct{}{}:
		defer func() { <-p.look }()
	case <-ctx.Done():
		return selection{}, ctx.Err()
	}
	return t.choose(ctx, paths)
}

func (p *provider) Share(ctx context.Context, a extkit.Auth, in filesv1.DownloadInput) (filesv1.Shared, error) {
	t, err := p.allow(a)
	if err != nil {
		return filesv1.Shared{}, err
	}
	s, err := p.choose(ctx, t, in.Paths)
	if err != nil {
		return filesv1.Shared{}, err
	}
	key, now := security.RandomString(40), time.Now()
	l := link{selection: s, superuser: a.RecordID, until: now.Add(linkLife)}
	if l.superuser != "" {
		r, err := p.app.FindRecordById(core.CollectionNameSuperusers, l.superuser)
		if err != nil {
			return filesv1.Shared{}, extkit.ErrNotSuperuser
		}
		l.token = r.TokenKey()
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	for k, old := range p.links {
		if now.After(old.until) {
			delete(p.links, k)
		}
	}
	if len(p.links) >= maxLinks {
		return filesv1.Shared{}, refuse(http.StatusTooManyRequests, "busy", "Too many downloads were started. Try again in a few minutes.")
	}
	p.links[key] = l
	return filesv1.Shared{URL: sharePath + key, Name: s.name, Files: s.files, Size: s.bytes, Expires: l.until.UTC()}, nil
}

// sharePath is where Fetch is served.
const sharePath = extkit.ContractPrefix + "files/v1/share/"

// Fetch needs no caller: the key is the proof. It was given to a superuser, who must still be one, and the app's list of
// addresses superusers may come from holds here too.
func (p *provider) Fetch(ctx context.Context, a extkit.Auth, in filesv1.FetchInput) (extkit.RawOut, error) {
	gone := refuse(http.StatusNotFound, "link_over", "This download's link has been used or is too old. Start the download again.")
	if !p.allowedIP(a.IP) {
		return extkit.RawOut{}, gone
	}
	p.mu.Lock()
	l, ok := p.links[in.Key]
	delete(p.links, in.Key)
	p.mu.Unlock()
	if !ok || time.Now().After(l.until) {
		return extkit.RawOut{}, gone
	}
	if l.superuser != "" {
		if r, err := p.app.FindRecordById(core.CollectionNameSuperusers, l.superuser); err != nil || r.TokenKey() != l.token {
			return extkit.RawOut{}, gone
		}
	}
	t, err := treeOf(p.app)
	if err != nil {
		return extkit.RawOut{}, err
	}
	return p.send(ctx, t, l.selection)
}

// allowedIP is the check PocketBase makes of a signed-in superuser's address, where the app has a list of them.
func (p *provider) allowedIP(from string) bool {
	list := p.app.Settings().SuperuserIPs
	if len(list) == 0 {
		return true
	}
	ip, err := netip.ParseAddr(from)
	if err != nil {
		return false
	}
	for _, s := range list {
		if in, err := netip.ParsePrefix(s); err == nil && in.Contains(ip) {
			return true
		}
		if one, err := netip.ParseAddr(s); err == nil && one == ip {
			return true
		}
	}
	return false
}

// send opens what was picked. The file or files are checked again as they're opened. The caller closes the body.
func (p *provider) send(ctx context.Context, t tree, s selection) (extkit.RawOut, error) {
	out := extkit.RawOut{ContentType: "application/octet-stream", Name: s.name}
	if !s.zip {
		f, info, err := t.openFile(s.paths[0])
		if err != nil {
			return extkit.RawOut{}, err
		}
		out.Body, out.Size = sized{io.LimitReader(f, info.Size()), f}, info.Size() // a log may be growing
		return out, nil
	}
	select {
	case p.zips <- struct{}{}:
	default:
		return extkit.RawOut{}, refuse(http.StatusTooManyRequests, "busy", "%d ZIPs are being downloaded already. Try again when one is done.", maxZIPs)
	}
	// a client that takes it a little at a time doesn't keep its place for good
	ctx, done := context.WithTimeout(ctx, 10*time.Minute+time.Duration(s.bytes/slowest)*time.Second)
	r, w := io.Pipe()
	stop := context.AfterFunc(ctx, func() { r.CloseWithError(ctx.Err()) })
	go func() {
		defer func() { <-p.zips }()
		defer done()
		defer stop()
		defer w.CloseWithError(io.ErrUnexpectedEOF) // after a panic; the first close counts
		defer extkit.Recover(p.app, "files: ZIP")
		w.CloseWithError(t.writeZIP(ctx, w, s))
	}()
	out.ContentType, out.Body = "application/zip", r
	return out, nil
}

// sized is part of an open file.
type sized struct {
	io.Reader
	f *os.File
}

func (s sized) Close() error { return s.f.Close() }
