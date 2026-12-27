# Modifier property crosswalk

[Modifier behavior and checks](modifiers.md) · Unreal Engine 5.9 MeshPartition · Kaiju Mesh Terrain

The left column lists editable property identifiers, including nested settings.
The right column uses Kaiju operation keys from `terrain.tools`. **Partial**
marks a difference in scope or behavior. **Gap** marks a missing control.
Kaiju uses Y for elevation and XZ for the ground plane. Distances and
normalized falloff fractions need conversion.

## Shared settings

| Unreal property | Kaiju setting or gap |
| --- | --- |
| `ModifierType`, `Type` | `tool` |
| `AffectedMegaMesh` | **Partial** — active terrain document |
| `Priority` | **Partial** — layer and operation order |
| `bIsDisabled` | `hidden` |
| `bIsTemporarilyDisabledInEditor` | **Gap** — independent temporary mute |
| `BaseGrowth`, `X`, `Y`, `Z` | **Gap** — per-axis terrain growth |
| `MeshSourceMode`, `StaticMesh`, `MeshComponent` | **Partial** — Mesh and Boolean capture `source` snapshots without live component links |
| `DesiredLOD` | **Gap** — source LOD selector |

## MeshProject · `mesh`

| Unreal property | Kaiju setting or gap |
| --- | --- |
| `VerticalExtentUp`, `VerticalExtentDown` | `reachUp`, `reachDown` |
| `bUseRelativeProjectionDirection`, `AbsoluteProjectionDirection`, `RelativeProjectionDirection` | `relativeAxis`, `normal`, `rotation` in `axis` mode |
| `BlendMode`, `BlendSoftness` | `heightBlend`, `blendSoftness` |
| `HeightFalloff`, `Mode`, `Distance`, `CornerRadius` | **Partial** — `brush.profile`, `falloff`, `size`, `radius`, `cornerRadius` |
| `FalloffCurve`, `FalloffOverrides` | **Gap** — custom curves and per-output overrides |
| `WeightChannels`, `ChannelName`, `BlendMode` | `outputs`, row `channel` and `blend` |
| `SourceMode`, `VertexColorIndex`, `SourceWeightChannelName` | Row `source` picks a color component or named weight |
| `bApplyHeightMinMaxBlend`, `HeightMinMaxBlendDistance` | **Gap** — per-channel height coupling |
| `bDrawLocalBounds`, `bDrawProjectionRectangle` | **Gap** — separate overlay toggles |

## ProjectSculptLayers · `brush`

| Unreal property | Kaiju setting or gap |
| --- | --- |
| `EditExtents`, `EditVolumeExtents` | **Partial** — `size`, `radius` limit the local edit |
| `ProjectMethod`, `MaxClosestPointDistance` | `mode` (`axis`, `closest`, `normal`), `closestLimit` |
| `VerticalExtentUp`, `VerticalExtentDown` | `reachUp`, `reachDown` |
| `LayerWeights`, `bDiscardUnsculpted`, `bSculptAbsolutePositions` | **Gap** — nested sculpt stack and its filters |
| `AttributeWeightChannels`, `ChannelName`, `Method`, `BlendWeight` | **Partial** — snapshot `outputs` with row `channel`, `blend`, `opacity` |
| `bScaleSculptLayers`, `bClampRange`, `bInternalChannel` | **Gap** — layer scaling, optional clamping and private channels |
| `bUseBoundaryFalloff`, `BoundaryFalloffDistanceFactor` | **Gap** — topology-based fade |
| `bDrawAffectedBox`, `bDrawSculptSourceBounds`, `bDrawDebugMesh` | **Gap** — independent debug overlays |

## TexturePatch · `texture`

| Unreal property | Kaiju setting or gap |
| --- | --- |
| `UnscaledPatchCoverage`, `VerticalPatchExtentUp`, `VerticalPatchExtentDown` | `size`, `reachUp`, `reachDown` |
| `HeightChannel`, `WeightChannels`, `WeightChannelName` | **Partial** — one shared `raster`, `channel`, `writeSurface`, `outputs` with row `channel` |
| `TextureAsset`, `TextureChannelIndex` | `raster`, `textureComponent`, row `source` |
| `AlphaMode`, `SelfMaskTolerance` | **Partial** — `alphaCoverage` uses embedded alpha, `selfMask` uses distance from `value` |
| `AlphaTextureAsset`, `AlphaChannelIndex` | **Gap** — independent alpha image or component |
| `BlendMode`, `SoftnessParameter` | **Partial** — `mode`, `blendSoftness` for height, row `blend` for weights |
| `FalloffMode`, `FalloffDistance`, `CornerRadius` | **Partial** — shared `brush.profile`, `falloff`, `cornerRadius` |
| `FalloffCurve`, `bUseValueCurve`, `ValueCurve`, `ValueCurveOffset`, `ValueCurveScale` | **Gap** — editable curve remapping |
| `EncodingScale`, `ZeroInEncoding` | **Partial** — `strength` and `value` for height, row `scale` and `bias` for weights |
| `HeightScaleWeightChannel` | **Partial** — `mask` affects all writes |
| `bApplyHeightMinMaxBlend`, `HeightMinMaxBlendDistance`, `bApplyComponentZScale` | **Gap** — per-weight height coupling and inherited scale |
| `TessellationMode`, `TessellationError`, `MinimumEdgeLength`, `MaximumEdgeLength` | **Partial** — `iterations`, `detailError`, `frequency`, `maxEdge` for adaptive subdivision |
| `TessellationErrorMode`, `bTessellationMeshRegularization`, `TessellationFeatureSensitivity`, `DetailAdjustmentChannelName` | **Gap** — relative error, mesh regularization, feature sensitivity and separate density channel |
| `bDrawPatchRectangle`, `bDrawAffectedBox` | **Gap** — dedicated footprint and bounds toggles |

## Spline · `spline`

| Unreal property | Kaiju setting or gap |
| --- | --- |
| `SplinePtr`, `TemplateSplineComponentName` | **Partial** — `points` or `pathLabel` linking an earlier Draw Spline |
| `WriteMode`, `WeightChannels` | **Partial** — `channel`, `writeSurface`, `outputs`. Carving always writes geometry |
| `WeightChannelName`, `Value`, `BlendMode` | Row `channel`, `source` set to `constant`, `value`, `blend` |
| `BlendMode` | `heightBlend` for geometry |
| `FalloffDistance`, `PlateauDistance` | **Partial** — `radius` covers the plateau and fade, `falloff` sets the fade fraction |
| `bUseSplineScaleForFalloff`, `bUseSplineScaleForPlateau`, `bExpandBoundsBySplineScale`, `FalloffBoundsMultiplier` | **Gap** — per-knot scaling and independent bounds growth |
| `bMeshClosedInterior`, `SplinePolygonErrorTolerance` | **Partial** — closed `mode`, `rimOnly`, `segments` for curve sampling |
| `MaxZDistance`, `MaxProjectionHeightExtent` | **Partial** — `reachUp`, `reachDown` from path elevation |
| `bUseNearestSplineFrameForDisplacement`, `bNearestFrameFastApproximation` | **Gap** — tilted frame displacement |
| `bUseEdgeFalloffCurve`, `EdgeFalloffCurve`, `bSplineIsLeftOfFalloffCurve` | **Gap** — oriented custom curve |
| `InteriorSmoothMode`, `MeshedInteriorNumTriTarget` | **Gap** — separate triangulated interior |
| `bDrawProjectionPlane`, `bDrawLocalBounds`, `bDrawProjectedSpline`, `bShowDebugSurface` | **Gap** — modifier projection overlays |
| `bDrawSplineFrames`, `NumSplineFrames`, `FrameScale` | **Partial** — Draw Spline frame preview only |

## Lattice · `lattice`

| Unreal property | Kaiju setting or gap |
| --- | --- |
| `Extents`, `LatticeResolution` | `size`, `cageX`, `cageY`, `cageZ` (2–32 per axis) |
| `InterpolationType` | `mode` (`linear`, `cubic`) |
| `bDrawLocalBounds`, `bDrawLatticePoints` | **Partial** — cage and points shown together while editing |

## Noise · `noise`

| Unreal property | Kaiju setting or gap |
| --- | --- |
| `UnscaledCoverage`, `ParametrizationType` | `size`, `worldNoise` |
| `NoiseTranslate`, `NoiseFrequency`, `NoiseRotation` | `delta`, `frequency`, `frequencyZ`, `rotation` |
| `DisplacementType`, `FBMMode` | **Partial** — `mode` (`fbm`, `ridged`, `billow`, `sine`) uses Kaiju noise kernels |
| `Intensity`, `Falloff` | `strength`, `falloff` |
| `FBMOctaves`, `FBMLacunarity`, `FBMGain`, `FBMSmoothness`, `FBMGamma` | `iterations`, `lacunarity`, `persistence`, `noiseSmooth`, `noiseGamma` |
| `bWriteToWeightChannel`, `WeightChannelName` | `channel`, `writeSurface` |
| `bDrawPatchRectangle`, `bDrawAffectedBox` | **Gap** — dedicated footprint and bounds toggles |

## Patch · `patch`

| Unreal property | Kaiju setting or gap |
| --- | --- |
| `Radius`, `Falloff` | `radius`, `falloff` |
| `MaxZDistance` | `reachUp`, `reachDown` |
| `bWriteToWeightChannel`, `WeightChannelName` | `channel`, `writeSurface` |

## Boolean · `boolean`

| Unreal property | Kaiju setting or gap |
| --- | --- |
| `BooleanOp` | `mode` (`add`, `subtract`, `trim`) |
| `ToolMeshEmbedding` | **Partial** — `embedding` for disjoint bounds |
| `WeightChannels`, `ChannelName`, `SourceMode`, `VertexColorIndex`, `SourceWeightChannelName`, `WriteValue` | `outputs` on caps with row `channel`, `source` and `value` |
| `PreOpSimplifierStrength`, `bSimplifierConstrainBoundary`, `bSimplifierConstrainSeams`, `bSimplifyAlongNewEdges` | **Gap** — automatic simplification |
| `TargetWindingThreshold`, `ToolWindingThreshold` | **Gap** — winding tests |
| `bWeldSharedEdges` | **Partial** — `splitCaps` disables welding at cap seams |
| `ExpandSectionInclusionBounds` | **Gap** — separate section expansion |
| `ExpandOperatorBounds` | `operatorPadding` |
| `bDrawLocalBounds`, `bDrawWorldBounds`, `bDrawWireMesh` | `cutterLocalBounds`, `cutterWorldBounds`, inverse `hideCutterWire` |
| `DrawSolidMesh` | `cutterSolid` (`never`, `muted`, `always`) |

## Remesh · `remesh`

Spline Remesh shares the refinement and simplification settings. The first two rows apply only to Remesh.

| Unreal property | Kaiju setting or gap |
| --- | --- |
| `UnscaledCoverage`, `bWorldBounds` | **Partial** — `size` and `rotation` for a box, `radius` for a sphere, zero extents for full coverage |
| `bDrawAffectedBox` | **Gap** — dedicated bounds toggle |
| `CurrentOperation`, `BoundaryMode` | `mode`, `boundary` (`fixed`, `split`, `free`) |
| `TargetEdgeLength`, `RemeshIterations` | `frequency`, `iterations` (up to eight passes) |
| `SmoothingStrength`, `SmoothingType` | `strength`, `smoothing` (`tangent`, `uniform`, `inverseLength`) |
| `bPreserveNormalSeams` | **Partial** — automatic protection of split seams |
| `SharpEdgeAngleThreshold`, `bProjectToInputMesh` | `sharpAngle`, `projectBack` |
| `bDisallowUnsafeBoundaryEdits`, `bDisallowSafeEditsOutsideCoverage` | **Gap** — independent safety switches |
| `TessellationMethod`, `bUseTargetEdgeLength`, `TessellationTargetEdgeLength` | **Partial** — edge subdivision with optional `frequency` threshold |
| `TessellationLevel`, `MaxTessellationLevel` | **Partial** — one `iterations` budget |
| `bVertexSmoothing`, `TessellateSmoothingStrength` | **Partial** — `smooth` mode and `strength` |
| `PostProcessingIterations`, `bResampleUVs`, `bEdgeFlips` | **Gap** — independent postprocessing, UV resampling and edge flipping |
| `bUseDensityWeightChannel`, `DensityWeightChannelName`, `RelativeDensity` | `mask`, `densityScale` |
| `bUseWeightThreshold`, `MinWeightThreshold` | `weightThreshold` |
| `SimplifyCoreParams`, `EdgeLength` | **Partial** — `simplify` mode collapses short edges using `frequency` |
| `ErrorTolerance`, `MinTrianglesFraction`, `MaxTrianglesFraction`, `ScaleCorrection`, `MeshRegularization` | **Gap** — error, reduction and regularization targets |
| `NormalAttributeWeight`, `TangentAttributeWeight`, `ColorAttributeWeight`, `TexCoordAttributeWeight`, `WeightLayerWeight` | **Gap** — per-attribute simplification costs |

## SplineRemesh · `splineRemesh`

| Unreal property | Kaiju setting or gap |
| --- | --- |
| `SplineRef`, `SplineRadius` | `points` or `pathLabel`, `radius` |
| `bCreateVolumeFromClosedSpline` | **Partial** — `pathShape`, `rimOnly`, `reachUp`, `reachDown` bound the XZ footprint vertically |
| `ROIVolumePolygonErrorTolerance`, `ROIVolumeTargetResolution` | **Gap** — swept volume controls |
| `bDrawSplineRadius`, `SplineRadiusSamples`, `bDrawSurface` | **Gap** — independent radius and volume overlays |
