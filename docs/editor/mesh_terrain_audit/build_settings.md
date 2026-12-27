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
| `DefaultDefinition`, `MegaMeshDefinition`, `MeshPartitionDefinition` | **Partial**. Shared project definitions supply root priorities, build defaults, profiles and targets. Bind and Refresh update a local snapshot explicitly. No implicit project default. |
| `ModifierTypePriorities`, `Type`, `Priority` | **Partial**. Integer priority orders siblings. Integer subpriority orders operations within a layer. Stack order breaks ties. No fractional priorities. |
| `AffectedMegaMesh`, `BaseGrowth` with `X`, `Y`, `Z` | **Gap**. Operations belong to the open source. There is no independent actor retargeting or grouping by directional partition growth. |
| `bIsDisabled`, `bIsTemporarilyDisabledInEditor` | **Toggle** persists visibility. **Preview without operation** temporarily mutes one row. |
| `CompiledSectionBuildVariants`, variant `Name`, `PreviewSectionBuildVariant` | **Partial**. Load a named build profile. Clusters uses the active profile plus preview-only simplification. No independently assigned preview profile. |
| `MaxSectionComplexity`, `bSplitSectionsToMatchWorldPartitionRuntimeGrid` | **Partial**. `sectionTriangleLimit` caps faces and `gridSize` partitions by XZ centroid. No streaming grid binding. |
| `PerPlatformRuntimeSettings`, `Default`, `PerPlatform`, `BuildVariantNames` | **Partial**. Map a platform or quality target to a profile. Use resolves it with first-profile fallback. Compile the chosen settings explicitly. |
| `Layers`, `PerDefinitionBuildVariantDataLayers` | **Gap**. No association of runtime data layers with build profiles. |
| Definition `Material` | `material` selects a Material Studio asset for the published terrain. |
| `EditorMaterialOverride`, `MaterialInstance` | **Partial**. Material preview uses the source material. No separately editable preview instance. |
| `ChannelMap`, `ChannelDescs`, channel `Name`, `Channel`, `ConstChannelIndex` | **Partial**. Ordered names in the build profile route to a Material Studio sample by page and channel. Reinsert samples when reordering the names. |
| `bBuildChannelResources`, `ChannelTexture` on preview and compiled sections | **Partial**. Shaded, Clusters and publication share a per-section bake of up to 24 weights. Stage uses linear RGBA8 KTX assets. Vertex color packing remains independent. |
| `ChannelTexelSize`, `MaterialCacheTexelSize`, `ChannelUVLayoutMethod`, `ChannelVEUVSamplesPerSquareMeter`, `ChannelVEUVVoxelCount`, `ChannelPlaneProjectionNormalSource`, `ChannelPlaneProjectionFixedNormal` | **Partial**. Weight texel size sets target terrain units per texel. UV0 charts use a fitted layout or disjoint face tiles. Unreal's projection controls and shared shading cache remain open. |
| `PhysicalMaterialChannels`, `ChannelName`, physical `Material`, `MinimumCollisionRelevanceWeight`, `DefaultPhysicalMaterial` | **Partial**. Up to four packed weight channels supply per-face Box3D material IDs, friction, restitution and minimum weights. Unmatched faces use the rigidbody default. |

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
| `bIsSpatiallyLoaded`, `RuntimeGrid`, `DataLayerAssets`, `HLODLayer`, `bIncludeActorInHLOD` | **Partial**. SpatialMesh switches between detailed sections and up to four nested [regional HLOD](layers.md#regional-hlod) levels by camera distance. A missing proxy falls back to compatible finer regions. Entities and collision stay resident. World Partition actors and runtime data layers remain separate gaps. |
| `RuntimeVirtualTextures` | **Partial**. [Build profiles](../mesh_terrain.md#project-the-surface-onto-other-meshes) route each generated section to up to four shared RVT assets. Camera and MCP can preview any one configured projection at a time. Publishing fits missing volumes. Stage and Play evaluate writer graph attributes on the CPU and collect page feedback on supported Vulkan devices. |
| `FarFieldMeshEdgeLength` | A separate far-field mesh is unavailable. |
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
