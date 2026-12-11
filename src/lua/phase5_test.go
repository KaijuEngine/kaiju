//go:build luatest

// Phase 5 tests: debug info (ldebug.c), binary chunk dump/undump (ldump.c/
// lundump.c), and ZIO. Protos are constructed by hand (the compiler is
// Phase 6), so these tests validate the dump format, line-info resolution,
// and error helpers independently.
//
// The byte-for-byte comparison against C luac output joins in Phase 6
// (compiler produces identical Protos); here we verify structural fidelity
// and self-consistency.

package lua

import (
	"bytes"
	"testing"
	"unsafe"
)

//bytePtr is defined in phase4_test.go; use bytePtrFromString directly.

// makeProto builds a minimal Proto with code, lineinfo, abslineinfo, k.
func makeProto(L *State) *Proto {
	p := luaF_newproto(L)
	p.Linedefined = 1
	p.Lastlinedefined = 3
	p.Numparams = 1
	p.Maxstacksize = 2
	p.Sizecode = 4
	p.Code = luaM_newvectorchecked[Instruction](L, 4)
	p.Sizek = 3
	p.K = luaM_newvectorchecked[TValue](L, 3)
	p.Source = luaS_newliteral(L, "@manual.lua")
	p.Sizelineinfo = 4
	p.Lineinfo = luaM_newvectorchecked[ls_byte](L, 4)
	// lineinfo deltas: [1,-128,2,-128] with abslineinfo
	p.Sizeabslineinfo = 2
	p.Abslineinfo = luaM_newvectorchecked[AbsLineInfo](L, 2)
	protoAbslineinfo(p)[0] = AbsLineInfo{Pc: 2, Line: 5}
	protoAbslineinfo(p)[1] = AbsLineInfo{Pc: 3, Line: 6}
	p.Sizeupvalues = 1
	p.Upvalues = luaM_newvectorchecked[Upvaldesc](L, 1)
	protoUpvalues(p)[0].Name = luaS_newliteral(L, "x")
	protoUpvalues(p)[0].Instack = 1
	protoUpvalues(p)[0].Idx = 0
	protoUpvalues(p)[0].Kind = 1
	p.Sizelocvars = 1
	p.Locvars = luaM_newvectorchecked[LocVar](L, 1)
	protoLocvars(p)[0].Varname = luaS_newliteral(L, "localvar")
	protoLocvars(p)[0].Startpc = 0
	protoLocvars(p)[0].Endpc = 3
	setivalue(&protoK(p)[0], 42)
	setfltvalue(&protoK(p)[1], 3.5)
	setsvalue(L, &protoK(p)[2], luaS_newliteral(L, "conststr"))
	return p
}

// TestPhase5DumpUndumpRoundTrip dumps a manually-built Proto and loads it.
func TestPhase5DumpUndumpRoundTrip(t *testing.T) {
	L := NewStateWithArena(9)
	defer lua_close(L)

	p := makeProto(L)
	var buf bytes.Buffer
	status := luaU_dump(L, p, func(L *State, data unsafe.Pointer, sz uintptr, ud any) int {
		b := ud.(*bytes.Buffer)
		if data == nil {
			return 0
		}
		b.Write(unsafe.Slice((*byte)(data), sz))
		return 0
	}, &buf, 0)
	if status != 0 {
		t.Fatalf("dump status = %d", status)
	}
	if buf.Len() <= 0 {
		t.Fatal("empty dump")
	}
	if !bytes.HasPrefix(buf.Bytes(), []byte(LUA_SIGNATURE)) {
		t.Fatal("dump missing signature")
	}

	// Load it back through a ZIO.
	data := buf.Bytes()
	z := &ZIO{}
	reader := func(L *State, ud any) (unsafe.Pointer, uintptr) {
		state := ud.(*zioReader)
		if state.pos >= len(state.data) {
			return nil, 0
		}
		p := unsafe.Pointer(&state.data[state.pos])
		n := uintptr(len(state.data) - state.pos)
		state.pos = len(state.data)
		return p, n
	}
	luaZ_init(L, z, reader, &zioReader{data: data})

	// In C, lua_load reads the first signature byte before calling luaU_undump.
	first := zgetc(z)
	if first != 0x1b {
		t.Fatalf("first byte = %#x want 0x1b", first)
	}

	anchor := luaH_new(L)
	if anchor.GCObject.TT != 5 {
		t.Fatalf("anchor TT after new = %d", anchor.GCObject.TT)
	}
	cl := luaU_undump(L, z, anchor, bytePtr("@manual.lua"), 0)
	if anchor.GCObject.TT != 5 {
		t.Fatalf("anchor TT after undump = %d", anchor.GCObject.TT)
	}
	if cl == nil {
		t.Fatal("undump returned nil")
	}
	if cl.P == nil {
		t.Fatal("undump proto nil")
	}
	if cl.P.Sizek != 3 {
		t.Fatalf("sizek=%d want 3", cl.P.Sizek)
	}
	if cl.P.Sizecode != 4 {
		t.Fatalf("sizecode=%d want 4", cl.P.Sizecode)
	}
	if cl.P.Sizeupvalues != 1 {
		t.Fatalf("sizeupvalues=%d want 1", cl.P.Sizeupvalues)
	}
	if protoK(cl.P)[0].TT_ != lu_byte(LUA_VNUMINT) || ivalue(&protoK(cl.P)[0]) != 42 {
		t.Fatal("constant 42 lost in round-trip")
	}
	if protoK(cl.P)[1].TT_ != lu_byte(LUA_VNUMFLT) || fltvalue(&protoK(cl.P)[1]) != 3.5 {
		t.Fatal("constant 3.5 lost in round-trip")
	}
	if goBytes(getstr(tsvalue(&protoK(cl.P)[2])), int(tsslen(tsvalue(&protoK(cl.P)[2])))) != "conststr" {
		t.Fatal("string constant lost in round-trip")
	}
	if cl.P.Source == nil {
		t.Fatal("source lost in round-trip")
	}
	if protoAbslineinfo(cl.P)[0].Line != 5 || protoAbslineinfo(cl.P)[0].Pc != 2 {
		t.Fatalf("abslineinfo[0] = %+v", protoAbslineinfo(cl.P)[0])
	}
	if anchor.GCObject.TT != 5 {
		t.Fatalf("anchor TT at test end = %d", anchor.GCObject.TT)
	}
}

type zioReader struct {
	data []byte
	pos  int
}

// TestPhase5LineLookups verifies luaG_getfuncline/getbaseline.
func TestPhase5LineLookups(t *testing.T) {
	L := NewStateWithArena(9)
	defer lua_close(L)

	p := makeProto(L)
	// lineinfo deltas: index0=1 (line2), index1=2 (line4), then ABSLINEINFO
	// at indices 2,3 matching abslineinfo pc=2 (line5), pc=3 (line6).
	protoLineinfo(p)[0] = 1
	protoLineinfo(p)[1] = 2
	protoLineinfo(p)[2] = ls_byte(ABSLINEINFO)
	protoLineinfo(p)[3] = ls_byte(ABSLINEINFO)

	if got := luaG_getfuncline(p, 0); got != 2 {
		t.Fatalf("pc=0 line=%d want 2", got)
	}
	if got := luaG_getfuncline(p, 1); got != 4 {
		t.Fatalf("pc=1 line=%d want 4", got)
	}
	if got := luaG_getfuncline(p, 2); got != 5 {
		t.Fatalf("pc=2 line=%d want 5", got)
	}
	if got := luaG_getfuncline(p, 3); got != 6 {
		t.Fatalf("pc=3 line=%d want 6", got)
	}
}

// TestPhase5ChunkID verifies luaO_chunkid formatting.
func TestPhase5ChunkID(t *testing.T) {
	var out [LUA_IDSIZE + 1]byte
	luaO_chunkid((*byte)(unsafe.Pointer(&out[0])), bytePtr("=literal"), 7)
	if goBytes2(&out[0]) != "literal" {
		t.Fatalf("=literal -> %q", goBytes2(&out[0]))
	}

	luaO_chunkid((*byte)(unsafe.Pointer(&out[0])), bytePtr("@file.lua"), 9)
	if goBytes2(&out[0]) != "file.lua" {
		t.Fatalf("@file.lua -> %q", goBytes2(&out[0]))
	}

	luaO_chunkid((*byte)(unsafe.Pointer(&out[0])), bytePtr("local x = 1"), 11)
	if got := goBytes2(&out[0]); got != "[string \"local x = 1\"]" {
		t.Fatalf("string chunk -> %q", got)
	}
}

// TestPhase5Pushfstring verifies luaO_pushfstring format handling.
func TestPhase5Pushfstring(t *testing.T) {
	L := NewStateWithArena(9)
	defer lua_close(L)

	msg := luaO_pushfstring(L, bytePtr("attempt to %s a %s value"), bytePtr("index"), bytePtr("nil"))
	if got := goBytes(msg, int(cstrlen(msg))); got != "attempt to index a nil value" {
		t.Fatalf("pushfstring -> %q", got)
	}
}

// TestPhase5Str2Num verifies string->number conversion.
func TestPhase5Str2Num(t *testing.T) {
	L := NewStateWithArena(9)
	defer lua_close(L)

	var o TValue
	n := luaO_str2num(bytePtr("42"), &o)
	if n == 0 || !ttisinteger(&o) || ivalue(&o) != 42 {
		t.Fatalf("42 -> %+v", o)
	}
	n = luaO_str2num(bytePtr("3.5"), &o)
	if n == 0 || !ttisfloat(&o) || fltvalue(&o) != 3.5 {
		t.Fatalf("3.5 -> %+v", o)
	}
	n = luaO_str2num(bytePtr("0x10"), &o)
	if n == 0 || !ttisinteger(&o) || ivalue(&o) != 16 {
		t.Fatalf("0x10 -> %+v", o)
	}
	n = luaO_str2num(bytePtr("notanumber"), &o)
	if n != 0 {
		t.Fatalf("notanumber should fail, got %d", n)
	}
	// hex float
	n = luaO_str2num(bytePtr("0x1p4"), &o)
	if n == 0 || !ttisfloat(&o) || fltvalue(&o) != 16 {
		t.Fatalf("0x1p4 -> %+v", o)
	}
}

func goBytes2(p *byte) string {
	i := 0
	for byteAt(p, i) != 0 {
		i++
	}
	return string(unsafe.Slice(p, i))
}
