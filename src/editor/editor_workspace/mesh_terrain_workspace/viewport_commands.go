// Copyright (c) 2015-present Brent Farris. MIT License.

package mesh_terrain_workspace

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	mt "kaijuengine.com/editor/mesh_terrain"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/localization"
	"kaijuengine.com/matrix"
)

func (v *terrainViewport) elementInput(hit terrainHit, ok, left, shift, ctrl bool) {
	if v.elements.Locked {
		return
	}
	action := "replace"
	if ctrl {
		action = "toggle"
	} else if shift || !left {
		action = "add"
	}
	var ids []int
	if ok {
		id := v.graph.hitID(&v.w.session.Mesh, v.elements.Mode, hit)
		if id == 0 || !left && v.lastElement == id {
			return
		}
		v.lastElement = id
		ids = []int{id}
		if left && v.w.op.Tool == "inspect" {
			v.w.inspectHit(hit)
		}
	} else if !left || shift || ctrl {
		return
	}
	next, err := v.graph.change(v.elements.IDs, ids, action)
	if err != nil {
		v.w.status(v.w.terrainDiagnostic(err))
		return
	}
	v.elements.IDs = next
	v.overlayRevision++
	v.syncElements()
	v.showPath()
}

func (v *terrainViewport) chooseEdit(action string, amount matrix.Float) {
	w := v.w
	if w.preview != nil || w.stackBuild != nil || w.proposal != nil || v.graph == nil || len(v.elements.IDs) == 0 {
		w.status(w.messages().Label("editor.terrain.selectElementsOnTheFullStackFirst", "Select elements on the full stack first."))
		return
	}
	e := v.graph.resolve(v.elements)
	e.Action, e.Amount = action, amount
	if _, _, _, err := e.ElementFrame(&w.session.Mesh); err != nil {
		w.status(w.terrainDiagnostic(err))
		return
	}
	w.selectTool("transform")
	w.op.Selection = e
	if action == "transform" {
		v.elements.Gizmo = "move"
		w.status(w.messages().Label("editor.terrain.dragAColoredAxisOrEnterA", "Drag a colored axis or enter a transform. Press Enter to apply a preview."))
	}
	w.showTool()
	v.showPath()
	if action != "transform" {
		_ = w.tryTool(false)
	}
}

func (v *terrainViewport) chooseSectionEdit(tool string) {
	w := v.w
	if !mt.IsSectionEdit(tool) || w.preview != nil || w.stackBuild != nil || w.proposal != nil || v.graph == nil || len(v.elements.IDs) == 0 {
		w.status(w.messages().Label("editor.terrain.selectFacesOrGroupsOnTheFull", "Select faces or groups on the full stack first."))
		return
	}
	op := mt.DefaultOperation(tool)
	switch {
	case tool == "split" && v.elements.Mode == "face":
		op.Selection = &mt.ElementEdit{Faces: slices.Clone(v.elements.IDs)}
	case tool != "split" && v.elements.Mode == "group":
		op.Selection = &mt.ElementEdit{Groups: slices.Clone(v.elements.IDs)}
		if tool == "merge" {
			op.Mode = "weld"
		}
	default:
		w.status(w.messages().Label("editor.terrain.useFaceSelectionToSplitOrGroup", "Use Face selection to split or Group selection to merge and resection."))
		return
	}
	if err := op.ValidateSelection(&w.session.Mesh); err != nil {
		w.status(w.terrainDiagnostic(err))
		return
	}
	w.selectTool(tool)
	w.op = op
	w.showTool()
	_ = w.tryTool(false)
}

func (w *Workspace) viewSelect(id string, choices []string, current string) {
	sel := w.el(id).UI.ToSelect()
	sel.ClearOptions()
	for _, name := range choices {
		sel.AddOption(terrainChoice(w.messages(), name), name)
	}
	if current == "" {
		sel.PickOptionWithoutEvent(0)
	} else {
		sel.PickOptionWithoutEvent(slices.Index(choices, current))
	}
}

func (v *terrainViewport) syncElements() {
	w := v.w
	if w == nil || w.Doc == nil {
		return
	}
	show := w.op.Tool == "inspect" || w.op.Tool == "transform"
	w.show("elementPanel", show, "group")
	w.show("elementDetails", show && v.elements.Mode != "object", "group")
	if show {
		w.viewSelect("elementMode", elementModes, v.elements.Mode)
		w.viewSelect("elementDrag", []string{"click", "path"}, v.elements.Drag)
		w.viewSelect("elementFrame", []string{"object", "geometry"}, v.elements.Frame)
		w.el("elementLocked").UI.ToCheckbox().SetCheckedWithoutEvent(v.elements.Locked)
		w.label("elementCount", w.messages().FormatLabel("editor.terrain.countSelected", "{count} selected", localization.Args{"count": len(v.elements.IDs)}))
		w.el("elementIDs").UI.ToInput().SetTextWithoutEvent(idList(v.elements.IDs))
	}
	w.viewSelect("elementGizmo", gizmoModes, v.elements.Gizmo)
	w.el("elementSnap").UI.ToInput().SetTextWithoutEvent(cameraText(v.elements.Snap))
	edit := w.op.Selection
	w.show("elementEdit", edit != nil, "group")
	if edit == nil {
		return
	}
	w.show("elementActionRow", w.op.Tool == "transform", "propertyRow")
	w.show("editVertexRow", !mt.IsSectionEdit(w.op.Tool), "propertyRow")
	w.show("editFaceRow", len(edit.Groups) == 0, "propertyRow")
	w.show("editGroupRow", len(edit.Groups) != 0, "propertyRow")
	w.el("editGroups").UI.ToInput().SetTextWithoutEvent(idList(edit.Groups))
	w.show("elementTransformFields", w.op.Tool == "transform", "group")
	w.viewSelect("elementAction", elementEdits, edit.Action)
	w.el("editGeometry").UI.ToCheckbox().SetCheckedWithoutEvent(edit.Geometry)
	for id, text := range map[string]string{"editVertices": idList(edit.Vertices), "editFaces": idList(edit.Faces), "editAmount": cameraText(edit.Amount)} {
		w.el(id).UI.ToInput().SetTextWithoutEvent(text)
	}
	text := ""
	if p := edit.Pivot; p != nil {
		text = fmt.Sprintf("%g %g %g", p[0], p[1], p[2])
	}
	w.el("editPivot").UI.ToInput().SetTextWithoutEvent(text)
}

func idList(ids []int) string {
	if len(ids) > 512 {
		return fmt.Sprintf("%d IDs", len(ids))
	}
	return strings.Trim(fmt.Sprint(ids), "[]")
}
func parseElementIDs(text string) ([]int, error) {
	var ids []int
	for _, item := range strings.Fields(strings.ReplaceAll(text, ",", " ")) {
		n, err := strconv.Atoi(item)
		if err != nil || n < 1 {
			return nil, errors.New("use positive element IDs separated by spaces")
		}
		ids = append(ids, n)
	}
	return ids, nil
}
func (v *terrainViewport) changeEdit(key string, e *document.Element) error {
	w := v.w
	op := w.op.CloneSettings()
	edit := op.Selection
	if edit == nil {
		return errors.New("choose a selection edit first")
	}
	input := func() string { return e.UI.ToInput().Text() }
	var err error
	switch key {
	case "editAction":
		edit.Action = e.UI.ToSelect().Value()
	case "editVertices":
		edit.Vertices, err = parseElementIDs(input())
	case "editFaces":
		edit.Faces, err = parseElementIDs(input())
	case "editGroups":
		edit.Groups, err = parseElementIDs(input())
	case "editGeometry":
		edit.Geometry = e.UI.ToCheckbox().IsChecked()
	case "editAmount":
		_, err = fmt.Sscan(input(), &edit.Amount)
	case "editPivot":
		if input() == "" {
			edit.Pivot = nil
		} else {
			var p matrix.Vec3
			if len(strings.Fields(input())) != 3 {
				return errors.New("provide three pivot coordinates or clear for the centroid")
			}
			_, err = fmt.Sscan(input(), &p[0], &p[1], &p[2])
			edit.Pivot = &p
		}
	case "editClear":
		op.Selection = nil
		op.Brush.Isolate = false
	}
	if err != nil {
		return err
	}
	if err = mt.ValidateToolSettings(op); err != nil {
		return err
	}
	if op.Selection != nil && !w.loaded {
		if err = op.ValidateSelection(&w.session.Mesh); err != nil {
			return err
		}
	}
	w.op = op
	if w.preview != nil {
		w.refreshTrial()
	} else {
		w.showTool()
		if mt.IsPaintTool(op.Tool) {
			v.refresh()
		} else {
			v.showPath()
		}
	}
	return nil
}

func (v *terrainViewport) elementControl(e *document.Element) {
	k := e.Attribute("data-action")
	w := v.w
	opts := map[string]any{}
	var err error
	switch k {
	case "mode", "drag", "frame", "gizmo":
		opts[k] = e.UI.ToSelect().Value()
	case "locked":
		opts[k] = e.UI.ToCheckbox().IsChecked()
	case "snap":
		opts[k], err = strconv.ParseFloat(e.UI.ToInput().Text(), 32)
	case "ids":
		opts[k], err = parseElementIDs(e.UI.ToInput().Text())
		if strings.TrimSpace(e.UI.ToInput().Text()) == "" {
			opts = map[string]any{"action": "clear"}
		}
	case "sectionEdit":
		v.chooseSectionEdit(e.Attribute("data-value"))
		return
	case "choose":
		amount, err := strconv.ParseFloat(w.el("elementAmount").UI.ToInput().Text(), 32)
		if err != nil {
			w.status(w.messages().Label("editor.terrain.enterANumericAmount", "Enter a numeric amount."))
			return
		}
		v.chooseEdit(e.Attribute("data-value"), matrix.Float(amount))
		return
	default:
		if strings.HasPrefix(k, "edit") {
			err = v.changeEdit(k, e)
		} else {
			opts["action"] = k
		}
	}
	if err == nil && len(opts) > 0 {
		var s elementSelection
		var graph *elementGraph
		s, graph, err = v.elementOptions(opts)
		if err == nil {
			v.elements, v.graph = s, graph
			v.overlayRevision++
			v.showPath()
		}
	}
	if err != nil {
		w.status(w.terrainDiagnostic(err))
	}
	v.syncElements()
}
