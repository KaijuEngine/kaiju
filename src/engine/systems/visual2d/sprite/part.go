package sprite

import (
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
}

func (p *Part) quads() []visual2d.Quad {
	if p.Patches != nil {
		return p.Patches
	}
	return []visual2d.Quad{p.Quad}
}

// Geometry concatenates parts for shared picking and bounds. Each material
// draw uses only the subset sampling its own texture.
func Geometry(parts []Part) ([]rendering.Vertex, []uint32) {
	n := 0
	for i := range parts {
		n += len(parts[i].quads())
	}
	vertices := make([]rendering.Vertex, 0, 4*n)
	indices := make([]uint32, 0, 6*n)
	verts, ids := rendering.MeshQuadData()
	for i := range parts {
		p := &parts[i]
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
	for _, q := range p.quads() {
		x := (point[0]-q.Center[0])/q.Size[0] + .5
		y := (point[1]-q.Center[1])/q.Size[1] + .5
		if x >= 0 && x <= 1 && y >= 0 && y <= 1 {
			return matrix.Vec2{q.UVs[0] + x*q.UVs[2], 1 - q.UVs[1] - y*q.UVs[3]}, true
		}
	}
	return matrix.Vec2{}, false
}
