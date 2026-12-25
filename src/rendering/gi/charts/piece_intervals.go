// Copyright (c) 2015-present Brent Farris. MIT License.
package charts

import (
	"errors"
	"math"

	"kaijuengine.com/rendering/gi/incident"
)

// Donor bisections enumerate consecutive areas on each original face.
// Split on every occluded member, primitive change and 64-panel limit.
// Prefix differences then reconstruct an average without crossing a gap.
func encodeIntervalRow(w []float64, panels []packetPanel, dst []uint32) error {
	at := 0
	for start := 0; start < len(w); {
		if w[start] <= 0 {
			start++
			continue
		}
		total := w[start]
		j := start + 1
		for ; j < len(w) && j < start+64 && panels[j].face == panels[start].face && w[j] > 0; j++ {
			total += w[j]
		}
		if v := intervalWord(start, j-start, total); v != 0 {
			if at >= len(dst) {
				return errors.New("charts: interval row exceeds scratch capacity")
			}
			dst[at] = v
			at++
		}
		start = j
	}
	return nil
}

// Positive 5:7 floating point mass, always rounded toward black.
func intervalWord(start, count int, w float64) uint32 {
	w = min(w, 1)
	var bits uint32
	if w >= 0x1p-30 {
		m, e := math.Frexp(w)
		bits = uint32(e+30)<<7 | (uint32(m*256) - 128)
	} else {
		bits = uint32(math.Ldexp(w, 37))
	}
	if bits == 0 {
		return 0
	}
	return uint32(start) | uint32(count-1)<<14 | bits<<20
}

const (
	MaxIntervalWords = 5250000
	MaxFluxWords     = 6000000
	IntervalPageRows = 256
	intervalStride   = 512
)

func BuildIntervalRows(parts []Placement, l Layout, a *PieceAtlas, basis []incident.SurfaceQuery, progress func(int)) ([]uint32, []uint32, error) {
	return flatIntervalRows(parts, l, a, basis, progress, intervalStride, intervalRows)
}

// BuildDeviceIntervalRows trades half the batch height for twice the
// per-row capacity. The packed format and total word limit are unchanged.
func BuildDeviceIntervalRows(parts []Placement, l Layout, a *PieceAtlas, basis []incident.SurfaceQuery, progress func(int)) ([]uint32, []uint32, error) {
	return flatIntervalRows(parts, l, a, basis, progress, 1024, intervalRows)
}

// BuildFluxRows refines lit and dark subranges using only geometric mass.
// The actual illumination is supplied later by the graphics queue.
func BuildFluxRows(parts []Placement, l Layout, a *PieceAtlas, basis []incident.SurfaceQuery, progress func(int)) ([]uint32, []uint32, error) {
	return flatIntervalRows(parts, l, a, basis, progress, 1024, fluxRows)
}

func flatIntervalRows(parts []Placement, l Layout, a *PieceAtlas, basis []incident.SurfaceQuery, progress func(int), stride int, mode panelMode) ([]uint32, []uint32, error) {
	offsets, pages, err := buildIntervals(parts, l, a, basis, progress, false, stride, mode)
	if err != nil {
		return nil, nil, err
	}
	return offsets, pages[0], nil
}

// BuildIntervalPages preserves BuildIntervalRows' absolute word offsets.
// Each page owns exactly the words for IntervalPageRows consecutive rows
// (fewer on the last page). Empty pages retain their position.
func BuildIntervalPages(parts []Placement, l Layout, a *PieceAtlas, basis []incident.SurfaceQuery, progress func(int)) ([]uint32, [][]uint32, error) {
	return buildIntervals(parts, l, a, basis, progress, true, intervalStride, intervalRows)
}

// The first offset already holds the absolute end of the previous batch.
func intervalBatchOffsets(offsets, rows []uint32, limit uint32) error {
	stride := len(rows) / (len(offsets) - 1)
	for i := range len(offsets) - 1 {
		row := rows[i*stride : (i+1)*stride]
		n := 0
		for n < len(row) && row[n] != 0 {
			n++
		}
		if uint64(offsets[i])+uint64(n) > uint64(limit) {
			return errors.New("charts: total interval capacity exceeded")
		}
		offsets[i+1] = offsets[i] + uint32(n)
	}
	return nil
}

func buildIntervals(parts []Placement, l Layout, a *PieceAtlas, basis []incident.SurfaceQuery, progress func(int), paged bool, stride int, mode panelMode) ([]uint32, [][]uint32, error) {
	if a == nil || len(a.Queries) > 40000 {
		return nil, nil, errors.New("charts: interval capacity exceeded")
	}
	offsets := make([]uint32, len(a.Queries)+1)
	limit := MaxIntervalWords
	if mode == fluxRows {
		limit = MaxFluxWords
	}
	var pages [][]uint32
	if paged {
		pages = make([][]uint32, (len(a.Queries)+IntervalPageRows-1)/IntervalPageRows)
	} else {
		pages = [][]uint32{make([]uint32, 0, limit)}
	}
	err := writePanelBatches(parts, l, a, basis, stride, mode, func(first int, rows []uint32) error {
		end := first + len(rows)/stride
		if err := intervalBatchOffsets(offsets[first:end+1], rows, uint32(limit)); err != nil {
			return err
		}
		page := 0
		if paged {
			if first%IntervalPageRows != 0 || end != min(first+IntervalPageRows, len(a.Queries)) {
				return errors.New("charts: misaligned interval batch")
			}
			page = first / IntervalPageRows
			pages[page] = make([]uint32, 0, offsets[end]-offsets[first])
		}
		dst := pages[page]
		for i := first; i < end; i++ {
			start := (i - first) * stride
			n := int(offsets[i+1] - offsets[i])
			dst = append(dst, rows[start:start+n]...)
		}
		pages[page] = dst
		if progress != nil {
			progress(end)
		}
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	return offsets, pages, nil
}
