// LuaPort: resources/lua-5.5.1/src/lua.h
//
// 1:1 port of the Lua 5.5.1 header 'lua.h'.
// Public API: types, constants, status codes, callback types.
//
// See PORTING.md in this package for the porting plan and conventions.

package lua

import "unsafe"

// ---- Version --------------------------------------------------------------

const LUA_VERSION_MAJOR_N = 5
const LUA_VERSION_MINOR_N = 5
const LUA_VERSION_RELEASE_N = 1

const LUA_VERSION_NUM = LUA_VERSION_MAJOR_N*100 + LUA_VERSION_MINOR_N
const LUA_VERSION_RELEASE_NUM = LUA_VERSION_NUM*100 + LUA_VERSION_RELEASE_N

const LUA_VERSION_MAJOR = "5"
const LUA_VERSION_MINOR = "5"
const LUA_VERSION_RELEASE = "1"

const LUA_VERSION = "Lua " + LUA_VERSION_MAJOR + "." + LUA_VERSION_MINOR
const LUA_RELEASE = LUA_VERSION + "." + LUA_VERSION_RELEASE

const LUA_COPYRIGHT = LUA_RELEASE + "  Copyright (C) 1994-2026 Lua.org, PUC-Rio"
const LUA_AUTHORS = "R. Ierusalimschy, L. H. de Figueiredo, W. Celes"

// LUA_SIGNATURE marks precompiled code.
const LUA_SIGNATURE = "\x1bLua"

// LUA_MULTRET is the option for multiple returns in lua_pcall/lua_call.
const LUA_MULTRET = -1

// ---- Pseudo-indices -------------------------------------------------------

const LUA_REGISTRYINDEX = -(2147483647/2 + 1000)

// luaUpvalueIndex returns the stack index for upvalue i (C macro).
func luaUpvalueIndex(i int) int { return LUA_REGISTRYINDEX - i }

// ---- Thread status --------------------------------------------------------

const (
	LUA_OK       = 0
	LUA_YIELD    = 1
	LUA_ERRRUN   = 2
	LUA_ERRSYNTAX = 3
	LUA_ERRMEM   = 4
	LUA_ERRERR   = 5
)

// ---- Basic types ----------------------------------------------------------

const (
	LUA_TNONE          = -1
	LUA_TNIL           = 0
	LUA_TBOOLEAN       = 1
	LUA_TLIGHTUSERDATA = 2
	LUA_TNUMBER        = 3
	LUA_TSTRING        = 4
	LUA_TTABLE         = 5
	LUA_TFUNCTION      = 6
	LUA_TUSERDATA      = 7
	LUA_TTHREAD        = 8
)

const LUA_NUMTYPES = 9

// LUA_MINSTACK is the minimum Lua stack available to a C function.
const LUA_MINSTACK = 20

// ---- Registry indices -----------------------------------------------------

const (
	LUA_RIDX_GLOBALS    = 2
	LUA_RIDX_MAINTHREAD = 3
	LUA_RIDX_LAST       = 3
)

// ---- Numeric types (luaconf.h defaults: long long + double) ----------------

// Number is lua_Number (double by default).
type Number = float64

// Integer is lua_Integer (long long by default).
type Integer = int64

// Unsigned is lua_Unsigned (unsigned long long by default).
type Unsigned = uint64

// KContext is lua_KContext (intptr_t by default).
type KContext = int64

// ---- Callback types -------------------------------------------------------

// CFunction is lua_CFunction.
type CFunction func(L *State) int

// KFunction is lua_KFunction.
type KFunction func(L *State, status int, ctx KContext) int

// Reader is lua_Reader.
type Reader func(L *State, ud any) (p unsafe.Pointer, sz uintptr)

// Writer is lua_Writer.
type Writer func(L *State, p unsafe.Pointer, sz uintptr, ud any) int

// Alloc is lua_Alloc.
type Alloc func(ud any, ptr unsafe.Pointer, osize, nsize uintptr) unsafe.Pointer

// WarnFunction is lua_WarnFunction.
type WarnFunction func(ud any, msg string, tocont int)

// Hook is lua_Hook.
type Hook func(L *State, ar *Debug)

// lua_State / lua_Debug are defined in lstate.go / ldebug.go.

// ---- Arithmetic / comparison ops ------------------------------------------

const (
	LUA_OPADD  = 0
	LUA_OPSUB  = 1
	LUA_OPMUL  = 2
	LUA_OPMOD  = 3
	LUA_OPPOW  = 4
	LUA_OPDIV  = 5
	LUA_OPIDIV = 6
	LUA_OPBAND = 7
	LUA_OPBOR  = 8
	LUA_OPBXOR = 9
	LUA_OPSHL  = 10
	LUA_OPSHR  = 11
	LUA_OPUNM  = 12
	LUA_OPBNOT = 13
)

const (
	LUA_OPEQ = 0
	LUA_OPLT = 1
	LUA_OPLE = 2
)

// ---- GC options -----------------------------------------------------------

const (
	LUA_GCSTOP      = 0
	LUA_GCRESTART   = 1
	LUA_GCCOLLECT   = 2
	LUA_GCCOUNT     = 3
	LUA_GCCOUNTB    = 4
	LUA_GCSTEP      = 5
	LUA_GCISRUNNING = 6
	LUA_GCGEN       = 7
	LUA_GCINC       = 8
	LUA_GCPARAM     = 9
)

// ---- GC parameters --------------------------------------------------------

const (
	LUA_GCPMINORMUL   = 0
	LUA_GCPMAJORMINOR = 1
	LUA_GCPMINORMAJOR = 2
	LUA_GCPPAUSE      = 3
	LUA_GCPSTEPMUL    = 4
	LUA_GCPSTEPSIZE   = 5
)

const LUA_GCPN = 6

// ---- Debug API ------------------------------------------------------------

const (
	LUA_HOOKCALL     = 0
	LUA_HOOKRET      = 1
	LUA_HOOKLINE     = 2
	LUA_HOOKCOUNT    = 3
	LUA_HOOKTAILCALL = 4
)

const (
	LUA_MASKCALL  = 1 << LUA_HOOKCALL
	LUA_MASKRET   = 1 << LUA_HOOKRET
	LUA_MASKLINE  = 1 << LUA_HOOKLINE
	LUA_MASKCOUNT = 1 << LUA_HOOKCOUNT
)

// ---- Misc API constants ---------------------------------------------------

const LUA_N2SBUFFSZ = 64
const LUA_IDSIZE = 60
const LUA_EXTRASPACE = 8 // sizeof(void*)
