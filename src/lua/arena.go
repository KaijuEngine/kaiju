// LuaPort: (no direct C file) — Go-side memory arena backing Lua's allocator.
//
// This is the Kaiju-specific foundation of the Lua port: one stable pool of
// memory that all Lua objects, strings, tables, and stacks are carved from.
// The arena is a chain of fixed-size chunks that are never moved or grown in
// place, so every unsafe.Pointer handed out stays valid forever (except for
// blocks explicitly reallocated/freed by the lua_Alloc contract).
//
// Lua's own mark-and-sweep GC (lgc.go) runs entirely inside this pool; Go's
// GC never sees the Lua object graph (chunks are opaque []byte). A Go-side
// root (the State's Arena pointer, cleaned on Close) keeps the chunks alive.
//
// The allocator mirrors the lua_Alloc contract:
//   - frealloc(ud, NULL, x, s): create a new block of size s.
//   - frealloc(ud, p, x, 0):    free block p.
//   - frealloc(ud, p, x, y):    reallocate block p from x to y.
//
// See PORTING.md decision 1.

package lua

import (
	"fmt"
	"os"
	"runtime/debug"
	syncatomic "sync/atomic"
	"unsafe"
)

// arenaAlignment is the minimum alignment for every block (16 bytes covers
// the strongest natural alignment Lua needs).
const arenaAlignment = 16

// ArenaChunkSize is the size of each chunk of the arena. Chunks are only
// appended (never moved), so blocks never relocate.
const ArenaChunkSize = 16 << 20 // 16 MiB

// minArenaBlock is the minimum block size (must hold the free-list header).
const minArenaBlock = 16

// The arena reuses freed blocks through segregated size-class free lists
// (PORTING.md decision 1): one list per size class, so both allocation and
// release are O(1) instead of a linear scan over an unsorted list. Classes
// run at 16-byte granularity up to 4 KiB (where almost all Lua allocations
// live) and then double up to arenaMaxClassSize; anything larger goes
// through an exact-size map so giant blocks are still reused without
// rounding them up to a power of two.
const (
	arenaSmallClassLimit = 4096 // last 16-byte-granularity class size
	arenaMaxClassSize    = 8 << 20
	arenaNumSmallClasses = arenaSmallClassLimit / arenaAlignment
	arenaNumLargeClasses = 11 // 8 KiB .. 8 MiB, powers of two
	arenaNumClasses      = arenaNumSmallClasses + arenaNumLargeClasses
)

// arenaClassSameClass reports whether two sizes land in the same size class.
func arenaClassIndexSameClass(a, b uintptr) bool {
	ai, _ := arenaClassIndex(a)
	bi, _ := arenaClassIndex(b)
	return ai == bi
}

// arenaClassIndex maps a requested size to its free-list index and the
// exact block size handed out for that class. Every block in class i is
// exactly arenaClassSize(i) bytes, and a block always stays in the class of
// the size Lua last recorded for it (see Arena.realloc), so release can
// recover the class from osize alone.
func arenaClassIndex(n uintptr) (int, uintptr) {
	if n <= arenaSmallClassLimit {
		i := int((n + arenaAlignment - 1) / arenaAlignment)
		if i < 1 {
			i = 1
		}
		return i - 1, uintptr(i) * arenaAlignment
	}
	c := uintptr(arenaSmallClassLimit) * 2
	i := arenaNumSmallClasses
	for c < n {
		c <<= 1
		i++
	}
	return i, c
}

// freeBlock is written into a freed block's first words so the block can be
// linked into the arena free list without any external bookkeeping.
type freeBlock struct {
	size uintptr
	next *freeBlock
}

// arenaChunk is one contiguous backing allocation.
type arenaChunk struct {
	base   []byte
	offset int // next free byte offset within base
}

// ArenaCache retains at most one cleared chunk for a series of short-lived
// states. Only backing bytes are reused, never Lua objects or allocator state.
// Concurrent users always have independent storage and budgets.
type ArenaCache struct {
	spare syncatomic.Pointer[arenaChunk]
}

// NewLimitedArena borrows backing memory only after the budget permits
// allocating the first chunk. Use Close on this cache to return it.
func (cache *ArenaCache) NewLimitedArena(bytes uintptr, poll func()) *Arena {
	a := NewLimitedArena(bytes, poll)
	a.cache = cache
	return a
}

// Close runs normal state teardown before clearing all previously allocated
// bytes, including holes and free-list pointers. A failed close never recycles.
func (cache *ArenaCache) Close(L *State) {
	a, _ := G(L).Ud.(*Arena)
	L.Close()
	if a != nil && a.cache == cache && len(a.chunks) != 0 {
		c := a.chunks[0]
		if len(c.base) == ArenaChunkSize {
			// Detach the backing storage and stale free lists. Preserve the
			// budget error for callers checking Exhausted after teardown.
			*a = Arena{exhausted: a.exhausted}
			clear(c.base[:c.offset])
			c.offset = 0
			cache.spare.CompareAndSwap(nil, c)
		}
	}
}

// Arena is the stable memory pool backing a Lua state.
type Arena struct {
	chunks []*arenaChunk
	cache  *ArenaCache
	// Optional per-VM budgets used by embedded scripts. The Go-side arena
	// roots the callback and its captures for the lifetime of the state.
	limit, reserved uintptr
	exhausted       bool
	poll            func()
	work            int
	// classes holds one free list per size class; every block in class i is
	// exactly the class's size (see arenaClassIndex).
	classes [arenaNumClasses]*freeBlock
	// oversized tracks blocks larger than arenaMaxClassSize by their exact
	// size so they can be reused without a power-of-two round-up.
	oversized map[unsafe.Pointer]uintptr
	// boxBufs roots Go-heap LuaL_Buffer box buffers so the Go GC cannot
	// collect them while an arena-resident external string still references
	// them. Key is the buffer pointer; values are the backing []byte.
	boxBufs map[uintptr][]byte
	// debugLive tracks live blocks when KAIJU_ARENA_DEBUG is set: alloc adds,
	// free validates. Used to pinpoint allocator contract violations.
	debugLive  map[unsafe.Pointer]uintptr
	debugFreed map[unsafe.Pointer]string
	debug      bool
}

// NewArena creates an empty arena.
func NewArena() *Arena {
	a := &Arena{}
	if os.Getenv("KAIJU_ARENA_DEBUG") != "" {
		a.debug = true
		a.debugLive = make(map[unsafe.Pointer]uintptr)
		a.debugFreed = make(map[unsafe.Pointer]string)
	}
	return a
}

// NewLimitedArena caps the backing store (including retained free blocks).
// poll is called periodically from long-running library code that runs
// outside the bytecode interpreter's count hook. Zero bytes means unlimited.
func NewLimitedArena(bytes uintptr, poll func()) *Arena {
	a := NewArena()
	a.limit, a.poll = bytes, poll
	return a
}

// Exhausted reports whether the arena has refused a chunk allocation.
func (a *Arena) Exhausted() bool { return a.exhausted }

func (a *Arena) reserve(n uintptr) bool {
	if a.limit != 0 && n > a.limit-a.reserved {
		a.exhausted = true
		return false
	}
	a.reserved += n
	return true
}

func pollLibrary(L *State) {
	if a, ok := G(L).Ud.(*Arena); ok && a.poll != nil {
		a.work++
		if a.work == 1024 {
			a.work = 0
			a.poll()
		}
	}
}

// alloc returns a new zero-initialized block of at least n bytes.
// It pops a block from the size class's free list when one is available,
// else bumps from the chunk chain. Blocks larger than arenaMaxClassSize are
// reused through the exact-size map or carved from their own dedicated
// chunk so the returned pointer never points past the end of the backing
// array.
func (a *Arena) alloc(n uintptr) unsafe.Pointer {
	if n == 0 {
		return nil
	}
	if n > arenaMaxClassSize {
		p := a.allocOversized(alignUp(n))
		if a.debug {
			a.debugLive[p] = n
		}
		return p
	}
	idx, blockSize := arenaClassIndex(n)
	if fb := a.classes[idx]; fb != nil {
		a.classes[idx] = fb.next
		if a.debug {
			a.debugLive[unsafe.Pointer(fb)] = blockSize
			delete(a.debugFreed, unsafe.Pointer(fb))
		}
		return unsafe.Pointer(fb)
	}
	// Bump allocate a full class-size block so the block's true size always
	// matches its class (release relies on that invariant).
	chunk := a.current()
	if chunk == nil {
		return nil
	}
	off := alignUp(uintptr(chunk.offset))
	if off+blockSize > uintptr(len(chunk.base)) {
		chunk = a.addChunk()
		if chunk == nil {
			return nil
		}
		off = 0
	}
	chunk.offset = int(off + blockSize)
	p := unsafe.Pointer(&chunk.base[off])
	if a.debug {
		a.debugLive[p] = blockSize
		delete(a.debugFreed, p)
	}
	return p
}

// allocOversized returns a block of exactly n bytes (n > arenaMaxClassSize),
// reusing a previously freed oversized block that is large enough.
func (a *Arena) allocOversized(n uintptr) unsafe.Pointer {
	for ptr, size := range a.oversized {
		if size >= n {
			delete(a.oversized, ptr)
			// A reused block is live until freeBlock registers it again.
			return ptr
		}
	}
	if !a.reserve(n) {
		return nil
	}
	c := &arenaChunk{base: make([]byte, n)}
	c.offset = int(n)
	a.chunks = append(a.chunks, c)
	return unsafe.Pointer(&c.base[0])
}

// zeroBlock clears a block's bytes. Arena memory is invisible to the Go GC,
// so any Go pointer stored into it (light userdata values, LuaL_Buffer
// placeholders, external string data) is unrooted. If a block is reused
// while something still walks it as a GCObject list, stale raw pointer
// bytes would be reinterpreted as list pointers, recorded by the Go write
// barrier, and thrown on at flush time ("found bad pointer in Go heap").
// Zeroing makes every reuse start from pointer-free memory.
func zeroBlock(ptr unsafe.Pointer, n uintptr) {
	for i := uintptr(0); i+8 <= n; i += 8 {
		*(*uint64)(unsafe.Add(ptr, i)) = 0
	}
	for i := n - n%8; i < n; i++ {
		*(*byte)(unsafe.Add(ptr, i)) = 0
	}
}

// freeBlock returns a block to its size class's free list. osize is the
// size Lua last recorded for the block (the lua_Alloc contract guarantees
// the caller knows it); the block's true size is the class size for that
// osize (see arenaClassIndex and Arena.realloc).
func (a *Arena) freeBlock(ptr unsafe.Pointer, osize uintptr) {
	if ptr == nil {
		return
	}
	if a.debug {
		if _, ok := a.debugLive[ptr]; !ok {
			if prev, ok := a.debugFreed[ptr]; ok {
				panic(fmt.Sprintf("arena: DOUBLE free of block %p (osize=%d), previously freed at:\n%s\ncurrent stack:\n%s",
					ptr, osize, prev, debug.Stack()))
			}
			panic(fmt.Sprintf("arena: free of non-live block %p (osize=%d)\n%s",
				ptr, osize, debug.Stack()))
		}
		delete(a.debugLive, ptr)
		a.debugFreed[ptr] = string(debug.Stack())
	}
	if osize > arenaMaxClassSize {
		// Oversized blocks keep their exact recorded size. If the block was
		// reused for a smaller request, the stored size was already reduced
		// at reuse time, so osize is the tracked size.
		zeroBlock(ptr, osize)
		if a.oversized == nil {
			a.oversized = make(map[unsafe.Pointer]uintptr)
		}
		a.oversized[ptr] = osize
		return
	}
	idx, blockSize := arenaClassIndex(osize)
	zeroBlock(ptr, blockSize)
	fb := (*freeBlock)(ptr)
	fb.next = a.classes[idx]
	a.classes[idx] = fb
}

// realloc implements the lua_Alloc redefinition case.
// Shrinking stays in place while the block remains in the size class of the
// new size (the block's true size must keep matching the class of the size
// Lua records, so release can recover the class from osize alone); a class
// change allocates a new block, copies the old contents, and frees the old
// block. Growing allocates a new block, copies, and frees. Other live
// blocks never move.
func (a *Arena) realloc(ptr unsafe.Pointer, osize, nsize uintptr) unsafe.Pointer {
	if ptr == nil {
		return a.alloc(nsize)
	}
	if nsize == 0 {
		a.freeBlock(ptr, osize)
		return nil
	}
	if nsize <= osize {
		// Shrink in place while the block's true size still matches the
		// class of the size Lua will record for it (oversized blocks always
		// have enough room regardless of class bookkeeping).
		if osize > arenaMaxClassSize ||
			arenaClassIndexSameClass(osize, nsize) {
			return ptr // shrink in place
		}
	}
	newblock := a.alloc(nsize)
	if newblock == nil {
		return nil
	}
	n := osize
	if nsize < n {
		n = nsize
	}
	Memcpy(newblock, ptr, uint64(n))
	a.freeBlock(ptr, osize)
	return newblock
}

// current returns the last chunk, creating one if needed.
func (a *Arena) current() *arenaChunk {
	if len(a.chunks) == 0 {
		return a.addChunk()
	}
	return a.chunks[len(a.chunks)-1]
}

// addChunk appends a fresh chunk and returns it.
func (a *Arena) addChunk() *arenaChunk {
	if !a.reserve(ArenaChunkSize) {
		return nil
	}
	var c *arenaChunk
	if a.cache != nil && len(a.chunks) == 0 {
		c = a.cache.spare.Swap(nil)
	}
	if c == nil {
		c = &arenaChunk{base: make([]byte, ArenaChunkSize)}
	}
	a.chunks = append(a.chunks, c)
	return c
}

// Memcpy is the Go-side memory copy helper (klib style, inlined here so the
// arena has no dependency on the rest of the engine).
func Memcpy(dst unsafe.Pointer, src unsafe.Pointer, size uint64) {
	copy(unsafe.Slice((*byte)(dst), size), unsafe.Slice((*byte)(src), size))
}

// alignUp rounds n up to arenaAlignment.
func alignUp(n uintptr) uintptr {
	return (n + arenaAlignment - 1) &^ (arenaAlignment - 1)
}

// ArenaAlloc is the lua_Alloc-compatible allocator over a *Arena.
// The ud argument must be a *Arena.
func ArenaAlloc(ud any, ptr unsafe.Pointer, osize, nsize uintptr) unsafe.Pointer {
	a := ud.(*Arena)
	if ptr != nil && !arenaContains(a, ptr) {
		panic("ArenaAlloc received non-arena pointer " + fmt.Sprintf("%p osize=%d nsize=%d", ptr, osize, nsize) + "\n" +
			string(debug.Stack()))
	}
	if nsize == 0 {
		if ptr != nil {
			a.freeBlock(ptr, osize)
		}
		return nil
	}
	if ptr == nil {
		return a.alloc(nsize)
	}
	return a.realloc(ptr, osize, nsize)
}

// arenaContains reports whether p points inside any arena chunk.
func arenaContains(a *Arena, p unsafe.Pointer) bool {
	up := uintptr(p)
	for _, c := range a.chunks {
		base := uintptr(unsafe.Pointer(&c.base[0]))
		if up >= base && up < base+uintptr(len(c.base)) {
			return true
		}
	}
	return false
}
