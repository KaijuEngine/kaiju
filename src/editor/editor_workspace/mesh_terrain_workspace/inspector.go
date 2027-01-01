package mesh_terrain_workspace

import (
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strconv"

	terrain "kaijuengine.com/editor/mesh_terrain"
	"kaijuengine.com/localization"
	"kaijuengine.com/matrix"
)

// Numeric navigation keeps large brush strokes and pin sets accessible
// without creating one widget per sample.
func (w *Workspace) navigate(prefix, action string, index *int, n int) bool {
	switch action {
	case "prev":
		*index--
	case "next":
		*index++
	case "jump":
		value, err := strconv.Atoi(w.el(prefix + "Index").UI.ToInput().Text())
		if err != nil || value < 1 || value > n {
			w.status(w.messages().FormatLabel("editor.terrain.report.range", "Enter a number from 1 to {n}.", localization.Args{"n": n}))
		} else {
			*index = value - 1
		}
	default:
		return false
	}
	*index = max(0, min(*index, n-1))
	return true
}

func (w *Workspace) writeCoordinates(prefix string, index int, p matrix.Vec3) {
	w.el(prefix + "Index").UI.ToInput().SetTextWithoutEvent(strconv.Itoa(index + 1))
	for i, x := range p {
		w.el(prefix + strconv.Itoa(i)).UI.ToInput().SetTextWithoutEvent(fieldText(reflect.ValueOf(x)))
	}
}

func (w *Workspace) readCoordinates(prefix string) (p matrix.Vec3, err error) {
	for i := range p {
		if err = setValue(reflect.ValueOf(&p[i]).Elem(), w.el(prefix+strconv.Itoa(i)).UI.ToInput().Text()); err != nil {
			return p, err
		}
	}
	return p, nil
}

func (w *Workspace) showPoints() {
	n := len(w.op.Points)
	lattice := w.op.Tool == "lattice"
	w.show("pointControls", n > 0, "group")
	handles := w.op.Tool == "drawSpline" && (w.op.DrawMode == "tangent" || w.op.Mode == "curve" || w.op.Mode == "closedCurve")
	w.show("pointTangent", handles, "propertyRow")
	river := w.op.Tool == "water" && (w.op.Mode == "river" || w.op.Mode == "")
	w.show("pointWater", river, "propertyRow")
	w.show("pointOrder", !lattice, "propertyRow")
	w.show("pointAdd", !lattice || n == 0)
	w.pointIndex = max(0, min(w.pointIndex, n-1))
	i := w.pointIndex
	if lattice {
		w.label("pointAdd", w.messages().Label("editor.terrain.editCage", "Edit cage"))
		w.label("pointCount", w.messages().FormatLabel("editor.terrain.report.offsets", "{n} cage offsets", localization.Args{"n": n}))
		if dims, err := terrain.LatticeResolution(w.op); err == nil {
			w.label("pointLabel", fmt.Sprintf("X%d Y%d Z%d", i%dims[0]+1, i/dims[0]%dims[1]+1, i/(dims[0]*dims[1])+1))
		}
	} else {
		w.label("pointAdd", w.messages().Label("editor.terrain.addPoint", "Add point"))
		w.label("pointCount", w.messages().FormatLabel("editor.terrain.report.points", "{n} points", localization.Args{"n": n}))
		w.label("pointLabel", w.messages().Label("editor.terrain.position", "Position"))
	}
	if n != 0 {
		w.writeCoordinates("point", i, w.op.Points[i])
		if river {
			profile := w.op.WaterProfile()
			if i < len(w.op.WaterKnots) {
				profile = w.op.WaterKnots[i]
			}
			for axis, value := range profile {
				w.el("waterKnot" + strconv.Itoa(axis)).UI.ToInput().SetTextWithoutEvent(fieldText(reflect.ValueOf(value)))
			}
		}
		if handles {
			var tangent matrix.Vec3
			if i < len(w.op.PathTangents) {
				tangent = w.op.PathTangents[i]
			}
			for axis, value := range tangent {
				w.el("tangent" + strconv.Itoa(axis)).UI.ToInput().SetTextWithoutEvent(fieldText(reflect.ValueOf(value)))
			}
		}
	}
}

func (w *Workspace) point(action string) {
	op := &w.op
	n, i := len(op.Points), w.pointIndex
	if w.navigate("point", action, &w.pointIndex, n) {
		w.showPoints()
		w.view.showPath()
		return
	}
	if action != "add" && action != "clear" && (i < 0 || i >= n) {
		return
	}
	switch action {
	case "add":
		if op.Tool == "lattice" {
			// Materialize the implicit bend without changing the surface.
			c, err := newLatticeCage(*op)
			if err != nil {
				w.status(w.inputDiagnostic(err))
				return
			}
			c.materialize(op)
		} else {
			op.Points = append(op.Points, op.Center)
			if len(op.WaterKnots) > 0 {
				op.WaterKnots = append(op.WaterKnots, op.WaterProfile())
			}
			if len(op.PathTangents) > 0 {
				op.PathTangents = append(op.PathTangents, matrix.Vec3{})
			}
			w.pointIndex = n
		}
	case "waterReset":
		op.WaterKnots = nil
	case "waterKnot":
		p, err := w.readCoordinates("waterKnot")
		if err != nil || p.X() <= 0 || p.Y() < 0 {
			w.status(w.messages().Label("editor.terrain.enterPositiveWidthNonnegativeDepthAndSigned", "Enter positive width, nonnegative depth and signed speed."))
			w.showPoints()
			return
		}
		if len(op.WaterKnots) == 0 {
			op.WaterKnots = make([]matrix.Vec3, n)
			for j := range op.WaterKnots {
				op.WaterKnots[j] = op.WaterProfile()
			}
		}
		op.WaterKnots[i] = p
	case "tangent":
		p, err := w.readCoordinates("tangent")
		if err != nil {
			w.status(w.inputDiagnostic(err))
			w.showPoints()
			return
		}
		if len(op.PathTangents) == 0 {
			op.PathTangents = make([]matrix.Vec3, n)
		}
		op.PathTangents[i] = p
	case "edit":
		p, err := w.readCoordinates("point")
		if err != nil {
			w.status(w.inputDiagnostic(err))
			w.showPoints()
			return
		}
		op.Points[i] = p
	case "insert":
		op.Points = slices.Insert(op.Points, i+1, op.Center)
		if len(op.WaterKnots) > 0 {
			op.WaterKnots = slices.Insert(op.WaterKnots, i+1, op.WaterProfile())
		}
		if len(op.PathTangents) > 0 {
			op.PathTangents = slices.Insert(op.PathTangents, i+1, matrix.Vec3{})
		}
		w.pointIndex++
	case "remove":
		op.Points = slices.Delete(op.Points, i, i+1)
		if len(op.WaterKnots) > 0 {
			op.WaterKnots = slices.Delete(op.WaterKnots, i, i+1)
		}
		if len(op.PathTangents) > 0 {
			op.PathTangents = slices.Delete(op.PathTangents, i, i+1)
		}
	case "earlier", "later":
		next := i - 1
		if action == "later" {
			next = i + 1
		}
		if next < 0 || next >= n {
			return
		}
		op.Points[i], op.Points[next] = op.Points[next], op.Points[i]
		if len(op.WaterKnots) > 0 {
			op.WaterKnots[i], op.WaterKnots[next] = op.WaterKnots[next], op.WaterKnots[i]
		}
		if len(op.PathTangents) > 0 {
			op.PathTangents[i], op.PathTangents[next] = op.PathTangents[next], op.PathTangents[i]
		}
		w.pointIndex = next
	case "clear":
		op.Points = nil
		op.PathTangents = nil
		op.WaterKnots = nil
	}
	w.showTool()
	if w.preview != nil {
		w.refreshTrial()
	} else {
		w.view.showPath()
	}
}

func (w *Workspace) showPins(f *terrain.Foliage) {
	n := len(f.Pins)
	w.show("pinPanel", n != 0, "group")
	w.label("pinCount", w.messages().FormatLabel("editor.terrain.report.pins", "{n} pins and exclusions", localization.Args{"n": n}))
	if n == 0 {
		w.pinIndex = 0
		return
	}
	w.pinIndex = min(max(0, w.pinIndex), n-1)
	pin := f.Pins[w.pinIndex]
	p, attached := pin.Anchor(&w.session.Mesh)
	if !attached && pin.HasAnchor {
		p = pin.LastAnchor
	}
	status := terrainFeedback(w.messages(), "Detached")
	if attached {
		status = w.messages().FormatLabel("editor.terrain.input.face", "Face {id}", localization.Args{"id": pin.Face + 1})
	}
	if pin.Hidden {
		status = terrainFeedback(w.messages(), "Excluded")
	} else if pin.Suppressed {
		status = terrainFeedback(w.messages(), "Filtered")
	}
	w.writeCoordinates("pin", w.pinIndex, p)
	w.label("pinInfo", fmt.Sprintf("%s · ID %d", status, pin.Candidate))
	corners := pin.Corners
	for i := range corners {
		corners[i]++
	}
	w.el("pinInfo").SetAttribute("title", w.messages().FormatLabel("editor.terrain.input.pin", "Face {id}, vertices {vertices}, weights {weights}", localization.Args{"id": pin.Face + 1, "vertices": fmt.Sprint(corners), "weights": fmt.Sprint(pin.Weights)}))
}

func (w *Workspace) pinAction(action string) {
	if w.species < 0 || w.species >= len(w.session.Doc.Foliage) {
		return
	}
	f := &w.session.Doc.Foliage[w.species]
	if action == "invalid" || action == "snap" {
		w.repairPlants(action)
		return
	}
	if w.navigate("pin", action, &w.pinIndex, len(f.Pins)) {
		w.showPins(f)
		return
	}
	if w.pinIndex < 0 || w.pinIndex >= len(f.Pins) {
		return
	}
	pin := f.Pins[w.pinIndex]
	if action == "reset" {
		w.plants.selected = nil
		err := w.session.EditFoliage(w.species, terrain.FoliageEdit{Action: "reset", Candidates: []uint64{pin.Candidate}})
		w.outcome(err, "Reset foliage pin.")
		return
	}
	if f.Hidden || pin.Hidden {
		w.status(w.messages().Label("editor.terrain.showTheSpeciesOrRemoveItsExclusion", "Show the species or remove its exclusion first."))
		return
	}
	if action == "select" {
		if pin.Suppressed {
			w.status(w.messages().Label("editor.terrain.reapplyTheFiltersOrMoveThePin", "Reapply the filters or move the pin to restore it."))
			return
		}
		if _, attached := pin.Anchor(&w.session.Mesh); !attached {
			w.status(w.messages().Label("editor.terrain.enterATargetAndClickMoveTo", "Enter a target and click Move to reattach the pin."))
			return
		}
		w.plants.selected = map[uint64]bool{pin.Candidate: true}
		w.showPlacements(true)
		w.view.showSelection()
		w.status(w.messages().Label("editor.terrain.pinSelectedChooseMoveToPlaceIt", "Pin selected. Choose Move to place it on the surface."))
		return
	}
	p, err := w.readCoordinates("pin")
	if err == nil {
		err = w.session.EditFoliage(w.species, terrain.FoliageEdit{Action: "reattach", Center: p, Candidates: []uint64{pin.Candidate}})
	}
	w.outcome(err, "Moved pin to the nearest surface.")
}

func (w *Workspace) showChannels() {
	picker := w.el("channelList").UI.ToSelect()
	current := picker.Value()
	picker.ClearOptions()
	names := slices.Sorted(maps.Keys(w.session.Mesh.Weights))
	w.show("channelPanel", len(names) > 0, "group")
	if len(names) == 0 {
		w.label("channels", w.messages().Label("editor.terrain.noPaintedChannels", "No painted channels"))
		return
	}
	for _, name := range names {
		picker.AddOption(name, name)
	}
	picker.PickOptionWithoutEvent(max(0, slices.Index(names, current)))
	w.channelAction("select")
}

func (w *Workspace) channelAction(action string) {
	name := w.el("channelList").UI.ToSelect().Value()
	values := w.session.Mesh.Weights[name]
	if len(values) == 0 {
		return
	}
	switch action {
	case "select":
		lo, hi, count := values[0], values[0], 0
		for _, v := range values {
			lo, hi = min(lo, v), max(hi, v)
			if v > 0 {
				count++
			}
		}
		info := w.messages().FormatLabel("editor.terrain.input.vertices", "{min} to {max} · {count} vertices", localization.Args{"min": fmt.Sprintf("%.3g", lo), "max": fmt.Sprintf("%.3g", hi), "count": count})
		w.label("channels", info)
		w.el("channels").SetAttribute("title", w.messages().FormatLabel("editor.terrain.input.positive", "{name} · {info} with positive weight", localization.Args{"name": name, "info": info}))
	case "view":
		w.view.mode, w.view.channel = mask, name
		w.label("display", terrainLabel(w.messages(), displayNames[mask]))
		w.view.refresh()
	case "paint", "mask":
		if action == "paint" {
			w.selectTool("paint")
			w.op.Channel = name
		} else if w.el("rowopMask").HasClass("hidden") {
			w.status(w.messages().Label("editor.terrain.chooseAToolThatSupportsAMask", "Choose a tool that supports a mask first."))
			return
		} else {
			w.op.Mask = name
		}
		w.view.channel = ""
		w.showTool()
		if w.preview != nil {
			w.refreshTrial()
		} else {
			w.view.refresh()
		}
	case "layer":
		w.editLayer(func(v any) error { v.(*terrain.Layer).Mask = name; return nil })
	case "species":
		w.editSpecies(func(v any) error { v.(*terrain.Foliage).Mask = name; return nil })
	}
}
