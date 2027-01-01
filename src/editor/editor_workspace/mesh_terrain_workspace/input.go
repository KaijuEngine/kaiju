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

// The BVH borrows these arrays, so keep them independent of undo. A
// regional BVH maps compact triangles to original editable face IDs.
type terrainPicker struct {
	sourceFaces []int
	tree        tinybvh.BVH
	points      []matrix.Vec3
	indices     []uint32
	snapLines   [][2]matrix.Vec3
	snapAngle   matrix.Float
}

func (p *terrainPicker) sync(m *mesh_terrain.Mesh) error {
	p.sourceFaces = nil
	if len(m.Indices) == 0 {
		*p = terrainPicker{}
		return nil
	}
	if len(p.points) == len(m.Positions) && slices.Equal(p.indices, m.Indices) {
		if slices.Equal(p.points, m.Positions) {
			return nil
		}
		copy(p.points, m.Positions)
		p.snapLines = nil
		return p.tree.Refit()
	}
	p.snapLines = nil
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
	return p.pickSurface(ray, limit, false)
}

func (p *terrainPicker) pickSurface(ray geometry.Ray, limit matrix.Float, backfaces bool) (terrainHit, bool) {
	query := tinybvh.Ray{Origin: ray.Origin, Direction: ray.Direction, Limit: limit}
	var hit tinybvh.Hit
	var ok bool
	if backfaces {
		hit, ok = p.tree.Intersect(query)
	} else {
		hit, ok = p.tree.IntersectFront(query, false)
	}
	if !ok {
		return terrainHit{}, false
	}
	ids := p.indices[hit.Prim*3:][:3]
	face := int(hit.Prim)
	if len(p.sourceFaces) > 0 {
		face = p.sourceFaces[face]
	}
	a, b, c := p.points[ids[0]], p.points[ids[1]], p.points[ids[2]]
	return terrainHit{
		point:   ray.Point(hit.T),
		normal:  b.Subtract(a).Cross(c.Subtract(a)).Normal(),
		face:    face,
		weights: matrix.Vec3{1 - hit.U - hit.V, hit.U, hit.V},
	}, true
}

func (h terrainHit) describe(m *mesh_terrain.Mesh, channel string) string {
	if h.face < 0 {
		return fmt.Sprintf("X %.2f   Y %.2f   Z %.2f    Reference plane", h.point[0], h.point[1], h.point[2])
	}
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
	session     *mesh_terrain.Session
	start       terrainHit
	last        matrix.Vec3
	ray         geometry.Ray
	moving      bool
	moveActive  bool
	pinchCenter matrix.Vec3
	section     int
	stamps      int
	labels      map[string]bool
	suffix      int
	elapsed     float64
	filtered    geometry.Ray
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
	tangent  bool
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
			if len(w.op.WaterKnots) > 0 {
				w.op.WaterKnots = slices.Delete(slices.Clone(w.op.WaterKnots), best, best+1)
			}
			if len(w.op.PathTangents) > 0 {
				w.op.PathTangents = slices.Delete(slices.Clone(w.op.PathTangents), best, best+1)
			}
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
	if d.tangent {
		if len(w.op.PathTangents) == 0 {
			w.op.PathTangents = make([]matrix.Vec3, len(w.op.Points))
		}
		w.op.PathTangents[d.index] = hit.point.Subtract(w.op.Points[d.index]).Scale(3)
		if w.Host.HasRenderer() {
			v.showPath()
		}
		return true
	}
	if w.op.Points[d.index] != hit.point {
		w.op.Center = hit.point
		if w.op.Mode != "lasso" && w.op.Tool != "drawSpline" && !w.op.UsesInstanceCenters() {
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
	v.finishGizmo(true)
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
		v.w.rememberTool(d.session.Active, len(d.session.Layer(d.session.Active).Operations)-1, true)
		v.w.operation = -1
	}
	v.w.changed()
}

func (v *terrainViewport) endPointerGesture() {
	v.finishGizmo(false)
	v.lastElement = 0
	v.endFoliageStroke(false)
	v.finishKnot(false)
	v.finishStroke(false)
}

func (v *terrainViewport) update(dt float64) {
	w := v.w
	v.pollClusters()
	v.syncPlantVisibility()
	if !v.layout() || w.IsFocusedOnInput() || w.session == nil {
		v.blur()
		return
	}
	if v.mode == clusters && (v.cook.pending != nil || len(v.cook.drawings) > 0) {
		v.inspect("")
	}
	mouse, kb := &w.Host.Window.Mouse, &w.Host.Window.Keyboard
	left := mouse.Pressed(hid.MouseButtonLeft)
	held, moved := mouse.Held(hid.MouseButtonLeft), mouse.Moved()
	pen := &w.Host.Window.Stylus
	if mesh_terrain.IsBrush(w.op.Tool) {
		if pen.Cancelled {
			v.finishStroke(true)
			return
		}
		if pen.Pressed() || pen.Held() {
			tip := hid.NewMouse()
			tip.SetPosition(pen.SX, pen.SY, float32(w.Host.Window.Width()), float32(w.Host.Window.Height()))
			mouse = &tip
			left, held, moved = pen.Pressed(), pen.Held(), pen.Moved()
		}
	}
	setReference := false
	for _, key := range kb.KeyPresses() {
		if key.Key == hid.KeyboardKeyEscape {
			if v.gizmo != nil {
				v.finishGizmo(true)
				return
			}
			if w.finishModePreview(w.mode.AcceptOnEscape && !w.previewFromAutomation) {
				return
			}
			w.cancelTrial()
			v.finishStroke(true)
			v.endFoliageStroke(true)
			v.finishKnot(true)
			v.hideCursor()
			return
		}
		if v.hovered && v.drag == nil && w.preview == nil && key.Key == hid.KeyboardKeyT && mesh_terrain.IsHeightBrush(w.op.Tool) {
			setReference = true
		}
		if v.hovered && v.drag == nil && !key.Ctrl && !key.Alt && !key.Meta {
			switch key.Key {
			case hid.KeyboardKeyEnter, hid.KeyboardKeyReturn:
				if w.finishModePreview(true) {
					return
				}
			case hid.KeyboardKeyC:
				if hit, ok := v.picker.pick(v.camera.RayCast(mouse), matrix.Float(v.camera.Camera().FarPlane())); ok {
					v.camera.Camera().SetLookAt(hit.point)
					v.framePending = false
				}
			case hid.KeyboardKeyU:
				v.elements.Locked = !v.elements.Locked
				v.syncElements()
				if v.elements.Locked {
					w.status(w.messages().Label("editor.terrain.selectionLockedPressUToUnlock", "Selection locked. Press U to unlock."))
				} else {
					w.status(w.messages().Label("editor.terrain.selectionUnlocked", "Selection unlocked."))
				}
			case hid.KeyboardKeyDelete:
				if len(v.elements.IDs) > 0 && w.preview == nil && (w.op.Tool == "inspect" || w.op.Tool == "transform") {
					v.chooseEdit("delete", 0)
					return
				}
			case hid.KeyboardKeyEnd:
				if w.op.Tool == "foliage" && w.preview == nil {
					w.pinAction("snap")
					return
				}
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
				if w.op.Brush.AdaptiveSize > 0 {
					w.op.Brush.AdaptiveSize = matrix.Clamp(w.op.Brush.AdaptiveSize*scale, .00001, 10)
				} else {
					w.op.Radius = matrix.Clamp(w.op.Radius*scale, .001, 1e6)
				}
				w.showTool()
			}
		}
	}
	if v.drag != nil && v.drag.session != w.session {
		v.finishStroke(true)
	}
	if !left && !held {
		v.endPointerGesture()
	} else if left && mouse.Released(hid.MouseButtonLeft) {
		// Allow the initial stamp, then close its undo step before another tap.
		defer v.endPointerGesture()
	}
	if v.camera.Update(w.Host, dt) || !v.hovered || kb.HasAlt() || w.UiMan.Group.HasRequests() {
		v.inspect(v.overview)
		v.hideCursor()
		return
	}
	ray := v.camera.RayCast(mouse)
	if v.drag == nil && (v.gizmoInput(ray, left) || left && v.selectLatticePoint(ray)) {
		v.hideCursor()
		return
	}
	ray, moved = v.filterBrushRay(ray, moved)
	hit, ok := v.pickBrush(ray, w.op)
	if w.preview == nil && v.graph != nil && (w.op.Tool == "inspect" || w.op.Tool == "transform") && (left || held && v.elements.Drag == "path") {
		v.elementInput(hit, ok, left, kb.HasShift(), kb.HasCtrlOrMeta())
		return
	}
	hit, ok = v.dragHit(ray, hit, ok, kb.HasShift())
	if w.preview == nil && w.op.Tool == "drawSpline" {
		v.hideCursor()
		if w.op.PathTarget == "plane" || w.op.PathTarget == "ground" || !ok && len(w.session.Mesh.Indices) == 0 {
			origin, normal := matrix.Vec3{}, matrix.Vec3Up()
			if w.op.PathTarget == "plane" {
				origin, normal = w.op.Center, w.op.Normal
			}
			hit.point, ok = ray.PlaneHit(origin, normal)
			hit.normal = normal
		}
		if ok && !v.editKnot(hit, left, kb.HasCtrlOrMeta(), kb.HasShift()) {
			n, step := len(w.op.Points), w.op.PathSpacing
			if step <= 0 {
				step = 1
			}
			if left && w.op.DrawMode == "tangent" {
				v.knot = &knotDrag{tangent: true, original: w.op.CloneSettings(), index: n, session: w.session}
				w.place(hit.point, hit.normal)
			} else if left || held && moved && w.op.DrawMode == "freehand" && n > 0 && w.op.Points[n-1].Distance(hit.point) >= step {
				w.place(hit.point, hit.normal)
			}
		}
		return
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
	if setReference {
		w.setHeightReference(hit, kb.HasShift(), kb.HasCtrlOrMeta())
		return
	}
	description := hit.describe(&w.previewSession().Mesh, v.weightChannel())
	if w.op.Tool == "vertexPaint" && w.op.Brush.ShowHitColor {
		description += hit.paintColor(&w.previewSession().Mesh)
	}
	v.inspect(description)
	if w.op.ColorUtility() {
		v.hideCursor()
		return
	}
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
		if left && w.op.Tool == "stitch" && w.op.Mode == "weldSpan" && kb.HasShift() {
			w.op.SpanTarget = hit.point
			w.showTool()
			v.showPath()
			return
		}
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
		if (lasso || w.op.Tool == "spline" || w.op.Tool == "splineRemesh" || w.op.UsesInstanceCenters() || w.op.Tool == "water" && w.op.Mode != "ocean" && w.op.PathLabel == "") && v.editKnot(hit, left, kb.HasCtrlOrMeta(), kb.HasShift()) {
			return
		}
		if left && w.op.Tool != "inspect" {
			w.place(hit.point, hit.normal)
		}
		return
	}
	if left && v.drag == nil {
		v.beginBrush(hit, ray)
	}
	oneClick := oneClickPaint(w.op) && !kb.HasShift()
	if v.drag != nil && (left || !oneClick && v.drag.nextStamp(w.op.Brush, moved, dt)) {
		if err := v.stroke(hit, ray, kb.HasShift(), kb.HasCtrlOrMeta()); err != nil {
			v.finishStroke(true)
			w.status(w.terrainDiagnostic(err))
		}
	}
	if oneClick {
		v.hideCursor()
	} else {
		v.showCursor(hit, kb.HasCtrlOrMeta())
	}
}

func (v *terrainViewport) filterBrushRay(ray geometry.Ray, moved bool) (geometry.Ray, bool) {
	if d := v.drag; d != nil && v.w.op.Brush.Lazy > 0 {
		ray = d.lazyRay(ray, v.w.op.Brush.Lazy)
		moved = moved || d.filtered != d.ray
	}
	return ray, moved
}

func (v *terrainViewport) dragHit(ray geometry.Ray, hit terrainHit, ok, shift bool) (terrainHit, bool) {
	if d := v.drag; d != nil && d.moving && !shift {
		// A view-aligned plane lets the pointer drag the mesh vertically,
		// even if the pointer has moved past its silhouette.
		hit = d.start
		hit.point, ok = ray.PlaneHit(d.start.point, cameras.ViewForward(v.camera.Camera()))
	}
	return hit, ok
}

func (v *terrainViewport) beginBrush(hit terrainHit, ray geometry.Ray) {
	w := v.w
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

func oneClickPaint(op mesh_terrain.Operation) bool {
	if op.Tool == "split" {
		return op.Mode == "triangle" || op.Mode == "section" || op.Mode == "component"
	}
	if op.Tool == "paint" || op.Tool == "vertexPaint" {
		switch op.Mode {
		case "triangle", "flood", "section", "fill", "floodBrush":
			return true
		}
	}
	return false
}

func stampOptions(op mesh_terrain.Operation, hit, start terrainHit, view matrix.Vec3, smooth, invert bool) mesh_terrain.Operation {
	op.Brush.SculptStamp = mesh_terrain.IsSculptStamp(op.Tool)
	op.Center = hit.point
	fixedPlane := op.Tool == "flatten" && op.Brush.PlaneOrigin != nil && !smooth
	if !mesh_terrain.IsHeightBrush(op.Tool) && !fixedPlane {
		op.Normal = hit.normal
	}
	op.Points = nil
	if op.Tool == "split" {
		if oneClickPaint(op) {
			op.Brush.HitFace = hit.face + 1
		}
		return op
	}
	secondary := invert && op.Tool == "vertexPaint" && !oneClickPaint(op)
	if smooth || secondary && op.Brush.Secondary == "smooth" {
		if op.Brush.ShiftIterations > 0 {
			op.Iterations, op.Strength, op.Falloff = op.Brush.ShiftIterations, op.Brush.ShiftStrength, op.Brush.ShiftFalloff
			op.Brush.PreserveUV, op.Brush.FavorSections = op.Brush.ShiftUV, op.Brush.ShiftSections
		}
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
	} else if secondary && op.Brush.Secondary == "erase" {
		op.Mode = "eraseColor"
	} else if secondary && op.Brush.Secondary == "soften" {
		op.Mode = "soften"
	} else if invert && op.Tool == "paint" {
		// Store the erase target directly to preserve the meaning of old
		// negative-strength operations (restore this layer's input).
		if op.Mode == "floodBrush" {
			op.Strength = 0
		} else if op.Mode != "smooth" {
			op.Value = 0
			op.Strength = matrix.Abs(op.Strength)
		}
	} else if invert && op.Tool == "vertexPaint" && op.Brush.Secondary == "erase" {
		// Keep the picked triangle or group instead of turning a fill into
		// a radius-limited eraseColor stamp.
		op.Color, op.Brush.ColorBlend = op.Brush.EraseColor, "lerp"
		op.Brush.StrengthPressure = op.Brush.ErasePressure
	} else if invert {
		op.Strength = -op.Strength
	}
	op.Brush.HitFace = 0
	if op.Mode != "fill" && (op.Brush.Connected || op.Brush.Filter == "component" || op.Brush.Filter == "section" || oneClickPaint(op) || op.Tool == "vertexPaint" && (op.Brush.StopUV || op.Brush.StopNormals || op.Brush.FaceAngle > 0)) {
		op.Brush.HitFace = hit.face + 1
	}
	switch op.Tool {
	case "heightFlatten":
		if op.Brush.StrokeStart {
			op.SetStrokeHeight(start.point)
		}
	case "flatten":
		// Only the footprint follows the cursor. Re-fitting the target to
		// each newly deformed triangle lets the plane drift during a drag.
		if !fixedPlane {
			op.Normal = start.normal
			op.Brush.PlaneOrigin = &start.point
		}
	case "planeBrush":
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
	revision := v.drag.session.Revision
	err := v.stampBrush(hit, ray, smooth, invert, v.penPressure())
	if err == nil && revision != v.drag.session.Revision {
		v.refresh()
	}
	return err
}

func (v *terrainViewport) stampBrush(hit terrainHit, ray geometry.Ray, smooth, invert bool, pressure matrix.Float) error {
	d, w := v.drag, v.w
	settings := w.op
	// Whole-region paint operations can legitimately have no radius. Shift
	// switches to a smoothing brush that needs a footprint and sample spacing.
	if smooth && oneClickPaint(settings) && settings.Radius <= 0 {
		settings.Radius = mesh_terrain.DefaultOperation(settings.Tool).Radius
	}
	if settings.Brush.SizePressure {
		settings.Radius *= pressure
		settings.Brush.AdaptiveSize *= pressure
	}
	step := v.stampDistance(settings)
	distance := hit.point.Distance(d.last)
	moving := d.moving && !smooth
	if moving && distance < .00001 || !moving && d.stamps > 0 && distance < step {
		return nil
	}
	// Fill gaps on fast pointer motion by tracing intermediate rays, never
	// stamping a straight line through the space between separate surfaces.
	count := 1
	if !moving && d.stamps > 0 && step > 0 {
		count = max(1, int(min(64, matrix.Ceil(distance/step*settings.Brush.RayDensity))))
	}
	previous := d.last
	for i := 1; i <= count; i++ {
		h := hit
		if i < count {
			t := matrix.Float(i) / matrix.Float(count)
			r := geometry.Ray{Origin: matrix.Vec3Lerp(d.ray.Origin, ray.Origin, t), Direction: matrix.Vec3Lerp(d.ray.Direction, ray.Direction, t).Normal()}
			var ok bool
			if h, ok = v.pickBrush(r, settings); !ok || h.point.Distance(previous) < step {
				continue
			}
		}
		op := stampOptions(settings, h, d.start, cameras.ViewForward(v.camera.Camera()), smooth, invert)
		if op.Tool == "vertexPaint" && op.Brush.Visibility != "" && op.Brush.Visibility != "none" {
			op.Brush.Eye = ray.Origin
		}
		if op.Mode == "eraseColor" && op.Brush.ErasePressure || op.Mode != "eraseColor" && op.Brush.StrengthPressure && op.Tool != "move" {
			op.Strength *= pressure
		}
		if op.Brush.AlphaRandom > 0 {
			op.Seed += d.stamps
		}
		if op.Tool == "pinch" {
			if d.stamps == 0 {
				d.pinchCenter = h.point
			}
			op.Center = matrix.Vec3Lerp(d.pinchCenter, h.point, .75)
			op.Delta = op.Center.Subtract(d.pinchCenter)
			d.pinchCenter = op.Center
		} else if settings.Tool == "pinch" {
			d.pinchCenter = h.point
		}
		previous = h.point
		if op.Tool == "split" {
			op.Section = d.section
		}
		if moving {
			op.Center = d.last
			op.Delta = hit.point.Subtract(d.last)
		}
		if d.moveActive && op.Tool == "move" {
			// Re-evaluate the original footprint at the new pointer position.
			// Accumulating incremental translations would pull in new vertices.
			if err := d.session.UpdateMoveStroke(hit.point); err != nil {
				return err
			}
			continue
		}
		d.moveActive = op.Tool == "move"
		op.Label = d.stampLabel(op.Label)
		if err := d.session.Apply(op); err != nil {
			return err
		}
		d.stamps++
	}
	d.last, d.ray = hit.point, ray
	return nil
}
