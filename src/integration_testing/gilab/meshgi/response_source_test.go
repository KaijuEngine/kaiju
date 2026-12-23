package meshgi

import (
	"kaijuengine.com/matrix"
	"math"
	"testing"
	"time"
)

// A diagnostic for a different factorization. Suppose each source cell
// stores an accurate response at every possible receiver. Discard all
// receiver error and isolate trilinear interpolation between source knots.
// No samples from the reference are used to construct these responses.
type sourceCell struct {
	pitch, shift scalar
	lights       [8]Light
	weight       [8]scalar
}

func responseCell(l Light, pitch, shift scalar) sourceCell {
	cell := sourceCell{pitch: pitch, shift: shift}
	if pitch == 0 {
		cell.weight[0] = 1
		cell.lights[0] = l
		return cell
	}
	for j := range 8 {
		q, w := l, scalar(1)
		for k, p := range l.Position {
			x := p/pitch - shift
			lo := scalar(math.Floor(float64(x)))
			u := x - lo
			if j&(1<<k) != 0 {
				lo++
				w *= u
			} else {
				w *= 1 - u
			}
			q.Position[k] = (lo + shift) * pitch
		}
		cell.lights[j], cell.weight[j] = q, w
	}
	return cell
}
func TestSourceCell(t *testing.T) {
	for _, x := range []scalar{0, .37} {
		l := Light{Position: vec{-.97, .96, .34}}
		c := responseCell(l, .5, x)
		var sum scalar
		var p vec
		for j, w := range c.weight {
			if w < 0 || w > 1 {
				t.Fatal(w)
			}
			sum += w
			p.AddAssign(c.lights[j].Position.Scale(w))
		}
		if matrix.Abs(sum-1) > 1e-5 || p.Subtract(l.Position).Length() > 1e-5 {
			t.Fatal(sum, p)
		}
	}
}

// Share paths between lattice treatments so changes are paired. Compare
// against disjoint rejection-sampled walks at the true lamp position.
func TestResponseSource(t *testing.T) {
	_, gallery, c, _, _ := experiment27(t)
	room, _, views := pleatedScene(t)
	run := func(w *Scene, v heldView) {
		const walks = 2048
		ref := responseReference(w, v, 4096)
		type sample struct {
			terms           [7][2]vec
			traces, queries int
		}
		scores := make([]sample, len(ref))
		cells := [7]sourceCell{responseCell(v.l, 0, 0)}
		for i := range 6 {
			cells[i+1] = responseCell(v.l, 1/scalar(int(1)<<uint(i/2)), scalar(i%2)*.37)
		}
		s := Solver{scene: w}
		start := time.Now()
		parallel(len(ref), func(i int) {
			if ref[i].h.Instance < 0 {
				return
			}
			r := &scores[i]
			for j := range walks {
				h := ref[i].h
				weight := h.Albedo.Scale(1.0 / walks)
				for order := range depth {
					seed := hash(uint32(i) + 0x74e3)
					if order > 0 {
						seed = hash(seed + uint32(j*depth+order))
					}
					d := direction(h.Normal, seed, uint32(j))
					next, ok := w.Trace(h.Position.Add(h.Normal.Scale(offset)), d, matrix.FloatMax)
					r.traces++
					if !ok {
						break
					}
					for k, cell := range cells {
						var incoming vec
						for a, b := range cell.weight {
							if b == 0 {
								continue
							}
							incoming.AddAssign(s.Direct(next, cell.lights[a]).Scale(b))
							r.queries++
						}
						r.terms[k][min(order, 1)].AddAssign(incoming.Multiply(weight))
					}
					h = next
					weight.MultiplyAssign(h.Albedo)
				}
			}
		})
		elapsed := ms(time.Since(start))
		for k, cell := range cells {
			var result [3]heldMetric
			var n, traces, queries int
			for i, p := range ref {
				if p.h.Instance < 0 {
					continue
				}
				r := scores[i]
				n++
				traces += r.traces
				queries += r.queries
				a, b := r.terms[k][0], r.terms[k][1]
				for j, e := range []vec{a, b, a.Add(b)} {
					q := []int{0, 1, 4}[j]
					result[j].add(luminance(e), .5*luminance(p.halves[0][q].Add(p.halves[1][q])), 0, false)
				}
			}
			for j, m := range result {
				if !(m.ref > 0 && m.estimate > 0) {
					t.Fatal(v.name, k, j)
				}
				t.Logf("RESPONSESOURCE,%s,%.2f,%.2f,%s,%d,%d,%d,%d,%.5f,%.9g,%.9g", v.name, cell.pitch, cell.shift, []string{"first", "tail", "total"}[j], n, walks, traces, queries, elapsed, m.estimate/m.ref, m.err/m.ref)
			}
		}
	}
	for _, v := range views {
		run(room, v)
	}
	for _, v := range responseGallery(c) {
		run(gallery, v)
	}
}
