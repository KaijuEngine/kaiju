// LuaPort: resources/lua-5.5.1/src/lstring.c
//
// 1:1 port of the Lua 5.5.1 string table: string interning, short/long
// strings, the string cache, string hashing, and userdata creation.
//
// See PORTING.md for the porting plan and conventions.

package lua

import (
	"unsafe"
)

const MEMERRMSG = "not enough memory"

const LUAI_MAXSHORTLEN = 40

// MINSTRTABSIZE is the initial size for the string table (must be power of 2).
const MINSTRTABSIZE = 128

// MAXSTRTB is the max size for the string table.
var maxstrtb = luaM_limitN(int(^uint(0)>>1), uintptr(unsafe.Sizeof((*TString)(nil))))

// sizestrshr computes the size of a short string object.
// We allocate at least sizeof(TString) so the whole struct is addressable
// (checkptr verifies conversions to *TString); C's exact-size optimization
// is not ABI-relevant here.
func sizestrshr(l int) uint64 {
	min := uint64(unsafe.Offsetof(TString{}.Contents)) + uint64(l+1)
	if min < uint64(unsafe.Sizeof(TString{})) {
		return uint64(unsafe.Sizeof(TString{}))
	}
	return min
}

// isreserved tests whether a string is a reserved word (lexer).
func isreserved(s *TString) bool { return strisshr(s) && s.Extra > 0 }

func eqshrstr(a, b *TString) bool {
	lua_assert(int(a.GCObject.TT) == LUA_VSHRSTR)
	return a == b
}

// luaS_eqstr tests generic string equality (contents).
func luaS_eqstr(a, b *TString) bool {
	len1, len2 := uint64(0), uint64(0)
	s1 := getlstr(a, &len1)
	s2 := getlstr(b, &len2)
	if len1 != len2 {
		return false
	}
	return memeq(s1, s2, int(len1))
}

// luaS_hash hashes a byte string with the state seed.
func luaS_hash(str *byte, l uint64, seed uint32) uint32 {
	h := seed ^ uint32(l)
	for ; l > 0; l-- {
		b := byteFromAt(str, int(l-1))
		h ^= (h << 5) + (h >> 2) + uint32(b)
	}
	return h
}

// luaS_hashlongstr hashes a long string, memoizing the result.
func luaS_hashlongstr(ts *TString) uint32 {
	lua_assert(ts.TT == lu_byte(LUA_VLNGSTR))
	if ts.Extra == 0 { // no hash?
		len := ts.U.Lnglen
		ts.Hash = luaS_hash(ts.Contents, len, ts.Hash)
		ts.Extra = 1 // now it has its hash
	}
	return ts.Hash
}

// tablerehash rehashes a string table to a new size.
func tablerehash(vect []*TString, osize, nsize int) {
	for i := osize; i < nsize; i++ { // clear new elements
		vect[i] = nil
	}
	for i := 0; i < osize; i++ { // rehash old part
		p := vect[i]
		vect[i] = nil
		for p != nil { // for each string in the list
			hnext := p.U.Hnext // save next
			h := lmod(p.Hash, uint32(nsize))
			p.U.Hnext = vect[h] // chain it into array
			vect[h] = p
			p = hnext
		}
	}
}

// luaS_resize resizes the string table.
func luaS_resize(L *State, nsize int) {
	tb := &G(L).Strt
	osize := tb.Size
	var newvect []*TString
	if nsize < osize { // shrinking table?
		tablerehash(tb.Hash, osize, nsize)
	}
	newvect = luaM_reallocvslice[*TString](L, tb.Hash, osize, nsize)
	if newvect == nil { // reallocation failed?
		if nsize < osize { // was it shrinking table?
			tablerehash(tb.Hash, nsize, osize) // restore
		}
		// leave table as it was
	} else {
		tb.Hash = newvect
		tb.Size = nsize
		if nsize > osize {
			tablerehash(newvect, osize, nsize)
		}
	}
}

// luaS_clearcache clears API string cache entries.
func luaS_clearcache(g *global_State) {
	for i := 0; i < STRCACHE_N; i++ {
		for j := 0; j < STRCACHE_M; j++ {
			if iswhite(&g.Strcache[i][j].GCObject) { // will entry be collected?
				g.Strcache[i][j] = g.Memerrmsg // replace it with something fixed
			}
		}
	}
}

// luaS_init initializes the string table and cache.
func luaS_init(L *State) {
	g := G(L)
	tb := &G(L).Strt
	tb.Hash = luaM_newvslice[*TString](L, MINSTRTABSIZE)
	tablerehash(tb.Hash, 0, MINSTRTABSIZE) // clear array
	tb.Size = MINSTRTABSIZE
	// pre-create memory-error message
	g.Memerrmsg = luaS_newliteral(L, MEMERRMSG)
	luaC_fix(L, &g.Memerrmsg.GCObject) // never collected
	for i := 0; i < STRCACHE_N; i++ {
		for j := 0; j < STRCACHE_M; j++ {
			g.Strcache[i][j] = g.Memerrmsg
		}
	}
}

// luaS_sizelngstr computes the size of a long string object.
func luaS_sizelngstr(len uint64, kind int) uint64 {
	switch kind {
	case LSTRREG:
		return uint64(unsafe.Offsetof(TString{}.FAlloc)) + len + 1
	case LSTRFIX:
		return uint64(unsafe.Offsetof(TString{}.FAlloc))
	default:
		lua_assert(kind == LSTRMEM)
		return uint64(unsafe.Sizeof(TString{}))
	}
}

// createstrobj creates a new string object (raw, content uninitialized).
func createstrobj(L *State, totalsize uint64, tag lu_byte, h uint32) *TString {
	o := luaC_newobj(L, tag, uintptr(totalsize))
	ts := gco2ts(o)
	ts.Hash = h
	ts.Extra = 0
	return ts
}

// luaS_createlngstrobj creates a new regular long string object.
func luaS_createlngstrobj(L *State, l uint64) *TString {
	totalsize := luaS_sizelngstr(l, LSTRREG)
	ts := createstrobj(L, totalsize, lu_byte(LUA_VLNGSTR), G(L).Seed)
	ts.U.Lnglen = l
	ts.Shrlen = LSTRREG // signals regular long string
	ts.Contents = (*byte)(unsafe.Add(unsafe.Pointer(ts), unsafe.Offsetof(TString{}.FAlloc)))
	setByteAt(ts.Contents, int(l), 0) // ending 0
	return ts
}

// luaS_remove removes a string from the hash table.
func luaS_remove(L *State, ts *TString) {
	tb := &G(L).Strt
	p := &tb.Hash[lmod(ts.Hash, uint32(tb.Size))]
	for *p != ts { // find previous element
		p = &(*p).U.Hnext
	}
	*p = (*p).U.Hnext // remove element from its list
	tb.Nuse--
}

// growstrtab grows the string table if needed.
func growstrtab(L *State, tb *stringtable) {
	if tb.Nuse == int(^uint(0)>>1) { // too many strings?
		luaC_fullgc(L, true)
		if tb.Nuse == int(^uint(0)>>1) {
			luaM_error(L) // cannot even create a message...
		}
	}
	if tb.Size <= maxstrtb/2 { // can grow string table?
		luaS_resize(L, tb.Size*2)
	}
}

// internshrstr interns a short string.
func internshrstr(L *State, str *byte, l uint64) *TString {
	var ts *TString
	g := G(L)
	tb := &g.Strt
	h := luaS_hash(str, l, g.Seed)
	list := &tb.Hash[lmod(h, uint32(tb.Size))]
	lua_assert(str != nil)
	for ts = *list; ts != nil; ts = ts.U.Hnext {
		if l == uint64(ts.Shrlen) && memeq(str, getshrstr(ts), int(l)) {
			// found!
			if isdead(g, &ts.GCObject) { // dead (but not collected yet)?
				changewhite(&ts.GCObject) // resurrect it
			}
			return ts
		}
	}
	// else must create a new string
	if tb.Nuse >= tb.Size { // need to grow string table?
		growstrtab(L, tb)
		list = &tb.Hash[lmod(h, uint32(tb.Size))]
	}
	ts = createstrobj(L, sizestrshr(int(l)), lu_byte(LUA_VSHRSTR), h)
	ts.Shrlen = ls_byte(l)
	setByteAt(getshrstr(ts), int(l), 0) // ending 0
	memcpy(getshrstr(ts), str, int(l))
	ts.U.Hnext = *list
	*list = ts
	tb.Nuse++
	return ts
}

// luaS_newlstr creates or interns a string with explicit length.
func luaS_newlstr(L *State, str *byte, l uint64) *TString {
	if l <= LUAI_MAXSHORTLEN {
		return internshrstr(L, str, l)
	}
	var ts *TString
	if l >= (uint64(^uint(0)>>1) - uint64(unsafe.Sizeof(TString{}))) {
		luaM_toobig(L)
	}
	ts = luaS_createlngstrobj(L, l)
	memcpy(getlngstr(ts), str, int(l))
	return ts
}

// luaS_new creates or reuses a zero-terminated string via the cache.
func luaS_new(L *State, str *byte) *TString {
	i := point2uint(str) % STRCACHE_N
	var j int
	p := G(L).Strcache[i]
	for j = 0; j < STRCACHE_M; j++ {
		if p[j] != nil && strequalC(str, getstr(p[j])) { // hit?
			return p[j]
		}
	}
	// normal route
	for j = STRCACHE_M - 1; j > 0; j-- {
		p[j] = p[j-1] // move out last element
	}
	// new element is first in the list
	p[0] = luaS_newlstr(L, str, cstrlen(str))
	return p[0]
}

// luaS_newliteral is the Go port of the macro luaS_newliteral(L,s):
// it always uses luaS_newlstr (no cache), matching the C macro.
func luaS_newliteral(L *State, s string) *TString {
	b := unsafe.SliceData([]byte(s))
	return luaS_newlstr(L, b, uint64(len(s)))
}

// luaS_newudata creates a new userdata.
func luaS_newudata(L *State, s uint64, nuvalue uint16) *Udata {
	var u *Udata
	if s > uint64(^uint(0)>>1)-udatamemoffset(int(nuvalue)) {
		luaM_toobig(L)
	}
	o := luaC_newobj(L, lu_byte(LUA_VUSERDATA), uintptr(sizeudata(int(nuvalue), s)))
	u = gco2u(o)
	u.Len = s
	u.Nuvalue = nuvalue
	u.Metatable = nil
	uvs := udataUValues(u)
	for i := range uvs {
		setnilvalue(&uvs[i].UV)
	}
	return u
}

// ---- External strings ------------------------------------------------------

// f_newext creates the header of an external long string (protected).
func f_newext(L *State, ne *NewExt) {
	size := luaS_sizelngstr(0, int(ne.Kind))
	ne.Ts = createstrobj(L, size, lu_byte(LUA_VLNGSTR), G(L).Seed)
}

// NewExt is the parameter struct for f_newext.
type NewExt struct {
	Kind ls_byte
	S    *byte
	Len  uint64
	Ts   *TString
}

// luaS_newextlstr creates an external long string.
func luaS_newextlstr(L *State, s *byte, len uint64, falloc Alloc, ud any) *TString {
	ne := &NewExt{}
	if falloc == nil {
		ne.Kind = LSTRFIX
		f_newext(L, ne) // just create header
	} else {
		ne.Kind = LSTRMEM
		if luaD_rawrunprotected(L, f_newext, ne) != LUA_OK { // mem error?
			falloc(ud, unsafe.Pointer(s), uintptr(len+1), 0) // free external string
			luaM_error(L)                                    // re-raise
		}
		ne.Ts.FAlloc = falloc
		ne.Ts.Ud = ud
	}
	// These Go references live in an arena header until the string is swept.
	goValueRoot(unsafe.Pointer(ne.Ts), struct {
		data     *byte
		free     Alloc
		userdata any
	}{s, falloc, ud})
	ne.Ts.Shrlen = ne.Kind
	ne.Ts.U.Lnglen = len
	ne.Ts.Contents = s
	return ne.Ts
}

// luaS_normstr normalizes an external string (internalize if short).
func luaS_normstr(L *State, ts *TString) *TString {
	len := ts.U.Lnglen
	if len > LUAI_MAXSHORTLEN {
		return ts
	}
	str := getlngstr(ts)
	return internshrstr(L, str, len)
}

// ---- Byte helpers ----------------------------------------------------------

func byteAt(p *byte, i int) byte {
	return *(*byte)(unsafe.Add(unsafe.Pointer(p), i))
}

func setByteAt(p *byte, i int, v byte) {
	*(*byte)(unsafe.Add(unsafe.Pointer(p), i)) = v
}

func byteFromAt(p *byte, i int) byte { return byteAt(p, i) }

func memcpy(dst, src *byte, n int) {
	if n > 0 {
		copy(unsafe.Slice(dst, n), unsafe.Slice(src, n))
	}
}

func memeq(a, b *byte, n int) bool {
	if n <= 0 {
		return true
	}
	return string(unsafe.Slice(a, n)) == string(unsafe.Slice(b, n))
}

func cstrlen(p *byte) uint64 {
	i := 0
	for byteAt(p, i) != 0 {
		i++
	}
	return uint64(i)
}

func strequalC(str *byte, ts *byte) bool {
	i := 0
	for {
		c1 := byteAt(str, i)
		c2 := byteAt(ts, i)
		if c1 != c2 {
			return false
		}
		if c1 == 0 {
			return true
		}
		i++
	}
}

func point2uint(p *byte) uint32 {
	return uint32(uintptr(unsafe.Pointer(p)))
}
