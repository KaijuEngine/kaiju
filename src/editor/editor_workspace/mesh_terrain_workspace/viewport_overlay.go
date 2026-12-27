// Copyright (c) 2015-present Brent Farris. MIT License.

package mesh_terrain_workspace

import (
	"kaijuengine.com/editor/mesh_terrain"
	"kaijuengine.com/engine/assets"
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

func (l *previewLines) marker(p matrix.Vec3, size matrix.Float) {
	for axis := range 3 {
		var d matrix.Vec3
		d[axis] = size
		l.line(p.Subtract(d), p.Add(d))
	}
}

// Use the same pivot and transforms as the operation. Skip flat diagonals
// so caps and planar walls read as outlines even on a triangulated mesh.
func (l *previewLines) cutter(op mesh_terrain.Operation) {
	if op.Source == nil && op.Segments > 48 {
		op.Segments = 48
	}
	m, err := mesh_terrain.BooleanCutter(op)
	if err != nil || len(m.Indices) == 0 {
		return
	}
	if len(m.Indices) > 3*32768 {
		// Bound the temporary edge map for dense imported cutters. Preview
		// still evaluates the full Boolean before the artist applies it.
		b := matrix.NewVec3MinMax()
		for _, p := range m.Positions {
			b.Min = matrix.Vec3Min(b.Min, p)
			b.Max = matrix.Vec3Max(b.Max, p)
		}
		for axis := range 3 {
			for side := range 4 {
				p := b.Min
				for bit := range 2 {
					if side&(1<<bit) != 0 {
						k := (axis + bit + 1) % 3
						p[k] = b.Max[k]
					}
				}
				q := p
				q[axis] = b.Max[axis]
				l.line(p, q)
			}
		}
		return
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
}

func (v *terrainViewport) lines(d *previewDrawing, l previewLines, color matrix.Color) {
	if err := d.upload(v.w.Host, l.vertices, l.indices, assets.MaterialDefinitionEdTransformWire); err != nil {
		v.w.status(err.Error())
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
	const count = 64
	x := hit.normal.Orthogonal().Normal()
	y := hit.normal.Cross(x)
	first := uint32(len(l.vertices))
	for i := range count {
		a := matrix.Deg2Rad(360 * matrix.Float(i) / count)
		q := hit.point.Add(x.Scale(radius * matrix.Cos(a))).Add(y.Scale(radius * matrix.Sin(a)))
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
	if w.op.Tool == "foliage" && len(w.plants.selected) > 0 {
		for _, p := range w.previewSession().Placements {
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
	if !w.Host.HasRenderer() || w.op.Radius <= 0 {
		v.hideCursor()
		return
	}
	c := v.camera.Camera()
	r := w.op.Radius
	bias := max(.0001, hit.point.Distance(c.Position())*.0003)
	key := brushCursor{hit, r, w.op.Falloff, bias, inverse}
	if v.lastCursor == key && v.cursor.data != nil {
		v.cursor.data.Activate()
		return
	}
	v.lastCursor = key
	var l previewLines
	v.picker.ring(&l, hit, r, bias)
	if w.op.Falloff > 0 && w.op.Falloff < 1 {
		v.picker.ring(&l, hit, r*(1-w.op.Falloff), bias)
	}
	l.marker(hit.point.Add(hit.normal.Scale(bias)), max(.04*r, bias*3))
	color := matrix.Color{.1, .91, 1, 1}
	if inverse {
		color = matrix.Color{1, .31, .12, 1}
	}
	v.lines(&v.cursor, l, color)
}

func (v *terrainViewport) showPath() {
	if v.view == nil || !v.w.Host.HasRenderer() {
		return
	}
	op := v.w.op
	var l previewLines
	scale := matrix.Float(.1)
	if b, ok := v.picker.tree.Bounds(); ok {
		scale = max(.001, b.Max.Distance(b.Min)*.006)
	}
	switch op.Tool {
	case "inspect":
		w := v.w
		l.inspection(&w.previewSession().Mesh, w.inspectVertex, w.inspectFace, scale)
	case "spline", "splineRemesh", "paint", "vertexPaint":
		if op.Tool == "paint" || op.Tool == "vertexPaint" {
			if op.Mode != "lasso" {
				break
			}
			op.Mode = "closed"
		}
		pts, closed, err := mesh_terrain.SplinePoints(op)
		if err != nil {
			pts = op.Points
		}
		lift := matrix.Vec3Up().Scale(scale * .2)
		for i, p := range pts {
			if i > 0 {
				l.line(pts[i-1].Add(lift), p.Add(lift))
			}
		}
		if closed && len(pts) > 2 {
			l.line(pts[len(pts)-1].Add(lift), pts[0].Add(lift))
		}
		for _, p := range op.Points {
			l.marker(p.Add(lift), scale)
		}
	case "split":
		if op.Radius <= 0 {
			l.marker(op.Center, scale)
		}
	case "boolean":
		if v.w.preview == nil {
			l.cutter(op)
		}
	case "pivot", "stitch", "remesh", "mesh", "noise", "brush", "patch", "texture", "lattice":
		l.marker(op.Center, scale)
		if op.Radius > 0 {
			v.picker.ring(&l, terrainHit{point: op.Center, normal: matrix.Vec3Up()}, op.Radius, scale*.1)
		}
	}
	v.w.snapshotGuide(&l, scale)
	v.lines(&v.path, l, matrix.Color{1, .64, .14, 1})
}
