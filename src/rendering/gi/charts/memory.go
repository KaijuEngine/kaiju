// Copyright (c) 2015-present Brent Farris. MIT License.

package charts

import (
	"math/bits"
	"unsafe"

	"kaijuengine.com/matrix"
)

func sliceBytes[T any](s []T) int {
	var value T
	return cap(s) * int(unsafe.Sizeof(value))
}

// Bytes counts the layout's retained backing arrays, including unused
// capacity. It excludes the caller's Layout value and allocator overhead.
func (l Layout) Bytes() int {
	return sliceBytes(l.Charts) + sliceBytes(l.FaceChart)
}

// Bytes counts remapped indices and the source ID for each output vertex.
// The caller owns any vertex attributes copied using those IDs.
func (r RemapResult) Bytes() int {
	return sliceBytes(r.Indices) + sliceBytes(r.Sources)
}

// Bytes counts all retained slice payloads once per unique mesh. See
// Memory.StreamMap for the separate estimate of the mesh map itself.
func (s Stream) Bytes() int {
	n := sliceBytes(s.Words) + sliceBytes(s.Bases)
	for _, mesh := range s.Meshes {
		n += mesh.Bytes()
	}
	return n
}

// Memory describes CPU payloads in bytes for one successful Build or
// BuildCompact followed by Prepare. The arrays in Layout and Stream are
// only resident while held by the caller. No GPU copy, staging, original
// mesh data, renderer tables, contact analysis or previous generation is
// included. Estimates exclude stack, allocation rounding and garbage awaiting
// collection. They model overlap of live data, not a measured heap high water.
type Memory struct {
	// Inputs assumes owned placement and ID arrays plus one independent
	// world-position array per placement. Index slices borrow source data.
	Inputs, Layout, Stream int
	StreamMap              int // estimate, separate from Stream
	AddressWords           int // subset of Stream, before a possible GPU copy

	// Build scratch. Components includes welded IDs, parents and two map
	// estimates at the builder's capacity hints. DistinctEdges repeats the
	// estimate with every directed edge unique and one old table in flight.
	Components, DistinctEdges        int
	ChartGrowth, Projection, Packing int

	// Prepare scratch. Rectangles finishes before Corners is allocated.
	// Remapping includes Corners plus ordering, row headers and the largest
	// single mesh sort. Corners remains live during final address emission.
	Rectangles, Remapping, Corners int
}

// PreparedEstimate is the CPU footprint if all inputs and outputs are held
// together after preparation. Add only the arrays actually kept after upload
// to the renderer's persistent CPU charge.
func (m Memory) PreparedEstimate() int {
	return m.Inputs + m.Layout + m.Stream + m.StreamMap
}

// PeakEstimate takes the largest stage using the distinct-edge case.
// Charge the final layout capacity throughout Build and all remap outputs
// during the largest remap. Words is allocated only after all remaps finish.
func (m Memory) PeakEstimate() int {
	build := max(m.Components, m.DistinctEdges, m.ChartGrowth, m.Projection, m.Packing)
	prepared := m.PreparedEstimate()
	return max(m.Inputs+m.Layout+max(build, m.Rectangles),
		prepared-m.AddressWords+m.Remapping, prepared+m.Corners)
}

// Estimate map payload on the two 64-bit targets. The Go 1.27 model uses
// groups of eight slots with one control byte per slot, seven occupied on
// average, and power-of-two tables. An eight-entry small map needs just one
// group. Allow 48 bytes per map and 40 per table including its directory
// pointer. Go exposes no capacity. Hash distribution, uneven splits and
// runtime changes can move actual usage in either direction. Use only with
// the bounded inline key/value types and counts of this package.
func mapEstimate[K comparable, V any](entries int, growing bool) int {
	if entries == 0 {
		return 0
	}
	var slot struct {
		key   K
		value V
	}
	const header, table, maxSlots = 48, 40, 1024
	stride := int(unsafe.Sizeof(slot)) + 1
	if entries <= 8 {
		return header + 8*stride
	}
	slots := 8 << bits.Len(uint((entries-1)/7))
	tables := (slots + maxSlots - 1) / maxSlots
	if growing {
		slots += min(slots/2, maxSlots)
		tables++
	}
	return header + slots*stride + tables*table
}

// Memory takes the same arguments as the successful Prepare call. The
// accounting walk allocates no new geometry, hash tables or sort buffers.
func (s Stream) Memory(objects []Placement, meshIDs []uint32, layout Layout, width, height int) Memory {
	m := Memory{
		Inputs:       sliceBytes(objects) + sliceBytes(meshIDs),
		Layout:       layout.Bytes(),
		Stream:       s.Bytes(),
		StreamMap:    mapEstimate[uint32, RemapResult](len(s.Meshes), false),
		AddressWords: sliceBytes(s.Words),
	}
	// Match checkProjection's span and components' int parent indices.
	var span struct {
		face   int
		lo, hi matrix.Vec2
	}
	for _, o := range objects {
		m.Inputs += sliceBytes(o.Positions)
		faces := len(o.Indices) / 3
		parents := faces * int(unsafe.Sizeof(int(0)))
		common := parents + 4*len(o.Positions) + mapEstimate[matrix.Vec3, uint32](len(o.Positions), false)
		m.Components = max(m.Components, common+mapEstimate[[2]uint32, edge](len(o.Indices)/2, false))
		m.DistinctEdges = max(m.DistinctEdges, common+mapEstimate[[2]uint32, edge](len(o.Indices), true))
		// The previous Charts capacity is unknown. Model one additional
		// full backing array while append grows it and parents are live.
		m.ChartGrowth = max(m.ChartGrowth, parents+sliceBytes(layout.Charts))
		m.Projection = max(m.Projection, faces*int(unsafe.Sizeof(span)))
	}
	m.Packing = len(layout.Charts)*int(unsafe.Sizeof(rect{})+unsafe.Sizeof(placement{})) + 4*max(width, height)
	m.Rectangles = 4*len(layout.Charts) + 2*width
	m.Corners = 3 * len(layout.FaceChart) * int(unsafe.Sizeof(Address{}))
	// ScratchBytes already includes the exact placement grouping cost.
	// Replace its sum of sequential sort allocations by the largest one.
	total, largest := 0, 0
	for _, r := range s.Meshes {
		size := 4 * len(r.Indices)
		total += size
		largest = max(largest, size)
	}
	m.Remapping = s.ScratchBytes - m.Rectangles - total + largest
	return m
}
