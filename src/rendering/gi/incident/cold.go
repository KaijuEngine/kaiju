// Copyright (c) 2015-present Brent Farris. MIT License.
package incident

import (
	"runtime"
	"slices"
	"sync"

	"kaijuengine.com/matrix"
)

// Use temporary dense windows for guided compact fields only. Limit all
// windows together to 8192 rays. Oversized proposal sets stay serial.
func coldRows(sites, directions, faces int, guided bool) int {
	if !guided || faces > 512 || sites < 512 || directions > 512 || runtime.GOMAXPROCS(0) < 2 {
		return 1
	}
	return min(64, 8192/directions)
}

// Each worker traces a strided sequence of blocks. Giving each worker two
// slots lets it start its next block while the caller selects representatives
// from the previous one. One token reserves a free slot until its rows have
// been consumed. The ready queue can hold both slots even on early return.
func (b *donorBuilder) traceBatches(verts, origins []matrix.Vec3, levels []uint8, offsets []int, sample func(int, matrix.Float, matrix.Float) matrix.Vec3, patches []areaPatch) bool {
	f := b.field
	lanes := min(3, max(1, runtime.GOMAXPROCS(0)-1))
	rows := len(f.hits) / (2 * lanes * f.directions)
	var group sync.WaitGroup
	stop := make(chan struct{})
	defer func() { close(stop); group.Wait() }()
	var free [3]chan struct{}
	var ready [3]chan bool
	for lane := range lanes {
		free[lane] = make(chan struct{}, 2)
		ready[lane] = make(chan bool, 2)
		free[lane] <- struct{}{}
		free[lane] <- struct{}{}
		group.Go(func() {
			props := make([]areaProposal, len(patches))
			window := *f
			window.cache = nil
			for block := lane; block*rows < len(origins); block += lanes {
				select {
				case <-stop:
					return
				case <-free[lane]:
				}
				lo := block * rows
				hi := min(len(origins), lo+rows)
				at := block % (2 * lanes) * rows * f.directions
				window.counts = f.counts[lo:hi]
				if f.emitted != nil {
					window.emitted = f.emitted[lo:hi]
				}
				window.hits = f.hits[at : at+rows*f.directions]
				window.sampled = f.sampled[at : at+rows*f.directions]
				// Split faces across windows without changing global face IDs or
				// per-face sample seeds. Only output indices are window-relative.
				face, exact := slices.BinarySearch(offsets, lo)
				if !exact {
					face--
				}
				for ; face < len(levels) && offsets[face] < hi; face++ {
					if !window.build(verts, origins[lo:hi], face, int(levels[face]), offsets[face]-lo, sample, patches, props, nil) {
						ready[lane] <- false
						return
					}
				}
				ready[lane] <- true
			}
		})
	}
	// Serial interning preserves the first donor in each cell, including
	// blocked candidates. Never make IDs depend on scheduler completion order.
	for block := 0; block*rows < len(origins); block++ {
		lane := block % lanes
		if !<-ready[lane] {
			return false
		}
		at := block % (2 * lanes) * rows * f.directions
		for site := block * rows; site < min(len(origins), (block+1)*rows); site++ {
			if !b.storeRow(site, f.hits[at:], f.sampled[at:]) {
				return false
			}
			at += f.directions
		}
		free[lane] <- struct{}{}
	}
	return true
}
