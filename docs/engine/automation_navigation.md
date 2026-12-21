# Navigation in Lua and MCP

Use `kaiju.navigation` to bake world-space geometry, test paths, simulate agents, change obstacles and inspect the resulting polygons. Each headless or attached editor session has one independent in-memory simulation. It never modifies Stage entities, the project, or a running game. No save, build or launch permission is needed.

Start with MCP `inspect` and `{"query":"session"}`. Look for the `navigation` capability, then use `help` with `{"query":"navigation."}` or an exact name such as `navigation.bake`. Exact help and `kaiju.describe("navigation.bake")` include accepted parameters. Commands run through `execute`. Read operations also support `inspect`.

Run [navigation.lua](../examples/automation/navigation.lua) with a project open. It tests a permanent wall and a moving door, then walks an agent through the opening.

```sh
kaiju run docs/examples/automation/navigation.lua --project DIR
```

A one-shot process drops the simulation on exit. In a persistent MCP session, each successful script publishes its changes for the next call. A failed script leaves the previous simulation intact. All scripts in that session share this state. Stage history does not track simulation changes. Use `capture()` and `restore()` for replay or branching.

## Test a path

```lua
local n = kaiju.navigation
local mesh = n.bake{
    floor={0,0,32,6,0},
    profiles={
        {name="small",radius=.2,height=1,step=.11,grade=1.1,speed=2},
        {name="large",radius=.6,height=2,step=.2,grade=.8,speed=3}
    }
}
local r = n.request{profile="small",start={12,0,3},goal={20,0,3}}
n.step{budget=128}
return {mesh=mesh,request=r.request,route=n.result(r)}
```

- Coordinates are metres, Y points up, rotations use degrees. Routes and agents use feet positions. `floor` is a shortcut for a rectangle given by minimum X, minimum Z, maximum X, maximum Z and Y.
- Use `faces={{points={a,b,c},area="walk"}}` for triangles. Supply three world coordinates per vertex. Walkable triangles face up. Use `"solid"` for obstacles or `"swim"` with `depth={d1,d2,d3}` for per-vertex water depth. Add `current={x,z}` for a uniform current in metres per second. The movement motor samples the first covering water triangle.
- Profiles use a maximum rise/run grade, step height, radius, total height, speed and optional swim speed. Zero swim speed selects a walker. The default profile is `human`, shown by `help navigation.bake`. With custom profiles, omitting `profile` selects the first name in sorted order.
- `bake` replaces the full input and reuses matching tiles from the previous bake. `open()` restarts the current bake. Both clear dynamic state and the stored checkpoint. `reset()` also drops the bake.
- `probe{start=a,goal=b}` runs a temporary request and returns its route. `request` returns a persistent handle. Pass it to `result`, `cancel`, or `set_position{request=r.request,position=p}` for replanning after a cut. Each `step` shares its search budget among active queries.
- Inspect `route.status` and `route.points`. A `partial` route can be followed as the search continues. A `blocked` route can resume after a cut opens. An `unreachable` route has no connection on the baked mesh.
- `project{position=p}` returns the nearest local surface point. `check{start=a,goal=b}` reports direct silhouette clearance and whether the actual surface allows the movement.
- `trace{start=a,goal=b}` returns every path crossing and a walk or swim label per segment. `bake_path{loop=true,stops={{id="a",position=a},{id="b",position=b,wait=2}}}` returns projected stops, timed legs and sectors. Wait is in world minutes. These commands advance resident searches and require all relevant detail to be loaded.

## Cut, move and replay

```lua
local n = kaiju.navigation
n.bake{floor={0,0,20,4,0}}
n.set_owner{id="door",position={10,0,2}}
n.set_silhouette{id="gate",owner="door",box={center={10,.5,2},half={.2,1,3}}}
n.move_to{id="a",start={8,0,2},goal={12,0,2}}
n.step{ticks=5}
n.capture()
local before = n.nav_status{id="a"}
n.set_silhouette{id="door",enabled=false}
n.step{ticks=60}
return {before=before,after=n.nav_status{id="a"}}
```

Use `cuts={{center={10,.5,2},half={.2,1,3},rotation={0,15,0}}}` in `bake` for permanent exclusions. Dynamic boxes use the same center, half-extents and optional rotation. Supply `owner` to bind a box relative to a pose created with `set_owner`. Later owner updates can translate, scale, rotate or deactivate attached boxes. Toggle by owner or box ID, or remove a box with `set_silhouette{id="gate",remove=true}`. Use `water_walkway{id="bridge",faces={{a,b,c}}}` to temporarily make water walkable at the given triangle surface. Omit faces to remove it.

A step processes at most one pending layer per tick. Use `apply()` to flush all changes immediately. `probe`, `trace` and `bake_path` also flush queued changes first. `restore()` returns to the last `capture()`, including pending layer work and active searches.

`step` defaults to one tick at 1/60 second and a budget of 128 expansions. Supply 1–600 ticks per call. Agents use a surface motor by default. To test Box3D collisions, supply all supporting and blocking boxes on each step call.

```lua
kaiju.navigation.step{ticks=60,colliders={
    {center={10,-.5,2},half={10,.5,2}},
    {center={5,.5,2},half={.2,.5,2}}
}}
```

Use `set_speed{id="a",speed=3}` for a one-tick override, `correct{id="a",position=p}` for an external position correction, and `cancel_move{id="a"}` to stop. Set `observers{observers={{1,0,2}}}` for distance-based update cadence or call `observers()` to restore full-rate updates. `nav_status` includes the route, feet position, velocity, goal and interpolated pose.

## Inspect and stream

Use MCP `inspect` with `{"query":"navigation.summary"}` for profile, memory, residency, revision, pending layers, active IDs and checkpoint information. Inspect `navigation.tiles`, `navigation.polygons` and `navigation.regions` with zero-based `offset` and `limit` up to 1024. For example, use `{"query":"navigation.polygons","params":{"min":[0,-2,0],"max":[16,4,16],"limit":32}}` for active polygons in overlapping tiles.

Inspect `navigation.silhouette` and `navigation.owner` with an `id` to check the obstacle's effective world box and its parent's pose. A disabled owner suspends cutting even if the box is enabled. In streaming mode, inspect `navigation.corridor` with `start`, `goal` and optional `profile` for the coarse crossings beyond the current detail window.

```lua
local n = kaiju.navigation
n.bake{floor={0,0,96,4,0},sectorSize=64,sectors={{x=0,z=0}}}
local r = n.request{start={54,0,2},goal={90,0,2}}
local summary = n.step()
local first = n.result(r)
n.stream{sectors={{x=0,z=0},{x=1,z=0}}}
n.step()
return {needed=summary.needed,partial=first,full=n.result(r)}
```

Pass `sectors` to `bake` or `open` to enable streaming. Sector size defaults to 64 metres and must be a positive multiple of 16. `stream` supplies the complete next resident set, preserving request IDs, agents and dynamic obstacles. `summary.needed` indicates nearby route crossings that need more detail. `regions` exposes the coarse graph and its exits.
