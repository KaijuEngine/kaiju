// LuaPort: resources/lua-5.5.1/src/lmem.h (macro helpers)
//
// Go counterparts of the luaM_* allocation macros. C uses macros because
// they need the type of the pointer; Go uses generics or unsafe.Pointer.
// These are used by every file that allocates arrays/objects.
//
// See PORTING.md for the porting plan and conventions.

package lua

import "unsafe"

// luaM_new allocates a single object of type T.
func luaM_new[T any](L *State) *T {
	return (*T)(luaM_malloc_(L, unsafe.Sizeof(*(*T)(nil)), 0))
}

// luaM_newvector allocates an array of n elements of type T.
func luaM_newvector[T any](L *State, n int) *T {
	return (*T)(luaM_malloc_(L, uintptr(n)*unsafe.Sizeof(*(*T)(nil)), 0))
}

// luaM_newvectorchecked allocates and checks size (luaM_checksize).
func luaM_newvectorchecked[T any](L *State, n int) *T {
	luaM_checksize(L, n, int(unsafe.Sizeof(*(*T)(nil))))
	return luaM_newvector[T](L, n)
}

// luaM_checksize throws 'block too big' when n*sizeof(T) overflows.
func luaM_checksize(L *State, n int, elemSize int) {
	if uint64(n)*uint64(elemSize) > MAX_SIZET/uint64(elemSize) {
		luaM_toobig(L)
	}
}

// luaM_newobject allocates a raw block with a tag (tag == 0 usually).
func luaM_newobject(L *State, tag int, s uintptr) unsafe.Pointer {
	return luaM_malloc_(L, s, tag)
}

// luaM_newblock allocates a byte block.
func luaM_newblock(L *State, size uintptr) unsafe.Pointer {
	return luaM_malloc_(L, size, 0)
}

// luaM_reallocvector reallocates an array of T.
func luaM_reallocvector[T any](L *State, v *T, oldn, n int) *T {
	return (*T)(luaM_realloc_(L, unsafe.Pointer(v),
		uintptr(oldn)*unsafe.Sizeof(*(*T)(nil)),
		uintptr(n)*unsafe.Sizeof(*(*T)(nil))))
}

// luaM_freearray frees an array of n elements of type T.
func luaM_freearray[T any](L *State, v *T, n int) {
	luaM_free_(L, unsafe.Pointer(v), uintptr(n)*unsafe.Sizeof(*(*T)(nil)))
}

// luaM_free frees a single object of type T.
func luaM_free[T any](L *State, v *T) {
	luaM_free_(L, unsafe.Pointer(v), unsafe.Sizeof(*(*T)(nil)))
}

// luaM_freemem frees a raw memory block of size s.
func luaM_freemem(L *State, v unsafe.Pointer, s uintptr) {
	luaM_free_(L, v, s)
}

// luaM_reallocvchar reallocates a char buffer.
func luaM_reallocvchar(L *State, b unsafe.Pointer, on, n int) unsafe.Pointer {
	return luaM_saferealloc_(L, b, uintptr(on), uintptr(n))
}

// luaM_reallocvslice reallocates a slice of elements as a raw block,
// preserving the common prefix (like C realloc).
func luaM_reallocvslice[T any](L *State, v []T, oldn, n int) []T {
	if n == 0 {
		if v != nil {
			luaM_free_(L, unsafe.Pointer(&v[0]), uintptr(oldn)*unsafe.Sizeof(*(*T)(nil)))
		}
		return nil
	}
	raw := luaM_realloc_(L, nil, 0, uintptr(n)*unsafe.Sizeof(*(*T)(nil)))
	if raw == nil {
		// C's luaM_reallocvector returns NULL on failure; callers (e.g.
		// luaS_resize) check for NULL and leave the table unchanged. Do not
		// panic here: the allocation failure is an ordinary Lua error, not a
		// Go runtime panic (a nil *T with nonzero len is invalid).
		return nil
	}
	out := unsafe.Slice((*T)(raw), n)
	if v != nil {
		tomin := oldn
		if n < tomin {
			tomin = n
		}
		if tomin > 0 {
			copy(out[:tomin], v[:tomin])
		}
		luaM_free_(L, unsafe.Pointer(&v[0]), uintptr(oldn)*unsafe.Sizeof(*(*T)(nil)))
	}
	return out
}

// luaM_newvslice creates a slice of n elements of type T.
func luaM_newvslice[T any](L *State, n int) []T {
	if n == 0 {
		return nil
	}
	return unsafe.Slice((*T)(luaM_malloc_(L, uintptr(n)*unsafe.Sizeof(*(*T)(nil)), 0)), n)
}

// luaM_freeslice frees a slice of n elements of T.
func luaM_freeslice[T any](L *State, v []T, n int) {
	if len(v) > 0 {
		luaM_free_(L, unsafe.Pointer(&v[0]), uintptr(n)*unsafe.Sizeof(*(*T)(nil)))
	}
}

// luaM_growvector grows vector v of type T (macro).
func luaM_growvector[T any](L *State, v *T, nelems int, size *int,
	limit int, what string) *T {
	return (*T)(luaM_growaux_(L, unsafe.Pointer(v), nelems, size,
		uint(unsafe.Sizeof(*(*T)(nil))), limit, what))
}

// luaM_shrinkvector shrinks vector v of type T (macro).
func luaM_shrinkvector[T any](L *State, v *T, size *int, fs int) *T {
	return (*T)(luaM_shrinkvector_(L, unsafe.Pointer(v), size, fs,
		uint(unsafe.Sizeof(*(*T)(nil)))))
}

// luaM_limitN computes min(n, MAX_SIZET/sizeof(t)).
func luaM_limitN(n int, t any) int {
	elem := unsafe.Sizeof(t)
	if uintptr(n) <= ^uintptr(0)/elem {
		return n
	}
	return int(^uintptr(0) / elem)
}
