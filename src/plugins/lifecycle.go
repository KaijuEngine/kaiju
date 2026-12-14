package plugins

import (
	"errors"

	"kaijuengine.com/lua"
	"kaijuengine.com/matrix"
)

// Look up the current function on each call so a successful reload takes
// effect immediately. Raw access avoids running a global __index outside pcall.
func pushGlobal(L *lua.State, name string) {
	lua.RawGetI(L, lua.LUA_REGISTRYINDEX, lua.LUA_RIDX_GLOBALS)
	lua.PushGoString(L, name)
	lua.RawGet(L, -2)
	lua.Remove(L, -2)
}

func (vm *LuaVM) HasGlobalFunction(name string) bool {
	if vm == nil || vm.runtime == nil || lua.CheckStack(vm.runtime, 2) == 0 {
		return false
	}
	pushGlobal(vm.runtime, name)
	defer lua.Pop(vm.runtime, 1)
	return lua.IsFunction(vm.runtime, -1)
}

func lifecycleTraceback(L *lua.State) int {
	msg := lua.ToGoString(L, 1)
	if msg == "" {
		msg = "Lua callback failed"
	}
	lua.LuaL_Traceback(L, L, lua.StringToBytes(msg), 1)
	return 1
}

// CallLifecycle invokes a named global with (entityID, dt), discarding any
// results and collecting the traceback before Lua unwinds the call stack.
func (vm *LuaVM) CallLifecycle(name, entityID string, dt matrix.Float) error {
	if vm == nil || vm.runtime == nil {
		return errors.New("Lua VM closed")
	}
	L := vm.runtime
	if lua.CheckStack(L, 4) == 0 {
		return errors.New("Lua callback stack overflow")
	}
	top := lua.GetTop(L)
	defer lua.SetTop(L, top)
	lua.PushCClosure(L, lifecycleTraceback, 0)
	pushGlobal(L, name)
	lua.PushGoString(L, entityID)
	lua.PushNumber(L, lua.Number(dt))
	if lua.PCall(L, 2, 0, top+1) != lua.LUA_OK {
		return errors.New(lua.ToGoString(L, -1))
	}
	return nil
}
