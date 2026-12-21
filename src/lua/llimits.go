// LuaPort: resources/lua-5.5.1/src/llimits.h
//
// 1:1 port of the Lua 5.5.1 header 'llimits.h'.
// Base types, limits, and cast helpers.
//
// See PORTING.md in this package for the porting plan and conventions.

package lua

import (
	"fmt"
	"runtime"
)

// lu_byte is an unsigned char (Lua small naturals).
type lu_byte = uint8

// ls_byte is a signed char (Lua signed small naturals).
type ls_byte = int8

// l_uint32 is an unsigned with at least 4 bytes.
type l_uint32 = uint32

// l_mem is a signed integer big enough to count total memory used by Lua.
type l_mem = int64

// lu_mem is the corresponding unsigned type.
type lu_mem = uint64

// TStatus is the type for thread status/error codes.
type TStatus = uint8

// MAX_SIZET is the maximum value for size_t.
const MAX_SIZET = ^uint64(0)

// MAX_SIZE is the maximum size for strings and userdata visible for Lua.
// (llimits.h: sizeof(size_t) < sizeof(lua_Integer) ? MAX_SIZET :
// cast_sizet(LUA_MAXINTEGER). With 64-bit size_t and lua_Integer, this is
// LUA_MAXINTEGER, matching the C build.)
const MAX_SIZE = uint64(LUA_MAXINTEGER)

// APIstatus returns the C API representation of a TStatus (a plain int).
func APIstatus(st TStatus) int { return int(st) }

// LuaTestAssert is defined in ltests.go (build tag luatest); provide a
// default so non-test builds compile.
const LuaTestAssertDefault = false

// LuaTestAsserts is set to true by the luatest build (LUAI_ASSERT); it
// makes lua_assert active, matching the official test configuration.
var LuaTestAsserts = false

func lua_assert(c bool) {
	if LuaTestAsserts && !c {
		assertFailed()
	}
}

// Keep diagnostics out of the interpreter's inline assertion checks.
func assertFailed() {
	if _, file, line, ok := runtime.Caller(2); ok {
		panic(fmt.Sprintf("lua_assert failed at %s:%d", file, line))
	}
	panic("lua_assert failed")
}

// check_exp evaluates e, asserting c.
func check_exp[T any](c bool, e T) T {
	lua_assert(c)
	return e
}

// luai_likely/luai_unlikely hint branch prediction (no-ops in Go).
func luai_likely(x bool) bool   { return x }
func luai_unlikely(x bool) bool { return x }

func l_likely(x bool) bool   { return x }
func l_unlikely(x bool) bool { return x }

// Cast helpers (casts are macros in C; functions here keep arithmetic safe).
func castInt(i int64) int           { return int(i) }
func castUint(i uint64) uint32      { return uint32(i) }
func castByte(i int) lu_byte        { return lu_byte(i) }
func castNumber(f float64) Number   { return Number(f) }
func castInteger(i int64) Integer   { return Integer(i) }
func castSizet(i uint64) uint64     { return uint64(i) }
func castLuaS2U(i Integer) Unsigned { return Unsigned(i) }
func castLuaU2S(i Unsigned) Integer { return Integer(i) }
func castInst(i uint64) Instruction { return Instruction(i) }
