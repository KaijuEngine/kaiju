package meshgi

import (
	"kaijuengine.com/matrix"
	"testing"
	"time"
)

// Outgoing radiance, including receiver albedo and lamp power, without direct.
// 'four' is consumed at a donor one bounce away for a five-bounce total.
type splitTerms interface {
	Operator27
	Components(Hit) (first, tail, four vec, ok bool)
}

func (g *fixedTransport) Components(h Hit) (first, tail, four vec, ok bool) {
	total, ok := g.Lookup(h)
	first, _ = g.LookupFirst(h)
	four, _ = g.lookup(h, g.other)
	return first, total.Subtract(first), four, ok
}

type splitGraph interface {
	splitTerms
	gpuGraph() ([]Hit, []uint16, int)
	gpuID(Hit) uint16
}

// Hold visible rays fixed across candidates. This deliberately expensive
// intervention measures whether *hidden* transfer survives even if we
// could afford to evaluate first-hit direct lighting at the exact hits.
func TestSplitTerms(t *testing.T) {
	names, w, c, l, cfg := experiment27(t)
	views := append(views27(c, l), view27{"turn", vec{0, c.Eye[1], -4.9}, c.Target, l.Position})
	for _, v := range views {
		eye, lamp := c, l
		eye.Eye, eye.Target, lamp.Position = v.eye, v.target, v.light
		ref := heldReference(w, heldView{v.name, eye, lamp}, 2048)
		for _, name := range names {
			g := NewOperator27(name, w, cfg).(splitTerms)
			if v.name == "turn" {
				g.Update(c, l, Screen{})
			} else {
				g.Update(eye, lamp, Screen{})
			}
			const taps = 768
			type sample struct {
				f, b, x, y   scalar
				miss, absent int
			}
			samples := make([]sample, len(ref))
			s := Solver{scene: w}
			start := time.Now()
			parallel(len(ref), func(i int) {
				h := ref[i].hit
				if h.Instance < 0 {
					return
				}
				r := &samples[i]
				f, b, _, ok := g.Components(h)
				if !ok {
					r.absent = 1
				}
				r.f, r.b = luminance(f), luminance(b)
				a := h.Position.Add(h.Normal.Scale(offset))
				var sum, ind vec
				for k := range taps {
					q, found := w.Trace(a, direction(h.Normal, hash(uint32(i)+0x4e61), uint32(k)), matrix.FloatMax)
					if !found {
						continue
					}
					sum.AddAssign(s.Direct(q, lamp))
					_, _, four, valid := g.Components(q)
					if !valid {
						r.miss++
						continue
					}
					ind.AddAssign(four)
				}
				scale := h.Albedo.Scale(1.0 / taps)
				r.x = luminance(sum.Multiply(scale))
				r.y = luminance(ind.Multiply(scale))
			})
			elapsed := ms(time.Since(start))
			var f, b, x, y, replace, full heldMetric
			var missing, absent, n int
			for i, p := range ref {
				if p.hit.Instance < 0 {
					continue
				}
				r := samples[i]
				n++
				missing += r.miss
				absent += r.absent
				target := luminance(p.total)
				f.add(r.f, p.first, 0, false)
				b.add(r.b, target-p.first, 0, false)
				x.add(r.x, p.first, 0, false)
				y.add(r.y, target-p.first, 0, false)
				replace.add(r.x+r.b, target, 0, false)
				full.add(r.x+r.y, target, 0, false)
			}
			if !(b.ref > 0 && f.ref > 0) {
				t.Fatal("empty reference")
			}
			t.Logf("TERMS,%s,%s,%d,%d,%d,%.6f,%.8f,%.8f,%.8f,%.8f,%.8f,%.8f,%.8f,%.8f,%.8f,%.8f,%.8f,%.8f", name, v.name, n, absent, missing, elapsed, f.estimate/f.ref, f.err/f.ref, b.estimate/b.ref, b.err/b.ref, x.estimate/x.ref, x.err/x.ref, y.estimate/y.ref, y.err/y.ref, replace.estimate/replace.ref, replace.err/replace.ref, full.estimate/full.ref, full.err/full.ref)
		}
	}
}
