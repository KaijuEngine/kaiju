package dynlib

// Win64 SyscallN mirrors the first four argument slots into XMM0..3.
// The last three slots contain IEEE-754 float32 bits.
func CallFloats(fn, first, x, y, z uintptr) { Call4(fn, first, x, y, z) }
