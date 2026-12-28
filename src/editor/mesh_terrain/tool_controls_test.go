package mesh_terrain

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"kaijuengine.com/matrix"
)

// Keep this contract independent of the shared inspector implementation.
// Each row describes inputs consumed by the evaluator or its point editor.
// A working template alone would miss controls used outside the default mode.
func TestTerrainControlCoverage(t *testing.T) {
	const partition = " opSectionsX opSectionsY opSectionsZ opMaxTriangles"
	const shape = "opSize opCenter opRotation" + partition
	const grid = shape + " opSegments opSegmentsX opSegmentsZ"
	const transform = "opDelta opScale opRotation"
	const stamp = "opStrength opCenter opRadius opFalloff opMask brushProfile brushHitFace brushConnected brushInvertMask raster points " +
		"brushStroke brushFlow brushSpacing brushRayDensity brushLazy brushHitBackfaces brushStampOpacity brushStrengthPressure brushSizePressure brushAdaptiveSize " +
		"brushFilter brushLockBoundaries brushAlphaAngle brushAlphaRandom opSeed brushShiftStrength brushShiftFalloff brushShiftIterations "
	const modifier = "opStrength opCenter opRadius opFalloff opMask brushProfile brushInvertMask "
	want := map[string]string{}
	add := func(tools, controls string) {
		for _, id := range strings.Fields(tools) {
			if _, exists := want[id]; exists {
				t.Fatalf("duplicate %s", id)
			}
			want[id] = "opLabel " + controls
		}
	}
	add("rectangle", grid+" opPlacement opNormal opAlignNormal opSnapBoundary opShowSnapTargets opSnapDistance opSnapAngle opCornerAngle opSectionQuads")
	const common = " opPlacement opAlignNormal opNormal opShapeGroups opShapeUVScale opShapeWorldUV"
	const solid = shape + common + " opShapePivot"
	const lathe = solid + " opSegments opShapeRadius"
	add("plane", grid+common+" opMode opShapeRadius opShapeExpand opShapeSlices")
	add("drawSpline", "points opCenter opMode opSegments opNormal opDrawMode opPathSpacing opPathTarget opValue opOffsetAlong opDelta opFitSurface opMaxFitPoints opFitTolerance opFrameWidth opFrameUp")
	add("heightmap", grid+" raster")
	add("water", "opMode opWaterMaterial opCenter opSize opWaterWidth opWaterDepth opWaterSpeed opWaterBank opWaterAngle opWaterEdge opWaterShelf opWaterRamp points opSegments opPathLabel opChannel opMask brushInvertMask outputs opReachUp opReachDown")
	add("box", solid+" opSegmentsX opSegmentsY opSegmentsZ")
	add("sphere", lathe+" opMode opShapeSlices")
	add("cylinder cone", lathe+" opSegmentsY")
	add("capsule", lathe+" opSegmentsY opShapeLength opShapeSlices")
	add("torus", lathe+" opShapeSlices opShapeMinorRadius")
	add("disc", shape+common+" opMode opSegments opShapeRadius opShapeMinorRadius opShapeSlices")
	add("arrow", lathe+" opShapeMinorRadius opSegmentsY opShapeLength opShapeHeadLength")
	add("stairs", solid+" opSegments opMode opShapeStep opShapeAngle opShapeRadius")
	add("transform", transform+" opMode opSkipRotation opRecenterPivot")
	add("convert", transform+" source opCutGrid"+partition)
	add("pattern", transform+" source opMode opCenter opSegments opIterations opSeed opPatternSpacing opPatternAxis opPatternPlane opPatternRows opPatternRowSpacing opPatternExtent opPatternStep opPatternCentered opPatternRowExtent opPatternRowStep opPatternRowsCentered opPatternRadius opPatternStart opPatternEnd opPatternShift opPatternOriented opPatternPadding opPatternIgnoreTransform opPatternShowBounds opPatternProject opPatternOffset opPatternHide opPatternElements opPatternRelative opPatternOutput opPatternRotate opPatternEndRotation opPatternMove opPatternEndDelta opPatternResize opPatternEndScale opPatternUniform opPatternJitterRotation opPatternJitterDelta opPatternJitterScale")
	add("duplicate", transform+" source")
	add("merge", transform+" source opMode opValue opSection opOtherSection"+partition)
	add("stitch", transform+" source opMode opValue opCenter opSpanTarget opCornerAngle"+partition)
	add("pivot", "opCenter opMode")
	add("split", "opSection opCenter opRadius opNormal opMode brushHitFace")
	add("expand", "opDelta opMode opValue opCenter opRadius opIterations opCornerAngle opMinSpan opStepSize opEvenSteps opNeighborFrames opMirrorCorners")
	add("resection", "opSegments opWeldEdges opValue"+partition)
	add("editAttributes", "opMode opSection")

	const sculpt = stamp + "brushShiftUV brushShiftSections "
	const height = stamp + "opNormal brushPlaneOrigin brushSphereCenter brushColumn brushShowReference"
	add("erase scale", sculpt)
	add("inflate", sculpt+"brushFreezeTarget")
	add("offset sculptView", sculpt+"opNormal brushFreezeTarget")
	add("twist", sculpt+"opNormal")
	add("pinch", sculpt+"opNormal brushFreezeTarget brushDepth brushPerpDamping opDelta")
	add("sculptMax", sculpt+"opNormal opValue brushFreezeTarget")
	add("move pull pullSharp", sculpt+"opDelta brushMoveAxis")
	add("smooth smoothFill", sculpt+"opIterations brushPreserveUV brushFavorSections")
	add("heightSmooth", height+" opIterations")
	add("heightSculpt", height)
	add("slopeErode", height+" opIterations brushSlope brushErosionBias brushSmoothingBlend")
	add("heightFlatten", height+" brushSnap brushSide opValue brushStrokeStart")
	add("flatten", sculpt+"opNormal brushPlaneOrigin brushSide")
	add("planeBrush", sculpt+"opNormal brushPlaneOrigin brushSide opValue brushSnap")
	add("paint", stamp+"opMode opNormal opChannel opIterations opValue brushPaintView brushFlatShading")
	add("vertexPaint", stamp+"opMode opNormal opColor opIterations brushChannels opChannel opValue brushColorBlend brushSecondary brushEraseColor brushErasePressure brushSourceComponent brushTargetComponent brushHardEdges brushFaceAngle brushStopUV brushStopNormals brushVisibility brushEye brushPaintView brushShowHitColor brushGroupLayer brushSymmetry")
	add("paintErase", stamp+"opChannel brushPaintView brushFlatShading")
	add("paintSmooth", stamp+"opChannel opIterations brushPaintView brushFlatShading")
	add("attribute", "opChannel opValue opStrength brushAction brushName brushChannels brushSourceComponent")

	const outputs = " opChannel opWriteSurface opWeightBlend outputs"
	const projection = " opReachUp opReachDown opHeightBlend opBlendSoftness"
	const density = "opIterations opFrequency opMode opBoundary opWeightThreshold opDensityScale opSmoothing opSharpAngle opProjectBack opEdgeFlips opResampleUVs opPostIterations opPostSmooth"
	const project = modifier + transform + " opNormal source opValue opWeightSource opSize opCornerRadius opMode opClosestLimit opRelativeAxis" + outputs + projection
	add("mesh", project+" opInstanceMode points opDrawAffectedBox opDrawGlobalBounds")
	add("brush", project+" opSculptLayer opDiscardUntouched opBoundaryFade")
	add("noise", modifier+"opSeed opIterations opFrequency opMode opRotation opNormal opWorldNoise opDelta opFrequencyZ opLacunarity opPersistence opNoiseGamma opNoiseSmooth opSize"+outputs)
	add("texture", modifier+"opMode opInstanceMode points opValue opRotation opFrequency opIterations raster opCornerRadius opSize opSelfMask opDetailError opMaxEdge opReachUp opReachDown opBlendSoftness opTextureComponent opAlphaCoverage opAlphaLabel opAlphaComponent"+outputs)
	add("spline", modifier+"opValue opMode opSegments points opPathLabel opRimOnly"+outputs+projection)
	add("splineRemesh", modifier+density+" opSegments points opPathLabel opRimOnly opPathShape opReachUp opReachDown")
	add("remesh", modifier+density+" opSize opRotation")
	add("patch", modifier+"opRotation opMode opValue opOuterValue opCosineWeight points"+outputs+projection)
	add("lattice", modifier+"opNormal opRotation points opSize opCageX opCageY opCageZ opMode")
	add("boolean", transform+" opCenter opSize opRadius opMode opCutter opSegments source opEmbedding opSplitCaps opOperatorPadding opPreSimplify opUseWinding opTargetWinding opToolWinding opCutterLocalBounds opCutterWorldBounds opHideCutterWire opCutterSolid opWeightSource opChannel opValue outputs")

	modes := map[string]string{
		"water":  "river lake ocean",
		"sphere": "latLong box", "plane": "rectangle rounded", "disc": "disc punctured", "stairs": "linear floating curved spiral",
		"paint":          "brush smooth triangle flood section fill lasso erase floodBrush",
		"vertexPaint":    "brush smooth triangle flood section fill lasso soften eraseColor paintAll eraseAll fillBlack fillWhite blendSeams fillChannels invertChannels copyChannels swapChannels copyWeight",
		"editAttributes": "all section", "pattern": "linear grid radial",
		"merge": "merge weld pair pairWeld", "stitch": "weld fill bridge span weldSpan",
		"expand": "extend mirror span local localSpan", "boolean": "trim add subtract",
		"drawSpline": "open closed curve closedCurve",
		"split":      "brush triangle component section invert",
		"pivot":      "custom center bottom top left right front back origin",
		"transform":  "full nonuniform none",
		"texture":    "add min max replace instances", "noise": "fbm ridged billow sine",
		"mesh": "axis normal closest instances", "brush": "normal axis closest", "lattice": "linear cubic",
		"spline": "open closed curve closedCurve", "splineRemesh": "open closed curve closedCurve smooth remesh simplify",
		"remesh": "tessellate smooth remesh simplify", "patch": "height instances weight",
	}
	var controls, choices int
	for _, tool := range Tools() {
		id := tool.ID
		expected, got := strings.Fields(want[id]), ToolControls(id)
		switch id {
		case "paint", "vertexPaint", "paintSmooth", "paintErase":
			expected = append(expected, "brushIsolate")
		}
		delete(want, id)
		slices.Sort(expected)
		slices.Sort(got)
		if !slices.Equal(expected, got) {
			t.Errorf("%s controls: got %v, want %v", id, got, expected)
		}
		options := ToolChoices(id, "opMode")
		if !slices.Equal(options, strings.Fields(modes[id])) {
			t.Errorf("%s modes: got %v, want %s", id, options, modes[id])
		}
		controls += len(got)
		choices += len(options)
	}
	if len(want) > 0 {
		t.Fatalf("missing tools %v", slices.Sorted(maps.Keys(want)))
	}
	t.Logf("%d tools, %d control bindings, %d modes", len(Tools()), controls, choices)
}

func TestTerrainConditionalControls(t *testing.T) {
	options := map[string]string{
		"opShapePivot":         "center base top",
		"opShapeGroups":        "shape face quad",
		"opPatternSpacing":     "delta count step packed",
		"opPatternAxis":        "x y z",
		"opPatternPlane":       "xz xy yz",
		"opPatternRowSpacing":  "count step packed",
		"opPatternElements":    "all each random",
		"opPatternOutput":      "sections combined",
		"brushAction":          "fill add rename copy delete invert normalize pack height slope unpack addUV duplicateUV restoreUV deleteUV clearUV captureGroups restoreGroups",
		"brushSecondary":       "restore erase soften smooth",
		"brushSymmetry":        "off auto x y z",
		"brushColorBlend":      "lerp mix multiply",
		"brushVisibility":      "none frontFacing unoccluded",
		"brushSourceComponent": "r g b a",
		"brushTargetComponent": "g r b a",
		"brushSide":            "both raise lower",
		"brushProfile":         "smooth linear tip sphere",
		"brushStroke":          "spacing airbrush dots",
		"brushMoveAxis":        "xyz x y z xy xz yz",
		"brushFilter":          "none component section",
		"opCutter":             "box cylinder sphere capsule",
		"opDrawMode":           "click freehand tangent",
		"opPathTarget":         "terrain ground plane",
		"opPlacement":          "scene ground origin",
		"opOffsetAlong":        "up normal direction",
		"opFrameUp":            "normal previous world",
		"opHeightBlend":        "set raise lower",
		"opWeightBlend":        "set add min max",
		"opEmbedding":          "intersecting inside outside",
		"opCutterSolid":        "never muted always",
		"opPathShape":          "inherit open closed curve closedCurve",
		"opBoundary":           "split fixed free",
		"opSmoothing":          "tangent uniform inverseLength",
	}
	for _, tool := range Tools() {
		union := map[string]bool{}
		active := ToolControls(tool.ID)
		base := DefaultOperation(tool.ID)
		for field, expected := range options {
			if field == "brushProfile" && IsBrush(tool.ID) {
				expected += " inverse round boxSmooth boxLinear boxInverse boxRound"
			}
			if slices.Contains(active, field) && !slices.Equal(ToolChoices(tool.ID, field), strings.Fields(expected)) {
				t.Errorf("%s choices for %s should be %s", tool.ID, field, expected)
			}
		}
		check := func(op Operation) {
			for _, field := range VisibleToolControls(op) {
				union[field] = true
			}
		}
		check(base)
		if IsBrush(tool.ID) {
			for _, mode := range ToolChoices(tool.ID, "brushStroke") {
				op := base
				op.Brush.Stroke = mode
				check(op)
			}
		}
		if tool.ID == "pattern" {
			for _, mode := range ToolChoices(tool.ID, "opMode") {
				op := base
				op.Mode, op.PatternSpacing = mode, "count"
				op.PatternMove, op.PatternRotate, op.PatternResize, op.PatternProject = true, true, true, true
				op.PatternElements = "random"
				check(op)
				op.PatternSpacing, op.PatternRowSpacing = "step", "step"
				check(op)
				op.PatternSpacing = "packed"
				check(op)
				op.PatternSpacing = "delta"
				check(op)
			}
		}
		if tool.ID == "vertexPaint" {
			op := base
			op.Brush.Visibility = "unoccluded"
			check(op)
		}
		aux := base
		aux.AlignNormal, aux.SnapBoundary, aux.FitSurface = true, true, true
		aux.PathTarget, aux.DrawMode, aux.OffsetAlong = "plane", "freehand", "direction"
		aux.AlphaLabel = "Coverage"
		check(aux)
		for _, mode := range append(ToolChoices(tool.ID, "opMode"), "") {
			op := base
			op.Mode = mode
			check(op)
			op.Source = &Mesh{}
			check(op)
		}
		for _, action := range ToolChoices(tool.ID, "brushAction") {
			op := base
			op.Brush.Action = action
			check(op)
		}
		base.Cutter, base.Radius, base.SectionsX, base.SectionsZ, base.Iterations = "cylinder", 0, 0, 0, 1
		check(base)
		for _, field := range active {
			if !union[field] {
				t.Errorf("%s control %s was never accessible", tool.ID, field)
			}
		}
	}
	for _, tc := range []struct {
		op         Operation
		show, hide string
	}{
		{Operation{Tool: "paint", Mode: "lasso"}, "opNormal points opValue", "opRadius opFalloff raster brushHitFace"},
		{Operation{Tool: "vertexPaint", Mode: "smooth"}, "opIterations brushChannels", "opNormal opColor"},
		{Operation{Tool: "attribute", Brush: BrushOptions{Action: "pack"}}, "brushChannels", "opStrength opValue brushName"},
		{Operation{Tool: "boolean", Size: matrix.Vec3One()}, "opCutter opSize", "opRadius opSegments opDelta opEmbedding opSplitCaps opWeightSource opChannel opValue outputs"},
		{Operation{Tool: "boolean", Mode: "subtract"}, "opEmbedding opSplitCaps opWeightSource opChannel opValue outputs", "opDelta"},
		{Operation{Tool: "boolean", Source: &Mesh{}}, "opDelta opRotation opScale", "opSize opRadius opCenter opCutter"},
		{Operation{Tool: "merge", Mode: "pair", Source: &Mesh{}}, "opSectionsX opOtherSection", "opValue"},
		{Operation{Tool: "lattice", Points: make([]matrix.Vec3, 8)}, "points", "opNormal"},
		{Operation{Tool: "noise", Channel: "grass"}, "opChannel", "opNormal"},
		{Operation{Tool: "texture", Channel: "grass"}, "opIterations opMode", "opValue opFrequency"},
		{Operation{Tool: "texture", Channel: "grass", Iterations: 1}, "opFrequency opValue opMode", "points opInstanceMode"},
	} {
		visible := VisibleToolControls(tc.op)
		for _, field := range strings.Fields(tc.show + " " + tc.hide) {
			if slices.Contains(visible, field) != slices.Contains(strings.Fields(tc.show), field) {
				t.Errorf("%s mode %q: incorrect visibility of %s in %v", tc.op.Tool, tc.op.Mode, field, visible)
			}
		}
	}
}
