package mesh_terrain

import "kaijuengine.com/matrix"

// Visit each pair in index order. Accept at most one change per face in
// a pass so that the adjacency table remains valid for all unused faces.
func flipRemeshEdges(m *Mesh, op *Operation, density func(matrix.Vec3) matrix.Float) {
	type pair struct{ first, second int }
	edges := make(map[refinementEdge]pair)
	for i, a := range m.Indices {
		b := m.Indices[i-i%3+(i+1)%3]
		key := refinementKey(a, b)
		p, seen := edges[key]
		switch {
		case !seen:
			p.first, p.second = i, -1
		case p.second == -1:
			p.second = i
		default:
			p.second = -2 // non-manifold
		}
		edges[key] = p
	}
	used := make([]bool, len(m.Indices)/3)
	eligible := make([]bool, len(m.Positions))
	for i, p := range m.Positions {
		eligible[i] = density(p) > 0 && (op.Mask == "" || op.maskFactor(m.Weights[op.Mask][i]) > 0)
	}
	threshold := matrix.Cos(matrix.Deg2Rad(op.SharpAngle))
	uvArea := func(a, b, c uint32) matrix.Float {
		x, y := m.UVs[b].Subtract(m.UVs[a]), m.UVs[c].Subtract(m.UVs[a])
		return x[0]*y[1] - x[1]*y[0]
	}
	for i, a := range m.Indices {
		if used[i/3] || !eligible[a] {
			continue
		}
		b, c := m.Indices[i-i%3+(i+1)%3], m.Indices[i-i%3+(i+2)%3]
		pairing := edges[refinementKey(a, b)]
		j := pairing.second
		if pairing.first != i || j < 0 || used[j/3] || m.Indices[j] != b || m.Indices[j-j%3+(j+1)%3] != a {
			continue
		}
		d := m.Indices[j-j%3+(j+2)%3]
		if c == d || !eligible[b] || !eligible[c] || !eligible[d] ||
			len(m.Sections) > 0 && m.Sections[i/3] != m.Sections[j/3] {
			continue
		}
		diagonal := refinementKey(c, d)
		if _, exists := edges[diagonal]; exists {
			continue
		}
		x, y, u, v := m.Positions[a], m.Positions[b], m.Positions[c], m.Positions[d]
		n0, q0 := remeshQuality(x, y, u)
		n1, q1 := remeshQuality(y, x, v)
		if q0 == 0 || q1 == 0 || op.SharpAngle > 0 && n0.Normal().Dot(n1.Normal()) < threshold {
			continue
		}
		n2, q2 := remeshQuality(u, v, y)
		n3, q3 := remeshQuality(v, u, x)
		if min(q2, q3) <= min(q0, q1)*1.0001 ||
			min(n0.Dot(n2), n1.Dot(n2), n0.Dot(n3), n1.Dot(n3)) <= 0 {
			continue
		}
		if len(m.UVs) > 0 {
			sign := uvArea(a, b, c)
			if sign*uvArea(b, a, d) <= 0 || sign*uvArea(c, d, b) <= 0 || sign*uvArea(d, c, a) <= 0 {
				continue
			}
		}
		edges[diagonal] = pair{-1, -1}
		used[i/3], used[j/3] = true, true
		copy(m.Indices[i-i%3:], []uint32{c, d, b})
		copy(m.Indices[j-j%3:], []uint32{d, c, a})
		m.Normals = nil
	}
}

// Squared area relative to squared edge energy is scale independent.
func remeshQuality(a, b, c matrix.Vec3) (matrix.Vec3, matrix.Float) {
	u, v := b.Subtract(a), c.Subtract(a)
	n := u.Cross(v)
	e := u.LengthSquared() + v.LengthSquared() + b.SquareDistance(c)
	if e == 0 {
		return n, 0
	}
	return n, n.LengthSquared() / (e * e)
}
