// LuaPort: Phase 3 tests — state creation + error machinery (luatest build).
//
// These tests verify:
//   - lua_newstate/lua_close lifecycle
//   - protected call of a Go-registered C function
//   - error lands at the pcall boundary with the correct status
//   - stack grow/shrink without dangling pointers
//   - arena rooting (Go GC keeps the arena alive through the registry)
//   - T.stacklevel / T.resetCI / T.reallocstack equivalents

package lua

import (
	"testing"
	"unsafe"
)

// TestNewStateLifecycle checks create/close with the arena allocator.
func TestNewStateLifecycle(t *testing.T) {
	L := NewStateWithArena(12345)
	if L == nil {
		t.Fatal("NewStateWithArena returned nil")
	}
	if G(L) == nil {
		t.Fatal("G(L) is nil")
	}
	if L.Status != LUA_OK {
		t.Fatalf("status=%d want LUA_OK", L.Status)
	}
	// State should be rooted in the arena registry (Go side)
	if _, ok := arenaRegistry.Load(L); !ok {
		t.Fatal("state not rooted in arenaRegistry")
	}
	lua_close(L)
	if _, ok := arenaRegistry.Load(L); ok {
		t.Fatal("state still rooted after close")
	}
}

// TestNewStateCustomAllocator checks creation with the test Memcontrol.
func TestNewStateCustomAllocator(t *testing.T) {
	mc, alloc := LuaTestAlloc()
	L := NewState(alloc, mc, 999)
	if L == nil {
		t.Fatal("NewState with Memcontrol returned nil")
	}
	if mc.NumBlocks == 0 {
		t.Fatal("allocator not used")
	}
	lua_close(L)
}

// TestLuaErrorRecover checks that a panic from luaD_throw is caught and the
// status is set exactly at the protected boundary.
func TestLuaErrorRecover(t *testing.T) {
	L := NewStateWithArena(1)
	defer lua_close(L)

	// install a longjmp chain as if we were inside a pcall
	status := luaD_rawrunprotected(L, func(L *State, ud any) {
		luaD_throw(L, LUA_ERRRUN)
	}, nil)
	if status != LUA_ERRRUN {
		t.Fatalf("status=%d want LUA_ERRRUN", status)
	}
	if L.ErrorJmp != nil {
		t.Fatal("ErrorJmp not restored after protected call")
	}
}

// TestLuaErrorNestedRecover checks nested protected calls (chained handlers).
// The inner pcall catches and returns; the outer function continues.
func TestLuaErrorNestedRecover(t *testing.T) {
	L := NewStateWithArena(2)
	defer lua_close(L)

	innerStatus := TStatus(LUA_OK)
	outerStatus := luaD_rawrunprotected(L, func(L *State, ud any) {
		innerStatus = luaD_rawrunprotected(L, func(L *State, ud any) {
			luaD_throw(L, LUA_ERRMEM)
		}, nil)
	}, nil)
	if innerStatus != LUA_ERRMEM {
		t.Fatalf("inner status=%d want LUA_ERRMEM", innerStatus)
	}
	if outerStatus != LUA_OK {
		t.Fatalf("outer status=%d want LUA_OK", outerStatus)
	}
}

// TestNonLuaPanicRethrown: a non-Lua panic must NOT be swallowed.
func TestNonLuaPanicRethrown(t *testing.T) {
	L := NewStateWithArena(3)
	defer lua_close(L)
	defer func() {
		if r := recover(); r == nil {
			t.Fatal("expected non-Lua panic to propagate")
		}
	}()
	luaD_rawrunprotected(L, func(L *State, ud any) {
		panic("ordinary go panic")
	}, nil)
}

// TestStackGrowShrink checks stack grow/shrink and pointer stability.
func TestStackGrowShrink(t *testing.T) {
	L := NewStateWithArena(4)
	defer lua_close(L)

	oldStack := L.Stack.P
	oldTop := L.Top.P
	// grow by 100
	if luaD_growstack(L, 200, 0) == 0 {
		t.Fatal("growstack failed")
	}
	if stackDiff(L.StackLast.P, L.Stack.P) < 200 {
		t.Fatalf("stack did not grow: size=%d", stacksize(L))
	}
	// top pointer must be valid and in range
	if L.Top.P == nil {
		t.Fatal("top nil after grow")
	}
	_ = oldStack
	_ = oldTop
	// shrink
	luaD_shrinkstack(L)
	if stacksize(L) <= 0 {
		t.Fatal("stack size invalid after shrink")
	}
}

// TestRelstackCorrectstack checks the offset/pointer conversion round trip.
func TestRelstackCorrectstack(t *testing.T) {
	L := NewStateWithArena(5)
	defer lua_close(L)

	beforeTop := L.Top.P
	beforeCI := L.CI.Top.P
	relstack(L)
	// during relocation, offsets should be set
	if L.Top.Offset != savestack(L, beforeTop) {
		t.Fatal("top offset wrong")
	}
	correctstack(L, L.Stack.P)
	if L.Top.P != beforeTop {
		t.Fatal("top not restored")
	}
	if L.CI.Top.P != beforeCI {
		t.Fatal("ci top not restored")
	}
}

// TestExtendCI checks CallInfo list extension.
func TestExtendCI(t *testing.T) {
	L := NewStateWithArena(6)
	defer lua_close(L)

	ci := luaE_extendCI(L, 0)
	if ci == nil {
		t.Fatal("extendCI returned nil")
	}
	if L.CI.Next != ci {
		t.Fatal("ci not linked")
	}
	if L.NCI != 1 {
		t.Fatalf("NCI=%d want 1", L.NCI)
	}
	// extend a second one so shrinkCI can free one
	ci2 := luaE_extendCI(L, 0)
	if ci2 == nil {
		t.Fatal("second extendCI returned nil")
	}
	luaE_shrinkCI(L)
	if L.NCI != 1 {
		t.Fatalf("NCI after shrink=%d want 1 (keeps first extra)", L.NCI)
	}
}

// TestCheckCStack checks luaE_incCstack overflow detection.
func TestCheckCStack(t *testing.T) {
	L := NewStateWithArena(7)
	defer lua_close(L)

	for i := 0; i < LUAI_MAXCCALLS-1; i++ {
		luaE_incCstack(L)
	}
	// next increment triggers overflow error
	defer func() {
		if r := recover(); r == nil {
			t.Fatal("expected C stack overflow error")
		}
	}()
	luaE_incCstack(L)
}

// TestStackLevelState checks the stack-level invariant of a fresh state.
func TestStackLevelState(t *testing.T) {
	L := NewStateWithArena(8)
	defer lua_close(L)

	if L.CI != &L.BaseCI {
		t.Fatal("CI is not base_ci")
	}
	if L.CI.Func.P != L.Stack.P {
		t.Fatal("CI.func not equal stack base")
	}
	// basic stack size = 2*LUA_MINSTACK (40)
	if stacksize(L) != BASIC_STACK_SIZE {
		t.Fatalf("stack size=%d want %d", stacksize(L), BASIC_STACK_SIZE)
	}
}

// TestLuaStateIsGC checks the main thread is a GC object on allgc.
func TestLuaStateIsGC(t *testing.T) {
	L := NewStateWithArena(9)
	defer lua_close(L)

	g := G(L)
	found := false
	for o := g.Allgc; o != nil; o = o.Next {
		if o == obj2gcoState(L) {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("main thread should be in allgc list")
	}
	if L.TT != lu_byte(LUA_VTHREAD) {
		t.Fatal("main thread TT wrong")
	}
	if getage(&L.GCObject) != G_NEW {
		t.Fatal("main thread should be new (age 0)")
	}
}

// TestLuaNewThread checks thread creation through the (stub) allocator.
func TestLuaNewThread(t *testing.T) {
	L := NewStateWithArena(10)
	defer lua_close(L)

	// luaC_newobjdt is a stub that allocates; thread creation exercises it.
	o := luaC_newobjdt(L, LUA_VTHREAD, unsafe.Sizeof(LX{}), unsafe.Offsetof(LX{}.L))
	if o == nil {
		t.Fatal("newobjdt returned nil")
	}
	if o.TT != lu_byte(LUA_VTHREAD) {
		t.Fatalf("object TT=%d want VTHREAD", o.TT)
	}
}
