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
| Instanced Projection | `bDrawAffectedBox`, `bDrawGlobalBounds`, `BlendMode`, `HeightFalloff`, `WeightChannels` | Build previews show affected triangles. Each projection has separate blending, falloff and output channels. There is no shared instance array or global instance bounds overlay. |
| Instanced Texture Patch | `Instances` | Reuse an image via a preset on individual operations. There is no instanced texture modifier. |
| Weight Utility | `Radius`, `Falloff`, `InnerValue`, `OuterValue`, `bCosineWeighted`, `MaxZDistance`, `WeightChannelName` | Paint a named weight with brush radius and falloff. No matching radial utility with independent endpoints, cosine weighting and a separate height limit. |

## Shared settings

| Area | Implemented behavior | Difference or limit |
| --- | --- | --- |
| Palette | Choose a category, show all tool palettes, shorten labels, hide optional experimental tools. | Kaiju keeps its docked panels. Overlay position, tab docking and selection theme preferences are editor-specific. |
| Presets | Name, describe, order, load, overwrite and remove captured tool settings with embedded inputs. The artist and MCP share the same collection. | Presets live on each terrain. Kaiju does not read Unreal asset collections, user favorites or tool preset assets. |
| Interaction | Optional terrain grid snap on placement, configurable Escape and exit behavior for tool trials. | Escape and exit default to discard. Agent proposals require explicit acceptance. Workspace options last for the editor session. |
| Build | Named profiles select material, collision, section complexity, spatial partition and four vertex weight outputs. Clusters and Stage use the same output preparation. | Grid ownership uses triangle centroids. There is no automatic per-platform profile selection or concurrent set of runtime variants. |
| Material and collision | Material Studio surface, vertex color packing, compiled collision and editable Stage entities. | Per-channel physical materials, arbitrary channel texture baking, runtime virtual textures, HLOD and Unreal material cache settings have no equivalent here. |
| Asset creation | Terrain source, explicit save, compile, publish, Stage save. Compiled assets reuse identical content. | Unreal project and per-user autogeneration folders, actor output types, World Partition, Level instances, PCG and Blueprint are not emulated. |

## Reproduce the comparison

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
