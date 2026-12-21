# Navigation in Lua and MCP

Use `kaiju.stage` to author navigation, `kaiju.navigation` to bake and probe a private preview and `kaiju.game` to control the actual agents in Play. Each headless or attached editor session has one independent in-memory simulation.

Start with MCP `inspect` and `{"query":"session"}`. Look for the `navigation` capability, then use `help` with `{"query":"navigation."}` or an exact name such as `navigation.bake`. Exact help and `kaiju.describe("navigation.bake")` include accepted parameters. Commands run through `execute`. Read operations also support `inspect`.

## Author and preview a Stage

In a session with `navigation.stage`, inspect `navigation.stage` for the current authored settings and cache status. Use `help` with `stage.create.navigation` for all nine component kinds, or `stage.create.NavigationSilhouette` for the exact owner schema. The [Stage example](../examples/automation/navigation_stage.lua) creates an editable deck, wall, door, walker and route on an empty Stage. It previews path changes and leaves the gate closed in the authored scene. To persist the example in a disposable project with save permission, supply `{"save":true}` in execute parameters or use this CLI command.

```sh
kaiju run docs/examples/automation/navigation_stage.lua --project DIR --allow-save --params '{"save":true}'
```

Use one `NavigationSettings` entity. Attach `NavigationSurface` to each participating mesh or static collider. A `NavigationCut` permanently excludes its transformed unit box. A `NavigationSilhouette` uses the same dimensions and can optionally follow an owner entity. Supply typed owner, link target and route references using the corresponding entity's `.id`. Define a `NavigationRoute` with child entities as ordered stops. `NavigationAgent.Route` can start it automatically.

```lua
local n, s = kaiju.navigation, kaiju.stage.current()
local gate = s:get("Gate")
local path = {start={12,0,2}, goal={20,0,2}}
local preview = n.bake_stage()
n.set_silhouette{id=gate.id, enabled=false}
return {stage=n.probe_stage(path), preview=n.probe(path), tiles=preview.tiles}
```

`probe_stage` reads the current Stage and includes unsaved edits, even in the same script. It leaves your independent preview untouched. `bake_stage` replaces the preview with the current Stage snapshot. Pass `sectors={{x=0,z=0}}` to limit detail on a streamed Stage. After editing the Stage, call `bake_stage` again to refresh this snapshot. Preview profiles default to the Stage's configured name.

To change the actual gate, use `gate.components={NavigationSilhouette={Owner=s:get("Door").id,Disabled=true}}`. Normal Stage edits support undo and validation. With save permission, `s:save()` cooks the Stage-owned asset separately from the preview. Reopen and check `navigation.stage().cache` for `current`. The static cache stays current when only a dynamic door changes. Use `project.validate` to check the complete bake, including reachability of route stops.

## Inspect the Stage overlay

The [Navigation panel](../editor/stage.md#inspect-a-navigation-mesh) and MCP share the same preview. The overlay follows the current Stage, including unsaved edits. It stays independent of the simulation created by `navigation.bake` or `navigation.bake_stage`. To reproduce the gate test above, execute this command on its own after creating the Stage.

```lua
kaiju.navigation.overlay{profile="walker",tiles=true,xRay=true,
    start={12,0,2},goal={20,0,2}}
```

Inspect `navigation.overlay_status` in a subsequent call. In the editor, wait for `status="ready"`, check `error`, then wait for `pendingLayers=0` and a settled `pathStatus`. With the gate closed, the unreachable part of the probe is dashed red and `pathStatus` is `blocked`. Disable the silhouette on the Stage and expect `ready`, a continuous cyan path and a distance of about eight metres. Inspect `profiles`, `tiles`, `options`, `primitives` and `truncated` to check what is drawn.

- In the Stage workspace, pass `panel=true` to reveal the controls and capture `editor`. Set `tab` to `surfaces`, `planner` or `baker` and `collapsed` to minimize or expand the controls. Inspect `overlay_status().panel` for the result. Use `viewport` for the world view. `action="pick"` starts mouse selection. For automation supply both endpoints in world metres instead.
- Headlessly, capture `{"target":"navigation","width":960,"height":540}` for a top-down PNG. X increases rightward and Z downward. Dimensions accept 64–2048 pixels. Probe endpoints and layer options persist within the session. The map fits visible primitives and does not require a camera.
- Pass `action="bake"` to refresh, `"rebuild"` for a fresh bake, `"clearProbe"` to remove the probe, or `"clear"` to discard the preview. Use `visible=false` to hide it. These commands never save a Stage.
- Patch individual layers using `walk`, `swim`, `edges`, `tiles`, `regions`, `portals`, `cuts`, `silhouettes`, `dirty`, `paths`, `agents`, `clearance`, `avoidance`, `nodes`, `connectivity` and `sectors`. Live agent motion and avoidance require Play. Set `minY` and `maxY` to isolate a floor, or zero both to reset.
- Inspect the bake with `heightfield`, `compact`, `contours`, `detail`, `tileCache` and `bvTree`. Put the probe start on the tile of interest to focus dense layers. If `truncated` is true, reduce the layers or displayed height range. The renderer caps a view at 65,536 primitives and the headless map at 500,000.

For a larger example, run [navigation_course.lua](../examples/automation/navigation_course.lua) on a blank Stage. It creates a narrow passage, gate, steps, ramps, overlapping decks, a water channel and eight agents. It checks the gate, width and swimming in a private simulation. Compare `walker` and `wide` from `{3,0,4}` to `{19,0,4}` after disabling **Barrier** on the Stage. The example only saves when requested.

## Verify movement in Play

Attach to an instrumented game, verify `mode=game` and capability `game.navigation`, then inspect `game.navigation`. It reports agents, profiles, routes, silhouette bindings, pending layers and currently loaded sectors. On streamed Stages, `needed` lists the adjacent sectors requested by agents approaching a crossing. [The game example](../examples/automation/navigation_game.lua) drives the saved Stage above. It pauses the game, verifies that a closed gate blocks movement, opens the gate, tests cancellation and then follows the authored route. It leaves the game paused for inspection.

```sh
kaiju run docs/examples/automation/navigation_game.lua --attach --port 7777
```

Use `game.nav_probe{start=a,goal=b}` for a path query on an isolated copy of the live planner. Inspect resident surfaces using `game.nav_polygons{limit=64}`. Give `game.nav_stream{sectors={{x=0,z=0},{x=1,z=0}}}` the complete next set of resident sectors. Movement, route, silhouette and streaming commands participate in `game.record` and `game.replay`. Commands run immediately on the simulation thread. Restore the original pause state after a test on an existing game.

### Draw the live planner

In Stage, choose **Run with live preview**, open **Navigation**, then turn on **Play overlay**. This mirrors the selected display layers, profile, floor range and probe endpoints in the running game's camera. The game still uses its own planner, resident sectors and moving obstacles. Heightfield and compact span inspection require the editor's source geometry. The Play status line shows the live probe status, search budget used and available in the last step, and dirty layer count.

For editor MCP, attach to the instrumented launch with `actions.run("stage.liveGamePreview",{jobId=id})`. Wait until `actions.run("stage.gamePreviewStatus").data.state` is `live`. Enable `navigation.overlay{visible=true,panel=true}`, then toggle `actions.run("stage.playNavigation")` in a separate call. Read `navigation`, `navigationStatus` and `navigationStats` on the preview status data. Use capture target `editor` for the inset. Closing the preview removes a mirrored overlay.

For direct game MCP, use the `game.nav_overlay` capability. This works with the simulation paused. The following example uses the saved Stage above.

```lua
local g = kaiju.game
g.nav_overlay{visible=true, xRay=true, clearance=true, avoidance=true,
    nodes=true, sectors=true, start={12,0,2}, goal={20,0,2}}
return g.nav_overlay_status()
```

Capture target `game` after a render. Inspect `game.nav_overlay_status` for `primitives`, `truncated`, `error`, `options` and the probe path. If the primitive limit truncates the drawing, turn off layers or narrow the `minY` and `maxY` floor range. A probe runs on a private copy with pending cuts applied. It refreshes when an obstacle changes or a new detail window loads. The overlay advances an unfinished search on each draw, including in paused Play. Its optional `budget` defaults to 4096 expansions per draw. Patch individual options with `game.nav_overlay{tiles=true}`, clear the probe with `game.nav_overlay{clearProbe=true}`, and remove the overlay with `game.nav_overlay{visible=false}`. Debug controls stay out of input recordings.

Inspect `game.nav_status{id="Walker"}` for the remaining path, desired steering, velocity chosen by obstacle avoidance, neighbor count and actual velocity. Inspect `game.navigation` for the configured `budget` and `metrics`. The latter tracks the current detail mesh's request count, queued searches, charged search budget, replanned requests, edit count, pending layers, and last and total tile rebuild times in nanoseconds. Replacing the detail window starts a fresh set of counters.

## Test independent geometry

Run [navigation.lua](../examples/automation/navigation.lua) with a project open. It tests a permanent wall and a moving door, then walks an agent through the opening. This example requires no save, build or launch permission.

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
- To bridge a gap, supply `links={{start=a,["end"]=b,radius=.5,bidirectional=true}}`. Endpoints must attach in the same or neighboring tiles. A route's `links` list reports zero-based destination indices of off-mesh segments. Add one for Lua array indexing.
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
