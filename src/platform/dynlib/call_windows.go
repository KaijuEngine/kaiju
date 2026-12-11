package dynlib

import (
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

func (l Library) lookup(name string) uintptr {
	p, _ := windows.GetProcAddress(windows.Handle(l), name)
	return p
}

func (l Library) Close() { windows.FreeLibrary(windows.Handle(l)) }

func call(fn uintptr, args ...uintptr) uintptr {
	r, _, _ := syscall.SyscallN(fn, args...)
	return r
}
