// LuaPort: resources/lua-5.5.1/src/ltable.h + ltable.c
//
// 1:1 port of the Lua 5.5.1 table implementation: array + hash parts,
// hash functions, get/set/next/resize/rehash, and the inverted array layout.
//
// The C layout: the array part is an inverted array of Values followed by
// an array of tags, with an unsigned hint in between. Go keeps the same
// semantics through accessor helpers on a raw block.
//
// See PORTING.md for the porting plan and conventions.

package lua

import (
	"reflect"
	"unsafe"
)

// ---- Constants -------------------------------------------------------------

const BITDUMMY = 1 << 6
const NOTBITDUMMY = ^BITDUMMY
const LIMFORLAST = 3 // log2 of real limit (8)

const (
	HOK        = 0
	HNOTFOUND  = 1
	HNOTATABLE = 2
	HFIRSTNODE = 3
)

// MAXABITS is the largest integer such that 2^MAXABITS fits in an unsigned int.
const MAXABITS = 30

// MAXASIZE is the maximum size of the array part.
const MAXASIZE = uint32((1 << MAXABITS) - 1)

// MAXHBITS is the largest integer such that 2^MAXHBITS fits in a signed int.
const MAXHBITS = MAXABITS - 1

// ---- Array part accessors (inverted array layout) ---------------------------
//
// Layout (C):  ... Value1 | Value0 | unsigned | 0|1|...tags
//                          ^ t.array
// Values indexed with negative indices, tags with non-negative.

func getArrTag(t *Table, k uint32) lu_byte {
	return *(*lu_byte)(unsafe.Add(unsafe.Pointer(t.Array), uintptr(4)+uintptr(k)))
}

func setArrTag(t *Table, k uint32, tag lu_byte) {
	*(*lu_byte)(unsafe.Add(unsafe.Pointer(t.Array), uintptr(4)+uintptr(k))) = tag
}

func getArrVal(t *Table, k uint32) *Value {
	return (*Value)(unsafe.Add(unsafe.Pointer(t.Array), -uintptr(1+k)*unsafe.Sizeof(Value{})))
}

func lenhint(t *Table) *uint32 {
	return (*uint32)(unsafe.Pointer(t.Array))
}

func arr2obj(h *Table, k uint32, val *TValue) {
	val.TT_ = getArrTag(h, k)
	val.Value = *getArrVal(h, k)
}

func obj2arr(h *Table, k uint32, val *TValue) {
	setArrTag(h, k, val.TT_)
	*getArrVal(h, k) = val.Value
}

func farr2val(h *Table, k uint32, tag lu_byte, res *TValue) {
	res.TT_ = tag
	res.Value = *getArrVal(h, k)
}

func fval2arr(h *Table, k uint32, tag *lu_byte, val *TValue) {
	*tag = val.TT_
	*getArrVal(h, k) = val.Value
}

// ---- Hash accessors (defined in lobject.go) --------------------------------

func invalidateTMcache(t *Table) { t.Flags &^= lu_byte(maskflags) }

func allocsizenode(t *Table) uint32 {
	if isdummy(t) {
		return 0
	}
	return sizenode(t)
}

func nodefromval(v *TValue) *Node { return (*Node)(unsafe.Pointer(v)) }

// nodeDiff returns the index difference between two nodes.
func nodeDiff(a, b *Node) int {
	return (int(uintptr(unsafe.Pointer(a))) - int(uintptr(unsafe.Pointer(b)))) / int(unsafe.Sizeof(Node{}))
}

// ---- Hash functions --------------------------------------------------------

func hashpow2(t *Table, n uint32) *Node { return gnode(t, int(lmod(n, sizenode(t)))) }

func hashmod(t *Table, n uint32) *Node {
	return gnode(t, int(n%((sizenode(t)-1)|1)))
}

func hashstr(t *Table, str *TString) *Node { return hashpow2(t, str.Hash) }
func hashboolean(t *Table, p uint32) *Node { return hashpow2(t, p) }
func hashpointer(t *Table, p unsafe.Pointer) *Node {
	return hashmod(t, uint32(uintptr(p)))
}

// dummynode is the shared hash part for tables with no hash part. It is a
// package-level (Go-heap) value with a stable address: table.Node slices are
// built on top of it and are never mutated while a table is dummy (inserts
// trigger a rehash first), so the Go GC never needs to see it through arena
// pointers. In C this is the static `dummynode_`.
var dummynode = Node{
	IVal: TValue{TT_: lu_byte(LUA_VEMPTY)},
	KeyTT: lu_byte(LUA_TDEADKEY),
}

// dummyNodeSlice returns a 1-element slice aliasing the shared dummynode.
// The slice header itself lives in the arena-resident Table.Node field; the
// backing array is the Go-heap dummynode (a real, stable Go object), so the
// arena-resident reference never dangles.
func dummyNodeSlice() []Node {
	return unsafe.Slice(&dummynode, 1)
}

// absentkey is the value returned for a key not found.
var absentkey = TValue{TT_: lu_byte(LUA_VABSTKEY)}

func hashint(t *Table, i Integer) *Node {
	ui := uint64(i)
	if ui <= uint64(^uint32(0)>>1) {
		return gnode(t, int(uint32(ui)%((sizenode(t)-1)|1)))
	}
	return hashmod(t, uint32(ui))
}

// l_hashfloat hashes a float.
func l_hashfloat(n Number) uint32 {
	var i int
	ni := Integer(0)
	n2 := frexp(float64(n), &i) * -float64(^uint32(0)>>1)
	if lua_numbertointeger(n2, &ni) == 0 {
		return 0
	}
	u := uint32(i) + uint32(ni)
	return u
}

func frexp(x float64, exp *int) float64 {
	// IEEE frexp
	if x == 0 || isNaNFloat(x) || isInf(x) {
		*exp = 0
		return x
	}
	abs := x
	if abs < 0 {
		abs = -abs
	}
	e := 0
	for abs >= 2 {
		abs /= 2
		e++
	}
	for abs < 1 {
		abs *= 2
		e--
	}
	*exp = e
	if x < 0 {
		return -abs
	}
	return abs
}

func isNaNFloat(x float64) bool { return x != x }
func isInf(x float64) bool      { return x > 1.7e308 || x < -1.7e308 }

func mainpositionTV(t *Table, key *TValue) *Node {
	switch ttypetag(key) {
	case LUA_VNUMINT:
		return hashint(t, ivalue(key))
	case LUA_VNUMFLT:
		return hashmod(t, l_hashfloat(fltvalue(key)))
	case LUA_VSHRSTR:
		return hashstr(t, tsvalue(key))
	case LUA_VLNGSTR:
		return hashpow2(t, luaS_hashlongstr(tsvalue(key)))
	case LUA_VFALSE:
		return hashboolean(t, 0)
	case LUA_VTRUE:
		return hashboolean(t, 1)
	case LUA_VLIGHTUSERDATA:
		return hashpointer(t, pvalue(key))
	case LUA_VLCF:
		return hashpointer(t, cfuncID(fvalue(key)))
	default:
		return hashpointer(t, unsafe.Pointer(gcvalue(key)))
	}
}

// cfuncID returns a stable identifier for a C function value.
func cfuncID(f CFunction) unsafe.Pointer {
	return unsafe.Pointer(reflect.ValueOf(f).Pointer())
}

func mainpositionfromnode(t *Table, nd *Node) *Node {
	var key TValue
	getnodekey(nil, &key, nd)
	return mainpositionTV(t, &key)
}

// luaH_mainposition is the LUA_DEBUG-only export used by the test library.
func luaH_mainposition(t *Table, key *TValue) *Node {
	return mainpositionTV(t, key)
}

// ---- Get functions ---------------------------------------------------------

func equalkey(k1 *TValue, n2 *Node, deadok int) bool {
	if rawtt(k1) != keytt(n2) {
		if keyisshrstr(n2) && ttislngstring(k1) {
			return luaS_eqstr(tsvalue(k1), keystrval(n2))
		} else if deadok != 0 && keytt(n2) == lu_byte(LUA_TDEADKEY) && iscollectable(k1) {
			return gcvalue(k1) == gcvalueraw(&n2.KeyVal)
		}
		return false
	}
	switch keytt(n2) {
	case lu_byte(LUA_VNIL), lu_byte(LUA_VFALSE), lu_byte(LUA_VTRUE):
		return true
	case lu_byte(LUA_VNUMINT):
		return ivalue(k1) == keyival(n2)
	case lu_byte(LUA_VNUMFLT):
		return fltvalue(k1) == fltvalueraw(&n2.KeyVal)
	case lu_byte(LUA_VLIGHTUSERDATA):
		return pvalue(k1) == pvalueraw(&n2.KeyVal)
	case lu_byte(LUA_VLCF):
		return cfuncID(fvalue(k1)) == cfuncID(fvalueraw(&n2.KeyVal))
	case lu_byte(ctb(LUA_VLNGSTR)):
		return luaS_eqstr(tsvalue(k1), keystrval(n2))
	default:
		return gcvalue(k1) == gcvalueraw(&n2.KeyVal)
	}
}

func getgeneric(t *Table, key *TValue, deadok int) *TValue {
	n := mainpositionTV(t, key)
	for {
		if equalkey(key, n, deadok) {
			return gval(n)
		}
		nx := gnext(n)
		if nx == 0 {
			return &absentkey
		}
		n = nodeAt(n, nx)
	}
}

// nodeAt returns the Node n indices after base.
func nodeAt(base *Node, n int) *Node {
	return (*Node)(unsafe.Add(unsafe.Pointer(base), uintptr(n)*unsafe.Sizeof(Node{})))
}

func checkrange(k Integer, limit uint32) uint32 {
	if uint64(k-1) < uint64(limit) {
		return uint32(k)
	}
	return 0
}

func arrayindex(k Integer) uint32  { return checkrange(k, MAXASIZE) }
func ikeyinarray(t *Table, k Integer) uint32 {
	return checkrange(k, t.Asize)
}

func keyinarray(t *Table, key *TValue) uint32 {
	if ttisinteger(key) {
		return ikeyinarray(t, ivalue(key))
	}
	return 0
}

// ---- findindex / next ------------------------------------------------------

func findindex(L *State, t *Table, key *TValue, asize uint32) uint32 {
	var i uint32
	if ttisnil(key) {
		return 0
	}
	i = keyinarray(t, key)
	if i != 0 {
		return i
	}
	n := getgeneric(t, key, 1)
	if isabstkey(n) {
		luaG_runerror(L, "invalid key to 'next'")
	}
	i = uint32(nodeDiff(nodefromval(n), &t.Node[0]))
	return (i + 1) + asize
}

func luaH_next(L *State, t *Table, key *StackValue) int {
	asize := t.Asize
	i := findindex(L, t, s2v(key), asize)
	for ; i < asize; i++ {
		tag := getArrTag(t, i)
		if !tagisempty(tag) {
			setivalue(s2v(key), Integer(i)+1)
			farr2val(t, i, tag, s2v(stackAdvance(key, 1)))
			return 1
		}
	}
	for i -= asize; i < sizenode(t); i++ {
		if !isempty(gval(gnode(t, int(i)))) {
			n := gnode(t, int(i))
			getnodekey(L, s2v(key), n)
			setobj2s(L, stackAdvance(key, 1), gval(n))
			return 1
		}
	}
	return 0
}

// ---- Hash allocation -------------------------------------------------------

func haslastfree(t *Table) bool { return t.Lsizenode >= LIMFORLAST }

func extraLastfree(t *Table) uintptr {
	if haslastfree(t) {
		return 8 // Limbox is pointer-sized
	}
	return 0
}

func sizehash(t *Table) uintptr {
	return uintptr(sizenode(t))*unsafe.Sizeof(Node{}) + extraLastfree(t)
}

func freehash(L *State, t *Table) {
	if !isdummy(t) {
		arr := unsafe.Add(unsafe.Pointer(&t.Node[0]), -extraLastfree(t))
		luaM_freemem(L, arr, sizehash(t))
	}
}

// ---- pset / set ----------------------------------------------------------------

func retpsetcode(t *Table, slot *TValue) int {
	if isabstkey(slot) {
		return HNOTFOUND
	}
	return nodeDiff(nodefromval(slot), &t.Node[0]) + HFIRSTNODE
}

func finishnodeset(t *Table, slot *TValue, val *TValue) int {
	if !ttisnil(slot) {
		setobj((*TValue)(unsafe.Pointer(slot)), val)
		return HOK
	}
	return retpsetcode(t, slot)
}

func rawfinishnodeset(slot *TValue, val *TValue) int {
	if isabstkey(slot) {
		return 0
	}
	setobj((*TValue)(unsafe.Pointer(slot)), val)
	return 1
}

func luaH_psetint(t *Table, key Integer, val *TValue) int {
	return finishnodeset(t, getintfromhash(t, key), val)
}

func psetint(t *Table, key Integer, val *TValue) int {
	return luaH_fastseti(t, key, val)
}

func luaH_psetshortstr(t *Table, key *TString, val *TValue) int {
	slot := luaH_Hgetshortstr(t, key)
	if !ttisnil(slot) {
		setobj((*TValue)(unsafe.Pointer(slot)), val)
		return HOK
	} else if checknoTM(t.Metatable, TM_NEWINDEX) {
		if ttisnil(val) {
			return HOK
		}
		if isabstkey(slot) && !(isblack(&t.GCObject) && iswhite(&key.GCObject)) {
			var tk TValue
			setsvalue(nil, &tk, key)
			if insertkey(t, &tk, val) != 0 {
				invalidateTMcache(t)
				return HOK
			}
		}
	}
	return retpsetcode(t, slot)
}

func luaH_psetstr(t *Table, key *TString, val *TValue) int {
	if strisshr(key) {
		return luaH_psetshortstr(t, key, val)
	}
	return finishnodeset(t, Hgetlongstr(t, key), val)
}

func luaH_pset(t *Table, key *TValue, val *TValue) int {
	switch ttypetag(key) {
	case LUA_VSHRSTR:
		return luaH_psetshortstr(t, tsvalue(key), val)
	case LUA_VNUMINT:
		return psetint(t, ivalue(key), val)
	case LUA_VNIL:
		return HNOTFOUND
	case LUA_VNUMFLT:
		var k Integer
		if luaV_flttointeger(fltvalue(key), &k, F2Ieq) != 0 {
			return psetint(t, k, val)
		}
		fallthrough
	default:
		return finishnodeset(t, getgeneric(t, key, 0), val)
	}
}

func luaH_finishset(L *State, t *Table, key *TValue, value *TValue, hres int) {
	lua_assert(hres != HOK)
	if hres == HNOTFOUND {
		var aux TValue
		actk := key
		if ttisnil(key) {
			luaG_runerror(L, "table index is nil")
		} else if ttisfloat(key) {
			f := fltvalue(key)
			var k Integer
			if luaV_flttointeger(f, &k, F2Ieq) != 0 {
				setivalue(&aux, k)
				actk = &aux
			} else if isNaN(f) {
				luaG_runerror(L, "table index is NaN")
			}
		} else if isextstr(key) {
			// If string is short, must internalize it to be used as table key
			ts := luaS_normstr(L, tsvalue(key))
			setsvalue2s(L, L.Top.P, ts)
			L.Top.P = stackAdvance(L.Top.P, 1)
			luaH_newkey(L, t, s2v(stackPrev(L.Top.P)), value)
			L.Top.P = stackPrev(L.Top.P)
			return
		}
		luaH_newkey(L, t, actk, value)
	} else if hres > 0 {
		setobj2t(L, gval(gnode(t, hres-HFIRSTNODE)), value)
	} else {
		hres = ^hres
		obj2arr(t, uint32(hres), value)
	}
}

func tsvalueOrNil(o *TValue) *TString {
	if ttisstring(o) {
		return tsvalue(o)
	}
	return nil
}

func luaH_set(L *State, t *Table, key *TValue, value *TValue) {
	hres := luaH_pset(t, key, value)
	if hres != HOK {
		luaH_finishset(L, t, key, value, hres)
		invalidateTMcache(t) // caller must invalidate after finishset
	}
}

func luaH_setint(L *State, t *Table, key Integer, value *TValue) {
	ik := ikeyinarray(t, key)
	if ik > 0 {
		obj2arr(t, ik-1, value)
	} else {
		ok := rawfinishnodeset(getintfromhash(t, key), value)
		if ok == 0 {
			var k TValue
			setivalue(&k, key)
			luaH_newkey(L, t, &k, value)
		}
	}
}

func luaH_fastseti(t *Table, key Integer, val *TValue) int {
	u := uint64(key) - 1
	if u < uint64(t.Asize) {
		tag := getArrTag(t, uint32(u))
		if checknoTM(t.Metatable, TM_NEWINDEX) || !tagisempty(tag) {
			fval2arr(t, uint32(u), (*lu_byte)(unsafe.Add(unsafe.Pointer(t.Array), uintptr(4)+uintptr(uint32(u)))), val)
			return HOK
		}
		return ^int(uint32(u))
	}
	return luaH_psetint(t, key, val)
}

func setobj2t(L *State, o1, o2 *TValue) { setobj(o1, o2) }

// ---- rehash / resize ------------------------------------------------------------

func Counters_reset(ct *Counters) {
	for i := 0; i <= MAXABITS; i++ {
		ct.Nums[i] = 0
	}
	ct.Na = 0
	ct.Deleted = 0
	ct.Total = 0
}

type Counters struct {
	Total   uint32
	Na      uint32
	Deleted int
	Nums    [MAXABITS + 1]uint32
}

func arrayXhash(na, nh uint32) bool { return uint64(na) <= uint64(nh)*3 }

func computesizes(ct *Counters) uint32 {
	var a, na, optimal uint32
	twotoi := uint32(1)
	for i := 0; twotoi > 0 && arrayXhash(twotoi, ct.Na); i++ {
		nums := ct.Nums[i]
		a += nums
		if nums > 0 && arrayXhash(twotoi, a) {
			optimal = twotoi
			na = a
		}
		if twotoi > 1<<30 {
			break
		}
		twotoi *= 2
	}
	ct.Na = na
	return optimal
}

func countint(key Integer, ct *Counters) {
	k := arrayindex(key)
	if k != 0 {
		ct.Nums[luaO_ceillog2(k)]++
		ct.Na++
	}
}

func arraykeyisempty(t *Table, key uint32) bool {
	return tagisempty(getArrTag(t, key-1))
}

func numusearray(t *Table, ct *Counters) {
	var ause uint32
	i := uint32(1)
	asize := t.Asize
	ttlg := uint32(1)
	for lg := 0; lg <= MAXABITS; lg++ {
		var lc uint32
		lim := ttlg
		if lim > asize {
			lim = asize
			if i > lim {
				break
			}
		}
		for ; i <= lim; i++ {
			if !arraykeyisempty(t, i) {
				lc++
			}
		}
		ct.Nums[lg] += lc
		ause += lc
		if ttlg > 1<<30 {
			break
		}
		ttlg *= 2
	}
	ct.Total += ause
	ct.Na += ause
}

func numusehash(t *Table, ct *Counters) {
	i := sizenode(t)
	var total uint32
	for i > 0 {
		i--
		n := gnode(t, int(i))
		if isempty(gval(n)) {
			ct.Deleted = 1
		} else {
			total++
			if keyisinteger(n) {
				countint(keyival(n), ct)
			}
		}
	}
	ct.Total += total
}

func rehash(L *State, t *Table, ek *TValue) {
	var ct Counters
	Counters_reset(&ct)
	ct.Total = 1
	if ttisinteger(ek) {
		countint(ivalue(ek), &ct)
	}
	numusehash(t, &ct)
	var asize uint32
	if ct.Na == 0 {
		asize = t.Asize
	} else {
		numusearray(t, &ct)
		asize = computesizes(&ct)
	}
	nsize := ct.Total - ct.Na
	if ct.Deleted != 0 {
		nsize += nsize >> 2
	}
	luaH_resize(L, t, asize, nsize)
}

func luaH_resize(L *State, t *Table, newasize, nhsize uint32) {
	var newt Table
	oldasize := t.Asize
	var newarray *Value
	if newasize > MAXASIZE {
		luaG_runerror(L, "table overflow")
	}
	newt.Flags = 0
	setnodevector(L, &newt, nhsize)
	if newasize < oldasize {
		exchangehashpart(t, &newt)
		reinsertOldSlice(t, oldasize, newasize)
		exchangehashpart(t, &newt)
	}
	newarray = resizearray(L, t, oldasize, newasize)
	if newarray == nil && newasize > 0 {
		freehash(L, &newt)
		luaM_error(L)
	}
	exchangehashpart(t, &newt)
	t.Array = newarray
	t.Asize = newasize
	if newarray != nil {
		*lenhint(t) = newasize / 2
	}
	clearNewSlice(t, oldasize, newasize)
	reinserthash(L, &newt, t)
	freehash(L, &newt)
}

func luaH_resizearray(L *State, t *Table, nasize uint32) {
	nsize := allocsizenode(t)
	luaH_resize(L, t, nasize, nsize)
}

func reinsertOldSlice(t *Table, oldasize, newasize uint32) {
	for i := newasize; i < oldasize; i++ {
		tag := getArrTag(t, i)
		if !tagisempty(tag) {
			var key, aux TValue
			setivalue(&key, Integer(i)+1)
			farr2val(t, i, tag, &aux)
			insertkey(t, &key, &aux)
		}
	}
}

func clearNewSlice(t *Table, oldasize, newasize uint32) {
	for ; oldasize < newasize; oldasize++ {
		setArrTag(t, oldasize, lu_byte(LUA_VEMPTY))
	}
}

// ---- getn (length) -----------------------------------------------------------

func arraykeyisemptyN(t *Table, key uint32) bool { return tagisempty(getArrTag(t, key-1)) }

func hash_search(L *State, t *Table, asize uint32) uint64 {
	i := uint64(asize) + 1
	rnd := G(L).Seed
	n := 0
	if asize > 0 {
		n = int(luaO_ceillog2(asize))
	}
	var mask uint32 = 0
	if n > 0 {
		mask = (1 << n) - 1
	}
	incr := (rnd & mask) + 1
	var j uint64
	if uint64(incr) <= uint64(LUA_MAXINTEGER)-i {
		j = i + uint64(incr)
	} else {
		j = i + 1
	}
	rnd >>= n
	for !hashkeyisempty(t, Integer(j)) {
		i = j
		if j <= uint64(LUA_MAXINTEGER)/2-1 {
			j = j*2 + uint64(rnd&1)
			rnd >>= 1
		} else {
			j = uint64(LUA_MAXINTEGER)
			if hashkeyisempty(t, Integer(j)) {
				break
			}
			return j
		}
	}
	for j-i > 1 {
		m := (i + j) / 2
		if hashkeyisempty(t, Integer(m)) {
			j = m
		} else {
			i = m
		}
	}
	return i
}

func binsearch(array *Table, i, j uint32) uint32 {
	for j-i > 1 {
		m := (i + j) / 2
		if arraykeyisemptyN(array, m) {
			j = m
		} else {
			i = m
		}
	}
	return i
}

func newhint(t *Table, hint uint32) uint32 {
	lua_assert(hint <= t.Asize)
	*lenhint(t) = hint
	return hint
}

func luaH_getn(L *State, t *Table) uint64 {
	asize := t.Asize
	if asize > 0 {
		const maxvicinity = 4
		limit := *lenhint(t)
		if limit == 0 {
			limit = 1
		}
		if arraykeyisempty(t, limit) {
			var i uint32
			for i = 0; i < maxvicinity && limit > 1; i++ {
				limit--
				if !arraykeyisempty(t, limit) {
					return uint64(newhint(t, limit))
				}
			}
			return uint64(newhint(t, binsearch(t, 0, limit)))
		} else {
			var i uint32
			for i = 0; i < maxvicinity && limit < asize; i++ {
				limit++
				if arraykeyisempty(t, limit) {
					return uint64(newhint(t, limit-1))
				}
			}
			if arraykeyisempty(t, asize) {
				return uint64(newhint(t, binsearch(t, limit, asize)))
			}
		}
		*lenhint(t) = asize
	}
	if isdummy(t) || hashkeyisempty(t, Integer(asize)+1) {
		return uint64(asize)
	}
	return hash_search(L, t, asize)
}

// ---- Table creation/free ---------------------------------------------------

// luaH_size computes the size (in bytes) of a table object.
func luaH_size(t *Table) lu_mem {
	sz := lu_mem(unsafe.Sizeof(Table{})) + lu_mem(concretesizeAlloc(t.Asize))
	if !isdummy(t) {
		sz += lu_mem(sizehash(t))
	}
	return sz
}

// luaH_free frees a table.
func luaH_free(L *State, t *Table) {
	freehash(L, t)
	resizearray(L, t, t.Asize, 0)
	luaM_free[Table](L, t)
}

// concretesize converts an abstract size to bytes (without padding).
func concretesize(size uint32) uintptr {
	if size == 0 {
		return 0
	}
	return uintptr(size)*(unsafe.Sizeof(Value{})+1) + uintptr(unsafe.Sizeof(uint32(0)))
}

// concretesizeAlloc is the allocated size for an array part: padded so that
// a *Value conversion at t.Array stays within the block (checkptr verifies
// full struct reads from converted pointers).
func concretesizeAlloc(size uint32) uintptr {
	return concretesize(size) + unsafe.Sizeof(Value{})
}

// ---- resizearray ------------------------------------------------------------

func resizearray(L *State, t *Table, oldasize, newasize uint32) *Value {
	if oldasize == newasize {
		return t.Array
	} else if newasize == 0 {
		oldBase := (*byte)(unsafe.Add(unsafe.Pointer(t.Array), -uintptr(oldasize)*unsafe.Sizeof(Value{})))
		luaM_freemem(L, unsafe.Pointer(oldBase), concretesizeAlloc(oldasize))
		return nil
	}
	newasizeb := concretesizeAlloc(newasize)
	raw := luaM_realloc_(L, nil, 0, newasizeb)
	if raw == nil {
		return nil
	}
	// raw is one arena allocation; view it as a byte slice.
	newBlock := unsafe.Slice((*byte)(raw), newasizeb)
	// The array pointer sits at raw + newasize*sizeof(Value).
	arrayPos := unsafe.Pointer(&newBlock[uintptr(newasize)*unsafe.Sizeof(Value{})])
	if oldasize > 0 && t.Array != nil {
		// C: memcpy(np - tomove, op - tomove, tomoveb). Both source and
		// destination start at (arrayPos - tomove*sizeof(Value)).
		oldBase := unsafe.Pointer(uintptr(unsafe.Pointer(t.Array)) - uintptr(oldasize)*unsafe.Sizeof(Value{}))
		oldBlock := unsafe.Slice((*byte)(oldBase), concretesizeAlloc(oldasize))
		tomove := oldasize
		if newasize < tomove {
			tomove = newasize
		}
		srcRel := uintptr(oldasize-tomove) * unsafe.Sizeof(Value{})
		dstRel := uintptr(newasize-tomove) * unsafe.Sizeof(Value{})
		// copy the common prefix: values (tomove*Value) + unsigned + tags (tomove)
		prefix := int(tomove)*int(unsafe.Sizeof(Value{})) + 4 + int(tomove)
		copy(newBlock[dstRel:], oldBlock[srcRel:srcRel+uintptr(prefix)])
		luaM_freemem(L, oldBase, concretesizeAlloc(oldasize))
	}
	return (*Value)(arrayPos)
}

// ---- setnodevector ----------------------------------------------------------

// dummynode is the shared hash part for tables with no hash part
// (see the package-level var below). All dummy tables point at the same
// read-only Node, exactly like C's static dummynode_. It is never mutated:
// when a dummy table needs a hash entry, insertkey fails (getfreepos sees
// the single empty slot as occupied in the dummy sense) and triggers a
// rehash, which replaces the table's Node with a fresh arena allocation.

func setnodevector(L *State, t *Table, size uint32) {
	if size == 0 {
		// Dummy hash part: share the single static Node, exactly like C's
		// dummynode_. The node is read-only, so sharing across tables is
		// safe. No allocation happens here (a C dummy node never fails even
		// under a memory limit), so OOM injection behaves like C.
		setdummy(t)
		t.Node = dummyNodeSlice()
		t.Lsizenode = 0
	} else {
		lsize := int(luaO_ceillog2(size))
		if lsize > MAXHBITS || (1<<lsize) > int(^uint(0)>>1)/int(unsafe.Sizeof(Node{})) {
			luaG_runerror(L, "table overflow")
		}
		size = twoto(uint32(lsize))
		if lsize < LIMFORLAST { // no 'lastfree' field?
			t.Node = luaM_newvslice[Node](L, int(size))
		} else {
			// With 'lastfree' (Limbox): allocate size*sizeof(Node) + sizeof(Limbox)
			// and place the node array after the Limbox, so freehash's
			// sizehash() matches the allocation exactly (C: luaM_newblock).
			ext := 8 // sizeof(Limbox): pointer-sized lastfree field
			bsize := uintptr(size)*unsafe.Sizeof(Node{}) + uintptr(ext)
			block := unsafe.Slice((*byte)(luaM_newblock(L, bsize)), bsize)
			t.Node = unsafe.Slice((*Node)(unsafe.Pointer(&block[ext])), int(size))
		}
		t.Lsizenode = lu_byte(lsize)
		setnodummy(t)
		for i := 0; i < int(size); i++ {
			n := gnode(t, i)
			n.Next = 0
			setnilkey(n)
			setempty(gval(n))
		}
	}
}

// ---- reinsert / exchange ----------------------------------------------------

func reinserthash(L *State, ot, t *Table) {
	size := sizenode(ot)
	for j := uint32(0); j < size; j++ {
		old := gnode(ot, int(j))
		if !isempty(gval(old)) {
			var k TValue
			getnodekey(L, &k, old)
			newcheckedkey(t, &k, gval(old))
		}
	}
}

func exchangehashpart(t1, t2 *Table) {
	lsizenode := t1.Lsizenode
	node := t1.Node
	bitdummy1 := t1.Flags & BITDUMMY
	t1.Lsizenode = t2.Lsizenode
	t1.Node = t2.Node
	t1.Flags = (t1.Flags & ^lu_byte(BITDUMMY)) | (t2.Flags & BITDUMMY)
	t2.Lsizenode = lsizenode
	t2.Node = node
	t2.Flags = (t2.Flags & ^lu_byte(BITDUMMY)) | bitdummy1
}

// ---- luaH_new ----------------------------------------------------------------

func luaH_new(L *State) *Table {
	o := luaC_newobj(L, lu_byte(LUA_VTABLE), unsafe.Sizeof(Table{}))
	t := gco2t(o)
	t.Metatable = nil
	t.Flags = lu_byte(maskflags)
	t.Array = nil
	t.Asize = 0
	setnodevector(L, t, 0)
	return t
}

// ---- insertkey / newcheckedkey / luaH_newkey ---------------------------------

func getfreepos(t *Table) *Node {
	for i := int(sizenode(t)) - 1; i >= 0; i-- {
		free := gnode(t, i)
		if keyisnil(free) {
			return free
		}
	}
	return nil
}

func insertkey(t *Table, key *TValue, value *TValue) int {
	mp := mainpositionTV(t, key)
	if !isempty(gval(mp)) || isdummy(t) {
		f := getfreepos(t)
		if f == nil {
			return 0
		}
		othern := mainpositionfromnode(t, mp)
		if othern != mp {
			for nodeAt(othern, gnext(othern)) != mp {
				othern = nodeAt(othern, gnext(othern))
			}
			setgnext(othern, nodeDiff(f, othern))
			*f = *mp
			if gnext(mp) != 0 {
				setgnext(f, gnext(f)+nodeDiff(mp, f))
				setgnext(mp, 0)
			}
			setempty(gval(mp))
		} else {
			if gnext(mp) != 0 {
				nextNode := nodeAt(mp, gnext(mp))
				setgnext(f, nodeDiff(nextNode, f))
			}
			setgnext(mp, nodeDiff(f, mp))
			mp = f
		}
	}
	setnodekey(mp, key)
	setobj2t(nil, gval(mp), value)
	return 1
}

func indexDiff(a, b *Node) int {
	return int(uintptr(unsafe.Pointer(a))-uintptr(unsafe.Pointer(b))) / int(unsafe.Sizeof(Node{}))
}

func newcheckedkey(t *Table, key *TValue, value *TValue) {
	i := keyinarray(t, key)
	if i > 0 {
		obj2arr(t, i-1, value)
	} else {
		done := insertkey(t, key, value)
		lua_assert(done != 0)
	}
}

func luaH_newkey(L *State, t *Table, key *TValue, value *TValue) {
	if !ttisnil(value) {
		done := insertkey(t, key, value)
		if done == 0 {
			rehash(L, t, key)
			newcheckedkey(t, key, value)
		}
		luaC_barrierback(L, &t.GCObject, key)
	}
}
// ---- getintfromhash / gets ----------------------------------------------------

func getintfromhash(t *Table, key Integer) *TValue {
	n := hashint(t, key)
	for {
		if keyisinteger(n) && keyival(n) == key {
			return gval(n)
		}
		nx := gnext(n)
		if nx == 0 {
			break
		}
		n = nodeAt(n, nx)
	}
	return &absentkey
}

func hashkeyisempty(t *Table, key Integer) bool {
	val := getintfromhash(t, key)
	return isempty(val)
}

func finishnodeget(val *TValue, res *TValue) lu_byte {
	if !ttisnil(val) {
		setobj(res, val)
	}
	return lu_byte(ttypetag(val))
}

func luaH_getint(t *Table, key Integer, res *TValue) lu_byte {
	k := ikeyinarray(t, key)
	if k > 0 {
		tag := getArrTag(t, k-1)
		if !tagisempty(tag) {
			farr2val(t, k-1, tag, res)
		}
		return tag
	}
	return finishnodeget(getintfromhash(t, key), res)
}

func luaH_Hgetshortstr(t *Table, key *TString) *TValue {
	n := hashstr(t, key)
	for {
		if keyisshrstr(n) && eqshrstr(keystrval(n), key) {
			return gval(n)
		}
		nx := gnext(n)
		if nx == 0 {
			return &absentkey
		}
		n = nodeAt(n, nx)
	}
}

func luaH_getshortstr(t *Table, key *TString, res *TValue) lu_byte {
	return finishnodeget(luaH_Hgetshortstr(t, key), res)
}

func Hgetlongstr(t *Table, key *TString) *TValue {
	var ko TValue
	setsvalue(nil, &ko, key)
	return getgeneric(t, &ko, 0)
}

func Hgetstr(t *Table, key *TString) *TValue {
	if strisshr(key) {
		return luaH_Hgetshortstr(t, key)
	}
	return Hgetlongstr(t, key)
}

func luaH_getstr(t *Table, key *TString, res *TValue) lu_byte {
	return finishnodeget(Hgetstr(t, key), res)
}

func luaH_get(t *Table, key *TValue, res *TValue) lu_byte {
	var slot *TValue
	switch ttypetag(key) {
	case LUA_VSHRSTR:
		slot = luaH_Hgetshortstr(t, tsvalue(key))
	case LUA_VNUMINT:
		return luaH_getint(t, ivalue(key), res)
	case LUA_VNIL:
		slot = &absentkey
	case LUA_VNUMFLT:
		var k Integer
		if luaV_flttointeger(fltvalue(key), &k, F2Ieq) != 0 {
			return luaH_getint(t, k, res)
		}
		fallthrough
	default:
		slot = getgeneric(t, key, 0)
	}
	return finishnodeget(slot, res)
}

func containsByte(s string, b byte) bool {
	for i := 0; i < len(s); i++ {
		if s[i] == b {
			return true
		}
	}
	return false
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func goBytes(p *byte, n int) string {
	if p == nil || n <= 0 {
		return ""
	}
	return string(unsafe.Slice(p, n))
}

func isNaN(n Number) bool { return n != n }
