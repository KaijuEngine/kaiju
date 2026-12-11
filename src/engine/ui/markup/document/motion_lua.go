package document

import (
	"log/slog"

	"kaijuengine.com/lua"
)

func (d *Document) bindLuaListeners(documentTarget bool) {
	vm := d.scriptVM
	for _, entry := range []struct {
		name string
		add  bool
	}{{"addEventListener", true}, {"removeEventListener", false}} {
		lua.PushGoFunction(vm, func(L *lua.State) int {
			arg := 1
			var target *Element
			if !documentTarget {
				var ok bool
				target, ok = d.elementAt(L, 1)
				if !ok {
					return lua.LuaL_ArgError(L, 1, lua.StringToBytes("expected Element"))
				}
				arg = 2
			} else if lua.Type(L, 1) == lua.LUA_TTABLE {
				arg = 2
			}
			t := CSSEventType(lua.ToGoString(L, arg))
			if !t.valid() {
				return lua.LuaL_ArgError(L, arg, lua.StringToBytes("expected CSS animation or transition event type"))
			}
			if !lua.IsFunction(L, arg+1) {
				return lua.LuaL_ArgError(L, arg+1, lua.StringToBytes("expected a listener function"))
			}
			for _, l := range d.motionEvents.listeners[target] {
				if l.kind != t || l.luaRef == 0 {
					continue
				}
				lua.RawGetI(L, lua.LUA_REGISTRYINDEX, int64(l.luaRef))
				same := lua.RawEqual(L, -1, arg+1) != 0
				lua.Pop(L, 1)
				if same {
					if !entry.add {
						d.removeListener(target, t, l.id)
					}
					return 0
				}
			}
			if entry.add {
				lua.PushValue(L, arg+1)
				ref := lua.LuaL_Ref(L, lua.LUA_REGISTRYINDEX)
				d.addListener(target, t, func(ev CSSEvent) {
					lua.RawGetI(vm, lua.LUA_REGISTRYINDEX, int64(ref))
					lua.NewTable(vm, 0, 7)
					lua.PushGoString(vm, string(ev.Type))
					lua.SetField(vm, -2, lua.StringToBytes("type"))
					d.pushElementObject(vm, ev.Target)
					lua.SetField(vm, -2, lua.StringToBytes("target"))
					if e, ok := ev.CurrentTarget.(*Element); ok {
						d.pushElementObject(vm, e)
					} else {
						lua.GetGlobal(vm, lua.StringToBytes("document"))
					}
					lua.SetField(vm, -2, lua.StringToBytes("currentTarget"))
					lua.PushGoString(vm, ev.AnimationName)
					lua.SetField(vm, -2, lua.StringToBytes("animationName"))
					lua.PushGoString(vm, ev.PropertyName)
					lua.SetField(vm, -2, lua.StringToBytes("propertyName"))
					lua.PushGoString(vm, ev.PseudoElement)
					lua.SetField(vm, -2, lua.StringToBytes("pseudoElement"))
					lua.PushNumber(vm, ev.ElapsedTime)
					lua.SetField(vm, -2, lua.StringToBytes("elapsedTime"))
					if err := lua.ProtectedCall(vm, 1, 0); err != nil {
						slog.Error("CSS event listener", "event", ev.Type, "error", err)
					}
				}, ref)
			}
			return 0
		})
		lua.SetField(vm, -2, lua.StringToBytes(entry.name))
	}
}
