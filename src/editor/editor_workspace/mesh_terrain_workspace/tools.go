package mesh_terrain_workspace

import (
	"fmt"
	"slices"
	"strings"

	terrain "kaijuengine.com/editor/mesh_terrain"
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

func defaultOperation(id string) terrain.Operation { return terrain.DefaultOperation(id) }

func choices(tool, id string) []string { return terrain.ToolChoices(tool, id) }

func controls(id string) []string { return terrain.ToolControls(id) }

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
	if w.proposal == nil {
		w.cancelTrial()
	}
	w.pointIndex, w.loaded = 0, false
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

func instruction(id string) string { return terrain.ToolInstruction(id) }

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
	if t.ID != "inspect" && t.ID != "foliage" {
		visible = append(visible, "opLabel")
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
	w.show("applyPanel", w.proposal == nil && t.ID != "inspect" && t.ID != "foliage", "propertyRow")
	image := "Load image"
	if r := w.op.Raster; r != nil {
		image = fmt.Sprintf("%d × %d", r.Width, r.Height)
	}
	w.label("raster", image)
	src := "Pick mesh"
	if m := w.op.Source; m != nil {
		src = fmt.Sprintf("%d faces", len(m.Indices)/3)
		w.el("source").Parent.Value().SetAttribute("title", fmt.Sprintf("Snapshot of %d vertices, %d faces, pivot %v. Pick another mesh to replace it.", len(m.Positions), len(m.Indices)/3, m.Pivot))
	} else {
		w.el("source").Parent.Value().SetAttribute("title", "Capture a mesh from Content. The snapshot is independent of later source edits.")
	}
	w.label("source", src)
	if slices.Contains(visible, "points") {
		w.showPoints()
	}
	if t.ID == "inspect" {
		w.inspectMesh()
	}
}

func appendTool(s *terrain.Session, op terrain.Operation) error {
	if len(s.Mesh.Indices) == 0 {
		return s.ApplyBase(op)
	}
	return s.Apply(op)
}

func (w *Workspace) apply() {
	if w.proposal != nil {
		w.status("Accept or discard the AI proposal first.")
		return
	}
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
