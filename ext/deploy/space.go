package deploy

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// maxKeepFree is the free disk space a deploy always leaves, or 5% of the disk if that is less (keepFree).
const maxKeepFree = 512 << 20

func keepFree(total int64) int64 { return min(maxKeepFree, total/20) }

// NoSpaceError: the deploy would leave the server's disk too full (507 {needed, free, keepFree}, in bytes).
type NoSpaceError struct{ Needed, Free, KeepFree int64 }

func (e *NoSpaceError) Error() string {
	return fmt.Sprintf("Not enough disk space on the server: this deploy needs %s, and %s is free, of which %s must stay free. The app wasn't changed.",
		humanBytes(e.Needed), humanBytes(e.Free), humanBytes(e.KeepFree))
}

// diskSpace checks free disk space before a deploy writes. Deploys that write at the same time count each other's
// unwritten bytes.
type diskSpace struct {
	// usage reports a filesystem's free space and size; ok is false when it can't tell, and nothing is refused.
	usage func(dir string) (free, total int64, ok bool)

	mu      sync.Mutex
	pending int64
}

func newDiskSpace() *diskSpace { return &diskSpace{usage: diskUsage} }

// reserve claims space for write bytes about to be written, or fails with *NoSpaceError if the needed bytes (write, and
// what the deploy has yet to upload) would leave less than keepFree. Call done with the bytes as they are written, or
// given up.
func (d *diskSpace) reserve(dir string, write, needed int64) (done func(int64), err error) {
	for { // the folder may not exist yet
		if _, err := os.Stat(dir); err == nil || filepath.Dir(dir) == dir {
			break
		}
		dir = filepath.Dir(dir)
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if free, total, ok := d.usage(dir); ok {
		free = max(free-d.pending, 0)
		// compared this way round because needed comes from the client and could overflow a sum
		if needed > free-keepFree(total) {
			return nil, &NoSpaceError{Needed: needed, Free: free, KeepFree: keepFree(total)}
		}
	}
	d.pending += write
	return func(n int64) {
		d.mu.Lock()
		d.pending -= n
		d.mu.Unlock()
	}, nil
}
