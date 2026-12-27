# Modifier settings audit

The Unreal Engine 5.9 reference is the ten entries in `MeshTerrainMode`'s
`ModifiersSubmode.cpp` and the public modifier settings in `MeshPartitionEditor`
and `MeshPartition`. Lattice and Patch are experimental there. All ten have
Kaiju tools. The comparisons below cover the replay evaluator, workspace
controls and automation settings. They describe functional coverage and
known differences. They do not establish identical numeric results.

| Tool | Implemented settings and behavior | Remaining differences |
| --- | --- | --- |
| Mesh | Source snapshot, pivot transform, fixed or relative axis, vertex normal and closest-point projection, distance and vertical limits, footprint, rounded corners, height blend and softness, weight outputs | No live actor or LOD binding, custom falloff curves or dedicated projection gizmo |
| Texture | Scalar or RGBA displacement, embedded alpha or separate image coverage, independent component weight outputs, neutral level, rotated footprint and rounded corners, self mask, vertical reach, add/min/max/replace, softness, adaptive iterations, edge limits and detail error | No custom curves or Unreal feature sensitivity and regularization options |
| Spline | Ordered points or linked Draw Spline label, open/closed and linear/curved paths, segments, filled interior or rim, bank width and falloff, bed depth, reach, height blend, water weights | No live spline component, per-knot width, tilted frame deformation, custom profile curves, smoothed triangulated interior or frame debugging |
| Brush | Spherical displacement, projected source or linked nested sculpt layers with per-layer opacity, untouched filtering, boundary fade, axis, normal and closest-point targeting, distance and height limits, geometry and weights | Uses named document layers and a mesh snapshot or incoming terrain. No external actor binding or edit-volume overlays |
| Lattice | Rotated grid, extents, 2–32 points per axis, click selection, snapped local move handles, numeric XYZ offsets, linear or cubic interpolation, cage resampling, default bend | Edits one control point at a time. The surface preview updates on drag release |
| Noise | Seed, fractal, ridged, billow and sine modes, octave count, lacunarity, persistence, gamma, smoothing, X and Z frequencies, rotation, translation, local or world coordinates, masks and weights | Kaiju uses its own noise kernels. No dedicated debug rectangle |
| Patch | Local height target, rotated footprint, ordered instances, slope-weighted profiles, radius, strength, falloff, vertical limits, height blend and weights | Instances and Weight Utility are modes in the same panel. No world actor binding |
| Boolean | Add/subtract/trim, primitives or transformed closed cutters, pre-simplification, winding thresholds, embedding, separate cap seams, cap weights, XYZ operator padding, local and world bounds, wire and solid previews | No separate section inclusion padding or cut-edge simplifier. Cutter seams stay constrained |
| Remesh | Sphere or oriented box, sparse face and edge insertion, tessellate/smooth/remesh/simplify, target edge, masks, density scaling, boundary rules, sharp-angle lock, edge flips, UV resampling, post passes, smoothing and projection back to the input | Uses local edge length and triangle quality criteria. No independent Unreal simplification objectives |
| Spline Remesh | Local points or Draw Spline label, separate shape and refinement modes, closed fill or rim, radius, falloff, reach above and below the path, sparse face and edge insertion, shared density, edge, projection and boundary controls | Uses XZ path distance. No independent swept edit volume or per-knot scale. |

## New operation defaults

The editor and `terrain.tools` templates use terrain units, with 100 cm
per unit when translating reference dimensions. Existing documents retain
their stored operations. A raw Lua operation does not inherit the template.

* Mesh starts with relative projection and 100 units of reach in both directions. Brush starts with a fixed axis and one boundary ring.
* Texture starts at neutral 0.5, strength 10, radius 5 and replace mode. Noise starts in terrain coordinates with a 20 × 500 × 20 box.
* Lattice starts at 5 × 5 × 5. A stored zero dimension still decodes as two. Changing a dimension in the inspector or with a partial settings update resamples the existing offsets. Reducing resolution can lose local details.
* Remesh starts at 15 passes, uniform smoothing at 0.25 and target edge length 10 inside a 20 × 100 × 20 box. Spline Remesh starts with radius 5 and the same target edge length of 10.
* Boolean starts in add mode with one unit of operator padding and both bounds visible. Both winding thresholds start at 0.5.

## Projected brush sources

Give a layer a unique name and put sculpt or paint operations in it or
its children. Hide that root to keep it out of the main terrain. Enter
the name in **Sculpt source layer** (`sculptLayer`) on Brush. The brush
replays the group on its original mesh snapshot or the incoming terrain
if the mesh is empty. Child visibility, priority, masks, blending and
opacity remain editable. A visible root also runs in the regular stack.
Rename the link when renaming its source.

**Only sculpted** (`discardUntouched`) keeps faces with at least one
displaced vertex. Leave it off for a paint-only source. **Fade rings**
(`boundaryFade`) sets the number of edges from a source border to full
strength. Use zero for a single triangle or a strip with no interior
vertices. The source cannot change topology or contain another modifier.

## Shared Mesh and Texture instances

In **Mesh** or **Texture**, choose **instances** under **Mode**. Click to add
centers, Ctrl-drag to move them or Shift-click to remove them. Use the point
fields for exact XYZ positions. **Instance mode** selects the projection
method (axis, normal or closest) or the texture height blend (add, min, max
or replace). Each group is one editable operation. A change to the source,
falloff, transform or weight outputs affects every center.

For **Mesh**, each center translates the source after its shared transform.
**Instance bounds** shows each transformed source box and **Global bounds**
shows their union. The projected surface may reach beyond a source box.
Use the build preview for the affected triangles. For **Texture**, the center
sets the stamp origin, including the reference height for replace, min and
max. Overlaps are evaluated in list order, including adaptive refinement.

Use `mode="instances"`, `instanceMode` and `points` in `terrain.patch` or
`terrain.set_tool`. A group accepts 1–4096 local XYZ triples. For example,
this edit stamps one raster at two heights.

```lua
local t = kaiju.terrain
local d = t.inspect()
d = t.patch{revision=d.revision, edits={{
    op="tool", tool="texture", mode="instances", instanceMode="replace",
    points={{-2,1,0},{2,2,0}}, radius=1, strength=1, value=0,
    raster={width=2,height=2,values={1,1,1,1}}
}}}
```

Use `op="update"` with the operation index and a new `points` list to move
centers while preserving the source. For Mesh, `drawAffectedBox` and
`drawGlobalBounds` toggle the two overlays. Switching to an ordinary mode
uses the single **Center** again and leaves the stored points inactive.

## Patch modes

The reference's additional Instanced Patch and Weight Utility operations
are available in **Patch**. In **instances**, click to add XYZ centers,
Ctrl-drag to move one and Shift-click to remove one. Each point uses its
own height and the same profile. Instances apply in list order. The
default outer radius 20 and linear falloff 0.5 give a flat radius of 10
and an outer fade of 10. For another core radius and fade width, set
radius to their sum and falloff to the width divided by the sum.

Use **weight** to write a smooth profile between Target and Outer weight
without moving the mesh. Choose a channel and use **set** to replace
existing weights or **max** to retain stronger paint. **Slope weighting**
multiplies by the positive component of the surface normal along local up.

## Boolean bounds and visualization

* `operatorPadding` expands the transformed cutter box along each terrain axis. All zero preserves the original XZ search through the full height column. Any positive component restricts face candidates to the expanded 3D box. Increase Y to include ground above a buried cutter. When no candidate touches the box, `embedding="inside"` can still create an enclosed cavity.
* `cutterLocalBounds` follows the tool rotation. `cutterWorldBounds` shows the world-aligned box plus padding. `hideCutterWire` turns off the placement outline. `cutterSolid` accepts `never` (default), `muted` and `always`. The Unreal solid setting is a preview option. It does not change the volume classification. Temporary mute shows the saved cutter, independent of uncommitted inspector edits.
* With `useWinding`, the classifier sums signed triangle solid angles at fragment centers. `targetWinding` classifies cutter fragments against terrain. `toolWinding` classifies terrain against the cutter. Embedding accounts for terrain beyond the query bounds. Use **inside** for a buried cave without surface contact. Disable the winding test for legacy plane classification.
* `preSimplify` is a target edge length for the temporary cutter. Zero disables simplification. The source asset, indexed boundaries, section seams and hard creases remain protected. Exact winding queries stop above 32 million triangle contributions per operand. Use a simpler cutter or a smaller query if the operation reaches that limit.

## Lattice controls

Click a grid intersection to select it and enable the move handles. Drag a
colored axis to edit its local offset. Escape cancels the active drag.
Releasing the handle refreshes the pending preview. Edit more points before
applying or updating the operation. The grid shows control offsets before
strength, falloff and masking.

![Selected lattice point and local move axes in a three by three by three cage](../../img/mesh-terrain-lattice.png)

In the live editor, `terrain.set_tool` with `tool="lattice"` and `point=1`
opens the default cage. Use `terrain.set_view{selection={gizmo="move",snap=.25}}`
to show the same handles. `terrain.inspector().cage` reports dimensions,
half size, point count and the selected position in terrain coordinates.
The one-based `point` indexes `settings.points` in X-fastest order.

## Weight outputs

For Mesh, Texture, Spline, Brush, Noise and Patch, setting the main
`channel` redirects displacement to paint unless `writeSurface` is enabled.
Spline carving always moves the bed and can paint the submerged area.
Use **Weight outputs** for extra destinations while retaining geometry
edits. Boolean also accepts these rows for newly generated caps.

Each row has a unique `channel`, `source`, `blend`, `opacity`, `scale`, `bias`
and `invert`. Choose `sample`, `coverage` or `constant` with `value`.
Mesh, Brush, Texture and Boolean can also sample `red`, `green`, `blue` or
`alpha`. Mesh sources accept named weights. Texture accepts `height` for
the scalar plane even when `textureComponent` selects a different component.
`alphaCoverage=true` multiplies all influences by clamped alpha before
blending. Leave it off to copy raw alpha. Scale zero uses a multiplier of one.
The terrain can contain up to 128 weight channels.

For a separate coverage texture, give an earlier image operation a unique
label and put it in **Coverage image** (`alphaLabel`). It may be hidden.
`alphaComponent` selects scalar height or RGBA from that image, sampled
in the displacement image's normalized coordinates. The linked image
overrides embedded alpha for refinement, displacement and all outputs.

Use `terrain.tools` to inspect settings. In the live editor,
`terrain.set_tool{revision=terrain.inspector().revision,output=2}`
selects the second row without editing the document. In a partial update, supplying
`outputs` replaces the complete list. Omit it to retain existing rows or
use `clear={"outputs"}` to remove them. A texture modifier can write
complementary channels with this Lua option.

```lua
outputs = {
  {channel="rock", source="sample"},
  {channel="soil", source="sample", invert=true}
}
```

## Sparse subdivision

Clear **Size** to use a spherical radius. Zero size and radius affect the
whole mesh. Select **tessellate** for splits alone. Use a positive target
edge in remesh and simplify modes. Up to 40 main and 40 post passes are
available. **Post smoothing** relaxes without further splits or collapses.
**Flip edges** improves the worse triangle of a pair while preserving
orientation, sharp-angle constraints and section seams. Flips run in the
post passes if present, otherwise in the main loop. **Resample UVs** reads
the nearest input triangle after relaxation and retains edge-interpolated
UVs at island boundaries.

If a small box or narrow spline misses every edge midpoint, the remesher
checks where the actual edges enter its footprint. A shared edge gets the
same split on both sides. If no edge splits, the remesher clips the face
against the oriented box or the height range along a spline segment. An
interior sample inherits the face's interpolated attributes and section.
The mask, density and target edge length still apply.

Each pass can add one interior sample per unsplit face. Increase iterations
when several segments cross the same large triangle. For overlapping floors,
set both spline reach limits. Zero leaves the corresponding direction open.

## Texture refinement

The first pass probes the rotated footprint on each intersecting face.
If a small patch fits between the vertices of a large triangle, the
modifier can insert an interior sample. An edge crossing a patch uses the
clipped interval shared by both triangles. The error estimate samples the
selected displacement component and optional alpha coverage. Use two or
more iterations to contain a hard edge near a newly inserted sample.
These are adaptive samples. An isolated high-frequency feature between
the probes can still need a smaller maximum edge length.

## Checks

* `modifier_quality_test.go` checks tunnel crossings, directed edge pairs, buried cavities, winding thresholds, cutter simplification, constrained flips, UV resampling, save/reopen, live source edits, patch instances, external coverage and cage resizing.

* `texture_rgba_test.go` and `TestInspectorRasterRGBA` check PNG and HDR import, scalar fallback, independent RGBA outputs, alpha coverage, pixel edits through MCP and inspector controls, and save/reopen ownership.
* `modifier_controls_test.go` covers directional projection, cage size and cubic interpolation, noise, texture, refinement, embedding, cap weights and multiple outputs.
* `TestModifierBooleanPadding`, `TestTerrainCutterBounds` and `TestTerrainCutterMutedMCP` cover the operator search, overlay geometry and temporary mute. They do not check rendered pixels.
* `modifier_test.go`, `cave_test.go` and `remesh_sparse_test.go` exercise replay, caves in solids and sculpted surfaces, directed edge counts, seam preservation and localized subdivision.
* `remesh_region_test.go` checks small rotated boxes, thin and graded splines, vertical walls, overlapping surfaces, masks, attribute interpolation, shared edges and repeatability across passes.
* `texture_refine_test.go` checks rotated interior stamps, shared edges, height limits, masked regions, component selection, alpha coverage and hard edges.
* Workspace tests `TestModifierOutputsArtistMCP`, `TestInspectorMCPAllTools` and `TestLiveToolTemplates` exercise edits through inspector controls and automation. These are automated checks. Visual fidelity in the running editor requires separate review.
