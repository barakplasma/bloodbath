package extkit

import (
	"bufio"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func download(t *testing.T, timeout time.Duration, out func() RawOut) (*http.Response, string, error) {
	t.Helper()
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _ = writeRaw(w, r, out()) }))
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

// A client that asks and doesn't read is let go, also when the whole answer fits in the server's buffer.
func TestRawOutToAClientThatDoesNotRead(t *testing.T) {
	stall := RawStall
	RawStall = 200 * time.Millisecond
	defer func() { RawStall = stall }()
	closed := make(chan struct{}, 1)
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = writeRaw(w, r, RawOut{Body: io.NopCloser(strings.NewReader(strings.Repeat("x", 1500))), ContentType: "text/html"})
	}))
	srv.Config.WriteTimeout = 300 * time.Millisecond
	srv.Config.ConnState = func(_ net.Conn, s http.ConnState) {
		if s == http.StateClosed {
			select {
			case closed <- struct{}{}:
			default:
			}
		}
	}
	srv.Start()
	defer srv.Close()
	c, err := net.Dial("tcp", srv.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	go func() { // until the server stops reading
		w := bufio.NewWriter(c)
		for i := 0; i < 20_000; i++ {
			if _, err := w.WriteString("GET / HTTP/1.1\r\nHost: x\r\n\r\n"); err != nil {
				return
			}
		}
		w.Flush()
	}()
	select {
	case <-closed:
	case <-time.After(10 * time.Second):
		t.Fatal("the connection is still held")
	}
}

func TestRawOutHead(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = writeRaw(w, r, RawOut{Body: io.NopCloser(readTrap{t}), Name: "a.zip", Size: 7})
	}))
	defer srv.Close()
	res, err := (&http.Client{Transport: &http.Transport{}}).Head(srv.URL)
	if err != nil || res.StatusCode != 200 || res.ContentLength != 7 {
		t.Fatalf("%v %+v", err, res)
	}
	res.Body.Close()
}

type readTrap struct{ t *testing.T }

func (r readTrap) Read([]byte) (int, error) {
	r.t.Error("the body was read for a HEAD request")
	return 0, io.EOF
}
