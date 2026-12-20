package filesystem

import (
	"os"

	"golang.org/x/sys/unix"
)

// Android's app sandbox denies hard links even inside private storage.
// Keep the same exclusive publish guarantee for new saves and exports.
func publishNewFile(tmp, path string) error {
	if err := unix.Renameat2(unix.AT_FDCWD, tmp, unix.AT_FDCWD, path, unix.RENAME_NOREPLACE); err != nil {
		return &os.LinkError{Op: "rename", Old: tmp, New: path, Err: err}
	}
	return nil
}
