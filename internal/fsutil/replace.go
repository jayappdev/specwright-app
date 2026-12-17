package fsutil

import (
	"os"
	"time"
)

// Replace moves the file or folder at tmp to path, as os.Rename does. On
// Windows the rename fails with "being used by another process" while
// anything has path open, even only to read it (Go opens files without
// FILE_SHARE_DELETE), or has a file inside a folder being moved open:
// OneDrive syncing a new file and antivirus scanning it both do, and are
// usually done a moment later. So
// there it tries again for a little over a second before it gives up;
// elsewhere a rename over an open file just works.
func Replace(tmp, path string) error {
	err := os.Rename(tmp, path)
	for wait := 5 * time.Millisecond; err != nil && busy(err) && wait <= 640*time.Millisecond; wait *= 2 {
		time.Sleep(wait)
		err = os.Rename(tmp, path)
	}
	return err
}
