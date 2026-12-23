// Copyright (c) 2015-present Brent Farris. MIT License.
package incident_test

import (
	"math"
	"testing"

	"kaijuengine.com/rendering/gi"
)

// Isolate the triangular lattice from the visibility sampler. Fill its sites
// with independent area integrals, then score interior points on both halves
// of the lattice cells. This checks the representation, not GPU addressing.
func TestIdealFiniteDonorChart(t *testing.T) {
	const n, resolution = 6, 37
	for _, edge := range []float64{-1, 0, 1} {
		truth := func(u, v float64, steps int) float64 {
			return donorIntegral(-1+2*u+v, -1+3*v, edge, steps)
		}
		sites := make([]float32, gi.Stride(n))
		for i := 0; i <= n; i++ {
			for j := 0; j <= n-i; j++ {
				sites[gi.Index(n, i, j)] = float32(truth(float64(i)/n, float64(j)/n, 512))
			}
		}
		read := func(i, j int) float64 { return float64(sites[gi.Index(n, i, j)]) }
		var estimate, reference, absolute, uncertainty, worst float64
		for a := range resolution {
			for b := range resolution - a {
				u, v := (float64(a)+.33)/resolution, (float64(b)+.33)/resolution
				i, j := int(u*n), int(v*n)
				x, y := u*n-float64(i), v*n-float64(j)
				var z float64
				if x+y <= 1 {
					z = (1-x-y)*read(i, j) + x*read(i+1, j) + y*read(i, j+1)
				} else {
					z = (x+y-1)*read(i+1, j+1) + (1-x)*read(i, j+1) + (1-y)*read(i+1, j)
				}
				want := truth(u, v, 128)
				uncertainty += math.Abs(want - truth(u, v, 64))
				reference += want
				estimate += z
				absolute += math.Abs(z - want)
				if want > 0 {
					worst = max(worst, math.Abs(z/want-1))
				}
			}
		}
		if edge == 1 {
			if absolute != 0 || estimate != 0 || reference != 0 {
				t.Fatal("sealed chart has nonzero energy")
			}
			continue
		}
		ratio := estimate / reference
		t.Logf("edge %g: brightness %.6f, normalized error %.6f, worst %.6f, quadrature change %.6f", edge, ratio, absolute/reference, worst, uncertainty/reference)
		if !(ratio >= .95 && ratio <= 1.05 && absolute/reference <= .15 && uncertainty/reference < .001) {
			t.Error("ideal chart missed the finite donor screen")
		}
	}
}
