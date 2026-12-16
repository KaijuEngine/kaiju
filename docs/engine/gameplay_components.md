# Gameplay components

Choose **Create → Gameplay component...**, enter a name such as `Spinner`
and keep the default `src/gameplay` folder. Kaiju writes a unique ID into
the new Go source file. Commit that file with the project.
Select an entity in Stage, choose **Add component**, and search by name,
language or ID. Edit the fields in the inspector and press Play. Rebuild
through Kaiju after changing the component's source.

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
The marker gives the component a stable ID. Without it Kaiju uses
the last segment of the package path and the type name. The optional `field`
tag sets the authored field key. Preserve these keys when renaming Go
declarations. Assigning a new key does not migrate existing content. Keep
the underlying POD names unique too. Release archives use the current layout.

## Patrols, cover and pickups

The built-in components below describe an XZ playfield. Choose **Create →
Patrol with waypoints**, **Cover** or **Pickup** to place an empty object
at the Stage view focus. These commands create gameplay data. For imported
models, select the existing object and use **Add component** instead.
The [Lua example](../examples/automation/patrol.lua) creates a small test
scene using the same components.

1. Add **Patrol** to the guard. Set **Speed** in world units per second,
   **Wait** in seconds, **SightRange** in world units and **SightAngle** in
   degrees across the full cone. **ContactRadius** permits a nearby target
   behind the guard, subject to sight range and cover.
2. The Create menu supplies two waypoints. Duplicate a child for more stops.
   For an existing guard, add empty entities as direct children and give
   each a **Waypoint**. Drag each into place and set **Order**. Smaller
   values come first. Ties follow sibling order. Negative **Wait** inherits
   the guard's wait. Zero skips it.
   Select the guard or a waypoint to see the teal route and amber sight
   outline toward the first distinct stop.
3. Add **Cover** to a case or wall. **Size** is its full local width and
   depth. **Offset** shifts the center in local XZ. The selected outline
   follows rotation and scale. Move a case, then select the patrol to check
   how the case clips its view.
4. Add **Pickup** to an item and choose a game-defined **Kind** such as
   `ruby` or `key`. The ring shows the trigger **Radius** in world units.
5. Select the guard root and choose **Create → Template selected** to
   include its route. In Stage's content browser, double-click the template
   to place an instance at the camera focus, or drag it into the viewport.
   Edit its speed or child positions and save the stage to keep those edits
   local. Template creation also works for cases and items.

The game supplies movement and pickup rules. Import
`gameplay "kaijuengine.com/engine_entity_data/engine_entity_data_gameplay"`.
After stage load, call `gameplay.Route(guard)` **before** moving the guard.
Keep the returned world-space stops for the whole patrol, including restarts.
The waypoint children move with the parent. Read settings with
`engine.GetComponent[gameplay.Patrol](guard)` and the corresponding
`Cover` and `Pickup` types. Call `cover.Box(&entity.Transform)` for each
obstacle, rebuilding the box when it moves or changes size. Use
`box.Contains(point, padding)` for movement. Pass the same boxes to
`patrol.Sees(origin, forward, target, boxes)` and
`patrol.Fan(nil, origin, forward, boxes, 64)`. The fan returns 65 clipped
perimeter points for 64 triangles sharing the origin. Contact is a separate
distance test and is outside the cone preview.

## Hide and restore a pickup

Call `entity.Deactivate()` when the player collects a pickup and `entity.Activate()` to restore it on a retry. Stage mesh draws follow their entity and its parents, including linked shadow passes. A pickup hidden before its parent was deactivated stays hidden when the parent returns.

For drawings created in Go, register each instance with `entity.StoreShaderData(drawing.ShaderData)` to get the same behavior. Assigning the transform alone only connects movement. If you hide an individual draw with `drawing.ShaderData.Deactivate()`, call its own `Activate()` to show it again. The entity must also be active.

## Migrate saved data

For an existing component, pin its **existing** registration key before
renaming the package or type. For example, use `//kaiju:component gameplay.Spinner`
if the stage already uses `gameplay.Spinner`. Copy the old saved field name into
a `field` tag before renaming a Go field. For a name that already changed,
`formerly:"Velocity,Rate"` accepts either historical key. Collisions leave
the original binding unresolved.

For more involved changes, keep the ID and declare one step for each
version. Here an old `Speed` string becomes a numeric `speed` and existing
entities get a different initial value for `enabled` than new attachments.

```go
//kaiju:component gameplay.Spinner
//kaiju:version 2
//kaiju:migrate {"from":1,"rename":{"Speed":"speed"},"convert":{"speed":"float"},"defaults":{"enabled":false}}
type Spinner struct {
    Speed   matrix.Float `field:"speed" default:"90"`
    Enabled bool         `field:"enabled" default:"true"`
}
```

Unversioned stage bindings start at version 1. Each step renames keys
simultaneously, converts selected scalars (`int`, `uint`, `float`, `bool` or
`string`), then fills missing keys. Existing zero and false values survive.
Use `{"from":2}` for a compatible step from 2 to 3. Field aliases apply
after the steps. Keep migration history in source. The next editor save
records the current keys and version. Failed migrations and newer bindings
retain their original data in the editor and block release packaging.
Rebuild release archives from authored stages after changing a layout.

## Author a Lua component

Save a literal return table in a `*.component.lua` file under `src`. Kaiju
compiles the declaration for discovery without executing it. Put logic in
inline callbacks. The build embeds the validated script and generates its
typed storage and lifecycle hooks. No Go wrapper file needs to be authored.

```lua
return {
    id = "gameplay.Spinner",
    name = "Spinner",
    version = 2,
    migrations = {
        {from=1, rename={Speed="speed"}, convert={speed="float"}, defaults={enabled=false}},
    },
    fields = {
        speed = {type="float", default=90, min=-360, max=360},
        enabled = {type="bool", default=true},
    },
    update = function(self, dt)
        if self.enabled then self.entity:rotate(0, self.speed * dt, 0) end
    end,
}
```

This can replace the Go component above. Keep only one implementation of
an ID in the build. Keeping the ID, schema version, migration history and
field keys lets existing stages move between languages. Lua table keys
are the saved names. Use `formerly={"Velocity","Rate"}` for field aliases.

The optional callbacks are `start(self)`, `update(self, dt)`,
`fixedUpdate(self, dt)`, `lateUpdate(self, dt)` and `destroy(self)`. Each
attachment gets its own environment and `self` table initialized from
authored values. Changes to `self` during play stay in that instance.
An error disables the failing callback and logs a traceback. A failed
start stops the instance. One Lua VM serves each host.

Lua fields support numbers (`float`, `int`, `uint`), `bool`, `string`, `vec2`,
`vec3`, `vec4`, `color`, `entity` and `content`. Give content fields a
`contentType` such as `"Texture"`. Vectors and colors are one-based arrays.
Use signed 64-bit integer range for Lua. References arrive as ID strings.
`self.entity` is reserved for the owner. Use `self.entity:find(self.target)`
to resolve an entity ID, checking for `nil`. Entity handles expose `id()`,
`name()`, `position()`, `rotation()` and `scale()`. Transform getters return
three numbers. Use `setPosition`, `setRotation`, `setScale`, `translate` or
`rotate` with three numbers. Angles are in degrees.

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

## Manually binding an existing Lua VM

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
