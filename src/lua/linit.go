// LuaPort: resources/lua-5.5.1/src/linit.c
//
// 1:1 port of the Lua 5.5.1 library initialization: luaL_openselectedlibs
// opens the selected standard libraries, and luaL_openlibs opens them all.
//
// See PORTING.md for the porting plan and conventions.

package lua

// stdlibs is the list of standard libraries, in the same ORDER as their
// respective LUA_<libname>K constants (linit.c: stdlibs).
var stdlibs = []LuaL_Reg{
	{LUA_GNAME, luaopen_base},
	{LUA_LOADLIBNAME, luaopen_package},
	{LUA_COLIBNAME, luaopen_coroutine},
	{LUA_DBLIBNAME, luaopen_debug},
	{LUA_IOLIBNAME, luaopen_io},
	{LUA_MATHLIBNAME, luaopen_math},
	{LUA_OSLIBNAME, luaopen_os},
	{LUA_STRLIBNAME, luaopen_string},
	{LUA_TABLIBNAME, luaopen_table},
	{LUA_UTF8LIBNAME, luaopen_utf8},
	{"", nil},
}

// OpenSelectedLibs is luaL_openselectedlibs: requires libs where the mask
// 'load' has a bit set, preloads them where only 'preload' has the bit.
func OpenSelectedLibs(L *State, load, preload int) {
	LuaL_GetSubTable(L, LUA_REGISTRYINDEX, bytePtrFromString(LUA_PRELOAD_TABLE))
	mask := 1
	for _, lib := range stdlibs {
		if lib.Name == "" {
			break
		}
		if load&mask != 0 {
			LuaL_RequireF(L, bytePtrFromString(lib.Name), lib.Func, 1)
			Pop(L, 1)
		} else if preload&mask != 0 {
			PushCClosure(L, lib.Func, 0)
			SetField(L, -2, bytePtrFromString(lib.Name))
		}
		mask <<= 1
	}
	Pop(L, 1)
}

// OpenLibs is luaL_openlibs: opens all standard libraries.
func OpenLibs(L *State) {
	OpenSelectedLibs(L, ^0, 0)
}
