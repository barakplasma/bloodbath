package main

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

var (
	pbEventName = regexp.MustCompile(`pbEvent:\s*"([^"]+)"`)
	// a listener's event name, or a selector on the attribute the dashboard puts the name in
	screenUse = regexp.MustCompile("[\"'`](?:un)?mount:([A-Za-z0-9_]+)[\"'`]|data-pb[~|^$*]?=\\\\?[\"']?([A-Za-z0-9_]+)")
)

// screenOwners may add to PocketBase's screens: settings/v1 draws the extensions' notices, and
// ext/superdash adds the way to Superdash.
var screenOwners = []string{"ext/contracts/settings/v1/ui/", "ext/superdash/stock/"}

// checkBothDashboards: an extension with a screen in PocketBase's dashboard has one in Superdash, and the other way
// round (docs/extensions.md, Dashboard pages). In PocketBase's it's ui/main.js, or the form drawn from settings/v1
// Fields; in Superdash it's the superdash/ folder.
func checkBothDashboards() []string {
	mods, err := filepath.Glob("ext/*/go.mod")
	if err != nil {
		return []string{err.Error()}
	}
	var problems []string
	for _, mod := range mods {
		dir := filepath.ToSlash(filepath.Dir(mod))
		if dir == "ext/superdash" {
			continue
		}
		classic, super := exists(dir+"/ui/main.js") || hasFields(dir), exists(dir+"/superdash/+superdash.ts")
		switch {
		case classic && !super:
			problems = append(problems, dir+": has a screen in PocketBase's dashboard and none in Superdash; add superdash/ (docs/extensions.md, Dashboard pages)")
		case super && !classic:
			problems = append(problems, dir+": has a screen in Superdash and none in PocketBase's dashboard; add ui/main.js or settings/v1 Fields (docs/extensions.md, Dashboard pages)")
		}
	}
	return problems
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// hasFields is whether the Go files in dir give settings/v1 Fields.
func hasFields(dir string) bool {
	files, _ := filepath.Glob(dir + "/*.go")
	return slices.ContainsFunc(files, func(f string) bool {
		src, err := os.ReadFile(f)
		return err == nil && !strings.HasSuffix(f, "_test.go") && strings.Contains(string(src), "settingsv1.Field{")
	})
}

// checkScreens: an extension adds to its own pages, never to PocketBase's (docs/extensions.md, Dashboard pages). A
// PocketBase screen fires mount:<name> and unmount:<name> for each pbEvent in ui/src, and its element has data-pb=<name>;
// no script in ext/ names one, except those of screenOwners. A name a script puts together as it runs isn't seen.
func checkScreens() []string {
	screens := map[string]bool{}
	err := scanFiles("ui/src", func(_, src string) {
		for _, m := range pbEventName.FindAllStringSubmatch(src, -1) {
			screens[m[1]] = true
		}
	})
	if err != nil {
		return []string{err.Error()}
	}
	if len(screens) == 0 {
		return []string{"ui/src: no pbEvent names found; PocketBase changed how it names its screens, so update .github/extensions/screens.go"}
	}
	var problems []string
	err = scanFiles("ext", func(path, src string) {
		if slices.ContainsFunc(screenOwners, func(dir string) bool { return strings.HasPrefix(path, dir) }) {
			return
		}
		for _, m := range screenUse.FindAllStringSubmatch(src, -1) {
			if name := m[1] + m[2]; screens[name] {
				problems = append(problems, fmt.Sprintf("%s: adds to PocketBase's screen %q; show it on a page of the extension's own (docs/extensions.md, Dashboard pages)", path, name))
			}
		}
	})
	if err != nil {
		problems = append(problems, err.Error())
	}
	return problems
}

// scanFiles calls f with each script under dir (.js, .mjs, .ts, .html), installed packages and type declarations aside.
func scanFiles(dir string, f func(path, src string)) error {
	return filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == "node_modules" || strings.HasPrefix(d.Name(), ".") {
				return filepath.SkipDir
			}
			return nil
		}
		switch filepath.Ext(path) {
		case ".js", ".mjs", ".ts", ".html":
		default:
			return nil
		}
		if strings.HasSuffix(path, ".d.ts") {
			return nil
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		f(filepath.ToSlash(path), string(src))
		return nil
	})
}
