package dynlib

// js/wasm can include declarations shared with native renderers. A loader
// probe must fail, and reaching an actual native function is a programming error.
func open(string) Library                   { return 0 }
func (Library) lookup(string) uintptr       { return 0 }
func (Library) Close()                      {}
func call(uintptr, ...uintptr) uintptr      { panic("dynlib: native call in WebAssembly") }
func CallFloats(fn, first, x, y, z uintptr) { Call4(fn, first, x, y, z) }
