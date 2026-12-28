# Mesh Terrain foliage audit

## Reference boundary

The local Unreal Engine 5.9 source registers Create, Edit, Modifiers, Paint, Sculpt and Shapes under `Plugins/Experimental/MeshTerrainMode/Source/MeshTerrainMode/Private/Submodes`. Foliage belongs to the separate **FoliageEdit** editor. The Mesh Partition editor excludes preview mesh, static mesh preview and partition collision components from foliage base IDs in `MeshPartitionEditorModule.cpp`. Their replacement should not delete painted foliage.

The comparison below uses `Source/Editor/FoliageEdit/Private/FoliageEditActions.cpp`, `FoliageEdMode.cpp`, `Source/Runtime/Foliage/Public/FoliageType.h` and the scaling logic in `Private/InstancedFoliage.cpp`. Kaiju stores species, channel operations and triangle anchors in the terrain document. The preview and Stage publication both evaluate those records. Y is up.

## Tool and settings checklist

| Tool | Implemented in workspace and Lua | Differences and limits |
| --- | --- | --- |
| Species palette | Add, duplicate, remove, hide, choose mesh and material, name, seed and brush group. Copies own their pins and share named channels. | Named groups target visible species. No Unreal Actor Foliage, level picker or shared Foliage Type asset. |
| Scatter | Surface-area density, spacing across sections, min/max slope and height, thresholded probability mask, exclusion channel, independent RGBA thresholds with above/below tests. | One channel each for inclusion and exclusion. No world collision, actor-type trace filters, Landscape layer lists or procedural volume simulation. |
| Placement | Uniform, free and paired-axis scaling with XYZ ranges, offset range, normal alignment and tilt cap, smoothed normals, random yaw and pitch. | Uses interpolated vertex normals for smoothing. No sampled trace count or single-component sampling toggle. |
| Paint and erase | Radius, signed strength, Ctrl inverse paint, editable mask operations on unlocked layers, area erase or selected candidates. Shared mask receives one stamp per dab. | Erase density sets the retained fraction of the species density over the circular brush area. Explicit selections bypass the target. |
| Single | Snap to nearest triangle, optional separate minimum radius, all group members or cycle through visible species. | Explicit pins can override scatter filters. Group cycle uses authored single counts. |
| Fill | Fill the density channel across the terrain, reset exclusions, Ctrl-click to clear the channel. | Scope is the mesh, without an actor or component picker. Manual pins survive. |
| Select, lasso, deselect | Nearest, additive/subtractive radius brush, select all of species, select invalid, indexed candidate, ID and local XYZ transform readout. | Invalid selection checks the active species for detached pins and individual offsets more than 0.05 terrain units beyond the species offset allowance. It uses the terrain mesh, without a world collision sweep. |
| Move, snap and reset | Translate selected plants, snap to nearest surface with End, inspect saved pins and exclusions, move detached pins to a new target or remove a pin. | Resection retains pins whenever corner IDs are stable. Changed triangle corners can detach pins. Snap selected uses their last attached positions. |
| Instance transforms | Inspect a placement, edit absolute XYZ Euler angles in degrees, positive XYZ scale and extra terrain-local XYZ offset. Use Auto per field or Reset transform to restore the current species rules without removing a pin. | Numeric controls only. No viewport rotation or scale gizmo. Offsets apply after spacing and can place plants closer together. Procedural overrides follow the candidate ID, which depends on triangle and sample order. |
| Reapply | Adjust density by a factor of the original count at stroke start. Restore moved procedural overrides, erased candidates and individual rotation, scale or offset fields independently. Recheck height, slope, masks, color or spacing on stored pins. Failed pins remain available for recovery. | Density changes apply within the brush sphere or to the entire species at zero radius. Scatter filters and spacing can limit additions. No collision reapplication. |
| Stage | Generated placement transforms, meshes and materials publish as individual editable child entities. | Republish takes transforms from the terrain source. No Unreal cluster, HISM or per-type culling settings. Limits are 128 species, one million candidates and 100,000 placements, subject to Stage capacity. |

## Property crosswalk

These tables cover `FFoliageUISettings`, the editable properties of `UFoliageType` and its static mesh and actor subclasses, and their nested mask and falloff fields. Deprecated aliases are omitted. Grouped rows follow property order where applicable.

| Unreal editor property | Kaiju workspace or gap |
| --- | --- |
| `bPaintToolSelected`, `bEraseToolSelected`, `bPaintBucketToolSelected` | `foliageMode` values `paint`, `erase`, `fill` |
| `bSelectToolSelected`, `bLassoSelectToolSelected`, `bReapplyToolSelected` | `select`, `lasso`, `reapply` |
| `bReapplyPaintBucketToolSelected` | Partial. `reapply` without a radius covers the source mesh. No actor bucket. |
| `Radius`, `PaintDensity`, `UnpaintDensity` | `radius`, signed `strength`, per-species `eraseDensity` in 0..1. |
| `IsInSingleInstantiationMode`, `SingleInstantiationPlacementMode`, `SingleInstantiationCycleThroughIndex` | `single`, `singleMode` (`all` or `cycle`) and index derived from `nextPin` across visible `brushGroup` members. |
| `IsInQuickSingleInstantiationMode`, `IsInQuickEraseMode` | No temporary mode toggles. Ctrl in Paint removes density. |
| `IsInSpawnInCurrentLevelMode`, `bFilterLandscape`, `bFilterStaticMesh`, `bFilterBSP`, `bFilterFoliage`, `bFilterTranslucent` | Gap. Placement targets the evaluated terrain only. |
| `bShowPaletteItemDetails`, `bShowPaletteItemTooltips`, `ActivePaletteViewMode`, `PaletteThumbnailScale` | No corresponding palette preferences. |
| `WindowX`, `WindowY`, `WindowWidth`, `WindowHeight` | No standalone foliage window. |

| Unreal foliage type property | Kaiju species setting or gap |
| --- | --- |
| `Mesh`, `OverrideMaterials`, `NaniteOverrideMaterials`, `ComponentClass` | `mesh`, one `material`. No per-slot, Nanite-specific or component-class controls. |
| `RuntimeVirtualTextures`, `VirtualTextureCullMips`, `VirtualTextureRenderPassType` | `runtimeVirtualTexture`, up to three `additionalVirtualTextures`, `skipMips` and `mainPass`. The writer also supports `sortPriority` and `minCoverage`. |
| `ActorClass`, `bShouldAttachToBaseComponent`, `bStaticMeshOnly`, `StaticMeshOnlyComponentClass` | No actor foliage type. Mesh pins use triangle anchors. |
| `IsSelected` | Partial. Visible `brushGroup` members participate together. |
| `Density`, `DensityAdjustmentFactor`, `Radius` | `density` per square terrain unit, `densityAdjustmentFactor` in 0..1000 and `spacing`. |
| `bSingleInstanceModeOverrideRadius`, `SingleInstanceModeRadius` | `singleRadius`. Zero allows free placement. |
| `Scaling`, `ScaleX`, `ScaleY`, `ScaleZ` | `scaling`, `minScale` / `maxScale` for X or uniform, `minScaleY` / `maxScaleY`, `minScaleZ` / `maxScaleZ`. |
| `VertexColorMaskByChannel`, `UseMask`, `MaskThreshold`, `InvertMask` | `redMask`, `greenMask`, `blueMask`, `alphaMask` select `off`, `above` or `below`. Each has a corresponding `redThreshold`, `greenThreshold`, `blueThreshold` or `alphaThreshold`. |
| `ZOffset`, `AlignToNormal`, `AlignMaxAngle` | `offset` through `offset + offsetRange` along the local normal, `alignNormal`, `alignMaxAngle`. |
| `AverageNormal`, `AverageNormalSingleComponent`, `AverageNormalSampleCount` | `averageNormal` interpolates vertex normals. No component restriction or ray count. |
| `RandomYaw`, `RandomPitchAngle`, `GroundSlopeAngle`, `Height` | `randomYaw`, `randomPitch`, `minSlope` / `maxSlope`, `minHeight` / `maxHeight`. |
| `LandscapeLayers`, `MinimumLayerWeight`, `ExclusionLandscapeLayers`, `MinimumExclusionLayerWeight` | `mask`, `minWeight`, `excludeMask`, `excludeWeight`. One inclusion and one exclusion channel. |
| `CollisionWithWorld`, `CollisionScale` | No world overlap checks. |
| `ReapplyDensity`, `ReapplyCollisionWithWorld` | `reapplyDensity` for area edits. No world collision equivalent. |
| `ReapplyRadius`, `ReapplyGroundSlope`, `ReapplyHeight`, `ReapplyLandscapeLayers`, `ReapplyVertexColorMask` | `reapplySpacing`, `reapplySlope`, `reapplyHeight`, `reapplyMask`, `reapplyColor` check stored pins. |
| `ReapplyAlignToNormal`, `ReapplyRandomYaw`, `ReapplyRandomPitchAngle` | `reapplyRotation` restores the whole generated rotation. No independent angle switches. |
| `ReapplyScaling`, `ReapplyScaleX`, `ReapplyScaleY`, `ReapplyScaleZ`, `ReapplyZOffset` | `reapplyScale` and `reapplyOffset` reset whole vectors. No independent axis switches. |

| Unreal properties without Kaiju species controls | Missing control family |
| --- | --- |
| `CollisionRadius`, `ShadeRadius`, `NumSteps`, `InitialSeedDensity`, `AverageSpreadDistance`, `SpreadVariance`, `SeedsPerStep`, `DistributionSeed`, `MaxInitialSeedOffset` | Growth simulation. `seed` controls terrain scatter only. |
| `bCanGrowInShade`, `bSpawnsInShade`, `MaxInitialAge`, `MaxAge`, `OverlapPriority`, `ProceduralScale`, `ScaleCurve`, `DensityFalloff`, `bUseFalloffCurve`, `FalloffCurve` | Procedural growth and volume curves. |
| `Mobility`, `CullDistance`, `bEnableDensityScaling`, `bEnableDiscardOnLoad`, `bEnableCullDistanceScaling`, `bIncludeInHLOD` | Mobility, distance and scalability policy. |
| `CastShadow`, `bAffectDynamicIndirectLighting`, `bAffectDistanceFieldLighting`, `bCastDynamicShadow`, `bCastStaticShadow`, `bCastContactShadow`, `bCastShadowAsTwoSided`, `ShadowCacheInvalidationBehavior` | Lighting and shadows. |
| `bReceivesDecals`, `bOverrideLightMapRes`, `OverriddenLightMapRes`, `LightmapType`, `LightingChannels`, `bUseAsOccluder`, `bVisibleInRayTracing`, `bVisibleInReflections` | Rendering and lighting channels. |
| `bEvaluateWorldPositionOffset`, `WorldPositionOffsetDisableDistance`, `NanitePixelProgrammableDistance`, `BodyInstance`, `CustomNavigableGeometry` | Vertex displacement, physics and navigation. |
| `bRenderCustomDepth`, `CustomDepthStencilWriteMask`, `CustomDepthStencilValue`, `TranslucencySortPriority` | Depth and translucency. RVT priority only orders overlapping projected surfaces. |

## Project foliage into a runtime virtual texture

Select a species under **Foliage** and choose **RVT target**. The next
three pickers accept distinct additional RVT assets. Use **RVT main
pass**, **RVT priority**, **Skip mips** and **Min coverage** to set the
[writer behavior](../runtime_virtual_texture.md#control-writer-visibility-and-overlap).
Changes update the live draft before publication. In **Shaded**, `always`
shows the plant, `never` hides its mesh while keeping its projection and
`from-volume` hides the mesh if any assigned active Stage volume has
**Hide Primitives** enabled. With no active matching volume the conditional
mesh stays visible. Clearing the species' targets restores ordinary drawing.

Under **Camera**, set **Display** to **RVT** and pick an **RVT target**.
This view shows projected base color on the terrain. A shared target
combines the terrain and matching plants. A foliage-only target uses
the terrain as the display surface and excludes its color from the
projection. The preview resolves each species' published mesh and material
settings. A Material Studio **RVT Output** graph supplies the writer
values, with vertex color as the fallback. Main-pass visibility does
not filter writers. Coverage and mip limits apply per placement.

The editor fits a private volume around the visible terrain and contributing
plants. It does not write into Stage volumes or their baked pages. The
volume can have different bounds from a manually fitted Stage volume.
Only placements inside the active preview region contribute. The preview
expands the selected output's foliage into at most eight million triangles.
For larger populations choose a smaller preview region. Hidden species and
species without placements can still list a target with no visible pages.

Publication checks every assigned target. Each placed plant receives a
**TerrainVT** writer. Sections and species can share one projection.
Publishing creates and fits missing volumes once, leaving existing
volumes in place. Clear the first target to remove all generated outputs
from that species on the next publish. Removing a placement also removes
its generated writer. Changing its target manually or turning it into a
receiver gives it independent ownership. Publication stops before
deleting a plant with that component.

For the same edit in an attached editor, substitute an existing RVT path
and a species index. Save and publish the terrain after applying the edit.

```lua
local t = kaiju.terrain
local surface = kaiju.rvt.open{path="Content/Meadow.rvt"}
local draft = t.patch{revision=t.current().revision, edits={{
    op="foliage", index=1, species={
        runtimeVirtualTexture=surface.id, mainPass="from-volume",
        sortPriority=8, skipMips=1, minCoverage=0
    }
}}}
t.apply{revision=draft.revision}
```

Read `kaiju.terrain.view().rvtTargets` after the edit. Terrain slots 1–4
retain gaps. Distinct additional species targets follow in species order,
starting at 5. Use the asset ID when automating selection across edits.

```lua
local t = kaiju.terrain
local id = kaiju.rvt.open{path="Content/Meadow.rvt"}.id
for slot, asset in ipairs(t.view().rvtTargets) do
    if asset == id then
        return t.set_view{mode="RVT", rvtTarget=slot}
    end
end
error("Meadow is not assigned to a writer")
```

In a second call, read `kaiju.terrain.view()`. `foliageMainPass` counts
placements eligible for Shaded and `rvtFoliageWriters` counts matching
placements before per-mip culling. Check `ready` and `rvt.resident`
before capturing `terrain`. The Vulkan integration test
`mesh-terrain-rvt-foliage` exercises the camera handoff, writer ordering,
target selection and the Shaded visibility controls.

## Verification

After a topology change use **Select invalid** then **Snap selected** or press
**End** with the cursor in the viewport. Markers show the last attached
positions. Snap clears individual offsets and preserves scale and rotation.
Older detached pins without a saved location still need an explicit Move
target. In editor Lua the same repair uses a private draft and its revision.

```lua
local t = kaiju.terrain
local ids = t.select_foliage{index=1, invalid=true}
if #ids > 0 then
    local d = t.inspect()
    t.patch{revision=d.revision, edits={{
        op="editFoliage", index=1, edit={action="snap", candidates=ids}
    }}}
end
```

An area erase with density 4, erase density 0.5 and radius 2 leaves up to
25 plants in the brush. Enable **Adjust density** and set **Density factor**
before brushing Reapply. A factor of 0.5 halves the count at stroke start,
1 keeps it and 1.5 requests 50 percent more. Explicit ID selections apply
the other reapply options without changing the density target.

Discover controls with `kaiju.terrain.tools{tool="foliage"}`. Use `terrain.patch` edits `foliage` and `editFoliage`, `terrain.select_foliage` and `terrain.current` or `terrain.inspect` with `detail="pins"` or `"placements"`. A filtered pin has `suppressed=true`. A detached pin has `attached=false`. The `reattach` edit requires its candidate ID and a terrain-local center.

For individual transforms supply `edit={action="transform", candidates={id}, rotation={0,45,0}, scale={1,2,1}, offset={0,.1,0}}`. Omit fields to preserve their values. Use `action="resetTransform"` with candidate IDs and optional `reset={"scale"}`. Inspect `detail="overrides"` for stored edits including hidden plants. The workspace displays evaluated placement transforms and lists edited fields.

From `src` run the following tests. The workspace tests drive Go UI controls and Lua handoffs. They do not compare GPU output with Unreal.

```powershell
go test -count=1 -tags="debug,editor,filedrop,rawsrc" ./editor/mesh_terrain ./editor/mesh_terrain/publish ./editor/automation ./editor/editor_workspace/mesh_terrain_workspace -run 'TestFoliage|TestScatter|TestTerrainFoliage|TestTerrainResetPins|TestArtistPin|TestMeshTerrainPins|TestTerrainPrimitiveFoliage'
```
