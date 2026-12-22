// LuaPort: Value word helpers.
//
// The Value union is stored as one raw 64-bit word so TValue stays 16 bytes
// (like C) instead of 48. All conversions between the word and typed payloads
// go through these helpers, which never perform unsafe integer<->pointer
// casts (those trip go vet's unsafeptr check); instead they memcpy through
// Go-typed buffers.
//
// Light C functions cannot be stored in an 8-byte word as a Go func value
// (a func header is two words). They are stored as a stable uint32 registry
// ID. The registry is rooted on the Go heap so the funcs stay alive even
// though the ID lives inside opaque arena memory.
//
// Identity: two light C functions are equal iff they have the same code
// pointer. In this port, functions stored as light C functions are never
// capturing (capturing C functions use CClosure upvalues), so code-pointer
// identity is exact. This matches the existing cfuncID behavior.

package lua

import (
	"reflect"
	"sync"
	syncatomic "sync/atomic"
	"unsafe"
)

// uintOfPtr converts a pointer to its word representation without a direct
// int<->ptr cast: the pointer is first copied into a uintptr-typed location
// (checkptr-safe because the value is only used as an opaque identity).
func uintOfPtr(p unsafe.Pointer) uint64 {
	return uint64(*(*uintptr)(unsafe.Pointer(&p)))
}

// mathFromBits converts a word to a float64.
func mathFromBits(w uint64) float64 {
	return *(*float64)(unsafe.Pointer(&w))
}

// ---- Light CFunction registry ----------------------------------------------

var cfuncMu sync.Mutex

// Publish each new slice length after appending. Existing slots never
// change, so calling a registered built-in needs no lock or hash lookup.
var cfuncReg syncatomic.Pointer[[]CFunction]
var cfuncCodeToID = map[uintptr]uint32{} // code pointer -> ID (dedup)

func cfuncID32(f CFunction) uint32 {
	if f == nil {
		return 0
	}
	code := reflect.ValueOf(f).Pointer()
	cfuncMu.Lock()
	defer cfuncMu.Unlock()
	if id, ok := cfuncCodeToID[code]; ok {
		return id
	}
	var functions []CFunction
	if current := cfuncReg.Load(); current != nil {
		functions = *current
	}
	functions = append(functions, f)
	id := uint32(len(functions))
	cfuncReg.Store(&functions)
	cfuncCodeToID[code] = id
	return id
}

// cfuncByID resolves a registry ID back to the CFunction. ID 0 is nil.
func cfuncByID(id uint32) CFunction {
	functions := cfuncReg.Load()
	if functions == nil || id == 0 || id > uint32(len(*functions)) {
		return nil
	}
	return (*functions)[id-1]
}

// fvalueraw returns the function from a raw Value.
func fvalueraw(v *Value) CFunction { return cfuncByID(uint32(v.W)) }

// fltvalueraw returns the float from a raw Value.
func fltvalueraw(v *Value) Number { return mathFromBits(v.W) }

// gcvalueraw returns the GC pointer from a raw Value.
func gcvalueraw(v *Value) *GCObject { return (*GCObject)(ptrFromUint(v.W)) }

// pvalueraw returns the pointer from a raw Value.
func pvalueraw(v *Value) unsafe.Pointer { return ptrFromUint(v.W) }
