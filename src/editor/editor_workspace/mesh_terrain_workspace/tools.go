package mesh_terrain_workspace

import (
	"errors"
	"slices"
	"strings"

	terrain "kaijuengine.com/editor/mesh_terrain"
	"kaijuengine.com/localization"
)

type palette struct {
	Name, Label string
	Rows        [][]terrain.Tool
}

var groups = []string{"Create", "Edit", "Shapes", "Sculpt", "Paint", "Modifiers", "Foliage"}

func layout(m *localization.Messages) map[string]any {
	var palettes []palette
	for _, name := range groups {
		var tools []terrain.Tool
		for _, t := range terrain.Tools() {
			if t.Group == name {
				t.Name = terrainLabel(m, t.Name)
				tools = append(tools, t)
			}
		}
		p := palette{Name: name, Label: terrainLabel(m, name)}
		for row := range slices.Chunk(tools, 2) {
			p.Rows = append(p.Rows, row)
		}
		palettes = append(palettes, p)
	}
	// Shared field descriptors also drive editing and automation. Localize
	// copies for the template without changing their IDs or the source data.
	fields := func(src []field) []field {
		dst := slices.Clone(src)
		for i, f := range dst {
			dst[i].Label = terrainLabel(m, f.Label)
			dst[i].Help = terrainFieldHelp(m, f)
		}
		return dst
	}
	hlod := slices.Clone(hlodGroups)
	for i, g := range hlod {
		hlod[i].Label = terrainLabel(m, g.Label)
		hlod[i].Fields = fields(g.Fields)
	}
	return map[string]any{
		"Groups": palettes, "Document": fields(documentFields), "Profile": fields(profileFields),
		"HLOD": hlod, "Layer": fields(layerFields), "Species": fields(speciesFields), "Tool": fields(toolFields),
	}
}

func tool(id string) terrain.Tool {
	if id == "pcgWrite" {
		return terrain.Tool{Group: "Modifiers", ID: id, Name: "PCG Write"}
	}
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
			op.Radius = previous.Radius
			if !terrain.IsSculptStamp(id) || previous.Tool == id {
				op.Falloff = previous.Falloff
			}
		}
		if !terrain.IsSculptStamp(id) || previous.Tool == id {
			op.Strength = previous.Strength
		}
		op.Mask, op.Brush.Profile = previous.Mask, previous.Brush.Profile
		if !terrain.IsHeightBrush(id) || terrain.IsHeightBrush(previous.Tool) {
			op.Brush.Connected = previous.Brush.Connected
		}
		b, p := &op.Brush, previous.Brush
		b.Stroke, b.Spacing, b.Flow, b.RayDensity, b.Lazy = p.Stroke, p.Spacing, p.Flow, p.RayDensity, p.Lazy
		b.AdaptiveSize, b.HitBackfaces, b.StampOpacity = p.AdaptiveSize, p.HitBackfaces, p.StampOpacity
		b.SizePressure, b.StrengthPressure = p.SizePressure, p.StrengthPressure
		b.Filter, b.LockBoundaries = p.Filter, p.LockBoundaries
		if !terrain.IsSculptStamp(id) || p.ShiftIterations > 0 {
			b.ShiftIterations, b.ShiftFalloff, b.ShiftStrength = p.ShiftIterations, p.ShiftFalloff, p.ShiftStrength
			b.ShiftUV, b.ShiftSections = p.ShiftUV, p.ShiftSections
		}
		if terrain.IsHeightBrush(id) && terrain.IsHeightBrush(previous.Tool) {
			op.Normal = previous.Normal
			b.Column, b.SphereCenter, b.PlaneOrigin, b.ShowReference = p.Column, p.SphereCenter, p.PlaneOrigin, p.ShowReference
		}
		op.Brush.InvertMask = previous.Brush.InvertMask
		if previous.Channel != "" && op.Channel != "" {
			op.Channel = previous.Channel
		}
		// Preserve the shared footprint but keep vertex pressure, stamp
		// strength and secondary smoothing independent from sculpt brushes.
		if id == "vertexPaint" && previous.Tool != id {
			defaults := defaultOperation(id)
			op.Strength, b.Connected = defaults.Strength, defaults.Brush.Connected
			b.StrengthPressure = defaults.Brush.StrengthPressure
			b.ShiftIterations, b.ShiftStrength, b.ShiftFalloff = defaults.Brush.ShiftIterations, defaults.Brush.ShiftStrength, defaults.Brush.ShiftFalloff
		}
	}
	return op
}

func instruction(id string) string { return terrain.ToolInstruction(id) }

func (w *Workspace) showTool() {
	w.showModeSettings()
	t := tool(w.op.Tool)
	for _, name := range groups {
		w.highlight("tab"+name, name == t.Group)
		w.show("palette"+name, name == t.Group || w.mode.AllTools && name != "Foliage", "group")
		label := terrainLabel(w.messages(), name)
		if w.mode.ShortLabels {
			r := []rune(label)
			label = string(r[:min(3, len(r))])
		}
		w.label("tab"+name, label)
	}
	for _, entry := range terrain.Tools() {
		if w.toolVisible(entry.ID) {
			w.highlight("tool"+entry.ID, entry.ID == t.ID)
		} else {
			w.show("tool"+entry.ID, false)
		}
	}
	w.highlight("toolinspect", t.ID == "inspect")
	w.label("toolName", terrainLabel(w.messages(), t.Name))
	w.label("help", terrainInstruction(w.messages(), instruction(t.ID)))
	visible := terrain.VisibleToolControls(w.op)
	switch t.ID {
	case "paint":
		if w.op.Mode == "floodBrush" {
			w.label("help", w.messages().Label("editor.terrain.setEachIslandTouchingRadiusToStrength", "Set each island touching Radius to Strength. Ctrl clears touched islands. Use flood to affect only the picked island."))
		}
		if w.op.Mode == "erase" {
			w.label("help", w.messages().Label("editor.terrain.paintTowardZeroChooseErasePaintTo", "Paint toward zero. Choose Erase Paint to restore the layer input."))
		}
	case "attribute":
		switch w.op.Brush.Action {
		case "addUV", "duplicateUV", "restoreUV", "deleteUV":
			w.label("help", w.messages().Label("editor.terrain.channelNamesAUVSetStoredIn", "Channel names a UV set stored in UV.<name>.U and UV.<name>.V. Duplicate saves active UVs. Restore makes the set active."))
		case "clearUV":
			w.label("help", w.messages().Label("editor.terrain.clearTheActiveUVCoordinatesSavedUV", "Clear the active UV coordinates. Saved UV sets remain available."))
		case "captureGroups", "restoreGroups":
			w.label("help", w.messages().Label("editor.terrain.captureSavesSectionIDsToANew", "Capture saves section IDs to a new channel and splits shared corners. Restore assigns sections from this channel. Use a full-opacity layer."))
		case "unpack":
			w.label("help", w.messages().Label("editor.terrain.copyTheSelectedRGBAComponentIntoA", "Copy the selected RGBA component into a new named weight channel."))
		}
	case "vertexPaint":
		if w.op.ColorUtility() {
			w.label("help", w.messages().Label("editor.terrain.applyToTheWholeMeshOrIsolated", "Apply to the whole mesh or isolated selection. Choose components from rgba. Swap exchanges source and target directly."))
		}
	case "boolean":
		if w.op.Source != nil {
			w.label("help", w.messages().Label("editor.terrain.useAClosedMeshClickToPlace", "Use a closed mesh. Click to place its pivot. Clear the source to use a built-in cutter."))
		}
	case "remesh", "splineRemesh", "texture":
		w.label("labelopFrequency", w.messages().Label("editor.terrain.targetEdge", "Target edge"))
	case "noise":
		w.label("labelopFrequency", w.messages().Label("editor.terrain.frequency", "Frequency"))
	}
	var active []field
	for _, f := range toolFields {
		show := slices.Contains(visible, f.ID)
		w.show("row"+f.ID, show, "propertyRow")
		if show {
			if f.ID == "opSegments" || strings.HasPrefix(f.ID, "opShape") {
				w.label("label"+f.ID, terrainLabel(w.messages(), f.ShapeLabel(t.ID)))
			}
			active = append(active, f)
		}
	}
	w.fillFields(active, &w.op)
	for _, id := range []string{"source", "raster", "points", "outputs"} {
		w.show(id+"Panel", slices.Contains(visible, id), "group")
	}
	w.show("foliagePanel", t.ID == "foliage", "group")
	w.show("inspection", t.ID == "inspect", "group")
	w.showShapeOutput()
	w.view.syncElements()
	w.show("applyPanel", w.stackBuild == nil && w.proposal == nil && t.ID != "inspect" && t.ID != "foliage", "propertyRow")
	w.showRaster()
	if slices.Contains(visible, "outputs") {
		w.showModifierOutputs()
	}
	src := w.messages().Label("editor.terrain.pickMesh", "Pick mesh")
	if m := w.op.Source; m != nil {
		src = w.messages().FormatLabel("editor.terrain.facesCount", "Faces {count}", localization.Args{"count": len(m.Indices) / 3})
		w.el("source").Parent.Value().SetAttribute("title", w.messages().FormatLabel("editor.terrain.report.snapshot", "Snapshot of {n} vertices, {faces}, pivot {pivot}. Pick another mesh to replace it.", localization.Args{"n": len(m.Positions), "faces": src, "pivot": m.Pivot}))
	} else {
		w.el("source").Parent.Value().SetAttribute("title", terrainFeedback(w.messages(), "Capture a mesh from Content. The snapshot is independent of later source edits."))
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
	if len(s.Mesh.Indices) == 0 && op.Tool != "drawSpline" {
		return s.ApplyBase(op)
	}
	return s.Apply(op)
}

func (w *Workspace) apply() error {
	if w.stackBuild != nil {
		w.status(w.messages().Label("editor.terrain.returnToTheFullStackBeforeApplying", "Return to the full stack before applying edits."))
		return errors.New("build preview is read-only")
	}
	if w.proposal != nil {
		w.status(w.messages().Label("editor.terrain.acceptOrDiscardTheAIProposalFirst", "Accept or discard the AI proposal first."))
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
	target := s.Active
	initial := len(s.Mesh.Indices) == 0
	if err := appendTool(s, w.op); err != nil {
		w.status(w.terrainDiagnostic(err))
		return err
	}
	w.rememberTool(target, len(s.Layer(target).Operations)-1, false)
	w.operation = -1
	if initial && len(s.Mesh.Indices) > 0 {
		w.view.frame()
		w.selectTool("offset")
		w.status(w.messages().Label("editor.terrain.createdTerrainDragToSculptTheNew", "Created terrain. Drag to sculpt the new layer."))
	} else {
		w.status(w.messages().FormatLabel("editor.terrain.addedTool", "Added {tool}.", localization.Args{"tool": terrainLabel(w.messages(), tool(w.op.Tool).Name)}))
	}
	w.changed()
	return nil
}
