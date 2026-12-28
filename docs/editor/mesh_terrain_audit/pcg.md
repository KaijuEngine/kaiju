# Procedural Mesh Terrain edits

Kaiju exposes these operations in Mesh Terrain and through editor Lua. The
comparison covers Query, Write, Patch Instance Spawner and Projection Spawner
under Unreal Engine 5.9's experimental `PCGMeshPartitionInterop` plugin.
Kaiju evaluates the editable CPU mesh. It does not load Unreal PCG graphs,
schedule automatic graph regeneration, bake section textures, or implement a
separate PCG sculpt layer asset.

## Edit in the workspace

1. Select a visible, unlocked layer. Open **PCG points** below **Preview region**.
   Give the group a unique name and set the subpriority. A later write or spawn
   with this name replaces the whole group in the current layer.
2. Enter the inclusive minimum and maximum XYZ corners, or choose **Use
   preview box**. Enter comma-separated weight channel names. Choose **Query
   input** to sample before the writer. **Layer** and **Final** sample later
   checkpoints for inspection or spawning.
3. Step through the results, or enter a one-based row number. Check the
   vertex, source and normal. Edit **Position XYZ** or use **Offset all** to
   move the whole batch. Select a weight or enter a new channel name. Set
   **Weight** and optionally choose **Copy weight to all points**.
4. Set **Influence** from zero to one and choose **Write positions and
   weights**. Only a complete batch matching the current input can be written.
   Select the operation and choose **Load group** to adjust it later. This
   restores the original bounds, even if they cover empty space. Files saved
   before bounds were stored use the extent of the source vertices.
5. For a spawner, select **Patch**, **Texture** or **Mesh** and configure the
   image or projection source. Use queried positions or **Add at center**.
   Regular Mesh modes also accept rotation and scale per point. Choose
   **Spawn group**. Reload a generated projection as the active tool before
   reusing its settings. **Delete named group** removes all generated entries
   under that label. Writes, spawns and deletion each undo in one step.

Pending values in this panel are temporary. Save after committing to the stack.
If the document changes, reload the group or query the new input before writing.
Use **Reset draft** to clear the controls without changing the layer.

## Share the panel with an attached editor

Use one command per request. These commands update the same controls an artist
can inspect. Each command needs the latest inspector revision.

```lua
local t = kaiju.terrain
t.set_tool{revision=t.inspector().revision, pcg={
    action="query", label="Outcrop", subpriority=10,
    min={-1,-1,-1}, max={1,1,1}, channels={"Rock"}
}}
```

```lua
local t = kaiju.terrain
local panel = t.inspector{detail="pcg", offset=0, limit=32}
assert(panel.detail.total > 0 and not panel.pcg.stale)
t.set_tool{revision=panel.revision, pcg={
    index=1, position={0,2,0}, channel="Rock", weight=.75
}}
```

```lua
local t = kaiju.terrain
t.tool_action{revision=t.inspector().revision, action="writePoints"}
```

Use `spawnPoints` with the active Patch, Texture or Mesh tool or `clearGroup` to delete
the named group. Neither command saves the document. For private drafts use
the operations below.

## Query and write

Use a private draft in an editor or headless automation session. This example
moves a small region along the surface normal and sets a named weight.

```lua
local t = kaiju.terrain
local d = t.create{name="Shelf", width=8, depth=8, columns=4, rows=4}
local q = t.query{
    layer=2, subpriority=10, min={-2,-1,-2}, max={2,1,2}, channels={"Rock"}
}
q.label = "Outcrop"
for _, p in ipairs(q.points) do
    for axis=1,3 do
        p.position[axis] = p.source[axis] + 0.5 * p.normal[axis]
    end
    p.weights.Rock = 0.75
end
d = t.write(q)
```

Coordinates use terrain-local XYZ with Y up. The inclusive box selects
vertices in 3D, including walls, undersides and separate surfaces. The result
contains at most 4096 vertices. Narrow the box if the query fails. Use a
different generator label for each region. Missing requested weight channels
start at zero. To sample points inside triangles use
[`terrain.trace`](water.md) instead.

Layer numbers use the one-based source tree order. An explicit subpriority
reads the layer immediately before all operations at that rank, before
the enclosing layer blends. This excludes the generator's own previous
output. Use distinct ranks for dependent edits. Omit subpriority to read
through the selected layer or omit both selectors to read the final surface.
An optional `path` reads a saved source.

Writes require an open draft, a current revision, a visible unlocked layer
and an explicit subpriority. Preserve every vertex number, source position
and row order. Edit destination positions and named weights in [0,1].
Set optional `q.strength` in [0,1] to control the influence of the entire write.
Inspect `pointBounds`, `pointWrites` and `pcgGroup` on a saved operation.
Normals are derived during replay. A source vertex that moves or changes
index upstream no longer receives the stored write. Run the query and write
again to regenerate against the new input.

## Place patches, textures or mesh projections

Continue in the same session. Patches share one editable operation with a
common radius, falloff and footprint orientation. Each ordinary mesh projection
retains its own transform and uses the shared source mesh. Supply a project
mesh ID in `settings.mesh` or embed a mesh in `settings.source`.

```lua
d = t.spawn{
    revision=d.revision, layer=2, subpriority=20, label="Steps",
    tool="patch", settings={radius=1},
    points={{position={0,2,0}}, {position={2,3,0}}}
}
d = t.spawn{
    revision=d.revision, layer=2, subpriority=30, label="Caps",
    tool="mesh", settings={source={
        positions={{-1,0,-1},{0,0,1},{1,0,-1}}, indices={0,1,2}
    }},
    points={{position={2,4,0}, rotation={0,30,0}, scale={1,1,1}}}
}
```

Patch, Texture and Mesh in `mode="instances"` use
[shared centers](modifiers.md#shared-mesh-and-texture-instances). Pass only
`position` on each row and put rotation and scale in the shared settings where
supported. Texture also accepts an ordinary blend mode and converts it to the
shared instance mode. For independent transforms, choose a regular Mesh
projection mode. A call supports 4096 shared centers or 128 independent
projections. A repeated label
within a layer replaces the generator's previous group in one undo step.
Pass an empty points array to `terrain.spawn` to clear that group. A manually
duplicated operation is independent. Save the terrain separately to persist
the editable stack. The query bounds limit returned data. Replaying the
source stack still evaluates the mesh outside the box.
