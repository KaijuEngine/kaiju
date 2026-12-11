// LuaPort: resources/lua-5.5.1/src/lauxlib.h
//
// 1:1 port of the Lua 5.5.1 header 'lauxlib.h'.
// Auxiliary library: constants, LuaL_Buffer, LuaL_Reg, LuaL_Stream.
//
// See PORTING.md for the porting plan and conventions.

package lua

const LUA_GNAME = "_G"

const LUA_ERRFILE = LUA_ERRERR + 1

const LUA_LOADED_TABLE = "_LOADED"
const LUA_PRELOAD_TABLE = "_PRELOAD"

const LUAL_NUMSIZES = 16*8 + 8 // sizeof(lua_Integer)*16 + sizeof(lua_Number)

const LUA_NOREF = -2
const LUA_REFNIL = -1

const LUA_FILEHANDLE = "FILE*"

// LuaL_Reg is a name/function pair (luaL_Reg).
type LuaL_Reg struct {
	Name string
	Func CFunction
}

// LuaL_Buffer is the generic buffer (luaL_Buffer).
// In C the Init array is embedded in the (C-stack) buffer struct. Go stacks
// can move (grow/copy) during nested calls, so the buffer's inline storage is
// allocated on the Go heap instead: B.B then never points into a movable Go
// stack, and the light-userdata placeholder remains valid for the assertions.
type LuaL_Buffer struct {
	B    *byte
	Size uint64
	N    uint64
	L    *State
	Init []byte // Go-heap storage; len == LUAL_BUFFERSIZE after BuffInit
}

// LuaL_Stream is a file handle (luaL_Stream).
type LuaL_Stream struct {
	F      any // *os.File in the Go port
	Closef CFunction
}
