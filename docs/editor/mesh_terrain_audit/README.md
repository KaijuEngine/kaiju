# Mesh Terrain comparison with Unreal Engine 5.9

The comparison uses the installed Unreal Engine 5.9.0 release, changelist
61469031, and Epic's [Crafting Mesh Terrain](https://dev.epicgames.com/documentation/unreal-engine/crafting-mesh-terrain-in-unreal-engine).
The palette inventory comes from the six submodes in
`Engine/Plugins/Experimental/MeshTerrainMode/Source/MeshTerrainMode/Private/Submodes`.
The audit includes optional tools. Commented-out commands and unrelated
Modeling Mode tools are excluded.

**All 48 palette entries have a Kaiju mapping.** The table counts display
entries, including the attribute editor in Edit and Paint. It does not
measure equivalence of defaults, algorithms or interaction. Follow each
link for the control comparison and known differences.

| Reference palette | Entries | Corresponding Kaiju tool IDs |
| --- | ---: | --- |
| [Create](create_edit.md) | 4 | `rectangle`, `heightmap`, `drawSpline`, `pattern` |
| [Edit](create_edit.md) | 11 | `convert`, `expand`, `split`, `stitch`, `merge`, `resection`, `duplicate`, `pivot`, `transform`, `editAttributes`, `inspect` |
| [Shapes and Pattern](shapes.md) | 10 | `box`, `sphere`, `cylinder`, `capsule`, `cone`, `torus`, `plane`, `disc`, `arrow`, `stairs` |
| [Sculpt](sculpt.md) | 10 | `offset`, `move`, `smooth`, `pinch`, `flatten`, `erase`, `heightSculpt`, `heightSmooth`, `heightFlatten`, `slopeErode` |
| [Paint](paint.md) | 3 | `paint`, `vertexPaint`, `attribute` |
| [Modifiers](modifiers.md) | 10 | `mesh`, `texture`, `spline`, `brush`, `noise`, `boolean`, `remesh`, `splineRemesh`, `lattice`, `patch` |

The [layer and build](layers.md) and [viewport](viewport.md) checklists
cover the surrounding editor. Unreal's Foliage mode is separate. The
[foliage comparison](foliage.md) covers workflows relevant to the terrain.
Kaiju includes additional sculpt and paint tools. In Kaiju, Y is up, XZ
is the ground plane, and coordinates are terrain-local. Distances and
axis locks need conversion when transferring a reference setup.

## Property comparisons

### Artist and MCP workflow checks

These checks cover Kaiju's editor and automation interfaces. Compare the
same asset IDs, exposed values and rendered result after reopening a file.

| Artist action | Corresponding Lua operation through MCP | Regression coverage |
| --- | --- | --- |
| Content texture inspector | `texture.meta`, `assets.set_virtual_texture` | `TestVirtualTextureContentInspector`, `streaming-texture` |
| Content RVT dialog and Stage volume | `rvt.open`, `rvt.save`, `rvt.fit`, `rvt.bake` | `TestRVTContentDialog`, `rvt-bake` |
| Studio output and sampling nodes | `material.patch` with `rvt.output` or `rvt.sample` | `TestMaterialRVTWorkflow`, `mesh-rvt-material` |
| Mesh Terrain build targets and RVT view | `terrain.patch` settings, `terrain.set_view`, `terrain.view` | `TestRuntimeVirtualTexturePublication`, `TestRuntimeVirtualTextureTerrainSettings`, `TestTerrainRVTTargetCameraAndMCP`, `TestTerrainRVTTargetProfileAndDocument`, `mesh-terrain-rvt-preview` |
| Foliage RVT writers and main-pass preview | `terrain.patch` species, `terrain.set_view`, `terrain.view` | `TestTerrainFoliageRVTPreviewTargets`, `TestRVTPreviewInstanceCoverageAndIsolation`, `mesh-terrain-rvt-foliage` |
| RVT writer, compression and adaptive tables | `rvt.open`, `rvt.save`, `render.settings` | `mesh-rvt-material-gpu`, `mesh-rvt-material-cpu`, `mesh-rvt-material-gpu-blocks`, `mesh-rvt-material-cpu-blocks`, `virtual-texture-pools` |
| Lighting profile, page budgets and counters | `render.configure`, `render.save`, `render.settings` | `virtual-texture-stats`, `streaming-texture-blocks` |
| [Regional HLOD](layers.md#regional-hlod) and build profiles | `terrain.current`, `terrain.patch` settings and profile edits, `terrain.compile`, `terrain.place` | `TestLiveTerrainHLODLevels`, `TestHLODLevelsSaveEditReopen`, `TestTerrainHLODHierarchyPublish`, `TestTerrainHLODTreeTransitions`, `TestTerrainHLODTreeFallback`, `mesh-terrain-hlod-levels` |
| Terrain tool inspector and stroke preview | `terrain.set_tool`, `terrain.inspector`, `terrain.tool_action` | `TestInspectorMCPAllTools` and [brush handoff](../../engine/automation_mcp.md#hand-an-unfinished-tool-to-an-artist) |
| Terrain point editing and regeneration | `terrain.query`, `terrain.write`, `terrain.spawn` | [PCG points](pcg.md) |

Viewport checks, live pointer replay and low-mip baking require an
attached editor. The headless session can edit the saved source and
submit resolved stamps. A live operation has access to the current camera,
unsaved drafts and resident pages. A fresh headless session reads from disk.

### Reference properties

Use the [terrain tools](tool_settings.md), [modifier settings](modifier_settings.md)
and [build settings](build_settings.md) tables for properties from MeshPartition.
See [Shapes and Pattern](shapes.md), [Paint](paint.md) and [Foliage](foliage.md)
for the libraries those tools use. The terrain tools table also covers
shared Modeling tools used by Create and Edit, including Draw Spline,
Edit Pivot, Bake Transform, Duplicate and Mesh Inspector.

### Other MeshPartition settings outside the six palettes

| Reference | Unreal properties | Kaiju controls and gaps |
| --- | --- | --- |
| Settings widget | `BoundsFilterActor` | **Stage bounds** filters the stack profile by the current Stage selection. It does not bind a persistent actor. |
| Instanced Projection | `bDrawAffectedBox`, `bDrawGlobalBounds`, `BlendMode`, `HeightFalloff`, `WeightChannels` | [Mesh instances](modifiers.md#shared-mesh-and-texture-instances) share a projection source, blending, falloff and outputs. Optional boxes enclose each transformed source and the full group. Use the stack preview to see affected terrain triangles. |
| Instanced Texture Patch | `Instances` | [Texture instances](modifiers.md#shared-mesh-and-texture-instances) share one image, footprint, adaptive refinement and channel settings at ordered XYZ centers. |
| Weight Utility | `Radius`, `Falloff`, `InnerValue`, `OuterValue`, `bCosineWeighted`, `MaxZDistance`, `WeightChannelName` | [Patch weight mode](modifiers.md#patch-modes) uses radial falloff, independent endpoints, cosine weighting and vertical reach in the stamp frame. |

## Shared settings

| Area | Implemented behavior | Difference or limit |
| --- | --- | --- |
| Palette | Choose a category, show all tool palettes, shorten labels, hide optional experimental tools. | Kaiju keeps its docked panels. Overlay position, tab docking and selection theme preferences are editor-specific. |
| Presets | Name, describe, order, load, overwrite and remove captured tool settings with embedded inputs. The artist and MCP share the same collection. | Presets live on each terrain. Kaiju does not read Unreal asset collections, user favorites or tool preset assets. |
| Interaction | Optional terrain grid snap on placement, configurable Escape and exit behavior for tool trials. | Escape and exit default to accepting artist previews. Automation trials and agent proposals require explicit acceptance. Workspace options last for the editor session. |
| Build | [Profiles and target mappings](layers.md) select material, collision, section complexity, drawing distance, spatial partition, four vertex weight outputs and up to 24 named texture weights. Shaded, Clusters and Stage share the output color mapping. | Build grid ownership uses centroids. Use Resection for geometric cuts. Resolve a target before publishing. Automatic packaging of multiple variants remains open. |
| Material and collision | Material Studio surfaces, [named weight sampling](../material_studio.md#sample-terrain-weights), baked section textures, vertex color packing, [runtime projections](paint.md#cross-mesh-materials), [streaming textures](../streaming_virtual_textures.md), Vulkan feedback, [collision materials](build_settings.md) and editable Stage entities. | One output UV stream. Each RVT stores a single projected surface. GPU and CPU writer graphs support a subset of Material Studio. Tag-based shared shading caches remain open. |
| Asset creation | Terrain source, explicit save, compile, publish, Stage save. Compiled assets reuse identical content. | Unreal project and per-user autogeneration folders, actor output types, World Partition, Level instances, PCG and Blueprint are not emulated. |

## Reproduce the comparison

Start with the [live Unreal defaults and plane cuts](create_edit.md),
[procedural editing checks](pcg.md), [water](water.md),
[16 km route](layers.md) and [scene comparison](../mesh_terrain_comparison.md).
Run `-integrationtest=mesh-terrain-weights` for the shaded section and
published atlas, and `-integrationtest=mesh-terrain-vt` and
`-integrationtest=mesh-terrain-vt-editor` for writer and receiver activation.
The latter tests count contact pixels on a sphere. The
[Mossbank example](../mesh_terrain.md#blend-ground-color-onto-nearby-rocks)
uses the same receiver graph on five editable boulders.

From `src` set `KAIJU_UE_ENGINE` to the local **Engine** directory of a
licensed installation with plugin source. The palette test reads registration
names and compares them with the mapping. The property test scans headers
in MeshPartition and MeshTerrainMode for editable declarations and checks that
each distinct name appears in this audit. In UE 5.9.0 it finds 451 declarations
and 357 distinct names. Names can repeat across tools. This check does not
evaluate behavior, defaults or inherited properties outside those plugins.
Without a reference installation the palette test checks Kaiju and MCP only
and the property test skips.

```powershell
$env:KAIJU_UE_ENGINE = 'C:\Program Files\Epic Games\UE_5.9\Engine'
go test -count=1 -v -tags="debug,editor,filedrop,rawsrc" -run '^TestTerrain(ReferencePalettes|ReferenceProperties|ControlCoverage|ConditionalControls)$' ./editor/automation ./editor/mesh_terrain
go test -count=1 -tags="debug,editor,filedrop,rawsrc" ./editor/mesh_terrain/... ./editor/automation ./editor/editor_workspace/mesh_terrain_workspace
```

`TestInspectorMCPAllTools` loads a tool authored through the Lua/MCP handler,
changes a meaningful value in the workspace, then reads the operation back.
It exercises additional settings with the operation disabled where
intermediate combinations would be invalid. `TestLiveToolTemplates`
checks the uncommitted inspector. The `mesh-terrain` and
`mesh-terrain-handoff` integration tests exercise representative Vulkan,
Stage and authenticated MCP workflows. These tests do not run Unreal or
compare engines pixel by pixel. Use `mesh-terrain-inspection` for the
rendered checkerboard, element labels and transform handles.

See the [artist guide](../mesh_terrain.md), [tool handoff](../../engine/automation_mcp.md#hand-an-unfinished-tool-to-an-artist)
and [scripted terrain workflow](../../engine/automation.md#author-editable-terrain).
