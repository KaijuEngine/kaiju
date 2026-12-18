package sprite

import (
	"errors"
	"fmt"
	"slices"

	"kaijuengine.com/engine/systems/visual2d"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

// A part keeps the bind UVs and index buffer for the entire playback.
// The local offset incorporates trim, layer placement and the canvas pivot.
type spriteMesh struct {
	id        string
	offset    matrix.Vec2
	vertices  []rendering.Vertex
	triangles []uint32
	// Authored points outside the triangle list can remain on the editing
	// canvas. Exclude them from GPU uploads, culling and selection bounds.
	sources []int
	count   int
}

func (p *Part) MeshID() string {
	if p.mesh == nil {
		return ""
	}
	return p.mesh.id
}

func cross(a, b matrix.Vec2) matrix.Float { return a[0]*b[1] - a[1]*b[0] }

// BindMesh maps trimmed source pixels to a posed surface without stretching
// the UVs when an animated vertex leaves the original rectangle.
func (p *Part) BindMesh(m *visual2d.RigMesh, f visual2d.Frame, atlas matrix.Vec2i, positions []matrix.Vec2) error {
	if len(m.Vertices) < 3 || len(m.Triangles) == 0 || len(m.Triangles)%3 != 0 {
		return errors.New("invalid sprite triangulation")
	}
	if err := m.ValidateSize(matrix.Vec2{matrix.Float(f.Source[2]), matrix.Float(f.Source[3])}); err != nil {
		return err
	}
	mesh := &spriteMesh{id: m.ID, count: len(m.Vertices), triangles: slices.Clone(m.Triangles)}
	for i := range 2 {
		mesh.offset[i] = matrix.Float(f.Trim[i]) - f.Pivot[i]
	}
	index := make([]uint32, mesh.count)
	count := 0
	for _, idx := range mesh.triangles {
		if idx >= uint32(mesh.count) {
			return errors.New("invalid sprite triangle index")
		}
		if index[idx] == 0 {
			count++
			index[idx] = 1
		}
	}
	mesh.sources = make([]int, 0, count)
	mesh.vertices = make([]rendering.Vertex, 0, count)
	for i, pt := range m.Vertices {
		if index[i] == 0 {
			continue
		}
		index[i] = uint32(len(mesh.sources))
		mesh.sources = append(mesh.sources, i)
		var v rendering.Vertex
		v.Normal[2] = 1
		v.JointIds[3] = -1
		v.Tangent = p.Quad.UVs
		for j := range 2 {
			v.UV0[j] = (matrix.Float(f.Source[j]) + pt[j]) / matrix.Float(atlas[j])
		}
		mesh.vertices = append(mesh.vertices, v)
	}
	for i := 0; i < len(mesh.triangles); i += 3 {
		t := mesh.triangles[i : i+3]
		// Clockwise pixel-space faces become counterclockwise in world XY
		// unless one axis is reflected. Manual faces may use either winding.
		a, b, c := m.Vertices[t[0]], m.Vertices[t[1]], m.Vertices[t[2]]
		if cross(b.Subtract(a), c.Subtract(a))*p.PixelsPerUnit[0]*p.PixelsPerUnit[1] < 0 {
			t[1], t[2] = t[2], t[1]
		}
		for j, idx := range t {
			t[j] = index[idx]
		}
	}
	p.mesh = mesh
	if err := p.CheckPose(positions); err != nil {
		return err
	}
	p.Deform(positions)
	return nil
}

// CheckPose checks all coordinates before any layer changes its current pose.
func (p *Part) CheckPose(positions []matrix.Vec2) error {
	if p.mesh == nil || len(positions) != p.mesh.count {
		return fmt.Errorf("missing or incompatible sprite mesh %q", p.MeshID())
	}
	for _, v := range positions {
		for i := range 2 {
			x := (v[i] + p.mesh.offset[i]) / p.PixelsPerUnit[i]
			if matrix.IsNaN(x) || matrix.IsInf(x, 0) {
				return fmt.Errorf("non-finite sprite mesh %q", p.mesh.id)
			}
		}
	}
	return nil
}

// Deform updates the existing upload buffer and visible bounds after CheckPose.
// The cache copies the returned slice before the next simulation update.
func (p *Part) Deform(positions []matrix.Vec2) []rendering.Vertex {
	m := p.mesh
	var lo, hi matrix.Vec2
	for i, src := range m.sources {
		pt := positions[src]
		v := &m.vertices[i]
		v.Color = p.Tint
		for axis := range 2 {
			x := (pt[axis] + m.offset[axis]) / p.PixelsPerUnit[axis]
			v.Position[axis] = x
			if i == 0 {
				lo[axis], hi[axis] = x, x
			} else {
				lo[axis], hi[axis] = min(lo[axis], x), max(hi[axis], x)
			}
		}
	}
	p.Quad.Center, p.Quad.Size = lo.Add(hi).Scale(.5), hi.Subtract(lo)
	return m.vertices
}

// Sample in reverse draw order when a fold covers another triangle.
func (m *spriteMesh) sample(pt matrix.Vec2) (matrix.Vec2, bool) {
	for i := len(m.triangles) - 3; i >= 0; i -= 3 {
		t := m.triangles[i : i+3]
		a, b, c := &m.vertices[t[0]], &m.vertices[t[1]], &m.vertices[t[2]]
		start := a.Position.AsVec2()
		u, v, q := b.Position.AsVec2().Subtract(start), c.Position.AsVec2().Subtract(start), pt.Subtract(start)
		det := cross(u, v)
		if det == 0 {
			continue
		}
		x, y := cross(q, v)/det, cross(u, q)/det
		if x >= -1e-6 && y >= -1e-6 && x+y <= 1.000001 {
			return a.UV0.Scale(1 - x - y).Add(b.UV0.Scale(x)).Add(c.UV0.Scale(y)), true
		}
	}
	return matrix.Vec2{}, false
}
