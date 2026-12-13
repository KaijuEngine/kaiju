package virtual_geometry

import (
	"cmp"
	"slices"

	"kaijuengine.com/matrix"
)

// Group clusters greedily by the number of vertices they share. Morton
// order gives deterministic seeds and a fallback for disconnected islands.
func (b *builder) group(input []frontierCluster) []frontierCluster {
	if len(input) <= ClustersPerGroup {
		return input
	}
	slices.SortFunc(input, func(a, c frontierCluster) int { return cmp.Compare(a.key, c.key) })
	type link struct{ cluster, prev int }
	if b.head == nil {
		b.head = make([]int, len(b.verts))
	}
	head := b.head
	links := make([]link, 1, len(input)*MaxClusterVertices+1)
	for i, c := range input {
		for _, v := range c.indices {
			j := b.remap[v]
			if head[j] != 0 && links[head[j]].cluster == i {
				continue
			}
			links = append(links, link{i, head[j]})
			head[j] = len(links) - 1
		}
	}
	score := make([]int, len(input))
	done := make([]bool, len(input))
	out := make([]frontierCluster, 0, len(input))
	var candidates []int
	first := 0
	groups := (len(input) + ClustersPerGroup - 1) / ClustersPerGroup
	for n := range groups {
		for done[first] {
			first++
		}
		center := input[first].center
		for _, c := range candidates {
			score[c] = 0
		}
		candidates = candidates[:0]
		for len(out) < (n+1)*len(input)/groups {
			for done[first] {
				first++
			}
			best := first
			var priority matrix.Float
			for _, c := range candidates {
				if done[c] {
					continue
				}
				// Favor a long common boundary near the seed, keeping
				// the region that must refine as one piece compact.
				dist := center.SquareDistance(input[c].center)
				p := matrix.Float(score[c]*score[c]) / max(dist, matrix.FloatSmallestNonzero)
				if p > priority {
					best = c
					priority = p
				}
			}
			done[best] = true
			out = append(out, input[best])
			for _, v := range input[best].indices {
				j := b.remap[v]
				for p := head[j]; p != 0; p = links[p].prev {
					c := links[p].cluster
					if !done[c] {
						if score[c] == 0 {
							candidates = append(candidates, c)
						}
						score[c]++
					}
				}
				// Count each shared vertex once, even at high valence.
				// Every head is consumed before the next frontier.
				head[j] = 0
			}
		}
	}
	return out
}
