//go:build !windows

package locallink

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

func TestFindDoesNotWaitOnAPipe(t *testing.T) {
	for _, name := range []string{lockName, recordName} {
		dir := t.TempDir()
		own := filepath.Join(dir, DirName)
		os.Mkdir(own, 0o700)
		os.WriteFile(filepath.Join(own, lockName), nil, 0o600)
		os.Remove(filepath.Join(own, name))
		if err := syscall.Mkfifo(filepath.Join(own, name), 0o600); err != nil {
			t.Fatal(err)
		}
		done := make(chan error, 1)
		go func() { _, err := Find(dir); done <- err }()
		select {
		case err := <-done:
			if name == lockName && err == nil {
				t.Error("a pipe was taken for the lock")
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("Find waits on %s", name)
		}
	}
}
