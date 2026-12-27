package mesh_terrain

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"sort"

	"kaijuengine.com/matrix"
	"kaijuengine.com/tinybvh"
)

// BooleanCutter returns the read-only, transformed tool surface used by the
// viewport and the modifier. An imported source overrides the primitive.
func BooleanCutter(op Operation) (*Mesh, error) {
	source, err := rawCutter(op)
	if err != nil || op.PreSimplify <= 0 {
		return source, err
	}
	// Collapse only well-formed interior fans. The indexed borders of
	// UV islands and hard section edges remain locked. Never mutate a
	// reusable imported source, including when the transform is identity.
	if _, err := checkCutter(source); err != nil {
		return nil, err
	}
	cutter := source.Clone()
	simplify := Operation{Frequency: op.PreSimplify, SharpAngle: 60}
	for range 15 {
		before := len(cutter.Indices)
		coarsenTriangles(&cutter, simplify, func(matrix.Vec3) matrix.Float { return 1 })
		if before == len(cutter.Indices) {
			break
		}
	}
	if _, err := checkCutter(&cutter); err != nil {
		return nil, fmt.Errorf("reduce cutter simplification: %w", err)
	}
	return &cutter, nil
}

func rawCutter(op Operation) (*Mesh, error) {
	if op.Source != nil {
		return modifierSource(op)
	}
	cutter := op.Cutter
	switch cutter {
	case "":
		cutter = "box"
	case "box", "cylinder", "capsule", "sphere":
	default:
		return nil, fmt.Errorf("invalid Boolean cutter %q", op.Cutter)
	}
	size := op.Size
	if size == (matrix.Vec3{}) {
		if op.Radius <= 0 {
			return nil, errors.New("Boolean requires a source, size or radius")
		}
		size = matrix.NewVec3XYZ(2 * op.Radius)
	}
	shape, err := shapeMesh(Operation{Tool: cutter, Size: size, Center: op.Center, Rotation: op.Rotation, Segments: op.Segments})
	if err != nil {
		return nil, err
	}
	return &shape, nil
}

// BooleanBounds computes the same terrain-space box for the operator and
// the editor overlay. A zero padding vector keeps legacy vertical queries.
func BooleanBounds(source *Mesh, padding matrix.Vec3) matrix.Vec3MinMax {
	bounds := matrix.NewVec3MinMax()
	for _, p := range source.Positions {
		bounds.Min = matrix.Vec3Min(bounds.Min, p)
		bounds.Max = matrix.Vec3Max(bounds.Max, p)
	}
	bounds.Min = bounds.Min.Subtract(padding)
	bounds.Max = bounds.Max.Add(padding)
	return bounds
}

// Boolean surfaces use outward winding. The back of an open terrain patch
// is treated as solid. Trim emits just the exterior fragments of the input.
// Add and subtract also clip the tool against the terrain to produce caps.
func booleanModifier(m *Mesh, op Operation) error {
	if op.Mode != "" && op.Mode != "trim" && op.Mode != "add" && op.Mode != "subtract" {
		return fmt.Errorf("invalid Boolean mode %q", op.Mode)
	}
	if op.Mask != "" {
		return errors.New("a Boolean cannot be masked")
	}
	source, err := BooleanCutter(op)
	if err != nil {
		return err
	}
	reverse, err := checkCutter(source)
	if err != nil {
		return err
	}
	bounds := BooleanBounds(source, matrix.Vec3{})
	query := bounds
	bounded := op.OperatorPadding != (matrix.Vec3{})
	if bounded {
		query.Min = query.Min.Subtract(op.OperatorPadding)
		query.Max = query.Max.Add(op.OperatorPadding)
		if !validVector(query.Min) || !validVector(query.Max) {
			return errors.New("Boolean operator bounds overflow")
		}
	}
	count := len(m.Indices)
	capSection := nextSection(m)
	// A buried tool without contact has no local terrain face to classify
	// against. Explicit embedding supplies that missing outside context.
	if (op.Embedding == "inside" || op.Embedding == "outside") && !booleanContact(m, query) {
		cavity := op.Embedding == "inside" && op.Mode == "subtract"
		if !cavity && !(op.Embedding == "outside" && op.Mode == "add") {
			return nil
		}
		if err := appendPart(m, source, capSection); err != nil {
			return err
		}
		if reverse != cavity {
			for i := count; i < len(m.Indices); i += 3 {
				m.Indices[i], m.Indices[i+2] = m.Indices[i+2], m.Indices[i]
			}
		}
		return finishCaps(m, source, capSection, &op)
	}
	if err := appendPart(m, source, capSection); err != nil {
		return err
	}
	cut := surfaceCut{mesh: m, tolerance: max(1e-6, bounds.Max.Subtract(bounds.Min).Length()*2e-7)}
	var tool, region []cutFace
	var keep []uint32
	var sections []int
	for i := 0; i < len(m.Indices); i += 3 {
		face := cutFace{ring: m.Indices[i : i+3 : i+3], section: m.Sections[i/3]}
		face.plane = face.ring
		if i >= count {
			if reverse {
				slices.Reverse(face.ring)
			}
			tool = append(tool, face)
			continue
		}
		a, b, c := m.Positions[face.ring[0]], m.Positions[face.ring[1]], m.Positions[face.ring[2]]
		lo, hi := matrix.Vec3Min(a, b, c), matrix.Vec3Max(a, b, c)
		if hi.X() < query.Min.X() || hi.Z() < query.Min.Z() || lo.X() > query.Max.X() || lo.Z() > query.Max.Z() ||
			bounded && (hi.Y() < query.Min.Y() || lo.Y() > query.Max.Y()) {
			keep = append(keep, face.ring...)
			sections = append(sections, face.section)
		} else {
			region = append(region, face)
		}
	}
	if op.UseWinding {
		cut.winding = &cutWinding{faces: tool, threshold: float64(op.ToolWinding)}
	}
	if err := cut.clip(region, tool, false, 0); err != nil {
		return err
	}
	if op.Mode == "add" || op.Mode == "subtract" {
		start := len(cut.faces)
		cut.capping = true
		if op.UseWinding {
			threshold := float64(op.TargetWinding)
			// Estimate the portion of the enclosing surface omitted from
			// this local query. Leave a small margin for empty space.
			switch op.Embedding {
			case "inside":
				threshold -= 1
			case "", "intersecting":
				threshold -= .49
			}
			cut.winding = &cutWinding{faces: region, threshold: threshold}
		}
		if err := cut.clip(tool, region, op.Mode == "subtract", 0); err != nil {
			return err
		}
		if op.Mode == "subtract" {
			for _, f := range cut.faces[start:] {
				slices.Reverse(f.ring)
			}
		}
	}
	if err := cut.finish(keep, sections); err != nil {
		return err
	}
	return finishCaps(m, source, capSection, &op)
}

func booleanContact(m *Mesh, bounds matrix.Vec3MinMax) bool {
	for i := 0; i < len(m.Indices); i += 3 {
		a, b, c := m.Positions[m.Indices[i]], m.Positions[m.Indices[i+1]], m.Positions[m.Indices[i+2]]
		lo, hi := matrix.Vec3Min(a, b, c), matrix.Vec3Max(a, b, c)
		if hi.X() >= bounds.Min.X() && hi.Y() >= bounds.Min.Y() && hi.Z() >= bounds.Min.Z() && lo.X() <= bounds.Max.X() && lo.Y() <= bounds.Max.Y() && lo.Z() <= bounds.Max.Z() {
			return true
		}
	}
	return false
}

// Clipping welds both sides to eliminate T-junctions first. Duplicate only
// boundary vertices when requested, never every triangle of the cap.
func finishCaps(m, source *Mesh, section int, op *Operation) error {
	if op.Mode != "add" && op.Mode != "subtract" || (!op.SplitCaps && op.Channel == "" && len(op.Outputs) == 0) {
		return nil
	}
	var values []matrix.Float
	var tree *tinybvh.BVH
	writers, err := outputWriters(m, source, op)
	if err != nil {
		return err
	}
	if op.Channel != "" {
		values, err = readModifierChannel(op, source)
		if err != nil {
			return err
		}
		if m.Weights == nil {
			m.Weights = map[string][]matrix.Float{}
		}
		if m.Weights[op.Channel] == nil {
			m.Weights[op.Channel] = make([]matrix.Float, len(m.Positions))
		}
	}
	if values != nil && op.WeightSource != "constant" || slices.ContainsFunc(writers, func(w outputWriter) bool { return w.input != nil }) {
		tree, err = tinybvh.New(source.Positions, source.Indices, tinybvh.Options{})
		if err != nil {
			return err
		}
	}
	shared := make([]bool, len(m.Positions))
	if op.SplitCaps {
		for i, id := range m.Indices {
			if m.Sections[i/3] != section {
				shared[id] = true
			}
		}
	}
	remap := map[uint32]uint32{}
	for i, id := range m.Indices {
		if m.Sections[i/3] != section {
			continue
		}
		if v, ok := remap[id]; ok {
			m.Indices[i] = v
			continue
		}
		v := id
		if shared[id] {
			if len(m.Positions) >= MaxVertices {
				return errors.New("separating Boolean caps exceeds the vertex limit")
			}
			v = interpolateEdge(m, id, id, 0)
			if len(m.NormalGroups) > 0 {
				m.NormalGroups[v] = 0
			}
		}
		m.Indices[i], remap[id] = v, v
		if op.Channel == "" && len(writers) == 0 {
			continue
		}
		value := matrix.Float(1)
		if op.WeightSource == "constant" {
			value = op.Value
		}
		var pin FoliagePin
		if tree != nil {
			pin, err = nearestPin(source, tree, m.Positions[v], 0)
			if err != nil {
				return err
			}
		}
		if values != nil && op.WeightSource != "constant" {
			value = 0
			for j, k := range pin.Corners {
				value += pin.Weights[j] * values[k]
			}
		}
		if op.Channel != "" {
			m.Weights[op.Channel][v] = matrix.Clamp(value, 0, 1)
		}
		for j := range writers {
			writers[j].write(m, int(v), value, 1, pin.Corners, pin.Weights)
		}
	}
	return nil
}

// Imported meshes often duplicate positions at UV seams. Test closure
// geometrically and allow a consistently reversed exterior winding.
func checkCutter(source *Mesh) (bool, error) {
	if len(source.Indices) < 12 {
		return false, errors.New("Boolean requires a closed tool mesh")
	}
	ids := make(map[matrix.Vec3]uint32)
	directed := make(map[[2]uint32]bool)
	origin := source.Positions[source.Indices[0]]
	volume := matrix.Float(0)
	for i := 0; i < len(source.Indices); i += 3 {
		var tri [3]uint32
		var p [3]matrix.Vec3
		for j, v := range source.Indices[i : i+3] {
			point := source.Positions[v]
			if _, ok := ids[point]; !ok {
				ids[point] = v
			}
			tri[j] = ids[point]
			p[j] = point.Subtract(origin)
		}
		n := p[1].Subtract(p[0]).Cross(p[2].Subtract(p[0]))
		if n.LengthSquared() == 0 || !validVector(n) {
			return false, errors.New("Boolean tool has an invalid triangle")
		}
		volume += n.Dot(p[0])
		for j, a := range tri {
			edge := [2]uint32{a, tri[(j+1)%3]}
			if directed[edge] {
				return false, errors.New("Boolean tool has a non-manifold edge or inconsistent winding")
			}
			directed[edge] = true
		}
	}
	for edge := range directed {
		if !directed[[2]uint32{edge[1], edge[0]}] {
			return false, errors.New("Boolean requires a closed tool mesh")
		}
	}
	if volume == 0 || !validNumber(volume) {
		return false, errors.New("Boolean tool has invalid volume")
	}
	return volume < 0, nil
}

type cutFace struct {
	ring    []uint32
	plane   []uint32 // original triangle, unaffected by previous splits
	section int
}

type surfaceCut struct {
	mesh      *Mesh
	tolerance matrix.Float
	faces     []cutFace
	capping   bool
	work      int
	winding   *cutWinding
}

// Recursively partition two sets of polygons with the same planes. A leaf
// in front of the boundary is outside, one behind it is inside. Store index
// rings until triangulation to avoid creating slivers at every split.
func (c *surfaceCut) clip(subject, boundary []cutFace, inside bool, depth int) error {
	if len(subject) == 0 {
		return nil
	}
	if len(boundary) == 0 {
		return c.keepFragments(subject, inside, false)
	}
	c.work += len(subject) + len(boundary)
	if depth > 2048 || c.work > 16_000_000 {
		return errors.New("Boolean region too complex, use a simpler tool or smaller patch")
	}
	pivot := len(boundary) / 2
	plane := boundary[pivot].plane
	p := c.mesh.Positions[plane[0]]
	var normal matrix.Vec3
	for i := 2; i < len(plane); i++ {
		a, b := c.mesh.Positions[plane[i-1]], c.mesh.Positions[plane[i]]
		normal = a.Subtract(p).Cross(b.Subtract(p))
		if normal.LengthSquared() > 0 {
			normal.Normalize()
			break
		}
	}
	var parts [2][2][]cutFace
	for set, input := range [2][]cutFace{subject, boundary} {
		for i, f := range input {
			if set == 1 && i == pivot {
				continue
			}
			var front, back bool
			for _, id := range f.ring {
				d := c.mesh.Positions[id].Subtract(p).Dot(normal)
				front = front || d > c.tolerance
				back = back || d < -c.tolerance
			}
			switch {
			case front && back:
				if len(c.mesh.Positions)+len(f.ring) > MaxVertices {
					return errors.New("Boolean exceeds vertex limit")
				}
				var rings [2][]uint32
				for j, id := range f.ring {
					next := f.ring[(j+1)%len(f.ring)]
					d := c.mesh.Positions[id].Subtract(p).Dot(normal)
					e := c.mesh.Positions[next].Subtract(p).Dot(normal)
					if d >= -c.tolerance {
						rings[0] = append(rings[0], id)
					}
					if d <= c.tolerance {
						rings[1] = append(rings[1], id)
					}
					if (d > c.tolerance && e < -c.tolerance) || (e > c.tolerance && d < -c.tolerance) {
						k := interpolateEdge(c.mesh, id, next, d/(d-e))
						for side := range rings {
							rings[side] = append(rings[side], k)
						}
					}
				}
				for side, r := range rings {
					parts[side][set] = append(parts[side][set], cutFace{r, f.plane, f.section})
				}
			case front:
				parts[0][set] = append(parts[0][set], f)
			case back:
				parts[1][set] = append(parts[1][set], f)
			case set == 0:
				// On a shared plane keep only the original exterior, never
				// duplicate a cap at an existing face.
				if !c.capping {
					parts[0][set] = append(parts[0][set], f)
				}
			}
		}
	}
	for side, pair := range parts {
		if len(pair[1]) == 0 {
			if err := c.keepFragments(pair[0], inside, side == 1); err != nil {
				return err
			}
		} else if err := c.clip(pair[0], pair[1], inside, depth+1); err != nil {
			return err
		}
	}
	return nil
}

func (c *surfaceCut) finish(indices []uint32, sections []int) error {
	m := c.mesh
	untouched := len(sections)
	// Intersections computed from opposite sides of a seam may differ by
	// rounding. Weld these so subsequent sculpting crosses the new edge.
	type cell [3]int64
	cells := make(map[cell][]uint32)
	eps := c.tolerance * 10
	ids := make(map[uint32]uint32)
	for _, face := range c.faces {
		for j, id := range face.ring {
			if v, ok := ids[id]; ok {
				face.ring[j] = v
				continue
			}
			p := m.Positions[id].Shrink(eps)
			key := cell{int64(matrix.Floor(p.X())), int64(matrix.Floor(p.Y())), int64(matrix.Floor(p.Z()))}
			best, distance := id, eps*eps
			for x := int64(-1); x <= 1; x++ {
				for y := int64(-1); y <= 1; y++ {
					for z := int64(-1); z <= 1; z++ {
						for _, other := range cells[cell{key[0] + x, key[1] + y, key[2] + z}] {
							if d := m.Positions[id].SquareDistance(m.Positions[other]); d < distance {
								best, distance = other, d
							}
						}
					}
				}
			}
			if best == id {
				cells[key] = append(cells[key], id)
			}
			face.ring[j], ids[id] = best, best
		}
		a := face.ring[0]
		for j := 2; j < len(face.ring); j++ {
			b, d := face.ring[j-1], face.ring[j]
			if m.Positions[b].Subtract(m.Positions[a]).Cross(m.Positions[d].Subtract(m.Positions[a])).LengthSquared() == 0 {
				continue
			}
			if len(indices) >= MaxTriangles*3 {
				return errors.New("Boolean exceeds triangle limit")
			}
			indices = append(indices, a, b, d)
			sections = append(sections, face.section)
		}
	}
	indices, sections, err := c.splitJunctions(indices, sections)
	if err != nil {
		return err
	}
	indices, sections = cancelCutSlivers(indices, sections, untouched)
	// Pair exact T-junctions first, then revisit only unmatched edges at
	// the weld tolerance. A dense sculpt has almost collinear, adjacent
	// segments that must not all be inserted on the same edge.
	c.tolerance = eps
	indices, sections, err = c.splitJunctions(indices, sections)
	if err != nil {
		return err
	}
	closeCutSlivers(m, indices[3*untouched:], eps)
	indices, sections = cancelCutSlivers(indices, sections, untouched)
	dst := compactMesh(m, indices)
	dst.Sections = sections
	*m = dst
	return nil
}

// A nearly tangent cut may leave an extremely short edge shared by two
// pairs of faces. Collapse only these non-manifold fragments in the edited
// region. A normal short edge with one or two incident faces stays intact.
func closeCutSlivers(m *Mesh, indices []uint32, eps matrix.Float) {
	uses := make(map[refinementEdge]int)
	remap := make(map[uint32]uint32)
	root := func(id uint32) uint32 {
		for {
			next, ok := remap[id]
			if !ok {
				return id
			}
			id = next
		}
	}
	limit := 64 * eps
	for i := 0; i < len(indices); i += 3 {
		for j := range 3 {
			a, b := indices[i+j], indices[i+(j+1)%3]
			if m.Positions[a].SquareDistance(m.Positions[b]) > limit*limit {
				continue
			}
			edge := refinementKey(a, b)
			uses[edge]++
			if uses[edge] == 4 {
				lo, hi := root(a), root(b)
				if lo != hi {
					remap[max(lo, hi)] = min(lo, hi)
				}
			}
		}
	}
	if len(remap) > 0 {
		for i, id := range indices {
			indices[i] = root(id)
		}
	}
}

// When two near-coincident cuts meet, welding can reduce a sliver of
// volume to two coincident, opposite triangles. They have no exterior and
// would give a shared seam four users. Cancel pairs after seam subdivision.
func cancelCutSlivers(indices []uint32, sections []int, untouched int) ([]uint32, []int) {
	faces := make(map[[3]uint32]int)
	for i := untouched; i < len(sections); i++ {
		a, b, c := indices[3*i], indices[3*i+1], indices[3*i+2]
		if a == b || b == c || a == c {
			sections[i] = -1
			continue
		}
		for b < a || c < a {
			a, b, c = b, c, a
		}
		reverse := [3]uint32{a, c, b}
		if j, ok := faces[reverse]; ok {
			sections[i], sections[j] = -1, -1
			delete(faces, reverse)
		} else {
			faces[[3]uint32{a, b, c}] = i
		}
	}
	n := untouched
	for i := untouched; i < len(sections); i++ {
		if sections[i] < 0 {
			continue
		}
		copy(indices[3*n:3*n+3], indices[3*i:3*i+3])
		sections[n] = sections[i]
		n++
	}
	return indices[:3*n], sections[:n]
}

// The two operands need not have coincident triangle diagonals. After the
// cut, a long edge may border several shorter edges. Find unmatched edges,
// insert the missing seam points and retriangulate only their incident faces.
func (c *surfaceCut) splitJunctions(indices []uint32, sections []int) ([]uint32, []int, error) {
	m := c.mesh
	open := make(map[refinementEdge]bool)
	for i := 0; i < len(indices); i += 3 {
		for j := range 3 {
			key := refinementKey(indices[i+j], indices[i+(j+1)%3])
			if open[key] {
				delete(open, key)
			} else {
				open[key] = true
			}
		}
	}
	seen := make(map[uint32]bool)
	var vertices [3][]uint32
	for edge := range open {
		for _, id := range edge {
			if !seen[id] {
				vertices[0] = append(vertices[0], id)
				seen[id] = true
			}
		}
	}
	for axis := range 3 {
		if axis != 0 {
			vertices[axis] = slices.Clone(vertices[0])
		}
		slices.SortFunc(vertices[axis], func(a, b uint32) int {
			if d := cmp.Compare(m.Positions[a][axis], m.Positions[b][axis]); d != 0 {
				return d
			}
			return cmp.Compare(a, b)
		})
	}
	// Appending triangles while walking the original index range preserves
	// the order of all unaffected faces and their section assignments.
	var ring []uint32
	for i := range len(indices) / 3 {
		tri := indices[3*i : 3*i+3]
		ring = ring[:0]
		for j, a := range tri {
			b := tri[(j+1)%3]
			ring = append(ring, a)
			if !open[refinementKey(a, b)] {
				continue
			}
			start, end := m.Positions[a], m.Positions[b]
			delta := end.Subtract(start)
			axis := delta.LongestAxis()
			low, high := min(start[axis], end[axis]), max(start[axis], end[axis])
			points := vertices[axis]
			first := sort.Search(len(points), func(k int) bool { return m.Positions[points[k]][axis] > low+c.tolerance })
			at := len(ring)
			for _, id := range points[first:] {
				p := m.Positions[id]
				if p[axis] >= high-c.tolerance {
					break
				}
				c.work++
				if c.work > 32_000_000 {
					return nil, nil, errors.New("Boolean seam too complex")
				}
				t := (p[axis] - start[axis]) / delta[axis]
				if matrix.Vec3Lerp(start, end, t).SquareDistance(p) <= c.tolerance*c.tolerance {
					ring = append(ring, id)
				}
			}
			if delta[axis] < 0 {
				slices.Reverse(ring[at:])
			}
		}
		if len(ring) == 3 {
			continue
		}
		if len(m.Positions)+2 > MaxVertices || len(indices)/3+len(ring)-1 > MaxTriangles {
			return nil, nil, errors.New("Boolean seam exceeds mesh limits")
		}
		mid := interpolateEdge(m, tri[0], tri[1], .5)
		center := interpolateEdge(m, mid, tri[2], 1.0/3)
		tri[0], tri[1], tri[2] = center, ring[0], ring[1]
		for j := 1; j < len(ring); j++ {
			indices = append(indices, center, ring[j], ring[(j+1)%len(ring)])
			sections = append(sections, sections[i])
		}
	}
	return indices, sections, nil
}
