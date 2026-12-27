// Copyright (c) 2015-present Brent Farris. MIT License.

package mesh_terrain_workspace

import (
	"fmt"
	"slices"

	"kaijuengine.com/editor/mesh_terrain"
	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
	"kaijuengine.com/tinybvh"
)

// Picking uses the full editable surface, including vertical faces and
// overhangs. The BVH borrows these arrays, so keep them independent of undo.
type terrainPicker struct {
	tree    tinybvh.BVH
	points  []matrix.Vec3
	indices []uint32
}

func (p *terrainPicker) sync(m *mesh_terrain.Mesh) error {
	if len(m.Indices) == 0 {
		*p = terrainPicker{}
		return nil
	}
	if len(p.points) == len(m.Positions) && slices.Equal(p.indices, m.Indices) {
		if slices.Equal(p.points, m.Positions) {
			return nil
		}
		copy(p.points, m.Positions)
		return p.tree.Refit()
	}
	p.points = slices.Clone(m.Positions)
	p.indices = slices.Clone(m.Indices)
	return p.tree.Build(p.points, p.indices, tinybvh.Options{Builder: tinybvh.Quick})
}

type terrainHit struct {
	point, normal matrix.Vec3
	face          int
	weights       matrix.Vec3
}

func (p *terrainPicker) pick(ray geometry.Ray, limit matrix.Float) (terrainHit, bool) {
	hit, ok := p.tree.IntersectFront(tinybvh.Ray{Origin: ray.Origin, Direction: ray.Direction, Limit: limit}, false)
	if !ok {
		return terrainHit{}, false
	}
	ids := p.indices[hit.Prim*3:][:3]
	a, b, c := p.points[ids[0]], p.points[ids[1]], p.points[ids[2]]
	return terrainHit{
		point:   ray.Point(hit.T),
		normal:  b.Subtract(a).Cross(c.Subtract(a)).Normal(),
		face:    int(hit.Prim),
		weights: matrix.Vec3{1 - hit.U - hit.V, hit.U, hit.V},
	}, true
}

func (h terrainHit) describe(m *mesh_terrain.Mesh, channel string) string {
	part := 0
	if h.face < len(m.Sections) {
		part = m.Sections[h.face]
	}
	text := fmt.Sprintf("X %.2f   Y %.2f   Z %.2f    Face %d   Section %d", h.point[0], h.point[1], h.point[2], h.face+1, part)
	if values := m.Weights[channel]; len(values) > 0 {
		var weight matrix.Float
		for i, b := range h.weights {
			weight += b * values[m.Indices[h.face*3+i]]
		}
		text += fmt.Sprintf("   %s %.2f", channel, weight)
	}
	return text
}

type brushDrag struct {
	session *mesh_terrain.Session
	start   terrainHit
	last    matrix.Vec3
	ray     geometry.Ray
	moving  bool
	section int
	stamps  int
	labels  map[string]bool
	suffix  int
}

// Each stamp is editable on its own. Keep a named stroke's operations
// addressable by targetLabel, including when a loaded tool is reused.
func (d *brushDrag) stampLabel(label string) string {
	if label == "" {
		return ""
	}
	if d.labels == nil {
		layer := d.session.Layer(d.session.Active)
		if layer == nil {
			return label
		}
		d.labels = make(map[string]bool)
		d.suffix = 2
		for _, op := range layer.Operations {
			d.labels[op.Label] = true
		}
	}
	name := label
	for d.labels[name] {
		name = fmt.Sprintf("%s %d", label, d.suffix)
		d.suffix++
	}
	d.labels[name] = true
	return name
}

// Knots belong to the current tool draft. Updating a saved modifier still
// goes through the normal Apply or Update action.
type knotDrag struct {
	index    int
	session  *mesh_terrain.Session
	original mesh_terrain.Operation
}

func (v *terrainViewport) finishKnot(cancel bool) {
	d, w := v.knot, v.w
	if d == nil {
		return
	}
	v.knot = nil
	if w.session != d.session || w.op.Tool != d.original.Tool || w.op.Mode != d.original.Mode {
		return
	}
	if cancel {
		w.op = d.original
	}
	if w.opened {
		w.showTool()
		if w.Host.HasRenderer() {
			v.showPath()
		}
	}
}

func (v *terrainViewport) editKnot(hit terrainHit, left, ctrl, shift bool) bool {
	w := v.w
	if left && (ctrl || shift) && len(w.op.Points) > 0 {
		best := 0
		for i, p := range w.op.Points {
			if p.Distance(hit.point) < w.op.Points[best].Distance(hit.point) {
				best = i
			}
		}
		w.pointIndex = best
		v.knot = &knotDrag{index: best, session: w.session, original: w.op}
		w.op.Points = slices.Clone(w.op.Points)
		if shift {
			w.op.Points = slices.Delete(w.op.Points, best, best+1)
			v.finishKnot(false)
			return true
		}
	}
	d := v.knot
	if d == nil {
		return false
	}
	if d.session != w.session || d.index >= len(w.op.Points) || d.original.Tool != w.op.Tool || d.original.Mode != w.op.Mode {
		v.knot = nil
		return false
	}
	if w.op.Points[d.index] != hit.point {
		w.op.Center = hit.point
		if w.op.Mode != "lasso" {
			w.op.Normal = hit.normal
		}
		w.op.Points[d.index] = hit.point
		if w.Host.HasRenderer() {
			v.showPath()
		}
	}
	return true
}

func (v *terrainViewport) blur() {
	v.camera.StopFlyCamera()
	v.hideCursor()
	v.finishStroke(true)
	v.endFoliageStroke(true)
	v.finishKnot(true)
}

func (v *terrainViewport) finishStroke(cancel bool) {
	if v.drag == nil {
		return
	}
	d := v.drag
	v.drag = nil
	if cancel || d.stamps == 0 {
		d.session.CancelStroke()
	} else {
		d.session.EndStroke()
		v.w.operation = -1
	}
	v.w.changed()
}

func (v *terrainViewport) update(dt float64) {
	w := v.w
	v.pollClusters()
	if !v.layout() || w.IsFocusedOnInput() || w.session == nil {
		v.blur()
		return
	}
	if v.mode == clusters && (v.cook.pending != nil || len(v.cook.drawings) > 0) {
		v.inspect("")
	}
	mouse, kb := &w.Host.Window.Mouse, &w.Host.Window.Keyboard
	left := mouse.Pressed(hid.MouseButtonLeft)
	for _, key := range kb.KeyPresses() {
		if key.Key == hid.KeyboardKeyEscape {
			w.cancelTrial()
			v.finishStroke(true)
			v.endFoliageStroke(true)
			v.finishKnot(true)
			v.hideCursor()
			return
		}
		if v.hovered && v.drag == nil && !key.Ctrl && !key.Alt && !key.Meta {
			switch key.Key {
			case hid.KeyboardKeyF:
				v.frame()
			case hid.KeyboardKeyOpenBracket, hid.KeyboardKeyCloseBracket:
				if w.preview != nil {
					continue
				}
				scale := matrix.Float(1.2)
				if key.Key == hid.KeyboardKeyOpenBracket {
					scale = 1 / scale
				}
				w.op.Radius = matrix.Clamp(w.op.Radius*scale, .001, 1e6)
				w.showTool()
			}
		}
	}
	if !left && !mouse.Held(hid.MouseButtonLeft) {
		v.endFoliageStroke(false)
		v.finishKnot(false)
	}
	if v.drag != nil {
		if v.drag.session != w.session {
			v.finishStroke(true)
		} else if !left && !mouse.Held(hid.MouseButtonLeft) {
			v.finishStroke(false)
		}
	}
	if v.camera.Update(w.Host, dt) || !v.hovered || kb.HasAlt() || w.UiMan.Group.HasRequests() {
		v.inspect(v.overview)
		v.hideCursor()
		return
	}
	ray := v.camera.RayCast(mouse)
	hit, ok := v.picker.pick(ray, matrix.Float(v.camera.Camera().FarPlane()))
	if d := v.drag; d != nil && d.moving && !kb.HasShift() {
		// A view-aligned plane lets the pointer drag the mesh vertically,
		// even if the pointer has moved past its silhouette.
		hit = d.start
		hit.point, ok = ray.PlaneHit(d.start.point, cameras.ViewForward(v.camera.Camera()))
	}
	brush := mesh_terrain.IsBrush(w.op.Tool) && w.op.Tool != "attribute"
	brush = brush || w.op.Tool == "split" && w.op.Radius > 0
	lasso := (w.op.Tool == "paint" || w.op.Tool == "vertexPaint") && w.op.Mode == "lasso"
	brush = brush && !lasso
	if !ok {
		v.hideCursor()
		v.inspect(v.overview)
		if w.preview == nil && !brush && !lasso && left && w.op.Tool != "foliage" && w.op.Tool != "inspect" {
			if point, ok := ray.PlaneHit(matrix.Vec3{}, matrix.Vec3Up()); ok {
				w.place(point, matrix.Vec3Up())
			}
		}
		return
	}
	v.inspect(hit.describe(&w.previewSession().Mesh, v.weightChannel()))
	if left && w.op.Tool == "inspect" {
		w.inspectHit(hit)
	}
	if w.preview != nil {
		v.hideCursor()
		return
	}
	if w.op.Tool == "foliage" {
		v.foliageInput(hit, left, mouse.Held(hid.MouseButtonLeft), kb.HasCtrlOrMeta())
		return
	}
	if !brush {
		v.hideCursor()
		if w.op.Tool == "editAttributes" {
			if left {
				w.op.Mode, w.op.Section = "section", 0
				if hit.face < len(w.session.Mesh.Sections) {
					w.op.Section = w.session.Mesh.Sections[hit.face]
				}
				w.showTool()
				w.status(fmt.Sprintf("Selected section %d for normal smoothing.", w.op.Section))
			}
			return
		}
		if (lasso || w.op.Tool == "spline" || w.op.Tool == "splineRemesh") && v.editKnot(hit, left, kb.HasCtrlOrMeta(), kb.HasShift()) {
			return
		}
		if left && w.op.Tool != "inspect" {
			w.place(hit.point, hit.normal)
		}
		return
	}
	if left && v.drag == nil {
		d := &brushDrag{session: w.session, start: hit, last: hit.point, ray: ray}
		switch w.op.Tool {
		case "move", "pull", "pullSharp":
			d.moving = true
		case "split":
			// The automatic destination is allocated once for the full
			// stroke, even when it crosses several existing sections.
			d.section = w.op.Section
			if d.section == 0 {
				d.section = 1
				for _, id := range w.session.Mesh.Sections {
					d.section = max(d.section, id+1)
				}
			}
		}
		w.session.BeginStroke()
		v.drag = d
	}
	oneClick := oneClickPaint(w.op) && !kb.HasShift()
	if v.drag != nil && (left || mouse.Moved() && !oneClick) {
		if err := v.stroke(hit, ray, kb.HasShift(), kb.HasCtrlOrMeta()); err != nil {
			v.finishStroke(true)
			w.status(err.Error())
		}
	}
	if oneClick {
		v.hideCursor()
	} else {
		v.showCursor(hit, kb.HasCtrlOrMeta())
	}
}

func oneClickPaint(op mesh_terrain.Operation) bool {
	if op.Tool == "paint" || op.Tool == "vertexPaint" {
		switch op.Mode {
		case "triangle", "flood", "section", "fill":
			return true
		}
	}
	return false
}

func stampOptions(op mesh_terrain.Operation, hit, start terrainHit, view matrix.Vec3, smooth, invert bool) mesh_terrain.Operation {
	op.Center, op.Normal = hit.point, hit.normal
	op.Points = nil
	if op.Tool == "split" {
		return op
	}
	if smooth {
		switch op.Tool {
		case "paint", "paintErase", "paintSmooth":
			op.Tool, op.Mode = "paintSmooth", ""
		case "vertexPaint":
			op.Mode = "smooth"
		case "heightSculpt", "heightFlatten", "heightSmooth", "slopeErode":
			op.Tool = "heightSmooth"
		default:
			op.Tool = "smooth"
		}
	} else if invert {
		op.Strength = -op.Strength
	}
	op.Brush.HitFace = 0
	if op.Mode != "fill" && (op.Brush.Connected || oneClickPaint(op)) {
		op.Brush.HitFace = hit.face + 1
	}
	switch op.Tool {
	case "flatten", "planeBrush":
		op.Normal = start.normal
		if op.Brush.PlaneOrigin == nil {
			op.Brush.PlaneOrigin = &start.point
		}
	case "sculptView":
		op.Normal = view.Negative()
	}
	return op
}

func (v *terrainViewport) stroke(hit terrainHit, ray geometry.Ray, smooth, invert bool) error {
	d, w := v.drag, v.w
	settings := w.op
	// Whole-region paint operations can legitimately have no radius. Shift
	// switches to a smoothing brush that needs a footprint and sample spacing.
	if smooth && oneClickPaint(settings) && settings.Radius <= 0 {
		settings.Radius = mesh_terrain.DefaultOperation(settings.Tool).Radius
	}
	step := max(.0001, settings.Radius*.24)
	distance := hit.point.Distance(d.last)
	moving := d.moving && !smooth
	if moving && distance < .00001 || !moving && d.stamps > 0 && distance < step {
		return nil
	}
	// Fill gaps on fast pointer motion by tracing intermediate rays, never
	// stamping a straight line through the space between separate surfaces.
	count := 1
	if !moving && d.stamps > 0 {
		count = int(min(12, matrix.Ceil(distance/step)))
	}
	for i := 1; i <= count; i++ {
		h := hit
		if i < count {
			t := matrix.Float(i) / matrix.Float(count)
			r := geometry.Ray{Origin: matrix.Vec3Lerp(d.ray.Origin, ray.Origin, t), Direction: matrix.Vec3Lerp(d.ray.Direction, ray.Direction, t).Normal()}
			var ok bool
			if h, ok = v.picker.pick(r, matrix.Float(v.camera.Camera().FarPlane())); !ok {
				continue
			}
		}
		op := stampOptions(settings, h, d.start, cameras.ViewForward(v.camera.Camera()), smooth, invert)
		if op.Tool == "split" {
			op.Section = d.section
		}
		if moving {
			op.Center = d.last
			op.Delta = hit.point.Subtract(d.last)
		}
		op.Label = d.stampLabel(op.Label)
		if err := d.session.Apply(op); err != nil {
			return err
		}
		d.stamps++
	}
	d.last, d.ray = hit.point, ray
	v.refresh()
	return nil
}
