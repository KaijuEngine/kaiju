package updater

import (
	"errors"
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

func available(dir string) (uint64, error) {
	p, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return 0, err
	}
	var n uint64
	err = windows.GetDiskFreeSpaceEx(p, &n, nil, nil)
	return n, err
}

func lockFile(f *os.File, shared bool) error {
	flags := uint32(windows.LOCKFILE_FAIL_IMMEDIATELY)
	if !shared {
		flags |= windows.LOCKFILE_EXCLUSIVE_LOCK
	}
	return windows.LockFileEx(windows.Handle(f.Fd()), flags, 0, 1, 0, &windows.Overlapped{})
}

var replace = windows.NewLazySystemDLL("kernel32.dll").NewProc("ReplaceFileW")

func replaceFile(src, dst, backup string) error {
	a, err := windows.UTF16PtrFromString(dst)
	if err != nil {
		return err
	}
	b, err := windows.UTF16PtrFromString(src)
	if err != nil {
		return err
	}
	c, err := windows.UTF16PtrFromString(backup)
	if err != nil {
		return err
	}
	ok, _, e := replace.Call(uintptr(unsafe.Pointer(a)), uintptr(unsafe.Pointer(b)), uintptr(unsafe.Pointer(c)), 0, 0, 0)
	if ok == 0 {
		return e
	}
	return nil
}
func busy(err error) bool {
	return errors.Is(err, windows.ERROR_SHARING_VIOLATION) || errors.Is(err, windows.ERROR_ACCESS_DENIED)
}
func syncDir(string) {}
