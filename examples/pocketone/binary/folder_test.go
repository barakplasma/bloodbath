package binary

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFindApp(t *testing.T) {
	root := t.TempDir()
	mk := func(dirs ...string) {
		for _, d := range dirs {
			if err := os.MkdirAll(filepath.Join(root, d), 0o755); err != nil {
				t.Fatal(err)
			}
		}
	}
	mk("pb_data", // a stray one in the home folder
		"home/pb_data", "home/plain/sub",
		"home/app/pb_data", "home/app/pb_hooks/lib/deep",
		"home/app/repo/.git", "home/app/repo/src",
		"home/app/nested/pb_pages/blog",
		"home/yaml/src")
	if err := os.WriteFile(filepath.Join(root, "home/yaml/pocketone.yaml"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	for dir, want := range map[string]string{
		"home":                          "home", // the working directory itself always counts
		"home/plain/sub":                "",
		"home/app":                      "home/app",
		"home/app/pb_hooks/lib/deep":    "home/app",
		"home/app/repo/src":             "", // another git repository
		"home/app/nested/pb_pages/blog": "home/app/nested",
		"home/yaml/src":                 "home/yaml",
	} {
		if want != "" {
			want = filepath.Join(root, want)
		}
		if got := findApp(filepath.Join(root, dir), filepath.Join(root, "home")); got != want {
			t.Errorf("%s: %q, want %q", dir, got, want)
		}
	}
}

func TestOpensApp(t *testing.T) {
	for _, tc := range []struct {
		top    string
		remote bool
		args   []string
		want   bool
	}{
		{"serve", false, []string{"serve"}, true},
		{"login", false, []string{"login", "prod"}, false},
		{"check", false, []string{"check"}, false},
		{"vacuum", true, []string{"vacuum", "status"}, true},
		{"vacuum", true, []string{"vacuum", "status", "--remote=prod"}, false},
		{"vacuum", true, []string{"vacuum", "status", "-r=prod"}, false},
		{"deploy", true, []string{"deploy"}, false},
	} {
		if got := opensApp(tc.top, tc.remote, tc.args); got != tc.want {
			t.Errorf("%v: %v", tc.args, got)
		}
	}
}
