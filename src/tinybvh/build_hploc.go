// Derived from TinyBVH, Jacco Bikker / Breda University of Applied Sciences (MIT).
package tinybvh

import (
	"cmp"
	"slices"

	"kaijuengine.com/matrix"
	"kaijuengine.com/tinybvh/internal/buildsimd"
)

func mortonCode(f, root fragment) uint64 {
	var code uint64
	for a := range 3 {
		extent := root.Max[a] - root.Min[a]
		if extent <= 0 {
			continue
		}
		center := f.Min[a]*0.5 + f.Max[a]*0.5
		q := uint64(matrix.Clamp((center-root.Min[a])/extent*0x1fffff, 0, 0x1fffff))
		for i := range 21 {
			code |= ((q >> i) & 1) << (3*i + a)
		}
	}
	return code
}

// Hierarchical parallel locally-ordered clustering. Process the LBVH in
// Morton order, merging clusters at each completed range (Apetrei 2014).
// As in TinyBVH's CPU reference, the wavefronts are simulated serially.
func (t *builder) hploc() uint32 {
	n := len(t.fragments)
	t.codes, t.clusters = resized(t.codes, n), resized(t.clusters, n)
	t.parent, t.size = resized(t.parent, n), resized(t.size, n)
	codes, list, parent, size := t.codes, t.clusters, t.parent, t.size
	root := buildsimd.Bounds(t.fragments)
	for i, f := range t.fragments {
		t.nodes[i] = buildNode{Bounds: fragBox(f), left: uint32(i), count: 1}
		list[i] = uint32(i)
		codes[i] = mortonCode(f, root)
		parent[i], size[i] = -1, 1
	}
	slices.SortStableFunc(list, func(a, b uint32) int { return cmp.Compare(codes[a], codes[b]) })
	t.delta = resized(t.delta, n-1)
	delta := t.delta
	for i := range delta {
		delta[i] = codes[list[i]] ^ codes[list[i+1]]
		if delta[i] == 0 {
			delta[i] = uint64(i ^ (i + 1))
		}
	}

	next := uint32(n)
	for i := range n {
		l, r := i, i
		for l > 0 || r < n-1 {
			var cut int
			if l == 0 || (r < n-1 && delta[r] < delta[l-1]) {
				other := parent[r]
				parent[r] = l
				if other == -1 {
					break
				}
				cut, r = r+1, other
			} else {
				other := parent[l-1]
				parent[l-1] = r
				if other == -1 {
					break
				}
				cut, l = l, other
			}
			copy(list[l+size[l]:], list[cut:cut+size[cut]])
			size[l] += size[cut]
			threshold := 16
			if l == 0 && r == n-1 {
				threshold = 1
			}
			for size[l] > threshold {
				old := size[l]
				size[l] = t.cluster(list[l:l+old], next)
				next += uint32(old - size[l])
			}
		}
	}
	// Long runs of identical Morton codes and equal merge costs can
	// produce a chain. Reuse the parent scratch as heights. On overflow,
	// keep the Morton order and pair consecutive ranges instead.
	height := func(i uint32) int {
		if int(i) < n {
			return 0
		}
		return parent[int(i)-n]
	}
	for i := n; i < len(t.nodes); i++ {
		parent[i-n] = 1 + max(height(t.nodes[i].left), height(t.nodes[i].right))
	}
	if height(list[0]) <= 95 {
		return list[0]
	}
	for i := range list {
		list[i] = uint32(i)
	}
	slices.SortStableFunc(list, func(a, b uint32) int { return cmp.Compare(codes[a], codes[b]) })
	next = uint32(n)
	var pair func([]uint32) uint32
	pair = func(ids []uint32) uint32 {
		if len(ids) == 1 {
			return ids[0]
		}
		mid := len(ids) / 2
		a, b := pair(ids[:mid]), pair(ids[mid:])
		i := next
		next++
		t.nodes[i] = buildNode{Bounds: mergeBoxes(t.nodes[a].Bounds, t.nodes[b].Bounds), left: a, right: b}
		return i
	}
	return pair(list)
}

// Merge mutual nearest neighbors over a radius of eight. The order of
// pair visits breaks ties in the same direction as the reference.
func (t *builder) cluster(list []uint32, next uint32) int {
	var nearest [32]int
	var best [32]matrix.Float
	for j := range list {
		nearest[j] = min(j+1, len(list)-1)
		best[j] = matrix.FloatMax
	}
	nearest[len(list)-1] = len(list) - 2
	for d := 1; d <= 8 && d < len(list); d++ {
		for j := len(list) - d - 1; j >= 0; j-- {
			k := j + d
			cost := halfArea(mergeBoxes(t.nodes[list[j]].Bounds, t.nodes[list[k]].Bounds))
			if cost < best[j] {
				best[j], nearest[j] = cost, k
			}
			if cost < best[k] {
				best[k], nearest[k] = cost, j
			}
		}
	}
	out := 0
	for j, a := range list {
		k := nearest[j]
		if nearest[k] != j {
			list[out] = a
			out++
		} else if j < k {
			b := list[k]
			t.nodes[next] = buildNode{Bounds: mergeBoxes(t.nodes[a].Bounds, t.nodes[b].Bounds), left: a, right: b}
			list[out] = next
			out++
			next++
		}
	}
	return out
}
