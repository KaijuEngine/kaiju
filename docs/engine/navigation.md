# Navigation

Use `engine/systems/navigation` to bake collision triangles into tiled surfaces.
Pass the result to an independent planner per simulation. The optional
`navigation/agents` package follows routes and handles steering, movement,
obstacles and replay. The existing grid and A* APIs remain available.

For a runnable experiment with no project edits, use [navigation with Lua and MCP](automation_navigation.md).
The runtime takes geometry from the caller. It does not scan Stage meshes or
save a navigation file automatically.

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
