// Copyright (c) 2015-present Brent Farris. MIT License.
package mesh_terrain_workspace

import (
	"kaijuengine.com/localization"
	"maps"
	"reflect"
	"slices"
	"sort"
	"strconv"
	"strings"

	terrain "kaijuengine.com/editor/mesh_terrain"
	"kaijuengine.com/matrix"
)

type foliageEditing struct {
	mode      string
	selected  map[uint64]bool
	placement int
	stroke    *terrain.Session
	last      matrix.Vec3
}

// Scatter emits contiguous species runs. Keep the inspector in the same
// order as terrain.inspect{detail="placements"} without a widget per plant.
func (w *Workspace) speciesPlacements(species int) []terrain.Placement {
	p := w.session.Placements
	first := sort.Search(len(p), func(i int) bool { return p[i].Species >= species })
	last := sort.Search(len(p), func(i int) bool { return p[i].Species > species })
	return p[first:last]
}

func (w *Workspace) showPlacements(follow bool) {
	rows := w.speciesPlacements(w.species)
	n := len(rows)
	w.show("placementPanel", n > 0, "group")
	w.label("placementCount", w.messages().FormatLabel("editor.terrain.report.placements", "{n} placements", localization.Args{"n": n}))
	if n == 0 {
		w.plants.placement = 0
		return
	}
	if follow && len(w.plants.selected) == 1 {
		if index := slices.IndexFunc(rows, func(p terrain.Placement) bool { return w.plants.selected[p.Candidate] }); index >= 0 {
			w.plants.placement = index
		}
	}
	w.plants.placement = min(max(0, w.plants.placement), n-1)
	p := rows[w.plants.placement]
	w.el("placementIndex").UI.ToInput().SetTextWithoutEvent(strconv.Itoa(w.plants.placement + 1))
	vec := func(v matrix.Vec3) string { return fieldText(reflect.ValueOf(v)) }
	tr, _ := w.session.Doc.Foliage[p.Species].Transform(p.Candidate)
	fields := []string{}
	write := func(name string, value matrix.Vec3, override *matrix.Vec3) {
		if override != nil {
			value = *override
			fields = append(fields, terrainLabel(w.messages(), name))
		}
		for i, x := range value {
			w.el("plant" + name + strconv.Itoa(i)).UI.ToInput().SetTextWithoutEvent(fieldText(reflect.ValueOf(x)))
		}
	}
	write("Rotation", p.Rotation, tr.Rotation)
	write("Scale", p.Scale, tr.Scale)
	write("Offset", matrix.Vec3Zero(), tr.Offset)
	state := terrainFeedback(w.messages(), "Generated transform")
	if len(fields) > 0 {
		state = w.messages().FormatLabel("editor.terrain.report.edited", "Edited {fields}", localization.Args{"fields": strings.Join(fields, ", ")})
	}
	w.label("placementInfo", w.messages().FormatLabel("editor.terrain.report.species", "Species {species} · ID {id}\nPosition  {pos}\nRotation °  {rot}\nScale  {scale}\n{state}", localization.Args{"species": p.Species + 1, "id": p.Candidate, "pos": vec(p.Position), "rot": vec(p.Rotation), "scale": vec(p.Scale), "state": state}))
}

func (w *Workspace) editPlantTransform(action string, p terrain.Placement) {
	edit := terrain.FoliageEdit{Action: "resetTransform", Candidates: []uint64{p.Candidate}}
	tr, ok := w.session.Doc.Foliage[p.Species].Transform(p.Candidate)
	switch action {
	case "transform":
		edit.Action = action
		var offset matrix.Vec3
		if tr.Offset != nil {
			offset = *tr.Offset
		}
		for _, field := range []struct {
			name   string
			value  matrix.Vec3
			target **matrix.Vec3
		}{
			{"plantRotation", p.Rotation, &edit.Rotation}, {"plantScale", p.Scale, &edit.Scale}, {"plantOffset", offset, &edit.Offset},
		} {
			v, err := w.readCoordinates(field.name)
			if err != nil {
				w.status(w.terrainDiagnostic(err))
				return
			}
			if v != field.value {
				*field.target = &v
			}
		}
		if edit.Rotation == nil && edit.Scale == nil && edit.Offset == nil {
			return
		}
	case "rotation", "scale", "offset":
		edit.Reset = []string{action}
	case "resetTransform":
	default:
		return
	}
	if edit.Action == "resetTransform" && !ok {
		w.showPlacements(false)
		return
	}
	err := w.session.EditFoliage(p.Species, edit)
	if err == nil {
		w.plants.selected = map[uint64]bool{p.Candidate: true}
	}
	w.outcome(err, "Plant transform updated.")
}

func (w *Workspace) placementAction(action string) {
	rows := w.speciesPlacements(w.species)
	if len(rows) == 0 {
		return
	}
	if w.navigate("placement", action, &w.plants.placement, len(rows)) {
		w.showPlacements(false)
		return
	}
	if action == "all" {
		w.plants.selected = make(map[uint64]bool, len(rows))
		for _, id := range w.session.AllFoliageCandidates(w.species) {
			w.plants.selected[id] = true
		}
		w.view.showSelection()
		w.status(w.messages().FormatLabel("editor.terrain.report.selected", "{n} plants selected", localization.Args{"n": len(rows)}))
		return
	}
	if w.plants.placement < 0 || w.plants.placement >= len(rows) {
		return
	}
	p := rows[w.plants.placement]
	if action != "select" {
		w.editPlantTransform(action, p)
		return
	}
	w.plants.selected = map[uint64]bool{p.Candidate: true}
	w.view.showSelection()
	w.status(w.messages().Label("editor.terrain.placementSelectedChooseMoveOrEraseAnd", "Placement selected. Choose Move or Erase and click the surface."))
}

func (w *Workspace) chooseFoliage(mode string) {
	w.plants.mode = mode
	switch mode {
	case "single":
		w.status(w.messages().Label("editor.terrain.clickToPinAPlantGroupsUse", "Click to pin a plant. Groups use Single mode to place all or cycle."))
	case "paint":
		w.status(w.messages().Label("editor.terrain.dragToPaintDensityOnThisLayer", "Drag to paint density on this layer. Hold Ctrl to remove density."))
	case "fill":
		w.status(w.messages().Label("editor.terrain.clickToFillTheSpeciesChannelAnd", "Click to fill the species channel and reset exclusions. Ctrl-click to clear the channel."))
	case "select":
		w.status(w.messages().Label("editor.terrain.clickNearAPlantToSelectCtrl", "Click near a plant to select. Ctrl-click to toggle."))
	case "lasso":
		w.status(w.messages().Label("editor.terrain.dragToAddPlantsToTheSelection", "Drag to add plants to the selection. Hold Ctrl to subtract."))
	case "move":
		w.status(w.messages().Label("editor.terrain.clickADestinationForTheSelectedPlants", "Click a destination for the selected plants."))
	case "erase", "reapply":
		w.status(w.messages().Label("editor.terrain.clickToEditTheSelectionOrDrag", "Click to edit the selection or drag over an area with no selection."))
	case "deselect":
		w.plants.selected = nil
		w.view.showSelection()
		w.status(w.messages().Label("editor.terrain.clearedFoliageSelection", "Cleared foliage selection."))
	default:
		w.plants.selected = nil
		w.view.showSelection()
		w.status(w.messages().Label("editor.terrain.chooseAMeshThenAdjustDensityAnd", "Choose a mesh, then adjust density and the optional weight channel."))
	}
}

func (w *Workspace) repairPlants(action string) {
	if w.preview != nil || w.session.Stroking() || w.session.Doc.Foliage[w.species].Hidden {
		w.status(w.messages().Label("editor.terrain.finishTheCurrentEditAndSelectA", "Finish the current edit and select a visible species."))
		return
	}
	if action == "invalid" {
		ids := w.session.InvalidFoliageCandidates(w.species)
		w.plants.selected = make(map[uint64]bool, len(ids))
		for _, id := range ids {
			w.plants.selected[id] = true
		}
		w.showPlacements(true)
		w.view.showSelection()
		w.status(w.messages().FormatLabel("editor.terrain.report.invalid", "{n} invalid plants selected. Use Snap selected or press End.", localization.Args{"n": len(ids)}))
		return
	}
	ids := slices.Sorted(maps.Keys(w.plants.selected))
	err := w.session.EditFoliage(w.species, terrain.FoliageEdit{Action: "snap", Candidates: ids})
	w.outcome(err, w.messages().FormatLabel("editor.terrain.report.snapped", "Snapped {n} plants to the mesh.", localization.Args{"n": len(ids)}))
}

func (v *terrainViewport) endFoliageStroke(cancel bool) {
	e := &v.w.plants
	if e.stroke == nil {
		return
	}
	if cancel {
		e.stroke.CancelStroke()
	} else {
		e.stroke.EndStroke()
	}
	e.stroke = nil
	v.w.changed()
}

func (v *terrainViewport) foliageInput(hit terrainHit, left, held, inverse bool) {
	w := v.w
	e := &w.plants
	if e.mode == "" || e.mode == "scatter" || e.mode == "deselect" || len(w.session.Doc.Foliage) == 0 {
		v.hideCursor()
		return
	}
	v.showCursor(hit, inverse)
	if !left && !held {
		return
	}
	if (e.mode == "select" || e.mode == "lasso") && (left || e.mode == "lasso") {
		lasso := e.mode == "lasso"
		if e.selected == nil || !lasso && !inverse {
			e.selected = map[uint64]bool{}
		}
		for _, id := range w.session.SelectFoliage(w.species, hit.point, w.op.Radius, lasso) {
			if inverse && (lasso || e.selected[id]) {
				delete(e.selected, id)
			} else {
				e.selected[id] = true
			}
		}
		v.showSelection()
		w.showPlacements(true)
		w.status(w.messages().FormatLabel("editor.terrain.report.selected", "{n} plants selected", localization.Args{"n": len(e.selected)}))
		return
	}
	if !left && (e.stroke == nil || e.last.Distance(hit.point) < max(.001, w.op.Radius*.2)) {
		return
	}
	edit := terrain.FoliageEdit{Action: e.mode, Center: hit.point, Radius: w.op.Radius, Strength: w.op.Strength}
	if inverse && (e.mode == "paint" || e.mode == "fill") {
		edit.Strength = -matrix.Abs(edit.Strength)
		if edit.Strength == 0 {
			edit.Strength = -1
		}
	}
	if e.mode == "move" || e.mode == "erase" || e.mode == "reapply" {
		edit.Candidates = slices.Sorted(maps.Keys(e.selected))
	}
	if left && (e.mode == "paint" || ((e.mode == "erase" || e.mode == "reapply") && len(edit.Candidates) == 0)) {
		e.stroke = w.session
		e.stroke.BeginStroke()
	}
	e.last = hit.point
	if err := w.session.EditFoliage(w.species, edit); err != nil {
		v.endFoliageStroke(true)
		w.status(w.terrainDiagnostic(err))
		return
	}
	if e.mode != "move" {
		e.selected = nil
	}
	if e.stroke != nil {
		v.refresh()
	} else {
		w.changed()
	}
	w.status(w.messages().FormatLabel("editor.terrain.report.plants", "{n} plants in terrain", localization.Args{"n": len(w.session.Placements)}))
}
