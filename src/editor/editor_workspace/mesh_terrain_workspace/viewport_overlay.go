// Copyright (c) 2015-present Brent Farris. MIT License.

package mesh_terrain_workspace

import (
	"strings"

	"kaijuengine.com/editor/mesh_terrain"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
	"kaijuengine.com/registry/shader_data_registry"
	"kaijuengine.com/rendering"
)

type previewLines struct {
	vertices []rendering.Vertex
	indices  []uint32
}

type brushCursor struct {
	hit                   terrainHit
	radius, falloff, bias matrix.Float
	inverse               bool
	opacity               matrix.Float
	x, z                  matrix.Vec3
}

func (l *previewLines) point(p matrix.Vec3) uint32 {
	id := uint32(len(l.vertices))
	l.vertices = append(l.vertices, rendering.Vertex{Position: p, Color: matrix.ColorWhite()})
	return id
}

func (l *previewLines) line(a, b matrix.Vec3) {
	start, end := l.point(a), l.point(b)
	l.indices = append(l.indices, start, end)
}

func (l *previewLines) box(lo, hi matrix.Vec3) {
	for axis := range 3 {
		for side := range 4 {
			p := lo
			for bit := range 2 {
				if side&(1<<bit) != 0 {
					k := (axis + bit + 1) % 3
					p[k] = hi[k]
				}
			}
			q := p
			q[axis] = hi[axis]
			l.line(p, q)
		}
	}
}

func (l *previewLines) marker(p matrix.Vec3, size matrix.Float) {
	for axis := range 3 {
		var d matrix.Vec3
		d[axis] = size
		l.line(p.Subtract(d), p.Add(d))
	}
}

// Use the same pivot and transforms as the operation. Skip flat diagonals
// so caps and planar walls read as outlines even on a triangulated mesh.
func (l *previewLines) cutter(op mesh_terrain.Operation) *mesh_terrain.Mesh {
	if op.Source == nil && op.Segments > 48 && !op.CutterLocalBounds && !op.CutterWorldBounds && op.CutterSolid == "" {
		op.Segments = 48
	}
	m, err := mesh_terrain.BooleanCutter(op)
	if err != nil || len(m.Indices) == 0 {
		return nil
	}
	if op.CutterLocalBounds {
		rotation := matrix.QuaternionFromEuler(op.Rotation)
		inv := rotation
		inv.Conjugate()
		center := op.Center
		if op.Source != nil {
			center = op.Source.Pivot.Add(op.Delta)
		}
		b := matrix.NewVec3MinMax()
		for _, p := range m.Positions {
			local := inv.Rotate(p.Subtract(center))
			b.Min, b.Max = matrix.Vec3Min(b.Min, local), matrix.Vec3Max(b.Max, local)
		}
		start := len(l.vertices)
		l.box(b.Min, b.Max)
		for i := start; i < len(l.vertices); i++ {
			l.vertices[i].Position = center.Add(rotation.Rotate(l.vertices[i].Position))
		}
	}
	if op.CutterWorldBounds {
		b := mesh_terrain.BooleanBounds(m, op.OperatorPadding)
		l.box(b.Min, b.Max)
	}
	if op.HideCutterWire {
		return m
	}
	if len(m.Indices) > 3*32768 {
		// Bound the temporary edge map for dense imported cutters. Preview
		// still evaluates the full Boolean before the artist applies it.
		b := matrix.NewVec3MinMax()
		for _, p := range m.Positions {
			b.Min = matrix.Vec3Min(b.Min, p)
			b.Max = matrix.Vec3Max(b.Max, p)
		}
		l.box(b.Min, b.Max)
		return m
	}
	type edge [2]uint32
	faces := make(map[edge]matrix.Vec3, len(m.Indices)/2)
	for i := 0; i < len(m.Indices); i += 3 {
		tri := m.Indices[i : i+3]
		a, b, c := m.Positions[tri[0]], m.Positions[tri[1]], m.Positions[tri[2]]
		n := b.Subtract(a).Cross(c.Subtract(a)).Normal()
		for j, p := range tri {
			q := tri[(j+1)%3]
			e := edge{min(p, q), max(p, q)}
			if first, ok := faces[e]; !ok {
				faces[e] = n
			} else if first.Dot(n) > .99999 {
				delete(faces, e)
			}
		}
	}
	for e := range faces {
		l.line(m.Positions[e[0]], m.Positions[e[1]])
	}
	return m
}

// Use the saved operation for a temporary mute, even when the inspector
// currently contains an unrelated tool or unapplied edits.
func (w *Workspace) cutterPreview(l *previewLines) *mesh_terrain.Mesh {
	op := w.op
	muted := w.stackBuild != nil && w.stackBuild.Muted
	if muted {
		layer := w.session.Layer(w.stackBuild.Layer - 1)
		i := w.stackBuild.Operation - 1
		if layer == nil || i < 0 || i >= len(layer.Operations) {
			return nil
		}
		op = layer.Operations[i]
	}
	if op.Tool != "boolean" {
		return nil
	}
	solid := op.CutterSolid == "always" || muted && op.CutterSolid == "muted"
	if w.preview != nil {
		op.HideCutterWire = true
	}
	if !solid && !op.CutterLocalBounds && !op.CutterWorldBounds && op.HideCutterWire {
		return nil
	}
	m := l.cutter(op)
	if !solid {
		return nil
	}
	return m
}

func (v *terrainViewport) drawCutter(l *previewLines) {
	m := v.w.cutterPreview(l)
	if m == nil {
		v.cutterSolid.clear(v.w.Host)
		return
	}
	// Preview geometry is intentionally separate from the picking BVH.
	verts, indices := previewGeometry(m, soft, "")
	for i := range verts {
		shade := verts[i].Color[1]
		verts[i].Color = matrix.Color{.32 + .65*shade, .10 + .35*shade, .035 + .09*shade, 1}
	}
	if err := v.cutterSolid.upload(v.w.Host, verts, indices, assets.MaterialDefinitionUnlit); err != nil {
		v.cutterSolid.clear(v.w.Host)
		v.w.status(v.w.terrainDiagnostic(err))
	}
}

func (v *terrainViewport) lines(d *previewDrawing, l previewLines, color matrix.Color) {
	if err := d.upload(v.w.Host, l.vertices, l.indices, assets.MaterialDefinitionEdTransformWire); err != nil {
		v.w.status(v.w.terrainDiagnostic(err))
		return
	}
	if data, ok := d.data.(*shader_data_registry.ShaderDataEdTransformWire); ok && data.Color != color {
		data.Color = color
		data.MarkDataChanged()
	}
}

// Project the outer edge and falloff rings along the face normal. This
// also works on walls, where projecting along the height axis would miss.
func (p *terrainPicker) ring(l *previewLines, hit terrainHit, radius, bias matrix.Float) {
	p.outline(l, hit, radius, bias, matrix.Vec3{}, matrix.Vec3{})
}

func (p *terrainPicker) outline(l *previewLines, hit terrainHit, radius, bias matrix.Float, x, y matrix.Vec3) {
	const count = 64
	square := x != (matrix.Vec3{})
	if !square {
		x = hit.normal.Orthogonal().Normal()
		y = hit.normal.Cross(x)
	}
	first := uint32(len(l.vertices))
	for i := range count {
		a := matrix.Deg2Rad(360 * matrix.Float(i) / count)
		c, s := matrix.Cos(a), matrix.Sin(a)
		distance := radius
		if square {
			distance /= max(matrix.Abs(c), matrix.Abs(s))
		}
		q := hit.point.Add(x.Scale(distance * c)).Add(y.Scale(distance * s))
		r := geometry.Ray{Origin: q.Add(hit.normal.Scale(radius)), Direction: hit.normal.Negative()}
		if contact, ok := p.pick(r, 2*radius); ok {
			q = contact.point
		}
		index := l.point(q.Add(hit.normal.Scale(bias)))
		l.indices = append(l.indices, index, first+uint32((i+1)%count))
	}
}

func (v *terrainViewport) hideCursor() {
	if v.cursor.data != nil {
		v.cursor.data.Deactivate()
	}
}

func (v *terrainViewport) showSelection() {
	w := v.w
	if v.view == nil || !w.Host.HasRenderer() {
		return
	}
	var l previewLines
	if w.stackBuild != nil && w.buildBounds && w.stackBuild.ChangedFaces > 0 {
		l.box(w.stackBuild.Min, w.stackBuild.Max)
	}
	if w.op.Tool == "foliage" && len(w.plants.selected) > 0 {
		s := w.previewSession()
		if w.species >= 0 && w.species < len(s.Doc.Foliage) {
			for _, pin := range s.Doc.Foliage[w.species].Pins {
				if pin.HasAnchor && w.plants.selected[pin.Candidate] {
					if _, ok := pin.Anchor(&s.Mesh); !ok {
						l.marker(pin.LastAnchor, .4)
					}
				}
			}
		}
		for _, p := range s.Placements {
			if p.Species == w.species && w.plants.selected[p.Candidate] {
				height := max(.1, p.Scale.Y())
				l.marker(p.Position.Add(matrix.Vec3Up().Scale(.2*height)), .4*height)
			}
		}
	}
	v.lines(&v.selection, l, matrix.Color{1, .63, .11, 1})
}

func (v *terrainViewport) showCursor(hit terrainHit, inverse bool) {
	w := v.w
	r := v.brushRadius(w.op)
	if w.op.Brush.SizePressure {
		r *= v.penPressure()
	}
	opacity := matrix.Float(1)
	if value := w.op.Brush.StampOpacity; value != nil {
		opacity = *value
	}
	if !w.Host.HasRenderer() || r <= 0 || opacity <= 0 {
		v.hideCursor()
		return
	}
	c := v.camera.Camera()
	if mesh_terrain.IsHeightBrush(w.op.Tool) && w.op.Brush.Column {
		_, hit.normal = w.op.HeightReference(hit.point)
	}
	bias := max(.0001, hit.point.Distance(c.Position())*.0003)
	key := brushCursor{hit: hit, radius: r, falloff: w.op.Falloff, bias: bias, inverse: inverse, opacity: opacity}
	if strings.HasPrefix(w.op.Brush.Profile, "box") {
		op := stampOptions(w.op, hit, hit, cameras.ViewForward(c), false, inverse)
		if v.drag != nil {
			op.Seed += v.drag.stamps
		}
		key.x, key.z = op.StampAxes()
	}
	if v.lastCursor == key && v.cursor.data != nil {
		v.cursor.data.Activate()
		return
	}
	v.lastCursor = key
	var l previewLines
	v.picker.outline(&l, hit, r, bias, key.x, key.z)
	if w.op.Falloff > 0 && w.op.Falloff < 1 {
		v.picker.outline(&l, hit, r*(1-w.op.Falloff), bias, key.x, key.z)
	}
	l.marker(hit.point.Add(hit.normal.Scale(bias)), max(.04*r, bias*3))
	color := matrix.Color{.1, .91, 1, 1}
	if inverse {
		color = matrix.Color{1, .31, .12, 1}
	}
	color[3] = float32(opacity)
	v.lines(&v.cursor, l, color)
}

func (v *terrainViewport) showPath() {
	if v.view == nil || !v.w.Host.HasRenderer() {
		return
	}
	op := v.w.op
	var l previewLines
	v.drawCutter(&l)
	scale := matrix.Float(.1)
	if b, ok := v.picker.tree.Bounds(); ok {
		scale = max(.001, b.Max.Distance(b.Min)*.006)
	}
	switch op.Tool {
	case "rectangle":
		v.picker.snapGuides(&l, op, scale)
	case "pattern":
		if op.PatternShowBounds {
			_ = mesh_terrain.DrawPatternBounds(&v.w.session.Mesh, op, l.box)
		}
	case "heightSculpt", "heightFlatten", "heightSmooth", "slopeErode":
		if op.Brush.ShowReference {
			l.heightGuide(op, max(4*scale, v.brushRadius(op)))
		}
	case "inspect":
		w := v.w
		l.inspection(&w.previewSession().Mesh, w.inspectVertex, w.inspectFace, scale)
	case "drawSpline", "spline", "splineRemesh", "water", "paint", "vertexPaint":
		if op.Tool == "water" && (op.Mode == "ocean" || op.PathLabel != "") {
			break
		}
		if op.Tool == "paint" || op.Tool == "vertexPaint" {
			if op.Mode != "lasso" {
				break
			}
			op.Mode = "closed"
		}
		var pts []matrix.Vec3
		var closed bool
		var err error
		if op.Tool == "drawSpline" {
			pts, closed, err = mesh_terrain.DrawnPath(&v.w.session.Mesh, op)
		} else {
			pts, closed, err = mesh_terrain.SplinePoints(op)
		}
		if err != nil {
			pts = op.Points
		}
		lift := matrix.Vec3Up().Scale(scale * .2)
		var frames pathFrame
		for i, p := range pts {
			if i > 0 {
				l.line(pts[i-1].Add(lift), p.Add(lift))
				if op.Tool == "drawSpline" && op.FrameWidth > 0 {
					frames.add(&l, &v.picker, op, pts[i-1], p, lift)
				}
			}
		}
		if closed && len(pts) > 2 {
			l.line(pts[len(pts)-1].Add(lift), pts[0].Add(lift))
			if op.Tool == "drawSpline" && op.FrameWidth > 0 {
				frames.add(&l, &v.picker, op, pts[len(pts)-1], pts[0], lift)
			}
		}
		for i, p := range op.Points {
			l.marker(p.Add(lift), scale)
			if i < len(op.PathTangents) && !op.PathTangents[i].IsZero() {
				tip := p.Add(lift).Add(op.PathTangents[i].Shrink(3))
				l.line(p.Add(lift), tip)
				l.marker(tip, scale*.75)
			}
		}
	case "split":
		if op.Radius <= 0 {
			l.marker(op.Center, scale)
		}
	case "lattice":
		if cage, err := newLatticeCage(op); err == nil {
			cage.draw(&l, v.w.pointIndex, scale)
		}
	case "pivot", "stitch", "remesh", "mesh", "noise", "brush", "patch", "texture":
		if op.UsesInstanceCenters() {
			op.DrawProjectionBounds(l.box)
			for _, p := range op.Points {
				l.marker(p, scale)
				if op.Radius > 0 {
					v.picker.ring(&l, terrainHit{point: p, normal: matrix.Vec3Up()}, op.Radius, scale*.1)
				}
			}
			break
		}
		l.marker(op.Center, scale)
		if op.Tool == "stitch" && op.Mode == "weldSpan" {
			l.marker(op.SpanTarget, scale)
			l.line(op.Center, op.SpanTarget)
		}
		if op.Radius > 0 {
			v.picker.ring(&l, terrainHit{point: op.Center, normal: matrix.Vec3Up()}, op.Radius, scale*.1)
		}
	}
	v.w.snapshotGuide(&l, scale)
	v.drawHandles(&l, scale)
	v.lines(&v.path, l, matrix.Color{1, .64, .14, 1})
}
