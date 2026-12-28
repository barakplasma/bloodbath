package deploy

import (
	"os"
	"path/filepath"
)

// moveIn and moveOut rename between a path outside the instance folder and name in dir. Go has no rename relative to
// an open folder on Windows, so these go by dir's path, which instDir checked just before.
func moveIn(src string, dir *os.Root, name string) error {
	return os.Rename(src, filepath.Join(dir.Name(), name))
}

func moveOut(dir *os.Root, name, dest string) error {
	return os.Rename(filepath.Join(dir.Name(), name), dest)
}
