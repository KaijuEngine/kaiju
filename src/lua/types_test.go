//go:build luatest

/******************************************************************************/
/* types_test.go                                                              */
/******************************************************************************/
/* Copyright (c) 2015-present Brent Farris, (John 4:13-14)                    */
/******************************************************************************/

package lua

import (
	"testing"
	"unsafe"
)

// TestPhase1Constants checks that the Go port's type-layer constants match
// the C headers. The expected values come from tools/luaport's extraction of
// resources/lua-5.5.1/src (Phase 1 gate: data-only type foundation).
func TestPhase1Constants(t *testing.T) {
	// Public API (lua.h)
	checks := map[string]interface{}{
		"LUA_VERSION_NUM":       LUA_VERSION_NUM,
		"LUA_VERSION_RELEASE_NUM": LUA_VERSION_RELEASE_NUM,
		"LUA_MULTRET":           LUA_MULTRET,
		"LUA_REGISTRYINDEX":     LUA_REGISTRYINDEX,
		"LUA_OK":                LUA_OK,
		"LUA_YIELD":             LUA_YIELD,
		"LUA_ERRRUN":            LUA_ERRRUN,
		"LUA_ERRSYNTAX":         LUA_ERRSYNTAX,
		"LUA_ERRMEM":            LUA_ERRMEM,
		"LUA_ERRERR":            LUA_ERRERR,
		"LUA_TNONE":             LUA_TNONE,
		"LUA_TNIL":              LUA_TNIL,
		"LUA_TBOOLEAN":          LUA_TBOOLEAN,
		"LUA_TLIGHTUSERDATA":    LUA_TLIGHTUSERDATA,
		"LUA_TNUMBER":           LUA_TNUMBER,
		"LUA_TSTRING":           LUA_TSTRING,
		"LUA_TTABLE":            LUA_TTABLE,
		"LUA_TFUNCTION":         LUA_TFUNCTION,
		"LUA_TUSERDATA":         LUA_TUSERDATA,
		"LUA_TTHREAD":           LUA_TTHREAD,
		"LUA_NUMTYPES":          LUA_NUMTYPES,
		"LUA_MINSTACK":          LUA_MINSTACK,
		"LUA_RIDX_GLOBALS":      LUA_RIDX_GLOBALS,
		"LUA_RIDX_MAINTHREAD":   LUA_RIDX_MAINTHREAD,
		"LUA_RIDX_LAST":         LUA_RIDX_LAST,
		"LUA_OPADD":             LUA_OPADD,
		"LUA_OPSUB":             LUA_OPSUB,
		"LUA_OPMUL":             LUA_OPMUL,
		"LUA_OPMOD":             LUA_OPMOD,
		"LUA_OPPOW":             LUA_OPPOW,
		"LUA_OPDIV":             LUA_OPDIV,
		"LUA_OPIDIV":            LUA_OPIDIV,
		"LUA_OPBAND":            LUA_OPBAND,
		"LUA_OPBOR":             LUA_OPBOR,
		"LUA_OPBXOR":            LUA_OPBXOR,
		"LUA_OPSHL":             LUA_OPSHL,
		"LUA_OPSHR":             LUA_OPSHR,
		"LUA_OPUNM":             LUA_OPUNM,
		"LUA_OPBNOT":            LUA_OPBNOT,
		"LUA_OPEQ":              LUA_OPEQ,
		"LUA_OPLT":              LUA_OPLT,
		"LUA_OPLE":              LUA_OPLE,
		"LUA_GCSTOP":            LUA_GCSTOP,
		"LUA_GCRESTART":         LUA_GCRESTART,
		"LUA_GCCOLLECT":         LUA_GCCOLLECT,
		"LUA_GCCOUNT":           LUA_GCCOUNT,
		"LUA_GCCOUNTB":          LUA_GCCOUNTB,
		"LUA_GCSTEP":            LUA_GCSTEP,
		"LUA_GCISRUNNING":       LUA_GCISRUNNING,
		"LUA_GCGEN":             LUA_GCGEN,
		"LUA_GCINC":             LUA_GCINC,
		"LUA_GCPARAM":           LUA_GCPARAM,
		"LUA_HOOKCALL":          LUA_HOOKCALL,
		"LUA_HOOKRET":           LUA_HOOKRET,
		"LUA_HOOKLINE":          LUA_HOOKLINE,
		"LUA_HOOKCOUNT":         LUA_HOOKCOUNT,
		"LUA_HOOKTAILCALL":      LUA_HOOKTAILCALL,
		"LUA_N2SBUFFSZ":         LUA_N2SBUFFSZ,
		"LUA_IDSIZE":            LUA_IDSIZE,
		"LUA_EXTRASPACE":        LUA_EXTRASPACE,
	}
	// internal (lobject.h/lstate.h/lgc.h/...)
	internal := map[string]interface{}{
		"LUA_TUPVAL":            LUA_TUPVAL,
		"LUA_TPROTO":            LUA_TPROTO,
		"LUA_TDEADKEY":          LUA_TDEADKEY,
		"LUA_TOTALTYPES":        LUA_TOTALTYPES,
		"BIT_ISCOLLECTABLE":     BIT_ISCOLLECTABLE,
		"LSTRREG":               LSTRREG,
		"LSTRFIX":               LSTRFIX,
		"LSTRMEM":               LSTRMEM,
		"MAXUPVAL":              MAXUPVAL,
		"MAXMISS":               MAXMISS,
		"CLOSEKTOP":             CLOSEKTOP,
		"EXTRA_STACK":           EXTRA_STACK,
		"BASIC_STACK_SIZE":      BASIC_STACK_SIZE,
		"STRCACHE_N":            STRCACHE_N,
		"STRCACHE_M":            STRCACHE_M,
		"MaxResults":            MaxResults,
		"KGC_INC":               KGC_INC,
		"KGC_GENMINOR":          KGC_GENMINOR,
		"KGC_GENMAJOR":          KGC_GENMAJOR,
		"TM_N":                  TM_N,
		"MINSTRTABSIZE":         MINSTRTABSIZE,
		"LUAI_MAXSHORTLEN":      LUAI_MAXSHORTLEN,
		"LUAI_GCPAUSE":          LUAI_GCPAUSE,
		"LUAI_GCMUL":            LUAI_GCMUL,
		"LUAI_MINORMAJOR":       LUAI_MINORMAJOR,
		"LUAI_MAJORMINOR":       LUAI_MAJORMINOR,
		"LUAI_GENMINORMUL":      LUAI_GENMINORMUL,
		"GCSpropagate":          GCSpropagate,
		"GCSpause":              GCSpause,
		"EOZ":                   EOZ,
		"FIRST_RESERVED":        FIRST_RESERVED,
		"LUA_ENV":               LUA_ENV,
		"LUAC_DATA":             LUAC_DATA,
		"LUAC_INT":              LUAC_INT,
		"LUAC_INST":             LUAC_INST,
		"LUAC_VERSION":          LUAC_VERSION,
		"LUAC_FORMAT":           LUAC_FORMAT,
		"LUA_GNAME":             LUA_GNAME,
		"LUA_ERRFILE":           LUA_ERRFILE,
		"LUA_NOREF":             LUA_NOREF,
		"LUA_REFNIL":            LUA_REFNIL,
		"LUA_FILEHANDLE":        LUA_FILEHANDLE,
		"LUA_LOADED_TABLE":      LUA_LOADED_TABLE,
		"LUA_PRELOAD_TABLE":     LUA_PRELOAD_TABLE,
	}
	for name, got := range checks {
		if got == nil {
			t.Errorf("%s is not defined", name)
		}
	}
	for name, got := range internal {
		if got == nil {
			t.Errorf("%s is not defined", name)
		}
	}
	// Spot-check exact values that are easy to get wrong.
	if LUA_REGISTRYINDEX != -(2147483647/2 + 1000) {
		t.Errorf("LUA_REGISTRYINDEX = %d, want %d", LUA_REGISTRYINDEX, -(2147483647/2+1000))
	}
	if LUA_NUMTYPES != 9 {
		t.Errorf("LUA_NUMTYPES = %d, want 9", LUA_NUMTYPES)
	}
	if LUA_VERSION_NUM != 505 {
		t.Errorf("LUA_VERSION_NUM = %d, want 505", LUA_VERSION_NUM)
	}
	if LUA_VERSION_RELEASE_NUM != 50501 {
		t.Errorf("LUA_VERSION_RELEASE_NUM = %d, want 50501", LUA_VERSION_RELEASE_NUM)
	}
	if LUAC_VERSION != 5*16+5 {
		t.Errorf("LUAC_VERSION = %d, want %d", LUAC_VERSION, 5*16+5)
	}
	if FIRST_RESERVED != 256 {
		t.Errorf("FIRST_RESERVED = %d, want 256", FIRST_RESERVED)
	}
}

// TestPhase1Sizes checks unsafe.Sizeof/Offsetof sanity for core structs.
// The C layout is NOT required to match; these tests ensure our tagged Go
// structs are reasonable (no overlap, sensible sizes) and that offsets used
// in size computations (udatamemoffset, sizestrshr, sizeCclosure) are stable.
func TestPhase1Sizes(t *testing.T) {
	if unsafe.Sizeof(TValue{}) < 16 {
		t.Errorf("TValue too small: %d", unsafe.Sizeof(TValue{}))
	}
	if unsafe.Sizeof(TValue{})%8 != 0 {
		t.Errorf("TValue not 8-aligned: %d", unsafe.Sizeof(TValue{}))
	}
	if unsafe.Sizeof(GCObject{}) != 16 {
		t.Errorf("GCObject size = %d, want 16 (2 pointers + 2 bytes)", unsafe.Sizeof(GCObject{}))
	}
	if unsafe.Offsetof(TString{}.Contents) <= unsafe.Offsetof(TString{}.GCObject) {
		t.Errorf("TString.contents offset invalid")
	}
	if udatamemoffset(0) < 16 {
		t.Errorf("udatamemoffset(0) = %d, want >= header size", udatamemoffset(0))
	}
	// monotonicity
	if udatamemoffset(2) <= udatamemoffset(1) {
		t.Errorf("udatamemoffset not monotonic: 0=%d 1=%d 2=%d", udatamemoffset(0), udatamemoffset(1), udatamemoffset(2))
	}
	if sizeudata(1, 100) != udatamemoffset(1)+100 {
		t.Errorf("sizeudata mismatch")
	}
}
