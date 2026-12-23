// Copyright (c) 2015-present Brent Farris. MIT License.

package incident

import (
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi"
	"kaijuengine.com/tinybvh"
)

// Use the original input vertices as exact keys. In particular, nearby
// surfaces must not become neighbors through quantization or rebasing.
type edge [2]matrix.Vec3

func (e edge) key() edge {
	for k, x := range e[0] {
		if x < e[1][k] {
			break
		}
		if x > e[1][k] {
			return edge{e[1], e[0]}
		}
	}
	return e
}

// k advances along the directed triangle edge e -> (e+1)%3.
func edgeIndex(n, e, k int) int {
	switch e {
	case 0:
		return gi.Index(n, k, 0)
	case 1:
		return gi.Index(n, n-k, k)
	default:
		return gi.Index(n, 0, n-k)
	}
}

func coplanar(a, b matrix.Vec3) bool {
	const tolerance = 32 * matrix.FloatEpsilon
	return a.Subtract(b).LengthSquared() <= tolerance*tolerance
}

type edgePair struct{ a, b int } // Directed edge IDs: 3 * face + local edge.

// Density selection and illumination repair must agree about connectivity.
func coplanarEdges(faces []Triangle, normal func(int) matrix.Vec3) []edgePair {
	type owners struct {
		a, b  int
		count int
	}
	edges := make(map[edge]owners)
	for face, t := range faces {
		for e, a := range t.P {
			key := edge{a, t.P[(e+1)%3]}.key()
			o := edges[key]
			o.a, o.b, o.count = o.b, 3*face+e, o.count+1
			edges[key] = o
		}
	}
	var pairs []edgePair
	for _, o := range edges {
		if o.count != 2 {
			continue
		} // Boundary or ambiguous nonmanifold edge.
		a, b := o.a/3, o.b/3
		if faces[a].P[o.a%3] != faces[b].P[(o.b+1)%3] ||
			!coplanar(normal(a), normal(b)) {
			continue
		}
		pairs = append(pairs, edgePair{o.a, o.b})
	}
	return pairs
}

func (f *Field) buildSeams(edges []edgePair, origins []matrix.Vec3, levels []uint8, offsets []int) {
	if len(edges) == 0 {
		return
	}
	// Each lattice site touches at most two triangle edges. Store neighbor
	// indices plus one so that zero always denotes an unused slot.
	neighbors := make([][2]int32, len(origins))
	owners := make([]uint16, len(origins))
	connect := func(a, b, face int) {
		index := 0
		if neighbors[a][0] != 0 {
			index = 1
		}
		neighbors[a][index] = int32(b + 1)
		owners[a] = uint16(face)
	}
	for _, o := range edges {
		a, b := o.a/3, o.b/3
		n := int(levels[a])
		for k := 0; k <= n; k++ {
			i, j := offsets[a]+edgeIndex(n, o.a%3, k), offsets[b]+edgeIndex(n, o.b%3, n-k)
			connect(i, j, a)
			connect(j, i, b)
		}
	}
	// Join the entire corner fan in a single average. Traverse in a
	// deterministic order regardless of map iteration or worker count.
	seen := make([]bool, len(origins))
	var group []uint16
	for site, links := range neighbors {
		if links[0] == 0 || seen[site] {
			continue
		}
		group = append(group[:0], uint16(site))
		seen[site] = true
		for at := 0; at < len(group); at++ {
			next := neighbors[group[at]]
			if next[0] > next[1] {
				next[0], next[1] = next[1], next[0]
			}
			for _, j := range next {
				if j != 0 && !seen[j-1] {
					group = append(group, uint16(j-1))
					seen[j-1] = true
				}
			}
		}
		if f.clearFan(group, origins, owners) {
			f.seams = append(f.seams, uint16(len(group)))
			f.seams = append(f.seams, group...)
		}
	}
}

// A chain of unblocked adjacent pairs can still wrap around a thin divider.
// Require direct visibility between every pair of inset samples. Limit the
// fan size to keep this check bounded even on a pathological mesh.
func (f *Field) clearFan(group []uint16, origins []matrix.Vec3, owners []uint16) bool {
	if len(group) > 32 {
		return false
	}
	for i, a := range group {
		for _, b := range group[:i] {
			if !coplanar(f.surfaces[owners[a]].normal, f.surfaces[owners[b]].normal) {
				return false
			}
			d := origins[b].Subtract(origins[a])
			if d == (matrix.Vec3{}) || f.tree.IsOccluded(tinybvh.Ray{Origin: origins[a], Direction: d, Limit: 1}) ||
				f.tree.IsOccluded(tinybvh.Ray{Origin: origins[b], Direction: d.Negative(), Limit: 1}) {
				return false
			}
		}
	}
	return true
}

// Each record stores a count followed by that many site indices. The site
// limit in NewSampled makes even the final index representable as uint16.
func (f *Field) resolveSeams() {
	for rest := f.seams; len(rest) > 0; {
		end := 1 + int(rest[0])
		group := rest[1:end]
		rest = rest[end:]
		var average matrix.Vec3
		for _, i := range group {
			average.AddAssign(f.values[i])
		}
		average.ScaleAssign(1 / matrix.Float(len(group)))
		for _, i := range group {
			f.values[i] = average
		}
	}
}
