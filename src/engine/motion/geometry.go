package motion

import (
	"kaijuengine.com/engine"
	"kaijuengine.com/matrix"
)

// Geometry is an independent, logical-pixel picking snapshot. Text and
// images use their visible quads (including glyph offsets), paths use their
// fill and stroke meshes, and soft shadows and glows are excluded.
type Geometry struct {
	canvas  *Canvas
	objects map[string]pickObject
	order   []string
}

type pickObject struct {
	first, end              int
	lo, hi, pivot, position matrix.Vec2
	parent, local           basis
}

// GeometryAt samples absolute time and runs the normal painter with the same
// transforms, clipping and draw order. Pass nil for CPU layout with SetAssets.
func (c *Canvas) GeometryAt(host *engine.Host, t float64) (*Geometry, error) {
	scene, err := c.AtTime(t)
	if err != nil {
		return nil, err
	}
	g := &Geometry{canvas: scene, objects: map[string]pickObject{}}
	m := basis{x: matrix.Vec2{1, 0}, y: matrix.Vec2{0, 1}}
	f := frame{canvas: scene, host: host, pick: g, planes: clipRect(nil, m, 0, 0, c.width, c.height)}
	f.visit(&scene.root, m, 1)
	if f.err != nil {
		return nil, f.err
	}
	return g, nil
}

func (g *Geometry) record(s *Shape, parent, m basis, first int) {
	end := len(g.canvas.tris)
	if first == end {
		return
	}
	lo, hi := matrix.Vec2Largest(), matrix.Vec2Largest().Negative()
	for i := first; i < end; i++ {
		for _, v := range g.canvas.tris[i].v {
			lo = matrix.Vec2Min(lo, v.pos)
			hi = matrix.Vec2Max(hi, v.pos)
		}
	}
	g.objects[s.id] = pickObject{first, end, lo, hi, m.point(s.pivot), matrix.Vec2{s.x, s.y}, parent, m}
	if s.kind != iGroup {
		g.order = append(g.order, s.id)
	}
}

// Bounds returns the clipped axis-aligned extent of the named shape or group.
func (g *Geometry) Bounds(id string) (lo, hi matrix.Vec2, ok bool) {
	obj, ok := g.objects[id]
	return obj.lo, obj.hi, ok
}

// Isolate returns a static overlay of the named objects at this sample.
// Preserve the ancestors so clipping, painter order and transforms match.
func (g *Geometry) Isolate(ids []string, opacity matrix.Float) *Canvas {
	selected := make(map[string]bool, len(ids))
	for _, id := range ids {
		if id != "" {
			selected[id] = true
		}
	}
	c := New(g.canvas.Size())
	c.SetAssets(g.canvas.media.db)
	c.root.sampleChildren(&g.canvas.root, 0)
	var filter func(*Shape)
	filter = func(s *Shape) {
		if selected[s.id] {
			s.Opacity(s.opacity * opacity)
		} else if s.kind == iGroup {
			for _, child := range s.children {
				filter(child)
			}
		} else {
			s.hidden = true
		}
	}
	filter(&c.root)
	return c
}

// Origin returns the sampled position in parent space and pivot in canvas space.
func (g *Geometry) Origin(id string) (position, pivot matrix.Vec2) {
	obj := g.objects[id]
	return obj.position, obj.pivot
}

func determinant(a, b matrix.Vec2) matrix.Float { return a[0]*b[1] - a[1]*b[0] }

// ParentDelta converts canvas displacement through all animated ancestors.
func (g *Geometry) ParentDelta(id string, delta matrix.Vec2) (matrix.Vec2, bool) {
	return g.PathDelta(id, delta, true)
}

// PathPoint maps an authored point into canvas space. Follow tracks are
// specified in parent space, while shape commands are in local space.
func (g *Geometry) PathPoint(id string, p matrix.Vec2, follow bool) (matrix.Vec2, bool) {
	obj, ok := g.objects[id]
	if follow {
		return obj.parent.point(p), ok
	}
	return obj.local.point(p), ok
}

// PathDelta is the displacement inverse of PathPoint for a nonsingular basis.
func (g *Geometry) PathDelta(id string, delta matrix.Vec2, follow bool) (matrix.Vec2, bool) {
	obj := g.objects[id]
	b := obj.local
	if follow {
		b = obj.parent
	}
	d := determinant(b.x, b.y)
	if d == 0 {
		return matrix.Vec2{}, false
	}
	return matrix.Vec2{determinant(delta, b.y) / d, determinant(b.x, delta) / d}, true
}

// Hit returns the frontmost visible leaf at p, or an empty string.
func (g *Geometry) Hit(p matrix.Vec2) string { return g.HitWhere(p, nil) }

// HitWhere skips leaves rejected by accept, for example locked selections.
func (g *Geometry) HitWhere(p matrix.Vec2, accept func(string) bool) string {
	for i := len(g.order) - 1; i >= 0; i-- {
		id := g.order[i]
		obj := g.objects[id]
		if p[0] < obj.lo[0] || p[1] < obj.lo[1] || p[0] > obj.hi[0] || p[1] > obj.hi[1] || accept != nil && !accept(id) {
			continue
		}
		for j := obj.first; j < obj.end; j++ {
			t := &g.canvas.tris[j]
			a, b, c := t.v[0], t.v[1], t.v[2]
			x, y, d := b.pos.Subtract(a.pos), c.pos.Subtract(a.pos), p.Subtract(a.pos)
			det := determinant(x, y)
			if det == 0 {
				continue
			}
			u, v := determinant(d, y)/det, determinant(x, d)/det
			if u < 0 || v < 0 || u+v > 1.000001 {
				continue
			}
			if t.ink.kind == iRect || t.ink.kind == iEllipse {
				uv := a.uv.Scale(1 - u - v).Add(b.uv.Scale(u)).Add(c.uv.Scale(v))
				dist := shapeDistance(&t.ink, uv)
				if t.ink.stroke > 0 {
					dist = matrix.Abs(dist) - t.ink.stroke*.5
				}
				if dist > 0 {
					continue
				}
			}
			if t.ink.a[3] > 0 || t.ink.b[3] > 0 {
				return id
			}
		}
	}
	return ""
}
