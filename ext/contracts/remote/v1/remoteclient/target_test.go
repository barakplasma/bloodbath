package remoteclient

import (
	"bytes"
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
