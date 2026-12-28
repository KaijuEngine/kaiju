# Shapes and Pattern

The UE 5.9 Mesh Terrain registrations in `ShapesSubmode.cpp`, `CreateSubmode.cpp`
and `MeshTerrainMode.cpp` use the modeling tools described in `AddPrimitiveTool`
and `PatternTool`. Arrow, Stairs and Create → Pattern are experimental there.
The table lists Kaiju's editor controls and the corresponding Lua/MCP fields.
Use `kaiju.terrain.tools{tool='stairs'}` for choices, defaults and visibility.

## Primitives

Every primitive supports a label, center, rotation in degrees, scene, ground
or origin placement, and optional scene normal alignment. Use a move or
rotate gizmo, or enter coordinates. Solids support a base, center or top
pivot. New solids start with the base at the placement point. X and Z span
the ground. Y is up. The workspace and `terrain.tools` templates use metres,
scene placement and normal alignment. The active UE tool initializes groups
per quad except for the sphere, which starts with one group per face.

**Apply** appends the shape to the terrain. **New from shape** opens a
separate editable document with that shape as its base, with independent
material assignment and Stage publication. Save the current terrain first.
Use `terrain.tool_action{revision=terrain.inspector().revision, action="shapeDocument"}`
for the same operation in a live editor. This creates an unsaved draft.

New shapes carry `shapeVersion=1` in their operation. Operations without
that field keep the old topology, and an omitted pivot still means center.
Use the tool template to get the following initial dimensions.

| Primitive | New tool defaults in metres |
| --- | --- |
| Box | 1 × 1 × 1, one cell per axis |
| Sphere | Radius 0.5, 16 cube subdivisions, 16 slices in latitude/longitude mode |
| Cylinder and cone | Radius 0.5, height 2, 16 sides and one height cell |
| Capsule | Radius 0.25, length 0.5 between hemispheres, 8 cap samples and 16 sides |
| Torus | Radii 0.5 and 0.25, 16 × 16 slices |
| Rectangle | 1 × 1, one cell. Rounded mode starts with a 0.25 radius and 16 corner slices. |
| Disc | Radius 0.5, 16 sides, one radial cell. Punctured mode starts with a 0.25 hole radius. |
| Arrow | Shaft radius 0.2 and length 2. Head radius 0.6 and length 1.2. |
| Stairs | Eight steps, width 1.5, rise 0.2 and run 0.3. Curved and spiral start at 90° with inner radius 1.5. |

| Tool ID | Settings and behavior |
| --- | --- |
| Box `box` | `size` gives full width, height and depth. `segmentsX/Y/Z` set independent face subdivisions. Zero uses one cell. |
| Sphere `sphere` | `shapeRadius` sets the radius. In `box` mode `segments` sets cells per cube edge before spherical projection. In `latLong` mode it sets longitude count and `shapeSlices` sets latitude intervals. |
| Cylinder `cylinder` | `shapeRadius`, height in `size[2]` in Lua, radial sides in `segments` and height cells in `segmentsY`. |
| Capsule `capsule` | Radius and radial sides as for Cylinder. `shapeLength` sets straight length, `segmentsY` counts interior rings, and `shapeSlices` counts samples from pole to equator. |
| Cone `cone` | Same dimensions and tessellation controls as Cylinder. The tip ends in a capped 0.0001 m ring. |
| Torus `torus` | `shapeRadius` and `shapeMinorRadius` set major and tube radii. `segments` and `shapeSlices` set their respective side counts. The tube must fit inside the major radius. |
| Rectangle `plane` | `size` X and Z, `segments`, and independent `segmentsX` and `segmentsZ`. In `rounded` mode choose `shapeRadius`, `shapeSlices` per corner, and `shapeExpand` to grow beyond the given dimensions. Clear it to retain the original size. |
| Disc `disc` | `shapeRadius`, radial sides in `segments`, radial intervals in `shapeSlices`. In `punctured` mode the samples include both boundary rings. `shapeMinorRadius` opens the center, clamped to 99.9% of the outer radius. |
| Arrow `arrow` | Shaft radius and length use `shapeRadius` and `shapeLength`. Head radius and length use `shapeMinorRadius` and `shapeHeadLength`. `segments` sets sides and `segmentsY` subdivides the shaft and tip. |
| Stairs `stairs` | `segments` counts steps. `shapeStep` sets width, rise and run for `linear` and `floating`. In `curved` and `spiral`, use width, rise, inner `shapeRadius` and signed `shapeAngle`. Spiral supports multiple turns. Keep each step below 180°. |

Zero radii and lengths use automatic proportions. `shapeGroups` maps
shape, face or quad groups to terrain sections. Section counts or a face
limit take precedence. Up to 4,096 sections fit in a document.
`shapeUVScale` multiplies UVs. `shapeWorldUV` uses local XZ distances.
Use Wireframe or Sections to inspect the result before applying it.

## Pattern

Use `pattern` on a source mesh snapshot or the evaluated terrain. A new
tool starts with ten copies centered along X over 10 m. It replaces the
input terrain in the preview, with proportional scale enabled. Grid adds
ten centered rows over 10 m. Circle starts at radius 2.5 m. Line and grid
step spacing starts at 1 m. Circle reuses the step field in degrees, so
switching to radial step spacing retains its numeric value.

Saved operations and raw scripts with omitted spacing or
`patternSpacing='delta'` keep legacy cumulative transforms. For other
spacing choices, `center` places the layout and `delta` offsets copies.
Clear Translation to place the first uncentered copy exactly at Center.

| Group | Settings and behavior |
| --- | --- |
| Line | `linear`, `patternAxis`, `patternExtent`, `patternCentered`. Use `count` with `iterations`, `step` with `patternStep`, or `packed` for source bounds. |
| Grid | `grid`, `patternPlane` and line settings for columns. Rows have `patternRowSpacing`, `patternRows`, `patternRowStep`, `patternRowExtent` and `patternRowsCentered`. |
| Circle | `radial`, `patternPlane`, `patternRadius`, `patternStart`, `patternEnd`, `patternShift` and `patternOriented`. Step uses degrees. Packed uses source X width along the arc. A full turn omits the repeated endpoint. |
| Bounds | Packed spacing accounts for starting scale and rotation. `patternIgnoreTransform` uses untransformed dimensions. `patternPadding` adds XYZ clearance and `patternShowBounds` draws the packing envelopes. |
| Sources | `patternElements` chooses the complete mesh, each section, or one random section per slot. `patternRelative` retains offsets from the common pivot. `patternHide` replaces the input terrain when it is the source. |
| Projection | `patternProject` casts down from each copy's pivot to the pre-pattern terrain. `patternOffset` adjusts hit height. Misses retain the original position. |
| Transforms | `rotation`, `delta`, `scale` set starting transforms. Enable `patternRotate`, `patternMove` or `patternResize` to interpolate to `patternEndRotation`, `patternEndDelta` or `patternEndScale`. `patternUniform` uses X scale for all axes. |
| Randomness | `seed` controls source choices and `patternJitterRotation`, `patternJitterDelta`, `patternJitterScale` ranges. Zero disables jitter on that axis. |
| Output | `patternOutput` writes a section per slot or a single combined section. The terrain source retains the editable operation. |

## Verification and differences

`TestShapeMetricDefaults` checks new sizes, topology and replay.
`TestTerrainShapeDocument` checks standalone output and source protection.
`TestShapeOptionsRoundTrip` covers all ten primitives and stair variants,
including edit, save, reopen, restore, undo and winding checks.
`TestShapePlacementAndLimits` checks pivots, normals, UV scale and budgets.
`TestShapePatternGridAndCircle` and
`TestShapePatternProjectionRandomAndInterpolation` check packing,
arc endpoints, projection, interpolation and seeded replay.
`TestTerrainToolCatalog` and `TestInspectorMCPAllTools` exercise discovery,
template evaluation and editor readback.

Kaiju uses welded terrain geometry, shared material settings and Stage
section publication. Unreal's per-primitive material assignment, split UV
islands, dynamic or static actor output and instanced static mesh component
output have no direct equivalent here. Polygroup boundaries, cone and
arrow tips, stair triangulation, random sequences and generator defaults
can differ. Packing guides share the workspace overlay color. With more
than 8,192 element boxes, only combined envelopes are drawn. The automated
tests do not compare rendered images against Unreal.

## UE 5.9 editable property crosswalk

The source columns list the 61 editable declarations in `AddPrimitiveTool.h`,
the 54 in `PatternTool.h` and six more in the two shared primitive property
sets. Entries in each row correspond in order. X, Y and Z refer to Kaiju's
axes. Each property is counted once per declaring class.

| Primitive property set | UE identifiers | Kaiju fields or gap |
| --- | --- | --- |
| All shapes | `PolygroupMode`, `TargetSurface`, `PivotLocation`, `Rotation`, `bAlignToNormal`, `bShowGizmo` | `shapeGroups`, `placement`, `shapePivot` on solids, `rotation`, `alignNormal`, workspace gizmo mode |
| Box | `Width`, `Depth`, `Height`, `WidthSubdivisions`, `DepthSubdivisions`, `HeightSubdivisions` | `size` X, Z, Y and `segmentsX`, `segmentsZ`, `segmentsY` |
| Rectangle | `RectangleType`, `Width`, `Depth`, `WidthSubdivisions`, `DepthSubdivisions` | `mode`, `size` X, Z and `segmentsX`, `segmentsZ` |
| Rounded corners | `bMaintainDimension`, `CornerRadius`, `CornerSlices` | Inverse of `shapeExpand`, `shapeRadius`, `shapeSlices` |
| Disc | `DiscType`, `Radius`, `RadialSlices`, `RadialSubdivisions`, `HoleRadius` | `mode`, `shapeRadius`, `segments`, `shapeSlices`, `shapeMinorRadius` |
| Torus | `MajorRadius`, `MinorRadius`, `MajorSlices`, `MinorSlices` | `shapeRadius`, `shapeMinorRadius`, `segments`, `shapeSlices` |
| Cylinder and Cone, each | `Radius`, `Height`, `RadialSlices`, `HeightSubdivisions` | `shapeRadius`, `size` Y, `segments`, `segmentsY` |
| Arrow | `ShaftRadius`, `ShaftHeight`, `HeadRadius`, `HeadHeight`, `RadialSlices`, `HeightSubdivisions` | `shapeRadius`, `shapeLength`, `shapeMinorRadius`, `shapeHeadLength`, `segments`, `segmentsY` |
| Sphere | `Radius`, `SubdivisionType`, `Subdivisions`, `HorizontalSlices`, `VerticalSlices` | `shapeRadius`, `mode`, box `segments`, latitude `shapeSlices`, longitude `segments`. The two modes share one segment count. |
| Capsule | `Radius`, `CylinderLength`, `HemisphereSlices`, `CylinderSlices`, `CylinderSubdivisions` | `shapeRadius`, `shapeLength`, `shapeSlices`, `segments`, `segmentsY` |
| Stairs | `StairsType`, `NumSteps`, `StepWidth`, `StepHeight`, `StepDepth`, `CurveAngle`, `SpiralAngle`, `InnerRadius` | `mode`, `segments`, `shapeStep` X, Y, Z, shared `shapeAngle` for both turns, `shapeRadius` |
| `UNewMeshMaterialProperties` | `Material`, `UVScale`, `bWorldSpaceUVScale`, `bShowWireframe` | Document material only, `shapeUVScale`, `shapeWorldUV`, workspace Wireframe view |
| `UCreateMeshObjectTypeProperties` | `OutputType`, `VolumeType` | No primitive output-type selector or volume creation. Publish generates terrain section meshes. |

| Pattern property set | UE identifiers | Kaiju fields or gap |
| --- | --- | --- |
| General | `Seed`, `bProjectElementsDown`, `ProjectionOffset`, `bHideSources`, `bUseRelativeTransforms`, `bRandomlyPickElements` | `seed`, `patternProject`, `patternOffset`, `patternHide`, `patternRelative`, `patternElements` set to random. Source choices use mesh sections. |
| Shape | `Shape`, `SingleAxis`, `SinglePlane` | `mode`, `patternAxis`, `patternPlane` |
| Bounding box | `bIgnoreTransforms`, `Adjustment`, `bVisualize` | `patternIgnoreTransform`, `patternPadding` as total clearance per axis, `patternShowBounds` |
| Line | `SpacingMode`, `Count`, `StepSize`, `Extent`, `bCentered` | `patternSpacing`, `iterations`, `patternStep`, `patternExtent`, `patternCentered` |
| Grid columns | `SpacingX`, `CountX`, `StepSizeX`, `ExtentX`, `bCenteredX` | Same five fields as Line |
| Grid rows | `SpacingY`, `CountY`, `StepSizeY`, `ExtentY`, `bCenteredY` | `patternRowSpacing`, `patternRows`, `patternRowStep`, `patternRowExtent`, `patternRowsCentered` |
| Circle | `SpacingMode`, `Count`, `StepSize`, `Radius`, `StartAngle`, `EndAngle`, `AngleShift`, `bOriented` | `patternSpacing`, `iterations`, `patternStep`, `patternRadius`, `patternStart`, `patternEnd`, `patternShift`, `patternOriented` |
| Rotation | `bInterpolate`, `StartRotation`, `EndRotation`, `bJitter`, `Jitter` | `patternRotate`, `rotation`, `patternEndRotation`, nonzero `patternJitterRotation` enables jitter and sets its range |
| Translation | `bInterpolate`, `StartTranslation`, `EndTranslation`, `bJitter`, `Jitter` | `patternMove`, `delta`, `patternEndDelta`, nonzero `patternJitterDelta` enables jitter and sets its range |
| Scale | `bProportional`, `bInterpolate`, `StartScale`, `EndScale`, `bJitter`, `Jitter` | `patternUniform`, `patternResize`, `scale`, `patternEndScale`, nonzero `patternJitterScale` enables jitter and sets its range |
| Output | `bSeparateActors`, `bConvertToDynamic`, `bCreateISMCs` | `patternOutput` separates or combines sections. Dynamic actor conversion and instanced component creation are unavailable. |
