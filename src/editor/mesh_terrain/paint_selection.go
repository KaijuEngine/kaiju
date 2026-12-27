package mesh_terrain

import (
	"fmt"

	"kaijuengine.com/matrix"
)

// ClearIncompatiblePaintPoints handles mode edits without an explicit new
// point list. A lasso polygon and a brush path use the same storage, so the
// points cannot be carried across a change in their meaning. Other paint
// modes can keep a stroke's points while they are inactive.
func (op *Operation) ClearIncompatiblePaintPoints(previousMode string) {
	if (op.Tool == "paint" || op.Tool == "vertexPaint") && (previousMode == "lasso") != (op.Mode == "lasso") {
		op.Points = nil
	}
}

// Numeric placements may not have a pick ray. In that case use the nearest
// triangle center in terrain coordinates.
func faceForBrush(m *Mesh, op Operation) int {
	face := op.Brush.HitFace - 1
	if face >= 0 && face < len(m.Indices)/3 {
		return face
	}
	dist := matrix.Inf(1)
	face = 0
	for i := 0; i < len(m.Indices); i += 3 {
		tri := m.Indices[i : i+3]
		p := m.Positions[tri[0]].Add(m.Positions[tri[1]]).Add(m.Positions[tri[2]]).Shrink(3)
		if d := p.Subtract(op.Center).LengthSquared(); d < dist {
			dist, face = d, i/3
		}
	}
	return face
}

// Whole-region paint tools use the same channel, opacity and layer restore
// rules as a stamp. Touch each selected vertex once, including shared edges.
func paintSelection(m *Mesh, op Operation) ([]brushVertex, error) {
	if len(m.Indices) == 0 {
		return nil, fmt.Errorf("paint requires a surface")
	}
	selected := make([]bool, len(m.Positions))
	switch op.Mode {
	case "floodBrush":
		vertices, faces, err := op.paintScope(m)
		if err != nil {
			return nil, err
		}
		for i, p := range m.Positions {
			selected[i] = (vertices == nil || vertices[i]) && p.Subtract(op.Center).LengthSquared() <= op.Radius*op.Radius
		}
		fillPaintIslands(m, selected, faces)
	case "fill":
		for i := range selected {
			selected[i] = true
		}
	case "lasso":
		if err := paintLasso(m, op, selected); err != nil {
			return nil, err
		}
	default:
		face := faceForBrush(m, op)
		switch op.Mode {
		case "triangle":
			for _, id := range m.Indices[face*3 : face*3+3] {
				selected[id] = true
			}
		case "section":
			for i, id := range m.Indices {
				if len(m.Sections) == 0 || m.Sections[i/3] == m.Sections[face] {
					selected[id] = true
				}
			}
		case "flood":
			if op.Tool == "vertexPaint" && paintSeamFilter(op) {
				// The face walk in filterPaintRegion can cross matching split
				// corners. Include those candidates before resolving seams.
				for i := range selected {
					selected[i] = true
				}
			} else {
				paintIsland(m, m.Indices[face*3], selected)
			}
		}
	}
	count := 0
	for _, on := range selected {
		if on {
			count++
		}
	}
	region := make([]brushVertex, 0, count)
	mask := m.Weights[op.Mask]
	for i, on := range selected {
		if !on {
			continue
		}
		w := brushMask(mask, i, op.Brush.InvertMask)
		region = append(region, brushVertex{id: i, weight: w})
	}
	return region, nil
}

// Union edges directly rather than allocating adjacency for the whole mesh.
func paintIsland(m *Mesh, seed uint32, selected []bool) {
	selected[seed] = true
	fillPaintIslands(m, selected, nil)
}

func fillPaintIslands(m *Mesh, selected, faces []bool) {
	parent := make([]uint32, len(m.Positions))
	for i := range parent {
		parent[i] = uint32(i)
	}
	root := func(id uint32) uint32 {
		for id != parent[id] {
			parent[id] = parent[parent[id]]
			id = parent[id]
		}
		return id
	}
	for i := 0; i < len(m.Indices); i += 3 {
		if faces != nil && !faces[i/3] {
			continue
		}
		a := root(m.Indices[i])
		parent[root(m.Indices[i+1])] = a
		parent[root(m.Indices[i+2])] = a
	}
	for i, on := range selected {
		if on {
			selected[root(uint32(i))] = true
		}
	}
	for i := range selected {
		selected[i] = selected[root(uint32(i))]
	}
}

func paintLasso(m *Mesh, op Operation, selected []bool) error {
	if len(op.Points) < 3 {
		return fmt.Errorf("paint lasso needs at least three points")
	}
	axis := brushAxis(op.Normal)
	x := axis.Orthogonal().Normal()
	z := axis.Cross(x)
	project := func(p matrix.Vec3) matrix.Vec3 {
		d := p.Subtract(op.Points[0])
		return matrix.Vec3{d.Dot(x), 0, d.Dot(z)}
	}
	path := modifierPath{points: make([]matrix.Vec3, len(op.Points)), closed: true}
	var lo, hi matrix.Vec3
	for i, p := range op.Points {
		q := project(p)
		path.points[i] = q
		lo, hi = matrix.Vec3Min(lo, q), matrix.Vec3Max(hi, q)
	}
	for i, p := range m.Positions {
		q := project(p)
		if q.X() < lo.X() || q.X() > hi.X() || q.Z() < lo.Z() || q.Z() > hi.Z() {
			continue
		}
		d, _ := path.sample(q)
		selected[i] = d <= matrix.Tiny
	}
	return nil
}
