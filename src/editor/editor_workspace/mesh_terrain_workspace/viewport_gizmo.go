// Copyright (c) 2015-present Brent Farris. MIT License.

package mesh_terrain_workspace

import (
	"slices"

	mt "kaijuengine.com/editor/mesh_terrain"
	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
)

type gizmoPose struct {
	center matrix.Vec3
	axes   [3]matrix.Vec3
	length matrix.Float
	target string
}

type gizmoDrag struct {
	pose    gizmoPose
	axis    int
	start   matrix.Float
	op      mt.Operation
	changed bool
}

func (v *terrainViewport) gizmoPose() (p gizmoPose) {
	w := v.w
	lattice := w.op.Tool == "lattice" && v.elements.Gizmo == "move" && w.pointIndex >= 0 && w.pointIndex < len(w.op.Points)
	if v.elements.Gizmo == "off" || w.stackBuild != nil || w.proposal != nil || w.preview != nil && !lattice {
		return
	}
	p.axes = [3]matrix.Vec3{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}}
	op := w.op
	switch {
	case lattice:
		c, err := newLatticeCage(op)
		if err != nil {
			return
		}
		p.center, p.target = c.position(w.pointIndex), "lattice"
		for i := range p.axes {
			p.axes[i] = c.rotation.Rotate(p.axes[i])
		}
	case mt.IsHeightBrush(op.Tool) && op.Brush.ShowReference:
		p.target = "plane"
		if op.Brush.SphereCenter != nil {
			p.target = "sphere"
			p.center = *op.Brush.SphereCenter
		} else if op.Brush.PlaneOrigin != nil {
			p.center = *op.Brush.PlaneOrigin
		}
	case op.Tool == "transform":
		p.center = w.session.Mesh.Pivot.Add(op.Delta)
		if e := op.Selection; e != nil {
			if e.Action != "" && e.Action != "transform" {
				return
			}
			_, origin, axes, err := e.ElementFrame(&w.session.Mesh)
			if err != nil {
				return
			}
			p.axes, p.center = axes, origin
			for i, d := range op.Delta {
				p.center.AddAssign(axes[i].Scale(d))
			}
		}
		p.target = "delta"
	case (op.Tool == "spline" || op.Tool == "splineRemesh" || op.Tool == "drawSpline" || op.UsesInstanceCenters() || op.Tool == "water" && op.Mode != "ocean" && op.PathLabel == "") && w.pointIndex >= 0 && w.pointIndex < len(op.Points):
		p.center, p.target = op.Points[w.pointIndex], "point"
	case op.Tool == "pattern" && op.PatternSpacing != "" && op.PatternSpacing != "delta":
		p.center, p.target = op.Center, "center"
	case op.Source != nil && slices.Contains(mt.VisibleToolControls(op), "opDelta"):
		p.center, p.target = op.Source.Pivot.Add(op.Delta), "delta"
	case slices.Contains(mt.VisibleToolControls(op), "opCenter"):
		p.center, p.target = op.Center, "center"
	}
	if v.elements.Gizmo == "rotate" && p.target != "plane" && !slices.Contains(mt.VisibleToolControls(op), "opRotation") {
		p.target = ""
	}
	if v.elements.Gizmo == "scale" && !slices.Contains(mt.VisibleToolControls(op), "opScale") {
		p.target = ""
	}
	if p.target != "" {
		p.length = max(.001, p.center.Distance(v.camera.Camera().Position())*.135)
	}
	return
}

func (v *terrainViewport) drawHandles(l *previewLines, size matrix.Float) {
	m := &v.w.previewSession().Mesh
	if v.graph != nil {
		s := v.elements
		if s.Mode == "edge" || s.Mode == "border" {
			selected := map[int]bool{}
			for _, id := range s.IDs {
				selected[id] = true
			}
			for i, p := range v.graph.edges {
				id := i + 1
				if s.Mode == "border" {
					id = v.graph.borders[id]
				}
				if selected[id] {
					l.line(m.Positions[p[0]-1], m.Positions[p[1]-1])
				}
			}
		} else if e := v.graph.resolve(s); e != nil {
			drawElementEdit(l, m, e, size)
		}
	}
	if v.w.preview == nil && v.w.op.Selection != nil {
		drawElementEdit(l, m, v.w.op.Selection, size)
	}
	pose := v.gizmoPose()
	for k, d := range pose.axes {
		if pose.target == "" {
			v.handles[k].clear(v.w.Host)
			continue
		}
		var lines previewLines
		end := pose.center.Add(d.Scale(pose.length))
		lines.line(pose.center, end)
		switch v.elements.Gizmo {
		case "move":
			for j, side := range pose.axes {
				if k == j {
					continue
				}
				for _, sign := range []matrix.Float{-.05, .05} {
					lines.line(end, end.Subtract(d.Scale(pose.length*.135)).Add(side.Scale(sign*pose.length)))
				}
			}
		case "rotate":
			a, b := pose.axes[(k+1)%3], pose.axes[(k+2)%3]
			previous := end.Add(a.Scale(.067 * pose.length))
			for j := 1; j <= 24; j++ {
				r := matrix.Deg2Rad(matrix.Float(15 * j))
				q := end.Add(a.Scale(matrix.Cos(r) * .067 * pose.length)).Add(b.Scale(matrix.Sin(r) * .067 * pose.length))
				lines.line(previous, q)
				previous = q
			}
		default:
			lines.marker(end, pose.length*.06)
		}
		color := matrix.Color{.15, .15, .15, 1}
		color[k] = 1
		if v.gizmo != nil && v.gizmo.axis == k {
			color = matrix.Color{1, .93, .14, 1}
		}
		v.lines(&v.handles[k], lines, color)
	}
}

func drawElementEdit(l *previewLines, m *mt.Mesh, e *mt.ElementEdit, size matrix.Float) {
	for _, id := range e.Vertices {
		if id > 0 && id <= len(m.Positions) {
			l.marker(m.Positions[id-1], size)
		}
	}
	for _, id := range e.Faces {
		if id < 1 || id > len(m.Indices)/3 {
			continue
		}
		tri := m.Indices[3*(id-1) : 3*id]
		for k, v := range tri {
			l.line(m.Positions[v], m.Positions[tri[(k+1)%3]])
		}
	}
}

// Closest point of the cursor ray to an infinite handle axis. Reject
// end-on axes where a pixel of motion could move the target arbitrarily far.
func axisCoordinate(ray geometry.Ray, center, d matrix.Vec3) (matrix.Float, matrix.Float, bool) {
	q := center.Subtract(ray.Origin)
	b := ray.Direction.Dot(d)
	denom := 1 - b*b
	if denom < .001 {
		return 0, 0, false
	}
	t := (b*q.Dot(ray.Direction) - q.Dot(d)) / denom
	r := q.Dot(ray.Direction) + t*b
	return t, ray.Origin.Add(ray.Direction.Scale(r)).Distance(center.Add(d.Scale(t))), r > 0
}

func (v *terrainViewport) gizmoInput(ray geometry.Ray, pressed bool) bool {
	if v.gizmo == nil {
		if !pressed || v.elements.Gizmo == "off" {
			return false
		}
		p := v.gizmoPose()
		if p.target == "" {
			return false
		}
		best := p.length * .08
		for k, n := range p.axes {
			t, d, ok := axisCoordinate(ray, p.center, n)
			if ok && t > .1*p.length && t < 1.08*p.length && d < best {
				best = d
				v.gizmo = &gizmoDrag{pose: p, axis: k, start: t, op: v.w.op.CloneSettings()}
			}
		}
		if v.gizmo != nil {
			v.showPath()
		}
		return v.gizmo != nil
	}
	g := v.gizmo
	axis := g.pose.axes[g.axis]
	t, _, ok := axisCoordinate(ray, g.pose.center, axis)
	if !ok {
		return true
	}
	delta := t - g.start
	op := g.op.CloneSettings()
	snap := func(d matrix.Float) matrix.Float {
		if step := v.elements.Snap; step > 0 {
			return matrix.Round(d/step) * step
		}
		return d
	}
	switch v.elements.Gizmo {
	case "move":
		d := snap(delta)
		switch g.pose.target {
		case "delta":
			op.Delta[g.axis] += d
		case "point":
			op.Points[v.w.pointIndex].AddAssign(axis.Scale(d))
		case "lattice":
			op.Points[v.w.pointIndex][g.axis] += d
		case "center":
			op.Center.AddAssign(axis.Scale(d))
		case "plane", "sphere":
			center := g.pose.center.Add(axis.Scale(d))
			if g.pose.target == "plane" {
				op.Brush.PlaneOrigin = &center
			} else {
				op.Brush.SphereCenter = &center
			}
		}
	case "rotate":
		degrees := snap(90 * delta / g.pose.length)
		if g.pose.target == "plane" {
			if op.Normal == (matrix.Vec3{}) {
				op.Normal = matrix.Vec3Up()
			}
			op.Normal = matrix.QuaternionFromEuler(axis.Scale(degrees)).MultiplyVec3(op.Normal)
		} else {
			op.Rotation[g.axis] += degrees
		}
	case "scale":
		if op.Scale == (matrix.Vec3{}) {
			op.Scale = matrix.Vec3One()
		}
		op.Scale[g.axis] *= max(.001, 1+snap(delta/g.pose.length))
	}
	v.w.op = op
	g.changed = true
	v.overlayRevision++
	v.showPath()
	return true
}

func (v *terrainViewport) finishGizmo(cancel bool) {
	g := v.gizmo
	if g == nil {
		return
	}
	v.gizmo = nil
	w := v.w
	if cancel {
		w.op = g.op
	}
	w.showTool()
	v.showPath()
	if !cancel && g.changed && !mt.IsBrush(w.op.Tool) {
		if w.preview != nil {
			w.refreshTrial()
		} else if w.loaded {
			_ = w.tryTool(true)
		} else {
			_ = w.tryTool(false)
		}
	}
}
