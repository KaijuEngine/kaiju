package dynlib

import (
	"fmt"
	"path/filepath"
	"syscall"

	"golang.org/x/sys/windows"
)

func open(name string) Library {
	h, _ := windows.LoadLibrary(name)
	return Library(h)
}

func OpenSystem(name string) (Library, error) {
	h, err := windows.LoadLibraryEx(name, 0, windows.LOAD_LIBRARY_SEARCH_SYSTEM32)
	return Library(h), err
}

// OpenAbsolute loads a configured DLL and limits dependency lookup to its
// directory and System32. Never search the working directory or PATH.
func OpenAbsolute(path string) (Library, error) {
	if !filepath.IsAbs(path) {
		return 0, fmt.Errorf("dynlib: expected an absolute DLL path, got %q", path)
	}
	h, err := windows.LoadLibraryEx(path, 0, windows.LOAD_LIBRARY_SEARCH_DLL_LOAD_DIR|windows.LOAD_LIBRARY_SEARCH_SYSTEM32)
	return Library(h), err
}

func (l Library) lookup(name string) uintptr {
	p, _ := windows.GetProcAddress(windows.Handle(l), name)
	return p
}

func (l Library) Close() { windows.FreeLibrary(windows.Handle(l)) }

func call(fn uintptr, args ...uintptr) uintptr {
	r, _, _ := syscall.SyscallN(fn, args...)
	return r
}
