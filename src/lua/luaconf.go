// LuaPort: resources/lua-5.5.1/src/luaconf.h
//
// 1:1 port of the Lua 5.5.1 header 'luaconf.h'.
// Configuration: paths, marks, defaults. Number types are in lua.go.
//
// See PORTING.md for the porting plan and conventions.

package lua

// ---- Paths ----------------------------------------------------------------

const LUA_PATH_SEP = ";"
const LUA_PATH_MARK = "?"
const LUA_EXEC_DIR = "!"

const LUA_VDIR = LUA_VERSION_MAJOR + "." + LUA_VERSION_MINOR

// Default paths (POSIX-style; Windows variants are handled in liolib/oslib).
const LUA_LDIR = "/usr/local/share/lua/" + LUA_VDIR + "/"
const LUA_CDIR = "/usr/local/lib/lua/" + LUA_VDIR + "/"

const LUA_PATH_DEFAULT = LUA_LDIR + "?.lua;" + LUA_LDIR + "?/init.lua;" +
	LUA_CDIR + "?.lua;" + LUA_CDIR + "?/init.lua;" +
	"./?.lua;" + "./?/init.lua"

const LUA_CPATH_DEFAULT = LUA_CDIR + "?.so;" + LUA_CDIR + "loadall.so;" + "./?.so"

const LUA_DIRSEP = "/"
const LUA_IGMARK = "-"

// ---- Misc config ----------------------------------------------------------

const LUAL_BUFFERSIZE = 16 * 8 * 8 // 16*sizeof(void*)*sizeof(lua_Number) = 1024

// ---- Numeric config (long long + double) ----------------------------------

const LUA_INTEGER_FRMLEN = "ll"
const LUA_NUMBER_FRMLEN = ""
const LUA_NUMBER_FMT = "%.15g"
const LUA_NUMBER_FMT_N = "%.17g"

const LUA_MAXINTEGER = Integer(9223372036854775807)
const LUA_MININTEGER = Integer(-9223372036854775808)
const LUA_MAXUNSIGNED = Unsigned(18446744073709551615)

// LUA_IDSIZE defined in lua.go.
