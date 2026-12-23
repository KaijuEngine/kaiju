package meshgi

import (
	"kaijuengine.com/matrix"
	"testing"
)

// Exercise every index, including all six ratio bytes and all three-bit
// fields whose high bits cross a word boundary.
func TestRegionalContinuousKnots(t *testing.T) {
	dims := [3]int{8, 3, 6}
	for _, budget := range []int{16, 32, 144} {
		var values [144]vec
		for round := range 8 {
			for i := range values {
				v := scalar((i*5 + round) % 8)
				values[i] = vec{.5, .25, 1}.Scale(v / 8)
			}
			code := regionalContinuous(values[:], dims, budget)
			if len(code) != budget {
				t.Fatal("wrong code length", len(code))
			}
			for i, v := range values {
				p := vec{scalar(i%8) / 7, scalar(i/8%3) / 2, scalar(i/24) / 5}
				got := regionalContinuousAt(code, dims, p)
				if v == (vec{}) && got != v || !(got.Subtract(v).Length() < .005) {
					t.Fatalf("budget %d knot %d want %v got %v", budget, i, v, got)
				}
			}
		}
		clear(values[:])
		code := regionalContinuous(values[:], dims, budget)
		if v := regionalContinuousAt(code, dims, vec{.35, .71, .41}); v != (vec{}) {
			t.Fatal("black field", v)
		}
	}
}

func TestRegionalContinuousBlend(t *testing.T) {
	dims := [3]int{8, 3, 6}
	var values [144]vec
	for i := range values {
		if i%8 >= 4 {
			values[i] = vec{.125, .25, .5}
		}
	}
	for _, budget := range []int{16, 32} {
		code := regionalContinuous(values[:], dims, budget)
		for i := range 101 {
			p := vec{scalar(i) / 100, .67, .5}
			want := values[4].Scale(min(1, max(0, p[0]*7-3)))
			if v := regionalContinuousAt(code, dims, p); !(v.Subtract(want).Length() < 1e-6) {
				t.Fatal(i, want, v)
			}
		}
	}
	// A high-frequency mesh can induce independent colors, even at knots
	// with similar luminance. Only the long format promises separate RGB.
	for i := range values {
		values[i] = vec{0, .25, 0}
		if i%2 == 0 {
			values[i] = vec{.84, 0, 0}
		}
	}
	code := regionalContinuous(values[:], dims, 32)
	for i, v := range values {
		if got := regionalContinuousKnot(code, len(values), i); !(got.Subtract(v).Length() < .002) {
			t.Fatal("lost color", i, v, got)
		}
	}
}

func TestRegionalContinuousEnergy(t *testing.T) {
	dims := [3]int{8, 3, 6}
	var values [144]vec
	for i := range values {
		x := scalar(i) / 143
		values[i] = vec{x, x * x, .5}.Scale(x)
	}
	for _, budget := range []int{16, 32} {
		code := regionalContinuous(values[:], dims, budget)
		var want, got vec
		var err scalar
		for i, v := range values {
			x := regionalContinuousKnot(code, len(values), i)
			if !(min(x[0], x[1], x[2]) >= 0) {
				t.Fatal(i, x)
			}
			want.AddAssign(v)
			got.AddAssign(x)
			err += matrix.Abs(luminance(x) - luminance(v))
		}
		// Preserve the integrated response to 1% and report pointwise loss
		// separately against the GI spatial target.
		t.Logf("%d words, normalized knot error %.5f", budget, err/luminance(want))
		if !(got.Subtract(want).Length() < .01*want.Length() && err < .15*luminance(want)) {
			t.Fatal(budget, want, got, err/luminance(want))
		}
	}
}
