# Navigation runtime

Import `kaijuengine.com/engine/systems/navigation` as `nav` for layered terrain
and water routing. The grid and A* helpers remain independent. For raw Recast,
Detour, Crowd, TileCache and DebugUtils APIs, see the
[port notes](../../../recastnavigation/PORTING.md).

## Use Stage navigation

Place one **NavigationSettings** on a named entity. Set its search budget,
layer mask and default profile. With no **NavigationProfile** components,
the Stage uses `walker`, a 1 m tall agent with 0.2 m radius, 0.11 m step,
1.1 grade and 2 m/s speed. When customizing, give every profile a unique
name and include the default among them.

* Add **NavigationSurface** to geometry to mark it `walkable` or an
  `obstacle`. Choose `mesh`, `collision` for Box3D, or a named `provider`.
  Use **NavigationCut** for a permanent oriented exclusion box.
* **NavigationWater** is a horizontal unit XZ plane scaled by the entity,
  with depth in metres and world XZ current. Give swimmers positive SwimSpeed.
* **NavigationLink** connects its entity to Target. Set Radius to the
  endpoint search distance and disable Bidirectional for a one-way link.
* Place **NavigationSilhouette** on a transformed unit box. Disabled opens
  the passage initially. Set Owner to follow another entity's movement and
  active state. A standalone box follows its own entity. Owner references
  inside a template are remapped for each spawn.
* Attach **NavigationAgent** to the moving entity. FeetOffset is added to
  the world pivot. Collision opts into Box3D sweeps when physics is active.
  Use a kinematic body when the agent should also drive a collider.
  Silhouettes change navigation only. Toggle physical obstructions separately.
* Put waypoints under a **NavigationRoute** as immediate children in travel
  order. Set Loop for a circuit. Set the agent's Route link to start on load,
  or call FollowRoute. The route profile defaults to the Stage default.

Save and build the Stage to generate its navigation products. Static inputs
including surfaces, water, cuts and links require a new bake after edits.
Runtime template spawns can add agents, routes and silhouettes. Place static
geometry instances in the Stage before baking.

After Stage load, `loaded.Navigation` and `host.Navigation()` expose the same
service. It is nil on a Stage without settings. Check `Error()` for asset
load or runtime failures. Use stable `engine.EntityId` values from entities
or typed Stage links. Call on the simulation thread when a goal changes.

```go
n := host.Navigation()
if err := n.Error(); err != nil {
    return err
}
n.SetSilhouette(gate.Id(), false)
return n.MoveTo(actor.Id(), target.Transform.WorldPosition(), "")
```

The empty profile selects the agent's profile, then the Stage default.
Use `NavStatus(id)`, `CancelMove(id)` and `FollowRoute(id, routeID)`.
The host runs the planner and motor automatically after gameplay fixed
updates and before physics. For a one-off query use `n.Runtime().Request`,
read `Result` on subsequent ticks, then `Cancel`. Avoid stepping the planner
twice. `n.World().Agent(string(id))` reads current motion state.

Lua gameplay components use the same entity commands. Movement commands
return success and an error message on failure.

```lua
local actor = self.entity
local gate = actor:find(self.gateID)
assert(gate:setSilhouette(false))
assert(actor:moveTo(8, 0, 3, "walker"))
local status = actor:navStatus()
actor:cancelMove()
assert(actor:followRoute(self.routeID))
```

For streaming, set SectorSize to a positive multiple of 16. By default all
sectors are resident. Before loading, optionally set `host.NavigationWindow`
to a function taking `*nav.RegionGraph` and returning `[]worldstream.Coord`
for the first window. Call `n.SetDetail(sectors)` when the window changes.
Nil requests all sectors. A failed replacement keeps the old world.
Reacquire `World()` and `Runtime()` after a successful swap.

## Bake and query

Supply an immutable snapshot of world-space collision triangles through
`nav.Source` or implement `nav.GeometrySource`. Use XZ for the ground plane, Y
for height, metres for distances and degrees for box rotations. Walkable
triangles must face up. Use `nav.Solid` for obstructions, `nav.Walk` for ground,
and `nav.Swim` for water surfaces with per-vertex depths. Static oriented
`Cuts` remove clearance from the bake.

For a gap, ladder, or drop add a `nav.Link` to `Source.Links`. Place
`Start` and `End` at foot height on the two surfaces, in the same tile
or neighboring tiles. `Radius` is the horizontal endpoint search radius.
Set `Bidirectional` for two-way travel. `ValidateLinks` on the opened mesh
checks that each link is attached for at least one clearance group.
The agent motor follows each explicit link in a straight line at walking
speed, bypassing floor projection and physical collision on that segment.
For custom movement, `Route.Links` contains the destination waypoint index
of each link. For an index `i`, the crossing runs from `Points[i-1]` to
`Points[i]`. A vertical link may have identical XZ coordinates at both ends.

Each named profile describes radius, total height, maximum step, grade
(rise divided by run), and walking and swimming speeds in metres per second.
Set `SwimSpeed` to zero for a land-only profile. Profiles with matching
clearance share tile layers. The 16 m tiles use 0.125 m horizontal cells
and 0.03125 m vertical resolution. Positions use float32 like Detour. Use
`nav.PositionFromVec3` and `nav.ToVec3` at engine boundaries in F64 builds.

```go
profile := nav.Profile{Name: "walker", Radius: .2, Height: 1,
    Step: .11, Grade: 1.1, Speed: 2}
src := nav.Source{Faces: []nav.Face{
    {Points: [3]nav.Position{{0, 0, 0}, {20, 0, 4}, {20, 0, 0}}, Area: nav.Walk},
    {Points: [3]nav.Position{{0, 0, 0}, {0, 0, 4}, {20, 0, 4}}, Area: nav.Walk},
}}
mesh, err := (nav.TerrainBaker{}).Bake(ctx, src, []nav.Profile{profile}, nil)
if err != nil {
    return err
}
world, err := nav.Open(mesh, nil)
if err != nil {
    return err
}
id, err := world.Request(nav.Position{1, 0, 2}, nav.Position{19, 0, 2}, "walker")
if err != nil {
    return err
}
defer world.Cancel(id)
world.Step(128)
route := world.Result(id)
```

Use a previous mesh as the last bake argument to reuse unchanged tiles.
`BakeTiles` accepts a tile selector and samples adjacent geometry for erosion
and portals. `Mesh.ContentCost` forecasts installed backing and peak decoded
layer size. `ContentBytes` estimates runtime storage.

## Run the simulation

Keep each world on one simulation thread. Open independent worlds on the same
immutable mesh. An optional current sampler supplies water velocity along XZ.
Each `Step` with a positive expansion budget rebuilds at most one dirty layer
and advances shared searches. Check `Error` for runtime failures. Consume or
copy borrowed route points before the next step. Call `SetPosition` with
current feet coordinates so replanning starts at the moving agent.

* `Pending` needs more work. `Partial` exposes a prefix while searching.
* `Ready` provides the route. The agent motor reports `Arrived` at the goal.
* `Blocked` can resume after a dynamic change. `Unreachable` indicates that
  the planner cannot reach the destination on the available surface.

`SetSilhouette` changes an oriented blocking box by stable ID. A closed box
immediately blocks `SegmentClear` even while layer reconstruction is pending.
`RemoveSilhouette` reopens the passage. Use `ApplyChanges` to flush the queue
before an offline query. Update physical collision separately. `SetWaterWalkway`
temporarily makes patches of water walkable at the physical surface.

Use `Project` to sample a nearby surface and `ConstrainStep` to check movement
across connected polygons. `VisitPolygons` exposes active polygons in tiles
overlapping the supplied bounds. `Trace` and `BakePath` run offline searches
and advance the world's planner. `BakePath` produces timed itinerary segments
and can report the sectors a route visits.

## Move agents

The [agents package](agents) adds fixed-step movement. Pass the runtime to
`agents.New` and call `MoveTo` when a goal changes. Advance the simulation via
`agents.World.Step`, which steps the planner too. Use `NavStatus`, `Agent`
and `CancelMove` to inspect and stop movement. Supply `Options.Moved` to sync
entity transforms. Call `SetOwner` before `BindSilhouette` to attach a cut
to a moving owner. Keep the owner's pose and activation state up to date.

With no collision callback, agents follow the navigation surface. For a
physics scene, return an `*agents.Box3D` from `Options.Collision`. Supply
the world, query filter and agent body to exclude. Perform queries outside
the physics step. `Options.Water` supplies local surface height, bed height
and flow. Custom backends can replace steering, avoidance and collision.

## Stream and restore

Build a coarse graph with `CookRegionGraph` using a positive sector size
divisible by 16. Select local tiles with `mesh.Detail(graph, sectors)`, open
the result and call `OpenStream`. `NearbyDetail` identifies approaching
crossings. Pass a fresh local runtime to `WithDetail` and swap in the returned
world on success. Logical request IDs survive residency changes. Built-in
worlds carry dynamic cuts and walkways into the new window.

Use `Capture` and `Restored` on the layer owning the simulation, either the
planner or agent world. Restore against the same baked geometry, profiles
and resident sectors. Commit the returned world after all related state has
validated. Pending layer edits and in-flight searches resume on subsequent
steps.

## Test

Run from `src` with Go 1.27 or later.

```sh
go test -count=1 ./engine/systems/navigation/... ./recastnavigation/...
go test -tags F64 -count=1 ./engine/systems/navigation/...
go test ./engine/systems/navigation/agents -run '^$' -bench NavigationKilometer256 -benchtime=360x
```
