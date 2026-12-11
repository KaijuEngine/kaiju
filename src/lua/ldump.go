// LuaPort: resources/lua-5.5.1/src/ldump.c
//
// 1:1 port of the Lua 5.5.1 precompiled-chunk writer (luaU_dump).
// Format is byte-exact with C luac output.
//
// See PORTING.md for the porting plan and conventions.

package lua

import "unsafe"

// DumpState is the Go port of the DumpState struct.
type DumpState struct {
	L      *State
	Writer Writer
	Data   any
	Offset uint64
	Strip  int
	Status int
	H      *Table // table to track saved strings
	Nstr   Unsigned
}

// luaU_dump dumps a Lua function as precompiled chunk.
func luaU_dump(L *State, f *Proto, w Writer, data any, strip int) int {
	D := &DumpState{}
	D.H = luaH_new(L) // aux. table to keep strings already dumped
	sethvalue2s(L, L.Top.P, D.H)
	L.Top.P = stackAdvance(L.Top.P, 1)
	D.L = L
	D.Writer = w
	D.Offset = 0
	D.Data = data
	D.Strip = strip
	D.Status = 0
	D.Nstr = 0
	dumpHeader(D)
	dumpByte(D, f.Sizeupvalues)
	dumpFunction(D, f)
	dumpBlock(D, nil, 0) // signal end of dump
	return D.Status
}

// dumpBlock writes a block of memory (the final NULL call signals end).
func dumpBlock(D *DumpState, b unsafe.Pointer, size uint64) {
	if D.Status == 0 { // do not write anything after an error
		lua_unlock(D.L)
		D.Status = D.Writer(D.L, b, uintptr(size), D.Data)
		lua_lock(D.L)
		D.Offset += size
	}
}

// dumpAlign dumps enough zeros for alignment.
func dumpAlign(D *DumpState, align uint) {
	padding := uint(D.Offset % uint64(align))
	if padding != 0 { // padding == align means no padding
		var paddingContent Integer = 0
		dumpBlock(D, unsafe.Pointer(&paddingContent), uint64(padding))
	}
}

// dumpByte dumps one byte.
func dumpByte(D *DumpState, y int) {
	x := lu_byte(y)
	dumpVar(D, unsafe.Pointer(&x), unsafe.Sizeof(x))
}

// dumpVarint dumps an unsigned integer using MSB Varint encoding.
func dumpVarint(D *DumpState, x Unsigned) {
	const DIBS = (64 + 6) / 7
	var buff [DIBS]lu_byte
	n := 1
	buff[DIBS-1] = lu_byte(x & 0x7f)
	for {
		x >>= 7
		if x == 0 {
			break
		}
		buff[DIBS-(n+1)] = lu_byte((x & 0x7f) | 0x80)
		n++
	}
	dumpVector(D, unsafe.Pointer(&buff[DIBS-n]), uint64(n), unsafe.Sizeof(lu_byte(0)))
}

func dumpSize(D *DumpState, sz uint64) { dumpVarint(D, Unsigned(sz)) }

func dumpInt(D *DumpState, x int) {
	lua_assert(x >= 0)
	dumpVarint(D, Unsigned(x))
}

func dumpNumber(D *DumpState, x Number) { dumpVar(D, unsafe.Pointer(&x), unsafe.Sizeof(x)) }

// dumpInteger dumps a signed integer (zigzag varint).
func dumpInteger(D *DumpState, x Integer) {
	var cx Unsigned
	if x >= 0 {
		cx = 2 * Unsigned(x)
	} else {
		cx = 2*^Unsigned(x) + 1
	}
	dumpVarint(D, cx)
}

// dumpString dumps a string (or references a saved string).
func dumpString(D *DumpState, ts *TString) {
	if ts == nil {
		dumpVarint(D, 0) // will "reuse" NULL
		dumpVarint(D, 0) // special index for NULL
		return
	}
	var idx TValue
	tag := luaH_getstr(D.H, ts, &idx)
	if !tagisempty(tag) { // string already saved?
		dumpVarint(D, 0)
		dumpVarint(D, castLuaS2U(ivalue(&idx))) // index of saved string
		return
	}
	var key, value TValue
	var size uint64
	s := getlstr(ts, &size)
	dumpSize(D, size+1)
	dumpVector(D, unsafe.Pointer(s), size+1, 1) // include ending '\0'
	D.Nstr++
	setsvalue(D.L, &key, ts)
	setivalue(&value, castLuaU2S(D.Nstr))
	luaH_set(D.L, D.H, &key, &value)
}

func dumpCode(D *DumpState, f *Proto) {
	dumpInt(D, f.Sizecode)
	dumpAlign(D, uint(unsafe.Sizeof(Instruction(0))))
	lua_assert(f.Code != nil)
	dumpVector(D, unsafe.Pointer(f.Code), uint64(f.Sizecode), unsafe.Sizeof(Instruction(0)))
}

func dumpConstants(D *DumpState, f *Proto) {
	n := f.Sizek
	dumpInt(D, n)
	for i := 0; i < n; i++ {
		o := &protoK(f)[i]
		tt := ttypetag(o)
		dumpByte(D, tt)
		switch tt {
		case LUA_VNUMFLT:
			dumpNumber(D, fltvalue(o))
		case LUA_VNUMINT:
			dumpInteger(D, ivalue(o))
		case LUA_VSHRSTR, LUA_VLNGSTR:
			dumpString(D, tsvalue(o))
		default:
			lua_assert(tt == LUA_VNIL || tt == LUA_VFALSE || tt == LUA_VTRUE)
		}
	}
}

func dumpProtos(D *DumpState, f *Proto) {
	n := f.Sizep
	dumpInt(D, n)
	for i := 0; i < n; i++ {
		dumpFunction(D, protoP(f)[i])
	}
}

func dumpUpvalues(D *DumpState, f *Proto) {
	n := f.Sizeupvalues
	dumpInt(D, n)
	for i := 0; i < n; i++ {
		uv := protoUpvalues(f)[i]
		dumpByte(D, int(uv.Instack))
		dumpByte(D, int(uv.Idx))
		dumpByte(D, int(uv.Kind))
	}
}

func dumpDebug(D *DumpState, f *Proto) {
	var n int
	if D.Strip != 0 {
		n = 0
	} else {
		n = f.Sizelineinfo
	}
	dumpInt(D, n)
	if f.Lineinfo != nil {
		dumpVector(D, unsafe.Pointer(f.Lineinfo), uint64(n), unsafe.Sizeof(ls_byte(0)))
	}
	if D.Strip != 0 {
		n = 0
	} else {
		n = f.Sizeabslineinfo
	}
	dumpInt(D, n)
	if n > 0 {
		// C: dumpAlign(D, sizeof(int)) then dumpVector(D, f->abslineinfo, n);
		// AbsLineInfo is two C ints (4 bytes each on the baseline); Go's int
		// is 8 bytes, so encode each field as a 32-bit C int on disk.
		dumpAlign(D, uint(cIntSize))
		for i := 0; i < n; i++ {
			var buf [2]int32
			buf[0] = int32(protoAbslineinfo(f)[i].Pc)
			buf[1] = int32(protoAbslineinfo(f)[i].Line)
			dumpBlock(D, unsafe.Pointer(&buf[0]), uint64(unsafe.Sizeof(buf)))
		}
	}
	if D.Strip != 0 {
		n = 0
	} else {
		n = f.Sizelocvars
	}
	dumpInt(D, n)
	for i := 0; i < n; i++ {
		dumpString(D, protoLocvars(f)[i].Varname)
		dumpInt(D, protoLocvars(f)[i].Startpc)
		dumpInt(D, protoLocvars(f)[i].Endpc)
	}
	if D.Strip != 0 {
		n = 0
	} else {
		n = f.Sizeupvalues
	}
	dumpInt(D, n)
	for i := 0; i < n; i++ {
		dumpString(D, protoUpvalues(f)[i].Name)
	}
}

func dumpFunction(D *DumpState, f *Proto) {
	dumpInt(D, f.Linedefined)
	dumpInt(D, f.Lastlinedefined)
	dumpByte(D, int(f.Numparams))
	dumpByte(D, int(f.Flag))
	dumpByte(D, int(f.Maxstacksize))
	dumpCode(D, f)
	dumpConstants(D, f)
	dumpUpvalues(D, f)
	dumpProtos(D, f)
	if D.Strip != 0 {
		dumpString(D, nil)
	} else {
		dumpString(D, f.Source)
	}
	dumpDebug(D, f)
}

// dumpHeader dumps the chunk header.
// cIntSize is the size of C 'int' on the baseline build (4 bytes). The Go
// port keeps 8-byte Go ints internally but the on-disk chunk format must
// match the C build exactly.
const cIntSize = 4

func dumpHeader(D *DumpState) {
	dumpLiteral(D, LUA_SIGNATURE)
	dumpByte(D, LUAC_VERSION)
	dumpByte(D, LUAC_FORMAT)
	dumpLiteral(D, LUAC_DATA)
	dumpNumInfo(D, int32(0), int32(LUAC_INT))
	dumpNumInfo(D, Instruction(0), LUAC_INST)
	dumpNumInfo(D, Integer(0), LUAC_INT)
	dumpNumInfo(D, Number(0), LUAC_NUM)
}

// dumpNumInfo dumps a type-size byte + RAW fixed-size value (dumpVar of
// sizeof(tvar)); NOT a varint. C: dumpNumInfo(D, tvar, value).
func dumpNumInfo[T any](D *DumpState, tvar T, value T) {
	dumpByte(D, int(unsafe.Sizeof(tvar)))
	dumpVar(D, unsafe.Pointer(&value), unsafe.Sizeof(value))
}

// dumpVector dumps an array of elements with a known byte size.
func dumpVector(D *DumpState, v unsafe.Pointer, n uint64, elemSize uintptr) {
	dumpBlock(D, v, n*uint64(elemSize))
}

func dumpVar(D *DumpState, x unsafe.Pointer, elemSize uintptr) {
	dumpBlock(D, x, uint64(elemSize))
}

func dumpLiteral(D *DumpState, s string) {
	dumpBlock(D, unsafe.Pointer(&([]byte(s))[0]), uint64(len(s)))
}
