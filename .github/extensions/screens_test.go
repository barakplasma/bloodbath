package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCheckScreens(t *testing.T) {
	t.Chdir(t.TempDir())
	put := func(path, src string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		write(t, path, src)
	}
	put("ui/src/mail.js", `t.form({ pbEvent: "mailSettingsForm" })`)
	put("ext/a/ui/main.js", `document.addEventListener("mount:settingsSection:a", f); t.p({}, "Amount: 5")`)
	put(screenOwners[0]+"main.js", `document.addEventListener("mount:mailSettingsForm", f)`)
	if got := checkScreens(); len(got) != 0 {
		t.Fatalf("own page: %v", got)
	}
	put("ext/b/ui/main.js", `document.addEventListener('mount:mailSettingsForm', f)`)
	put("ext/c/example/ui/main.js", "document.addEventListener(`unmount:mailSettingsForm`, f)")
	put("ext/d/ui/main.js", `document.querySelector('[data-pb="mailSettingsForm"]').append(x)`)
	got := checkScreens()
	if len(got) != 3 || !strings.HasPrefix(got[2], "ext/d/ui/main.js: ") || !strings.HasPrefix(got[0], "ext/b/ui/main.js: ") || !strings.HasPrefix(got[1], "ext/c/example/ui/main.js: ") {
		t.Fatalf("PocketBase's screen: %v", got)
	}
	put("ui/src/mail.js", "")
	if got := checkScreens(); len(got) != 1 || !strings.HasPrefix(got[0], "ui/src: ") {
		t.Fatalf("no names found: %v", got)
	}
}

func TestCheckBothDashboards(t *testing.T) {
	t.Chdir(t.TempDir())
	put := func(path, src string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		write(t, path, src)
	}
	for _, name := range []string{"both", "form", "neither", "classic", "super", "superdash"} {
		put("ext/"+name+"/go.mod", "module x")
	}
	put("ext/both/ui/main.js", "")
	put("ext/both/superdash/+superdash.ts", "")
	put("ext/form/form.go", "var f = []settingsv1.Field{{Key: \"url\"}}")
	put("ext/form/superdash/+superdash.ts", "")
	put("ext/neither/neither_test.go", "var f = []settingsv1.Field{}")
	put("ext/classic/ui/main.js", "")
	put("ext/super/superdash/+superdash.ts", "")
	got := checkBothDashboards()
	if len(got) != 2 || !strings.HasPrefix(got[0], "ext/classic: ") || !strings.HasPrefix(got[1], "ext/super: ") {
		t.Fatalf("%q", got)
	}
}
