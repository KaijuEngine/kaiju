package meshgi

import (
	"slices"
	"testing"

	"kaijuengine.com/matrix"
)

// Bound every transfer row and column individually. Include partial groups,
// escaped rays and repeated Builds shrinking and growing the used buffers.
func TestReconnectTransfer(t *testing.T) {
	w, _ := closure27(t)
	sites := wallProbes27(t, w)
	for _, dense := range []bool{false, true} {
		k := newReconnect(w, dense).(*reconnect)
		for _, n := range []int{len(sites), 3, 0, 1, len(sites)} {
			build := k.Build(sites[:n], Screen{})
			if build.Fresh < n*k.samples || build.Fresh > n*k.samples*depth || build.Bytes <= 0 {
				t.Fatal("invalid trace count or residency", build)
			}
			if n > exchangeWidth && (build.Edges == 0 || build.RayChecks == 0 || build.Unmapped == 0) {
				t.Fatal("expected both reuse and rejection", build)
			}
			var accepted, attempts int
			for i, s := range k.sites {
				attempts += (s.end - i - 1) * k.samples
				for j := range k.samples {
					p := &k.paths[i*k.samples+j]
					var sum scalar
					for slot, w := range p.weights[:s.end-s.start] {
						q := (s.start+slot)*k.samples + j
						if !(w >= 0 && w <= 1) || k.paths[q].weights[i-s.start] != w {
							t.Fatalf("expected nonnegative symmetric exchange i=%d j=%d slot=%d w=%v", i, j, slot, w)
						}
						if s.start+slot != i && w > 0 {
							accepted++
							if p.count == 0 || k.paths[q].count == 0 {
								t.Fatal("shared escape")
							}
						}
						sum += w
					}
					if matrix.Abs(sum-1) > 1e-6 {
						t.Fatal("exchange changed diffuse bound", sum)
					}
				}
			}
			if accepted != build.Edges || accepted/2+build.Unmapped != attempts {
				t.Fatalf("edge or rejection accounting %+v, accepted=%d attempts=%d", build, accepted, attempts)
			}
		}
	}
}

func TestReconnectClosure(t *testing.T) {
	w, _ := closure27(t)
	light := Light{Position: vec{0, 1, 1}, Power: vec{4, 3, 2}}
	hits := make([]Hit, exchangeWidth)
	for i := range hits {
		h, ok := w.Trace(vec{scalar(i%8)/4 - 1, 1, scalar(2*(i/8) - 1)}, vec{0, -1, 0}, 2)
		if !ok {
			t.Fatal("missing floor")
		}
		hits[i] = h
	}
	k := newReconnect(w, true).(*reconnect)
	out := make([]pathValue, len(hits))
	assertSide := func(closed bool) {
		t.Helper()
		st := k.Relight(light, out)
		if st.Fresh != 0 || st.Direct == 0 {
			t.Fatal("unexpected relight work", st)
		}
		for i, x := range out {
			dark := closed && hits[i].Position[2] < 0
			if dark != (x == pathValue{}) {
				t.Fatalf("floor[%d] closed=%v unexpected response %+v", i, closed, x)
			}
		}
		if closed {
			for i, s := range k.sites {
				for j := range k.samples {
					p := k.paths[i*k.samples+j]
					for slot, weight := range p.weights {
						if weight > 0 && s.origin[2]*k.sites[slot].origin[2] < 0 {
							t.Fatal("shared across divider")
						}
					}
				}
			}
		}
	}
	k.Build(hits, Screen{})
	assertSide(false)
	open := slices.Clone(out)
	k.Build(hits, Screen{Axis: 2, Plane: 0, Width: 10, Low: -2, High: 6})
	assertSide(true)
	k.Build(hits, Screen{})
	assertSide(false)
	if !slices.Equal(open, out) {
		t.Fatal("shutter edit left stale data")
	}
	if err := w.SetTransform(1, matrix.Mat4Identity()); err != nil {
		t.Fatal(err)
	}
	if k.Relight(light, out).Unmapped != len(hits) {
		t.Fatal("accepted stale paths")
	}
	k.Build(hits, Screen{})
	assertSide(true)
	light.Power = vec{}
	k.Relight(light, out)
	for _, v := range out {
		if v != (pathValue{}) {
			t.Fatal("blackout", v)
		}
	}
}

// At coincident receivers all proposed exchanges have unit acceptance.
// Known vertex contributions isolate the gather's averaging and the single
// receiver material multiplication from tracing and shadow candidates.
func TestReconnectCoincident(t *testing.T) {
	w, faces := cavity27(t)
	hits := make([]Hit, exchangeWidth)
	for i := range hits {
		hits[i] = faces[0][7]
		hits[i].Albedo = vec{.5, .25, scalar(i) / 16}
	}
	k := newReconnect(w, false).(*reconnect)
	st := k.Build(hits, Screen{})
	if st.Edges != len(hits)*(len(hits)-1) {
		t.Fatal("missing coincident exchanges", st)
	}
	out := make([]pathValue, len(hits))
	for i := range k.paths {
		v := vec{1, 2, 3}.Scale(scalar(i + 1))
		k.paths[i].value = pathValue{v, v.Scale(2), v.Scale(3)}
	}
	k.gather(out)
	for i, v := range out {
		x := hits[i].Albedo.Multiply(vec{1, 2, 3}).Scale(8.5)
		if v != (pathValue{x, x.Scale(2), x.Scale(3)}) {
			t.Fatalf("site %d: %+v", i, v)
		}
	}
}
