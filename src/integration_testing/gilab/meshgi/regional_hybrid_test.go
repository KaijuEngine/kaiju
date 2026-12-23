package meshgi

import (
	"slices"
	"testing"
	"time"

	"kaijuengine.com/matrix"
)

// A fine 4-byte RGB gain shares the parent's source curve. Discontinuities
// get a private copy of the source curve, with a packed escape address.
// Fit gains with a fixed set of training knots, excluding the target lamp.
// The ideal controls supply a much finer source field on demand.
func regGain(parent, child []vec) vec {
	var x, y vec
	for i, a := range parent {
		x.AddAssign(a.Multiply(a))
		y.AddAssign(a.Multiply(child[i]))
	}
	for k, v := range x {
		if v > 0 {
			y[k] = min(32, y[k]/v)
		}
	}
	return sharedUnpack(sharedPack(y))
}
func regParent(p *regional, h Hit) (Hit, bool) {
	id, _ := p.p.address(h)
	a := p.site(id)
	return a, p.p.connected(h, a)
}
func TestRegionalHybrid(t *testing.T) {
	modes, w, c, l, _ := experiment27(t)
	views := areaSuite(t, w, c, l)
	if slices.Contains(modes, "gpu") {
		r := newRegional(w, Screen{}, 4, 16)
		blocked := 0
		for i := range 120 {
			_, light := moved27(c, l, "relight", i)
			uv, ok := r.coord(light)
			if !ok || !r.clear(light, r.stencil(uv)) {
				blocked++
			}
		}
		t.Logf("RMASK,%d,%d", 120, blocked)
		for _, a := range views[:8] {
			hits := areaPack(w, a.v.c, a.shifted)
			uv, _ := r.coord(a.v.l)
			out := make([]vec, len(hits))
			if r.clear(a.v.l, r.stencil(uv)) {
				parallel(len(hits), func(i int) {
					h := hits[i]
					id, b := r.p.address(h)
					if !r.p.connected(h, b) {
						return
					}
					v, _ := r.train(r.site(id), r.sources)
					out[i] = regionalContinuousAt(regionalContinuous(v, r.dims, 16), r.dims, uv).Multiply(a.v.l.Power).Multiply(sharedUnpack(sharedPack(h.Albedo)))
				})
			}
			sharedScore(t, "gpu16", a.scene, a.v.name, 4096, areaReference(newAreaField(w, Screen{}, a.v.l), hits, 4096, 0x728a53, nil), out)
		}
		return
	}
	var previous *Scene
	var p, f *regional
	var basis []Light
	for _, x := range views {
		if x.w != previous {
			previous = x.w
			start := time.Now()
			p = regionFixture(x.w, 2, 1024, x.scene)
			f = regionFixture(x.w, 16, 1024, x.scene)
			disconnected := make([]byte, f.count())
			parallel(f.count(), func(i int) {
				if _, ok := regParent(p, f.site(i)); !ok {
					disconnected[i] = 1
				}
			})
			extra := 0
			for _, x := range disconnected {
				extra += int(x)
			}
			fixed := p.bytes(16) + f.bytes(1)
			t.Logf("RGAIN,%s,%d,%d,%d,%d,%d,%d,%.6f", x.scene, p.count(), f.count(), extra, fixed, fixed+extra*64, (p.count()+extra)*9216*4+f.bytes(1)+p.bytes(0), ms(time.Since(start)))
			basis = nil
			for j := 0; j < 144; j += 13 {
				basis = append(basis, p.sources[j])
			}
			f.box(f.lo, f.hi, [3]int{32, 12, 24})
		}
		lamp := x.v.l
		uv, valid := p.coord(lamp)
		if !valid {
			t.Fatal(lamp)
		}
		fs := f.stencil(uv)
		sources := slices.Clone(basis)
		for _, i := range fs.id {
			sources = append(sources, f.sources[i])
		}
		for _, sl := range sources {
			if sl.Position == lamp.Position {
				t.Fatal("training lamp")
			}
		}
		lamp.Power = vec{1, 1, 1}
		sources = append(sources, lamp)
		hits := areaPack(x.w, x.v.c, x.shifted)
		ref := areaReference(newAreaField(x.w, Screen{}, x.v.l), hits, 8192, 0x6423dd, nil)
		names := []string{"coarse", "gain", "gain32", "fine32", "fine", "packedgain", "gainrescue"}
		out := make([][]vec, len(names))
		for j := range names {
			out[j] = make([]vec, len(hits))
		}
		escaped := make([]bool, len(hits))
		parallel(len(hits), func(i int) {
			h := hits[i]
			child, ok := regParent(f, h)
			if !ok {
				return
			}
			parent, ok := regParent(p, child)
			if !ok {
				parent = child
				escaped[i] = true
			}
			childValues, _ := f.train(child, sources)
			parentValues, _ := p.train(parent, sources)
			n := len(basis)
			a := regGain(parentValues[:n], childValues[:n])
			// Compare an ideal connected parent against an actually encodable
			// 16-word parent. Only the latter includes source compression.
			q := *p
			layout := *q.p
			q.p = &layout
			q.p.dir = areaDirectionGrid(p.p.field, 128, false)
			data, _ := q.train(parent, p.sources)
			compact := regionalContinuousAt(regionalContinuous(data, p.dims, 16), p.dims, uv)
			interpolate := func(v []vec) vec {
				var sum vec
				for j, w := range fs.weight {
					sum.AddAssign(sharedUnpack(sharedPack(v[n+j])).Scale(w))
				}
				return sum
			}
			m := h.Albedo.Multiply(x.v.l.Power)
			source := parentValues[n+8]
			out[0][i] = source.Multiply(m)
			out[1][i] = source.Multiply(a).Multiply(m)
			out[2][i] = interpolate(parentValues).Multiply(a).Multiply(m)
			out[3][i] = interpolate(childValues).Multiply(m)
			out[4][i] = childValues[n+8].Multiply(m)
			out[5][i] = compact.Multiply(a).Multiply(m)
			out[6][i] = out[2][i]
			var signal, loss scalar
			for j, v := range childValues[:n] {
				signal += luminance(v)
				loss += matrix.Abs(luminance(parentValues[j].Multiply(a)) - luminance(v))
			}
			if loss > .1*signal {
				escaped[i] = true
				out[6][i] = out[3][i]
			}
		})
		replacements := 0
		for _, b := range escaped {
			if b {
				replacements++
			}
		}
		t.Logf("RESCUE,%s,%s,%d,%d,%t", x.scene, x.v.name, len(hits), replacements, f.clear(x.v.l, fs))
		for j, name := range names {
			sharedScore(t, name, x.scene, x.v.name, 8192, ref, out[j])
		}
	}
}
