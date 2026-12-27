package mesh_terrain

import (
	"cmp"
	"fmt"
	"slices"

	"kaijuengine.com/matrix"
	"kaijuengine.com/tinybvh"
)

// Edges are keyed by vertex IDs, not positions. This preserves deliberate
// splits at UV seams without introducing cracks between connected sections.
type refinementEdge [2]uint32

func refinementKey(a, b uint32) refinementEdge {
	return refinementEdge{min(a, b), max(a, b)}
}

// UV islands can duplicate the same edge with opposite index order.
// Evaluate splits in geometric order to keep positions bit-identical
// across these seams, while retaining separate UVs and normal groups.
func (edge refinementEdge) oriented(m *Mesh) (uint32, uint32) {
	a, b := edge[0], edge[1]
	x, y := m.Positions[a], m.Positions[b]
	for axis := range x {
		if x[axis] < y[axis] {
			break
		}
		if x[axis] > y[axis] {
			return b, a
		}
	}
	return a, b
}

func remeshModifier(m *Mesh, op Operation, path modifierPath) error {
	inv := matrix.QuaternionFromEuler(op.Rotation)
	inv.Conjugate()
	density := func(p matrix.Vec3) matrix.Float {
		var d matrix.Float
		if op.Tool == "splineRemesh" {
			r, h := path.sample(p)
			if !op.inReach(p.Y() - h) {
				return 0
			}
			d = r
		} else if !op.Size.IsZero() {
			return op.boxWeight(inv.Rotate(p.Subtract(op.Center)))
		} else {
			d = p.Distance(op.Center)
		}
		return modifierFalloff(d, op)
	}
	refine := op
	if op.Mode == "remesh" || op.Mode == "simplify" {
		if op.Frequency <= 0 {
			return fmt.Errorf("adaptive remesh needs a positive target edge length")
		}
		// A dead band prevents oscillation between refinement and collapse.
		refine.Frequency *= 4.0 / 3.0
	}
	var input Mesh
	var region *refinementRegion
	if op.Tool == "splineRemesh" && op.Radius > 0 {
		region = splineRegion(&op, path)
	} else if op.Tool == "remesh" && !op.Size.IsZero() {
		region = boxRegion(&op, inv)
	}
	var tree *tinybvh.BVH
	if (op.ProjectBack || op.ResampleUVs && len(m.UVs) > 0) && len(m.Indices) > 0 {
		input = m.Clone()
		var err error
		tree, err = tinybvh.New(input.Positions, input.Indices, tinybvh.Options{})
		if err != nil {
			return err
		}
	}
	passes := max(1, op.Iterations)
	for pass := range passes + op.PostIterations {
		post := pass >= passes
		if post && !op.EdgeFlips && op.PostSmooth == 0 {
			break
		}
		if !post && (op.Mode == "remesh" || op.Mode == "simplify") {
			coarsenTriangles(m, op, density)
		}
		if !post && op.Mode != "simplify" {
			if err := refineRegion(m, refine, density, region); err != nil {
				return err
			}
		}
		if op.EdgeFlips && (post || op.PostIterations == 0) {
			flipRemeshEdges(m, &op, density)
		}
		if post && op.PostSmooth > 0 {
			smooth := op
			smooth.Strength = op.PostSmooth
			relaxInterior(m, smooth, density)
		} else if !post && (op.Mode == "smooth" || op.Mode == "remesh") {
			relaxInterior(m, op, density)
		}
		if tree != nil {
			var seam []bool
			if op.ResampleUVs && len(input.UVs) > 0 {
				// A point on an island boundary can have several equally
				// close source UVs. Keep its own edge interpolation there.
				seam = make([]bool, len(m.Positions))
				for edge := range protectedEdges(m, true, op.SharpAngle) {
					seam[edge[0]], seam[edge[1]] = true, true
				}
			}
			for i, p := range m.Positions {
				if density(p) <= 0 || op.Mask != "" && op.maskFactor(m.Weights[op.Mask][i]) <= 0 {
					continue
				}
				if pin, err := nearestPin(&input, tree, p, 0); err == nil {
					if q, ok := pin.Anchor(&input); op.ProjectBack && ok {
						m.Positions[i] = q
					}
					if seam != nil && !seam[i] {
						var uv matrix.Vec2
						for j, id := range pin.Corners {
							uv = uv.Add(input.UVs[id].Scale(pin.Weights[j]))
						}
						m.UVs[i] = uv
					}
				}
			}
		}
	}
	return nil
}

// Collapse a maximal independent set of short interior edges. The next
// pass rechecks their neighborhoods after tangential relaxation.
func coarsenTriangles(m *Mesh, op Operation, density func(matrix.Vec3) matrix.Float) {
	collapseInterior(m, op, density, false)
}

func collapseInterior(m *Mesh, op Operation, density func(matrix.Vec3) matrix.Float, keepNormals bool) {
	type candidate struct {
		edge   refinementEdge
		length matrix.Float
	}
	n := len(m.Positions)
	frozen := make([]bool, n)
	mask := m.Weights[op.Mask]
	for i, p := range m.Positions {
		frozen[i] = density(p) <= 0 || (op.Mask != "" && op.maskFactor(mask[i]) <= 0)
	}
	for edge := range protectedEdges(m, false, op.SharpAngle) {
		frozen[edge[0]], frozen[edge[1]] = true, true
	}
	// Store incident triangle corners in a single flat array.
	ranges := make([]int, n+1)
	for _, id := range m.Indices {
		ranges[id]++
	}
	for i := 1; i <= n; i++ {
		ranges[i] += ranges[i-1]
	}
	corners := make([]uint32, len(m.Indices))
	for i, id := range m.Indices {
		ranges[id]--
		corners[ranges[id]] = uint32(i)
	}
	ring := func(id uint32) []uint32 { return corners[ranges[id]:ranges[id+1]] }
	adjacent := func(c uint32) (uint32, uint32) { i := c - c%3; return m.Indices[i+(c+1)%3], m.Indices[i+(c+2)%3] }
	// A manifold vertex has a closed, consistently wound fan. Check the
	// link before considering it for a collapse, including material seams.
	for i := range m.Positions {
		fan := ring(uint32(i))
		if frozen[i] || len(fan) < 4 || len(fan) > 64 {
			frozen[i] = true
			continue
		}
		for _, c := range fan {
			if len(m.Sections) > 0 && m.Sections[c/3] != m.Sections[fan[0]/3] {
				frozen[i] = true
				break
			}
			neighbor, _ := adjacent(c)
			count := 0
			for _, other := range fan {
				_, prev := adjacent(other)
				if prev == neighbor {
					count++
				}
			}
			if count != 1 {
				frozen[i] = true
				break
			}
		}
	}
	var candidates []candidate
	for i, a := range m.Indices {
		if frozen[a] {
			continue
		}
		b, _ := adjacent(uint32(i))
		if a >= b || frozen[b] {
			continue
		}
		weight := density(matrix.Vec3Lerp(m.Positions[a], m.Positions[b], .5))
		if op.Mask != "" {
			weight *= min(op.maskFactor(mask[a]), op.maskFactor(mask[b]))
			if op.DensityScale > 0 {
				weight /= op.DensityScale * op.DensityScale
			}
		}
		l := m.Positions[a].Distance(m.Positions[b])
		if l < op.Frequency*.8*weight {
			candidates = append(candidates, candidate{refinementEdge{a, b}, l})
		}
	}
	slices.SortStableFunc(candidates, func(a, b candidate) int { return cmp.Compare(a.length, b.length) })
	remap := make([]uint32, n)
	for i := range remap {
		remap[i] = uint32(i)
	}
	count := 0
	for _, item := range candidates {
		a, b := item.edge[0], item.edge[1]
		if frozen[a] || frozen[b] {
			continue
		}
		// The only common neighbors must be the two opposite corners of
		// the removed triangles, or the collapse could join separate sheets.
		shared := 0
		for _, c := range ring(a) {
			x, _ := adjacent(c)
			for _, d := range ring(b) {
				if y, _ := adjacent(d); x == y {
					shared++
				}
			}
		}
		if shared != 2 {
			continue
		}
		mid := matrix.Vec3Lerp(m.Positions[a], m.Positions[b], .5)
		safe := true
		for _, id := range item.edge {
			for _, c := range ring(id) {
				x, y := adjacent(c)
				if x == a || x == b || y == a || y == b {
					continue
				}
				p, q := m.Positions[x], m.Positions[y]
				before := p.Subtract(m.Positions[id]).Cross(q.Subtract(m.Positions[id]))
				after := p.Subtract(mid).Cross(q.Subtract(mid))
				if before.Dot(after) <= 0 {
					safe = false
					break
				}
			}
		}
		if !safe {
			continue
		}
		for _, id := range item.edge {
			frozen[id] = true
			for _, c := range ring(id) {
				x, y := adjacent(c)
				frozen[x], frozen[y] = true, true
			}
		}
		remap[b] = a
		count++
		m.Positions[a] = mid
		if keepNormals && len(m.Normals) > 0 {
			if n := m.Normals[a].Add(m.Normals[b]); !n.IsZero() {
				m.Normals[a] = n.Normal()
			}
		}
		if len(m.UVs) > 0 {
			m.UVs[a] = matrix.Vec2Lerp(m.UVs[a], m.UVs[b], .5)
		}
		if len(m.Colors) > 0 {
			for j := range m.Colors[a] {
				m.Colors[a][j] = matrix.Lerp(m.Colors[a][j], m.Colors[b][j], .5)
			}
		}
		for _, values := range m.Weights {
			values[a] = matrix.Lerp(values[a], values[b], .5)
		}
	}
	if count == 0 {
		return
	}
	indices, sections := m.Indices[:0], m.Sections[:0]
	for i := 0; i < len(m.Indices); i += 3 {
		a, b, c := remap[m.Indices[i]], remap[m.Indices[i+1]], remap[m.Indices[i+2]]
		if a == b || b == c || c == a {
			continue
		}
		indices = append(indices, a, b, c)
		if len(m.Sections) > 0 {
			sections = append(sections, m.Sections[i/3])
		}
	}
	if !keepNormals {
		m.Normals = nil
	}
	*m = compactMesh(m, indices)
	m.Sections = sections
}

// A sphere can graze even a short edge between its endpoints and midpoint.
// Bisect the intersected interval when no regular sample covers the edge.
// On short edges with an existing sample, retain regular subdivision.
func localEdgeFraction(a, b matrix.Vec3, op *Operation) matrix.Float {
	edge := b.Subtract(a)
	l2, r2 := edge.LengthSquared(), op.Radius*op.Radius
	if l2 == 0 || matrix.Vec3Lerp(a, b, .5).SquareDistance(op.Center) < r2 ||
		l2 <= 4*r2 && min(a.SquareDistance(op.Center), b.SquareDistance(op.Center)) < r2 {
		return .5
	}
	t := op.Center.Subtract(a).Dot(edge) / l2
	d2 := a.Add(edge.Scale(t)).SquareDistance(op.Center)
	if d2 >= r2 {
		return .5
	}
	half := matrix.Sqrt((r2 - d2) / l2)
	lo, hi := max(0, t-half), min(1, t+half)
	if hi <= lo {
		return .5
	}
	return (lo + hi) * .5
}

type faceSeed struct {
	start   int
	weights matrix.Vec3
}

// Project onto the actual triangle plane, including vertical and downward
// faces. Inserting an interior point preserves all three boundary edges.
func interiorSeed(m *Mesh, tri []uint32, op *Operation) (matrix.Vec3, bool) {
	a, b, c := m.Positions[tri[0]], m.Positions[tri[1]], m.Positions[tri[2]]
	ab, ac := b.Subtract(a), c.Subtract(a)
	n := ab.Cross(ac)
	area := n.LengthSquared()
	if area == 0 {
		return matrix.Vec3{}, false
	}
	p := op.Center.Subtract(a)
	u, v := p.Cross(ac).Dot(n)/area, ab.Cross(p).Dot(n)/area
	w := 1 - u - v
	if min(u, v, w) <= matrix.FloatEpsilon {
		return matrix.Vec3{}, false
	}
	return matrix.Vec3{w, u, v}, true
}

func allowInteriorSeed(m *Mesh, tri []uint32, op *Operation, w matrix.Vec3, density func(matrix.Vec3) matrix.Float) bool {
	a, b, c := m.Positions[tri[0]], m.Positions[tri[1]], m.Positions[tri[2]]
	ab, ac := b.Subtract(a), c.Subtract(a)
	if ab.Cross(ac).LengthSquared() == 0 {
		return false
	}
	p := a.Add(ab.Scale(w[1])).Add(ac.Scale(w[2]))
	weight := matrix.Float(1)
	if density != nil {
		weight = density(p)
	}
	if op.Mask != "" {
		mask := m.Weights[op.Mask]
		weight *= op.maskFactor(w[0]*mask[tri[0]] + w[1]*mask[tri[1]] + w[2]*mask[tri[2]])
	}
	length := max(ab.LengthSquared(), ac.LengthSquared(), b.SquareDistance(c))
	return weight > 0 && (op.Frequency <= 0 || matrix.Sqrt(length)*weight > op.Frequency)
}

func interpolateFace(m *Mesh, a, b, c uint32, w matrix.Vec3) uint32 {
	id := uint32(len(m.Positions))
	p := m.Positions[a]
	m.Positions = append(m.Positions, p.Add(m.Positions[b].Subtract(p).Scale(w[1])).Add(m.Positions[c].Subtract(p).Scale(w[2])))
	if len(m.UVs) > 0 {
		m.UVs = append(m.UVs, m.UVs[a].Scale(w[0]).Add(m.UVs[b].Scale(w[1])).Add(m.UVs[c].Scale(w[2])))
	}
	if len(m.NormalGroups) > 0 {
		group := m.NormalGroups[a]
		if m.NormalGroups[b] != group || m.NormalGroups[c] != group {
			group = 0
		}
		m.NormalGroups = append(m.NormalGroups, group)
	}
	if len(m.Colors) > 0 {
		var color matrix.Color
		for k := range color {
			color[k] = float32(w[0])*m.Colors[a][k] + float32(w[1])*m.Colors[b][k] + float32(w[2])*m.Colors[c][k]
		}
		m.Colors = append(m.Colors, color)
	}
	for channel, values := range m.Weights {
		m.Weights[channel] = append(values, w[0]*values[a]+w[1]*values[b]+w[2]*values[c])
	}
	return id
}

// A single split decision is shared by both incident triangles. Each face
// then uses one of four templates depending on its number of split edges.
func refineRegion(m *Mesh, op Operation, density func(matrix.Vec3) matrix.Float, region *refinementRegion) error {
	splits := make(map[refinementEdge]uint32)
	local := op.Tool == "remesh" && op.Size.IsZero() && op.Radius > 0 && density != nil
	var fixed map[refinementEdge]bool
	if op.Boundary == "fixed" {
		fixed = protectedEdges(m, true, 0)
	}
	fractions := make(map[refinementEdge]matrix.Float)
	var seeds []faceSeed
	mask := m.Weights[op.Mask]
	total := len(m.Indices) / 3
faces:
	for i := 0; i < len(m.Indices); i += 3 {
		tri := m.Indices[i : i+3]
		if region != nil && region.overlaps != nil && !region.overlaps(m.Positions[tri[0]], m.Positions[tri[1]], m.Positions[tri[2]]) {
			continue
		}
		if local {
			// Sparse brushes miss most triangles. Reject them before any
			// edge lookups, projections or mask sampling.
			a, b, c := m.Positions[tri[0]], m.Positions[tri[1]], m.Positions[tri[2]]
			for axis, x := range op.Center {
				if x+op.Radius < min(a[axis], b[axis], c[axis]) || x-op.Radius > max(a[axis], b[axis], c[axis]) {
					continue faces
				}
			}
		}
		before := total
		for j, a := range tri {
			b := tri[(j+1)%3]
			edge := refinementKey(a, b)
			if fixed[edge] {
				continue
			}
			if _, ok := splits[edge]; ok {
				total++
				continue
			}
			first, last := edge[0], edge[1]
			if local || region != nil {
				first, last = edge.oriented(m)
			}
			x, y := m.Positions[first], m.Positions[last]
			if x == y {
				continue
			}
			weight := matrix.Float(1)
			t := matrix.Float(.5)
			if local {
				t = localEdgeFraction(x, y, &op)
			}
			if density != nil {
				p := matrix.Vec3Lerp(x, y, t)
				if p == x || p == y {
					continue
				}
				weight = density(p)
			}
			if region != nil && region.edge != nil && (density == nil || weight <= 0) {
				var ok bool
				t, ok = region.edge(x, y)
				if !ok || t <= 0 || t >= 1 {
					continue
				}
				p := matrix.Vec3Lerp(x, y, t)
				if p == x || p == y {
					continue
				}
				if density != nil {
					weight = density(p)
				}
			}
			if op.Mask != "" {
				weight *= op.maskFactor(matrix.Lerp(mask[first], mask[last], t))
			}
			if weight <= 0 || (op.Frequency > 0 && x.Distance(y)*weight <= op.Frequency) {
				continue
			}
			if len(m.Positions)+len(splits)+len(seeds) >= MaxVertices {
				return fmt.Errorf("remesh would exceed %d vertices", MaxVertices)
			}
			splits[edge] = uint32(len(m.Positions) + len(splits))
			if t != .5 {
				fractions[edge] = t
			}
			total++
		}
		if total == before && (local || region != nil && region.face != nil) {
			var w matrix.Vec3
			var ok bool
			if local {
				w, ok = interiorSeed(m, tri, &op)
			} else {
				w, ok = region.face(m.Positions[tri[0]], m.Positions[tri[1]], m.Positions[tri[2]])
			}
			if ok && allowInteriorSeed(m, tri, &op, w, density) {
				if len(m.Positions)+len(splits)+len(seeds) >= MaxVertices {
					return fmt.Errorf("remesh would exceed %d vertices", MaxVertices)
				}
				seeds = append(seeds, faceSeed{i, w})
				total += 2
			}
		}
	}
	if total > MaxTriangles {
		return fmt.Errorf("remesh would exceed %d triangles", MaxTriangles)
	}
	if len(splits) == 0 && len(seeds) == 0 {
		return nil
	}
	// Recreate the traversal order independently of Go's map iteration.
	ordered := make([]refinementEdge, len(splits))
	for key, id := range splits {
		ordered[int(id)-len(m.Positions)] = key
	}
	for _, key := range ordered {
		t := fractions[key]
		if t == 0 {
			t = .5
		}
		a, b := key[0], key[1]
		if local || region != nil {
			a, b = key.oriented(m)
		}
		interpolateEdge(m, a, b, t)
	}
	indices := make([]uint32, 0, total*3)
	var sections []int
	if len(m.Sections) > 0 {
		sections = make([]int, 0, total)
	}
	for i := 0; i < len(m.Indices); i += 3 {
		a, b, c := m.Indices[i], m.Indices[i+1], m.Indices[i+2]
		x, y, z := splits[refinementKey(a, b)], splits[refinementKey(b, c)], splits[refinementKey(c, a)]
		start := len(indices)
		switch {
		case len(seeds) > 0 && seeds[0].start == i:
			id := interpolateFace(m, a, b, c, seeds[0].weights)
			seeds = seeds[1:]
			indices = append(indices, a, b, id, b, c, id, c, a, id)
		case x == 0 && y == 0 && z == 0:
			indices = append(indices, a, b, c)
		case x != 0 && y != 0 && z != 0:
			indices = append(indices, a, x, z, x, b, y, z, y, c, x, y, z)
		default:
			// Rotate so AB is split and CA remains whole.
			for x == 0 || z != 0 {
				a, b, c = b, c, a
				x, y, z = y, z, x
			}
			if y == 0 {
				indices = append(indices, a, x, c, x, b, c)
			} else {
				indices = append(indices, x, b, y)
				if m.Positions[a].SquareDistance(m.Positions[y]) < m.Positions[c].SquareDistance(m.Positions[x]) {
					indices = append(indices, a, x, y, a, y, c)
				} else {
					indices = append(indices, a, x, c, x, y, c)
				}
			}
		}
		if len(m.Sections) > 0 {
			for range (len(indices) - start) / 3 {
				sections = append(sections, m.Sections[i/3])
			}
		}
	}
	m.Indices, m.Sections, m.Normals = indices, sections, nil
	return nil
}

func interpolateEdge(m *Mesh, a, b uint32, t matrix.Float) uint32 {
	id := uint32(len(m.Positions))
	m.Positions = append(m.Positions, matrix.Vec3Lerp(m.Positions[a], m.Positions[b], t))
	if len(m.NormalGroups) > 0 {
		group := m.NormalGroups[a]
		if group != m.NormalGroups[b] {
			group = 0
		}
		m.NormalGroups = append(m.NormalGroups, group)
	}
	if len(m.UVs) > 0 {
		m.UVs = append(m.UVs, matrix.Vec2Lerp(m.UVs[a], m.UVs[b], t))
	}
	if len(m.Colors) > 0 {
		color := m.Colors[a]
		for i := range color {
			color[i] = matrix.Lerp(color[i], m.Colors[b][i], float32(t))
		}
		m.Colors = append(m.Colors, color)
	}
	for name, values := range m.Weights {
		m.Weights[name] = append(values, matrix.Lerp(values[a], values[b], t))
	}
	return id
}

// Classify by indexed adjacency, retaining separate UV or normal islands.
func protectedEdges(m *Mesh, borders bool, sharpAngle matrix.Float) map[refinementEdge]bool {
	if !borders && sharpAngle <= 0 && len(m.Sections) == 0 {
		return nil
	}
	type incident struct {
		normal  matrix.Vec3
		section int
	}
	faces := make(map[refinementEdge]incident)
	out := make(map[refinementEdge]bool)
	threshold := matrix.Cos(matrix.Deg2Rad(sharpAngle))
	for i := 0; i < len(m.Indices); i += 3 {
		tri := m.Indices[i : i+3]
		current := incident{}
		if len(m.Sections) > 0 {
			current.section = m.Sections[i/3]
		}
		if sharpAngle > 0 {
			a, b, c := m.Positions[tri[0]], m.Positions[tri[1]], m.Positions[tri[2]]
			current.normal = b.Subtract(a).Cross(c.Subtract(a)).Normal()
		}
		for j, a := range tri {
			edge := refinementKey(a, tri[(j+1)%3])
			if other, ok := faces[edge]; ok {
				if other.section != current.section || sharpAngle > 0 && other.normal.Dot(current.normal) < threshold {
					out[edge] = true
				}
				delete(faces, edge)
			} else {
				faces[edge] = current
			}
		}
	}
	if borders {
		for edge := range faces {
			out[edge] = true
		}
	}
	return out
}

// Tangential relaxation preserves local height detail. The averaging modes
// optionally allow open borders to move, while section borders stay fixed.
func relaxInterior(m *Mesh, op Operation, density func(matrix.Vec3) matrix.Float) {
	m.RecalculateNormals()
	type ring struct {
		sum    matrix.Vec3
		count  matrix.Float
		locked bool
	}
	rings := make([]ring, len(m.Positions))
	borders := protectedEdges(m, op.Boundary != "free", op.SharpAngle)
	for i := 0; i < len(m.Indices); i += 3 {
		for j := range 3 {
			a, b := m.Indices[i+j], m.Indices[i+(j+1)%3]
			w := matrix.Float(1)
			if op.Smoothing == "inverseLength" {
				w = 1 / max(matrix.FloatEpsilon, m.Positions[a].Distance(m.Positions[b]))
			}
			rings[a].sum.AddAssign(m.Positions[b].Scale(w))
			rings[a].count += w
			rings[b].sum.AddAssign(m.Positions[a].Scale(w))
			rings[b].count += w
		}
	}
	for key := range borders {
		rings[key[0]].locked = true
		rings[key[1]].locked = true
	}
	for i, r := range rings {
		if r.locked || r.count <= 0 {
			continue
		}
		p, n := m.Positions[i], m.Normals[i]
		weight := density(p) * matrix.Clamp(op.Strength, 0, 1)
		if op.Mask != "" {
			weight *= op.maskFactor(m.Weights[op.Mask][i])
		}
		delta := r.sum.Shrink(r.count).Subtract(p)
		if op.Smoothing == "" || op.Smoothing == "tangent" {
			delta = delta.Subtract(n.Scale(n.Dot(delta)))
		}
		target := p.Add(delta.Scale(min(weight, 1)))
		if density(target) > 0 {
			m.Positions[i] = target
		}
	}
	m.Normals = nil
}
