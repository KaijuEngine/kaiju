package jungle

import (
	"kaijuengine.com/matrix"
	vg "kaijuengine.com/rendering/virtual_geometry"
)

// SectionLOD prepares distant representations of a static vegetation section.
// Keep the original indices for the nearest level. The inputs are borrowed and
// must remain unchanged until all levels have been cooked.
type SectionLOD struct {
	source  []vg.Vertex
	indices []uint32
	stems   []lodStem
	cards   []lodFace
	lo, hi  matrix.Vec3
	chart   lodChart
	charts  []lodChart
}

// CompactSection packs referenced vertices in first-use order without
// merging distinct source indices at seams. Both returned slices are owned
// by the caller. An invalid triangle list yields an empty mesh.
func CompactSection(vertices []vg.Vertex, indices []uint32) ([]vg.Vertex, []uint32) {
	if len(indices) == 0 || len(indices)%3 != 0 {
		return nil, nil
	}
	remap := make([]uint32, len(vertices))
	local := make([]uint32, len(indices))
	count := uint32(0)
	for i, id := range indices {
		if uint64(id) >= uint64(len(vertices)) {
			return nil, nil
		}
		if remap[id] == 0 {
			count++
			remap[id] = count
		}
		local[i] = remap[id] - 1
	}
	compact := make([]vg.Vertex, count)
	for id, j := range remap {
		if j != 0 {
			compact[j-1] = vertices[id]
		}
	}
	return compact, local
}

func NewSectionLOD(vertices []vg.Vertex, indices []uint32, masked bool) *SectionLOD {
	if len(indices) == 0 || len(indices)%3 != 0 {
		return &SectionLOD{}
	}
	for _, id := range indices {
		if uint64(id) >= uint64(len(vertices)) {
			return &SectionLOD{}
		}
	}
	l := &SectionLOD{source: vertices, indices: indices}
	// Berries have no UV chart. Keep their constant texture sample.
	if !masked {
		uv := vertices[indices[0]].UV0
		for _, id := range indices {
			if vertices[id].UV0 != uv {
				l.prepareStems()
				return l
			}
		}
	}
	l.lo, l.hi = vertices[indices[0]].Position, vertices[indices[0]].Position
	l.chart = lodChart{vertices[indices[0]].UV0, vertices[indices[0]].UV0}
	for _, id := range indices {
		p := &vertices[id]
		for d := range 3 {
			l.lo[d] = min(l.lo[d], p.Position[d])
			l.hi[d] = max(l.hi[d], p.Position[d])
		}
		l.chart.include(p.UV0)
	}
	// Hard-split palm fronds and tree leaves reuse a narrow section
	// of the atlas. Smooth ground cover has multiple blade charts.
	if l.chart.hi[0]-l.chart.lo[0] > .35 {
		l.prepareCharts()
	}
	l.cards = make([]lodFace, 0, len(indices)/3)
	for i := 0; i < len(indices); i += 3 {
		a, b, c := vertices[indices[i]].Position, vertices[indices[i+1]].Position, vertices[indices[i+2]].Position
		area := b.Subtract(a).Cross(c.Subtract(a)).Length() * .5
		if area > 0 {
			l.cards = append(l.cards, lodFace{a.Add(b).Add(c).Scale(1.0 / 3), area, i})
		}
	}
	return l
}

// SimplifySection is the one-shot form of NewSectionLOD(...).Simplify.
func SimplifySection(vertices []vg.Vertex, indices []uint32, masked bool, targetTriangles int) ([]vg.Vertex, []uint32) {
	if targetTriangles < 1 {
		return nil, nil
	}
	return NewSectionLOD(vertices, indices, masked).Simplify(targetTriangles)
}

// Simplify returns a compact independent mesh with at most targetTriangles
// triangles. Invalid input or an empty budget yields an empty mesh.
func (l *SectionLOD) Simplify(targetTriangles int) ([]vg.Vertex, []uint32) {
	if targetTriangles <= 0 || len(l.indices) == 0 {
		return nil, nil
	}
	if targetTriangles >= len(l.indices)/3 {
		return CompactSection(l.source, l.indices)
	}
	mesh := lodMesh{vertices: make([]vg.Vertex, 0, 2*targetTriangles), indices: make([]uint32, 0, 3*targetTriangles)}
	if len(l.stems) > 0 && targetTriangles >= 2 {
		l.emitStems(&mesh, targetTriangles)
	} else if len(l.cards) > 0 && targetTriangles >= 2 {
		// Partition a private copy so repeated calls are order independent.
		l.emitCards(&mesh, append([]lodFace(nil), l.cards...), targetTriangles/2)
	}
	if len(mesh.indices) == 0 {
		for i := 0; i < len(l.indices); i += 3 {
			a, b, c := l.source[l.indices[i]], l.source[l.indices[i+1]], l.source[l.indices[i+2]]
			if b.Position.Subtract(a.Position).Cross(c.Position.Subtract(a.Position)).Length() > 0 {
				return []vg.Vertex{a, b, c}, []uint32{0, 1, 2}
			}
		}
		return nil, nil
	}
	return mesh.vertices, mesh.indices
}

type lodMesh struct {
	vertices []vg.Vertex
	indices  []uint32
}

type lodFace struct {
	center matrix.Vec3
	area   matrix.Float
	first  int
}

// Split by spatial extent, allocating the card budget in proportion to surface
// area. This keeps sparse twigs from dominating denser parts of the crown.
func (l *SectionLOD) emitCards(m *lodMesh, faces []lodFace, budget int) {
	lo, hi := faces[0].center, faces[0].center
	var area matrix.Float
	for _, f := range faces {
		area += f.area
		for d := range 3 {
			lo[d] = min(lo[d], f.center[d])
			hi[d] = max(hi[d], f.center[d])
		}
	}
	if budget > 1 && len(faces) > 1 {
		axis := 0
		for d := 1; d < 3; d++ {
			if hi[d]-lo[d] > hi[axis]-lo[axis] {
				axis = d
			}
		}
		mid := (hi[axis] + lo[axis]) * .5
		n := 0
		var left matrix.Float
		for i, f := range faces {
			if f.center[axis] < mid {
				left += f.area
				faces[i], faces[n] = faces[n], faces[i]
				n++
			}
		}
		if n > 0 && n < len(faces) {
			portion := int(matrix.Float(budget)*left/area + .5)
			portion = max(1, min(budget-1, portion))
			l.emitCards(m, faces[:n], portion)
			l.emitCards(m, faces[n:], budget-portion)
			return
		}
	}
	// Select a source triangle by surface area. Its UV gradients preserve
	// blade orientation and mirrored chart handedness without a random seed.
	sample := faces[0]
	target := area * .5
	for _, f := range faces {
		target -= f.area
		if target <= 0 {
			sample = f
			break
		}
	}
	l.emitCard(m, sample, area, lo.Add(hi).Scale(.5), len(faces))
}
