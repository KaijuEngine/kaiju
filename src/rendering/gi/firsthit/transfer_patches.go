// Copyright (c) 2015-present Brent Farris. MIT License.
package firsthit

import (
	"cmp"
	"slices"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/incident"
)

// NewPatchTransfer keeps sampling independent of lamp and material edits.
// Like NewQuadratureTransfer, it borrows the immutable material inputs and
// receivers. Rebuild on edits. No stored lighting is used to choose a hit.
func NewPatchTransfer(faces []incident.Triangle, materials []MaterialFace, receivers []Query, samples int) (*Transfer, error) {
	return newTransfer(faces, materials, receivers, samples, transferPatches)
}

// Welding affects only stratification. No visibility decision or material
// sample is transferred between triangles because they belong to a patch.
func (b *transferBuilder) coplanarPatches() []uint16 {
	ids := make([]uint16, len(b.faces))
	root := func(i uint16) uint16 {
		for i != ids[i] {
			ids[i] = ids[ids[i]]
			i = ids[i]
		}
		return i
	}
	type edge [2]matrix.Vec3
	owners := make(map[edge]uint16)
	for i, f := range b.faces {
		ids[i] = uint16(i)
		p := b.t.vertices[3*i:]
		for k := range 3 {
			a, c := p[k], p[(k+1)%3]
			if j, ok := owners[edge{c, a}]; ok && f.normal == b.faces[j].normal {
				u, v := root(uint16(i)), root(j)
				ids[max(u, v)] = min(u, v)
			}
			owners[edge{a, c}] = uint16(i)
		}
	}
	for i := range ids {
		ids[i] = root(uint16(i))
	}
	return ids
}

func patchBins(h []quadHit, patch []uint16, limit int) []quadBin {
	// Keep hits from an entire patch in their original ray order. An edit
	// to a material on any other patch must not change this partition.
	slices.SortFunc(h, func(a, b quadHit) int {
		return cmp.Or(cmp.Compare(patch[a.face], patch[b.face]), cmp.Compare(a.ray, b.ray))
	})
	var groups []quadBin
	for i := 0; i < len(h); {
		start := i
		for i < len(h) && patch[h[i].face] == patch[h[start].face] {
			i++
		}
		if len(groups) == limit {
			// More patches than records. Keep the full hit population and
			// stratify in position and normal only, including minor surfaces.
			return quadReduce(h, limit)
		}
		groups = append(groups, quadPartition(h[start:i]))
	}
	return quadRefine(groups, limit)
}
