package mesh_terrain

import (
	"fmt"

	"kaijuengine.com/matrix"
	"kaijuengine.com/tinybvh"
)

func paintSeamFilter(op Operation) bool {
	return op.Brush.StopUV || op.Brush.StopNormals || op.Brush.FaceAngle > 0 && op.Brush.FaceAngle < 180
}

// Filter faces before collecting corners so a rejected face cannot leak
// across a selected edge when hard colors are enabled.
func filterPaintRegion(m *Mesh, op Operation, region []brushVertex, restore bool, scope []bool, mirror *Operation) ([]brushVertex, error) {
	b := op.Brush
	hard := b.HardEdges && !restore && op.Mode != "smooth" && op.Mode != "soften"
	visible := b.Visibility == "frontFacing" || b.Visibility == "unoccluded"
	walk := paintSeamFilter(op) && op.Mode != "lasso" && op.Mode != "fill" && op.Mode != "triangle"
	if !hard && !visible && !walk {
		return region, nil
	}
	if len(m.Indices) == 0 {
		return nil, nil
	}
	var tree *tinybvh.BVH
	if b.Visibility == "unoccluded" {
		var err error
		tree, err = tinybvh.New(m.Positions, op.PaintPreview(*m).Indices, tinybvh.Options{})
		if err != nil {
			return nil, err
		}
	}
	seed := faceForBrush(m, op)
	otherSeed := seed
	if mirror != nil {
		otherSeed = faceForBrush(m, *mirror)
	}
	touched := make([]bool, len(m.Positions))
	for _, v := range region {
		touched[v.id] = v.weight > 0
	}
	faces := make([]bool, len(m.Indices)/3)
	for f := range faces {
		if scope != nil && !scope[f] {
			continue
		}
		ids := m.Indices[f*3:][:3]
		if !touched[ids[0]] && !touched[ids[1]] && !touched[ids[2]] {
			continue
		}
		if op.Mode == "triangle" && f != seed || op.Mode == "section" && len(m.Sections) != 0 && m.Sections[f] != m.Sections[seed] {
			continue
		}
		if hard && op.Mode == "lasso" && !(touched[ids[0]] && touched[ids[1]] && touched[ids[2]]) {
			continue
		}
		if hard && (op.Mode == "" || op.Mode == "brush" || op.Mode == "eraseColor") && f != seed && f != otherSeed {
			center := m.Positions[ids[0]].Add(m.Positions[ids[1]]).Add(m.Positions[ids[2]]).Shrink(3)
			if center.Subtract(op.Center).LengthSquared() > op.Radius*op.Radius && (mirror == nil || center.Subtract(mirror.Center).LengthSquared() > op.Radius*op.Radius) {
				continue
			}
		}
		if visible {
			a, c, d := m.Positions[ids[0]], m.Positions[ids[1]], m.Positions[ids[2]]
			offset := a.Add(c).Add(d).Shrink(3).Subtract(b.Eye)
			if c.Subtract(a).Cross(d.Subtract(a)).Dot(offset) >= 0 {
				continue
			}
			if tree != nil && tree.IsOccluded(tinybvh.Ray{Origin: b.Eye, Direction: offset, Limit: 1 - .00001}) {
				continue
			}
		}
		faces[f] = true
	}
	if walk {
		filterConnectedFaces(m, faces, seed, otherSeed, b)
	}
	const inside, outside = 1, 2
	use := make([]uint8, len(touched))
	for i, id := range m.Indices {
		if faces[i/3] {
			use[id] |= inside
		} else {
			use[id] |= outside
		}
	}
	out := region[:0]
	for _, v := range region {
		if use[v.id]&inside != 0 && touched[v.id] {
			out = append(out, v)
		}
	}
	if hard {
		split := make(map[uint32]uint32)
		for k, v := range out {
			if use[v.id]&outside == 0 {
				continue
			}
			newID, err := splitPaintCorner(m, v.id)
			if err != nil {
				return nil, err
			}
			split[uint32(v.id)] = newID
			out[k].id = int(newID)
		}
		for i, id := range m.Indices {
			if faces[i/3] {
				if to, ok := split[id]; ok {
					m.Indices[i] = to
				}
			}
		}
	}
	return out, nil
}

func splitPaintCorner(m *Mesh, i int) (uint32, error) {
	if len(m.Positions) >= MaxVertices {
		return 0, fmt.Errorf("paint split exceeds terrain vertex limit")
	}
	newID := len(m.Positions)
	if len(m.NormalGroups) == 0 {
		m.NormalGroups = make([]uint32, newID)
	}
	if m.NormalGroups[i] == 0 {
		m.NormalGroups[i] = uint32(i) + MaxTriangles + 2
	}
	m.Positions = editVertexCount(m.Positions, i, false)
	m.NormalGroups = editVertexCount(m.NormalGroups, i, false)
	m.Normals = editVertexCount(m.Normals, i, false)
	m.UVs = editVertexCount(m.UVs, i, false)
	m.Colors = editVertexCount(m.Colors, i, false)
	for name, w := range m.Weights {
		m.Weights[name] = editVertexCount(w, i, false)
	}
	return uint32(newID), nil
}

// Geometric edges connect when both endpoints match. Optional attributes
// become part of the key, creating barriers at UV or shading discontinuities.
func filterConnectedFaces(m *Mesh, faces []bool, seed, otherSeed int, b BrushOptions) {
	type corner struct {
		p, n matrix.Vec3
		uv   matrix.Vec2
	}
	aliases := make(map[corner]uint32)
	canonical := make([]uint32, len(m.Positions))
	for i, p := range m.Positions {
		k := corner{p: p}
		if b.StopUV && len(m.UVs) > 0 {
			k.uv = m.UVs[i]
		}
		if b.StopNormals && len(m.Normals) > 0 {
			k.n = m.Normals[i]
		}
		if id, ok := aliases[k]; ok {
			canonical[i] = id
		} else {
			aliases[k] = uint32(i)
			canonical[i] = uint32(i)
		}
	}
	type edge [2]uint32
	owners := make(map[edge]int)
	parent := make([]int, len(faces))
	root := func(i int) int {
		for parent[i] != i {
			parent[i] = parent[parent[i]]
			i = parent[i]
		}
		return i
	}
	normal := func(i int) matrix.Vec3 {
		ids := m.Indices[3*i:][:3]
		p := m.Positions[ids[0]]
		return m.Positions[ids[1]].Subtract(p).Cross(m.Positions[ids[2]].Subtract(p)).Normal()
	}
	cutoff := matrix.Cos(matrix.Deg2Rad(b.FaceAngle))
	for f, on := range faces {
		parent[f] = f
		if !on {
			continue
		}
		ids := m.Indices[3*f:][:3]
		for k, id := range ids {
			a, c := canonical[id], canonical[ids[(k+1)%3]]
			e := edge{min(a, c), max(a, c)}
			if neighbor, ok := owners[e]; ok {
				if b.FaceAngle > 0 && b.FaceAngle < 180 && normal(neighbor).Dot(normal(f)) < cutoff {
					continue
				}
				parent[root(f)] = root(neighbor)
			} else {
				owners[e] = f
			}
		}
	}
	group, otherGroup := root(seed), root(otherSeed)
	for f := range faces {
		faces[f] = faces[f] && (root(f) == group || root(f) == otherGroup)
	}
}
