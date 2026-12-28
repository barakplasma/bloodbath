package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Every post on the site, and every extension's own post, says when it was published to the second.
func TestPostDates(t *testing.T) {
	if err := checkPostDates("../..", nil); err != nil {
		t.Error(err)
	}
	files, err := filepath.Glob("../../ext/*/blog/*.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if date := readFront(string(raw))["date"]; !isPublishTime(date) {
			t.Errorf("%s: date %q has no time and UTC offset", f, date)
		}
	}
}

func TestCheckPostDates(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, blogOut)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, date := range map[string]string{
		"good": "2026-12-27T21:33:54-08:00",
		"utc":  "2026-12-28T05:33:54Z",
		"day":  "2026-12-27",
		"zone": "2026-12-27T21:33:54", // no offset: the moment would depend on the server
	} {
		if err := os.WriteFile(filepath.Join(dir, name+".md"), []byte("---\ntitle: x\ndate: "+date+"\n---\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	err := checkPostDates(root, map[string]string{blogOut + "/copied.md": "---\ntitle: x\n---\n"})
	if err == nil {
		t.Fatal("no error")
	}
	for name, bad := range map[string]bool{"good": false, "utc": false, "day": true, "zone": true, "copied": true} {
		if got := strings.Contains(err.Error(), "/"+name+".md"); got != bad {
			t.Errorf("%s reported: %v, want %v (%v)", name, got, bad, err)
		}
	}
}
