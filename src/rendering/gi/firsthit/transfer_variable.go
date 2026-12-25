// Copyright (c) 2015-present Brent Farris. MIT License.
package firsthit

import (
	"slices"
	"sync/atomic"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/incident"
)

const (
	variableBytes = 4_200_000
	variableBatch = 32
	variableWidth = 96
)

// NewVariableTransfer distributes storage among up to 262144 receivers.
// All rows sample 1024 directions. The samples setting (16, 32 or 64)
// permits up to three times that many representatives, capped at 96,
// subject to a single 4.2 MB pool for the packed rows and their directory.
func NewVariableTransfer(faces []incident.Triangle, materials []MaterialFace, receivers []Query, samples int) (*Transfer, error) {
	return newTransfer(faces, materials, receivers, samples, transferVariable)
}

// EdgeCount reports stored entries. Fixed-width controls include empty slots.
func (t *Transfer) EdgeCount() int {
	if t.intervals != nil {
		if t.intervals.pages != nil {
			return int(t.offsets[len(t.offsets)-1])
		}
		return len(t.intervals.words)
	}
	if t.quad != nil {
		return t.quad.count
	}
	return len(t.edges) + len(t.links) + len(t.shared)
}

// Positive mass 1..1024 and a nonzero donor index 1..16384 fit in 24 bits.
// Misses and unresolved paths occupy no space and keep their zero signal.
type transferEdge [3]byte

func packEdge(id, mass uint16) transferEdge {
	v := uint32(id-1) | uint32(mass-1)<<14
	return transferEdge{byte(v), byte(v >> 8), byte(v >> 16)}
}

func (e transferEdge) unpack() (uint32, uint32) {
	v := uint32(e[0]) | uint32(e[1])<<8 | uint32(e[2])<<16
	return (v & 16383) + 1, (v >> 14) + 1
}

func (t *Transfer) gatherVariable(start, end int) bool {
	for i := start; i < end; i++ {
		var r, g, b matrix.Float
		for _, edge := range t.edges[t.offsets[i]:t.offsets[i+1]] {
			id, mass := edge.unpack()
			v, w := &t.radiance[id], matrix.Float(mass)
			r += v[0] * w
			g += v[1] * w
			b += v[2] * w
		}
		value := matrix.Vec3{r / weightedDirections, g / weightedDirections, b / weightedDirections}
		if !materialRange(value, 65504) {
			return false
		}
		t.values[i] = value
	}
	return true
}

type variableRow struct {
	ids                     [weightedDirections]uint16
	n, donors, faces, width int
}

// Give each nonempty row a link first. Favor additional distinct surfaces
// over subdivisions, then distribute the remainder by sqrt(distinct donors).
// A batch uses its proportional share irrespective of worker completion order.
func variableWidths(rows []variableRow, limit, budget int) {
	for i := range rows {
		if rows[i].n > 0 {
			rows[i].width = 1
			budget--
		}
	}
	for budget > 0 {
		best, score := -1, 0.
		for i := range rows {
			row := &rows[i]
			if row.width >= min(limit, row.donors) {
				continue
			}
			priority := float64(row.donors) / float64((row.width+1)*(row.width+1))
			if row.width < row.faces {
				priority += weightedDirections
			}
			if priority > score {
				best, score = i, priority
			}
		}
		if best < 0 {
			break
		}
		rows[best].width++
		budget--
	}
}

func (b *transferBuilder) variable(receivers []Query, samples int) {
	t, n := b.t, len(receivers)
	limit := min(variableWidth, 3*samples)
	t.offsets = make([]uint32, n+1)
	capacity := min(n*limit, (variableBytes-4*(n+1))/3)
	t.edges = make([]transferEdge, capacity)
	share := func(i int) int { return int(int64(i) * int64(capacity) / int64(n)) }
	var lost atomic.Int32
	transferWorkers(n, func(start, end int) {
		var rows [variableBatch]variableRow
		var groups [weightedDirections]transferStratum
		var unsupported int32
		for first := start; first < end; first += variableBatch {
			last := min(first+variableBatch, end)
			batch := rows[:last-first]
			for i := range batch {
				row := &batch[i]
				row.n, row.donors, row.faces, row.width = 0, 0, 0, 0
				r := b.receiver(receivers[first+i])
				for j := range weightedDirections {
					h, ok := b.trace(r, j)
					if !ok {
						continue
					}
					id := b.replace(r, h)
					if id == 0 {
						unsupported++
						continue
					}
					row.ids[row.n] = id
					row.n++
				}
				slices.Sort(row.ids[:row.n])
				for k, id := range row.ids[:row.n] {
					if k == 0 || row.ids[k-1] != id {
						row.donors++
						if k == 0 || b.points[id-1].query.Face != b.points[row.ids[k-1]-1].query.Face {
							row.faces++
						}
					}
				}
			}
			at := share(first)
			variableWidths(batch, limit, share(last)-at)
			for i := range batch {
				row := &batch[i]
				b.variableEncode(row, groups[:0], t.edges[at:at+row.width])
				t.offsets[first+i] = uint32(row.width)
				at += row.width
			}
			// Mark the unused tail so a single in-place pass can close
			// gaps without retaining a second table of row addresses.
			t.offsets[last-1] |= uint32(share(last)-at) << 16
		}
		lost.Add(unsupported)
	})
	t.unsupported = int(lost.Load())
	src, dst := 0, 0
	for i, meta := range t.offsets[:n] {
		width := int(uint16(meta))
		t.offsets[i] = uint32(dst)
		if src != dst {
			copy(t.edges[dst:dst+width], t.edges[src:src+width])
		}
		dst += width
		src += width + int(meta>>16)
	}
	t.offsets[n] = uint32(dst)
	t.edges = t.edges[:dst]
}

// Each original face keeps its angular mass whenever there is a slot for
// every face. Apportion slots by sqrt(hit count) so even a small colored
// patch can retain several distinct endpoints. The selection is independent
// of lamp state and tint. The IDs within each face follow its spatial tree.
func (b *transferBuilder) variableEncode(row *variableRow, groups []transferStratum, out []transferEdge) {
	ids := row.ids[:row.n]
	if len(out) < row.faces {
		// More faces than slots. Use the control's mass-preserving tail
		// strata, where distinct faces may lose their individual signal.
		var links, weights [variableWidth]uint16
		b.stratify(ids, groups, links[:len(out)], weights[:len(out)], nil)
		for i := range out {
			out[i] = packEdge(links[i], weights[i])
		}
		return
	}
	var widths, distinct [variableWidth]int
	for i := 0; i < len(ids); {
		first := i
		face := b.points[ids[i]-1].query.Face
		for i < len(ids) && b.points[ids[i]-1].query.Face == face {
			if i == first || ids[i] != ids[i-1] {
				distinct[len(groups)]++
			}
			i++
		}
		widths[len(groups)] = 1
		groups = append(groups, transferStratum{first: uint16(first), last: uint16(i)})
	}
	for k := len(groups); k < len(out); k++ {
		best, score := 0, 0.
		for i, g := range groups {
			if widths[i] == distinct[i] {
				continue
			}
			v := float64(g.last-g.first) / float64((widths[i]+1)*(widths[i]+1))
			if v > score {
				best, score = i, v
			}
		}
		widths[best]++
	}
	for i, g := range groups {
		// Split into equal-mass intervals without breaking repeated IDs.
		// Reserve enough distinct endpoints for the remaining intervals.
		start, end, remaining := int(g.first), int(g.last), distinct[i]
		for left := widths[i]; left > 0; left-- {
			stop := start
			for {
				id := ids[stop]
				for stop < end && ids[stop] == id {
					stop++
				}
				remaining--
				if remaining == left-1 || (stop-start)*left >= end-start {
					break
				}
			}
			out[0] = packEdge(b.representative(ids[start:stop]), uint16(stop-start))
			out = out[1:]
			start = stop
		}
	}
}
