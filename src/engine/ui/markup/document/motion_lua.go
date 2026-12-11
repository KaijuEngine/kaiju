package document

import (
	"log/slog"

	"kaijuengine.com/plugins/lua"
)

func (d *Document) bindLuaListeners(documentTarget bool) {
	vm := d.scriptVM
	for _, entry := range []struct {
		name string
		add  bool
	}{{"addEventListener", true}, {"removeEventListener", false}} {
		vm.PushGoFunction(func(L *lua.State) int {
			arg := 1
			var target *Element
			if !documentTarget {
				var ok bool
				target, _, ok = d.receiverElement(L)
				if !ok {
					return vm.ArgError(1, "expected Element")
				}
				arg = 2
			} else if vm.IsTable(1) {
				arg = 2
			}
			t := CSSEventType(vm.ToString(arg))
			if !t.valid() {
				return vm.ArgError(arg, "expected CSS animation or transition event type")
			}
			if !vm.IsFunction(arg + 1) {
				return vm.ArgError(arg+1, "expected a listener function")
			}
			for _, l := range d.motionEvents.listeners[target] {
				if l.kind != t || l.luaRef == 0 {
					continue
				}
				vm.PushReference(l.luaRef)
				same := L.RawEqual(-1, arg+1)
				vm.Pop(1)
				if same {
					if !entry.add {
						d.removeListener(target, t, l.id)
					}
					return 0
				}
			}
			if entry.add {
				vm.PushValue(arg + 1)
				ref := L.Reference()
				d.addListener(target, t, func(ev CSSEvent) {
					vm.PushReference(ref)
					vm.NewTable()
					vm.PushString(string(ev.Type))
					vm.SetField(-2, "type")
					d.pushElementObject(ev.Target)
					vm.SetField(-2, "target")
					if e, ok := ev.CurrentTarget.(*Element); ok {
						d.pushElementObject(e)
					} else {
						vm.Global("document")
					}
					vm.SetField(-2, "currentTarget")
					vm.PushString(ev.AnimationName)
					vm.SetField(-2, "animationName")
					vm.PushString(ev.PropertyName)
					vm.SetField(-2, "propertyName")
					vm.PushString(ev.PseudoElement)
					vm.SetField(-2, "pseudoElement")
					vm.PushNumber(ev.ElapsedTime)
					vm.SetField(-2, "elapsedTime")
					if err := vm.Call(1, 0); err != nil {
						slog.Error("CSS event listener", "event", ev.Type, "error", err)
					}
				}, ref)
			}
			return 0
		})
		vm.SetField(-2, entry.name)
	}
}
