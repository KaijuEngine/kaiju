package meshgi

import (
	"kaijuengine.com/matrix"
	"math/rand/v2"
	"testing"
)

// Independent high-sample test. Distinguish error from finite visible
// sampling from replacing the actual first intersection by a stored donor.
// Compare identical directions for all estimates. The walk never uses a
// solver hit, cached value, convergence indicator or guide.
func TestSplitDeep(t *testing.T) {
	names, w, c, l, cfg := experiment27(t)
	views := append(views27(c, l), view27{"turn", vec{0, c.Eye[1], -4.9}, c.Target, l.Position})
	for _, v := range views {
		eye, lamp := c, l
		eye.Eye, eye.Target, lamp.Position = v.eye, v.target, v.light
		grid := referenceGrid27(w, eye, lamp, 0)
		s := Solver{scene: w}
		type target struct{ total, first, noise scalar }
		ref := make([]target, len(grid))
		parallel(len(grid), func(i int) {
			h := grid[i].hit
			if h.Instance < 0 {
				return
			}
			rng := rand.New(rand.NewPCG(0x757e005a, uint64(i)+0xc91a))
			var halves [2]vec
			var orders [depth]scalar
			for j := range halves {
				for range 4096 {
					halves[j].AddAssign(walkEnergy(&s, h, lamp, rng, &orders))
				}
			}
			a, b := luminance(halves[0]), luminance(halves[1])
			ref[i] = target{(a + b) / 8192, orders[0] / 8192, matrix.Abs(a-b) / 8192}
		})
		for _, name := range names {
			g := NewOperator27(name, w, cfg).(splitGraph)
			if v.name == "turn" {
				g.Update(c, l, Screen{})
			} else {
				g.Update(eye, lamp, Screen{})
			}
			sites, _, _ := g.gpuGraph()
			direct := make([]vec, len(sites))
			parallel(len(sites), func(i int) { direct[i] = s.Direct(sites[i], lamp) })
			for _, taps := range []int{128, 768, 4096} {
				type observation struct{ first, stored, tail scalar }
				out := make([]observation, len(grid))
				parallel(len(grid), func(i int) {
					h := grid[i].hit
					if h.Instance < 0 {
						return
					}
					var incident, substitute, later vec
					a := h.Position.Add(h.Normal.Scale(offset))
					for k := range taps {
						q, found := w.Trace(a, direction(h.Normal, hash(uint32(i)+0x3dec4), uint32(k)), matrix.FloatMax)
						if !found {
							continue
						}
						incident.AddAssign(s.Direct(q, lamp))
						_, _, four, _ := g.Components(q)
						later.AddAssign(four)
						if id := g.gpuID(q); id != 0 {
							substitute.AddAssign(direct[id-1])
						}
					}
					scale := h.Albedo.Scale(1 / scalar(taps))
					out[i] = observation{luminance(incident.Multiply(scale)), luminance(substitute.Multiply(scale)), luminance(later.Multiply(scale))}
				})
				var first, stored, tail, full, snapped heldMetric
				for i, r := range ref {
					if grid[i].hit.Instance < 0 {
						continue
					}
					o := out[i]
					first.add(o.first, r.first, 0, false)
					stored.add(o.stored, r.first, 0, false)
					tail.add(o.tail, r.total-r.first, 0, false)
					full.add(o.first+o.tail, r.total, r.noise, false)
					snapped.add(o.stored+o.tail, r.total, 0, false)
				}
				if !(tail.ref > 0 && first.ref > 0) {
					t.Fatal("empty reference")
				}
				t.Logf("SPLITDEEP,%s,%s,%d,%.8f,%.8f,%.8f,%.8f,%.8f,%.8f,%.8f,%.8f,%.8f,%.8f,%.8f", name, v.name, taps, full.noise/full.ref, first.estimate/first.ref, first.err/first.ref, stored.estimate/stored.ref, stored.err/stored.ref, tail.estimate/tail.ref, tail.err/tail.ref, full.estimate/full.ref, full.err/full.ref, snapped.estimate/snapped.ref, snapped.err/snapped.ref)
			}
		}
	}
}
