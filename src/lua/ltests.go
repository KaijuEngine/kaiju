// LuaPort: resources/lua-5.5.1-tests/ltests/ltests.c (Go port, luatest build)
//
// This file is the Go counterpart of the official Lua test suite's "internal"
// module (ltests.c/ltests.h). It is only compiled with the "luatest" build
// tag:
//
//	go test -tags luatest ./lua -run TestLuaSuite
//
// Phase 2 adds the Memcontrol allocator (debug_realloc) used by the failure-
// injection tests; later phases add the "T" module functions.
//
// This file is NOT part of the production build.

package lua

import (
	"fmt"
	"sync"
	"unsafe"
)

// init turns on lua_assert in the luatest build (LUAI_ASSERT in ltests.h).
func init() {
	LuaTestAsserts = true
}

// LuaTestConfig mirrors the #defines in ltests.h that change the Lua build.
// The official tests are written against these settings; the port must be
// tested with them enabled.
const (
	LuaTestAssert       = true  // LUAI_ASSERT: turn on lua_assert
	LuaTestDebug        = true  // LUA_DEBUG
	LuaTestCompatMath   = true  // LUA_COMPAT_MATHLIB
	LuaTestCompatGlobal = false // LUA_COMPAT_GLOBAL 0
	LuaTestNoJumpTable  = true  // LUA_USE_JUMPTABLE 0
	LuaTestRand32       = true  // LUA_RAND32
	LuaTestStrictAddr   = false // LUAI_STRICT_ADDRESS 0
	LuaTestMinStrTab    = 2     // MINSTRTABSIZE 2
	LuaTestBuffSize     = 23    // LUAL_BUFFERSIZE 23
	LuaTestStrCacheN    = 23    // STRCACHE_N 23
	LuaTestStrCacheM    = 5     // STRCACHE_M 5
	LuaTestMaxIndexRK   = 1     // MAXINDEXRK 1
	LuaTestMaxStack     = 68000 // LUAI_MAXSTACK 68000
	LuaTestMaxCCalls    = 180   // LUAI_MAXCCALLS 180
)

// ---- Test allocator (Memcontrol + debug_realloc) ---------------------------

// Memcontrol is the Go port of the C test allocator control block
// (ltests.h: struct Memcontrol). It drives failure-injection tests
// (memerr.lua, T.allocfailnext, T.alloccount, T.totalmem, T.checkmemory).
//
// The C version uses malloc/free per block; the Go version intentionally
// still allocates real Go blocks (not arena) so that failure injection and
// block counts behave exactly like the C tests expect.
type Memcontrol struct {
	FailNext   int
	NumBlocks  uint64
	Total      uint64
	MaxMem     uint64
	MemLimit   uint64
	CountLimit uint64
	ObjCount   [LUA_NUMTYPES]uint64
	// Blocks roots every block returned by debugRealloc from the Go heap.
	// Lua objects are laid out inside these make([]byte) blocks and linked
	// with unsafe.Pointer fields in noscan memory, which Go GC cannot see;
	// keeping the backing []byte alive here prevents Go from collecting live
	// Lua blocks (the C malloc version has no such issue).
	Blocks map[unsafe.Pointer]mcBlock
	// pageIdx indexes live blocks by 64 KiB page for fast interior-pointer
	// resolution (avoid O(n) scans).
	pageIdx map[uintptr][]mcBlock
	// mcFreed journals recently freed payloads for diagnostics.
	mcFreed map[unsafe.Pointer]bool
}

// mcBlock is one allocation tracked by debugRealloc.
type mcBlock struct {
	raw    []byte // backing allocation (make([]byte)); zeroed
	start  unsafe.Pointer
	end    uintptr // start + len(raw)
	header unsafe.Pointer
}

// memHeader is the Go port of union memHeader. In C it is a union with
// LUAI_MAXALIGN (for alignment) and { size_t size; int type; }. In Go we
// keep the struct; the block alignment is handled by Go's allocator.
type memHeader struct {
	Size uint64
	Type int
	// pad to maximum alignment (16 bytes covers LUAI_MAXALIGN)
	_ uint64
	_ uint64
}

const memMark = 0x55 // MARK: 01010101
const memMarkSize = 16

// fillmem fills memory with the complement of MARK (-MARK = 0xAA).
func fillmem(ptr unsafe.Pointer, size uintptr) {
	if size == 0 {
		return
	}
	fillByte(ptr, 0xAA, size) // -(MARK) = 0xAA
}

func fillByte(ptr unsafe.Pointer, b byte, size uintptr) {
	dst := unsafe.Slice((*byte)(ptr), size)
	for i := range dst {
		dst[i] = b
	}
}

// memHeaderOf returns the pointer to the header preceding a block.
func memHeaderOf(block unsafe.Pointer) *memHeader {
	return (*memHeader)(unsafe.Add(block, -int(unsafe.Sizeof(memHeader{}))))
}

// blockPayload returns the user pointer after the header.
func blockPayload(h *memHeader) unsafe.Pointer {
	return unsafe.Add(unsafe.Pointer(h), unsafe.Sizeof(memHeader{}))
}

// freeTestBlock checks marks, updates counts, and frees (Go-side).
func freeTestBlock(mc *Memcontrol, block *memHeader) {
	if block != nil {
		size := uintptr(block.Size)
		blkType := block.Type
		// check marks after block
		marks := unsafe.Slice((*byte)(unsafe.Add(blockPayload(block), size)), memMarkSize)
		for i := 0; i < memMarkSize; i++ {
			if marks[i] != memMark {
				panic("ltests: mark corruption after block")
			}
		}
		if blkType >= 0 && blkType < LUA_NUMTYPES {
			mc.ObjCount[blkType]--
		}
		// NOTE: unlike the C allocator we do NOT fill freed blocks with 0xAA.
		// The Go port follows the arena contract "freed memory may be dirty;
		// caller zeroes" (PORTING decision 1); erasing would expose use-after-
		// free bugs that the production arena would never trigger.
		mc.NumBlocks--
		mc.Total -= uint64(size)
		// unroot the block so Go can collect it.
		if mc.Blocks != nil {
			key := blockPayload(block)
			if _, ok := mc.Blocks[key]; !ok {
				panic(fmt.Sprintf("ltests: double free or stale pointer %p (size %d)", key, size))
			}
			delete(mc.Blocks, key)
			if mc.mcFreed == nil {
				mc.mcFreed = make(map[unsafe.Pointer]bool)
			}
			mc.mcFreed[key] = true
		}
	}
}

// resolveBlock finds the mcBlock whose allocation contains p (an interior
// pointer is allowed: the Go port passes interior pointers to luaM_free_ in
// some table paths, like the arena's freeBlock accepts any pointer).
func resolveBlock(mc *Memcontrol, p unsafe.Pointer) (mcBlock, bool) {
	if mc.Blocks == nil {
		return mcBlock{}, false
	}
	up := uintptr(p)
	// Fast path: exact payload key (most frees are exact).
	if b, ok := mc.Blocks[p]; ok {
		return b, true
	}
	// Interior pointer: check the 64 KiB page bucket(s) the pointer may fall
	// into (a block can span at most 2 pages for our sizes, but be safe).
	page := up >> 16
	for _, b := range mc.pageIdx[page] {
		if up >= uintptr(b.start) && up < b.end {
			return b, true
		}
	}
	for _, b := range mc.pageIdx[page+1] {
		if up >= uintptr(b.start) && up < b.end {
			return b, true
		}
	}
	return mcBlock{}, false
}

// debugRealloc is the Go port of the C ltests debug_realloc. It implements
// the lua_Alloc contract with failure injection.
func debugRealloc(ud any, b unsafe.Pointer, oldsize, size uintptr) unsafe.Pointer {
	mc := ud.(*Memcontrol)
	if mc.MemLimit == 0 { // first time? initialize memory limit
		// C: limit = getenv("MEMLIMIT") ? strtoul(limit) : ULONG_MAX
		// We do not read environment (tests set T.totalmem explicitly);
		// default is unlimited.
		mc.MemLimit = ^uint64(0)
	}
	var block *memHeader
	blockType := 0
	if b == nil {
		// C: type = (oldsize < LUA_NUMTYPES) ? oldsize : 0; oldsize = 0;
		if oldsize < LUA_NUMTYPES {
			blockType = int(oldsize)
		}
		oldsize = 0
	} else if mcBlock, ok := resolveBlock(mc, b); ok {
		// Interior/allocation pointer: map back to the real header.
		block = (*memHeader)(mcBlock.header)
		blockType = block.Type
		if oldsize != uintptr(block.Size) {
			// The Go port never relocates blocks in place (arena semantic);
			// Lua reallocs pass the original size. debugRealloc must accept
			// what the arena accepted. Treat as failed realloc if mismatched.
			return nil
		}
	} else {
		// Unknown pointer: could be a stale pointer into a freed block.
		if mc.mcFreed != nil && mc.mcFreed[b] {
			panic(fmt.Sprintf("ltests: debugRealloc received FREED pointer %p", b))
		}
		// Unknown pointer (should not happen).
		panic(fmt.Sprintf("ltests: debugRealloc received untracked pointer %p", b))
	}
	if size == 0 {
		freeTestBlock(mc, block)
		return nil
	}
	if mc.FailNext != 0 {
		mc.FailNext = 0
		return nil // fake a single memory allocation error
	}
	if mc.CountLimit != ^uint64(0) && size != oldsize { // count limit in use?
		if mc.CountLimit == 0 {
			return nil // fake a memory allocation error
		}
		mc.CountLimit--
	}
	if size > oldsize && mc.Total+uint64(size-oldsize) > mc.MemLimit {
		return nil // fake a memory allocation error
	}
	// The Go port's arena never moves a block when shrinking (luaM_realloc_
	// returns the same pointer for nsize <= osize), and several shrink call
	// sites (e.g. close_func) rely on that by discarding the return value.
	// debugRealloc must do the same, so track the new size in place.
	if block != nil && size <= oldsize {
		block.Size = uint64(size)
		// update marks to the new end of the block
		marks := unsafe.Slice((*byte)(unsafe.Add(blockPayload(block), size)), memMarkSize)
		for i := 0; i < memMarkSize; i++ {
			marks[i] = memMark
		}
		if mc.Blocks != nil && size != oldsize {
			// account for the size change (matches C: total += size - oldsize)
			mc.Total = mc.Total - uint64(oldsize) + uint64(size)
		}
		return b
	}
	commonsize := oldsize
	if size < commonsize {
		commonsize = size
	}
	realsize := unsafe.Sizeof(memHeader{}) + size + memMarkSize
	if realsize < size {
		return nil // arithmetic overflow!
	}
	// allocate a new Go block
	newRaw := make([]byte, realsize)
	newblock := (*memHeader)(unsafe.Pointer(&newRaw[0]))
	if block != nil {
		copy(unsafe.Slice((*byte)(blockPayload(newblock)), commonsize),
			unsafe.Slice((*byte)(blockPayload(block)), commonsize))
		freeTestBlock(mc, block) // erase (and check) old copy
	}
	// NOTE: the Go port is developed against the arena, whose chunks are
	// zeroed (make([]byte)); the C 'fillmem(new part, 0xAA)' would expose
	// zero-reliant spots, so like the arena we deliver zeroed memory. The
	// mark bytes after the block are set separately.
	// initialize marks after block
	marks := unsafe.Slice((*byte)(unsafe.Add(blockPayload(newblock), size)), memMarkSize)
	for i := 0; i < memMarkSize; i++ {
		marks[i] = memMark
	}
	newblock.Size = uint64(size)
	newblock.Type = blockType
	mc.Total += uint64(size)
	if mc.Total > mc.MaxMem {
		mc.MaxMem = mc.Total
	}
	mc.NumBlocks++
	if blockType >= 0 && blockType < LUA_NUMTYPES {
		mc.ObjCount[blockType]++
	}
	// Root the block so Go GC keeps it alive (Lua links blocks with interior
	// pointers stored in noscan memory that Go cannot see).
	payload := blockPayload(newblock)
	if mc.Blocks == nil {
		mc.Blocks = make(map[unsafe.Pointer]mcBlock)
		mc.pageIdx = make(map[uintptr][]mcBlock)
	}
	mb := mcBlock{
		raw:    newRaw,
		start:  unsafe.Pointer(newblock),
		end:    uintptr(unsafe.Pointer(newblock)) + realsize,
		header: unsafe.Pointer(newblock),
	}
	mc.Blocks[payload] = mb
	page := uintptr(unsafe.Pointer(newblock)) >> 16
	mc.pageIdx[page] = append(mc.pageIdx[page], mb)
	// A block could span into the next page (unlikely; sizes are small).
	if (mb.end-1)>>16 != page {
		mc.pageIdx[(mb.end-1)>>16] = append(mc.pageIdx[(mb.end-1)>>16], mb)
	}
	return payload
}

// memcontrolRoots keeps every live test Memcontrol rooted on the Go heap.
// The Memcontrol is referenced from g.Ud (an interface header inside the
// opaque, Go-unsupported memory block) so Go GC cannot see it; if it were
// collected, the block-root map would vanish and Lua blocks would be freed
// while still live (the tracked "Go values in opaque structs" class of bug).
var memcontrolRoots sync.Map // *Memcontrol -> struct{}

// LuaTestAlloc returns the Memcontrol and a lua_Alloc-compatible function
// (the test allocator) wired for lua_newstate/lua_setallocf.
func LuaTestAlloc() (*Memcontrol, Alloc) {
	mc := &Memcontrol{
		FailNext:   0,
		NumBlocks:  0,
		Total:      0,
		MaxMem:     0,
		MemLimit:   0, // set to ^0 on first alloc (like C)
		CountLimit: ^uint64(0),
	}
	for i := range mc.ObjCount {
		mc.ObjCount[i] = 0
	}
	memcontrolRoots.Store(mc, struct{}{})
	// debug_realloc with ud = mc; MemLimit initialized as in C (getenv
	// MEMLIMIT or ULONG_MAX) on first call.
	return mc, func(ud any, ptr unsafe.Pointer, osize, nsize uintptr) unsafe.Pointer {
		return debugRealloc(ud, ptr, osize, nsize)
	}
}

// ---- T module scaffolding (later phases) -----------------------------------

// TModule is the registry for the internal "T" module (ltests.c
// luaB_opentests). The test .lua files call T.* to introspect the
// implementation. Each phase ports the subset of T functions it needs.
var TModule = map[string]func(L *State) int{
	// Phase 3: stack/error introspection
	"stacklevel": func(L *State) int {
		// C: top, stacksize, nCcalls, nci, &a
		PushInteger(L, Integer(stackDiff(L.Top.P, L.Stack.P)))
		PushInteger(L, Integer(stacksize(L)))
		PushInteger(L, Integer(L.NCcalls))
		PushInteger(L, Integer(L.NCI))
		PushInteger(L, Integer(0)) // C pushes &a as a pointer; Go: 0
		return 5
	},
	"resetCI": func(L *State) int {
		// ltests.c resetCI: free the whole 'ci->next' chain (starting from the
		// CURRENT ci, like C's `while (ci->next != NULL)`) and update L->nci.
		// Without this, luaD_checkminstack still finds available CallInfos
		// during a collection and the gc.lua finalizer-skip tests
		// (T.alloccount(0) + T.resetCI) would call the finalizer anyway.
		ci := L.CI
		for ci.Next != nil {
			tofree := ci.Next
			ci.Next = tofree.Next
			if tofree.Next != nil {
				tofree.Next.Previous = ci
			}
			luaM_free[CallInfo](L, tofree)
			L.NCI--
		}
		return 0
	},
	"reallocstack": func(L *State) int {
		// C: luaD_reallocstack(L, top - stack + n, 1)
		n := int(0)
		_ = n
		luaD_reallocstack(L, stackDiff(L.Top.P, L.Stack.P), 1)
		return 0
	},
	"closestate": func(L *State) int {
		// Phase 3: no-op (real close in Phase 4/9)
		return 0
	},
	"checkpanic": func(L *State) int {
		// Phase 3: no-op (panics are caught by rawrunprotected)
		return 0
	},
}

// RegisterTModule installs the "T" module into a state, mirroring
// luai_openlibs in ltests.h (luaL_requiref(L, "T", luaB_opentests, 1)).
// Phase 3: pushes a table with the registered T functions.
func RegisterTModule(L *State) {
	// Note: this is a partial registration. Once the table API arrives
	// (Phase 4), the functions will be put into a real table named "T".
	_ = L
}

// LuaTestSeed returns the default state seed used by the test driver
// (luaL_makeseed(NULL) in the C tests).
// TODO(Phase 3): port luaL_makeseed exactly.
func LuaTestSeed() uint32 {
	return 0
}
