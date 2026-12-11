// LuaPort: resources/lua-5.5.1/src/lobject.h
//
// 1:1 port of the Lua 5.5.1 header 'lobject.h'.
// Type definitions for Lua objects: TValue, GCObject, TString, Table,
// Proto, Closure, UpVal, Udata.
//
// Porting convention: Go has no unions, so Value/TValue/Node are tagged
// structs. Semantics are 1:1; byte layout is NOT preserved (no ABI).
// See PORTING.md.

package lua

import "math"
import "unsafe"

// Extra types for collectable non-values.
const (
	LUA_TUPVAL   = LUA_NUMTYPES     // upvalues
	LUA_TPROTO   = LUA_NUMTYPES + 1 // function prototypes
	LUA_TDEADKEY = LUA_NUMTYPES + 2 // removed keys in tables
)

const LUA_TOTALTYPES = LUA_TPROTO + 2

// Tag bits: bits 0-3 actual tag, bits 4-5 variant, bit 6 collectable.
const makevariantShift = 4
const BIT_ISCOLLECTABLE = 1 << 6

// makevariant adds variant bits to a type (C macro); must be usable in
// const expressions, so it is an expression here.
func makevariant(t, v int) int { return t | (v << makevariantShift) }

func ctb(t int) int { return t | BIT_ISCOLLECTABLE }

// ---- Variant tags ---------------------------------------------------------

// Nil
const LUA_VNIL = LUA_TNIL | (0 << makevariantShift)
const LUA_VEMPTY = LUA_TNIL | (1 << makevariantShift)
const LUA_VABSTKEY = LUA_TNIL | (2 << makevariantShift)
const LUA_VNOTABLE = LUA_TNIL | (3 << makevariantShift)

// Boolean
const LUA_VFALSE = LUA_TBOOLEAN | (0 << makevariantShift)
const LUA_VTRUE = LUA_TBOOLEAN | (1 << makevariantShift)

// Thread
const LUA_VTHREAD = LUA_TTHREAD | (0 << makevariantShift)

// Numbers
const LUA_VNUMINT = LUA_TNUMBER | (0 << makevariantShift)
const LUA_VNUMFLT = LUA_TNUMBER | (1 << makevariantShift)

// Strings
const LUA_VSHRSTR = LUA_TSTRING | (0 << makevariantShift)
const LUA_VLNGSTR = LUA_TSTRING | (1 << makevariantShift)

// Light userdata / full userdata
const LUA_VLIGHTUSERDATA = LUA_TLIGHTUSERDATA | (0 << makevariantShift)
const LUA_VUSERDATA = LUA_TUSERDATA | (0 << makevariantShift)

// Prototype
const LUA_VPROTO = LUA_TPROTO | (0 << makevariantShift)

// Upvalue
const LUA_VUPVAL = LUA_TUPVAL | (0 << makevariantShift)

// Functions
const LUA_VLCL = LUA_TFUNCTION | (0 << makevariantShift)
const LUA_VLCF = LUA_TFUNCTION | (1 << makevariantShift)
const LUA_VCCL = LUA_TFUNCTION | (2 << makevariantShift)

// Table
const LUA_VTABLE = LUA_TTABLE | (0 << makevariantShift)

// ---- Common header --------------------------------------------------------

// GCObject is the common header of all collectable objects.
// In C it is: struct GCObject *next; lu_byte tt; lu_byte marked.
// Every collectable struct embeds a GCObject at offset 0.
type GCObject struct {
	Next   *GCObject // next in the list
	TT     lu_byte   // type tag
	Marked lu_byte   // GC marks
}

// ---- Value / TValue -------------------------------------------------------

// Value is the union of all Lua value payloads. It is exactly one machine
// word (8 bytes), matching C's union Value. Payloads are stored as raw bits
// and reinterpreted through typed accessors below (never through unsafe
// pointer casts, so go vet/checkptr stay clean). Light C functions are not
// stored as Go funcs (a func value is two words); they are stored as a stable
// registry ID (see cfuncByID) and resolved on access. The registry is rooted
// on the Go heap so the funcs stay alive even though the ID lives inside
// opaque arena memory.
type Value struct {
	W uint64
}

// TValue is a tagged value.
type TValue struct {
	Value Value
	TT_   lu_byte // tag
}

// Tag helpers (novariant, withvariant, ttype, ttypetag).
func novariant(t lu_byte) int   { return int(t) & 0x0F }
func withvariant(t lu_byte) int { return int(t) & 0x3F }
func ttype(o *TValue) int       { return novariant(o.TT_) }
func ttypetag(o *TValue) int    { return withvariant(o.TT_) }
func rawtt(o *TValue) lu_byte   { return o.TT_ }

// Type tests
func checktag(o *TValue, t int) bool    { return int(rawtt(o)) == t }
func checktype(o *TValue, t int) bool    { return ttype(o) == t }
func iscollectable(o *TValue) bool       { return int(rawtt(o))&BIT_ISCOLLECTABLE != 0 }
func ttistable(o *TValue) bool           { return checktag(o, ctb(LUA_VTABLE)) }
func ttisfunction(o *TValue) bool        { return checktype(o, LUA_TFUNCTION) }
func ttisLclosure(o *TValue) bool        { return checktag(o, ctb(LUA_VLCL)) }
func ttislcf(o *TValue) bool             { return checktag(o, LUA_VLCF) }
func ttisCclosure(o *TValue) bool        { return checktag(o, ctb(LUA_VCCL)) }
func ttisclosure(o *TValue) bool         { return ttisLclosure(o) || ttisCclosure(o) }
func ttisnumber(o *TValue) bool          { return checktype(o, LUA_TNUMBER) }
func ttisfloat(o *TValue) bool           { return checktag(o, LUA_VNUMFLT) }
func ttisinteger(o *TValue) bool         { return checktag(o, LUA_VNUMINT) }
func ttisstring(o *TValue) bool          { return checktype(o, LUA_TSTRING) }
func ttisshrstring(o *TValue) bool       { return checktag(o, ctb(LUA_VSHRSTR)) }
func ttislngstring(o *TValue) bool       { return checktag(o, ctb(LUA_VLNGSTR)) }
func ttisnil(o *TValue) bool             { return checktype(o, LUA_TNIL) }
func ttisstrictnil(o *TValue) bool       { return checktag(o, LUA_VNIL) }
func ttisboolean(o *TValue) bool         { return checktype(o, LUA_TBOOLEAN) }
func ttisfalse(o *TValue) bool           { return checktag(o, LUA_VFALSE) }
func ttistrue(o *TValue) bool            { return checktag(o, LUA_VTRUE) }
func ttislightuserdata(o *TValue) bool   { return checktag(o, LUA_VLIGHTUSERDATA) }
func ttisfulluserdata(o *TValue) bool    { return checktag(o, ctb(LUA_VUSERDATA)) }
func ttisthread(o *TValue) bool          { return checktag(o, ctb(LUA_VTHREAD)) }

// Value accessors. The payload word is reinterpreted via memcpy-style loads
// so the result is always a full typed value (no dangling pointer aliases).
func ivalue(o *TValue) Integer        { return Integer(o.Value.W) }
func fltvalue(o *TValue) Number       { return mathFromBits(o.Value.W) }
func gcvalue(o *TValue) *GCObject     { return (*GCObject)(ptrFromUint(o.Value.W)) }
func pvalue(o *TValue) unsafe.Pointer { return ptrFromUint(o.Value.W) }
func fvalue(o *TValue) CFunction      { return cfuncByID(uint32(o.Value.W)) }

// Set accessors
func setnilvalue(o *TValue)            { o.TT_ = lu_byte(LUA_VNIL) }
func setbfvalue(o *TValue)             { o.TT_ = lu_byte(LUA_VFALSE) }
func setbtvalue(o *TValue)             { o.TT_ = lu_byte(LUA_VTRUE) }
func setfltvalue(o *TValue, x Number)  { o.Value.W = math.Float64bits(x); o.TT_ = lu_byte(LUA_VNUMFLT) }
func setivalue(o *TValue, x Integer)   { o.Value.W = uint64(x); o.TT_ = lu_byte(LUA_VNUMINT) }
func chgfltvalue(o *TValue, x Number)  { lua_assert(ttisfloat(o)); o.Value.W = math.Float64bits(x) }
func chgivalue(o *TValue, x Integer)   { lua_assert(ttisinteger(o)); o.Value.W = uint64(x) }
func setpvalue(o *TValue, x unsafe.Pointer) { o.Value.W = uintOfPtr(x); o.TT_ = lu_byte(LUA_VLIGHTUSERDATA) }
func setfvalue(o *TValue, x CFunction) { o.Value.W = uint64(cfuncID32(x)); o.TT_ = lu_byte(LUA_VLCF) }
func setgcovalue(o *TValue, x *GCObject) {
	o.Value.W = uintOfPtr(unsafe.Pointer(x))
	o.TT_ = lu_byte(ctb(int(x.TT)))
}

// setobj copies (obj2) to (obj1).
func setobj(obj1, obj2 *TValue) {
	obj1.Value = obj2.Value
	obj1.TT_ = obj2.TT_
}

// ---- StackValue / StkId ---------------------------------------------------

// StackValue is a TValue with optional tbclist delta.
type StackValue struct {
	Val   TValue
	Delta uint16
}

type StkId = *StackValue

func s2v(o *StackValue) *TValue { return &o.Val }

// StkIdRel is used during stack reallocation.
type StkIdRel struct {
	P      *StackValue // actual pointer
	Offset int64       // used while stack is being reallocated
}

// ---- String ---------------------------------------------------------------

// Kinds of long strings (stored in shrlen).
const (
	LSTRREG = -1 // regular long string
	LSTRFIX = -2 // fixed external long string
	LSTRMEM = -3 // external long string with deallocation
)

// isextstr tests whether the string is external (long non-regular).
// C macro: isextstr(ts) (ttislngstring(ts) && tsvalue(ts)->shrlen != LSTRREG)
func isextstr(o *TValue) bool {
	return ttislngstring(o) && tsvalue(o).Shrlen != LSTRREG
}

// luaV_flttointeger converts a float to an integer, rounding per mode.
func luaV_flttointeger(n Number, p *Integer, mode int) int {
	f := float64(n)
	f = floorNumber(f)
	if f != n { // not an integral value?
		if mode == F2Ieq {
			return 0 // fails if mode demands integral value
		}
		if mode == F2Iceil {
			f += 1 // convert floor to ceiling
		}
	}
	return lua_numbertointeger(f, p)
}

// luaV_tointegerns converts a value to an integer (no string coercion).
func luaV_tointegerns(o *TValue, p *Integer, mode int) int {
	if ttisfloat(o) {
		return luaV_flttointeger(fltvalue(o), p, mode)
	}
	if ttisinteger(o) {
		*p = ivalue(o)
		return 1
	}
	return 0
}

// lua_numbertointeger converts f to integer if in range.
func lua_numbertointeger(n float64, p *Integer) int {
	minI := float64(LUA_MININTEGER)
	if n >= minI && n < -minI {
		*p = Integer(n)
		return 1
	}
	return 0
}

func floorNumber(n float64) float64 {
	return math.Floor(n)
}

// TString is the header for a string value.
type TString struct {
	GCObject
	Extra    lu_byte // reserved words for short strings; "has hash" for longs
	Shrlen   ls_byte // length for short strings, negative for long strings
	Hash     uint32
	U        TStringUnion
	Contents *byte  // pointer to content in long strings
	FAlloc   Alloc  // deallocation function for external strings
	Ud       any    // user data for external strings
}

type TStringUnion struct {
	Lnglen uint64    // length for long strings
	Hnext  *TString  // linked list for hash table
}

func strisshr(ts *TString) bool { return ts.Shrlen >= 0 }

func getshrstr(ts *TString) *byte {
	// C stores short-string bytes inline at the address of the 'contents'
	// field, overlapping the unused tail of the header.
	return (*byte)(unsafe.Pointer(&ts.Contents))
}
func getlngstr(ts *TString) *byte { return ts.Contents }
func getstr(ts *TString) *byte {
	if strisshr(ts) {
		return getshrstr(ts)
	}
	return getlngstr(ts)
}

func tsslen(ts *TString) uint64 {
	if strisshr(ts) {
		return uint64(ts.Shrlen)
	}
	return ts.U.Lnglen
}

func getlstr(ts *TString, len *uint64) *byte {
	if strisshr(ts) {
		*len = uint64(ts.Shrlen)
		return getshrstr(ts)
	}
	*len = ts.U.Lnglen
	return ts.Contents
}

// ---- Userdata -------------------------------------------------------------

// UValue ensures proper alignment for udata bytes.
type UValue struct {
	UV TValue
	U  lu_mem // LUAI_MAXALIGN
}

// Udata is the header for userdata with user values.
type Udata struct {
	GCObject
	Nuvalue   uint16
	Len       uint64
	Metatable *Table
	GClist    *GCObject
	UV        [1]UValue
}

// Udata0 header for userdata with no user values (size computation only).
type Udata0 struct {
	GCObject
	Nuvalue   uint16
	Len       uint64
	Metatable *Table
	Bindata   lu_mem
}

func udatamemoffset(nuv int) uint64 {
	if nuv == 0 {
		return uint64(unsafe.Offsetof(Udata0{}.Bindata))
	}
	return uint64(unsafe.Offsetof(Udata{}.UV)) + uint64(unsafe.Sizeof(UValue{}))*uint64(nuv)
}

func sizeudata(nuv int, nb uint64) uint64 { return udatamemoffset(nuv) + nb }

// ---- Prototypes -----------------------------------------------------------

type Instruction = l_uint32

type Upvaldesc struct {
	Name    *TString
	Instack lu_byte
	Idx     lu_byte
	Kind    lu_byte
}

type LocVar struct {
	Varname *TString
	Startpc int
	Endpc   int
}

// AbsLineInfo is the C struct AbsLineInfo: two 32-bit ints, laid out on disk
// and in memory as 8 bytes. Keeping the fields int32 lets a fixed-buffer load
// point directly into the dump (C: getaddr(S, n, AbsLineInfo)).
type AbsLineInfo struct {
	Pc   int32
	Line int32
}

const (
	PF_VAHID = 1
	PF_VATAB = 2
	PF_FIXED = 4
)

func isvararg(p *Proto) bool { return p.Flag&(PF_VAHID|PF_VATAB) != 0 }
func needvatab(p *Proto)     { p.Flag |= PF_VATAB }

type Proto struct {
	GCObject
	Numparams       lu_byte
	Flag            lu_byte
	Maxstacksize    lu_byte
	Sizeupvalues    int
	Sizek           int
	Sizecode        int
	Sizelineinfo    int
	Sizep           int
	Sizelocvars     int
	Sizeabslineinfo int
	Linedefined     int
	Lastlinedefined int
	K               *TValue
	Code            *Instruction
	P               **Proto
	Upvalues        *Upvaldesc
	Lineinfo        *ls_byte
	Abslineinfo     *AbsLineInfo
	Locvars         *LocVar
	Source          *TString
	GClist          *GCObject
}

// ---- Functions ------------------------------------------------------------

// UpVal is an upvalue for Lua closures.
type UpVal struct {
	GCObject
	V UpValV
	U UpValU
}

type UpValV struct {
	P      *TValue // points to stack or to its own value
	Offset int64   // used while stack is being reallocated
}

type UpValU struct {
	Next     *UpVal
	Previous **UpVal
	Value    TValue
}

func upisopen(up *UpVal) bool { return up.V.P != &up.U.Value }

// ClosureHeader
type ClosureHeader struct {
	GCObject
	Nupvalues lu_byte
	GClist    *GCObject
}

type CClosure struct {
	ClosureHeader
	F       CFunction
	Upvalue [1]TValue
}

type LClosure struct {
	ClosureHeader
	P      *Proto
	Upvals [1]*UpVal
}

type Closure struct {
	C CClosure
	L LClosure
}

// ---- Tables ---------------------------------------------------------------

// Node is a pack of a TValue plus key fields.
type Node struct {
	IVal   TValue // value
	KeyTT  lu_byte // key type
	Next   int    // for chaining
	KeyVal Value  // key value
}

func gnode(t *Table, i int) *Node   { return &t.Node[i] }
func gval(n *Node) *TValue          { return &n.IVal }
func gnext(n *Node) int     { return n.Next }
func setgnext(n *Node, v int) { n.Next = v }
func keytt(n *Node) lu_byte         { return n.KeyTT }
func keyval(n *Node) Value          { return n.KeyVal }
func setnilkey(n *Node)             { n.KeyTT = lu_byte(LUA_TNIL) }
func keyisnil(n *Node) bool         { return n.KeyTT == lu_byte(LUA_TNIL) }
func keyisinteger(n *Node) bool     { return n.KeyTT == lu_byte(LUA_VNUMINT) }
func keyival(n *Node) Integer       { return Integer(n.KeyVal.W) }
func keyisshrstr(n *Node) bool      { return n.KeyTT == lu_byte(ctb(LUA_VSHRSTR)) }
func keystrval(n *Node) *TString    { return (*TString)(ptrFromUint(n.KeyVal.W)) }

type Table struct {
	GCObject
	Flags     lu_byte
	Lsizenode lu_byte
	Asize     uint32
	Array     *Value
	Node      []Node
	Metatable *Table
	GClist    *GCObject
}

func sizenode(t *Table) uint32    { return 1 << t.Lsizenode }
func isdummy(t *Table) bool       { return t.Flags&(1<<6) != 0 }
func setnodummy(t *Table)         { t.Flags &^= lu_byte(1<<6) }
func setdummy(t *Table)           { t.Flags |= lu_byte(1 << 6) }
func lmod(s, size uint32) uint32  { return s & (size - 1) }
func twoto(x uint32) uint32       { return 1 << x }

// ---- GC parameter encoding (luaO_codeparam / luaO_applyparam) --------------

// luaO_codeparam encodes a percentage as a floating-point byte (eeeexxxx).
func luaO_codeparam(p uint32) lu_byte {
	if p >= (uint32(0x1F)<<(0xF-7-1))*100 {
		return 0xFF // maximum value
	}
	p = (p*128 + 99) / 100 // round up the division
	if p < 0x10 {           // subnormal number?
		return lu_byte(p)
	}
	log := uint32(luaO_ceillog2(p+1)) - 5
	return lu_byte(((p >> log) - 0x10) | ((log + 1) << 4))
}

// luaO_applyparam applies a percentage byte to x.
func luaO_applyparam(p lu_byte, x l_mem) l_mem {
	m := int(p & 0xF)
	e := int(p >> 4)
	if e > 0 { // normalized?
		e--
		m += 0x10 // correct mantissa; maximum value is 0x1F
	}
	e -= 7 // correct excess-7
	if e >= 0 {
		if x < (MAX_LMEM/int64(0x1F))>>uint(e) { // no overflow?
			return (x * l_mem(m)) << uint(e)
		}
		return MAX_LMEM // real overflow
	}
	e = -e
	if x < MAX_LMEM/int64(0x1F) { // multiplication cannot overflow?
		return (x * l_mem(m)) >> uint(e) // multiplying first gives more precision
	}
	if (x>>uint(e)) < MAX_LMEM/int64(0x1F) { // cannot overflow after shift?
		return (x >> uint(e)) * l_mem(m)
	}
	return MAX_LMEM // real overflow
}

// luaO_ceillog2 computes ceil(log2(x)) for x >= 1.
func luaO_ceillog2(x uint32) lu_byte {
	var r lu_byte
	for x > 1 {
		x = (x + 1) / 2
		r++
	}
	return r
}
