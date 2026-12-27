# Create and Edit

This checklist follows the UE 5.9 Mesh Terrain palettes in
`CreateSubmode.cpp`, `EditSubmode.cpp` and their tool registrations in
`MeshTerrainMode.cpp`. The controls were checked against the MeshPartition
modeling tools and the registered modeling tools for splines, transforms,
attributes, inspection and duplication. Pattern and Duplicate are
experimental in UE.

Kaiju uses Y up, XZ ground and local terrain units. The workspace and
`kaiju.terrain.tools{tool='rectangle'}` expose the same operation controls,
choices and defaults. Use **Preview** and **Sections** to inspect an edit.
A source mesh, a raster and every knot belong to the replayable operation.

## Create

| Tool | Settings in Kaiju | Differences and limits |
| --- | --- | --- |
| Rectangle `rectangle` | XZ `size`, `segments`, overrides `segmentsX` and `segmentsZ`. Set `sectionQuads` for per-tile resolution. Choose `placement` scene, ground or origin, `center`, `rotation`, `alignNormal` and `normal`. Use `snapBoundary`, `snapDistance`, `snapAngle` and `cornerAngle` for edge matching. `showSnapTargets` draws target spans and the new outline. | Snapping fits one opposing span to the neighboring boundary. Use Stitch for shared vertices. The scene pick uses terrain geometry. |
| Import Heightmap `heightmap` | Choose a file, texture or `raster`, set size including height, resolution, center, rotation and partition. Set `segments` to zero for image resolution. R16 needs dimensions. | One image per operation. Streaming and storage differ as described below. |
| Draw Spline `drawSpline` | Open or closed, straight or curved. Use `points`, `segments`, `drawMode` click, freehand or tangent, `pathTangents`, `pathSpacing`, `pathTarget` terrain, ground or plane, `center`, `normal`, `value` for offset, `offsetAlong` up, normal or custom direction in `delta`, `frameWidth`, `frameUp` normal, previous or world, `fitSurface`, `maxFitPoints` and `fitTolerance`. | A labeled path can drive multiple modifiers. Fitting uses the nearest vertical hit on either side of the path. Drawing targets are exclusive. Actor, Blueprint, construction-script and multiple actor-spline outputs are unavailable. |
| Pattern `pattern` | See [Pattern](shapes.md#pattern) for line, grid, radial, spacing, projection, transform and variation settings. | See the output differences in the same checklist. |

New Draw Spline operations start with tangent dragging and a normal-relative
offset. The offset defaults to zero and freehand spacing starts at two
terrain units. Draw Spline leaves vertices unchanged.
Give the operation a unique label,
then set **Path label** (`pathLabel`) on a later Spline or Spline Remesh.
The path is sampled at its own position in the stack. Hiding it disables
linked modifiers. Clear the references before removing or renaming it.
With **tangent** drawing, press and drag to change the tangent. The XYZ
tangent inputs edit the selected knot. Zero uses automatic interpolation.
Set a positive **Frame width** to display the cross section and up axis.
**Frame up** follows the surface normal, carries the previous orientation
through bends, or uses world up.

## Edit

| Tool | Settings in Kaiju | Differences and limits |
| --- | --- | --- |
| Convert Mesh `convert` | Pick a mesh or provide `source`. Translate, rotate and scale it, then optionally partition it. **Cut grid** clips faces at the section planes. | A new document or the active document takes the role of the destination. Source section IDs are retained without a new layout. Duplicate IDs receive new numbers. |
| Expand `expand` | Extend or span along `delta`, or use `local` and `localSpan` for outward frames. Choose `center`, `radius`, `cornerAngle`, `minSpan`, `iterations`, `stepSize`, `evenSteps`, `neighborFrames`. Mirror uses the translation axis and weld tolerance in `value`. `mirrorCorners` mirrors along X and Z. | Local span picks the closest eligible span. Corner mirroring uses axis-aligned tiles. Arbitrary multi-edge mirror selections and separate per-tool render toggles are unavailable. |
| Split `split` | Brush center and radius, plane through center with `normal` at zero radius, inverted selection, one triangle, connected component or existing section. Use `brush.hitFace` for a one-based face or `selection.faces` for a set. `section` zero allocates a new ID. | Changes section membership in one terrain. Shared vertices stay connected across sections. |
| Stitch `stitch` | Weld within `value` tolerance, fill a hole at `center`, bridge loops or spans, or use `weldSpan` with `center`, `spanTarget` and `cornerAngle`. Shift-click picks the second edge. Can import another source. | Weld Span requires disjoint, facing open spans. It matches normalized arc distances and retains the first edge's attributes. Fill works on one simple loop at a time. |
| Merge `merge` | Merge all, choose `section` and `otherSection` for a pair, or use `selection.groups`. Use weld or pairWeld and set tolerance in `value`. Can import another source. | Pair weld keeps the destination's border. Selected groups cannot be mixed with a source or pair mode. |
| Resection `resection` | Set X, Y, Z counts and face limit. Optionally restrict to `selection.groups`. `weldEdges` welds first with tolerance in `value`. | Assignment uses triangle centers within the selected terrain-local bounds. |
| Edit Pivot `pivot` | Custom `center`, bounds center, top, bottom, left, right, front, back or origin. Click to position a custom pivot. | Axis-aligned terrain bounds only. There is no separate pivot orientation, object-space box or LOD selector. |
| Bake Transform `transform` | `delta`, `rotation`, `scale`, `skipRotation`, full, nonuniform or no scale and `recenterPivot`. | Nonuniform baking divides by the median absolute scale. Unapplied components remain available as settings. No residual actor transform or independent LOD editing. |
| Edit Attributes `editAttributes` | Smooth split normals for all sections or one picked `section`. See [attribute tools](paint.md) for UV, weight and group actions. | Source tangents are discarded on import and derived in the rendering pipeline. No separate discard command or static-mesh lightmap editor. |
| Mesh Inspector `inspect` | See [viewport diagnostics](viewport.md) for overlays and inspection. Query `terrain.inspect{detail='topology'}` for summary counts. | Inspection targets the editable terrain. |
| Duplicate `duplicate` | Copy the terrain or a selected source with translation, rotation and scale. Label the operation. | The copy belongs to this terrain. It does not create a separately named UE asset. |

## Sections and verification

Select **Convert Mesh**, choose a source, set the desired section counts,
then preview in **Sections**. **Cut grid** starts enabled for newly selected
tools. Set `cutGrid=true` on a scripted operation to request clipping.
Without a layout the imported face topology is retained. With a layout, cuts
run after the source transform and before the face budget. Shared edges get
one intersection vertex. Split UV islands remain separate. Color, UV and
weight values are interpolated, matching normal groups carry across cuts,
and normals are rebuilt on the joined surface. Clearing **Cut grid** or
replaying an older operation without that field uses triangle centers.

In **Mesh Inspector**, select **face** and click **Split faces**, or select
**group** and click **Merge groups** or **Resection**. Shift adds and Ctrl
toggles. Review the trial before accepting. Edit **Face IDs** or **Group IDs**
to change the saved selection. IDs are one-based. Group 1 is section 0.
Merge retains the first listed group's section ID. Resection reuses selected
IDs in ascending order for occupied grid cells and reserves all untouched
section IDs. Selecting every face for Split leaves the mesh unchanged.
Face IDs depend on the order of input triangles. Check the selection if an
earlier operation changes topology.

Examples for the `edits` array of `terrain.patch` follow. Each targets a
surface that already contains the specified faces or groups.

```lua
{op="tool", tool="split", selection={faces={2,5,6}}},
{op="tool", tool="merge", mode="weld", selection={groups={1,4,7}}},
{op="tool", tool="resection", selection={groups={2,3}}, sectionsX=4, sectionsZ=4, weldEdges=true}
```

New interactive Merge operations weld by default. Resection starts with
4 by 4 horizontal cells and welding enabled. Expand starts in local mode
with ten one-unit steps, even spacing, a 135-degree corner threshold, and
corner mirroring enabled for Mirror. Existing saved operations retain their
settings. The default Create grid remains compact at 96 by 96 quads.

Layout uses `sectionsX`, `sectionsY` and `sectionsZ`. A positive
`maxTriangles` limits faces per section by subdividing crowded cells.
The terrain limit is 4,096 sections, 4 million vertices and 8 million
triangles. UE World Partition location volumes, save-and-unload controls,
and external actor packages have no direct equivalent. Kaiju saves a terrain
document and publishes virtualized section meshes to Stage.

Regression coverage includes `TestCreateRectangleLayoutAndPlacement`,
`TestCreateSnapAndWeldResection`, `TestEditSplitAndCoordinates`,
`TestEditExpandFrames`, `TestEditWeldSpans`, `TestCreateDrawSplineFittingAndReplay`, `TestCreateSnapTargetsAndFrames`,
and `TestDrawSplineInspectorMCP`. `TestInspectorMCPAllTools` checks
workspace edits and readback through the Lua/MCP adapter. These are Kaiju
behavior checks against the reviewed settings. They do not establish
identical output geometry between engines.

## Optional live UE comparison

On Windows, with a local UE 5.9.0 installation and an offline environment,
run the following from `src`. Leave `KAIJU_UE_RUN` unset in ordinary test
runs. `TestTerrainUEProbe` creates a disposable, content-free project with
an isolated file cache, runs the Python commandlet without rendering and
compares the JSON report to Kaiju's operation defaults and generated meshes.
It treats one Kaiju terrain unit as one meter.

```powershell
$env:KAIJU_UE_ENGINE = 'C:\Program Files\Epic Games\UE_5.9\Engine'
$env:KAIJU_UE_RUN = '1'
go test -p 2 -count=1 -v -run '^TestTerrainUEProbe$' ./editor/mesh_terrain
Remove-Item Env:KAIJU_UE_RUN
```

The check passed against 5.9.0-61469031. It compares 189 default properties
across 42 live classes. These include the ten primitive shapes, all six
Sculpt and four Height Sculpt brushes, Pattern, Vertex Paint, Mesh, Texture,
Lattice, Noise, Patch, Boolean, Remesh and Spline Remesh. The commandlet
uses class defaults before per-user preferences or interactive tool setup.
It also checks Expand
(steps, length, corner threshold, minimum span, even spacing, neighbor
frames and mirror corners), Draw Spline (spacing, offset, fit, point limit
and tolerance), Merge (weld) and Resection (weld and layout). It compares
UE Geometry Script plane cuts with Kaiju Convert on two triangulated
rectangles. Each half of the 6 by 4 m fixture had area 12 m² and three
faces. Each half of the 3.5 by 1.25 m fixture had area 2.1875 m² and
three faces. The bounds matched within 0.00001 m.

The commandlet does not operate UE's interactive Convert tool. Compare
the actual viewport tools separately for snapped neighbors, freehand and
tangent input, selection modifiers, preview cancellation, section isolation,
weld seams, save and reopen. Kaiju regression tests for clipped attributes,
ID selection, replay and the editor actions include `TestConvertGridCuts`,
`TestConvertGridKeepsIslandsAndBudget`, `TestSectionSelectionReplay` and
`TestSectionEditWorkspace`.
