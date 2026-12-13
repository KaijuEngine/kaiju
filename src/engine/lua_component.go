package engine

import (
	"errors"
	"fmt"
	"log/slog"
	"weak"

	"kaijuengine.com/matrix"
	"kaijuengine.com/plugins"
)

// LuaCallbacks maps optional lifecycle phases to globals in a loaded LuaVM.
// Each function receives (entityID, dt). Start and Destroy receive dt = 0.
type LuaCallbacks struct {
	Start, Update, FixedUpdate, LateUpdate, Destroy string
	// SuspendAfter defaults to 60 consecutive errors in the same phase.
	SuspendAfter int
}

// LuaFailure describes the current run of consecutive failures in one phase.
type LuaFailure struct {
	Message   string
	Count     int
	Suspended bool
}

type luaCallback struct {
	vm          *plugins.LuaVM
	phase, name string
	entityID    EntityId
	limit       int
	failure     LuaFailure
	slot        weak.Pointer[componentSlot]
	generation  uint64
}

// LuaComponent controls one attachment. Its VM can be shared by several
// entities and remains owned by the caller. Use it on the host thread only.
type LuaComponent struct {
	callbacks []*luaCallback
}

// AttachLuaComponent validates every requested global before attaching any
// hooks. Each phase uses its own component type, so omitted phases never
// register an update and a fixed hook alone can drive the simulation clock.
func AttachLuaComponent(e *Entity, vm *plugins.LuaVM, hooks LuaCallbacks) (*LuaComponent, error) {
	if e == nil || e.isDestroyed {
		return nil, errors.New("Lua component requires a live host entity")
	}
	if h := e.idHost.Value(); h == nil || (h.components != nil && h.components.closing) {
		return nil, errors.New("Lua component requires a live host entity")
	}
	if hooks.SuspendAfter < 0 {
		return nil, errors.New("SuspendAfter must be non-negative")
	}
	if hooks.SuspendAfter == 0 {
		hooks.SuspendAfter = 60
	}
	handle := &LuaComponent{}
	for _, hook := range [...]struct{ phase, name string }{
		{"Start", hooks.Start}, {"Update", hooks.Update}, {"FixedUpdate", hooks.FixedUpdate},
		{"LateUpdate", hooks.LateUpdate}, {"Destroy", hooks.Destroy},
	} {
		if hook.name == "" {
			continue
		}
		if !vm.HasGlobalFunction(hook.name) {
			return nil, fmt.Errorf("Lua %s: missing function %q", hook.phase, hook.name)
		}
		handle.callbacks = append(handle.callbacks, &luaCallback{
			vm: vm, phase: hook.phase, name: hook.name, entityID: e.Id(), limit: hooks.SuspendAfter,
		})
	}
	if len(handle.callbacks) == 0 {
		return nil, errors.New("Lua component requires at least one callback")
	}
	for _, cb := range handle.callbacks {
		switch cb.phase {
		case "Start":
			attachLuaHook(e, cb, luaStart{cb})
		case "Update":
			attachLuaHook(e, cb, luaUpdate{cb})
		case "FixedUpdate":
			attachLuaHook(e, cb, luaFixedUpdate{cb})
		case "LateUpdate":
			attachLuaHook(e, cb, luaLateUpdate{cb})
		case "Destroy":
			attachLuaHook(e, cb, luaDestroy{cb})
		}
	}
	return handle, nil
}

func attachLuaHook[T any](e *Entity, cb *luaCallback, hook T) {
	v := AddComponent(e, hook)
	ref := RefComponent(e, v)
	cb.slot, cb.generation = ref.slot, ref.generation
}

// Detach requests end-of-frame removal of all phases of this attachment.
func (c *LuaComponent) Detach() {
	for _, cb := range c.callbacks {
		if s := cb.slot.Value(); s != nil && s.entity != nil && s.generation == cb.generation {
			s.remove()
		}
	}
}

// Reset resumes suspended callbacks after a reload or manual retry. It does
// not repeat one-shot Start or Destroy events.
func (c *LuaComponent) Reset() {
	for _, cb := range c.callbacks {
		cb.failure = LuaFailure{}
	}
}

// Failure returns the most recent error for a phase, e.g. "FixedUpdate".
func (c *LuaComponent) Failure(phase string) (LuaFailure, bool) {
	for _, cb := range c.callbacks {
		if cb.phase == phase && cb.failure.Count > 0 {
			return cb.failure, true
		}
	}
	return LuaFailure{}, false
}

func (cb *luaCallback) call(ctx Context, dt matrix.Float) {
	if cb.failure.Suspended {
		return
	}
	if !ctx.Entity.IsDestroyed() {
		cb.entityID = ctx.Entity.Id()
	}
	err := cb.vm.CallLifecycle(cb.name, string(cb.entityID), dt)
	if err == nil {
		cb.failure = LuaFailure{}
		return
	}
	f := &cb.failure
	f.Count++
	f.Suspended = f.Count >= cb.limit
	if f.Count == 1 || f.Message != err.Error() || f.Suspended {
		slog.Error("Lua lifecycle callback failed", "entity", ctx.Entity.Name(), "id", cb.entityID,
			"script", cb.vm.PluginPath, "phase", cb.phase, "function", cb.name, "error", err,
			"consecutive", f.Count, "suspended", f.Suspended)
	}
	f.Message = err.Error()
}

type luaStart struct{ *luaCallback }
type luaUpdate struct{ *luaCallback }
type luaFixedUpdate struct{ *luaCallback }
type luaLateUpdate struct{ *luaCallback }
type luaDestroy struct{ *luaCallback }

func (v *luaStart) Start(c Context)                              { v.call(c, 0) }
func (v *luaUpdate) Update(c Context, dt matrix.Float)           { v.call(c, dt) }
func (v *luaFixedUpdate) FixedUpdate(c Context, dt matrix.Float) { v.call(c, dt) }
func (v *luaLateUpdate) LateUpdate(c Context, dt matrix.Float)   { v.call(c, dt) }
func (v *luaDestroy) Destroy(c Context)                          { v.call(c, 0) }
