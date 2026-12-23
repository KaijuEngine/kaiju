package meshgi

import (
	"kaijuengine.com/matrix"
	"testing"
	"time"
)

// Replace only the first lighting operator with fresh cosine gathers at
// fixed sites. The later bounces, receiver distribution and display filter
// are identical. This is a sensitivity test, not an interactive candidate.
func TestFirstCeiling(t *testing.T) {
	names, w, c, l, cfg := experiment27(t)
	views := append(views27(c, l), view27{"turn", vec{0, c.Eye[1], -4.9}, c.Target, l.Position})
	grids := make(map[string][]heldPoint)
	for _, v := range views {
		eye, lamp := c, l
		eye.Eye, eye.Target, lamp.Position = v.eye, v.target, v.light
		for _, p := range heldReference(w, heldView{v.name, eye, lamp}, 2048) {
			if p.hit.Instance >= 0 {
				grids[v.name] = append(grids[v.name], p)
			}
		}
	}
	for _, mode := range names {
		for _, v := range views[:4] {
			eye, lamp := c, l
			eye.Eye, eye.Target, lamp.Position = v.eye, v.target, v.light
			g := NewOperator27(mode, w, cfg).(*fixedTransport)
			st := g.Update(eye, lamp, Screen{})
			measure := func(tag string) {
				measureHeld(t, g, tag, v.name, grids[v.name])
				if v.name == "gallery" {
					measureHeld(t, g, tag, "turn", grids["turn"])
				}
			}
			measure(mode)
			solver := Solver{scene: w}
			lamp.Power = vec{1, 1, 1}
			const taps = 768
			start := time.Now()
			parallel(len(g.sites), func(i int) {
				h := g.sites[i]
				var sum vec
				a := h.Position.Add(h.Normal.Scale(offset))
				for k := range taps {
					q, ok := w.Trace(a, direction(h.Normal, hash(uint32(i)+0x1f3267), uint32(k)), matrix.FloatMax)
					if ok {
						sum.AddAssign(solver.Direct(q, lamp))
					}
				}
				g.first[i] = sum.Scale(1.0 / taps)
			})
			g.propagate(&Stats{})
			t.Logf("CEILING,%s,%s,%d,%d,%d,%.6f", mode, v.name, len(g.sites), st.Unmapped, len(g.sites)*taps, ms(time.Since(start)))
			measure(mode + "exact")
		}
	}
}
