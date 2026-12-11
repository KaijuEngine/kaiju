//go:build cgo

package dynlib

import (
	"bufio"
	"debug/elf"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
)

const rtldNowLocal = 2

// Go's external ELF linker rejects assembly calls to cgo_import_dynamic
// symbols. Mixed builds already have libc (or Android's libdl) mapped.
// Resolve just the public loader functions, then use dlopen and dlsym for
// everything else. CGO_ENABLED=0 builds use direct PLT calls instead.
var loaderSymbols = sync.OnceValue(mappedLoader)

func loaderFunctions() (uintptr, uintptr, uintptr) {
	p := loaderSymbols()
	return p[0], p[1], p[2]
}

func loaderLibrary(path string) bool {
	if runtime.GOOS == "android" {
		return filepath.Base(path) == "libdl.so"
	}
	// glibc 2.34 merged libdl into libc. Older installations may map
	// libdl.so.2 under its resolved filename, e.g. libdl-2.31.so.
	name := filepath.Base(path)
	return name == "libc.so.6" || name == "libdl.so.2" ||
		(strings.HasPrefix(name, "libdl-") && strings.HasSuffix(name, ".so"))
}

func mappedLoader() [3]uintptr {
	maps, err := os.Open("/proc/self/maps")
	if err != nil {
		return [3]uintptr{}
	}
	defer maps.Close()
	sc := bufio.NewScanner(maps)
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) != 6 || strings.Trim(fields[2], "0") != "" || !loaderLibrary(fields[5]) {
			continue
		}
		start, _, ok := strings.Cut(fields[0], "-")
		base, err := strconv.ParseUint(start, 16, 64)
		if !ok || err != nil {
			continue
		}
		file, err := elf.Open(fields[5])
		if err != nil {
			continue
		}
		syms, err := file.DynamicSymbols()
		file.Close()
		if err != nil {
			continue
		}
		var open, sym, close uintptr
		for _, s := range syms {
			if s.Section == elf.SHN_UNDEF || elf.ST_TYPE(s.Info) != elf.STT_FUNC {
				continue
			}
			addr := uintptr(base + s.Value)
			switch s.Name {
			case "dlopen":
				open = addr
			case "dlsym":
				sym = addr
			case "dlclose":
				close = addr
			}
		}
		if open != 0 && sym != 0 && close != 0 {
			return [3]uintptr{open, sym, close}
		}
	}
	return [3]uintptr{}
}
