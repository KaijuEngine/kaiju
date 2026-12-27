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
| Paint and erase | Radius, signed strength, Ctrl inverse paint, editable mask operations on unlocked layers, area erase or selected candidates. Shared mask receives one stamp per dab. | Erase suppresses generated instances or deletes manual pins. No separate target erase density. |
| Single | Snap to nearest triangle, optional separate minimum radius, all group members or cycle through visible species. | Explicit pins can override scatter filters. Group cycle uses authored single counts. |
| Fill | Fill the density channel across the terrain, reset exclusions, Ctrl-click to clear the channel. | Scope is the mesh, without an actor or component picker. Manual pins survive. |
| Select, lasso, deselect | Nearest, additive/subtractive radius brush, select all of species, indexed candidate, ID and local XYZ transform readout. | Explicit selections target one species. No global invalid-instance search. |
| Move, snap and reset | Translate selected plants, snap to nearest surface, inspect saved pins and exclusions, move detached pins to a new target or remove a pin. | Stable topology preserves attachment through sculpting. Changed triangle corners can detach pins. |
| Instance transforms | Inspect a placement, edit absolute XYZ Euler angles in degrees, positive XYZ scale and extra terrain-local XYZ offset. Use Auto per field or Reset transform to restore the current species rules without removing a pin. | Numeric controls only. No viewport rotation or scale gizmo. Offsets apply after spacing and can place plants closer together. Procedural overrides follow the candidate ID, which depends on triangle and sample order. |
| Reapply | Restore moved procedural overrides, erased candidates and individual rotation, scale or offset fields independently. Recheck height, slope, masks, color or spacing on stored pins. Failed pins remain available for recovery. | Scatter rules reevaluate at species scope. No brush-local density or collision reapplication. |
| Stage | Generated placement transforms, meshes and materials publish as individual editable child entities. | Republish takes transforms from the terrain source. No Unreal cluster, HISM or per-type culling settings. Limits are 128 species, one million candidates and 100,000 placements, subject to Stage capacity. |

## Property crosswalk

These tables cover `FFoliageUISettings`, the editable properties of `UFoliageType` and its static mesh and actor subclasses, and their nested mask and falloff fields. Deprecated aliases are omitted. Grouped rows follow property order where applicable.

| Unreal editor property | Kaiju workspace or gap |
| --- | --- |
| `bPaintToolSelected`, `bEraseToolSelected`, `bPaintBucketToolSelected` | `foliageMode` values `paint`, `erase`, `fill` |
| `bSelectToolSelected`, `bLassoSelectToolSelected`, `bReapplyToolSelected` | `select`, `lasso`, `reapply` |
| `bReapplyPaintBucketToolSelected` | Partial. `reapply` without a radius covers the source mesh. No actor bucket. |
| `Radius`, `PaintDensity`, `UnpaintDensity` | `radius`, signed `strength`. No independent unpaint target. |
| `IsInSingleInstantiationMode`, `SingleInstantiationPlacementMode`, `SingleInstantiationCycleThroughIndex` | `single`, `singleMode` (`all` or `cycle`) and index derived from `nextPin` across visible `brushGroup` members. |
| `IsInQuickSingleInstantiationMode`, `IsInQuickEraseMode` | No temporary mode toggles. Ctrl in Paint removes density. |
| `IsInSpawnInCurrentLevelMode`, `bFilterLandscape`, `bFilterStaticMesh`, `bFilterBSP`, `bFilterFoliage`, `bFilterTranslucent` | Gap. Placement targets the evaluated terrain only. |
| `bShowPaletteItemDetails`, `bShowPaletteItemTooltips`, `ActivePaletteViewMode`, `PaletteThumbnailScale` | No corresponding palette preferences. |
| `WindowX`, `WindowY`, `WindowWidth`, `WindowHeight` | No standalone foliage window. |

| Unreal foliage type property | Kaiju species setting or gap |
| --- | --- |
| `Mesh`, `OverrideMaterials`, `NaniteOverrideMaterials`, `ComponentClass` | `mesh`, one `material`. No per-slot, Nanite-specific or component-class controls. |
| `ActorClass`, `bShouldAttachToBaseComponent`, `bStaticMeshOnly`, `StaticMeshOnlyComponentClass` | No actor foliage type. Mesh pins use triangle anchors. |
| `IsSelected` | Partial. Visible `brushGroup` members participate together. |
| `Density`, `DensityAdjustmentFactor`, `Radius` | `density` per square terrain unit and `spacing`. No separate adjustment factor. |
| `bSingleInstanceModeOverrideRadius`, `SingleInstanceModeRadius` | `singleRadius`. Zero allows free placement. |
| `Scaling`, `ScaleX`, `ScaleY`, `ScaleZ` | `scaling`, `minScale` / `maxScale` for X or uniform, `minScaleY` / `maxScaleY`, `minScaleZ` / `maxScaleZ`. |
| `VertexColorMaskByChannel`, `UseMask`, `MaskThreshold`, `InvertMask` | `redMask`, `greenMask`, `blueMask`, `alphaMask` select `off`, `above` or `below`. Each has a corresponding `redThreshold`, `greenThreshold`, `blueThreshold` or `alphaThreshold`. |
| `ZOffset`, `AlignToNormal`, `AlignMaxAngle` | `offset` through `offset + offsetRange` along the local normal, `alignNormal`, `alignMaxAngle`. |
| `AverageNormal`, `AverageNormalSingleComponent`, `AverageNormalSampleCount` | `averageNormal` interpolates vertex normals. No component restriction or ray count. |
| `RandomYaw`, `RandomPitchAngle`, `GroundSlopeAngle`, `Height` | `randomYaw`, `randomPitch`, `minSlope` / `maxSlope`, `minHeight` / `maxHeight`. |
| `LandscapeLayers`, `MinimumLayerWeight`, `ExclusionLandscapeLayers`, `MinimumExclusionLayerWeight` | `mask`, `minWeight`, `excludeMask`, `excludeWeight`. One inclusion and one exclusion channel. |
| `CollisionWithWorld`, `CollisionScale` | No world overlap checks. |
| `ReapplyDensity`, `ReapplyCollisionWithWorld` | No corresponding reapply flags. |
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
| `bRenderCustomDepth`, `CustomDepthStencilWriteMask`, `CustomDepthStencilValue`, `TranslucencySortPriority`, `RuntimeVirtualTextures`, `VirtualTextureCullMips`, `VirtualTextureRenderPassType` | Depth, translucency and virtual textures. |

## Verification

Discover controls with `kaiju.terrain.tools{tool="foliage"}`. Use `terrain.patch` edits `foliage` and `editFoliage`, `terrain.select_foliage` and `terrain.current` or `terrain.inspect` with `detail="pins"` or `"placements"`. A filtered pin has `suppressed=true`. A detached pin has `attached=false`. The `reattach` edit requires its candidate ID and a terrain-local center.

For individual transforms supply `edit={action="transform", candidates={id}, rotation={0,45,0}, scale={1,2,1}, offset={0,.1,0}}`. Omit fields to preserve their values. Use `action="resetTransform"` with candidate IDs and optional `reset={"scale"}`. Inspect `detail="overrides"` for stored edits including hidden plants. The workspace displays evaluated placement transforms and lists edited fields.

From `src` run the following tests. The workspace tests drive Go UI controls and Lua handoffs. They do not compare GPU output with Unreal.

```powershell
go test -count=1 -tags="debug,editor,filedrop,rawsrc" ./editor/mesh_terrain ./editor/mesh_terrain/publish ./editor/automation ./editor/editor_workspace/mesh_terrain_workspace -run 'TestFoliage|TestScatter|TestTerrainFoliage|TestTerrainResetPins|TestArtistPin|TestMeshTerrainPins|TestTerrainPrimitiveFoliage'
```
