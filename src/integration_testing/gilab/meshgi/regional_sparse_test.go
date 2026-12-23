package meshgi

import (
	"slices"
	"testing"
)

// A dark discontinuity plus a localized outlier on either side of the
// field. Exercise every header and mask boundary, including the final bit.
func TestRegionalSparseSupport(t *testing.T) {
	dims := [3]int{8, 3, 6}
	var values [144]vec
	for i := range values {
		if i%5 != 0 && i%8 < 6 {
			values[i] = vec{.25, .5, .125}
		}
	}
	values[1] = vec{.25, 2, .125}
	values[143] = vec{1, .125, .5}
	for _, budget := range []int{16, 32, 144} {
		code := regionalSparse(values[:], dims, budget)
		if len(code) != budget || !slices.Equal(code, regionalSparse(values[:], dims, budget)) {
			t.Fatal("record size or determinism", budget)
		}
		for i, v := range values {
			p := vec{scalar(i%8) / 7, scalar((i/8)%3) / 2, scalar(i/24) / 5}
			if got := regionalSparseAt(code, dims, p); got != v {
				t.Fatal(budget, i, v, got)
			}
		}
	}
	clear(values[:])
	dark := regionalSparse(values[:], dims, 16)
	if got := regionalSparseAt(dark, dims, vec{.87, .67, .51}); got != (vec{}) {
		t.Fatal("blackout", got)
	}
}

// Orthogonal step boundaries require all three split axes. Interpolation
// should agree with the eight-vertex sum even between training samples.
func TestRegionalSparseAxes(t *testing.T) {
	dims := [3]int{8, 3, 6}
	var values [144]vec
	for i := range values {
		if i%8 >= 4 {
			values[i][0] = .5
		}
		if i/8%3 >= 1 {
			values[i][1] = .25
		}
		if i/24 >= 2 {
			values[i][2] = .125
		}
	}
	for _, budget := range []int{16, 32} {
		code := regionalSparse(values[:], dims, budget)
		for i := range 101 {
			p := vec{scalar(i) / 100, 1 - scalar(i)/100, scalar((i*37)%101) / 100}
			want := vec{
				.5 * max(0, min(1, p[0]*7-3)),
				.25 * max(0, min(1, p[1]*2)),
				.125 * max(0, min(1, p[2]*5-1)),
			}
			if got := regionalSparseAt(code, dims, p); !(got.Subtract(want).Length() < 1e-6) {
				t.Fatal(budget, i, want, got)
			}
		}
	}
}

// Verify the packed traversal on irregular, fully occupied trees by
// checking the energy of the entire lattice before and after compression.
// Every child conserves its integrated RGB up to downward quantization.
func TestRegionalSparseEnergy(t *testing.T) {
	for _, dims := range [][3]int{{8, 3, 6}, {1, 2, 32}, {16, 6, 12}} {
		n := dims[0] * dims[1] * dims[2]
		values := make([]vec, n)
		var sum vec
		for i := range values {
			x := scalar((i*41)%113+1) / 128
			values[i] = vec{x, x * x, .5}
			sum.AddAssign(values[i])
		}
		for _, budget := range []int{1, 16, 32, 48} {
			code := regionalSparse(values, dims, budget)
			var total vec
			for i := range values {
				xyz := [3]int{i % dims[0], i / dims[0] % dims[1], i / (dims[0] * dims[1])}
				v := regionalSparseVertex(code, dims, xyz)
				for _, c := range v {
					if !(c >= 0 && c <= 1) {
						t.Fatal(dims, budget, i, v)
					}
				}
				total.AddAssign(v)
			}
			for k, x := range total {
				if !(x <= sum[k]+.001 && x >= sum[k]-scalar(n)/64) {
					t.Fatal(dims, budget, sum, total)
				}
			}
		}
	}
}
