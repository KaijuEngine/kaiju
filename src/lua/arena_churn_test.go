package lua

import (
	"fmt"
	"math/rand"
	"testing"
	"unsafe"
)

// TestArenaRandomChurn hammers alloc/realloc/free with pseudo-random sizes
// while verifying block contents survive, to catch any corruption in the
// size-class free lists.
func TestArenaRandomChurn(t *testing.T) {
	a := NewArena()
	rng := rand.New(rand.NewSource(42))

	type live struct {
		ptr  unsafe.Pointer
		size uintptr
		fill byte
	}
	var blocks []live
	var ops []string
	logOp := func(format string, args ...any) {
		ops = append(ops, fmt.Sprintf(format, args...))
	}
	dumpOps := func(msg string, args ...any) {
		start := len(ops) - 30
		if start < 0 {
			start = 0
		}
		for _, op := range ops[start:] {
			t.Log(op)
		}
		t.Fatal(fmt.Sprintf(msg, args...))
	}

	fill := func(p unsafe.Pointer, size uintptr, b byte) {
		s := unsafe.Slice((*byte)(p), size)
		for i := range s {
			s[i] = b
		}
	}
	verify := func(l live, where string, step, idx int) {
		s := unsafe.Slice((*byte)(l.ptr), l.size)
		for i := range s {
			if s[i] != l.fill {
				dumpOps("%s at step %d: block[%d] %p size %d corrupted at %d: got %d want %d",
					where, step, idx, l.ptr, l.size, i, s[i], l.fill)
			}
		}
	}

	for step := 0; step < 200000; step++ {
		switch rng.Intn(3) {
		case 0: // alloc
			size := uintptr(rng.Intn(9000)) + 1
			p := a.alloc(size)
			if p == nil {
				t.Fatal("alloc returned nil")
			}
			logOp("alloc %d -> %#x", size, p)
			l := live{p, size, byte(rng.Intn(255) + 1)}
			fill(p, size, l.fill)
			blocks = append(blocks, l)
		case 1: // realloc a random live block
			if len(blocks) == 0 {
				continue
			}
			i := rng.Intn(len(blocks))
			l := blocks[i]
			nsize := uintptr(rng.Intn(9000)) + 1
			np := a.realloc(l.ptr, l.size, nsize)
			if np == nil {
				t.Fatal("realloc returned nil")
			}
			logOp("realloc %#x %d->%d -> %#x", l.ptr, l.size, nsize, np)
			// The common prefix must survive.
			verify(live{np, minU(l.size, nsize), l.fill}, "realloc prefix", step, i)
			nl := live{np, nsize, l.fill}
			if nsize > l.size {
				// The grown tail is new memory; mark it with the fill too.
				fill(unsafe.Add(np, l.size), nsize-l.size, l.fill)
			}
			blocks[i] = nl
		case 2: // free a random live block
			if len(blocks) == 0 {
				continue
			}
			i := rng.Intn(len(blocks))
			l := blocks[i]
			a.freeBlock(l.ptr, l.size)
			logOp("free %#x %d", l.ptr, l.size)
			blocks = append(blocks[:i], blocks[i+1:]...)
		}
		// Verify all live blocks after every operation.
		for i, l := range blocks {
			verify(l, "steady state", step, i)
		}
	}
}

func minU(a, b uintptr) uintptr {
	if a < b {
		return a
	}
	return b
}
