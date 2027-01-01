// Copyright (c) 2015-present Brent Farris. MIT License.

package mesh_terrain_workspace

import (
	"slices"

	mt "kaijuengine.com/editor/mesh_terrain"
	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
)

// The gizmo edits raw local offsets. Strength, masks and falloff are
// applied to the mesh only, so zero strength still leaves a usable cage.
type latticeCage struct {
	dims                 [3]int
	count                int
	center, extent, bend matrix.Vec3
	rotation             matrix.Quaternion
	offsets              []matrix.Vec3
}

func newLatticeCage(op mt.Operation) (latticeCage, error) {
	n, err := mt.LatticeResolution(op)
	if err != nil {
		return latticeCage{}, err
	}
	bend := op.Normal
	if bend.IsZero() {
		bend = matrix.Vec3Up()
	}
	return latticeCage{dims: n, count: n[0] * n[1] * n[2], center: op.Center, extent: op.LatticeHalfSize(),
		rotation: matrix.QuaternionFromEuler(op.Rotation), bend: bend.Normal(), offsets: op.Points}, nil
}

func (c latticeCage) offset(i int) matrix.Vec3 {
	if len(c.offsets) > 0 {
		return c.offsets[i]
	}
	return c.bend.Scale(matrix.Float(i/c.dims[0]%c.dims[1]) / matrix.Float(c.dims[1]-1))
}

func (c latticeCage) materialize(op *mt.Operation) {
	if len(op.Points) == 0 {
		op.Points = make([]matrix.Vec3, c.count)
		for i := range op.Points {
			op.Points[i] = c.offset(i)
		}
	}
}

func (c latticeCage) position(i int) matrix.Vec3 {
	p := c.offset(i)
	for axis, n := range c.dims {
		p[axis] += c.extent[axis] * (2*matrix.Float(i%n)/matrix.Float(n-1) - 1)
		i /= n
	}
	return c.center.Add(c.rotation.Rotate(p))
}

func (c latticeCage) draw(l *previewLines, selected int, size matrix.Float) {
	// Share each intersection between its incident edges. The largest
	// cage has 32,768 control points and over 95,000 line segments.
	l.vertices = slices.Grow(l.vertices, c.count)
	l.indices = slices.Grow(l.indices, 6*c.count)
	for i := range c.count {
		id := l.point(c.position(i))
		stride := 1
		for _, n := range c.dims {
			if (i/stride)%n != 0 {
				l.indices = append(l.indices, id-uint32(stride), id)
			}
			stride *= n
		}
	}
	if c.count <= 512 {
		for i := range c.count {
			l.marker(c.position(i), size*.45)
		}
	}
	if selected >= 0 && selected < len(c.offsets) {
		p := c.position(selected)
		d := matrix.Vec3One().Scale(size)
		l.box(p.Subtract(d), p.Add(d))
	}
}

func (v *terrainViewport) selectLatticePoint(ray geometry.Ray) bool {
	w := v.w
	if w.op.Tool != "lattice" || w.stackBuild != nil || w.proposal != nil {
		return false
	}
	c, err := newLatticeCage(w.op)
	if err != nil {
		return false
	}
	// Compare angular distances so back points remain reachable when
	// looking through the mesh. Prefer the nearer point for direct ties.
	index, best, depth := -1, matrix.Float(.01), matrix.Float(0)
	for i := range c.count {
		q := c.position(i).Subtract(ray.Origin)
		t := q.Dot(ray.Direction)
		if t <= 0 {
			continue
		}
		d := q.Subtract(ray.Direction.Scale(t)).Length() / t
		if d < best || d == best && t < depth {
			index, best, depth = i, d, t
		}
	}
	if index < 0 {
		return false
	}
	c.materialize(&w.op)
	w.pointIndex = index
	v.elements.Gizmo = "move"
	v.overlayRevision++
	w.showTool()
	v.syncElements()
	if w.preview != nil && len(c.offsets) == 0 {
		w.refreshTrial()
	} else {
		v.showPath()
	}
	w.status(w.messages().Label("editor.terrain.dragAColoredAxisToMoveThis", "Drag a colored axis to move this cage point. Release to preview."))
	return true
}
