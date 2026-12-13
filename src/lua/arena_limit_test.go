package lua

import "testing"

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
