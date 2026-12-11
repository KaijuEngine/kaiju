//go:build luatest

// LuaPort: Phase 8 tests — aux library + standard libraries.
//
// Verifies LuaL_OpenLibs and core stdlib behavior end-to-end: base, string,
// table, math, utf8, io, os, package, coroutine, debug.

package lua

import (
	"testing"
)

// runWithLibs loads and runs src with all standard libraries open.
func runWithLibs(t *testing.T, src string) int {
	t.Helper()
	L := LuaL_NewState()
	defer lua_close(L)
	OpenLibs(L)
	return runChunk(t, L, src)
}

// runWithLibsResult runs src and returns the top result as integer.
func runWithLibsResult(t *testing.T, src string) Integer {
	t.Helper()
	L := LuaL_NewState()
	defer lua_close(L)
	OpenLibs(L)
	status := runChunk(t, L, src)
	if status != LUA_OK {
		t.Fatalf("run failed: %d", status)
	}
	var isnum int
	n := ToIntegerX(L, -1, &isnum)
	if isnum == 0 {
		t.Fatalf("result is not an integer")
	}
	return n
}

func TestPhase8OpenLibs(t *testing.T) {
	L := LuaL_NewState()
	defer lua_close(L)
	OpenLibs(L)
	// all standard libraries should be present as globals
	for _, name := range []string{"_G", "_VERSION", "assert", "string", "table", "math", "os", "io", "package", "coroutine", "utf8", "debug"} {
		GetGlobal(L, bytePtrFromString(name))
		if Type(L, -1) == LUA_TNIL {
			t.Fatalf("global %q not present after OpenLibs", name)
		}
		Pop(L, 1)
	}
}

func TestPhase8StringLib(t *testing.T) {
	tests := []struct {
		src  string
		want Integer
	}{
		{`return string.len("hello")`, 5},
		{`return string.sub("hello", 2, 4) == "ell" and 1 or 0`, 1},
		{`return string.rep("ab", 3) == "ababab" and 1 or 0`, 1},
		{`return string.upper("abc") == "ABC" and 1 or 0`, 1},
		{`return string.lower("ABC") == "abc" and 1 or 0`, 1},
		{`return string.byte("A")`, 65},
		{`return string.char(65, 66) == "AB" and 1 or 0`, 1},
		{`return string.reverse("abc") == "cba" and 1 or 0`, 1},
		{`local s, e = string.find("hello world", "world"); return s`, 7},
		{`return string.match("hello 123", "%d+") == "123" and 1 or 0`, 1},
		{`return string.gsub("a b c", " ", "-") == "a-b-c" and 1 or 0`, 1},
		{`return string.format("%d-%s", 42, "hi") == "42-hi" and 1 or 0`, 1},
		{`return string.format("%.2f", 3.14159) == "3.14" and 1 or 0`, 1},
		{`return string.rep("x", 0) == "" and 1 or 0`, 1},
		{`return string.find("abc", "b")`, 2},
	}
	for _, tc := range tests {
		got := runWithLibsResult(t, tc.src)
		if got != tc.want {
			t.Errorf("%q = %d, want %d", tc.src, got, tc.want)
		}
	}
}

func TestPhase8TableLib(t *testing.T) {
	tests := []struct {
		src  string
		want Integer
	}{
		{`local t = {10, 20, 30}; return table.concat(t, ",") == "10,20,30" and 1 or 0`, 1},
		{`local t = {10, 20}; table.insert(t, 30); return #t`, 3},
		{`local t = {10, 20, 30}; table.remove(t, 2); return t[2]`, 30},
		{`local t = {3, 1, 2}; table.sort(t); return t[1]`, 1},
		{`local t = table.pack(1, 2, 3); return t.n`, 3},
		{`local a, b, c = table.unpack({1, 2, 3}); return a + b + c`, 6},
		{`local t = {}; table.move({1,2,3}, 1, 3, 1, t); return #t`, 3},
	}
	for _, tc := range tests {
		got := runWithLibsResult(t, tc.src)
		if got != tc.want {
			t.Errorf("%q = %d, want %d", tc.src, got, tc.want)
		}
	}
}

func TestPhase8MathLib(t *testing.T) {
	tests := []struct {
		src  string
		want Integer
	}{
		{`return math.floor(3.7)`, 3},
		{`return math.ceil(3.2)`, 4},
		{`return math.type(1) == "integer" and 1 or 0`, 1},
		{`return math.type(1.5) == "float" and 1 or 0`, 1},
		{`return math.abs(-5)`, 5},
		{`return math.max(1, 5, 3)`, 5},
		{`return math.min(4, 2, 8)`, 2},
		{`return math.tointeger(3.0)`, 3},
		{`local r = math.random(1, 10); return r >= 1 and r <= 10 and 1 or 0`, 1},
	}
	for _, tc := range tests {
		got := runWithLibsResult(t, tc.src)
		if got != tc.want {
			t.Errorf("%q = %d, want %d", tc.src, got, tc.want)
		}
	}
}

func TestPhase8UTF8Lib(t *testing.T) {
	tests := []struct {
		src  string
		want Integer
	}{
		{`return utf8.len("hello")`, 5},
		{`return utf8.len("héllo")`, 5},
		{`return utf8.char(65) == "A" and 1 or 0`, 1},
		{`return utf8.codepoint("A")`, 65},
		{`local a = utf8.offset("héllo", 2); return a`, 2},
	}
	for _, tc := range tests {
		got := runWithLibsResult(t, tc.src)
		if got != tc.want {
			t.Errorf("%q = %d, want %d", tc.src, got, tc.want)
		}
	}
}

func TestPhase8CoroutineLib(t *testing.T) {
	tests := []struct {
		src  string
		want Integer
	}{
		{`local co = coroutine.create(function() return 42 end); local ok, v = coroutine.resume(co); return ok and v or 0`, 42},
		{`local co = coroutine.wrap(function() coroutine.yield(1); return 2 end); local a = co(); local b = co(); return a + b`, 3},
	}
	for _, tc := range tests {
		got := runWithLibsResult(t, tc.src)
		if got != tc.want {
			t.Errorf("%q = %d, want %d", tc.src, got, tc.want)
		}
	}
}

func TestPhase8BaseLib(t *testing.T) {
	tests := []struct {
		src  string
		want Integer
	}{
		{`return tonumber("42")`, 42},
		{`return tonumber("1010", 2)`, 10},
		{`return type({}) == "table" and 1 or 0`, 1},
		{`return type("x") == "string" and 1 or 0`, 1},
		{`return assert(true) and 1 or 0`, 1},
		{`return select("#", 1, 2, 3)`, 3},
		{`return rawequal({}, {}) and 0 or 1`, 1},
		{`local ok, err = pcall(function() error("boom") end); return ok and 0 or 1`, 1},
	}
	for _, tc := range tests {
		got := runWithLibsResult(t, tc.src)
		if got != tc.want {
			t.Errorf("%q = %d, want %d", tc.src, got, tc.want)
		}
	}
}

func TestPhase8IOFile(t *testing.T) {
	t.Chdir(t.TempDir())
	L := LuaL_NewState()
	defer lua_close(L)
	OpenLibs(L)
	// write then read a file through io
	status := runChunk(t, L, `
local f = assert(io.open("roundtrip.txt", "w"))
f:write("hello 123")
f:close()
local f2 = assert(io.open("roundtrip.txt", "r"))
local data = f2:read("a")
f2:close()
return data == "hello 123" and 1 or 0
`)
	if status != LUA_OK {
		t.Fatalf("run failed: %d", status)
	}
	if ToIntegerX(L, -1, nil) != 1 {
		t.Fatalf("io file roundtrip failed")
	}
}

func TestPhase8DebugLib(t *testing.T) {
	got := runWithLibsResult(t, `
local function foo() return 42 end
local info = debug.getinfo(foo, "S")
return (info.what == "Lua") and 1 or 0
`)
	if got != 1 {
		t.Fatalf("debug.getinfo failed: %d", got)
	}
}

func TestPhase8PackageRequire(t *testing.T) {
	got := runWithLibsResult(t, `
package.preload["mymod"] = function() return { value = 7 } end
local m = require("mymod")
return m.value
`)
	if got != 7 {
		t.Fatalf("require preload failed: %d", got)
	}
}

func TestPhase8DumpString(t *testing.T) {
	got := runWithLibsResult(t, `
local f = function() return 99 end
local b = string.dump(f)
local f2 = load(b)
return f2()
`)
	if got != 99 {
		t.Fatalf("string.dump load failed: %d", got)
	}
}
