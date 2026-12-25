//go:build surfacegi

// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"errors"
	"sort"

	"kaijuengine.com/rendering/gi/charts"
)

const (
	cachePairBranch    = uint32(0x80000)
	cacheSourceBranch  = uint32(1 << 31)
	cacheSourceUnknown = ^uint32(0)
)

// Count pairs while verifying the postorder forest emitted by the chart
// builder. Only unknown may be shared. The visited bits bound both work
// and scratch even for a malicious DAG (at most 64 KiB of scratch).
func cachePairWords(r charts.CacheRegions) (int, error) {
	const limit = 1 << 18
	roots, nodes, leaves := len(r.Roots), len(r.Nodes)/5, len(r.Faces)
	if roots == 0 || roots > limit || len(r.Nodes)%5 != 0 || nodes > limit || leaves > limit {
		return 0, errors.New("invalid cache pair dimensions")
	}
	seen := make([]uint64, (nodes+leaves+63)/64)
	claim := func(i int) bool {
		bit := uint64(1) << (i % 64)
		if seen[i/64]&bit != 0 {
			return false
		}
		seen[i/64] |= bit
		return true
	}
	count, pairs := 0, 0
	var visit func(uint32, int, int, bool) bool
	visit = func(key uint32, before, depth int, second bool) bool {
		if key == cacheSourceUnknown {
			return true
		}
		count++
		if key&cacheSourceBranch == 0 {
			return key < uint32(leaves) && claim(nodes+int(key))
		}
		at := int(key &^ cacheSourceBranch)
		if depth == 16 || at >= before || at%5 != 0 || !claim(at/5) {
			return false
		}
		row := r.Nodes[at : at+5]
		for _, v := range row[:3] {
			if v&0x7f800000 == 0x7f800000 {
				return false
			}
		}
		if !second {
			pairs++
		}
		return visit(row[3], at, depth+1, !second) && visit(row[4], at, depth+1, false)
	}
	for _, key := range r.Roots {
		if !visit(key, len(r.Nodes), 0, false) {
			return 0, errors.New("invalid cache pair tree")
		}
	}
	if count != nodes+leaves {
		return 0, errors.New("unreachable cache pair records")
	}
	return 4*roots + 8*pairs + 2*(leaves+1), nil
}

// Roots address the pair and light tables in words relative to the
// respective root. Pair IDs follow root order and negative-first preorder.
// Handles 1..len(Faces) index lights directly. Zero is the unknown light.
func packCachePairs(dst []uint32, r charts.CacheRegions, order []ownershipPlacement, frozen bool) error {
	words, err := cachePairWords(r)
	if err != nil {
		return err
	}
	if len(dst) != words || len(order) == 0 || len(order) > ownershipMaxPlacements {
		return errors.New("invalid cache pair destination or placement count")
	}
	for i, o := range order {
		if o.FirstFace >= 65536 || o.FaceCount > 65536-o.FirstFace || i > 0 && (order[i-1].FirstFace >= o.FirstFace || order[i-1].FirstFace+order[i-1].FaceCount > o.FirstFace) {
			return errors.New("invalid cache pair placement range")
		}
	}
	table, lights := 4*len(r.Roots), words-2*(len(r.Faces)+1)
	clear(dst)
	if frozen {
		dst[lights], dst[lights+1] = 0x3c00, 0x3c00
	}
	for key, face := range r.Faces {
		pos := sort.Search(len(order), func(i int) bool { return order[i].FirstFace > face }) - 1
		if pos < 0 || face >= 65536 || order[pos].FaceCount != 0 && face-order[pos].FirstFace >= order[pos].FaceCount {
			return errors.New("invalid cache pair leaf placement")
		}
		if frozen {
			at := lights + 2*(key+1)
			dst[at], dst[at+1] = cacheMarker(uint32(pos), uint32(key))
		}
	}
	next := table
	var emit func(uint32) uint32
	emit = func(key uint32) uint32 {
		if key == cacheSourceUnknown {
			return 0
		}
		if key&cacheSourceBranch == 0 {
			return key + 1
		}
		first := r.Nodes[key&^cacheSourceBranch:]
		id := uint32((next - table) / 8)
		pair := dst[next : next+8]
		next += 8
		copy(pair[:3], first[:3])
		var neg, pos uint32
		if child := first[3]; child != cacheSourceUnknown && child&cacheSourceBranch != 0 {
			second := r.Nodes[child&^cacheSourceBranch:]
			copy(pair[4:7], second[:3])
			neg = emit(second[3])
			pos = emit(second[4])
		} else {
			// Both outcomes of the zero second plane select this terminal.
			neg = emit(child)
			pos = neg
		}
		pair[3] = emit(first[4]) | (neg&0x3ff)<<20
		pair[7] = pos | (neg>>10)<<20
		return cachePairBranch | id
	}
	for i, key := range r.Roots {
		at := 4 * i
		handle := emit(key)
		dst[at+3] = handle
		if handle&cachePairBranch == 0 {
			src := lights + 2*int(handle)
			dst[at], dst[at+1] = dst[src], dst[src+1]
		} else {
			dst[at], dst[at+1] = uint32(table-at), uint32(lights-at)
		}
	}
	if next != lights {
		return errors.New("cache pair table size mismatch")
	}
	return nil
}
