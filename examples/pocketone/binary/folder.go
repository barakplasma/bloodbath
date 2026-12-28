package binary

import (
	"os"
	"path/filepath"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/tools/osutils"
	"pocketone.dev/ext/config"
)

// appFiles are what makes a folder an app's.
var appFiles = []string{config.FileName, "pb_data", "pb_hooks", "pb_migrations", "pb_pages", "pb_public"}

// parentApp is the folder of the app the working directory is inside, or "" to use the working directory as PocketBase
// does: it's an app's folder itself, there's no app above it, or the command line says where the app is.
func parentApp(args []string) string {
	if !osutils.IsProbablyGoRun() && filepath.Base(os.Args[0]) != os.Args[0] {
		return "" // run by its path: the app is beside the binary
	}
	for _, a := range args {
		if a == "--" {
			break
		}
		if name, _, _ := strings.Cut(a, "="); name == "--dir" || name == "--config" {
			return ""
		}
	}
	wd, err := os.Getwd()
	if err != nil {
		return ""
	}
	home, _ := os.UserHomeDir()
	if dir := findApp(wd, home); dir != wd {
		return dir
	}
	return ""
}

// findApp is the nearest folder with an app, from dir up, or "". It doesn't leave dir's git repository, and doesn't look
// in home or the top folder of the disk, where a stray pb_data would catch every folder below.
func findApp(dir, home string) string {
	for d := dir; ; {
		if slices.ContainsFunc(appFiles, func(name string) bool { return exists(filepath.Join(d, name)) }) {
			return d
		}
		parent := filepath.Dir(d)
		if exists(filepath.Join(d, ".git")) || parent == home || parent == filepath.Dir(parent) {
			return ""
		}
		d = parent
	}
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// opensApp reports whether the command args name works on the app in this folder: top is its first word, takesRemote
// whether it has the --remote flag.
func opensApp(top string, takesRemote bool, args []string) bool {
	if !takesRemote {
		return slices.Contains(appCommands, top)
	}
	return !slices.Contains(remoteOnly, top) && !slices.ContainsFunc(args, func(a string) bool {
		return strings.HasPrefix(a, "--remote") || strings.HasPrefix(a, "-r")
	})
}
