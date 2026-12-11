// LuaPort: public debug API wrappers (lua_getstack/getinfo/getlocal/setlocal,
// lua_sethook/gethook/gethookmask/gethookcount).
//
// These wrap the internal functions from ldebug.go with the C API naming
// convention (lua_getlocal -> GetLocal).

package lua

// GetLocal is lua_getlocal.
func GetLocal(L *State, ar *Debug, n int) *byte {
	return getlocal(L, ar, n)
}

// SetLocal is lua_setlocal.
func SetLocal(L *State, ar *Debug, n int) *byte {
	return setlocal(L, ar, n)
}

// SetHook is lua_sethook.
func SetHook(L *State, f Hook, mask, count int) {
	sethook(L, f, mask, count)
}

// GetHook is lua_gethook.
func GetHook(L *State) Hook {
	return gethook(L)
}

// GetHookMask is lua_gethookmask.
func GetHookMask(L *State) int {
	return gethookmask(L)
}

// GetHookCount is lua_gethookcount.
func GetHookCount(L *State) int {
	return gethookcount(L)
}
