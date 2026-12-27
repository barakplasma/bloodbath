//go:build unix

package files

import (
	"path/filepath"
	"syscall"
	"testing"

	filesv1 "pocketone.dev/ext/contracts/files/v1"
)

func TestPipeDoesNotBlock(t *testing.T) {
	tr := appFolder(t)
	if err := syscall.Mkfifo(filepath.Join(tr.dir, "pb_hooks/pipe"), 0o644); err != nil {
		t.Skip(err)
	}
	if e := entryOf(t, mustList(t, tr, "pb_hooks"), "pipe"); e.Kind != filesv1.KindOther || e.Open {
		t.Fatalf("%+v", e)
	}
	if _, _, err := tr.openFile("pb_hooks/pipe"); err == nil {
		t.Fatal("opened a pipe")
	}
	if _, err := zipOf(t, tr, "pb_hooks"); err != nil {
		t.Fatal(err)
	}
	// it was a file when it was looked up
	at, err := tr.openFolder("pb_hooks")
	if err != nil {
		t.Fatal(err)
	}
	defer at.Close()
	info, err := at.Lstat("main.pb.js")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := tr.read(at, "pipe", info); err == nil {
		t.Fatal("read a pipe")
	}
}
