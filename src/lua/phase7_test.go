//go:build luatest

// LuaPort: Phase 7 smoke tests — VM + public API.
//
// These are simple end-to-end runs through the Go port: load a chunk, call
// it, and check the results. They intentionally do not depend on the full
// standard library (Phase 8).

package lua

import (
	"testing"
	"unsafe"
)

// stringBytes converts a *byte C string to a Go string.
func stringBytes(p *byte, n int) string {
	return string(unsafe.Slice(p, n))
}

// runChunk loads and runs 'src' as the main chunk, returning LUA_OK or the
// error status.
func runChunk(t *testing.T, L *State, src string) int {
	t.Helper()
	data := []byte(src)
	pos := 0
	status := lua_load(L, func(L *State, ud any) (unsafe.Pointer, uintptr) {
		if pos >= len(data) {
			return nil, 0
		}
		p := unsafe.Pointer(&data[pos])
		sz := uintptr(len(data) - pos)
		pos = len(data)
		return p, sz
	}, nil, bytePtrFromString("=test"), nil)
	if status != LUA_OK {
		return status
	}
	// call the loaded chunk with 0 args; ignore results
	return PCall(L, 0, LUA_MULTRET, 0)
}

func TestPhase7BasicArith(t *testing.T) {
	L := NewStateWithArena(7001)
	defer lua_close(L)
	status := runChunk(t, L, "return 1 + 2 * 3\n")
	if status != LUA_OK {
		t.Fatalf("run failed: %d", status)
	}
	// top should have one result: 7
	if GetTop(L) != 1 {
		t.Fatalf("expected 1 result, got %d", GetTop(L))
	}
	if IsInteger(L, -1) == 0 {
		t.Fatalf("result should be integer")
	}
	if ToIntegerX(L, -1, nil) != 7 {
		t.Fatalf("1+2*3 = %d, want 7", ToIntegerX(L, -1, nil))
	}
}

func TestPhase7BasicString(t *testing.T) {
	L := NewStateWithArena(7002)
	defer lua_close(L)
	status := runChunk(t, L, "return 'hello' .. ' ' .. 'world'\n")
	if status != LUA_OK {
		t.Fatalf("run failed: %d", status)
	}
	var l uint64
	s := ToLString(L, -1, &l)
	if s == nil {
		t.Fatalf("result should be string")
	}
	if stringBytes(s, int(l)) != "hello world" {
		t.Fatalf("got %q", stringBytes(s, int(l)))
	}
}

func TestPhase7BasicTable(t *testing.T) {
	L := NewStateWithArena(7003)
	defer lua_close(L)
	status := runChunk(t, L, "local t = {}; t.x = 10; t.y = 20; return t.x + t.y\n")
	if status != LUA_OK {
		t.Fatalf("run failed: %d", status)
	}
	if ToIntegerX(L, -1, nil) != 30 {
		t.Fatalf("t.x+t.y = %d, want 30", ToIntegerX(L, -1, nil))
	}
}

func TestPhase7BasicLoop(t *testing.T) {
	L := NewStateWithArena(7004)
	defer lua_close(L)
	status := runChunk(t, L, "local s = 0; for i = 1, 10 do s = s + i end; return s\n")
	if status != LUA_OK {
		t.Fatalf("run failed: %d", status)
	}
	if ToIntegerX(L, -1, nil) != 55 {
		t.Fatalf("sum = %d, want 55", ToIntegerX(L, -1, nil))
	}
}

func TestPhase7Calls(t *testing.T) {
	L := NewStateWithArena(7005)
	defer lua_close(L)
	status := runChunk(t, L, "local function fact(n) if n <= 1 then return 1 end; return n * fact(n - 1) end; return fact(5)\n")
	if status != LUA_OK {
		t.Fatalf("run failed: %d", status)
	}
	if ToIntegerX(L, -1, nil) != 120 {
		t.Fatalf("fact(5) = %d, want 120", ToIntegerX(L, -1, nil))
	}
}
