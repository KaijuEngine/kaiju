# Mesh Terrain Paint audit

The installed Unreal Engine 5.9 `PaintSubmode.cpp` registers Mesh Attribute Paint, Mesh Vertex Paint and Attribute Editor. This checklist compares `MeshPartitionAttributePaintTool` with the underlying `MeshAttributePaintTool`, `MeshVertexPaintTool`, vertex brush operations and `AttributeEditorTool` in MeshModelingToolset. The comparison uses the installed source and Kaiju tests. It does not establish identical rendering or brush sampling in a running Unreal editor.

## Tool checklist

| Unreal tool and properties | Kaiju workspace and Lua | Differences |
| --- | --- | --- |
| Mesh Attribute Paint — channel picker, add channel, attribute, value, strength, paint, flood, erase and smooth | **Attribute Paint** (`paint`) writes a named channel. Use Weight channels → Paint for an existing channel. `floodBrush` sets every touched island to Strength. `flood` paints the picked island toward Target. `erase` paints toward zero. `smooth` averages neighbors. | **Smooth Paint** and **Erase Paint** are additional tools. The latter restores the layer input. The target is the layer's evaluated mesh, without a separate modifier render texture. |
| Attribute visualization and selection | Shaded, color only or original material, flat shading for shaded weights. Isolate selection restricts the display and write target to stored one-based face or vertex IDs. | Kaiju uses its own weight ramp. Shared boundary vertices still affect adjoining faces. |
| Mesh Vertex Paint — vertex brush, triangle, connected flood, group fill and polygon lasso | **Vertex Paint** (`vertexPaint`) supports brush, triangle, flood, section and lasso. Strength, RGBA, component filter, lerp, mix, multiply, pressure, erase color and separate erase pressure. Ctrl selects restore, erase, soften or smooth. Shift smoothing has its own strength, falloff and passes. | Sections serve as polygon groups. Lasso uses a terrain-space polygon projected along Normal. Mix uses source-over per stamp. Triangle mode targets one picked face. |
| Vertex filters and display | Connected or volumetric coverage, face angle, UV and normal barriers, hard edges, visibility none/front facing/unoccluded, selection isolation, lit/unlit/original material and interpolated hit RGBA. See [Sculpt](sculpt.md) for shared brush settings. | Visibility uses triangle centers and the terrain alone. Hard edges split shared vertices and require an unmasked layer at full opacity. Lit preview uses the editor light. |
| Vertex quick actions and utilities | Choose Mode then Apply for paint all, erase all, black, white, blend seams, fill, invert, copy or swap channels and copy from a weight map. Components accepts combinations of `rgba`. | The virtual geometry builder consumes the evaluated colors. There are no independent artist-authored LOD or high-resolution targets for copying colors. |
| Attribute Editor — normals, tangents, weight and polygon group layers | **Attribute Editor** (`attribute`) adds, copies, renames, deletes and fills weights, packs or unpacks RGBA and captures or restores section groups. Inspect vertex and face values with **Mesh Inspector**. [Edit Attributes](create_edit.md) smooths hard normals. Tangents are derived from active UVs. | Capturing groups splits section boundaries. Restore requires a single integer group per face. No arbitrary typed mesh-description attribute domains or stored tangent stream. |
| Attribute Editor — UV layers and lightmap controls | Add a blank set, duplicate active UVs, restore or delete a named set, or clear active UVs. A set named Rock uses `UV.Rock.U` and `UV.Rock.V`. Values remain unclamped through subdivision. Creation refuses conflicting channel names. | One UV set is active for publication. Saved sets occupy two scalar channels each. Clearing active UVs leaves saved copies intact. Unreal's static-mesh-only lightmap generation controls have no terrain equivalent. |

Use `kaiju.terrain.tools{tool="vertexPaint"}` for exact field names, defaults and mode choices. Set `brush.isolate=true` with `selection={faces={1,2}}` or `selection={vertices={1,2}}`. In the editor, pick elements in Mesh Inspector before enabling **Isolate selection**. The operation keeps those IDs when the live selection changes.

## Property and action map

The names below come from the UE 5.9 headers `MeshAttributePaintTool.h`, `MeshVertexPaintTool.h` and `AttributeEditorTool.h` under `Runtime/MeshModelingToolset/Source`. The first two are in MeshModelingTools and the third in MeshModelingToolsEditorOnly. The right column gives Kaiju operation keys. Values in a row correspond in order.

| Attribute Paint | Kaiju |
| --- | --- |
| `Attribute`, MeshPartition `WeightChannelName` | Both use `channel`. |
| `BrushAction` (Paint, FloodFill, Erase, Smooth), `BrushValue` | `mode` (brush, floodBrush, erase, smooth), `value`. Flood uses `strength`. |
| `bIsolateGeometrySelection`, `MaterialMode`, `bFlatShading` | `brush.isolate` and `selection`, `brush.paintView` (shaded, colorOnly, original), `brush.flatShading`. |
| Inherited `BrushSize`, `bSpecifyRadius`, `BrushRadius` | `brush.adaptiveSize` or `radius`. Zero adaptive size selects the explicit radius. |
| `BrushStrength`, `BrushFalloffAmount`, `bEnablePressureSensitivity`, `bHitBackFaces` | `strength`, `falloff`, `brush.strengthPressure` and `brush.sizePressure`, `brush.hitBackfaces`. |

| Vertex Paint | Kaiju |
| --- | --- |
| `SubToolType` (Brush, TriFill, Fill, GroupFill, PolyLasso) | `mode` (brush, triangle, flood, section, lasso). |
| `Strength`, `PaintColor`, `bIsPaintPressureEnabled`, `BlendMode` | `strength`, `color`, `brush.strengthPressure`, `brush.colorBlend`. |
| `SecondaryActionType`, `EraseColor`, `bIsErasePressureEnabled`, `SmoothStrength` | `brush.secondary`, `brush.eraseColor`, `brush.erasePressure`, `brush.shiftStrength` with positive `brush.shiftIterations`. |
| `ChannelFilter`, `TargetChannels` (`bRed`, `bGreen`, `bBlue`, `bAlpha`), `bHardEdges` | Both filters use `brush.channels` (any combination of rgba). `brush.hardEdges` controls corner splitting. |
| `BrushAreaMode`, `AngleThreshold`, `bUVSeams`, `bNormalSeams` | `brush.connected`, `brush.faceAngle`, `brush.stopUV`, `brush.stopNormals`. Zero degrees disables the angle filter. |
| `VisibilityFilter`, `bIsolateGeometrySelection`, `MaterialMode`, `bShowHitColor` | `brush.visibility` with `brush.eye`, `brush.isolate` with `selection`, `brush.paintView` (lit, unlit, original), `brush.showHitColor`. |
| `PaintAll`, `EraseAll`, `FillBlack`, `FillWhite` | `mode` (paintAll, eraseAll, fillBlack, fillWhite). |
| `Operation` (BlendAllSeams, FillChannels, InvertChannels, CopyChannelToChannel, SwapChannels, CopyFromWeightMap), `ApplySelectedOperation` | `mode` (blendSeams, fillChannels, invertChannels, copyChannels, swapChannels, copyWeight), then **Apply**. |
| `SourceChannel`, `SourceValue`, `WeightMap`, `TargetChannel` | `brush.sourceComponent`, `value`, `channel`, `brush.targetComponent`. |
| `CopyToOtherLODs`, `CopyToSingleLOD`, `bCopyToHiRes`, `CopyToLODName` | No independently editable LOD targets. |
| Inherited `StrokeType`, `BrushFalloffAmount`, `bHitBackFaces`, `FlowRate`, `RayDensity`, `Spacing`, `Lazyness` | `brush.stroke`, `falloff`, `brush.hitBackfaces`, `brush.flow`, `brush.rayDensity`, `brush.spacing`, `brush.lazy`. UE hides `Depth` for this tool. |
| `BrushSize` (`SizeType`, `AdaptiveSize`, `WorldRadius`, `bEnablePressureSensitivity`) | Positive `brush.adaptiveSize` selects relative sizing. Otherwise use `radius`. Pressure uses `brush.sizePressure`. `bToolSupportsPressureSensitivity` is a capability flag. |
| `ActiveGroupLayer`, `bEnableSymmetry` | Section fill reads a captured `brush.groupLayer` or the active sections. `brush.symmetry` supports off, auto, x, y, z. Auto checks exact vertex positions reflected across the bounds center in X, Z, Y order. Arbitrary oblique symmetry planes are unsupported. |
| Visualizer `bVisible`, `bShowWireframe`, `bShowBorders`, `bShowUVSeams`, `bShowNormalSeams`, `bShowTangentSeams`, `bShowGroupBoundaries` | Separate Mesh Inspector diagnostics offer `wireframe`, `boundaryEdges`, `uvSeams`, `normalSeams`, `tangentSeams`, `polygonBorders`. No paint overlay master switch. |
| `bShowColorSeams`, `ThicknessScale`, `DepthBias`, `WireframeColor`, `BoundaryEdgeColor`, `UVSeamColor`, `NormalSeamColor`, `TangentSeamColor`, `ColorSeamColor`, `GroupBoundaryColor` | No paint-specific color seam overlay, line styling or individual diagnostic colors. |

| Attribute Editor | Kaiju |
| --- | --- |
| `ResetHardNormals`, `DiscardTangents` | `editAttributes` resets hard normals. Tangents regenerate automatically. |
| `UVLayer`, `AddNew`, `DeleteSelected`, `DuplicateSelected`, `ClearAll` | `channel` identifies a set. Use `brush.action` (addUV, deleteUV, duplicateUV, clearUV). Duplicate reads active UVs. Clear affects only active UVs. |
| `NewName`, `AddWeightMapLayer`, `AddPolyGroupLayer` | `channel`, `brush.action=add`, `brush.action=captureGroups`. Group capture starts from current section IDs. |
| `Attribute`, `DestinationName`, `DeleteSelected`, `RenameSelected`, `DuplicateSelected` | `channel`, `brush.name`, `brush.action` (delete, rename, copy) on scalar channels. |
| `FromAttribute`, `ToAttribute`, `CopyFromTo` | UE disables this property set in setup. Kaiju supports single-channel copy, pack and unpack. |
| `bGenerateLightmapUVs`, `SourceUVIndex`, `DestinationUVIndex`, `Enable`, `Disable`, `Reset` | UE static-mesh targets only. No matching terrain lightmap generator. |
| `VertexAttributes`, `InstanceAttributes`, `TriangleAttributes`, `PolygonAttributes`, `EdgeAttributes`, `GroupAttributes` | Read-only UE lists. Kaiju exposes per-vertex values, face corners and sections through Mesh Inspector. No general attribute lists by domain. |

## Defaults and output

Attribute Paint starts with the original material, flat lighting enabled
for the shaded weight preview and a target of one. Ctrl clears the weight
under the brush. Old negative-strength operations and the separate Erase
Paint tool still restore the layer input. Vertex Paint starts with full red,
connected coverage, a 180° limit, brush and erase pressure, a white erase
secondary action and Shift smoothing at 0.25.

See [Sample terrain weights](../material_studio.md#sample-terrain-weights).
The CPU bake emits linear pages with box-filtered mip levels for full
coverage or padded tiles down to a four-texel tile. Partial UV coverage
keeps the base image alone. Published textures currently use the base
level. Section weights remain separate from the runtime projection.

## Cross-mesh materials

In UE 5.9, the section channel build, runtime virtual textures (RVT)
and the shared shading cache have separate settings and producers.
The following paths are relative to the installed Engine's
`Plugins/Experimental/MeshPartition/Source` unless specified.

- **Section weights.** `MeshPartition/Public/MeshPartitionDefinition.h`
  enables channel resources by default on a build variant. Channel
  texel size defaults to 100 world units. Material cache texel size
  defaults to 0.25 with a minimum of 0.05.
- **RVT.** Enable virtual texturing on a supported project and platform.
  Assign the same RVT asset to a volume that covers the terrain and to
  the RVT transformer in the terrain's transformer pipeline. Use a
  compatible Runtime Virtual Texture Output on the writer and Runtime
  Virtual Texture Sample on the receiving mesh, with matching asset and
  layout. `MeshPartitionEditor/Private/MeshPartitionRVTTransformer.cpp`
  assigns the targets to preview and compiled sections.
  `MeshPartition/Private/MeshPartitionCompiledSection.cpp` uses a separate
  non-Nanite writer when the visible section uses Nanite. This writer
  skips the main pass, collision and shadows.
- **Material cache.** The engine source
  `Source/Runtime/Engine/Private/MaterialCache/MaterialCache.cpp` requires
  virtual texturing and the startup setting `r.MaterialCache.Support`
  (off by default). `r.MaterialCache.Enabled` defaults to on. Match writer
  and sample tags in the material. Cross-primitive lookup can supply the
  primitive and UV. `MeshPartitionEditor/Private/MeshPartitionChannelCollection.cpp`
  estimates tile counts using UV and world area.
  `MeshPartition/Private/MeshPartitionMaterialCacheCommon.cpp` recreates
  the owner's shared shading textures for the tags used by the material.

In Kaiju, the original [terrain receiver](../material_studio.md#blend-a-rock-into-terrain)
uses a named volume, a 32 × 32 page table and 64 resident tiles. A tile
has 64 × 64 interior texels and a one-texel border. Existing named
volumes retain their original sampling contract.

Asset-based RVT uses one enabled **RVTVolume** component per asset per
host. Use the same asset on **TerrainVT** writer and receiver components.
The volume supplies the world-space minimum and maximum. The asset
controls table size, tile resolution, border, physical pool, layout and
update budget. Participants can load in any order. Preview and Play
project upward-facing triangles using Vulkan compute or a CPU fallback.
The highest output at a
texel wins. A writer graph can change the interpolated color and height.
The surface layout adds an octahedrally encoded world normal, roughness
and specular. Without a graph, the writer supplies linear vertex RGB,
mesh height, interpolated or geometric normal, and 0.5 roughness and
specular. A spatially deferred writer uses these defaults until its
draw material becomes available.

On compatible Vulkan hardware a feedback-enabled receiver reports
visible page coordinates and mip levels. A coarse volume page gets
first priority, then GPU requests, receiver positions and camera
distance. Other backends use receiver and camera demand directly. Missing
detail can sample a resident ancestor. Transforms, property changes,
texture slot changes, activation and removal invalidate the writer's
old and new page footprints, including borders and parent levels.
The engine patches the physical atlas before publishing changed page
table rows. The frame budget limits successful page renders. A cache
miss may still require checking many empty bins.

The projection stores a single surface per XZ location. Vertical faces
and independent cave levels cannot be sampled separately. Alpha zero
means empty. Color and surface layouts store height in codes 1 through
255. The [extended layout](../runtime_virtual_texture.md) adds a 16-bit
height, mask and displacement. The component's sort priority resolves
overlap before height comparison. Writer evaluation supports a subset
of Material Studio operations. RVT does not implement tag-based
shared shading. Kaiju's
`rendering.MaterialCache` caches material objects.

## Evidence

From `src`, run

```powershell
go test -p 2 -count=1 ./rendering/terrainvt ./engine_entity_data/engine_entity_data_material
go test -count=1 -tags="debug,editor,filedrop,rawsrc" ./editor/mesh_terrain ./editor/automation ./editor/editor_workspace/mesh_terrain_workspace -run 'TestVertexPaint|TestPaint|TestTerrainToolCatalog|TestTerrainToolModes|TestTerrainControlCoverage|TestTerrainConditionalControls|TestInspectorMCPAllTools/(paint|vertexPaint|attribute|paintSmooth|paintErase)$'
go test -count=1 -tags="debug,editor,filedrop,rawsrc" ./materials ./editor/authoring/materialstudio -run 'TestWorldPosition|TestLibraryBuildsVulkan/terrain-vt-receiver'
$env:KAIJU_TEST_VULKAN='1'
go test -count=1 -tags="debug,editor,filedrop,rawsrc" ./editor/authoring -run '^TestTerrainReceiverVulkan$'
go test -count=1 -tags="debug,editor,filedrop,rawsrc" ./editor/editor_stage_manager/data_binding_renderer -run '^TestTerrainVTPreview'
```

From the repository root with a debug editor build, compare
`-integrationtest=mesh-terrain-vt-editor` and `-integrationtest=mesh-terrain-vt`.
Both load the same terrain and receiver. The editor test moves the writer,
toggles both components through their inspector bindings and checks that
temporary bindings stay out of Stage texture overrides. Both tests compare
contact pixels after the writer turns off and on.

The fixtures cover brush and utility results, occlusion, angle and seam barriers, isolated strokes, undo and redo after corner splitting, UV and group replay, and saving and reopening out-of-range UV edits. Workspace tests drive real inspector controls and MCP Lua requests in a test host. They verify artist edits to an MCP-authored swap, subsequent channel extraction, and editing and reloading a selection. Physical stylus pressure and live GPU appearance are outside these tests.
