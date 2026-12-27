package extkit

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func download(t *testing.T, timeout time.Duration, out func() RawOut) (*http.Response, string, error) {
	t.Helper()
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _ = writeRaw(w, out()) }))
	srv.Config.WriteTimeout = timeout
	srv.Start()
	t.Cleanup(srv.Close)
	client := &http.Client{Transport: &http.Transport{}}
	res, err := client.Get(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, err := io.ReadAll(res.Body)
	return res, string(b), err
}

func TestRawOutWithAName(t *testing.T) {
	res, text, err := download(t, 0, func() RawOut {
		return RawOut{Body: io.NopCloser(strings.NewReader("<b>hi</b>")), ContentType: "text/html", Name: "a \"b\"\r\n.html", Size: 9}
	})
	h := res.Header
	if err != nil || text != "<b>hi</b>" || res.ContentLength != 9 || h.Get("X-Content-Type-Options") != "nosniff" || h.Get("Cache-Control") != "no-store" ||
		!strings.HasPrefix(h.Get("Content-Disposition"), "attachment") || h.Get("Content-Security-Policy") == "" {
		t.Fatalf("%v %q %v", err, text, h)
	}
	if res, _, _ := download(t, 0, func() RawOut { return RawOut{Body: io.NopCloser(strings.NewReader("x")), ContentType: "text/html"} }); res.Header.Get("Content-Disposition") != "" {
		t.Error("a page without a name became a download")
	}
}

type slowThen struct {
	parts int
	pause time.Duration
	end   error
}

func (s *slowThen) Read(b []byte) (int, error) {
	if s.parts == 0 {
		return 0, s.end
	}
	s.parts--
	time.Sleep(s.pause)
	return copy(b, strings.Repeat("x", 8<<10)), nil
}

func (*slowThen) Close() error { return nil }

// A body that fails part way doesn't look like a whole one, though its status is sent.
func TestRawOutThatFails(t *testing.T) {
	_, text, err := download(t, 0, func() RawOut { return RawOut{Body: &slowThen{parts: 3, end: errors.New("gone")}, Name: "a.zip"} })
	if err == nil {
		t.Fatalf("%d bytes, and no error", len(text))
	}
}

// A download takes as long as it needs, past the server's WriteTimeout.
func TestRawOutOutlivesWriteTimeout(t *testing.T) {
	_, text, err := download(t, 100*time.Millisecond, func() RawOut {
		return RawOut{Body: &slowThen{parts: 6, pause: 50 * time.Millisecond, end: io.EOF}, Name: "a.zip"}
	})
	if err != nil || len(text) != 6*8<<10 {
		t.Fatalf("%d bytes, %v", len(text), err)
	}
}
