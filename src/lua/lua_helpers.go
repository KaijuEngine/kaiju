package lua

import "unsafe"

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

// PushGoBoolean pushes a Go bool using Lua's boolean type.
func PushGoBoolean(L *State, value bool) {
	if value {
		PushBoolean(L, 1)
	} else {
		PushBoolean(L, 0)
	}
}
