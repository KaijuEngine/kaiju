# Gameplay components

Kaiju discovers exported, non-generic Go structs and generates a typed loop
for each update phase they implement. Use pointer receivers for mutable state.

```go
package gameplay

import (
    "kaijuengine.com/engine"
    "kaijuengine.com/matrix"
)

//kaiju:component spinner
type Spinner struct {
    Speed matrix.Float `field:"speed" default:"90"`
    angle matrix.Float
}

func (s *Spinner) Start(ctx engine.Context) {
    s.angle = ctx.Entity.Transform.Rotation()[1]
}

func (s *Spinner) Update(ctx engine.Context, dt matrix.Float) {
    s.angle += s.Speed * dt
    r := ctx.Entity.Transform.Rotation()
    r[1] = s.angle
    ctx.Entity.Transform.SetRotation(r)
}
```

The inspector exposes exported fields. Private state stays out of saved stages.
The optional marker gives the component a stable ID. Without it Kaiju uses
the last segment of the package path and the type name. The optional `field`
tag sets the authored field key. Preserve these keys when renaming Go
declarations. Assigning a new key does not migrate existing content. Keep
the underlying POD names unique too. Release archives use the current layout.

## Choose the lifetime

* A stage binding with only `Init(*engine.Entity, *engine.Host)` is disposable.
  The engine releases its reference after initialization. Existing explicit
  registrations still work.
* Any of the five methods below makes a component persistent. A persistent
  component can also implement Init. Use `//kaiju:component` with or without
  an ID to retain a data-only or Init-only struct.
* `AddComponent` always creates a persistent instance. Runtime-only types
  outside editor discovery use the native method adapter.

| Method | When it runs |
| --- | --- |
| `Start(engine.Context)` | Once after the group's Init calls, on first activation |
| `Update(engine.Context, matrix.Float)` | Every simulation frame before the manual Updater |
| `FixedUpdate(engine.Context, matrix.Float)` | Each fixed tick, before the physics step |
| `LateUpdate(engine.Context, matrix.Float)` | After fixed simulation and before the manual LateUpdater |
| `Destroy(engine.Context)` | Once on removal of an initialized instance, even if inactive |

Stage loading creates all persistent instances before calling Init in the
existing initialization phases. Runtime attachments are queryable immediately
and join the next frame's initialization group. A component removed before
admission gets neither Init nor Destroy.

Managed callbacks run sequentially on the host thread. Order within each
update phase is unspecified. Disabling an entity preserves its state. The
current phase can finish its scheduled calls. Removal hides the instance
from queries immediately and defers cleanup to frame end.

Manual callbacks registered with `host.Updater.AddUpdate` remain independent.
They can run concurrently, even for disabled entities. Remove their IDs
explicitly during cleanup. Keep entity and component changes on the host
thread. Use `host.RunOnMainThread` to hand off work from workers.

## Access components

```go
//kaiju:component health
type Health struct {
    Maximum int `default:"100"`
}

func configure(h *engine.Host) {
    e := h.NewEntity()
    hp := engine.AddComponent(e, Health{Maximum: 100})
    ref := engine.RefComponent(e, hp)
    if engine.HasComponent[Health](e) {
        engine.MustGetComponent[Health](e).Maximum += 10
    }
    all := engine.GetComponents[Health](e)
    all = engine.GetComponents(e, all) // Reuse the snapshot buffer.
    if v, ok := ref.Get(); ok {
        engine.RemoveComponent(e, v)
    }
}
```

`engine.NewEntity(h.WorkGroup())` also works on a host from `engine.NewHost`.
`AddComponent[Health](e)` returns a pointer to a zero value. Tag defaults
apply to authored stage bindings. Supply a value for dynamic construction.
`GetComponent[T](e)` returns a pointer and a boolean. Singular operations
select the newest live attachment. Plural results are newest first.
`RemoveComponent[T](e)` accepts an optional pointer to choose an instance.

Pointers stay stable during pool growth. Slots are reused after removal.
Keep a `ComponentRef[T]` across frames when the lifetime is uncertain. Its
`Get` and `Remove` check the generation. Capture the reference on attachment
to distinguish zero-size values, whose Go addresses can coincide.

## Fixed ticks and windowless tests

The host shares one clock with physics. It defaults to 60 Hz and five
catch-up ticks. Configure it through `h.FixedClock()`. A fixed subscriber
works without a physics world. An idle clock discards backlog. Pausing
stops gameplay and a single step advances exactly one tick.

```go
h := engine.NewHost("test", nil, nil)
e := h.NewEntity()
engine.AddComponent(e, Spinner{Speed: 90})
h.AdvanceSimulation(1.0/60)
```

Use this on a windowless test host for simulation-only gameplay.
`AdvanceSimulation` skips window input, UI, frame callbacks and rendering.
The normal host loop already advances simulation.

## Lua callbacks

Use a loaded `plugins.LuaVM` and bind only globals defined by the script.

```go
actor, err := engine.AttachLuaComponent(e, vm, engine.LuaCallbacks{
    Update: "tick", Destroy: "finish", SuspendAfter: 60,
})
```

Callbacks take the entity ID string (empty for an unassigned ID) and
delta seconds, with zero delta for Start and Destroy. The caller owns the VM
and keeps it open through cleanup. Handle the returned error before using
the attachment.

```lua
function tick(id, dt)
    -- Simulate this entity.
end

function finish(id)
    -- Release script state for this entity.
end
```

A failed call logs a traceback and lets other callbacks continue. Repeated
identical failures are deduplicated. Consecutive failures suspend the
affected callback at the configured threshold (default 60). Use
`actor.Failure("Update")` to inspect errors, `actor.Reset()` after successfully
reloading globals, and `actor.Detach()` to request removal.

## Performance checks

Generated loops traverse dense active indices in stable typed chunks. Empty
chunks are available for reuse. The allocation checks cover warmed scheduling.
User code, Lua execution, pool growth, snapshots and stage loading have
separate costs. Run these commands from the engine's `src` directory.

```sh
go test ./engine ./engine/stages ./plugins ./platform/concurrent
go test -run '^$' -bench 'Benchmark(Component|UpdaterConcurrent)' -benchmem ./engine
go test -tags=debug,editor,filedrop,rawsrc ./editor/codegen/... ./editor/project/...
```

The dispatch benchmark mirrors generated code with simple arithmetic and
two entity owners. The project integration test compiles an actual registry
and checks the generated lifecycle on a windowless stage.
