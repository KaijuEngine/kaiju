# Typed Stage references

A Stage Reference connects a role such as `Player` to an entity ID. Renaming an actor or giving two actors the same display name leaves the connection intact. Different stages can use the same Go struct with different targets.

## Assign a role

1. Create or select the actor you want the game to use.
2. Choose **Create → Stage Reference**. With one actor selected the editor pre-fills **Target** and suggests the current name for **Role**. Change the role to `Player`. Click **Target** to pick another actor, or drag the actor from the hierarchy onto the field. Store the reference on a separate object so deleting the actor leaves a broken link that the editor can flag.
3. For a list, create one reference per target with the same role, for example `Guards`. Enable **Many** on each. List order follows the reference objects in stage traversal order. Each target must be distinct within that list.
4. Optionally require one component by entering its schema ID in **Component**. Built-in shortcuts include `patrol`, `waypoint`, `cover`, `pickup`, `sound`, `music` and `camera`. **Trigger** requires a matching sound or music event with a clip assigned on the target.
5. Choose **View → Check Stage References** to select the first broken assignment. Repair its role, target or constraints in Details. Save the stage as usual.

Keep one Stage Reference component per reference object. A single actor can be assigned to different roles. Duplicate a hierarchy containing both a reference and its target to retarget the copy automatically. Change the copied role or turn both assignments into a list before launch.

## Bind in Go

Define the roles the game needs. In this example the two guard entities each have a Patrol component. The camera and other unused roles can stay out of this struct.

```go
package game_host

import (
    "kaijuengine.com/engine"
    "kaijuengine.com/engine/stages"
    gameplay "kaijuengine.com/engine_entity_data/engine_entity_data_gameplay"
)

type Scene struct {
    Player *engine.Entity
    Watch []stages.Component[gameplay.Patrol] `stage:"Guards"`
}

func bindScene(loaded stages.LoadResult) (Scene, error) {
    return stages.Bind[Scene](loaded)
}
```

Call `bindScene(mainStage)` in `GameHost.MainLoaded` and check its error before registering updates. On success `scene.Player` is the selected actor. For each entry in `scene.Watch`, `entry.Entity` gives the guard and `entry.Get()` returns the patrol pointer and a boolean. Check that boolean if the component can be removed during play. Snapshot `gameplay.Route(entry.Entity)` before moving guards. See [patrols and cover](gameplay_components.md#patrols-cover-and-pickups).

Fields use the exact role name unless a `stage` tag overrides it. Use `stage:"-"` to ignore a field. Single roles bind to `*engine.Entity` or `stages.Component[T]`. Many roles bind to slices of those types. Use a component field for a registered typed component, or an entity field for legacy behaviors such as sound sources. Bind again when loading another stage.

The editor checks authored links before launching the requested stage. Release packaging also checks each packed stage. Use the Component and Trigger fields for checks that should run before launch. Required roles declared only in Go, field types and typed component counts are checked when calling Bind. It returns a zero value and an error on failure. The editor cannot infer an undeclared reference after the reference object itself has been deleted.

## Automate and inspect

Run [stage_references.lua](../examples/automation/stage_references.lua) on a blank stage. It creates the roles above, verifies a rename and returns a report without saving. Use the normal Stage save operation when ready.

```lua
local s = kaiju.stage.current()
local actor = s:get("Pip")
local ref = s:create("reference", {
    name="Player link", fields={Role="Player", Target=actor.id}
})
local report = kaiju.stage.references{}
assert(report.valid and report.roles.Player[1] == actor.id)
```

Both headless and attached sessions support `inspect stage.references`. The report has `valid`, `roles` containing arrays of target IDs, and `issues` with the reference entity's `id`, `role` and `message`. Check `valid` before using the returned roles. An attached editor also exposes `stage.spawnReference` and `stage.checkReferences` through `actions.run` in the Stage workspace.
