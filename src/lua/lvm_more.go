// LuaPort: resources/lua-5.5.1/src/lvm.h small pieces (Phase 7)
//
// The full lvm.c operations are in lvm_core.go. This file now holds only the
// raw equality and NaN helpers.
//
// See PORTING.md for the porting plan and conventions.

package lua

// luaV_rawequalobj is the C macro luaV_rawequalobj(t1,t2) = luaV_equalobj(NULL,t1,t2).
func luaV_rawequalobj(t1, t2 *TValue) bool {
	return luaV_equalobj_full(nil, t1, t2) != 0
}

// luai_numisnan tests NaN (llimits.h macro).
func luai_numisnan(a Number) bool { return a != a }
