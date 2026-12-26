//go:build !windows

package updater

import (
	"os"

	"golang.org/x/sys/unix"
)

func available(dir string) (uint64, error) {
	var st unix.Statfs_t
	err := unix.Statfs(dir, &st)
	return uint64(st.Bavail) * uint64(st.Bsize), err
}

func lockFile(f *os.File, shared bool) error {
	op := unix.LOCK_EX
	if shared {
		op = unix.LOCK_SH
	}
	return unix.Flock(int(f.Fd()), op|unix.LOCK_NB)
}
func replaceFile(src, dst, _ string) error { return os.Rename(src, dst) }
func busy(error) bool                      { return false }
func syncDir(path string) {
	if d, e := os.Open(path); e == nil {
		d.Sync()
		d.Close()
	}
}
