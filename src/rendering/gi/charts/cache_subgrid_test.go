// Copyright (c) 2015-present Brent Farris. MIT License.

package charts

import (
	"math"
	"os"
	"testing"

	"kaijuengine.com/matrix"
)

// A subcell entry is a leaf, the original unknown sentinel, or the first
// node whose decision cannot be certified over the entire closed box.
// The latter remains a pointer into the existing exact FP32 tree.
func cacheSubcell(r CacheRegions, key uint32, x, y, size int) uint32 {
	for key != cacheUnknown && key&cacheBranch != 0 {
		n := r.Nodes[key&^cacheBranch:]
		a, b, c := float64(math.Float32frombits(n[0])), float64(math.Float32frombits(n[1])), float64(math.Float32frombits(n[2]))
		lo, hi := math.Inf(1), math.Inf(-1)
		for _, i := range []int{x, x + 1} {
			for _, j := range []int{y, y + 1} {
				u, v := float64(i)/float64(size), float64(j)/float64(size)
				d := a*u + b*v + c
				// Dyadic box corners are exact. Bound the two products
				// and two adds in any order, including contraction. Keep
				// a small absolute allowance for flushed denormals.
				scale := math.Abs(a*u) + math.Abs(b*v) + math.Abs(c)
				e := 8*0x1p-24*scale + 8*0x1p-126*(1+u+v)
				lo, hi = min(lo, d-e), max(hi, d+e)
			}
		}
		switch {
		case hi < 0:
			key = n[3]
		case lo > 0:
			key = n[4]
		default:
			return key
		}
	}
	return key
}

type cacheSubgrid struct {
	size int
	base []int
	keys []uint32
}

func makeCacheSubgrid(t *testing.T, r CacheRegions, axes []CacheAxes, base []int, size int) cacheSubgrid {
	g := cacheSubgrid{size: size, base: make([]int, len(r.Roots))}
	var split, leaves, unknown int
	for face, a := range axes {
		for cell := range a.Rows * a.Cols {
			at := base[face] + cell
			root := r.Roots[at]
			if root == cacheUnknown || root&cacheBranch == 0 {
				continue
			}
			split++
			g.base[at] = len(g.keys)
			for i := range size * size {
				key := cacheSubcell(r, root, cell%a.Cols*size+i%size, cell/a.Cols*size+i/size, size)
				g.keys = append(g.keys, key)
				if key == cacheUnknown {
					unknown++
				} else if key&cacheBranch == 0 {
					leaves++
				}
			}
		}
	}
	// The existing split-root word can hold the subgrid offset. The Go
	// base array is only for simultaneous comparison with the old lookup.
	t.Logf("%dx%d split roots %d entries %d (leaf %d unknown %d ambiguous %d) additional bytes R32 %d RGBA16F %d",
		size, size, split, len(g.keys), leaves, unknown, len(g.keys)-leaves-unknown, 4*len(g.keys), 8*len(g.keys))
	return g
}

type cacheSubgridCount struct {
	hits, roots, direct, directUnknown, ambiguous, outside int
	steps, remaining                                       int
}

func (s *cacheSubgridCount) check(t *testing.T, r CacheRegions, g cacheSubgrid, a CacheAxes, base int, u, v matrix.Float, expected uint32, depth int) {
	s.hits++
	s.steps += depth
	if depth == 0 {
		s.roots++
		return
	}
	// Clamped roots may see points just outside the certified box.
	// A real implementation must retain a fallback for those samples.
	if !(u >= 0 && v >= 0 && u <= matrix.Float(a.Cols) && v <= matrix.Float(a.Rows)) {
		s.outside++
		s.ambiguous++
		s.remaining += depth
		return
	}
	x := min(int(u*matrix.Float(g.size)), g.size*a.Cols-1)
	y := min(int(v*matrix.Float(g.size)), g.size*a.Rows-1)
	at := base + y/g.size*a.Cols + x/g.size
	k := g.keys[g.base[at]+y%g.size*g.size+x%g.size]
	switch {
	case k == cacheUnknown:
		s.directUnknown++
	case k&cacheBranch == 0:
		s.direct++
	default:
		s.ambiguous++
		for d := 0; k != cacheUnknown && k&cacheBranch != 0; d++ {
			if d >= depth {
				t.Fatal("subgrid increased branch depth")
			}
			n := r.Nodes[k&^cacheBranch:]
			plane := func(i int) matrix.Float { return matrix.Float(math.Float32frombits(n[i])) }
			if u*plane(0)+v*plane(1)+plane(2) < 0 {
				k = n[3]
			} else {
				k = n[4]
			}
			s.remaining++
		}
	}
	if k != expected {
		t.Fatalf("subgrid returned %d, expected %d at (%g,%g)", k, expected, u, v)
	}
}

func TestCacheSubgrid(t *testing.T) {
	dir := os.Getenv("KAIJU_GI_CHART_INPUT")
	if dir == "" || matrix.FloatBits != 32 {
		t.Skip("requires public FP32 chartcheck inputs")
	}
	for _, name := range []string{"gallery", "textured", "nocturne"} {
		t.Run(name, func(t *testing.T) {
			parts := visibleParts(t, dir, name)
			l, err := BuildCompact(parts, 512, 256, 4)
			if err != nil {
				t.Fatal(err)
			}
			r, axes, base := cacheFixture(t, parts, l)
			grids := [2]cacheSubgrid{makeCacheSubgrid(t, r, axes, base, 2), makeCacheSubgrid(t, r, axes, base, 4)}
			var totals [2][2]cacheSubgridCount
			for _, tick := range visibleTourSparse {
				probeDemand(t, parts, l, []demandView{visibleTourView(name, tick)}, func(h demandHit) {
					p := matrix.NewVec3(h.Position[0], h.Position[1], h.Position[2])
					a, b := axes[h.Face], base[h.Face]
					for projection := range totals {
						d := p.Subtract(a.Origin)
						u, v := d.Dot(a.U), d.Dot(a.V)
						if projection == 1 {
							u, v = p.Dot(a.U)-a.Origin.Dot(a.U), p.Dot(a.V)-a.Origin.Dot(a.V)
						}
						expected, depth := r.locateUV(t, a, b, u, v)
						for i, g := range grids {
							totals[projection][i].check(t, r, g, a, b, u, v, expected, depth)
						}
					}
				})
			}
			for projection, label := range []string{"relative", "affine"} {
				for i, s := range totals[projection] {
					size := grids[i].size
					split := s.hits - s.roots
					if s.hits == 0 || s.direct+s.directUnknown+s.ambiguous != split {
						t.Fatal("invalid subgrid counts", s)
					}
					t.Logf("%s %s %dx%d %d poses native %d root terminals %d split %d direct leaf %d direct unknown %d ambiguous %d (%.3f%% of split, %.3f%% of native, outside %d) branch steps %d -> %d plus %d table reads",
						name, label, size, size, len(visibleTourSparse), s.hits, s.roots, split, s.direct, s.directUnknown, s.ambiguous, 100*float64(s.ambiguous)/float64(max(1, split)), 100*float64(s.ambiguous)/float64(s.hits), s.outside, s.steps, s.remaining, split-s.outside)
				}
			}
		})
	}
}
