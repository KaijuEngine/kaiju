//go:build gireference && surfacegi && !android

// Copyright (c) 2015-present Brent Farris. MIT License.
package charts

import (
	"math"
	"os"
	"testing"

	"kaijuengine.com/matrix"
)

// Resolve coverage on the original projected faces independently from
// the GPU interpolant. Report which visible parts have a guarded address.
func TestFragmentCoverage(t *testing.T) {
	path := os.Getenv("KAIJU_GI_TEXTURED_INTERVAL")
	if path == "" || os.Getenv("KAIJU_GI_FLUX") != "6" {
		t.Skip("requires saved ring data")
	}
	x := newTexturedIntervalFixture(t)
	x.read(t, path)
	l, err := BuildCompact(x.parts, 512, 256, 4)
	if err != nil {
		t.Fatal(err)
	}
	geo, err := contactGeometry(x.parts, l)
	if err != nil {
		t.Fatal(err)
	}
	// A centre ray can disagree with the raster owner near a shared edge.
	for _, p := range []struct{ tick, x, y, raster, rayFace int }{
		{13, 895, 644, 7, 7}, {361, 878, 638, 7, 7},
		{241, 471, 682, 6, 56}, {241, 630, 661, 6, 39},
		{214, 800, 59, 29, 29},
	} {
		v := visibleTourView("textured", p.tick)
		ray := v.ray(p.x, p.y)
		hit := func(u, w float64) (int, matrix.Vec3) {
			r := ray.Add(v.right.Scale(u / v.focal)).Add(v.down.Scale(w / v.focal))
			best, f := v.far, -1
			for i, g := range geo {
				q := exteriorFace(g)
				a, b, c := q[0].Subtract(v.origin), q[1].Subtract(v.origin), q[2].Subtract(v.origin)
				n := b.Subtract(a).Cross(c.Subtract(a))
				if n.Dot(r) >= 0 || a.Cross(b).Dot(r) > 0 || b.Cross(c).Dot(r) > 0 || c.Cross(a).Dot(r) > 0 {
					continue
				}
				d := a.Dot(n) / r.Dot(n)
				if d >= v.near && d < best {
					best, f = d, i
				}
			}
			return f, bandVec(v.origin.Add(r.Scale(best)))
		}
		owner := func(f int, q matrix.Vec3) uint32 {
			if f < 0 {
				return cacheUnknown
			}
			return x.a.owner(uint32(f), q, nil)
		}
		centre, q := hit(0, 0)
		if centre != p.rayFace {
			t.Errorf("%v centre ray hit %d, want %d", p, centre, p.rayFace)
		}
		t.Logf("%v centre=%d pos=%.9g key=%d", p, centre, q, owner(centre, q))
		for _, r := range []float64{1. / 512, 1. / 64, 1. / 16, 1. / 4} {
			type pair struct {
				face int
				key  uint32
			}
			bins := make(map[pair]int)
			var visible, valid int
			for i := range 16 {
				s, c := math.Sincos(math.Pi * float64(i) / 8)
				f, pos := hit(r*s, r*c)
				k := owner(f, pos)
				bins[pair{f, k}]++
				if f == p.raster {
					visible++
					if k != cacheUnknown && x.a.Rects[k].W != 0 {
						valid++
					}
				}
			}
			t.Logf(" r=%.7f visible=%d guarded=%d keys=%v", r, visible, valid, bins)
		}
	}
}
