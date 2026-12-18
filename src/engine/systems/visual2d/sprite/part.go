package sprite

import (
	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/engine/systems/visual2d"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

// Part is one independently textured layer of a sprite. Patches, when set,
// replace the rectangle with border geometry in the same local coordinate
// system. Each patch has its own filtering bounds within the atlas.
type Part struct {
	Layer                string
	Texture              string
	Quad                 visual2d.Quad
	Patches              []visual2d.Quad
	Tint                 matrix.Color
	Pivot, PixelsPerUnit matrix.Vec2
	mesh                 *spriteMesh
}

func (p *Part) quads() []visual2d.Quad {
	if p.Patches != nil {
		return p.Patches
	}
	return []visual2d.Quad{p.Quad}
}

// WorldBounds transforms each visible vertex, including sparse mesh outlines,
// without allocating another set of upload buffers to answer a gameplay query.
func WorldBounds(parts []Part, world matrix.Mat4) (geometry.AABB, bool) {
	var lo, hi matrix.Vec3
	anyPoint := false
	include := func(local matrix.Vec3) {
		p := world.TransformPoint(local)
		if !anyPoint {
			lo, hi, anyPoint = p, p, true
			return
		}
		lo, hi = matrix.Vec3Min(lo, p), matrix.Vec3Max(hi, p)
	}
	for i := range parts {
		part := &parts[i]
		if m := part.mesh; m != nil {
			for j := range m.vertices {
				include(m.vertices[j].Position)
			}
			continue
		}
		for _, q := range part.quads() {
			half := q.Size.Scale(.5)
			for _, x := range [2]matrix.Float{-half[0], half[0]} {
				for _, y := range [2]matrix.Float{-half[1], half[1]} {
					include(matrix.Vec3{q.Center[0] + x, q.Center[1] + y, 0})
				}
			}
		}
	}
	return geometry.AABBFromMinMax(lo, hi), anyPoint
}

// Geometry concatenates parts for shared picking and bounds. Each material
// draw uses only the subset sampling its own texture.
func Geometry(parts []Part) ([]rendering.Vertex, []uint32) {
	n, elements := 0, 0
	for i := range parts {
		if m := parts[i].mesh; m != nil {
			n += len(m.vertices)
			elements += len(m.triangles)
		} else {
			count := len(parts[i].quads())
			n += count * 4
			elements += count * 6
		}
	}
	vertices := make([]rendering.Vertex, 0, n)
	indices := make([]uint32, 0, elements)
	verts, ids := rendering.MeshQuadData()
	for i := range parts {
		p := &parts[i]
		if m := p.mesh; m != nil {
			base := uint32(len(vertices))
			for _, v := range m.vertices {
				v.Color = p.Tint
				vertices = append(vertices, v)
			}
			for _, j := range m.triangles {
				indices = append(indices, base+j)
			}
			continue
		}
		for _, q := range p.quads() {
			base := uint32(len(vertices))
			for _, v := range verts {
				v.Position[0] = q.Center[0] + q.Size[0]*v.Position[0]
				v.Position[1] = q.Center[1] + q.Size[1]*v.Position[1]
				v.UV0[0] = q.UVs[0] + v.UV0[0]*q.UVs[2]
				v.UV0[1] = 1 - q.UVs[1] - (1-v.UV0[1])*q.UVs[3]
				v.Color = p.Tint
				// This rigid quad carries a signed atlas rectangle in the
				// tangent channel. The sprite graph ignores ordinary tangents
				// when previewed on a mesh in Material Studio.
				v.JointIds[3] = -1
				v.Tangent = q.UVs
				vertices = append(vertices, v)
			}
			for _, j := range ids {
				indices = append(indices, base+j)
			}
		}
	}
	return vertices, indices
}

// Sample returns normalized top-left texture coordinates at a local point.
// Empty centers and spaces between layers do not produce a hit.
func (p *Part) Sample(point matrix.Vec2) (matrix.Vec2, bool) {
	if p.mesh != nil {
		return p.mesh.sample(point)
	}
	for _, q := range p.quads() {
		x := (point[0]-q.Center[0])/q.Size[0] + .5
		y := (point[1]-q.Center[1])/q.Size[1] + .5
		if x >= 0 && x <= 1 && y >= 0 && y <= 1 {
			return matrix.Vec2{q.UVs[0] + x*q.UVs[2], 1 - q.UVs[1] - y*q.UVs[3]}, true
		}
	}
	return matrix.Vec2{}, false
}
