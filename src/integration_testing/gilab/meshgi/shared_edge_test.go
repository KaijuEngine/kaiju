package meshgi

import (
	"testing"

	"kaijuengine.com/matrix"
)

// A binary nonzero control can hide a very large loss in the lit room.
// Test the same receivers on a continuous floor as the light approaches
// the partition. Independent of the initial sealed-room gate.
func TestSharedEdge(t *testing.T) {
	names, _, _, _, _ := experiment27(t)
	const z = scalar(.083)
	w, _ := closure27(t)
	tr := matrix.Mat4Identity()
	tr.Translate(vec{0, 0, z})
	if err := w.SetTransform(1, tr); err != nil {
		t.Fatal(err)
	}
	var hits []Hit
	for i := range 60 {
		for _, sign := range []scalar{-1, 1} {
			h, ok := w.Trace(vec{scalar(i)*.09 - 2.65, 1, z + sign*.1}, vec{0, -1, 0}, 2)
			if !ok || h.Instance != 0 {
				t.Fatal("floor")
			}
			hits = append(hits, h)
		}
	}
	models := make([]sharedWorld, len(names))
	for i, m := range names {
		switch m {
		case "tight":
		case "refine":
			models[i] = newSharedTier(w, Screen{}, 16)
		default:
			models[i] = newSharedWorld(m, w, Screen{})
		}
	}
	tight := compileLayout("tight", w, Screen{}, hits)
	_, l := pose(0)
	for j, d := range []scalar{.3, .09, .03, .01, -.01, -.03, -.09, -.3} {
		l.Position = vec{.23, 1.41, z + d}
		ref := areaReference(newAreaField(w, Screen{}, l), hits, 16384, 0x8429e, nil)
		for i, m := range names {
			out := make([]vec, len(hits))
			level := 0
			weight := scalar(1)
			if m == "tight" {
				tight.Relight(l, out)
			} else {
				q := models[i]
				q.Relight(l)
				if b, ok := q.(*sharedBasis); ok {
					level = b.level
					weight = 0
					for _, v := range b.tier.weights {
						weight += v
					}
				}
				if b, ok := q.(*sharedTier); ok {
					b.scale = 8
					// Shrink the whole lamp cell until its corners are reachable.
					// Do not assign any discarded weight to the remaining corners.
					for {
						b.Relight(l)
						weight = 0
						for _, x := range b.weights {
							weight += x
						}
						if m != "refine" || weight >= .999999 || level == 10 {
							break
						}
						b.scale *= 2
						level++
					}
				}
				sharedGather(q, hits, out, nil)
			}
			var a heldMetric
			var leaks int
			var leak scalar
			for k, h := range hits {
				v := luminance(out[k])
				if (h.Position[2]-z)*d < 0 {
					if ref[k].value != (vec{}) {
						t.Fatal("reference leak")
					}
					if out[k] != (vec{}) {
						leaks++
					}
					leak += v
				} else {
					a.add(v, luminance(ref[k].value), ref[k].noise, out[k] == (vec{}))
				}
			}
			if !(a.ref > 0) {
				t.Fatal("empty reference")
			}
			t.Logf("SEDGE,%s,%d,%.7g,%d,%.9g,%.9g,%.9g,%.9g,%.9g,%d,%.9g", m, j, d, level, weight, a.ref, a.estimate/a.ref, a.err/a.ref, a.noise/a.ref, leaks, leak)
		}
	}
}

func TestSharedAddresses(t *testing.T) {
	w, _ := closure27(t)
	p := newSharedPage(w, Screen{}, 2).(*sharedPage)
	a := p.field.Faces[0]
	n := p.cuts[0]
	seen := make([]bool, 2*n*n)
	for j := range n {
		for i := range n - j {
			for _, bias := range []scalar{.25, .75} {
				if i+j == n-1 && bias > .5 {
					continue
				}
				for _, side := range []int{1, -1} {
					h := Hit{Side: side, U: (scalar(i) + bias) / scalar(n), V: (scalar(j) + bias) / scalar(n), Normal: a.N.Scale(scalar(side))}
					id, site := p.address(h)
					again, _ := p.address(site)
					if id != again || seen[id] || site.U+site.V > 1 {
						t.Fatal(i, j, id, site)
					}
					seen[id] = true
				}
			}
		}
	}
	for i, x := range seen {
		if !x {
			t.Fatal("gap", i)
		}
	}
}
