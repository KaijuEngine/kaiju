// Package scripting executes text-only Lua in a fresh, bounded automation VM.
package scripting

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"strings"
	"time"

	"kaijuengine.com/lua"
)

// Call dispatches an operation. The implementation must authorize each request
// and respect the caller's context while waiting for engine or GPU work.
type Call func(name string, args map[string]any) (any, error)

const (
	DefaultTimeout  = 30 * time.Second
	maxSource       = 1 << 20
	maxOutput       = 64 << 10
	maxArena        = 64 << 20
	maxInstructions = 20_000_000
	hookInterval    = 1024
)

var (
	arenas          lua.ArenaCache
	errMemory       = errors.New("Lua memory limit exceeded")
	errInstructions = errors.New("Lua instruction limit exceeded")
	errOutput       = errors.New("Lua print output limit exceeded")
)

// A host interruption must unwind through Lua pcall/xpcall handlers. In
// particular, throwing a Lua error from a count hook can disable future hooks.
type interruption struct{ err error }

// Run installs the trusted bindings in prelude, then evaluates script. Results
// are JSON-compatible values. Multiple returns are reported as an array.
func Run(ctx context.Context, script, prelude string, call Call) (value any, output string, err error) {
	return RunWithTimeout(ctx, DefaultTimeout, script, prelude, call)
}

// RunWithTimeout lets a trusted launcher set the wall-clock budget. A shorter
// parent deadline and the VM's instruction and memory limits still apply.
func RunWithTimeout(ctx context.Context, timeout time.Duration, script, prelude string, call Call) (value any, output string, err error) {
	if err := ctx.Err(); err != nil {
		return nil, "", err
	}
	if len(script) > maxSource {
		return nil, "", errors.New("Lua source exceeds 1 MiB")
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	var out strings.Builder
	remaining := maxInstructions
	var arena *lua.Arena
	check := func() {
		if err := ctx.Err(); err != nil {
			panic(interruption{err})
		}
		if arena.Exhausted() {
			panic(interruption{errMemory})
		}
	}
	poll := func() {
		check()
		remaining -= hookInterval
		if remaining < 0 {
			panic(interruption{errInstructions})
		}
	}
	arena = arenas.NewLimitedArena(maxArena, poll)
	defer func() {
		output = out.String()
		switch failure := recover().(type) {
		case nil:
		case interruption:
			err = failure.err
		default:
			err = fmt.Errorf("Lua execution failed: %v", failure)
		}
		if arena.Exhausted() {
			err = errMemory
		}
		if err != nil {
			value = nil
		}
	}()
	L := lua.NewState(lua.ArenaAlloc, arena, lua.LuaL_MakeSeed(nil))
	if L == nil {
		return nil, "", errMemory
	}
	hook := func(*lua.State, *lua.Debug) { poll() }
	// Lua stores the hook inside opaque arena bytes, invisible to Go's GC.
	defer runtime.KeepAlive(hook)
	defer arenas.Close(L)
	lua.SetHook(L, hook, lua.LUA_MASKCOUNT, hookInterval)
	lua.OpenSelectedLibs(L, lua.LUA_GLIBK|lua.LUA_MATHLIBK|lua.LUA_STRLIBK|lua.LUA_TABLIBK|lua.LUA_UTF8LIBK, 0)
	for _, name := range []string{"load", "loadfile", "dofile", "collectgarbage", "warn"} {
		unset(L, name)
	}
	lua.GetGlobal(L, lua.StringToBytes("string"))
	lua.PushNil(L)
	lua.SetField(L, -2, lua.StringToBytes("dump"))
	lua.Pop(L, 1)

	bind(L, "print", func(state *lua.State) int {
		for i, n := 1, lua.GetTop(state); i <= n; i++ {
			lua.LuaL_TolString(state, i, nil)
			if int(lua.RawLen(state, -1))+out.Len()+1 > maxOutput {
				panic(interruption{errOutput})
			}
			if i > 1 {
				out.WriteByte('\t')
			}
			out.WriteString(lua.ToGoString(state, -1))
			lua.Pop(state, 1)
		}
		if out.Len() >= maxOutput {
			panic(interruption{errOutput})
		}
		out.WriteByte('\n')
		return 0
	})
	bind(L, "__call", func(state *lua.State) int {
		check()
		if call == nil || lua.Type(state, 1) != lua.LUA_TSTRING {
			return fail(state, "expected an operation name")
		}
		name := lua.ToGoString(state, 1)
		args := map[string]any{}
		if !lua.IsNoneOrNil(state, 2) {
			raw, err := newDecoder(state).read(2)
			if err != nil {
				return fail(state, err.Error())
			}
			var ok bool
			if args, ok = raw.(map[string]any); !ok {
				return fail(state, "operation arguments must be a string-keyed table")
			}
		}
		v, err := call(name, args)
		check()
		if err != nil {
			return fail(state, err.Error())
		}
		if err := push(state, v, 0); err != nil {
			return fail(state, err.Error())
		}
		return 1
	})
	if prelude != "" {
		if err := lua.DoStringNamed(L, prelude, "=kaiju"); err != nil {
			return nil, "", err
		}
		lua.SetTop(L, 0)
	}
	// Only the trusted bindings may define metatables. In particular user
	// scripts cannot install finalizers that execute during VM teardown.
	unset(L, "setmetatable")
	unset(L, "getmetatable")
	check()
	if err := lua.DoStringNamed(L, script, "=automation"); err != nil {
		return nil, "", err
	}
	check()
	d := newDecoder(L)
	n := lua.GetTop(L)
	if n == 1 {
		value, err = d.read(1)
	} else if n > 1 {
		values := make([]any, n)
		for i := range values {
			values[i], err = d.read(i + 1)
			if err != nil {
				return nil, "", err
			}
		}
		value = values
	}
	check()
	return value, "", err
}

func unset(L *lua.State, name string) {
	lua.PushNil(L)
	lua.SetGlobal(L, lua.StringToBytes(name))
}

func bind(L *lua.State, name string, fn lua.CFunction) {
	// One upvalue roots the closure. PushGoFunction converts host panics to
	// catchable Lua errors, which would let scripts swallow interruptions.
	lua.PushNil(L)
	lua.PushCClosure(L, fn, 1)
	lua.SetGlobal(L, lua.StringToBytes(name))
}

func fail(L *lua.State, message string) int {
	lua.PushGoString(L, message)
	return lua.Error(L)
}
