// LuaPort: resources/lua-5.5.1/src/lmem.c
//
// 1:1 port of the Lua 5.5.1 memory manager.
//
// The C code calls the state's allocation function (g->frealloc) for every
// allocation. In the Go port, G(L).Frealloc is the active allocator; by
// default it is the arena (ArenaAlloc), and the ltests build installs the
// Memcontrol debug allocator via lua_setallocf.
//
// This port follows lmem.c structurally (including GCdebt accounting and
// the emergency-collection tryagain path); luaC_fullgc is stubbed until
// Phase 4 and luaD_throw until Phase 3.
//
// See PORTING.md for the porting plan and conventions.

package lua

import "unsafe"

// MINSIZEARRAY is the minimum size for arrays during parsing.
const MINSIZEARRAY = 4

// callfrealloc calls the state's allocation function.
func callfrealloc(g *global_State, block unsafe.Pointer, os, ns uintptr) unsafe.Pointer {
	return g.Frealloc(g.Ud, block, os, ns)
}

// cantryagain: whether an allocation failure may retry after an emergency GC.
func cantryagain(g *global_State) bool {
	return completestate(g) && g.Gcstopem == 0
}

// firsttry performs the first allocation attempt.
func firsttry(g *global_State, block unsafe.Pointer, os, ns uintptr) unsafe.Pointer {
	return callfrealloc(g, block, os, ns)
}

// luaM_growaux_ grows an auxiliary array (doubling, clamped to limit).
func luaM_growaux_(L *State, block unsafe.Pointer, nelems int, psize *int,
	size_elems uint, limit int, what string) unsafe.Pointer {
	var newblock unsafe.Pointer
	size := *psize
	if nelems+1 <= size { // does one extra element still fit?
		return block // nothing to be done
	}
	if size >= limit/2 { // cannot double it?
		if size >= limit { // cannot grow even a little?
			luaG_runerror(L, "too many %s (limit is %d)", what, limit)
		}
		size = limit // still have at least one free place
	} else {
		size *= 2
		if size < MINSIZEARRAY {
			size = MINSIZEARRAY // minimum size
		}
	}
	lua_assert(nelems+1 <= size && size <= limit)
	// 'limit' ensures that multiplication will not overflow
	newblock = luaM_saferealloc_(L, block, uintptr(*psize)*uintptr(size_elems),
		uintptr(size)*uintptr(size_elems))
	*psize = size // update only when everything else is OK
	return newblock
}

// luaM_shrinkvector_ shrinks an array to final_n elements.
func luaM_shrinkvector_(L *State, block unsafe.Pointer, size *int,
	final_n int, size_elem uint) unsafe.Pointer {
	var newblock unsafe.Pointer
	oldsize := uintptr(*size) * uintptr(size_elem)
	newsize := uintptr(final_n) * uintptr(size_elem)
	lua_assert(newsize <= oldsize)
	newblock = luaM_saferealloc_(L, block, oldsize, newsize)
	*size = final_n
	return newblock
}

// luaM_toobig raises a "block too big" error.
func luaM_toobig(L *State) {
	luaG_runerror(L, "memory allocation error: block too big")
}

// luaM_free_ frees memory.
func luaM_free_(L *State, block unsafe.Pointer, osize uintptr) {
	g := G(L)
	lua_assert((osize == 0) == (block == nil))
	callfrealloc(g, block, osize, 0)
	g.GCdebt += l_mem(osize)
}

// tryagain: on allocation failure, run an emergency collection and retry.
func tryagain(L *State, block unsafe.Pointer, osize, nsize uintptr) unsafe.Pointer {
	g := G(L)
	if cantryagain(g) {
		luaC_fullgc(L, true) // try to free some memory...
		return callfrealloc(g, block, osize, nsize) // try again
	}
	return nil // cannot run an emergency collection
}

// luaM_realloc_ is the generic allocation routine.
func luaM_realloc_(L *State, block unsafe.Pointer, osize, nsize uintptr) unsafe.Pointer {
	var newblock unsafe.Pointer
	g := G(L)
	lua_assert((osize == 0) == (block == nil))
	newblock = firsttry(g, block, osize, nsize)
	if newblock == nil && nsize > 0 {
		newblock = tryagain(L, block, osize, nsize)
		if newblock == nil { // still no memory?
			return nil // do not update 'GCdebt'
		}
	}
	lua_assert((nsize == 0) == (newblock == nil))
	g.GCdebt -= l_mem(nsize) - l_mem(osize)
	return newblock
}

// luaM_saferealloc_ is luaM_realloc_ that raises on allocation failure.
func luaM_saferealloc_(L *State, block unsafe.Pointer, osize, nsize uintptr) unsafe.Pointer {
	newblock := luaM_realloc_(L, block, osize, nsize)
	if newblock == nil && nsize > 0 { // allocation failed?
		luaM_error(L)
	}
	return newblock
}

// luaM_malloc_ allocates a new block of 'size' bytes, tagged with 'tag'.
func luaM_malloc_(L *State, size uintptr, tag int) unsafe.Pointer {
	if size == 0 {
		return nil // that's all
	}
	g := G(L)
	newblock := firsttry(g, nil, uintptr(tag), size)
	if newblock == nil {
		newblock = tryagain(L, nil, uintptr(tag), size)
		if newblock == nil {
			luaM_error(L)
		}
	}
	g.GCdebt -= l_mem(size)
	return newblock
}
