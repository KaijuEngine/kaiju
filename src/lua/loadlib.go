// LuaPort: resources/lua-5.5.1/src/loadlib.c
//
// 1:1 port of the Lua 5.5.1 package library: package.loadlib, package.searchpath,
// package.preload/loaded/searchers/path/cpath/config, and the global require
// function. Since the Go port cannot dlopen C libraries (no cgo), the C
// searchers are stubs that report "dynamic libraries not enabled"; Lua
// modules (searcher_Lua) and preloads (searcher_preload) work normally.
//
// See PORTING.md for the porting plan and conventions.

package lua

import (
	"os"
	"strings"
	"unsafe"
)

const CLIBS = "_CLIBS"

const LUA_POF = "luaopen_"
const LUA_OFSEP = "_"

// LIB_FAIL is the 'where' value for a failed library load. The C fallback
// (no dlopen) defines LIB_FAIL as "absent"; the dlopen ports use "open".
const LIB_FAIL = "absent"

const LUA_PATH_VAR = "LUA_PATH"
const LUA_CPATH_VAR = "LUA_CPATH"

const DLMSG = "dynamic libraries not enabled; check your Lua installation"

// LUA_CSUBSEP / LUA_LSUBSEP: replacement for '.' in module names when
// searching for C / Lua loaders (luaconf.h defaults to LUA_DIRSEP).
const LUA_CSUBSEP = LUA_DIRSEP
const LUA_LSUBSEP = LUA_DIRSEP

// noenv checks the LUA_NOENV registry field.
func noenv(L *State) int {
	GetField(L, LUA_REGISTRYINDEX, bytePtrFromString("LUA_NOENV"))
	b := ToBoolean(L, -1)
	Pop(L, 1)
	return b
}

// setpath sets a package path field.
func setpath(L *State, fieldname, envname, dft *byte) {
	nver := PushFString(L, bytePtrFromString("%s%s"), envname, bytePtrFromString(LUA_VERSUFFIX))
	pathStr := os.Getenv(goString(nver))
	if pathStr == "" {
		pathStr = os.Getenv(goString(envname))
	}
	if pathStr == "" || noenv(L) != 0 {
		PushString(L, dft)
	} else if strings.Index(pathStr, ";;") == -1 {
		PushString(L, bytePtrFromString(pathStr))
	} else {
		// replace ";;" with the default path
		var b LuaL_Buffer
		LuaL_BuffInit(L, &b)
		parts := strings.SplitN(pathStr, ";;", 2)
		if parts[0] != "" {
			LuaL_AddLString(&b, bytePtrFromString(parts[0]), uint64(len(parts[0])))
			LuaL_AddChar(&b, *bytePtrFromString(LUA_PATH_SEP))
		}
		LuaL_AddString(&b, dft)
		if len(parts) == 2 && parts[1] != "" {
			LuaL_AddChar(&b, *bytePtrFromString(LUA_PATH_SEP))
			LuaL_AddLString(&b, bytePtrFromString(parts[1]), uint64(len(parts[1])))
		}
		LuaL_PushResult(&b)
	}
	SetField(L, -3, fieldname)
	Pop(L, 1)
}

// checkclib returns registry.CLIBS[path].
func checkclib(L *State, path *byte) unsafe.Pointer {
	var plib unsafe.Pointer
	GetField(L, LUA_REGISTRYINDEX, bytePtrFromString(CLIBS))
	GetField(L, -1, path)
	plib = ToUserdata(L, -1)
	Pop(L, 2)
	return plib
}

// ll_loadlib is package.loadlib (stub: no dynamic loading).
func ll_loadlib(L *State) int {
	LuaL_CheckString(L, 1)
	LuaL_CheckString(L, 2)
	LuaL_PushFail(L)
	PushString(L, bytePtrFromString(DLMSG))
	PushString(L, bytePtrFromString(LIB_FAIL))
	return 3
}

// readable checks whether a file is readable.
func readable(filename *byte) int {
	f, err := os.Open(goString(filename))
	if err != nil {
		return 0
	}
	f.Close()
	return 1
}

// getnextfilename gets the next name in a path list.
func getnextfilename(path **byte, end *byte) *byte {
	name := *path
	if uintptr(unsafe.Pointer(name)) == uintptr(unsafe.Pointer(end)) {
		return nil
	}
	if byteAt(name, 0) == 0 {
		setByteAt(name, 0, *bytePtrFromString(LUA_PATH_SEP))
		name = (*byte)(unsafe.Add(unsafe.Pointer(name), 1))
	}
	sep := strchrGo(name, *bytePtrFromString(LUA_PATH_SEP))
	if sep == nil {
		sep = end
	}
	setByteAt(sep, 0, 0)
	*path = sep
	return name
}

// pusherrornotfound pushes a "no file" error message.
func pusherrornotfound(L *State, path *byte) {
	var b LuaL_Buffer
	LuaL_BuffInit(L, &b)
	LuaL_AddString(&b, bytePtrFromString("no file '"))
	LuaL_AddGSub(&b, path, bytePtrFromString(LUA_PATH_SEP), bytePtrFromString("'\n\tno file '"))
	LuaL_AddString(&b, bytePtrFromString("'"))
	LuaL_PushResult(&b)
}

// searchpath searches for a file in a path list.
func searchpath(L *State, name, path, sep, dirsep *byte) *byte {
	var buff LuaL_Buffer
	var pathname, endpathname *byte
	var filename *byte
	if byteAt(sep, 0) != 0 && strchrGo(name, byteAt(sep, 0)) != nil {
		name = LuaL_GSub(L, name, sep, dirsep)
	}
	LuaL_BuffInit(L, &buff)
	LuaL_AddGSub(&buff, path, bytePtrFromString(LUA_PATH_MARK), name)
	LuaL_AddChar(&buff, 0)
	pathname = LuaL_BuffAddr(&buff)
	endpathname = (*byte)(unsafe.Add(unsafe.Pointer(pathname), int(LuaL_BuffLen(&buff)-1)))
	for {
		filename = getnextfilename(&pathname, endpathname)
		if filename == nil {
			break
		}
		if readable(filename) != 0 {
			return PushString(L, filename)
		}
	}
	LuaL_PushResult(&buff)
	pusherrornotfound(L, ToLString(L, -1, nil))
	return nil
}

// ll_searchpath is package.searchpath.
func ll_searchpath(L *State) int {
	f := searchpath(L, LuaL_CheckString(L, 1), LuaL_CheckString(L, 2),
		LuaL_OptString(L, 3, bytePtrFromString(".")), LuaL_OptString(L, 4, bytePtrFromString(LUA_DIRSEP)))
	if f != nil {
		return 1
	}
	LuaL_PushFail(L)
	Insert(L, -2)
	return 2
}

// findfile finds a file for a module.
func findfile(L *State, name *byte, pname *byte, dirsep *byte) *byte {
	var path *byte
	GetField(L, luaUpvalueIndex(1), pname)
	path = ToLString(L, -1, nil)
	if path == nil {
		LuaL_Error(L, bytePtrFromString("'package.%s' must be a string"), pname)
	}
	return searchpath(L, name, path, bytePtrFromString("."), dirsep)
}

// checkload checks the result of a module load.
func checkload(L *State, stat int, filename *byte) int {
	if stat != 0 {
		PushString(L, filename)
		return 2
	}
	return LuaL_Error(L, bytePtrFromString("error loading module '%s' from file '%s':\n\t%s"),
		ToLString(L, 1, nil), filename, ToLString(L, -1, nil))
}

// searcher_Lua is the Lua searcher.
func searcher_Lua(L *State) int {
	filename := findfile(L, LuaL_CheckString(L, 1), bytePtrFromString("path"), bytePtrFromString(LUA_DIRSEP))
	if filename == nil {
		return 1
	}
	return checkload(L, boolToInt(LuaL_LoadFileX(L, filename, bytePtrFromString("bt")) == LUA_OK), filename)
}

// loadfunc looks for an open function in a C library. The C fallback
// (no dlopen) never finds one: it pushes DLMSG and returns ERRFUNC.
func loadfunc(L *State, filename, modname *byte) int {
	_ = filename
	_ = modname
	PushString(L, bytePtrFromString(DLMSG))
	return ERRFUNC
}

const (
	ERRLIB = 1
	ERRFUNC = 2
)

// searcher_C is the C searcher. With no dynamic loading, it must still walk
// the cpath and report "no file '...'" when no file matches; only when a
// file exists does it report that dynamic libraries are not enabled.
func searcher_C(L *State) int {
	filename := findfile(L, LuaL_CheckString(L, 1), bytePtrFromString("cpath"), bytePtrFromString(LUA_CSUBSEP))
	if filename == nil {
		return 1
	}
	return checkload(L, boolToInt(loadfunc(L, filename, LuaL_CheckString(L, 1)) == 0), filename)
}

// searcher_Croot is the C root searcher (stub).
func searcher_Croot(L *State) int {
	return 0
}

// searcher_preload is the preload searcher.
func searcher_preload(L *State) int {
	name := LuaL_CheckString(L, 1)
	GetField(L, LUA_REGISTRYINDEX, bytePtrFromString(LUA_PRELOAD_TABLE))
	if GetField(L, -1, name) == LUA_TNIL {
		PushFString(L, bytePtrFromString("no field package.preload['%s']"), name)
		return 1
	}
	PushString(L, bytePtrFromString(":preload:"))
	return 2
}

// findloader finds a loader for a module.
func findloader(L *State, name *byte) {
	var msg LuaL_Buffer
	if GetField(L, luaUpvalueIndex(1), bytePtrFromString("searchers")) != LUA_TTABLE {
		LuaL_Error(L, bytePtrFromString("'package.searchers' must be a table"))
	}
	LuaL_BuffInit(L, &msg)
	LuaL_AddString(&msg, bytePtrFromString("\n\t"))
	for i := 1; ; i++ {
		if RawGetI(L, 3, Integer(i)) == LUA_TNIL {
			Pop(L, 1)
			LuaL_BuffSub(&msg, 2)
			LuaL_PushResult(&msg)
			LuaL_Error(L, bytePtrFromString("module '%s' not found:%s"), name, ToLString(L, -1, nil))
		}
		PushString(L, name)
		Call(L, 1, 2)
		if IsFunction(L, -2) {
			return
		}
		if IsString(L, -2) != 0 {
			Pop(L, 1)
			LuaL_AddValue(&msg)
			LuaL_AddString(&msg, bytePtrFromString("\n\t"))
		} else {
			Pop(L, 2)
		}
	}
}

// ll_require is the global require function.
func ll_require(L *State) int {
	name := LuaL_CheckString(L, 1)
	SetTop(L, 1)
	GetField(L, LUA_REGISTRYINDEX, bytePtrFromString(LUA_LOADED_TABLE))
	GetField(L, 2, name)
	if ToBoolean(L, -1) != 0 {
		return 1
	}
	Pop(L, 1)
	findloader(L, name)
	Rotate(L, -2, 1)
	PushValue(L, 1)
	PushValue(L, -3)
	Call(L, 2, 1)
	if !IsNil(L, -1) {
		SetField(L, 2, name)
	} else {
		Pop(L, 1)
	}
	if GetField(L, 2, name) == LUA_TNIL {
		PushBoolean(L, 1)
		Copy(L, -1, -2)
		SetField(L, 2, name)
	}
	Rotate(L, -2, 1)
	return 2
}

var pkFuncs = []LuaL_Reg{
	{"loadlib", ll_loadlib},
	{"searchpath", ll_searchpath},
	{"preload", nil},
	{"cpath", nil},
	{"path", nil},
	{"searchers", nil},
	{"loaded", nil},
	{"", nil},
}

var llFuncs = []LuaL_Reg{
	{"require", ll_require},
	{"", nil},
}

// createsearcherstable creates the searchers table.
func createsearcherstable(L *State) {
	searchers := []CFunction{searcher_preload, searcher_Lua, searcher_C, searcher_Croot}
	NewTable(L, len(searchers), 0)
	for i, s := range searchers {
		PushValue(L, -2)
		PushCClosure(L, s, 1)
		RawSetI(L, -2, Integer(i+1))
	}
	SetField(L, -2, bytePtrFromString("searchers"))
}

// luaopen_package opens the package library.
func luaopen_package(L *State) int {
	LuaL_GetSubTable(L, LUA_REGISTRYINDEX, bytePtrFromString(CLIBS))
	Pop(L, 1)
	LuaL_NewLib(L, pkFuncs)
	createsearcherstable(L)
	setpath(L, bytePtrFromString("path"), bytePtrFromString(LUA_PATH_VAR), bytePtrFromString(LUA_PATH_DEFAULT))
	setpath(L, bytePtrFromString("cpath"), bytePtrFromString(LUA_CPATH_VAR), bytePtrFromString(LUA_CPATH_DEFAULT))
	PushString(L, bytePtrFromString(LUA_DIRSEP+"\n"+LUA_PATH_SEP+"\n"+LUA_PATH_MARK+"\n"+LUA_EXEC_DIR+"\n"+LUA_IGMARK+"\n"))
	SetField(L, -2, bytePtrFromString("config"))
	LuaL_GetSubTable(L, LUA_REGISTRYINDEX, bytePtrFromString(LUA_LOADED_TABLE))
	SetField(L, -2, bytePtrFromString("loaded"))
	LuaL_GetSubTable(L, LUA_REGISTRYINDEX, bytePtrFromString(LUA_PRELOAD_TABLE))
	SetField(L, -2, bytePtrFromString("preload"))
	PushGlobalTable(L)
	PushValue(L, -2)
	LuaL_SetFuncs(L, llFuncs, 1)
	Pop(L, 1)
	return 1
}
