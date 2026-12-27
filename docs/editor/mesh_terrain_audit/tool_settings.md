# Mesh Terrain tool settings

UE 5.9 identifiers from `MeshPartition/Source` and the shared `MeshModelingToolset` and `MeshModelingToolsetExp` property sets. The first two tables cover the 67 editable declarations in the MeshPartition tool headers, `MeshPartitionCommonProperties.h` and `HeightBrushes.h`. `MeshPartitionConvertTool.h`, `MeshPartitionSplitTool.h` and `MeshPartitionStitchTool.h` declare no editable properties of their own.

Kaiju names are operation fields unless prefixed with `brush.`, `selection.` or `diagnostics.`. The last two prefixes refer to `terrain.set_view`. Read each row left to right in order. **≈** marks a partial match. **—** marks a gap. An exclamation mark inverts a switch. These are control mappings, without a claim of identical output.

## MeshPartition · Create and Edit

| UE property set | UE properties | Kaiju |
|---|---|---|
| `UCreateProperties` | `ExistingMegaMesh`, `NewMegaMeshDefinition` | —, — |
| `USplitProperties` | `SectionLayout` | ≈ `sectionsX` + `sectionsY` + `sectionsZ` |
| `UPlacementProperties` | `TargetSurface`, `Rotation`, `bAlignToNormal` | `placement`, `rotation`, `alignNormal` |
| `UPlacementProperties` | `bShowGizmo`, `bSnapToExistingMegaMesh` | ≈ `selection.gizmo`, `snapBoundary` |
| `UPlacementProperties` | `AlignmentThreshold`, `DistanceThreshold`, `bDrawSnapTargets`, `CornerThresholdDegrees` | ≈ `snapAngle`, `snapDistance`, `showSnapTargets`, `cornerAngle` |
| `UCreateRectangleToolProperties`, `UHeightmapImportPropertySet` | `MeshSize`, `MeshResolution` | `size`, `segmentsX` + `segmentsZ` |
| `UCreateRectangleToolProperties`, `UHeightmapImportPropertySet` | `SectionsGeneration`, `MaxTrianglesPerSection`, `bSaveAndUnload` | ≈ `sectionsX` + `sectionsZ` + `maxTriangles`, `maxTriangles`, — |
| `UCreateRectangleToolProperties` | `SectionLayout`, `SectionsResolution` | `sectionsX` + `sectionsZ`, `sectionQuads` + `segmentsX` + `segmentsZ` |
| `UHeightmapImportPropertySet` | `HeightmapFile`, `SectionsResolution` | ≈ `raster`, ≈ `sectionsX` + `sectionsZ` |
| `ULocationVolumesProperties`, `UHeightmapImportPropertySet` | `bCreateLocationVolumes`, `LocationVolumesResolution` | —, — |
| `UExpandToolProperties` | `CornerThresholdDegrees`, `MinSpanSize`, `ExpandType`, `NumSteps`, `StepSize` | `cornerAngle`, `minSpan`, `mode`, `iterations`, `stepSize` |
| `UExpandToolProperties` | `ExtrudeDirection`, `bAdjustToExtrudeEvenly`, `bUseUnselectedForFrames` | ≈ `mode` + `delta`, `evenSteps`, `neighborFrames` |
| `UExpandToolProperties` | `bShouldMirrorCorners`, `bRenderNewSections` | ≈ `mirrorCorners`, — |
| `UMergeToolProperties` | `bWeldEdges` | `mode`=`weld` / `pairWeld` |
| `UMeshPartitionResectionToolProperties` | `bWeldEdges`, `SectionLayout` | `weldEdges`, `sectionsX` + `sectionsY` + `sectionsZ` |
| `UPlaceModifierToolProperties` | `ModifierType` | ≈ `tool` |

## MeshPartition · Sculpt and Paint

| UE property set | UE properties | Kaiju |
|---|---|---|
| `UHeightSculptToolProperties` | `bRequireConnectivity`, `bInitializeReferenceTransformFromTarget` | `brush.connected`, — |
| `UHeightSculptToolProperties` | `ReferenceSurface` | ≈ `normal` + `brush.planeOrigin` / `brush.sphereCenter` |
| `UHeightSculptToolSettingsProperties` | `bAllowEditorGizmo` | ≈ `brush.showReference` + `selection.gizmo` |
| `UMeshHeightSculptBrushOpProps` | `Strength`, `Falloff` | `strength`, `falloff` |
| `UMeshHeightSculptFlattenBrushOpProps` | `bFlattenToTarget`, `WhichSide`, `ZGridSnap`, `SphereRadius` | !`brush.strokeStart`, `brush.side`, `brush.snap`, `value` |
| `UMeshHeightSculptSlopeErodeBrushOpProps` | `Strength`, `Falloff`, `SlopeThreshold`, `Iterations` | `strength`, `falloff`, `brush.slope`, `iterations` |
| `UMeshHeightSculptSlopeErodeBrushOpProps` | `ErodeStrength`, `SmoothingBlend` | ≈ `brush.erosionBias`, `brush.smoothingBlend` |
| `UHeightSmoothBrushOpProps` | `Strength`, `Falloff`, `Iterations` | `strength`, `falloff`, `iterations` |
| `USecondaryHeightSmoothBrushOpProps` | `Strength`, `Falloff`, `Iterations` | `brush.shiftStrength`, `brush.shiftFalloff`, `brush.shiftIterations` |
| `UAttributePaintToolAddChannelProperties` | `WeightChannelName` | `channel` |

## Shared Sculpt

| UE property set | UE properties | Kaiju |
|---|---|---|
| `FBrushToolRadius` | `SizeType`, `AdaptiveSize`, `WorldRadius` | ≈ `brush.adaptiveSize`, `brush.adaptiveSize`, `radius` |
| `FBrushToolRadius` | `bToolSupportsPressureSensitivity`, `bEnablePressureSensitivity` | —, `brush.sizePressure` |
| `USculptBrushProperties` | `StrokeType`, `BrushSize`, `BrushFalloffAmount`, `Depth` | `brush.stroke`, `radius` / `brush.adaptiveSize`, `falloff`, ≈ `brush.depth` |
| `USculptBrushProperties` | `bHitBackFaces`, `FlowRate`, `RayDensity`, `Spacing`, `Lazyness` | `brush.hitBackfaces`, `brush.flow`, `brush.rayDensity`, `brush.spacing`, `brush.lazy` |
| `UVertexBrushSculptProperties` | `PrimaryBrushID`, `PrimaryFalloffType`, `BrushFilter` | `tool`, `brush.profile`, ≈ `brush.filter` |
| `UVertexBrushSculptProperties` | `bFreezeTarget`, `bLockBoundaries`, `StampOpacity` | ≈ `brush.freezeTarget`, `brush.lockBoundaries`, `brush.stampOpacity` |
| `UVertexBrushAlphaProperties` | `Alpha`, `RotationAngle`, `bRandomize`, `RandomRange` | `raster`, `brush.alphaAngle`, ≈ `brush.alphaRandom`, `brush.alphaRandom` |
| `UMeshSymmetryProperties` | `bEnableSymmetry` | — |
| `UMeshSculptBrushOpProps` | `bIsStrengthPressureEnabled` | `brush.strengthPressure` |
| `UStandardSculptBrushOpProps`, `UMoveBrushOpProps`, `UPinchBrushOpProps`, `USmoothBrushOpProps`, `UFlattenBrushOpProps`, `UEraseSculptLayerBrushOpProps` | `Strength`, `Falloff` | `strength`, `falloff` |
| `UMoveBrushOpProps` | `AxisFilters` | `brush.moveAxis` |
| `UPinchBrushOpProps` | `Depth`, `bPerpDamping` | `brush.depth`, `brush.perpDamping` |
| `USmoothBrushOpProps` | `Iterations`, `bPreserveUVFlow`, `bFavorPolyGroupEdges` | `iterations`, `brush.preserveUV`, ≈ `brush.favorSections` |
| `USecondarySmoothBrushOpProps` | `Strength`, `Falloff`, `Iterations` | `brush.shiftStrength`, `brush.shiftFalloff`, `brush.shiftIterations` |
| `USecondarySmoothBrushOpProps` | `bPreserveUVFlow`, `bFavorPolyGroupEdges` | `brush.shiftUV`, ≈ `brush.shiftSections` |
| `UFlattenBrushOpProps` | `WhichSide` | `brush.side` |
| `UWorkPlaneProperties` | `bShowGizmo`, `bShowPlane`, `Position`, `Rotation` | ≈ `selection.gizmo`, ≈ `brush.showReference`, ≈ `brush.planeOrigin`, ≈ `normal` |
| `UScaleKelvinletBrushOpProps`, `UTwistKelvinletBrushOpProps` | `Strength`, `Falloff` | ≈ `strength`, ≈ `falloff` |
| `UPullKelvinletBrushOpProps`, `USharpPullKelvinletBrushOpProps` | `Falloff` | ≈ `falloff` |
| `UKelvinBrushProperties` | `FallOffDistance`, `Stiffness`, `Incompressiblity`, `BrushSteps` | —, —, —, — |
| `USculptMaxBrushProperties` | `MaxHeight`, `bFreezeCurrentHeight` | ≈ `value`, — |
| `UViewAlignedSculptBrushOpProps`, `UInflateBrushOpProps`, `USculptMaxBrushOpProps`, `USmoothFillBrushOpProps`, `UEraseBrushOpProps` | `Strength`, `Falloff` | `strength`, `falloff` |
| `USculptMaxBrushOpProps` | `MaxHeight`, `bUseFixedHeight`, `FixedHeight` | ≈ `value`, —, ≈ `value` |
| `USmoothFillBrushOpProps` | `bPreserveUVFlow` | `brush.preserveUV` |
| `UPlaneBrushOpProps`, `UViewAlignedPlaneBrushOpProps`, `UFixedPlaneBrushOpProps` | `Strength`, `Falloff`, `WhichSide` | `strength`, `falloff`, `brush.side` |
| `UPlaneBrushOpProps`, `UViewAlignedPlaneBrushOpProps` | `Depth` | ≈ `value` |

## Shared Paint

| UE property set | UE properties | Kaiju |
|---|---|---|
| `UMeshAttributePaintBrushOperationProperties` | `bIsolateGeometrySelection`, `BrushAction`, `BrushValue` | `brush.isolate`, `mode`, `value` |
| `UMeshAttributePaintToolVisualizationProperties` | `MaterialMode`, `bFlatShading` | `brush.paintView`, `brush.flatShading` |
| `UMeshAttributePaintToolProperties` | `Attribute` | `channel` |
| `UVertexPaintBasicProperties` | `SubToolType`, `Strength`, `PaintColor`, `bIsPaintPressureEnabled` | `mode`, `strength`, `color`, `brush.strengthPressure` |
| `UVertexPaintBasicProperties` | `BlendMode`, `SecondaryActionType`, `EraseColor`, `bIsErasePressureEnabled` | `brush.colorBlend`, `brush.secondary`, `brush.eraseColor`, `brush.erasePressure` |
| `UVertexPaintBasicProperties` | `SmoothStrength`, `ChannelFilter`, `bHardEdges` | `brush.shiftStrength`, `brush.channels`, `brush.hardEdges` |
| `UVertexPaintBrushFilterProperties` | `BrushAreaMode`, `AngleThreshold`, `bUVSeams`, `bNormalSeams` | ≈ `brush.connected`, `brush.faceAngle`, `brush.stopUV`, `brush.stopNormals` |
| `UVertexPaintBrushFilterProperties` | `VisibilityFilter`, `bIsolateGeometrySelection`, `MaterialMode`, `bShowHitColor` | `brush.visibility`, `brush.isolate`, `brush.paintView`, `brush.showHitColor` |
| `UMeshVertexPaintToolUtilityActions` | `Operation`, `SourceChannel`, `SourceValue`, `WeightMap` | `mode`, `brush.sourceComponent`, `value`, `channel` |
| `UMeshVertexPaintToolUtilityActions` | `TargetChannels`, `TargetChannel`, `bCopyToHiRes`, `CopyToLODName` | `brush.channels`, `brush.targetComponent`, —, — |
| `UVertexColorBaseBrushOpProps` | `Strength`, `Falloff`, `BlendMode`, `bApplyFalloff` | `strength`, `falloff`, `brush.colorBlend`, ≈ `falloff` |
| `UGroupEraseBrushOpProps` | `Group`, `bOnlyEraseCurrent` | —, — |
| `UGroupPaintBrushOpProps` | `Group`, `bOnlyPaintUngrouped` | —, — |
| `UVertexColorPaintBrushOpProps` | `Color` | `color` |
| `UAttributeEditorUVActions` | `UVLayer` | ≈ `channel` |
| `UAttributeEditorNewAttributeActions` | `NewName` | `channel` |
| `UAttributeEditorModifyAttributeActions` | `Attribute`, `DestinationName` | `channel`, `brush.name` |
| `UAttributeEditorCopyAttributeActions` | `FromAttribute`, `ToAttribute` | `channel`, `brush.name` |

## Shared Create and Edit

| UE property set | UE properties | Kaiju |
|---|---|---|
| `UDrawSplineToolProperties` | `bLoop`, `DrawMode`, `MinPointSpacing` | `mode`=`closed` / `closedCurve`, `drawMode`, `pathSpacing` |
| `UDrawSplineToolProperties` | `ClickOffset`, `OffsetMethod`, `OffsetDirection` | `value`, `offsetAlong`, `delta` |
| `UDrawSplineToolProperties` | `FrameVisualizationWidth`, `UpVectorMode` | `frameWidth`, `frameUp` |
| `UDrawSplineToolProperties` | `bHitWorld`, `bHitCustomPlane`, `bHitGroundPlanes` | ≈ `pathTarget`=`terrain`, ≈ `pathTarget`=`plane`, ≈ `pathTarget`=`ground` |
| `UDrawSplineToolProperties` | `bFitToSurface`, `MaxNewPoints`, `DistanceThreshold` | ≈ `fitSurface`, `maxFitPoints`, `fitTolerance` |
| `UDrawSplineToolProperties` | `OutputMode`, `TargetActor`, `BlueprintToCreate`, `ExistingSplineIndexToReplace` | —, —, —, — |
| `UDrawSplineToolProperties` | `bPreviewUsingActorCopy`, `bRerunConstructionScriptOnDrag` | —, — |
| `UPatternToolSettings` | `Seed`, `bProjectElementsDown`, `ProjectionOffset`, `bHideSources` | `seed`, `patternProject`, `patternOffset`, `patternHide` |
| `UPatternToolSettings` | `bUseRelativeTransforms`, `bRandomlyPickElements`, `Shape`, `SingleAxis`, `SinglePlane` | `patternRelative`, `patternElements`=`random`, `mode`, `patternAxis`, `patternPlane` |
| `UPatternTool_BoundingBoxSettings` | `bIgnoreTransforms`, `Adjustment`, `bVisualize` | `patternIgnoreTransform`, `patternPadding`, `patternShowBounds` |
| `UPatternTool_LinearSettings`, `UPatternTool_RadialSettings` | `SpacingMode`, `Count`, `StepSize` | `patternSpacing`, `iterations`, `patternStep` |
| `UPatternTool_LinearSettings` | `Extent`, `bCentered` | `patternExtent`, `patternCentered` |
| `UPatternTool_GridSettings` | `SpacingX`, `CountX`, `StepSizeX`, `ExtentX`, `bCenteredX` | `patternSpacing`, `iterations`, `patternStep`, `patternExtent`, `patternCentered` |
| `UPatternTool_GridSettings` | `SpacingY`, `CountY`, `StepSizeY`, `ExtentY`, `bCenteredY` | `patternRowSpacing`, `patternRows`, `patternRowStep`, `patternRowExtent`, `patternRowsCentered` |
| `UPatternTool_RadialSettings` | `Radius`, `StartAngle`, `EndAngle`, `AngleShift`, `bOriented` | `patternRadius`, `patternStart`, `patternEnd`, `patternShift`, `patternOriented` |
| `UPatternTool_RotationSettings` | `bInterpolate`, `bJitter`, `StartRotation`, `EndRotation`, `Jitter` | `patternRotate`, ≈ `patternJitterRotation`, `rotation`, `patternEndRotation`, `patternJitterRotation` |
| `UPatternTool_TranslationSettings` | `bInterpolate`, `bJitter`, `StartTranslation`, `EndTranslation`, `Jitter` | `patternMove`, ≈ `patternJitterDelta`, `delta`, `patternEndDelta`, `patternJitterDelta` |
| `UPatternTool_ScaleSettings` | `bProportional`, `bInterpolate`, `bJitter` | `patternUniform`, `patternResize`, ≈ `patternJitterScale` |
| `UPatternTool_ScaleSettings` | `StartScale`, `EndScale`, `Jitter` | `scale`, `patternEndScale`, `patternJitterScale` |
| `UPatternTool_OutputSettings` | `bSeparateActors`, `bConvertToDynamic`, `bCreateISMCs` | —, —, — |
| `UCombineMeshesToolProperties` | `OutputWriteTo`, `OutputNewName` | —, — |
| `UBakeTransformToolProperties` | `bApplyToAllLODs`, `bBakeRotation`, `BakeScale`, `bRecenterPivot` | —, !`skipRotation`, `mode`, `recenterPivot` |
| `UEditPivotToolProperties` | `bApplyToAllLODs`, `bSnapDragPosition`, `bSnapDragRotation`, `RotationMode` | —, ≈ `center`, —, — |
| `UEditPivotToolActionPropertySet` | `bUseWorldBox` | — |
| `UMeshInspectorProperties` | `bWireframe`, `bBoundaryEdges`, `bBowtieVertices`, `bPolygonBorders` | `diagnostics.wireframe`, `diagnostics.boundaryEdges`, `diagnostics.bowtieVertices`, `diagnostics.polygonBorders` |
| `UMeshInspectorProperties` | `bUVSeams`, `bUVBowties`, `bMissingUVs` | `diagnostics.uvSeams`, `diagnostics.uvBowties`, `diagnostics.missingUVs` |
| `UMeshInspectorProperties` | `bNormalSeams`, `bTangentSeams`, `bNormalVectors`, `bTangentVectors` | `diagnostics.normalSeams`, `diagnostics.tangentSeams`, `diagnostics.normalVectors`, `diagnostics.tangentVectors` |
| `UMeshInspectorProperties` | `bDrawHiddenEdgesAndSeams`, `NormalLength`, `TangentLength`, `ShowIndices` | `diagnostics.drawHidden`, `diagnostics.normalLength`, `diagnostics.tangentLength`, `diagnostics.indices` |
| `UMeshInspectorMaterialProperties` | `MaterialMode`, `CheckerDensity`, `OverrideMaterial`, `UVChannel` | `diagnostics.material`, `diagnostics.checkerDensity`, `diagnostics.override`, `diagnostics.uvSet` |
| `UMeshInspectorMaterialProperties` | `bFlatShading`, `Color`, `Opacity`, `TransparentMaterialColor`, `bTwoSided` | `diagnostics.flatShading`, ≈ `diagnostics.tint`, `diagnostics.opacity`, ≈ `diagnostics.tint`, `diagnostics.twoSided` |
