package mesh_terrain_workspace

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	terrain "kaijuengine.com/editor/mesh_terrain"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/localization"
)

func (w *Workspace) showLayers() {
	s := w.session
	list := w.el("layers")
	stack := s.LayerStack()
	n := len(stack)
	resized := len(list.Children) != n+1
	for len(list.Children) > n+1 {
		w.tips.Hide()
		w.Doc.RemoveElementWithoutApplyStyles(list.Children[len(list.Children)-1])
	}
	for len(list.Children) < n+1 {
		row := w.Doc.DuplicateElementWithoutApplyStyles(list.Children[0])
		for _, button := range row.Children {
			w.tips.BindRow(button)
		}
	}
	if resized {
		w.Doc.ApplyStyles()
	}
	for index, state := range stack {
		l := state.Layer
		row := list.Children[index+1]
		row.SetAttribute("data-index", strconv.Itoa(index))
		classes := []string{"layerLine"}
		if index == s.Active {
			classes = append(classes, "selected")
		}
		if state.Hidden {
			classes = append(classes, "muted")
		}
		w.Doc.SetElementClasses(row, classes...)
		eye, lock := "\ue8f4", "\ue898"
		eyeTip := w.messages().Label("editor.terrain.showOrHideThisLayerAndIts", "Show or hide this layer and its children.")
		lockTip := w.messages().Label("editor.terrain.lockOrUnlockThisLayerAndIts", "Lock or unlock this layer and its children.")
		if state.Hidden {
			eye = "\ue8f5"
			if state.Parent >= 0 && stack[state.Parent].Hidden {
				eyeTip = "Hidden by a parent layer. Show the parent to see this layer."
			} else if l.Opacity == 0 {
				eyeTip = "This layer has zero opacity."
			}
		}
		if state.Locked {
			lock = "\ue897"
			if state.Parent >= 0 && stack[state.Parent].Locked {
				lockTip = "Locked by a parent layer. Unlock the parent first."
			}
		}
		row.Children[0].InnerLabel().SetText(eye)
		row.Children[0].SetAttribute("title", terrainFeedback(w.messages(), eyeTip))
		row.Children[1].InnerLabel().SetText(strings.Repeat(" · ", state.Depth) + l.Name)
		row.Children[1].SetAttribute("title", w.messages().FormatLabel("editor.terrain.report.row", "{name}, priority {priority}, {n} operations, {opacity}% opacity", localization.Args{"name": l.Name, "priority": l.Priority, "n": len(l.Operations), "opacity": fmt.Sprintf("%.0f", l.Opacity*100)}))
		row.Children[2].InnerLabel().SetText(lock)
		row.Children[2].SetAttribute("title", terrainFeedback(w.messages(), lockTip))
	}
	w.revealLayer = true
	if l := s.Layer(s.Active); l != nil {
		w.fillFields(layerFields, l)
		w.showOperations(l)
	}
}

func (w *Workspace) layerRow(e *document.Element) {
	index, err := strconv.Atoi(e.Parent.Value().Attribute("data-index"))
	if err != nil || w.session.Layer(index) == nil {
		return
	}
	if w.proposal != nil {
		w.status(w.messages().Label("editor.terrain.acceptOrDiscardTheAIProposalFirst", "Accept or discard the AI proposal first."))
		return
	}
	previous := w.session.Active
	if action := e.Attribute("data-action"); action == "select" {
		w.cancelTrial()
		w.session.Active = index
		if index != previous {
			w.operation = -1
		}
		w.showLayers()
		w.status(w.messages().FormatLabel("editor.terrain.selectedName", "Selected {name}", localization.Args{"name": w.session.Layer(index).Name}))
	} else {
		err := w.session.LayerActionAt(index, action)
		if err == nil && index != previous {
			w.operation = -1
		}
		w.outcome(err, "Layer updated.")
	}
}

func (w *Workspace) layerAction(action string) {
	if w.proposal != nil {
		w.status(w.messages().Label("editor.terrain.acceptOrDiscardTheAIProposalFirst", "Accept or discard the AI proposal first."))
		return
	}
	s := w.session
	var err error
	switch action {
	case "add":
		err = s.AddLayer(fmt.Sprintf("Layer %d", len(s.Layers())+1))
	default:
		err = s.LayerAction(action)
	}
	if err == nil {
		w.operation = -1
	}
	w.outcome(err, "Layer selected.")
}

func (w *Workspace) editLayer(edit func(any) error) {
	if w.proposal != nil {
		w.outcome(errors.New("Accept or discard the AI proposal first."), "")
		return
	}
	s := w.session
	if s.Layer(s.Active) == nil {
		return
	}
	if s.LayerLocked(s.Active) {
		w.outcome(errors.New("Unlock this layer and its parents first."), "")
		return
	}
	err := s.Edit(func(d *terrain.Document) error {
		draft := terrain.Session{Doc: *d}
		return edit(draft.Layer(s.Active))
	})
	w.outcome(err, "Layer updated.")
}

// A long brush gesture can produce hundreds of stamps. Only materialize
// the current page as UI elements, with direct access to adjacent pages.
const pageSize = 32

func (w *Workspace) showOperations(layer *terrain.Layer) {
	n := len(layer.Operations)
	picker := w.el("operations").UI.ToSelect()
	picker.ClearOptions()
	w.show("operationActions", n != 0, "group")
	if n == 0 {
		w.loaded = false
		w.label("opHeading", w.messages().Label("editor.terrain.noOperations", "No operations"))
		w.operation = -1
		return
	}
	if w.operation < 0 || w.operation >= n {
		w.loaded = false
		w.operation = n - 1
	}
	w.label("opHeading", w.messages().FormatLabel("editor.terrain.operationCurrentOfTotal", "Operation {current} of {total}", localization.Args{"current": w.operation + 1, "total": n}))
	target := w.el("moveTarget").UI.ToSelect()
	target.ClearOptions()
	for i, row := range w.session.LayerStack() {
		target.AddOption(fmt.Sprintf("%d   %s", i+1, row.Layer.Name), strconv.Itoa(i))
	}
	target.PickOptionWithoutEvent(w.session.Active)
	w.el("moveRank").UI.ToInput().SetTextWithoutEvent("0")
	w.el("operationPriority").UI.ToInput().SetTextWithoutEvent(strconv.Itoa(layer.Operations[w.operation].Subpriority))
	start := w.operation / pageSize * pageSize
	for i := start; i < min(n, start+pageSize); i++ {
		op := layer.Operations[i]
		label := fmt.Sprintf("%d   %s", i+1, terrainLabel(w.messages(), tool(op.Tool).Name))
		if op.Label != "" {
			label = fmt.Sprintf("%d   %s (%s)", i+1, op.Label, terrainLabel(w.messages(), tool(op.Tool).Name))
		} else if op.Channel != "" {
			label += " · " + op.Channel
		}
		if op.Hidden {
			label += "  (hidden)"
		}
		picker.AddOption(label, strconv.Itoa(i))
	}
	picker.PickOptionWithoutEvent(w.operation - start)
	w.show("pageActions", n > pageSize, "propertyRow")
}

func (w *Workspace) operationAction(action string) error {
	fail := func(message string) error {
		w.status(terrainFeedback(w.messages(), message))
		return errors.New(message)
	}
	if w.proposal != nil {
		return fail("Accept or discard the AI proposal first.")
	}
	s := w.session
	layer := s.Layer(s.Active)
	if layer == nil || len(layer.Operations) == 0 {
		return fail("Select an operation first.")
	}
	n := len(layer.Operations)
	switch action {
	case "select", "prev", "next", "load":
		w.cancelTrial()
		switch action {
		case "select":
			w.operation = selected(w.el("operations"))
		case "prev":
			w.operation = max(0, w.operation-pageSize)
		case "next":
			w.operation = min(n-1, w.operation+pageSize)
		}
		if w.operation < 0 || w.operation >= n {
			return fail("Select an operation first.")
		}
		w.op = layer.Operations[w.operation].CloneSettings()
		w.op.Hidden = false
		w.pointIndex, w.loaded = 0, true
		w.view.channel = ""
		w.showTool()
		w.showOperations(layer)
		w.el("tools").UI.ToPanel().SetScrollY(0)
		w.view.refresh()
		w.status(w.messages().Label("editor.terrain.editTheToolAndChooseUpdateTo", "Edit the tool and choose Update to replace this operation."))
		return nil
	}
	if w.operation < 0 || w.operation >= n {
		return fail("Select an operation first.")
	}
	var err error
	if action == "priority" {
		if w.preview != nil {
			return fail("Finish the preview before changing priority.")
		}
		value, e := strconv.Atoi(w.el("operationPriority").UI.ToInput().Text())
		if e != nil {
			return fail("Enter a whole number for subpriority.")
		}
		op := layer.Operations[w.operation]
		op.Subpriority = value
		err = s.OperationAction(w.operation, "update", op)
		if err == nil && w.loaded {
			w.op.Subpriority = value
		}
	} else if action == "move" {
		if w.preview != nil {
			return fail("Return to the full stack before moving an operation.")
		}
		destination := selected(w.el("moveTarget"))
		rank, parseErr := strconv.Atoi(w.el("moveRank").UI.ToInput().Text())
		if parseErr != nil || rank < 0 {
			return fail("Use a positive rank or zero to append.")
		}
		err = s.MoveOperation(w.operation, destination, rank-1)
		if err == nil {
			if rank == 0 {
				rank = len(s.Layer(s.Active).Operations)
			}
			w.operation = rank - 1
		}
	} else if action == "update" || action == "replace" {
		if w.preview != nil && !w.previewReplace {
			return fail("Apply or discard the new operation before updating.")
		}
		retool := action == "replace"
		if w.preview != nil && retool != w.previewRetool {
			return fail("Use the preview's action or discard the preview first.")
		}
		err = w.writeOperation(s, w.op, retool)
	} else {
		err = s.OperationAction(w.operation, action, w.op)
	}
	if err == nil {
		if action == "update" || action == "replace" {
			w.rememberTool(s.Active, w.operation, false)
		}
		switch action {
		case "replace":
			w.loaded = true
		case "delete":
			w.loaded = false
		case "up":
			w.operation--
		case "down", "duplicate":
			w.operation++
		}
	}
	w.outcome(err, "Operation stack updated.")
	return err
}

func (w *Workspace) writeOperation(s *terrain.Session, op terrain.Operation, retool bool) error {
	layer := s.Layer(s.Active)
	if layer == nil || w.operation < 0 || w.operation >= len(layer.Operations) {
		return errors.New("Select an operation first.")
	}
	if op.Tool == "inspect" || op.Tool == "foliage" {
		return errors.New("Select a mesh operation.")
	}
	current := layer.Operations[w.operation]
	if !retool && (!w.loaded || op.Tool != current.Tool) {
		return errors.New("Load the selected operation before updating it.")
	}
	op.Hidden = current.Hidden
	op.Subpriority = current.Subpriority
	return s.OperationAction(w.operation, "update", op)
}

func (w *Workspace) showSpecies() {
	plants := w.session.Doc.Foliage
	picker := w.el("species").UI.ToSelect()
	picker.ClearOptions()
	for i, f := range plants {
		label := f.Name
		if label == "" {
			label = f.Mesh
		}
		if f.Hidden {
			label += "  (hidden)"
		}
		picker.AddOption(label, strconv.Itoa(i))
	}
	w.show("speciesPanel", len(plants) > 0, "group")
	if len(plants) == 0 {
		w.species = 0
		return
	}
	w.species = min(max(0, w.species), len(plants)-1)
	picker.PickOptionWithoutEvent(w.species)
	f := &plants[w.species]
	w.fillFields(speciesFields, f)
	w.assetLabel("plantMesh", f.Mesh, "Pick mesh")
	w.assetLabel("plantMaterial", f.Material, "Default")
	w.assetLabel("plantRVT", f.RuntimeVirtualTexture, "None")
	for i, id := range f.AdditionalVirtualTextures {
		name := fmt.Sprintf("plantRVT%d", i+2)
		w.show(name+"Row", f.RuntimeVirtualTexture != "", "propertyRow")
		w.assetLabel(name, id, "None")
	}
	w.showPlacements(true)
	w.showPins(f)
}
func (w *Workspace) editSpecies(edit func(any) error) {
	err := w.session.Edit(func(d *terrain.Document) error {
		if w.species < 0 || w.species >= len(d.Foliage) {
			return errors.New("Add a foliage species first.")
		}
		return edit(&d.Foliage[w.species])
	})
	if err == nil {
		// A new seed can move a different plant under the same candidate ID.
		w.plants.selected = nil
	}
	w.outcome(err, "Foliage updated.")
}
func (w *Workspace) speciesAction(action string) {
	w.plants.selected = nil
	w.plants.placement = 0
	w.pinIndex = 0
	if action == "select" {
		w.species = selected(w.el("species"))
		w.showSpecies()
		w.view.showSelection()
		return
	}
	err := w.session.SpeciesAction(w.species, action)
	if err == nil && action == "copy" {
		w.species = len(w.session.Doc.Foliage) - 1
	}
	w.outcome(err, "Species updated.")
}

func (w *Workspace) inspectMesh() {
	m := &w.previewSession().Mesh
	w.show("inspectionSelection", len(m.Positions) > 0, "group")
	w.showSurfaceSelection()
	if len(m.Positions) == 0 {
		w.label("inspectionText", w.messages().Label("editor.terrain.emptyMesh", "Empty mesh"))
		return
	}
	r := terrain.InspectMesh(m)
	w.label("inspectionText", w.messages().FormatLabel("editor.terrain.report.topology",
		"{sections} sections    {edges} edges\n{boundary} boundary edges\n{nonManifold} non-manifold edges\nSize  {size}\nPivot  {pivot}\nMin  {min}\nMax  {max}",
		localization.Args{
			"sections": r.Sections, "edges": r.Edges, "boundary": r.BoundaryEdges, "nonManifold": r.NonManifoldEdges,
			"size":  fmt.Sprintf("%g × %g × %g", r.Size[0], r.Size[1], r.Size[2]),
			"pivot": fmt.Sprintf("%g, %g, %g", r.Pivot[0], r.Pivot[1], r.Pivot[2]),
			"min":   fmt.Sprintf("%g, %g, %g", r.Min[0], r.Min[1], r.Min[2]),
			"max":   fmt.Sprintf("%g, %g, %g", r.Max[0], r.Max[1], r.Max[2]),
		}))
}
