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
	}
	if toolGroup(id) == "Shapes" {
		op.Size = matrix.Vec3{5, 5, 5}
		op.Segments = 24
	}
	switch id {
	case "heightmap", "rectangle":
		op.Size = matrix.Vec3{64, 12, 64}
		op.Segments = 96
	case "expand", "duplicate", "pattern":
		op.Delta = matrix.Vec3{8, 0, 0}
		op.Radius = 0
	case "split":
		op.Normal = matrix.Vec3Right()
	case "editAttributes":
		op.Mode = "all"
	case "boolean":
		op.Segments = 16
	case "merge":
		op.OtherSection = 1
	case "resection":
		op.SectionsX, op.SectionsZ = 2, 2
	case "stairs":
		op.Segments = 8
	case "move", "pull", "pullSharp":
		op.Delta = matrix.Vec3Up()
	case "vertexPaint":
		op.Color = matrix.Color{.28, .62, .22, 1}
		op.Brush.Channels = "rgba"
	case "paint", "paintSmooth", "paintErase", "attribute":
		op.Channel = "Grass"
		op.Value = 1
	case "noise":
		op.Iterations = 4
		op.Frequency = .15
		op.Strength = 3
		op.Radius = 0
	case "texture":
		op.Strength = 5
		op.Radius = 16
		op.Iterations = 0
	case "remesh":
		op.Radius = 0
	case "patch":
		op.Center[1] = 1
	}
	return op
}

// ToolChoices lists options for a select control. First is the default.
func ToolChoices(tool, id string) []string {
	switch id {
	case "opCutter":
		return []string{"box", "cylinder", "sphere", "capsule"}
	case "layerBlend":
		return []string{"normal", "raise", "lower"}
	case "brushProfile":
		return []string{"smooth", "linear", "tip", "sphere"}
	case "brushSide":
		return []string{"both", "raise", "lower"}
	case "brushAction":
		return []string{"fill", "add", "rename", "copy", "delete", "invert", "normalize", "pack", "height", "slope"}
	case "opMode":
	default:
		return nil
	}
	switch tool {
	case "editAttributes":
		return []string{"all", "section"}
	case "paint", "vertexPaint":
		return []string{"brush", "smooth", "triangle", "flood", "section", "fill", "lasso"}
	case "pattern":
		return []string{"linear", "grid", "radial"}
	case "boolean":
		return []string{"trim", "add", "subtract"}
	case "noise":
		return []string{"fbm", "ridged", "billow"}
	case "texture":
		return []string{"add", "min", "max", "replace"}
	case "spline":
		return []string{"open", "closed", "curve", "closedCurve"}
	case "splineRemesh":
		return []string{"open", "closed", "curve", "closedCurve", "smooth", "remesh"}
	case "remesh":
		return []string{"tessellate", "smooth", "remesh"}
	case "merge":
		return []string{"merge", "weld", "pair", "pairWeld"}
	case "stitch":
		return []string{"weld", "fill", "bridge", "span"}
	case "expand":
		return []string{"extend", "mirror", "span"}
	}
	return nil
}

// ToolControls lists the complete set of controls for a tool, including
// controls that appear only for certain modes, assets or brush actions.
func ToolControls(id string) []string {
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
		return strings.Fields("opLabel opChannel opValue opStrength brushAction brushName brushChannels")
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
			fields += "opMode opColor brushChannels opIterations opNormal"
		case "paint":
			fields += "opMode opValue opChannel opIterations opNormal"
		case "paintSmooth":
			fields += "opChannel opIterations"
		case "paintErase":
			fields += "opChannel"
		case "sculptMax":
			fields += "opNormal opValue"
		case "offset", "sculptView", "pinch", "twist":
			fields += "opNormal"
		}
		return strings.Fields(fields)
	}
	var fields string
	switch id {
	case "rectangle", "heightmap":
		fields = "opSize opSegments opSegmentsX opSegmentsZ opRotation opCenter" + partition
		if id == "heightmap" {
			fields += " raster"
		}
	case "box":
		fields = "opSize opCenter opRotation" + partition
	case "plane":
		fields = "opSize opSegments opSegmentsX opSegmentsZ opRotation opCenter" + partition
	case "convert", "merge", "duplicate", "transform", "pattern":
		fields = "opDelta opRotation opScale"
		if id != "transform" {
			fields += " source"
		}
		if id == "pattern" {
			fields += " opMode opSegments opCenter opIterations"
		}
		if id == "convert" || id == "merge" {
			fields += partition
		}
		if id == "merge" {
			fields += " opMode opValue opSection opOtherSection"
		}
	case "expand":
		fields = "opDelta opMode opIterations opRadius opCenter opValue"
	case "split":
		fields = "opCenter opNormal opRadius opSection"
	case "stitch":
		fields = "opMode opCenter opValue source opDelta opRotation opScale" + partition
	case "resection":
		fields = "opSegments" + partition
	case "pivot":
		fields = "opCenter"
	case "editAttributes":
		fields = "opMode opSection"
	default:
		if toolGroup(id) == "Shapes" {
			return strings.Fields("opLabel opCenter opSize opRotation opSegments" + partition)
		}
		fields = "opCenter opRadius opStrength opFalloff opMask "
		switch id {
		case "noise":
			fields += "opSeed opIterations opFrequency opMode opRotation opNormal opChannel"
		case "texture":
			fields += "opMode opValue opRotation opChannel opIterations opFrequency raster"
		case "mesh", "brush":
			fields += "opNormal opChannel opDelta opRotation opScale source"
		case "lattice":
			fields += "opNormal opRotation points"
		case "patch":
			fields += "opChannel opRotation"
		case "spline":
			fields += "points opMode opChannel opSegments opValue"
		case "splineRemesh":
			fields += "points opMode opIterations opFrequency opSegments"
		case "remesh":
			fields += "opIterations opFrequency opMode"
		case "boolean":
			fields = "opCenter opSize opRotation opRadius opMode opCutter opDelta opScale opSegments source"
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
		}
	case "paint", "vertexPaint":
		stamp := mode == "" || mode == "brush" || mode == "smooth"
		switch field {
		case "opIterations":
			return mode == "smooth", "Smooth mode"
		case "opColor", "opValue":
			return mode != "smooth", "Any mode except smooth"
		case "opNormal":
			return mode == "lasso", "Lasso mode"
		case "opRadius", "opFalloff", "brushConnected", "brushProfile", "raster":
			return stamp, "Brush or smooth mode"
		case "brushHitFace":
			return mode != "fill" && mode != "lasso", "Brush, smooth, triangle, section or flood mode"
		case "opCenter":
			return mode != "fill", "Any mode except fill"
		case "points":
			return stamp || mode == "lasso", "Brush, smooth or lasso mode"
		}
	case "boolean":
		switch field {
		case "opCenter", "opSize", "opCutter":
			return op.Source == nil, "Built-in cutter"
		case "opRadius":
			return op.Source == nil && op.Size == (matrix.Vec3{}), "Built-in cutter with zero size"
		case "opSegments":
			return op.Source == nil && op.Cutter != "" && op.Cutter != "box", "Built-in cylinder, sphere or capsule"
		case "opDelta", "opScale":
			return op.Source != nil, "Mesh source"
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
			if op.Tool == "merge" {
				return mode == "weld" || mode == "pairWeld", "Weld or pairWeld mode"
			}
			return mode == "" || mode == "weld" || mode == "span", "Weld or span mode"
		case "opCenter":
			if op.Tool == "stitch" {
				return mode == "fill" || mode == "bridge" || mode == "span", "Fill, bridge or span mode"
			}
		}
	case "expand":
		switch field {
		case "opValue":
			return mode == "mirror" || mode == "span", "Mirror or span mode"
		case "opCenter", "opRadius", "opIterations":
			return mode != "mirror", "Extend or span mode"
		}
	case "split":
		if field == "opNormal" {
			return op.Radius <= 0, "Plane split with zero radius"
		}
	case "resection":
		if field == "opSegments" {
			return op.SectionsX == 0 && op.SectionsY == 0 && op.SectionsZ == 0 && op.MaxTriangles == 0, "All section counts and face limit are zero"
		}
	case "pattern":
		switch field {
		case "opCenter":
			return mode == "radial", "Radial mode"
		case "opSegments":
			return mode == "grid", "Grid mode"
		}
	case "editAttributes":
		if field == "opSection" {
			return mode == "section", "Section mode"
		}
	case "spline", "splineRemesh", "remesh":
		switch field {
		case "opSegments":
			return mode == "curve" || mode == "closedCurve", "Curve or closedCurve mode"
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
			return op.Channel == "", "Displacement without a channel"
		}
	case "texture":
		switch field {
		case "opFrequency":
			return op.Iterations > 0, "Positive refinement iterations"
		case "opMode":
			return op.Channel == "", "Displacement without a channel"
		case "opValue":
			return op.Channel == "" || op.Iterations > 0, "Displacement or adaptive refinement"
		}
	}
	return true, ""
}

// ToolInstruction supplies guidance next to the selected workspace tool.
func ToolInstruction(id string) string {
	switch id {
	case "rectangle":
		return "Set width and depth with X and Z. Apply adds a new section."
	case "heightmap":
		return "Load a height image. Y sets the elevation range. Set segments to 0 for native resolution."
	case "stitch":
		return "Weld uses Target as tolerance. Fill caps a hole. Bridge joins loops. Span joins edges using Target as a turn angle."
	case "expand":
		return "Translate boundary edges. Span follows the nearest edge until the turn exceeds Target in degrees."
	case "pattern":
		return "Iterations sets copies. Translation sets spacing or the radius vector. Segments sets grid columns."
	case "split":
		return "Drag to assign faces to a section. Set Radius to zero to split by a plane through Center."
	case "resection":
		return "Set section counts or a per-section face limit. With all four at zero, Segments sets the X and Z divisions, defaulting to two."
	case "editAttributes":
		return "Smooth normals across coincident vertices while keeping split UVs and paint. Click a face to limit smoothing to its section."
	case "spline":
		return "Click to add, Ctrl-drag to move, Shift-click to remove. Target sets depth. Radius and falloff shape banks. Channel paints submerged areas."
	case "splineRemesh":
		return "Click to add points, Ctrl-drag to move and Shift-click to remove. Enter coordinates with Center and Add point."
	case "lattice":
		return "Edit corners starts with eight local XYZ offsets. Clear returns to the default bend."
	case "noise":
		return "Radius 0 affects the whole mesh. Click the surface for a local center."
	case "remesh":
		return "Click for center. Radius 0 covers the mesh. Tessellate splits edges longer than Target edge. Remesh also collapses short edges."
	case "attribute":
		return "Manage weight channels. Height and Slope start at Target. Strength sets the transition width. Pack writes into vertex colors."
	case "paint":
		return "Paint a named weight channel for masking, modifiers and foliage."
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
