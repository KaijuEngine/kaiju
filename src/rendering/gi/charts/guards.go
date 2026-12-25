// Copyright (c) 2015-present Brent Farris. MIT License.

package charts

import (
	"cmp"
	"errors"
	"math"
	"slices"

	"kaijuengine.com/matrix"
)

const (
	guardBlock      = 8
	guardRowLimit   = 2048
	guardResolution = 1 << 15
	guardSide       = 512
)

// PackGuards packs contact tests for firsthit_guards.glsl. Positions and
// placement-expanded face IDs must be identical to the first-hit geometry.
// Supports FP32 charts up to 512 per axis. Only use for points known to be
// on the same original face. Self-assignment by pixel ID needs no guard.
//
// All offsets are words relative to the start of this section. Word zero
// is the face count, followed by one offset per face (zero for no row).
// A row holds segment count | prism count << 16, then, for nonempty cut
// lists, an offset to the shared chart transform and the cut list. Long
// lists have one packed bounding box per eight segments. Pairs of uint16
// opposite face IDs follow for uncertain and coplanar contact prisms.
// A bound or projection failure rejects the complete upload.
func PackGuards(objects []Placement, layout Layout) ([]uint32, error) {
	if matrix.FloatBits != 32 {
		return nil, errors.New("charts: GPU contact guards require FP32 geometry")
	}
	report, err := FindContacts(objects, layout)
	if err != nil {
		return nil, err
	}
	n := len(layout.FaceChart)
	type row struct{ cuts, prisms, next int }
	rows := make([]row, n)
	for _, s := range report.Segments {
		rows[s.Face].cuts++
	}
	pairs := [2][][2]uint32{report.Ambiguous, report.Coplanar}
	for _, list := range pairs {
		for _, pair := range list {
			for _, id := range pair {
				rows[id].prisms++
			}
		}
	}
	// One transform per referenced chart. Charge all records and headers
	// before allocating the final buffer. Worst case is under 4 MiB.
	charts := make([]int, len(layout.Charts))
	size := n + 1
	for id, r := range rows {
		if r.cuts+r.prisms == 0 {
			continue
		}
		if r.cuts+r.prisms > guardRowLimit {
			return nil, errors.New("charts: GPU contact row exceeds 2048 entries")
		}
		if r.cuts != 0 && charts[layout.FaceChart[id]] == 0 {
			charts[layout.FaceChart[id]] = size
			size += 5
		}
	}
	start := size
	for _, r := range rows {
		if r.cuts+r.prisms == 0 {
			continue
		}
		size += 1 + (r.prisms+1)/2
		if r.cuts != 0 {
			size += 1 + 3*r.cuts
		}
		if r.cuts > guardBlock {
			size += 2 * ((r.cuts + guardBlock - 1) / guardBlock)
		}
	}
	if size > 1<<20 {
		return nil, errors.New("charts: GPU guard buffer exceeds 4 MiB")
	}
	out := make([]uint32, size)
	out[0] = uint32(n)
	for id, at := range charts {
		if at == 0 {
			continue
		}
		c := layout.Charts[id]
		if c.X < 0 || c.Y < 0 || c.X >= guardSide || c.Y >= guardSide || c.Width < 2 || c.Height < 2 || c.Width > guardSide-c.X || c.Height > guardSide-c.Y {
			return nil, errors.New("charts: invalid GPU guard chart extent")
		}
		out[at] = uint32(c.X | c.Y<<10 | (c.axis%3)<<20)
		for k := range 2 {
			out[at+1+k] = math.Float32bits(float32(c.Origin[k]))
			out[at+3+k] = math.Float32bits(float32(c.Scale[k]))
		}
	}
	// FindContacts emits both sides together. Regroup by receiving face.
	// Sorting along the chart's long axis keeps large floors and walls local.
	slices.SortFunc(report.Segments, func(a, b Contact) int {
		if a.Face != b.Face {
			return cmp.Compare(a.Face, b.Face)
		}
		c := layout.Charts[a.Chart]
		k := 0
		if c.Height > c.Width {
			k = 1
		}
		return cmp.Or(cmp.Compare(a.A[k]+a.B[k], b.A[k]+b.B[k]), cmp.Compare(a.Other, b.Other))
	})
	cursor, first := start, 0
	for i, r := range rows {
		if r.cuts+r.prisms == 0 {
			continue
		}
		out[1+i] = uint32(cursor)
		out[cursor] = uint32(r.cuts | r.prisms<<16)
		cursor++
		if r.cuts != 0 {
			out[cursor] = uint32(charts[layout.FaceChart[i]])
			cursor++
			for j := 0; j < r.cuts; j += guardBlock {
				cuts := report.Segments[first+j : first+min(j+guardBlock, r.cuts)]
				block := cursor
				if r.cuts > guardBlock {
					cursor += 2
				}
				var lo = [2]uint32{math.MaxUint32, math.MaxUint32}
				var hi [2]uint32
				for _, s := range cuts {
					var p [4]uint32
					for k, x := range [4]matrix.Float{s.A[0], s.A[1], s.B[0], s.B[1]} {
						// Unsigned 9.15 fixed point. Round in float64 so a
						// 24-bit integer is never rounded a second time.
						v := math.Round(float64(x) * guardResolution)
						if !(v >= 0 && v < 1<<24) {
							return nil, errors.New("charts: invalid guard endpoint")
						}
						p[k] = uint32(v)
						lo[k&1] = min(lo[k&1], p[k]>>8)
						hi[k&1] = max(hi[k&1], (p[k]+255)>>8)
					}
					out[cursor] = p[0] | p[1]<<24
					out[cursor+1] = p[1]>>8 | p[2]<<16
					out[cursor+2] = p[2]>>16 | p[3]<<8
					cursor += 3
				}
				if r.cuts > guardBlock {
					if max(hi[0], hi[1]) > math.MaxUint16 {
						return nil, errors.New("charts: guard block outside atlas")
					}
					out[block] = lo[0] | lo[1]<<16
					out[block+1] = hi[0] | hi[1]<<16
				}
			}
			first += r.cuts
		}
		rows[i].next = cursor * 2
		cursor += (r.prisms + 1) / 2
	}
	for _, list := range pairs {
		for _, pair := range list {
			for k, id := range pair {
				j := rows[id].next
				out[j/2] |= pair[1-k] << (16 * (j & 1))
				rows[id].next++
			}
		}
	}
	return out, nil
}
