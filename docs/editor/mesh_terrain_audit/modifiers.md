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
| Texture | Scalar or RGBA displacement, alpha coverage, independent component weight outputs, neutral level, rotated footprint and rounded corners, self mask, vertical reach, add/min/max/replace, softness, adaptive iterations, edge limits and detail error | One image per operation. No separate alpha texture, custom curves or Unreal feature sensitivity and regularization options |
| Spline | Ordered points or linked Draw Spline label, open/closed and linear/curved paths, segments, filled interior or rim, bank width and falloff, bed depth, reach, height blend, water weights | No live spline component, per-knot width, tilted frame deformation, custom profile curves, smoothed triangulated interior or frame debugging |
| Brush | Spherical displacement or source mesh projection, axis, normal and closest-point targeting, distance and height limits, falloff, geometry and weights | No nested live sculpt layer source, per-layer scaling, unsculpted-region filtering, topology-based boundary fade or edit-volume overlays |
| Lattice | Rotated grid, extents, 2–32 points per axis, click selection, snapped local move handles, numeric XYZ offsets, linear or cubic interpolation, default bend | Starts at two points per axis. Edits one control point at a time. The surface preview updates on drag release |
| Noise | Seed, fractal, ridged, billow and sine modes, octave count, lacunarity, persistence, gamma, smoothing, X and Z frequencies, rotation, translation, local or world coordinates, masks and weights | Kaiju uses its own noise kernels. No dedicated debug rectangle |
| Patch | Local height target, rotated footprint, radius, strength, falloff, vertical limits, height blend and weights | No world actor binding |
| Boolean | Add/subtract/trim, box, cylinder, sphere, capsule or transformed closed cutter, segments, embedding hint for disjoint bounds, separate cap seams, cap weights, XYZ operator padding, local and world bounds, wire and solid cutter previews | BSP clipping treats the back of an open patch as solid. No winding threshold, section inclusion padding, cutter pre-simplification or cut-edge simplification |
| Remesh | Sphere or oriented box, sparse face and edge insertion, tessellate/smooth/remesh/simplify, target edge, iterations, mask threshold, inversion, density scaling, boundary rules, seam preservation, sharp-angle lock, smoothing choices and projection back to the input | No edge flipping, UV resampling, independent post-process passes, extra topology constraints or Unreal simplification objective. |
| Spline Remesh | Local points or Draw Spline label, separate shape and refinement modes, closed fill or rim, radius, falloff, reach above and below the path, sparse face and edge insertion, shared density, edge, projection and boundary controls | Uses XZ path distance. No independent swept edit volume or per-knot scale. |

## Boolean bounds and visualization

* `operatorPadding` expands the transformed cutter box along each terrain axis. All zero preserves the original XZ search through the full height column. Any positive component restricts face candidates to the expanded 3D box. Increase Y to include ground above a buried cutter. When no candidate touches the box, `embedding="inside"` can still create an enclosed cavity.
* `cutterLocalBounds` follows the tool rotation. `cutterWorldBounds` shows the world-aligned box plus padding. `hideCutterWire` turns off the placement outline. `cutterSolid` accepts `never` (default), `muted` and `always`. The Unreal solid setting is a preview option. It does not change the volume classification. Temporary mute shows the saved cutter, independent of uncommitted inspector edits.
* Unreal uses separate bounds to find output sections. Kaiju can add a section without intersecting existing geometry. Its plane partitioning has no winding-number threshold. Supporting those thresholds would require a new classification algorithm. The remesher does not implement the cutter boundary constraints and cut-edge simplification required to expose Unreal's simplifier settings safely.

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

* `texture_rgba_test.go` and `TestInspectorRasterRGBA` check PNG and HDR import, scalar fallback, independent RGBA outputs, alpha coverage, pixel edits through MCP and inspector controls, and save/reopen ownership.
* `modifier_controls_test.go` covers directional projection, cage size and cubic interpolation, noise, texture, refinement, embedding, cap weights and multiple outputs.
* `TestModifierBooleanPadding`, `TestTerrainCutterBounds` and `TestTerrainCutterMutedMCP` cover the operator search, overlay geometry and temporary mute. They do not check rendered pixels.
* `modifier_test.go`, `cave_test.go` and `remesh_sparse_test.go` exercise replay, caves in solids and sculpted surfaces, directed edge counts, seam preservation and localized subdivision.
* `remesh_region_test.go` checks small rotated boxes, thin and graded splines, vertical walls, overlapping surfaces, masks, attribute interpolation, shared edges and repeatability across passes.
* `texture_refine_test.go` checks rotated interior stamps, shared edges, height limits, masked regions, component selection, alpha coverage and hard edges.
* Workspace tests `TestModifierOutputsArtistMCP`, `TestInspectorMCPAllTools` and `TestLiveToolTemplates` exercise edits through inspector controls and automation. These are automated checks. Visual fidelity in the running editor requires separate review.
