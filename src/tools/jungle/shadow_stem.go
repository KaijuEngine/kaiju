package jungle

import (
	"cmp"
	"slices"

	"kaijuengine.com/matrix"
	vg "kaijuengine.com/rendering/virtual_geometry"
)

// ShadowStems cooks a position-only depth proxy for opaque bark with U
// around each stem and V along its length. Every omitted ring corner lies
// within tolerance (mesh units) of the corresponding retained edge. The
// resulting change to rasterized depth also depends on the light direction.
// Returns nil slices when no rings can be removed.
func ShadowStems(vertices []vg.Vertex, indices []uint32, tolerance matrix.Float) ([]vg.Vertex, []uint32) {
	if !(tolerance > 0 && tolerance <= matrix.FloatMax) || len(indices) < 36 || len(indices)%3 != 0 {
		return nil, nil
	}
	// Constant UV sections (e.g. berries) have no ring structure.
	if len(vertices) == 0 || !slices.ContainsFunc(vertices, func(v vg.Vertex) bool { return v.UV0 != vertices[0].UV0 }) {
		return nil, nil
	}
	// Select the low-U copy at each wrap seam so columns align across rings.
	weld := make(map[matrix.Vec3]uint32, len(indices)/6)
	for _, id := range indices {
		if uint64(id) >= uint64(len(vertices)) {
			return nil, nil
		}
		v := &vertices[id]
		if old, ok := weld[v.Position]; !ok || v.UV0[0] < vertices[old].UV0[0] {
			weld[v.Position] = id
		}
	}
	l := SectionLOD{source: vertices, indices: indices}
	l.prepareStems()
	remap := make([]uint32, len(vertices))
	grid := make([]stemCorner, len(vertices))
	var ids []uint32
	for _, stem := range l.stems {
		ids = ids[:0]
		for j, i := range stem.ids {
			id := weld[vertices[i].Position]
			stem.ids[j] = id
			if remap[id] == 0 {
				remap[id] = id + 1
				ids = append(ids, id)
			}
		}
		slices.SortFunc(ids, func(i, j uint32) int {
			a, b := vertices[i].UV0, vertices[j].UV0
			return cmp.Or(cmp.Compare(a[1], b[1]), cmp.Compare(a[0], b[0]))
		})
		rings, sides := stemRings(vertices, ids, len(stem.ids), grid)
		if sides > 0 && validStemFaces(stem.ids, rings, grid, sides) {
			collapseStemRings(vertices, rings, sides, tolerance*tolerance, remap)
		}
	}

	// Reuse the original winding, diagonals and end caps. A collapsed
	// strip maps both rows to one ring and emits no triangles.
	out := make([]uint32, 0, len(indices))
	// Submit each connected component together for post-transform reuse.
	for _, stem := range l.stems {
		for i := 0; i < len(stem.ids); i += 3 {
			face := stem.ids[i : i+3]
			a, b, c := remap[face[0]]-1, remap[face[1]]-1, remap[face[2]]-1
			if a != b && a != c && b != c {
				out = append(out, a, b, c)
			}
		}
	}
	if len(out) == 0 || len(out) == len(indices) {
		return nil, nil
	}
	return CompactSection(vertices, out)
}

type stemCorner struct {
	row, col int32
	used     uint8
	opposite uint8
}

// Only regular wrapped strips with optional singleton cap centers qualify.
func stemRings(v []vg.Vertex, ids []uint32, indexCount int, grid []stemCorner) ([]uint32, int) {
	if len(ids) < 9 {
		return nil, 0
	}
	caps := 0
	if v[ids[0]].UV0[1] != v[ids[1]].UV0[1] {
		grid[ids[0]] = stemCorner{row: -1, col: -1}
		ids = ids[1:]
		caps++
	}
	last := ids[len(ids)-1]
	endCap := v[last].UV0[1] != v[ids[len(ids)-2]].UV0[1]
	if endCap {
		ids = ids[:len(ids)-1]
		caps++
	}
	sides := 1
	for sides < len(ids) && v[ids[sides]].UV0[1] == v[ids[0]].UV0[1] {
		sides++
	}
	if sides < 3 || len(ids)%sides != 0 || len(ids) < 3*sides ||
		indexCount != 6*(len(ids)-sides)+3*caps*sides {
		return nil, 0
	}
	if endCap {
		grid[last] = stemCorner{row: int32(len(ids) / sides), col: -1}
	}
	for i, id := range ids {
		uv := v[id].UV0
		if uv[0] != v[ids[i%sides]].UV0[0] || uv[1] != v[ids[i-i%sides]].UV0[1] ||
			i%sides > 0 && uv[0] == v[ids[i-1]].UV0[0] {
			return nil, 0
		}
		grid[id] = stemCorner{row: int32(i / sides), col: int32(i % sides)}
	}
	return ids, sides
}

// Every triangle must connect one ring edge to the adjacent row. The
// expected face count plus uniqueness covers every edge on both sides,
// except for open ends. A cap can only connect to its own end ring.
func validStemFaces(faces, rings []uint32, grid []stemCorner, sides int) bool {
	for i := 0; i < len(faces); i += 3 {
		a, b, c := &grid[faces[i]], &grid[faces[i+1]], &grid[faces[i+2]]
		if a.row != b.row {
			if a.row == c.row {
				b, c = c, b
			} else {
				a, c = c, a
			}
		}
		if a.row != b.row || a.col < 0 || b.col < 0 || c.col >= 0 && c.col != a.col && c.col != b.col {
			return false
		}
		if (a.col+1)%int32(sides) != b.col {
			a, b = b, a
			if (a.col+1)%int32(sides) != b.col {
				return false
			}
		}
		side := uint8(1)
		if c.row == a.row+1 {
			side = 2
		} else if c.row != a.row-1 {
			return false
		}
		if a.used&side != 0 {
			return false
		}
		a.used |= side
		// Both triangles of a quad must use the same diagonal. Their
		// opposite corners therefore belong to different columns.
		if c.col >= 0 {
			quad := &grid[rings[int(min(a.row, c.row))*sides+int(a.col)]]
			column := uint8(1)
			if c.col == b.col {
				column = 2
			}
			if quad.opposite&column != 0 {
				return false
			}
			quad.opposite |= column
		}
	}
	return true
}

// Split the span at the worst deviation on any longitudinal edge. Testing
// the entire span avoids accumulating error along a chain of short segments.
func collapseStemRings(v []vg.Vertex, ids []uint32, sides int, limit2 matrix.Float, remap []uint32) {
	last := len(ids) - sides
	split := 0
	worst := limit2
	for k := range sides {
		a := v[ids[k]].Position
		edge := v[ids[last+k]].Position.Subtract(a)
		length2 := edge.LengthSquared()
		if length2 == 0 {
			return
		}
		for row := sides; row < last; row += sides {
			p := v[ids[row+k]].Position.Subtract(a)
			t := matrix.Clamp(p.Dot(edge)/length2, 0, 1)
			if d := p.Subtract(edge.Scale(t)).LengthSquared(); d > worst {
				worst, split = d, row
			}
		}
	}
	if split != 0 {
		collapseStemRings(v, ids[:split+sides], sides, limit2, remap)
		collapseStemRings(v, ids[split:], sides, limit2, remap)
		return
	}
	for i := sides; i < last; i++ {
		remap[ids[i]] = ids[i%sides] + 1
	}
}
