package lua

import (
	"errors"
	"fmt"
	"unsafe"
)

// SourceToken is a compiler token with its decoded literal and source line.
// It owns its strings so callers may retain it after closing the Lua state.
type SourceToken struct {
	Kind, Line int
	Text       string
	Integer    int64
	Number     float64
}

// LoadBufferTokens compiles text exactly as LoadBuffer does and also returns
// the tokens consumed by the parser, without evaluating any part of the chunk.
func LoadBufferTokens(L *State, buf []byte, name string) ([]SourceToken, int) {
	var tokens []SourceToken
	input := &LoadS{S: unsafe.SliceData(buf), Size: uint64(len(buf))}
	status := loadChunk(L, getS, input, stringBytesPtr(name), stringBytesPtr("t"), &tokens)
	return tokens, status
}

func LoadFile(L *State, fn string) int {
	return LuaL_LoadFileX(L, stringBytesPtr(fn), nil)
}

func LoadBuffer(L *State, buf []byte, name string) int {
	if len(buf) == 0 {
		return LuaL_LoadBufferX(L, stringBytesPtr(""), 0, stringBytesPtr(name), nil)
	}
	return LuaL_LoadBufferX(L, &buf[0], uint64(len(buf)), stringBytesPtr(name), nil)
}

// DoString loads and executes s, returning true if either step failed.
func DoString(L *State, s string) bool {
	return LuaL_LoadString(L, stringBytesPtr(s)) != LUA_OK ||
		PCall(L, 0, LUA_MULTRET, 0) != LUA_OK
}

func DoFile(L *State, fn string) bool {
	return LuaL_LoadFileX(L, stringBytesPtr(fn), nil) != LUA_OK ||
		PCall(L, 0, LUA_MULTRET, 0) != LUA_OK
}

func BytesToString(buf *byte) string {
	return goString(buf)
}

func StringToBytes(str string) *byte {
	return stringBytesPtr(str)
}

// PushGoString pushes the bytes of s, including any embedded NULs.
func PushGoString(L *State, s string) {
	PushLString(L, unsafe.StringData(s), uint64(len(s)))
}

// ToGoString copies a Lua string or number at idx into a Go string.
func ToGoString(L *State, idx int) string {
	var size uint64
	p := ToLString(L, idx, &size)
	return bytesToString(p, size)
}

// SmallTuple copies a compact array of numbers and short strings without
// pushing each key and value through the stack. A nil result requires
// normal traversal. In particular, never hide hash keys or metatables.
func SmallTuple(L *State, idx int) []any {
	o := index2value(L, idx)
	if !ttistable(o) {
		return nil
	}
	t := hvalue(o)
	if t.Asize == 0 || t.Asize > 8 || t.Metatable != nil || !isdummy(t) {
		return nil
	}
	values := make([]any, t.Asize)
	for i := range t.Asize {
		var v TValue
		arr2obj(t, i, &v)
		switch ttypetag(&v) {
		case LUA_VNUMINT:
			values[i] = ivalue(&v)
		case LUA_VNUMFLT:
			values[i] = fltvalue(&v)
		case LUA_VSHRSTR:
			s := tsvalue(&v)
			values[i] = bytesToString(getstr(s), uint64(s.Shrlen))
		default:
			return nil
		}
	}
	return values
}

// PushGoBoolean pushes a Go bool using Lua's boolean type.
func PushGoBoolean(L *State, value bool) {
	if value {
		PushBoolean(L, 1)
	} else {
		PushBoolean(L, 0)
	}
}

// LoadText compiles a text-only chunk and leaves the function on the Lua stack.
func LoadText(L *State, code, name string) error {
	status := LuaL_LoadBufferX(L, unsafe.StringData(code), uint64(len(code)), StringToBytes(name), StringToBytes("t"))
	if status != LUA_OK {
		defer Pop(L, 1)
		return fmt.Errorf("failed to load %s: %s", name, ToGoString(L, -1))
	}
	return nil
}

// ProtectedCall invokes the function and removes the Lua error from the stack on failure.
func ProtectedCall(L *State, args, results int) error {
	if PCall(L, args, results, 0) == LUA_OK {
		return nil
	}
	defer Pop(L, 1)
	return errors.New(ToGoString(L, -1))
}

// DoStringNamed loads a named text chunk and runs it in L.
func DoStringNamed(L *State, code, name string) error {
	if err := LoadText(L, code, name); err != nil {
		return err
	}
	if err := ProtectedCall(L, 0, LUA_MULTRET); err != nil {
		return fmt.Errorf("failed to execute %s: %w", name, err)
	}
	return nil
}

// PushGoFunction registers a capturing Go function on the Lua stack.
func PushGoFunction(L *State, fn CFunction) {
	// A closure with an upvalue roots this particular Go function and its captures.
	PushNil(L)
	PushCClosure(L, func(thread *State) int {
		defer func() {
			if r := recover(); r != nil {
				if _, ok := r.(*LuaError); ok {
					panic(r)
				}
				PushGoString(thread, fmt.Sprint(r))
				Error(thread)
			}
		}()
		return fn(thread)
	}, 1)
}
