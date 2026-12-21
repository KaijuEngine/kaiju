package lua

import "testing"

func TestArenaCache(t *testing.T) {
	var cache ArenaCache
	a := cache.NewLimitedArena(ArenaChunkSize, nil)
	l := NewState(ArenaAlloc, a, 1)
	chunk := a.chunks[0]
	// A raw block leaves bytes behind that normal Lua teardown will
	// not touch. Make sure it, too, is scrubbed before reuse.
	*(*byte)(a.alloc(32)) = 123
	used := chunk.offset
	cache.Close(l)
	if chunk.offset != 0 {
		t.Fatal("retained allocation offset")
	}
	for _, b := range chunk.base[:used] {
		if b != 0 {
			t.Fatal("retained data from previous VM")
		}
	}
	small := cache.NewLimitedArena(ArenaChunkSize-1, nil)
	if small.alloc(1) != nil || !small.Exhausted() {
		t.Fatal("cached chunk bypassed budget")
	}
	b := cache.NewLimitedArena(ArenaChunkSize, nil)
	next := NewState(ArenaAlloc, b, 2)
	if b.chunks[0] != chunk || b.reserved != ArenaChunkSize {
		t.Fatal("expected charged, reused chunk")
	}
	if b.addChunk() != nil || !b.Exhausted() {
		t.Fatal("unexpected second chunk")
	}
	cache.Close(next)
	if !b.Exhausted() {
		t.Fatal("recycling lost budget error")
	}
}

func TestArenaLimitCountsBackingStorage(t *testing.T) {
	const large = 10 << 20
	const small = 9 << 20
	a := NewLimitedArena(ArenaChunkSize+large, nil)
	if a.alloc(128) == nil {
		t.Fatal("first chunk refused")
	}
	ptr := a.alloc(large)
	if ptr == nil {
		t.Fatal("oversized allocation refused")
	}
	a.freeBlock(ptr, large)
	if a.alloc(small) != ptr || a.Exhausted() {
		t.Fatal("freed storage was not reused")
	}
	if p := a.alloc(small); p != nil || !a.Exhausted() {
		t.Fatal("budget exceeded or live block reused")
	}
}
