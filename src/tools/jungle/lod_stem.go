package jungle

import (
	"cmp"
	"slices"

	"kaijuengine.com/matrix"
)

// Blender splits the normals and UV seams of these stems. Weld positions
// temporarily to identify each disconnected stem, never for drawing.
type lodStem struct {
	ids  []uint32
	area matrix.Float
}

func (l *SectionLOD) prepareStems() {
	welded := make(map[matrix.Vec3]int, len(l.indices)/6)
	var parent []int
	root := func(id int) int {
		for parent[id] != id {
			parent[id] = parent[parent[id]]
			id = parent[id]
		}
		return id
	}
	faces := make([]int, len(l.indices)/3)
	for i := range faces {
		for k, id := range l.indices[3*i : 3*i+3] {
			p := l.source[id].Position
			j, ok := welded[p]
			if !ok {
				j = len(parent)
				welded[p] = j
				parent = append(parent, j)
			}
			if k == 0 {
				faces[i] = root(j)
			} else {
				parent[root(j)] = faces[i]
			}
		}
	}
	byRoot := make(map[int]int)
	for i, id := range faces {
		j := root(id)
		stem, ok := byRoot[j]
		if !ok {
			stem = len(l.stems)
			l.stems = append(l.stems, lodStem{})
			byRoot[j] = stem
		}
		s := &l.stems[stem]
		ids := l.indices[3*i : 3*i+3]
		a, b, c := l.source[ids[0]].Position, l.source[ids[1]].Position, l.source[ids[2]].Position
		s.area += b.Subtract(a).Cross(c.Subtract(a)).Length() * .5
		s.ids = append(s.ids, ids...)
	}
	slices.SortStableFunc(l.stems, func(a, b lodStem) int { return cmp.Compare(b.area, a.area) })
}

// The source bark wraps in U with V following the length of the stem.
// Decimate whole rings to retain the original taper, curvature and UV seams.
// Spend the first six triangles on a triangular prism, then refine long stems
// before spending the remaining budget on smaller twigs.
func (l *SectionLOD) emitStems(m *lodMesh, budget int) {
	var area matrix.Float
	for _, s := range l.stems {
		area += s.area
	}
	var ids []uint32
	var rows []int
	for _, s := range l.stems {
		remaining := budget - len(m.indices)/3
		if remaining < 2 || s.area <= 0 {
			break
		}
		share := min(remaining, max(6, int(matrix.Float(remaining)*s.area/max(s.area, area))))
		area -= s.area

		ids = append(ids[:0], s.ids...)
		slices.SortFunc(ids, func(i, j uint32) int {
			a, b := l.source[i].UV0, l.source[j].UV0
			return cmp.Or(cmp.Compare(a[1], b[1]), cmp.Compare(a[0], b[0]), cmp.Compare(i, j))
		})
		ids = slices.CompactFunc(ids, func(i, j uint32) bool { return l.source[i].UV0 == l.source[j].UV0 })
		rows = rows[:0]
		// The cap centers have separate V coordinates. Keeping those
		// singletons as rings collapses both ends of a one-segment stem.
		write := 0
		for i := 0; i < len(ids); {
			end := i + 1
			for end < len(ids) && l.source[ids[i]].UV0[1] == l.source[ids[end]].UV0[1] {
				end++
			}
			if end-i >= 3 && l.source[ids[i]].Position != l.source[ids[(i+end)/2]].Position {
				rows = append(rows, write)
				write += copy(ids[write:], ids[i:end])
			}
			i = end
		}
		if len(rows) < 2 {
			continue
		}
		rows = append(rows, write)
		sides := min(8, max(3, int(matrix.Sqrt(matrix.Float(share)/4))))
		segments := min(len(rows)-2, max(1, share/(2*sides)))
		if share < 6 {
			// Below six triangles use one or two crossing ribbons cut
			// through the stem instead of a collapsed triangular prism.
			for i := range share / 2 {
				base := uint32(len(m.vertices))
				for _, r := range [...]int{0, len(rows) - 2} {
					ring := ids[rows[r]:rows[r+1]]
					for _, quarter := range [...]int{i, i + 2} {
						id := ring[(quarter*(len(ring)-1)+2)/4]
						m.vertices = append(m.vertices, l.source[id])
					}
				}
				m.stemTriangle(base, base+2, base+1)
				m.stemTriangle(base+1, base+2, base+3)
			}
			continue
		}
		start := uint32(len(m.vertices))
		for j := 0; j <= segments; j++ {
			r := (j*(len(rows)-2) + segments/2) / segments
			ring := ids[rows[r]:rows[r+1]]
			for k := 0; k <= sides; k++ {
				id := ring[(k*(len(ring)-1)+sides/2)/sides]
				m.vertices = append(m.vertices, l.source[id])
			}
		}
		for row := range segments {
			for col := range sides {
				a := start + uint32(row*(sides+1)+col)
				b := a + uint32(sides+1)
				m.stemTriangle(a, b, a+1)
				m.stemTriangle(a+1, b, b+1)
			}
		}
	}
}

func (m *lodMesh) stemTriangle(a, b, c uint32) {
	x, y, z := &m.vertices[a], &m.vertices[b], &m.vertices[c]
	normal := y.Position.Subtract(x.Position).Cross(z.Position.Subtract(x.Position))
	if normal == (matrix.Vec3{}) {
		return
	}
	if normal.Dot(x.Normal.Add(y.Normal).Add(z.Normal)) < 0 {
		b, c = c, b
	}
	m.indices = append(m.indices, a, b, c)
}
