// LuaPort: resources/lua-5.5.1/src/lgc.c
//
// 1:1 port of the Lua 5.5.1 garbage collector: object allocation, mark
// phase, traverse functions, sweep phase, finalization, generational mode,
// and GC control (step/fullgc).
//
// See PORTING.md for the porting plan and conventions.

package lua

import "unsafe"

// ---- GC states, colors, ages (kept from header) ----------------------------

const (
	GCSpropagate   = 0
	GCSenteratomic = 1
	GCSatomic      = 2
	GCSswpallgc    = 3
	GCSswpfinobj   = 4
	GCSswptobefnz  = 5
	GCSswpend      = 6
	GCScallfin     = 7
	GCSpause       = 8
)

func issweepphase(g *global_State) bool {
	return GCSswpallgc <= int(g.Gcstate) && int(g.Gcstate) <= GCSswpend
}

func keepinvariant(g *global_State) bool { return int(g.Gcstate) <= GCSatomic }

const (
	WHITE0BIT    = 3
	WHITE1BIT    = 4
	BLACKBIT     = 5
	FINALIZEDBIT = 6
	TESTBIT      = 7
)

const WHITEBITS = (1 << WHITE0BIT) | (1 << WHITE1BIT)

func iswhite(x *GCObject) bool    { return x.Marked&WHITEBITS != 0 }
func isblack(x *GCObject) bool    { return x.Marked&(1<<BLACKBIT) != 0 }
func isgray(x *GCObject) bool     { return x.Marked&(WHITEBITS|(1<<BLACKBIT)) == 0 }
func tofinalize(x *GCObject) bool { return x.Marked&(1<<FINALIZEDBIT) != 0 }

func otherwhite(g *global_State) lu_byte { return g.Currentwhite ^ WHITEBITS }

func isdead(g *global_State, v *GCObject) bool {
	return v.Marked&otherwhite(g) != 0
}

func changewhite(x *GCObject) { x.Marked ^= WHITEBITS }
func nw2black(x *GCObject)    { x.Marked |= 1 << BLACKBIT }

func luaC_white(g *global_State) lu_byte { return g.Currentwhite & WHITEBITS }

const (
	G_NEW      = 0
	G_SURVIVAL = 1
	G_OLD0     = 2
	G_OLD1     = 3
	G_OLD      = 4
	G_TOUCHED1 = 5
	G_TOUCHED2 = 6
)

const AGEBITS = 7

func getage(o *GCObject) int { return int(o.Marked & AGEBITS) }
func setage(o *GCObject, a int) {
	o.Marked = (o.Marked &^ lu_byte(AGEBITS)) | lu_byte(a)
}
func isold(o *GCObject) bool { return getage(o) > G_SURVIVAL }

const (
	LUAI_MINORMAJOR  = 70
	LUAI_MAJORMINOR  = 50
	LUAI_GENMINORMUL = 20
	LUAI_GCPAUSE     = 250
	LUAI_GCMUL       = 200
)

const LUAI_GCSTEPSIZE = 200 * uint64(unsafe.Sizeof(Table{}))

const (
	GCSTPUSR = 1
	GCSTPGC  = 2
	GCSTPCLS = 4
)

func gcrunning(g *global_State) bool { return g.Gcstp == 0 }

// maskcolors is mask with all color bits.
const maskcolors = (1 << BLACKBIT) | WHITEBITS

// maskgcbits is mask with all GC bits.
const maskgcbits = maskcolors | AGEBITS

func makewhite(g *global_State, x *GCObject) {
	x.Marked = lu_byte((x.Marked &^ lu_byte(maskcolors)) | luaC_white(g))
}

func set2gray(x *GCObject) { x.Marked &^= lu_byte(maskcolors) }

func set2black(x *GCObject) {
	x.Marked = lu_byte((x.Marked &^ lu_byte(WHITEBITS)) | (1 << BLACKBIT))
}

func valiswhite(x *TValue) bool { return iscollectable(x) && iswhite(gcvalue(x)) }

func keyiswhite(n *Node) bool {
	return (n.KeyTT & BIT_ISCOLLECTABLE) != 0 && iswhite(gcvalueraw(&n.KeyVal))
}

func gcvalueN(o *TValue) *GCObject {
	if iscollectable(o) {
		return gcvalue(o)
	}
	return nil
}

func gcvalarr(t *Table, i uint32) *GCObject {
	if getArrTag(t, i)&BIT_ISCOLLECTABLE != 0 {
		return gcvalueraw(getArrVal(t, i))
	}
	return nil
}

func markvalue(g *global_State, o *TValue) {
	if valiswhite(o) {
		reallymarkobject(g, gcvalue(o))
	}
}

func markkey(g *global_State, n *Node) {
	if keyiswhite(n) {
		reallymarkobject(g, gcvalueraw(&n.KeyVal))
	}
}

func markobject(g *global_State, t *GCObject) {
	if iswhite(t) {
		reallymarkobject(g, t)
	}
}

func markobjectN(g *global_State, t *GCObject) {
	if t != nil {
		markobject(g, t)
	}
}

// ---- Forward declarations (removed; Go allows use-before-def) --------------

// ---- Generic functions -----------------------------------------------------

func gnodelast(h *Table) int { return int(sizenode(h)) }

func objsize(o *GCObject) l_mem {
	var res lu_mem
	switch o.TT {
	case lu_byte(LUA_VTABLE):
		res = luaH_size(gco2t(o))
	case lu_byte(LUA_VLCL):
		res = lu_mem(sizeLclosure(int(gco2lcl(o).Nupvalues)))
	case lu_byte(LUA_VCCL):
		res = lu_mem(sizeCclosure(int(gco2ccl(o).Nupvalues)))
	case lu_byte(LUA_VUSERDATA):
		u := gco2u(o)
		res = lu_mem(sizeudata(int(u.Nuvalue), u.Len))
	case lu_byte(LUA_VPROTO):
		res = lu_mem(luaF_protosize(gco2p(o)))
	case lu_byte(LUA_VTHREAD):
		res = luaE_threadsize(gco2th(o))
	case lu_byte(LUA_VSHRSTR):
		ts := gco2ts(o)
		res = sizestrshr(int(ts.Shrlen))
	case lu_byte(LUA_VLNGSTR):
		ts := gco2ts(o)
		res = luaS_sizelngstr(ts.U.Lnglen, int(ts.Shrlen))
	case lu_byte(LUA_VUPVAL):
		res = lu_mem(unsafe.Sizeof(UpVal{}))
	default:
		res = 0
		lua_assert(false)
	}
	return l_mem(res)
}

func getgclist(o *GCObject) **GCObject {
	switch o.TT {
	case lu_byte(LUA_VTABLE):
		return &gco2t(o).GClist
	case lu_byte(LUA_VLCL):
		return &gco2lcl(o).GClist
	case lu_byte(LUA_VCCL):
		return &gco2ccl(o).GClist
	case lu_byte(LUA_VTHREAD):
		return &gco2th(o).GClist
	case lu_byte(LUA_VPROTO):
		return &gco2p(o).GClist
	case lu_byte(LUA_VUSERDATA):
		u := gco2u(o)
		lua_assert(u.Nuvalue > 0)
		return &u.GClist
	default:
		lua_assert(false)
		return nil
	}
}

func linkgclist_(o *GCObject, pnext **GCObject, list **GCObject) {
	lua_assert(!isgray(o))
	*pnext = *list
	*list = o
	set2gray(o)
}

// linkobjgclist links a generic collectable object into the list p.
func linkobjgclist(o *GCObject, p **GCObject) {
	lua_assert(!isgray(o))
	*getgclist(o) = *p
	*p = o
	set2gray(o)
}

// linkgclist links a collectable object of known type into the list.
func linkgclist(o *GCObject, p **GCObject) {
	lua_assert(!isgray(o))
	*getgclist(o) = *p
	*p = o
	set2gray(o)
}

// clearkey marks empty entries as dead.
func clearkey(n *Node) {
	lua_assert(isempty(gval(n)))
	if (n.KeyTT & BIT_ISCOLLECTABLE) != 0 {
		n.KeyTT = lu_byte(LUA_TDEADKEY)
	}
}

func iscleared(g *global_State, o *GCObject) bool {
	if o == nil {
		return false
	}
	if novariant(o.TT) == LUA_TSTRING {
		markobject(g, o)
		return false
	}
	return iswhite(o)
}

// luaC_barrier_ is the forward barrier.
func luaC_barrier_(L *State, o, v *GCObject) {
	g := G(L)
	lua_assert(isblack(o) && iswhite(v) && !isdead(g, v) && !isdead(g, o))
	if keepinvariant(g) {
		reallymarkobject(g, v)
		if isold(o) {
			lua_assert(!isold(v))
			setage(v, G_OLD0)
		}
	} else {
		lua_assert(issweepphase(g))
		if g.Gckind != KGC_GENMINOR {
			makewhite(g, o)
		}
	}
}

// luaC_objbarrier is the object barrier macro.
func luaC_objbarrier(L *State, p, o *GCObject) {
	if isblack(p) && iswhite(o) {
		luaC_barrier_(L, p, o)
	}
}

// luaC_barrier is the value barrier macro.
func luaC_barrier(L *State, p *GCObject, v *TValue) {
	if iscollectable(v) {
		luaC_objbarrier(L, p, gcvalue(v))
	}
}

func luaC_barrierback(L *State, p *GCObject, v *TValue) {
	if iscollectable(v) {
		luaC_objbarrierback(L, p, gcvalue(v))
	}
}

func luaC_objbarrierback(L *State, p *GCObject, o *GCObject) {
	if isblack(p) && iswhite(o) {
		luaC_barrierback_(L, p)
	}
}

// luaC_barrierback_ is the backward barrier.
func luaC_barrierback_(L *State, o *GCObject) {
	g := G(L)
	lua_assert(isblack(o) && !isdead(g, o))
	lua_assert((g.Gckind != KGC_GENMINOR) ||
		(isold(o) && getage(o) != G_TOUCHED1))
	if getage(o) == G_TOUCHED2 {
		set2gray(o)
	} else {
		linkobjgclist(o, &g.Grayagain)
	}
	if isold(o) {
		setage(o, G_TOUCHED1)
	}
}

func luaC_fix(L *State, o *GCObject) {
	g := G(L)
	lua_assert(g.Allgc == o)
	set2gray(o)
	setage(o, G_OLD)
	g.Allgc = o.Next
	o.Next = g.Fixedgc
	g.Fixedgc = o
}

// luaC_newobjdt creates a new collectable object with offset.
func luaC_newobjdt(L *State, tt lu_byte, sz, offset uintptr) *GCObject {
	g := G(L)
	p := luaM_newobject(L, novariant(tt), sz)
	o := (*GCObject)(unsafe.Add(p, offset))
	o.Marked = luaC_white(g)
	o.TT = tt
	o.Next = g.Allgc
	g.Allgc = o
	return o
}

// luaC_newobj creates a new collectable object.
func luaC_newobj(L *State, tt lu_byte, sz uintptr) *GCObject {
	return luaC_newobjdt(L, tt, sz, 0)
}

// ---- Mark functions --------------------------------------------------------

func reallymarkobject(g *global_State, o *GCObject) {
	g.GCmarked += objsize(o)
	switch o.TT {
	case lu_byte(LUA_VSHRSTR), lu_byte(LUA_VLNGSTR):
		set2black(o)
	case lu_byte(LUA_VUPVAL):
		uv := gco2upv(o)
		if upisopen(uv) {
			set2gray(&uv.GCObject)
		} else {
			set2black(&uv.GCObject)
		}
		markvalue(g, uv.V.P)
	case lu_byte(LUA_VUSERDATA):
		u := gco2u(o)
		if u.Nuvalue == 0 {
			markobjectN(g, obj2gcoN(u.Metatable))
			set2black(&u.GCObject)
			break
		}
		fallthrough
	case lu_byte(LUA_VLCL), lu_byte(LUA_VCCL), lu_byte(LUA_VTABLE),
		lu_byte(LUA_VTHREAD), lu_byte(LUA_VPROTO):
		linkobjgclist(o, &g.Gray)
	default:
		lua_assert(false)
	}
}

func obj2gcoN(t *Table) *GCObject {
	if t == nil {
		return nil
	}
	return &t.GCObject
}

func markmt(g *global_State) {
	for i := 0; i < LUA_NUMTYPES; i++ {
		markobjectN(g, obj2gcoN(g.Mt[i]))
	}
}

func markbeingfnz(g *global_State) {
	for o := g.Tobefnz; o != nil; o = o.Next {
		markobject(g, o)
	}
}

func remarkupvals(g *global_State) {
	var thread *State
	p := &g.Twups
	for thread = *p; thread != nil; thread = *p {
		if !iswhite(&thread.GCObject) && thread.Openupval != nil {
			p = &thread.Twups
		} else {
			var uv *UpVal
			lua_assert(!isold(&thread.GCObject) || thread.Openupval == nil)
			*p = thread.Twups
			thread.Twups = thread
			for uv = thread.Openupval; uv != nil; uv = uv.U.Next {
				if !iswhite(&uv.GCObject) {
					lua_assert(upisopen(uv) && isgray(&uv.GCObject))
					markvalue(g, uv.V.P)
				}
			}
		}
	}
}

func cleargraylists(g *global_State) {
	g.Gray = nil
	g.Grayagain = nil
	g.Weak = nil
	g.Allweak = nil
	g.Ephemeron = nil
}

func restartcollection(g *global_State) {
	cleargraylists(g)
	g.GCmarked = 0
	markobject(g, &g.Mainth.L.GCObject)
	markvalue(g, &g.LRegistry)
	markmt(g)
	markbeingfnz(g)
}

// ---- Traverse functions ----------------------------------------------------

func genlink(g *global_State, o *GCObject) {
	lua_assert(isblack(o))
	if getage(o) == G_TOUCHED1 {
		linkobjgclist(o, &g.Grayagain)
	} else if getage(o) == G_TOUCHED2 {
		setage(o, G_OLD)
	}
}

func traverseweakvalue(g *global_State, h *Table) {
	limit := gnodelast(h)
	hasclears := h.Asize > 0
	for i := 0; i < limit; i++ {
		n := gnode(h, i)
		if isempty(gval(n)) {
			clearkey(n)
		} else {
			lua_assert(!keyisnil(n))
			markkey(g, n)
			if !hasclears && iscleared(g, gcvalueN(gval(n))) {
				hasclears = true
			}
		}
	}
	if g.Gcstate == GCSpropagate {
		linkgclist(&h.GCObject, &g.Grayagain)
	} else if hasclears {
		linkgclist(&h.GCObject, &g.Weak)
	} else {
		genlink(g, &h.GCObject)
	}
}

func traversearray(g *global_State, h *Table) int {
	asize := h.Asize
	marked := 0
	for i := uint32(0); i < asize; i++ {
		o := gcvalarr(h, i)
		if o != nil && iswhite(o) {
			marked = 1
			reallymarkobject(g, o)
		}
	}
	return marked
}

func traverseephemeron(g *global_State, h *Table, inv int) int {
	hasclears := 0
	hasww := 0
	nsize := sizenode(h)
	marked := traversearray(g, h)
	for i := uint32(0); i < nsize; i++ {
		var n *Node
		if inv != 0 {
			n = gnode(h, int(nsize-1-i))
		} else {
			n = gnode(h, int(i))
		}
		if isempty(gval(n)) {
			clearkey(n)
		} else if iscleared(g, keygckeyN(n)) {
			hasclears = 1
			if valiswhite(gval(n)) {
				hasww = 1
			}
		} else if valiswhite(gval(n)) {
			marked = 1
			reallymarkobject(g, gcvalue(gval(n)))
		}
	}
	if g.Gcstate == GCSpropagate {
		linkgclist(&h.GCObject, &g.Grayagain)
	} else if hasww != 0 {
		linkgclist(&h.GCObject, &g.Ephemeron)
	} else if hasclears != 0 {
		linkgclist(&h.GCObject, &g.Allweak)
	} else {
		genlink(g, &h.GCObject)
	}
	return marked
}

func keygckeyN(n *Node) *GCObject {
	if (n.KeyTT & BIT_ISCOLLECTABLE) != 0 {
		return gcvalueraw(&n.KeyVal)
	}
	return nil
}

func traversestrongtable(g *global_State, h *Table) {
	limit := gnodelast(h)
	traversearray(g, h)
	for i := 0; i < limit; i++ {
		n := gnode(h, i)
		if isempty(gval(n)) {
			clearkey(n)
		} else {
			lua_assert(!keyisnil(n))
			markkey(g, n)
			markvalue(g, gval(n))
		}
	}
	genlink(g, &h.GCObject)
}

func getmode(g *global_State, h *Table) int {
	mode := gfasttm(g, h.Metatable, TM_MODE)
	if mode == nil || !ttisstring(mode) {
		return 0
	}
	smode := goBytes(getstr(tsvalue(mode)), int(tsslen(tsvalue(mode))))
	weakkey := containsByte(smode, 'k')
	weakvalue := containsByte(smode, 'v')
	return (boolToInt(weakkey) << 1) | boolToInt(weakvalue)
}

func traversetable(g *global_State, h *Table) l_mem {
	markobjectN(g, obj2gcoN(h.Metatable))
	switch getmode(g, h) {
	case 0:
		traversestrongtable(g, h)
	case 1:
		traverseweakvalue(g, h)
	case 2:
		traverseephemeron(g, h, 0)
	case 3:
		if g.Gcstate == GCSpropagate {
			linkgclist(&h.GCObject, &g.Grayagain)
		} else {
			linkgclist(&h.GCObject, &g.Allweak)
		}
	}
	return l_mem(1 + 2*int64(sizenode(h)) + int64(h.Asize))
}

func traverseudata(g *global_State, u *Udata) l_mem {
	markobjectN(g, obj2gcoN(u.Metatable))
	uvs := udataUValues(u)
	for i := range uvs {
		markvalue(g, &uvs[i].UV)
	}
	genlink(g, &u.GCObject)
	return l_mem(1 + int64(u.Nuvalue))
}

func traverseproto(g *global_State, f *Proto) l_mem {
	markobjectN(g, obj2gcoT(f.Source))
	ks := protoK(f)
	for i := range ks {
		markvalue(g, &ks[i])
	}
	uvs := protoUpvalues(f)
	for i := range uvs {
		markobjectN(g, obj2gcoT(uvs[i].Name))
	}
	ps := protoP(f)
	for i := range ps {
		markobjectN(g, obj2gcoP(ps[i]))
	}
	lvs := protoLocvars(f)
	for i := range lvs {
		markobjectN(g, obj2gcoT(lvs[i].Varname))
	}
	return l_mem(1 + int64(f.Sizek) + int64(f.Sizeupvalues) + int64(f.Sizep) + int64(f.Sizelocvars))
}

func obj2gcoT(t *TString) *GCObject {
	if t == nil {
		return nil
	}
	return &t.GCObject
}

func obj2gcoP(p *Proto) *GCObject {
	if p == nil {
		return nil
	}
	return &p.GCObject
}

func traverseCclosure(g *global_State, cl *CClosure) l_mem {
	uvs := clUpvalues(cl)
	for i := range uvs {
		markvalue(g, &uvs[i])
	}
	return l_mem(1 + int64(cl.Nupvalues))
}

func traverseLclosure(g *global_State, cl *LClosure) l_mem {
	markobjectN(g, obj2gcoP(cl.P))
	uvs := clUpvals(cl)
	for i := range uvs {
		uv := uvs[i]
		markobjectN(g, obj2gcoU(uv))
	}
	return l_mem(1 + int64(cl.Nupvalues))
}

func obj2gcoU(u *UpVal) *GCObject {
	if u == nil {
		return nil
	}
	return &u.GCObject
}

func traversethread(g *global_State, th *State) l_mem {
	if isold(&th.GCObject) || g.Gcstate == GCSpropagate {
		linkgclist(&th.GCObject, &g.Grayagain)
	}
	if th.Stack.P == nil {
		return 0
	}
	lua_assert(g.Gcstate == GCSatomic ||
		th.Openupval == nil || isintwups(th))
	for o := th.Stack.P; stackDiff(o, th.Stack.P) < stackDiff(th.Top.P, th.Stack.P); o = stackAdvance(o, 1) {
		markvalue(g, s2v(o))
	}
	for uv := th.Openupval; uv != nil; uv = uv.U.Next {
		markobject(g, &uv.GCObject)
	}
	if g.Gcstate == GCSatomic {
		if g.Gcemergency == 0 {
			luaD_shrinkstack(th)
		}
		for o := th.Top.P; stackDiff(o, th.Stack.P) < stacksize(th)+EXTRA_STACK; o = stackAdvance(o, 1) {
			setnilvalue2s(o)
		}
		if !isintwups(th) && th.Openupval != nil {
			th.Twups = g.Twups
			g.Twups = th
		}
	}
	return 1 + int64(stackDiff(th.Top.P, th.Stack.P))
}

func propagatemark(g *global_State) l_mem {
	o := g.Gray
	nw2black(o)
	g.Gray = *getgclist(o)
	switch o.TT {
	case lu_byte(LUA_VTABLE):
		return traversetable(g, gco2t(o))
	case lu_byte(LUA_VUSERDATA):
		return traverseudata(g, gco2u(o))
	case lu_byte(LUA_VLCL):
		return traverseLclosure(g, gco2lcl(o))
	case lu_byte(LUA_VCCL):
		return traverseCclosure(g, gco2ccl(o))
	case lu_byte(LUA_VPROTO):
		return traverseproto(g, gco2p(o))
	case lu_byte(LUA_VTHREAD):
		return traversethread(g, gco2th(o))
	default:
		lua_assert(false)
		return 0
	}
}

func propagateall(g *global_State) {
	for g.Gray != nil {
		propagatemark(g)
	}
}

func convergeephemerons(g *global_State) {
	changed := 0
	dir := 0
	for {
		var w *GCObject
		next := g.Ephemeron
		g.Ephemeron = nil
		changed = 0
		for w = next; w != nil; {
			h := gco2t(w)
			next = h.GClist
			nw2black(&h.GCObject)
			if traverseephemeron(g, h, dir) != 0 {
				propagateall(g)
				changed = 1
			}
			w = next
		}
		if changed == 0 {
			break
		}
		dir = 1 - dir
	}
}

// ---- Sweep functions -------------------------------------------------------

func clearbykeys(g *global_State, l *GCObject) {
	for ; l != nil; l = gco2t(l).GClist {
		h := gco2t(l)
		limit := gnodelast(h)
		for i := 0; i < limit; i++ {
			n := gnode(h, i)
			if iscleared(g, keygckeyN(n)) {
				setempty(gval(n))
			}
			if isempty(gval(n)) {
				clearkey(n)
			}
		}
	}
}

func clearbyvalues(g *global_State, l *GCObject, f *GCObject) {
	for ; l != f; l = gco2t(l).GClist {
		h := gco2t(l)
		limit := gnodelast(h)
		asize := h.Asize
		for i := uint32(0); i < asize; i++ {
			o := gcvalarr(h, i)
			if iscleared(g, o) {
				setArrTag(h, i, lu_byte(LUA_VEMPTY))
			}
		}
		for i := 0; i < limit; i++ {
			n := gnode(h, i)
			if iscleared(g, gcvalueN(gval(n))) {
				setempty(gval(n))
			}
			if isempty(gval(n)) {
				clearkey(n)
			}
		}
	}
}

func freeupval(L *State, uv *UpVal) {
	if upisopen(uv) {
		luaF_unlinkupval(uv)
	}
	luaM_free[UpVal](L, uv)
}

func freeobj(L *State, o *GCObject) {
	switch o.TT {
	case lu_byte(LUA_VPROTO):
		luaF_freeproto(L, gco2p(o))
	case lu_byte(LUA_VUPVAL):
		freeupval(L, gco2upv(o))
	case lu_byte(LUA_VLCL):
		cl := gco2lcl(o)
		luaM_freemem(L, unsafe.Pointer(cl), uintptr(sizeLclosure(int(cl.Nupvalues))))
	case lu_byte(LUA_VCCL):
		cl := gco2ccl(o)
		cfuncUnroot(cl)
		luaM_freemem(L, unsafe.Pointer(cl), uintptr(sizeCclosure(int(cl.Nupvalues))))
	case lu_byte(LUA_VTABLE):
		luaH_free(L, gco2t(o))
	case lu_byte(LUA_VTHREAD):
		luaE_freethread(L, gco2th(o))
	case lu_byte(LUA_VUSERDATA):
		u := gco2u(o)
		if u.Len != 0 {
			goValueUnroot(getudatamem(u))
		}
		luaM_freemem(L, unsafe.Pointer(o), uintptr(sizeudata(int(u.Nuvalue), u.Len)))
	case lu_byte(LUA_VSHRSTR):
		ts := gco2ts(o)
		luaS_remove(L, ts)
		luaM_freemem(L, unsafe.Pointer(ts), uintptr(sizestrshr(int(ts.Shrlen))))
	case lu_byte(LUA_VLNGSTR):
		ts := gco2ts(o)
		if ts.Shrlen == LSTRMEM {
			ts.FAlloc(ts.Ud, unsafe.Pointer(ts.Contents), uintptr(ts.U.Lnglen+1), 0)
		}
		if ts.Shrlen == LSTRMEM || ts.Shrlen == LSTRFIX {
			goValueUnroot(unsafe.Pointer(ts))
		}
		luaM_freemem(L, unsafe.Pointer(ts), uintptr(luaS_sizelngstr(ts.U.Lnglen, int(ts.Shrlen))))
	default:
		lua_assert(false)
	}
}

func sweeplist(L *State, p **GCObject, countin l_mem) **GCObject {
	g := G(L)
	ow := otherwhite(g)
	white := luaC_white(g)
	for *p != nil && countin > 0 {
		curr := *p
		marked := curr.Marked
		if marked&ow != 0 {
			*p = curr.Next
			freeobj(L, curr)
		} else {
			curr.Marked = lu_byte((marked &^ lu_byte(maskgcbits)) | white | G_NEW)
			p = &curr.Next
		}
		countin--
	}
	if *p == nil {
		return nil
	}
	return p
}

func sweeptolive(L *State, p **GCObject) **GCObject {
	old := p
	for {
		p = sweeplist(L, p, 1)
		if p != old {
			return p
		}
	}
}

// ---- Finalization -----------------------------------------------------------

// checkSizes shrinks the string table if possible.
func checkSizes(L *State, g *global_State) {
	if g.Gcemergency == 0 {
		if g.Strt.Nuse < g.Strt.Size/4 {
			luaS_resize(L, g.Strt.Size/2)
		}
	}
}

// udata2finalize gets the next udata to be finalized.
func udata2finalize(g *global_State) *GCObject {
	o := g.Tobefnz
	lua_assert(tofinalize(o))
	g.Tobefnz = o.Next
	o.Next = g.Allgc
	g.Allgc = o
	o.Marked = resetbit(o.Marked, FINALIZEDBIT)
	if issweepphase(g) {
		makewhite(g, o)
	} else if getage(o) == G_OLD1 {
		g.Firstold1 = o
	}
	return o
}

func resetbit(x lu_byte, b int) lu_byte { return x &^ lu_byte(1 << b) }

// dothecall is the helper to run a finalizer.
func dothecall(L *State, ud any) {
	luaD_callnoyield(L, stackPrev(stackPrev(L.Top.P)), 0)
}

// GCTM runs one pending finalizer.
func GCTM(L *State) {
	g := G(L)
	var tm *TValue
	var v TValue
	lua_assert(g.Gcemergency == 0)
	setgcovalue(&v, udata2finalize(g))
	tm = luaT_gettmbyobj(L, &v, TM_GC)
	if !notm(tm) {
		var status TStatus
		oldah := L.Allowhook
		oldgcstp := g.Gcstp
		g.Gcstp |= GCSTPGC
		L.Allowhook = 0
		setobj2s(L, L.Top.P, tm)
		L.Top.P = stackAdvance(L.Top.P, 1)
		setobj2s(L, L.Top.P, &v)
		L.Top.P = stackAdvance(L.Top.P, 1)
		L.CI.Callstatus |= CIST_FIN
		status = luaD_pcall(L, dothecall, nil, savestack(L, stackPrev(stackPrev(L.Top.P))), 0)
		L.CI.Callstatus &^= CIST_FIN
		L.Allowhook = oldah
		g.Gcstp = oldgcstp
		if status != LUA_OK {
			luaE_warnerror(L, "__gc")
			L.Top.P = stackPrev(L.Top.P)
		}
	}
}

// luaD_pcall runs f protected, handling errors (ldo.c). It is generic so
// callers pass their parameter (e.g. *CallS) without boxing it into an
// interface — the boxing forced the per-call struct to escape and allocated
// on every protected call (tmp_prof/LUA_GARBAGE_HANDOFF.md section 9).
func luaD_pcall[T any](L *State, f func(*State, T), ud T, oldtop int64, ef int) TStatus {
	var status TStatus
	old_ci := L.CI
	old_allowhooks := L.Allowhook
	old_errfunc := L.Errfunc
	L.Errfunc = int64(ef)
	status = luaD_rawrunprotected(L, f, ud)
	if status != LUA_OK {
		L.CI = old_ci
		L.Allowhook = old_allowhooks
		status = luaD_closeprotected(L, oldtop, status)
		luaD_seterrorobj(L, status, restorestack(L, oldtop))
		luaD_shrinkstack(L)
	}
	L.Errfunc = old_errfunc
	return status
}

// callallpendingfinalizers calls all pending finalizers.
func callallpendingfinalizers(L *State) {
	g := G(L)
	for g.Tobefnz != nil {
		GCTM(L)
	}
}

// findlast finds the last 'next' field in a list.
func findlast(p **GCObject) **GCObject {
	for *p != nil {
		p = &(*p).Next
	}
	return p
}

// separatetobefnz moves unreachable objects needing finalization.
func separatetobefnz(g *global_State, all int) {
	var curr *GCObject
	p := &g.Finobj
	lastnext := findlast(&g.Tobefnz)
	for curr = *p; curr != g.Finobjold1; curr = *p {
		lua_assert(tofinalize(curr))
		if iswhite(curr) && all == 0 || all != 0 {
			if curr == g.Finobjsur {
				g.Finobjsur = curr.Next
			}
			*p = curr.Next
			curr.Next = *lastnext
			*lastnext = curr
			lastnext = &curr.Next
		} else {
			p = &curr.Next
		}
	}
}

func checkpointer(p **GCObject, o *GCObject) {
	if o == *p {
		*p = o.Next
	}
}

func correctpointers(g *global_State, o *GCObject) {
	checkpointer(&g.Survival, o)
	checkpointer(&g.Old1, o)
	checkpointer(&g.Reallyold, o)
	checkpointer(&g.Firstold1, o)
}

// luaC_checkfinalizer moves an object to the finobj list.
func luaC_checkfinalizer(L *State, o *GCObject, mt *Table) {
	g := G(L)
	if tofinalize(o) || gfasttm(g, mt, TM_GC) == nil || (g.Gcstp&GCSTPCLS) != 0 {
		return
	}
	var p **GCObject
	if issweepphase(g) {
		makewhite(g, o)
		if g.Sweepgc == &o.Next {
			g.Sweepgc = sweeptolive(L, g.Sweepgc)
		}
	} else {
		correctpointers(g, o)
	}
	for p = &g.Allgc; *p != o; p = &(*p).Next {
	}
	*p = o.Next
	o.Next = g.Finobj
	g.Finobj = o
	o.Marked |= 1 << FINALIZEDBIT
}

// ---- Generational collector ---------------------------------------------------

func setpause(g *global_State) {
	threshold := applygcparam(g, PAUSE, g.GCmarked)
	debt := threshold - gettotalbytes(g)
	if debt < 0 {
		debt = 0
	}
	luaE_setdebt(g, debt)
}

func sweep2old(L *State, p **GCObject) {
	var curr *GCObject
	g := G(L)
	for curr = *p; curr != nil; curr = *p {
		if iswhite(curr) {
			lua_assert(isdead(g, curr))
			*p = curr.Next
			freeobj(L, curr)
		} else {
			setage(curr, G_OLD)
			if curr.TT == lu_byte(LUA_VTHREAD) {
				th := gco2th(curr)
				linkgclist(&th.GCObject, &g.Grayagain)
			} else if curr.TT == lu_byte(LUA_VUPVAL) && upisopen(gco2upv(curr)) {
				set2gray(curr)
			} else {
				nw2black(curr)
			}
			p = &curr.Next
		}
	}
}

func sweepgen(L *State, g *global_State, p **GCObject, limit *GCObject, pfirstold1 **GCObject, paddedold *l_mem) **GCObject {
	nextage := [...]int{G_SURVIVAL, G_OLD1, G_OLD1, G_OLD, G_OLD, G_TOUCHED1, G_TOUCHED2}
	var addedold l_mem
	white := luaC_white(g)
	var curr *GCObject
	for curr = *p; curr != limit; curr = *p {
		if iswhite(curr) {
			lua_assert(!isold(curr) && isdead(g, curr))
			*p = curr.Next
			freeobj(L, curr)
		} else {
			age := getage(curr)
			if age == G_NEW {
				marked := curr.Marked &^ lu_byte(maskgcbits)
				curr.Marked = marked | lu_byte(G_SURVIVAL) | white
			} else {
				lua_assert(age != G_OLD1)
				setage(curr, nextage[age])
				if getage(curr) == G_OLD1 {
					addedold += objsize(curr)
					if *pfirstold1 == nil {
						*pfirstold1 = curr
					}
				}
			}
			p = &curr.Next
		}
	}
	*paddedold += addedold
	return p
}

func correctgraylist(p **GCObject) **GCObject {
	var curr *GCObject
	for curr = *p; curr != nil; curr = *p {
		next := getgclist(curr)
		if iswhite(curr) {
			*p = *next
			continue
		} else if getage(curr) == G_TOUCHED1 {
			lua_assert(isgray(curr))
			nw2black(curr)
			setage(curr, G_TOUCHED2)
			p = next
			continue
		} else if curr.TT == lu_byte(LUA_VTHREAD) {
			lua_assert(isgray(curr))
			p = next
			continue
		} else {
			lua_assert(isold(curr))
			if getage(curr) == G_TOUCHED2 {
				setage(curr, G_OLD)
			}
			nw2black(curr)
			*p = *next
			continue
		}
	}
	return p
}

func correctgraylists(g *global_State) {
	list := correctgraylist(&g.Grayagain)
	*list = g.Weak
	g.Weak = nil
	list = correctgraylist(list)
	*list = g.Allweak
	g.Allweak = nil
	list = correctgraylist(list)
	*list = g.Ephemeron
	g.Ephemeron = nil
	correctgraylist(list)
}

func markold(g *global_State, from, to *GCObject) {
	for p := from; p != to; p = p.Next {
		if getage(p) == G_OLD1 {
			lua_assert(!iswhite(p))
			setage(p, G_OLD)
			if isblack(p) {
				reallymarkobject(g, p)
			}
		}
	}
}

func finishgencycle(L *State, g *global_State) {
	correctgraylists(g)
	checkSizes(L, g)
	g.Gcstate = GCSpropagate
	if g.Tobefnz != nil && g.Gcemergency == 0 && luaD_checkminstack(L) != 0 {
		callallpendingfinalizers(L)
	}
}

func minor2inc(L *State, g *global_State, kind lu_byte) {
	g.GCmajorminor = g.GCmarked
	g.Gckind = kind
	g.Reallyold = nil
	g.Old1 = nil
	g.Survival = nil
	g.Finobjrold = nil
	g.Finobjold1 = nil
	g.Finobjsur = nil
	entersweep(L)
	luaE_setdebt(g, applygcparam(g, STEPSIZE, 100))
}

func checkminormajor(g *global_State) int {
	limit := applygcparam(g, MINORMAJOR, g.GCmajorminor)
	if limit == 0 {
		return 0
	}
	if g.GCmarked >= limit {
		return 1
	}
	return 0
}

func youngcollection(L *State, g *global_State) {
	var addedold1 l_mem
	marked := g.GCmarked
	var psurvival **GCObject
	var dummy *GCObject
	lua_assert(g.Gcstate == GCSpropagate)
	if g.Firstold1 != nil {
		markold(g, g.Firstold1, g.Reallyold)
		g.Firstold1 = nil
	}
	markold(g, g.Finobj, g.Finobjrold)
	markold(g, g.Tobefnz, nil)
	atomic(L)
	g.Gcstate = GCSswpallgc
	psurvival = sweepgen(L, g, &g.Allgc, g.Survival, &g.Firstold1, &addedold1)
	sweepgen(L, g, psurvival, g.Old1, &g.Firstold1, &addedold1)
	g.Reallyold = g.Old1
	g.Old1 = *psurvival
	g.Survival = g.Allgc
	dummy = nil
	psurvival = sweepgen(L, g, &g.Finobj, g.Finobjsur, &dummy, &addedold1)
	sweepgen(L, g, psurvival, g.Finobjold1, &dummy, &addedold1)
	g.Finobjrold = g.Finobjold1
	g.Finobjold1 = *psurvival
	g.Finobjsur = g.Finobj
	sweepgen(L, g, &g.Tobefnz, nil, &dummy, &addedold1)
	g.GCmarked = marked + addedold1
	if checkminormajor(g) != 0 {
		minor2inc(L, g, KGC_GENMAJOR)
		g.GCmarked = 0
	} else {
		finishgencycle(L, g)
	}
}

func atomic2gen(L *State, g *global_State) {
	cleargraylists(g)
	g.Gcstate = GCSswpallgc
	sweep2old(L, &g.Allgc)
	g.Reallyold = g.Allgc
	g.Old1 = g.Allgc
	g.Survival = g.Allgc
	g.Firstold1 = nil
	sweep2old(L, &g.Finobj)
	g.Finobjrold = g.Finobj
	g.Finobjold1 = g.Finobj
	g.Finobjsur = g.Finobj
	sweep2old(L, &g.Tobefnz)
	g.Gckind = KGC_GENMINOR
	g.GCmajorminor = g.GCmarked
	g.GCmarked = 0
	finishgencycle(L, g)
}

func setminordebt(g *global_State) {
	luaE_setdebt(g, applygcparam(g, MINORMUL, g.GCmajorminor))
}

func entergen(L *State, g *global_State) {
	luaC_runtilstate(L, GCSpause, 1)
	luaC_runtilstate(L, GCSpropagate, 1)
	atomic(L)
	atomic2gen(L, g)
	setminordebt(g)
}

func luaC_changemode(L *State, newmode int) {
	g := G(L)
	if g.Gckind == KGC_GENMAJOR {
		g.Gckind = KGC_INC
	}
	if newmode != int(g.Gckind) {
		if newmode == KGC_INC {
			minor2inc(L, g, KGC_INC)
		} else {
			lua_assert(newmode == KGC_GENMINOR)
			entergen(L, g)
		}
	}
}

func fullgen(L *State, g *global_State) {
	minor2inc(L, g, KGC_INC)
	entergen(L, g)
}

func checkmajorminor(L *State, g *global_State) int {
	if g.Gckind == KGC_GENMAJOR {
		numbytes := gettotalbytes(g)
		addedbytes := numbytes - g.GCmajorminor
		limit := applygcparam(g, MAJORMINOR, addedbytes)
		tobecollected := numbytes - g.GCmarked
		if tobecollected > limit {
			atomic2gen(L, g)
			setminordebt(g)
			return 1
		}
	}
	g.GCmajorminor = g.GCmarked
	return 0
}

// ---- GC control ------------------------------------------------------------

func entersweep(L *State) {
	g := G(L)
	g.Gcstate = GCSswpallgc
	lua_assert(g.Sweepgc == nil)
	g.Sweepgc = sweeptolive(L, &g.Allgc)
}

func deletelist(L *State, p *GCObject, limit *GCObject) {
	for p != limit {
		next := p.Next
		freeobj(L, p)
		p = next
	}
}

func luaC_freeallobjects(L *State) {
	g := G(L)
	g.Gcstp = GCSTPCLS
	luaC_changemode(L, KGC_INC)
	separatetobefnz(g, 1)
	lua_assert(g.Finobj == nil)
	callallpendingfinalizers(L)
	deletelist(L, g.Allgc, &g.Mainth.L.GCObject)
	lua_assert(g.Finobj == nil)
	deletelist(L, g.Fixedgc, nil)
	lua_assert(g.Strt.Nuse == 0)
}

func atomic(L *State) {
	g := G(L)
	var origweak, origall *GCObject
	grayagain := g.Grayagain
	g.Grayagain = nil
	lua_assert(g.Ephemeron == nil && g.Weak == nil)
	lua_assert(!iswhite(&g.Mainth.L.GCObject))
	g.Gcstate = GCSatomic
	markobject(g, &L.GCObject)
	markvalue(g, &g.LRegistry)
	markmt(g)
	propagateall(g)
	remarkupvals(g)
	propagateall(g)
	g.Gray = grayagain
	propagateall(g)
	convergeephemerons(g)
	clearbyvalues(g, g.Weak, nil)
	clearbyvalues(g, g.Allweak, nil)
	origweak = g.Weak
	origall = g.Allweak
	separatetobefnz(g, 0)
	markbeingfnz(g)
	propagateall(g)
	convergeephemerons(g)
	clearbykeys(g, g.Ephemeron)
	clearbykeys(g, g.Allweak)
	clearbyvalues(g, g.Weak, origweak)
	clearbyvalues(g, g.Allweak, origall)
	luaS_clearcache(g)
	g.Currentwhite = lu_byte(otherwhite(g))
	lua_assert(g.Gray == nil)
}

func sweepstep(L *State, g *global_State, nextstate lu_byte, nextlist **GCObject, fast int) {
	if g.Sweepgc != nil {
		var countin l_mem
		if fast != 0 {
			countin = MAX_LMEM
		} else {
			countin = GCSWEEPMAX
		}
		g.Sweepgc = sweeplist(L, g.Sweepgc, countin)
	} else {
		g.Gcstate = nextstate
		g.Sweepgc = nextlist
	}
}

const GCSWEEPMAX = 100

const step2pause = -3
const atomicstep = -2
const step2minor = -1

func singlestep(L *State, fast int) l_mem {
	g := G(L)
	var stepresult l_mem
	lua_assert(g.Gcstopem == 0)
	g.Gcstopem = 1
	switch g.Gcstate {
	case GCSpause:
		restartcollection(g)
		g.Gcstate = GCSpropagate
		stepresult = 1
	case GCSpropagate:
		if fast != 0 || g.Gray == nil {
			g.Gcstate = GCSenteratomic
			stepresult = 1
		} else {
			stepresult = propagatemark(g)
		}
	case GCSenteratomic:
		atomic(L)
		if checkmajorminor(L, g) != 0 {
			stepresult = step2minor
		} else {
			entersweep(L)
			stepresult = atomicstep
		}
	case GCSswpallgc:
		sweepstep(L, g, GCSswpfinobj, &g.Finobj, fast)
		stepresult = GCSWEEPMAX
	case GCSswpfinobj:
		sweepstep(L, g, GCSswptobefnz, &g.Tobefnz, fast)
		stepresult = GCSWEEPMAX
	case GCSswptobefnz:
		sweepstep(L, g, GCSswpend, nil, fast)
		stepresult = GCSWEEPMAX
	case GCSswpend:
		checkSizes(L, g)
		g.Gcstate = GCScallfin
		stepresult = GCSWEEPMAX
	case GCScallfin:
		if g.Tobefnz != nil && g.Gcemergency == 0 && luaD_checkminstack(L) != 0 {
			g.Gcstopem = 0
			GCTM(L)
			stepresult = CWUFIN
		} else {
			g.Gcstate = GCSpause
			stepresult = step2pause
		}
	default:
		lua_assert(false)
		return 0
	}
	g.Gcstopem = 0
	return stepresult
}

const CWUFIN = 10

func luaC_runtilstate(L *State, state int, fast int) {
	g := G(L)
	lua_assert(g.Gckind == KGC_INC)
	for state != int(g.Gcstate) {
		singlestep(L, fast)
	}
}

func incstep(L *State, g *global_State) {
	stepsize := applygcparam(g, STEPSIZE, 100)
	work2do := applygcparam(g, STEPMUL, stepsize/l_mem(unsafe.Sizeof(uintptr(0))))
	var stres l_mem
	fast := 0
	if work2do == 0 {
		fast = 1
	}
	for {
		stres = singlestep(L, fast)
		if stres == step2minor {
			return
		} else if stres == step2pause || (stres == atomicstep && fast == 0) {
			break
		} else {
			work2do -= stres
		}
		// C: do { ... } while (fast || work2do > 0) — fast mode continues
		// until the cycle ends (step2pause); only the non-fast path stops
		// when work runs out.
		if fast == 0 && work2do <= 0 {
			break
		}
	}
	if g.Gcstate == GCSpause {
		setpause(g)
	} else {
		luaE_setdebt(g, stepsize)
	}
}

func luaC_step(L *State) {
	g := G(L)
	lua_assert(g.Gcemergency == 0)
	if gcrunning(g) == false {
		if g.Gcstp&GCSTPUSR != 0 {
			luaE_setdebt(g, 20000)
		}
	} else {
		switch g.Gckind {
		case KGC_INC, KGC_GENMAJOR:
			incstep(L, g)
		case KGC_GENMINOR:
			youngcollection(L, g)
			setminordebt(g)
		}
	}
}

func fullinc(L *State, g *global_State) {
	if keepinvariant(g) {
		entersweep(L)
	}
	luaC_runtilstate(L, GCSpause, 1)
	luaC_runtilstate(L, GCScallfin, 1)
	luaC_runtilstate(L, GCSpause, 1)
	setpause(g)
}

func luaC_fullgc(L *State, isemergency bool) {
	g := G(L)
	lua_assert(g.Gcemergency == 0)
	if isemergency {
		g.Gcemergency = 1
	} else {
		g.Gcemergency = 0
	}
	switch g.Gckind {
	case KGC_GENMINOR:
		fullgen(L, g)
	case KGC_INC:
		fullinc(L, g)
	case KGC_GENMAJOR:
		g.Gckind = KGC_INC
		fullinc(L, g)
		g.Gckind = KGC_GENMAJOR
	}
	g.Gcemergency = 0
}
