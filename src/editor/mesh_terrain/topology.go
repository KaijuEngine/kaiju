package mesh_terrain

import (
	"cmp"
	"fmt"
	"maps"
	"slices"

	"kaijuengine.com/matrix"
)

const MaxSections = 4096

// Sections returns standalone publishable meshes in ascending section order.
// The editable document keeps shared vertices. Duplicate border vertices
// only here, copying normals from the complete evaluated surface.
func Sections(m *Mesh) []Mesh {
	if len(m.Indices) == 0 {
		return nil
	}
	if len(m.Sections) == 0 {
		return []Mesh{m.Clone()}
	}
	faces := make(map[int][]uint32)
	for i, id := range m.Sections {
		faces[id] = append(faces[id], m.Indices[3*i:3*i+3]...)
	}
	out := make([]Mesh, 0, len(faces))
	for _, id := range slices.Sorted(maps.Keys(faces)) {
		part := compactMesh(m, faces[id])
		part.Sections = make([]int, len(part.Indices)/3)
		for i := range part.Sections {
			part.Sections[i] = id
		}
		out = append(out, part)
	}
	return out
}

// compactMesh consumes indices, reindexing just the referenced vertices.
func compactMesh(src *Mesh, indices []uint32) Mesh {
	m := Mesh{Pivot: src.Pivot, Indices: indices}
	if len(src.Weights) > 0 {
		m.Weights = make(map[string][]matrix.Float, len(src.Weights))
	}
	remap := make(map[uint32]uint32)
	for i, v := range indices {
		id, ok := remap[v]
		if !ok {
			id = uint32(len(m.Positions))
			remap[v] = id
			m.Positions = append(m.Positions, src.Positions[v])
			if len(src.Normals) > 0 {
				m.Normals = append(m.Normals, src.Normals[v])
			}
			if len(src.NormalGroups) > 0 {
				m.NormalGroups = append(m.NormalGroups, src.NormalGroups[v])
			}
			if len(src.UVs) > 0 {
				m.UVs = append(m.UVs, src.UVs[v])
			}
			if len(src.Colors) > 0 {
				m.Colors = append(m.Colors, src.Colors[v])
			}
			for name, values := range src.Weights {
				m.Weights[name] = append(m.Weights[name], values[v])
			}
		}
		indices[i] = id
	}
	return m
}

func partitionMesh(m *Mesh, op Operation) error {
	if len(m.Indices) == 0 {
		return fmt.Errorf("no terrain to partition")
	}
	if len(m.Sections) == 0 {
		m.Sections = make([]int, len(m.Indices)/3)
	}
	centroid := func(i int) matrix.Vec3 {
		a, b, c := m.Indices[3*i], m.Indices[3*i+1], m.Indices[3*i+2]
		return m.Positions[a].Add(m.Positions[b]).Add(m.Positions[c]).Shrink(3)
	}
	if op.Tool == "split" {
		id := op.Section
		if id == 0 {
			id = nextSection(m)
		}
		if id < 0 || id > MaxTriangles {
			return fmt.Errorf("invalid section ID %d", id)
		}
		if op.Mode == "triangle" || op.Mode == "section" || op.Mode == "component" {
			face := op.Brush.HitFace - 1
			if op.Brush.HitFace == 0 {
				nearest := matrix.Inf(1)
				for i := range m.Sections {
					if d := centroid(i).SquareDistance(op.Center); d < nearest {
						face, nearest = i, d
					}
				}
			}
			if face < 0 || face >= len(m.Sections) {
				return fmt.Errorf("pick a valid face to split")
			}
			if op.Mode == "triangle" {
				m.Sections[face] = id
				return nil
			}
			from := m.Sections[face]
			var island []bool
			if op.Mode == "component" {
				island = make([]bool, len(m.Positions))
				paintIsland(m, m.Indices[3*face], island)
			}
			for i, section := range m.Sections {
				if island == nil && section == from || island != nil && island[m.Indices[3*i]] {
					m.Sections[i] = id
				}
			}
			return nil
		}
		normal := op.Normal
		if normal == (matrix.Vec3{}) {
			normal = matrix.Vec3Right()
		}
		for i := range m.Sections {
			d := centroid(i).Subtract(op.Center)
			in := d.Dot(normal) >= 0
			if op.Radius > 0 {
				in = d.LengthSquared() <= op.Radius*op.Radius
			}
			if in != (op.Mode == "invert") {
				m.Sections[i] = id
			}
		}
		return nil
	}
	nx, ny, nz := op.SectionsX, op.SectionsY, op.SectionsZ
	if nx == 0 && ny == 0 && nz == 0 && op.Tool == "resection" && op.MaxTriangles == 0 {
		nx = op.Segments
		if nx == 0 {
			nx = 2
		}
		nz = nx
	}
	if nx < 0 || ny < 0 || nz < 0 || max(nx, 1) > MaxSections/max(nz, 1)/max(ny, 1) {
		return fmt.Errorf("section grid %d x %d x %d must use at most %d cells", nx, ny, nz, MaxSections)
	}
	nx, ny, nz = max(nx, 1), max(ny, 1), max(nz, 1)
	if op.MaxTriangles < 0 || op.MaxTriangles > MaxTriangles {
		return fmt.Errorf("invalid per-section triangle limit %d", op.MaxTriangles)
	}
	lo, hi := m.Positions[0], m.Positions[0]
	for _, p := range m.Positions[1:] {
		lo, hi = matrix.Vec3Min(lo, p), matrix.Vec3Max(hi, p)
	}
	if op.Tool == "convert" && op.CutGrid && nx*ny*nz > 1 {
		if err := cutSectionGrid(m, lo, hi, [3]int{nx, ny, nz}); err != nil {
			return err
		}
		if op.MaxTriangles > 0 && op.MaxTriangles < len(m.Sections) {
			return subdivideSections(m.Sections, nx*ny*nz, op.MaxTriangles, centroid)
		}
		return nil
	}
	cell := func(val matrix.Float, axis, n int) int {
		if hi[axis] == lo[axis] {
			return 0
		}
		return max(0, min(n-1, int((val-lo[axis])/(hi[axis]-lo[axis])*matrix.Float(n))))
	}
	for i := range m.Sections {
		p := centroid(i)
		m.Sections[i] = cell(p[0], 0, nx) + nx*(cell(p[2], 2, nz)+nz*cell(p[1], 1, ny))
	}
	if op.MaxTriangles > 0 && op.MaxTriangles < len(m.Sections) {
		return subdivideSections(m.Sections, nx*ny*nz, op.MaxTriangles, centroid)
	}
	return nil
}

// Cut oversized cells along their longest centroid axis, including Y for
// cliffs and overhangs. Split by rank rather than position so even stacked
// triangles with identical centroids meet the face budget.
func subdivideSections(sections []int, cells, limit int, centroid func(int) matrix.Vec3) error {
	groups := make([][]int, cells)
	for i, id := range sections {
		groups[id] = append(groups[id], i)
	}
	count := cells
	for _, faces := range groups {
		if len(faces) > 0 {
			count += (len(faces) - 1) / limit
		}
	}
	if count > MaxSections {
		return fmt.Errorf("triangle budget requires %d cells, limit is %d", count, MaxSections)
	}
	next := cells
	var divide func([]int, int)
	divide = func(faces []int, id int) {
		if len(faces) <= limit {
			for _, i := range faces {
				sections[i] = id
			}
			return
		}
		lo := centroid(faces[0])
		hi := lo
		for _, i := range faces[1:] {
			p := centroid(i)
			lo, hi = matrix.Vec3Min(lo, p), matrix.Vec3Max(hi, p)
		}
		extent := hi.Subtract(lo)
		axis := 0
		for i := 1; i < 3; i++ {
			if extent[i] > extent[axis] {
				axis = i
			}
		}
		slices.SortFunc(faces, func(i, j int) int {
			if d := cmp.Compare(centroid(i)[axis], centroid(j)[axis]); d != 0 {
				return d
			}
			return cmp.Compare(i, j)
		})
		// Each half receives an integral number of budget-sized leaves.
		leaves := (len(faces) + limit - 1) / limit
		cut := len(faces)/leaves*(leaves/2) + min(len(faces)%leaves, leaves/2)
		divide(faces[:cut], id)
		other := next
		next++
		divide(faces[cut:], other)
	}
	for id, faces := range groups {
		divide(faces, id)
	}
	return nil
}

type borderEdge struct {
	a, b, c uint32
	face    int
}

// Retain face winding and the opposite point for the extrusion frame.
// Visit output in original index order, independent of map iteration order.
func borderEdges(m *Mesh) []borderEdge {
	counts := make(map[refinementEdge]uint32)
	for i := 0; i < len(m.Indices); i += 3 {
		t := m.Indices[i : i+3]
		for j, a := range t {
			counts[refinementKey(a, t[(j+1)%3])]++
		}
	}
	var edges []borderEdge
	for i := 0; i < len(m.Indices); i += 3 {
		t := m.Indices[i : i+3]
		for j, a := range t {
			b := t[(j+1)%3]
			if counts[refinementKey(a, b)] == 1 {
				edges = append(edges, borderEdge{a, b, t[(j+2)%3], i / 3})
			}
		}
	}
	return edges
}

func expandMesh(m *Mesh, op Operation) error {
	if len(m.Indices) == 0 {
		return fmt.Errorf("no terrain to expand")
	}
	delta := op.Delta
	if delta == (matrix.Vec3{}) {
		delta = matrix.Vec3Right()
	}
	id := nextSection(m)
	if op.Mode == "mirror" {
		if op.MirrorCorners {
			op.MirrorCorners = false
			for _, axis := range []int{0, 2} {
				op.Delta = matrix.Vec3{}
				op.Delta[axis] = 1
				if delta[axis] < 0 {
					op.Delta[axis] = -1
				}
				if err := expandMesh(m, op); err != nil {
					return err
				}
			}
			return nil
		}
		normal := delta.Normal()
		plane := m.Positions[0].Dot(normal)
		for _, p := range m.Positions {
			plane = max(plane, p.Dot(normal))
		}
		part := m.Clone()
		for i, p := range part.Positions {
			part.Positions[i] = p.Add(normal.Scale(2 * (plane - p.Dot(normal))))
		}
		for i := 0; i < len(part.Indices); i += 3 {
			part.Indices[i], part.Indices[i+1] = part.Indices[i+1], part.Indices[i]
		}
		if err := appendPart(m, &part, id); err != nil {
			return err
		}
		return weldBoundary(m, op.Value)
	}
	edges := borderEdges(m)
	local := op.Mode == "local" || op.Mode == "localSpan"
	var selection map[refinementEdge]bool
	if op.Mode == "localSpan" {
		var err error
		selection, err = selectLocalSpan(m, op)
		if err != nil {
			return err
		}
	}
	if op.Mode == "span" {
		loops, err := nearestBorders(m, edges, op.Center, 1)
		if err != nil {
			return err
		}
		span, err := borderSpan(m, loops[0], op.Value)
		if err != nil {
			return err
		}
		selection = make(map[refinementEdge]bool, len(span)-1)
		for i := 1; i < len(span); i++ {
			selection[refinementKey(span[i-1], span[i])] = true
		}
	}
	edges = slices.DeleteFunc(edges, func(e borderEdge) bool {
		a, b, c := m.Positions[e.a], m.Positions[e.b], m.Positions[e.c]
		axis := b.Subtract(a)
		if op.Radius > 0 && a.Add(b).Scale(.5).Distance(op.Center) > op.Radius {
			return true
		}
		if local {
			return selection != nil && !selection[refinementKey(e.a, e.b)]
		}
		if selection != nil {
			return !selection[refinementKey(e.a, e.b)] || axis.Cross(delta).LengthSquared() == 0
		}
		outward := axis.Cross(axis.Cross(c.Subtract(a)))
		return outward.Dot(delta) <= 0
	})
	if len(edges) == 0 {
		return fmt.Errorf("no open edges face the expansion direction")
	}
	steps := max(1, op.Iterations)
	if steps > (MaxTriangles-len(m.Indices)/3)/(2*len(edges)) {
		return fmt.Errorf("expansion exceeds triangle limit")
	}
	if len(m.Sections) == 0 {
		m.Sections = make([]int, len(m.Indices)/3)
	}
	m.Normals = nil
	step := delta.Shrink(matrix.Float(steps))
	if op.StepSize > 0 {
		step = delta.Normal().Scale(op.StepSize)
	}
	var frames map[uint32]matrix.Vec3
	if local {
		var err error
		frames, err = extrusionFrames(m, edges, op, step.Length())
		if err != nil {
			return err
		}
	}
	// Extrapolate the adjacent triangle's UV gradient across the new strip.
	// A vertical wall uses the outward direction in the original face.
	uvStep := make(map[uint32]matrix.Vec2)
	if len(m.UVs) > 0 {
		for _, e := range edges {
			ab := m.Positions[e.b].Subtract(m.Positions[e.a])
			ac := m.Positions[e.c].Subtract(m.Positions[e.a])
			l2 := ab.LengthSquared()
			if l2 == 0 {
				continue
			}
			t := ab.Dot(ac) / l2
			in := ac.Subtract(ab.Scale(t))
			if in.LengthSquared() == 0 {
				continue
			}
			for _, vertex := range [2]uint32{e.a, e.b} {
				if _, exists := uvStep[vertex]; exists {
					continue
				}
				move := step
				if local {
					move = frames[vertex]
				}
				u, v := ab.Dot(move)/l2, in.Dot(move)/in.LengthSquared()
				if u == 0 && v == 0 {
					v = -move.Length() / in.Length()
				}
				uvStep[vertex] = m.UVs[e.b].Subtract(m.UVs[e.a]).Scale(u - v*t).Add(m.UVs[e.c].Subtract(m.UVs[e.a]).Scale(v))
			}
		}
	}
	for range steps {
		layer := make(map[uint32]uint32)
		for i, e := range edges {
			for _, v := range []uint32{e.a, e.b} {
				if _, ok := layer[v]; ok {
					continue
				}
				if len(m.Positions) >= MaxVertices {
					return fmt.Errorf("expansion exceeds vertex limit")
				}
				layer[v] = interpolateEdge(m, v, v, 0)
				move := step
				if local {
					move = frames[v]
					frames[layer[v]] = move
					delete(frames, v)
				}
				m.Positions[layer[v]].AddAssign(move)
				if len(m.UVs) > 0 {
					m.UVs[layer[v]] = m.UVs[layer[v]].Add(uvStep[v])
					uvStep[layer[v]] = uvStep[v]
					delete(uvStep, v)
				}
			}
			a, b := layer[e.a], layer[e.b]
			m.Indices = append(m.Indices, e.b, e.a, a, e.b, a, b)
			m.Sections = append(m.Sections, id, id)
			edges[i].a, edges[i].b = a, b
		}
	}
	return nil
}

// Only weld open borders. Interior vertices on very close, folded surfaces
// must remain separate. Resolve ties by original vertex ID.
func weldBoundary(m *Mesh, tolerance matrix.Float) error {
	return weldBorders(m, tolerance, -1, -1)
}

func weldBorders(m *Mesh, tolerance matrix.Float, from, to int) error {
	return weldSelectedBorders(m, tolerance, from, to, nil)
}

func weldSelectedBorders(m *Mesh, tolerance matrix.Float, from, to int, selected map[int]bool) error {
	if tolerance == 0 {
		tolerance = matrix.Tiny
	}
	if tolerance < 0 {
		return fmt.Errorf("stitch tolerance must be positive")
	}
	const (
		movable = 1
		fixed   = 2
	)
	boundary := make([]uint8, len(m.Positions))
	type cell [3]int64
	keyFor := func(p matrix.Vec3) cell {
		key := cell{}
		for axis, x := range p {
			key[axis] = int64(matrix.Floor(x / tolerance))
		}
		return key
	}
	bins := make(map[cell][]uint32)
	pair := from >= 0
	if selected != nil {
		// Keep shared vertices of untouched sections fixed, including their
		// UV island and weight data. Never move an unselected face.
		for face, section := range m.Sections {
			if !selected[section] {
				for _, v := range m.Indices[face*3 : face*3+3] {
					boundary[v] |= fixed
				}
			}
		}
	}
	for _, e := range borderEdges(m) {
		if selected != nil && !selected[m.Sections[e.face]] {
			continue
		}
		if !pair || m.Sections[e.face] == from {
			boundary[e.a] |= movable
			boundary[e.b] |= movable
		} else if m.Sections[e.face] == to {
			// Seed only the target section. Existing target vertices win
			// even if the source section was authored first.
			for _, id := range []uint32{e.a, e.b} {
				if boundary[id]&fixed != 0 {
					continue
				}
				boundary[id] |= fixed
				key := keyFor(m.Positions[id])
				bins[key] = append(bins[key], id)
			}
		}
	}
	remap := make([]uint32, len(m.Positions))
	changed := false
	for i, p := range m.Positions {
		v := uint32(i)
		remap[i] = v
		if boundary[i] != movable {
			continue
		}
		key := keyFor(p)
		best := tolerance * tolerance
		for x := -1; x <= 1; x++ {
			for y := -1; y <= 1; y++ {
				for z := -1; z <= 1; z++ {
					k := cell{key[0] + int64(x), key[1] + int64(y), key[2] + int64(z)}
					for _, candidate := range bins[k] {
						d := p.SquareDistance(m.Positions[candidate])
						if d < best || (d == best && (candidate < remap[i] || remap[i] == v)) {
							best, remap[i] = d, candidate
						}
					}
				}
			}
		}
		if remap[i] == v && !pair {
			bins[key] = append(bins[key], v)
		} else if remap[i] != v {
			changed = true
		}
	}
	if !changed {
		return nil
	}
	indices := m.Indices[:0]
	sections := m.Sections[:0]
	for i := 0; i < len(m.Indices); i += 3 {
		a, b, c := remap[m.Indices[i]], remap[m.Indices[i+1]], remap[m.Indices[i+2]]
		if a == b || b == c || a == c {
			continue
		}
		indices = append(indices, a, b, c)
		if len(m.Sections) > 0 {
			sections = append(sections, m.Sections[i/3])
		}
	}
	if len(indices) == 0 {
		return fmt.Errorf("stitch tolerance would collapse the entire mesh")
	}
	*m = compactMesh(m, indices)
	m.Sections = sections
	return nil
}

// Walk opposite the border winding to maintain oriented adjacency. Remove
// each visited loop so a bridge can target the next nearest boundary.
func nearestBorders(m *Mesh, edges []borderEdge, center matrix.Vec3, count int) ([][]uint32, error) {
	prev := make(map[uint32]uint32)
	for _, e := range edges {
		if _, ok := prev[e.b]; ok {
			return nil, fmt.Errorf("cannot stitch a branching border")
		}
		prev[e.b] = e.a
	}
	loops := make([][]uint32, count)
	for i := range loops {
		start, best := uint32(0), matrix.Inf(1)
		for v, u := range prev {
			p := m.Positions[v]
			tangent := m.Positions[u].Subtract(p)
			if d2 := tangent.LengthSquared(); d2 > 0 {
				t := matrix.Clamp(center.Subtract(p).Dot(tangent)/d2, 0, 1)
				p = p.Add(tangent.Scale(t))
			}
			d := p.SquareDistance(center)
			if d < best || (d == best && v < start) {
				start, best = v, d
			}
		}
		for v := start; ; {
			u, ok := prev[v]
			if !ok {
				return nil, fmt.Errorf("stitch requires %d simple closed borders", count)
			}
			loops[i] = append(loops[i], v)
			delete(prev, v)
			if u == start {
				break
			}
			v = u
		}
		if len(loops[i]) < 3 {
			return nil, fmt.Errorf("degenerate border")
		}
	}
	return loops, nil
}

// nearestBorders starts each loop at the edge under the cursor. Grow the
// span at both ends until a corner turns beyond the initial tangent cone.
func borderSpan(m *Mesh, loop []uint32, degrees matrix.Float) ([]uint32, error) {
	if degrees == 0 {
		degrees = 30
	}
	if degrees < 0 || degrees >= 90 {
		return nil, fmt.Errorf("border angle must be between 0 and 90 degrees")
	}
	n := len(loop)
	direction := func(i int) matrix.Vec3 {
		return m.Positions[loop[(i+1)%n]].Subtract(m.Positions[loop[i%n]])
	}
	axis := direction(0)
	if axis.LengthSquared() == 0 {
		return nil, fmt.Errorf("selected a collapsed border edge")
	}
	axis = axis.Normal()
	cosine := matrix.Cos(matrix.Deg2Rad(degrees))
	aligned := func(i int) bool {
		d := direction(i)
		return d.Dot(axis) > cosine*d.Length()
	}
	start, end := n, n+1
	for end-start < n && aligned(start-1) {
		start--
	}
	for end-start < n && aligned(end) {
		end++
	}
	span := make([]uint32, end-start+1)
	for i := range span {
		span[i] = loop[(start+i)%n]
	}
	return span, nil
}

func borderNormal(m *Mesh, loop []uint32) matrix.Vec3 {
	var normal matrix.Vec3
	origin := m.Positions[loop[0]]
	for j, v := range loop {
		u := loop[(j+1)%len(loop)]
		normal.AddAssign(m.Positions[v].Subtract(origin).Cross(m.Positions[u].Subtract(origin)))
	}
	return normal
}

// Bridge two oppositely wound loops by normalized arc length. A coarse
// ring can meet a denser one without splitting or duplicating border vertices.
func bridgeBoundaries(m *Mesh, op Operation) error {
	loops, err := nearestBorders(m, borderEdges(m), op.Center, 2)
	if err != nil {
		return err
	}
	a, b := loops[0], loops[1]
	if op.Mode == "span" {
		a, err = borderSpan(m, a, op.Value)
		if err != nil {
			return err
		}
		b, err = borderSpan(m, b, op.Value)
		if err != nil {
			return err
		}
		slices.Reverse(b)
		if m.Positions[a[0]].Subtract(m.Positions[a[len(a)-1]]).Dot(m.Positions[b[0]].Subtract(m.Positions[b[len(b)-1]])) <= 0 {
			return fmt.Errorf("pick a point between two facing border spans")
		}
	} else {
		if borderNormal(m, a).Dot(borderNormal(m, b)) >= 0 {
			return fmt.Errorf("bridge requires oppositely wound borders")
		}
		nearest := 0
		for i, v := range b {
			start := m.Positions[a[0]]
			if start.SquareDistance(m.Positions[v]) < start.SquareDistance(m.Positions[b[nearest]]) {
				nearest = i
			}
		}
		b = append(b[nearest:len(b):len(b)], b[:nearest]...)
		slices.Reverse(b[1:])
		a, b = append(a, a[0]), append(b, b[0])
	}
	if len(m.Indices)/3+len(a)+len(b)-2 > MaxTriangles {
		return fmt.Errorf("bridge exceeds triangle limit")
	}
	lengths := func(loop []uint32) []matrix.Float {
		t := make([]matrix.Float, len(loop))
		for i, v := range loop[1:] {
			t[i+1] = t[i] + m.Positions[v].Distance(m.Positions[loop[i]])
		}
		for i := range t {
			t[i] /= t[len(loop)-1]
		}
		return t
	}
	u, v := lengths(a), lengths(b)
	indices := make([]uint32, 0, 3*(len(a)+len(b)))
	for i, j := 0, 0; i+1 < len(a) || j+1 < len(b); {
		p, q := a[i], b[j]
		if j+1 == len(b) || (i+1 < len(a) && u[i+1] <= v[j+1]) {
			i++
			indices = append(indices, p, a[i], q)
		} else {
			j++
			indices = append(indices, p, b[j], q)
		}
	}
	for i := 0; i < len(indices); i += 3 {
		p, q, r := m.Positions[indices[i]], m.Positions[indices[i+1]], m.Positions[indices[i+2]]
		if q.Subtract(p).Cross(r.Subtract(p)).LengthSquared() == 0 {
			return fmt.Errorf("bridge would create a degenerate triangle, try welding first")
		}
	}
	appendFaces(m, indices)
	return nil
}

// Fill the border loop nearest the cursor by clipping ears in its average
// plane. Bound the quadratic triangulation pass on complicated holes.
func fillBoundary(m *Mesh, center matrix.Vec3) error {
	loops, err := nearestBorders(m, borderEdges(m), center, 1)
	if err != nil {
		return err
	}
	return fillLoop(m, loops[0])
}

func fillLoop(m *Mesh, loop []uint32) error {
	if len(loop) > 4096 {
		return fmt.Errorf("fill supports at most 4096 edges")
	}
	normal := borderNormal(m, loop)
	if normal.LengthSquared() == 0 {
		return fmt.Errorf("cannot fill a degenerate border")
	}
	if len(m.Indices)/3+len(loop)-2 > MaxTriangles {
		return fmt.Errorf("fill exceeds triangle limit")
	}
	side := func(a, b, c uint32) matrix.Float {
		p := m.Positions[a]
		return m.Positions[b].Subtract(p).Cross(m.Positions[c].Subtract(p)).Dot(normal)
	}
	indices := make([]uint32, 0, (len(loop)-2)*3)
	for len(loop) > 2 {
		ear := -1
		for i, b := range loop {
			a, c := loop[(i+len(loop)-1)%len(loop)], loop[(i+1)%len(loop)]
			if side(a, b, c) <= 0 {
				continue
			}
			inside := false
			for _, v := range loop {
				if v != a && v != b && v != c && side(a, b, v) >= 0 && side(b, c, v) >= 0 && side(c, a, v) >= 0 {
					inside = true
					break
				}
			}
			if !inside {
				ear = i
				indices = append(indices, a, b, c)
				break
			}
		}
		if ear < 0 {
			return fmt.Errorf("cannot triangulate this border")
		}
		loop = slices.Delete(loop, ear, ear+1)
	}
	appendFaces(m, indices)
	return nil
}

func appendFaces(m *Mesh, indices []uint32) {
	id := nextSection(m)
	if len(m.Sections) == 0 {
		m.Sections = make([]int, len(m.Indices)/3)
	}
	for range len(indices) / 3 {
		m.Sections = append(m.Sections, id)
	}
	m.Indices = append(m.Indices, indices...)
}
