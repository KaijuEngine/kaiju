package mesh_terrain

import (
	"fmt"
	"slices"

	"kaijuengine.com/matrix"
)

// Weld two selected boundary spans, including borders with different
// tessellation. Take the union of arc-length samples on the two sides,
// splitting incident faces only where a sample is missing. Keep the
// first edge's positions and attributes along the common seam.
func weldSpans(m *Mesh, op Operation) error {
	var spans [2][]uint32
	nearest := [2]matrix.Float{matrix.Inf(1), matrix.Inf(1)}
	err := cornerSpans(m, op.CornerAngle, func(span []uint32) {
		if span[0] == span[len(span)-1] {
			return
		}
		for j := 1; j < len(span); j++ {
			a, b := m.Positions[span[j-1]], m.Positions[span[j]]
			d := b.Subtract(a)
			if d.LengthSquared() == 0 {
				continue
			}
			for k, p := range [2]matrix.Vec3{op.Center, op.SpanTarget} {
				t := matrix.Clamp(p.Subtract(a).Dot(d)/d.LengthSquared(), 0, 1)
				if dist := p.SquareDistance(a.Add(d.Scale(t))); dist < nearest[k] {
					nearest[k], spans[k] = dist, span
				}
			}
		}
	})
	if err != nil {
		return err
	}
	a, b := spans[0], slices.Clone(spans[1])
	if len(a) == 0 || len(b) == 0 {
		return fmt.Errorf("choose two open edge spans")
	}
	slices.Reverse(b)
	fixed := make(map[uint32]bool, len(a))
	for _, v := range a {
		fixed[v] = true
	}
	for _, v := range b {
		if fixed[v] {
			return fmt.Errorf("select two disjoint boundary spans")
		}
	}
	dir := func(span []uint32) matrix.Vec3 { return m.Positions[span[len(span)-1]].Subtract(m.Positions[span[0]]) }
	if dir(a).Dot(dir(b)) <= 0 {
		return fmt.Errorf("choose facing spans")
	}
	lengths := func(span []uint32) []matrix.Float {
		d := make([]matrix.Float, len(span))
		for i := 1; i < len(span); i++ {
			d[i] = d[i-1] + m.Positions[span[i]].Distance(m.Positions[span[i-1]])
		}
		for i := range d {
			d[i] /= d[len(d)-1]
		}
		return d
	}
	x, y := lengths(a), lengths(b)
	extra := make(map[refinementEdge][]uint32)
	remap := make(map[uint32]uint32, len(b))
	remap[b[0]] = a[0]
	added := 0
	for i, j := 1, 1; i < len(a) && j < len(b); {
		// Compare distances with a small tolerance for different sampling
		// orders on an otherwise identical straight edge.
		if matrix.Abs(x[i]-y[j]) <= matrix.Tiny && (i == len(a)-1) == (j == len(b)-1) {
			remap[b[j]] = a[i]
			i++
			j++
			continue
		}
		added++
		if len(m.Indices)/3+added > MaxTriangles {
			return fmt.Errorf("span weld exceeds triangle limit")
		}
		if i == len(a)-1 || j < len(b)-1 && y[j] < x[i] {
			if len(m.Positions) >= MaxVertices || x[i] <= x[i-1] {
				return fmt.Errorf("cannot subdivide target boundary")
			}
			t := (y[j] - x[i-1]) / (x[i] - x[i-1])
			v := interpolateEdge(m, a[i-1], a[i], t)
			remap[b[j]] = v
			key := refinementEdge{a[i-1], a[i]}
			extra[key] = append(extra[key], v)
			j++
		} else {
			key := refinementEdge{b[j], b[j-1]}
			extra[key] = append(extra[key], a[i])
			i++
		}
	}
	for j := 1; j < len(b); j++ {
		slices.Reverse(extra[refinementEdge{b[j], b[j-1]}])
	}
	indices := make([]uint32, 0, len(m.Indices)+3*added)
	var sections []int
	resolve := func(v uint32) uint32 {
		if id, ok := remap[v]; ok {
			return id
		}
		return v
	}
	for i := 0; i < len(m.Indices); i += 3 {
		face := m.Indices[i : i+3]
		appendFace := func(a, b, c uint32) {
			indices = append(indices, a, b, c)
			if len(m.Sections) > 0 {
				sections = append(sections, m.Sections[i/3])
			}
		}
		split := false
		for j, v := range face {
			w := face[(j+1)%3]
			if inserted := extra[refinementEdge{v, w}]; len(inserted) > 0 {
				start, opposite := resolve(v), resolve(face[(j+2)%3])
				for _, id := range inserted {
					appendFace(start, id, opposite)
					start = id
				}
				appendFace(start, resolve(w), opposite)
				split = true
				break
			}
		}
		if !split {
			appendFace(resolve(face[0]), resolve(face[1]), resolve(face[2]))
		}
	}
	m.Normals = nil
	*m = compactMesh(m, indices)
	m.Sections = sections
	return nil
}
