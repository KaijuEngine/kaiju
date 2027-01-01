// Copyright (c) 2026 Brent Farris. MIT License.
package material_workspace

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	ms "kaijuengine.com/editor/authoring/materialstudio"
	"kaijuengine.com/localization"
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
		w.status(w.messages().Label("editor.panel.edited", "Edited ") + c.Layer + " · " + c.Axis)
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
		r.choose(r.w.messages().Label("editor.panel.effect", "Effect"), w.messages().Label("editor.material.help.surfaceLayer", "Choose the layer to edit. Sculpt changes its lighting curve and Paint changes where the layer is visible."), ids, x.layer, w.chooseSurfaceLayer)
	}
	add := func(effect string) {
		if w.edit(func(s *ms.State) error { return ms.AddLayer(&s.Doc, effect) }) {
			l := ms.Layers(w.state.Doc)
			w.chooseSurfaceLayer(l[len(l)-1].ID)
		}
	}
	r.pair(w.messages().Label("editor.material.help.highlight", "Add a highlight that follows the key light or a rim that brightens edges facing away from the camera."), "+ Highlight", func() { add("highlight") }, "+ Rim", func() { add("rim") })
	r.pair(w.messages().Label("editor.material.help.cel", "Add two-tone cel shading or a toon layer with adjustable bands and a minimum shadow brightness."), "+ Cel", func() { add("cel") }, "+ Toon", func() { add("toon") })
	if len(ids) == 0 {
		r.hint(w.messages().Label("editor.material.help.addLighting", "Add a lighting effect to start."))
		return
	}
	if x.tool == "Paint" {
		w.paintPanel(r)
		return
	}
	r.heading(r.w.messages().Label("editor.panel.lightResponse", "Light response"))
	r.hint(w.messages().Label("editor.material.help.dragEdge", "Choose a stop, then drag its boundary onto a point on the model."))
	c := w.currentCurve()
	r.chooseFixed(r.w.messages().Label("editor.panel.coordinate", "Coordinate"), w.messages().Label("editor.material.help.coordinate", "Choose what drives the color stops. Diffuse uses the surface facing the light, Highlight follows the reflection and Rim emphasizes grazing views."), []string{"diffuse", "highlight", "rim"}, c.Axis, func(v string) { c.Axis = v; x.axis = v; w.setCurve(c) })
	var labels []string
	for i, s := range c.Stops {
		labels = append(labels, fmt.Sprintf("%d   %.3f", i+1, s.Position))
	}
	x.stop = max(0, min(x.stop, len(labels)-1))
	i := x.stop
	r.choose(r.w.messages().Label("editor.panel.stop", "Stop"), w.messages().Label("editor.material.help.stop", "Choose which color or boundary to edit. Drag on the model to move the selected boundary to a sampled lighting value."), labels, labels[i], func(v string) { x.stop = slices.Index(labels, v); w.refresh() })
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
	r.color(w.messages().Label("editor.material.help.stopColor", "Sets the RGB color at this stop. The first stop supplies the base color before the first transition."), s.Color[:], func(v []matrix.Float) { s.Color = matrix.Vec3(v); w.setCurve(c) })
	if i > 0 {
		r.chooseFixed(r.w.messages().Label("editor.panel.transition", "Transition"), w.messages().Label("editor.material.help.transition", "Choose how the previous color changes into this one. Step switches at the edge, Linear blends evenly and Smooth eases the blend."), modes, s.Mode, func(v string) { s.Mode = v; w.setCurve(c) })
		r.vector(r.w.messages().Label("editor.panel.edgeWidth", "Edge / width"), w.messages().Label("editor.material.help.width", "Edge is the lighting value where this color takes over. Width extends the transition back toward the previous stop. Step ignores width."), []matrix.Float{s.Position, s.Width}, func(v []matrix.Float) { s.Position, s.Width = v[0], v[1]; w.setCurve(c) })
	} else {
		r.hint(w.messages().Label("editor.material.help.baseStop", "This is the base color. Select a later stop to move its edge."))
	}
	r.pair(w.messages().Label("editor.material.help.insertStop", "Insert a stop halfway between neighboring colors and positions, or delete the selected stop. Keep the base and at least one edge."), "Insert stop", func() {
		j := min(i+1, len(c.Stops)-1)
		a, b := c.Stops[j-1], c.Stops[j]
		b.Color = a.Color.Add(b.Color).Scale(.5)
		b.Position = (a.Position + b.Position) * .5
		c.Stops = slices.Insert(c.Stops, j, b)
		x.stop = j
		w.setCurve(c)
	}, "Remove stop", func() {
		if len(c.Stops) <= 2 || i == 0 {
			w.status(w.messages().Label("editor.material.help.keepBase", "Keep the base and at least one edge."))
			return
		}
		c.Stops = slices.Delete(c.Stops, i, i+1)
		w.setCurve(c)
	})
	r.button(r.w.messages().Label("editor.panel.openResponseGraph", "Open response graph"), w.messages().Label("editor.material.help.responseGraph", "Open the local graph that implements this layer's lighting response."), func() { w.showTab("graph"); w.graph.Enter(c.Layer + ".local") })
}

const uvOriginHelp = "Sets the integer U and V coordinates of the first tile. Negative values include tiles below or left of the UV origin."
const uvTilesHelp = "Sets how many whole tiles to cover along U and V, starting at the chosen origin."

func (w *Workspace) paintPanel(r controls) {
	x := &w.exploration
	mask := w.currentMask()
	setup := setupFor(mask)
	r.heading(r.w.messages().Label("editor.panel.maskTiles", "Mask tiles"))
	update := func(next ms.PaintMask) {
		if x.busy {
			w.status(w.messages().Label("editor.material.help.waitBrush", "Wait for the previous brush stroke."))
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
	r.choose(r.w.messages().Label("editor.panel.texelsTile", "Texels / tile"), w.messages().Label("editor.material.help.texels", "Sets the width and height of each UV tile in texels. Higher resolution preserves finer brush marks and uses more texture memory."), options, strconv.Itoa(setup.resolution), func(s string) {
		next := mask
		next.Resolution, _ = strconv.Atoi(s)
		update(next)
	})
	grid := func(label, help string, pair [2]int, set func(*ms.PaintMask, [2]int)) {
		r.vector(label, help, []matrix.Float{matrix.Float(pair[0]), matrix.Float(pair[1])}, func(v []matrix.Float) {
			if len(v) != 2 || v[0] != matrix.Floor(v[0]) || v[1] != matrix.Floor(v[1]) {
				w.status(w.messages().Label("editor.material.help.wholeTiles", "Use integer UV tiles."))
				w.refresh()
				return
			}
			next := mask
			set(&next, [2]int{int(v[0]), int(v[1])})
			update(next)
		})
	}
	grid(w.messages().Label("editor.material.more.uvOrigin", "UV origin"), w.messages().Label("editor.material.help.originUV", uvOriginHelp), setup.origin, func(m *ms.PaintMask, v [2]int) { m.Origin = v })
	grid(w.messages().Label("editor.material.more.tilesUV", "Tiles U / V"), w.messages().Label("editor.material.help.tilesUV", uvTilesHelp), setup.tiles, func(m *ms.PaintMask, v [2]int) { m.Tiles = v })
	width, height, _ := mask.Dimensions()
	r.hint(w.messages().FormatLabel("editor.material.more.mask", "{width} × {height} texels · {used}/{total} pages", localization.Args{"width": width, "height": height, "used": len(mask.TextureIDs()), "total": ms.MaxMaskPages}))
	info := w.preview.checkUV()
	r.button(r.w.messages().Label("editor.panel.fitToMesh", "Fit to mesh"), w.messages().Label("editor.material.help.fit", "Adjust the mask origin and tile counts to cover the preview mesh's UV coordinates."), func() {
		next, err := info.fit(mask)
		if err != nil {
			w.report(err)
			return
		}
		update(next)
	})
	if info.setup.origin == setup.origin && info.setup.tiles == setup.tiles {
		for _, warning := range info.warnings {
			r.hint(w.diagnostic(warning))
		}
	}
	r.heading(r.w.messages().Label("editor.panel.uVBrush", "UV brush"))
	r.hint(w.messages().Label("editor.material.help.chart", "Brush and eraser stay inside the touched UV chart. Overlapping surfaces share marks."))
	r.check(r.w.messages().Label("editor.panel.erase", "Erase"), w.messages().Label("editor.material.help.erase", "Remove coverage from the layer mask along a stroke. Turn off to paint coverage back in."), x.brush.Erase, func(b bool) { x.brush.Erase = b })
	r.check(r.w.messages().Label("editor.panel.wrapU", "Wrap U"), w.messages().Label("editor.material.help.wrapU", "Wrap brush marks across the left and right boundaries of the mask so painting continues on the opposite edge."), x.brush.WrapU, func(b bool) { x.brush.WrapU = b })
	r.check(r.w.messages().Label("editor.panel.wrapV", "Wrap V"), w.messages().Label("editor.material.help.wrapV", "Wrap brush marks across the top and bottom boundaries of the mask so painting continues on the opposite edge."), x.brush.WrapV, func(b bool) { x.brush.WrapV = b })
	r.check(r.w.messages().Label("editor.panel.penPressure", "Pen pressure"), w.messages().Label("editor.material.help.pressure", "Use stylus pressure to multiply brush strength along the stroke. Light pressure leaves a weaker mark."), x.penPressure, func(b bool) { x.penPressure = b })
	for _, control := range []struct {
		name, help string
		target     *matrix.Float
		lo, hi     matrix.Float
	}{
		{w.messages().Label("editor.studio.radius", "Radius"), w.messages().Label("editor.material.help.radius", "Sets brush radius in UV tiles. A radius of 0.5 spans one full tile across the brush diameter."), &x.brush.Radius, 1.0 / matrix.Float(setup.resolution), 1},
		{w.messages().Label("editor.material.more.hardness", "Hardness"), w.messages().Label("editor.material.help.hardness", "Sets how much of the brush stays at full strength before fading at the edge. A value of 1 gives a hard edge."), &x.brush.Hardness, 0, 1},
		{w.messages().Label("editor.field.strength", "Strength"), w.messages().Label("editor.material.help.strength", "Sets the maximum coverage added or erased by a stroke before pressure and edge falloff."), &x.brush.Strength, 0, 1},
		{w.messages().Label("editor.terrain.spacing", "Spacing"), w.messages().Label("editor.material.help.spacing", "Sets the distance between brush stamps as a multiple of radius. Smaller values place stamps closer together."), &x.brush.Spacing, .05, 2},
	} {
		r.labeledSlider(control.name, control.help, *control.target, control.lo, control.hi, false, func(v matrix.Float, _ bool) { *control.target = v })
	}
	if len(mask.Strokes) == 0 {
		return
	}
	labels := make([]string, len(mask.Strokes))
	for i, s := range mask.Strokes {
		kind := w.fixedCaption("Paint")
		if s.Erase {
			kind = w.fixedCaption("Erase")
		}
		labels[i] = fmt.Sprintf("%d  %s · %d", i+1, kind, len(s.Points))
	}
	x.stroke = min(max(0, x.stroke), len(labels)-1)
	idx := x.stroke
	r.heading(r.w.messages().Label("editor.panel.strokeHistory", "Stroke history"))
	load := func() {
		x.brush = mask.Strokes[x.stroke]
		x.brush.Points, x.brush.Pressure = nil, nil
		x.brush.Chart = ""
		w.refresh()
	}
	r.choose(r.w.messages().Label("editor.panel.stroke", "Stroke"), w.messages().Label("editor.material.help.stroke", "Select a recorded stroke and load its brush settings. Changing the brush alone leaves the recorded stroke intact."), labels, labels[idx], func(v string) { x.stroke = slices.Index(labels, v); load() })
	r.button(r.w.messages().Label("editor.panel.loadBrushFromStroke", "Load brush from stroke"), w.messages().Label("editor.material.help.loadBrush", "Restore brush settings from the selected stroke while keeping its recorded path in the mask."), load)
	save := func() { w.commitPaint(mask, nil, ms.Stroke{}, nil) }
	r.pair(w.messages().Label("editor.material.help.repaint", "Repaint the selected stroke using the current brush and its original path and pressure, or delete it and rebuild the mask."), "Apply brush", func() {
		stroke := x.brush
		stroke.Points = mask.Strokes[idx].Points
		stroke.Pressure = mask.Strokes[idx].Pressure
		stroke.Chart = mask.Strokes[idx].Chart
		mask.Strokes[idx] = stroke
		save()
	}, "Delete stroke", func() { mask.Strokes = slices.Delete(mask.Strokes, idx, idx+1); save() })
}
