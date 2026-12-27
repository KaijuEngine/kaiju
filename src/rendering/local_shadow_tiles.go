// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"math/bits"
	"slices"
)

const (
	localShadowCellSize = 64
	localShadowCells    = localShadowAtlasSize / localShadowCellSize
)

// One bit per minimum-size cell. All square tiles are power-of-two aligned,
// so shrinking a tile in place always leaves room for neighboring faces.
type localShadowTiles [localShadowCells]uint64

func localShadowXY(tile int) (int, int) {
	return tile % localShadowCells * localShadowCellSize, tile / localShadowCells * localShadowCellSize
}

func (t *localShadowTiles) find(size int) int {
	n := size / localShadowCellSize
	for y := 0; y < localShadowCells; y += n {
		var occupied uint64
		for _, row := range t[y : y+n] {
			occupied |= row
		}
		if occupied == ^uint64(0) {
			continue
		}
		// Keep a start bit only where the next n columns are all free.
		free := ^occupied
		for w := 1; w < n; w *= 2 {
			free &= free >> w
		}
		aligned := ^uint64(0) / ((1 << n) - 1)
		if avail := free & aligned; avail != 0 {
			return y*localShadowCells + bits.TrailingZeros64(avail)
		}
	}
	return -1
}

func (t *localShadowTiles) occupy(tile, size int) {
	n, x, y := size/localShadowCellSize, tile%localShadowCells, tile/localShadowCells
	mask := uint64((1<<n)-1) << x
	for j := range n {
		t[y+j] |= mask
	}
}

func (t *localShadowTiles) release(tile, size int) {
	n, x, y := size/localShadowCellSize, tile%localShadowCells, tile/localShadowCells
	mask := uint64((1<<n)-1) << x
	for j := range n {
		t[y+j] &^= mask
	}
}

func (a *localShadowAtlas) redraw(f *localShadowFace, tile, size int) {
	var damage localShadowRect
	if f.tile != tile || f.size != size {
		if f.tile >= 0 {
			a.tiles.release(f.tile, f.size)
		}
		if f.size != size {
			f.matrix = f.projection.clip(f.key.side, size)
		}
		a.tiles.occupy(tile, size)
		f.tile, f.size = tile, size
	} else if f.valid {
		damage = f.damage
	}
	f.wait, f.valid, f.damage = 0, true, localShadowRect{}
	x, y := localShadowXY(tile)
	a.draws = append(a.draws, localShadowDraw{f.matrix, x, y, size, f.offset, damage})
}

func (a *localShadowAtlas) evict(v *localShadowFace) int {
	tile := v.tile
	a.tiles.release(tile, v.size)
	v.tile, v.valid, v.damage = -1, false, localShadowRect{}
	a.stats.Evictions++
	return tile
}

func (a *localShadowAtlas) schedule() {
	overCapacity := a.stats.Faces > localShadowCells*localShadowCells
	if len(a.pending) > a.stats.Budget || overCapacity {
		slices.SortFunc(a.pending, localShadowOrder)
	}
	// Residents contains only possible split/upgrade candidates, plus
	// eviction candidates if even the smallest tiles do not all fit.
	slices.SortFunc(a.residents, localShadowOrder)
	victims := a.residents
	tail := len(a.pending) - 1
	for index, f := range a.pending {
		if len(a.draws) >= a.stats.Budget {
			return
		}
		if f.tile >= 0 {
			a.redraw(f, f.tile, min(f.size, a.tile))
			continue
		}
		// Try smaller sizes too: several free cells might not form one
		// aligned square when the set of visible lights is changing.
		size := a.tile
		tile := a.tiles.find(size)
		for tile < 0 && size > localShadowCellSize {
			size /= 2
			tile = a.tiles.find(size)
		}
		if tile < 0 && overCapacity {
			// Continuous motion can leave no clean residents. Consider the
			// lowest-ranked dirty owner too, but never reclaim a tile whose
			// draw was already scheduled. Both lists are sorted best first.
			for tail > index && a.pending[tail].tile < 0 {
				tail--
			}
			if tail > index {
				v := a.pending[tail]
				if len(victims) == 0 || localShadowOrder(v, victims[len(victims)-1]) > 0 {
					tile = a.evict(v)
					tail--
				}
			}
		}
		if tile < 0 {
			// Split an old large tile first. Its previous owner gets a
			// fresh smaller map in the same submission and never goes dark.
			for len(victims) > 0 {
				i := len(victims) - 1
				v := victims[i]
				victims = victims[:i]
				if v.size > localShadowCellSize {
					a.redraw(v, v.tile, v.size/2)
					if len(a.draws) >= a.stats.Budget {
						return
					}
					size = v.size
					tile = a.tiles.find(size)
					break
				}
				if localShadowOrder(f, v) < 0 {
					tile = a.evict(v)
					break
				}
			}
		}
		if tile >= 0 {
			a.redraw(f, tile, size)
		}
	}
	// Refine only with spare work and space. Do not displace an existing
	// tile or move a face a second time while this frame is being recorded.
	if overCapacity {
		return
	}
	for _, v := range victims {
		if len(a.draws) >= a.stats.Budget {
			return
		}
		if v.size >= a.tile {
			continue
		}
		tile := a.tiles.find(a.tile)
		if tile < 0 {
			return
		}
		a.redraw(v, tile, a.tile)
	}
}
