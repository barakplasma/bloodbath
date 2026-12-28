package deploy

import "os"

// hardLinked can't be told from a FileInfo on Windows.
func hardLinked(os.FileInfo) bool { return false }
