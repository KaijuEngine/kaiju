package meshgi

import "testing"

func TestRegionalLayout(t *testing.T) {
	w, _ := closure27(t)
	for _, n := range []int{1, 3, 8, 16} {
		r := newRegional(w, Screen{}, n, 16)
		for i := range r.count() {
			h := r.site(i)
			if j, _ := r.p.address(h); j != i {
				t.Fatal(i, j)
			}
		}
	}
}

func TestRegionalSourceCoordinates(t *testing.T) {
	w, _ := closure27(t)
	r := newRegional(w, Screen{}, 4, 16)
	for i := range r.sources {
		x := r.sources[i].Position
		// Floating-point interpolation can finish an ulp outside the box.
		for k := range x {
			x[k] = min(max(x[k], r.lo[k]), r.hi[k])
		}
		uv, ok := r.coord(Light{Position: x})
		if !ok {
			t.Fatal(i)
		}
		st := r.stencil(uv)
		var sum, own scalar
		for j, a := range st.weight {
			if !(a >= 0 && a <= 1) || st.id[j] < 0 || st.id[j] >= len(r.sources) {
				t.Fatal(i, st)
			}
			sum += a
			if st.id[j] == i {
				own += a
			}
		}
		if sum < .99999 || sum > 1.00001 || own < .99999 {
			t.Fatal(i, sum, own)
		}
	}
	if _, ok := r.coord(Light{Position: vec{10, 1, 0}}); ok {
		t.Fatal("outside source accepted")
	}
}

func TestRegionalIO(t *testing.T) {
	_, w, _, _, _ := experiment27(t)
	for _, n := range []int{1, 2, 4, 6, 8, 10, 12, 16, 24, 32} {
		r := newRegional(w, Screen{}, n, 16)
		t.Log("RCOUNT", n, r.count(), r.bytes(16), r.bytes(32), r.bytes(144))
	}
}
