// Copyright (c) 2015-present Brent Farris. MIT License.

package charts

import (
	"cmp"
	"errors"
	"math"
	"slices"
	"unsafe"
)

// Stream shares one index buffer and vertex copy list per mesh. For a
// surviving placement i, carry Bases[i] through draw compaction. Add four
// times the remapped mesh-local vertex index to get the offset in Words.
type Stream struct {
	Meshes map[uint32]RemapResult
	Bases  []uint32
	Words  []uint32 // float32 texel X, Y bits, then packed inclusive bounds

	// ScratchBytes sums temporary slice payloads, even if lifetimes do not
	// overlap. Excludes inputs, returned data, stack and allocator overhead.
	ScratchBytes int
}

const (
	maxStreamVertices = 3 * 65536 // all placements, including unused vertices
	maxStreamScratch  = 8 << 20
)

// Prepare uses the same placement order as Build. Mesh IDs identify shared
// source vertex data. Repeated IDs must agree on vertex count and indices,
// but the world positions and chart seams may differ between placements.
// Unused source vertices retain their indices and zero-filled address slots.
func Prepare(objects []Placement, meshIDs []uint32, layout Layout, width, height int) (Stream, error) {
	if len(meshIDs) != len(objects) {
		return Stream{}, errors.New("charts: expected a mesh ID per placement")
	}
	corners, err := Addresses(objects, layout, width, height)
	if err != nil {
		return Stream{}, err
	}

	// Group placements without a second map. Until the final pass Bases
	// holds the first face in each placement's contiguous layout range.
	order := make([]uint32, len(objects))
	bases := make([]uint32, len(objects))
	var face uint32
	for i, m := range objects {
		order[i] = uint32(i)
		bases[i] = face
		face += uint32(len(m.Indices) / 3)
	}
	slices.SortFunc(order, func(i, j uint32) int { return cmp.Compare(meshIDs[i], meshIDs[j]) })
	groups, largest, uniqueCorners, run := 0, 0, 0, 0
	for i, p := range order {
		if i == 0 || meshIDs[p] != meshIDs[order[i-1]] {
			groups++
			run = 0
			uniqueCorners += len(objects[p].Indices)
		} else {
			a, b := objects[p], objects[order[i-1]]
			if len(a.Positions) != len(b.Positions) || !slices.Equal(a.Indices, b.Indices) {
				return Stream{}, errors.New("charts: inconsistent shared mesh topology")
			}
		}
		run++
		largest = max(largest, run)
	}

	// Addresses bounds its corner array and checkRects' chart order and
	// column sweep. Remap sorts one uint32 per corner of each unique mesh.
	scratch := cap(corners)*int(unsafe.Sizeof(Address{})) + 4*len(layout.Charts) + 2*width +
		4*cap(order) + largest*int(unsafe.Sizeof([]uint32{})) + 4*uniqueCorners
	if scratch > maxStreamScratch {
		return Stream{}, errors.New("charts: stream scratch budget exceeded")
	}
	rows := make([][]uint32, largest)
	meshes := make(map[uint32]RemapResult, groups)
	vertices := 0
	for len(order) > 0 {
		id := meshIDs[order[0]]
		m := objects[order[0]]
		n := 0
		for n < len(order) && meshIDs[order[n]] == id {
			start := int(bases[order[n]])
			rows[n] = layout.FaceChart[start : start+len(m.Indices)/3]
			n++
		}
		r, err := Remap(m.Indices, len(m.Positions), rows[:n])
		if err != nil {
			return Stream{}, err
		}
		if len(r.Sources) > (maxStreamVertices-vertices)/n {
			return Stream{}, errors.New("charts: placed vertex budget exceeded")
		}
		vertices += n * len(r.Sources)
		meshes[id] = r
		order = order[n:]
	}

	words := make([]uint32, 4*vertices)
	offset := 0
	for i, id := range meshIDs {
		r := meshes[id]
		start := 3 * int(bases[i])
		bases[i] = uint32(offset)
		for j := 0; j < len(r.Indices); j += 3 {
			tri := corners[start+j : start+j+3]
			bounds, err := layout.Charts[tri[0].Chart].PackedBounds()
			if err != nil {
				return Stream{}, err
			}
			for k, a := range tri {
				// Remap guarantees every use of this slot has the
				// same source vertex and the same chart here.
				dst := offset + 4*int(r.Indices[j+k])
				words[dst] = math.Float32bits(float32(a.Texel[0]))
				words[dst+1] = math.Float32bits(float32(a.Texel[1]))
				words[dst+2], words[dst+3] = bounds[0], bounds[1]
			}
		}
		offset += 4 * len(r.Sources)
	}
	return Stream{Meshes: meshes, Bases: bases, Words: words, ScratchBytes: scratch}, nil
}
