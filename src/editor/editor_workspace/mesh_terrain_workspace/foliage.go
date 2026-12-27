// Copyright (c) 2015-present Brent Farris. MIT License.
package mesh_terrain_workspace

import (
	"fmt"
	"maps"
	"reflect"
	"slices"
	"sort"
	"strconv"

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
	w.label("placementCount", fmt.Sprintf("%d placements", n))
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
	w.label("placementInfo", fmt.Sprintf("Species %d · ID %d\nPosition  %s\nRotation °  %s\nScale  %s", p.Species+1, p.Candidate, vec(p.Position), vec(p.Rotation), vec(p.Scale)))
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
	if action != "select" || w.plants.placement < 0 || w.plants.placement >= len(rows) {
		return
	}
	p := rows[w.plants.placement]
	w.plants.selected = map[uint64]bool{p.Candidate: true}
	w.view.showSelection()
	w.status("Placement selected. Choose Move or Erase and click the surface.")
}

func (w *Workspace) chooseFoliage(mode string) {
	w.plants.mode = mode
	switch mode {
	case "single":
		w.status("Click to pin one plant to the surface.")
	case "paint":
		w.status("Drag to paint density on this layer. Hold Ctrl to remove density.")
	case "fill":
		w.status("Click to fill the species channel across the mesh and reset exclusions.")
	case "select":
		w.status("Click near a plant to select. Ctrl-click to toggle.")
	case "lasso":
		w.status("Drag to add plants to the selection. Hold Ctrl to subtract.")
	case "move":
		w.status("Click a destination for the selected plants.")
	case "erase", "reapply":
		w.status("Click to edit the selection or drag over an area with no selection.")
	case "deselect":
		w.plants.selected = nil
		w.view.showSelection()
		w.status("Cleared foliage selection.")
	default:
		w.plants.selected = nil
		w.view.showSelection()
		w.status("Choose a mesh, then adjust density and the optional weight channel.")
	}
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
		w.status(fmt.Sprintf("%d plants selected", len(e.selected)))
		return
	}
	if !left && (e.stroke == nil || e.last.Distance(hit.point) < max(.001, w.op.Radius*.2)) {
		return
	}
	edit := terrain.FoliageEdit{Action: e.mode, Center: hit.point, Radius: w.op.Radius, Strength: w.op.Strength}
	if inverse && e.mode == "paint" {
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
		w.status(err.Error())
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
	w.status(fmt.Sprintf("%d plants in terrain", len(w.session.Placements)))
}
