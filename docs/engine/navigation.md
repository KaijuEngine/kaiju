# Navigation

Use `engine/systems/navigation` to bake collision triangles into tiled surfaces.
Pass the result to an independent planner per simulation. The optional
`navigation/agents` package follows routes and handles steering, movement,
obstacles and replay. The existing grid and A* APIs remain available.

## Author navigation in Stage

Start with [navigation with Lua and MCP](automation_navigation.md) for a
complete Stage and Play example. Stages opt in through components. Place
one **NavigationSettings** on a named entity and add **NavigationSurface**
to each participating mesh. Use the inspector to set the following values.

| Component | Authoring controls |
| --- | --- |
| NavigationSettings | Default profile, layer mask, node budget per tick and sector size |
| NavigationProfile | Unique name, radius, height, step, grade, speed and swim speed. Without profiles the Stage uses the built-in walker. |
| NavigationSurface | Choose walkable, obstacle or ignore. Use mesh, static non-sensor Box3D collision or a named procedural provider as the source. |
| NavigationWater | Scale a horizontal XZ plane and set depth and current. Enable swimming on the profile. |
| NavigationCut | Transform a unit box to remove the area permanently. |
| NavigationSilhouette | Transform a unit box, optionally assign a moving owner and check Disabled for an initially open passage. Layer must overlap the Stage layer mask. Zero uses layer 1. |
| NavigationAgent | Choose a profile, feet offset, optional Box3D collision and optional starting route. |
| NavigationRoute | Add immediate children as ordered stops. Choose a profile and optionally loop. |
| NavigationLink | Place both endpoints at foot height, reference the target entity, set search radius and choose one-way or bidirectional traversal. |

Keep navigation geometry static. Represent moving obstacles with silhouettes
and change physical collision separately. Static template instances contribute
at bake time. Spawned templates can add dynamic agents, routes and silhouettes.
The baker approximates spheres and capsule caps with triangles. An editor
extension can use `navcook.RegisterProvider` to supply world-space triangles
and cuts. Register it in every process that cooks the project.

Save the Stage to bake. Kaiju writes editable components to the Stage, a
versioned index to `.kaiju/navigation/<stage-id>.knav` and compressed tiles
to separate sector files. Keep the Stage and source assets in version control.
Debug packaging rebuilds missing or damaged products. Release packaging
includes navigation for reachable Stages in the game archive. A mesh reimport
or a static edit invalidates affected tiles. Runtime door changes leave the
authored cache untouched. Check `navigation.stage` for cache status and
`project.validate` for bake errors, including disconnected route stops.

After loading the Stage, check `loaded.Navigation.Error()` and use
`host.Navigation().MoveTo(id, goal, "")` with an agent's entity ID and
a world-space destination. The host ticks movement automatically.
`NavStatus(id)`, `CancelMove(id)`, `FollowRoute(id, routeID)` and
`SetSilhouette(ownerOrBoxID, enabled)` use that same service. A closed
door can unblock a waiting agent when opened. Explicit links cross in a
straight line without floor projection or Box3D sweeps. Their endpoints
must be in the same or adjacent 16 m tiles.

Set SectorSize to a positive multiple of 16 to bake a regional graph.
All sectors load by default. For a smaller initial window, set
`host.NavigationWindow` before loading. Pass the complete next window
to `host.Navigation().SetDetail(sectors)` and reacquire the planner after
each successful swap. Use zero SectorSize for a single unstreamed mesh.

## Walk through a gate

This example builds a corridor, starts a move and opens a gate after one
second. The same request resumes when the passage clears.

```go
package example

import (
    "context"
    "fmt"

    nav "kaijuengine.com/engine/systems/navigation"
    "kaijuengine.com/engine/systems/navigation/agents"
)

func Walk(ctx context.Context) (nav.Position, error) {
    floor := nav.Source{Faces: []nav.Face{
        {Area: nav.Walk, Points: [3]nav.Position{{0,0,0}, {20,0,4}, {20,0,0}}},
        {Area: nav.Walk, Points: [3]nav.Position{{0,0,0}, {0,0,4}, {20,0,4}}},
    }}
    profile := nav.Profile{Name:"human", Radius:.2, Height:1, Step:.11, Grade:1, Speed:2}
    mesh, err := (nav.TerrainBaker{}).Bake(ctx, floor, []nav.Profile{profile}, nil)
    if err != nil { return nav.Position{}, err }
    planner, err := nav.Open(mesh, nil)
    if err != nil { return nav.Position{}, err }
    world, err := agents.New(planner, agents.Options{})
    if err != nil { return nav.Position{}, err }
    box := nav.Box{Center:nav.Position{10,.5,2}, Half:nav.Position{.2,1,3}}
    if err := world.BindSilhouette("gate", "", box, true); err != nil { return nav.Position{}, err }
    if err := planner.ApplyChanges(); err != nil { return nav.Position{}, err }
    if err := world.MoveTo("actor", nav.Position{1,0,2}, nav.Position{19,0,2}, profile.Name); err != nil {
        return nav.Position{}, err
    }
    defer world.CancelMove("actor")
    for tick := range 720 {
        if tick == 60 { world.SetSilhouette("gate", false) }
        if err := world.Step(1.0/60, 128); err != nil { return nav.Position{}, err }
        if a, ok := world.Agent("actor"); ok && a.Status == nav.Arrived {
            return a.Position, nil
        }
    }
    return nav.Position{}, fmt.Errorf("walk ended with status %s", world.NavStatus("actor"))
}
```

## Choose geometry and profiles

Use metres and world-space coordinates. Y points up. The position of an
agent is at its feet. Supply upward-facing surfaces as `Walk`, obstructions
as `Solid` and surface water as `Swim` with a depth at each vertex. Use
`Source.Cuts` for oriented boxes that permanently exclude space. Box rotations
use degrees and `Half` holds half extents. Use `PositionFromVec3` and `ToVec3`
to cross the float32 Detour boundary in F64 builds.

Grade is rise divided by run. Speed and swim speed are in metres per second.
Zero swim speed limits a profile to walking. Profiles with identical clearance
share baked layers. Pass a previous mesh to `Bake` to reuse unchanged tiles.
Inspect `Mesh.ContentCost` for resident and decoding memory estimates.

## Run a simulation

Keep the planner, all queries and the movement world on one simulation thread.
Use `world.Step` once per fixed tick. It also advances the underlying planner.
Set the node expansion budget per tick. At most one dirty layer rebuilds per
step. Call `ApplyChanges` before offline queries that need the final surface.

* For custom movement, use `Request`, `Step`, `Result`, `SetPosition` and
  `Cancel` directly. Copy borrowed result points before the next step.
  A partial route can be followed while the remainder is still being searched.
* Bind a moving box by calling `SetOwner` with its world pose and active
  state before `BindSilhouette`. Unscaled owners need scale `{1,1,1}`.
  Update the pose as it changes. Toggling the owner affects all its boxes.
  A permanent disconnection reports `unreachable`. A closed passage that
  could reopen reports `blocked`.
* Navigation cuts and physical collision are independent. To check physics,
  return an `*agents.Box3D` with the world, query filter and agent's own body
  from `Options.Collision`. Perform queries outside the physics step.
  Use `Moved` to synchronize the scene and `SetPosition` after a teleport.
* Provide the planner's current sampler and the motor's `Options.Water` from
  the same field. Use `SetWaterWalkway` for temporary walking surfaces.
* Use `SetObservers` to schedule distant movement less frequently. Read
  `DisplayPose` for interpolated presentation and `Agent` for simulation state.

## Inspect, stream and replay

Use `VisitPolygons` with world bounds to inspect active surfaces. `Trace`
returns the area of each segment. `BakePath` projects named stops and times
every leg, including loop closure. Both offline operations step the planner.

Build a `CookRegionGraph` with a sector size divisible by 16. Use `Mesh.Detail`
and `OpenStream` to start with a subset of sectors. Request nearby tiles with
`NearbyDetail`, open a fresh detail world and call `WithDetail` on the owner
of the simulation. Install the replacement only on success. Requests retain
their IDs while their detailed routes change.

Call `Capture` on the agent world, or on the planner if using it directly.
Call `Restored` against the same bake and resident sectors. Keep the returned
world only after related game and physics state validates. The game supplies
the matching external simulation state and callback implementations.

For a loaded Stage, call `host.Navigation().Capture()` at a fixed tick
boundary. This also saves agent transforms, progress along authored routes
and silhouette switches. Call `commit, err := host.Navigation().DecodeCheckpoint(data)`
against the same Stage, bindings, bake and resident sectors. Check the error,
validate the rest of the game checkpoint, then call `commit()` once before
the next tick. Reacquire the world and planner after committing. Restore
entity lifetimes, activation, non-agent transforms and physics state through
the game's own checkpoint.
