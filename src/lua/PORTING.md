# Lua 5.5.1 in Kaiju

The `kaijuengine.com/lua` package is the pure Go port from Adventure. File names and internal function names follow Lua 5.5.1 so the VM can be compared with the upstream sources. The Lua copyright and permission notice is in [Lua-MIT.txt](../../licenses/third-party/Lua-MIT.txt).

## Embedding

Use `LuaL_NewState` to create an arena-backed state, `OpenLibs` to open the standard libraries, and `Close` to release the state. `NewStateWithArena` accepts an explicit seed. Each state and its coroutines share one VM and require serialized access. Independent VMs can run concurrently.

The low-level stack API accepts the active `*lua.State` as its first argument. In a Go callback, use the state supplied by Lua so stack operations also work inside coroutines. Register a capturing Go function with `PushCClosure` and at least one upvalue to preserve its identity and keep its captures alive. Light functions use the function's code address as their identity.

The arena stores the Lua object graph in byte slices. Lua's collector traces that graph. Go values referenced only from the arena need a Go-side root for their lifetime. Protected Lua errors unwind with a typed panic and return a status from `PCall`. Both `DoString` and `DoFile` return true on failure and leave the error on the Lua stack.

Kaiju's `plugins` package owns the plugin sandbox, reflected Go objects and asset loading. Use `plugins.NewScriptVM` for an engine script or `plugins.LaunchPlugins` for a plugin directory. The editor uses these same bindings for `lua.runScript`.

## Tests

Run these commands from the engine's `src` directory. Set `CGO_ENABLED=0` when testing the standalone Lua package.

```sh
go test ./lua
go test -tags luatest ./lua
go test -tags "luatest phase9" -run TestPhase9OfficialSuite -v ./lua
```

The `luatest` build runs the compiler corpus and tagged VM and standard-library tests. The optional Phase 9 runner reports an outcome for each upstream Lua script. Read its per-script output, since a logged Lua error does not fail the Go test. Each case uses a temporary fixture directory. The standalone C interpreter, CLI harness and dynamically loaded C modules are outside this Go package.
