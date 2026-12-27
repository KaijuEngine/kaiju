# Mesh Terrain layers and publishing audit

Compared with the local Unreal Engine 5.9 Mesh Partition editor. The reference
controls are in `MeshPartitionEditorUI/Private/UI` and
`MeshPartitionEditorUIModule.cpp`. Priority, visibility and output settings
come from `MeshPartitionModifierComponent.h`, `MeshPartitionModifierDescriptors.h`
and `MeshPartitionDefinition.h`. Kaiju rebuilds a single indexed surface in
layer order, then partitions the result.

See [Build and mode properties](build_settings.md) for the property-by-property
comparison of definition, transformer, collision and editor settings.

## Controls and differences

| Area | Kaiju workspace and Lua | Limits |
| --- | --- | --- |
| Active layer and priority | Select a layer, add, rename, duplicate, delete, reorder, nest, unnest, group, merge and ungroup. Set integer **Priority** for sibling layers and **Set subpriority** for an operation within a layer. Lower values replay first. **Move** sets the destination layer and stored rank. Use `op="operation", action="move", index=1, destination=3, rank=2`. Omit rank or use zero to append. | Equal values follow stack order. The inspector retains source indices even when replay order differs. Merge retains both children. Operations belong to the terrain source and have no separate Stage actor. |
| Replay | Visibility, inherited locks, masks, inverted masks, opacity, normal, raise and lower blends. Load, preview, update, replace, duplicate, toggle and remove operations. Undo and redo restore the applied source. | Topology changes require unmasked, full-strength layers. The global replay has no per-axis partition growth flags. |
| Build To | **Build to layer** includes its descendants. **Build to operation** stops at the selected row. **Preview without operation** temporarily disables one row and runs later rows. **Bounds** shows the affected triangles. **Full stack** restores the accepted view. | These previews cannot be accepted, saved, compiled or published. If a later row supplies a required foliage mask, the preview reports missing scatter. |
| Cost and filtering | **Profile stack** lists operation times and affected section counts. **Stage bounds** filters against the selected objects, accounting for the published root transform. Load a result to edit it. | Bounds enclose changed indexed triangles before and after the operation. Reindexing may broaden them. A profile measures CPU replay before parent blending. It can be expensive on long stacks. |
| Virtualized sections | **Face budget** limits output triangles after replay. Zero preserves authored sections. **Simplify preview** applies target edge length and minimum vertex count to Clusters only. Picking still uses the full surface. Clusters reuses the previous successful virtual geometry for unchanged sections and reports the count in `sectionTimes.reused`. | Profile or simplification changes invalidate the cache. Timings include reuse checks, conversion, simplification and hierarchy construction. Full replay and partitioning still precede section comparison. Simplification protects borders and can stop before reaching the target. |
| Compile and publish | Save the source, compile immutable mesh assets, then publish individually editable sections and foliage under the terrain root. Save Stage separately. Profiles store material, collision, spatial loading distance, grid size, triangle limit and channel packing. | Kaiju uses its own virtualized geometry and Stage hierarchy. World Partition data layers, automatic build-target selection during packaging, configurable transformer pipelines and forced rebuilds of identical assets remain outside this implementation. |

## Shared definitions and build targets

In Build profiles, save named profiles such as High, Mid and Low. Choose a
profile, enter a target such as `android` and press **Map**. **Use** loads
that target's settings. Unmapped targets use the first profile. **Unmap**
before deleting a referenced profile. Save and compile the selected settings
for each intended target.

**Shared definition → Save** writes the current settings, named profiles,
target assignments and root layer priorities to
`database/terrain/definitions/<name>.json`. **Bind** replaces those settings,
matches root layers by name and appends any missing layers. It keeps local
geometry, operations, nested layers and foliage. Root names must be unique.
**Refresh** explicitly reloads external changes. Locked priority changes,
failed replays and writes from stale snapshots are rejected. **Unlink**
retains the applied settings. Save the terrain separately to persist its
snapshot. Undo restores local edits only. It leaves the shared file intact.

Use a separate Lua save request for `terrain.save_definition`. In another
request, link an existing terrain and choose the target before saving.

```lua
local t = kaiju.terrain
local d = t.open{path="database/terrain/Valley.terrain.json"}
d = t.patch{revision=d.revision, edits={
  {op="definition",action="bind",name="Alpine"},
  {op="variant",action="map",buildTarget="android",name="Low"},
  {op="variant",action="resolve",buildTarget="android"},
  {op="layer",priority=10},
  {op="update",index=1,subpriority=-2}
}}
t.save{revision=d.revision}
```

This example assumes the active layer has an operation and Alpine includes
Low. Use `terrain.inspect()` to see `definition`, `definitionHash`, `variants`
and the active stack. Build To and Profile stack follow numeric priorities.

## Physics and spatial drawing

With collision enabled, set **RGBA weights** to `rock,ice` and **Physics
surfaces** to `rock:1:0.8:0,ice:2:0.1:0:0.4`. Each entry gives a channel,
positive surface ID, friction, restitution and optional minimum weight.
Box3D selects the strongest eligible mean weight across the three triangle
corners. The first entry wins ties. Unpainted or below-threshold faces use
the section rigidbody's friction and restitution with ID zero. Inspect
`MeshSurfaces` on the published rigidbody. Ray hits expose `UserMaterialId`.
Choose up to four names from `outputChannels` or `textureChannels` in Lua
`collisionSurfaces` settings. With `collision` enabled, any texture-only name
causes the publisher to pack all selected weights into a separate collider
per section. The visible mesh keeps its tint. `collisionAssets` lists those
meshes in section order. Changing an alternate collider's asset in Stage
stops automatic replacement. If every name comes from RGBA, the static
rigidbody reuses the section mesh as before.

Set **Stream distance** (`streamDistance`) above zero to attach a SpatialMesh
component to each published section. The game loads up to four new section
drawings per Stage per frame within that distance of their bounding spheres.
Moving 10% beyond the range hides those draws. Shared coarse geometry and
material caches stay available. Existing virtual geometry manages finer
pages. Physics, entities and component logic remain resident. Dynamic
texture consumers load eagerly. Zero disables the outer cutoff. With both
distances at zero all drawings load immediately.

## Regional HLOD

In **Build profiles**, set **HLOD distance** above zero to cook one distant
mesh per region. For a 16 × 16 terrain with 32 subdivisions per side centered
at the origin, use a build grid of 8, HLOD cell size 20, HLOD edge length 2
and HLOD distance 20. Publish the saved terrain and save Stage. In Play,
move away until you are more than 22 units from every section's bounding
sphere. Four detailed draws give way to one regional draw. Move back within
20 units of any member to restore the detailed drawings.

| Control | Behavior |
| --- | --- |
| **HLOD distance** (`hlodDistance`) | Zero disables proxy generation. When **Stream distance** is positive, put this switch below that outer cutoff. A 10% margin on departure prevents repeated switching near the threshold. |
| **HLOD cell size** (`hlodCellSize`) | Group section bounds centers on a terrain-local XZ grid centered at the origin. Zero uses twice the build grid size. When both are zero each section is its own region. |
| **HLOD edge length** (`hlodEdgeLength`) | Larger targets remove more interior edges. Zero targets three times the region's mean source edge length. Section seams stay fixed. A lone section with no collapsible edges keeps its original drawing. |

### Add more distant levels

Choose **Add HLOD level** after setting a positive first distance.
Use **Distance**, **Cell size** and **Edge length** within each new group.
The inspector starts with twice the previous distance, or halfway to
the stream cutoff if doubling would reach it. Adjust the values to suit
your camera. Distances and cell sizes must increase at each step. Enter a
positive edge length for levels 2 through 4. A longer edge target permits
more simplification. **Remove last level** drops the farthest added level.
Setting the first distance to zero clears all added levels. Use **Undo**
to restore them. Update the selected profile if you want to keep these
changes in it, save the terrain, then publish and save Stage.

The publisher builds each level by grouping whole regions from the preceding
level by the center of their bounds. A child that cannot be simplified or
merged carries forward without a duplicate mesh. For example, a flat 16 × 16
terrain centered at the origin with 64 subdivisions on each side and a build
grid of 4 produces 16 sections. These settings produce 16, 9, 4 and 1 proxy
meshes at levels 1 through 4 on that terrain.

```lua
local t = kaiju.terrain
local d = t.inspect()
d = t.patch{revision=d.revision, edits={{
    op="settings", gridSize=4, hlodDistance=20,
    hlodCellSize=4, hlodEdgeLength=0.45, streamDistance=150,
    hlodLevels={
        {distance=40, cellSize=8,  edgeLength=0.7},
        {distance=60, cellSize=12, edgeLength=1.1},
        {distance=80, cellSize=24, edgeLength=2}
    }
}}}
```

The `hlodLevels` array replaces the additional levels together. Omit it to
preserve them, send `hlodLevels={}` to keep only level 1, or set
`hlodDistance=0` alone to disable proxies. Existing single-level terrain
sources keep their original settings.

`terrain.compile` and `terrain.place` report `hlodAssets` in ascending
level order. Read `hlodAssetLevels[i]` for the one-based level of each
asset and `hlodWeightMaps[i]` for its pages when using named weight
channels. Each generated **SpatialMesh** component references the proxies
and weight pages that cover its section. The region uses the same material
and compatible sampler overrides.
The original sections keep their IDs, collision surfaces and RVT writers.
Even when Play starts far away, an HLOD writer keeps the original material
and its live parameters while the detail drawing waits for the camera.
RVT main pass visibility still applies.
Water and foliage remain separate. Stage editing shows the detail meshes.

Each level uses a 10% margin when moving away. When returning, Play keeps
the proxy visible until its replacements are ready. The loader shares its
four-drawing frame budget with regular spatial meshes. Moving the terrain
root moves every level. If sections move independently, use different
materials, become hidden by an RVT volume or lose a group member, Play
falls back to valid child regions or the original section drawings.
Republish to regenerate proxies after changing source geometry or weights.
Virtual geometry residency controls finer detail within each mesh.

`TestLiveTerrainHLODLevels` checks inspector edits, MCP and undo.
`TestHLODLevelsSaveEditReopen` edits a saved hierarchy and restores it
before publishing. `TestTerrainHLODNestedRegions` and
`TestTerrainHLODHierarchyPublish` check all four levels.
`TestTerrainHLODTreeTransitions` and `TestTerrainHLODTreeFallback` check
camera movement and missing regions.

`TestTerrainHLODSectionSeams` checks seam positions, normals and reduction.
`TestTerrainHLODPublish` checks compiled virtual geometry, Stage reload,
weight pages, collisions and RVT bindings. `TestTerrainHLODCameraSwitch`
and `TestTerrainHLODFallback` exercise camera movement, overrides, missing
assets and recovery. `TestTerrainHLODColdWriter` covers hidden writers and
deferred detail geometry. The `mesh-rvt-material-hlod` integration checks
rendered receiver pixels as the far writer's parameters change.
Run `-integrationtest=mesh-terrain-hlod` to publish
four sections with one shared streaming material, reopen the saved Stage
and check rendered coverage at near, far and near camera positions.
Use `-integrationtest=mesh-terrain-hlod-levels` to cross all four
thresholds in both directions. The test checks the visible draws against
the published count at each level. It saves nine views in
`.cache/mesh-terrain-hlod-levels-*.png` and compares surface coverage
when the camera returns.

## Automation and verification

`terrain.inspect{detail="build",layer=2,index=1}` returns a page of the
intermediate mesh and `detail.build` measurements. Omit the operation index
to include the whole layer. Use `detail="without"` to measure full replay
with one operation muted. Use `detail="profile"` with optional terrain-local
`min` and `max` XYZ vectors to find intersecting rows. All three support
`offset` and `limit`.

In the editor, use `terrain.tool_action` with the current inspector revision
and `buildLayer`, `buildOperation`, `muteOperation`, `buildBounds` or
`discard`. Read the displayed mesh with `terrain.trial`. Use `profileStack`
or `profileSelection` to populate `terrain.inspector().stackProfile`.
`terrain.set_view` accepts `previewSimplify`, `previewEdgeLength` and
`previewMinVertices`. Inspect `terrain.view().sectionTimes` after the
Clusters build completes.

The focused tests exercise nested prefixes, move and undo, profile filtering,
transformed Stage bounds, read-only preview guards, editor and MCP handoff,
source reopening, Clusters reduction and published collision. Run from `src`.

```sh
go test -p 2 -tags=debug,editor,filedrop,rawsrc -count=1 -run 'TestTerrain(Build|Compact|Controls|AutomationView|Clusters|Schema|Compile|Layer|Stack|Priority|Definition|Spatial|MeshSurface)' ./editor/mesh_terrain ./editor/editor_workspace/mesh_terrain_workspace ./editor/mesh_terrain/publish ./editor/automation ./engine/stages ./engine_entity_data/engine_entity_data_physics
```

## Regional editing preview

Use **Preview region** to reduce the cost of drawing and picking while
editing a large terrain. **Near target** uses a cube around the camera
target with the entered half-size. **Stage area** takes the selection
bounds back through the published terrain root transform. **Section**
uses an authored face section ID. ID zero includes unpartitioned faces.
**Show all** clears the filter. The filter belongs to the viewport and
is never saved in Stage, the document or a build profile.

Set the region in the attached editor. The view changes when the script
ends.

```lua
kaiju.terrain.set_view{region={min={-500,-100,-500}, max={500,100,500}}, frame=true}
```

Read `kaiju.terrain.view()` in another script. Compare
`previewTriangles` and `previewVertices` with the source
`triangles` and `vertices` counts. Check `region.active` when using a tool
that needs the full surface. Run
`kaiju.terrain.set_view{region={clear=true}, frame=true}` to restore the
full view.

Use `region={section=7}` alone or include `section=7` with the bounds
to require both. Empty and reversed requests leave the view unchanged.
If a later edit empties the region, use **Show all**. Mesh Inspector,
frozen targets, isolated paint and boundary snapping suspend the filter
so no artificial cut edge becomes an editing boundary.

Each changed mesh revision or trial scans the entire evaluated triangle
list once, keeping whole triangles whose boxes intersect or touch the
requested bounds. This deliberately includes some triangles outside
the box. The compact preview preserves surface attributes, backs both
the picker and section preview, and maps hits to original face IDs.
Source edits retain normal tool reach across borders. Adaptive brush
radius uses the full mesh extent. A column brush requires a visible
surface hit when the filter is active. For explicit brush restrictions
use a section filter or isolated paint.

The accepted mesh, history, connected selections, replay, scatter,
publishing and water sheets still use the full document. Foliage drawing
tests placement centers against the box or section extent. This is
conservative for irregular sections. The preview does not unload
authoring data, and it can temporarily increase memory for a large
region. Use smaller boxes to reduce the preview geometry.

Run from `src` to check original face IDs, attribute preservation,
transformed Stage bounds, crossing brush reach, undo, inspector suspension,
the UI and Lua controls, and cold preview preparation.

```powershell
go test -p 2 -count=1 -tags="debug,editor,filedrop,rawsrc" ./editor/mesh_terrain ./editor/editor_workspace/mesh_terrain_workspace -run "^TestTerrain(Region|BuildStageFilter)" -bench "^BenchmarkTerrainRegion" -benchtime=10x -benchmem
```

On Windows amd64 with a Ryzen 9 7900X, one ten-iteration run on a flat
16 km square grid with 256 cells per axis gave the following averages.
Each iteration built a new pick BVH and prepared shaded vertices. The
box timing includes scanning and compaction. Memory is allocated bytes
per operation. This test excludes rendering, upload, frame pacing, the
layer stack and any incremental BVH refit.

| Preview | Faces | CPU time | Allocated bytes |
| --- | ---: | ---: | ---: |
| Full | 131,072 | 31.76 ms | 31,793,635 |
| Central 1 km cube, inclusive boundaries | 648 | 1.48 ms | 249,392 |

## 16 km section and route check

From `src`, run the benchmark once for each profile.

```sh
go test -p 2 -count=1 -tags=debug,editor,filedrop,rawsrc ./editor/mesh_terrain/publish -run '^$' -bench '^BenchmarkTerrainRoute' -benchtime=1x -timeout=10m -v
```

`publish/route_benchmark_test.go` creates a temporary project for each
profile. It saves a 16 × 16 km terrain, imports 256 one-kilometer cells,
saves Stage, reopens and validates the project, then loads the Stage with
its real collision meshes and spatial bounds. The source has 132,210
triangles, including a boolean tunnel in place of the central quad. A
coarse 257 × 257 grid covers the rest of the area. The profiles vary only
the distance used for admitting section drawings.

After warmup the camera follows the centerline at 100 m/s for 160 simulated
seconds. Each of 9,600 samples tests the floor with Box3D and checks that
the hit section has an active draw. The verifier then inspects all 256
virtual geometry hierarchies outside the timed route. Full-detail cuts
and collision must agree within 1 mm on the floor, ceiling, roof and
unobstructed bore. A separate local navigation bake from the tunnel
triangles checks a 16 m passage on each level and rejects a direct step
between levels.

One Windows amd64 run on an AMD Ryzen 9 7900X gave the following results.

| Profile | Distance | Publish | Stage load | Warmup ticks | Peak active draws | Distinct draws loaded | Route wall time | Floor or draw misses |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| High | 2,000 m | 10.906 s | 158 ms | 4 | 28 | 96 | 195 ms | 0 |
| Mid | 1,000 m | 8.757 s | 150 ms | 2 | 12 | 64 | 183 ms | 0 |
| Low | 500 m | 10.277 s | 193 ms | 1 | 6 | 32 | 181 ms | 0 |

All three reported zero floor-height error. Publish measures the combined
import and Stage placement call. Stage load includes creation of all
256 static colliders. The timed route runs drawing admission, ray tests and
draw counting without sleeping. Its wall time cannot predict frame rate.
Single-tick measurements on this machine often fell below timer resolution.
The benchmark uses a stand-in runtime material without Vulkan, retains
the shared coarse geometry cache, and omits GPU uploads, shading, foliage,
AI movement and full-world navigation. These results verify the regional
drawing policy and local geometry checks at this source density.
