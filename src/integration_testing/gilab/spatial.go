package gilab

import (
	"time"

	"kaijuengine.com/matrix"
)

// Two independent resolutions. A group outside the sampled view can share
// one physical donor. Visible tiles retain their own histories, but a
// smooth block refreshes only one of its four phases on each update.
type spatialCache struct {
	donor          []int32
	tiles          []spatialTile
	reused, merged int
	refreshUntil   int
}

type spatialTile struct {
	first  uint32 // sequence start of the most recent batch
	period uint8
	work   directWork
}

func (c *surfaceCache) sampledTiles() int {
	if c.spatial != nil {
		return c.gathered - c.spatial.reused
	}
	return c.gathered
}

func (c *surfaceCache) enableSpatial(s *solution) {
	c.initSpatial(s, true)
}

func (c *surfaceCache) initSpatial(s *solution, packed bool) {
	start := time.Now()
	if packed {
		s.transport.accel.enableSIMD()
	}
	if c.adaptive == nil {
		c.enableAdaptive()
	}
	c.spatial = &spatialCache{
		donor: make([]int32, s.count),
		tiles: make([]spatialTile, cap(c.slots)),
	}
	c.spatial.mapDonors(s, c.seen)
	s.buildTime += time.Since(start)
}

// Change addressing only during discovery. Never merge across a face
// boundary, a covered center or a single visible member. The representative
// is a real patch, so the transition back to fine resolution keeps its data.
func (a *spatialCache) mapDonors(s *solution, seen []bool) {
	a.merged = 0
	for _, f := range s.faces {
		for y := 0; y < f.rows; y += 2 {
			for x := 0; x < f.cols; x += 2 {
				var ids [4]int
				n := 0
				merge := true
				for dy := range min(2, f.rows-y) {
					for dx := range min(2, f.cols-x) {
						i := f.index(x+dx, y+dy)
						ids[n] = i
						n++
						merge = merge && !seen[i] && !s.covered[i]
						a.donor[i] = int32(i)
					}
				}
				if merge && n > 1 {
					// Distribute representatives across corners to avoid
					// shifting an entire wall toward the same side.
					rep := ids[(x/2+3*y/2)%n]
					for _, id := range ids[:n] {
						a.donor[id] = int32(rep)
					}
					a.merged += n - 1
				}
			}
		}
	}
}

// A randomly translated two-dimensional R2 sequence continues across
// batch-size changes and skipped frames. The multipliers approximate the
// reciprocals of the plastic constant and its square in turns modulo 2^32.
func spatialDirection(f face, id int, sample uint32) vec {
	r := rng(uint32(id+1) * 2654435769)
	r.next()
	u := uint32(r) + sample*0xc13fa9a9
	r.next()
	v := uint32(r) + sample*0x91e10da5
	return hemisphere(f, scalar(u>>8)/16777216, scalar(v>>8)/16777216)
}

// Classify from the previous *resolved* image, never the current gather.
// Contrast is compared to both a dark-room floor and local brightness.
// Stagger classifications so movement doesn't trigger a global scan.
func (a *spatialCache) refresh(c *surfaceCache, s *solution, i, picked int) bool {
	p := &c.slots[i]
	t := &a.tiles[i]
	t.first += uint32(c.adaptive.tiles[i].rays)
	if c.frame <= a.refreshUntil || p.age < 8 || p.id == picked || c.raw {
		t.period = 1
		return true
	}
	f := &s.faces[s.origins[p.id].face]
	x, y := (p.id-f.base)%f.cols, (p.id-f.base)/f.cols
	if (c.frame+p.id)%8 == 0 || p.age == 8 {
		t.period = 4
		if c.seen[p.id] {
			l := &s.values[p.id]
			mean := luminance(l.sum(bounces, false).Subtract(l[0]))
			tolerance := scalar(.002) + .12*mean
			// Don't thin a noisy receiver just because its neighbors
			// have the same average. Follow the measured uncertainty.
			stats := &c.adaptive.tiles[i]
			if stats.variance > tolerance*tolerance*stats.weight[1] {
				t.period = 2
			}
			for _, j := range [4]int{f.index(x-1, y), f.index(x+1, y), f.index(x, y-1), f.index(x, y+1)} {
				if j == p.id || c.lookup[j] == 0 {
					t.period = min(t.period, 2)
					continue
				}
				q := &s.values[j]
				d := matrix.Abs(luminance(q.sum(bounces, false).Subtract(q[0])) - mean)
				if d > 2*tolerance {
					t.period = 1
					break
				}
				if d > tolerance {
					t.period = 2
				}
			}
		}
	}
	phase := (x+y)&1 | ((y & 1) << 1)
	return (c.frame+phase)%int(t.period) == 0
}
