package remoteclient

import (
	"bytes"
	"strings"
	"testing"
)

func TestPrintTarget(t *testing.T) {
	old := TargetOut
	t.Cleanup(func() { TargetOut = old })
	const url = "https://myapp.example.com"
	for _, tc := range []struct {
		c    Client
		want string
	}{
		{Client{Remote: &Remote{Name: "prod", URL: url}, Token: "x", TokenSource: "saved login (oauth)", Email: "admin@example.com"}, "→ prod  " + url + " (admin@example.com)\n"},
		{Client{Remote: &Remote{Name: "prod", URL: url}, Token: "x", TokenSource: "P1_TOKEN"}, "→ prod  " + url + " (P1_TOKEN)\n"},
		{Client{Remote: &Remote{Name: url, URL: url}}, "→ " + url + " (not signed in)\n"},
	} {
		var b bytes.Buffer
		TargetOut = &b
		tc.c.PrintTarget()
		if b.String() != tc.want {
			t.Errorf("got %q, want %q", b.String(), tc.want)
		}
	}
}

func TestReadYes(t *testing.T) {
	for in, want := range map[string]bool{"y\n": true, "YES\r\n": true, "y": true, "\n": false, "": false, "n\n": false, "yep\n": false} {
		if got := ReadYes(strings.NewReader(in)); got != want {
			t.Errorf("%q: %v", in, got)
		}
	}
	r := strings.NewReader("y\nadmin@example.com\n")
	ReadYes(r)
	if r.Len() != len("admin@example.com\n") {
		t.Fatal("ReadYes took more than its line")
	}
}
