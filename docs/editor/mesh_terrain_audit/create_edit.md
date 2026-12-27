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

Draw Spline leaves vertices unchanged. Give the operation a unique label,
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
| Convert Mesh `convert` | Pick a mesh or provide `source`. Translate, rotate and scale it, then optionally partition it. | A new document or the active document takes the role of the destination. Source section IDs are retained when available. Duplicate IDs receive new numbers. |
| Expand `expand` | Extend or span along `delta`, or use `local` and `localSpan` for outward frames. Choose `center`, `radius`, `cornerAngle`, `minSpan`, `iterations`, `stepSize`, `evenSteps`, `neighborFrames`. Mirror uses the translation axis and weld tolerance in `value`. `mirrorCorners` mirrors along X and Z. | Local span picks the closest eligible span. Corner mirroring uses axis-aligned tiles. Arbitrary multi-edge mirror selections and separate per-tool render toggles are unavailable. |
| Split `split` | Brush center and radius, plane through center with `normal` at zero radius, inverted selection, one triangle, connected component or existing section. Use `brush.hitFace` for a one-based face. `section` zero allocates a new ID. | Changes section membership in one terrain. Shared vertices stay connected across sections. |
| Stitch `stitch` | Weld within `value` tolerance, fill a hole at `center`, bridge loops or spans, or use `weldSpan` with `center`, `spanTarget` and `cornerAngle`. Shift-click picks the second edge. Can import another source. | Weld Span requires disjoint, facing open spans. It matches normalized arc distances and retains the first edge's attributes. Fill works on one simple loop at a time. |
| Merge `merge` | Merge all or choose `section` and `otherSection` for a pair. Use weld or pairWeld and set tolerance in `value`. Can import another source. | Pair weld keeps the destination's border. |
| Resection `resection` | Set X, Y, Z counts and face limit. `weldEdges` welds first with tolerance in `value`. | Assignment uses triangle centers. |
| Edit Pivot `pivot` | Custom `center`, bounds center, top, bottom, left, right, front, back or origin. Click to position a custom pivot. | Axis-aligned terrain bounds only. There is no separate pivot orientation, object-space box or LOD selector. |
| Bake Transform `transform` | `delta`, `rotation`, `scale`, `skipRotation`, full, nonuniform or no scale and `recenterPivot`. | Nonuniform baking divides by the median absolute scale. Unapplied components remain available as settings. No residual actor transform or independent LOD editing. |
| Edit Attributes `editAttributes` | Smooth split normals for all sections or one picked `section`. See [attribute tools](paint.md) for UV, weight and group actions. | Source tangents are discarded on import and derived in the rendering pipeline. No separate discard command or static-mesh lightmap editor. |
| Mesh Inspector `inspect` | See [viewport diagnostics](viewport.md) for overlays and inspection. Query `terrain.inspect{detail='topology'}` for summary counts. | Inspection targets the editable terrain. |
| Duplicate `duplicate` | Copy the terrain or a selected source with translation, rotation and scale. Label the operation. | The copy belongs to this terrain. It does not create a separately named UE asset. |

## Sections and verification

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
