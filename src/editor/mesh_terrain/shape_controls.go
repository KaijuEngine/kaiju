package mesh_terrain

import "kaijuengine.com/matrix"

// Set explicit dimensions only when starting a new primitive. Serialized
// operations with zero fields still use their original automatic proportions.
// Distances are in metres and the vertical axis is Y.
func setPrimitiveDefaults(op *Operation) {
	op.ShapeVersion = 1
	op.Size = matrix.Vec3One()
	op.Placement, op.AlignNormal = "scene", true
	op.ShapeUVScale, op.ShapeGroups = 1, "quad"
	if op.Tool != "plane" && op.Tool != "disc" {
		op.ShapePivot = "base"
	}
	op.Segments = 16
	switch op.Tool {
	case "box":
		op.SegmentsX, op.SegmentsY, op.SegmentsZ = 1, 1, 1
	case "sphere":
		op.Mode, op.ShapeGroups = "box", "face"
		op.ShapeRadius, op.ShapeSlices = .5, 16
	case "cylinder", "cone":
		op.ShapeRadius, op.Size[1], op.SegmentsY = .5, 2, 1
	case "capsule":
		op.ShapeRadius, op.ShapeLength = .25, .5
		op.ShapeSlices, op.SegmentsY = 8, 1
	case "torus":
		op.ShapeRadius, op.ShapeMinorRadius, op.ShapeSlices = .5, .25, 16
	case "plane":
		op.Mode, op.Segments = "rectangle", 1
		op.ShapeRadius, op.ShapeSlices = .25, 16
	case "disc":
		op.Mode, op.ShapeRadius = "disc", .5
		op.ShapeMinorRadius, op.ShapeSlices = .25, 1
	case "arrow":
		op.ShapeRadius, op.ShapeLength = .2, 2
		op.ShapeMinorRadius, op.ShapeHeadLength, op.SegmentsY = .6, 1.2, 1
	case "stairs":
		op.Mode, op.Segments = "linear", 8
		op.ShapeStep = matrix.Vec3{1.5, .2, .3}
		op.ShapeRadius, op.ShapeAngle = 1.5, 90
	}
}

// ShapeLabel disambiguates shared values without changing the serialized keys.
func (f ToolField) ShapeLabel(tool string) string {
	switch f.ID {
	case "opShapeRadius":
		switch tool {
		case "torus":
			return "Major radius"
		case "arrow":
			return "Shaft radius"
		case "stairs":
			return "Inner radius"
		case "plane":
			return "Corner radius"
		}
	case "opShapeMinorRadius":
		switch tool {
		case "torus":
			return "Tube radius"
		case "arrow":
			return "Head radius"
		case "disc":
			return "Hole radius"
		}
	case "opShapeLength":
		if tool == "arrow" {
			return "Shaft length"
		}
		return "Cylinder length"
	case "opShapeSlices":
		switch tool {
		case "torus":
			return "Tube slices"
		case "capsule":
			return "Cap slices"
		case "sphere":
			return "Latitudes"
		case "plane":
			return "Corner slices"
		case "disc":
			return "Radial cells"
		}
	case "opSegments":
		switch tool {
		case "stairs":
			return "Step count"
		case "capsule", "cylinder", "cone", "disc", "arrow":
			return "Radial sides"
		case "torus":
			return "Major slices"
		case "pattern":
			return "Grid columns"
		}
	}
	return f.Label
}

func shapeControls(tool string) string {
	const turned = "opSegments opShapeRadius "
	switch tool {
	case "box":
		return "opSegmentsX opSegmentsY opSegmentsZ"
	case "plane":
		return "opSegments opSegmentsX opSegmentsZ opMode opShapeRadius opShapeSlices opShapeExpand"
	case "sphere":
		return turned + "opMode opShapeSlices"
	case "cone", "cylinder":
		return turned + "opSegmentsY"
	case "capsule":
		return turned + "opSegmentsY opShapeSlices opShapeLength"
	case "disc":
		return turned + "opMode opShapeSlices opShapeMinorRadius"
	case "torus":
		return turned + "opShapeSlices opShapeMinorRadius"
	case "arrow":
		return turned + "opSegmentsY opShapeLength opShapeMinorRadius opShapeHeadLength"
	case "stairs":
		return "opSegments opMode opShapeStep opShapeRadius opShapeAngle"
	}
	return ""
}

func shapeControlVisible(op Operation, field string) (bool, string) {
	scene := op.Placement == "" || op.Placement == "scene"
	switch field {
	case "opCenter":
		return op.Placement != "origin", "Ground or scene placement"
	case "opAlignNormal":
		return scene, "Scene placement"
	case "opNormal":
		return scene && op.AlignNormal, "Scene placement aligned to normal"
	case "opShapePivot":
		// The top and base of flat primitives coincide with the center.
		return op.Tool != "plane" && op.Tool != "disc", "Solid primitive"
	}
	switch op.Tool {
	case "sphere":
		if field == "opShapeSlices" {
			return op.Mode != "box", "Latitude/longitude sphere"
		}
	case "plane":
		switch field {
		case "opShapeExpand", "opShapeRadius", "opShapeSlices":
			return op.Mode == "rounded", "Rounded rectangle"
		}
	case "disc":
		if field == "opShapeMinorRadius" {
			return op.Mode == "punctured", "Punctured disc"
		}
	case "stairs":
		if field == "opShapeAngle" || field == "opShapeRadius" {
			return op.Mode == "curved" || op.Mode == "spiral", "Curved or spiral stairs"
		}
	}
	return true, ""
}

func patternControlVisible(op Operation, field string) (bool, string) {
	placed := op.PatternSpacing != "" && op.PatternSpacing != "delta"
	grid, radial := op.Mode == "grid", op.Mode == "radial"
	switch field {
	case "opMode", "opLabel", "source", "opDelta", "opRotation", "opScale", "opPatternSpacing":
		return true, ""
	case "opCenter":
		return placed || radial, "Radial or non-delta spacing"
	case "opSegments":
		return !placed && grid, "Grid with delta spacing"
	case "opIterations":
		return !placed || op.PatternSpacing == "count", "Delta or count spacing"
	case "opPatternAxis":
		return placed && !grid && !radial, "Line with non-delta spacing"
	case "opPatternPlane":
		return placed && (grid || radial), "Grid or circle with non-delta spacing"
	case "opPatternExtent", "opPatternCentered":
		return placed && !radial, "Line or grid with non-delta spacing"
	case "opPatternStep":
		return op.PatternSpacing == "step", "Step spacing"
	case "opPatternRowExtent", "opPatternRowsCentered", "opPatternRowSpacing":
		return placed && grid, "Grid with non-delta spacing"
	case "opPatternRows":
		return placed && grid && (op.PatternRowSpacing == "" || op.PatternRowSpacing == "count"), "Grid with row count and non-delta spacing"
	case "opPatternRowStep":
		return placed && grid && op.PatternRowSpacing == "step", "Grid with row step and non-delta spacing"
	case "opPatternRadius", "opPatternStart", "opPatternEnd", "opPatternShift", "opPatternOriented":
		return placed && radial, "Circle with non-delta spacing"
	case "opPatternPadding", "opPatternIgnoreTransform", "opPatternShowBounds":
		return placed && (op.PatternSpacing == "packed" || grid && op.PatternRowSpacing == "packed"), "Packed spacing on either axis"
	case "opPatternOffset":
		return placed && op.PatternProject, "Project down enabled with non-delta spacing"
	case "opPatternRelative":
		return placed && (op.PatternElements == "each" || op.PatternElements == "random"), "Per-section elements with non-delta spacing"
	case "opPatternEndRotation":
		return placed && op.PatternRotate, "Rotation interpolation with non-delta spacing"
	case "opPatternEndDelta":
		return placed && op.PatternMove, "Offset interpolation with non-delta spacing"
	case "opPatternEndScale":
		return placed && op.PatternResize, "Scale interpolation with non-delta spacing"
	case "opPatternHide":
		return placed && op.Source == nil, "Terrain as source with non-delta spacing"
	}
	return placed, "Non-delta spacing"
}
