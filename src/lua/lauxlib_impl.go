// LuaPort: resources/lua-5.5.1/src/lauxlib.c (implementation)
//
// 1:1 port of the Lua 5.5.1 auxiliary library: traceback, error-report
// functions, argument checks, generic buffer system, reference system, load
// functions, metatable helpers, requiref, gsub, makeseed, newstate.
//
// See PORTING.md for the porting plan and conventions.

package lua

import (
	"fmt"
	"log/slog"
	"os"
	"strings"
	"sync"
	"time"
	"unsafe"
)

// ---- String helpers --------------------------------------------------------

// bytesToString converts a *byte buffer of exactly n bytes to a Go string.
func bytesToString(p *byte, n uint64) string {
	if n == 0 || p == nil {
		return ""
	}
	return string(unsafe.Slice(p, int(n)))
}

// goString returns the C string (zero-terminated) as a Go string.
func goString(p *byte) string {
	if p == nil {
		return ""
	}
	return bytesToString(p, cstrlen(p))
}

// stringBytesPtr returns the address of a Go string's bytes (for reading).
func stringBytesPtr(s string) *byte {
	return bytePtrFromString(s)
}

// strspnGo returns the length of the initial segment of s consisting of
// chars in the set (C strspn).
func strspnGo(s *byte, set *byte) uint64 {
	i := uint64(0)
	for {
		c := byteAt(s, int(i))
		if c == 0 || strchrGo(set, c) == nil {
			return i
		}
		i++
	}
}

// strstrGo finds the first occurrence of needle in haystack (C strstr).
func strstrGo(haystack *byte, needle *byte) *byte {
	if needle == nil || byteAt(needle, 0) == 0 {
		return haystack
	}
	hl := int(cstrlen(haystack))
	nl := int(cstrlen(needle))
	if nl > hl {
		return nil
	}
	h := bytesToString(haystack, uint64(hl))
	n := bytesToString(needle, uint64(nl))
	for i := 0; i+nl <= hl; i++ {
		if h[i:i+nl] == n {
			return (*byte)(unsafe.Add(unsafe.Pointer(haystack), i))
		}
	}
	return nil
}

// ---- Traceback -------------------------------------------------------------

const (
	LEVELS1 = 10
	LEVELS2 = 11
)

// findfield searches for 'objidx' in the table at index -1 (lauxlib.c).
func findfield(L *State, objidx, level int) int {
	if level == 0 || Type(L, -1) != LUA_TTABLE {
		return 0
	}
	PushNil(L)
	for Next(L, -2) != 0 {
		if Type(L, -2) == LUA_TSTRING {
			if RawEqual(L, objidx, -1) != 0 {
				Pop(L, 1)
				return 1
			} else if findfield(L, objidx, level-1) != 0 {
				PushString(L, bytePtrFromString("."))
				Replace(L, -3)
				Concat(L, 3)
				return 1
			}
		}
		Pop(L, 1)
	}
	return 0
}

// Replace is lua_replace (lua_copy + lua_pop).
func Replace(L *State, idx int) {
	Copy(L, -1, idx)
	Pop(L, 1)
}

// pushglobalfuncname searches loaded modules for a name for a function.
func pushglobalfuncname(L *State, ar *Debug) int {
	top := GetTop(L)
	GetInfo(L, "f", ar)
	GetField(L, LUA_REGISTRYINDEX, bytePtrFromString(LUA_LOADED_TABLE))
	LuaL_CheckStackStr(L, 6, "not enough stack")
	if findfield(L, top+1, 2) != 0 {
		name := goString(ToLString(L, -1, nil))
		if len(name) >= 3 && name[:3] == "_G." {
			PushString(L, bytePtrFromString(name[3:]))
			Remove(L, -2)
		}
		Copy(L, -1, top+1)
		SetTop(L, top+1)
		return 1
	}
	SetTop(L, top)
	return 0
}

// pushfuncname pushes a name for a function in a traceback (lauxlib.c).
func pushfuncname(L *State, ar *Debug) {
	if len(ar.Namewhat) != 0 {
		PushFString(L, bytePtrFromString("%s '%s'"), bytePtrFromString(ar.Namewhat), bytePtrFromString(ar.Name))
	} else if len(ar.What) > 0 && ar.What[0] == 'm' { // C: *ar->what == 'm' ("main")
		PushString(L, bytePtrFromString("main chunk"))
	} else if pushglobalfuncname(L, ar) != 0 {
		PushFString(L, bytePtrFromString("function '%s'"), ToLString(L, -1, nil))
		Remove(L, -2)
	} else if len(ar.What) == 0 || ar.What[0] != 'C' { // C: *ar->what != 'C'
		PushFString(L, bytePtrFromString("function <%s:%d>"), bytePtrFromString(shortSrcString(ar)), ar.Linedefined)
	} else {
		PushString(L, bytePtrFromString("?"))
	}
}

// shortSrcString returns ar.ShortSrc as a Go string.
func shortSrcString(ar *Debug) string {
	// ShortSrc is a C string within a fixed array.
	var end int = 0
	for i := 0; i < len(ar.ShortSrc); i++ {
		if ar.ShortSrc[i] == 0 {
			end = i
			break
		}
		end = i + 1
	}
	return string(ar.ShortSrc[:end])
}

// lastlevel finds an upper bound for stack levels (lauxlib.c).
func lastlevel(L *State) int {
	var ar Debug
	li, le := 1, 1
	for GetStack(L, le, &ar) != 0 {
		li = le
		le *= 2
	}
	for li < le {
		m := (li + le) / 2
		if GetStack(L, m, &ar) != 0 {
			li = m + 1
		} else {
			le = m
		}
	}
	return le - 1
}

// GetStack is lua_getstack (debug API).
func GetStack(L *State, level int, ar *Debug) int {
	return getstack(L, level, ar)
}

// GetInfo is lua_getinfo (debug API).
func GetInfo(L *State, what string, ar *Debug) int {
	return getinfo(L, what, ar)
}

// LuaL_Traceback is luaL_traceback.
func LuaL_Traceback(L, L1 *State, msg *byte, level int) {
	var b LuaL_Buffer
	var ar Debug
	last := lastlevel(L1)
	limit2show := -1
	if last-level > LEVELS1+LEVELS2 {
		limit2show = LEVELS1
	}
	LuaL_BuffInit(L, &b)
	if msg != nil {
		LuaL_AddString(&b, msg)
		LuaL_AddChar(&b, '\n')
	}
	LuaL_AddString(&b, bytePtrFromString("stack traceback:"))
	for GetStack(L1, level, &ar) != 0 {
		// C: while (lua_getstack(L1, level++, &ar)) — 'level' is incremented
		// as part of the condition, so the body uses the already-incremented
		// value (the skip computation depends on it).
		level++
		// C: if (limit2show-- == 0)
		prev := limit2show
		limit2show--
		if prev == 0 { // too many levels?
			n := last - level - LEVELS2 + 1 // number of levels to skip
			PushFString(L, bytePtrFromString("\n\t...\t(skipping %d levels)"), Integer(n))
			LuaL_AddValue(&b) // add warning about skip
			level += n        // and skip to last levels
		} else {
			GetInfo(L1, "Slnt", &ar)
			if ar.Currentline <= 0 {
				PushFString(L, bytePtrFromString("\n\t%s: in "), bytePtrFromString(shortSrcString(&ar)))
			} else {
				PushFString(L, bytePtrFromString("\n\t%s:%d: in "), bytePtrFromString(shortSrcString(&ar)), Integer(ar.Currentline))
			}
			LuaL_AddValue(&b)
			pushfuncname(L, &ar)
			LuaL_AddValue(&b)
			if ar.Istailcall != 0 {
				LuaL_AddString(&b, bytePtrFromString("\n\t(...tail calls...)"))
			}
		}
	}
	LuaL_PushResult(&b)
}

// ---- Error-report functions ------------------------------------------------

// LuaL_ArgError is luaL_argerror.
func LuaL_ArgError(L *State, arg int, extramsg *byte) int {
	var ar Debug
	var argword *byte
	if GetStack(L, 0, &ar) == 0 {
		return LuaL_Error(L, bytePtrFromString("bad argument #%d (%s)"), Integer(arg), extramsg)
	}
	GetInfo(L, "nt", &ar)
	if arg <= int(ar.Extraargs) {
		argword = bytePtrFromString("extra argument")
	} else {
		arg -= int(ar.Extraargs)
		if ar.Namewhat == "method" {
			arg--
			if arg == 0 {
				return LuaL_Error(L, bytePtrFromString("calling '%s' on bad self (%s)"), bytePtrFromString(ar.Name), extramsg)
			}
		}
		argword = bytePtrFromString("argument")
	}
	if ar.Name == "" {
		if pushglobalfuncname(L, &ar) != 0 {
			ar.Name = goString(ToLString(L, -1, nil))
		} else {
			ar.Name = "?"
		}
	}
	return LuaL_Error(L, bytePtrFromString("bad %s #%d to '%s' (%s)"),
		argword, Integer(arg), bytePtrFromString(ar.Name), extramsg)
}

// LuaL_TypeError is luaL_typeerror.
func LuaL_TypeError(L *State, arg int, tname *byte) int {
	var typearg *byte
	if LuaL_GetMetaField(L, arg, "__name") == LUA_TSTRING {
		typearg = ToLString(L, -1, nil)
	} else if Type(L, arg) == LUA_TLIGHTUSERDATA {
		typearg = bytePtrFromString("light userdata")
	} else {
		typearg = LuaL_TypeName(L, arg)
	}
	msg := PushFString(L, bytePtrFromString("%s expected, got %s"), tname, typearg)
	return LuaL_ArgError(L, arg, msg)
}

// LuaL_TypeName is luaL_typename (macro): lua_typename(L, lua_type(L, i)).
func LuaL_TypeName(L *State, i int) *byte {
	return TypeName(L, Type(L, i))
}

// LuaL_Where is luaL_where.
func LuaL_Where(L *State, level int) {
	var ar Debug
	if GetStack(L, level, &ar) != 0 {
		GetInfo(L, "Sl", &ar)
		if ar.Currentline > 0 {
			PushFString(L, bytePtrFromString("%s:%d: "), bytePtrFromString(shortSrcString(&ar)), Integer(ar.Currentline))
			return
		}
	}
	PushFString(L, bytePtrFromString(""))
}

// LuaL_Error is luaL_error.
func LuaL_Error(L *State, fmt *byte, args ...any) int {
	LuaL_Where(L, 1)
	luaO_pushvfstring(L, fmt, args)
	Concat(L, 2)
	return Error(L)
}

// LuaL_FileResult is luaL_fileresult.
func LuaL_FileResult(L *State, stat int, fname *byte) int {
	// C: on success push true; on failure push fail, "fname: msg" (or msg),
	// and errno, returning 3. The Go port maps open failures to a zero errno
	// and the OS error text (approximating strerror).
	if stat != 0 {
		PushBoolean(L, 1)
		return 1
	}
	LuaL_PushFail(L)
	msg := bytePtrFromString("(no extra info)")
	if fname != nil {
		PushFString(L, bytePtrFromString("%s: %s"), fname, msg)
	} else {
		PushString(L, msg)
	}
	PushInteger(L, 0)
	return 3
}

// LuaL_ExecResult is luaL_execresult.
func LuaL_ExecResult(L *State, stat int) int {
	// Go port: stat == 0 means success; no errno/signal inspection.
	if stat != 0 {
		return LuaL_FileResult(L, 0, nil)
	}
	PushBoolean(L, 1)
	PushString(L, bytePtrFromString("exit"))
	PushInteger(L, Integer(stat))
	return 3
}

// ---- Userdata metatable manipulation ---------------------------------------

// LuaL_NewMetatable is luaL_newmetatable.
func LuaL_NewMetatable(L *State, tname *byte) int {
	if LuaL_GetMetatable(L, tname) != LUA_TNIL {
		return 0
	}
	Pop(L, 1)
	NewTable(L, 0, 2)
	PushString(L, tname)
	SetField(L, -2, bytePtrFromString("__name"))
	PushValue(L, -1)
	SetField(L, LUA_REGISTRYINDEX, tname)
	return 1
}

// LuaL_GetMetatable is luaL_getmetatable (macro).
func LuaL_GetMetatable(L *State, n *byte) int {
	return GetField(L, LUA_REGISTRYINDEX, n)
}

// LuaL_SetMetatable is luaL_setmetatable.
func LuaL_SetMetatable(L *State, tname *byte) {
	LuaL_GetMetatable(L, tname)
	SetMetatable(L, -2)
}

// LuaL_TestUData is luaL_testudata.
func LuaL_TestUData(L *State, ud int, tname *byte) unsafe.Pointer {
	p := ToUserdata(L, ud)
	if p != nil {
		if GetMetatable(L, ud) != 0 {
			LuaL_GetMetatable(L, tname)
			if RawEqual(L, -1, -2) == 0 {
				p = nil
			}
			Pop(L, 2)
			return p
		}
	}
	return nil
}

// LuaL_CheckUData is luaL_checkudata.
func LuaL_CheckUData(L *State, ud int, tname *byte) unsafe.Pointer {
	p := LuaL_TestUData(L, ud, tname)
	LuaL_ArgExpected(L, p != nil, ud, tname)
	return p
}

// LuaL_ArgExpected is luaL_argexpected (macro).
func LuaL_ArgExpected(L *State, cond bool, arg int, tname *byte) {
	if !cond {
		LuaL_TypeError(L, arg, tname)
	}
}

// LuaL_ArgCheck is luaL_argcheck (macro).
func LuaL_ArgCheck(L *State, cond bool, arg int, extramsg *byte) {
	if !cond {
		LuaL_ArgError(L, arg, extramsg)
	}
}

// ---- Argument check functions ----------------------------------------------

// LuaL_CheckOption is luaL_checkoption.
func LuaL_CheckOption(L *State, arg int, def *byte, lst []*byte) int {
	var name *byte
	if def != nil {
		name = LuaL_OptString(L, arg, def)
	} else {
		name = LuaL_CheckString(L, arg)
	}
	ns := goString(name)
	for i, l := range lst {
		if l == nil {
			break
		}
		if goString(l) == ns {
			return i
		}
	}
	msg := PushFString(L, bytePtrFromString("invalid option '%s'"), name)
	return LuaL_ArgError(L, arg, msg)
}

// LuaL_CheckStack is luaL_checkstack.
func LuaL_CheckStack(L *State, space int, msg *byte) {
	if CheckStack(L, space) == 0 {
		if msg != nil {
			LuaL_Error(L, bytePtrFromString("stack overflow (%s)"), msg)
		} else {
			LuaL_Error(L, bytePtrFromString("stack overflow"))
		}
	}
}

// LuaL_CheckStackStr is luaL_checkstack with a Go string message.
func LuaL_CheckStackStr(L *State, space int, msg string) {
	if CheckStack(L, space) == 0 {
		LuaL_Error(L, bytePtrFromString("stack overflow ("+msg+")"))
	}
}

// LuaL_CheckType is luaL_checktype.
func LuaL_CheckType(L *State, arg, t int) {
	if Type(L, arg) != t {
		tagError(L, arg, t)
	}
}

// tagError is the static tag_error in lauxlib.c.
func tagError(L *State, arg, tag int) {
	LuaL_TypeError(L, arg, TypeName(L, tag))
}

// LuaL_CheckAny is luaL_checkany.
func LuaL_CheckAny(L *State, arg int) {
	if Type(L, arg) == LUA_TNONE {
		LuaL_ArgError(L, arg, bytePtrFromString("value expected"))
	}
}

// LuaL_CheckLString is luaL_checklstring.
func LuaL_CheckLString(L *State, arg int, len *uint64) *byte {
	s := ToLString(L, arg, len)
	if s == nil {
		tagError(L, arg, LUA_TSTRING)
	}
	return s
}

// LuaL_OptLString is luaL_optlstring.
func LuaL_OptLString(L *State, arg int, def *byte, len *uint64) *byte {
	if IsNoneOrNil(L, arg) {
		if len != nil {
			if def != nil {
				*len = cstrlen(def)
			} else {
				*len = 0
			}
		}
		return def
	}
	return LuaL_CheckLString(L, arg, len)
}

// IsNoneOrNil is lua_isnoneornil (macro).
func IsNoneOrNil(L *State, n int) bool {
	return Type(L, n) <= 0
}

// LuaL_CheckNumber is luaL_checknumber.
func LuaL_CheckNumber(L *State, arg int) Number {
	var isnum int
	d := ToNumberX(L, arg, &isnum)
	if isnum == 0 {
		tagError(L, arg, LUA_TNUMBER)
	}
	return d
}

// LuaL_OptNumber is luaL_optnumber.
func LuaL_OptNumber(L *State, arg int, def Number) Number {
	return LuaL_Opt(L, LuaL_CheckNumber, arg, def)
}

// LuaL_Opt applies f or returns def (macro luaL_opt).
func LuaL_Opt[T any](L *State, f func(*State, int) T, n int, d T) T {
	if IsNoneOrNil(L, n) {
		return d
	}
	return f(L, n)
}

// interror is the static interror in lauxlib.c.
func interror(L *State, arg int) {
	if IsNumber(L, arg) != 0 {
		LuaL_ArgError(L, arg, bytePtrFromString("number has no integer representation"))
	} else {
		tagError(L, arg, LUA_TNUMBER)
	}
}

// LuaL_CheckInteger is luaL_checkinteger.
func LuaL_CheckInteger(L *State, arg int) Integer {
	var isnum int
	d := ToIntegerX(L, arg, &isnum)
	if isnum == 0 {
		interror(L, arg)
	}
	return d
}

// LuaL_OptInteger is luaL_optinteger.
func LuaL_OptInteger(L *State, arg int, def Integer) Integer {
	return LuaL_Opt(L, LuaL_CheckInteger, arg, def)
}

// LuaL_CheckString is luaL_checkstring (macro).
func LuaL_CheckString(L *State, n int) *byte {
	return LuaL_CheckLString(L, n, nil)
}

// LuaL_OptString is luaL_optstring (macro).
func LuaL_OptString(L *State, n int, d *byte) *byte {
	return LuaL_OptLString(L, n, d, nil)
}

// ---- Generic Buffer manipulation -------------------------------------------

// UBox is the userdata to box arbitrary data (lauxlib.c).
type UBox struct {
	Box   unsafe.Pointer
	Bsize uint64
}

// resizebox resizes the buffer used by a box.
//
// C's resizebox calls the state's allocator directly (lua_getallocf +
// allocf(ud, box, bsize, newsize)), NOT luaM_realloc_: the buffer is counted
// in Memcontrol's Total (T.totalmem/T.alloccount) but NOT in Lua's GC debt,
// so collectgarbage("count") does not include it (matching C).
func resizebox(L *State, idx int, newsize uint64) unsafe.Pointer {
	box := (*UBox)(ToUserdata(L, idx))
	if box.Bsize == newsize {
		return box.Box
	}
	var ud any
	allocf := GetAllocf(L, &ud)
	temp := allocf(ud, box.Box, uintptr(box.Bsize), uintptr(newsize))
	if temp == nil && newsize > 0 {
		// C: push "not enough memory" and lua_error.
		PushString(L, bytePtrFromString(MEMERRMSG))
		Error(L)
	}
	box.Box = temp
	box.Bsize = newsize
	return temp
}

// boxgc is the __gc/__close metamethod for boxes (C: resizebox(L, 1, 0)).
func boxgc(L *State) int {
	box := (*UBox)(ToUserdata(L, 1))
	if box.Box != nil {
		var ud any
		allocf := GetAllocf(L, &ud)
		allocf(ud, box.Box, uintptr(box.Bsize), 0)
	}
	box.Box = nil
	box.Bsize = 0
	return 0
}

var boxmt = []LuaL_Reg{
	{"__gc", boxgc},
	{"__close", boxgc},
	{"", nil},
}

const BOXMTKEY = "_UBOX*"

// getBoxMT gets/creates the metatable for boxes.
func getBoxMT(L *State) {
	if LuaL_GetMetatable(L, bytePtrFromString(BOXMTKEY)) == LUA_TNIL {
		LuaL_NewLibTable(L, boxmt)
		LuaL_SetFuncs(L, boxmt, 0)
		Copy(L, -1, -2)
		SetField(L, LUA_REGISTRYINDEX, bytePtrFromString(BOXMTKEY))
	}
}

// newbox creates a new box userdata.
func newbox(L *State) {
	box := (*UBox)(NewUserdataUV(L, uint64(unsafe.Sizeof(UBox{})), 0))
	box.Box = nil
	box.Bsize = 0
	getBoxMT(L)
	SetMetatable(L, -2)
}

// buffOnStack reports whether the buffer is using a userdata.
func buffOnStack(B *LuaL_Buffer) bool { return B.B != &B.Init[0] }

// checkBufferLevel checks the buffer's box/placeholder.
func checkBufferLevel(B *LuaL_Buffer, idx int) {
	if buffOnStack(B) {
		lua_assert(ToUserdata(B.L, idx) != nil)
	} else {
		// The placeholder is the stable heap identity of the buffer's inline
		// storage (see LuaL_BuffInit); B itself can be a Go stack variable
		// that moves during nested calls, so never use &B as the identity.
		lua_assert(ToUserdata(B.L, idx) == unsafe.Pointer(&B.Init[0]))
	}
}

// newBuffSize computes a new buffer size (lauxlib.c).
func newBuffSize(B *LuaL_Buffer, sz uint64) uint64 {
	newsize := B.Size
	if sz >= uint64(MAX_SIZE)-B.N {
		LuaL_Error(B.L, bytePtrFromString("resulting string too large"))
	}
	if newsize <= uint64(MAX_SIZE)/3*2 {
		newsize += newsize >> 1
	}
	if newsize < B.N+sz+1 {
		newsize = B.N + sz + 1
	}
	return newsize
}

// prepBuffSize returns a pointer to a free area with at least sz bytes.
func prepBuffSize(B *LuaL_Buffer, sz uint64, boxidx int) *byte {
	checkBufferLevel(B, boxidx)
	if B.Size-B.N >= sz {
		return (*byte)(unsafe.Add(unsafe.Pointer(B.B), int(B.N)))
	}
	L := B.L
	var newbuff *byte
	newsize := newBuffSize(B, sz)
	if buffOnStack(B) {
		newbuff = (*byte)(resizebox(L, boxidx, newsize))
	} else {
		Remove(L, boxidx)
		newbox(L)
		Insert(L, boxidx)
		ToClose(L, boxidx)
		newbuff = (*byte)(resizebox(L, boxidx, newsize))
		memcpy(newbuff, B.B, int(B.N))
	}
	B.B = newbuff
	B.Size = newsize
	return (*byte)(unsafe.Add(unsafe.Pointer(newbuff), int(B.N)))
}

// LuaL_PrepBuffSize is luaL_prepbuffsize.
func LuaL_PrepBuffSize(B *LuaL_Buffer, sz uint64) *byte {
	return prepBuffSize(B, sz, -1)
}

// LuaL_AddLString is luaL_addlstring.
func LuaL_AddLString(B *LuaL_Buffer, s *byte, l uint64) {
	if l > 0 {
		b := prepBuffSize(B, l, -1)
		memcpy(b, s, int(l))
		LuaL_AddSize(B, l)
	}
}

// LuaL_AddString is luaL_addstring.
func LuaL_AddString(B *LuaL_Buffer, s *byte) {
	LuaL_AddLString(B, s, cstrlen(s))
}

// LuaL_AddChar is luaL_addchar (macro).
func LuaL_AddChar(B *LuaL_Buffer, c byte) {
	if B.N >= B.Size {
		LuaL_PrepBuffSize(B, 1)
	}
	*(*byte)(unsafe.Add(unsafe.Pointer(B.B), int(B.N))) = c
	B.N++
}

// LuaL_AddSize is luaL_addsize (macro).
func LuaL_AddSize(B *LuaL_Buffer, s uint64) { B.N += s }

// LuaL_BuffSub is luaL_buffsub (macro).
func LuaL_BuffSub(B *LuaL_Buffer, s uint64) { B.N -= s }

// LuaL_PushResult is luaL_pushresult.
func LuaL_PushResult(B *LuaL_Buffer) {
	L := B.L
	checkBufferLevel(B, -1)
	if !buffOnStack(B) {
		PushLString(L, B.B, B.N)
	} else {
		box := (*UBox)(ToUserdata(L, -1))
		len := B.N
		resizebox(L, -1, len+1)
		s := (*byte)(box.Box)
		*(*byte)(unsafe.Add(unsafe.Pointer(s), int(len))) = 0
		// C: box->bsize = 0; box->box = NULL; the external string now owns
		// the buffer (freed via allocf/ud when the string is collected), so
		// the box must not free it on __close.
		box.Bsize = 0
		box.Box = nil
		var ud any
		allocf := GetAllocf(L, &ud)
		luaPushexternalstring(L, s, len, allocf, ud)
		CloseSlot(L, -2)
		GC(L, LUA_GCSTEP, uint64(len))
	}
	Remove(L, -2)
}

// LuaL_PushResultSize is luaL_pushresultsize.
func LuaL_PushResultSize(B *LuaL_Buffer, sz uint64) {
	LuaL_AddSize(B, sz)
	LuaL_PushResult(B)
}

// LuaL_AddValue is luaL_addvalue.
func LuaL_AddValue(B *LuaL_Buffer) {
	L := B.L
	var len uint64
	s := ToLString(L, -1, &len)
	b := prepBuffSize(B, len, -2)
	memcpy(b, s, int(len))
	LuaL_AddSize(B, len)
	Pop(L, 1)
}

// LuaL_BuffInit is luaL_buffinit.
func LuaL_BuffInit(L *State, B *LuaL_Buffer) {
	B.L = L
	// Allocate the inline storage on the Go heap (Go stacks can move during
	// nested calls; a stack-resident Init array would make B.B dangle).
	if B.Init == nil || len(B.Init) != LUAL_BUFFERSIZE {
		B.Init = make([]byte, LUAL_BUFFERSIZE)
	}
	B.B = &B.Init[0]
	B.N = 0
	B.Size = LUAL_BUFFERSIZE
	// The placeholder is the heap address of the inline storage: stable even
	// when the LuaL_Buffer struct itself is stack-moved by a nested call
	// (&B is NOT stable — Go moves stack frames).
	PushLightUserdata(L, unsafe.Pointer(&B.Init[0]))
}

// LuaL_BuffInitSize is luaL_buffinitsize.
func LuaL_BuffInitSize(L *State, B *LuaL_Buffer, sz uint64) *byte {
	LuaL_BuffInit(L, B)
	return prepBuffSize(B, sz, -1)
}

// LuaL_PrepBuffer is luaL_prepbuffer (macro).
func LuaL_PrepBuffer(B *LuaL_Buffer) *byte {
	return LuaL_PrepBuffSize(B, LUAL_BUFFERSIZE)
}

// LuaL_BuffAddr is luaL_buffaddr (macro): buffer address.
func LuaL_BuffAddr(B *LuaL_Buffer) *byte {
	return B.B
}

// LuaL_BuffLen is luaL_bufflen (macro): number of chars in buffer.
func LuaL_BuffLen(B *LuaL_Buffer) uint64 {
	return B.N
}

// ---- Reference system -------------------------------------------------------

// LuaL_Ref is luaL_ref.
func LuaL_Ref(L *State, t int) int {
	var ref Integer
	if IsNil(L, -1) {
		Pop(L, 1)
		return LUA_REFNIL
	}
	t = AbsIndex(L, t)
	if RawGetI(L, t, 1) == LUA_TNUMBER {
		ref = ToIntegerX(L, -1, nil)
	} else {
		lua_assert(ToBoolean(L, -1) == 0)
		ref = 0
		PushInteger(L, 0)
		RawSetI(L, t, 1)
	}
	Pop(L, 1)
	if ref != 0 {
		RawGetI(L, t, ref)
		RawSetI(L, t, 1)
	} else {
		ref = Integer(RawLen(L, t)) + 1
	}
	RawSetI(L, t, ref)
	return int(ref)
}

// LuaL_Unref is luaL_unref.
func LuaL_Unref(L *State, t, ref int) {
	if ref >= 0 {
		t = AbsIndex(L, t)
		RawGetI(L, t, 1)
		lua_assert(IsInteger(L, -1) != 0)
		RawSetI(L, t, Integer(ref))
		PushInteger(L, Integer(ref))
		RawSetI(L, t, 1)
	}
}

// IsNil is lua_isnil (macro).
func IsNil(L *State, n int) bool { return Type(L, n) == LUA_TNIL }

// IsNone is lua_isnone (macro).
func IsNone(L *State, n int) bool { return Type(L, n) == LUA_TNONE }

// ---- Load functions ---------------------------------------------------------

// LoadF holds file-reading state (lauxlib.c).
type LoadF struct {
	N    uint32
	F    *os.File
	Buff [BUFSIZ]byte
}

const BUFSIZ = 8192

// getF is the reader for luaL_loadfilex.
func getF(L *State, ud any) (unsafe.Pointer, uintptr) {
	lf := ud.(*LoadF)
	if lf.N > 0 {
		n := lf.N
		lf.N = 0
		return unsafe.Pointer(&lf.Buff[0]), uintptr(n)
	}
	if lf.F == nil {
		return nil, 0
	}
	n, err := lf.F.Read(lf.Buff[:])
	if n == 0 || err != nil {
		return nil, 0
	}
	return unsafe.Pointer(&lf.Buff[0]), uintptr(n)
}

// errfile raises a file error (lauxlib.c).
func errfile(L *State, what *byte, fnameindex int) int {
	filename := goString(ToLString(L, fnameindex, nil))
	// skip leading '@'
	if len(filename) > 0 && filename[0] == '@' {
		filename = filename[1:]
	}
	PushFString(L, bytePtrFromString("cannot %s %s"), what, bytePtrFromString(filename))
	Remove(L, fnameindex)
	return LUA_ERRFILE
}

// skipBOM skips an optional BOM at the start of a stream.
func skipBOM(f *os.File) int {
	c := readByteFile(f)
	if c == 0xEF && readByteFile(f) == 0xBB && readByteFile(f) == 0xBF {
		return readByteFile(f)
	}
	return c
}

// skipcomment reads the first character and skips a BOM + first line if '#'. 
func skipcomment(f *os.File, cp *int) int {
	c := skipBOM(f)
	*cp = c
	if c == '#' {
		for {
			c = readByteFile(f)
			if c == EOF {
				break
			}
			if c == '\n' {
				break
			}
		}
		*cp = readByteFile(f)
		return 1
	}
	return 0
}

// readByteFile reads one byte from f, returning EOF (-1) at eof.
func readByteFile(f *os.File) int {
	if f == nil {
		return EOF
	}
	var b [1]byte
	n, err := f.Read(b[:])
	if n == 0 || err != nil {
		return EOF
	}
	return int(b[0])
}

const EOF = -1
const ERR = -2

// LuaL_LoadFileX is luaL_loadfilex.
func LuaL_LoadFileX(L *State, filename *byte, mode *byte) int {
	var lf LoadF
	var status int
	var c int
	fnameindex := GetTop(L) + 1
	if filename == nil {
		PushString(L, bytePtrFromString("=stdin"))
		lf.F = os.Stdin
	} else {
		PushFString(L, bytePtrFromString("@%s"), filename)
		f, err := os.Open(goString(filename))
		if err != nil {
			return errfile(L, bytePtrFromString("open"), fnameindex)
		}
		// C fopen returns NULL for directories (EACCES/EISDIR on Windows and
		// POSIX-like systems); Go os.Open succeeds on directories, which
		// would silently yield an empty chunk. Match C by rejecting them.
		if st, serr := f.Stat(); serr != nil || st.IsDir() {
			f.Close()
			return errfile(L, bytePtrFromString("open"), fnameindex)
		}
		lf.F = f
	}
	lf.N = 0
	if skipcomment(lf.F, &c) != 0 {
		lf.Buff[lf.N] = '\n'
		lf.N++
	}
	if c == int(LUA_SIGNATURE[0]) {
		lf.N = 0
	}
	if c != EOF {
		lf.Buff[lf.N] = byte(c)
		lf.N++
	}
	status = lua_load(L, getF, &lf, ToLString(L, -1, nil), mode)
	if lf.F != nil && lf.F != os.Stdin {
		lf.F.Close()
	}
	Remove(L, fnameindex)
	return status
}

// LoadS holds string-loading state (lauxlib.c).
type LoadS struct {
	S    *byte
	Size uint64
}

// getS is the reader for luaL_loadbufferx.
func getS(L *State, ud any) (unsafe.Pointer, uintptr) {
	ls := ud.(*LoadS)
	if ls.Size == 0 {
		return nil, 0
	}
	n := uintptr(ls.Size)
	ls.Size = 0
	return unsafe.Pointer(ls.S), n
}

// LuaL_LoadBufferX is luaL_loadbufferx.
func LuaL_LoadBufferX(L *State, buff *byte, size uint64, name *byte, mode *byte) int {
	ls := &LoadS{S: buff, Size: size}
	return lua_load(L, getS, ls, name, mode)
}

// LuaL_LoadString is luaL_loadstring.
func LuaL_LoadString(L *State, s *byte) int {
	return LuaL_LoadBufferX(L, s, cstrlen(s), s, bytePtrFromString("t"))
}

// ---- Metatable / metamethod helpers ----------------------------------------

// LuaL_GetMetaField is luaL_getmetafield.
func LuaL_GetMetaField(L *State, obj int, event string) int {
	if GetMetatable(L, obj) == 0 {
		return LUA_TNIL
	}
	PushString(L, bytePtrFromString(event))
	tt := RawGet(L, -2)
	if tt == LUA_TNIL {
		Pop(L, 2)
	} else {
		Remove(L, -2)
	}
	return tt
}

// LuaL_CallMeta is luaL_callmeta.
func LuaL_CallMeta(L *State, obj int, event string) int {
	obj = AbsIndex(L, obj)
	if LuaL_GetMetaField(L, obj, event) == LUA_TNIL {
		return 0
	}
	PushValue(L, obj)
	Call(L, 1, 1)
	return 1
}

// LuaL_Len is luaL_len.
func LuaL_Len(L *State, idx int) Integer {
	var isnum int
	Len(L, idx)
	l := ToIntegerX(L, -1, &isnum)
	if isnum == 0 {
		LuaL_Error(L, bytePtrFromString("object length is not an integer"))
	}
	Pop(L, 1)
	return l
}

// LuaL_TolString is luaL_tolstring.
func LuaL_TolString(L *State, idx int, plen *uint64) *byte {
	idx = AbsIndex(L, idx)
	if LuaL_CallMeta(L, idx, "__tostring") != 0 {
		if IsString(L, -1) == 0 {
			LuaL_Error(L, bytePtrFromString("'__tostring' must return a string"))
		}
	} else {
		switch Type(L, idx) {
		case LUA_TNUMBER:
			var buff [LUA_N2SBUFFSZ]byte
			luaO_tostringbuff(index2value(L, idx), &buff[0])
			n := uint64(0)
			for n < uint64(len(buff)) && buff[n] != 0 {
				n++
			}
			PushLString(L, &buff[0], n)
		case LUA_TSTRING:
			PushValue(L, idx)
		case LUA_TBOOLEAN:
			if ToBoolean(L, idx) != 0 {
				PushString(L, bytePtrFromString("true"))
			} else {
				PushString(L, bytePtrFromString("false"))
			}
		case LUA_TNIL:
			PushString(L, bytePtrFromString("nil"))
		default:
			tt := LuaL_GetMetaField(L, idx, "__name")
			var kind *byte
			if tt == LUA_TSTRING {
				kind = ToLString(L, -1, nil)
			} else {
				kind = LuaL_TypeName(L, idx)
			}
			PushFString(L, bytePtrFromString("%s: %p"), kind, ToPointer(L, idx))
			if tt != LUA_TNIL {
				Remove(L, -2)
			}
		}
	}
	return ToLString(L, -1, plen)
}

// ---- Set functions from list -----------------------------------------------

// LuaL_SetFuncs is luaL_setfuncs.
func LuaL_SetFuncs(L *State, l []LuaL_Reg, nup int) {
	LuaL_CheckStack(L, nup, bytePtrFromString("too many upvalues"))
	for _, reg := range l {
		if reg.Name == "" {
			break
		}
		if reg.Func == nil {
			PushBoolean(L, 0)
		} else {
			for i := 0; i < nup; i++ {
				PushValue(L, -nup)
			}
			PushCClosure(L, reg.Func, nup)
		}
		SetField(L, -(nup + 2), bytePtrFromString(reg.Name))
	}
	Pop(L, nup)
}

// LuaL_NewLibTable is luaL_newlibtable (macro).
func LuaL_NewLibTable(L *State, l []LuaL_Reg) {
	n := 0
	for _, r := range l {
		if r.Name == "" {
			break
		}
		n++
	}
	NewTable(L, 0, n)
}

// LuaL_NewLib is luaL_newlib (macro).
func LuaL_NewLib(L *State, l []LuaL_Reg) {
	LuaL_CheckVersion(L, LUA_VERSION_NUM, LUAL_NUMSIZES)
	LuaL_NewLibTable(L, l)
	LuaL_SetFuncs(L, l, 0)
}

// ---- getsubtable / requiref -------------------------------------------------

// LuaL_GetSubTable is luaL_getsubtable.
func LuaL_GetSubTable(L *State, idx int, fname *byte) int {
	if GetField(L, idx, fname) == LUA_TTABLE {
		return 1
	}
	Pop(L, 1)
	idx = AbsIndex(L, idx)
	NewTable(L, 0, 0)
	PushValue(L, -1)
	SetField(L, idx, fname)
	return 0
}

// LuaL_RequireF is luaL_requiref.
func LuaL_RequireF(L *State, modname *byte, openf CFunction, glb int) {
	LuaL_GetSubTable(L, LUA_REGISTRYINDEX, bytePtrFromString(LUA_LOADED_TABLE))
	GetField(L, -1, modname)
	if ToBoolean(L, -1) == 0 {
		Pop(L, 1)
		PushCClosure(L, openf, 0)
		PushString(L, modname)
		Call(L, 1, 1)
		PushValue(L, -1)
		SetField(L, -3, modname)
	}
	Remove(L, -2)
	if glb != 0 {
		PushValue(L, -1)
		SetGlobal(L, modname)
	}
}

// ---- gsub -------------------------------------------------------------------

// LuaL_AddGSub is luaL_addgsub.
func LuaL_AddGSub(b *LuaL_Buffer, s *byte, p *byte, r *byte) {
	var wild *byte
	l := cstrlen(p)
	for {
		wild = strstrGo(s, p)
		if wild == nil {
			break
		}
		LuaL_AddLString(b, s, uint64(uintptr(unsafe.Pointer(wild))-uintptr(unsafe.Pointer(s))))
		LuaL_AddString(b, r)
		s = (*byte)(unsafe.Add(unsafe.Pointer(wild), int(l)))
	}
	LuaL_AddString(b, s)
}

// LuaL_GSub is luaL_gsub.
func LuaL_GSub(L *State, s *byte, p *byte, r *byte) *byte {
	var b LuaL_Buffer
	LuaL_BuffInit(L, &b)
	LuaL_AddGSub(&b, s, p, r)
	LuaL_PushResult(&b)
	return ToLString(L, -1, nil)
}

// ---- Seed / newstate --------------------------------------------------------

// LuaL_MakeSeed computes a pseudo-random seed (luaL_makeseed).
func LuaL_MakeSeed(L *State) uint32 {
	// Combine ASLR-ish address with time; Go port uses the time + a counter.
	now := uint64(time.Now().UnixNano())
	res := uint32(now)
	res ^= (res >> 3) + (res << 7) + uint32(now>>32)
	return res
}

// LuaL_NewState is luaL_newstate: creates a state backed by the Kaiju arena,
// with the default panic and warning function installed.
func LuaL_NewState() *State {
	L := NewStateWithArena(LuaL_MakeSeed(nil))
	if L != nil {
		AtPanic(L, panicFunc)
		SetWarnf(L, warnfon, L)
	}
	return L
}

// panicFunc is the standard panic function (lauxlib.c panic).
func panicFunc(L *State) int {
	var msg *byte
	if Type(L, -1) == LUA_TSTRING {
		msg = ToLString(L, -1, nil)
	} else {
		msg = bytePtrFromString("error object is not a string")
	}
	slog.Error(fmt.Sprintf("PANIC: unprotected error in call to Lua API (%s)", goString(msg)),
		"source", "lua")
	return 0
}

// ---- Output routing ---------------------------------------------------------
//
// The C code writes print/warn output to stdout/stderr (lua_writestring,
// lua_writestringerror). The Go port routes it through log/slog instead, so
// everything Lua prints lands in the engine's log file (kaiju.log) via the
// default slog handler installed by logging.Initialize. When the engine has
// not initialized logging (e.g. plain `go test`), slog's default handler
// writes to stderr, preserving the C behavior. Partial writes are buffered
// until a newline so a single print call becomes a single log record.

type luaLogSink struct {
	mu   sync.Mutex
	buf  []byte
	logf func(msg string)
}

// write appends p to the sink buffer and emits one log record when the
// buffer ends with a newline (or when explicitly flushed).
func (s *luaLogSink) write(p []byte) {
	s.mu.Lock()
	s.buf = append(s.buf, p...)
	if len(s.buf) == 0 || s.buf[len(s.buf)-1] != '\n' {
		s.mu.Unlock()
		return
	}
	line := strings.TrimRight(string(s.buf), "\n")
	s.buf = s.buf[:0]
	s.mu.Unlock()
	if line != "" {
		s.logf(line)
	}
}

var luaOutSink = &luaLogSink{logf: func(msg string) { slog.Info(msg, "source", "lua") }}

var luaErrSink = &luaLogSink{logf: func(msg string) { slog.Warn(msg, "source", "lua") }}

// luaWritestringerror writes a warning-style message to the engine log
// (lua_writestringerror). Fragments are buffered until a newline.
func luaWritestringerror(format string, args ...any) {
	luaErrSink.write([]byte(fmt.Sprintf(format, args...)))
}

// luaWritestring writes a string to the engine log via slog (lua_writestring).
// Fragments are buffered until luaWriteline flushes them as one record.
func luaWritestring(s *byte, l uint64) {
	if l == 0 || s == nil {
		return
	}
	luaOutSink.write(unsafe.Slice(s, int(l)))
}

// luaWriteline flushes the buffered print output as a single slog record
// (lua_writeline).
func luaWriteline() {
	luaOutSink.write([]byte("\n"))
}

// osStdinRead reads up to len(buf) bytes from stdin, returning n and err.
// Used by the debug library's interactive prompt.
func osStdinRead(buf []byte) (int, error) {
	return os.Stdin.Read(buf)
}

// ---- Warning functions ------------------------------------------------------

// warnfoff/warnfon/warnfcont are the warning handlers (lauxlib.c).
func warnfoff(ud any, message string, tocont int) {
	checkcontrol(ud.(*State), message, tocont)
}

func warnfcont(ud any, message string, tocont int) {
	L := ud.(*State)
	luaWritestringerror("%s", message)
	if tocont != 0 {
		SetWarnf(L, warnfcont, L)
	} else {
		luaWritestringerror("%s", "\n")
		SetWarnf(L, warnfon, L)
	}
}

func warnfon(ud any, message string, tocont int) {
	if checkcontrol(ud.(*State), message, tocont) != 0 {
		return
	}
	luaWritestringerror("%s", "Lua warning: ")
	warnfcont(ud, message, tocont)
}

// checkcontrol executes a control message like "@off"/"@on".
func checkcontrol(L *State, message string, tocont int) int {
	if tocont != 0 || len(message) == 0 || message[0] != '@' {
		return 0
	}
	switch message[1:] {
	case "off":
		SetWarnf(L, warnfoff, L)
	case "on":
		SetWarnf(L, warnfon, L)
	}
	return 1
}

// LuaL_CheckVersion_ is luaL_checkversion_.
func LuaL_CheckVersion_(L *State, ver Number, sz uint64) {
	v := Version(L)
	if sz != LUAL_NUMSIZES {
		LuaL_Error(L, bytePtrFromString("core and library have incompatible numeric types"))
	} else if v != ver {
		LuaL_Error(L, bytePtrFromString("version mismatch: app. needs %f, Lua core provides %f"), ver, v)
	}
}

// LuaL_CheckVersion is luaL_checkversion (macro).
func LuaL_CheckVersion(L *State, ver Number, sz uint64) {
	LuaL_CheckVersion_(L, ver, sz)
}

// LuaL_PushFail is luaL_pushfail (macro; Lua 5.5 pushes nil).
func LuaL_PushFail(L *State) {
	PushNil(L)
}

// luaPushexternalstring is lua_pushexternalstring (lapi.c) -- used by the
// buffer system to hand externally-allocated memory to Lua.
func luaPushexternalstring(L *State, s *byte, len uint64, falloc Alloc, ud any) *byte {
	var ts *TString
	if falloc == nil {
		ts = luaS_newextlstr(L, s, len, nil, nil)
	} else {
		ts = luaS_newextlstr(L, s, len, falloc, ud)
	}
	setsvalue2s(L, L.Top.P, luaS_normstr(L, ts))
	api_incr_top(L)
	luaC_checkGC(L)
	return getstr(ts)
}

// Insert is lua_insert (macro: lua_rotate(L, idx, 1)).
func Insert(L *State, idx int) {
	Rotate(L, idx, 1)
}

// Remove is lua_remove (macro: rotate -1, pop 1).
func Remove(L *State, idx int) {
	Rotate(L, idx, -1)
	Pop(L, 1)
}
