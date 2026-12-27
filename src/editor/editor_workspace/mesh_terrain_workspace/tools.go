package mesh_terrain_workspace

import (
	"errors"
	"fmt"
	"slices"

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
	w.op = switchOperation(id, w.op)
	if id == "foliage" {
		w.el("foliageMode").UI.ToSelect().PickOptionWithoutEvent(0)
		w.chooseFoliage("scatter")
	}
	w.showTool()
	w.el("tools").UI.ToPanel().SetScrollY(0)
	w.view.refresh()
}

func switchOperation(id string, previous terrain.Operation) terrain.Operation {
	op := defaultOperation(id)
	if terrain.IsBrush(id) && terrain.IsBrush(previous.Tool) && id != "attribute" && previous.Tool != "attribute" {
		// Whole-region paint can omit a radius. Keep the default footprint
		// when returning to a tool that needs one.
		if previous.Radius > 0 {
			op.Radius, op.Falloff = previous.Radius, previous.Falloff
		}
		op.Strength = previous.Strength
		op.Mask, op.Brush.Profile, op.Brush.Connected = previous.Mask, previous.Brush.Profile, previous.Brush.Connected
		op.Brush.InvertMask = previous.Brush.InvertMask
		if previous.Channel != "" && op.Channel != "" {
			op.Channel = previous.Channel
		}
	}
	return op
}

func instruction(id string) string { return terrain.ToolInstruction(id) }

func terrainCount(n int, singular, plural string) string {
	if n == 1 {
		return "1 " + singular
	}
	return fmt.Sprintf("%d %s", n, plural)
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
	visible := terrain.VisibleToolControls(w.op)
	switch t.ID {
	case "boolean":
		if w.op.Source != nil {
			w.label("help", "Use a closed mesh. Click to place its pivot. Clear the source to use a built-in cutter.")
		}
	case "remesh", "splineRemesh", "texture":
		w.label("labelopFrequency", "Target edge")
	case "noise":
		w.label("labelopFrequency", "Frequency")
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
	w.showRaster()
	src := "Pick mesh"
	if m := w.op.Source; m != nil {
		src = terrainCount(len(m.Indices)/3, "face", "faces")
		w.el("source").Parent.Value().SetAttribute("title", fmt.Sprintf("Snapshot of %d vertices, %s, pivot %v. Pick another mesh to replace it.", len(m.Positions), src, m.Pivot))
	} else {
		w.el("source").Parent.Value().SetAttribute("title", "Capture a mesh from Content. The snapshot is independent of later source edits.")
	}
	w.label("source", src)
	w.showSnapshot()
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

func (w *Workspace) apply() error {
	if w.proposal != nil {
		w.status("Accept or discard the AI proposal first.")
		return errors.New("pending Mesh Terrain proposal")
	}
	if w.preview != nil && w.previewReplace {
		if w.previewRetool {
			return w.operationAction("replace")
		}
		return w.operationAction("update")
	}
	if w.op.Tool == "inspect" || w.op.Tool == "foliage" {
		return errors.New("select a mesh operation")
	}
	s := w.session
	initial := len(s.Mesh.Indices) == 0
	if err := appendTool(s, w.op); err != nil {
		w.status(err.Error())
		return err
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
	return nil
}
