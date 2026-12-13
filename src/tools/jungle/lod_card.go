package jungle

import "kaijuengine.com/matrix"

type lodChart struct{ lo, hi matrix.Vec2 }

func (c *lodChart) include(uv matrix.Vec2) {
	for d := range 2 {
		c.lo[d] = min(c.lo[d], uv[d])
		c.hi[d] = max(c.hi[d], uv[d])
	}
}

// Split the atlas by connected vertex indices. UV seams are already split
// in the export. A grass blade must not sample the neighboring blades.
func (l *SectionLOD) prepareCharts() {
	parent := make([]uint32, len(l.source))
	for i := range parent {
		parent[i] = uint32(i)
	}
	root := func(i uint32) uint32 {
		for i != parent[i] {
			parent[i] = parent[parent[i]]
			i = parent[i]
		}
		return i
	}
	for i := 0; i < len(l.indices); i += 3 {
		a := root(l.indices[i])
		parent[root(l.indices[i+1])] = a
		parent[root(l.indices[i+2])] = a
	}
	l.charts = make([]lodChart, len(l.source))
	for i, v := range l.source {
		l.charts[i] = lodChart{v.UV0, v.UV0}
	}
	for _, id := range l.indices {
		l.charts[root(id)].include(l.source[id].UV0)
	}
	for _, id := range l.indices {
		l.charts[id] = l.charts[root(id)]
	}
}

func (l *SectionLOD) emitCard(m *lodMesh, f lodFace, area matrix.Float, center matrix.Vec3, count int) {
	ids := l.indices[f.first : f.first+3]
	a, b, c := l.source[ids[0]], l.source[ids[1]], l.source[ids[2]]
	if count == 1 {
		start := uint32(len(m.vertices))
		m.vertices = append(m.vertices, a, b, c)
		m.indices = append(m.indices, start, start+1, start+2)
		return
	}
	chart := l.chart
	if l.charts != nil {
		chart = l.charts[ids[0]]
	}
	uv := chart.hi.Subtract(chart.lo)
	e1, e2 := b.Position.Subtract(a.Position), c.Position.Subtract(a.Position)
	d1, d2 := b.UV0.Subtract(a.UV0), c.UV0.Subtract(a.UV0)
	n := e1.Cross(e2).Normal()
	sign := matrix.Float(1)
	if d1[0]*d2[1] < d1[1]*d2[0] {
		sign = -1
	}
	tangent := e1.Scale(d2[1]).Subtract(e2.Scale(d1[1])).Scale(sign)
	aspect := matrix.Float(1)
	if tangent.Length() > 0 && uv[0]*uv[1] > 0 {
		bitangent := e2.Scale(d1[0]).Subtract(e1.Scale(d2[0]))
		if bitangent.Length() > 0 {
			aspect = max(.14, min(4, uv[0]*tangent.Length()/(uv[1]*bitangent.Length())))
		}
		tangent = tangent.Normal()
	} else {
		tangent = e1.Normal()
	}
	vertical := n.Cross(tangent).Scale(sign)
	// At small projected sizes a tapered silhouette is more representative
	// than a stretched rectangle. Leave exact planar quads unchanged.
	corners := [4]matrix.Vec2{{0, 0}, {1, 0}, {1, 1}, {0, 1}}
	if count > 4 {
		corners = [4]matrix.Vec2{{.42, 0}, {1, .61}, {.54, 1}, {0, .54}}
		area *= 2
	}
	width := tangent.Scale(matrix.Sqrt(area * aspect))
	height := vertical.Scale(matrix.Sqrt(area / aspect))
	// Fit the oriented card into the prototype bounds used on the GPU.
	extent := matrix.Vec3Abs(width).Add(matrix.Vec3Abs(height))
	scale := matrix.Float(1)
	for d := range 3 {
		if extent[d] > 0 {
			scale = min(scale, (l.hi[d]-l.lo[d])/extent[d])
		}
	}
	if scale <= 0 {
		return
	}
	width = width.Scale(scale)
	height = height.Scale(scale)
	for d := range 3 {
		half := extent[d] * scale * .5
		center[d] = max(l.lo[d]+half, min(l.hi[d]-half, center[d]))
	}
	a.Normal = n
	a.Tangent = matrix.Vec4{tangent[0], tangent[1], tangent[2], sign}
	base := uint32(len(m.vertices))
	for _, p := range corners {
		a.Position = center.Add(width.Scale(p[0] - .5)).Add(height.Scale(p[1] - .5))
		a.UV0 = matrix.Vec2{chart.lo[0] + uv[0]*p[0], chart.lo[1] + uv[1]*p[1]}
		m.vertices = append(m.vertices, a)
	}
	if sign < 0 {
		m.indices = append(m.indices, base, base+2, base+1, base, base+3, base+2)
	} else {
		m.indices = append(m.indices, base, base+1, base+2, base, base+2, base+3)
	}
}
