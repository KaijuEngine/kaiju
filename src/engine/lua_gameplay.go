package engine

import (
	"errors"
	"fmt"
	"log/slog"
	"reflect"

	"kaijuengine.com/lua"
	"kaijuengine.com/matrix"
)

// A Lua arena reserves a large chunk, so share one VM per simulation host.
// Each attachment gets its own environment, closures, and mutable self table.
// All calls happen synchronously on the component scheduler's thread.
type luaGameplayVM struct {
	state *lua.State
	users int
}

// LuaBehaviour is the private runtime state of a generated Lua component.
// Register Start and Destroy even when the script omits those callbacks.
type LuaBehaviour struct {
	vm       *luaGameplayVM
	filename string
	self     int
	hooks    [5]int
}

const (
	luaOnStart = iota
	luaOnUpdate
	luaOnFixed
	luaOnLate
	luaOnDestroy
)

var luaHookNames = [...]string{"start", "update", "fixedUpdate", "lateUpdate", "destroy"}

// A fresh _ENV also isolates assignments to globals and library tables.
// Gameplay scripts have no editor actions, filesystem or dynamic loaders.
const gameplayEnv = `
local env = {}
for k,v in pairs(_G) do
    if k ~= "_G" and k ~= "load" and k ~= "loadfile" and k ~= "dofile"
        and k ~= "collectgarbage" and k ~= "getmetatable" then
        if type(v) == "table" then
            local t = {}
            for key, value in pairs(v) do t[key] = value end
            env[k] = t
        else
            env[k] = v
        end
    end
end
env._G = env
return env`

func gameplayTraceback(L *lua.State) int {
	msg := lua.ToGoString(L, 1)
	if msg == "" {
		msg = "Lua gameplay error"
	}
	lua.LuaL_Traceback(L, L, lua.StringToBytes(msg), 1)
	return 1
}

func (vm *luaGameplayVM) acquire() error {
	if vm.state == nil {
		L := lua.LuaL_NewState()
		if L == nil {
			return errors.New("failed to allocate Lua state")
		}
		lua.OpenSelectedLibs(L, lua.LUA_GLIBK|lua.LUA_MATHLIBK|lua.LUA_STRLIBK|lua.LUA_TABLIBK|lua.LUA_UTF8LIBK, 0)
		// Keep the traceback handler and environment factory at stack slots 1 and 2.
		lua.PushCClosure(L, gameplayTraceback, 0)
		if err := lua.LoadText(L, gameplayEnv, "=gameplay environment"); err != nil {
			L.Close()
			return err
		}
		vm.state = L
	}
	vm.users++
	return nil
}

func (b *LuaBehaviour) release() {
	vm := b.vm
	if vm == nil {
		return
	}
	vm.users--
	if vm.users == 0 {
		vm.state.Close()
		vm.state = nil
	} else {
		for _, ref := range b.hooks {
			if ref != 0 {
				lua.LuaL_Unref(vm.state, lua.LUA_REGISTRYINDEX, ref)
			}
		}
		if b.self != 0 {
			lua.LuaL_Unref(vm.state, lua.LUA_REGISTRYINDEX, b.self)
		}
	}
	*b = LuaBehaviour{}
}

func (b *LuaBehaviour) load(ctx Context, source, filename string, fields map[string]any) error {
	vm := &ctx.Host.componentManager().gameplay
	if err := vm.acquire(); err != nil {
		return err
	}
	b.vm, b.filename = vm, filename
	L := vm.state
	defer lua.SetTop(L, lua.GetTop(L))
	if err := lua.LoadText(L, source, "@"+filename); err != nil {
		return err
	}
	lua.PushValue(L, 2)
	if err := lua.ProtectedCall(L, 0, 1); err != nil {
		return err
	}
	if lua.SetUpvalue(L, -2, 1) == nil {
		return errors.New("missing component environment")
	}
	if lua.PCall(L, 0, 1, 1) != lua.LUA_OK {
		return errors.New(lua.ToGoString(L, -1))
	}
	if lua.Type(L, -1) != lua.LUA_TTABLE {
		return errors.New("expected a component table")
	}
	for i, name := range luaHookNames {
		lua.PushGoString(L, name)
		switch lua.RawGet(L, -2) {
		case lua.LUA_TFUNCTION:
			b.hooks[i] = lua.LuaL_Ref(L, lua.LUA_REGISTRYINDEX)
		case lua.LUA_TNIL:
			lua.Pop(L, 1)
		default:
			return fmt.Errorf("%s must be a function", name)
		}
	}
	lua.NewTable(L, 0, len(fields)+1)
	for key, value := range fields {
		if key == "entity" {
			return errors.New("the entity field is reserved")
		}
		lua.PushGoString(L, key)
		if err := pushGameplayField(L, value); err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		lua.RawSet(L, -3)
	}
	pushGameplayEntity(L, ctx)
	lua.SetField(L, -2, lua.StringToBytes("entity"))
	b.self = lua.LuaL_Ref(L, lua.LUA_REGISTRYINDEX)
	return nil
}

func (b *LuaBehaviour) Start(ctx Context, source, filename string, fields map[string]any) {
	if b.vm != nil {
		return
	}
	if err := b.load(ctx, source, filename, fields); err != nil {
		b.release()
		slog.Error("failed to load Lua component", "script", filename, "entity", ctx.Entity.Name(), "error", err)
		return
	}
	if !b.call(ctx, luaOnStart, 0) {
		// Never tick a partially initialized script.
		b.Destroy(ctx)
	}
}

func (b *LuaBehaviour) Update(ctx Context, dt matrix.Float)      { b.call(ctx, luaOnUpdate, dt) }
func (b *LuaBehaviour) FixedUpdate(ctx Context, dt matrix.Float) { b.call(ctx, luaOnFixed, dt) }
func (b *LuaBehaviour) LateUpdate(ctx Context, dt matrix.Float)  { b.call(ctx, luaOnLate, dt) }
func (b *LuaBehaviour) Destroy(ctx Context) {
	b.call(ctx, luaOnDestroy, 0)
	b.release()
}

func (b *LuaBehaviour) call(ctx Context, hook int, dt matrix.Float) bool {
	ref := b.hooks[hook]
	if ref == 0 {
		return true
	}
	L := b.vm.state
	lua.RawGetI(L, lua.LUA_REGISTRYINDEX, lua.Integer(ref))
	lua.RawGetI(L, lua.LUA_REGISTRYINDEX, lua.Integer(b.self))
	args := 1
	if hook != luaOnStart && hook != luaOnDestroy {
		lua.PushNumber(L, lua.Number(dt))
		args++
	}
	if lua.PCall(L, args, 0, 1) == lua.LUA_OK {
		return true
	}
	// Stop only the faulty hook. Other instances and phases keep running.
	slog.Error("disabled Lua component callback", "script", b.filename, "entity", ctx.Entity.Name(),
		"phase", luaHookNames[hook], "error", lua.ToGoString(L, -1))
	lua.Pop(L, 1)
	lua.LuaL_Unref(L, lua.LUA_REGISTRYINDEX, ref)
	b.hooks[hook] = 0
	return false
}

// Reflection is confined to attachment. Named asset and entity IDs are strings.
func pushGameplayField(L *lua.State, value any) error {
	v := reflect.ValueOf(value)
	switch v.Kind() {
	case reflect.Bool:
		lua.PushGoBoolean(L, v.Bool())
	case reflect.String:
		lua.PushGoString(L, v.String())
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		lua.PushInteger(L, v.Int())
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		if v.Uint() >= 1<<63 {
			return errors.New("unsigned value exceeds Lua integer range")
		}
		lua.PushInteger(L, lua.Integer(v.Uint()))
	case reflect.Float32, reflect.Float64:
		lua.PushNumber(L, v.Float())
	case reflect.Struct:
		lua.NewTable(L, 0, v.NumField())
		for i := range v.NumField() {
			f := v.Type().Field(i)
			if !f.IsExported() {
				continue
			}
			key := f.Tag.Get("field")
			if key == "" {
				key = f.Name
			}
			if err := pushGameplayField(L, v.Field(i).Interface()); err != nil {
				return err
			}
			lua.SetField(L, -2, lua.StringToBytes(key))
		}
	case reflect.Array, reflect.Slice:
		lua.NewTable(L, v.Len(), 0)
		for i := range v.Len() {
			if err := pushGameplayField(L, v.Index(i).Interface()); err != nil {
				return err
			}
			lua.RawSetI(L, -2, lua.Integer(i+1))
		}
	default:
		return fmt.Errorf("unsupported Lua field %T", value)
	}
	return nil
}

func pushGameplayEntity(L *lua.State, ctx Context) {
	e := ctx.Entity
	lua.NewTable(L, 0, 11)
	bind := func(name string, f lua.CFunction) {
		lua.PushGoFunction(L, f)
		lua.SetField(L, -2, lua.StringToBytes(name))
	}
	bind("id", func(L *lua.State) int { lua.PushGoString(L, string(e.Id())); return 1 })
	bind("name", func(L *lua.State) int { lua.PushGoString(L, e.Name()); return 1 })
	bind("find", func(L *lua.State) int {
		target := ctx.Host.EntityById(EntityId(lua.ToGoString(L, 2)))
		if target == nil || target.IsDestroyed() {
			lua.PushNil(L)
		} else {
			pushGameplayEntity(L, Context{Host: ctx.Host, Entity: target})
		}
		return 1
	})
	get := func(name string, read func() matrix.Vec3) {
		bind(name, func(L *lua.State) int {
			for _, n := range read() {
				lua.PushNumber(L, lua.Number(n))
			}
			return 3
		})
	}
	set := func(name string, write func(matrix.Vec3)) {
		bind(name, func(L *lua.State) int {
			if e.IsDestroyed() {
				return lua.LuaL_Error(L, lua.StringToBytes("entity has been destroyed"))
			}
			var v matrix.Vec3
			for i := range v {
				v[i] = matrix.Float(lua.LuaL_CheckNumber(L, i+2))
				if matrix.IsInf(v[i], 0) || matrix.IsNaN(v[i]) {
					return lua.LuaL_ArgError(L, i+2, lua.StringToBytes("expected a finite number"))
				}
			}
			write(v)
			return 0
		})
	}
	get("position", e.Transform.Position)
	get("rotation", e.Transform.Rotation)
	get("scale", e.Transform.Scale)
	set("setPosition", e.Transform.SetPosition)
	set("setRotation", e.Transform.SetRotation)
	set("setScale", e.Transform.SetScale)
	set("translate", e.Transform.AddPosition)
	set("rotate", e.Transform.AddRotation)
	command := func(L *lua.State, err error) int {
		lua.PushGoBoolean(L, err == nil)
		if err != nil {
			lua.PushGoString(L, err.Error())
			return 2
		}
		return 1
	}
	bind("moveTo", func(L *lua.State) int {
		var goal matrix.Vec3
		for i := range goal {
			goal[i] = matrix.Float(lua.LuaL_CheckNumber(L, i+2))
		}
		var profile string
		if lua.GetTop(L) >= 5 {
			profile = lua.ToGoString(L, 5)
		}
		return command(L, ctx.Host.Navigation().MoveTo(e.Id(), goal, profile))
	})
	bind("followRoute", func(L *lua.State) int {
		return command(L, ctx.Host.Navigation().FollowRoute(e.Id(), EntityId(lua.ToGoString(L, 2))))
	})
	bind("navStatus", func(L *lua.State) int {
		lua.PushGoString(L, string(ctx.Host.Navigation().NavStatus(e.Id())))
		return 1
	})
	bind("cancelMove", func(L *lua.State) int {
		ctx.Host.Navigation().CancelMove(e.Id())
		return 0
	})
	bind("setSilhouette", func(L *lua.State) int {
		if !lua.IsBoolean(L, 2) {
			return lua.LuaL_ArgError(L, 2, lua.StringToBytes("expected a blocking state"))
		}
		lua.PushGoBoolean(L, ctx.Host.Navigation().SetSilhouette(e.Id(), lua.ToBoolean(L, 2) != 0))
		return 1
	})
}
