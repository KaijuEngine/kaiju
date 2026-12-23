package meshgi

import (
	"testing"
	"time"

	"kaijuengine.com/matrix"
)

// Diagnostic, never feeds back into the cache. Compare only the first
// term at visible hits, then also change where we fetch the later terms.
// A miss contributes zero for the missing term, never for known terms.
func TestVisibleFirst(t *testing.T) {
	names, w, c, l, cfg := experiment27(t)
	views := append(views27(c, l), view27{"turn", vec{0, c.Eye[1], -4.9}, c.Target, l.Position})
	for _, v := range views {
		eye, lamp := c, l
		eye.Eye, eye.Target, lamp.Position = v.eye, v.target, v.light
		ref := heldReference(w, heldView{v.name, eye, lamp}, 2048)
		for _, mode := range names {
			g := NewOperator27(mode, w, cfg).(*fixedTransport)
			if v.name == "turn" {
				g.Update(c, l, Screen{})
			} else {
				g.Update(eye, lamp, Screen{})
			}
			s := Solver{scene: w}
			const taps = 768
			type measures struct {
				first, changed, gather scalar
				missing                int
			}
			result := make([]measures, len(ref))
			start := time.Now()
			parallel(len(ref), func(i int) {
				h := ref[i].hit
				if h.Instance < 0 {
					return
				}
				cached, _ := g.Lookup(h)
				initial, _ := g.LookupFirst(h)
				var sum, tail vec
				a := h.Position.Add(h.Normal.Scale(offset))
				for k := range taps {
					q, ok := w.Trace(a, direction(h.Normal, hash(uint32(i)+0x4e61), uint32(k)), matrix.FloatMax)
					if !ok {
						continue
					}
					sum.AddAssign(s.Direct(q, lamp))
					// With depth five the penultimate substitution still holds
					// four terms. Starting at the next hit consumes exactly four.
					b, valid := g.lookup(q, g.other)
					if !valid {
						result[i].missing++
					}
					tail.AddAssign(b)
				}
				scale := h.Albedo.Scale(1.0 / taps)
				result[i].first = luminance(sum.Multiply(scale))
				result[i].changed = result[i].first + luminance(cached.Subtract(initial))
				result[i].gather = result[i].first + luminance(tail.Multiply(scale))
			})
			elapsed := ms(time.Since(start))
			var first, changed, gather heldMetric
			var underlying, stored, err scalar
			hits, miss := 0, 0
			for i, p := range ref {
				if p.hit.Instance < 0 {
					continue
				}
				hits++
				miss += result[i].missing
				target := luminance(p.total)
				first.add(result[i].first, p.first, p.firstNoise, false)
				changed.add(result[i].changed, target, p.noise, false)
				gather.add(result[i].gather, target, p.noise, false)
				underlying += target - p.first
				stored += result[i].changed - result[i].first
				err += matrix.Abs(result[i].changed - result[i].first - (target - p.first))
			}
			if hits == 0 || !(underlying > 0 && changed.ref > 0 && first.ref > 0) {
				t.Fatal("empty visible reference")
			}
			t.Logf("VISIBLE,%s,%s,%d,%.6f,%.8f,%.8f,%.8f,%.8f,%.8f,%.8f,%.8f,%.8f,%d", mode, v.name, hits, elapsed,
				first.estimate/first.ref, first.err/first.ref, stored/underlying, err/underlying,
				changed.estimate/changed.ref, changed.err/changed.ref, gather.estimate/gather.ref, gather.err/gather.ref, miss)
		}
	}
}

// Energy accounting on the emitted side and the viewing side separately.
// Correlated loss is more informative than a count of unblocked samples.
func TestFluxSupport(t *testing.T) {
	_, w, c, l, cfg := experiment27(t)
	for _, mode := range []string{"flux", "fluxhq", "lifted"} {
		g := NewOperator27(mode, w, cfg).(*fixedTransport)
		g.Update(c, l, Screen{})
		layer := g.layer.(*lightFirst)
		var launched, retained, face, accepted, actual, reported scalar
		for _, p := range layer.deposits {
			launched += luminance(p.flux)
			for k, id := range p.ids {
				if id != 0 {
					retained += luminance(p.flux) * p.weights[k]
				}
			}
		}
		s := Solver{scene: w}
		for i, p := range referenceGrid27(w, c, l, 0) {
			h := p.hit
			if h.Instance < 0 {
				continue
			}
			for k := range 256 {
				q, ok := w.Trace(h.Position.Add(h.Normal.Scale(offset)), direction(h.Normal, hash(uint32(i)+87), uint32(k)), matrix.FloatMax)
				if !ok {
					continue
				}
				ids, weights := layer.basis(q)
				direct := luminance(h.Albedo.Multiply(s.Direct(q, l)))
				actual += direct
				for j, id := range ids {
					face += weights[j]
					if id == 0 || !layer.connected(q, id) {
						continue
					}
					accepted += weights[j]
					reported += weights[j] * direct
				}
			}
		}
		if launched <= 0 || face <= 0 || actual <= 0 {
			t.Fatal("unlit flux calibration")
		}
		t.Logf("SUPPORT,%s,%.8f,%.8f,%.8f", mode, retained/launched, accepted/face, reported/actual)
	}
}
