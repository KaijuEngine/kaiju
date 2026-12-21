# Navigation runtime

Import `kaijuengine.com/engine/systems/navigation` as `nav` for layered terrain
and water routing. The grid and A* helpers remain independent. For raw Recast,
Detour, Crowd, TileCache and DebugUtils APIs, see the
[port notes](../../../recastnavigation/PORTING.md).

## Bake and query

Supply an immutable snapshot of world-space collision triangles through
`nav.Source` or implement `nav.GeometrySource`. Use XZ for the ground plane, Y
for height, metres for distances and degrees for box rotations. Walkable
triangles must face up. Use `nav.Solid` for obstructions, `nav.Walk` for ground,
and `nav.Swim` for water surfaces with per-vertex depths. Static oriented
`Cuts` remove clearance from the bake.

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
