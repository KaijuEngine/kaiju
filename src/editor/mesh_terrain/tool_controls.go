package mesh_terrain

import (
	"slices"
	"strings"

	"kaijuengine.com/matrix"
)

// DefaultOperation returns the initial editor settings before any brush
// preferences are inherited from the previously selected tool.
func DefaultOperation(id string) Operation {
	op := Operation{Tool: id, Normal: matrix.Vec3Up(), Radius: 5, Falloff: .7, Strength: 1, Iterations: 1, Scale: matrix.Vec3One()}
	if IsBrush(id) {
		op.Strength = .4
		op.Brush.Spacing, op.Brush.RayDensity, op.Brush.Flow = .12, 1, 1
		op.Brush.HitBackfaces = true
		op.Brush.ShiftStrength, op.Brush.ShiftFalloff = .5, .5
		if IsHeightBrush(id) {
			op.Brush.Column, op.Brush.Connected = true, true
		}
		if IsSculptStamp(id) {
			op.Strength, op.Falloff = .5, .5
			op.Brush.ShiftUV = !IsHeightBrush(id)
			switch id {
			case "offset":
				op.Falloff = 1
			case "move":
				op.Strength = 1
			case "smooth":
				op.Brush.PreserveUV = true
			case "pinch":
				op.Falloff, op.Brush.PerpDamping = .75, true
			case "heightSculpt", "heightFlatten":
				op.Falloff = .85
				op.Brush.StrokeStart = id == "heightFlatten"
			case "slopeErode":
				op.Iterations, op.Brush.ErosionBias = 20, .5
				op.Brush.ShiftIterations = 1
			}
		}
	}
	if toolGroup(id) == "Shapes" {
		setPrimitiveDefaults(&op)
	}
	switch id {
	case "heightmap", "rectangle":
		op.Size = matrix.Vec3{64, 12, 64}
		op.Segments = 96
	case "drawSpline":
		op.DrawMode, op.OffsetAlong = "tangent", "normal"
		op.PathSpacing = 2
		op.MaxFitPoints = 100
		op.FitTolerance = .01
	case "water":
		op.Mode, op.Channel = "river", "Water"
		op.WaterWidth, op.WaterDepth, op.WaterSpeed, op.WaterBank = 8, 2, 1, 2
		op.Size = matrix.Vec3{256, 0, 256}
		op.ReachUp = 4
	case "expand":
		op.Mode, op.Radius, op.Iterations, op.StepSize = "local", 0, 10, 1
		op.Delta = matrix.Vec3Right()
		op.CornerAngle, op.MinSpan = 135, 1
		op.EvenSteps, op.MirrorCorners = true, true
	case "duplicate":
		op.Delta = matrix.Vec3{8, 0, 0}
		op.Radius = 0
	case "pattern":
		op.Mode, op.Radius = "linear", 0
		op.PatternSpacing, op.PatternRowSpacing = "count", "count"
		op.Iterations, op.PatternRows = 10, 10
		op.PatternExtent, op.PatternRowExtent = 10, 10
		op.PatternStep, op.PatternRowStep = 1, 1
		op.PatternCentered, op.PatternRowsCentered = true, true
		op.PatternRadius, op.PatternEnd = 2.5, 360
		op.PatternOriented, op.PatternRelative = true, true
		op.PatternHide, op.PatternUniform = true, true
		op.PatternEndScale = matrix.Vec3One()
	case "split":
		op.Normal = matrix.Vec3Right()
	case "convert":
		op.CutGrid = true
	case "editAttributes":
		op.Mode = "all"
	case "boolean":
		op.Segments = 16
		op.Mode, op.Embedding = "add", "intersecting"
		op.UseWinding, op.TargetWinding, op.ToolWinding = true, .5, .5
		op.OperatorPadding = matrix.Vec3One()
		op.CutterLocalBounds, op.CutterWorldBounds = true, true
	case "merge":
		op.Mode = "weld"
		op.OtherSection = 1
	case "resection":
		op.SectionsX, op.SectionsZ = 4, 4
		op.WeldEdges = true
	case "move", "pull", "pullSharp":
		op.Delta = matrix.Vec3Up()
	case "vertexPaint":
		op.Color, op.Strength = matrix.ColorRed(), 1
		op.Brush.Channels = "rgba"
		op.Brush.StrengthPressure, op.Brush.ErasePressure = true, true
		op.Brush.Connected, op.Brush.FaceAngle = true, 180
		op.Brush.ShiftIterations, op.Brush.ShiftStrength = 1, .25
		op.Brush.Secondary = "erase"
		op.Brush.EraseColor = matrix.ColorWhite()
		op.Brush.Eye = matrix.Vec3{0, 10, 0}
	case "paint", "paintSmooth", "paintErase", "attribute":
		op.Channel = "Grass"
		op.Value = 1
		if id == "paint" {
			op.Brush.PaintView, op.Brush.FlatShading = "original", true
		}
	case "mesh":
		op.RelativeAxis, op.ReachUp, op.ReachDown = true, 100, 100
	case "brush":
		op.Mode = "axis"
		op.BoundaryFade = 1
	case "lattice":
		op.CageX, op.CageY, op.CageZ = 5, 5, 5
		op.Radius = 10
	case "noise":
		op.Iterations = 4
		op.WorldNoise = true
		op.Size = matrix.Vec3{20, 500, 20}
		op.Frequency = .15
		op.Strength = 3
		op.Radius = 0
	case "texture":
		op.Mode, op.Value, op.Strength = "replace", .5, 10
		op.SelfMask, op.DetailError = .001, .5
		op.Radius = 5
		op.Iterations = 0
	case "remesh", "splineRemesh":
		op.Mode, op.Frequency, op.Iterations = "remesh", 10, 15
		op.Strength, op.Smoothing, op.Boundary = .25, "uniform", "split"
		op.Falloff = 0
		if id == "remesh" {
			op.Radius, op.Size = 0, matrix.Vec3{20, 100, 20}
		}
	case "patch":
		op.Mode = "height"
		op.Center[1] = 1
		op.Value = 1
		// The UI uses outer radius and a fractional inner fade.
		op.Radius, op.Falloff, op.Brush.Profile = 20, .5, "linear"
		op.WriteSurface, op.WeightBlend = true, "max"
		op.ReachUp, op.ReachDown = 100, 100
	}
	return op
}

// ToolChoices lists options for a select control. First is the default.
func ToolChoices(tool, id string) []string {
	switch id {
	case "plantScaling":
		return []string{"uniform", "free", "lockXY", "lockXZ", "lockYZ"}
	case "plantSingleMode":
		return []string{"all", "cycle"}
	case "plantMainPass":
		return []string{"always", "never", "from-volume"}
	case "plantRedMask", "plantGreenMask", "plantBlueMask", "plantAlphaMask":
		return []string{"off", "above", "below"}
	case "opShapePivot":
		return []string{"center", "base", "top"}
	case "opShapeGroups":
		return []string{"shape", "face", "quad"}
	case "opPatternSpacing":
		return []string{"delta", "count", "step", "packed"}
	case "opPatternAxis":
		return []string{"x", "y", "z"}
	case "opPatternPlane":
		return []string{"xz", "xy", "yz"}
	case "opPatternRowSpacing":
		return []string{"count", "step", "packed"}
	case "opPatternElements":
		return []string{"all", "each", "random"}
	case "opPatternOutput":
		return []string{"sections", "combined"}
	case "opCutter":
		return []string{"box", "cylinder", "sphere", "capsule"}
	case "opPlacement":
		return []string{"scene", "ground", "origin"}
	case "opDrawMode":
		return []string{"click", "freehand", "tangent"}
	case "opPathTarget":
		return []string{"terrain", "ground", "plane"}
	case "opOffsetAlong":
		return []string{"up", "normal", "direction"}
	case "opFrameUp":
		return []string{"normal", "previous", "world"}
	case "opHeightBlend":
		return []string{"set", "raise", "lower"}
	case "opWeightBlend":
		return []string{"set", "add", "min", "max"}
	case "opTextureComponent", "opAlphaComponent":
		return []string{"height", "red", "green", "blue", "alpha"}
	case "opEmbedding":
		return []string{"intersecting", "inside", "outside"}
	case "opCutterSolid":
		return []string{"never", "muted", "always"}
	case "opPathShape":
		return []string{"inherit", "open", "closed", "curve", "closedCurve"}
	case "opBoundary":
		return []string{"split", "fixed", "free"}
	case "opSmoothing":
		return []string{"tangent", "uniform", "inverseLength"}
	case "layerBlend":
		return []string{"normal", "raise", "lower"}
	case "brushProfile":
		if !IsBrush(tool) {
			return []string{"smooth", "linear", "tip", "sphere"}
		}
		return []string{"smooth", "linear", "tip", "sphere", "inverse", "round", "boxSmooth", "boxLinear", "boxInverse", "boxRound"}
	case "brushStroke":
		return []string{"spacing", "airbrush", "dots"}
	case "brushMoveAxis":
		return []string{"xyz", "x", "y", "z", "xy", "xz", "yz"}
	case "brushFilter":
		return []string{"none", "component", "section"}
	case "brushSide":
		return []string{"both", "raise", "lower"}
	case "brushAction":
		return []string{"fill", "add", "rename", "copy", "delete", "invert", "normalize", "pack", "height", "slope", "unpack", "addUV", "duplicateUV", "restoreUV", "deleteUV", "clearUV", "captureGroups", "restoreGroups"}
	case "brushColorBlend":
		return []string{"lerp", "mix", "multiply"}
	case "brushSecondary":
		return []string{"restore", "erase", "soften", "smooth"}
	case "brushSymmetry":
		return []string{"off", "auto", "x", "y", "z"}
	case "brushSourceComponent":
		return []string{"r", "g", "b", "a"}
	case "brushTargetComponent":
		return []string{"g", "r", "b", "a"}
	case "brushVisibility":
		return []string{"none", "frontFacing", "unoccluded"}
	case "brushPaintView":
		if tool == "vertexPaint" {
			return []string{"unlit", "lit", "original"}
		}
		return []string{"shaded", "colorOnly", "original"}
	case "opInstanceMode":
		switch tool {
		case "mesh":
			return []string{"axis", "normal", "closest"}
		case "texture":
			return []string{"add", "min", "max", "replace"}
		}
		return nil
	case "opMode":
	default:
		return nil
	}
	switch tool {
	case "sphere":
		return []string{"latLong", "box"}
	case "plane":
		return []string{"rectangle", "rounded"}
	case "disc":
		return []string{"disc", "punctured"}
	case "stairs":
		return []string{"linear", "floating", "curved", "spiral"}
	case "editAttributes":
		return []string{"all", "section"}
	case "paint", "vertexPaint":
		modes := []string{"brush", "smooth", "triangle", "flood", "section", "fill", "lasso"}
		if tool == "vertexPaint" {
			return append(append(modes, "soften", "eraseColor"), colorUtilities...)
		}
		return append(modes, "erase", "floodBrush")
	case "pattern":
		return []string{"linear", "grid", "radial"}
	case "boolean":
		return []string{"trim", "add", "subtract"}
	case "patch":
		return []string{"height", "instances", "weight"}
	case "noise":
		return []string{"fbm", "ridged", "billow", "sine"}
	case "lattice":
		return []string{"linear", "cubic"}
	case "mesh", "texture":
		return append(ToolChoices(tool, "opInstanceMode"), "instances")
	case "brush":
		return []string{"normal", "axis", "closest"}
	case "drawSpline", "spline":
		return []string{"open", "closed", "curve", "closedCurve"}
	case "water":
		return []string{"river", "lake", "ocean"}
	case "splineRemesh":
		return []string{"open", "closed", "curve", "closedCurve", "smooth", "remesh", "simplify"}
	case "remesh":
		return []string{"tessellate", "smooth", "remesh", "simplify"}
	case "merge":
		return []string{"merge", "weld", "pair", "pairWeld"}
	case "stitch":
		return []string{"weld", "fill", "bridge", "span", "weldSpan"}
	case "expand":
		return []string{"extend", "mirror", "span", "local", "localSpan"}
	case "pivot":
		return []string{"custom", "center", "bottom", "top", "left", "right", "front", "back", "origin"}
	case "transform":
		return []string{"full", "nonuniform", "none"}
	case "split":
		return []string{"brush", "triangle", "component", "section", "invert"}
	}
	return nil
}

// ToolControls lists the complete set of controls for a tool, including
// controls that appear only for certain modes, assets or brush actions.
func ToolControls(id string) []string {
	if id == "pcgWrite" {
		return []string{"opLabel", "opStrength"}
	}
	const partition = " opSectionsX opSectionsY opSectionsZ opMaxTriangles"
	if id == "inspect" {
		return nil
	}
	if id == "foliage" {
		return strings.Fields("opRadius opStrength")
	}
	if toolGroup(id) == "" {
		return nil
	}
	if id == "attribute" {
		return strings.Fields("opLabel opChannel opValue opStrength brushAction brushName brushChannels brushSourceComponent")
	}
	if IsBrush(id) {
		fields := "opLabel opCenter opStrength opRadius opFalloff opMask points brushHitFace brushConnected brushInvertMask brushProfile raster "
		switch id {
		case "heightFlatten":
			fields += "opValue brushSnap brushSphereCenter brushSide"
		case "heightSculpt":
			fields += "brushSphereCenter"
		case "flatten":
			fields += "opNormal brushSide brushPlaneOrigin"
		case "planeBrush":
			fields += "opNormal opValue brushSide brushSnap brushPlaneOrigin"
		case "slopeErode":
			fields += "opIterations brushSlope brushSmoothingBlend brushErosionBias brushSphereCenter"
		case "smooth", "smoothFill":
			fields += "opIterations"
		case "heightSmooth":
			fields += "opIterations brushSphereCenter"
		case "move", "pull", "pullSharp":
			fields += "opDelta"
		case "vertexPaint":
			fields += "opMode opColor brushChannels opIterations opNormal opChannel opValue brushColorBlend brushSecondary brushEraseColor brushErasePressure brushSourceComponent brushTargetComponent brushHardEdges brushFaceAngle brushStopUV brushStopNormals brushVisibility brushEye brushPaintView brushShowHitColor brushGroupLayer brushSymmetry"
		case "paint":
			fields += "opMode opValue opChannel opIterations opNormal brushPaintView brushFlatShading"
		case "paintSmooth":
			fields += "opChannel opIterations brushPaintView brushFlatShading"
		case "paintErase":
			fields += "opChannel brushPaintView brushFlatShading"
		case "sculptMax":
			fields += "opNormal opValue"
		case "offset", "sculptView", "pinch", "twist":
			fields += "opNormal"
		}
		fields += " brushStroke brushSpacing brushRayDensity brushFlow brushLazy brushAdaptiveSize brushHitBackfaces brushStrengthPressure brushSizePressure brushStampOpacity brushFilter brushLockBoundaries brushAlphaAngle brushAlphaRandom opSeed brushShiftIterations brushShiftStrength brushShiftFalloff"
		if IsPaintTool(id) {
			fields += " brushIsolate"
		}
		if IsHeightBrush(id) {
			fields += " opNormal brushPlaneOrigin brushColumn brushShowReference"
			if id == "heightFlatten" {
				fields += " brushStrokeStart"
			}
		} else if toolGroup(id) == "Sculpt" {
			fields += " brushShiftUV brushShiftSections"
		}
		switch id {
		case "pinch":
			fields += " brushDepth brushPerpDamping opDelta brushFreezeTarget"
		case "offset", "inflate", "sculptMax", "sculptView":
			fields += " brushFreezeTarget"
		case "move", "pull", "pullSharp":
			fields += " brushMoveAxis"
		case "smooth", "smoothFill":
			fields += " brushPreserveUV brushFavorSections"
		}
		return strings.Fields(fields)
	}
	if toolGroup(id) == "Shapes" {
		fields := "opLabel opCenter opSize opRotation opPlacement opNormal opAlignNormal opShapeGroups opShapeUVScale opShapeWorldUV "
		if id != "plane" && id != "disc" {
			fields += "opShapePivot "
		}
		return strings.Fields(fields + shapeControls(id) + partition)
	}
	var fields string
	switch id {
	case "rectangle", "heightmap":
		fields = "opSize opSegments opSegmentsX opSegmentsZ opRotation opCenter" + partition
		if id == "heightmap" {
			fields += " raster"
		} else {
			fields += " opSectionQuads opPlacement opAlignNormal opNormal opSnapBoundary opShowSnapTargets opSnapDistance opSnapAngle opCornerAngle"
		}
	case "drawSpline":
		fields = "opMode opSegments opCenter opNormal points opDrawMode opPathSpacing opPathTarget opValue opOffsetAlong opDelta opFitSurface opMaxFitPoints opFitTolerance opFrameWidth opFrameUp"
	case "convert", "merge", "duplicate", "transform", "pattern":
		fields = "opDelta opRotation opScale"
		if id != "transform" {
			fields += " source"
		} else {
			fields += " opMode opSkipRotation opRecenterPivot"
		}
		if id == "pattern" {
			fields += " opMode opSegments opCenter opIterations opSeed opPatternSpacing opPatternAxis opPatternPlane opPatternRows opPatternRowSpacing opPatternExtent opPatternStep opPatternCentered opPatternRowExtent opPatternRowStep opPatternRowsCentered opPatternRadius opPatternStart opPatternEnd opPatternShift opPatternOriented opPatternPadding opPatternIgnoreTransform opPatternShowBounds opPatternProject opPatternOffset opPatternHide opPatternElements opPatternRelative opPatternOutput opPatternRotate opPatternEndRotation opPatternMove opPatternEndDelta opPatternResize opPatternEndScale opPatternUniform opPatternJitterRotation opPatternJitterDelta opPatternJitterScale"
		}
		if id == "convert" || id == "merge" {
			fields += partition
		}
		if id == "convert" {
			fields += " opCutGrid"
		}
		if id == "merge" {
			fields += " opMode opValue opSection opOtherSection"
		}
	case "expand":
		fields = "opDelta opMode opIterations opRadius opCenter opValue opStepSize opCornerAngle opMinSpan opEvenSteps opNeighborFrames opMirrorCorners"
	case "split":
		fields = "opMode opCenter opNormal opRadius opSection brushHitFace"
	case "stitch":
		fields = "opMode opCenter opValue opSpanTarget opCornerAngle source opDelta opRotation opScale" + partition
	case "resection":
		fields = "opSegments opWeldEdges opValue" + partition
	case "pivot":
		fields = "opCenter opMode"
	case "editAttributes":
		fields = "opMode opSection"
	default:
		fields = "opCenter opRadius opStrength opFalloff opMask brushProfile brushInvertMask "
		const paint = " opChannel opWeightBlend opWriteSurface outputs"
		const limits = " opReachUp opReachDown"
		const height = " opHeightBlend opBlendSoftness"
		const remesh = "opIterations opFrequency opMode opBoundary opWeightThreshold opDensityScale opProjectBack opSmoothing opSharpAngle opEdgeFlips opResampleUVs opPostIterations opPostSmooth"
		switch id {
		case "noise":
			fields += "opSeed opIterations opFrequency opMode opRotation opNormal opSize opDelta opFrequencyZ opWorldNoise opLacunarity opPersistence opNoiseGamma opNoiseSmooth" + paint
		case "texture":
			fields += "opMode opInstanceMode points opValue opRotation opIterations opFrequency raster opSize opCornerRadius opSelfMask opDetailError opMaxEdge opBlendSoftness opTextureComponent opAlphaCoverage opAlphaLabel opAlphaComponent" + paint + limits
		case "mesh", "brush":
			fields += "opNormal opDelta opRotation opScale source opMode opWeightSource opRelativeAxis opClosestLimit opSize opCornerRadius opValue" + paint + limits + height
			if id == "brush" {
				fields += " opSculptLayer opDiscardUntouched opBoundaryFade"
			} else {
				fields += " opInstanceMode points opDrawAffectedBox opDrawGlobalBounds"
			}
		case "lattice":
			fields += "opNormal opRotation points opSize opMode opCageX opCageY opCageZ"
		case "patch":
			fields += "opRotation opMode opValue opOuterValue opCosineWeight points" + paint + limits + height
		case "spline":
			fields += "points opMode opSegments opValue opPathLabel opRimOnly" + paint + limits + height
		case "water":
			fields = "opMode opWaterMaterial opCenter opSize opWaterWidth opWaterDepth opWaterSpeed opWaterBank opWaterAngle opWaterEdge opWaterShelf opWaterRamp points opSegments opPathLabel opChannel opMask brushInvertMask outputs" + limits
		case "splineRemesh":
			fields += remesh + " points opSegments opPathShape opPathLabel opRimOnly" + limits
		case "remesh":
			fields += remesh + " opSize opRotation"
		case "boolean":
			fields = "opCenter opSize opRotation opRadius opMode opCutter opDelta opScale opSegments source opEmbedding opSplitCaps opOperatorPadding opPreSimplify opUseWinding opTargetWinding opToolWinding opCutterLocalBounds opCutterWorldBounds opHideCutterWire opCutterSolid opWeightSource opChannel opValue outputs"
		}
	}
	return strings.Fields("opLabel " + fields)
}

// VisibleToolControls filters a new slice. Switching mode leaves the stored
// settings intact so a later switch back can recover an artist's values.
func VisibleToolControls(op Operation) []string {
	return slices.DeleteFunc(ToolControls(op.Tool), func(field string) bool {
		visible, _ := ToolControlVisibility(op, field)
		return !visible
	})
}

// ToolControlVisibility evaluates a field from ToolControls and describes
// its condition for terrain.tools. An empty description means always visible.
func ToolControlVisibility(op Operation, field string) (bool, string) {
	mode := op.Mode
	if op.Tool == "mesh" || op.Tool == "texture" {
		switch field {
		case "points", "opInstanceMode", "opDrawAffectedBox", "opDrawGlobalBounds":
			return op.UsesInstanceCenters(), "Instance mode"
		}
	}
	if op.Selection != nil {
		switch op.Tool {
		case "split":
			return field == "opLabel" || field == "opSection", "Clear face IDs to use brush selection"
		case "merge":
			return field == "opLabel" || field == "opMode" || field == "opValue" && mode == "weld", "Clear group IDs to use a mesh source or pair mode"
		}
	}
	if op.ColorUtility() {
		switch field {
		case "opLabel", "opMode", "brushShowHitColor", "brushPaintView", "brushIsolate":
			return true, ""
		case "brushChannels":
			return mode != "swapChannels", "All modes except swapChannels"
		case "opColor":
			return mode == "paintAll", "Paint or paintAll"
		case "brushEraseColor":
			return mode == "eraseAll", "Erase color or eraseAll"
		case "opChannel":
			return mode == "copyWeight", "Copy weight"
		case "opValue":
			return mode == "fillChannels", "Fill channels"
		case "brushSourceComponent":
			return mode == "copyChannels" || mode == "swapChannels", "Copy or swap channels"
		case "brushTargetComponent":
			return mode == "swapChannels", "Swap channels"
		default:
			return false, "Paint gestures"
		}
	}
	if toolGroup(op.Tool) == "Shapes" {
		return shapeControlVisible(op, field)
	}
	if IsBrush(op.Tool) && op.Tool != "attribute" {
		stamp := op.Tool != "paint" && op.Tool != "vertexPaint" || mode == "" || mode == "brush" || mode == "smooth" || mode == "soften" || mode == "eraseColor" || mode == "erase"
		switch field {
		case "brushStroke", "brushLazy", "brushAdaptiveSize", "brushHitBackfaces", "brushStrengthPressure", "brushSizePressure", "brushStampOpacity", "brushFilter", "brushLockBoundaries", "brushAlphaAngle", "brushAlphaRandom", "opSeed", "brushShiftIterations", "brushShiftStrength", "brushShiftFalloff":
			return stamp, "Brush or smooth mode"
		case "brushSpacing", "brushRayDensity":
			return stamp && (op.Brush.Stroke == "" || op.Brush.Stroke == "spacing"), "Spacing strokes"
		case "brushFlow":
			return stamp && op.Brush.Stroke == "airbrush", "Airbrush strokes"
		}
	}
	switch op.Tool {
	case "attribute":
		action := op.Brush.Action
		switch field {
		case "opStrength":
			return action == "height" || action == "slope", "Height or slope action"
		case "opValue":
			return action == "" || action == "fill" || action == "add" || action == "height" || action == "slope", "Fill, add, height or slope action"
		case "brushName":
			return action == "rename" || action == "copy", "Rename or copy action"
		case "brushChannels":
			return action == "pack", "Pack action"
		case "brushSourceComponent":
			return action == "unpack", "Unpack action"
		case "opChannel":
			return action != "clearUV", "All actions except clearUV"
		}
	case "paint", "vertexPaint":
		stamp := mode == "" || mode == "brush" || mode == "smooth" || mode == "soften" || mode == "eraseColor" || mode == "erase"
		if op.Tool == "vertexPaint" {
			switch field {
			case "brushGroupLayer":
				return mode == "section", "Section fill"
			case "brushSymmetry":
				return stamp, "Brush modes"
			case "opChannel":
				return false, "Copy weight"
			case "opValue":
				return false, "Fill channels"
			case "brushSourceComponent":
				return false, "Copy or swap channels"
			case "brushTargetComponent":
				return false, "Swap channels"
			case "brushEye":
				return op.Brush.Visibility == "frontFacing" || op.Brush.Visibility == "unoccluded", "Visibility filter active"
			case "brushFaceAngle", "brushStopUV", "brushStopNormals":
				return mode != "lasso" && mode != "fill" && mode != "triangle", "Brush, section or flood"
			case "brushHardEdges":
				return mode != "smooth" && mode != "soften" && mode != "fill", "Region or brush paint"
			case "opColor", "brushColorBlend":
				return mode != "smooth" && mode != "soften" && mode != "eraseColor", "Color painting or paintAll"
			case "brushSecondary":
				return stamp, "Brush modes"
			case "brushEraseColor", "brushErasePressure":
				return mode == "eraseColor" || stamp && op.Brush.Secondary == "erase", "Erase mode or erase secondary action"
			}
		}
		switch field {
		case "opIterations":
			return mode == "smooth", "Smooth mode"
		case "opColor", "opValue":
			return mode != "smooth" && mode != "erase" && mode != "floodBrush", "Any mode except smooth, erase or floodBrush"
		case "opNormal":
			return mode == "lasso", "Lasso mode"
		case "opRadius":
			return stamp || mode == "floodBrush", "Brush, smooth, erase or floodBrush"
		case "opFalloff", "brushConnected", "brushProfile", "raster":
			return stamp, "Brush or smooth mode"
		case "brushHitFace":
			return mode != "fill" && mode != "lasso" && mode != "floodBrush", "Brush, smooth, triangle, section or flood mode"
		case "opCenter":
			return mode != "fill", "Any mode except fill"
		case "points":
			return stamp || mode == "lasso", "Brush, smooth or lasso mode"
		}
	case "boolean":
		switch field {
		case "opTargetWinding":
			return op.UseWinding && (mode == "add" || mode == "subtract"), "Winding test in add or subtract mode"
		case "opToolWinding":
			return op.UseWinding, "Winding test"
		case "opEmbedding", "opSplitCaps", "opChannel", "opWeightSource", "opValue", "outputs":
			return mode == "add" || mode == "subtract", "Add or subtract generates cutter faces"
		case "opCenter", "opSize", "opCutter":
			return op.Source == nil, "Built-in cutter"
		case "opRadius":
			return op.Source == nil && op.Size == (matrix.Vec3{}), "Built-in cutter with zero size"
		case "opSegments":
			return op.Source == nil && op.Cutter != "" && op.Cutter != "box", "Built-in cylinder, sphere or capsule"
		case "opDelta", "opScale":
			return op.Source != nil, "Mesh source"
		}
	case "patch":
		switch field {
		case "points":
			return mode == "instances", "Instance mode"
		case "opValue", "opOuterValue", "opCosineWeight":
			return mode == "weight", "Weight mode"
		case "opWriteSurface", "opHeightBlend", "opBlendSoftness":
			return mode != "weight", "Height or instance mode"
		}
	case "brush", "merge", "stitch":
		pair := mode == "pair" || mode == "pairWeld"
		switch field {
		case "opSection", "opOtherSection":
			return pair, "Pair or pairWeld mode"
		case "opSectionsX", "opSectionsY", "opSectionsZ", "opMaxTriangles":
			if op.Tool == "merge" {
				return op.Source != nil && pair, "Mesh source in pair or pairWeld mode"
			}
			return op.Source != nil, "Mesh source"
		case "opDelta", "opScale", "opRotation":
			return op.Source != nil, "Mesh source"
		case "opValue":
			if op.Tool == "brush" {
				return true, ""
			}
			if op.Tool == "merge" {
				return mode == "weld" || mode == "pairWeld", "Weld or pairWeld mode"
			}
			return mode == "" || mode == "weld" || mode == "span", "Weld or span mode"
		case "opCenter":
			if op.Tool == "stitch" {
				return mode == "fill" || mode == "bridge" || mode == "span" || mode == "weldSpan", "Pick a boundary"
			}
		case "opSpanTarget", "opCornerAngle":
			return mode == "weldSpan", "Weld two selected spans"
		}
	case "expand":
		switch field {
		case "opValue":
			return mode == "mirror" || mode == "span", "Mirror or span mode"
		case "opCenter", "opRadius", "opIterations", "opStepSize":
			return mode != "mirror", "Extrusion modes"
		case "opCornerAngle", "opMinSpan":
			return mode == "localSpan", "Local span mode"
		case "opEvenSteps", "opNeighborFrames":
			return mode == "local" || mode == "localSpan", "Local extrusion frames"
		case "opMirrorCorners":
			return mode == "mirror", "Mirror mode"
		}
	case "rectangle":
		switch field {
		case "opSnapAngle", "opSnapDistance", "opCornerAngle", "opShowSnapTargets":
			return op.SnapBoundary, "Boundary snapping enabled"
		case "opAlignNormal":
			return op.Placement == "" || op.Placement == "scene", "Scene placement"
		case "opNormal":
			return (op.Placement == "" || op.Placement == "scene") && op.AlignNormal, "Scene placement aligned to normal"
		case "opCenter":
			return op.Placement != "origin", "Scene or ground placement"
		}
	case "drawSpline":
		switch field {
		case "opSegments":
			return mode == "curve" || mode == "closedCurve" || op.DrawMode == "tangent", "Curve, closedCurve or tangent drawing"
		case "opPathSpacing":
			return op.DrawMode == "freehand", "Freehand drawing"
		case "opDelta":
			return op.OffsetAlong == "direction", "Offset along direction"
		case "opNormal":
			return op.PathTarget == "plane", "Custom drawing plane"
		case "opMaxFitPoints", "opFitTolerance":
			return op.FitSurface, "Fit to surface enabled"
		}
	case "pivot":
		if field == "opCenter" {
			return mode == "" || mode == "custom", "Custom pivot"
		}
	case "transform":
		if field == "opScale" {
			return mode != "none", "Full or nonuniform scale"
		}
		if field == "opRotation" {
			return !op.SkipRotation, "Rotation enabled"
		}
	case "split":
		region := mode == "triangle" || mode == "component" || mode == "section"
		switch field {
		case "opNormal":
			return !region && op.Radius <= 0, "Plane split with zero radius"
		case "opRadius":
			return !region, "Brush or inverted brush"
		case "brushHitFace":
			return region, "Triangle, component or section"
		}
	case "resection":
		if field == "opValue" {
			return op.WeldEdges, "Weld edges enabled"
		}
		if field == "opSegments" {
			return op.SectionsX == 0 && op.SectionsY == 0 && op.SectionsZ == 0 && op.MaxTriangles == 0, "All section counts and face limit are zero"
		}
	case "pattern":
		return patternControlVisible(op, field)
	case "editAttributes":
		if field == "opSection" {
			return mode == "section", "Section mode"
		}
	case "water":
		switch field {
		case "opSize":
			return mode == "ocean", "Ocean size in XZ"
		case "opWaterWidth", "opWaterSpeed":
			return mode == "" || mode == "river", "River"
		case "opWaterBank", "opWaterAngle", "opWaterEdge", "opWaterShelf", "opWaterRamp", "opChannel", "opMask", "brushInvertMask", "opReachUp", "opReachDown", "opPathLabel", "outputs":
			return mode != "ocean", "River or lake"
		case "points", "opSegments":
			return mode != "ocean" && op.PathLabel == "", "Local river or lake path"
		}
	case "spline", "splineRemesh", "remesh":
		switch field {
		case "opSegments":
			shape := modifierPathMode(op)
			return shape == "curve" || shape == "closedCurve", "Curve or closedCurve mode"
		case "opStrength":
			if op.Tool != "spline" {
				return mode == "smooth" || mode == "remesh", "Smooth or remesh mode"
			}
		}
	case "lattice":
		if field == "opNormal" {
			return len(op.Points) == 0, "Default bend without explicit corners"
		}
	case "noise":
		if field == "opNormal" {
			return op.Channel == "" || op.WriteSurface, "Displacement enabled"
		}
	case "texture":
		switch field {
		case "opAlphaComponent":
			return op.AlphaLabel != "", "Linked coverage image"
		case "opAlphaCoverage":
			return op.AlphaLabel == "", "Embedded coverage image"
		case "opFrequency", "opDetailError", "opMaxEdge":
			return op.Iterations > 0, "Positive refinement iterations"
		case "opValue":
			return op.Channel == "" || op.WriteSurface || op.Iterations > 0 || op.SelfMask > 0, "Displacement, self mask or adaptive refinement"
		}
	}
	return true, ""
}

// ToolInstruction supplies guidance next to the selected workspace tool.
func ToolInstruction(id string) string {
	switch id {
	case "pcgWrite":
		return "Adjust influence here. Open PCG points below Preview region to edit positions and weights, or query the layer again after changing its input."
	case "rectangle":
		return "Set width and depth with X and Z. Quads per section multiplies resolution by layout. Snap boundary joins adjacent edges within the distance and angle limits."
	case "drawSpline":
		return "Click or drag to draw. Ctrl-drag moves a knot and Shift-click removes it. Give the path a label to reuse it from Spline or Spline Remesh. Target offsets the path."
	case "heightmap":
		return "Load a height image. Y sets the elevation range. Set segments to 0 for native resolution."
	case "stitch":
		return "Weld uses Target as tolerance. Weld Span joins the edge under Center to a second edge chosen with Shift-click. Fill caps a hole. Bridge and Span connect borders."
	case "expand":
		return "Extend along Translation or use local outward frames. Local span follows the picked boundary between corners. Mirror corners reflects along X and Z using the signs of Translation."
	case "pattern":
		return "Delta repeats Translation. Choose count, step or packed for placement at Center. Iterations counts copies or grid columns."
	case "split":
		return "Drag to assign faces to a section. Set Radius to zero to split by a plane through Center."
	case "resection":
		return "Set section counts or a per-section face limit. With all four at zero, Segments sets the X and Z divisions, defaulting to two."
	case "transform":
		return "Bake full scale, only nonuniform scale, or no scale. Recenter moves the pivot to the new bounds center."
	case "pivot":
		return "Set a custom location, pick an extreme of the bounds or move the pivot to the origin."
	case "editAttributes":
		return "Smooth normals across coincident vertices while keeping split UVs and paint. Click a face to limit smoothing to its section."
	case "spline":
		return "Click to add, Ctrl-drag to move, Shift-click to remove. Target sets depth. Radius and falloff shape banks. Channel paints submerged areas."
	case "water":
		return "Click to add river or lake knots. Set Segments above 1 for curves. Lakes use the first knot height. Ocean uses Center and Size XZ without carving."
	case "splineRemesh":
		return "Click to add points, Ctrl-drag to move and Shift-click to remove. Enter coordinates with Center and Add point."
	case "lattice":
		return "Set 2–32 points per axis. Click a grid point and drag a colored axis, or use Edit cage for numeric offsets. Clear restores the default bend."
	case "mesh", "texture":
		return "Select instances to share the source across points. Click to place a center, Ctrl-drag to move it or Shift-click to remove it."
	case "patch":
		return "Height stamps one level. Instances share settings across placed points. Weight writes the inner Target and outer values without moving vertices."
	case "brush":
		return "Link a sculpt layer to project its edits from the source mesh. Hide the source layer to keep the original terrain unchanged outside this brush."
	case "noise":
		return "Size controls the box. Clear Size to use a circular radius. Zero Size and Radius affect the whole mesh."
	case "remesh":
		return "Click for center. Clear Size for a spherical radius. Zero Size and Radius cover the mesh. Post passes improve triangles without changing their count."
	case "attribute":
		return "Manage weight channels. Height and Slope start at Target. Strength sets the transition width. Pack writes into vertex colors."
	case "paint":
		return "Paint a weight channel for masks, materials or foliage. Ctrl erases toward zero. Shift smooths. Use Erase Paint to restore the layer input."
	case "vertexPaint":
		return "Paint RGBA. Ctrl uses the selected secondary action. Apply whole-mesh utilities once. Hard edges split shared corners and need a full-opacity layer."
	case "foliage":
		return "Add a mesh species. Set its channel to a painted weight map to control coverage."
	case "inspect":
		return "Click a face to inspect its nearest vertex, or enter vertex and face IDs below."
	case "boolean":
		return "Subtract carves caves. Trim opens holes. Click to position. Set Size XYZ or leave all three at zero to use Radius."
	case "convert":
		return "Choose a mesh in Content. Its geometry is stored with this operation."
	case "merge":
		return "Merge all sections, or use Pair to move From section into Section. Weld modes use Target as the seam tolerance."
	}
	if IsBrush(id) {
		return "Drag to brush. Ctrl reverses the brush. Shift smooths. Apply stamps at Center."
	}
	return "Apply appends a new operation to the active layer. Update replaces the selected operation."
}
