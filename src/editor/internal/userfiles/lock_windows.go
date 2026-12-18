// Package userfiles coordinates access to files shared by editor processes.
package userfiles

import (
	"os"

	"golang.org/x/sys/windows"
)

// Lock uses a separate file so that the protected file can be replaced.
// Closing the handle also releases the lock if the editor exits unexpectedly.
func Lock(path string) (func(), error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	h := windows.Handle(f.Fd())
	var at windows.Overlapped
	if err := windows.LockFileEx(h, windows.LOCKFILE_EXCLUSIVE_LOCK, 0, 1, 0, &at); err != nil {
		f.Close()
		return nil, err
	}
	return func() {
		windows.UnlockFileEx(h, 0, 1, 0, &at)
		f.Close()
	}, nil
}
