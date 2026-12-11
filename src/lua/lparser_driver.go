// LuaPort: parser array accessors + protected parser driver (Phase 6)
//
// C uses raw pointers for Dyndata arrays; Go uses unsafe slices through
// helpers to keep the 1:1 structure. This file also holds luaD_protectedparser,
// f_parser, and lua_load (the public entry point used by tests).

package lua

import "unsafe"

// unsafeAddVardesc returns &arr[i].
func unsafeAddVardesc(arr *Vardesc, i int) *Vardesc {
	return (*Vardesc)(unsafe.Add(unsafe.Pointer(arr), i*int(unsafe.Sizeof(Vardesc{}))))
}

// unsafeAddLabel returns &arr[i].
func unsafeAddLabel(arr *Labeldesc, i int) *Labeldesc {
	return (*Labeldesc)(unsafe.Add(unsafe.Pointer(arr), i*int(unsafe.Sizeof(Labeldesc{}))))
}

func labelArray(l *Labellist) []Labeldesc {
	if l.Arr == nil {
		return nil
	}
	return unsafe.Slice(l.Arr, l.Size)
}

func vardescArray(d *Dyndata) []Vardesc {
	if d.Actvar.Arr == nil {
		return nil
	}
	return unsafe.Slice(d.Actvar.Arr, d.Actvar.Size)
}

// ---- Protected parser -------------------------------------------------------

// SParser is the data passed to f_parser (ldo.c).
type SParser struct {
	Tokens *[]SourceToken
	Z      *ZIO
	Buff   Mbuffer
	Dyd    Dyndata
	Mode   *byte
	Name   *byte
}

// checkmode checks the chunk mode (ldo.c).
func checkmode(L *State, mode *byte, x string) {
	if strchrGo(mode, x[0]) == nil {
		luaO_pushfstring(L, bytePtrFromString("attempt to load a %s chunk (mode is '%s')"), bytePtrFromString(x), mode)
		luaD_throw(L, LUA_ERRSYNTAX)
	}
}

// f_parser is the parser entry called by luaD_protectedparser.
func f_parser(L *State, p *SParser) {
	mode := p.Mode
	if mode == nil {
		mode = bytePtrFromString("bt")
	}
	otop := L.Top.P
	_ = otop
	luaD_checkstack(L, 2)
	anchor := luaH_new(L)
	sethvalue2s(L, L.Top.P, anchor)
	L.Top.P = stackAdvance(L.Top.P, 1)
	c := zgetc(p.Z)
	var cl *LClosure
	if c == int(LUA_SIGNATURE[0]) {
		fixed := 0
		if strchrGo(mode, 'B') != nil {
			fixed = 1
		} else {
			checkmode(L, mode, "binary")
		}
		cl = luaU_undump(L, p.Z, anchor, p.Name, fixed)
	} else {
		checkmode(L, mode, "text")
		cl = luaY_parser(L, p.Z, anchor, &p.Buff, &p.Dyd, p.Name, c, p.Tokens)
	}
	L.Top.P = stackPrev(L.Top.P) // restore stack (remove anchor table)
	setclLvalue2s(L, L.Top.P, cl)
	L.Top.P = stackAdvance(L.Top.P, 1)
	lua_assert(int(cl.Nupvalues) == cl.P.Sizeupvalues)
	luaF_initupvals(L, cl)
}

// luaD_protectedparser parses a chunk in protected mode (ldo.c).
func luaD_protectedparser(L *State, z *ZIO, name *byte, mode *byte, tokens *[]SourceToken) TStatus {
	var p SParser
	p.Tokens = tokens
	incnny(L) // cannot yield during parsing
	p.Z = z
	p.Name = name
	p.Mode = mode
	p.Dyd.Actvar.Arr = nil
	p.Dyd.Actvar.Size = 0
	p.Dyd.Gt.Arr = nil
	p.Dyd.Gt.Size = 0
	p.Dyd.Label.Arr = nil
	p.Dyd.Label.Size = 0
	luaZ_initbuffer(&p.Buff)
	status := luaD_pcall(L, f_parser, &p, savestack(L, L.Top.P), int(L.Errfunc))
	luaZ_freebuffer(L, &p.Buff)
	luaM_freearray[Vardesc](L, p.Dyd.Actvar.Arr, p.Dyd.Actvar.Size)
	luaM_freearray[Labeldesc](L, p.Dyd.Gt.Arr, p.Dyd.Gt.Size)
	luaM_freearray[Labeldesc](L, p.Dyd.Label.Arr, p.Dyd.Label.Size)
	decnny(L)
	return status
}

// getGlobalTable gets the registry global table (lapi.c).
func getGlobalTable(L *State, gt *TValue) {
	registry := hvalue(&G(L).LRegistry)
	tag := luaH_getint(registry, LUA_RIDX_GLOBALS, gt)
	_ = tag
	lua_assert(novariant(tag) == LUA_TTABLE)
}

// lua_load loads a chunk (lapi.c lua_load).
func lua_load(L *State, reader Reader, data any, chunkname *byte, mode *byte) int {
	return loadChunk(L, reader, data, chunkname, mode, nil)
}

func loadChunk(L *State, reader Reader, data any, chunkname *byte, mode *byte, tokens *[]SourceToken) int {
	var z ZIO
	var status TStatus
	luaC_checkGC(L)
	if chunkname == nil {
		chunkname = bytePtrFromString("?")
	}
	luaZ_init(L, &z, reader, data)
	status = luaD_protectedparser(L, &z, chunkname, mode, tokens)
	if status == LUA_OK {
		f := clLvalue(s2v(stackPrev(L.Top.P)))
		if f.Nupvalues >= 1 {
			var gt TValue
			getGlobalTable(L, &gt)
			setobj(f.Upvals[0].V.P, &gt)
			luaC_barrier(L, &f.Upvals[0].GCObject, &gt)
		}
	}
	return APIstatus(status)
}

// setclLvalue2s sets a stack slot to a Lua closure.
func setclLvalue2s(L *State, o *StackValue, cl *LClosure) {
	o.Val.Value.W = uintOfPtr(unsafe.Pointer(&cl.ClosureHeader.GCObject))
	o.Val.TT_ = lu_byte(ctb(LUA_VLCL))
}
