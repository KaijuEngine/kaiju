# Water and surface queries

## Create a river or lake

1. Choose **Modifiers → Water**. Add river knots in downstream order or
   place at least three knots around a lake. Ctrl-drag edits a knot and
   Shift-click removes it. **Segments** above one fits a cubic path, with
   up to 64 spans between consecutive points.
2. Set the waterline with knot Y. A lake uses the first knot's Y throughout.
   **River width** is the full channel width. **Water depth** sets the bed
   below the waterline. **Bank width** controls both the rise inside the
   shoreline and the transition to unchanged terrain outside it. Use
   **Extent up** and **Extent down** to protect nearby bridges or cave floors.
   Zero leaves that side unlimited.
3. For a local river, the three fields beside **Reset knots** set width,
   depth and signed speed at the selected point. Editing one initializes
   each knot from the global settings. **Reset knots** restores the global
   settings for the entire river. Negative speed reverses the direction.
4. Choose **Pick** beside **Water material** to select a Material Studio
   surface graph. Choose **Preview** to inspect the bank and surface together,
   then **Apply**. Publish to create a separate Stage child per body. The
   solid terrain keeps its own collision and foliage. Republish preserves
   the water child's placement, components and attached children.
5. Use the resulting channel, **Water** by default, as a foliage exclusion
   mask. For example, `excludeMask="Water", excludeWeight=0.5` removes
   automatic candidates above half coverage. A second body on the same
   channel retains the strongest coverage and the lower bed.

**Bank angle** sets the outer slope in degrees from horizontal. Zero uses
the fixed **Bank width**. **Bank offset** leaves a level band before that
slope starts. **Shallow shelf** leaves an inner band at water level.
**Bed ramp** sets the distance to full depth after that shelf. Zero
follows **Bank width**.

For extra shoreline channels, open **Weight outputs → Add output**.
Set **Width, offset** independently for each channel or leave both zero to
inherit the body settings. Coverage with **max** blend keeps overlapping
banks from accumulating. Choose **sample** to write bed depth instead.
Use **Scale** to fit the desired depth range into 0–1.

To share a path, create a uniquely labeled **Draw Spline** before Water,
then set **Path label**. Use an open path for a river and a closed path for
a lake. A shared path uses the global profile. Clear knot overrides before
linking it. Use **Spline Remesh** on the same path upstream of Water if the
existing triangles are too coarse to describe the banks.

**Ocean** adds a horizontal rectangle at **Center** with **Size X** and
**Size Z**. It leaves elevations and terrain weights unchanged. It does
not generate a coastline or an infinite ocean.

## Material inputs

In Material Studio choose **Environment → Mesh Terrain Water**
(`terrain-water`) and save it to the project. Choose the saved graph with
**Pick** in Water. The transparent PBR graph blends two moving noise fields
along the authored current, adds wind ripples, shifts from shallow to deep
color as depth increases and uses Fresnel for grazing tint and opacity.
Roughness and animated normal detail drive the renderer's PBR highlights.
Tune **Flow multiplier** to change motion without changing the river,
**Wind drift** to animate calm lakes and **Whitecaps** for foam. The
horizon tint is an artist control, independent of scene reflections.

River UV X runs across the channel from 0 to 1. UV Y is cumulative length
along the path in terrain units. Lake and ocean UVs use local XZ. A project
material receives packed vertex colors. Decode horizontal velocity as
`(RG - 0.5) * 32` and depth as `B * 16`. Values saturate at ±16 per
velocity component and at 16 depth. Downstream motion requires a graph that
uses the flow or animates along the UVs. With no assigned graph the stock
PBR fallback uses a blue-green tint.

## Project points onto the mesh

`terrain.trace` performs a batch of 1–4096 terrain-local raycasts in a
single triangle acceleration structure. It works on a draft, including a
copy taken with `terrain.current()`, or on a saved `path`. Rays default
to downward, both faces, with no practical distance limit. Enable
`frontOnly` to cull backfaces. The direction is normalized and `limit`
is an exclusive distance in local units.

```lua
local t = kaiju.terrain
local origins = {{0, 80, 0}, {4, 80, 0}}
local ground = t.trace{origins=origins, channels={"Water"}}
for i, sample in ipairs(ground.hits) do
    if sample.hit and sample.weights.Water > 0.5 then
        print(i, sample.position[2], sample.section, sample.face)
    end
end
local surface = t.trace{origins=origins, water=1}
local first = surface.hits[1]
if first.hit then
    print(first.weights.FlowX, first.weights.FlowZ, first.weights.Depth)
end
```

Results preserve input order, including misses. A hit includes local
position, face normal, interpolated vertex normal, color, UV, selected
weights, distance, barycentric coordinates, one-based vertex and face IDs
and the authored section ID. Omitting `channels` reads all available
weights. The final solid mesh also returns `collisionSurface` as a decimal
string to preserve unsigned 64-bit IDs. Zero means no assigned surface.

Use a one-based `layer` to sample through that layer. Add `operation` to
stop at that row, or `subpriority` to stop before writers at that priority.
Use `t.inspect().water` to discover visible water indices in the final
result. Supplying `water` selects a single water surface instead of the
solid terrain. Its `FlowX`, `FlowZ` and `Depth` are full precision
authoring values, independent of the graph.

## River over a tunnel

Use **Extent down** to keep bank masks and bed edits above a cave. A
zero value lets the brush reach all the way through the terrain.
`TestRiverAboveTunnel` in `editor/mesh_terrain/publish` cuts a tunnel
with a Boolean, tessellates it and places a river at Y = 6. A reach
of 1.5 keeps the ceiling at Y = 4 and the floor at Y = 0 dry while
the bed moves to Y = 5. The test moves the river three metres, queries
all three surfaces again and republishes each layout twice to check
the section, water and foliage counts.

## Boundaries

Water changes existing vertex heights and masks. A layer mask or fractional
opacity affects the bed and coverage. Its surface stays at the authored
waterline while the layer is visible. Separate surfaces can intersect.
Use enough bend radius for the local width to avoid folded river strips.
Lake triangulation accepts simple outlines of up to 4096 sampled points.

These tools generate editable geometry and attributes. They do not simulate
fluids, provide buoyancy or underwater post-processing, automatically stitch
river junctions, or implement Unreal Water Zones. The CPU trace reads the
editable mesh in an authoring session. It does not evaluate a GPU PCG graph.
