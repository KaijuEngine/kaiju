//go:build luatest

// Phase 4 tests: core objects + Lua GC (strings, tables, GC machinery).
//
// These are Go-side stress/structure tests; the official .lua suites
// (gc.lua, gengc.lua, strings.lua, etc.) join in Phase 7 once the VM
// exists and can drive them.

package lua

import (
	"testing"
)

// TestPhase4StringIntern verifies short-string interning, equality, hashing.
func TestPhase4StringIntern(t *testing.T) {
	L := NewStateWithArena(9)
	defer lua_close(L)

	s1 := luaS_newlstr(L, bytePtr("hello"), 5)
	s2 := luaS_newlstr(L, bytePtr("hello"), 5)
	s3 := luaS_newlstr(L, bytePtr("hello!"), 6)

	if s1 != s2 {
		t.Fatal("equal short strings should be interned (identical pointer)")
	}
	if s1 == s3 {
		t.Fatal("different strings should not be interned together")
	}
	if !strisshr(s1) {
		t.Fatal("hello should be a short string")
	}
	if !strisshr(s3) {
		t.Fatal("hello! should be short too")
	}
	if !luaS_eqstr(s1, s2) {
		t.Fatal("luaS_eqstr should be true for equal strings")
	}
	if luaS_eqstr(s1, s3) {
		t.Fatal("luaS_eqstr should be false for different strings")
	}
	// content check
	if goBytes(getstr(s1), 5) != "hello" {
		t.Fatal("bad string content")
	}
}

// TestPhase4LongStrings verifies long string creation and hashing.
func TestPhase4LongStrings(t *testing.T) {
	L := NewStateWithArena(9)
	defer lua_close(L)

	long := make([]byte, 400)
	for i := range long {
		long[i] = byte('a' + i%26)
	}
	ls := luaS_newlstr(L, &long[0], uint64(len(long)))
	if strisshr(ls) {
		t.Fatal("400 chars should be a long string")
	}
	if int(ls.U.Lnglen) != len(long) {
		t.Fatalf("lnglen=%d want %d", ls.U.Lnglen, len(long))
	}
	if ls.Shrlen != LSTRREG {
		t.Fatalf("shrlen=%d want LSTRREG", ls.Shrlen)
	}
	// hash memoizes on first call
	h1 := luaS_hashlongstr(ls)
	h2 := luaS_hashlongstr(ls)
	if h1 != h2 {
		t.Fatal("hash should be memoized")
	}
	if ls.Extra == 0 {
		t.Fatal("long string should mark hash as computed")
	}
}

// TestPhase4StringHashStable verifies hash function byte-exactness.
func TestPhase4StringHashStable(t *testing.T) {
	L := NewStateWithArena(9)
	defer lua_close(L)
	g := G(L)
	seed := g.Seed

	b := bytePtr("abc")
	h := luaS_hash(b, 3, seed)
	// Recompute independently (same formula as C luaS_hash)
	h2 := seed ^ 3
	for l := uint64(3); l > 0; l-- {
		h2 ^= (h2 << 5) + (h2 >> 2) + uint32(byteAt(b, int(l-1)))
	}
	if h != h2 {
		t.Fatalf("hash mismatch: %x vs %x", h, h2)
	}
}

// TestPhase4TableBasic verifies table creation, get, set, resize.
func TestPhase4TableBasic(t *testing.T) {
	L := NewStateWithArena(9)
	defer lua_close(L)

	tb := luaH_new(L)
	if tb == nil {
		t.Fatal("luaH_new returned nil")
	}
	if tb.Asize != 0 || !isdummy(tb) {
		t.Fatal("new table should have no array/hash")
	}

	// integer keys
	var key, val, res TValue
	setivalue(&key, 10)
	setivalue(&val, 42)
	luaH_set(L, tb, &key, &val)
	if luaH_getint(tb, 10, &res) != lu_byte(LUA_VNUMINT) {
		t.Fatal("getint should find key 10")
	}
	if ivalue(&res) != 42 {
		t.Fatalf("value=%d want 42", ivalue(&res))
	}
	// absent (returns VABSTKEY tag; use tagisempty to test)
	got := luaH_getint(tb, 11, &res)
	if !tagisempty(got) {
		t.Fatal("getint(11) should be empty/absent")
	}
}

// TestPhase4TableStringKeys verifies short-string key lookup.
func TestPhase4TableStringKeys(t *testing.T) {
	L := NewStateWithArena(9)
	defer lua_close(L)

	tb := luaH_new(L)
	key := luaS_newliteral(L, "name")
	var tk, val, res TValue
	setsvalue(nil, &tk, key)
	setivalue(&val, 7)
	luaH_set(L, tb, &tk, &val)

	if luaH_getshortstr(tb, key, &res) != lu_byte(LUA_VNUMINT) {
		t.Fatal("getshortstr should find name")
	}
	if ivalue(&res) != 7 {
		t.Fatalf("name=%d want 7", ivalue(&res))
	}
}

// TestPhase4TableResize verifies rehash moves keys between parts.
func TestPhase4TableResize(t *testing.T) {
	L := NewStateWithArena(9)
	defer lua_close(L)

	tb := luaH_new(L)
	// Insert 1000 sequential integer keys, forcing array/hash resizes.
	for i := 1; i <= 1000; i++ {
		var k, v TValue
		setivalue(&k, Integer(i))
		setivalue(&v, Integer(i * 2))
		luaH_set(L, tb, &k, &v)
	}
	if tb.Asize == 0 {
		t.Fatal("array part should be present after sequential inserts")
	}
	var res TValue
	if luaH_getint(tb, 999, &res) != lu_byte(LUA_VNUMINT) {
		t.Fatal("key 999 should exist")
	}
	if ivalue(&res) != 1998 {
		t.Fatalf("value=%d want 1998", ivalue(&res))
	}
	got5001 := luaH_getint(tb, 5001, &res)
	if !tagisempty(got5001) {
		t.Fatal("key 5001 should be absent")
	}
}

// TestPhase4TableGetn verifies #t length semantics.
func TestPhase4TableGetn(t *testing.T) {
	L := NewStateWithArena(9)
	defer lua_close(L)

	tb := luaH_new(L)
	for i := int64(1); i <= 10; i++ {
		var k, v TValue
		setivalue(&k, Integer(i))
		setivalue(&v, Integer(i))
		luaH_set(L, tb, &k, &v)
	}
	n := luaH_getn(L, tb)
	if n != 10 {
		t.Fatalf("getn=%d want 10", n)
	}
}

// TestPhase4TableNext verifies table traversal order semantics.
func TestPhase4TableNext(t *testing.T) {
	L := NewStateWithArena(9)
	defer lua_close(L)

	tb := luaH_new(L)
	var k, v TValue
	setivalue(&k, 1)
	setivalue(&v, 10)
	luaH_set(L, tb, &k, &v)
	setivalue(&k, 2)
	setivalue(&v, 20)
	luaH_set(L, tb, &k, &v)

	// key needs a following slot for the value (luaH_next writes key+1).
	slots := make([]StackValue, 2)
	key := &slots[0]
	setnilvalue(s2v(key))
	count := 0
	for luaH_next(L, tb, key) != 0 {
		count++
	}
	if count != 2 {
		t.Fatalf("next count=%d want 2", count)
	}
}

// TestPhase4GCAllocCollect verifies basic GC alloc + full collection.
func TestPhase4GCAllocCollect(t *testing.T) {
	L := NewStateWithArena(9)
	defer lua_close(L)
	g := G(L)

	// Create many short strings to force growth.
	for i := 0; i < 100; i++ {
		name := string(rune('a' + i%26))
		_ = luaS_newliteral(L, name)
	}
	// Full GC should not crash and should leave main thread alive.
	luaC_fullgc(L, false)
	if g.Allgc == nil {
		t.Fatal("allgc should not be empty after full GC")
	}
}

// TestPhase4GCFinalizerOnce verifies a userdata with __gc is moved to finobj.
func TestPhase4GCFinalizerOnce(t *testing.T) {
	L := NewStateWithArena(9)
	defer lua_close(L)

	// Create userdata with 0 uv and a metatable with __gc.
	u := luaS_newudata(L, 8, 0)
	mt := luaH_new(L)
	gcKey := luaS_newliteral(L, "__gc")
	var tk, tv TValue
	setsvalue(nil, &tk, gcKey)
	setbtvalue(&tv) // __gc = true (any non-nil value makes the method present)
	luaH_set(L, mt, &tk, &tv)
	u.Metatable = mt
	luaC_checkfinalizer(L, &u.GCObject, mt)
	// After registration it should be in finobj.
	g := G(L)
	found := false
	for o := g.Finobj; o != nil; o = o.Next {
		if o == &u.GCObject {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("userdata should be in finobj after checkfinalizer")
	}
	// Undo finalization so close_state doesn't try to run the (non-VM) finalizer;
	// Phase 7 tests exercise the actual __gc call.
	g2 := G(L)
	var p **GCObject
	for p = &g2.Finobj; *p != &u.GCObject; p = &(*p).Next {
	}
	*p = u.GCObject.Next
	u.GCObject.Next = g2.Allgc
	g2.Allgc = &u.GCObject
	u.GCObject.Marked &^= 1 << FINALIZEDBIT
}

func bytePtr(s string) *byte {
	return bytePtrFromString(s)
}
