// LuaPort: Phase 2 tests — arena + lmem + test allocator (luatest build).
//
// These tests verify:
//   - arena alloc/realloc/free, grow doubling, shrink, zero-size, too-big
//   - GCdebt accounting
//   - pointer stability (realloc never moves live blocks)
//   - failure injection through the Memcontrol test allocator
//   - allocator statistics (totalmem/alloccount) semantics

package lua

import (
	"testing"
	"unsafe"
)

// testState returns a minimal *State wired to the arena allocator, for
// exercising luaM_* without a fully built state.
func testState(t *testing.T) *State {
	t.Helper()
	// Arena-based allocator
	a := NewArena()
	L := &State{}
	L.LG = &global_State{
		Frealloc: func(ud any, ptr unsafe.Pointer, osize, nsize uintptr) unsafe.Pointer {
			return ArenaAlloc(ud, ptr, osize, nsize)
		},
		Ud:     a,
		Strt:   stringtable{},
		Nilvalue: TValue{}, // non-nil placeholder so completestate is true when needed
	}
	setnilvalue(&L.LG.Nilvalue)
	return L
}

// TestArenaAllocFree checks basic alloc/free and pointer stability.
func TestArenaAllocFree(t *testing.T) {
	a := NewArena()
	p1 := a.alloc(8)
	if p1 == nil {
		t.Fatal("alloc failed")
	}
	// zero the block, write a pattern
	pattern := [8]byte{1, 2, 3, 4, 5, 6, 7, 8}
	Memcpy(p1, unsafe.Pointer(&pattern), 8)
	p2 := a.alloc(16)
	if p2 == nil {
		t.Fatal("alloc failed")
	}
	if p1 == p2 {
		t.Fatal("two live allocations cannot overlap")
	}
	// free p2 and verify p1 contents still intact
	a.freeBlock(p2, 16)
	var got [8]byte
	Memcpy(unsafe.Pointer(&got[0]), p1, 8)
	if got[0] != 1 || got[7] != 8 {
		t.Fatalf("p1 corrupted after free: %v", got)
	}
	// realloc p1 to smaller (should stay in place)
	p1b := a.realloc(p1, 8, 4)
	if p1b != p1 {
		t.Fatal("shrink must stay in place")
	}
	// realloc p1 to larger (must move; contents preserved)
	p1c := a.realloc(p1, 4, 64)
	if p1c == p1 {
		t.Fatal("grow must allocate new block")
	}
	Memcpy(unsafe.Pointer(&got[0]), p1c, 4)
	if got[0] != 1 || got[3] != 4 {
		t.Fatalf("grown block contents not preserved: %v", got)
	}
}

// TestArenaAlignment checks every block is 16-byte aligned.
func TestArenaAlignment(t *testing.T) {
	a := NewArena()
	for i := 0; i < 100; i++ {
		p := a.alloc(uintptr(i*7 + 3))
		if uintptr(p)&(arenaAlignment-1) != 0 {
			t.Fatalf("block %d not aligned: %p", i, p)
		}
	}
}

// TestArenaManyBlocks ensures chunk growth works and no blocks overlap.
func TestArenaManyBlocks(t *testing.T) {
	a := NewArena()
	seen := map[uintptr]bool{}
	for i := 0; i < 5000; i++ {
		p := a.alloc(4096)
		if uintptr(p) == 0 {
			t.Fatal("nil block")
		}
		addr := uintptr(p)
		if seen[addr] {
			t.Fatalf("duplicate block address %x", addr)
		}
		seen[addr] = true
	}
	if len(a.chunks) < 2 {
		t.Fatalf("expected multiple chunks, got %d", len(a.chunks))
	}
}

// TestLmemGrowAux checks luaM_growaux_ doubling + limit clamp.
func TestLmemGrowAux(t *testing.T) {
	L := testState(t)
	psize := 0
	block := luaM_growaux_(L, nil, 1, &psize, 8, 100, "test")
	if psize != MINSIZEARRAY {
		t.Fatalf("first grow = %d, want %d", psize, MINSIZEARRAY)
	}
	if block == nil {
		t.Fatal("grow returned nil")
	}
	// grow incrementally (one element at a time) so psize doubles as needed
	for i := 1; i <= 98; i++ {
		block = luaM_growaux_(L, block, i, &psize, 8, 100, "test")
	}
	// At nelems=98, psize should be >= 99. Push to the limit: with limit 100,
	// psize can double only while < limit/2 (50); then it snaps to 100.
	if psize != 100 {
		t.Fatalf("after incremental growth, psize=%d want 100", psize)
	}
	// Now at the limit: adding another element must raise an error (too many)
	func() {
		defer func() {
			if r := recover(); r == nil {
				t.Fatal("expected 'too many' error at limit")
			}
		}()
		luaM_growaux_(L, block, 100, &psize, 8, 100, "test")
	}()
}

// TestLmemShrink checks luaM_shrinkvector_.
func TestLmemShrink(t *testing.T) {
	L := testState(t)
	psize := 16
	// allocate 16 * 8 = 128 bytes
	block := luaM_malloc_(L, uintptr(psize)*8, 0)
	if block == nil {
		t.Fatal("alloc failed")
	}
	block = luaM_shrinkvector_(L, block, &psize, 4, 8)
	if psize != 4 {
		t.Fatalf("shrink psize=%d want 4", psize)
	}
	if block == nil {
		t.Fatal("shrink returned nil")
	}
	luaM_free_(L, block, uintptr(4)*8)
}

// TestLmemZeroSize checks zero-size alloc returns nil and free of nil is ok.
func TestLmemZeroSize(t *testing.T) {
	L := testState(t)
	if p := luaM_malloc_(L, 0, 0); p != nil {
		t.Fatal("zero-size alloc must return nil")
	}
	luaM_free_(L, nil, 0) // must not panic
}

// TestGcDebtAccounting checks GCdebt deltas after alloc/free/realloc.
func TestGcDebtAccounting(t *testing.T) {
	L := testState(t)
	g := G(L)
	before := g.GCdebt
	p := luaM_malloc_(L, 32, 0)
	if g.GCdebt != before-32 {
		t.Fatalf("GCdebt after alloc: %d want %d", g.GCdebt, before-32)
	}
	luaM_free_(L, p, 32)
	if g.GCdebt != before {
		t.Fatalf("GCdebt after free: %d want %d", g.GCdebt, before)
	}
	// realloc 32 -> 64
	p2 := luaM_malloc_(L, 32, 0)
	q := luaM_realloc_(L, p2, 32, 64)
	if q == nil {
		t.Fatal("realloc failed")
	}
	if g.GCdebt != before-64 {
		t.Fatalf("GCdebt after realloc: %d want %d", g.GCdebt, before-64)
	}
	luaM_free_(L, q, 64)
}

// TestTestAllocator checks Memcontrol allocation statistics and failure
// injection (matching the C debug_realloc semantics).
func TestTestAllocator(t *testing.T) {
	mc, alloc := LuaTestAlloc()
	// alloc 100 bytes (tag 0)
	p := alloc(mc, nil, 0, 100)
	if p == nil {
		t.Fatal("alloc failed")
	}
	if mc.NumBlocks != 1 || mc.Total != 100 {
		t.Fatalf("after alloc: blocks=%d total=%d", mc.NumBlocks, mc.Total)
	}
	if mc.MaxMem != 100 {
		t.Fatalf("MaxMem=%d want 100", mc.MaxMem)
	}
	// realloc to 50 (shrink; counts unchanged since total decreases)
	p2 := alloc(mc, p, 100, 50)
	if p2 == nil {
		t.Fatal("shrink failed")
	}
	if mc.NumBlocks != 1 || mc.Total != 50 {
		t.Fatalf("after shrink: blocks=%d total=%d", mc.NumBlocks, mc.Total)
	}
	// failnext
	mc.FailNext = 1
	if alloc(mc, nil, 0, 10) != nil {
		t.Fatal("failnext must return nil")
	}
	// alloc again (failnext consumed)
	p3 := alloc(mc, nil, 0, 10)
	if p3 == nil {
		t.Fatal("alloc after failnext must succeed")
	}
	if mc.NumBlocks != 2 || mc.Total != 60 {
		t.Fatalf("after failnext: blocks=%d total=%d", mc.NumBlocks, mc.Total)
	}
	// countlimit
	mc.CountLimit = 1
	if alloc(mc, nil, 0, 20) == nil {
		t.Fatal("countlimit 1st alloc must succeed (consumes the limit)")
	}
	if alloc(mc, nil, 0, 20) != nil {
		t.Fatal("countlimit exhausted alloc must fail")
	}
	// memlimit
	mc.MemLimit = 100
	if alloc(mc, nil, 0, 1000) != nil {
		t.Fatal("memlimit overflow alloc must fail")
	}
	// free all -> counts zero
	alloc(mc, p2, 50, 0)
	alloc(mc, p3, 10, 0)
	if mc.NumBlocks != 1 || mc.Total != 20 {
		t.Fatalf("after frees: blocks=%d total=%d", mc.NumBlocks, mc.Total)
	}
}
