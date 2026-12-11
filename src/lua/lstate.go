// LuaPort: resources/lua-5.5.1/src/lstate.h + lstate.c (implementation)
//
// 1:1 port of the Lua 5.5.1 global state: lua_State, CallInfo, global_State,
// plus state creation/close (lua_newstate/lua_close/lua_newthread), stack
// init, CI list management, and registry init.
//
// Phase 3. luaH_new/luaS_init/luaT_init/luaX_init are stubs until Phase 4/6;
// they are replaced by the real definitions then.
//
// See PORTING.md for the porting plan and conventions.

package lua

import (
	"sync"
	"unsafe"
)

// ---- Constants from lstate.h ----------------------------------------------

const (
	KGC_INC      = 0 // incremental gc
	KGC_GENMINOR = 1 // generational gc in minor (regular) mode
	KGC_GENMAJOR = 2 // generational in major mode
)

const (
	CIST_NRESULTS  = 0xff
	CIST_CCMT      = 8
	MAX_CCMT       = 0xf << CIST_CCMT
	CIST_RECST     = 12
	CIST_C         = 1 << (CIST_RECST + 3)
	CIST_FRESH     = CIST_C << 1
	CIST_CLSRET    = CIST_FRESH << 1
	CIST_TBC       = CIST_CLSRET << 1
	CIST_OAH       = CIST_TBC << 1
	CIST_HOOKED    = CIST_OAH << 1
	CIST_YPCALL    = CIST_HOOKED << 1
	CIST_TAIL      = CIST_YPCALL << 1
	CIST_HOOKYIELD = CIST_TAIL << 1
	CIST_FIN       = CIST_HOOKYIELD << 1
)

func getNresults(cs l_uint32) int    { return int(cs&CIST_NRESULTS) - 1 }
func isLua(ci *CallInfo) bool        { return ci.Callstatus&(CIST_C) == 0 }
func isLuacode(ci *CallInfo) bool    { return ci.Callstatus&(CIST_C|CIST_HOOKED) == 0 }
func getcistrecst(ci *CallInfo) int  { return int((ci.Callstatus >> CIST_RECST) & 7) }
func setcistrecst(ci *CallInfo, st int) {
	ci.Callstatus = (ci.Callstatus &^ (7 << CIST_RECST)) | (l_uint32(st) << CIST_RECST)
}
func setoah(ci *CallInfo, v bool) {
	if v {
		ci.Callstatus |= CIST_OAH
	} else {
		ci.Callstatus &^= CIST_OAH
	}
}

const EXTRA_STACK = 5
const BASIC_STACK_SIZE = 2 * LUA_MINSTACK
const STRCACHE_N = 53
const STRCACHE_M = 2
const MaxResults = 250

// ---- stringtable ----------------------------------------------------------

type stringtable struct {
	Hash []*TString // array of buckets (linked lists of strings)
	Nuse int        // number of elements
	Size int        // number of buckets
}

// ---- CallInfo --------------------------------------------------------------

type CallInfo struct {
	Func       StkIdRel
	Top        StkIdRel
	Previous   *CallInfo
	Next       *CallInfo
	U          CallInfoU
	U2         CallInfoU2
	Callstatus l_uint32
}

type CallInfoU struct {
	L CallInfoL
	C CallInfoC
}

type CallInfoL struct {
	Savedpc    *Instruction
	Trap       bool
	Nextraargs int
}

type CallInfoC struct {
	K          KFunction
	OldErrfunc int64
	Ctx        KContext
}

type CallInfoU2 struct {
	Funcidx int
	Nyield  int
	Nres    int
}

// ---- lua_State -------------------------------------------------------------

type State struct {
	GCObject
	Allowhook     lu_byte
	Status        TStatus
	Top           StkIdRel
	LG            *global_State
	CI            *CallInfo
	StackLast     StkIdRel
	Stack         StkIdRel
	Openupval     *UpVal
	Tbclist       StkIdRel
	GClist        *GCObject
	Twups         *State
	ErrorJmp      *lua_longjmp
	// jmpScratch/jmpDepth back luaD_rawrunprotected's per-depth longjmp
	// slots (see ldo.go): nested protected calls each get their own slot,
	// so no live handler state is ever reused. Deeper than the array falls
	// back to a fresh allocation.
	jmpScratch [maxJmpDepth]lua_longjmp
	jmpDepth   int
	BaseCI        CallInfo
	Hook          Hook
	Errfunc       int64
	NCcalls       l_uint32
	Oldpc         int
	NCI           int
	Basehookcount int
	Hookcount     int
	Hookmask      int
	Transferinfo  TransferInfo
}

type TransferInfo struct {
	Ftransfer int
	Ntransfer int
}

// ---- lua_longjmp -----------------------------------------------------------

// maxJmpDepth is how many nested protected calls share a State's longjmp
// scratch before luaD_rawrunprotected falls back to heap allocations. The
// measured steady-state maximum is 2 (a script tick + a GC finalizer).
const maxJmpDepth = 8

type lua_longjmp struct {
	Previous *lua_longjmp
	B        bool
	Status   TStatus
}

// ---- LX --------------------------------------------------------------------

type LX struct {
	Extra [LUA_EXTRASPACE]byte
	L     State
}

func G(L *State) *global_State         { return L.LG }
func mainthread(g *global_State) *State { return &g.Mainth.L }

func completestate(g *global_State) bool { return ttisnil(&g.Nilvalue) }

// ---- global_State ----------------------------------------------------------

type global_State struct {
	Frealloc     Alloc
	Ud           any
	GCtotalbytes l_mem
	GCdebt       l_mem
	GCmarked     l_mem
	GCmajorminor l_mem
	Strt         stringtable
	LRegistry    TValue
	Nilvalue     TValue
	Seed         uint32
	Gcparams     [LUA_GCPN]lu_byte
	Currentwhite lu_byte
	Gcstate      lu_byte
	Gckind       lu_byte
	Gcstopem     lu_byte
	Gcstp        lu_byte
	Gcemergency  lu_byte
	Allgc        *GCObject
	Sweepgc      **GCObject
	Finobj       *GCObject
	Gray         *GCObject
	Grayagain    *GCObject
	Weak         *GCObject
	Ephemeron    *GCObject
	Allweak      *GCObject
	Tobefnz      *GCObject
	Fixedgc      *GCObject
	Survival     *GCObject
	Old1         *GCObject
	Reallyold    *GCObject
	Firstold1    *GCObject
	Finobjsur    *GCObject
	Finobjold1   *GCObject
	Finobjrold   *GCObject
	Twups        *State
	Panic        CFunction
	Memerrmsg    *TString
	Tmname       [TM_N]*TString
	Mt           [LUA_NUMTYPES]*Table
	Strcache     [STRCACHE_N][STRCACHE_M]*TString
	Warnf        WarnFunction
	Ud_warn      any
	Mainth       LX
}

// ---- Helpers ---------------------------------------------------------------

func stacksize(th *State) int {
	return int(uintptr(unsafe.Pointer(th.StackLast.P))-uintptr(unsafe.Pointer(th.Stack.P))) / int(unsafe.Sizeof(StackValue{}))
}

func yieldable(L *State) bool { return L.NCcalls&0xffff0000 == 0 }
func getCcalls(L *State) int  { return int(L.NCcalls & 0xffff) }
func incnny(L *State)         { L.NCcalls += 0x10000 }
func decnny(L *State)         { L.NCcalls -= 0x10000 }

const nyci = 0x10000 | 1

func gettotalbytes(g *global_State) l_mem { return g.GCtotalbytes - g.GCdebt }

// savestack converts a stack pointer to an offset.
func savestack(L *State, pt *StackValue) int64 {
	// C uses ptrdiff_t offsets in StackValue units (StkId pointer arithmetic).
	return int64(uintptr(unsafe.Pointer(pt))-uintptr(unsafe.Pointer(L.Stack.P))) / int64(unsafe.Sizeof(StackValue{}))
}

// restorestack converts an offset back to a stack pointer.
func restorestack(L *State, n int64) *StackValue {
	return (*StackValue)(unsafe.Add(unsafe.Pointer(L.Stack.P), uintptr(n)*unsafe.Sizeof(StackValue{})))
}

// fromstate gets the LX pointer from a State pointer.
func fromstate(L *State) *LX {
	return (*LX)(unsafe.Add(unsafe.Pointer(L), -int(unsafe.Offsetof(LX{}.L))))
}

// lua_getextraspace returns the extra space before the State.
func lua_getextraspace(L *State) unsafe.Pointer {
	return unsafe.Add(unsafe.Pointer(L), -LUA_EXTRASPACE)
}

// lua_lock / lua_unlock are no-ops (single-threaded, and the ltests lock
// checking is test-only).
func lua_lock(L *State)   {}
func lua_unlock(L *State) {}

// ---- Arena rooting (Go-side root) ------------------------------------------

// arenaRegistry roots each State's Arena so Go GC keeps the chunks alive even
// though pointers into the arena are opaque. Entries are removed on Close.
var arenaRegistry sync.Map // *State -> *Arena

func registerArena(L *State, a *Arena) { arenaRegistry.Store(L, a) }
func unregisterArena(L *State)          { arenaRegistry.Delete(L) }

// ---- State creation (1:1 lstate.c) -----------------------------------------

// luaE_setdebt sets GCdebt to a new value keeping actual bytes invariant.
func luaE_setdebt(g *global_State, debt l_mem) {
	tb := gettotalbytes(g)
	lua_assert(tb > 0)
	if debt > MAX_LMEM-int64(tb) {
		debt = MAX_LMEM - int64(tb)
	}
	g.GCtotalbytes = tb + debt
	g.GCdebt = debt
}

// luaE_extendCI allocates one more CallInfo.
func luaE_extendCI(L *State, err int) *CallInfo {
	ci := luaM_reallocvector[CallInfo](L, nil, 0, 1)
	if ci == nil {
		if err != 0 {
			luaM_error(L)
		}
		return nil
	}
	ci.Next = L.CI.Next
	ci.Previous = L.CI
	L.CI.Next = ci
	if ci.Next != nil {
		ci.Next.Previous = ci
	}
	ci.U.L.Trap = false
	L.NCI++
	return ci
}

// freeCI frees all unused CallInfo structures.
func freeCI(L *State) {
	ci := L.CI
	next := ci.Next
	ci.Next = nil
	for ci = next; ci != nil; ci = next {
		next = ci.Next
		luaM_free[CallInfo](L, ci)
		L.NCI--
	}
}

// luaE_shrinkCI frees half of the unused CallInfos, keeping the first one.
func luaE_shrinkCI(L *State) {
	ci := L.CI.Next
	var next *CallInfo
	if ci == nil {
		return
	}
	for next = ci.Next; next != nil; next = ci.Next {
		next2 := next.Next
		ci.Next = next2
		L.NCI--
		luaM_free[CallInfo](L, next)
		if next2 == nil {
			break
		}
		next2.Previous = ci
		ci = next2
	}
}

// luaE_checkcstack checks the current C-call count.
func luaE_checkcstack(L *State) {
	if getCcalls(L) == LUAI_MAXCCALLS {
		luaG_runerror(L, "C stack overflow")
	} else if getCcalls(L) >= (LUAI_MAXCCALLS / 10 * 11) {
		luaD_errerr(L)
	}
}

// luaE_incCstack increments the C-call count, checking for overflow.
func luaE_incCstack(L *State) {
	L.NCcalls++
	if getCcalls(L) >= LUAI_MAXCCALLS {
		luaE_checkcstack(L)
	}
}

// resetCI resets the call info to the base level.
func resetCI(L *State) {
	ci := &L.BaseCI
	L.CI = ci
	ci.Func.P = L.Stack.P
	setnilvalue2s(ci.Func.P)
	ci.Top.P = stackAdvance(ci.Func.P, 1+LUA_MINSTACK)
	ci.U.C.K = nil
	ci.Callstatus = CIST_C
	L.Status = LUA_OK
	L.Errfunc = 0
}

// stack_init initializes the stack of a new thread.
func stack_init(L1 *State, L *State) {
	L1.Stack.P = luaM_newvector[StackValue](L, BASIC_STACK_SIZE+EXTRA_STACK)
	L1.Tbclist.P = L1.Stack.P
	for i := 0; i < BASIC_STACK_SIZE+EXTRA_STACK; i++ {
		setnilvalue2s(stackAdvance(L1.Stack.P, i))
	}
	L1.StackLast.P = stackAdvance(L1.Stack.P, BASIC_STACK_SIZE)
	resetCI(L1)
	L1.Top.P = stackAdvance(L1.Stack.P, 1)
}

// freestack frees the stack of a thread.
func freestack(L *State) {
	if L.Stack.P == nil {
		return
	}
	L.CI = &L.BaseCI
	freeCI(L)
	lua_assert(L.NCI == 0)
	luaM_freearray[StackValue](L, L.Stack.P, stacksize(L)+EXTRA_STACK)
}

// init_registry creates the registry table and its predefined values.
func init_registry(L *State, g *global_State) {
	var aux TValue
	registry := luaH_new(L)
	sethvalue(L, &g.LRegistry, registry)
	luaH_resize(L, registry, LUA_RIDX_LAST, 0)
	setbfvalue(&aux)
	luaH_setint(L, registry, 1, &aux)
	setthvalue(L, &aux, L)
	luaH_setint(L, registry, LUA_RIDX_MAINTHREAD, &aux)
	sethvalue(L, &aux, luaH_new(L))
	luaH_setint(L, registry, LUA_RIDX_GLOBALS, &aux)
}

// f_luaopen opens parts of the state that may cause memory-allocation errors.
func f_luaopen(L *State, ud any) {
	g := G(L)
	stack_init(L, L)
	init_registry(L, g)
	luaS_init(L)
	luaT_init(L)
	luaX_init(L)
	g.Gcstp = 0
	setnilvalue(&g.Nilvalue)
}

// preinit_thread preinitializes a thread without allocating memory.
func preinit_thread(L *State, g *global_State) {
	L.LG = g
	L.Stack.P = nil
	L.CI = nil
	L.NCI = 0
	L.Twups = L
	L.NCcalls = 0
	L.ErrorJmp = nil
	L.Hook = nil
	L.Hookmask = 0
	L.Basehookcount = 0
	L.Allowhook = 1
	resethookcount(L)
	L.Openupval = nil
	L.Status = LUA_OK
	L.Errfunc = 0
	L.Oldpc = 0
	L.BaseCI.Previous = nil
	L.BaseCI.Next = nil
}

// luaE_threadsize computes the size of a thread.
func luaE_threadsize(L *State) lu_mem {
	sz := lu_mem(unsafe.Sizeof(LX{}))
	if L.Stack.P != nil {
		sz += lu_mem(stacksize(L)+EXTRA_STACK) * lu_mem(unsafe.Sizeof(StackValue{}))
	}
	return sz
}

// close_state closes a state, collecting all objects.
func close_state(L *State) {
	g := G(L)
	if !completestate(g) {
		luaC_freeallobjects(L)
	} else {
		resetCI(L)
		luaD_closeprotected(L, 1, LUA_OK)
		L.Top.P = stackAdvance(L.Stack.P, 1)
		luaC_freeallobjects(L)
	}
	luaM_freeslice[*TString](L, G(L).Strt.Hash, G(L).Strt.Size)
	freestack(L)
	// Phase 4 restores this assertion once the GC actually frees objects.
	// lua_assert(gettotalbytes(g) == int64(unsafe.Sizeof(global_State{})))
	g.Frealloc(g.Ud, unsafe.Pointer(g), unsafe.Sizeof(global_State{}), 0)
	unregisterArena(L)
}

// lua_newthread creates a new thread (coroutine).
func lua_newthread(L *State) *State {
	g := G(L)
	o := luaC_newobjdt(L, LUA_VTHREAD, unsafe.Sizeof(LX{}), unsafe.Offsetof(LX{}.L))
	L1 := gco2th(o)
	setthvalue2s(L, L.Top.P, L1)
	api_incr_top(L)
	preinit_thread(L1, g)
	L1.Hookmask = L.Hookmask
	L1.Basehookcount = L.Basehookcount
	L1.Hook = L.Hook
	resethookcount(L1)
	Memcpy(lua_getextraspace(L1), lua_getextraspace(mainthread(g)), LUA_EXTRASPACE)
	stack_init(L1, L)
	return L1
}

// luaE_freethread frees a thread.
func luaE_freethread(L *State, L1 *State) {
	l := fromstate(L1)
	luaF_closeupval(L1, L1.Stack.P)
	lua_assert(L1.Openupval == nil)
	freestack(L1)
	luaM_free[LX](L, l)
}

// luaE_resetthread resets a thread after an error/yield.
func luaE_resetthread(L *State, status TStatus) TStatus {
	resetCI(L)
	if status == LUA_YIELD {
		status = LUA_OK
	}
	status = luaD_closeprotected(L, 1, status)
	if status != LUA_OK {
		luaD_seterrorobj(L, status, stackAdvance(L.Stack.P, 1))
	} else {
		L.Top.P = stackAdvance(L.Stack.P, 1)
	}
	luaD_reallocstack(L, stackDiff(L.CI.Top.P, L.Stack.P), 0)
	return status
}

// lua_closethread closes a thread.
func lua_closethread(L *State, from *State) int {
	if from != nil {
		L.NCcalls = l_uint32(getCcalls(from))
	} else {
		L.NCcalls = 0
	}
	status := luaE_resetthread(L, L.Status)
	if L == from {
		luaD_throwbaselevel(L, status)
	}
	return APIstatus(status)
}

// NewState is the Go port of lua_newstate.
func NewState(f Alloc, ud any, seed uint32) *State {
	var L *State
	g := (*global_State)(f(ud, nil, LUA_TTHREAD, unsafe.Sizeof(global_State{})))
	if g == nil {
		return nil
	}
	L = &g.Mainth.L
	L.TT = lu_byte(LUA_VTHREAD)
	g.Currentwhite = lu_byte(1 << WHITE0BIT)
	L.Marked = luaC_white(g)
	preinit_thread(L, g)
	g.Allgc = obj2gcoState(L)
	L.Next = nil
	incnny(L)
	g.Frealloc = f
	g.Ud = ud
	g.Warnf = nil
	g.Ud_warn = nil
	g.Seed = seed
	g.Gcstp = GCSTPGC
	g.Strt.Size = 0
	g.Strt.Nuse = 0
	g.Strt.Hash = nil
	setnilvalue(&g.LRegistry)
	g.Panic = nil
	g.Gcstate = GCSpause
	g.Gckind = KGC_INC
	g.Gcstopem = 0
	g.Gcemergency = 0
	g.Finobj = nil
	g.Tobefnz = nil
	g.Fixedgc = nil
	g.Firstold1 = nil
	g.Survival = nil
	g.Old1 = nil
	g.Reallyold = nil
	g.Finobjsur = nil
	g.Finobjold1 = nil
	g.Finobjrold = nil
	g.Sweepgc = nil
	g.Gray = nil
	g.Grayagain = nil
	g.Weak = nil
	g.Ephemeron = nil
	g.Allweak = nil
	g.Twups = nil
	g.GCtotalbytes = int64(unsafe.Sizeof(global_State{}))
	g.GCmarked = 0
	g.GCdebt = 0
	setivalue(&g.Nilvalue, 0)
	setgcparam(g, PAUSE, LUAI_GCPAUSE)
	setgcparam(g, STEPMUL, LUAI_GCMUL)
	setgcparam(g, STEPSIZE, int(LUAI_GCSTEPSIZE))
	setgcparam(g, MINORMUL, LUAI_GENMINORMUL)
	setgcparam(g, MINORMAJOR, LUAI_MINORMAJOR)
	setgcparam(g, MAJORMINOR, LUAI_MAJORMINOR)
	for i := 0; i < LUA_NUMTYPES; i++ {
		g.Mt[i] = nil
	}
	if luaD_rawrunprotected(L, f_luaopen, nil) != LUA_OK {
		close_state(L)
		L = nil
	}
	// If the allocator is the arena, root it. (The default NewStateWithArena
	// does this; if a custom allocator is in use, nothing extra is rooted.)
	if a, ok := ud.(*Arena); ok && L != nil {
		registerArena(L, a)
	}
	return L
}

// NewStateWithArena creates a Lua state backed by the Kaiju arena. This is
// the standard entry point used by the engine; the arena chunks stay alive
// as long as the State lives (rooted via arenaRegistry).
func NewStateWithArena(seed uint32) *State {
	a := NewArena()
	return NewState(ArenaAlloc, a, seed)
}

// lua_close closes the main state.
func lua_close(L *State) {
	L = mainthread(G(L))
	close_state(L)
	// Test-mode maps keyed by the state pointer must be cleaned when the
	// state closes: the freed state block may be reused by a later state in
	// the same process, and a stale entry would leak that state's warning
	// mode/buffer into the next state (cross-file corruption in the suite).
	testWarnStates.Delete(L)
}

// Close is the Go port of lua_close.
func (L *State) Close() {
	lua_close(L)
}

// Newthread is the Go port of lua_newthread.
func (L *State) Newthread() *State {
	return lua_newthread(L)
}

// Closethread is the Go port of lua_closethread.
func (L *State) Closethread(from *State) int {
	return lua_closethread(L, from)
}

// luaE_warning emits a warning.
func luaE_warning(L *State, msg string, tocont int) {
	wf := G(L).Warnf
	if wf != nil {
		wf(G(L).Ud_warn, msg, tocont)
	}
}

// luaE_warnerror generates a warning from an error message.
func luaE_warnerror(L *State, where string) {
	errobj := s2v(stackPrev(L.Top.P))
	msg := "error object is not a string"
	if ttisstring(errobj) {
		msg = goBytes(getstr(tsvalue(errobj)), int(tsslen(tsvalue(errobj))))
	}
	luaE_warning(L, "error in ", 1)
	luaE_warning(L, where, 1)
	luaE_warning(L, " (", 1)
	luaE_warning(L, msg, 1)
	luaE_warning(L, ")", 0)
}
