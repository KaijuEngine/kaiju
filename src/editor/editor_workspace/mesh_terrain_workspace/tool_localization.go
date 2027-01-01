package mesh_terrain_workspace

import "kaijuengine.com/localization"

// Keep the model's English descriptors intact for scripting and file I/O.
// Only the workspace presentation receives localized tool metadata.
func terrainFieldHelp(m *localization.Messages, f field) string {
	switch f.ID {
	case "opLabel":
		return m.Label("editor.terrain.help.opLabel", f.Help)
	case "opMode":
		return m.Label("editor.terrain.help.opMode", f.Help)
	case "opInstanceMode":
		return m.Label("editor.terrain.help.opInstanceMode", f.Help)
	case "opDrawAffectedBox":
		return m.Label("editor.terrain.help.opDrawAffectedBox", f.Help)
	case "opDrawGlobalBounds":
		return m.Label("editor.terrain.help.opDrawGlobalBounds", f.Help)
	case "opSegmentsY":
		return m.Label("editor.terrain.help.opSegmentsY", f.Help)
	case "opShapePivot":
		return m.Label("editor.terrain.help.opShapePivot", f.Help)
	case "opShapeGroups":
		return m.Label("editor.terrain.help.opShapeGroups", f.Help)
	case "opShapeUVScale":
		return m.Label("editor.terrain.help.opShapeUVScale", f.Help)
	case "opShapeWorldUV":
		return m.Label("editor.terrain.help.opShapeWorldUV", f.Help)
	case "opShapeRadius":
		return m.Label("editor.terrain.help.opShapeRadius", f.Help)
	case "opShapeMinorRadius":
		return m.Label("editor.terrain.help.opShapeMinorRadius", f.Help)
	case "opShapeLength":
		return m.Label("editor.terrain.help.opShapeLength", f.Help)
	case "opShapeHeadLength":
		return m.Label("editor.terrain.help.opShapeHeadLength", f.Help)
	case "opShapeSlices":
		return m.Label("editor.terrain.help.opShapeSlices", f.Help)
	case "opShapeExpand":
		return m.Label("editor.terrain.help.opShapeExpand", f.Help)
	case "opShapeStep":
		return m.Label("editor.terrain.help.opShapeStep", f.Help)
	case "opShapeAngle":
		return m.Label("editor.terrain.help.opShapeAngle", f.Help)
	case "opPatternSpacing":
		return m.Label("editor.terrain.help.opPatternSpacing", f.Help)
	case "opPatternAxis":
		return m.Label("editor.terrain.help.opPatternAxis", f.Help)
	case "opPatternPlane":
		return m.Label("editor.terrain.help.opPatternPlane", f.Help)
	case "opPatternRows":
		return m.Label("editor.terrain.help.opPatternRows", f.Help)
	case "opPatternRowSpacing":
		return m.Label("editor.terrain.help.opPatternRowSpacing", f.Help)
	case "opPatternExtent":
		return m.Label("editor.terrain.help.opPatternExtent", f.Help)
	case "opPatternStep":
		return m.Label("editor.terrain.help.opPatternStep", f.Help)
	case "opPatternCentered":
		return m.Label("editor.terrain.help.opPatternCentered", f.Help)
	case "opPatternRowExtent":
		return m.Label("editor.terrain.help.opPatternRowExtent", f.Help)
	case "opPatternRowStep":
		return m.Label("editor.terrain.help.opPatternRowStep", f.Help)
	case "opPatternRowsCentered":
		return m.Label("editor.terrain.help.opPatternRowsCentered", f.Help)
	case "opPatternRadius":
		return m.Label("editor.terrain.help.opPatternRadius", f.Help)
	case "opPatternStart":
		return m.Label("editor.terrain.help.opPatternStart", f.Help)
	case "opPatternEnd":
		return m.Label("editor.terrain.help.opPatternEnd", f.Help)
	case "opPatternShift":
		return m.Label("editor.terrain.help.opPatternShift", f.Help)
	case "opPatternOriented":
		return m.Label("editor.terrain.help.opPatternOriented", f.Help)
	case "opPatternPadding":
		return m.Label("editor.terrain.help.opPatternPadding", f.Help)
	case "opPatternIgnoreTransform":
		return m.Label("editor.terrain.help.opPatternIgnoreTransform", f.Help)
	case "opPatternShowBounds":
		return m.Label("editor.terrain.help.opPatternShowBounds", f.Help)
	case "opPatternProject":
		return m.Label("editor.terrain.help.opPatternProject", f.Help)
	case "opPatternOffset":
		return m.Label("editor.terrain.help.opPatternOffset", f.Help)
	case "opPatternHide":
		return m.Label("editor.terrain.help.opPatternHide", f.Help)
	case "opPatternElements":
		return m.Label("editor.terrain.help.opPatternElements", f.Help)
	case "opPatternRelative":
		return m.Label("editor.terrain.help.opPatternRelative", f.Help)
	case "opPatternOutput":
		return m.Label("editor.terrain.help.opPatternOutput", f.Help)
	case "opPatternRotate":
		return m.Label("editor.terrain.help.opPatternRotate", f.Help)
	case "opPatternEndRotation":
		return m.Label("editor.terrain.help.opPatternEndRotation", f.Help)
	case "opPatternMove":
		return m.Label("editor.terrain.help.opPatternMove", f.Help)
	case "opPatternEndDelta":
		return m.Label("editor.terrain.help.opPatternEndDelta", f.Help)
	case "opPatternResize":
		return m.Label("editor.terrain.help.opPatternResize", f.Help)
	case "opPatternEndScale":
		return m.Label("editor.terrain.help.opPatternEndScale", f.Help)
	case "opPatternUniform":
		return m.Label("editor.terrain.help.opPatternUniform", f.Help)
	case "opPatternJitterRotation":
		return m.Label("editor.terrain.help.opPatternJitterRotation", f.Help)
	case "opPatternJitterDelta":
		return m.Label("editor.terrain.help.opPatternJitterDelta", f.Help)
	case "opPatternJitterScale":
		return m.Label("editor.terrain.help.opPatternJitterScale", f.Help)
	case "opCutter":
		return m.Label("editor.terrain.help.opCutter", f.Help)
	case "opPlacement":
		return m.Label("editor.terrain.help.opPlacement", f.Help)
	case "opAlignNormal":
		return m.Label("editor.terrain.help.opAlignNormal", f.Help)
	case "opSnapBoundary":
		return m.Label("editor.terrain.help.opSnapBoundary", f.Help)
	case "opShowSnapTargets":
		return m.Label("editor.terrain.help.opShowSnapTargets", f.Help)
	case "opSnapDistance":
		return m.Label("editor.terrain.help.opSnapDistance", f.Help)
	case "opSpanTarget":
		return m.Label("editor.terrain.help.opSpanTarget", f.Help)
	case "opSnapAngle":
		return m.Label("editor.terrain.help.opSnapAngle", f.Help)
	case "opSectionQuads":
		return m.Label("editor.terrain.help.opSectionQuads", f.Help)
	case "opCornerAngle":
		return m.Label("editor.terrain.help.opCornerAngle", f.Help)
	case "opMinSpan":
		return m.Label("editor.terrain.help.opMinSpan", f.Help)
	case "opStepSize":
		return m.Label("editor.terrain.help.opStepSize", f.Help)
	case "opEvenSteps":
		return m.Label("editor.terrain.help.opEvenSteps", f.Help)
	case "opNeighborFrames":
		return m.Label("editor.terrain.help.opNeighborFrames", f.Help)
	case "opMirrorCorners":
		return m.Label("editor.terrain.help.opMirrorCorners", f.Help)
	case "opWeldEdges":
		return m.Label("editor.terrain.help.opWeldEdges", f.Help)
	case "opSkipRotation":
		return m.Label("editor.terrain.help.opSkipRotation", f.Help)
	case "opRecenterPivot":
		return m.Label("editor.terrain.help.opRecenterPivot", f.Help)
	case "opPathLabel":
		return m.Label("editor.terrain.help.opPathLabel", f.Help)
	case "opWaterMaterial":
		return m.Label("editor.terrain.help.opWaterMaterial", f.Help)
	case "opWaterWidth":
		return m.Label("editor.terrain.help.opWaterWidth", f.Help)
	case "opWaterDepth":
		return m.Label("editor.terrain.help.opWaterDepth", f.Help)
	case "opWaterSpeed":
		return m.Label("editor.terrain.help.opWaterSpeed", f.Help)
	case "opWaterBank":
		return m.Label("editor.terrain.help.opWaterBank", f.Help)
	case "opWaterAngle":
		return m.Label("editor.terrain.help.opWaterAngle", f.Help)
	case "opWaterEdge":
		return m.Label("editor.terrain.help.opWaterEdge", f.Help)
	case "opWaterShelf":
		return m.Label("editor.terrain.help.opWaterShelf", f.Help)
	case "opWaterRamp":
		return m.Label("editor.terrain.help.opWaterRamp", f.Help)
	case "opDrawMode":
		return m.Label("editor.terrain.help.opDrawMode", f.Help)
	case "opPathSpacing":
		return m.Label("editor.terrain.help.opPathSpacing", f.Help)
	case "opPathTarget":
		return m.Label("editor.terrain.help.opPathTarget", f.Help)
	case "opFitSurface":
		return m.Label("editor.terrain.help.opFitSurface", f.Help)
	case "opMaxFitPoints":
		return m.Label("editor.terrain.help.opMaxFitPoints", f.Help)
	case "opFitTolerance":
		return m.Label("editor.terrain.help.opFitTolerance", f.Help)
	case "opOffsetAlong":
		return m.Label("editor.terrain.help.opOffsetAlong", f.Help)
	case "opFrameWidth":
		return m.Label("editor.terrain.help.opFrameWidth", f.Help)
	case "opFrameUp":
		return m.Label("editor.terrain.help.opFrameUp", f.Help)
	case "opHeightBlend":
		return m.Label("editor.terrain.help.opHeightBlend", f.Help)
	case "opBlendSoftness":
		return m.Label("editor.terrain.help.opBlendSoftness", f.Help)
	case "opReachUp":
		return m.Label("editor.terrain.help.opReachUp", f.Help)
	case "opReachDown":
		return m.Label("editor.terrain.help.opReachDown", f.Help)
	case "opWriteSurface":
		return m.Label("editor.terrain.help.opWriteSurface", f.Help)
	case "opWeightBlend":
		return m.Label("editor.terrain.help.opWeightBlend", f.Help)
	case "opWeightSource":
		return m.Label("editor.terrain.help.opWeightSource", f.Help)
	case "opRelativeAxis":
		return m.Label("editor.terrain.help.opRelativeAxis", f.Help)
	case "opClosestLimit":
		return m.Label("editor.terrain.help.opClosestLimit", f.Help)
	case "opCornerRadius":
		return m.Label("editor.terrain.help.opCornerRadius", f.Help)
	case "opSelfMask":
		return m.Label("editor.terrain.help.opSelfMask", f.Help)
	case "opTextureComponent":
		return m.Label("editor.terrain.help.opTextureComponent", f.Help)
	case "opAlphaCoverage":
		return m.Label("editor.terrain.help.opAlphaCoverage", f.Help)
	case "opAlphaLabel":
		return m.Label("editor.terrain.help.opAlphaLabel", f.Help)
	case "opAlphaComponent":
		return m.Label("editor.terrain.help.opAlphaComponent", f.Help)
	case "opDetailError":
		return m.Label("editor.terrain.help.opDetailError", f.Help)
	case "opMaxEdge":
		return m.Label("editor.terrain.help.opMaxEdge", f.Help)
	case "opFrequencyZ":
		return m.Label("editor.terrain.help.opFrequencyZ", f.Help)
	case "opWorldNoise":
		return m.Label("editor.terrain.help.opWorldNoise", f.Help)
	case "opLacunarity":
		return m.Label("editor.terrain.help.opLacunarity", f.Help)
	case "opPersistence":
		return m.Label("editor.terrain.help.opPersistence", f.Help)
	case "opNoiseGamma":
		return m.Label("editor.terrain.help.opNoiseGamma", f.Help)
	case "opNoiseSmooth":
		return m.Label("editor.terrain.help.opNoiseSmooth", f.Help)
	case "opCageX":
		return m.Label("editor.terrain.help.opCageX", f.Help)
	case "opCageY":
		return m.Label("editor.terrain.help.opCageY", f.Help)
	case "opCageZ":
		return m.Label("editor.terrain.help.opCageZ", f.Help)
	case "opEmbedding":
		return m.Label("editor.terrain.help.opEmbedding", f.Help)
	case "opSplitCaps":
		return m.Label("editor.terrain.help.opSplitCaps", f.Help)
	case "opOperatorPadding":
		return m.Label("editor.terrain.help.opOperatorPadding", f.Help)
	case "opPreSimplify":
		return m.Label("editor.terrain.help.opPreSimplify", f.Help)
	case "opOuterValue":
		return m.Label("editor.terrain.help.opOuterValue", f.Help)
	case "opCosineWeight":
		return m.Label("editor.terrain.help.opCosineWeight", f.Help)
	case "opSculptLayer":
		return m.Label("editor.terrain.help.opSculptLayer", f.Help)
	case "opDiscardUntouched":
		return m.Label("editor.terrain.help.opDiscardUntouched", f.Help)
	case "opBoundaryFade":
		return m.Label("editor.terrain.help.opBoundaryFade", f.Help)
	case "opTargetWinding":
		return m.Label("editor.terrain.help.opTargetWinding", f.Help)
	case "opToolWinding":
		return m.Label("editor.terrain.help.opToolWinding", f.Help)
	case "opUseWinding":
		return m.Label("editor.terrain.help.opUseWinding", f.Help)
	case "opCutterLocalBounds":
		return m.Label("editor.terrain.help.opCutterLocalBounds", f.Help)
	case "opCutterWorldBounds":
		return m.Label("editor.terrain.help.opCutterWorldBounds", f.Help)
	case "opHideCutterWire":
		return m.Label("editor.terrain.help.opHideCutterWire", f.Help)
	case "opCutterSolid":
		return m.Label("editor.terrain.help.opCutterSolid", f.Help)
	case "opPathShape":
		return m.Label("editor.terrain.help.opPathShape", f.Help)
	case "opRimOnly":
		return m.Label("editor.terrain.help.opRimOnly", f.Help)
	case "opBoundary":
		return m.Label("editor.terrain.help.opBoundary", f.Help)
	case "opWeightThreshold":
		return m.Label("editor.terrain.help.opWeightThreshold", f.Help)
	case "opDensityScale":
		return m.Label("editor.terrain.help.opDensityScale", f.Help)
	case "opProjectBack":
		return m.Label("editor.terrain.help.opProjectBack", f.Help)
	case "opResampleUVs":
		return m.Label("editor.terrain.help.opResampleUVs", f.Help)
	case "opEdgeFlips":
		return m.Label("editor.terrain.help.opEdgeFlips", f.Help)
	case "opPostIterations":
		return m.Label("editor.terrain.help.opPostIterations", f.Help)
	case "opPostSmooth":
		return m.Label("editor.terrain.help.opPostSmooth", f.Help)
	case "opSmoothing":
		return m.Label("editor.terrain.help.opSmoothing", f.Help)
	case "opSharpAngle":
		return m.Label("editor.terrain.help.opSharpAngle", f.Help)
	case "opCenter":
		return m.Label("editor.terrain.help.opCenter", f.Help)
	case "opSize":
		return m.Label("editor.terrain.help.opSize", f.Help)
	case "opSegments":
		return m.Label("editor.terrain.help.opSegments", f.Help)
	case "opSegmentsX":
		return m.Label("editor.terrain.help.opSegmentsX", f.Help)
	case "opSegmentsZ":
		return m.Label("editor.terrain.help.opSegmentsZ", f.Help)
	case "opRadius":
		return m.Label("editor.terrain.help.opRadius", f.Help)
	case "opStrength":
		return m.Label("editor.terrain.help.opStrength", f.Help)
	case "opFalloff":
		return m.Label("editor.terrain.help.opFalloff", f.Help)
	case "brushProfile":
		return m.Label("editor.terrain.help.brushProfile", f.Help)
	case "brushStroke":
		return m.Label("editor.terrain.help.brushStroke", f.Help)
	case "brushSpacing":
		return m.Label("editor.terrain.help.brushSpacing", f.Help)
	case "brushRayDensity":
		return m.Label("editor.terrain.help.brushRayDensity", f.Help)
	case "brushFlow":
		return m.Label("editor.terrain.help.brushFlow", f.Help)
	case "brushLazy":
		return m.Label("editor.terrain.help.brushLazy", f.Help)
	case "brushAdaptiveSize":
		return m.Label("editor.terrain.help.brushAdaptiveSize", f.Help)
	case "brushHitBackfaces":
		return m.Label("editor.terrain.help.brushHitBackfaces", f.Help)
	case "brushStrengthPressure":
		return m.Label("editor.terrain.help.brushStrengthPressure", f.Help)
	case "brushSizePressure":
		return m.Label("editor.terrain.help.brushSizePressure", f.Help)
	case "brushStampOpacity":
		return m.Label("editor.terrain.help.brushStampOpacity", f.Help)
	case "brushFilter":
		return m.Label("editor.terrain.help.brushFilter", f.Help)
	case "brushLockBoundaries":
		return m.Label("editor.terrain.help.brushLockBoundaries", f.Help)
	case "brushAlphaAngle":
		return m.Label("editor.terrain.help.brushAlphaAngle", f.Help)
	case "brushAlphaRandom":
		return m.Label("editor.terrain.help.brushAlphaRandom", f.Help)
	case "brushShiftIterations":
		return m.Label("editor.terrain.help.brushShiftIterations", f.Help)
	case "brushShiftStrength":
		return m.Label("editor.terrain.help.brushShiftStrength", f.Help)
	case "brushShiftFalloff":
		return m.Label("editor.terrain.help.brushShiftFalloff", f.Help)
	case "brushShiftUV":
		return m.Label("editor.terrain.help.brushShiftUV", f.Help)
	case "brushShiftSections":
		return m.Label("editor.terrain.help.brushShiftSections", f.Help)
	case "brushMoveAxis":
		return m.Label("editor.terrain.help.brushMoveAxis", f.Help)
	case "brushDepth":
		return m.Label("editor.terrain.help.brushDepth", f.Help)
	case "brushPerpDamping":
		return m.Label("editor.terrain.help.brushPerpDamping", f.Help)
	case "brushPreserveUV":
		return m.Label("editor.terrain.help.brushPreserveUV", f.Help)
	case "brushFavorSections":
		return m.Label("editor.terrain.help.brushFavorSections", f.Help)
	case "brushFreezeTarget":
		return m.Label("editor.terrain.help.brushFreezeTarget", f.Help)
	case "brushColumn":
		return m.Label("editor.terrain.help.brushColumn", f.Help)
	case "brushStrokeStart":
		return m.Label("editor.terrain.help.brushStrokeStart", f.Help)
	case "brushShowReference":
		return m.Label("editor.terrain.help.brushShowReference", f.Help)
	case "opNormal":
		return m.Label("editor.terrain.help.opNormal", f.Help)
	case "opDelta":
		return m.Label("editor.terrain.help.opDelta", f.Help)
	case "opRotation":
		return m.Label("editor.terrain.help.opRotation", f.Help)
	case "opScale":
		return m.Label("editor.terrain.help.opScale", f.Help)
	case "opSection":
		return m.Label("editor.terrain.help.opSection", f.Help)
	case "opOtherSection":
		return m.Label("editor.terrain.help.opOtherSection", f.Help)
	case "opCutGrid":
		return m.Label("editor.terrain.help.opCutGrid", f.Help)
	case "opSectionsX":
		return m.Label("editor.terrain.help.opSectionsX", f.Help)
	case "opSectionsY":
		return m.Label("editor.terrain.help.opSectionsY", f.Help)
	case "opSectionsZ":
		return m.Label("editor.terrain.help.opSectionsZ", f.Help)
	case "opMaxTriangles":
		return m.Label("editor.terrain.help.opMaxTriangles", f.Help)
	case "opFrequency":
		return m.Label("editor.terrain.help.opFrequency", f.Help)
	case "opIterations":
		return m.Label("editor.terrain.help.opIterations", f.Help)
	case "opSeed":
		return m.Label("editor.terrain.help.opSeed", f.Help)
	case "opValue":
		return m.Label("editor.terrain.help.opValue", f.Help)
	case "opColor":
		return m.Label("editor.terrain.help.opColor", f.Help)
	case "brushChannels":
		return m.Label("editor.terrain.help.brushChannels", f.Help)
	case "brushColorBlend":
		return m.Label("editor.terrain.help.brushColorBlend", f.Help)
	case "brushSecondary":
		return m.Label("editor.terrain.help.brushSecondary", f.Help)
	case "brushEraseColor":
		return m.Label("editor.terrain.help.brushEraseColor", f.Help)
	case "brushErasePressure":
		return m.Label("editor.terrain.help.brushErasePressure", f.Help)
	case "brushSourceComponent":
		return m.Label("editor.terrain.help.brushSourceComponent", f.Help)
	case "brushTargetComponent":
		return m.Label("editor.terrain.help.brushTargetComponent", f.Help)
	case "brushHardEdges":
		return m.Label("editor.terrain.help.brushHardEdges", f.Help)
	case "brushFaceAngle":
		return m.Label("editor.terrain.help.brushFaceAngle", f.Help)
	case "brushStopUV":
		return m.Label("editor.terrain.help.brushStopUV", f.Help)
	case "brushStopNormals":
		return m.Label("editor.terrain.help.brushStopNormals", f.Help)
	case "brushVisibility":
		return m.Label("editor.terrain.help.brushVisibility", f.Help)
	case "brushEye":
		return m.Label("editor.terrain.help.brushEye", f.Help)
	case "brushPaintView":
		return m.Label("editor.terrain.help.brushPaintView", f.Help)
	case "brushIsolate":
		return m.Label("editor.terrain.help.brushIsolate", f.Help)
	case "brushFlatShading":
		return m.Label("editor.terrain.help.brushFlatShading", f.Help)
	case "brushShowHitColor":
		return m.Label("editor.terrain.help.brushShowHitColor", f.Help)
	case "brushGroupLayer":
		return m.Label("editor.terrain.help.brushGroupLayer", f.Help)
	case "brushSymmetry":
		return m.Label("editor.terrain.help.brushSymmetry", f.Help)
	case "brushAction":
		return m.Label("editor.terrain.help.brushAction", f.Help)
	case "opChannel":
		return m.Label("editor.terrain.help.opChannel", f.Help)
	case "brushName":
		return m.Label("editor.terrain.help.brushName", f.Help)
	case "opMask":
		return m.Label("editor.terrain.help.opMask", f.Help)
	case "brushInvertMask":
		return m.Label("editor.terrain.help.brushInvertMask", f.Help)
	case "brushConnected":
		return m.Label("editor.terrain.help.brushConnected", f.Help)
	case "brushHitFace":
		return m.Label("editor.terrain.help.brushHitFace", f.Help)
	case "brushSide":
		return m.Label("editor.terrain.help.brushSide", f.Help)
	case "brushSnap":
		return m.Label("editor.terrain.help.brushSnap", f.Help)
	case "brushPlaneOrigin":
		return m.Label("editor.terrain.help.brushPlaneOrigin", f.Help)
	case "brushSphereCenter":
		return m.Label("editor.terrain.help.brushSphereCenter", f.Help)
	case "brushSlope":
		return m.Label("editor.terrain.help.brushSlope", f.Help)
	case "brushErosionBias":
		return m.Label("editor.terrain.help.brushErosionBias", f.Help)
	case "brushSmoothingBlend":
		return m.Label("editor.terrain.help.brushSmoothingBlend", f.Help)
	case "plantName":
		return m.Label("editor.terrain.help.plantName", f.Help)
	case "plantMainPass":
		return m.Label("editor.terrain.help.plantMainPass", f.Help)
	case "plantSortPriority":
		return m.Label("editor.terrain.help.plantSortPriority", f.Help)
	case "plantSkipMips":
		return m.Label("editor.terrain.help.plantSkipMips", f.Help)
	case "plantMinCoverage":
		return m.Label("editor.terrain.help.plantMinCoverage", f.Help)
	case "plantBrushGroup":
		return m.Label("editor.terrain.help.plantBrushGroup", f.Help)
	case "plantSingleMode":
		return m.Label("editor.terrain.help.plantSingleMode", f.Help)
	case "plantEraseDensity":
		return m.Label("editor.terrain.help.plantEraseDensity", f.Help)
	case "plantReapplyDensity":
		return m.Label("editor.terrain.help.plantReapplyDensity", f.Help)
	case "plantDensityAdjustmentFactor":
		return m.Label("editor.terrain.help.plantDensityAdjustmentFactor", f.Help)
	case "plantMask":
		return m.Label("editor.terrain.help.plantMask", f.Help)
	case "plantMinWeight":
		return m.Label("editor.terrain.help.plantMinWeight", f.Help)
	case "plantExcludeMask":
		return m.Label("editor.terrain.help.plantExcludeMask", f.Help)
	case "plantExcludeWeight":
		return m.Label("editor.terrain.help.plantExcludeWeight", f.Help)
	case "plantRedMask":
		return m.Label("editor.terrain.help.plantRedMask", f.Help)
	case "plantRedThreshold":
		return m.Label("editor.terrain.help.plantRedThreshold", f.Help)
	case "plantGreenMask":
		return m.Label("editor.terrain.help.plantGreenMask", f.Help)
	case "plantGreenThreshold":
		return m.Label("editor.terrain.help.plantGreenThreshold", f.Help)
	case "plantBlueMask":
		return m.Label("editor.terrain.help.plantBlueMask", f.Help)
	case "plantBlueThreshold":
		return m.Label("editor.terrain.help.plantBlueThreshold", f.Help)
	case "plantAlphaMask":
		return m.Label("editor.terrain.help.plantAlphaMask", f.Help)
	case "plantAlphaThreshold":
		return m.Label("editor.terrain.help.plantAlphaThreshold", f.Help)
	case "plantDensity":
		return m.Label("editor.terrain.help.plantDensity", f.Help)
	case "plantSpacing":
		return m.Label("editor.terrain.help.plantSpacing", f.Help)
	case "plantSingleRadius":
		return m.Label("editor.terrain.help.plantSingleRadius", f.Help)
	case "plantMinSlope":
		return m.Label("editor.terrain.help.plantMinSlope", f.Help)
	case "plantMaxSlope":
		return m.Label("editor.terrain.help.plantMaxSlope", f.Help)
	case "plantMinHeight":
		return m.Label("editor.terrain.help.plantMinHeight", f.Help)
	case "plantMaxHeight":
		return m.Label("editor.terrain.help.plantMaxHeight", f.Help)
	case "plantScaling":
		return m.Label("editor.terrain.help.plantScaling", f.Help)
	case "plantMinScale":
		return m.Label("editor.terrain.help.plantMinScale", f.Help)
	case "plantMaxScale":
		return m.Label("editor.terrain.help.plantMaxScale", f.Help)
	case "plantMinScaleY":
		return m.Label("editor.terrain.help.plantMinScaleY", f.Help)
	case "plantMaxScaleY":
		return m.Label("editor.terrain.help.plantMaxScaleY", f.Help)
	case "plantMinScaleZ":
		return m.Label("editor.terrain.help.plantMinScaleZ", f.Help)
	case "plantMaxScaleZ":
		return m.Label("editor.terrain.help.plantMaxScaleZ", f.Help)
	case "plantOffset":
		return m.Label("editor.terrain.help.plantOffset", f.Help)
	case "plantOffsetRange":
		return m.Label("editor.terrain.help.plantOffsetRange", f.Help)
	case "plantSeed":
		return m.Label("editor.terrain.help.plantSeed", f.Help)
	case "plantAlignNormal":
		return m.Label("editor.terrain.help.plantAlignNormal", f.Help)
	case "plantAlignMaxAngle":
		return m.Label("editor.terrain.help.plantAlignMaxAngle", f.Help)
	case "plantAverageNormal":
		return m.Label("editor.terrain.help.plantAverageNormal", f.Help)
	case "plantRandomPitch":
		return m.Label("editor.terrain.help.plantRandomPitch", f.Help)
	case "plantRandomYaw":
		return m.Label("editor.terrain.help.plantRandomYaw", f.Help)
	case "plantHidden":
		return m.Label("editor.terrain.help.plantHidden", f.Help)
	case "plantReapplyMoves":
		return m.Label("editor.terrain.help.plantReapplyMoves", f.Help)
	case "plantReapplyExclusions":
		return m.Label("editor.terrain.help.plantReapplyExclusions", f.Help)
	case "plantReapplySlope":
		return m.Label("editor.terrain.help.plantReapplySlope", f.Help)
	case "plantReapplyHeight":
		return m.Label("editor.terrain.help.plantReapplyHeight", f.Help)
	case "plantReapplyMask":
		return m.Label("editor.terrain.help.plantReapplyMask", f.Help)
	case "plantReapplyColor":
		return m.Label("editor.terrain.help.plantReapplyColor", f.Help)
	case "plantReapplySpacing":
		return m.Label("editor.terrain.help.plantReapplySpacing", f.Help)
	case "plantReapplyRotation":
		return m.Label("editor.terrain.help.plantReapplyRotation", f.Help)
	case "plantReapplyScale":
		return m.Label("editor.terrain.help.plantReapplyScale", f.Help)
	case "plantReapplyOffset":
		return m.Label("editor.terrain.help.plantReapplyOffset", f.Help)
	case "docName":
		return m.Label("editor.terrain.help.docName", f.Help)
	case "docCollision":
		return m.Label("editor.terrain.help.docCollision", f.Help)
	case "docSectionTriangleLimit":
		return m.Label("editor.terrain.help.docSectionTriangleLimit", f.Help)
	case "layerName":
		return m.Label("editor.terrain.help.layerName", f.Help)
	case "layerPriority":
		return m.Label("editor.terrain.help.layerPriority", f.Help)
	case "layerBlend":
		return m.Label("editor.terrain.help.layerBlend", f.Help)
	case "layerOpacity":
		return m.Label("editor.terrain.help.layerOpacity", f.Help)
	case "layerMask":
		return m.Label("editor.terrain.help.layerMask", f.Help)
	case "layerInvertMask":
		return m.Label("editor.terrain.help.layerInvertMask", f.Help)
	case "docStreamDistance":
		return m.Label("editor.terrain.help.docStreamDistance", f.Help)
	case "docCollisionSurfaces":
		return m.Label("editor.terrain.help.docCollisionSurfaces", f.Help)
	case "docTextureChannels":
		return m.Label("editor.terrain.help.docTextureChannels", f.Help)
	case "docChannelTexelWidth":
		return m.Label("editor.terrain.help.docChannelTexelWidth", f.Help)
	case "docGridSize":
		return m.Label("editor.terrain.help.docGridSize", f.Help)
	case "docOutputChannels":
		return m.Label("editor.terrain.help.docOutputChannels", f.Help)
	case "docHLODDistance":
		return m.Label("editor.terrain.help.docHLODDistance", f.Help)
	case "docHLODCellSize":
		return m.Label("editor.terrain.help.docHLODCellSize", f.Help)
	case "docHLODEdgeLength":
		return m.Label("editor.terrain.help.docHLODEdgeLength", f.Help)
	case "hlod2Distance", "hlod3Distance", "hlod4Distance":
		return m.Label("editor.terrain.help.hlodDistance", f.Help)
	case "hlod2Cellsize", "hlod3Cellsize", "hlod4Cellsize":
		return m.Label("editor.terrain.help.hlodCellsize", f.Help)
	case "hlod2Edgelength", "hlod3Edgelength", "hlod4Edgelength":
		return m.Label("editor.terrain.help.hlodEdgelength", f.Help)
	}
	return f.Help
}

func terrainChoice(m *localization.Messages, text string) string {
	switch text {
	case "add":
		return m.Label("editor.terrain.option.add", text)
	case "all":
		return m.Label("editor.terrain.option.all", text)
	case "auto":
		return m.Label("editor.terrain.option.auto", text)
	case "axis":
		return m.Label("editor.terrain.option.axis", text)
	case "box":
		return m.Label("editor.terrain.option.box", text)
	case "brush":
		return m.Label("editor.terrain.option.brush", text)
	case "capsule":
		return m.Label("editor.terrain.option.capsule", text)
	case "center":
		return m.Label("editor.terrain.option.center", text)
	case "copy":
		return m.Label("editor.terrain.option.copy", text)
	case "cylinder":
		return m.Label("editor.terrain.option.cylinder", text)
	case "delete":
		return m.Label("editor.terrain.option.delete", text)
	case "direction":
		return m.Label("editor.terrain.option.direction", text)
	case "disc":
		return m.Label("editor.terrain.option.disc", text)
	case "erase":
		return m.Label("editor.terrain.option.erase", text)
	case "face":
		return m.Label("editor.terrain.option.face", text)
	case "fill":
		return m.Label("editor.terrain.option.fill", text)
	case "invert":
		return m.Label("editor.terrain.option.invert", text)
	case "lasso":
		return m.Label("editor.terrain.option.lasso", text)
	case "merge":
		return m.Label("editor.terrain.option.merge", text)
	case "none":
		return m.Label("editor.terrain.option.none", text)
	case "origin":
		return m.Label("editor.terrain.option.origin", text)
	case "plane":
		return m.Label("editor.terrain.option.plane", text)
	case "previous":
		return m.Label("editor.terrain.option.previous", text)
	case "rectangle":
		return m.Label("editor.terrain.option.rectangle", text)
	case "remesh":
		return m.Label("editor.terrain.option.remesh", text)
	case "replace":
		return m.Label("editor.terrain.option.replace", text)
	case "section":
		return m.Label("editor.terrain.option.section", text)
	case "sections":
		return m.Label("editor.terrain.option.sections", text)
	case "shaded":
		return m.Label("editor.terrain.option.shaded", text)
	case "smooth":
		return m.Label("editor.terrain.option.smooth", text)
	case "spacing":
		return m.Label("editor.terrain.option.spacing", text)
	case "sphere":
		return m.Label("editor.terrain.option.sphere", text)
	case "split":
		return m.Label("editor.terrain.option.split", text)
	case "step":
		return m.Label("editor.terrain.option.step", text)
	case "tangent":
		return m.Label("editor.terrain.option.tangent", text)
	case "terrain":
		return m.Label("editor.terrain.option.terrain", text)
	case "up":
		return m.Label("editor.terrain.option.up", text)
	case "weight":
		return m.Label("editor.terrain.option.weight", text)
	case "above":
		return m.Label("editor.terrain.option.above", text)
	case "addUV":
		return m.Label("editor.terrain.option.addUV", text)
	case "airbrush":
		return m.Label("editor.terrain.option.airbrush", text)
	case "alpha":
		return m.Label("editor.terrain.option.alpha", text)
	case "always":
		return m.Label("editor.terrain.option.always", text)
	case "back":
		return m.Label("editor.terrain.option.back", text)
	case "base":
		return m.Label("editor.terrain.option.base", text)
	case "below":
		return m.Label("editor.terrain.option.below", text)
	case "billow":
		return m.Label("editor.terrain.option.billow", text)
	case "blendSeams":
		return m.Label("editor.terrain.option.blendSeams", text)
	case "blue":
		return m.Label("editor.terrain.option.blue", text)
	case "both":
		return m.Label("editor.terrain.option.both", text)
	case "bottom":
		return m.Label("editor.terrain.option.bottom", text)
	case "boxInverse":
		return m.Label("editor.terrain.option.boxInverse", text)
	case "boxLinear":
		return m.Label("editor.terrain.option.boxLinear", text)
	case "boxRound":
		return m.Label("editor.terrain.option.boxRound", text)
	case "boxSmooth":
		return m.Label("editor.terrain.option.boxSmooth", text)
	case "bridge":
		return m.Label("editor.terrain.option.bridge", text)
	case "captureGroups":
		return m.Label("editor.terrain.option.captureGroups", text)
	case "clearUV":
		return m.Label("editor.terrain.option.clearUV", text)
	case "click":
		return m.Label("editor.terrain.option.click", text)
	case "closed":
		return m.Label("editor.terrain.option.closed", text)
	case "closedCurve":
		return m.Label("editor.terrain.option.closedCurve", text)
	case "closest":
		return m.Label("editor.terrain.option.closest", text)
	case "colorOnly":
		return m.Label("editor.terrain.option.colorOnly", text)
	case "combined":
		return m.Label("editor.terrain.option.combined", text)
	case "component":
		return m.Label("editor.terrain.option.component", text)
	case "copyChannels":
		return m.Label("editor.terrain.option.copyChannels", text)
	case "copyWeight":
		return m.Label("editor.terrain.option.copyWeight", text)
	case "count":
		return m.Label("editor.terrain.option.count", text)
	case "cubic":
		return m.Label("editor.terrain.option.cubic", text)
	case "curve":
		return m.Label("editor.terrain.option.curve", text)
	case "curved":
		return m.Label("editor.terrain.option.curved", text)
	case "custom":
		return m.Label("editor.terrain.option.custom", text)
	case "cycle":
		return m.Label("editor.terrain.option.cycle", text)
	case "deleteUV":
		return m.Label("editor.terrain.option.deleteUV", text)
	case "delta":
		return m.Label("editor.terrain.option.delta", text)
	case "dots":
		return m.Label("editor.terrain.option.dots", text)
	case "duplicateUV":
		return m.Label("editor.terrain.option.duplicateUV", text)
	case "each":
		return m.Label("editor.terrain.option.each", text)
	case "eraseAll":
		return m.Label("editor.terrain.option.eraseAll", text)
	case "eraseColor":
		return m.Label("editor.terrain.option.eraseColor", text)
	case "extend":
		return m.Label("editor.terrain.option.extend", text)
	case "fillBlack":
		return m.Label("editor.terrain.option.fillBlack", text)
	case "fillChannels":
		return m.Label("editor.terrain.option.fillChannels", text)
	case "fillWhite":
		return m.Label("editor.terrain.option.fillWhite", text)
	case "fixed":
		return m.Label("editor.terrain.option.fixed", text)
	case "floating":
		return m.Label("editor.terrain.option.floating", text)
	case "flood":
		return m.Label("editor.terrain.option.flood", text)
	case "floodBrush":
		return m.Label("editor.terrain.option.floodBrush", text)
	case "free":
		return m.Label("editor.terrain.option.free", text)
	case "freehand":
		return m.Label("editor.terrain.option.freehand", text)
	case "from-volume":
		return m.Label("editor.terrain.option.from-volume", text)
	case "front":
		return m.Label("editor.terrain.option.front", text)
	case "frontFacing":
		return m.Label("editor.terrain.option.frontFacing", text)
	case "full":
		return m.Label("editor.terrain.option.full", text)
	case "green":
		return m.Label("editor.terrain.option.green", text)
	case "grid":
		return m.Label("editor.terrain.option.grid", text)
	case "ground":
		return m.Label("editor.terrain.option.ground", text)
	case "height":
		return m.Label("editor.terrain.option.height", text)
	case "inherit":
		return m.Label("editor.terrain.option.inherit", text)
	case "inside":
		return m.Label("editor.terrain.option.inside", text)
	case "instances":
		return m.Label("editor.terrain.option.instances", text)
	case "intersecting":
		return m.Label("editor.terrain.option.intersecting", text)
	case "inverse":
		return m.Label("editor.terrain.option.inverse", text)
	case "inverseLength":
		return m.Label("editor.terrain.option.inverseLength", text)
	case "invertChannels":
		return m.Label("editor.terrain.option.invertChannels", text)
	case "lake":
		return m.Label("editor.terrain.option.lake", text)
	case "latLong":
		return m.Label("editor.terrain.option.latLong", text)
	case "left":
		return m.Label("editor.terrain.option.left", text)
	case "linear":
		return m.Label("editor.terrain.option.linear", text)
	case "lit":
		return m.Label("editor.terrain.option.lit", text)
	case "local":
		return m.Label("editor.terrain.option.local", text)
	case "localSpan":
		return m.Label("editor.terrain.option.localSpan", text)
	case "lockXY":
		return m.Label("editor.terrain.option.lockXY", text)
	case "lockXZ":
		return m.Label("editor.terrain.option.lockXZ", text)
	case "lockYZ":
		return m.Label("editor.terrain.option.lockYZ", text)
	case "lower":
		return m.Label("editor.terrain.option.lower", text)
	case "max":
		return m.Label("editor.terrain.option.max", text)
	case "min":
		return m.Label("editor.terrain.option.min", text)
	case "mirror":
		return m.Label("editor.terrain.option.mirror", text)
	case "mix":
		return m.Label("editor.terrain.option.mix", text)
	case "multiply":
		return m.Label("editor.terrain.option.multiply", text)
	case "muted":
		return m.Label("editor.terrain.option.muted", text)
	case "never":
		return m.Label("editor.terrain.option.never", text)
	case "nonuniform":
		return m.Label("editor.terrain.option.nonuniform", text)
	case "normal":
		return m.Label("editor.terrain.option.normal", text)
	case "normalize":
		return m.Label("editor.terrain.option.normalize", text)
	case "ocean":
		return m.Label("editor.terrain.option.ocean", text)
	case "off":
		return m.Label("editor.terrain.option.off", text)
	case "open":
		return m.Label("editor.terrain.option.open", text)
	case "original":
		return m.Label("editor.terrain.option.original", text)
	case "outside":
		return m.Label("editor.terrain.option.outside", text)
	case "pack":
		return m.Label("editor.terrain.option.pack", text)
	case "packed":
		return m.Label("editor.terrain.option.packed", text)
	case "paintAll":
		return m.Label("editor.terrain.option.paintAll", text)
	case "pair":
		return m.Label("editor.terrain.option.pair", text)
	case "pairWeld":
		return m.Label("editor.terrain.option.pairWeld", text)
	case "punctured":
		return m.Label("editor.terrain.option.punctured", text)
	case "quad":
		return m.Label("editor.terrain.option.quad", text)
	case "radial":
		return m.Label("editor.terrain.option.radial", text)
	case "raise":
		return m.Label("editor.terrain.option.raise", text)
	case "random":
		return m.Label("editor.terrain.option.random", text)
	case "red":
		return m.Label("editor.terrain.option.red", text)
	case "rename":
		return m.Label("editor.terrain.option.rename", text)
	case "restore":
		return m.Label("editor.terrain.option.restore", text)
	case "restoreGroups":
		return m.Label("editor.terrain.option.restoreGroups", text)
	case "restoreUV":
		return m.Label("editor.terrain.option.restoreUV", text)
	case "ridged":
		return m.Label("editor.terrain.option.ridged", text)
	case "right":
		return m.Label("editor.terrain.option.right", text)
	case "river":
		return m.Label("editor.terrain.option.river", text)
	case "round":
		return m.Label("editor.terrain.option.round", text)
	case "rounded":
		return m.Label("editor.terrain.option.rounded", text)
	case "scene":
		return m.Label("editor.terrain.option.scene", text)
	case "set":
		return m.Label("editor.terrain.option.set", text)
	case "shape":
		return m.Label("editor.terrain.option.shape", text)
	case "simplify":
		return m.Label("editor.terrain.option.simplify", text)
	case "sine":
		return m.Label("editor.terrain.option.sine", text)
	case "slope":
		return m.Label("editor.terrain.option.slope", text)
	case "soften":
		return m.Label("editor.terrain.option.soften", text)
	case "span":
		return m.Label("editor.terrain.option.span", text)
	case "spiral":
		return m.Label("editor.terrain.option.spiral", text)
	case "subtract":
		return m.Label("editor.terrain.option.subtract", text)
	case "swapChannels":
		return m.Label("editor.terrain.option.swapChannels", text)
	case "tessellate":
		return m.Label("editor.terrain.option.tessellate", text)
	case "tip":
		return m.Label("editor.terrain.option.tip", text)
	case "top":
		return m.Label("editor.terrain.option.top", text)
	case "triangle":
		return m.Label("editor.terrain.option.triangle", text)
	case "trim":
		return m.Label("editor.terrain.option.trim", text)
	case "uniform":
		return m.Label("editor.terrain.option.uniform", text)
	case "unlit":
		return m.Label("editor.terrain.option.unlit", text)
	case "unoccluded":
		return m.Label("editor.terrain.option.unoccluded", text)
	case "unpack":
		return m.Label("editor.terrain.option.unpack", text)
	case "weld":
		return m.Label("editor.terrain.option.weld", text)
	case "weldSpan":
		return m.Label("editor.terrain.option.weldSpan", text)
	case "world":
		return m.Label("editor.terrain.option.world", text)
	case "object":
		return m.Label("editor.terrain.option.object", text)
	case "vertex":
		return m.Label("editor.terrain.option.vertex", text)
	case "edge":
		return m.Label("editor.terrain.option.edge", text)
	case "group":
		return m.Label("editor.terrain.option.group", text)
	case "corner":
		return m.Label("editor.terrain.option.corner", text)
	case "border":
		return m.Label("editor.terrain.option.border", text)
	case "transform":
		return m.Label("editor.terrain.option.transform", text)
	case "disconnect":
		return m.Label("editor.terrain.option.disconnect", text)
	case "clean":
		return m.Label("editor.terrain.option.clean", text)
	case "offset":
		return m.Label("editor.terrain.option.offset", text)
	case "extrude":
		return m.Label("editor.terrain.option.extrude", text)
	case "inset":
		return m.Label("editor.terrain.option.inset", text)
	case "outset":
		return m.Label("editor.terrain.option.outset", text)
	case "rotate":
		return m.Label("editor.terrain.option.rotate", text)
	case "scale":
		return m.Label("editor.terrain.option.scale", text)
	case "path":
		return m.Label("editor.terrain.option.path", text)
	case "geometry":
		return m.Label("editor.terrain.option.geometry", text)
	case "flatShaded":
		return m.Label("editor.terrain.option.flatShaded", text)
	case "grey":
		return m.Label("editor.terrain.option.grey", text)
	case "transparent":
		return m.Label("editor.terrain.option.transparent", text)
	case "tangentNormal":
		return m.Label("editor.terrain.option.tangentNormal", text)
	case "vertexColor":
		return m.Label("editor.terrain.option.vertexColor", text)
	case "groupColor":
		return m.Label("editor.terrain.option.groupColor", text)
	case "checkerboard":
		return m.Label("editor.terrain.option.checkerboard", text)
	case "override":
		return m.Label("editor.terrain.option.override", text)
	}
	return text
}

func terrainInstruction(m *localization.Messages, text string) string {
	switch text {
	case "Adjust influence here. Open PCG points below Preview region to edit positions and weights, or query the layer again after changing its input.":
		return m.Label("editor.terrain.guide.pcgWrite", text)
	case "Click or drag to draw. Ctrl-drag moves a knot and Shift-click removes it. Give the path a label to reuse it from Spline or Spline Remesh. Target offsets the path.":
		return m.Label("editor.terrain.guide.drawSpline", text)
	case "Weld uses Target as tolerance. Weld Span joins the edge under Center to a second edge chosen with Shift-click. Fill caps a hole. Bridge and Span connect borders.":
		return m.Label("editor.terrain.guide.stitch", text)
	case "Extend along Translation or use local outward frames. Local span follows the picked boundary between corners. Mirror corners reflects along X and Z using the signs of Translation.":
		return m.Label("editor.terrain.guide.expand", text)
	case "Delta repeats Translation. Choose count, step or packed for placement at Center. Iterations counts copies or grid columns.":
		return m.Label("editor.terrain.guide.pattern", text)
	case "Drag to assign faces to a section. Set Radius to zero to split by a plane through Center.":
		return m.Label("editor.terrain.guide.split", text)
	case "Set section counts or a per-section face limit. With all four at zero, Segments sets the X and Z divisions, defaulting to two.":
		return m.Label("editor.terrain.guide.resection", text)
	case "Bake full scale, only nonuniform scale, or no scale. Recenter moves the pivot to the new bounds center.":
		return m.Label("editor.terrain.guide.transform", text)
	case "Set a custom location, pick an extreme of the bounds or move the pivot to the origin.":
		return m.Label("editor.terrain.guide.pivot", text)
	case "Smooth normals across coincident vertices while keeping split UVs and paint. Click a face to limit smoothing to its section.":
		return m.Label("editor.terrain.guide.editAttributes", text)
	case "Click to add, Ctrl-drag to move, Shift-click to remove. Target sets depth. Radius and falloff shape banks. Channel paints submerged areas.":
		return m.Label("editor.terrain.guide.spline", text)
	case "Click to add river or lake knots. Set Segments above 1 for curves. Lakes use the first knot height. Ocean uses Center and Size XZ without carving.":
		return m.Label("editor.terrain.guide.water", text)
	case "Click to add points, Ctrl-drag to move and Shift-click to remove. Enter coordinates with Center and Add point.":
		return m.Label("editor.terrain.guide.splineRemesh", text)
	case "Set 2–32 points per axis. Click a grid point and drag a colored axis, or use Edit cage for numeric offsets. Clear restores the default bend.":
		return m.Label("editor.terrain.guide.lattice", text)
	case "Select instances to share the source across points. Click to place a center, Ctrl-drag to move it or Shift-click to remove it.":
		return m.Label("editor.terrain.guide.mesh", text)
	case "Height stamps one level. Instances share settings across placed points. Weight writes the inner Target and outer values without moving vertices.":
		return m.Label("editor.terrain.guide.patch", text)
	case "Link a sculpt layer to project its edits from the source mesh. Hide the source layer to keep the original terrain unchanged outside this brush.":
		return m.Label("editor.terrain.guide.brush", text)
	case "Size controls the box. Clear Size to use a circular radius. Zero Size and Radius affect the whole mesh.":
		return m.Label("editor.terrain.guide.noise", text)
	case "Click for center. Clear Size for a spherical radius. Zero Size and Radius cover the mesh. Post passes improve triangles without changing their count.":
		return m.Label("editor.terrain.guide.remesh", text)
	case "Manage weight channels. Height and Slope start at Target. Strength sets the transition width. Pack writes into vertex colors.":
		return m.Label("editor.terrain.guide.attribute", text)
	case "Paint a weight channel for masks, materials or foliage. Ctrl erases toward zero. Shift smooths. Use Erase Paint to restore the layer input.":
		return m.Label("editor.terrain.guide.paint", text)
	case "Paint RGBA. Ctrl uses the selected secondary action. Apply whole-mesh utilities once. Hard edges split shared corners and need a full-opacity layer.":
		return m.Label("editor.terrain.guide.vertexPaint", text)
	case "Add a mesh species. Set its channel to a painted weight map to control coverage.":
		return m.Label("editor.terrain.guide.foliage", text)
	case "Click a face to inspect its nearest vertex, or enter vertex and face IDs below.":
		return m.Label("editor.terrain.guide.inspect", text)
	case "Subtract carves caves. Trim opens holes. Click to position. Set Size XYZ or leave all three at zero to use Radius.":
		return m.Label("editor.terrain.guide.boolean", text)
	case "Choose a mesh in Content. Its geometry is stored with this operation.":
		return m.Label("editor.terrain.guide.convert", text)
	case "Merge all sections, or use Pair to move From section into Section. Weld modes use Target as the seam tolerance.":
		return m.Label("editor.terrain.guide.merge", text)
	}
	return terrainLabel(m, text)
}

func terrainFeedback(m *localization.Messages, text string) string {
	switch text {
	case "Accept or discard the AI proposal first.":
		return m.Label("editor.terrain.edits.proposal", text)
	case "Finish the preview before changing priority.":
		return m.Label("editor.terrain.edits.priority", text)
	case "Enter a whole number for subpriority.":
		return m.Label("editor.terrain.edits.integer", text)
	case "Return to the full stack before moving an operation.":
		return m.Label("editor.terrain.edits.move", text)
	case "Use a positive rank or zero to append.":
		return m.Label("editor.terrain.edits.rank", text)
	case "Apply or discard the new operation before updating.":
		return m.Label("editor.terrain.edits.update", text)
	case "Use the preview's action or discard the preview first.":
		return m.Label("editor.terrain.edits.preview", text)
	case "grid must be zero (off) or between 0.00001 and 1000000":
		return m.Label("editor.terrain.edits.grid", text)
	case "no previous tool target in this terrain revision":
		return m.Label("editor.terrain.edits.target", text)
	case "return to the full stack before previewing edits":
		return m.Label("editor.terrain.edits.stack", text)
	case "select a mesh operation":
		return m.Label("editor.terrain.edits.mesh", text)
	case "pending Mesh Terrain proposal":
		return m.Label("editor.terrain.edits.pending", text)
	case "active Mesh Terrain stroke":
		return m.Label("editor.terrain.edits.stroke", text)
	case "choose a modifier supporting up to 128 output channels":
		return m.Label("editor.terrain.edits.limit", text)
	case "too many output channels":
		return m.Label("editor.terrain.edits.channels", text)

	case "Add a surface before building terrain sections.":
		return m.Label("editor.terrain.feedback.addASurfaceBeforeBuildingTerrainSections", text)
	case "Save the current Mesh Terrain edits before building terrain sections.":
		return m.Label("editor.terrain.feedback.saveTheCurrentMeshTerrainEditsBeforeBuilding", text)
	case "Finish the current Stage edit before publishing.":
		return m.Label("editor.terrain.feedback.finishTheCurrentStageEditBeforePublishing", text)
	case "Terrain virtual texture updated. Publish to refresh the Stage.":
		return m.Label("editor.terrain.feedback.terrainVirtualTextureUpdatedPublishToRefreshThe", text)
	case "Additional virtual texture updated.":
		return m.Label("editor.terrain.feedback.additionalVirtualTextureUpdated", text)
	case "Terrain material updated.":
		return m.Label("editor.terrain.feedback.terrainMaterialUpdated", text)
	case "there are no additional HLOD levels":
		return m.Label("editor.terrain.feedback.thereAreNoAdditionalHLODLevels", text)
	case "enable the first HLOD distance before adding up to three more levels":
		return m.Label("editor.terrain.feedback.enableTheFirstHLODDistanceBeforeAddingUp", text)
	case "HLOD levels updated.":
		return m.Label("editor.terrain.feedback.hlodLevelsUpdated", text)
	case "Build target updated.":
		return m.Label("editor.terrain.feedback.buildTargetUpdated", text)
	case "Definition updated. Save the terrain to keep its local settings.":
		return m.Label("editor.terrain.feedback.definitionUpdatedSaveTheTerrainToKeepIts", text)
	case "Build profiles updated.":
		return m.Label("editor.terrain.feedback.buildProfilesUpdated", text)
	case "finish the current proposal or preview before building":
		return m.Label("editor.terrain.feedback.finishTheCurrentProposalOrPreviewBeforeBuilding", text)
	case "finish the active terrain interaction first":
		return m.Label("editor.terrain.feedback.finishTheActiveTerrainInteractionFirst", text)
	case "build to a layer or operation first":
		return m.Label("editor.terrain.feedback.buildToALayerOrOperationFirst", text)
	case "select an operation first":
		return m.Label("editor.terrain.feedback.selectAnOperationFirst", text)
	case "choose a layer or operation to build":
		return m.Label("editor.terrain.feedback.chooseALayerOrOperationToBuild", text)
	case "preview edge length must be a positive number":
		return m.Label("editor.terrain.feedback.previewEdgeLengthMustBeAPositiveNumber", text)
	case "enter a whole number":
		return m.Label("editor.terrain.feedback.enterAWholeNumber", text)
	case "enter a finite number":
		return m.Label("editor.terrain.feedback.enterAFiniteNumber", text)
	case "unsupported terrain property":
		return m.Label("editor.terrain.feedback.unsupportedTerrainProperty", text)
	case "HLOD level updated.":
		return m.Label("editor.terrain.feedback.hlodLevelUpdated", text)
	case "Terrain settings updated.":
		return m.Label("editor.terrain.feedback.terrainSettingsUpdated", text)
	case "Generated transform":
		return m.Label("editor.terrain.feedback.generatedTransform", text)
	case "Plant transform updated.":
		return m.Label("editor.terrain.feedback.plantTransformUpdated", text)
	case "Detached":
		return m.Label("editor.terrain.feedback.detached", text)
	case "Reset foliage pin.":
		return m.Label("editor.terrain.feedback.resetFoliagePin", text)
	case "Moved pin to the nearest surface.":
		return m.Label("editor.terrain.feedback.movedPinToTheNearestSurface", text)
	case "Open the Terrain tab first.":
		return m.Label("editor.terrain.feedback.openTheTerrainTabFirst", text)
	case "Finish the active Mesh Terrain stroke first.":
		return m.Label("editor.terrain.feedback.finishTheActiveMeshTerrainStrokeFirst", text)
	case "Apply or discard the tool preview before saving.":
		return m.Label("editor.terrain.feedback.applyOrDiscardTheToolPreviewBeforeSaving", text)
	case "existing terrain assets save in place. Use Save as to choose another folder":
		return m.Label("editor.terrain.feedback.existingTerrainAssetsSaveInPlaceUseSave", text)
	case "the terrain asset moved or was removed. Reopen it or use Save as to keep your changes":
		return m.Label("editor.terrain.feedback.theTerrainAssetMovedOrWasRemovedReopen", text)
	case "choose a project folder under Content, such as Content/Terrains":
		return m.Label("editor.terrain.feedback.chooseAProjectFolderUnderContentSuchAs", text)
	case "change the terrain name or save folder before saving a copy":
		return m.Label("editor.terrain.feedback.changeTheTerrainNameOrSaveFolderBefore", text)
	case "terrain asset unavailable. Use Save as to keep your changes":
		return m.Label("editor.terrain.feedback.terrainAssetUnavailableUseSaveAsToKeep", text)
	case "Hidden by a parent layer. Show the parent to see this layer.":
		return m.Label("editor.terrain.feedback.hiddenByAParentLayerShowTheParent", text)
	case "This layer has zero opacity.":
		return m.Label("editor.terrain.feedback.thisLayerHasZeroOpacity", text)
	case "Locked by a parent layer. Unlock the parent first.":
		return m.Label("editor.terrain.feedback.lockedByAParentLayerUnlockTheParent", text)
	case "Layer updated.":
		return m.Label("editor.terrain.feedback.layerUpdated", text)
	case "Layer selected.":
		return m.Label("editor.terrain.feedback.layerSelected", text)
	case "Unlock this layer and its parents first.":
		return m.Label("editor.terrain.feedback.unlockThisLayerAndItsParentsFirst", text)
	case "Operation stack updated.":
		return m.Label("editor.terrain.feedback.operationStackUpdated", text)
	case "Select an operation first.":
		return m.Label("editor.terrain.feedback.selectAnOperationFirst2", text)
	case "Select a mesh operation.":
		return m.Label("editor.terrain.feedback.selectAMeshOperation", text)
	case "Load the selected operation before updating it.":
		return m.Label("editor.terrain.feedback.loadTheSelectedOperationBeforeUpdatingIt", text)
	case "Add a foliage species first.":
		return m.Label("editor.terrain.feedback.addAFoliageSpeciesFirst", text)
	case "Foliage updated.":
		return m.Label("editor.terrain.feedback.foliageUpdated", text)
	case "Species updated.":
		return m.Label("editor.terrain.feedback.speciesUpdated", text)
	case "Preview camera":
		return m.Label("editor.terrain.feedback.previewCamera", text)
	case "Excluded":
		return m.Label("editor.terrain.feedback.excluded", text)
	case "Filtered":
		return m.Label("editor.terrain.feedback.filtered", text)
	case "Building virtualized geometry...":
		return m.Label("editor.terrain.feedback.buildingVirtualizedGeometry", text)
	case "Choose a project material from Material Studio.":
		return m.Label("editor.terrain.feedback.chooseAProjectMaterialFromMaterialStudio", text)
	case "Write published sections to this runtime virtual texture. Fit its Stage volume to the terrain root.":
		return m.Label("editor.terrain.feedback.writePublishedSectionsToThisRuntimeVirtualTexture", text)
	case "Choose a runtime virtual texture for published placements of this species. Clear the first target to remove all outputs.":
		return m.Label("editor.terrain.feedback.chooseARuntimeVirtualTextureForPublishedPlacements", text)
	case "Choose a foliage mesh from Content.":
		return m.Label("editor.terrain.feedback.chooseAFoliageMeshFromContent", text)
	case "Capture a mesh from Content. The snapshot is independent of later source edits.":
		return m.Label("editor.terrain.feedback.captureAMeshFromContentTheSnapshotIs", text)
	}
	return text
}
