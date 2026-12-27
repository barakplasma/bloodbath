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
	for _, name := range []string{lockName, FileName} {
		dir := dataDir(t)
		own := filepath.Join(dir, DirName)
		os.Mkdir(own, 0o700)
		os.WriteFile(filepath.Join(own, lockName), nil, 0o600)
		pipe := filepath.Join(own, lockName)
		if name == FileName {
			pipe = filepath.Join(filepath.Dir(dir), ProjectDir, name)
			os.Mkdir(filepath.Dir(pipe), 0o755)
		}
		os.Remove(pipe)
		if err := syscall.Mkfifo(pipe, 0o600); err != nil {
			t.Fatal(err)
		}
		done := make(chan error, 1)
		go func() { _, err := Find(dir); done <- err }()
		select {
		case err := <-done:
			if err == nil {
				t.Errorf("a pipe was taken for %s", name)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("Find waits on %s", name)
		}
	}
}
