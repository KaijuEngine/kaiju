package mesh_terrain_workspace

import (
	"fmt"
	"slices"
	"strings"

	terrain "kaijuengine.com/editor/mesh_terrain"
	"kaijuengine.com/matrix"
)

type palette struct {
	Name string
	Rows [][]terrain.Tool
}

var groups = []string{"Create", "Edit", "Shapes", "Sculpt", "Paint", "Modifiers", "Foliage"}

func layout() map[string]any {
	var palettes []palette
	for _, name := range groups {
		var tools []terrain.Tool
		for _, t := range terrain.Tools() {
			if t.Group == name {
				tools = append(tools, t)
			}
		}
		p := palette{Name: name}
		for row := range slices.Chunk(tools, 2) {
			p.Rows = append(p.Rows, row)
		}
		palettes = append(palettes, p)
	}
	return map[string]any{"Groups": palettes, "Document": documentFields, "Layer": layerFields, "Species": speciesFields, "Tool": toolFields}
}

func tool(id string) terrain.Tool {
	for _, t := range terrain.Tools() {
		if t.ID == id {
			return t
		}
	}
	if id == "inspect" {
		return terrain.Tool{Group: "Edit", ID: id, Name: "Mesh Inspector"}
	}
	return terrain.Tool{Group: "Foliage", ID: "foliage", Name: "Foliage"}
}

func defaultOperation(id string) terrain.Operation {
	op := terrain.Operation{Tool: id, Normal: matrix.Vec3Up(), Radius: 5, Falloff: .7, Strength: 1, Iterations: 1, Scale: matrix.Vec3One()}
	if terrain.IsBrush(id) {
		op.Strength = .4
	}
	if tool(id).Group == "Shapes" {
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

func choices(tool, id string) []string {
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

func controls(id string) []string {
	if id == "attribute" {
		return strings.Fields("opChannel opValue opStrength brushAction brushName brushChannels")
	}
	if terrain.IsBrush(id) {
		fields := "opCenter opStrength opRadius opFalloff opMask brushConnected brushInvertMask brushProfile raster "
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
			fields += "opMode opColor brushChannels opIterations"
		case "paint":
			fields += "opMode opValue opChannel opIterations"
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
		fields = "opSize opSegments opSegmentsX opSegmentsZ opRotation opCenter opSectionsX opSectionsY opSectionsZ opMaxTriangles"
		if id == "heightmap" {
			fields += " raster"
		}
	case "box":
		fields = "opSize opCenter opRotation"
	case "plane":
		fields = "opSize opSegments opSegmentsX opSegmentsZ opRotation opCenter"
	case "convert", "merge", "duplicate", "transform", "pattern":
		fields = "opDelta opRotation opScale"
		if id != "transform" {
			fields += " source"
		}
		if id == "pattern" {
			fields += " opMode opSegments opCenter opIterations"
		}
		if id == "convert" {
			fields += " opSectionsX opSectionsY opSectionsZ opMaxTriangles"
		}
		if id == "merge" {
			fields += " opMode opValue opSection opOtherSection"
		}
	case "expand":
		fields = "opDelta opMode opIterations opRadius opCenter opValue"
	case "split":
		fields = "opCenter opNormal opRadius opSection"
	case "stitch":
		fields = "opMode opCenter opValue source opDelta opRotation opScale"
	case "resection":
		fields = "opSectionsX opSectionsY opSectionsZ opMaxTriangles"
	case "pivot":
		fields = "opCenter"
	case "editAttributes":
		fields = "opMode"
	case "inspect":
		return nil
	case "foliage":
		fields = "opRadius opStrength"
	default:
		if tool(id).Group == "Shapes" {
			return strings.Fields("opCenter opSize opRotation opSegments")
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
			fields = "opCenter opSize opRotation opRadius opMode opCutter source"
		}
	}
	return strings.Fields(fields)
}

func (w *Workspace) selectGroup(name string) {
	if name == "Foliage" {
		w.selectTool("foliage")
		return
	}
	for _, t := range terrain.Tools() {
		if t.Group == name {
			w.selectTool(t.ID)
			return
		}
	}
}

func (w *Workspace) selectTool(id string) {
	w.cancelTrial()
	previous := w.op
	w.op = defaultOperation(id)
	if id == "foliage" {
		w.el("foliageMode").UI.ToSelect().PickOptionWithoutEvent(0)
		w.chooseFoliage("scatter")
	}
	if terrain.IsBrush(id) && terrain.IsBrush(previous.Tool) {
		w.op.Radius, w.op.Strength, w.op.Falloff = previous.Radius, previous.Strength, previous.Falloff
		w.op.Mask, w.op.Brush.Profile, w.op.Brush.Connected = previous.Mask, previous.Brush.Profile, previous.Brush.Connected
		if previous.Channel != "" && w.op.Channel != "" {
			w.op.Channel = previous.Channel
		}
	}
	w.showTool()
	w.el("tools").UI.ToPanel().SetScrollY(0)
	w.view.refresh()
}

func instruction(id string) string {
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
	case "editAttributes":
		return "Smooth normals across coincident vertices while keeping split UVs and paint. Click a face to limit smoothing to its section."
	case "spline":
		return "Click to add, Ctrl-drag to move, Shift-click to remove. Target sets depth. Radius and falloff shape banks. Channel paints submerged areas."
	case "splineRemesh":
		return "Click to add points, Ctrl-drag to move and Shift-click to remove. Enter coordinates with Center and Add point."
	case "lattice":
		return "Use the default bend or add eight XYZ offsets in X, then Y, then Z order."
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
		return "Hover faces to inspect them. Cycle the viewport mode to inspect channels and sections."
	case "boolean":
		return "Subtract carves caves. Trim opens holes. Click to position. Set Size XYZ or leave all three at zero to use Radius."
	case "convert":
		return "Choose a mesh in Content. Its geometry is stored with this operation."
	case "merge":
		return "Group all faces into one section. Choose a source to merge another mesh."
	}
	if terrain.IsBrush(id) {
		return "Drag to brush. Ctrl reverses the brush. Shift smooths. Apply stamps at Center."
	}
	return "Apply appends a new operation to the active layer. Update replaces the selected operation."
}

func (w *Workspace) showTool() {
	t := tool(w.op.Tool)
	for _, name := range groups {
		w.highlight("tab"+name, name == t.Group)
		w.show("palette"+name, name == t.Group, "group")
	}
	for _, entry := range terrain.Tools() {
		w.highlight("tool"+entry.ID, entry.ID == t.ID)
	}
	w.highlight("toolinspect", t.ID == "inspect")
	w.label("toolName", t.Name)
	w.label("help", instruction(t.ID))
	visible := controls(t.ID)
	switch t.ID {
	case "boolean":
		if w.op.Source != nil {
			visible = strings.Fields("opMode opDelta opRotation opScale source")
			w.label("help", "Use a closed mesh. Click to place its pivot. Clear the source to use a built-in cutter.")
		} else if w.op.Cutter != "" && w.op.Cutter != "box" {
			visible = append(visible, "opSegments")
		}
	case "remesh", "splineRemesh":
		if w.op.Mode != "smooth" && w.op.Mode != "remesh" {
			visible = slices.DeleteFunc(visible, func(id string) bool { return id == "opStrength" })
		}
		w.label("labelopFrequency", "Target edge")
	case "texture":
		w.label("labelopFrequency", "Target edge")
	case "noise":
		w.label("labelopFrequency", "Frequency")
	}
	if t.ID == "editAttributes" && w.op.Mode == "section" {
		visible = append(visible, "opSection")
	}
	if w.op.Mode == "lasso" {
		visible = append(visible, "points", "opNormal")
	}
	var active []field
	for _, f := range toolFields {
		show := slices.Contains(visible, f.ID)
		w.show("row"+f.ID, show, "propertyRow")
		if show {
			active = append(active, f)
		}
	}
	w.fillFields(active, &w.op)
	for _, id := range []string{"source", "raster", "points"} {
		w.show(id+"Panel", slices.Contains(visible, id), "group")
	}
	w.show("foliagePanel", t.ID == "foliage", "group")
	w.show("inspection", t.ID == "inspect", "group")
	w.show("applyPanel", t.ID != "inspect" && t.ID != "foliage", "propertyRow")
	image := "Load image"
	if r := w.op.Raster; r != nil {
		image = fmt.Sprintf("%d × %d", r.Width, r.Height)
	}
	w.label("raster", image)
	src := "Pick mesh"
	if m := w.op.Source; m != nil {
		src = fmt.Sprintf("%d faces", len(m.Indices)/3)
	}
	w.label("source", src)
	w.label("pointCount", fmt.Sprintf("%d points", len(w.op.Points)))
	if t.ID == "inspect" {
		w.inspectMesh()
	}
}

func (w *Workspace) point(action string) {
	op := &w.op
	switch action {
	case "add":
		op.Points = append(slices.Clone(op.Points), op.Center)
	case "remove":
		if n := len(op.Points); n > 0 {
			op.Points = op.Points[:n-1]
		}
	case "clear":
		op.Points = nil
	}
	w.showTool()
	if w.preview != nil {
		w.refreshTrial()
	} else {
		w.view.refresh()
	}
}

func appendTool(s *terrain.Session, op terrain.Operation) error {
	if len(s.Mesh.Indices) == 0 {
		return s.ApplyBase(op)
	}
	return s.Apply(op)
}

func (w *Workspace) apply() {
	if w.preview != nil && w.previewReplace {
		w.operationAction("update")
		return
	}
	if w.op.Tool == "inspect" || w.op.Tool == "foliage" {
		return
	}
	s := w.session
	initial := len(s.Mesh.Indices) == 0
	if err := appendTool(s, w.op); err != nil {
		w.status(err.Error())
		return
	}
	w.operation = -1
	if initial && len(s.Mesh.Indices) > 0 {
		w.view.frame()
		w.selectTool("offset")
		w.status("Created terrain. Drag to sculpt the new layer.")
	} else {
		w.status("Added " + tool(w.op.Tool).Name + ".")
	}
	w.changed()
}
