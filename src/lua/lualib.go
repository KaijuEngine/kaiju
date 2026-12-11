// LuaPort: resources/lua-5.5.1/src/lualib.h
//
// 1:1 port of the Lua 5.5.1 header 'lualib.h'.
// Standard library names and open functions (declarations only in Phase 1).
//
// See PORTING.md for the porting plan and conventions.

package lua

const LUA_VERSUFFIX = "_" + LUA_VERSION_MAJOR + "_" + LUA_VERSION_MINOR

const (
	LUA_GLIBK   = 1
	LUA_LOADLIBK = LUA_GLIBK << 1
	LUA_COLIBK   = LUA_LOADLIBK << 1
	LUA_DBLIBK   = LUA_COLIBK << 1
	LUA_IOLIBK   = LUA_DBLIBK << 1
	LUA_MATHLIBK = LUA_IOLIBK << 1
	LUA_OSLIBK   = LUA_MATHLIBK << 1
	LUA_STRLIBK  = LUA_OSLIBK << 1
	LUA_TABLIBK  = LUA_STRLIBK << 1
	LUA_UTF8LIBK = LUA_TABLIBK << 1
)

const (
	LUA_LOADLIBNAME  = "package"
	LUA_COLIBNAME    = "coroutine"
	LUA_DBLIBNAME    = "debug"
	LUA_IOLIBNAME    = "io"
	LUA_MATHLIBNAME  = "math"
	LUA_OSLIBNAME    = "os"
	LUA_STRLIBNAME   = "string"
	LUA_TABLIBNAME   = "table"
	LUA_UTF8LIBNAME  = "utf8"
)
