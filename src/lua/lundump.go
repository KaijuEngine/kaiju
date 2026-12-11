// LuaPort: resources/lua-5.5.1/src/lundump.c
//
// 1:1 port of the Lua 5.5.1 precompiled-chunk reader (luaU_undump).
//
// See PORTING.md for the porting plan and conventions.

package lua

import "unsafe"

const LUAC_DATA = "\x19\x93\r\n\x1a\n"

const LUAC_INT = -0x5678
const LUAC_INST = 0x12345678
const LUAC_NUM = Number(-370.5)

const LUAC_VERSION = LUA_VERSION_MAJOR_N*16 + LUA_VERSION_MINOR_N

const LUAC_FORMAT = 0

// LoadState is the Go port of the LoadState struct.
type LoadState struct {
	L      *State
	Z      *ZIO
	Name   *byte
	H      *Table // list for string reuse
	Offset uint64
	Nstr   Unsigned
	Fixed  lu_byte
}

// error raises a syntax error "bad binary format".
func error_(S *LoadState, why *byte) {
	luaO_pushfstring(S.L, bytePtrFromString("%s: bad binary format (%s)"), S.Name, why)
	luaD_throw(S.L, LUA_ERRSYNTAX)
}

func loadBlock(S *LoadState, b unsafe.Pointer, size uint64) {
	if luaZ_read(S.Z, (*byte)(b), size) != 0 {
		error_(S, bytePtrFromString("truncated chunk"))
	}
	S.Offset += size
}

func loadAlign(S *LoadState, align uint) {
	padding := uint(S.Offset % uint64(align))
	if padding != 0 {
		var paddingContent Integer
		loadBlock(S, unsafe.Pointer(&paddingContent), uint64(padding))
	}
}

func getaddr(S *LoadState, size uint64) unsafe.Pointer {
	block := luaZ_getaddr(S.Z, size)
	S.Offset += size
	if block == nil {
		error_(S, bytePtrFromString("truncated fixed buffer"))
	}
	return block
}

func loadByte(S *LoadState) lu_byte {
	b := zgetc(S.Z)
	if b == EOZ {
		error_(S, bytePtrFromString("truncated chunk"))
	}
	S.Offset++
	return lu_byte(b)
}

func loadVarint(S *LoadState, limit Unsigned) Unsigned {
	x := Unsigned(0)
	limit >>= 7
	var b int
	for {
		b = int(loadByte(S))
		if x > limit {
			error_(S, bytePtrFromString("integer overflow"))
		}
		x = (x << 7) | Unsigned(b&0x7f)
		if b&0x80 == 0 {
			break
		}
	}
	return x
}

func loadSize(S *LoadState) uint64 {
	return uint64(loadVarint(S, MAX_SIZE))
}

func loadInt(S *LoadState) int {
	return int(loadVarint(S, Unsigned(^uint(0)>>1)))
}

func loadNumber(S *LoadState) Number {
	var x Number
	loadVar(S, unsafe.Pointer(&x), unsafe.Sizeof(x))
	return x
}

func loadInteger(S *LoadState) Integer {
	cx := loadVarint(S, LUA_MAXUNSIGNED)
	if cx&1 != 0 {
		return Integer(^(cx >> 1))
	}
	return Integer(cx >> 1)
}

// loadString loads a nullable string into slot 'sl' from prototype 'p'.
func loadString(S *LoadState, p *Proto, sl **TString) {
	L := S.L
	var ts *TString
	var sv TValue
	size := loadSize(S)
	if size == 0 { // previously saved string?
		idx := loadVarint(S, LUA_MAXUNSIGNED)
		var stv TValue
		if idx == 0 { // no string?
			lua_assert(*sl == nil)
			return
		}
		if novariant(luaH_getint(S.H, castLuaU2S(idx), &stv)) != LUA_TSTRING {
			error_(S, bytePtrFromString("invalid string index"))
		}
		*sl = tsvalue(&stv)
		ts = *sl
		luaC_objbarrier(L, &p.GCObject, &ts.GCObject)
		return
	}
	size--
	if size <= LUAI_MAXSHORTLEN { // short string?
		var buff [LUAI_MAXSHORTLEN + 1]byte
		loadBlock(S, unsafe.Pointer(&buff[0]), size+1)
		ts = luaS_newlstr(L, (*byte)(unsafe.Pointer(&buff[0])), size)
		*sl = ts
		luaC_objbarrier(L, &p.GCObject, &ts.GCObject)
	} else if S.Fixed != 0 { // for a fixed buffer, use a fixed string
		s := getaddr(S, size+1)
		ts = luaS_newextlstr(L, (*byte)(s), size, nil, nil)
		*sl = ts
		luaC_objbarrier(L, &p.GCObject, &ts.GCObject)
	} else { // create internal copy
		ts = luaS_createlngstrobj(L, size)
		*sl = ts
		luaC_objbarrier(L, &p.GCObject, &ts.GCObject)
		loadBlock(S, unsafe.Pointer(getlngstr(ts)), size+1)
	}
	S.Nstr++
	setsvalue(L, &sv, ts)
	luaH_setint(L, S.H, castLuaU2S(S.Nstr), &sv)
	luaC_objbarrierback(L, obj2gco(&S.H.GCObject), &ts.GCObject)
}

func loadCode(S *LoadState, f *Proto) {
	n := loadInt(S)
	loadAlign(S, uint(unsafe.Sizeof(Instruction(0))))
	if S.Fixed != 0 {
		f.Code = (*Instruction)(getaddr(S, uint64(n)*uint64(unsafe.Sizeof(Instruction(0)))))
		f.Sizecode = n
	} else {
		f.Code = luaM_newvectorchecked[Instruction](S.L, n)
		f.Sizecode = n
		loadBlock(S, unsafe.Pointer(f.Code), uint64(n)*uint64(unsafe.Sizeof(Instruction(0))))
	}
}

func loadConstants(S *LoadState, f *Proto) {
	n := loadInt(S)
	f.K = luaM_newvectorchecked[TValue](S.L, n)
	f.Sizek = n
	for i := 0; i < n; i++ {
		setnilvalue(&protoK(f)[i])
	}
	for i := 0; i < n; i++ {
		o := &protoK(f)[i]
		t := int(loadByte(S))
		switch t {
		case LUA_VNIL:
			setnilvalue(o)
		case LUA_VFALSE:
			setbfvalue(o)
		case LUA_VTRUE:
			setbtvalue(o)
		case LUA_VNUMFLT:
			setfltvalue(o, loadNumber(S))
		case LUA_VNUMINT:
			setivalue(o, loadInteger(S))
		case LUA_VSHRSTR, LUA_VLNGSTR:
			lua_assert(f.Source == nil)
			loadString(S, f, &f.Source)
			if f.Source == nil {
				error_(S, bytePtrFromString("bad format for constant string"))
			}
			setsvalue(S.L, o, f.Source)
			f.Source = nil
		default:
			error_(S, bytePtrFromString("invalid constant"))
		}
	}
}

func loadProtos(S *LoadState, f *Proto) {
	n := loadInt(S)
	f.P = luaM_newvectorchecked[*Proto](S.L, n)
	f.Sizep = n
	for i := 0; i < n; i++ {
		protoP(f)[i] = nil
	}
	for i := 0; i < n; i++ {
		protoP(f)[i] = luaF_newproto(S.L)
		luaC_objbarrier(S.L, &f.GCObject, &protoP(f)[i].GCObject)
		loadFunction(S, protoP(f)[i])
	}
}

func loadUpvalues(S *LoadState, f *Proto) {
	n := loadInt(S)
	f.Upvalues = luaM_newvectorchecked[Upvaldesc](S.L, n)
	f.Sizeupvalues = n
	for i := 0; i < n; i++ {
		protoUpvalues(f)[i].Name = nil
	}
	for i := 0; i < n; i++ {
		protoUpvalues(f)[i].Instack = loadByte(S)
		protoUpvalues(f)[i].Idx = loadByte(S)
		protoUpvalues(f)[i].Kind = loadByte(S)
	}
}

func loadDebug(S *LoadState, f *Proto) {
	n := loadInt(S)
	if S.Fixed != 0 {
		f.Lineinfo = (*ls_byte)(getaddr(S, uint64(n)))
		f.Sizelineinfo = n
	} else {
		f.Lineinfo = luaM_newvectorchecked[ls_byte](S.L, n)
		f.Sizelineinfo = n
		loadBlock(S, unsafe.Pointer(f.Lineinfo), uint64(n))
	}
	n = loadInt(S)
	if n > 0 {
		// C: loadAlign(S, sizeof(int)); AbsLineInfo is two C ints (4 bytes
		// each), 8 bytes total, so the Go struct matches the disk layout.
		loadAlign(S, uint(cIntSize))
		if S.Fixed != 0 {
			f.Abslineinfo = (*AbsLineInfo)(getaddr(S, uint64(n)*uint64(unsafe.Sizeof(AbsLineInfo{}))))
			f.Sizeabslineinfo = n
		} else {
			f.Abslineinfo = luaM_newvectorchecked[AbsLineInfo](S.L, n)
			f.Sizeabslineinfo = n
			loadBlock(S, unsafe.Pointer(f.Abslineinfo), uint64(n)*uint64(unsafe.Sizeof(AbsLineInfo{})))
		}
	}
	n = loadInt(S)
	f.Locvars = luaM_newvectorchecked[LocVar](S.L, n)
	f.Sizelocvars = n
	for i := 0; i < n; i++ {
		protoLocvars(f)[i].Varname = nil
	}
	for i := 0; i < n; i++ {
		loadString(S, f, &protoLocvars(f)[i].Varname)
		protoLocvars(f)[i].Startpc = loadInt(S)
		protoLocvars(f)[i].Endpc = loadInt(S)
	}
	n = loadInt(S)
	if n != 0 { // does it have debug information?
		n = f.Sizeupvalues // must be this many
	}
	for i := 0; i < n; i++ {
		loadString(S, f, &protoUpvalues(f)[i].Name)
	}
}

func loadFunction(S *LoadState, f *Proto) {
	f.Linedefined = loadInt(S)
	f.Lastlinedefined = loadInt(S)
	f.Numparams = loadByte(S)
	f.Flag = lu_byte(int(loadByte(S)) &^ PF_FIXED)
	if S.Fixed != 0 {
		f.Flag |= PF_FIXED
	}
	f.Maxstacksize = loadByte(S)
	loadCode(S, f)
	loadConstants(S, f)
	loadUpvalues(S, f)
	loadProtos(S, f)
	loadString(S, f, &f.Source)
	loadDebug(S, f)
}

func checkliteral(S *LoadState, s string, msg string) {
	buffSize := len(LUA_SIGNATURE) + len(LUAC_DATA)
	buff := make([]byte, buffSize)
	loadBlock(S, unsafe.Pointer(&buff[0]), uint64(len(s)))
	if string(buff[:len(s)]) != s {
		error_(S, bytePtrFromString(msg))
	}
}

func numerror(S *LoadState, what string, tname string) {
	msg := luaO_pushfstring(S.L, bytePtrFromString("%s %s mismatch"), bytePtrFromString(tname), bytePtrFromString(what))
	error_(S, msg)
}

func checknumsize(S *LoadState, size int, tname string) {
	if size != int(loadByte(S)) {
		numerror(S, "size", tname)
	}
}

func checknumformat(S *LoadState, eq bool, tname string) {
	if !eq {
		numerror(S, "format", tname)
	}
}

// checknum checks a header number.
func checknum(S *LoadState, value any, tname string) {
	switch v := value.(type) {
	case int32:
		checknumsize(S, cIntSize, tname)
		var x int32
		loadVar(S, unsafe.Pointer(&x), unsafe.Sizeof(x))
		checknumformat(S, x == v, tname)
	case Instruction:
		checknumsize(S, int(unsafe.Sizeof(Instruction(0))), tname)
		var x Instruction
		loadVar(S, unsafe.Pointer(&x), unsafe.Sizeof(x))
		checknumformat(S, x == v, tname)
	case Integer:
		checknumsize(S, int(unsafe.Sizeof(Integer(0))), tname)
		var x Integer
		loadVar(S, unsafe.Pointer(&x), unsafe.Sizeof(x))
		checknumformat(S, x == v, tname)
	case Number:
		checknumsize(S, int(unsafe.Sizeof(Number(0))), tname)
		var x Number
		loadVar(S, unsafe.Pointer(&x), unsafe.Sizeof(x))
		checknumformat(S, x == v, tname)
	}
}

func checkHeader(S *LoadState) {
	// skip 1st char (already read and checked)
	checkliteral(S, LUA_SIGNATURE[1:], "not a binary chunk")
	if loadByte(S) != lu_byte(LUAC_VERSION) {
		error_(S, bytePtrFromString("version mismatch"))
	}
	if loadByte(S) != lu_byte(LUAC_FORMAT) {
		error_(S, bytePtrFromString("format mismatch"))
	}
	checkliteral(S, LUAC_DATA, "corrupted chunk")
	checknum(S, int32(LUAC_INT), "int")
	checknum(S, Instruction(LUAC_INST), "instruction")
	checknum(S, Integer(LUAC_INT), "Lua integer")
	checknum(S, Number(LUAC_NUM), "Lua number")
}

// luaU_undump loads a precompiled chunk.
func luaU_undump(L *State, Z *ZIO, anchor *Table, name *byte, fixed int) *LClosure {
	S := &LoadState{}
	if *name == '@' || *name == '=' {
		name = (*byte)(unsafe.Add(unsafe.Pointer(name), 1))
	} else if *name == byte(LUA_SIGNATURE[0]) {
		name = bytePtrFromString("binary string")
	}
	S.Name = name
	S.L = L
	S.Z = Z
	S.Fixed = lu_byte(fixed)
	S.Offset = 1 // fist byte was already read
	checkHeader(S)
	S.H = anchor
	S.Nstr = 0
	cl := luaF_newLclosure(L, int(loadByte(S)))
	luaD_anchorobj(L, anchor, obj2gco(&cl.ClosureHeader.GCObject))
	cl.P = luaF_newproto(L)
	luaC_objbarrier(L, &cl.ClosureHeader.GCObject, &cl.P.GCObject)
	loadFunction(S, cl.P)
	if int(cl.Nupvalues) != cl.P.Sizeupvalues {
		error_(S, bytePtrFromString("corrupted chunk"))
	}
	luai_verifycode(L, cl.P)
	return cl
}

func luai_verifycode(L *State, f *Proto) {}

func loadVar(S *LoadState, x unsafe.Pointer, elemSize uintptr) {
	loadBlock(S, x, uint64(elemSize))
}

// setsvalue2n sets a string to a 'new object' (no liveness check).
func setsvalue2n(L *State, obj, x *TValue) {
	_ = L
	setobj(obj, x)
}
