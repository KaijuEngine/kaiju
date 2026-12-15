// Copyright (c) 2026 Brent Farris. MIT License.
package material_workspace

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	ms "kaijuengine.com/editor/authoring/materialstudio"
	"kaijuengine.com/matrix"
)

func (w *Workspace) currentCurve() ms.LightingCurve {
	x := &w.exploration
	for _, c := range w.state.Lighting {
		if c.Layer == x.layer {
			c.Stops = slices.Clone(c.Stops)
			return c
		}
	}
	return ms.DefaultLighting(x.layer, x.axis)
}
func (w *Workspace) setCurve(c ms.LightingCurve) {
	if w.edit(func(s *ms.State) error { return ms.SetLighting(s, c) }) {
		w.status("Edited " + c.Layer + " · " + c.Axis)
	}
}
func (w *Workspace) currentMask() ms.PaintMask {
	for _, m := range w.state.Masks {
		if m.Layer == w.exploration.layer {
			m.Strokes = slices.Clone(m.Strokes)
			return m
		}
	}
	mask := ms.PaintMask{Layer: w.exploration.layer}
	if p := w.exploration.paint; p.layer == mask.Layer {
		mask.Resolution, mask.Origin, mask.Tiles = p.resolution, p.origin, p.tiles
	}
	return mask
}
func (w *Workspace) chooseSurfaceLayer(id string) {
	x := &w.exploration
	x.layer, x.stop, x.stroke = id, 1, 0
	x.axis = "diffuse"
	if strings.Contains(id, "highlight") || strings.Contains(id, "coat") {
		x.axis = "highlight"
	} else if strings.Contains(id, "rim") {
		x.axis = "rim"
	}
	w.refresh()
}
func (w *Workspace) surfacePanel(r controls) {
	x := &w.exploration
	var ids []string
	for _, l := range ms.Layers(w.state.Doc) {
		ids = append(ids, l.ID)
	}
	if len(ids) > 0 {
		if !slices.Contains(ids, x.layer) || x.axis == "" {
			id := x.layer
			if !slices.Contains(ids, id) {
				id = ids[len(ids)-1]
			}
			w.chooseSurfaceLayer(id)
		}
		r.choose("Effect", ids, x.layer, w.chooseSurfaceLayer)
	}
	add := func(effect string) {
		if w.edit(func(s *ms.State) error { return ms.AddLayer(&s.Doc, effect) }) {
			l := ms.Layers(w.state.Doc)
			w.chooseSurfaceLayer(l[len(l)-1].ID)
		}
	}
	r.pair("+ Highlight", func() { add("highlight") }, "+ Rim", func() { add("rim") })
	r.pair("+ Cel", func() { add("cel") }, "+ Toon", func() { add("toon") })
	if len(ids) == 0 {
		r.hint("Add a lighting effect to start.")
		return
	}
	if x.tool == "Paint" {
		w.paintPanel(r)
		return
	}
	r.heading("Light response")
	r.hint("Choose a stop, then drag its boundary onto a point on the model.")
	c := w.currentCurve()
	r.choose("Coordinate", []string{"diffuse", "highlight", "rim"}, c.Axis, func(v string) { c.Axis = v; x.axis = v; w.setCurve(c) })
	var labels []string
	for i, s := range c.Stops {
		labels = append(labels, fmt.Sprintf("%d   %.3f", i+1, s.Position))
	}
	x.stop = max(0, min(x.stop, len(labels)-1))
	i := x.stop
	r.choose("Stop", labels, labels[i], func(v string) { x.stop = slices.Index(labels, v); w.refresh() })
	s := &c.Stops[i]
	w.plot(r, lightingTrack(c), true, s.Position, func(t matrix.Float) {
		best := matrix.Float(2)
		for i, k := range c.Stops {
			if d := matrix.Abs(t - k.Position); d < best {
				best = d
				x.stop = i
			}
		}
		w.refresh()
	})
	r.color(s.Color[:], func(v []matrix.Float) { s.Color = matrix.Vec3(v); w.setCurve(c) })
	if i > 0 {
		r.choose("Transition", modes, s.Mode, func(v string) { s.Mode = v; w.setCurve(c) })
		r.vector("Edge / width", []matrix.Float{s.Position, s.Width}, func(v []matrix.Float) { s.Position, s.Width = v[0], v[1]; w.setCurve(c) })
	} else {
		r.hint("This is the base color. Select a later stop to move its edge.")
	}
	r.pair("Insert stop", func() {
		j := min(i+1, len(c.Stops)-1)
		a, b := c.Stops[j-1], c.Stops[j]
		b.Color = a.Color.Add(b.Color).Scale(.5)
		b.Position = (a.Position + b.Position) * .5
		c.Stops = slices.Insert(c.Stops, j, b)
		x.stop = j
		w.setCurve(c)
	}, "Remove stop", func() {
		if len(c.Stops) <= 2 || i == 0 {
			w.status("Keep the base and at least one edge.")
			return
		}
		c.Stops = slices.Delete(c.Stops, i, i+1)
		w.setCurve(c)
	})
	r.button("Open response graph", func() { w.showTab("graph"); w.graph.Enter(c.Layer + ".local") })
}

func (w *Workspace) paintPanel(r controls) {
	x := &w.exploration
	mask := w.currentMask()
	setup := setupFor(mask)
	r.heading("Mask tiles")
	update := func(next ms.PaintMask) {
		if x.busy {
			w.status("Wait for the previous brush stroke.")
			w.refresh()
			return
		}
		if _, _, err := next.Dimensions(); err != nil {
			w.report(err)
			w.refresh()
			return
		}
		if len(next.Strokes) == 0 && len(mask.Strokes) == 0 {
			x.paint = setupFor(next)
			w.refresh()
			return
		}
		w.commitPaint(next, nil, ms.Stroke{}, nil)
	}
	options := []string{}
	for _, n := range []int{128, 256, 512, 1024, 2048, 4096} {
		candidate := mask
		candidate.Resolution = n
		if _, _, err := candidate.Dimensions(); err == nil {
			options = append(options, strconv.Itoa(n))
		}
	}
	r.choose("Texels / tile", options, strconv.Itoa(setup.resolution), func(s string) {
		next := mask
		next.Resolution, _ = strconv.Atoi(s)
		update(next)
	})
	grid := func(label string, pair [2]int, set func(*ms.PaintMask, [2]int)) {
		r.vector(label, []matrix.Float{matrix.Float(pair[0]), matrix.Float(pair[1])}, func(v []matrix.Float) {
			if len(v) != 2 || v[0] != matrix.Floor(v[0]) || v[1] != matrix.Floor(v[1]) {
				w.status("Use integer UV tiles.")
				w.refresh()
				return
			}
			next := mask
			set(&next, [2]int{int(v[0]), int(v[1])})
			update(next)
		})
	}
	grid("UV origin", setup.origin, func(m *ms.PaintMask, v [2]int) { m.Origin = v })
	grid("Tiles U / V", setup.tiles, func(m *ms.PaintMask, v [2]int) { m.Tiles = v })
	width, height, _ := mask.Dimensions()
	r.hint(fmt.Sprintf("%d × %d texels · %d/%d pages", width, height, len(mask.TextureIDs()), ms.MaxMaskPages))
	info := w.preview.checkUV()
	r.button("Fit to mesh", func() {
		next, err := info.fit(mask)
		if err != nil {
			w.report(err)
			return
		}
		update(next)
	})
	if info.setup.origin == setup.origin && info.setup.tiles == setup.tiles {
		for _, warning := range info.warnings {
			r.hint(warning)
		}
	}
	r.heading("UV brush")
	r.hint("Brush and eraser stay inside the touched UV chart. Overlapping surfaces share marks.")
	r.check("Erase", x.brush.Erase, func(b bool) { x.brush.Erase = b })
	r.check("Wrap U", x.brush.WrapU, func(b bool) { x.brush.WrapU = b })
	r.check("Wrap V", x.brush.WrapV, func(b bool) { x.brush.WrapV = b })
	r.check("Pen pressure", x.penPressure, func(b bool) { x.penPressure = b })
	for _, control := range []struct {
		name   string
		target *matrix.Float
		lo, hi matrix.Float
	}{
		{"Radius", &x.brush.Radius, 1.0 / matrix.Float(setup.resolution), 1}, {"Hardness", &x.brush.Hardness, 0, 1}, {"Strength", &x.brush.Strength, 0, 1}, {"Spacing", &x.brush.Spacing, .05, 2},
	} {
		r.heading(control.name)
		r.slider(*control.target, control.lo, control.hi, false, func(v matrix.Float, _ bool) { *control.target = v })
	}
	if len(mask.Strokes) == 0 {
		return
	}
	labels := make([]string, len(mask.Strokes))
	for i, s := range mask.Strokes {
		kind := "Paint"
		if s.Erase {
			kind = "Erase"
		}
		labels[i] = fmt.Sprintf("%d  %s · %d", i+1, kind, len(s.Points))
	}
	x.stroke = min(max(0, x.stroke), len(labels)-1)
	idx := x.stroke
	r.heading("Stroke history")
	load := func() {
		x.brush = mask.Strokes[x.stroke]
		x.brush.Points, x.brush.Pressure = nil, nil
		x.brush.Chart = ""
		w.refresh()
	}
	r.choose("Stroke", labels, labels[idx], func(v string) { x.stroke = slices.Index(labels, v); load() })
	r.button("Load brush from stroke", load)
	save := func() { w.commitPaint(mask, nil, ms.Stroke{}, nil) }
	r.pair("Apply brush", func() {
		stroke := x.brush
		stroke.Points = mask.Strokes[idx].Points
		stroke.Pressure = mask.Strokes[idx].Pressure
		stroke.Chart = mask.Strokes[idx].Chart
		mask.Strokes[idx] = stroke
		save()
	}, "Delete stroke", func() { mask.Strokes = slices.Delete(mask.Strokes, idx, idx+1); save() })
}
