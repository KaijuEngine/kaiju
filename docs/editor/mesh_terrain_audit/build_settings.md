# Build and mode properties

This is a source audit against the installed Unreal Engine 5.9 experimental
plugins. It covers properties declared with `EditAnywhere`, `EditDefaultsOnly`
or `EditInstanceOnly` in the headers below. Related properties share a row.
**Partial** identifies a difference in behavior or scope. **Gap** means the
terrain authoring workflow has no corresponding control. See [Layers and
publishing](layers.md) for exercised workflows and tests.

## Mesh Partition definition and layers

Checked `MeshPartitionDefinition.h`, `MeshPartitionSettings.h`, `MeshPartition.h`,
`MeshPartitionChannel.h`, `MeshPartitionDataLayerContainer.h`, the modifier,
preview, compiled section and editor component headers, and
`MeshPartitionMaterialExpressionUtils.h`.

| Unreal property | Kaiju mapping |
| --- | --- |
| `DefaultDefinition`, `MegaMeshDefinition`, `MeshPartitionDefinition` | **Partial**. Source documents contain settings and named profiles. No project-wide reusable definition asset. |
| `ModifierTypePriorities`, `Type`, `Priority` | **Partial**. Layer order and operation rank control replay. **Move** changes both. No fractional priorities. |
| `AffectedMegaMesh`, `BaseGrowth` with `X`, `Y`, `Z` | **Gap**. Operations belong to the open source. There is no independent actor retargeting or grouping by directional partition growth. |
| `bIsDisabled`, `bIsTemporarilyDisabledInEditor` | **Toggle** persists visibility. **Preview without operation** temporarily mutes one row. |
| `CompiledSectionBuildVariants`, variant `Name`, `PreviewSectionBuildVariant` | **Partial**. Load a named build profile. Clusters uses the active profile plus preview-only simplification. No independently assigned preview profile. |
| `MaxSectionComplexity`, `bSplitSectionsToMatchWorldPartitionRuntimeGrid` | **Partial**. `sectionTriangleLimit` caps faces and `gridSize` partitions by XZ centroid. No streaming grid binding. |
| `PerPlatformRuntimeSettings`, `Default`, `PerPlatform`, `BuildVariantNames` | **Gap**. Profiles are selected manually. |
| `Layers`, `PerDefinitionBuildVariantDataLayers` | **Gap**. No association of runtime data layers with build profiles. |
| Definition `Material` | `material` selects a Material Studio asset for the published terrain. |
| `EditorMaterialOverride`, `MaterialInstance` | **Partial**. Material preview uses the source material. No separately editable preview instance. |
| `ChannelMap`, `ChannelDescs`, channel `Name`, `Channel`, `ConstChannelIndex` | **Partial**. Named vertex weights, channel inspection and RGBA routing via `outputChannels`. No dedicated terrain sampling node. |
| `bBuildChannelResources`, `ChannelTexture` on preview and compiled sections | **Partial**. Optional RGBA vertex packing. No generated channel texture resource. |
| `ChannelTexelSize`, `MaterialCacheTexelSize`, `ChannelUVLayoutMethod`, `ChannelVEUVSamplesPerSquareMeter`, `ChannelVEUVVoxelCount`, `ChannelPlaneProjectionNormalSource`, `ChannelPlaneProjectionFixedNormal` | **Gap**. No channel texture atlas, material cache or projection controls. |
| `PhysicalMaterialChannels`, `ChannelName`, physical `Material`, `MinimumCollisionRelevanceWeight`, `DefaultPhysicalMaterial` | **Gap**. Published rigidbody properties apply to whole sections. |

## Transformers, simplification and collision

Checked `MeshPartitionTransformerPipeline.h`, `MeshPartitionTransformer.h`,
the editor's `MeshPartition*Transformer.h` headers, `MeshPartitionMeshSkirt.h`,
`MeshPartitionSimplifyUtils.h` and `Private/MeshPartitionCollisionGeneration.h`.
The platform-cell and runtime-cell transformers expose no additional editable
fields in their own headers.

| Unreal property | Kaiju mapping |
| --- | --- |
| `TransformerPipeline`, `Transformers` | **Gap**. The output pipeline has a fixed order. |
| `SubSectionSize` | **Partial**. `gridSize` sets output cell spacing in terrain units. |
| `bIsSpatiallyLoaded`, `RuntimeGrid`, `DataLayerAssets`, `HLODLayer`, `bIncludeActorInHLOD` | **Gap**. No World Partition actor or HLOD policies. |
| `FarFieldMeshEdgeLength`, `RuntimeVirtualTextures` | **Gap**. No far-field mesh or virtual texture transformer. |
| `bApplyMeshSkirt`, `MeshSkirtSettings`, `Width`, `PushDown`, `PushMethod`, `PushDirection`, `VertexSnapTolerance`, `BoundaryMinPerimeter` | **Gap**. Section splitting preserves shared boundaries. No skirt generation. |
| `bUseNanite` | **Partial**. Published sections always use Kaiju virtualized geometry. No per-profile switch. |
| `NaniteFallbackMode`, `NaniteFallbackTarget`, `NaniteFallbackPercentTriangles`, `NaniteFallbackRelativeError` | **Gap**. No configurable fallback mesh budget. |
| `bEnableRayTracingProxy`, `RayTracingFallbackTarget`, `RayTracingFallbackPercentTriangles`, `RayTracingFallbackRelativeError` | **Gap**. No ray-tracing proxy controls. |
| `LODs`, `LODStreaming`, `NumStreamedLODs`, `bReduceMesh`, `SimplifierSettings` | **Gap**. No authored LOD list or per-LOD reduction settings. |
| Static simplifier `Mode`, `ScreenSize`, `PixelError` | **Gap**. No per-build screen-space reduction settings. |
| SimplifyUtils and static simplifier `EdgeLength` | **Partial**. `previewEdgeLength` applies only to the Clusters display. Published triangles retain authored detail. |
| Both simplifiers' `ErrorTolerance`, `MinTrianglesFraction`, `MaxTrianglesFraction`, `ScaleCorrection`, `MeshRegularization` | **Gap**. Triangle limits split sections without discarding triangles. |
| Both simplifiers' `NormalAttributeWeight`, `TangentAttributeWeight`, `ColorAttributeWeight`, `TexCoordAttributeWeight`, `WeightLayerWeight` | **Gap**. No editable attribute penalties. |
| Static mesh and collision `CollisionProfile`, `bCanEverAffectNavigation` | **Partial**. `collision` generates a static mesh collider per section. No collision profile or navigation generation selector. |
| `CollisionSimplificationSettings`, `bFastCook`, `bDisableActiveEdgePrecompute` | **Gap**. Collision takes the full section triangles. |
| Collision `bCutMeshAlongMaterialBoundaries`, `MaterialBoundaryCutSnapTolerance`, `MaterialBoundaryDistanceTolerance` | **Gap**. No collision-specific material seam processing. |
| Collision `bSimplifyCollision`, `SimplifyMethod`, `ErrorTolerance`, `EdgeLength`, `bOverrideErrorToleranceBelowWorldZ`, `WorldZThreshold`, `ErrorToleranceBelowWorldZ` | **Gap**. No independent collider reduction or height-dependent tolerance. |
| Collision `bScaleAccuracyViaNormal`, `LocalAccuracyScale`, `ScaleToMinNormalAngle`, `ScaleFromMaxNormalAngle`, `ScaleAccuracyNormalDirection` | **Gap**. No normal-based collider accuracy controls. |

The scalability menu in `MeshPartitionEditorUIModule.cpp` uses console
variables rather than editable properties. `CVarMegaMeshEnablePreviewSimplification`,
`CVarMegaMeshPreviewSimplificationEdgeLength` and
`CVarMegaMeshPreviewSimplificationMinVertexNumber` correspond to
`previewSimplify`, `previewEdgeLength` and `previewMinVertices` in
`terrain.set_view`.

## Mesh Terrain mode

Checked `MeshTerrainMode/Private/MeshTerrainModeSettings.h`. Kaiju exposes
workspace preferences through the tool inspector and viewport controls.

| Unreal property | Kaiju mapping |
| --- | --- |
| `AssetGenerationLocation`, `AssetGenerationMode`, `DefaultMeshObjectType`, `AutoGeneratedAssetPath` | **Partial**. Explicit Compile and Publish generate mesh assets under `Content/MeshTerrain`. No output type or destination preferences. |
| `bStoreUnsavedLevelAssetsInTopLevelGameFolder`, `bUsePerUserAutogenSubfolder`, `AutogenSubfolderUserNameOverride`, `bAppendRandomStringToName` | **Gap**. Asset names derive from content hashes. |
| `bRespectLevelEditorGizmoMode`, `bEnableMeshSelections` | **Partial**. The terrain viewport provides its own selection and gizmo controls. No Stage gizmo inheritance or global selection UI preference. |
| `SectionName`, `ToolName`, both `Color` fields | **Gap**. No user-defined category or tool colors. |
| `BrushAlphaSets`, collection set `Name`, `Collections` | **Partial**. Brush rasters and tool presets are available. No editor collection sets. |
| `bShowCategoryButtonLabels`, `bAlwaysShowToolButtons` | **Partial**. `shortLabels` abbreviates labels and `allTools` expands palettes. |
| `bEscapeAcceptsToolResult`, `bExitModeAcceptsToolResult` | `acceptOnEscape` and `acceptOnExit` apply to interactive tool previews. Build previews and proposals require explicit handling. |
| `UnselectedColor`, `HoverOverSelectedColor`, `HoverOverUnselectedColor`, `GeometrySelectedColor`, `GeometrySoftSelectedColor` | **Gap**. No user-configurable element highlight colors. |
| `SubmodeToolPanelSize`, `DetailsOverlayPosition`, `DetailsOverlaySize`, `QuickSettingsOverlayPosition` | **Gap**. No saved overlay layout preferences. |
