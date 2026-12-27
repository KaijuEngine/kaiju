// Copyright (c) 2015-present Brent Farris. MIT License.

package terrainvt

import (
	"cmp"
	"math/bits"
	"slices"

	"kaijuengine.com/matrix"
)

// The directory covers the whole volume. It stores a direct coarse mapping
// until a finer tile becomes resident, then points at a packed leaf containing
// mappings for that region only. The shader follows at most one extra pointer.
type adaptiveTable struct {
	side, shift, size, capacity, columns int
	header                               byte
	bins                                 [][]sourceIndex
	dirty                                []bool
	region                               []int // directory index -> one-based allocation number
	active                               []regionSlot
	pending                              map[pageAddress]uint8
	rank                                 []uint8
	demand                               []int
	frame                                uint64
}

type pageAddress struct{ mip, x, z int }
type regionSlot struct {
	key, base int
	touched   uint64
}

func newAdaptiveTable(n, pool int) *adaptiveTable {
	// Leave the six coarsest levels contiguous for low-mip bakes.
	size := min(8, max(2, n/32))
	side := n / size
	count := side * side
	capacity := min(count, pool*pool)
	return &adaptiveTable{
		side: side, shift: bits.Len(uint(size)) - 1, size: size, capacity: capacity,
		columns: max(side/size, min(side, pool)), header: byte(240 + bits.Len(uint(n)) - 1),
		bins: make([][]sourceIndex, count), dirty: make([]bool, count),
		region: make([]int, count), rank: make([]uint8, count), pending: make(map[pageAddress]uint8),
	}
}

func (a *adaptiveTable) dimensions() (int, int) {
	return max(8, a.columns*a.size), a.side + a.size*((a.capacity+a.columns-1)/a.columns)
}

func (a *adaptiveTable) removeWriter(key uint64, regions []int) {
	for _, id := range regions {
		a.bins[id] = slices.DeleteFunc(a.bins[id], func(r sourceIndex) bool { return r.writer == key })
		a.dirty[id] = true
	}
}

func (a *adaptiveTable) bin(id int, r sourceIndex, w *writerBin) {
	bin := a.bins[id]
	if len(bin) == 0 || bin[len(bin)-1].writer != r.writer {
		w.regions = append(w.regions, id)
		a.dirty[id] = true
	}
	a.bins[id] = append(bin, r)
}

func (a *adaptiveTable) request(mip, x, z int, priority uint8) bool {
	k := pageAddress{mip, x, z}
	if a.pending[k] >= priority {
		return false
	}
	a.pending[k] = priority
	return true
}

func (a *adaptiveTable) directory(p pageAddress) int {
	s := a.shift - p.mip
	return (p.z>>s)*a.side + (p.x >> s)
}

// Each packed region stores all fine levels consecutively, finest first.
func (a *adaptiveTable) offset(mip int) int {
	return (a.size*a.size - (a.size * a.size >> (2 * mip))) * 4 / 3
}

func (a *adaptiveTable) prepare(c *Cache, eye matrix.Vec3, budget int) {
	s := &c.stats
	s.RegionEvictions = 0
	a.frame++
	// Update edited regions even when no uploads are allowed. A stale
	// slot must stop being visible as soon as its writer is removed.
	for _, r := range a.active {
		if a.dirty[r.key] {
			a.rebuild(c, r)
		}
	}
	if budget <= 0 {
		clear(a.pending)
		return
	}
	if s.FeedbackRequests == 0 && c.feedbackHold > 0 && c.ordered && c.lastEye == eye {
		// Protect the regions referenced by feedback until the next fence.
		// Do this before allocation can recycle their local page indices.
		for id, priority := range c.lastRequests {
			if priority == 2 && c.pages[id].mip < a.shift {
				p := &c.pages[id]
				a.request(p.mip, p.x, p.z, priority)
			}
		}
	} else if len(a.pending) == 0 && s.FeedbackRequests == 0 {
		c.Request(eye)
	}
	clear(a.rank)
	a.demand = a.demand[:0]
	for p, priority := range a.pending {
		key := a.directory(p)
		if len(a.bins[key]) == 0 {
			continue
		}
		if a.rank[key] == 0 {
			a.demand = append(a.demand, key)
		}
		a.rank[key] = max(a.rank[key], priority)
	}
	// Keep the most important visible regions when oversubscribed. Stable
	// tie-breaking prevents churn due to unordered feedback packets.
	x, z := c.grid(eye)
	distance := func(key int) float64 {
		dx, dz := float64((key%a.side)*a.size+a.size/2)-x, float64((key/a.side)*a.size+a.size/2)-z
		return dx*dx + dz*dz
	}
	slices.SortFunc(a.demand, func(i, j int) int {
		return cmp.Or(cmp.Compare(a.rank[j], a.rank[i]), cmp.Compare(distance(i), distance(j)), cmp.Compare(i, j))
	})
	visible := a.demand[:min(len(a.demand), a.capacity)]
	for _, key := range visible {
		if region := a.region[key]; region > 0 {
			a.active[region-1].touched = a.frame
		}
	}
	// A large feedback burst should not allocate and bin hundreds of regions
	// before the first upload. Only admit as many as this update can refine.
	for _, key := range visible {
		if a.region[key] != 0 {
			continue
		}
		if budget == 0 {
			break
		}
		budget--
		i := len(a.active)
		if i < a.capacity {
			base, count := len(c.pages), a.offset(a.shift)
			c.pages = append(c.pages, make([]virtualPage, count)...)
			c.requests = append(c.requests, make([]uint8, count)...)
			c.lastRequests = append(c.lastRequests, make([]uint8, count)...)
			a.active = append(a.active, regionSlot{base: base})
		} else {
			i = 0
			for j, r := range a.active {
				if r.touched < a.active[i].touched {
					i = j
				}
			}
			a.region[a.active[i].key] = 0
			s.RegionEvictions++
		}
		a.active[i].key, a.active[i].touched = key, a.frame
		a.region[key] = i + 1
		a.rebuild(c, a.active[i])
	}
	s.Regions = len(a.active)
	for p, priority := range a.pending {
		id := a.region[a.directory(p)]
		if id == 0 {
			continue
		}
		n := a.size >> p.mip
		c.requests[a.active[id-1].base+a.offset(p.mip)+(p.z%n)*n+p.x%n] = priority
	}
	clear(a.pending)
}

func (a *adaptiveTable) rebuild(c *Cache, r regionSlot) {
	a.dirty[r.key] = false
	refs := a.bins[r.key]
	slices.SortFunc(refs, func(i, j sourceIndex) int {
		return cmp.Or(cmp.Compare(i.writer, j.writer), cmp.Compare(i.triangle, j.triangle))
	})
	gutter := float64(c.config.Border) / float64(c.config.TileSize)
	for mip := range a.shift {
		n, base := a.size>>mip, r.base+a.offset(mip)
		x0, z0 := (r.key%a.side)*n, (r.key/a.side)*n
		for i := range n * n {
			c.invalidate(base + i)
			p := &c.pages[base+i]
			*p = virtualPage{x: x0 + i%n, z: z0 + i/n, mip: mip, refs: p.refs[:0]}
		}
		scale := float64(int(1) << mip)
		limit := c.config.VirtualSide >> mip
		for _, ref := range refs {
			w := c.sources[ref.writer]
			if mip >= w.levels {
				continue
			}
			t := &w.triangles[ref.triangle]
			ax, az := c.grid(t.P[0])
			bx, bz := c.grid(t.P[1])
			dx, dz := c.grid(t.P[2])
			ax, az, bx, bz, dx, dz = ax/scale, az/scale, bx/scale, bz/scale, dx/scale, dz/scale
			left, right := max(x0, pageFloor(min(ax, bx, dx)-gutter, limit)), min(x0+n-1, pageFloor(max(ax, bx, dx)+gutter, limit))
			top, bottom := max(z0, pageFloor(min(az, bz, dz)-gutter, limit)), min(z0+n-1, pageFloor(max(az, bz, dz)+gutter, limit))
			for z := top; z <= bottom; z++ {
				for x := left; x <= right; x++ {
					cx, cz := float64(x)+.5, float64(z)+.5
					if outsideEdge(cx, cz, ax, az, bx, bz, gutter) || outsideEdge(cx, cz, bx, bz, dx, dz, gutter) || outsideEdge(cx, cz, dx, dz, ax, az, gutter) {
						continue
					}
					p := &c.pages[base+(z-z0)*n+x-x0]
					p.refs = append(p.refs, ref)
				}
			}
		}
	}
}

func (a *adaptiveTable) mapTable(c *Cache) {
	width, pool := c.Table.Rect.Dx(), c.config.PhysicalSide
	stamp := func(p *virtualPage, x, z, size int) {
		entry := [4]byte{byte((p.slot - 1) % pool), byte((p.slot - 1) / pool), 255, 255 - byte(p.mip)}
		for j := z; j < z+size; j++ {
			for i := x; i < x+size; i++ {
				copy(c.next[(j*width+i)*4:], entry[:])
			}
		}
	}
	// Draw coarsest to finest in the directory. Every new leaf starts as
	// a copy of that inherited mapping, preventing holes on partial updates.
	for i := c.levels[len(c.levels)-1]; i >= 0; i-- {
		p := &c.pages[i]
		if p.slot == 0 {
			continue
		}
		size := 1 << (p.mip - a.shift)
		stamp(p, p.x*size, p.z*size, size)
	}
	for i, r := range a.active {
		x, z := (i%a.columns)*a.size, a.side+(i/a.columns)*a.size
		at := ((r.key/a.side)*width + r.key%a.side) * 4
		entry := c.next[at : at+4]
		indirect := false
		for j := r.base + a.offset(a.shift) - 1; j >= r.base; j-- {
			p := &c.pages[j]
			if p.slot == 0 {
				continue
			}
			if !indirect {
				for row := range a.size {
					for col := range a.size {
						copy(c.next[((z+row)*width+x+col)*4:], entry)
					}
				}
				entry[0], entry[1], entry[2], entry[3] = byte(x/a.size), byte(z/a.size), 254, 255
				indirect = true
			}
			size := 1 << p.mip
			stamp(p, x+(p.x*size)%a.size, z+(p.z*size)%a.size, size)
		}
	}
}
