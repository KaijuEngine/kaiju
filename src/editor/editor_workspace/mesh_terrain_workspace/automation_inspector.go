package mesh_terrain_workspace

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"

	"kaijuengine.com/editor/automation"
	mt "kaijuengine.com/editor/mesh_terrain"
)

func (w *Workspace) TerrainTrial() (*mt.Session, error) {
	if w.preview == nil || w.proposal != nil {
		return nil, errors.New("no active tool preview")
	}
	return w.preview.Clone(), nil
}

func (w *Workspace) InspectTerrainTool(args automation.Args) (automation.Args, error) {
	state := w.TerrainInspector()
	if len(args) > 0 {
		page, err := automation.InspectTerrainPanel(w.op, w.pcg.Rows, args)
		if err != nil {
			return nil, err
		}
		state["detail"] = page
	}
	return state, nil
}

// The accepted revision doesn't change when the artist tweaks a brush,
// loads a different operation, or moves a point before clicking Update.
func (w *Workspace) inspectorState() automation.Args {
	state := w.TerrainSourceState()
	state["documentRevision"] = state["revision"]
	state["workspace"] = w.mode
	state["pcg"] = w.pcg.inspect(w.session)
	state["lastTool"] = w.lastToolID()
	state["automationTrial"] = w.previewFromAutomation
	state["layer"], state["operation"] = w.session.Active+1, w.operation+1
	if w.stackProfile != nil {
		state["stackProfile"] = *w.stackProfile
	}
	state["tool"], state["loaded"] = w.op.Tool, w.loaded
	state["trial"], state["proposal"] = w.preview != nil, w.proposal != nil
	state["replace"] = w.preview != nil && w.previewReplace
	if w.stackBuild != nil {
		state["build"], state["buildBounds"] = *w.stackBuild, w.buildBounds
		state["previewAction"] = "buildLayer"
		if w.stackBuild.Operation != 0 {
			state["previewAction"] = "buildOperation"
		}
		if w.stackBuild.Muted {
			state["previewAction"] = "muteOperation"
		}
	} else if w.preview != nil && w.proposal == nil {
		switch {
		case w.previewRetool:
			state["previewAction"] = "previewReplace"
		case w.previewReplace:
			state["previewAction"] = "previewUpdate"
		default:
			state["previewAction"] = "preview"
		}
	}
	if len(w.op.Points) > 0 {
		state["point"] = w.pointIndex + 1
	}
	if w.op.Tool == "lattice" {
		if c, err := newLatticeCage(w.op); err == nil {
			grid := automation.Args{"dimensions": c.dims, "halfSize": c.extent, "count": c.count}
			if w.pointIndex >= 0 && w.pointIndex < len(c.offsets) {
				grid["position"] = c.position(w.pointIndex)
			}
			state["cage"] = grid
		}
	}
	if len(w.op.Outputs) > 0 {
		state["output"] = w.outputIndex + 1
	}
	if w.op.Tool == "inspect" {
		state["vertex"], state["face"] = w.inspectVertex, w.inspectFace
	} else if v, f := w.sourceSelection(); v != 0 {
		state["vertex"], state["face"], state["sourceChannel"] = v, f, w.snapshot.channel
	}
	if i := w.rasterSelection(); i != 0 {
		state["sample"] = i
	}
	if w.species >= 0 && w.species < len(w.session.Doc.Foliage) {
		state["species"] = w.species + 1
		if w.op.Tool == "foliage" && len(w.speciesPlacements(w.species)) > 0 {
			state["placement"] = w.plants.placement + 1
		}
		if len(w.session.Doc.Foliage[w.species].Pins) > 0 {
			state["pin"] = w.pinIndex + 1
		}
	}
	state["foliageMode"] = w.plants.mode
	selected := slices.Sorted(maps.Keys(w.plants.selected))
	if selected == nil {
		selected = []uint64{}
	}
	state["candidates"] = selected
	h := sha256.New()
	enc := json.NewEncoder(h)
	_ = enc.Encode(state)
	_ = enc.Encode(w.op)
	state["revision"] = fmt.Sprintf("%x", h.Sum(nil))
	return state
}

// Mirror zero and false values too. Operation's on-disk representation
// omits them and would give a script an incomplete set of controls.
func (w *Workspace) TerrainInspector() automation.Args {
	state := w.inspectorState()
	if w.op.Tool == "foliage" && w.species >= 0 && w.species < len(w.session.Doc.Foliage) {
		f := &w.session.Doc.Foliage[w.species]
		fields := automation.Args{"mesh": f.Mesh, "material": f.Material}
		if f.RuntimeVirtualTexture != "" {
			fields["runtimeVirtualTexture"] = f.RuntimeVirtualTexture
			fields["additionalVirtualTextures"] = f.AdditionalVirtualTextures
		}
		for _, control := range speciesFields {
			id := key(control.ID)
			value := fieldValue(f, control.ID).Interface()
			if control.Kind == "select" && value == "" {
				value = mt.ToolChoices("foliage", control.ID)[0]
			}
			fields[strings.ToLower(id[:1])+id[1:]] = value
		}
		state["speciesSettings"] = fields
	}
	state["busy"] = w.checkInteraction() != nil
	op := w.op.CloneSettings()
	controls := mt.VisibleToolControls(op)
	settings, brush := automation.Args{}, automation.Args{}
	for _, f := range toolFields {
		if !slices.Contains(controls, f.ID) {
			continue
		}
		dst := settings
		if strings.HasPrefix(f.ID, "brush") {
			dst = brush
		}
		value := fieldValue(&op, f.ID)
		k := key(f.ID)
		name := strings.ToLower(k[:1]) + k[1:]
		if f.Kind == "select" && value.IsZero() {
			if opts := mt.ToolChoices(op.Tool, f.ID); len(opts) > 0 {
				dst[name] = opts[0]
				continue
			}
		}
		if value.Kind() == reflect.Pointer {
			if value.IsNil() {
				continue
			}
			value = value.Elem()
		}
		dst[name] = value.Interface()
	}
	if len(brush) > 0 {
		settings["brush"] = brush
	}
	if slices.Contains(controls, "outputs") {
		settings["outputs"] = op.Outputs
	}
	if slices.Contains(controls, "points") {
		settings["points"] = op.Points
		if len(op.WaterKnots) != 0 {
			settings["waterKnots"] = op.WaterKnots
		}
		if len(op.PathTangents) != 0 {
			settings["pathTangents"] = op.PathTangents
		}
	}
	if m := op.Source; m != nil {
		state["source"] = automation.Args{"vertices": len(m.Positions), "triangles": len(m.Indices) / 3, "pivot": m.Pivot}
	}
	if r := op.Raster; r != nil {
		state["raster"] = automation.Args{"width": r.Width, "height": r.Height, "hasColors": len(r.Colors) > 0}
	}
	if op.Selection != nil {
		settings["selection"] = op.CloneSettings().Selection
	}
	state["settings"], state["controls"] = settings, controls
	state["presets"] = automation.TerrainPresets(&w.session.Doc)
	return state
}

func (w *Workspace) checkInspector(revision string) error {
	if err := w.checkInteraction(); err != nil {
		return err
	}
	if w.proposal != nil {
		return errors.New("accept or discard the pending terrain proposal first")
	}
	if revision != w.inspectorState()["revision"] {
		return errors.New("stale inspector revision, read terrain.inspector again")
	}
	return nil
}

func (w *Workspace) TerrainToolAction(revision, action string) error {
	if err := w.checkInspector(revision); err != nil {
		return err
	}
	if w.stackBuild != nil && action != "discard" && action != "buildBounds" && action != "buildLayer" && action != "buildOperation" && action != "muteOperation" {
		return errors.New("discard the read-only build preview first")
	}
	switch action {
	case "writePoints", "spawnPoints", "clearGroup":
		return w.commitPoints(action)
	case "relaunch":
		return w.relaunchTool()
	case "shapeDocument":
		return w.newShapeDocument()
	case "profileStack", "profileSelection", "profilePrevious", "profileNext", "clearProfile":
		return w.profileStack(action)
	case "buildLayer", "buildOperation", "buildBounds", "muteOperation":
		return w.buildTo(action)
	case "preview", "previewUpdate", "previewReplace":
		if w.preview != nil {
			return errors.New("finish the current trial before previewing")
		}
		if err := w.tryToolMode(action != "preview", action == "previewReplace"); err != nil {
			return err
		}
		w.previewFromAutomation = true
		return nil
	case "apply":
		if w.preview != nil && w.previewRetool {
			return errors.New("use replace to accept this replacement")
		}
		if w.preview != nil && w.previewReplace {
			return errors.New("use update to replace the loaded operation")
		}
		return w.apply()
	case "update", "replace":
		return w.operationAction(action)
	case "discard":
		if w.preview == nil {
			return errors.New("no active tool preview")
		}
		w.cancelTrial()
		return nil
	default:
		return errors.New("choose relaunch, preview, previewUpdate, previewReplace, buildLayer, buildOperation, buildBounds, apply, update, replace or discard")
	}
}

// Prepare everything before changing the UI. Switching the tool, loading
// a row and selecting a point do not author an operation or add history.
func (w *Workspace) SetTerrainTool(in automation.TerrainToolInput) error {
	if w.stackBuild != nil {
		return errors.New("discard the read-only build preview first")
	}
	if err := w.checkInspector(in.Revision); err != nil {
		return err
	}
	if in.PCG != nil {
		return w.editPoints(*in.PCG)
	}
	if w.preview != nil && (in.Tool != "" || in.Preset != "" || in.Layer != nil || in.Operation != nil) {
		return errors.New("apply or discard the current tool preview first")
	}
	prefs, err := w.mode.patch(in.Workspace)
	if err != nil {
		return err
	}
	active, operation, loaded, point := w.session.Active, w.operation, w.loaded, w.pointIndex
	op := w.op
	if in.Layer != nil {
		active = *in.Layer - 1
		if active < 0 || w.session.Layer(active) == nil {
			return errors.New("invalid tool layer")
		}
		if active != w.session.Active {
			operation, loaded = -1, false
		}
	}
	if in.Preset != "" {
		p, ok := w.session.Doc.Preset(in.Preset)
		if !ok || in.Operation != nil || in.Tool != "" {
			return errors.New("choose a saved preset instead of a tool or operation")
		}
		op, loaded, point = p.Settings, false, 0
	} else if in.Operation != nil {
		if in.Tool != "" {
			return errors.New("choose a new tool or load an operation")
		}
		layer := w.session.Layer(active)
		operation = *in.Operation - 1
		if operation < 0 || operation >= len(layer.Operations) {
			return errors.New("invalid operation index")
		}
		op = layer.Operations[operation].CloneSettings()
		op.Hidden, loaded, point = false, true, 0
	} else if in.Tool != "" {
		if tool(in.Tool).ID != in.Tool {
			return fmt.Errorf("unknown tool %q", in.Tool)
		}
		op, loaded, point = switchOperation(in.Tool, op), false, 0
	}
	if in.InputPreset != "" {
		if in.Preset != "" {
			return errors.New("choose a preset or just its input")
		}
		op, err = automation.WithPresetInput(&w.session.Doc, op, in.InputPreset, in.Settings)
		if err != nil {
			return err
		}
	}
	if in.Settings != nil {
		// Accept the same generated templates as terrain.patch. Visibility
		// is a stack operation, never a property of the active brush.
		fields := maps.Clone(in.Settings)
		if kind, ok := fields["op"]; ok {
			if kind != "tool" || fields["tool"] != op.Tool {
				return errors.New("choose a matching tool template")
			}
			delete(fields, "op")
			delete(fields, "tool")
			if fields["hidden"] == false {
				delete(fields, "hidden")
			}
		}
		if _, ok := fields["hidden"]; ok {
			return errors.New("toggle operation visibility in the layer stack")
		}
		d := &automation.Document{Files: w.ed.ProjectFileSystem(), Cache: w.ed.Cache()}
		var err error
		op, err = automation.PatchTerrainOperation(d, op, fields)
		if err != nil {
			return err
		}
		if err = validateInspectorFields(op, fields); err != nil {
			return err
		}
		if op.Selection != nil && !loaded {
			if err := op.ValidateSelection(&w.session.Mesh); err != nil {
				return err
			}
		}
	}
	if in.Point != nil {
		if op.Tool == "lattice" && len(op.Points) == 0 {
			c, err := newLatticeCage(op)
			if err != nil {
				return err
			}
			c.materialize(&op)
		}
		point = *in.Point - 1
		if point < 0 || point >= len(op.Points) || !slices.Contains(mt.VisibleToolControls(op), "points") {
			return errors.New("invalid control point")
		}
	}
	output := w.outputIndex
	if in.Tool != "" || in.Operation != nil || in.Preset != "" {
		output = 0
	}
	if in.Output != nil {
		output = *in.Output - 1
		if output < 0 || output >= len(op.Outputs) || !slices.Contains(mt.VisibleToolControls(op), "outputs") {
			return errors.New("invalid weight output")
		}
	}
	source := w.snapshot
	if op.Source != source.mesh {
		if source.mesh != nil && op.Source != nil && in.Settings["inputEdits"] != nil && in.Tool == "" && in.Operation == nil && in.Preset == "" {
			source.mesh = op.Source
			source.vertex = min(source.vertex, len(op.Source.Positions))
			source.face = min(source.face, len(op.Source.Indices)/3)
		} else {
			source = snapshotSelection{}
		}
	}
	vertex, face := w.inspectVertex, w.inspectFace
	if op.Tool == "inspect" {
		m := &w.previewSession().Mesh
		if in.SourceChannel != "" {
			return errors.New("select a mesh source first")
		}
		if in.Vertex != nil {
			vertex = *in.Vertex
			if vertex < 1 || vertex > len(m.Positions) {
				return errors.New("invalid surface vertex")
			}
		}
		if in.Face != nil {
			face = *in.Face
			if face < 1 || face > len(m.Indices)/3 {
				return errors.New("invalid surface face")
			}
		}
	} else if in.Vertex != nil || in.Face != nil || in.SourceChannel != "" {
		if op.Source == nil || !slices.Contains(mt.VisibleToolControls(op), "source") {
			return errors.New("select a mesh source first")
		}
		source.mesh = op.Source
		source.vertex, source.face = max(1, source.vertex), max(1, source.face)
		if in.Vertex != nil {
			source.vertex = *in.Vertex
		}
		if in.Face != nil {
			source.face = *in.Face
		}
		if source.vertex < 1 || source.vertex > len(op.Source.Positions) || source.face < 1 || source.face > len(op.Source.Indices)/3 {
			return errors.New("invalid source vertex or face")
		}
		if in.SourceChannel != "" {
			if _, ok := op.Source.Weights[in.SourceChannel]; !ok {
				return errors.New("unknown source weight channel")
			}
			source.channel = in.SourceChannel
		}
	}
	if in.Sample != nil && (op.Raster == nil || *in.Sample < 1 || *in.Sample > len(op.Raster.Values) || !slices.Contains(mt.VisibleToolControls(op), "raster")) {
		return errors.New("invalid raster sample")
	}
	species, pin, selected, mode := w.species, w.pinIndex, w.plants.selected, w.plants.mode
	if in.Tool == "foliage" {
		mode, selected = "scatter", nil
	}
	if in.Species != nil || in.Pin != nil || in.Placement != nil || in.FoliageMode != "" || in.Candidates != nil {
		if op.Tool != "foliage" {
			return errors.New("select the foliage tool first")
		}
		if in.Species != nil {
			species, pin, selected = *in.Species-1, 0, nil
			if species < 0 || species >= len(w.session.Doc.Foliage) {
				return errors.New("invalid species index")
			}
		}
		if in.Pin != nil {
			pin = *in.Pin - 1
			if species < 0 || species >= len(w.session.Doc.Foliage) || pin < 0 || pin >= len(w.session.Doc.Foliage[species].Pins) {
				return errors.New("invalid pin index")
			}
		}
		if in.FoliageMode != "" {
			mode = in.FoliageMode
			if mode == "deselect" || mode == "scatter" {
				selected = nil
			}
		}
		if in.Placement != nil {
			if in.Candidates != nil {
				return errors.New("choose placement or candidates")
			}
			rows := w.speciesPlacements(species)
			if *in.Placement < 1 || *in.Placement > len(rows) {
				return errors.New("invalid placement index")
			}
			in.Candidates = []uint64{rows[*in.Placement-1].Candidate}
		}
		if in.Candidates != nil {
			if len(in.Candidates) > 0 && (in.FoliageMode == "deselect" || in.FoliageMode == "scatter") {
				return errors.New("choose a selection mode to set foliage candidates")
			}
			selected = make(map[uint64]bool)
			for _, id := range in.Candidates {
				if _, duplicate := selected[id]; duplicate {
					return errors.New("duplicate foliage candidate")
				}
				selected[id] = false
			}
			for _, p := range w.speciesPlacements(species) {
				if _, ok := selected[p.Candidate]; ok {
					selected[p.Candidate] = true
				}
			}
			for _, exists := range selected {
				if !exists {
					return errors.New("candidate is not visible in this species")
				}
			}
		}
	}
	if op.Tool == "foliage" {
		modes := mt.FoliageModes()
		index := slices.Index(modes, mode)
		if index < 0 {
			return errors.New("unknown foliage mode")
		}
		w.el("foliageMode").UI.ToSelect().PickOptionWithoutEvent(index)
	}
	if w.preview != nil && (in.Settings != nil || in.InputPreset != "" || op.Tool == "lattice" && len(w.op.Points) != len(op.Points)) {
		// Evaluate first. A typo or an incompatible cutter must leave the
		// existing preview, selection, controls and undo history untouched.
		trial, err := w.evaluateTrial(op, w.previewReplace, w.previewRetool)
		if err != nil {
			return err
		}
		w.preview = trial
		w.previewFromAutomation = true
	}
	w.session.Active, w.operation, w.loaded, w.pointIndex = active, operation, loaded, point
	w.outputIndex = output
	if species != w.species {
		w.plants.placement = 0
	}
	w.species, w.pinIndex, w.plants.selected, w.plants.mode = species, pin, selected, mode
	w.mode = prefs
	w.snapshot = source
	w.inspectVertex, w.inspectFace = vertex, face
	if in.Sample != nil {
		w.rasterOpen, w.rasterSample = true, *in.Sample
	}
	w.op = op
	w.view.channel = ""
	w.showDocument()
	w.showTool()
	w.trialControls()
	w.el("tools").UI.ToPanel().SetScrollY(0)
	w.view.refresh()
	w.status(tool(op.Tool).Name + " settings ready.")
	return nil
}

func validateInspectorFields(op mt.Operation, fields automation.Args) error {
	if err := mt.ValidateToolSettings(op); err != nil {
		return err
	}
	// Keep values for other modes, as the panel does when toggling a
	// conditional control. Only controls belonging to this tool are allowed.
	controls := mt.ToolControls(op.Tool)
	check := func(prefix, k string) error {
		if k == "" {
			return errors.New("empty tool setting")
		}
		field := prefix + strings.ToUpper(k[:1]) + k[1:]
		if !slices.Contains(controls, field) {
			return fmt.Errorf("%s is not available for the selected tool", k)
		}
		for _, f := range toolFields {
			if f.ID != field || f.Kind != "select" {
				continue
			}
			v := fieldValue(&op, field).String()
			if v != "" && !slices.Contains(mt.ToolChoices(op.Tool, field), v) {
				return fmt.Errorf("unknown %s choice %q", k, v)
			}
		}
		return nil
	}
	for k, v := range fields {
		switch k {
		case "outputs":
			if !slices.Contains(controls, "outputs") {
				return errors.New("this tool cannot write output channels")
			}
		case "clear", "inputEdits":
		case "shapeVersion":
			if tool(op.Tool).Group != "Shapes" {
				return errors.New("primitive generator versions require a shape")
			}
		case "waterKnots":
			if op.Tool != "water" {
				return errors.New("water knots require Water")
			}
		case "pathTangents":
			if op.Tool != "drawSpline" {
				return errors.New("only Draw Spline supports path tangents")
			}
		case "selection":
			if op.Tool != "transform" && !mt.IsPaintTool(op.Tool) && !mt.IsSectionEdit(op.Tool) {
				return errors.New("only transform, paint and section edits support element selections")
			}
		case "points", "mesh", "source", "raster", "image", "texture", "r16Width", "r16Height":
			id := k
			if id == "mesh" {
				id = "source"
			} else if id != "source" && id != "points" {
				id = "raster"
			}
			if !slices.Contains(controls, id) {
				return fmt.Errorf("%s is not available for this tool", k)
			}
		case "brush":
			brush, _ := v.(automation.Args)
			for name := range brush {
				if err := check("brush", name); err != nil {
					return err
				}
			}
		default:
			if err := check("op", k); err != nil {
				return err
			}
		}
	}
	return nil
}
