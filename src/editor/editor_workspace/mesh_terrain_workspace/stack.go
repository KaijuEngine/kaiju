package mesh_terrain_workspace

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	terrain "kaijuengine.com/editor/mesh_terrain"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/matrix"
)

func (w *Workspace) showLayers() {
	s := w.session
	list := w.el("layers")
	n := len(s.Layers())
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
	var visit func([]terrain.Layer, int)
	index := 0
	visit = func(layers []terrain.Layer, depth int) {
		for i := range layers {
			l := &layers[i]
			row := list.Children[index+1]
			row.SetAttribute("data-index", strconv.Itoa(index))
			classes := []string{"layerLine"}
			if index == s.Active {
				classes = append(classes, "selected")
			}
			if l.Hidden {
				classes = append(classes, "muted")
			}
			w.Doc.SetElementClasses(row, classes...)
			eye, lock := "\ue8f4", "\ue898"
			if l.Hidden {
				eye = "\ue8f5"
			}
			if l.Locked {
				lock = "\ue897"
			}
			row.Children[0].InnerLabel().SetText(eye)
			row.Children[1].InnerLabel().SetText(strings.Repeat(" · ", depth) + l.Name)
			row.Children[1].SetAttribute("title", fmt.Sprintf("%s, %d operations, %.0f%% opacity", l.Name, len(l.Operations), l.Opacity*100))
			row.Children[2].InnerLabel().SetText(lock)
			index++
			visit(l.Children, depth+1)
		}
	}
	visit(s.Doc.Layers, 0)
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
	w.cancelTrial()
	w.session.Active = index
	w.operation = -1
	if action := e.Attribute("data-action"); action == "select" {
		w.showLayers()
		w.status("Selected " + w.session.Layer(index).Name)
	} else {
		w.outcome(w.session.LayerAction(action), "Layer updated.")
	}
}

func (w *Workspace) layerAction(action string) {
	s := w.session
	var err error
	switch action {
	case "add":
		err = s.AddLayer(fmt.Sprintf("Layer %d", len(s.Layers())+1))
	default:
		err = s.LayerAction(action)
	}
	w.operation = -1
	w.outcome(err, "Layer selected.")
}

func (w *Workspace) editLayer(edit func(any) error) {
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
		w.label("opHeading", "No operations")
		w.operation = -1
		return
	}
	if w.operation < 0 || w.operation >= n {
		w.operation = n - 1
	}
	w.label("opHeading", fmt.Sprintf("Operation %d of %d", w.operation+1, n))
	start := w.operation / pageSize * pageSize
	for i := start; i < min(n, start+pageSize); i++ {
		op := layer.Operations[i]
		label := fmt.Sprintf("%d   %s", i+1, tool(op.Tool).Name)
		if op.Hidden {
			label += "  (hidden)"
		}
		picker.AddOption(label, strconv.Itoa(i))
	}
	picker.PickOptionWithoutEvent(w.operation - start)
	w.show("pageActions", n > pageSize, "propertyRow")
}

func (w *Workspace) operationAction(action string) {
	s := w.session
	layer := s.Layer(s.Active)
	if layer == nil || len(layer.Operations) == 0 {
		return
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
			return
		}
		w.op = layer.Operations[w.operation]
		w.op.Points = slices.Clone(w.op.Points)
		w.op.Hidden = false
		w.showTool()
		w.showOperations(layer)
		w.el("tools").UI.ToPanel().SetScrollY(0)
		w.view.refresh()
		w.status("Edit the tool and choose Update to replace this operation.")
		return
	}
	if w.operation < 0 || w.operation >= n {
		return
	}
	var err error
	if action == "update" {
		if w.preview != nil && !w.previewReplace {
			w.status("Apply or discard the new operation before updating.")
			return
		}
		err = w.updateOperation(s)
	} else {
		err = s.OperationAction(w.operation, action, w.op)
	}
	if err == nil {
		switch action {
		case "up":
			w.operation--
		case "down", "duplicate":
			w.operation++
		}
	}
	w.outcome(err, "Operation stack updated.")
}

func (w *Workspace) updateOperation(s *terrain.Session) error {
	layer := s.Layer(s.Active)
	if layer == nil || w.operation < 0 || w.operation >= len(layer.Operations) {
		return errors.New("Select an operation first.")
	}
	op := w.op
	current := layer.Operations[w.operation]
	if op.Tool != current.Tool {
		return errors.New("Load the selected operation before updating it.")
	}
	op.Hidden = current.Hidden
	return s.OperationAction(w.operation, "update", op)
}

func (w *Workspace) showSpecies() {
	plants := w.session.Doc.Foliage
	picker := w.el("species").UI.ToSelect()
	picker.ClearOptions()
	for i, f := range plants {
		label := f.Name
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
}
func (w *Workspace) editSpecies(edit func(any) error) {
	err := w.session.Edit(func(d *terrain.Document) error {
		if w.species < 0 || w.species >= len(d.Foliage) {
			return errors.New("Add a foliage species first.")
		}
		return edit(&d.Foliage[w.species])
	})
	w.outcome(err, "Foliage updated.")
}
func (w *Workspace) speciesAction(action string) {
	w.plants.selected = nil
	if action == "select" {
		w.species = selected(w.el("species"))
		w.showSpecies()
		return
	}
	err := w.session.Edit(func(d *terrain.Document) error {
		if w.species < 0 || w.species >= len(d.Foliage) {
			return errors.New("Select a species first.")
		}
		if action == "delete" {
			d.Foliage = slices.Delete(d.Foliage, w.species, w.species+1)
		} else {
			f := d.Foliage[w.species]
			f.Name += " copy"
			f.Seed++
			d.Foliage = append(d.Foliage, f)
		}
		return nil
	})
	if err == nil && action == "copy" {
		w.species = len(w.session.Doc.Foliage) - 1
	}
	w.outcome(err, "Species updated.")
}

func (w *Workspace) inspectMesh() {
	m := &w.session.Mesh
	if len(m.Positions) == 0 {
		w.label("inspectionText", "Empty mesh")
		return
	}
	bounds := matrix.NewVec3MinMax()
	for _, p := range m.Positions {
		bounds.Min = matrix.Vec3Min(bounds.Min, p)
		bounds.Max = matrix.Vec3Max(bounds.Max, p)
	}
	edges := make(map[[2]uint32]int)
	parts := make(map[int]bool)
	for i, index := range m.Indices {
		next := m.Indices[i/3*3+(i+1)%3]
		edges[[2]uint32{min(index, next), max(index, next)}]++
	}
	for _, id := range m.Sections {
		parts[id] = true
	}
	boundary, nonmanifold := 0, 0
	for _, count := range edges {
		if count == 1 {
			boundary++
		} else if count > 2 {
			nonmanifold++
		}
	}
	size := bounds.Max.Subtract(bounds.Min)
	w.label("inspectionText", fmt.Sprintf("%d sections\n%d edges\n%d boundary edges\n%d non-manifold edges\nSize %.2f × %.2f × %.2f\nPivot %.2f, %.2f, %.2f", max(1, len(parts)), len(edges), boundary, nonmanifold, size[0], size[1], size[2], m.Pivot[0], m.Pivot[1], m.Pivot[2]))
}
