// Copyright (c) 2015-present Brent Farris. MIT License.

package charts

import (
	"cmp"
	"errors"
	"slices"
)

// RemapResult describes the shared topology for all placements. Sources maps
// each output vertex to the input vertex whose attributes should be copied.
type RemapResult struct {
	Indices []uint32
	Sources []uint32
}

// Remap splits a vertex when its incident faces occupy different charts in
// any placement. Each row holds one chart ID per triangle in index order.
// The first use keeps the original ID. Additional copies follow in encounter
// order. Unused vertices retain their IDs, and the inputs are never modified.
func Remap(indices []uint32, vertexCount int, faceCharts [][]uint32) (RemapResult, error) {
	const maxFaces = 65536
	faces := len(indices) / 3
	if faces == 0 || len(indices)%3 != 0 || len(faceCharts) == 0 || faces > maxFaces/len(faceCharts) {
		return RemapResult{}, errors.New("charts: invalid mesh or placed face budget exceeded")
	}
	if vertexCount <= 0 || vertexCount > 3*maxFaces {
		return RemapResult{}, errors.New("charts: invalid vertex count")
	}
	for _, row := range faceCharts {
		if len(row) != faces {
			return RemapResult{}, errors.New("charts: expected one chart ID per triangle")
		}
	}
	for _, v := range indices {
		if v >= uint32(vertexCount) {
			return RemapResult{}, errors.New("charts: invalid vertex index")
		}
	}

	// Group corners by source and the complete tuple of chart IDs. Sorting
	// corner numbers avoids allocating keys or scanning a high-valence fan
	// for every use. Scratch costs one uint32 per corner regardless of rows.
	compare := func(a, b uint32) int {
		if d := cmp.Compare(indices[a], indices[b]); d != 0 {
			return d
		}
		for _, row := range faceCharts {
			if d := cmp.Compare(row[a/3], row[b/3]); d != 0 {
				return d
			}
		}
		return 0
	}
	order := make([]uint32, len(indices))
	for i := range order {
		order[i] = uint32(i)
	}
	slices.SortFunc(order, func(a, b uint32) int {
		if d := compare(a, b); d != 0 {
			return d
		}
		return cmp.Compare(a, b)
	})

	// Store the first corner of every group in the output buffer. The tie
	// break above ensures every later use will refer backwards.
	out := make([]uint32, len(indices))
	count := vertexCount
	first := order[0]
	for _, corner := range order {
		if compare(first, corner) != 0 {
			if indices[first] == indices[corner] {
				count++
			}
			first = corner
		}
		out[corner] = first
	}
	if count > 3*maxFaces {
		return RemapResult{}, errors.New("charts: split vertex budget exceeded")
	}
	sources := make([]uint32, count)
	next := uint32(vertexCount)
	for i, corner := range out {
		src := indices[i]
		switch {
		case corner != uint32(i):
			out[i] = out[corner]
		case sources[src] == 0:
			sources[src] = 1 // Temporarily mark the original ID as used.
			out[i] = src
		default:
			out[i] = next
			sources[next] = src
			next++
		}
	}
	for i := range vertexCount {
		sources[i] = uint32(i)
	}
	return RemapResult{Indices: out, Sources: sources}, nil
}
