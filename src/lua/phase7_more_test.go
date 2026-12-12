//go:build luatest

// LuaPort: Phase 7 VM tests (extended) — metamethods via the C API, closures,
// varargs, upvalues, errors, coroutines, hooks and public API surface.
//
// The standard library (setmetatable, tostring, ...) is Phase 8, so these
// tests exercise VM/API features through the C API and raw language features.

package lua

import (
	"testing"
	"unsafe"
)

// runExpr loads and runs 'src' (which returns one value) and returns the
// TValue at the top after the call.
func runExpr(t *testing.T, L *State, src string) *TValue {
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
		t.Fatalf("lua_load failed: %d", status)
	}
	if PCall(L, 0, 1, 0) != LUA_OK {
		msg := stackErrString(L)
		t.Fatalf("PCall failed: %s", msg)
	}
	return s2v(stackPrev(L.Top.P))
}

// runChunkStatus returns the pcall status (and leaves the error on top).
func runChunkStatus(t *testing.T, L *State, src string) int {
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
	return PCall(L, 0, LUA_MULTRET, 0)
}

// ---- C API helpers ---------------------------------------------------------

// setGlobalInt sets a global integer variable.
func setGlobalInt(t *testing.T, L *State, name string, v Integer) {
	t.Helper()
	PushInteger(L, v)
	SetGlobal(L, bytePtrFromString(name))
}

// setGlobalC sets a global C function.
func setGlobalC(t *testing.T, L *State, name string, f CFunction) {
	t.Helper()
	PushCClosure(L, f, 0)
	SetGlobal(L, bytePtrFromString(name))
}

// getGlobalInt reads a global integer.
func getGlobalInt(t *testing.T, L *State, name string) Integer {
	t.Helper()
	GetGlobal(L, bytePtrFromString(name))
	v := ToIntegerX(L, -1, nil)
	Pop(L, 1)
	return v
}

func TestPhase7ClosuresAndUpvalues(t *testing.T) {
	L := NewStateWithArena(7103)
	defer lua_close(L)
	v := runExpr(t, L, "local function make() local x = 10; return function() x = x + 1; return x end end; local f = make(); f(); return f()\n")
	if ivalue(v) != 12 {
		t.Fatalf("upvalue closure got %d, want 12", ivalue(v))
	}
}

func TestPhase7Varargs(t *testing.T) {
	L := NewStateWithArena(7104)
	defer lua_close(L)
	// Use a C function to select args (select not available yet)
	v := runExpr(t, L, "local function sum(a, b, c) return a + b + c end; return sum(1, 2, 3)\n")
	if ivalue(v) != 6 {
		t.Fatalf("sum got %d, want 6", ivalue(v))
	}
	// varargs via ... in a function
	v = runExpr(t, L, "local function s(...) local a, b = ...; return a + b end; return s(4, 5)\n")
	if ivalue(v) != 9 {
		t.Fatalf("vararg s got %d, want 9", ivalue(v))
	}
}

func TestPhase7Errors(t *testing.T) {
	L := NewStateWithArena(7102)
	defer lua_close(L)
	status := runChunkStatus(t, L, "return nil + 1\n")
	if status != LUA_ERRRUN {
		t.Fatalf("expected LUA_ERRRUN, got %d", status)
	}
	msg := stackErrString(L)
	if msg == "" {
		t.Fatal("expected error message")
	}
	t.Logf("error message: %q", msg)
	// division by zero
	status = runChunkStatus(t, L, "return 1 // 0\n")
	if status != LUA_ERRRUN {
		t.Fatalf("expected LUA_ERRRUN for div-by-zero, got %d", status)
	}
}

func TestPhase7TailCalls(t *testing.T) {
	L := NewStateWithArena(7108)
	defer lua_close(L)
	// tail recursion
	v := runExpr(t, L, "local function loop(n, acc) if n == 0 then return acc end; return loop(n - 1, acc + n) end; return loop(100, 0)\n")
	if ivalue(v) != 5050 {
		t.Fatalf("tail loop got %d, want 5050", ivalue(v))
	}
}

func TestPhase7StringConcatChain(t *testing.T) {
	L := NewStateWithArena(7109)
	defer lua_close(L)
	v := runExpr(t, L, "local s = 'a' .. 'b' .. 'c' .. 'd' .. 'e'; return #s\n")
	if ivalue(v) != 5 {
		t.Fatalf("concat chain length = %d, want 5", ivalue(v))
	}
}

func TestPhase7UpvalueClose(t *testing.T) {
	L := NewStateWithArena(7110)
	defer lua_close(L)
	// closures capture loop variables (shared upvalue in 5.5? actually local f)
	v := runExpr(t, L, "local f; do local x = 1; f = function() return x end end; return f()\n")
	if ivalue(v) != 1 {
		t.Fatalf("closed upvalue = %d, want 1", ivalue(v))
	}
}

func TestPhase7Coroutine(t *testing.T) {
	L := NewStateWithArena(7111)
	defer lua_close(L)
	// Register a C function 'yield' that yields the first arg.
	setGlobalC(t, L, "yield", func(L *State) int {
		Yield(L, 1, 0, nil)
		return 1
	})
	co := L.Newthread()
	co2body := `
		local function coro()
			local a = yield(1)
			local b = yield(a + 1)
			return b + 2
		end
		return coro
	`
	data := []byte(co2body)
	pos := 0
	status := lua_load(L, func(L *State, ud any) (unsafe.Pointer, uintptr) {
		if pos >= len(data) {
			return nil, 0
		}
		p := unsafe.Pointer(&data[pos])
		sz := uintptr(len(data) - pos)
		pos = len(data)
		return p, sz
	}, nil, bytePtrFromString("=coro"), nil)
	if status != LUA_OK {
		t.Fatalf("load failed: %d", status)
	}
	if PCall(L, 0, 1, 0) != LUA_OK {
		t.Fatalf("pcall failed: %s", stackErrString(L))
	}
	PushValue(L, -1)
	XMove(L, co, 1)
	nres := 0
	rs := Resume(co, nil, 0, &nres)
	if rs != LUA_YIELD {
		t.Fatalf("resume 1: status=%d want YIELD (%s)", rs, stackErrString(co))
	}
	if nres != 1 || ToIntegerX(co, -1, nil) != 1 {
		t.Fatalf("resume 1: nres=%d v=%d want 1", nres, ToIntegerX(co, -1, nil))
	}
	Pop(co, 1)
	PushInteger(co, 10)
	rs = Resume(co, nil, 1, &nres)
	if rs != LUA_YIELD {
		t.Fatalf("resume 2: status=%d want YIELD (%s)", rs, stackErrString(co))
	}
	if nres != 1 || ToIntegerX(co, -1, nil) != 11 {
		t.Fatalf("resume 2: nres=%d v=%d want 11", nres, ToIntegerX(co, -1, nil))
	}
	Pop(co, 1)
	PushInteger(co, 20)
	rs = Resume(co, nil, 1, &nres)
	if rs != LUA_OK {
		t.Fatalf("resume 3: status=%d want OK (%s)", rs, stackErrString(co))
	}
	if nres != 1 || ToIntegerX(co, -1, nil) != 22 {
		t.Fatalf("resume 3: nres=%d v=%d want 22", nres, ToIntegerX(co, -1, nil))
	}
}

func TestPhase7Hook(t *testing.T) {
	L := NewStateWithArena(7112)
	defer lua_close(L)
	count := 0
	L.Hook = func(L *State, ar *Debug) {
		count++
	}
	L.Hookmask = LUA_MASKCALL
	v := runExpr(t, L, "local function f() return 1 end; return f()\n")
	if ivalue(v) != 1 {
		t.Fatalf("f() = %d want 1", ivalue(v))
	}
	if count < 1 {
		t.Fatalf("hook count = %d, want >=1", count)
	}
}

func TestPhase7GCAPI(t *testing.T) {
	L := NewStateWithArena(7113)
	defer lua_close(L)
	// GCCOUNT should be > 0; GCRESTART should work
	if GC(L, LUA_GCCOUNT) <= 0 {
		t.Fatalf("GCCOUNT = %d want > 0", GC(L, LUA_GCCOUNT))
	}
	if GC(L, LUA_GCSTOP) != 0 {
		t.Fatal("GCSTOP failed")
	}
	if GC(L, LUA_GCISRUNNING) != 0 {
		t.Fatal("GCISRUNNING should be 0 after GCSTOP")
	}
	if GC(L, LUA_GCRESTART) != 0 {
		t.Fatal("GCRESTART failed")
	}
	// run a full collect
	GC(L, LUA_GCCOLLECT)
}

func TestPhase7DumpLoad(t *testing.T) {
	L := NewStateWithArena(7114)
	defer lua_close(L)
	// Compile a chunk, dump it, and load it back.
	runExpr(t, L, "local function add(a, b) return a + b end; return add\n")
	// v is now the 'add' function on top of the stack.
	var buf []byte
	status := Dump(L, func(L *State, p unsafe.Pointer, sz uintptr, ud any) int {
		b := ud.(*[]byte)
		if p == nil {
			return 0
		}
		*b = append(*b, unsafe.Slice((*byte)(p), sz)...)
		return 0
	}, &buf, 0)
	if status != 0 {
		t.Fatalf("dump failed: %d", status)
	}
	if len(buf) == 0 || buf[0] != 0x1b {
		t.Fatal("dump missing signature")
	}
	Pop(L, 1) // remove the function
	// Load the dumped chunk back
	pos := 0
	status2 := lua_load(L, func(L *State, ud any) (unsafe.Pointer, uintptr) {
		if pos >= len(buf) {
			return nil, 0
		}
		p := unsafe.Pointer(&buf[pos])
		sz := uintptr(len(buf) - pos)
		pos = len(buf)
		return p, sz
	}, nil, bytePtrFromString("=dumped"), nil)
	if status2 != LUA_OK {
		t.Fatalf("load dumped failed: %d %s", status2, stackErrString(L))
	}
	// call the loaded function with 3, 4
	PushInteger(L, 3)
	PushInteger(L, 4)
	if PCall(L, 2, 1, 0) != LUA_OK {
		t.Fatalf("pcall dumped failed: %s", stackErrString(L))
	}
	if ToIntegerX(L, -1, nil) != 7 {
		t.Fatalf("dumped add(3,4) = %d want 7", ToIntegerX(L, -1, nil))
	}
}
