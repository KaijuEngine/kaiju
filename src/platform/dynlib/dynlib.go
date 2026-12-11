// Package dynlib loads process-local native libraries. It supports synchronous
// calls only. A native function must not retain pointers to Go memory.
package dynlib

import "fmt"

type Library uintptr

// Open tries names in order. Keep the library open while its procedures are in use.
func Open(names ...string) (Library, error) {
	for _, name := range names {
		if h := open(name); h != 0 {
			return h, nil
		}
	}
	return 0, fmt.Errorf("dynlib: could not load any of %q", names)
}

func (l Library) Lookup(name string) (uintptr, error) {
	if l != 0 {
		if p := l.lookup(name); p != 0 {
			return p, nil
		}
	}
	return 0, fmt.Errorf("dynlib: symbol %q not found", name)
}
